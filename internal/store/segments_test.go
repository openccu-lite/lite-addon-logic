package store

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func joined(lines [][]byte) string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = string(l)
	}
	return strings.Join(out, ",")
}

func one(v ...any) [][]byte {
	var out [][]byte
	for _, x := range v {
		out = append(out, []byte(fmt.Sprint(x)))
	}
	return out
}

func TestSegments(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "trace")
	s := &Segments{Path: path, Max: 3}
	if lines, err := s.Load(); err != nil || lines != nil {
		t.Fatalf("no files yet: %q, %v", lines, err)
	}
	if err := s.Append(nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".0.gz"); err == nil {
		t.Error("nothing appended made a file")
	}
	reload := func() string {
		t.Helper()
		s = &Segments{Path: path, Max: 3}
		lines, err := s.Load()
		if err != nil {
			t.Fatal(err)
		}
		return joined(lines)
	}
	// every line is written once: the bytes are the members', nothing is written anew
	var sizes int64
	for i := 1; i <= 7; i++ {
		before := s.Written()
		if err := s.Append(one(i)); err != nil {
			t.Fatal(err)
		}
		sizes += s.Written() - before
		if got, want := reload(), map[int]string{1: "1", 2: "1,2", 3: "1,2,3", 4: "2,3,4", 5: "3,4,5", 6: "4,5,6", 7: "5,6,7"}[i]; got != want {
			t.Fatalf("after %d: %q, want %q", i, got, want)
		}
	}
	st0, _ := os.Stat(path + ".0.gz")
	st1, _ := os.Stat(path + ".1.gz")
	if st0.Size()+st1.Size() > sizes {
		t.Errorf("the files have %d bytes, %d were written", st0.Size()+st1.Size(), sizes)
	}
	// more than Max at once: only the newest Max, in the other file
	if err := s.Append(one("a", "b", "c", "d", "e")); err != nil {
		t.Fatal(err)
	}
	if got := reload(); got != "c,d,e" {
		t.Errorf("five at once: %q", got)
	}
	// a member a power cut ended is left out and cut off: the next one follows the whole ones
	if err := s.Append(one("f")); err != nil {
		t.Fatal(err)
	}
	cur := s.Current()
	whole, _ := os.Stat(cur)
	f, err := os.OpenFile(cur, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	m := member(one("g"), s.turn)
	_, _ = f.Write(m[:len(m)-3])
	f.Close()
	if got := reload(); got != "d,e,f" {
		t.Errorf("after a torn member: %q", got)
	}
	if st, _ := os.Stat(cur); st.Size() != whole.Size() {
		t.Errorf("the torn member is still there: %d bytes, %d whole", st.Size(), whole.Size())
	}
	if err := s.Append(one("h")); err != nil {
		t.Fatal(err)
	}
	if got := reload(); got != "e,f,h" {
		t.Errorf("appended after the cut: %q", got)
	}
	// what is no member at all (zeros a cut left) goes too
	if err := os.WriteFile(path+".0.gz", make([]byte, 100), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".1.gz", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := reload(); got != "" {
		t.Errorf("zeros: %q", got)
	}
	if st, _ := os.Stat(path + ".0.gz"); st.Size() != 0 {
		t.Errorf("zeros kept: %d", st.Size())
	}
	if err := s.Append(one("i")); err != nil {
		t.Fatal(err)
	}
	if got := reload(); got != "i" {
		t.Errorf("after the zeros: %q", got)
	}
	// a member without a line end at its end was not written by this: its rest is not a line
	if err := os.WriteFile(path+".1.gz", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_, _ = zw.Write([]byte("j\nk"))
	_ = zw.Close()
	if err := os.WriteFile(path+".0.gz", buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := reload(); got != "j" {
		t.Errorf("a member without a line end: %q", got)
	}
}

func TestSegmentsFailures(t *testing.T) {
	dir := t.TempDir()
	// what cannot be read or written says so
	if err := os.Mkdir(filepath.Join(dir, "x.0.gz"), 0o755); err != nil {
		t.Fatal(err)
	}
	bad := &Segments{Path: filepath.Join(dir, "x"), Max: 3}
	if _, err := bad.Load(); err == nil {
		t.Error("a directory was read")
	}
	if err := bad.Append(one(1)); err == nil {
		t.Error("a directory was written")
	}
	gone := &Segments{Path: filepath.Join(dir, "none", "trace"), Max: 1}
	if err := gone.Append(one(1)); err == nil || !strings.Contains(err.Error(), "none") {
		t.Errorf("no folder: %v", err)
	}
	full := &Segments{Path: filepath.Join(dir, "none", "trace"), Max: 1}
	full.n[0] = 1
	if err := full.Append(one(2)); err == nil {
		t.Error("the other file was written without a folder")
	}
	// a file that cannot be cut back
	ro := filepath.Join(dir, "ro")
	if err := os.Mkdir(ro, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ro, "t.0.gz"), []byte("junk"), 0o400); err != nil {
		t.Fatal(err)
	}
	if os.Getuid() != 0 {
		r := &Segments{Path: filepath.Join(ro, "t"), Max: 1}
		if _, err := r.Load(); err == nil {
			t.Error("a file that cannot be cut back was loaded")
		}
	}
}

func TestReadLines(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "trace.jsonl")
	if l, err := ReadLines(p, 3); err != nil || l != nil {
		t.Fatalf("no file: %q, %v", l, err)
	}
	for text, want := range map[string]string{"": "", "a": "", "a\n": "a", "a\nb\nc\nd\ne": "b,c,d", "a\nb\nc\nd\n": "b,c,d"} {
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		l, err := ReadLines(p, 3)
		if err != nil || joined(l) != want {
			t.Errorf("%q: %q, %v", text, joined(l), err)
		}
	}
	if _, err := ReadLines(dir, 3); err == nil {
		t.Error("a directory was read")
	}
}
