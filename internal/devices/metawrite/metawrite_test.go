package metawrite

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"
)

func TestClient(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = append(got, r.Method+" "+r.URL.RequestURI()+" "+r.Header.Get("Authorization")+" "+string(b))
		switch {
		case strings.Contains(r.URL.Path, "refused"):
			w.WriteHeader(409)
			_, _ = io.WriteString(w, `{"error":"has-members","message":"room/x has members"}`)
		case strings.Contains(r.URL.Path, "same"):
			w.WriteHeader(304)
		case strings.Contains(r.URL.Path, "bare"):
			w.WriteHeader(500)
		default:
			_, _ = io.WriteString(w, `{"revision":5}`)
		}
	}))
	defer srv.Close()
	c := New(srv.URL+"/", addonkit.StaticToken("tok"))
	ctx := context.Background()
	name, enums := "Licht", []string{}
	if rev, err := c.Bulk(ctx, map[string]Patch{"HmIP-RF.A": {Name: &name, Enums: &enums}}, nil); err != nil || rev != 5 {
		t.Fatalf("bulk: %d %v", rev, err)
	}
	if _, err := c.CreateNode(ctx, "room", "", "bad", map[string]string{"de": "Bad"}, -1); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateNode(ctx, "room", "room/og", "wc", map[string]string{"de": "WC"}, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := c.RenameNode(ctx, "room", "og/bad", map[string]string{"de": "Bad oben"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.DeleteNode(ctx, "room", "og/bad", true); err != nil {
		t.Fatal(err)
	}
	if _, err := c.DeleteNode(ctx, "room", "same", false); err != nil {
		t.Fatalf("a 304 is no error: %v", err)
	}
	want := []string{
		`POST /api/meta/v1/objects:bulk Bearer tok {"delete":[],"set":{"HmIP-RF.A":{"name":"Licht","enums":[]}}}`,
		`POST /api/meta/v1/enums/room/nodes Bearer tok {"id":"bad","name":{"de":"Bad"},"parent":null}`,
		`POST /api/meta/v1/enums/room/nodes Bearer tok {"id":"wc","name":{"de":"WC"},"parent":"room/og","position":2}`,
		`PATCH /api/meta/v1/enums/room/nodes/og/bad Bearer tok {"name":{"de":"Bad oben"}}`,
		`DELETE /api/meta/v1/enums/room/nodes/og/bad?members=detach Bearer tok `,
		`DELETE /api/meta/v1/enums/room/nodes/same Bearer tok `,
	}
	for i, w := range want {
		if i >= len(got) || got[i] != w {
			t.Fatalf("request %d:\n got %q\nwant %q", i, got, w)
		}
	}
	_, err := c.DeleteNode(ctx, "room", "refused", false)
	if Code(err) != "has-members" || !strings.Contains(err.Error(), "409 has-members: room/x has members") {
		t.Fatalf("refused: %v", err)
	}
	_, err = c.DeleteNode(ctx, "room", "bare", false)
	if Code(err) != "" || err.Error() != "metadata: 500 " {
		t.Fatalf("bare: %q", err)
	}
	if Code(io.EOF) != "" {
		t.Fatal("not the store's")
	}
	if New("", nil).base != "http://127.0.0.1" {
		t.Fatal("default base")
	}
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	if _, err := New(gone.URL, nil).Bulk(ctx, nil, nil); err == nil {
		t.Fatal("unreachable")
	}
	if _, err := New("://bad", nil).Bulk(ctx, nil, nil); err == nil {
		t.Fatal("a bad base")
	}
	if _, err := c.send(ctx, "GET", "/x", func() {}); err == nil {
		t.Fatal("unmarshalable body")
	}
}
