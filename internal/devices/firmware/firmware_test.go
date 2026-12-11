package firmware

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/model"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/sysapi"
)

// world is a system: its devices (changed by the calls as the interfaces would), its firmware
// state and its radio.
type world struct {
	mu      sync.Mutex
	devices map[string]model.Device
	calls   []string
	answer  map[string]string
	fail    map[string]error
	// after a call, what becomes of the device
	effect map[string]func(d *model.Device)
	fw     *sysapi.Firmware
	fwErr  error
	fwRead int
	busy   []bool // the answers of Health, one after another; the last repeats
	hErr   error
	seeded map[string]*sysapi.Transfer
	// onHealth runs when Health is asked, outside the lock
	onHealth func()
}

func newWorld() *world {
	return &world{devices: map[string]model.Device{}, answer: map[string]string{}, fail: map[string]error{}, effect: map[string]func(*model.Device){}, fw: &sysapi.Firmware{}}
}

func (w *world) add(d model.Device) {
	w.mu.Lock()
	defer w.mu.Unlock()
	d.ID = d.Interface + "/" + d.Address
	w.devices[d.ID] = d
}

func (w *world) Call(_ context.Context, iface, method string, params ...any) (json.RawMessage, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	id := fmt.Sprintf("%s/%v", iface, params[0])
	w.calls = append(w.calls, method+" "+id)
	if f := w.effect[id]; f != nil {
		d := w.devices[id]
		f(&d)
		w.devices[id] = d
	}
	if err := w.fail[id]; err != nil {
		return nil, err
	}
	if a, ok := w.answer[id]; ok {
		return json.RawMessage(a), nil
	}
	return json.RawMessage(`true`), nil
}

func (w *world) View(context.Context) model.View {
	w.mu.Lock()
	defer w.mu.Unlock()
	v := model.View{}
	for _, d := range w.devices {
		v.Devices = append(v.Devices, d)
	}
	return v
}

func (w *world) Firmware(context.Context) (*sysapi.Firmware, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.fwRead++
	return w.fw, w.fwErr
}

func (w *world) Health(context.Context) (*sysapi.Health, error) {
	w.mu.Lock()
	if f := w.onHealth; f != nil {
		w.onHealth = nil
		w.mu.Unlock()
		f()
		w.mu.Lock()
	}
	defer w.mu.Unlock()
	if w.hErr != nil {
		return nil, w.hErr
	}
	b := false
	if len(w.busy) > 0 {
		b = w.busy[0]
		if len(w.busy) > 1 {
			w.busy = w.busy[1:]
		}
	}
	return &sysapi.Health{Busy: b, BusyInterface: "HmIP-RF"}, nil
}

func (w *world) SetTransfers(t map[string]*sysapi.Transfer) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.seeded = t
}

func (w *world) took() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.calls...)
}

func runner(w *world) *Runner {
	return &Runner{C: w, S: w, D: w, T: w, BusyWait: 5 * time.Millisecond, Poll: time.Millisecond, Settle: 50 * time.Millisecond, Log: func(string, ...any) {}}
}

// finished waits until the batch is over and answers its items.
func finished(t *testing.T, r *Runner) []Item {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		r.mu.Lock()
		running := r.running
		r.mu.Unlock()
		if !running {
			return r.Status(context.Background(), false).Batch
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("the batch did not end")
	return nil
}

func TestReady(t *testing.T) {
	for _, c := range []struct {
		d              model.Device
		method, reason string
	}{
		{model.Device{Interface: model.HmIPRF, UpdateState: "READY_FOR_UPDATE"}, "installFirmware", ""},
		{model.Device{Interface: model.HmIPRF, UpdateState: "DELIVER_FIRMWARE_IMAGE"}, "", ReasonTransferring},
		{model.Device{Interface: model.HmIPRF, UpdateState: "NEW_FIRMWARE_AVAILABLE"}, "", ReasonTransferring},
		{model.Device{Interface: model.HmIPRF, UpdateState: "UP_TO_DATE"}, "", ReasonNoUpdate},
		{model.Device{Interface: model.HmIPRF, Type: "HmIP-HAP", Firmware: "2.2.18", UpdateState: "LIVE_NEW_FIRMWARE_AVAILABLE"}, "installFirmware", ""},
		{model.Device{Interface: model.HmIPRF, Type: "HmIP-HAP", Firmware: "2.0.4", UpdateState: "LIVE_NEW_FIRMWARE_AVAILABLE"}, "", ReasonUnsupported},
		{model.Device{Interface: model.HmIPRF, Type: "HmIPW-DRAP", Firmware: "1.4.2", UpdateState: "LIVE_NEW_FIRMWARE_AVAILABLE"}, "", ReasonUnsupported},
		{model.Device{Interface: model.HmIPRF, Type: "HmIP-HAP2", Firmware: "1.0.0", UpdateState: "LIVE_NEW_FIRMWARE_AVAILABLE"}, "", ReasonAutomatic},
		{model.Device{Interface: model.BidCosRF, Firmware: "1.0", AvailableFirmware: "1.2", Update: true}, "updateFirmware", ""},
		{model.Device{Interface: model.BidCosRF, Firmware: "1.0", AvailableFirmware: "0.0.0"}, "", ReasonNoUpdate},
		{model.Device{Interface: model.BidCosRF, Firmware: "1.2", AvailableFirmware: "1.2"}, "", ReasonNoUpdate},
	} {
		if m, r := Ready(c.d); m != c.method || r != c.reason {
			t.Errorf("%+v: %q %q", c.d, m, r)
		}
	}
}

func TestBatch(t *testing.T) {
	w := newWorld()
	// a BidCos device whose update outlasts even the call's own cap (a failure now: the system's
	// lite-rpc gives updateFirmware 20 minutes); one that is done at once; HmIP ready, a
	// battery device that waits, one still being sent its file; one the interface refuses; one
	// that fails; one gone
	w.add(model.Device{Interface: model.BidCosRF, Address: "B1", Firmware: "1.0", AvailableFirmware: "1.2", Update: true})
	w.add(model.Device{Interface: model.BidCosRF, Address: "B2", Firmware: "2.0", AvailableFirmware: "2.1", Update: true})
	w.add(model.Device{Interface: model.HmIPRF, Address: "H1", Firmware: "1.0.0", AvailableFirmware: "1.2.0", UpdateState: "READY_FOR_UPDATE", Update: true})
	w.add(model.Device{Interface: model.HmIPRF, Address: "H2", Firmware: "1.0.0", AvailableFirmware: "1.2.0", UpdateState: "READY_FOR_UPDATE", Update: true})
	w.add(model.Device{Interface: model.HmIPRF, Address: "H3", UpdateState: "DELIVER_FIRMWARE_IMAGE", Update: true})
	w.add(model.Device{Interface: model.HmIPRF, Address: "H4", UpdateState: "READY_FOR_UPDATE", Update: true})
	w.add(model.Device{Interface: model.BidCosRF, Address: "B3", Firmware: "1.0", AvailableFirmware: "1.1", Update: true})
	w.add(model.Device{Interface: model.HmIPRF, Address: "H5", UpdateState: "READY_FOR_UPDATE", Update: true})
	w.fail["BidCos-RF/B1"] = fmt.Errorf("post: %w", context.DeadlineExceeded)
	w.effect["BidCos-RF/B1"] = func(d *model.Device) { d.Firmware, d.Update = "1.2", false }
	w.effect["BidCos-RF/B2"] = func(d *model.Device) { d.Firmware, d.Update = "2.1", false }
	w.effect["HmIP-RF/H1"] = func(d *model.Device) { d.UpdateState = "UP_TO_DATE" }
	w.effect["HmIP-RF/H2"] = func(d *model.Device) { d.UpdateState = "DO_UPDATE_PENDING" }
	w.answer["HmIP-RF/H4"] = "false"
	w.fail["BidCos-RF/B3"] = errors.New("no answer")
	w.effect["HmIP-RF/H5"] = func(d *model.Device) { d.UpdateState = "PERFORMING_UPDATE" } // and stays
	r := runner(w)
	if err := r.Update(nil); !errors.Is(err, ErrNothing) {
		t.Fatal(err)
	}
	ids := []string{"BidCos-RF/B1", "BidCos-RF/B2", "HmIP-RF/H1", "HmIP-RF/H2", "HmIP-RF/H3", "HmIP-RF/H4", "BidCos-RF/B3", "HmIP-RF/H5", "HmIP-RF/GONE", "BidCos-RF/B1"}
	if err := r.Update(ids); err != nil {
		t.Fatal(err)
	}
	got := finished(t, r)
	want := []Item{
		{ID: "BidCos-RF/B1", State: Failed, Error: "post: context deadline exceeded"},
		{ID: "BidCos-RF/B2", State: Done},
		{ID: "HmIP-RF/H1", State: Done},
		{ID: "HmIP-RF/H2", State: Pending},
		{ID: "HmIP-RF/H3", State: Skipped, Reason: ReasonTransferring},
		{ID: "HmIP-RF/H4", State: Failed, Reason: ReasonRefused},
		{ID: "BidCos-RF/B3", State: Failed, Error: "no answer"},
		{ID: "HmIP-RF/H5", State: Started},
		{ID: "HmIP-RF/GONE", State: Skipped, Reason: ReasonGone},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
	calls := []string{"updateFirmware BidCos-RF/B1", "updateFirmware BidCos-RF/B2", "installFirmware HmIP-RF/H1", "installFirmware HmIP-RF/H2", "installFirmware HmIP-RF/H4", "updateFirmware BidCos-RF/B3", "installFirmware HmIP-RF/H5"}
	if !reflect.DeepEqual(w.took(), calls) {
		t.Fatalf("%q", w.took())
	}
	// a new batch forgets the old one
	if err := r.Update([]string{"BidCos-RF/B2"}); err != nil {
		t.Fatal(err)
	}
	if got := finished(t, r); len(got) != 1 || got[0].State != Skipped || got[0].Reason != ReasonNoUpdate {
		t.Fatalf("%+v", got)
	}
}

func TestDeviceGoneDuringUpdate(t *testing.T) {
	w := newWorld()
	w.add(model.Device{Interface: model.HmIPRF, Address: "H1", UpdateState: "READY_FOR_UPDATE", Update: true})
	w.effect["HmIP-RF/H1"] = func(d *model.Device) { d.UpdateState = "PERFORMING_UPDATE" }
	r := runner(w)
	r.Settle = time.Second
	_ = r.Update([]string{"HmIP-RF/H1"})
	deadline := time.Now().Add(time.Second)
	for len(w.took()) == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	w.mu.Lock()
	delete(w.devices, "HmIP-RF/H1")
	w.mu.Unlock()
	if got := finished(t, r); got[0].State != Skipped || got[0].Reason != ReasonGone {
		t.Fatalf("%+v", got)
	}
}

func TestBusyRadioAndCancel(t *testing.T) {
	w := newWorld()
	w.add(model.Device{Interface: model.HmIPRF, Address: "H1", UpdateState: "READY_FOR_UPDATE", Update: true})
	w.add(model.Device{Interface: model.HmIPRF, Address: "H2", UpdateState: "READY_FOR_UPDATE", Update: true})
	w.effect["HmIP-RF/H1"] = func(d *model.Device) { d.UpdateState = "UP_TO_DATE" }
	w.effect["HmIP-RF/H2"] = func(d *model.Device) { d.UpdateState = "UP_TO_DATE" }
	// busy twice, then free: the batch waits and goes on
	w.busy = []bool{true, true, false}
	r := runner(w)
	_ = r.Update([]string{"HmIP-RF/H1"})
	seen := false
	deadline := time.Now().Add(time.Second)
	for !seen && time.Now().Before(deadline) {
		st := r.Status(context.Background(), false)
		seen = st.Busy && st.BusyInterface == "HmIP-RF" && st.Batch[0].State == Waiting
	}
	if !seen {
		t.Fatal("never waiting for the radio")
	}
	if got := finished(t, r); got[0].State != Done {
		t.Fatalf("%+v", got)
	}
	// busy for good: cancelled, the waiting devices leave the batch
	w.mu.Lock()
	w.busy = []bool{true}
	w.mu.Unlock()
	r.BusyWait = time.Hour
	_ = r.Update([]string{"HmIP-RF/H1", "HmIP-RF/H2"})
	deadline = time.Now().Add(time.Second)
	for r.Status(context.Background(), false).Batch[0].State != Waiting && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	// a device added while it runs, and one already in it, are not doubled
	_ = r.Update([]string{"HmIP-RF/H2"})
	r.Cancel()
	got := finished(t, r)
	if len(got) != 2 || got[0].Reason != ReasonCancelled || got[1].Reason != ReasonCancelled {
		t.Fatalf("%+v", got)
	}
	// a system that cannot say whether the radio is busy is not waited for
	w.mu.Lock()
	w.hErr = errors.New("no health")
	w.mu.Unlock()
	_ = r.Update([]string{"HmIP-RF/H2"})
	if got := finished(t, r); got[0].State != Done {
		t.Fatalf("%+v", got)
	}
	r.Cancel() // nothing runs: nothing happens
	// cancelled while the system is asked
	w.mu.Lock()
	w.hErr = nil
	w.onHealth = r.Cancel
	w.mu.Unlock()
	_ = r.Update([]string{"HmIP-RF/H1"})
	if got := finished(t, r); got[0].Reason != ReasonCancelled {
		t.Fatalf("%+v", got)
	}
}

func TestCancelWhileFollowing(t *testing.T) {
	w := newWorld()
	w.add(model.Device{Interface: model.HmIPRF, Address: "H1", UpdateState: "READY_FOR_UPDATE", Update: true})
	w.add(model.Device{Interface: model.HmIPRF, Address: "H2", UpdateState: "READY_FOR_UPDATE", Update: true})
	w.effect["HmIP-RF/H1"] = func(d *model.Device) { d.UpdateState = "PERFORMING_UPDATE" }
	r := runner(w)
	r.Settle = time.Hour
	_ = r.Update([]string{"HmIP-RF/H1", "HmIP-RF/H2"})
	deadline := time.Now().Add(time.Second)
	for len(w.took()) == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	r.Cancel()
	got := finished(t, r)
	if got[0].State != Started || got[1].Reason != ReasonCancelled {
		t.Fatalf("%+v", got)
	}
}

func TestStatus(t *testing.T) {
	w := newWorld()
	no := false
	eta := int64(60)
	w.fw = &sysapi.Firmware{Enabled: true, LastRun: "T", Devices: []sysapi.FirmwareDevice{
		{Interface: "HmIP-RF", Address: "H1", Latest: "1.4.0", Transfer: &sysapi.Transfer{State: "running", Percent: 30, ETASeconds: &eta}},
		{Interface: "BidCos-RF", Address: "B1", Updatable: &no},
		{Interface: "BidCos-RF", Address: "B2", NotListed: true},
		{Interface: "BidCos-RF", Address: "B3", Firmware: "1.0"},
	}}
	r := runner(w)
	r.Cache = time.Hour
	st := r.Status(context.Background(), false)
	want := map[string]Info{"HmIP-RF/H1": {Latest: "1.4.0"}, "BidCos-RF/B1": {NotUpdatable: true}, "BidCos-RF/B2": {NotListed: true}}
	if !st.Fetch || st.LastRun != "T" || !reflect.DeepEqual(st.Devices, want) || len(st.Batch) != 0 || st.SystemError != "" {
		t.Fatalf("%+v", st)
	}
	if w.seeded["HmIP-RF/H1"].Percent != 30 || len(w.seeded) != 1 {
		t.Fatalf("%+v", w.seeded)
	}
	// kept for Cache, read again when asked to
	r.Status(context.Background(), false)
	if w.fwRead != 1 {
		t.Fatal(w.fwRead)
	}
	w.fwErr = errors.New("down")
	st = r.Status(context.Background(), true)
	if w.fwRead != 2 || st.SystemError != "down" || len(st.Devices) != 0 {
		t.Fatalf("%+v", st)
	}
	// defaults
	if or(0, time.Second) != time.Second || or(time.Minute, time.Second) != time.Minute {
		t.Fatal("or")
	}
	(&Runner{}).logf("nothing")
}
