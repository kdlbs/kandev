package models

import "time"

// InboxUpdateCandidate is one non-archived task's most recent completed turn
// in the update window. The inbox service applies the shared unread rule.
type InboxUpdateCandidate struct {
	TaskID      string
	TaskTitle   string
	SessionID   string
	AgentName   string
	TurnID      string
	CompletedAt time.Time
}

type ListInboxUpdateCandidatesOptions struct {
	WorkspaceID string
	Since       time.Time
	Limit       int
}
