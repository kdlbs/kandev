package models

import "time"

// WorkspaceWaitingCounts contains recorded task counts for one workspace.
type WorkspaceWaitingCounts struct {
	Input int
	WIP   int
}

// WorkspaceOverviewTask is one recorded task and its highest-priority wait reason.
type WorkspaceOverviewTask struct {
	ID           string    `json:"task_id" db:"id"`
	Title        string    `json:"title" db:"title"`
	State        string    `json:"state" db:"state"`
	StepID       string    `json:"step_id" db:"step_id"`
	StageType    string    `json:"stage_type" db:"stage_type"`
	SessionState string    `json:"session_state" db:"session_state"`
	WaitReason   *string   `json:"wait_reason,omitempty" db:"-"`
	UpdatedAt    time.Time `json:"updated_at" db:"updated_at"`
}

// WorkspaceOverviewTasks contains one page of tasks and its filtered total.
type WorkspaceOverviewTasks struct {
	Kind        string                  `json:"kind"`
	Filter      string                  `json:"filter"`
	Total       int                     `json:"total"`
	Truncated   bool                    `json:"truncated"`
	GeneratedAt time.Time               `json:"generated_at"`
	Tasks       []WorkspaceOverviewTask `json:"tasks"`
}
