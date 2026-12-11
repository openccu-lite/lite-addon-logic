package settings

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"
)

// MaxString is the longest STRING value written (the WebUI's limit, as the shared package's).
const MaxString = 255

// writable is OPERATIONS bit 1.
const writable = 2

type special struct {
	ID    string          `json:"ID"`
	Value json.RawMessage `json:"VALUE"`
}

func number(raw json.RawMessage) (float64, bool) {
	var f float64
	if len(raw) == 0 || json.Unmarshal(raw, &f) != nil {
		return 0, false
	}
	return f, true
}

// specials are a parameter's SPECIAL values (a number outside MIN..MAX that means "not used").
func specials(p litesource.ParamDesc) []float64 {
	var d struct {
		Special []special `json:"SPECIAL"`
	}
	_ = json.Unmarshal(p.Raw, &d)
	var out []float64
	for _, s := range d.Special {
		if f, ok := number(s.Value); ok {
			out = append(out, f)
		}
	}
	return out
}

// Check answers the value to send for one parameter - a FLOAT as a double, an INTEGER and an
// ENUM as a whole number (or an ENUM by its name, as some interfaces take it), BOOL, STRING - or
// why the description does not allow it.
func Check(set litesource.Paramset, name string, raw json.RawMessage) (any, *Problem) {
	p, ok := set[name]
	if !ok {
		return nil, &Problem{Param: name, Code: "unknown-parameter", Message: "the paramset has no such parameter"}
	}
	if p.Operations&writable == 0 {
		return nil, &Problem{Param: name, Code: "not-writable", Message: "the parameter cannot be written"}
	}
	wrong := func(want string) *Problem {
		return &Problem{Param: name, Code: "wrong-type", Message: fmt.Sprintf("%s wants %s, not %s", p.Type, want, string(raw))}
	}
	switch p.Type {
	case "BOOL", "ACTION":
		var b bool
		if json.Unmarshal(raw, &b) != nil {
			return nil, wrong("true or false")
		}
		return b, nil
	case "STRING":
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return nil, wrong("a text")
		}
		if len(s) > MaxString {
			return nil, &Problem{Param: name, Code: "too-long", Message: fmt.Sprintf("at most %d bytes", MaxString)}
		}
		return s, nil
	case "ENUM":
		// hmipserver stores any index and any name it is given (measured on 2.2.0: 99 and
		// "LOGIC_FOO" for LOGIC_COMBINATION were kept and read back), so nothing outside the
		// description goes out: a name of the list, or an index of a named entry of the list
		// within MIN..MAX. An empty entry is a hole in the list, never a value.
		lo, hi, ok := enumRange(p)
		if !ok {
			return nil, &Problem{Param: name, Code: "out-of-range", Message: "the description lists no values"}
		}
		var s string
		if json.Unmarshal(raw, &s) == nil {
			for i, v := range p.ValueList {
				if v == s && s != "" && i >= lo && i <= hi {
					return s, nil
				}
			}
			return nil, &Problem{Param: name, Code: "out-of-range", Message: fmt.Sprintf("%q is not one of the values", s)}
		}
		f, isNum := number(raw)
		if !isNum || f != math.Trunc(f) {
			return nil, wrong("an entry of the list")
		}
		i := int(f)
		if f < float64(lo) || f > float64(hi) || (len(p.ValueList) > 0 && p.ValueList[i] == "") {
			return nil, &Problem{Param: name, Code: "out-of-range", Message: fmt.Sprintf("%v is not one of the values", f)}
		}
		return i, nil
	case "INTEGER", "FLOAT":
		f, ok := number(raw)
		if !ok {
			return nil, wrong("a number")
		}
		if p.Type == "INTEGER" && f != math.Trunc(f) {
			return nil, wrong("a whole number")
		}
		if !inRange(p, f) {
			return nil, &Problem{Param: name, Code: "out-of-range", Message: fmt.Sprintf("%v is outside %s..%s", f, string(p.Min), string(p.Max))}
		}
		if p.Type == "INTEGER" {
			return int64(f), nil
		}
		return litesource.Double(f), nil
	}
	return nil, &Problem{Param: name, Code: "not-writable", Message: "the type " + p.Type + " is not written here"}
}

// enumRange answers the indexes an ENUM may take: MIN..MAX (numbers, or names of the list), cut to
// the list when it has one; ok is false when nothing bounds it.
func enumRange(p litesource.ParamDesc) (lo, hi int, ok bool) {
	bound := func(raw json.RawMessage) (int, bool) {
		if f, isNum := number(raw); isNum {
			return int(math.Ceil(f)), true
		}
		var s string
		if len(raw) > 0 && json.Unmarshal(raw, &s) == nil {
			for i, v := range p.ValueList {
				if v == s {
					return i, true
				}
			}
		}
		return 0, false
	}
	n := len(p.ValueList)
	lo, hasLo := bound(p.Min)
	hi, hasHi := bound(p.Max)
	if n > 0 {
		if !hasLo || lo < 0 {
			lo = 0
		}
		if !hasHi || hi > n-1 {
			hi = n - 1
		}
		return lo, hi, lo <= hi
	}
	return lo, hi, hasLo && hasHi && lo <= hi
}

func inRange(p litesource.ParamDesc, f float64) bool {
	for _, s := range specials(p) {
		if s == f {
			return true
		}
	}
	// a small tolerance for a FLOAT bound that went through a decimal display (0.1 steps)
	const eps = 1e-9
	if lo, ok := number(p.Min); ok && f < lo-eps {
		return false
	}
	if hi, ok := number(p.Max); ok && f > hi+eps {
		return false
	}
	return true
}

func sortedKeys(m map[string]json.RawMessage) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
