package links

import "strings"

// The roles a virtual channel's setup gives it (links-plan §3.4): derived each time, never
// stored, a hint and never a rule. The page has the words for each.
const (
	RoleNormal   = "normal"   // A: the default target of keys, the week program, programs
	RoleMinimum  = "minimum"  // B/C, OR, fed by a contact, handle or threshold (shutter, blind)
	RoleBase     = "base"     // B/C, OR, fed by the week program, a threshold or a program (dimmer, switch)
	RoleCap      = "cap"      // B/C, AND, fed by the week program or a constant level
	RoleEnable   = "enable"   // B, AND, fed by a state sender (on/off)
	RoleBlock    = "block"    // B/C, ANDINVERS
	RoleRange    = "range"    // B/C, MULTI with a constant level
	RoleKeys     = "keys"     // C, OR, fed by the device's own keys
	RoleOverride = "override" // B/C, OR, fed only by a Logic program
)

// Feeder is what sets a virtual channel's level: a link (from another device or, internal, from
// the device's own keys), a week-program entry, a Logic program, a bridge.
type Feeder struct {
	Kind string `json:"kind"` // link, internal, week, program, bridge
	// a link's
	Sender     string `json:"sender,omitempty"`
	SenderName string `json:"sender_name,omitempty"`
	SenderType string `json:"sender_type,omitempty"`
	// SenderClass is what the sender is for the roles: key, contact, threshold, state, other.
	SenderClass string `json:"sender_class,omitempty"`
	Summary     string `json:"summary,omitempty"`
	Custom      bool   `json:"custom,omitempty"`
	// a week-program entry's
	Week *WeekEntry `json:"week,omitempty"`
	// a program's
	Program string `json:"program,omitempty"`
	Name    string `json:"name,omitempty"`
}

// SenderClass sorts a link's sender for the roles by its channel type and link roles.
func SenderClass(channelType, sourceRoles string) string {
	t := strings.ToUpper(channelType)
	roles := " " + sourceRoles + " "
	switch {
	case strings.Contains(t, "SHUTTER_CONTACT"), strings.Contains(t, "ROTARY_HANDLE"), strings.Contains(t, "WINDOW"),
		strings.Contains(roles, " WINDOW_SWITCH "):
		return "contact"
	case strings.Contains(t, "COND_SWITCH"), strings.Contains(t, "WEATHER"), strings.Contains(t, "RAIN"), strings.Contains(t, "WIND"),
		strings.Contains(t, "MOTION"), strings.Contains(t, "PRESENCE"), strings.Contains(t, "BRIGHTNESS"):
		return "threshold"
	case strings.Contains(roles, " REMOTE_CONTROL "), strings.Contains(t, "KEY"), strings.Contains(t, "MULTI_MODE_INPUT"):
		return "key"
	case strings.Contains(roles, " SWITCH "), strings.Contains(roles, " CONDITIONAL_SWITCH "):
		return "state"
	}
	return "other"
}

// Role answers the role of a virtual channel from its letter, the output's family, its rule and
// what feeds it; "" for none (the page then says the rule in words). levelSet says the channel
// has a level other than 0 that nothing in the list sets (a constant someone put there).
func Role(letter, family, rule string, feeders []Feeder, levelSet bool) string {
	if letter == "A" || letter == "" {
		return RoleNormal
	}
	has := func(kind string, classes ...string) bool {
		for _, f := range feeders {
			if f.Kind != kind {
				continue
			}
			if len(classes) == 0 {
				return true
			}
			for _, c := range classes {
				if f.SenderClass == c {
					return true
				}
			}
		}
		return false
	}
	only := func(kind string) bool {
		for _, f := range feeders {
			if f.Kind != kind {
				return false
			}
		}
		return len(feeders) > 0
	}
	switch rule {
	case "LOGIC_ANDINVERS":
		return RoleBlock
	case "LOGIC_MUL":
		if len(feeders) == 0 && levelSet {
			return RoleRange
		}
	case "LOGIC_AND":
		if letter == "B" && has("link", "state", "contact", "threshold") {
			return RoleEnable
		}
		if has("week") || (len(feeders) == 0 && levelSet) {
			return RoleCap
		}
	case "LOGIC_OR":
		if letter == "C" && has("internal") {
			return RoleKeys
		}
		if only("program") {
			return RoleOverride
		}
		if (family == "shutter" || family == "blind") && has("link", "contact", "threshold") {
			return RoleMinimum
		}
		if (family == "dimmer" || family == "switch") && (has("week") || has("program") || has("link", "threshold")) {
			return RoleBase
		}
	}
	return ""
}
