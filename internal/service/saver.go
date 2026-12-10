package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/openccu-lite/lite-addon-logic/internal/engine"
	"github.com/openccu-lite/lite-addon-logic/internal/store"
)

// What goes to storage while the addon runs, and when. A card wears with every write, and a
// write costs it about the same however small it is (the file system's journal comes with
// each, and a synced write is at least a page of the file): so the rule is to write seldom,
// and at once only what must not be lost.
//
//   - The delayed activities, in a small file of their own (pending.json): a delay must survive
//     a power cut. Written PendingEvery after the delays changed, however often they changed
//     meanwhile, and only what differs from what storage has: the delays that came or changed
//     and the numbers of those that went, appended to a file beside it (pending.json.delta, a
//     store.Delta, compressed by store.Pack) - the whole list only when that has grown past
//     pendingLimit, at the stop and when storage has none this version can continue. A short
//     delay (set to run out within ShortDelay) is not written while the addon runs: after a
//     power cut it would be past due and dropped anyway. The stop's write has them all.
//   - The state - every variable's value and times, the alarms, the device helpers' readings,
//     the programs' line truths. The whole of it is one file (state.json, with the one before
//     as state.json.1); what changes is appended to a file beside it (state.json.delta, see
//     store.Delta), compressed (store.Pack): only the entries that differ from what storage
//     has. The engine says for every change how long it can wait (engine.Urgency):
//     at once (NowSettle after it; NowEvery after the last write when that was less than
//     that ago - the pace the whole state had before) what a person entered, an alarm, an
//     edit, an import;
//     soon a value a program changed, a line's truth, a program that ran, a logged change -
//     Settled after it, but when such changes keep coming at most every quarter of an hour
//     (the settings' changes_minutes, model.DefaultChangesMinutes);
//     the rest - what comes back by itself after a start: a device helper's counting, a
//     computed value, the time of a write that changed no value - at the long interval of the
//     settings (model.DefaultSaveMinutes: six hours) and at the stop.
//     A record always holds everything that differs, whatever caused it: the entries on
//     storage are one moment's (a helper's amount never without its reading).
//   - The whole state file is written at the stop (when anything was appended or differs), when
//     the changes beside it have grown past deltaLimit, and when storage has no state this
//     version can continue (a first start, an update, a damaged file).
//   - The logged variables' new changes, appended to their file (log.jsonl) whenever the state
//     has its turn (varlog.go, store.Journal).
//   - The run trace lives in memory: its new entries go to storage every TraceEvery and at the
//     stop, compressed, each entry once (store.Segments) - a power cut costs at most the last
//     quarter of an hour of it, and nothing else.
//
// The pending file is always written before the state, so it is never the older of the two: at
// a start its list is the one that counts. Without it (a first start with this version) the
// state file's own list is used.
//
// What a power cut costs: of the delays one set or changed in the last fifteen seconds (and
// the short ones, which it would cost anyway); of what must not be lost the last five seconds
// (half a minute when such changes follow one another); of the second kind at most the settings' changes_minutes; of the
// third the interval - and that comes back (state.go in
// engine says how); of the run trace at most TraceEvery. A stop of the addon or the system
// costs nothing.
const (
	PendingEvery = 15 * time.Second
	NowSettle    = 5 * time.Second
	NowEvery     = 30 * time.Second
)

// ShortDelay is the length below which a delay is not written while the addon runs: a start
// of the system takes about a minute (55 seconds from a reset to the addon answering on a
// Raspberry Pi 3), so after a power cut such a delay is past due and dropped in any case. A
// delay of ShortDelay or more is on storage PendingEvery after it was set, with three quarters
// of a minute or more still to go. The length is the delay's own (from when it was set to when
// it is due), not what is left of it: what storage has does not change while a delay counts
// down.
const ShortDelay = time.Minute

// kept says whether a delay is written while the addon runs (a delay of a version that did not
// note when it was set counts as long).
func kept(p engine.Pending) bool { return p.Set.IsZero() || p.Due.Sub(p.Set) >= ShortDelay }

// deltaLimit answers how large the file of changes may grow before the state is written whole:
// twice the state, and not less than 64 kB.
func deltaLimit(state int64) int64 { return max(64<<10, 2*state) }

// pendingLimit answers the same for the delayed activities: twice their list, and not less than
// 32 kB.
func pendingLimit(list int64) int64 { return max(32<<10, 2*list) }

// Pace is the saver's timing; the zero value is the daemon's.
type Pace struct {
	// Settle is how long after a change of the state that must not wait the saver looks
	// (NowSettle when zero): what comes within it is the same write.
	Settle time.Duration
	// Pending is how long after a change of the delays they are written (PendingEvery when
	// zero), likewise.
	Pending time.Duration
	// Gap is the least time between two writes for changes that are soon enough "soon" (the
	// settings' changes_minutes, or their interval when that is shorter, when zero).
	Gap time.Duration
	// Every is the interval of the regular write (the settings' when zero).
	Every time.Duration
	// Settled is how long after a change that should not wait long its write is planned: what
	// comes with the same runs is the same write (a second more than traceSettle when zero).
	Settled time.Duration
	// Trace is how often the run trace's new entries are written (TraceEvery when zero).
	Trace time.Duration
}

// pendingFile is pending.json: the list, and the name of this writing of it - the records
// appended beside it carry it (empty in a file of a version before: none continue it).
type pendingFile struct {
	Generation string           `json:"generation,omitempty"`
	Pending    []engine.Pending `json:"pending"`
}

// pendingRecord is a record of pending.json.delta: the delays that came or changed, whole, and
// the numbers of those that went.
type pendingRecord struct {
	Set []json.RawMessage `json:"set,omitempty"`
	Del []int             `json:"del,omitempty"`
}

// Written counts what went to storage since the start (Since): the files written and their bytes.
type Written struct {
	Since time.Time `json:"since"`
	// StateFiles and StateBytes are the whole state files, DeltaRecords and DeltaBytes the
	// changes appended beside it.
	StateFiles   int   `json:"state_files"`
	StateBytes   int64 `json:"state_bytes"`
	DeltaRecords int   `json:"delta_records"`
	DeltaBytes   int64 `json:"delta_bytes"`
	// PendingFiles counts the writes of the delayed activities: the whole files and the
	// records appended beside them.
	PendingFiles int   `json:"pending_files"`
	PendingBytes int64 `json:"pending_bytes"`
	// LogBytes are the logged variables' journal: the appended lines and its rewrites.
	// TraceBytes the run trace's compressed entries.
	LogBytes   int64 `json:"log_bytes"`
	TraceBytes int64 `json:"trace_bytes"`
}

// saver is the service's part that writes the state and the file of the delayed activities.
type saver struct {
	mu      sync.Mutex
	written Written
	// what storage has of the delayed activities: the pending file's generation (empty: none
	// this version can continue - the next write is a whole one), every delay's JSON by its
	// number, the whole file's size, and the file of changes beside it
	pendGen   string
	pendHave  map[int][]byte
	pendSize  int64
	pendDelta store.Delta
	// stateMu is held by the one who writes the state; the rest is what storage has of it:
	// the generation of the state file (empty: none this version can continue - the next
	// write is a whole one), every entry as the file and the changes beside it give it, the
	// whole file's size, and the file of changes
	stateMu     sync.Mutex
	generation  string
	vars, progs map[string][]byte
	fullSize    int64
	delta       store.Delta
}

// deltaRecord is one record of the file of changes: the entries that differ, whole; a key
// with null is an entry that is gone.
type deltaRecord struct {
	Variables map[string]*engine.VariableState `json:"variables,omitempty"`
	Programs  map[string]*engine.ProgramState  `json:"programs,omitempty"`
}

// apply takes a record into a state.
func (r deltaRecord) apply(st *engine.State) {
	for k, v := range r.Variables {
		if v == nil {
			delete(st.Variables, k)
			continue
		}
		if st.Variables == nil {
			st.Variables = map[string]engine.VariableState{}
		}
		st.Variables[k] = *v
	}
	for k, p := range r.Programs {
		if p == nil {
			delete(st.Programs, k)
			continue
		}
		if st.Programs == nil {
			st.Programs = map[string]engine.ProgramState{}
		}
		st.Programs[k] = *p
	}
}

// entries answers a state's entries as they are compared and written: each one's JSON.
func entries(st engine.State) (vars, progs map[string][]byte, err error) {
	vars, progs = make(map[string][]byte, len(st.Variables)), make(map[string][]byte, len(st.Programs))
	for k, v := range st.Variables {
		v.Log = nil
		if vars[k], err = json.Marshal(v); err != nil {
			return nil, nil, err
		}
	}
	for k, p := range st.Programs {
		if progs[k], err = json.Marshal(p); err != nil {
			return nil, nil, err
		}
	}
	return vars, progs, nil
}

// differing answers the entries of now that storage does not have like that, and null for
// those it has that are gone; nil when there are none.
func differing(have, now map[string][]byte) map[string]json.RawMessage {
	var out map[string]json.RawMessage
	set := func(k string, v []byte) {
		if out == nil {
			out = map[string]json.RawMessage{}
		}
		out[k] = v
	}
	for k, v := range now {
		if !bytes.Equal(have[k], v) {
			set(k, v)
		}
	}
	for k := range have {
		if _, ok := now[k]; !ok {
			set(k, []byte("null"))
		}
	}
	return out
}

// newGeneration names a writing of the state file.
func newGeneration() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// loadState reads what storage has of the state: the state file - or the one before it - with
// the changes that were appended to it. ok is false when there is none (a first start, or
// nothing that can be read; damaged then says so); fallback says the file before was used.
func (s *Service) loadState() (st engine.State, ok, fallback, damaged bool) {
	valid := func(b []byte) bool { _, err := engine.UnmarshalState(b); return err == nil }
	data, gen, damaged := s.state.Load(valid)
	sv := &s.saver
	sv.delta = store.Delta{Path: s.state.Path + ".delta"}
	if data == nil {
		// (a file of changes without its state continues nothing)
		_, _, _ = sv.delta.Load("")
		return st, false, false, damaged
	}
	st, _ = engine.UnmarshalState(data)
	path := sv.delta.Path
	if gen > 0 {
		path += ".1"
	}
	var records [][]byte
	var err error
	if gen == 0 {
		var dropped int64
		if records, dropped, err = sv.delta.Load(st.Generation); dropped > 0 {
			s.logf("the last change of the state was not written whole (a power cut?): %d bytes dropped, everything before them is there", dropped)
		}
	} else {
		records, _, _, err = store.ReadDelta(path, st.Generation)
		_, _, _ = sv.delta.Load("")
	}
	if err != nil {
		s.logf("the changes beside the state file cannot be read (%v): the state file's values are used", err)
	}
	if st.Generation == "" {
		records = nil // a state file of a version before the changes: there are none for it
	}
	for _, b := range records {
		var r deltaRecord
		if b, err = store.Unpack(b); err != nil || json.Unmarshal(b, &r) != nil {
			continue // (the checksum was right: a record of a version that wrote something else)
		}
		r.apply(&st)
	}
	if gen == 0 && st.Generation != "" {
		// this is what the next change is compared with, and what the changes continue
		if vars, progs, err := entries(st); err == nil {
			sv.generation, sv.vars, sv.progs, sv.fullSize = st.Generation, vars, progs, int64(len(data))
		}
	}
	return st, true, gen > 0, damaged
}

// saveMode is what a turn of the state writes.
type saveMode int

const (
	saveChanges saveMode = iota // what differs, appended
	saveWhole                   // the whole state file
	saveStop                    // the whole state file, unless storage has it all in one already
)

// save gives the state its turn: the logged changes (at the stop the run trace too), the delayed
// activities, then the state. wrote says whether anything of them went to storage.
func (s *Service) save(mode saveMode) (wrote bool, err error) {
	sv := &s.saver
	sv.stateMu.Lock()
	defer sv.stateMu.Unlock()
	before := s.Written()
	defer func() { wrote = wrote || s.Written() != before }()
	return s.saveState(mode)
}

// saveState is save's work, with the state's lock held; wrote says the state went to storage.
func (s *Service) saveState(mode saveMode) (wrote bool, err error) {
	sv := &s.saver
	terr := s.saveLogs()
	if mode == saveStop {
		terr = errors.Join(s.saveTrace(true), terr)
	}
	st, _ := s.eng.Export()
	// the delayed activities first: their file is never the older of the two
	perr := s.writePending(st.Pending, mode != saveChanges, mode == saveStop)
	vars, progs, err := entries(st)
	if err != nil {
		return false, errors.Join(err, perr, terr)
	}
	dv, dp := differing(sv.vars, vars), differing(sv.progs, progs)
	differs := dv != nil || dp != nil
	var record []byte
	whole := mode == saveWhole || sv.generation == "" || (mode == saveStop && (differs || sv.delta.Size() > 0))
	if !whole {
		if !differs {
			return false, errors.Join(perr, terr)
		}
		if record, err = json.Marshal(struct {
			Variables map[string]json.RawMessage `json:"variables,omitempty"`
			Programs  map[string]json.RawMessage `json:"programs,omitempty"`
		}{dv, dp}); err != nil {
			return false, errors.Join(err, perr, terr)
		}
		record = store.Pack(record)
		whole = sv.delta.Size()+int64(len(record)) > deltaLimit(sv.fullSize)
	}
	if whole {
		st.Generation = newGeneration()
		b, err := engine.MarshalState(st)
		if err == nil {
			err = s.state.Save(b)
		}
		if err != nil {
			return false, errors.Join(err, perr, terr)
		}
		// from here on storage has the new state: the changes of the one before go with it
		sv.generation, sv.vars, sv.progs, sv.fullSize = st.Generation, vars, progs, int64(len(b))
		err = errors.Join(sv.delta.Rotate(), store.SyncDir(filepath.Dir(s.state.Path)))
		sv.mu.Lock()
		sv.written.StateFiles++
		sv.written.StateBytes += int64(len(b))
		sv.mu.Unlock()
		return true, errors.Join(err, perr, terr)
	}
	n, err := sv.delta.Append(sv.generation, record)
	if n == 0 {
		return false, errors.Join(err, perr, terr)
	}
	sv.vars, sv.progs = vars, progs
	sv.mu.Lock()
	sv.written.DeltaRecords++
	sv.written.DeltaBytes += int64(n)
	sv.mu.Unlock()
	return true, errors.Join(err, perr, terr)
}

// SaveState writes what changed of the state since storage last had it (nothing when nothing
// did), or with whole the whole state file.
func (s *Service) SaveState(whole bool) error {
	mode := saveChanges
	if whole {
		mode = saveWhole
	}
	_, err := s.save(mode)
	return err
}

func (s *Service) pendingPath() string { return filepath.Join(s.o.Dir, "state", "pending.json") }

// Written answers what went to storage since the start.
func (s *Service) Written() Written {
	s.saver.mu.Lock()
	defer s.saver.mu.Unlock()
	return s.saver.written
}

// pendingEntries answers the delays as they are compared and written: each one's JSON by its
// number.
func pendingEntries(list []engine.Pending) (map[int][]byte, error) {
	out := make(map[int][]byte, len(list))
	for _, p := range list {
		b, err := json.Marshal(p)
		if err != nil {
			return nil, err
		}
		out[p.ID] = b
	}
	return out, nil
}

// writePending writes what differs of the list from what storage has: a record beside the file,
// or with whole (and when storage has no file this version continues, or the records have grown
// past pendingLimit) the whole file - at the stop only when anything differs or was appended.
// Short delays (kept) go along only with all (the stop).
func (s *Service) writePending(list []engine.Pending, whole, all bool) error {
	if !all {
		long := make([]engine.Pending, 0, len(list))
		for _, p := range list {
			if kept(p) {
				long = append(long, p)
			}
		}
		list = long
	}
	now, err := pendingEntries(list)
	if err != nil {
		return err
	}
	sv := &s.saver
	sv.mu.Lock()
	defer sv.mu.Unlock()
	var rec pendingRecord
	for id, b := range now {
		if !bytes.Equal(sv.pendHave[id], b) {
			rec.Set = append(rec.Set, b)
		}
	}
	for id := range sv.pendHave {
		if _, ok := now[id]; !ok {
			rec.Del = append(rec.Del, id)
		}
	}
	differs := rec.Set != nil || rec.Del != nil
	if sv.pendGen != "" && (!differs && (!whole || sv.pendDelta.Size() == 0)) {
		return nil
	}
	if sv.pendGen != "" && !whole {
		sort.Ints(rec.Del)
		sort.Slice(rec.Set, func(i, j int) bool { return bytes.Compare(rec.Set[i], rec.Set[j]) < 0 })
		b, _ := json.Marshal(rec) // (only JSON that was marshalled already, and numbers)
		// (compressed when that is shorter: a synced write that stays within a page of the file
		// costs the card one page, not two)
		b = store.Pack(b)
		if sv.pendDelta.Size()+int64(len(b)) <= pendingLimit(sv.pendSize) {
			n, err := sv.pendDelta.Append(sv.pendGen, b)
			if err != nil {
				return err
			}
			sv.pendHave = now
			sv.written.PendingFiles++
			sv.written.PendingBytes += int64(n)
			return nil
		}
	}
	raw := make([]json.RawMessage, len(list))
	for i, p := range list {
		raw[i] = now[p.ID]
	}
	gen := newGeneration()
	data, _ := json.Marshal(struct {
		Generation string            `json:"generation"`
		Pending    []json.RawMessage `json:"pending"`
	}{gen, raw}) // (only JSON that was marshalled already)
	data = append(data, '\n')
	if err := store.WriteFile(s.pendingPath(), data, 0o600); err != nil {
		return err
	}
	// from here on the file is the new generation's: the records of the one before go
	sv.pendGen, sv.pendHave, sv.pendSize = gen, now, int64(len(data))
	sv.written.PendingFiles++
	sv.written.PendingBytes += int64(len(data))
	return errors.Join(store.SyncDir(filepath.Dir(s.pendingPath())), sv.pendDelta.Clear())
}

// SavePending writes the delayed activities that are not due yet and not short, when that list
// changed since storage had it.
func (s *Service) SavePending() error {
	return s.writePending(s.eng.PendingActions(), false, false)
}

// loadPending answers the delayed activities of the pending file with the records appended to
// it; ok is false when there is no such file or it cannot be read (the state file's list is
// used then).
func (s *Service) loadPending() (list []engine.Pending, ok bool) {
	sv := &s.saver
	sv.pendDelta = store.Delta{Path: s.pendingPath() + ".delta"}
	data, err := os.ReadFile(s.pendingPath())
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			s.logf("the file of the delayed activities cannot be read (%v): using the state file's", err)
		}
		return nil, false
	}
	var f pendingFile
	if err := json.Unmarshal(data, &f); err != nil {
		s.logf("the file of the delayed activities is damaged (%v): using the state file's", err)
		return nil, false
	}
	byID := make(map[int]engine.Pending, len(f.Pending))
	for _, p := range f.Pending {
		byID[p.ID] = p
	}
	if f.Generation != "" {
		records, dropped, err := sv.pendDelta.Load(f.Generation)
		if dropped > 0 {
			s.logf("the last change of the delayed activities was not written whole (a power cut?): %d bytes dropped, everything before them is there", dropped)
		}
		if err != nil {
			s.logf("the changes beside the file of the delayed activities cannot be read (%v): the file's list is used", err)
		}
		for _, b := range records {
			var r pendingRecord
			if b, err := store.Unpack(b); err != nil || json.Unmarshal(b, &r) != nil {
				continue
			}
			for _, id := range r.Del {
				delete(byID, id)
			}
			for _, raw := range r.Set {
				var p engine.Pending
				if json.Unmarshal(raw, &p) == nil {
					byID[p.ID] = p
				}
			}
		}
	}
	list = make([]engine.Pending, 0, len(byID))
	for _, p := range byID {
		list = append(list, p)
	}
	sort.Slice(list, func(i, j int) bool {
		if !list[i].Due.Equal(list[j].Due) {
			return list[i].Due.Before(list[j].Due)
		}
		return list[i].ID < list[j].ID
	})
	if have, err := pendingEntries(list); err == nil {
		sv.mu.Lock()
		// (a file without a generation is continued by no record: the next write is whole)
		sv.pendGen, sv.pendHave, sv.pendSize = f.Generation, have, int64(len(data))
		sv.mu.Unlock()
	}
	return list, true
}

// every answers the interval of the regular write.
func (s *Service) every(p Pace) time.Duration {
	if p.Every > 0 {
		return p.Every
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Duration(s.settings.SaveEvery()) * time.Minute
}

// pacer decides when a change of the state that should not wait is written.
type pacer struct {
	// last is when the state was last written for a change (zero: not yet); at is when the
	// next write is planned (zero: none is, beside the regular one)
	last, at time.Time
}

// plan notes a write for t, unless an earlier one is planned.
func (p *pacer) plan(t time.Time) {
	if p.at.IsZero() || t.Before(p.at) {
		p.at = t
	}
}

// look is the saver's look after a change of urgency u: one that must not be lost is written
// now (it says so) - or NowEvery after the last write, when that is less than that ago: an
// alarm that flaps must not write all the time; one that should not wait long is planned -
// settled after it, and not before gap has passed since the last write; anything else waits
// for the regular write.
func (p *pacer) look(u engine.Urgency, now time.Time, gap, settled time.Duration) (write bool) {
	switch {
	case u >= engine.Now:
		if p.last.IsZero() || !now.Before(p.last.Add(min(NowEvery, gap))) {
			return true
		}
		p.plan(p.last.Add(min(NowEvery, gap)))
	case u == engine.Soon:
		t := now.Add(settled)
		if !p.last.IsZero() && p.last.Add(gap).After(t) {
			t = p.last.Add(gap)
		}
		p.plan(t)
	}
	return false
}

// due says whether the planned write's time has come.
func (p *pacer) due(now time.Time) bool { return !p.at.IsZero() && !now.Before(p.at) }

// done notes a turn of the state at now: wrote says something went to storage, and retry, when
// it is not zero, that the turn failed and is tried again then.
func (p *pacer) done(now time.Time, wrote bool, retry time.Duration) {
	p.at = time.Time{}
	if wrote {
		p.last = now
	}
	if retry > 0 {
		p.plan(now.Add(retry))
	}
}

// gap answers the least time between two writes for changes that should not wait long.
func (s *Service) gap(p Pace) time.Duration {
	if p.Gap > 0 {
		return p.Gap
	}
	s.mu.Lock()
	changes := time.Duration(s.settings.ChangesEvery()) * time.Minute
	s.mu.Unlock()
	return min(changes, s.every(p))
}

// RunSaver writes to storage until ctx ends (see the top of this file): the delayed activities
// Settle after they changed; the state Settle after a change that must not wait, for one that
// should not wait long at most every Gap, and everything else every Every; the run trace every
// Trace. (The stop's own write is Close's.)
func (s *Service) RunSaver(ctx context.Context, p Pace) {
	if p.Settle <= 0 {
		p.Settle = NowSettle
	}
	if p.Pending <= 0 {
		p.Pending = PendingEvery
	}
	regular := time.NewTimer(s.every(p))
	defer regular.Stop()
	// pending and settle are armed when their signal came; planned is the pacer's
	var pending, settle, planned <-chan time.Time
	if p.Settled <= 0 {
		p.Settled = traceSettle + time.Second
	}
	if p.Trace <= 0 {
		p.Trace = TraceEvery
	}
	trace := time.NewTicker(p.Trace)
	defer trace.Stop()
	var pc pacer
	write := func() {
		wrote, err := s.save(saveChanges)
		var retry time.Duration
		if err != nil {
			s.logf("the state could not be written: %v", err)
			// (tried again before the next regular turn)
			retry = max(p.Settle, min(time.Minute, s.gap(p)))
		}
		pc.done(time.Now(), wrote, retry)
	}
	for {
		planned = nil
		if !pc.at.IsZero() {
			planned = time.After(time.Until(pc.at))
		}
		select {
		case <-ctx.Done():
			return
		case <-s.saveSoon:
			// (further changes until then are the same write)
			if pending == nil {
				pending = time.After(p.Pending)
			}
		case <-pending:
			pending = nil
			if err := s.SavePending(); err != nil {
				s.logf("the delayed activities could not be written: %v", err)
			}
		case <-s.stateSoon:
			if settle == nil {
				settle = time.After(p.Settle)
			}
		case <-settle:
			settle = nil
			if pc.look(s.eng.Urgency(), time.Now(), s.gap(p), p.Settled) {
				write()
			}
		case <-planned:
			write()
		case <-regular.C:
			write()
			regular.Reset(s.every(p))
		case <-s.paceChanged:
			regular.Reset(s.every(p))
		case <-trace.C:
			if err := s.saveTrace(false); err != nil {
				s.logf("the run trace could not be written: %v", err)
			}
		}
	}
}
