package models

import (
	"time"

	"github.com/kandev/kandev/internal/task/stepusage"
)

// WorkflowUsageQuery selects one workspace's step statistics.
type WorkflowUsageQuery struct {
	WorkspaceID  string
	RepositoryID string
	// Scope carries the range and the workflow, profile and model filters.
	Scope stepusage.Scope
	Now   time.Time
}

// NamedOption is one selectable filter value.
type NamedOption struct {
	ID   string
	Name string
}

// WorkflowUsage is the calculated report with its filter options.
type WorkflowUsage struct {
	AsOf      time.Time
	Aggregate stepusage.Aggregate
	// ExcludedCompleted counts completed tasks with no recorded completion time.
	ExcludedCompleted int
	// UnreconciledTasks are left out because their breakdown does not reconcile.
	UnreconciledTasks int
	Repositories      []NamedOption
}
