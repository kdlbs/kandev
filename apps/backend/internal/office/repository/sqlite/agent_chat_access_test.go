package sqlite_test

import (
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/office/models"
	"github.com/kdlbs/kandev/apps/backend/internal/office/repository/sqlite"
	"github.com/stretchr/testify/require"
)

func TestAgentChatProjectAccess(t *testing.T) {
	ctx := t.Context()
	repo := newSearchTestRepo(t)
	ensureSessionTables(t, repo)
	exec := func(q string, args ...any) {
		t.Helper()
		_, err := repo.ExecRaw(ctx, q, args...)
		require.NoError(t, err)
	}
	exec("INSERT INTO workspaces(id,office_workflow_id) VALUES('w','flow'),('foreign','flow')")
	for _, id := range []string{"lead", "worker"} {
		a := fullAgentInstance(id, "w", id)
		a.Permissions = `{"can_assign_tasks":true}`
		require.NoError(t, repo.CreateAgentInstance(ctx, a))
	}
	for _, id := range []string{"selected", "other"} {
		require.NoError(t, repo.CreateProject(ctx, &models.Project{ID: id, WorkspaceID: "w", Status: "active", Name: id}))
	}
	for _, tc := range []struct{ id, runner, state string }{
		{"own-done", "lead", "COMPLETED"}, {"review", "worker", "REVIEW"}, {"other-card", "worker", "TODO"},
		{"done", "worker", "COMPLETED"}, {"private", "worker", "TODO"},
	} {
		insertRunnerSetTask(t, repo, ctx, tc.id, "w", tc.runner, tc.state, "2026-01-01 10:00:00")
		exec("UPDATE tasks SET project_id='selected' WHERE id=?", tc.id)
	}
	exec("UPDATE tasks SET project_id='other' WHERE id='other-card'")
	exec("UPDATE tasks SET origin='office_agent_chat' WHERE id='private'")
	msg, err := repo.SaveAgentChatMessage(ctx, "w", "lead", "owner", "request", "Review the evidence", "selected")
	require.NoError(t, err)
	exec(`INSERT INTO runs(id,workspace_id,agent_profile_id,reason,status,actor_kind,actor_id,idempotency_key,requested_at)
          VALUES ('r','w','lead','task_comment','claimed','user','owner',?,CURRENT_TIMESTAMP)`, "task_comment:"+msg.ID)
	read := func(target, want string) {
		t.Helper()
		got, err := repo.AgentChatReadProject(ctx, "r", "lead", "w", msg.TaskID, target)
		require.NoError(t, err)
		require.Equal(t, want, got, target)
	}
	delegate := func(target, recipient string, want bool) {
		t.Helper()
		got, err := repo.AgentChatCanDelegateTask(ctx, "r", "lead", "w", msg.TaskID, target, recipient)
		require.NoError(t, err)
		require.Equal(t, want, got, target)
	}
	read("own-done", "selected")
	read("review", "")
	delegate("review", "worker", false)
	require.ErrorIs(t, repo.SetAgentChatProjectAccess(ctx, "foreign", "lead", "selected", true), sqlite.ErrInvalidChatProject)
	require.NoError(t, repo.SetAgentChatProjectAccess(ctx, "w", "lead", "selected", true))
	require.NoError(t, repo.SetAgentChatProjectAccess(ctx, "w", "lead", "selected", true))
	read("review", "selected")
	exec(`INSERT INTO task_sessions (id,task_id,agent_profile_id,started_at,updated_at)
        VALUES ('session',?,'lead',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, msg.TaskID)
	exec("UPDATE runs SET session_id='session' WHERE id='r'")
	project, err := repo.AgentChatReadProjectForSession(ctx, "w", msg.TaskID, "session", "review")
	require.NoError(t, err)
	require.Equal(t, "selected", project)
	project, err = repo.AgentChatReadProjectForSession(ctx, "w", "review", "session", "review")
	require.NoError(t, err)
	require.Empty(t, project)
	exec(`INSERT INTO runs(id,workspace_id,agent_profile_id,reason,status,outcome,actor_kind,actor_id,idempotency_key,requested_at)
          VALUES ('paused','w','lead','task_comment','finished','workspace_paused','user','owner',?,CURRENT_TIMESTAMP)`, "task_comment:"+msg.ID+":retry:older")
	exec("UPDATE runs SET idempotency_key=? WHERE id='r'", "task_comment:"+msg.ID+":retry:paused")
	read("review", "selected")
	exec("UPDATE runs SET idempotency_key=? WHERE id='r'", "task_comment:"+msg.ID+":retry:missing")
	read("review", "")
	exec("UPDATE runs SET idempotency_key=? WHERE id='r'", "task_comment:"+msg.ID)

	read("done", "selected")
	read("other-card", "")
	read("private", "")
	delegate("review", "worker", true)
	delegate("review", "lead", false)
	delegate("other-card", "worker", false)
	delegate("done", "worker", false)
	delegate("private", "worker", false)
	exec(`UPDATE agent_profiles SET permissions='{"can_assign_tasks":false}' WHERE id='lead'`)
	delegate("review", "worker", false)
	read("review", "selected")
	require.NoError(t, repo.SetAgentChatProjectAccess(ctx, "w", "lead", "selected", false))
	read("review", "")
	exec("UPDATE runs SET status='finished' WHERE id='r'")
	read("own-done", "")
}
