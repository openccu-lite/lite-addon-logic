package httpapi

import (
	"compress/gzip"
	"context"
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
}

type linksAPI struct {
	l Links
}

func (a *linksAPI) routes(mux *http.ServeMux) {
	handle(mux, "GET /api/v1/links", a.list)
	handle(mux, "POST /api/v1/links/reload", a.reload)
	handle(mux, "GET /api/v1/links/candidates", a.candidates)
	handle(mux, "GET /api/v1/links/{iface}/{sender}/{receiver}", a.link)
	handle(mux, "GET /api/v1/outputs", a.outputs)
	handle(mux, "GET /api/v1/outputs/{iface}/{id}", a.output)
}

func lang(r *http.Request) string {
	if l := r.URL.Query().Get("lang"); l == "en" {
		return "en"
	}
	return "de"
}

// linksFail answers an error of the reader.
func linksFail(w http.ResponseWriter, err error) {
	if errors.Is(err, links.ErrNotFound) {
		addonkit.WriteError(w, http.StatusNotFound, "not-found", "no such link, channel or output")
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
	writeJSON(w, http.StatusOK, out)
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
