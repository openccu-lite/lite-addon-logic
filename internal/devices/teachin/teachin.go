// Package teachin is "Geräte anlernen" (decisions D-16, plan §9.1): the teach-in dialog's
// sections per radio type, as the WebUI has them - Homematic IP, Homematic (BidCos-RF) and
// Homematic Wired - each started on its own. The daemon holds the dialog's session: the install
// mode of each section, the HmIP codes typed or scanned (one setInstallModeWithWhitelist call for
// all of them), the devices that appeared since the dialog started, a BidCos device that holds
// another key (getKeyMismatchDevice, retried with setTempKey) and the HmIP pairings that failed,
// read from the system (GET /radio/hmip/pairing) so that a declined key is said as such, not as a
// timeout. Closing the dialog ends the install modes it started.
package teachin

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/model"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/sysapi"
)

// Caller sends a lite-rpc call to an interface process (litesource.Client).
type Caller interface {
	Call(ctx context.Context, iface, method string, params ...any) (json.RawMessage, error)
}

// Pairings reads the HmIP pairing attempts (sysapi.Client).
type Pairings interface {
	Pairing(ctx context.Context, since string) (*sysapi.Pairing, error)
}

// Devices is the device model (model.Model).
type Devices interface {
	View(ctx context.Context) model.View
}

// The sections of the dialog, by id, and their interface.
const (
	HmIP   = "hmip"
	BidCos = "bidcos"
	Wired  = "wired"
)

var sections = []struct{ id, iface string }{{HmIP, model.HmIPRF}, {BidCos, model.BidCosRF}, {Wired, model.BidCosWired}}

func ifaceOf(section string) string {
	for _, s := range sections {
		if s.id == section {
			return s.iface
		}
	}
	return ""
}

// Errors the API answers by their kind.
var (
	ErrSection = errors.New("no such teach-in section")
	ErrNoMode  = errors.New("this section has no install mode")
	ErrSerial  = errors.New("that is no serial number")
	ErrTempKey = errors.New("the security key is empty")
)

// Session is the teach-in dialog's state; one at a time, as the system has one install mode per
// interface.
type Session struct {
	C Caller
	P Pairings
	D Devices
	// Seconds is how long an install mode runs (60, as the WebUI's).
	Seconds int
	// Now is the clock (time.Now).
	Now func() time.Time

	mu      sync.Mutex
	until   map[string]time.Time
	known   map[string]bool
	codes   []Code
	since   string
	serial  string
	found   *int
	keySent bool
}

func (s *Session) secs() int {
	if s.Seconds > 0 {
		return s.Seconds
	}
	return 60
}

func (s *Session) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// begin notes, once per session, which devices there are already: what comes after is found.
// Called with mu held.
func (s *Session) begin(ctx context.Context) {
	if s.known != nil {
		return
	}
	s.known = map[string]bool{}
	for _, d := range s.D.View(ctx).Devices {
		s.known[d.ID] = true
	}
	if s.until == nil {
		s.until = map[string]time.Time{}
	}
}

// Start switches a section's install mode on for its time; again, it starts the time anew
// ("Verlängern"). The HmIP section sends the codes given as a whitelist when there are any.
// Starting the BidCos section leaves a serial number that failed before behind: the key given
// next is for the device the install mode hears, not for that one.
func (s *Session) Start(ctx context.Context, section string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if section == BidCos {
		s.serial = ""
	}
	return s.start(ctx, section)
}

func (s *Session) start(ctx context.Context, section string) error {
	iface := ifaceOf(section)
	switch {
	case iface == "":
		return ErrSection
	case section == Wired:
		return ErrNoMode
	}
	s.begin(ctx)
	var err error
	switch section {
	case HmIP:
		if s.since == "" && s.P != nil {
			// the window of this session in the system's own clock
			if p, perr := s.P.Pairing(ctx, ""); perr == nil {
				s.since = p.Now
			}
		}
		if len(s.codes) > 0 {
			list := make([]map[string]string, 0, len(s.codes))
			for _, c := range s.codes {
				e := map[string]string{"ADDRESS": c.SGTIN}
				if c.Key != "" {
					e["KEY_MODE"], e["KEY"] = "LOCAL", c.Key
				}
				list = append(list, e)
			}
			_, err = s.C.Call(ctx, iface, "setInstallModeWithWhitelist", true, s.secs(), list)
		} else {
			// two arguments only: a third breaks hmipserver's call (homematic-manager task 28)
			_, err = s.C.Call(ctx, iface, "setInstallMode", true, s.secs())
		}
	default:
		mode := 1
		if s.keySent {
			mode = 2 // the install mode with the temporary key
		}
		_, err = s.C.Call(ctx, iface, "setInstallMode", true, s.secs(), mode)
	}
	if err != nil {
		return err
	}
	s.until[section] = s.now().Add(time.Duration(s.secs()) * time.Second)
	return nil
}

// Stop switches a section's install mode off.
func (s *Session) Stop(ctx context.Context, section string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	iface := ifaceOf(section)
	switch {
	case iface == "":
		return ErrSection
	case section == Wired:
		return ErrNoMode
	}
	if _, err := s.C.Call(ctx, iface, "setInstallMode", false); err != nil {
		return err
	}
	delete(s.until, section)
	return nil
}

// Close ends the session: every install mode it started is switched off, the codes, the found
// devices and the window are forgotten.
func (s *Session) Close(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for section, until := range s.until {
		if until.After(s.now()) {
			_, _ = s.C.Call(ctx, ifaceOf(section), "setInstallMode", false)
		}
	}
	s.until, s.known, s.codes, s.since, s.serial, s.found, s.keySent = nil, nil, nil, "", "", nil, false
}

// running says whether a section's install mode runs by the session's own count. mu held.
func (s *Session) running(section string) bool {
	return s.until != nil && s.until[section].After(s.now())
}

// AddCode adds an HmIP device's code; a running HmIP install mode is started again with it.
// The same SGTIN again replaces its key.
func (s *Session) AddCode(ctx context.Context, sgtin, key string) (Code, error) {
	c, err := ParseCode(sgtin, key)
	if err != nil {
		return Code{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	replaced := false
	for i := range s.codes {
		if s.codes[i].SGTIN == c.SGTIN {
			s.codes[i], replaced = c, true
		}
	}
	if !replaced {
		s.codes = append(s.codes, c)
	}
	if s.running(HmIP) {
		return c, s.start(ctx, HmIP)
	}
	return c, nil
}

// RemoveCode takes a code off the list; a running HmIP install mode is started again without it.
func (s *Session) RemoveCode(ctx context.Context, sgtin string) error {
	sgtin = plain(sgtin)
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.codes[:0]
	for _, c := range s.codes {
		if c.SGTIN != sgtin {
			kept = append(kept, c)
		}
	}
	s.codes = kept
	if s.running(HmIP) {
		return s.start(ctx, HmIP)
	}
	return nil
}

// TempKey is the WebUI's "Schlüssel setzen und erneut versuchen": the security key of the BidCos
// device that holds another one, then the attempt again - the serial number's, or the install
// mode with the temporary key.
func (s *Session) TempKey(ctx context.Context, key string) error {
	if strings.TrimSpace(key) == "" {
		return ErrTempKey
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.C.Call(ctx, model.BidCosRF, "setTempKey", key); err != nil {
		return err
	}
	_, _ = s.C.Call(ctx, model.BidCosRF, "getKeyMismatchDevice", true)
	s.keySent = true
	if s.serial != "" {
		return s.addSerial(ctx, s.serial)
	}
	return s.start(ctx, BidCos)
}

// AddSerial teaches a BidCos device in by its serial number (the WebUI's "Gerät mit
// Seriennummer anlernen"); not every device can.
func (s *Session) AddSerial(ctx context.Context, serial string) error {
	serial = strings.ToUpper(strings.TrimSpace(serial))
	if len(serial) < 5 || len(serial) > 16 || strings.ContainsAny(serial, " :/") {
		return ErrSerial
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.begin(ctx)
	return s.addSerial(ctx, serial)
}

func (s *Session) addSerial(ctx context.Context, serial string) error {
	s.serial = serial
	mode := 1
	if s.keySent {
		mode = 2
	}
	if _, err := s.C.Call(ctx, model.BidCosRF, "addDevice", serial, mode); err != nil {
		return err
	}
	s.serial = ""
	return nil
}

// Search searches the wired bus for new devices (the WebUI's "Geräte suchen") and answers how
// many joined.
func (s *Session) Search(ctx context.Context) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.begin(ctx)
	raw, err := s.C.Call(ctx, model.BidCosWired, "searchDevices")
	if err != nil {
		return 0, err
	}
	var n int
	_ = json.Unmarshal(raw, &n)
	s.found = &n
	return n, nil
}

// Status is what the dialog shows.
type Status struct {
	Sections []Section `json:"sections"`
	// Found are the devices that appeared since the dialog started, by their key.
	Found []string `json:"found"`
	// Failures are the HmIP pairings that failed in this session and match no code.
	Failures []Failure `json:"failures"`
	// KeyServerMode is hmipserver's key-server mode (LOCAL: no key server is asked).
	KeyServerMode string `json:"keyserver_mode,omitempty"`
}

// Section is one radio type's part of the dialog.
type Section struct {
	ID        string `json:"id"`
	Interface string `json:"interface"`
	// Up: its interface is there and answers.
	Up bool `json:"up"`
	// Remaining is the install mode's time left in seconds (0: not active).
	Remaining int `json:"remaining"`
	// Codes are the HmIP codes given, each with its state.
	Codes []CodeState `json:"codes,omitempty"`
	// Mismatch is the serial number of a BidCos device that holds another security key.
	Mismatch string `json:"mismatch,omitempty"`
	// Searched is how many wired devices the last search found.
	Searched *int `json:"searched,omitempty"`
	// Error is why the section's state could not be read.
	Error string `json:"error,omitempty"`
}

// CodeState is a code of the list: waiting for its device, paired, or failed with the system's
// sentence why.
type CodeState struct {
	SGTIN   string       `json:"sgtin"`
	Key     bool         `json:"key"`
	State   string       `json:"state"`
	Message *sysapi.Text `json:"message,omitempty"`
}

// Failure is a failed HmIP pairing of a device that is not on the list of codes.
type Failure struct {
	SGTIN   string       `json:"sgtin"`
	Reason  string       `json:"reason"`
	Message *sysapi.Text `json:"message,omitempty"`
}

// Status reads the dialog's state: each section's install mode, the codes, the devices found and
// the failures.
func (s *Session) Status(ctx context.Context) Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	view := s.D.View(ctx)
	up := map[string]bool{}
	for _, i := range view.Interfaces {
		up[i.Name] = i.Up
	}
	st := Status{Found: []string{}, Failures: []Failure{}}
	if s.known != nil {
		for _, d := range view.Devices {
			if !s.known[d.ID] && !d.Group && !d.Foreign {
				st.Found = append(st.Found, d.ID)
			}
		}
	}
	var attempts map[string]sysapi.Attempt
	if s.P != nil && (s.since != "" || len(s.codes) > 0) {
		if p, err := s.P.Pairing(ctx, s.since); err == nil {
			st.KeyServerMode = p.KeyServerMode
			attempts = map[string]sysapi.Attempt{}
			for _, a := range p.Attempts {
				attempts[strings.ToUpper(a.SGTIN)] = a
			}
		}
	} else if s.P != nil {
		if p, err := s.P.Pairing(ctx, ""); err == nil {
			st.KeyServerMode = p.KeyServerMode
		}
	}
	coded := map[string]bool{}
	for _, sec := range sections {
		isUp, present := up[sec.iface]
		if !present {
			continue
		}
		out := Section{ID: sec.id, Interface: sec.iface, Up: isUp}
		if isUp && sec.id != Wired {
			raw, err := s.C.Call(ctx, sec.iface, "getInstallMode")
			if err != nil {
				out.Error = err.Error()
			} else {
				_ = json.Unmarshal(raw, &out.Remaining)
			}
		}
		switch sec.id {
		case HmIP:
			for _, c := range s.codes {
				cs := CodeState{SGTIN: c.SGTIN, Key: c.Key != "", State: "waiting"}
				coded[c.SGTIN] = true
				if a, ok := attempts[c.SGTIN]; ok {
					switch {
					case a.Outcome == "included":
						cs.State = "paired"
					case a.Failed:
						cs.State, cs.Message = "failed", a.Message
					}
				}
				out.Codes = append(out.Codes, cs)
			}
		case BidCos:
			if isUp && s.known != nil {
				if raw, err := s.C.Call(ctx, sec.iface, "getKeyMismatchDevice", false); err == nil {
					_ = json.Unmarshal(raw, &out.Mismatch)
				}
			}
		case Wired:
			out.Searched = s.found
		}
		st.Sections = append(st.Sections, out)
	}
	for sgtin, a := range attempts {
		if a.Failed && !coded[sgtin] {
			st.Failures = append(st.Failures, Failure{SGTIN: sgtin, Reason: a.Reason, Message: a.Message})
		}
	}
	sort.Slice(st.Failures, func(i, j int) bool { return st.Failures[i].SGTIN < st.Failures[j].SGTIN })
	return st
}
