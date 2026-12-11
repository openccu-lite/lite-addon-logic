package system

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"
	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"
	"github.com/hobbyquaker/ccu-addon-kit/go/litesource/fakelite"
)

// stub answers Call from a table, "<method>" → raw answer or error, and records the calls.
type stub struct {
	System
	answers map[string]string
	fail    map[string]error
	calls   []string
}

func (s *stub) Call(ctx context.Context, iface, method string, params ...any) (json.RawMessage, error) {
	b, _ := json.Marshal(params)
	s.calls = append(s.calls, iface+" "+method+" "+string(b))
	if err := s.fail[method]; err != nil {
		return nil, err
	}
	return json.RawMessage(s.answers[method]), nil
}

func TestHelpers(t *testing.T) {
	ctx := context.Background()
	s := &stub{answers: map[string]string{"getLinks": `[{"SENDER":"A:1","RECEIVER":"B:1","NAME":"n","FLAGS":1}]`, "getParamset": `{"LONG_ON_LEVEL":1.0,"CONFIG_PENDING":true}`}, fail: map[string]error{}}
	ls, err := Links(ctx, s, "HmIP-RF")
	if err != nil || len(ls) != 1 || ls[0].Sender != "A:1" || ls[0].Flags != 1 {
		t.Errorf("links %v %v", ls, err)
	}
	ps, err := LinkParamset(ctx, s, "HmIP-RF", "B:1", "A:1")
	if err != nil || string(ps["LONG_ON_LEVEL"]) != "1.0" {
		t.Errorf("paramset %v %v", ps, err)
	}
	if p, err := ConfigPending(ctx, s, "HmIP-RF", "B"); err != nil || !p {
		t.Errorf("pending %v %v", p, err)
	}
	for in, want := range map[string]bool{`{"CONFIG_PENDING":1}`: true, `{"CONFIG_PENDING":0}`: false, `{"CONFIG_PENDING":"x"}`: false, `{}`: false} {
		s.answers["getParamset"] = in
		if p, err := ConfigPending(ctx, s, "HmIP-RF", "B"); err != nil || p != want {
			t.Errorf("pending %s: %v %v", in, p, err)
		}
	}
	s.answers["getParamset"], s.answers["getLinks"] = `[`, `{`
	if _, err := Links(ctx, s, "HmIP-RF"); err == nil {
		t.Error("bad links answer")
	}
	if _, err := LinkParamset(ctx, s, "HmIP-RF", "B:1", "A:1"); err == nil {
		t.Error("bad paramset answer")
	}
	if _, err := ConfigPending(ctx, s, "HmIP-RF", "B"); err == nil {
		t.Error("bad values answer")
	}
	boom := errors.New("Generic error (TIMEOUT)")
	for _, m := range []string{"getLinks", "getParamset", "putParamset", "addLink", "removeLink", "setValue"} {
		s.fail[m] = boom
	}
	if _, err := Links(ctx, s, "x"); err != boom {
		t.Error(err)
	}
	if _, err := LinkParamset(ctx, s, "x", "B:1", "A:1"); err != boom {
		t.Error(err)
	}
	if _, err := ConfigPending(ctx, s, "x", "B"); err != boom {
		t.Error(err)
	}
	if PutLinkParamset(ctx, s, "x", "B:1", "A:1", map[string]any{"A": 0.5, "B": 3}) != boom || AddLink(ctx, s, "x", "A:1", "B:1", "n", "d") != boom ||
		RemoveLink(ctx, s, "x", "A:1", "B:1") != boom || Press(ctx, s, "x", "A:1", "PRESS_LONG") != boom {
		t.Error("errors are passed on")
	}
	if !IsTimeout(boom) || IsTimeout(errors.New("other")) || IsTimeout(nil) {
		t.Error("IsTimeout")
	}
	if ty := Typed(map[string]any{"A": 0.5, "B": 3}); ty["A"] != litesource.Double(0.5) || ty["B"] != 3 {
		t.Errorf("typed %v", ty)
	}
	if DeviceOf("ABC:3") != "ABC" || DeviceOf("ABC") != "ABC" {
		t.Error("DeviceOf")
	}
}

func TestMarkers(t *testing.T) {
	lp, _ := json.Marshal(LongpressdimMarker{Binding: "b", Role: "up"})
	ours, _ := json.Marshal(Marker{Binding: "b", Role: "up"})
	o := Object{Meta: map[string]json.RawMessage{LongpressdimNamespace: lp}}
	if m := o.Longpressdim(); m == nil || m.Binding != "b" || !o.Foreign() {
		t.Errorf("longpressdim only: %v %v", m, o.Foreign())
	}
	o.Meta[Namespace] = ours
	if o.Foreign() || o.Marker() == nil {
		t.Error("taken over: not foreign")
	}
	for _, raw := range []string{"null", "{", `{"binding":""}`} {
		if (Object{Meta: map[string]json.RawMessage{LongpressdimNamespace: json.RawMessage(raw)}}).Longpressdim() != nil {
			t.Errorf("%s is no marker", raw)
		}
	}
	if (Object{}).Longpressdim() != nil {
		t.Error("no marker")
	}
}

// The pass-throughs to the kit's client against its fake system.
func TestLitePassThrough(t *testing.T) {
	s := fakelite.New()
	defer s.Close()
	s.Devices["HmIP-RF"] = []map[string]any{{"ADDRESS": "D", "TYPE": "HmIP-PDT", "FIRMWARE": "1", "VERSION": 1}, {"ADDRESS": "D:3", "TYPE": "DIMMER_VIRTUAL_RECEIVER", "PARENT": "D"}}
	s.Paramsets["HmIP-RF/HmIP-PDT/1/1/DIMMER_VIRTUAL_RECEIVER/VALUES"] = map[string]any{"LEVEL": map[string]any{"TYPE": "FLOAT"}}
	l := NewLite(litesource.New(s.URL, addonkit.StaticToken("")))
	ctx := context.Background()
	if ifs, err := l.Interfaces(ctx); err != nil || len(ifs) != 1 {
		t.Errorf("interfaces %v %v", ifs, err)
	}
	if ds, err := l.Devices(ctx, "HmIP-RF"); err != nil || len(ds) != 2 {
		t.Errorf("devices %v %v", ds, err)
	}
	if _, err := l.Call(ctx, "HmIP-RF", "getLinks"); err == nil {
		t.Error("the fake knows no getLinks")
	}
	keys, sets, err := l.Descriptions(ctx, "HmIP-RF", []string{"D:3"})
	if err != nil || keys["D:3"] == "" || sets[keys["D:3"]] == nil {
		t.Errorf("descriptions %v %v %v", keys, sets, err)
	}
	cctx, cancel := context.WithCancel(ctx)
	ch := l.Subscribe(cctx, litesource.Filter{Interfaces: []string{"HmIP-RF"}}, "")
	cancel()
	for range ch {
	}
}
