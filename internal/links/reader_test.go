package links_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"
	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"
	"github.com/openccu-lite/lite-addon-logic/internal/fakesys"
	"github.com/openccu-lite/lite-addon-logic/internal/hdc"
	"github.com/openccu-lite/lite-addon-logic/internal/links"
)

// The read model against the fake system with hm-simulator behind it (its lab devices and
// links, cmd/fakesystem -simulator): what the e2e specs see, from the Go side.

var (
	fake *fakesys.Server
	srv  *httptest.Server
	data *hdc.Data
)

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	script, err := fakesys.FindSimulator(".")
	if err != nil {
		println("links tests: " + err.Error())
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	sim, err := fakesys.StartSim(ctx, fakesys.SimOptions{Script: script})
	if err != nil {
		println("links tests: " + err.Error())
		return 1
	}
	defer sim.Close()
	fake = fakesys.New()
	defer fake.Close()
	if err := fake.UseSim(ctx, sim, sim.Devices); err != nil {
		println("links tests: " + err.Error())
		return 1
	}
	if err := fake.SeedLinks(ctx); err != nil {
		println("links tests: " + err.Error())
		return 1
	}
	srv = httptest.NewServer(fake.Handler())
	defer srv.Close()
	dir, _ := filepath.Abs(filepath.Join(filepath.Dir(script), "..", "homematic-device-config", "data", "dist"))
	data = &hdc.Data{FS: os.DirFS(dir)}
	return m.Run()
}

func newReader() *links.Reader {
	return &links.Reader{
		Lite: litesource.New(srv.URL, addonkit.StaticToken("x")),
		Own:  "Logic",
		Data: data,
		Writers: func() map[string][]links.ProgramRef {
			return map[string][]links.ProgramRef{
				"HmIP-RF/00000000000014:2": {{Key: "flur-nachts", Name: "Flur nachts aus"}},
				"HmIP-RF/00000000000014:4": {{Key: "flur-sperre", Name: "Flur sperren"}},
			}
		},
		Settle: 50 * time.Millisecond,
		Retry:  50 * time.Millisecond,
	}
}

func rowOf(t *testing.T, l *links.List, sender, receiver string) links.Row {
	t.Helper()
	for _, r := range l.Links {
		if r.Sender.Address == sender && r.Receiver.Address == receiver {
			return r
		}
	}
	t.Fatalf("no link %s -> %s", sender, receiver)
	return links.Row{}
}

func TestList(t *testing.T) {
	r := newReader()
	ctx := context.Background()
	l, err := r.List(ctx, links.Query{Lang: "en"})
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Links) != 10 || l.Revision != 1 {
		t.Fatalf("links %d, revision %d", len(l.Links), l.Revision)
	}
	flur := rowOf(t, l, "00000000000010:1", "00000000000014:2")
	if flur.Receiver.Name != "Licht Flur" || flur.Receiver.Letter != "A" || flur.Receiver.Output != "00000000000014:1" || flur.Receiver.Family != "switch" {
		t.Errorf("receiver %+v", flur.Receiver)
	}
	if flur.Summary != "Switch - on / off" || flur.Custom || flur.Profile == nil {
		t.Errorf("summary %q custom %v profile %+v", flur.Summary, flur.Custom, flur.Profile)
	}
	if len(flur.Programs) != 1 || flur.Programs[0].Key != "flur-nachts" {
		t.Errorf("programs %+v", flur.Programs)
	}
	if len(flur.Receiver.Rooms) != 1 || flur.Receiver.Rooms[0] != "Hallway" {
		t.Errorf("rooms %v", flur.Receiver.Rooms)
	}
	if office := rowOf(t, l, "00000000000009:1", "00000000000004:4"); !office.Pending {
		t.Error("the office switch waits for its configuration")
	}
	if own := rowOf(t, l, "00000000000006:1", "00000000000006:3"); !own.Internal {
		t.Error("the dimmer's own key link is internal")
	}
	if rfd := rowOf(t, l, "LAB0000002:1", "LAB0000002:1"); !rfd.Internal || !rfd.Custom {
		t.Errorf("rfd's own link: %+v", rfd)
	}
	// narrowed to a device, and to receivers
	l, err = r.List(ctx, links.Query{Lang: "de", Device: "HmIP-RF/00000000000006"})
	if err != nil || len(l.Links) != 3 {
		t.Fatalf("device: %v %d", err, len(l.Links))
	}
	if s := rowOf(t, l, "00000000000011:1", "00000000000006:3").Summary; !strings.HasPrefix(s, "Dimmer") {
		t.Errorf("de summary %q", s)
	}
	l, err = r.List(ctx, links.Query{Receivers: []string{"HmIP-RF/00000000000014:2", "BidCos-RF/LAB0000002:1"}})
	if err != nil || len(l.Links) != 3 {
		t.Fatalf("receivers: %v %d", err, len(l.Links))
	}
	if r.Reads() != 1 {
		t.Errorf("the interfaces were read %d times", r.Reads())
	}
}

func TestLink(t *testing.T) {
	r := newReader()
	ctx := context.Background()
	d, err := r.Link(ctx, "HmIP-RF", "00000000000010:1", "00000000000014:2", "en")
	if err != nil {
		t.Fatal(err)
	}
	if d.Types.ReceiverType != "SWITCH_VIRTUAL_RECEIVER" || d.SenderEnd.ParentType != "HMIP-WRC2" || d.ReceiverEnd.Firmware == "" {
		t.Errorf("types %+v ends %+v %+v", d.Types, d.SenderEnd, d.ReceiverEnd)
	}
	if d.ReceiverParamset == nil || d.ReceiverParamset.Values["SHORT_PROFILE_ACTION_TYPE"] == nil || len(d.ReceiverParamset.Description) == 0 {
		t.Errorf("receiver paramset %+v", d.ReceiverParamset)
	}
	if _, ok := d.Queries.Master["00000000000010:1"]; !ok {
		t.Error("the sender's MASTER is among the answers")
	}
	if d.Row.Summary == "" {
		t.Error("no summary")
	}
	// BidCos: the paramset id is asked, the sender's side read
	if d, err = r.Link(ctx, "BidCos-RF", "LAB0000002:1", "LAB0000002:1", "de"); err != nil {
		t.Fatal(err)
	}
	if _, ok := d.Queries.LinkParamsetID["LAB0000002:1"]; !ok {
		t.Error("BidCos asks the paramset id")
	}
	for _, c := range [][3]string{{"Nowhere", "a:1", "b:1"}, {"HmIP-RF", "00000000000010:1", "00000000000006:3"}} {
		if _, err := r.Link(ctx, c[0], c[1], c[2], "en"); !errors.Is(err, links.ErrNotFound) {
			t.Errorf("%v: %v", c, err)
		}
	}
}

func TestCandidates(t *testing.T) {
	r := newReader()
	ctx := context.Background()
	c, err := r.Candidates(ctx, "HmIP-RF/00000000000010:1", true, "en")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]links.Candidate{}
	for _, x := range c {
		seen[x.Address] = x
	}
	if _, ok := seen["00000000000014:2"]; ok {
		t.Error("an existing partner is no candidate")
	}
	if x, ok := seen["00000000000014:6"]; !ok || x.Letter != "A" || !x.Profiles {
		t.Errorf("14:6: %+v %v", x, ok)
	}
	// the LINK description identity: the same for the actuator's equal channels, another for another type
	if x, y := seen["00000000000014:6"], seen["00000000000014:10"]; x.Identity == "" || x.Identity != y.Identity || !strings.HasPrefix(x.Identity, "HmIP-RF/HmIPW-DRS8/") {
		t.Errorf("identities %q %q", x.Identity, y.Identity)
	}
	if x, y := seen["00000000000014:6"], seen["00000000000006:3"]; y.Identity == "" || x.Identity == y.Identity {
		t.Errorf("identities of other types %q %q", x.Identity, y.Identity)
	}
	c, err = r.Candidates(ctx, "HmIP-RF/00000000000014:6", false, "en")
	if err != nil || len(c) == 0 {
		t.Fatalf("senders: %v %d", err, len(c))
	}
	if _, err := r.Candidates(ctx, "HmIP-RF/NOPE:1", true, "en"); !errors.Is(err, links.ErrNotFound) {
		t.Errorf("unknown channel: %v", err)
	}
	if _, err := r.Candidates(ctx, "bad", true, "en"); !errors.Is(err, links.ErrNotFound) {
		t.Errorf("no interface: %v", err)
	}
}

func TestOutputs(t *testing.T) {
	r := newReader()
	ctx := context.Background()
	refs, err := r.Outputs(ctx, "HmIP-RF/00000000000014")
	if err != nil || len(refs) != 8 || refs[0].ID != "00000000000014:1" || !refs[0].Combinable {
		t.Fatalf("outputs: %v %+v", err, refs)
	}
	if _, err := r.Outputs(ctx, "HmIP-RF/NOPE"); !errors.Is(err, links.ErrNotFound) {
		t.Errorf("unknown device: %v", err)
	}
	o, err := r.Output(ctx, "HmIP-RF", "00000000000014:1", "en")
	if err != nil {
		t.Fatal(err)
	}
	if len(o.Channels) != 3 || o.WeekChannel != "00000000000014:33" || o.Result == nil || o.Computed == nil || len(o.Errors) != 0 {
		t.Fatalf("output %+v", o)
	}
	a, b, c := o.Channels[0], o.Channels[1], o.Channels[2]
	if a.Role != "normal" || len(a.Feeders) != 3 || a.Feeders[2].Kind != "program" || a.RuleText == "" || a.RuleLabel != "Connection rule" {
		t.Errorf("A %+v", a)
	}
	if b.Rule != "LOGIC_AND" || b.Role != "cap" || len(b.Feeders) != 1 || b.Feeders[0].Week == nil || b.Feeders[0].Week.Hour != 6 {
		t.Errorf("B %+v", b)
	}
	if c.Role != "override" || a.Powerup == nil || a.Powerup.Jump != "OFF" {
		t.Errorf("C %+v A powerup %+v", c, a.Powerup)
	}
	// a switch takes the WebUI's seven rules, each with its words; the plan names the list it was read from
	if len(a.RuleOptions) != 7 || a.RuleOptions[0].Rule != "LOGIC_OR" || a.RuleOptions[1].Text == "" || len(a.Rule2Options) != 0 || o.LinksRevision == "" {
		t.Errorf("switch rules %+v revision %q", a.RuleOptions, o.LinksRevision)
	}
	// a dimmer: levels, the device's own key as an internal feeder
	o, err = r.Output(ctx, "HmIP-RF", "00000000000006:2", "de")
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int{}
	for _, f := range o.Channels[0].Feeders {
		kinds[f.Kind]++
	}
	if len(o.Channels[0].RuleOptions) != 17 {
		t.Errorf("dimmer rules %+v", o.Channels[0].RuleOptions)
	}
	if o.Family != "dimmer" || kinds["internal"] != 1 || kinds["link"] != 2 || o.Channels[0].Level == nil || o.Channels[0].Level.Param != "LEVEL" {
		t.Errorf("dimmer %+v feeders %v", o, kinds)
	}
	// a blind: two rules
	if o, err = r.Output(ctx, "HmIP-RF", "00000000000004:3", "en"); err != nil || o.Channels[0].Rule2 == "" || o.Channels[0].Rule2Text == "" || len(o.Channels[0].Rule2Options) == 0 {
		t.Errorf("blind: %v %+v", err, o)
	}
	for _, c := range [][2]string{{"Nowhere", "x:1"}, {"HmIP-RF", "00000000000010:1"}} {
		if _, err := r.Output(ctx, c[0], c[1], "en"); !errors.Is(err, links.ErrNotFound) {
			t.Errorf("%v: %v", c, err)
		}
	}
}

// post calls the fake system's door to the simulator.
func post(t *testing.T, path string, params ...any) {
	t.Helper()
	b, _ := json.Marshal(params)
	res, err := http.Post(srv.URL+path, "application/json", strings.NewReader(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("%s: %d", path, res.StatusCode)
	}
}

func TestRunFollowsTheStream(t *testing.T) {
	r := newReader()
	logged := make(chan string, 16)
	r.Log = func(f string, a ...any) {
		select {
		case logged <- f:
		default:
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		r.Run(ctx)
		close(done)
	}()
	wait := func(want int64) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for r.Revision() < want {
			if time.Now().After(deadline) {
				t.Fatalf("revision %d, want %d", r.Revision(), want)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	wait(1)
	post(t, "/dev/sim/HmIP-RF/addLink", "00000000000013:1", "00000000000014:6", "", "")
	wait(2)
	l, err := r.List(ctx, links.Query{Receivers: []string{"HmIP-RF/00000000000014:6"}})
	if err != nil || len(l.Links) != 1 {
		t.Fatalf("after addLink: %v %+v", err, l)
	}
	// a MASTER change (hint 0) forgets the device's paramsets, no new read
	post(t, "/dev/sim/HmIP-RF/putParamset", "00000000000014:7", "MASTER", map[string]any{"LOGIC_COMBINATION": 3})
	post(t, "/dev/sim/HmIP-RF/removeLink", "00000000000013:1", "00000000000014:6")
	wait(3)
	o, err := r.Output(ctx, "HmIP-RF", "00000000000014:5", "en")
	if err != nil || o.Channels[1].Rule != "LOGIC_XOR" {
		t.Errorf("after the MASTER change: %v %+v", err, o)
	}
	// Reload: every interface read again (once the stream's late events of the removal are read)
	settle := func() {
		for last := int64(-1); last != r.Revision(); {
			last = r.Revision()
			time.Sleep(300 * time.Millisecond)
		}
	}
	settle()
	before := r.Revision()
	if err := r.Refresh(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if r.Revision() != before+1 {
		t.Errorf("revision %d after Refresh, %d before", r.Revision(), before)
	}
	// an interface that restarts is read again; the addon's own interface and device are not
	fake.Lite.Push("interface", map[string]any{"interface": "Logic", "state": "up"})
	fake.Lite.Push("updateDevice", map[string]any{"interface": "Logic", "addresses": []string{"x:1"}, "hint": 1})
	fake.Lite.Push("interface", map[string]any{"interface": "HmIP-RF", "state": "restarted"})
	wait(before + 2)
	fake.Lite.Resync("test")
	wait(before + 3)
	cancel()
	<-done
}

func TestRunRetries(t *testing.T) {
	logged := make(chan string, 4)
	r := &links.Reader{Lite: failing{ifaces: errors.New("down")}, Retry: 5 * time.Millisecond, Log: func(f string, a ...any) {
		select {
		case logged <- f:
		default:
		}
	}}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		r.Run(ctx)
		close(done)
	}()
	<-logged
	<-logged
	cancel()
	<-done
	// a stream that ends ends Run
	r = &links.Reader{Lite: closing{failing{call: func(iface, method string) (json.RawMessage, error) { return json.RawMessage(`[]`), nil }}}}
	r.Run(context.Background())
}

// closing is a Source whose event stream ends at once.
type closing struct{ failing }

func (c closing) Events(ctx context.Context, q litesource.Filter, last string) <-chan litesource.Message {
	ch := make(chan litesource.Message)
	close(ch)
	return ch
}

// failing is a Source whose calls fail.
type failing struct {
	links.Source
	ifaces error
	call   func(iface, method string) (json.RawMessage, error)
}

func (f failing) Interfaces(ctx context.Context) ([]litesource.Interface, error) {
	if f.ifaces != nil {
		return nil, f.ifaces
	}
	return []litesource.Interface{{Name: "HmIP-RF"}, {Name: "Logic"}}, nil
}

func (f failing) Call(ctx context.Context, iface, method string, params ...any) (json.RawMessage, error) {
	return f.call(iface, method)
}

func (f failing) Names(ctx context.Context) (*litesource.Names, error) {
	return nil, errors.New("no names")
}

func (f failing) State(ctx context.Context, q litesource.Filter) (*litesource.Snapshot, error) {
	return nil, errors.New("no state")
}

func (f failing) Events(ctx context.Context, q litesource.Filter, last string) <-chan litesource.Message {
	ch := make(chan litesource.Message)
	go func() {
		<-ctx.Done()
		close(ch)
	}()
	return ch
}

func TestFailures(t *testing.T) {
	ctx := context.Background()
	r := &links.Reader{Lite: failing{ifaces: errors.New("down")}}
	if _, err := r.List(ctx, links.Query{}); err == nil {
		t.Error("no interfaces: an error")
	}
	// listDevices fails: the interface is listed with its error
	r = &links.Reader{Lite: failing{call: func(iface, method string) (json.RawMessage, error) {
		return nil, errors.New("timeout")
	}}, Own: "Logic"}
	l, err := r.List(ctx, links.Query{})
	if err != nil || len(l.Interfaces) != 1 || l.Interfaces[0].Error == "" {
		t.Fatalf("%v %+v", err, l)
	}
	// getLinks unknown: no links; a link whose paramsets fail is listed with its error
	r = &links.Reader{Lite: failing{call: func(iface, method string) (json.RawMessage, error) {
		switch method {
		case "listDevices":
			return json.RawMessage(`[{"ADDRESS":"A","TYPE":"X","CHILDREN":["A:1"]},{"ADDRESS":"A:1","PARENT":"A","TYPE":"KEY_TRANSCEIVER","PARAMSETS":["LINK"]},{"ADDRESS":"B","TYPE":"Y"},{"ADDRESS":"B:1","PARENT":"B","TYPE":"SWITCH_VIRTUAL_RECEIVER","PARAMSETS":["LINK","MASTER"]}]`), nil
		case "getLinks":
			return json.RawMessage(`[{"SENDER":"A:1","RECEIVER":"B:1"}]`), nil
		}
		return nil, &litesource.RPCError{Code: -1, Message: "Failure"}
	}}, Own: "Logic", Data: data}
	l, err = r.List(ctx, links.Query{Lang: "en"})
	if err != nil || len(l.Links) != 1 || l.Links[0].Error == "" {
		t.Fatalf("%v %+v", err, l)
	}
	if _, err := r.Link(ctx, "HmIP-RF", "A:1", "B:1", "en"); err == nil {
		t.Error("a link whose paramset fails is an error")
	}
	o, err := r.Output(ctx, "HmIP-RF", "B:1", "en")
	if err != nil || len(o.Errors) == 0 {
		t.Errorf("output with failing reads: %v %+v", err, o)
	}
	r = &links.Reader{Lite: failing{call: func(iface, method string) (json.RawMessage, error) {
		if method == "listDevices" {
			return json.RawMessage(`[]`), nil
		}
		return nil, &litesource.RPCError{Code: -32601, Message: "unknown method getLinks"}
	}}}
	if l, err = r.List(ctx, links.Query{}); err != nil || len(l.Links) != 0 || l.Interfaces[0].Error != "" {
		t.Errorf("getLinks unknown: %v %+v", err, l)
	}
}
