package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"

	blinks "github.com/openccu-lite/lite-addon-logic/internal/bridge/links"
	"github.com/openccu-lite/lite-addon-logic/internal/bridge/model"
	bservice "github.com/openccu-lite/lite-addon-logic/internal/bridge/service"
	"github.com/openccu-lite/lite-addon-logic/internal/links"
)

// The bridges across interfaces (ccu-addon-longpressdim's function, now Logic's): a key of one
// interface dims or moves an actuator of another through two virtual keys of the actuator's
// interface. Seen by every session the page admits; made, changed, removed, pressed, imported and
// activated by configure and above, as the direct links.

type bridgesAPI struct {
	b       *bservice.Service
	links   Links
	journal Journal
}

func (a *bridgesAPI) routes(mux *http.ServeMux) {
	handleOpen(mux, "GET /api/v1/bridges", a.list)
	handleOpen(mux, "GET /api/v1/bridges/targets", a.targets)
	handleOpen(mux, "GET /api/v1/bridges/senders", a.senders)
	handleOpen(mux, "GET /api/v1/bridges/keys/{iface}", a.keys)
	handleOpen(mux, "POST /api/v1/bridges/plan", a.plan)
	handleOpen(mux, "POST /api/v1/bridges", a.apply)
	handleOpen(mux, "GET /api/v1/bridges/{id}", a.one)
	handleOpen(mux, "DELETE /api/v1/bridges/{id}", a.remove)
	handleOpen(mux, "POST /api/v1/bridges/{id}/reapply", a.reapply)
	handleOpen(mux, "POST /api/v1/bridges/{id}/press", a.press)
	handleOpen(mux, "POST /api/v1/bridges/{id}/activate", a.activate)
	handleOpen(mux, "POST /api/v1/bridges/import", a.importLongpressdim)
}

// bridgeFail answers an error of the bridges.
func bridgeFail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, bservice.ErrNotFound):
		addonkit.WriteError(w, http.StatusNotFound, "not-found", err.Error())
	case errors.Is(err, bservice.ErrActive), errors.Is(err, bservice.ErrMarker):
		addonkit.WriteError(w, http.StatusConflict, "changed", err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		addonkit.WriteError(w, http.StatusGatewayTimeout, "timeout", err.Error())
	default:
		addonkit.WriteError(w, http.StatusBadGateway, "system", "the system did not answer: "+err.Error())
	}
}

// mayChange refuses a session that may not change bridges (below configure).
func mayChange(w http.ResponseWriter, r *http.Request) bool {
	if !canChange(r) {
		addonkit.WriteError(w, http.StatusForbidden, "forbidden", "changing bridges needs the level configure; this session has "+tierOf(r))
		return false
	}
	return true
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err == nil {
		err = json.Unmarshal(body, v)
	}
	if err != nil {
		addonkit.WriteError(w, http.StatusBadRequest, "invalid", "the body is not what this route takes: "+err.Error())
		return false
	}
	return true
}

func (a *bridgesAPI) list(w http.ResponseWriter, r *http.Request) {
	l, err := a.b.Bindings(r.Context())
	if err != nil && len(l) == 0 {
		bridgeFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"bridges": l, "health": a.b.Health(), "can_change": canChange(r)})
}

func (a *bridgesAPI) one(w http.ResponseWriter, r *http.Request) {
	v, ok := a.b.Binding(r.Context(), r.PathValue("id"))
	if !ok {
		addonkit.WriteError(w, http.StatusNotFound, "not-found", r.PathValue("id"))
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (a *bridgesAPI) targets(w http.ResponseWriter, r *http.Request) {
	l, err := a.b.Targets(r.Context())
	if err != nil {
		bridgeFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"targets": l})
}

func (a *bridgesAPI) senders(w http.ResponseWriter, r *http.Request) {
	l, err := a.b.Senders(r.Context())
	if err != nil {
		bridgeFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"senders": l})
}

func (a *bridgesAPI) keys(w http.ResponseWriter, r *http.Request) {
	l, err := a.b.Keys(r.Context(), r.PathValue("iface"))
	if err != nil {
		bridgeFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"keys": l})
}

func (a *bridgesAPI) plan(w http.ResponseWriter, r *http.Request) {
	var b model.Binding
	if !decodeBody(w, r, &b) {
		return
	}
	p, err := a.b.Plan(r.Context(), b)
	if err != nil {
		addonkit.WriteError(w, http.StatusUnprocessableEntity, "invalid", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"plan": p, "can_change": canChange(r)})
}

// written records what a bridge did to the links: the journal names it, the link list reads the
// interface again.
func (a *bridgesAPI) written(r *http.Request, b model.Binding, action string, res *blinks.Result) {
	if b.Target.Interface == "" {
		return
	}
	if a.links != nil {
		_ = a.links.Refresh(context.WithoutCancel(r.Context()), b.Target.Interface)
	}
	j, ok := a.journal.(interface{ Add(links.Entry) error })
	if !ok {
		return
	}
	status := "done"
	if res != nil {
		switch {
		case res.Failed != "":
			status = "failed"
		case res.Pending:
			status = "pending"
		}
	}
	for _, key := range []string{b.Up, b.Down} {
		_ = j.Add(links.Entry{At: time.Now().UTC(), User: who(r), Action: action, Interface: b.Target.Interface, Sender: key, Receiver: b.Target.Address,
			Status: status, Note: blinks.LinkName(b)})
	}
}

// applied answers a write's result: 200 (201 for a new bridge) when it went through, 502 with
// the result when a step failed, 422 when it could not be planned.
func applied(w http.ResponseWriter, res *blinks.Result, err error, ok int) {
	if err != nil {
		if res == nil {
			if errors.Is(err, bservice.ErrNotFound) {
				bridgeFail(w, err)
				return
			}
			addonkit.WriteError(w, http.StatusUnprocessableEntity, "invalid", err.Error())
			return
		}
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "apply", "message": err.Error(), "result": res})
		return
	}
	writeJSON(w, ok, res)
}

func (a *bridgesAPI) apply(w http.ResponseWriter, r *http.Request) {
	if !mayChange(w, r) {
		return
	}
	var b model.Binding
	if !decodeBody(w, r, &b) {
		return
	}
	_, existed := a.b.Binding(r.Context(), b.ID)
	res, err := a.b.Apply(r.Context(), b)
	if res != nil {
		action := "bridge"
		if !existed {
			action = "bridge-create"
		}
		a.written(r, res.Plan.Binding, action, res)
	}
	status := http.StatusCreated
	if existed {
		status = http.StatusOK
	}
	applied(w, res, err, status)
}

func (a *bridgesAPI) remove(w http.ResponseWriter, r *http.Request) {
	if !mayChange(w, r) {
		return
	}
	forget := r.URL.Query().Get("forget") == "1"
	old, _ := a.b.Binding(r.Context(), r.PathValue("id"))
	res, err := a.b.Remove(r.Context(), r.PathValue("id"), forget)
	if res != nil && !forget {
		a.written(r, old.Binding, "bridge-delete", res)
	}
	applied(w, res, err, http.StatusOK)
}

func (a *bridgesAPI) reapply(w http.ResponseWriter, r *http.Request) {
	if !mayChange(w, r) {
		return
	}
	res, err := a.b.Reapply(r.Context(), r.PathValue("id"))
	if res != nil {
		a.written(r, res.Plan.Binding, "bridge", res)
	}
	applied(w, res, err, http.StatusOK)
}

func (a *bridgesAPI) press(w http.ResponseWriter, r *http.Request) {
	if !mayChange(w, r) {
		return
	}
	var b struct {
		Direction string `json:"direction"`
		Datapoint string `json:"datapoint"`
	}
	if !decodeBody(w, r, &b) {
		return
	}
	if b.Direction != "up" && b.Direction != "down" {
		addonkit.WriteError(w, http.StatusBadRequest, "invalid", "direction is up or down")
		return
	}
	if err := a.b.TestPress(r.Context(), r.PathValue("id"), b.Direction, b.Datapoint); err != nil {
		if errors.Is(err, bservice.ErrNotFound) {
			bridgeFail(w, err)
			return
		}
		addonkit.WriteError(w, http.StatusUnprocessableEntity, "invalid", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// importLongpressdim takes over ccu-addon-longpressdim's bindings, as the page read them from
// longpressdim's own API with the user's session ({"bindings": [...]}, its answer as it is).
func (a *bridgesAPI) importLongpressdim(w http.ResponseWriter, r *http.Request) {
	if !mayChange(w, r) {
		return
	}
	var in struct {
		Bindings []model.Binding `json:"bindings"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	res, err := a.b.ImportLongpressdim(r.Context(), in.Bindings)
	if err != nil {
		bridgeFail(w, err)
		return
	}
	for _, x := range res {
		if x.State == bservice.ImportTaken {
			if v, ok := a.b.Binding(r.Context(), x.ID); ok {
				a.written(r, v.Binding, "bridge-import", nil)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": res})
}

// activate lets the relay take an imported bridge's presses; the page asks for it once
// ccu-addon-longpressdim no longer answers.
func (a *bridgesAPI) activate(w http.ResponseWriter, r *http.Request) {
	if !mayChange(w, r) {
		return
	}
	v, err := a.b.Activate(r.Context(), r.PathValue("id"))
	if err != nil {
		bridgeFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}
