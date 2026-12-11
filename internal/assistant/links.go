package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/openccu-lite/lite-addon-logic/internal/llm"
)

// Direct links (task 87): the assistant reads the links, a pair's profiles, an output's virtual
// channels and what feeds them, and proposes link setups - new links, changes, deletions, the
// device's own keys moved from A to C, a virtual channel's rule, week-program entries, and for
// the hybrid one program beside them - as one card. A link proposal is the link editor's plan
// (internal/links), checked as the editor's is; it is applied only by a person's click, never
// without asking, through the editor's own apply, and undone by the plan that reverses it.

// KindLinks is a proposal of links (with, for the hybrid, one program).
const KindLinks = "links"

// LinkReader answers the link tools' reads as text for the model (httpapi's adapter on
// internal/links). Like Backend it has no method that changes anything.
type LinkReader interface {
	// LinkList is one line per link (filtered by device "Interface/ADDRESS" when given) and a
	// head line with each interface's link-list revision.
	LinkList(ctx context.Context, device, lang string) (head string, lines []string, err error)
	// Link describes one link: its ends, profile, values, the programs on its receiver.
	Link(ctx context.Context, iface, sender, receiver, lang string) (string, error)
	// Candidates says what two channels ("Interface/ADDRESS:CH") can be to each other, or with
	// one of them empty the partners of the other.
	Candidates(ctx context.Context, sender, receiver, lang string) (string, error)
	// OutputLogic is an actuator output's virtual channels: rules, levels, roles, feeders.
	OutputLogic(ctx context.Context, channel, lang string) (string, error)
}

// LinkInput is a link proposal as the model makes it.
type LinkInput struct {
	Interface string          `json:"interface"`
	Revision  string          `json:"revision"`
	Changes   json.RawMessage `json:"changes"`
	// Program is the hybrid's program (nil: none): the key it changes ("" for a new one), the
	// version read, the whole file.
	Program *ProgramPart `json:"program,omitempty"`
	Lang    string       `json:"-"`
}

// ProgramPart is the program of a hybrid proposal.
type ProgramPart struct {
	Key  string `json:"key,omitempty"`
	Base string `json:"base,omitempty"`
	YAML string `json:"yaml"`
}

// CheckedLinks is a link proposal as the applier composed and checked it.
type CheckedLinks struct {
	// Composed is the plan, its undo, the changes in words, the warnings and truth tables, for
	// the page (internal/links.Composed); Text the same for the model.
	Composed any
	Text     string
	// Notes says what needs the person's look (the warnings' codes) - and that the setup
	// combines channels (B or C take part), which needs the side effect named.
	Notes    []string
	Combines bool
	// Program is the hybrid's program, checked as a program proposal is (nil: none).
	Program *Checked
}

// AppliedLinks is what applying a link proposal did.
type AppliedLinks struct {
	// Status: done, or pending (a device has not taken it yet).
	Status string
	// Revision is the link list's after the apply (the undo names it); Result the per-step
	// result for the page.
	Revision string
	Result   any
	// Key and Written are the hybrid's program: its key and the revision written.
	Key     string
	Written string
}

// LinkApplier is the part of an Applier that checks and applies link proposals (nil or not
// implemented: no propose_links).
type LinkApplier interface {
	CheckLinks(ctx context.Context, in LinkInput) (*CheckedLinks, error)
	ApplyLinks(ctx context.Context, d DraftView, user string) (AppliedLinks, error)
	UndoLinks(ctx context.Context, d DraftView, user string) error
}

// LinkDraft is a link proposal's part of the card.
type LinkDraft struct {
	Interface string `json:"interface"`
	Revision  string `json:"revision"`
	Composed  any    `json:"composed"`
	// SideEffect is the model's sentence on what the setup does that may surprise.
	SideEffect string `json:"side_effect,omitempty"`
	// Status and Result are the apply's; Applied the link list's revision after it.
	Status  string `json:"status,omitempty"`
	Result  any    `json:"result,omitempty"`
	Applied string `json:"-"`
}

func (a *Assistant) linkApplier() LinkApplier {
	la, _ := a.o.Applier.(LinkApplier)
	return la
}

// linkTools are the read tools on the links.
func linkTools() map[string]*tool {
	ts := []*tool{
		{
			def: llm.Tool{Name: "list_links", Description: "List the direct links between devices: one line each with the interface, the sender and the receiver (names, addresses; for a virtual channel of an actuator output its letter A/B/C and role), the profile in words, the link's name, and marks (pending, internal = the device's own keys, programs that write the same channel). The first line gives each interface's link-list revision, which propose_links needs. Filter with device (Interface/ADDRESS) and query; 60 lines a page.",
				Schema: obj(map[string]any{"device": str("only the links of one device, as Interface/ADDRESS (optional)"), "query": str("text the line must contain (optional)"), "page": integer("page number, from 1")})},
			describe: func(in map[string]any) string { return strings.TrimSpace(sArg(in, "device") + " " + sArg(in, "query")) },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				head, lines, err := t.a.o.Links.LinkList(ctx, sArg(in, "device"), t.lang)
				if err != nil {
					return "", err
				}
				t.read(KindLinks + ":list")
				return head + "\n" + page(lines, sArg(in, "query"), iArg(in, "page", 1)), nil
			},
		},
		{
			def: llm.Tool{Name: "get_link", Description: "One direct link: both ends, its name, the profile it follows (id and name) and what it does in words, the receiver's (and the sender's) LINK values, the programs that write the receiver, and the interface's link-list revision.",
				Schema: obj(map[string]any{"interface": str("the interface, e.g. HmIP-RF"), "sender": str("the sender channel ADDRESS:CH"), "receiver": str("the receiver channel ADDRESS:CH")}, "interface", "sender", "receiver")},
			describe: func(in map[string]any) string { return sArg(in, "sender") + " → " + sArg(in, "receiver") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				t.read(KindLinks + ":list")
				return t.a.o.Links.Link(ctx, sArg(in, "interface"), sArg(in, "sender"), sArg(in, "receiver"), t.lang)
			},
		},
		{
			def: llm.Tool{Name: "link_candidates", Description: "Whether two channels can be linked directly - the same interface (Homematic IP and classic BidCos cannot be linked), link roles that meet - whether they are linked already (and how), the programs that write the receiver, and the profiles a new link can follow with the fields each leaves to choose (durations by prefix in seconds, levels and other values with their range). With only sender or only receiver: the channels it can be linked with. Channels as Interface/ADDRESS:CH.",
				Schema: obj(map[string]any{"sender": str("the sender channel, Interface/ADDRESS:CH"), "receiver": str("the receiver channel, Interface/ADDRESS:CH")})},
			describe: func(in map[string]any) string {
				return strings.Trim(sArg(in, "sender")+" → "+sArg(in, "receiver"), " →")
			},
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				s, r := sArg(in, "sender"), sArg(in, "receiver")
				if s == "" && r == "" {
					return "", errTool("name a sender, a receiver or both")
				}
				t.read(KindLinks + ":list")
				return t.a.o.Links.Candidates(ctx, s, r, t.lang)
			},
		},
		{
			def: llm.Tool{Name: "get_output_logic", Description: "An actuator output's virtual channels (Homematic IP: A, B, C): the channel that reports the real output (…_TRANSMITTER) and its level, each channel's logic combination (rule) in the WebUI's words, its level, its role, its power-up action and what feeds it (links with their profile, the device's own keys, week-program entries, programs); the formula and the output it gives; the week-program channel. Give any channel of the output (the transmitter, A, B or C) as Interface/ADDRESS:CH.",
				Schema: obj(map[string]any{"channel": str("a channel of the output, Interface/ADDRESS:CH")}, "channel")},
			describe: func(in map[string]any) string { return sArg(in, "channel") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				t.read(KindLinks + ":list")
				return t.a.o.Links.OutputLogic(ctx, sArg(in, "channel"), t.lang)
			},
		},
	}
	out := map[string]*tool{}
	for _, t := range ts {
		out[t.def.Name] = t
	}
	return out
}

// linkProposalTools is propose_links.
func linkProposalTools() map[string]*tool {
	change := map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
		"op":            map[string]any{"type": "string", "enum": []string{"create", "change", "delete", "move", "rule", "week"}},
		"sender":        str("create, change, delete, move: the sender channel ADDRESS:CH"),
		"receiver":      str("create, change, delete, move: the receiver channel ADDRESS:CH"),
		"to":            str("move: the other virtual channel of the same output the link moves to (e.g. the device's own keys from A to C)"),
		"profile":       integer("create (required), change: the profile id link_candidates lists"),
		"times":         map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "number"}, "description": "durations in seconds by the field's prefix, e.g. {\"SHORT_ON_TIME\": 180}"},
		"values":        map[string]any{"type": "object", "description": "create, change: the receiver's LINK values beyond the profile (e.g. {\"SHORT_ON_LEVEL\": 0.3}); week: the NN_WP_* entries"},
		"sender_values": map[string]any{"type": "object", "description": "the sender's LINK values (rarely needed)"},
		"name":          str("create, change: the link's name (optional; a new one is named after its ends)"),
		"description":   str("create, change: the link's description (optional)"),
		"channel":       str("rule: the virtual channel ADDRESS:CH; week: the week-program channel"),
		"rule":          str("rule: LOGIC_OR, LOGIC_AND, LOGIC_ANDINVERS, LOGIC_XOR, … (the output's LOGIC_COMBINATION)"),
		"rule_2":        str("rule: the slats' or colour's rule (LOGIC_COMBINATION_2), where the channel has one"),
	}, "required": []string{"op"}}
	return map[string]*tool{
		"propose_links": {
			def: llm.Tool{Name: "propose_links", Description: "Propose direct links on one interface: new links (with a profile from link_candidates), changes, deletions, moving a link to another virtual channel of the same output (the device's own keys from A to C), a virtual channel's rule, week-program entries - and for the hybrid one program beside them. All of it is one card the person applies at once, or not at all; it is checked like the link editor's plan (an error comes back with what is wrong - fix it and call again) and never applied without asking. Read first (list_links, get_link, link_candidates or get_output_logic) and pass the interface's link-list revision they show.",
				Schema: obj(map[string]any{
					"interface":   str("the interface, e.g. HmIP-RF"),
					"revision":    str("the interface's link-list revision as the read tools showed it"),
					"changes":     map[string]any{"type": "array", "items": change, "description": "the changes, in order"},
					"program":     map[string]any{"type": "object", "additionalProperties": false, "description": "the hybrid's program (optional): the whole YAML file, with key and base for a change of an existing one", "properties": map[string]any{"key": str("the program's key (a change)"), "base": str("its version as get_programs showed it"), "yaml": str("the whole YAML file")}, "required": []string{"yaml"}},
					"side_effect": str("one or two sentences on what the setup does that the person may not expect (needed when B or C take part or keys move)"),
					"summary":     str("one line saying what the proposal does, in the person's language"),
				}, "interface", "revision", "changes", "summary")},
			describe: func(in map[string]any) string { return sArg(in, "summary") },
			run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
				return t.proposeLinks(ctx, in)
			},
		},
	}
}

// proposeLinks checks a link proposal and shows it to the person; it is never applied here.
func (t *turn) proposeLinks(ctx context.Context, in map[string]any) (string, error) {
	la := t.a.linkApplier()
	summary, side := sArg(in, "summary"), sArg(in, "side_effect")
	if summary == "" {
		return "", errTool("summary is empty: say in one line what the proposal does")
	}
	t.c.mu.Lock()
	read := t.c.read[KindLinks+":list"]
	t.c.mu.Unlock()
	if !read {
		return "", errTool("read the links first (list_links, get_link, link_candidates or get_output_logic) and propose against the revision they show")
	}
	li := LinkInput{Interface: sArg(in, "interface"), Revision: sArg(in, "revision"), Lang: t.lang}
	if li.Revision == "" {
		return "", errTool("revision is empty: pass the interface's link-list revision the read tools showed")
	}
	raw, _ := json.Marshal(in["changes"])
	li.Changes = raw
	if p, ok := in["program"].(map[string]any); ok {
		li.Program = &ProgramPart{Key: sArg(p, "key"), Base: sArg(p, "base"), YAML: sArg(p, "yaml")}
		if li.Program.YAML == "" {
			return "", errTool("program.yaml is empty: pass the whole file, or leave program out")
		}
		if li.Program.Key != "" {
			t.c.mu.Lock()
			readP := t.c.read[KindProgram+":"+li.Program.Key]
			t.c.mu.Unlock()
			if !readP {
				return "", errTool("read the program with get_programs first, then propose against the version it shows")
			}
			if li.Program.Base == "" {
				return "", errTool("program.base is empty: pass the version get_programs showed")
			}
		}
		li.Program.YAML += "\n"
	}
	checked, err := la.CheckLinks(ctx, li)
	if err != nil {
		return "", errTool("the check refused it, nothing was proposed - fix it and propose again: " + err.Error())
	}
	if (checked.Combines || len(checked.Notes) > 0) && side == "" {
		return "", errTool("side_effect is empty: this setup combines virtual channels or moves keys - say in one or two sentences what it does that the person may not expect, and propose again")
	}
	pc := checked.Program
	if pc != nil && li.Program.Key != "" && pc.BaseRev != li.Program.Base {
		return "", errTool(fmt.Sprintf("the program changed since you read it (its version is %s now, not %s): read it again and propose against that", pc.BaseRev, li.Program.Base))
	}
	t.c.mu.Lock()
	if len(t.c.drafts) >= MaxProposals {
		t.c.mu.Unlock()
		return "", errTool(fmt.Sprintf("this conversation holds %d proposals already; ask the person to start a new conversation", MaxProposals))
	}
	t.c.nextDraft++
	d := &DraftView{ID: fmt.Sprintf("p%d", t.c.nextDraft), Kind: KindLinks, Name: summary, Summary: summary, State: Proposed,
		Links: &LinkDraft{Interface: li.Interface, Revision: li.Revision, Composed: checked.Composed, SideEffect: side}}
	if pc != nil {
		d.Key, d.Name, d.Base, d.BaseRev, d.Text, d.DryRun, d.Active, d.Flags, d.Item = li.Program.Key, pc.Name, pc.Base, pc.BaseRev, pc.Text, pc.DryRun, pc.Active, pc.Flags, pc.Item
		if li.Program.Key == "" {
			d.NewKey = pc.Key
		}
	}
	t.c.drafts = append(t.c.drafts, d)
	t.a.proposalEventLocked(t.c, d)
	id := d.ID
	t.c.mu.Unlock()

	var b strings.Builder
	fmt.Fprintf(&b, "Proposal %s is shown to the person as a card: they apply it, open it in the link editor or discard it. It is NOT applied yet - do not say it is. Link proposals are never applied without asking.\n", id)
	b.WriteString(checked.Text)
	if pc != nil {
		if li.Program.Key == "" {
			fmt.Fprintf(&b, "With it a new program; its key will be %s.\n", pc.Key)
		}
		if pc.Active != nil {
			fmt.Fprintf(&b, "Once applied the program is %s.\n", map[bool]string{true: "active", false: "inactive"}[*pc.Active])
		}
		if pc.DryRun != "" {
			b.WriteString(pc.DryRun + "\n")
		}
	}
	return b.String(), nil
}

// applyLinks writes a link proposal (a person's click). (called by apply)
func (a *Assistant) applyLinks(ctx context.Context, c *Conversation, d *DraftView, v DraftView, user string) (DraftView, error) {
	la := a.linkApplier()
	if la == nil {
		return v, &Error{CodeNotFound, "link proposals are off"}
	}
	res, err := la.ApplyLinks(ctx, v, user)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		d.Error = err.Error()
		a.proposalEventLocked(c, d)
		return *d, err
	}
	ld := *d.Links
	ld.Status, ld.Result, ld.Applied = res.Status, res.Result, res.Revision
	d.Links = &ld
	d.State, d.Error, d.Written = Applied, "", res.Written
	if d.Text != "" && d.Key == "" {
		d.NewKey = res.Key
	}
	a.proposalEventLocked(c, d)
	what := "the links are set up"
	if res.Status == "pending" {
		what = "the links are set up; a device has not taken them yet"
	}
	c.noticeLocked("the person applied proposal %s (%s)", d.ID, what)
	return *d, nil
}

// undoLinks takes an applied link proposal back.
func (a *Assistant) undoLinks(ctx context.Context, c *Conversation, d *DraftView, v DraftView, user string) (DraftView, error) {
	la := a.linkApplier()
	if la == nil {
		return v, &Error{CodeNotFound, "link proposals are off"}
	}
	err := la.UndoLinks(ctx, v, user)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		d.Error = err.Error()
		a.proposalEventLocked(c, d)
		return *d, err
	}
	d.State, d.Error = Undone, ""
	a.proposalEventLocked(c, d)
	c.noticeLocked("the person undid proposal %s: the links are as they were before it", d.ID)
	return *d, nil
}
