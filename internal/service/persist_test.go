package service

import (
	"bytes"
	"encoding/json"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/openccu-lite/lite-addon-logic/internal/engine"
	"github.com/openccu-lite/lite-addon-logic/internal/model"
	"github.com/openccu-lite/lite-addon-logic/internal/store"
)

// The rules of what goes to storage when (saver.go), on a system like the one they were made
// for: device helpers on counters that report every few minutes, a computed value, a few
// variables, a program - with the saver's decisions taken on a clock the test moves.

const (
	// ChangesEvery is the default pace of changes that keep coming
	ChangesEvery = model.DefaultChangesMinutes * time.Minute
	climate      = "HmIP-RF/000B1B2C3D4E5F:1"
	meter        = helperPSM + "/ENERGY_COUNTER"
)

// saveRig is a service on a fake clock with the saver done by hand: step moves the clock and
// decides every five seconds what RunSaver would.
type saveRig struct {
	t       *testing.T
	dir     string
	clock   *engine.FakeClock
	s       *Service
	logs    *[]string
	pc      pacer
	regular time.Time
	// trace is when the run trace's next write is due (RunSaver's ticker)
	trace time.Time
	// reading is the meter's
	reading float64
}

func (r *saveRig) open() {
	r.t.Helper()
	var logs []string
	s, err := Open(Options{Dir: r.dir, Clock: r.clock, Location: time.UTC, Log: func(f string, a ...any) { logs = append(logs, f) }})
	if err != nil {
		r.t.Fatal(err)
	}
	s.OnChange(s.queue.Flush)
	r.s, r.logs, r.pc = s, &logs, pacer{}
	r.regular = r.clock.Now().Add(s.every(Pace{}))
}

// newSaveRig makes the system: an energy helper on a meter, the dew point of a climate sensor,
// a logic value a person sets, a number other software writes, an alarm, and a program that
// notes when the number is above 5. Storage has it all when it answers.
func newSaveRig(t *testing.T) *saveRig {
	t.Helper()
	r := &saveRig{t: t, dir: t.TempDir(), clock: engine.NewFakeClock(time.Date(2026, 11, 29, 8, 0, 0, 0, time.UTC)), reading: 1000}
	r.open()
	s := r.s
	must := func(_ any, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.CreateHelper(HelperInput{Kind: model.HelperEnergy, Channel: helperPSM, Unit: "Wh",
		Names: map[string]string{"total": "Zähler", "today": "Heute", "yesterday": "Gestern"}}, admin))
	tr, _ := model.ParseRef(climate + "/ACTUAL_TEMPERATURE")
	hr, _ := model.ParseRef(climate + "/HUMIDITY")
	must(s.CreateVariable(&model.Variable{Name: "Taupunkt", Type: model.VarNumber, Visible: true,
		Computed: &model.Computed{Function: model.FnDewPoint, Inputs: []model.Input{{Device: &tr}, {Device: &hr}}}}, nil, admin))
	must(s.CreateVariable(&model.Variable{Name: "Anwesenheit", Type: model.VarBool, Visible: true}, false, admin))
	must(s.CreateVariable(&model.Variable{Name: "Merker", Type: model.VarNumber, Visible: true}, 0.0, admin))
	must(s.CreateVariable(&model.Variable{Name: "Hoch", Type: model.VarBool, Visible: true}, false, admin))
	must(s.CreateVariable(&model.Variable{Name: "Wasser", Type: model.VarAlarm, Visible: true}, false, admin))
	must(s.CreateProgram(&model.Program{Name: "Merken", Active: true, Visible: true, Operable: true, Rules: []model.Rule{{
		When: &model.Condition{Op: model.All, Groups: []model.Group{{Op: model.All, Lines: []model.Line{{Variable: "merker", Op: model.OpGt, Value: 5.0, Trigger: model.TriggerChange}}}}},
		Then: []model.Action{{Kind: model.ActionVariable, Variable: "hoch", To: true}}}}}, admin))
	r.report()
	r.step(10 * time.Second)
	if w := s.Written(); w.StateFiles != 1 {
		t.Fatalf("after the first seconds: %+v", w)
	}
	return r
}

// report lets the meter and the climate sensor report: a little more energy, another climate.
func (r *saveRig) report() {
	r.reading += 0.5
	m, _ := model.ParseRef(meter)
	tr, _ := model.ParseRef(climate + "/ACTUAL_TEMPERATURE")
	hr, _ := model.ParseRef(climate + "/HUMIDITY")
	r.s.Engine().DeviceEvent(m, r.reading)
	r.s.Engine().DeviceEvent(tr, 18+float64(int(r.reading*2)%7)/2)
	r.s.Engine().DeviceEvent(hr, 50+float64(int(r.reading*2)%11))
}

// tick is the saver's look after five seconds.
func (r *saveRig) tick() {
	r.t.Helper()
	select {
	case <-r.s.SaveSoon():
		if err := r.s.SavePending(); err != nil {
			r.t.Fatal(err)
		}
	default:
	}
	now := r.clock.Now()
	if r.trace.IsZero() {
		r.trace = now.Add(TraceEvery)
	}
	if !now.Before(r.trace) {
		if err := r.s.saveTrace(false); err != nil {
			r.t.Fatal(err)
		}
		r.trace = now.Add(TraceEvery)
	}
	turn := !now.Before(r.regular)
	gap, settled := r.s.gap(Pace{}), traceSettle+time.Second
	if !r.pc.look(r.s.Engine().Urgency(), now, gap, settled) && !r.pc.due(now) && !turn {
		return
	}
	wrote, err := r.s.save(saveChanges)
	if err != nil {
		r.t.Fatal(err)
	}
	r.pc.done(now, wrote, 0)
	if turn {
		r.regular = now.Add(r.s.every(Pace{}))
	}
}

// step lets d pass, the devices reporting every three minutes.
func (r *saveRig) step(d time.Duration) {
	r.t.Helper()
	for end := r.clock.Now().Add(d); r.clock.Now().Before(end); {
		r.clock.Advance(5 * time.Second)
		if r.clock.Now().Unix()%180 == 0 {
			r.report()
		}
		r.tick()
	}
}

// cut is a power cut: what storage has at this moment, opened by a daemon that starts anew.
// (The rig itself goes on as if nothing had happened.)
func (r *saveRig) cut() *saveRig {
	r.t.Helper()
	c := &saveRig{t: r.t, dir: r.t.TempDir(), clock: engine.NewFakeClock(r.clock.Now().Add(2 * time.Minute)), reading: r.reading}
	r.s.Flush() // (the history's worker is not in the middle of a file)
	if err := os.CopyFS(c.dir, os.DirFS(r.dir)); err != nil {
		r.t.Fatal(err)
	}
	c.open()
	return c
}

func (r *saveRig) value(key string) any {
	r.t.Helper()
	v, ok := r.s.Engine().Value(key)
	if !ok {
		r.t.Fatalf("no variable %s", key)
	}
	return v
}

func (r *saveRig) set(key string, v any, src engine.Source) {
	r.t.Helper()
	if err := r.s.Engine().SetVariable(key, v, src); err != nil {
		r.t.Fatal(err)
	}
}

func (r *saveRig) writes() int { w := r.s.Written(); return w.StateFiles + w.DeltaRecords }

// A system whose state only moves by what comes back by itself - counters, a computed value -
// writes nothing between its regular turns: four small records a day and one for the day's
// turn, where every report used to be a whole state file within thirty seconds.
func TestIdleSystemWritesAtTheIntervalOnly(t *testing.T) {
	r := newSaveRig(t)
	before := r.s.Written()
	r.step(5*time.Hour + 59*time.Minute)
	if w := r.s.Written(); w != before {
		t.Fatalf("written in six hours without a change that must be kept: %+v, before %+v", w, before)
	}
	if u := r.s.Engine().Urgency(); u != engine.Later {
		t.Errorf("the urgency of counters and a computed value: %d", u)
	}
	r.step(2 * time.Minute)
	w := r.s.Written()
	if w.DeltaRecords != 1 || w.StateFiles != before.StateFiles || w.PendingFiles != before.PendingFiles {
		t.Fatalf("at the regular turn: %+v", w)
	}
	// the record holds the entries that differ and nothing else
	recs, _, _, err := store.ReadDelta(r.s.state.Path+".delta", r.s.saver.generation)
	if err != nil || len(recs) != 1 {
		t.Fatalf("%d records, %v", len(recs), err)
	}
	var rec map[string]map[string]json.RawMessage
	if err := json.Unmarshal(recs[0], &rec); err != nil {
		t.Fatal(err)
	}
	keys := []string{}
	for k := range rec["variables"] {
		keys = append(keys, k)
	}
	if len(keys) != 3 || rec["variables"]["zaehler"] == nil || rec["variables"]["heute"] == nil || rec["variables"]["taupunkt"] == nil || len(rec["programs"]) != 0 {
		t.Errorf("the record's entries: %v, programs %v", keys, rec["programs"])
	}
	if w.DeltaBytes > 600 {
		t.Errorf("the record has %d bytes", w.DeltaBytes)
	}
	// a whole day: the regular turns, and the day's turn of the helper soon after midnight
	r.step(18 * time.Hour)
	w = r.s.Written()
	if w.DeltaRecords != 5 || w.StateFiles != before.StateFiles {
		t.Errorf("after a day: %+v", w)
	}
	if got := r.cut().value("gestern"); got != r.value("gestern") || got == 0.0 {
		t.Errorf("yesterday's amount after a power cut past midnight: %v, the system has %v", got, r.value("gestern"))
	}
	// a turn with nothing to write writes nothing: no reports, no record
	n := r.writes()
	for i := 0; i < 2*6*720; i++ {
		r.clock.Advance(5 * time.Second)
		r.tick()
	}
	if got := r.writes(); got > n+2 { // (the turn after the last report, and midnight's)
		t.Errorf("%d writes in twelve hours in which nothing happened", got-n)
	}
}

// What must not be lost is on storage within seconds; what a program or other software changed
// too, unless that keeps happening; the rest waits - and goes along whenever something is
// written, as one moment's state.
func TestWhatIsWrittenWhen(t *testing.T) {
	r := newSaveRig(t)
	r.step(20 * time.Minute)
	n := r.writes()
	// a person's input: at once
	r.set("anwesenheit", true, engine.FromUser)
	if u := r.s.Engine().Urgency(); u != engine.Now {
		t.Errorf("a person's input: urgency %d", u)
	}
	r.step(5 * time.Second)
	if r.writes() != n+1 || r.cut().value("anwesenheit") != true {
		t.Errorf("a person's input is not on storage after five seconds (%d writes)", r.writes()-n)
	}
	// ... and with it the counter as it stood then: its amount and the reading it belongs to
	c := r.cut()
	if c.value("zaehler") != r.value("zaehler") {
		t.Errorf("the helper's amount was not written along: %v, the system has %v", c.value("zaehler"), r.value("zaehler"))
	}
	// a person's input right after it: half a minute after the last write (the pace the whole
	// state had before - an alarm that flaps does not write all the time)
	r.set("anwesenheit", false, engine.FromUser)
	r.step(5 * time.Second)
	if r.writes() != n+1 {
		t.Errorf("a second input right after the first was written at once")
	}
	r.step(NowEvery - 5*time.Second)
	if r.writes() != n+2 || r.cut().value("anwesenheit") != false {
		t.Errorf("the second input is not on storage after half a minute (%d writes)", r.writes()-n)
	}
	// an alarm that is triggered, and its acknowledge: at once
	r.step(time.Minute)
	r.set("wasser", true, engine.FromRPC)
	r.step(5 * time.Second)
	if in, _ := r.cut().s.Engine().Variable("wasser"); r.writes() != n+3 || in.Alarm == nil || in.Alarm.State != engine.AlarmOncoming {
		t.Errorf("a triggered alarm is not on storage (%d writes): %+v", r.writes()-n, in.Alarm)
	}
	// (triggered again it counts on: that is a change like any other)
	r.set("wasser", true, engine.FromRPC)
	if u := r.s.Engine().Urgency(); u != engine.Soon {
		t.Errorf("an alarm triggered again: urgency %d", u)
	}
	r.step(time.Minute)
	if r.writes() != n+3 {
		t.Errorf("an alarm triggered again was written at once")
	}
	if err := r.s.Engine().Acknowledge("wasser"); err != nil {
		t.Fatal(err)
	}
	r.step(5 * time.Second)
	if in, _ := r.cut().s.Engine().Variable("wasser"); r.writes() != n+4 || in.Value != false {
		t.Errorf("an acknowledged alarm is not on storage (%d writes): %+v", r.writes()-n, in)
	}
	// what other software changes: soon - but the last write is seconds ago, so at the slower pace
	r.set("merker", 1.0, engine.FromRPC)
	if u := r.s.Engine().Urgency(); u != engine.Soon {
		t.Errorf("a changed value: urgency %d", u)
	}
	r.step(time.Minute)
	if r.writes() != n+4 || r.cut().value("merker") != 0.0 {
		t.Errorf("a change right after a write was written at once (%d writes)", r.writes()-n)
	}
	r.step(ChangesEvery)
	if r.writes() != n+5 || r.cut().value("merker") != 1.0 {
		t.Errorf("the change is not on storage after the slower pace (%d writes)", r.writes()-n)
	}
	// after a quiet time a change is written within twenty seconds, and the truth of its line
	// with it (the program's run is in the trace in memory: it goes to storage with the trace's
	// next write, at the latest a quarter of an hour later)
	r.step(ChangesEvery)
	n = r.writes()
	r.set("merker", 7.0, engine.FromRPC)
	r.step(5 * time.Second)
	if r.writes() != n {
		t.Error("written before the change had settled")
	}
	r.step(15 * time.Second)
	c = r.cut()
	if r.writes() != n+1 || c.value("merker") != 7.0 || c.value("hoch") != true {
		t.Errorf("a change after a quiet time (%d writes): merker %v, hoch %v", r.writes()-n, c.value("merker"), c.value("hoch"))
	}
	if st, _ := c.s.Engine().Export(); !reflect.DeepEqual(st.Programs["merken"].Truth, []int8{1}) {
		t.Errorf("the line's truth after the cut: %+v", st.Programs["merken"])
	}
	if runs := c.s.Engine().Runs("merken"); len(runs) != 0 {
		t.Errorf("the run is in the trace on storage before the trace's write: %d", len(runs))
	}
	// the line is true on storage: the same value again is no change after the cut
	c.set("merker", 8.0, engine.FromRPC)
	if runs := c.s.Engine().Runs("merken"); len(runs) != 1 || !runs[0].Untriggered {
		t.Errorf("after the cut the line triggered although it was true before: %+v", runs)
	}
	// values that keep changing: one write per pace, not one per change
	n = r.writes()
	for i := 0; i < 60; i++ {
		r.set("merker", float64(10+i), engine.FromRPC)
		r.step(time.Minute)
	}
	if got := r.writes() - n; got < 3 || got > 5 {
		t.Errorf("%d writes in an hour of changes every minute", got)
	}
	// the same value written again changes only its time: that waits for the regular turn
	r.step(ChangesEvery)
	n = r.writes()
	r.set("merker", 69.0, engine.FromRPC)
	if u := r.s.Engine().Urgency(); u != engine.Later {
		t.Errorf("a write that changes nothing: urgency %d", u)
	}
	r.step(30 * time.Minute)
	if r.writes() != n {
		t.Errorf("a write that changed no value was written before the regular turn")
	}
}

// A power cut costs a device helper nothing: storage has the amount and the reading it belongs
// to from one moment, and the device's next report is counted from there.
func TestPowerCutHelperCountsOn(t *testing.T) {
	r := newSaveRig(t)
	r.step(6*time.Hour + time.Minute) // the regular turn
	r.step(3 * time.Hour)             // three hours of counting that storage does not have
	c := r.cut()
	if c.value("zaehler") == r.value("zaehler") {
		t.Fatal("storage has what was counted since the regular turn: the test measures nothing")
	}
	if h := c.s.Engine().Helpers()[0].State; !h.Seen || h.Old >= r.reading {
		t.Errorf("the reading on storage: %+v, the meter is at %v", h, r.reading)
	}
	// the meter's next report, to both
	r.report()
	c.reading = r.reading - 0.5
	c.report()
	for _, k := range []string{"zaehler", "heute"} {
		if c.value(k) != r.value(k) {
			t.Errorf("%s after the cut and the next report: %v, without the cut %v", k, c.value(k), r.value(k))
		}
	}
	if dew := c.value("taupunkt"); dew != r.value("taupunkt") {
		t.Errorf("the computed value after the cut and the next report: %v, without the cut %v", dew, r.value("taupunkt"))
	}
}

// A stop loses nothing, whatever was waiting: the state file holds everything in one, a
// version before the changes' file reads it, and a stop with nothing to write writes nothing.
func TestCleanStopKeepsEverything(t *testing.T) {
	r := newSaveRig(t)
	r.step(20 * time.Minute)
	r.set("merker", 7.0, engine.FromRPC)
	r.step(20 * time.Second)
	r.step(40 * time.Minute) // counted and computed since, written nowhere
	if err := r.s.Engine().RunProgram("merken", model.RunThen); err != nil {
		t.Fatal(err)
	}
	want, _ := r.s.Engine().Export()
	if r.s.saver.delta.Size() == 0 {
		t.Fatal("nothing was appended: the test measures nothing")
	}
	if err := r.s.Close(); err != nil {
		t.Fatal(err)
	}
	state := r.s.state.Path
	if _, err := os.Stat(state + ".delta"); err == nil {
		t.Error("the changes' file is still there after the stop")
	}
	for _, f := range []string{state + ".1", state + ".delta.1"} {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("the generation before: %v", err)
		}
	}
	// what a version before the changes' file reads: the state file alone
	b, _ := os.ReadFile(state)
	old, err := engine.UnmarshalState(b)
	if err != nil || old.Generation == "" {
		t.Fatalf("the state file: %v, generation %q", err, old.Generation)
	}
	old.Generation = ""
	if !reflect.DeepEqual(old.Variables, want.Variables) || !reflect.DeepEqual(old.Programs, want.Programs) {
		t.Errorf("the state file after the stop is not the state:\n%+v\n%+v", old, want)
	}
	r.open()
	if got, _ := r.s.Engine().Export(); !reflect.DeepEqual(got.Variables, want.Variables) || !reflect.DeepEqual(got.Programs, want.Programs) {
		t.Errorf("after the restart:\n%+v\nbefore:\n%+v", got, want)
	}
	if len(r.s.Engine().Runs("merken")) != 2 {
		t.Errorf("the trace after the restart: %d runs", len(r.s.Engine().Runs("merken")))
	}
	// a start changes nothing, and neither does the stop after it
	r.step(time.Minute)
	if w := r.s.Written(); w.StateFiles+w.DeltaRecords != 0 {
		t.Errorf("a start wrote the state: %+v", w)
	}
	before, _ := os.Stat(state)
	if err := r.s.Close(); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.Stat(state); !os.SameFile(before, after) {
		t.Error("a stop with nothing to write wrote the state file")
	}
	if w := r.s.Written(); w.StateFiles != 0 {
		t.Errorf("written at the stop: %+v", w)
	}
}

// What a power cut can leave on storage, and what a start makes of it.
func TestStateAfterACut(t *testing.T) {
	r := newSaveRig(t)
	r.step(20 * time.Minute)
	state := r.s.state.Path
	r.set("merker", 1.0, engine.FromUser)
	r.step(NowEvery)
	r.set("merker", 2.0, engine.FromUser)
	r.step(NowEvery)
	whole, _ := os.ReadFile(state + ".delta")
	if bytes.Count(whole, []byte("\n")) != 2 {
		t.Fatalf("%d records", bytes.Count(whole, []byte("\n")))
	}

	t.Run("the last record cut short", func(t *testing.T) {
		c := &saveRig{t: t, dir: t.TempDir(), clock: engine.NewFakeClock(r.clock.Now())}
		_ = os.CopyFS(c.dir, os.DirFS(r.dir))
		_ = os.WriteFile(filepath.Join(c.dir, "state", "state.json.delta"), whole[:len(whole)-9], 0o600)
		c.open()
		if c.value("merker") != 1.0 {
			t.Errorf("merker: %v", c.value("merker"))
		}
		if !strings.Contains(strings.Join(*c.logs, "\n"), "was not written whole") || c.s.Notices().State != "" {
			t.Errorf("logs: %v, notice %q", *c.logs, c.s.Notices().State)
		}
		// the next change follows the whole record
		c.set("merker", 3.0, engine.FromUser)
		c.step(NowEvery)
		if c2 := c.cut(); c2.value("merker") != 3.0 {
			t.Errorf("after the next change: %v", c2.value("merker"))
		}
	})

	t.Run("the state file written anew, the changes of the one before still beside it", func(t *testing.T) {
		c := r.cut()
		c.set("merker", 4.0, engine.FromUser)
		if err := c.s.SaveState(true); err != nil {
			t.Fatal(err)
		}
		// (the cut came between the state file and the rotation of the changes, which say 1 and 2)
		_ = os.WriteFile(c.s.state.Path+".delta", whole, 0o600)
		c.set("merker", 5.0, engine.FromUser)
		c2 := c.cut()
		if c2.value("merker") != 4.0 {
			t.Errorf("records of another generation were taken: %v", c2.value("merker"))
		}
		c2.set("merker", 6.0, engine.FromUser)
		c2.step(NowEvery)
		if c3 := c2.cut(); c3.value("merker") != 6.0 {
			t.Errorf("a record after those of another generation: %v", c3.value("merker"))
		}
	})

	t.Run("a damaged state file", func(t *testing.T) {
		c := r.cut()
		// a whole write, changes after it, then the card loses the state file
		c.set("merker", 4.0, engine.FromUser)
		if err := c.s.SaveState(true); err != nil {
			t.Fatal(err)
		}
		c.set("merker", 5.0, engine.FromUser)
		c.step(NowEvery)
		_ = os.WriteFile(c.s.state.Path, []byte(`{"variables":{"merker"`), 0o600)
		c2 := c.cut()
		// the one before, with what was appended to it: the state as the whole write found it
		if c2.value("merker") != 2.0 {
			t.Errorf("merker: %v", c2.value("merker"))
		}
		if !strings.Contains(c2.s.Notices().State, "the one before it was used") {
			t.Errorf("notice: %q", c2.s.Notices().State)
		}
		// the next write is a whole one: the damaged file is gone
		c2.step(NowEvery)
		if w := c2.s.Written(); w.StateFiles != 1 {
			t.Errorf("written: %+v", w)
		}
		if b, _ := os.ReadFile(c2.s.state.Path); !json.Valid(b) {
			t.Error("the state file is still damaged")
		}
		c3 := c2.cut()
		if c3.value("merker") != 2.0 || c3.s.Notices().State != "" {
			t.Errorf("after the repair: %v, %q", c3.value("merker"), c3.s.Notices().State)
		}
		// both damaged: default values, said
		_ = os.WriteFile(c3.s.state.Path, []byte("{"), 0o600)
		_ = os.WriteFile(c3.s.state.Path+".1", []byte("{"), 0o600)
		c4 := c3.cut()
		if c4.value("merker") != 0.0 || !strings.Contains(c4.s.Notices().State, "default values") {
			t.Errorf("both damaged: %v, %q", c4.value("merker"), c4.s.Notices().State)
		}
		c4.step(NowEvery)
		if w := c4.s.Written(); w.StateFiles != 1 {
			t.Errorf("written after both were damaged: %+v", w)
		}
	})

	t.Run("changes that cannot be read", func(t *testing.T) {
		c := r.cut()
		p := c.s.state.Path + ".delta"
		_ = os.Remove(p)
		_ = os.Mkdir(p, 0o755)
		c2 := c.cut()
		if c2.value("merker") != 0.0 || !strings.Contains(strings.Join(*c2.logs, "\n"), "changes beside the state file cannot be read") {
			t.Errorf("merker %v, logs %v", c2.value("merker"), *c2.logs)
		}
		// and not written: said, and what changed stays to be written
		c2.set("merker", 9.0, engine.FromUser)
		if _, err := c2.s.save(saveChanges); err == nil {
			t.Error("a record was appended to a folder")
		}
		_ = os.Remove(c2.s.state.Path + ".delta")
		if wrote, err := c2.s.save(saveChanges); err != nil || !wrote {
			t.Errorf("the write after the failed one: %v %v", wrote, err)
		}
		if c3 := c2.cut(); c3.value("merker") != 9.0 {
			t.Errorf("after the failed write and the next: %v", c3.value("merker"))
		}
		// a record that is no such record (another version's) is left out
		if _, err := c2.s.saver.delta.Append(c2.s.saver.generation, []byte(`[1,2]`)); err != nil {
			t.Fatal(err)
		}
		if c3 := c2.cut(); c3.value("merker") != 9.0 {
			t.Errorf("with a record of another kind: %v", c3.value("merker"))
		}
	})
}

// A state file of the version before the changes' file (no generation; the delays and, older
// still, the logged changes in it) is read as it is, with the one before it as the fallback;
// the first write is a whole one.
func TestStateOfTheVersionBefore(t *testing.T) {
	r := newSaveRig(t)
	state := r.s.state.Path
	old := func(merker float64) []byte {
		return []byte(`{"variables":{"anwesenheit":{"value":true,"time":"2026-11-28T10:00:00+01:00","since":"2026-11-28T10:00:00+01:00"},` +
			`"merker":{"value":` + string(rune('0'+int(merker))) + `},"zaehler":{"value":12.5,"helper":{"old":900,"seen":true}},"heute":{"value":2.5},` +
			`"wasser":{"value":true,"alarm":{"state":1,"count":2,"first":"2026-11-28T09:00:00+01:00","trigger":"x"}}},` +
			`"programs":{"merken":{"conditions":"0000000000000000","truth":[1]}},` +
			`"pending":[{"id":3,"due":"2026-11-30T09:30:00+01:00","set":"2026-11-29T08:00:00+01:00","program":"merken","rule":0,"action":{"kind":"variable","variable":"hoch","to":true,"after":"1h"},"index":1}]}`)
	}
	write := func(dir string, files map[string][]byte) {
		for name, b := range files {
			p := filepath.Join(dir, "state", name)
			_ = os.Remove(p)
			if b != nil {
				if err := os.WriteFile(p, b, 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	// (the rig's own files of this version go: the folder is the old version's)
	c := &saveRig{t: t, dir: t.TempDir(), clock: engine.NewFakeClock(r.clock.Now()), reading: 1000}
	_ = os.CopyFS(c.dir, os.DirFS(r.dir))
	write(c.dir, map[string][]byte{"state.json": old(2), "state.json.1": old(1), "state.json.delta": nil, "state.json.delta.1": nil, "pending.json": nil})
	c.open()
	if c.value("merker") != 2.0 || c.value("anwesenheit") != true || c.value("zaehler") != 12.5 {
		t.Errorf("values: %v %v %v", c.value("merker"), c.value("anwesenheit"), c.value("zaehler"))
	}
	if in, _ := c.s.Engine().Variable("wasser"); in.Alarm == nil || in.Alarm.Count != 2 {
		t.Errorf("the alarm: %+v", in.Alarm)
	}
	if h := c.s.Engine().Helpers()[0].State; h.Old != 900 || !h.Seen {
		t.Errorf("the helper: %+v", h)
	}
	if n := len(c.s.Engine().PendingActions()); n != 1 {
		t.Errorf("%d delayed activities from the state file", n)
	}
	// the first look writes the whole file, with a generation; the old one is the one before
	c.step(5 * time.Second)
	if w := c.s.Written(); w.StateFiles != 1 || w.DeltaRecords != 0 {
		t.Errorf("written: %+v", w)
	}
	b, _ := os.ReadFile(state2(c))
	if st, err := engine.UnmarshalState(b); err != nil || st.Generation == "" {
		t.Errorf("the new state file: %v", err)
	}
	if b, _ := os.ReadFile(state2(c) + ".1"); !bytes.Equal(b, old(2)) {
		t.Error("the file before is not the old version's state file")
	}
	_ = state
	// the old version's fallback: its state.json damaged, its state.json.1 whole
	d := &saveRig{t: t, dir: t.TempDir(), clock: engine.NewFakeClock(r.clock.Now()), reading: 1000}
	_ = os.CopyFS(d.dir, os.DirFS(r.dir))
	write(d.dir, map[string][]byte{"state.json": []byte(`{"variables":`), "state.json.1": old(1), "state.json.delta": nil, "state.json.delta.1": nil})
	d.open()
	if d.value("merker") != 1.0 || d.s.Notices().State == "" {
		t.Errorf("the old version's file before: %v, %q", d.value("merker"), d.s.Notices().State)
	}
}

func state2(r *saveRig) string { return r.s.state.Path }

// The changes' file does not grow without end: past its limit the state is written whole and
// the file starts anew.
func TestChangesGrowIntoAWholeState(t *testing.T) {
	r := newSaveRig(t)
	if _, err := r.s.CreateVariable(&model.Variable{Name: "Text", Type: model.VarString, Visible: true}, "", admin); err != nil {
		t.Fatal(err)
	}
	r.step(10 * time.Second)
	before := r.s.Written()
	limit := deltaLimit(r.s.saver.fullSize)
	if limit != 64<<10 || deltaLimit(100<<10) != 200<<10 {
		t.Fatalf("limit: %d, %d", limit, deltaLimit(100<<10))
	}
	// (text that does not compress: the records are packed)
	rng := rand.New(rand.NewSource(1))
	letters := make([]byte, 5000)
	for i := range letters {
		letters[i] = byte('a' + rng.Intn(26))
	}
	text := string(letters)
	for i := 0; r.s.Written().StateFiles == before.StateFiles; i++ {
		if i > 20 {
			t.Fatalf("no whole state after %d records: %+v", i, r.s.Written())
		}
		r.set("text", text+string(rune('a'+i)), engine.FromUser)
		r.step(NowEvery)
		if size := r.s.saver.delta.Size(); size > limit {
			t.Fatalf("the changes' file has %d bytes", size)
		}
	}
	w := r.s.Written()
	if n := w.DeltaRecords - before.DeltaRecords; n < 10 || r.s.saver.delta.Size() != 0 {
		t.Errorf("%d records before the whole state; the file has %d bytes after it", n, r.s.saver.delta.Size())
	}
	if c := r.cut(); c.value("text") != r.value("text") {
		t.Error("the value after the whole write")
	}
}

// The pacer's decisions.
func TestPacer(t *testing.T) {
	t0 := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	gap, settled := 15*time.Minute, traceSettle+time.Second
	for name, c := range map[string]struct {
		last  time.Duration // ago; 0: never
		u     engine.Urgency
		write bool
		at    time.Duration // from now; 0: nothing planned
	}{
		"nothing":                  {0, engine.Clean, false, 0},
		"later waits for the turn": {time.Hour, engine.Later, false, 0},
		"now":                      {time.Minute, engine.Now, true, 0},
		"now, never written":       {0, engine.Now, true, 0},
		"now after a write":        {10 * time.Second, engine.Now, false, 20 * time.Second},
		"soon, never written":      {0, engine.Soon, false, settled},
		"soon after a quiet time":  {gap, engine.Soon, false, settled},
		"soon after a write":       {time.Minute, engine.Soon, false, 14 * time.Minute},
	} {
		p := pacer{}
		if c.last > 0 {
			p.last = t0.Add(-c.last)
		}
		write := p.look(c.u, t0, gap, settled)
		if write != c.write || (c.at == 0) != p.at.IsZero() || (c.at != 0 && !p.at.Equal(t0.Add(c.at))) {
			t.Errorf("%s: %v, planned for %v", name, write, p.at.Sub(t0))
		}
	}
	// a planned write is due when its time has come, and an earlier plan wins
	p := pacer{}
	p.plan(t0.Add(time.Minute))
	p.plan(t0.Add(time.Hour))
	if p.due(t0) || !p.due(t0.Add(time.Minute)) {
		t.Errorf("planned for %v", p.at.Sub(t0))
	}
	// a write that went well is the last one, and nothing is planned any more
	p.done(t0, true, 0)
	if !p.last.Equal(t0) || !p.at.IsZero() {
		t.Errorf("after a write: %+v", p)
	}
	// a turn that wrote nothing keeps the last write
	p.done(t0.Add(time.Hour), false, 0)
	if !p.last.Equal(t0) || !p.at.IsZero() {
		t.Errorf("after a turn that wrote nothing: %+v", p)
	}
	// a failed write is tried again
	p.done(t0, false, time.Minute)
	if !p.at.Equal(t0.Add(time.Minute)) {
		t.Errorf("after a failed write: %+v", p)
	}
}

// The interval of the regular write is the settings'; the pace for changes never longer.
func TestSaveInterval(t *testing.T) {
	s, _ := open(t, t.TempDir())
	// (every change of the settings is an entry of the history, written in the background: the
	// folder is not removed under its worker)
	defer s.Close()
	if s.every(Pace{}) != 6*time.Hour || s.gap(Pace{}) != ChangesEvery {
		t.Errorf("defaults: %v, %v", s.every(Pace{}), s.gap(Pace{}))
	}
	<-s.paceChanged // (the start's)
	if err := s.SetSettings(model.Settings{SaveMinutes: 5}, admin); err != nil {
		t.Fatal(err)
	}
	select {
	case <-s.paceChanged:
	default:
		t.Error("the saver was not told")
	}
	if s.every(Pace{}) != 5*time.Minute || s.gap(Pace{}) != 5*time.Minute {
		t.Errorf("five minutes: %v, %v", s.every(Pace{}), s.gap(Pace{}))
	}
	if s.every(Pace{Every: time.Second}) != time.Second || s.gap(Pace{Gap: time.Hour}) != time.Hour || s.gap(Pace{Every: time.Second}) != time.Second {
		t.Error("a pace given is not taken")
	}
	// the pace of changes that keep coming is a setting of its own - never longer than the interval
	for _, c := range []struct {
		save, changes int
		every, gap    time.Duration
	}{
		{0, 5, 6 * time.Hour, 5 * time.Minute},
		{0, 60, 6 * time.Hour, time.Hour},
		{30, 60, 30 * time.Minute, 30 * time.Minute},
		{720, 1, 12 * time.Hour, time.Minute},
	} {
		if err := s.SetSettings(model.Settings{SaveMinutes: c.save, ChangesMinutes: c.changes}, admin); err != nil {
			t.Fatal(err)
		}
		if s.every(Pace{}) != c.every || s.gap(Pace{}) != c.gap {
			t.Errorf("save %d, changes %d: every %v, gap %v", c.save, c.changes, s.every(Pace{}), s.gap(Pace{}))
		}
	}
	if err := s.SetSettings(model.Settings{ChangesMinutes: 1441}, admin); codeOf(err) != "invalid" {
		t.Errorf("changes of more than a day: %v", err)
	}
	if err := s.SetSettings(model.Settings{SaveMinutes: 1441}, admin); codeOf(err) != "invalid" {
		t.Errorf("more than a day: %v", err)
	}
}

// A variable or a program that is removed goes from storage with the next record, and comes
// back from nowhere: the record says so, and a start takes it.
func TestRemovedEntriesLeaveStorage(t *testing.T) {
	r := newSaveRig(t)
	r.step(time.Minute)
	if err := r.s.DeleteProgram("merken", admin); err != nil {
		t.Fatal(err)
	}
	if err := r.s.DeleteVariable("hoch", admin); err != nil {
		t.Fatal(err)
	}
	r.step(NowEvery)
	recs, _, _, err := store.ReadDelta(r.s.state.Path+".delta", r.s.saver.generation)
	if err != nil || len(recs) == 0 {
		t.Fatalf("%d records, %v", len(recs), err)
	}
	last := string(recs[len(recs)-1])
	if !strings.Contains(last, `"hoch":null`) || !strings.Contains(last, `"merken":null`) {
		t.Errorf("the record does not say what is gone: %s", last)
	}
	c := r.cut()
	if _, ok := c.s.saver.vars["hoch"]; ok || c.s.saver.progs["merken"] != nil {
		t.Errorf("storage still has what was removed: %v %v", c.s.saver.vars["hoch"], c.s.saver.progs["merken"])
	}
	// nothing differs after the start: nothing is written
	c.step(time.Minute)
	if w := c.s.Written(); w.StateFiles+w.DeltaRecords != 0 {
		t.Errorf("written after the start: %+v", w)
	}
	// a record applies to a state that has nothing yet, too
	var st engine.State
	deltaRecord{Variables: map[string]*engine.VariableState{"a": {Value: 1.0}, "b": nil},
		Programs: map[string]*engine.ProgramState{"p": {Truth: []int8{1}}, "q": nil}}.apply(&st)
	if len(st.Variables) != 1 || st.Variables["a"].Value != 1.0 || len(st.Programs) != 1 || st.Programs["p"].Truth[0] != 1 {
		t.Errorf("applied to an empty state: %+v", st)
	}
}

// A state that cannot be written is said - whole or in part - and nothing is forgotten: the
// next turn writes what the failed one could not.
func TestStateThatCannotBeWritten(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root writes anywhere")
	}
	r := newSaveRig(t)
	r.step(time.Minute)
	dir := filepath.Dir(r.s.state.Path)
	r.set("merker", 3.0, engine.FromUser)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o755)
	if wrote, err := r.s.save(saveWhole); err == nil || wrote {
		t.Errorf("a whole state into a folder that cannot be written: %v %v", wrote, err)
	}
	if wrote, err := r.s.save(saveChanges); err == nil || wrote {
		t.Errorf("a change into a folder that cannot be written: %v %v", wrote, err)
	}
	if c := r.cut(); c.value("merker") != 0.0 {
		t.Fatalf("storage has the value although nothing could be written: %v", c.value("merker"))
	}
	_ = os.Chmod(dir, 0o755)
	if wrote, err := r.s.save(saveChanges); err != nil || !wrote {
		t.Errorf("the next turn: %v %v", wrote, err)
	}
	if c := r.cut(); c.value("merker") != 3.0 {
		t.Errorf("after the next turn: %v", c.value("merker"))
	}
	// a value JSON cannot say is no state to write (no variable has one)
	if _, _, err := entries(engine.State{Variables: map[string]engine.VariableState{"x": {Value: func() {}}}}); err == nil {
		t.Error("a function as a value")
	}
}

// The pace of changes that keep coming follows the setting: with five minutes a value that
// changes every minute is on storage every five, with an hour once an hour - and a change after
// a quiet time within twenty seconds either way.
func TestChangesPaceIsASetting(t *testing.T) {
	for _, minutes := range []int{5, 60} {
		r := newSaveRig(t)
		if err := r.s.SetSettings(model.Settings{ChangesMinutes: minutes}, admin); err != nil {
			t.Fatal(err)
		}
		pace := time.Duration(minutes) * time.Minute
		r.step(pace + time.Minute) // (the settings' own write is behind)
		n := r.writes()
		r.set("merker", 1.0, engine.FromRPC)
		r.step(20 * time.Second)
		if r.writes() != n+1 || r.cut().value("merker") != 1.0 {
			t.Errorf("%d min: a change after a quiet time is not on storage after twenty seconds (%d writes)", minutes, r.writes()-n)
		}
		n = r.writes()
		for i := 0; i < 120; i++ {
			r.set("merker", float64(10+i), engine.FromRPC)
			r.step(time.Minute)
		}
		want := int(2 * time.Hour / pace)
		if got := r.writes() - n; got < want-1 || got > want+1 {
			t.Errorf("%d min: %d writes in two hours of changes every minute, about %d expected", minutes, got, want)
		}
		// what a power cut costs: never more than the pace
		c := r.cut()
		if behind := r.value("merker").(float64) - c.value("merker").(float64); behind < 0 || behind > float64(minutes) {
			t.Errorf("%d min: storage is %v changes (minutes) behind", minutes, behind)
		}
	}
}

// A power cut at any moment costs at most the last quarter of an hour of the run trace (it
// lives in memory and goes to storage every TraceEvery), and nothing of the delayed activities
// or of what a person entered: those are on storage within seconds, as before.
func TestAPowerCutCostsAtMostAQuarterHourOfTheTrace(t *testing.T) {
	r := newSaveRig(t)
	later(t, r.s)
	r.step(10 * time.Second)
	cuts := map[int]bool{3: true, 14: true, 16: true, 31: true, 44: true, 45: true, 59: true}
	for m := 1; m <= 60; m++ {
		// a run a minute that sets a delay, a value a person enters, a number other software writes
		if err := r.s.Engine().RunProgram("spaeter", model.RunThen); err != nil {
			t.Fatal(err)
		}
		r.set("anwesenheit", m%2 == 0, engine.FromUser)
		r.set("merker", float64(m), engine.FromRPC)
		r.step(time.Minute)
		if !cuts[m] {
			continue
		}
		now := r.clock.Now()
		// the delays: storage has exactly the engine's
		stored, ok := storedPending(r.dir)
		want := r.s.Engine().PendingActions()
		if !ok || len(stored) != len(want) {
			t.Fatalf("minute %d: storage has %d delays, the engine %d", m, len(stored), len(want))
		}
		for i := range want {
			if stored[i].ID != want[i].ID || !stored[i].Due.Equal(want[i].Due) {
				t.Errorf("minute %d: delay %d on storage %+v, in the engine %+v", m, i, stored[i], want[i])
			}
		}
		c := r.cut()
		// what a person entered
		if c.value("anwesenheit") != (m%2 == 0) {
			t.Errorf("minute %d: the value a person entered is lost", m)
		}
		// the trace: whole up to at most TraceEvery (and the settling) before the cut
		have := c.s.Engine().Trace(0)
		all := r.s.Engine().Trace(0)
		var newest time.Time
		for i, run := range have {
			if run.Delayed && run.Steps[0].What == engine.StepDropped {
				have = have[:i] // (the cut's own: delays that came due while it was "off")
				break
			}
			if run.Seq != all[i].Seq {
				t.Fatalf("minute %d: entry %d is %d on storage, %d in memory", m, i, run.Seq, all[i].Seq)
			}
			newest = run.Time
		}
		lost := now.Sub(newest)
		if len(have) == 0 {
			lost = now.Sub(all[0].Time)
		}
		if lost > TraceEvery+traceSettle+time.Minute {
			t.Errorf("minute %d: the trace on storage ends %v before the cut (%d of %d entries)", m, lost, len(have), len(all))
		}
		if m >= 16 && len(have) == 0 {
			t.Errorf("minute %d: nothing of the trace on storage", m)
		}
		// the numbers go on after the newest entry a delay names: none is given twice
		if err := c.s.Engine().RunProgram("spaeter", model.RunThen); err != nil {
			t.Fatal(err)
		}
		back := c.s.Engine().Trace(0)
		maxRun := uint64(0)
		for _, p := range stored {
			maxRun = max(maxRun, p.Run)
		}
		if seq := back[len(back)-1].Seq; seq <= maxRun {
			t.Errorf("minute %d: the new entry has number %d, a delay names %d", m, seq, maxRun)
		}
		_ = c.s.Close()
	}
	// and a stop loses nothing of it
	all := r.s.Engine().Trace(0)
	if err := r.s.Close(); err != nil {
		t.Fatal(err)
	}
	r.open()
	if back := r.s.Engine().Trace(0); len(back) != len(all) || back[len(back)-1].Seq != all[len(all)-1].Seq {
		t.Errorf("after a stop: %d entries, before it %d", len(back), len(all))
	}
}

// The delays' records: what came and what went, read back at a start; past the limit the whole
// file again; a record cut short by a power cut is left out, and the next one follows the whole
// ones.
func TestPendingRecords(t *testing.T) {
	r := newSaveRig(t)
	later(t, r.s)
	file := r.s.pendingPath()
	read := func() pendingFile {
		t.Helper()
		var f pendingFile
		b, _ := os.ReadFile(file)
		if err := json.Unmarshal(b, &f); err != nil {
			t.Fatal(err)
		}
		return f
	}
	gen := read().Generation
	if gen == "" {
		t.Fatal("no generation in the file")
	}
	before := r.s.Written()
	for i := 0; i < 3; i++ {
		if err := r.s.Engine().RunProgram("spaeter", model.RunThen); err != nil {
			t.Fatal(err)
		}
		r.step(5 * time.Second)
	}
	if f := read(); f.Generation != gen || len(f.Pending) != 0 {
		t.Errorf("the file was written anew: %+v", f)
	}
	if w := r.s.Written(); w.PendingFiles-before.PendingFiles != 3 {
		t.Errorf("%d writes for three delays", w.PendingFiles-before.PendingFiles)
	}
	if l, _ := storedPending(r.dir); len(l) != 3 {
		t.Fatalf("storage has %d delays", len(l))
	}
	// one is cancelled, the others come due: records of their numbers
	r.s.Engine().CancelPending(r.s.Engine().PendingActions()[0].ID)
	r.step(5 * time.Second)
	if l, _ := storedPending(r.dir); len(l) != 2 {
		t.Errorf("after the cancel: %d", len(l))
	}
	r.step(time.Minute)
	if l, _ := storedPending(r.dir); len(l) != 0 {
		t.Errorf("after they came due: %d", len(l))
	}
	// a record cut short: dropped and said, the next one follows the whole ones
	if err := r.s.Engine().RunProgram("spaeter", model.RunThen); err != nil {
		t.Fatal(err)
	}
	r.step(5 * time.Second)
	f, err := os.OpenFile(file+".delta", os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(gen + ` 00000000 {"set":[{"id":99`)
	f.Close()
	var said []string
	l, _ := (&Service{o: Options{Dir: r.dir, Log: func(f string, a ...any) { said = append(said, f) }}}).loadPending()
	if !strings.Contains(strings.Join(said, "\n"), "the last change of the delayed activities was not written whole") {
		t.Errorf("logs: %v", said)
	}
	if len(l) != 1 {
		t.Errorf("after the cut: %d delays", len(l))
	}
	if err := r.s.Engine().RunProgram("spaeter", model.RunThen); err != nil {
		t.Fatal(err)
	}
	r.step(5 * time.Second)
	if l, _ := storedPending(r.dir); len(l) != 2 {
		t.Errorf("a record after the cut one: %d", len(l))
	}
	r.step(time.Minute)
	// records of another generation, or that are no record, count for nothing
	_ = os.WriteFile(file+".delta", []byte("other 00000000 {}\n"), 0o600)
	if l, _ := storedPending(r.dir); len(l) != 0 {
		t.Errorf("another generation's record: %d", len(l))
	}
	d := store.Delta{Path: file + ".delta"}
	if _, err := d.Append(gen, []byte(`{"set":"x"}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Append(gen, []byte(`{"set":[{"id":"x"}]}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Append(gen, []byte(`z!!!`)); err != nil {
		t.Fatal(err)
	}
	if l, _ := storedPending(r.dir); len(l) != 0 {
		t.Errorf("records that are none: %d", len(l))
	}
	_ = os.Remove(file + ".delta")
	_ = os.Mkdir(file+".delta", 0o755)
	if l, ok := storedPending(r.dir); !ok || len(l) != 0 {
		t.Errorf("a file of records nobody can read: %d, %v", len(l), ok)
	}
	_ = os.Remove(file + ".delta")
	// past the limit the whole file again, and the records start anew
	if pendingLimit(0) != 32<<10 || pendingLimit(100<<10) != 200<<10 {
		t.Errorf("limit: %d, %d", pendingLimit(0), pendingLimit(100<<10))
	}
	whole := r.s.Written().PendingBytes
	for i := 0; read().Generation == gen; i++ {
		if i > 400 {
			t.Fatalf("no whole file after %d records", i)
		}
		if err := r.s.Engine().RunProgram("spaeter", model.RunThen); err != nil {
			t.Fatal(err)
		}
		r.step(5 * time.Second)
	}
	if st, _ := os.Stat(file + ".delta"); st.Size() != 0 {
		t.Errorf("the records after the whole file: %d bytes", st.Size())
	}
	if r.s.Written().PendingBytes-whole > 2*pendingLimit(0) {
		t.Errorf("%d bytes for the delays", r.s.Written().PendingBytes-whole)
	}
	if l, _ := storedPending(r.dir); len(l) != len(r.s.Engine().PendingActions()) {
		t.Errorf("after the whole file: %d, the engine %d", len(l), len(r.s.Engine().PendingActions()))
	}
	// the stop writes the whole file when records were appended, and nothing when none were
	if err := r.s.Engine().RunProgram("spaeter", model.RunThen); err != nil {
		t.Fatal(err)
	}
	r.step(5 * time.Second)
	gen = read().Generation
	if err := r.s.Close(); err != nil {
		t.Fatal(err)
	}
	if read().Generation == gen {
		t.Error("the stop did not write the whole file")
	}
	// (a start numbers the delays anew: the first write after it is of all of them)
	r.clock.Advance(2 * time.Minute)
	r.open()
	_ = r.s.Close()
	r.open()
	if err := r.s.Close(); err != nil || r.s.Written().PendingFiles != 0 {
		t.Errorf("a stop with nothing to write wrote the delays: %v %+v", err, r.s.Written())
	}
	// a file of a version before (no generation) is read, and the next write is whole
	_ = os.WriteFile(file, []byte(`{"pending":[]}`+"\n"), 0o600)
	r.open()
	if err := r.s.Engine().RunProgram("spaeter", model.RunThen); err != nil {
		t.Fatal(err)
	}
	r.step(5 * time.Second)
	if f := read(); f.Generation == "" || len(f.Pending) != 1 {
		t.Errorf("after the old version's file: %+v", f)
	}
	_ = r.s.Close()
}

// Short delays (set to run out within ShortDelay) are not written while the addon runs: after a
// power cut they would be past due anyway. A long one is on storage, and stays right when a
// short one of the same target comes, ends it and goes; the stop writes them all.
func TestShortDelaysAreNotWritten(t *testing.T) {
	r := newSaveRig(t)
	later(t, r.s) // (one minute: as long as ShortDelay, written)
	must := func(_ any, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	prog := func(name string, after time.Duration, cancel bool) {
		must(r.s.CreateProgram(&model.Program{Name: name, Active: true, Visible: true, Operable: true, Rules: []model.Rule{{
			When: &model.Condition{Op: model.All, Groups: []model.Group{}}, CancelPending: cancel,
			Then: []model.Action{{Kind: model.ActionVariable, Variable: "licht", To: true, After: model.Duration(after)}}}}}, admin))
	}
	prog("Kurz", 30*time.Second, false)
	prog("Lang", 5*time.Minute, false)
	prog("Ende", 20*time.Second, true)
	run := func(key string) {
		t.Helper()
		if err := r.s.Engine().RunProgram(key, model.RunThen); err != nil {
			t.Fatal(err)
		}
	}
	stored := func() map[string]int {
		t.Helper()
		l, _ := storedPending(r.dir)
		out := map[string]int{}
		for _, p := range l {
			out[p.Program]++
		}
		return out
	}
	if ShortDelay != time.Minute || PendingEvery != 15*time.Second || kept(engine.Pending{}) != true {
		t.Fatalf("ShortDelay %v, PendingEvery %v", ShortDelay, PendingEvery)
	}
	n := r.s.Written().PendingFiles
	run("kurz")
	r.step(20 * time.Second)
	if got := stored(); len(got) != 0 || r.s.Written().PendingFiles != n {
		t.Errorf("a short delay was written: %v", got)
	}
	run("lang")
	run("spaeter")
	r.step(20 * time.Second)
	if got := stored(); got["lang"] != 1 || got["spaeter"] != 1 || got["kurz"] != 0 {
		t.Errorf("the long ones: %v", got)
	}
	// a power cut now: the long one set more than fifteen seconds ago is there, the short one not
	c := r.cut()
	if l := c.s.Engine().PendingActions(); len(l) != 1 || l[0].Program != "lang" {
		t.Errorf("after the cut (two minutes later, the minute's one past due): %+v", l)
	}
	_ = c.s.Close()
	// a short one that ends the long one: storage loses the long one, and never has the short
	run("lang")
	r.step(20 * time.Second)
	if got := stored(); got["lang"] != 2 {
		t.Fatalf("two long ones: %v", got)
	}
	run("ende")
	r.step(20 * time.Second)
	if got := stored(); got["lang"] != 0 || got["ende"] != 0 {
		t.Errorf("after the short one that ended them: %v", got)
	}
	r.step(30 * time.Second)
	// the stop writes the short ones too: a restart of the addon takes seconds
	run("kurz")
	if err := r.s.Close(); err != nil {
		t.Fatal(err)
	}
	if got := stored(); got["kurz"] != 1 {
		t.Errorf("the stop: %v", got)
	}
	r.open()
	if l := r.s.Engine().PendingActions(); len(l) != 1 || l[0].Program != "kurz" {
		t.Errorf("after the restart: %+v", l)
	}
	_ = r.s.Close()
}
