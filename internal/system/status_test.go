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
// answered (BidCos-RF: an empty string for no message; VirtualDevices: no answer; Logic: its own).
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
	want := []string{"BidCos-RF getServiceMessages", "BidCos-RF listBidcosInterfaces", "HmIP-RF getServiceMessages", "HmIP-RF listBidcosInterfaces", "VirtualDevices getServiceMessages", "VirtualDevices listBidcosInterfaces"}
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
		answers: map[string]string{"HmIP-RF getServiceMessages": `[["000A:0","UNREACH",true]]`}}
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
