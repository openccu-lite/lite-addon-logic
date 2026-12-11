package assistant

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// fakeLinks reads links on paper and checks, applies and undoes link proposals on paper.
type fakeLinks struct {
	fakeApplier
	listErr            error
	checked            *CheckedLinks
	checkErr           error
	applied            AppliedLinks
	applyErr, undoErr  error
	lastIn             LinkInput
	linkApplied, undid []string
}

func (f *fakeLinks) LinkList(ctx context.Context, device, lang string) (string, []string, error) {
	if f.listErr != nil {
		return "", nil, f.listErr
	}
	return "link-list revisions: HmIP-RF abc", []string{"HmIP-RF | Taster → Licht | Schalter (profile 3)", "HmIP-RF | Kontakt → Licht B | Sperre"}, nil
}

func (f *fakeLinks) Link(ctx context.Context, iface, sender, receiver, lang string) (string, error) {
	return "link " + iface + " " + sender + " → " + receiver, nil
}

func (f *fakeLinks) Candidates(ctx context.Context, sender, receiver, lang string) (string, error) {
	return "pair " + sender + " " + receiver, nil
}

func (f *fakeLinks) OutputLogic(ctx context.Context, channel, lang string) (string, error) {
	return "output of " + channel, nil
}

func (f *fakeLinks) CheckLinks(ctx context.Context, in LinkInput) (*CheckedLinks, error) {
	f.lastIn = in
	if f.checkErr != nil {
		return nil, f.checkErr
	}
	return f.checked, nil
}

func (f *fakeLinks) ApplyLinks(ctx context.Context, d DraftView, user string) (AppliedLinks, error) {
	if f.applyErr != nil {
		return AppliedLinks{}, f.applyErr
	}
	f.linkApplied = append(f.linkApplied, d.ID+" by "+user)
	return f.applied, nil
}

func (f *fakeLinks) UndoLinks(ctx context.Context, d DraftView, user string) error {
	if f.undoErr != nil {
		return f.undoErr
	}
	f.undid = append(f.undid, d.ID+" "+d.Links.Applied)
	return nil
}

func TestLinkTools(t *testing.T) {
	r := newRig(t)
	f := &fakeLinks{checked: &CheckedLinks{Composed: map[string]any{"lines": 1}, Text: "The plan on HmIP-RF:\n- new link\n"}}
	r.a.o.Links, r.a.o.Applier = f, f
	c, err := r.a.Create("admin", "", "en")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"list_links", "get_link", "link_candidates", "get_output_logic", "propose_links"} {
		if c.tools[name] == nil {
			t.Fatalf("%s is not offered", name)
		}
	}
	// without a link applier: the reads only
	r.a.o.Applier = &fakeApplier{}
	if ts := r.a.toolSet(); ts["list_links"] == nil || ts["propose_links"] != nil {
		t.Error("the link reads without the proposal")
	}
	r.a.o.Links = nil
	if ts := r.a.toolSet(); ts["list_links"] != nil {
		t.Error("link tools without links")
	}
	r.a.o.Links, r.a.o.Applier = f, f

	tn := &turn{a: r.a, c: c, lang: "en"}
	ctx := context.Background()
	run := func(name string, in map[string]any) (string, error) {
		t.Helper()
		tl := c.tools[name]
		_ = tl.describe(in)
		return tl.run(ctx, tn, in)
	}
	propose := func(in map[string]any) (string, error) { return run("propose_links", in) }
	base := map[string]any{"interface": "HmIP-RF", "revision": "abc", "summary": "Licht per Taster", "changes": []any{map[string]any{"op": "create"}}}
	with := func(kv ...any) map[string]any {
		m := map[string]any{}
		for k, v := range base {
			m[k] = v
		}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1]
		}
		return m
	}
	// nothing read: refused
	if _, err := propose(base); err == nil || !strings.Contains(err.Error(), "read the links first") {
		t.Errorf("unread: %v", err)
	}
	// the reads
	f.listErr = errors.New("no interface")
	if _, err := run("list_links", map[string]any{}); err == nil {
		t.Error("a failed list")
	}
	f.listErr = nil
	if out, err := run("list_links", map[string]any{"query": "Sperre"}); err != nil || !strings.Contains(out, "revisions: HmIP-RF abc") || !strings.Contains(out, "Sperre") || strings.Contains(out, "Schalter") {
		t.Errorf("list: %q %v", out, err)
	}
	if out, _ := run("get_link", map[string]any{"interface": "HmIP-RF", "sender": "A:1", "receiver": "B:2"}); out != "link HmIP-RF A:1 → B:2" {
		t.Errorf("get_link: %q", out)
	}
	if _, err := run("link_candidates", map[string]any{}); err == nil {
		t.Error("candidates of nothing")
	}
	if out, _ := run("link_candidates", map[string]any{"sender": "HmIP-RF/A:1"}); out != "pair HmIP-RF/A:1 " {
		t.Errorf("candidates: %q", out)
	}
	if out, _ := run("get_output_logic", map[string]any{"channel": "HmIP-RF/B:2"}); out != "output of HmIP-RF/B:2" {
		t.Errorf("output: %q", out)
	}

	// refused before the check
	for _, x := range []struct {
		in   map[string]any
		want string
	}{
		{with("summary", ""), "summary is empty"},
		{with("revision", ""), "revision is empty"},
		{with("program", map[string]any{"yaml": ""}), "program.yaml is empty"},
		{with("program", map[string]any{"key": "licht", "yaml": "name: Licht"}), "read the program with get_programs first"},
	} {
		if _, err := propose(x.in); err == nil || !strings.Contains(err.Error(), x.want) {
			t.Errorf("%v: %v", x.in, err)
		}
	}
	c.read[KindProgram+":licht"] = true
	if _, err := propose(with("program", map[string]any{"key": "licht", "yaml": "name: Licht"})); err == nil || !strings.Contains(err.Error(), "program.base is empty") {
		t.Errorf("no base: %v", err)
	}
	f.checkErr = errors.New("step 1: profile 99 is not offered")
	if _, err := propose(base); err == nil || !strings.Contains(err.Error(), "the check refused it") || !strings.Contains(err.Error(), "profile 99") {
		t.Errorf("a failed check: %v", err)
	}
	f.checkErr = nil
	// a setup that combines channels needs its side effect said
	f.checked = &CheckedLinks{Composed: 1, Text: "plan\n", Combines: true}
	if _, err := propose(base); err == nil || !strings.Contains(err.Error(), "side_effect is empty") {
		t.Errorf("no side effect: %v", err)
	}
	f.checked = &CheckedLinks{Composed: 1, Text: "plan\n", Notes: []string{"keys-moved"}}
	if _, err := propose(base); err == nil || !strings.Contains(err.Error(), "side_effect is empty") {
		t.Errorf("no side effect for moved keys: %v", err)
	}
	// a hybrid whose program changed since it was read
	f.checked = &CheckedLinks{Composed: 1, Text: "plan\n", Program: &Checked{Key: "licht", Name: "Licht", Base: "name: Licht\n", BaseRev: "new", Text: "name: Licht\n"}}
	if _, err := propose(with("program", map[string]any{"key": "licht", "base": "old", "yaml": "name: Licht"})); err == nil || !strings.Contains(err.Error(), "the program changed since you read it") {
		t.Errorf("a stale program: %v", err)
	}

	// shown: a plain one, and a hybrid with a new program
	f.checked = &CheckedLinks{Composed: map[string]any{"lines": 1}, Text: "The plan on HmIP-RF:\n- new link\n", Combines: true}
	out, err := propose(with("side_effect", "B caps A at night."))
	if err != nil || !strings.Contains(out, "Proposal p1 is shown") || !strings.Contains(out, "never applied without asking") || !strings.Contains(out, "- new link") {
		t.Fatalf("shown: %q %v", out, err)
	}
	if f.lastIn.Interface != "HmIP-RF" || f.lastIn.Revision != "abc" || f.lastIn.Lang != "en" || !strings.Contains(string(f.lastIn.Changes), "create") || f.lastIn.Program != nil {
		t.Errorf("the input: %+v", f.lastIn)
	}
	on := false
	f.checked = &CheckedLinks{Composed: 2, Text: "plan\n", Program: &Checked{Key: "nacht", Name: "Nacht", Text: "name: Nacht\n", DryRun: "dry run: nothing", Active: &on}}
	out, err = propose(with("program", map[string]any{"yaml": "name: Nacht"}))
	if err != nil || !strings.Contains(out, "Proposal p2") || !strings.Contains(out, "its key will be nacht") || !strings.Contains(out, "program is inactive") || !strings.Contains(out, "dry run: nothing") {
		t.Fatalf("a hybrid: %q %v", out, err)
	}
	if f.lastIn.Program == nil || f.lastIn.Program.YAML != "name: Nacht\n" {
		t.Errorf("the hybrid's program: %+v", f.lastIn.Program)
	}
	ps := c.Proposals()
	if len(ps) != 2 || ps[0].Kind != KindLinks || ps[0].Links == nil || ps[0].Links.SideEffect != "B caps A at night." || ps[0].Text != "" || ps[1].NewKey != "nacht" || ps[1].Name != "Nacht" || ps[1].Summary != "Licht per Taster" {
		t.Fatalf("the proposals: %+v", ps)
	}

	// applied: never by itself; a failure is said on the card
	f.applyErr = errors.New("step 2 failed, nothing was kept")
	if d, err := r.a.Apply(ctx, c, "p1", "anna"); err == nil || d.Error != "step 2 failed, nothing was kept" || d.State != Proposed {
		t.Errorf("a failed apply: %+v %v", d, err)
	}
	f.applyErr = nil
	f.applied = AppliedLinks{Status: "pending", Revision: "rev-after", Result: "ok"}
	d, err := r.a.Apply(ctx, c, "p1", "anna")
	if err != nil || d.State != Applied || d.Links.Status != "pending" || d.Links.Result != "ok" || d.Error != "" || f.linkApplied[0] != "p1 by anna" {
		t.Fatalf("applied: %+v %v", d, err)
	}
	f.applied = AppliedLinks{Status: "done", Revision: "rev-2", Key: "nacht", Written: "w1"}
	if d, err := r.a.Apply(ctx, c, "p2", "anna"); err != nil || d.NewKey != "nacht" || d.Written != "w1" {
		t.Errorf("the hybrid applied: %+v %v", d, err)
	}
	c.mu.Lock()
	notices := strings.Join(c.notices, "\n")
	c.mu.Unlock()
	if !strings.Contains(notices, "a device has not taken them yet") || !strings.Contains(notices, "proposal p2 (the links are set up)") {
		t.Errorf("the notices: %s", notices)
	}
	// undone: by the plan back, from the revision written
	f.undoErr = errors.New("the links changed since")
	if d, err := r.a.Undo(ctx, c, "p1", "anna"); err == nil || d.Error != "the links changed since" || d.State != Applied {
		t.Errorf("a failed undo: %+v %v", d, err)
	}
	f.undoErr = nil
	if d, err := r.a.Undo(ctx, c, "p1", "anna"); err != nil || d.State != Undone || f.undid[0] != "p1 rev-after" {
		t.Errorf("undone: %+v %v %v", d, err, f.undid)
	}

	// links off since: the card says so
	r.a.o.Applier = &fakeApplier{}
	if _, err := r.a.Undo(ctx, c, "p2", "anna"); codeOf(err) != CodeNotFound {
		t.Errorf("undo without links: %v", err)
	}
	r.a.o.Applier = f
	f.checked = &CheckedLinks{Composed: 3, Text: "plan\n"}
	if _, err := propose(base); err != nil {
		t.Fatal(err)
	}
	r.a.o.Applier = &fakeApplier{}
	if _, err := r.a.Apply(ctx, c, "p3", "anna"); codeOf(err) != CodeNotFound {
		t.Errorf("apply without links: %v", err)
	}
	r.a.o.Applier = f

	// the conversation is full
	c.mu.Lock()
	for len(c.drafts) < MaxProposals {
		c.drafts = append(c.drafts, &DraftView{ID: "x", State: Discarded})
	}
	c.mu.Unlock()
	if _, err := propose(base); err == nil || !strings.Contains(err.Error(), "proposals already") {
		t.Errorf("full: %v", err)
	}
}

// A link proposal is never applied without asking, not even with "apply without asking" on.
func TestLinkProposalNotAutoApplied(t *testing.T) {
	r := newRig(t)
	f := &fakeLinks{checked: &CheckedLinks{Composed: 1, Text: "plan\n"}}
	r.a.o.Links, r.a.o.Applier = f, f
	c, err := r.a.Create("admin", "", "en")
	if err != nil {
		t.Fatal(err)
	}
	c.SetAutoApply(true)
	tn := &turn{a: r.a, c: c, lang: "en"}
	tn.read(KindLinks + ":list")
	out, err := c.tools["propose_links"].run(context.Background(), tn, map[string]any{"interface": "HmIP-RF", "revision": "abc", "summary": "x", "changes": []any{}})
	if err != nil || !strings.Contains(out, "NOT applied yet") || len(f.linkApplied) != 0 || c.Proposals()[0].State != Proposed {
		t.Errorf("auto: %q %v %v", out, err, f.linkApplied)
	}
}
