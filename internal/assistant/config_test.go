package assistant

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/openccu-lite/lite-addon-logic/internal/llm"
)

func sp(s string) *string { return &s }

func TestSettings(t *testing.T) {
	dir := t.TempDir()
	var logged []string
	logf := func(f string, a ...any) { logged = append(logged, f) }
	s := OpenSettings(dir, logf)
	if s.Ready() || len(s.View().Providers) != 0 || !s.View().RuntimeValues || !s.View().Notes {
		t.Fatalf("empty settings %+v", s.View())
	}
	in := ConfigInput{Providers: []ProviderInput{
		{Kind: llm.KindAnthropic, Key: sp("sk-ant-secret-1"), Effort: "high", Label: "Claude"},
		{Kind: llm.KindOpenAI, BaseURL: "http://192.168.1.9:11434/v1/", Model: "llama3.1"},
		{Kind: llm.KindOpenRouter, BaseURL: "https://openrouter.ai/api/v1"},
	}, RuntimeValues: true, Notes: false, DailyLimit: 5000, Instructions: "  short answers  "}
	if err := s.Set(in); err != nil {
		t.Fatal(err)
	}
	v := s.View()
	if !v.Ready || v.Default != "p1" || len(v.Providers) != 3 || !v.Providers[0].HasKey || v.Providers[1].HasKey || v.Notes || v.Instructions != "short answers" || v.DailyLimit != 5000 {
		t.Fatalf("view %+v", v)
	}
	if v.Providers[1].BaseURL != "http://192.168.1.9:11434/v1" || v.Providers[2].BaseURL != "" || v.Providers[2].ID != "p3" {
		t.Fatalf("providers %+v", v.Providers)
	}
	b, _ := json.Marshal(v)
	if strings.Contains(string(b), "sk-ant-secret") {
		t.Fatal("the key is in the view")
	}
	fi, err := os.Stat(filepath.Join(dir, ConfigFile))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("file %v %v", fi, err)
	}
	// a key over plain http is marked
	in2 := in
	in2.Providers = append([]ProviderInput{}, in.Providers...)
	in2.Providers[0].ID = "p1"
	in2.Providers[0].Key = nil // kept
	in2.Providers[1].Key = sp("local-key")
	in2.Default = "p2"
	if err := s.Set(in2); err != nil {
		t.Fatal(err)
	}
	if p, _ := s.Provider("p1"); p.Key != "sk-ant-secret-1" {
		t.Fatal("the key was not kept")
	}
	if v := s.View(); !v.Providers[1].Plain || v.Default != "p2" {
		t.Fatalf("plain %+v", v)
	}
	// read back
	s2 := OpenSettings(dir, logf)
	if p, ok := s2.Provider(""); !ok || p.ID != "p2" || p.Key != "local-key" {
		t.Fatalf("reread %+v", p)
	}
	// a key removed: Anthropic not usable
	in2.Providers[0].Key = sp("")
	in2.Default = "p1"
	_ = s.Set(in2)
	if s.Ready() {
		t.Fatal("ready without a key")
	}
	// refusals
	bad := []ConfigInput{
		{Providers: make([]ProviderInput, MaxProviders+1)},
		{Instructions: strings.Repeat("x", MaxInstructions+1)},
		{DailyLimit: -1},
		{Providers: []ProviderInput{{Kind: "x"}}},
		{Providers: []ProviderInput{{Kind: llm.KindAnthropic, Effort: "huge"}}},
		{Providers: []ProviderInput{{Kind: llm.KindAnthropic, Label: "a\nb"}}},
		{Providers: []ProviderInput{{Kind: llm.KindAnthropic, Key: sp("a b")}}},
		{Providers: []ProviderInput{{Kind: llm.KindOpenAI, BaseURL: "http://example.com/v1"}}},
		{Providers: []ProviderInput{{ID: "A B", Kind: llm.KindAnthropic}}},
		{Providers: []ProviderInput{{ID: "x", Kind: llm.KindAnthropic}, {ID: "x", Kind: llm.KindAnthropic}}},
		{Providers: []ProviderInput{{Kind: llm.KindAnthropic}}, Default: "nope"},
	}
	for i, b := range bad {
		var ce *ConfigError
		if err := s.Set(b); !errors.As(err, &ce) || ce.Error() == "" {
			t.Errorf("%d: %v", i, err)
		}
	}
	// a damaged file
	_ = os.WriteFile(filepath.Join(dir, ConfigFile), []byte("{"), 0o600)
	if s3 := OpenSettings(dir, logf); s3.Ready() || len(logged) == 0 {
		t.Fatal("a damaged file was used")
	}
	_ = os.Remove(filepath.Join(dir, ConfigFile))
	_ = os.Mkdir(filepath.Join(dir, ConfigFile), 0o700)
	OpenSettings(dir, logf)
	if len(logged) < 2 {
		t.Fatal("an unreadable file was not said")
	}
	OpenSettings(dir, nil)
	if usable(ProviderConfig{Kind: "x"}) || !usable(ProviderConfig{Kind: llm.KindOpenAI, BaseURL: "http://x", Model: "m"}) {
		t.Fatal("usable")
	}
	if LLMConfig(ProviderConfig{Kind: llm.KindAnthropic, Key: "k"}, "ua").UserAgent != "ua" {
		t.Fatal("llm config")
	}
}
