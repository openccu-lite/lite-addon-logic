package rpciface

import (
	"reflect"
	"testing"

	"github.com/openccu-lite/lite-addon-logic/internal/model"
	"github.com/openccu-lite/lite-addon-logic/internal/repo"
	"github.com/openccu-lite/lite-addon-logic/internal/service"
)

// listProgramsUsing: the argument is checked, the interface in front is passed on, a program
// the backend no longer lists is left out.
func TestProgramsUsing(t *testing.T) {
	f := newFake()
	var asked [][2]string
	f.uses = func(iface, address string) []Use {
		asked = append(asked, [2]string{iface, address})
		return []Use{{Key: "markise", Datapoints: []string{"HmIP-RF/000A:1/STATE"}}, {Key: "gone", Datapoints: []string{"HmIP-RF/000A:1"}}}
	}
	h := start(t, Options{Backend: f})
	got := h.ok("listProgramsUsing", "HmIP-RF/000A:1")
	want := []any{map[string]any{"ADDRESS": "prg-markise", "KEY": "markise", "NAME": "Markise bei Regen einfahren", "ACTIVE": true, "INTERNAL": false, "DATAPOINTS": []any{"HmIP-RF/000A:1/STATE"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%#v", got)
	}
	h.ok("listProgramsUsing", "000A")
	if !reflect.DeepEqual(asked, [][2]string{{"HmIP-RF", "000A:1"}, {"", "000A"}}) {
		t.Errorf("asked: %v", asked)
	}
	for _, args := range [][]any{{}, {1}, {""}, {"a/b/c"}, {"000A:x"}, {"000A", "more"}, {"Hm IP/000A"}} {
		h.fault(FaultInvalidRequest, "listProgramsUsing", args...)
	}
	// it is listed, and answers inside a multicall
	if !contains(h.ok("system.listMethods"), "listProgramsUsing") {
		t.Error("not in system.listMethods")
	}
	res := h.ok("system.multicall", []any{map[string]any{"methodName": "listProgramsUsing", "params": []any{"000A"}}}).([]any)
	if len(res) != 1 || len(res[0].([]any)[0].([]any)) != 1 {
		t.Errorf("multicall: %#v", res)
	}
}

func contains(list any, s string) bool {
	for _, e := range list.([]any) {
		if e == s {
			return true
		}
	}
	return false
}

// On the real service: a program that names a channel of the device is found, one that does
// not is not.
func TestServiceBackendProgramsUsing(t *testing.T) {
	svc, err := service.Open(service.Options{Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	who := repo.Author{Name: "Test"}
	for _, text := range []string{
		"name: Licht\nrules:\n  - when:\n      all: []\n    then:\n      - set: HmIP-RF/000A1B2C3D4E03:3/STATE\n        to: true\n",
		"name: Anders\nrules:\n  - when:\n      all: []\n    then:\n      - set: BidCos-RF/NEQ0000001:1/STATE\n        to: true\n",
	} {
		p, err := model.DecodeProgram("x.yaml", "x", []byte(text))
		if err != nil {
			t.Fatal(err)
		}
		p.Key = ""
		if _, err := svc.CreateProgram(p, who); err != nil {
			t.Fatal(err)
		}
	}
	h := start(t, Options{Backend: ServiceBackend{Svc: svc}})
	got := h.ok("listProgramsUsing", "000A1B2C3D4E03").([]any)
	if len(got) != 1 || got[0].(map[string]any)["NAME"] != "Licht" || !reflect.DeepEqual(got[0].(map[string]any)["DATAPOINTS"], []any{"HmIP-RF/000A1B2C3D4E03:3/STATE"}) {
		t.Errorf("%#v", got)
	}
	if got := h.ok("listProgramsUsing", "HmIP-RF/000A1B2C3D4E03:2").([]any); len(got) != 0 {
		t.Errorf("another channel: %#v", got)
	}
}
