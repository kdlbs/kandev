package sqlite

import (
	"reflect"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

func TestWorkspaceRunningCountsSQLite(t *testing.T) {
	assertWorkspaceRunningCounts(t, newRepoForEntityTests(t))
}

func TestWorkspaceRunningCountsPostgres(t *testing.T) {
	assertWorkspaceRunningCounts(t, openPostgresRepo(t))
}

func assertWorkspaceRunningCounts(t *testing.T, repo *Repository) {
	t.Helper()
	seedWorkspaceRunningCountTasks(t, repo)
	got, err := repo.CountWorkspaceRunningTasks(t.Context(), []string{
		"running-counts-a", "running-counts-b", "running-counts-missing",
	})
	if err != nil {
		t.Fatalf("CountWorkspaceRunningTasks: %v", err)
	}
	want := map[string]int{"running-counts-a": 2}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("workspace running counts = %#v, want %#v", got, want)
	}

	empty, err := repo.CountWorkspaceRunningTasks(t.Context(), nil)
	if err != nil {
		t.Fatalf("CountWorkspaceRunningTasks with no workspaces: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("empty request returned counts %#v, want empty map", empty)
	}
}

func seedWorkspaceRunningCountTasks(t *testing.T, repo *Repository) {
	t.Helper()
	for _, workspaceID := range []string{
		"running-counts-a", "running-counts-b", "running-counts-inaccessible",
	} {
		seedWorkspace(t, repo, workspaceID)
	}
	startedAt := time.Date(2026, time.December, 1, 12, 0, 0, 0, time.UTC)
	seedOverviewCountTask(t, repo, "running-primary-waits-secondary-runs", "running-counts-a", "", false, false,
		v1.TaskStateInProgress,
		overviewCountSession("running-primary-waits-secondary-runs-primary", models.TaskSessionStateWaitingForInput, startedAt, true),
		overviewCountSession("running-primary-waits-secondary-runs-secondary", models.TaskSessionStateRunning, startedAt.Add(time.Minute), false),
	)
	seedOverviewCountTask(t, repo, "running-two-sessions", "running-counts-a", "", false, false,
		v1.TaskStateInProgress,
		overviewCountSession("running-two-sessions-a", models.TaskSessionStateRunning, startedAt, true),
		overviewCountSession("running-two-sessions-b", models.TaskSessionStateRunning, startedAt.Add(time.Minute), false),
	)
	seedOverviewCountTask(t, repo, "running-starting-only", "running-counts-a", "", false, false,
		v1.TaskStateInProgress,
		overviewCountSession("running-starting-only-primary", models.TaskSessionStateStarting, startedAt, true),
	)
	seedOverviewCountTask(t, repo, "running-waiting-only", "running-counts-a", "", false, false,
		v1.TaskStateInProgress,
		overviewCountSession("running-waiting-only-primary", models.TaskSessionStateWaitingForInput, startedAt, true),
	)
	seedOverviewCountTask(t, repo, "running-cancelled", "running-counts-a", "", false, false,
		v1.TaskStateInProgress,
		overviewCountSession("running-cancelled-primary", models.TaskSessionStateCancelled, startedAt, true),
	)
	seedOverviewCountTask(t, repo, "running-archived", "running-counts-a", "", false, true,
		v1.TaskStateInProgress,
		overviewCountSession("running-archived-primary", models.TaskSessionStateRunning, startedAt, true),
	)
	seedOverviewCountTask(t, repo, "running-ephemeral", "running-counts-a", "", true, false,
		v1.TaskStateInProgress,
		overviewCountSession("running-ephemeral-primary", models.TaskSessionStateRunning, startedAt, true),
	)
	seedOverviewCountTask(t, repo, "running-automation", "running-counts-a", models.TaskOriginAutomationRun, false, false,
		v1.TaskStateInProgress,
		overviewCountSession("running-automation-primary", models.TaskSessionStateRunning, startedAt, true),
	)
	seedOverviewCountTask(t, repo, "running-inaccessible", "running-counts-inaccessible", "", false, false,
		v1.TaskStateInProgress,
		overviewCountSession("running-inaccessible-primary", models.TaskSessionStateRunning, startedAt, true),
	)
}
