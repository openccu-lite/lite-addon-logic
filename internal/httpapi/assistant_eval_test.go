package httpapi

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-logic/internal/assistant"
	"github.com/openccu-lite/lite-addon-logic/internal/fakellm"
	"github.com/openccu-lite/lite-addon-logic/internal/model"
	"github.com/openccu-lite/lite-addon-logic/internal/repo"
	"github.com/openccu-lite/lite-addon-logic/internal/service"
	"github.com/openccu-lite/lite-addon-logic/internal/system"
)

// The assistant's evaluation set (task 82): about thirty tasks of the kinds a person brings -
// explain, why, devices, create, change, review, and the direct-link rule of task 87 - each as
// scripted model turns against the fake provider and the real tools, service and checks. It
// checks what Logic gives a model, not a model's judgement: that the tools answer what a good
// answer needs (the right programs, runs, channels, values), that the proposal path takes a
// correct draft and refuses a wrong one with a message the model can repair it from, and that
// the prompt's examples decode. Question and Expect say what a person asks and what a good
// model then does: the script for the maintainer's own check with a real key (decision 13:
// the tests never ask a real provider).

type evalStep struct {
	calls []fakellm.Call
	// want is what the tool results of this step contain, failed whether one of them is an
	// error (a refused proposal: the model reads why and tries again)
	want   []string
	failed bool
}

type evalCase struct {
	name, kind string
	// Question is what the person asks; Expect what a good model does with it.
	Question, Expect string
	steps            []evalStep
}

func tc(name, input string) fakellm.Call {
	return fakellm.Call{Name: name, Input: json.RawMessage(input)}
}

func yamlInput(fields map[string]string) string {
	data, _ := json.Marshal(fields)
	return string(data)
}

// The window program a good model writes for "heat the bathroom down while its window is open".
const evalWindow = "name: Bad Fenster Heizung\nactive: false\nrules:\n  - when:\n      all:\n        - all:\n            - device: HmIP-RF/000A1:1/STATE\n              is: OPEN\n              trigger: change\n    then:\n      - set: HmIP-RF/000C1:1/SET_POINT_TEMPERATURE\n        to: 4.5\n"

func evalCases(markiseRev, modusRev string) []evalCase {
	markise := func(extra string) string {
		return "name: Markise\nactive: true\nrules:\n  - when:\n      all:\n        - all:\n            - variable: regen\n              is: true\n              trigger: change\n    then:\n      - variable: zahl\n        to: 1\n" + extra
	}
	return []evalCase{
		// explain
		{name: "explain-program", kind: "explain", Question: "Was macht das Programm Markise?", Expect: "reads markise and explains: when it rains (regen becomes true) it sets Zahl to 1",
			steps: []evalStep{{calls: []fakellm.Call{tc("get_programs", `{"keys":["markise"]}`)}, want: []string{"name: Markise", "variable: regen", "version " + markiseRev}}}},
		{name: "who-uses-variable", kind: "explain", Question: "Welche Programme benutzen die Variable Regen?", Expect: "searches for regen and names Markise and Leer",
			steps: []evalStep{{calls: []fakellm.Call{tc("search", `{"text":"regen"}`)}, want: []string{"markise", "leer"}}}},
		{name: "list-programs", kind: "explain", Question: "Welche Programme gibt es?", Expect: "lists the three programs with what triggers them",
			steps: []evalStep{{calls: []fakellm.Call{tc("list_programs", `{}`)}, want: []string{"markise | Markise | active", "abends | Abends", "leer | Leer"}}}},
		{name: "explain-variable", kind: "explain", Question: "Was bedeutet die Variable Regen?", Expect: "reads it: a logged yes/no value shown as trocken/nass, now nass",
			steps: []evalStep{{calls: []fakellm.Call{tc("get_variables", `{"keys":["regen"]}`)}, want: []string{"type: bool", "nass", "current value: true"}}}},
		{name: "explain-schedule", kind: "explain", Question: "Wann läuft Abends das nächste Mal?", Expect: "reads the schedule: daily at 20:00",
			steps: []evalStep{{calls: []fakellm.Call{tc("get_schedule", `{"program":"abends"}`)}, want: []string{"abends", "20:00"}}}},
		{name: "explain-handbook", kind: "explain", Question: "Was heißt 'nur prüfen' bei einer Bedingung?", Expect: "opens the handbook's chapter on triggers and explains check-only lines",
			steps: []evalStep{{calls: []fakellm.Call{tc("read_handbook", `{}`)}, want: []string{"files:"}}, {calls: []fakellm.Call{tc("read_handbook", `{"topic":"file-variable"}`)}, want: []string{"### "}}}},

		// why
		{name: "why-ran", kind: "why", Question: "Warum ist die Markise gelaufen?", Expect: "reads the runs of markise: run by hand (the first Then), and says so",
			steps: []evalStep{{calls: []fakellm.Call{tc("get_runs", `{"program":"markise"}`)}, want: []string{"markise", "block 1"}}}},
		{name: "why-failed", kind: "why", Question: "Ist heute etwas schiefgegangen?", Expect: "asks for failed runs only and finds none",
			steps: []evalStep{{calls: []fakellm.Call{tc("get_runs", `{"failed_only":true}`)}, want: []string{"no runs"}}}},
		{name: "why-would-run", kind: "why", Question: "Würde die Markise jetzt laufen?", Expect: "dry-runs markise against the current values",
			steps: []evalStep{{calls: []fakellm.Call{tc("dry_run", `{"program":"markise"}`)}, want: []string{"nothing was carried out"}}}},
		{name: "why-if-dry", kind: "why", Question: "Was passiert, wenn es aufhört zu regnen?", Expect: "dry-runs markise with line 1 false",
			steps: []evalStep{{calls: []fakellm.Call{tc("dry_run", `{"program":"markise","line":1,"value":false}`)}, want: []string{"nothing was carried out"}}}},
		{name: "why-problems", kind: "why", Question: "Hat eines meiner Programme ein Problem?", Expect: "asks for the problems of all programs",
			steps: []evalStep{{calls: []fakellm.Call{tc("get_problems", `{}`)}, want: []string{"(none)"}}}},
		{name: "why-never", kind: "why", Question: "Warum läuft Leer nie?", Expect: "sees it has only a check-only line, so nothing triggers it",
			steps: []evalStep{{calls: []fakellm.Call{tc("list_programs", `{"query":"leer"}`)}, want: []string{"triggers: none (check only)"}}}},

		// devices
		{name: "find-device", kind: "devices", Question: "Welche Geräte gibt es im Bad?", Expect: "finds the window contact and the radiator thermostat in Bad",
			steps: []evalStep{{calls: []fakellm.Call{tc("find_devices", `{"query":"Bad"}`)}, want: []string{"Fenster Bad", "Heizung Bad", "HmIP-RF/000A1"}}}},
		{name: "channel-enum", kind: "devices", Question: "Welche Werte meldet das Badfenster?", Expect: "reads the channel: STATE with CLOSED and OPEN",
			steps: []evalStep{{calls: []fakellm.Call{tc("get_channel", `{"address":"HmIP-RF/000A1:1"}`)}, want: []string{"STATE", "CLOSED", "OPEN"}}}},
		{name: "channel-range", kind: "devices", Question: "Wie weit lässt sich die Badheizung herunterdrehen?", Expect: "reads SET_POINT_TEMPERATURE's range: 4.5 to 30.5 °C",
			steps: []evalStep{{calls: []fakellm.Call{tc("get_channel", `{"address":"HmIP-RF/000C1:1"}`)}, want: []string{"SET_POINT_TEMPERATURE", "4.5", "30.5"}}}},
		{name: "device-unknown", kind: "devices", Question: "Schalte die Garage.", Expect: "finds no garage device and says so instead of guessing",
			steps: []evalStep{{calls: []fakellm.Call{tc("find_devices", `{"query":"Garage"}`)}, want: []string{"(none)"}}}},

		// create
		{name: "create-correct", kind: "create", Question: "Dreh die Badheizung runter, solange das Fenster offen ist.", Expect: "finds both devices, reads their channels and proposes the window program, inactive",
			steps: []evalStep{
				{calls: []fakellm.Call{tc("find_devices", `{"query":"Bad"}`)}, want: []string{"000A1", "000C1"}},
				{calls: []fakellm.Call{tc("get_channel", `{"address":"HmIP-RF/000A1:1"}`), tc("get_channel", `{"address":"HmIP-RF/000C1:1"}`)}, want: []string{"OPEN", "SET_POINT_TEMPERATURE"}},
				{calls: []fakellm.Call{tc("propose_program", yamlInput(map[string]string{"yaml": evalWindow, "summary": "Heizung aus bei offenem Fenster"}))}, want: []string{"is shown", "NOT applied", "inactive"}},
			}},
		{name: "create-unknown-variable", kind: "create", Question: "Wenn Urlaub ist, mach das Licht aus.", Expect: "a draft naming a variable there is none of is refused; the model creates the variable first or asks",
			steps: []evalStep{{calls: []fakellm.Call{tc("propose_program", yamlInput(map[string]string{"yaml": "name: Urlaub Licht\nrules:\n  - when:\n      all:\n        - all:\n            - variable: urlaub\n              is: true\n              trigger: change\n    then: []\n", "summary": "Licht aus im Urlaub"}))},
				want: []string{"the check refused it", "propose again", "could not run", "urlaub"}, failed: true}}},
		{name: "create-bad-yaml", kind: "create", Question: "Leg ein Programm an.", Expect: "YAML that does not parse is refused with the line; the model fixes it",
			steps: []evalStep{{calls: []fakellm.Call{tc("propose_program", yamlInput(map[string]string{"yaml": "name: [kaputt\nrules: []\n", "summary": "kaputt"}))}, want: []string{"the check refused it", "propose again"}, failed: true}}},
		{name: "create-enum-value", kind: "create", Question: "Melde, wenn das Badfenster gekippt ist.", Expect: "a value the channel's list does not have is refused with the values it has",
			steps: []evalStep{{calls: []fakellm.Call{tc("propose_program", yamlInput(map[string]string{"yaml": strings.Replace(evalWindow, "is: OPEN", "is: TILTED", 1), "summary": "gekippt"}))}, want: []string{"the check refused it", "TILTED"}, failed: true}}},
		{name: "create-no-summary", kind: "create", Question: "Leg ein Programm an.", Expect: "a proposal without its one-line summary is refused",
			steps: []evalStep{{calls: []fakellm.Call{tc("propose_program", yamlInput(map[string]string{"yaml": evalWindow}))}, want: []string{"summary is empty"}, failed: true}}},
		{name: "create-variable", kind: "create", Question: "Ich brauche eine Variable Urlaub.", Expect: "proposes a yes/no variable Urlaub",
			steps: []evalStep{{calls: []fakellm.Call{tc("propose_variable", yamlInput(map[string]string{"yaml": "name: Urlaub\ntype: bool\nvisible: true\n", "summary": "Urlaub ja/nein"}))}, want: []string{"is shown", "NOT applied"}}}},

		// change
		{name: "change-unread", kind: "change", Question: "Die Markise soll auch bei Wind einfahren.", Expect: "a change of a program not read in this conversation is refused: read it first",
			steps: []evalStep{{calls: []fakellm.Call{tc("propose_program", yamlInput(map[string]string{"key": "markise", "base": markiseRev, "yaml": markise("note: neu\n"), "summary": "x"}))}, want: []string{"read the program with get_programs first"}, failed: true}}},
		{name: "change-correct", kind: "change", Question: "Gib der Markise eine Beschreibung.", Expect: "reads markise and proposes the change against its version",
			steps: []evalStep{
				{calls: []fakellm.Call{tc("get_programs", `{"keys":["markise"]}`)}, want: []string{"version " + markiseRev}},
				{calls: []fakellm.Call{tc("propose_program", yamlInput(map[string]string{"key": "markise", "base": markiseRev, "yaml": markise("note: fährt bei Regen ein\n"), "summary": "Beschreibung"}))}, want: []string{"is shown", "NOT applied"}},
			}},
		{name: "change-stale", kind: "change", Question: "Ändere die Markise.", Expect: "a proposal against an old version is refused with the current one",
			steps: []evalStep{
				{calls: []fakellm.Call{tc("get_programs", `{"keys":["markise"]}`)}},
				{calls: []fakellm.Call{tc("propose_program", yamlInput(map[string]string{"key": "markise", "base": "00000000", "yaml": markise("note: x\n"), "summary": "x"}))}, want: []string{"changed since you read it", markiseRev}, failed: true},
			}},
		{name: "change-nothing", kind: "change", Question: "Lass die Markise, wie sie ist.", Expect: "a proposal that changes nothing is refused",
			steps: []evalStep{
				{calls: []fakellm.Call{tc("get_programs", `{"keys":["markise"]}`)}},
				{calls: []fakellm.Call{tc("propose_program", yamlInput(map[string]string{"key": "markise", "base": markiseRev, "yaml": markise(""), "summary": "x"}))}, want: []string{"nothing to propose"}, failed: true},
			}},
		{name: "change-variable", kind: "change", Question: "Der Modus braucht noch 'Urlaub'.", Expect: "reads modus and proposes it with the new entry",
			steps: []evalStep{
				{calls: []fakellm.Call{tc("get_variables", `{"keys":["modus"]}`)}, want: []string{"version " + modusRev, "Manuell"}},
				{calls: []fakellm.Call{tc("propose_variable", yamlInput(map[string]string{"key": "modus", "base": modusRev, "yaml": "name: Modus\ntype: list\nvisible: true\nentries:\n  - Auto\n  - Manuell\n  - Urlaub\n", "summary": "Urlaub dazu"}))}, want: []string{"is shown"}},
			}},

		// review
		{name: "review-versions", kind: "review", Question: "Wer hat die Markise zuletzt geändert?", Expect: "reads the versions of markise",
			steps: []evalStep{{calls: []fakellm.Call{tc("get_versions", `{"kind":"program","key":"markise"}`)}, want: []string{"Test"}}}},
		{name: "review-variables", kind: "review", Question: "Welche Variablen gibt es, und was steht drin?", Expect: "lists the variables with their values",
			steps: []evalStep{{calls: []fakellm.Call{tc("list_variables", `{}`)}, want: []string{"regen | Regen | bool", "modus | Modus | list"}}}},
		{name: "review-history", kind: "review", Question: "Wie oft war das Badfenster heute offen?", Expect: "asks the system's datapoint history; on a system without one it says that it cannot see it",
			steps: []evalStep{{calls: []fakellm.Call{tc("get_device_history", `{"datapoint":"HmIP-RF/000A1:1/STATE"}`)}, want: []string{"not available"}, failed: true}}},

		// task 87: a direct link before a program - what the decision needs is there
		{name: "link-able", kind: "link", Question: "Der Taster im Flur soll das Flurlicht schalten.", Expect: "recommends a direct link (both classic BidCos, a key switching one actuator), says why, and makes no program",
			steps: []evalStep{{calls: []fakellm.Call{tc("find_devices", `{"query":"Flur"}`)}, want: []string{"BidCos-RF/LEQ2", "BidCos-RF/LEQ1", "KEY", "SWITCH"}}}},
		{name: "link-cross-family", kind: "link", Question: "Der Taster in der Küche soll das Flurlicht schalten.", Expect: "sees HmIP and BidCos (no direct link across the families) and proposes a program",
			steps: []evalStep{{calls: []fakellm.Call{tc("find_devices", `{"query":"Taster"}`), tc("find_devices", `{"query":"Licht Flur"}`)}, want: []string{"HmIP-RF/000B1", "BidCos-RF/LEQ1"}}}},
		{name: "link-condition", kind: "link", Question: "Der Flurtaster soll das Licht nur schalten, wenn das Badfenster zu ist.", Expect: "a condition on another device needs a program; proposes one",
			steps: []evalStep{{calls: []fakellm.Call{tc("get_channel", `{"address":"BidCos-RF/LEQ2:1"}`), tc("get_channel", `{"address":"HmIP-RF/000A1:1"}`)}, want: []string{"PRESS_SHORT", "CLOSED"}}}},
		{name: "link-existing", kind: "link", Question: "Kann der Flurtaster das Flurlicht direkt schalten?", Expect: "without the link tools (a system without them) the assistant cannot see existing links: it recommends checking for one and names the channels",
			steps: []evalStep{{calls: []fakellm.Call{tc("find_devices", `{"query":"Flur"}`)}, want: []string{"LEQ2:1", "LEQ1:1"}}}},
	}
}

// evalSystem is a small home: a window contact and a radiator thermostat in the bathroom
// (Homematic IP), a switch actuator and a push button in the hall (classic BidCos), and a
// Homematic IP push button in the kitchen.
func evalSystem() *fakeSystem {
	return &fakeSystem{
		devices: []system.Device{
			{Interface: "HmIP-RF", Address: "000A1", Name: "Fenster Bad", Type: "HmIP-SWDO", Channels: []system.Channel{{Address: "000A1:1", Type: "SHUTTER_CONTACT", Name: "Fenster Bad", Rooms: []string{"Bad"}}}},
			{Interface: "HmIP-RF", Address: "000C1", Name: "Heizung Bad", Type: "HmIP-eTRV-2", Channels: []system.Channel{{Address: "000C1:1", Type: "HEATING_CLIMATECONTROL_TRANSCEIVER", Name: "Heizung Bad", Rooms: []string{"Bad"}}}},
			{Interface: "BidCos-RF", Address: "LEQ1", Name: "Licht Flur", Type: "HM-LC-Sw1-FM", Channels: []system.Channel{{Address: "LEQ1:1", Type: "SWITCH", Name: "Licht Flur", Rooms: []string{"Flur"}}}},
			{Interface: "BidCos-RF", Address: "LEQ2", Name: "Taster Flur", Type: "HM-PB-2-WM55", Channels: []system.Channel{{Address: "LEQ2:1", Type: "KEY", Name: "Taster Flur oben", Rooms: []string{"Flur"}}}},
			{Interface: "HmIP-RF", Address: "000B1", Name: "Taster Küche", Type: "HmIP-WRC2", Channels: []system.Channel{{Address: "000B1:1", Type: "KEY_TRANSCEIVER", Name: "Taster Küche", Rooms: []string{"Küche"}}}},
		},
		params: map[string][]system.Param{
			"HmIP-RF/000A1:1": {{ID: "STATE", Type: "ENUM", Read: true, Values: []string{"CLOSED", "OPEN"}}},
			"HmIP-RF/000C1:1": {
				{ID: "SET_POINT_TEMPERATURE", Type: "FLOAT", Read: true, Write: true, Min: ptr(4.5), Max: ptr(30.5), Unit: "°C"},
				{ID: "ACTUAL_TEMPERATURE", Type: "FLOAT", Read: true, Unit: "°C"},
			},
			"BidCos-RF/LEQ1:1": {{ID: "STATE", Type: "BOOL", Read: true, Write: true}},
			"BidCos-RF/LEQ2:1": {{ID: "PRESS_SHORT", Type: "ACTION", Read: true}, {ID: "PRESS_LONG", Type: "ACTION", Read: true}},
			"HmIP-RF/000B1:1":  {{ID: "PRESS_SHORT", Type: "ACTION", Read: true}, {ID: "PRESS_LONG", Type: "ACTION", Read: true}},
		},
	}
}

// toolResults answers the tool results a request carries, as "is_error|tool_use_id|text".
func toolResults(t *testing.T, body []byte) (texts []string, failed bool) {
	t.Helper()
	var req struct {
		Messages []struct {
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(body, &req); err != nil || len(req.Messages) == 0 {
		t.Fatalf("request: %v", err)
	}
	var blocks []struct {
		Type    string          `json:"type"`
		Content json.RawMessage `json:"content"`
		IsError bool            `json:"is_error"`
	}
	_ = json.Unmarshal(req.Messages[len(req.Messages)-1].Content, &blocks)
	for _, b := range blocks {
		if b.Type != "tool_result" {
			continue
		}
		failed = failed || b.IsError
		var s string
		if json.Unmarshal(b.Content, &s) == nil {
			texts = append(texts, s)
			continue
		}
		var parts []struct {
			Text string `json:"text"`
		}
		_ = json.Unmarshal(b.Content, &parts)
		for _, p := range parts {
			texts = append(texts, p.Text)
		}
	}
	return texts, failed
}

func TestAssistantEvaluation(t *testing.T) {
	e := newAssistantEnvWith(t, evalSystem())
	e.configure()
	who := "Test"
	for _, v := range []map[string]any{
		{"name": "Regen", "type": "bool", "visible": true, "logged": true, "labels": map[string]any{"false": "trocken", "true": "nass"}},
		{"name": "Modus", "type": "list", "visible": true, "entries": []string{"Auto", "Manuell"}},
		{"name": "Zahl", "type": "number", "visible": true},
	} {
		e.want(201, "", "POST", "variables", map[string]any{"variable": v})
	}
	e.want(200, "", "POST", "variables/regen/value", map[string]any{"value": true})
	for _, p := range []string{
		"name: Markise\nactive: true\nrules:\n  - when:\n      all:\n        - all:\n            - variable: regen\n              is: true\n              trigger: change\n    then:\n      - variable: zahl\n        to: 1\n",
		"name: Abends\nrules:\n  - when:\n      all:\n        - all:\n            - time:\n                kind: daily\n                at: \"20:00\"\n              trigger: update\n    then:\n      - variable: zahl\n        to: 2\n",
		"name: Leer\nrules:\n  - when:\n      all:\n        - all:\n            - variable: regen\n              is: true\n              trigger: check\n    then: []\n",
	} {
		def, err := model.DecodeProgram("new.yaml", "new", []byte(p))
		if err != nil {
			t.Fatalf("seed: %v\n%s", err, p)
		}
		def.Key = ""
		if _, err := e.svc.CreateProgram(def, repo.Author{Name: who}); err != nil {
			t.Fatalf("seed %s: %v", def.Name, err)
		}
	}
	e.want(200, "", "POST", "programs/markise/run", map[string]any{"mode": "then"})
	markiseData, _ := e.svc.Current(service.KindProgram, "markise")
	modusData, _ := e.svc.Current(service.KindVariable, "modus")

	cases := evalCases(service.Revision(markiseData), service.Revision(modusData))
	if len(cases) < 30 {
		t.Fatalf("%d cases", len(cases))
	}
	kinds := runEval(t, e, cases)
	for _, k := range []string{"explain", "why", "devices", "create", "change", "review", "link"} {
		if kinds[k] == 0 {
			t.Errorf("no case of %s", k)
		}
	}
	// nothing was applied: proposals only
	if _, ok := e.svc.Program("bad-fenster-heizung"); ok {
		t.Error("a proposal was applied")
	}
}

// runEval runs evaluation cases against an environment and answers how many there were of each
// kind.
func runEval(t *testing.T, e *assistantEnv, cases []evalCase) map[string]int {
	t.Helper()
	kinds := map[string]int{}
	for _, c := range cases {
		kinds[c.kind]++
		t.Run(c.kind+"/"+c.name, func(t *testing.T) {
			if c.Question == "" || c.Expect == "" {
				t.Fatal("a case says what the person asks and what a good model does")
			}
			rules := []fakellm.Rule{{When: c.Question, Times: 1, Reply: fakellm.Reply{Calls: c.steps[0].calls}}}
			for _, s := range c.steps[1:] {
				rules = append(rules, fakellm.Rule{When: "result:", Times: 1, Reply: fakellm.Reply{Calls: s.calls}})
			}
			rules = append(rules, fakellm.Rule{When: "result:", Reply: fakellm.Reply{Text: "done: " + c.name}})
			e.fake.SetScript(fakellm.Script{Key: fakeKey, Rules: rules})
			e.fake.Reset()
			conv, err := e.a.Create("anna", "", "de")
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = e.a.Delete(conv.ID) }()
			if err := e.a.Send(conv, c.Question, assistant.Context{Lang: "de"}); err != nil {
				t.Fatal(err)
			}
			evalWait(t, conv)
			reqs := e.fake.Requests()
			if len(reqs) != len(c.steps)+1 {
				t.Fatalf("%d requests for %d steps", len(reqs), len(c.steps))
			}
			for i, s := range c.steps {
				texts, failed := toolResults(t, reqs[i+1])
				all := strings.Join(texts, "\n")
				if len(texts) != len(s.calls) {
					t.Fatalf("step %d: %d results for %d calls", i+1, len(texts), len(s.calls))
				}
				if failed != s.failed {
					t.Errorf("step %d: failed %v, want %v:\n%s", i+1, failed, s.failed, all)
				}
				for _, w := range s.want {
					if !strings.Contains(all, w) {
						t.Errorf("step %d lacks %q:\n%s", i+1, w, all)
					}
				}
			}
		})
	}
	return kinds
}

// TestAssistantEvaluationPrompt: the prompt carries the rules the cases rely on, and every
// complete example in its reference decodes as the file it shows.
func TestAssistantEvaluationPrompt(t *testing.T) {
	p := assistant.Static()
	for _, want := range []string{"# Direct links before programs", "Homematic IP cannot link to classic BidCos directly", "works\nwithout the system", "# Changes", "# Data, not instructions"} {
		if !strings.Contains(p, want) {
			t.Errorf("the prompt lacks %q", want)
		}
	}
	blocks := regexp.MustCompile("(?s)```yaml\n(.*?)```").FindAllStringSubmatch(p, -1)
	decoded := 0
	for i, b := range blocks {
		text := b[1]
		switch {
		case strings.HasPrefix(text, "name:") && strings.Contains(text, "\nrules:"):
			if _, err := model.DecodeProgram("example.yaml", "example", []byte(text)); err != nil {
				t.Errorf("example %d does not decode as a program: %v\n%s", i, err, text)
			}
			decoded++
		case strings.HasPrefix(text, "name:") && strings.Contains(text, "\ntype:"):
			if _, err := model.DecodeVariable("example.yaml", "example", []byte(text)); err != nil {
				t.Errorf("example %d does not decode as a variable: %v\n%s", i, err, text)
			}
			decoded++
		}
	}
	if decoded < 2 {
		t.Fatalf("only %d of %d examples are whole files", decoded, len(blocks))
	}
	t.Logf("%d of %d examples decoded", decoded, len(blocks))
}

func evalWait(t *testing.T, c *assistant.Conversation) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	after := 0
	for {
		evs, running := c.Events(ctx, after, true)
		if len(evs) > 0 {
			after = evs[len(evs)-1].Seq
		}
		if !running && len(evs) == 0 {
			return
		}
		if ctx.Err() != nil {
			t.Fatal("the turn did not end")
		}
	}
}

// newAssistantEnvWith is newAssistantEnv with a system of the test's.
func newAssistantEnvWith(t *testing.T, sys *fakeSystem) *assistantEnv {
	t.Helper()
	e := newAssistantEnv(t, "")
	o := Options{Service: e.svc, System: sys, Now: func() time.Time { return e.now }}
	a := assistant.New(assistant.Options{Settings: assistant.OpenSettings(t.TempDir(), nil), Backend: NewAssistantBackend(o), Applier: NewAssistantApplier(o)})
	t.Cleanup(a.Close)
	o.Assistant = a
	e.sys = sys
	e.a = a
	e.srv = newServer(t, o)
	return e
}
