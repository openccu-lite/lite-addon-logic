// Package firmware is the device firmware page's daemon side (plan §9.5, decision D-8): what the
// system knows of each device's firmware beyond its description (eQ-3's newest version, whether
// the device can be updated over the air at all, a running transfer), and the batch that updates
// the selected devices one after another.
//
// Where the files come from stays the system's: its Firmware page downloads them from eQ-3 and
// delivers them to the interfaces; this package only starts the update of a device whose
// interface has the file. The interfaces differ in how:
//
//   - HmIP-RF transfers a delivered file to its devices by itself in the background; once a
//     device is READY_FOR_UPDATE, installFirmware makes it install. A device that is still
//     being sent its file cannot be started.
//   - The others (BidCos-RF) offer the file as AVAILABLE_FIRMWARE; updateFirmware transfers and
//     installs it, and the call lasts as long as that does: the system's lite-rpc allows it 20
//     minutes, and the call is given as long (CallTimeout).
//
// The batch never runs two updates at once and waits while the radio is busy (an interface's
// duty cycle at 80 % or more), so a large batch does not exhaust the radio's airtime.
package firmware

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"sync"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/model"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/sysapi"
)

// Caller calls an interface process through lite-rpc.
type Caller interface {
	Call(ctx context.Context, iface, method string, params ...any) (json.RawMessage, error)
}

// System is the part of the system API the page reads (sysapi.Client).
type System interface {
	Firmware(ctx context.Context) (*sysapi.Firmware, error)
	Health(ctx context.Context) (*sysapi.Health, error)
}

// Devices answers the device model; Seeder takes the transfers the system reports (model.Model).
type Devices interface {
	View(ctx context.Context) model.View
}

// Seeder takes the transfers the system knows into the model.
type Seeder interface {
	SetTransfers(map[string]*sysapi.Transfer)
}

// The states of a batch's item.
const (
	Queued  = "queued"  // waits for its turn
	Waiting = "waiting" // its turn, but the radio is busy
	Running = "running" // the update was started and runs
	Pending = "pending" // the device installs when it wakes up or its system button is pressed
	Done    = "done"    // the device has its new firmware
	Started = "started" // started; it had not finished when the batch went on
	Failed  = "failed"
	Skipped = "skipped" // nothing to start: no update, or HmIP still being sent its file
)

// Reasons an item was skipped or failed, for the page's words.
const (
	ReasonNoUpdate     = "no-update"
	ReasonTransferring = "transferring"
	ReasonGone         = "gone"
	ReasonRefused      = "refused"
	ReasonCancelled    = "cancelled"
	ReasonAutomatic    = "automatic"   // the access point updates itself
	ReasonUnsupported  = "unsupported" // its firmware cannot update itself yet
)

// Item is one device of the batch.
type Item struct {
	ID     string `json:"id"`
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
	Error  string `json:"error,omitempty"`
}

// Info is what the system knows of a device's firmware beyond its description.
type Info struct {
	// Latest is eQ-3's newest version for the type; NotListed: eQ-3 lists none.
	Latest    string `json:"latest,omitempty"`
	NotListed bool   `json:"not_listed,omitempty"`
	// NotUpdatable: the interface says the device cannot be updated over the air.
	NotUpdatable bool `json:"not_updatable,omitempty"`
}

// Status is GET /api/v1/firmware's answer.
type Status struct {
	// Fetch says whether the system downloads device firmware from eQ-3 (its Firmware page's
	// switch); LastRun when it last looked.
	Fetch   bool            `json:"fetch"`
	LastRun string          `json:"last_run,omitempty"`
	Devices map[string]Info `json:"devices"`
	// SystemError: the system's firmware state could not be read.
	SystemError string `json:"system_error,omitempty"`
	Batch       []Item `json:"batch"`
	// Busy: the batch waits because the radio is busy (BusyInterface's duty cycle).
	Busy          bool   `json:"busy,omitempty"`
	BusyInterface string `json:"busy_interface,omitempty"`
}

// CallTimeout caps one update call: rfd's updateFirmware lasts as long as the transfer, and the
// system's lite-rpc allows it 20 minutes.
const CallTimeout = 21 * time.Minute

// Errors of Update.
var (
	ErrNothing = errors.New("no device given")
)

// Runner is the firmware page's daemon side. Set C, S, D (and T); the zero durations are the
// defaults.
type Runner struct {
	C Caller
	S System
	D Devices
	T Seeder
	// BusyWait is how long the batch waits before it asks again whether the radio is still busy
	// (30 s); Poll how often it looks at a started update (1 s); Settle how long it follows one
	// before it goes on (15 min); Cache how long the system's firmware state is kept (30 s).
	BusyWait, Poll, Settle, Cache time.Duration
	Log                           func(string, ...any)

	mu       sync.Mutex
	items    []*Item
	running  bool
	busy     *sysapi.Health
	cached   *sysapi.Firmware
	cacheErr error
	cachedAt time.Time
	cancel   chan struct{}
}

func or(d, def time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return def
}

func (r *Runner) logf(f string, a ...any) {
	if r.Log != nil {
		r.Log(f, a...)
	}
}

// Status answers the page: the system's firmware state (read at most every Cache, or now with
// fresh) and the batch.
func (r *Runner) Status(ctx context.Context, fresh bool) Status {
	r.mu.Lock()
	stale := fresh || r.cachedAt.IsZero() || time.Since(r.cachedAt) > or(r.Cache, 30*time.Second)
	r.mu.Unlock()
	if stale {
		f, err := r.S.Firmware(ctx)
		r.mu.Lock()
		r.cached, r.cacheErr, r.cachedAt = f, err, time.Now()
		r.mu.Unlock()
		if err == nil && r.T != nil {
			t := map[string]*sysapi.Transfer{}
			for _, d := range f.Devices {
				if d.Transfer != nil {
					t[d.Interface+"/"+d.Address] = d.Transfer
				}
			}
			r.T.SetTransfers(t)
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	st := Status{Devices: map[string]Info{}, Batch: make([]Item, 0, len(r.items))}
	if r.cacheErr != nil {
		st.SystemError = r.cacheErr.Error()
	} else if f := r.cached; f != nil {
		st.Fetch, st.LastRun = f.Enabled, f.LastRun
		for _, d := range f.Devices {
			in := Info{Latest: d.Latest, NotListed: d.NotListed, NotUpdatable: d.Updatable != nil && !*d.Updatable}
			if in != (Info{}) {
				st.Devices[d.Interface+"/"+d.Address] = in
			}
		}
	}
	for _, it := range r.items {
		st.Batch = append(st.Batch, *it)
	}
	if r.busy != nil && r.busy.Busy {
		st.Busy, st.BusyInterface = true, r.busy.BusyInterface
	}
	return st
}

// Update puts devices into the batch (one already queued or running is not added twice) and
// starts it when it does not run. A finished batch's items are forgotten when a new one starts.
func (r *Runner) Update(ids []string) error {
	if len(ids) == 0 {
		return ErrNothing
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.running {
		r.items = nil
	}
	in := map[string]bool{}
	for _, it := range r.items {
		if it.State == Queued || it.State == Waiting || it.State == Running {
			in[it.ID] = true
		}
	}
	for _, id := range ids {
		if !in[id] {
			in[id] = true
			r.items = append(r.items, &Item{ID: id, State: Queued})
		}
	}
	if r.cancel == nil {
		r.cancel = make(chan struct{})
	}
	if !r.running {
		r.running = true
		go r.run()
	}
	return nil
}

// Cancel takes the devices that wait for their turn out of the batch; an update that runs goes
// on (it cannot be stopped).
func (r *Runner) Cancel() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, it := range r.items {
		if it.State == Queued || it.State == Waiting {
			it.State, it.Reason = Skipped, ReasonCancelled
		}
	}
	r.busy = nil
	if r.cancel != nil {
		close(r.cancel)
		r.cancel = nil
	}
}

// next is the next item to start, nil when there is none (the batch then ends). mu held.
func (r *Runner) next() *Item {
	for _, it := range r.items {
		if it.State == Queued {
			return it
		}
	}
	r.running, r.busy, r.cancel = false, nil, nil
	return nil
}

func (r *Runner) set(it *Item, state, reason, err string) {
	r.mu.Lock()
	it.State, it.Reason, it.Error = state, reason, err
	r.mu.Unlock()
}

func (r *Runner) run() {
	ctx := context.Background()
	for {
		r.mu.Lock()
		it, cancel := r.next(), r.cancel
		r.mu.Unlock()
		if it == nil {
			return
		}
		if !r.waitRadio(ctx, it, cancel) {
			continue
		}
		r.one(ctx, it, cancel)
	}
}

// waitRadio waits while the radio is busy; false when the batch was cancelled meanwhile. A
// system that cannot say is not waited for.
func (r *Runner) waitRadio(ctx context.Context, it *Item, cancel chan struct{}) bool {
	for {
		h, err := r.S.Health(ctx)
		r.mu.Lock()
		if it.State != Queued && it.State != Waiting {
			r.mu.Unlock()
			return false
		}
		if err != nil || !h.Busy {
			r.busy = nil
			r.mu.Unlock()
			return true
		}
		r.busy, it.State = h, Waiting
		r.mu.Unlock()
		select {
		case <-cancel:
			return false
		case <-time.After(or(r.BusyWait, 30*time.Second)):
		}
	}
}

// device finds a device in the model.
func (r *Runner) device(ctx context.Context, id string) (model.Device, bool) {
	for _, d := range r.D.View(ctx).Devices {
		if d.ID == id {
			return d, true
		}
	}
	return model.Device{}, false
}

// liveOld are the access points whose firmware below 2.1 cannot update itself over the network
// (LIVE_NEW_FIRMWARE_AVAILABLE); liveAuto the ones that update by themselves (the WebUI's
// ic_deviceFirmwareOverview.cgi).
var (
	liveOld  = map[string]bool{"HmIPW-DRAP": true, "HmIP-HAP": true, "HmIP-HAP-A": true, "HmIP-HAP-B1": true, "HmIP-HAP JS1": true}
	liveAuto = map[string]bool{"HmIP-HAP2": true, "HmIP-HAP2-A": true}
	before21 = regexp.MustCompile(`^([01]\.[0-9]+\.[0-9]+|2\.0\.[0-9]+)`)
)

// Ready says whether a device's update can be started now, and why not - as the WebUI's
// device firmware page decides when it offers "Update".
func Ready(d model.Device) (method, reason string) {
	if d.Interface == model.HmIPRF {
		switch d.UpdateState {
		case "READY_FOR_UPDATE":
			return "installFirmware", ""
		case "LIVE_NEW_FIRMWARE_AVAILABLE":
			switch {
			case liveAuto[d.Type]:
				return "", ReasonAutomatic
			case liveOld[d.Type] && before21.MatchString(d.Firmware):
				return "", ReasonUnsupported
			}
			return "installFirmware", ""
		case "NEW_FIRMWARE_AVAILABLE", "DELIVER_FIRMWARE_IMAGE":
			return "", ReasonTransferring
		}
		return "", ReasonNoUpdate
	}
	if d.AvailableFirmware != "" && d.AvailableFirmware != "0.0.0" && d.Update {
		return "updateFirmware", ""
	}
	return "", ReasonNoUpdate
}

// one starts one device's update and follows it until it is done, waits for the device, or
// Settle has passed.
func (r *Runner) one(ctx context.Context, it *Item, cancel chan struct{}) {
	d, ok := r.device(ctx, it.ID)
	if !ok {
		r.set(it, Skipped, ReasonGone, "")
		return
	}
	method, reason := Ready(d)
	if method == "" {
		r.set(it, Skipped, reason, "")
		return
	}
	r.set(it, Running, "", "")
	r.logf("firmware: %s %s (%s %s → %s)", method, d.ID, d.Type, d.Firmware, d.AvailableFirmware)
	// updateFirmware answers when the device has its new firmware: the call's own cap
	raw, err := r.C.Call(litesource.WithCallTimeout(ctx, CallTimeout), d.Interface, method, d.Address)
	switch {
	case err != nil:
		r.set(it, Failed, "", err.Error())
		return
	case string(raw) == "false":
		r.set(it, Failed, ReasonRefused, "")
		return
	}
	from := d.Firmware
	deadline := time.Now().Add(or(r.Settle, 15*time.Minute))
	for {
		now, ok := r.device(ctx, it.ID)
		switch {
		case !ok:
			r.set(it, Skipped, ReasonGone, "")
			return
		case now.Interface == model.HmIPRF && now.UpdateState == "DO_UPDATE_PENDING":
			r.set(it, Pending, "", "")
			return
		case now.Firmware != from || now.UpdateState == "UP_TO_DATE" || now.UpdateState == "LIVE_UP_TO_DATE" || (now.UpdateState == "" && !now.Update):
			r.set(it, Done, "", "")
			return
		case time.Now().After(deadline):
			r.set(it, Started, "", "")
			return
		}
		select {
		case <-cancel:
			r.set(it, Started, "", "")
			return
		case <-time.After(or(r.Poll, time.Second)):
		}
	}
}
