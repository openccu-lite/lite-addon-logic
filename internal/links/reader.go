package links

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-logic/internal/hdc"

	"github.com/openccu-lite/lite-addon-logic/internal/pace"
)

// ParamDesc is one parameter's description.
type ParamDesc = hdc.Param

// Source is the slice of the kit's client the links read through: lite-rpc's calls, the
// interface list, the metadata's names, the state store and the event stream.
type Source interface {
	Interfaces(ctx context.Context) ([]litesource.Interface, error)
	Call(ctx context.Context, iface, method string, params ...any) (json.RawMessage, error)
	Names(ctx context.Context) (*litesource.Names, error)
	State(ctx context.Context, f litesource.Filter) (*litesource.Snapshot, error)
	Events(ctx context.Context, f litesource.Filter, lastEventID string) <-chan litesource.Message
}

// ProgramRef names a Logic program.
type ProgramRef struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// RawLink is one link as getLinks answers it.
type RawLink struct {
	Sender      string `json:"SENDER"`
	Receiver    string `json:"RECEIVER"`
	Name        string `json:"NAME"`
	Description string `json:"DESCRIPTION"`
	Flags       int    `json:"FLAGS"`
}

// Reader keeps the links of every interface in memory and answers the views. It reads an
// interface's links and devices at the start, again when the event stream says its links changed
// (updateDevice with hint 1) or devices came or went, and when asked to (the page's "Reload");
// never on a timer. The LINK and MASTER paramsets it reads are kept until the interface is read
// again or the device changes.
type Reader struct {
	Lite Source
	// Own is the addon's own interface, never read.
	Own string
	// Data is homematic-device-config's data (profiles, string tables); nil: no summaries.
	Data *hdc.Data
	// Writers answers the Logic programs that write each channel, by "Interface/ADDRESS:CH".
	Writers func() map[string][]ProgramRef
	Log     func(format string, args ...any)
	// Settle is how long a burst of change hints is collected before the interface is read
	// again (1 s when zero); Retry how long a failed first read waits (10 s when zero).
	Settle time.Duration
	Retry  time.Duration
	// Pace is the addon's one pacer (cmd/logic): a plan takes its interface's turn and sends
	// each step through it, so the plans keep their gap to the programs' writes and the devices
	// area's. Nil: a pacer of the reader's own, with Gap - the pause between two writes on a
	// radio interface (300 ms when zero, none when negative).
	Pace *pace.Pacer
	Gap  time.Duration
	// Journal records the changes made through Logic (nil: none).
	Journal *Journal

	mu       sync.Mutex
	ifaces   map[string]*ifaceState
	names    []string
	revision int64
	loaded   bool
	reads    int
	// deferred are the steps waiting for a device
	deferred map[string][]deferredSteps
}

// ifaceState is what is known of one interface.
type ifaceState struct {
	links    []RawLink
	rev      string                   // the link list's revision: changes when a link comes, goes or is renamed
	channels map[string]ChannelDesc   // every device and channel by address
	devices  map[string][]ChannelDesc // a device's channels by the device's address
	err      string
	at       time.Time
	// read once and kept until the interface or the device is read again
	paramsets map[string]map[string]any       // "address|paramset" (LINK: "receiver|sender")
	descs     map[string]map[string]ParamDesc // the description key
	views     map[string]hdc.LinkView         // "sender|receiver|lang"
}

func (r *Reader) logf(format string, args ...any) {
	if r.Log != nil {
		r.Log(format, args...)
	}
}

// Revision counts the reads that changed something: the page asks again when it moved.
func (r *Reader) Revision() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.revision
}

// Reads counts the interface reads done (a test's sign of life).
func (r *Reader) Reads() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.reads
}

// Refresh reads the links and devices of one interface again, or of all ("").
func (r *Reader) Refresh(ctx context.Context, iface string) error {
	ifs, err := r.Lite.Interfaces(ctx)
	if err != nil {
		return err
	}
	var names []string
	for _, i := range ifs {
		if i.Name != r.Own {
			names = append(names, i.Name)
		}
	}
	sort.Strings(names)
	fresh := map[string]*ifaceState{}
	for _, name := range names {
		if iface != "" && name != iface {
			continue
		}
		fresh[name] = r.readInterface(ctx, name)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ifaces == nil {
		r.ifaces = map[string]*ifaceState{}
	}
	if iface == "" {
		r.ifaces = fresh
		r.loaded = true
	} else {
		for k, v := range fresh {
			r.ifaces[k] = v
		}
	}
	r.names = names
	r.revision++
	r.reads++
	return nil
}

// readInterface reads one interface's devices and links (getLinks without an address: hs485d
// answers [] for an address).
func (r *Reader) readInterface(ctx context.Context, name string) *ifaceState {
	st := &ifaceState{channels: map[string]ChannelDesc{}, devices: map[string][]ChannelDesc{}, at: time.Now(),
		paramsets: map[string]map[string]any{}, descs: map[string]map[string]ParamDesc{}, views: map[string]hdc.LinkView{}}
	raw, err := r.Lite.Call(ctx, name, "listDevices")
	var descs []ChannelDesc
	if err == nil {
		err = json.Unmarshal(raw, &descs)
	}
	if err != nil {
		st.err = err.Error()
		return st
	}
	for _, d := range descs {
		st.channels[d.Address] = d
	}
	for _, d := range descs {
		if dev, _, ok := strings.Cut(d.Address, ":"); ok {
			if p, ok := st.channels[dev]; ok {
				if d.ParentType == "" {
					d.ParentType = p.Type
				}
				if d.Firmware == "" {
					d.Firmware = p.Firmware
				}
				st.channels[d.Address] = d
			}
			st.devices[dev] = append(st.devices[dev], st.channels[d.Address])
		}
	}
	raw, err = r.Lite.Call(ctx, name, "getLinks")
	if err == nil {
		err = json.Unmarshal(raw, &st.links)
	}
	if err != nil {
		// an interface without links (VirtualDevices: no getLinks) has none
		st.links = nil
		var re *litesource.RPCError
		if !errors.As(err, &re) || re.Code == -32000 {
			st.err = err.Error()
		}
	}
	st.rev = linksRevision(st.links)
	return st
}

// linksRevision is a short digest of a link list (order does not count).
func linksRevision(links []RawLink) string {
	lines := make([]string, 0, len(links))
	for _, l := range links {
		lines = append(lines, l.Sender+"\x00"+l.Receiver+"\x00"+l.Name+"\x00"+l.Description)
	}
	sort.Strings(lines)
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:8])
}

// ensure reads everything once when nothing was read yet.
func (r *Reader) ensure(ctx context.Context) error {
	r.mu.Lock()
	loaded := r.loaded
	r.mu.Unlock()
	if loaded {
		return nil
	}
	return r.Refresh(ctx, "")
}

// Run reads every interface at the start and follows the event stream for what changes the
// links, until ctx ends.
func (r *Reader) Run(ctx context.Context) {
	settle, retry := r.Settle, r.Retry
	if settle <= 0 {
		settle = time.Second
	}
	if retry <= 0 {
		retry = 10 * time.Second
	}
	for ctx.Err() == nil {
		if err := r.Refresh(ctx, ""); err == nil {
			r.RetryWaiting(ctx)
			break
		} else if ctx.Err() == nil {
			r.logf("the links could not be read: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(retry):
		}
	}
	filter := litesource.Filter{Types: []string{"newDevices", "deleteDevices", "readdedDevice", "replaceDevice", "updateDevice", "interface", "resync"}}
	events := r.Lite.Events(ctx, filter, "")
	dirty := map[string]bool{}
	var timer <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer:
			timer = nil
			all := dirty[""]
			for iface := range dirty {
				if all && iface != "" {
					continue
				}
				if err := r.Refresh(ctx, iface); err != nil && ctx.Err() == nil {
					r.logf("the links could not be read: %v", err)
				}
				if iface == "" {
					r.RetryWaiting(ctx)
				} else {
					r.retryDeferred(ctx, iface)
				}
			}
			dirty = map[string]bool{}
		case m, open := <-events:
			if !open {
				return
			}
			if r.changed(m, dirty) && timer == nil {
				timer = time.After(settle)
			}
		}
	}
}

// RetryWaiting sends what waits for a device on every interface, for each link listed now (Run
// does it after its reads).
func (r *Reader) RetryWaiting(ctx context.Context) {
	r.mu.Lock()
	var ifaces []string
	for iface := range r.deferred {
		ifaces = append(ifaces, iface)
	}
	r.mu.Unlock()
	sort.Strings(ifaces)
	for _, iface := range ifaces {
		r.retryDeferred(ctx, iface)
	}
}

// changed notes what a stream message makes stale; true when an interface must be read again.
func (r *Reader) changed(m litesource.Message, dirty map[string]bool) bool {
	switch {
	case m.Resync != nil:
		dirty[""] = true
		return true
	case m.Interface != nil:
		if m.Interface.Interface == r.Own {
			return false
		}
		dirty[m.Interface.Interface] = true
		return true
	case m.Devices != nil:
		d := m.Devices
		if d.Interface == r.Own || d.Interface == "" {
			return false
		}
		if m.Type == "updateDevice" && d.Hint != 1 {
			// another change of a device (its paramsets): what was read of it is read anew when shown
			r.forget(d.Interface, d.Addresses)
			return false
		}
		dirty[d.Interface] = true
		return true
	}
	return false
}

// forget drops what was read of devices (their paramsets and the views of their links).
func (r *Reader) forget(iface string, addresses []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	st := r.ifaces[iface]
	if st == nil {
		return
	}
	devs := map[string]bool{}
	for _, a := range addresses {
		dev, _, _ := strings.Cut(a, ":")
		devs[dev] = true
	}
	for k := range st.paramsets {
		a, _, _ := strings.Cut(k, "|")
		if dev, _, _ := strings.Cut(a, ":"); devs[dev] {
			delete(st.paramsets, k)
		}
	}
	for k := range st.views {
		parts := strings.SplitN(k, "|", 3)
		for _, p := range parts[:2] {
			if dev, _, _ := strings.Cut(p, ":"); devs[dev] {
				delete(st.views, k)
			}
		}
	}
	r.revision++
}

// snapshot answers the interfaces' states as they are now (read-only for the caller).
func (r *Reader) snapshot() (map[string]*ifaceState, []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[string]*ifaceState, len(r.ifaces))
	for k, v := range r.ifaces {
		out[k] = v
	}
	return out, append([]string(nil), r.names...)
}

// paramset reads a paramset once per interface read: getParamset(address, key), key MASTER or the
// peer's address for a LINK paramset.
func (r *Reader) paramset(ctx context.Context, iface string, st *ifaceState, address, key string) (map[string]any, error) {
	cacheKey := address + "|" + key
	r.mu.Lock()
	v, ok := st.paramsets[cacheKey]
	r.mu.Unlock()
	if ok {
		return v, nil
	}
	raw, err := r.Lite.Call(ctx, iface, "getParamset", address, key)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = map[string]any{}
	}
	r.mu.Lock()
	st.paramsets[cacheKey] = out
	r.mu.Unlock()
	return out, nil
}

// description reads a channel's paramset description once per device type, firmware and
// channel type.
func (r *Reader) description(ctx context.Context, iface string, st *ifaceState, address, paramset string) (map[string]ParamDesc, error) {
	ch, ok := st.channels[address]
	if !ok {
		return nil, errors.New("unknown channel " + address)
	}
	key := strings.Join([]string{ch.ParentType, ch.Firmware, ch.Type, paramset}, "/")
	r.mu.Lock()
	d, ok := st.descs[key]
	r.mu.Unlock()
	if ok {
		return d, nil
	}
	raw, err := r.Lite.Call(ctx, iface, "getParamsetDescription", address, paramset)
	if err != nil {
		return nil, err
	}
	var out map[string]ParamDesc
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = map[string]ParamDesc{}
	}
	r.mu.Lock()
	st.descs[key] = out
	r.mu.Unlock()
	return out, nil
}

func hasParamset(c ChannelDesc, name string) bool {
	for _, p := range c.Paramsets {
		if p == name {
			return true
		}
	}
	return false
}

// end is a link end as homematic-device-config wants it.
func end(st *ifaceState, address string) hdc.LinkEnd {
	c := st.channels[address]
	return hdc.LinkEnd{Address: address, Type: c.Type, ParentType: c.ParentType, Firmware: c.Firmware, Group: c.Group}
}

// queries are the reads homematic-device-config's profile types may need, over the cache.
func (r *Reader) queries(ctx context.Context, iface string, st *ifaceState) hdc.Queries {
	return hdc.Queries{
		Master: func(address string) (*hdc.MasterRead, bool) {
			v, err := r.paramset(ctx, iface, st, address, "MASTER")
			if err != nil {
				return nil, false
			}
			d, _ := r.description(ctx, iface, st, address, "MASTER")
			return &hdc.MasterRead{Values: v, Description: d}, true
		},
		ChannelMode: func(address string) string {
			raw, err := r.Lite.Call(ctx, iface, "getMetadata", address, "channelMode")
			var s string
			if err != nil || json.Unmarshal(raw, &s) != nil {
				return ""
			}
			return s
		},
		LinkParamsetID: func(address string) string {
			raw, err := r.Lite.Call(ctx, iface, "getParamsetId", address, "LINK")
			var s string
			if err != nil || json.Unmarshal(raw, &s) != nil {
				return ""
			}
			return s
		},
		Linked: func(sender, receiver string) bool {
			for _, l := range st.links {
				if l.Sender == sender && l.Receiver == receiver {
					return true
				}
			}
			return false
		},
	}
}

// view answers a link's profile and summary, read once per interface read and language.
func (r *Reader) view(ctx context.Context, iface string, st *ifaceState, l RawLink, lang string) (hdc.LinkView, error) {
	key := l.Sender + "|" + l.Receiver + "|" + lang
	r.mu.Lock()
	v, ok := st.views[key]
	r.mu.Unlock()
	if ok {
		return v, nil
	}
	if r.Data == nil {
		return hdc.LinkView{Custom: true, SummaryParts: hdc.SummaryParts{Values: []string{}}}, nil
	}
	if _, known := st.channels[l.Receiver]; !known {
		return hdc.LinkView{}, errors.New("the receiver is not on the interface")
	}
	desc, err := r.description(ctx, iface, st, l.Receiver, "LINK")
	if err != nil {
		return hdc.LinkView{}, err
	}
	values, err := r.paramset(ctx, iface, st, l.Receiver, l.Sender)
	if err != nil {
		return hdc.LinkView{}, err
	}
	v = r.Data.Link(hdc.LinkRequest{Interface: iface, Sender: end(st, l.Sender), Receiver: end(st, l.Receiver),
		Description: desc, Values: values, Lang: lang, Queries: r.queries(ctx, iface, st)})
	r.mu.Lock()
	st.views[key] = v
	r.mu.Unlock()
	return v, nil
}
