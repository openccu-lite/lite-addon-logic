package assistant

// Notes are the memory notes (task 81).
type Notes struct{}

// NoteEvent is a note written or forgotten.
type NoteEvent struct {
	ID string `json:"id"`
}

// Prompt answers the notes for the prompt.
func (n *Notes) Prompt() string { return "" }

func noteTools() map[string]*tool { return map[string]*tool{} }
