package sysapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"
)

type token string

func (t token) Token() (string, error)  { return string(t), nil }
func (t token) Reload() (string, error) { return string(t), nil }

func TestPairing(t *testing.T) {
	var asked string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"error":"unauthenticated","message":"no"}`))
			return
		}
		asked = r.URL.RequestURI()
		switch r.URL.Path {
		case "/api/system/v1/radio/hmip/pairing":
			_, _ = w.Write([]byte(`{"now":"N","keyserver_mode":"LOCAL","attempts":[{"sgtin":"S","outcome":"rejected","reason":"no-key","failed":true,"message":{"en":"e","de":"d"}}]}`))
		case "/api/system/v1/firmware":
			_, _ = w.Write([]byte(`{"enabled":true,"last_run":"T","devices":[{"interface":"HmIP-RF","address":"A","type":"HmIP-X","firmware":"1.0.0","updatable":true,"update_state":"DELIVER_FIRMWARE_IMAGE","latest":"1.2.0","update_available":true,"transfer":{"state":"running","percent":12,"eta_seconds":600}}]}`))
		case "/api/system/v1/radio/health":
			_, _ = w.Write([]byte(`{"busy":true,"busy_interface":"HmIP-RF"}`))
		case "/api/system/v1/groups/types":
			_, _ = w.Write([]byte(`{"types":[]}`))
		case "/broken":
			_, _ = w.Write([]byte(`{`))
		case "/post":
			if r.Header.Get("Content-Type") != "application/json" {
				w.WriteHeader(400)
			}
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	c := New(srv.URL+"/", token("tok"))
	ctx := context.Background()
	p, err := c.Pairing(ctx, "2026-12-11T10:00:00+01:00")
	if err != nil || p.Now != "N" || p.KeyServerMode != "LOCAL" || p.Attempts[0].Message.DE != "d" || !p.Attempts[0].Failed {
		t.Fatalf("%+v %v", p, err)
	}
	if asked != "/api/system/v1/radio/hmip/pairing?since=2026-12-11T10%3A00%3A00%2B01%3A00" {
		t.Fatal(asked)
	}
	if _, err := c.Pairing(ctx, ""); err != nil || asked != "/api/system/v1/radio/hmip/pairing" {
		t.Fatal(asked, err)
	}
	f, err := c.Firmware(ctx)
	if err != nil || !f.Enabled || f.LastRun != "T" || len(f.Devices) != 1 || f.Devices[0].Transfer.Percent != 12 || *f.Devices[0].Transfer.ETASeconds != 600 || !*f.Devices[0].Updatable {
		t.Fatalf("%+v %v", f, err)
	}
	h, err := c.Health(ctx)
	if err != nil || !h.Busy || h.BusyInterface != "HmIP-RF" {
		t.Fatalf("%+v %v", h, err)
	}
	if _, err := New(srv.URL, token("bad")).Firmware(ctx); err == nil {
		t.Fatal("no error")
	}
	if _, err := New(srv.URL, token("bad")).Health(ctx); err == nil {
		t.Fatal("no error")
	}
	if err := c.Do(ctx, http.MethodPost, "/post", map[string]int{"a": 1}, nil); err != nil {
		t.Fatal(err)
	}
	if g, err := c.Groups(ctx, http.MethodGet, "/types", nil); err != nil || string(g) != `{"types":[]}` {
		t.Fatal(string(g), err)
	}
	if _, err := c.Groups(ctx, http.MethodGet, "/9", nil); err == nil {
		t.Fatal("no error")
	}
	var e *Error
	if err := c.Do(ctx, http.MethodGet, "/nope", nil, nil); !errors.As(err, &e) || e.Status != 404 || e.Error() == "" {
		t.Fatal(err)
	}
	if _, err := New(srv.URL, token("bad")).Pairing(ctx, ""); !errors.As(err, &e) || e.Code != "unauthenticated" {
		t.Fatal(err)
	}
	var v map[string]any
	if err := c.Do(ctx, http.MethodGet, "/broken", nil, &v); err == nil {
		t.Fatal("broken JSON")
	}
	if err := c.Do(ctx, http.MethodPost, "/post", func() {}, nil); err == nil {
		t.Fatal("a body that is no JSON")
	}
	if err := c.Do(ctx, "BAD METHOD", "/post", nil, nil); err == nil {
		t.Fatal("a bad method")
	}
	if New("", addonkit.AddonToken("x")).base != "http://127.0.0.1" {
		t.Fatal("default base")
	}
	closed := httptest.NewServer(http.NotFoundHandler())
	u := closed.URL
	closed.Close()
	if _, err := New(u, token("tok")).Pairing(ctx, ""); err == nil {
		t.Fatal("a closed port")
	}
}
