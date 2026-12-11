package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/openccu-lite/lite-addon-logic/internal/bridge/links"
	"github.com/openccu-lite/lite-addon-logic/internal/bridge/model"
	"github.com/openccu-lite/lite-addon-logic/internal/bridge/system"
)

// The import from ccu-addon-longpressdim: Logic's page reads longpressdim's bindings with the
// user's own session (GET /addons/longpressdim/api/v1/bindings) and hands them here. Each is
// taken over inactive: its keys must still be linked to its target and carry longpressdim's
// marker for it; the two links are renamed logic-bridge:<id> (setLinkInfo) and nothing else is
// written - no link made or removed, no parameter, no metadata. A bridge is activated only once
// longpressdim no longer runs (the page asks it), so two relays never double a step.

// FromLongpressdim names the origin of an imported bridge.
const FromLongpressdim = "ccu-addon-longpressdim"

// Import outcomes.
const (
	ImportTaken   = "taken"   // stored inactive, the links renamed
	ImportKnown   = "known"   // taken over before
	ImportSkipped = "skipped" // not taken; Detail says why
)

// ImportResult is what became of one of longpressdim's bindings.
type ImportResult struct {
	Binding string `json:"binding"`
	// ID is the bridge's id in Logic (taken, known).
	ID     string `json:"id,omitempty"`
	State  string `json:"state"`
	Detail string `json:"detail,omitempty"`
}

// ErrActive: the bridge is active already.
var ErrActive = errors.New("the bridge is active already")

// ErrMarker: a key of an imported bridge carries a longpressdim marker for another binding.
var ErrMarker = errors.New("a key carries ccu-addon-longpressdim's marker for another binding")

// ImportLongpressdim takes over longpressdim's bindings, each inactive.
func (s *Service) ImportLongpressdim(ctx context.Context, in []model.Binding) ([]ImportResult, error) {
	objects, err := s.o.System.Objects(ctx, s.o.Lang)
	if err != nil {
		return nil, err
	}
	s.forgetObjects()
	linksOf := map[string][]system.Link{}
	out := make([]ImportResult, 0, len(in))
	for _, b := range in {
		r := ImportResult{Binding: b.ID}
		if known := s.imported(b.ID); known != "" {
			r.State, r.ID = ImportKnown, known
			out = append(out, r)
			continue
		}
		taken, err := s.importOne(ctx, b, objects, linksOf)
		if err != nil {
			r.State, r.Detail = ImportSkipped, err.Error()
		} else {
			r.State, r.ID = ImportTaken, taken.ID
		}
		out = append(out, r)
	}
	s.reload()
	s.requestCheck()
	return out, nil
}

// imported answers the bridge a longpressdim binding became, "" when none.
func (s *Service) imported(binding string) string {
	for _, b := range s.o.Store.List() {
		if b.Imported != nil && b.Imported.Binding == binding {
			return b.ID
		}
	}
	return ""
}

func (s *Service) importOne(ctx context.Context, b model.Binding, objects system.Objects, linksOf map[string][]system.Link) (model.Binding, error) {
	origin := b.ID
	if err := b.Validate(); err != nil {
		return b, err
	}
	iface := b.Target.Interface
	ls, ok := linksOf[iface]
	if !ok {
		var err error
		if ls, err = system.Links(ctx, s.o.System, iface); err != nil {
			return b, fmt.Errorf("the links of %s: %w", iface, err)
		}
		linksOf[iface] = ls
	}
	for _, dir := range []string{"up", "down"} {
		key := b.Key(dir)
		if !hasLink(ls, key, b.Target.Address) {
			return b, fmt.Errorf("no link %s -> %s", key, b.Target.Address)
		}
		o := objects.Get(iface, key)
		if m := o.Longpressdim(); m == nil || m.Binding != origin {
			return b, fmt.Errorf("%s does not carry ccu-addon-longpressdim's marker for %s", key, origin)
		}
		if m := o.Marker(); m != nil {
			return b, fmt.Errorf("%s belongs to the bridge %s", key, m.Binding)
		}
		if id, _ := s.o.Store.KeyOwner(iface, key); id != "" {
			return b, fmt.Errorf("%s belongs to the bridge %s", key, id)
		}
	}
	if _, taken := s.o.Store.Get(b.ID); taken {
		b.ID = ""
	}
	senders := b.Senders
	b, err := s.complete(ctx, b)
	if err != nil {
		return b, err
	}
	b.Senders = make([]model.Sender, 0, len(senders))
	for _, snd := range senders {
		snd.Usage = nil
		b.Senders = append(b.Senders, snd)
	}
	b.Inactive = true
	b.Imported = &model.Imported{From: FromLongpressdim, Binding: origin, At: s.o.Now().UTC()}
	b.Created = s.o.Now().UTC()
	for _, dir := range []string{"up", "down"} {
		if _, err := s.o.System.Call(ctx, iface, "setLinkInfo", b.Key(dir), b.Target.Address, links.LinkName(b), links.LinkDescription); err != nil {
			return b, fmt.Errorf("renaming the link %s -> %s: %w", b.Key(dir), b.Target.Address, err)
		}
	}
	if err := s.o.Store.Put(b); err != nil {
		return b, err
	}
	return b, nil
}

func hasLink(ls []system.Link, key, receiver string) bool {
	for _, l := range ls {
		if l.Sender == key && l.Receiver == receiver {
			return true
		}
	}
	return false
}

// Activate lets the relay forward an imported bridge's presses: the keys get Logic's marker and
// keep their names. The page asks it once ccu-addon-longpressdim no longer answers; a key whose
// longpressdim marker names another binding than the one imported is refused (longpressdim
// changed it after the import).
func (s *Service) Activate(ctx context.Context, id string) (View, error) {
	b, ok := s.o.Store.Get(id)
	if !ok {
		return View{}, ErrNotFound
	}
	if !b.Inactive {
		return View{}, ErrActive
	}
	objects, err := s.o.System.Objects(ctx, s.o.Lang)
	if err != nil {
		return View{}, err
	}
	for _, dir := range []string{"up", "down"} {
		o := objects.Get(b.Target.Interface, b.Key(dir))
		if m := o.Longpressdim(); m != nil && (b.Imported == nil || m.Binding != b.Imported.Binding) {
			return View{}, fmt.Errorf("%w: %s (%s)", ErrMarker, b.Key(dir), m.Binding)
		}
		if m := o.Marker(); m != nil && m.Binding != b.ID {
			return View{}, fmt.Errorf("%s belongs to the bridge %s", b.Key(dir), m.Binding)
		}
	}
	for _, dir := range []string{"up", "down"} {
		if err := s.o.System.SetObject(ctx, b.Target.Interface, b.Key(dir), nil, &system.Marker{Binding: b.ID, Role: dir}); err != nil {
			return View{}, err
		}
	}
	s.forgetObjects()
	b.Inactive = false
	if err := s.o.Store.Put(b); err != nil {
		return View{}, err
	}
	s.reload()
	s.reportUsages(ctx, b.ID)
	s.requestCheck()
	v, _ := s.Binding(ctx, b.ID)
	return v, nil
}
