package links

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/openccu-lite/lite-addon-logic/internal/hdc"
)

// The assistant's link proposals (task 87, links-plan §7) on the write path's own code: the model
// names changes at the level of a profile - "link this key to that channel with profile 2, on-time
// 3 minutes", "B joins by AND", "move the device's keys from A to C" - and Compose turns them into
// a Plan the way the page's editor does (homematic-device-config's applyProfile, ported to
// hdc.ApplyProfile), with the plan that undoes it, the changes in the user's words and a truth
// table where B or C take part. The plan is checked by Check like every other; applying it is the
// editor's Apply. Nothing here writes.

// Change is one change of a proposal.
type Change struct {
	// Op is create, change, delete, move (a link's receiver to another channel of the same
	// output: the device's own keys from A to C), rule (a virtual channel's logic combination)
	// or week (entries of the device's week program).
	Op       string `json:"op"`
	Sender   string `json:"sender,omitempty"`
	Receiver string `json:"receiver,omitempty"`
	// To is a move's new receiver.
	To string `json:"to,omitempty"`
	// Profile is the profile a created or changed link follows (homematic-device-config's id).
	Profile *int `json:"profile,omitempty"`
	// Values are the receiver's LINK values over the profile's (create, change), or a week
	// step's NN_WP_* values; SenderValues the sender's LINK values.
	Values       map[string]any `json:"values,omitempty"`
	SenderValues map[string]any `json:"sender_values,omitempty"`
	// Times are durations of the receiver's form in seconds, by their prefix (SHORT_ON_TIME):
	// written as the pair of parameters the description has (base and factor).
	Times       map[string]float64 `json:"times,omitempty"`
	Name        string             `json:"name,omitempty"`
	Description string             `json:"description,omitempty"`
	// Channel is a rule's virtual channel or a week step's week-program channel; Rule and Rule2
	// the rule (LOGIC_COMBINATION and, on blinds and coloured lights, LOGIC_COMBINATION_2).
	Channel string `json:"channel,omitempty"`
	Rule    string `json:"rule,omitempty"`
	Rule2   string `json:"rule_2,omitempty"`
}

// Line is one change in the user's words.
type Line struct {
	Op       string `json:"op"`
	Sender   *End   `json:"sender,omitempty"`
	Receiver *End   `json:"receiver,omitempty"`
	To       *End   `json:"to,omitempty"`
	Channel  *End   `json:"channel,omitempty"`
	// Summary is what the link does afterwards, Before what it did ("Switch - on / off, 3 min").
	Summary string `json:"summary,omitempty"`
	Before  string `json:"before,omitempty"`
	// Rule, RuleText (the WebUI's words) and Was are a rule change's.
	Rule     string `json:"rule,omitempty"`
	RuleText string `json:"rule_text,omitempty"`
	Was      string `json:"was,omitempty"`
	WasText  string `json:"was_text,omitempty"`
	// Values are a week step's entries (as written).
	Values map[string]any `json:"values,omitempty"`
	// Profile is a new link's profile (the link editor opens on it).
	Profile *int `json:"profile,omitempty"`
}

// Warning codes of a proposal (the page has the words).
const (
	// WarnKeysMoved: the device's own keys act through another virtual channel afterwards.
	WarnKeysMoved = "keys-moved"
	// WarnRuleLater: a changed rule takes effect at the next level change of the output's
	// channels (measured on a DRS8, research §9.1).
	WarnRuleLater = "rule-later"
)

// Warning is what the person must know before applying.
type Warning struct {
	Code string `json:"code"`
	// Device is the device it is about (its name, else its address).
	Device string `json:"device,omitempty"`
	// Channel is the virtual channel it is about.
	Channel string `json:"channel,omitempty"`
}

// Table is the truth table of an output a proposal touches at B or C: every state of the
// channels something feeds, and the output by the rules afterwards.
type Table struct {
	Output     string   `json:"output"`
	OutputName string   `json:"output_name,omitempty"`
	Family     string   `json:"family"`
	Letters    []string `json:"letters"`
	Rules      []string `json:"rules"`
	// Varied says which channels take on and off in the rows (the others keep their level).
	Varied []bool     `json:"varied"`
	Rows   []TableRow `json:"rows"`
}

// TableRow is one state of the inputs (0..1, in the order of Letters) and the output.
type TableRow struct {
	Inputs []float64 `json:"inputs"`
	Output float64   `json:"output"`
}

// Composed is a proposal's plan with what goes with it.
type Composed struct {
	Plan     Plan      `json:"plan"`
	Undo     Plan      `json:"undo"`
	Lines    []Line    `json:"lines"`
	Warnings []Warning `json:"warnings,omitempty"`
	Tables   []Table   `json:"tables,omitempty"`
}

// ComposeError is a change that cannot be made, by its number (from 0).
type ComposeError struct {
	Change int
	Msg    string
}

func (e *ComposeError) Error() string { return fmt.Sprintf("change %d: %s", e.Change+1, e.Msg) }

// profileFor answers a pair's profiles and the one with an id.
func (r *Reader) profileFor(ctx context.Context, iface string, st *ifaceState, sender, receiver string, id int) (*hdc.Profile, []hdc.Profile, error) {
	if r.Data == nil {
		return nil, nil, errors.New("the device-configuration data is not there")
	}
	t := hdc.ProfileTypes(iface, end(st, receiver), end(st, sender), r.queries(ctx, iface, st))
	profiles := r.Data.ProfilesFor(t.ReceiverType, t.SenderType)
	var ids []string
	for i := range profiles {
		if profiles[i].ID == id {
			return &profiles[i], profiles, nil
		}
		ids = append(ids, fmt.Sprintf("%d", profiles[i].ID))
	}
	return nil, profiles, fmt.Errorf("the pair has no profile %d (it has %s: link_candidates lists them)", id, strings.Join(ids, ", "))
}

// profileWrites are what choosing a profile writes on a link's values: the profile's parameters
// the description has and UI_HINT, as the page's editor takes them (LinkForm's choose).
func profileWrites(p *hdc.Profile, values map[string]any, desc map[string]ParamDesc, keep bool) map[string]any {
	applied, _ := hdc.ApplyProfile(*p, values, desc, keep)
	out := map[string]any{}
	for param := range p.Params {
		if v, ok := applied[param]; ok {
			if _, in := desc[param]; in {
				out[param] = v
			}
		}
	}
	if v, ok := applied[hdc.UIHint]; ok {
		out[hdc.UIHint] = v
	}
	return out
}

// changed answers the values that differ from the ones a link has.
func changed(current, values map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range values {
		if c, ok := current[k]; !ok || !same(c, v) {
			out[k] = v
		}
	}
	return out
}

func merge(a, b map[string]any) map[string]any {
	out := make(map[string]any, len(a)+len(b))
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}

// summary answers what a link does with values, in a language.
func (r *Reader) summary(ctx context.Context, iface string, st *ifaceState, sender, receiver string, values map[string]any, lang string) string {
	if r.Data == nil {
		return ""
	}
	desc, err := r.description(ctx, iface, st, receiver, "LINK")
	if err != nil {
		return ""
	}
	return r.Data.Link(hdc.LinkRequest{Interface: iface, Sender: end(st, sender), Receiver: end(st, receiver), Description: desc,
		Values: values, Lang: lang, Queries: r.queries(ctx, iface, st)}).Summary
}

// Compose makes a proposal's plan from its changes on one interface, against the link list of
// revision (empty: the current one), and checks it. A change that cannot be made is a
// *ComposeError, a plan the check refuses a *CheckError; a moved list is ErrChanged.
func (r *Reader) Compose(ctx context.Context, iface, revision string, changes []Change, lang string) (*Composed, error) {
	if err := r.ensure(ctx); err != nil {
		return nil, err
	}
	states, _ := r.snapshot()
	st := states[iface]
	if st == nil || iface == r.Own {
		return nil, ErrNotFound
	}
	if revision != "" && revision != st.rev {
		return nil, ErrChanged
	}
	if len(changes) == 0 {
		return nil, &ComposeError{0, "there are no changes"}
	}
	names := r.namesOf(ctx)
	endp := func(a string) *End {
		e := endOf(iface, st, names, a, lang)
		return &e
	}
	out := &Composed{Plan: Plan{Interface: iface, Revision: st.rev}, Undo: Plan{Interface: iface}, Lines: []Line{}}
	var undo [][]Step // per change, reversed at the end
	touched := map[string]bool{}
	ruleChanged := map[string]bool{}
	channel := func(i int, a string) (ChannelDesc, error) {
		c, ok := st.channels[a]
		if !ok || !strings.Contains(a, ":") {
			return c, &ComposeError{i, "there is no channel " + a + " on " + iface}
		}
		return c, nil
	}
	seen := map[pair]bool{}
	for i, ch := range changes {
		p := pair{ch.Sender, ch.Receiver}
		if ch.Op == "create" || ch.Op == "change" || ch.Op == "delete" || ch.Op == "move" {
			if ch.Sender == "" || ch.Receiver == "" {
				return nil, &ComposeError{i, "sender and receiver are needed"}
			}
			if seen[p] {
				return nil, &ComposeError{i, "the link " + ch.Sender + " → " + ch.Receiver + " is in the proposal twice: one change per link"}
			}
			seen[p] = true
			for _, a := range []string{ch.Sender, ch.Receiver} {
				if _, err := channel(i, a); err != nil {
					return nil, err
				}
			}
		}
		_, linked := linkedIn(st, p)
		switch ch.Op {
		case "create":
			if linked {
				return nil, &ComposeError{i, "the link " + ch.Sender + " → " + ch.Receiver + " is there already: propose a change of it"}
			}
			if ch.Profile == nil {
				return nil, &ComposeError{i, "a new link needs a profile: link_candidates lists the pair's profiles"}
			}
			prof, _, err := r.profileFor(ctx, iface, st, ch.Sender, ch.Receiver, *ch.Profile)
			if err != nil {
				return nil, &ComposeError{i, err.Error()}
			}
			desc, err := r.description(ctx, iface, st, ch.Receiver, "LINK")
			if err != nil {
				return nil, err
			}
			base := hdc.Defaults(desc)
			times, err := encodeTimes(i, desc, ch.Times)
			if err != nil {
				return nil, err
			}
			values := merge(merge(profileWrites(prof, base, desc, false), ch.Values), times)
			name := ch.Name
			if name == "" {
				name = names.Name(iface, ch.Sender) + " → " + names.Name(iface, ch.Receiver)
				if strings.TrimSpace(name) == "→" {
					name = ""
				}
			}
			out.Plan.Steps = append(out.Plan.Steps, Step{Op: "add", Sender: ch.Sender, Receiver: ch.Receiver, Name: name, Description: ch.Description})
			if len(values) > 0 {
				out.Plan.Steps = append(out.Plan.Steps, Step{Op: "link", Sender: ch.Sender, Receiver: ch.Receiver, Side: "receiver", Values: values})
			}
			if len(ch.SenderValues) > 0 {
				out.Plan.Steps = append(out.Plan.Steps, Step{Op: "link", Sender: ch.Sender, Receiver: ch.Receiver, Side: "sender", Values: ch.SenderValues})
			}
			undo = append(undo, []Step{{Op: "remove", Sender: ch.Sender, Receiver: ch.Receiver}})
			out.Lines = append(out.Lines, Line{Op: "create", Sender: endp(ch.Sender), Receiver: endp(ch.Receiver), Profile: ch.Profile,
				Summary: r.summary(ctx, iface, st, ch.Sender, ch.Receiver, merge(base, values), lang)})
			touched[ch.Receiver] = true
		case "change":
			if !linked {
				return nil, &ComposeError{i, "there is no link " + ch.Sender + " → " + ch.Receiver + ": list_links shows the links"}
			}
			desc, err := r.description(ctx, iface, st, ch.Receiver, "LINK")
			if err != nil {
				return nil, err
			}
			current, err := r.read(ctx, iface, ch.Receiver, ch.Sender)
			if err != nil {
				return nil, err
			}
			values := map[string]any{}
			if ch.Profile != nil {
				prof, profiles, err := r.profileFor(ctx, iface, st, ch.Sender, ch.Receiver, *ch.Profile)
				if err != nil {
					return nil, &ComposeError{i, err.Error()}
				}
				own := false
				if d := hdc.DetectProfile(current, profiles); d != nil && d.ID == prof.ID {
					own = true
				}
				values = profileWrites(prof, current, desc, own)
			}
			times, err := encodeTimes(i, desc, ch.Times)
			if err != nil {
				return nil, err
			}
			values = changed(current, merge(merge(values, ch.Values), times))
			var senderWas, senderNew map[string]any
			if len(ch.SenderValues) > 0 {
				if senderWas, err = r.read(ctx, iface, ch.Sender, ch.Receiver); err != nil {
					return nil, err
				}
				senderNew = changed(senderWas, ch.SenderValues)
			}
			if len(values) == 0 && len(senderNew) == 0 && ch.Name == "" && ch.Description == "" {
				return nil, &ComposeError{i, "this changes nothing: the link has these values already"}
			}
			var back []Step
			if len(values) > 0 {
				out.Plan.Steps = append(out.Plan.Steps, Step{Op: "link", Sender: ch.Sender, Receiver: ch.Receiver, Side: "receiver", Values: values})
				old := map[string]any{}
				for k := range values {
					if v, ok := current[k]; ok {
						old[k] = v
					}
				}
				if w := writable(desc, old); len(w) > 0 {
					back = append(back, Step{Op: "link", Sender: ch.Sender, Receiver: ch.Receiver, Side: "receiver", Values: w})
				}
			}
			if len(senderNew) > 0 {
				out.Plan.Steps = append(out.Plan.Steps, Step{Op: "link", Sender: ch.Sender, Receiver: ch.Receiver, Side: "sender", Values: senderNew})
				old := map[string]any{}
				for k := range senderNew {
					if v, ok := senderWas[k]; ok {
						old[k] = v
					}
				}
				if sd, err := r.description(ctx, iface, st, ch.Sender, "LINK"); err == nil {
					if w := writable(sd, old); len(w) > 0 {
						back = append(back, Step{Op: "link", Sender: ch.Sender, Receiver: ch.Receiver, Side: "sender", Values: w})
					}
				}
			}
			if ch.Name != "" || ch.Description != "" {
				l, _ := linkedIn(st, p)
				name, descr := l.Name, l.Description
				if ch.Name != "" {
					name = ch.Name
				}
				if ch.Description != "" {
					descr = ch.Description
				}
				out.Plan.Steps = append(out.Plan.Steps, Step{Op: "info", Sender: ch.Sender, Receiver: ch.Receiver, Name: name, Description: descr})
				back = append(back, Step{Op: "info", Sender: ch.Sender, Receiver: ch.Receiver, Name: l.Name, Description: l.Description})
			}
			undo = append(undo, back)
			out.Lines = append(out.Lines, Line{Op: "change", Sender: endp(ch.Sender), Receiver: endp(ch.Receiver),
				Before: r.summary(ctx, iface, st, ch.Sender, ch.Receiver, current, lang), Summary: r.summary(ctx, iface, st, ch.Sender, ch.Receiver, merge(current, values), lang)})
		case "delete":
			if !linked {
				return nil, &ComposeError{i, "there is no link " + ch.Sender + " → " + ch.Receiver + ": list_links shows the links"}
			}
			b, err := r.before(ctx, iface, st, p)
			if err != nil {
				return nil, err
			}
			out.Plan.Steps = append(out.Plan.Steps, Step{Op: "remove", Sender: ch.Sender, Receiver: ch.Receiver})
			undo = append(undo, r.recreate(ctx, iface, st, b))
			out.Lines = append(out.Lines, Line{Op: "delete", Sender: endp(ch.Sender), Receiver: endp(ch.Receiver),
				Before: r.summary(ctx, iface, st, ch.Sender, ch.Receiver, b.receiver, lang)})
			touched[ch.Receiver] = true
		case "move":
			if !linked {
				return nil, &ComposeError{i, "there is no link " + ch.Sender + " → " + ch.Receiver + ": list_links shows the links"}
			}
			if _, err := channel(i, ch.To); err != nil {
				return nil, err
			}
			if !sameOutput(st, ch.Receiver, ch.To) {
				return nil, &ComposeError{i, ch.To + " is not another virtual channel of the output of " + ch.Receiver + ": a move stays within one output (A, B, C)"}
			}
			if _, ok := linkedIn(st, pair{ch.Sender, ch.To}); ok {
				return nil, &ComposeError{i, "the link " + ch.Sender + " → " + ch.To + " is there already"}
			}
			b, err := r.before(ctx, iface, st, p)
			if err != nil {
				return nil, err
			}
			moved := *b
			moved.link.Receiver = ch.To
			out.Plan.Steps = append(out.Plan.Steps, Step{Op: "remove", Sender: ch.Sender, Receiver: ch.Receiver})
			out.Plan.Steps = append(out.Plan.Steps, r.recreate(ctx, iface, st, &moved)...)
			undo = append(undo, append([]Step{{Op: "remove", Sender: ch.Sender, Receiver: ch.To}}, r.recreate(ctx, iface, st, b)...))
			out.Lines = append(out.Lines, Line{Op: "move", Sender: endp(ch.Sender), Receiver: endp(ch.Receiver), To: endp(ch.To),
				Summary: r.summary(ctx, iface, st, ch.Sender, ch.Receiver, b.receiver, lang)})
			if inDevice(ch.Sender, strings.SplitN(ch.Receiver, ":", 2)[0]) {
				dev, _, _ := strings.Cut(ch.Receiver, ":")
				out.Warnings = append(out.Warnings, Warning{Code: WarnKeysMoved, Device: nameOr(names.Name(iface, dev), dev), Channel: ch.To})
			}
			touched[ch.Receiver], touched[ch.To] = true, true
		case "rule":
			c, err := channel(i, ch.Channel)
			if err != nil {
				return nil, err
			}
			if !IsVirtualReceiverType(c.Type) {
				return nil, &ComposeError{i, ch.Channel + " is no virtual channel of an actuator output (get_output_logic shows them)"}
			}
			if ch.Rule == "" && ch.Rule2 == "" {
				return nil, &ComposeError{i, "rule is empty: name one, e.g. LOGIC_AND"}
			}
			current, err := r.read(ctx, iface, ch.Channel, "MASTER")
			if err != nil {
				return nil, err
			}
			values, old := map[string]any{}, map[string]any{}
			line := Line{Op: "rule", Channel: endp(ch.Channel)}
			for _, rc := range []struct{ param, rule string }{{"LOGIC_COMBINATION", ch.Rule}, {"LOGIC_COMBINATION_2", ch.Rule2}} {
				if rc.rule == "" {
					continue
				}
				want := strings.ToUpper(strings.TrimSpace(rc.rule))
				if !strings.HasPrefix(want, "LOGIC_") {
					want = "LOGIC_" + want
				}
				if was, _ := RuleOf(current[rc.param]); was == want {
					continue
				}
				values[rc.param] = want
				if v, ok := current[rc.param]; ok {
					old[rc.param] = v
				}
				if rc.param == "LOGIC_COMBINATION" {
					line.Rule = want
					line.Was, _ = RuleOf(current[rc.param])
					if r.Data != nil {
						f := r.Data.RuleFields(c.Type, lang, LogicRules)["LOGIC_COMBINATION"]
						line.RuleText, line.WasText = f.Options[line.Rule], f.Options[line.Was]
					}
				}
			}
			if len(values) == 0 {
				return nil, &ComposeError{i, ch.Channel + " has this rule already"}
			}
			out.Plan.Steps = append(out.Plan.Steps, Step{Op: "master", Channel: ch.Channel, Values: values})
			undo = append(undo, []Step{{Op: "master", Channel: ch.Channel, Values: old}})
			out.Lines = append(out.Lines, line)
			touched[ch.Channel], ruleChanged[ch.Channel] = true, true
		case "week":
			c, err := channel(i, ch.Channel)
			if err != nil {
				return nil, err
			}
			if !strings.HasSuffix(c.Type, "WEEK_PROFILE") {
				return nil, &ComposeError{i, ch.Channel + " is not the device's week program (get_output_logic names it)"}
			}
			if len(ch.Values) == 0 {
				return nil, &ComposeError{i, "values are empty: the NN_WP_* entries to write"}
			}
			current, err := r.read(ctx, iface, ch.Channel, "MASTER")
			if err != nil {
				return nil, err
			}
			values := changed(current, ch.Values)
			if len(values) == 0 {
				return nil, &ComposeError{i, "the week program has these entries already"}
			}
			old := map[string]any{}
			for k := range values {
				if v, ok := current[k]; ok {
					old[k] = v
				}
			}
			out.Plan.Steps = append(out.Plan.Steps, Step{Op: "master", Channel: ch.Channel, Values: values})
			undo = append(undo, []Step{{Op: "master", Channel: ch.Channel, Values: old}})
			out.Lines = append(out.Lines, Line{Op: "week", Channel: endp(ch.Channel), Values: values})
			// the entries' targets are the outputs of this device
			for _, o := range VirtualOutputs(st.devices[strings.SplitN(ch.Channel, ":", 2)[0]]) {
				for _, vc := range o.Channels {
					touched[vc.Address] = true
				}
			}
		default:
			return nil, &ComposeError{i, fmt.Sprintf("unknown op %q: create, change, delete, move, rule or week", ch.Op)}
		}
	}
	for i := len(undo) - 1; i >= 0; i-- {
		out.Undo.Steps = append(out.Undo.Steps, undo[i]...)
	}
	checked, err := r.Check(ctx, out.Plan)
	if err != nil {
		return nil, err
	}
	out.Plan = checked
	for c := range ruleChanged {
		out.Warnings = append(out.Warnings, Warning{Code: WarnRuleLater, Channel: c})
	}
	sort.SliceStable(out.Warnings, func(a, b int) bool {
		return out.Warnings[a].Code+out.Warnings[a].Channel < out.Warnings[b].Code+out.Warnings[b].Channel
	})
	out.Tables = r.tables(ctx, iface, st, out.Plan, touched, lang)
	return out, nil
}

// encodeTimes turns durations in seconds into their parameter pairs.
func encodeTimes(i int, desc map[string]ParamDesc, times map[string]float64) (map[string]any, error) {
	out := map[string]any{}
	for _, prefix := range sortedKeys(times) {
		v, ok := hdc.EncodeDuration(desc, prefix, times[prefix])
		if !ok {
			return nil, &ComposeError{i, fmt.Sprintf("%s: no duration of %g s on this channel (the prefix names a time field of the profile, e.g. SHORT_ON_TIME)", prefix, times[prefix])}
		}
		for k, x := range v {
			out[k] = x
		}
	}
	return out, nil
}

func nameOr(name, address string) string {
	if name != "" {
		return name
	}
	return address
}

// before reads what a link is now: its name, description and both sides' values.
func (r *Reader) before(ctx context.Context, iface string, st *ifaceState, p pair) (*before, error) {
	l, _ := linkedIn(st, p)
	b := &before{link: l}
	var err error
	if b.receiver, err = r.read(ctx, iface, p.receiver, p.sender); err != nil {
		return nil, err
	}
	if c, ok := st.channels[p.sender]; ok && hasParamset(c, "LINK") {
		b.sender, _ = r.read(ctx, iface, p.sender, p.receiver)
	}
	return b, nil
}

// sameOutput says whether two channels are virtual channels of one output.
func sameOutput(st *ifaceState, a, b string) bool {
	if a == b {
		return false
	}
	dev, _, _ := strings.Cut(a, ":")
	for _, o := range VirtualOutputs(st.devices[dev]) {
		in := map[string]bool{}
		for _, c := range o.Channels {
			in[c.Address] = true
		}
		if in[a] && in[b] {
			return true
		}
	}
	return false
}

// tables are the truth tables of the outputs a plan touches at B or C: the channels something
// feeds afterwards (links, the week program, programs) are taken on and off, the others keep the
// level they have; the rules are the ones after the plan.
func (r *Reader) tables(ctx context.Context, iface string, st *ifaceState, plan Plan, touched map[string]bool, lang string) []Table {
	var out []Table
	done := map[string]bool{}
	for a := range touched {
		dev, _, _ := strings.Cut(a, ":")
		for _, vo := range VirtualOutputs(st.devices[dev]) {
			id := outputID(vo)
			if done[id] || !vo.Combinable {
				continue
			}
			mine := false
			for _, c := range vo.Channels {
				mine = mine || touched[c.Address] && c.Letter != "A"
			}
			if !mine {
				continue
			}
			done[id] = true
			o, err := r.Output(ctx, iface, id, lang)
			if err != nil {
				continue
			}
			if t, ok := truthTable(o, plan, weekFed(st, plan)); ok {
				out = append(out, t)
			}
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Output < out[b].Output })
	return out
}

// weekFed are the virtual channels a plan's week-program entries target.
func weekFed(st *ifaceState, plan Plan) map[string]bool {
	out := map[string]bool{}
	for _, s := range plan.Steps {
		c := st.channels[s.Channel]
		if s.Op != "master" || !strings.HasSuffix(c.Type, "WEEK_PROFILE") {
			continue
		}
		dev, _, _ := strings.Cut(s.Channel, ":")
		for name, v := range s.Values {
			if !strings.HasSuffix(name, "_WP_TARGET_CHANNELS") {
				continue
			}
			mask, ok := number(v)
			if !ok {
				continue
			}
			for _, vc := range st.devices[dev] {
				if bit := TargetBit(vc.Address, st.devices[dev]); bit >= 0 && int(mask)&(1<<bit) != 0 {
					out[vc.Address] = true
				}
			}
		}
	}
	return out
}

// truthTable answers an output's table after a plan; week are the channels its week-program
// entries feed.
func truthTable(o *Output, plan Plan, week map[string]bool) (Table, bool) {
	t := Table{Output: o.ID, OutputName: o.TransmitterName, Family: o.Family}
	if t.OutputName == "" {
		t.OutputName = o.DeviceName
	}
	fed := map[string]bool{}
	for _, c := range o.Channels {
		fed[c.Address] = len(c.Feeders) > 0 || week[c.Address]
	}
	rules := map[string]string{}
	for _, c := range o.Channels {
		rules[c.Address] = c.Rule
	}
	for _, s := range plan.Steps {
		switch s.Op {
		case "add":
			if _, ok := fed[s.Receiver]; ok {
				fed[s.Receiver] = true
			}
		case "master":
			if v, ok := s.Values["LOGIC_COMBINATION"]; ok {
				if rule, ok := RuleOf(v); ok {
					rules[s.Channel] = rule
				}
			}
		}
	}
	var varied []int
	for i, c := range o.Channels {
		if c.Letter == "" {
			continue
		}
		rule := rules[c.Address]
		if rule == "" {
			return t, false
		}
		t.Letters = append(t.Letters, c.Letter)
		t.Rules = append(t.Rules, rule)
		v := fed[c.Address]
		t.Varied = append(t.Varied, v)
		if v {
			varied = append(varied, i)
		}
	}
	if len(varied) < 2 {
		return t, false
	}
	n := len(t.Letters)
	for mask := 0; mask < 1<<len(varied); mask++ {
		inputs := make([]float64, n)
		for i := 0; i < n; i++ {
			if c := o.Channels[i]; c.Level != nil {
				inputs[i] = c.Level.Value
			}
		}
		for bit, i := range varied {
			inputs[i] = float64(mask >> (len(varied) - 1 - bit) & 1)
		}
		steps := make([]RuleStep, n)
		for i := range steps {
			steps[i] = RuleStep{Rule: t.Rules[i], Level: inputs[i]}
		}
		t.Rows = append(t.Rows, TableRow{Inputs: inputs, Output: CombineLevels(steps)})
	}
	return t, true
}

// Pair is what a sender and a receiver can be to each other: linkable or why not, the link they
// have, the profiles a new link can follow and the programs that write the receiver.
type Pair struct {
	Sender   End    `json:"sender"`
	Receiver End    `json:"receiver"`
	SenderIf string `json:"sender_interface"`
	// Interface is the pair's interface ("" when they are on different ones).
	Interface string `json:"interface,omitempty"`
	Linkable  bool   `json:"linkable"`
	// Reason says why they cannot be linked: interfaces, roles.
	Reason string `json:"reason,omitempty"`
	// Linked: they are linked already; Summary what the link does.
	Linked   bool           `json:"linked,omitempty"`
	Summary  string         `json:"summary,omitempty"`
	Profiles []ProfileOffer `json:"profiles,omitempty"`
	Programs []ProgramRef   `json:"programs,omitempty"`
	// Revision is the interface's link list (a proposal names it).
	Revision string `json:"revision,omitempty"`
}

// ProfileOffer is a profile a pair can follow: what it is and the fields of its form - what it
// leaves to choose.
type ProfileOffer struct {
	ID          int          `json:"id"`
	Label       string       `json:"label"`
	Description string       `json:"description,omitempty"`
	Fields      []OfferField `json:"fields,omitempty"`
}

// OfferField is one field of a profile's form: a duration (kind time, set in seconds under its
// prefix) or a parameter (kind param) with the values the profile allows.
type OfferField struct {
	Kind   string `json:"kind"`
	Label  string `json:"label,omitempty"`
	Prefix string `json:"prefix,omitempty"`
	// Param is a param field's parameter; Min, Max (a range) or Values (a list) what the profile
	// allows, else the description's bounds; ValueList an enum's names; Default the profile's.
	Param     string   `json:"param,omitempty"`
	Type      string   `json:"type,omitempty"`
	Unit      string   `json:"unit,omitempty"`
	Min       any      `json:"min,omitempty"`
	Max       any      `json:"max,omitempty"`
	Values    []any    `json:"values,omitempty"`
	ValueList []string `json:"value_list,omitempty"`
	Default   any      `json:"default,omitempty"`
}

// PairOf answers what two channels ("Interface/ADDRESS:CH") can be to each other.
func (r *Reader) PairOf(ctx context.Context, sender, receiver, lang string) (*Pair, error) {
	if err := r.ensure(ctx); err != nil {
		return nil, err
	}
	si, sa, ok1 := strings.Cut(sender, "/")
	ri, ra, ok2 := strings.Cut(receiver, "/")
	states, _ := r.snapshot()
	sst, rst := states[si], states[ri]
	if !ok1 || !ok2 || sst == nil || rst == nil {
		return nil, ErrNotFound
	}
	sc, okS := sst.channels[sa]
	rc, okR := rst.channels[ra]
	if !okS || !okR || !strings.Contains(sa, ":") || !strings.Contains(ra, ":") {
		return nil, ErrNotFound
	}
	names := r.namesOf(ctx)
	p := &Pair{Sender: endOf(si, sst, names, sa, lang), Receiver: endOf(ri, rst, names, ra, lang), SenderIf: si}
	if w := r.writers(); w != nil {
		p.Programs = w[ri+"/"+ra]
	}
	switch {
	case si != ri:
		p.Reason = fmt.Sprintf("different interfaces (%s and %s): devices of different radio families cannot be linked directly", si, ri)
		return p, nil
	case si == r.Own:
		p.Reason = "Logic's own channels are not linked"
		return p, nil
	case sa == ra:
		p.Reason = "a channel is not linked with itself"
		return p, nil
	}
	p.Interface, p.Revision = si, sst.rev
	if l, ok := linkedIn(sst, pair{sa, ra}); ok {
		p.Linked, p.Linkable = true, true
		if v, err := r.view(ctx, si, sst, l, lang); err == nil {
			p.Summary = v.Summary
		}
		return p, nil
	}
	if !rolesMeet(sc.SourceRoles, rc.TargetRoles) {
		p.Reason = fmt.Sprintf("their link roles do not meet (sender %q, receiver %q)", sc.SourceRoles, rc.TargetRoles)
		return p, nil
	}
	p.Linkable = true
	if r.Data == nil {
		return p, nil
	}
	desc, _ := r.description(ctx, si, sst, ra, "LINK")
	t := hdc.ProfileTypes(si, end(sst, ra), end(sst, sa), r.queries(ctx, si, sst))
	for _, pr := range r.Data.ProfilesFor(t.ReceiverType, t.SenderType) {
		offer := ProfileOffer{ID: pr.ID, Label: pr.Label(lang), Description: pr.Description.Pick(lang)}
		for _, f := range r.Data.FormFields(lang, rc.Type, pr, desc) {
			of := OfferField{Kind: f.Kind, Label: f.Label}
			if f.Kind == "time" {
				of.Prefix = f.Prefix
			} else {
				d := desc[f.Params[0]]
				of.Param, of.Type, of.Unit, of.ValueList, of.Min, of.Max = f.Params[0], d.Type, d.Unit, d.ValueList, d.Min, d.Max
				if c, ok := pr.Params[f.Params[0]]; ok {
					switch c.Kind {
					case "range":
						of.Min, of.Max, of.Default = c.Min, c.Max, c.Default
					case "list":
						of.Values, of.Default = c.Values, c.Default
					case "fixed":
						continue
					}
				}
			}
			offer.Fields = append(offer.Fields, of)
		}
		p.Profiles = append(p.Profiles, offer)
	}
	return p, nil
}
