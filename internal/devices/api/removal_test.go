package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/removal"
)

// rm is a Removal that records its calls and answers the error a test sets.
type rm struct {
	calls []string
	err   error
}

func (x *rm) Impact(_ context.Context, id string) (removal.Impact, error) {
	x.calls = append(x.calls, "impact "+id)
	return removal.Impact{Address: "A", Options: removal.Options{Reset: true}, Links: []removal.Link{{Sender: "A:1", Receiver: "B:1"}}}, x.err
}
func (x *rm) Delete(_ context.Context, id string, flags int) (bool, error) {
	x.calls = append(x.calls, "delete "+id)
	return flags&removal.FlagDefer != 0, x.err
}
func (x *rm) Abort(_ context.Context, id string) error {
	x.calls = append(x.calls, "abort "+id)
	return x.err
}
func (x *rm) Replaceable(_ context.Context, id string) ([]string, error) {
	x.calls = append(x.calls, "replaceable "+id)
	return []string{"BidCos-RF/OLD"}, x.err
}
func (x *rm) Replace(_ context.Context, id, old string) error {
	x.calls = append(x.calls, "replace "+id+" "+old)
	return x.err
}

func TestRemovalRoutes(t *testing.T) {
	x := &rm{}
	srv := serve(t, Options{Removal: x})
	base := srv.URL + "/api/v1/devices/BidCos-RF/NEW"
	if code, body := get(t, base+"/delete"); code != 200 || !strings.Contains(body, `"sender":"A:1"`) {
		t.Fatalf("impact: %d %s", code, body)
	}
	if code, body := post(t, base+"/delete", `{"flags":5}`); code != 200 || body != "{\"deferred\":true}\n" {
		t.Fatalf("delete: %d %q", code, body)
	}
	if code, _ := post(t, base+"/delete", `{}`); code != 422 {
		t.Fatalf("no flags: %d", code)
	}
	if code, _ := post(t, base+"/delete", `[`); code != 422 {
		t.Fatalf("a broken body: %d", code)
	}
	if code, _ := send(t, "DELETE", base+"/delete", ""); code != 200 {
		t.Fatalf("abort: %d", code)
	}
	if code, body := get(t, base+"/replace"); code != 200 || !strings.Contains(body, `"BidCos-RF/OLD"`) {
		t.Fatalf("replaceable: %d %s", code, body)
	}
	if code, _ := post(t, base+"/replace", `{"old":"BidCos-RF/OLD"}`); code != 200 {
		t.Fatalf("replace: %d", code)
	}
	if code, _ := post(t, base+"/replace", `[`); code != 422 {
		t.Fatalf("a broken body: %d", code)
	}
	if got := strings.Join(x.calls, "|"); got != "impact BidCos-RF/NEW|delete BidCos-RF/NEW|abort BidCos-RF/NEW|replaceable BidCos-RF/NEW|replace BidCos-RF/NEW BidCos-RF/OLD" {
		t.Fatal(got)
	}
	for _, c := range []struct {
		err  error
		code int
	}{
		{removal.ErrUnknown, 404},
		{removal.ErrNotHere, 409},
		{removal.ErrFlags, 422},
		{removal.ErrNotReplaceable, 422},
		{&removal.Failed{Code: -1, Message: "device not reachable"}, 409},
		{errors.New("down"), 502},
	} {
		x.err = c.err
		for _, r := range []struct{ method, path, body string }{{"GET", "/delete", ""}, {"POST", "/delete", `{"flags":1}`}, {"DELETE", "/delete", ""}, {"GET", "/replace", ""}, {"POST", "/replace", `{"old":"x"}`}} {
			if code, body := send(t, r.method, base+r.path, r.body); code != c.code {
				t.Errorf("%v %s %s: %d %s", c.err, r.method, r.path, code, body)
			}
		}
	}
	x.err = &removal.Failed{Code: -1, Message: "device not reachable"}
	if _, body := post(t, base+"/delete", `{"flags":1}`); !strings.Contains(body, `"error":"refused"`) || !strings.Contains(body, "device not reachable") {
		t.Fatal(body)
	}
	srv = serve(t, Options{})
	base = srv.URL + "/api/v1/devices/BidCos-RF/NEW"
	for _, r := range []struct{ method, path string }{{"GET", "/delete"}, {"POST", "/delete"}, {"DELETE", "/delete"}, {"GET", "/replace"}, {"POST", "/replace"}} {
		if code, _ := send(t, r.method, base+r.path, "{}"); code != http.StatusServiceUnavailable {
			t.Errorf("%s %s: %d", r.method, r.path, code)
		}
	}
}
