package service

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-logic/internal/engine"
	"github.com/openccu-lite/lite-addon-logic/internal/model"
	"github.com/openccu-lite/lite-addon-logic/internal/soak"
)

// storedPending answers the delayed activities storage has for the addon's folder, as the next
// start reads them.
func storedPending(dir string) ([]engine.Pending, bool) {
	return (&Service{o: Options{Dir: dir}}).loadPending()
}

func later(t *testing.T, s *Service) {
	t.Helper()
	if _, err := s.CreateVariable(&model.Variable{Name: "Licht", Type: model.VarBool, Visible: true}, false, admin); err != nil {
		t.Fatal(err)
	}
	p := &model.Program{Name: "Später", Active: true, Visible: true, Operable: true, Rules: []model.Rule{{
		When: &model.Condition{Op: model.All, Groups: []model.Group{}},
		Then: []model.Action{{Kind: model.ActionVariable, Variable: "licht", To: true, After: model.Duration(time.Minute)}}}}}
	if _, err := s.CreateProgram(p, admin); err != nil {
		t.Fatal(err)
	}
}

// The delayed activities have a small file of their own: written when they changed, read at a
// start in place of the state file's list - a delay survives a power cut without the whole
// state being written for it.
func TestPendingFile(t *testing.T) {
	dir := t.TempDir()
	clock := engine.NewFakeClock(time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC))
	open := func() (*Service, *[]string) {
		t.Helper()
		var logs []string
		s, err := Open(Options{Dir: dir, Clock: clock, Log: func(f string, a ...any) { logs = append(logs, f) }})
		if err != nil {
			t.Fatal(err)
		}
		return s, &logs
	}
	pending := func(s *Service) int { return len(s.Engine().PendingActions()) }
	file := filepath.Join(dir, "state", "pending.json")
	state := filepath.Join(dir, "state", "state.json")

	s, _ := open()
	later(t, s)
	if err := s.Engine().RunProgram("spaeter", model.RunThen); err != nil {
		t.Fatal(err)
	}
	if err := s.SavePending(); err != nil {
		t.Fatal(err)
	}
	if w := s.Written(); w.PendingFiles != 1 || w.StateFiles != 0 || w.PendingBytes == 0 {
		t.Errorf("written: %+v", w)
	}
	if _, err := os.Stat(state); err == nil {
		t.Error("the state file was written for a delay")
	}
	// the same list is not written twice
	if err := s.SavePending(); err != nil || s.Written().PendingFiles != 1 {
		t.Errorf("written again: %+v %v", s.Written(), err)
	}
	// a power cut (no Close) before any state file: the delay is there at the next start
	s2, _ := open()
	if pending(s2) != 1 {
		t.Fatalf("after the power cut without a state file: %d", pending(s2))
	}
	// the state file, then a second delay only in the pending file: both at the next start
	if err := s2.SaveState(true); err != nil {
		t.Fatal(err)
	}
	if w := s2.Written(); w.StateFiles != 1 || w.PendingFiles != 0 { // (the list is what the file has)
		t.Errorf("written: %+v", w)
	}
	if err := s2.Engine().RunProgram("spaeter", model.RunThen); err != nil {
		t.Fatal(err)
	}
	if err := s2.SavePending(); err != nil {
		t.Fatal(err)
	}
	s3, _ := open()
	if pending(s3) != 2 {
		t.Fatalf("the pending file's list: %d", pending(s3))
	}
	// both are removed; only the pending file hears of it - the state file still lists one
	if err := s3.SaveState(true); err != nil {
		t.Fatal(err)
	}
	for _, p := range s3.Engine().PendingActions() {
		s3.Engine().CancelPending(p.ID)
	}
	if err := s3.SavePending(); err != nil {
		t.Fatal(err)
	}
	// (a record beside the file: the file itself still lists both)
	if list, ok := storedPending(dir); !ok || len(list) != 0 {
		t.Errorf("the empty list: %v %v", list, ok)
	}
	if data, _ := os.ReadFile(file); strings.Count(string(data), `"id":`) != 2 {
		t.Errorf("the file was written whole for a change: %q", data)
	}
	s4, _ := open()
	if pending(s4) != 0 {
		t.Fatalf("a removed delay came back from the state file: %d", pending(s4))
	}
	// a pending file nobody can read: the state file's list, and the log says so
	if err := s4.Engine().RunProgram("spaeter", model.RunThen); err != nil {
		t.Fatal(err)
	}
	if err := s4.SaveState(true); err != nil {
		t.Fatal(err)
	}
	for _, damage := range []func(){
		func() { _ = os.WriteFile(file, []byte(`{"pending":[`), 0o600) },
		func() { _ = os.Remove(file); _ = os.Mkdir(file, 0o755) },
	} {
		damage()
		s5, logs := open()
		if pending(s5) != 1 {
			t.Errorf("with a damaged pending file: %d", pending(s5))
		}
		if !strings.Contains(strings.Join(*logs, "\n"), "file of the delayed activities") {
			t.Errorf("logs: %v", *logs)
		}
		// and it cannot be written either, when a folder is in its place
		if fi, _ := os.Stat(file); fi.IsDir() {
			if err := s5.Engine().RunProgram("spaeter", model.RunThen); err != nil {
				t.Fatal(err)
			}
			if err := s5.SavePending(); err == nil {
				t.Error("written over a folder")
			}
			if err := s5.SaveState(true); err == nil {
				t.Error("the state's write does not say that the pending file failed")
			}
		}
	}
	_ = os.Remove(file)
	// the state file damaged in both generations: default values, but the delays of their own file
	s6, _ := open()
	if err := s6.SavePending(); err != nil {
		t.Fatal(err)
	}
	n := pending(s6)
	_ = os.WriteFile(state, []byte("{"), 0o600)
	_ = os.WriteFile(state+".1", []byte("{"), 0o600)
	s7, _ := open()
	if n == 0 || pending(s7) != n {
		t.Errorf("without a state: %d delays, had %d", pending(s7), n)
	}
}

// The saver writes the delays a moment after they changed, however often they changed
// meanwhile, and the state at its own pace.
func TestRunSaverCoalesces(t *testing.T) {
	s, err := Open(Options{Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	later(t, s)
	// (the loop guard would stop a program that runs this often)
	s.Engine().SetLoopGuard(engine.LoopGuard{Runs: 1 << 20, Window: time.Second, Pause: time.Second})
	var (
		logMu sync.Mutex
		logs  []string
	)
	s.o.Log = func(f string, a ...any) { logMu.Lock(); logs = append(logs, f); logMu.Unlock() }
	said := func() string { logMu.Lock(); defer logMu.Unlock(); return strings.Join(logs, "\n") }
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	const pendingEvery, stateEvery = 40 * time.Millisecond, 150 * time.Millisecond
	go func() {
		s.RunSaver(ctx, Pace{Settle: pendingEvery, Pending: pendingEvery, Gap: stateEvery, Every: stateEvery, Settled: pendingEvery})
		close(done)
	}()
	start := time.Now()
	changes := 0
	for time.Since(start) < 600*time.Millisecond {
		if err := s.Engine().RunProgram("spaeter", model.RunThen); err != nil {
			t.Fatal(err)
		}
		for _, p := range s.Engine().PendingActions() {
			if changes%2 == 1 {
				s.Engine().CancelPending(p.ID)
			}
		}
		changes++
		time.Sleep(2 * time.Millisecond)
	}
	elapsed := time.Since(start)
	// what is still to come: the last change's write
	time.Sleep(3 * pendingEvery)
	w := s.Written()
	cancel()
	<-done
	// counted over the whole time the saver ran, as for the state below: under -race a slow write
	// lets a tick fall into the waiting time after the last change
	// (a turn of the state writes the delays too, when they differ)
	if most := int((elapsed+3*pendingEvery)/pendingEvery) + int((elapsed+3*pendingEvery)/stateEvery) + 2; w.PendingFiles < 3 || w.PendingFiles > most {
		t.Errorf("%d changes in %v: the delays' file written %d times, at most %d expected", changes, elapsed, w.PendingFiles, most)
	}
	// the program runs all the time and changes nothing of the state: after the first look
	// (storage had no state) there is nothing to write
	if w.StateFiles != 1 || w.DeltaRecords != 0 {
		t.Errorf("the state written %d times whole and %d times in part in %v", w.StateFiles, w.DeltaRecords, elapsed)
	}
	if changes < 50 {
		t.Errorf("only %d changes", changes)
	}
	// the last change is on disk
	if list, _ := storedPending(s.o.Dir); len(list) != len(s.Engine().PendingActions()) {
		t.Errorf("storage has %d delays, the engine %d", len(list), len(s.Engine().PendingActions()))
	}
	// a write that fails is said, and the saver goes on. The saver above may have stopped
	// before its planned write: the engine then still holds a change that should not wait, and
	// tells nobody again (it tells only when the urgency rises) - the state is written here
	// first, so that the run below is a change the engine tells the new saver about.
	if _, err := s.save(saveChanges); err != nil {
		t.Fatal(err)
	}
	ctx, cancel = context.WithCancel(context.Background())
	done = make(chan struct{})
	for _, p := range []string{s.pendingPath(), s.pendingPath() + ".delta"} {
		_ = os.Remove(p)
		_ = os.Mkdir(p, 0o755)
	}
	go func() {
		s.RunSaver(ctx, Pace{Settle: 10 * time.Millisecond, Pending: 10 * time.Millisecond, Gap: 20 * time.Millisecond, Every: time.Hour, Settled: 10 * time.Millisecond})
		close(done)
	}()
	start = time.Now()
	_ = s.Engine().RunProgram("spaeter", model.RunThen)
	// ... and tries again, long before the next regular turn (an hour): twice within seconds
	for time.Since(start) < 10*time.Second && (strings.Count(said(), "the state could not be written") < 2 || !strings.Contains(said(), "the delayed activities could not be written")) {
		time.Sleep(5 * time.Millisecond)
	}
	elapsed = time.Since(start)
	cancel()
	<-done
	all := said()
	if !strings.Contains(all, "the delayed activities could not be written") {
		t.Errorf("logs: %v", all)
	}
	if n := strings.Count(all, "the state could not be written"); n < 2 {
		t.Errorf("a failed write of the state was tried %d times in %v", n, elapsed)
	}
}

// The saver's paces on the real clock: a change that must not be lost is written Settle after
// it; one that should not wait long once it is settled, the next ones not before Gap has
// passed; what can wait at the regular turn - whose interval follows the settings.
func TestRunSaverPaces(t *testing.T) {
	s, err := Open(Options{Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateVariable(&model.Variable{Name: "Zahl", Type: model.VarNumber, Visible: true}, 0.0, admin); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	const settle, gap = 20 * time.Millisecond, 400 * time.Millisecond
	go func() { s.RunSaver(ctx, Pace{Settle: settle, Gap: gap, Settled: settle}); close(done) }()
	writes := func() int { w := s.Written(); return w.StateFiles + w.DeltaRecords }
	wait := func(what string, n int, within time.Duration) {
		t.Helper()
		for end := time.Now().Add(within); writes() < n && time.Now().Before(end); {
			time.Sleep(5 * time.Millisecond)
		}
		if writes() != n {
			t.Fatalf("%s: %d writes, %d expected", what, writes(), n)
		}
	}
	// the start's look: storage has no state yet, so the whole of it
	wait("the start", 1, 2*time.Second)
	// a person's input: at once - which is, a moment after a write, when the shortest time
	// between two writes has passed (here the gap; half a minute on the daemon)
	_ = s.Engine().SetVariable("zahl", 1.0, engine.FromUser)
	wait("a person's input", 2, 3*gap)
	// what other software changes waits for the pace - and all of it is one write
	at := time.Now()
	for i := 0; i < 5; i++ {
		_ = s.Engine().SetVariable("zahl", float64(10+i), engine.FromRPC)
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(gap / 2)
	if writes() != 2 {
		t.Errorf("a change right after a write was written before the pace allowed it (%v after)", time.Since(at))
	}
	wait("the changes, at the pace", 3, 2*gap)
	// the same value again can wait: nothing until the regular turn - which comes when the
	// settings' interval, a day until now, is made a minute... and the saver is told
	_ = s.Engine().SetVariable("zahl", 14.0, engine.FromRPC)
	time.Sleep(2 * gap)
	if writes() != 3 {
		t.Errorf("a write that changed no value was written before the regular turn")
	}
	cancel()
	<-done
	// the regular turn, on a saver of its own with a short interval
	ctx, cancel = context.WithCancel(context.Background())
	done = make(chan struct{})
	go func() { s.RunSaver(ctx, Pace{Settle: settle, Gap: gap, Every: 50 * time.Millisecond}); close(done) }()
	wait("the regular turn", 4, 2*time.Second)
	// a turn with nothing to write writes nothing
	time.Sleep(200 * time.Millisecond)
	if writes() != 4 {
		t.Errorf("regular turns without a change wrote %d times", writes()-4)
	}
	cancel()
	<-done
	// the interval is the settings': a saver that waits a day takes the new one when it is told
	if err := s.SetSettings(model.Settings{SaveMinutes: 1440}, admin); err != nil {
		t.Fatal(err)
	}
	ctx, cancel = context.WithCancel(context.Background())
	done = make(chan struct{})
	go func() { s.RunSaver(ctx, Pace{Settle: settle, Gap: gap}); close(done) }()
	time.Sleep(50 * time.Millisecond) // (it has taken the signal of the settings above)
	if err := s.SetSettings(model.Settings{SaveMinutes: 1}, admin); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(2 * time.Second); len(s.paceChanged) > 0 && time.Now().Before(end); {
		time.Sleep(5 * time.Millisecond)
	}
	if len(s.paceChanged) > 0 {
		t.Error("the saver did not take the changed interval")
	}
	cancel()
	<-done
	_ = s.Close()
}

// The budget: with the soak's tree (300 programs, 800 variables, some of the programs with
// delays) under the soak's load (two writes a second, every one a changed value and a program
// that runs), storage gets the state at the pace of changes - four times an hour, and of those
// only what differs - and the delays when the long ones changed, at most every fifteen seconds
// (PendingEvery; the short ones are not written while the addon runs). (Before: the whole state twice a minute; before that, for every change of a delay -
// more than a megabyte a minute with the run trace on a Raspberry Pi 3.)
func TestWriteBudgetUnderDelays(t *testing.T) {
	r := newSoakRig(t, nil)
	s, minute := r.s, func() int { return r.minute(t) }
	for i := 0; i < 3; i++ {
		minute() // until as many delays come due as are scheduled
	}
	before := s.Written()
	asks := 0
	for i := 0; i < 60; i++ {
		asks += minute()
	}
	w := s.Written()
	whole, records := w.StateFiles-before.StateFiles, w.DeltaRecords-before.DeltaRecords
	stateBytes := w.StateBytes - before.StateBytes + w.DeltaBytes - before.DeltaBytes
	pendingFiles, pendingBytes := w.PendingFiles-before.PendingFiles, w.PendingBytes-before.PendingBytes
	size := s.saver.fullSize
	t.Logf("an hour: the state %d times whole and %d times in part (%d bytes, the whole state has %d), the delays %d times (%d bytes); the delays changed in %d of 7200 half seconds; %d pending",
		whole, records, stateBytes, size, pendingFiles, pendingBytes, asks, len(s.Engine().PendingActions()))
	if asks < 240 {
		t.Fatalf("the load does not move the delays (%d of 7200): the test measures nothing", asks)
	}
	// (the tree's alarms are triggered and acknowledged by its programs all the time, and an
	// alarm does not wait for the pace of changes: more writes than the four of that pace)
	if n := whole + records; n < 3 || n > 20 {
		t.Errorf("the state was written %d times in an hour of changes", n)
	}
	if pendingFiles < 20 || pendingFiles > 240 {
		t.Errorf("the delays' file was written %d times in an hour", pendingFiles)
	}
	// the budget, and what it was before: the whole state twice a minute
	if old := 120 * size; stateBytes > old/10 {
		t.Errorf("%d bytes an hour for the state is not a tenth of the %d of a whole state twice a minute", stateBytes, old)
	}
	const budget = 2 << 20 // an hour's: what eight minutes were allowed before
	if total := stateBytes + pendingBytes; total > budget {
		t.Errorf("%d bytes an hour, the budget is %d", total, budget)
	}
	if one := pendingBytes / int64(pendingFiles); one*4 > size {
		t.Errorf("the delays' file (%d bytes) is not small beside the state (%d bytes)", one, size)
	}
	// nothing is lost at the stop, and the state file holds it all
	want, _ := s.Engine().Export()
	_ = s.Close()
	b, err := os.ReadFile(filepath.Join(r.dir, "state", "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := engine.UnmarshalState(b)
	if err != nil || len(got.Variables) != 800 || len(got.Programs) != 300 {
		t.Fatalf("the state file after the stop: %d variables, %d programs, %v", len(got.Variables), len(got.Programs), err)
	}
	for k, v := range want.Variables {
		if g := got.Variables[k]; fmt.Sprint(g.Value) != fmt.Sprint(v.Value) || !g.Time.Equal(v.Time) {
			t.Fatalf("%s after the stop: %+v, the engine had %+v", k, g, v)
		}
	}
}

// soakRig is the daemon with the soak's tree under the soak's load, on a clock the test moves.
type soakRig struct {
	s     *Service
	dir   string
	clock *engine.FakeClock
	tree  *soak.Tree
	rng   *rand.Rand
	asked bool
	// the saver's pacer, its next regular turn and the run trace's next write
	pc      pacer
	regular time.Time
	trace   time.Time
	// writes counts the turns that wrote the trace and the logged changes
	traceWrites, logWrites int
}

// newSoakRig makes the soak's tree (300 programs, 800 variables) in a folder, lets before
// put files beside it, and opens the service.
func newSoakRig(t *testing.T, before func(dir string)) *soakRig {
	t.Helper()
	tree, err := soak.New(soak.Options{Programs: 300, Variables: 800})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for folder, files := range map[string]map[string][]byte{"programs": tree.Programs, "variables": tree.Variables} {
		if err := os.MkdirAll(filepath.Join(dir, "tree", folder), 0o755); err != nil {
			t.Fatal(err)
		}
		for key, data := range files {
			if err := os.WriteFile(filepath.Join(dir, "tree", folder, key+".yaml"), data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	if before != nil {
		before(dir)
	}
	r := &soakRig{dir: dir, tree: tree, rng: rand.New(rand.NewSource(36))}
	r.clock = engine.NewFakeClock(time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC))
	if r.s, err = Open(Options{Dir: dir, Clock: r.clock}); err != nil {
		t.Fatal(err)
	}
	if len(r.s.Programs()) != 300 || len(r.s.Variables()) != 800 {
		t.Fatalf("%d programs, %d variables", len(r.s.Programs()), len(r.s.Variables()))
	}
	return r
}

// load writes one of the tree's inputs, as the soak's load does twice a second.
func (r *soakRig) load(t *testing.T) {
	in := r.tree.Inputs[r.rng.Intn(len(r.tree.Inputs))]
	var v any
	switch in.Type {
	case "bool":
		v = r.rng.Intn(2) == 1
	case "number":
		v = float64(r.rng.Intn(100))
	case "list":
		v = soak.Entries[r.rng.Intn(len(soak.Entries))]
	default:
		v = "text " + string(rune('a'+r.rng.Intn(26)))
	}
	if err := r.s.Engine().SetVariable(in.Key, v, engine.FromRPC); err != nil {
		t.Fatalf("%s: %v", in.Key, err)
	}
}

// minute is one minute of the daemon: the load every half second, and every five seconds the
// saver's look - the state as the pacer says and at the regular turn, every fifteen seconds the
// delays when they changed. It answers in how many of the half seconds the delays changed.
func (r *soakRig) minute(t *testing.T) (asks int) {
	gap, settled := r.s.gap(Pace{}), traceSettle+time.Second
	if r.regular.IsZero() {
		r.regular = r.clock.Now().Add(r.s.every(Pace{}))
		r.trace = r.clock.Now().Add(TraceEvery)
	}
	for half := 0; half < 120; half++ {
		r.load(t)
		r.clock.Advance(500 * time.Millisecond)
		select {
		case <-r.s.SaveSoon():
			r.asked = true
			asks++
		default:
		}
		if half%10 != 9 {
			continue
		}
		// (the delays every fifteen seconds, PendingEvery)
		if r.asked && half%30 == 29 {
			r.asked = false
			if err := r.s.SavePending(); err != nil {
				t.Fatal(err)
			}
		}
		now := r.clock.Now()
		if !now.Before(r.trace) {
			before := r.s.Written().TraceBytes
			if err := r.s.saveTrace(false); err != nil {
				t.Fatal(err)
			}
			if r.s.Written().TraceBytes != before {
				r.traceWrites++
			}
			r.trace = now.Add(TraceEvery)
		}
		turn := !now.Before(r.regular)
		if !r.pc.look(r.s.Engine().Urgency(), now, gap, settled) && !r.pc.due(now) && !turn {
			continue
		}
		before := r.s.Written().LogBytes
		wrote, err := r.s.save(saveChanges)
		if err != nil {
			t.Fatal(err)
		}
		if r.s.Written().LogBytes != before {
			r.logWrites++
		}
		r.pc.done(now, wrote, 0)
		if turn {
			r.regular = now.Add(r.s.every(Pace{}))
		}
	}
	return asks
}

// fullLogs writes a journal in which every logged variable of the soak's tree has all the
// changes it keeps: the state the week's run reaches after days.
func fullLogs(t *testing.T, r *soak.Tree, dir string) (lines int) {
	t.Helper()
	var b bytes.Buffer
	at := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	for i := 0; i < engine.LogSize; i++ {
		for key, def := range r.Variables {
			if !bytes.Contains(def, []byte("logged: true")) {
				continue
			}
			fmt.Fprintf(&b, "{\"k\":%q,\"t\":%q,\"v\":%d}\n", key, at.Add(time.Duration(i)*time.Minute).Format(time.RFC3339), i%10)
			lines++
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "state", "log.jsonl"), b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return lines
}

// The budget with every log full (the soak's tree has 300 logged variables that change all
// the time; full, their kept changes are ten megabytes): what goes to storage in a minute
// is what it is on the first day - the state file's size follows the variables, not their
// histories, and the journal gets only the new lines. Before, the state file carried every
// kept change: eleven megabytes twice a minute.
func TestWriteBudgetWithFullLogs(t *testing.T) {
	kept := 0
	r := newSoakRig(t, func(dir string) {
		tree, _ := soak.New(soak.Options{Programs: 300, Variables: 800})
		kept = fullLogs(t, tree, dir)
	})
	s := r.s
	if kept != 300*engine.LogSize {
		t.Fatalf("%d lines in the journal", kept)
	}
	journal := filepath.Join(r.dir, "state", "log.jsonl")
	size := func(path string) int64 {
		t.Helper()
		st, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return st.Size()
	}
	full := size(journal)
	for i := 0; i < 3; i++ {
		r.minute(t)
	}
	const minutes = 60
	before := s.Written()
	traceWrites, logWrites := r.traceWrites, r.logWrites
	for i := 0; i < minutes; i++ {
		r.minute(t)
	}
	w := s.Written()
	state := (w.StateBytes - before.StateBytes + w.DeltaBytes - before.DeltaBytes) / minutes
	pending := (w.PendingBytes - before.PendingBytes) / minutes
	logs := (w.LogBytes - before.LogBytes) / minutes
	trace := (w.TraceBytes - before.TraceBytes) / minutes
	stateFile := size(filepath.Join(r.dir, "state", "state.json"))
	// what the card sees: every synced write is at least a page of the file (4 kB) - the
	// kernel counts a page each time it is written, however few bytes of it are new
	writes := w.StateFiles - before.StateFiles + w.DeltaRecords - before.DeltaRecords + w.PendingFiles - before.PendingFiles + r.traceWrites - traceWrites + r.logWrites - logWrites
	card := int64(writes)*4096/minutes + state + pending + logs + trace
	t.Logf("a minute with every log full (the journal %d bytes): the state %d bytes (the file %d), the delays %d (%d writes in %d minutes), the journal %d, the run trace %d (%d writes) - on the card about %d bytes a minute",
		full, state, stateFile, pending, w.PendingFiles-before.PendingFiles, minutes, logs, trace, r.traceWrites-traceWrites, card)
	if logs == 0 || trace == 0 {
		t.Fatal("the load changes no logged variable or runs no program: the test measures nothing")
	}
	if stateFile > 100<<10 {
		t.Errorf("the state file has %d bytes", stateFile)
	}
	// the trace's entries go to storage every quarter of an hour, each once and compressed
	if n := r.traceWrites - traceWrites; n < minutes/15-1 || n > minutes/15+1 {
		t.Errorf("the trace written %d times in %d minutes", n, minutes)
	}
	if trace > 8<<10 {
		t.Errorf("the run trace gets %d bytes a minute", trace)
	}
	// the delays' changes are records of what came and went, not the whole list each time
	if pending > 8<<10 {
		t.Errorf("the delays get %d bytes a minute", pending)
	}
	if logs > 10<<10 {
		t.Errorf("the journal gets %d bytes a minute", logs)
	}
	// everything, the pages counted: at most 0.04 MB a minute at the soak's 106 writes a
	// minute - this load is 120. (The journal's rewrites, store.TestJournalCost, come once in
	// weeks: not in this hour.)
	if card > 40_000*120/106 {
		t.Errorf("about %d bytes a minute on the card", card)
	}
	// a read finds a variable's newest among them
	if log, err := s.VariableLog("soak-out-n-005"); err != nil || len(log) != engine.LogSize {
		t.Errorf("a log of %d entries, %v", len(log), err)
	}
	// and the rewrite, when its time has come: the journal is as large as before, and the
	// rewrite is the only thing that was written beside the new lines
	var lines [][]byte
	var bytesNew int64
	for i := 0; i <= kept+1000; i++ {
		l := []byte(fmt.Sprintf("{\"k\":\"soak-out-n-%03d\",\"t\":\"2026-11-23T12:00:00Z\",\"v\":%d}", i%300, i%10))
		lines = append(lines, l)
		bytesNew += int64(len(l)) + 1
	}
	before = s.Written()
	s.logMu.Lock()
	err := s.logs.Append(lines, s.logged())
	s.logMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if now := size(journal); now > full+full/10 {
		t.Errorf("the journal has %d bytes after its rewrite, full it had %d", now, full)
	}
	if rewrite := s.logs.Written() - bytesNew; rewrite > full+full/10 {
		t.Errorf("the rewrite wrote %d bytes", rewrite)
	}
	_ = s.Close()
}

// The run trace's own write: RunSaver's ticker, and what cannot be written or read is said.
func TestTraceWrites(t *testing.T) {
	dir := t.TempDir()
	clock := engine.NewFakeClock(time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC))
	var (
		logMu sync.Mutex
		logs  []string
	)
	said := func() string { logMu.Lock(); defer logMu.Unlock(); return strings.Join(logs, "\n") }
	open := func() *Service {
		t.Helper()
		s, err := Open(Options{Dir: dir, Clock: clock, Log: func(f string, a ...any) { logMu.Lock(); logs = append(logs, f); logMu.Unlock() }})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	later(t, s)
	if err := s.Engine().RunProgram("spaeter", model.RunThen); err != nil {
		t.Fatal(err)
	}
	clock.Advance(time.Minute)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.RunSaver(ctx, Pace{Trace: 10 * time.Millisecond}); close(done) }()
	for start := time.Now(); s.Written().TraceBytes == 0 && time.Since(start) < 5*time.Second; {
		time.Sleep(5 * time.Millisecond)
	}
	if s.Written().TraceBytes == 0 {
		t.Error("the ticker did not write the trace")
	}
	// a write that fails is said, and the saver goes on
	cur := s.trace.Current()
	_ = os.Remove(cur)
	_ = os.Mkdir(cur, 0o755)
	if err := s.Engine().RunProgram("spaeter", model.RunThen); err != nil {
		t.Fatal(err)
	}
	clock.Advance(time.Minute)
	for start := time.Now(); !strings.Contains(said(), "the run trace could not be written") && time.Since(start) < 5*time.Second; {
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done
	if !strings.Contains(said(), "the run trace could not be written") {
		t.Errorf("logs: %v", said())
	}
	_ = os.Remove(cur)
	// an entry that cannot be written as JSON
	s.Engine().ImportTrace([]engine.Run{{Seq: 1 << 40, Program: "spaeter", Event: &engine.Event{Value: math.Inf(1)}}})
	if err := s.saveTrace(true); err == nil {
		t.Error("an entry that is no JSON was written")
	}
	_ = s.Close()
	// a delay that cannot be written as JSON
	if err := s.writePending([]engine.Pending{{ID: 1, Value: math.Inf(1)}}, false, false); err == nil {
		t.Error("a delay that is no JSON was written")
	}
	// the old version's file: one that cannot be read is said; one that cannot be removed
	// after its entries were written is said by the write
	for i := range 2 {
		_ = os.Remove(fmt.Sprintf("%s.%d.gz", s.trace.Path, i))
	}
	old := s.tracePath()
	_ = os.Mkdir(old, 0o755)
	logMu.Lock()
	logs = nil
	logMu.Unlock()
	s = open()
	if !strings.Contains(said(), "the run trace could not be read") {
		t.Errorf("logs: %v", said())
	}
	_ = s.Close()
	_ = os.RemoveAll(old)
	for i := range 2 {
		_ = os.Remove(fmt.Sprintf("%s.%d.gz", s.trace.Path, i))
	}
	at := clock.Now().Add(-time.Hour).Format(time.RFC3339)
	_ = os.WriteFile(old, []byte(`{"seq":1,"program":"spaeter","time":"`+at+`","trigger":"user","block":1}`+"\n"), 0o600)
	s = open()
	_ = os.Remove(old)
	_ = os.MkdirAll(filepath.Join(old, "x"), 0o755)
	if err := s.saveTrace(false); err == nil {
		t.Error("an old file that cannot be removed is no error")
	}
	_ = s.Close()
	// an old file beside the new ones that cannot be removed: said at the start
	logMu.Lock()
	logs = nil
	logMu.Unlock()
	s = open()
	if !strings.Contains(said(), "the run trace's old file could not be removed") {
		t.Errorf("logs: %v", said())
	}
	_ = s.Close()
}
