package links

import (
	"math"
	"sort"
	"strconv"
	"strings"
)

// WeekEntry is one entry of an actuator's week program (the NN_WP_* parameters of its
// *_WEEK_PROFILE channel's MASTER paramset) that is in use.
type WeekEntry struct {
	N int `json:"n"`
	// Weekdays is the mask: bit 0 Sunday … bit 6 Saturday, as the device has it.
	Weekdays int `json:"weekdays"`
	// Condition is FIXED, ASTRO or one of the combinations.
	Condition string `json:"condition,omitempty"`
	Hour      int    `json:"hour"`
	Minute    int    `json:"minute"`
	// Astro is SUNRISE or SUNSET (for an entry that is not FIXED), AstroOffset as stored.
	Astro       string `json:"astro,omitempty"`
	AstroOffset int    `json:"astro_offset,omitempty"`
	// Level is the level written (0..1; a switch: 0 off, 1 on); nil where the entry has none.
	Level *float64 `json:"level,omitempty"`
	// Level2 is a blind's slats.
	Level2 *float64 `json:"level_2,omitempty"`
	// Duration in seconds, Permanent when it is "for ever".
	Duration  float64 `json:"duration,omitempty"`
	Permanent bool    `json:"permanent,omitempty"`
	// Targets is the target mask: bit n is the device's n-th virtual channel in channel order.
	Targets int `json:"targets"`
}

// WeekEntries reads the entries in use (a target and a weekday set) from a week profile's MASTER
// values, by number; enum values are named through desc where the values hold an index.
func WeekEntries(values map[string]any, desc map[string]ParamDesc) []WeekEntry {
	byN := map[int]map[string]any{}
	for k, v := range values {
		num, rest, ok := strings.Cut(k, "_WP_")
		if !ok {
			continue
		}
		n, err := strconv.Atoi(num)
		if err != nil {
			continue
		}
		if byN[n] == nil {
			byN[n] = map[string]any{}
		}
		byN[n][rest] = v
		if d, ok := desc[k]; ok {
			byN[n]["#"+rest] = d
		}
	}
	var out []WeekEntry
	for n, e := range byN {
		targets, weekdays := intOf(e["TARGET_CHANNELS"]), intOf(e["WEEKDAY"])
		if targets == 0 || weekdays == 0 {
			continue
		}
		w := WeekEntry{N: n, Weekdays: weekdays, Targets: targets, Hour: intOf(e["FIXED_HOUR"]), Minute: intOf(e["FIXED_MINUTE"]),
			Condition: enumName(e["CONDITION"], e["#CONDITION"]), AstroOffset: intOf(e["ASTRO_OFFSET"])}
		if w.Condition != "FIXED" {
			w.Astro = enumName(e["ASTRO_TYPE"], e["#ASTRO_TYPE"])
		}
		if l, ok := e["LEVEL"].(float64); ok {
			w.Level = &l
		} else if b, ok := e["LEVEL"].(bool); ok {
			l := 0.0
			if b {
				l = 1
			}
			w.Level = &l
		}
		if l, ok := e["LEVEL_2"].(float64); ok {
			w.Level2 = &l
		}
		w.Duration, w.Permanent = weekDuration(e)
		out = append(out, w)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].N < out[b].N })
	return out
}

func intOf(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case bool:
		if x {
			return 1
		}
	}
	return 0
}

// enumName answers an enum value's name: a name as it is, an index through the description.
func enumName(v any, d any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		if desc, ok := d.(ParamDesc); ok && int(x) >= 0 && int(x) < len(desc.ValueList) {
			return desc.ValueList[int(x)]
		}
		return strconv.Itoa(int(x))
	}
	return ""
}

var weekBases = map[string]float64{"BASE_100_MS": 0.1, "BASE_1_S": 1, "BASE_5_S": 5, "BASE_10_S": 10, "BASE_1_M": 60, "BASE_5_M": 300, "BASE_10_M": 600, "BASE_1_H": 3600}
var weekBaseOrder = []string{"BASE_100_MS", "BASE_1_S", "BASE_5_S", "BASE_10_S", "BASE_1_M", "BASE_5_M", "BASE_10_M", "BASE_1_H"}

// weekDuration reads an entry's duration (DURATION_BASE/FACTOR); the largest base with factor 31
// is "permanent".
func weekDuration(e map[string]any) (float64, bool) {
	base := enumName(e["DURATION_BASE"], e["#DURATION_BASE"])
	if n, err := strconv.Atoi(base); err == nil && n >= 0 && n < len(weekBaseOrder) {
		base = weekBaseOrder[n]
	}
	factor, ok := e["DURATION_FACTOR"].(float64)
	sec, known := weekBases[base]
	if !ok || !known {
		return 0, false
	}
	if base == "BASE_1_H" && factor == 31 {
		return 0, true
	}
	return math.Round(sec*factor*10) / 10, false
}

// TargetBit answers the bit of a virtual channel in a week program's target mask: its position
// among the device's virtual channels in channel order (measured on an HmIPW-DRS8, 2026-12-11).
func TargetBit(address string, channels []ChannelDesc) int {
	var virtual []ChannelDesc
	for _, c := range channels {
		if IsVirtualReceiverType(c.Type) && c.index() >= 0 {
			virtual = append(virtual, c)
		}
	}
	sort.SliceStable(virtual, func(a, b int) bool { return virtual[a].index() < virtual[b].index() })
	for i, c := range virtual {
		if c.Address == address {
			return i
		}
	}
	return -1
}
