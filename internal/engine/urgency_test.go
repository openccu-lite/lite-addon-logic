package engine

import (
	"testing"

	"github.com/openccu-lite/lite-addon-logic/internal/model"
)

// How soon each kind of change belongs on storage: what comes back by itself can wait, what a
// program changed should not wait long, what a person entered or an alarm did must not be lost.
func TestUrgencyOfChanges(t *testing.T) {
	r := newHrig(t, "2026-11-22 12:00:00 CET")
	d := r.defs
	d["tau"] = computedVar("tau", model.FnDewPoint, temp, hum)
	d["tau-log"] = computedVar("tau-log", model.FnDifference, hum, "offen")
	d["tau-log"].Logged = true
	d["y"] = &model.Variable{Key: "y", Name: "Y", Type: model.VarNumber}
	r.e.SetVariables(d)
	r.add("p", onX(gt10, "change"))
	r.add("hold", "rules:\n  - when:\n      all:\n        - all:\n            - variable: y\n              op: gt\n              value: 1\n              for: 5min\n              trigger: change\n    then:\n      - variable: out\n        to: held\n")
	urgent := 0
	r.e.o.Urgent = func() { urgent++ }
	r.e.Export()
	r.dev(temp, 20.0)
	r.dev(hum, 50.0)
	r.e.Export()
	for _, c := range []struct {
		what string
		do   func()
		want Urgency
	}{
		{"nothing", func() {}, Clean},
		// what comes back by itself
		{"a counter's report", func() { r.dev(energy, 10.0) }, Later},
		{"a counter's report again", func() { r.dev(energy, 11.5) }, Later},
		{"a computed value", func() { r.dev(temp, 21.0) }, Later},
		{"the same value written again", func() { r.set("text", "", FromRPC) }, Later},
		{"a line that was looked at and stayed", func() { r.set("x", 0.0, FromRPC) }, Later},
		{"a counter's maximum, a first reading", func() { r.e.SeedDevice(mustRef(t, sun), 5.0) }, Clean},
		// what should not wait long
		{"a value other software changed", func() { r.set("text", "a", FromRPC) }, Soon},
		{"a value a program changed, the truth of its line, its run", func() { r.set("x", 12.0, FromRPC) }, Soon},
		{"a program run from outside", func() { _ = r.e.RunProgram("p", model.RunThen) }, Soon},
		{"a logged variable's change, though it is computed", func() { r.dev(hum, 55.0) }, Soon},
		{"a line with for begins to hold", func() { r.set("y", 2.0, FromRPC) }, Soon},
		{"... and stops", func() { r.set("y", 0.0, FromRPC) }, Soon},
		{"the day's turn of a helper", func() { r.to("2026-11-23 00:00:30 CET") }, Soon},
		{"the values at a start of the system", func() { r.e.ApplyStartValues() }, Soon},
		{"... which they have already", func() { r.e.ApplyStartValues() }, Clean},
		{"an alarm triggered", func() { r.set("alarm", true, FromRPC) }, Now},
		{"an alarm triggered again", func() { r.set("alarm", true, FromRPC) }, Soon},
		// what must not be lost
		{"a person's input", func() { r.set("text", "b", FromUser) }, Now},
		{"a person's input of the same value", func() { r.set("text", "b", FromUser) }, Now},
		{"an import's value", func() { r.set("text", "c", FromImport) }, Now},
		{"an alarm triggered", func() { r.set("alarm2", true, FromProgram) }, Now},
		{"an alarm acknowledged", func() { _ = r.e.Acknowledge("alarm2") }, Now},
		{"a helper's reading set by hand", func() { r.e.SetHelperState("e", model.HelperState{Old: 5, Seen: true}) }, Now},
		{"a list entry renamed", func() { r.e.RenameEntry("modus", "Sommer", "Warm") }, Now},
		{"the programs changed", func() { r.e.SetPrograms(r.progs) }, Now},
		{"a variable removed", func() { delete(d, "ab5"); r.e.SetVariables(d) }, Now},
		{"a variable whose value no longer fits", func() {
			d["bis9"] = &model.Variable{Key: "bis9", Name: "Bis 9", Type: model.VarBool}
			r.e.SetVariables(d)
		}, Now},
	} {
		r.e.Export()
		before := urgent
		c.do()
		if got := r.e.Urgency(); got != c.want {
			t.Errorf("%s: urgency %d, want %d", c.what, got, c.want)
		}
		// the listener hears of it once, when it should not wait
		if told := urgent - before; (c.want >= Soon) != (told > 0) {
			t.Errorf("%s: the listener was told %d times", c.what, told)
		}
		if _, dirty := r.e.Export(); dirty != (c.want != Clean) || r.e.Urgency() != Clean {
			t.Errorf("%s: Export says changed %v; urgency after it %d", c.what, dirty, r.e.Urgency())
		}
	}
	// the urgency only rises, and the listener is told once per rise
	r.e.Export()
	urgent = 0
	r.set("text", "d", FromRPC)
	r.set("text", "e", FromRPC)
	r.dev(energy, 20.0)
	if r.e.Urgency() != Soon || urgent != 1 {
		t.Errorf("soon twice and later: urgency %d, told %d times", r.e.Urgency(), urgent)
	}
	r.set("text", "f", FromUser)
	if r.e.Urgency() != Now || urgent != 2 {
		t.Errorf("then now: urgency %d, told %d times", r.e.Urgency(), urgent)
	}
	// the state's generation is the file's, never the engine's
	if st, _ := r.e.Export(); st.Generation != "" {
		t.Errorf("Export filled the generation: %q", st.Generation)
	}
}
