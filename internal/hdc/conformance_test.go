package hdc

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// packageDir finds homematic-device-config as the page installed it (ui/node_modules, npm ci).
func packageDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	for {
		p := filepath.Join(dir, "ui", "node_modules", "homematic-device-config")
		if _, err := os.Stat(filepath.Join(p, "fixtures", "descriptions.json")); err == nil {
			return p
		}
		up := filepath.Dir(dir)
		if up == dir {
			t.Fatal("homematic-device-config is not installed: run npm ci in ui/ first")
		}
		dir = up
	}
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

// PackageData answers the installed package's data (for the other packages' tests).
func packageData(t *testing.T) *Data {
	return &Data{FS: os.DirFS(filepath.Join(packageDir(t), "data", "dist"))}
}

type caseInput struct {
	InterfaceName string         `json:"interfaceName"`
	Sender        LinkEnd        `json:"sender"`
	Receiver      LinkEnd        `json:"receiver"`
	Description   string         `json:"description"`
	Values        map[string]any `json:"values"`
	Language      string         `json:"language"`
	Queries       *struct {
		Master map[string]struct {
			Values      map[string]any `json:"values"`
			Description string         `json:"description"`
		} `json:"master"`
		ChannelMode    map[string]string `json:"channelMode"`
		LinkParamsetID map[string]string `json:"linkParamsetId"`
		Linked         [][2]string       `json:"linked"`
	} `json:"queries"`
}

type caseExpect struct {
	Detected     *ProfileRef  `json:"detected"`
	Custom       bool         `json:"custom"`
	Summary      string       `json:"summary"`
	SummaryParts SummaryParts `json:"summaryParts"`
	Types        LinkTypes    `json:"types"`
}

// TestConformance runs homematic-device-config's link cases (links.json, real-links.json): the
// profile types, the detected profile and the summary must be the TypeScript engine's.
func TestConformance(t *testing.T) {
	pkg := packageDir(t)
	data := packageData(t)
	var corpus struct {
		Descriptions map[string]map[string]Param `json:"descriptions"`
	}
	readJSON(t, filepath.Join(pkg, "fixtures", "descriptions.json"), &corpus)
	n := 0
	for _, file := range []string{"links.json", "real-links.json"} {
		var cases struct {
			Cases []struct {
				ID     string     `json:"id"`
				Kind   string     `json:"kind"`
				Input  caseInput  `json:"input"`
				Expect caseExpect `json:"expect"`
			} `json:"cases"`
		}
		readJSON(t, filepath.Join(pkg, "fixtures", "cases", file), &cases)
		for _, c := range cases.Cases {
			if c.Kind != "link" {
				continue
			}
			n++
			in := c.Input
			desc, ok := corpus.Descriptions[in.Description]
			if !ok {
				t.Fatalf("%s: no description %s", c.ID, in.Description)
			}
			values := in.Values
			if values == nil {
				values = Defaults(desc)
			}
			var q Queries
			if in.Queries != nil {
				a := in.Queries
				if a.Master != nil {
					q.Master = func(address string) (*MasterRead, bool) {
						m, ok := a.Master[address]
						if !ok {
							return nil, false
						}
						return &MasterRead{Values: m.Values, Description: corpus.Descriptions[m.Description]}, true
					}
				}
				if a.ChannelMode != nil {
					q.ChannelMode = func(address string) string { return a.ChannelMode[address] }
				}
				if a.LinkParamsetID != nil {
					q.LinkParamsetID = func(address string) string { return a.LinkParamsetID[address] }
				}
				if a.Linked != nil {
					q.Linked = func(s, r string) bool {
						for _, l := range a.Linked {
							if l[0] == s && l[1] == r {
								return true
							}
						}
						return false
					}
				}
			}
			got := data.Link(LinkRequest{Interface: in.InterfaceName, Sender: in.Sender, Receiver: in.Receiver,
				Description: desc, Values: values, Lang: in.Language, Queries: q})
			want := c.Expect
			if want.SummaryParts.Values == nil {
				want.SummaryParts.Values = []string{}
			}
			if !reflect.DeepEqual(got.Detected, want.Detected) || got.Custom != want.Custom || got.Summary != want.Summary ||
				!reflect.DeepEqual(got.SummaryParts, want.SummaryParts) || got.Types != want.Types {
				t.Errorf("%s:\n got %+v %+v\nwant %+v %+v", c.ID, got, got.Detected, want, want.Detected)
			}
		}
	}
	if n < 100 {
		t.Fatalf("only %d link cases ran", n)
	}
}
