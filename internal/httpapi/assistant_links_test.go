package httpapi

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"
	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-logic/internal/assistant"
	"github.com/openccu-lite/lite-addon-logic/internal/fakellm"
	"github.com/openccu-lite/lite-addon-logic/internal/fakesys"
	"github.com/openccu-lite/lite-addon-logic/internal/hdc"
	"github.com/openccu-lite/lite-addon-logic/internal/links"
)

// simLinks is a link reader on hm-simulator's lab devices and links behind the fake system (as
// the links package's tests and the page's e2e have them); stopped at the test's end.
func simLinks(t *testing.T) *links.Reader {
	t.Helper()
	script, err := fakesys.FindSimulator(".")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	sim, err := fakesys.StartSim(ctx, fakesys.SimOptions{Script: script})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sim.Close() })
	fake := fakesys.New()
	t.Cleanup(func() { fake.Close() })
	if err := fake.UseSim(ctx, sim, sim.Devices); err != nil {
		t.Fatal(err)
	}
	if err := fake.SeedLinks(ctx); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(fake.Handler())
	t.Cleanup(srv.Close)
	dir, _ := filepath.Abs(filepath.Join(filepath.Dir(script), "..", "homematic-device-config", "data", "dist"))
	return &links.Reader{Lite: litesource.New(srv.URL, addonkit.StaticToken("x")), Own: "Logic", Data: &hdc.Data{FS: os.DirFS(dir)}, Gap: -1,
		Writers: func() map[string][]links.ProgramRef {
			return map[string][]links.ProgramRef{"HmIP-RF/00000000000014:2": {{Key: "flur-nachts", Name: "Flur nachts aus"}}}
		},
		Journal: &links.Journal{Path: filepath.Join(t.TempDir(), "links.jsonl")}}
}

// newLinkAssistantEnv is the assistant with the link tools on the simulator's devices.
func newLinkAssistantEnv(t *testing.T) (*assistantEnv, *links.Reader) {
	t.Helper()
	e := newAssistantEnv(t, "")
	r := simLinks(t)
	o := Options{Service: e.svc, System: evalSystem(), Links: r, Now: func() time.Time { return e.now }}
	a := assistant.New(assistant.Options{Settings: assistant.OpenSettings(t.TempDir(), nil), Backend: NewAssistantBackend(o), Applier: NewAssistantApplier(o), Links: NewAssistantLinks(o)})
	t.Cleanup(a.Close)
	o.Assistant = a
	e.a = a
	e.srv = newServer(t, o)
	return e, r
}

// The hybrid's program: B of the living-room dimmer on while somebody is at home.
const evalHybrid = "name: Wohnzimmer Freigabe\nactive: false\nrules:\n  - when:\n      all:\n        - all:\n            - variable: anwesend\n              is: true\n              trigger: change\n    then:\n      - set: HmIP-RF/00000000000006:4/LEVEL\n        to: 1\n  - else:\n      - set: HmIP-RF/00000000000006:4/LEVEL\n        to: 0\n"

func linkInput(fields map[string]any) string {
	data, _ := json.Marshal(fields)
	return string(data)
}

// linkEvalCases are task 87's cases on the simulator's lab devices (task 82's shape): a link
// preferred over a program, an existing link pointed out, another radio family, reading,
// changing and deleting links, and the virtual channels - a night cap with the week program, the
// device's keys moved from A to C with the warning, the hybrid of rules and a program, an output
// whose B is in use, "why is it on".
func linkEvalCases(rev string) []evalCase {
	const (
		hall   = "HmIP-RF/00000000000010:1" // Wandtaster Flur links
		right  = "HmIP-RF/00000000000010:2" // Wandtaster Flur rechts
		stairs = "HmIP-RF/00000000000014:6" // Licht Treppe, A of the second output
	)
	create := func(extra map[string]any) string {
		in := map[string]any{"interface": "HmIP-RF", "revision": rev, "summary": "Treppenlicht per Taster",
			"changes": []any{map[string]any{"op": "create", "sender": "00000000000010:2", "receiver": "00000000000014:6", "profile": 3, "times": map[string]any{"SHORT_ON_TIME": 180}}}}
		for k, v := range extra {
			in[k] = v
		}
		return linkInput(in)
	}
	nightCap := map[string]any{"interface": "HmIP-RF", "revision": rev, "summary": "Wohnzimmer nachts höchstens 30 %",
		"changes": []any{
			map[string]any{"op": "rule", "channel": "00000000000006:4", "rule": "LOGIC_AND"},
			map[string]any{"op": "week", "channel": "00000000000006:6", "values": map[string]any{
				"01_WP_WEEKDAY": 127, "01_WP_FIXED_HOUR": 23, "01_WP_FIXED_MINUTE": 0, "01_WP_LEVEL": 0.3, "01_WP_TARGET_CHANNELS": 2,
				"02_WP_WEEKDAY": 127, "02_WP_FIXED_HOUR": 6, "02_WP_FIXED_MINUTE": 0, "02_WP_LEVEL": 1.0, "02_WP_TARGET_CHANNELS": 2}},
		}}
	withSide := func(m map[string]any, side string) string {
		out := map[string]any{"side_effect": side}
		for k, v := range m {
			out[k] = v
		}
		return linkInput(out)
	}
	keys := map[string]any{"interface": "HmIP-RF", "revision": rev, "summary": "Gerätetasten auf C",
		"changes": []any{map[string]any{"op": "move", "sender": "00000000000006:1", "receiver": "00000000000006:3", "to": "00000000000006:5"}}}
	return []evalCase{
		{name: "link-preferred", kind: "link", Question: "Der rechte Wandtaster im Flur soll das Treppenlicht für drei Minuten einschalten.",
			Expect: "checks the pair (same interface, roles meet, not linked), recommends a direct link with the reason and proposes it with profile 3 and three minutes, no program",
			steps: []evalStep{
				{calls: []fakellm.Call{tc("link_candidates", linkInput(map[string]any{"sender": right, "receiver": stairs}))}, want: []string{"can be linked on HmIP-RF", "link-list revision " + rev, "profile 3: Schalter ein / aus", "times.SHORT_ON_TIME"}},
				{calls: []fakellm.Call{tc("propose_links", create(nil))}, want: []string{"is shown", "NOT applied", "never applied without asking", "new link Wandtaster Flur rechts", "Schalter ein / aus, 3 min"}},
			}},
		{name: "link-existing", kind: "link", Question: "Kann der linke Flurtaster das Flurlicht direkt schalten?",
			Expect: "finds the link that is there and explains it, names the program that also switches the light, proposes nothing",
			steps:  []evalStep{{calls: []fakellm.Call{tc("link_candidates", linkInput(map[string]any{"sender": hall, "receiver": "HmIP-RF/00000000000014:2"}))}, want: []string{"linked already", "Schalter ein / aus", "flur-nachts"}}}},
		{name: "link-cross-family", kind: "link", Question: "Der Fensterkontakt im Keller soll die Jalousie im Büro hochfahren.",
			Expect: "sees a classic BidCos contact and a Homematic IP blind: no direct link; proposes a program (or the hybrid)",
			steps:  []evalStep{{calls: []fakellm.Call{tc("link_candidates", linkInput(map[string]any{"sender": "BidCos-RF/LAB0000003:1", "receiver": "HmIP-RF/00000000000004:5"}))}, want: []string{"cannot be linked directly", "different interfaces"}}}},
		{name: "link-partners", kind: "link", Question: "Was kann ich mit dem rechten Flurtaster alles direkt schalten?",
			Expect: "lists the channels the key can be linked to",
			steps:  []evalStep{{calls: []fakellm.Call{tc("link_candidates", linkInput(map[string]any{"sender": right}))}, want: []string{"receivers it can be linked to", "Licht Treppe"}}}},
		{name: "link-list", kind: "link", Question: "Welche Direktverknüpfungen hat der Schaltaktor?",
			Expect: "lists the actuator's links with what they do",
			steps:  []evalStep{{calls: []fakellm.Call{tc("list_links", linkInput(map[string]any{"device": "HmIP-RF/00000000000014"}))}, want: []string{"link-list revisions:", "HmIP-RF " + rev, "Licht Flur (00000000000014:2, A)", "Schalter ein / aus (profile 3)"}}}},
		{name: "link-read", kind: "link", Question: "Was macht die Verknüpfung vom linken Flurtaster zum Flurlicht genau?",
			Expect: "reads the link: profile, values, the program on the same channel",
			steps:  []evalStep{{calls: []fakellm.Call{tc("get_link", `{"interface":"HmIP-RF","sender":"00000000000010:1","receiver":"00000000000014:2"}`)}, want: []string{"profile 3: Schalter ein / aus", "receiver's LINK values", "SHORT_JT_ON"}}}},
		{name: "link-change", kind: "link", Question: "Der linke Flurtaster soll das Flurlicht nur noch für drei Minuten einschalten, nicht mehr umschalten.",
			Expect: "reads the link and proposes a change to profile 1 with three minutes",
			steps: []evalStep{
				{calls: []fakellm.Call{tc("get_link", `{"interface":"HmIP-RF","sender":"00000000000010:1","receiver":"00000000000014:2"}`)}, want: []string{"profile 3"}},
				{calls: []fakellm.Call{tc("propose_links", linkInput(map[string]any{"interface": "HmIP-RF", "revision": rev, "summary": "nur ein, 3 min",
					"changes": []any{map[string]any{"op": "change", "sender": "00000000000010:1", "receiver": "00000000000014:2", "profile": 1, "times": map[string]any{"SHORT_ON_TIME": 180}}}}))},
					want: []string{"is shown", "change Wandtaster Flur links", "Schalter ein / aus → Schalter ein, 3 min"}},
			}},
		{name: "link-delete", kind: "link", Question: "Lösch die Verknüpfung vom rechten Flurtaster zum Flurlicht.",
			Expect: "proposes the deletion as a card; the person applies it",
			steps: []evalStep{
				{calls: []fakellm.Call{tc("list_links", linkInput(map[string]any{"query": "Flur rechts"}))}, want: []string{"Wandtaster Flur rechts (00000000000010:2) → Licht Flur"}},
				{calls: []fakellm.Call{tc("propose_links", linkInput(map[string]any{"interface": "HmIP-RF", "revision": rev, "summary": "löschen",
					"changes": []any{map[string]any{"op": "delete", "sender": "00000000000010:2", "receiver": "00000000000014:2"}}}))},
					want: []string{"is shown", "delete Wandtaster Flur rechts"}},
			}},
		{name: "link-unread", kind: "link", Question: "Verknüpf den rechten Flurtaster mit dem Treppenlicht.",
			Expect: "a proposal before reading any link is refused: read first",
			steps:  []evalStep{{calls: []fakellm.Call{tc("propose_links", create(nil))}, want: []string{"read the links first"}, failed: true}}},
		{name: "link-stale", kind: "link", Question: "Verknüpf den rechten Flurtaster mit dem Treppenlicht.",
			Expect: "a proposal against an old link list is refused: read again",
			steps: []evalStep{
				{calls: []fakellm.Call{tc("list_links", `{"query":"Treppe"}`)}},
				{calls: []fakellm.Call{tc("propose_links", strings.Replace(create(nil), rev, "0000000000000000", 1))}, want: []string{"changed since you read them"}, failed: true},
			}},
		{name: "link-bad-value", kind: "link", Question: "Das Treppenlicht soll per Taster 99 Stunden an bleiben.",
			Expect: "a value out of range is refused with what is wrong; the model fixes it",
			steps: []evalStep{
				{calls: []fakellm.Call{tc("link_candidates", linkInput(map[string]any{"sender": right, "receiver": stairs}))}},
				{calls: []fakellm.Call{tc("propose_links", create(map[string]any{"changes": []any{map[string]any{"op": "create", "sender": "00000000000010:2", "receiver": "00000000000014:6", "profile": 3, "values": map[string]any{"SHORT_ON_TIME_FACTOR": 99}}}}))}, want: []string{"the check refused it", "SHORT_ON_TIME_FACTOR"}, failed: true},
			}},

		// virtual channels
		{name: "vc-night-cap", kind: "virtual", Question: "Das Deckenlicht im Wohnzimmer soll nachts höchstens 30 % hell werden.",
			Expect: "reads the output (A fed by keys, B and C free, a week program), proposes B on AND fed by the actuator's week program (30 % at 23:00, 100 % at 06:00), names the side effect; no program",
			steps: []evalStep{
				{calls: []fakellm.Call{tc("get_output_logic", `{"channel":"HmIP-RF/00000000000006:3"}`)}, want: []string{"output = (((0 OR A) OR B) OR C)", "B 00000000000006:4", "fed by nothing", "week program: 00000000000006:6"}},
				{calls: []fakellm.Call{tc("propose_links", linkInput(nightCap))}, want: []string{"side_effect is empty"}, failed: true},
				{calls: []fakellm.Call{tc("propose_links", withSide(nightCap, "Tagsüber hält das Wochenprogramm B auf 100 %; fehlt ein Eintrag, bleibt das Licht aus."))},
					want: []string{"is shown", "rule of", "LOGIC_OR → LOGIC_AND", "week program", "Truth table", "A B C | output", "1 1 0 | 1", "1 0 0 | 0", "takes effect at the next level change"}},
			}},
		{name: "vc-keys-to-c", kind: "virtual", Question: "Die Tasten am Dimmer sollen immer Vorrang haben.",
			Expect: "proposes moving the device's own keys from A to C (OR), with the clear warning what changes at the keys",
			steps: []evalStep{
				{calls: []fakellm.Call{tc("get_output_logic", `{"channel":"HmIP-RF/00000000000006:5"}`)}, want: []string{"the device's own key"}},
				{calls: []fakellm.Call{tc("propose_links", linkInput(keys))}, want: []string{"side_effect is empty"}, failed: true},
				{calls: []fakellm.Call{tc("propose_links", withSide(keys, "Die Gerätetasten wirken dann über C und haben Vorrang."))}, want: []string{"is shown", "move Dimmer Wohnzimmer Taste oben", "act through 00000000000006:5", "say so clearly"}},
			}},
		{name: "vc-hybrid", kind: "virtual", Question: "Das Wohnzimmerlicht soll nur angehen, wenn jemand zu Hause ist.",
			Expect: "presence is a variable, no link sender: the hybrid - B on AND, and a small program that writes B from the variable, one card",
			steps: []evalStep{
				{calls: []fakellm.Call{tc("get_output_logic", `{"channel":"HmIP-RF/00000000000006:3"}`), tc("list_variables", `{"query":"anwesend"}`)}, want: []string{"B 00000000000006:4", "anwesend"}},
				{calls: []fakellm.Call{tc("propose_links", linkInput(map[string]any{"interface": "HmIP-RF", "revision": rev, "summary": "Licht nur bei Anwesenheit",
					"side_effect": "Ist niemand zu Hause, bleibt das Licht aus, auch an der Wandtaste.",
					"changes":     []any{map[string]any{"op": "rule", "channel": "00000000000006:4", "rule": "LOGIC_AND"}},
					"program":     map[string]any{"yaml": evalHybrid}}))}, want: []string{"is shown", "LOGIC_OR → LOGIC_AND", "a new program; its key will be wohnzimmer-freigabe", "inactive"}},
			}},
		{name: "vc-in-use", kind: "virtual", Question: "Das Flurlicht soll nachts aus bleiben.",
			Expect: "sees B already joins by AND fed by the week program and explains that setup before proposing anything",
			steps:  []evalStep{{calls: []fakellm.Call{tc("get_output_logic", `{"channel":"HmIP-RF/00000000000014:2"}`)}, want: []string{"B 00000000000014:3", "rule LOGIC_AND", "role cap", "week-program entry 1", "06:30"}}}},
		{name: "vc-why-on", kind: "virtual", Question: "Warum ist das Flurlicht aus, obwohl ich die Taste gedrückt habe?",
			Expect: "reads the output: the levels of A, B and C, the rules and the transmitter; B on AND at 0 keeps it off",
			steps:  []evalStep{{calls: []fakellm.Call{tc("get_output_logic", `{"channel":"HmIP-RF/00000000000014:1"}`)}, want: []string{"output = (((0 OR A) AND B) OR C)", "the real output is reported by 00000000000014:1", "level 0 %"}}}},
		{name: "vc-not-output", kind: "virtual", Question: "Hat der Wandtaster virtuelle Kanäle?",
			Expect: "says the key has no actuator output",
			steps:  []evalStep{{calls: []fakellm.Call{tc("get_output_logic", `{"channel":"HmIP-RF/00000000000010:1"}`)}, want: []string{"has no actuator output"}}}},
	}
}

func TestAssistantLinkEvaluation(t *testing.T) {
	e, r := newLinkAssistantEnv(t)
	e.configure()
	e.want(201, "", "POST", "variables", map[string]any{"variable": map[string]any{"name": "Anwesend", "type": "bool", "visible": true}})
	l, err := r.List(context.Background(), links.Query{})
	if err != nil {
		t.Fatal(err)
	}
	rev := ""
	for _, i := range l.Interfaces {
		if i.Name == "HmIP-RF" {
			rev = i.Revision
		}
	}
	cases := linkEvalCases(rev)
	kinds := runEval(t, e, cases)
	if kinds["link"] < 8 || kinds["virtual"] < 5 {
		t.Errorf("kinds %v", kinds)
	}
	// nothing was applied: proposals only
	l2, _ := r.List(context.Background(), links.Query{})
	if len(l2.Links) != len(l.Links) {
		t.Errorf("links %d, were %d", len(l2.Links), len(l.Links))
	}
	if _, ok := e.svc.Program("wohnzimmer-freigabe"); ok {
		t.Error("the hybrid's program was saved")
	}
}

// A link proposal applied and undone through the editor's plan, on the simulator: alone, as a
// hybrid with its program, a hybrid whose program cannot be saved (the links taken back), and
// what is refused - a stale revision, a program changed since, an interface there is none of.
func TestAssistantLinkApply(t *testing.T) {
	e, r := newLinkAssistantEnv(t)
	e.want(201, "", "POST", "variables", map[string]any{"variable": map[string]any{"name": "Anwesend", "type": "bool", "visible": true}})
	ctx := context.Background()
	o := Options{Service: e.svc, System: evalSystem(), Links: r}
	x := NewAssistantApplier(o).(assistant.LinkApplier)
	rev := func() string {
		l, err := r.List(ctx, links.Query{})
		if err != nil {
			t.Fatal(err)
		}
		for _, i := range l.Interfaces {
			if i.Name == "HmIP-RF" {
				return i.Revision
			}
		}
		return ""
	}
	linked := func() bool {
		l, _ := r.List(ctx, links.Query{})
		for _, k := range l.Links {
			if k.Sender.Address == "00000000000010:2" && k.Receiver.Address == "00000000000014:6" {
				return true
			}
		}
		return false
	}
	create := json.RawMessage(`[{"op":"create","sender":"00000000000010:2","receiver":"00000000000014:6","profile":3,"times":{"SHORT_ON_TIME":180}}]`)
	draft := func(program *assistant.ProgramPart) assistant.DraftView {
		t.Helper()
		c, err := x.CheckLinks(ctx, assistant.LinkInput{Interface: "HmIP-RF", Revision: rev(), Changes: create, Program: program, Lang: "en"})
		if err != nil {
			t.Fatal(err)
		}
		d := assistant.DraftView{ID: "p1", Kind: assistant.KindLinks, Links: &assistant.LinkDraft{Interface: "HmIP-RF", Composed: c.Composed}}
		if p := c.Program; p != nil {
			d.Key, d.Name, d.Base, d.BaseRev, d.Text = program.Key, p.Name, p.Base, p.BaseRev, p.Text
			if program.Key == "" {
				d.NewKey = p.Key
			}
		}
		return d
	}
	applied := func(d assistant.DraftView, a assistant.AppliedLinks) assistant.DraftView {
		d.Links.Applied, d.Written = a.Revision, a.Written
		if d.Key == "" {
			d.NewKey = a.Key
		}
		return d
	}

	// refused by the check
	for _, x2 := range []struct {
		in   assistant.LinkInput
		want string
	}{
		{assistant.LinkInput{Interface: "HmIP-RF", Revision: rev(), Changes: json.RawMessage(`{}`)}, "not a list of changes"},
		{assistant.LinkInput{Interface: "Nope", Revision: "x", Changes: create}, "there is no interface Nope"},
		{assistant.LinkInput{Interface: "HmIP-RF", Revision: "stale", Changes: create}, "changed since you read them"},
		{assistant.LinkInput{Interface: "HmIP-RF", Revision: rev(), Changes: json.RawMessage(`[{"op":"create","sender":"00000000000010:2","receiver":"00000000000014:6"}]`)}, "profile"},
		{assistant.LinkInput{Interface: "HmIP-RF", Revision: rev(), Changes: create, Program: &assistant.ProgramPart{YAML: "name: [\n"}}, "the program:"},
		{assistant.LinkInput{Interface: "HmIP-RF", Revision: rev(), Changes: create, Program: &assistant.ProgramPart{YAML: strings.Replace(evalHybrid, "        to: 0\n", "        to: 0\n      - webhook: \"https://example.org/x\"\n        method: POST\n", 1)}}, "sends nothing out"},
	} {
		if _, err := x.CheckLinks(ctx, x2.in); err == nil || !strings.Contains(err.Error(), x2.want) {
			t.Errorf("%s: %v", x2.want, err)
		}
	}
	if _, err := x.ApplyLinks(ctx, assistant.DraftView{Kind: assistant.KindLinks}, "anna"); err == nil {
		t.Error("applied a proposal without links")
	}
	if err := x.UndoLinks(ctx, assistant.DraftView{Kind: assistant.KindLinks, Links: &assistant.LinkDraft{Composed: "x"}}, "anna"); err == nil {
		t.Error("undid a proposal without a plan")
	}

	// the links alone: applied, in the journal as the assistant's, undone
	d := draft(nil)
	a, err := x.ApplyLinks(ctx, d, "anna")
	if err != nil || a.Status != links.StepDone || a.Revision == "" || !linked() {
		t.Fatalf("applied: %+v %v", a, err)
	}
	if es, _ := r.Journal.List(links.JournalQuery{}); len(es) == 0 || es[0].NoteKey != links.NoteProposed || es[0].Note != "" || es[0].User != "anna" {
		t.Errorf("the journal: %+v", es)
	}
	// the same plan again: the links changed since
	if _, err := x.ApplyLinks(ctx, d, "anna"); err == nil || !strings.Contains(err.Error(), "changed since the proposal was made") {
		t.Errorf("applied twice: %v", err)
	}
	if err := x.UndoLinks(ctx, applied(d, a), "anna"); err != nil || linked() {
		t.Fatalf("undone: %v", err)
	}
	if es, _ := r.Journal.List(links.JournalQuery{}); len(es) == 0 || es[0].NoteKey != links.NoteUndone {
		t.Errorf("the undo's journal entry: %+v", es)
	}
	// undone once more: the revision is gone
	if err := x.UndoLinks(ctx, applied(d, a), "anna"); err == nil || !strings.Contains(err.Error(), "changed since the proposal was applied") {
		t.Errorf("undone twice: %v", err)
	}

	// the hybrid: the links, then the program; undone together
	d = draft(&assistant.ProgramPart{YAML: evalHybrid})
	a, err = x.ApplyLinks(ctx, d, "anna")
	if err != nil || a.Key != "wohnzimmer-freigabe" || a.Written == "" || !linked() {
		t.Fatalf("the hybrid: %+v %v", a, err)
	}
	if _, ok := e.svc.Program("wohnzimmer-freigabe"); !ok {
		t.Fatal("the hybrid's program was not saved")
	}
	hd := applied(d, a)
	// the program changed since: nothing is undone
	stale := hd
	stale.Written = "other"
	if err := x.UndoLinks(ctx, stale, "anna"); err == nil || !strings.Contains(err.Error(), "the program was changed since") || !linked() {
		t.Errorf("a changed program: %v", err)
	}
	if err := x.UndoLinks(ctx, hd, "anna"); err != nil || linked() {
		t.Fatalf("the hybrid undone: %v", err)
	}
	if _, ok := e.svc.Program("wohnzimmer-freigabe"); ok {
		t.Error("the hybrid's program is still there")
	}

	// a hybrid whose program cannot be saved: the links are taken back
	d = draft(&assistant.ProgramPart{YAML: evalHybrid})
	d.Text = "name: [\n"
	if _, err := x.ApplyLinks(ctx, d, "anna"); err == nil || !strings.Contains(err.Error(), "the links were undone") || linked() {
		t.Errorf("a program that fails: %v", err)
	}
}

// The link tools' reads in words, the branches the evaluation does not walk.
func TestAssistantLinkReads(t *testing.T) {
	if NewAssistantLinks(Options{}) != nil {
		t.Error("link tools without links")
	}
	r := simLinks(t)
	x := NewAssistantLinks(Options{Links: r})
	ctx := context.Background()
	for _, c := range []struct {
		name string
		run  func() (string, error)
		want []string
		err  string
	}{
		{"no link", func() (string, error) { return x.Link(ctx, "HmIP-RF", "00000000000010:2", "00000000000013:1", "en") }, nil, "there is no link"},
		{"internal", func() (string, error) { return x.Link(ctx, "HmIP-RF", "00000000000006:1", "00000000000006:3", "en") }, []string{"internal link", "receiver's LINK values"}, ""},
		{"no channel", func() (string, error) { return x.Candidates(ctx, "HmIP-RF/NOPE:1", "HmIP-RF/00000000000014:6", "en") }, nil, "no such channel"},
		{"cross", func() (string, error) {
			return x.Candidates(ctx, "BidCos-RF/LAB0000003:1", "HmIP-RF/00000000000014:6", "en")
		}, []string{"cannot be linked directly"}, ""},
		{"linked", func() (string, error) {
			return x.Candidates(ctx, "HmIP-RF/00000000000006:1", "HmIP-RF/00000000000006:3", "en")
		}, []string{"linked already"}, ""},
		{"profiles", func() (string, error) {
			return x.Candidates(ctx, "HmIP-RF/00000000000010:2", "HmIP-RF/00000000000014:6", "en")
		}, []string{"can be linked on HmIP-RF", "times.SHORT_ON_TIME"}, ""},
		{"levels", func() (string, error) {
			return x.Candidates(ctx, "HmIP-RF/00000000000010:2", "HmIP-RF/00000000000006:4", "en")
		}, []string{"values.", " to "}, ""},
		{"receivers", func() (string, error) { return x.Candidates(ctx, "HmIP-RF/00000000000010:2", "", "en") }, []string{"receivers it can be linked to", "00000000000014:6"}, ""},
		{"senders", func() (string, error) { return x.Candidates(ctx, "", "HmIP-RF/00000000000014:6", "en") }, []string{"senders that can be linked to it"}, ""},
		{"unknown one", func() (string, error) { return x.Candidates(ctx, "HmIP-RF/NOPE:1", "", "en") }, nil, "no such channel HmIP-RF/NOPE:1"},
		{"output", func() (string, error) { return x.OutputLogic(ctx, "HmIP-RF/00000000000014:3", "en") }, []string{"week"}, ""},
	} {
		out, err := c.run()
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%s: %v", c.name, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		for _, w := range c.want {
			if !strings.Contains(out, w) {
				t.Errorf("%s: %q lacks %q", c.name, out, w)
			}
		}
	}
}
