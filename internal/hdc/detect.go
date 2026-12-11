package hdc

import (
	"math"
	"sort"
	"strconv"
	"strings"
)

// ExpertProfileID is the profile "expert": no constraints, every parameter editable.
const ExpertProfileID = 0

// UIHint is the LINK parameter the CCU stores the chosen profile in.
const UIHint = "UI_HINT"

var expertProfile = Profile{ID: ExpertProfileID, Key: "expert",
	Name:        Localized{"de": "Experte", "en": "Expert"},
	Description: Localized{"de": "Alle Parameter des Verknuepfungs-Parametersatzes", "en": "All link paramset parameters"},
	Params:      map[string]Constraint{}}

// ProfilesFor answers the profiles a receiver folder offers a sender file, the expert profile
// included, by id: the alias chain followed, the values an older WebUI wrote added for detection.
func (d *Data) ProfilesFor(receiver, sender string) []Profile {
	resolved := ResolveAlias(receiver, d.aliasTable())
	src := d.senderProfiles(resolved, sender)
	list := withLegacyValues(resolved, sender, src)
	hasExpert := false
	for _, p := range list {
		if p.ID == ExpertProfileID {
			hasExpert = true
		}
	}
	if !hasExpert {
		list = append(list, expertProfile)
	}
	sort.SliceStable(list, func(a, b int) bool { return list[a].ID < list[b].ID })
	return list
}

// ResolveAlias follows the alias chain, stopping at the first repetition.
func ResolveAlias(receiver string, aliases map[string]string) string {
	cur := receiver
	seen := map[string]bool{cur: true}
	for next, ok := aliases[cur]; ok && !seen[next]; next, ok = aliases[cur] {
		cur = next
		seen[cur] = true
	}
	return cur
}

// DetectProfile answers the profile a link's receiver-side LINK paramset follows: the one UI_HINT
// names when it fits (or is the expert profile), else the first fitting one by id, else one an
// older WebUI's values fit, else the hinted one; nil when nothing fits and there is no hint.
func DetectProfile(values map[string]any, profiles []Profile) *Profile {
	var byHint *Profile
	if hint, ok := values[UIHint]; ok && hint != nil && hint != "" {
		h := jsString(hint)
		for i := range profiles {
			if strconv.Itoa(profiles[i].ID) == h {
				byHint = &profiles[i]
				break
			}
		}
	}
	if byHint != nil && (byHint.ID == ExpertProfileID || fits(byHint.Params, values)) {
		return byHint
	}
	sorted := append([]Profile(nil), profiles...)
	sort.SliceStable(sorted, func(a, b int) bool { return sorted[a].ID < sorted[b].ID })
	for i := range sorted {
		if sorted[i].ID != ExpertProfileID && fits(sorted[i].Params, values) {
			return &sorted[i]
		}
	}
	for i := range sorted {
		if sorted[i].ID != ExpertProfileID && sorted[i].Legacy != nil && fits(legacyParams(sorted[i]), values) {
			return &sorted[i]
		}
	}
	return byHint
}

// fits says whether every named parameter the link has holds, and the link has at least one.
func fits(params map[string]Constraint, values map[string]any) bool {
	present := 0
	for name, c := range params {
		v, ok := values[name]
		if !ok {
			continue
		}
		if !holds(c, v) {
			return false
		}
		present++
	}
	return present > 0
}

func holds(c Constraint, v any) bool {
	switch c.Kind {
	case "fixed":
		return sameValue(v, c.Value)
	case "list":
		for _, e := range c.Values {
			if sameValue(v, e) {
				return true
			}
		}
		return false
	case "range":
		if s, ok := v.(string); ok && s == "" {
			return true
		}
		n := jsNumber(v)
		if math.IsNaN(n) {
			return true // an enum name where the range counts indices rules nothing out
		}
		if n >= c.Min && n <= c.Max {
			return true
		}
		if c.Default != nil {
			return n == jsNumber(c.Default) && isNumber(c.Default)
		}
		return false
	}
	return false
}

func isNumber(v any) bool {
	_, ok := v.(float64)
	return ok
}

// sameValue compares loosely, as the profile data is text while the CCU sends numbers, and an
// enum is a name on HmIP and an index on BidCos.
func sameValue(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if a == b {
		return true
	}
	ab, aIsBool := a.(bool)
	bb, bIsBool := b.(bool)
	if aIsBool || bIsBool {
		return jsTruthy(a, ab, aIsBool) == jsTruthy(b, bb, bIsBool)
	}
	l, r := jsNumber(a), jsNumber(b)
	if !math.IsNaN(l) && !math.IsNaN(r) {
		return l == r
	}
	return jsString(a) == jsString(b)
}

func jsTruthy(v any, b, isBool bool) bool {
	if isBool {
		return b
	}
	switch x := v.(type) {
	case float64:
		return x != 0 && !math.IsNaN(x)
	case string:
		return x != ""
	}
	return v != nil
}

// jsNumber is JavaScript's Number(v) for the values a paramset holds.
func jsNumber(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case bool:
		if x {
			return 1
		}
		return 0
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return 0
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || strings.ContainsAny(s, "_") {
			return math.NaN()
		}
		return f
	}
	return math.NaN()
}

// jsString is JavaScript's String(v).
func jsString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case bool:
		return strconv.FormatBool(x)
	}
	return ""
}

// The values an older WebUI wrote (B-98 of homematic-device-config): LONG_PROFILE_ACTION_TYPE 5 of
// the shutter profiles before June 2026.
const longProfileActionType = "LONG_PROFILE_ACTION_TYPE"

var (
	legacyShutter = map[int]map[string][]any{
		1: {longProfileActionType: {5.0, 1.0}},
		2: {longProfileActionType: {5.0, 1.0}},
		3: {longProfileActionType: {5.0}},
		4: {longProfileActionType: {5.0, 1.0}},
	}
	legacyBlind  = map[int]map[string][]any{3: {longProfileActionType: {5.0, 1.0}}}
	legacyValues = map[string]map[string]map[int]map[string][]any{
		"SHUTTER_VIRTUAL_RECEIVER": {
			"DISPLAY_INPUT_TRANSMITTER": legacyShutter, "DISPLAY_LEVEL_INPUT_TRANSMITTER": legacyShutter,
			"KEY_TRANSCEIVER": legacyShutter, "MULTI_MODE_INPUT_TRANSMITTER_1": legacyShutter,
			"MULTI_MODE_INPUT_TRANSMITTER_3": legacyShutter, "MULTI_MODE_INPUT_TRANSMITTER_4": legacyShutter,
		},
		"BLIND_VIRTUAL_RECEIVER": {
			"DISPLAY_INPUT_TRANSMITTER": legacyBlind, "DISPLAY_LEVEL_INPUT_TRANSMITTER": legacyBlind,
			"KEY_TRANSCEIVER": legacyBlind, "MULTI_MODE_INPUT_TRANSMITTER_1": legacyBlind,
			"MULTI_MODE_INPUT_TRANSMITTER_3": legacyBlind, "MULTI_MODE_INPUT_TRANSMITTER_4": legacyBlind,
			"ROTARY_CONTROL_TRANSCEIVER_2": legacyBlind, "ROTARY_CONTROL_TRANSCEIVER_3": legacyBlind,
			"SWITCH_TRANSCEIVER": legacyBlind,
		},
	}
)

func withLegacyValues(receiver, sender string, profiles []Profile) []Profile {
	out := append([]Profile(nil), profiles...)
	table := legacyValues[receiver][sender]
	if table == nil {
		return out
	}
	for i, p := range out {
		legacy := map[string][]any{}
		for param, values := range table[p.ID] {
			if _, ok := p.Params[param]; ok {
				legacy[param] = values
			}
		}
		if len(legacy) > 0 {
			out[i].Legacy = legacy
		}
	}
	return out
}

// legacyParams are a profile's constraints widened by the values an older WebUI wrote.
func legacyParams(p Profile) map[string]Constraint {
	params := make(map[string]Constraint, len(p.Params))
	for k, v := range p.Params {
		params[k] = v
	}
	for param, values := range p.Legacy {
		c := params[param]
		switch c.Kind {
		case "fixed":
			list := []any{c.Value}
			for _, v := range values {
				if v != c.Value {
					list = append(list, v)
				}
			}
			params[param] = Constraint{Kind: "list", Values: list, Default: c.Value}
		case "list":
			list := append([]any(nil), c.Values...)
			for _, v := range values {
				found := false
				for _, e := range c.Values {
					if e == v {
						found = true
					}
				}
				if !found {
					list = append(list, v)
				}
			}
			c.Values = list
			params[param] = c
		}
	}
	return params
}
