package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"
)

// Without the session check a request may stand for a tier (the page's tests of configure and
// operate); a tier the system does not know, or none, leaves it without a session.
func TestDevTier(t *testing.T) {
	var got *addonkit.SessionInfo
	h := devTier(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = addonkit.FromRequest(r) }))
	for _, c := range []struct {
		header, tier string
		level        addonkit.Level
	}{{"operate", "operate", addonkit.LevelUser}, {"configure", "configure", addonkit.LevelUser}, {"administer", "administer", addonkit.LevelAdmin}, {"root", "", 0}, {"", "", 0}} {
		got = nil
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("X-Logic-Dev-Tier", c.header)
		h.ServeHTTP(httptest.NewRecorder(), r)
		if c.tier == "" {
			if got != nil {
				t.Errorf("%q: a session %+v", c.header, got)
			}
			continue
		}
		if got == nil || got.Tier != c.tier || got.Level != c.level {
			t.Errorf("%q: %+v", c.header, got)
		}
	}
}
