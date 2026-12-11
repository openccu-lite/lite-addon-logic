// Package links is what Logic knows about direct links: it reads them from the interface
// processes (getLinks, their LINK paramsets, the virtual channels' rules and levels), keeps them
// in memory until something changes them, and answers the link list and the output view - "what
// drives this output?" - for the page, and later for the assistant. The interface processes stay
// the only truth: nothing here is written to storage.
//
// virtual.go is the port of homematic-device-config's virtual.ts: the outputs of an actuator with
// their virtual channels A, B, C, and how their levels combine.
package links

import (
	"math"
	"sort"
	"strings"
)

// ChannelDesc is a channel or device description, the fields the links need.
type ChannelDesc struct {
	Address    string   `json:"ADDRESS"`
	Type       string   `json:"TYPE"`
	Parent     string   `json:"PARENT"`
	ParentType string   `json:"PARENT_TYPE"`
	Index      *int     `json:"INDEX"`
	Firmware   string   `json:"FIRMWARE"`
	Version    int      `json:"VERSION"`
	Paramsets  []string `json:"PARAMSETS"`
	Flags      int      `json:"FLAGS"`
	// RxMode is RX_MODE: how a device takes configuration data (nil where it is not given).
	RxMode *int   `json:"RX_MODE,omitempty"`
	Group  string `json:"GROUP"`
	// SourceRoles and TargetRoles are the link roles, space-separated in the description.
	SourceRoles string `json:"LINK_SOURCE_ROLES"`
	TargetRoles string `json:"LINK_TARGET_ROLES"`
}

// index is the channel number; -1 for a device address.
func (c ChannelDesc) index() int {
	if c.Index != nil {
		return *c.Index
	}
	at := strings.LastIndex(c.Address, ":")
	if at < 0 {
		return -1
	}
	n := 0
	for _, r := range c.Address[at+1:] {
		if r < '0' || r > '9' {
			return -1
		}
		n = n*10 + int(r-'0')
	}
	return n
}

// Letters are what eQ-3 and ELV call the three virtual channels of an output.
var Letters = []string{"A", "B", "C"}

// VirtualChannel is one virtual channel of an output.
type VirtualChannel struct {
	Address string `json:"address"`
	Type    string `json:"type"`
	// Letter is A, B or C by position; "" past the third.
	Letter   string `json:"letter,omitempty"`
	Position int    `json:"position"`
}

// VirtualOutput is one actuator output with its virtual channels.
type VirtualOutput struct {
	// Transmitter is the channel that reports the real output ("" where none is known).
	Transmitter string           `json:"transmitter,omitempty"`
	Family      string           `json:"family"`
	Channels    []VirtualChannel `json:"channels"`
	Combinable  bool             `json:"combinable"`
}

// IsVirtualReceiverType says whether a channel type is a virtual receiver of an actuator output.
func IsVirtualReceiverType(t string) bool {
	return strings.HasSuffix(t, "_VIRTUAL_RECEIVER") || t == "VIRTUAL_DIMMER" || strings.HasPrefix(t, "VIRTUAL_DUAL_WHITE")
}

// Family is what a virtual receiver type switches: switch, dimmer, shutter, blind or other.
func Family(t string) string {
	switch {
	case strings.HasPrefix(t, "SWITCH_"), strings.HasPrefix(t, "WATER_SWITCH_"), strings.HasPrefix(t, "ALARM_SWITCH_"):
		return "switch"
	case strings.HasPrefix(t, "DIMMER_"), t == "VIRTUAL_DIMMER", strings.HasPrefix(t, "VIRTUAL_DUAL_WHITE"):
		return "dimmer"
	case strings.HasPrefix(t, "SHUTTER_"):
		return "shutter"
	case strings.HasPrefix(t, "BLIND_"):
		return "blind"
	}
	return "other"
}

// VirtualOutputs answers the outputs of one device with their virtual channels, in channel order:
// on HmIP the channel right before a run of virtual channels of one type is the output's
// transmitter; on BidCos the run is split evenly over the real DIMMER channels, which come first.
func VirtualOutputs(channels []ChannelDesc) []VirtualOutput {
	var sorted []ChannelDesc
	for _, c := range channels {
		if c.index() >= 0 {
			sorted = append(sorted, c)
		}
	}
	sort.SliceStable(sorted, func(a, b int) bool { return sorted[a].index() < sorted[b].index() })
	var outputs []VirtualOutput
	var run []ChannelDesc
	runStart := 0
	flush := func() {
		if len(run) == 0 {
			return
		}
		first := run[0]
		if first.Type == "VIRTUAL_DIMMER" || strings.HasPrefix(first.Type, "VIRTUAL_DUAL_WHITE") {
			outputs = append(outputs, bidcosOutputs(run, sorted)...)
		} else {
			transmitter := ""
			if runStart > 0 && strings.HasSuffix(sorted[runStart-1].Type, "_TRANSMITTER") {
				transmitter = sorted[runStart-1].Address
			}
			outputs = append(outputs, output(run, transmitter))
		}
		run = nil
	}
	for i, c := range sorted {
		if !IsVirtualReceiverType(c.Type) {
			flush()
			continue
		}
		if len(run) > 0 {
			prev := run[len(run)-1]
			if prev.Type != c.Type || c.index() != prev.index()+1 {
				flush()
			}
		}
		if len(run) == 0 {
			runStart = i
		}
		run = append(run, c)
	}
	flush()
	return outputs
}

func bidcosOutputs(run, sorted []ChannelDesc) []VirtualOutput {
	var real []ChannelDesc
	for _, c := range sorted {
		if c.Type == "DIMMER" || strings.HasPrefix(c.Type, "DUAL_WHITE") {
			real = append(real, c)
		}
	}
	count := 1
	if len(real) > 0 && len(run)%len(real) == 0 {
		count = len(real)
	}
	size := len(run) / count
	out := make([]VirtualOutput, 0, count)
	for at := 0; at < count; at++ {
		transmitter := ""
		if count == len(real) {
			transmitter = real[at].Address
		}
		out = append(out, output(run[at*size:(at+1)*size], transmitter))
	}
	return out
}

func output(run []ChannelDesc, transmitter string) VirtualOutput {
	o := VirtualOutput{Transmitter: transmitter, Family: Family(run[0].Type), Combinable: len(run) > 1}
	for i, c := range run {
		v := VirtualChannel{Address: c.Address, Type: c.Type, Position: i}
		if i < len(Letters) {
			v.Letter = Letters[i]
		}
		o.Channels = append(o.Channels, v)
	}
	return o
}

// LogicRules are the 17 rules of LOGIC_COMBINATION in enum order (the same on HmIP and BidCos).
var LogicRules = []string{
	"LOGIC_INACTIVE", "LOGIC_OR", "LOGIC_AND", "LOGIC_XOR", "LOGIC_NOR", "LOGIC_NAND", "LOGIC_ORINVERS",
	"LOGIC_ANDINVERS", "LOGIC_PLUS", "LOGIC_MINUS", "LOGIC_MUL", "LOGIC_PLUSINVERS", "LOGIC_MINUSINVERS",
	"LOGIC_MULINVERS", "LOGIC_INVERSPLUS", "LOGIC_INVERSMINUS", "LOGIC_INVERSMUL",
}

// RuleOf answers the rule a MASTER value names: the index getParamset answers, or the name.
func RuleOf(v any) (string, bool) {
	switch x := v.(type) {
	case int:
		if x >= 0 && x < len(LogicRules) {
			return LogicRules[x], true
		}
	case float64:
		if x == math.Trunc(x) && x >= 0 && int(x) < len(LogicRules) {
			return LogicRules[int(x)], true
		}
	case string:
		for _, r := range LogicRules {
			if r == x {
				return r, true
			}
		}
	}
	return "", false
}

// CombineLevel is one step of the combination: the result so far r with this channel's level x
// (both 0..1) by this channel's rule.
func CombineLevel(rule string, r, x float64) float64 {
	switch rule {
	case "LOGIC_OR":
		return math.Max(r, x)
	case "LOGIC_AND":
		return math.Min(r, x)
	case "LOGIC_XOR":
		switch {
		case r == 0:
			return x
		case x == 0:
			return r
		}
		return 0
	case "LOGIC_NOR":
		return 1 - math.Max(r, x)
	case "LOGIC_NAND":
		return 1 - math.Min(r, x)
	case "LOGIC_ORINVERS":
		return math.Max(r, 1-x)
	case "LOGIC_ANDINVERS":
		return math.Min(r, 1-x)
	case "LOGIC_PLUS":
		return math.Min(1, r+x)
	case "LOGIC_MINUS":
		return math.Max(0, r-x)
	case "LOGIC_MUL":
		return r * x
	case "LOGIC_PLUSINVERS":
		return math.Min(1, r+(1-x))
	case "LOGIC_MINUSINVERS":
		return math.Max(0, r-(1-x))
	case "LOGIC_MULINVERS":
		return r * (1 - x)
	case "LOGIC_INVERSPLUS":
		return 1 - math.Min(1, r+x)
	case "LOGIC_INVERSMINUS":
		return 1 - math.Max(0, r-x)
	case "LOGIC_INVERSMUL":
		return 1 - r*x
	}
	return r // LOGIC_INACTIVE
}

// RuleStep is one channel of a combination: its rule and level.
type RuleStep struct {
	Rule  string  `json:"rule"`
	Level float64 `json:"level"`
}

// CombineLevels is the output of a group, (((0 o A) o B) o C), rounded to the 0.5 % a level holds.
func CombineLevels(steps []RuleStep) float64 {
	r := 0.0
	for _, s := range steps {
		r = CombineLevel(s.Rule, r, s.Level)
	}
	return math.Floor(r*200+0.5) / 200
}
