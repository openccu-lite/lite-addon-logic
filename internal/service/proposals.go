package service

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/openccu-lite/lite-addon-logic/internal/model"
	"github.com/openccu-lite/lite-addon-logic/internal/repo"
	"github.com/openccu-lite/lite-addon-logic/internal/store"
)

// The assistant's proposals (task 72, phase D): the whole file of a program or variable, new or
// changed, read and checked as a save would check it, and - when a person applies it - written
// through the same path as every save, naming the revision it was made against so a file that
// changed in the meantime is not written over. Undoing an applied one is a write of the same
// kind: the file as it was before, or a new one removed again, only while nobody changed it
// since.

// NewKey is the key a proposal's text is read under before the new item's key is made from its
// name.
const NewKey = "new"

// fileIs says whether the tree's file at path is the one of revision. (s.mu held)
func (s *Service) fileIs(path, revision string) bool {
	now, err := os.ReadFile(filepath.Join(s.tree.Dir, filepath.FromSlash(path)))
	return err == nil && Revision(now) == revision
}

// problemOf is a reader's error as a problem at its line.
func problemOf(err error) Problem {
	problem := Problem{Message: plainError(err)}
	var me *model.Error
	if errors.As(err, &me) {
		problem.Line = me.Line
	}
	return problem
}

// CheckProgramText is CheckSource for a program that may not exist yet: with key "" the text is
// a new program, whose key is made from its name as a create makes it.
func (s *Service) CheckProgramText(key string, text []byte) (*model.Program, []Problem, error) {
	if key != "" {
		return s.CheckSource(key, text)
	}
	def, err := model.DecodeProgram(store.ProgramPath(NewKey), NewKey, text)
	if err != nil {
		return nil, []Problem{problemOf(err)}, nil
	}
	s.mu.Lock()
	def.Key = model.UniqueKey(def.Name, func(k string) bool { return s.set.Programs[k] != nil })
	_, err = s.checkProgram(def)
	s.mu.Unlock()
	if err != nil {
		return nil, []Problem{{Message: err.Error()}}, nil
	}
	return def, nil, nil
}

// CheckVariableText reads a text as the file of the variable key ("" a new one, keyed by its
// name) and checks it as a save would - the definition, its computed value and its device
// helper against the other variables. Nothing is written.
func (s *Service) CheckVariableText(key string, text []byte) (*model.Variable, []Problem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name := key
	if key == "" {
		name = NewKey
	} else if s.set.Variables[key] == nil {
		return nil, nil, refuse("not-found", "there is no variable %s", key)
	}
	def, err := model.DecodeVariable(store.VariablePath(name), name, text)
	if err != nil {
		return nil, []Problem{problemOf(err)}, nil
	}
	if key == "" {
		def.Key = model.UniqueKey(def.Name, func(k string) bool { return s.set.Variables[k] != nil || model.IsSystemValue(k) })
	}
	checked, err := def.Check()
	if err != nil {
		return nil, []Problem{{Message: plainError(err)}}, nil
	}
	if old := s.set.Variables[key]; old != nil && old.Type != checked.Type && len(s.set.VariableUsers(key)) > 0 {
		return nil, []Problem{{Message: "the type of " + old.Name + " cannot be changed while programs use it"}}, nil
	}
	tentative := &model.Set{Programs: s.set.Programs, Variables: map[string]*model.Variable{}}
	for k, v := range s.set.Variables {
		tentative.Variables[k] = v
	}
	tentative.Variables[checked.Key] = checked
	if problem := tentative.ComputedProblem(checked); problem != "" {
		return nil, []Problem{{Message: problem}}, nil
	}
	if problem := tentative.HelperProblem(checked); problem != "" {
		return nil, []Problem{{Message: problem}}, nil
	}
	return checked, nil, nil
}

// ApplyProgram writes a proposal: a new program (key "") or a change of the program key, unless
// its file is not the one of revision any more. what is the history's word for it. It answers
// the program and its file as written.
func (s *Service) ApplyProgram(key string, def *model.Program, revision string, author repo.Author, what string) (*model.Program, []byte, error) {
	if key != "" {
		return s.updateProgramAt(key, def, author, what, &revision)
	}
	p, err := s.createProgram(def, author, what)
	if err != nil {
		return nil, nil, err
	}
	return p, model.EncodeProgram(p, s.o.Names), nil
}

// RemoveProgramAt removes a program while its file is the one of revision (an applied proposal
// for a new program, undone).
func (s *Service) RemoveProgramAt(key, revision string, author repo.Author, what string) error {
	return s.deleteProgramAt(key, &revision, author, what)
}

// ApplyVariable is ApplyProgram for a variable.
func (s *Service) ApplyVariable(key string, def *model.Variable, revision string, author repo.Author, what string) (*model.Variable, []byte, error) {
	var v *model.Variable
	var err error
	if key != "" {
		v, err = s.updateVariableAt(key, def, nil, author, what, &revision)
	} else {
		v, err = s.createVariable(def, nil, author, what)
	}
	if err != nil {
		return nil, nil, err
	}
	return v, model.EncodeVariable(v), nil
}

// RemoveVariableAt removes a variable while its file is the one of revision.
func (s *Service) RemoveVariableAt(key, revision string, author repo.Author, what string) error {
	return s.deleteVariableAt(key, &revision, author, what)
}

// EncodeProgram answers a program's file as a save writes it.
func (s *Service) EncodeProgram(p *model.Program) []byte { return model.EncodeProgram(p, s.o.Names) }
