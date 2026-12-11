package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"

	"github.com/openccu-lite/lite-addon-logic/internal/links"
	"github.com/openccu-lite/lite-addon-logic/internal/prefs"
	"github.com/openccu-lite/lite-addon-logic/internal/service"
)

func linkEnv(t *testing.T, o Options) (*env, *fakeLinks) {
	t.Helper()
	svc, err := service.Open(service.Options{Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.Close() })
	fl := &fakeLinks{}
	e := &env{t: t, svc: svc, sys: &fakeSystem{}, now: time.Unix(1800000000, 0)}
	o.Service, o.System, o.Links = svc, e.sys, fl
	e.srv = newServer(t, o)
	return e, fl
}

func TestLinkWriteRoutes(t *testing.T) {
	j := &links.Journal{Path: filepath.Join(t.TempDir(), "j.jsonl")}
	_ = j.Add(links.Entry{Action: "create", Interface: "HmIP-RF", Sender: "A:1", Receiver: "B:1"})
	_ = j.Add(links.Entry{Action: "delete", Interface: "BidCos-RF", Sender: "C:1", Receiver: "D:1"})
	e, fl := linkEnv(t, Options{Journal: j})
	plan := map[string]any{"interface": "HmIP-RF", "steps": []map[string]any{{"op": "add", "sender": "A:1", "receiver": "B:1"}}}
	for _, c := range []struct {
		method, path string
		body         any
		status       int
		asked        string
	}{
		{"GET", "/links/senders?lang=en", nil, 200, "senders en"},
		{"GET", "/links/draft?iface=HmIP-RF&sender=A:1&receiver=B:1", nil, 200, "draft HmIP-RF A:1 B:1 de"},
		{"GET", "/links/draft?iface=HmIP-RF", nil, 400, ""},
		{"POST", "/links/plan", plan, 200, "check HmIP-RF 1"},
		{"POST", "/links/plan", "no json", 400, ""},
		{"POST", "/links/plan", map[string]any{"steps": []any{}}, 400, ""},
		{"POST", "/links/apply", plan, 200, "apply HmIP-RF 1 "},
		{"POST", "/links/apply", "{", 400, ""},
		{"DELETE", "/links/HmIP-RF/A:1/B:1", nil, 200, "remove HmIP-RF A:1 B:1 "},
		{"POST", "/links/HmIP-RF/A:1/B:1/test", map[string]any{"long": true}, 200, "test HmIP-RF A:1 B:1 true"},
		{"POST", "/links/HmIP-RF/A:1/B:1/test", nil, 200, "test HmIP-RF A:1 B:1 false"},
		{"POST", "/links/compose", map[string]any{"interface": "HmIP-RF", "revision": "r1", "changes": []map[string]any{{"op": "rule", "channel": "V:3", "rule": "LOGIC_AND"}}}, 200, "compose HmIP-RF r1 1"},
		{"POST", "/links/compose", map[string]any{"interface": "HmIP-RF", "changes": []any{}}, 400, ""},
		{"POST", "/links/compose", "{", 400, ""},
	} {
		fl.asked = nil
		status, out := e.do(c.method, c.path, c.body)
		if status != c.status {
			t.Errorf("%s %s: %d %v", c.method, c.path, status, out)
		}
		if c.asked != "" && (len(fl.asked) == 0 || fl.asked[0] != c.asked) {
			t.Errorf("%s %s asked %v", c.method, c.path, fl.asked)
		}
	}
	// the list says what this session may do (development: everything)
	if _, out := e.do("GET", "/links", nil); out["can_change"] != true || out["tier"] != "administer" {
		t.Errorf("list %v", out)
	}
	// the journal, newest first, narrowed to one link
	_, out := e.do("GET", "/links/journal", nil)
	if es, _ := out["entries"].([]any); len(es) != 2 || es[0].(map[string]any)["action"] != "delete" {
		t.Errorf("journal %v", out)
	}
	_, out = e.do("GET", "/links/journal?iface=HmIP-RF&sender=A:1&receiver=B:1&limit=5", nil)
	if es, _ := out["entries"].([]any); len(es) != 1 {
		t.Errorf("one link's journal %v", out)
	}
	// what the reader refuses
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{links.ErrChanged, 409, "changed"},
		{links.ErrNoPair, 422, "invalid"},
		{&links.CheckError{Problems: []links.Problem{{Step: 0, Parameter: "X", Message: "is above 1"}}}, 422, "invalid"},
		{links.ErrNotFound, 404, "not-found"},
		{errors.New("timeout"), 502, "system"},
	} {
		fl.fail = c.err
		for _, p := range []struct {
			m, path string
			body    any
		}{{"POST", "/links/plan", plan}, {"POST", "/links/apply", plan}, {"DELETE", "/links/I/A:1/B:1", nil}, {"POST", "/links/I/A:1/B:1/test", nil}, {"GET", "/links/senders", nil}, {"GET", "/links/draft?iface=I&sender=A:1&receiver=B:1", nil}} {
			status, out := e.do(p.m, p.path, p.body)
			if status != c.status || out["error"] != c.code {
				t.Errorf("%v %s %s: %d %v", c.err, p.m, p.path, status, out)
			}
		}
	}
	// a change compose cannot make: 422 with its words
	fl.fail = &links.ComposeError{Change: 0, Msg: "V:3 has this rule already"}
	if status, out := e.do("POST", "/links/compose", map[string]any{"interface": "HmIP-RF", "changes": []map[string]any{{"op": "rule"}}}); status != 422 || out["message"] != "V:3 has this rule already" {
		t.Errorf("compose refused: %d %v", status, out)
	}
	fl.fail = &links.CheckError{Problems: []links.Problem{{Parameter: "X", Message: "is above 1"}}}
	if _, out := e.do("POST", "/links/plan", plan); out["problems"] == nil {
		t.Errorf("the problems: %v", out)
	}
	// no journal: an empty one; a journal that cannot be read: 500
	e2, _ := linkEnv(t, Options{})
	if _, out := e2.do("GET", "/links/journal", nil); out["entries"] == nil {
		t.Errorf("no journal %v", out)
	}
	e3, _ := linkEnv(t, Options{Journal: &links.Journal{Path: t.TempDir()}})
	if status, _ := e3.do("GET", "/links/journal", nil); status != 500 {
		t.Errorf("unreadable journal: %d", status)
	}
}

// The session's tier: administer and configure change links, operate only sets a level (and a
// user level without a tier - a token of addon:logic - is taken as operate), a guest nothing;
// the journal names who it was.
func TestLinkTiers(t *testing.T) {
	fl := &fakeLinks{}
	a := &linksAPI{l: fl}
	mux := http.NewServeMux()
	a.routes(mux)
	plan := `{"interface":"HmIP-RF","steps":[{"op":"link","sender":"A:1","receiver":"B:1"}]}`
	level := `{"interface":"HmIP-RF","steps":[{"op":"level","channel":"V:1","parameter":"STATE","value":true}]}`
	compose := `{"interface":"HmIP-RF","revision":"r","changes":[{"op":"rule","channel":"V:3","rule":"LOGIC_AND"}]}`
	for _, c := range []struct {
		s           *addonkit.SessionInfo
		method, url string
		body        string
		status      int
		asked       string
	}{
		{&addonkit.SessionInfo{User: "anna", Level: addonkit.LevelAdmin}, "POST", "/api/v1/links/apply", plan, 200, "apply HmIP-RF 1 anna"},
		{&addonkit.SessionInfo{Token: "ci", Level: addonkit.LevelAdmin}, "DELETE", "/api/v1/links/I/A:1/B:1", "", 200, "remove I A:1 B:1 token:ci"},
		{&addonkit.SessionInfo{User: "bob", Level: addonkit.LevelUser}, "POST", "/api/v1/links/apply", plan, 403, ""},
		{&addonkit.SessionInfo{User: "bob", Level: addonkit.LevelUser}, "POST", "/api/v1/links/apply", level, 200, "apply HmIP-RF 1 bob"},
		{&addonkit.SessionInfo{User: "bob", Level: addonkit.LevelUser}, "DELETE", "/api/v1/links/I/A:1/B:1", "", 403, ""},
		{&addonkit.SessionInfo{User: "bob", Level: addonkit.LevelUser}, "POST", "/api/v1/links/I/A:1/B:1/test", "", 403, ""},
		{&addonkit.SessionInfo{Level: addonkit.LevelGuest, Public: true}, "POST", "/api/v1/links/apply", level, 403, ""},
		{&addonkit.SessionInfo{User: "bob", Level: addonkit.LevelUser}, "POST", "/api/v1/links/plan", plan, 200, "check HmIP-RF 1"},
		{&addonkit.SessionInfo{User: "carl", Level: addonkit.LevelUser, Tier: "configure"}, "POST", "/api/v1/links/apply", plan, 200, "apply HmIP-RF 1 carl"},
		{&addonkit.SessionInfo{User: "carl", Level: addonkit.LevelUser, Tier: "configure"}, "DELETE", "/api/v1/links/I/A:1/B:1", "", 200, "remove I A:1 B:1 carl"},
		{&addonkit.SessionInfo{User: "carl", Level: addonkit.LevelUser, Tier: "configure"}, "POST", "/api/v1/links/I/A:1/B:1/test", "", 200, ""},
		{&addonkit.SessionInfo{User: "olga", Level: addonkit.LevelUser, Tier: "operate"}, "POST", "/api/v1/links/apply", plan, 403, ""},
		{&addonkit.SessionInfo{User: "olga", Level: addonkit.LevelUser, Tier: "operate"}, "POST", "/api/v1/links/apply", level, 200, "apply HmIP-RF 1 olga"},
		{&addonkit.SessionInfo{User: "olga", Level: addonkit.LevelUser, Tier: "operate"}, "DELETE", "/api/v1/links/I/A:1/B:1", "", 403, ""},
		{&addonkit.SessionInfo{User: "rita", Level: addonkit.LevelGuest, Tier: "read"}, "POST", "/api/v1/links/apply", level, 403, ""},
		{&addonkit.SessionInfo{User: "carl", Level: addonkit.LevelUser, Tier: "configure"}, "POST", "/api/v1/links/compose", compose, 200, "compose HmIP-RF r 1"},
		{&addonkit.SessionInfo{User: "olga", Level: addonkit.LevelUser, Tier: "operate"}, "POST", "/api/v1/links/compose", compose, 403, ""},
	} {
		fl.asked = nil
		req := httptest.NewRequest(c.method, c.url, strings.NewReader(c.body))
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, addonkit.WithSession(req, c.s))
		if w.Code != c.status {
			t.Errorf("%+v %s %s: %d %s", c.s, c.method, c.url, w.Code, w.Body)
		}
		if c.asked != "" && (len(fl.asked) == 0 || fl.asked[0] != c.asked) {
			t.Errorf("%+v asked %v", c.s, fl.asked)
		}
	}
	for _, c := range []struct {
		s      *addonkit.SessionInfo
		tier   string
		change bool
	}{
		{&addonkit.SessionInfo{Level: addonkit.LevelAdmin}, "administer", true},
		{&addonkit.SessionInfo{Level: addonkit.LevelUser}, "operate", false},
		{&addonkit.SessionInfo{Level: addonkit.LevelGuest}, "read", false},
		{&addonkit.SessionInfo{Level: addonkit.LevelUser, Tier: "configure"}, "configure", true},
		{&addonkit.SessionInfo{Level: addonkit.LevelUser, Tier: "operate"}, "operate", false},
		{&addonkit.SessionInfo{Level: addonkit.LevelAdmin, Tier: "administer"}, "administer", true},
	} {
		req := httptest.NewRequest("GET", "/api/v1/links", nil)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, addonkit.WithSession(req, c.s))
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		if out["tier"] != c.tier || out["can_change"] != c.change {
			t.Errorf("%v: %v", c.s.Level, out)
		}
	}
}

// The page admits configure and operate sessions for the direct links; every other route of
// the API stays administer's. /session tells the page which it is.
func TestRouteTiers(t *testing.T) {
	e := newEnv(t)
	h := New(Options{Service: e.svc, System: e.sys, Links: &fakeLinks{}, Prefs: &prefs.Memory{}, Version: "t"})
	call := func(s *addonkit.SessionInfo, method, url string) (int, map[string]any) {
		req := httptest.NewRequest(method, url, nil)
		if s != nil {
			req = addonkit.WithSession(req, s)
		}
		if method != "GET" {
			req.Header.Set("X-CCU-Addon-Request", "1")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	admin := &addonkit.SessionInfo{User: "anna", Level: addonkit.LevelAdmin, Tier: "administer"}
	configure := &addonkit.SessionInfo{User: "carl", Level: addonkit.LevelUser, Tier: "configure"}
	operate := &addonkit.SessionInfo{User: "olga", Level: addonkit.LevelUser, Tier: "operate"}
	unknown := &addonkit.SessionInfo{User: "uwe", Level: addonkit.LevelUnknown}
	for _, c := range []struct {
		s           *addonkit.SessionInfo
		method, url string
		status      int
	}{
		{admin, "GET", "/api/v1/overview", 200},
		{nil, "GET", "/api/v1/overview", 200},
		{configure, "GET", "/api/v1/overview", 403},
		{operate, "GET", "/api/v1/overview", 403},
		{unknown, "GET", "/api/v1/overview", 403},
		{configure, "GET", "/api/v1/settings", 403},
		{operate, "POST", "/api/v1/programs/x/run", 403},
		{configure, "GET", "/api/v1/import", 403},
		{configure, "GET", "/api/v1/links", 200},
		{operate, "GET", "/api/v1/links", 200},
		{operate, "GET", "/api/v1/outputs", 400}, // (passed the gate: it asks for a device)
		{operate, "GET", "/api/v1/preferences", 200},
		{operate, "GET", "/api/v1/health", 200},
		{unknown, "GET", "/api/v1/links", 200},
	} {
		if status, out := call(c.s, c.method, c.url); status != c.status {
			t.Errorf("%v %s %s: %d %v", c.s, c.method, c.url, status, out)
		}
	}
	for _, c := range []struct {
		s          *addonkit.SessionInfo
		tier       string
		administer bool
		change     bool
	}{{admin, "administer", true, true}, {nil, "administer", true, true}, {configure, "configure", false, true}, {operate, "operate", false, false},
		{unknown, "read", false, false}, {&addonkit.SessionInfo{Token: "ci", Level: addonkit.LevelAdmin}, "administer", true, true}} {
		_, out := call(c.s, "GET", "/api/v1/session")
		if out["tier"] != c.tier || out["administer"] != c.administer || out["can_change"] != c.change {
			t.Errorf("%v: %v", c.s, out)
		}
	}
}

func TestPrefsRoutes(t *testing.T) {
	e, _ := linkEnv(t, Options{Prefs: &prefs.Memory{}})
	if _, out := e.do("GET", "/preferences", nil); len(out) != 0 {
		t.Errorf("none yet: %v", out)
	}
	if status, out := e.do("PUT", "/preferences", map[string]any{"links_expert": true}); status != 200 || out["links_expert"] != true {
		t.Errorf("put: %d %v", status, out)
	}
	if _, out := e.do("GET", "/preferences", nil); out["links_expert"] != true {
		t.Errorf("kept: %v", out)
	}
	if status, _ := e.do("PUT", "/preferences", "[1]"); status < 400 || status >= 500 {
		t.Errorf("not an object: %d", status)
	}
	if status, _ := e.do("PUT", "/preferences", strings.Repeat("x", prefs.MaxBytes+10)); status != 413 {
		t.Errorf("too large: %d", status)
	}
	e2, _ := linkEnv(t, Options{})
	for _, m := range []string{"GET", "PUT"} {
		if status, _ := e2.do(m, "/preferences", map[string]any{}); status != 503 {
			t.Errorf("%s without a store: %d", m, status)
		}
	}
	e3, _ := linkEnv(t, Options{Prefs: failingPrefs{}})
	for _, m := range []string{"GET", "PUT"} {
		if status, _ := e3.do(m, "/preferences", map[string]any{}); status != 502 {
			t.Errorf("%s failing: %d", m, status)
		}
	}
}

type failingPrefs struct{}

func (failingPrefs) Get(context.Context, *addonkit.SessionInfo) (json.RawMessage, error) {
	return nil, errors.New("down")
}

func (failingPrefs) Put(context.Context, *addonkit.SessionInfo, []byte) (json.RawMessage, error) {
	return nil, errors.New("down")
}
