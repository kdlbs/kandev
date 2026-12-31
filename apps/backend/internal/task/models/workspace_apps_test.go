package models

import "testing"

func TestWorkspaceKanbanOff(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name          string
		officeID      string
		preferences   *WorkspaceAppPreferences
		officeEnabled bool
		want          bool
	}{
		{"office bound, office off, runtime on", "wf-office", &WorkspaceAppPreferences{Enabled: map[string]bool{OfficeAppID: false}}, true, true},
		{"office bound, office on, runtime on", "wf-office", &WorkspaceAppPreferences{Enabled: map[string]bool{OfficeAppID: true}}, true, false},
		{"office bound, no preferences, runtime on", "wf-office", nil, true, false},
		{"office bound, office off, runtime off ignores office switch", "wf-office", &WorkspaceAppPreferences{Enabled: map[string]bool{OfficeAppID: false}}, false, false},
		{"office bound, kanban off, runtime off keeps legacy switch", "wf-office", &WorkspaceAppPreferences{Enabled: map[string]bool{KanbanAppID: false}}, false, true},
		{"ordinary, kanban off", "", &WorkspaceAppPreferences{Enabled: map[string]bool{KanbanAppID: false}}, true, true},
		{"ordinary, kanban on", "", &WorkspaceAppPreferences{Enabled: map[string]bool{KanbanAppID: true}}, true, false},
		{"ordinary, no preferences", "", nil, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			workspace := &Workspace{OfficeWorkflowID: tc.officeID, AppPreferences: tc.preferences}
			if got := workspace.KanbanOff(tc.officeEnabled); got != tc.want {
				t.Fatalf("KanbanOff(%v) = %v, want %v", tc.officeEnabled, got, tc.want)
			}
		})
	}
}
