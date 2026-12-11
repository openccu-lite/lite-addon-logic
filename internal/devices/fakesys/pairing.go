package fakesys

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"
)

// The system's GET /api/system/v1/radio/hmip/pairing (occulited's docs/system-api.md, "Why an
// HmIP pairing failed"): the real one reads hmipserver's lines; the fake one reads what the
// simulator recorded of its scripted devices (getInclusions), turns each request into the lines
// hmipserver writes for it and folds them as occulited does - one attempt per device, its
// requests counted, the outcomes ranked, its address, occulited's sentences.

// inclusionKinds maps the simulator's results to the kind of hmipserver line the real system
// reads for them (occulited's internal/radio/inclusion.go): every request of the simulator is a
// "Step 1 Request handled" line (asked) followed by the line of its result.
var inclusionKinds = map[string]string{
	"paired":      "included",
	"declined":    "key-mismatch",
	"ignored":     "other-device",
	"rejected":    "rejected",
	"aborted":     "aborted",
	"unsupported": "unsupported-device",
}

// outcomeRank is occulited's: a later line replaces a device's outcome only when its rank is at
// least the outcome's; "included" is replaced by nothing but a new story after it.
var outcomeRank = map[string]int{
	"asked":              1,
	"no-install-mode":    2,
	"other-device":       2,
	"key-mismatch":       3,
	"key-invalid":        3,
	"unsupported-device": 3,
	"rejected":           3,
	"aborted":            3,
}

// pairingReason is occulited's radio.PairingReason: the outcome explained under the key-server mode.
func pairingReason(outcome, mode string) string {
	switch outcome {
	case "included":
		return ""
	case "asked":
		return "incomplete"
	case "rejected":
		if mode == "LOCAL" {
			return "no-key"
		}
		return "key-server-refused"
	case "aborted":
		return "key-server-unreachable"
	}
	return outcome
}

// pairingFailure is occulited's radio.PairingFailure: the reasons worth a warning.
func pairingFailure(reason string) bool {
	switch reason {
	case "key-mismatch", "key-invalid", "unsupported-device", "no-key", "key-server-refused", "key-server-unreachable":
		return true
	}
	return false
}

// deviceAddressOf is occulited's radio.DeviceAddressOf: an HmIP device's address is its SGTIN's
// last 14 characters ("" for anything that is no SGTIN).
func deviceAddressOf(sgtin string) string {
	if len(sgtin) != 24 {
		return ""
	}
	return sgtin[10:]
}

// pairingTexts are occulited's sentences by reason (internal/radio/inclusiontext.go), {sgtin}
// filled in; the key server's HTTP status does not occur in the simulator.
var pairingTexts = map[string][2]string{
	"key-mismatch": {
		"The device {sgtin} answered, but the key given to the system for it (entered for the pairing, or stored on the Keys page) does not match it. Check the key (QR code or KEY on its sticker) and pair it again; if it no longer tries, reset it to its factory settings first.",
		"Das Gerät {sgtin} hat geantwortet, aber der dem System dafür angegebene Schlüssel (beim Anlernen eingegeben oder auf der Seite Schlüssel gespeichert) passt nicht zu ihm. Den Schlüssel prüfen (QR-Code oder KEY auf dem Aufkleber) und das Gerät erneut anlernen; versucht es das nicht mehr, vorher auf Werkseinstellungen zurücksetzen.",
	},
	"other-device": {
		"The device {sgtin} asked to join, but the pairing was open for another SGTIN. Compare the SGTIN entered for the pairing with the device's sticker and start the pairing again.",
		"Das Gerät {sgtin} wollte sich anmelden, aber das Anlernen war für eine andere SGTIN geöffnet. Die beim Anlernen eingegebene SGTIN mit dem Aufkleber des Geräts vergleichen und das Anlernen neu starten.",
	},
	"unsupported-device": {
		"The device {sgtin} asked to join, but the system's HmIP software does not know its device type yet, so it cannot be paired. A system update with a newer HmIP software brings it.",
		"Das Gerät {sgtin} wollte sich anmelden, aber die HmIP-Software des Systems kennt seinen Gerätetyp noch nicht, daher kann es nicht angelernt werden. Ein System-Update mit einer neueren HmIP-Software bringt ihn mit.",
	},
	"no-key": {
		"The device {sgtin} asked to join, but the system has no key for it, and in local key mode eQ-3's key server is never asked. Pair it with its key (SGTIN and KEY from its sticker), or store the key on the Keys page first.",
		"Das Gerät {sgtin} wollte sich anmelden, aber das System hat keinen Schlüssel dafür, und im lokalen Schlüsselmodus wird der Schlüsselserver von eQ-3 nie gefragt. Das Gerät mit seinem Schlüssel anlernen (SGTIN und KEY vom Aufkleber) oder den Schlüssel vorher auf der Seite Schlüssel speichern.",
	},
	"key-server-refused": {
		"eQ-3's key server did not accept the device {sgtin}. Usually it is still paired with another central unit (a CCU or the Homematic IP app): remove it there, reset it to its factory settings, and pair it again.",
		"Der Schlüsselserver von eQ-3 hat das Gerät {sgtin} nicht angenommen. Meist ist es noch an einer anderen Zentrale angelernt (einer CCU oder der Homematic IP App): es dort entfernen, auf Werkseinstellungen zurücksetzen und erneut anlernen.",
	},
	"key-server-unreachable": {
		"The device {sgtin} asked to join, but the system could not reach eQ-3's key server (secgtw.homematic.com, port 8443). Check the internet connection, the DNS settings and the firewall, then pair it again.",
		"Das Gerät {sgtin} wollte sich anmelden, aber das System hat den Schlüsselserver von eQ-3 nicht erreicht (secgtw.homematic.com, Port 8443). Die Internetverbindung, die DNS-Einstellungen und die Firewall prüfen, dann das Gerät erneut anlernen.",
	},
	"incomplete": {
		"The device {sgtin} asked to join, but the pairing did not complete. Keep it close to the system, put it into pairing mode again and pair it once more; if that fails as well, reset it to its factory settings first.",
		"Das Gerät {sgtin} wollte sich anmelden, aber das Anlernen wurde nicht abgeschlossen. Das Gerät nahe am System in den Anlernmodus bringen und erneut anlernen; schlägt das wieder fehl, vorher auf Werkseinstellungen zurücksetzen.",
	},
}

// pairingAttempt is one device's lines folded as occulited folds them.
type pairingAttempt struct {
	sgtin, outcome, at, line string
	requests                 int
}

// foldInclusions is occulited's radio.InclusionAttempts over the simulator's requests: one
// attempt per device in the order the devices first appeared, the requests counted, the outcome
// ranked.
func foldInclusions(lines []struct{ kind, sgtin, at, line string }) []*pairingAttempt {
	by := map[string]*pairingAttempt{}
	var order []*pairingAttempt
	for _, l := range lines {
		a := by[l.sgtin]
		if a == nil {
			a = &pairingAttempt{sgtin: l.sgtin}
			by[l.sgtin] = a
			order = append(order, a)
		}
		if l.kind == "asked" {
			a.requests++
		}
		switch {
		case l.kind == "included":
		case a.outcome == "included":
		case outcomeRank[l.kind] < outcomeRank[a.outcome]:
			continue
		}
		a.outcome, a.at, a.line = l.kind, l.at, l.line
	}
	return order
}

// keyServer is the fake's key-server mode (hmip_user.conf's KeyServer.Mode).
type keyServer struct {
	mu   sync.Mutex
	mode string
}

func (k *keyServer) get() string {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.mode == "" {
		return "KEYSERVER_LOCAL"
	}
	return k.mode
}

func (k *keyServer) set(mode string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.mode = mode
}

// SetKeyServerMode sets the key-server mode the pairing route answers (LOCAL: a rejected device
// had no key; anything else: the key server refused it).
func (s *System) SetKeyServerMode(mode string) { s.keys.set(mode) }

func (s *System) pairing(w http.ResponseWriter, r *http.Request) {
	var since time.Time
	if v := r.URL.Query().Get("since"); v != "" {
		t, err := time.Parse(time.RFC3339Nano, v)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid", "message": "since is a time in RFC 3339"})
			return
		}
		since = t
	}
	mode := s.keys.get()
	out := map[string]any{"now": time.Now().UTC().Format(time.RFC3339Nano), "keyserver_mode": mode}
	if !since.IsZero() {
		out["since"] = since.Format(time.RFC3339Nano)
	}
	attempts := []map[string]any{}
	if s.o.Sim != nil {
		raw, err := s.o.Sim.Scenario(r.Context(), "getInclusions", "hmip")
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "journal", "message": err.Error()})
			return
		}
		var inclusions []struct {
			SGTIN  string `json:"sgtin"`
			Result string `json:"result"`
			TS     int64  `json:"ts"`
		}
		_ = json.Unmarshal(raw, &inclusions)
		var lines []struct{ kind, sgtin, at, line string }
		for _, in := range inclusions {
			at := time.UnixMilli(in.TS).UTC()
			kind, ok := inclusionKinds[in.Result]
			if !ok || (!since.IsZero() && at.Before(since)) {
				continue
			}
			sgtin, when := strings.ToUpper(in.SGTIN), at.Format(time.RFC3339Nano)
			lines = append(lines,
				struct{ kind, sgtin, at, line string }{"asked", sgtin, when, "(fake) Inclusion " + sgtin + ": Step 1 Request handled"},
				struct{ kind, sgtin, at, line string }{kind, sgtin, when, "(fake) " + in.Result})
		}
		for _, f := range foldInclusions(lines) {
			reason := pairingReason(f.outcome, mode)
			a := map[string]any{"sgtin": f.sgtin, "outcome": f.outcome, "failed": pairingFailure(reason), "at": f.at, "requests": f.requests, "line": f.line}
			if addr := deviceAddressOf(f.sgtin); addr != "" {
				a["address"] = addr
			}
			if reason != "" {
				a["reason"] = reason
				if t, ok := pairingTexts[reason]; ok {
					a["message"] = map[string]string{"en": strings.ReplaceAll(t[0], "{sgtin}", f.sgtin), "de": strings.ReplaceAll(t[1], "{sgtin}", f.sgtin)}
				}
			}
			attempts = append(attempts, a)
		}
	}
	out["attempts"] = attempts
	writeJSON(w, http.StatusOK, out)
}
