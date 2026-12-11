package links

import (
	"testing"
)

func TestSenderClass(t *testing.T) {
	for _, c := range []struct{ typ, roles, want string }{
		{"SHUTTER_CONTACT", "", "contact"},
		{"ROTARY_HANDLE_TRANSCEIVER", "", "contact"},
		{"X", "WINDOW_SWITCH", "contact"},
		{"COND_SWITCH_TRANSMITTER_TEMPERATURE", "", "threshold"},
		{"MOTIONDETECTOR_TRANSCEIVER", "", "threshold"},
		{"KEY_TRANSCEIVER", "", "key"},
		{"X", "REMOTE_CONTROL", "key"},
		{"MULTI_MODE_INPUT_TRANSMITTER", "", "key"},
		{"SWITCH_TRANSMITTER", "SWITCH", "state"},
		{"X", "CONDITIONAL_SWITCH", "state"},
		{"X", "", "other"},
	} {
		if got := SenderClass(c.typ, c.roles); got != c.want {
			t.Errorf("%s %q: %s, want %s", c.typ, c.roles, got, c.want)
		}
	}
}

func TestRole(t *testing.T) {
	link := func(class string) Feeder { return Feeder{Kind: "link", SenderClass: class} }
	week := Feeder{Kind: "week"}
	program := Feeder{Kind: "program"}
	internal := Feeder{Kind: "internal"}
	for _, c := range []struct {
		letter, family, rule string
		feeders              []Feeder
		levelSet             bool
		want                 string
	}{
		{"A", "switch", "LOGIC_OR", nil, false, RoleNormal},
		{"", "switch", "", nil, false, RoleNormal},
		{"B", "switch", "LOGIC_ANDINVERS", nil, false, RoleBlock},
		{"C", "dimmer", "LOGIC_MUL", nil, true, RoleRange},
		{"C", "dimmer", "LOGIC_MUL", []Feeder{week}, true, ""},
		{"B", "switch", "LOGIC_AND", []Feeder{link("state")}, false, RoleEnable},
		{"C", "switch", "LOGIC_AND", []Feeder{link("state")}, false, ""},
		{"B", "switch", "LOGIC_AND", []Feeder{week}, false, RoleCap},
		{"C", "dimmer", "LOGIC_AND", nil, true, RoleCap},
		{"C", "dimmer", "LOGIC_OR", []Feeder{internal}, false, RoleKeys},
		{"B", "switch", "LOGIC_OR", []Feeder{program}, false, RoleOverride},
		{"B", "blind", "LOGIC_OR", []Feeder{link("contact")}, false, RoleMinimum},
		{"C", "shutter", "LOGIC_OR", []Feeder{link("threshold")}, false, RoleMinimum},
		{"B", "dimmer", "LOGIC_OR", []Feeder{week, link("key")}, false, RoleBase},
		{"B", "switch", "LOGIC_OR", []Feeder{program, link("key")}, false, RoleBase},
		{"B", "switch", "LOGIC_OR", []Feeder{link("key")}, false, ""},
		{"B", "switch", "LOGIC_OR", nil, false, ""},
		{"B", "switch", "LOGIC_XOR", []Feeder{week}, false, ""},
	} {
		if got := Role(c.letter, c.family, c.rule, c.feeders, c.levelSet); got != c.want {
			t.Errorf("%s %s %s %v: %q, want %q", c.letter, c.family, c.rule, c.feeders, got, c.want)
		}
	}
}

func TestFamilyAndRule(t *testing.T) {
	for typ, want := range map[string]string{
		"SWITCH_VIRTUAL_RECEIVER": "switch", "WATER_SWITCH_VIRTUAL_RECEIVER": "switch", "DIMMER_VIRTUAL_RECEIVER": "dimmer",
		"VIRTUAL_DIMMER": "dimmer", "VIRTUAL_DUAL_WHITE_BRIGHTNESS": "dimmer", "SHUTTER_VIRTUAL_RECEIVER": "shutter",
		"BLIND_VIRTUAL_RECEIVER": "blind", "ACOUSTIC_SIGNAL_VIRTUAL_RECEIVER": "other",
	} {
		if got := Family(typ); got != want {
			t.Errorf("%s: %s", typ, got)
		}
	}
	for _, c := range []struct {
		v    any
		want string
		ok   bool
	}{{2.0, "LOGIC_AND", true}, {"LOGIC_XOR", "LOGIC_XOR", true}, {1.5, "", false}, {17.0, "", false}, {"NOPE", "", false}, {nil, "", false}} {
		if got, ok := RuleOf(c.v); got != c.want || ok != c.ok {
			t.Errorf("%v: %s %v", c.v, got, ok)
		}
	}
}

func TestBidcosOutputs(t *testing.T) {
	ch := func(addr, typ string) ChannelDesc { return ChannelDesc{Address: addr, Type: typ} }
	// two real dimmer channels, six virtual: two outputs of three
	got := VirtualOutputs([]ChannelDesc{ch("D", "HM-LC-Dim2"), ch("D:1", "DIMMER"), ch("D:2", "DIMMER"),
		ch("D:3", "VIRTUAL_DIMMER"), ch("D:4", "VIRTUAL_DIMMER"), ch("D:5", "VIRTUAL_DIMMER"),
		ch("D:6", "VIRTUAL_DIMMER"), ch("D:7", "VIRTUAL_DIMMER"), ch("D:8", "VIRTUAL_DIMMER"), ch("D:x", "BROKEN")})
	if len(got) != 2 || got[0].Transmitter != "D:1" || got[1].Transmitter != "D:2" || got[1].Channels[0].Address != "D:6" || got[0].Channels[2].Letter != "C" {
		t.Fatalf("%+v", got)
	}
	// no real channel to split by: one output
	got = VirtualOutputs([]ChannelDesc{ch("E:1", "VIRTUAL_DIMMER"), ch("E:2", "VIRTUAL_DIMMER")})
	if len(got) != 1 || got[0].Transmitter != "" || len(got[0].Channels) != 2 {
		t.Fatalf("%+v", got)
	}
	idx := 4
	if (ChannelDesc{Address: "F:1", Index: &idx}).index() != 4 || (ChannelDesc{Address: "F"}).index() != -1 {
		t.Error("index")
	}
}

func TestWeekEntries(t *testing.T) {
	desc := map[string]ParamDesc{
		"02_WP_CONDITION":     {ValueList: []string{"FIXED", "ASTRO"}},
		"02_WP_ASTRO_TYPE":    {ValueList: []string{"SUNRISE", "SUNSET"}},
		"02_WP_DURATION_BASE": {ValueList: weekBaseOrder},
	}
	got := WeekEntries(map[string]any{
		"01_WP_WEEKDAY": 62.0, "01_WP_TARGET_CHANNELS": 2.0, "01_WP_FIXED_HOUR": 6.0, "01_WP_FIXED_MINUTE": 30.0,
		"01_WP_CONDITION": "FIXED", "01_WP_LEVEL": true, "01_WP_DURATION_BASE": "BASE_1_H", "01_WP_DURATION_FACTOR": 31.0,
		"02_WP_WEEKDAY": 65.0, "02_WP_TARGET_CHANNELS": 5.0, "02_WP_CONDITION": 1.0, "02_WP_ASTRO_TYPE": 1.0, "02_WP_ASTRO_OFFSET": -3.0,
		"02_WP_LEVEL": 0.4, "02_WP_LEVEL_2": 0.5, "02_WP_DURATION_BASE": 4.0, "02_WP_DURATION_FACTOR": 5.0,
		"03_WP_WEEKDAY": 1.0, "03_WP_TARGET_CHANNELS": 0.0,
		"04_WP_WEEKDAY": 1.0, "04_WP_TARGET_CHANNELS": 1.0, "04_WP_LEVEL": false, "04_WP_DURATION_BASE": "NOPE", "04_WP_CONDITION": 9.0,
		"XX_WP_WEEKDAY": 1.0, "NOT_A_WEEK": 1.0,
	}, desc)
	if len(got) != 3 {
		t.Fatalf("%+v", got)
	}
	a, b, c := got[0], got[1], got[2]
	if a.N != 1 || !a.Permanent || *a.Level != 1 || a.Hour != 6 || a.Astro != "" {
		t.Errorf("1: %+v", a)
	}
	if b.Condition != "ASTRO" || b.Astro != "SUNSET" || b.AstroOffset != -3 || b.Duration != 300 || *b.Level2 != 0.5 {
		t.Errorf("2: %+v", b)
	}
	if c.N != 4 || *c.Level != 0 || c.Duration != 0 || c.Permanent || c.Condition != "9" {
		t.Errorf("4: %+v", c)
	}
	if enumName(nil, nil) != "" || intOf("x") != 0 || intOf(false) != 0 {
		t.Error("helpers")
	}
	chans := []ChannelDesc{{Address: "D:1", Type: "SWITCH_TRANSMITTER"}, {Address: "D:3", Type: "SWITCH_VIRTUAL_RECEIVER"}, {Address: "D:2", Type: "SWITCH_VIRTUAL_RECEIVER"}}
	if TargetBit("D:3", chans) != 1 || TargetBit("D:1", chans) != -1 {
		t.Error("TargetBit")
	}
}

// Without the device-configuration data a channel offers every rule its description lists;
// values that are no rule are left out.
func TestRuleOptions(t *testing.T) {
	got := ruleOptions(ParamDesc{ValueList: []string{"LOGIC_INACTIVE", "LOGIC_OR", "NOT_A_RULE"}}, nil)
	if len(got) != 2 || got[0].Rule != "LOGIC_INACTIVE" || got[1].Rule != "LOGIC_OR" || got[1].Text != "" {
		t.Errorf("no words: %+v", got)
	}
	got = ruleOptions(ParamDesc{ValueList: []string{"LOGIC_INACTIVE", "LOGIC_OR"}}, map[string]string{"LOGIC_OR": "OR"})
	if len(got) != 1 || got[0].Text != "OR" {
		t.Errorf("narrowed: %+v", got)
	}
}
