package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-logic/internal/bridge/model"
)

func binding(id string) model.Binding {
	return model.Binding{ID: id, Target: model.Target{Interface: "HmIP-RF", Address: "ABC:3", Type: "DIMMER_VIRTUAL_RECEIVER", Family: "hmip-dimmer"}, Mode: model.TwoKey, Up: "HmIP-RCV-1:50", Down: "HmIP-RCV-1:49"}
}

func TestStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	var recorded []string
	commit := func(paths []string, msg string) { recorded = append(recorded, strings.Join(paths, ",")+" "+msg) }
	s, err := Open(dir, commit)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.List()) != 0 {
		t.Fatal("not empty")
	}
	if err := s.Put(binding("b")); err != nil {
		t.Fatal(err)
	}
	a := binding("a")
	a.Up, a.Down = "HmIP-RCV-1:48", "HmIP-RCV-1:47"
	a.Inactive = true
	a.Imported = &model.Imported{From: "ccu-addon-longpressdim", Binding: "x", At: time.Unix(1800000000, 0).UTC()}
	if err := s.Put(a); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(a); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "bridges", "a.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), "id: a\ntarget:\n  interface: HmIP-RF\n") || !strings.Contains(string(data), "\nimported:\n  from: ccu-addon-longpressdim\n") {
		t.Errorf("not block YAML in the fields' order:\n%s", data)
	}
	s2, err := Open(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	l := s2.List()
	if len(l) != 2 || l[0].ID != "a" || l[1].ID != "b" || l[0].Created.IsZero() || l[0].Updated.IsZero() || !l[0].Inactive || l[0].Imported.Binding != "x" {
		t.Fatalf("list %+v", l)
	}
	if id, role := s2.KeyOwner("HmIP-RF", "HmIP-RCV-1:47"); id != "a" || role != "down" {
		t.Errorf("owner %s %s", id, role)
	}
	if id, role := s2.KeyOwner("HmIP-RF", "HmIP-RCV-1:50"); id != "b" || role != "up" {
		t.Errorf("owner %s %s", id, role)
	}
	if id, _ := s2.KeyOwner("BidCos-RF", "HmIP-RCV-1:49"); id != "" {
		t.Error("owner on another interface")
	}
	if err := s.Delete("a"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("nope"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Get("a"); ok {
		t.Error("still there")
	}
	s3, _ := Open(dir, nil)
	if len(s3.List()) != 1 {
		t.Error("delete not written")
	}
	want := []string{"bridges/b.yaml Bridge b made", "bridges/a.yaml Bridge a made", "bridges/a.yaml Bridge a changed", "bridges/a.yaml Bridge a removed"}
	if strings.Join(recorded, "|") != strings.Join(want, "|") {
		t.Errorf("recorded %q", recorded)
	}
}

func TestStoreClonesSenders(t *testing.T) {
	s, _ := Open(t.TempDir(), nil)
	b := binding("a")
	b.Senders = []model.Sender{{Interface: "BidCos-RF", Address: "K:1", Role: model.RoleUp}}
	b.Imported = &model.Imported{Binding: "x"}
	s.Put(b)
	got, _ := s.Get("a")
	got.Senders[0].Role = model.RoleDown
	got.Imported.Binding = "y"
	if again, _ := s.Get("a"); again.Senders[0].Role != model.RoleUp || again.Imported.Binding != "x" {
		t.Error("a change on a copy reached the store")
	}
	l := s.List()
	l[0].Senders[0].Role = "x"
	if again, _ := s.Get("a"); again.Senders[0].Role != model.RoleUp {
		t.Error("a change on a listed copy reached the store")
	}
}

// A file that is not a bridge is named and left alone; the others are read.
func TestStoreBadFiles(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "bridges", "sub"), 0o755)
	data, _ := Encode(binding("good"))
	os.WriteFile(filepath.Join(dir, "bridges", "good.yaml"), data, 0o644)
	os.WriteFile(filepath.Join(dir, "bridges", "other.yaml"), data, 0o644)
	os.WriteFile(filepath.Join(dir, "bridges", "broken.yaml"), []byte("id: [nope"), 0o644)
	os.WriteFile(filepath.Join(dir, "bridges", "extra.yaml"), []byte("id: extra\nsurprise: 1\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "bridges", "invalid.yaml"), []byte("id: invalid\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "bridges", "notes.txt"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(dir, "bridges", "unreadable.yaml"), []byte("x"), 0o000)
	s, err := Open(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if l := s.List(); len(l) != 1 || l[0].ID != "good" {
		t.Errorf("list %+v", l)
	}
	for _, f := range []string{"other", "broken", "extra", "invalid"} {
		if s.Bad["bridges/"+f+".yaml"] == "" {
			t.Errorf("%s not named: %v", f, s.Bad)
		}
	}
	if os.Getuid() != 0 && s.Bad["bridges/unreadable.yaml"] == "" {
		t.Errorf("unreadable not named: %v", s.Bad)
	}
	if _, err := Decode([]byte("- a list")); err == nil {
		t.Error("a list decoded")
	}
	if _, err := Decode([]byte("{a: [")); err == nil {
		t.Error("broken YAML decoded")
	}
	// the folder is a file: Open fails
	file := t.TempDir()
	os.WriteFile(filepath.Join(file, "bridges"), []byte("x"), 0o644)
	if _, err := Open(file, nil); err == nil {
		t.Error("a file named bridges opened")
	}
}

func TestStoreWriteFailureKeepsMemory(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir, nil)
	// make bridges/ a file so the write fails
	os.WriteFile(filepath.Join(dir, "bridges"), []byte("x"), 0o644)
	if err := s.Put(binding("a")); err == nil {
		t.Fatal("write succeeded into a file")
	}
	if len(s.List()) != 0 {
		t.Error("memory changed although the write failed")
	}
	// a delete whose file cannot be removed keeps the bridge
	dir2 := t.TempDir()
	s2, _ := Open(dir2, nil)
	s2.Put(binding("a"))
	os.Remove(filepath.Join(dir2, "bridges", "a.yaml"))
	os.MkdirAll(filepath.Join(dir2, "bridges", "a.yaml", "x"), 0o755)
	if err := s2.Delete("a"); err == nil {
		t.Error("deleted a folder")
	}
	if _, ok := s2.Get("a"); !ok {
		t.Error("memory changed although the delete failed")
	}
}

func TestSettings(t *testing.T) {
	dir := t.TempDir()
	s := OpenSettings(dir)
	if s.Get() != model.DefaultSettings() {
		t.Fatalf("defaults %+v", s.Get())
	}
	if err := s.Set(model.Settings{StepIntervalMS: 500, HoldTimeoutMS: 10, LogPresses: true}); err != nil {
		t.Fatal(err)
	}
	got := OpenSettings(dir).Get()
	if got.StepIntervalMS != 500 || got.HoldTimeoutMS != 1000 || !got.LogPresses {
		t.Errorf("%+v", got)
	}
	os.WriteFile(filepath.Join(dir, "bridge-settings.json"), []byte("garbage"), 0o644)
	if OpenSettings(dir).Get() != model.DefaultSettings() {
		t.Error("damaged settings not defaulted")
	}
}
