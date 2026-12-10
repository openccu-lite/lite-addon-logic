package store

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func deltaRecords(t *testing.T, d *Delta, gen string) []string {
	t.Helper()
	recs, _, err := d.Load(gen)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(recs))
	for i, r := range recs {
		out[i] = string(r)
	}
	return out
}

// Records are appended for a generation and read back in order; another generation's are not
// this one's; a new file's own name is synced; a rotation makes the file the one before.
func TestDeltaAppendLoadRotate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json.delta")
	d := &Delta{Path: path}
	if got := deltaRecords(t, d, "g1"); len(got) != 0 || d.Size() != 0 {
		t.Fatalf("no file: %v, %d", got, d.Size())
	}
	for _, r := range []string{`{"a":1}`, `{"b":"two words"}`} {
		if n, err := d.Append("g1", []byte(r)); err != nil || n != len(r)+len("g1 00000000 \n") {
			t.Fatalf("append: %d %v", n, err)
		}
	}
	if _, err := d.Append("g2", []byte(`{"c":3}`)); err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(path)
	if st.Size() != d.Size() || st.Mode().Perm() != 0o600 {
		t.Errorf("the file has %d bytes (%v), the delta says %d", st.Size(), st.Mode(), d.Size())
	}
	// a reader that starts anew
	d2 := &Delta{Path: path}
	if got := deltaRecords(t, d2, "g1"); strings.Join(got, "|") != `{"a":1}|{"b":"two words"}` {
		t.Errorf("g1: %v", got)
	}
	if got := deltaRecords(t, d2, "g2"); strings.Join(got, "|") != `{"c":3}` {
		t.Errorf("g2: %v", got)
	}
	if got := deltaRecords(t, d2, "g3"); len(got) != 0 || d2.Size() != st.Size() {
		t.Errorf("g3: %v, size %d", got, d2.Size())
	}
	// an append without a Load before it looks first
	d3 := &Delta{Path: path}
	if _, err := d3.Append("g2", []byte(`{"d":4}`)); err != nil {
		t.Fatal(err)
	}
	if got := deltaRecords(t, d3, "g2"); strings.Join(got, "|") != `{"c":3}|{"d":4}` {
		t.Errorf("g2 after the append: %v", got)
	}
	// what is no record of a generation is refused, and nothing is written
	before := d3.Size()
	for _, c := range [][2]string{{"", "{}"}, {"a b", "{}"}, {"g", "{\n}"}, {"g\n", "{}"}} {
		if n, err := d3.Append(c[0], []byte(c[1])); err == nil || n != 0 {
			t.Errorf("append %q %q: %d %v", c[0], c[1], n, err)
		}
	}
	if st, _ := os.Stat(path); st.Size() != before {
		t.Errorf("a refused record was written")
	}
	// the rotation: the file is the one before, and a new one starts empty
	if err := d3.Rotate(); err != nil || d3.Size() != 0 {
		t.Fatalf("rotate: %v, %d", err, d3.Size())
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("the file is still there after the rotation")
	}
	if recs, whole, size, err := ReadDelta(path+".1", "g2"); err != nil || len(recs) != 2 || whole != size || size != before {
		t.Errorf("the one before: %d records, %d of %d, %v", len(recs), whole, size, err)
	}
	if _, err := d3.Append("g4", []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	if err := d3.Rotate(); err != nil {
		t.Fatal(err)
	}
	if recs, _, _, _ := ReadDelta(path+".1", "g4"); len(recs) != 1 {
		t.Errorf("the second rotation: %d records", len(recs))
	}
	// without a file the one before belongs to no state any more
	if err := d3.Rotate(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".1"); err == nil {
		t.Error("the one before is left although nothing was appended to its state's successor")
	}
	if err := d3.Rotate(); err != nil {
		t.Errorf("a rotation with nothing there: %v", err)
	}
}

// A power cut during an append leaves a line that is not whole: it is not read and goes, what
// was written before it stays, and the next record follows the last whole one.
func TestDeltaTornTail(t *testing.T) {
	whole := func(t *testing.T) (string, []byte) {
		path := filepath.Join(t.TempDir(), "s.delta")
		d := &Delta{Path: path}
		for _, r := range []string{`{"n":1}`, `{"n":2}`, `{"n":3}`} {
			if _, err := d.Append("g", []byte(r)); err != nil {
				t.Fatal(err)
			}
		}
		b, _ := os.ReadFile(path)
		return path, b
	}
	_, b := whole(t)
	lines := bytes.SplitAfter(b, []byte("\n"))
	two := len(lines[0]) + len(lines[1])
	cases := map[string]func(b []byte) []byte{
		"cut in the record":       func(b []byte) []byte { return b[:len(b)-4] },
		"cut before the line end": func(b []byte) []byte { return b[:len(b)-1] },
		"cut in the checksum":     func(b []byte) []byte { return b[:two+5] },
		"cut in the generation":   func(b []byte) []byte { return b[:two+1] },
		"a flipped bit": func(b []byte) []byte {
			c := append([]byte{}, b...)
			c[len(c)-3] ^= 1
			return c
		},
		"zeroes where the line was": func(b []byte) []byte {
			c := append([]byte{}, b[:two]...)
			return append(c, make([]byte, len(b)-two)...)
		},
		"a line that is none": func(b []byte) []byte { return append(append([]byte{}, b[:two]...), "nonsense\n"...) },
		"no checksum":         func(b []byte) []byte { return append(append([]byte{}, b[:two]...), "g zzzzzzzz {}\n"...) },
	}
	for name, damage := range cases {
		t.Run(name, func(t *testing.T) {
			path, b := whole(t)
			damaged := damage(b)
			if err := os.WriteFile(path, damaged, 0o600); err != nil {
				t.Fatal(err)
			}
			d := &Delta{Path: path}
			recs, dropped, err := d.Load("g")
			if err != nil || len(recs) != 2 || string(recs[1]) != `{"n":2}` {
				t.Fatalf("%d records, %v", len(recs), err)
			}
			if dropped != int64(len(damaged)-two) || d.Size() != int64(two) {
				t.Errorf("dropped %d, size %d; the two whole lines have %d of %d bytes", dropped, d.Size(), two, len(damaged))
			}
			if st, _ := os.Stat(path); st.Size() != int64(two) {
				t.Errorf("the file has %d bytes after the load", st.Size())
			}
			if _, err := d.Append("g", []byte(`{"n":4}`)); err != nil {
				t.Fatal(err)
			}
			if got := deltaRecords(t, &Delta{Path: path}, "g"); strings.Join(got, "") != `{"n":1}{"n":2}{"n":4}` {
				t.Errorf("after the next append: %v", got)
			}
		})
	}
	// a damaged line in the middle ends the reading there: what follows is not taken
	path, b := whole(t)
	c := append([]byte{}, b...)
	c[len(lines[0])+len(lines[1])-3] ^= 1
	_ = os.WriteFile(path, c, 0o600)
	if recs, whole, size, err := ReadDelta(path, "g"); err != nil || len(recs) != 1 || whole != int64(len(lines[0])) || size != int64(len(b)) {
		t.Errorf("damaged in the middle: %d records, %d of %d, %v", len(recs), whole, size, err)
	}
}

// What cannot be read or written is said, and a failed append leaves the file as it was.
func TestDeltaErrors(t *testing.T) {
	dir := t.TempDir()
	// a folder where the file should be
	path := filepath.Join(dir, "is-a-folder")
	_ = os.Mkdir(path, 0o755)
	d := &Delta{Path: path}
	if _, _, err := d.Load("g"); err == nil {
		t.Error("a folder was read")
	}
	if _, err := d.Append("g", []byte("{}")); err == nil {
		t.Error("a folder was appended to")
	}
	if _, _, _, err := ReadDelta(path, "g"); err == nil {
		t.Error("ReadDelta read a folder")
	}
	// no folder to write into
	d = &Delta{Path: filepath.Join(dir, "nowhere", "s.delta")}
	if _, err := d.Append("g", []byte("{}")); err == nil {
		t.Error("appended into a folder that is not there")
	}
	if err := SyncDir(filepath.Join(dir, "nowhere")); err == nil {
		t.Error("synced a folder that is not there")
	}
	if os.Getuid() == 0 {
		return
	}
	// a file that cannot be shortened or written
	ro := filepath.Join(dir, "ro")
	_ = os.Mkdir(ro, 0o755)
	path = filepath.Join(ro, "s.delta")
	d = &Delta{Path: path}
	if _, err := d.Append("g", []byte("{}")); err != nil {
		t.Fatal(err)
	}
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	_, _ = f.WriteString("torn")
	_ = f.Close()
	_ = os.Chmod(path, 0o400)
	if _, _, err := (&Delta{Path: path}).Load("g"); err == nil {
		t.Error("a file that cannot be shortened was loaded without a word")
	}
	size := d.Size()
	if n, err := d.Append("g", []byte("{}")); err == nil || n != 0 || d.Size() != size {
		t.Errorf("a file that cannot be written: %d %v, size %d", n, err, d.Size())
	}
	_ = os.Chmod(path, 0o600)
	// the folder's entries cannot be changed: no rotation
	_ = os.Chmod(ro, 0o500)
	defer os.Chmod(ro, 0o755)
	if err := d.Rotate(); err == nil {
		t.Error("rotated in a folder that cannot be written")
	}
}

func TestPack(t *testing.T) {
	small := []byte(`{"variables":{"a":1}}`)
	if got := Pack(small); !bytes.Equal(got, small) {
		t.Errorf("a small record was packed: %q", got)
	}
	big := []byte(`{"variables":{` + strings.Repeat(`"soak-in-n-000":{"value":12,"time":"2026-12-10T15:06:00.460030002+01:00"},`, 50) + `"x":1}}`)
	p := Pack(big)
	if p[0] != 'z' || len(p) > len(big)/4 || bytes.ContainsAny(p, "\n ") {
		t.Errorf("packed %d bytes into %d: %q", len(big), len(p), p[:20])
	}
	if back, err := Unpack(p); err != nil || !bytes.Equal(back, big) {
		t.Errorf("unpacked: %v", err)
	}
	if back, err := Unpack(small); err != nil || !bytes.Equal(back, small) {
		t.Errorf("a record that was not packed: %q, %v", back, err)
	}
	// what does not shrink stays as it is
	noise := make([]byte, 600)
	x := uint32(1)
	for i := range noise {
		x = x*1664525 + 1013904223
		noise[i] = byte(x >> 24)
	}
	if got := Pack(noise); !bytes.Equal(got, noise) {
		t.Errorf("packed what does not shrink: %d bytes", len(got))
	}
	for _, bad := range []string{"z!!!", "zAAAA"} {
		if _, err := Unpack([]byte(bad)); err == nil {
			t.Errorf("%q unpacked", bad)
		}
	}
}

func TestDeltaClear(t *testing.T) {
	dir := t.TempDir()
	d := Delta{Path: filepath.Join(dir, "x.delta")}
	if err := d.Clear(); err != nil {
		t.Errorf("no file: %v", err)
	}
	if _, err := d.Append("g", []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	if err := d.Clear(); err != nil || d.Size() != 0 {
		t.Fatal(err)
	}
	if st, _ := os.Stat(d.Path); st.Size() != 0 {
		t.Errorf("%d bytes left", st.Size())
	}
	bad := Delta{Path: dir}
	if err := bad.Clear(); err == nil {
		t.Error("a directory was cleared")
	}
}
