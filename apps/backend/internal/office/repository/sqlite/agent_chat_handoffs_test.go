package sqlite_test

import (
	"github.com/kandev/kandev/internal/office/models"
	"github.com/kandev/kandev/internal/office/repository/sqlite"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestDelegatedChatResultWaitsForBothRuns(t *testing.T) {
	ctx := t.Context()
	repo := newSearchTestRepo(t)
	ensureSessionTables(t, repo)
	exec := func(q string, args ...any) {
		t.Helper()
		_, err := repo.ExecRaw(ctx, q, args...)
		require.NoError(t, err)
	}
	exec("INSERT INTO workspaces(id,office_workflow_id) VALUES('w','flow')")
	for _, id := range []string{"sender", "worker"} {
		require.NoError(t, repo.CreateAgentInstance(ctx, fullAgentInstance(id, "w", id)))
	}
	require.NoError(t, repo.CreateProject(ctx, &models.Project{ID: "p", Name: "Project", WorkspaceID: "w", Status: "active"}))
	require.NoError(t, repo.SetAgentChatProjectAccess(ctx, "w", "sender", "p", true))
	insertRunnerSetTask(t, repo, ctx, "card", "w", "worker", "REVIEW", "2026-01-01 10:00:00")
	exec("UPDATE tasks SET project_id='p' WHERE id='card'")
	msg, err := repo.SaveAgentChatMessage(ctx, "w", "sender", "user", "one", "Ask the owner", "p")
	require.NoError(t, err)
	exec("INSERT INTO task_sessions(id,task_id,agent_profile_id,started_at,updated_at) VALUES('s',?,'sender',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)", msg.TaskID)
	exec(`INSERT INTO runs(id,workspace_id,agent_profile_id,reason,status,actor_kind,actor_id,idempotency_key,capabilities,session_id,requested_at)
 VALUES('source','w','sender','task_comment','claimed','user','user',?,'{"chat_project_id":"p"}','s',CURRENT_TIMESTAMP)`, "task_comment:"+msg.ID)
	require.NoError(t, repo.CreateTaskComment(ctx, &models.TaskComment{ID: "handoff", TaskID: "card", AuthorID: "sender", AuthorType: "agent", Source: "agent", Body: "Check the card", ChatSourceRunID: "source"}))
	exec(`INSERT INTO runs(id,workspace_id,agent_profile_id,reason,status,actor_kind,actor_id,payload,idempotency_key,requested_at)
 VALUES('work','w','worker','task_comment','finished','agent','sender','{"task_id":"card","comment_id":"handoff"}','task_comment:handoff:step',CURRENT_TIMESTAMP)`)
	ready := func(n int) {
		t.Helper()
		rs, err := repo.ReadyChatHandoffs(ctx)
		require.NoError(t, err)
		require.Len(t, rs, n)
		if n > 0 {
			require.Equal(t, msg.TaskID, rs[0].ChatID)
			require.Equal(t, "work", rs[0].WorkerRunID)
		}
	}
	ready(0)
	exec("UPDATE runs SET status='finished' WHERE id='source'")
	ready(1)
	exec("UPDATE runs SET status='claimed' WHERE id='work'")
	ready(0)
	exec("UPDATE runs SET status='finished',agent_profile_id='sender' WHERE id='work'")
	ready(0)
	exec("UPDATE runs SET agent_profile_id='worker' WHERE id='work'")
	exec(`INSERT INTO runs(id,workspace_id,agent_profile_id,reason,status,actor_kind,idempotency_key,requested_at)
 VALUES('return','w','sender','handoff_completed','claimed','system','chat_handoff:handoff',CURRENT_TIMESTAMP)`)
	project, err := repo.AgentChatRunProject(ctx, "return", "sender", "w", msg.TaskID)
	require.NoError(t, err)
	require.Equal(t, "p", project)
	require.NoError(t, repo.SetAgentChatProjectAccess(ctx, "w", "sender", "p", false))
	ready(0)
	_, err = repo.AgentChatRunProject(ctx, "return", "sender", "w", msg.TaskID)
	require.ErrorIs(t, err, sqlite.ErrChatProjectDenied)
	require.NoError(t, repo.SetAgentChatProjectAccess(ctx, "w", "sender", "p", true))
	require.NoError(t, repo.MarkChatHandoffQueued(ctx, "handoff"))
	ready(0)
}
