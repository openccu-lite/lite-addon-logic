package fakesys

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"
)

func metaServer(t *testing.T) (*Meta, string) {
	t.Helper()
	m := NewMeta()
	m.SetEnum("room", &MetaEnum{Name: map[string]string{"de": "Räume"}, Tree: []*MetaNode{
		{ID: "flur", Name: map[string]string{"de": "Flur"}},
		{ID: "og", Name: map[string]string{"de": "OG"}, Children: []*MetaNode{{ID: "bad", Name: map[string]string{"de": "Bad"}}}},
	}})
	m.SetEnum("function", &MetaEnum{Name: map[string]string{"de": "Gewerke"}, Tree: []*MetaNode{{ID: "licht", Name: map[string]string{"de": "Licht"}}}})
	mux := http.NewServeMux()
	m.register(mux, func(h http.HandlerFunc) http.HandlerFunc { return h })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return m, srv.URL + "/api/meta/v1"
}

func do(t *testing.T, method, url, body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, strings.TrimSpace(string(b))
}

func TestMetaObjects(t *testing.T) {
	m, base := metaServer(t)
	if rev := m.SetObject("HmIP-RF.A", "Licht", "room/flur"); rev != 1 {
		t.Fatalf("seed: %d", rev)
	}
	steps := []struct {
		method, path, body string
		code               int
		want               string
	}{
		{"GET", "/objects/HmIP-RF.A", "", 200, `{"name":"Licht","enums":["room/flur"]}`},
		{"GET", "/objects/HmIP-RF.B", "", 404, `unknown-object`},
		{"PATCH", "/objects/HmIP-RF.B", `{"enums":[]}`, 422, `invalid-name`},
		{"PATCH", "/objects/HmIP-RF.B", `{"name":"  "}`, 422, `invalid-name`},
		{"PATCH", "/objects/HmIP-RF.B", `{"name":"B","enums":["room/nope"]}`, 422, `unknown-path`},
		{"PATCH", "/objects/HmIP-RF.B", `{"name":"B","enums":["room"]}`, 422, `unknown-path`},
		{"PATCH", "/objects/HmIP-RF.B", `{"name":" B ","enums":["room/og/bad","room/og/bad"],"meta":{"devices":{"x":1}}}`, 200, `{"revision":2}`},
		{"GET", "/objects/HmIP-RF.B", "", 200, `{"name":"B","enums":["room/og/bad"],"meta":{"devices":{"x":1}}}`},
		{"PATCH", "/objects/HmIP-RF.B", `{"name":"B"}`, 304, ``},
		{"PATCH", "/objects/HmIP-RF.B", `{"meta":{"devices":null}}`, 200, `{"revision":3}`},
		{"PATCH", "/objects/HmIP-RF.B", `{`, 422, `invalid-body`},
		{"DELETE", "/objects/HmIP-RF.B", "", 200, `{"revision":4}`},
		{"DELETE", "/objects/HmIP-RF.B", "", 404, `unknown-object`},
		{"POST", "/objects:bulk", `{"set":{"HmIP-RF.C":{"name":"C"},"HmIP-RF.D":{"enums":[]}}}`, 422, `invalid-name`},
		{"POST", "/objects:bulk", `{"set":{"HmIP-RF.C":{"name":"C","enums":["function/licht"]},"HmIP-RF.A":{"name":"Licht"}},"delete":["HmIP-RF.A","HmIP-RF.NONE"]}`, 200, `{"revision":5}`},
		{"POST", "/objects:bulk", `{"set":{},"delete":["HmIP-RF.NONE"]}`, 304, ``},
		{"POST", "/objects:bulk", `[`, 422, `invalid-body`},
	}
	for i, s := range steps {
		code, body := do(t, s.method, base+s.path, s.body)
		if code != s.code || !strings.Contains(body, s.want) {
			t.Fatalf("step %d %s %s: %d %s", i, s.method, s.path, code, body)
		}
	}
	if _, ok := m.Object("HmIP-RF.A"); ok {
		t.Fatal("the bulk's delete")
	}
	if o, ok := m.Object("HmIP-RF.C"); !ok || o.Name != "C" || m.Revision() != 5 {
		t.Fatalf("the bulk's set: %+v %d", o, m.Revision())
	}
	if len(m.Writes) != 14 {
		t.Fatalf("writes %d", len(m.Writes))
	}
	if errMeta(409, "x", "y %d", 1).Error() != "x: y 1" {
		t.Fatal("the error's text")
	}
	// the snapshot is the kit's
	code, body := do(t, "GET", base+"/snapshot", "")
	if code != 200 || !strings.Contains(body, `"revision":5`) || !strings.Contains(body, `"HmIP-RF.C"`) || !strings.Contains(body, `"bad"`) {
		t.Fatalf("snapshot: %d %s", code, body)
	}
}

func TestMetaNodes(t *testing.T) {
	m, base := metaServer(t)
	m.SetObject("HmIP-RF.A", "A", "room/og/bad", "function/licht")
	m.SetObject("HmIP-RF.B", "B", "room/flur")
	steps := []struct {
		method, path, body string
		code               int
		want               string
	}{
		{"POST", "/enums/room/nodes", `{"parent":null,"id":"kueche","name":{"de":"Küche"}}`, 201, `{"revision":3}`},
		{"POST", "/enums/room/nodes", `{"parent":null,"id":"kueche","name":{"de":"Küche"}}`, 409, `duplicate-id`},
		{"POST", "/enums/room/nodes", `{"parent":null,"id":"Küche","name":{"de":"Küche"}}`, 422, `invalid-id`},
		{"POST", "/enums/room/nodes", `{"parent":null,"id":"leer","name":{"de":" "}}`, 422, `invalid-name`},
		{"POST", "/enums/room/nodes", `{"parent":"room/og","id":"wc","name":{"en":"WC"},"position":0}`, 201, `{"revision":4}`},
		{"POST", "/enums/room/nodes", `{"parent":"room/nope","id":"wc","name":{"en":"WC"}}`, 404, `unknown-path`},
		{"POST", "/enums/nope/nodes", `{"id":"x","name":{"en":"X"}}`, 404, `unknown-enum`},
		{"POST", "/enums/room/nodes", `{`, 422, `invalid-body`},
		{"PATCH", "/enums/room/nodes/og/bad", `{"name":{"de":"Badezimmer"}}`, 200, `{"revision":5}`},
		{"PATCH", "/enums/room/nodes/og/bad", `{"name":{"de":"Badezimmer"}}`, 304, ``},
		{"PATCH", "/enums/room/nodes/og/bad", `{}`, 304, ``},
		{"PATCH", "/enums/room/nodes/og/bad", `{"name":{"de":""}}`, 422, `invalid-name`},
		{"PATCH", "/enums/room/nodes/nope", `{"name":{"de":"X"}}`, 404, `unknown-path`},
		{"PATCH", "/enums/nope/nodes/x", `{"name":{"de":"X"}}`, 404, `unknown-enum`},
		{"PATCH", "/enums/room/nodes/og/bad", `{`, 422, `invalid-body`},
		{"DELETE", "/enums/room/nodes/og", "", 409, `has-members`},
		{"DELETE", "/enums/room/nodes/og?members=detach", "", 200, `{"revision":6}`},
		{"DELETE", "/enums/room/nodes/kueche", "", 200, `{"revision":7}`},
		{"DELETE", "/enums/room/nodes/kueche", "", 404, `unknown-path`},
	}
	for i, s := range steps {
		code, body := do(t, s.method, base+s.path, s.body)
		if code != s.code || !strings.Contains(body, s.want) {
			t.Fatalf("step %d %s %s: %d %s", i, s.method, s.path, code, body)
		}
	}
	if ids := []string{m.enums["room"].Tree[0].ID}; ids[0] != "flur" {
		t.Fatalf("order %v", ids)
	}
	if a, _ := m.Object("HmIP-RF.A"); len(a.Enums) != 1 || a.Enums[0] != "function/licht" {
		t.Fatalf("detached: %+v", a)
	}
	if b, _ := m.Object("HmIP-RF.B"); len(b.Enums) != 1 {
		t.Fatalf("another room stays: %+v", b)
	}
}

func TestMetaStream(t *testing.T) {
	m, base := metaServer(t)
	m.SetObject("HmIP-RF.A", "A")
	// the kit's client follows the stream from a revision: the replay, then what comes live
	c := litesource.New(strings.TrimSuffix(base, "/api/meta/v1"), nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	evs := c.NameEvents(ctx, 0)
	next := func() litesource.MetaEvent {
		select {
		case e := <-evs:
			return e
		case <-time.After(5 * time.Second):
			t.Fatal("no event")
		}
		return litesource.MetaEvent{}
	}
	if e := next(); e.Revision != 1 || e.Kind != "object.updated" || e.Ref != "HmIP-RF.A" {
		t.Fatalf("replay: %+v", e)
	}
	do(t, "POST", base+"/objects:bulk", `{"set":{"HmIP-RF.B":{"name":"B"},"HmIP-RF.C":{"name":"C"}}}`)
	if a, b := next(), next(); a.Revision != 2 || b.Revision != 2 || a.Ref != "HmIP-RF.B" || b.Ref != "HmIP-RF.C" {
		t.Fatalf("one revision, two events: %+v %+v", a, b)
	}
	snap, err := c.Names(ctx)
	if err != nil || snap.Name("HmIP-RF", "C") != "C" || snap.Snapshot().Revision != 2 {
		t.Fatalf("the kit's snapshot: %v", err)
	}
	// only the last thousand events are kept
	for i := 0; i < 1001; i++ {
		m.SetObject("HmIP-RF.A", "A"+strings.Repeat("x", i%2))
	}
	m.mu.Lock()
	n := len(m.events)
	m.mu.Unlock()
	if n != 1000 {
		t.Fatalf("kept %d", n)
	}
	// a writer without flushing gets no stream
	rec := &plain{h: http.Header{}}
	m.stream(rec, httptest.NewRequest("GET", "/", nil))
	if rec.code != 500 {
		t.Fatalf("no flusher: %d", rec.code)
	}
	// the ping keeps an idle stream alive (a short read is enough to see the connect comment)
	res, err := http.Get(base + "/events/sse?since=99999")
	if err != nil {
		t.Fatal(err)
	}
	line, _ := bufio.NewReader(res.Body).ReadString('\n')
	res.Body.Close()
	if line != ": connected\n" {
		t.Fatalf("connect: %q", line)
	}
}

type plain struct {
	h    http.Header
	code int
}

func (p *plain) Header() http.Header         { return p.h }
func (p *plain) Write(b []byte) (int, error) { return len(b), nil }
func (p *plain) WriteHeader(c int)           { p.code = c }
