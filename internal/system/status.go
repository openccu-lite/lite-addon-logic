package system

import (
	"context"
	"encoding/json"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-logic/internal/model"
)

// StatusSource is the slice of the kit's client the status uses: the interface processes, and a
// call to one of them (reads: rpc:read, which the addon's rpc:operate includes).
type StatusSource interface {
	Interfaces(ctx context.Context) ([]litesource.Interface, error)
	Call(ctx context.Context, iface, method string, params ...any) (json.RawMessage, error)
}

// StatusSink is the engine's side: where a system value goes.
type StatusSink interface {
	SetSystemValue(key string, value float64)
}

// Status feeds the two system values the system knows and the addon does not: the number of
// service messages and the duty cycle. Both are asked from the interface processes, as a CCU
// does - getServiceMessages of every interface, counted, and listBidcosInterfaces for the duty
// cycle of the radio modules - once at the start and then every Every. Neither has an event
// that would say "it changed", so this is the one place where the addon polls; the calls are
// answered from the processes' memory and send nothing over the radio.
//
// An interface that does not answer, or does not know the method, is left out. A value is only
// told when at least one interface answered for it: until then it stays unknown, and after
// that it keeps what it had.
type Status struct {
	Lite StatusSource
	Sink StatusSink
	// Own is the addon's own interface, left out ("Logic").
	Own string
	// Every is the time between two readings (a minute when zero).
	Every time.Duration
	Log   func(format string, args ...any)

	failing bool
}

// Reading is what one round found.
type Reading struct {
	// Messages is the number of service messages of all interfaces that answered.
	Messages   int
	MessagesOK bool
	// DutyCycle is the highest duty cycle a radio module reports, in percent.
	DutyCycle   float64
	DutyCycleOK bool
}

// bidcosInterface is an entry of listBidcosInterfaces: a radio module or gateway.
type bidcosInterface struct {
	DutyCycle *float64 `json:"DUTY_CYCLE"`
	Connected *bool    `json:"CONNECTED"`
}

// Read asks every interface process once.
func (s *Status) Read(ctx context.Context) (Reading, error) {
	var r Reading
	ifs, err := s.Lite.Interfaces(ctx)
	if err != nil {
		return r, err
	}
	for _, i := range ifs {
		if i.Name == s.Own || !i.Running {
			continue
		}
		// rfd answers an empty string when it has none; everything that is no list counts as none
		if raw, err := s.Lite.Call(ctx, i.Name, "getServiceMessages"); err == nil {
			var list []json.RawMessage
			_ = json.Unmarshal(raw, &list)
			r.Messages += len(list)
			r.MessagesOK = true
		}
		if raw, err := s.Lite.Call(ctx, i.Name, "listBidcosInterfaces"); err == nil {
			var list []bidcosInterface
			_ = json.Unmarshal(raw, &list)
			for _, b := range list {
				// (a gateway that is not connected reports the duty cycle it had)
				if b.DutyCycle == nil || (b.Connected != nil && !*b.Connected) {
					continue
				}
				if !r.DutyCycleOK || *b.DutyCycle > r.DutyCycle {
					r.DutyCycle = *b.DutyCycle
				}
				r.DutyCycleOK = true
			}
		}
	}
	return r, nil
}

// once reads and tells the engine; a failure is logged when it begins and when it ends.
func (s *Status) once(ctx context.Context) {
	r, err := s.Read(ctx)
	if err != nil {
		if ctx.Err() == nil && !s.failing && s.Log != nil {
			s.Log("the service messages and the duty cycle could not be read: %v", err)
		}
		s.failing = ctx.Err() == nil
		return
	}
	if s.failing && s.Log != nil {
		s.Log("the service messages and the duty cycle are read again")
	}
	s.failing = false
	if r.MessagesOK {
		s.Sink.SetSystemValue(model.SystemServiceMessages, float64(r.Messages))
	}
	if r.DutyCycleOK {
		s.Sink.SetSystemValue(model.SystemDutyCycle, r.DutyCycle)
	}
}

// Run reads until ctx ends.
func (s *Status) Run(ctx context.Context) {
	every := s.Every
	if every <= 0 {
		every = time.Minute
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	for ctx.Err() == nil {
		rctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		s.once(rctx)
		cancel()
		select {
		case <-ctx.Done():
		case <-tick.C:
		}
	}
}
