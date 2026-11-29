package model

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// ActionDisplay writes lines, icons and an optional signal to a display channel in one command.
// Display.Kind says which display it is: "" the HmIP-WRCD (ACOUSTIC_DISPLAY_RECEIVER), which
// takes the CCU's text in COMBINED_PARAMETER; HM-Dis-WM55, HM-Dis-EP-WM55, HB-DIS-EP-42BW and
// HB-DIS-EP-75BW, which take the CCU's string of bytes in SUBMIT. Display.Command builds it.
const ActionDisplay ActionKind = "display"

const (
	// MaxDisplayLines is how many lines the HmIP-WRCD has.
	MaxDisplayLines = 5
	// MaxDisplayText is how many characters of a line the HmIP-WRCD shows; what a text is with
	// its placeholders filled is cut there.
	MaxDisplayText = 16
	// MaxDisplayStored bounds a line's text as it is stored, placeholders and all.
	MaxDisplayStored = 64
	// MaxDisplayRaw bounds an HB-DIS-EP-75BW's command as it is stored.
	MaxDisplayRaw = 4096
)

// The kinds of display, by the device type they are named after (the -MAINS variants of the HB
// displays are the same display). "" is the HmIP-WRCD.
const (
	DisplayWRCD = ""
	DisplayWM55 = "HM-Dis-WM55"
	DisplayEP   = "HM-Dis-EP-WM55"
	DisplayHB42 = "HB-DIS-EP-42BW"
	DisplayHB75 = "HB-DIS-EP-75BW"
)

// The lists of the HmIP-WRCD, in the order of the device's own description: an entry is stored
// by its name and sent as its number.
var (
	DisplayIcons = []string{"NO_ICON", "LAMP_OFF", "LAMP_ON", "PADLOCK_OPEN", "PADLOCK_CLOSED", "ERROR", "EVERYTHING_OKAY", "INFORMATION", "NEW_MESSAGE", "SERVICE_MESSAGE",
		"SUN", "MOON", "WIND", "CLOUD", "THUNDERSTORM", "DRIZZLE", "CLOUD_AND_MOOON", "RAIN", "SNOW", "CLOUD_AND_SUN", "CLOUD_SUN_AND_RAIN", "SNOWFLAKE", "RAINDROP", "FLAME",
		"WINDOW_OPEN", "SHUTTERS", "ECO", "PROTECTION_DEACTIVATED", "EXTERNAL_PROTECTION", "INTERNAL_PROTECTION", "BELL", "CLOCK"}
	DisplaySounds = []string{"LOW_BATTERY", "DISARMED", "INTERNALLY_ARMED", "EXTERNALLY_ARMED", "DELAYED_INTERNALLY_ARMED", "DELAYED_EXTERNALLY_ARMED", "EVENT", "ERROR"}
	DisplayAligns = []string{"LEFT", "CENTER", "RIGHT"}
	DisplayColors = []string{"WHITE", "BLACK"}
)

// The lists of the displays that take SUBMIT, in the order of the CCU's own dialogs: an entry is
// stored by its name and sent as 0x80 plus its index. The first nine icons are the same pictures
// on all of them (and the HmIP-WRCD's first nine, whose names they take).
var (
	submitIcons = []string{"LAMP_OFF", "LAMP_ON", "PADLOCK_OPEN", "PADLOCK_CLOSED", "ERROR", "EVERYTHING_OKAY", "INFORMATION", "NEW_MESSAGE", "SERVICE_MESSAGE"}
	// WM55Icons are the HM-Dis-WM55's icons, EPIcons the HM-Dis-EP-WM55's, HB42Icons the
	// HB-DIS-EP-42BW's.
	WM55Icons = append(append([]string(nil), submitIcons...), "SIGNAL_GREEN", "SIGNAL_YELLOW", "SIGNAL_RED")
	EPIcons   = submitIcons
	HB42Icons = append(append([]string(nil), submitIcons...), "GARAGE", "SHUTTER", "SHUTTER_UP", "SHUTTER_DOWN", "UP", "DOWN", "FROST", "WARNING", "FAULT",
		"BELL", "CALENDAR", "THERMOMETER", "BATTERY", "RADIATOR_HORIZONTAL", "RADIATOR_VERTICAL", "BATHTUB", "WATER_TAP", "SPRINKLER")
	// WM55Colors are the HM-Dis-WM55's text colours (WHITE first, the default).
	WM55Colors = []string{"WHITE", "RED", "ORANGE", "YELLOW", "GREEN", "BLUE"}
	// EPSounds are the HM-Dis-EP-WM55's signal tones (the byte each is sent as in epSoundOf;
	// none is 0xC0), EPFlashes its flashes (0xF1 to 0xF3; none is 0xF0).
	EPSounds  = []string{"LONG", "LONG_LONG", "LONG_SHORT", "LONG_SHORT_SHORT", "SHORT", "SHORT_SHORT"}
	epSoundOf = map[string]string{"LONG": "0xC6", "LONG_LONG": "0xC1", "LONG_SHORT": "0xC2", "LONG_SHORT_SHORT": "0xC3", "SHORT": "0xC4", "SHORT_SHORT": "0xC5"}
	EPFlashes = []string{"RED", "GREEN", "ORANGE"}
)

// DisplaySpec is what a kind of display offers: how many lines and characters, the texts it keeps
// that a line shows by number, the icons, colours and signals - as the CCU's dialog for it does.
type DisplaySpec struct {
	Lines, Width int
	// Presets is how many texts the device keeps in its settings (a line shows one by number).
	Presets int
	Icons   []string
	// Colors are a line's text colours; WRCD: also a background and an alignment.
	Colors []string
	WRCD   bool
	// Sounds are the signal tones; Intervals the pause between two: from, to, step.
	Sounds    []string
	Intervals [3]int
	Flash     bool
	// Raw: the command is typed as the CCU's string of bytes (the HB-DIS-EP-75BW).
	Raw bool
	// Param is the datapoint the command goes to.
	Param string
	// sz is the byte that stands for ß.
	sz string
}

// DisplaySpecs are the kinds of display, by Display.Kind.
var DisplaySpecs = map[string]DisplaySpec{
	DisplayWRCD: {Lines: MaxDisplayLines, Width: MaxDisplayText, Icons: DisplayIcons, Colors: DisplayColors, WRCD: true, Sounds: DisplaySounds, Intervals: [3]int{5, 80, 5}, Param: "COMBINED_PARAMETER"},
	DisplayWM55: {Lines: 6, Width: 12, Presets: 20, Icons: WM55Icons, Colors: WM55Colors, Param: "SUBMIT", sz: "0x5f"},
	DisplayEP:   {Lines: 3, Width: 12, Presets: 10, Icons: EPIcons, Sounds: EPSounds, Intervals: [3]int{10, 160, 10}, Flash: true, Param: "SUBMIT", sz: "0x5f"},
	DisplayHB42: {Lines: 10, Width: 16, Presets: 20, Icons: HB42Icons, Param: "SUBMIT", sz: "0x7e"},
	DisplayHB75: {Raw: true, Param: "SUBMIT"},
}

// Display is what an ActionDisplay shows: Lines[i] is line i+1 of the display.
type Display struct {
	// Kind is the kind of display (DisplayWM55 …); "" is the HmIP-WRCD.
	Kind  string        `json:"kind,omitempty"`
	Lines []DisplayLine `json:"lines,omitempty"`
	// Sound is the signal tone played with it (an entry of the spec's Sounds), "" for none;
	// Repetitions how often it is repeated (0 to 14, 15: without end), Interval the seconds
	// between two (0: the spec's shortest).
	Sound       string `json:"sound,omitempty"`
	Repetitions int    `json:"repetitions,omitempty"`
	Interval    int    `json:"interval,omitempty"`
	// Flash is the HM-Dis-EP-WM55's flash (RED, GREEN, ORANGE), "" for none.
	Flash string `json:"flash,omitempty"`
	// Raw is the HB-DIS-EP-75BW's command as the CCU's string of bytes ("0x02,…,0x03").
	Raw string `json:"raw,omitempty"`
}

// DisplayLine is one line: a text (with the placeholders {value}, {var:<key>}, {program},
// {trigger} and {time}) or a text the device keeps (Preset, from 1), an icon, the colours and,
// on the HmIP-WRCD, where the text stands. A line without text and icon is not sent on the
// HmIP-WRCD (it keeps what it shows) and is empty on the others.
type DisplayLine struct {
	Text string `json:"text,omitempty"`
	// Preset is the number of a text the device keeps in its settings, 0 for none.
	Preset int `json:"preset,omitempty"`
	// Icon is an entry of the spec's Icons, "" for none.
	Icon string `json:"icon,omitempty"`
	// Align is LEFT, CENTER or RIGHT; "" is CENTER (HmIP-WRCD only).
	Align string `json:"align,omitempty"`
	// Color is the text's colour, Background the line's: on the HmIP-WRCD BLACK or WHITE, ""
	// a black text on a white line; on the HM-Dis-WM55 Color is one of WM55Colors, "" white.
	Color      string `json:"color,omitempty"`
	Background string `json:"background,omitempty"`
}

// Empty says whether the line has neither a text nor an icon.
func (l DisplayLine) Empty() bool { return l.Text == "" && l.Icon == "" && l.Preset == 0 }

func index(list []string, s string) int {
	for i, x := range list {
		if x == s {
			return i
		}
	}
	return -1
}

// displayChars are what the HmIP-WRCD shows besides plain ASCII, and the characters that stand
// for them in the text the device takes (the CCU's own table).
var displayChars = map[rune]rune{'Ä': '[', 'Ö': '#', 'Ü': '$', 'ä': '²', 'ö': '|', 'ü': '³', 'ß': '_', '&': ']', '\'': 'µ'}

// submitChars are what the displays that take SUBMIT show besides plain ASCII, and the byte each
// is sent as (the CCU's encodeStringStatusDisplay); ß is the spec's own.
var submitChars = map[rune]byte{'Ä': 0x5b, 'Ö': 0x23, 'Ü': 0x24, 'ä': 0x7b, 'ö': 0x7c, 'ü': 0x7d, '&': 0x5d, '=': 0x27}

// submitTaken are the ASCII characters whose bytes stand for another character on those displays.
const submitTaken = "[#${|}]'_~"

// Shows says whether a display of this kind shows r in a line's text.
func (s DisplaySpec) Shows(r rune) bool {
	if s.WRCD {
		if _, ok := displayChars[r]; ok {
			return true
		}
		return r >= 0x20 && r <= 0x7e && !strings.ContainsRune(",={}", r)
	}
	if _, ok := submitChars[r]; ok || r == 'ß' {
		return true
	}
	return r >= 0x20 && r <= 0x7e && !strings.ContainsRune(submitTaken, r)
}

var rawCommand = regexp.MustCompile(`^0x02(,0x[0-9A-Fa-f]{1,2})*,0x03$`)

// Check says what is wrong with a display, "" when it can be stored.
func (d *Display) Check() string {
	s, ok := DisplaySpecs[d.Kind]
	if !ok {
		return fmt.Sprintf("%q is no kind of display (HM-Dis-WM55, HM-Dis-EP-WM55, HB-DIS-EP-42BW, HB-DIS-EP-75BW; left out: the HmIP-WRCD)", d.Kind)
	}
	if s.Raw {
		switch {
		case len(d.Lines) > 0 || d.Sound != "" || d.Repetitions != 0 || d.Interval != 0 || d.Flash != "":
			return "an HB-DIS-EP-75BW takes its command as it is: raw, nothing else"
		case len(d.Raw) > MaxDisplayRaw:
			return fmt.Sprintf("raw: longer than %d characters", MaxDisplayRaw)
		case !rawCommand.MatchString(d.Raw):
			return "raw: the bytes the display takes, 0x02 first, 0x03 last, separated by commas"
		}
		return ""
	}
	if d.Raw != "" {
		return "only an HB-DIS-EP-75BW takes a raw command"
	}
	if len(d.Lines) > s.Lines {
		return fmt.Sprintf("a display has %d lines", s.Lines)
	}
	shown := false
	for i, l := range d.Lines {
		if msg := s.checkLine(l); msg != "" {
			return fmt.Sprintf("line %d: %s", i+1, msg)
		}
		shown = shown || !l.Empty()
	}
	if n := len(d.Lines); n > 0 && d.Lines[n-1] == (DisplayLine{}) {
		return "the last line listed has nothing in it"
	}
	switch {
	case d.Sound != "" && index(s.Sounds, d.Sound) < 0:
		return fmt.Sprintf("%q is not a signal tone of the display", d.Sound)
	case d.Sound == "" && (d.Repetitions != 0 || d.Interval != 0):
		return "repetitions and interval belong to a sound"
	case d.Repetitions < 0 || d.Repetitions > 15:
		return "repetitions: 0 to 14, or 15 for without end"
	case d.Interval != 0 && (d.Interval < s.Intervals[0] || d.Interval > s.Intervals[1] || d.Interval%s.Intervals[2] != 0):
		return fmt.Sprintf("interval: %d to %d seconds in steps of %d", s.Intervals[0], s.Intervals[1], s.Intervals[2])
	case d.Flash != "" && (!s.Flash || index(EPFlashes, d.Flash) < 0):
		return fmt.Sprintf("%q is not a flash of the display", d.Flash)
	case !shown && d.Sound == "" && d.Flash == "":
		return "a display activity shows a line or plays a sound"
	}
	return ""
}

func (s DisplaySpec) checkLine(l DisplayLine) string {
	rest := placeholder.ReplaceAllStringFunc(l.Text, func(m string) string {
		if strings.HasPrefix(m, "{secret:") {
			return m
		}
		return ""
	})
	switch {
	case strings.Contains(rest, "{secret:"):
		return "a secret is not shown on a display"
	case utf8.RuneCountInString(l.Text) > MaxDisplayStored:
		return fmt.Sprintf("the text is longer than %d characters", MaxDisplayStored)
	case utf8.RuneCountInString(rest) > s.Width:
		return fmt.Sprintf("the display shows %d characters of a line", s.Width)
	case l.Preset != 0 && s.Presets == 0:
		return "this display keeps no texts of its own"
	case l.Preset < 0 || l.Preset > s.Presets:
		return fmt.Sprintf("preset: a text the display keeps, 1 to %d", s.Presets)
	case l.Preset != 0 && l.Text != "":
		return "a text or a preset, not both"
	case l.Icon != "" && (index(s.Icons, l.Icon) < 0 || (s.WRCD && index(s.Icons, l.Icon) < 1)):
		return fmt.Sprintf("%q is not an icon of the display", l.Icon)
	case !s.WRCD && (l.Align != "" || l.Background != ""):
		return "only the HmIP-WRCD has align and background"
	case s.WRCD && l.Align != "" && index(DisplayAligns, l.Align) < 0:
		return "align is LEFT, CENTER or RIGHT"
	case l.Color != "" && len(s.Colors) == 0:
		return "the display has no colours"
	case (l.Color != "" && index(s.Colors, l.Color) < 0) || (l.Background != "" && index(s.Colors, l.Background) < 0):
		return "a colour is " + strings.Join(s.Colors[:len(s.Colors)-1], ", ") + " or " + s.Colors[len(s.Colors)-1]
	}
	for _, r := range rest {
		if !s.Shows(r) {
			return fmt.Sprintf("the display cannot show %q", string(r))
		}
	}
	return ""
}

// Placeholders lists the placeholders' names in the lines' texts, each once, in their order.
func (d *Display) Placeholders() []string {
	var out []string
	seen := map[string]bool{}
	for _, l := range d.Lines {
		for _, m := range placeholder.FindAllStringSubmatch(l.Text, -1) {
			if !seen[m[1]] {
				seen[m[1]] = true
				out = append(out, m[1])
			}
		}
	}
	return out
}

func (d *Display) uses(variable string) bool {
	for _, p := range d.Placeholders() {
		if p == "var:"+variable {
			return true
		}
	}
	return false
}

// Shown answers a line's text as the HmIP-WRCD gets it: see ShownOn.
func (l DisplayLine) Shown(fill func(name string) string) string {
	return l.ShownOn(DisplaySpecs[DisplayWRCD], fill)
}

// ShownOn answers a line's text as a display of this kind gets it: the placeholders filled
// (fill answers the text for a placeholder's name), what the display cannot show replaced by a
// blank, cut to the display's width.
func (l DisplayLine) ShownOn(s DisplaySpec, fill func(name string) string) string {
	str := Expand(l.Text, fill, func(v string) string { return v })
	out := make([]rune, 0, s.Width)
	for _, r := range str {
		if len(out) == s.Width {
			break
		}
		if !s.Shows(r) {
			r = ' '
		}
		out = append(out, r)
	}
	return strings.TrimRight(string(out), " ")
}

// Command answers the datapoint and the text a display of the activity's kind takes for it.
func (d *Display) Command(fill func(name string) string) (param, text string) {
	s := DisplaySpecs[d.Kind]
	switch {
	case s.Raw:
		return s.Param, d.Raw
	case s.WRCD:
		return s.Param, d.Combined(fill)
	}
	return s.Param, d.submit(s, fill)
}

// Combined builds the text the HmIP-WRCD takes in COMBINED_PARAMETER, the way the CCU writes
// it: one block per line that has a text or an icon -
// {DDBC=<background>,DDTC=<text colour>,DDI=<icon number>,DDA=<alignment>,DDS=<text>,DDID=<line>}
// - the last of them with DDC=true (show it now), then {R=…,IN=…,ANS=…} for a sound.
func (d *Display) Combined(fill func(name string) string) string {
	or := func(s, def string) string {
		if s == "" {
			return def
		}
		return s
	}
	var blocks []string
	for i, l := range d.Lines {
		if l.Empty() {
			continue
		}
		text := []rune(l.Shown(fill))
		for j, r := range text {
			if c, ok := displayChars[r]; ok {
				text[j] = c
			}
		}
		icon := 0
		if l.Icon != "" {
			icon = index(DisplayIcons, l.Icon)
		}
		blocks = append(blocks, fmt.Sprintf("{DDBC=%s,DDTC=%s,DDI=%d,DDA=%s,DDS=%s,DDID=%d}", or(l.Background, "WHITE"), or(l.Color, "BLACK"), icon, or(l.Align, "CENTER"), string(text), i+1))
	}
	if n := len(blocks); n > 0 {
		blocks[n-1] = strings.TrimSuffix(blocks[n-1], "}") + ",DDC=true}"
	}
	if d.Sound != "" {
		interval := d.Interval
		if interval == 0 {
			interval = 5
		}
		blocks = append(blocks, fmt.Sprintf("{R=%d,IN=%d,ANS=%d}", d.Repetitions, interval, index(DisplaySounds, d.Sound)))
	}
	return strings.Join(blocks, ",")
}

// submit builds the string of bytes a display takes in SUBMIT, the way the CCU's dialog writes
// it: 0x02, then per line either 0x0A (empty) or 0x12, the text (its characters, or 0x80 plus a
// kept text's index), on the HM-Dis-WM55 0x11 and the colour, 0x13 and the icon where there is
// one, and 0x0A; on the HM-Dis-EP-WM55 the device's first and last line stay empty and the
// signal follows (0x14 tone, 0x1C repetitions, 0x1D pause, 0x16 flash); 0x03 at the end.
func (d *Display) submit(s DisplaySpec, fill func(name string) string) string {
	out := []string{"0x02"}
	if d.Kind == DisplayEP {
		out = append(out, "0x0A")
	}
	for i := 0; i < s.Lines; i++ {
		var l DisplayLine
		if i < len(d.Lines) {
			l = d.Lines[i]
		}
		if l.Empty() {
			out = append(out, "0x0A")
			continue
		}
		out = append(out, "0x12")
		if l.Preset > 0 {
			out = append(out, fmt.Sprintf("0x%x", 0x80+l.Preset-1))
		} else {
			text := l.ShownOn(s, fill)
			if text == "" {
				text = " "
			}
			for _, r := range text {
				switch c, ok := submitChars[r]; {
				case ok:
					out = append(out, fmt.Sprintf("0x%02x", c))
				case r == 'ß':
					out = append(out, s.sz)
				default:
					out = append(out, fmt.Sprintf("0x%02x", r))
				}
			}
		}
		if len(s.Colors) > 0 {
			out = append(out, "0x11", fmt.Sprintf("0x%x", 0x80+max(index(s.Colors, l.Color), 0)))
		}
		if l.Icon != "" {
			out = append(out, "0x13", fmt.Sprintf("0x%x", 0x80+index(s.Icons, l.Icon)))
		}
		out = append(out, "0x0A")
	}
	if d.Kind == DisplayEP {
		sound := "0xC0"
		if d.Sound != "" {
			sound = epSoundOf[d.Sound]
		}
		interval := d.Interval
		if interval == 0 {
			interval = s.Intervals[0]
		}
		out = append(out, "0x0A", "0x14", sound, "0x1C", fmt.Sprintf("0xD%X", d.Repetitions), "0x1D", fmt.Sprintf("0xE%X", interval/10-1), "0x16", fmt.Sprintf("0xF%d", index(EPFlashes, d.Flash)+1))
	}
	return strings.Join(append(out, "0x03"), ",")
}
