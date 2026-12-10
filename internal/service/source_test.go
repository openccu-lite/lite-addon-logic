package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/openccu-lite/lite-addon-logic/internal/store"
)

func TestProgramSource(t *testing.T) {
	dir := t.TempDir()
	s, _ := open(t, dir)
	defer s.Close()
	if _, err := s.CreateVariable(list("Modus", "Sommer", "Winter"), nil, admin); err != nil {
		t.Fatal(err)
	}
	p := uses("schalter", "Sommer")
	if _, err := s.CreateProgram(p, admin); err != nil {
		t.Fatal(err)
	}
	text, rev, err := s.ProgramSource("schalter")
	if err != nil || rev != Revision(text) || !strings.Contains(string(text), "name: "+p.Name) {
		t.Fatalf("the source: %s %s %v", text, rev, err)
	}
	if _, _, err := s.ProgramSource("nichts"); err == nil || err.(*Error).Code != "not-found" {
		t.Errorf("no such program: %v", err)
	}
	// read and checked: the program, or what is wrong and where
	def, problems, err := s.CheckSource("schalter", text)
	if err != nil || len(problems) != 0 || def.Name != p.Name || def.Key != "schalter" {
		t.Fatalf("the check: %+v %v %v", def, problems, err)
	}
	if _, problems, _ := s.CheckSource("schalter", []byte("name: x\nrules: []\nfoo: 1\n")); len(problems) != 1 || problems[0].Line != 3 {
		t.Errorf("an unknown key: %v", problems)
	}
	if _, problems, _ := s.CheckSource("schalter", nil); len(problems) != 1 || problems[0].Line != 0 || problems[0].Message != "the file is empty" {
		t.Errorf("no text: %v", problems)
	}
	active := strings.Replace(strings.ReplaceAll(string(text), "modus", "nichts"), "name:", "active: true\nname:", 1)
	if _, problems, _ := s.CheckSource("schalter", []byte(active)); len(problems) != 1 || problems[0].Line != 0 || !strings.Contains(problems[0].Message, "cannot be active") {
		t.Errorf("an active program with a variable there is none of: %v\n%s", problems, active)
	}
	if _, _, err := s.CheckSource("nichts", text); err == nil {
		t.Error("a check of no program")
	}
	// saved from the revision it was read at; a second save from that revision is refused
	def.Note = "aus dem Quelltext"
	got, written, err := s.UpdateProgramSource("schalter", def, rev, admin)
	if err != nil || got.Note != "aus dem Quelltext" || !strings.Contains(string(written), "note: aus dem Quelltext") {
		t.Fatalf("the save: %+v %s %v", got, written, err)
	}
	if now, rev2, _ := s.ProgramSource("schalter"); string(now) != string(written) || rev2 == rev {
		t.Errorf("after the save: %s", now)
	}
	if _, _, err := s.UpdateProgramSource("schalter", def, rev, admin); err == nil || err.(*Error).Code != "changed" {
		t.Errorf("a save over a newer file: %v", err)
	}
	if _, _, err := s.UpdateProgramSource("nichts", def, rev, admin); err == nil || err.(*Error).Code != "not-found" {
		t.Errorf("a save of no program: %v", err)
	}
	// the history has the save as any other
	if vs, _ := s.Versions(KindProgram, "schalter", 0); len(vs) != 2 || vs[0].Message != "Program "+p.Name+" changed" {
		t.Errorf("the history: %+v", vs)
	}
	// a file that is gone from the tree is not the one that was read either
	if err := os.Remove(filepath.Join(dir, "tree", filepath.FromSlash(store.ProgramPath("schalter")))); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.UpdateProgramSource("schalter", def, Revision(written), admin); err == nil || err.(*Error).Code != "changed" {
		t.Errorf("a save over no file: %v", err)
	}
}
