package links

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hobbyquaker/ccu-addon-kit/go/litesource"
)

// The values a plan writes are checked against the paramset description by Logic itself:
// hmipserver stores whatever it is given - an enum index of 99 or a name it does not know, read
// back as written (measured 2026-12-11) - so a value the description does not allow never leaves
// the daemon. A value comes in as the page's JSON has it (a select answers "true", an enum may be
// its name) and goes out in the type the description names.

// coerce answers v as the parameter's type: a bool for BOOL and ACTION, an int for INTEGER and
// ENUM (an enum's name is taken as its index), a float64 for FLOAT, a string for STRING - or why
// the value is not allowed.
func coerce(d ParamDesc, v any) (any, error) {
	if d.Operations != 0 && d.Operations&2 == 0 {
		return nil, fmt.Errorf("cannot be written")
	}
	switch d.Type {
	case "BOOL", "ACTION":
		switch x := v.(type) {
		case bool:
			return x, nil
		case float64:
			if x == 0 || x == 1 {
				return x == 1, nil
			}
		case string:
			if b, err := strconv.ParseBool(strings.TrimSpace(x)); err == nil {
				return b, nil
			}
		}
		return nil, fmt.Errorf("%v is not true or false", show(v))
	case "ENUM":
		if s, ok := v.(string); ok {
			for i, name := range d.ValueList {
				if name == s {
					return i, nil
				}
			}
		}
		n, ok := number(v)
		if !ok || n != math.Trunc(n) {
			return nil, fmt.Errorf("%v is not one of %s", show(v), strings.Join(d.ValueList, ", "))
		}
		lo, hi := 0.0, float64(len(d.ValueList)-1)
		if m, ok := bound(d, d.Min); ok {
			lo = math.Max(lo, m)
		}
		if m, ok := bound(d, d.Max); ok && len(d.ValueList) == 0 {
			hi = m
		}
		if n < lo || n > hi {
			return nil, fmt.Errorf("%v is not one of %s", show(v), strings.Join(d.ValueList, ", "))
		}
		return int(n), nil
	case "INTEGER", "FLOAT":
		n, ok := number(v)
		if !ok {
			return nil, fmt.Errorf("%v is not a number", show(v))
		}
		if d.Type == "INTEGER" && n != math.Trunc(n) {
			return nil, fmt.Errorf("%v is not a whole number", show(v))
		}
		if !special(d, n) {
			if m, ok := bound(d, d.Min); ok && n < m-1e-9 {
				return nil, fmt.Errorf("%v is below %v", show(v), show(m))
			}
			if m, ok := bound(d, d.Max); ok && n > m+1e-9 {
				return nil, fmt.Errorf("%v is above %v", show(v), show(m))
			}
		}
		if d.Type == "INTEGER" {
			return int(n), nil
		}
		return n, nil
	case "STRING":
		if s, ok := v.(string); ok {
			return s, nil
		}
		return nil, fmt.Errorf("%v is not a text", show(v))
	}
	return nil, fmt.Errorf("of the type %q cannot be written", d.Type)
}

// number reads a JSON number, a numeric string or a lite-rpc typed double.
func number(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, !math.IsNaN(x) && !math.IsInf(x, 0)
	case int:
		return float64(x), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
	case map[string]any:
		if d, ok := x["double"]; ok && len(x) == 1 {
			return number(d)
		}
	}
	return 0, false
}

// bound reads MIN or MAX: a number, or an enum's name.
func bound(d ParamDesc, v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case string:
		for i, name := range d.ValueList {
			if name == x {
				return float64(i), true
			}
		}
		f, err := strconv.ParseFloat(x, 64)
		return f, err == nil
	}
	return 0, false
}

func special(d ParamDesc, n float64) bool {
	for _, s := range d.Special {
		if f, ok := number(s.Value); ok && f == n {
			return true
		}
	}
	return false
}

func show(v any) string {
	switch x := v.(type) {
	case string:
		return strconv.Quote(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

// checkValues checks a set of values against a description and answers them coerced, with a
// problem per value that is not allowed.
func checkValues(desc map[string]ParamDesc, values map[string]any) (map[string]any, map[string]string) {
	out := make(map[string]any, len(values))
	bad := map[string]string{}
	for name, v := range values {
		d, ok := desc[name]
		if !ok {
			bad[name] = "is not a parameter of this channel"
			continue
		}
		c, err := coerce(d, v)
		if err != nil {
			bad[name] = err.Error()
			continue
		}
		out[name] = c
	}
	return out, bad
}

// wire gives a checked value the form lite-rpc sends it in: a FLOAT as a double, so that a whole
// number does not go out as an integer (the interface processes refuse that).
func wire(desc map[string]ParamDesc, values map[string]any) map[string]any {
	out := make(map[string]any, len(values))
	for name, v := range values {
		if f, ok := v.(float64); ok && desc[name].Type == "FLOAT" {
			out[name] = litesource.Double(f)
			continue
		}
		out[name] = v
	}
	return out
}

// writable answers the values of a paramset that can be written back (a snapshot's for undo).
func writable(desc map[string]ParamDesc, values map[string]any) map[string]any {
	out := map[string]any{}
	for name, v := range values {
		d, ok := desc[name]
		if !ok || (d.Operations != 0 && d.Operations&2 == 0) || d.Type == "ACTION" {
			continue
		}
		if c, err := coerce(d, v); err == nil {
			out[name] = c
		}
	}
	return out
}

// same says whether a value read back is the one written (numbers within rounding).
func same(a, b any) bool {
	x, okx := number(a)
	y, oky := number(b)
	if okx && oky {
		return math.Abs(x-y) <= 1e-6*math.Max(1, math.Abs(x))
	}
	ba, oka := a.(bool)
	bb, okb := b.(bool)
	if oka && okb {
		return ba == bb
	}
	if oka && oky {
		return ba == (y != 0)
	}
	if okb && okx {
		return bb == (x != 0)
	}
	return fmt.Sprint(a) == fmt.Sprint(b)
}
