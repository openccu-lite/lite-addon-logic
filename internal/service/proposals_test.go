package service

import (
	"strings"
	"testing"

	"github.com/openccu-lite/lite-addon-logic/internal/model"
)

// A proposal for a program: checked as a save checks it, new or changed, applied from the
// revision it was made against, and undone while nobody changed it since.
func TestProgramProposals(t *testing.T) {
	s, _ := open(t, t.TempDir())
	defer s.Close()
	if _, err := s.CreateVariable(list("Modus", "Sommer", "Winter"), nil, admin); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateProgram(uses("schalter", "Sommer"), admin); err != nil {
		t.Fatal(err)
	}
	text, rev, _ := s.ProgramSource("schalter")
	// a new one: its key comes from its name, past the keys there are
	fresh := strings.Replace(string(text), "name: schalter", "name: Schalter", 1)
	def, problems, err := s.CheckProgramText("", []byte(fresh))
	if err != nil || len(problems) != 0 || def.Key != "schalter-2" {
		t.Fatalf("a new one: %+v %v %v", def, problems, err)
	}
	if _, problems, _ := s.CheckProgramText("", []byte("name: x\nrules: []\nfoo: 1\n")); len(problems) != 1 || problems[0].Line != 3 {
		t.Errorf("a new one that is no program: %v", problems)
	}
	broken := "active: true\n" + strings.ReplaceAll(fresh, "modus", "nichts")
	if _, problems, _ := s.CheckProgramText("", []byte(broken)); len(problems) != 1 || !strings.Contains(problems[0].Message, "cannot be active") {
		t.Errorf("a new one that cannot be active: %v", problems)
	}
	if def, problems, _ := s.CheckProgramText("schalter", text); len(problems) != 0 || def.Key != "schalter" {
		t.Errorf("a change: %v", problems)
	}
	// applied: created, with the history's word for it
	if !strings.Contains(string(s.EncodeProgram(def)), "name: Schalter") {
		t.Error("the encoding")
	}
	p, written, err := s.ApplyProgram("", def, "", admin, "created (proposed by the assistant)")
	if err != nil || p.Key != "schalter-2" || !strings.Contains(string(written), "name: Schalter") {
		t.Fatalf("applied new: %+v %v", p, err)
	}
	if vs, _ := s.Versions(KindProgram, "schalter-2", 0); len(vs) != 1 || vs[0].Message != "Program Schalter created (proposed by the assistant)" {
		t.Errorf("the history: %+v", vs)
	}
	// a change from the revision it was read at; a second one from there is refused
	change, _, _ := s.CheckProgramText("schalter", []byte(strings.Replace(string(text), "Sommer", "Winter", -1)))
	if _, _, err := s.ApplyProgram("schalter", change, rev, admin, "changed (proposed by the assistant)"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.ApplyProgram("schalter", change, rev, admin, "changed"); code(err) != "changed" {
		t.Errorf("over a newer file: %v", err)
	}
	if _, _, err := s.ApplyProgram("", &model.Program{Name: ""}, "", admin, "created"); err == nil {
		t.Error("a program without a name was created")
	}
	// undone: the new one removed while it is as written, not after a change
	if err := s.RemoveProgramAt("schalter-2", "0000", admin, "removed"); code(err) != "changed" {
		t.Errorf("removed although changed: %v", err)
	}
	if err := s.RemoveProgramAt("schalter-2", Revision(written), admin, "removed again (the assistant's proposal undone)"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Program("schalter-2"); ok {
		t.Error("still there")
	}
}

func TestVariableProposals(t *testing.T) {
	s, _ := open(t, t.TempDir())
	defer s.Close()
	if _, err := s.CreateVariable(list("Modus", "Sommer", "Winter"), nil, admin); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateProgram(uses("schalter", "Sommer"), admin); err != nil {
		t.Fatal(err)
	}
	data, _ := s.Current(KindVariable, "modus")
	rev := Revision(data)
	// new: keyed by its name
	def, problems, err := s.CheckVariableText("", []byte("name: Feuchte Bad\ntype: number\nunit: '%'\n"))
	if err != nil || len(problems) != 0 || def.Key != "feuchte-bad" {
		t.Fatalf("a new one: %+v %v %v", def, problems, err)
	}
	for text, want := range map[string]string{
		"name: x\ntype: bool\nfoo: 1\n": "foo",
		"name: x\ntype: list\n":         "",
		"name: Modus\ntype: number\n":   "cannot be changed while programs use it",
		"name: T\ntype: number\ncomputed:\n  function: dew-point\n  inputs:\n    - variable: nichts\n    - variable: nichts\n": "",
	} {
		key := ""
		if strings.HasPrefix(text, "name: Modus") {
			key = "modus"
		}
		_, problems, err := s.CheckVariableText(key, []byte(text))
		if err != nil || len(problems) != 1 || !strings.Contains(problems[0].Message, want) {
			t.Errorf("%q: %v %v", text, problems, err)
		}
	}
	if _, _, err := s.CheckVariableText("nichts", []byte("name: x\ntype: bool\n")); code(err) != "not-found" {
		t.Errorf("no such variable: %v", err)
	}
	v, written, err := s.ApplyVariable("", def, "", admin, "created (proposed by the assistant)")
	if err != nil || v.Key != "feuchte-bad" || !strings.Contains(string(written), "name: Feuchte Bad") {
		t.Fatalf("applied new: %+v %v", v, err)
	}
	change, problems, _ := s.CheckVariableText("modus", []byte(strings.Replace(string(data), "Winter", "Winter\n  - Herbst", 1)))
	if len(problems) != 0 {
		t.Fatalf("a change: %v\n%s", problems, data)
	}
	if _, _, err := s.ApplyVariable("modus", change, rev, admin, "changed (proposed by the assistant)"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.ApplyVariable("modus", change, rev, admin, "changed"); code(err) != "changed" {
		t.Errorf("over a newer file: %v", err)
	}
	if err := s.RemoveVariableAt("feuchte-bad", "0000", admin, "removed"); code(err) != "changed" {
		t.Errorf("removed although changed: %v", err)
	}
	if err := s.RemoveVariableAt("feuchte-bad", Revision(written), admin, "removed again"); err != nil {
		t.Fatal(err)
	}
}
