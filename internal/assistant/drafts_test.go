package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/openccu-lite/lite-addon-logic/internal/fakellm"
)

// fakeApplier checks and applies proposals on paper.
type fakeApplier struct {
	mu                         sync.Mutex
	flags                      []Flag
	failCheck, failApply, fail error
	applied, undone            []string
}

func (f *fakeApplier) Check(ctx context.Context, kind, key, text string) (*Checked, error) {
	if f.failCheck != nil {
		return nil, f.failCheck
	}
	c := &Checked{Key: key, Name: "Neu", Text: text, DryRun: "dry run: block 1", Flags: f.flags}
	if key == "" {
		c.Key = "neu"
		on := true
		c.Active = &on
	} else {
		c.Base, c.BaseRev = "name: Alt\n", "abc123"
	}
	return c, nil
}

func (f *fakeApplier) Apply(ctx context.Context, d DraftView, user string) (string, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failApply != nil {
		return "", "", f.failApply
	}
	f.applied = append(f.applied, d.ID+" by "+user)
	return d.Key + d.NewKey, "rev2", nil
}

func (f *fakeApplier) Undo(ctx context.Context, d DraftView, user string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return f.fail
	}
	f.undone = append(f.undone, d.ID+" "+d.Written)
	return nil
}

func proposalRig(t *testing.T, rules ...fakellm.Rule) (*rig, *fakeApplier) {
	r := newRig(t, rules...)
	f := &fakeApplier{}
	r.a.o.Applier = f
	return r, f
}

func codeOf(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestProposals(t *testing.T) {
	r, f := proposalRig(t)
	c, err := r.a.Create("admin", "", "en")
	if err != nil {
		t.Fatal(err)
	}
	if c.tools["propose_program"] == nil || c.tools["propose_variable"] == nil {
		t.Fatal("the proposal tools are not offered")
	}
	tn := &turn{a: r.a, c: c}
	ctx := context.Background()
	in := func(kv ...string) map[string]any {
		m := map[string]any{}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return m
	}
	// what is refused before anything is checked
	for _, x := range []struct {
		in   map[string]any
		want string
	}{
		{in("summary", "x"), "yaml is empty"},
		{in("yaml", "name: x"), "summary is empty"},
		{in("key", "markise", "yaml", "name: x", "summary", "x"), "read the program with get_programs first"},
	} {
		if _, err := tn.propose(ctx, KindProgram, x.in); err == nil || !strings.Contains(err.Error(), x.want) {
			t.Errorf("%v: %v", x.in, err)
		}
	}
	c.read[KindProgram+":markise"] = true
	for _, x := range []struct {
		in   map[string]any
		want string
	}{
		{in("key", "markise", "yaml", "name: x", "summary", "x"), "base is empty"},
		{in("key", "markise", "base", "000", "yaml", "name: x", "summary", "x"), "changed since you read it"},
		{in("key", "markise", "base", "abc123", "yaml", "name: Alt", "summary", "x"), "as it is saved"},
	} {
		if _, err := tn.propose(ctx, KindProgram, x.in); err == nil || !strings.Contains(err.Error(), x.want) {
			t.Errorf("%v: %v", x.in, err)
		}
	}
	f.failCheck = errors.New("line 2: no rules")
	if _, err := tn.propose(ctx, KindProgram, in("yaml", "name: x", "summary", "x")); err == nil || !strings.Contains(err.Error(), "line 2: no rules") {
		t.Errorf("a failed check: %v", err)
	}
	f.failCheck = nil
	// a new program: kept, shown, not applied
	out, err := tn.propose(ctx, KindProgram, in("yaml", "name: Neu", "summary", "a new one"))
	if err != nil || !strings.Contains(out, "Proposal p1 is shown") || !strings.Contains(out, "key will be neu") || !strings.Contains(out, "Once applied it is active") || !strings.Contains(out, "dry run: block 1") {
		t.Fatalf("a new one: %q %v", out, err)
	}
	// a change
	out, err = tn.propose(ctx, KindProgram, in("key", "markise", "base", "abc123", "yaml", "name: Neu", "summary", "rain"))
	if err != nil || !strings.Contains(out, "Proposal p2") {
		t.Fatalf("a change: %q %v", out, err)
	}
	ps := c.Proposals()
	if len(ps) != 2 || ps[0].NewKey != "neu" || ps[0].State != Proposed || ps[1].Key != "markise" || ps[1].Base != "name: Alt\n" || ps[1].Text != "name: Neu\n" {
		t.Fatalf("the proposals: %+v", ps)
	}
	// applied, undone, and what cannot be done in which state
	if _, err := r.a.Undo(ctx, c, "p1", "admin"); codeOf(err) != CodeState {
		t.Errorf("undo of a proposal not applied: %v", err)
	}
	d, err := r.a.Apply(ctx, c, "p1", "basti")
	if err != nil || d.State != Applied || d.NewKey != "neu" || d.Written != "rev2" || f.applied[0] != "p1 by basti" {
		t.Fatalf("apply: %+v %v", d, err)
	}
	if _, err := r.a.Apply(ctx, c, "p1", "basti"); codeOf(err) != CodeState {
		t.Errorf("applied twice: %v", err)
	}
	if _, err := r.a.Discard(c, "p1"); codeOf(err) != CodeState {
		t.Errorf("discarded once applied: %v", err)
	}
	f.fail = errors.New("changed in the meantime")
	if d, err := r.a.Undo(ctx, c, "p1", "basti"); err == nil || d.Error != "changed in the meantime" || d.State != Applied {
		t.Errorf("a failed undo: %+v %v", d, err)
	}
	f.fail = nil
	if d, err := r.a.Undo(ctx, c, "p1", "basti"); err != nil || d.State != Undone || d.Error != "" || f.undone[0] != "p1 rev2" {
		t.Errorf("undo: %+v %v", d, err)
	}
	f.failApply = errors.New("the program markise was changed in the meantime")
	if d, err := r.a.Apply(ctx, c, "p2", "basti"); err == nil || d.State != Proposed || !strings.Contains(d.Error, "changed") {
		t.Errorf("a failed apply: %+v %v", d, err)
	}
	f.failApply = nil
	if d, err := r.a.Discard(c, "p2"); err != nil || d.State != Discarded {
		t.Errorf("discard: %+v %v", d, err)
	}
	for _, err := range []error{
		func() error { _, err := r.a.Apply(ctx, c, "p9", "x"); return err }(),
		func() error { _, err := r.a.Discard(c, "p9"); return err }(),
		func() error { _, err := r.a.Undo(ctx, c, "p9", "x"); return err }(),
	} {
		if codeOf(err) != CodeNotFound {
			t.Errorf("no such proposal: %v", err)
		}
	}
	// every step is an event the page reads; what the person did goes with the next message
	n := 0
	evs, _ := c.Events(ctx, 0, false)
	for _, e := range evs {
		if e.Type == "proposal" {
			n++
		}
	}
	if n != 7 {
		t.Errorf("%d proposal events", n)
	}
	msg := r.a.userMessage(c, "next", Context{})
	if !strings.Contains(msg, "the person applied proposal p1") || !strings.Contains(msg, "undid proposal p1") || !strings.Contains(msg, "discarded proposal p2") {
		t.Errorf("the notices: %s", msg)
	}
	if strings.Contains(r.a.userMessage(c, "again", Context{}), "since your last answer") {
		t.Error("the notices were given twice")
	}
	// the cap
	old := MaxProposals
	MaxProposals = 2
	defer func() { MaxProposals = old }()
	if _, err := tn.propose(ctx, KindVariable, in("yaml", "name: V", "summary", "v")); err == nil || !strings.Contains(err.Error(), "holds 2 proposals") {
		t.Errorf("the cap: %v", err)
	}
}

func TestAutoApply(t *testing.T) {
	r, f := proposalRig(t)
	c, _ := r.a.Create("admin", "", "en")
	c.SetAutoApply(true)
	tn := &turn{a: r.a, c: c}
	ctx := context.Background()
	out, err := tn.propose(ctx, KindVariable, map[string]any{"yaml": "name: V", "summary": "v"})
	if err != nil || !strings.Contains(out, "applied at once") || len(f.applied) != 1 || f.applied[0] != "p1 by admin" {
		t.Fatalf("auto: %q %v %v", out, err, f.applied)
	}
	if d := c.Proposals()[0]; d.State != Applied || !d.Auto {
		t.Errorf("%+v", d)
	}
	// nothing the person did: no notice
	if strings.Contains(r.a.userMessage(c, "x", Context{}), "since your last answer") {
		t.Error("a notice for an automatic apply")
	}
	// an outbound action or a secret waits for the person
	f.flags = []Flag{{Kind: "webhook", Target: "POST https://example.org/x"}}
	out, _ = tn.propose(ctx, KindProgram, map[string]any{"yaml": "name: W", "summary": "w"})
	if !strings.Contains(out, "is NOT applied yet") || !strings.Contains(out, "webhook POST https://example.org/x") || len(f.applied) != 1 {
		t.Errorf("flagged: %q", out)
	}
	// an apply that fails is said, and the proposal waits
	f.flags = nil
	f.failApply = errors.New("refused")
	out, _ = tn.propose(ctx, KindProgram, map[string]any{"yaml": "name: X", "summary": "x"})
	if !strings.Contains(out, "could not be applied: refused") {
		t.Errorf("a failed auto apply: %q", out)
	}
	// the tools themselves: their line on the page, their work
	f.failApply = nil
	for _, name := range []string{"propose_program", "propose_variable"} {
		tl := c.tools[name]
		in := map[string]any{"yaml": "name: T", "summary": "the line"}
		if tl.describe(in) != "the line" {
			t.Error(name)
		}
		if out, err := tl.run(ctx, tn, in); err != nil || !strings.Contains(out, "applied at once") {
			t.Errorf("%s: %q %v", name, out, err)
		}
	}
}

// Without an applier there are no proposal tools, and nothing to apply.
func TestProposalsOff(t *testing.T) {
	r := newRig(t)
	c, _ := r.a.Create("admin", "", "en")
	if c.tools["propose_program"] != nil {
		t.Fatal("proposal tools without an applier")
	}
	ctx := context.Background()
	if _, err := r.a.Apply(ctx, c, "p1", "x"); codeOf(err) != CodeNotFound {
		t.Error(err)
	}
	if _, err := r.a.Undo(ctx, c, "p1", "x"); codeOf(err) != CodeNotFound {
		t.Error(err)
	}
}

// A turn in which the model proposes: the tool's answer goes back to it, the card to the page.
func TestProposalTurn(t *testing.T) {
	r, _ := proposalRig(t,
		fakellm.Rule{When: "make one", Reply: fakellm.Reply{Calls: []fakellm.Call{{Name: "propose_program", Input: json.RawMessage(`{"yaml":"name: Neu\nrules: []","summary":"Neu"}`)}}}},
		fakellm.Rule{When: "result:propose_program Proposal p1 is shown", Reply: fakellm.Reply{Text: "Here it is."}},
	)
	c, _ := r.a.Create("admin", "", "en")
	_ = r.a.Send(c, "make one", Context{})
	evs := wait(t, c)
	if text(evs) != "Here it is." || !strings.Contains(kinds(evs), "proposal") {
		t.Fatalf("%s %q", kinds(evs), text(evs))
	}
}
