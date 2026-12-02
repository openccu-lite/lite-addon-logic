package system

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-logic/internal/model"
)

type statusSource struct {
	mu      sync.Mutex
	ifs     []litesource.Interface
	err     error
	answers map[string]string // "iface method" -> the result as JSON; missing: the call fails
	// missing is the error of a call without an answer (nil: an unknown method, -32601)
	missing error
	asked   []string
}

func (s *statusSource) Interfaces(context.Context) ([]litesource.Interface, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ifs, s.err
}

func (s *statusSource) Call(_ context.Context, iface, method string, _ ...any) (json.RawMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked = append(s.asked, iface+" "+method)
	a, ok := s.answers[iface+" "+method]
	if !ok {
		if s.missing != nil {
			return nil, s.missing
		}
		return nil, &litesource.RPCError{Code: -32601, Message: method + ": unknown method"}
	}
	return json.RawMessage(a), nil
}

func (s *statusSource) set(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f()
}

type statusSink struct {
	mu  sync.Mutex
	got map[string]float64
}

func (s *statusSink) SetSystemValue(key string, value float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.got[key] = value
}

func (s *statusSink) values() map[string]float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]float64{}
	for k, v := range s.got {
		out[k] = v
	}
	return out
}

// The number of service messages is the sum over the interface processes that answer, the
// duty cycle the highest a connected radio module reports - as the processes of a real system
// answered (BidCos-RF: an empty string for no message; Logic: its own). VirtualDevices is never
// asked (B-17).
func TestStatusRead(t *testing.T) {
	src := &statusSource{
		ifs: []litesource.Interface{{Name: "BidCos-RF", Running: true}, {Name: "HmIP-RF", Running: true}, {Name: "VirtualDevices", Running: true}, {Name: "Logic", Running: true}, {Name: "BidCos-Wired", Running: false}},
		answers: map[string]string{
			"BidCos-RF getServiceMessages":    `""`,
			"BidCos-RF listBidcosInterfaces":  `[{"ADDRESS":"OEQ0000001","CONNECTED":true,"DEFAULT":true,"DUTY_CYCLE":0,"TYPE":"CCU2"}]`,
			"HmIP-RF getServiceMessages":      `[["000A:0","UNREACH",true],["000B:0","LOW_BAT",true]]`,
			"HmIP-RF listBidcosInterfaces":    `[{"ADDRESS":"3014F7","CONNECTED":true,"DEFAULT":true,"DUTY_CYCLE":12.5},{"ADDRESS":"gateway","CONNECTED":false,"DUTY_CYCLE":80},{"ADDRESS":"old"}]`,
			"Logic getServiceMessages":        `[["never","asked",true]]`,
			"BidCos-Wired getServiceMessages": `[["not","running",true]]`,
		},
	}
	s := &Status{Lite: src, Own: "Logic"}
	r, err := s.Read(context.Background())
	if err != nil || r != (Reading{Messages: 2, MessagesOK: true, DutyCycle: 12.5, DutyCycleOK: true}) {
		t.Fatalf("read: %+v %v", r, err)
	}
	want := []string{"BidCos-RF getServiceMessages", "BidCos-RF listBidcosInterfaces", "HmIP-RF getServiceMessages", "HmIP-RF listBidcosInterfaces"}
	if !reflect.DeepEqual(src.asked, want) {
		t.Errorf("asked: %v", src.asked)
	}
	// a wired-only system: messages, and no radio module to have a duty cycle
	src.set(func() {
		src.ifs = []litesource.Interface{{Name: "BidCos-Wired", Running: true}}
		src.answers = map[string]string{"BidCos-Wired getServiceMessages": `[]`}
	})
	if r, err := s.Read(context.Background()); err != nil || r != (Reading{MessagesOK: true}) {
		t.Errorf("wired only: %+v %v", r, err)
	}
	// nothing answers: nothing is known
	src.set(func() { src.answers = nil })
	if r, err := s.Read(context.Background()); err != nil || r != (Reading{}) {
		t.Errorf("no answer: %+v %v", r, err)
	}
	src.set(func() { src.err = errors.New("down") })
	if _, err := s.Read(context.Background()); err == nil {
		t.Error("the system is down: no error")
	}
}

// Run tells the engine what it read, again and again; a value nobody answered for is not told,
// and a system that does not answer is logged once when it begins and once when it is back.
func TestStatusRun(t *testing.T) {
	src := &statusSource{err: errors.New("down"), ifs: []litesource.Interface{{Name: "HmIP-RF", Running: true}},
		answers: map[string]string{"HmIP-RF getServiceMessages": `[["000A:0","UNREACH",true]]`},
		missing: &litesource.RPCError{Code: -32000, Message: "the interface process does not answer: HmIP-RF: context deadline exceeded"}}
	sink := &statusSink{got: map[string]float64{}}
	var logs []string
	var logMu sync.Mutex
	logged := func() []string {
		logMu.Lock()
		defer logMu.Unlock()
		return append([]string(nil), logs...)
	}
	s := &Status{Lite: src, Sink: sink, Own: "Logic", Every: 2 * time.Millisecond, Log: func(format string, _ ...any) {
		logMu.Lock()
		logs = append(logs, format)
		logMu.Unlock()
	}}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	eventually(t, "the failure is logged", func() bool { return len(logged()) == 1 })
	time.Sleep(10 * time.Millisecond) // more failed rounds: still one line, nothing told
	if len(logged()) != 1 || len(sink.values()) != 0 {
		t.Fatalf("while the system is down: %v %v", logged(), sink.values())
	}
	src.set(func() { src.err = nil })
	eventually(t, "the messages are told", func() bool {
		return reflect.DeepEqual(sink.values(), map[string]float64{model.SystemServiceMessages: 1})
	})
	if l := logged(); len(l) != 2 || l[1] != "the service messages and the duty cycle are read again" {
		t.Errorf("logs: %v", l)
	}
	src.set(func() {
		src.answers["HmIP-RF listBidcosInterfaces"] = `[{"DUTY_CYCLE":37,"CONNECTED":true}]`
		src.answers["HmIP-RF getServiceMessages"] = `[]`
	})
	eventually(t, "the duty cycle is told", func() bool {
		return reflect.DeepEqual(sink.values(), map[string]float64{model.SystemServiceMessages: 0, model.SystemDutyCycle: 37})
	})
	cancel()
	<-done

	// the default pace is a minute: one reading, then it waits; without a log nothing is said
	sink = &statusSink{got: map[string]float64{}}
	quiet := &Status{Lite: &statusSource{err: errors.New("down")}, Sink: sink}
	ctx, cancel = context.WithCancel(context.Background())
	done = make(chan struct{})
	go func() { quiet.Run(ctx); close(done) }()
	time.Sleep(5 * time.Millisecond)
	cancel()
	<-done
	if len(sink.values()) != 0 {
		t.Errorf("told without an answer: %v", sink.values())
	}
}

// A method an interface does not know is asked once and then left alone (B-17): until the
// interface was seen down or gone, or the time to forget has passed. A process that does not
// answer is asked again every time; hmipserver's empty answer counts as "does not know".
func TestStatusUnknownMethods(t *testing.T) {
	src := &statusSource{
		ifs: []litesource.Interface{{Name: "BidCos-Wired", Running: true}, {Name: "HmIP-RF", Running: true}, {Name: "Down", Running: true}, {Name: "Groups", Running: true}},
		answers: map[string]string{
			"BidCos-Wired getServiceMessages": `[["JEQ1:0","UNREACH",true]]`,
			"HmIP-RF getServiceMessages":      `[]`,
			"HmIP-RF listBidcosInterfaces":    `[{"CONNECTED":true,"DUTY_CYCLE":3}]`,
		},
	}
	errs := map[string]error{
		"BidCos-Wired listBidcosInterfaces": &litesource.RPCError{Code: -1, Message: "Failure"},
		"Down getServiceMessages":           &litesource.RPCError{Code: -32000, Message: "the interface process does not answer: Down: connection refused"},
		"Down listBidcosInterfaces":         &litesource.HTTPError{Status: 503},
		"Groups getServiceMessages":         &litesource.RPCError{Code: -32000, Message: "the interface process does not answer: Groups: undecodable answer: EOF"},
		"Groups listBidcosInterfaces":       &litesource.RPCError{Code: -32601, Message: "not permitted"},
	}
	lite := &erroringSource{statusSource: src, errs: errs}
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	var logs []string
	s := &Status{Lite: lite, Own: "Logic", Now: func() time.Time { return now }, Log: func(format string, args ...any) {
		logs = append(logs, format)
	}}
	read := func(what string, want Reading, asked ...string) {
		t.Helper()
		src.set(func() { src.asked = nil })
		r, err := s.Read(context.Background())
		if err != nil || r != want {
			t.Errorf("%s: %+v %v", what, r, err)
		}
		src.mu.Lock()
		got := append([]string{}, src.asked...)
		src.mu.Unlock()
		if !reflect.DeepEqual(got, asked) && !(len(got) == 0 && len(asked) == 0) {
			t.Errorf("%s: asked %v, want %v", what, got, asked)
		}
	}
	all := Reading{Messages: 1, MessagesOK: true, DutyCycle: 3, DutyCycleOK: true}
	read("the first round", all, "BidCos-Wired getServiceMessages", "BidCos-Wired listBidcosInterfaces", "HmIP-RF getServiceMessages", "HmIP-RF listBidcosInterfaces",
		"Down getServiceMessages", "Down listBidcosInterfaces", "Groups getServiceMessages", "Groups listBidcosInterfaces")
	if len(logs) != 3 {
		t.Errorf("one line per method not known: %v", logs)
	}
	// the faults are remembered; the interface that did not answer is asked again
	read("the second round", all, "BidCos-Wired getServiceMessages", "HmIP-RF getServiceMessages", "HmIP-RF listBidcosInterfaces", "Down getServiceMessages", "Down listBidcosInterfaces")
	now = now.Add(time.Hour)
	read("an hour later", all, "BidCos-Wired getServiceMessages", "HmIP-RF getServiceMessages", "HmIP-RF listBidcosInterfaces", "Down getServiceMessages", "Down listBidcosInterfaces")
	if len(logs) != 3 {
		t.Errorf("logged again: %v", logs)
	}
	// BidCos-Wired is seen down: it is not asked, and what it did not know is forgotten
	src.set(func() { src.ifs[0].Running = false })
	read("BidCos-Wired down", Reading{MessagesOK: true, DutyCycle: 3, DutyCycleOK: true}, "HmIP-RF getServiceMessages", "HmIP-RF listBidcosInterfaces", "Down getServiceMessages", "Down listBidcosInterfaces")
	src.set(func() { src.ifs[0].Running = true })
	read("BidCos-Wired back", all, "BidCos-Wired getServiceMessages", "BidCos-Wired listBidcosInterfaces", "HmIP-RF getServiceMessages", "HmIP-RF listBidcosInterfaces", "Down getServiceMessages", "Down listBidcosInterfaces")
	// Groups is gone from the list: forgotten as well, asked again when it is back
	src.set(func() { src.ifs = src.ifs[:3] })
	read("Groups gone", all, "BidCos-Wired getServiceMessages", "HmIP-RF getServiceMessages", "HmIP-RF listBidcosInterfaces", "Down getServiceMessages", "Down listBidcosInterfaces")
	src.set(func() { src.ifs = append(src.ifs, litesource.Interface{Name: "Groups", Running: true}) })
	read("Groups back", all, "BidCos-Wired getServiceMessages", "HmIP-RF getServiceMessages", "HmIP-RF listBidcosInterfaces", "Down getServiceMessages", "Down listBidcosInterfaces", "Groups getServiceMessages", "Groups listBidcosInterfaces")
	// after six hours a method not known is asked once more (a process updated in place)
	now = now.Add(6 * time.Hour)
	read("six hours later", all, "BidCos-Wired getServiceMessages", "BidCos-Wired listBidcosInterfaces", "HmIP-RF getServiceMessages", "HmIP-RF listBidcosInterfaces", "Down getServiceMessages", "Down listBidcosInterfaces", "Groups getServiceMessages", "Groups listBidcosInterfaces")
	// the time to forget can be set; without a clock and a log the real ones and silence
	q := &Status{Lite: lite, Own: "Logic", Forget: time.Nanosecond}
	if _, err := q.Read(context.Background()); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Millisecond)
	src.set(func() { src.asked = nil })
	if _, err := q.Read(context.Background()); err != nil || len(src.asked) != 8 {
		t.Errorf("with Forget 1ns: %v %v", src.asked, err)
	}
}

// erroringSource answers the calls named in errs with that error, everything else as its source.
type erroringSource struct {
	*statusSource
	errs map[string]error
}

func (e *erroringSource) Call(ctx context.Context, iface, method string, params ...any) (json.RawMessage, error) {
	if err, ok := e.errs[iface+" "+method]; ok {
		e.statusSource.mu.Lock()
		e.statusSource.asked = append(e.statusSource.asked, iface+" "+method)
		e.statusSource.mu.Unlock()
		return nil, err
	}
	return e.statusSource.Call(ctx, iface, method, params...)
}

// VirtualDevices is never asked, whatever it would answer.
func TestStatusSkipsVirtualDevices(t *testing.T) {
	src := &statusSource{
		ifs:     []litesource.Interface{{Name: "VirtualDevices", Running: true}},
		answers: map[string]string{"VirtualDevices getServiceMessages": `[["INT0000001:0","UNREACH",true]]`},
	}
	s := &Status{Lite: src, Own: "Logic"}
	if r, err := s.Read(context.Background()); err != nil || r != (Reading{}) || len(src.asked) != 0 {
		t.Errorf("VirtualDevices: %+v %v %v", r, err, src.asked)
	}
}
