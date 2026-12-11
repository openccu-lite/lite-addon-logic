package links_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/openccu-lite/lite-addon-logic/internal/links"
)

// The write path against hm-simulator behind the fake system: plans checked, applied, undone,
// waiting for a device, removed and made again, and the journal of it all. Every test leaves the
// simulator's links as it found them (the read tests count them).

const (
	wSender = "00000000000010:2" // Wandtaster Flur rechts
	wRecv1  = "00000000000014:6" // Licht Treppe (A of the actuator's second output)
	wRecv2  = "00000000000014:10"
)

func writer(t *testing.T) *links.Reader {
	t.Helper()
	r := newReader()
	r.Gap = -1
	r.Journal = &links.Journal{Path: filepath.Join(t.TempDir(), "links.jsonl")}
	return r
}

// scenario calls the simulator's scenario API through the fake system.
func scenario(t *testing.T, call string, args ...any) {
	t.Helper()
	if args == nil {
		args = []any{}
	}
	b, _ := json.Marshal(args)
	res, err := http.Post(srv.URL+"/dev/scenario/"+call, "application/json", strings.NewReader(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("scenario %s: %d", call, res.StatusCode)
	}
}

func late(t *testing.T, method string, times int) {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"iface": "HmIP-RF", "method": method, "times": times})
	res, err := http.Post(srv.URL+"/dev/late", "application/json", strings.NewReader(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
}

func linked(t *testing.T, r *links.Reader, sender, receiver string) (links.Row, bool) {
	t.Helper()
	l, err := r.List(context.Background(), links.Query{Lang: "de"})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range l.Links {
		if row.Sender.Address == sender && row.Receiver.Address == receiver {
			return row, true
		}
	}
	return links.Row{}, false
}

// stored reads a LINK paramset straight from the simulator.
func stored(t *testing.T, r *links.Reader, receiver, sender string) map[string]any {
	t.Helper()
	raw, err := r.Lite.Call(context.Background(), "HmIP-RF", "getParamset", receiver, sender)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return out
}

func cleanup(t *testing.T, r *links.Reader, pairs ...[2]string) {
	t.Helper()
	for _, p := range pairs {
		_, _ = r.Lite.Call(context.Background(), "HmIP-RF", "removeLink", p[0], p[1])
	}
	_ = r.Refresh(context.Background(), "HmIP-RF")
}

func problems(err error) []string {
	var ce *links.CheckError
	if !errors.As(err, &ce) {
		return nil
	}
	var out []string
	for _, p := range ce.Problems {
		s := p.Message
		if p.Parameter != "" {
			s = p.Parameter + " " + s
		}
		out = append(out, s)
	}
	return out
}

func TestCheck(t *testing.T) {
	r := writer(t)
	ctx := context.Background()
	if _, err := r.Check(ctx, links.Plan{Interface: "Logic"}); !errors.Is(err, links.ErrNotFound) {
		t.Errorf("own interface: %v", err)
	}
	if _, err := r.Check(ctx, links.Plan{Interface: "HmIP-RF", Revision: "stale", Steps: []links.Step{{Op: "remove", Sender: "a:1", Receiver: "b:1"}}}); !errors.Is(err, links.ErrChanged) {
		t.Errorf("stale revision: %v", err)
	}
	for _, c := range []struct {
		name  string
		steps []links.Step
		want  string
	}{
		{"empty", nil, "no steps"},
		{"unknown op", []links.Step{{Op: "explode"}}, "unknown step"},
		{"unknown channel", []links.Step{{Op: "add", Sender: "NOPE:1", Receiver: wRecv1}}, "no channel NOPE:1"},
		{"a device is no channel", []links.Step{{Op: "add", Sender: "00000000000010", Receiver: wRecv1}}, "no channel 00000000000010"},
		{"itself", []links.Step{{Op: "add", Sender: wRecv1, Receiver: wRecv1}}, "with itself"},
		{"roles", []links.Step{{Op: "add", Sender: wRecv1, Receiver: wSender}}, "roles do not meet"},
		{"there already", []links.Step{{Op: "add", Sender: "00000000000010:1", Receiver: "00000000000014:2"}}, "there already"},
		{"no link to write", []links.Step{{Op: "link", Sender: wSender, Receiver: wRecv1, Values: map[string]any{"SHORT_ON_TIME_FACTOR": 3.0}}}, "no link"},
		{"no info without a link", []links.Step{{Op: "info", Sender: wSender, Receiver: wRecv1}}, "no link"},
		{"info of an unknown channel", []links.Step{{Op: "info", Sender: "NOPE:1", Receiver: wRecv1}}, "no channel"},
		{"info of an unknown receiver", []links.Step{{Op: "info", Sender: wSender, Receiver: "NOPE:1"}}, "no channel"},
		{"link of an unknown channel", []links.Step{{Op: "link", Sender: "NOPE:1", Receiver: wRecv1, Values: map[string]any{"X": 1.0}}}, "no channel"},
		{"remove names both", []links.Step{{Op: "remove", Sender: wSender}}, "are needed"},
		{"no values", []links.Step{{Op: "add", Sender: wSender, Receiver: wRecv1}, {Op: "link", Sender: wSender, Receiver: wRecv1}}, "no values"},
		{"side", []links.Step{{Op: "add", Sender: wSender, Receiver: wRecv1}, {Op: "link", Sender: wSender, Receiver: wRecv1, Side: "middle", Values: map[string]any{"X": 1.0}}}, "side is"},
		{"enum index", []links.Step{{Op: "add", Sender: wSender, Receiver: wRecv1}, {Op: "link", Sender: wSender, Receiver: wRecv1, Values: map[string]any{"SHORT_PROFILE_ACTION_TYPE": 99.0}}}, "SHORT_PROFILE_ACTION_TYPE 99 is not one of"},
		{"enum name", []links.Step{{Op: "add", Sender: wSender, Receiver: wRecv1}, {Op: "link", Sender: wSender, Receiver: wRecv1, Values: map[string]any{"SHORT_PROFILE_ACTION_TYPE": "LOGIC_FOO"}}}, `"LOGIC_FOO" is not one of`},
		{"range", []links.Step{{Op: "add", Sender: wSender, Receiver: wRecv1}, {Op: "link", Sender: wSender, Receiver: wRecv1, Values: map[string]any{"SHORT_ON_TIME_FACTOR": 32.0}}}, "32 is above 31"},
		{"unknown parameter", []links.Step{{Op: "add", Sender: wSender, Receiver: wRecv1}, {Op: "link", Sender: wSender, Receiver: wRecv1, Values: map[string]any{"NONSENSE": 1.0}}}, "not a parameter"},
		{"the sender's side has nothing", []links.Step{{Op: "add", Sender: wSender, Receiver: wRecv1}, {Op: "link", Sender: wSender, Receiver: wRecv1, Side: "sender", Values: map[string]any{"X": 1.0}}}, "X is not a parameter"},
		{"power-up is the device page's", []links.Step{{Op: "master", Channel: wRecv1, Values: map[string]any{"POWERUP_JUMPTARGET": 2.0}}}, "not a setting Logic changes"},
		{"a rule outside its list", []links.Step{{Op: "master", Channel: wRecv1, Values: map[string]any{"LOGIC_COMBINATION": 99.0}}}, "LOGIC_COMBINATION 99 is not one of"},
		{"master without values", []links.Step{{Op: "master", Channel: wRecv1}}, "no values"},
		{"master of no channel", []links.Step{{Op: "master", Channel: "NOPE:1", Values: map[string]any{"LOGIC_COMBINATION": 1.0}}}, "no channel"},
		{"a level of a key", []links.Step{{Op: "level", Channel: wSender, Parameter: "STATE", Value: true}}, "only the level of a virtual channel"},
		{"a level of no channel", []links.Step{{Op: "level", Channel: "NOPE:1", Parameter: "STATE", Value: true}}, "no channel"},
		{"a level that is no boolean", []links.Step{{Op: "level", Channel: wRecv1, Parameter: "STATE", Value: "maybe"}}, `"maybe" is not true or false`},
	} {
		_, err := r.Check(ctx, links.Plan{Interface: "HmIP-RF", Steps: c.steps})
		got := strings.Join(problems(err), "; ")
		if !strings.Contains(got, c.want) {
			t.Errorf("%s: %q (%v), want %q", c.name, got, err, c.want)
		}
	}
	// what passes, with every value in the type it is written in
	out, err := r.Check(ctx, links.Plan{Interface: "HmIP-RF", Steps: []links.Step{
		{Op: "add", Sender: wSender, Receiver: wRecv1},
		{Op: "link", Sender: wSender, Receiver: wRecv1, Values: map[string]any{"SHORT_PROFILE_ACTION_TYPE": "PROFILE_ACTION_TYPE_JUMP", "SHORT_ON_TIME_FACTOR": "10", "SHORT_MULTIEXECUTE": "true"}},
		{Op: "master", Channel: wRecv1, Values: map[string]any{"LOGIC_COMBINATION": "LOGIC_AND"}},
		{Op: "level", Channel: wRecv1, Parameter: "STATE", Value: 1.0},
		{Op: "remove", Sender: wSender, Receiver: wRecv1},
		{Op: "add", Sender: wSender, Receiver: wRecv1},
	}})
	if err != nil {
		t.Fatal(err)
	}
	v := out.Steps[1].Values
	if v["SHORT_PROFILE_ACTION_TYPE"] != 1 || v["SHORT_ON_TIME_FACTOR"] != 10 || v["SHORT_MULTIEXECUTE"] != true || out.Steps[1].Side != "receiver" {
		t.Errorf("coerced %#v", out.Steps[1])
	}
	if out.Steps[2].Values["LOGIC_COMBINATION"] != 2 || out.Steps[3].Value != true {
		t.Errorf("master %#v level %#v", out.Steps[2], out.Steps[3])
	}
	if (&links.CheckError{Problems: []links.Problem{{Step: 0, Parameter: "P", Message: "m"}, {Step: 1, Message: "n"}}}).Error() != "step 1 P: m; step 2: n" {
		t.Error("the check error's words")
	}
}

func TestApplyCreateChangeRemove(t *testing.T) {
	r := writer(t)
	ctx := context.Background()
	defer cleanup(t, r, [2]string{wSender, wRecv1}, [2]string{wSender, wRecv2})
	l, err := r.List(ctx, links.Query{})
	if err != nil {
		t.Fatal(err)
	}
	rev := ""
	for _, i := range l.Interfaces {
		if i.Name == "HmIP-RF" {
			rev = i.Revision
		}
	}
	values := map[string]any{"SHORT_PROFILE_ACTION_TYPE": "PROFILE_ACTION_TYPE_JUMP", "SHORT_ON_TIME_FACTOR": 10.0, "SHORT_ON_TIME_BASE": 1.0, "SHORT_MULTIEXECUTE": "true"}
	res, err := r.Apply(ctx, links.Plan{Interface: "HmIP-RF", Revision: rev, Steps: []links.Step{
		{Op: "add", Sender: wSender, Receiver: wRecv1, Name: "Flur rechts mit Treppe"},
		{Op: "link", Sender: wSender, Receiver: wRecv1, Values: values},
		{Op: "add", Sender: wSender, Receiver: wRecv2, Name: "Flur rechts mit 10"},
		{Op: "link", Sender: wSender, Receiver: wRecv2, Values: values},
	}}, "anna")
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != links.StepDone || res.Revision == rev || res.RolledBack {
		t.Fatalf("result %+v", res)
	}
	for _, s := range res.Steps {
		if s.Status != links.StepDone || len(s.Differs) > 0 {
			t.Errorf("step %+v", s)
		}
	}
	row, ok := linked(t, r, wSender, wRecv1)
	if !ok || row.Name != "Flur rechts mit Treppe" {
		t.Fatalf("made: %v %+v", ok, row)
	}
	if v := stored(t, r, wRecv1, wSender); v["SHORT_ON_TIME_FACTOR"] != 10.0 || v["SHORT_MULTIEXECUTE"] != true || v["SHORT_PROFILE_ACTION_TYPE"] != 1.0 {
		t.Errorf("stored %v", v)
	}
	// the same plan again: the links are there now (and the revision moved)
	if _, err := r.Apply(ctx, links.Plan{Interface: "HmIP-RF", Revision: rev, Steps: []links.Step{{Op: "remove", Sender: wSender, Receiver: wRecv1}}}, "anna"); !errors.Is(err, links.ErrChanged) {
		t.Errorf("stale: %v", err)
	}
	if _, err := r.Apply(ctx, links.Plan{Interface: "HmIP-RF", Steps: []links.Step{{Op: "add", Sender: wSender, Receiver: wRecv1}}}, "anna"); problems(err) == nil {
		t.Errorf("twice: %v", err)
	}

	// a change: a value and the name
	res, err = r.Apply(ctx, links.Plan{Interface: "HmIP-RF", Steps: []links.Step{
		{Op: "link", Sender: wSender, Receiver: wRecv1, Values: map[string]any{"SHORT_ON_TIME_FACTOR": 20.0}},
		{Op: "info", Sender: wSender, Receiver: wRecv1, Name: "Treppe", Description: "drei Minuten"},
	}}, "bert")
	if err != nil || res.Status != links.StepDone {
		t.Fatalf("change: %v %+v", err, res)
	}
	if row, _ := linked(t, r, wSender, wRecv1); row.Name != "Treppe" || row.Description != "drei Minuten" {
		t.Errorf("renamed %+v", row)
	}

	// remove, with the snapshot that makes it again
	snap, err := r.Remove(ctx, "HmIP-RF", wSender, wRecv1, "anna")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := linked(t, r, wSender, wRecv1); ok {
		t.Fatal("still linked")
	}
	if snap.Name != "Treppe" || snap.ReceiverValues["SHORT_ON_TIME_FACTOR"] != 20.0 || len(snap.Undo.Steps) != 2 || snap.Undo.Revision == "" {
		t.Errorf("snapshot %+v", snap)
	}
	if _, err := r.Remove(ctx, "HmIP-RF", wSender, wRecv1, "anna"); !errors.Is(err, links.ErrNotFound) {
		t.Errorf("removed twice: %v", err)
	}
	res, err = r.Apply(ctx, snap.Undo, "anna")
	if err != nil || res.Status != links.StepDone {
		t.Fatalf("undo: %v %+v", err, res)
	}
	if row, ok := linked(t, r, wSender, wRecv1); !ok || row.Name != "Treppe" {
		t.Errorf("made again %v %+v", ok, row)
	}
	if v := stored(t, r, wRecv1, wSender); v["SHORT_ON_TIME_FACTOR"] != 20.0 {
		t.Errorf("made again with %v", v["SHORT_ON_TIME_FACTOR"])
	}
	// a remove of what is gone already is done; a test press
	if err := r.Test(ctx, "HmIP-RF", wSender, wRecv1, true); err != nil {
		t.Errorf("test: %v", err)
	}
	if err := r.Test(ctx, "HmIP-RF", wRecv2, wRecv1, false); !errors.Is(err, links.ErrNotFound) {
		t.Errorf("test of no link: %v", err)
	}
	if err := r.Test(ctx, "Nope", wSender, wRecv1, false); !errors.Is(err, links.ErrNotFound) {
		t.Errorf("test on no interface: %v", err)
	}

	// the journal: newest first, who, before and after
	entries, err := r.Journal.List(links.JournalQuery{})
	if err != nil {
		t.Fatal(err)
	}
	var actions []string
	for _, e := range entries {
		actions = append(actions, e.Action+":"+e.User+":"+e.Receiver)
	}
	want := "create:anna:" + wRecv1 + " delete:anna:" + wRecv1 + " change:bert:" + wRecv1 + " create:anna:" + wRecv2 + " create:anna:" + wRecv1
	if strings.Join(actions, " ") != want {
		t.Fatalf("journal %v", actions)
	}
	change := entries[2]
	if change.Before.Values["SHORT_ON_TIME_FACTOR"] != 10.0 || change.After.Values["SHORT_ON_TIME_FACTOR"] != 20.0 || change.Before.Name != "Flur rechts mit Treppe" || change.After.Name != "Treppe" {
		t.Errorf("change %+v %+v", change.Before, change.After)
	}
	if change.SenderName != "Wandtaster Flur rechts" || change.ReceiverName != "Licht Treppe" || change.After.Summary["de"] == "" || change.After.Summary["en"] == "" {
		t.Errorf("names and sentences %+v %+v", change, change.After.Summary)
	}
	if del := entries[1]; del.After != nil || del.Before.Values["SHORT_ON_TIME_FACTOR"] != 20.0 {
		t.Errorf("delete %+v", del)
	}
	if one, _ := r.Journal.List(links.JournalQuery{Interface: "HmIP-RF", Sender: wSender, Receiver: wRecv2, Limit: 5}); len(one) != 1 {
		t.Errorf("one link's journal: %d", len(one))
	}
}

func TestApplyRollback(t *testing.T) {
	r := writer(t)
	ctx := context.Background()
	defer cleanup(t, r, [2]string{wSender, wRecv1}, [2]string{wSender, wRecv2})
	defer scenario(t, "clearFaults")
	if res, err := r.Apply(ctx, links.Plan{Interface: "HmIP-RF", Steps: []links.Step{
		{Op: "add", Sender: wSender, Receiver: wRecv2, Name: "zwei"},
		{Op: "link", Sender: wSender, Receiver: wRecv2, Values: map[string]any{"SHORT_ON_TIME_FACTOR": 5.0}},
	}}, ""); err != nil || res.Status != links.StepDone {
		t.Fatalf("setup %v %+v", err, res)
	}
	// one step the interface refuses: failed, nothing to undo
	scenario(t, "injectFault", map[string]any{"method": "putParamset", "fault": "invalidValue", "times": 1, "iface": "hmip"})
	res, err := r.Apply(ctx, links.Plan{Interface: "HmIP-RF", Steps: []links.Step{
		{Op: "link", Sender: wSender, Receiver: wRecv2, Values: map[string]any{"SHORT_ON_TIME_FACTOR": 7.0}},
	}}, "")
	if err != nil || res.Status != links.StepFailed || res.Steps[0].Status != links.StepFailed || res.Steps[0].Error == "" || len(res.UndoErrors) > 0 {
		t.Fatalf("refused: %v %+v", err, res)
	}
	if v := stored(t, r, wRecv2, wSender)["SHORT_ON_TIME_FACTOR"]; v != 5.0 {
		t.Errorf("kept %v", v)
	}
	readMaster := func() any {
		raw, _ := r.Lite.Call(ctx, "HmIP-RF", "getParamset", wRecv1, "MASTER")
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		return m["LOGIC_COMBINATION"]
	}
	rule := readMaster()
	// a value changed, a rule, a link removed, one added - and the last step fails: all undone
	scenario(t, "injectFault", map[string]any{"method": "setLinkInfo", "fault": "notReachable", "times": 1, "iface": "hmip"})
	res, err = r.Apply(ctx, links.Plan{Interface: "HmIP-RF", Steps: []links.Step{
		{Op: "link", Sender: wSender, Receiver: wRecv2, Values: map[string]any{"SHORT_ON_TIME_FACTOR": 9.0}},
		{Op: "master", Channel: wRecv1, Values: map[string]any{"LOGIC_COMBINATION": "LOGIC_XOR"}},
		{Op: "remove", Sender: wSender, Receiver: wRecv2},
		{Op: "add", Sender: wSender, Receiver: wRecv1, Name: "neu"},
		{Op: "level", Channel: wRecv1, Parameter: "STATE", Value: true},
		{Op: "info", Sender: wSender, Receiver: wRecv1, Name: "anders"},
	}}, "carla")
	if err != nil || res.Status != links.StepFailed || !res.RolledBack || len(res.UndoErrors) > 0 {
		t.Fatalf("rollback: %v %+v", err, res)
	}
	var got []string
	for _, s := range res.Steps {
		got = append(got, s.Status)
	}
	if strings.Join(got, ",") != "undone,undone,undone,undone,undone,failed" {
		t.Errorf("steps %v", got)
	}
	if _, ok := linked(t, r, wSender, wRecv1); ok {
		t.Error("the new link stayed")
	}
	row, ok := linked(t, r, wSender, wRecv2)
	if !ok || row.Name != "zwei" {
		t.Errorf("the removed link: %v %+v", ok, row)
	}
	if v := stored(t, r, wRecv2, wSender)["SHORT_ON_TIME_FACTOR"]; v != 5.0 {
		t.Errorf("its values: %v", v)
	}
	if got := readMaster(); got != rule {
		t.Errorf("the rule: %v, want %v", got, rule)
	}
	entries, _ := r.Journal.List(links.JournalQuery{})
	if len(entries) < 3 || entries[0].Action != "rule" || entries[0].Status != links.StepFailed || entries[0].Note == "" {
		t.Errorf("the journal records the failure: %+v", entries)
	}
	// a rule that goes through is journalled with its value before
	res, err = r.Apply(ctx, links.Plan{Interface: "HmIP-RF", Steps: []links.Step{{Op: "master", Channel: wRecv1, Values: map[string]any{"LOGIC_COMBINATION": "LOGIC_XOR"}}}}, "carla")
	if err != nil || res.Status != links.StepDone {
		t.Fatalf("rule: %v %+v", err, res)
	}
	entries, _ = r.Journal.List(links.JournalQuery{Limit: 1})
	if e := entries[0]; e.Action != "rule" || e.Before.Values["LOGIC_COMBINATION"] != rule || e.After.Values["LOGIC_COMBINATION"] != 3.0 {
		t.Errorf("rule entry %+v %+v", e.Before, e.After)
	}
	if _, err := r.Apply(ctx, links.Plan{Interface: "HmIP-RF", Steps: []links.Step{{Op: "master", Channel: wRecv1, Values: map[string]any{"LOGIC_COMBINATION": rule}}}}, ""); err != nil {
		t.Fatal(err)
	}
}

func TestApplyPending(t *testing.T) {
	r := writer(t)
	ctx := context.Background()
	defer cleanup(t, r, [2]string{wSender, wRecv1})
	// the interface takes the link, the device does not answer: it waits, the values with it
	late(t, "addLink", 1)
	res, err := r.Apply(ctx, links.Plan{Interface: "HmIP-RF", Steps: []links.Step{
		{Op: "add", Sender: wSender, Receiver: wRecv1, Name: "wartet"},
		{Op: "link", Sender: wSender, Receiver: wRecv1, Values: map[string]any{"SHORT_ON_TIME_FACTOR": 4.0}},
	}}, "dora")
	if err != nil || res.Status != links.StepPending || res.Steps[0].Status != links.StepPending || res.Steps[1].Status != links.StepPending {
		t.Fatalf("pending: %v %+v", err, res)
	}
	row, ok := linked(t, r, wSender, wRecv1)
	if !ok || !row.Pending {
		t.Fatalf("the list marks it: %v %+v", ok, row)
	}
	if v := stored(t, r, wRecv1, wSender)["SHORT_ON_TIME_FACTOR"]; v == 4.0 {
		t.Fatal("the values went out before the link was listed")
	}
	// the next read sends what waited (Run does it after its reads; here by hand)
	if err := r.Refresh(ctx, "HmIP-RF"); err != nil {
		t.Fatal(err)
	}
	r.RetryWaiting(ctx)
	if v := stored(t, r, wRecv1, wSender)["SHORT_ON_TIME_FACTOR"]; v != 4.0 {
		t.Errorf("sent after the read: %v", v)
	}
	if row, _ := linked(t, r, wSender, wRecv1); row.Pending {
		t.Error("still marked")
	}
	entries, _ := r.Journal.List(links.JournalQuery{})
	if len(entries) < 2 || entries[0].Action != "completed" || entries[1].Status != links.StepPending {
		t.Errorf("journal %+v", entries)
	}
	// a link that does not come at all: failed, nothing to undo
	scenario(t, "injectFault", map[string]any{"method": "addLink", "fault": "notReachable", "times": 1, "iface": "hmip"})
	res, err = r.Apply(ctx, links.Plan{Interface: "HmIP-RF", Steps: []links.Step{{Op: "add", Sender: wSender, Receiver: wRecv2}}}, "")
	if err != nil || res.Status != links.StepFailed {
		t.Errorf("not taken: %v %+v", err, res)
	}
}

func TestDraftAndSenders(t *testing.T) {
	ctx := context.Background()
	r := writer(t)
	d, err := r.Draft(ctx, "HmIP-RF", wSender, wRecv1, "de")
	if err != nil {
		t.Fatal(err)
	}
	if !d.New || d.ReceiverParamset == nil || len(d.ReceiverParamset.Description) == 0 || len(d.ReceiverParamset.Values) == 0 || d.LinksRevision == "" {
		t.Fatalf("draft %+v", d)
	}
	// a linked pair answers the link
	if d, err = r.Draft(ctx, "HmIP-RF", "00000000000010:1", "00000000000014:2", "en"); err != nil || d.New {
		t.Fatalf("linked pair: %v new=%v", err, d != nil && d.New)
	}
	for _, c := range [][3]string{
		{"HmIP-RF", wSender, wSender},
		{"HmIP-RF", wRecv1, wSender},
		{"HmIP-RF", "00000000000010", wRecv1},
	} {
		if _, err := r.Draft(ctx, c[0], c[1], c[2], "en"); !errors.Is(err, links.ErrNoPair) && !errors.Is(err, links.ErrNotFound) {
			t.Errorf("%v: %v", c, err)
		}
	}
	if _, err := r.Draft(ctx, "HmIP-RF", wRecv1, wSender, "en"); !errors.Is(err, links.ErrNoPair) {
		t.Errorf("receiver as sender: %v", err)
	}
	for _, c := range [][3]string{{"Nope", wSender, wRecv1}, {"HmIP-RF", "X:1", wRecv1}} {
		if _, err := r.Draft(ctx, c[0], c[1], c[2], "en"); !errors.Is(err, links.ErrNotFound) {
			t.Errorf("%v: %v", c, err)
		}
	}
	s, err := r.Senders(ctx, "de")
	if err != nil {
		t.Fatal(err)
	}
	var key, central bool
	for _, c := range s {
		key = key || (c.Address == wSender && c.Interface == "HmIP-RF")
		central = central || c.Central
	}
	if !key || len(s) < 5 {
		t.Errorf("senders %d, key %v, central %v", len(s), key, central)
	}
}

// A link from a virtual key of the central unit is tested by pressing the key.
func TestTestCentralKey(t *testing.T) {
	ctx := context.Background()
	r := writer(t)
	const key = "HmIP-RCV-1:5"
	defer cleanup(t, r, [2]string{key, wRecv1})
	if res, err := r.Apply(ctx, links.Plan{Interface: "HmIP-RF", Steps: []links.Step{{Op: "add", Sender: key, Receiver: wRecv1}}}, ""); err != nil || res.Status != links.StepDone {
		t.Fatalf("setup %v %+v", err, res)
	}
	for _, long := range []bool{false, true} {
		if err := r.Test(ctx, "HmIP-RF", key, wRecv1, long); err != nil {
			t.Errorf("long=%v: %v", long, err)
		}
	}
}
