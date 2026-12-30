package metrics

import "context"

const MaxResourceListPageSize = 50

// ResourceSessionRow is one accessible running session shown in the manager.
type ResourceSessionRow struct {
	SessionID     string `json:"session_id"`
	TaskID        string `json:"task_id"`
	TaskTitle     string `json:"task_title"`
	SessionName   string `json:"session_name,omitempty"`
	ExecutorLabel string `json:"executor_label,omitempty"`
	ExecutorType  string `json:"executor_type,omitempty"`
	ExecutionID   string `json:"execution_id,omitempty"`
}

// ResourceSessionPage is a cursor-paged list of accessible running sessions.
type ResourceSessionPage struct {
	Sessions   []ResourceSessionRow `json:"sessions"`
	NextCursor string               `json:"next_cursor,omitempty"`
}

// ResourceListRequest is the websocket payload for system.resources.list.
type ResourceListRequest struct {
	Cursor string `json:"cursor,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

// ResourceSessionLister returns accessible running sessions without reading
// any process data or acquiring sampling leases.
type ResourceSessionLister interface {
	ListResourceSessions(ctx context.Context, cursor string, limit int) (ResourceSessionPage, error)
}
