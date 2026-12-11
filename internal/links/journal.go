package links

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// The link journal (links-plan §12 Q5, decided 2026-12-11): every change Logic makes to a link -
// made, changed, removed, a rule - with who, when, and what it was before and after. It is a
// record, not a second truth: the interface processes keep the links. One JSON line per change,
// appended; the oldest are dropped past Max, so the file stays small and is written only when a
// link is changed through Logic.

// LinkState is a link's (or a channel's settings') state in a journal entry.
type LinkState struct {
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	// Summary is what the link did, in one sentence ("Treppenhauslicht, 3 min"), by language.
	Summary map[string]string `json:"summary,omitempty"`
	// Values are the receiver's values a change wrote (before: what they were); SenderValues
	// the sender's.
	Values       map[string]any `json:"values,omitempty"`
	SenderValues map[string]any `json:"sender_values,omitempty"`
}

// Entry is one change in the journal.
type Entry struct {
	At   time.Time `json:"at"`
	User string    `json:"user,omitempty"`
	// Action: create, change, delete, rule, completed (the device took what waited for it),
	// failed (what waited was given up).
	Action    string `json:"action"`
	Interface string `json:"interface"`
	Sender    string `json:"sender,omitempty"`
	Receiver  string `json:"receiver,omitempty"`
	// Channel is a rule's channel.
	Channel      string `json:"channel,omitempty"`
	SenderName   string `json:"sender_name,omitempty"`
	ReceiverName string `json:"receiver_name,omitempty"`
	// Status: done, pending (waits for the device) or failed (nothing kept: undone).
	Status string     `json:"status,omitempty"`
	Before *LinkState `json:"before,omitempty"`
	After  *LinkState `json:"after,omitempty"`
	Note   string     `json:"note,omitempty"`
	// NoteKey is a note the page words in its language (NoteProposed, NoteUndone); entries
	// written before it have the assistant's notes in English in Note.
	NoteKey string `json:"note_key,omitempty"`
}

// Journal keeps the entries in a file.
type Journal struct {
	Path string
	// Max is how many entries are kept (500 when zero).
	Max int
	// Now is the clock (time.Now when nil).
	Now func() time.Time

	mu    sync.Mutex
	count int
	known bool
}

func (j *Journal) max() int {
	if j.Max > 0 {
		return j.Max
	}
	return 500
}

// Add appends an entry.
func (j *Journal) Add(e Entry) error {
	if e.At.IsZero() {
		now := time.Now
		if j.Now != nil {
			now = j.Now
		}
		e.At = now().UTC()
	}
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if !j.known {
		all, _ := j.readAll()
		j.count, j.known = len(all), true
	}
	if err := os.MkdirAll(filepath.Dir(j.Path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(j.Path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	j.count++
	if j.count > j.max()+j.max()/4 {
		return j.trim()
	}
	return nil
}

// trim keeps the newest Max entries (written to a new file, then renamed over the old one).
func (j *Journal) trim() error {
	all, err := j.readAll()
	if err != nil {
		return err
	}
	if len(all) > j.max() {
		all = all[len(all)-j.max():]
	}
	var buf bytes.Buffer
	for _, e := range all {
		b, _ := json.Marshal(e)
		buf.Write(append(b, '\n'))
	}
	tmp := j.Path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, j.Path); err != nil {
		return err
	}
	j.count = len(all)
	return nil
}

// readAll reads every entry, oldest first; a line that does not parse is skipped.
func (j *Journal) readAll() ([]Entry, error) {
	f, err := os.Open(j.Path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Entry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		var e Entry
		if json.Unmarshal(sc.Bytes(), &e) == nil && e.Action != "" {
			out = append(out, e)
		}
	}
	return out, sc.Err()
}

// JournalQuery narrows the journal.
type JournalQuery struct {
	// Interface, Sender and Receiver: only one link's entries (each when set).
	Interface, Sender, Receiver string
	// Limit is how many entries at most (100 when zero).
	Limit int
}

// List answers the entries, newest first.
func (j *Journal) List(q JournalQuery) ([]Entry, error) {
	j.mu.Lock()
	all, err := j.readAll()
	j.mu.Unlock()
	if err != nil {
		return nil, err
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 100
	}
	out := []Entry{}
	for i := len(all) - 1; i >= 0 && len(out) < limit; i-- {
		e := all[i]
		if (q.Interface != "" && e.Interface != q.Interface) || (q.Sender != "" && e.Sender != q.Sender) || (q.Receiver != "" && e.Receiver != q.Receiver) {
			continue
		}
		out = append(out, e)
	}
	return out, nil
}

// journalAdd adds an entry where the reader has a journal.
func (r *Reader) journalAdd(e Entry) {
	if r.Journal == nil {
		return
	}
	if err := r.Journal.Add(e); err != nil {
		r.logf("the link journal could not be written: %v", err)
	}
}

// journalPlan records what a plan did: one entry per link (and per rule's channel).
func (r *Reader) journalPlan(ctx context.Context, iface string, st *ifaceState, plan Plan, res *Result, was map[pair]*before, masters map[string]map[string]any, who string) {
	if r.Journal == nil {
		return
	}
	names := r.namesOf(ctx)
	type acc struct {
		entry  Entry
		status string
	}
	byPair := map[pair]*acc{}
	var order []pair
	byChannel := map[string]*acc{}
	var channels []string
	statusOf := func(cur, s string) string {
		switch {
		case cur == StepFailed || s == StepFailed || s == StepUndone || res.Status == StepFailed:
			return StepFailed
		case cur == StepPending || s == StepPending:
			return StepPending
		}
		return StepDone
	}
	for i, s := range plan.Steps {
		status := res.Steps[i].Status
		if status == StepSkipped && res.Status != StepFailed {
			continue
		}
		switch s.Op {
		case "master":
			a := byChannel[s.Channel]
			if a == nil {
				a = &acc{entry: Entry{Action: "rule", Interface: iface, Channel: s.Channel, ReceiverName: names.Name(iface, s.Channel),
					Before: &LinkState{Values: map[string]any{}}, After: &LinkState{Values: map[string]any{}}}}
				byChannel[s.Channel] = a
				channels = append(channels, s.Channel)
			}
			for k, v := range s.Values {
				a.entry.After.Values[k] = v
				if old, ok := masters[s.Channel][k]; ok {
					a.entry.Before.Values[k] = old
				}
			}
			a.status = statusOf(a.status, status)
			continue
		case "level":
			continue
		}
		p := s.pair()
		a := byPair[p]
		if a == nil {
			a = &acc{entry: Entry{Action: "change", Interface: iface, Sender: p.sender, Receiver: p.receiver,
				SenderName: names.Name(iface, p.sender), ReceiverName: names.Name(iface, p.receiver)}}
			if b := was[p]; b != nil {
				a.entry.Before = &LinkState{Name: b.link.Name, Description: b.link.Description, Summary: b.summary}
			}
			byPair[p] = a
			order = append(order, p)
		}
		if a.entry.After == nil {
			a.entry.After = &LinkState{}
		}
		b := was[p]
		switch s.Op {
		case "add":
			a.entry.Action = "create"
			a.entry.After.Name, a.entry.After.Description = s.Name, s.Description
		case "remove":
			a.entry.Action = "delete"
			if b != nil {
				a.entry.Before.Values, a.entry.Before.SenderValues = b.receiver, b.sender
			}
		case "info":
			a.entry.After.Name, a.entry.After.Description = s.Name, s.Description
		case "link":
			target := &a.entry.After.Values
			if s.Side == "sender" {
				target = &a.entry.After.SenderValues
			}
			if *target == nil {
				*target = map[string]any{}
			}
			for k, v := range s.Values {
				(*target)[k] = v
			}
			if b != nil && a.entry.Action == "change" {
				old := b.receiver
				if s.Side == "sender" {
					old = b.sender
				}
				if a.entry.Before.Values == nil {
					a.entry.Before.Values = map[string]any{}
				}
				for k := range s.Values {
					if v, ok := old[k]; ok {
						if s.Side == "sender" {
							if a.entry.Before.SenderValues == nil {
								a.entry.Before.SenderValues = map[string]any{}
							}
							a.entry.Before.SenderValues[k] = v
						} else {
							a.entry.Before.Values[k] = v
						}
					}
				}
			}
		}
		a.status = statusOf(a.status, status)
	}
	for _, p := range order {
		a := byPair[p]
		a.entry.Status, a.entry.User = a.status, who
		if a.entry.Action == "delete" {
			a.entry.After = nil
		} else if a.status != StepFailed {
			if l, ok := linkedIn(st, p); ok {
				a.entry.After.Summary = r.summaries(ctx, iface, st, l)
				if a.entry.After.Name == "" && a.entry.After.Description == "" {
					a.entry.After.Name, a.entry.After.Description = l.Name, l.Description
				}
			}
		}
		a.entry.Note, a.entry.NoteKey = plan.Note, plan.NoteKey
		if a.status == StepFailed {
			a.entry.Note = joinNote(plan.Note, failure(res))
		}
		r.journalAdd(a.entry)
	}
	for _, c := range channels {
		a := byChannel[c]
		a.entry.Status, a.entry.User = a.status, who
		a.entry.Note, a.entry.NoteKey = plan.Note, plan.NoteKey
		if a.status == StepFailed {
			a.entry.Note = joinNote(plan.Note, failure(res))
		}
		r.journalAdd(a.entry)
	}
}

// joinNote puts a plan's note and a failure together.
func joinNote(note, fault string) string {
	if note == "" || fault == "" {
		return note + fault
	}
	return note + "; " + fault
}

// failure is the first failed step's fault.
func failure(res *Result) string {
	for _, s := range res.Steps {
		if s.Status == StepFailed {
			return s.Error
		}
	}
	return ""
}

// summaries answers a link's sentence in both languages (none where it cannot be read).
func (r *Reader) summaries(ctx context.Context, iface string, st *ifaceState, l RawLink) map[string]string {
	out := map[string]string{}
	for _, lang := range []string{"de", "en"} {
		if v, err := r.view(ctx, iface, st, l, lang); err == nil && v.Summary != "" {
			out[lang] = v.Summary
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
