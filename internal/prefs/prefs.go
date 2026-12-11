// Package prefs keeps the addon's settings of an account - the expert view of the direct links
// (decided 2026-12-11; the same as lite-addon-devices' expert mode) - with the system: occulited's /api/auth/v1/me/addon-preferences/{addon}, asked with the user's own
// session as the Bearer, so the value belongs to the account and follows it to every browser. A
// request with an API token has no account: it reads {} and cannot write. Development without the
// session check keeps them in memory (Memory).
package prefs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"
)

// MaxBytes bounds the object (occulited takes 8 KiB; a few switches need far less).
const MaxBytes = 4096

// Error is a refusal: the HTTP status and the code to answer the page with.
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// ErrNoAccount is a request without an account (an API token).
var ErrNoAccount = &Error{Status: http.StatusConflict, Code: "no-account", Message: "this session has no account to keep settings with"}

// Valid says whether body is a JSON object of at most MaxBytes.
func Valid(body []byte) error {
	if len(body) > MaxBytes {
		return &Error{Status: http.StatusRequestEntityTooLarge, Code: "too-large", Message: "the settings are a small JSON object"}
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(body, &m); err != nil || m == nil {
		return &Error{Status: http.StatusUnprocessableEntity, Code: "invalid-body", Message: "the settings are a JSON object"}
	}
	return nil
}

// Client asks occulited.
type Client struct {
	// Base is occulited's URL, Addon the addon's id.
	Base, Addon string
	// HTTP makes the calls; a client with a 10 s timeout by default.
	HTTP *http.Client
}

func (c *Client) url() string {
	return strings.TrimRight(c.Base, "/") + "/api/auth/v1/me/addon-preferences/" + c.Addon
}

func (c *Client) do(ctx context.Context, method string, s *addonkit.SessionInfo, body []byte) (json.RawMessage, error) {
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.url(), rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+s.ID)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 4*MaxBytes))
	if res.StatusCode/100 != 2 {
		var e struct {
			Error   string `json:"error"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(b, &e)
		if e.Error == "" {
			e.Error = "system"
		}
		status := res.StatusCode
		if status/100 == 5 {
			status = http.StatusBadGateway
		}
		return nil, &Error{Status: status, Code: e.Error, Message: fmt.Sprintf("the system answered %d: %s", res.StatusCode, e.Message)}
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return json.RawMessage("{}"), nil
	}
	return json.RawMessage(bytes.TrimSpace(b)), nil
}

// Get answers the account's settings ({} when it has none).
func (c *Client) Get(ctx context.Context, s *addonkit.SessionInfo) (json.RawMessage, error) {
	if s == nil || s.ID == "" {
		return json.RawMessage("{}"), nil
	}
	return c.do(ctx, http.MethodGet, s, nil)
}

// Put stores the account's settings and answers them as stored.
func (c *Client) Put(ctx context.Context, s *addonkit.SessionInfo, body []byte) (json.RawMessage, error) {
	if err := Valid(body); err != nil {
		return nil, err
	}
	if s == nil || s.ID == "" {
		return nil, ErrNoAccount
	}
	return c.do(ctx, http.MethodPut, s, body)
}

// Memory keeps the settings per user in memory (development without the session check).
type Memory struct {
	mu sync.Mutex
	m  map[string]json.RawMessage
}

// Get answers the user's settings.
func (m *Memory) Get(_ context.Context, s *addonkit.SessionInfo) (json.RawMessage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if v, ok := m.m[user(s)]; ok {
		return v, nil
	}
	return json.RawMessage("{}"), nil
}

// Put stores the user's settings.
func (m *Memory) Put(_ context.Context, s *addonkit.SessionInfo, body []byte) (json.RawMessage, error) {
	if err := Valid(body); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, body); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.m == nil {
		m.m = map[string]json.RawMessage{}
	}
	m.m[user(s)] = buf.Bytes()
	return buf.Bytes(), nil
}

func user(s *addonkit.SessionInfo) string {
	if s == nil {
		return ""
	}
	return s.User
}

// AsError answers err as an *Error when it is one.
func AsError(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}
