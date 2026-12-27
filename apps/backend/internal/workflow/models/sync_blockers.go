package models

// SyncBlockerRef identifies one retained synced workflow that a removal
// warning is about. WarningIndex is the zero-based position of the matching
// text warning in the sync result's warning list; it is the only stable way
// to pair a group with a warning because names are not unique.
//
// The reference is persisted with the sync status. It deliberately contains
// no task data: blockers are resolved live so archived, moved or renamed tasks
// never appear stale.
type SyncBlockerRef struct {
	WorkflowID   string `json:"workflow_id"`
	SourcePath   string `json:"source_path"`
	Name         string `json:"name"`
	WarningIndex int    `json:"warning_index"`
}

// SyncBlockerGroup is a SyncBlockerRef with its current, visible blocking
// tasks. Tasks is always non-nil for a resolved group so clients can
// distinguish "no blockers left" from "not resolved".
type SyncBlockerGroup struct {
	SyncBlockerRef
	Tasks []SyncBlockerTask `json:"tasks"`
}

// SyncBlockerTask is the minimal live task identity shown in Workflows
// settings. Titles are not persisted; they are read from the current task.
type SyncBlockerTask struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}
