package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"
	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/fakesys"
	"github.com/openccu-lite/lite-addon-logic/internal/pace"
)

// --- against the simulated system: the real interface processes' paramsets ---------------

var sim *fakesys.Sim

func TestMain(m *testing.M) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	s, err := fakesys.StartSim(ctx, fakesys.SimOptions{})
	cancel()
	if err != nil {
		fmt.Fprintln(os.Stderr, "the simulator:", err)
		os.Exit(1)
	}
	sim = s
	code := m.Run()
	sim.Close()
	os.Exit(code)
}

func system(t *testing.T) (*Service, *fakesys.System) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	fs, err := fakesys.New(ctx, fakesys.Options{Sim: sim, Watch: -1})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(fs.Handler())
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
		fs.Close()
	})
	return &Service{C: litesource.New(srv.URL, addonkit.StaticToken("")), Parallel: 2}, fs
}

func TestReadAndSave(t *testing.T) {
	s, fs := system(t)
	ctx := context.Background()
	d, err := s.Read(ctx, "HmIP-RF", "00000000000004")
	if err != nil {
		t.Fatal(err)
	}
	if d.Type != "HmIP-BBL" || len(d.Descriptions) != 9 || len(d.Paramsets) != 9 {
		t.Fatalf("read %s %d %d", d.Type, len(d.Descriptions), len(d.Paramsets))
	}
	dev, ch1, ch7 := d.Paramsets[0], d.Paramsets[2], d.Paramsets[8]
	if dev.Index != -1 || dev.Type != "" || ch1.Index != 1 || ch1.Type != "KEY_TRANSCEIVER" || ch1.ParamsetID != "hmip-bbl_1_master" {
		t.Fatalf("entries %+v %+v", dev, ch1)
	}
	if len(ch7.Description) < 100 || string(ch1.Values["LONG_PRESS_TIME"]) == "" {
		t.Fatalf("descriptions and values: %d %v", len(ch7.Description), ch1.Values)
	}
	if !strings.Contains(string(ch1.Description["LONG_PRESS_TIME"]), `"TYPE":"FLOAT"`) {
		t.Fatalf("the raw description %s", ch1.Description["LONG_PRESS_TIME"])
	}

	// a FLOAT goes as a double, an ENUM as its index; only what is sent is written
	res, err := s.Save(ctx, "HmIP-RF", "00000000000004", []Write{{Address: "00000000000004:1", Values: map[string]json.RawMessage{"LONG_PRESS_TIME": json.RawMessage("0.8")}}})
	if err != nil || len(res.Results) != 1 || !res.Results[0].OK || res.Pending {
		t.Fatalf("save %+v %v", res, err)
	}
	d, _ = s.Read(ctx, "HmIP-RF", "00000000000004")
	if string(d.Paramsets[2].Values["LONG_PRESS_TIME"]) != "0.8" {
		t.Fatalf("written %s", d.Paramsets[2].Values["LONG_PRESS_TIME"])
	}
	if fs.Calls()[len(fs.Calls())-1] == "" {
		t.Fatal("no calls")
	}
	_, _ = s.Save(ctx, "HmIP-RF", "00000000000004", []Write{{Address: "00000000000004:1", Values: map[string]json.RawMessage{"LONG_PRESS_TIME": json.RawMessage("0.4")}}})

	// a value the description does not allow stops the whole write before anything is sent
	before := len(fs.Calls())
	_, err = s.Save(ctx, "HmIP-RF", "00000000000004", []Write{
		{Address: "00000000000004:1", Values: map[string]json.RawMessage{"LONG_PRESS_TIME": json.RawMessage("0.5")}},
		{Address: "00000000000004:2", Values: map[string]json.RawMessage{"NOPE": json.RawMessage("1")}},
	})
	var inv *InvalidError
	if !errors.As(err, &inv) || len(inv.Problems) != 1 || inv.Problems[0].Code != "unknown-parameter" || !strings.Contains(err.Error(), "NOPE") {
		t.Fatalf("invalid %v", err)
	}
	for _, c := range fs.Calls()[before:] {
		if strings.Contains(c, "putParamset") {
			t.Fatalf("written despite the problem: %v", fs.Calls()[before:])
		}
	}

	// another device's channel, a channel as the device, an unknown device
	if _, err := s.Save(ctx, "HmIP-RF", "00000000000004", []Write{{Address: "00000000000009:1"}}); !errors.Is(err, ErrUnknown) {
		t.Fatalf("foreign channel %v", err)
	}
	if _, err := s.Read(ctx, "HmIP-RF", "00000000000004:1"); !errors.Is(err, ErrUnknown) {
		t.Fatalf("a channel %v", err)
	}
	if _, err := s.Read(ctx, "HmIP-RF", "NOSUCHDEVICE"); !errors.Is(err, ErrUnknown) {
		t.Fatalf("unknown %v", err)
	}
	if _, err := s.Save(ctx, "HmIP-RF", "00000000000004", []Write{{Address: "00000000000004:1"}, {Address: "00000000000004:1"}}); !errors.As(err, &inv) {
		t.Fatalf("twice %v", err)
	}
	// nothing to write
	if res, err := s.Save(ctx, "HmIP-RF", "00000000000004", nil); err != nil || len(res.Results) != 0 {
		t.Fatalf("nothing %+v %v", res, err)
	}
	if res, err := s.Save(ctx, "HmIP-RF", "00000000000004", []Write{{Address: "00000000000004:1"}}); err != nil || !res.Results[0].OK {
		t.Fatalf("empty %+v %v", res, err)
	}

	// CONFIG_PENDING of the maintenance channel is the answer's pending
	if _, err := sim.Scenario(ctx, "setServiceMessage", "rfd", "LAB0000002:0", "CONFIG_PENDING", true); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = sim.Scenario(ctx, "setServiceMessage", "rfd", "LAB0000002:0", "CONFIG_PENDING", false) }()
	b, err := s.Read(ctx, "BidCos-RF", "LAB0000002")
	if err != nil {
		t.Fatal(err)
	}
	var ch *Entry
	for i := range b.Paramsets {
		if b.Paramsets[i].Index == 1 {
			ch = &b.Paramsets[i]
		}
	}
	var name string
	for k := range ch.Description {
		name = k
		break
	}
	res, err = s.Save(ctx, "BidCos-RF", "LAB0000002", []Write{{Address: ch.Address, Values: map[string]json.RawMessage{name: ch.Values[name]}}})
	if err != nil || !res.Pending {
		t.Fatalf("pending %+v %v", res, err)
	}

	// a group whose interface answers no description has none to show
	g, err := s.Read(ctx, "VirtualDevices", "INT0000001")
	if err == nil {
		for _, e := range g.Paramsets {
			if e.Error == "" {
				t.Fatalf("a group's paramset %+v", e)
			}
		}
	}
}

// --- the branches the simulator does not take: a fake process ----------------------------

type proc struct {
	mu    sync.Mutex
	descs map[string]string
	fail  map[string]error
	sets  litesource.ParamsetCache
	errs  map[string]string
	pfail error
	puts  []string
	// spans are the putParamset calls' start and end; slow holds each of them that long
	spans [][2]time.Time
	slow  time.Duration
}

func (p *proc) Call(_ context.Context, _, method string, params ...any) (json.RawMessage, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	addr, _ := params[0].(string)
	if err := p.fail[method+" "+addr]; err != nil {
		return nil, err
	}
	switch method {
	case "getDeviceDescription":
		d, ok := p.descs[addr]
		if !ok {
			return nil, &litesource.RPCError{Code: -2, Message: "unknown"}
		}
		return json.RawMessage(d), nil
	case "getParamset":
		return json.RawMessage(`{"A":1}`), nil
	case "getParamsetId":
		return json.RawMessage(`"x"`), nil
	case "putParamset":
		start := time.Now()
		if p.slow > 0 {
			p.mu.Unlock()
			time.Sleep(p.slow)
			p.mu.Lock()
		}
		p.spans = append(p.spans, [2]time.Time{start, time.Now()})
		b, _ := json.Marshal(params[2])
		p.puts = append(p.puts, addr+" "+string(b))
		return json.RawMessage(`""`), nil
	case "getValue":
		return json.RawMessage(`true`), nil
	}
	return nil, errors.New("unexpected " + method)
}

func (p *proc) ParamsetsFor(_ context.Context, _ string, addresses []string, _ string) (map[string]string, litesource.ParamsetCache, map[string]string, error) {
	if p.pfail != nil {
		return nil, nil, nil, p.pfail
	}
	keys := map[string]string{}
	for _, a := range addresses {
		if _, bad := p.errs[a]; !bad {
			keys[a] = "k"
		}
	}
	return keys, p.sets, p.errs, nil
}

func desc(t *testing.T, s string) litesource.ParamDesc {
	t.Helper()
	var d litesource.ParamDesc
	if err := json.Unmarshal([]byte(s), &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func newProc(t *testing.T) *proc {
	return &proc{
		descs: map[string]string{
			"D":   `{"ADDRESS":"D","TYPE":"T","CHILDREN":["D:0","D:1","D:x"],"PARAMSETS":["MASTER"],"FLAGS":1}`,
			"D:0": `{"ADDRESS":"D:0","PARENT":"D","TYPE":"MAINTENANCE","PARAMSETS":["MASTER","VALUES"],"FLAGS":2,"INDEX":0}`,
			"D:1": `{"ADDRESS":"D:1","PARENT":"D","TYPE":"SWITCH","PARAMSETS":["MASTER"],"FLAGS":1}`,
			"D:x": `{"ADDRESS":"D:x","PARENT":"D","TYPE":"ODD","PARAMSETS":["VALUES"]}`,
			"N":   `{"ADDRESS":"N","TYPE":"T","PARAMSETS":["VALUES"]}`,
			"E":   `{}`,
		},
		sets: litesource.ParamsetCache{"k": {"A": desc(t, `{"TYPE":"INTEGER","OPERATIONS":3,"MIN":0,"MAX":5}`)}},
		errs: map[string]string{},
		fail: map[string]error{},
	}
}

func TestReadBranches(t *testing.T) {
	ctx := context.Background()
	p := newProc(t)
	s := &Service{C: p}
	d, err := s.Read(ctx, "X", "D")
	if err != nil || len(d.Paramsets) != 3 || d.Paramsets[1].Index != 0 || d.Paramsets[1].Visible || d.Paramsets[2].Index != 1 || d.Paramsets[0].ParamsetID != "x" {
		t.Fatalf("%+v %v", d, err)
	}
	// no MASTER at all
	if d, err := s.Read(ctx, "X", "N"); err != nil || len(d.Paramsets) != 0 {
		t.Fatalf("none %+v %v", d, err)
	}
	// a description that is no description
	if _, err := s.Read(ctx, "X", "E"); !errors.Is(err, ErrUnknown) {
		t.Fatalf("empty %v", err)
	}
	// the process does not answer
	p.fail["getDeviceDescription D:1"] = &litesource.RPCError{Code: -32000, Message: "down"}
	if _, err := s.Read(ctx, "X", "D"); err == nil || errors.Is(err, ErrUnknown) {
		t.Fatalf("down %v", err)
	}
	delete(p.fail, "getDeviceDescription D:1")
	p.fail["getDeviceDescription D"] = errors.New("no answer")
	if _, err := s.Read(ctx, "X", "D"); err == nil || errors.Is(err, ErrUnknown) {
		t.Fatalf("no answer %v", err)
	}
	delete(p.fail, "getDeviceDescription D")
	// one paramset not described, one whose values fail or are no object, one down
	p.errs["D:1"] = "unknown paramset"
	p.fail["getParamset D:0"] = &litesource.RPCError{Code: -3, Message: "no"}
	d, err = s.Read(ctx, "X", "D")
	if err != nil || d.Paramsets[2].Error != "unknown paramset" || d.Paramsets[1].Error == "" || d.Paramsets[1].Description != nil {
		t.Fatalf("errors %+v %v", d.Paramsets, err)
	}
	p.errs = map[string]string{}
	p.sets = litesource.ParamsetCache{}
	d, _ = s.Read(ctx, "X", "D")
	if d.Paramsets[0].Error != "no description" {
		t.Fatalf("no description %+v", d.Paramsets[0])
	}
	p.sets = newProc(t).sets
	p.fail["getParamset D:0"] = &litesource.RPCError{Code: -32000, Message: "down"}
	if _, err := s.Read(ctx, "X", "D"); err == nil {
		t.Fatal("down while reading values")
	}
	delete(p.fail, "getParamset D:0")
	p.pfail = errors.New("cache")
	if _, err := s.Read(ctx, "X", "D"); err == nil {
		t.Fatal("the cache fails")
	}
	if _, err := s.Save(ctx, "X", "D", []Write{{Address: "D:1"}}); err == nil {
		t.Fatal("the cache fails on save")
	}
	p.pfail = nil
	// the device fails on save, a paramset is not described on save
	p.fail["getDeviceDescription D"] = errors.New("gone")
	if _, err := s.Save(ctx, "X", "D", []Write{{Address: "D:1"}}); err == nil {
		t.Fatal("save of a device that does not answer")
	}
	delete(p.fail, "getDeviceDescription D")
	p.errs["D:1"] = "nope"
	if _, err := s.Save(ctx, "X", "D", []Write{{Address: "D:1"}}); !errors.Is(err, ErrUnknown) {
		t.Fatalf("not described %v", err)
	}
}

func TestValuesNotAnObject(t *testing.T) {
	p := newProc(t)
	s := &Service{C: valuesAs{p, `[1]`}}
	d, err := s.Read(context.Background(), "X", "D")
	if err != nil || !strings.Contains(d.Paramsets[0].Error, "values") {
		t.Fatalf("%+v %v", d.Paramsets, err)
	}
	s = &Service{C: valuesAs{p, `null`}}
	d, _ = s.Read(context.Background(), "X", "D")
	if d.Paramsets[0].Values == nil || d.Paramsets[0].Error != "" {
		t.Fatalf("null values %+v", d.Paramsets[0])
	}
}

type valuesAs struct {
	*proc
	raw string
}

func (v valuesAs) Call(ctx context.Context, iface, method string, params ...any) (json.RawMessage, error) {
	if method == "getParamset" {
		return json.RawMessage(v.raw), nil
	}
	return v.proc.Call(ctx, iface, method, params...)
}

func TestSaveBranches(t *testing.T) {
	ctx := context.Background()
	p := newProc(t)
	s := &Service{C: p}
	p.fail["putParamset D:1"] = &litesource.RPCError{Code: -5, Message: "refused"}
	res, err := s.Save(ctx, "X", "D", []Write{
		{Address: "D", Values: map[string]json.RawMessage{"A": json.RawMessage("2")}},
		{Address: "D:1", Values: map[string]json.RawMessage{"A": json.RawMessage("3")}},
	})
	if err != nil || !res.Results[0].OK || res.Results[1].OK || !strings.Contains(res.Results[1].Error, "refused") || !res.Pending {
		t.Fatalf("%+v %v", res, err)
	}
	if p.puts[0] != `D {"A":2}` {
		t.Fatalf("puts %v", p.puts)
	}
	// the maintenance channel does not answer: not pending
	p.fail["getValue D:0"] = errors.New("x")
	res, _ = s.Save(ctx, "X", "D", []Write{{Address: "D", Values: map[string]json.RawMessage{"A": json.RawMessage("2")}}})
	if res.Pending {
		t.Fatal("pending without an answer")
	}
	// a channel without MASTER, a device without a maintenance channel
	if _, err := s.Save(ctx, "X", "D", []Write{{Address: "D:x"}}); !errors.Is(err, ErrUnknown) {
		t.Fatalf("no MASTER %v", err)
	}
	if s.pending(ctx, "X", []description{{Address: "Q"}, {Address: "Q:1"}}) {
		t.Fatal("pending without :0")
	}
}

// TestSaveRefusesWhatTheProcessWouldStore: the fake process takes every value (as hmipserver
// does), so only the check stands between a wrong enum and the device; one bad value stops the
// whole save and nothing is written.
func TestSaveRefusesWhatTheProcessWouldStore(t *testing.T) {
	ctx := context.Background()
	p := newProc(t)
	p.sets["k"]["LC"] = desc(t, `{"TYPE":"ENUM","OPERATIONS":7,"MIN":0,"MAX":2,"VALUE_LIST":["LOGIC_INACTIVE","LOGIC_OR","LOGIC_AND"]}`)
	s := &Service{C: p, Pace: &pace.Pacer{Gap: -1}}
	for _, bad := range []string{`99`, `"LOGIC_FOO"`, `-1`, `1.5`} {
		_, err := s.Save(ctx, "HmIP-RF", "D", []Write{
			{Address: "D", Values: map[string]json.RawMessage{"A": json.RawMessage("2")}},
			{Address: "D:1", Values: map[string]json.RawMessage{"LC": json.RawMessage(bad)}},
		})
		var inv *InvalidError
		if !errors.As(err, &inv) || len(inv.Problems) != 1 || inv.Problems[0].Address != "D:1" || inv.Problems[0].Param != "LC" {
			t.Fatalf("%s: %v", bad, err)
		}
	}
	if len(p.puts) != 0 {
		t.Fatalf("written: %v", p.puts)
	}
	if _, err := s.Save(ctx, "HmIP-RF", "D", []Write{{Address: "D:1", Values: map[string]json.RawMessage{"LC": json.RawMessage(`"LOGIC_AND"`)}}}); err != nil || len(p.puts) != 1 || p.puts[0] != `D:1 {"LC":"LOGIC_AND"}` {
		t.Fatalf("%v %v", err, p.puts)
	}
}

// TestSavePaced measures the gap: on a radio interface every putParamset starts at least the
// pacer's gap after the one before it ended, also across two saves at once, and the second save
// waits for the first instead of slipping between its paramsets.
func TestSavePaced(t *testing.T) {
	const gap = 80 * time.Millisecond
	ctx := context.Background()
	p := newProc(t)
	p.slow = 20 * time.Millisecond
	s := &Service{C: p, Pace: &pace.Pacer{Gap: gap}}
	writes := func(v string) []Write {
		return []Write{
			{Address: "D", Values: map[string]json.RawMessage{"A": json.RawMessage(v)}},
			{Address: "D:0", Values: map[string]json.RawMessage{}},
			{Address: "D:1", Values: map[string]json.RawMessage{"A": json.RawMessage(v)}},
		}
	}
	var mu sync.Mutex
	var second []Progress
	first := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, err := s.SaveWith(ctx, "HmIP-RF", "D", writes("1"), func(pr Progress) {
			if pr.Address == "D" {
				close(first) // the first save holds the turn
			}
		})
		if err != nil {
			t.Error(err)
		}
	}()
	go func() {
		defer wg.Done()
		<-first
		_, err := s.SaveWith(ctx, "HmIP-RF", "D", writes("2"), func(pr Progress) {
			mu.Lock()
			second = append(second, pr)
			mu.Unlock()
		})
		if err != nil {
			t.Error(err)
		}
	}()
	wg.Wait()
	if len(p.puts) != 4 || p.puts[0] != `D {"A":1}` || p.puts[1] != `D:1 {"A":1}` || p.puts[2] != `D {"A":2}` || p.puts[3] != `D:1 {"A":2}` {
		t.Fatalf("the saves interleaved: %v", p.puts)
	}
	for i := 1; i < len(p.spans); i++ {
		if d := p.spans[i][0].Sub(p.spans[i-1][1]); d < gap {
			t.Errorf("write %d started %v after the one before ended, want at least %v", i, d, gap)
		}
	}
	want := []Progress{{Waiting: true, Total: 2}, {Done: 0, Total: 2, Address: "D"}, {Done: 1, Total: 2, Address: "D:1"}, {Done: 2, Total: 2}}
	if fmt.Sprint(second) != fmt.Sprint(want) {
		t.Fatalf("progress %+v, want %+v", second, want)
	}

	// not a radio interface: the lock, but no gap
	p.puts, p.spans, p.slow = nil, nil, 0
	if _, err := s.Save(ctx, "VirtualDevices", "D", writes("3")); err != nil {
		t.Fatal(err)
	}
	if d := p.spans[1][0].Sub(p.spans[0][1]); d >= gap {
		t.Fatalf("a gap of %v off the radio", d)
	}

	// a save that cannot get the turn before its context ends writes nothing
	turn, _ := s.Pace.Acquire(ctx, "HmIP-RF", nil)
	short, cancel := context.WithTimeout(ctx, 30*time.Millisecond)
	defer cancel()
	p.puts = nil
	if _, err := s.Save(short, "HmIP-RF", "D", writes("4")); !errors.Is(err, context.DeadlineExceeded) || len(p.puts) != 0 {
		t.Fatalf("without the turn: %v %v", err, p.puts)
	}
	turn.Release()
}

func TestChannelIndex(t *testing.T) {
	two := 2
	for _, c := range []struct {
		d    description
		want int
	}{
		{description{Address: "A:3"}, 3},
		{description{Address: "A:12"}, 12},
		{description{Address: "A:x"}, -1},
		{description{Address: "A"}, -1},
		{description{Address: "A:9", Index: &two}, 2},
	} {
		if got := channelIndex(c.d); got != c.want {
			t.Errorf("%+v: %d, want %d", c.d, got, c.want)
		}
	}
}

func TestEachStopsAtTheFirstError(t *testing.T) {
	s := &Service{}
	var mu sync.Mutex
	n := 0
	err := s.each(context.Background(), 20, func(ctx context.Context, i int) error {
		mu.Lock()
		n++
		mu.Unlock()
		if i == 3 {
			return errors.New("three")
		}
		return nil
	})
	if err == nil || err.Error() != "three" || n == 0 {
		t.Fatalf("%v %d", err, n)
	}
}

func TestCheck(t *testing.T) {
	set := litesource.Paramset{
		"B":   desc(t, `{"TYPE":"BOOL","OPERATIONS":3}`),
		"RO":  desc(t, `{"TYPE":"BOOL","OPERATIONS":1}`),
		"S":   desc(t, `{"TYPE":"STRING","OPERATIONS":3}`),
		"E":   desc(t, `{"TYPE":"ENUM","OPERATIONS":3,"MIN":0,"MAX":2,"VALUE_LIST":["A","B","C"]}`),
		"EN":  desc(t, `{"TYPE":"ENUM","OPERATIONS":3,"MIN":"A","MAX":"C","VALUE_LIST":["A","B","C"]}`),
		"I":   desc(t, `{"TYPE":"INTEGER","OPERATIONS":3,"MIN":0,"MAX":10,"SPECIAL":[{"ID":"NOT_USED","VALUE":255}]}`),
		"F":   desc(t, `{"TYPE":"FLOAT","OPERATIONS":7,"MIN":0.1,"MAX":1.5}`),
		"ACT": desc(t, `{"TYPE":"ACTION","OPERATIONS":2}`),
		// LOGIC_COMBINATION as hmipserver describes it; 99 and "LOGIC_FOO" it would store (2.2.0)
		"LC": desc(t, `{"TYPE":"ENUM","OPERATIONS":7,"MIN":0,"MAX":16,"DEFAULT":1,"VALUE_LIST":["LOGIC_INACTIVE","LOGIC_OR","LOGIC_AND","LOGIC_XOR","LOGIC_NOR","LOGIC_NAND","LOGIC_ORINVERS","LOGIC_ANDINVERS","LOGIC_PLUS","LOGIC_MINUS","LOGIC_MUL","LOGIC_PLUSINVERS","LOGIC_MINUSINVERS","LOGIC_MULINVERS","LOGIC_INVERSPLUS","LOGIC_INVERSMINUS","LOGIC_INVERSMUL"]}`),
		// a list with a hole, MAX wider than the list, no bounds at all, a numeric enum without a list
		"HOLE": desc(t, `{"TYPE":"ENUM","OPERATIONS":3,"MIN":0,"MAX":5,"VALUE_LIST":["A","","C"]}`),
		"NONE": desc(t, `{"TYPE":"ENUM","OPERATIONS":3}`),
		"NUM":  desc(t, `{"TYPE":"ENUM","OPERATIONS":3,"MIN":1,"MAX":3}`),
		"SUB":  desc(t, `{"TYPE":"ENUM","OPERATIONS":3,"MIN":"B","MAX":"C","VALUE_LIST":["A","B","C","D"]}`),
		"X":    desc(t, `{"TYPE":"WEIRD","OPERATIONS":2}`),
	}
	long, _ := json.Marshal(strings.Repeat("x", MaxString+1))
	for _, c := range []struct {
		name, raw string
		want      any
		code      string
	}{
		{"B", `true`, true, ""},
		{"B", `1`, nil, "wrong-type"},
		{"ACT", `true`, true, ""},
		{"RO", `true`, nil, "not-writable"},
		{"NOPE", `1`, nil, "unknown-parameter"},
		{"S", `"hi"`, "hi", ""},
		{"S", `3`, nil, "wrong-type"},
		{"S", string(long), nil, "too-long"},
		{"E", `2`, 2, ""},
		{"E", `3`, nil, "out-of-range"},
		{"E", `1.5`, nil, "wrong-type"},
		{"E", `"B"`, "B", ""},
		{"E", `"Z"`, nil, "out-of-range"},
		{"EN", `2`, 2, ""},
		{"EN", `-1`, nil, "out-of-range"},
		{"LC", `16`, 16, ""},
		{"LC", `"LOGIC_OR"`, "LOGIC_OR", ""},
		{"LC", `99`, nil, "out-of-range"},
		{"LC", `17`, nil, "out-of-range"},
		{"LC", `"LOGIC_FOO"`, nil, "out-of-range"},
		{"LC", `true`, nil, "wrong-type"},
		{"HOLE", `2`, 2, ""},
		{"HOLE", `1`, nil, "out-of-range"},
		{"HOLE", `3`, nil, "out-of-range"},
		{"HOLE", `""`, nil, "out-of-range"},
		{"NONE", `0`, nil, "out-of-range"},
		{"NONE", `"A"`, nil, "out-of-range"},
		{"NUM", `3`, 3, ""},
		{"NUM", `0`, nil, "out-of-range"},
		{"SUB", `1`, 1, ""},
		{"SUB", `"C"`, "C", ""},
		{"SUB", `0`, nil, "out-of-range"},
		{"SUB", `"A"`, nil, "out-of-range"},
		{"SUB", `3`, nil, "out-of-range"},
		{"I", `10`, int64(10), ""},
		{"I", `255`, int64(255), ""},
		{"I", `11`, nil, "out-of-range"},
		{"I", `1.5`, nil, "wrong-type"},
		{"I", `"1"`, nil, "wrong-type"},
		{"F", `0.8`, litesource.Double(0.8), ""},
		{"F", `1.5000000001`, litesource.Double(1.5000000001), ""},
		{"F", `0.05`, nil, "out-of-range"},
		{"F", `2`, nil, "out-of-range"},
		{"X", `1`, nil, "not-writable"},
	} {
		got, p := Check(set, c.name, json.RawMessage(c.raw))
		code := ""
		if p != nil {
			code = p.Code
			if p.Param != c.name || p.Message == "" {
				t.Errorf("%s %s: problem %+v", c.name, c.raw, p)
			}
		}
		if code != c.code || fmt.Sprint(got) != fmt.Sprint(c.want) {
			t.Errorf("%s %s: %v %q, want %v %q", c.name, c.raw, got, code, c.want, c.code)
		}
	}
}

// newBlind adds an HmIP-BBL on firmware 1.6.2 - the seeded one is on 1.0.2, which has the run's
// datapoint but not the MASTER flag - as a copy of the seeded one's descriptions.
func newBlind(t *testing.T, s *Service, address string) {
	t.Helper()
	ctx := context.Background()
	var descs []any
	for i := -1; i <= 7; i++ {
		from := "00000000000004"
		if i >= 0 {
			from += fmt.Sprintf(":%d", i)
		}
		raw, err := s.C.Call(ctx, "HmIP-RF", "getDeviceDescription", from)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.ReplaceAll(string(raw), "00000000000004", address)
		var d map[string]any
		if err := json.Unmarshal([]byte(text), &d); err != nil {
			t.Fatal(err)
		}
		d["VERSION"] = 3
		if i < 0 {
			d["FIRMWARE"] = "1.6.2"
		}
		descs = append(descs, d)
	}
	if _, err := sim.Scenario(ctx, "addDevice", append([]any{"hmip"}, descs...)...); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = sim.Scenario(context.Background(), "removeDevice", "hmip", address) })
}

func TestCalibration(t *testing.T) {
	s, fs := system(t)
	ctx := context.Background()
	// the seeded one has the datapoint but not the flag: no run offered
	d, err := s.Read(ctx, "HmIP-RF", "00000000000004")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range d.Paramsets {
		if e.Calibration {
			t.Fatalf("offered on the old firmware: %s", e.Address)
		}
	}
	newBlind(t, s, "00000000000044")
	d, err = s.Read(ctx, "HmIP-RF", "00000000000044")
	if err != nil {
		t.Fatal(err)
	}
	var marked []string
	for _, e := range d.Paramsets {
		if e.Calibration {
			marked = append(marked, e.Address)
		}
	}
	if strings.Join(marked, " ") != "00000000000044:3" {
		t.Fatalf("calibration offered on %v", marked)
	}
	// the result as the process has it: unknown or false at first, then what the device reports
	if _, err := s.CalibrationResult(ctx, "HmIP-RF", "00000000000044", 3); err != nil {
		t.Fatal(err)
	}
	if _, err := sim.Scenario(ctx, "setValue", "hmip", "00000000000044:3", CalibrationResultParam, true); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = sim.Scenario(ctx, "setValue", "hmip", "00000000000044:3", CalibrationResultParam, false)
	}()
	if v, err := s.CalibrationResult(ctx, "HmIP-RF", "00000000000044", 3); err != nil || v == nil || !*v {
		t.Fatalf("result %v %v", v, err)
	}
	before := len(fs.Calls())
	if err := s.Calibrate(ctx, "HmIP-RF", "00000000000044", 3, "START"); err != nil {
		t.Fatal(err)
	}
	if calls := fs.Calls()[before:]; calls[len(calls)-1] != "HmIP-RF setValue" {
		t.Fatalf("no setValue: %v", fs.Calls()[before:])
	}
	// only START and STOP, only the channel with the run, only the device's own channel
	var inv *InvalidError
	if err := s.Calibrate(ctx, "HmIP-RF", "00000000000044", 3, "UP"); !errors.As(err, &inv) {
		t.Fatalf("UP %v", err)
	}
	for _, c := range []struct {
		address string
		index   int
	}{{"00000000000044", 1}, {"00000000000044", 99}, {"00000000000044:3", 0}} {
		if err := s.Calibrate(ctx, "HmIP-RF", c.address, c.index, "STOP"); !errors.Is(err, ErrUnknown) {
			t.Errorf("%s %d: %v", c.address, c.index, err)
		}
		if _, err := s.CalibrationResult(ctx, "HmIP-RF", c.address, c.index); !errors.Is(err, ErrUnknown) {
			t.Errorf("%s %d: %v", c.address, c.index, err)
		}
	}
}
