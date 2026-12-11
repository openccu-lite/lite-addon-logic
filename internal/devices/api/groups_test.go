package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/sysapi"
)

// groupsAPI records what the page asked the system.
type groupsAPI struct {
	calls []string
	err   error
}

func (g *groupsAPI) Groups(_ context.Context, method, path string, body any) (json.RawMessage, error) {
	b, _ := json.Marshal(body)
	g.calls = append(g.calls, method+" "+path+" "+string(b))
	if g.err != nil {
		return nil, g.err
	}
	return json.RawMessage(`{"ok":true}`), nil
}

func TestGroupRoutes(t *testing.T) {
	g := &groupsAPI{}
	srv := serve(t, Options{Groups: g})
	base := srv.URL + "/api/v1/groups"
	for _, c := range []struct{ method, path, body string }{
		{"GET", "", ""}, {"GET", "/types", ""}, {"GET", "/3", ""},
		{"POST", "", `{"name":"G","type":"hmip.heating.group","members":["A"]}`},
		{"PUT", "/3", `{"name":"H"}`}, {"DELETE", "/3", ""},
	} {
		if code, body := send(t, c.method, base+c.path, c.body); code != 200 || body != `{"ok":true}` {
			t.Errorf("%s %s: %d %s", c.method, c.path, code, body)
		}
	}
	want := "GET  null|GET /types null|GET /3 null|POST  {\"name\":\"G\",\"type\":\"hmip.heating.group\",\"members\":[\"A\"]}|PUT /3 {\"name\":\"H\"}|DELETE /3 null"
	if got := strings.Join(g.calls, "|"); got != want {
		t.Fatalf("%s", got)
	}
	for _, id := range []string{"x", "-1", "+3", "1234567890"} {
		if code, body := send(t, "GET", base+"/"+id, ""); code != 400 || !strings.Contains(body, "invalid") {
			t.Fatalf("a bad id %s: %d %s", id, code, body)
		}
	}
	if code, _ := send(t, "GET", base+"/123456789", ""); code != 200 {
		t.Fatalf("nine digits: %d", code)
	}
	if code, _ := send(t, "POST", base, "{"); code != 422 {
		t.Fatalf("a broken body: %d", code)
	}
	g.err = &sysapi.Error{Status: 422, Code: "invalid", Message: "name"}
	if code, body := send(t, "POST", base, "{}"); code != 422 || !strings.Contains(body, "invalid") {
		t.Fatalf("a refusal: %d %s", code, body)
	}
	g.err = errors.New("down")
	if code, _ := send(t, "GET", base, ""); code != 502 {
		t.Fatalf("down: %d", code)
	}
	srv = serve(t, Options{})
	if code, _ := send(t, "GET", srv.URL+"/api/v1/groups", ""); code != http.StatusServiceUnavailable {
		t.Fatalf("no groups: %d", code)
	}
}
