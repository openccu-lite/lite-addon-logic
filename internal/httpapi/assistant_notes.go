package httpapi

import (
	"errors"
	"net/http"

	"github.com/hobbyquaker/ccu-addon-kit/go/addonkit"

	"github.com/openccu-lite/lite-addon-logic/internal/assistant"
)

// The memory notes' routes (task 81): the list Settings shows, the person's edit, delete and
// "delete all", and the Undo of a note the assistant wrote or forgot (DELETE, or POST with the
// note as it was). Only a person's session uses them.
func (x *assistantAPI) noteRoutes(api *http.ServeMux) {
	handle(api, "GET /api/v1/assistant/notes", x.notes)
	handle(api, "POST /api/v1/assistant/notes", x.addNote)
	handle(api, "PUT /api/v1/assistant/notes/{id}", x.editNote)
	handle(api, "DELETE /api/v1/assistant/notes/{id}", x.removeNote)
	handle(api, "DELETE /api/v1/assistant/notes", x.clearNotes)
}

// noteStore answers the notes, or writes that there are none on this system.
func (x *assistantAPI) noteStore(w http.ResponseWriter, r *http.Request) *assistant.Notes {
	if !person(w, r) {
		return nil
	}
	n := x.a.Notes()
	if n == nil {
		addonkit.WriteError(w, http.StatusNotFound, assistant.CodeNotFound, "this system keeps no notes of the assistant")
	}
	return n
}

func noteFail(w http.ResponseWriter, err error) {
	if errors.Is(err, assistant.ErrNoNote) {
		addonkit.WriteError(w, http.StatusNotFound, assistant.CodeNotFound, err.Error())
		return
	}
	addonkit.WriteError(w, http.StatusUnprocessableEntity, assistant.CodeInvalid, err.Error())
}

func (x *assistantAPI) notes(w http.ResponseWriter, r *http.Request) {
	if n := x.noteStore(w, r); n != nil {
		writeJSON(w, http.StatusOK, map[string]any{"notes": n.List(), "max": assistant.MaxNotes, "max_length": assistant.MaxNoteLen})
	}
}

// addNote keeps the person's note, or puts a forgotten one back as it was (note).
func (x *assistantAPI) addNote(w http.ResponseWriter, r *http.Request) {
	n := x.noteStore(w, r)
	if n == nil {
		return
	}
	var in struct {
		Text string          `json:"text"`
		Note *assistant.Note `json:"note"`
	}
	if !body(w, r, &in) {
		return
	}
	var note assistant.Note
	var err error
	if in.Note != nil {
		note, err = n.Restore(*in.Note)
	} else {
		note, err = n.Add(in.Text, assistant.ByPerson, false)
	}
	if err != nil {
		noteFail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"note": note})
}

func (x *assistantAPI) editNote(w http.ResponseWriter, r *http.Request) {
	n := x.noteStore(w, r)
	if n == nil {
		return
	}
	var in struct {
		Text string `json:"text"`
	}
	if !body(w, r, &in) {
		return
	}
	note, err := n.Edit(r.PathValue("id"), in.Text)
	if err != nil {
		noteFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"note": note})
}

func (x *assistantAPI) removeNote(w http.ResponseWriter, r *http.Request) {
	n := x.noteStore(w, r)
	if n == nil {
		return
	}
	if _, err := n.Remove(r.PathValue("id"), assistant.ByPerson); err != nil {
		noteFail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (x *assistantAPI) clearNotes(w http.ResponseWriter, r *http.Request) {
	if n := x.noteStore(w, r); n != nil {
		n.Clear()
		w.WriteHeader(http.StatusNoContent)
	}
}
