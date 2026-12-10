package assistant

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/openccu-lite/lite-addon-logic/internal/llm"
	"github.com/openccu-lite/lite-addon-logic/internal/store"
)

// The assistant's settings live in one file beside the tree, assistant.json, readable by the
// addon only (0600) like remote.json: outside tree/, so never in the history and never pushed to
// the remote. An API key is write-only: the page learns whether there is one, never the key.
// A separate file and not secrets.json, whose names are what webhooks put into their requests -
// a key there could be put into a webhook.

// ConfigFile is the file's name in the data directory.
const ConfigFile = "assistant.json"

// Bounds of the settings.
const (
	MaxProviders    = 8
	MaxInstructions = 2000
	MaxField        = 512
	MaxKey          = 4096
)

// ProviderConfig is one provider as the file holds it.
type ProviderConfig struct {
	ID      string `json:"id"`
	Label   string `json:"label,omitempty"`
	Kind    string `json:"kind"`
	BaseURL string `json:"base_url,omitempty"`
	Model   string `json:"model,omitempty"`
	Effort  string `json:"effort,omitempty"`
	Key     string `json:"key,omitempty"`
}

// Config is what the file holds.
type Config struct {
	Providers []ProviderConfig `json:"providers"`
	// Default is the id of the provider a new conversation uses.
	Default string `json:"default,omitempty"`
	// NoRuntimeValues switches the runtime values off (default on: decided 2026-12-10): then
	// the assistant reads definitions only - no runs, values, logs or history.
	NoRuntimeValues bool `json:"no_runtime_values,omitempty"`
	// DailyLimit is the tokens a day after which the assistant refuses until midnight (0: none).
	DailyLimit int `json:"daily_limit,omitempty"`
	// Instructions are the user's own instructions, part of every conversation.
	Instructions string `json:"instructions,omitempty"`
	// NoNotes stops the assistant from writing memory notes (default: it may).
	NoNotes bool `json:"no_notes,omitempty"`
}

// ProviderView is a provider as the page sees it: never the key.
type ProviderView struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Kind    string `json:"kind"`
	BaseURL string `json:"base_url"`
	Model   string `json:"model"`
	Effort  string `json:"effort"`
	HasKey  bool   `json:"has_key"`
	// Plain says the key goes over plain http (the page warns).
	Plain bool `json:"plain,omitempty"`
}

// ConfigView is the settings as the page sees them.
type ConfigView struct {
	Providers     []ProviderView `json:"providers"`
	Default       string         `json:"default"`
	RuntimeValues bool           `json:"runtime_values"`
	DailyLimit    int            `json:"daily_limit"`
	Instructions  string         `json:"instructions"`
	Notes         bool           `json:"notes"`
	// Ready says a provider is set up: the assistant's buttons show, a conversation can start.
	Ready bool `json:"ready"`
	// Kinds, Efforts, the default models and the price table's date, for the form.
	Kinds         []string          `json:"kinds"`
	Efforts       []string          `json:"efforts"`
	DefaultModels map[string]string `json:"default_models"`
	DefaultBases  map[string]string `json:"default_bases"`
	PricesDate    string            `json:"prices_date"`
}

// ProviderInput is a provider as the page sends it. A nil Key keeps the one there is; "" removes
// it.
type ProviderInput struct {
	ID      string  `json:"id"`
	Label   string  `json:"label"`
	Kind    string  `json:"kind"`
	BaseURL string  `json:"base_url"`
	Model   string  `json:"model"`
	Effort  string  `json:"effort"`
	Key     *string `json:"key"`
}

// ConfigInput is the settings as the page sends them.
type ConfigInput struct {
	Providers     []ProviderInput `json:"providers"`
	Default       string          `json:"default"`
	RuntimeValues bool            `json:"runtime_values"`
	DailyLimit    int             `json:"daily_limit"`
	Instructions  string          `json:"instructions"`
	Notes         bool            `json:"notes"`
}

// Settings keeps the file.
type Settings struct {
	path string
	mu   sync.Mutex
	c    Config
	// Log receives a line when the file cannot be read.
	log func(format string, args ...any)
}

// OpenSettings reads dir/assistant.json; a file that is missing is no settings, one that cannot
// be read is said and counts as none.
func OpenSettings(dir string, log func(string, ...any)) *Settings {
	s := &Settings{path: filepath.Join(dir, ConfigFile), log: log}
	data, err := os.ReadFile(s.path)
	if err != nil {
		if !os.IsNotExist(err) {
			s.logf("the assistant's settings could not be read: %v", err)
		}
		return s
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		s.logf("the assistant's settings are damaged: the assistant is off until it is set up again")
		return s
	}
	s.c = c
	return s
}

func (s *Settings) logf(format string, args ...any) {
	if s.log != nil {
		s.log(format, args...)
	}
}

// Config answers a copy of the settings.
func (s *Settings) Config() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.c
	c.Providers = append([]ProviderConfig(nil), s.c.Providers...)
	return c
}

// Provider answers the provider of an id ("" the default); ok false when there is none.
func (s *Settings) Provider(id string) (ProviderConfig, bool) {
	c := s.Config()
	if id == "" {
		id = c.Default
	}
	for _, p := range c.Providers {
		if p.ID == id {
			return p, true
		}
	}
	return ProviderConfig{}, false
}

// usable says whether a provider can be asked: Anthropic and OpenRouter need a key, a server of
// the user's needs an address and a model.
func usable(p ProviderConfig) bool {
	switch p.Kind {
	case llm.KindAnthropic, llm.KindOpenRouter:
		return p.Key != ""
	case llm.KindOpenAI:
		return p.BaseURL != "" && p.Model != ""
	}
	return false
}

// Ready says the default provider can be asked.
func (s *Settings) Ready() bool {
	p, ok := s.Provider("")
	return ok && usable(p)
}

// View answers the settings as the page sees them.
func (s *Settings) View() ConfigView {
	c := s.Config()
	v := ConfigView{Providers: []ProviderView{}, Default: c.Default, RuntimeValues: !c.NoRuntimeValues, DailyLimit: c.DailyLimit,
		Instructions: c.Instructions, Notes: !c.NoNotes, Ready: s.Ready(), Kinds: llm.Kinds, Efforts: llm.Efforts,
		DefaultModels: map[string]string{}, DefaultBases: map[string]string{}, PricesDate: llm.PricesDate}
	for _, k := range llm.Kinds {
		v.DefaultModels[k] = llm.DefaultModel(k)
		v.DefaultBases[k] = llm.DefaultBase(k)
	}
	for _, p := range c.Providers {
		v.Providers = append(v.Providers, viewOf(p))
	}
	return v
}

func viewOf(p ProviderConfig) ProviderView {
	return ProviderView{ID: p.ID, Label: p.Label, Kind: p.Kind, BaseURL: p.BaseURL, Model: p.Model, Effort: p.Effort, HasKey: p.Key != "",
		Plain: p.Key != "" && strings.HasPrefix(strings.ToLower(p.BaseURL), "http://")}
}

// ConfigError is a refused setting, with the field it is about.
type ConfigError struct {
	Field string
	Msg   string
}

func (e *ConfigError) Error() string { return e.Msg }

var idShape = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

// Resolve turns an input provider into a configuration, taking the key of the stored provider
// of the same id when the input has none.
func (s *Settings) Resolve(in ProviderInput) (ProviderConfig, error) {
	p := ProviderConfig{ID: in.ID, Label: strings.TrimSpace(in.Label), Kind: in.Kind, BaseURL: strings.TrimRight(strings.TrimSpace(in.BaseURL), "/"),
		Model: strings.TrimSpace(in.Model), Effort: in.Effort}
	if old, ok := s.Provider(in.ID); ok && in.ID != "" {
		p.Key = old.Key
	}
	if in.Key != nil {
		p.Key = strings.TrimSpace(*in.Key)
	}
	if !slices.Contains(llm.Kinds, p.Kind) {
		return p, &ConfigError{"kind", fmt.Sprintf("unknown kind of provider %q", p.Kind)}
	}
	if p.Effort != "" && !slices.Contains(llm.Efforts, p.Effort) {
		return p, &ConfigError{"effort", fmt.Sprintf("unknown effort %q", p.Effort)}
	}
	for f, v := range map[string]string{"label": p.Label, "base_url": p.BaseURL, "model": p.Model} {
		if len(v) > MaxField || !utf8.ValidString(v) || strings.ContainsAny(v, "\r\n") {
			return p, &ConfigError{f, "the field is too long or holds a line break"}
		}
	}
	if len(p.Key) > MaxKey || strings.ContainsAny(p.Key, "\r\n \t") {
		return p, &ConfigError{"key", "the key is too long or holds a space or line break"}
	}
	if p.BaseURL == llm.DefaultBase(p.Kind) {
		p.BaseURL = ""
	}
	if err := llm.CheckBase(p.Kind, p.BaseURL, p.Key != ""); err != nil {
		return p, &ConfigError{"base_url", err.Error()}
	}
	return p, nil
}

// Set replaces the settings with the page's and writes the file.
func (s *Settings) Set(in ConfigInput) error {
	if len(in.Providers) > MaxProviders {
		return &ConfigError{"providers", fmt.Sprintf("at most %d providers", MaxProviders)}
	}
	if utf8.RuneCountInString(in.Instructions) > MaxInstructions {
		return &ConfigError{"instructions", fmt.Sprintf("the instructions are longer than %d characters", MaxInstructions)}
	}
	if in.DailyLimit < 0 {
		return &ConfigError{"daily_limit", "the daily limit cannot be negative"}
	}
	c := Config{Default: in.Default, NoRuntimeValues: !in.RuntimeValues, DailyLimit: in.DailyLimit, Instructions: strings.TrimSpace(in.Instructions), NoNotes: !in.Notes}
	seen := map[string]bool{}
	for i, pi := range in.Providers {
		if pi.ID == "" {
			pi.ID = s.freeID(seen, in.Providers)
		}
		if !idShape.MatchString(pi.ID) || seen[pi.ID] {
			return &ConfigError{"providers", fmt.Sprintf("provider %d: the id %q is not usable", i+1, pi.ID)}
		}
		seen[pi.ID] = true
		p, err := s.Resolve(pi)
		if err != nil {
			return err
		}
		c.Providers = append(c.Providers, p)
	}
	if c.Default == "" && len(c.Providers) > 0 {
		c.Default = c.Providers[0].ID
	}
	if c.Default != "" && !seen[c.Default] {
		return &ConfigError{"default", fmt.Sprintf("there is no provider %q", c.Default)}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.write(c); err != nil {
		return err
	}
	s.c = c
	return nil
}

func (s *Settings) freeID(seen map[string]bool, in []ProviderInput) string {
	taken := func(id string) bool {
		if seen[id] {
			return true
		}
		for _, p := range in {
			if p.ID == id {
				return true
			}
		}
		return false
	}
	for n := 1; ; n++ {
		if id := fmt.Sprintf("p%d", n); !taken(id) {
			return id
		}
	}
}

func (s *Settings) write(c Config) error {
	// nothing set: no file (an uninstalled assistant leaves nothing behind)
	if len(c.Providers) == 0 && c.Default == "" && !c.NoRuntimeValues && c.DailyLimit == 0 && c.Instructions == "" && !c.NoNotes {
		err := os.Remove(s.path)
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	data, _ := json.MarshalIndent(c, "", "  ")
	return store.WriteFile(s.path, append(data, '\n'), 0o600)
}

// LLMConfig is the provider layer's configuration of a provider.
func LLMConfig(p ProviderConfig, userAgent string) llm.Config {
	return llm.Config{Kind: p.Kind, BaseURL: p.BaseURL, Key: p.Key, Model: p.Model, Effort: p.Effort, UserAgent: userAgent}
}
