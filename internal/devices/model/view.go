package model

import (
	"context"
	"sort"
	"strings"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/sysapi"
)

// Device is one device as the page lists it.
type Device struct {
	// ID is the device's key, "<interface>/<address>": every action names the device by it.
	ID        string `json:"id"`
	Interface string `json:"interface"`
	Address   string `json:"address"`
	Type      string `json:"type"`
	// Name is the device's name in the metadata; "" when it has none (the page then shows the
	// type and the device is in the Posteingang).
	Name string `json:"name"`
	// New: the device was taught in since the addon first read its interface and has no name
	// yet - it is in the inbox. A device that was there at the first reading never is.
	New      bool   `json:"new,omitempty"`
	Firmware string `json:"firmware"`
	// AvailableFirmware and UpdateState are the description's AVAILABLE_FIRMWARE and
	// FIRMWARE_UPDATE_STATE; Update says a firmware update is available.
	AvailableFirmware string `json:"available_firmware,omitempty"`
	UpdateState       string `json:"update_state,omitempty"`
	Update            bool   `json:"update"`
	// Transfer is an HmIP device's background transfer, from the system's `firmware` message.
	Transfer *sysapi.Transfer `json:"transfer,omitempty"`
	// Rooms and Functions are the enum paths (room/…, function/…) of the device and its
	// channels, each once, sorted.
	Rooms     []string `json:"rooms"`
	Functions []string `json:"functions"`
	// Messages are the active service datapoints of its maintenance channel, sorted.
	Messages []string `json:"messages"`
	Channels int      `json:"channels"`
	// ChannelList are its visible channels but the maintenance channel, in order, each with
	// its own name, rooms and functions (the Posteingang names them with the device).
	ChannelList []Channel `json:"channel_list"`
	// Test is the function test the device offers: "switch" or "dimmer" (an actuator channel is
	// switched and switched back), "sensor" (a message of the device is waited for), "" none.
	Test string `json:"test,omitempty"`
	// Group: a group of the VirtualDevices interface (a heating group); Foreign: a device of an
	// interface the normal list does not show (an addon's, CUxD).
	Group   bool `json:"group,omitempty"`
	Foreign bool `json:"foreign,omitempty"`
	// Stale: its interface is down, the device is the last reading's.
	Stale bool `json:"stale,omitempty"`
	// TransmitMode is the WebUI's "Übertragungsmodus": "secured" (HmIP always, a Homematic device
	// with a channel on AES), "standard" (a Homematic device without), "" where the WebUI says none.
	TransmitMode string `json:"transmit_mode,omitempty"`
	// DeleteDeferred: the device is deleted once it is reachable again; the delete can be
	// cancelled until then.
	DeleteDeferred bool `json:"delete_deferred,omitempty"`
	// Thumb and Picture are the system's pictures of the type (50 and 250 pixels) relative to
	// the addon's img/ route; Description is the type's description by language.
	Thumb       string            `json:"thumb,omitempty"`
	Picture     string            `json:"picture,omitempty"`
	Description map[string]string `json:"description,omitempty"`
	// RxMode, ChannelTypes and PowerParams are what the config-pending notice needs to say what
	// to do: the description's RX_MODE, the types of its channels but the maintenance channel
	// (each once, sorted), and the maintenance channel's power parameters (PowerParam; null
	// while they are not known, [] for a device without any).
	RxMode       *int     `json:"rx_mode,omitempty"`
	ChannelTypes []string `json:"channel_types"`
	PowerParams  []string `json:"power_params"`
}

// Channel is a channel of a device as the Posteingang shows it.
type Channel struct {
	Address   string   `json:"address"`
	Index     int      `json:"index"`
	Name      string   `json:"name"`
	Rooms     []string `json:"rooms"`
	Functions []string `json:"functions"`
}

// Interface is an interface as the page sees it.
type Interface struct {
	Name string `json:"name"`
	Up   bool   `json:"up"`
	// Error is why its devices could not be read.
	Error string `json:"error,omitempty"`
	// Cached: its devices are the cache file's, not read since the addon started.
	Cached  bool `json:"cached,omitempty"`
	Devices int  `json:"devices"`
}

// Node is a room or a function: its enum path and its name by language (a nested room's name
// carries its parent's: "EG › Bad").
type Node struct {
	ID   string            `json:"id"`
	Name map[string]string `json:"name"`
	// Own is the node's own name by language, without its parent's (the editor renames it).
	Own map[string]string `json:"own"`
}

// View is the model as the page loads it.
type View struct {
	Revision   int64       `json:"revision"`
	Devices    []Device    `json:"devices"`
	Interfaces []Interface `json:"interfaces"`
	Rooms      []Node      `json:"rooms"`
	Functions  []Node      `json:"functions"`
	// NamesError: the metadata could not be read; SystemError: the system's interface list
	// could not be read (every device is then the last reading's).
	NamesError  string `json:"names_error,omitempty"`
	SystemError string `json:"system_error,omitempty"`
}

// updating are the update states that mean a newer firmware waits for the device.
var updating = map[string]bool{"NEW_FIRMWARE_AVAILABLE": true, "LIVE_NEW_FIRMWARE_AVAILABLE": true, "READY_FOR_UPDATE": true, "DO_UPDATE_PENDING": true, "PERFORMING_UPDATE": true}

// hasUpdate says whether a device has a firmware update waiting.
func hasUpdate(e *entry) bool {
	if updating[e.UpdateState] || e.Service["UPDATE_PENDING"] {
		return true
	}
	if e.UpdateState == "" && e.AvailableFirmware != "" && e.AvailableFirmware != "0.0.0" {
		return newer(e.AvailableFirmware, e.Firmware)
	}
	return false
}

// newer compares two dotted versions number by number ("1.10.2" > "1.9"); a version a device
// gives only as major.minor is compared on those.
func newer(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	n := len(pa)
	if len(pb) < n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		x, y := num(pa[i]), num(pb[i])
		if x != y {
			return x > y
		}
	}
	return false
}

func num(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// View answers the model as the page shows it, sorted by name (a device without one by its
// type and address).
func (m *Model) View(ctx context.Context) View {
	m.mu.Lock()
	v := View{Revision: m.rev, Devices: make([]Device, 0, len(m.devices)), NamesError: m.namesErr, SystemError: m.systemErr}
	names := m.names
	count := map[string]int{}
	types := map[string]bool{}
	for _, e := range m.devices {
		st := m.ifaces[e.Interface]
		d := Device{
			ID: key(e.Interface, e.Address), Interface: e.Interface, Address: e.Address, Type: e.Type,
			Firmware: e.Firmware, AvailableFirmware: e.AvailableFirmware, UpdateState: e.UpdateState, Update: hasUpdate(e), Transfer: e.Transfer,
			Channels: len(e.Channels), Group: e.Interface == Groups, Foreign: !Known(e.Interface),
			Stale: st == nil || !st.Up || m.systemErr != "", DeleteDeferred: e.DeleteDeferred,
			Rooms: []string{}, Functions: []string{}, Messages: []string{},
		}
		for k := range e.Service {
			d.Messages = append(d.Messages, k)
		}
		d.ChannelList = channelList(names, e)
		d.TransmitMode = transmitMode(e)
		d.RxMode, d.ChannelTypes, d.PowerParams = e.RxMode, channelTypes(e), e.Power
		if !d.Group && !d.Foreign {
			d.Test, _, _ = TestOf(e.Channels, e.Kinds)
		}
		sort.Strings(d.Messages)
		if names != nil {
			d.Name = names.Name(e.Interface, e.Address)
			d.Rooms, d.Functions = memberships(names, e)
		}
		d.New = e.New && d.Name == "" && !d.Group
		count[e.Interface]++
		types[e.Type] = true
		v.Devices = append(v.Devices, d)
	}
	for _, name := range m.order {
		st := m.ifaces[name]
		if st == nil {
			continue
		}
		v.Interfaces = append(v.Interfaces, Interface{Name: name, Up: st.Up && m.systemErr == "", Error: st.Err, Cached: !st.Read, Devices: count[name]})
	}
	m.mu.Unlock()

	if v.Interfaces == nil {
		v.Interfaces = []Interface{}
	}
	v.Rooms, v.Functions = nodes(names, "room"), nodes(names, "function")
	if m.catalog != nil {
		list := make([]string, 0, len(types))
		for t := range types {
			list = append(list, t)
		}
		sort.Strings(list)
		if data := m.catalog.Data(ctx, list...); data != nil {
			for i := range v.Devices {
				if e, ok := data.Lookup(v.Devices[i].Type); ok {
					v.Devices[i].Thumb, v.Devices[i].Picture = e.Thumb, e.Picture
					if len(e.Description) > 0 {
						v.Devices[i].Description = e.Description
					}
				}
			}
		}
	}
	sort.SliceStable(v.Devices, func(a, b int) bool {
		x, y := v.Devices[a], v.Devices[b]
		nx, ny := strings.ToLower(sortName(x)), strings.ToLower(sortName(y))
		if nx != ny {
			return nx < ny
		}
		return x.ID < y.ID
	})
	return v
}

func sortName(d Device) string {
	if d.Name != "" {
		return d.Name
	}
	return d.Type + " " + d.Address
}

// Device answers one device of the view, by its key.
func (m *Model) Device(ctx context.Context, id string) (Device, bool) {
	for _, d := range m.View(ctx).Devices {
		if d.ID == id {
			return d, true
		}
	}
	return Device{}, false
}

// transmitMode answers the WebUI's "Übertragungsmodus" of a device.
func transmitMode(e *entry) string {
	switch e.Interface {
	case HmIPRF:
		return "secured"
	case BidCosRF:
		for _, k := range e.Kinds {
			if k.AES {
				return "secured"
			}
		}
		return "standard"
	}
	return ""
}

// channelList answers the visible channels of a device but :0, in the description's order.
func channelList(n *litesource.Names, e *entry) []Channel {
	out := []Channel{}
	for _, c := range e.Channels {
		idx, ok := Index(c)
		if !ok || idx == 0 || (e.Kinds != nil && !e.Kinds[c].Visible) {
			continue
		}
		ch := Channel{Address: c, Index: idx, Rooms: []string{}, Functions: []string{}}
		if n != nil {
			if o, ok := n.Objects[e.Interface+"."+c]; ok {
				ch.Name = o.Name
				ch.Rooms, ch.Functions = nonNil(o.Rooms()), nonNil(o.Functions())
			}
		}
		out = append(out, ch)
	}
	return out
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// Index answers a channel address's number ("ABC:3" → 3).
func Index(address string) (int, bool) {
	_, n, ok := strings.Cut(address, ":")
	if !ok || n == "" {
		return 0, false
	}
	i := 0
	for _, c := range n {
		if c < '0' || c > '9' {
			return 0, false
		}
		i = i*10 + int(c-'0')
	}
	return i, true
}

// The channel types a function test switches, and the datapoint it switches.
var actuators = map[string][2]string{
	"SWITCH": {"switch", "STATE"}, "SWITCH_VIRTUAL_RECEIVER": {"switch", "STATE"},
	"DIMMER": {"dimmer", "LEVEL"}, "DIMMER_VIRTUAL_RECEIVER": {"dimmer", "LEVEL"},
}

// TestOf answers the function test of a device by its channels: the first visible switch or
// dimmer channel is switched ("switch"/"dimmer", the channel, the datapoint); a device with other
// visible channels waits for a message ("sensor"); one with none offers no test.
func TestOf(channels []string, kinds map[string]Kind) (kind, channel, datapoint string) {
	others := false
	for _, c := range channels {
		k := kinds[c]
		if idx, ok := Index(c); !ok || idx == 0 || !k.Visible {
			continue
		}
		if a, ok := actuators[k.Type]; ok {
			return a[0], c, a[1]
		}
		others = true
	}
	if others {
		return "sensor", "", ""
	}
	return "", "", ""
}

// Target is what an action on a device needs to know of it: its channels with their kinds and
// the metadata objects of the device and its channels (those that exist).
type Target struct {
	Interface, Address, Type string
	Channels                 []string
	Kinds                    map[string]Kind
	Objects                  map[string]litesource.MetaObject
	Group, Foreign           bool
}

// Target answers a device by its key.
func (m *Model) Target(id string) (Target, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.devices[id]
	if e == nil {
		return Target{}, false
	}
	t := Target{Interface: e.Interface, Address: e.Address, Type: e.Type, Channels: append([]string(nil), e.Channels...),
		Kinds: map[string]Kind{}, Objects: map[string]litesource.MetaObject{}, Group: e.Interface == Groups, Foreign: !Known(e.Interface)}
	for k, v := range e.Kinds {
		t.Kinds[k] = v
	}
	if m.names != nil {
		for _, a := range append([]string{e.Address}, e.Channels...) {
			if o, ok := m.names.Objects[e.Interface+"."+a]; ok {
				t.Objects[e.Interface+"."+a] = o
			}
		}
	}
	return t, true
}

// memberships answers the rooms and functions of a device and its channels, each once, sorted.
func memberships(n *litesource.Names, e *entry) (rooms, functions []string) {
	r, f := map[string]bool{}, map[string]bool{}
	add := func(address string) {
		o := n.Objects[e.Interface+"."+address]
		for _, p := range o.Rooms() {
			r[p] = true
		}
		for _, p := range o.Functions() {
			f[p] = true
		}
	}
	add(e.Address)
	for _, c := range e.Channels {
		add(c)
	}
	return sorted(r), sorted(f)
}

func sorted(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// nodes flattens an enum's tree ("room", "function") into its nodes, each named by language,
// a nested node's name after its parent's.
func nodes(n *litesource.Names, enum string) []Node {
	out := []Node{}
	snap := n.Snapshot()
	if snap == nil {
		return out
	}
	var walk func(prefix string, parent map[string]string, list []litesource.MetaNode)
	walk = func(prefix string, parent map[string]string, list []litesource.MetaNode) {
		for _, node := range list {
			id := prefix + "/" + node.ID
			name, own := map[string]string{}, map[string]string{}
			for _, lang := range []string{"de", "en"} {
				s := node.Name.In(lang)
				if s == "" {
					s = node.ID
				}
				own[lang] = s
				if p := parent[lang]; p != "" {
					s = p + " › " + s
				}
				name[lang] = s
			}
			out = append(out, Node{ID: id, Name: name, Own: own})
			walk(id, name, node.Children)
		}
	}
	walk(enum, nil, snap.Enums[enum].Tree)
	return out
}

// Meta answers the metadata as the model last read it (nil before the first reading).
func (m *Model) Meta() *litesource.MetaSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.names.Snapshot()
}

// channelTypes are the types of a device's channels but the maintenance channel, each once, sorted.
func channelTypes(e *entry) []string {
	seen := map[string]bool{}
	out := []string{}
	for addr, k := range e.Kinds {
		if strings.HasSuffix(addr, ":0") || k.Type == "" || seen[k.Type] {
			continue
		}
		seen[k.Type] = true
		out = append(out, k.Type)
	}
	sort.Strings(out)
	return out
}
