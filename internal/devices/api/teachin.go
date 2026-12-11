package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/teachin"
)

// TeachIn is the teach-in dialog's session (teachin.Session).
type TeachIn interface {
	Status(ctx context.Context) teachin.Status
	Start(ctx context.Context, section string) error
	Stop(ctx context.Context, section string) error
	Close(ctx context.Context)
	AddCode(ctx context.Context, sgtin, key string) (teachin.Code, error)
	RemoveCode(ctx context.Context, sgtin string) error
	TempKey(ctx context.Context, key string) error
	AddSerial(ctx context.Context, serial string) error
	Search(ctx context.Context) (int, error)
}

// teachInFailure answers an error of the teach-in: what the request got wrong by its field, the
// rest as the system's failure.
func teachInFailure(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, teachin.ErrSection):
		addonkit.WriteError(w, http.StatusNotFound, "not-found", err.Error())
	case errors.Is(err, teachin.ErrNoMode):
		addonkit.WriteError(w, http.StatusConflict, "no-install-mode", err.Error())
	case errors.Is(err, teachin.ErrSGTIN):
		addonkit.WriteError(w, http.StatusUnprocessableEntity, "sgtin", err.Error())
	case errors.Is(err, teachin.ErrKey):
		addonkit.WriteError(w, http.StatusUnprocessableEntity, "key", err.Error())
	case errors.Is(err, teachin.ErrSerial):
		addonkit.WriteError(w, http.StatusUnprocessableEntity, "serial", err.Error())
	case errors.Is(err, teachin.ErrTempKey):
		addonkit.WriteError(w, http.StatusUnprocessableEntity, "temp-key", err.Error())
	default:
		addonkit.WriteError(w, http.StatusBadGateway, "system", err.Error())
	}
}

// teachIn runs a teach-in call when there is a session; false when it answered 503.
func (s *server) teachIn(w http.ResponseWriter) bool {
	if s.o.TeachIn == nil {
		addonkit.WriteError(w, http.StatusServiceUnavailable, "unavailable", "no teach-in")
		return false
	}
	return true
}

func (s *server) teachInStatus(w http.ResponseWriter, r *http.Request) {
	if !s.teachIn(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	writeJSON(w, s.o.TeachIn.Status(ctx))
}

// teachInSection starts ("start") or stops ("stop") a section's install mode, then answers the
// state.
func (s *server) teachInSection(w http.ResponseWriter, r *http.Request) {
	if !s.teachIn(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	section := r.PathValue("section")
	var err error
	switch r.PathValue("action") {
	case "start":
		err = s.o.TeachIn.Start(ctx, section)
	case "stop":
		err = s.o.TeachIn.Stop(ctx, section)
	default:
		addonkit.WriteError(w, http.StatusNotFound, "not-found", r.URL.Path)
		return
	}
	if err != nil {
		teachInFailure(w, err)
		return
	}
	s.o.Log("teach-in: %s %s", section, r.PathValue("action"))
	writeJSON(w, s.o.TeachIn.Status(ctx))
}

// teachInClose is the dialog closed: the install modes it started end.
func (s *server) teachInClose(w http.ResponseWriter, r *http.Request) {
	if !s.teachIn(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	s.o.TeachIn.Close(ctx)
	writeJSON(w, map[string]any{"ok": true})
}

func (s *server) teachInCode(w http.ResponseWriter, r *http.Request) {
	if !s.teachIn(w) {
		return
	}
	var b struct {
		SGTIN string `json:"sgtin"`
		Key   string `json:"key"`
	}
	if !readBody(w, r, &b) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	c, err := s.o.TeachIn.AddCode(ctx, b.SGTIN, b.Key)
	if err != nil {
		teachInFailure(w, err)
		return
	}
	writeJSON(w, map[string]any{"sgtin": c.SGTIN, "key": c.Key != ""})
}

func (s *server) teachInCodeRemove(w http.ResponseWriter, r *http.Request) {
	if !s.teachIn(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := s.o.TeachIn.RemoveCode(ctx, r.PathValue("sgtin")); err != nil {
		teachInFailure(w, err)
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (s *server) teachInTempKey(w http.ResponseWriter, r *http.Request) {
	if !s.teachIn(w) {
		return
	}
	var b struct {
		Key string `json:"key"`
	}
	if !readBody(w, r, &b) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := s.o.TeachIn.TempKey(ctx, b.Key); err != nil {
		teachInFailure(w, err)
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (s *server) teachInSerial(w http.ResponseWriter, r *http.Request) {
	if !s.teachIn(w) {
		return
	}
	var b struct {
		Serial string `json:"serial"`
	}
	if !readBody(w, r, &b) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := s.o.TeachIn.AddSerial(ctx, b.Serial); err != nil {
		teachInFailure(w, err)
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (s *server) teachInSearch(w http.ResponseWriter, r *http.Request) {
	if !s.teachIn(w) {
		return
	}
	// hs485d answers when the search over the bus is done
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	n, err := s.o.TeachIn.Search(ctx)
	if err != nil {
		teachInFailure(w, err)
		return
	}
	writeJSON(w, map[string]any{"count": n})
}
