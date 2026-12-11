package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/openccu-lite/lite-addon-logic/internal/bridge/bridgefake"
	"github.com/openccu-lite/lite-addon-logic/internal/bridge/model"
	"github.com/openccu-lite/lite-addon-logic/internal/bridge/system"
)

// longpressdim's binding as its API answers it, with its keys linked and marked.
func longpressdimBinding(f *bridgefake.Fake, id, up, down string) model.Binding {
	for _, k := range []struct{ key, role string }{{up, "up"}, {down, "down"}} {
		f.LinksOf["HmIP-RF"] = append(f.LinksOf["HmIP-RF"], system.Link{Sender: k.key, Receiver: "PDT:3", Name: "longpressdim:" + id + ":" + k.role})
		m, _ := json.Marshal(system.LongpressdimMarker{Binding: id, Role: k.role})
		f.Meta["HmIP-RF."+k.key] = system.Object{Name: "Licht Küche ▲", Meta: map[string]json.RawMessage{system.LongpressdimNamespace: m}}
	}
	return model.Binding{ID: id, Target: model.Target{Interface: "HmIP-RF", Address: "PDT:3", Type: "DIMMER_VIRTUAL_RECEIVER", Family: "hmip-dimmer"}, Mode: model.TwoKey, Up: up, Down: down,
		Senders: []model.Sender{{Interface: "BidCos-RF", Address: "RC:1", Role: model.RoleUp, Usage: &model.Usage{State: model.UsageReported}}}}
}

func TestImportAndActivate(t *testing.T) {
	ctx := context.Background()
	f := newFake()
	s := newService(t, f)
	kicked := 0
	s.o.UsageKick = func() { kicked++ }
	good := longpressdimBinding(f, "pdt-3", "HmIP-RCV-1:50", "HmIP-RCV-1:49")
	// a binding whose link is gone, one whose key is marked for another binding, an invalid one
	missing := longpressdimBinding(f, "gone", "HmIP-RCV-1:48", "HmIP-RCV-1:47")
	f.LinksOf["HmIP-RF"] = f.LinksOf["HmIP-RF"][:len(f.LinksOf["HmIP-RF"])-1]
	other := longpressdimBinding(f, "other", "HmIP-RCV-1:46", "HmIP-RCV-1:45")
	m, _ := json.Marshal(system.LongpressdimMarker{Binding: "else", Role: "up"})
	f.Meta["HmIP-RF.HmIP-RCV-1:46"] = system.Object{Meta: map[string]json.RawMessage{system.LongpressdimNamespace: m}}
	bad := model.Binding{ID: "Bad!"}
	res, err := s.ImportLongpressdim(ctx, []model.Binding{good, missing, other, bad})
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 4 || res[0].State != ImportTaken || res[0].ID != "pdt-3" || res[1].State != ImportSkipped || res[2].State != ImportSkipped || res[3].State != ImportSkipped {
		t.Fatalf("results %+v", res)
	}
	b, _ := s.o.Store.Get("pdt-3")
	if !b.Inactive || b.Imported == nil || b.Imported.Binding != "pdt-3" || b.Imported.From != FromLongpressdim || b.Senders[0].Usage != nil {
		t.Fatalf("stored %+v", b)
	}
	// the links renamed, nothing else written
	if c := f.CallsOf("setLinkInfo"); len(c) != 2 {
		t.Errorf("setLinkInfo %v", c)
	}
	if len(f.CallsOf("addLink"))+len(f.CallsOf("putParamset"))+len(f.CallsOf("removeLink")) != 0 {
		t.Error("the import wrote links")
	}
	if m := f.Meta["HmIP-RF.HmIP-RCV-1:50"].Marker(); m != nil {
		t.Errorf("marked at the import: %+v", m)
	}
	// inactive: the relay does not take it, and its senders are not counted
	if len(s.UsedKeys()) != 0 {
		t.Errorf("used %v", s.UsedKeys())
	}
	// the same again: known
	res, _ = s.ImportLongpressdim(ctx, []model.Binding{good})
	if res[0].State != ImportKnown || res[0].ID != "pdt-3" {
		t.Errorf("again %+v", res)
	}
	// a key that changed its longpressdim marker since is refused
	f.Meta["HmIP-RF.HmIP-RCV-1:50"] = system.Object{Meta: map[string]json.RawMessage{system.LongpressdimNamespace: m}}
	if _, err := s.Activate(ctx, "pdt-3"); !errors.Is(err, ErrMarker) {
		t.Errorf("activate with a changed marker: %v", err)
	}
	mm, _ := json.Marshal(system.LongpressdimMarker{Binding: "pdt-3", Role: "up"})
	f.Meta["HmIP-RF.HmIP-RCV-1:50"] = system.Object{Name: "Licht Küche ▲", Meta: map[string]json.RawMessage{system.LongpressdimNamespace: mm}}
	v, err := s.Activate(ctx, "pdt-3")
	if err != nil {
		t.Fatal(err)
	}
	if v.Inactive || kicked == 0 {
		t.Errorf("activated %+v, kicked %d", v.Binding, kicked)
	}
	o := f.Meta["HmIP-RF.HmIP-RCV-1:50"]
	if mk := o.Marker(); mk == nil || mk.Binding != "pdt-3" || mk.Role != "up" || o.Foreign() {
		t.Errorf("marker %+v foreign %v", mk, o.Foreign())
	}
	if used := s.UsedKeys(); len(used) != 0 {
		t.Errorf("a BidCos sender is not counted: %v", used)
	}
	if _, err := s.Activate(ctx, "pdt-3"); !errors.Is(err, ErrActive) {
		t.Errorf("twice: %v", err)
	}
	if _, err := s.Activate(ctx, "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown: %v", err)
	}
}

// An HmIP sender of an active bridge is counted once per datapoint and bridge.
func TestUsedKeys(t *testing.T) {
	f := newFake()
	s := newService(t, f)
	for _, b := range []model.Binding{
		{ID: "a", Target: model.Target{Interface: "BidCos-Wired", Address: "DIM:3", Type: "HMW_DIMMER", Family: "wired-dimmer"}, Mode: model.TwoKey, Up: "BidCoS-Wir:50", Down: "BidCoS-Wir:49",
			Senders: []model.Sender{{Interface: "HmIP-RF", Address: "WRC:1", Role: model.RoleUp}, {Interface: "BidCos-RF", Address: "RC:1", Role: model.RoleDown}}},
		{ID: "b", Target: model.Target{Interface: "BidCos-Wired", Address: "DIM:3", Type: "HMW_DIMMER", Family: "wired-dimmer"}, Mode: model.TwoKey, Up: "BidCoS-Wir:48", Down: "BidCoS-Wir:47",
			Senders: []model.Sender{{Interface: "HmIP-RF", Address: "WRC:1", Role: model.RoleUp}}},
		{ID: "c", Target: model.Target{Interface: "BidCos-Wired", Address: "DIM:3", Type: "HMW_DIMMER", Family: "wired-dimmer"}, Mode: model.TwoKey, Up: "BidCoS-Wir:46", Down: "BidCoS-Wir:45", Inactive: true,
			Senders: []model.Sender{{Interface: "HmIP-RF", Address: "WRC:2", Role: model.RoleUp}}},
	} {
		if err := s.o.Store.Put(b); err != nil {
			t.Fatal(err)
		}
	}
	used := s.UsedKeys()
	if len(used) != 2 || used[[3]string{"HmIP-RF", "WRC:1", "PRESS_SHORT"}] != 2 || used[[3]string{"HmIP-RF", "WRC:1", "PRESS_LONG"}] != 2 {
		t.Errorf("used %v", used)
	}
	// with the hook nothing is reported by the bridges themselves
	kicked := 0
	s.o.UsageKick = func() { kicked++ }
	s.reportUsages(context.Background(), "a")
	s.releaseUsages(context.Background(), nil, "")
	if kicked != 2 || len(f.CallsOf("reportValueUsage")) != 0 || s.anyPending() {
		t.Errorf("kicked %d, calls %v", kicked, f.CallsOf("reportValueUsage"))
	}
}
