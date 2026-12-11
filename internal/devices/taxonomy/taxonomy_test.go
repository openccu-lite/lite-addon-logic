package taxonomy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/metawrite"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/undo"
)

type writer struct {
	calls []string
	fail  string // the call that fails
}

func (w *writer) rec(s string) (int64, error) {
	w.calls = append(w.calls, s)
	if w.fail != "" && strings.HasPrefix(s, w.fail) {
		return 0, errors.New("refused")
	}
	return int64(len(w.calls)), nil
}

func (w *writer) Bulk(_ context.Context, set map[string]metawrite.Patch, _ []string) (int64, error) {
	keys := make([]string, 0, len(set))
	for k, v := range set {
		keys = append(keys, fmt.Sprintf("%s=%v", k, *v.Enums))
	}
	sort.Strings(keys)
	return w.rec("bulk " + strings.Join(keys, " "))
}
func (w *writer) CreateNode(_ context.Context, enum, parent, id string, name map[string]string, at int) (int64, error) {
	b, _ := json.Marshal(name)
	return w.rec(fmt.Sprintf("create %s %q %s %s @%d", enum, parent, id, b, at))
}
func (w *writer) RenameNode(_ context.Context, enum, path string, name map[string]string) (int64, error) {
	b, _ := json.Marshal(name)
	return w.rec(fmt.Sprintf("rename %s %s %s", enum, path, b))
}
func (w *writer) DeleteNode(_ context.Context, enum, path string, detach bool) (int64, error) {
	return w.rec(fmt.Sprintf("delete %s %s %v", enum, path, detach))
}

type src struct{ s *litesource.MetaSnapshot }

func (s src) Meta() *litesource.MetaSnapshot { return s.s }

func snap() *litesource.MetaSnapshot {
	return &litesource.MetaSnapshot{
		Objects: map[string]litesource.MetaObject{
			"HmIP-RF.A":   {Name: "A", Enums: []string{"room/og/bad", "function/licht"}},
			"HmIP-RF.A:1": {Name: "A:1", Enums: []string{"room/og"}},
			"HmIP-RF.B":   {Name: "B", Enums: []string{"room/kueche"}},
		},
		Enums: map[string]litesource.MetaEnum{
			"room": {Tree: []litesource.MetaNode{
				{ID: "kueche", Name: litesource.MetaText{"de": "Küche", "en": "Kitchen"}},
				{ID: "og", Name: litesource.MetaText{"de": "OG", "en": "OG"}, Children: []litesource.MetaNode{
					{ID: "bad", Name: litesource.MetaText{"de": "Bad"}, Children: []litesource.MetaNode{{ID: "wc", Name: litesource.MetaText{"de": "WC"}}}},
				}},
			}},
		},
	}
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{
		"Küche": "kueche", "Bäder Öl": "baeder-oel", "Bad / WC": "bad-wc", "  Straße 2 ": "strasse-2", "Éé": "", "Wohnzimmer": "wohnzimmer",
		"Ein sehr langer Raumname für den Keller": "ein-sehr-langer-raumname-fue",
	} {
		if got := Slug(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestCreate(t *testing.T) {
	w, u := &writer{}, &undo.Store{}
	e := &Editor{W: w, S: src{snap()}, U: u}
	ctx := context.Background()
	_, path, id, err := e.Create(ctx, "room", " Küche ")
	if err != nil || path != "room/kueche-2" {
		t.Fatalf("create: %s %v", path, err)
	}
	if _, path, _, _ := e.Create(ctx, "function", "Éé"); path != "function/function" {
		t.Fatalf("a name without letters: %s", path)
	}
	if _, err := u.Run(ctx, id); err != nil {
		t.Fatal(err)
	}
	want := []string{`create room "" kueche-2 {"de":"Küche","en":"Küche"} @-1`, `create function "" function {"de":"Éé","en":"Éé"} @-1`, `delete room kueche-2 true`}
	if strings.Join(w.calls, "|") != strings.Join(want, "|") {
		t.Fatalf("calls %q", w.calls)
	}
	if _, _, _, err := e.Create(ctx, "favorite", "x"); !errors.Is(err, ErrEnum) {
		t.Fatal(err)
	}
	if _, _, _, err := e.Create(ctx, "room", " "); !errors.Is(err, ErrName) {
		t.Fatal(err)
	}
	w.fail = "create"
	if _, _, _, err := e.Create(ctx, "room", "x"); err == nil {
		t.Fatal("refused")
	}
	// before the first reading of the metadata
	e.S = src{}
	w.fail = ""
	if _, path, _, _ := e.Create(ctx, "room", "Küche"); path != "room/kueche" {
		t.Fatalf("no snapshot: %s", path)
	}
}

func TestRename(t *testing.T) {
	w, u := &writer{}, &undo.Store{}
	e := &Editor{W: w, S: src{snap()}, U: u}
	ctx := context.Background()
	// the English name was its own: it stays
	_, id, err := e.Rename(ctx, "room/kueche", "Kochen", "de")
	if err != nil {
		t.Fatal(err)
	}
	// the same in both languages: both follow; a nested one by its path
	_, _, _ = e.Rename(ctx, "room/og", "Obergeschoss", "en")
	_, _, _ = e.Rename(ctx, "room/og/bad", "Bathroom", "fr")
	if _, err := u.Run(ctx, id); err != nil {
		t.Fatal(err)
	}
	want := []string{
		`rename room kueche {"de":"Kochen","en":"Kitchen"}`,
		`rename room og {"de":"Obergeschoss","en":"Obergeschoss"}`,
		`rename room og/bad {"de":"Bad","en":"Bathroom"}`,
		`rename room kueche {"de":"Küche","en":"Kitchen"}`,
	}
	if strings.Join(w.calls, "|") != strings.Join(want, "|") {
		t.Fatalf("calls %q", w.calls)
	}
	for path, wantErr := range map[string]error{"room/nope": ErrUnknown, "room": ErrUnknown, "room/og/nope": ErrUnknown, "favorite/x": ErrEnum} {
		if _, _, err := e.Rename(ctx, path, "x", "de"); !errors.Is(err, wantErr) {
			t.Errorf("%s: %v", path, err)
		}
	}
	if _, _, err := e.Rename(ctx, "room/og", "", "de"); !errors.Is(err, ErrName) {
		t.Fatal(err)
	}
	w.fail = "rename"
	if _, _, err := e.Rename(ctx, "room/og", "x", "de"); err == nil {
		t.Fatal("refused")
	}
}

func TestDelete(t *testing.T) {
	w, u := &writer{}, &undo.Store{}
	e := &Editor{W: w, S: src{snap()}, U: u}
	ctx := context.Background()
	_, id, err := e.Delete(ctx, "room/og/bad")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := u.Run(ctx, id); err != nil {
		t.Fatal(err)
	}
	want := []string{
		`delete room og/bad true`,
		`create room "room/og" bad {"de":"Bad"} @0`,
		`create room "room/og/bad" wc {"de":"WC"} @-1`,
		`bulk HmIP-RF.A=[room/og/bad function/licht]`,
	}
	if strings.Join(w.calls, "|") != strings.Join(want, "|") {
		t.Fatalf("calls %q", w.calls)
	}
	// a root node without members: no bulk in its undo
	w.calls = nil
	s := snap()
	delete(s.Objects, "HmIP-RF.B")
	e.S = src{s}
	_, id, _ = e.Delete(ctx, "room/kueche")
	_, _ = u.Run(ctx, id)
	if strings.Join(w.calls, "|") != `delete room kueche true|create room "" kueche {"de":"Küche","en":"Kitchen"} @0` {
		t.Fatalf("calls %q", w.calls)
	}
	if _, _, err := e.Delete(ctx, "room/nope"); !errors.Is(err, ErrUnknown) {
		t.Fatal(err)
	}
	w.fail = "delete"
	if _, _, err := e.Delete(ctx, "room/og"); err == nil {
		t.Fatal("refused")
	}
	// an undo whose create fails, and one whose child fails
	w.fail = ""
	e.S = src{snap()}
	_, id, _ = e.Delete(ctx, "room/og")
	w.fail = "create room \"\""
	if _, err := u.Run(ctx, id); err == nil {
		t.Fatal("the undo's create")
	}
	w.fail = "create room \"room/og\""
	if _, err := u.Run(ctx, id); err == nil {
		t.Fatal("the undo's child")
	}
}
