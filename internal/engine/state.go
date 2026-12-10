package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/openccu-lite/lite-addon-logic/internal/model"
)

// State is what the engine remembers between starts: the variables' values with their times,
// the alarms - not the logged variables' changes, which have a journal of their own (LogLine):
// the state's size follows the number of variables and programs only. It is JSON in the state file - not in the tree of program and
// variable files, and so not in the history.
type State struct {
	Variables map[string]VariableState `json:"variables,omitempty"`
	// Programs holds what each program's lines last evaluated to; Pending the delayed
	// activities that were not due yet.
	Programs map[string]ProgramState `json:"programs,omitempty"`
	Pending  []Pending               `json:"pending,omitempty"`
	// Generation names this writing of the file: the changes appended to the file beside it
	// (state.delta) carry the name of the state they continue. Export never fills it.
	Generation string `json:"generation,omitempty"`
}

// ProgramState is one program's part of the state: the truth each of its condition lines had
// when the program last looked at it (1 true, 0 false, -1 not looked at), valid for the
// conditions with this fingerprint.
type ProgramState struct {
	Conditions string `json:"conditions"`
	Truth      []int8 `json:"truth"`
	// Since says, per line with "for", since when its comparison held (zero: it did not).
	Since []time.Time `json:"since,omitempty"`
}

// VariableState is one variable's part of the state.
type VariableState struct {
	Value any         `json:"value"`
	Time  time.Time   `json:"time,omitzero"`
	Since time.Time   `json:"since,omitzero"`
	Alarm *AlarmState `json:"alarm,omitempty"`
	// Log is only read: a state file of before the journal held the logged changes here
	// (the daemon moves them over once); Export never fills it.
	Log []LogEntry `json:"log,omitempty"`
	// Helper is what the device helper the variable leads remembers.
	Helper *model.HelperState `json:"helper,omitempty"`
}

// Urgency says how soon a change of the state belongs on storage. Every write to a card costs
// about the same, however few bytes it carries - so what matters is how often there is one, and
// the engine says for each change how long it can wait:
//
//   - Later: nothing is lost with it that does not come back by itself. A device helper's
//     counting (the device keeps its counter: the next report after a start is counted from the
//     reading that was stored, so the amount is whole again), a computed value (calculated anew
//     from its inputs), the time of a write that changed no value, a program that ran.
//   - Soon: a value a program or other software changed, the truth a "when changed" line is
//     measured against, since when a "for" line holds, a program that ran, a logged variable's
//     change, the day's turn of a device helper. On storage within seconds - unless such changes come all the time: then at a slower pace.
//   - Now: what must not be lost. A person's input on the page, an alarm that was triggered or
//     acknowledged, an import, an edit of the programs or variables.
//
// (The delayed activities are not part of this: they have a file of their own.)
type Urgency int8

// The urgencies, in rising order.
const (
	Clean Urgency = iota
	Later
	Soon
	Now
)

// touch notes a change of the state (with the lock held) and tells the listener when it is
// one that should not wait for the next regular write.
func (e *Engine) touch(u Urgency) {
	if u <= e.dirty {
		return
	}
	e.dirty = u
	if u >= Soon && e.o.Urgent != nil {
		e.o.Urgent()
	}
}

// urgency answers how soon a variable's write belongs on storage; own says the write is the
// engine's own (a computed value's, a device helper's).
func urgency(def *model.Variable, value any, src Source, changed, own bool) Urgency {
	switch {
	case src == FromImport || src == FromUser:
		return Now
	case def.Type == model.VarAlarm:
		// triggered, or acknowledged (a write of false to an alarm that is false never gets
		// here); triggered again, it only counts on
		if changed || value == false {
			return Now
		}
		return Soon
	case !changed:
		return Later
	case def.Logged:
		return Soon // its change is a line of the log, which nothing brings back
	case own:
		return Later
	default:
		return Soon
	}
}

// Urgency answers how soon what changed since the last Export belongs on storage.
func (e *Engine) Urgency() Urgency {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.dirty
}

// Export answers the state, and whether it changed since the last Export.
func (e *Engine) Export() (State, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := State{Variables: make(map[string]VariableState, len(e.vars))}
	for k, st := range e.vars {
		vs := VariableState{Value: st.value, Time: st.ts, Since: st.lc}
		if st.alarm != (AlarmState{}) {
			a := st.alarm
			vs.Alarm = &a
		}
		if st.helper != (model.HelperState{}) {
			h := st.helper
			vs.Helper = &h
		}
		s.Variables[k] = vs
	}
	s.Programs = make(map[string]ProgramState, len(e.progs))
	for k, ps := range e.progs {
		st := ProgramState{Conditions: fingerprint(ps.def), Truth: make([]int8, len(ps.lines))}
		for i, l := range ps.lines {
			st.Truth[i] = l.truth
			if l.unseen {
				st.Truth[i] = truthUnknown
			}
			if !l.since.IsZero() {
				if st.Since == nil {
					st.Since = make([]time.Time, len(ps.lines))
				}
				st.Since[i] = l.since
			}
		}
		s.Programs[k] = st
	}
	for _, p := range e.pending {
		s.Pending = append(s.Pending, p.Pending)
	}
	dirty := e.dirty != Clean
	e.dirty = Clean
	return s, dirty
}

// fingerprint identifies a program's condition lines: the truths of a stored state belong to
// the lines that were there when it was written.
func fingerprint(p *model.Program) string {
	c := p.Clone()
	c.Name, c.Note, c.Active, c.Visible, c.Operable, c.Internal, c.AtStart = "x", "", false, true, true, false, false
	for i := range c.Rules {
		c.Rules[i].Then, c.Rules[i].Note, c.Rules[i].CancelPending = nil, "", false
	}
	sum := sha256.Sum256(model.EncodeProgram(c, nil))
	return hex.EncodeToString(sum[:8])
}

// Import takes a stored state for the variables that exist: a value that no longer fits its
// variable is left out (the variable keeps its default). Nothing here is an event.
func (e *Engine) Import(s State) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for k, vs := range s.Variables {
		st := e.vars[k]
		if st == nil {
			continue
		}
		if st.def.CheckValue(vs.Value) != nil {
			e.logf("variable %s: the stored value %v does not fit, kept the default", k, vs.Value)
			continue
		}
		st.value, st.ts, st.lc = vs.Value, vs.Time, vs.Since
		if vs.Alarm != nil && st.def.Type == "alarm" {
			st.alarm = *vs.Alarm
		}
		if vs.Helper != nil && st.def.Helper != nil {
			st.helper = *vs.Helper
		}
	}
	e.sys[SystemAlarmMessages] = float64(e.alarmMessagesLocked())
	// the lines' truths, where the conditions are still the ones the state was written for; a
	// line that was not looked at then starts with the truth it has now
	for k, st := range s.Programs {
		ps := e.progs[k]
		if ps == nil || st.Conditions != fingerprint(ps.def) || len(st.Truth) != len(ps.lines) {
			continue
		}
		for i, l := range ps.lines {
			if t := st.Truth[i]; t == truthTrue || t == truthFalse {
				l.truth, l.unseen = t, false
			}
			if i < len(st.Since) && !st.Since[i].IsZero() && l.def.For > 0 {
				// the comparison held when the state was written: if it still does, it has
				// held since then - whether it broke in between nobody can know
				e.stopHold(l)
				l.since, l.hint = time.Time{}, st.Since[i]
				e.track(k, i, l)
			}
		}
	}
	// the delayed activities: one that is still in the future is armed again, one that came
	// due while the addon was stopped is dropped - late is worse than never for a delay
	now := e.o.Clock.Now()
	for _, p := range s.Pending {
		// the trace on storage may lack its newest entries (a power cut): the
		// numbers go on after any entry a delay still names, so that none is given twice
		e.seq = max(e.seq, p.Run)
		switch {
		case e.progs[p.Program] == nil:
		case !p.Due.After(now):
			e.logf("a delayed activity of %s was due at %s, while the addon was stopped: dropped", p.Program, p.Due.Format(time.RFC3339))
			a := p.Action
			run := &Run{Program: p.Program, Time: now, Trigger: p.By, Block: p.Rule + 1, Delayed: true, Steps: []Step{{Action: p.Index, Def: &a, What: StepDropped, Due: p.Due}}}
			if ps := e.progs[p.Program]; p.Rule < len(ps.def.Rules) && ps.def.Rules[p.Rule].Else {
				run.Block = 0
			}
			e.record(e.progs[p.Program], run)
		default:
			e.schedule(p)
		}
	}
}

// MarshalState and UnmarshalState are the state file's form.
func MarshalState(s State) ([]byte, error) { return json.Marshal(s) }

// UnmarshalState reads a state file's bytes.
func UnmarshalState(b []byte) (State, error) {
	var s State
	err := json.Unmarshal(b, &s)
	return s, err
}
