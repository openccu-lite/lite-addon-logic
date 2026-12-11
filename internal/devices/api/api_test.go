package api

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/model"
)

// devs is a model with one device whose revision a test moves.
type devs struct {
	mu   sync.Mutex
	rev  int64
	subs []chan int64
}

func (d *devs) View(context.Context) model.View {
	return model.View{Revision: d.Revision(), Devices: []model.Device{{ID: "HmIP-RF/000A00000001", Interface: "HmIP-RF", Address: "000A00000001", Type: "HmIP-BBL", Name: "Rollladen"}}}
}
func (d *devs) Device(ctx context.Context, id string) (model.Device, bool) {
	for _, x := range d.View(ctx).Devices {
		if x.ID == id {
			return x, true
		}
	}
	return model.Device{}, false
}
func (d *devs) Subscribe() (<-chan int64, func()) {
	ch := make(chan int64, 1)
	d.mu.Lock()
	d.subs = append(d.subs, ch)
	d.mu.Unlock()
	return ch, func() {}
}
func (d *devs) Revision() int64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.rev
}
func (d *devs) bump() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.rev++
	for _, ch := range d.subs {
		ch <- d.rev
	}
}

// pics answers every picture with a body, "missing" with 404, "broken" with an error.
type pics struct{}

func (pics) Image(_ context.Context, rel string) (*http.Response, error) {
	switch {
	case strings.Contains(rel, "broken"):
		return nil, errors.New("broken")
	case strings.Contains(rel, "missing"):
		return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader(""))}, nil
	case strings.Contains(rel, "text"):
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html"}}, Body: io.NopCloser(strings.NewReader("<html>"))}, nil
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"image/png"}}, Body: io.NopCloser(strings.NewReader("\x89PNG"))}, nil
}

// serve mounts the API on a mux as Logic's httpapi does (without its guard), with the picture
// route of the page.
func serve(t *testing.T, o Options) *httptest.Server {
	t.Helper()
	if o.Model == nil {
		o.Model = &devs{}
	}
	s := New(o)
	mux := http.NewServeMux()
	routes = nil
	s.Mount(mux, func(mux *http.ServeMux, pattern string, h http.HandlerFunc) {
		routes = append(routes, pattern)
		mux.HandleFunc(pattern, h)
	})
	mux.HandleFunc("GET /img/{size}/{file}", s.Image)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

var routes []string

func get(t *testing.T, url string) (int, string) {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func TestRoutes(t *testing.T) {
	srv := serve(t, Options{})
	base := srv.URL
	for path, want := range map[string]string{
		"/api/v1/devices/view":                 `"name":"Rollladen"`,
		"/api/v1/devices/HmIP-RF/000A00000001": `"id":"HmIP-RF/000A00000001"`,
	} {
		if code, body := get(t, base+path); code != 200 || !strings.Contains(body, want) {
			t.Errorf("%s: %d %s", path, code, body)
		}
	}
	for path, code := range map[string]int{"/api/v1/devices/HmIP-RF/NOPE": 404, "/img/50/x.png": 404} {
		if got, body := get(t, base+path); got != code {
			t.Errorf("%s: %d %s", path, got, body)
		}
	}
	if len(routes) != 16 {
		t.Fatalf("routes %v", routes)
	}
	// the routes beside Logic's own: none of its patterns conflicts with them (the mux panics)
	mux := http.NewServeMux()
	for _, p := range []string{"GET /api/v1/devices", "GET /api/v1/devices/used", "GET /api/v1/devices/using", "GET /api/v1/devices/assigned", "POST /api/v1/devices/replace"} {
		mux.HandleFunc(p, func(http.ResponseWriter, *http.Request) {})
	}
	New(Options{}).Mount(mux, func(mux *http.ServeMux, pattern string, h http.HandlerFunc) { mux.HandleFunc(pattern, h) })
}

type refs struct{}

func (refs) DeviceRefs() any { return map[string]any{"helpers": []string{"h"}} }

func TestRefs(t *testing.T) {
	if _, body := get(t, serve(t, Options{}).URL+"/api/v1/devices/refs"); strings.TrimSpace(body) != `{"helpers":[],"variables":[]}` {
		t.Fatal(body)
	}
	if _, body := get(t, serve(t, Options{Refs: refs{}}).URL+"/api/v1/devices/refs"); strings.TrimSpace(body) != `{"helpers":["h"]}` {
		t.Fatal(body)
	}
}

// The pictures: handed on from the system with its type, refused for a path that is none.
func TestImages(t *testing.T) {
	srv := serve(t, Options{Images: pics{}})
	base := srv.URL + "/img/"
	res, err := http.Get(base + "50/1_hmip-bbl_thumb.png")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/png" || !strings.Contains(res.Header.Get("Cache-Control"), "max-age") {
		t.Fatalf("a picture %d %v", res.StatusCode, res.Header)
	}
	for path, code := range map[string]int{"50/missing.png": 404, "50/broken.png": 502, "75/x.png": 404, "50/x.svg": 404, "50/.x.png": 404} {
		if got, _ := get(t, base+path); got != code {
			t.Errorf("%s: %d", path, got)
		}
	}
	res, _ = http.Get(base + "250/text.png")
	res.Body.Close()
	if res.Header.Get("Content-Type") != "application/octet-stream" {
		t.Fatalf("not a picture: %s", res.Header.Get("Content-Type"))
	}
}

// The page's event stream: the revision at once and after every change, a ping in between.
func TestEvents(t *testing.T) {
	d := &devs{}
	srv := serve(t, Options{Model: d, Ping: 20 * time.Millisecond})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/v1/devices/events", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatal(res.Header)
	}
	sc := bufio.NewScanner(res.Body)
	want := []string{"event: devices", `data: {"revision":0}`}
	next := func() string {
		if !sc.Scan() {
			t.Fatal("the stream ended")
		}
		return sc.Text()
	}
	for _, w := range want {
		if got := next(); got != w {
			t.Fatalf("%q, want %q", got, w)
		}
	}
	pinged, bumped := false, false
	for !(pinged && bumped) {
		switch line := next(); {
		case line == ": ping":
			pinged = true
			if !bumped {
				d.bump()
			}
		case line == `data: {"revision":1}`:
			bumped = true
		}
	}
}

// Close ends the streams (the daemon stops), and a second Close does nothing.
func TestEventsClosed(t *testing.T) {
	s := New(Options{Model: &devs{}, Ping: time.Hour})
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		s.events(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		close(done)
	}()
	s.Close()
	s.Close()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the stream did not end")
	}
}

func TestNoFlusher(t *testing.T) {
	s := New(Options{Model: &devs{}})
	w := &plainWriter{h: http.Header{}}
	s.events(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.code != 500 {
		t.Fatal(w.code)
	}
}

type plainWriter struct {
	h    http.Header
	code int
}

func (p *plainWriter) Header() http.Header         { return p.h }
func (p *plainWriter) Write(b []byte) (int, error) { return len(b), nil }
func (p *plainWriter) WriteHeader(c int)           { p.code = c }
