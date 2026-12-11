package links

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-logic/internal/hdc"
)

// ErrNotFound says a link, a channel or an output is not there.
var ErrNotFound = errors.New("not found")

// End is one end of a link, in the user's words.
type End struct {
	Address    string   `json:"address"`
	Name       string   `json:"name,omitempty"`
	Device     string   `json:"device"`
	DeviceName string   `json:"device_name,omitempty"`
	Type       string   `json:"type"`
	DeviceType string   `json:"device_type,omitempty"`
	Rooms      []string `json:"rooms,omitempty"`
	// Letter, Output and Family are set for a virtual channel: A, B or C, the output's id (its
	// transmitter, else its first channel) and what it switches; Role where its setup gives one.
	Letter string `json:"letter,omitempty"`
	Output string `json:"output,omitempty"`
	Family string `json:"family,omitempty"`
	Role   string `json:"role,omitempty"`
	// Single is a virtual channel that is the only one of its output (nothing to combine).
	Single bool `json:"single,omitempty"`
	// Central is a virtual key of the central unit (HmIP-RCV-50 and its kin): offered as a sender
	// in expert view only.
	Central bool `json:"central,omitempty"`
}

// IsCentral says whether a device type is the central unit's (its virtual keys).
func IsCentral(deviceType string) bool { return strings.Contains(deviceType, "RCV-") }

// Row is one link of the list.
type Row struct {
	Interface   string `json:"interface"`
	Sender      End    `json:"sender"`
	Receiver    End    `json:"receiver"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	Flags       int    `json:"flags"`
	// Internal is a link inside one device (its own keys to its output).
	Internal bool `json:"internal,omitempty"`
	// Profile, Custom, Summary: what the link does, in homematic-device-config's words.
	Profile      *hdc.ProfileRef  `json:"profile,omitempty"`
	Custom       bool             `json:"custom"`
	Summary      string           `json:"summary"`
	SummaryParts hdc.SummaryParts `json:"summaryParts"`
	// Pending: the sender's or the receiver's device has not taken its configuration yet, or
	// settings Logic made wait for it are not sent yet.
	Pending bool `json:"pending,omitempty"`
	// PendingDevices are the sender's and the receiver's devices whose CONFIG_PENDING is set (the
	// page asks them live for its notice, task 98).
	PendingDevices []string `json:"pending_devices,omitempty"`

	// Programs are Logic programs that write the same channel (a hint, not an error); none where
	// the receiver is B or C of an output - a program there is part of the setup.
	Programs []ProgramRef `json:"programs,omitempty"`
	// Error says why the summary could not be read.
	Error string `json:"error,omitempty"`
}

// InterfaceInfo is one interface's read: when, and what went wrong.
type InterfaceInfo struct {
	Name   string    `json:"name"`
	ReadAt time.Time `json:"read_at"`
	Error  string    `json:"error,omitempty"`
	Links  int       `json:"links"`
	// Revision changes when a link comes, goes or is renamed: a plan names the one it was made from.
	Revision string `json:"revision"`
}

// List is the link list.
type List struct {
	Revision   int64           `json:"revision"`
	Interfaces []InterfaceInfo `json:"interfaces"`
	Links      []Row           `json:"links"`
}

// Query narrows the list.
type Query struct {
	Lang string
	// Device is "Interface/ADDRESS": only links one of its channels is on.
	Device string
	// Receivers are "Interface/ADDRESS:CH": only links into one of them.
	Receivers []string
}

// names reads the metadata's names (none when it does not answer).
func (r *Reader) namesOf(ctx context.Context) *litesource.Names {
	n, err := r.Lite.Names(ctx)
	if err != nil {
		return nil
	}
	return n
}

// endOf describes a link end.
func endOf(iface string, st *ifaceState, names *litesource.Names, address, lang string) End {
	dev, _, _ := strings.Cut(address, ":")
	c := st.channels[address]
	e := End{Address: address, Device: dev, Type: c.Type, DeviceType: c.ParentType,
		Name: names.Name(iface, address), DeviceName: names.Name(iface, dev), Rooms: names.RoomNames(iface, address, lang),
		Central: IsCentral(c.ParentType)}
	if IsVirtualReceiverType(c.Type) {
		for _, o := range VirtualOutputs(st.devices[dev]) {
			for _, ch := range o.Channels {
				if ch.Address == address {
					e.Letter, e.Output, e.Family, e.Single = ch.Letter, outputID(o), o.Family, !o.Combinable
				}
			}
		}
	}
	return e
}

// outputID is how an output is named in the routes: its transmitter, else its first channel.
func outputID(o VirtualOutput) string {
	if o.Transmitter != "" {
		return o.Transmitter
	}
	return o.Channels[0].Address
}

func inDevice(address, device string) bool {
	dev, _, _ := strings.Cut(address, ":")
	return dev == device
}

// pending reads which devices have not taken their configuration (CONFIG_PENDING on :0), by
// "Interface/DEVICE".
func (r *Reader) pending(ctx context.Context, ifaces []string) map[string]bool {
	out := map[string]bool{}
	if len(ifaces) == 0 {
		return out
	}
	snap, err := r.Lite.State(ctx, litesource.Filter{Interfaces: ifaces, Keys: []string{"CONFIG_PENDING"}})
	if err != nil {
		return out
	}
	for _, e := range snap.Entries {
		if b, ok := e.Bool(); ok && b && e.Key == "CONFIG_PENDING" {
			out[e.Interface+"/"+e.Device()] = true
		}
	}
	return out
}

func (r *Reader) writers() map[string][]ProgramRef {
	if r.Writers == nil {
		return map[string][]ProgramRef{}
	}
	return r.Writers()
}

// List answers the links of every interface (or those the query names), the sender's and the
// receiver's names, what each link does and its marks.
func (r *Reader) List(ctx context.Context, q Query) (*List, error) {
	if err := r.ensure(ctx); err != nil {
		return nil, err
	}
	states, order := r.snapshot()
	names := r.namesOf(ctx)
	writers := r.writers()
	out := &List{Revision: r.Revision(), Interfaces: []InterfaceInfo{}, Links: []Row{}}
	devIface, devAddr, _ := strings.Cut(q.Device, "/")
	receivers := map[string]bool{}
	for _, c := range q.Receivers {
		receivers[c] = true
	}
	pending := r.pending(ctx, order)
	roles := map[string]string{} // output channel -> role, worked out once per call
	for _, iface := range order {
		st := states[iface]
		if st == nil {
			continue
		}
		out.Interfaces = append(out.Interfaces, InterfaceInfo{Name: iface, ReadAt: st.at, Error: st.err, Links: len(st.links), Revision: st.rev})
		waiting := r.waiting(iface)
		if q.Device != "" && iface != devIface {
			continue
		}
		for _, l := range st.links {
			if q.Device != "" && !inDevice(l.Sender, devAddr) && !inDevice(l.Receiver, devAddr) {
				continue
			}
			if len(receivers) > 0 && !receivers[iface+"/"+l.Receiver] {
				continue
			}
			row := Row{Interface: iface, Name: l.Name, Description: l.Description, Flags: l.Flags,
				Sender: endOf(iface, st, names, l.Sender, q.Lang), Receiver: endOf(iface, st, names, l.Receiver, q.Lang)}
			row.Internal = row.Sender.Device == row.Receiver.Device
			for _, dev := range []string{row.Sender.Device, row.Receiver.Device} {
				if pending[iface+"/"+dev] && !slices.Contains(row.PendingDevices, dev) {
					row.PendingDevices = append(row.PendingDevices, dev)
				}
			}
			row.Pending = len(row.PendingDevices) > 0 || waiting[l.Sender+"|"+l.Receiver]
			if v, err := r.view(ctx, iface, st, l, q.Lang); err != nil {
				row.Error = err.Error()
				row.Custom = true
				row.SummaryParts = hdc.SummaryParts{Values: []string{}}
			} else {
				row.Profile, row.Custom, row.Summary, row.SummaryParts = v.Detected, v.Custom, v.Summary, v.SummaryParts
			}
			if row.Receiver.Letter == "" || row.Receiver.Letter == "A" {
				row.Programs = writers[iface+"/"+l.Receiver]
			}
			if row.Receiver.Letter != "" && row.Receiver.Letter != "A" {
				key := iface + "/" + l.Receiver
				role, ok := roles[key]
				if !ok {
					if o, err := r.Output(ctx, iface, row.Receiver.Output, q.Lang); err == nil {
						for _, ch := range o.Channels {
							roles[iface+"/"+ch.Address] = ch.Role
						}
					}
					role = roles[key]
				}
				row.Receiver.Role = role
			}
			out.Links = append(out.Links, row)
		}
	}
	return out, nil
}

// Detail is one link with everything the page's engine needs to show its profile and values.
type Detail struct {
	Row
	// SenderEnd and ReceiverEnd are the ends as homematic-device-config's LinkEnd.
	SenderEnd   hdc.LinkEnd   `json:"sender_end"`
	ReceiverEnd hdc.LinkEnd   `json:"receiver_end"`
	Types       hdc.LinkTypes `json:"types"`
	// ReceiverParamset is the receiver's LINK paramset with the sender as the peer; SenderParamset
	// the sender's with the receiver (where the sender has one).
	ReceiverParamset *Paramset `json:"receiver_paramset"`
	SenderParamset   *Paramset `json:"sender_paramset,omitempty"`
	// Queries are the answers to the engine's LinkTypeQueries, as data.
	Queries QueryAnswers `json:"queries"`
	// LinksRevision is the interface's link list this was read from: a plan names it.
	LinksRevision string `json:"links_revision"`
	// New: the link is not made yet (Draft); the values are the description's defaults.
	New bool `json:"new,omitempty"`
}

// Paramset is a paramset with its description.
type Paramset struct {
	Values      map[string]any       `json:"values"`
	Description map[string]ParamDesc `json:"description"`
}

// QueryAnswers are the reads the engine's LinkTypeQueries may ask, as data (homematic-device-
// config's conformance shape).
type QueryAnswers struct {
	Master         map[string]Paramset `json:"master"`
	ChannelMode    map[string]string   `json:"channelMode"`
	LinkParamsetID map[string]string   `json:"linkParamsetId"`
	Linked         [][2]string         `json:"linked"`
}

// Link answers one link.
func (r *Reader) Link(ctx context.Context, iface, sender, receiver, lang string) (*Detail, error) {
	if err := r.ensure(ctx); err != nil {
		return nil, err
	}
	states, _ := r.snapshot()
	st := states[iface]
	if st == nil {
		return nil, ErrNotFound
	}
	var link *RawLink
	for i := range st.links {
		if st.links[i].Sender == sender && st.links[i].Receiver == receiver {
			link = &st.links[i]
		}
	}
	if link == nil {
		return nil, ErrNotFound
	}
	list, err := r.List(ctx, Query{Lang: lang, Device: iface + "/" + strings.SplitN(receiver, ":", 2)[0], Receivers: []string{iface + "/" + receiver}})
	if err != nil {
		return nil, err
	}
	d := newDetail(st, sender, receiver)
	for _, row := range list.Links {
		if row.Sender.Address == sender {
			d.Row = row
		}
	}
	desc, err := r.description(ctx, iface, st, receiver, "LINK")
	if err != nil {
		return nil, err
	}
	values, err := r.paramset(ctx, iface, st, receiver, sender)
	if err != nil {
		return nil, err
	}
	d.ReceiverParamset = &Paramset{Values: values, Description: desc}
	if c, ok := st.channels[sender]; ok && hasParamset(c, "LINK") {
		if v, err := r.paramset(ctx, iface, st, sender, receiver); err == nil && len(v) > 0 {
			sd, _ := r.description(ctx, iface, st, sender, "LINK")
			d.SenderParamset = &Paramset{Values: v, Description: sd}
		}
	}
	r.answerQueries(ctx, iface, st, d)
	return d, nil
}

func newDetail(st *ifaceState, sender, receiver string) *Detail {
	return &Detail{SenderEnd: end(st, sender), ReceiverEnd: end(st, receiver), LinksRevision: st.rev,
		Queries: QueryAnswers{Master: map[string]Paramset{}, ChannelMode: map[string]string{}, LinkParamsetID: map[string]string{}, Linked: [][2]string{}}}
}

// answerQueries fills in the profile types and what the engine's LinkTypeQueries ask.
func (r *Reader) answerQueries(ctx context.Context, iface string, st *ifaceState, d *Detail) {
	sender, receiver := d.SenderEnd.Address, d.ReceiverEnd.Address
	q := r.queries(ctx, iface, st)
	d.Types = hdc.ProfileTypes(iface, d.ReceiverEnd, d.SenderEnd, q)
	for _, a := range []string{sender, receiver} {
		if m, ok := q.Master(a); ok {
			d.Queries.Master[a] = Paramset{Values: m.Values, Description: m.Description}
		}
	}
	d.Queries.ChannelMode[receiver] = q.ChannelMode(receiver)
	if !strings.HasPrefix(iface, "HmIP") {
		d.Queries.LinkParamsetID[receiver] = q.LinkParamsetID(receiver)
	}
	if g := d.SenderEnd.Group; g != "" && q.Linked(g, receiver) {
		d.Queries.Linked = append(d.Queries.Linked, [2]string{g, receiver})
	}
}

// ErrNoPair says two channels cannot be linked (their roles do not meet, or one is no channel).
var ErrNoPair = errors.New("these channels cannot be linked")

// Draft answers what the editor needs for a link that is not made yet: both ends, the receiver's
// (and the sender's) LINK description with its defaults as the values, the profile types and the
// engine's reads. A pair that is linked already answers the link itself.
func (r *Reader) Draft(ctx context.Context, iface, sender, receiver, lang string) (*Detail, error) {
	if err := r.ensure(ctx); err != nil {
		return nil, err
	}
	states, _ := r.snapshot()
	st := states[iface]
	if st == nil || iface == r.Own {
		return nil, ErrNotFound
	}
	if _, ok := linkedIn(st, pair{sender, receiver}); ok {
		return r.Link(ctx, iface, sender, receiver, lang)
	}
	sc, ok1 := st.channels[sender]
	rc, ok2 := st.channels[receiver]
	if !ok1 || !ok2 {
		return nil, ErrNotFound
	}
	if sender == receiver || !strings.Contains(sender, ":") || !strings.Contains(receiver, ":") || !rolesMeet(sc.SourceRoles, rc.TargetRoles) {
		return nil, ErrNoPair
	}
	names := r.namesOf(ctx)
	d := newDetail(st, sender, receiver)
	d.New = true
	d.Row = Row{Interface: iface, Sender: endOf(iface, st, names, sender, lang), Receiver: endOf(iface, st, names, receiver, lang),
		Custom: true, SummaryParts: hdc.SummaryParts{Values: []string{}}}
	d.Internal = d.Sender.Device == d.Receiver.Device
	desc, err := r.description(ctx, iface, st, receiver, "LINK")
	if err != nil {
		return nil, err
	}
	d.ReceiverParamset = &Paramset{Values: defaults(desc), Description: desc}
	if hasParamset(sc, "LINK") {
		if sd, err := r.description(ctx, iface, st, sender, "LINK"); err == nil && len(sd) > 0 {
			d.SenderParamset = &Paramset{Values: defaults(sd), Description: sd}
		}
	}
	r.answerQueries(ctx, iface, st, d)
	return d, nil
}

// defaults are a description's DEFAULT values (an enum's as its index).
func defaults(desc map[string]ParamDesc) map[string]any {
	out := map[string]any{}
	for name, d := range desc {
		if d.Default == nil {
			continue
		}
		if c, err := coerce(ParamDesc{Type: d.Type, ValueList: d.ValueList, Special: d.Special}, d.Default); err == nil {
			out[name] = c
		} else {
			out[name] = d.Default
		}
	}
	return out
}

// Senders answers the channels that can be the sender of a link: a link source role and a
// partner with a matching target role on the same interface.
func (r *Reader) Senders(ctx context.Context, lang string) ([]Candidate, error) {
	if err := r.ensure(ctx); err != nil {
		return nil, err
	}
	states, order := r.snapshot()
	names := r.namesOf(ctx)
	out := []Candidate{}
	for _, iface := range order {
		st := states[iface]
		if st == nil {
			continue
		}
		targets := map[string]bool{}
		for a, c := range st.channels {
			if strings.Contains(a, ":") {
				for role := range roles(c.TargetRoles) {
					targets[role] = true
				}
			}
		}
		for a, c := range st.channels {
			if !strings.Contains(a, ":") || c.SourceRoles == "" {
				continue
			}
			meet := false
			for role := range roles(c.SourceRoles) {
				meet = meet || targets[role]
			}
			if meet {
				out = append(out, Candidate{End: endOf(iface, st, names, a, lang), Interface: iface, Identity: identityOf(iface, c)})
			}
		}
	}
	sortCandidates(out)
	return out, nil
}

func sortCandidates(out []Candidate) {
	sort.Slice(out, func(a, b int) bool {
		x, y := strings.ToLower(out[a].DeviceName+" "+out[a].Name), strings.ToLower(out[b].DeviceName+" "+out[b].Name)
		if x != y {
			return x < y
		}
		if out[a].Interface != out[b].Interface {
			return out[a].Interface < out[b].Interface
		}
		return channelLess(out[a].Address, out[b].Address)
	})
}

// Candidate is a possible partner of a channel.
type Candidate struct {
	End
	Interface string `json:"interface"`
	// Profiles says homematic-device-config has profiles for the pair (else only "expert").
	Profiles bool `json:"profiles"`
	// Identity is the channel's LINK paramset description identity - interface, device type,
	// firmware and channel type (the description cache's key): several senders or several
	// receivers of one plan must share it, as homematic-manager's multi-apply asks (the same
	// parameter can mean something else on another firmware).
	Identity string `json:"identity"`
}

func identityOf(iface string, c ChannelDesc) string {
	return strings.Join([]string{iface, c.ParentType, c.Firmware, c.Type}, "/")
}

func roles(s string) map[string]bool {
	out := map[string]bool{}
	for _, r := range strings.Fields(s) {
		out[r] = true
	}
	return out
}

func rolesMeet(source, target string) bool {
	t := roles(target)
	for r := range roles(source) {
		if t[r] {
			return true
		}
	}
	return false
}

// Candidates answers the channels a sender can be linked to (or the senders of a receiver):
// matching link roles, on the same interface, not linked with it yet.
func (r *Reader) Candidates(ctx context.Context, channel string, asSender bool, lang string) ([]Candidate, error) {
	if err := r.ensure(ctx); err != nil {
		return nil, err
	}
	iface, address, ok := strings.Cut(channel, "/")
	states, _ := r.snapshot()
	st := states[iface]
	if !ok || st == nil {
		return nil, ErrNotFound
	}
	self, ok := st.channels[address]
	if !ok || !strings.Contains(address, ":") {
		return nil, ErrNotFound
	}
	linked := map[string]bool{}
	for _, l := range st.links {
		if asSender && l.Sender == address {
			linked[l.Receiver] = true
		}
		if !asSender && l.Receiver == address {
			linked[l.Sender] = true
		}
	}
	names := r.namesOf(ctx)
	q := r.queries(ctx, iface, st)
	out := []Candidate{}
	for a, c := range st.channels {
		if a == address || !strings.Contains(a, ":") || linked[a] {
			continue
		}
		var meet bool
		var send, recv string
		if asSender {
			meet, send, recv = rolesMeet(self.SourceRoles, c.TargetRoles), address, a
		} else {
			meet, send, recv = rolesMeet(c.SourceRoles, self.TargetRoles), a, address
		}
		if !meet {
			continue
		}
		cand := Candidate{End: endOf(iface, st, names, a, lang), Interface: iface, Identity: identityOf(iface, c)}
		if r.Data != nil {
			t := hdc.ProfileTypes(iface, end(st, recv), end(st, send), q)
			for _, p := range r.Data.ProfilesFor(t.ReceiverType, t.SenderType) {
				if p.ID != hdc.ExpertProfileID {
					cand.Profiles = true
				}
			}
		}
		out = append(out, cand)
	}
	sortCandidates(out)
	return out, nil
}

func channelLess(a, b string) bool {
	da, _, _ := strings.Cut(a, ":")
	db, _, _ := strings.Cut(b, ":")
	if da != db {
		return da < db
	}
	return (ChannelDesc{Address: a}).index() < (ChannelDesc{Address: b}).index()
}
