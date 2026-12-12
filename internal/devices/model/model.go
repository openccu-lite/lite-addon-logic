// Package model is the daemon's device model (plan §9.2): every device of every interface process
// of the system in one model keyed "<interface>/<address>", kept current from lite-rpc's event
// stream and the metadata's change stream, so the page loads it in one request and every action
// later carries the device's key, which the daemon routes to its interface.
//
// What it holds of a device is what the list shows: the description's type and firmware, the
// firmware update state, the maintenance channel's service datapoints (UNREACH, LOWBAT, …), the
// name, rooms and functions from the metadata. It owns no device logic: the forms and profiles
// are the shared TypeScript package's (decisions D-1, D-17).
//
// An interface that is down keeps its devices from the last reading - in memory and in a cache
// file, so a restart of the addon while HmIP is down still lists them - marked stale, and the page
// greys them.
package model

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/devdb"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/sysapi"
)

// System is the slice of the system's client the model reads (litesource.Client on openccu-lite,
// the fake system in the tests).
type System interface {
	Interfaces(ctx context.Context) ([]litesource.Interface, error)
	Devices(ctx context.Context, iface string) ([]litesource.DeviceDescription, error)
	Names(ctx context.Context) (*litesource.Names, error)
	State(ctx context.Context, f litesource.Filter) (*litesource.Snapshot, error)
	Events(ctx context.Context, f litesource.Filter, lastEventID string) <-chan litesource.Message
	NameEvents(ctx context.Context, since int64) <-chan litesource.MetaEvent
}

// Catalog answers the system's device catalogue (devdb.Catalog).
type Catalog interface {
	Data(ctx context.Context, types ...string) *devdb.Data
}

// The interfaces the normal list shows (D-11): the radio and wired interfaces and the groups.
// Another interface - an addon's (Logic), CUxD - is foreign: the expert mode shows it.
const (
	BidCosRF    = "BidCos-RF"
	HmIPRF      = "HmIP-RF"
	BidCosWired = "BidCos-Wired"
	Groups      = "VirtualDevices"
)

// Known says whether an interface is one the normal list shows.
func Known(iface string) bool {
	switch iface {
	case BidCosRF, HmIPRF, BidCosWired, Groups:
		return true
	}
	return false
}

// Hidden says whether a device is an interface's own pseudo device, which no user teaches in or
// deletes: the radio modules' virtual remote controls (BidCoS-RF, BidCoS-Wir, HmIP-RCV-1) are
// link senders (D-11), not devices of the list.
func Hidden(typ string) bool {
	switch typ {
	case "HM-RCV-50", "HMW-RCV-50", "HmIP-RCV-50":
		return true
	}
	return false
}

// Service says whether a datapoint of a maintenance channel is a service message. The system's
// own rule is the description's service flag; these are the names that carry it (the rule
// occulited applies before it has read a type's description).
func Service(key string) bool {
	switch key {
	case "UNREACH", "STICKY_UNREACH", "LOWBAT", "LOW_BAT", "CONFIG_PENDING", "UPDATE_PENDING",
		"SABOTAGE", "STICKY_SABOTAGE", "FAULT_REPORTING", "DEVICE_IN_BOOTLOADER":
		return true
	}
	return strings.HasPrefix(key, "ERROR_")
}

// active says whether a service datapoint's value is a message: true, a number other than 0, a
// string other than empty (the system's rule).
func active(v json.RawMessage) bool {
	var x any
	if json.Unmarshal(v, &x) != nil {
		return false
	}
	switch t := x.(type) {
	case bool:
		return t
	case float64:
		return t != 0
	case string:
		return t != "" && t != "0" && t != "false"
	}
	return false
}

// entry is a device as the model keeps it (and the cache file stores it).
type entry struct {
	Interface         string `json:"interface"`
	Address           string `json:"address"`
	Type              string `json:"type"`
	Firmware          string `json:"firmware,omitempty"`
	AvailableFirmware string `json:"available_firmware,omitempty"`
	UpdateState       string `json:"update_state,omitempty"`
	// Transfer is the background transfer the system's last `firmware` message carried.
	Transfer *sysapi.Transfer `json:"transfer,omitempty"`
	Channels []string         `json:"channels,omitempty"`
	// Kinds are the channels' types and whether the description marks them visible, by address.
	Kinds   map[string]Kind `json:"kinds,omitempty"`
	Service map[string]bool `json:"service,omitempty"`
	// DeleteDeferred: a delete waits until the device is reachable again ("Später automatisch
	// löschen"); the interface process deletes it then. Kept in the cache file, as the process
	// itself cannot be asked which deletes wait.
	DeleteDeferred bool `json:"delete_deferred,omitempty"`
	// RxMode is the description's RX_MODE (nil when it has none): how the device takes
	// configuration data, which the config-pending notice turns into words.
	RxMode *int `json:"rx_mode,omitempty"`
	// Power are the parameters of the maintenance channel's VALUES description that tell how the
	// device is powered (PowerParam); nil while that description has not been read.
	Power []string `json:"power"`
	// New: the device appeared after its interface's first reading (the baseline) - it was
	// taught in while the addon knew the interface. Only such a device can be in the inbox, and
	// it is while it has no name in the metadata (the undo of its filing brings it back).
	New bool `json:"new,omitempty"`
}

// PowerParam says whether a parameter of a maintenance channel tells how the device is
// powered: a battery (LOW_BAT, LOWBAT) or the voltage. The config-pending guidance reads them
// (hmipserver's RX_MODE does not tell a battery device from a mains one).
func PowerParam(id string) bool {
	return strings.Contains(id, "BAT") || strings.Contains(id, "VOLTAGE")
}

// Kind is what the model keeps of a channel's description: its type (SWITCH_VIRTUAL_RECEIVER,
// KEY_TRANSCEIVER, …) and whether its FLAGS mark it visible.
type Kind struct {
	Type    string `json:"type"`
	Visible bool   `json:"visible,omitempty"`
	// AES: the description's AES_ACTIVE - the channel talks "Gesichert" (BidCos).
	AES bool `json:"aes,omitempty"`
}

// aes reads a description's AES_ACTIVE (a number or a boolean, as the processes give it).
func aes(d litesource.DeviceDescription) bool {
	var f struct {
		AES json.RawMessage `json:"AES_ACTIVE"`
	}
	if len(d.Raw) > 0 {
		_ = json.Unmarshal(d.Raw, &f)
	}
	return active(f.AES)
}

// flags reads a description's FLAGS (bit 0: visible).
func flags(d litesource.DeviceDescription) int {
	var f struct {
		Flags int `json:"FLAGS"`
	}
	if len(d.Raw) > 0 {
		_ = json.Unmarshal(d.Raw, &f)
	}
	return f.Flags
}

func key(iface, address string) string { return iface + "/" + address }

// fromDescription makes an entry of a device's description.
func fromDescription(iface string, d litesource.DeviceDescription) *entry {
	e := &entry{Interface: iface, Address: d.Address, Type: d.Type, Firmware: d.Firmware, Channels: append([]string(nil), d.Children...)}
	var extra struct {
		Available string `json:"AVAILABLE_FIRMWARE"`
		State     string `json:"FIRMWARE_UPDATE_STATE"`
		RxMode    *int   `json:"RX_MODE"`
	}
	if len(d.Raw) > 0 {
		_ = json.Unmarshal(d.Raw, &extra)
	}
	e.AvailableFirmware, e.UpdateState, e.RxMode = extra.Available, extra.State, extra.RxMode
	return e
}

// transferring are the update states in which the system reports a background transfer.
var transferring = map[string]bool{"NEW_FIRMWARE_AVAILABLE": true, "DELIVER_FIRMWARE_IMAGE": true}

// sameTransfer says whether two transfers read alike.
func sameTransfer(a, b *sysapi.Transfer) bool {
	if a == nil || b == nil {
		return a == b
	}
	ea, eb := int64(-1), int64(-1)
	if a.ETASeconds != nil {
		ea = *a.ETASeconds
	}
	if b.ETASeconds != nil {
		eb = *b.ETASeconds
	}
	return a.State == b.State && a.Percent == b.Percent && a.Unit == b.Unit && a.Reason == b.Reason && ea == eb
}

// SetDeferred marks a device's delete as waiting until it is reachable again (on) or no longer
// (off: cancelled); false when the model has no such device.
func (m *Model) SetDeferred(id string, on bool) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.devices[id]
	if e == nil {
		return false
	}
	if e.DeleteDeferred != on {
		e.DeleteDeferred = on
		m.changed()
	}
	return true
}

// SetTransfers seeds the transfers the system knows (GET /firmware), so a page opened while a
// transfer runs shows it before the next `firmware` message.
func (m *Model) SetTransfers(t map[string]*sysapi.Transfer) {
	m.mu.Lock()
	defer m.mu.Unlock()
	changed := false
	for id, e := range m.devices {
		if tr, ok := t[id]; ok && !sameTransfer(e.Transfer, tr) {
			e.Transfer, changed = tr, true
		}
	}
	if changed {
		m.changed()
	}
}

// ifaceState is what the model knows of an interface.
type ifaceState struct {
	Up bool
	// Err is why its devices could not be read ("" when they could).
	Err string
	// Read says its devices were read since the addon started (else they are the cache's).
	Read bool
}

// Model is the device model. Run keeps it current; View answers it.
type Model struct {
	sys     System
	catalog Catalog
	cache   string
	own     string
	logf    func(string, ...any)
	// Debounce is how long changes of an interface's devices are gathered before it is read again;
	// 250 ms by default. Retry is the pause before a lost connection is tried again; 2 s.
	Debounce, Retry time.Duration

	mu      sync.Mutex
	devices map[string]*entry
	ifaces  map[string]*ifaceState
	order   []string // the interfaces in the system's order
	// baseline are the interfaces whose devices were read once, ever (kept in the cache file):
	// what an interface had at that first reading is not new - the devices that were there when
	// the addon was installed never enter the inbox -, what appears later is.
	baseline  map[string]bool
	names     *litesource.Names
	namesErr  string
	systemErr string
	rev       int64
	subs      map[chan int64]struct{}
	dirty     bool

	wmu      sync.Mutex
	watchers map[*watcher]struct{}
}

type watcher struct {
	match func(litesource.Event) bool
	out   chan litesource.Event
}

// Options configure a model.
type Options struct {
	System  System
	Catalog Catalog
	// CacheFile keeps the devices across a restart; "" keeps nothing.
	CacheFile string
	Log       func(string, ...any)
	// Own is the addon's own interface (Logic's: its programs and variables), which is no
	// interface of devices: the model leaves it out.
	Own string
}

// New makes a model, with the devices of the cache file, all stale until their interface is read.
func New(o Options) *Model {
	m := &Model{sys: o.System, catalog: o.Catalog, cache: o.CacheFile, logf: o.Log, own: o.Own, Debounce: 250 * time.Millisecond, Retry: 2 * time.Second,
		devices: map[string]*entry{}, ifaces: map[string]*ifaceState{}, baseline: map[string]bool{}, subs: map[chan int64]struct{}{}, watchers: map[*watcher]struct{}{}}
	if m.logf == nil {
		m.logf = func(string, ...any) {}
	}
	m.load()
	return m
}

// --- the cache file ------------------------------------------------------------------------

type cacheFile struct {
	Format  int      `json:"format"`
	Devices []*entry `json:"devices"`
	// Baseline are the interfaces that were read once (Model.baseline). A cache written before
	// the field existed has none: the next reading of each interface is its baseline.
	Baseline []string `json:"baseline,omitempty"`
}

func (m *Model) load() {
	if m.cache == "" {
		return
	}
	b, err := os.ReadFile(m.cache)
	if err != nil {
		return
	}
	var c cacheFile
	if json.Unmarshal(b, &c) != nil || c.Format != 1 {
		m.logf("the device cache %s is not readable; it is replaced", m.cache)
		return
	}
	for _, name := range c.Baseline {
		m.baseline[name] = true
	}
	for _, e := range c.Devices {
		if e == nil || e.Interface == "" || e.Address == "" {
			continue
		}
		m.devices[key(e.Interface, e.Address)] = e
		if m.ifaces[e.Interface] == nil {
			m.ifaces[e.Interface] = &ifaceState{}
			m.order = append(m.order, e.Interface)
		}
	}
}

// Save writes the cache file when something changed since the last write (atomically: a
// temporary file renamed over it).
func (m *Model) Save() error {
	m.mu.Lock()
	if m.cache == "" || !m.dirty {
		m.mu.Unlock()
		return nil
	}
	c := cacheFile{Format: 1, Devices: make([]*entry, 0, len(m.devices))}
	for _, k := range m.sortedKeys() {
		c.Devices = append(c.Devices, m.devices[k])
	}
	for name := range m.baseline {
		c.Baseline = append(c.Baseline, name)
	}
	sort.Strings(c.Baseline)
	b, err := json.Marshal(c)
	m.dirty = false
	m.mu.Unlock()
	if err != nil {
		return err
	}
	tmp := m.cache + ".tmp"
	if err := os.MkdirAll(filepath.Dir(m.cache), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, m.cache)
}

func (m *Model) sortedKeys() []string {
	keys := make([]string, 0, len(m.devices))
	for k := range m.devices {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// --- changes and who hears of them -----------------------------------------------------------

// changed counts a change and tells every subscriber; the caller holds mu.
func (m *Model) changed() {
	m.rev++
	m.dirty = true
	for ch := range m.subs {
		select {
		case ch <- m.rev:
		default:
			// it has not read the last one yet: replace it with this one
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- m.rev:
			default:
			}
		}
	}
}

// Subscribe answers a channel that gets the revision after every change, and the function that
// ends the subscription. A slow reader gets the newest revision, not every one.
func (m *Model) Subscribe() (<-chan int64, func()) {
	ch := make(chan int64, 1)
	m.mu.Lock()
	m.subs[ch] = struct{}{}
	m.mu.Unlock()
	return ch, func() {
		m.mu.Lock()
		delete(m.subs, ch)
		m.mu.Unlock()
	}
}

// Revision answers the model's revision: it grows with every change.
func (m *Model) Revision() int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.rev
}

// --- reading the system -----------------------------------------------------------------------

// Refresh reads everything again: the interfaces, the devices of every running one, the names,
// the service datapoints. It answers the event stream's position to follow from.
func (m *Model) Refresh(ctx context.Context) string {
	ifaces, err := m.sys.Interfaces(ctx)
	if m.own != "" {
		ifaces = slices.DeleteFunc(ifaces, func(i litesource.Interface) bool { return i.Name == m.own })
	}
	if err != nil {
		m.mu.Lock()
		m.systemErr = err.Error()
		for _, st := range m.ifaces {
			st.Up = false
		}
		m.changed()
		m.mu.Unlock()
		return ""
	}
	m.mu.Lock()
	m.systemErr = ""
	seen := map[string]bool{}
	m.order = m.order[:0]
	for _, i := range ifaces {
		seen[i.Name] = true
		m.order = append(m.order, i.Name)
		if m.ifaces[i.Name] == nil {
			m.ifaces[i.Name] = &ifaceState{}
		}
	}
	// an interface the system no longer has takes its devices with it
	for name := range m.ifaces {
		if !seen[name] {
			m.dropInterface(name)
		}
	}
	m.changed()
	m.mu.Unlock()

	var wg sync.WaitGroup
	for _, i := range ifaces {
		if !i.Running {
			m.markDown(i.Name, "not running")
			continue
		}
		wg.Add(1)
		go func(name string) {
			defer wg.Done()
			m.readInterface(ctx, name)
		}(i.Name)
	}
	wg.Wait()
	m.readNames(ctx)
	return m.readState(ctx)
}

// dropInterface forgets an interface and its devices; the caller holds mu.
func (m *Model) dropInterface(name string) {
	delete(m.ifaces, name)
	// (an interface that comes back is read as if for the first time: its devices are not new)
	delete(m.baseline, name)
	m.order = slices.DeleteFunc(m.order, func(s string) bool { return s == name })
	for k, e := range m.devices {
		if e.Interface == name {
			delete(m.devices, k)
		}
	}
}

// markDown marks an interface down: its devices stay, stale.
func (m *Model) markDown(name, why string) {
	if name == m.own && name != "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.ifaces[name]
	if st == nil {
		st = &ifaceState{}
		m.ifaces[name] = st
		m.order = append(m.order, name)
	}
	if !st.Up && st.Err == why {
		return
	}
	st.Up, st.Err = false, why
	m.changed()
}

// readInterface reads the devices of an interface and replaces what the model had of it; the
// service datapoints of a device it had are kept.
func (m *Model) readInterface(ctx context.Context, name string) {
	if name == m.own && name != "" {
		return
	}
	descs, err := m.sys.Devices(ctx, name)
	if err != nil {
		m.markDown(name, err.Error())
		return
	}
	fresh := map[string]*entry{}
	for _, d := range descs {
		if d.Parent != "" || strings.Contains(d.Address, ":") || Hidden(d.Type) {
			continue
		}
		fresh[key(name, d.Address)] = fromDescription(name, d)
	}
	for _, d := range descs {
		parent := d.Parent
		if parent == "" {
			parent, _, _ = strings.Cut(d.Address, ":")
		}
		if e := fresh[key(name, parent)]; e != nil && strings.Contains(d.Address, ":") {
			if e.Kinds == nil {
				e.Kinds = map[string]Kind{}
			}
			e.Kinds[d.Address] = Kind{Type: d.Type, Visible: flags(d)&1 != 0, AES: aes(d)}
		}
	}
	m.mu.Lock()
	for k, e := range m.devices {
		if e.Interface != name {
			continue
		}
		if n, ok := fresh[k]; ok {
			n.Service = e.Service
			n.DeleteDeferred = e.DeleteDeferred
			n.Power = e.Power
			n.New = e.New
			// a transfer goes on while the device still waits for its image
			if transferring[n.UpdateState] {
				n.Transfer = e.Transfer
			}
		} else {
			delete(m.devices, k)
		}
	}
	// what the interface has at its first reading was there before the addon looked; a device
	// that appears later was taught in since
	known := m.baseline[name]
	for k, e := range fresh {
		if _, had := m.devices[k]; known && !had {
			e.New = true
		}
		m.devices[k] = e
	}
	m.baseline[name] = true
	st := m.ifaces[name]
	if st == nil {
		st = &ifaceState{}
		m.ifaces[name] = st
		m.order = append(m.order, name)
	}
	st.Up, st.Err, st.Read = true, "", true
	m.changed()
	m.mu.Unlock()
	// then what the maintenance channels say of the power supply (a second revision)
	m.readPower(ctx, name, fresh)
}

// Paramsets is the part of the system that answers paramset descriptions from its cache
// (litesource.Client); a System that has it gives the model the devices' power parameters.
type Paramsets interface {
	ParamsetsFor(ctx context.Context, iface string, addresses []string, paramset string) (map[string]string, litesource.ParamsetCache, map[string]string, error)
}

// readPower reads the maintenance channels' VALUES descriptions of an interface's devices, in
// one call from the system's cache, and keeps their power parameters. A device whose
// description cannot be read keeps what it had.
func (m *Model) readPower(ctx context.Context, name string, fresh map[string]*entry) {
	src, ok := m.sys.(Paramsets)
	if !ok || name == Groups || !Known(name) {
		return
	}
	addresses := make([]string, 0, len(fresh))
	for _, e := range fresh {
		addresses = append(addresses, e.Address+":0")
	}
	if len(addresses) == 0 {
		return
	}
	sort.Strings(addresses)
	keys, sets, _, err := src.ParamsetsFor(ctx, name, addresses, "VALUES")
	if err != nil {
		m.logf("the maintenance descriptions of %s: %v", name, err)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	changed := false
	for _, e := range fresh {
		set, ok := sets[keys[e.Address+":0"]]
		if !ok || m.devices[key(name, e.Address)] != e {
			continue
		}
		power := []string{}
		for id := range set {
			if PowerParam(id) {
				power = append(power, id)
			}
		}
		sort.Strings(power)
		if !slices.Equal(power, e.Power) || e.Power == nil {
			e.Power, changed = power, true
		}
	}
	if changed {
		m.changed()
	}
}

// readNames reads the metadata's names, rooms and functions.
func (m *Model) readNames(ctx context.Context) {
	n, err := m.sys.Names(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil {
		m.namesErr = err.Error()
	} else {
		m.names, m.namesErr = n, ""
	}
	m.changed()
}

// readState seeds the service datapoints from the system's state store and answers the stream
// position to follow from.
func (m *Model) readState(ctx context.Context) string {
	snap, err := m.sys.State(ctx, litesource.Filter{})
	if err != nil {
		m.logf("the state store: %v", err)
		return ""
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range snap.Entries {
		m.setService(e.Interface, e.Address, e.Key, e.Value)
	}
	m.changed()
	return snap.EventID
}

// setService sets a service datapoint of a device's maintenance channel; the caller holds mu.
// It answers whether anything changed.
func (m *Model) setService(iface, address, k string, v json.RawMessage) bool {
	dev, ch, ok := strings.Cut(address, ":")
	if !ok || ch != "0" || !Service(k) {
		return false
	}
	e := m.devices[key(iface, dev)]
	if e == nil {
		return false
	}
	on := active(v)
	if e.Service[k] == on {
		return false
	}
	if on {
		if e.Service == nil {
			e.Service = map[string]bool{}
		}
		e.Service[k] = true
	} else {
		delete(e.Service, k)
	}
	return true
}

// Watch answers the live events that match, until stop is called (the function test waits on
// it). An event that finds the channel full is dropped: a watcher wants the first, not all.
func (m *Model) Watch(match func(litesource.Event) bool) (<-chan litesource.Event, func()) {
	w := &watcher{match: match, out: make(chan litesource.Event, 8)}
	m.wmu.Lock()
	m.watchers[w] = struct{}{}
	m.wmu.Unlock()
	return w.out, func() {
		m.wmu.Lock()
		delete(m.watchers, w)
		m.wmu.Unlock()
	}
}

// tell hands an event to every watcher it matches.
func (m *Model) tell(e litesource.Event) {
	m.wmu.Lock()
	defer m.wmu.Unlock()
	for w := range m.watchers {
		if w.match(e) {
			select {
			case w.out <- e:
			default:
			}
		}
	}
}

// Run keeps the model current until ctx ends: a full reading, then the event stream and the
// metadata's change stream; a resync or a lost stream reads everything again.
func (m *Model) Run(ctx context.Context) {
	for ctx.Err() == nil {
		m.follow(ctx)
		select {
		case <-ctx.Done():
		case <-time.After(m.Retry):
		}
	}
}

var errResync = errors.New("resync")

// follow is one reading and the streams after it; it returns when a stream ends.
func (m *Model) follow(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	pos := m.Refresh(ctx)
	_ = m.Save()
	m.mu.Lock()
	var since int64
	if m.names != nil {
		since = m.names.Revision
	}
	m.mu.Unlock()
	events := m.sys.Events(ctx, litesource.Filter{}, pos)
	names := m.sys.NameEvents(ctx, since)
	due := map[string]bool{}
	namesDue := false
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	arm := func() { timer.Reset(m.Debounce) }
	save := time.NewTicker(5 * time.Second)
	defer save.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-save.C:
			if err := m.Save(); err != nil {
				m.logf("the device cache: %v", err)
			}
		case msg, ok := <-events:
			if !ok {
				return
			}
			switch err := m.apply(msg, due); {
			case errors.Is(err, errResync):
				m.Refresh(ctx)
			case len(due) > 0:
				arm()
			}
		case ev, ok := <-names:
			if !ok {
				return
			}
			_ = ev
			namesDue = true
			arm()
		case <-timer.C:
			for name := range due {
				m.readInterface(ctx, name)
				delete(due, name)
			}
			if namesDue {
				namesDue = false
				m.readNames(ctx)
			}
		}
	}
}

// apply folds one message of the event stream into the model; an interface whose devices must
// be read again goes into due. It answers errResync when everything must be read again.
func (m *Model) apply(msg litesource.Message, due map[string]bool) error {
	switch msg.Type {
	case "resync":
		return errResync
	case "event", "state":
		if e := msg.Event; e != nil {
			if msg.Type == "event" {
				m.tell(*e)
			}
			m.mu.Lock()
			if m.setService(e.Interface, e.Address, e.Key, e.Value) {
				m.changed()
			}
			m.mu.Unlock()
		}
	case "interface":
		c := msg.Interface
		if c == nil {
			return nil
		}
		switch c.State {
		case "down":
			m.markDown(c.Interface, "down")
		case "removed":
			m.mu.Lock()
			m.dropInterface(c.Interface)
			m.changed()
			m.mu.Unlock()
		default: // up, restarted, added
			due[c.Interface] = true
		}
	case "newDevices", "readdedDevice", "replaceDevice":
		if c := msg.Devices; c != nil {
			due[c.Interface] = true
		}
	case "updateDevice":
		// hint 1: only the links changed - nothing the list shows
		if c := msg.Devices; c != nil && c.Hint != 1 {
			due[c.Interface] = true
		}
	case "deleteDevices":
		c := msg.Devices
		if c == nil {
			return nil
		}
		m.mu.Lock()
		gone := false
		for _, a := range c.Addresses {
			if _, ok := m.devices[key(c.Interface, a)]; ok {
				delete(m.devices, key(c.Interface, a))
				gone = true
			}
		}
		if gone {
			m.changed()
		}
		m.mu.Unlock()
	case "firmware":
		var f struct {
			Interface   string           `json:"interface"`
			Address     string           `json:"address"`
			UpdateState string           `json:"update_state"`
			Transfer    *sysapi.Transfer `json:"transfer"`
		}
		if json.Unmarshal(msg.Raw, &f) != nil {
			return nil
		}
		m.mu.Lock()
		e := m.devices[key(f.Interface, f.Address)]
		if e != nil && f.UpdateState == "" {
			f.UpdateState = e.UpdateState // a message without a state (a transfer step) keeps the known one
		}
		if e != nil && (e.UpdateState != f.UpdateState || !sameTransfer(e.Transfer, f.Transfer)) {
			e.UpdateState, e.Transfer = f.UpdateState, f.Transfer
			m.changed()
		}
		m.mu.Unlock()
	}
	return nil
}
