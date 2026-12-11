package links_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/openccu-lite/lite-addon-logic/internal/links"
)

// The assistant's link proposals against hm-simulator: a pair's profiles, the plans Compose makes
// from changes at the profile level, their undo plans, warnings and truth tables, and every
// refusal. Every test leaves the simulator's links and settings as it found them.

func intp(n int) *int { return &n }

func compose(t *testing.T, r *links.Reader, lang string, changes ...links.Change) *links.Composed {
	t.Helper()
	c, err := r.Compose(context.Background(), "HmIP-RF", "", changes, lang)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func apply(t *testing.T, r *links.Reader, p links.Plan) *links.Result {
	t.Helper()
	res, err := r.Apply(context.Background(), p, "anna")
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != links.StepDone {
		t.Fatalf("status %s: %+v", res.Status, res.Steps)
	}
	return res
}

func TestPairOf(t *testing.T) {
	r := newReader()
	ctx := context.Background()
	p, err := r.PairOf(ctx, "HmIP-RF/"+wSender, "HmIP-RF/"+wRecv1, "de")
	if err != nil || !p.Linkable || p.Linked || p.Interface != "HmIP-RF" || p.Revision == "" {
		t.Fatalf("%v %+v", err, p)
	}
	var toggle *links.ProfileOffer
	for i := range p.Profiles {
		if p.Profiles[i].ID == 3 {
			toggle = &p.Profiles[i]
		}
	}
	if toggle == nil || toggle.Label != "Schalter ein / aus" {
		t.Fatalf("profiles %+v", p.Profiles)
	}
	prefixes := []string{}
	for _, f := range toggle.Fields {
		prefixes = append(prefixes, f.Prefix)
	}
	if !strings.Contains(strings.Join(prefixes, " "), "SHORT_ON_TIME") {
		t.Errorf("fields %+v", toggle.Fields)
	}
	// a blind's level fields carry their bounds
	p, err = r.PairOf(ctx, "HmIP-RF/00000000000009:1", "HmIP-RF/00000000000004:5", "en")
	if err != nil {
		t.Fatal(err)
	}
	levels := 0
	for _, pr := range p.Profiles {
		for _, f := range pr.Fields {
			if f.Kind == "param" && f.Param != "" && f.Max != nil {
				levels++
			}
		}
	}
	if levels == 0 {
		t.Errorf("no bounded field: %+v", p.Profiles)
	}
	// linked already, with the programs that write the receiver
	p, err = r.PairOf(ctx, "HmIP-RF/00000000000010:1", "HmIP-RF/00000000000014:2", "en")
	if err != nil || !p.Linked || p.Summary != "Switch - on / off" || len(p.Programs) != 1 || len(p.Profiles) != 0 {
		t.Fatalf("%v %+v", err, p)
	}
	// different radio families, roles that do not meet, one channel twice, Logic's own
	for _, c := range []struct{ s, r, reason string }{
		{"BidCos-RF/LAB0000003:1", "HmIP-RF/00000000000004:5", "different interfaces"},
		{"HmIP-RF/00000000000010:1", "HmIP-RF/00000000000010:2", "roles do not meet"},
		{"HmIP-RF/00000000000010:1", "HmIP-RF/00000000000010:1", "not linked with itself"},
	} {
		p, err := r.PairOf(ctx, c.s, c.r, "en")
		if err != nil || p.Linkable || !strings.Contains(p.Reason, c.reason) {
			t.Errorf("%s %s: %v %+v", c.s, c.r, err, p)
		}
	}
	for _, c := range [][2]string{{"HmIP-RF/NOPE:1", "HmIP-RF/00000000000014:2"}, {"HmIP-RF", "HmIP-RF/00000000000014:2"}, {"Nope/X:1", "HmIP-RF/00000000000014:2"}, {"HmIP-RF/00000000000010", "HmIP-RF/00000000000014:2"}} {
		if _, err := r.PairOf(ctx, c[0], c[1], "en"); !errors.Is(err, links.ErrNotFound) {
			t.Errorf("%v: %v", c, err)
		}
	}
}

func TestComposeCreateAndUndo(t *testing.T) {
	r := writer(t)
	defer cleanup(t, r, [2]string{wSender, wRecv1})
	c := compose(t, r, "de", links.Change{Op: "create", Sender: wSender, Receiver: wRecv1, Profile: intp(3), Times: map[string]float64{"SHORT_ON_TIME": 180}})
	if len(c.Plan.Steps) != 2 || c.Plan.Steps[0].Op != "add" || c.Plan.Steps[1].Op != "link" || c.Plan.Revision == "" {
		t.Fatalf("plan %+v", c.Plan)
	}
	if c.Plan.Steps[0].Name != "Wandtaster Flur rechts → Licht Treppe" {
		t.Errorf("name %q", c.Plan.Steps[0].Name)
	}
	v := c.Plan.Steps[1].Values
	if fmt.Sprint(v["SHORT_ON_TIME_BASE"], v["SHORT_ON_TIME_FACTOR"], v["SHORT_JT_ON"]) != "3 18 4" {
		t.Errorf("values %v", v)
	}
	if len(c.Lines) != 1 || c.Lines[0].Op != "create" || !strings.HasPrefix(c.Lines[0].Summary, "Schalter ein / aus") || !strings.Contains(c.Lines[0].Summary, "3 min") {
		t.Errorf("lines %+v", c.Lines)
	}
	if len(c.Undo.Steps) != 1 || c.Undo.Steps[0].Op != "remove" || len(c.Tables) != 0 || len(c.Warnings) != 0 {
		t.Errorf("undo %+v tables %+v warnings %+v", c.Undo, c.Tables, c.Warnings)
	}
	c.Plan.Note, c.Plan.NoteKey = "a name", links.NoteProposed
	res := apply(t, r, c.Plan)
	row, ok := linked(t, r, wSender, wRecv1)
	if !ok || !strings.HasPrefix(row.Summary, "Schalter ein / aus") {
		t.Fatalf("not made: %+v", row)
	}
	es, _ := r.Journal.List(links.JournalQuery{})
	if len(es) == 0 || es[0].Note != "a name" || es[0].NoteKey != links.NoteProposed {
		t.Errorf("journal %+v", es)
	}
	c.Undo.Revision = res.Revision
	apply(t, r, c.Undo)
	if _, ok := linked(t, r, wSender, wRecv1); ok {
		t.Error("the undo left the link")
	}
}

func TestComposeChangeDeleteMove(t *testing.T) {
	r := writer(t)
	ctx := context.Background()
	// a change of the hall light's link: to "switch on" with a sender-side nothing
	c := compose(t, r, "en", links.Change{Op: "change", Sender: "00000000000010:1", Receiver: "00000000000014:2", Profile: intp(1), Name: "Flur"})
	if len(c.Lines) != 1 || c.Lines[0].Before != "Switch - on / off" || !strings.HasPrefix(c.Lines[0].Summary, "Switch - on") || c.Lines[0].Summary == c.Lines[0].Before {
		t.Errorf("lines %+v", c.Lines)
	}
	before := stored(t, r, "00000000000014:2", "00000000000010:1")
	res := apply(t, r, c.Plan)
	if row, _ := linked(t, r, "00000000000010:1", "00000000000014:2"); row.Name != "Flur" || row.Summary == "Schalter ein / aus" {
		t.Errorf("changed %+v", row)
	}
	c.Undo.Revision = res.Revision
	apply(t, r, c.Undo)
	if row, _ := linked(t, r, "00000000000010:1", "00000000000014:2"); row.Name != "" || row.Summary != "Schalter ein / aus" {
		t.Errorf("undone %+v", row)
	}
	after := stored(t, r, "00000000000014:2", "00000000000010:1")
	for k, v := range before {
		if after[k] != v {
			t.Errorf("%s: %v, was %v", k, after[k], v)
		}
	}

	// a delete, and its undo makes the link again with its values
	c = compose(t, r, "en", links.Change{Op: "delete", Sender: "00000000000011:1", Receiver: "00000000000006:3"})
	if c.Lines[0].Before == "" || c.Undo.Steps[0].Op != "add" {
		t.Errorf("delete %+v %+v", c.Lines, c.Undo)
	}
	was := stored(t, r, "00000000000006:3", "00000000000011:1")
	res = apply(t, r, c.Plan)
	if _, ok := linked(t, r, "00000000000011:1", "00000000000006:3"); ok {
		t.Fatal("not deleted")
	}
	c.Undo.Revision = res.Revision
	apply(t, r, c.Undo)
	if got := stored(t, r, "00000000000006:3", "00000000000011:1"); got["SHORT_ON_LEVEL"] != was["SHORT_ON_LEVEL"] || got["UI_HINT"] != was["UI_HINT"] {
		t.Errorf("made again %v, was %v", got, was)
	}

	// the dimmer's own keys from A to C, with the warning
	c = compose(t, r, "de", links.Change{Op: "move", Sender: "00000000000006:1", Receiver: "00000000000006:3", To: "00000000000006:5"})
	if len(c.Warnings) != 1 || c.Warnings[0].Code != links.WarnKeysMoved || c.Warnings[0].Device != "Dimmer Wohnzimmer" || c.Warnings[0].Channel != "00000000000006:5" {
		t.Errorf("warnings %+v", c.Warnings)
	}
	if c.Lines[0].To == nil || c.Lines[0].To.Letter != "C" || c.Lines[0].Receiver.Letter != "A" {
		t.Errorf("lines %+v", c.Lines)
	}
	if c.Plan.Steps[0].Op != "remove" || c.Plan.Steps[1].Op != "add" || c.Plan.Steps[1].Receiver != "00000000000006:5" {
		t.Errorf("plan %+v", c.Plan.Steps)
	}
	res = apply(t, r, c.Plan)
	if _, ok := linked(t, r, "00000000000006:1", "00000000000006:5"); !ok {
		t.Fatal("not moved")
	}
	c.Undo.Revision = res.Revision
	apply(t, r, c.Undo)
	if _, ok := linked(t, r, "00000000000006:1", "00000000000006:3"); !ok {
		t.Fatal("not moved back")
	}
	if _, ok := linked(t, r, "00000000000006:1", "00000000000006:5"); ok {
		t.Fatal("C kept the keys")
	}
	_ = ctx
}

func TestComposeRuleWeekTable(t *testing.T) {
	r := writer(t)
	// C of the first output (a program writes it) blocks by AND_INVERS
	c := compose(t, r, "en", links.Change{Op: "rule", Channel: "00000000000014:4", Rule: "andinvers"})
	if len(c.Lines) != 1 || c.Lines[0].Rule != "LOGIC_ANDINVERS" || c.Lines[0].Was != "LOGIC_OR" || c.Lines[0].RuleText == "" {
		t.Errorf("lines %+v", c.Lines)
	}
	if len(c.Warnings) != 1 || c.Warnings[0].Code != links.WarnRuleLater {
		t.Errorf("warnings %+v", c.Warnings)
	}
	if len(c.Tables) != 1 {
		t.Fatalf("tables %+v", c.Tables)
	}
	tb := c.Tables[0]
	if tb.Output != "00000000000014:1" || strings.Join(tb.Letters, "") != "ABC" || tb.Rules[2] != "LOGIC_ANDINVERS" || tb.Rules[1] != "LOGIC_AND" || len(tb.Rows) != 8 {
		t.Fatalf("table %+v", tb)
	}
	for _, row := range tb.Rows {
		a, b, cc := row.Inputs[0], row.Inputs[1], row.Inputs[2]
		want := 0.0
		if a == 1 && b == 1 && cc == 0 {
			want = 1
		}
		if row.Output != want {
			t.Errorf("row %v: %v, want %v", row.Inputs, row.Output, want)
		}
	}
	res := apply(t, r, c.Plan)
	c.Undo.Revision = res.Revision
	apply(t, r, c.Undo)
	if v := stored(t, r, "00000000000014:4", "MASTER")["LOGIC_COMBINATION"]; v != 1.0 {
		t.Errorf("the rule is %v after the undo", v)
	}

	// a week-program entry of the actuator, and back
	c = compose(t, r, "en", links.Change{Op: "week", Channel: "00000000000014:33", Values: map[string]any{"01_WP_FIXED_HOUR": 7}})
	if c.Lines[0].Op != "week" || c.Plan.Steps[0].Op != "master" || c.Undo.Steps[0].Values["01_WP_FIXED_HOUR"] != 6.0 {
		t.Errorf("week %+v %+v", c.Lines, c.Undo)
	}
	res = apply(t, r, c.Plan)
	c.Undo.Revision = res.Revision
	apply(t, r, c.Undo)
	if v := stored(t, r, "00000000000014:33", "MASTER")["01_WP_FIXED_HOUR"]; v != 6.0 {
		t.Errorf("the entry is %v after the undo", v)
	}
}

func TestComposeRefusals(t *testing.T) {
	r := writer(t)
	ctx := context.Background()
	for _, c := range []struct {
		name string
		ch   []links.Change
		want string
	}{
		{"none", nil, "there are no changes"},
		{"no sender", []links.Change{{Op: "create", Receiver: wRecv1}}, "sender and receiver are needed"},
		{"no channel", []links.Change{{Op: "create", Sender: "NOPE:1", Receiver: wRecv1}}, "there is no channel NOPE:1"},
		{"twice", []links.Change{{Op: "create", Sender: wSender, Receiver: wRecv1, Profile: intp(3)}, {Op: "delete", Sender: wSender, Receiver: wRecv1}}, "twice"},
		{"exists", []links.Change{{Op: "create", Sender: "00000000000010:1", Receiver: "00000000000014:2", Profile: intp(3)}}, "is there already"},
		{"no profile", []links.Change{{Op: "create", Sender: wSender, Receiver: wRecv1}}, "needs a profile"},
		{"bad profile", []links.Change{{Op: "create", Sender: wSender, Receiver: wRecv1, Profile: intp(77)}}, "has no profile 77"},
		{"bad time", []links.Change{{Op: "create", Sender: wSender, Receiver: wRecv1, Profile: intp(3), Times: map[string]float64{"SHORT_NOPE_TIME": 3}}}, "no duration"},
		{"change missing", []links.Change{{Op: "change", Sender: wSender, Receiver: wRecv1, Profile: intp(3)}}, "there is no link"},
		{"change bad profile", []links.Change{{Op: "change", Sender: "00000000000010:1", Receiver: "00000000000014:2", Profile: intp(77)}}, "has no profile 77"},
		{"change bad time", []links.Change{{Op: "change", Sender: "00000000000010:1", Receiver: "00000000000014:2", Times: map[string]float64{"X": 1}}}, "no duration"},
		{"change nothing", []links.Change{{Op: "change", Sender: "00000000000010:1", Receiver: "00000000000014:2", Profile: intp(3)}}, "changes nothing"},
		{"delete missing", []links.Change{{Op: "delete", Sender: wSender, Receiver: wRecv1}}, "there is no link"},
		{"move missing", []links.Change{{Op: "move", Sender: wSender, Receiver: wRecv1, To: "00000000000014:7"}}, "there is no link"},
		{"move nowhere", []links.Change{{Op: "move", Sender: "00000000000010:1", Receiver: "00000000000014:2", To: "NOPE:2"}}, "there is no channel"},
		{"move out", []links.Change{{Op: "move", Sender: "00000000000010:1", Receiver: "00000000000014:2", To: "00000000000014:6"}}, "within one output"},
		{"move onto", []links.Change{{Op: "move", Sender: "00000000000006:1", Receiver: "00000000000006:3", To: "00000000000006:3"}}, "within one output"},
		{"rule nowhere", []links.Change{{Op: "rule", Channel: "NOPE:1", Rule: "LOGIC_OR"}}, "there is no channel"},
		{"rule not virtual", []links.Change{{Op: "rule", Channel: "00000000000014:1", Rule: "LOGIC_OR"}}, "no virtual channel"},
		{"rule empty", []links.Change{{Op: "rule", Channel: "00000000000014:3"}}, "rule is empty"},
		{"rule same", []links.Change{{Op: "rule", Channel: "00000000000014:3", Rule: "LOGIC_AND"}}, "has this rule already"},
		{"week nowhere", []links.Change{{Op: "week", Channel: "NOPE:1"}}, "there is no channel"},
		{"week not week", []links.Change{{Op: "week", Channel: "00000000000014:3", Values: map[string]any{"01_WP_FIXED_HOUR": 1}}}, "not the device's week program"},
		{"week empty", []links.Change{{Op: "week", Channel: "00000000000014:33"}}, "values are empty"},
		{"week same", []links.Change{{Op: "week", Channel: "00000000000014:33", Values: map[string]any{"01_WP_FIXED_HOUR": 6}}}, "has these entries already"},
		{"unknown", []links.Change{{Op: "toggle"}}, "unknown op"},
	} {
		_, err := r.Compose(ctx, "HmIP-RF", "", c.ch, "en")
		var ce *links.ComposeError
		if !errors.As(err, &ce) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	// a value the description does not allow is the check's
	_, err := r.Compose(ctx, "HmIP-RF", "", []links.Change{{Op: "create", Sender: wSender, Receiver: wRecv1, Profile: intp(3), Values: map[string]any{"SHORT_ON_TIME_FACTOR": 999}}}, "en")
	if p := problems(err); len(p) != 1 || !strings.Contains(p[0], "SHORT_ON_TIME_FACTOR") {
		t.Errorf("check: %v", err)
	}
	// a list that moved, an interface that is not there or is Logic's own
	if _, err := r.Compose(ctx, "HmIP-RF", "0000", []links.Change{{Op: "delete"}}, "en"); !errors.Is(err, links.ErrChanged) {
		t.Errorf("stale: %v", err)
	}
	for _, iface := range []string{"Nope", "Logic"} {
		if _, err := r.Compose(ctx, iface, "", []links.Change{{Op: "delete"}}, "en"); !errors.Is(err, links.ErrNotFound) {
			t.Errorf("%s: %v", iface, err)
		}
	}
}
