package sqlite

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func TestWorkspaceOverviewTaskReasonsSQLite(t *testing.T) {
	assertWorkspaceOverviewTaskReasons(t, newRepoForEntityTests(t))
}

func TestWorkspaceOverviewTaskReasonsPostgres(t *testing.T) {
	assertWorkspaceOverviewTaskReasons(t, openPostgresRepo(t))
}

func assertWorkspaceOverviewTaskReasons(t *testing.T, repo *Repository) {
	t.Helper()
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	seedOverviewTaskReasons(t, repo, now)

	waiting, err := repo.ListWorkspaceOverviewTasks(t.Context(), "overview-tasks", "waiting", 20, now)
	require.NoError(t, err)
	want := map[string]string{
		"failed-session": "failed", "tree-hold": "hold", "hold-stage": "hold",
		"approval-stage": "approval", "blocked": "blocked", "wip": "wip_queue",
		"input": "waiting_input", "queued": "queued_messages",
	}
	got := make(map[string]string)
	for _, task := range waiting.Tasks {
		require.NotNil(t, task.WaitReason, task.ID)
		got[task.ID] = *task.WaitReason
	}
	require.Equal(t, want, got)
	require.Equal(t, len(want), waiting.Total)
	require.False(t, waiting.Truncated)

	page, err := repo.ListWorkspaceOverviewTasks(t.Context(), "overview-tasks", "waiting", 2, now)
	require.NoError(t, err)
	require.Equal(t, waiting.Tasks[:2], page.Tasks)
	require.Equal(t, waiting.Total, page.Total)
	require.True(t, page.Truncated)

	running, err := repo.ListWorkspaceOverviewTasks(t.Context(), "overview-tasks", "running", 20, now)
	require.NoError(t, err)
	require.Equal(t, 2, running.Total)
	require.Len(t, running.Tasks, 2)
	require.False(t, running.Truncated)
	for _, task := range running.Tasks {
		require.Contains(t, []string{"running", "running-primary"}, task.ID)
		require.Nil(t, task.WaitReason)
	}
	counts, err := repo.CountWorkspaceRunningTasks(t.Context(), []string{"overview-tasks"})
	require.NoError(t, err)
	require.Equal(t, 2, counts["overview-tasks"])

	all, err := repo.ListWorkspaceOverviewTasks(t.Context(), "overview-tasks", "all", 20, now)
	require.NoError(t, err)
	require.Len(t, all.Tasks, len(want)+4)
	for _, task := range all.Tasks {
		if _, isWaiting := want[task.ID]; !isWaiting {
			require.Contains(t, []string{"terminal-failed", "running", "running-primary", "unexplained"}, task.ID)
			require.Nil(t, task.WaitReason)
		}
	}

	empty, err := repo.ListWorkspaceOverviewTasks(t.Context(), "empty-workspace", "waiting", 2, now)
	require.NoError(t, err)
	require.Zero(t, empty.Total)
	require.NotNil(t, empty.Tasks)
	require.Empty(t, empty.Tasks)
	require.False(t, empty.Truncated)
}

func seedOverviewTaskReasons(t *testing.T, repo *Repository, now time.Time) {
	t.Helper()
	seedWorkspace(t, repo, "overview-tasks")
	seedWorkspace(t, repo, "other-overview-tasks")
	mustExecTransferTest(t, repo, `CREATE TABLE queued_messages (task_id TEXT)`)
	mustExecTransferTest(t, repo, `INSERT INTO queued_messages (task_id) VALUES ('queued'), ('running'), ('terminal-failed')`)
	mustExecTransferTest(t, repo, `CREATE TABLE office_task_tree_holds (id TEXT, workspace_id TEXT, released_at TIMESTAMP)`)
	mustExecTransferTest(t, repo, `CREATE TABLE office_task_tree_hold_members (hold_id TEXT, task_id TEXT)`)
	mustExecTransferTest(t, repo, `INSERT INTO office_task_tree_holds VALUES
		('active-hold', 'overview-tasks', NULL),
		('foreign-hold', 'other-overview-tasks', NULL),
		('released-hold', 'overview-tasks', ?)`, now)
	mustExecTransferTest(t, repo, `INSERT INTO office_task_tree_hold_members VALUES
		('active-hold', 'tree-hold'), ('foreign-hold', 'unexplained'), ('released-hold', 'unexplained')`)
	require.NoError(t, repo.CreateWorkflow(t.Context(), &models.Workflow{
		ID: "overview-workflow", Name: "Overview workflow", WorkspaceID: "overview-tasks",
	}))
	for _, stage := range []string{"hold", "approval"} {
		mustExecTransferTest(t, repo, `INSERT INTO workflow_steps
			(id, workflow_id, name, stage_type, position, created_at, updated_at) VALUES (?, ?, ?, ?, 0, ?, ?)`,
			stage, "overview-workflow", "Recorded stage", stage, now, now)
	}

	seedOverviewReasonTasks(t, repo, now)
}

func seedOverviewReasonTasks(t *testing.T, repo *Repository, now time.Time) {
	t.Helper()
	for _, id := range []string{"hold-stage", "approval-stage", "tree-hold", "unexplained", "queued", "wip", "config-mode"} {
		seedOverviewCountTask(t, repo, id, "overview-tasks", "", false, false, v1.TaskStateTODO)
	}
	mustExecTransferTest(t, repo, `UPDATE tasks SET workflow_step_id = 'hold' WHERE id = 'hold-stage'`)
	mustExecTransferTest(t, repo, `UPDATE tasks SET workflow_step_id = 'approval' WHERE id = 'approval-stage'`)
	mustExecTransferTest(t, repo, `UPDATE tasks SET workflow_step_id = 'wip-step', queued_for_step_id = 'wip-step', wip_admitted = 0 WHERE id = 'wip'`)
	mustExecTransferTest(t, repo, `UPDATE tasks SET state = 'BLOCKED', metadata = '{"config_mode":true}' WHERE id = 'config-mode'`)
	seedOverviewCountTask(t, repo, "foreign-blocked", "other-overview-tasks", "", false, false, v1.TaskStateBlocked)
	seedOverviewCountTask(t, repo, "blocked", "overview-tasks", "", false, false, v1.TaskStateBlocked)
	seedOverviewCountTask(t, repo, "terminal-failed", "overview-tasks", "", false, false, v1.TaskStateFailed,
		overviewCountSession("terminal-primary", models.TaskSessionStateFailed, now, true))
	seedOverviewCountTask(t, repo, "failed-session", "overview-tasks", "", false, false, v1.TaskStateInProgress,
		overviewCountSession("failed-primary", models.TaskSessionStateFailed, now, true))
	seedOverviewCountTask(t, repo, "input", "overview-tasks", "", false, false, v1.TaskStateInProgress,
		overviewCountSession("input-primary", models.TaskSessionStateWaitingForInput, now, true))
	seedOverviewCountTask(t, repo, "running", "overview-tasks", "", false, false, v1.TaskStateBlocked,
		overviewCountSession("running-waiting-primary", models.TaskSessionStateWaitingForInput, now, true),
		overviewCountSession("running-secondary", models.TaskSessionStateRunning, now, false))
	seedOverviewCountTask(t, repo, "running-primary", "overview-tasks", "", false, false, v1.TaskStateInProgress,
		overviewCountSession("running-primary-session", models.TaskSessionStateRunning, now, true))
}

func TestWorkspaceOverviewTaskPageUsesOneSnapshot(t *testing.T) {
	repo, writer, counts := newCompletionGateBatchCountingRepo(t)
	mustExecTransferTest(t, repo, `CREATE TABLE queued_messages (task_id TEXT)`)
	seedWorkspace(t, repo, "snapshot-tasks")
	seedOverviewCountTask(t, repo, "snapshot-blocked", "snapshot-tasks", "", false, false, v1.TaskStateBlocked)

	taskReads := 0
	counts.beforeQuery = func(ctx context.Context, query string) error {
		if strings.Contains(strings.ToUpper(query), "FROM TASKS") {
			taskReads++
			if taskReads == 2 {
				_, err := writer.ExecContext(ctx, `UPDATE tasks SET state = 'TODO' WHERE id = 'snapshot-blocked'`)
				return err
			}
		}
		return nil
	}
	page, err := repo.ListWorkspaceOverviewTasks(t.Context(), "snapshot-tasks", "waiting", 1, time.Now())
	require.NoError(t, err)
	require.Equal(t, 1, page.Total)
	require.Len(t, page.Tasks, 1)
	require.Equal(t, "snapshot-blocked", page.Tasks[0].ID)
	require.False(t, page.Truncated)
}
