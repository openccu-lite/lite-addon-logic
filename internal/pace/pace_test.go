package pace

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestRadio(t *testing.T) {
	for iface, want := range map[string]bool{"BidCos-RF": true, "HmIP-RF": true, "BidCos-Wired": false, "VirtualDevices": false} {
		if Radio(iface) != want {
			t.Errorf("%s: %v", iface, !want)
		}
	}
}

// TestGap measures it: on a radio interface a write starts no sooner than the gap after the one
// before it ended, whoever sent it; off the radio there is none.
func TestGap(t *testing.T) {
	const gap = 60 * time.Millisecond
	p := &Pacer{Gap: gap}
	ctx := context.Background()
	var mu sync.Mutex
	var spans [][2]time.Time
	write := func() error {
		start := time.Now()
		time.Sleep(5 * time.Millisecond)
		mu.Lock()
		spans = append(spans, [2]time.Time{start, time.Now()})
		mu.Unlock()
		return nil
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := p.Do(ctx, "HmIP-RF", write); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if len(spans) != 4 {
		t.Fatalf("%d writes", len(spans))
	}
	for i := 1; i < len(spans); i++ {
		if d := spans[i][0].Sub(spans[i-1][1]); d < gap {
			t.Errorf("write %d came %v after the one before, want %v", i, d, gap)
		}
		if spans[i][0].Before(spans[i-1][1]) {
			t.Errorf("write %d overlapped", i)
		}
	}

	// another interface has its own gap; a wired one none
	spans = nil
	start := time.Now()
	_ = p.Do(ctx, "BidCos-RF", write)
	_ = p.Do(ctx, "BidCos-Wired", write)
	_ = p.Do(ctx, "BidCos-Wired", write)
	if d := time.Since(start); d >= gap {
		t.Fatalf("waited %v where nothing was paced", d)
	}
}

func TestDefaultAndNone(t *testing.T) {
	if (&Pacer{}).gap("HmIP-RF") != DefaultGap || (&Pacer{Gap: -1}).gap("HmIP-RF") != 0 || (&Pacer{}).gap("VirtualDevices") != 0 {
		t.Fatal("gaps")
	}
	// a nil pacer is the shared one: two services without one still take turns
	var a, b *Pacer
	ta, err := a.Acquire(context.Background(), "x-shared", nil)
	if err != nil {
		t.Fatal(err)
	}
	waited := false
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := b.Acquire(ctx, "x-shared", func() { waited = true }); !errors.Is(err, context.DeadlineExceeded) || !waited {
		t.Fatalf("the shared turn: %v %v", err, waited)
	}
	ta.Release()
	ta.Release() // a second release does nothing
	tb, err := b.Acquire(context.Background(), "x-shared", nil)
	if err != nil {
		t.Fatal(err)
	}
	tb.Release()
}

func TestWriteCancelled(t *testing.T) {
	p := &Pacer{Gap: time.Hour}
	ctx := context.Background()
	if err := p.Do(ctx, "HmIP-RF", func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	// the gap is not over: a cancelled wait does not write
	short, cancel := context.WithTimeout(ctx, 10*time.Millisecond)
	defer cancel()
	ran := false
	if err := p.Do(short, "HmIP-RF", func() error { ran = true; return nil }); !errors.Is(err, context.DeadlineExceeded) || ran {
		t.Fatalf("%v %v", err, ran)
	}
	// already cancelled before the write, with no gap to wait for
	done, stop := context.WithCancel(ctx)
	stop()
	turn, err := (&Pacer{Gap: -1}).Acquire(ctx, "HmIP-RF", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer turn.Release()
	if err := turn.Write(done, func() error { ran = true; return nil }); !errors.Is(err, context.Canceled) || ran {
		t.Fatalf("%v %v", err, ran)
	}
	// the write's own error comes back
	bad := errors.New("refused")
	if err := turn.Write(ctx, func() error { return bad }); err != bad {
		t.Fatal(err)
	}
}

// TestProgramWrites: a program's write takes no turn - it does not wait for a configuration
// change to finish - but keeps the gap to the change's writes; a write whose answer takes long
// does not hold it up for longer than the gap, and one that ends during the wait moves the gap
// to its end.
func TestProgramWrites(t *testing.T) {
	const gap = 40 * time.Millisecond
	p := &Pacer{Gap: gap}
	ctx := context.Background()
	turn, err := p.Acquire(ctx, "HmIP-RF", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer turn.Release()
	var ended time.Time
	if err := turn.Write(ctx, func() error { ended = time.Now(); return nil }); err != nil {
		t.Fatal(err)
	}
	var started time.Time
	if err := p.Write(ctx, "HmIP-RF", func() error { started = time.Now(); return nil }); err != nil {
		t.Fatal(err)
	}
	if d := started.Sub(ended); d < gap {
		t.Fatalf("the program's write came %v after the plan's, want %v", d, gap)
	}

	// a long write: the next one starts a gap after its start, not after its end
	long := make(chan struct{})
	go func() {
		_ = turn.Write(ctx, func() error { <-long; return nil })
	}()
	time.Sleep(5 * time.Millisecond)
	begin := time.Now()
	if err := p.Write(ctx, "HmIP-RF", func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(begin); d > 10*gap {
		t.Fatalf("waited %v for a write on air", d)
	}
	close(long)

	// cancelled while waiting for the slot
	p2 := &Pacer{Gap: time.Hour}
	_ = p2.Write(ctx, "HmIP-RF", func() error { return nil })
	hold, release := context.WithTimeout(ctx, 30*time.Millisecond)
	defer release()
	go func() { _ = p2.Write(hold, "HmIP-RF", func() error { return nil }) }()
	time.Sleep(5 * time.Millisecond)
	short, cancel := context.WithTimeout(ctx, 5*time.Millisecond)
	defer cancel()
	if err := p2.Write(short, "HmIP-RF", func() error { return nil }); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("%v", err)
	}
}

func TestSetGap(t *testing.T) {
	p := &Pacer{}
	p.SetGap(time.Second)
	if p.gap("HmIP-RF") != time.Second {
		t.Fatal(p.gap("HmIP-RF"))
	}
	p.SetGap(0)
	if p.gap("HmIP-RF") != DefaultGap {
		t.Fatal(p.gap("HmIP-RF"))
	}
	p.SetGap(-5)
	if p.gap("HmIP-RF") != DefaultGap {
		t.Fatal(p.gap("HmIP-RF"))
	}
	var shared *Pacer
	shared.SetGap(0)
}
