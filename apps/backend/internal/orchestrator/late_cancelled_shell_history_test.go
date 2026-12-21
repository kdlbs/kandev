package orchestrator

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

type cancelledShellHistoryFixture struct {
	t         *testing.T
	ctx       context.Context
	path      string
	repo      *sqliterepo.Repository
	database  *sqlx.DB
	service   *Service
	taskRepo  *mockTaskRepo
	sequence  int64
	patchBase map[string]*streams.ShellOutputState
}

func newCancelledShellHistoryFixture(t *testing.T) *cancelledShellHistoryFixture {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "history.db")
	connection, err := db.OpenSQLite(path)
	require.NoError(t, err)
	database := sqlx.NewDb(connection, "sqlite3")
	repo, err := sqliterepo.NewWithDB(database, database, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	seedSession(t, repo, "task1", "session1", "step1", "incarnation")
	session, err := repo.GetTaskSession(ctx, "session1")
	require.NoError(t, err)
	session.State = models.TaskSessionStateWaitingForInput
	require.NoError(t, repo.UpdateTaskSession(ctx, session))

	completedAt := time.Now().UTC()
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
		ID: "cancelled-turn", TaskID: "task1", TaskSessionID: "session1", CompletedAt: &completedAt,
	}))
	for _, id := range []string{"shell-a", "shell-b"} {
		require.NoError(t, repo.CreateMessage(ctx, &models.Message{
			ID: id, TaskID: "task1", TaskSessionID: "session1", TurnID: "cancelled-turn",
			AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeToolExecute,
			Metadata: map[string]any{
				"tool_call_id": id,
				"normalized":   streams.NewShellExec("sleep 600", "/tmp", "", 0, false),
				"status":       "cancelled",
			},
		}))
	}
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{
		ID: "cancelled-notice", TaskID: "task1", TaskSessionID: "session1", TurnID: "cancelled-turn",
		AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeStatus,
		Content:  "Turn cancelled by user",
		Metadata: map[string]any{"cancelled": true},
	}))

	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task1"] = &v1.Task{ID: "task1", State: v1.TaskStateReview}
	svc := createTestService(repo, newMockStepGetter(), taskRepo)
	svc.turnService = &repoTurnService{repo: repo}
	svc.messageCreator = newServiceBackedMessageCreator(repo)
	return &cancelledShellHistoryFixture{
		t: t, ctx: ctx, path: path, repo: repo, database: database,
		service: svc, taskRepo: taskRepo, patchBase: make(map[string]*streams.ShellOutputState),
	}
}

func (f *cancelledShellHistoryFixture) deliverShell(id, status string, output streams.ShellExecOutput, checkpoint bool) {
	f.t.Helper()
	f.sequence++
	patch, err := streams.EncodeShellOutputPatch(f.patchBase[id], output, "epoch", checkpoint)
	require.NoError(f.t, err)
	state, err := streams.ApplyShellOutputPatch(f.patchBase[id], patch)
	require.NoError(f.t, err)
	f.patchBase[id] = state
	raw, err := json.Marshal(streams.AgentEvent{
		Type: streams.EventTypeShellOutputUpdate, ToolCallID: id, ToolStatus: status,
		ShellOutput: patch, NormalizedPayload: streams.NewShellExec("sleep 600", "/tmp", "", 0, false),
	})
	require.NoError(f.t, err)
	retained := &models.AgentDeliveryEvent{
		SessionID: "session1", IncarnationID: "incarnation", HarnessGeneration: 1,
		StreamID: "stream", Sequence: f.sequence, EventType: streams.EventTypeShellOutputUpdate, Payload: raw,
	}
	_, err = f.repo.ReceiveAgentDeliveryEvent(f.ctx, retained, f.sequence)
	require.NoError(f.t, err)
	_, err = f.repo.ProjectCanonicalAgentDeliveryEvent(f.ctx, retained, nil)
	require.NoError(f.t, err)
	f.service.handleAgentStreamEvent(f.ctx, &lifecycle.AgentStreamEventPayload{
		TaskID: "task1", SessionID: "session1", ExecutionID: "exec-1",
		Data: &lifecycle.AgentStreamEventData{
			Type:                  streams.EventTypeToolUpdate,
			ToolCallID:            id,
			ToolStatus:            status,
			Normalized:            streams.NewShellExec("sleep 600", "/tmp", "", 0, false),
			CanonicalProjection:   true,
			MessageID:             id,
			IsAppend:              true,
			ShellOutputHasContent: len(status) > len("in_progress"),
			ToolCallContents: []streams.ToolCallContentItem{{
				Type: "content", Content: &streams.ContentBlock{Type: "text", Text: "final output"},
			}},
			DeliveryStreamID: "stream",
			DeliverySequence: uint64(f.sequence),
		},
	})
}

func (f *cancelledShellHistoryFixture) deliverPlain(id, status string) {
	f.t.Helper()
	f.service.handleAgentStreamEvent(f.ctx, &lifecycle.AgentStreamEventPayload{
		TaskID: "task1", SessionID: "session1", ExecutionID: "exec-1",
		Data: &lifecycle.AgentStreamEventData{
			Type:             streams.EventTypeToolUpdate,
			ToolCallID:       id,
			ToolStatus:       status,
			DeliveryStreamID: "stream",
		},
	})
}

func (f *cancelledShellHistoryFixture) assertHistoryOnly() {
	f.t.Helper()
	require.Zero(f.t, openTurnCount(f.t, f.repo, "session1"), "late cancelled output must not create a turn")
	require.Zero(f.t, f.taskRepo.stateWrites["task1"], "late cancelled output must not move task state")
	session, err := f.repo.GetTaskSession(f.ctx, "session1")
	require.NoError(f.t, err)
	require.Equal(f.t, models.TaskSessionStateWaitingForInput, session.State)
}

func (f *cancelledShellHistoryFixture) assertStoredHistory(repo *sqliterepo.Repository) {
	f.t.Helper()
	messages, err := repo.ListMessages(f.ctx, "session1")
	require.NoError(f.t, err)
	require.Len(f.t, messages, 3, "original shell rows and the single cancellation must remain")
	byID := make(map[string]*models.Message, len(messages))
	for _, message := range messages {
		require.Equal(f.t, "cancelled-turn", message.TurnID)
		require.NoError(f.t, repo.RehydrateMessagePayload(f.ctx, message))
		byID[message.ID] = message
	}
	outputA, ok := models.ExtractShellExecOutput(byID["shell-a"].Metadata)
	require.True(f.t, ok)
	require.Equal(f.t, "final a", outputA.Stdout)
	require.Equal(f.t, "complete", byID["shell-a"].Metadata["status"])
	outputB, ok := models.ExtractShellExecOutput(byID["shell-b"].Metadata)
	require.True(f.t, ok)
	require.Equal(f.t, "final b", outputB.Stdout)
	require.Equal(f.t, "error", byID["shell-b"].Metadata["status"])
	require.Equal(f.t, "Turn cancelled by user", byID["cancelled-notice"].Content)
	turns, err := repo.ListTurnsBySession(f.ctx, "session1")
	require.NoError(f.t, err)
	require.Len(f.t, turns, 1, "late cancelled output must not add a turn")
}

func TestLateCancelledShellHistory(t *testing.T) {
	f := newCancelledShellHistoryFixture(t)
	f.deliverShell("shell-a", "in_progress", streams.ShellExecOutput{Stdout: "running a"}, true)
	f.deliverShell("shell-b", "in_progress", streams.ShellExecOutput{Stdout: "running b"}, true)
	f.deliverPlain("shell-a", "in_progress")
	f.deliverPlain("shell-b", "in_progress")
	f.assertHistoryOnly()

	f.deliverShell("shell-a", "complete", streams.ShellExecOutput{Stdout: "final a"}, false)
	f.deliverShell("shell-b", "error", streams.ShellExecOutput{Stdout: "final b", ExitCode: cancelledShellExitCode(1)}, false)
	f.deliverPlain("shell-a", "complete")
	f.deliverPlain("shell-b", "error")
	f.assertHistoryOnly()
	f.assertStoredHistory(f.repo)

	// A fresh repository read after replay preserves the same history and ownership.
	require.NoError(t, f.database.Close())
	connection, err := db.OpenSQLite(f.path)
	require.NoError(t, err)
	freshDB := sqlx.NewDb(connection, "sqlite3")
	t.Cleanup(func() { _ = freshDB.Close() })
	reopened := sqliterepo.NewWithInitializedDB(freshDB, freshDB, nil)
	f.assertStoredHistory(reopened)
	f.repo = reopened
	f.assertHistoryOnly()
}

func cancelledShellExitCode(value int) *int { return &value }
