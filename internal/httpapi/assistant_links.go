package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/openccu-lite/lite-addon-logic/internal/assistant"
	"github.com/openccu-lite/lite-addon-logic/internal/links"
	"github.com/openccu-lite/lite-addon-logic/internal/service"
)

// The assistant's direct links (task 87): its read tools answer from the link reader the page's
// tab uses, as text; its proposals are composed and checked by the reader (links.Compose, the
// editor's Check) and applied by the editor's Apply, with the journal naming the assistant. A
// hybrid's program goes through the program proposals' own check and save.

// linkNote is the journal's note on what the assistant's proposals did.
const linkNote = "proposed by the assistant"

type assistantLinks struct {
	l Links
}

// NewAssistantLinks makes the link tools' view of the link reader (nil without one).
func NewAssistantLinks(o Options) assistant.LinkReader {
	if o.Links == nil {
		return nil
	}
	return &assistantLinks{l: o.Links}
}

// endText is a link end for the model: its name, address, and an output's letter and role.
func endText(e links.End) string {
	name := e.Name
	if name == "" {
		name = e.DeviceName
	}
	var parts []string
	parts = append(parts, e.Address)
	if e.Letter != "" {
		parts = append(parts, e.Letter)
		if e.Role != "" {
			parts = append(parts, "role "+e.Role)
		}
	}
	if name == "" {
		return strings.Join(parts, ", ")
	}
	return fmt.Sprintf("%s (%s)", name, strings.Join(parts, ", "))
}

func (x *assistantLinks) LinkList(ctx context.Context, device, lang string) (string, []string, error) {
	l, err := x.l.List(ctx, links.Query{Lang: lang, Device: device})
	if err != nil {
		return "", nil, err
	}
	var revs []string
	for _, i := range l.Interfaces {
		s := i.Name + " " + i.Revision
		if i.Error != "" {
			s += " (not read: " + i.Error + ")"
		}
		revs = append(revs, s)
	}
	head := "link-list revisions: " + strings.Join(revs, ", ")
	lines := make([]string, 0, len(l.Links))
	for _, r := range l.Links {
		parts := []string{r.Interface, endText(r.Sender) + " → " + endText(r.Receiver)}
		if r.Summary != "" {
			s := r.Summary
			if r.Profile != nil {
				s += fmt.Sprintf(" (profile %d)", r.Profile.ID)
			}
			parts = append(parts, s)
		}
		if r.Name != "" {
			parts = append(parts, "name: "+r.Name)
		}
		var marks []string
		if r.Internal {
			marks = append(marks, "internal: the device's own keys")
		}
		if r.Pending {
			marks = append(marks, "pending: a device has not taken it yet")
		}
		if r.Sender.Central {
			marks = append(marks, "from a virtual key of the central unit")
		}
		for _, p := range r.Programs {
			marks = append(marks, "program "+p.Key+" ("+p.Name+") writes the same channel")
		}
		if len(marks) > 0 {
			parts = append(parts, strings.Join(marks, "; "))
		}
		lines = append(lines, strings.Join(parts, " | "))
	}
	return head, lines, nil
}

// valuesText writes a paramset's values, sorted.
func valuesText(v map[string]any) string {
	keys := make([]string, 0, len(v))
	for k := range v {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = fmt.Sprintf("%s=%v", k, v[k])
	}
	return strings.Join(out, ", ")
}

func (x *assistantLinks) Link(ctx context.Context, iface, sender, receiver, lang string) (string, error) {
	d, err := x.l.Link(ctx, iface, sender, receiver, lang)
	if errors.Is(err, links.ErrNotFound) {
		return "", fmt.Errorf("there is no link %s → %s on %s: list_links shows the links", sender, receiver, iface)
	}
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s → %s\nlink-list revision: %s\n", iface, endText(d.Sender), endText(d.Receiver), d.LinksRevision)
	if d.Name != "" || d.Description != "" {
		fmt.Fprintf(&b, "name: %s; description: %s\n", d.Name, d.Description)
	}
	if d.Profile != nil {
		fmt.Fprintf(&b, "profile %d: %s\n", d.Profile.ID, d.Profile.Label)
	} else {
		b.WriteString("profile: none fits (expert values)\n")
	}
	fmt.Fprintf(&b, "what it does: %s\n", d.Summary)
	if d.Internal {
		b.WriteString("an internal link: the device's own keys\n")
	}
	if d.Pending {
		b.WriteString("pending: a device has not taken it yet\n")
	}
	for _, p := range d.Programs {
		fmt.Fprintf(&b, "program %s (%s) writes the same channel\n", p.Key, p.Name)
	}
	if d.ReceiverParamset != nil {
		fmt.Fprintf(&b, "receiver's LINK values: %s\n", valuesText(d.ReceiverParamset.Values))
	}
	if d.SenderParamset != nil {
		fmt.Fprintf(&b, "sender's LINK values: %s\n", valuesText(d.SenderParamset.Values))
	}
	return b.String(), nil
}

func (x *assistantLinks) Candidates(ctx context.Context, sender, receiver, lang string) (string, error) {
	var b strings.Builder
	if sender != "" && receiver != "" {
		p, err := x.l.PairOf(ctx, sender, receiver, lang)
		if errors.Is(err, links.ErrNotFound) {
			return "", fmt.Errorf("no such channel: give both as Interface/ADDRESS:CH (find_devices shows them)")
		}
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "sender: %s\nreceiver: %s\n", endText(p.Sender), endText(p.Receiver))
		if p.Receiver.Family != "" {
			fmt.Fprintf(&b, "the receiver is a virtual channel of an actuator output (%s): get_output_logic shows A, B, C and what feeds them\n", p.Receiver.Family)
		}
		for _, pr := range p.Programs {
			fmt.Fprintf(&b, "program %s (%s) writes the receiver\n", pr.Key, pr.Name)
		}
		switch {
		case !p.Linkable:
			fmt.Fprintf(&b, "cannot be linked directly: %s\n", p.Reason)
			return b.String(), nil
		case p.Linked:
			fmt.Fprintf(&b, "linked already on %s (link-list revision %s): %s - get_link shows it; propose a change of it, not a new one\n", p.Interface, p.Revision, p.Summary)
			return b.String(), nil
		}
		fmt.Fprintf(&b, "can be linked on %s (link-list revision %s); the profiles:\n", p.Interface, p.Revision)
		for _, pr := range p.Profiles {
			fmt.Fprintf(&b, "- profile %d: %s", pr.ID, pr.Label)
			if pr.Description != "" {
				fmt.Fprintf(&b, " - %s", pr.Description)
			}
			b.WriteString("\n")
			for _, f := range pr.Fields {
				if f.Kind == "time" {
					fmt.Fprintf(&b, "    %s: a duration, times.%s in seconds\n", f.Label, f.Prefix)
					continue
				}
				fmt.Fprintf(&b, "    %s: values.%s (%s", f.Label, f.Param, f.Type)
				switch {
				case len(f.Values) > 0:
					fmt.Fprintf(&b, ", one of %v", f.Values)
				case f.Min != nil || f.Max != nil:
					fmt.Fprintf(&b, ", %v to %v", f.Min, f.Max)
				}
				if f.Unit != "" {
					fmt.Fprintf(&b, ", unit %s", f.Unit)
				}
				if len(f.ValueList) > 0 {
					fmt.Fprintf(&b, ", names %s", strings.Join(f.ValueList, "/"))
				}
				if f.Default != nil {
					fmt.Fprintf(&b, ", default %v", f.Default)
				}
				b.WriteString(")\n")
			}
		}
		return b.String(), nil
	}
	channel, asSender := sender, true
	if channel == "" {
		channel, asSender = receiver, false
	}
	cs, err := x.l.Candidates(ctx, channel, asSender, lang)
	if errors.Is(err, links.ErrNotFound) {
		return "", fmt.Errorf("no such channel %s: give it as Interface/ADDRESS:CH (find_devices shows them)", channel)
	}
	if err != nil {
		return "", err
	}
	if len(cs) == 0 {
		return "(no channel on its interface can be linked with it)", nil
	}
	what := "receivers it can be linked to"
	if !asSender {
		what = "senders that can be linked to it"
	}
	fmt.Fprintf(&b, "%s (on its interface; not linked with it yet):\n", what)
	for _, c := range cs {
		s := "- " + c.Interface + "/" + endText(c.End)
		if !c.Profiles {
			s += " (expert values only, no profile)"
		}
		b.WriteString(s + "\n")
	}
	return b.String(), nil
}

// pct writes a level 0..1 as a percentage.
func pct(v float64) string { return fmt.Sprintf("%g %%", float64(int(v*1000+0.5))/10) }

func (x *assistantLinks) OutputLogic(ctx context.Context, channel, lang string) (string, error) {
	iface, addr, ok := strings.Cut(channel, "/")
	dev, _, _ := strings.Cut(addr, ":")
	if !ok || dev == "" {
		return "", fmt.Errorf("give the channel as Interface/ADDRESS:CH")
	}
	refs, err := x.l.Outputs(ctx, iface+"/"+dev)
	if errors.Is(err, links.ErrNotFound) {
		return "", fmt.Errorf("there is no device %s on %s", dev, iface)
	}
	if err != nil {
		return "", err
	}
	var id string
	for _, r := range refs {
		if r.Transmitter == addr {
			id = r.ID
		}
		for _, c := range r.Channels {
			if c == addr {
				id = r.ID
			}
		}
	}
	if id == "" {
		if len(refs) == 0 {
			return fmt.Sprintf("%s has no actuator output with virtual channels: a link to it is a plain link (on BidCos switch and blind actuators priorities need a program)", dev), nil
		}
		var ids []string
		for _, r := range refs {
			ids = append(ids, r.ID+" ("+strings.Join(r.Channels, ", ")+")")
		}
		return fmt.Sprintf("%s is not a channel of an output; the device's outputs: %s", addr, strings.Join(ids, "; ")), nil
	}
	o, err := x.l.Output(ctx, iface, id, lang)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s (%s), output %s: a %s actuator\n", iface, o.DeviceName, o.DeviceType, o.ID, o.Family)
	if o.Transmitter != "" {
		fmt.Fprintf(&b, "the real output is reported by %s (%s)", o.Transmitter, o.TransmitterName)
		if o.Result != nil {
			fmt.Fprintf(&b, ": %s now", pct(o.Result.Value))
		}
		b.WriteString(" - read and trigger on this channel, not on A\n")
	}
	if !o.Combinable {
		b.WriteString("one virtual channel only: nothing to combine\n")
	}
	formula := "0"
	for _, c := range o.Channels {
		if c.Letter == "" {
			continue
		}
		rule := strings.TrimPrefix(c.Rule, "LOGIC_")
		if rule == "" {
			rule = "?"
		}
		formula = fmt.Sprintf("(%s %s %s)", formula, rule, c.Letter)
	}
	fmt.Fprintf(&b, "output = %s", formula)
	if o.Computed != nil {
		fmt.Fprintf(&b, " = %s by the levels now", pct(*o.Computed))
	}
	b.WriteString("\n")
	for _, c := range o.Channels {
		fmt.Fprintf(&b, "%s %s (%s): rule %s", c.Letter, c.Address, c.Name, c.Rule)
		if c.RuleText != "" {
			fmt.Fprintf(&b, " (%q)", c.RuleText)
		}
		if c.Rule2 != "" {
			fmt.Fprintf(&b, ", second rule %s", c.Rule2)
		}
		if c.Level != nil {
			fmt.Fprintf(&b, ", level %s", pct(c.Level.Value))
		}
		if c.Role != "" {
			fmt.Fprintf(&b, ", role %s", c.Role)
		}
		if c.Powerup != nil {
			fmt.Fprintf(&b, ", at power-up %s", c.Powerup.Jump)
			if c.Powerup.OnLevel != nil {
				fmt.Fprintf(&b, " (on level %g)", *c.Powerup.OnLevel)
			}
		}
		b.WriteString("\n")
		if len(c.Feeders) == 0 {
			b.WriteString("  fed by nothing\n")
		}
		for _, f := range c.Feeders {
			switch f.Kind {
			case "link", "internal":
				what := "link from"
				if f.Kind == "internal" {
					what = "the device's own key"
				}
				fmt.Fprintf(&b, "  %s %s (%s, %s): %s\n", what, f.SenderName, f.Sender, f.SenderClass, f.Summary)
			case "week":
				w := f.Week
				fmt.Fprintf(&b, "  week-program entry %d: weekdays mask %d, %02d:%02d", w.N, w.Weekdays, w.Hour, w.Minute)
				if w.Condition != "" && w.Condition != "FIXED" {
					fmt.Fprintf(&b, " (%s %s %+d)", w.Condition, w.Astro, w.AstroOffset)
				}
				if w.Level != nil {
					fmt.Fprintf(&b, " → %s", pct(*w.Level))
				}
				b.WriteString("\n")
			case "program":
				fmt.Fprintf(&b, "  program %s (%s)\n", f.Program, f.Name)
			default:
				fmt.Fprintf(&b, "  %s\n", f.Kind)
			}
		}
	}
	if o.WeekChannel != "" {
		fmt.Fprintf(&b, "the device's week program: %s (its entries' NN_WP_TARGET_CHANNELS mask: bit n is the n-th virtual channel of the device)\n", o.WeekChannel)
	}
	for _, e := range o.Errors {
		fmt.Fprintf(&b, "could not read: %s\n", e)
	}
	return b.String(), nil
}

// The warnings in words for the model (the page has its own).
var warningText = map[string]string{
	links.WarnKeysMoved: "the device's own keys of %s act through %s afterwards: they only switch as far as the rules let them, and a level they set there stays until the keys change it - say so clearly",
	links.WarnRuleLater: "the changed rule of %[2]s takes effect at the next level change of one of the output's channels, not at once",
}

func lineText(l links.Line) string {
	end := func(e *links.End) string {
		if e == nil {
			return ""
		}
		return endText(*e)
	}
	switch l.Op {
	case "create":
		return fmt.Sprintf("new link %s → %s: %s", end(l.Sender), end(l.Receiver), l.Summary)
	case "change":
		return fmt.Sprintf("change %s → %s: %s → %s", end(l.Sender), end(l.Receiver), l.Before, l.Summary)
	case "delete":
		return fmt.Sprintf("delete %s → %s (%s)", end(l.Sender), end(l.Receiver), l.Before)
	case "move":
		return fmt.Sprintf("move %s from %s to %s (%s)", end(l.Sender), end(l.Receiver), end(l.To), l.Summary)
	case "rule":
		return fmt.Sprintf("rule of %s: %s → %s", end(l.Channel), l.Was, l.Rule)
	case "week":
		return fmt.Sprintf("week program %s: %s", end(l.Channel), valuesText(l.Values))
	}
	return l.Op
}

func composedText(c *links.Composed) string {
	var b strings.Builder
	fmt.Fprintf(&b, "The plan on %s:\n", c.Plan.Interface)
	for _, l := range c.Lines {
		b.WriteString("- " + lineText(l) + "\n")
	}
	if len(c.Warnings) > 0 {
		b.WriteString("Tell the person:\n")
		for _, w := range c.Warnings {
			fmt.Fprintf(&b, "- "+warningText[w.Code]+"\n", w.Device, w.Channel)
		}
	}
	for _, t := range c.Tables {
		fmt.Fprintf(&b, "Truth table of %s (%s; rules", t.OutputName, t.Output)
		for i, l := range t.Letters {
			fmt.Fprintf(&b, " %s %s", l, strings.TrimPrefix(t.Rules[i], "LOGIC_"))
		}
		b.WriteString("; 1 = on or 100 %):\n" + strings.Join(t.Letters, " ") + " | output\n")
		for _, r := range t.Rows {
			in := make([]string, len(r.Inputs))
			for i, v := range r.Inputs {
				in[i] = fmt.Sprintf("%g", v)
			}
			fmt.Fprintf(&b, "%s | %g\n", strings.Join(in, " "), r.Output)
		}
	}
	return b.String()
}

// combines says whether a plan makes virtual channels work together: a link into B or C, a rule.
func combines(c *links.Composed) bool {
	if len(c.Tables) > 0 {
		return true
	}
	for _, l := range c.Lines {
		switch {
		case l.Op == "rule", l.Op == "week":
			return true
		case l.Receiver != nil && l.Receiver.Letter != "" && l.Receiver.Letter != "A",
			l.To != nil && l.To.Letter != "" && l.To.Letter != "A":
			return true
		}
	}
	return false
}

func (x *assistantApplier) CheckLinks(ctx context.Context, in assistant.LinkInput) (*assistant.CheckedLinks, error) {
	if x.links == nil {
		return nil, errors.New("direct links are not available")
	}
	var changes []links.Change
	if err := json.Unmarshal(in.Changes, &changes); err != nil {
		return nil, fmt.Errorf("changes is not a list of changes: %v", err)
	}
	c, err := x.links.Compose(ctx, in.Interface, in.Revision, changes, in.Lang)
	switch {
	case errors.Is(err, links.ErrChanged):
		return nil, errors.New("the links of " + in.Interface + " changed since you read them: read them again (list_links) and propose against the new revision")
	case errors.Is(err, links.ErrNotFound):
		return nil, errors.New("there is no interface " + in.Interface + " with links (HmIP-RF, BidCos-RF, BidCos-Wired)")
	case err != nil:
		return nil, err
	}
	out := &assistant.CheckedLinks{Composed: c, Text: composedText(c), Combines: combines(c)}
	for _, w := range c.Warnings {
		if w.Code == links.WarnKeysMoved {
			out.Notes = append(out.Notes, w.Code)
		}
	}
	if in.Program != nil {
		p, err := x.Check(ctx, assistant.KindProgram, in.Program.Key, in.Program.YAML)
		if err != nil {
			return nil, fmt.Errorf("the program: %w", err)
		}
		if len(p.Flags) > 0 {
			return nil, fmt.Errorf("the program: a link proposal's program sends nothing out and uses no secret (%s)", flagsOf(p.Flags))
		}
		out.Program = p
	}
	return out, nil
}

func flagsOf(fs []assistant.Flag) string {
	out := make([]string, len(fs))
	for i, f := range fs {
		out[i] = f.Kind + " " + f.Target
	}
	return strings.Join(out, ", ")
}

func composedOf(d assistant.DraftView) (*links.Composed, error) {
	if d.Links == nil {
		return nil, errors.New("not a link proposal")
	}
	c, ok := d.Links.Composed.(*links.Composed)
	if !ok {
		return nil, errors.New("not a link proposal")
	}
	return c, nil
}

func stepFault(res *links.Result) string {
	for _, s := range res.Steps {
		if s.Status == links.StepFailed {
			return s.Error
		}
	}
	return "a step failed"
}

func (x *assistantApplier) ApplyLinks(ctx context.Context, d assistant.DraftView, user string) (assistant.AppliedLinks, error) {
	c, err := composedOf(d)
	if err != nil || x.links == nil {
		return assistant.AppliedLinks{}, errors.Join(err, errors.New("direct links are not available"))
	}
	plan := c.Plan
	plan.Note = linkNote
	res, err := x.links.Apply(ctx, plan, user)
	switch {
	case errors.Is(err, links.ErrChanged):
		return assistant.AppliedLinks{}, errors.New("the links changed since the proposal was made: nothing was written; ask for a new proposal")
	case err != nil:
		return assistant.AppliedLinks{}, err
	case res.Status == links.StepFailed:
		return assistant.AppliedLinks{}, errors.New("failed, nothing was kept: " + stepFault(res))
	}
	out := assistant.AppliedLinks{Status: res.Status, Revision: res.Revision, Result: res}
	if d.Text == "" {
		return out, nil
	}
	// the hybrid's program, saved as a program proposal is; when that fails the links are undone
	pd := d
	pd.Kind = assistant.KindProgram
	key, rev, err := x.Apply(ctx, pd, user)
	if err != nil {
		undo := c.Undo
		undo.Revision, undo.Note = res.Revision, linkNote
		if ur, uerr := x.links.Apply(ctx, undo, user); uerr != nil || ur.Status == links.StepFailed {
			return assistant.AppliedLinks{}, fmt.Errorf("the program could not be saved (%v), and undoing the links failed too: check them in the link editor", err)
		}
		return assistant.AppliedLinks{}, fmt.Errorf("the program could not be saved, the links were undone: %w", err)
	}
	out.Key, out.Written = key, rev
	return out, nil
}

func (x *assistantApplier) UndoLinks(ctx context.Context, d assistant.DraftView, user string) error {
	c, err := composedOf(d)
	if err != nil || x.links == nil {
		return errors.Join(err, errors.New("direct links are not available"))
	}
	if d.Text != "" {
		// the program first only when it is still as written: then nothing is left half undone
		key := d.Key + d.NewKey
		data, err := x.page.svc.Current(service.KindProgram, key)
		if err != nil || service.Revision(data) != d.Written {
			return errors.New("the program was changed since it was applied: undo the links in the link editor and the program in its history")
		}
	}
	undo := c.Undo
	undo.Revision, undo.Note = d.Links.Applied, "the assistant's proposal undone"
	res, err := x.links.Apply(ctx, undo, user)
	switch {
	case errors.Is(err, links.ErrChanged):
		return errors.New("the links changed since the proposal was applied: nothing was undone; change them in the link editor")
	case err != nil:
		return err
	case res.Status == links.StepFailed:
		return errors.New("undoing failed, nothing was changed: " + stepFault(res))
	}
	if d.Text != "" {
		pd := d
		pd.Kind = assistant.KindProgram
		if err := x.Undo(ctx, pd, user); err != nil {
			return fmt.Errorf("the links are undone, the program not: %w", err)
		}
	}
	return nil
}
