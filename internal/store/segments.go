package store

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
)

// Segments is a log of lines that keeps at least the newest Max of them in two compressed
// files used in turn (<Path>.0.gz and <Path>.1.gz), so that no line is ever written twice:
//
//   - Append compresses the new lines into one gzip member and appends it to the file in use,
//     synced. When that file would then hold more than Max lines, the other one is written anew
//     with the new lines instead (whole, through a temporary file: the older lines are never
//     at stake) and is the file in use from then on. Between them the two files always hold the
//     newest Max lines, and at most twice as many.
//   - Load reads both, the older first. A member a power cut ended in the middle is left out
//     whole (and cut off the file, so that the next member does not follow it): everything
//     appended before it counts.
//
// Each member's header carries the number of the file's turn (its comment), so that Load knows
// which of the two is the newer one. One writer.
type Segments struct {
	Path string
	Max  int
	// cur is the file in use, turn its number; n and size are each file's lines and bytes
	cur     int
	turn    uint64
	n       [2]int
	size    [2]int64
	written int64
}

// Written answers how many bytes went to storage through the log.
func (s *Segments) Written() int64 { return s.written }

// Current answers the file in use.
func (s *Segments) Current() string { return s.file(s.cur) }

func (s *Segments) file(i int) string { return fmt.Sprintf("%s.%d.gz", s.Path, i) }

// readSegment answers a file's lines, the turn its members name, and how many of its bytes are
// whole members.
func readSegment(path string) (lines [][]byte, turn uint64, whole, size int64, err error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, 0, 0, nil
	}
	if err != nil {
		return nil, 0, 0, 0, err
	}
	br := bytes.NewReader(b)
	var zr gzip.Reader
	var data []byte
	for br.Len() > 0 {
		// (a bytes.Reader is read no further than the member: the next one starts where it stops)
		if zr.Reset(br) != nil {
			break
		}
		zr.Multistream(false)
		out, err := io.ReadAll(&zr)
		if err != nil {
			break
		}
		if whole == 0 {
			turn, _ = strconv.ParseUint(zr.Comment, 10, 64)
		}
		data = append(data, out...)
		whole = int64(len(b) - br.Len())
	}
	for len(data) > 0 {
		end := bytes.IndexByte(data, '\n')
		if end < 0 {
			break // (a member always ends with a line end: not written by this)
		}
		lines = append(lines, data[:end])
		data = data[end+1:]
	}
	return lines, turn, whole, int64(len(b)), nil
}

// Load answers the newest Max lines, oldest first (none when there are no files yet), and cuts
// a member that is not whole off its file.
func (s *Segments) Load() ([][]byte, error) {
	var lines [2][][]byte
	var turns [2]uint64
	for i := range 2 {
		l, turn, whole, size, err := readSegment(s.file(i))
		if err != nil {
			return nil, err
		}
		if size > whole {
			if err := os.Truncate(s.file(i), whole); err != nil {
				return nil, err
			}
		}
		lines[i], turns[i], s.n[i], s.size[i] = l, turn, len(l), whole
	}
	s.cur = 0
	if turns[1] > turns[0] || (turns[1] == turns[0] && s.n[0] == 0) {
		s.cur = 1
	}
	s.turn = turns[s.cur]
	out := append(lines[1-s.cur], lines[s.cur]...)
	if len(out) > s.Max {
		out = out[len(out)-s.Max:]
	}
	return out, nil
}

// member answers the lines as one gzip member of a turn. (Into memory: nothing can fail.)
func member(lines [][]byte, turn uint64) []byte {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	zw.Comment = strconv.FormatUint(turn, 10)
	for _, l := range lines {
		_, _ = zw.Write(l)
		_, _ = zw.Write([]byte{'\n'})
	}
	_ = zw.Close()
	return buf.Bytes()
}

// Append adds lines (none of them holds a line end; of more than Max only the newest Max), and
// answers when they are on storage.
func (s *Segments) Append(lines [][]byte) error {
	if len(lines) == 0 {
		return nil
	}
	if len(lines) > s.Max {
		lines = lines[len(lines)-s.Max:]
	}
	if s.n[s.cur] > 0 && s.n[s.cur]+len(lines) > s.Max {
		// the other file anew: what this one holds is kept
		other := 1 - s.cur
		m := member(lines, s.turn+1)
		if err := WriteFile(s.file(other), m, 0o600); err != nil {
			return err
		}
		s.cur, s.turn = other, s.turn+1
		s.n[other], s.size[other] = len(lines), int64(len(m))
		s.written += int64(len(m))
		return SyncDir(filepath.Dir(s.Path))
	}
	if s.n[s.cur] == 0 && s.size[s.cur] == 0 && s.turn == 0 {
		s.turn = 1
	}
	m := member(lines, s.turn)
	path := s.file(s.cur)
	_, statErr := os.Stat(path)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(m)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Truncate(path, s.size[s.cur])
		return err
	}
	s.n[s.cur] += len(lines)
	s.size[s.cur] += int64(len(m))
	s.written += int64(len(m))
	if statErr != nil {
		// a new file: its name must be on storage too
		return SyncDir(filepath.Dir(s.Path))
	}
	return nil
}

// ReadLines answers the newest max lines of a plain file of lines, oldest first (none when there
// is no file); a last line without its line end is left out. (The run trace's file before
// Segments.)
func ReadLines(path string, max int) ([][]byte, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if i := bytes.LastIndexByte(b, '\n'); i >= 0 {
		b = b[:i]
	} else {
		return nil, nil
	}
	lines := bytes.Split(b, []byte("\n"))
	if len(lines) > max {
		lines = lines[len(lines)-max:]
	}
	return lines, nil
}
