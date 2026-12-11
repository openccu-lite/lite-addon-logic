package links

import (
	"context"
	"strings"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"
)

// Level is a reported level: 0..1 (a switch's state as 0 or 1), the parameter it came from and
// since when the system has it.
type Level struct {
	Value float64   `json:"value"`
	Param string    `json:"param"`
	At    time.Time `json:"at,omitempty"`
}

// Powerup is what a virtual channel does when the device gets power (MASTER POWERUP_*): the
// jump target's name and, where there is one, the level.
type Powerup struct {
	Jump    string   `json:"jump"`
	OnLevel *float64 `json:"on_level,omitempty"`
}

// OutputChannel is one virtual channel of an output.
type OutputChannel struct {
	Letter  string `json:"letter,omitempty"`
	Address string `json:"address"`
	Name    string `json:"name,omitempty"`
	Type    string `json:"type"`
	// Rule and Rule2 are LOGIC_COMBINATION and LOGIC_COMBINATION_2 by name ("" where the channel
	// has none); RuleText and Rule2Text the WebUI's words for them, RuleLabel and Rule2Label its
	// labels of the two parameters (empty without the device-configuration data).
	Rule       string `json:"rule,omitempty"`
	Rule2      string `json:"rule_2,omitempty"`
	RuleText   string `json:"rule_text,omitempty"`
	Rule2Text  string `json:"rule_2_text,omitempty"`
	RuleLabel  string `json:"rule_label,omitempty"`
	Rule2Label string `json:"rule_2_label,omitempty"`
	// RuleOptions and Rule2Options are the rules the channel takes (its description's VALUE_LIST,
	// in enum order, narrowed to the WebUI's list for the channel's family where the
	// device-configuration data has one), with the WebUI's words; empty where it has no such
	// parameter.
	RuleOptions  []RuleOption `json:"rule_options,omitempty"`
	Rule2Options []RuleOption `json:"rule_2_options,omitempty"`
	Level        *Level       `json:"level,omitempty"`
	Level2       *Level       `json:"level_2,omitempty"`
	Powerup      *Powerup     `json:"powerup,omitempty"`
	Feeders      []Feeder     `json:"feeders"`
	Role         string       `json:"role,omitempty"`
}

// RuleOption is a rule a virtual channel can be set to, with the WebUI's words for it.
type RuleOption struct {
	Rule string `json:"rule"`
	Text string `json:"text,omitempty"`
}

// ruleOptions answers the rules a parameter takes: the description's VALUE_LIST in enum order,
// narrowed to the WebUI's options where words is not empty (switches offer 7 of the 17).
func ruleOptions(p ParamDesc, words map[string]string) []RuleOption {
	out := []RuleOption{}
	for _, v := range p.ValueList {
		rule, ok := RuleOf(v)
		if !ok {
			continue
		}
		text, known := words[rule]
		if len(words) > 0 && !known {
			continue
		}
		out = append(out, RuleOption{Rule: rule, Text: text})
	}
	return out
}

// Output is the output view's model: "what drives this output?".
type Output struct {
	Interface       string          `json:"interface"`
	ID              string          `json:"id"`
	Device          string          `json:"device"`
	DeviceName      string          `json:"device_name,omitempty"`
	DeviceType      string          `json:"device_type,omitempty"`
	Transmitter     string          `json:"transmitter,omitempty"`
	TransmitterName string          `json:"transmitter_name,omitempty"`
	Family          string          `json:"family"`
	Combinable      bool            `json:"combinable"`
	Channels        []OutputChannel `json:"channels"`
	// Result is what the transmitter reports (nil when the system has no value); Computed what
	// the levels and rules give by the formula, where every level and rule is known.
	Result   *Level   `json:"result,omitempty"`
	Computed *float64 `json:"computed,omitempty"`
	// LinksRevision is the interface's link list as read (a plan made here names it).
	LinksRevision string `json:"links_revision"`
	// WeekChannel is the device's week-program channel ("" for none).
	WeekChannel string `json:"week_channel,omitempty"`
	// Errors are reads that failed (the view shows what it has).
	Errors []string `json:"errors,omitempty"`
}

// OutputRef is one output of a device, for a device's list of outputs.
type OutputRef struct {
	Interface   string   `json:"interface"`
	ID          string   `json:"id"`
	Name        string   `json:"name,omitempty"`
	Family      string   `json:"family"`
	Combinable  bool     `json:"combinable"`
	Channels    []string `json:"channels"`
	Transmitter string   `json:"transmitter,omitempty"`
}

// Outputs lists the outputs of a device ("Interface/ADDRESS").
func (r *Reader) Outputs(ctx context.Context, device string) ([]OutputRef, error) {
	if err := r.ensure(ctx); err != nil {
		return nil, err
	}
	iface, addr, _ := strings.Cut(device, "/")
	states, _ := r.snapshot()
	st := states[iface]
	if st == nil || st.devices[addr] == nil {
		return nil, ErrNotFound
	}
	names := r.namesOf(ctx)
	out := []OutputRef{}
	for _, o := range VirtualOutputs(st.devices[addr]) {
		ref := OutputRef{Interface: iface, ID: outputID(o), Family: o.Family, Combinable: o.Combinable, Transmitter: o.Transmitter}
		ref.Name = names.Name(iface, ref.ID)
		for _, c := range o.Channels {
			ref.Channels = append(ref.Channels, c.Address)
		}
		out = append(out, ref)
	}
	return out, nil
}

// levelOf reads a state entry as a level.
func levelOf(e litesource.StateEntry) (*Level, bool) {
	if f, ok := e.Float(); ok {
		return &Level{Value: f, Param: e.Key, At: e.TS}, true
	}
	if b, ok := e.Bool(); ok {
		v := 0.0
		if b {
			v = 1
		}
		return &Level{Value: v, Param: e.Key, At: e.TS}, true
	}
	return nil, false
}

// Output answers the output view of one output, named by its id (transmitter or first channel).
func (r *Reader) Output(ctx context.Context, iface, id, lang string) (*Output, error) {
	if err := r.ensure(ctx); err != nil {
		return nil, err
	}
	states, _ := r.snapshot()
	st := states[iface]
	dev, _, _ := strings.Cut(id, ":")
	if st == nil || st.devices[dev] == nil {
		return nil, ErrNotFound
	}
	var vo *VirtualOutput
	outs := VirtualOutputs(st.devices[dev])
	for i := range outs {
		if outputID(outs[i]) == id {
			vo = &outs[i]
		}
	}
	if vo == nil {
		return nil, ErrNotFound
	}
	names := r.namesOf(ctx)
	devDesc := st.channels[dev]
	o := &Output{Interface: iface, ID: id, Device: dev, DeviceName: names.Name(iface, dev), DeviceType: devDesc.Type,
		Transmitter: vo.Transmitter, TransmitterName: names.Name(iface, vo.Transmitter), Family: vo.Family, Combinable: vo.Combinable,
		LinksRevision: st.rev}
	fail := func(err error) { o.Errors = append(o.Errors, err.Error()) }

	// the levels the system has: the virtual channels' and the transmitter's
	addrs := []string{}
	for _, c := range vo.Channels {
		addrs = append(addrs, c.Address)
	}
	if vo.Transmitter != "" {
		addrs = append(addrs, vo.Transmitter)
	}
	levels := map[string]*Level{}
	if snap, err := r.Lite.State(ctx, litesource.Filter{Interfaces: []string{iface}, Addresses: addrs, Keys: []string{"LEVEL", "STATE", "LEVEL_2"}}); err != nil {
		fail(err)
	} else {
		for _, e := range snap.Entries {
			if e.Interface != iface {
				continue
			}
			if l, ok := levelOf(e); ok {
				levels[e.Address+"/"+e.Key] = l
			}
		}
	}
	pick := func(address string, keys ...string) *Level {
		for _, k := range keys {
			if l := levels[address+"/"+k]; l != nil {
				return l
			}
		}
		return nil
	}
	if vo.Transmitter != "" {
		o.Result = pick(vo.Transmitter, "LEVEL", "STATE")
	}

	// the week program: its entries by target bit
	var week []WeekEntry
	for _, c := range st.devices[dev] {
		if strings.HasSuffix(c.Type, "_WEEK_PROFILE") {
			o.WeekChannel = c.Address
			values, err := r.paramset(ctx, iface, st, c.Address, "MASTER")
			if err != nil {
				fail(err)
				break
			}
			desc, _ := r.description(ctx, iface, st, c.Address, "MASTER")
			week = WeekEntries(values, desc)
			break
		}
	}
	writers := r.writers()
	steps := []RuleStep{}
	known := true
	for _, vc := range vo.Channels {
		ch := OutputChannel{Letter: vc.Letter, Address: vc.Address, Name: names.Name(iface, vc.Address), Type: vc.Type, Feeders: []Feeder{}}
		if values, err := r.paramset(ctx, iface, st, vc.Address, "MASTER"); err != nil {
			fail(err)
		} else {
			ch.Rule, _ = RuleOf(values["LOGIC_COMBINATION"])
			ch.Rule2, _ = RuleOf(values["LOGIC_COMBINATION_2"])
			var words, words2 map[string]string
			if r.Data != nil {
				fields := r.Data.RuleFields(vc.Type, lang, LogicRules)
				f, f2 := fields["LOGIC_COMBINATION"], fields["LOGIC_COMBINATION_2"]
				ch.RuleLabel, ch.RuleText = f.Label, f.Options[ch.Rule]
				words, words2 = f.Options, f2.Options
				if ch.Rule2 != "" {
					ch.Rule2Label, ch.Rule2Text = f2.Label, f2.Options[ch.Rule2]
				}
			}
			if desc, err := r.description(ctx, iface, st, vc.Address, "MASTER"); err == nil {
				if p, ok := desc["LOGIC_COMBINATION"]; ok {
					ch.RuleOptions = ruleOptions(p, words)
				}
				if p, ok := desc["LOGIC_COMBINATION_2"]; ok {
					ch.Rule2Options = ruleOptions(p, words2)
				}
				if _, ok := values["POWERUP_JUMPTARGET"]; ok {
					ch.Powerup = &Powerup{Jump: enumName(values["POWERUP_JUMPTARGET"], desc["POWERUP_JUMPTARGET"])}
					if l, ok := values["POWERUP_ON_LEVEL"].(float64); ok {
						ch.Powerup.OnLevel = &l
					}
				}
			}
		}
		ch.Level = pick(vc.Address, "LEVEL", "STATE")
		ch.Level2 = pick(vc.Address, "LEVEL_2")
		// what feeds it: links, the week program, programs
		for _, l := range st.links {
			if l.Receiver != vc.Address {
				continue
			}
			f := Feeder{Kind: "link", Sender: l.Sender, SenderName: names.Name(iface, l.Sender)}
			if inDevice(l.Sender, dev) {
				f.Kind = "internal"
			}
			sc := st.channels[l.Sender]
			f.SenderType, f.SenderClass = sc.Type, SenderClass(sc.Type, sc.SourceRoles)
			if v, err := r.view(ctx, iface, st, l, lang); err == nil {
				f.Summary, f.Custom = v.Summary, v.Custom
			}
			ch.Feeders = append(ch.Feeders, f)
		}
		if bit := TargetBit(vc.Address, st.devices[dev]); bit >= 0 {
			for i := range week {
				if week[i].Targets&(1<<bit) != 0 {
					ch.Feeders = append(ch.Feeders, Feeder{Kind: "week", Week: &week[i]})
				}
			}
		}
		for _, p := range writers[iface+"/"+vc.Address] {
			ch.Feeders = append(ch.Feeders, Feeder{Kind: "program", Program: p.Key, Name: p.Name})
		}
		levelSet := ch.Level != nil && ch.Level.Value != 0
		ch.Role = Role(vc.Letter, vo.Family, ch.Rule, ch.Feeders, levelSet)
		if ch.Rule == "" || ch.Level == nil {
			known = false
		} else {
			steps = append(steps, RuleStep{Rule: ch.Rule, Level: ch.Level.Value})
		}
		o.Channels = append(o.Channels, ch)
	}
	if known && o.Combinable {
		v := CombineLevels(steps)
		o.Computed = &v
	}
	return o, nil
}
