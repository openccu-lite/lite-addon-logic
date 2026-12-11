// Package hdc is the slice of homematic-device-config's engine the daemon needs for direct links:
// which profile a link follows and its one-sentence summary ("Treppenhauslicht, 3 min"), from the
// package's own data files (the WebUI's easymode profiles and string tables). It is a port of the
// TypeScript engine's `linkProfileTypes`, `detectLinkProfile` and the summary of `simpleLinkView`,
// held to the package's conformance corpus (fixtures/cases/links.json and real-links.json): the
// page shows what the TypeScript engine computes, the daemon and the assistant what this one
// does, and the corpus keeps the two the same.
//
// The data is read from a directory of the package's data/dist files, each either plain or
// gzip-compressed (name.json.gz) - the addon ships them compressed and serves them to the page
// as they are. A file is read once, when first needed, and only what this package uses is kept.
package hdc

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"strings"
	"sync"
)

// Localized is a text in several languages ("de", "en", "tr").
type Localized map[string]string

// Pick answers the text in lang, else English, else German; "" when none has one.
func (l Localized) Pick(lang string) string {
	for _, k := range []string{lang, "en", "de"} {
		if s := l[k]; s != "" {
			return s
		}
	}
	return ""
}

// Constraint is what a profile asks of one parameter: a fixed value, one of a list, or a range.
type Constraint struct {
	Kind    string `json:"kind"`
	Value   any    `json:"value"`
	Values  []any  `json:"values"`
	Default any    `json:"default"`
	Min     float64
	Max     float64
}

// UnmarshalJSON reads min and max of a range (absent elsewhere).
func (c *Constraint) UnmarshalJSON(b []byte) error {
	type plain Constraint
	var p struct {
		plain
		Min *float64 `json:"min"`
		Max *float64 `json:"max"`
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*c = Constraint(p.plain)
	if p.Min != nil {
		c.Min = *p.Min
	}
	if p.Max != nil {
		c.Max = *p.Max
	}
	return nil
}

// Control is one control of the WebUI's easy-mode form of a profile: a duration (time), a
// parameter (param) or a choice of value subsets (subset).
type Control struct {
	Kind       string    `json:"kind"`
	Prefix     string    `json:"prefix"`
	Param      string    `json:"param"`
	Also       []string  `json:"also"`
	Label      Localized `json:"label"`
	Requires   []string  `json:"requires"`
	ExpertOnly bool      `json:"expertOnly"`
}

// Profile is one easy-mode profile of a receiver type for one sender type; id 0 is "expert".
type Profile struct {
	ID          int                   `json:"id"`
	Key         string                `json:"key"`
	Name        Localized             `json:"name"`
	Description Localized             `json:"description"`
	Params      map[string]Constraint `json:"params"`
	Controls    []Control             `json:"controls"`
	// Legacy are values an older WebUI wrote (withLegacyValues); set by profilesFor.
	Legacy map[string][]any `json:"-"`
}

// overrides is the package's hand-made overlay (overrides.json), the parts the summary reads.
type overrides struct {
	Parameters map[string]struct {
		LabelKey   string    `json:"labelKey"`
		Label      Localized `json:"label"`
		ExpertOnly *bool     `json:"expertOnly"`
	} `json:"parameters"`
	Master map[string]struct {
		ExpertOnly []string `json:"expertOnly"`
	} `json:"master"`
	Links map[string]struct {
		HiddenProfiles []string `json:"hiddenProfiles"`
		Summary        []string `json:"summary"`
	} `json:"links"`
	Texts struct {
		CustomSetting Localized `json:"customSetting"`
	} `json:"texts"`
}

// translations are the string tables of one language, the parts the summary reads.
type translations struct {
	Parameters map[string]string `json:"parameters"`
	UILabels   map[string]string `json:"uiLabels"`
}

// Data reads the package's data files from a directory (an fs.FS of data/dist).
type Data struct {
	FS fs.FS

	mu        sync.Mutex
	aliases   map[string]string
	over      *overrides
	tables    map[string]*translations
	receivers map[string]map[string][]Profile // receiver folder -> sender file -> profiles
	// ruleControls are the MASTER forms' rule controls by channel type, rulePresets the rule
	// option sets (RuleFields)
	ruleControls map[string][]metaControl
	rulePresets  map[string]preset
}

// ErrNoData says a data file is not there.
var ErrNoData = errors.New("hdc: data file missing")

// read reads one file, name or name.gz, into v.
func (d *Data) read(name string, v any) error {
	if d == nil || d.FS == nil {
		return ErrNoData
	}
	b, err := fs.ReadFile(d.FS, name)
	if err != nil {
		gz, gerr := fs.ReadFile(d.FS, name+".gz")
		if gerr != nil {
			return ErrNoData
		}
		r, err := gzip.NewReader(bytes.NewReader(gz))
		if err != nil {
			return err
		}
		if b, err = io.ReadAll(r); err != nil {
			return err
		}
	}
	return json.Unmarshal(b, v)
}

func (d *Data) aliasTable() map[string]string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.aliases == nil {
		d.aliases = map[string]string{}
		_ = d.read("receiver-type-aliases.json", &d.aliases)
	}
	return d.aliases
}

func (d *Data) overrides() *overrides {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.over == nil {
		d.over = &overrides{}
		_ = d.read("overrides.json", d.over)
	}
	return d.over
}

// table answers one language's tables, without the parts nothing here reads; nil when missing.
func (d *Data) table(lang string) *translations {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.tables == nil {
		d.tables = map[string]*translations{}
	}
	if t, ok := d.tables[lang]; ok {
		return t
	}
	var t *translations
	var full translations
	if lang != "" && d.read("translations/"+lang+".json", &full) == nil {
		t = &translations{Parameters: full.Parameters, UILabels: map[string]string{}}
		for k, v := range full.UILabels {
			if uiLabelsKept[k] || strings.HasPrefix(k, "stringtablelogic") {
				t.UILabels[k] = v
			}
		}
	}
	d.tables[lang] = t
	return t
}

// uiLabelsKept are the WebUI label keys the summary may ask for, besides the rules' texts
// (stringtablelogic...); all others are dropped at load.
var uiLabelsKept = map[string]bool{"lblUiModeExpert": true, "lbluimodeexpert": true}

// senderProfiles answers the profiles of a receiver folder (no aliases followed) for a sender file.
func (d *Data) senderProfiles(receiver, sender string) []Profile {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.receivers == nil {
		d.receivers = map[string]map[string][]Profile{}
	}
	senders, ok := d.receivers[receiver]
	if !ok {
		var file struct {
			Senders map[string][]Profile `json:"senders"`
		}
		if receiver != "" && d.read("profiles/"+receiver+".json", &file) == nil {
			senders = file.Senders
		}
		d.receivers[receiver] = senders
	}
	return senders[sender]
}
