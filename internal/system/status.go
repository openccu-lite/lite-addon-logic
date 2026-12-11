package system

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"

	"github.com/openccu-lite/lite-addon-logic/internal/model"
)

// StatusSource is the slice of the kit's client the status uses: the interface processes, and a
// call to one of them (reads: rpc:read, which the addon's rpc:configure includes).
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
//
// Two kinds of interface are not asked every minute (B-17): VirtualDevices - hmipserver's
// heating groups, which know neither method and log every such call with a stack trace - is
// never asked, as occulited leaves it out of its own reading of the radio modules; and a method
// an interface answered with a fault (it does not know it: hs485d and listBidcosInterfaces, an
// addon's interface) is not asked of that interface again until the interface was seen down or
// gone, or after Forget. An interface that does not answer at all is asked again next time.
type Status struct {
	Lite StatusSource
	Sink StatusSink
	// Own is the addon's own interface, left out ("Logic").
	Own string
	// Every is the time between two readings (a minute when zero).
	Every time.Duration
	Log   func(format string, args ...any)
	// Forget is how long a method an interface did not know is left alone before it is asked
	// once more (six hours when zero): a process updated in place may know it then.
	Forget time.Duration
	// Now is the clock (time.Now when nil).
	Now func() time.Time

	failing bool
	mu      sync.Mutex
	// unknown holds "interface method" -> when the interface answered that it does not know it
	unknown map[string]time.Time
}

// VirtualDevices is hmipserver's interface of the heating groups: no radio module, no service
// messages, and every unknown call a stack trace in the journal.
const VirtualDevices = "VirtualDevices"

// skipped tells an interface the status never asks: the addon's own, one that is not running,
// and VirtualDevices (by its name: lite-rpc does not tell the process's URL, whose /groups path
// occulited looks at as well).
func (s *Status) skipped(i litesource.Interface) bool {
	return i.Name == s.Own || !i.Running || i.Name == VirtualDevices
}

// notKnown tells an error that says the interface process does not know the method: a fault
// it answered (or lite-rpc's own refusal), or an answer that is no XML-RPC at all - hmipserver
// answers a method it has no handler for with an empty body. An interface process that does not
// answer, a timeout or an HTTP error is none of these: it is asked again.
func notKnown(err error) bool {
	var re *litesource.RPCError
	if !errors.As(err, &re) {
		return false
	}
	return re.Code != -32000 || strings.Contains(re.Message, "undecodable answer")
}

func (s *Status) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// ask calls method on the interface, unless it said before that it does not know it; a fault
// that says so is remembered.
func (s *Status) ask(ctx context.Context, iface, method string) (json.RawMessage, bool) {
	key := iface + " " + method
	forget := s.Forget
	if forget <= 0 {
		forget = 6 * time.Hour
	}
	s.mu.Lock()
	since, known := s.unknown[key]
	if known && s.now().Sub(since) < forget {
		s.mu.Unlock()
		return nil, false
	}
	delete(s.unknown, key)
	s.mu.Unlock()
	raw, err := s.Lite.Call(ctx, iface, method)
	if err == nil {
		return raw, true
	}
	if notKnown(err) {
		s.mu.Lock()
		if s.unknown == nil {
			s.unknown = map[string]time.Time{}
		}
		s.unknown[key] = s.now()
		s.mu.Unlock()
		if s.Log != nil {
			s.Log("the interface %s does not know %s (%v): not asked again until it restarts", iface, method, err)
		}
	}
	return nil, false
}

// restarted forgets what the interfaces did not know when they are down or gone: a process that
// comes back may be another one.
func (s *Status) restarted(ifs []litesource.Interface) {
	up := map[string]bool{}
	for _, i := range ifs {
		if i.Running {
			up[i.Name] = true
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for key := range s.unknown {
		name, _, _ := strings.Cut(key, " ")
		if !up[name] {
			delete(s.unknown, key)
		}
	}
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
	s.restarted(ifs)
	for _, i := range ifs {
		if s.skipped(i) {
			continue
		}
		// rfd answers an empty string when it has none; everything that is no list counts as none
		if raw, ok := s.ask(ctx, i.Name, "getServiceMessages"); ok {
			var list []json.RawMessage
			_ = json.Unmarshal(raw, &list)
			r.Messages += len(list)
			r.MessagesOK = true
		}
		if raw, ok := s.ask(ctx, i.Name, "listBidcosInterfaces"); ok {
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
