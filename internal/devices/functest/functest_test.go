package functest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/model"
	"github.com/openccu-lite/lite-addon-logic/internal/pace"
)

// device plays an interface process: getValue answers the value, setValue sets it and, unless
// silent, reports it as an event to the watchers.
type device struct {
	mu      sync.Mutex
	value   any
	silent  bool
	fail    string // a method that fails
	calls   []string
	watches []func(litesource.Event) bool
	out     []chan litesource.Event
}

func (d *device) Call(_ context.Context, iface, method string, params ...any) (json.RawMessage, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.calls = append(d.calls, fmt.Sprint(method, params))
	if method == d.fail {
		return nil, errors.New("rpc failed")
	}
	switch method {
	case "getValue":
		return json.Marshal(d.value)
	case "setValue":
		v := params[2]
		if dbl, ok := v.(litesource.Double); ok {
			v = float64(dbl)
		}
		d.value = v
		if !d.silent {
			raw, _ := json.Marshal(v)
			d.send(litesource.Event{Interface: iface, Address: params[0].(string), Key: params[1].(string), Value: raw})
		}
	}
	return json.RawMessage("null"), nil
}

func (d *device) send(e litesource.Event) {
	for i, m := range d.watches {
		if m(e) {
			select {
			case d.out[i] <- e:
			default:
			}
		}
	}
}

func (d *device) Watch(match func(litesource.Event) bool) (<-chan litesource.Event, func()) {
	d.mu.Lock()
	defer d.mu.Unlock()
	ch := make(chan litesource.Event, 4)
	d.watches = append(d.watches, match)
	d.out = append(d.out, ch)
	return ch, func() {}
}

func vis(types ...string) (chans []string, kinds map[string]model.Kind) {
	kinds = map[string]model.Kind{}
	for i, t := range append([]string{"MAINTENANCE"}, types...) {
		a := fmt.Sprintf("D:%d", i)
		chans = append(chans, a)
		kinds[a] = model.Kind{Type: t, Visible: true}
	}
	return chans, kinds
}

func tg(types ...string) model.Target {
	c, k := vis(types...)
	return model.Target{Interface: "HmIP-RF", Address: "D", Channels: c, Kinds: k}
}

func fast(d *device) *Tester {
	return &Tester{C: d, W: d, Answer: 200 * time.Millisecond, Wait: 200 * time.Millisecond, Back: time.Millisecond, Pace: &pace.Pacer{Gap: -1}}
}

func TestActuators(t *testing.T) {
	ctx := context.Background()
	d := &device{value: false}
	res, err := fast(d).Run(ctx, tg("KEY_TRANSCEIVER", "SWITCH_VIRTUAL_RECEIVER"))
	if err != nil || res != (Result{Kind: "switch", Result: "ok"}) || d.value != false {
		t.Fatalf("switch: %+v %v %v %v", res, err, d.value, d.calls)
	}
	if fmt.Sprint(d.calls) != "[getValue[D:2 STATE] setValue[D:2 STATE true] setValue[D:2 STATE false]]" {
		t.Fatalf("calls %v", d.calls)
	}
	d = &device{value: 0.4}
	if res, err := fast(d).Run(ctx, tg("DIMMER_VIRTUAL_RECEIVER")); err != nil || res.Result != "ok" || res.Kind != "dimmer" || d.value != 0.4 {
		t.Fatalf("dimmer: %+v %v %v", res, err, d.calls)
	}
	if fmt.Sprint(d.calls[1]) != "setValue[D:1 LEVEL 0]" {
		t.Fatalf("a lit dimmer goes off: %v", d.calls)
	}
	d = &device{value: 0.0}
	if res, _ := fast(d).Run(ctx, tg("DIMMER")); res.Result != "ok" || fmt.Sprint(d.calls[1]) != "setValue[D:1 LEVEL 1]" {
		t.Fatalf("a dark dimmer goes on: %+v %v", res, d.calls)
	}
	// a device that does not report: no answer, and it is switched back all the same
	d = &device{value: true, silent: true}
	if res, err := fast(d).Run(ctx, tg("SWITCH")); err != nil || res.Result != "no-answer" || len(d.calls) != 3 {
		t.Fatalf("silent: %+v %v %v", res, err, d.calls)
	}
	// a report of another value is not the answer
	d = &device{value: false, silent: true}
	tt := fast(d)
	go func() {
		time.Sleep(20 * time.Millisecond)
		d.mu.Lock()
		d.send(litesource.Event{Interface: "HmIP-RF", Address: "D:1", Key: "STATE", Value: json.RawMessage("false")})
		d.mu.Unlock()
	}()
	if res, _ := tt.Run(ctx, tg("SWITCH")); res.Result != "no-answer" {
		t.Fatalf("another value: %+v", res)
	}
	for _, m := range []string{"getValue", "setValue"} {
		d = &device{value: false, fail: m}
		if _, err := fast(d).Run(ctx, tg("SWITCH")); err == nil {
			t.Fatalf("%s fails: no error", m)
		}
	}
	// the page goes away while it waits
	d = &device{value: false, silent: true}
	c, cancel := context.WithCancel(ctx)
	go func() { time.Sleep(20 * time.Millisecond); cancel() }()
	if res, err := (&Tester{C: d, W: d}).Run(c, tg("SWITCH")); !errors.Is(err, context.Canceled) || res.Result != "no-answer" || len(d.calls) != 3 {
		t.Fatalf("cancelled: %+v %v %v", res, err, d.calls)
	}
}

func TestSensor(t *testing.T) {
	ctx := context.Background()
	d := &device{}
	go func() {
		time.Sleep(20 * time.Millisecond)
		d.mu.Lock()
		d.send(litesource.Event{Interface: "HmIP-RF", Address: "D:0", Key: "UNREACH"})
		d.send(litesource.Event{Interface: "HmIP-RF", Address: "D:1", Key: "PRESS_SHORT"})
		d.mu.Unlock()
	}()
	if res, err := fast(d).Run(ctx, tg("KEY_TRANSCEIVER")); err != nil || res != (Result{Kind: "sensor", Result: "ok"}) {
		t.Fatalf("pressed: %+v %v", res, err)
	}
	if res, err := fast(&device{}).Run(ctx, tg("KEY_TRANSCEIVER")); err != nil || res.Result != "no-answer" {
		t.Fatalf("nobody pressed: %+v %v", res, err)
	}
	c, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := fast(&device{}).Run(c, tg("KEY_TRANSCEIVER")); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled: %v", err)
	}
}

func TestNoTest(t *testing.T) {
	ctx := context.Background()
	for _, x := range []model.Target{func() model.Target { g := tg("SWITCH"); g.Group = true; return g }(), func() model.Target { g := tg("SWITCH"); g.Foreign = true; return g }(), tg()} {
		if _, err := fast(&device{}).Run(ctx, x); !errors.Is(err, ErrNoTest) {
			t.Errorf("%+v: %v", x, err)
		}
	}
	b := Bound{Tester: fast(&device{value: false}), D: targets{"HmIP-RF/D": tg("SWITCH")}}
	if res, err := b.Test(ctx, "HmIP-RF/D"); err != nil || res.Result != "ok" {
		t.Fatalf("bound: %+v %v", res, err)
	}
	if _, err := b.Test(ctx, "HmIP-RF/X"); !errors.Is(err, ErrUnknown) {
		t.Fatalf("unknown: %v", err)
	}
	if same(json.RawMessage(`"x"`), "x") {
		t.Fatal("a string is never the answer")
	}
	if (&Tester{}).dur(0, time.Second) != time.Second {
		t.Fatal("default")
	}
}

type targets map[string]model.Target

func (m targets) Target(id string) (model.Target, bool) {
	t, ok := m[id]
	return t, ok
}
