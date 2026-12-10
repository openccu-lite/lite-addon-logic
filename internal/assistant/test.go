package assistant

import (
	"context"
	"strings"
	"time"

	"github.com/openccu-lite/lite-addon-logic/internal/llm"
)

// NewProvider makes the provider of a configuration.
func (a *Assistant) NewProvider(p ProviderConfig) (llm.Provider, error) {
	return a.o.NewProvider(LLMConfig(p, a.o.UserAgent))
}

// TestResult is what the connection test found.
type TestResult struct {
	OK bool `json:"ok"`
	// Code and Message say what failed (llm's codes).
	Code    string    `json:"code,omitempty"`
	Message string    `json:"message,omitempty"`
	Model   string    `json:"model"`
	MS      int       `json:"ms"`
	Usage   llm.Usage `json:"usage"`
	// Text is the model's answer.
	Text string `json:"text,omitempty"`
}

// TestTimeout bounds the connection test.
var TestTimeout = 60 * time.Second

// Test sends one tiny request with one tool defined: it fails on the address, the key, the
// model and on a server that takes no tools, each with its code.
func (a *Assistant) Test(ctx context.Context, prov llm.Provider, p ProviderConfig) TestResult {
	ctx, cancel := context.WithTimeout(ctx, TestTimeout)
	defer cancel()
	res := TestResult{Model: modelOf(p)}
	ping := llm.Tool{Name: "ping", Description: "Not needed for this test.", Schema: obj(map[string]any{})}
	s := prov.NewSession(llm.System{Static: "This is a connection test of Logic's assistant."}, []llm.Tool{ping})
	s.User("Reply with the single word OK.")
	start := time.Now()
	step, err := s.Step(ctx, nil)
	res.MS = int(time.Since(start).Milliseconds())
	res.Usage = step.Usage
	if err != nil {
		res.Code, res.Message = llm.CodeOf(err), err.Error()
		return res
	}
	res.Text = strings.TrimSpace(step.Text)
	if len(res.Text) > 200 {
		res.Text = res.Text[:200]
	}
	res.OK = true
	return res
}
