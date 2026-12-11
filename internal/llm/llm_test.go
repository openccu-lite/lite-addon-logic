package llm_test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-logic/internal/fakellm"
	"github.com/openccu-lite/lite-addon-logic/internal/llm"
)

func fake(t *testing.T, sc fakellm.Script) (*fakellm.Server, *httptest.Server) {
	t.Helper()
	f := fakellm.New(sc)
	ts := httptest.NewServer(f)
	t.Cleanup(ts.Close)
	return f, ts
}

func base(ts *httptest.Server, kind string) string {
	if kind == llm.KindAnthropic {
		return ts.URL + "/anthropic"
	}
	return ts.URL + "/openai/v1"
}

var kinds = []string{llm.KindAnthropic, llm.KindOpenRouter, llm.KindOpenAI}

func provider(t *testing.T, ts *httptest.Server, kind, key string) llm.Provider {
	t.Helper()
	model := "claude-opus-5-5"
	if kind == llm.KindOpenRouter {
		model = "anthropic/claude-opus-5.5"
	} else if kind == llm.KindOpenAI {
		model = "llama"
	}
	p, err := llm.New(llm.Config{Kind: kind, BaseURL: base(ts, kind), Key: key, Model: model, UserAgent: "test"})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

var tools = []llm.Tool{
	{Name: "list_programs", Description: "lists", Schema: map[string]any{"type": "object", "properties": map[string]any{"query": map[string]any{"type": "string"}}, "additionalProperties": false}},
	{Name: "get_programs", Description: "gets", Schema: map[string]any{"type": "object", "properties": map[string]any{"keys": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}}, "required": []string{"keys"}}},
}

func TestTextAndTools(t *testing.T) {
	for _, kind := range kinds {
		t.Run(kind, func(t *testing.T) {
			cost := 0.0123
			f, ts := fake(t, fakellm.Script{Key: "sk-test-123456", Rules: []fakellm.Rule{
				{When: "what runs", Reply: fakellm.Reply{Text: "Let me look.", Thinking: true, Calls: []fakellm.Call{{Name: "list_programs", Input: json.RawMessage(`{"query":"Bad"}`)}, {Name: "get_programs", Input: json.RawMessage(`{"keys":["a","b"]}`)}}}},
				{When: "result:list_programs", Reply: fakellm.Reply{Text: "Two programs run: **a** and **b**.", Usage: &fakellm.Usage{Input: 10, Output: 20, CacheRead: 30, CacheWrite: 5, Cost: &cost}}},
			}})
			p := provider(t, ts, kind, "sk-test-123456")
			s := p.NewSession(llm.System{Static: "You are a test.", Dynamic: "Installation: 3 programs."}, tools)
			s.User("what runs in the bathroom?")
			var text strings.Builder
			var sawTool, sawThinking bool
			step, err := s.Step(context.Background(), func(d llm.Delta) {
				text.WriteString(d.Text)
				sawTool = sawTool || d.Tool != ""
				sawThinking = sawThinking || d.Thinking
			})
			if err != nil {
				t.Fatal(err)
			}
			if step.Stop != llm.StopTools || len(step.Calls) != 2 || step.Calls[0].Name != "list_programs" || string(step.Calls[1].Input) != `{"keys":["a","b"]}` {
				t.Fatalf("step %+v", step)
			}
			if step.Text != "Let me look." || text.String() != "Let me look." || !sawTool {
				t.Fatalf("text %q streamed %q tool %v", step.Text, text.String(), sawTool)
			}
			if !sawThinking {
				t.Fatal("no thinking delta")
			}
			s.Results([]llm.ToolResult{{ID: step.Calls[0].ID, Content: "a, b"}, {ID: step.Calls[1].ID, Content: "nope", IsError: true}})
			size := s.Size()
			step, err = s.Step(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			if step.Stop != llm.StopEnd || step.Text != "Two programs run: **a** and **b**." {
				t.Fatalf("step 2 %+v", step)
			}
			if s.Size() <= size {
				t.Fatal("the answer was not appended")
			}
			if step.Usage.Output != 20 || step.Usage.CacheRead != 30 {
				t.Fatalf("usage %+v", step.Usage)
			}
			if kind != llm.KindAnthropic && (step.Usage.Cost == nil || *step.Usage.Cost != cost || step.Usage.Input != 10 || step.Usage.CacheWrite != 5) {
				t.Fatalf("usage %+v", step.Usage)
			}
			reqs := f.Requests()
			if len(reqs) != 2 {
				t.Fatalf("%d requests", len(reqs))
			}
			first, second := string(reqs[0]), string(reqs[1])
			if strings.Contains(first, "sk-test") || strings.Contains(second, "sk-test") {
				t.Fatal("the key is in a body")
			}
			if !strings.HasPrefix(second[:strings.Index(second, `"what runs`)], first[:strings.Index(first, `"what runs`)]) {
				t.Fatal("the prefix changed between requests")
			}
			switch kind {
			case llm.KindAnthropic:
				for _, want := range []string{`"cache_control":{"type":"ephemeral"}`, `"effort":"medium"`, `"name":"get_programs"`, `"signature":"sig-1"`, `"is_error":true`} {
					if !strings.Contains(second, want) {
						t.Errorf("request lacks %s: %s", want, second)
					}
				}
				if strings.Contains(second, "temperature") || strings.Contains(second, "tool_choice") {
					t.Error("sampling or tool_choice sent")
				}
				// the tools sorted: get_programs before list_programs
				var req struct {
					Tools []struct{ Name string } `json:"tools"`
				}
				_ = json.Unmarshal(reqs[1], &req)
				if len(req.Tools) != 2 || req.Tools[0].Name != "get_programs" {
					t.Errorf("tools not sorted: %+v", req.Tools)
				}
			case llm.KindOpenRouter:
				for _, want := range []string{`"cache_control"`, `"reasoning":{"effort":"medium"}`, `"tool_call_id"`, `"reasoning_details"`, `"include_usage":true`} {
					if !strings.Contains(second, want) {
						t.Errorf("request lacks %s: %s", want, second)
					}
				}
			case llm.KindOpenAI:
				if strings.Contains(second, "reasoning\"") || strings.Contains(second, "cache_control") || strings.Contains(second, "tool_choice") {
					t.Errorf("generic request with extras: %s", second)
				}
				if !strings.Contains(second, "Error: nope") {
					t.Error("error result not marked")
				}
			}
		})
	}
}

func TestEditedHistoryRefused(t *testing.T) {
	// the fake refuses a request whose thinking signature it never gave out: the adapter must
	// replay what it got
	_, ts := fake(t, fakellm.Script{Rules: []fakellm.Rule{{When: "", Reply: fakellm.Reply{Text: "x", Thinking: true}}}})
	p := provider(t, ts, llm.KindAnthropic, "")
	s := p.NewSession(llm.System{Static: "s"}, nil)
	for i := 0; i < 3; i++ {
		s.User("again")
		if _, err := s.Step(context.Background(), nil); err != nil {
			t.Fatalf("turn %d: %v", i, err)
		}
	}
}

func TestStops(t *testing.T) {
	for _, kind := range kinds {
		t.Run(kind, func(t *testing.T) {
			_, ts := fake(t, fakellm.Script{Rules: []fakellm.Rule{
				{When: "refuse", Reply: fakellm.Reply{Stop: "refusal", Refusal: "not this"}},
				{When: "long", Reply: fakellm.Reply{Text: "cut", Stop: "max_tokens"}},
				{When: "empty", Reply: fakellm.Reply{}},
				{When: "pause", Reply: fakellm.Reply{Text: "p", Stop: "pause"}},
			}})
			p := provider(t, ts, kind, "")
			s := p.NewSession(llm.System{Static: "s"}, nil)
			s.User("refuse")
			step, err := s.Step(context.Background(), nil)
			if err != nil || step.Stop != llm.StopRefusal {
				t.Fatalf("refusal: %+v %v", step, err)
			}
			if kind == llm.KindAnthropic && step.Refusal != "not this" {
				t.Fatalf("refusal text %q", step.Refusal)
			}
			s = p.NewSession(llm.System{Static: "s"}, nil)
			s.User("long")
			if step, err = s.Step(context.Background(), nil); err != nil || step.Stop != llm.StopMaxTokens {
				t.Fatalf("max tokens: %+v %v", step, err)
			}
			s = p.NewSession(llm.System{Static: "s"}, nil)
			s.User("empty")
			if _, err = s.Step(context.Background(), nil); llm.CodeOf(err) != llm.CodeEmpty {
				t.Fatalf("empty: %v", err)
			}
			if kind == llm.KindAnthropic {
				s = p.NewSession(llm.System{Static: "s"}, nil)
				s.User("pause")
				if step, err = s.Step(context.Background(), nil); err != nil || step.Stop != llm.StopPause {
					t.Fatalf("pause: %+v %v", step, err)
				}
			}
		})
	}
}

func TestErrors(t *testing.T) {
	old := llm.RetryWait
	llm.RetryWait = 10 * time.Millisecond
	defer func() { llm.RetryWait = old }()
	for _, kind := range kinds {
		t.Run(kind, func(t *testing.T) {
			f, ts := fake(t, fakellm.Script{Key: "k-123456", Rules: []fakellm.Rule{
				{When: "busy", Times: 1, Reply: fakellm.Reply{Status: 429, Error: "slow down", RetryAfter: "0"}},
				{When: "busy", Reply: fakellm.Reply{Text: "ok now"}},
				{When: "always", Reply: fakellm.Reply{Status: 529, Error: "overloaded", RetryAfter: "0"}},
				{When: "broken", Reply: fakellm.Reply{Text: "aaaaaaaaaaaaaaaaaaaaaa", Chunk: 2, FailAfter: 2}},
				{When: "bad", Reply: fakellm.Reply{Status: 400, Error: "this model does not support tools"}},
				{When: "gone", Reply: fakellm.Reply{Status: 404, Error: "model: nope"}},
			}})
			p := provider(t, ts, kind, "k-123456")
			s := p.NewSession(llm.System{Static: "s"}, nil)
			s.User("busy")
			step, err := s.Step(context.Background(), nil)
			if err != nil || step.Text != "ok now" {
				t.Fatalf("retry: %+v %v", step, err)
			}
			s = p.NewSession(llm.System{Static: "s"}, nil)
			s.User("always")
			n := len(f.Requests())
			_, err = s.Step(context.Background(), nil)
			if llm.CodeOf(err) != llm.CodeRate || len(f.Requests())-n != 2 {
				t.Fatalf("overloaded: %v after %d requests", err, len(f.Requests())-n)
			}
			s = p.NewSession(llm.System{Static: "s"}, nil)
			s.User("broken")
			size := s.Size()
			_, err = s.Step(context.Background(), nil)
			var e *llm.Error
			if !errors.As(err, &e) || !e.Streamed {
				t.Fatalf("mid-stream: %v", err)
			}
			if s.Size() != size {
				t.Fatal("a failed answer was appended")
			}
			s = p.NewSession(llm.System{Static: "s"}, nil)
			s.User("bad")
			_, err = s.Step(context.Background(), nil)
			if c := llm.CodeOf(err); c != llm.CodeRequest && c != llm.CodeNoTools {
				t.Fatalf("bad: %v (%s)", err, c)
			}
			s = p.NewSession(llm.System{Static: "s"}, nil)
			s.User("gone")
			if _, err = s.Step(context.Background(), nil); llm.CodeOf(err) != llm.CodeModel {
				t.Fatalf("gone: %v", err)
			}
			// a wrong key
			bad := provider(t, ts, kind, "wrong-key-999")
			s = bad.NewSession(llm.System{Static: "s"}, nil)
			s.User("x")
			_, err = s.Step(context.Background(), nil)
			if llm.CodeOf(err) != llm.CodeAuth || strings.Contains(err.Error(), "wrong-key-999") {
				t.Fatalf("auth: %v", err)
			}
			if _, err := bad.Models(context.Background()); llm.CodeOf(err) != llm.CodeAuth {
				t.Fatalf("models auth: %v", err)
			}
		})
	}
}

func TestStopAndIdle(t *testing.T) {
	old := llm.IdleTimeout
	llm.IdleTimeout = 300 * time.Millisecond
	defer func() { llm.IdleTimeout = old }()
	for _, kind := range kinds {
		t.Run(kind, func(t *testing.T) {
			_, ts := fake(t, fakellm.Script{Rules: []fakellm.Rule{{When: "", Reply: fakellm.Reply{Text: "abcdefghijkl", Hang: true}}}})
			p := provider(t, ts, kind, "")
			s := p.NewSession(llm.System{Static: "s"}, nil)
			s.User("x")
			ctx, cancel := context.WithCancel(context.Background())
			go func() { time.Sleep(50 * time.Millisecond); cancel() }()
			_, err := s.Step(ctx, nil)
			if c := llm.CodeOf(err); c != llm.CodeStopped && c != llm.CodeNetwork {
				t.Fatalf("stop: %v (%s)", err, c)
			}
			start := time.Now()
			_, err = s.Step(context.Background(), nil)
			if llm.CodeOf(err) != llm.CodeTimeout || time.Since(start) > 3*time.Second {
				t.Fatalf("idle: %v after %v", err, time.Since(start))
			}
		})
	}
}

func TestModels(t *testing.T) {
	for _, kind := range kinds {
		_, ts := fake(t, fakellm.Script{})
		ms, err := provider(t, ts, kind, "").Models(context.Background())
		if err != nil || len(ms) != 2 {
			t.Fatalf("%s: %v %v", kind, ms, err)
		}
		var opus llm.Model
		for _, m := range ms {
			if m.ID == "claude-opus-5-5" {
				opus = m
			}
		}
		if opus.Context != 1000000 || opus.Name != "Claude Opus 5.5" {
			t.Fatalf("%s: %+v", kind, opus)
		}
		if kind != llm.KindAnthropic && (opus.PriceIn == nil || *opus.PriceIn != 4 || *opus.PriceOut != 20) {
			t.Fatalf("%s: prices %+v", kind, opus)
		}
	}
}

func TestRedirectNotFollowed(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("the key went to another host")
	}))
	defer other.Close()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, strings.Replace(other.URL, "127.0.0.1", "localhost", 1)+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	defer ts.Close()
	p, _ := llm.New(llm.Config{Kind: llm.KindOpenAI, BaseURL: ts.URL + "/v1", Key: "kkkkkkkk", Model: "m"})
	_, err := p.Models(context.Background())
	if llm.CodeOf(err) != llm.CodeRedirect {
		t.Fatalf("redirect: %v", err)
	}
}

// refusingClient is the providers' client with a dialer that is always refused: a closed test
// server's port can be taken again by another process under load and answer (B-31).
func refusingClient() *http.Client {
	c := llm.NewHTTPClient()
	tr := c.Transport.(*http.Transport).Clone()
	tr.DialContext = func(_ context.Context, network, addr string) (net.Conn, error) {
		return nil, &net.OpError{Op: "dial", Net: network, Err: syscall.ECONNREFUSED}
	}
	c.Transport = tr
	return c
}

func TestNetworkError(t *testing.T) {
	for _, kind := range kinds {
		b := "http://127.0.0.1:9/v1"
		p, _ := llm.New(llm.Config{Kind: kind, BaseURL: b, Model: "m", HTTP: refusingClient()})
		s := p.NewSession(llm.System{Static: "s"}, nil)
		s.User("x")
		if _, err := s.Step(context.Background(), nil); llm.CodeOf(err) != llm.CodeNetwork {
			t.Fatalf("%s: %v", kind, err)
		}
	}
}

func TestConfig(t *testing.T) {
	for _, c := range []struct {
		kind, base string
		ok         bool
	}{
		{llm.KindAnthropic, "", true},
		{llm.KindOpenAI, "", false},
		{llm.KindOpenAI, "http://192.168.1.5:11434/v1", true},
		{llm.KindOpenAI, "http://ollama:11434/v1", true},
		{llm.KindOpenAI, "http://ollama.local:11434/v1", true},
		{llm.KindOpenAI, "http://localhost:11434/v1", true},
		{llm.KindOpenAI, "http://[::1]:11434/v1", true},
		{llm.KindOpenAI, "http://example.com/v1", false},
		{llm.KindOpenAI, "http://8.8.8.8/v1", false},
		{llm.KindOpenAI, "https://example.com/v1", true},
		{llm.KindOpenAI, "ftp://example.com/v1", false},
		{llm.KindOpenAI, "https://user:pw@example.com/v1", false},
		{llm.KindOpenAI, "https://example.com/v1?x=1", false},
		{llm.KindOpenAI, "::", false},
	} {
		err := llm.CheckBase(c.kind, c.base, true)
		if (err == nil) != c.ok {
			t.Errorf("%s %q: %v", c.kind, c.base, err)
		}
	}
	if _, err := llm.New(llm.Config{Kind: "nope"}); llm.CodeOf(err) != llm.CodeConfig {
		t.Fatal(err)
	}
	if _, err := llm.New(llm.Config{Kind: llm.KindOpenAI}); llm.CodeOf(err) != llm.CodeConfig {
		t.Fatal(err)
	}
	if llm.DefaultModel(llm.KindAnthropic) != "claude-opus-5-5" || llm.DefaultModel(llm.KindOpenAI) != "" || llm.DefaultModel(llm.KindOpenRouter) == "" {
		t.Fatal("default models")
	}
	if llm.DefaultBase(llm.KindOpenRouter) != "https://openrouter.ai/api/v1" {
		t.Fatal("default base")
	}
	if llm.Redact("key sk-abcdef in text", "sk-abcdef") != "key [key] in text" || llm.Redact("x", "ab") != "x" {
		t.Fatal("redact")
	}
}

func TestCostAndUsage(t *testing.T) {
	u := llm.Usage{Input: 1000000, Output: 1000000, CacheRead: 1000000, CacheWrite: 1000000}
	c, approx := llm.Cost(llm.KindAnthropic, "claude-opus-5-5", u)
	if c == nil || !approx || *c != 4+20+0.2+5 {
		t.Fatalf("cost %v %v", c, approx)
	}
	if c, _ := llm.Cost(llm.KindAnthropic, "claude-unknown", u); c != nil {
		t.Fatal("unknown model has a cost")
	}
	if c, _ := llm.Cost(llm.KindOpenAI, "claude-opus-5-5", u); c != nil {
		t.Fatal("generic has a cost")
	}
	x := 0.5
	if c, approx := llm.Cost(llm.KindOpenRouter, "m", llm.Usage{Cost: &x}); c == nil || approx || *c != 0.5 {
		t.Fatal("exact cost")
	}
	y := 0.25
	sum := llm.Usage{Input: 1, Cost: &x}.Add(llm.Usage{Output: 2, Cost: &y})
	if sum.Tokens() != 3 || sum.Cost == nil || *sum.Cost != 0.75 {
		t.Fatalf("sum %+v", sum)
	}
	if s := (llm.Usage{Cost: &x}).Add(llm.Usage{}); s.Cost != nil {
		t.Fatal("cost summed with an unknown one")
	}
	if llm.CodeOf(nil) != "" || llm.CodeOf(context.Canceled) != llm.CodeStopped || llm.CodeOf(errors.New("x")) != llm.CodeProvider {
		t.Fatal("codes")
	}
}

func TestErrorPagesAndLongMessages(t *testing.T) {
	long := strings.Repeat("ä", 400) // 800 bytes, cut at a rune's start
	for body, want := range map[string]string{
		"<!DOCTYPE html>\n<html><head>…": "404 Not Found (HTTP 404)",
		long:                             strings.Repeat("ä", 250) + "… (HTTP 404)",
	} {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(body))
		}))
		p, _ := llm.New(llm.Config{Kind: llm.KindOpenAI, BaseURL: ts.URL + "/v1", Model: "m"})
		_, err := p.Models(context.Background())
		ts.Close()
		var e *llm.Error
		if !errors.As(err, &e) || e.Msg != want {
			t.Fatalf("%q: %v", body[:10], err)
		}
	}
}
