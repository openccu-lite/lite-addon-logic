package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"

	"github.com/openccu-lite/lite-addon-logic/internal/devices/functest"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/inbox"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/metawrite"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/taxonomy"
	"github.com/openccu-lite/lite-addon-logic/internal/devices/undo"
)

// Inbox is the Posteingang's and the assignment's write (inbox.Inbox).
type Inbox interface {
	Done(ctx context.Context, items []inbox.Item) (rev int64, undoID string, err error)
	Assign(ctx context.Context, a inbox.Assignment) (rev int64, undoID string, err error)
}

// Taxonomy edits the rooms and functions (taxonomy.Editor).
type Taxonomy interface {
	Create(ctx context.Context, enum, name string) (rev int64, path, undoID string, err error)
	Rename(ctx context.Context, path, name, lang string) (rev int64, undoID string, err error)
	Delete(ctx context.Context, path string) (rev int64, undoID string, err error)
}

// Undos runs the undo of a write (undo.Store).
type Undos interface {
	Run(ctx context.Context, id string) (int64, error)
}

// Tester runs a device's function test (functest.Tester bound to the model).
type Tester interface {
	Test(ctx context.Context, id string) (functest.Result, error)
}

// readBody decodes a small JSON body; false when it answered the error.
func readBody(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10))
	if err := dec.Decode(v); err != nil {
		addonkit.WriteError(w, http.StatusUnprocessableEntity, "invalid-body", err.Error())
		return false
	}
	return true
}

// writeFailure answers an error of a write: the store's refusal by its code, the rest as the
// system's failure.
func writeFailure(w http.ResponseWriter, err error) {
	var me *metawrite.Error
	switch {
	case errors.Is(err, inbox.ErrUnknown), errors.Is(err, functest.ErrUnknown):
		addonkit.WriteError(w, http.StatusNotFound, "not-found", err.Error())
	case errors.Is(err, inbox.ErrInvalid):
		addonkit.WriteError(w, http.StatusUnprocessableEntity, "invalid-body", err.Error())
	case errors.Is(err, undo.ErrUnknown):
		addonkit.WriteError(w, http.StatusNotFound, "no-undo", err.Error())
	case errors.Is(err, taxonomy.ErrUnknown):
		addonkit.WriteError(w, http.StatusNotFound, "not-found", err.Error())
	case errors.Is(err, taxonomy.ErrEnum), errors.Is(err, taxonomy.ErrName):
		addonkit.WriteError(w, http.StatusUnprocessableEntity, "invalid-body", err.Error())
	case errors.Is(err, functest.ErrNoTest):
		addonkit.WriteError(w, http.StatusConflict, "no-test", err.Error())
	case errors.As(err, &me) && me.Status/100 == 4:
		addonkit.WriteError(w, http.StatusConflict, me.Code, me.Message)
	default:
		addonkit.WriteError(w, http.StatusBadGateway, "system", err.Error())
	}
}

// inboxDone is "Fertig" (one device) and "Alle fertig" (all of them): {"devices": [item, …]}
// written as one revision; it answers the revision and the id its notice undoes it with.
func (s *server) inboxDone(w http.ResponseWriter, r *http.Request) {
	if s.o.Inbox == nil {
		addonkit.WriteError(w, http.StatusServiceUnavailable, "unavailable", "no metadata")
		return
	}
	var b struct {
		Devices []inbox.Item `json:"devices"`
	}
	if !readBody(w, r, &b) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	rev, id, err := s.o.Inbox.Done(ctx, b.Devices)
	if err != nil {
		writeFailure(w, err)
		return
	}
	s.o.Log("posteingang: %d device(s) done, revision %d", len(b.Devices), rev)
	writeJSON(w, map[string]any{"revision": rev, "undo": id})
}

// assign is the list's bulk assignment of a room and a function.
func (s *server) assign(w http.ResponseWriter, r *http.Request) {
	if s.o.Inbox == nil {
		addonkit.WriteError(w, http.StatusServiceUnavailable, "unavailable", "no metadata")
		return
	}
	var a inbox.Assignment
	if !readBody(w, r, &a) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	rev, id, err := s.o.Inbox.Assign(ctx, a)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, map[string]any{"revision": rev, "undo": id})
}

// nodeCreate adds a room or function: {"name"}.
func (s *server) nodeCreate(w http.ResponseWriter, r *http.Request) {
	if s.o.Taxonomy == nil {
		addonkit.WriteError(w, http.StatusServiceUnavailable, "unavailable", "no metadata")
		return
	}
	var b struct {
		Name string `json:"name"`
	}
	if !readBody(w, r, &b) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	rev, path, id, err := s.o.Taxonomy.Create(ctx, r.PathValue("enum"), b.Name)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, map[string]any{"revision": rev, "path": path, "undo": id})
}

// nodeRename names a room or function anew: {"name", "lang"}.
func (s *server) nodeRename(w http.ResponseWriter, r *http.Request) {
	if s.o.Taxonomy == nil {
		addonkit.WriteError(w, http.StatusServiceUnavailable, "unavailable", "no metadata")
		return
	}
	var b struct {
		Name string `json:"name"`
		Lang string `json:"lang"`
	}
	if !readBody(w, r, &b) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	rev, id, err := s.o.Taxonomy.Rename(ctx, r.PathValue("enum")+"/"+r.PathValue("path"), b.Name, b.Lang)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, map[string]any{"revision": rev, "undo": id})
}

// nodeDelete removes a room or function and takes it off every device and channel.
func (s *server) nodeDelete(w http.ResponseWriter, r *http.Request) {
	if s.o.Taxonomy == nil {
		addonkit.WriteError(w, http.StatusServiceUnavailable, "unavailable", "no metadata")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	rev, id, err := s.o.Taxonomy.Delete(ctx, r.PathValue("enum")+"/"+r.PathValue("path"))
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, map[string]any{"revision": rev, "undo": id})
}

// undo takes a write back by the id its answer gave.
func (s *server) undo(w http.ResponseWriter, r *http.Request) {
	if s.o.Undos == nil {
		addonkit.WriteError(w, http.StatusServiceUnavailable, "unavailable", "no metadata")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	rev, err := s.o.Undos.Run(ctx, r.PathValue("id"))
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, map[string]any{"revision": rev})
}

// test runs a device's function test and answers when it is over: the request is open while
// the page waits (a sensor up to a minute); the page ends it by going away.
func (s *server) test(w http.ResponseWriter, r *http.Request) {
	if s.o.Tester == nil {
		addonkit.WriteError(w, http.StatusServiceUnavailable, "unavailable", "no function test")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	res, err := s.o.Tester.Test(ctx, r.PathValue("iface")+"/"+r.PathValue("address"))
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, res)
}
