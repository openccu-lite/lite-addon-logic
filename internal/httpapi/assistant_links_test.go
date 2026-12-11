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
