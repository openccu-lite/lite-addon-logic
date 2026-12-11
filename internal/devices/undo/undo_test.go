package undo

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestStore(t *testing.T) {
	now := time.Unix(1000, 0)
	s := &Store{Now: func() time.Time { return now }}
	ctx := context.Background()
	runs := 0
	fail := error(nil)
	f := func(context.Context) (int64, error) { runs++; return int64(runs), fail }
	id := s.Keep(f)
	if rev, err := s.Run(ctx, id); err != nil || rev != 1 {
		t.Fatalf("run: %d %v", rev, err)
	}
	if _, err := s.Run(ctx, id); !errors.Is(err, ErrUnknown) {
		t.Fatalf("once: %v", err)
	}
	// one that fails stays to be tried again
	fail = errors.New("down")
	id = s.Keep(f)
	if _, err := s.Run(ctx, id); err == nil {
		t.Fatal("down")
	}
	fail = nil
	if _, err := s.Run(ctx, id); err != nil {
		t.Fatalf("again: %v", err)
	}
	// an old one is gone, and the next Keep sweeps it
	a := s.Keep(f)
	b := s.Keep(f)
	now = now.Add(16 * time.Minute)
	if _, err := s.Run(ctx, a); !errors.Is(err, ErrUnknown) {
		t.Fatalf("expired: %v", err)
	}
	_ = s.Keep(f)
	if s.Len() != 1 {
		t.Fatalf("swept: %d (b=%s)", s.Len(), b)
	}
	if (&Store{}).now().IsZero() || (&Store{TTL: time.Second}).ttl() != time.Second {
		t.Fatal("defaults")
	}
}
