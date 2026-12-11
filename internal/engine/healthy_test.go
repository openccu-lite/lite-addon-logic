package engine

import (
	"strings"
	"testing"
	"time"
)

// Healthy, for the system's watchdog: the engine is alive while its lock can be had and the time
// modules' timer has not overslept; a clock that is set is no fault, and on a test's clock only
// the lock counts.
func TestHealthy(t *testing.T) {
	r := newTrig(t, "2026-11-21 06:00:00 CET", func(o *Options) { o.Clock = SystemClock })
	if err := r.e.Healthy(time.Second); err != nil {
		t.Fatalf("no timer armed: %v", err)
	}
	r.add("p", timed(false, `kind: daily, at: "06:30"`))
	r.e.mu.Lock()
	armed := r.e.sched.timer != nil
	r.e.mu.Unlock()
	if !armed {
		t.Fatal("no timer for a time module")
	}
	if err := r.e.Healthy(time.Second); err != nil {
		t.Fatalf("a timer just armed: %v", err)
	}
	// the timer should have fired an hour ago: the engine is not alive
	r.e.mu.Lock()
	r.e.sched.armedReal = time.Now().Add(-time.Hour)
	r.e.mu.Unlock()
	if err := r.e.Healthy(time.Minute); err == nil || !strings.Contains(err.Error(), "the time modules' timer is overdue by") {
		t.Fatalf("an overslept timer: %v", err)
	}
	// a wall clock that was set changes nothing: only the monotonic time counts
	r.e.mu.Lock()
	r.e.sched.armedReal = time.Now()
	r.e.sched.armedAt = r.e.sched.armedAt.Add(-24 * time.Hour)
	r.e.mu.Unlock()
	if err := r.e.Healthy(time.Second); err != nil {
		t.Fatalf("after the wall clock moved: %v", err)
	}
	r.e.mu.Lock()
	r.e.sched.timer.Stop()
	r.e.mu.Unlock()

	// on a test's clock the timer is not measured
	f := newTrig(t, "2026-11-21 06:00:00 CET")
	f.add("p", timed(false, `kind: daily, at: "06:30"`))
	f.e.mu.Lock()
	f.e.sched.armedReal = time.Now().Add(-time.Hour)
	f.e.mu.Unlock()
	if err := f.e.Healthy(time.Second); err != nil {
		t.Fatalf("on a fake clock: %v", err)
	}
}
