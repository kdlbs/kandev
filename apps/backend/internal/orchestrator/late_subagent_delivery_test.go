package orchestrator

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events"
	eventbus "github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	taskservice "github.com/kandev/kandev/internal/task/service"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type lateDeliveryMessageCreator struct {
	*serviceBackedMessageCreator
}

func (m *lateDeliveryMessageCreator) CreateToolCallMessage(
	ctx context.Context,
	taskID, toolCallID, parentToolCallID, title, status, agentSessionID, turnID string,
	normalized *streams.NormalizedPayload,
) error {
	metadata := map[string]interface{}{
		"tool_call_id": toolCallID,
		"title":        title,
		"status":       status,
	}
	if parentToolCallID != "" {
		metadata["parent_tool_call_id"] = parentToolCallID
	}
	if normalized != nil {
		metadata["normalized"] = normalized
	}
	msgType := "tool_call"
	if normalized != nil {
		msgType = normalized.Kind().ToMessageType()
	}
	_, err := m.svc.CreateMessage(ctx, &taskservice.CreateMessageRequest{
		TaskSessionID: agentSessionID,
		TaskID:        taskID,
		TurnID:        turnID,
		Content:       title,
		AuthorType:    "agent",
		Type:          msgType,
		Metadata:      metadata,
	})
	return err
}

func (m *lateDeliveryMessageCreator) CreateAgentMessage(
	ctx context.Context,
	taskID, content, agentSessionID, turnID, parentToolCallID string,
) error {
	metadata := map[string]interface{}{}
	if parentToolCallID != "" {
		metadata["parent_tool_call_id"] = parentToolCallID
	}
	_, err := m.svc.CreateMessage(ctx, &taskservice.CreateMessageRequest{
		TaskSessionID: agentSessionID,
		TaskID:        taskID,
		TurnID:        turnID,
		Content:       content,
		AuthorType:    "agent",
		Metadata:      metadata,
	})
	return err
}

func (m *lateDeliveryMessageCreator) CreateAgentMessageStreaming(
	ctx context.Context,
	messageID, taskID, content, agentSessionID, turnID, parentToolCallID string,
) error {
	metadata := map[string]interface{}{}
	if parentToolCallID != "" {
		metadata["parent_tool_call_id"] = parentToolCallID
	}
	_, err := m.svc.CreateMessageWithID(ctx, messageID, &taskservice.CreateMessageRequest{
		TaskSessionID: agentSessionID,
		TaskID:        taskID,
		TurnID:        turnID,
		Content:       content,
		AuthorType:    "agent",
		Metadata:      metadata,
	})
	return err
}

func (m *lateDeliveryMessageCreator) AppendAgentMessage(ctx context.Context, messageID, additionalContent string) error {
	return m.svc.AppendMessageContent(ctx, messageID, additionalContent)
}

func (m *lateDeliveryMessageCreator) CreateThinkingMessageStreaming(
	ctx context.Context,
	messageID, taskID, content, agentSessionID, turnID, parentToolCallID string,
) error {
	metadata := map[string]interface{}{"thinking": content}
	if parentToolCallID != "" {
		metadata["parent_tool_call_id"] = parentToolCallID
	}
	_, err := m.svc.CreateMessageWithID(ctx, messageID, &taskservice.CreateMessageRequest{
		TaskSessionID: agentSessionID,
		TaskID:        taskID,
		TurnID:        turnID,
		Content:       "",
		AuthorType:    "agent",
		Type:          "thinking",
		Metadata:      metadata,
	})
	return err
}

func (m *lateDeliveryMessageCreator) AppendThinkingMessage(ctx context.Context, messageID, additionalContent string) error {
	return m.svc.AppendThinkingContent(ctx, messageID, additionalContent)
}

func lateDeliveryService(
	t *testing.T,
	repo *sqliterepo.Repository,
	taskRepo *mockTaskRepo,
) (*Service, *fakeSubagentContextRecorder) {
	t.Helper()
	svc := createTestService(repo, newMockStepGetter(), taskRepo)
	svc.turnService = &repoTurnService{repo: repo}
	svc.messageCreator = &lateDeliveryMessageCreator{
		serviceBackedMessageCreator: newServiceBackedMessageCreator(repo),
	}
	recorder := &fakeSubagentContextRecorder{}
	svc.subagentContexts = recorder
	return svc, recorder
}

func seedLateDeliveryInvocation(
	t *testing.T,
	repo *sqliterepo.Repository,
	sessionID, executionID, callID, turnID string,
) {
	t.Helper()
	now := time.Now().UTC()
	var turn *string
	if turnID != "" {
		turn = &turnID
	}
	require.NoError(t, repo.UpsertSubagentContext(context.Background(), &models.SubagentContext{
		TaskSessionID: sessionID, TaskID: "task1", ToolCallID: callID,
		AgentExecutionID: executionID, TurnID: turn, Source: "live",
		ObservedAt: now, UpdatedAt: now,
	}))
}

func receiveAndProjectLateDeliveryEvent(
	t *testing.T,
	repo *sqliterepo.Repository,
	event *models.AgentDeliveryEvent,
	canonical bool,
) models.CanonicalAgentDeliveryProjectionResult {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: event.SessionID, SessionID: event.SessionID, TaskID: event.TaskID,
		ExecutorID: "executor-late", AgentExecutionID: event.ExecutionID, Status: "ready",
	}))
	var generations int
	require.NoError(t, repo.DBX().Get(&generations, repo.DBX().Rebind(`
		SELECT COUNT(*) FROM harness_session_generations WHERE session_id = ? AND incarnation_id = ?`),
		event.SessionID, event.IncarnationID))
	if generations == 0 {
		now := time.Now().UTC()
		require.NoError(t, repo.CreateHarnessSessionGeneration(ctx, &models.HarnessSessionGeneration{
			SessionID: event.SessionID, IncarnationID: event.IncarnationID, Generation: 1,
			NativeSessionID: "native-" + event.SessionID, CreationReason: "test",
			CreatedAt: now, CommittedAt: now,
		}))
	}
	inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, event, event.Sequence)
	require.NoError(t, err)
	require.True(t, inserted)
	if canonical {
		result, err := repo.ProjectCanonicalAgentDeliveryEvent(ctx, event, nil)
		require.NoError(t, err)
		return result
	}
	_, err = repo.ProjectAgentDeliveryEvent(ctx, event, nil)
	require.NoError(t, err)
	return models.CanonicalAgentDeliveryProjectionResult{}
}

func lateDeliveryEvent(
	t *testing.T,
	sessionID, executionID, streamID string,
	sequence int64,
	agent streams.AgentEvent,
) *models.AgentDeliveryEvent {
	t.Helper()
	payload, err := json.Marshal(agent)
	require.NoError(t, err)
	return &models.AgentDeliveryEvent{
		TaskID: "task1", SessionID: sessionID, IncarnationID: "late-incarnation",
		ExecutionID: executionID, OwnerGeneration: 1, ExpectedStreamID: streamID,
		HarnessGeneration: 1, StreamID: streamID, Sequence: sequence,
		EventType: agent.Type, Payload: payload, ReceivedAt: time.Now().UTC(),
	}
}

func seedLateDeliveryTurn(t *testing.T, repo *sqliterepo.Repository, sessionID, turnID string, started time.Time, complete bool) {
	t.Helper()
	require.NoError(t, repo.CreateTurn(context.Background(), &models.Turn{
		ID: turnID, TaskSessionID: sessionID, TaskID: "task1",
		StartedAt: started, CreatedAt: started, UpdatedAt: started,
	}))
	if complete {
		require.NoError(t, repo.CompleteTurn(context.Background(), turnID))
	}
}

func lateDeliverySessionState(t *testing.T, repo *sqliterepo.Repository, sessionID string) models.TaskSessionState {
	t.Helper()
	session, err := repo.GetTaskSession(context.Background(), sessionID)
	require.NoError(t, err)
	return session.State
}

func lateDeliveryTaskStateWrites(taskRepo *mockTaskRepo) int {
	taskRepo.mu.Lock()
	defer taskRepo.mu.Unlock()
	total := 0
	for _, count := range taskRepo.stateWrites {
		total += count
	}
	return total
}

func lateDeliverySessionMessageCount(t *testing.T, repo *sqliterepo.Repository, sessionID string) int {
	t.Helper()
	messages, err := repo.ListMessages(context.Background(), sessionID)
	require.NoError(t, err)
	return len(messages)
}

func mustListLateDeliveryTurns(t *testing.T, repo *sqliterepo.Repository, sessionID string) []*models.Turn {
	t.Helper()
	turns, err := repo.ListTurnsBySession(context.Background(), sessionID)
	require.NoError(t, err)
	return turns
}

// @covers AC-AGENTS-BACKGROUND-WORK-002.1, AC-AGENTS-BACKGROUND-WORK-002.2
func TestLateSubagentDelivery(t *testing.T) {
	t.Run("settled session ignores late child output and launch completion", func(t *testing.T) {
		ctx := context.Background()
		repo := setupTestRepo(t)
		seedSession(t, repo, "task1", "session1", "step1", "late-incarnation")
		session, err := repo.GetTaskSession(ctx, "session1")
		require.NoError(t, err)
		session.State = models.TaskSessionStateWaitingForInput
		require.NoError(t, repo.UpdateTaskSession(ctx, session))
		base := time.Now().UTC().Add(-2 * time.Hour)
		seedLateDeliveryTurn(t, repo, "session1", "turn-a", base, true)
		seedLateDeliveryInvocation(t, repo, "session1", "exec-a", "launch-a", "turn-a")
		require.NoError(t, repo.CreateMessage(ctx, &models.Message{
			ID: "launch-card", TaskSessionID: "session1", TaskID: "task1",
			TurnID: "turn-a", AuthorType: models.MessageAuthorAgent,
			Type: models.MessageTypeToolExecute, Content: "Task",
			Metadata: map[string]any{
				"tool_call_id": "launch-a", "title": "Task", "status": "running",
			},
		}))
		taskRepo := newMockTaskRepo()
		seedMockTaskState(taskRepo, "task1", v1.TaskStateReview)
		svc, recorder := lateDeliveryService(t, repo, taskRepo)
		eventBus := &recordingEventBus{}
		svc.eventBus = eventBus
		turnsBefore := lateDeliverySessionMessageCount(t, repo, "session1")
		require.Equal(t, 1, turnsBefore)

		streamID := "late-delivery-stream"
		reasoning := lateDeliveryEvent(t, "session1", "exec-a", streamID, 1, streams.AgentEvent{
			Type: streams.EventTypeReasoning, ReasoningText: "late child reasoning",
			ParentToolCallID:       "launch-a",
			CanonicalMessageBaseID: "late-reasoning", CanonicalMessageID: "late-reasoning",
		})
		reasoningResult := receiveAndProjectLateDeliveryEvent(t, repo, reasoning, true)
		require.NotEmpty(t, reasoningResult.CanonicalMessageID)
		require.Zero(t, openTurnCount(t, repo, "session1"))
		require.Equal(t, models.TaskSessionStateWaitingForInput, lateDeliverySessionState(t, repo, "session1"))

		// Lifecycle publishes the original child evidence and the committed canonical row.
		svc.handleAgentStreamEvent(ctx, &lifecycle.AgentStreamEventPayload{
			TaskID: "task1", SessionID: "session1", ExecutionID: "exec-a",
			Data: &lifecycle.AgentStreamEventData{
				Type: streams.EventTypeReasoning, Text: "late child reasoning",
				ParentToolCallID: "launch-a",
			},
		})
		svc.handleAgentStreamEvent(ctx, &lifecycle.AgentStreamEventPayload{
			TaskID: "task1", SessionID: "session1", ExecutionID: "exec-a",
			Data: &lifecycle.AgentStreamEventData{
				Type: "thinking_streaming", MessageID: reasoningResult.CanonicalMessageID,
				Text: "late child reasoning", MessageType: "thinking", CanonicalProjection: true,
			},
		})
		require.Zero(t, openTurnCount(t, repo, "session1"))
		require.Equal(t, models.TaskSessionStateWaitingForInput, lateDeliverySessionState(t, repo, "session1"))
		require.Zero(t, lateDeliveryTaskStateWrites(taskRepo))
		reasoningMessage, err := repo.GetMessage(ctx, reasoningResult.CanonicalMessageID)
		require.NoError(t, err)
		require.Equal(t, "turn-a", reasoningMessage.TurnID)
		require.Equal(t, "launch-a", reasoningMessage.Metadata["parent_tool_call_id"])

		text := lateDeliveryEvent(t, "session1", "exec-a", streamID, 2, streams.AgentEvent{
			Type: streams.EventTypeMessageChunk, Text: "late child answer",
			ParentToolCallID:       "launch-a",
			CanonicalMessageBaseID: "late-text", CanonicalMessageID: "late-text",
		})
		textResult := receiveAndProjectLateDeliveryEvent(t, repo, text, true)
		require.NotEmpty(t, textResult.CanonicalMessageID)
		svc.handleAgentStreamEvent(ctx, &lifecycle.AgentStreamEventPayload{
			TaskID: "task1", SessionID: "session1", ExecutionID: "exec-a",
			Data: &lifecycle.AgentStreamEventData{
				Type: streams.EventTypeMessageChunk, Text: "late child answer",
				ParentToolCallID: "launch-a",
			},
		})
		svc.handleAgentStreamEvent(ctx, &lifecycle.AgentStreamEventPayload{
			TaskID: "task1", SessionID: "session1", ExecutionID: "exec-a",
			Data: &lifecycle.AgentStreamEventData{
				Type: "message_streaming", MessageID: textResult.CanonicalMessageID,
				Text: "late child answer", MessageType: "message", CanonicalProjection: true,
			},
		})
		require.Zero(t, openTurnCount(t, repo, "session1"))
		require.Equal(t, models.TaskSessionStateWaitingForInput, lateDeliverySessionState(t, repo, "session1"))
		require.Zero(t, lateDeliveryTaskStateWrites(taskRepo))
		require.Equal(t, 3, lateDeliverySessionMessageCount(t, repo, "session1"))
		textMessage, err := repo.GetMessage(ctx, textResult.CanonicalMessageID)
		require.NoError(t, err)
		require.Equal(t, "turn-a", textMessage.TurnID)
		require.Equal(t, "late child answer", textMessage.Content)

		// Fresh service (volatile ownership cleared) handles a completed launch update
		// without parent metadata and updates only the existing card.
		freshSvc, freshRecorder := lateDeliveryService(t, repo, taskRepo)
		freshBus := &recordingEventBus{}
		freshSvc.eventBus = freshBus
		completedLaunch := streams.NewSubagentTask("Late subagent", "Explore", "general-purpose")
		completedLaunch.SubagentTask().Status = "completed"
		completedLaunch.SetBackgroundWorkIdentity(streams.BackgroundWorkKindSubagent, "late-child", false, true)
		launchUpdate := &lifecycle.AgentStreamEventPayload{
			TaskID: "task1", SessionID: "session1", ExecutionID: "exec-a",
			Data: &lifecycle.AgentStreamEventData{
				Type: "tool_update", ToolCallID: "launch-a",
				ToolStatus: agentEventComplete, ToolTitle: "Task",
				Normalized: completedLaunch,
			},
		}
		freshSvc.handleAgentStreamEvent(ctx, launchUpdate)
		// Repeat after the first terminal frame cleared any volatile tracking.
		freshSvc.handleAgentStreamEvent(ctx, launchUpdate)
		require.Zero(t, openTurnCount(t, repo, "session1"))
		require.Equal(t, models.TaskSessionStateWaitingForInput, lateDeliverySessionState(t, repo, "session1"))
		require.Zero(t, lateDeliveryTaskStateWrites(taskRepo))
		require.Equal(t, 3, lateDeliverySessionMessageCount(t, repo, "session1"))
		card, err := repo.GetMessage(ctx, "launch-card")
		require.NoError(t, err)
		require.Equal(t, "complete", card.Metadata["status"])
		require.Equal(t, "turn-a", card.TurnID)
		require.Empty(t, recorder.all())
		freshRequests := freshRecorder.all()
		require.Len(t, freshRequests, 2)
		for _, request := range freshRequests {
			require.Equal(t, "launch-a", request.ToolCallID)
			require.Equal(t, "turn-a", request.TurnID)
			require.Equal(t, agentEventComplete, request.ToolStatus)
		}
		for _, published := range freshBus.events {
			require.NotEqual(t, events.TaskSessionStateChanged, published.subject)
			require.NotEqual(t, events.TaskSessionActivityChanged, published.subject)
		}
		for _, published := range eventBus.events {
			require.NotEqual(t, events.TaskSessionStateChanged, published.subject)
			require.NotEqual(t, events.TaskSessionActivityChanged, published.subject)
		}

		// A background completion observation and a repeated terminal update remain
		// history-only and cannot revive or complete the settled session.
		finished := time.Now().UTC()
		freshSvc.handleAgentStreamEvent(ctx, &lifecycle.AgentStreamEventPayload{
			TaskID: "task1", SessionID: "session1", ExecutionID: "exec-a",
			Data: &lifecycle.AgentStreamEventData{
				Type:       streams.EventTypeBackgroundComplete,
				ToolCallID: "launch-a",
				BackgroundWork: &streams.WorkloadRunObservation{
					SessionID: "session1", WorkID: "launch-a",
					Kind: streams.WorkloadKindSubagent, State: streams.RunStateCompleted,
					SourceCallID: "launch-a", FinishedAt: &finished,
				},
			},
		})
		require.Zero(t, openTurnCount(t, repo, "session1"))
		require.Equal(t, models.TaskSessionStateWaitingForInput, lateDeliverySessionState(t, repo, "session1"))
		require.Zero(t, lateDeliveryTaskStateWrites(taskRepo))
		require.Equal(t, 3, lateDeliverySessionMessageCount(t, repo, "session1"))
		for _, published := range freshBus.events {
			require.NotEqual(t, events.TaskSessionStateChanged, published.subject)
		}
	})

	t.Run("newer successor and stale execution remain unchanged", func(t *testing.T) {
		ctx := context.Background()
		repo := setupTestRepo(t)
		seedSession(t, repo, "task1", "session1", "step1", "late-incarnation")
		session, err := repo.GetTaskSession(ctx, "session1")
		require.NoError(t, err)
		session.State = models.TaskSessionStateWaitingForInput
		require.NoError(t, repo.UpdateTaskSession(ctx, session))
		base := time.Now().UTC().Add(-2 * time.Hour)
		seedLateDeliveryTurn(t, repo, "session1", "turn-a", base, true)
		seedLateDeliveryTurn(t, repo, "session1", "turn-b", base.Add(time.Hour), false)
		seedLateDeliveryInvocation(t, repo, "session1", "exec-a", "launch-a", "turn-a")
		require.NoError(t, repo.CreateMessage(ctx, &models.Message{
			ID: "successor-message", TaskSessionID: "session1", TaskID: "task1",
			TurnID: "turn-b", AuthorType: models.MessageAuthorAgent,
			Type: models.MessageTypeMessage, Content: "successor owns this turn",
		}))
		require.NoError(t, repo.CreateMessage(ctx, &models.Message{
			ID: "launch-card", TaskSessionID: "session1", TaskID: "task1",
			TurnID: "turn-a", AuthorType: models.MessageAuthorAgent,
			Type: models.MessageTypeToolExecute, Content: "Task",
			Metadata: map[string]any{
				"tool_call_id": "launch-a", "title": "Task", "status": "running",
			},
		}))
		taskRepo := newMockTaskRepo()
		seedMockTaskState(taskRepo, "task1", v1.TaskStateReview)
		svc, _ := lateDeliveryService(t, repo, taskRepo)
		eventBus := &recordingEventBus{}
		svc.eventBus = eventBus
		streamID := "late-successor-stream"
		child := lateDeliveryEvent(t, "session1", "exec-a", streamID, 1, streams.AgentEvent{
			Type: streams.EventTypeMessageChunk, Text: "late old child",
			ParentToolCallID:       "launch-a",
			CanonicalMessageBaseID: "late-old-child", CanonicalMessageID: "late-old-child",
		})
		result := receiveAndProjectLateDeliveryEvent(t, repo, child, true)
		require.NotEmpty(t, result.CanonicalMessageID)
		require.Equal(t, 1, openTurnCount(t, repo, "session1"))
		require.Equal(t, models.TaskSessionStateWaitingForInput, lateDeliverySessionState(t, repo, "session1"))

		svc.handleAgentStreamEvent(ctx, &lifecycle.AgentStreamEventPayload{
			TaskID: "task1", SessionID: "session1", ExecutionID: "exec-a",
			Data: &lifecycle.AgentStreamEventData{
				Type: streams.EventTypeMessageChunk, Text: "late old child",
				ParentToolCallID: "launch-a",
			},
		})
		// A stale terminal launch update with no parent metadata must not wake the
		// waiting session or touch the successor turn.
		svc.handleAgentStreamEvent(ctx, &lifecycle.AgentStreamEventPayload{
			TaskID: "task1", SessionID: "session1", ExecutionID: "exec-a",
			Data: &lifecycle.AgentStreamEventData{
				Type: "tool_update", ToolCallID: "launch-a",
				ToolStatus: agentEventComplete, ToolTitle: "Task",
			},
		})
		// A nested tool fallback from the old child attaches under its origin turn.
		nested := &lifecycle.AgentStreamEventPayload{
			TaskID: "task1", SessionID: "session1", ExecutionID: "exec-a",
			Data: &lifecycle.AgentStreamEventData{
				Type: agentEventToolCall, ToolCallID: "child-tool",
				ParentToolCallID: "launch-a", ToolStatus: "running",
				ToolTitle: "late child nested tool", Normalized: streams.NewReadFile("/tmp/child.txt", 0, 0),
			},
		}
		svc.handleAgentStreamEvent(ctx, nested)
		require.Equal(t, 1, openTurnCount(t, repo, "session1"))
		require.Equal(t, models.TaskSessionStateWaitingForInput, lateDeliverySessionState(t, repo, "session1"))
		require.Zero(t, lateDeliveryTaskStateWrites(taskRepo))
		turnB, err := repo.GetTurn(ctx, "turn-b")
		require.NoError(t, err)
		require.Nil(t, turnB.CompletedAt)
		successor, err := repo.GetMessage(ctx, "successor-message")
		require.NoError(t, err)
		require.Equal(t, "successor owns this turn", successor.Content)
		require.Equal(t, "turn-b", successor.TurnID)
		childMessage, err := repo.GetMessage(ctx, result.CanonicalMessageID)
		require.NoError(t, err)
		require.Equal(t, "turn-a", childMessage.TurnID)
		messages, err := repo.ListMessages(ctx, "session1")
		require.NoError(t, err)
		var nestedMessage *models.Message
		for _, message := range messages {
			if message.Metadata["tool_call_id"] == "child-tool" {
				nestedMessage = message
				break
			}
		}
		require.NotNil(t, nestedMessage, "fallback nested tool card should use its proven origin")
		require.Equal(t, "turn-a", nestedMessage.TurnID)
		require.Equal(t, "launch-a", nestedMessage.Metadata["parent_tool_call_id"])
		for _, published := range eventBus.events {
			require.NotEqual(t, events.TaskSessionStateChanged, published.subject)
			require.NotEqual(t, events.TaskSessionActivityChanged, published.subject)
		}
	})

	t.Run("fallback manager emission persists under origin with active successor", func(t *testing.T) {
		ctx := context.Background()
		repo := setupTestRepo(t)
		seedSession(t, repo, "task1", "session1", "step1", "late-incarnation")
		session, err := repo.GetTaskSession(ctx, "session1")
		require.NoError(t, err)
		session.State = models.TaskSessionStateWaitingForInput
		require.NoError(t, repo.UpdateTaskSession(ctx, session))
		base := time.Now().UTC().Add(-2 * time.Hour)
		seedLateDeliveryTurn(t, repo, "session1", "turn-a", base, true)
		seedLateDeliveryTurn(t, repo, "session1", "turn-b", base.Add(time.Hour), false)
		seedLateDeliveryInvocation(t, repo, "session1", "exec-fallback", "launch-fallback", "turn-a")
		require.NoError(t, repo.CreateMessage(ctx, &models.Message{
			ID: "successor-fallback-message", TaskSessionID: "session1", TaskID: "task1",
			TurnID: "turn-b", AuthorType: models.MessageAuthorAgent,
			Type: models.MessageTypeMessage, Content: "successor owns this turn",
		}))
		taskRepo := newMockTaskRepo()
		seedMockTaskState(taskRepo, "task1", v1.TaskStateReview)
		svc, _ := lateDeliveryService(t, repo, taskRepo)

		log := testLogger()
		eventBus := eventbus.NewMemoryEventBus(log)
		t.Cleanup(eventBus.Close)
		w := watcher.NewWatcher(eventBus, watcher.EventHandlers{
			OnAgentStreamEvent: svc.handleAgentStreamEvent,
		}, "late-fallback-manager", log)
		require.NoError(t, w.Start(ctx))
		t.Cleanup(func() { require.NoError(t, w.Stop()) })

		manager := lifecycle.NewManager(nil, eventBus, nil, nil, nil, nil,
			lifecycle.ExecutorFallbackWarn, t.TempDir(), log)
		execution := &lifecycle.AgentExecution{
			ID: "exec-fallback", TaskID: "task1", SessionID: "session1",
			Status: v1.AgentStatusRunning, StartedAt: time.Now().UTC(),
		}
		execution.MarkSessionInitializedForTesting()
		require.NoError(t, manager.ExecutionStoreForTesting().Add(execution))

		manager.HandleAgentEventForTesting(execution, streams.AgentEvent{
			Type: streams.EventTypeMessageChunk, Text: "late child fallback\n", ParentToolCallID: "launch-fallback",
		})
		manager.HandleAgentEventForTesting(execution, streams.AgentEvent{
			Type: streams.EventTypeReasoning, ReasoningText: "late child thought\n", ParentToolCallID: "launch-fallback",
		})
		svc.saveAgentTextIfPresent(ctx, &lifecycle.AgentStreamEventPayload{
			TaskID: "task1", SessionID: "session1", ExecutionID: "exec-fallback",
			Data: &lifecycle.AgentStreamEventData{
				Type: streams.EventTypeMessageChunk, Text: "late child accumulated",
				ParentToolCallID: "launch-fallback",
			},
		})

		messages, err := repo.ListMessages(ctx, "session1")
		require.NoError(t, err)
		var childMessage, thinkingMessage, accumulatedMessage *models.Message
		for _, message := range messages {
			if message.Content == "late child fallback\n" {
				childMessage = message
			}
			if message.Content == "late child accumulated" {
				accumulatedMessage = message
			}
			if message.Type == models.MessageTypeThinking && message.Metadata["thinking"] == "late child thought\n" {
				thinkingMessage = message
			}
		}
		require.NotNil(t, childMessage, "fallback child text must persist")
		require.Equal(t, "turn-a", childMessage.TurnID)
		require.Equal(t, "launch-fallback", childMessage.Metadata["parent_tool_call_id"])
		require.NotNil(t, thinkingMessage, "fallback child reasoning must persist")
		require.Equal(t, "turn-a", thinkingMessage.TurnID)
		require.Equal(t, "launch-fallback", thinkingMessage.Metadata["parent_tool_call_id"])
		require.NotNil(t, accumulatedMessage, "accumulated fallback child text must persist")
		require.Equal(t, "turn-a", accumulatedMessage.TurnID)
		require.Equal(t, "launch-fallback", accumulatedMessage.Metadata["parent_tool_call_id"])
		require.Len(t, messages, 4)
		require.Equal(t, 2, len(mustListLateDeliveryTurns(t, repo, "session1")),
			"fallback child output must not create or borrow a successor turn")
		successor, err := repo.GetMessage(ctx, "successor-fallback-message")
		require.NoError(t, err)
		require.Equal(t, "successor owns this turn", successor.Content)
		require.Equal(t, "turn-b", successor.TurnID)
		turnB, err := repo.GetTurn(ctx, "turn-b")
		require.NoError(t, err)
		require.Nil(t, turnB.CompletedAt)
		require.Equal(t, models.TaskSessionStateWaitingForInput, lateDeliverySessionState(t, repo, "session1"))
		require.Zero(t, lateDeliveryTaskStateWrites(taskRepo))
	})

	t.Run("open parent and autonomous root controls", func(t *testing.T) {
		ctx := context.Background()
		repo := setupTestRepo(t)
		seedSession(t, repo, "task1", "session1", "step1", "late-incarnation")
		base := time.Now().UTC().Add(-time.Hour)
		seedLateDeliveryTurn(t, repo, "session1", "turn-open", base, false)
		seedLateDeliveryInvocation(t, repo, "session1", "exec-a", "launch-open", "turn-open")
		taskRepo := newMockTaskRepo()
		svc, _ := lateDeliveryService(t, repo, taskRepo)
		streamID := "late-open-stream"
		child := lateDeliveryEvent(t, "session1", "exec-a", streamID, 1, streams.AgentEvent{
			Type: streams.EventTypeMessageChunk, Text: "child while parent open",
			ParentToolCallID:       "launch-open",
			CanonicalMessageBaseID: "open-child", CanonicalMessageID: "open-child",
		})
		result := receiveAndProjectLateDeliveryEvent(t, repo, child, true)
		require.NotEmpty(t, result.CanonicalMessageID)
		require.Equal(t, 1, openTurnCount(t, repo, "session1"))
		message, err := repo.GetMessage(ctx, result.CanonicalMessageID)
		require.NoError(t, err)
		require.Equal(t, "turn-open", message.TurnID)
		require.Equal(t, "launch-open", message.Metadata["parent_tool_call_id"])
		require.Equal(t, models.TaskSessionStateRunning, lateDeliverySessionState(t, repo, "session1"))
		svc.handleAgentStreamEvent(ctx, &lifecycle.AgentStreamEventPayload{
			TaskID: "task1", SessionID: "session1", ExecutionID: "exec-a",
			Data: &lifecycle.AgentStreamEventData{
				Type: streams.EventTypeMessageChunk, Text: "child while parent open",
				ParentToolCallID: "launch-open",
			},
		})
		require.Equal(t, 1, openTurnCount(t, repo, "session1"))
		require.Equal(t, models.TaskSessionStateRunning, lateDeliverySessionState(t, repo, "session1"))

		// Autonomous root output still creates and owns an ordinary turn.
		rootRepo := setupTestRepo(t)
		seedSession(t, rootRepo, "task1", "session1", "step1", "late-incarnation")
		session, err := rootRepo.GetTaskSession(ctx, "session1")
		require.NoError(t, err)
		session.State = models.TaskSessionStateWaitingForInput
		require.NoError(t, rootRepo.UpdateTaskSession(ctx, session))
		rootTaskRepo := newMockTaskRepo()
		seedMockTaskState(rootTaskRepo, "task1", v1.TaskStateReview)
		rootSvc, _ := lateDeliveryService(t, rootRepo, rootTaskRepo)
		root := lateDeliveryEvent(t, "session1", "exec-root", "late-root-stream", 1, streams.AgentEvent{
			Type: streams.EventTypeMessageChunk, Text: "autonomous root work",
			CanonicalMessageBaseID: "root-work", CanonicalMessageID: "root-work",
		})
		rootResult := receiveAndProjectLateDeliveryEvent(t, rootRepo, root, true)
		require.NotEmpty(t, rootResult.CanonicalMessageID)
		turns, err := rootRepo.ListTurnsBySession(ctx, "session1")
		require.NoError(t, err)
		require.Len(t, turns, 1)
		require.Nil(t, turns[0].CompletedAt)
		rootMessage, err := rootRepo.GetMessage(ctx, rootResult.CanonicalMessageID)
		require.NoError(t, err)
		require.Equal(t, turns[0].ID, rootMessage.TurnID)
		rootSvc.handleAgentStreamEvent(ctx, &lifecycle.AgentStreamEventPayload{
			TaskID: "task1", SessionID: "session1", ExecutionID: "exec-root",
			Data: &lifecycle.AgentStreamEventData{
				Type: streams.EventTypeMessageChunk, Text: "autonomous root work",
			},
		})
		require.Equal(t, 1, openTurnCount(t, rootRepo, "session1"))
		require.Equal(t, models.TaskSessionStateWaitingForInput, lateDeliverySessionState(t, rootRepo, "session1"))
	})
}
