// Package assistant is Logic's AI assistant: conversations with a language model that reads the
// programs, variables, runs and devices through tools, explains and analyses them, and proposes
// changes a person applies. The loop runs here in the daemon, not in the browser: the API key
// never reaches a page, the tools are calls into the service, an Ollama on the LAN is reachable,
// and a turn survives a reload.
//
// Nothing here writes the tree, the state or the history: the tools read, and a proposal is a
// draft in memory until a person applies it through the page's ordinary save. Conversations live
// in memory (at most MaxConversations, gone at a restart); the page keeps a readable copy.
package assistant

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/openccu-lite/lite-addon-logic/internal/llm"
)

// Bounds.
var (
	// MaxConversations are kept at once; a new one drops the oldest idle one.
	MaxConversations = 4
	// MaxRounds of tool calls in one turn; then the model is asked for its answer.
	MaxRounds = 12
	// MaxTurn is how long one turn may take.
	MaxTurn = 10 * time.Minute
	// IdleDrop is when a conversation nobody used is dropped.
	IdleDrop = time.Hour
	// MaxTranscript bounds a conversation's transcript in bytes (about 150 000 tokens of
	// context); then a new conversation has to start.
	MaxTranscript = 600 << 10
	// MaxContextTokens is the context a conversation may reach (the meter's full mark).
	MaxContextTokens = 150000
	// MaxMessage bounds a message of the person.
	MaxMessage = 8000
	// MaxEvents bounds a conversation's event list.
	MaxEvents = 50000
)

// Options configure the assistant.
type Options struct {
	Settings *Settings
	Backend  Backend
	// Notes are the memory notes (nil: none).
	Notes *Notes
	// Applier checks and applies proposals (nil: proposals are off); when it is a LinkApplier
	// too, link proposals are on.
	Applier Applier
	// Links answers the link tools (nil: no link tools).
	Links LinkReader
	// UserAgent is sent to the providers.
	UserAgent string
	// Now is the time (time.Now when nil).
	Now func() time.Time
	// NewProvider makes a provider (llm.New when nil).
	NewProvider func(llm.Config) (llm.Provider, error)
	// Installation answers the few lines about this system for the prompt (counts rounded).
	Installation func() string
	Log          func(format string, args ...any)
}

// Assistant holds the conversations.
type Assistant struct {
	o     Options
	reads map[string]*tool
	mu    sync.Mutex
	convs map[string]*Conversation
	// the tokens used today (local time), for the daily limit; counted since the start. They
	// have a lock of their own, taken last: a conversation's view reads them with the
	// conversation locked, and mu is held while the conversations are locked one by one, so
	// mu here would be taken in both orders (B-37: the daemon stood still).
	dayMu     sync.Mutex
	day       string
	dayTokens int
}

// New makes the assistant.
func New(o Options) *Assistant {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.NewProvider == nil {
		o.NewProvider = llm.New
	}
	return &Assistant{o: o, reads: tools(), convs: map[string]*Conversation{}}
}

func (a *Assistant) logf(format string, args ...any) {
	if a.o.Log != nil {
		a.o.Log(format, args...)
	}
}

// Settings answers the settings.
func (a *Assistant) Settings() *Settings { return a.o.Settings }

// Error is a refusal with a code for the page.
type Error struct {
	Code string
	Msg  string
}

func (e *Error) Error() string { return e.Msg }

// The codes.
const (
	CodeNotReady = "not-ready" // no provider is set up
	CodeNotFound = "not-found"
	CodeBusy     = "busy"    // a turn is running
	CodeInvalid  = "invalid" // the message is empty or too long
	CodeFull     = "full"    // the conversation reached its budget
	CodeLimit    = "limit"   // the daily limit is reached
	CodeState    = "state"   // a proposal is not in the state the action needs
)

// Event is one step of a conversation as the page reads it, numbered.
type Event struct {
	Seq  int       `json:"seq"`
	Type string    `json:"type"`
	Time time.Time `json:"time"`
	// Text: the person's message (user), a piece of the answer (text), a state's detail.
	Text string `json:"text,omitempty"`
	// State: thinking, calling, tools, done, stopped, error (state).
	State string `json:"state,omitempty"`
	// Tool: a call (tool): its id, name, what it asked, ok, how long.
	Tool *ToolEvent `json:"tool,omitempty"`
	// Usage after an answer (usage).
	Usage *UsageEvent `json:"usage,omitempty"`
	// Code of an error (error): llm's codes and the assistant's.
	Code string `json:"code,omitempty"`
	// Context is what the person was looking at (user).
	Context *Context `json:"context,omitempty"`
	// Proposal is a draft the model proposed (proposal).
	Proposal *DraftView `json:"proposal,omitempty"`
	// Note is a memory note written or forgotten (note).
	Note *NoteEvent `json:"note,omitempty"`
}

// ToolEvent is a tool call.
type ToolEvent struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Desc string `json:"desc,omitempty"`
	// Done: the call is answered; Failed: with an error.
	Done   bool `json:"done"`
	Failed bool `json:"failed,omitempty"`
	MS     int  `json:"ms,omitempty"`
}

// UsageEvent is the usage of one answer and of the conversation so far.
type UsageEvent struct {
	Step  llm.Usage `json:"step"`
	Total llm.Usage `json:"total"`
	// Cost of the conversation so far in US dollars (nil: unknown); Approx: from the price
	// table.
	Cost   *float64 `json:"cost,omitempty"`
	Approx bool     `json:"approx,omitempty"`
	// Context is the context the last request carried, in tokens; Budget its full mark.
	Context int `json:"context"`
	Budget  int `json:"budget"`
	// Today is the tokens used today; Limit the daily limit (0: none).
	Today int `json:"today"`
	Limit int `json:"limit,omitempty"`
}

// Context is what the person is looking at when they write.
type Context struct {
	// Program is the program that is open; Run a run of the trace the person asked about.
	Program string `json:"program,omitempty"`
	Run     uint64 `json:"run,omitempty"`
	// Draft is the editor's unsaved YAML of the open program ("ask in the editor").
	Draft string `json:"draft,omitempty"`
	// Problem is a problem line the person asked about.
	Problem string `json:"problem,omitempty"`
	// Lang is the page's language.
	Lang string `json:"lang,omitempty"`
}

// ProviderInfo is the provider a conversation talks to.
type ProviderInfo struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Kind  string `json:"kind"`
	Model string `json:"model"`
}

// Conversation is one conversation.
type Conversation struct {
	ID       string
	Title    string
	User     string
	Created  time.Time
	provider ProviderConfig
	session  llm.Session
	tools    map[string]*tool
	lang     string

	mu        sync.Mutex
	events    []Event
	seq       int
	wake      chan struct{}
	running   bool
	cancel    context.CancelFunc
	last      time.Time
	usage     llm.Usage
	cost      float64
	costKnown bool
	approx    bool
	context   int
	full      bool
	// AutoApply applies proposals without asking (per conversation, off by default).
	autoApply bool
	// read are the keys the conversation read (a proposal for a change must have read its
	// program first); data says it read text others may have written
	read map[string]bool
	data bool
	// drafts are the proposals; notices what the person did with them since the last message
	drafts    []*DraftView
	nextDraft int
	notices   []string
}

// View is a conversation as the page lists it.
type View struct {
	ID        string       `json:"id"`
	Title     string       `json:"title"`
	Provider  ProviderInfo `json:"provider"`
	Created   time.Time    `json:"created"`
	Last      time.Time    `json:"last"`
	Running   bool         `json:"running"`
	AutoApply bool         `json:"auto_apply"`
	Full      bool         `json:"full"`
	Seq       int          `json:"seq"`
	Usage     UsageEvent   `json:"usage"`
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Create starts a conversation with a provider ("" the default).
func (a *Assistant) Create(user, providerID, lang string) (*Conversation, error) {
	s := a.o.Settings
	p, ok := s.Provider(providerID)
	if !ok || !usable(p) {
		return nil, &Error{CodeNotReady, "no provider is set up: Settings → Assistant"}
	}
	cfg := LLMConfig(p, a.o.UserAgent)
	prov, err := a.o.NewProvider(cfg)
	if err != nil {
		return nil, &Error{CodeNotReady, err.Error()}
	}
	if lang != "de" {
		lang = "en"
	}
	all := a.toolSet()
	c := &Conversation{ID: newID(), User: user, Created: a.o.Now(), provider: p, tools: all, lang: lang, wake: make(chan struct{}), read: map[string]bool{}}
	c.last = c.Created
	c.session = prov.NewSession(a.system(lang), toolDefs(all))
	a.mu.Lock()
	defer a.mu.Unlock()
	a.prune()
	for len(a.convs) >= MaxConversations {
		if !a.dropOldestIdle() {
			return nil, &Error{CodeBusy, fmt.Sprintf("%d conversations are running; wait until one has answered", MaxConversations)}
		}
	}
	a.convs[c.ID] = c
	return c, nil
}

// toolSet is every tool the conversations get: the read tools, and the proposal and note
// tools when those are set up.
func (a *Assistant) toolSet() map[string]*tool {
	all := map[string]*tool{}
	for k, v := range a.reads {
		all[k] = v
	}
	if a.o.Applier != nil {
		for k, v := range proposalTools() {
			all[k] = v
		}
	}
	if a.o.Links != nil {
		for k, v := range linkTools() {
			all[k] = v
		}
		if a.linkApplier() != nil {
			for k, v := range linkProposalTools() {
				all[k] = v
			}
		}
	}
	if a.o.Notes != nil && !a.o.Settings.Config().NoNotes {
		for k, v := range noteTools() {
			all[k] = v
		}
	}
	return all
}

// prune drops conversations nobody used for IdleDrop. (a.mu held)
func (a *Assistant) prune() {
	now := a.o.Now()
	for id, c := range a.convs {
		c.mu.Lock()
		idle := !c.running && now.Sub(c.last) > IdleDrop
		c.mu.Unlock()
		if idle {
			delete(a.convs, id)
		}
	}
}

// dropOldestIdle drops the conversation used longest ago that is not running. (a.mu held)
func (a *Assistant) dropOldestIdle() bool {
	var oldest *Conversation
	for _, c := range a.convs {
		c.mu.Lock()
		ok := !c.running && (oldest == nil || c.last.Before(oldest.last))
		c.mu.Unlock()
		if ok {
			oldest = c
		}
	}
	if oldest == nil {
		return false
	}
	delete(a.convs, oldest.ID)
	return true
}

// Get answers a conversation.
func (a *Assistant) Get(id string) (*Conversation, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.prune()
	c := a.convs[id]
	if c == nil {
		return nil, &Error{CodeNotFound, "the conversation is gone (the addon restarted or it was not used for an hour)"}
	}
	return c, nil
}

// List answers the conversations, newest first.
func (a *Assistant) List() []View {
	a.mu.Lock()
	a.prune()
	cs := make([]*Conversation, 0, len(a.convs))
	for _, c := range a.convs {
		cs = append(cs, c)
	}
	a.mu.Unlock()
	out := make([]View, 0, len(cs))
	for _, c := range cs {
		out = append(out, a.View(c))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created.After(out[j].Created) })
	return out
}

// Delete stops and drops a conversation.
func (a *Assistant) Delete(id string) error {
	a.mu.Lock()
	c := a.convs[id]
	delete(a.convs, id)
	a.mu.Unlock()
	if c == nil {
		return &Error{CodeNotFound, "no such conversation"}
	}
	c.Stop()
	return nil
}

// Close stops every turn.
func (a *Assistant) Close() {
	a.mu.Lock()
	cs := make([]*Conversation, 0, len(a.convs))
	for _, c := range a.convs {
		cs = append(cs, c)
	}
	a.mu.Unlock()
	for _, c := range cs {
		c.Stop()
	}
	if a.o.Notes != nil {
		a.o.Notes.Close()
	}
}

// View answers a conversation's state.
func (a *Assistant) View(c *Conversation) View {
	c.mu.Lock()
	defer c.mu.Unlock()
	return View{ID: c.ID, Title: c.Title, Provider: ProviderInfo{c.provider.ID, c.provider.Label, c.provider.Kind, modelOf(c.provider)},
		Created: c.Created, Last: c.last, Running: c.running, AutoApply: c.autoApply, Full: c.full, Seq: c.seq, Usage: a.usageLocked(c, llm.Usage{})}
}

func modelOf(p ProviderConfig) string {
	if p.Model != "" {
		return p.Model
	}
	return llm.DefaultModel(p.Kind)
}

// SetAutoApply switches "apply without asking" for a conversation.
func (c *Conversation) SetAutoApply(on bool) {
	c.mu.Lock()
	c.autoApply = on
	c.mu.Unlock()
}

// AutoApply says whether proposals are applied without asking.
func (c *Conversation) AutoApply() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.autoApply
}

// emit appends an event. (c.mu held)
func (c *Conversation) emitLocked(e Event, now time.Time) {
	c.seq++
	e.Seq = c.seq
	e.Time = now
	if len(c.events) >= MaxEvents {
		c.events = c.events[1:]
	}
	c.events = append(c.events, e)
	close(c.wake)
	c.wake = make(chan struct{})
}

func (a *Assistant) emit(c *Conversation, e Event) {
	c.mu.Lock()
	c.emitLocked(e, a.o.Now())
	c.mu.Unlock()
}

// Events answers the events after seq; wait blocks until there is one or ctx ends. running says
// a turn is under way.
func (c *Conversation) Events(ctx context.Context, after int, wait bool) (evs []Event, running bool) {
	for {
		c.mu.Lock()
		for _, e := range c.events {
			if e.Seq > after {
				evs = append(evs, e)
			}
		}
		running = c.running
		wake := c.wake
		c.mu.Unlock()
		if len(evs) > 0 || !wait || !running {
			return evs, running
		}
		select {
		case <-ctx.Done():
			return nil, running
		case <-wake:
		}
	}
}

// Stop stops the running turn, at the provider too (the request is cancelled).
func (c *Conversation) Stop() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cancel == nil {
		return false
	}
	c.cancel()
	return true
}

// usageLocked is the usage event of the conversation. (c.mu held)
func (a *Assistant) usageLocked(c *Conversation, step llm.Usage) UsageEvent {
	u := UsageEvent{Step: step, Total: c.usage, Context: c.context, Budget: MaxContextTokens, Limit: a.o.Settings.Config().DailyLimit}
	if c.costKnown {
		cost := c.cost
		u.Cost, u.Approx = &cost, c.approx
	}
	a.dayMu.Lock()
	if a.day == a.o.Now().Format("2006-01-02") {
		u.Today = a.dayTokens
	}
	a.dayMu.Unlock()
	return u
}

// spend counts tokens against the day.
func (a *Assistant) spend(n int) {
	a.dayMu.Lock()
	defer a.dayMu.Unlock()
	day := a.o.Now().Format("2006-01-02")
	if a.day != day {
		a.day, a.dayTokens = day, 0
	}
	a.dayTokens += n
}

// overLimit says the daily limit is reached.
func (a *Assistant) overLimit() bool {
	limit := a.o.Settings.Config().DailyLimit
	if limit <= 0 {
		return false
	}
	a.dayMu.Lock()
	defer a.dayMu.Unlock()
	return a.day == a.o.Now().Format("2006-01-02") && a.dayTokens >= limit
}

// Send starts a turn: the person's message, with what they are looking at. The turn runs in
// the background; its steps are the conversation's events.
func (a *Assistant) Send(c *Conversation, text string, cx Context) error {
	text = strings.TrimSpace(text)
	if text == "" || len([]rune(text)) > MaxMessage {
		return &Error{CodeInvalid, fmt.Sprintf("the message is empty or longer than %d characters", MaxMessage)}
	}
	if a.overLimit() {
		return &Error{CodeLimit, "the daily limit of tokens is reached; the assistant answers again tomorrow (Settings → Assistant)"}
	}
	c.mu.Lock()
	if c.running {
		c.mu.Unlock()
		return &Error{CodeBusy, "the assistant is still answering"}
	}
	if c.full {
		c.mu.Unlock()
		return &Error{CodeFull, "this conversation is full; start a new one"}
	}
	if cx.Lang == "de" || cx.Lang == "en" {
		c.lang = cx.Lang
	}
	if c.Title == "" {
		c.Title = title(text)
	}
	ctx, cancel := context.WithTimeout(context.Background(), MaxTurn)
	c.running, c.cancel, c.last = true, cancel, a.o.Now()
	ev := Event{Type: "user", Text: text}
	if cx.Program != "" || cx.Run != 0 || cx.Draft != "" || cx.Problem != "" {
		cc := cx
		cc.Draft = ""
		if cx.Draft != "" {
			cc.Draft = "1"
		}
		ev.Context = &cc
	}
	c.emitLocked(ev, a.o.Now())
	c.mu.Unlock()
	c.session.User(a.userMessage(c, text, cx))
	go a.run(ctx, c)
	return nil
}

// title is a conversation's title: the start of the first message.
func title(text string) string {
	t := strings.Join(strings.Fields(text), " ")
	if r := []rune(t); len(r) > 60 {
		t = string(r[:57]) + "…"
	}
	return t
}

// turn is one turn's working state for the tools.
type turn struct {
	a      *Assistant
	c      *Conversation
	values bool
	lang   string
}

func (t *turn) read(key string) {
	t.c.mu.Lock()
	t.c.read[key] = true
	t.c.data = true
	t.c.mu.Unlock()
}

func (a *Assistant) run(ctx context.Context, c *Conversation) {
	defer func() {
		c.mu.Lock()
		c.running, c.cancel, c.last = false, nil, a.o.Now()
		c.mu.Unlock()
		a.emit(c, Event{Type: "state", State: "idle"})
	}()
	c.mu.Lock()
	lang := c.lang
	c.mu.Unlock()
	t := &turn{a: a, c: c, values: !a.o.Settings.Config().NoRuntimeValues, lang: lang}
	for round := 0; ; round++ {
		if a.overLimit() {
			a.emit(c, Event{Type: "error", Code: CodeLimit, Text: "the daily limit of tokens is reached"})
			return
		}
		if c.session.Size() > MaxTranscript || c.contextTokens() > MaxContextTokens {
			c.mu.Lock()
			c.full = true
			c.mu.Unlock()
			a.emit(c, Event{Type: "error", Code: CodeFull, Text: "this conversation is full; start a new one"})
			return
		}
		a.emit(c, Event{Type: "state", State: "thinking"})
		step, err := c.session.Step(ctx, func(d llm.Delta) {
			switch {
			case d.Text != "":
				a.emit(c, Event{Type: "text", Text: d.Text})
			case d.Tool != "":
				a.emit(c, Event{Type: "state", State: "calling", Text: d.Tool})
			}
		})
		a.account(c, step.Usage)
		if err != nil {
			code := llm.CodeOf(err)
			if ctx.Err() == context.Canceled {
				a.emit(c, Event{Type: "state", State: "stopped"})
				return
			}
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				code, err = llm.CodeTimeout, errors.New("the turn took longer than allowed")
			}
			a.logf("assistant: %s: %v", code, err)
			a.emit(c, Event{Type: "error", Code: code, Text: err.Error()})
			return
		}
		switch step.Stop {
		case llm.StopPause:
			continue
		case llm.StopRefusal:
			msg := "the model declined to answer"
			if step.Refusal != "" {
				msg += ": " + step.Refusal
			}
			a.emit(c, Event{Type: "error", Code: llm.CodeRefusal, Text: msg})
			return
		case llm.StopMaxTokens:
			a.emit(c, Event{Type: "error", Code: "max-tokens", Text: "the answer was cut off at its length limit"})
			return
		case llm.StopTools:
			results := a.runTools(ctx, t, step.Calls, round >= MaxRounds)
			if ctx.Err() != nil {
				a.emit(c, Event{Type: "state", State: "stopped"})
				return
			}
			c.session.Results(results)
			continue
		}
		a.emit(c, Event{Type: "state", State: "done"})
		return
	}
}

func (c *Conversation) contextTokens() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.context
}

// account adds an answer's usage.
func (a *Assistant) account(c *Conversation, u llm.Usage) {
	if u.Tokens() == 0 {
		return
	}
	a.spend(u.Tokens())
	c.mu.Lock()
	c.usage = c.usage.Add(u)
	c.context = u.Input + u.CacheRead + u.CacheWrite + u.Output
	if cost, approx := llm.Cost(c.provider.Kind, modelOf(c.provider), u); cost != nil {
		c.cost += *cost
		c.costKnown = true
		c.approx = c.approx || approx
	}
	ev := a.usageLocked(c, u)
	c.emitLocked(Event{Type: "usage", Usage: &ev}, a.o.Now())
	c.mu.Unlock()
}

// tools runs a round's calls concurrently; last: the round limit is reached, every call is
// answered with "answer now".
func (a *Assistant) runTools(ctx context.Context, t *turn, calls []llm.ToolCall, last bool) []llm.ToolResult {
	results := make([]llm.ToolResult, len(calls))
	var wg sync.WaitGroup
	for i, call := range calls {
		desc := ""
		if tl := t.c.tools[call.Name]; tl != nil && tl.describe != nil {
			desc = describe(tl, call.Input)
		}
		a.emit(t.c, Event{Type: "tool", Tool: &ToolEvent{ID: call.ID, Name: call.Name, Desc: desc}})
		if last {
			results[i] = llm.ToolResult{ID: call.ID, Content: fmt.Sprintf("the limit of %d rounds of tool calls in one turn is reached: answer now with what you have, and say what is still open", MaxRounds), IsError: true}
			a.emit(t.c, Event{Type: "tool", Tool: &ToolEvent{ID: call.ID, Name: call.Name, Desc: desc, Done: true, Failed: true}})
			continue
		}
		wg.Add(1)
		go func(i int, call llm.ToolCall, desc string) {
			defer wg.Done()
			start := time.Now()
			out, failed := t.call(ctx, call)
			results[i] = llm.ToolResult{ID: call.ID, Content: out, IsError: failed}
			a.emit(t.c, Event{Type: "tool", Tool: &ToolEvent{ID: call.ID, Name: call.Name, Desc: desc, Done: true, Failed: failed, MS: int(time.Since(start).Milliseconds())}})
		}(i, call, desc)
	}
	wg.Wait()
	return results
}
