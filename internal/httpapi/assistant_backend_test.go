package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-logic/internal/model"
	"github.com/openccu-lite/lite-addon-logic/internal/repo"
	"github.com/openccu-lite/lite-addon-logic/internal/service"
	"github.com/openccu-lite/lite-addon-logic/internal/system"
)

// historySystem is a system that keeps a datapoint history, as occulited does.
type historySystem struct {
	fakeSystem
	rows  []HistoryRow
	err   error
	asked []string
}

func (h *historySystem) History(_ context.Context, iface, address, dp string) ([]HistoryRow, error) {
	h.asked = append(h.asked, iface+"|"+address+"|"+dp)
	return h.rows, h.err
}

func TestAssistantBackend(t *testing.T) {
	e := newEnv(t)
	who := repo.Author{Name: "Test"}
	ctx := context.Background()
	for _, v := range []*model.Variable{
		{Key: "regen", Name: "Regen", Type: model.VarBool, Visible: true, Logged: true, Labels: &model.Labels{False: "trocken", True: "nass"}},
		{Key: "modus", Name: "Modus", Type: model.VarList, Visible: true, Entries: []string{"Auto", "Manuell"}},
		{Key: "temperatur", Name: "Temperatur", Type: model.VarNumber, Unit: "°C", Visible: true},
		{Key: "text", Name: "Text", Type: model.VarString, Visible: true},
		{Key: "zahl", Name: "Zahl", Type: model.VarNumber, Visible: true},
	} {
		if _, err := e.svc.CreateVariable(v, nil, who); err != nil {
			t.Fatal(err)
		}
	}
	e.want(200, "", "POST", "variables/regen/value", map[string]any{"value": true})
	e.want(200, "", "POST", "variables/modus/value", map[string]any{"value": "Manuell"})
	e.want(200, "", "POST", "variables/temperatur/value", map[string]any{"value": 21.5})
	e.want(200, "", "POST", "variables/text/value", map[string]any{"value": strings.Repeat("x", 250)})

	lines := []model.Line{{Variable: "regen", Op: model.OpEq, Value: true, Trigger: model.TriggerChange}}
	for i := range 5 {
		lines = append(lines, model.Line{Device: &model.Ref{Interface: "HmIP-RF", Address: "000A" + string(rune('0'+i)) + ":1", Param: "STATE"}, Op: model.OpEq, Value: true, Trigger: model.TriggerUpdate})
	}
	prg := &model.Program{Key: "markise", Name: "Markise", Visible: true, Operable: true, Active: true, Rules: []model.Rule{
		{When: &model.Condition{Op: model.Any, Groups: []model.Group{{Op: model.All, Lines: lines}}},
			Then: []model.Action{{Kind: model.ActionVariable, Variable: "zahl", To: 1.0}}}}}
	if _, err := e.svc.CreateProgram(prg, who); err != nil {
		t.Fatal(err)
	}
	timed := &model.Program{Key: "abends", Name: "Abends", Visible: true, Rules: []model.Rule{
		{When: &model.Condition{Op: model.Any, Groups: []model.Group{{Op: model.All, Lines: []model.Line{{Time: &model.TimeModule{Kind: "daily", At: "20:00"}, Trigger: model.TriggerUpdate}}}}},
			Then: []model.Action{{Kind: model.ActionVariable, Variable: "zahl", To: 2.0, After: model.Duration(time.Hour)}}}}}
	if _, err := e.svc.CreateProgram(timed, who); err != nil {
		t.Fatal(err)
	}
	quiet := &model.Program{Key: "leer", Name: "Leer", Visible: true, Rules: []model.Rule{
		{When: &model.Condition{Op: model.Any, Groups: []model.Group{{Op: model.All, Lines: []model.Line{{Variable: "regen", Op: model.OpEq, Value: true, Trigger: model.TriggerCheck}}}}}}}}
	if _, err := e.svc.CreateProgram(quiet, who); err != nil {
		t.Fatal(err)
	}
	e.want(200, "", "POST", "programs/markise/run", map[string]any{"mode": "then"})
	e.want(200, "", "POST", "programs/abends/run", map[string]any{"mode": "then"})

	sys := &historySystem{fakeSystem: fakeSystem{
		devices: []system.Device{
			{Interface: "HmIP-RF", Address: "000A1", Name: "Fenster Bad", Type: "HmIP-SWDO", Channels: []system.Channel{{Address: "000A1:1", Type: "SHUTTER_CONTACT", Name: "Fenster", Rooms: []string{"Bad"}, Functions: []string{"Sicherheit"}}}},
			{Interface: "BidCos-RF", Address: "LEQ1", Name: "Licht", Type: "HM-LC-Sw1", Channels: []system.Channel{{Address: "LEQ1:1", Type: "SWITCH"}}},
		},
		params: map[string][]system.Param{"HmIP-RF/000A1:1": {
			{ID: "STATE", Type: "ENUM", Read: true, Values: []string{"CLOSED", "OPEN"}},
			{ID: "LEVEL", Type: "FLOAT", Read: true, Write: true, Min: ptr(0.0), Max: ptr(1.0), Unit: "%"},
		}},
	}}
	b := &assistantBackend{svc: e.svc, sys: sys}

	list := strings.Join(b.ProgramList(), "\n")
	for _, want := range []string{"markise | Markise | active | triggers: variable regen (change); HmIP-RF/000A0:1/STATE", "+2 more", "last run: 20", "abends | Abends | inactive | triggers: time daily", "leer | Leer | inactive | triggers: none (check only) | last run: never"} {
		if !strings.Contains(list, want) {
			t.Errorf("program list lacks %q:\n%s", want, list)
		}
	}
	yaml, hash, ok := b.Program("markise")
	if !ok || !strings.Contains(yaml, "Markise") || len(hash) != 12 || hash != Hash([]byte(yaml)) {
		t.Fatalf("program: %v %q %q", ok, hash, yaml)
	}
	if _, _, ok := b.Program("nichts"); ok {
		t.Fatal("an unknown program")
	}

	vars := strings.Join(b.VariableList(true), "\n")
	for _, want := range []string{"regen | Regen | bool | value true (nass)", "modus | Modus | list | value Manuell", "temperatur | Temperatur | number | value 21.5 °C", "…\"", "zahl | Zahl | number | value 1", "system value (read only)"} {
		if !strings.Contains(vars, want) {
			t.Errorf("variable list lacks %q:\n%s", want, vars)
		}
	}
	if strings.Contains(strings.Join(b.VariableList(false), "\n"), "| value") {
		t.Error("values without runtime values")
	}
	text, vh, ok := b.Variable("regen", true)
	if !ok || !strings.Contains(text, "# current value: true (nass)") || vh == "" {
		t.Fatalf("variable: %v %q", ok, text)
	}
	if text, _, _ := b.Variable("regen", false); strings.Contains(text, "current value") {
		t.Error("a value without runtime values")
	}
	if _, _, ok := b.Variable("nichts", true); ok {
		t.Fatal("an unknown variable")
	}
	if log, err := b.VariableLog("regen", 5); err != nil || !strings.Contains(log, "true") {
		t.Errorf("log: %q %v", log, err)
	}
	if _, err := b.VariableLog("nichts", 5); err == nil {
		t.Error("the log of nothing")
	}
	if log, err := b.VariableLog("modus", 5); err != nil || log != "" {
		t.Errorf("log limit 0: %q %v", log, err)
	}

	runs := b.Runs("", 10, false)
	if len(runs) < 2 || !strings.HasPrefix(runs[0], "#") {
		t.Fatalf("runs: %v", runs)
	}
	if len(b.Runs("", 1, false)) != 1 || len(b.Runs("markise", 10, false)) == 0 || len(b.Runs("", 10, true)) != 0 {
		t.Error("runs filtered")
	}
	seq := firstSeq(t, runs[0])
	if r, ok := b.Run(seq); !ok || r != runs[0] {
		t.Errorf("run %d: %q %v", seq, r, ok)
	}
	if _, ok := b.Run(99999); ok {
		t.Error("an unknown run")
	}
	if p := b.Problems(""); len(p) != 0 {
		t.Errorf("problems: %v", p)
	}
	if p := b.Problems("markise"); len(p) != 0 {
		t.Errorf("problems of one: %v", p)
	}

	sched := b.Schedule("", true)
	if !strings.Contains(sched, "abends line 1: program inactive; next:") || !strings.Contains(sched, "delayed activities waiting:") || !strings.Contains(sched, "abends, rule 0") {
		t.Errorf("schedule:\n%s", sched)
	}
	if s := b.Schedule("markise", true); !strings.Contains(s, "(no time modules)") || !strings.Contains(s, "(no delayed activities waiting)") {
		t.Errorf("schedule of one without time:\n%s", s)
	}
	if s := b.Schedule("abends", false); strings.Contains(s, "delayed") {
		t.Errorf("schedule without values:\n%s", s)
	}

	devs, err := b.Devices(ctx, "", "de")
	if err != nil || len(devs) != 2 || !strings.Contains(devs[0], `HmIP-RF/000A1 HmIP-SWDO "Fenster Bad"; channels: 000A1:1 SHUTTER_CONTACT "Fenster" room Bad function Sicherheit`) {
		t.Fatalf("devices: %v %v", devs, err)
	}
	if devs, _ := b.Devices(ctx, "sicherheit", "de"); len(devs) != 1 {
		t.Errorf("by function: %v", devs)
	}
	if devs, _ := b.Devices(ctx, "licht", "de"); len(devs) != 1 || !strings.Contains(devs[0], "LEQ1") {
		t.Errorf("by name: %v", devs)
	}
	if devs, _ := b.Devices(ctx, "keller", "de"); len(devs) != 0 {
		t.Errorf("no match: %v", devs)
	}
	e.svc.Engine().DeviceEvent(model.Ref{Interface: "HmIP-RF", Address: "000A1:1", Param: "STATE"}, 1.0)
	ch, err := b.Channel(ctx, "HmIP-RF/000A1:1", true)
	if err != nil || !strings.Contains(ch, "LEVEL: FLOAT, read+write, 0…1 %") || !strings.Contains(ch, "STATE: ENUM, read, values: CLOSED | OPEN; last value 1 at") {
		t.Errorf("channel:\n%s %v", ch, err)
	}
	if ch, _ := b.Channel(ctx, "HmIP-RF/000A1:1", false); strings.Contains(ch, "last value") {
		t.Error("a value without runtime values")
	}
	for _, bad := range []string{"000A1:1", "HmIP-RF/000A1", "HmIP-RF/NOPE:1"} {
		if _, err := b.Channel(ctx, bad, true); err == nil {
			t.Errorf("channel %q: no error", bad)
		}
	}
	sys.paramsFail = errors.New("down")
	if _, err := b.Channel(ctx, "HmIP-RF/000A1:1", true); err == nil {
		t.Error("a failing system")
	}
	sys.fail = errors.New("down")
	if _, err := b.Devices(ctx, "", "de"); err == nil {
		t.Error("a failing system's devices")
	}

	if out, err := b.DryRun("markise", 0, nil); err != nil || !strings.HasPrefix(out, "dry run (nothing was carried out): ") {
		t.Errorf("dry run: %q %v", out, err)
	}
	if out, err := b.DryRun("markise", 1, false); err != nil || out == "" {
		t.Errorf("simulate: %q %v", out, err)
	}
	if _, err := b.DryRun("nichts", 0, nil); err == nil {
		t.Error("dry run of nothing")
	}

	vs, err := b.Versions(service.KindProgram, "markise", 5)
	if err != nil || len(vs) == 0 || !strings.Contains(vs[0], "Test") {
		t.Fatalf("versions: %v %v", vs, err)
	}
	h := strings.Fields(vs[0])[0]
	if v, err := b.Version(service.KindProgram, "markise", h); err != nil || !strings.Contains(v, "```yaml\n") {
		t.Errorf("version: %q %v", v, err)
	}
	if _, err := b.Version(service.KindProgram, "markise", "abc"); err == nil {
		t.Error("a short hash")
	}
	if _, err := b.Version("nope", "markise", h); err == nil {
		t.Error("a wrong kind")
	}
	if _, err := b.Versions("nope", "markise", 5); err == nil {
		t.Error("versions of a wrong kind")
	}

	sys.rows = []HistoryRow{{TS: 1800000000000, Value: json.RawMessage("1")}, {TS: 1800000060000, Value: json.RawMessage("0")}}
	if out, err := b.History(ctx, "HmIP-RF/000A1:1/STATE", 1); err != nil || strings.Count(out, "\n") != 0 || !strings.HasSuffix(out, " 0") {
		t.Errorf("history: %q %v", out, err)
	}
	if sys.asked[0] != "HmIP-RF|000A1:1|STATE" {
		t.Errorf("asked: %v", sys.asked)
	}
	sys.rows = nil
	if out, _ := b.History(ctx, "HmIP-RF/000A1:1/STATE", 5); out != "(no values recorded)" {
		t.Errorf("empty history: %q", out)
	}
	sys.err = errors.New("down")
	if _, err := b.History(ctx, "HmIP-RF/000A1:1/STATE", 5); err == nil {
		t.Error("a failing history")
	}
	if _, err := b.History(ctx, "STATE", 5); err == nil {
		t.Error("a malformed datapoint")
	}
	if _, err := (&assistantBackend{svc: e.svc, sys: e.sys}).History(ctx, "HmIP-RF/000A1:1/STATE", 5); err == nil {
		t.Error("a system without history")
	}
	none := &assistantBackend{svc: e.svc}
	if _, err := none.Devices(ctx, "", "de"); err == nil {
		t.Error("no system: devices")
	}
	if _, err := none.Channel(ctx, "HmIP-RF/000A1:1", true); err == nil {
		t.Error("no system: channel")
	}

	inst := b.installation()
	if !strings.Contains(inst, "Programs: 3 (1 active). System variables: 5.") || !strings.Contains(inst, "no location set") {
		t.Errorf("installation: %q", inst)
	}
	if err := e.svc.SetSettings(model.Settings{Location: &model.Location{Latitude: 52.5, Longitude: 13.4}}, who); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.installation(), "a location is set") {
		t.Error("installation with a location")
	}
}

func TestBackendHelpers(t *testing.T) {
	if clock(time.Time{}) != "never" {
		t.Error("clock")
	}
	v := &model.Variable{Type: model.VarList, Entries: []string{"a", "b"}}
	for _, c := range []struct {
		v    *model.Variable
		in   any
		want string
	}{
		{v, nil, "unknown"},
		{v, 1, `"b"`},
		{v, 7.0, "7"},
		{&model.Variable{Type: model.VarBool}, true, "true"},
		{&model.Variable{Type: model.VarNumber}, 3.5, "3.5"},
	} {
		if got := valueText(c.v, c.in); got != c.want {
			t.Errorf("valueText(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

func ptr(f float64) *float64 { return &f }

func firstSeq(t *testing.T, run string) uint64 {
	t.Helper()
	var n uint64
	for _, c := range strings.TrimPrefix(strings.Fields(run)[0], "#") {
		n = n*10 + uint64(c-'0')
	}
	return n
}
