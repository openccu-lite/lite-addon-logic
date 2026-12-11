// Package store keeps the bridges in Logic's git tree, one file each (bridges/<id>.yaml), and
// the bridges' settings beside Logic's state (bridge-settings.json). A bridge's file repeats what
// the system's metadata marks on its keys; the metadata is the cross-check that nothing took a
// key in between. Every change is committed to the tree's history through Commit.
package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/openccu-lite/lite-addon-logic/internal/bridge/model"
)

// Dir is the tree's folder of the bridges.
const Dir = "bridges"

// Path is a bridge's file in the tree.
func Path(id string) string { return Dir + "/" + id + ".yaml" }

// Store is the bridges in memory.
type Store struct {
	root string
	// commit records changed files of the tree (nil: nothing is recorded)
	commit func(paths []string, message string)
	mu     sync.Mutex
	list   map[string]model.Binding
	// Bad are the files that could not be read, with the reason; they are left as they are.
	Bad map[string]string
}

// Open reads bridges/*.yaml of the tree at root. A file that cannot be read is named in Bad and
// left alone (never written over by accident); commit is told of every change.
func Open(root string, commit func(paths []string, message string)) (*Store, error) {
	s := &Store{root: root, commit: commit, list: map[string]model.Binding{}, Bad: map[string]string{}}
	entries, err := os.ReadDir(filepath.Join(root, Dir))
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".yaml") || strings.HasPrefix(name, ".") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, Dir, name))
		if err != nil {
			s.Bad[Dir+"/"+name] = err.Error()
			continue
		}
		b, err := Decode(data)
		if err == nil && b.ID+".yaml" != name {
			err = fmt.Errorf("the file names the bridge %q", b.ID)
		}
		if err != nil {
			s.Bad[Dir+"/"+name] = err.Error()
			continue
		}
		s.list[b.ID] = b
	}
	return s, nil
}

// Encode writes a bridge as YAML: the fields of its JSON form in their order, block style.
func Encode(b model.Binding) ([]byte, error) {
	if b.Senders == nil {
		b.Senders = []model.Sender{} // "senders: []" rather than null
	}
	raw, err := json.Marshal(b)
	if err != nil {
		return nil, err
	}
	var n yaml.Node
	if err := yaml.Unmarshal(raw, &n); err != nil {
		return nil, err
	}
	block(&n)
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(&n); err != nil {
		return nil, err
	}
	_ = enc.Close()
	return out.Bytes(), nil
}

// block turns the flow style a JSON text decodes with into YAML's block style, and leaves the
// strings plain where YAML can.
func block(n *yaml.Node) {
	n.Style = 0
	for _, c := range n.Content {
		block(c)
	}
}

// Decode reads a bridge's YAML and checks its shape.
func Decode(data []byte) (model.Binding, error) {
	var v any
	if err := yaml.Unmarshal(data, &v); err != nil {
		return model.Binding{}, err
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return model.Binding{}, err
	}
	var b model.Binding
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&b); err != nil {
		return model.Binding{}, err
	}
	if err := b.Validate(); err != nil {
		return model.Binding{}, err
	}
	return b, nil
}

// List answers every binding, sorted by id.
func (s *Store) List() []model.Binding {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sorted()
}

// clone copies a binding so that no caller shares its slices with the store.
func clone(b model.Binding) model.Binding {
	if b.Senders != nil {
		b.Senders = append([]model.Sender(nil), b.Senders...)
	}
	if b.Imported != nil {
		im := *b.Imported
		b.Imported = &im
	}
	return b
}

func (s *Store) sorted() []model.Binding {
	out := make([]model.Binding, 0, len(s.list))
	for _, b := range s.list {
		out = append(out, clone(b))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Get answers one binding.
func (s *Store) Get(id string) (model.Binding, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.list[id]
	return clone(b), ok
}

// Put stores a binding (new or changed), writes its file and records it.
func (s *Store) Put(b model.Binding) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if b.Created.IsZero() {
		b.Created = time.Now().UTC().Truncate(time.Second)
	}
	b.Updated = time.Now().UTC().Truncate(time.Second)
	b = clone(b)
	data, err := Encode(b)
	if err != nil {
		return err
	}
	_, had := s.list[b.ID]
	if err := writeAtomic(filepath.Join(s.root, filepath.FromSlash(Path(b.ID))), data); err != nil {
		return err
	}
	s.list[b.ID] = b
	what := "changed"
	if !had {
		what = "made"
	}
	s.record(Path(b.ID), "Bridge "+b.ID+" "+what)
	return nil
}

// Delete removes a binding and its file; an unknown id is no error.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, had := s.list[id]; !had {
		return nil
	}
	if err := os.Remove(filepath.Join(s.root, filepath.FromSlash(Path(id)))); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	delete(s.list, id)
	s.record(Path(id), "Bridge "+id+" removed")
	return nil
}

func (s *Store) record(path, message string) {
	if s.commit != nil {
		s.commit([]string{path}, message)
	}
}

// KeyOwner answers the binding that holds a key, "" when none.
func (s *Store) KeyOwner(iface, key string) (id, role string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, b := range s.list {
		if b.Target.Interface != iface {
			continue
		}
		if b.Up == key {
			return b.ID, "up"
		}
		if b.Down == key {
			return b.ID, "down"
		}
	}
	return "", ""
}

// writeAtomic writes through a temporary file in the same directory and renames it over the
// target, so a crash leaves either the old file or the new one.
func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	serr := tmp.Sync()
	cerr := tmp.Close()
	if werr != nil || serr != nil || cerr != nil {
		os.Remove(name)
		return errors.Join(werr, serr, cerr)
	}
	if err := os.Chmod(name, 0o644); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// Settings is bridge-settings.json in Logic's state directory.
type Settings struct {
	path string
	mu   sync.Mutex
	cur  model.Settings
}

// OpenSettings reads the settings of the state directory dir; a missing or damaged file gives
// the defaults (and is written over at the next save).
func OpenSettings(dir string) *Settings {
	s := &Settings{path: filepath.Join(dir, "bridge-settings.json"), cur: model.DefaultSettings()}
	if b, err := os.ReadFile(s.path); err == nil {
		var v model.Settings
		if json.Unmarshal(b, &v) == nil {
			s.cur = v.Normalize()
		}
	}
	return s
}

// Get answers the settings.
func (s *Settings) Get() model.Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cur
}

// Set stores and writes the settings.
func (s *Settings) Set(v model.Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	v = v.Normalize()
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := writeAtomic(s.path, append(b, '\n')); err != nil {
		return err
	}
	s.cur = v
	return nil
}
