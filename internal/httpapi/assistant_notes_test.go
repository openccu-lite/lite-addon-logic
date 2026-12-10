package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/openccu-lite/lite-addon-logic/internal/assistant"
)

func TestAssistantNoteRoutes(t *testing.T) {
	e := newAssistantEnv(t, "")
	e.configure()
	out := e.want(http.StatusOK, "", "GET", "assistant/notes", nil)
	if len(out["notes"].([]any)) != 0 || out["max"] != float64(assistant.MaxNotes) || out["max_length"] != float64(assistant.MaxNoteLen) {
		t.Fatalf("empty: %v", out)
	}
	e.want(http.StatusBadRequest, "", "POST", "assistant/notes", "x")
	e.want(http.StatusUnprocessableEntity, assistant.CodeInvalid, "POST", "assistant/notes", map[string]any{"text": "siehe https://example.org"})
	n1 := e.want(http.StatusCreated, "", "POST", "assistant/notes", map[string]any{"text": "Der Flur heißt Diele."})["note"].(map[string]any)
	if n1["id"] != "n1" || n1["by"] != assistant.ByPerson {
		t.Fatalf("added: %v", n1)
	}
	// edit
	e.want(http.StatusBadRequest, "", "PUT", "assistant/notes/n1", "x")
	e.want(http.StatusNotFound, assistant.CodeNotFound, "PUT", "assistant/notes/n9", map[string]any{"text": "x"})
	e.want(http.StatusUnprocessableEntity, assistant.CodeInvalid, "PUT", "assistant/notes/n1", map[string]any{"text": " "})
	if got := e.want(http.StatusOK, "", "PUT", "assistant/notes/n1", map[string]any{"text": "Der Flur heißt im Haus Diele."})["note"].(map[string]any); got["text"] != "Der Flur heißt im Haus Diele." {
		t.Fatalf("edited: %v", got)
	}
	// delete, and Undo of a forgotten note puts it back as it was
	if status, _ := e.do("DELETE", "assistant/notes/n1", nil); status != http.StatusNoContent {
		t.Fatalf("delete: %d", status)
	}
	e.want(http.StatusNotFound, assistant.CodeNotFound, "DELETE", "assistant/notes/n1", nil)
	back := e.want(http.StatusCreated, "", "POST", "assistant/notes", map[string]any{"note": map[string]any{"id": "n1", "text": "Der Flur heißt im Haus Diele.", "by": "assistant"}})["note"].(map[string]any)
	if back["id"] != "n1" || back["by"] != assistant.ByAssistant {
		t.Fatalf("restored: %v", back)
	}
	e.want(http.StatusUnprocessableEntity, assistant.CodeInvalid, "POST", "assistant/notes", map[string]any{"note": map[string]any{"id": "n1", "text": "x"}})
	// delete all
	if status, _ := e.do("DELETE", "assistant/notes", nil); status != http.StatusNoContent {
		t.Fatalf("clear: %d", status)
	}
	if out := e.want(http.StatusOK, "", "GET", "assistant/notes", nil); len(out["notes"].([]any)) != 0 {
		t.Fatalf("after clear: %v", out)
	}
}

func TestAssistantNoteRoutesRefused(t *testing.T) {
	// an API token is refused
	e := newAssistantEnv(t, "token-1")
	e.want(http.StatusForbidden, "session-only", "GET", "assistant/notes", nil)
	// an assistant that keeps no notes
	x := &assistantAPI{a: assistant.New(assistant.Options{Settings: assistant.OpenSettings(t.TempDir(), nil)})}
	for _, h := range []http.HandlerFunc{x.notes, x.addNote, x.editNote, x.removeNote, x.clearNotes} {
		w := httptest.NewRecorder()
		h(w, httptest.NewRequest("GET", "/", nil))
		if w.Code != http.StatusNotFound {
			t.Fatalf("no notes: %d", w.Code)
		}
	}
}
