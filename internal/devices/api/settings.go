package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/settings"
)

// Settings reads and writes a device's MASTER paramsets (settings.Service).
type Settings interface {
	Read(ctx context.Context, iface, address string) (settings.Device, error)
	SaveWith(ctx context.Context, iface, address string, writes []settings.Write, progress func(settings.Progress)) (settings.Result, error)
	Radio(ctx context.Context, iface, address string) (settings.Radio, error)
	CalibrationResult(ctx context.Context, iface, address string, index int) (*bool, error)
	Calibrate(ctx context.Context, iface, address string, index int, action string) error
}

// settingsFailure answers an error of the settings.
func settingsFailure(w http.ResponseWriter, err error) {
	var inv *settings.InvalidError
	switch {
	case errors.As(err, &inv):
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "invalid-values", "message": inv.Error(), "problems": inv.Problems})
	case errors.Is(err, settings.ErrUnknown):
		addonkit.WriteError(w, http.StatusNotFound, "not-found", err.Error())
	default:
		addonkit.WriteError(w, http.StatusBadGateway, "system", err.Error())
	}
}

// settingsRead is a device's settings: every MASTER paramset with description, values and form id.
func (s *server) settingsRead(w http.ResponseWriter, r *http.Request) {
	if s.o.Settings == nil {
		addonkit.WriteError(w, http.StatusServiceUnavailable, "unavailable", "no settings")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	d, err := s.o.Settings.Read(ctx, r.PathValue("iface"), r.PathValue("address"))
	if err != nil {
		settingsFailure(w, err)
		return
	}
	writeJSON(w, d)
}

// settingsSave is "Übernehmen": {"paramsets": [{"address", "values": {param: value}}]}, only the
// changed values; it answers each paramset's outcome and whether data waits for the device.
// The paramsets go out one after another, paced (package pace); a page that asks for
// application/x-ndjson gets the progress as it happens, one JSON object per line -
// {"progress": {...}} while it waits for the interface and after each paramset, then
// {"result": {...}} or, when it failed after the first line, {"error", "message"}. Values that
// do not pass the check are refused before anything is sent, with a status as without the stream.
func (s *server) settingsSave(w http.ResponseWriter, r *http.Request) {
	if s.o.Settings == nil {
		addonkit.WriteError(w, http.StatusServiceUnavailable, "unavailable", "no settings")
		return
	}
	var body struct {
		Paramsets []settings.Write `json:"paramsets"`
	}
	if !readBody(w, r, &body) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	fl, canFlush := w.(http.Flusher)
	stream := canFlush && strings.Contains(r.Header.Get("Accept"), ndjson)
	started := false
	line := func(v any) {
		if !started {
			started = true
			w.Header().Set("Content-Type", ndjson)
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Accel-Buffering", "no")
			w.WriteHeader(http.StatusOK)
		}
		_ = json.NewEncoder(w).Encode(v)
		fl.Flush()
	}
	var progress func(settings.Progress)
	if stream {
		progress = func(p settings.Progress) { line(map[string]settings.Progress{"progress": p}) }
	}
	res, err := s.o.Settings.SaveWith(ctx, r.PathValue("iface"), r.PathValue("address"), body.Paramsets, progress)
	if err != nil {
		if started {
			line(map[string]string{"error": "system", "message": err.Error()})
			return
		}
		settingsFailure(w, err)
		return
	}
	s.o.Log("settings of %s/%s written: %d paramsets", r.PathValue("iface"), r.PathValue("address"), len(res.Results))
	if started {
		line(map[string]settings.Result{"result": res})
		return
	}
	writeJSON(w, res)
}

const ndjson = "application/x-ndjson"

// radio is a device's reception (RSSI), which expert mode shows on its page.
func (s *server) radio(w http.ResponseWriter, r *http.Request) {
	if s.o.Settings == nil {
		addonkit.WriteError(w, http.StatusServiceUnavailable, "unavailable", "no settings")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	v, err := s.o.Settings.Radio(ctx, r.PathValue("iface"), r.PathValue("address"))
	if err != nil {
		settingsFailure(w, err)
		return
	}
	writeJSON(w, v)
}

// channelIndex is the {index} of a channel route; false (and a 404) when it is no number.
func channelIndex(w http.ResponseWriter, r *http.Request) (int, bool) {
	n, err := strconv.Atoi(r.PathValue("index"))
	if err != nil || n < 0 {
		addonkit.WriteError(w, http.StatusNotFound, "not-found", "no such channel")
		return 0, false
	}
	return n, true
}

// calibrationResult is SELF_CALIBRATION_RESULT of a blind actuator's channel: {"result": true,
// false or null}, null when the process does not know it yet.
func (s *server) calibrationResult(w http.ResponseWriter, r *http.Request) {
	if s.o.Settings == nil {
		addonkit.WriteError(w, http.StatusServiceUnavailable, "unavailable", "no settings")
		return
	}
	n, ok := channelIndex(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	v, err := s.o.Settings.CalibrationResult(ctx, r.PathValue("iface"), r.PathValue("address"), n)
	if err != nil {
		settingsFailure(w, err)
		return
	}
	writeJSON(w, map[string]*bool{"result": v})
}

// calibrate starts or stops the automatic calibration run: {"action": "START" or "STOP"}.
func (s *server) calibrate(w http.ResponseWriter, r *http.Request) {
	if s.o.Settings == nil {
		addonkit.WriteError(w, http.StatusServiceUnavailable, "unavailable", "no settings")
		return
	}
	n, ok := channelIndex(w, r)
	if !ok {
		return
	}
	var body struct {
		Action string `json:"action"`
	}
	if !readBody(w, r, &body) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := s.o.Settings.Calibrate(ctx, r.PathValue("iface"), r.PathValue("address"), n, body.Action); err != nil {
		settingsFailure(w, err)
		return
	}
	s.o.Log("calibration of %s/%s:%d: %s", r.PathValue("iface"), r.PathValue("address"), n, body.Action)
	writeJSON(w, map[string]bool{"ok": true})
}
