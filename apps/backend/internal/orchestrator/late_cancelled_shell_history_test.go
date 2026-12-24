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

func TestSettledToolUpdateBackgroundAccounting(t *testing.T) {
	t.Run("live monitor terminal update clears its background hold", func(t *testing.T) {
		f := newCancelledShellHistoryFixture(t)
		svc := f.service
		const id = "live-monitor"
		svc.recordToolOwnership("session1", id, "exec-1", toolOwnershipBackground)
		svc.registerBackgroundWorkKind("session1", id, "exec-1", "task-1", streams.BackgroundWorkKindMonitor)
		require.True(t, svc.hasBackgroundTask("session1", id, "exec-1"))

		payload := &lifecycle.AgentStreamEventPayload{
			TaskID: "task1", SessionID: "session1", ExecutionID: "exec-1",
			Data: &lifecycle.AgentStreamEventData{
				Type: "tool_update", ToolCallID: id, ToolStatus: "complete",
				Normalized: monitorGenericPayload(true),
			},
		}
		svc.handleToolUpdateEvent(f.ctx, payload)
		require.False(t, payload.Data.SettledToolUpdate)
		require.False(t, svc.hasBackgroundTask("session1", id, "exec-1"))
	})

	t.Run("historical monitor terminal update clears matching hold without wake", func(t *testing.T) {
		f := newCancelledShellHistoryFixture(t)
		svc := f.service
		const id = "old-monitor"
		svc.recordToolOwnership("session1", id, "exec-1", toolOwnershipBackground)
		svc.registerBackgroundWorkKind("session1", id, "exec-1", "task-1", streams.BackgroundWorkKindMonitor)
		require.True(t, svc.hasBackgroundTask("session1", id, "exec-1"))
		require.NoError(t, f.repo.CreateMessage(f.ctx, &models.Message{
			ID: id, TaskID: "task1", TaskSessionID: "session1", TurnID: "cancelled-turn",
			AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeToolExecute,
			Metadata: map[string]any{
				"tool_call_id": id,
				"normalized":   monitorGenericPayload(false),
				"status":       "in_progress",
			},
		}))

		payload := &lifecycle.AgentStreamEventPayload{
			TaskID: "task1", SessionID: "session1", ExecutionID: "exec-1",
			Data: &lifecycle.AgentStreamEventData{
				Type: "tool_update", ToolCallID: id, ToolStatus: "complete",
				Normalized: monitorGenericPayload(true),
			},
		}
		svc.handleToolUpdateEvent(f.ctx, payload)
		require.True(t, payload.Data.SettledToolUpdate)
		require.Equal(t, "cancelled-turn", payload.Data.TurnID)
		require.False(t, svc.hasBackgroundTask("session1", id, "exec-1"),
			"settled monitor terminal update left its background hold active")
		require.Equal(t, toolOwnershipUnknown, svc.toolOwnership("session1", id, "exec-1"))
		require.Zero(t, f.taskRepo.stateWrites["task1"])
		require.Zero(t, openTurnCount(t, f.repo, "session1"))
		require.Equal(t, models.TaskSessionStateWaitingForInput, lateDeliverySessionState(t, f.repo, "session1"))
	})

	t.Run("historical terminal update leaves reused successor registration", func(t *testing.T) {
		f := newCancelledShellHistoryFixture(t)
		svc := f.service
		const id = "reused-monitor"
		svc.recordToolOwnership("session1", id, "exec-successor", toolOwnershipBackground)
		svc.registerBackgroundWorkKind(
			"session1", id, "exec-successor", "task-1", streams.BackgroundWorkKindMonitor,
		)
		require.NoError(t, f.repo.CreateMessage(f.ctx, &models.Message{
			ID: id, TaskID: "task1", TaskSessionID: "session1", TurnID: "cancelled-turn",
			AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeToolExecute,
			Metadata: map[string]any{
				"tool_call_id": id,
				"normalized":   monitorGenericPayload(false),
				"status":       "in_progress",
			},
		}))

		payload := &lifecycle.AgentStreamEventPayload{
			TaskID: "task1", SessionID: "session1", ExecutionID: "exec-1",
			Data: &lifecycle.AgentStreamEventData{
				Type: "tool_update", ToolCallID: id, ToolStatus: "complete",
				Normalized: monitorGenericPayload(true),
			},
		}
		svc.handleToolUpdateEvent(f.ctx, payload)
		require.True(t, payload.Data.SettledToolUpdate)
		require.True(t, svc.hasBackgroundTask("session1", id, "exec-successor"),
			"historical output cleared a successor's reused tool ID")
		require.Equal(t, toolOwnershipBackground, svc.toolOwnership("session1", id, "exec-successor"))
		require.Zero(t, f.taskRepo.stateWrites["task1"])
		require.Zero(t, openTurnCount(t, f.repo, "session1"))
	})

	t.Run("historical detached shell terminal records observation and clears hold", func(t *testing.T) {
		f := newCancelledShellHistoryFixture(t)
		svc := f.service
		observer := &mockBackgroundWorkObserver{}
		svc.backgroundWorkObserver = observer
		const id = "shell-old"
		require.NoError(t, f.repo.CreateMessage(f.ctx, &models.Message{
			ID: id, TaskID: "task1", TaskSessionID: "session1", TurnID: "cancelled-turn",
			AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeToolExecute,
			Metadata: map[string]any{
				"tool_call_id": id,
				"normalized":   streams.NewShellExec("sleep 600", "", "", 0, true),
				"status":       "cancelled",
			},
		}))
		// A live successor turn must not become the origin of old workload evidence.
		require.NoError(t, f.repo.CreateTurn(f.ctx, &models.Turn{
			ID: "successor-turn", TaskID: "task1", TaskSessionID: "session1",
		}))
		svc.recordToolOwnership("session1", id, "exec-1", toolOwnershipBackground)
		svc.registerBackgroundWorkKind("session1", id, "exec-1", id, streams.BackgroundWorkKindShell)
		require.True(t, svc.hasBackgroundTask("session1", id, "exec-1"))

		payload := &lifecycle.AgentStreamEventPayload{
			TaskID: "task1", SessionID: "session1", ExecutionID: "exec-1",
			Data: &lifecycle.AgentStreamEventData{
				Type: "tool_update", ToolCallID: id, ToolStatus: "complete",
				Normalized: claudeBackgroundShellPayload("sleep 600", true),
				BackgroundWork: &streams.WorkloadRunObservation{
					WorkID: id, Kind: streams.WorkloadKindShell, State: streams.RunStateEnded,
					SourceCallID: id,
				},
			},
		}
		svc.handleToolUpdateEvent(f.ctx, payload)
		require.True(t, payload.Data.SettledToolUpdate)
		require.False(t, svc.hasBackgroundTask("session1", id, "exec-1"))
		require.Equal(t, toolOwnershipUnknown, svc.toolOwnership("session1", id, "exec-1"))
		observations := observer.allObservations()
		require.Len(t, observations, 1)
		require.Equal(t, id, observations[0].WorkID)
		require.Equal(t, streams.RunStateEnded, observations[0].State)
		require.Equal(t, "cancelled-turn", observations[0].OriginTurnID,
			"historical workload evidence borrowed the live successor turn")
		require.Zero(t, f.taskRepo.stateWrites["task1"])
		require.Equal(t, models.TaskSessionStateWaitingForInput, lateDeliverySessionState(t, f.repo, "session1"))
	})

	t.Run("historical same-execution successor with different workload identity is preserved", func(t *testing.T) {
		f := newCancelledShellHistoryFixture(t)
		svc := f.service
		observer := &mockBackgroundWorkObserver{}
		svc.backgroundWorkObserver = observer
		const id = "shell-old"
		require.NoError(t, f.repo.CreateMessage(f.ctx, &models.Message{
			ID: id, TaskID: "task1", TaskSessionID: "session1", TurnID: "cancelled-turn",
			AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeToolExecute,
			Metadata: map[string]any{
				"tool_call_id": id,
				"normalized":   streams.NewShellExec("sleep 600", "", "", 0, true),
				"status":       "cancelled",
			},
		}))
		require.NoError(t, f.repo.CreateTurn(f.ctx, &models.Turn{
			ID: "successor-turn", TaskID: "task1", TaskSessionID: "session1",
		}))
		svc.recordToolOwnership("session1", id, "exec-1", toolOwnershipBackground)
		svc.registerBackgroundWorkKind(
			"session1", id, "exec-1", "successor-work", streams.BackgroundWorkKindShell,
		)
		require.True(t, svc.hasBackgroundTask("session1", id, "exec-1"))

		payload := &lifecycle.AgentStreamEventPayload{
			TaskID: "task1", SessionID: "session1", ExecutionID: "exec-1",
			Data: &lifecycle.AgentStreamEventData{
				Type: "tool_update", ToolCallID: id, ToolStatus: "complete",
				Normalized: claudeBackgroundShellPayload("sleep 600", true),
				BackgroundWork: &streams.WorkloadRunObservation{
					WorkID: id, Kind: streams.WorkloadKindShell, State: streams.RunStateEnded,
					SourceCallID: id,
				},
			},
		}
		svc.handleToolUpdateEvent(f.ctx, payload)
		require.True(t, payload.Data.SettledToolUpdate)
		require.True(t, svc.hasBackgroundTask("session1", id, "exec-1"),
			"old exit removed successor-work")
		require.Equal(t, toolOwnershipBackground, svc.toolOwnership("session1", id, "exec-1"),
			"old exit cleared successor ownership")

		// Replaying the historical exit still preserves the successor binding.
		svc.handleToolUpdateEvent(f.ctx, payload)
		require.True(t, svc.hasBackgroundTask("session1", id, "exec-1"),
			"replayed old exit removed successor-work")
		require.Equal(t, toolOwnershipBackground, svc.toolOwnership("session1", id, "exec-1"),
			"replayed old exit cleared successor ownership")
		observations := observer.allObservations()
		require.Len(t, observations, 2)
		for _, observation := range observations {
			require.Equal(t, id, observation.WorkID)
			require.Equal(t, streams.RunStateEnded, observation.State)
			require.Equal(t, "cancelled-turn", observation.OriginTurnID)
		}
		require.Zero(t, f.taskRepo.stateWrites["task1"])
		require.Equal(t, models.TaskSessionStateWaitingForInput, lateDeliverySessionState(t, f.repo, "session1"))
	})

	t.Run("ambiguous historical plain shell preserves successor foreground and background ownership", func(t *testing.T) {
		for _, hasBackground := range []bool{false, true} {
			f := newCancelledShellHistoryFixture(t)
			svc := f.service
			require.NoError(t, f.repo.CreateTurn(f.ctx, &models.Turn{
				ID: "fresh-turn", TaskID: "task1", TaskSessionID: "session1",
			}))
			ownership := toolOwnershipForeground
			if hasBackground {
				ownership = toolOwnershipBackground
				svc.registerBackgroundWorkKind(
					"session1", "shell-a", "exec-1", "fresh-work", streams.BackgroundWorkKindShell,
				)
			}
			svc.recordToolOwnership("session1", "shell-a", "exec-1", ownership)

			payload := &lifecycle.AgentStreamEventPayload{
				TaskID: "task1", SessionID: "session1", ExecutionID: "exec-1",
				Data: &lifecycle.AgentStreamEventData{
					Type: "tool_update", ToolCallID: "shell-a", TurnID: "cancelled-turn",
					ToolStatus: "complete",
					Normalized: streams.NewShellExec("sleep 600", "/tmp", "", 0, false),
				},
			}
			for attempt := range 2 {
				svc.handleToolUpdateEvent(f.ctx, payload)
				require.True(t, payload.Data.SettledToolUpdate)
				require.Equal(t, ownership, svc.toolOwnership("session1", "shell-a", "exec-1"),
					"attempt %d cleared live successor ownership (background=%v)", attempt, hasBackground)
				require.Equal(t, hasBackground, svc.hasBackgroundTask("session1", "shell-a", "exec-1"),
					"attempt %d changed live successor background hold (background=%v)", attempt, hasBackground)
			}
			require.Zero(t, f.taskRepo.stateWrites["task1"])
			require.Equal(t, models.TaskSessionStateWaitingForInput, lateDeliverySessionState(t, f.repo, "session1"))
		}
	})

	t.Run("replayed historical monitor identity preserves reused call registration", func(t *testing.T) {
		f := newCancelledShellHistoryFixture(t)
		svc := f.service
		const id = "monitor-call"
		require.NoError(t, f.repo.CreateMessage(f.ctx, &models.Message{
			ID: id, TaskID: "task1", TaskSessionID: "session1", TurnID: "cancelled-turn",
			AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeToolExecute,
			Metadata: map[string]any{
				"tool_call_id": id,
				"normalized":   monitorGenericPayload(false),
				"status":       "in_progress",
			},
		}))
		register := func(workID string) {
			svc.recordToolOwnership("session1", id, "exec-1", toolOwnershipBackground)
			svc.registerBackgroundWorkKind(
				"session1", id, "exec-1", workID, streams.BackgroundWorkKindMonitor,
			)
		}
		oldEnd := func() *lifecycle.AgentStreamEventPayload {
			payload := &lifecycle.AgentStreamEventPayload{
				TaskID: "task1", SessionID: "session1", ExecutionID: "exec-1",
				Data: &lifecycle.AgentStreamEventData{
					Type: "tool_update", ToolCallID: id, TurnID: "cancelled-turn",
					ToolStatus: "complete", Normalized: monitorGenericPayload(true),
				},
			}
			svc.handleToolUpdateEvent(f.ctx, payload)
			require.True(t, payload.Data.SettledToolUpdate)
			return payload
		}

		register("task-1")
		oldEnd()
		require.False(t, svc.hasBackgroundTask("session1", id, "exec-1"))
		require.Equal(t, toolOwnershipUnknown, svc.toolOwnership("session1", id, "exec-1"))

		require.NoError(t, f.repo.CreateTurn(f.ctx, &models.Turn{
			ID: "fresh-turn", TaskID: "task1", TaskSessionID: "session1",
		}))
		register("task-2")
		require.True(t, svc.hasBackgroundTask("session1", id, "exec-1"))
		for attempt := range 2 {
			oldEnd()
			require.True(t, svc.hasBackgroundTask("session1", id, "exec-1"),
				"replayed task-1 end removed task-2 (attempt %d)", attempt)
			require.Equal(t, toolOwnershipBackground, svc.toolOwnership("session1", id, "exec-1"),
				"replayed task-1 end cleared task-2 ownership (attempt %d)", attempt)
		}
	})
}
