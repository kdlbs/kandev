package sqlite

import (
	"reflect"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func TestWorkspaceOverviewCountsSQLite(t *testing.T) {
	assertWorkspaceOverviewCounts(t, newRepoForEntityTests(t))
}

func TestWorkspaceOverviewCountsPostgres(t *testing.T) {
	assertWorkspaceOverviewCounts(t, openPostgresRepo(t))
}

func assertWorkspaceOverviewCounts(t *testing.T, repo *Repository) {
	t.Helper()
	seedWorkspaceOverviewCountTasks(t, repo)
	got, err := repo.CountWorkspaceWaitingInput(t.Context(), []string{"overview-counts-a", "overview-counts-b"})
	if err != nil {
		t.Fatalf("CountWorkspaceWaitingInput: %v", err)
	}
	want := map[string]int{"overview-counts-a": 2}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("workspace counts = %#v, want %#v", got, want)
	}

	empty, err := repo.CountWorkspaceWaitingInput(t.Context(), nil)
	if err != nil {
		t.Fatalf("CountWorkspaceWaitingInput with no workspaces: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("empty request returned counts %#v, want empty map", empty)
	}
}

func seedWorkspaceOverviewCountTasks(t *testing.T, repo *Repository) {
	t.Helper()
	for _, workspaceID := range []string{"overview-counts-a", "overview-counts-b", "overview-counts-other"} {
		seedWorkspace(t, repo, workspaceID)
	}
	seedWorkspaceOverviewPrimaryVariants(t, repo)
	seedWorkspaceOverviewExcludedTasks(t, repo)
}

func seedWorkspaceOverviewPrimaryVariants(t *testing.T, repo *Repository) {
	t.Helper()
	startedAt := time.Date(2026, time.December, 1, 12, 0, 0, 0, time.UTC)
	seedOverviewCountTask(t, repo, "overview-counts-normal", "overview-counts-a", "", false, false,
		v1.TaskStateInProgress,
		overviewCountSession("overview-counts-normal-primary", models.TaskSessionStateWaitingForInput, startedAt, true),
		overviewCountSession("overview-counts-normal-secondary", models.TaskSessionStateWaitingForInput, startedAt.Add(time.Minute), false),
	)
	seedOverviewCountTask(t, repo, "overview-counts-tied", "overview-counts-a", "", false, false,
		v1.TaskStateInProgress,
		overviewCountSession("overview-counts-tied-a", models.TaskSessionStateRunning, startedAt, true),
		overviewCountSession("overview-counts-tied-z", models.TaskSessionStateWaitingForInput, startedAt, true),
	)
	setOverviewCountPrimaries(t, repo, "overview-counts-tied-a", "overview-counts-tied-z")
	seedOverviewCountTask(t, repo, "overview-counts-newest", "overview-counts-a", "", false, false,
		v1.TaskStateInProgress,
		overviewCountSession("overview-counts-newest-older", models.TaskSessionStateWaitingForInput, startedAt, true),
		overviewCountSession("overview-counts-newest-newer", models.TaskSessionStateRunning, startedAt.Add(2*time.Minute), true),
	)
	setOverviewCountPrimaries(t, repo, "overview-counts-newest-older", "overview-counts-newest-newer")
	seedOverviewCountTask(t, repo, "overview-counts-secondary-only", "overview-counts-a", "", false, false,
		v1.TaskStateInProgress,
		overviewCountSession("overview-counts-secondary-primary", models.TaskSessionStateRunning, startedAt, true),
		overviewCountSession("overview-counts-secondary-waiting", models.TaskSessionStateWaitingForInput, startedAt.Add(time.Minute), false),
	)
}

func seedWorkspaceOverviewExcludedTasks(t *testing.T, repo *Repository) {
	t.Helper()
	startedAt := time.Date(2026, time.December, 1, 12, 0, 0, 0, time.UTC)
	seedOverviewCountTask(t, repo, "overview-counts-archived", "overview-counts-a", "", false, true,
		v1.TaskStateInProgress,
		overviewCountSession("overview-counts-archived-primary", models.TaskSessionStateWaitingForInput, startedAt, true),
	)
	seedOverviewCountTask(t, repo, "overview-counts-ephemeral", "overview-counts-a", "", true, false,
		v1.TaskStateInProgress,
		overviewCountSession("overview-counts-ephemeral-primary", models.TaskSessionStateWaitingForInput, startedAt, true),
	)
	seedOverviewCountTask(t, repo, "overview-counts-automation", "overview-counts-a", models.TaskOriginAutomationRun, false, false,
		v1.TaskStateInProgress,
		overviewCountSession("overview-counts-automation-primary", models.TaskSessionStateWaitingForInput, startedAt, true),
	)
	for _, terminalState := range []v1.TaskState{v1.TaskStateCompleted, v1.TaskStateCancelled, v1.TaskStateFailed} {
		taskID := "overview-counts-terminal-" + string(terminalState)
		seedOverviewCountTask(t, repo, taskID, "overview-counts-a", "", false, false,
			terminalState,
			overviewCountSession(taskID+"-primary", models.TaskSessionStateWaitingForInput, startedAt, true),
		)
	}
	seedOverviewCountTask(t, repo, "overview-counts-other-workspace", "overview-counts-other", "", false, false,
		v1.TaskStateInProgress,
		overviewCountSession("overview-counts-other-primary", models.TaskSessionStateWaitingForInput, startedAt, true),
	)
}

func seedOverviewCountTask(
	t *testing.T,
	repo *Repository,
	taskID string,
	workspaceID string,
	origin string,
	ephemeral bool,
	archived bool,
	state v1.TaskState,
	sessions ...*models.TaskSession,
) {
	t.Helper()
	task := &models.Task{
		ID: taskID, WorkspaceID: workspaceID, Title: taskID,
		State: state, Origin: origin, IsEphemeral: ephemeral,
	}
	if archived {
		archivedAt := time.Date(2026, time.December, 2, 12, 0, 0, 0, time.UTC)
		task.ArchivedAt = &archivedAt
	}
	if err := repo.CreateTask(t.Context(), task); err != nil {
		t.Fatalf("create overview count task %s: %v", taskID, err)
	}
	if archived {
		if _, err := repo.db.ExecContext(t.Context(), repo.db.Rebind(
			`UPDATE tasks SET archived_at = ? WHERE id = ?`,
		), *task.ArchivedAt, taskID); err != nil {
			t.Fatalf("archive overview count task %s: %v", taskID, err)
		}
	}
	for _, session := range sessions {
		session.TaskID = taskID
		if err := repo.CreateTaskSession(t.Context(), session); err != nil {
			t.Fatalf("create overview count session %s: %v", session.ID, err)
		}
	}
}

func overviewCountSession(id string, state models.TaskSessionState, startedAt time.Time, primary bool) *models.TaskSession {
	return &models.TaskSession{ID: id, State: state, StartedAt: startedAt, IsPrimary: primary}
}

func setOverviewCountPrimaries(t *testing.T, repo *Repository, sessionIDs ...string) {
	t.Helper()
	for _, sessionID := range sessionIDs {
		_, err := repo.db.ExecContext(t.Context(), repo.db.Rebind(
			`UPDATE task_sessions SET is_primary = 1 WHERE id = ?`,
		), sessionID)
		if err != nil {
			t.Fatalf("set overview count primary %s: %v", sessionID, err)
		}
	}
}
