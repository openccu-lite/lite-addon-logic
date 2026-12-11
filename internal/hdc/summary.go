package hdc

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Param is one parameter's description in a paramset description.
type Param struct {
	Type      string    `json:"TYPE"`
	Min       any       `json:"MIN"`
	Max       any       `json:"MAX"`
	Default   any       `json:"DEFAULT"`
	ValueList []string  `json:"VALUE_LIST"`
	Special   []Special `json:"SPECIAL"`
	Unit      string    `json:"UNIT"`
	// Operations is the bit set of what the parameter allows (1 read, 2 write, 4 event); 0 where
	// the description does not say.
	Operations int `json:"OPERATIONS"`
}

// Special is one SPECIAL value of a parameter (NOT_USED …).
type Special struct {
	ID    string `json:"ID"`
	Value any    `json:"VALUE"`
}

func (p Param) bound(which string) (float64, bool) {
	v := p.Min
	if which == "MAX" {
		v = p.Max
	}
	switch x := v.(type) {
	case float64:
		return x, true
	case string:
		if p.Type == "ENUM" {
			for i, s := range p.ValueList {
				if s == x {
					return float64(i), true
				}
			}
		}
	}
	return 0, false
}

func (p Param) isSpecial(v float64) bool {
	for _, s := range p.Special {
		if f, ok := s.Value.(float64); ok && f == v {
			return true
		}
	}
	return false
}

// The duration encodings: BidCos's eight fixed time bases and HmIP's unit enums.
var (
	timeBases     = []float64{0.1, 1, 5, 10, 60, 300, 600, 3600}
	timeBaseNames = []string{"BASE_100_MS", "BASE_1_S", "BASE_5_S", "BASE_10_S", "BASE_1_M", "BASE_5_M", "BASE_10_M", "BASE_1_H"}
	unitSeconds   = map[string]float64{"10MS": 0.01, "100MS": 0.1, "S": 1, "1S": 1, "5S": 5, "10S": 10, "M": 60, "1M": 60,
		"5M": 300, "10M": 600, "H": 3600, "1H": 3600, "D": 86400}
)

type durationUnit struct {
	name    string
	seconds float64
}

// durationPair is a duration held in two parameters: base/factor or unit/value.
type durationPair struct {
	name      string
	unitParam string
	count     string
	units     []durationUnit
	maxCount  float64
}

func durationUnits(names []string, secondsOf func(string) (float64, bool)) []durationUnit {
	out := make([]durationUnit, 0, len(names))
	for _, n := range names {
		s, ok := secondsOf(n)
		if !ok {
			return nil
		}
		out = append(out, durationUnit{n, s})
	}
	return out
}

// pairOf answers the duration pair whose unit parameter is param, if it is one.
func pairOf(desc map[string]Param, param string) *durationPair {
	p := desc[param]
	if name, ok := strings.CutSuffix(param, "_BASE"); ok {
		factor, ok := desc[name+"_FACTOR"]
		if !ok {
			return nil
		}
		names := p.ValueList
		if names == nil {
			names = timeBaseNames
		}
		units := durationUnits(names, func(n string) (float64, bool) {
			for i, b := range timeBaseNames {
				if b == n {
					return timeBases[i], true
				}
			}
			return 0, false
		})
		if units == nil {
			return nil
		}
		maxCount, ok := factor.bound("MAX")
		if !ok {
			maxCount = 31
		}
		return &durationPair{name: strings.TrimSuffix(name, "_TIME"), unitParam: param, count: name + "_FACTOR", units: units, maxCount: maxCount}
	}
	if name, ok := strings.CutSuffix(param, "_UNIT"); ok {
		count, ok := desc[name+"_VALUE"]
		if !ok || len(p.ValueList) == 0 {
			return nil
		}
		maxCount, ok := count.bound("MAX")
		units := durationUnits(p.ValueList, func(n string) (float64, bool) { s, ok := unitSeconds[n]; return s, ok })
		if !ok || units == nil {
			return nil
		}
		return &durationPair{name: name, unitParam: param, count: name + "_VALUE", units: units, maxCount: maxCount}
	}
	return nil
}

func round1(v float64) float64 { return jsRound(v*10) / 10 }

// jsRound is Math.round: halves round up.
func jsRound(v float64) float64 { return math.Floor(v + 0.5) }

// read decodes the pair's duration; ok false when a half is missing or out of range.
func (p *durationPair) read(values map[string]any) (seconds float64, maximal, ok bool) {
	idx := -1
	switch u := values[p.unitParam].(type) {
	case float64:
		if u == math.Trunc(u) && u >= 0 && int(u) < len(p.units) {
			idx = int(u)
		}
	case string:
		for i, x := range p.units {
			if x.name == u {
				idx = i
				break
			}
		}
	}
	c, isNum := values[p.count].(float64)
	if idx < 0 || !isNum || c != math.Trunc(c) || c < 0 || c > p.maxCount {
		return 0, false, false
	}
	return round1(p.units[idx].seconds * c), idx == len(p.units)-1 && c == p.maxCount, true
}

// FormatDuration writes a duration as the engine does: "300 ms", "3 min", "1,5 h".
func FormatDuration(seconds float64, lang string) string {
	value, unit := seconds, "s"
	switch {
	case seconds < 1:
		value, unit = seconds*1000, "ms"
	case seconds < 60:
	case seconds < 3600:
		value, unit = seconds/60, "min"
	default:
		value, unit = seconds/3600, "h"
	}
	text := strconv.FormatFloat(jsRound(value*100)/100, 'f', -1, 64)
	if lang == "de" {
		text = strings.Replace(text, ".", ",", 1)
	}
	return text + " " + unit
}

// field is one field of a profile's form, the parts the summary reads.
type field struct {
	kind   string // time, param
	id     string
	params []string
	param  string
	pair   *durationPair
}

func (f field) named(name string) bool {
	if f.id == name || strings.HasSuffix(f.id, ":"+name) {
		return true
	}
	for _, p := range f.params {
		if p == name {
			return true
		}
	}
	return f.kind == "time" && timePrefix(f.pair) == name
}

func timePrefix(p *durationPair) string {
	return strings.TrimSuffix(strings.TrimSuffix(p.unitParam, "_BASE"), "_UNIT")
}

// labels answers the WebUI's words for the summary in one language.
type labels struct {
	d           *Data
	lang        string
	chain       []*translations
	over        *overrides
	channelType string
}

func (d *Data) labels(lang, channelType string) *labels {
	l := &labels{d: d, lang: lang, over: d.overrides(), channelType: channelType}
	seen := map[string]bool{}
	for _, x := range []string{lang, "en", "de"} {
		if seen[x] {
			continue
		}
		seen[x] = true
		if t := d.table(x); t != nil {
			l.chain = append(l.chain, t)
		}
	}
	return l
}

func dedupe(list []string) []string {
	seen := map[string]bool{}
	out := list[:0:0]
	for _, s := range list {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func identifiers(v string) []string {
	return dedupe([]string{v, strings.ToUpper(v), strings.ToUpper(strings.ReplaceAll(v, " ", "_"))})
}

var (
	pressPrefix      = regexp.MustCompile(`(?i)^(?:SHORT|LONG)_`)
	pressPrefixExact = regexp.MustCompile(`^(?:SHORT|LONG)_`)
)

func lookupKeys(suffix, channelType string) []string {
	stripped := pressPrefix.ReplaceAllString(suffix, "")
	forms := []string{suffix}
	if stripped != suffix {
		forms = append(forms, stripped)
	}
	var out []string
	for _, form := range forms {
		bare := identifiers(form)
		if channelType == "" {
			out = append(out, bare...)
			continue
		}
		var qualified []string
		for _, t := range identifiers(channelType) {
			qualified = append(qualified, t+"|"+form)
		}
		out = append(out, qualified...)
		for _, q := range qualified {
			out = append(out, strings.ToUpper(q))
		}
		out = append(out, bare...)
	}
	return dedupe(out)
}

func (l *labels) first(get func(*translations) map[string]string, keys []string) (string, bool) {
	for _, t := range l.chain {
		m := get(t)
		for _, k := range keys {
			if s, ok := m[k]; ok && s != "" {
				return s, true
			}
		}
	}
	return "", false
}

func (l *labels) parameter(param string) string {
	if s, ok := l.first(func(t *translations) map[string]string { return t.Parameters }, lookupKeys(param, l.channelType)); ok {
		return s
	}
	return param
}

func (l *labels) uiLabel(key string) string {
	if s, ok := l.first(func(t *translations) map[string]string { return t.UILabels }, dedupe([]string{key, strings.ToLower(key)})); ok {
		return s
	}
	return key
}

func (l *labels) byKey(key string) string {
	if s := l.uiLabel(key); s != key {
		return s
	}
	if s, ok := l.first(func(t *translations) map[string]string { return t.Parameters }, lookupKeys(key, "")); ok {
		return s
	}
	return key
}

type paramOverride struct {
	labelKey   string
	label      Localized
	expertOnly *bool
}

func (l *labels) override(param string) (paramOverride, bool) {
	stripped := pressPrefixExact.ReplaceAllString(param, "")
	names := []string{param}
	if stripped != param {
		names = []string{stripped, param}
	}
	keys := append([]string(nil), names...)
	if l.channelType != "" {
		for _, n := range names {
			keys = append(keys, l.channelType+"|"+n)
		}
	}
	var found paramOverride
	any := false
	for _, k := range keys {
		e, ok := l.over.Parameters[k]
		if !ok {
			continue
		}
		any = true
		if e.LabelKey != "" {
			found.labelKey = e.LabelKey
		}
		if e.Label != nil {
			found.label = e.Label
		}
		if e.ExpertOnly != nil {
			found.expertOnly = e.ExpertOnly
		}
	}
	return found, any
}

// label is parameterLabel: the overlay's, the form's own, the string table's; "" for none.
func (l *labels) label(param string, own Localized) string {
	o, _ := l.override(param)
	if o.labelKey != "" {
		return l.byKey(o.labelKey)
	}
	if s := o.label.Pick(l.lang); s != "" {
		return s
	}
	if s := own.Pick(l.lang); s != "" {
		return s
	}
	if s := l.parameter(param); s != param {
		return s
	}
	return ""
}

func (l *labels) expertOnly(param string) bool {
	if o, _ := l.override(param); o.expertOnly != nil && *o.expertOnly {
		return true
	}
	for _, p := range l.over.Master[l.channelType].ExpertOnly {
		if p == param {
			return true
		}
	}
	return false
}

// fields are the profile's form on this device: the controls whose parameters the description
// has, as fields the simple view offers (not kept to experts, with a label).
func (l *labels) fields(p *Profile, desc map[string]Param) []field {
	var out []field
	drawn := map[string]bool{}
	for _, c := range p.Controls {
		ok := true
		for _, r := range c.Requires {
			if _, has := desc[r]; !has {
				ok = false
			}
		}
		if !ok {
			continue
		}
		switch c.Kind {
		case "time":
			pair := pairOf(desc, c.Prefix+"_BASE")
			if pair == nil {
				pair = pairOf(desc, c.Prefix+"_UNIT")
			}
			if pair == nil || drawn["time:"+pair.name] {
				continue
			}
			drawn["time:"+pair.name] = true
			if c.ExpertOnly || l.expertOnly(pair.name) || l.expertOnly(pair.unitParam) {
				continue
			}
			if l.label(timePrefix(pair), c.Label) == "" && l.label(pair.unitParam, nil) == "" {
				continue
			}
			out = append(out, field{kind: "time", id: "time:" + pair.name, params: []string{pair.unitParam, pair.count}, pair: pair})
		case "param":
			if _, has := desc[c.Param]; !has || drawn["param:"+c.Param] {
				continue
			}
			drawn["param:"+c.Param] = true
			if c.ExpertOnly || l.expertOnly(c.Param) || l.label(c.Param, c.Label) == "" {
				continue
			}
			params := []string{c.Param}
			for _, a := range c.Also {
				if _, has := desc[a]; has {
					params = append(params, a)
				}
			}
			out = append(out, field{kind: "param", id: "param:" + c.Param, params: params, param: c.Param})
		}
	}
	return out
}

var (
	stateDuration = regexp.MustCompile(`(?:^|_)(?:ON|OFF)_TIME$`)
	onLevel       = regexp.MustCompile(`(?:^|_)ON_LEVEL$`)
)

func (f field) summaryKind() bool {
	switch f.kind {
	case "time":
		return stateDuration.MatchString(timePrefix(f.pair))
	case "param":
		return stateDuration.MatchString(f.param) || onLevel.MatchString(f.param)
	}
	return false
}

func (l *labels) valueText(f field, values map[string]any, desc map[string]Param) (string, bool) {
	if f.kind == "time" {
		s, maximal, ok := f.pair.read(values)
		if !ok || s == 0 || maximal {
			return "", false
		}
		return FormatDuration(s, l.lang), true
	}
	p, has := desc[f.param]
	v, isNum := values[f.param].(float64)
	if !isNum || !has || p.isSpecial(v) {
		return "", false
	}
	if onLevel.MatchString(f.param) {
		if v > 0 && v < 1 {
			return strconv.FormatFloat(jsRound(v*100), 'f', -1, 64) + " %", true
		}
		return "", false
	}
	maxV, ok := p.bound("MAX")
	if !ok {
		maxV = math.Inf(1)
	}
	if v > 0 && v < maxV {
		return FormatDuration(v, l.lang), true
	}
	return "", false
}

// SummaryValues is how many values a summary names at most.
const SummaryValues = 2

func (l *labels) summaryValues(receiverType string, fields []field, values map[string]any, desc map[string]Param) []string {
	var candidates []field
	if chosen := l.over.Links[receiverType].Summary; chosen != nil {
		for _, name := range chosen {
			for _, f := range fields {
				if f.named(name) {
					candidates = append(candidates, f)
				}
			}
		}
	} else {
		for _, f := range fields {
			long := false
			for _, p := range f.params {
				if strings.HasPrefix(p, "LONG_") {
					long = true
				}
			}
			if !long && f.summaryKind() {
				candidates = append(candidates, f)
			}
		}
	}
	out := []string{}
	for _, f := range candidates {
		text, ok := l.valueText(f, values, desc)
		if ok && !contains(out, text) {
			out = append(out, text)
		}
		if len(out) == SummaryValues {
			break
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
