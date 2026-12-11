package hdc

import (
	"math"
	"path/filepath"
	"strings"
	"testing"
)

// The form of a profile, the words for its fields and the durations written for them, over the
// conformance corpus's apply cases.
func TestFormFieldsAndDurations(t *testing.T) {
	pkg := packageDir(t)
	data := packageData(t)
	var corpus struct {
		Descriptions map[string]map[string]Param `json:"descriptions"`
	}
	readJSON(t, filepath.Join(pkg, "fixtures", "descriptions.json"), &corpus)
	var cases struct {
		Cases []struct {
			Kind  string `json:"kind"`
			Input struct {
				ReceiverType string `json:"receiverType"`
				SenderType   string `json:"senderType"`
				ProfileID    int    `json:"profileId"`
				Description  string `json:"description"`
			} `json:"input"`
		} `json:"cases"`
	}
	readJSON(t, filepath.Join(pkg, "fixtures", "cases", "apply.json"), &cases)
	times, params, labelled := 0, 0, 0
	for _, c := range cases.Cases {
		if c.Kind != "apply" {
			continue
		}
		in := c.Input
		desc := corpus.Descriptions[in.Description]
		for _, p := range data.ProfilesFor(in.ReceiverType, in.SenderType) {
			if p.ID != in.ProfileID {
				continue
			}
			if p.Label("de") == "" || p.Label("en") == "" {
				t.Errorf("%s profile %d has no label", in.ReceiverType, p.ID)
			}
			for _, lang := range []string{"de", "en"} {
				for _, f := range data.FormFields(lang, in.ReceiverType, p, desc) {
					if len(f.Params) == 0 {
						t.Errorf("%s: a field without parameters: %+v", in.ReceiverType, f)
					}
					if f.Label != "" {
						labelled++
					}
					switch f.Kind {
					case "time":
						times++
						if !strings.HasSuffix(f.Prefix, "_TIME") {
							t.Errorf("%s: time prefix %q", in.ReceiverType, f.Prefix)
						}
						for _, s := range []float64{0, 0.5, 3, 180, 3600, 7200} {
							v, ok := EncodeDuration(desc, f.Prefix, s)
							if !ok || len(v) != 2 {
								t.Errorf("%s %s %gs: %v %v", in.ReceiverType, f.Prefix, s, v, ok)
							}
						}
						if _, ok := EncodeDuration(desc, f.Prefix, -1); ok {
							t.Error("a negative duration")
						}
						if _, ok := EncodeDuration(desc, f.Prefix, math.NaN()); ok {
							t.Error("NaN")
						}
						if _, ok := EncodeDuration(desc, f.Prefix, 1e12); ok {
							t.Error("a duration that fits no unit")
						}
					default:
						params++
						if l := data.ParamLabel(lang, in.ReceiverType, f.Params[0]); f.Label == "" && l != "" {
							t.Errorf("%s: %s has a label %q the field lacks", in.ReceiverType, f.Params[0], l)
						}
					}
				}
			}
		}
	}
	if times == 0 || params == 0 || labelled == 0 {
		t.Fatalf("time fields %d, parameter fields %d, labelled %d", times, params, labelled)
	}
	if _, ok := EncodeDuration(map[string]Param{}, "SHORT_ON_TIME", 3); ok {
		t.Error("a duration without its pair")
	}
	if (Profile{Key: "k"}).Label("de") != "k" {
		t.Error("a profile without a name")
	}
}

// The finest unit that holds a duration, and the coarsest one rounded.
func TestEncodeDuration(t *testing.T) {
	desc := map[string]Param{
		"SHORT_ON_TIME_BASE":   {Type: "ENUM"},
		"SHORT_ON_TIME_FACTOR": {Type: "INTEGER", Max: 31.0},
	}
	for _, x := range []struct {
		s           float64
		base, count float64
	}{{0, 0, 0}, {1, 0, 10}, {0.5, 0, 5}, {180, 3, 18}, {3600, 5, 12}, {3700, 7, 1}} {
		v, ok := EncodeDuration(desc, "SHORT_ON_TIME", x.s)
		if !ok || v["SHORT_ON_TIME_BASE"] != x.base || v["SHORT_ON_TIME_FACTOR"] != x.count {
			t.Errorf("%gs: %v %v", x.s, v, ok)
		}
	}
}
