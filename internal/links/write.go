package links

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// The write path (links-plan §4.2-4.3): every change of a link - the editor's, later the output
// view's, the assistant's card and the bridges - is a plan of steps, checked against the
// interface's descriptions (Check) and then applied in order (Apply): one plan at a time per
// interface, paced on a radio interface, read back at the end. Nothing is left half done: when a
// step fails, what the plan did before it is undone - a link it added is removed again (a new
// HmIP link is a live toggle link, measured), a changed link gets its old values back. A device
// that has not taken its configuration is not a failure: the link is there and waits, and the
// remaining steps are sent once the interface lists it on a later read.

// Step is one step of a plan.
type Step struct {
	// Op is add, link, info, remove, master or level.
	Op       string `json:"op"`
	Sender   string `json:"sender,omitempty"`
	Receiver string `json:"receiver,omitempty"`
	// Side is the paramset of a link step: the receiver's (the default) or the sender's.
	Side        string `json:"side,omitempty"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	// Values are a link or master step's values: only what changes (UI_HINT with a profile).
	Values map[string]any `json:"values,omitempty"`
	// Channel, Parameter and Value are a master step's channel and a level step's datapoint.
	Channel   string `json:"channel,omitempty"`
	Parameter string `json:"parameter,omitempty"`
	Value     any    `json:"value,omitempty"`
}

// Plan is what a change does, step by step, on one interface.
type Plan struct {
	Interface string `json:"interface"`
	// Revision is the interface's link list the plan was made from (InterfaceInfo.Revision); a
	// plan whose list changed since is refused (ErrChanged). Empty: not compared.
	Revision string `json:"revision,omitempty"`
	Steps    []Step `json:"steps"`
	// Note goes into the journal's entries of the plan as it is (a bridge's name).
	Note string `json:"note,omitempty"`
	// NoteKey goes into them as a key the page words in its language (NoteProposed, NoteUndone).
	NoteKey string `json:"note_key,omitempty"`
}

// The journal's note keys: the page shows them in its language.
const (
	// NoteProposed marks what the assistant's proposal wrote.
	NoteProposed = "assistant-proposed"
	// NoteUndone marks what undid an assistant's proposal.
	NoteUndone = "assistant-undone"
)

// Problem is why a step cannot be done.
type Problem struct {
	Step      int    `json:"step"`
	Parameter string `json:"parameter,omitempty"`
	Message   string `json:"message"`
}

// CheckError is a plan that does not pass the check.
type CheckError struct{ Problems []Problem }

func (e *CheckError) Error() string {
	var parts []string
	for _, p := range e.Problems {
		s := fmt.Sprintf("step %d", p.Step+1)
		if p.Parameter != "" {
			s += " " + p.Parameter
		}
		parts = append(parts, s+": "+p.Message)
	}
	return strings.Join(parts, "; ")
}

// ErrChanged says the interface's links changed since the plan was made.
var ErrChanged = errors.New("the links changed since this was shown")

// Step results.
const (
	StepDone    = "done"
	StepPending = "pending"
	StepFailed  = "failed"
	StepUndone  = "undone"
	StepSkipped = "skipped"
)

// StepResult is what became of one step.
type StepResult struct {
	Step   Step   `json:"step"`
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
	// Differs names the values that read back otherwise than written.
	Differs []string `json:"differs,omitempty"`
}

// Result is what became of a plan.
type Result struct {
	Interface string `json:"interface"`
	// Status: done, pending (done, but a device has not taken it yet) or failed (undone).
	Status string       `json:"status"`
	Steps  []StepResult `json:"steps"`
	// RolledBack: a step failed and what the plan had done was undone; UndoErrors says where
	// undoing failed too.
	RolledBack bool     `json:"rolled_back,omitempty"`
	UndoErrors []string `json:"undo_errors,omitempty"`
	// Revision is the interface's link list after the plan.
	Revision string `json:"revision"`
}

// Snapshot is a link as it was before it was removed: enough to make it again (Undo is that
// plan).
type Snapshot struct {
	Interface      string         `json:"interface"`
	Sender         string         `json:"sender"`
	Receiver       string         `json:"receiver"`
	Name           string         `json:"name,omitempty"`
	Description    string         `json:"description,omitempty"`
	ReceiverValues map[string]any `json:"receiver_values"`
	SenderValues   map[string]any `json:"sender_values,omitempty"`
	Undo           Plan           `json:"undo"`
}

// weekParam is a parameter of a week profile's entries.
var weekParam = regexp.MustCompile(`^[0-9]{2}_WP_[A-Z0-9_]+$`)

// masterAllowed says which MASTER parameters Logic writes: a virtual channel's rules and the
// entries of a week profile - power-up and everything else stay the device page's.
func masterAllowed(c ChannelDesc, param string) bool {
	switch {
	case IsVirtualReceiverType(c.Type):
		return param == "LOGIC_COMBINATION" || param == "LOGIC_COMBINATION_2"
	case strings.HasSuffix(c.Type, "WEEK_PROFILE"):
		return weekParam.MatchString(param)
	}
	return false
}

// levelAllowed says which datapoints a level step may set: a virtual channel's level.
func levelAllowed(c ChannelDesc, param string) bool {
	return IsVirtualReceiverType(c.Type) && (param == "STATE" || param == "LEVEL" || param == "LEVEL_2")
}

type pair struct{ sender, receiver string }

func (s Step) pair() pair { return pair{s.Sender, s.Receiver} }

// linkedIn says whether the interface lists a link.
func linkedIn(st *ifaceState, p pair) (RawLink, bool) {
	for _, l := range st.links {
		if l.Sender == p.sender && l.Receiver == p.receiver {
			return l, true
		}
	}
	return RawLink{}, false
}

// Check checks a plan against what the interface has and describes, and answers it with every
// value in the type it is written in. Nothing is written.
func (r *Reader) Check(ctx context.Context, plan Plan) (Plan, error) {
	if err := r.ensure(ctx); err != nil {
		return plan, err
	}
	states, _ := r.snapshot()
	st := states[plan.Interface]
	if st == nil || plan.Interface == r.Own {
		return plan, ErrNotFound
	}
	if plan.Revision != "" && plan.Revision != st.rev {
		return plan, ErrChanged
	}
	out := Plan{Interface: plan.Interface, Revision: plan.Revision, Steps: make([]Step, len(plan.Steps)), Note: plan.Note, NoteKey: plan.NoteKey}
	var problems []Problem
	bad := func(i int, param, msg string) {
		problems = append(problems, Problem{Step: i, Parameter: param, Message: msg})
	}
	added := map[pair]bool{}
	removed := map[pair]bool{}
	exists := func(p pair) bool {
		if removed[p] {
			return false
		}
		_, ok := linkedIn(st, p)
		return ok || added[p]
	}
	if len(plan.Steps) == 0 {
		bad(0, "", "the plan has no steps")
	}
	for i, s := range plan.Steps {
		out.Steps[i] = s
		channel := func(a string) (ChannelDesc, bool) {
			c, ok := st.channels[a]
			if !ok || !strings.Contains(a, ":") {
				bad(i, "", "there is no channel "+a+" on "+plan.Interface)
			}
			return c, ok && strings.Contains(a, ":")
		}
		switch s.Op {
		case "add":
			sc, ok1 := channel(s.Sender)
			rc, ok2 := channel(s.Receiver)
			if !ok1 || !ok2 {
				continue
			}
			switch {
			case s.Sender == s.Receiver:
				bad(i, "", "a channel cannot be linked with itself")
			case !rolesMeet(sc.SourceRoles, rc.TargetRoles):
				bad(i, "", s.Sender+" cannot be linked with "+s.Receiver+": their link roles do not meet")
			case exists(s.pair()):
				bad(i, "", "the link "+s.Sender+" → "+s.Receiver+" is there already")
			}
			added[s.pair()] = true
			delete(removed, s.pair())
		case "link":
			_, ok1 := channel(s.Sender)
			_, ok2 := channel(s.Receiver)
			if !ok1 || !ok2 {
				continue
			}
			if !exists(s.pair()) {
				bad(i, "", "there is no link "+s.Sender+" → "+s.Receiver)
				continue
			}
			at := s.Receiver
			switch s.Side {
			case "", "receiver":
				out.Steps[i].Side = "receiver"
			case "sender":
				at = s.Sender
			default:
				bad(i, "", "side is receiver or sender")
				continue
			}
			if len(s.Values) == 0 {
				bad(i, "", "no values to write")
				continue
			}
			desc, err := r.description(ctx, plan.Interface, st, at, "LINK")
			if err != nil {
				bad(i, "", "the description of "+at+" could not be read: "+err.Error())
				continue
			}
			vals, wrong := checkValues(desc, s.Values)
			for _, name := range sortedKeys(wrong) {
				bad(i, name, wrong[name])
			}
			out.Steps[i].Values = vals
		case "info":
			if _, ok := channel(s.Sender); !ok {
				continue
			}
			if _, ok := channel(s.Receiver); !ok {
				continue
			}
			if !exists(s.pair()) {
				bad(i, "", "there is no link "+s.Sender+" → "+s.Receiver)
			}
		case "remove":
			if s.Sender == "" || s.Receiver == "" {
				bad(i, "", "sender and receiver are needed")
				continue
			}
			removed[s.pair()] = true
			delete(added, s.pair())
		case "master":
			c, ok := channel(s.Channel)
			if !ok {
				continue
			}
			if len(s.Values) == 0 {
				bad(i, "", "no values to write")
				continue
			}
			for _, name := range sortedKeys(s.Values) {
				if !masterAllowed(c, name) {
					bad(i, name, "is not a setting Logic changes (the device page does)")
				}
			}
			desc, err := r.description(ctx, plan.Interface, st, s.Channel, "MASTER")
			if err != nil {
				bad(i, "", "the description of "+s.Channel+" could not be read: "+err.Error())
				continue
			}
			vals, wrong := checkValues(desc, s.Values)
			for _, name := range sortedKeys(wrong) {
				bad(i, name, wrong[name])
			}
			out.Steps[i].Values = vals
		case "level":
			c, ok := channel(s.Channel)
			if !ok {
				continue
			}
			if !levelAllowed(c, s.Parameter) {
				bad(i, s.Parameter, "only the level of a virtual channel is set here")
				continue
			}
			desc, err := r.description(ctx, plan.Interface, st, s.Channel, "VALUES")
			if err != nil {
				bad(i, "", "the description of "+s.Channel+" could not be read: "+err.Error())
				continue
			}
			vals, wrong := checkValues(desc, map[string]any{s.Parameter: s.Value})
			if msg, ok := wrong[s.Parameter]; ok {
				bad(i, s.Parameter, msg)
				continue
			}
			out.Steps[i].Value = vals[s.Parameter]
		default:
			bad(i, "", fmt.Sprintf("unknown step %q", s.Op))
		}
	}
	if len(problems) > 0 {
		return out, &CheckError{Problems: problems}
	}
	return out, nil
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// radioIface says which interfaces are radio: a write there is paced.
func radioIface(iface string) bool { return iface == "BidCos-RF" || iface == "HmIP-RF" }

// lock answers the interface's plan lock: one plan at a time per interface.
func (r *Reader) lock(iface string) *sync.Mutex {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.applying == nil {
		r.applying = map[string]*sync.Mutex{}
	}
	m := r.applying[iface]
	if m == nil {
		m = &sync.Mutex{}
		r.applying[iface] = m
	}
	return m
}

func (r *Reader) gap(iface string) {
	if !radioIface(iface) {
		return
	}
	d := r.Gap
	if d == 0 {
		d = 300 * time.Millisecond
	}
	if d > 0 {
		time.Sleep(d)
	}
}

// read asks a paramset fresh (not from the cache).
func (r *Reader) read(ctx context.Context, iface, address, key string) (map[string]any, error) {
	raw, err := r.Lite.Call(ctx, iface, "getParamset", address, key)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = map[string]any{}
	}
	return out, nil
}

// listedNow asks the interface whether it lists a link (after an addLink that answered a fault).
func (r *Reader) listedNow(ctx context.Context, iface string, p pair) bool {
	raw, err := r.Lite.Call(ctx, iface, "getLinks")
	if err != nil {
		return false
	}
	var links []RawLink
	if json.Unmarshal(raw, &links) != nil {
		return false
	}
	for _, l := range links {
		if l.Sender == p.sender && l.Receiver == p.receiver {
			return true
		}
	}
	return false
}

// exec sends one step.
func (r *Reader) exec(ctx context.Context, iface string, st *ifaceState, s Step) error {
	var err error
	switch s.Op {
	case "add":
		_, err = r.Lite.Call(ctx, iface, "addLink", s.Sender, s.Receiver, s.Name, s.Description)
	case "remove":
		_, err = r.Lite.Call(ctx, iface, "removeLink", s.Sender, s.Receiver)
	case "info":
		_, err = r.Lite.Call(ctx, iface, "setLinkInfo", s.Sender, s.Receiver, s.Name, s.Description)
	case "link":
		at, peer := s.Receiver, s.Sender
		if s.Side == "sender" {
			at, peer = s.Sender, s.Receiver
		}
		desc, derr := r.description(ctx, iface, st, at, "LINK")
		if derr != nil {
			return derr
		}
		_, err = r.Lite.Call(ctx, iface, "putParamset", at, peer, wire(desc, s.Values))
	case "master":
		desc, derr := r.description(ctx, iface, st, s.Channel, "MASTER")
		if derr != nil {
			return derr
		}
		_, err = r.Lite.Call(ctx, iface, "putParamset", s.Channel, "MASTER", wire(desc, s.Values))
	case "level":
		desc, derr := r.description(ctx, iface, st, s.Channel, "VALUES")
		if derr != nil {
			return derr
		}
		_, err = r.Lite.Call(ctx, iface, "setValue", s.Channel, s.Parameter, wire(desc, map[string]any{s.Parameter: s.Value})[s.Parameter])
	}
	return err
}

// before is what a plan's links were before it: the receiver's and the sender's LINK values,
// name and description, and the summary; nil for a link that was not there.
type before struct {
	link     RawLink
	receiver map[string]any
	sender   map[string]any
	summary  map[string]string
}

// Apply applies a plan: checked again on the interface's links as they are now, the steps in
// order, each awaited, a pause between two on a radio interface; when one fails, what the plan
// did is undone. who is the session's user, for the journal.
func (r *Reader) Apply(ctx context.Context, plan Plan, who string) (*Result, error) {
	m := r.lock(plan.Interface)
	m.Lock()
	defer m.Unlock()
	if err := r.ensure(ctx); err != nil {
		return nil, err
	}
	if err := r.Refresh(ctx, plan.Interface); err != nil {
		return nil, err
	}
	plan, err := r.Check(ctx, plan)
	if err != nil {
		return nil, err
	}
	states, _ := r.snapshot()
	st := states[plan.Interface]
	iface := plan.Interface

	// what the links were, for undo and the journal
	was := map[pair]*before{}
	masters := map[string]map[string]any{}
	for _, s := range plan.Steps {
		switch s.Op {
		case "link", "info", "remove", "add":
			p := s.pair()
			if _, seen := was[p]; seen {
				continue
			}
			l, ok := linkedIn(st, p)
			if !ok {
				was[p] = nil
				continue
			}
			b := &before{link: l}
			b.receiver, _ = r.read(ctx, iface, p.receiver, p.sender)
			if c, ok := st.channels[p.sender]; ok && hasParamset(c, "LINK") {
				b.sender, _ = r.read(ctx, iface, p.sender, p.receiver)
			}
			b.summary = r.summaries(ctx, iface, st, l)
			was[p] = b
		case "master":
			if _, seen := masters[s.Channel]; !seen {
				masters[s.Channel], _ = r.read(ctx, iface, s.Channel, "MASTER")
			}
		}
	}

	res := &Result{Interface: iface, Status: StepDone, Steps: make([]StepResult, len(plan.Steps))}
	for i, s := range plan.Steps {
		res.Steps[i] = StepResult{Step: s, Status: StepSkipped}
	}
	waiting := map[pair]bool{}
	var deferred []Step
	failed := -1
	for i, s := range plan.Steps {
		if i > 0 {
			r.gap(iface)
		}
		if (s.Op == "link" || s.Op == "info") && waiting[s.pair()] {
			// the link waits for its device: the rest is sent once the interface lists it
			deferred = append(deferred, s)
			res.Steps[i].Status = StepPending
			continue
		}
		err := r.exec(ctx, iface, st, s)
		switch {
		case err == nil:
			res.Steps[i].Status = StepDone
		case s.Op == "add" && r.listedNow(ctx, iface, s.pair()):
			// the interface took the link but the device has not answered (a battery sender):
			// pending, not failed (longpressdim §7, measured)
			waiting[s.pair()] = true
			res.Steps[i].Status = StepPending
			res.Steps[i].Error = err.Error()
		case s.Op == "remove" && !r.listedNow(ctx, iface, s.pair()):
			// gone already: done
			res.Steps[i].Status = StepDone
		default:
			res.Steps[i].Status = StepFailed
			res.Steps[i].Error = err.Error()
			failed = i
		}
		if failed >= 0 {
			break
		}
	}
	if failed >= 0 {
		res.Status = StepFailed
		res.RolledBack = true
		res.UndoErrors = r.undo(ctx, iface, st, plan.Steps[:failed], res.Steps[:failed], was, masters)
		for i := 0; i < failed; i++ {
			if res.Steps[i].Status == StepDone || res.Steps[i].Status == StepPending {
				res.Steps[i].Status = StepUndone
			}
		}
		deferred = nil
	} else if len(waiting) > 0 {
		res.Status = StepPending
	}

	// read back
	if err := r.Refresh(ctx, iface); err != nil {
		r.logf("the links of %s could not be read after a change: %v", iface, err)
	}
	states, _ = r.snapshot()
	if now := states[iface]; now != nil {
		st = now
		res.Revision = now.rev
	}
	if failed < 0 {
		for i, s := range plan.Steps {
			if res.Steps[i].Status != StepDone {
				continue
			}
			switch s.Op {
			case "link":
				at, peer := s.Receiver, s.Sender
				if s.Side == "sender" {
					at, peer = s.Sender, s.Receiver
				}
				if got, err := r.read(ctx, iface, at, peer); err == nil {
					res.Steps[i].Differs = differs(s.Values, got)
				}
			case "master":
				if got, err := r.read(ctx, iface, s.Channel, "MASTER"); err == nil {
					res.Steps[i].Differs = differs(s.Values, got)
				}
			case "add":
				if _, ok := linkedIn(st, s.pair()); !ok {
					res.Steps[i].Differs = []string{"the interface does not list the link"}
				}
			}
		}
	}
	if len(deferred) > 0 {
		r.mu.Lock()
		if r.deferred == nil {
			r.deferred = map[string][]deferredSteps{}
		}
		byPair := map[pair][]Step{}
		var order []pair
		for _, s := range deferred {
			if _, ok := byPair[s.pair()]; !ok {
				order = append(order, s.pair())
			}
			byPair[s.pair()] = append(byPair[s.pair()], s)
		}
		for _, p := range order {
			r.deferred[iface] = append(r.deferred[iface], deferredSteps{pair: p, steps: byPair[p], who: who})
		}
		r.mu.Unlock()
	}
	r.journalPlan(ctx, iface, st, plan, res, was, masters, who)
	return res, nil
}

// differs names the written values that read back otherwise.
func differs(written, got map[string]any) []string {
	var out []string
	for _, name := range sortedKeys(written) {
		if g, ok := got[name]; !ok || !same(written[name], g) {
			out = append(out, name)
		}
	}
	return out
}

// undo reverses what the done steps did, last first: a link added is removed, a link changed gets
// its values, name and description back, a link removed is made again from what it was, a rule
// gets its old value. A level is not taken back (it is a moment's state). Answers what failed.
func (r *Reader) undo(ctx context.Context, iface string, st *ifaceState, steps []Step, results []StepResult, was map[pair]*before, masters map[string]map[string]any) []string {
	var inverse []Step
	added := map[pair]bool{}
	for i, s := range steps {
		if results[i].Status != StepDone && results[i].Status != StepPending {
			continue
		}
		if s.Op == "add" {
			added[s.pair()] = true
		}
	}
	for i := len(steps) - 1; i >= 0; i-- {
		s := steps[i]
		if results[i].Status != StepDone && results[i].Status != StepPending {
			continue
		}
		b := was[s.pair()]
		switch s.Op {
		case "add":
			inverse = append(inverse, Step{Op: "remove", Sender: s.Sender, Receiver: s.Receiver})
		case "link":
			if added[s.pair()] || b == nil {
				continue
			}
			old := b.receiver
			if s.Side == "sender" {
				old = b.sender
			}
			back := map[string]any{}
			for name := range s.Values {
				if v, ok := old[name]; ok {
					back[name] = v
				}
			}
			if len(back) > 0 {
				inverse = append(inverse, Step{Op: "link", Sender: s.Sender, Receiver: s.Receiver, Side: s.Side, Values: back})
			}
		case "info":
			if added[s.pair()] || b == nil {
				continue
			}
			inverse = append(inverse, Step{Op: "info", Sender: s.Sender, Receiver: s.Receiver, Name: b.link.Name, Description: b.link.Description})
		case "remove":
			if b == nil {
				continue
			}
			inverse = append(inverse, r.recreate(ctx, iface, st, b)...)
		case "master":
			back := map[string]any{}
			for name := range s.Values {
				if v, ok := masters[s.Channel][name]; ok {
					back[name] = v
				}
			}
			if len(back) > 0 {
				inverse = append(inverse, Step{Op: "master", Channel: s.Channel, Values: back})
			}
		}
	}
	var errs []string
	for _, s := range inverse {
		r.gap(iface)
		if err := r.exec(ctx, iface, st, s); err != nil {
			if s.Op == "remove" && !r.listedNow(ctx, iface, s.pair()) {
				continue
			}
			errs = append(errs, fmt.Sprintf("%s %s → %s%s: %v", s.Op, s.Sender, s.Receiver, s.Channel, err))
		}
	}
	return errs
}

// recreate is the steps that make a removed link again: added with its name and description,
// then both sides' values as they were.
func (r *Reader) recreate(ctx context.Context, iface string, st *ifaceState, b *before) []Step {
	steps := []Step{{Op: "add", Sender: b.link.Sender, Receiver: b.link.Receiver, Name: b.link.Name, Description: b.link.Description}}
	if desc, err := r.description(ctx, iface, st, b.link.Receiver, "LINK"); err == nil {
		if v := writable(desc, b.receiver); len(v) > 0 {
			steps = append(steps, Step{Op: "link", Sender: b.link.Sender, Receiver: b.link.Receiver, Side: "receiver", Values: v})
		}
	}
	if len(b.sender) > 0 {
		if desc, err := r.description(ctx, iface, st, b.link.Sender, "LINK"); err == nil {
			if v := writable(desc, b.sender); len(v) > 0 {
				steps = append(steps, Step{Op: "link", Sender: b.link.Sender, Receiver: b.link.Receiver, Side: "sender", Values: v})
			}
		}
	}
	return steps
}

// Remove removes a link and answers what it was, with the plan that makes it again (the page's
// "Undo").
func (r *Reader) Remove(ctx context.Context, iface, sender, receiver, who string) (*Snapshot, error) {
	if err := r.ensure(ctx); err != nil {
		return nil, err
	}
	if err := r.Refresh(ctx, iface); err != nil {
		return nil, err
	}
	states, _ := r.snapshot()
	st := states[iface]
	if st == nil || iface == r.Own {
		return nil, ErrNotFound
	}
	l, ok := linkedIn(st, pair{sender, receiver})
	if !ok {
		return nil, ErrNotFound
	}
	snap := &Snapshot{Interface: iface, Sender: sender, Receiver: receiver, Name: l.Name, Description: l.Description}
	var err error
	if snap.ReceiverValues, err = r.read(ctx, iface, receiver, sender); err != nil {
		return nil, err
	}
	if c, ok := st.channels[sender]; ok && hasParamset(c, "LINK") {
		snap.SenderValues, _ = r.read(ctx, iface, sender, receiver)
	}
	b := &before{link: l, receiver: snap.ReceiverValues, sender: snap.SenderValues}
	snap.Undo = Plan{Interface: iface, Steps: r.recreate(ctx, iface, st, b)}
	res, err := r.Apply(ctx, Plan{Interface: iface, Steps: []Step{{Op: "remove", Sender: sender, Receiver: receiver}}}, who)
	if err != nil {
		return nil, err
	}
	if res.Status == StepFailed {
		return nil, errors.New(res.Steps[0].Error)
	}
	snap.Undo.Revision = res.Revision
	return snap, nil
}

// Test lets the receiver act as when the sender's key is pressed (activateLinkParamset), short or
// long.
func (r *Reader) Test(ctx context.Context, iface, sender, receiver string, long bool) error {
	if err := r.ensure(ctx); err != nil {
		return err
	}
	states, _ := r.snapshot()
	st := states[iface]
	if st == nil || iface == r.Own {
		return ErrNotFound
	}
	if _, ok := linkedIn(st, pair{sender, receiver}); !ok {
		return ErrNotFound
	}
	// A virtual key of the central unit is pressed: hmipserver answers activateLinkParamset
	// with "Generic error" for one as the sender (measured 2026-12-11 on a wired DRS8), and a
	// press is what the link reacts to anyway - on every link of that key.
	if c, ok := st.channels[sender]; ok && IsCentral(c.ParentType) {
		param := "PRESS_SHORT"
		if long {
			param = "PRESS_LONG"
		}
		_, err := r.Lite.Call(ctx, iface, "setValue", sender, param, true)
		return err
	}
	_, err := r.Lite.Call(ctx, iface, "activateLinkParamset", receiver, sender, long)
	return err
}

// deferredSteps are the steps of a link that waited for its device, sent once it is listed.
type deferredSteps struct {
	pair  pair
	steps []Step
	who   string
	tries int
}

// maxTries is how often deferred steps are tried before they are given up.
const maxTries = 20

// Waiting answers the links whose steps still wait for their device, as "sender|receiver".
func (r *Reader) waiting(iface string) map[string]bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string]bool{}
	for _, d := range r.deferred[iface] {
		out[d.pair.sender+"|"+d.pair.receiver] = true
	}
	return out
}

// retryDeferred sends the steps that waited for a device, for each link the interface lists now.
// A link that is gone takes its steps with it.
func (r *Reader) retryDeferred(ctx context.Context, iface string) {
	r.mu.Lock()
	list := r.deferred[iface]
	r.mu.Unlock()
	if len(list) == 0 {
		return
	}
	m := r.lock(iface)
	m.Lock()
	defer m.Unlock()
	states, _ := r.snapshot()
	st := states[iface]
	if st == nil {
		return
	}
	var keep []deferredSteps
	names := r.namesOf(ctx)
	entry := func(d deferredSteps, action, status, note string) Entry {
		return Entry{Action: action, Status: status, Interface: iface, Sender: d.pair.sender, Receiver: d.pair.receiver, User: d.who, Note: note,
			SenderName: names.Name(iface, d.pair.sender), ReceiverName: names.Name(iface, d.pair.receiver)}
	}
	for _, d := range list {
		if _, ok := linkedIn(st, d.pair); !ok {
			r.logf("the link %s → %s is gone: its waiting settings are dropped", d.pair.sender, d.pair.receiver)
			continue
		}
		var rest []Step
		var errText string
		for _, s := range d.steps {
			r.gap(iface)
			if err := r.exec(ctx, iface, st, s); err != nil {
				rest = append(rest, s)
				errText = err.Error()
			}
		}
		if len(rest) == 0 {
			r.journalAdd(entry(d, "completed", StepDone, ""))
			continue
		}
		d.steps, d.tries = rest, d.tries+1
		if d.tries >= maxTries {
			r.logf("the link %s → %s: its waiting settings are given up after %d tries: %s", d.pair.sender, d.pair.receiver, d.tries, errText)
			r.journalAdd(entry(d, "failed", StepFailed, errText))
			continue
		}
		keep = append(keep, d)
	}
	r.mu.Lock()
	// what was added meanwhile stays
	r.deferred[iface] = append(keep, r.deferred[iface][len(list):]...)
	r.mu.Unlock()
	// what was sent is read anew
	if err := r.Refresh(ctx, iface); err != nil {
		r.logf("the links of %s could not be read: %v", iface, err)
	}
}
