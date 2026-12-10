package assistant

// Drafts hold the proposals (task 79).
type Drafts struct{}

// DraftView is a proposal as the page shows it.
type DraftView struct {
	ID string `json:"id"`
}

func proposalTools() map[string]*tool { return map[string]*tool{} }
