package service

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"github.com/openccu-lite/lite-addon-logic/internal/model"
	"github.com/openccu-lite/lite-addon-logic/internal/repo"
)

// A program is edited in its file's text as well as in the page's rows: the text is read as
// the tree's reader reads the file, checked like any save, and written through the same path -
// the one canonical form, with its entry in the history. The writer names the revision of the
// text it started from, so a program somebody else saved in the meantime is not written over.

// Revision names a file's content: what a writer of the source says it started from.
func Revision(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8])
}

// Problem is what is wrong with a program's source, at its line (0: not at one line).
type Problem struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
}

// ProgramSource answers a program's file as it is now, and its revision.
func (s *Service) ProgramSource(key string) (text []byte, revision string, err error) {
	if text, err = s.Current(KindProgram, key); err != nil {
		return nil, "", err
	}
	return text, Revision(text), nil
}

// CheckSource reads a text as the file of the program key and checks it like a save would:
// the program it is, or what is wrong with it. Nothing is written.
func (s *Service) CheckSource(key string, text []byte) (*model.Program, []Problem, error) {
	path, err := s.versionPath(KindProgram, key)
	if err != nil {
		return nil, nil, err
	}
	def, err := model.DecodeProgram(path, key, text)
	if err != nil {
		problem := Problem{Message: plainError(err)}
		var me *model.Error
		if errors.As(err, &me) {
			problem.Line = me.Line
		}
		return nil, []Problem{problem}, nil
	}
	s.mu.Lock()
	_, err = s.checkProgram(def)
	s.mu.Unlock()
	if err != nil {
		return nil, []Problem{{Message: err.Error()}}, nil
	}
	return def, nil, nil
}

// UpdateProgramSource replaces a program by what its source was read as, unless its file is
// not the one of that revision any more (the error "changed"). It answers the program and the
// file as it was written: the canonical form of what was sent.
func (s *Service) UpdateProgramSource(key string, def *model.Program, revision string, author repo.Author) (*model.Program, []byte, error) {
	return s.updateProgramAt(key, def, author, "changed", &revision)
}
