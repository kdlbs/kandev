package lifecycle

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func TestIncrementalShellCommittedProjectionCallback(t *testing.T) {
	ctx := context.Background()
	repo, _ := openRetentionLifecycleRepository(t, filepath.Join(t.TempDir(), "fixture.db"))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task", Title: "fixture"}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: "session", TaskID: "task", QueueIncarnationID: "owner"}))
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{ID: "turn", TaskID: "task", TaskSessionID: "session"}))
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{ID: "tool-message", TaskID: "task", TaskSessionID: "session", TurnID: "turn", AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeToolExecute, Metadata: map[string]any{"tool_call_id": "tool", "normalized": streams.NewShellExec("cmd", "", "", 0, false)}}))
	patch, err := streams.EncodeShellOutputPatch(nil, streams.ShellExecOutput{Stdout: "live"}, "epoch", true)
	require.NoError(t, err)
	raw, err := json.Marshal(streams.AgentEvent{Type: streams.EventTypeShellOutputUpdate, ToolCallID: "tool", ToolStatus: "in_progress", ShellOutput: patch, NormalizedPayload: streams.NewShellExec("cmd", "", "", 0, false)})
	require.NoError(t, err)
	event := &models.AgentDeliveryEvent{SessionID: "session", IncarnationID: "owner", HarnessGeneration: 1, StreamID: "stream", Sequence: 1, EventType: streams.EventTypeShellOutputUpdate, Payload: raw}
	_, err = repo.ReceiveAgentDeliveryEvent(ctx, event, 1)
	require.NoError(t, err)
	var callback agentctl.AgentEvent
	sm := NewStreamManager(newTestLogger(), StreamCallbacks{OnAgentEvent: func(_ *AgentExecution, event agentctl.AgentEvent) { callback = event }}, nil, nil)
	execution := &AgentExecution{SessionID: "session", DeliveryMode: DurableDeliveryV1, DeliveryStreamID: "stream", DeliveryIncarnationID: "owner", DeliveryHarnessGeneration: 1}
	require.NoError(t, sm.projectReceivedDeliveryEvent(ctx, execution, repo, event))
	require.True(t, callback.CanonicalProjection)
	require.Equal(t, streams.EventTypeToolUpdate, callback.Type)
	require.Equal(t, "tool-message", callback.CanonicalMessageID)
	message, err := repo.GetMessage(ctx, "tool-message")
	require.NoError(t, err)
	require.NoError(t, repo.RehydrateMessagePayload(ctx, message))
	output, ok := models.ExtractShellExecOutput(message.Metadata)
	require.True(t, ok)
	require.Equal(t, "live", output.Stdout)
}

type cancelledShellFixture struct {
	t         *testing.T
	ctx       context.Context
	path      string
	repo      *tasksqlite.Repository
	database  *sqlx.DB
	manager   *Manager
	eventBus  *MockEventBusWithTracking
	execution *AgentExecution
	streams   *StreamManager
	sequence  int64
	patchBase map[string]*streams.ShellOutputState
	events    []*models.AgentDeliveryEvent
}

func newCancelledShellFixture(t *testing.T) *cancelledShellFixture {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "fixture.db")
	repo, database := openRetentionLifecycleRepository(t, path)
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task", Title: "fixture"}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: "session", TaskID: "task", QueueIncarnationID: "owner"}))
	completedAt := time.Now().UTC()
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{ID: "cancelled-turn", TaskID: "task", TaskSessionID: "session", CompletedAt: &completedAt}))
	for _, id := range []string{"shell-a", "shell-b"} {
		require.NoError(t, repo.CreateMessage(ctx, &models.Message{
			ID: id, TaskID: "task", TaskSessionID: "session", TurnID: "cancelled-turn",
			AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeToolExecute,
			Metadata: map[string]any{
				"tool_call_id": id,
				"normalized":   streams.NewShellExec("sleep 600", "/tmp", "", 0, false),
				"status":       "in_progress",
			},
		}))
	}
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{
		ID: "cancelled-notice", TaskID: "task", TaskSessionID: "session", TurnID: "cancelled-turn",
		AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeStatus,
		Content:  "Turn cancelled by user",
		Metadata: map[string]any{"cancelled": true},
	}))
	manager, eventBus := createTestManagerWithTracking()
	execution := createTestExecution("exec-1", "task", "session")
	execution.Status = v1.AgentStatusReady
	execution.DeliveryMode = DurableDeliveryV1
	execution.DeliveryStreamID = "stream"
	execution.DeliveryIncarnationID = "owner"
	execution.DeliveryHarnessGeneration = 1
	execution.firstActivityOnce.Do(func() {})
	require.NoError(t, manager.executionStore.Add(execution))
	sm := NewStreamManager(newTestLogger(), StreamCallbacks{OnAgentEvent: manager.handleAgentEvent}, nil, nil)
	t.Cleanup(sm.Wait)
	return &cancelledShellFixture{
		t: t, ctx: ctx, path: path, repo: repo, database: database,
		manager: manager, eventBus: eventBus, execution: execution, streams: sm,
		patchBase: make(map[string]*streams.ShellOutputState),
	}
}

func (f *cancelledShellFixture) project(sequence int64, eventType string, payload streams.AgentEvent) {
	f.t.Helper()
	raw, err := json.Marshal(payload)
	require.NoError(f.t, err)
	event := &models.AgentDeliveryEvent{
		SessionID: "session", IncarnationID: "owner", HarnessGeneration: 1,
		StreamID: "stream", Sequence: sequence, EventType: eventType, Payload: raw,
	}
	_, err = f.repo.ReceiveAgentDeliveryEvent(f.ctx, event, sequence)
	require.NoError(f.t, err)
	require.NoError(f.t, f.streams.projectReceivedDeliveryEvent(f.ctx, f.execution, f.repo, event))
	f.events = append(f.events, event)
}

func (f *cancelledShellFixture) deliverShell(toolID, status string, output streams.ShellExecOutput, checkpoint bool) {
	f.t.Helper()
	f.sequence++
	base := f.patchBase[toolID]
	patch, err := streams.EncodeShellOutputPatch(base, output, "epoch", checkpoint)
	require.NoError(f.t, err)
	state, err := streams.ApplyShellOutputPatch(base, patch)
	require.NoError(f.t, err)
	f.patchBase[toolID] = state
	f.project(f.sequence, streams.EventTypeShellOutputUpdate, streams.AgentEvent{
		Type: streams.EventTypeShellOutputUpdate, ToolCallID: toolID, ToolStatus: status,
		ShellOutput: patch, NormalizedPayload: streams.NewShellExec("sleep 600", "/tmp", "", 0, false),
	})
}

func (f *cancelledShellFixture) deliverPlainUpdate(toolID, status string, generation uint64) {
	f.t.Helper()
	f.sequence++
	f.project(f.sequence, streams.EventTypeToolUpdate, streams.AgentEvent{
		Type: streams.EventTypeToolUpdate, ToolCallID: toolID, ToolStatus: status,
		PromptGeneration: generation, NormalizedPayload: streams.NewShellExec("sleep 600", "/tmp", "", 0, false),
	})
}

func (f *cancelledShellFixture) runningEvents() int {
	count := 0
	for _, published := range f.eventBus.PublishedEvents {
		if published.Event != nil && published.Event.Type == events.AgentRunning {
			count++
		}
	}
	return count
}

func (f *cancelledShellFixture) storedMessages(repo *tasksqlite.Repository) map[string]*models.Message {
	f.t.Helper()
	listed, err := repo.ListMessages(f.ctx, "session")
	require.NoError(f.t, err)
	result := make(map[string]*models.Message, len(listed))
	for _, message := range listed {
		require.NoError(f.t, repo.RehydrateMessagePayload(f.ctx, message))
		result[message.ID] = message
	}
	return result
}

func (f *cancelledShellFixture) assertStoredHistory() {
	f.t.Helper()
	messages := f.storedMessages(f.repo)
	require.Len(f.t, messages, 3, "late shell output must keep original rows and the single cancellation")
	outputA, ok := models.ExtractShellExecOutput(messages["shell-a"].Metadata)
	require.True(f.t, ok)
	require.Equal(f.t, "final a", outputA.Stdout)
	require.Equal(f.t, "complete", messages["shell-a"].Metadata["status"])
	outputB, ok := models.ExtractShellExecOutput(messages["shell-b"].Metadata)
	require.True(f.t, ok)
	require.Equal(f.t, "final b", outputB.Stdout)
	require.Equal(f.t, "error", messages["shell-b"].Metadata["status"])
	require.Equal(f.t, "Turn cancelled by user", messages["cancelled-notice"].Content)
	for id, message := range messages {
		require.Equal(f.t, "cancelled-turn", message.TurnID, "message %s moved off the cancelled turn", id)
	}
	turns, err := f.repo.ListTurnsBySession(f.ctx, "session")
	require.NoError(f.t, err)
	require.Len(f.t, turns, 1, "late shell output must not create an extra turn")
}

func TestIncrementalShellCancelledOutput(t *testing.T) {
	t.Run("history", func(t *testing.T) {
		f := newCancelledShellFixture(t)
		f.deliverShell("shell-a", "in_progress", streams.ShellExecOutput{Stdout: "running a"}, true)
		f.deliverShell("shell-b", "in_progress", streams.ShellExecOutput{Stdout: "running b"}, true)
		f.deliverShell("shell-a", "in_progress", streams.ShellExecOutput{Stdout: "running a again"}, false)
		f.deliverShell("shell-a", "complete", streams.ShellExecOutput{Stdout: "final a"}, false)
		f.deliverShell("shell-b", "error", streams.ShellExecOutput{Stdout: "final b", ExitCode: intPtr(1)}, false)
		require.Zero(t, f.runningEvents(), "late cancelled shell output published agent.running")
		require.Equal(t, v1.AgentStatusReady, f.execution.Status)
		f.assertStoredHistory()

		// Plain tool updates to the same records are also history-only.
		f.deliverPlainUpdate("shell-a", "in_progress", 0)
		f.deliverPlainUpdate("shell-b", "error", 0)
		require.Zero(t, f.runningEvents(), "plain late tool update published agent.running")
		require.Equal(t, v1.AgentStatusReady, f.execution.Status)
		f.assertStoredHistory()

		// Replaying stored events and reopening the repository never wakes.
		for _, retained := range f.events {
			require.NoError(t, f.streams.projectReceivedDeliveryEvent(f.ctx, f.execution, f.repo, retained))
		}
		require.Zero(t, f.runningEvents(), "replayed cancelled output published agent.running")
		require.Equal(t, v1.AgentStatusReady, f.execution.Status)
		require.NoError(t, f.database.Close())
		connection, err := db.OpenSQLite(f.path)
		require.NoError(t, err)
		reopenedDB := sqlx.NewDb(connection, "sqlite3")
		t.Cleanup(func() { _ = reopenedDB.Close() })
		reopened := tasksqlite.NewWithInitializedDB(reopenedDB, reopenedDB, nil)
		messages := f.storedMessages(reopened)
		require.Len(t, messages, 3)
		outputA, ok := models.ExtractShellExecOutput(messages["shell-a"].Metadata)
		require.True(t, ok)
		require.Equal(t, "final a", outputA.Stdout)
	})

	t.Run("successor", func(t *testing.T) {
		f := newCancelledShellFixture(t)
		f.manager.handleAgentEvent(f.execution, agentctl.AgentEvent{
			Type: streams.EventTypeToolCall, ToolCallID: "fresh-tool", ToolStatus: "in_progress",
			NormalizedPayload: streams.NewShellExec("sleep 600", "/tmp", "", 0, false),
		})
		require.Equal(t, 1, f.runningEvents(), "genuine fresh tool must wake once")
		active := f.execution.activeToolSnapshot()
		require.NotNil(t, active)
		require.Equal(t, "fresh-tool", active.ToolCallID)
		f.execution.lastActivityAtMu.Lock()
		startedAt := f.execution.lastActivityAt
		f.execution.lastActivityAtMu.Unlock()
		time.Sleep(time.Millisecond)

		f.deliverShell("shell-a", "complete", streams.ShellExecOutput{Stdout: "late a"}, true)
		f.deliverPlainUpdate("shell-a", "complete", 0)
		require.Equal(t, 1, f.runningEvents(), "late old output must not wake again")
		require.Equal(t, v1.AgentStatusRunning, f.execution.Status)
		f.execution.lastActivityAtMu.Lock()
		require.Equal(t, startedAt, f.execution.lastActivityAt, "late old output refreshed successor activity")
		f.execution.lastActivityAtMu.Unlock()
		require.NotNil(t, f.execution.activeToolSnapshot(), "late old output cleared successor tool tracking")
	})

	t.Run("numbered successor reused local id", func(t *testing.T) {
		f := newCancelledShellFixture(t)
		require.NoError(t, f.repo.CreateTurn(f.ctx, &models.Turn{
			ID: "successor-turn", TaskID: "task", TaskSessionID: "session",
		}))
		f.execution.promptGeneration = 5
		f.execution.promptTurnID = "successor-turn"
		f.execution.promptTurnIDs = map[uint64]string{5: "successor-turn"}
		f.execution.dispatchedPromptPending.Store(true)

		// Genuine current-generation work with the reused local ID starts once.
		f.manager.handleAgentEvent(f.execution, agentctl.AgentEvent{
			Type: streams.EventTypeToolCall, ToolCallID: "shell-a", ToolStatus: "in_progress",
			PromptGeneration: 5, NormalizedPayload: streams.NewShellExec("sleep 600", "/tmp", "", 0, false),
		})
		require.Equal(t, 1, f.runningEvents())
		require.Equal(t, v1.AgentStatusRunning, f.execution.Status)
		require.NotNil(t, f.execution.activeToolSnapshot())
		f.execution.lastActivityAtMu.Lock()
		startedAt := f.execution.lastActivityAt
		f.execution.lastActivityAtMu.Unlock()
		time.Sleep(time.Millisecond)

		// The live durable payload (with the successor submission stamped by a
		// peer) still resolves late history without borrowing successor ownership.
		f.sequence++
		latePatch, err := streams.EncodeShellOutputPatch(nil, streams.ShellExecOutput{Stdout: "late old output"}, "late-epoch", true)
		require.NoError(t, err)
		lateEvent := markSettledToolUpdate(f.ctx, f.repo, f.execution, agentctl.AgentEvent{
			Type: streams.EventTypeShellOutputUpdate, ToolCallID: "shell-a", ToolStatus: "in_progress",
			ShellOutput: latePatch, NormalizedPayload: streams.NewShellExec("sleep 600", "/tmp", "", 0, false),
			DeliveryStreamID: "stream", DeliverySequence: uint64(f.sequence),
			DeliverySubmissionID: "successor-submission",
		})
		require.True(t, lateEvent.SettledToolUpdate, "late output must resolve as settled history")
		storedEvent := durableAgentEvent(f.execution, lateEvent)
		require.Equal(t, "successor-submission", storedEvent.SubmissionID,
			"transport receipt identity must stay immutable across settlement")
		var storedPayload agentctl.AgentEvent
		require.NoError(t, json.Unmarshal(storedEvent.Payload, &storedPayload))
		require.Equal(t, "cancelled-turn", storedPayload.TurnID,
			"settled history must keep its original turn rather than borrow the successor turn")
		require.NotEqual(t, "successor-turn", storedPayload.TurnID)
		storedEvent.StreamID, storedEvent.IncarnationID, storedEvent.HarnessGeneration = "stream", "owner", 1
		storedEvent.TaskID, storedEvent.ExecutionID, storedEvent.OwnerGeneration, storedEvent.ExpectedStreamID = "", "", 0, ""
		_, err = f.repo.ReceiveAgentDeliveryEvent(f.ctx, storedEvent, f.sequence)
		require.NoError(t, err)
		require.NoError(t, f.streams.projectReceivedDeliveryEvent(f.ctx, f.execution, f.repo, storedEvent))
		stored, err := f.repo.GetMessage(f.ctx, "shell-a")
		require.NoError(t, err)
		require.NoError(t, f.repo.RehydrateMessagePayload(f.ctx, stored))
		require.Equal(t, "cancelled-turn", stored.TurnID,
			"projection must not attribute late history to the successor")
		lateOutput, ok := models.ExtractShellExecOutput(stored.Metadata)
		require.True(t, ok)
		require.Equal(t, "late old output", lateOutput.Stdout)

		f.deliverShell("shell-a", "complete", streams.ShellExecOutput{Stdout: "old a"}, true)
		f.deliverPlainUpdate("shell-a", "error", 0)
		require.Equal(t, 1, f.runningEvents())
		require.NotNil(t, f.execution.activeToolSnapshot(), "old output cleared successor tool")
		f.execution.lastActivityAtMu.Lock()
		require.Equal(t, startedAt, f.execution.lastActivityAt, "old output refreshed successor activity")
		f.execution.lastActivityAtMu.Unlock()

		// The genuine successor terminal update remains live and cleans up.
		f.deliverPlainUpdate("shell-a", "complete", 5)
		require.Nil(t, f.execution.activeToolSnapshot(), "live successor terminal did not clean up")
	})

	t.Run("reused local id after replacement", func(t *testing.T) {
		f := newCancelledShellFixture(t)
		replacement := createTestExecution("exec-2", "task", "session")
		f.manager.executionStore.Remove("exec-1")
		replacement.Status = v1.AgentStatusReady
		replacement.DeliveryMode = DurableDeliveryV1
		replacement.DeliveryStreamID = "replacement-stream"
		replacement.DeliveryIncarnationID = "owner"
		replacement.DeliveryHarnessGeneration = 1
		replacement.firstActivityOnce.Do(func() {})
		require.NoError(t, f.manager.executionStore.Add(replacement))
		f.manager.handleAgentEvent(replacement, agentctl.AgentEvent{
			Type: streams.EventTypeToolCall, ToolCallID: "shell-a", ToolStatus: "in_progress",
			NormalizedPayload: streams.NewShellExec("sleep 600", "/tmp", "", 0, false),
		})
		require.Equal(t, 1, f.runningEvents())
		f.streams = NewStreamManager(newTestLogger(), StreamCallbacks{OnAgentEvent: f.manager.handleAgentEvent}, nil, nil)
		t.Cleanup(f.streams.Wait)
		f.execution = replacement
		f.deliverPlainUpdate("shell-a", "complete", 0)
		require.Equal(t, 1, f.runningEvents(), "replacement late output must not wake again")
		active := replacement.activeToolSnapshot()
		require.NotNil(t, active, "replacement late output cleared the reused local tool")
		require.Equal(t, "shell-a", active.ToolCallID)
	})
}

func TestIncrementalShellReceiptStableAcrossSettlement(t *testing.T) {
	for _, explicitTurn := range []bool{false, true} {
		name := "derived turn without wire turn id"
		if explicitTurn {
			name = "explicit wire turn id"
		}
		t.Run(name, func(t *testing.T) {
			f := newCancelledShellFixture(t)
			turn, err := f.repo.GetTurn(f.ctx, "cancelled-turn")
			require.NoError(t, err)
			turn.CompletedAt = nil
			require.NoError(t, f.repo.UpdateTurn(f.ctx, turn))
			f.execution.setPromptTurnID(turn.ID)

			wire := agentctl.AgentEvent{
				Type:                      streams.EventTypeToolUpdate,
				ToolCallID:                "shell-a",
				ToolStatus:                "in_progress",
				DeliveryStreamID:          "stream",
				DeliveryIncarnationID:     "owner",
				DeliveryHarnessGeneration: 1,
				DeliverySequence:          1,
				DeliverySubmissionID:      "prompt:original",
				NormalizedPayload:         streams.NewShellExec("sleep 600", "/tmp", "", 0, false),
			}
			if explicitTurn {
				wire.TurnID = turn.ID
			}
			receive := func(settled bool) (*models.AgentDeliveryEvent, bool) {
				resolved := markSettledToolUpdate(f.ctx, f.repo, f.execution, wire)
				require.Equal(t, settled, resolved.SettledToolUpdate)
				require.Equal(t, turn.ID, resolved.TurnID)
				record := durableAgentEvent(f.execution, resolved)
				record.TaskID, record.ExecutionID, record.OwnerGeneration, record.ExpectedStreamID = "", "", 0, ""
				inserted, err := f.repo.ReceiveAgentDeliveryEvent(f.ctx, record, 1)
				require.NoError(t, err)
				return record, inserted
			}

			first, inserted := receive(false)
			require.True(t, inserted)
			require.Equal(t, "prompt:original", first.SubmissionID)
			replayed, inserted := receive(false)
			require.False(t, inserted)
			require.Equal(t, first.SubmissionID, replayed.SubmissionID)
			require.Equal(t, string(first.Payload), string(replayed.Payload))

			completedAt := time.Now().UTC()
			turn.CompletedAt = &completedAt
			require.NoError(t, f.repo.UpdateTurn(f.ctx, turn))
			closed, inserted := receive(true)
			require.False(t, inserted)
			require.Equal(t, first.SubmissionID, closed.SubmissionID,
				"settlement must preserve the transport receipt identity")
			require.Equal(t, string(first.Payload), string(closed.Payload),
				"settlement must preserve the admitted payload")
			var payload agentctl.AgentEvent
			require.NoError(t, json.Unmarshal(closed.Payload, &payload))
			require.Equal(t, "cancelled-turn", payload.TurnID)
		})
	}
}

func TestSettledToolUpdateDoesNotReplaceSuccessorLiveSubmission(t *testing.T) {
	f := newCancelledShellFixture(t)
	require.NoError(t, f.repo.CreateHarnessSessionGeneration(f.ctx, &models.HarnessSessionGeneration{
		SessionID: "session", IncarnationID: "owner", Generation: 1,
		NativeSessionID: "native", CreationReason: "initial",
	}))
	require.NoError(t, f.repo.UpsertExecutorRunning(f.ctx, &models.ExecutorRunning{
		ID: "session", SessionID: "session", TaskID: "task",
		AgentExecutionID: "exec-1", Status: models.ExecutorRunningStatusRunning,
	}))
	_, err := f.repo.PrepareAgentDeliverySubmission(f.ctx, &models.AgentDeliverySubmission{
		ID: "successor-submission", SessionID: "session", IncarnationID: "owner",
		HarnessGeneration: 1, OwnerGeneration: 1, PayloadHash: "successor-hash",
		Payload: []byte(`{"prompt":"successor"}`), State: models.DeliverySubmissionAccepted,
	})
	require.NoError(t, err)
	f.execution.setDeliverySubmissionID("successor-live-submission")

	prepared, err := f.streams.prepareAgentEvent(f.ctx, f.execution, nil, f.repo, agentctl.AgentEvent{
		Type:                      streams.EventTypeToolUpdate,
		ToolCallID:                "shell-a",
		ToolStatus:                "complete",
		DeliveryStreamID:          "stream",
		DeliveryIncarnationID:     "owner",
		DeliveryHarnessGeneration: 1,
		DeliverySequence:          1,
		DeliverySubmissionID:      "successor-submission",
		NormalizedPayload:         streams.NewShellExec("sleep 600", "/tmp", "", 0, false),
	})
	require.NoError(t, err)
	require.False(t, prepared.duplicate)
	require.True(t, prepared.event.SettledToolUpdate)
	require.Equal(t, "successor-submission", prepared.durableEvent.SubmissionID,
		"the receipt keeps the wire submission identity even for settled history")
	var payload agentctl.AgentEvent
	require.NoError(t, json.Unmarshal(prepared.durableEvent.Payload, &payload))
	require.Equal(t, "cancelled-turn", payload.TurnID,
		"historical attribution must remain with the original turn")
	require.Equal(t, "successor-live-submission", f.execution.deliverySubmissionIDSnapshot(),
		"settled history must not replace the successor live submission")
}

func TestIncrementalShellToolStartDoesNotDependOnSubscriber(t *testing.T) {
	ctx := context.Background()
	repo, _ := openRetentionLifecycleRepository(t, filepath.Join(t.TempDir(), "fixture.db"))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task", Title: "fixture"}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: "session", TaskID: "task", QueueIncarnationID: "owner"}))
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{ID: "turn", TaskID: "task", TaskSessionID: "session"}))
	var callback agentctl.AgentEvent
	sm := NewStreamManager(newTestLogger(), StreamCallbacks{OnAgentEvent: func(_ *AgentExecution, event agentctl.AgentEvent) { callback = event }}, nil, nil)
	execution := &AgentExecution{SessionID: "session", DeliveryMode: DurableDeliveryV1, DeliveryStreamID: "stream", DeliveryIncarnationID: "owner", DeliveryHarnessGeneration: 1}
	start := streams.AgentEvent{Type: streams.EventTypeToolCall, ToolCallID: "tool", ToolStatus: "pending", ToolTitle: "cmd", TurnID: "turn", NormalizedPayload: streams.NewShellExec("cmd", "", "", 0, false)}
	raw, err := json.Marshal(start)
	require.NoError(t, err)
	first := &models.AgentDeliveryEvent{SessionID: "session", IncarnationID: "owner", HarnessGeneration: 1, StreamID: "stream", Sequence: 1, EventType: streams.EventTypeToolCall, Payload: raw}
	_, err = repo.ReceiveAgentDeliveryEvent(ctx, first, 1)
	require.NoError(t, err)
	require.NoError(t, sm.projectReceivedDeliveryEvent(ctx, execution, repo, first))
	require.True(t, callback.CanonicalProjection, "a queued callback must already have a canonical tool card")
	message, err := repo.GetMessageByToolCallID(ctx, "session", "tool")
	require.NoError(t, err)
	require.Equal(t, message.ID, callback.CanonicalMessageID)
	patch, err := streams.EncodeShellOutputPatch(nil, streams.ShellExecOutput{Stdout: "output"}, "epoch", true)
	require.NoError(t, err)
	update := start
	update.Type, update.ToolStatus, update.ShellOutput = streams.EventTypeShellOutputUpdate, "in_progress", patch
	raw, err = json.Marshal(update)
	require.NoError(t, err)
	second := *first
	second.Sequence, second.EventType, second.Payload = 2, streams.EventTypeShellOutputUpdate, raw
	_, err = repo.ReceiveAgentDeliveryEvent(ctx, &second, 2)
	require.NoError(t, err)
	require.NoError(t, sm.projectReceivedDeliveryEvent(ctx, execution, repo, &second))
	require.Equal(t, message.ID, callback.CanonicalMessageID)
	require.Equal(t, streams.EventTypeToolUpdate, callback.Type)
	message, err = repo.GetMessage(ctx, message.ID)
	require.NoError(t, err)
	require.NoError(t, repo.RehydrateMessagePayload(ctx, message))
	output, ok := models.ExtractShellExecOutput(message.Metadata)
	require.True(t, ok)
	require.Equal(t, "output", output.Stdout)
}
