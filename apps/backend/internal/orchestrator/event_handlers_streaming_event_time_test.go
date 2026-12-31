package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events"
	eventbus "github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

type eventTimeMessageCreator struct {
	*serviceBackedMessageCreator
}

func (m *eventTimeMessageCreator) CreateToolCallMessage(
	ctx context.Context,
	taskID, toolCallID, parentToolCallID, title, status, sessionID, turnID string,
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
	_, err := m.svc.CreateMessage(ctx, &taskservice.CreateMessageRequest{
		TaskSessionID: sessionID,
		TaskID:        taskID,
		TurnID:        turnID,
		Content:       title,
		AuthorType:    "agent",
		Type:          "tool_call",
		Metadata:      metadata,
	})
	return err
}

type eventTimeTurnService struct {
	*repoTurnService
}

func (s *eventTimeTurnService) StartTurn(ctx context.Context, sessionID string) (*models.Turn, error) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	startedAt := models.TurnDeliveryOriginFromContext(ctx).EventTime
	if startedAt.IsZero() || startedAt.After(now) {
		startedAt = now
	}
	turn := &models.Turn{
		ID:            uuid.New().String(),
		TaskSessionID: sessionID,
		TaskID:        session.TaskID,
		StartedAt:     startedAt,
		CreatedAt:     startedAt,
		UpdatedAt:     now,
	}
	if _, err := s.repo.CreateTurnWithStepStamp(ctx, turn); err != nil {
		return nil, err
	}
	return turn, nil
}

func requireEventTimeEqual(t *testing.T, label string, got, want time.Time) {
	t.Helper()
	require.True(t, got.Truncate(time.Microsecond).Equal(want.Truncate(time.Microsecond)),
		"%s = %v, want %v", label, got, want)
}

func TestToolCallMessageUsesEventTime(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-event-time", "session-event-time", "step1")
	log := testLogger()
	memoryBus := eventbus.NewMemoryEventBus(log)
	t.Cleanup(memoryBus.Close)
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	svc.eventBus = memoryBus
	svc.turnService = &eventTimeTurnService{repoTurnService: &repoTurnService{repo: repo}}
	svc.messageCreator = &eventTimeMessageCreator{serviceBackedMessageCreator: newServiceBackedMessageCreator(repo)}
	w := watcher.NewWatcher(memoryBus, watcher.EventHandlers{
		OnAgentStreamEvent: svc.handleAgentStreamEvent,
	}, "event-time-test", log)
	require.NoError(t, w.Start(ctx))
	t.Cleanup(func() { require.NoError(t, w.Stop()) })

	eventTime := time.Date(2026, 12, 30, 8, 30, 0, 0, time.UTC)
	payload := &lifecycle.AgentStreamEventPayload{
		Type:        "agent/event",
		TaskID:      "task-event-time",
		SessionID:   "session-event-time",
		ExecutionID: "exec-event-time",
		Data: &lifecycle.AgentStreamEventData{
			Type:             streams.EventTypeToolCall,
			ToolCallID:       "tool-event-time-1",
			ToolTitle:        "Read file",
			ToolStatus:       "running",
			DeliveryStreamID: "stream-event-time",
			DeliverySequence: 1,
			EventTime:        eventTime,
		},
	}
	require.NoError(t, memoryBus.Publish(ctx, events.BuildAgentStreamSubject("session-event-time"),
		eventbus.NewEvent(events.AgentStream, "test", payload)))

	var toolMessage *models.Message
	require.Eventually(t, func() bool {
		messages, err := repo.ListMessages(ctx, "session-event-time")
		if err != nil {
			return false
		}
		for _, message := range messages {
			if message.Metadata["tool_call_id"] == "tool-event-time-1" {
				toolMessage = message
				return true
			}
		}
		return false
	}, 2*time.Second, 10*time.Millisecond, "tool call message was not created")
	requireEventTimeEqual(t, "created_at", toolMessage.CreatedAt, eventTime)
	require.True(t, toolMessage.UpdatedAt.After(eventTime),
		"updated_at = %v, want current time", toolMessage.UpdatedAt)
	require.WithinDuration(t, time.Now().UTC(), toolMessage.UpdatedAt, time.Minute)

	turns, err := repo.ListTurnsBySession(ctx, "session-event-time")
	require.NoError(t, err)
	require.Len(t, turns, 1)
	requireEventTimeEqual(t, "turn started_at", turns[0].StartedAt, eventTime)
	requireEventTimeEqual(t, "turn created_at", turns[0].CreatedAt, eventTime)
}

func TestReplayPreservesEventTimesThroughBus(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	const (
		taskID      = "replay-time-task"
		sessionID   = "replay-time-session"
		executionID = "replay-time-execution"
		incarnation = "replay-time-incarnation"
		streamID    = "replay-time-stream"
	)
	seedSession(t, repo, taskID, sessionID, "step1", incarnation)
	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	session.State = models.TaskSessionStateWaitingForInput
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	now := time.Now().UTC()
	require.NoError(t, repo.CreateHarnessSessionGeneration(ctx, &models.HarnessSessionGeneration{
		SessionID: sessionID, IncarnationID: incarnation, Generation: 1,
		NativeSessionID: "native-replay", CreationReason: "test",
		CreatedAt: now, CommittedAt: now,
	}))
	seedExecutorRunning(t, repo, sessionID, taskID, executionID)

	base := now.Add(-3 * time.Hour).Truncate(time.Microsecond)
	events := replayWakeEvents(t, sessionID, incarnation, streamID, base)
	stream := journal.Stream{
		SessionID: sessionID, IncarnationID: incarnation, HarnessGeneration: 1,
		StreamID: streamID, HighWater: uint64(len(events)), FirstRetained: 1,
	}
	client := newReplayWakeServer(t, events, stream)

	log := testLogger()
	memoryBus := eventbus.NewMemoryEventBus(log)
	t.Cleanup(memoryBus.Close)
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, taskID, v1.TaskStateInProgress)
	agentMgr := &mockAgentManager{
		repoForExecutionLookup: repo,
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
			return executionID, nil
		},
	}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.eventBus = memoryBus
	svc.turnService = &eventTimeTurnService{repoTurnService: &repoTurnService{repo: repo}}
	svc.messageCreator = &eventTimeMessageCreator{serviceBackedMessageCreator: newServiceBackedMessageCreator(repo)}
	w := watcher.NewWatcher(memoryBus, watcher.EventHandlers{
		OnAgentReady:       svc.handleAgentReady,
		OnAgentStreamEvent: svc.handleAgentStreamEvent,
	}, "replay-event-time-test", log)
	require.NoError(t, w.Start(ctx))
	t.Cleanup(func() { require.NoError(t, w.Stop()) })

	manager := lifecycle.NewManager(nil, memoryBus, nil, nil, nil, nil,
		lifecycle.ExecutorFallbackWarn, t.TempDir(), log)
	t.Cleanup(func() { _ = manager.Stop() })
	manager.SetAgentDeliveryRepository(repo)
	manager.SetExecutorRunningWriter(repo)
	execution := &lifecycle.AgentExecution{
		ID: executionID, TaskID: taskID, SessionID: sessionID,
		Status: v1.AgentStatusReady, StartedAt: now,
		DeliveryMode:              lifecycle.DurableDeliveryV1,
		DeliveryStreamID:          streamID,
		DeliveryIncarnationID:     incarnation,
		DeliveryHarnessGeneration: 1,
		DeliveryDescriptor: &agentctl.DeliveryStatus{
			SessionID: sessionID, IncarnationID: incarnation,
			HarnessGeneration: 1, StreamID: streamID, Stream: &stream,
		},
	}
	execution.SetAgentCtlClientForTesting(client)
	execution.MarkSessionInitializedForTesting()
	execution.SetACPSessionIDForTesting("native-replay")
	require.NoError(t, manager.ExecutionStoreForTesting().Add(execution))
	require.NoError(t, manager.ReplayRecoveredDeliveryForTesting(ctx, execution))

	turns, err := repo.ListTurnsBySession(ctx, sessionID)
	require.NoError(t, err)
	require.Len(t, turns, 2)
	for index, turn := range turns {
		require.NotNil(t, turn.CompletedAt, "wake %d must be completed", index)
		requireEventTimeEqual(t, "turn started_at", turn.StartedAt, events[index*3].CreatedAt)
		requireEventTimeEqual(t, "turn created_at", turn.CreatedAt, events[index*3].CreatedAt)
		requireEventTimeEqual(t, "turn completed_at", *turn.CompletedAt, events[index*3+2].CreatedAt)
		require.True(t, turn.CompletedAt.After(turn.StartedAt), "turn must not complete before it starts")
		require.WithinDuration(t, time.Now().UTC(), turn.UpdatedAt, time.Minute)
	}

	messages, err := repo.ListMessages(ctx, sessionID)
	require.NoError(t, err)
	require.Len(t, messages, 4)
	wantTimes := map[string]time.Time{
		"first wake":     events[0].CreatedAt,
		"First command":  events[1].CreatedAt,
		"second wake":    events[3].CreatedAt,
		"Second command": events[4].CreatedAt,
	}
	for _, message := range messages {
		want, ok := wantTimes[message.Content]
		require.True(t, ok, "unexpected row %q", message.Content)
		requireEventTimeEqual(t, "message "+message.Content+" created_at", message.CreatedAt, want)
		require.WithinDuration(t, time.Now().UTC(), message.UpdatedAt, time.Minute)
	}
}

func TestSuccessorTurnAfterOldTerminalStartsNow(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-successor-time", "session-successor-time", "step1")
	creator := newServiceBackedMessageCreator(repo)
	now := time.Now().UTC()
	oldEventTime := now.Add(-3 * time.Hour)
	turn, err := creator.svc.StartTurn(models.WithDeliveryEventTime(ctx, oldEventTime), "session-successor-time")
	require.NoError(t, err)
	stored, err := repo.GetTurn(ctx, turn.ID)
	require.NoError(t, err)
	require.True(t, stored.StartedAt.After(oldEventTime.Add(time.Hour)),
		"successor turn started_at = %v, want current time rather than old event time %v", stored.StartedAt, oldEventTime)
	require.WithinDuration(t, now, stored.StartedAt, time.Minute)
}

func TestAgentMessagesFromOneEventKeepCreationOrder(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-message-order", "session-message-order", "step1")
	creator := newServiceBackedMessageCreator(repo)
	turn, err := creator.svc.StartTurn(ctx, "session-message-order")
	require.NoError(t, err)
	eventTime := time.Now().UTC().Add(-3 * time.Hour).Truncate(time.Microsecond)
	eventCtx := models.WithDeliveryEventTime(ctx, eventTime)
	first, err := creator.svc.CreateMessage(eventCtx, &taskservice.CreateMessageRequest{
		TaskSessionID: "session-message-order", TaskID: "task-message-order", TurnID: turn.ID,
		Content: "first", AuthorType: "agent", Type: "message",
	})
	require.NoError(t, err)
	second, err := creator.svc.CreateMessage(eventCtx, &taskservice.CreateMessageRequest{
		TaskSessionID: "session-message-order", TaskID: "task-message-order", TurnID: turn.ID,
		Content: "second", AuthorType: "agent", Type: "message",
	})
	require.NoError(t, err)
	storedFirst, err := repo.GetMessage(ctx, first.ID)
	require.NoError(t, err)
	storedSecond, err := repo.GetMessage(ctx, second.ID)
	require.NoError(t, err)
	requireEventTimeEqual(t, "first created_at", storedFirst.CreatedAt, eventTime)
	requireEventTimeEqual(t, "second created_at", storedSecond.CreatedAt, eventTime.Add(time.Microsecond))
	require.True(t, storedSecond.CreatedAt.After(storedFirst.CreatedAt))
}
