package plugins

import "context"

// Draft authoring operations behind the MCP tools. The Author is verified by
// AuthorAccess before any call; implementations must only return or change
// drafts whose owner (UserID, Synthetic) and workspace match it.

// DraftCreateRequest creates one private draft from the starter recipe.
type DraftCreateRequest struct {
	RequestID string
	Title     string
	Recipe    string
	Source    *string
	DraftOnly bool
}

// DraftEdit is one exact unique replacement applied to the current draft source.
type DraftEdit struct {
	Old string `json:"old"`
	New string `json:"new"`
}

// DraftCheckRequest saves source (or targeted edits) over baseDraft and checks it.
type DraftCheckRequest struct {
	RequestID     string
	ID            string
	BaseDraft     int64
	BaseSelection uint64
	Title         string
	Source        string
	Edits         []DraftEdit
	DraftOnly     bool
}

// DraftListRequest lists the author's drafts, or one with its source.
type DraftListRequest struct {
	ID string
}

// DraftService stores and checks drafts. Results are JSON-encodable.
type DraftService interface {
	CreateDraft(ctx context.Context, author Author, request DraftCreateRequest) (any, error)
	CheckDraft(ctx context.Context, author Author, request DraftCheckRequest) (any, error)
	ListDrafts(ctx context.Context, author Author, request DraftListRequest) (any, error)
}
