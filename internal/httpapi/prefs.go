package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"

	"github.com/openccu-lite/lite-addon-logic/internal/prefs"
)

// Prefs keeps the account's settings of the addon: the expert view of the direct links, kept by
// the system per account (occulited's /me/addon-preferences/logic) so it follows the user to
// every browser.
type Prefs interface {
	Get(ctx context.Context, s *addonkit.SessionInfo) (json.RawMessage, error)
	Put(ctx context.Context, s *addonkit.SessionInfo, body []byte) (json.RawMessage, error)
}

// prefsGet answers the account's settings ({} where it has none).
func (s *server) prefsGet(w http.ResponseWriter, r *http.Request) {
	if s.o.Prefs == nil {
		addonkit.WriteError(w, http.StatusServiceUnavailable, "unavailable", "no settings store")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	v, err := s.o.Prefs.Get(ctx, addonkit.FromRequest(r))
	if err != nil {
		prefsFailure(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(append(v, '\n'))
}

// prefsPut stores them: the whole object.
func (s *server) prefsPut(w http.ResponseWriter, r *http.Request) {
	if s.o.Prefs == nil {
		addonkit.WriteError(w, http.StatusServiceUnavailable, "unavailable", "no settings store")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, prefs.MaxBytes+1))
	if err != nil {
		addonkit.WriteError(w, http.StatusUnprocessableEntity, "invalid-body", err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	v, err := s.o.Prefs.Put(ctx, addonkit.FromRequest(r), body)
	if err != nil {
		prefsFailure(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(append(v, '\n'))
}

func prefsFailure(w http.ResponseWriter, err error) {
	if e, ok := prefs.AsError(err); ok {
		addonkit.WriteError(w, e.Status, e.Code, e.Message)
		return
	}
	addonkit.WriteError(w, http.StatusBadGateway, "system", err.Error())
}
