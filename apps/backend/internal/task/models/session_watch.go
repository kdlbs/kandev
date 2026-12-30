package models

import "time"

// SessionWatchWorktree contains the repository and branch needed for PR watches.
type SessionWatchWorktree struct {
	RepositoryID   string
	WorktreeBranch string
}

// ActiveSessionMonitoring is the task-scoped snapshot used for stall classification.
type ActiveSessionMonitoring struct {
	ID        string
	TaskID    string
	State     TaskSessionState
	UpdatedAt time.Time
	Metadata  map[string]interface{}
}
