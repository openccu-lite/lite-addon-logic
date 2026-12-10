package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"

	"github.com/openccu-lite/lite-addon-logic/internal/assistant"
	"github.com/openccu-lite/lite-addon-logic/internal/llm"
	"github.com/openccu-lite/lite-addon-logic/internal/model"
	"github.com/openccu-lite/lite-addon-logic/internal/service"
)

// The assistant's routes: its settings, the connection test and model list, and the
// conversations - a message starts a turn in the daemon (202), its steps are read as events,
// as a server-sent event stream or (without Accept: text/event-stream) as a long poll. Only a
// person's session may use them: an API token is refused, so a leaked automation token cannot
// spend money.

// LongPoll is how long the events route waits for something new without a stream.
var LongPoll = 25 * time.Second

type assistantAPI struct {
	a   *assistant.Assistant
	svc *service.Service
}

// NewAssistantBackend makes the tools' view of the service and the system.
func NewAssistantBackend(o Options) assistant.Backend {
	return &assistantBackend{svc: o.Service, sys: o.System}
}

// Installation answers the prompt's lines about this system.
func Installation(b assistant.Backend) func() string {
	if ab, ok := b.(*assistantBackend); ok {
		return ab.installation
	}
	return nil
}

func (x *assistantAPI) routes(api *http.ServeMux) {
	handle(api, "GET /api/v1/assistant/config", x.config)
	handle(api, "PUT /api/v1/assistant/config", x.setConfig)
	handle(api, "POST /api/v1/assistant/models", x.models)
	handle(api, "POST /api/v1/assistant/test", x.test)
	handle(api, "GET /api/v1/assistant/prompt", x.prompt)
	handle(api, "GET /api/v1/assistant/conversations", x.list)
	handle(api, "POST /api/v1/assistant/conversations", x.create)
	handle(api, "GET /api/v1/assistant/conversations/{id}", x.get)
	handle(api, "DELETE /api/v1/assistant/conversations/{id}", x.remove)
	handle(api, "POST /api/v1/assistant/conversations/{id}/messages", x.send)
	handle(api, "POST /api/v1/assistant/conversations/{id}/cancel", x.cancel)
	handle(api, "PUT /api/v1/assistant/conversations/{id}/auto-apply", x.autoApply)
	handle(api, "GET /api/v1/assistant/conversations/{id}/events", x.events)
	x.draftRoutes(api)
	x.noteRoutes(api)
}

// person refuses an API token; false means the answer is written.
func person(w http.ResponseWriter, r *http.Request) bool {
	if s := addonkit.FromRequest(r); s != nil && s.Token != "" {
		addonkit.WriteError(w, http.StatusForbidden, "session-only", "the assistant is for a person's session, not for an API token")
		return false
	}
	return true
}

// assistantFail answers an error of the assistant or its settings.
func assistantFail(w http.ResponseWriter, err error) {
	var ae *assistant.Error
	var ce *assistant.ConfigError
	var le *llm.Error
	switch {
	case errors.As(err, &ae):
		status := map[string]int{assistant.CodeNotFound: http.StatusNotFound, assistant.CodeBusy: http.StatusConflict, assistant.CodeNotReady: http.StatusConflict,
			assistant.CodeFull: http.StatusConflict, assistant.CodeState: http.StatusConflict, assistant.CodeLimit: http.StatusTooManyRequests}[ae.Code]
		if status == 0 {
			status = http.StatusUnprocessableEntity
		}
		addonkit.WriteError(w, status, ae.Code, ae.Msg)
	case errors.As(err, &ce):
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "invalid", "field": ce.Field, "message": ce.Msg})
	case errors.As(err, &le):
		addonkit.WriteError(w, http.StatusBadGateway, le.Code, le.Msg)
	default:
		addonkit.WriteError(w, http.StatusInternalServerError, "failed", err.Error())
	}
}

func (x *assistantAPI) config(w http.ResponseWriter, r *http.Request) {
	if !person(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, x.a.Settings().View())
}

func (x *assistantAPI) setConfig(w http.ResponseWriter, r *http.Request) {
	if !person(w, r) {
		return
	}
	var in assistant.ConfigInput
	if !body(w, r, &in) {
		return
	}
	if err := x.a.Settings().Set(in); err != nil {
		assistantFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, x.a.Settings().View())
}

func (x *assistantAPI) provider(w http.ResponseWriter, r *http.Request) (llm.Provider, assistant.ProviderConfig, bool) {
	var in struct {
		Provider assistant.ProviderInput `json:"provider"`
	}
	if !body(w, r, &in) {
		return nil, assistant.ProviderConfig{}, false
	}
	p, err := x.a.Settings().Resolve(in.Provider)
	if err != nil {
		assistantFail(w, err)
		return nil, p, false
	}
	prov, err := x.a.NewProvider(p)
	if err != nil {
		assistantFail(w, err)
		return nil, p, false
	}
	return prov, p, true
}

func (x *assistantAPI) models(w http.ResponseWriter, r *http.Request) {
	if !person(w, r) {
		return
	}
	prov, _, ok := x.provider(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	ms, err := prov.Models(ctx)
	if err != nil {
		assistantFail(w, err)
		return
	}
	if ms == nil {
		ms = []llm.Model{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": ms})
}

// test sends one tiny request with one tool and says what failed: the address, the key, the
// model, tool support.
func (x *assistantAPI) test(w http.ResponseWriter, r *http.Request) {
	if !person(w, r) {
		return
	}
	prov, p, ok := x.provider(w, r)
	if !ok {
		return
	}
	res := x.a.Test(r.Context(), prov, p)
	writeJSON(w, http.StatusOK, res)
}

func (x *assistantAPI) prompt(w http.ResponseWriter, r *http.Request) {
	if !person(w, r) {
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(x.a.Prompt(r.URL.Query().Get("lang"))))
}

func (x *assistantAPI) list(w http.ResponseWriter, r *http.Request) {
	if !person(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversations": x.a.List(), "ready": x.a.Settings().Ready()})
}

func (x *assistantAPI) create(w http.ResponseWriter, r *http.Request) {
	if !person(w, r) {
		return
	}
	var in struct {
		Provider string `json:"provider"`
		Lang     string `json:"lang"`
	}
	if !body(w, r, &in) {
		return
	}
	c, err := x.a.Create(author(r).Name, in.Provider, in.Lang)
	if err != nil {
		assistantFail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, x.a.View(c))
}

func (x *assistantAPI) conv(w http.ResponseWriter, r *http.Request) (*assistant.Conversation, bool) {
	if !person(w, r) {
		return nil, false
	}
	c, err := x.a.Get(r.PathValue("id"))
	if err != nil {
		assistantFail(w, err)
		return nil, false
	}
	return c, true
}

func (x *assistantAPI) get(w http.ResponseWriter, r *http.Request) {
	if c, ok := x.conv(w, r); ok {
		writeJSON(w, http.StatusOK, x.a.View(c))
	}
}

func (x *assistantAPI) remove(w http.ResponseWriter, r *http.Request) {
	if !person(w, r) {
		return
	}
	if err := x.a.Delete(r.PathValue("id")); err != nil {
		assistantFail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (x *assistantAPI) send(w http.ResponseWriter, r *http.Request) {
	c, ok := x.conv(w, r)
	if !ok {
		return
	}
	var in struct {
		Text    string `json:"text"`
		Context struct {
			assistant.Context
			// DraftProgram is the program editor's unsaved draft as the page holds it; it reaches
			// the model as the YAML its file would have (the source editor sends Draft as text).
			DraftProgram *model.Program `json:"draft_program,omitempty"`
		} `json:"context"`
	}
	if !body(w, r, &in) {
		return
	}
	cx := in.Context.Context
	if d := in.Context.DraftProgram; d != nil && cx.Draft == "" && x.svc != nil {
		cx.Draft = string(x.svc.EncodeProgram(d))
	}
	if err := x.a.Send(c, in.Text, cx); err != nil {
		assistantFail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, x.a.View(c))
}

func (x *assistantAPI) cancel(w http.ResponseWriter, r *http.Request) {
	if c, ok := x.conv(w, r); ok {
		c.Stop()
		writeJSON(w, http.StatusOK, x.a.View(c))
	}
}

func (x *assistantAPI) autoApply(w http.ResponseWriter, r *http.Request) {
	c, ok := x.conv(w, r)
	if !ok {
		return
	}
	var in struct {
		On bool `json:"on"`
	}
	if !body(w, r, &in) {
		return
	}
	c.SetAutoApply(in.On)
	writeJSON(w, http.StatusOK, x.a.View(c))
}

// events answers the events after ?after=n: as a stream while a turn runs (the stream ends
// with the turn), or as one JSON answer that waits up to LongPoll for something new.
func (x *assistantAPI) events(w http.ResponseWriter, r *http.Request) {
	c, ok := x.conv(w, r)
	if !ok {
		return
	}
	after := 0
	if s := r.URL.Query().Get("after"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 {
			addonkit.WriteError(w, http.StatusBadRequest, "invalid", "after is the number of an event")
			return
		}
		after = n
	}
	if id := r.Header.Get("Last-Event-ID"); id != "" {
		if n, err := strconv.Atoi(id); err == nil && n > after {
			after = n
		}
	}
	if !strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
		ctx, cancel := context.WithTimeout(r.Context(), LongPoll)
		defer cancel()
		evs, running := c.Events(ctx, after, true)
		if evs == nil {
			evs = []assistant.Event{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"events": evs, "running": running})
		return
	}
	fl, _ := w.(http.Flusher)
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	// lighttpd streams the answer (server.stream-response-body); this asks other proxies too
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	write := func(evs []assistant.Event) {
		for _, e := range evs {
			b, _ := json.Marshal(e)
			fmt.Fprintf(w, "id: %d\ndata: %s\n\n", e.Seq, b)
			after = e.Seq
		}
		if fl != nil {
			fl.Flush()
		}
	}
	// a comment first, so a proxy that buffers until the first bytes passes the headers on
	fmt.Fprint(w, ": stream\n\n")
	if fl != nil {
		fl.Flush()
	}
	for {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		evs, running := c.Events(ctx, after, true)
		cancel()
		write(evs)
		if r.Context().Err() != nil {
			return
		}
		if !running {
			// the rest that came with the end, then the stream ends
			rest, _ := c.Events(r.Context(), after, false)
			write(rest)
			fmt.Fprint(w, "event: end\ndata: {}\n\n")
			if fl != nil {
				fl.Flush()
			}
			return
		}
		if len(evs) == 0 {
			fmt.Fprint(w, ": keep-alive\n\n")
			if fl != nil {
				fl.Flush()
			}
		}
	}
}
