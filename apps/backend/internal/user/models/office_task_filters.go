package models

// OfficeTaskFilters stores a user's task filters for one Office workspace.
type OfficeTaskFilters struct {
	Statuses    []string `json:"statuses,omitempty"`
	Priorities  []string `json:"priorities,omitempty"`
	AssigneeIDs []string `json:"assignee_ids,omitempty"`
	ProjectIDs  []string `json:"project_ids,omitempty"`
}

// OfficeTaskFiltersPatch changes only the supplied fields for one workspace.
type OfficeTaskFiltersPatch struct {
	WorkspaceID    string    `json:"workspace_id"`
	Statuses       *[]string `json:"statuses,omitempty"`
	Priorities     *[]string `json:"priorities,omitempty"`
	AssigneeIDs    *[]string `json:"assignee_ids,omitempty"`
	ProjectIDs     *[]string `json:"project_ids,omitempty"`
	ImportIfAbsent bool      `json:"import_if_absent,omitempty"`
}
