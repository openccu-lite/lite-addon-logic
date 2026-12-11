package prefs

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"
)

// occulited plays /me/addon-preferences/logic: a session "s1" with an account, the rest unknown.
func occulited(t *testing.T) (*httptest.Server, *string) {
	stored := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/auth/v1/me/addon-preferences/logic" {
			http.NotFound(w, r)
			return
		}
		switch r.Header.Get("Authorization") {
		case "Bearer s1":
		case "Bearer broken":
			w.WriteHeader(http.StatusInternalServerError)
			return
		case "Bearer empty":
			return
		default:
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthenticated","message":"no session"}`))
			return
		}
		if r.Method == http.MethodPut {
			b, _ := io.ReadAll(r.Body)
			stored = string(b)
		}
		if stored == "" {
			_, _ = w.Write([]byte("{}\n"))
			return
		}
		_, _ = w.Write([]byte(stored + "\n"))
	}))
	t.Cleanup(srv.Close)
	return srv, &stored
}

func TestClient(t *testing.T) {
	srv, stored := occulited(t)
	c := &Client{Base: srv.URL + "/", Addon: "logic"}
	ctx := context.Background()
	s1 := &addonkit.SessionInfo{ID: "s1", User: "anna"}
	if v, err := c.Get(ctx, s1); err != nil || string(v) != "{}" {
		t.Fatalf("empty %s %v", v, err)
	}
	if v, err := c.Put(ctx, s1, []byte(`{"expert":true}`)); err != nil || string(v) != `{"expert":true}` || *stored != `{"expert":true}` {
		t.Fatalf("put %s %v", v, err)
	}
	// a token has no account: {} to read, no write
	tok := &addonkit.SessionInfo{Token: "t"}
	if v, err := c.Get(ctx, tok); err != nil || string(v) != "{}" {
		t.Fatalf("token %s %v", v, err)
	}
	if _, err := c.Put(ctx, tok, []byte(`{}`)); !errors.Is(err, ErrNoAccount) {
		t.Fatalf("token put %v", err)
	}
	if v, _ := c.Get(ctx, nil); string(v) != "{}" {
		t.Fatal("nil session")
	}
	// the system's refusal, its failure, an empty answer, no system
	_, err := c.Get(ctx, &addonkit.SessionInfo{ID: "gone"})
	if e, ok := AsError(err); !ok || e.Status != 401 || e.Code != "unauthenticated" || !strings.Contains(e.Error(), "no session") {
		t.Fatalf("refused %v", err)
	}
	_, err = c.Get(ctx, &addonkit.SessionInfo{ID: "broken"})
	if e, ok := AsError(err); !ok || e.Status != http.StatusBadGateway || e.Code != "system" {
		t.Fatalf("broken %v", err)
	}
	if v, err := c.Get(ctx, &addonkit.SessionInfo{ID: "empty"}); err != nil || string(v) != "{}" {
		t.Fatalf("empty answer %s %v", v, err)
	}
	if _, err := c.Put(ctx, s1, []byte(`[`)); err == nil {
		t.Fatal("not an object")
	}
	dead := httptest.NewServer(http.NotFoundHandler())
	dead.Close()
	if _, err := (&Client{Base: dead.URL, Addon: "logic"}).Get(ctx, s1); err == nil {
		t.Fatal("no system")
	}
	if _, err := (&Client{Base: "http://bad host", Addon: "logic"}).Get(ctx, s1); err == nil {
		t.Fatal("a bad URL")
	}
}

func TestValid(t *testing.T) {
	for body, ok := range map[string]bool{`{}`: true, `{"a":1}`: true, `null`: false, `[]`: false, `{`: false, `{"a":"` + strings.Repeat("x", MaxBytes) + `"}`: false} {
		if err := Valid([]byte(body)); (err == nil) != ok {
			t.Errorf("%.20s: %v", body, err)
		}
	}
	if _, ok := AsError(errors.New("x")); ok {
		t.Fatal("not an Error")
	}
}

func TestMemory(t *testing.T) {
	m := &Memory{}
	ctx := context.Background()
	a, b := &addonkit.SessionInfo{User: "a"}, &addonkit.SessionInfo{User: "b"}
	if v, _ := m.Get(ctx, a); string(v) != "{}" {
		t.Fatal(string(v))
	}
	if v, err := m.Put(ctx, a, []byte(`{ "expert" : true }`)); err != nil || string(v) != `{"expert":true}` {
		t.Fatalf("%s %v", v, err)
	}
	if v, _ := m.Get(ctx, a); string(v) != `{"expert":true}` {
		t.Fatal(string(v))
	}
	if v, _ := m.Get(ctx, b); string(v) != "{}" {
		t.Fatal("another user's")
	}
	if _, err := m.Put(ctx, nil, []byte(`1`)); err == nil {
		t.Fatal("not an object")
	}
	if _, err := m.Put(ctx, nil, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
}
