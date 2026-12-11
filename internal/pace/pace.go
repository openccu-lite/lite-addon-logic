// Package pace keeps the addon's writes to the devices polite to the radio: on a radio interface
// a minimum gap between two writes, whoever sends them, and one configuration change at a time
// per interface. A settings save of a device with five channels is five putParamset calls; sent
// back to back they queue up in the radio module and eat the duty cycle in one burst, and a link
// plan, a second save or a function test started meanwhile would slip in between them.
//
// The whole addon has ONE Pacer (cmd/logic): the programs' writes (system.Writer), the direct
// links' plans (links.Reader), and the devices area's settings, calibration and function test
// (later delete and exchange). A configuration change takes the interface's turn (Acquire) and
// sends each of its writes through it (Turn.Write); a program's write takes no turn - it must not
// wait for a plan of twenty steps - but keeps the gap to every other write (Pacer.Write). The gap
// is the setting "Pause between write commands" (SetGap).
package pace

import (
	"context"
	"sync"
	"time"
)

// DefaultGap is the minimum time between the end of one radio write and the start of the next.
const DefaultGap = 300 * time.Millisecond

// Radio says which interfaces are radio: a write there is paced. Wired and the virtual devices
// only take the lock.
func Radio(iface string) bool { return iface == "BidCos-RF" || iface == "HmIP-RF" }

// Pacer hands out the interfaces' write turns. The zero value paces with DefaultGap; a nil
// *Pacer is the process's shared one, so services that were given none still take turns with
// each other.
type Pacer struct {
	// Gap is the minimum time between two writes on a radio interface; 0 is DefaultGap, a
	// negative value none (tests).
	Gap time.Duration

	mu    sync.Mutex
	lanes map[string]*lane
}

type lane struct {
	turn chan struct{}
	// slot is held by the write that waits for the gap and starts: a turn's writes and the
	// programs' writes take their gaps one after the other
	slot chan struct{}
	mu   sync.Mutex
	// last is when the interface's last write started or ended, whichever came later.
	last time.Time
}

var shared Pacer

func (p *Pacer) self() *Pacer {
	if p == nil {
		return &shared
	}
	return p
}

func (p *Pacer) lane(iface string) *lane {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.lanes == nil {
		p.lanes = map[string]*lane{}
	}
	l := p.lanes[iface]
	if l == nil {
		l = &lane{turn: make(chan struct{}, 1), slot: make(chan struct{}, 1)}
		p.lanes[iface] = l
	}
	return l
}

func (p *Pacer) gap(iface string) time.Duration {
	if !Radio(iface) {
		return 0
	}
	p.mu.Lock()
	g := p.Gap
	p.mu.Unlock()
	if g < 0 {
		return 0
	}
	if g == 0 {
		return DefaultGap
	}
	return g
}

// SetGap changes the gap from the next write on (Logic's setting "Pause between write
// commands"; zero or less there is the default).
func (p *Pacer) SetGap(gap time.Duration) {
	p = p.self()
	if gap <= 0 {
		gap = 0
	}
	p.mu.Lock()
	p.Gap = gap
	p.mu.Unlock()
}

// Turn is one configuration change's hold on an interface: its writes are paced, and no other
// change writes there until Release (a program's writes keep only the gap to them).
type Turn struct {
	p     *Pacer
	iface string
	l     *lane
	once  sync.Once
}

// Acquire waits for the interface's turn. waiting, when not nil, is called once before the wait
// when another writer holds it (the page says "waiting for another change").
func (p *Pacer) Acquire(ctx context.Context, iface string, waiting func()) (*Turn, error) {
	p = p.self()
	l := p.lane(iface)
	select {
	case l.turn <- struct{}{}:
	default:
		if waiting != nil {
			waiting()
		}
		select {
		case l.turn <- struct{}{}:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return &Turn{p: p, iface: iface, l: l}, nil
}

// Release gives the turn back; a second call does nothing.
func (t *Turn) Release() {
	t.once.Do(func() { <-t.l.turn })
}

// Write waits until the interface's gap since its last write has passed, then runs fn; the gap
// of the next write counts from fn's end. A cancelled ctx stops the wait, and fn does not run.
func (t *Turn) Write(ctx context.Context, fn func() error) error {
	return t.p.write(ctx, t.iface, t.l, fn)
}

// Write is one write that takes no turn - a program's: it waits for the gap since the
// interface's last write, whoever sent it, and for a write on air to end, but not for a
// configuration change to finish.
func (p *Pacer) Write(ctx context.Context, iface string, fn func() error) error {
	p = p.self()
	return p.write(ctx, iface, p.lane(iface), fn)
}

func (p *Pacer) write(ctx context.Context, iface string, l *lane, fn func() error) error {
	// the slot is held for the wait and the start only: a write whose answer takes long (a
	// device that sleeps) does not hold up the others for its whole timeout, it only moves the
	// gap of the next one to its end
	select {
	case l.slot <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	// (again after the wait: a write that ended meanwhile moves the gap to its end)
	for d := p.gap(iface); d > 0; {
		wait := d - time.Since(l.lastEnd())
		if wait <= 0 {
			break
		}
		timer := time.NewTimer(wait)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			<-l.slot
			return ctx.Err()
		}
	}
	if err := ctx.Err(); err != nil {
		<-l.slot
		return err
	}
	l.mark()
	<-l.slot
	defer l.mark()
	return fn()
}

// lastEnd is when the interface's last write started or ended, whichever is later (zero: none
// yet).
func (l *lane) lastEnd() time.Time {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.last
}

func (l *lane) mark() {
	l.mu.Lock()
	l.last = time.Now()
	l.mu.Unlock()
}

// Do is one write in a turn of its own.
func (p *Pacer) Do(ctx context.Context, iface string, fn func() error) error {
	t, err := p.Acquire(ctx, iface, nil)
	if err != nil {
		return err
	}
	defer t.Release()
	return t.Write(ctx, fn)
}
