package models

// WorkflowSyncBlockerTask is the minimal live task projection used to render
// Workflows settings sync blockers. It carries only identity and the current
// title; nothing here is stored with the sync status.
type WorkflowSyncBlockerTask struct {
	ID         string
	WorkflowID string
	Title      string
}
