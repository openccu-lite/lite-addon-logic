package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/removal"
)

// Removal deletes and exchanges devices (removal.Service).
type Removal interface {
	Impact(ctx context.Context, id string) (removal.Impact, error)
	Delete(ctx context.Context, id string, flags int) (bool, error)
	Abort(ctx context.Context, id string) error
	Replaceable(ctx context.Context, id string) ([]string, error)
	Replace(ctx context.Context, newID, old string) error
}

// removalFailure answers an error of a delete or an exchange: a refusal of the interface process
// as 409 "refused" with its words, so the page offers the ways out.
func removalFailure(w http.ResponseWriter, err error) {
	var f *removal.Failed
	switch {
	case errors.Is(err, removal.ErrUnknown):
		addonkit.WriteError(w, http.StatusNotFound, "not-found", err.Error())
	case errors.Is(err, removal.ErrNotHere):
		addonkit.WriteError(w, http.StatusConflict, "not-here", err.Error())
	case errors.Is(err, removal.ErrFlags), errors.Is(err, removal.ErrNotReplaceable):
		addonkit.WriteError(w, http.StatusUnprocessableEntity, "invalid-body", err.Error())
	case errors.As(err, &f):
		addonkit.WriteError(w, http.StatusConflict, "refused", f.Message)
	default:
		addonkit.WriteError(w, http.StatusBadGateway, "system", err.Error())
	}
}

func (s *server) removalOK(w http.ResponseWriter) bool {
	if s.o.Removal == nil {
		addonkit.WriteError(w, http.StatusServiceUnavailable, "unavailable", "no delete")
		return false
	}
	return true
}

func deviceID(r *http.Request) string { return r.PathValue("iface") + "/" + r.PathValue("address") }

// deleteImpact is what the delete dialog says before the click: the options and the links.
func (s *server) deleteImpact(w http.ResponseWriter, r *http.Request) {
	if !s.removalOK(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	im, err := s.o.Removal.Impact(ctx, deviceID(r))
	if err != nil {
		removalFailure(w, err)
		return
	}
	writeJSON(w, im)
}

// deleteDevice deletes a device: {"flags": n}.
func (s *server) deleteDevice(w http.ResponseWriter, r *http.Request) {
	if !s.removalOK(w) {
		return
	}
	var b struct {
		Flags *int `json:"flags"`
	}
	if !readBody(w, r, &b) {
		return
	}
	if b.Flags == nil {
		addonkit.WriteError(w, http.StatusUnprocessableEntity, "invalid-body", "flags missing")
		return
	}
	// a reset waits for the device's answer; rfd gives up after its own retries
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	id := deviceID(r)
	deferred, err := s.o.Removal.Delete(ctx, id, *b.Flags)
	if err != nil {
		s.o.Log("delete %s (flags %d): %v", id, *b.Flags, err)
		removalFailure(w, err)
		return
	}
	s.o.Log("delete %s (flags %d): deferred %v", id, *b.Flags, deferred)
	writeJSON(w, map[string]any{"deferred": deferred})
}

// deleteAbort cancels a delete that waits for the device.
func (s *server) deleteAbort(w http.ResponseWriter, r *http.Request) {
	if !s.removalOK(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := s.o.Removal.Abort(ctx, deviceID(r)); err != nil {
		removalFailure(w, err)
		return
	}
	s.o.Log("delete %s: cancelled", deviceID(r))
	writeJSON(w, map[string]any{"ok": true})
}

// replaceable answers the devices the device can take the place of.
func (s *server) replaceable(w http.ResponseWriter, r *http.Request) {
	if !s.removalOK(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	ids, err := s.o.Removal.Replaceable(ctx, deviceID(r))
	if err != nil {
		removalFailure(w, err)
		return
	}
	writeJSON(w, map[string]any{"devices": ids})
}

// replace lets the device take the place of another: {"old": "<interface>/<address>"}.
func (s *server) replace(w http.ResponseWriter, r *http.Request) {
	if !s.removalOK(w) {
		return
	}
	var b struct {
		Old string `json:"old"`
	}
	if !readBody(w, r, &b) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	id := deviceID(r)
	if err := s.o.Removal.Replace(ctx, id, b.Old); err != nil {
		s.o.Log("exchange %s for %s: %v", b.Old, id, err)
		removalFailure(w, err)
		return
	}
	s.o.Log("exchange: %s takes the place of %s", id, b.Old)
	writeJSON(w, map[string]any{"ok": true})
}
