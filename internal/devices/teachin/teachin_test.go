package teachin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/model"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/sysapi"
)

// The sticker's two forms of one made-up key (homematic-manager's B-72 test data).
const (
	sgtin   = "3014F711A000000000001234"
	hexKey  = "3A7C51E0B94D26F81C05AE7392D4B61F"
	printed = "1TGJ8-Y1FAE-4UW1R-1EFFF-9E9EHZ"
)

func TestParseCode(t *testing.T) {
	qr := "EQ01SG" + sgtin + "DLK" + hexKey
	for _, c := range []struct {
		sgtin, key string
		want       Code
		err        error
	}{
		{qr, "", Code{sgtin, hexKey}, nil},
		{"", " scanned: " + strings.ToLower(qr) + "\n", Code{sgtin, hexKey}, nil},
		{"3014-f711-a000-0000-0000-1234", printed, Code{sgtin, hexKey}, nil},
		{sgtin, strings.ToLower(hexKey), Code{sgtin, hexKey}, nil},
		{sgtin, "", Code{SGTIN: sgtin}, nil},
		{"3014F711", hexKey, Code{}, ErrSGTIN},
		{sgtin, "ABCEFGHJKLMNPQRS", Code{}, ErrKey},
		{sgtin, "8000000000000000000000000Z", Code{}, ErrKey},
	} {
		got, err := ParseCode(c.sgtin, c.key)
		if got != c.want || !errors.Is(err, c.err) {
			t.Errorf("%q %q: %+v %v", c.sgtin, c.key, got, err)
		}
	}
}

func TestKeyToHex(t *testing.T) {
	if h, ok := KeyToHex("7ZZZZZZZZZZZZZZZZZZZZZZZZZ"); !ok || h != strings.Repeat("F", 32) {
		t.Fatal(h)
	}
	if h, ok := KeyToHex(strings.Repeat("0", 26)); !ok || h != strings.Repeat("0", 32) {
		t.Fatal(h)
	}
	// the inverse of the base-32 form for any key
	for seed := int64(1); seed < 100; seed++ {
		v := new(big.Int)
		for b := int64(0); b < 16; b++ {
			v.Lsh(v, 8)
			v.Or(v, big.NewInt((seed*37+b*101)%256))
		}
		hex := fmt.Sprintf("%032X", v)
		p := ""
		for i := 0; i < 26; i++ {
			m := new(big.Int)
			v.DivMod(v, big.NewInt(32), m)
			p = string(keyChars[m.Int64()]) + p
		}
		if got, ok := KeyToHex(p); !ok || got != hex {
			t.Fatalf("%s: %s, want %s", p, got, hex)
		}
	}
}

// rpc records the calls and answers them from a table by "<iface> <method>".
type rpc struct {
	mu      sync.Mutex
	calls   []string
	answers map[string]string
	fail    map[string]error
}

func (r *rpc) Call(_ context.Context, iface, method string, params ...any) (json.RawMessage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	b, _ := json.Marshal(params)
	r.calls = append(r.calls, iface+" "+method+" "+string(b))
	if err := r.fail[iface+" "+method]; err != nil {
		return nil, err
	}
	if a, ok := r.answers[iface+" "+method]; ok {
		return json.RawMessage(a), nil
	}
	return json.RawMessage(`""`), nil
}

func (r *rpc) take() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	c := r.calls
	r.calls = nil
	return c
}

// pairings answers the system's pairing attempts; since is what it was asked with.
type pairings struct {
	now, mode string
	attempts  []sysapi.Attempt
	asked     []string
	err       error
}

func (p *pairings) Pairing(_ context.Context, since string) (*sysapi.Pairing, error) {
	p.asked = append(p.asked, since)
	if p.err != nil {
		return nil, p.err
	}
	return &sysapi.Pairing{Now: p.now, KeyServerMode: p.mode, Attempts: p.attempts}, nil
}

type devices struct{ view model.View }

func (d *devices) View(context.Context) model.View { return d.view }

func world() (*Session, *rpc, *pairings, *devices) {
	r := &rpc{answers: map[string]string{}, fail: map[string]error{}}
	p := &pairings{now: "2026-12-11T10:00:00Z", mode: "KEYSERVER_LOCAL"}
	d := &devices{view: model.View{
		Interfaces: []model.Interface{{Name: model.HmIPRF, Up: true}, {Name: model.BidCosRF, Up: true}, {Name: model.BidCosWired, Up: false}, {Name: model.Groups, Up: true}},
		Devices:    []model.Device{{ID: "HmIP-RF/OLD"}},
	}}
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	return &Session{C: r, P: p, D: d, Now: func() time.Time { return now }}, r, p, d
}

func TestStartStopAndCodes(t *testing.T) {
	s, r, p, _ := world()
	ctx := context.Background()
	if err := s.Start(ctx, HmIP); err != nil {
		t.Fatal(err)
	}
	if err := s.Start(ctx, BidCos); err != nil {
		t.Fatal(err)
	}
	want := []string{`HmIP-RF setInstallMode [true,60]`, `BidCos-RF setInstallMode [true,60,1]`}
	if got := r.take(); !reflect.DeepEqual(got, want) {
		t.Fatalf("%q", got)
	}
	// the session's window starts at the system's clock
	if s.since != p.now {
		t.Fatalf("since %q", s.since)
	}
	// a code while the mode runs: the whitelist at once; the same SGTIN replaces its key
	if c, err := s.AddCode(ctx, sgtin, printed); err != nil || c.Key != hexKey {
		t.Fatalf("%+v %v", c, err)
	}
	if _, err := s.AddCode(ctx, "3014F711A000000000005678", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddCode(ctx, sgtin, hexKey); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddCode(ctx, "x", ""); !errors.Is(err, ErrSGTIN) {
		t.Fatal(err)
	}
	got := r.take()
	if len(got) != 3 || got[2] != `HmIP-RF setInstallModeWithWhitelist [true,60,[{"ADDRESS":"3014F711A000000000001234","KEY":"3A7C51E0B94D26F81C05AE7392D4B61F","KEY_MODE":"LOCAL"},{"ADDRESS":"3014F711A000000000005678"}]]` {
		t.Fatalf("%q", got)
	}
	if len(s.codes) != 2 {
		t.Fatalf("codes %+v", s.codes)
	}
	if err := s.RemoveCode(ctx, "3014-f711-a000-0000-0000-5678"); err != nil {
		t.Fatal(err)
	}
	if got := r.take(); len(got) != 1 || !strings.Contains(got[0], `[{"ADDRESS":"3014F711A000000000001234"`) {
		t.Fatalf("%q", got)
	}
	if err := s.Stop(ctx, HmIP); err != nil {
		t.Fatal(err)
	}
	// not running: a code is only noted
	if _, err := s.AddCode(ctx, "3014F711A000000000009999", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveCode(ctx, "3014F711A000000000009999"); err != nil {
		t.Fatal(err)
	}
	if got := r.take(); !reflect.DeepEqual(got, []string{`HmIP-RF setInstallMode [false]`}) {
		t.Fatalf("%q", got)
	}
	// closing ends what still runs (BidCos), and forgets the session
	s.Close(ctx)
	if got := r.take(); !reflect.DeepEqual(got, []string{`BidCos-RF setInstallMode [false]`}) {
		t.Fatalf("%q", got)
	}
	if s.known != nil || s.codes != nil || s.since != "" {
		t.Fatal("the session is not forgotten")
	}
	for _, sec := range []string{"nope", Wired} {
		if err := s.Start(ctx, sec); err == nil {
			t.Errorf("start %s", sec)
		}
		if err := s.Stop(ctx, sec); err == nil {
			t.Errorf("stop %s", sec)
		}
	}
	r.fail["BidCos-RF setInstallMode"] = errors.New("down")
	if err := s.Start(ctx, BidCos); err == nil || s.running(BidCos) {
		t.Fatal("a failed start runs")
	}
	if err := s.Stop(ctx, BidCos); err == nil {
		t.Fatal("a failed stop")
	}
	// a system that cannot say its clock: the window is the whole boot
	s.Close(ctx)
	p.err = errors.New("no journal")
	if err := s.Start(ctx, HmIP); err != nil || s.since != "" {
		t.Fatal(err, s.since)
	}
}

func TestKeyMismatchAndSerial(t *testing.T) {
	s, r, _, _ := world()
	ctx := context.Background()
	if err := s.TempKey(ctx, " "); !errors.Is(err, ErrTempKey) {
		t.Fatal(err)
	}
	if err := s.AddSerial(ctx, "ab"); !errors.Is(err, ErrSerial) {
		t.Fatal(err)
	}
	// the serial fails for its key; the key set, it is tried again with the temporary key
	r.fail["BidCos-RF addDevice"] = errors.New("holds another key")
	if err := s.AddSerial(ctx, " lab0000009 "); err == nil {
		t.Fatal("no error")
	}
	delete(r.fail, "BidCos-RF addDevice")
	if err := s.TempKey(ctx, "their-key"); err != nil {
		t.Fatal(err)
	}
	want := []string{`BidCos-RF addDevice ["LAB0000009",1]`, `BidCos-RF setTempKey ["their-key"]`, `BidCos-RF getKeyMismatchDevice [true]`, `BidCos-RF addDevice ["LAB0000009",2]`}
	if got := r.take(); !reflect.DeepEqual(got, want) {
		t.Fatalf("%q", got)
	}
	// without a serial the install mode starts with the temporary key
	if err := s.TempKey(ctx, "k2"); err != nil {
		t.Fatal(err)
	}
	if got := r.take(); got[len(got)-1] != `BidCos-RF setInstallMode [true,60,2]` {
		t.Fatalf("%q", got)
	}
	// a serial that failed is left behind once the install mode is started: the key is then the
	// one of the device the install mode hears
	r.fail["BidCos-RF addDevice"] = errors.New("not in reach")
	if err := s.AddSerial(ctx, "NOPE000001"); err == nil {
		t.Fatal("no error")
	}
	delete(r.fail, "BidCos-RF addDevice")
	if err := s.Start(ctx, BidCos); err != nil {
		t.Fatal(err)
	}
	r.take()
	if err := s.TempKey(ctx, "k4"); err != nil {
		t.Fatal(err)
	}
	if got := r.take(); got[len(got)-1] != `BidCos-RF setInstallMode [true,60,2]` {
		t.Fatalf("%q", got)
	}
	r.fail["BidCos-RF setTempKey"] = errors.New("down")
	if err := s.TempKey(ctx, "k3"); err == nil {
		t.Fatal("no error")
	}
}

func TestSearch(t *testing.T) {
	s, r, _, _ := world()
	ctx := context.Background()
	r.answers["BidCos-Wired searchDevices"] = "2"
	if n, err := s.Search(ctx); err != nil || n != 2 || *s.found != 2 {
		t.Fatal(n, err)
	}
	r.fail["BidCos-Wired searchDevices"] = errors.New("down")
	if _, err := s.Search(ctx); err == nil {
		t.Fatal("no error")
	}
}

func TestStatus(t *testing.T) {
	s, r, p, d := world()
	ctx := context.Background()
	// before anything started: the sections, no window, the key-server mode
	st := s.Status(ctx)
	if len(st.Sections) != 3 || st.Sections[0].ID != HmIP || st.Sections[2].Up || len(st.Found) != 0 || st.KeyServerMode != "KEYSERVER_LOCAL" {
		t.Fatalf("%+v", st)
	}
	if got := r.take(); !reflect.DeepEqual(got, []string{`HmIP-RF getInstallMode null`, `BidCos-RF getInstallMode null`}) {
		t.Fatalf("%q", got)
	}
	_, _ = s.AddCode(ctx, sgtin, hexKey)
	_, _ = s.AddCode(ctx, "3014F711A000000000005678", "")
	_, _ = s.AddCode(ctx, "3014F711A000000000009999", "")
	_ = s.Start(ctx, HmIP)
	_ = s.Start(ctx, BidCos)
	r.take()
	n := 3
	s.found = &n
	r.answers["HmIP-RF getInstallMode"] = "42"
	r.answers["BidCos-RF getKeyMismatchDevice"] = `"LAB0000009"`
	r.fail["BidCos-RF getInstallMode"] = errors.New("down")
	text := &sysapi.Text{EN: "declined", DE: "abgelehnt"}
	p.attempts = []sysapi.Attempt{
		{SGTIN: sgtin, Outcome: "key-mismatch", Failed: true, Message: text},
		{SGTIN: "3014f711a000000000005678", Outcome: "included"},
		{SGTIN: "3014F711A00000000000AAAA", Outcome: "rejected", Reason: "key-server-refused", Failed: true, Message: text},
		{SGTIN: "3014F711A000000000000BBB", Outcome: "other-device"},
		{SGTIN: "3014F711A00000000000000A", Outcome: "aborted", Reason: "key-server-unreachable", Failed: true},
	}
	d.view.Devices = append(d.view.Devices, model.Device{ID: "HmIP-RF/NEW"}, model.Device{ID: "VirtualDevices/G", Group: true}, model.Device{ID: "CUxD/X", Foreign: true})
	st = s.Status(ctx)
	hm, bc, wi := st.Sections[0], st.Sections[1], st.Sections[2]
	if hm.Remaining != 42 || len(hm.Codes) != 3 || hm.Codes[0].State != "failed" || hm.Codes[0].Message != text || !hm.Codes[0].Key ||
		hm.Codes[1].State != "paired" || hm.Codes[1].Key || hm.Codes[2].State != "waiting" {
		t.Fatalf("hmip %+v", hm)
	}
	if bc.Error == "" || bc.Mismatch != "LAB0000009" || wi.Searched == nil || *wi.Searched != 3 {
		t.Fatalf("bidcos %+v wired %+v", bc, wi)
	}
	if !reflect.DeepEqual(st.Found, []string{"HmIP-RF/NEW"}) {
		t.Fatalf("found %v", st.Found)
	}
	if len(st.Failures) != 2 || st.Failures[0].SGTIN != "3014F711A00000000000000A" || st.Failures[1].Reason != "key-server-refused" {
		t.Fatalf("failures %+v", st.Failures)
	}
	if p.asked[len(p.asked)-1] != p.now {
		t.Fatalf("asked %v", p.asked)
	}
	// the system's pairing route fails: the codes wait, no failures; no pairing client at all
	p.err = errors.New("no journal")
	if st := s.Status(ctx); st.Sections[0].Codes[0].State != "waiting" || len(st.Failures) != 0 {
		t.Fatalf("%+v", st)
	}
	s.P = nil
	if st := s.Status(ctx); st.KeyServerMode != "" {
		t.Fatalf("%+v", st)
	}
	// an interface the system does not have is no section
	d.view.Interfaces = []model.Interface{{Name: model.HmIPRF, Up: true}}
	if st := s.Status(ctx); len(st.Sections) != 1 {
		t.Fatalf("%+v", st.Sections)
	}
}

func TestDefaults(t *testing.T) {
	s := &Session{}
	if s.secs() != 60 || s.now().IsZero() || (&Session{Seconds: 30}).secs() != 30 {
		t.Fatal("defaults")
	}
}
