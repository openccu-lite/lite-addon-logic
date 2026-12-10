package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/openccu-lite/lite-addon-logic/internal/assistant"
	"github.com/openccu-lite/lite-addon-logic/internal/fakellm"
	"github.com/openccu-lite/lite-addon-logic/internal/model"
	"github.com/openccu-lite/lite-addon-logic/internal/repo"
	"github.com/openccu-lite/lite-addon-logic/internal/service"
)

const proposedProgram = `name: Neu
rules:
  - when:
      all:
        - all:
            - variable: temp
              op: gt
              value: 10
              trigger: change
    then:
      - variable: temp
        to: 5
`

func call(name string, in map[string]any) fakellm.Reply {
	b, _ := json.Marshal(in)
	return fakellm.Reply{Calls: []fakellm.Call{{Name: name, Input: b}}}
}

// The proposals end to end: the model proposes, the page reads the card from the events and
// applies, undoes or discards it through the routes; the history names the assistant and the
// person.
func TestAssistantProposalRoutes(t *testing.T) {
	e := newAssistantEnv(t, "")
	e.configure()
	admin := repo.Author{Name: "admin"}
	if _, err := e.svc.CreateVariable(&model.Variable{Name: "Temp", Type: model.VarNumber, Visible: true}, nil, admin); err != nil {
		t.Fatal(err)
	}
	def, err := model.DecodeProgram("programs/markise.yaml", "markise", []byte(strings.Replace(proposedProgram, "Neu", "Markise", 1)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CreateProgram(def, admin); err != nil {
		t.Fatal(err)
	}
	_, rev, _ := e.svc.ProgramSource("markise")
	webhook := strings.Replace(proposedProgram, "        to: 5\n", "        to: 5\n      - webhook: \"https://example.org/hook\"\n        method: POST\n", 1)
	e.fake.SetScript(fakellm.Script{Key: fakeKey, Rules: []fakellm.Rule{
		{When: "QQ-new", Reply: call("propose_program", map[string]any{"yaml": proposedProgram, "summary": "a new program"})},
		{When: "QQ-change", Reply: call("propose_program", map[string]any{"key": "markise", "base": rev, "yaml": strings.Replace(proposedProgram, "Neu", "Markise", 1) + "  - else:\n      - variable: temp\n        to: 1\n", "summary": "an else"})},
		{When: "QQ-hook", Reply: call("propose_program", map[string]any{"yaml": webhook, "summary": "with a hook"})},
		{When: "QQ-var", Reply: call("propose_variable", map[string]any{"yaml": "name: Feuchte\ntype: number\n", "summary": "a variable"})},
		{When: "result:propose_", Reply: fakellm.Reply{Text: "Done."}},
	}})
	out := e.want(http.StatusCreated, "", "POST", "assistant/conversations", map[string]any{})
	id := out["id"].(string)
	base := "assistant/conversations/" + id
	turn := func(text string, cx map[string]any) {
		t.Helper()
		e.want(http.StatusAccepted, "", "POST", base+"/messages", map[string]any{"text": text, "context": cx})
		if _, ended := stream(t, e.srv.URL+"/addons/logic/api/v1/"+base+"/events", ""); !ended {
			t.Fatal("the turn did not end")
		}
	}
	proposals := func() []assistant.DraftView {
		t.Helper()
		_, body, _ := e.raw("GET", base+"/proposals", nil)
		var got struct{ Proposals []assistant.DraftView }
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatal(err)
		}
		return got.Proposals
	}
	turn("QQ-new", nil)
	turn("QQ-change", map[string]any{"program": "markise"})
	turn("QQ-hook", nil)
	turn("QQ-var", nil)
	ps := proposals()
	if len(ps) != 4 {
		t.Fatalf("proposals: %+v", ps)
	}
	if p := ps[0]; p.NewKey != "neu" || p.Active == nil || *p.Active || p.Item == nil || !strings.Contains(p.DryRun, "dry run now") || len(p.Flags) != 0 || p.State != assistant.Proposed {
		t.Errorf("the new one: %+v", p)
	}
	if p := ps[1]; p.Key != "markise" || p.BaseRev != rev || !strings.Contains(p.Text, "else:") || p.Active != nil {
		t.Errorf("the change: %+v", p)
	}
	if p := ps[2]; len(p.Flags) != 1 || p.Flags[0] != (assistant.Flag{Kind: "webhook", Target: "POST https://example.org/hook"}) {
		t.Errorf("the flags: %+v", p.Flags)
	}
	if p := ps[3]; p.Kind != assistant.KindVariable || p.NewKey != "feuchte" {
		t.Errorf("the variable: %+v", p)
	}
	// applied by the person, in the history with the assistant named
	got := e.want(http.StatusOK, "", "POST", base+"/proposals/p1/apply", nil)
	if got["proposal"].(map[string]any)["state"] != assistant.Applied {
		t.Fatalf("apply: %v", got)
	}
	if vs, _ := e.svc.Versions(service.KindProgram, "neu", 0); len(vs) != 1 || vs[0].Message != "Program Neu "+proposedNew || vs[0].Author != "anna" {
		t.Errorf("the history: %+v", vs)
	}
	e.want(http.StatusConflict, assistant.CodeState, "POST", base+"/proposals/p1/apply", nil)
	e.want(http.StatusOK, "", "POST", base+"/proposals/p1/undo", nil)
	if _, ok := e.svc.Program("neu"); ok {
		t.Error("the undone new program is still there")
	}
	// a change: applied from its revision, undone back to it
	e.want(http.StatusOK, "", "POST", base+"/proposals/p2/apply", nil)
	if text, _, _ := e.svc.ProgramSource("markise"); !strings.Contains(string(text), "else:") {
		t.Errorf("not applied: %s", text)
	}
	e.want(http.StatusOK, "", "POST", base+"/proposals/p2/undo", nil)
	if _, now, _ := e.svc.ProgramSource("markise"); now != rev {
		t.Error("the undo did not bring the program back")
	}
	// a variable, and its undo
	e.want(http.StatusOK, "", "POST", base+"/proposals/p4/apply", nil)
	e.want(http.StatusOK, "", "POST", base+"/proposals/p4/undo", nil)
	if _, err := e.svc.Current(service.KindVariable, "feuchte"); err == nil {
		t.Error("the undone variable is still there")
	}
	// discarded; and what is not there
	// a proposal whose program changed since: refused by the service
	turn("QQ-change", map[string]any{"program": "markise"})
	_, now, _ := e.svc.ProgramSource("markise")
	changed, _, _ := e.svc.CheckSource("markise", []byte(strings.Replace(proposedProgram, "Neu", "Markise", 1)+"note: anders\n"))
	if _, _, err := e.svc.UpdateProgramSource("markise", changed, now, admin); err != nil {
		t.Fatal(err)
	}
	e.want(http.StatusConflict, "changed", "POST", base+"/proposals/p5/apply", nil)
	e.want(http.StatusOK, "", "POST", base+"/proposals/p3/discard", nil)
	e.want(http.StatusNotFound, assistant.CodeNotFound, "POST", base+"/proposals/p9/apply", nil)
	e.want(http.StatusNotFound, assistant.CodeNotFound, "POST", "assistant/conversations/nope/proposals/p1/apply", nil)
	e.want(http.StatusNotFound, assistant.CodeNotFound, "GET", "assistant/conversations/nope/proposals", nil)
}

// What is refused on the way: a stale base, a program that changed before the apply, an undo
// over a later change.
func TestAssistantApplierRefusals(t *testing.T) {
	e := newAssistantEnv(t, "")
	x := NewAssistantApplier(Options{Service: e.svc, System: e.sys})
	admin := repo.Author{Name: "admin"}
	if _, err := e.svc.CreateVariable(&model.Variable{Name: "Temp", Type: model.VarNumber, Visible: true}, nil, admin); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := x.Check(ctx, assistant.KindProgram, "", "name: x\nfoo: 1\n"); err == nil || !strings.Contains(err.Error(), "line ") {
		t.Errorf("a broken program: %v", err)
	}
	if _, err := x.Check(ctx, assistant.KindProgram, "nope", proposedProgram); err == nil {
		t.Error("a change of no program")
	}
	if _, err := x.Check(ctx, assistant.KindVariable, "", "name: x\n"); err == nil {
		t.Error("a broken variable")
	}
	if _, err := x.Check(ctx, assistant.KindVariable, "nope", "name: x\ntype: bool\n"); err == nil {
		t.Error("a change of no variable")
	}
	if _, err := x.Check(ctx, "script", "", "x"); err == nil {
		t.Error("a script")
	}
	// a program that could not run (a save would keep it as faulty) is refused with why
	if _, err := x.Check(ctx, assistant.KindProgram, "", strings.Replace(proposedProgram, "variable: temp\n              op", "variable: nichts\n              op", 1)); err == nil || !strings.Contains(err.Error(), "could not run: rule 1: the variable nichts does not exist") {
		t.Fatalf("a program that could not run: %v", err)
	}
	// applied, then changed by somebody: the undo is refused, and a second apply as well
	c, _ := x.Check(ctx, assistant.KindProgram, "", proposedProgram)
	d := assistant.DraftView{Kind: assistant.KindProgram, Text: c.Text, NewKey: c.Key}
	key, written, err := x.Apply(ctx, d, "anna")
	if err != nil || key != "neu" {
		t.Fatal(err)
	}
	d.Written = written
	text, rev, _ := e.svc.ProgramSource("neu")
	changed := strings.Replace(string(text), "to: 5", "to: 6", 1)
	def, _, _ := e.svc.CheckSource("neu", []byte(changed))
	if _, _, err := e.svc.UpdateProgramSource("neu", def, rev, admin); err != nil {
		t.Fatal(err)
	}
	if err := x.Undo(ctx, d, "anna"); err == nil {
		t.Error("an undo over a later change")
	}
	ch := assistant.DraftView{Kind: assistant.KindProgram, Key: "neu", Base: string(text), BaseRev: rev, Text: string(text), Written: written}
	if _, _, err := x.Apply(ctx, ch, "anna"); err == nil {
		t.Error("an apply over a later change")
	}
	if err := x.Undo(ctx, ch, "anna"); err == nil {
		t.Error("an undo of a change over a later change")
	}
	ch.Base = "name: x\nfoo: 1\n"
	if err := x.Undo(ctx, ch, "anna"); err == nil {
		t.Error("an undo to a broken file")
	}
	if _, _, err := x.Apply(ctx, assistant.DraftView{Kind: assistant.KindProgram, Text: "name: x\n"}, "anna"); err == nil {
		t.Error("a broken program applied")
	}
	for _, kind := range []string{assistant.KindVariable, "script"} {
		if _, _, err := x.Apply(ctx, assistant.DraftView{Kind: kind, Text: "name: x\n"}, "anna"); err == nil {
			t.Errorf("%s applied", kind)
		}
		if err := x.Undo(ctx, assistant.DraftView{Kind: kind, Key: "temp", Base: "name: x\n"}, "anna"); err == nil {
			t.Errorf("%s undone", kind)
		}
	}
	if _, _, err := x.Apply(ctx, assistant.DraftView{Kind: assistant.KindVariable, Key: "temp", BaseRev: "0", Text: "name: Temp\ntype: number\n"}, "anna"); err == nil {
		t.Error("a variable over a later change")
	}
	// a variable's change, applied and undone
	vc, err := x.Check(ctx, assistant.KindVariable, "temp", "name: Temp\ntype: number\nunit: °C\n")
	if err != nil || vc.BaseRev == "" || !strings.Contains(vc.Text, "unit: °C") {
		t.Fatalf("%+v %v", vc, err)
	}
	vd := assistant.DraftView{Kind: assistant.KindVariable, Key: "temp", Base: vc.Base, BaseRev: vc.BaseRev, Text: vc.Text}
	if _, vd.Written, err = x.Apply(ctx, vd, "anna"); err != nil {
		t.Fatal(err)
	}
	if err := x.Undo(ctx, vd, "anna"); err != nil {
		t.Fatal(err)
	}
	if now, _ := e.svc.Current(service.KindVariable, "temp"); string(now) != vc.Base {
		t.Errorf("the variable is not back: %s", now)
	}
}

// The flags: an outbound action the saved program does not have, and secrets.
func TestProposalFlags(t *testing.T) {
	hook := &model.Action{Kind: model.ActionWebhook, Webhook: &model.Webhook{Method: "GET", URL: "https://a/"}}
	cmd := &model.Action{Kind: model.ActionCommand, Command: &model.Command{Args: []model.CommandArg{{Text: "/bin/true"}, {Text: "x"}}}}
	shell := &model.Action{Kind: model.ActionCommand, Command: &model.Command{Shell: true, Line: "echo hi"}}
	wake := &model.Action{Kind: model.ActionWake, Wake: &model.Wake{MAC: "AA:BB:CC:00:11:22"}}
	prog := func(as ...*model.Action) *model.Program {
		p := &model.Program{Rules: []model.Rule{{}}}
		for _, a := range as {
			p.Rules[0].Then = append(p.Rules[0].Then, *a)
		}
		return p
	}
	got := flags(prog(hook, cmd, shell, wake), prog(hook), "x {secret:token} {secret:token} {secret:b}")
	want := []assistant.Flag{{Kind: "command", Target: "/bin/true x"}, {Kind: "command", Target: "echo hi"}, {Kind: "secret", Target: "{secret:b}"}, {Kind: "secret", Target: "{secret:token}"}, {Kind: "wake", Target: "AA:BB:CC:00:11:22"}}
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%+v", got)
		}
	}
}

// TestProposalDatapoints: a proposal's device lines and set activities are held to what the
// system says of their channels.
func TestProposalDatapoints(t *testing.T) {
	e := newAssistantEnvWith(t, evalSystem())
	x := NewAssistantApplier(Options{Service: e.svc, System: e.sys})
	ctx := context.Background()
	prog := func(line, act string) string {
		return "name: Punkte\nrules:\n  - when:\n      all:\n        - all:\n" + line + "    then:\n" + act
	}
	window := "            - device: HmIP-RF/000A1:1/STATE\n              is: OPEN\n              trigger: change\n"
	heat := func(v string) string {
		return "      - set: HmIP-RF/000C1:1/SET_POINT_TEMPERATURE\n        to: " + v + "\n"
	}
	for name, c := range map[string]struct{ text, want string }{
		"fits":          {prog(window, heat("4.5")), ""},
		"no datapoint":  {prog(strings.Replace(window, "/STATE", "/LEVEL", 1), heat("4.5")), "has no datapoint LEVEL; it has STATE"},
		"enum":          {prog(strings.Replace(window, "OPEN", "TILTED", 1), heat("4.5")), "its values: CLOSED, OPEN"},
		"range":         {prog(window, heat("40")), "40 is outside 4.5 to 30.5"},
		"read only":     {prog(window, "      - set: HmIP-RF/000C1:1/ACTUAL_TEMPERATURE\n        to: 20\n"), "ACTUAL_TEMPERATURE cannot be written"},
		"unknown chan":  {prog("            - device: HmIP-RF/000FF:1/STATE\n              is: true\n              trigger: change\n", heat("5")), ""},
		"no value":      {prog(window, "      - set: HmIP-RF/000C1:1/SET_POINT_TEMPERATURE\n        from: HmIP-RF/000C1:1/ACTUAL_TEMPERATURE\n"), ""},
		"no device use": {prog("            - variable: x\n              is: true\n              trigger: change\n", "      []\n"), "could not run"},
	} {
		_, err := x.Check(ctx, assistant.KindProgram, "", c.text)
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
	// the system not answering: left to the save's checks
	e.sys.fail = errors.New("down")
	e.sys.paramsFail = errors.New("down")
	if _, err := x.Check(ctx, assistant.KindProgram, "", prog(strings.Replace(window, "OPEN", "TILTED", 1), heat("4.5"))); err != nil && strings.Contains(err.Error(), "values") {
		t.Errorf("checked without the system: %v", err)
	}
}
