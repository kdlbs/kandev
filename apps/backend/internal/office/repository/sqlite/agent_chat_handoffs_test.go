package sqlite_test

import (
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/office/models"
	"github.com/kdlbs/kandev/apps/backend/internal/office/repository/sqlite"
	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestDelegatedChatResultWaitsForBothRuns(t *testing.T) {
	t.Run("SQLite", func(t *testing.T) {
		testDelegatedChatResult(t, newSearchTestRepo(t))
	})
	t.Run("Postgres", func(t *testing.T) {
		db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
		testDelegatedChatResult(t, newPostgresSearchTestRepo(t, db))
	})
}

func testDelegatedChatResult(t *testing.T, repo *sqlite.Repository) {
	t.Helper()
	ctx := t.Context()
	ensureSessionTables(t, repo)
	exec := func(q string, args ...any) {
		t.Helper()
		_, err := repo.ExecRaw(ctx, q, args...)
		require.NoError(t, err)
	}
	exec("INSERT INTO workspaces(id,office_workflow_id) VALUES('w','flow')")
	exec("INSERT INTO agents(id,name,created_at,updated_at) VALUES('cli-claude','Claude',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)")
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
	ready := func(key string) {
		t.Helper()
		rs, err := repo.ReadyChatHandoffs(ctx)
		require.NoError(t, err)
		if key == "" {
			require.Empty(t, rs)
			return
		}
		require.Len(t, rs, 1)
		require.Equal(t, msg.TaskID, rs[0].ChatID)
		require.Equal(t, "work", rs[0].WorkerRunID)
		require.Equal(t, key, rs[0].ReturnKey)
	}
	ready("")
	exec("UPDATE runs SET status='finished' WHERE id='source'")
	ready("chat_handoff:handoff")
	exec("UPDATE runs SET status='claimed' WHERE id='work'")
	ready("")
	exec("UPDATE runs SET status='finished',agent_profile_id='sender' WHERE id='work'")
	ready("")
	exec("UPDATE runs SET agent_profile_id='worker' WHERE id='work'")
	exec(`INSERT INTO runs(id,workspace_id,agent_profile_id,reason,status,actor_kind,idempotency_key,requested_at)
 VALUES('return','w','sender','handoff_completed','claimed','system','chat_handoff:handoff',CURRENT_TIMESTAMP)`)
	project, err := repo.AgentChatRunProject(ctx, "return", "sender", "w", msg.TaskID)
	require.NoError(t, err)
	require.Equal(t, "p", project)
	require.NoError(t, repo.SetAgentChatProjectAccess(ctx, "w", "sender", "p", false))
	ready("")
	_, err = repo.AgentChatRunProject(ctx, "return", "sender", "w", msg.TaskID)
	require.ErrorIs(t, err, sqlite.ErrChatProjectDenied)
	require.NoError(t, repo.SetAgentChatProjectAccess(ctx, "w", "sender", "p", true))
	require.NoError(t, repo.MarkChatHandoffQueued(ctx, "handoff"))
	ready("")
	exec("UPDATE runs SET status='finished',outcome='workspace_paused' WHERE id='return'")
	exec(`INSERT INTO office_workspace_pauses(id,workspace_id,reason,created_by,created_by_kind,created_at)
 VALUES('pause','w','test','owner','user',CURRENT_TIMESTAMP)`)
	ready("")
	exec("UPDATE office_workspace_pauses SET released_at=CURRENT_TIMESTAMP WHERE id='pause'")
	ready("chat_handoff:handoff:retry:return")
	exec(`INSERT INTO runs(id,workspace_id,agent_profile_id,reason,status,actor_kind,idempotency_key,requested_at)
 VALUES('retry','w','sender','handoff_completed','claimed','system','chat_handoff:handoff:retry:return',CURRENT_TIMESTAMP)`)
	ready("")
	project, err = repo.AgentChatRunProject(ctx, "retry", "sender", "w", msg.TaskID)
	require.NoError(t, err)
	require.Equal(t, "p", project)
	exec("UPDATE runs SET status='finished',outcome='success' WHERE id='retry'")
	ready("")
}
