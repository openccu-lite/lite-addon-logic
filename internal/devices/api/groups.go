package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/sysapi"
)

// Groups is the system's heating groups API (sysapi.Client.Groups): the page's group editor goes
// through the daemon, which holds the addon's token, to occulited's /groups unchanged.
type Groups interface {
	Groups(ctx context.Context, method, path string, body any) (json.RawMessage, error)
}

// group passes one request of the group editor on to the system and its answer back; a refusal
// keeps the system's status and code (422 invalid naming the field, 404 unknown-group, 502
// hmipserver); an id the system would not take is refused here with its 400 invalid.
func (s *server) group(method, path func(*http.Request) (string, bool), withBody bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.o.Groups == nil {
			addonkit.WriteError(w, http.StatusServiceUnavailable, "unavailable", "no groups")
			return
		}
		p, ok := path(r)
		if !ok {
			addonkit.WriteError(w, http.StatusBadRequest, "invalid", "the group id is a number")
			return
		}
		var body any
		if withBody {
			var raw json.RawMessage
			if !readBody(w, r, &raw) {
				return
			}
			body = raw
		}
		m, _ := method(r)
		ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
		defer cancel()
		out, err := s.o.Groups.Groups(ctx, m, p, body)
		var se *sysapi.Error
		switch {
		case errors.As(err, &se):
			addonkit.WriteError(w, se.Status, se.Code, se.Message)
			return
		case err != nil:
			addonkit.WriteError(w, http.StatusBadGateway, "system", err.Error())
			return
		}
		if m != http.MethodGet {
			s.o.Log("groups: %s %s", m, p)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(out)
	}
}

// the paths of the system's group routes
func groupList(*http.Request) (string, bool)  { return "", true }
func groupTypes(*http.Request) (string, bool) { return "/types", true }

// groupID takes the ids the system takes (^[0-9]{1,9}$), and refuses the rest with its 400 invalid.
func groupID(r *http.Request) (string, bool) {
	id := r.PathValue("id")
	if id == "" || len(id) > 9 || strings.Trim(id, "0123456789") != "" {
		return "", false
	}
	return "/" + id, true
}

func verb(m string) func(*http.Request) (string, bool) {
	return func(*http.Request) (string, bool) { return m, true }
}
