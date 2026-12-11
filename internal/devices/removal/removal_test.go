package removal

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/model"
	"github.com/openccu-lite/lite-addon-logic/internal/pace"
)

// calls is a Caller that answers per method and records every call.
type calls struct {
	log     []string
	answers map[string]string
	errs    map[string]error
}

func (c *calls) Call(_ context.Context, iface, method string, params ...any) (json.RawMessage, error) {
	parts := []string{iface, method}
	for _, p := range params {
		b, _ := json.Marshal(p)
		parts = append(parts, string(b))
	}
	c.log = append(c.log, strings.Join(parts, " "))
	if err := c.errs[method]; err != nil {
		return nil, err
	}
	key := method
	if len(params) > 0 {
		if s, ok := params[0].(string); ok {
			if _, ok := c.answers[method+" "+s]; ok {
				key = method + " " + s
			}
			if _, ok := c.errs[method+" "+s]; ok {
				key = method + " " + s
			}
		}
	}
	if err := c.errs[key]; err != nil {
		return nil, err
	}
	a, ok := c.answers[key]
	if !ok {
		a = `""`
	}
	return json.RawMessage(a), nil
}

// devices is the model's part the service uses.
type devices struct {
	targets  map[string]model.Target
	deferred map[string]bool
}

func (d *devices) Target(id string) (model.Target, bool) {
	t, ok := d.targets[id]
	return t, ok
}
func (d *devices) SetDeferred(id string, on bool) bool {
	if _, ok := d.targets[id]; !ok {
		return false
	}
	d.deferred[id] = on
	return true
}

func fixture() (*calls, *devices) {
	c := &calls{answers: map[string]string{}, errs: map[string]error{}}
	d := &devices{deferred: map[string]bool{}, targets: map[string]model.Target{
		"BidCos-RF/NEW":          {Interface: "BidCos-RF", Address: "NEW", Type: "HM-LC-Sw1-Pl", Channels: []string{"NEW:0", "NEW:1"}},
		"HmIP-RF/IP1":            {Interface: "HmIP-RF", Address: "IP1", Channels: []string{"IP1:0", "IP1:1"}},
		"VirtualDevices/INT0001": {Interface: "VirtualDevices", Address: "INT0001", Group: true},
		"CUxD/CUX01":             {Interface: "CUxD", Address: "CUX01", Foreign: true},
	}}
	return c, d
}

func TestImpact(t *testing.T) {
	c, d := fixture()
	c.answers["getLinks NEW:1"] = `[{"SENDER":"NEW:1","RECEIVER":"OTHER:2","NAME":"Flur"},{"SENDER":"NEW:1","RECEIVER":"NEW:1"},{"SENDER":"A:1","RECEIVER":"NEW:1"}]`
	c.answers["getLinks NEW:0"] = `[{"SENDER":"NEW:1","RECEIVER":"OTHER:2","NAME":"Flur"}]`
	s := &Service{C: c, D: d, Pace: &pace.Pacer{Gap: -1}}
	im, err := s.Impact(context.Background(), "BidCos-RF/NEW")
	if err != nil {
		t.Fatal(err)
	}
	if im.Options != (Options{Reset: true, Remove: true, Replace: true}) {
		t.Fatalf("%+v", im)
	}
	b, _ := json.Marshal(im.Links)
	if string(b) != `[{"sender":"A:1","receiver":"NEW:1"},{"sender":"NEW:1","receiver":"NEW:1","internal":true},{"sender":"NEW:1","receiver":"OTHER:2","name":"Flur"}]` {
		t.Fatal(string(b))
	}
	// HmIP resets always and has no exchange
	im, _ = s.Impact(context.Background(), "HmIP-RF/IP1")
	if im.Options != (Options{Reset: true}) || len(im.Links) != 0 {
		t.Fatalf("%+v", im)
	}
	// links that cannot be read are said, the rest stands
	c.errs["getLinks"] = errors.New("rfd down")
	im, err = s.Impact(context.Background(), "BidCos-RF/NEW")
	if err != nil || im.LinksError != "rfd down" || len(im.Links) != 0 {
		t.Fatalf("%+v %v", im, err)
	}
	delete(c.errs, "getLinks")
	c.answers["getLinks NEW:0"] = `[{`
	if im, _ = s.Impact(context.Background(), "BidCos-RF/NEW"); im.LinksError == "" {
		t.Fatal("a broken answer")
	}
	for id, want := range map[string]error{"BidCos-RF/NOPE": ErrUnknown, "VirtualDevices/INT0001": ErrNotHere, "CUxD/CUX01": ErrNotHere} {
		if _, err := s.Impact(context.Background(), id); !errors.Is(err, want) {
			t.Errorf("%s: %v", id, err)
		}
	}
}

func TestValid(t *testing.T) {
	for _, c := range []struct {
		iface string
		flags int
		ok    bool
	}{
		{"BidCos-RF", 0, true}, {"BidCos-RF", 1, true}, {"BidCos-RF", 4, true}, {"BidCos-RF", 5, true},
		{"BidCos-RF", 2, true}, {"BidCos-RF", 3, true}, {"BidCos-RF", 6, false}, {"BidCos-RF", 8, false},
		{"HmIP-RF", 0, false}, {"HmIP-RF", 1, true}, {"HmIP-RF", 5, true}, {"HmIP-RF", 4, false}, {"HmIP-RF", 3, true},
		{"BidCos-Wired", 0, true},
	} {
		if got := Valid(c.iface, c.flags); got != c.ok {
			t.Errorf("%s %d: %v", c.iface, c.flags, got)
		}
	}
}

func TestDelete(t *testing.T) {
	c, d := fixture()
	s := &Service{C: c, D: d, Pace: &pace.Pacer{Gap: -1}}
	ctx := context.Background()
	if deferred, err := s.Delete(ctx, "BidCos-RF/NEW", 1); err != nil || deferred {
		t.Fatal(deferred, err)
	}
	if deferred, err := s.Delete(ctx, "BidCos-RF/NEW", 5); err != nil || !deferred || !d.deferred["BidCos-RF/NEW"] {
		t.Fatal(deferred, err)
	}
	if err := s.Abort(ctx, "BidCos-RF/NEW"); err != nil || d.deferred["BidCos-RF/NEW"] {
		t.Fatal(err)
	}
	if got := strings.Join(c.log, "|"); got != `BidCos-RF deleteDevice "NEW" 1|BidCos-RF deleteDevice "NEW" 5|BidCos-RF abortDeleteDevice "NEW"` {
		t.Fatal(got)
	}
	if _, err := s.Delete(ctx, "HmIP-RF/IP1", 0); !errors.Is(err, ErrFlags) {
		t.Fatal(err)
	}
	if _, err := s.Delete(ctx, "VirtualDevices/INT0001", 1); !errors.Is(err, ErrNotHere) {
		t.Fatal(err)
	}
	if err := s.Abort(ctx, "BidCos-RF/NOPE"); !errors.Is(err, ErrUnknown) {
		t.Fatal(err)
	}
	// the process's answers: an unknown device, a refusal, lite-rpc's own error
	c.errs["deleteDevice"] = &litesource.RPCError{Code: -2, Message: "Unknown instance"}
	if _, err := s.Delete(ctx, "BidCos-RF/NEW", 1); !errors.Is(err, ErrUnknown) {
		t.Fatal(err)
	}
	c.errs["deleteDevice"] = &litesource.RPCError{Code: -1, Message: "Generic error"}
	var f *Failed
	if _, err := s.Delete(ctx, "BidCos-RF/NEW", 1); !errors.As(err, &f) || f.Message != "Generic error" || !strings.Contains(err.Error(), "(-1)") {
		t.Fatal(err)
	}
	c.errs["deleteDevice"] = &litesource.RPCError{Code: -32000, Message: "the interface process does not answer"}
	if _, err := s.Delete(ctx, "BidCos-RF/NEW", 1); errors.As(err, &f) {
		t.Fatal("lite-rpc's error is no refusal")
	}
	c.errs["deleteDevice"] = errors.New("connection refused")
	if _, err := s.Delete(ctx, "BidCos-RF/NEW", 1); err == nil || err.Error() != "connection refused" {
		t.Fatal(err)
	}
	c.errs["abortDeleteDevice"] = &litesource.RPCError{Code: -1, Message: "no"}
	if err := s.Abort(ctx, "BidCos-RF/NEW"); !errors.As(err, &f) {
		t.Fatal(err)
	}
}

func TestReplace(t *testing.T) {
	c, d := fixture()
	s := &Service{C: c, D: d, Pace: &pace.Pacer{Gap: -1}}
	ctx := context.Background()
	c.answers["listReplaceableDevices"] = `[{"ADDRESS":"OLD2"},{"ADDRESS":"OLD1"},{"ADDRESS":"OLD1:1","PARENT":"OLD1"},{"ADDRESS":""}]`
	ids, err := s.Replaceable(ctx, "BidCos-RF/NEW")
	if err != nil || strings.Join(ids, ",") != "BidCos-RF/OLD1,BidCos-RF/OLD2" {
		t.Fatal(ids, err)
	}
	if err := s.Replace(ctx, "BidCos-RF/NEW", "BidCos-RF/OLD1"); err != nil {
		t.Fatal(err)
	}
	if last := c.log[len(c.log)-1]; last != `BidCos-RF replaceDevice "OLD1" "NEW"` {
		t.Fatal(last)
	}
	if err := s.Replace(ctx, "BidCos-RF/NEW", "BidCos-RF/OTHER"); !errors.Is(err, ErrNotReplaceable) {
		t.Fatal(err)
	}
	// HmIP has no exchange; hmipserver's empty answer is none
	if ids, err := s.Replaceable(ctx, "HmIP-RF/IP1"); err != nil || len(ids) != 0 {
		t.Fatal(ids, err)
	}
	c.answers["listReplaceableDevices"] = `""`
	if ids, err := s.Replaceable(ctx, "BidCos-RF/NEW"); err != nil || len(ids) != 0 {
		t.Fatal(ids, err)
	}
	c.answers["listReplaceableDevices"] = `[{`
	if _, err := s.Replaceable(ctx, "BidCos-RF/NEW"); err == nil {
		t.Fatal("a broken answer")
	}
	if err := s.Replace(ctx, "BidCos-RF/NEW", "BidCos-RF/OLD1"); err == nil {
		t.Fatal("a broken answer")
	}
	c.answers["listReplaceableDevices"] = `[{"ADDRESS":"OLD1"}]`
	c.errs["replaceDevice"] = &litesource.RPCError{Code: -1, Message: "no"}
	var f *Failed
	if err := s.Replace(ctx, "BidCos-RF/NEW", "BidCos-RF/OLD1"); !errors.As(err, &f) {
		t.Fatal(err)
	}
	c.errs["listReplaceableDevices"] = &litesource.RPCError{Code: -2, Message: "Unknown instance"}
	if _, err := s.Replaceable(ctx, "BidCos-RF/NEW"); !errors.Is(err, ErrUnknown) {
		t.Fatal(err)
	}
	if _, err := s.Replaceable(ctx, "CUxD/CUX01"); !errors.Is(err, ErrNotHere) {
		t.Fatal(err)
	}
	if err := s.Replace(ctx, "CUxD/CUX01", "x"); !errors.Is(err, ErrNotHere) {
		t.Fatal(err)
	}
}

// TestWritesTakeTheTurn: a delete, its cancel and an exchange wait for the interface's write turn,
// so they never slip between the paramsets of a settings save.
func TestWritesTakeTheTurn(t *testing.T) {
	c, d := fixture()
	c.answers["listReplaceableDevices"] = `[{"ADDRESS":"OLD1"}]`
	s := &Service{C: c, D: d, Pace: &pace.Pacer{}}
	ctx := context.Background()
	turn, _ := s.Pace.Acquire(ctx, "BidCos-RF", nil)
	short, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	if _, err := s.Delete(short, "BidCos-RF/NEW", 1); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if err := s.Abort(short, "BidCos-RF/NEW"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if err := s.Replace(short, "BidCos-RF/NEW", "BidCos-RF/OLD1"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	for _, l := range c.log {
		if !strings.Contains(l, "listReplaceableDevices") {
			t.Fatalf("written without the turn: %v", c.log)
		}
	}
	turn.Release()
	if _, err := s.Delete(ctx, "BidCos-RF/NEW", 1); err != nil {
		t.Fatal(err)
	}
}

func TestUnknownInstance(t *testing.T) {
	c, d := fixture()
	s := &Service{C: c, D: d}
	c.errs["deleteDevice"] = &litesource.RPCError{Code: -2, Message: "Unknown instance"}
	if _, err := s.Delete(context.Background(), "BidCos-RF/NEW", 1); !errors.Is(err, ErrUnknown) {
		t.Fatal(err)
	}
}
