package devdb

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const devdbSrc = `#!/bin/tclsh
set DEV_LIST {HmIP-BBL HMIP-WRC2}
array set DEV_DESCRIPTION {HmIP-BBL HmIP-BBL HMIP-WRC2 HmIP-WRC2 {ZEL STG RM FWT} ZEL_STG_RM_FWT "Q x" QX}
array set DEV_PATHS       {HmIP-BBL {{50 /config/img/devices/50/4_hmip-bbl_thumb.png} {250 /config/img/devices/250/4_hmip-bbl.png}} HMIP-WRC2 {{50 /config/img/devices/50/6_hmip-wrc2_thumb.png} {250 /elsewhere/x.png} {75 /config/img/devices/75/x.png}} {ZEL STG RM FWT} {{50 /config/img/devices/50/z_thumb.png}} Esc\{ {}}
array set DEV_HIGHLIGHT   {HMIP-WRC2 {{"2" 4 0.540 0.366 0.04 0.044}}}
`

const langDE = `jQuery.extend(true,langJSON, {
  "de" : {
    "HmIP-BBL": "Jalousieaktor f%FCr Markenschalter",
    "HmIP-WRC2": "Wandtaster \"2-fach\" %u20AC",
    "ZEL_STG_RM_FWT": "Zeitsteuerung",
    "The END": ""
  }
});`

func TestParse(t *testing.T) {
	d, err := ParseDEVDB(devdbSrc)
	if err != nil {
		t.Fatal(err)
	}
	d.Texts["de"] = ParseLang(langDE)
	e, ok := d.Lookup("HmIP-BBL")
	if !ok || e.Thumb != "50/4_hmip-bbl_thumb.png" || e.Picture != "250/4_hmip-bbl.png" || e.Description["de"] != "Jalousieaktor für Markenschalter" {
		t.Fatalf("%+v", e)
	}
	// case-insensitive; a path outside the pictures and a size the page has not are left out
	e, ok = d.Lookup("HmIP-WRC2")
	if !ok || e.Thumb != "50/6_hmip-wrc2_thumb.png" || e.Picture != "" || e.Description["de"] != `Wandtaster "2-fach" €` {
		t.Fatalf("%+v", e)
	}
	// a type with spaces, in braces
	if e, ok := d.Lookup("ZEL STG RM FWT"); !ok || e.Thumb != "50/z_thumb.png" || e.Description["de"] != "Zeitsteuerung" {
		t.Fatalf("%+v", e)
	}
	// a type only DEV_DESCRIPTION has; one case-insensitively only there
	if e, ok := d.Lookup("q x"); !ok || e.Thumb != "" {
		t.Fatalf("%+v %v", e, ok)
	}
	if _, ok := d.Lookup("NOPE"); ok {
		t.Fatal("an unknown type")
	}
	var none *Data
	if _, ok := none.Lookup("x"); ok {
		t.Fatal("no data")
	}
	if _, err := ParseDEVDB("set X {}"); err == nil {
		t.Fatal("no DEV_PATHS")
	}
	if _, err := ParseDEVDB("array set DEV_PATHS {a {b}"); err == nil {
		t.Fatal("an open brace")
	}
	// no DEV_DESCRIPTION: pictures only
	if d, err := ParseDEVDB("array set DEV_PATHS {A {{50 /config/img/devices/50/a.png}}}"); err != nil || len(d.Descriptions) != 0 {
		t.Fatal(err)
	}
}

func TestTclList(t *testing.T) {
	got := tclList(`a {b {c}} "d e" {open`)
	if strings.Join(got, "|") != "a|b {c}|d e|open" {
		t.Fatalf("%q", got)
	}
	if got := tclList(`"unterminated`); len(got) != 1 || got[0] != "unterminated" {
		t.Fatalf("%q", got)
	}
	if got := tclList(`"a\"b" c`); len(got) != 2 {
		t.Fatalf("%q", got)
	}
	if unescape("%zz%u12") != "%zz%u12" || unescape(`a\\b`) != `a\b` {
		t.Fatal(unescape("%zz%u12"))
	}
}

func TestValidImage(t *testing.T) {
	for rel, ok := range map[string]bool{
		"50/a_thumb.png": true, "250/b.jpg": true, "250/coupling/x.png": false, "75/a.png": false,
		"50/../x.png": false, "50/a..png": false, "50/.a.png": false, "50/a.svg": false,
	} {
		if ValidImage(rel) != ok {
			t.Errorf("%s", rel)
		}
	}
}

func TestCatalog(t *testing.T) {
	var reads, langMissing atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case DEVDBPath:
			reads.Add(1)
			_, _ = io.WriteString(w, devdbSrc)
		case "/webui/js/lang/de/translate.lang.deviceDescription.js":
			_, _ = io.WriteString(w, langDE)
		case "/config/img/devices/50/4_hmip-bbl_thumb.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = io.WriteString(w, "png")
		default:
			langMissing.Add(1)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	now := time.Unix(1000, 0)
	c := &Catalog{Base: srv.URL + "/", Now: func() time.Time { return now }}
	ctx := context.Background()
	d := c.Data(ctx, "HmIP-BBL")
	if d == nil || reads.Load() != 1 || c.Err() != nil {
		t.Fatalf("first read: %v", c.Err())
	}
	if e, _ := d.Lookup("HmIP-BBL"); e.Description["de"] == "" || e.Description["en"] != "" {
		t.Fatalf("the descriptions: %v", e.Description)
	}
	// known types: no read; an unknown one: a read, but not more often than Retry
	c.Data(ctx, "HmIP-BBL")
	c.Data(ctx, "NEW-TYPE")
	if reads.Load() != 1 {
		t.Fatalf("within Retry: %d reads", reads.Load())
	}
	now = now.Add(11 * time.Minute)
	c.Data(ctx, "NEW-TYPE")
	if reads.Load() != 2 {
		t.Fatalf("after Retry: %d", reads.Load())
	}
	// after the TTL a read is due anyway
	now = now.Add(7 * time.Hour)
	c.Data(ctx)
	if reads.Load() != 3 {
		t.Fatalf("after the TTL: %d", reads.Load())
	}
	// a picture
	res, err := c.Image(ctx, "50/4_hmip-bbl_thumb.png")
	if err != nil || res.StatusCode != 200 {
		t.Fatal(err)
	}
	res.Body.Close()
	if _, err := c.Image(ctx, "../etc/passwd"); err == nil {
		t.Fatal("not a picture")
	}

	// a system that does not answer keeps what was read
	srv.Close()
	now = now.Add(7 * time.Hour)
	if c.Data(ctx) != d && c.Data(ctx) == nil {
		t.Fatal("lost the reading")
	}
	if c.Err() == nil {
		t.Fatal("no error")
	}
	if _, err := c.Image(ctx, "50/x.png"); err == nil {
		t.Fatal("a picture of a system that is gone")
	}
	// never read: nil
	bad := &Catalog{Base: srv.URL}
	if bad.Data(ctx) != nil || bad.Err() == nil {
		t.Fatal("never read")
	}
	if _, err := (&Catalog{Base: "http://\x00"}).get(ctx, "/"); err == nil {
		t.Fatal("a bad URL")
	}
	if _, err := (&Catalog{Base: "http://\x00"}).Image(ctx, "50/a.png"); err == nil {
		t.Fatal("a bad URL")
	}
}

func TestCatalogStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == DEVDBPath {
			_, _ = io.WriteString(w, "nothing")
			return
		}
		w.WriteHeader(500)
	}))
	defer srv.Close()
	if (&Catalog{Base: srv.URL}).Data(context.Background()) != nil {
		t.Fatal("a file without DEV_PATHS")
	}
	if _, err := (&Catalog{Base: srv.URL}).get(context.Background(), "/x"); err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatal(err)
	}
}
