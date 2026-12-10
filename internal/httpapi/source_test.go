package httpapi

import (
	"net/http"
	"strings"
	"testing"

	"github.com/openccu-lite/lite-addon-logic/internal/model"
	"github.com/openccu-lite/lite-addon-logic/internal/repo"
	"github.com/openccu-lite/lite-addon-logic/internal/system"
)

// The source editor's three routes: the file and its revision, the check of a text, and the
// save - which is a save like any other (checked, canonical, in the history) and refuses to
// write over a program that was saved in the meantime.
func TestSourceAPI(t *testing.T) {
	e := newEnv(t)
	who := repo.Author{Name: "Test"}
	if _, err := e.svc.CreateVariable(&model.Variable{Key: "regen", Name: "Regen", Type: model.VarBool, Visible: true}, nil, who); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CreateProgram(&model.Program{Key: "markise", Name: "Markise", Visible: true, Operable: true, Rules: []model.Rule{
		{When: &model.Condition{Op: model.Any, Groups: []model.Group{{Op: model.All, Lines: []model.Line{{Variable: "regen", Op: model.OpEq, Value: true, Trigger: model.TriggerChange}}}}},
			Then: []model.Action{{Kind: model.ActionVariable, Variable: "regen", To: false}}}}}, who); err != nil {
		t.Fatal(err)
	}
	e.svc.Flush()
	src := e.want(http.StatusOK, "", "GET", "programs/markise/source", nil)
	text, rev := src["text"].(string), src["revision"].(string)
	if !strings.HasPrefix(text, "name: Markise\n") || len(rev) != 16 {
		t.Fatalf("the source: %v", src)
	}
	e.want(http.StatusNotFound, "not-found", "GET", "programs/nichts/source", nil)

	// the check: nothing wrong with the file as it is; a YAML error and a wrong key at their line;
	// a broken reference of an active program without one
	problems := func(text string) []any {
		t.Helper()
		return e.want(http.StatusOK, "", "POST", "programs/markise/source/check", map[string]any{"text": text})["problems"].([]any)
	}
	if got := problems(text); len(got) != 0 {
		t.Errorf("the file as it is: %v", got)
	}
	if got := problems("name: Markise\nrules:\n  - when: [\n"); len(got) != 1 || got[0].(map[string]any)["line"].(float64) < 3 {
		t.Errorf("a YAML error: %v", got)
	}
	if got := problems(strings.Replace(text, "name: Markise\n", "name: Markise\nactiv: true\n", 1)); len(got) != 1 || got[0].(map[string]any)["line"] != 2.0 || !strings.Contains(got[0].(map[string]any)["message"].(string), "activ") {
		t.Errorf("a key there is none of: %v", got)
	}
	gone := strings.Replace(strings.ReplaceAll(text, "regen", "schnee"), "name: Markise\n", "name: Markise\nactive: true\n", 1)
	if got := problems(gone); len(got) != 1 || got[0].(map[string]any)["line"] != 0.0 || !strings.Contains(got[0].(map[string]any)["message"].(string), "cannot be active") {
		t.Errorf("a variable there is none of: %v", got)
	}
	e.want(http.StatusNotFound, "not-found", "POST", "programs/nichts/source/check", map[string]any{"text": text})
	e.want(http.StatusBadRequest, "invalid-body", "POST", "programs/markise/source/check", map[string]any{"source": text})

	// a save: the program is what the text says, the file is written the canonical way (the
	// comment and the other order are gone), and the history has its entry
	mine := "# mine\nactive: true\nname: Markise\nnote: von Hand\n" + text[strings.Index(text, "rules:"):]
	out := e.want(http.StatusOK, "", "PUT", "programs/markise/source", map[string]any{"text": mine, "revision": rev})
	saved, rev2 := out["text"].(string), out["revision"].(string)
	if !strings.HasPrefix(saved, "name: Markise\nnote: von Hand\nactive: true\nrules:") || rev2 == rev || out["program"].(map[string]any)["note"] != "von Hand" {
		t.Fatalf("the save: %v", out)
	}
	if now := e.want(http.StatusOK, "", "GET", "programs/markise/source", nil); now["text"] != saved || now["revision"] != rev2 {
		t.Errorf("the source after the save: %v", now)
	}
	if p, _ := e.svc.Program("markise"); !p.Program.Active || p.Program.Note != "von Hand" {
		t.Errorf("the program after the save: %+v", p.Program)
	}
	vs := e.want(http.StatusOK, "", "GET", "programs/markise/versions", nil)["versions"].([]any)
	if len(vs) != 2 || vs[0].(map[string]any)["message"] != "Program Markise changed" {
		t.Errorf("the history after the save: %v", vs)
	}

	// the revision of before: somebody saved in the meantime (here: this test) - nothing is written
	e.want(http.StatusConflict, "changed", "PUT", "programs/markise/source", map[string]any{"text": text, "revision": rev})
	e.want(http.StatusConflict, "changed", "PUT", "programs/markise/source", map[string]any{"text": text})
	if now := e.want(http.StatusOK, "", "GET", "programs/markise/source", nil); now["text"] != saved {
		t.Errorf("a refused save wrote: %v", now)
	}
	// a text that is no program is refused with its line, and one whose program cannot be saved as well
	bad := e.want(http.StatusUnprocessableEntity, "invalid", "PUT", "programs/markise/source", map[string]any{"text": "name: Markise\nrules: 1\n", "revision": rev2})
	if ps := bad["problems"].([]any); len(ps) != 1 || ps[0].(map[string]any)["line"] != 2.0 || bad["message"] != ps[0].(map[string]any)["message"] {
		t.Errorf("a refused text: %v", bad)
	}
	e.want(http.StatusUnprocessableEntity, "invalid", "PUT", "programs/markise/source", map[string]any{"text": gone, "revision": rev2})
	e.want(http.StatusNotFound, "not-found", "PUT", "programs/nichts/source", map[string]any{"text": text, "revision": rev2})
	e.want(http.StatusBadRequest, "invalid-body", "PUT", "programs/markise/source", map[string]any{"program": 1})

	// what a "channel" activity writes is checked against the system, as at every save
	lo, hi := 0.0, 1.0
	e.sys.params = map[string][]system.Param{"HmIP-RF/A:8": {{ID: "LEVEL", Type: "FLOAT", Write: true, Min: &lo, Max: &hi}}}
	channel := "name: Markise\nrules:\n  - when:\n      all: []\n    then:\n      - channel: HmIP-RF/A:8\n        values:\n          LEVEL: %s\n"
	e.want(http.StatusUnprocessableEntity, "invalid", "PUT", "programs/markise/source", map[string]any{"text": strings.Replace(channel, "%s", "7", 1), "revision": rev2})
	out = e.want(http.StatusOK, "", "PUT", "programs/markise/source", map[string]any{"text": strings.Replace(channel, "%s", "0.5", 1), "revision": rev2})
	if !strings.Contains(out["text"].(string), "LEVEL: 0.5") {
		t.Errorf("the channel activity: %v", out)
	}
}
