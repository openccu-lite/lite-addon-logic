// Package fakellm is a scripted language-model server for the assistant's tests and the page's
// end-to-end tests: it speaks Anthropic's Messages API and OpenAI's chat completions, both
// streamed, and answers from a script of rules instead of a model. No test ever reaches a real
// provider.
//
// Mount the handler anywhere; a path ending in /v1/messages is Anthropic's, one ending in
// /chat/completions OpenAI's; /models lists the script's models (Anthropic's shape below a path
// with /anthropic/ in it, OpenAI's otherwise). Below the mount point, /fake/script (PUT, GET)
// replaces or shows the script, /fake/requests (GET, DELETE) shows or forgets the requests seen.
//
// A rule matches when its When text occurs in the newest user message: the person's text, or for
// the answers to tool calls one line per answer "result:<tool> <content>". The first rule that
// matches answers; a rule with Times stops matching after that many answers. Without a match the
// answer is the text "(no rule matched)".
package fakellm

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Script is what the server answers.
type Script struct {
	// Key, when set, must be sent (x-api-key or Authorization: Bearer); otherwise 401.
	Key   string `json:"key,omitempty"`
	Rules []Rule `json:"rules"`
	// Models are the models listed (default: one Claude and one other).
	Models []Model `json:"models,omitempty"`
}

// Model is a listed model.
type Model struct {
	ID      string `json:"id"`
	Name    string `json:"name,omitempty"`
	Context int    `json:"context,omitempty"`
	// PriceIn and PriceOut per token, as OpenRouter lists them (decimal strings).
	PriceIn  string `json:"price_in,omitempty"`
	PriceOut string `json:"price_out,omitempty"`
}

// Rule is one answer of the script.
type Rule struct {
	When  string `json:"when"`
	Times int    `json:"times,omitempty"`
	Reply Reply  `json:"reply"`
	used  int
}

// Call is a tool call the fake model makes.
type Call struct {
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

// Usage is the usage reported.
type Usage struct {
	Input      int      `json:"input"`
	Output     int      `json:"output"`
	CacheRead  int      `json:"cache_read"`
	CacheWrite int      `json:"cache_write"`
	Cost       *float64 `json:"cost,omitempty"`
}

// Reply is how the fake model answers.
type Reply struct {
	Text  string `json:"text,omitempty"`
	Calls []Call `json:"calls,omitempty"`
	// Thinking adds a thinking block (Anthropic) with a signature the next request must send
	// back unchanged - otherwise that request is refused like Anthropic refuses an edited
	// history.
	Thinking bool `json:"thinking,omitempty"`
	// Stop: "" (end, or tools when there are calls), "refusal", "max_tokens", "pause".
	Stop    string `json:"stop,omitempty"`
	Refusal string `json:"refusal,omitempty"`
	// Status answers with this HTTP error status and Error as the message (RetryAfter as the
	// header) instead of a stream.
	Status     int    `json:"status,omitempty"`
	Error      string `json:"error,omitempty"`
	RetryAfter string `json:"retry_after,omitempty"`
	// FailAfter sends a stream error after this many text pieces.
	FailAfter int `json:"fail_after,omitempty"`
	// Hang stops sending after the first piece and keeps the connection open until the client
	// goes away (stop and timeout tests).
	Hang bool `json:"hang,omitempty"`
	// Chunk is the size of a text piece in runes (default 6); DelayMS the pause between pieces.
	Chunk   int    `json:"chunk,omitempty"`
	DelayMS int    `json:"delay_ms,omitempty"`
	Usage   *Usage `json:"usage,omitempty"`
}

// Server is the fake.
type Server struct {
	mu       sync.Mutex
	script   Script
	requests []json.RawMessage
	sigs     map[string]bool
	n        int
}

// New makes a server with a script.
func New(s Script) *Server {
	srv := &Server{sigs: map[string]bool{}}
	srv.SetScript(s)
	return srv
}

// SetScript replaces the script.
func (s *Server) SetScript(sc Script) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range sc.Rules {
		sc.Rules[i].used = 0
	}
	s.script = sc
}

// Requests answers the request bodies seen, oldest first.
func (s *Server) Requests() []json.RawMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]json.RawMessage(nil), s.requests...)
}

// Reset forgets the requests.
func (s *Server) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	switch {
	case strings.HasSuffix(p, "/fake/script"):
		s.serveScript(w, r)
	case strings.HasSuffix(p, "/fake/requests"):
		if r.Method == http.MethodDelete {
			s.Reset()
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeJSON(w, http.StatusOK, s.Requests())
	case strings.HasSuffix(p, "/models") && r.Method == http.MethodGet:
		if !s.authorised(r) {
			s.unauthorised(w, strings.Contains(p, "/anthropic/"))
			return
		}
		s.models(w, strings.Contains(p, "/anthropic/"))
	case strings.HasSuffix(p, "/v1/messages") && r.Method == http.MethodPost:
		s.messages(w, r, true)
	case strings.HasSuffix(p, "/chat/completions") && r.Method == http.MethodPost:
		s.messages(w, r, false)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) serveScript(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPut, http.MethodPost:
		var sc Script
		if err := json.NewDecoder(r.Body).Decode(&sc); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		s.SetScript(sc)
		w.WriteHeader(http.StatusNoContent)
	default:
		s.mu.Lock()
		sc := s.script
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, sc)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) authorised(r *http.Request) bool {
	s.mu.Lock()
	key := s.script.Key
	s.mu.Unlock()
	if key == "" {
		return true
	}
	return r.Header.Get("x-api-key") == key || r.Header.Get("Authorization") == "Bearer "+key
}

func (s *Server) unauthorised(w http.ResponseWriter, anthropic bool) {
	if anthropic {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"type": "error", "error": map[string]any{"type": "authentication_error", "message": "invalid x-api-key"}})
		return
	}
	writeJSON(w, http.StatusUnauthorized, map[string]any{"error": map[string]any{"message": "No auth credentials found", "code": 401}})
}

func (s *Server) models(w http.ResponseWriter, anthropic bool) {
	s.mu.Lock()
	ms := s.script.Models
	s.mu.Unlock()
	if len(ms) == 0 {
		ms = []Model{{ID: "claude-opus-5-5", Name: "Claude Opus 5.5", Context: 1000000, PriceIn: "0.000004", PriceOut: "0.00002"}, {ID: "fake-small", Name: "Fake small", Context: 32768}}
	}
	if anthropic {
		var data []map[string]any
		for _, m := range ms {
			data = append(data, map[string]any{"id": m.ID, "display_name": m.Name, "max_input_tokens": m.Context, "max_tokens": 128000, "type": "model", "created_at": "2026-01-01T00:00:00Z"})
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": data, "has_more": false, "first_id": ms[0].ID, "last_id": ms[len(ms)-1].ID})
		return
	}
	var data []map[string]any
	for _, m := range ms {
		d := map[string]any{"id": m.ID, "name": m.Name, "object": "model"}
		if m.Context > 0 {
			d["context_length"] = m.Context
		}
		if m.PriceIn != "" {
			d["pricing"] = map[string]any{"prompt": m.PriceIn, "completion": m.PriceOut}
		}
		data = append(data, d)
	}
	writeJSON(w, http.StatusOK, map[string]any{"object": "list", "data": data})
}

// request is what the fake reads of a request, in both formats.
type request struct {
	Messages []struct {
		Role      string          `json:"role"`
		Content   json.RawMessage `json:"content"`
		ToolCalls []struct {
			ID       string `json:"id"`
			Function struct {
				Name string `json:"name"`
			} `json:"function"`
		} `json:"tool_calls"`
		ToolCallID string `json:"tool_call_id"`
	} `json:"messages"`
}

type block struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
	Thinking  string          `json:"thinking"`
	Signature string          `json:"signature"`
}

// lastUser answers the text a rule is matched against, and the thinking signatures the request
// carries.
func lastUser(body []byte) (string, []string) {
	var req request
	_ = json.Unmarshal(body, &req)
	names := map[string]string{}
	var sigs []string
	for _, m := range req.Messages {
		for _, tc := range m.ToolCalls {
			names[tc.ID] = tc.Function.Name
		}
		var blocks []block
		if json.Unmarshal(m.Content, &blocks) == nil {
			for _, b := range blocks {
				if b.Type == "tool_use" {
					names[b.ID] = b.Name
				}
				if b.Type == "thinking" && m.Role == "assistant" {
					sigs = append(sigs, b.Signature)
				}
			}
		}
	}
	// the newest user turn: OpenAI's tool messages after the last assistant message, or the
	// last user message
	var lines []string
	for i := len(req.Messages) - 1; i >= 0; i-- {
		m := req.Messages[i]
		if m.Role == "tool" {
			lines = append([]string{"result:" + names[m.ToolCallID] + " " + contentText(m.Content)}, lines...)
			continue
		}
		if len(lines) > 0 {
			break
		}
		if m.Role != "user" {
			continue
		}
		var str string
		if json.Unmarshal(m.Content, &str) == nil {
			return str, sigs
		}
		var blocks []block
		_ = json.Unmarshal(m.Content, &blocks)
		for _, b := range blocks {
			switch b.Type {
			case "text":
				lines = append(lines, b.Text)
			case "tool_result":
				lines = append(lines, "result:"+names[b.ToolUseID]+" "+contentText(b.Content))
			}
		}
		break
	}
	return strings.Join(lines, "\n"), sigs
}

func contentText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var blocks []block
	_ = json.Unmarshal(raw, &blocks)
	var out []string
	for _, b := range blocks {
		out = append(out, b.Text)
	}
	return strings.Join(out, "")
}

func (s *Server) pick(text string) Reply {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.script.Rules {
		r := &s.script.Rules[i]
		if r.Times > 0 && r.used >= r.Times {
			continue
		}
		if strings.Contains(text, r.When) {
			r.used++
			return r.Reply
		}
	}
	return Reply{Text: "(no rule matched)"}
}

func (s *Server) messages(w http.ResponseWriter, r *http.Request, anthropic bool) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	s.mu.Lock()
	s.requests = append(s.requests, json.RawMessage(body))
	if len(s.requests) > 200 {
		s.requests = s.requests[len(s.requests)-200:]
	}
	s.n++
	n := s.n
	s.mu.Unlock()
	if !s.authorised(r) {
		s.unauthorised(w, anthropic)
		return
	}
	text, sigs := lastUser(body)
	if anthropic {
		s.mu.Lock()
		for _, sg := range sigs {
			if !s.sigs[sg] {
				s.mu.Unlock()
				writeJSON(w, http.StatusBadRequest, map[string]any{"type": "error", "error": map[string]any{"type": "invalid_request_error", "message": "thinking block signature does not match: the history was edited"}})
				return
			}
		}
		s.mu.Unlock()
	}
	rep := s.pick(text)
	if rep.Status != 0 {
		if rep.RetryAfter != "" {
			w.Header().Set("Retry-After", rep.RetryAfter)
		}
		msg := rep.Error
		if msg == "" {
			msg = http.StatusText(rep.Status)
		}
		if anthropic {
			writeJSON(w, rep.Status, map[string]any{"type": "error", "error": map[string]any{"type": "api_error", "message": msg}})
		} else {
			writeJSON(w, rep.Status, map[string]any{"error": map[string]any{"message": msg, "code": rep.Status}})
		}
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	st := &streamer{w: w, ctx: r, delay: time.Duration(rep.DelayMS) * time.Millisecond}
	if anthropic {
		s.anthropicStream(st, rep, n)
	} else {
		openAIStream(st, rep, n)
	}
}

type streamer struct {
	w     http.ResponseWriter
	ctx   *http.Request
	delay time.Duration
}

func (st *streamer) event(name string, v any) {
	b, _ := json.Marshal(v)
	if name != "" {
		fmt.Fprintf(st.w, "event: %s\n", name)
	}
	fmt.Fprintf(st.w, "data: %s\n\n", b)
	if f, ok := st.w.(http.Flusher); ok {
		f.Flush()
	}
	if st.delay > 0 {
		select {
		case <-time.After(st.delay):
		case <-st.ctx.Context().Done():
		}
	}
}

func (st *streamer) hang() { <-st.ctx.Context().Done() }

func pieces(text string, n int) []string {
	if n <= 0 {
		n = 6
	}
	rs := []rune(text)
	var out []string
	for len(rs) > 0 {
		k := n
		if k > len(rs) {
			k = len(rs)
		}
		out = append(out, string(rs[:k]))
		rs = rs[k:]
	}
	return out
}

func usageOf(rep Reply) Usage {
	if rep.Usage != nil {
		return *rep.Usage
	}
	return Usage{Input: 1200, Output: 40 + len(rep.Text)/4, CacheRead: 6000, CacheWrite: 0}
}

func (s *Server) anthropicStream(st *streamer, rep Reply, n int) {
	u := usageOf(rep)
	st.event("message_start", map[string]any{"type": "message_start", "message": map[string]any{
		"id": fmt.Sprintf("msg_fake_%d", n), "type": "message", "role": "assistant", "model": "fake", "content": []any{},
		"stop_reason": nil, "usage": map[string]any{"input_tokens": u.Input, "output_tokens": 1, "cache_read_input_tokens": u.CacheRead, "cache_creation_input_tokens": u.CacheWrite},
	}})
	idx := 0
	if rep.Thinking {
		sig := fmt.Sprintf("sig-%d", n)
		s.mu.Lock()
		s.sigs[sig] = true
		s.mu.Unlock()
		st.event("content_block_start", map[string]any{"type": "content_block_start", "index": idx, "content_block": map[string]any{"type": "thinking", "thinking": "", "signature": ""}})
		st.event("content_block_delta", map[string]any{"type": "content_block_delta", "index": idx, "delta": map[string]any{"type": "signature_delta", "signature": sig}})
		st.event("content_block_stop", map[string]any{"type": "content_block_stop", "index": idx})
		idx++
	}
	if rep.Text != "" {
		st.event("content_block_start", map[string]any{"type": "content_block_start", "index": idx, "content_block": map[string]any{"type": "text", "text": ""}})
		for i, p := range pieces(rep.Text, rep.Chunk) {
			if rep.FailAfter > 0 && i == rep.FailAfter {
				st.event("error", map[string]any{"type": "error", "error": map[string]any{"type": "overloaded_error", "message": "Overloaded"}})
				return
			}
			st.event("content_block_delta", map[string]any{"type": "content_block_delta", "index": idx, "delta": map[string]any{"type": "text_delta", "text": p}})
			if rep.Hang {
				st.hang()
				return
			}
		}
		st.event("content_block_stop", map[string]any{"type": "content_block_stop", "index": idx})
		idx++
	} else if rep.Hang {
		st.hang()
		return
	}
	for i, c := range rep.Calls {
		in := string(c.Input)
		if in == "" {
			in = "{}"
		}
		st.event("content_block_start", map[string]any{"type": "content_block_start", "index": idx, "content_block": map[string]any{"type": "tool_use", "id": fmt.Sprintf("toolu_%d_%d", n, i), "name": c.Name, "input": map[string]any{}}})
		// the input split across pieces, as the real stream does
		for _, p := range pieces(in, 7) {
			st.event("content_block_delta", map[string]any{"type": "content_block_delta", "index": idx, "delta": map[string]any{"type": "input_json_delta", "partial_json": p}})
		}
		st.event("content_block_stop", map[string]any{"type": "content_block_stop", "index": idx})
		idx++
	}
	stop := "end_turn"
	var details any
	switch {
	case rep.Stop == "refusal":
		stop = "refusal"
		details = map[string]any{"type": "refusal", "category": nil, "explanation": rep.Refusal}
	case rep.Stop == "max_tokens":
		stop = "max_tokens"
	case rep.Stop == "pause":
		stop = "pause_turn"
	case len(rep.Calls) > 0:
		stop = "tool_use"
	}
	st.event("message_delta", map[string]any{"type": "message_delta", "delta": map[string]any{"stop_reason": stop, "stop_sequence": nil, "stop_details": details}, "usage": map[string]any{"output_tokens": u.Output, "input_tokens": u.Input, "cache_read_input_tokens": u.CacheRead, "cache_creation_input_tokens": u.CacheWrite}})
	st.event("message_stop", map[string]any{"type": "message_stop"})
}

func openAIStream(st *streamer, rep Reply, n int) {
	id := fmt.Sprintf("chatcmpl-fake-%d", n)
	chunk := func(delta map[string]any, finish any) map[string]any {
		return map[string]any{"id": id, "object": "chat.completion.chunk", "choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}}}
	}
	st.event("", chunk(map[string]any{"role": "assistant", "content": ""}, nil))
	if rep.Thinking {
		st.event("", chunk(map[string]any{"reasoning": "…", "reasoning_details": []any{map[string]any{"type": "reasoning.text", "text": "…", "index": 0}}}, nil))
	}
	for i, p := range pieces(rep.Text, rep.Chunk) {
		if rep.FailAfter > 0 && i == rep.FailAfter {
			st.event("", map[string]any{"error": map[string]any{"message": "upstream failed", "code": 502}})
			return
		}
		st.event("", chunk(map[string]any{"content": p}, nil))
		if rep.Hang {
			st.hang()
			return
		}
	}
	if rep.Text == "" && rep.Hang {
		st.hang()
		return
	}
	for i, c := range rep.Calls {
		in := string(c.Input)
		if in == "" {
			in = "{}"
		}
		for j, p := range pieces(in, 7) {
			tc := map[string]any{"index": i, "function": map[string]any{"arguments": p}}
			if j == 0 {
				tc["id"] = fmt.Sprintf("call_%d_%d", n, i)
				tc["type"] = "function"
				tc["function"] = map[string]any{"name": c.Name, "arguments": p}
			}
			st.event("", chunk(map[string]any{"tool_calls": []any{tc}}, nil))
		}
	}
	finish := "stop"
	switch {
	case rep.Stop == "refusal":
		finish = "content_filter"
	case rep.Stop == "max_tokens":
		finish = "length"
	case len(rep.Calls) > 0:
		finish = "tool_calls"
	}
	st.event("", chunk(map[string]any{}, finish))
	u := usageOf(rep)
	usage := map[string]any{"prompt_tokens": u.Input + u.CacheRead + u.CacheWrite, "completion_tokens": u.Output, "total_tokens": u.Input + u.CacheRead + u.CacheWrite + u.Output, "prompt_tokens_details": map[string]any{"cached_tokens": u.CacheRead, "cache_write_tokens": u.CacheWrite}}
	if u.Cost != nil {
		usage["cost"] = *u.Cost
	}
	st.event("", map[string]any{"id": id, "object": "chat.completion.chunk", "choices": []any{}, "usage": usage})
	fmt.Fprint(st.w, "data: [DONE]\n\n")
	if f, ok := st.w.(http.Flusher); ok {
		f.Flush()
	}
}
