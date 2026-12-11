package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-logic/internal/fakellm"
	"github.com/openccu-lite/lite-addon-logic/internal/llm"
)

// fakeBackend answers the tools from fixed data.
type fakeBackend struct {
	mu       sync.Mutex
	programs map[string]string
	calls    []string
}

func (b *fakeBackend) note(s string) {
	b.mu.Lock()
	b.calls = append(b.calls, s)
	b.mu.Unlock()
}

func (b *fakeBackend) ProgramList() []string {
	b.note("ProgramList")
	var out []string
	for _, k := range []string{"markise", "licht"} {
		if _, ok := b.programs[k]; ok {
			out = append(out, k+" | "+k+" name | active")
		}
	}
	return out
}
func (b *fakeBackend) Program(key string) (string, string, bool) {
	y, ok := b.programs[key]
	return y, "abc123", ok
}
func (b *fakeBackend) VariableList(values bool) []string {
	if values {
		return []string{"regen | Regen | bool | value true"}
	}
	return []string{"regen | Regen | bool"}
}
func (b *fakeBackend) Variable(key string, values bool) (string, string, bool) {
	if key != "regen" {
		return "", "", false
	}
	return "name: Regen\ntype: bool\n", "fff000", true
}
func (b *fakeBackend) VariableLog(key string, limit int) (string, error) { return "10:00 true", nil }
func (b *fakeBackend) Run(seq uint64) (string, bool) {
	if seq == 7 {
		return "#7 run of markise", true
	}
	return "", false
}
func (b *fakeBackend) Runs(program string, limit int, failedOnly bool) []string {
	b.note("Runs " + program)
	return []string{"#7 10:00 markise: block 1"}
}
func (b *fakeBackend) Problems(program string) []string {
	if program == "licht" {
		return []string{"variable gone"}
	}
	return nil
}
func (b *fakeBackend) Schedule(program string, values bool) string { return "(no time modules)" }
func (b *fakeBackend) Devices(ctx context.Context, query, lang string) ([]string, error) {
	return []string{"HmIP-RF/0001 HmIP-SWDO \"Fenster\""}, nil
}
func (b *fakeBackend) Channel(ctx context.Context, address string, values bool) (string, error) {
	if values {
		return "STATE: BOOL; last value true", nil
	}
	return "STATE: BOOL", nil
}
func (b *fakeBackend) DryRun(program string, line int, value any) (string, error) {
	return "dry run: block 1", nil
}
func (b *fakeBackend) Versions(kind, key string, limit int) ([]string, error) {
	return []string{"abc1234 2026-12-10 hq: saved"}, nil
}
func (b *fakeBackend) Version(kind, key, hash string) (string, error) { return "old yaml", nil }
func (b *fakeBackend) History(ctx context.Context, datapoint string, limit int) (string, error) {
	return "", errors.New("not available on this system")
}

const markise = "name: Markise\nactive: true\nrules:\n  - when:\n      all: []\n    then: []\n"

type rig struct {
	a    *Assistant
	f    *fakellm.Server
	b    *fakeBackend
	dir  string
	url  string
	now  time.Time
	nowM sync.Mutex
}

func newRig(t *testing.T, rules ...fakellm.Rule) *rig {
	t.Helper()
	f := fakellm.New(fakellm.Script{Key: "sk-ant-test-1", Rules: rules})
	ts := httptest.NewServer(f)
	t.Cleanup(ts.Close)
	r := &rig{f: f, b: &fakeBackend{programs: map[string]string{"markise": markise, "licht": "name: Licht\n"}}, dir: t.TempDir(), url: ts.URL, now: time.Date(2026, 12, 10, 12, 0, 0, 0, time.Local)}
	s := OpenSettings(r.dir, nil)
	key := "sk-ant-test-1"
	if err := s.Set(ConfigInput{Providers: []ProviderInput{{Kind: llm.KindAnthropic, BaseURL: ts.URL + "/anthropic", Key: &key}}, RuntimeValues: true, Notes: true}); err != nil {
		t.Fatal(err)
	}
	r.a = New(Options{Settings: s, Backend: r.b, Installation: func() string { return "Programs: 2." }, Now: r.clock})
	t.Cleanup(r.a.Close)
	return r
}

func (r *rig) clock() time.Time {
	r.nowM.Lock()
	defer r.nowM.Unlock()
	return r.now
}

func (r *rig) advance(d time.Duration) {
	r.nowM.Lock()
	r.now = r.now.Add(d)
	r.nowM.Unlock()
}

// wait collects a conversation's events until the turn is over.
func wait(t *testing.T, c *Conversation) []Event {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var all []Event
	after := 0
	for {
		evs, running := c.Events(ctx, after, true)
		all = append(all, evs...)
		if len(evs) > 0 {
			after = evs[len(evs)-1].Seq
		}
		if ctx.Err() != nil {
			t.Fatal("the turn did not end")
		}
		if !running && len(evs) == 0 {
			// one more look: the idle event comes after running went false
			rest, _ := c.Events(ctx, after, false)
			return append(all, rest...)
		}
	}
}

func kinds(evs []Event) string {
	var out []string
	for _, e := range evs {
		k := e.Type
		if e.State != "" {
			k += ":" + e.State
		}
		if e.Tool != nil {
			k += ":" + e.Tool.Name
			if e.Tool.Done {
				k += "/done"
			}
		}
		if e.Code != "" {
			k += ":" + e.Code
		}
		out = append(out, k)
	}
	return strings.Join(out, " ")
}

func text(evs []Event) string {
	var b strings.Builder
	for _, e := range evs {
		if e.Type == "text" {
			b.WriteString(e.Text)
		}
	}
	return b.String()
}

func TestTurnWithTools(t *testing.T) {
	r := newRig(t,
		fakellm.Rule{When: "why did", Reply: fakellm.Reply{Text: "Looking.", Thinking: true, Calls: []fakellm.Call{
			{Name: "get_runs", Input: json.RawMessage(`{"program":"markise"}`)},
			{Name: "get_programs", Input: json.RawMessage(`{"keys":["markise","nope"]}`)},
			{Name: "unknown_tool", Input: json.RawMessage(`{}`)},
		}}},
		fakellm.Rule{When: "result:get_runs", Reply: fakellm.Reply{Text: "It ran at 10:00 because **rain**."}},
	)
	c, err := r.a.Create("admin", "", "de")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.a.Send(c, "why did markise run?", Context{Program: "markise", Run: 7, Lang: "de"}); err != nil {
		t.Fatal(err)
	}
	if err := r.a.Send(c, "again", Context{}); err == nil {
		var e *Error
		if !errors.As(err, &e) {
			t.Log("second send while running was accepted: the first turn may already be over")
		}
	}
	evs := wait(t, c)
	k := kinds(evs)
	for _, want := range []string{"user", "state:thinking", "tool:get_runs", "tool:get_runs/done", "tool:get_programs/done", "tool:unknown_tool/done", "usage", "state:done", "state:idle"} {
		if !strings.Contains(k, want) {
			t.Errorf("no %s in %s", want, k)
		}
	}
	if got := text(evs); got != "Looking.It ran at 10:00 because **rain**." {
		t.Errorf("text %q", got)
	}
	if evs[0].Context == nil || evs[0].Context.Program != "markise" {
		t.Errorf("user event without context: %+v", evs[0])
	}
	// the second request carried the tool results, the first the context with the program
	reqs := r.f.Requests()
	if len(reqs) != 2 {
		t.Fatalf("%d requests", len(reqs))
	}
	first, second := string(reqs[0]), string(reqs[1])
	for _, want := range []string{"open program: markise (version abc123)", "the run the person asks about (#7)", "page language: German", "Programs: 2.", "Markise bei Regen"} {
		if !strings.Contains(first, want) {
			t.Errorf("first request lacks %q", want)
		}
	}
	for _, want := range []string{"#7 10:00 markise: block 1", "no program with this key", "there is no tool"} {
		if !strings.Contains(second, want) {
			t.Errorf("second request lacks %q", want)
		}
	}
	v := r.a.View(c)
	if v.Title != "why did markise run?" || v.Running || v.Usage.Total.Tokens() == 0 || v.Usage.Cost == nil || !v.Usage.Approx || v.Usage.Today == 0 {
		t.Errorf("view %+v", v)
	}
	if v.Provider.Model != "claude-opus-5-5" || v.Provider.Kind != llm.KindAnthropic {
		t.Errorf("provider %+v", v.Provider)
	}
	// the conversation goes on: the history is replayed verbatim (the fake checks the thinking
	// block's signature)
	r.f.SetScript(fakellm.Script{Key: "sk-ant-test-1", Rules: []fakellm.Rule{{When: "thanks", Reply: fakellm.Reply{Text: "Gern."}}}})
	if err := r.a.Send(c, "thanks", Context{}); err != nil {
		t.Fatal(err)
	}
	if evs := wait(t, c); !strings.Contains(kinds(evs), "state:done") {
		t.Fatalf("second turn: %s", kinds(evs))
	}
	if list := r.a.List(); len(list) != 1 || list[0].ID != c.ID {
		t.Fatalf("list %+v", list)
	}
}

func TestRuntimeValuesOff(t *testing.T) {
	r := newRig(t,
		fakellm.Rule{When: "show runs", Times: 1, Reply: fakellm.Reply{Calls: []fakellm.Call{{Name: "get_runs", Input: json.RawMessage(`{}`)}, {Name: "list_variables", Input: json.RawMessage(`{}`)}}}},
		fakellm.Rule{When: "result:", Reply: fakellm.Reply{Text: "ok"}},
	)
	in := r.input()
	in.RuntimeValues = false
	if err := r.a.Settings().Set(in); err != nil {
		t.Fatal(err)
	}
	c, _ := r.a.Create("admin", "", "en")
	_ = r.a.Send(c, "show runs", Context{})
	wait(t, c)
	reqs := r.f.Requests()
	first, second := string(reqs[0]), string(reqs[len(reqs)-1])
	if !strings.Contains(first, "Runtime values are switched off") {
		t.Error("the prompt does not say runtime values are off")
	}
	if !strings.Contains(second, "not allowed by the settings") || strings.Contains(second, "value true") {
		t.Errorf("runtime values leaked: %s", second)
	}
}

func (r *rig) input() ConfigInput {
	return ConfigInput{Providers: []ProviderInput{{ID: "p1", Kind: llm.KindAnthropic, BaseURL: r.url + "/anthropic"}}, Default: "p1", RuntimeValues: true, Notes: true}
}

func TestStopAndErrors(t *testing.T) {
	old := MaxRounds
	MaxRounds = 2
	defer func() { MaxRounds = old }()
	r := newRig(t,
		fakellm.Rule{When: "hang", Reply: fakellm.Reply{Text: "abcdefgh", Hang: true}},
		fakellm.Rule{When: "refuse", Reply: fakellm.Reply{Stop: "refusal", Refusal: "no"}},
		fakellm.Rule{When: "long", Reply: fakellm.Reply{Text: "x", Stop: "max_tokens"}},
		fakellm.Rule{When: "broken", Reply: fakellm.Reply{Status: 401, Error: "bad key"}},
		fakellm.Rule{When: "loop", Reply: fakellm.Reply{Calls: []fakellm.Call{{Name: "list_programs", Input: json.RawMessage(`{}`)}}}},
		fakellm.Rule{When: "result:list_programs markise", Reply: fakellm.Reply{Calls: []fakellm.Call{{Name: "list_programs", Input: json.RawMessage(`{}`)}}}},
		fakellm.Rule{When: "limit of 2 rounds", Reply: fakellm.Reply{Text: "final"}},
	)
	c, _ := r.a.Create("admin", "", "en")
	_ = r.a.Send(c, "hang", Context{})
	time.Sleep(100 * time.Millisecond)
	if !c.Stop() {
		t.Fatal("nothing to stop")
	}
	if k := kinds(wait(t, c)); !strings.Contains(k, "state:stopped") {
		t.Fatalf("stop: %s", k)
	}
	if c.Stop() {
		t.Fatal("stopped twice")
	}
	for msg, code := range map[string]string{"refuse": llm.CodeRefusal, "long": "max-tokens", "broken": llm.CodeAuth} {
		c, _ := r.a.Create("admin", "", "en")
		_ = r.a.Send(c, msg, Context{})
		if k := kinds(wait(t, c)); !strings.Contains(k, "error:"+code) {
			t.Errorf("%s: %s", msg, k)
		}
		_ = r.a.Delete(c.ID)
	}
	c, _ = r.a.Create("admin", "", "en")
	_ = r.a.Send(c, "loop", Context{})
	evs := wait(t, c)
	if text(evs) != "final" {
		t.Fatalf("round limit: %s / %q", kinds(evs), text(evs))
	}
}

func TestLimits(t *testing.T) {
	r := newRig(t, fakellm.Rule{When: "", Reply: fakellm.Reply{Text: "hi", Usage: &fakellm.Usage{Input: 100, Output: 50}}})
	if err := r.a.Send(&Conversation{}, "", Context{}); err == nil {
		t.Fatal("empty message accepted")
	}
	in := r.input()
	in.DailyLimit = 120
	_ = r.a.Settings().Set(in)
	c, _ := r.a.Create("admin", "", "en")
	_ = r.a.Send(c, "one", Context{})
	wait(t, c)
	var e *Error
	if err := r.a.Send(c, "two", Context{}); !errors.As(err, &e) || e.Code != CodeLimit {
		t.Fatalf("daily limit: %v", err)
	}
	// a new day
	r.advance(24 * time.Hour)
	if err := r.a.Send(c, "three", Context{}); err != nil {
		t.Fatalf("next day: %v", err)
	}
	wait(t, c)
	// conversations: at most MaxConversations, the oldest idle one goes
	old := MaxConversations
	MaxConversations = 2
	defer func() { MaxConversations = old }()
	// (a minute later, so the first one is the oldest beyond doubt)
	r.advance(time.Minute)
	c2, _ := r.a.Create("admin", "", "en")
	r.advance(time.Minute)
	c3, err := r.a.Create("admin", "", "en")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.a.Get(c.ID); err == nil {
		t.Fatal("the oldest conversation was kept")
	}
	if _, err := r.a.Get(c2.ID); err != nil {
		t.Fatal(err)
	}
	// idle for an hour: dropped
	r.advance(2 * time.Hour)
	if _, err := r.a.Get(c3.ID); err == nil {
		t.Fatal("an idle conversation was kept")
	}
	if err := r.a.Delete("nope"); err == nil {
		t.Fatal("deleted nothing")
	}
	// full
	_ = r.a.Settings().Set(r.input())
	oldT := MaxTranscript
	MaxTranscript = 10
	defer func() { MaxTranscript = oldT }()
	c4, _ := r.a.Create("admin", "", "en")
	_ = r.a.Send(c4, "fill", Context{})
	if k := kinds(wait(t, c4)); !strings.Contains(k, "error:"+CodeFull) {
		t.Fatalf("full: %s", k)
	}
	if err := r.a.Send(c4, "more", Context{}); !errors.As(err, &e) || e.Code != CodeFull {
		t.Fatalf("full conversation: %v", err)
	}
}

func TestBusyAndNotReady(t *testing.T) {
	r := newRig(t, fakellm.Rule{When: "", Reply: fakellm.Reply{Text: "abc", Hang: true}})
	old := MaxConversations
	MaxConversations = 1
	defer func() { MaxConversations = old }()
	c, _ := r.a.Create("admin", "", "en")
	_ = r.a.Send(c, "x", Context{})
	var e *Error
	if err := r.a.Send(c, "y", Context{}); !errors.As(err, &e) || e.Code != CodeBusy {
		t.Fatalf("busy: %v", err)
	}
	if _, err := r.a.Create("admin", "", "en"); !errors.As(err, &e) || e.Code != CodeBusy {
		t.Fatalf("all running: %v", err)
	}
	c.Stop()
	wait(t, c)
	_ = r.a.Settings().Set(ConfigInput{RuntimeValues: true, Notes: true})
	if _, err := r.a.Create("admin", "", "en"); !errors.As(err, &e) || e.Code != CodeNotReady {
		t.Fatalf("not ready: %v", err)
	}
	if _, err := os.Stat(filepath.Join(r.dir, ConfigFile)); !os.IsNotExist(err) {
		t.Fatal("an empty configuration left its file")
	}
}

func TestConnectionTest(t *testing.T) {
	r := newRig(t, fakellm.Rule{When: "OK", Reply: fakellm.Reply{Text: "OK"}})
	p, _ := r.a.Settings().Provider("")
	prov, _ := r.a.NewProvider(p)
	res := r.a.Test(context.Background(), prov, p)
	if !res.OK || res.Text != "OK" || res.Model != "claude-opus-5-5" {
		t.Fatalf("%+v", res)
	}
	p.Key = "wrong-key"
	prov, _ = r.a.NewProvider(p)
	if res := r.a.Test(context.Background(), prov, p); res.OK || res.Code != llm.CodeAuth {
		t.Fatalf("%+v", res)
	}
}

func TestPromptAndTools(t *testing.T) {
	r := newRig(t)
	p := r.a.Prompt("de")
	for _, want := range []string{"# Role and setting", "## Programs and variables as files", "### A program", "trigger when changed", "Kept: the same as on the CCU", "Programs: 2."} {
		if !strings.Contains(p, want) {
			t.Errorf("the prompt lacks %q", want)
		}
	}
	if strings.Contains(p, `<a id="`) {
		t.Error("anchors left in the prompt")
	}
	if first, second := Static(), Static(); first != second {
		t.Error("the static prompt is not stable")
	}
	in := r.input()
	in.Instructions = "Antworte knapp."
	in.RuntimeValues = false
	_ = r.a.Settings().Set(in)
	if p := r.a.Prompt("en"); !strings.Contains(p, "Antworte knapp.") || !strings.Contains(p, "switched off") {
		t.Error("the dynamic part lacks the instructions or the switch")
	}
	// every tool with a schema of an object, and the handbook tool reads a chapter
	for name, tl := range tools() {
		if tl.def.Schema["type"] != "object" || tl.def.Description == "" || name != tl.def.Name {
			t.Errorf("tool %s", name)
		}
	}
	list, err := handbook("de", "")
	if err != nil || !strings.Contains(list, "files:") {
		t.Fatalf("chapters: %v %q", err, list)
	}
	ch, err := handbook("xx", "file-variable")
	if err != nil || !strings.HasPrefix(ch, "### ") || strings.Contains(ch, "### <a id=\"file-rules\"") {
		t.Fatalf("chapter: %v %q", err, ch)
	}
	if _, err := handbook("en", "nope"); err == nil {
		t.Fatal("unknown chapter")
	}
}

func TestToolsDirect(t *testing.T) {
	r := newRig(t)
	c, _ := r.a.Create("admin", "", "en")
	tr := &turn{a: r.a, c: c, values: true, lang: "en"}
	run := func(name, in string) (string, bool) {
		return tr.call(context.Background(), llm.ToolCall{ID: "1", Name: name, Input: json.RawMessage(in)})
	}
	cases := []struct {
		name, in, want string
		failed         bool
	}{
		{"list_programs", `{"query":"licht"}`, "licht | licht name", false},
		{"list_programs", `{"page":3}`, "no page 3", false},
		{"get_programs", `{"keys":[]}`, "at least one", true},
		{"get_programs", `{"keys":["a","b","c","d","e","f","g","h","i"]}`, "at most 8", true},
		{"get_programs", `{"keys":["licht"]}`, "variable gone", false},
		{"list_variables", `{}`, "value true", false},
		{"get_variables", `{"keys":["regen","x"],"log":true}`, "10:00 true", false},
		{"get_variables", `{"keys":[]}`, "1 to 8", true},
		{"search", `{"text":"Markise"}`, "program markise", false},
		{"search", `{"text":"zzz"}`, "not found", false},
		{"search", `{"text":"z"}`, "at least 2", true},
		{"get_problems", `{}`, "(none)", false},
		{"get_runs", `{"limit":500}`, "#7", false},
		{"get_schedule", `{}`, "no time modules", false},
		{"find_devices", `{"query":"Fenster"}`, "HmIP-SWDO", false},
		{"get_channel", `{"address":"HmIP-RF/0001:1"}`, "last value true", false},
		{"dry_run", `{"program":"markise"}`, "block 1", false},
		{"get_versions", `{"kind":"program","key":"markise"}`, "abc1234", false},
		{"get_versions", `{"kind":"program","key":"markise","hash":"abc1234"}`, "old yaml", false},
		{"get_versions", `{"kind":"thing","key":"x"}`, "kind is", true},
		{"read_handbook", `{"topic":"files"}`, "Programs and variables as files", false},
		{"get_device_history", `{"datapoint":"HmIP-RF/0001:1/STATE"}`, "not available", true},
		{"list_programs", `[1]`, "not a JSON object", true},
	}
	for _, c := range cases {
		out, failed := run(c.name, c.in)
		if !strings.Contains(out, c.want) || failed != c.failed {
			t.Errorf("%s %s: %v %q", c.name, c.in, failed, out)
		}
	}
	if s := capText(strings.Repeat("ä", MaxResult)); len(s) > MaxResult+200 || !strings.Contains(s, "cut at") {
		t.Error("cap")
	}
	if p := page(make([]string, 130), "", 2); !strings.Contains(p, "entries 61-120 of 130") {
		t.Errorf("page: %q", p)
	}
	if title(strings.Repeat("x", 100)) != strings.Repeat("x", 57)+"…" {
		t.Error("title")
	}
}

func TestAutoApplyAndErrors(t *testing.T) {
	r := newRig(t)
	c, err := r.a.Create("admin", "", "en")
	if err != nil {
		t.Fatal(err)
	}
	if c.AutoApply() {
		t.Fatal("auto-apply is off by default")
	}
	c.SetAutoApply(true)
	if !c.AutoApply() || !r.a.View(c).AutoApply {
		t.Fatal("auto-apply did not switch on")
	}
	if (&Error{Code: CodeBusy, Msg: "busy"}).Error() != "busy" {
		t.Error("Error")
	}
}

// TestEditorDraftContext: an editor's unsaved draft reaches the model under the open program,
// or as a new program's when none is open.
func TestEditorDraftContext(t *testing.T) {
	r := newRig(t, fakellm.Rule{When: "", Reply: fakellm.Reply{Text: "ok"}})
	c, err := r.a.Create("admin", "", "en")
	if err != nil {
		t.Fatal(err)
	}
	for _, cx := range []Context{{Program: "markise", Draft: "name: Markise 2\n"}, {Draft: "name: Neu\n", Problem: "a line is empty"}} {
		if err := r.a.Send(c, "change this", cx); err != nil {
			t.Fatal(err)
		}
		wait(t, c)
	}
	reqs := r.f.Requests()
	if len(reqs) != 2 {
		t.Fatalf("%d requests", len(reqs))
	}
	if s := string(reqs[0]); !strings.Contains(s, "the editor's unsaved version of it") || !strings.Contains(s, "name: Markise 2") {
		t.Errorf("first request: %s", s)
	}
	if s := string(reqs[1]); !strings.Contains(s, "the editor's draft of a new program") || !strings.Contains(s, "name: Neu") || !strings.Contains(s, "the problem the person asks about: a line is empty") {
		t.Errorf("second request: %s", s)
	}
}

// A conversation's view (its lock, then the day's tokens) and a look-up of the conversations
// (the assistant's lock, then each conversation's) at the same time: the two locks were taken in
// opposite orders, and the daemon stood still - every later request on the assistant hung
// (the e2e "a proposal" and "context buttons" on phone-dark, 2026-12-11).
func TestViewAndLookupDoNotDeadlock(t *testing.T) {
	r := newRig(t)
	c, err := r.a.Create("admin", "", "en")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 2000; j++ {
				r.a.View(c)
				r.a.account(c, llm.Usage{Input: 1})
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 2000; j++ {
				_, _ = r.a.Get(c.ID)
				_ = r.a.List()
			}
		}()
	}
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("View and Get/List lock each other out")
	}
}
