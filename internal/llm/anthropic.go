package llm

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// The Anthropic adapter: the Messages API through Anthropic's own Go SDK (decided 2026-12-10,
// whatever its size: the wire format moves, and hand-rolled ones broke in she). The request is
// built for current Claude models: no sampling parameters, no forced tool choice, thinking left
// to the model (adaptive; it cannot be switched off on Opus 5.5) and its depth set through the
// effort, sent explicitly. Thinking blocks come back in the answer and are replayed unchanged.
// Caching: one breakpoint after the static system block (the same for every conversation) and
// the automatic one at the end of the conversation.

type anthropicProvider struct {
	c      Config
	client anthropic.Client
}

func newAnthropic(c Config) *anthropicProvider {
	opts := []option.RequestOption{
		option.WithAPIKey(c.Key),
		option.WithBaseURL(strings.TrimRight(c.BaseURL, "/") + "/"),
		option.WithHTTPClient(c.HTTP),
		// one retry on a connection failure, 429 or 529 before anything was streamed (the SDK
		// honours retry-after)
		option.WithMaxRetries(1),
	}
	if c.UserAgent != "" {
		opts = append(opts, option.WithHeader("User-Agent", c.UserAgent))
	}
	return &anthropicProvider{c: c, client: anthropic.NewClient(opts...)}
}

func (p *anthropicProvider) Models(ctx context.Context) ([]Model, error) {
	var out []Model
	it := p.client.Models.ListAutoPaging(ctx, anthropic.ModelListParams{})
	for it.Next() {
		m := it.Current()
		out = append(out, Model{ID: m.ID, Name: m.DisplayName, Context: int(m.MaxInputTokens)})
		if len(out) >= 500 {
			break
		}
	}
	if err := it.Err(); err != nil {
		return nil, p.err(err, false)
	}
	return out, nil
}

// effortModel matches the Claude models that take an effort: Opus 4.5 and later, and every model
// of the generations from 5 on.
var effortModel = regexp.MustCompile(`^claude-((opus-4-[5-9])|((opus|sonnet|haiku|fable|mythos)-([5-9]|[1-9][0-9])))`)

// supportsEffort says whether a model takes output_config.effort.
func supportsEffort(model string) bool { return effortModel.MatchString(model) }

func (p *anthropicProvider) NewSession(sys System, tools []Tool) Session {
	s := &anthropicSession{p: p}
	s.system = []anthropic.TextBlockParam{{Text: sys.Static, CacheControl: anthropic.NewCacheControlEphemeralParam()}}
	if sys.Dynamic != "" {
		s.system = append(s.system, anthropic.TextBlockParam{Text: sys.Dynamic})
	}
	// sorted, so the tools render the same bytes in every request (the cache's prefix)
	ts := append([]Tool(nil), tools...)
	sort.Slice(ts, func(i, j int) bool { return ts[i].Name < ts[j].Name })
	for _, t := range ts {
		tp := anthropic.ToolParam{
			Name:        t.Name,
			Description: anthropic.String(t.Description),
			InputSchema: schemaParam(t.Schema),
		}
		s.tools = append(s.tools, anthropic.ToolUnionParam{OfTool: &tp})
	}
	return s
}

// schemaParam turns a JSON schema into the SDK's input schema.
func schemaParam(schema map[string]any) anthropic.ToolInputSchemaParam {
	sp := anthropic.ToolInputSchemaParam{Properties: schema["properties"], ExtraFields: map[string]any{}}
	if req, ok := schema["required"].([]string); ok {
		sp.Required = req
	}
	for k, v := range schema {
		if k != "properties" && k != "required" && k != "type" {
			sp.ExtraFields[k] = v
		}
	}
	return sp
}

type anthropicSession struct {
	p        *anthropicProvider
	system   []anthropic.TextBlockParam
	tools    []anthropic.ToolUnionParam
	messages []anthropic.MessageParam
	size     int
}

func (s *anthropicSession) add(m anthropic.MessageParam) {
	if b, err := json.Marshal(m); err == nil {
		s.size += len(b)
	}
	s.messages = append(s.messages, m)
}

func (s *anthropicSession) User(text string) {
	s.add(anthropic.NewUserMessage(anthropic.NewTextBlock(text)))
}

func (s *anthropicSession) Results(rs []ToolResult) {
	if len(rs) == 0 {
		return
	}
	blocks := make([]anthropic.ContentBlockParamUnion, 0, len(rs))
	for _, r := range rs {
		blocks = append(blocks, anthropic.NewToolResultBlock(r.ID, r.Content, r.IsError))
	}
	s.add(anthropic.NewUserMessage(blocks...))
}

func (s *anthropicSession) Size() int { return s.size }

func (s *anthropicSession) params() anthropic.MessageNewParams {
	c := s.p.c
	params := anthropic.MessageNewParams{
		Model:        anthropic.Model(c.Model),
		MaxTokens:    int64(c.MaxTokens),
		System:       s.system,
		Tools:        s.tools,
		Messages:     s.messages,
		CacheControl: anthropic.NewCacheControlEphemeralParam(),
	}
	if supportsEffort(c.Model) {
		effort := c.Effort
		if effort == "" {
			effort = DefaultEffort
		}
		params.OutputConfig = anthropic.OutputConfigParam{Effort: anthropic.OutputConfigEffort(effort)}
	}
	return params
}

func (s *anthropicSession) Step(ctx context.Context, emit func(Delta)) (Step, error) {
	ctx, guard := idleGuard(ctx, IdleTimeout)
	defer guard.stop()
	stream := s.p.client.Messages.NewStreaming(ctx, s.params())
	defer stream.Close()
	msg := anthropic.Message{}
	streamed := false
	for stream.Next() {
		guard.kick()
		ev := stream.Current()
		if err := msg.Accumulate(ev); err != nil {
			return Step{}, &Error{Code: CodeProvider, Msg: "the provider's answer could not be read: " + err.Error(), Streamed: true}
		}
		streamed = true
		if emit == nil {
			continue
		}
		switch e := ev.AsAny().(type) {
		case anthropic.ContentBlockStartEvent:
			switch e.ContentBlock.Type {
			case "thinking", "redacted_thinking":
				emit(Delta{Thinking: true})
			case "tool_use":
				emit(Delta{Tool: e.ContentBlock.Name})
			}
		case anthropic.ContentBlockDeltaEvent:
			if t, ok := e.Delta.AsAny().(anthropic.TextDelta); ok && t.Text != "" {
				emit(Delta{Text: t.Text})
			}
		}
	}
	if err := stream.Err(); err != nil {
		if guard.fired() {
			return Step{}, &Error{Code: CodeTimeout, Msg: "the provider stopped answering", Streamed: streamed}
		}
		return Step{}, s.p.err(err, streamed)
	}
	step := Step{Usage: Usage{
		Input:      int(msg.Usage.InputTokens),
		Output:     int(msg.Usage.OutputTokens),
		CacheRead:  int(msg.Usage.CacheReadInputTokens),
		CacheWrite: int(msg.Usage.CacheCreationInputTokens),
	}}
	var text []string
	for _, b := range msg.Content {
		switch v := b.AsAny().(type) {
		case anthropic.TextBlock:
			text = append(text, v.Text)
		case anthropic.ToolUseBlock:
			in := json.RawMessage(v.JSON.Input.Raw())
			if len(in) == 0 {
				in = json.RawMessage("{}")
			}
			step.Calls = append(step.Calls, ToolCall{ID: v.ID, Name: v.Name, Input: in})
		}
	}
	step.Text = strings.Join(text, "")
	switch msg.StopReason {
	case anthropic.StopReasonToolUse:
		step.Stop = StopTools
	case anthropic.StopReasonMaxTokens:
		step.Stop = StopMaxTokens
	case anthropic.StopReasonRefusal:
		step.Stop = StopRefusal
		step.Refusal = msg.StopDetails.Explanation
	case anthropic.StopReasonPauseTurn:
		step.Stop = StopPause
	default:
		step.Stop = StopEnd
	}
	if len(step.Calls) > 0 && step.Stop == StopEnd {
		step.Stop = StopTools
	}
	if step.Stop == StopEnd && step.Text == "" && len(msg.Content) == 0 {
		return step, &Error{Code: CodeEmpty, Msg: "the model answered nothing"}
	}
	// verbatim: the answer goes back exactly as it came, thinking blocks and all
	s.add(msg.ToParam())
	return step, nil
}

// err turns the SDK's error into an Error.
func (p *anthropicProvider) err(err error, streamed bool) error {
	var apiErr *anthropic.Error
	if errors.As(err, &apiErr) {
		msg := Redact(apiMessage(apiErr), p.c.Key)
		return &Error{Code: codeOfStatus(apiErr.StatusCode), Status: apiErr.StatusCode, Msg: msg, Streamed: streamed}
	}
	e := netError(err)
	e.Msg = Redact(e.Msg, p.c.Key)
	e.Streamed = streamed
	return e
}

// apiMessage is the provider's own message of an error answer, without the request line the
// SDK puts before it.
func apiMessage(e *anthropic.Error) string {
	var body struct {
		Error struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal([]byte(e.RawJSON()), &body) == nil && body.Error.Message != "" {
		return body.Error.Message
	}
	return e.Error()
}
