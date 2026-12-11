package assistant

import (
	"context"
	"fmt"
	"strings"

	"github.com/openccu-lite/lite-addon-logic/internal/llm"
)

// Proposals (task 72, phase D): the model proposes the whole file of one program or variable,
// new or changed; the daemon checks it as a save would - a failed check is the tool's error, so
// the model repairs its own draft and the person never sees an invalid one - dry-runs a
// program, and keeps the draft in memory with its conversation. The page shows it as a card
// (the diff against the saved file, the check, the dry run, what needs a second look) with
// Apply, Open in the editor and Discard. Apply is a save by the person, from the revision the
// proposal was made against; Undo writes the file back as it was (or removes a new item again)
// while nobody changed it since. With the conversation's "apply without asking" switched on, a
// proposal is applied at once - never one that adds an outbound action or uses a secret.

// MaxProposals is how many proposals one conversation keeps.
var MaxProposals = 30

// The kinds of a proposal (and KindLinks).
const (
	KindProgram  = "program"
	KindVariable = "variable"
)

// The states of a proposal.
const (
	Proposed  = "proposed"
	Applied   = "applied"
	Discarded = "discarded"
	Undone    = "undone"
)

// Checked is a proposal's text as the backend read and checked it.
type Checked struct {
	// Key is the key the item has, or would get when it is new; Name its name.
	Key  string
	Name string
	// Text is the file as a save would write it.
	Text string
	// Base is the saved file the proposal changes and BaseRev its revision ("" for a new one).
	Base    string
	BaseRev string
	// DryRun is what the program would do now (programs).
	DryRun string
	// Active says whether a program would be active once applied (programs).
	Active *bool
	// Flags name what needs a second look: an outbound action that is new, a secret.
	Flags []Flag
	// Item is the program as the page's editor takes it (programs).
	Item any
}

// Flag is what in a proposal needs the person's look: an outbound action it adds or changes -
// kind webhook, command or wake, with its target - or a secret it uses (kind secret, the
// placeholder). This is where text hidden in a device name would try to send something out.
type Flag struct {
	Kind   string `json:"kind"`
	Target string `json:"target"`
}

func flagsText(fs []Flag) string {
	out := make([]string, len(fs))
	for i, f := range fs {
		out[i] = f.Kind + " " + f.Target
	}
	return strings.Join(out, "; ")
}

// Applier checks proposals and writes what a person applies, and its undoing. It is the only
// way the assistant's work reaches the tree, and it writes for a person's click - or for a
// proposal of a conversation whose person switched on "apply without asking".
type Applier interface {
	// Check reads a proposal's text as the file of a program or variable (key "" for a new
	// one) and checks it as a save would, without writing; the error is what is wrong.
	Check(ctx context.Context, kind, key, text string) (*Checked, error)
	// Apply writes a proposal from the revision it was made against, by user; it answers the
	// item's key and the revision of the file as written.
	Apply(ctx context.Context, d DraftView, user string) (key, revision string, err error)
	// Undo writes the file back as it was before an applied proposal (or removes the item it
	// created) while it is still the one of the revision written.
	Undo(ctx context.Context, d DraftView, user string) error
}

// DraftView is a proposal as the page shows it.
type DraftView struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	// Key is the key of the item it changes ("" for a new one); NewKey the key a new one gets.
	Key    string `json:"key,omitempty"`
	NewKey string `json:"new_key,omitempty"`
	Name   string `json:"name"`
	// Summary is the model's one line about it.
	Summary string `json:"summary"`
	// Base is the saved file it changes, BaseRev its revision; Text the proposed file.
	Base    string `json:"base,omitempty"`
	BaseRev string `json:"base_rev,omitempty"`
	Text    string `json:"text"`
	DryRun  string `json:"dry_run,omitempty"`
	Active  *bool  `json:"active,omitempty"`
	// Flags name what needs a second look; such a proposal is never applied without asking.
	Flags []Flag `json:"flags,omitempty"`
	Item  any    `json:"item,omitempty"`
	// State: proposed, applied, discarded, undone; Auto: applied without asking.
	State string `json:"state"`
	Auto  bool   `json:"auto,omitempty"`
	// Error is why the last apply or undo failed.
	Error string `json:"error,omitempty"`
	// Written is the revision of the file as applied (for the undo).
	Written string `json:"-"`
	// Links is a link proposal's part (kind links); the program fields above are then its
	// hybrid program, if it has one.
	Links *LinkDraft `json:"links,omitempty"`
}

// Proposals answers a conversation's proposals, oldest first.
func (c *Conversation) Proposals() []DraftView {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]DraftView, 0, len(c.drafts))
	for _, d := range c.drafts {
		out = append(out, *d)
	}
	return out
}

// draftLocked finds a proposal. (c.mu held)
func (c *Conversation) draftLocked(id string) *DraftView {
	for _, d := range c.drafts {
		if d.ID == id {
			return d
		}
	}
	return nil
}

// noticeLocked keeps something the person did for the model's next message. (c.mu held)
func (c *Conversation) noticeLocked(format string, args ...any) {
	c.notices = append(c.notices, fmt.Sprintf(format, args...))
}

// takeNotices answers what the person did since the last message, and forgets it.
func (c *Conversation) takeNotices() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := c.notices
	c.notices = nil
	return n
}

// proposalEventLocked emits a proposal's state. (c.mu held)
func (a *Assistant) proposalEventLocked(c *Conversation, d *DraftView) {
	v := *d
	c.emitLocked(Event{Type: "proposal", Proposal: &v}, a.o.Now())
}

// takeDraft finds a proposal in a state; its copy is what the applier works on.
func (c *Conversation) takeDraft(id, state string) (*DraftView, DraftView, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	d := c.draftLocked(id)
	if d == nil {
		return nil, DraftView{}, &Error{CodeNotFound, "no such proposal"}
	}
	if d.State != state {
		return nil, *d, &Error{CodeState, "the proposal is " + d.State}
	}
	return d, *d, nil
}

// Apply writes a proposal by user (a person's click).
func (a *Assistant) Apply(ctx context.Context, c *Conversation, id, user string) (DraftView, error) {
	return a.apply(ctx, c, id, user, false)
}

func (a *Assistant) apply(ctx context.Context, c *Conversation, id, user string, auto bool) (DraftView, error) {
	if a.o.Applier == nil {
		return DraftView{}, &Error{CodeNotFound, "proposals are off"}
	}
	d, v, err := c.takeDraft(id, Proposed)
	if d == nil {
		return v, err
	}
	if v.Kind == KindLinks {
		return a.applyLinks(ctx, c, d, v, user)
	}
	key, rev, err := a.o.Applier.Apply(ctx, v, user)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		d.Error = err.Error()
		a.proposalEventLocked(c, d)
		return *d, err
	}
	d.State, d.Auto, d.Error, d.Written = Applied, auto, "", rev
	if d.Key == "" {
		d.NewKey = key
	}
	a.proposalEventLocked(c, d)
	if !auto {
		c.noticeLocked("the person applied proposal %s (the %s %s is saved)", d.ID, d.Kind, key)
	}
	return *d, nil
}

// Discard drops a proposal that was not applied.
func (a *Assistant) Discard(c *Conversation, id string) (DraftView, error) {
	d, v, err := c.takeDraft(id, Proposed)
	if d == nil {
		return v, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	d.State, d.Error = Discarded, ""
	a.proposalEventLocked(c, d)
	c.noticeLocked("the person discarded proposal %s", d.ID)
	return *d, nil
}

// Undo takes an applied proposal back: the file as it was, or a new item removed again.
func (a *Assistant) Undo(ctx context.Context, c *Conversation, id, user string) (DraftView, error) {
	if a.o.Applier == nil {
		return DraftView{}, &Error{CodeNotFound, "proposals are off"}
	}
	d, v, err := c.takeDraft(id, Applied)
	if d == nil {
		return v, err
	}
	if v.Kind == KindLinks {
		return a.undoLinks(ctx, c, d, v, user)
	}
	err = a.o.Applier.Undo(ctx, v, user)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		d.Error = err.Error()
		a.proposalEventLocked(c, d)
		return *d, err
	}
	d.State, d.Error = Undone, ""
	a.proposalEventLocked(c, d)
	c.noticeLocked("the person undid proposal %s: the %s is as it was before it", d.ID, d.Kind)
	return *d, nil
}

// propose is the proposal tools' work: check, keep, show - and apply at once when the person
// switched that on and nothing needs a second look.
func (t *turn) propose(ctx context.Context, kind string, in map[string]any) (string, error) {
	key, base, text, summary := sArg(in, "key"), sArg(in, "base"), sArg(in, "yaml"), sArg(in, "summary")
	reader := map[string]string{KindProgram: "get_programs", KindVariable: "get_variables"}[kind]
	if text == "" {
		return "", errTool("yaml is empty: pass the whole file")
	}
	if summary == "" {
		return "", errTool("summary is empty: say in one line what the proposal does")
	}
	if key != "" {
		t.c.mu.Lock()
		read := t.c.read[kind+":"+key]
		t.c.mu.Unlock()
		if !read {
			return "", errTool(fmt.Sprintf("read the %s with %s first, then propose against the version it shows", kind, reader))
		}
		if base == "" {
			return "", errTool("base is empty: pass the version " + reader + " showed")
		}
	}
	checked, err := t.a.o.Applier.Check(ctx, kind, key, text+"\n")
	if err != nil {
		return "", errTool("the check refused it, nothing was proposed - fix it and propose again: " + err.Error())
	}
	if key != "" && checked.BaseRev != base {
		return "", errTool(fmt.Sprintf("the %s changed since you read it (its version is %s now, not %s): read it again and propose against that", kind, checked.BaseRev, base))
	}
	if key != "" && checked.Text == checked.Base {
		return "", errTool(fmt.Sprintf("this is the %s as it is saved: nothing to propose", kind))
	}
	t.c.mu.Lock()
	if len(t.c.drafts) >= MaxProposals {
		t.c.mu.Unlock()
		return "", errTool(fmt.Sprintf("this conversation holds %d proposals already; ask the person to start a new conversation", MaxProposals))
	}
	t.c.nextDraft++
	d := &DraftView{ID: fmt.Sprintf("p%d", t.c.nextDraft), Kind: kind, Key: key, Name: checked.Name, Summary: summary, Base: checked.Base, BaseRev: checked.BaseRev,
		Text: checked.Text, DryRun: checked.DryRun, Active: checked.Active, Flags: checked.Flags, Item: checked.Item, State: Proposed}
	if key == "" {
		d.NewKey = checked.Key
	}
	t.c.drafts = append(t.c.drafts, d)
	t.a.proposalEventLocked(t.c, d)
	on := t.c.autoApply
	auto := on && len(d.Flags) == 0
	id, user, flags, active, dry := d.ID, t.c.User, d.Flags, d.Active, d.DryRun
	t.c.mu.Unlock()

	var b strings.Builder
	switch {
	case auto:
		v, err := t.a.apply(ctx, t.c, id, user, true)
		if err != nil {
			fmt.Fprintf(&b, "Proposal %s could not be applied: %v. It is shown to the person, who decides.\n", id, err)
		} else {
			fmt.Fprintf(&b, "Proposal %s was applied at once (the person switched on \"apply without asking\" for this conversation): the %s %s is saved. The person can undo it on its card.\n", id, kind, v.Key+v.NewKey)
		}
	default:
		fmt.Fprintf(&b, "Proposal %s is shown to the person with its diff: they apply it, open it in the editor or discard it. It is NOT applied yet - do not say it is.\n", id)
		if on {
			b.WriteString("It waits for the person's look although they apply without asking: " + flagsText(flags) + ".\n")
		}
	}
	if key == "" && !auto {
		fmt.Fprintf(&b, "A new %s; its key will be %s.\n", kind, checked.Key)
	}
	if active != nil {
		fmt.Fprintf(&b, "Once applied it is %s.\n", map[bool]string{true: "active", false: "inactive"}[*active])
	}
	if dry != "" {
		b.WriteString(dry + "\n")
	}
	return b.String(), nil
}

func proposalTools() map[string]*tool {
	props := func(what, reader string) map[string]any {
		return map[string]any{
			"key":     str(fmt.Sprintf("the key of the %s to change; leave it out for a new one", what)),
			"base":    str(fmt.Sprintf("the version (hash) of the %s as %s showed it; needed with key", what, reader)),
			"yaml":    str(fmt.Sprintf("the whole YAML file of the %s as it should be (not a fragment, not a diff)", what)),
			"summary": str("one line saying what the proposal does, in the person's language"),
		}
	}
	return map[string]*tool{
		"propose_program": {
			def: llm.Tool{Name: "propose_program", Description: "Propose a new program or a change of one: the whole YAML file. It is checked like a save (an error comes back with what is wrong - fix it and call again) and dry-run, then shown to the person as a diff to apply, open in the editor or discard. One program per call. A new program is saved as proposed, with its active: line.",
				Schema: obj(props("program", "get_programs"), "yaml", "summary")},
			describe: func(in map[string]any) string { return sArg(in, "summary") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				return t.propose(ctx, KindProgram, in)
			},
		},
		"propose_variable": {
			def: llm.Tool{Name: "propose_variable", Description: "Propose a new system variable or a change of one: the whole YAML file. It is checked like a save (an error comes back with what is wrong - fix it and call again), then shown to the person as a diff to apply or discard. One variable per call.",
				Schema: obj(props("variable", "get_variables"), "yaml", "summary")},
			describe: func(in map[string]any) string { return sArg(in, "summary") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				return t.propose(ctx, KindVariable, in)
			},
		},
	}
}
