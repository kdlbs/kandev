package models

// TaskListParams describes one workspace task-list query. Empty ID slices do
// not constrain their dimension; IDs within a slice combine with OR and the
// dimensions combine with AND.
type TaskListParams struct {
	WorkspaceID         string
	WorkflowIDs         []string
	RepositoryIDs       []string
	Query               string
	Page                int
	PageSize            int
	Sort                string
	IncludeArchived     bool
	IncludeEphemeral    bool
	OnlyEphemeral       bool
	ExcludeConfig       bool
	OnlyArchived        bool
	CommandPanelVisible bool
}
