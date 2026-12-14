package agentchat

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"

	settingsstore "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/store"
	"github.com/kdlbs/kandev/apps/backend/internal/office/models"
	officesqlite "github.com/kdlbs/kandev/apps/backend/internal/office/repository/sqlite"
	"github.com/kdlbs/kandev/apps/backend/internal/office/scheduler"
	"github.com/kdlbs/kandev/apps/backend/internal/runs/commentkeys"
	runsservice "github.com/kdlbs/kandev/apps/backend/internal/runs/service"
	tasksqlite "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
)

type recordingChatScheduler struct {
	repo     *officesqlite.Repository
	contexts []scheduler.RunContext
}

func (s *recordingChatScheduler) QueueRunCtx(ctx context.Context, agentID string, runCtx scheduler.RunContext) (runsservice.QueueOutcome, error) {
	s.contexts = append(s.contexts, runCtx)
	payload, err := json.Marshal(map[string]string{"task_id": runCtx.TaskID, "comment_id": runCtx.CommentID})
	if err != nil {
		return runsservice.QueueOutcomeNone, err
	}
	_, err = s.repo.ExecRaw(ctx, `INSERT INTO runs
		(id,agent_profile_id,reason,status,idempotency_key,payload,requested_at)
		VALUES (?,?,?,'queued',?,?,CURRENT_TIMESTAMP)`,
		fmt.Sprintf("retry-%d", len(s.contexts)), agentID, runCtx.Reason, runCtx.IdempotencyKey, string(payload))
	if err != nil {
		return runsservice.QueueOutcomeNone, err
	}
	return runsservice.QueueOutcomeQueued, nil
}

func TestSendRetriesOnlyUnlaunchedWorkspacePauseWithStableKey(t *testing.T) {
	repo, _ := newAgentChatRepository(t)
	ctx := context.Background()
	_, err := repo.ExecRaw(ctx, `INSERT INTO workspaces (id,name,office_workflow_id,created_at,updated_at) VALUES ('ws','Office','office',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`)
	require.NoError(t, err)
	require.NoError(t, repo.CreateAgentInstance(ctx, &models.AgentInstance{ID: "agent", AgentID: "mock", WorkspaceID: "ws", Name: "Agent", Role: models.AgentRoleWorker}))
	message, err := repo.SaveAgentChatMessage(ctx, "ws", "agent", "owner", "submission", "Please continue", "")
	require.NoError(t, err)
	_, err = repo.ExecRaw(ctx, `INSERT INTO runs
		(id,agent_profile_id,reason,status,outcome,idempotency_key,payload,requested_at)
		VALUES ('paused-run','agent','task_comment','finished',?,?,?, '2025-01-01 10:00:00')`,
		workspacePausedOutcome, commentkeys.TaskComment(message.ID), `{"task_id":"`+message.TaskID+`","comment_id":"`+message.ID+`"}`)
	require.NoError(t, err)
	require.NoError(t, repo.RecordChatDelivery(ctx, message.ID))

	sched := &recordingChatScheduler{repo: repo}
	svc := Service{repo: repo, scheduler: sched}
	for range 2 {
		id, sendErr := svc.Send(ctx, "ws", "agent", "owner", Submission{RetryID: message.ID})
		require.NoError(t, sendErr)
		require.Equal(t, message.ID, id)
	}
	require.Len(t, sched.contexts, 1)
	require.Equal(t, commentkeys.TaskComment(message.ID)+":retry:paused-run", sched.contexts[0].IdempotencyKey)
	require.Equal(t, message.ID, sched.contexts[0].CommentID)

	page, err := repo.AgentChatHistory(ctx, "ws", "agent", "")
	require.NoError(t, err)
	require.Len(t, page.Messages, 1)
	require.Equal(t, "Please continue", page.Messages[0].Body)

	states, err := repo.AgentChatDelivery(ctx, []string{message.ID})
	require.NoError(t, err)
	require.Equal(t, "queued", states[message.ID].Status)
}

func TestSendRejectsTerminalOnlyProfileBeforeSavingMessage(t *testing.T) {
	repo, _ := newAgentChatRepository(t)
	ctx := context.Background()
	_, err := repo.ExecRaw(ctx, `INSERT INTO workspaces (id,name,office_workflow_id,created_at,updated_at) VALUES ('ws','Office','office',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`)
	require.NoError(t, err)
	require.NoError(t, repo.CreateAgentInstance(ctx, &models.AgentInstance{
		ID: "terminal-agent", AgentID: "mock", WorkspaceID: "ws", Name: "Terminal", Role: models.AgentRoleWorker, CLIPassthrough: true,
	}))
	sched := &recordingChatScheduler{repo: repo}
	svc := Service{repo: repo, scheduler: sched}
	id, err := svc.Send(ctx, "ws", "terminal-agent", "owner", Submission{
		SubmissionID: uuid.NewString(), Body: "Will this wake?",
	})
	require.ErrorIs(t, err, errUnsupportedExecutor)
	require.Empty(t, id)
	require.Empty(t, sched.contexts)
	page, err := repo.AgentChatHistory(ctx, "ws", "terminal-agent", "")
	require.NoError(t, err)
	require.Empty(t, page.Messages)
}

func newAgentChatRepository(t *testing.T) (*officesqlite.Repository, *sqlx.DB) {
	t.Helper()
	db, err := sqlx.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, _, err = settingsstore.Provide(db, db, nil)
	require.NoError(t, err)
	_, err = tasksqlite.NewWithDB(db, db, nil)
	require.NoError(t, err)
	repo, err := officesqlite.NewWithDB(db, db, nil)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO agents (id,name,created_at,updated_at) VALUES ('mock','Mock',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`)
	require.NoError(t, err)
	return repo, db
}
