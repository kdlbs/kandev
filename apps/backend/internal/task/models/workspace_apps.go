package models

import "time"

const (
	KanbanAppID = "kanban"
	OfficeAppID = "office"
)

// WorkspaceAppPreferences stores sparse workspace overrides.
type WorkspaceAppPreferences struct {
	Enabled map[string]bool `json:"enabled,omitempty"`
	Home    string          `json:"home,omitempty"`
	// OfficeResumedAt records when Office was last switched back on. Schedule
	// slots older than it fell inside the off period and are never run.
	OfficeResumedAt *time.Time `json:"office_resumed_at,omitempty"`
}

// OfficeApp is the saved state the Office background work gates read.
type OfficeApp struct {
	Off       bool
	ResumedAt time.Time
}

// OfficeApp projects the stored preferences. Office is on unless a workspace
// explicitly switched it off.
func (p *WorkspaceAppPreferences) OfficeApp() OfficeApp {
	var app OfficeApp
	if p == nil {
		return app
	}
	if enabled, set := p.Enabled[OfficeAppID]; set {
		app.Off = !enabled
	}
	if p.OfficeResumedAt != nil {
		app.ResumedAt = *p.OfficeResumedAt
	}
	return app
}

type WorkspaceAppPreferencesPatch struct {
	Enabled map[string]*bool `json:"enabled,omitempty"`
	Home    *string          `json:"home,omitempty"`
}

func (w *Workspace) IsKanbanEligible(officeEnabled bool) bool {
	return !officeEnabled || w.OfficeWorkflowID == ""
}

// KanbanOff reports whether the workspace's app is switched off: Office off
// for an Office-bound workspace while the Office runtime is available, or
// Kanban off otherwise.
func (w *Workspace) KanbanOff(officeEnabled bool) bool {
	if w.AppPreferences == nil {
		return false
	}
	if !w.IsKanbanEligible(officeEnabled) {
		return w.AppPreferences.OfficeApp().Off
	}
	enabled, set := w.AppPreferences.Enabled[KanbanAppID]
	return set && !enabled
}
