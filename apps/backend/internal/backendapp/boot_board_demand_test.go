package backendapp

import (
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	userdto "github.com/kandev/kandev/internal/user/dto"
)

func TestBootAllWorkflowsSeedsOnlyFirstDisplayedBoard(t *testing.T) {
	fixture := newJourneyReadFixture(t, 1)
	state := map[string]any{}
	builder := bootStateBuilder{p: fixture.params}
	builder.addKanbanSnapshotsState(t.Context(), state, []*models.Workflow{
		{ID: "hidden-first", Hidden: true},
		{ID: fixture.workflowID, Name: "Displayed", WorkspaceID: fixture.workspaceID},
		{ID: "offscreen", Name: "Offscreen", WorkspaceID: fixture.workspaceID},
	}, "")
	snapshots := state["kanbanMulti"].(map[string]any)["snapshots"].(map[string]any)
	if len(snapshots) != 1 || snapshots[fixture.workflowID] == nil {
		t.Fatalf("All workflows snapshots = %#v, want only first displayed board", snapshots)
	}
	if state["kanban"].(map[string]any)["workflowId"] != fixture.workflowID {
		t.Fatal("first displayed board did not seed active board context")
	}
}

func TestBootAllWorkflowsSkipsKnownEmptyBoard(t *testing.T) {
	fixture := newJourneyReadFixture(t, 1)
	state := map[string]any{
		"workflows": map[string]any{"taskWorkflowCoverage": &models.TaskWorkflowCoverage{
			WorkspaceID: fixture.workspaceID, WorkflowIDs: []string{fixture.workflowID}, Complete: true,
		}},
	}
	builder := bootStateBuilder{p: fixture.params}
	builder.addKanbanSnapshotsState(t.Context(), state, []*models.Workflow{
		{ID: "empty-first", WorkspaceID: fixture.workspaceID},
		{ID: fixture.workflowID, WorkspaceID: fixture.workspaceID},
	}, "")
	snapshots := state["kanbanMulti"].(map[string]any)["snapshots"].(map[string]any)
	if len(snapshots) != 1 || snapshots[fixture.workflowID] == nil {
		t.Fatalf("snapshots = %#v, want only first nonempty displayed board", snapshots)
	}
}

func TestFirstBootBoardRetainsEmptyFallbackAndSavedColumns(t *testing.T) {
	workflows := []*models.Workflow{{ID: "first"}, {ID: "second"}, {ID: "hidden", Hidden: true}}
	for _, tc := range []struct {
		name  string
		state map[string]any
		want  string
	}{
		{"no coverage", map[string]any{}, "first"},
		{"empty coverage", map[string]any{"workflows": map[string]any{"taskWorkflowCoverage": &models.TaskWorkflowCoverage{Complete: true}}}, "first"},
		{"saved hidden columns", map[string]any{"workflows": map[string]any{"taskWorkflowCoverage": &models.TaskWorkflowCoverage{Complete: true, WorkflowIDs: []string{"second"}}}, "userSettings": map[string]any{"hiddenWorkflowStepIds": map[string][]string{"first": {"hidden-step"}}}}, "first"},
		{"auto-hidden columns", map[string]any{"workflows": map[string]any{"taskWorkflowCoverage": &models.TaskWorkflowCoverage{Complete: true, WorkflowIDs: []string{"second"}}}, "userSettings": map[string]any{"workflowIdsWithAutoHideEmptySteps": []string{"first"}}}, "first"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := firstBootBoardWorkflowID(workflows, tc.state); got != tc.want {
				t.Fatalf("workflow = %q, want %q", got, tc.want)
			}
		})
	}
}

// @covers AC-UI-BOARD-MULTI-SELECT-FILTERS-003.5
func TestBootSelectedWorkflowIDsResolvesTwoOrMoreOnly(t *testing.T) {
	workflows := []*models.Workflow{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	settings := func(workspaceID string, ids ...string) userdto.UserSettingsResponse {
		return userdto.UserSettingsResponse{Settings: userdto.UserSettingsDTO{WorkspaceID: workspaceID, WorkflowFilterIDs: ids}}
	}
	for _, tc := range []struct {
		name     string
		settings userdto.UserSettingsResponse
		has      bool
		query    string
		want     []string
	}{
		{"two selected", settings("ws", "a", "c"), true, "", []string{"a", "c"}},
		{"one selected uses today's single path", settings("ws", "a"), true, "", nil},
		{"unknown ids are dropped before counting", settings("ws", "a", "gone"), true, "", nil},
		{"route override wins", settings("ws", "a", "b"), true, "c", nil},
		{"unknown route override keeps saved selection", settings("ws", "a", "b"), true, "gone", []string{"a", "b"}},
		{"selection stored under another workspace is empty", settings("other", "a", "b"), true, "", nil},
		{"no settings", settings("ws", "a", "b"), false, "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := bootSelectedWorkflowIDs(tc.settings, tc.has, "ws", workflows, tc.query)
			if strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Fatalf("selected = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestBootSnapshotsSeedOnlyFirstSelectedWorkflow(t *testing.T) {
	fixture := newJourneyReadFixture(t, 1)
	state := map[string]any{}
	builder := bootStateBuilder{p: fixture.params}
	builder.addKanbanSnapshotsStateFor(t.Context(), state, []*models.Workflow{
		{ID: fixture.workflowID, WorkspaceID: fixture.workspaceID},
		{ID: "second", WorkspaceID: fixture.workspaceID},
		{ID: "unselected", WorkspaceID: fixture.workspaceID},
	}, "", []string{fixture.workflowID, "second"})
	snapshots := state["kanbanMulti"].(map[string]any)["snapshots"].(map[string]any)
	if len(snapshots) != 1 || snapshots[fixture.workflowID] == nil {
		t.Fatalf("snapshots = %#v, want only the first selected workflow", snapshots)
	}
	if _, ok := state["kanban"]; ok {
		t.Fatal("a multi selection must not seed a single active board")
	}
}

func TestResolvedSoleWorkflowIDIgnoresUnknownIDs(t *testing.T) {
	workflows := []*models.Workflow{{ID: "a"}, {ID: "b"}}
	settings := func(workspaceID string, ids ...string) userdto.UserSettingsResponse {
		return userdto.UserSettingsResponse{Settings: userdto.UserSettingsDTO{WorkspaceID: workspaceID, WorkflowFilterIDs: ids}}
	}
	for _, tc := range []struct {
		name     string
		settings userdto.UserSettingsResponse
		want     string
	}{
		{"one resolves beside a deleted id", settings("ws", "a", "gone"), "a"},
		{"two resolve", settings("ws", "a", "b"), ""},
		{"none resolve", settings("ws", "gone"), ""},
		{"other workspace", settings("other", "a"), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolvedSoleWorkflowID(tc.settings, true, "ws", workflows); got != tc.want {
				t.Fatalf("sole = %q, want %q", got, tc.want)
			}
		})
	}
}
