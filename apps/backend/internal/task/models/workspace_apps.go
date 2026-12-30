package models

const KanbanAppID = "kanban"

// WorkspaceAppPreferences stores sparse workspace overrides.
type WorkspaceAppPreferences struct {
	Enabled map[string]bool `json:"enabled,omitempty"`
	Home    string          `json:"home,omitempty"`
}

type WorkspaceAppPreferencesPatch struct {
	Enabled map[string]*bool `json:"enabled,omitempty"`
	Home    *string          `json:"home,omitempty"`
}

func (w *Workspace) IsKanbanEligible(officeEnabled bool) bool {
	return !officeEnabled || w.OfficeWorkflowID == ""
}

// KanbanOff preserves legacy Office routing for a bound Office workspace.
func (w *Workspace) KanbanOff(officeEnabled bool) bool {
	if !w.IsKanbanEligible(officeEnabled) || w.AppPreferences == nil {
		return false
	}
	enabled, set := w.AppPreferences.Enabled[KanbanAppID]
	return set && !enabled
}
