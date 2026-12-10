// Package llm is the assistant's provider layer: one small interface over the language models a
// user can set up - Anthropic's Messages API (through Anthropic's own Go SDK) and every server
// that speaks the OpenAI chat-completions format (OpenRouter, Ollama, LM Studio, vLLM and hosted
// ones). It knows nothing of Logic: a session takes a system prompt and tools, and steps through a
// conversation, streaming what the model writes.
//
// A session keeps the provider's own message list, verbatim and append-only: what a model
// answered is sent back exactly as it came (current Claude models bind their thinking to the
// turn and refuse an edited history), and nothing is trimmed or rewritten. A conversation ends at
// its budget and a new one starts.
package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Kinds of provider.
const (
	KindAnthropic  = "anthropic"
	KindOpenRouter = "openrouter"
	// KindOpenAI is any server that speaks OpenAI's chat completions: Ollama, LM Studio, vLLM
	// and hosted ones.
	KindOpenAI = "openai-compatible"
)

// Kinds lists the kinds of provider, in the order the page offers them.
var Kinds = []string{KindAnthropic, KindOpenRouter, KindOpenAI}

// DefaultBase answers a kind's base URL ("" for openai-compatible: the user's).
func DefaultBase(kind string) string {
	switch kind {
	case KindAnthropic:
		return "https://api.anthropic.com"
	case KindOpenRouter:
		return "https://openrouter.ai/api/v1"
	}
	return ""
}

// DefaultModel answers a kind's model when the user picked none: Claude Opus 5.5 for Anthropic
// (decided 2026-12-10), the same through OpenRouter; none for a server of the user's.
func DefaultModel(kind string) string {
	switch kind {
	case KindAnthropic:
		return "claude-opus-5-5"
	case KindOpenRouter:
		return "anthropic/claude-opus-5.5"
	}
	return ""
}

// Efforts are the depths a Claude model is asked to think at; DefaultEffort is the one used when
// none is set (sent explicitly: the models' own defaults differ).
var Efforts = []string{"low", "medium", "high", "xhigh", "max"}

// DefaultEffort is the effort when none is set.
const DefaultEffort = "medium"

// Config is one provider as the session needs it.
type Config struct {
	Kind    string
	BaseURL string
	Key     string
	Model   string
	// Effort is low…max (Anthropic, and Anthropic models through OpenRouter); "" is the default.
	Effort string
	// MaxTokens bounds one answer (thinking counts against it); 0: 32000.
	MaxTokens int
	// UserAgent is sent with every request.
	UserAgent string
	// HTTP replaces the client (tests); nil: a client with the package's timeouts.
	HTTP *http.Client
}

// Tool is a function the model may call.
type Tool struct {
	Name        string
	Description string
	// Schema is the JSON schema of the input: an object with properties.
	Schema map[string]any
}

// System is the system prompt: Static is the same for every conversation (cached at the
// provider), Dynamic is this conversation's (the installation, the user's instructions).
type System struct {
	Static  string
	Dynamic string
}

// ToolCall is a call the model asked for.
type ToolCall struct {
	ID    string
	Name  string
	Input json.RawMessage
}

// ToolResult answers a call.
type ToolResult struct {
	ID      string
	Content string
	IsError bool
}

// Stop says why an answer ended.
type Stop string

// The reasons.
const (
	StopEnd       Stop = "end"
	StopTools     Stop = "tools"
	StopMaxTokens Stop = "max-tokens"
	StopRefusal   Stop = "refusal"
	// StopPause: the provider paused a long turn; the same request goes on (Anthropic).
	StopPause Stop = "pause"
)

// Usage is what one answer cost in tokens, and in money where the provider says (OpenRouter).
type Usage struct {
	Input      int `json:"input"`
	Output     int `json:"output"`
	CacheRead  int `json:"cache_read"`
	CacheWrite int `json:"cache_write"`
	// Cost in US dollars as the provider reported it; nil when it did not.
	Cost *float64 `json:"cost,omitempty"`
}

// Add sums two usages; a cost is summed only while both have one.
func (u Usage) Add(o Usage) Usage {
	r := Usage{Input: u.Input + o.Input, Output: u.Output + o.Output, CacheRead: u.CacheRead + o.CacheRead, CacheWrite: u.CacheWrite + o.CacheWrite}
	if u.Cost != nil && o.Cost != nil {
		c := *u.Cost + *o.Cost
		r.Cost = &c
	}
	return r
}

// Tokens is every token of the usage.
func (u Usage) Tokens() int { return u.Input + u.Output + u.CacheRead + u.CacheWrite }

// Step is one answer of the model.
type Step struct {
	// Text is the answer's text, every text block joined.
	Text  string
	Calls []ToolCall
	Stop  Stop
	Usage Usage
	// Refusal is the provider's explanation when Stop is StopRefusal.
	Refusal string
}

// Delta is a piece of the answer while it streams.
type Delta struct {
	Text string
	// Thinking says the model is thinking (no text: the reasoning is not shown).
	Thinking bool
	// Tool names a call that is being written.
	Tool string
}

// Session is one conversation with a provider.
type Session interface {
	// User appends the person's message.
	User(text string)
	// Results appends the answers to the calls of the last step (all of them in one message).
	Results(rs []ToolResult)
	// Step sends the conversation and appends the answer, verbatim; emit gets the pieces as they
	// stream. On an error nothing is appended.
	Step(ctx context.Context, emit func(Delta)) (Step, error)
	// Size is the transcript's length in bytes (what the next request carries besides the
	// system prompt and the tools).
	Size() int
}

// Model is a model a provider offers.
type Model struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	// Context is the model's window in tokens (0: unknown).
	Context int `json:"context,omitempty"`
	// Price per million tokens in US dollars where the provider's list says (OpenRouter).
	PriceIn  *float64 `json:"price_in,omitempty"`
	PriceOut *float64 `json:"price_out,omitempty"`
}

// Provider is a configured provider.
type Provider interface {
	NewSession(sys System, tools []Tool) Session
	Models(ctx context.Context) ([]Model, error)
}

// New makes the provider of a configuration.
func New(c Config) (Provider, error) {
	if err := CheckBase(c.Kind, c.BaseURL, c.Key != ""); err != nil {
		return nil, err
	}
	if c.BaseURL == "" {
		c.BaseURL = DefaultBase(c.Kind)
	}
	if c.Model == "" {
		c.Model = DefaultModel(c.Kind)
	}
	if c.MaxTokens <= 0 {
		c.MaxTokens = 32000
	}
	if c.HTTP == nil {
		c.HTTP = NewHTTPClient()
	}
	switch c.Kind {
	case KindAnthropic:
		return newAnthropic(c), nil
	case KindOpenRouter, KindOpenAI:
		return newOpenAI(c), nil
	}
	return nil, &Error{Code: CodeConfig, Msg: fmt.Sprintf("unknown kind of provider %q", c.Kind)}
}

// Error codes: what went wrong, for the page to say in plain words.
const (
	CodeConfig   = "config"   // the settings cannot work (no model, a bad address)
	CodeNetwork  = "network"  // no connection: DNS, refused, a timeout, TLS
	CodeAuth     = "auth"     // the key was refused (401/403)
	CodeRate     = "rate"     // too many requests or overloaded (429/529), after the retry
	CodeModel    = "model"    // the model is unknown or cannot do this (404, no tool support)
	CodeRequest  = "request"  // the provider refused the request (400, 413)
	CodeProvider = "provider" // the provider failed (5xx) or answered something unreadable
	CodeClock    = "clock"    // the certificate is not valid at the system's time
	CodeStopped  = "stopped"  // the turn was stopped
	CodeTimeout  = "timeout"  // the provider stopped answering
	CodeEmpty    = "empty"    // the model answered nothing
	CodeBudget   = "budget"   // a limit of the settings was reached
	CodeRedirect = "redirect" // the provider sent the request to another host
	CodeNoTools  = "no-tools" // the model does not support tools
	CodeRefusal  = "refusal"  // the model declined to answer
)

// Error is a provider's failure with a code.
type Error struct {
	Code string
	// Status is the HTTP status (0: none).
	Status int
	Msg    string
	// Streamed says part of the answer had arrived (no retry then).
	Streamed bool
}

func (e *Error) Error() string { return e.Msg }

// CodeOf answers an error's code ("" for nil, provider for an error of another kind).
func CodeOf(err error) string {
	if err == nil {
		return ""
	}
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	if errors.Is(err, context.Canceled) {
		return CodeStopped
	}
	return CodeProvider
}

// codeOfStatus maps an HTTP status to a code.
func codeOfStatus(status int) string {
	switch {
	case status == 401 || status == 403:
		return CodeAuth
	case status == 429 || status == 529 || status == 503:
		return CodeRate
	case status == 404:
		return CodeModel
	case status >= 400 && status < 500:
		return CodeRequest
	}
	return CodeProvider
}

// netError turns a transport error into an Error.
func netError(err error) *Error {
	if err == nil {
		return nil
	}
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	if errors.Is(err, context.Canceled) {
		return &Error{Code: CodeStopped, Msg: "stopped"}
	}
	msg := err.Error()
	switch {
	case errors.Is(err, errRedirect):
		return &Error{Code: CodeRedirect, Msg: "the provider redirected the request to another host; it was not followed"}
	case strings.Contains(msg, "certificate has expired or is not yet valid"):
		return &Error{Code: CodeClock, Msg: "the provider's certificate is not valid at the system's time: is the system's clock right? (" + msg + ")"}
	case errors.Is(err, context.DeadlineExceeded) || isTimeout(err):
		return &Error{Code: CodeTimeout, Msg: "the provider did not answer in time"}
	}
	return &Error{Code: CodeNetwork, Msg: msg}
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// The timeouts: connecting, the first byte of an answer, the silence between two pieces of a
// stream (local models think long).
var (
	ConnectTimeout   = 10 * time.Second
	FirstByteTimeout = 60 * time.Second
	IdleTimeout      = 90 * time.Second
)

var errRedirect = errors.New("redirect to another host")

// NewHTTPClient is the client of the providers: the timeouts above, and a redirect followed only
// on the same host (a key is never sent anywhere else).
func NewHTTPClient() *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.DialContext = (&net.Dialer{Timeout: ConnectTimeout, KeepAlive: 30 * time.Second}).DialContext
	tr.TLSHandshakeTimeout = ConnectTimeout
	tr.ResponseHeaderTimeout = FirstByteTimeout
	tr.IdleConnTimeout = 60 * time.Second
	return &http.Client{
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 || req.URL.Host != via[0].URL.Host || req.URL.Scheme != via[0].URL.Scheme {
				return errRedirect
			}
			return nil
		},
	}
}

// CheckBase says whether a base URL may be used: https anywhere; plain http only to the system
// itself or a machine of the local network (an Ollama on the LAN). withKey makes no difference
// to the answer - the page warns about a key on plain http.
func CheckBase(kind, base string, withKey bool) error {
	if base == "" {
		if DefaultBase(kind) == "" {
			return &Error{Code: CodeConfig, Msg: "the provider needs an address"}
		}
		return nil
	}
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return &Error{Code: CodeConfig, Msg: fmt.Sprintf("%q is not an address such as https://host/v1", base)}
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		if Local(u.Hostname()) {
			return nil
		}
		return &Error{Code: CodeConfig, Msg: "plain http only to a machine of the local network; use https"}
	}
	return &Error{Code: CodeConfig, Msg: fmt.Sprintf("%q is not an http(s) address", base)}
}

// Local says whether a host is the system itself or a machine of the local network: a loopback
// or private address, or a name without a dot or in a local domain.
func Local(host string) bool {
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
	}
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	if h == "localhost" || !strings.Contains(h, ".") {
		return true
	}
	for _, d := range []string{".local", ".lan", ".home.arpa", ".internal", ".localdomain", ".fritz.box"} {
		if strings.HasSuffix(h, d) {
			return true
		}
	}
	return false
}

// Redact removes a key from a text (an error message that echoes a request).
func Redact(text, key string) string {
	if key == "" || len(key) < 6 {
		return text
	}
	return strings.ReplaceAll(text, key, "[key]")
}
