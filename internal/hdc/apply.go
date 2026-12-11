package hdc

import (
	"math"
	"sort"
	"strconv"
)

// ProfileProblem is a parameter a profile names that could not be written: the description does
// not have it (unknown-parameter), or the profile offers no value for it (empty-list).
type ProfileProblem struct {
	Param   string `json:"param"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ApplyProfile is homematic-device-config's EasyModeEngine.applyProfile: the link paramset after
// choosing a profile - the current values with the profile's constraints applied and UI_HINT set
// to the profile's id, so the CCU's own WebUI recognises the profile afterwards. With keepCurrent
// a current value a list or range of the profile allows stays (the default of the page's editor
// for the profile a link follows); without it every such parameter gets the profile's default
// (what the WebUI shows for a profile the link does not follow). A parameter the description does
// not have is reported, not written. The assistant's link proposals are completed with it, held to
// the same conformance cases as the TypeScript engine (kind "apply").
func ApplyProfile(p Profile, current map[string]any, desc map[string]Param, keepCurrent bool) (map[string]any, []ProfileProblem) {
	values := make(map[string]any, len(current)+len(p.Params)+1)
	for k, v := range current {
		values[k] = v
	}
	params := p.Params
	if keepCurrent {
		params = legacyParams(p)
	}
	var problems []ProfileProblem
	for _, name := range sortedNames(params) {
		c := params[name]
		if _, ok := desc[name]; !ok {
			problems = append(problems, ProfileProblem{Param: name, Code: "unknown-parameter",
				Message: "profile " + p.Key + " sets " + name + ", which this description does not have"})
			continue
		}
		var cur any
		if keepCurrent {
			cur = current[name]
		}
		v, ok := applyConstraint(c, cur)
		if !ok {
			problems = append(problems, ProfileProblem{Param: name, Code: "empty-list", Message: "profile " + p.Key + " offers no value for " + name})
			continue
		}
		values[name] = v
	}
	if _, ok := desc[UIHint]; ok {
		values[UIHint] = strconv.Itoa(p.ID)
	}
	return values, problems
}

// applyConstraint answers the value a constraint gives, keeping current where it allows it.
func applyConstraint(c Constraint, current any) (any, bool) {
	switch c.Kind {
	case "fixed":
		return c.Value, true
	case "list":
		if current != nil {
			for _, v := range c.Values {
				if sameValue(current, v) {
					return current, true
				}
			}
		}
		if c.Default != nil {
			return c.Default, true
		}
		if len(c.Values) > 0 {
			return c.Values[0], true
		}
		return nil, false
	case "range":
		n := math.NaN()
		switch x := current.(type) {
		case float64:
			n = x
		case nil:
		default:
			n = jsNumber(x)
		}
		if !math.IsNaN(n) && !math.IsInf(n, 0) && n >= c.Min && n <= c.Max {
			return n, true
		}
		if c.Default != nil {
			return c.Default, true
		}
		return c.Min, true
	}
	return nil, false
}

// sortedNames answers a profile's parameter names in order (the problems come in a fixed order).
func sortedNames(m map[string]Constraint) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// ParamLabel answers a LINK parameter's label in a language for a receiver channel type, the
// page's words for it ("" where the tables have none).
func (d *Data) ParamLabel(lang, channelType, param string) string {
	return d.labels(lang, channelType).label(param, nil)
}

// Label answers a profile's name in a language (its key where it has none).
func (p Profile) Label(lang string) string {
	if s := p.Name.Pick(lang); s != "" {
		return s
	}
	return p.Key
}

// FormField is one field of a profile's form as the page's simple view draws it: a duration
// (time: its unit and count parameters, named by Prefix) or a parameter (param: Params[0], with
// the ones it also sets).
type FormField struct {
	Kind   string   `json:"kind"`
	Label  string   `json:"label"`
	Prefix string   `json:"prefix,omitempty"`
	Params []string `json:"params"`
}

// FormFields answers the fields of a profile's form on a receiver channel type with its LINK
// description: what a person (and the assistant) chooses besides the profile.
func (d *Data) FormFields(lang, channelType string, p Profile, desc map[string]Param) []FormField {
	l := d.labels(lang, channelType)
	var out []FormField
	for _, f := range l.fields(&p, desc) {
		ff := FormField{Kind: f.kind, Params: f.params}
		if f.kind == "time" {
			ff.Prefix = timePrefix(f.pair)
			ff.Label = l.label(timePrefix(f.pair), nil)
			if ff.Label == "" {
				ff.Label = l.label(f.pair.unitParam, nil)
			}
			for _, c := range p.Controls {
				if c.Kind == "time" && (c.Prefix+"_BASE" == f.pair.unitParam || c.Prefix+"_UNIT" == f.pair.unitParam) {
					if s := l.label(timePrefix(f.pair), c.Label); s != "" {
						ff.Label = s
					}
				}
			}
		} else {
			for _, c := range p.Controls {
				if c.Kind == "param" && c.Param == f.param {
					ff.Label = l.label(f.param, c.Label)
				}
			}
			if ff.Label == "" {
				ff.Label = l.label(f.param, nil)
			}
		}
		out = append(out, ff)
	}
	return out
}

// EncodeDuration answers the two values of a duration pair (prefix SHORT_ON_TIME: its _BASE and
// _FACTOR, or _UNIT and _VALUE) for a number of seconds: the finest unit that holds it, rounded
// to that unit. ok false when the description has no such pair or the duration does not fit.
func EncodeDuration(desc map[string]Param, prefix string, seconds float64) (map[string]any, bool) {
	p := pairOf(desc, prefix+"_BASE")
	if p == nil {
		p = pairOf(desc, prefix+"_UNIT")
	}
	if p == nil || seconds < 0 || math.IsNaN(seconds) {
		return nil, false
	}
	for i, u := range p.units {
		n := jsRound(seconds / u.seconds)
		if n <= p.maxCount && math.Abs(n*u.seconds-seconds) <= math.Max(0.05, seconds*0.02) {
			return map[string]any{p.unitParam: float64(i), p.count: n}, true
		}
	}
	// the coarsest unit, rounded
	last := len(p.units) - 1
	if n := jsRound(seconds / p.units[last].seconds); n <= p.maxCount {
		return map[string]any{p.unitParam: float64(last), p.count: n}, true
	}
	return nil, false
}
