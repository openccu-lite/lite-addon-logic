package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/firmware"
)

// Firmware is the device firmware page's daemon side (firmware.Runner).
type Firmware interface {
	Status(ctx context.Context, fresh bool) firmware.Status
	Update(ids []string) error
	Cancel()
}

// firmwareOn says whether the firmware routes can answer; false when it answered 503.
func (s *server) firmwareOn(w http.ResponseWriter) bool {
	if s.o.Firmware == nil {
		addonkit.WriteError(w, http.StatusServiceUnavailable, "unavailable", "no firmware")
		return false
	}
	return true
}

// firmwareStatus answers what the system knows of the devices' firmware and the batch;
// ?fresh=1 reads the system's state again.
func (s *server) firmwareStatus(w http.ResponseWriter, r *http.Request) {
	if !s.firmwareOn(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	writeJSON(w, s.o.Firmware.Status(ctx, r.URL.Query().Get("fresh") != ""))
}

// firmwareUpdate puts devices into the batch: {"ids": ["<interface>/<address>", …]}.
func (s *server) firmwareUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.firmwareOn(w) {
		return
	}
	var b struct {
		IDs []string `json:"ids"`
	}
	if !readBody(w, r, &b) {
		return
	}
	if err := s.o.Firmware.Update(b.IDs); err != nil {
		if errors.Is(err, firmware.ErrNothing) {
			addonkit.WriteError(w, http.StatusUnprocessableEntity, "ids", err.Error())
			return
		}
		addonkit.WriteError(w, http.StatusBadGateway, "system", err.Error())
		return
	}
	s.o.Log("firmware: %d device(s) put into the batch", len(b.IDs))
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	writeJSON(w, s.o.Firmware.Status(ctx, false))
}

// firmwareCancel takes the devices that wait for their turn out of the batch.
func (s *server) firmwareCancel(w http.ResponseWriter, r *http.Request) {
	if !s.firmwareOn(w) {
		return
	}
	s.o.Firmware.Cancel()
	s.o.Log("firmware: the batch cancelled")
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	writeJSON(w, s.o.Firmware.Status(ctx, false))
}
