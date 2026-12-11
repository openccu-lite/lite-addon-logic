package hdc

import (
	"bytes"
	"compress/gzip"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func gz(t *testing.T, s string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	_, _ = w.Write([]byte(s))
	_ = w.Close()
	return b.Bytes()
}

func TestRead(t *testing.T) {
	d := &Data{FS: fstest.MapFS{
		"plain.json":     {Data: []byte(`{"a":1}`)},
		"packed.json.gz": {Data: gz(t, `{"a":2}`)},
		"broken.json.gz": {Data: []byte("not gzip")},
	}}
	var v map[string]int
	if err := d.read("plain.json", &v); err != nil || v["a"] != 1 {
		t.Errorf("plain: %v %v", err, v)
	}
	if err := d.read("packed.json", &v); err != nil || v["a"] != 2 {
		t.Errorf("gz: %v %v", err, v)
	}
	if err := d.read("broken.json", &v); err == nil {
		t.Error("broken gzip")
	}
	if err := d.read("missing.json", &v); !errors.Is(err, ErrNoData) {
		t.Errorf("missing: %v", err)
	}
	var none *Data
	if err := none.read("x", &v); !errors.Is(err, ErrNoData) {
		t.Errorf("nil: %v", err)
	}
	// no data at all: no profiles, no rule texts
	if f := (&Data{FS: fstest.MapFS{}}).RuleFields("SWITCH_VIRTUAL_RECEIVER", "de", nil); len(f) != 0 {
		t.Errorf("%+v", f)
	}
}

func TestRuleFields(t *testing.T) {
	d := &Data{FS: os.DirFS(filepath.Join(packageDir(t), "data", "dist"))}
	rules := []string{"LOGIC_INACTIVE", "LOGIC_OR", "LOGIC_AND"}
	f := d.RuleFields("SWITCH_VIRTUAL_RECEIVER", "de", rules)
	if c := f["LOGIC_COMBINATION"]; c.Label != "Verknüpfungsregel" || c.Options["LOGIC_AND"] != "AND (ein, wenn beide Werte ein)" {
		t.Errorf("switch: %+v", c)
	}
	f = d.RuleFields("BLIND_VIRTUAL_RECEIVER", "en", rules)
	if len(f) != 2 || f["LOGIC_COMBINATION_2"].Options["LOGIC_OR"] == "" {
		t.Errorf("blind: %+v", f)
	}
	if f := d.RuleFields("KEY_TRANSCEIVER", "en", rules); len(f) != 0 {
		t.Errorf("key: %+v", f)
	}
}

func TestFormatDuration(t *testing.T) {
	for _, c := range []struct {
		s    float64
		lang string
		want string
	}{{0.3, "de", "300 ms"}, {5, "en", "5 s"}, {180, "de", "3 min"}, {5400, "de", "1,5 h"}, {5400, "en", "1.5 h"}} {
		if got := FormatDuration(c.s, c.lang); got != c.want {
			t.Errorf("%v %s: %q", c.s, c.lang, got)
		}
	}
}
