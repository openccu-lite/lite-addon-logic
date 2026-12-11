package model

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"
)

func vch(addr, typ string, flags int) litesource.DeviceDescription {
	d := ch(addr)
	d.Type = typ
	d.Raw, _ = json.Marshal(map[string]any{"ADDRESS": addr, "FLAGS": flags})
	return d
}

// a dimmer with a hidden channel, a remote, and a device whose channels are all hidden
func channelSys() *sys {
	s := newSys()
	s.ifaces = []litesource.Interface{{Name: "HmIP-RF", Running: true}, {Name: "VirtualDevices", Running: true}}
	s.devices["HmIP-RF"] = []litesource.DeviceDescription{
		desc("D1", "HmIP-PDT", "D1:0", "D1:1", "D1:2", "D1:3"),
		vch("D1:0", "MAINTENANCE", 1), vch("D1:1", "KEY_TRANSCEIVER", 1), vch("D1:2", "DIMMER_TRANSMITTER", 0), vch("D1:3", "DIMMER_VIRTUAL_RECEIVER", 1),
		desc("W1", "HMIP-WRC2", "W1:0", "W1:1", "W1:2"),
		vch("W1:0", "MAINTENANCE", 1), vch("W1:1", "KEY_TRANSCEIVER", 1),
		desc("U1", "HmIP-RFUSB", "U1:0"),
		vch("U1:0", "MAINTENANCE", 1),
		vch("GONE:1", "SWITCH", 1),
		{Address: "W1:2", Type: "KEY_TRANSCEIVER", Raw: json.RawMessage(`{"FLAGS":1}`)},
	}
	s.devices["VirtualDevices"] = []litesource.DeviceDescription{desc("INT1", "HmIP-HEATING", "INT1:1"), vch("INT1:1", "SWITCH", 1)}
	s.snap = &litesource.MetaSnapshot{Revision: 1, Objects: map[string]litesource.MetaObject{
		"HmIP-RF.D1":   {Name: "Dimmer"},
		"HmIP-RF.D1:3": {Name: "Dimmer:3", Enums: []string{"room/x", "function/licht"}},
		"HmIP-RF.W1:1": {Name: "Taste"},
	}}
	return s
}

func TestChannels(t *testing.T) {
	m := New(Options{System: channelSys()})
	m.Refresh(context.Background())
	v := byID(m.View(context.Background()))
	d := v["HmIP-RF/D1"]
	want := []Channel{
		{Address: "D1:1", Index: 1, Rooms: []string{}, Functions: []string{}},
		{Address: "D1:3", Index: 3, Name: "Dimmer:3", Rooms: []string{"room/x"}, Functions: []string{"function/licht"}},
	}
	if !reflect.DeepEqual(d.ChannelList, want) || d.Test != "dimmer" {
		t.Fatalf("dimmer: %+v %q", d.ChannelList, d.Test)
	}
	if w := v["HmIP-RF/W1"]; w.Test != "sensor" || len(w.ChannelList) != 2 || w.ChannelList[0].Name != "Taste" || w.ChannelList[0].Rooms == nil {
		t.Fatalf("remote: %+v", w)
	}
	if u := v["HmIP-RF/U1"]; u.Test != "" || len(u.ChannelList) != 0 {
		t.Fatalf("radio module: %+v", u)
	}
	if g := v["VirtualDevices/INT1"]; g.Test != "" {
		t.Fatalf("a group offers no test: %+v", g)
	}
	tg, ok := m.Target("HmIP-RF/D1")
	if !ok || tg.Type != "HmIP-PDT" || len(tg.Channels) != 4 || tg.Kinds["D1:3"].Type != "DIMMER_VIRTUAL_RECEIVER" || len(tg.Objects) != 2 || tg.Group || tg.Foreign {
		t.Fatalf("target: %+v", tg)
	}
	if g, _ := m.Target("VirtualDevices/INT1"); !g.Group {
		t.Fatal("a group's target")
	}
	if _, ok := m.Target("HmIP-RF/NOPE"); ok {
		t.Fatal("unknown")
	}
	// without names: the channels all the same, unnamed
	s := channelSys()
	s.namesErr = context.Canceled
	m = New(Options{System: s})
	m.Refresh(context.Background())
	if d := byID(m.View(context.Background()))["HmIP-RF/D1"]; len(d.ChannelList) != 2 || d.ChannelList[1].Name != "" {
		t.Fatalf("no names: %+v", d.ChannelList)
	}
	if tg, _ := m.Target("HmIP-RF/D1"); len(tg.Objects) != 0 {
		t.Fatal("no objects without names")
	}
	// a device of the cache from before the kinds: every channel listed, no test
	e := &entry{Interface: "HmIP-RF", Address: "C1", Channels: []string{"C1:0", "C1:1", "C1:x"}}
	if l := channelList(nil, e); len(l) != 1 || l[0].Index != 1 {
		t.Fatalf("old cache: %+v", l)
	}
}

func TestTestOfAndIndex(t *testing.T) {
	for addr, want := range map[string]int{"A:0": 0, "A:12": 12} {
		if i, ok := Index(addr); !ok || i != want {
			t.Errorf("%s: %d", addr, i)
		}
	}
	for _, addr := range []string{"A", "A:", "A:1x"} {
		if _, ok := Index(addr); ok {
			t.Errorf("%s has no number", addr)
		}
	}
	k := map[string]Kind{"A:0": {Type: "MAINTENANCE", Visible: true}, "A:1": {Type: "SWITCH", Visible: false}, "A:2": {Type: "SWITCH_VIRTUAL_RECEIVER", Visible: true}}
	if kind, c, dp := TestOf([]string{"A:0", "A:1", "A:2", "A"}, k); kind != "switch" || c != "A:2" || dp != "STATE" {
		t.Fatalf("switch: %s %s %s", kind, c, dp)
	}
}

func TestWatch(t *testing.T) {
	m := New(Options{System: newSys()})
	got, stop := m.Watch(func(e litesource.Event) bool { return e.Key == "PRESS_SHORT" })
	other, stopOther := m.Watch(func(e litesource.Event) bool { return false })
	defer stopOther()
	due := map[string]bool{}
	for i := 0; i < 12; i++ { // more than the channel holds: the rest is dropped
		_ = m.apply(litesource.Message{Type: "event", Event: &litesource.Event{Interface: "HmIP-RF", Address: "W1:1", Key: "PRESS_SHORT"}}, due)
	}
	// a state message is a seed, not news
	_ = m.apply(litesource.Message{Type: "state", Event: &litesource.Event{Interface: "HmIP-RF", Address: "W1:1", Key: "PRESS_SHORT"}}, due)
	if len(got) != 8 || len(other) != 0 {
		t.Fatalf("watched %d, other %d", len(got), len(other))
	}
	stop()
	for len(got) > 0 {
		<-got
	}
	_ = m.apply(litesource.Message{Type: "event", Event: &litesource.Event{Key: "PRESS_SHORT"}}, due)
	select {
	case <-got:
		t.Fatal("stopped")
	case <-time.After(10 * time.Millisecond):
	}
}

func TestMeta(t *testing.T) {
	m := New(Options{System: lab()})
	if m.Meta() != nil {
		t.Fatal("before the first reading")
	}
	m.Refresh(context.Background())
	if s := m.Meta(); s == nil || s.Revision != 4 {
		t.Fatalf("snapshot %+v", s)
	}
}
