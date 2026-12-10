package llm

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestRetryAfter(t *testing.T) {
	if retryAfter("3") != 3*time.Second || retryAfter("100") != 20*time.Second || retryAfter("") != RetryWait || retryAfter("x") != RetryWait {
		t.Fatal("retry-after")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if wait(ctx, time.Hour) == nil {
		t.Fatal("wait ignored the context")
	}
}

func TestRawOrString(t *testing.T) {
	if string(rawOrString(`{"a":1}`)) != `{"a":1}` || string(rawOrString(`{"a":`)) != `"{\"a\":"` {
		t.Fatal("rawOrString")
	}
}

func TestMergeReasoning(t *testing.T) {
	var all []map[string]any
	all = mergeReasoning(all, []map[string]any{{"type": "reasoning.text", "text": "a", "index": 0.0}})
	all = mergeReasoning(all, []map[string]any{{"type": "reasoning.text", "text": "b", "signature": "s", "index": 0.0}})
	all = mergeReasoning(all, []map[string]any{{"type": "reasoning.encrypted", "data": "z", "index": 1.0}})
	all = mergeReasoning(all, []map[string]any{{"type": "reasoning.summary", "summary": "q"}})
	if len(all) != 3 || all[0]["text"] != "ab" || all[0]["signature"] != "s" || all[0]["type"] != "reasoning.text" || all[1]["data"] != "z" {
		t.Fatalf("%v", all)
	}
}

func TestNetError(t *testing.T) {
	if netError(nil) != nil {
		t.Fatal("nil")
	}
	e := &Error{Code: CodeAuth}
	if netError(fmt.Errorf("wrapped: %w", e)) != e {
		t.Fatal("wrapped error")
	}
	if netError(context.Canceled).Code != CodeStopped || netError(context.DeadlineExceeded).Code != CodeTimeout {
		t.Fatal("context errors")
	}
	if netError(fmt.Errorf("get: %w", errRedirect)).Code != CodeRedirect {
		t.Fatal("redirect")
	}
	cert := x509.CertificateInvalidError{Reason: x509.Expired}
	if c := netError(fmt.Errorf("tls: %w", cert)).Code; c != CodeClock {
		t.Fatalf("clock: %s (%s)", c, cert.Error())
	}
	if netError(errors.New("dial tcp: no such host")).Code != CodeNetwork {
		t.Fatal("network")
	}
	if !strings.Contains(netError(fmt.Errorf("tls: %w", cert)).Msg, "clock") {
		t.Fatal("clock message")
	}
}

func TestSupportsEffort(t *testing.T) {
	for m, want := range map[string]bool{"claude-opus-5-5": true, "claude-haiku-5-5": true, "claude-opus-4-6": true, "claude-haiku-4-5": false, "claude-sonnet-4-5": false, "llama3": false, "claude-fable-5-2": true} {
		if supportsEffort(m) != want {
			t.Errorf("%s", m)
		}
	}
}

func TestSSEReader(t *testing.T) {
	r := newSSEReader(strings.NewReader(": comment\nevent: x\ndata: a\ndata: b\n\n\ndata: c"))
	if d, err := r.next(); err != nil || d != "a\nb" {
		t.Fatalf("%q %v", d, err)
	}
	if d, err := r.next(); err != nil || d != "c" {
		t.Fatalf("%q %v", d, err)
	}
	if _, err := r.next(); err == nil {
		t.Fatal("no end")
	}
}
