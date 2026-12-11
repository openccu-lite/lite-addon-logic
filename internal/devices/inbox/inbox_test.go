package inbox

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/metawrite"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/model"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/undo"
)

func str(s string) *string { return &s }

// target is a WRC2 with two keys, the second named by the user already.
func target() model.Target {
	return model.Target{
		Interface: "HmIP-RF", Address: "W1", Type: "HMIP-WRC2",
		Channels: []string{"W1:0", "W1:1", "W1:2", "W1:3"},
		Objects: map[string]litesource.MetaObject{
			"HmIP-RF.W1:2": {Name: "Mein Taster", Enums: []string{"room/alt", "favorite/x"}},
			"HmIP-RF.W1:3": {Name: "HMIP-WRC2 W1:3"},
		},
	}
}

// show renders a plan as JSON for comparing.
func show(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestPlan(t *testing.T) {
	cases := []struct {
		name string
		it   Item
		set  string
		undo string
	}{
		{
			"a name, a room, inherited; a channel with a name of its own keeps it",
			Item{Name: " Taster Bad ", Room: str("room/bad"), Inherit: true},
			`{"HmIP-RF.W1":{"name":"Taster Bad","enums":["room/bad"]},"HmIP-RF.W1:0":{"name":"Taster Bad:0"},"HmIP-RF.W1:1":{"name":"Taster Bad:1","enums":["room/bad"]},"HmIP-RF.W1:2":{"enums":["favorite/x","room/bad"]},"HmIP-RF.W1:3":{"name":"Taster Bad:3","enums":["room/bad"]}}`,
			`{"Set":{"HmIP-RF.W1:2":{"name":"Mein Taster","enums":["room/alt","favorite/x"]},"HmIP-RF.W1:3":{"name":"HMIP-WRC2 W1:3","enums":[]}},"Delete":["HmIP-RF.W1","HmIP-RF.W1:0","HmIP-RF.W1:1"]}`,
		},
		{
			"no name: the WebUI's default; nothing inherited; a channel's own values",
			Item{Function: str("function/licht"), Channels: map[string]ChannelItem{"1": {Name: "Oben", Room: str("")}, "3": {Function: str("function/heizung")}}},
			`{"HmIP-RF.W1":{"name":"HMIP-WRC2 W1","enums":["function/licht"]},"HmIP-RF.W1:0":{"name":"HMIP-WRC2 W1:0"},"HmIP-RF.W1:1":{"name":"Oben","enums":[]},"HmIP-RF.W1:3":{"enums":["function/heizung"]}}`,
			`{"Set":{"HmIP-RF.W1:3":{"name":"HMIP-WRC2 W1:3","enums":[]}},"Delete":["HmIP-RF.W1","HmIP-RF.W1:0","HmIP-RF.W1:1"]}`,
		},
		{
			"inherited, a channel overrides the room; none: the rooms go",
			Item{Name: "X", Room: str(""), Inherit: true, Channels: map[string]ChannelItem{"1": {Room: str("room/flur")}}},
			`{"HmIP-RF.W1":{"name":"X","enums":[]},"HmIP-RF.W1:0":{"name":"X:0"},"HmIP-RF.W1:1":{"name":"X:1","enums":["room/flur"]},"HmIP-RF.W1:2":{"enums":["favorite/x"]},"HmIP-RF.W1:3":{"name":"X:3","enums":[]}}`,
			``,
		},
	}
	for _, c := range cases {
		set, undo, err := Plan(target(), c.it)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := show(set); got != c.set {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.set)
		}
		if c.undo != "" && show(undo) != c.undo {
			t.Errorf("%s: undo\n got %s\nwant %s", c.name, show(undo), c.undo)
		}
	}
	// a device that had a name: an empty field keeps it, and its channels named after it follow
	tg := target()
	tg.Objects["HmIP-RF.W1"] = litesource.MetaObject{Name: "Alt"}
	tg.Objects["HmIP-RF.W1:1"] = litesource.MetaObject{Name: "Alt:1"}
	set, _, _ := Plan(tg, Item{Inherit: true})
	if *set["HmIP-RF.W1"].Name != "Alt" || *set["HmIP-RF.W1:1"].Name != "Alt:1" || set["HmIP-RF.W1"].Enums != nil {
		t.Fatalf("kept: %s", show(set))
	}
	set, _, _ = Plan(tg, Item{Name: "Neu", Inherit: true})
	if *set["HmIP-RF.W1:1"].Name != "Neu:1" {
		t.Fatalf("followed: %s", show(set))
	}
	// a path outside its enum
	for _, it := range []Item{{Room: str("function/x")}, {Function: str("room/")}, {Channels: map[string]ChannelItem{"1": {Room: str("x")}}}, {Channels: map[string]ChannelItem{"1": {Function: str("room/x")}}}} {
		if _, _, err := Plan(target(), it); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: %v", it, err)
		}
	}
	// a channel address without a number is passed by
	tg = target()
	tg.Channels = append(tg.Channels, "W1:x", "W1")
	if set, _, _ := Plan(tg, Item{Name: "N"}); len(set) != 2 {
		t.Fatalf("odd channels: %s", show(set))
	}
}

type writer struct {
	set  []map[string]metawrite.Patch
	del  [][]string
	fail error
}

func (w *writer) Bulk(_ context.Context, set map[string]metawrite.Patch, del []string) (int64, error) {
	if w.fail != nil {
		return 0, w.fail
	}
	w.set = append(w.set, set)
	w.del = append(w.del, del)
	return int64(len(w.set)), nil
}

type devices map[string]model.Target

func (d devices) Target(id string) (model.Target, bool) {
	t, ok := d[id]
	return t, ok
}

func TestInbox(t *testing.T) {
	w := &writer{}
	u := &undo.Store{}
	b := &Inbox{W: w, D: devices{"HmIP-RF/W1": target(), "HmIP-RF/E": {Interface: "HmIP-RF", Address: "E", Type: "HmIP-RFUSB"}}, U: u}
	ctx := context.Background()
	rev, id, err := b.Done(ctx, []Item{{ID: "HmIP-RF/W1", Name: "T", Inherit: true}, {ID: "HmIP-RF/E"}})
	if err != nil || rev != 1 || id == "" || len(w.set[0]) != 5 || *w.set[0]["HmIP-RF.E"].Name != "HmIP-RFUSB E" {
		t.Fatalf("done: %d %q %v %s", rev, id, err, show(w.set))
	}
	if rev, err := u.Run(ctx, id); err != nil || rev != 2 || len(w.del[1]) != 4 || len(w.set[1]) != 1 {
		t.Fatalf("undo: %d %v %v %s", rev, err, w.del, show(w.set[1]))
	}
	// nothing to write: no revision, no undo
	if rev, id, err := b.Done(ctx, nil); rev != 0 || id != "" || err != nil {
		t.Fatalf("nothing: %d %q %v", rev, id, err)
	}
	if _, _, err := b.Done(ctx, []Item{{ID: "HmIP-RF/NOPE"}}); !errors.Is(err, ErrUnknown) {
		t.Fatalf("unknown: %v", err)
	}
	if _, _, err := b.Done(ctx, []Item{{ID: "HmIP-RF/E", Room: str("bad")}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid: %v", err)
	}
	w.fail = errors.New("refused")
	if _, _, err := b.Done(ctx, []Item{{ID: "HmIP-RF/E"}}); err == nil {
		t.Fatal("refused")
	}
}

func TestAssign(t *testing.T) {
	w := &writer{}
	u := &undo.Store{}
	tg := target()
	tg.Objects["HmIP-RF.W1"] = litesource.MetaObject{Name: "Taster", Enums: []string{"room/alt"}}
	b := &Inbox{W: w, D: devices{"HmIP-RF/W1": tg, "HmIP-RF/E": {Interface: "HmIP-RF", Address: "E", Type: "HmIP-RFUSB"}}, U: u}
	ctx := context.Background()
	// the device and its channels (not :0); a new object gets the WebUI's name
	_, id, err := b.Assign(ctx, Assignment{Devices: []string{"HmIP-RF/W1", "HmIP-RF/E"}, Room: str("room/bad"), Channels: true})
	if err != nil || id == "" {
		t.Fatal(err)
	}
	want := `{"HmIP-RF.E":{"name":"HmIP-RFUSB E","enums":["room/bad"]},"HmIP-RF.W1":{"enums":["room/bad"]},"HmIP-RF.W1:1":{"name":"HMIP-WRC2 W1:1","enums":["room/bad"]},"HmIP-RF.W1:2":{"enums":["favorite/x","room/bad"]},"HmIP-RF.W1:3":{"enums":["room/bad"]}}`
	if got := show(w.set[0]); got != want {
		t.Fatalf("assign:\n got %s\nwant %s", got, want)
	}
	if _, err := u.Run(ctx, id); err != nil || len(w.del[1]) != 2 || *w.set[1]["HmIP-RF.W1"].Name != "Taster" {
		t.Fatalf("undo: %v %v %s", err, w.del[1], show(w.set[1]))
	}
	// the device alone; a function only; nothing to change: no write
	_, _, _ = b.Assign(ctx, Assignment{Devices: []string{"HmIP-RF/W1"}, Function: str("")})
	if got := show(w.set[2]); got != `{"HmIP-RF.W1":{"enums":["room/alt"]}}` {
		t.Fatalf("device only: %s", got)
	}
	if rev, id, _ := b.Assign(ctx, Assignment{Devices: []string{"HmIP-RF/W1"}}); rev != 0 || id != "" {
		t.Fatal("nothing")
	}
	if _, _, err := b.Assign(ctx, Assignment{Devices: []string{"HmIP-RF/NOPE"}, Room: str("")}); !errors.Is(err, ErrUnknown) {
		t.Fatalf("unknown: %v", err)
	}
	if _, _, err := b.Assign(ctx, Assignment{Devices: []string{"HmIP-RF/W1"}, Room: str("function/x")}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid: %v", err)
	}
}
