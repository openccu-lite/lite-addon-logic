package model

import (
	"errors"
	"strings"
	"testing"
)

// The displays that take SUBMIT: written and read back the same, and sent as the string of bytes
// the CCU's dialogs write (statusdisplaydialog.js, iseHBDevices.js, encodeStringStatusDisplay).
const submitted = `name: Anzeigen
rules:
  - when:
      all: []
    then:
      - display: BidCos-RF/MEQ0000001:1
        kind: HM-Dis-WM55
        lines:
          - text: "Tür offen"
            icon: PADLOCK_OPEN
            color: RED
          - preset: 3
          - {}
          - text: "a=b&ß {value}"
      - display: BidCos-RF/MEQ0000002:3
        kind: HM-Dis-EP-WM55
        lines:
          - text: "Hallo"
            icon: EVERYTHING_OKAY
        sound: SHORT
        repetitions: 2
        interval: 30
        flash: GREEN
      - display: BidCos-RF/JPDISEP001:11
        kind: HB-DIS-EP-42BW
        lines:
          - text: "Größe"
            icon: SPRINKLER
      - display: BidCos-RF/JPDISEP002:9
        kind: HB-DIS-EP-75BW
        raw: 0x02,0x10,0x41,0x03
      - display: BidCos-RF/MEQ0000002:3
        kind: HM-Dis-EP-WM55
        flash: RED
`

func TestDisplaySubmit(t *testing.T) {
	p, err := DecodeProgram("p.yaml", "anzeigen", []byte(submitted))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(EncodeProgram(p, nil)); got != submitted {
		t.Errorf("written back:\n%s", got)
	}
	then := p.Rules[0].Then
	fill := func(string) string { return "zwölf Zeichen und mehr" }
	for i, want := range []string{
		"0x02,0x12,0x54,0x7d,0x72,0x20,0x6f,0x66,0x66,0x65,0x6e,0x11,0x81,0x13,0x82,0x0A,0x12,0x82,0x11,0x80,0x0A,0x0A," +
			"0x12,0x61,0x27,0x62,0x5d,0x5f,0x20,0x7a,0x77,0x7c,0x6c,0x66,0x11,0x80,0x0A,0x0A,0x0A,0x03",
		"0x02,0x0A,0x12,0x48,0x61,0x6c,0x6c,0x6f,0x13,0x85,0x0A,0x0A,0x0A,0x0A,0x14,0xC4,0x1C,0xD2,0x1D,0xE2,0x16,0xF2,0x03",
		"0x02,0x12,0x47,0x72,0x7c,0x7e,0x65,0x13,0x9a,0x0A" + strings.Repeat(",0x0A", 9) + ",0x03",
		"0x02,0x10,0x41,0x03",
		"0x02,0x0A,0x0A,0x0A,0x0A,0x0A,0x14,0xC0,0x1C,0xD0,0x1D,0xE0,0x16,0xF1,0x03",
	} {
		param, text := then[i].Display.Command(fill)
		if param != "SUBMIT" || text != want {
			t.Errorf("%d: %s %s\nwant %s", i, param, text, want)
		}
	}
	// the HmIP-WRCD's datapoint
	if param, _ := (&Display{Sound: "EVENT"}).Command(fill); param != "COMBINED_PARAMETER" {
		t.Errorf("WRCD: %s", param)
	}
	// a text that the placeholders leave empty is a blank, so the icon is shown
	d := &Display{Kind: DisplayHB42, Lines: []DisplayLine{{Text: "{value}", Icon: "BELL"}}}
	if _, text := d.Command(func(string) string { return "" }); !strings.HasPrefix(text, "0x02,0x12,0x20,0x13,0x92,0x0A,") {
		t.Errorf("empty text: %s", text)
	}
	// what a value brings that the display cannot show is a blank
	if got := (DisplayLine{Text: "{value}"}).ShownOn(DisplaySpecs[DisplayWM55], func(string) string { return "a_b[c]€d" }); got != "a b c  d" {
		t.Errorf("shown %q", got)
	}
}

func TestDisplaySubmitErrors(t *testing.T) {
	wm55 := "      - display: BidCos-RF/A:1\n        kind: HM-Dis-WM55\n"
	ep := "      - display: BidCos-RF/A:3\n        kind: HM-Dis-EP-WM55\n"
	hb42 := "      - display: BidCos-RF/A:11\n        kind: HB-DIS-EP-42BW\n"
	hb75 := "      - display: BidCos-RF/A:9\n        kind: HB-DIS-EP-75BW\n"
	wrcd := "      - display: HmIP-RF/A:3\n"
	for _, c := range []struct{ name, action, msg string }{
		{"unknown kind", "      - display: BidCos-RF/A:1\n        kind: HM-Dis-XY\n        sound: EVENT\n", "is no kind of display"},
		{"kind not text", "      - display: BidCos-RF/A:1\n        kind: 5\n", "must be text"},
		{"seven lines", wm55 + "        lines:\n" + strings.Repeat("          - text: a\n", 7), "a display has 6 lines"},
		{"four lines", ep + "        lines:\n" + strings.Repeat("          - text: a\n", 4), "a display has 3 lines"},
		{"13 characters", wm55 + "        lines:\n          - text: \"1234567890123\"\n", "shows 12 characters"},
		{"17 characters", hb42 + "        lines:\n          - text: \"12345678901234567\"\n", "shows 16 characters"},
		{"an underscore", wm55 + "        lines:\n          - text: \"a_b\"\n", "cannot show \"_\""},
		{"a bracket", hb42 + "        lines:\n          - text: \"[a]\"\n", "cannot show \"[\""},
		{"preset on a WRCD", wrcd + "        lines:\n          - preset: 1\n", "keeps no texts of its own"},
		{"preset too high", ep + "        lines:\n          - preset: 11\n", "preset: a text the display keeps, 1 to 10"},
		{"preset zero", wm55 + "        lines:\n          - preset: 0\n", "whole number from 1 to 99"},
		{"preset and text", wm55 + "        lines:\n          - text: a\n            preset: 2\n", "a text or a preset, not both"},
		{"align on a WM55", wm55 + "        lines:\n          - text: a\n            align: LEFT\n", "only the HmIP-WRCD has align"},
		{"colour on a 42BW", hb42 + "        lines:\n          - text: a\n            color: RED\n", "the display has no colours"},
		{"colour on a WM55", wm55 + "        lines:\n          - text: a\n            color: PINK\n", "a colour is WHITE, RED, ORANGE, YELLOW, GREEN or BLUE"},
		{"WRCD icon on a WM55", wm55 + "        lines:\n          - icon: CLOCK\n", "is not an icon of the display"},
		{"a signal light on an EP", ep + "        lines:\n          - icon: SIGNAL_RED\n", "is not an icon of the display"},
		{"sound on a WM55", wm55 + "        sound: SHORT\n", "is not a signal tone"},
		{"WRCD sound on an EP", ep + "        sound: EVENT\n", "is not a signal tone"},
		{"interval on an EP", ep + "        sound: SHORT\n        interval: 15\n", "interval: 10 to 160 seconds in steps of 10"},
		{"flash on a WM55", wm55 + "        flash: RED\n", "is not a flash of the display"},
		{"flash", ep + "        flash: BLUE\n", "is not a flash of the display"},
		{"flash not text", ep + "        flash: 5\n", "must be text"},
		{"raw on a WM55", wm55 + "        raw: \"0x02,0x03\"\n", "only an HB-DIS-EP-75BW takes a raw command"},
		{"lines on a 75BW", hb75 + "        lines:\n          - text: a\n", "takes its command as it is"},
		{"no raw", hb75, "raw: the bytes the display takes"},
		{"raw without its end", hb75 + "        raw: \"0x02,0x41\"\n", "raw: the bytes the display takes"},
		{"raw not hex", hb75 + "        raw: \"0x02,A,0x03\"\n", "raw: the bytes the display takes"},
		{"raw too long", hb75 + "        raw: \"0x02," + strings.Repeat("0x41,", 900) + "0x03\"\n", "longer than 4096"},
		{"flash elsewhere", "      - variable: v\n        to: true\n        flash: RED\n", "only a \"display\" activity has \"flash\""},
		{"kind elsewhere", "      - variable: v\n        to: true\n        kind: HM-Dis-WM55\n", "only a \"display\" activity has \"kind\""},
	} {
		_, err := DecodeProgram("p.yaml", "p", []byte(prog("", c.action)))
		var e *Error
		if !errors.As(err, &e) || !strings.Contains(e.Msg, c.msg) || e.Line == 0 {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	// what the reader's ranges do not reach
	if got := (&Display{Kind: DisplayWM55, Lines: []DisplayLine{{Preset: -1}}}).Check(); !strings.Contains(got, "1 to 20") {
		t.Errorf("a negative preset: %s", got)
	}
	if got := (&Display{Kind: DisplayEP, Flash: "RED", Sound: "SHORT", Repetitions: 15, Interval: 160}).Check(); got != "" {
		t.Errorf("EP: %s", got)
	}
}

// The lists are the CCU dialogs': the order decides the byte that is sent.
func TestDisplaySubmitLists(t *testing.T) {
	if len(WM55Icons) != 12 || len(EPIcons) != 9 || len(HB42Icons) != 27 || HB42Icons[26] != "SPRINKLER" || WM55Icons[11] != "SIGNAL_RED" {
		t.Errorf("icons %d %d %d", len(WM55Icons), len(EPIcons), len(HB42Icons))
	}
	for i, name := range submitIcons {
		if DisplayIcons[i+1] != name {
			t.Errorf("icon %d: %s is %s on the WRCD", i, name, DisplayIcons[i+1])
		}
	}
	for _, s := range EPSounds {
		if epSoundOf[s] == "" {
			t.Errorf("sound %s has no byte", s)
		}
	}
}
