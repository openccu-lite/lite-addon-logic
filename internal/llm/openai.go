package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// The OpenAI-compatible adapter: chat completions over plain net/http with a streamed answer.
// Two flavours: OpenRouter (it reports the price of every answer and passes cache markers on to
// Anthropic's models) and every other server of the format - Ollama, LM Studio, vLLM, hosted
// ones (no tool_choice is sent: Ollama does not take it; the usage comes in the stream through
// stream_options.include_usage).

type openAIProvider struct {
	c Config
}

func newOpenAI(c Config) *openAIProvider { return &openAIProvider{c: c} }

func (p *openAIProvider) url(path string) string { return strings.TrimRight(p.c.BaseURL, "/") + path }

func (p *openAIProvider) request(ctx context.Context, method, path string, body []byte) (*http.Request, error) {
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.url(path), r)
	if err != nil {
		return nil, &Error{Code: CodeConfig, Msg: err.Error()}
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if p.c.Key != "" {
		req.Header.Set("Authorization", "Bearer "+p.c.Key)
	}
	if p.c.UserAgent != "" {
		req.Header.Set("User-Agent", p.c.UserAgent)
	}
	if p.c.Kind == KindOpenRouter {
		// OpenRouter's app attribution: the project, never the installation
		req.Header.Set("X-Title", "openccu-lite Logic")
		req.Header.Set("HTTP-Referer", "https://github.com/openccu-lite/lite-addon-logic")
	}
	return req, nil
}

// statusError reads an error answer.
func (p *openAIProvider) statusError(resp *http.Response) *Error {
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<10))
	msg := strings.TrimSpace(string(b))
	var body struct {
		Error any `json:"error"`
	}
	if json.Unmarshal(b, &body) == nil && body.Error != nil {
		switch e := body.Error.(type) {
		case string:
			msg = e
		case map[string]any:
			if m, ok := e["message"].(string); ok {
				msg = m
			}
		}
	}
	if msg == "" || strings.HasPrefix(msg, "<") {
		// nothing, or a web page (a base address that is a site, not an interface): the
		// status says more than its markup
		msg = resp.Status
	}
	if len(msg) > 500 {
		cut := 500
		for cut > 0 && !utf8.RuneStart(msg[cut]) {
			cut--
		}
		msg = msg[:cut] + "…"
	}
	code := codeOfStatus(resp.StatusCode)
	if code == CodeRequest && strings.Contains(strings.ToLower(msg), "tool") && (strings.Contains(strings.ToLower(msg), "support") || strings.Contains(msg, "not")) {
		code = CodeNoTools
	}
	return &Error{Code: code, Status: resp.StatusCode, Msg: Redact(fmt.Sprintf("%s (HTTP %d)", msg, resp.StatusCode), p.c.Key)}
}

// do sends a request with one retry on a connection failure or an overload before anything
// arrived, honouring retry-after (up to 20 s).
func (p *openAIProvider) do(ctx context.Context, method, path string, body []byte) (*http.Response, error) {
	for attempt := 0; ; attempt++ {
		req, err := p.request(ctx, method, path, body)
		if err != nil {
			return nil, err
		}
		resp, err := p.c.HTTP.Do(req)
		if err != nil {
			e := netError(err)
			e.Msg = Redact(e.Msg, p.c.Key)
			if attempt == 0 && e.Code == CodeNetwork {
				if wait(ctx, time.Second) == nil {
					continue
				}
			}
			return nil, e
		}
		if resp.StatusCode >= 300 {
			e := p.statusError(resp)
			resp.Body.Close()
			if attempt == 0 && e.Code == CodeRate {
				if wait(ctx, retryAfter(resp.Header.Get("Retry-After"))) == nil {
					continue
				}
			}
			return nil, e
		}
		return resp, nil
	}
}

// RetryWait is the pause before the retry when the provider names none.
var RetryWait = 2 * time.Second

func retryAfter(h string) time.Duration {
	if n, err := strconv.Atoi(strings.TrimSpace(h)); err == nil && n >= 0 {
		d := time.Duration(n) * time.Second
		if d > 20*time.Second {
			d = 20 * time.Second
		}
		return d
	}
	return RetryWait
}

func wait(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (p *openAIProvider) Models(ctx context.Context) ([]Model, error) {
	resp, err := p.do(ctx, http.MethodGet, "/models", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var body struct {
		Data []struct {
			ID            string `json:"id"`
			Name          string `json:"name"`
			ContextLength int    `json:"context_length"`
			Pricing       struct {
				Prompt     string `json:"prompt"`
				Completion string `json:"completion"`
			} `json:"pricing"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(&body); err != nil {
		return nil, &Error{Code: CodeProvider, Msg: "the model list could not be read: " + err.Error()}
	}
	out := make([]Model, 0, len(body.Data))
	for _, d := range body.Data {
		m := Model{ID: d.ID, Name: d.Name, Context: d.ContextLength}
		m.PriceIn, m.PriceOut = perMillion(d.Pricing.Prompt), perMillion(d.Pricing.Completion)
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// perMillion turns OpenRouter's price per token (a decimal string) into one per million tokens.
func perMillion(s string) *float64 {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f < 0 {
		return nil
	}
	f *= 1e6
	return &f
}

type oaiFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type oaiToolCall struct {
	ID       string      `json:"id"`
	Type     string      `json:"type"`
	Function oaiFunction `json:"function"`
}

type oaiSession struct {
	p        *openAIProvider
	system   json.RawMessage
	tools    []map[string]any
	messages []json.RawMessage
	size     int
}

func (p *openAIProvider) NewSession(sys System, tools []Tool) Session {
	s := &oaiSession{p: p}
	if p.c.Kind == KindOpenRouter && strings.HasPrefix(p.c.Model, "anthropic/") {
		// the cache marker after the static part, passed on to Anthropic
		parts := []map[string]any{{"type": "text", "text": sys.Static, "cache_control": map[string]any{"type": "ephemeral"}}}
		if sys.Dynamic != "" {
			parts = append(parts, map[string]any{"type": "text", "text": sys.Dynamic})
		}
		s.system, _ = json.Marshal(map[string]any{"role": "system", "content": parts})
	} else {
		text := sys.Static
		if sys.Dynamic != "" {
			text += "\n\n" + sys.Dynamic
		}
		s.system, _ = json.Marshal(map[string]any{"role": "system", "content": text})
	}
	ts := append([]Tool(nil), tools...)
	sort.Slice(ts, func(i, j int) bool { return ts[i].Name < ts[j].Name })
	for _, t := range ts {
		s.tools = append(s.tools, map[string]any{"type": "function", "function": map[string]any{"name": t.Name, "description": t.Description, "parameters": t.Schema}})
	}
	return s
}

func (s *oaiSession) add(m any) {
	b, _ := json.Marshal(m)
	s.size += len(b)
	s.messages = append(s.messages, b)
}

func (s *oaiSession) User(text string) { s.add(map[string]any{"role": "user", "content": text}) }

func (s *oaiSession) Results(rs []ToolResult) {
	for _, r := range rs {
		c := r.Content
		if r.IsError {
			c = "Error: " + c
		}
		s.add(map[string]any{"role": "tool", "tool_call_id": r.ID, "content": c})
	}
}

func (s *oaiSession) Size() int { return s.size }

func (s *oaiSession) body() []byte {
	c := s.p.c
	msgs := append([]json.RawMessage{s.system}, s.messages...)
	req := map[string]any{
		"model":          c.Model,
		"messages":       msgs,
		"stream":         true,
		"stream_options": map[string]any{"include_usage": true},
		"max_tokens":     c.MaxTokens,
	}
	if len(s.tools) > 0 {
		req["tools"] = s.tools
	}
	if c.Kind == KindOpenRouter {
		effort := c.Effort
		if effort == "" && strings.HasPrefix(c.Model, "anthropic/") {
			effort = DefaultEffort
		}
		if effort != "" {
			req["reasoning"] = map[string]any{"effort": effort}
		}
	}
	b, _ := json.Marshal(req)
	return b
}

type oaiChunk struct {
	Choices []struct {
		Delta struct {
			Content          *string          `json:"content"`
			Reasoning        *string          `json:"reasoning"`
			ReasoningDetails []map[string]any `json:"reasoning_details"`
			ToolCalls        []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		FinishReason *string `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens        int `json:"prompt_tokens"`
		CompletionTokens    int `json:"completion_tokens"`
		PromptTokensDetails struct {
			CachedTokens int `json:"cached_tokens"`
			// OpenRouter: tokens written to the cache
			CacheWriteTokens int `json:"cache_write_tokens"`
		} `json:"prompt_tokens_details"`
		Cost *float64 `json:"cost"`
	} `json:"usage"`
	Error any `json:"error"`
}

func (s *oaiSession) Step(ctx context.Context, emit func(Delta)) (Step, error) {
	ctx, g := idleGuard(ctx, IdleTimeout)
	defer g.stop()
	resp, err := s.p.do(ctx, http.MethodPost, "/chat/completions", s.body())
	if err != nil {
		if g.fired() {
			return Step{}, &Error{Code: CodeTimeout, Msg: "the provider did not answer in time"}
		}
		return Step{}, err
	}
	defer resp.Body.Close()
	g.kick()
	rd := newSSEReader(resp.Body)
	var (
		text      strings.Builder
		calls     []oaiToolCall
		reasoning []map[string]any
		finish    string
		step      Step
		streamed  bool
		thinking  bool
	)
	for {
		data, err := rd.next()
		if err == io.EOF {
			break
		}
		if err != nil {
			if g.fired() {
				return Step{}, &Error{Code: CodeTimeout, Msg: "the provider stopped answering", Streamed: streamed}
			}
			e := netError(err)
			e.Streamed = streamed
			return Step{}, e
		}
		g.kick()
		if strings.TrimSpace(data) == "[DONE]" {
			break
		}
		var ch oaiChunk
		if json.Unmarshal([]byte(data), &ch) != nil {
			continue
		}
		if ch.Error != nil {
			msg := fmt.Sprint(ch.Error)
			if m, ok := ch.Error.(map[string]any); ok {
				if mm, ok := m["message"].(string); ok {
					msg = mm
				}
			}
			return Step{}, &Error{Code: CodeProvider, Msg: Redact(msg, s.p.c.Key), Streamed: streamed}
		}
		streamed = true
		if ch.Usage != nil {
			u := ch.Usage
			step.Usage = Usage{Input: u.PromptTokens - u.PromptTokensDetails.CachedTokens - u.PromptTokensDetails.CacheWriteTokens, Output: u.CompletionTokens, CacheRead: u.PromptTokensDetails.CachedTokens, CacheWrite: u.PromptTokensDetails.CacheWriteTokens, Cost: u.Cost}
			if step.Usage.Input < 0 {
				step.Usage.Input = 0
			}
		}
		for _, c := range ch.Choices {
			d := c.Delta
			if d.Content != nil && *d.Content != "" {
				text.WriteString(*d.Content)
				if emit != nil {
					emit(Delta{Text: *d.Content})
				}
			}
			if (d.Reasoning != nil && *d.Reasoning != "") || len(d.ReasoningDetails) > 0 {
				if !thinking && emit != nil {
					emit(Delta{Thinking: true})
				}
				thinking = true
			}
			reasoning = mergeReasoning(reasoning, d.ReasoningDetails)
			for _, tc := range d.ToolCalls {
				for len(calls) <= tc.Index {
					calls = append(calls, oaiToolCall{Type: "function"})
				}
				cl := &calls[tc.Index]
				if tc.ID != "" {
					cl.ID = tc.ID
				}
				if tc.Function.Name != "" {
					cl.Function.Name += tc.Function.Name
					if emit != nil {
						emit(Delta{Tool: cl.Function.Name})
					}
				}
				cl.Function.Arguments += tc.Function.Arguments
			}
			if c.FinishReason != nil && *c.FinishReason != "" {
				finish = *c.FinishReason
			}
		}
	}
	if !streamed {
		return Step{}, &Error{Code: CodeEmpty, Msg: "the model answered nothing"}
	}
	step.Text = text.String()
	msg := map[string]any{"role": "assistant", "content": step.Text}
	if len(calls) > 0 {
		for i := range calls {
			if calls[i].ID == "" {
				calls[i].ID = fmt.Sprintf("call_%d", i)
			}
			args := calls[i].Function.Arguments
			if strings.TrimSpace(args) == "" {
				args = "{}"
			}
			calls[i].Function.Arguments = args
			step.Calls = append(step.Calls, ToolCall{ID: calls[i].ID, Name: calls[i].Function.Name, Input: rawOrString(args)})
		}
		msg["tool_calls"] = calls
	}
	if len(reasoning) > 0 {
		msg["reasoning_details"] = reasoning
	}
	switch {
	case len(step.Calls) > 0:
		step.Stop = StopTools
	case finish == "length":
		step.Stop = StopMaxTokens
	case finish == "content_filter":
		step.Stop = StopRefusal
	default:
		step.Stop = StopEnd
	}
	if step.Stop == StopEnd && step.Text == "" {
		return step, &Error{Code: CodeEmpty, Msg: "the model answered nothing", Streamed: true}
	}
	s.add(msg)
	return step, nil
}

// rawOrString keeps valid JSON arguments as they are and wraps anything else as a string, so
// the tool reports the bad input instead of the session failing.
func rawOrString(s string) json.RawMessage {
	if json.Valid([]byte(s)) {
		return json.RawMessage(s)
	}
	b, _ := json.Marshal(s)
	return b
}

// mergeReasoning collects OpenRouter's reasoning details, which come in pieces by index: the
// string fields of the same index are joined. They are sent back with the answer (Anthropic's
// models through OpenRouter need their reasoning replayed with tool calls).
func mergeReasoning(all []map[string]any, parts []map[string]any) []map[string]any {
	for _, p := range parts {
		idx := -1
		if f, ok := p["index"].(float64); ok {
			idx = int(f)
		}
		var cur map[string]any
		for _, a := range all {
			if f, ok := a["index"].(float64); ok && int(f) == idx && idx >= 0 {
				cur = a
				break
			}
		}
		if cur == nil {
			cp := map[string]any{}
			for k, v := range p {
				cp[k] = v
			}
			all = append(all, cp)
			continue
		}
		for k, v := range p {
			if sv, ok := v.(string); ok {
				if old, ok := cur[k].(string); ok && k != "type" && k != "format" && k != "id" {
					cur[k] = old + sv
					continue
				}
			}
			if _, ok := cur[k]; !ok {
				cur[k] = v
			}
		}
	}
	return all
}
