package links

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// packageFile finds a file of the pinned homematic-device-config package (ui/node_modules).
func packageFile(t *testing.T, name string) string {
	t.Helper()
	dir, _ := filepath.Abs(".")
	for {
		p := filepath.Join(dir, "ui", "node_modules", "homematic-device-config", name)
		if _, err := os.Stat(p); err == nil {
			return p
		}
		up := filepath.Dir(dir)
		if up == dir {
			t.Fatalf("homematic-device-config is not installed: run npm ci in ui/ first")
		}
		dir = up
	}
}

// TestVirtualConformance holds VirtualOutputs and CombineLevels to the package's `virtual`
// cases (fixtures/cases/virtual.json).
func TestVirtualConformance(t *testing.T) {
	b, err := os.ReadFile(packageFile(t, "fixtures/cases/virtual.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Cases []struct {
			ID    string `json:"id"`
			Kind  string `json:"kind"`
			Input struct {
				Op       string        `json:"op"`
				Channels []ChannelDesc `json:"channels"`
				Steps    []RuleStep    `json:"steps"`
			} `json:"input"`
			Expect json.RawMessage `json:"expect"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(b, &file); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, c := range file.Cases {
		if c.Kind != "virtual" {
			continue
		}
		n++
		switch c.Input.Op {
		case "outputs":
			got, _ := json.Marshal(VirtualOutputs(c.Input.Channels))
			var a, e any
			_ = json.Unmarshal(got, &a)
			_ = json.Unmarshal(c.Expect, &e)
			if a == nil {
				a = []any{}
			}
			if !reflect.DeepEqual(a, e) {
				t.Errorf("%s:\n got %s\nwant %s", c.ID, got, c.Expect)
			}
		case "combine":
			var want float64
			_ = json.Unmarshal(c.Expect, &want)
			if got := CombineLevels(c.Input.Steps); math.Abs(got-want) > 1e-9 {
				t.Errorf("%s: got %v, want %v", c.ID, got, want)
			}
		default:
			t.Errorf("%s: unknown op %q", c.ID, c.Input.Op)
		}
	}
	if n < 100 {
		t.Fatalf("only %d virtual cases", n)
	}
}
