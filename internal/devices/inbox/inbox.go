// Package inbox is the Posteingang's write (decision D-14, plan §9.3): a new device - one without
// a name in the metadata - gets its name, room and function, and optionally its channels take
// them over; "Fertig" writes it, and the device has left the Posteingang because it has a name now.
//
// The naming follows the CCU WebUI and homematic-manager: a device left without a name gets the
// WebUI's default "<type> <serial number>", its maintenance channel "<name>:0", and with
// inheritance every channel "<name>:<n>" - unless the user named that channel himself (a name
// that is neither empty, nor the WebUI's default, nor the device's former name with ":<n>").
// Rooms and functions go on the device and, with inheritance, on its channels (never on :0, as
// the WebUI never files it); a channel may have its own. One write is one revision of the
// metadata (objects:bulk), all or nothing, and remembers what it changed so it can be undone
// from the notice that confirms it.
package inbox

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/metawrite"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/model"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/undo"
)

// Item is what the Posteingang sends for one device.
type Item struct {
	// ID is the device's key, "<interface>/<address>".
	ID string `json:"id"`
	// Name is the device's name; "" keeps the WebUI's default "<type> <serial number>".
	Name string `json:"name"`
	// Room and Function are an enum path (room/…, function/…), "" for none, nil to leave the
	// memberships as they are.
	Room     *string `json:"room"`
	Function *string `json:"function"`
	// Inherit: the channels take the device's name, room and function.
	Inherit bool `json:"inherit"`
	// Channels are a channel's own values, by its number; they win over what it inherits.
	Channels map[string]ChannelItem `json:"channels"`
}

// ChannelItem is a channel's own name, room and function (as Item's; "" name: none of its own).
type ChannelItem struct {
	Name     string  `json:"name"`
	Room     *string `json:"room"`
	Function *string `json:"function"`
}

// Writer is the metadata's write (metawrite.Client).
type Writer interface {
	Bulk(ctx context.Context, set map[string]metawrite.Patch, del []string) (int64, error)
}

// Devices answers a device's target (model.Model).
type Devices interface {
	Target(id string) (model.Target, bool)
}

// ErrUnknown is an item whose device the model does not have.
var ErrUnknown = errors.New("unknown device")

// ErrInvalid is an item that names a room or function by a path outside its enum.
var ErrInvalid = errors.New("invalid room or function")

// Default answers the WebUI's name of an unnamed device or channel: "<type> <address>".
func Default(typ, address string) string { return typ + " " + address }

// Plan answers the objects an item writes, and the undo of it: for every object it touches, the
// object as it was (to write back) or that it did not exist (to delete).
func Plan(t model.Target, it Item) (set map[string]metawrite.Patch, undo Undo, err error) {
	if !validPath(it.Room, "room/") || !validPath(it.Function, "function/") {
		return nil, Undo{}, ErrInvalid
	}
	for _, c := range it.Channels {
		if !validPath(c.Room, "room/") || !validPath(c.Function, "function/") {
			return nil, Undo{}, ErrInvalid
		}
	}
	ref := func(a string) string { return t.Interface + "." + a }
	old := t.Objects[ref(t.Address)].Name
	name := strings.TrimSpace(it.Name)
	if name == "" {
		name = old
	}
	if name == "" {
		name = Default(t.Type, t.Address)
	}
	set = map[string]metawrite.Patch{}
	put := func(address, n string, enums *[]string) {
		if n == "" && enums == nil {
			return
		}
		p := metawrite.Patch{Enums: enums}
		if n != "" {
			p.Name = &n
		} else if _, ok := t.Objects[ref(address)]; !ok {
			// a new object needs a name: the WebUI's default
			d := Default(t.Type, address)
			p.Name = &d
		}
		set[ref(address)] = p
	}
	put(t.Address, name, memberships(t.Objects[ref(t.Address)].Enums, it.Room, it.Function))
	for _, c := range t.Channels {
		idx, ok := model.Index(c)
		if !ok {
			continue
		}
		if idx == 0 {
			put(c, name+":0", nil)
			continue
		}
		own := it.Channels[strconv.Itoa(idx)]
		cur := t.Objects[ref(c)]
		n := strings.TrimSpace(own.Name)
		if n == "" && it.Inherit && overwritable(cur.Name, t.Type, c, old, idx) {
			n = name + ":" + strconv.Itoa(idx)
		}
		room, fn := own.Room, own.Function
		if it.Inherit {
			if room == nil {
				room = it.Room
			}
			if fn == nil {
				fn = it.Function
			}
		}
		put(c, n, memberships(cur.Enums, room, fn))
	}
	return set, undoOf(t, set), nil
}

func validPath(p *string, prefix string) bool {
	return p == nil || *p == "" || (strings.HasPrefix(*p, prefix) && len(*p) > len(prefix))
}

// overwritable says whether inheritance may name a channel: it has no name, the WebUI's default,
// its bare address, or the device's former name with its number.
func overwritable(cur, typ, address, old string, idx int) bool {
	return cur == "" || cur == Default(typ, address) || cur == address || (old != "" && cur == old+":"+strconv.Itoa(idx))
}

// memberships answers the enums an object gets: its own without the rooms (functions) when a
// room (function) is given, plus that one; nil when neither is given.
func memberships(cur []string, room, fn *string) *[]string {
	if room == nil && fn == nil {
		return nil
	}
	out := []string{}
	for _, p := range cur {
		if (room != nil && strings.HasPrefix(p, "room/")) || (fn != nil && strings.HasPrefix(p, "function/")) {
			continue
		}
		out = append(out, p)
	}
	for _, p := range []*string{room, fn} {
		if p != nil && *p != "" && !slices.Contains(out, *p) {
			out = append(out, *p)
		}
	}
	slices.Sort(out)
	return &out
}

// Undo is the write that takes a Posteingang write back.
type Undo struct {
	Set    map[string]metawrite.Patch
	Delete []string
}

// Inbox writes the Posteingang and the assignments of the list; their undos go to U.
type Inbox struct {
	W Writer
	D Devices
	U *undo.Store
}

// write applies set as one revision and keeps its undo; nothing to write is no revision.
func (b *Inbox) write(ctx context.Context, set map[string]metawrite.Patch, u Undo) (int64, string, error) {
	if len(set) == 0 {
		return 0, "", nil
	}
	rev, err := b.W.Bulk(ctx, set, nil)
	if err != nil {
		return 0, "", err
	}
	id := b.U.Keep(func(ctx context.Context) (int64, error) { return b.W.Bulk(ctx, u.Set, u.Delete) })
	return rev, id, nil
}

// merge adds a plan's writes and undo to the request's.
func merge(set map[string]metawrite.Patch, undo *Undo, s map[string]metawrite.Patch, u Undo) {
	for k, v := range s {
		set[k] = v
	}
	for k, v := range u.Set {
		undo.Set[k] = v
	}
	undo.Delete = append(undo.Delete, u.Delete...)
}

// Done writes the items as one revision and answers it and the undo's id.
func (b *Inbox) Done(ctx context.Context, items []Item) (rev int64, undoID string, err error) {
	set := map[string]metawrite.Patch{}
	u := Undo{Set: map[string]metawrite.Patch{}}
	for _, it := range items {
		t, ok := b.D.Target(it.ID)
		if !ok {
			return 0, "", ErrUnknown
		}
		s, pu, err := Plan(t, it)
		if err != nil {
			return 0, "", err
		}
		merge(set, &u, s, pu)
	}
	return b.write(ctx, set, u)
}

// Assignment is the list's bulk assignment (plan §6 flow 11): a room and a function for the
// selected devices (nil: leave it, "": none), on each device and - Channels - its channels.
type Assignment struct {
	Devices  []string `json:"devices"`
	Room     *string  `json:"room"`
	Function *string  `json:"function"`
	Channels bool     `json:"channels"`
}

// Assign writes an assignment as one revision. The names stay as they are; an object that does
// not exist yet gets the WebUI's default name (the store needs one).
func (b *Inbox) Assign(ctx context.Context, a Assignment) (int64, string, error) {
	set := map[string]metawrite.Patch{}
	u := Undo{Set: map[string]metawrite.Patch{}}
	for _, id := range a.Devices {
		t, ok := b.D.Target(id)
		if !ok {
			return 0, "", ErrUnknown
		}
		s, pu, err := assignPlan(t, a.Room, a.Function, a.Channels)
		if err != nil {
			return 0, "", err
		}
		merge(set, &u, s, pu)
	}
	return b.write(ctx, set, u)
}

// assignPlan is Plan without the names.
func assignPlan(t model.Target, room, fn *string, inherit bool) (map[string]metawrite.Patch, Undo, error) {
	if !validPath(room, "room/") || !validPath(fn, "function/") {
		return nil, Undo{}, ErrInvalid
	}
	ref := func(a string) string { return t.Interface + "." + a }
	set := map[string]metawrite.Patch{}
	put := func(address string) {
		enums := memberships(t.Objects[ref(address)].Enums, room, fn)
		if enums == nil {
			return
		}
		p := metawrite.Patch{Enums: enums}
		if _, ok := t.Objects[ref(address)]; !ok {
			d := Default(t.Type, address)
			p.Name = &d
		}
		set[ref(address)] = p
	}
	put(t.Address)
	if inherit {
		for _, c := range t.Channels {
			if idx, ok := model.Index(c); ok && idx > 0 {
				put(c)
			}
		}
	}
	return set, undoOf(t, set), nil
}

// undoOf answers the undo of a set: the objects as they were, or their deletion.
func undoOf(t model.Target, set map[string]metawrite.Patch) Undo {
	u := Undo{Set: map[string]metawrite.Patch{}}
	for r := range set {
		o, ok := t.Objects[r]
		if !ok {
			u.Delete = append(u.Delete, r)
			continue
		}
		n, enums := o.Name, append([]string{}, o.Enums...)
		u.Set[r] = metawrite.Patch{Name: &n, Enums: &enums}
	}
	slices.Sort(u.Delete)
	return u
}
