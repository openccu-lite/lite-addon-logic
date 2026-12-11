package hdc

import (
	"testing"
)

// The cases of homematic-device-config's engine/src/easymodes/linkTypes.test.ts (task 108,
// B-101), for the port: which receiver folder and sender file a link's profiles come from.

type answers struct {
	master   map[string]*MasterRead
	mode     map[string]string
	id       map[string]string
	linked   [][2]string
	asked    []string
	noMaster bool
}

func (a *answers) queries() Queries {
	q := Queries{
		ChannelMode: func(addr string) string {
			a.asked = append(a.asked, "channelMode "+addr)
			return a.mode[addr]
		},
		LinkParamsetID: func(addr string) string { return a.id[addr] },
		Linked: func(s, r string) bool {
			for _, l := range a.linked {
				if l[0] == s && l[1] == r {
					return true
				}
			}
			return false
		},
	}
	if !a.noMaster {
		q.Master = func(addr string) (*MasterRead, bool) {
			a.asked = append(a.asked, "master "+addr)
			m, ok := a.master[addr]
			return m, ok
		}
	}
	return q
}

func opMode(v any) *MasterRead {
	return &MasterRead{Values: map[string]any{"CHANNEL_OPERATION_MODE": v},
		Description: map[string]Param{"CHANNEL_OPERATION_MODE": {Type: "ENUM", ValueList: []string{"INACTIVE", "KEY_BEHAVIOR", "SWITCH_BEHAVIOR", "BINARY_BEHAVIOR"}}}}
}

func end(addr, typ, parent, fw string) LinkEnd {
	return LinkEnd{Address: addr, Type: typ, ParentType: parent, Firmware: fw}
}

func TestProfileTypesHmIP(t *testing.T) {
	drbl4 := func(fw string) LinkEnd { return end("0029DRBL400001:2", "BLIND_VIRTUAL_RECEIVER", "HmIPW-DRBL4", fw) }
	dri32 := end("0029DRI3200001:7", "MULTI_MODE_INPUT_TRANSMITTER", "HmIPW-DRI32", "1.4.6")
	key := end("K:1", "KEY_TRANSCEIVER", "HmIP-WRC2", "")
	svr := end("S:3", "SWITCH_VIRTUAL_RECEIVER", "HmIP-PS", "")
	dimmer := end("D:3", "DIMMER_VIRTUAL_RECEIVER", "HmIP-PDT", "")
	for _, c := range []struct {
		name             string
		receiver, sender LinkEnd
		a                answers
		want             LinkTypes
	}{
		{"shutter run, key input", drbl4("1.6.2"), dri32, answers{master: map[string]*MasterRead{dri32.Address: opMode(1.0)}}, LinkTypes{"SHUTTER_VIRTUAL_RECEIVER", "MULTI_MODE_INPUT_TRANSMITTER_1"}},
		{"set to blind", drbl4("1.6.2"), dri32, answers{mode: map[string]string{drbl4("").Address: "blind"}}, LinkTypes{"BLIND_VIRTUAL_RECEIVER", "MULTI_MODE_INPUT_TRANSMITTER"}},
		{"firmware before 1.6", drbl4("1.4.12"), dri32, answers{}, LinkTypes{"BLIND_VIRTUAL_RECEIVER", "MULTI_MODE_INPUT_TRANSMITTER"}},
		{"DRBLI4", end("B:2", "BLIND_VIRTUAL_RECEIVER", "HmIP-DRBLI4", "2.0.0"), dri32, answers{}, LinkTypes{"SHUTTER_VIRTUAL_RECEIVER", "MULTI_MODE_INPUT_TRANSMITTER"}},
		{"no firmware", end("B:2", "BLIND_VIRTUAL_RECEIVER", "HmIPW-DRBL4", ""), dri32, answers{}, LinkTypes{"BLIND_VIRTUAL_RECEIVER", "MULTI_MODE_INPUT_TRANSMITTER"}},
		{"mode as index", drbl4("1.6.2"), dri32, answers{master: map[string]*MasterRead{dri32.Address: opMode(2.0)}}, LinkTypes{"SHUTTER_VIRTUAL_RECEIVER", "MULTI_MODE_INPUT_TRANSMITTER_2"}},
		{"mode as name", drbl4("1.6.2"), dri32, answers{master: map[string]*MasterRead{dri32.Address: opMode("BINARY_BEHAVIOR")}}, LinkTypes{"SHUTTER_VIRTUAL_RECEIVER", "MULTI_MODE_INPUT_TRANSMITTER_3"}},
		{"mode as a numeric string", drbl4("1.6.2"), dri32, answers{master: map[string]*MasterRead{dri32.Address: opMode("1")}}, LinkTypes{"SHUTTER_VIRTUAL_RECEIVER", "MULTI_MODE_INPUT_TRANSMITTER_1"}},
		{"no master query", drbl4("1.6.2"), dri32, answers{noMaster: true}, LinkTypes{"SHUTTER_VIRTUAL_RECEIVER", "MULTI_MODE_INPUT_TRANSMITTER"}},
		{"key keeps its type", drbl4("1.6.2"), end("0029WRC600001:3", "KEY_TRANSCEIVER", "HmIPW-WRC6", ""), answers{}, LinkTypes{"SHUTTER_VIRTUAL_RECEIVER", "KEY_TRANSCEIVER"}},
		{"rotary by channel", end("D:2", "DIMMER_VIRTUAL_RECEIVER", "HmIP-PDT", ""), end("R:3", "ROTARY_CONTROL_TRANSCEIVER", "HmIP-WRCR", ""), answers{}, LinkTypes{"DIMMER_VIRTUAL_RECEIVER", "ROTARY_CONTROL_TRANSCEIVER_3"}},
		{"WUA input", end("U:2", "DIMMER_VIRTUAL_RECEIVER", "ELV-SH-WUA", ""), dri32, answers{master: map[string]*MasterRead{dri32.Address: opMode(1.0)}}, LinkTypes{"DIMMER_VIRTUAL_RECEIVER", "MULTI_MODE_INPUT_TRANSMITTER_1"}},
		{"WUA key", end("U:2", "DIMMER_VIRTUAL_RECEIVER", "ELV-SH-WUA", ""), key, answers{}, LinkTypes{"UNIVERSAL_ACTOR", "KEY_TRANSCEIVER"}},
		{"FDC key", end("F:3", "SWITCH_VIRTUAL_RECEIVER", "HmIP-FDC", ""), end("C:1", "MULTI_MODE_INPUT_TRANSMITTER", "HmIP-FCI6", ""), answers{master: map[string]*MasterRead{"C:1": opMode(1.0)}}, LinkTypes{"SWITCH_VIRTUAL_RECEIVER", "MULTI_MODE_INPUT_TRANSMITTER_1_FDC"}},
		{"FDC binary", end("F:3", "SWITCH_VIRTUAL_RECEIVER", "HmIP-FDC", ""), end("C:1", "MULTI_MODE_INPUT_TRANSMITTER", "HmIP-FCI6", ""), answers{master: map[string]*MasterRead{"C:1": opMode(3.0)}}, LinkTypes{"SWITCH_VIRTUAL_RECEIVER", "MULTI_MODE_INPUT_TRANSMITTER_3"}},
		{"FDC water", end("W:3", "WATER_SWITCH_VIRTUAL_RECEIVER", "HmIP-FDC", ""), end("C:1", "MULTI_MODE_INPUT_TRANSMITTER", "HmIP-FCI6", ""), answers{master: map[string]*MasterRead{"C:1": opMode(1.0)}}, LinkTypes{"SWITCH_VIRTUAL_RECEIVER", "MULTI_MODE_INPUT_TRANSMITTER_1_FDC"}},
		{"RC8 switch", svr, end("M:1", "KEY_TRANSCEIVER", "HmIP-MOD-RC8", ""), answers{master: map[string]*MasterRead{"M:1": opMode(2.0)}}, LinkTypes{"SWITCH_VIRTUAL_RECEIVER", "SWITCH_TRANSCEIVER"}},
		{"RC8 contact", svr, end("M:1", "KEY_TRANSCEIVER", "HmIP-MOD-RC8", ""), answers{master: map[string]*MasterRead{"M:1": opMode(3.0)}}, LinkTypes{"SWITCH_VIRTUAL_RECEIVER", "SHUTTER_CONTACT"}},
		{"RC8 key", svr, end("M:1", "KEY_TRANSCEIVER", "HmIP-MOD-RC8", ""), answers{master: map[string]*MasterRead{"M:1": opMode(1.0)}}, LinkTypes{"SWITCH_VIRTUAL_RECEIVER", "KEY_TRANSCEIVER"}},
		{"RC8 heating", end("H:1", "HEATING_KEY_RECEIVER", "HmIP-eTRV", ""), end("M:1", "KEY_TRANSCEIVER", "HmIP-MOD-RC8", ""), answers{master: map[string]*MasterRead{"M:1": opMode(2.0)}}, LinkTypes{"HEATING_KEY_RECEIVER", "KEY_TRANSCEIVER"}},
		{"CO2 on a switch", svr, end("C:4", "LEVEL_COMMAND_TRANSMITTER_CO2", "HmIP-SCTH230", ""), answers{}, LinkTypes{"SWITCH_VIRTUAL_RECEIVER", "COND_SWITCH_TRANSMITTER_CO2"}},
		{"CO2 on a dimmer", dimmer, end("C:4", "LEVEL_COMMAND_TRANSMITTER_CO2", "HmIP-SCTH230", ""), answers{}, LinkTypes{"DIMMER_VIRTUAL_RECEIVER", "COND_SWITCH_TRANSMITTER"}},
		{"CO2 elsewhere", end("X:1", "SOMETHING", "HmIP-X", ""), end("C:4", "LEVEL_COMMAND_TRANSMITTER_CO2", "HmIP-SCTH230", ""), answers{}, LinkTypes{"SOMETHING", "LEVEL_COMMAND_TRANSMITTER_CO2"}},
		{"RGBW 0", end("RGBW1:2", "UNIVERSAL_LIGHT_RECEIVER", "HmIP-RGBW", ""), key, answers{master: map[string]*MasterRead{"RGBW1:0": {Values: map[string]any{"DEVICE_OPERATION_MODE": 0.0}}}}, LinkTypes{"UNIVERSAL_LIGHT_RECEIVER_RGB(W)", "KEY_TRANSCEIVER"}},
		{"RGBW 2", end("RGBW1:2", "UNIVERSAL_LIGHT_RECEIVER", "HmIP-RGBW", ""), key, answers{master: map[string]*MasterRead{"RGBW1:0": {Values: map[string]any{"DEVICE_OPERATION_MODE": 2.0}}}}, LinkTypes{"UNIVERSAL_LIGHT_RECEIVER_TW", "KEY_TRANSCEIVER"}},
		{"RGBW 3", end("RGBW1:2", "UNIVERSAL_LIGHT_RECEIVER", "HmIP-RGBW", ""), key, answers{master: map[string]*MasterRead{"RGBW1:0": {Values: map[string]any{"DEVICE_OPERATION_MODE": 3.0}}}}, LinkTypes{"UNIVERSAL_LIGHT_RECEIVER_PWM", "KEY_TRANSCEIVER"}},
		{"RGBW 9", end("RGBW1:2", "UNIVERSAL_LIGHT_RECEIVER", "HmIP-RGBW", ""), key, answers{master: map[string]*MasterRead{"RGBW1:0": {Values: map[string]any{"DEVICE_OPERATION_MODE": 9.0}}}}, LinkTypes{"UNIVERSAL_LIGHT_RECEIVER", "KEY_TRANSCEIVER"}},
		{"DALI 0", end("DALI1:2", "UNIVERSAL_LIGHT_RECEIVER", "HmIP-DRG-DALI", ""), key, answers{master: map[string]*MasterRead{"DALI1:2": {Values: map[string]any{"UNIVERSAL_LIGHT_MAX_CAPABILITIES": 0.0}}}}, LinkTypes{"SWITCH_VIRTUAL_RECEIVER", "KEY_TRANSCEIVER"}},
		{"DALI 1", end("DALI1:2", "UNIVERSAL_LIGHT_RECEIVER", "HmIP-DRG-DALI", ""), key, answers{master: map[string]*MasterRead{"DALI1:2": {Values: map[string]any{"UNIVERSAL_LIGHT_MAX_CAPABILITIES": 1.0}}}}, LinkTypes{"UNIVERSAL_LIGHT_RECEIVER_PWM", "KEY_TRANSCEIVER"}},
		{"DALI 2", end("DALI1:2", "UNIVERSAL_LIGHT_RECEIVER", "HmIP-DRG-DALI", ""), key, answers{master: map[string]*MasterRead{"DALI1:2": {Values: map[string]any{"UNIVERSAL_LIGHT_MAX_CAPABILITIES": 2.0}}}}, LinkTypes{"UNIVERSAL_LIGHT_RECEIVER_TW", "KEY_TRANSCEIVER"}},
		{"DALI 4", end("DALI1:2", "UNIVERSAL_LIGHT_RECEIVER", "HmIP-DRG-DALI", ""), key, answers{master: map[string]*MasterRead{"DALI1:2": {Values: map[string]any{"UNIVERSAL_LIGHT_MAX_CAPABILITIES": 4.0}}}}, LinkTypes{"UNIVERSAL_LIGHT_RECEIVER_RGBW_DALI", "KEY_TRANSCEIVER"}},
		{"DALI 7", end("DALI1:2", "UNIVERSAL_LIGHT_RECEIVER", "HmIP-DRG-DALI", ""), key, answers{master: map[string]*MasterRead{"DALI1:2": {Values: map[string]any{"UNIVERSAL_LIGHT_MAX_CAPABILITIES": 7.0}}}}, LinkTypes{"UNIVERSAL_LIGHT_RECEIVER", "KEY_TRANSCEIVER"}},
		{"other light", end("X:2", "UNIVERSAL_LIGHT_RECEIVER", "HmIP-OTHER", ""), key, answers{}, LinkTypes{"UNIVERSAL_LIGHT_RECEIVER", "KEY_TRANSCEIVER"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := ProfileTypes("HmIP-RF", c.receiver, c.sender, c.a.queries()); got != c.want {
				t.Errorf("%+v, want %+v", got, c.want)
			}
		})
	}
}

func TestProfileTypesBidCos(t *testing.T) {
	inputType := func(v string) *MasterRead {
		return &MasterRead{Values: map[string]any{"INPUT_TYPE": v}, Description: map[string]Param{"INPUT_TYPE": {Type: "ENUM", ValueList: []string{"SWITCH", "PUSHBUTTON"}}}}
	}
	actor := end("LEQ1:13", "SWITCH", "HMW-IO-12-Sw7-DR", "")
	wkey := end("LEQ1:1", "KEY", "HMW-IO-12-Sw7-DR", "")
	wired := answers{id: map[string]string{"LEQ1:13": "hmw_switch_ch_link"}, master: map[string]*MasterRead{"LEQ1:1": inputType("SWITCH")}}
	led := end("LED1:1", "SIGNAL_LED", "HM-OU-LED16", "")
	pair := end("KEY1:1", "KEY", "HM-RC-4-2", "")
	pair.Group = "KEY1:2"
	key := end("K:1", "KEY", "HM-PB-2-WM55", "")
	ids := answers{id: map[string]string{"D:4": "dimmer_ch_link", "DW:1": "dw_controller_brightness_ch_link", "S:1": "switch_ch_link"}}
	sw := end("S:1", "SWITCH", "HM-LC-Sw1-FM", "")
	dim := end("FEQ1:3", "DIMMER", "HMW-LC-Dim1L-DR", "")
	in := end("FEQ1:2", "KEY", "HMW-LC-Dim1L-DR", "")
	for _, c := range []struct {
		name             string
		iface            string
		receiver, sender LinkEnd
		a                answers
		want             LinkTypes
	}{
		{"wired actor", "BidCos-Wired", actor, wkey, wired, LinkTypes{"HMW_SWITCH", "KEY_0"}},
		{"wired virtual key", "BidCos-Wired", actor, end("BidCoS-Wir:1", "VIRTUAL_KEY", "HMW-RCV-50", ""), wired, LinkTypes{"HMW_SWITCH", "VIRTUAL_KEY_1"}},
		{"led pair", "BidCos-RF", led, pair, answers{id: map[string]string{"LED1:1": "signal_led_ch_link"}, linked: [][2]string{{"KEY1:2", "LED1:1"}}}, LinkTypes{"SIGNAL_LED", "KEY_PAIR"}},
		{"led single", "BidCos-RF", led, pair, answers{id: map[string]string{"LED1:1": "signal_led_ch_link"}}, LinkTypes{"SIGNAL_LED", "KEY"}},
		{"led mp3", "BidCos-RF", led, key, answers{id: map[string]string{"LED1:1": "signal_mled_ch_link"}}, LinkTypes{"SIGNAL_LEDM", "KEY"}},
		{"virtual dimmer", "BidCos-RF", end("D:4", "VIRTUAL_DIMMER", "HM-LC-Dim1T-FM", ""), key, ids, LinkTypes{"DIMMER", "KEY"}},
		{"dual white", "BidCos-RF", end("DW:1", "DUAL_WHITE_BRIGHTNESS", "HM-LC-DW-WM", ""), key, ids, LinkTypes{"DIMMER", "KEY"}},
		{"WDS100", "BidCos-RF", sw, end("W:1", "WEATHER", "HM-WDS100-C6-O-2", ""), ids, LinkTypes{"SWITCH", "WEATHER_2"}},
		{"no queries", "BidCos-RF", sw, key, answers{}, LinkTypes{"SWITCH", "KEY"}},
		{"tcl list", "BidCos-Wired", sw, key, answers{id: map[string]string{"S:1": "foo x=hmw_switch_ch_link"}}, LinkTypes{"HMW_SWITCH", "KEY_1"}},
		{"wired dimmer", "BidCos-Wired", dim, in, answers{id: map[string]string{"FEQ1:3": "hmw_dimmer_ch_link"}, master: map[string]*MasterRead{"FEQ1:2": inputType("PUSHBUTTON")}}, LinkTypes{"HMW_DIMMER", "KEY_1"}},
		{"wired dimmer, no id", "BidCos-Wired", dim, in, answers{}, NoProfiles},
		{"wired dimmer, empty id", "BidCos-Wired", dim, in, answers{id: map[string]string{"FEQ1:3": ""}}, NoProfiles},
		{"wired dimmer, unknown id", "BidCos-Wired", dim, in, answers{id: map[string]string{"FEQ1:3": "hmw_something_new_ch_link"}}, NoProfiles},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := ProfileTypes(c.iface, c.receiver, c.sender, c.a.queries()); got != c.want {
				t.Errorf("%+v, want %+v", got, c.want)
			}
		})
	}
	// nil queries answer nothing
	if got := ProfileTypes("BidCos-RF", sw, key, Queries{}); got != (LinkTypes{"SWITCH", "KEY"}) {
		t.Errorf("nil queries: %+v", got)
	}
}

func TestEnumIndex(t *testing.T) {
	list := []string{"A", "B"}
	for _, c := range []struct {
		v    any
		want int
		ok   bool
	}{{1.0, 1, true}, {"B", 1, true}, {"1", 1, true}, {"C", 0, false}, {nil, 0, false}, {true, 1, true}, {false, 0, true}, {"", 0, false}} {
		if got, ok := EnumIndex(c.v, list); got != c.want || ok != c.ok {
			t.Errorf("%v: %d %v", c.v, got, ok)
		}
	}
}
