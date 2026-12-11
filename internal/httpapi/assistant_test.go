package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"

	"github.com/openccu-lite/lite-addon-logic/internal/assistant"
	"github.com/openccu-lite/lite-addon-logic/internal/fakellm"
	"github.com/openccu-lite/lite-addon-logic/internal/llm"
	"github.com/openccu-lite/lite-addon-logic/internal/service"
)

const fakeKey = "sk-ant-fake-route"

type assistantEnv struct {
	*env
	fake *fakellm.Server
	llm  string
	a    *assistant.Assistant
}

// newAssistantEnv serves the routes with an assistant whose provider is the scripted fake;
// token makes every request an API token's instead of a person's.
func newAssistantEnv(t *testing.T, token string, rules ...fakellm.Rule) *assistantEnv {
	t.Helper()
	svc, err := service.Open(service.Options{Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.Close() })
	f := fakellm.New(fakellm.Script{Key: fakeKey, Rules: rules})
	fs := httptest.NewServer(f)
	t.Cleanup(fs.Close)
	e := &env{t: t, svc: svc, sys: &fakeSystem{}, now: time.Unix(1800000000, 0)}
	o := Options{Service: svc, System: e.sys, Now: func() time.Time { return e.now }}
	a := assistant.New(assistant.Options{Settings: assistant.OpenSettings(t.TempDir(), nil), Backend: NewAssistantBackend(o), Applier: NewAssistantApplier(o), Notes: assistant.OpenNotes(t.TempDir(), nil, nil)})
	t.Cleanup(a.Close)
	o.Assistant = a
	o.Wrap = func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			info := &addonkit.SessionInfo{User: "anna", Level: addonkit.LevelAdmin}
			if token != "" {
				info = &addonkit.SessionInfo{Token: token, Level: addonkit.LevelAdmin}
			}
			h.ServeHTTP(w, addonkit.WithSession(r, info))
		})
	}
	e.srv = newServer(t, o)
	return &assistantEnv{env: e, fake: f, llm: fs.URL, a: a}
}

func (e *assistantEnv) configure() {
	e.t.Helper()
	e.want(http.StatusOK, "", "PUT", "assistant/config", map[string]any{
		"providers":      []map[string]any{{"kind": llm.KindAnthropic, "base_url": e.llm + "/anthropic", "key": fakeKey}},
		"runtime_values": true, "notes": true,
	})
}

func TestAssistantConfigRoutes(t *testing.T) {
	e := newAssistantEnv(t, "")
	out := e.want(http.StatusOK, "", "GET", "assistant/config", nil)
	if out["ready"] != false || len(out["kinds"].([]any)) != 3 || out["prices_date"] == "" {
		t.Fatalf("empty config: %v", out)
	}
	if e.a.Settings().Ready() {
		t.Fatal("ready without a provider")
	}
	// a key is write-only: the view says only that there is one
	e.configure()
	out = e.want(http.StatusOK, "", "GET", "assistant/config", nil)
	ps := out["providers"].([]any)
	p := ps[0].(map[string]any)
	if out["ready"] != true || p["has_key"] != true || p["key"] != nil || p["model"] != "" {
		t.Fatalf("configured: %v", out)
	}
	if _, raw, _ := e.raw("GET", "assistant/config", nil); strings.Contains(string(raw), fakeKey) {
		t.Fatal("the key came back")
	}
	// a wrong value names its field
	out = e.want(http.StatusUnprocessableEntity, "invalid", "PUT", "assistant/config", map[string]any{"providers": []map[string]any{{"kind": "nope"}}})
	if out["field"] == "" || out["field"] == nil {
		t.Fatalf("no field: %v", out)
	}
	e.want(http.StatusBadRequest, "", "PUT", "assistant/config", "{")

	// the models and the connection test, with the stored key (id) or one typed in
	out = e.want(http.StatusOK, "", "POST", "assistant/models", map[string]any{"provider": map[string]any{"id": p["id"], "kind": llm.KindAnthropic, "base_url": e.llm + "/anthropic"}})
	if len(out["models"].([]any)) == 0 {
		t.Fatalf("models: %v", out)
	}
	out = e.want(http.StatusOK, "", "POST", "assistant/test", map[string]any{"provider": map[string]any{"id": p["id"], "kind": llm.KindAnthropic, "base_url": e.llm + "/anthropic"}})
	if out["ok"] != true {
		t.Fatalf("test: %v", out)
	}
	bad := "sk-wrong"
	out = e.want(http.StatusOK, "", "POST", "assistant/test", map[string]any{"provider": map[string]any{"kind": llm.KindAnthropic, "base_url": e.llm + "/anthropic", "key": bad}})
	if out["ok"] != false || out["code"] != llm.CodeAuth {
		t.Fatalf("a wrong key: %v", out)
	}
	e.want(http.StatusBadGateway, llm.CodeAuth, "POST", "assistant/models", map[string]any{"provider": map[string]any{"kind": llm.KindAnthropic, "base_url": e.llm + "/anthropic", "key": bad}})
	e.want(http.StatusUnprocessableEntity, "", "POST", "assistant/models", map[string]any{"provider": map[string]any{"id": "p99"}})
	e.want(http.StatusUnprocessableEntity, "", "POST", "assistant/test", map[string]any{"provider": map[string]any{"kind": llm.KindOpenRouter, "base_url": "http://example.org/x", "key": bad}})
	e.want(http.StatusBadRequest, "", "POST", "assistant/test", "[")

	// the prompt as it would be sent
	status, raw, h := e.raw("GET", "assistant/prompt?lang=de", nil)
	if status != http.StatusOK || !strings.HasPrefix(h.Get("Content-Type"), "text/plain") || !strings.Contains(string(raw), "Logic") {
		t.Fatalf("prompt: %d %s", status, raw)
	}
}

func TestAssistantRefusesTokens(t *testing.T) {
	e := newAssistantEnv(t, "ci")
	for _, c := range []struct{ method, path string }{
		{"GET", "assistant/config"}, {"PUT", "assistant/config"}, {"POST", "assistant/models"}, {"POST", "assistant/test"},
		{"GET", "assistant/prompt"}, {"GET", "assistant/conversations"}, {"POST", "assistant/conversations"},
		{"GET", "assistant/conversations/x"}, {"DELETE", "assistant/conversations/x"}, {"POST", "assistant/conversations/x/messages"},
		{"POST", "assistant/conversations/x/cancel"}, {"PUT", "assistant/conversations/x/auto-apply"}, {"GET", "assistant/conversations/x/events"},
	} {
		e.want(http.StatusForbidden, "session-only", c.method, c.path, map[string]any{})
	}
}

func TestAssistantConversationRoutes(t *testing.T) {
	e := newAssistantEnv(t, "",
		fakellm.Rule{When: "how many", Reply: fakellm.Reply{Calls: []fakellm.Call{{Name: "list_programs", Input: json.RawMessage(`{}`)}}}},
		fakellm.Rule{When: "result:list_programs", Reply: fakellm.Reply{Text: "There are no programs yet.", Chunk: 4}},
		fakellm.Rule{When: "slow", Reply: fakellm.Reply{Hang: true}},
	)
	// before a provider is set nothing starts
	e.want(http.StatusConflict, assistant.CodeNotReady, "POST", "assistant/conversations", map[string]any{})
	e.configure()
	out := e.want(http.StatusOK, "", "GET", "assistant/conversations", nil)
	if out["ready"] != true || len(out["conversations"].([]any)) != 0 {
		t.Fatalf("list: %v", out)
	}
	e.want(http.StatusBadRequest, "", "POST", "assistant/conversations", "x")
	conv := e.want(http.StatusCreated, "", "POST", "assistant/conversations", map[string]any{"lang": "en"})
	id := conv["id"].(string)
	if conv["provider"].(map[string]any)["model"] != llm.DefaultModel(llm.KindAnthropic) {
		t.Fatalf("conversation: %v", conv)
	}
	e.want(http.StatusNotFound, assistant.CodeNotFound, "GET", "assistant/conversations/nope", nil)
	e.want(http.StatusOK, "", "GET", "assistant/conversations/"+id, nil)

	// a message starts the turn; the stream carries its steps and ends with it
	e.want(http.StatusBadRequest, "", "POST", "assistant/conversations/"+id+"/messages", "x")
	e.want(http.StatusUnprocessableEntity, assistant.CodeInvalid, "POST", "assistant/conversations/"+id+"/messages", map[string]any{"text": "  "})
	got := e.want(http.StatusAccepted, "", "POST", "assistant/conversations/"+id+"/messages", map[string]any{"text": "how many programs?", "context": map[string]any{"lang": "en"}})
	if got["running"] != true {
		t.Fatalf("send: %v", got)
	}
	e.want(http.StatusConflict, assistant.CodeBusy, "POST", "assistant/conversations/"+id+"/messages", map[string]any{"text": "again"})
	evs, ended := stream(t, e.srv.URL+"/addons/logic/api/v1/assistant/conversations/"+id+"/events", "")
	if !ended {
		t.Fatal("the stream did not end with the turn")
	}
	var text strings.Builder
	types := map[string]int{}
	last := 0
	for _, ev := range evs {
		types[ev.Type]++
		if ev.Type == "text" {
			text.WriteString(ev.Text)
		}
		if ev.Seq <= last {
			t.Fatalf("events out of order: %v", evs)
		}
		last = ev.Seq
	}
	if text.String() != "There are no programs yet." || types["user"] != 1 || types["tool"] == 0 || types["usage"] == 0 || types["state"] == 0 {
		t.Fatalf("events: %v %q", types, text.String())
	}

	// the long poll: what came after a number, at once when there is something
	out = e.want(http.StatusOK, "", "GET", "assistant/conversations/"+id+"/events?after=0", nil)
	if len(out["events"].([]any)) != len(evs) || out["running"] != false {
		t.Fatalf("poll: %d of %d, %v", len(out["events"].([]any)), len(evs), out["running"])
	}
	old := LongPoll
	LongPoll = 50 * time.Millisecond
	out = e.want(http.StatusOK, "", "GET", "assistant/conversations/"+id+"/events?after="+itoa(last), nil)
	LongPoll = old
	if len(out["events"].([]any)) != 0 {
		t.Fatalf("poll after the last: %v", out)
	}
	e.want(http.StatusBadRequest, "invalid", "GET", "assistant/conversations/"+id+"/events?after=-1", nil)
	// a stream resumed with Last-Event-ID starts after it; an idle conversation's stream ends at once
	rest, ended := stream(t, e.srv.URL+"/addons/logic/api/v1/assistant/conversations/"+id+"/events", itoa(last-1))
	if !ended || len(rest) != 1 || rest[0].Seq != last {
		t.Fatalf("resumed: %v %v", rest, ended)
	}

	// stop ends a hanging turn
	e.want(http.StatusAccepted, "", "POST", "assistant/conversations/"+id+"/messages", map[string]any{"text": "slow please"})
	out = e.want(http.StatusOK, "", "POST", "assistant/conversations/"+id+"/cancel", nil)
	if out["id"] != id {
		t.Fatalf("cancel: %v", out)
	}
	if _, ended := stream(t, e.srv.URL+"/addons/logic/api/v1/assistant/conversations/"+id+"/events", itoa(last)); !ended {
		t.Fatal("no end after the stop")
	}

	// auto-apply per conversation
	e.want(http.StatusBadRequest, "", "PUT", "assistant/conversations/"+id+"/auto-apply", "x")
	if out := e.want(http.StatusOK, "", "PUT", "assistant/conversations/"+id+"/auto-apply", map[string]any{"on": true}); out["auto_apply"] != true {
		t.Fatalf("auto-apply: %v", out)
	}
	// deleted, it is gone
	if status, _ := e.do("DELETE", "assistant/conversations/"+id, nil); status != http.StatusNoContent {
		t.Fatalf("delete: %d", status)
	}
	e.want(http.StatusNotFound, assistant.CodeNotFound, "DELETE", "assistant/conversations/"+id, nil)
	e.want(http.StatusNotFound, assistant.CodeNotFound, "POST", "assistant/conversations/"+id+"/cancel", nil)
}

func TestAssistantFail(t *testing.T) {
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{&assistant.Error{Code: assistant.CodeFull}, http.StatusConflict, assistant.CodeFull},
		{&assistant.Error{Code: assistant.CodeLimit}, http.StatusTooManyRequests, assistant.CodeLimit},
		{&assistant.Error{Code: "other"}, http.StatusUnprocessableEntity, "other"},
		{&llm.Error{Code: llm.CodeRate}, http.StatusBadGateway, llm.CodeRate},
		{context.Canceled, http.StatusInternalServerError, "failed"},
	} {
		w := httptest.NewRecorder()
		assistantFail(w, c.err)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		if w.Code != c.status || out["error"] != c.code {
			t.Errorf("%v: %d %v", c.err, w.Code, out)
		}
	}
	if Installation(nil) != nil || Installation(NewAssistantBackend(Options{})) == nil {
		t.Fatal("Installation")
	}
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// stream reads an event stream until its end event (true) or until it closes.
func stream(t *testing.T, url, lastID string) ([]assistant.Event, bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	req.Header.Set("Accept", "text/event-stream")
	if lastID != "" {
		req.Header.Set("Last-Event-ID", lastID)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("content type %q", ct)
	}
	var evs []assistant.Event
	sc := bufio.NewScanner(res.Body)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	name := ""
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "event: "):
			name = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			if name == "end" {
				return evs, true
			}
			var ev assistant.Event
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &ev); err != nil {
				t.Fatalf("data %q: %v", line, err)
			}
			evs = append(evs, ev)
		case line == "":
			name = ""
		}
	}
	return evs, false
}

// TestAssistantEditorDraft: the program editor's unsaved draft comes as the page holds it and
// reaches the model as the YAML of its file; a source editor's text is taken as it is.
func TestAssistantEditorDraft(t *testing.T) {
	e := newAssistantEnv(t, "",
		fakellm.Rule{When: "name: Entwurf Markise", Reply: fakellm.Reply{Text: "I see the draft."}},
		fakellm.Rule{When: "typed: text", Reply: fakellm.Reply{Text: "I see the text."}},
		fakellm.Rule{When: "", Reply: fakellm.Reply{Text: "no draft"}},
	)
	e.configure()
	id := e.want(http.StatusCreated, "", "POST", "assistant/conversations", map[string]any{"lang": "en"})["id"].(string)
	answer := func(cx map[string]any) string {
		t.Helper()
		e.want(http.StatusAccepted, "", "POST", "assistant/conversations/"+id+"/messages", map[string]any{"text": "change this", "context": cx})
		evs, _ := stream(t, e.srv.URL+"/addons/logic/api/v1/assistant/conversations/"+id+"/events", "")
		var last string
		for _, ev := range evs {
			if ev.Type == "user" {
				last = ""
			}
			if ev.Type == "text" {
				last += ev.Text
			}
		}
		return last
	}
	draft := map[string]any{"key": "markise", "name": "Entwurf Markise", "active": true, "rules": []any{}}
	if got := answer(map[string]any{"draft_program": draft}); got != "I see the draft." {
		t.Fatalf("draft program: %q", got)
	}
	if got := answer(map[string]any{"draft": "typed: text\n", "draft_program": draft}); got != "I see the text." {
		t.Fatalf("draft text: %q", got)
	}
}
