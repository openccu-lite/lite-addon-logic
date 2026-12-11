package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/functest"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/inbox"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/metawrite"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/taxonomy"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/undo"
)

// box is an Inbox whose answers a test sets.
type box struct {
	items    []inbox.Item
	assigned inbox.Assignment
	err      error
}

func (b *box) Done(_ context.Context, items []inbox.Item) (int64, string, error) {
	b.items = items
	return 7, "u1", b.err
}
func (b *box) Assign(_ context.Context, a inbox.Assignment) (int64, string, error) {
	b.assigned = a
	return 9, "u2", b.err
}

// undos answers u1 and u2, anything else is unknown.
type undos struct{ err error }

func (u *undos) Run(_ context.Context, id string) (int64, error) {
	if id != "u1" && id != "u2" {
		return 0, undo.ErrUnknown
	}
	return 8, u.err
}

// tax is a Taxonomy whose error a test sets.
type tax struct {
	err   error
	calls []string
}

func (x *tax) Create(_ context.Context, enum, name string) (int64, string, string, error) {
	x.calls = append(x.calls, "create "+enum+" "+name)
	return 3, enum + "/k", "u3", x.err
}
func (x *tax) Rename(_ context.Context, path, name, lang string) (int64, string, error) {
	x.calls = append(x.calls, "rename "+path+" "+name+" "+lang)
	return 4, "u4", x.err
}
func (x *tax) Delete(_ context.Context, path string) (int64, string, error) {
	x.calls = append(x.calls, "delete "+path)
	return 5, "u5", x.err
}

type tester struct{ err error }

func (t tester) Test(_ context.Context, id string) (functest.Result, error) {
	if t.err != nil {
		return functest.Result{}, t.err
	}
	return functest.Result{Kind: "switch", Result: "ok"}, nil
}

func post(t *testing.T, url, body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	req.Header.Set("X-CCU-Addon-Request", "1")
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func TestInboxRoutes(t *testing.T) {
	b := &box{}
	u := &undos{}
	srv := serve(t, Options{Inbox: b, Tester: tester{}, Undos: u})
	base := srv.URL + "/api/v1"
	code, body := post(t, base+"/devices/inbox", `{"devices":[{"id":"HmIP-RF/A","name":"Licht","room":"room/x","function":null,"inherit":true}]}`)
	if code != 200 || body != "{\"revision\":7,\"undo\":\"u1\"}\n" || len(b.items) != 1 || b.items[0].Name != "Licht" || *b.items[0].Room != "room/x" || b.items[0].Function != nil {
		t.Fatalf("done: %d %s %+v", code, body, b.items)
	}
	if code, body := post(t, base+"/devices/undo/u1", ""); code != 200 || !strings.Contains(body, `"revision":8`) {
		t.Fatalf("undo: %d %s", code, body)
	}
	if code, _ := post(t, base+"/devices/undo/nope", ""); code != 404 {
		t.Fatalf("an unknown undo: %d", code)
	}
	if code, _ := post(t, base+"/devices/inbox", `{`); code != 422 {
		t.Fatalf("a broken body: %d", code)
	}
	for err, want := range map[error]int{
		inbox.ErrUnknown: 404,
		inbox.ErrInvalid: 422,
		&metawrite.Error{Status: 422, Code: "unknown-path"}: 409,
		errors.New("down"): 502,
	} {
		b.err = err
		if code, body := post(t, base+"/devices/inbox", `{"devices":[]}`); code != want {
			t.Errorf("%v: %d %s", err, code, body)
		}
	}
	u.err = errors.New("down")
	if code, _ := post(t, base+"/devices/undo/u1", ""); code != 502 {
		t.Fatalf("an undo that fails: %d", code)
	}
	if code, body := post(t, base+"/devices/HmIP-RF/A/test", ""); code != 200 || !strings.Contains(body, `"result":"ok"`) {
		t.Fatalf("test: %d %s", code, body)
	}
	for err, want := range map[error]int{functest.ErrNoTest: 409, functest.ErrUnknown: 404, errors.New("rpc"): 502} {
		srv := serve(t, Options{Tester: tester{err: err}})
		if code, _ := post(t, srv.URL+"/api/v1/devices/HmIP-RF/A/test", ""); code != want {
			t.Errorf("%v: %d", err, code)
		}
	}
	// without the parts: 503
	srv = serve(t, Options{})
	for _, p := range []string{"/devices/inbox", "/devices/undo/u1", "/devices/HmIP-RF/A/test", "/devices/assign", "/taxonomy/room"} {
		if code, _ := post(t, srv.URL+"/api/v1"+p, "{}"); code != 503 {
			t.Errorf("%s: %d", p, code)
		}
	}
}

func send(t *testing.T, method, url, body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	req.Header.Set("X-CCU-Addon-Request", "1")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func TestAssignAndNodes(t *testing.T) {
	b, x := &box{}, &tax{}
	srv := serve(t, Options{Inbox: b, Taxonomy: x, Undos: &undos{}})
	base := srv.URL + "/api/v1"
	code, body := post(t, base+"/devices/assign", `{"devices":["HmIP-RF/A"],"room":"room/x","function":null,"channels":true}`)
	if code != 200 || !strings.Contains(body, `"undo":"u2"`) || b.assigned.Devices[0] != "HmIP-RF/A" || !b.assigned.Channels || *b.assigned.Room != "room/x" {
		t.Fatalf("assign: %d %s %+v", code, body, b.assigned)
	}
	if code, _ := post(t, base+"/devices/assign", `[`); code != 422 {
		t.Fatalf("broken: %d", code)
	}
	b.err = inbox.ErrUnknown
	if code, _ := post(t, base+"/devices/assign", `{}`); code != 404 {
		t.Fatalf("unknown: %d", code)
	}
	if code, body := post(t, base+"/taxonomy/room", `{"name":"Küche"}`); code != 200 || !strings.Contains(body, `"path":"room/k"`) {
		t.Fatalf("create: %d %s", code, body)
	}
	if code, body := send(t, http.MethodPatch, base+"/taxonomy/room/og/bad", `{"name":"Bad","lang":"de"}`); code != 200 || !strings.Contains(body, `"undo":"u4"`) {
		t.Fatalf("rename: %d %s", code, body)
	}
	if code, body := send(t, http.MethodDelete, base+"/taxonomy/room/og/bad", ``); code != 200 || !strings.Contains(body, `"undo":"u5"`) {
		t.Fatalf("delete: %d %s", code, body)
	}
	if got := strings.Join(x.calls, "|"); got != "create room Küche|rename room/og/bad Bad de|delete room/og/bad" {
		t.Fatalf("calls %s", got)
	}
	for _, c := range []struct {
		method, path, body string
	}{{"POST", "/taxonomy/room", "["}, {"PATCH", "/taxonomy/room/x", "["}} {
		if code, _ := send(t, c.method, base+c.path, c.body); code != 422 {
			t.Errorf("%s %s: %d", c.method, c.path, code)
		}
	}
	for err, want := range map[error]int{taxonomy.ErrUnknown: 404, taxonomy.ErrEnum: 422, taxonomy.ErrName: 422, errors.New("x"): 502} {
		x.err = err
		for _, c := range []struct{ method, path, body string }{{"POST", "/taxonomy/room", `{"name":"a"}`}, {"PATCH", "/taxonomy/room/x", `{"name":"a"}`}, {"DELETE", "/taxonomy/room/x", ``}} {
			if code, _ := send(t, c.method, base+c.path, c.body); code != want {
				t.Errorf("%v %s: %d", err, c.method, code)
			}
		}
	}
	srv = serve(t, Options{})
	for _, c := range []struct{ method, path string }{{"PATCH", "/taxonomy/room/x"}, {"DELETE", "/taxonomy/room/x"}} {
		if code, _ := send(t, c.method, srv.URL+"/api/v1"+c.path, "{}"); code != 503 {
			t.Errorf("%s: %d", c.method, code)
		}
	}
}
