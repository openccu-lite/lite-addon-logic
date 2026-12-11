package hdc

import (
	"regexp"
	"strconv"
	"strings"
)

// LinkEnd is one end of a link as the device list has it.
type LinkEnd struct {
	Address    string `json:"address"`
	Type       string `json:"type"`
	ParentType string `json:"parentType"`
	Firmware   string `json:"firmware,omitempty"`
	// Group is the channel's key-pair partner (GROUP), BidCos only.
	Group string `json:"group,omitempty"`
}

// MasterRead is a MASTER paramset with its description (an enum read as a name is turned into
// its index through the description).
type MasterRead struct {
	Values      map[string]any
	Description map[string]Param
}

// Queries are the reads a rule may need; a nil one answers nothing.
type Queries struct {
	Master         func(address string) (*MasterRead, bool)
	ChannelMode    func(address string) string
	LinkParamsetID func(address string) string
	Linked         func(sender, receiver string) bool
}

// LinkTypes are the receiver folder and sender file a link's profiles come from.
type LinkTypes struct {
	ReceiverType string `json:"receiverType"`
	SenderType   string `json:"senderType"`
}

type dispatcher struct {
	byChannel bool
	folder    string
	variant   *struct {
		deviceType string
		mode       int
		suffix     string
	}
}

const (
	multiType  = "MULTI_MODE_INPUT_TRANSMITTER"
	rotaryType = "ROTARY_CONTROL_TRANSCEIVER"
)

var fdc = &struct {
	deviceType string
	mode       int
	suffix     string
}{"HmIP-FDC", 1, "_FDC"}

func multi(folder string) dispatcher  { return dispatcher{folder: folder} }
func rotary(folder string) dispatcher { return dispatcher{byChannel: true, folder: folder} }

// linkDispatchers are the WebUI's dispatcher files of the receiver folders, by sender type.
var linkDispatchers = map[string]map[string]dispatcher{
	"ACCESS_RECEIVER":                    {multiType: multi("ACCESS_RECEIVER")},
	"ACOUSTIC_SIGNAL_VIRTUAL_RECEIVER":   {multiType: multi("ACOUSTIC_SIGNAL_VIRTUAL_RECEIVER")},
	"ALARM_SWITCH_VIRTUAL_RECEIVER":      {multiType: multi("ALARM_SWITCH_VIRTUAL_RECEIVER")},
	"AUTO_RELOCK_TRANSCEIVER":            {multiType: multi("AUTO_RELOCK_TRANSCEIVER")},
	"BLIND_VIRTUAL_RECEIVER":             {multiType: multi("BLIND_VIRTUAL_RECEIVER"), rotaryType: rotary("BLIND_VIRTUAL_RECEIVER")},
	"DIMMER_VIRTUAL_RECEIVER":            {multiType: multi("DIMMER_VIRTUAL_RECEIVER"), rotaryType: rotary("DIMMER_VIRTUAL_RECEIVER")},
	"DOOR_LOCK_TRANSCEIVER":              {multiType: multi("DOOR_LOCK_TRANSCEIVER")},
	"DOOR_RECEIVER":                      {multiType: multi("DOOR_RECEIVER")},
	"HEATING_KEY_RECEIVER":               {multiType: multi("HEATING_KEY_RECEIVER")},
	"SHUTTER_VIRTUAL_RECEIVER":           {multiType: multi("SHUTTER_VIRTUAL_RECEIVER"), rotaryType: rotary("SHUTTER_VIRTUAL_RECEIVER")},
	"SIMPLE_SWITCH_RECEIVER":             {multiType: multi("SIMPLE_SWITCH_RECEIVER")},
	"STATE_RESET_RECEIVER":               {multiType: multi("STATE_RESET_RECEIVER")},
	"SWITCH_VIRTUAL_RECEIVER":            {multiType: {folder: "SWITCH_VIRTUAL_RECEIVER", variant: fdc}, rotaryType: rotary("SWITCH_VIRTUAL_RECEIVER")},
	"UNIVERSAL_ACTOR":                    {multiType: multi("DIMMER_VIRTUAL_RECEIVER"), rotaryType: rotary("DIMMER_VIRTUAL_RECEIVER")},
	"UNIVERSAL_LIGHT_RECEIVER_LSC":       {multiType: multi("UNIVERSAL_LIGHT_RECEIVER_LSC"), rotaryType: rotary("UNIVERSAL_LIGHT_RECEIVER_LSC")},
	"UNIVERSAL_LIGHT_RECEIVER_PWM":       {multiType: multi("DIMMER_VIRTUAL_RECEIVER"), rotaryType: rotary("DIMMER_VIRTUAL_RECEIVER")},
	"UNIVERSAL_LIGHT_RECEIVER_RGB(W)":    {multiType: multi("UNIVERSAL_LIGHT_RECEIVER_RGB(W)")},
	"UNIVERSAL_LIGHT_RECEIVER_RGBW_DALI": {multiType: multi("UNIVERSAL_LIGHT_RECEIVER_RGBW_DALI")},
	"UNIVERSAL_LIGHT_RECEIVER_TW":        {multiType: multi("UNIVERSAL_LIGHT_RECEIVER_TW")},
	"WATER_SWITCH_VIRTUAL_RECEIVER":      {multiType: {folder: "SWITCH_VIRTUAL_RECEIVER", variant: fdc}, rotaryType: rotary("SWITCH_VIRTUAL_RECEIVER")},
}

var levelCommand = map[string]string{
	"LEVEL_COMMAND_TRANSMITTER_CO2":         "COND_SWITCH_TRANSMITTER",
	"LEVEL_COMMAND_TRANSMITTER_HUMIDITY":    "COND_SWITCH_TRANSMITTER_HUMIDITY",
	"LEVEL_COMMAND_TRANSMITTER_TEMPERATURE": "COND_SWITCH_TRANSMITTER_TEMPERATURE",
}

var switchLevelCommand = map[string]string{
	"LEVEL_COMMAND_TRANSMITTER_CO2":         "COND_SWITCH_TRANSMITTER_CO2",
	"LEVEL_COMMAND_TRANSMITTER_HUMIDITY":    "COND_SWITCH_TRANSMITTER_HUMIDITY",
	"LEVEL_COMMAND_TRANSMITTER_TEMPERATURE": "COND_SWITCH_TRANSMITTER_TEMPERATURE",
}

type hmipFile struct {
	modRc8       bool
	levelCommand map[string]string
}

// hmipLinkFiles are the WebUI's linkHmIP_<RECEIVER_TYPE>.tcl files.
var hmipLinkFiles = map[string]hmipFile{
	"ACCESS_RECEIVER":                       {true, nil},
	"ACOUSTIC_SIGNAL_VIRTUAL_RECEIVER":      {true, levelCommand},
	"ALARM_COND_SWITCH_RECEIVER":            {false, nil},
	"ALARM_SWITCH_VIRTUAL_RECEIVER":         {true, levelCommand},
	"AUTO_RELOCK_TRANSCEIVER":               {true, nil},
	"BLIND_VIRTUAL_RECEIVER":                {true, levelCommand},
	"CLIMATECONTROL_FLOOR_PUMP_TRANSCEIVER": {false, nil},
	"CLIMATECONTROL_FLOOR_TRANSCEIVER":      {false, nil},
	"CLIMATECONTROL_INPUT_RECEIVER":         {false, nil},
	"DIMMER_VIRTUAL_RECEIVER":               {true, levelCommand},
	"DOOR_LOCK_TRANSCEIVER":                 {true, nil},
	"DOOR_RECEIVER":                         {true, nil},
	"HEATING_CLIMATECONTROL_CL_RECEIVER":    {false, nil},
	"HEATING_CLIMATECONTROL_RECEIVER":       {false, nil},
	"HEATING_KEY_RECEIVER":                  {false, nil},
	"HEATING_ROOM_TH_RECEIVER":              {false, nil},
	"HEATING_SHUTTER_CONTACT_RECEIVER":      {false, nil},
	"OPTICAL_SIGNAL_RECEIVER":               {true, nil},
	"SERVO_VIRTUAL_RECEIVER":                {true, nil},
	"SHUTTER_VIRTUAL_RECEIVER":              {true, levelCommand},
	"SIMPLE_SWITCH_RECEIVER":                {true, nil},
	"STATE_RESET_RECEIVER":                  {false, nil},
	"SWITCH_TRANSCEIVER":                    {true, levelCommand},
	"SWITCH_VIRTUAL_RECEIVER":               {true, switchLevelCommand},
	"UNIVERSAL_LIGHT_RECEIVER":              {true, levelCommand},
	"WATER_SWITCH_VIRTUAL_RECEIVER":         {true, levelCommand},
	"WINDOW_DRIVE_RECEIVER":                 {false, levelCommand},
}

type bidcosFile struct {
	receiver      string // "HMW_", "M", "DIMMER"
	virtualDimmer bool
	inputType     bool
	pair          bool
	senderSuffix  [2]string // device type, suffix
}

var wds100 = bidcosFile{senderSuffix: [2]string{"HM-WDS100-C6-O-2", "_2"}}

// bidcosLinkFiles are the BidCos link dispatchers that do more than open <TYPE>/<SENDER_TYPE>.tcl.
var bidcosLinkFiles = map[string]bidcosFile{
	"alarmactuator_ch_link":            wds100,
	"blind_ch_link":                    wds100,
	"dimmer_ch_link":                   {virtualDimmer: true},
	"dw_controller_brightness_ch_link": {receiver: "DIMMER"},
	"hmw_blind_ch_link":                {receiver: "HMW_", inputType: true},
	"hmw_dimmer_ch_link":               {receiver: "HMW_", inputType: true},
	"hmw_switch_ch_link":               {receiver: "HMW_", inputType: true},
	"jalousie_ch_link":                 wds100,
	"signal_chime_ch_link":             {pair: true},
	"signal_led_ch_link":               {pair: true},
	"signal_mchime_ch_link":            {receiver: "M", pair: true},
	"signal_mled_ch_link":              {receiver: "M", pair: true},
	"statusindicator_ch_link":          wds100,
	"switch_ch_link":                   wds100,
}

// EnumIndex is an enum read from a MASTER paramset as the number the WebUI compares: a number as
// it is, a name looked up in the VALUE_LIST; ok false when neither works.
func EnumIndex(v any, list []string) (int, bool) {
	switch x := v.(type) {
	case float64:
		return int(x), true
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	case string:
		if x == "" {
			return 0, false
		}
		if digits.MatchString(x) {
			n, err := strconv.Atoi(x)
			return n, err == nil
		}
		for i, s := range list {
			if s == x {
				return i, true
			}
		}
	}
	return 0, false
}

var digits = regexp.MustCompile(`^\d+$`)

func firmwareAtLeast(fw string, major, minor int) bool {
	parts := strings.SplitN(fw, ".", 3)
	if len(parts) < 2 {
		return false
	}
	a, err1 := leadingInt(parts[0])
	b, err2 := leadingInt(parts[1])
	if !err1 || !err2 {
		return false
	}
	return a > major || (a == major && b >= minor)
}

// leadingInt is parseInt: the leading digits of s.
func leadingInt(s string) (int, bool) {
	s = strings.TrimSpace(s)
	n, i := 0, 0
	neg := false
	if i < len(s) && (s[i] == '-' || s[i] == '+') {
		neg = s[i] == '-'
		i++
	}
	start := i
	for ; i < len(s) && s[i] >= '0' && s[i] <= '9'; i++ {
		n = n*10 + int(s[i]-'0')
	}
	if i == start {
		return 0, false
	}
	if neg {
		n = -n
	}
	return n, true
}

func channelNumber(address string) string {
	return address[strings.LastIndex(address, ":")+1:]
}

func deviceAddress(address string) string {
	if at := strings.LastIndex(address, ":"); at >= 0 {
		return address[:at]
	}
	return address
}

type resolver struct {
	q     Queries
	cache map[string]*MasterRead
}

func (r *resolver) master(address string) *MasterRead {
	if m, ok := r.cache[address]; ok {
		return m
	}
	var m *MasterRead
	if r.q.Master != nil {
		if read, ok := r.q.Master(address); ok {
			m = read
		}
	}
	r.cache[address] = m
	return m
}

func (r *resolver) masterEnum(address, param string) (int, bool) {
	m := r.master(address)
	if m == nil {
		return 0, false
	}
	return EnumIndex(m.Values[param], m.Description[param].ValueList)
}

func (r *resolver) hmipReceiver(recv LinkEnd) string {
	typ, parent := recv.Type, recv.ParentType
	switch {
	case typ == "BLIND_VIRTUAL_RECEIVER":
		wired := strings.Split(parent, "-")[0] == "HmIPW" || parent == "HmIP-DRBLI4" || parent == "HmIP-FBL"
		if wired && firmwareAtLeast(recv.Firmware, 1, 6) {
			mode := ""
			if r.q.ChannelMode != nil {
				mode = r.q.ChannelMode(recv.Address)
			}
			if mode == "" || mode == "shutter" {
				return "SHUTTER_VIRTUAL_RECEIVER"
			}
			return "BLIND_VIRTUAL_RECEIVER"
		}
		return typ
	case typ == "DIMMER_VIRTUAL_RECEIVER" && (parent == "HmIP-WUA" || parent == "ELV-SH-WUA"):
		return "UNIVERSAL_ACTOR"
	case typ == "UNIVERSAL_LIGHT_RECEIVER":
		switch parent {
		case "HmIP-RGBW":
			mode, ok := r.masterEnum(deviceAddress(recv.Address)+":0", "DEVICE_OPERATION_MODE")
			switch {
			case ok && (mode == 0 || mode == 1):
				return "UNIVERSAL_LIGHT_RECEIVER_RGB(W)"
			case ok && mode == 2:
				return "UNIVERSAL_LIGHT_RECEIVER_TW"
			case ok && mode == 3:
				return "UNIVERSAL_LIGHT_RECEIVER_PWM"
			}
			return typ
		case "HmIP-DRG-DALI":
			mode, ok := r.masterEnum(recv.Address, "UNIVERSAL_LIGHT_MAX_CAPABILITIES")
			switch {
			case ok && mode == 0:
				return "SWITCH_VIRTUAL_RECEIVER"
			case ok && mode == 1:
				return "UNIVERSAL_LIGHT_RECEIVER_PWM"
			case ok && mode == 2:
				return "UNIVERSAL_LIGHT_RECEIVER_TW"
			case ok && (mode == 3 || mode == 4):
				return "UNIVERSAL_LIGHT_RECEIVER_RGBW_DALI"
			}
			return typ
		case "HmIP-LSC":
			return "UNIVERSAL_LIGHT_RECEIVER_LSC"
		}
		return typ
	case typ == "OPTICAL_SIGNAL_RECEIVER":
		return "DIMMER_VIRTUAL_RECEIVER"
	case typ == "SWITCH_TRANSCEIVER":
		return "SWITCH_VIRTUAL_RECEIVER"
	}
	return typ
}

func (r *resolver) hmipSender(recv, send LinkEnd) string {
	rules, ok := hmipLinkFiles[recv.Type]
	if !ok {
		return send.Type
	}
	if rules.modRc8 && send.Type == "KEY_TRANSCEIVER" && send.ParentType == "HmIP-MOD-RC8" {
		mode, ok := r.masterEnum(send.Address, "CHANNEL_OPERATION_MODE")
		switch {
		case ok && mode == 2:
			return "SWITCH_TRANSCEIVER"
		case ok && mode == 3:
			return "SHUTTER_CONTACT"
		}
		return send.Type
	}
	if t, ok := rules.levelCommand[send.Type]; ok {
		return t
	}
	return send.Type
}

func (r *resolver) dispatch(folder, senderType string, recv, send LinkEnd) LinkTypes {
	d, ok := linkDispatchers[folder][senderType]
	if !ok {
		return LinkTypes{folder, senderType}
	}
	if d.byChannel {
		return LinkTypes{d.folder, senderType + "_" + channelNumber(send.Address)}
	}
	mode, ok := r.masterEnum(send.Address, "CHANNEL_OPERATION_MODE")
	if !ok {
		return LinkTypes{folder, senderType}
	}
	variant := ""
	if d.variant != nil && recv.ParentType == d.variant.deviceType && mode == d.variant.mode {
		variant = d.variant.suffix
	}
	return LinkTypes{d.folder, senderType + "_" + strconv.Itoa(mode) + variant}
}

// NoProfiles is no profile folder at all: only the expert view.
var NoProfiles = LinkTypes{}

func (r *resolver) bidcos(iface string, recv, send LinkEnd) LinkTypes {
	answer := ""
	if r.q.LinkParamsetID != nil {
		answer = r.q.LinkParamsetID(recv.Address)
	}
	var rules *bidcosFile
	for _, word := range strings.Fields(answer) {
		id := word
		if strings.Contains(word, "=") {
			id = strings.SplitN(word, "=", 3)[1]
		}
		if f, ok := bidcosLinkFiles[id]; ok {
			rules = &f
			break
		}
	}
	if rules == nil {
		if iface == "BidCos-Wired" {
			return NoProfiles
		}
		return LinkTypes{recv.Type, send.Type}
	}
	receiverType := recv.Type
	switch rules.receiver {
	case "HMW_":
		receiverType = "HMW_" + recv.Type
	case "M":
		receiverType = recv.Type + "M"
	case "DIMMER":
		receiverType = "DIMMER"
	}
	if rules.virtualDimmer && recv.Type == "VIRTUAL_DIMMER" {
		receiverType = "DIMMER"
	}
	senderType := send.Type
	if rules.senderSuffix[0] != "" && send.ParentType == rules.senderSuffix[0] {
		senderType += rules.senderSuffix[1]
	}
	if rules.inputType {
		n, ok := r.masterEnum(send.Address, "INPUT_TYPE")
		if !ok {
			n = 1
		}
		senderType += "_" + strconv.Itoa(n)
	}
	if rules.pair && send.Group != "" && r.q.Linked != nil && r.q.Linked(send.Group, recv.Address) {
		senderType += "_PAIR"
	}
	return LinkTypes{receiverType, senderType}
}

// ProfileTypes answers the receiver folder and sender file the WebUI takes a link's profiles
// from (homematic-device-config's linkProfileTypes).
func ProfileTypes(iface string, receiver, sender LinkEnd, q Queries) LinkTypes {
	r := &resolver{q: q, cache: map[string]*MasterRead{}}
	if !strings.HasPrefix(iface, "HmIP") {
		return r.bidcos(iface, receiver, sender)
	}
	folder := r.hmipReceiver(receiver)
	senderType := r.hmipSender(receiver, sender)
	return r.dispatch(folder, senderType, receiver, sender)
}
