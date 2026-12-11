// Package undo keeps the undo of the page's writes (plan §6 flow 12): every write that the page
// confirms with a notice - "Fertig", an assignment, a room created, renamed or deleted - leaves the
// write that takes it back here under an id, and "Rückgängig" in the notice runs it, once, for 15
// minutes.
package undo

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
	"time"
)

// ErrUnknown is an undo that is not (or no longer) known.
var ErrUnknown = errors.New("nothing to undo")

// Func takes a write back and answers the metadata's revision after it.
type Func func(ctx context.Context) (int64, error)

// Store keeps the undos.
type Store struct {
	TTL time.Duration // 15 minutes by default
	Now func() time.Time

	mu    sync.Mutex
	undos map[string]kept
}

type kept struct {
	f  Func
	at time.Time
}

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Store) ttl() time.Duration {
	if s.TTL > 0 {
		return s.TTL
	}
	return 15 * time.Minute
}

// Keep stores an undo and answers its id; expired ones are swept.
func (s *Store) Keep(f Func) string {
	var raw [8]byte
	_, _ = rand.Read(raw[:])
	id := hex.EncodeToString(raw[:])
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.undos == nil {
		s.undos = map[string]kept{}
	}
	now := s.now()
	for k, v := range s.undos {
		if now.Sub(v.at) > s.ttl() {
			delete(s.undos, k)
		}
	}
	s.undos[id] = kept{f: f, at: now}
	return id
}

// Run runs an undo once; one that fails stays to be tried again.
func (s *Store) Run(ctx context.Context, id string) (int64, error) {
	s.mu.Lock()
	k, ok := s.undos[id]
	if ok && s.now().Sub(k.at) > s.ttl() {
		ok = false
	}
	delete(s.undos, id)
	s.mu.Unlock()
	if !ok {
		return 0, ErrUnknown
	}
	rev, err := k.f(ctx)
	if err != nil {
		s.mu.Lock()
		s.undos[id] = k
		s.mu.Unlock()
	}
	return rev, err
}

// Len answers how many undos are kept (for the tests).
func (s *Store) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.undos)
}
