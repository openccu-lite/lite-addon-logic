package model

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/devdb"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/sysapi"
)

// sys is a system whose answers a test sets, with streams it feeds.
type sys struct {
	mu       sync.Mutex
	ifaces   []litesource.Interface
	ifaceErr error
	devices  map[string][]litesource.DeviceDescription
	devErr   map[string]error
	snap     *litesource.MetaSnapshot
	namesErr error
	state    []litesource.StateEntry
	stateErr error
	events   chan litesource.Message
	names    chan litesource.MetaEvent
	lists    map[string]int
	since    []string
}

func newSys() *sys {
	return &sys{devices: map[string][]litesource.DeviceDescription{}, devErr: map[string]error{}, lists: map[string]int{},
		events: make(chan litesource.Message, 16), names: make(chan litesource.MetaEvent, 16)}
}

func (s *sys) Interfaces(context.Context) ([]litesource.Interface, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]litesource.Interface(nil), s.ifaces...), s.ifaceErr
}
func (s *sys) Devices(_ context.Context, iface string) ([]litesource.DeviceDescription, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lists[iface]++
	return append([]litesource.DeviceDescription(nil), s.devices[iface]...), s.devErr[iface]
}
func (s *sys) Names(context.Context) (*litesource.Names, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.namesErr != nil {
		return nil, s.namesErr
	}
	return litesource.NewNames(s.snap), nil
}
func (s *sys) State(context.Context, litesource.Filter) (*litesource.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return &litesource.Snapshot{Entries: s.state, EventID: "b-7"}, s.stateErr
}
func (s *sys) Events(_ context.Context, _ litesource.Filter, last string) <-chan litesource.Message {
	s.mu.Lock()
	s.since = append(s.since, last)
	s.mu.Unlock()
	return s.events
}
func (s *sys) NameEvents(context.Context, int64) <-chan litesource.MetaEvent { return s.names }

func (s *sys) set(f func(s *sys)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(s)
}

func desc(addr, typ string, children ...string) litesource.DeviceDescription {
	d := litesource.DeviceDescription{Address: addr, Type: typ, Firmware: "1.0.2", Children: children}
	d.Raw, _ = json.Marshal(map[string]any{"ADDRESS": addr})
	return d
}

func withRaw(d litesource.DeviceDescription, raw map[string]any) litesource.DeviceDescription {
	d.Raw, _ = json.Marshal(raw)
	return d
}

func ch(addr string) litesource.DeviceDescription {
	return litesource.DeviceDescription{Address: addr, Type: "KEY", Parent: addr[:strings.Index(addr, ":")]}
}

func lab() *sys {
	s := newSys()
	s.ifaces = []litesource.Interface{{Name: "BidCos-RF", Running: true}, {Name: "HmIP-RF", Running: true}, {Name: "BidCos-Wired", Running: true}, {Name: "VirtualDevices", Running: true}, {Name: "CUxD", Running: true}}
	s.devices["BidCos-RF"] = []litesource.DeviceDescription{desc("BidCoS-RF", "HM-RCV-50"), desc("ABC0000001", "HM-LC-Sw1-Pl-2", "ABC0000001:0", "ABC0000001:1"), ch("ABC0000001:0"), ch("ABC0000001:1"), desc("ABC0000002", "HM-Sec-SC")}
	s.devices["HmIP-RF"] = []litesource.DeviceDescription{
		desc("HmIP-RCV-1", "HmIP-RCV-50"),
		withRaw(desc("000A00000001", "HmIP-BBL", "000A00000001:0"), map[string]any{"FIRMWARE_UPDATE_STATE": "UP_TO_DATE", "AVAILABLE_FIRMWARE": "1.0.2"}),
		withRaw(desc("000A00000002", "HMIP-WRC2"), map[string]any{"FIRMWARE_UPDATE_STATE": "READY_FOR_UPDATE", "AVAILABLE_FIRMWARE": "1.18.2"}),
		{Address: "000A00000003", Type: "HmIP-PS", Firmware: "1.2"},
	}
	s.devices["BidCos-Wired"] = []litesource.DeviceDescription{desc("BidCoS-Wir", "HMW-RCV-50")}
	s.devices["VirtualDevices"] = []litesource.DeviceDescription{desc("INT0000001", "HmIP-HEATING", "INT0000001:1")}
	s.devices["CUxD"] = []litesource.DeviceDescription{desc("CUX2801001", "HM-RC-19")}
	s.snap = &litesource.MetaSnapshot{Revision: 4,
		Objects: map[string]litesource.MetaObject{
			"BidCos-RF.ABC0000001":      {Name: "Stehlampe"},
			"BidCos-RF.ABC0000001:1":    {Name: "Stehlampe:1", Enums: []string{"room/wohnzimmer", "function/licht"}},
			"HmIP-RF.000A00000001":      {Name: "Rollladen", Enums: []string{"room/wohnzimmer", "function/verschluss", "favorite/x"}},
			"VirtualDevices.INT0000001": {Name: "Heizung OG", Enums: []string{"room/og/bad"}},
		},
		Enums: map[string]litesource.MetaEnum{
			"room": {Tree: []litesource.MetaNode{
				{ID: "wohnzimmer", Name: litesource.MetaText{"de": "Wohnzimmer", "en": "Living room"}},
				{ID: "og", Name: litesource.MetaText{"de": "OG"}, Children: []litesource.MetaNode{{ID: "bad", Name: litesource.MetaText{"de": "Bad", "en": "Bath"}}, {ID: "x"}}},
			}},
			"function": {Tree: []litesource.MetaNode{{ID: "licht", Name: litesource.MetaText{"de": "Licht", "en": "Light"}}}},
		},
	}
	s.state = []litesource.StateEntry{
		{Interface: "BidCos-RF", Address: "ABC0000002:0", Key: "LOWBAT", Value: json.RawMessage(`true`)},
		{Interface: "BidCos-RF", Address: "ABC0000002:0", Key: "UNREACH", Value: json.RawMessage(`false`)},
		{Interface: "BidCos-RF", Address: "ABC0000002:1", Key: "STATE", Value: json.RawMessage(`true`)},
		{Interface: "HmIP-RF", Address: "000A00000001:0", Key: "ERROR_CODE", Value: json.RawMessage(`3`)},
		{Interface: "HmIP-RF", Address: "NOPE:0", Key: "UNREACH", Value: json.RawMessage(`true`)},
	}
	return s
}

type fixed struct{ d *devdb.Data }

func (f fixed) Data(context.Context, ...string) *devdb.Data { return f.d }

func catalog() Catalog {
	d, _ := devdb.ParseDEVDB(`array set DEV_DESCRIPTION {HmIP-BBL HmIP-BBL HM-Sec-SC HM-Sec-SC}
array set DEV_PATHS {HmIP-BBL {{50 /config/img/devices/50/b_thumb.png} {250 /config/img/devices/250/b.png}} HM-Sec-SC {{50 /config/img/devices/50/s_thumb.png}}}`)
	d.Texts["de"] = map[string]string{"HmIP-BBL": "Jalousieaktor"}
	return fixed{d}
}

func byID(v View) map[string]Device {
	out := map[string]Device{}
	for _, d := range v.Devices {
		out[d.ID] = d
	}
	return out
}

func TestRefreshAndView(t *testing.T) {
	s := lab()
	m := New(Options{System: s, Catalog: catalog()})
	if pos := m.Refresh(context.Background()); pos != "b-7" {
		t.Fatalf("position %q", pos)
	}
	v := m.View(context.Background())
	ids := []string{}
	for _, d := range v.Devices {
		ids = append(ids, d.ID)
	}
	// sorted by the name shown - an unnamed device's is its type and serial number, as the
	// WebUI names it; the radio modules' own devices left out
	want := []string{"VirtualDevices/INT0000001", "CUxD/CUX2801001", "BidCos-RF/ABC0000002", "HmIP-RF/000A00000003", "HmIP-RF/000A00000002", "HmIP-RF/000A00000001", "BidCos-RF/ABC0000001"}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("devices %v", ids)
	}
	d := byID(v)
	if r := d["BidCos-RF/ABC0000001"]; r.Name != "Stehlampe" || !reflect.DeepEqual(r.Rooms, []string{"room/wohnzimmer"}) || !reflect.DeepEqual(r.Functions, []string{"function/licht"}) || r.Channels != 2 {
		t.Fatalf("rooms of the channels: %+v", r)
	}
	if r := d["BidCos-RF/ABC0000002"]; !reflect.DeepEqual(r.Messages, []string{"LOWBAT"}) || r.Thumb != "50/s_thumb.png" || r.Description != nil {
		t.Fatalf("service %+v", r)
	}
	if r := d["HmIP-RF/000A00000001"]; !reflect.DeepEqual(r.Messages, []string{"ERROR_CODE"}) || r.Update || r.Picture != "250/b.png" || r.Description["de"] != "Jalousieaktor" {
		t.Fatalf("%+v", r)
	}
	if r := d["HmIP-RF/000A00000002"]; !r.Update || r.AvailableFirmware != "1.18.2" || r.UpdateState != "READY_FOR_UPDATE" {
		t.Fatalf("update %+v", r)
	}
	if !d["VirtualDevices/INT0000001"].Group || !d["CUxD/CUX2801001"].Foreign || d["HmIP-RF/000A00000001"].Foreign {
		t.Fatal("group, foreign")
	}
	if len(v.Interfaces) != 5 || v.Interfaces[0].Name != "BidCos-RF" || !v.Interfaces[0].Up || v.Interfaces[0].Devices != 2 || v.Interfaces[2].Devices != 0 {
		t.Fatalf("interfaces %+v", v.Interfaces)
	}
	wantRooms := []Node{
		{ID: "room/wohnzimmer", Name: map[string]string{"de": "Wohnzimmer", "en": "Living room"}, Own: map[string]string{"de": "Wohnzimmer", "en": "Living room"}},
		{ID: "room/og", Name: map[string]string{"de": "OG", "en": "OG"}, Own: map[string]string{"de": "OG", "en": "OG"}},
		{ID: "room/og/bad", Name: map[string]string{"de": "OG › Bad", "en": "OG › Bath"}, Own: map[string]string{"de": "Bad", "en": "Bath"}},
		{ID: "room/og/x", Name: map[string]string{"de": "OG › x", "en": "OG › x"}, Own: map[string]string{"de": "x", "en": "x"}},
	}
	if !reflect.DeepEqual(v.Rooms, wantRooms) || len(v.Functions) != 1 {
		t.Fatalf("rooms %+v functions %+v", v.Rooms, v.Functions)
	}
	if dv, ok := m.Device(context.Background(), "HmIP-RF/000A00000001"); !ok || dv.Name != "Rollladen" {
		t.Fatal("one device")
	}
	if _, ok := m.Device(context.Background(), "HmIP-RF/NOPE"); ok {
		t.Fatal("a device the system does not have")
	}
}

func TestUpdate(t *testing.T) {
	for _, c := range []struct {
		e    entry
		want bool
	}{
		{entry{UpdateState: "NEW_FIRMWARE_AVAILABLE"}, true},
		{entry{UpdateState: "LIVE_NEW_FIRMWARE_AVAILABLE"}, true},
		{entry{UpdateState: "UP_TO_DATE", AvailableFirmware: "9.0"}, false},
		{entry{Service: map[string]bool{"UPDATE_PENDING": true}}, true},
		{entry{Firmware: "2.1", AvailableFirmware: "2.10.3"}, true},
		{entry{Firmware: "2.10", AvailableFirmware: "2.10.3"}, false},
		{entry{Firmware: "1.9.0", AvailableFirmware: "1.10"}, true},
		{entry{Firmware: "1.0", AvailableFirmware: "0.0.0"}, false},
		{entry{Firmware: "1.0"}, false},
		{entry{Firmware: "3.0", AvailableFirmware: "2.9"}, false},
	} {
		if got := hasUpdate(&c.e); got != c.want {
			t.Errorf("%+v: %v", c.e, got)
		}
	}
}

func TestService(t *testing.T) {
	for k, want := range map[string]bool{"UNREACH": true, "LOW_BAT": true, "ERROR_OVERHEAT": true, "STATE": false, "DUTY_CYCLE": false} {
		if Service(k) != want {
			t.Errorf("%s", k)
		}
	}
	for v, want := range map[string]bool{`true`: true, `false`: false, `0`: false, `2`: true, `""`: false, `"x"`: true, `"0"`: false, `null`: false, `{`: false} {
		if active(json.RawMessage(v)) != want {
			t.Errorf("%s", v)
		}
	}
}

func TestErrors(t *testing.T) {
	s := lab()
	s.devErr["HmIP-RF"] = errors.New("refused")
	s.namesErr = errors.New("no meta")
	s.stateErr = errors.New("no state")
	s.ifaces[2].Running = false
	var logged []string
	m := New(Options{System: s, Log: func(f string, a ...any) { logged = append(logged, f) }})
	if pos := m.Refresh(context.Background()); pos != "" {
		t.Fatal(pos)
	}
	v := m.View(context.Background())
	if v.NamesError != "no meta" || v.Interfaces[1].Up || v.Interfaces[1].Error != "refused" || v.Interfaces[2].Error != "not running" || len(logged) != 1 {
		t.Fatalf("%+v %v", v, logged)
	}
	// the whole system does not answer: what was read stays, stale
	s.set(func(s *sys) {
		s.ifaceErr = errors.New("gone")
		s.devErr = map[string]error{}
		s.namesErr = nil
		s.stateErr = nil
	})
	m.Refresh(context.Background())
	v = m.View(context.Background())
	if v.SystemError != "gone" || len(v.Devices) == 0 {
		t.Fatalf("%+v", v)
	}
	for _, d := range v.Devices {
		if !d.Stale {
			t.Fatalf("not stale: %+v", d)
		}
	}
	for _, i := range v.Interfaces {
		if i.Up {
			t.Fatalf("up: %+v", i)
		}
	}
}

// The cache keeps the devices across a restart: a down interface's are listed from it.
func TestCache(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "sub", "cache.json")
	s := lab()
	m := New(Options{System: s, CacheFile: file})
	m.Refresh(context.Background())
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	if err := m.Save(); err != nil { // nothing changed: nothing written
		t.Fatal(err)
	}
	// the next start: HmIP-RF is down, an interface the system no longer has goes
	s.set(func(s *sys) {
		s.ifaces = []litesource.Interface{{Name: "BidCos-RF", Running: true}, {Name: "HmIP-RF"}}
	})
	m2 := New(Options{System: s, CacheFile: file})
	before := m2.View(context.Background())
	if len(before.Devices) != 7 || !before.Devices[0].Stale || !before.Interfaces[0].Cached {
		t.Fatalf("from the cache %+v", before)
	}
	m2.Refresh(context.Background())
	v := byID(m2.View(context.Background()))
	if len(v) != 5 || !v["HmIP-RF/000A00000001"].Stale || v["BidCos-RF/ABC0000001"].Stale || !reflect.DeepEqual(v["HmIP-RF/000A00000001"].Messages, []string{"ERROR_CODE"}) {
		t.Fatalf("%+v", v)
	}
	// an unreadable cache is replaced; none at all is nothing
	if err := os.WriteFile(file, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	var logged []string
	if m3 := New(Options{System: s, CacheFile: file, Log: func(f string, a ...any) { logged = append(logged, f) }}); len(m3.View(context.Background()).Devices) != 0 || len(logged) != 1 {
		t.Fatal("an unreadable cache")
	}
	_ = os.WriteFile(file, []byte(`{"format":1,"devices":[null,{"interface":"X"}]}`), 0o600)
	if m4 := New(Options{System: s, CacheFile: file}); len(m4.View(context.Background()).Devices) != 0 {
		t.Fatal("entries without a key")
	}
	if New(Options{System: s}).Save() != nil {
		t.Fatal("no cache file")
	}
	// a cache file that cannot be written
	blocked := New(Options{System: s, CacheFile: filepath.Join(dir, "sub", "cache.json", "x")})
	blocked.Refresh(context.Background())
	if blocked.Save() == nil {
		t.Fatal("a cache under a file")
	}
	ro := filepath.Join(dir, "ro")
	_ = os.MkdirAll(ro, 0o500)
	blocked = New(Options{System: s, CacheFile: filepath.Join(ro, "c.json")})
	blocked.Refresh(context.Background())
	if os.Geteuid() != 0 && blocked.Save() == nil {
		t.Fatal("a cache in a directory without write access")
	}
}

func wait(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("waited in vain: %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Run: the streams keep the model current.
func TestRun(t *testing.T) {
	s := lab()
	file := filepath.Join(t.TempDir(), "cache.json")
	m := New(Options{System: s, CacheFile: file})
	m.Debounce = 5 * time.Millisecond
	m.Retry = 5 * time.Millisecond
	ch, unsubscribe := m.Subscribe()
	defer unsubscribe()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		m.Run(ctx)
		close(done)
	}()
	view := func() map[string]Device { return byID(m.View(context.Background())) }
	wait(t, "the first reading", func() bool { return len(view()) == 7 })
	if _, err := os.Stat(file); err != nil {
		t.Fatal("the cache after the first reading:", err)
	}
	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Fatal("no revision")
	}
	s.mu.Lock()
	from := s.since[0]
	s.mu.Unlock()
	if from != "b-7" {
		t.Fatalf("followed from %v", from)
	}
	ev := func(m litesource.Message) { s.events <- m }

	// a service message comes and goes
	ev(litesource.Message{Type: "event", Event: &litesource.Event{Interface: "HmIP-RF", Address: "000A00000002:0", Key: "UNREACH", Value: json.RawMessage(`true`)}})
	wait(t, "UNREACH", func() bool { return len(view()["HmIP-RF/000A00000002"].Messages) == 1 })
	ev(litesource.Message{Type: "state", Event: &litesource.Event{Interface: "HmIP-RF", Address: "000A00000002:0", Key: "UNREACH", Value: json.RawMessage(`false`)}})
	wait(t, "UNREACH gone", func() bool { return len(view()["HmIP-RF/000A00000002"].Messages) == 0 })
	rev := m.Revision()
	ev(litesource.Message{Type: "event", Event: &litesource.Event{Interface: "HmIP-RF", Address: "000A00000002:1", Key: "PRESS_SHORT", Value: json.RawMessage(`true`)}})
	ev(litesource.Message{Type: "event"})
	ev(litesource.Message{Type: "hello"})

	// a new device: the interface is read again
	s.set(func(s *sys) { s.devices["HmIP-RF"] = append(s.devices["HmIP-RF"], desc("000A00000009", "HmIP-SWDO")) })
	ev(litesource.Message{Type: "newDevices", Devices: &litesource.DeviceChange{Interface: "HmIP-RF"}})
	wait(t, "the new device", func() bool { _, ok := view()["HmIP-RF/000A00000009"]; return ok })
	if m.Revision() == rev {
		t.Fatal("no change counted")
	}
	// updateDevice: only the links (hint 1) is nothing for the list; a description change is
	lists := func() int { s.mu.Lock(); defer s.mu.Unlock(); return s.lists["HmIP-RF"] }
	n := lists()
	ev(litesource.Message{Type: "updateDevice", Devices: &litesource.DeviceChange{Interface: "HmIP-RF", Hint: 1}})
	ev(litesource.Message{Type: "updateDevice"})
	ev(litesource.Message{Type: "newDevices"})
	s.set(func(s *sys) {
		s.devices["HmIP-RF"][2] = withRaw(desc("000A00000002", "HMIP-WRC2"), map[string]any{"FIRMWARE_UPDATE_STATE": "UP_TO_DATE"})
	})
	ev(litesource.Message{Type: "updateDevice", Devices: &litesource.DeviceChange{Interface: "HmIP-RF", Hint: 2}})
	wait(t, "the update done", func() bool { return !view()["HmIP-RF/000A00000002"].Update })
	if lists() != n+1 {
		t.Fatalf("listDevices %d, before %d", lists(), n)
	}
	// the firmware message
	ev(litesource.Message{Type: "firmware", Raw: json.RawMessage(`{"interface":"HmIP-RF","address":"000A00000002","update_state":"NEW_FIRMWARE_AVAILABLE"}`)})
	wait(t, "the firmware message", func() bool { return view()["HmIP-RF/000A00000002"].Update })
	ev(litesource.Message{Type: "firmware", Raw: json.RawMessage(`{`)})
	// a transfer's progress; a reread of the devices keeps it while the device waits for its image
	s.set(func(s *sys) {
		s.devices["HmIP-RF"][2] = withRaw(desc("000A00000002", "HMIP-WRC2"), map[string]any{"FIRMWARE_UPDATE_STATE": "DELIVER_FIRMWARE_IMAGE"})
	})
	ev(litesource.Message{Type: "firmware", Raw: json.RawMessage(`{"interface":"HmIP-RF","address":"000A00000002","update_state":"DELIVER_FIRMWARE_IMAGE","transfer":{"state":"running","percent":40,"eta_seconds":60}}`)})
	wait(t, "the transfer", func() bool { tr := view()["HmIP-RF/000A00000002"].Transfer; return tr != nil && tr.Percent == 40 })
	ev(litesource.Message{Type: "updateDevice", Devices: &litesource.DeviceChange{Interface: "HmIP-RF", Hint: 2}})
	wait(t, "the reread", func() bool { return lists() == n+2 })
	if tr := view()["HmIP-RF/000A00000002"].Transfer; tr == nil || tr.Percent != 40 {
		t.Fatalf("%+v", tr)
	}
	// a message without a state keeps the known one
	ev(litesource.Message{Type: "firmware", Raw: json.RawMessage(`{"interface":"HmIP-RF","address":"000A00000002","update_state":"","transfer":{"state":"running","percent":45,"eta_seconds":50}}`)})
	wait(t, "the next step", func() bool { tr := view()["HmIP-RF/000A00000002"].Transfer; return tr != nil && tr.Percent == 45 })
	if st := view()["HmIP-RF/000A00000002"].UpdateState; st != "DELIVER_FIRMWARE_IMAGE" {
		t.Fatalf("the state became %q", st)
	}
	// seeded from the system's firmware state; the same again changes nothing
	m.SetTransfers(map[string]*sysapi.Transfer{"HmIP-RF/000A00000002": {State: "paused", Percent: 41, Reason: "duty-cycle"}})
	if tr := view()["HmIP-RF/000A00000002"].Transfer; tr.State != "paused" {
		t.Fatalf("%+v", tr)
	}
	// (the reread above may still land: an equal transfer must leave the revision alone once it has)
	unchanged := false
	for i := 0; i < 50 && !unchanged; i++ {
		rev0 := m.View(context.Background()).Revision
		m.SetTransfers(map[string]*sysapi.Transfer{"HmIP-RF/000A00000002": {State: "paused", Percent: 41, Reason: "duty-cycle"}})
		unchanged = m.View(context.Background()).Revision == rev0
		if !unchanged {
			time.Sleep(10 * time.Millisecond)
		}
	}
	if !unchanged {
		t.Fatal("an equal transfer changed the model")
	}
	ev(litesource.Message{Type: "firmware", Raw: json.RawMessage(`{"interface":"HmIP-RF","address":"000A00000002","update_state":"DELIVER_FIRMWARE_IMAGE"}`)})
	wait(t, "the transfer gone", func() bool { return view()["HmIP-RF/000A00000002"].Transfer == nil })
	// deleteDevices
	ev(litesource.Message{Type: "deleteDevices", Devices: &litesource.DeviceChange{Interface: "HmIP-RF", Addresses: []string{"000A00000009", "000A00000009:0", "NOPE"}}})
	wait(t, "the device gone", func() bool { _, ok := view()["HmIP-RF/000A00000009"]; return !ok })
	ev(litesource.Message{Type: "deleteDevices"})

	// an interface goes down and comes back
	ev(litesource.Message{Type: "interface", Interface: &litesource.InterfaceChange{Interface: "HmIP-RF", State: "down"}})
	wait(t, "down", func() bool { return view()["HmIP-RF/000A00000001"].Stale })
	ev(litesource.Message{Type: "interface", Interface: &litesource.InterfaceChange{Interface: "HmIP-RF", State: "down"}})
	ev(litesource.Message{Type: "interface", Interface: &litesource.InterfaceChange{Interface: "HmIP-RF", State: "up"}})
	wait(t, "up", func() bool { return !view()["HmIP-RF/000A00000001"].Stale })
	ev(litesource.Message{Type: "interface"})
	// an interface that is not known yet goes down: it is named
	ev(litesource.Message{Type: "interface", Interface: &litesource.InterfaceChange{Interface: "Logic", State: "down"}})
	wait(t, "Logic", func() bool {
		v := m.View(context.Background())
		return v.Interfaces[len(v.Interfaces)-1].Name == "Logic"
	})
	// removed: its devices go
	ev(litesource.Message{Type: "interface", Interface: &litesource.InterfaceChange{Interface: "CUxD", State: "removed"}})
	wait(t, "CUxD removed", func() bool { _, ok := view()["CUxD/CUX2801001"]; return !ok })

	// a name changes: the metadata is read again
	s.set(func(s *sys) {
		o := s.snap.Objects["HmIP-RF.000A00000002"]
		o.Name = "Taster"
		s.snap.Objects["HmIP-RF.000A00000002"] = o
	})
	s.names <- litesource.MetaEvent{Kind: "object.updated", Ref: "HmIP-RF.000A00000002"}
	wait(t, "the name", func() bool { return view()["HmIP-RF/000A00000002"].Name == "Taster" })

	// a resync reads everything again: the device the stream never told of is there
	s.set(func(s *sys) { s.devices["BidCos-RF"] = append(s.devices["BidCos-RF"], desc("ABC0000009", "HM-Sec-SC")) })
	ev(litesource.Message{Type: "resync", Resync: &litesource.Resync{Reason: "gap"}})
	wait(t, "after the resync", func() bool { _, ok := view()["BidCos-RF/ABC0000009"]; return ok })

	// the stream ends: everything is read again and followed anew
	close(s.events)
	wait(t, "a second follow", func() bool { s.mu.Lock(); defer s.mu.Unlock(); return len(s.since) >= 2 })
	cancel()
	<-done
}

// The metadata stream ends: follow returns, Run starts again.
func TestRunNamesEnd(t *testing.T) {
	s := lab()
	m := New(Options{System: s})
	m.Retry = time.Millisecond
	close(s.names)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		m.Run(ctx)
		close(done)
	}()
	wait(t, "a second follow", func() bool { s.mu.Lock(); defer s.mu.Unlock(); return len(s.since) >= 2 })
	cancel()
	<-done
}

// A slow subscriber gets the newest revision, not every one.
func TestSubscribe(t *testing.T) {
	m := New(Options{System: lab()})
	ch, stop := m.Subscribe()
	m.mu.Lock()
	m.changed()
	m.changed()
	m.changed()
	m.mu.Unlock()
	if got := <-ch; got != 3 {
		t.Fatalf("got %d", got)
	}
	stop()
	m.mu.Lock()
	m.changed()
	m.mu.Unlock()
	select {
	case <-ch:
		t.Fatal("after the end")
	default:
	}
}

func TestKnown(t *testing.T) {
	if !Known("VirtualDevices") || Known("CUxD") || !Hidden("HmIP-RCV-50") || Hidden("HmIP-BBL") {
		t.Fatal()
	}
	if newer("a", "b") || num("12x") != 12 {
		t.Fatal()
	}
}

func TestSameTransfer(t *testing.T) {
	sixty, ten := int64(60), int64(10)
	a := &sysapi.Transfer{State: "running", Percent: 4, ETASeconds: &sixty}
	for _, c := range []struct {
		a, b *sysapi.Transfer
		want bool
	}{
		{nil, nil, true},
		{a, nil, false},
		{nil, a, false},
		{a, &sysapi.Transfer{State: "running", Percent: 4, ETASeconds: &sixty}, true},
		{a, &sysapi.Transfer{State: "running", Percent: 4, ETASeconds: &ten}, false},
		{a, &sysapi.Transfer{State: "running", Percent: 4}, false},
		{a, &sysapi.Transfer{State: "paused", Percent: 4, ETASeconds: &sixty}, false},
	} {
		if got := sameTransfer(c.a, c.b); got != c.want {
			t.Errorf("%+v %+v: %v", c.a, c.b, got)
		}
	}
}

func TestDeferred(t *testing.T) {
	s := lab()
	m := New(Options{System: s, Catalog: catalog()})
	m.Refresh(context.Background())
	rev := m.Revision()
	if m.SetDeferred("BidCos-RF/NOPE", true) {
		t.Fatal("an unknown device")
	}
	if !m.SetDeferred("BidCos-RF/ABC0000002", true) || m.Revision() != rev+1 {
		t.Fatal("marked")
	}
	// the same again is no change
	if !m.SetDeferred("BidCos-RF/ABC0000002", true) || m.Revision() != rev+1 {
		t.Fatal("unchanged")
	}
	// a new reading of the interface keeps the mark
	m.readInterface(context.Background(), "BidCos-RF")
	if d, _ := m.Device(context.Background(), "BidCos-RF/ABC0000002"); !d.DeleteDeferred {
		t.Fatalf("%+v", d)
	}
	m.SetDeferred("BidCos-RF/ABC0000002", false)
	if d, _ := m.Device(context.Background(), "BidCos-RF/ABC0000002"); d.DeleteDeferred {
		t.Fatalf("%+v", d)
	}
}

func TestTransmitMode(t *testing.T) {
	for _, c := range []struct {
		e    *entry
		want string
	}{
		{&entry{Interface: HmIPRF}, "secured"},
		{&entry{Interface: BidCosRF, Kinds: map[string]Kind{"A:1": {}, "A:2": {AES: true}}}, "secured"},
		{&entry{Interface: BidCosRF, Kinds: map[string]Kind{"A:1": {}}}, "standard"},
		{&entry{Interface: BidCosWired}, ""},
		{&entry{Interface: Groups}, ""},
	} {
		if got := transmitMode(c.e); got != c.want {
			t.Errorf("%+v: %q", c.e, got)
		}
	}
	for raw, want := range map[string]bool{`{"AES_ACTIVE":1}`: true, `{"AES_ACTIVE":true}`: true, `{"AES_ACTIVE":0}`: false, `{}`: false} {
		if aes(litesource.DeviceDescription{Raw: json.RawMessage(raw)}) != want {
			t.Errorf("%s", raw)
		}
	}
	if aes(litesource.DeviceDescription{}) {
		t.Error("no raw")
	}
}

// The addon's own interface (Logic's programs and variables) is no interface of devices: not in
// the list, not read, never marked down.
func TestOwnInterface(t *testing.T) {
	s := lab()
	s.ifaces = append(s.ifaces, litesource.Interface{Name: "Logic", Running: true})
	s.devices["Logic"] = []litesource.DeviceDescription{desc("PRG1", "LOGIC-PROGRAM")}
	m := New(Options{System: s, Catalog: catalog(), Own: "Logic"})
	ctx := context.Background()
	m.Refresh(ctx)
	v := m.View(ctx)
	for _, d := range v.Devices {
		if d.Interface == "Logic" {
			t.Fatalf("the own interface's device %s", d.ID)
		}
	}
	for _, i := range v.Interfaces {
		if i.Name == "Logic" {
			t.Fatalf("the own interface is listed: %+v", v.Interfaces)
		}
	}
	m.readInterface(ctx, "Logic")
	m.markDown("Logic", "down")
	if s.lists["Logic"] != 0 {
		t.Fatalf("read %d times", s.lists["Logic"])
	}
	for _, i := range m.View(ctx).Interfaces {
		if i.Name == "Logic" {
			t.Fatal("marked down")
		}
	}
}

// The inbox's rule: what an interface has at its first reading - the devices that were there
// when the addon was installed - is never new, named or not; a device that appears later is new
// until it has a name. The baseline is kept in the cache file, per interface.
func TestBaseline(t *testing.T) {
	ctx := context.Background()
	s := lab()
	file := filepath.Join(t.TempDir(), "cache.json")
	m := New(Options{System: s, CacheFile: file})
	m.Refresh(ctx)
	for id, d := range byID(m.View(ctx)) {
		if d.New {
			t.Fatalf("%s is new at the first reading", id)
		}
	}
	// a device is taught in: new, and only it
	s.set(func(s *sys) {
		s.devices["HmIP-RF"] = append(s.devices["HmIP-RF"], desc("000A00000009", "HmIP-PS"))
	})
	m.readInterface(ctx, "HmIP-RF")
	v := byID(m.View(ctx))
	if !v["HmIP-RF/000A00000009"].New || v["HmIP-RF/000A00000003"].New || v["HmIP-RF/000A00000002"].New {
		t.Fatalf("after the teach-in %+v", v)
	}
	// it stays new across another reading and a restart (the cache keeps it and the baseline)
	m.readInterface(ctx, "HmIP-RF")
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	m2 := New(Options{System: s, CacheFile: file})
	m2.Refresh(ctx)
	v = byID(m2.View(ctx))
	if !v["HmIP-RF/000A00000009"].New || v["HmIP-RF/000A00000003"].New {
		t.Fatalf("after the restart %+v", v)
	}
	// a device taught in while the addon did not run is new as well
	s.set(func(s *sys) {
		s.devices["BidCos-RF"] = append(s.devices["BidCos-RF"], desc("ABC0000007", "HM-Sec-SC"))
	})
	m3 := New(Options{System: s, CacheFile: file})
	m3.Refresh(ctx)
	if v = byID(m3.View(ctx)); !v["BidCos-RF/ABC0000007"].New || v["BidCos-RF/ABC0000002"].New {
		t.Fatalf("taught in while stopped %+v", v)
	}
	// a name takes it out of the inbox; the undo of the filing (the name gone again) brings it back
	s.set(func(s *sys) { s.snap.Objects["HmIP-RF.000A00000009"] = litesource.MetaObject{Name: "Steckdose"} })
	m2.readNames(ctx)
	if d := byID(m2.View(ctx))["HmIP-RF/000A00000009"]; d.New || d.Name != "Steckdose" {
		t.Fatalf("named %+v", d)
	}
	s.set(func(s *sys) { delete(s.snap.Objects, "HmIP-RF.000A00000009") })
	m2.readNames(ctx)
	if d := byID(m2.View(ctx))["HmIP-RF/000A00000009"]; !d.New {
		t.Fatalf("after the undo %+v", d)
	}
	// an interface that was gone is read as for the first time when it comes back
	m2.mu.Lock()
	m2.dropInterface("HmIP-RF")
	m2.mu.Unlock()
	s.set(func(s *sys) {
		s.devices["HmIP-RF"] = append(s.devices["HmIP-RF"], desc("000A0000000A", "HmIP-PS"))
	})
	m2.readInterface(ctx, "HmIP-RF")
	if d := byID(m2.View(ctx))["HmIP-RF/000A0000000A"]; d.New {
		t.Fatal("new on an interface that came back")
	}
	// a cache written before the baseline existed: its interfaces' next reading is the baseline
	old := filepath.Join(t.TempDir(), "old.json")
	if err := os.WriteFile(old, []byte(`{"format":1,"devices":[{"interface":"HmIP-RF","address":"000A00000003","type":"HmIP-PS"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	m4 := New(Options{System: s, CacheFile: old})
	m4.Refresh(ctx)
	for id, d := range byID(m4.View(ctx)) {
		if d.New {
			t.Fatalf("%s is new after an upgrade", id)
		}
	}
}
