package models

// PRInboxTaskState is the task-owned eligibility projection for linked PR work.
type PRInboxTaskState struct {
	TaskID       string
	WorkspaceID  string
	Title        string
	Archived     bool
	Ephemeral    bool
	Running      bool
	FixSessionID string
}
