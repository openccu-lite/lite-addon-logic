// Package devdb is the system's own device catalogue, read from the system: the WebUI's
// /config/devdescr/DEVDB.tcl names per device type its pictures (DEV_PATHS: 50 and 250 pixels,
// served by the system's web server under /config/img/devices/) and its description key
// (DEV_DESCRIPTION), and the WebUI's language files /webui/js/lang/<lang>/
// translate.lang.deviceDescription.js turn that key into the "Bezeichnung" a user knows from the
// CCU ("Funk-Tür-/ Fensterkontakt"). openccu-lite ships both with the image; nothing of them is
// copied into the addon (decisions D-4, D-6): what the system has is what the page shows.
//
// The files are Tcl and JavaScript of a fixed shape; the parsers here read that shape and nothing
// more. A type the catalogue does not know has no picture and no description - the page draws a
// neutral one.
package devdb

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Paths of the files on the system's web server.
const (
	DEVDBPath = "/config/devdescr/DEVDB.tcl"
	// LangPath is the language file of a language (%s: de or en).
	LangPath = "/webui/js/lang/%s/translate.lang.deviceDescription.js"
	// ImagePrefix is where the pictures are; DEV_PATHS' paths begin with it.
	ImagePrefix = "/config/img/devices/"
)

// Languages are the languages the page has.
var Languages = []string{"de", "en"}

// Entry is what the catalogue knows of a type.
type Entry struct {
	// Thumb and Picture are the 50 and 250 pixel pictures, relative to ImagePrefix
	// ("50/112_hmip-wrc2_thumb.png"); "" when the catalogue names none.
	Thumb   string
	Picture string
	// Description is the type's description per language ("" when unknown).
	Description map[string]string
}

// Data is one reading of the catalogue.
type Data struct {
	Paths        map[string][2]string // type -> 50, 250 (relative to ImagePrefix)
	Descriptions map[string]string    // type -> the language files' key
	Texts        map[string]map[string]string
}

// Lookup answers a type's entry; ok is false for a type the catalogue does not have. A type
// is looked up as written and then case-insensitively (the WebUI's own catalogue has HMIP-WRC2
// beside HmIP-WRC2).
func (d *Data) Lookup(typ string) (Entry, bool) {
	if d == nil {
		return Entry{}, false
	}
	key, ok := d.find(typ)
	if !ok {
		return Entry{}, false
	}
	e := Entry{Description: map[string]string{}}
	if p, ok := d.Paths[key]; ok {
		e.Thumb, e.Picture = p[0], p[1]
	}
	if k, ok := d.Descriptions[key]; ok {
		for lang, texts := range d.Texts {
			if s := texts[k]; s != "" {
				e.Description[lang] = s
			}
		}
	}
	return e, true
}

func (d *Data) find(typ string) (string, bool) {
	if _, ok := d.Paths[typ]; ok {
		return typ, true
	}
	if _, ok := d.Descriptions[typ]; ok {
		return typ, true
	}
	for k := range d.Paths {
		if strings.EqualFold(k, typ) {
			return k, true
		}
	}
	for k := range d.Descriptions {
		if strings.EqualFold(k, typ) {
			return k, true
		}
	}
	return "", false
}

// ParseDEVDB reads DEV_PATHS and DEV_DESCRIPTION of a DEVDB.tcl.
func ParseDEVDB(src string) (*Data, error) {
	d := &Data{Paths: map[string][2]string{}, Descriptions: map[string]string{}, Texts: map[string]map[string]string{}}
	paths, ok := tclArray(src, "DEV_PATHS")
	if !ok {
		return nil, fmt.Errorf("devdb: no DEV_PATHS")
	}
	for i := 0; i+1 < len(paths); i += 2 {
		var p [2]string
		for _, size := range tclList(paths[i+1]) {
			parts := tclList(size)
			if len(parts) != 2 || !strings.HasPrefix(parts[1], ImagePrefix) {
				continue
			}
			rel := strings.TrimPrefix(parts[1], ImagePrefix)
			switch parts[0] {
			case "50":
				p[0] = rel
			case "250":
				p[1] = rel
			}
		}
		d.Paths[paths[i]] = p
	}
	if descs, ok := tclArray(src, "DEV_DESCRIPTION"); ok {
		for i := 0; i+1 < len(descs); i += 2 {
			d.Descriptions[descs[i]] = descs[i+1]
		}
	}
	return d, nil
}

// tclArray answers the list of `array set <name> {…}`.
func tclArray(src, name string) ([]string, bool) {
	re := regexp.MustCompile(`(?m)^\s*array\s+set\s+` + regexp.QuoteMeta(name) + `\s+\{`)
	loc := re.FindStringIndex(src)
	if loc == nil {
		return nil, false
	}
	body, ok := braced(src[loc[1]-1:])
	if !ok {
		return nil, false
	}
	return tclList(body), true
}

// braced answers the content of the brace group s begins with.
func braced(s string) (string, bool) {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return s[1:i], true
			}
		}
	}
	return "", false
}

// tclList splits a Tcl list into its elements: words, {brace groups} (without the braces) and
// "quoted words" (without the quotes).
func tclList(s string) []string {
	var out []string
	i := 0
	for i < len(s) {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
			i++
		}
		if i >= len(s) {
			break
		}
		switch s[i] {
		case '{':
			body, ok := braced(s[i:])
			if !ok {
				return append(out, s[i+1:])
			}
			out = append(out, body)
			i += len(body) + 2
		case '"':
			j := i + 1
			for j < len(s) && s[j] != '"' {
				if s[j] == '\\' {
					j++
				}
				j++
			}
			if j > len(s) {
				j = len(s)
			}
			out = append(out, s[i+1:j])
			i = j + 1
		default:
			j := i
			for j < len(s) && s[j] != ' ' && s[j] != '\t' && s[j] != '\n' && s[j] != '\r' {
				j++
			}
			out = append(out, s[i:j])
			i = j
		}
	}
	return out
}

var langEntry = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"\s*:\s*"((?:[^"\\]|\\.)*)"`)

// ParseLang reads a WebUI language file: "key" : "text" pairs, the texts in the WebUI's escape
// (%FC is ü, as JavaScript's unescape reads it).
func ParseLang(src string) map[string]string {
	out := map[string]string{}
	for _, m := range langEntry.FindAllStringSubmatch(src, -1) {
		out[m[1]] = unescape(m[2])
	}
	return out
}

// unescape reads %XX as a Latin-1 character and %uXXXX as a UTF-16 unit, as JavaScript's
// unescape does, and the string escapes \" and \\.
func unescape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '%' && i+5 < len(s) && s[i+1] == 'u':
			if n, err := strconv.ParseUint(s[i+2:i+6], 16, 16); err == nil {
				b.WriteRune(rune(n))
				i += 5
				continue
			}
		case c == '%' && i+2 < len(s):
			if n, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
				b.WriteRune(rune(n))
				i += 2
				continue
			}
		case c == '\\' && i+1 < len(s):
			i++
			b.WriteByte(s[i])
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// Catalog reads the catalogue from the system and keeps it: read on first use, again after
// TTL, and again (at most every Retry) when a type is asked that it does not know - a firmware
// update of the system may have brought it. A failed read keeps what it had.
type Catalog struct {
	// Base is the URL of the system's web server (http://127.0.0.1), which serves the WebUI's files.
	Base string
	// Client is the HTTP client; a 10 s one by default.
	Client *http.Client
	// TTL is how long a reading is kept; 6 h by default. Retry bounds the reads for unknown
	// types; 10 min by default.
	TTL, Retry time.Duration
	// Now is the clock (tests).
	Now func() time.Time

	mu      sync.Mutex
	data    *Data
	readAt  time.Time
	triedAt time.Time
	err     error
}

func (c *Catalog) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// Data answers the current reading, reading it first when it is due. types are the types the
// caller is about to look up: one the reading does not know makes a read due (bounded by Retry).
func (c *Catalog) Data(ctx context.Context, types ...string) *Data {
	c.mu.Lock()
	defer c.mu.Unlock()
	ttl, retry := c.TTL, c.Retry
	if ttl == 0 {
		ttl = 6 * time.Hour
	}
	if retry == 0 {
		retry = 10 * time.Minute
	}
	now := c.now()
	due := c.data == nil || now.Sub(c.readAt) >= ttl
	if !due {
		for _, t := range types {
			if _, ok := c.data.find(t); !ok {
				due = true
				break
			}
		}
	}
	if due && (c.triedAt.IsZero() || now.Sub(c.triedAt) >= retry) {
		c.triedAt = now
		d, err := c.read(ctx)
		c.err = err
		if err == nil {
			c.data, c.readAt = d, now
		}
	}
	return c.data
}

// Err answers why the last read failed (nil when it did not).
func (c *Catalog) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

func (c *Catalog) read(ctx context.Context) (*Data, error) {
	src, err := c.get(ctx, DEVDBPath)
	if err != nil {
		return nil, err
	}
	d, err := ParseDEVDB(src)
	if err != nil {
		return nil, err
	}
	for _, lang := range Languages {
		// a missing language file costs the descriptions of that language, not the pictures
		if s, err := c.get(ctx, fmt.Sprintf(LangPath, lang)); err == nil {
			d.Texts[lang] = ParseLang(s)
		}
	}
	return d, nil
}

func (c *Catalog) client() *http.Client {
	if c.Client != nil {
		return c.Client
	}
	return &http.Client{Timeout: 10 * time.Second}
}

func (c *Catalog) get(ctx context.Context, path string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.Base, "/")+path, nil)
	if err != nil {
		return "", err
	}
	res, err := c.client().Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("devdb: %s: %s", path, res.Status)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	return string(b), err
}

// imageName is what a picture's path may look like: a size directory and a plain file name.
var imageName = regexp.MustCompile(`^(50|250)/[A-Za-z0-9][A-Za-z0-9_.+-]*\.(png|jpg|jpeg|gif)$`)

// ValidImage says whether rel is a picture path the proxy may ask the system for.
func ValidImage(rel string) bool {
	return imageName.MatchString(rel) && !strings.Contains(rel, "..")
}

// Image fetches a picture from the system (rel as Entry.Thumb), for the page: the page asks the
// addon, so it works wherever the addon's page is served. The answer's body is the caller's to
// close.
func (c *Catalog) Image(ctx context.Context, rel string) (*http.Response, error) {
	if !ValidImage(rel) {
		return nil, fmt.Errorf("devdb: not a picture: %q", rel)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.Base, "/")+ImagePrefix+rel, nil)
	if err != nil {
		return nil, err
	}
	return c.client().Do(req)
}
