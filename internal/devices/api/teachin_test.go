package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/teachin"
)

// teach is a TeachIn that records its calls and answers the error a test sets.
type teach struct {
	calls []string
	err   error
}

func (x *teach) Status(context.Context) teachin.Status {
	return teachin.Status{Sections: []teachin.Section{{ID: "hmip", Remaining: 42}}, Found: []string{"HmIP-RF/N"}}
}
func (x *teach) Start(_ context.Context, s string) error {
	x.calls = append(x.calls, "start "+s)
	return x.err
}
func (x *teach) Stop(_ context.Context, s string) error {
	x.calls = append(x.calls, "stop "+s)
	return x.err
}
func (x *teach) Close(context.Context) { x.calls = append(x.calls, "close") }
func (x *teach) AddCode(_ context.Context, sgtin, key string) (teachin.Code, error) {
	x.calls = append(x.calls, "code "+sgtin+" "+key)
	return teachin.Code{SGTIN: sgtin, Key: key}, x.err
}
func (x *teach) RemoveCode(_ context.Context, sgtin string) error {
	x.calls = append(x.calls, "uncode "+sgtin)
	return x.err
}
func (x *teach) TempKey(_ context.Context, key string) error {
	x.calls = append(x.calls, "key "+key)
	return x.err
}
func (x *teach) AddSerial(_ context.Context, serial string) error {
	x.calls = append(x.calls, "serial "+serial)
	return x.err
}
func (x *teach) Search(context.Context) (int, error) {
	x.calls = append(x.calls, "search")
	return 2, x.err
}

func TestTeachInRoutes(t *testing.T) {
	x := &teach{}
	srv := serve(t, Options{TeachIn: x})
	base := srv.URL + "/api/v1/teach-in"
	if code, body := get(t, base); code != 200 || !strings.Contains(body, `"remaining":42`) || !strings.Contains(body, `"found":["HmIP-RF/N"]`) {
		t.Fatalf("status: %d %s", code, body)
	}
	for _, c := range []struct{ method, path, body, want string }{
		{"POST", "/hmip/start", "", `"remaining":42`},
		{"POST", "/bidcos/stop", "", `"sections"`},
		{"POST", "/codes", `{"sgtin":"S","key":"K"}`, `{"key":true,"sgtin":"S"}`},
		{"DELETE", "/codes/S", "", `"ok":true`},
		{"POST", "/temp-key", `{"key":"k"}`, `"ok":true`},
		{"POST", "/serial", `{"serial":"LAB1"}`, `"ok":true`},
		{"POST", "/search", "", `"count":2`},
		{"DELETE", "", "", `"ok":true`},
	} {
		if code, body := send(t, c.method, base+c.path, c.body); code != 200 || !strings.Contains(body, c.want) {
			t.Errorf("%s %s: %d %s", c.method, c.path, code, body)
		}
	}
	if got := strings.Join(x.calls, "|"); got != "start hmip|stop bidcos|code S K|uncode S|key k|serial LAB1|search|close" {
		t.Fatalf("calls %s", got)
	}
	if code, _ := post(t, base+"/hmip/jump", ""); code != 404 {
		t.Fatalf("an unknown action: %d", code)
	}
	for _, p := range []string{"/codes", "/temp-key", "/serial"} {
		if code, _ := post(t, base+p, "["); code != 422 {
			t.Errorf("a broken body %s: %d", p, code)
		}
	}
	for err, want := range map[error]int{
		teachin.ErrSection: 404, teachin.ErrNoMode: 409, teachin.ErrSGTIN: 422, teachin.ErrKey: 422,
		teachin.ErrSerial: 422, teachin.ErrTempKey: 422, errors.New("rpc"): 502,
	} {
		x.err = err
		for _, c := range []struct{ method, path, body string }{
			{"POST", "/hmip/start", ""}, {"POST", "/codes", "{}"}, {"DELETE", "/codes/S", ""},
			{"POST", "/temp-key", "{}"}, {"POST", "/serial", "{}"}, {"POST", "/search", ""},
		} {
			if code, _ := send(t, c.method, base+c.path, c.body); code != want {
				t.Errorf("%v %s %s: %d", err, c.method, c.path, code)
			}
		}
	}
	// without a session: 503
	srv = serve(t, Options{})
	base = srv.URL + "/api/v1/teach-in"
	for _, c := range []struct{ method, path string }{
		{"GET", ""}, {"DELETE", ""}, {"POST", "/hmip/start"}, {"POST", "/codes"}, {"DELETE", "/codes/S"},
		{"POST", "/temp-key"}, {"POST", "/serial"}, {"POST", "/search"},
	} {
		if code, _ := send(t, c.method, base+c.path, "{}"); code != http.StatusServiceUnavailable {
			t.Errorf("%s %s: %d", c.method, c.path, code)
		}
	}
}
