package fakesys

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The system's device firmware, as far as the firmware page reads it (occulited's
// docs/system-api.md: GET /firmware, GET /radio/health, the `firmware` message of lite-rpc's
// stream). The real system reads hmipserver's background transfer from its journal; the
// simulator has none, so a test sets a device's update state, transfer and eQ-3's newest version
// itself (PUT /dev/firmware/{interface}/{address}) and the radio's load (PUT /dev/radio-busy/…).
// The update state set so is what the interface reports of the device too (listDevices,
// getDeviceDescription) until installFirmware - which then walks the simulator's own states.

// fwState is what a test set for one device.
type fwState struct {
	UpdateState string          `json:"update_state,omitempty"`
	Transfer    json.RawMessage `json:"transfer,omitempty"`
	Latest      string          `json:"latest,omitempty"`
	// NotListed: eQ-3's index has no entry for the device's type.
	NotListed bool `json:"not_listed,omitempty"`
}

type firmwareFake struct {
	mu      sync.Mutex
	devices map[string]*fwState // by "<interface>/<address>"
	busy    string              // the busy interface, "" for none
	// the notifier's window per device and the change held in it (occulited's NotifyEvery)
	last map[string]time.Time
	held map[string]map[string]any
}

// notify sends a device's `firmware` message as occulited's notifier does: at most one per device
// per Options.NotifyEvery (0: every one at once), a change inside the window held and sent when
// it ends, the newest winning.
func (s *System) notifyFirmware(msg map[string]any) {
	every := s.o.NotifyEvery
	if every <= 0 {
		s.stream.push("firmware", msg)
		return
	}
	k := msg["interface"].(string) + "/" + msg["address"].(string)
	f := &s.fw
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.last == nil {
		f.last, f.held = map[string]time.Time{}, map[string]map[string]any{}
	}
	now := time.Now()
	if last, ok := f.last[k]; ok && now.Sub(last) < every {
		if _, waiting := f.held[k]; !waiting {
			time.AfterFunc(every-now.Sub(last), func() {
				f.mu.Lock()
				m, ok := f.held[k]
				delete(f.held, k)
				if ok {
					f.last[k] = time.Now()
				}
				f.mu.Unlock()
				if ok {
					s.stream.push("firmware", m)
				}
			})
		}
		f.held[k] = msg
		return
	}
	f.last[k] = now
	s.stream.push("firmware", msg)
}

func (f *firmwareFake) get(iface, address string) *fwState {
	f.mu.Lock()
	defer f.mu.Unlock()
	if st := f.devices[iface+"/"+address]; st != nil {
		c := *st
		return &c
	}
	return nil
}

// overlay puts a device's update state as a test set it into a description.
func (f *firmwareFake) overlay(iface string, d map[string]any) {
	a, _ := d["ADDRESS"].(string)
	if st := f.get(iface, a); st != nil && st.UpdateState != "" {
		d["FIRMWARE_UPDATE_STATE"] = st.UpdateState
	}
}

// patch applies the overlay to an answer of listDevices or getDeviceDescription, and lets
// installFirmware end it.
func (s *System) patchFirmware(iface, method string, params []any, res json.RawMessage) json.RawMessage {
	switch method {
	case "listDevices":
		var list []map[string]any
		if json.Unmarshal(res, &list) != nil {
			return res
		}
		for _, d := range list {
			s.fw.overlay(iface, d)
		}
		b, _ := json.Marshal(list)
		return b
	case "getDeviceDescription":
		var d map[string]any
		if json.Unmarshal(res, &d) != nil || d == nil {
			return res
		}
		s.fw.overlay(iface, d)
		b, _ := json.Marshal(d)
		return b
	case "installFirmware", "updateFirmware":
		a, _ := first(params).(string)
		s.fw.mu.Lock()
		delete(s.fw.devices, iface+"/"+a)
		s.fw.mu.Unlock()
		// the system's live read sees the device's new state and says so (occulited task 44)
		go s.firmwareChanged(iface, a)
	}
	return res
}

// firmwareChanged reads a device's update state after an install and sends it as the system's
// `firmware` message.
func (s *System) firmwareChanged(iface, address string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	raw, err := s.Call(ctx, iface, "getDeviceDescription", address)
	if err != nil {
		return
	}
	var d map[string]any
	if json.Unmarshal(raw, &d) != nil || d == nil {
		return
	}
	state, _ := d["FIRMWARE_UPDATE_STATE"].(string)
	s.notifyFirmware(map[string]any{"interface": iface, "address": address, "update_state": state, "ts": time.Now().UTC().Format(time.RFC3339Nano)})
}

// setFirmware is PUT /dev/firmware/{interface}/{address}: the device's state as the system would
// report it, sent as a `firmware` message.
func (s *System) setFirmware(w http.ResponseWriter, r *http.Request) {
	var st fwState
	if err := json.NewDecoder(r.Body).Decode(&st); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	iface, address := r.PathValue("iface"), r.PathValue("address")
	s.fw.mu.Lock()
	if s.fw.devices == nil {
		s.fw.devices = map[string]*fwState{}
	}
	s.fw.devices[iface+"/"+address] = &st
	s.fw.mu.Unlock()
	msg := map[string]any{"interface": iface, "address": address, "update_state": st.UpdateState, "ts": time.Now().UTC().Format(time.RFC3339Nano)}
	if len(st.Transfer) > 0 && string(st.Transfer) != "null" {
		msg["transfer"] = st.Transfer
	}
	s.notifyFirmware(msg)
	writeJSON(w, http.StatusOK, st)
}

// firmware is GET /api/system/v1/firmware: the radio interfaces' devices with what a test set.
func (s *System) firmware(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	devices := []map[string]any{}
	for _, iface := range []string{"BidCos-RF", "HmIP-RF"} {
		if _, ok := s.procs[iface]; !ok {
			continue
		}
		raw, rerr := s.Call(ctx, iface, "listDevices")
		if rerr != nil {
			continue
		}
		var list []map[string]any
		_ = json.Unmarshal(raw, &list)
		for _, d := range list {
			if p, _ := d["PARENT"].(string); p != "" {
				continue
			}
			fw, _ := d["FIRMWARE"].(string)
			avail, _ := d["AVAILABLE_FIRMWARE"].(string)
			e := map[string]any{"interface": iface, "address": d["ADDRESS"], "type": d["TYPE"], "firmware": d["FIRMWARE"], "update_available": avail != "" && compareVersions(avail, fw) > 0}
			if v, ok := d["AVAILABLE_FIRMWARE"].(string); ok {
				e["available_firmware"] = v
			}
			if v, ok := d["FIRMWARE_UPDATE_STATE"].(string); ok {
				e["update_state"] = v
			}
			switch u := d["UPDATABLE"].(type) {
			case bool:
				e["updatable"] = u
			case float64:
				e["updatable"] = u != 0
			}
			a, _ := d["ADDRESS"].(string)
			// occulited's rules: a device the interface says cannot be updated over the air has
			// neither an update nor eQ-3's version; else eQ-3's newer version is an update too
			notUpdatable := e["updatable"] == false
			if st := s.fw.get(iface, a); st != nil {
				if st.Latest != "" && !notUpdatable {
					e["latest"] = st.Latest
					if compareVersions(st.Latest, fw) > 0 {
						e["update_available"] = true
					}
				}
				if st.NotListed && !notUpdatable {
					e["not_listed"] = true
				}
				if len(st.Transfer) > 0 && string(st.Transfer) != "null" {
					e["transfer"] = st.Transfer
				}
			}
			if notUpdatable {
				e["update_available"] = false
			}
			devices = append(devices, e)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled": true, "running": false, "last_run": time.Now().UTC().Add(-time.Hour).Format(time.RFC3339),
		"last_result": []any{}, "devices": devices, "deployed": []any{}, "index_size": 0, "auto_deploy": false,
		"transfers": countTransfers(devices),
	})
}

// countTransfers is occulited's TransferCounts over the devices' transfers and update states.
func countTransfers(devices []map[string]any) map[string]int {
	c := map[string]int{"running": 0, "queued": 0, "interrupted": 0, "ready": 0, "installing": 0}
	for _, d := range devices {
		var tr struct {
			State string `json:"state"`
		}
		if t, ok := d["transfer"].(json.RawMessage); ok {
			_ = json.Unmarshal(t, &tr)
		}
		state, _ := d["update_state"].(string)
		switch {
		case tr.State == "interrupted":
			c["interrupted"]++
		case tr.State == "running" || tr.State == "paused" || state == "DELIVER_FIRMWARE_IMAGE":
			c["running"]++
		case state == "NEW_FIRMWARE_AVAILABLE":
			c["queued"]++
		case state == "READY_FOR_UPDATE":
			c["ready"]++
		case state == "DO_UPDATE_PENDING" || state == "PERFORMING_UPDATE" || state == "LIVE_DELIVER_FIRMWARE_IMAGE":
			c["installing"]++
		}
	}
	return c
}

// compareVersions compares two dotted firmware versions number by number (1.10 > 1.9); a part
// that is no number compares as text.
func compareVersions(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		x, y := "0", "0"
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		nx, ex := strconv.Atoi(x)
		ny, ey := strconv.Atoi(y)
		switch {
		case ex == nil && ey == nil && nx != ny:
			if nx < ny {
				return -1
			}
			return 1
		case (ex != nil || ey != nil) && x != y:
			return strings.Compare(x, y)
		}
	}
	return 0
}

// health is GET /api/system/v1/radio/health, the part the page reads.
func (s *System) health(w http.ResponseWriter, _ *http.Request) {
	s.fw.mu.Lock()
	busy := s.fw.busy
	s.fw.mu.Unlock()
	out := map[string]any{"busy": busy != ""}
	if busy != "" {
		out["busy_interface"] = busy
	}
	writeJSON(w, http.StatusOK, out)
}

// setBusy is PUT /dev/radio-busy/{interface}: that interface's duty cycle is high; "none" ends it.
func (s *System) setBusy(w http.ResponseWriter, r *http.Request) {
	b := r.PathValue("iface")
	if b == "none" {
		b = ""
	}
	s.fw.mu.Lock()
	s.fw.busy = b
	s.fw.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]string{"busy": b})
}
