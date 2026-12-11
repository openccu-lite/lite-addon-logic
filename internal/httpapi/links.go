package httpapi

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"

	"github.com/openccu-lite/lite-addon-logic/internal/links"
)

// Links is what the link routes ask: the reader of internal/links (an interface, so the tests
// can stand in for it).
type Links interface {
	List(ctx context.Context, q links.Query) (*links.List, error)
	Link(ctx context.Context, iface, sender, receiver, lang string) (*links.Detail, error)
	Candidates(ctx context.Context, channel string, asSender bool, lang string) ([]links.Candidate, error)
	Outputs(ctx context.Context, device string) ([]links.OutputRef, error)
	Output(ctx context.Context, iface, id, lang string) (*links.Output, error)
	Refresh(ctx context.Context, iface string) error
	Senders(ctx context.Context, lang string) ([]links.Candidate, error)
	Draft(ctx context.Context, iface, sender, receiver, lang string) (*links.Detail, error)
	Check(ctx context.Context, plan links.Plan) (links.Plan, error)
	Apply(ctx context.Context, plan links.Plan, who string) (*links.Result, error)
	Remove(ctx context.Context, iface, sender, receiver, who string) (*links.Snapshot, error)
	Test(ctx context.Context, iface, sender, receiver string, long bool) error
	// the assistant's (task 87): what two channels can be, a proposal's plan
	PairOf(ctx context.Context, sender, receiver, lang string) (*links.Pair, error)
	Compose(ctx context.Context, iface, revision string, changes []links.Change, lang string) (*links.Composed, error)
	// config pending, live (task 98)
	Pending(ctx context.Context, devices []string) ([]links.PendingDevice, error)
}

// Journal is the link journal (links.Journal).
type Journal interface {
	List(q links.JournalQuery) ([]links.Entry, error)
}

type linksAPI struct {
	l       Links
	journal Journal
}

func (a *linksAPI) routes(mux *http.ServeMux) {
	handleOpen(mux, "GET /api/v1/links", a.list)
	handleOpen(mux, "POST /api/v1/links/reload", a.reload)
	handleOpen(mux, "GET /api/v1/links/candidates", a.candidates)
	handleOpen(mux, "GET /api/v1/links/{iface}/{sender}/{receiver}", a.link)
	handleOpen(mux, "GET /api/v1/links/senders", a.senders)
	handleOpen(mux, "GET /api/v1/links/draft", a.draft)
	handleOpen(mux, "GET /api/v1/links/journal", a.journalList)
	handleOpen(mux, "GET /api/v1/links/pending", a.pending)
	handleOpen(mux, "POST /api/v1/links/plan", a.plan)
	handleOpen(mux, "POST /api/v1/links/apply", a.apply)
	handleOpen(mux, "POST /api/v1/links/compose", a.compose)
	handleOpen(mux, "DELETE /api/v1/links/{iface}/{sender}/{receiver}", a.remove)
	handleOpen(mux, "POST /api/v1/links/{iface}/{sender}/{receiver}/test", a.test)
	handleOpen(mux, "GET /api/v1/outputs", a.outputs)
	handleOpen(mux, "GET /api/v1/outputs/{iface}/{id}", a.output)
}

func lang(r *http.Request) string {
	if l := r.URL.Query().Get("lang"); l == "en" {
		return "en"
	}
	return "de"
}

// linksFail answers an error of the reader.
func linksFail(w http.ResponseWriter, err error) {
	var check *links.CheckError
	var compose *links.ComposeError
	switch {
	case errors.As(err, &compose):
		addonkit.WriteError(w, http.StatusUnprocessableEntity, "invalid", compose.Msg)
		return
	case errors.Is(err, links.ErrNotFound):
		addonkit.WriteError(w, http.StatusNotFound, "not-found", "no such link, channel or output")
		return
	case errors.Is(err, links.ErrChanged):
		addonkit.WriteError(w, http.StatusConflict, "changed", err.Error())
		return
	case errors.Is(err, links.ErrNoPair):
		addonkit.WriteError(w, http.StatusUnprocessableEntity, "invalid", err.Error())
		return
	case errors.As(err, &check):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "invalid", "message": check.Error(), "problems": check.Problems})
		return
	}
	addonkit.WriteError(w, http.StatusBadGateway, "system", "the system did not answer: "+err.Error())
}

// list is the link list: every link, or a device's (?device=Interface/ADDRESS), or the links into
// some channels (?receiver=Interface/ADDRESS:CH, repeated).
func (a *linksAPI) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	out, err := a.l.List(r.Context(), links.Query{Lang: lang(r), Device: q.Get("device"), Receivers: q["receiver"]})
	if err != nil {
		linksFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		*links.List
		// CanChange: this session may change links (configure and above).
		CanChange bool   `json:"can_change"`
		Tier      string `json:"tier"`
	}{out, canChange(r), tierOf(r)})
}

// reload reads every interface's links again (the page's "Reload").
func (a *linksAPI) reload(w http.ResponseWriter, r *http.Request) {
	if err := a.l.Refresh(r.Context(), ""); err != nil {
		linksFail(w, err)
		return
	}
	a.list(w, r)
}

// candidates are a channel's possible partners: ?sender=… its receivers, ?receiver=… its senders.
func (a *linksAPI) candidates(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	channel, asSender := q.Get("sender"), true
	if channel == "" {
		channel, asSender = q.Get("receiver"), false
	}
	if channel == "" {
		addonkit.WriteError(w, http.StatusBadRequest, "invalid", "sender or receiver is needed")
		return
	}
	out, err := a.l.Candidates(r.Context(), channel, asSender, lang(r))
	if err != nil {
		linksFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"candidates": out})
}

func (a *linksAPI) link(w http.ResponseWriter, r *http.Request) {
	out, err := a.l.Link(r.Context(), r.PathValue("iface"), r.PathValue("sender"), r.PathValue("receiver"), lang(r))
	if err != nil {
		linksFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// pending answers the configuration state of devices (?device=Interface/ADDRESS, repeated): the
// page's config-pending notice asks it every few seconds while it is shown.
func (a *linksAPI) pending(w http.ResponseWriter, r *http.Request) {
	devices := r.URL.Query()["device"]
	if len(devices) == 0 {
		addonkit.WriteError(w, http.StatusBadRequest, "invalid", "device is needed")
		return
	}
	out, err := a.l.Pending(r.Context(), devices)
	if err != nil {
		linksFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": out})
}

// outputs lists a device's outputs (?device=Interface/ADDRESS).
func (a *linksAPI) outputs(w http.ResponseWriter, r *http.Request) {
	device := r.URL.Query().Get("device")
	if device == "" {
		addonkit.WriteError(w, http.StatusBadRequest, "invalid", "device is needed")
		return
	}
	out, err := a.l.Outputs(r.Context(), device)
	if err != nil {
		linksFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"outputs": out})
}

func (a *linksAPI) output(w http.ResponseWriter, r *http.Request) {
	out, err := a.l.Output(r.Context(), r.PathValue("iface"), r.PathValue("id"), lang(r))
	if err != nil {
		linksFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// The session's tier decides what it may do with links (decided 2026-12-11): configure and above
// make, change and remove them; operate sees them and may set a virtual channel's level; read only
// sees. The kit keeps openccu-lite's tier beside its level (SessionInfo.Tier); where there is none
// (an API token, a system that answers a role only) the level stands for it: admin is administer,
// user is operate - a write never opens up by doubt.
func tierOf(r *http.Request) string {
	s := addonkit.FromRequest(r)
	if s == nil {
		// development without the session check
		return addonkit.TierAdminister
	}
	if s.Tier != "" {
		return s.Tier
	}
	switch s.Level {
	case addonkit.LevelAdmin:
		return addonkit.TierAdminister
	case addonkit.LevelUser:
		return addonkit.TierOperate
	}
	return addonkit.TierRead
}

func canChange(r *http.Request) bool {
	t := tierOf(r)
	return t == addonkit.TierAdminister || t == addonkit.TierConfigure
}

// who names the session's user for the journal.
func who(r *http.Request) string {
	if s := addonkit.FromRequest(r); s != nil {
		if s.Token != "" {
			return "token:" + s.Token
		}
		return s.User
	}
	return ""
}

// mayWrite refuses a plan this session may not apply: link, info, add, remove and rule steps need
// configure, a level operate.
func mayWrite(w http.ResponseWriter, r *http.Request, plan links.Plan) bool {
	t := tierOf(r)
	need := "operate"
	for _, s := range plan.Steps {
		if s.Op != "level" {
			need = "configure"
		}
	}
	ok := t == "administer" || t == "configure" || (need == "operate" && t == "operate")
	if !ok {
		addonkit.WriteError(w, http.StatusForbidden, "forbidden", "changing direct links needs the level "+need+"; this session has "+t)
	}
	return ok
}

// senders are the channels that can send to a link.
func (a *linksAPI) senders(w http.ResponseWriter, r *http.Request) {
	out, err := a.l.Senders(r.Context(), lang(r))
	if err != nil {
		linksFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"senders": out})
}

// draft is a link not made yet (?iface=&sender=&receiver=): what the editor needs to offer its
// profiles; a pair that is linked answers its link.
func (a *linksAPI) draft(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("iface") == "" || q.Get("sender") == "" || q.Get("receiver") == "" {
		addonkit.WriteError(w, http.StatusBadRequest, "invalid", "iface, sender and receiver are needed")
		return
	}
	out, err := a.l.Draft(r.Context(), q.Get("iface"), q.Get("sender"), q.Get("receiver"), lang(r))
	if err != nil {
		linksFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func readPlan(w http.ResponseWriter, r *http.Request) (links.Plan, bool) {
	var plan links.Plan
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&plan); err != nil || plan.Interface == "" {
		addonkit.WriteError(w, http.StatusBadRequest, "invalid", "a plan is {interface, revision?, steps}")
		return plan, false
	}
	return plan, true
}

// plan checks a plan and answers it as it would be written; nothing is written.
func (a *linksAPI) plan(w http.ResponseWriter, r *http.Request) {
	plan, ok := readPlan(w, r)
	if !ok {
		return
	}
	out, err := a.l.Check(r.Context(), plan)
	if err != nil {
		linksFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"plan": out, "can_change": canChange(r)})
}

// composeRequest is what the output view asks of compose: changes at the level of a rule, a
// move or a profile, against the link list it read.
type composeRequest struct {
	Interface string         `json:"interface"`
	Revision  string         `json:"revision"`
	Changes   []links.Change `json:"changes"`
}

// compose turns changes (a rule, the device's keys moved from A to C) into the plan that makes
// them, the plan that undoes them, the changes in words, the warnings and the truth table -
// the assistant's proposals' code path. Nothing is written; apply writes the plan.
func (a *linksAPI) compose(w http.ResponseWriter, r *http.Request) {
	var req composeRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil || req.Interface == "" || len(req.Changes) == 0 {
		addonkit.WriteError(w, http.StatusBadRequest, "invalid", "compose takes {interface, revision, changes}")
		return
	}
	if !mayWrite(w, r, links.Plan{Steps: []links.Step{{Op: "master"}}}) {
		return
	}
	out, err := a.l.Compose(r.Context(), req.Interface, req.Revision, req.Changes, lang(r))
	if err != nil {
		linksFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// apply applies a plan and answers what became of each step.
func (a *linksAPI) apply(w http.ResponseWriter, r *http.Request) {
	plan, ok := readPlan(w, r)
	if !ok || !mayWrite(w, r, plan) {
		return
	}
	out, err := a.l.Apply(r.Context(), plan, who(r))
	if err != nil {
		linksFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// remove removes a link and answers what it was, with the plan that makes it again.
func (a *linksAPI) remove(w http.ResponseWriter, r *http.Request) {
	if !mayWrite(w, r, links.Plan{Steps: []links.Step{{Op: "remove"}}}) {
		return
	}
	out, err := a.l.Remove(r.Context(), r.PathValue("iface"), r.PathValue("sender"), r.PathValue("receiver"), who(r))
	if err != nil {
		linksFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// test lets the receiver act as on a key press of the sender ({long: true} for a long one).
func (a *linksAPI) test(w http.ResponseWriter, r *http.Request) {
	if !mayWrite(w, r, links.Plan{Steps: []links.Step{{Op: "link"}}}) {
		return
	}
	var body struct {
		Long bool `json:"long"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&body)
	if err := a.l.Test(r.Context(), r.PathValue("iface"), r.PathValue("sender"), r.PathValue("receiver"), body.Long); err != nil {
		linksFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// journalList is the link journal, newest first (?iface=&sender=&receiver=&limit=).
func (a *linksAPI) journalList(w http.ResponseWriter, r *http.Request) {
	if a.journal == nil {
		writeJSON(w, http.StatusOK, map[string]any{"entries": []links.Entry{}})
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	out, err := a.journal.List(links.JournalQuery{Interface: q.Get("iface"), Sender: q.Get("sender"), Receiver: q.Get("receiver"), Limit: limit})
	if err != nil {
		addonkit.WriteError(w, http.StatusInternalServerError, "failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": out})
}

// deviceData serves homematic-device-config's data files to the page's engine from dir: each is
// kept compressed (name.json.gz) and sent so to a browser that takes gzip, which every one does.
// Only what is asked for is sent - the profiles of a receiver type when a link of it is shown.
func deviceData(dir, version string) http.HandlerFunc {
	started := strconv.FormatInt(time.Now().Unix(), 36)
	return func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("path")
		if name == "" || path.Clean(name) != name || strings.HasPrefix(name, "/") || strings.Contains(name, "..") || !strings.HasSuffix(name, ".json") {
			http.NotFound(w, r)
			return
		}
		full := filepath.Join(dir, filepath.FromSlash(name))
		gz, gerr := os.Open(full + ".gz")
		plain, perr := os.Open(full)
		if gerr != nil && perr != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("ETag", `"`+version+"-"+started+`"`)
		if r.Header.Get("If-None-Match") == w.Header().Get("ETag") {
			closeAll(gz, plain)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		switch {
		case gerr == nil && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip"):
			w.Header().Set("Content-Encoding", "gzip")
			w.Header().Set("Vary", "Accept-Encoding")
			_, _ = io.Copy(w, gz)
		case gerr == nil:
			zr, err := gzip.NewReader(gz)
			if err != nil {
				addonkit.WriteError(w, http.StatusInternalServerError, "failed", err.Error())
				break
			}
			_, _ = io.Copy(w, zr)
		default:
			_, _ = io.Copy(w, plain)
		}
		closeAll(gz, plain)
	}
}

func closeAll(files ...*os.File) {
	for _, f := range files {
		if f != nil {
			_ = f.Close()
		}
	}
}

// DeviceDataFS is the directory deviceData serves, as the Go port reads it.
func DeviceDataFS(www string) fs.FS { return os.DirFS(filepath.Join(www, "hdc")) }
