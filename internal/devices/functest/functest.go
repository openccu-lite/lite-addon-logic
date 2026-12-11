// Package functest is the Posteingang's optional Funktionstest (decision D-14): an actuator is
// switched and switched back - a switch channel's STATE, a dimmer channel's LEVEL - and the test
// passes when the device reports the new value; a device without such a channel (a sensor, a
// remote, a blind actuator, which the test does not move) passes when it sends any message of
// its own, so the user operates it while the page waits.
package functest

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/model"
	"github.com/openccu-lite/lite-addon-logic/internal/pace"
)

// Caller sends a lite-rpc call to an interface process (litesource.Client).
type Caller interface {
	Call(ctx context.Context, iface, method string, params ...any) (json.RawMessage, error)
}

// Watcher hands on the live events that match (model.Model).
type Watcher interface {
	Watch(match func(litesource.Event) bool) (<-chan litesource.Event, func())
}

// Result is a test's outcome: the kind of test and "ok" or "no-answer".
type Result struct {
	Kind   string `json:"kind"`
	Result string `json:"result"`
}

// ErrNoTest is a device that offers no test (a group, a device without channels to watch).
var ErrNoTest = errors.New("the device offers no function test")

// Tester runs function tests.
type Tester struct {
	C Caller
	W Watcher
	// Answer is how long an actuator has to report its new value (10 s); Wait how long a sensor
	// is waited for (60 s); Back the pause before an actuator is switched back (1.5 s).
	Answer, Wait, Back time.Duration
	// Pace takes the interface's write turn for each switching; nil is the process's shared pacer.
	Pace *pace.Pacer
}

func (t *Tester) dur(d, def time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return def
}

// Run tests one device.
func (t *Tester) Run(ctx context.Context, tg model.Target) (Result, error) {
	if tg.Group || tg.Foreign {
		return Result{}, ErrNoTest
	}
	kind, channel, dp := model.TestOf(tg.Channels, tg.Kinds)
	switch kind {
	case "switch", "dimmer":
		return t.actuator(ctx, tg.Interface, kind, channel, dp)
	case "sensor":
		return t.sensor(ctx, tg)
	}
	return Result{}, ErrNoTest
}

func (t *Tester) actuator(ctx context.Context, iface, kind, channel, dp string) (Result, error) {
	raw, err := t.C.Call(ctx, iface, "getValue", channel, dp)
	if err != nil {
		return Result{}, err
	}
	var cur, next any
	if kind == "switch" {
		var on bool
		_ = json.Unmarshal(raw, &on)
		cur, next = on, !on
	} else {
		var level float64
		_ = json.Unmarshal(raw, &level)
		target := 1.0
		if level > 0 {
			target = 0
		}
		cur, next = litesource.Double(level), litesource.Double(target)
	}
	events, stop := t.W.Watch(func(e litesource.Event) bool {
		return e.Interface == iface && e.Address == channel && e.Key == dp
	})
	defer stop()
	if err := t.Pace.Do(ctx, iface, func() error {
		_, err := t.C.Call(ctx, iface, "setValue", channel, dp, next)
		return err
	}); err != nil {
		return Result{}, err
	}
	res := Result{Kind: kind, Result: "no-answer"}
	timeout := time.NewTimer(t.dur(t.Answer, 10*time.Second))
	defer timeout.Stop()
wait:
	for {
		select {
		case <-ctx.Done():
			break wait
		case <-timeout.C:
			break wait
		case e := <-events:
			if same(e.Value, next) {
				res.Result = "ok"
				break wait
			}
		}
	}
	// back to what it was, also when the device did not answer (it may have switched anyway)
	select {
	case <-ctx.Done():
	case <-time.After(t.dur(t.Back, 1500*time.Millisecond)):
	}
	back, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	_ = t.Pace.Do(back, iface, func() error {
		_, err := t.C.Call(back, iface, "setValue", channel, dp, cur)
		return err
	})
	return res, ctx.Err()
}

// same compares an event's value with what was set.
func same(v json.RawMessage, want any) bool {
	switch w := want.(type) {
	case bool:
		var b bool
		return json.Unmarshal(v, &b) == nil && b == w
	case litesource.Double:
		var f float64
		return json.Unmarshal(v, &f) == nil && math.Abs(f-float64(w)) < 0.005
	}
	return false
}

func (t *Tester) sensor(ctx context.Context, tg model.Target) (Result, error) {
	prefix := tg.Address + ":"
	events, stop := t.W.Watch(func(e litesource.Event) bool {
		return e.Interface == tg.Interface && strings.HasPrefix(e.Address, prefix) && !strings.HasSuffix(e.Address, ":0")
	})
	defer stop()
	timeout := time.NewTimer(t.dur(t.Wait, 60*time.Second))
	defer timeout.Stop()
	select {
	case <-ctx.Done():
		return Result{Kind: "sensor", Result: "no-answer"}, ctx.Err()
	case <-timeout.C:
		return Result{Kind: "sensor", Result: "no-answer"}, nil
	case <-events:
		return Result{Kind: "sensor", Result: "ok"}, nil
	}
}

// Targets answers a device by its key (model.Model).
type Targets interface {
	Target(id string) (model.Target, bool)
}

// ErrUnknown is a device the model does not have.
var ErrUnknown = errors.New("unknown device")

// Bound is a Tester with the model it finds the devices in.
type Bound struct {
	*Tester
	D Targets
}

// Test runs the function test of a device by its key.
func (b Bound) Test(ctx context.Context, id string) (Result, error) {
	t, ok := b.D.Target(id)
	if !ok {
		return Result{}, ErrUnknown
	}
	return b.Run(ctx, t)
}
