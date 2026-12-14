package sqlite_test

import (
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/office/models"
	"github.com/kdlbs/kandev/apps/backend/internal/office/repository/sqlite"
	"github.com/stretchr/testify/require"
)

func TestChatProjectAuthority(t *testing.T) {
	ctx := t.Context()
	repo := newSearchTestRepo(t)
	exec := func(q string, args ...any) {
		t.Helper()
		_, err := repo.ExecRaw(ctx, q, args...)
		require.NoError(t, err)
	}
	exec("INSERT INTO workspaces(id,office_workflow_id) VALUES('w','flow'),('other','other-flow')")
	for _, id := range []string{"worker", "qa"} {
		a := fullAgentInstance(id, "w", id)
		require.NoError(t, repo.CreateAgentInstance(ctx, a))
	}
	for _, p := range []models.Project{{ID: "project", WorkspaceID: "w", Name: "Game", Status: "active"}, {ID: "second", WorkspaceID: "w", Name: "Other", Status: "active"}, {ID: "foreign", WorkspaceID: "other", Name: "Foreign", Status: "active"}} {
		require.NoError(t, repo.CreateProject(ctx, &p))
	}
	for _, id := range []string{"parent", "work", "outside"} {
		insertRunnerSetTask(t, repo, ctx, id, "w", "qa", "TODO", "2026-01-01 10:00:00")
		exec("UPDATE tasks SET project_id='project' WHERE id=?", id)
	}
	exec("UPDATE tasks SET project_id='second' WHERE id='outside'")
	for _, tc := range []struct{ id, runner, state string }{
		{"new-owned", "qa", "CREATED"},
		{"new-unassigned", "", "CREATED"},
		{"blocked-owned", "qa", "BLOCKED"},
		{"review-owned", "qa", "REVIEW"},
		{"review-other", "worker", "REVIEW"},
		{"done-owned", "qa", "COMPLETED"},
		{"failed-owned", "qa", "FAILED"},
		{"cancelled-owned", "qa", "CANCELLED"},
	} {
		insertRunnerSetTask(t, repo, ctx, tc.id, "w", tc.runner, tc.state, "2026-01-01 10:00:00")
		exec("UPDATE tasks SET project_id='project' WHERE id=?", tc.id)
	}
	start := func(agent string) *models.TaskComment {
		t.Helper()
		msg, err := repo.SaveAgentChatMessage(ctx, "w", agent, "owner", "request", "Organize work", "project")
		require.NoError(t, err)
		exec(`INSERT INTO runs(id,workspace_id,agent_profile_id,reason,status,actor_kind,actor_id,idempotency_key,requested_at)
 VALUES (?,'w',?,'task_comment','claimed','user','owner',?,CURRENT_TIMESTAMP)`, agent, agent, "task_comment:"+msg.ID)
		return msg
	}
	worker, qa := start("worker"), start("qa")
	_, err := repo.SaveAgentChatMessage(ctx, "w", "worker", "owner", "request", "Organize work", "second")
	require.ErrorIs(t, err, sqlite.ErrChatMessageConflict)
	_, err = repo.SaveAgentChatMessage(ctx, "w", "qa", "owner", "foreign", "Work", "foreign")
	require.Error(t, err)
	scope, err := repo.AgentChatProjectRunnerTasks(ctx, "w", "project", "qa", 10)
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"parent", "work", "new-owned", "review-owned", "blocked-owned"}, scope)
	limited, err := repo.AgentChatProjectRunnerTasks(ctx, "w", "project", "qa", 1)
	require.NoError(t, err)
	require.Equal(t, []string{"work"}, limited)
	for _, taskID := range []string{"review-owned", "blocked-owned"} {
		allowed, err := repo.AgentChatProjectCanRunTask(ctx, "w", "project", "qa", taskID)
		require.NoError(t, err)
		require.True(t, allowed, taskID)
	}
	for _, taskID := range []string{"review-other", "outside", "done-owned", "failed-owned", "cancelled-owned"} {
		allowed, err := repo.AgentChatProjectCanRunTask(ctx, "w", "project", "qa", taskID)
		require.NoError(t, err)
		require.False(t, allowed, taskID)
	}
	exec("UPDATE tasks SET state='COMPLETED' WHERE id='review-owned'")
	allowed, err := repo.AgentChatProjectCanRunTask(ctx, "w", "project", "qa", "review-owned")
	require.NoError(t, err)
	require.False(t, allowed)
	p, err := repo.AgentChatRunProject(ctx, "worker", "worker", "w", worker.TaskID)
	require.NoError(t, err)
	require.Equal(t, "project", p)
	exec("UPDATE runs SET status='finished' WHERE id='qa'")
	p, err = repo.AgentChatRunProject(ctx, "qa", "qa", "w", qa.TaskID)
	require.ErrorIs(t, err, sqlite.ErrChatProjectDenied)
	require.Empty(t, p)
	exec("UPDATE office_projects SET status='archived' WHERE id='project'")
	_, err = repo.AgentChatRunProject(ctx, "worker", "worker", "w", worker.TaskID)
	require.ErrorIs(t, err, sqlite.ErrChatProjectDenied)
}
