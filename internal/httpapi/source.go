package httpapi

import (
	"net/http"

	"github.com/openccu-lite/lite-addon-logic/internal/service"
)

// The program's source: its file's text, read, checked and saved by the page's source editor.
// A save goes the way of every save - read as the tree's reader reads the file, checked, the
// values asked of the system, written in the canonical form with an entry in the history - and
// names the revision it started from: a program that was saved in the meantime is not written
// over (409 "changed").

// sourceBody is what the source editor sends.
type sourceBody struct {
	Text string `json:"text"`
	// Revision is the revision of the text the editing started from (a save needs it).
	Revision string `json:"revision,omitempty"`
}

// sourceAnswer is a program's file and its revision.
type sourceAnswer struct {
	Text     string `json:"text"`
	Revision string `json:"revision"`
}

func (a *pageAPI) source(w http.ResponseWriter, r *http.Request) {
	text, revision, err := a.svc.ProgramSource(r.PathValue("key"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sourceAnswer{string(text), revision})
}

// checkSource says what is wrong with a text as the program's file; an empty list: nothing.
func (a *pageAPI) checkSource(w http.ResponseWriter, r *http.Request) {
	var in sourceBody
	if !body(w, r, &in) {
		return
	}
	_, problems, err := a.svc.CheckSource(r.PathValue("key"), []byte(in.Text))
	if err != nil {
		fail(w, err)
		return
	}
	if problems == nil {
		problems = []service.Problem{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"problems": problems})
}

func (a *pageAPI) saveSource(w http.ResponseWriter, r *http.Request) {
	var in sourceBody
	if !body(w, r, &in) {
		return
	}
	key := r.PathValue("key")
	def, problems, err := a.svc.CheckSource(key, []byte(in.Text))
	if err != nil {
		fail(w, err)
		return
	}
	if len(problems) > 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "invalid", "message": problems[0].Message, "problems": problems})
		return
	}
	if err := a.checkValues(r.Context(), def); err != nil {
		fail(w, err)
		return
	}
	p, text, err := a.svc.UpdateProgramSource(key, def, in.Revision, author(r))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"program": p, "text": string(text), "revision": service.Revision(text)})
}
