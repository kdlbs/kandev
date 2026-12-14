package models

import (
	"time"

	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

// OfficeTaskEditScope binds a board edit to the membership authorized by the run.
type OfficeTaskEditScope struct{ WorkspaceID, ProjectID string }

// TaskFieldUpdate retains request presence until the current task row is locked.
type TaskFieldUpdate struct {
	OfficeEditScope     *OfficeTaskEditScope
	ExpectedWorkspaceID string
	ExpectedUpdatedAt   *time.Time

	ExecutionGrade *string
	Title          *string
	Description    *string
	FlagNote       *string
	Priority       *string
	State          *v1.TaskState
	WorkflowStepID *string
	Position       *int
	ParentID       *string
	AssigneeUserID *string
	Metadata       map[string]interface{}
}

// TaskFieldUpdateResult captures mutation provenance before postcommit reads.
type TaskFieldUpdateResult struct {
	Task                *Task
	PriorState          v1.TaskState
	PriorWorkflowStepID string
	ParentChanged       bool
}
