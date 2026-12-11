// Package settings is the daemon's part of "Gerät einstellen" (plan §9.6): it reads a device's
// MASTER paramsets - the device's own and its channels', each with its description, its values
// and the id by which the WebUI picks a form - and writes the changes the page sends, one
// putParamset per paramset, after checking every value against the description. The forms, the
// simple view and the cross-validation rules are the shared package's in the page; the check here
// is the last line before the interface process, which may take a wrong value for good (an HmIP
// channel that once got an unknown parameter refuses every later write).
package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-logic/internal/pace"
)

// Caller is the slice of the system's client the settings use (litesource.Client).
type Caller interface {
	Call(ctx context.Context, iface, method string, params ...any) (json.RawMessage, error)
	ParamsetsFor(ctx context.Context, iface string, addresses []string, paramset string) (map[string]string, litesource.ParamsetCache, map[string]string, error)
}

// Master is the paramset the settings page shows and writes.
const Master = "MASTER"

// ErrUnknown is a device the interface does not know, or an address that is not one of its own.
var ErrUnknown = errors.New("unknown device")

// Problem is a value the description does not allow.
type Problem struct {
	Address string `json:"address"`
	Param   string `json:"param"`
	// Code: unknown-parameter, not-writable, wrong-type, out-of-range, too-long.
	Code    string `json:"code"`
	Message string `json:"message"`
}

// InvalidError lists the values that stopped a write; nothing was written.
type InvalidError struct {
	Problems []Problem
}

func (e *InvalidError) Error() string {
	parts := make([]string, 0, len(e.Problems))
	for _, p := range e.Problems {
		parts = append(parts, p.Address+" "+p.Param+": "+p.Message)
	}
	return "invalid values: " + strings.Join(parts, "; ")
}

// Entry is one MASTER paramset of the device: the device's own (Index -1) or a channel's.
type Entry struct {
	Address string `json:"address"`
	// Index is the channel's number, -1 for the device.
	Index int `json:"index"`
	// Type is the channel's TYPE, "" for the device.
	Type string `json:"type"`
	// Visible is the description's FLAGS bit 0 (the WebUI hides a channel without it).
	Visible bool `json:"visible"`
	// ParamsetID is what getParamsetId answered ("" when the interface has none).
	ParamsetID  string                     `json:"paramset_id,omitempty"`
	Description map[string]json.RawMessage `json:"description"`
	Values      map[string]json.RawMessage `json:"values"`
	// Error says why the paramset could not be read; Description and Values are then empty.
	Error string `json:"error,omitempty"`
	// Calibration: the channel's VALUES have the automatic calibration run (SELF_CALIBRATION)
	// and its MASTER the flag it depends on; the page offers the run while the flag is on.
	Calibration bool `json:"calibration,omitempty"`
}

// Device is what the settings page gets: the device's and its channels' descriptions (the
// week programme's target channels need them) and every MASTER paramset.
type Device struct {
	Interface string `json:"interface"`
	Address   string `json:"address"`
	Type      string `json:"type"`
	// Descriptions are the device's own description and its channels', as the process gives them.
	Descriptions []json.RawMessage `json:"descriptions"`
	Paramsets    []Entry           `json:"paramsets"`
}

// Write is the changed values of one paramset.
type Write struct {
	Address string                     `json:"address"`
	Values  map[string]json.RawMessage `json:"values"`
}

// Outcome is what became of one paramset's write: done, or the process's error.
type Outcome struct {
	Address string `json:"address"`
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
}

// Result is a write's answer: every paramset's outcome, and whether the device still has
// configuration data waiting for it (CONFIG_PENDING of its maintenance channel).
type Result struct {
	Results []Outcome `json:"results"`
	Pending bool      `json:"pending"`
}

// Service reads and writes the settings.
type Service struct {
	C Caller
	// Parallel bounds the calls at once (4).
	Parallel int
	// Pace takes the interface's write turn and keeps the gap between two radio writes; nil is
	// the process's shared pacer.
	Pace *pace.Pacer
}

// Progress is how far a save is: Waiting while another change on the interface is being sent,
// then Done of Total paramsets written (Address is the one being sent next).
type Progress struct {
	Waiting bool   `json:"waiting,omitempty"`
	Done    int    `json:"done"`
	Total   int    `json:"total"`
	Address string `json:"address,omitempty"`
}

type description struct {
	Address   string   `json:"ADDRESS"`
	Type      string   `json:"TYPE"`
	Parent    string   `json:"PARENT"`
	Children  []string `json:"CHILDREN"`
	Paramsets []string `json:"PARAMSETS"`
	Flags     int      `json:"FLAGS"`
	Index     *int     `json:"INDEX"`
}

func (d description) has(paramset string) bool {
	for _, p := range d.Paramsets {
		if p == paramset {
			return true
		}
	}
	return false
}

// describe reads one description; an unknown address is ErrUnknown.
func (s *Service) describe(ctx context.Context, iface, address string) (description, json.RawMessage, error) {
	raw, err := s.C.Call(ctx, iface, "getDeviceDescription", address)
	if err != nil {
		var re *litesource.RPCError
		if errors.As(err, &re) && re.Code != -32000 {
			return description{}, nil, fmt.Errorf("%w: %s %s", ErrUnknown, iface, address)
		}
		return description{}, nil, err
	}
	var d description
	if err := json.Unmarshal(raw, &d); err != nil || d.Address == "" {
		return description{}, nil, fmt.Errorf("%w: %s %s", ErrUnknown, iface, address)
	}
	return d, raw, nil
}

// family reads the device and its channels' descriptions, the device first.
func (s *Service) family(ctx context.Context, iface, address string) ([]description, []json.RawMessage, error) {
	dev, raw, err := s.describe(ctx, iface, address)
	if err != nil {
		return nil, nil, err
	}
	if dev.Parent != "" {
		return nil, nil, fmt.Errorf("%w: %s is a channel", ErrUnknown, address)
	}
	descs := make([]description, 1+len(dev.Children))
	raws := make([]json.RawMessage, 1+len(dev.Children))
	descs[0], raws[0] = dev, raw
	err = s.each(ctx, len(dev.Children), func(ctx context.Context, i int) error {
		d, r, err := s.describe(ctx, iface, dev.Children[i])
		descs[i+1], raws[i+1] = d, r
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	return descs, raws, nil
}

// each runs f for 0..n-1, at most Parallel at once; the first error wins.
func (s *Service) each(ctx context.Context, n int, f func(ctx context.Context, i int) error) error {
	par := s.Parallel
	if par <= 0 {
		par = 4
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	sem := make(chan struct{}, par)
	var wg sync.WaitGroup
	var once sync.Once
	var first error
	for i := 0; i < n; i++ {
		sem <- struct{}{}
		wg.Add(1)
		go func(i int) {
			defer func() { <-sem; wg.Done() }()
			if err := f(ctx, i); err != nil {
				once.Do(func() { first = err; cancel() })
			}
		}(i)
	}
	wg.Wait()
	return first
}

// rawParams turns a description into the raw JSON of each parameter (litesource keeps it whole).
func rawParams(p litesource.Paramset) map[string]json.RawMessage {
	out := make(map[string]json.RawMessage, len(p))
	for k, v := range p {
		out[k] = v.Raw
	}
	return out
}

// Read answers the device's settings.
func (s *Service) Read(ctx context.Context, iface, address string) (Device, error) {
	descs, raws, err := s.family(ctx, iface, address)
	if err != nil {
		return Device{}, err
	}
	out := Device{Interface: iface, Address: descs[0].Address, Type: descs[0].Type, Descriptions: raws, Paramsets: []Entry{}}
	var addrs []string
	for i, d := range descs {
		if !d.has(Master) {
			continue
		}
		e := Entry{Address: d.Address, Index: -1, Type: "", Visible: d.Flags&1 != 0}
		if i > 0 {
			e.Type = d.Type
			e.Index = channelIndex(d)
		}
		out.Paramsets = append(out.Paramsets, e)
		addrs = append(addrs, d.Address)
	}
	if len(addrs) == 0 {
		return out, nil
	}
	keys, sets, errs, err := s.C.ParamsetsFor(ctx, iface, addrs, Master)
	if err != nil {
		return Device{}, err
	}
	err = s.each(ctx, len(out.Paramsets), func(ctx context.Context, i int) error {
		e := &out.Paramsets[i]
		if msg, bad := errs[e.Address]; bad {
			e.Error = msg
			return nil
		}
		set, ok := sets[keys[e.Address]]
		if !ok {
			e.Error = "no description"
			return nil
		}
		e.Description = rawParams(set)
		raw, err := s.C.Call(ctx, iface, "getParamset", e.Address, Master)
		if err != nil {
			if isDown(err) {
				return err
			}
			e.Error = err.Error()
			e.Description = nil
			return nil
		}
		if err := json.Unmarshal(raw, &e.Values); err != nil {
			e.Error = "the values could not be read: " + err.Error()
			e.Description = nil
			return nil
		}
		if e.Values == nil {
			e.Values = map[string]json.RawMessage{}
		}
		// the WebUI picks a form by this id; a process without it answers an error or nothing
		if id, err := s.C.Call(ctx, iface, "getParamsetId", e.Address, Master); err == nil {
			_ = json.Unmarshal(id, &e.ParamsetID)
		}
		return nil
	})
	if err != nil {
		return Device{}, err
	}
	s.markCalibration(ctx, iface, descs, out.Paramsets)
	return out, nil
}

// isDown says whether an error is the process not answering (lite-rpc's -32000, or no answer).
func isDown(err error) bool {
	var re *litesource.RPCError
	if errors.As(err, &re) {
		return re.Code == -32000
	}
	return true
}

func channelIndex(d description) int {
	if d.Index != nil {
		return *d.Index
	}
	if i := strings.LastIndexByte(d.Address, ':'); i >= 0 {
		n := 0
		for _, c := range d.Address[i+1:] {
			if c < '0' || c > '9' {
				return -1
			}
			n = n*10 + int(c-'0')
		}
		return n
	}
	return -1
}

// Save checks every value against its description and, when all pass, writes each paramset;
// a value that does not pass stops the whole write (InvalidError) before anything is sent.
func (s *Service) Save(ctx context.Context, iface, address string, writes []Write) (Result, error) {
	return s.SaveWith(ctx, iface, address, writes, nil)
}

// SaveWith is Save that tells progress how far it is: the paramsets go out one after another in
// the interface's write turn, paced on a radio interface (package pace).
func (s *Service) SaveWith(ctx context.Context, iface, address string, writes []Write, progress func(Progress)) (Result, error) {
	if progress == nil {
		progress = func(Progress) {}
	}
	descs, _, err := s.family(ctx, iface, address)
	if err != nil {
		return Result{}, err
	}
	own := map[string]description{}
	for _, d := range descs {
		own[d.Address] = d
	}
	var addrs []string
	seen := map[string]bool{}
	for _, w := range writes {
		d, ok := own[w.Address]
		if !ok || !d.has(Master) {
			return Result{}, fmt.Errorf("%w: %s has no MASTER paramset of %s", ErrUnknown, w.Address, address)
		}
		if seen[w.Address] {
			return Result{}, &InvalidError{Problems: []Problem{{Address: w.Address, Code: "duplicate", Message: "the paramset is named twice"}}}
		}
		seen[w.Address] = true
		addrs = append(addrs, w.Address)
	}
	res := Result{Results: []Outcome{}}
	if len(addrs) == 0 {
		return res, nil
	}
	keys, sets, errs, err := s.C.ParamsetsFor(ctx, iface, addrs, Master)
	if err != nil {
		return Result{}, err
	}
	var problems []Problem
	payloads := make([]map[string]any, len(writes))
	for i, w := range writes {
		if msg, bad := errs[w.Address]; bad {
			return Result{}, fmt.Errorf("%w: %s: %s", ErrUnknown, w.Address, msg)
		}
		set := sets[keys[w.Address]]
		payloads[i] = map[string]any{}
		for _, name := range sortedKeys(w.Values) {
			v, p := Check(set, name, w.Values[name])
			if p != nil {
				p.Address = w.Address
				problems = append(problems, *p)
				continue
			}
			payloads[i][name] = v
		}
	}
	if len(problems) > 0 {
		return Result{}, &InvalidError{Problems: problems}
	}
	total := 0
	for i := range writes {
		if len(payloads[i]) > 0 {
			total++
		}
	}
	turn, err := s.Pace.Acquire(ctx, iface, func() { progress(Progress{Waiting: true, Total: total}) })
	if err != nil {
		return Result{}, err
	}
	defer turn.Release()
	done := 0
	for i, w := range writes {
		if len(payloads[i]) == 0 {
			res.Results = append(res.Results, Outcome{Address: w.Address, OK: true})
			continue
		}
		progress(Progress{Done: done, Total: total, Address: w.Address})
		err := turn.Write(ctx, func() error {
			_, err := s.C.Call(ctx, iface, "putParamset", w.Address, Master, payloads[i])
			return err
		})
		done++
		if err != nil {
			res.Results = append(res.Results, Outcome{Address: w.Address, Error: err.Error()})
			continue
		}
		res.Results = append(res.Results, Outcome{Address: w.Address, OK: true})
	}
	turn.Release()
	progress(Progress{Done: done, Total: total})
	res.Pending = s.pending(ctx, iface, descs)
	return res, nil
}

// pending reads CONFIG_PENDING of the device's maintenance channel (:0); false where it has none.
func (s *Service) pending(ctx context.Context, iface string, descs []description) bool {
	for _, d := range descs[1:] {
		if channelIndex(d) != 0 {
			continue
		}
		raw, err := s.C.Call(ctx, iface, "getValue", d.Address, "CONFIG_PENDING")
		if err != nil {
			return false
		}
		var on bool
		_ = json.Unmarshal(raw, &on)
		return on
	}
	return false
}
