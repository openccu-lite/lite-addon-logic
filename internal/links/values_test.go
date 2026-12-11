package links

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"
	"github.com/openccu-lite/lite-addon-logic/internal/hdc"
)

func TestCoerce(t *testing.T) {
	enum := ParamDesc{Type: "ENUM", ValueList: []string{"OFF", "ON", "TOGGLE"}, Min: "OFF", Max: "TOGGLE"}
	num := ParamDesc{Type: "FLOAT", Min: 0.0, Max: 1.0, Special: []hdc.Special{{ID: "NOT_USED", Value: 1.005}}}
	for _, c := range []struct {
		d    ParamDesc
		in   any
		want any
		err  string
	}{
		{ParamDesc{Type: "BOOL"}, true, true, ""},
		{ParamDesc{Type: "BOOL"}, 1.0, true, ""},
		{ParamDesc{Type: "BOOL"}, " false", false, ""},
		{ParamDesc{Type: "BOOL"}, 2.0, nil, "not true or false"},
		{ParamDesc{Type: "ACTION"}, "maybe", nil, "not true or false"},
		{enum, "ON", 1, ""},
		{enum, 2.0, 2, ""},
		{enum, "2", 2, ""},
		{enum, 3.0, nil, "not one of"},
		{enum, 1.5, nil, "not one of"},
		{enum, "LOGIC_FOO", nil, "not one of"},
		{ParamDesc{Type: "ENUM", ValueList: []string{"A", "B", "C"}, Min: 1.0}, 0.0, nil, "not one of"},
		{ParamDesc{Type: "ENUM", Min: 0.0, Max: 5.0}, 4.0, 4, ""},
		{ParamDesc{Type: "INTEGER", Min: 0.0, Max: 31.0}, 31.0, 31, ""},
		{ParamDesc{Type: "INTEGER", Min: 0.0, Max: 31.0}, 2.5, nil, "not a whole number"},
		{ParamDesc{Type: "INTEGER", Min: "1", Max: 31.0}, 0.0, nil, "below 1"},
		{ParamDesc{Type: "INTEGER"}, true, nil, "not a number"},
		{num, map[string]any{"double": 0.5}, 0.5, ""},
		{num, 1.005, 1.005, ""},
		{num, 1.2, nil, "above 1"},
		{num, "x", nil, "not a number"},
		{ParamDesc{Type: "STRING"}, "Treppe", "Treppe", ""},
		{ParamDesc{Type: "STRING"}, 1.0, nil, "not a text"},
		{ParamDesc{Type: "BOOL", Operations: 5}, true, nil, "cannot be written"},
		{ParamDesc{Type: "STRUCT"}, 1.0, nil, "cannot be written"},
	} {
		got, err := coerce(c.d, c.in)
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%v %#v: %v, want %q", c.d.Type, c.in, err, c.err)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%v %#v: %#v %v, want %#v", c.d.Type, c.in, got, err, c.want)
		}
	}
	if _, ok := number(map[string]any{"double": 1.0, "x": 2.0}); ok {
		t.Error("a struct is no number")
	}
	if n, ok := number(3); !ok || n != 3 {
		t.Error("an int")
	}
	if _, ok := bound(ParamDesc{}, true); ok {
		t.Error("a bool is no bound")
	}
	if show(true) != "true" || show(1.5) != "1.5" || show("x") != `"x"` {
		t.Error("show")
	}
}

func TestWireAndWritable(t *testing.T) {
	desc := map[string]ParamDesc{"F": {Type: "FLOAT"}, "I": {Type: "INTEGER"}, "R": {Type: "INTEGER", Operations: 5}, "A": {Type: "ACTION"}, "E": {Type: "ENUM", ValueList: []string{"X", "Y"}}}
	w := wire(desc, map[string]any{"F": 1.0, "I": 2})
	if w["F"] != litesource.Double(1) || w["I"] != 2 {
		t.Errorf("wire %#v", w)
	}
	got := writable(desc, map[string]any{"F": 0.5, "I": 3.0, "R": 1.0, "A": true, "E": "Y", "gone": 1.0, "Bad": "x"})
	if len(got) != 3 || got["I"] != 3 || got["E"] != 1 {
		t.Errorf("writable %#v", got)
	}
	for _, c := range []struct {
		a, b any
		want bool
	}{{1.0, 1.0000001, true}, {1.0, 2.0, false}, {true, true, true}, {true, 1.0, true}, {0.0, true, false}, {"a", "a", true}, {"a", 1.0, false}} {
		if same(c.a, c.b) != c.want {
			t.Errorf("same(%v, %v)", c.a, c.b)
		}
	}
	if d := differs(map[string]any{"A": 1.0, "B": 2.0}, map[string]any{"A": 1.0}); len(d) != 1 || d[0] != "B" {
		t.Errorf("differs %v", d)
	}
	for _, c := range []struct {
		typ, param string
		want       bool
	}{
		{"SWITCH_VIRTUAL_RECEIVER", "LOGIC_COMBINATION", true},
		{"BLIND_VIRTUAL_RECEIVER", "LOGIC_COMBINATION_2", true},
		{"SWITCH_VIRTUAL_RECEIVER", "POWERUP_JUMPTARGET", false},
		{"SWITCH_WEEK_PROFILE", "01_WP_LEVEL", true},
		{"SWITCH_WEEK_PROFILE", "WEEK_PROGRAM_CHANNEL_LOCKS", false},
		{"KEY_TRANSCEIVER", "LOGIC_COMBINATION", false},
	} {
		if masterAllowed(ChannelDesc{Type: c.typ}, c.param) != c.want {
			t.Errorf("masterAllowed %s %s", c.typ, c.param)
		}
	}
}

func TestJournalFile(t *testing.T) {
	dir := t.TempDir()
	at := time.Date(2026, 12, 11, 8, 0, 0, 0, time.UTC)
	j := &Journal{Path: filepath.Join(dir, "sub", "j.jsonl"), Max: 4, Now: func() time.Time { return at }}
	for i := 0; i < 6; i++ {
		if err := j.Add(Entry{Action: "create", Interface: "HmIP-RF", Sender: "S:" + string(rune('0'+i))}); err != nil {
			t.Fatal(err)
		}
	}
	all, _ := j.List(JournalQuery{})
	// past Max and a quarter the oldest go: 6 > 5, so 4 are left
	if len(all) != 4 || all[0].Sender != "S:5" || all[3].Sender != "S:2" || !all[0].At.Equal(at) {
		t.Fatalf("kept %d: %+v", len(all), all)
	}
	// a line that does not parse is passed over; a journal read anew counts what is there
	f, _ := os.OpenFile(j.Path, os.O_APPEND|os.O_WRONLY, 0o644)
	_, _ = f.WriteString("not json\n")
	f.Close()
	j2 := &Journal{Path: j.Path}
	if err := j2.Add(Entry{Action: "delete", Interface: "BidCos-RF"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := j2.List(JournalQuery{Interface: "BidCos-RF"}); len(got) != 1 || got[0].At.IsZero() {
		t.Errorf("filtered %+v", got)
	}
	if j2.max() != 500 {
		t.Error("the default")
	}
	// a path that cannot be written: the reader logs it and goes on
	blocked := &Journal{Path: filepath.Join(j.Path, "below-a-file")}
	if err := blocked.Add(Entry{Action: "create"}); err == nil {
		t.Error("written below a file")
	}
	if _, err := (&Journal{Path: dir}).List(JournalQuery{}); err == nil {
		t.Error("a directory read as the journal")
	}
	var logged []string
	r := &Reader{Journal: blocked, Log: func(f string, a ...any) { logged = append(logged, f) }}
	r.journalAdd(Entry{Action: "create"})
	(&Reader{}).journalAdd(Entry{Action: "create"})
	if len(logged) != 1 {
		t.Errorf("logged %v", logged)
	}
	if failure(&Result{Steps: []StepResult{{Status: StepDone}}}) != "" {
		t.Error("no failure")
	}
}
