package hdc

import (
	"regexp"
	"strings"
)

// LogicRuleParams are the parameters of a virtual channel's MASTER paramset that hold a rule.
var LogicRuleParams = []string{"LOGIC_COMBINATION", "LOGIC_COMBINATION_2"}

// RuleField is a rule parameter of a virtual channel as the WebUI offers it: its label and the
// text of each rule by name (the engine's logicRuleFields, without the firmware narrowing).
type RuleField struct {
	Param   string
	Label   string
	Options map[string]string
}

type metaControl struct {
	Kind   string    `json:"kind"`
	Param  string    `json:"param"`
	Option string    `json:"option"`
	Label  Localized `json:"label"`
}

type preset struct {
	Presets []struct {
		Template string `json:"template"`
		Value    any    `json:"value"`
	} `json:"presets"`
}

var templateKey = regexp.MustCompile(`\$\{([^}]+)\}`)

// ruleSources loads the MASTER forms' rule controls by channel type and the rule option presets.
func (d *Data) ruleSources() (map[string][]metaControl, map[string]preset) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ruleControls == nil {
		d.ruleControls = map[string][]metaControl{}
		var meta map[string]struct {
			Controls []metaControl `json:"controls"`
		}
		if d.read("master-metadata.json", &meta) == nil {
			for t, m := range meta {
				for _, c := range m.Controls {
					if c.Kind == "param" && (c.Param == LogicRuleParams[0] || c.Param == LogicRuleParams[1]) {
						d.ruleControls[t] = append(d.ruleControls[t], c)
					}
				}
			}
		}
		d.rulePresets = map[string]preset{}
		var all map[string]preset
		if d.read("option-presets.json", &all) == nil {
			for k, p := range all {
				if strings.HasPrefix(k, "LOGIC_COMBINATION") {
					d.rulePresets[k] = p
				}
			}
		}
	}
	return d.ruleControls, d.rulePresets
}

// RuleFields answers the rule parameters of a virtual channel type with the WebUI's texts in
// lang, by parameter; rules names the 17 rules in enum order.
func (d *Data) RuleFields(channelType, lang string, rules []string) map[string]RuleField {
	controls, presets := d.ruleSources()
	l := d.labels(lang, channelType)
	out := map[string]RuleField{}
	for _, c := range controls[channelType] {
		if _, ok := out[c.Param]; ok {
			continue
		}
		option := c.Option
		if option == "" {
			option = "LOGIC_COMBINATION"
		}
		f := RuleField{Param: c.Param, Label: c.Label.Pick(lang), Options: map[string]string{}}
		if f.Label == "" {
			f.Label = l.uiLabel("stringTableLogicCombination")
		}
		for _, e := range presets[option].Presets {
			i, ok := e.Value.(float64)
			if !ok || i < 0 || int(i) >= len(rules) {
				continue
			}
			f.Options[rules[int(i)]] = templateKey.ReplaceAllStringFunc(e.Template, func(m string) string {
				return l.uiLabel(m[2 : len(m)-1])
			})
		}
		out[c.Param] = f
	}
	return out
}
