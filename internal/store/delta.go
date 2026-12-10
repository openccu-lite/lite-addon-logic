package store

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
)

// Delta is the file of changes beside a state file (<state>.delta): a line per record, each
// with the generation of the state it continues and a checksum,
//
//	<generation> <crc-32 of the record, 8 hex digits> <record>\n
//
// appended and synced, so that a change costs the card its own bytes and not the whole state.
// A reader takes the records of the generation it holds, in order, up to the first line that
// is not whole (a write a power cut ended) - what came before it stays. When the state file is
// written anew, the file becomes <state>.delta.1 beside <state>.1: the generation before, with
// what was appended to it. One writer.
type Delta struct {
	Path string
	// size is how many bytes of the file are whole lines; known says Load has looked
	size  int64
	known bool
}

// crcTable is the checksum's polynomial (Castagnoli).
var crcTable = crc32.MakeTable(crc32.Castagnoli)

// ReadDelta answers the records of a generation in the file at path, in order, and how many
// bytes of the file are whole lines (the rest - at most one line cut short, or whatever
// follows a damaged one - is not read). A file that is not there has none.
func ReadDelta(path, generation string) (records [][]byte, whole, size int64, err error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, 0, nil
	}
	if err != nil {
		return nil, 0, 0, err
	}
	size = int64(len(b))
	for len(b) > 0 {
		end := bytes.IndexByte(b, '\n')
		if end < 0 {
			break
		}
		gen, rec, ok := parseDelta(b[:end])
		if !ok {
			break
		}
		if gen == generation {
			records = append(records, rec)
		}
		whole += int64(end) + 1
		b = b[end+1:]
	}
	return records, whole, size, nil
}

// parseDelta reads one line (without its line end).
func parseDelta(line []byte) (generation string, record []byte, ok bool) {
	g := bytes.IndexByte(line, ' ')
	if g <= 0 || len(line) < g+10 || line[g+9] != ' ' {
		return "", nil, false
	}
	sum, err := strconv.ParseUint(string(line[g+1:g+9]), 16, 32)
	record = line[g+10:]
	if err != nil || uint32(sum) != crc32.Checksum(record, crcTable) {
		return "", nil, false
	}
	return string(line[:g]), record, true
}

// Load answers the records of a generation, in order, and shortens the file to its whole
// lines, so that the next record does not follow a line that was cut short; dropped is how many
// bytes that were.
func (d *Delta) Load(generation string) (records [][]byte, dropped int64, err error) {
	records, whole, size, err := ReadDelta(d.Path, generation)
	if err != nil {
		return nil, 0, err
	}
	if size > whole {
		if err := os.Truncate(d.Path, whole); err != nil {
			return nil, 0, err
		}
	}
	d.size, d.known = whole, true
	return records, size - whole, nil
}

// Size answers how many bytes the file holds.
func (d *Delta) Size() int64 { return d.size }

// Append adds a record (JSON: no line end in it) for a generation and syncs it: when Append
// answers, the record survives a power cut. A record that could not be written whole is taken
// back.
func (d *Delta) Append(generation string, record []byte) (written int, err error) {
	if !d.known {
		if _, _, err := d.Load(generation); err != nil {
			return 0, err
		}
	}
	if generation == "" || bytes.ContainsAny([]byte(generation), " \n") || bytes.IndexByte(record, '\n') >= 0 {
		return 0, fmt.Errorf("delta: not a record of a generation")
	}
	line := make([]byte, 0, len(generation)+len(record)+11)
	line = append(line, generation...)
	line = fmt.Appendf(line, " %08x ", crc32.Checksum(record, crcTable))
	line = append(line, record...)
	line = append(line, '\n')
	_, statErr := os.Stat(d.Path)
	f, err := os.OpenFile(d.Path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	_, err = f.Write(line)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Truncate(d.Path, d.size)
		return 0, err
	}
	d.size += int64(len(line))
	if statErr != nil {
		// a new file: its name must be on storage too
		if err := SyncDir(filepath.Dir(d.Path)); err != nil {
			return len(line), err
		}
	}
	return len(line), nil
}

// Rotate makes the file the generation before's (<path>.1), after the state file was written
// anew; without a file, a <path>.1 that is left belongs to no state any more and goes.
func (d *Delta) Rotate() error {
	d.size, d.known = 0, true
	err := os.Rename(d.Path, d.Path+".1")
	if errors.Is(err, fs.ErrNotExist) {
		err = os.Remove(d.Path + ".1")
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
	}
	return err
}

// SyncDir makes a folder's entries - a new file's name, a rename - safe on storage.
func SyncDir(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	err = f.Sync()
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// Clear empties the file (after the file it continues was written anew: its records belong to
// the generation before).
func (d *Delta) Clear() error {
	d.size, d.known = 0, true
	err := os.Truncate(d.Path, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// packMin is the least size of a record worth compressing.
const packMin = 512

// Pack answers a record compressed for a line of the file - "z" and the deflated record in
// base64 - when that is shorter, else the record itself (a JSON record never begins with "z").
// The state's records are mostly the same names and times again: they shrink to a fraction.
func Pack(record []byte) []byte {
	if len(record) < packMin {
		return record
	}
	var buf bytes.Buffer
	zw, _ := flate.NewWriter(&buf, flate.BestCompression) // (a valid level: no error)
	_, _ = zw.Write(record)                               // (into memory: nothing can fail)
	_ = zw.Close()
	out := make([]byte, 1+base64.RawStdEncoding.EncodedLen(buf.Len()))
	out[0] = 'z'
	base64.RawStdEncoding.Encode(out[1:], buf.Bytes())
	if len(out) >= len(record) {
		return record
	}
	return out
}

// Unpack answers the record a line of the file holds: Pack's undone.
func Unpack(b []byte) ([]byte, error) {
	if len(b) == 0 || b[0] != 'z' {
		return b, nil
	}
	raw := make([]byte, base64.RawStdEncoding.DecodedLen(len(b)-1))
	n, err := base64.RawStdEncoding.Decode(raw, b[1:])
	if err != nil {
		return nil, err
	}
	return io.ReadAll(flate.NewReader(bytes.NewReader(raw[:n])))
}
