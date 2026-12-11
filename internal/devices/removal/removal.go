// Package removal is the devices area's part of deleting and exchanging a device (decision D-129,
// ported from lite-addon-devices): what goes with a device before it is deleted (its direct device
// connections; the programs, variables and device helpers that name it are Logic's own and the
// page asks them beside this), the delete with the WebUI's options - "Gerät in den Werkszustand
// zurücksetzen" (flag 1), "Gerät ablernen" (0), and for a device that cannot be reached
// "Später automatisch löschen" (+4, cancellable with abortDeleteDevice) or "Aus Homematic
// Zentrale löschen" (+2) - and "Tauschen": the devices a new device can take the place of
// (listReplaceableDevices) and the exchange itself (replaceDevice).
//
// The metadata follows on the system's side: the system removes a deleted device's names and
// rooms, and moves them to the new device on an exchange. Neither is undoable, and the page says
// so before the click.
package removal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/model"
	"github.com/openccu-lite/lite-addon-logic/internal/pace"
)

// Caller sends a lite-rpc call to an interface process (litesource.Client).
type Caller interface {
	Call(ctx context.Context, iface, method string, params ...any) (json.RawMessage, error)
}

// Devices is what the removal reads of the model and marks in it (model.Model).
type Devices interface {
	Target(id string) (model.Target, bool)
	SetDeferred(id string, on bool) bool
}

// The delete's flags, as the interface processes and the WebUI have them.
const (
	FlagReset = 1 // in den Werkszustand zurücksetzen
	FlagForce = 2 // aus Homematic Zentrale löschen, also when it cannot be reached
	FlagDefer = 4 // später automatisch löschen, once it is reachable again
)

var (
	// ErrUnknown is a device the model or its interface process does not know.
	ErrUnknown = errors.New("unknown device")
	// ErrNotHere is a device that is not deleted or exchanged here: a group (the groups page
	// deletes it), a device of a foreign interface.
	ErrNotHere = errors.New("the device is not deleted here")
	// ErrFlags is a combination of flags the WebUI does not offer for the device.
	ErrFlags = errors.New("these delete options are not offered for the device")
	// ErrNotReplaceable is an old device the new one cannot take the place of.
	ErrNotReplaceable = errors.New("the device cannot take the place of that one")
)

// Failed is an interface process's refusal of a delete or an exchange - most often a device that
// did not answer; the page then offers the ways out.
type Failed struct {
	Code    int
	Message string
}

func (e *Failed) Error() string {
	return fmt.Sprintf("the system refused it (%d): %s", e.Code, e.Message)
}

// Link is a direct device connection of the device.
type Link struct {
	Sender   string `json:"sender"`
	Receiver string `json:"receiver"`
	Name     string `json:"name,omitempty"`
	// Internal: sender and receiver are channels of the device itself (expert mode shows them).
	Internal bool `json:"internal,omitempty"`
}

// Options are the delete options the WebUI offers for the device.
type Options struct {
	// Reset: "Gerät in den Werkszustand zurücksetzen"; Remove: "Gerät ablernen" (not on HmIP,
	// which always resets); Replace: "Tauschen" (BidCos only: hmipserver has no exchange).
	Reset   bool `json:"reset"`
	Remove  bool `json:"remove"`
	Replace bool `json:"replace"`
}

// Impact is what the delete dialog says before the click.
type Impact struct {
	Interface string  `json:"interface"`
	Address   string  `json:"address"`
	Options   Options `json:"options"`
	Links     []Link  `json:"links"`
	// LinksError says why the links could not be read ("" when they could).
	LinksError string `json:"links_error,omitempty"`
}

// Service deletes and exchanges devices.
type Service struct {
	C Caller
	D Devices
	// Pace takes the interface's write turn for a delete, its cancel and an exchange, so they
	// never slip between the paramsets of a settings save; nil is the process's shared pacer.
	Pace *pace.Pacer
}

// write sends one writing call in the interface's turn.
func (s *Service) write(ctx context.Context, iface, method string, params ...any) error {
	return s.Pace.Do(ctx, iface, func() error {
		_, err := s.C.Call(ctx, iface, method, params...)
		return err
	})
}

func (s *Service) target(id string) (model.Target, error) {
	t, ok := s.D.Target(id)
	if !ok {
		return model.Target{}, ErrUnknown
	}
	if t.Group || t.Foreign {
		return model.Target{}, ErrNotHere
	}
	return t, nil
}

func options(iface string) Options {
	bidcos := iface == model.BidCosRF || iface == model.BidCosWired
	return Options{Reset: true, Remove: iface != model.HmIPRF, Replace: bidcos}
}

// Impact answers what goes with the device and what the dialog offers.
func (s *Service) Impact(ctx context.Context, id string) (Impact, error) {
	t, err := s.target(id)
	if err != nil {
		return Impact{}, err
	}
	out := Impact{Interface: t.Interface, Address: t.Address, Options: options(t.Interface), Links: []Link{}}
	out.Links, err = s.links(ctx, t)
	if err != nil {
		out.Links, out.LinksError = []Link{}, err.Error()
	}
	return out, nil
}

// links reads the links of each of the device's channels (a channel's getLinks is the process's
// own bookkeeping, no radio traffic), each once.
func (s *Service) links(ctx context.Context, t model.Target) ([]Link, error) {
	own := map[string]bool{t.Address: true}
	for _, c := range t.Channels {
		own[c] = true
	}
	seen := map[string]bool{}
	out := []Link{}
	for _, c := range t.Channels {
		raw, err := s.C.Call(ctx, t.Interface, "getLinks", c, 0)
		if err != nil {
			return nil, err
		}
		var list []struct {
			Sender   string `json:"SENDER"`
			Receiver string `json:"RECEIVER"`
			Name     string `json:"NAME"`
		}
		if len(raw) > 0 && raw[0] == '[' {
			if err := json.Unmarshal(raw, &list); err != nil {
				return nil, err
			}
		}
		for _, l := range list {
			k := l.Sender + ">" + l.Receiver
			if seen[k] {
				continue
			}
			seen[k] = true
			out = append(out, Link{Sender: l.Sender, Receiver: l.Receiver, Name: l.Name, Internal: own[l.Sender] && own[l.Receiver]})
		}
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].Sender != out[b].Sender {
			return out[a].Sender < out[b].Sender
		}
		return out[a].Receiver < out[b].Receiver
	})
	return out, nil
}

// Valid says whether flags is a combination the WebUI offers for a device of iface: reset or
// (not on HmIP) remove, and at most one of the two ways out for a device that cannot be reached.
func Valid(iface string, flags int) bool {
	base, extra := flags&FlagReset, flags&^FlagReset
	if extra != 0 && extra != FlagForce && extra != FlagDefer {
		return false
	}
	return base == FlagReset || options(iface).Remove
}

// failure turns an interface process's answer into the service's errors.
func failure(err error) error {
	var re *litesource.RPCError
	if errors.As(err, &re) {
		switch {
		case re.Code == -2:
			return ErrUnknown
		case re.Code > -1000:
			// a fault of the process (lite-rpc's own refusals are -32xxx)
			return &Failed{Code: re.Code, Message: re.Message}
		}
	}
	return err
}

// Delete deletes a device with the flags; deferred says the delete waits until the device is
// reachable again (the page then offers to cancel it).
func (s *Service) Delete(ctx context.Context, id string, flags int) (deferred bool, err error) {
	t, err := s.target(id)
	if err != nil {
		return false, err
	}
	if !Valid(t.Interface, flags) {
		return false, ErrFlags
	}
	if err := s.write(ctx, t.Interface, "deleteDevice", t.Address, flags); err != nil {
		return false, failure(err)
	}
	if flags&FlagDefer != 0 {
		// a device that answered went at once; the model forgets it with the process's message
		s.D.SetDeferred(id, true)
		return true, nil
	}
	return false, nil
}

// Abort cancels a delete that waits for the device.
func (s *Service) Abort(ctx context.Context, id string) error {
	t, err := s.target(id)
	if err != nil {
		return err
	}
	if err := s.write(ctx, t.Interface, "abortDeleteDevice", t.Address); err != nil {
		return failure(err)
	}
	s.D.SetDeferred(id, false)
	return nil
}

// Replaceable answers the devices (their keys) the device can take the place of: those of its
// type that cannot be reached, as the interface process says.
func (s *Service) Replaceable(ctx context.Context, id string) ([]string, error) {
	t, err := s.target(id)
	if err != nil {
		return nil, err
	}
	if !options(t.Interface).Replace {
		return []string{}, nil
	}
	raw, err := s.C.Call(ctx, t.Interface, "listReplaceableDevices", t.Address)
	if err != nil {
		return nil, failure(err)
	}
	out := []string{}
	var list []struct {
		Address string `json:"ADDRESS"`
		Parent  string `json:"PARENT"`
	}
	if len(raw) == 0 || raw[0] != '[' {
		// hmipserver answers an empty body whatever it is asked
		return out, nil
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	for _, d := range list {
		if d.Address == "" || d.Parent != "" || strings.Contains(d.Address, ":") {
			continue
		}
		out = append(out, t.Interface+"/"+d.Address)
	}
	sort.Strings(out)
	return out, nil
}

// Replace lets the device (newID) take the place of old: its configuration and links go over,
// the old device is deleted, the system moves its names and rooms.
func (s *Service) Replace(ctx context.Context, newID, old string) error {
	t, err := s.target(newID)
	if err != nil {
		return err
	}
	ok, err := s.Replaceable(ctx, newID)
	if err != nil {
		return err
	}
	found := false
	for _, id := range ok {
		found = found || id == old
	}
	if !found {
		return ErrNotReplaceable
	}
	_, oldAddress, _ := strings.Cut(old, "/")
	if err := s.write(ctx, t.Interface, "replaceDevice", oldAddress, t.Address); err != nil {
		return failure(err)
	}
	return nil
}
