package lifecycle

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func TestWakeupHold_DurableLateOutputDoesNotCreateTurnDuringRetirement(t *testing.T) {
	tests := []struct {
		name                 string
		holdState            models.WakeupHoldState
		agentStatus          v1.AgentStatus
		retiring             bool
		retired              bool
		generation           uint64
		wantTurnCount        int
		wantMessageTurnID    string
		wantStreamEventCount int
	}{
		{
			name:                 "late stopped-turn output while hold is arming",
			holdState:            models.WakeupHoldStateArming,
			generation:           1,
			wantTurnCount:        1,
			wantMessageTurnID:    "stopped-turn",
			wantStreamEventCount: 0,
		},
		{
			name:                 "late stopped-turn output while retirement is in progress",
			holdState:            models.WakeupHoldStateHeld,
			retiring:             true,
			generation:           1,
			wantTurnCount:        1,
			wantMessageTurnID:    "stopped-turn",
			wantStreamEventCount: 0,
		},
		{
			name:                 "late stopped-turn output after retirement",
			holdState:            models.WakeupHoldStateBlocked,
			retired:              true,
			generation:           1,
			wantTurnCount:        1,
			wantMessageTurnID:    "stopped-turn",
			wantStreamEventCount: 0,
		},
		{
			name:                 "late stopped-turn output while process remains running",
			holdState:            models.WakeupHoldStateHeld,
			agentStatus:          v1.AgentStatusRunning,
			generation:           1,
			wantTurnCount:        1,
			wantMessageTurnID:    "stopped-turn",
			wantStreamEventCount: 0,
		},
		{
			name:                 "unowned output while arming",
			holdState:            models.WakeupHoldStateArming,
			generation:           0,
			wantTurnCount:        1,
			wantMessageTurnID:    "stopped-turn",
			wantStreamEventCount: 0,
		},
		{
			name:                 "positive control without a hold",
			generation:           1,
			wantTurnCount:        2,
			wantStreamEventCount: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			manager, eventBus := createTestManagerWithTracking()
			execution := createTestExecution("exec", "task", "session")
			execution.Status = tt.agentStatus
			if execution.Status == "" {
				execution.Status = v1.AgentStatusReady
			}
			execution.DeliveryStreamID = "hold-stream:g1"
			execution.DeliveryIncarnationID = "owner"
			execution.DeliveryHarnessGeneration = 1
			if tt.holdState != "" {
				execution.wakeupHold = &models.WakeupHold{
					Revision: "hold-revision", State: tt.holdState, TurnID: "stopped-turn",
					StoppedPromptGeneration: 1,
				}
			}
			execution.wakeupHoldLoaded = true
			execution.wakeupHoldRetiring = tt.retiring
			execution.agentStartedTurnRetired.Store(tt.retired)
			statusBefore := execution.Status
			activityBefore, activitySeenBefore, activityEpochBefore := execution.promptActivitySnapshot()
			require.NoError(t, manager.executionStore.Add(execution))
			require.NoError(t, manager.executionStore.WithPromptLifecycleLock(execution.ID, func(current *AgentExecution) {
				current.promptGeneration = 1
				current.dispatchedPromptGeneration = 1
			}))

			repo, _ := openRetentionLifecycleRepository(t, filepath.Join(t.TempDir(), "wakeup-hold.db"))
			require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: execution.TaskID, Title: "fixture"}))
			require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
				ID: execution.SessionID, TaskID: execution.TaskID, QueueIncarnationID: "owner",
			}))
			require.NoError(t, repo.CreateHarnessSessionGeneration(ctx, &models.HarnessSessionGeneration{
				SessionID: execution.SessionID, IncarnationID: "owner", Generation: 1,
				NativeSessionID: "native-session",
			}))
			completedAt := time.Now().UTC()
			require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
				ID: "stopped-turn", TaskID: execution.TaskID, TaskSessionID: execution.SessionID,
				CompletedAt: &completedAt,
			}))

			event := agentctl.AgentEvent{
				Type:                      streams.EventTypeMessageChunk,
				SessionID:                 execution.SessionID,
				PromptGeneration:          tt.generation,
				Text:                      "late output from the stopped turn",
				DeliveryStreamID:          execution.DeliveryStreamID,
				DeliveryIncarnationID:     execution.DeliveryIncarnationID,
				DeliveryHarnessGeneration: execution.DeliveryHarnessGeneration,
				DeliverySequence:          1,
			}
			if tt.holdState != "" && tt.generation != 0 {
				event.TurnID = "stopped-turn"
			}
			manager.bindWakeupHoldHistoryTurn(execution, &event)
			durableEvent := durableAgentEvent(execution, event)
			_, err := repo.ReceiveAgentDeliveryEvent(ctx, durableEvent, 1)
			require.NoError(t, err)

			require.NoError(t, manager.streamManager.processPreparedAgentEvent(
				ctx,
				execution,
				nil,
				repo,
				preparedAgentEvent{event: event, durableEvent: durableEvent},
				execution.startupAttemptSnapshot(),
			))

			turns, err := repo.ListTurnsBySession(ctx, execution.SessionID)
			require.NoError(t, err)
			require.Len(t, turns, tt.wantTurnCount)
			messages, err := repo.ListMessages(ctx, execution.SessionID)
			require.NoError(t, err)
			require.Len(t, messages, 1)
			require.Equal(t, "late output from the stopped turn", messages[0].Content)
			if tt.wantMessageTurnID != "" {
				require.Equal(t, tt.wantMessageTurnID, messages[0].TurnID)
			} else {
				require.NotEqual(t, "stopped-turn", messages[0].TurnID)
			}
			require.Len(t, eventBus.getStreamEvents(), tt.wantStreamEventCount)
			if tt.wantMessageTurnID != "" {
				require.Equal(t, statusBefore, execution.Status)
				activityAfter, activitySeenAfter, activityEpochAfter := execution.promptActivitySnapshot()
				require.Equal(t, activityBefore, activityAfter, "last activity timestamp")
				require.Equal(t, activitySeenBefore, activitySeenAfter, "prompt activity marker")
				require.Equal(t, activityEpochBefore, activityEpochAfter, "prompt activity epoch")
			}
		})
	}
}

func TestWakeupHold_DurableUnownedWakeupDoesNotProjectConversation(t *testing.T) {
	ctx := context.Background()
	manager, eventBus := createTestManagerWithTracking()
	execution := createTestExecution("exec-unowned-wakeup", "task-unowned-wakeup", "session-unowned-wakeup")
	execution.Status = v1.AgentStatusReady
	execution.DeliveryMode = DurableDeliveryV1
	execution.DeliveryStreamID = "unowned-wakeup-stream"
	execution.DeliveryIncarnationID = "unowned-wakeup-owner"
	execution.DeliveryHarnessGeneration = 1
	execution.wakeupHold = &models.WakeupHold{
		Revision: "blocked-unowned-wakeup", State: models.WakeupHoldStateBlocked,
		TurnID: "stopped-turn", StoppedPromptGeneration: 1,
	}
	execution.wakeupHoldLoaded = true
	lastActivityBefore, activitySeenBefore, activityEpochBefore := execution.promptActivitySnapshot()
	require.NoError(t, manager.executionStore.Add(execution))
	require.NoError(t, manager.executionStore.WithPromptLifecycleLock(execution.ID, func(current *AgentExecution) {
		current.promptGeneration = 1
		current.dispatchedPromptGeneration = 1
	}))

	repo, _ := openRetentionLifecycleRepository(t, filepath.Join(t.TempDir(), "wakeup-hold.db"))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: execution.TaskID, Title: "fixture"}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: execution.SessionID, TaskID: execution.TaskID, QueueIncarnationID: "unowned-wakeup-owner",
	}))
	require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: execution.SessionID, SessionID: execution.SessionID, TaskID: execution.TaskID,
		AgentExecutionID: execution.ID, Status: models.ExecutorRunningStatusRunning,
	}))
	now := time.Now().UTC()
	committed, err := repo.CommitHarnessSessionGeneration(ctx, &models.HarnessSessionGeneration{
		SessionID: execution.SessionID, IncarnationID: "unowned-wakeup-owner", Generation: 1,
		NativeSessionID: "native-session", CreationReason: "test", CreatedAt: now, CommittedAt: now,
	}, 0)
	require.NoError(t, err)
	require.True(t, committed)
	completedAt := time.Now().UTC()
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
		ID: "stopped-turn", TaskID: execution.TaskID, TaskSessionID: execution.SessionID,
		CompletedAt: &completedAt,
	}))

	event := agentctl.AgentEvent{
		Type: streams.EventTypeMessageChunk, SessionID: execution.SessionID,
		Text: "unowned wakeup output", DeliveryStreamID: execution.DeliveryStreamID,
		DeliveryIncarnationID:     execution.DeliveryIncarnationID,
		DeliveryHarnessGeneration: execution.DeliveryHarnessGeneration, DeliverySequence: 1,
	}
	durableEvent := durableAgentEvent(execution, event)
	_, err = repo.ReceiveAgentDeliveryEvent(ctx, durableEvent, 1)
	require.NoError(t, err)
	require.NoError(t, manager.streamManager.processPreparedAgentEvent(
		ctx, execution, nil, repo, preparedAgentEvent{
			event: event, durableEvent: durableEvent, deliveryEffect: deliveryEffectForEvent(event),
		}, execution.startupAttemptSnapshot(),
	))

	messages, err := repo.ListMessages(ctx, execution.SessionID)
	require.NoError(t, err)
	require.Empty(t, messages)
	turns, err := repo.ListTurnsBySession(ctx, execution.SessionID)
	require.NoError(t, err)
	require.Len(t, turns, 1)
	require.Empty(t, eventBus.getStreamEvents())
	require.Equal(t, v1.AgentStatusReady, execution.Status)
	lastActivityAfter, activitySeenAfter, activityEpochAfter := execution.promptActivitySnapshot()
	require.Equal(t, lastActivityBefore, lastActivityAfter)
	require.Equal(t, activitySeenBefore, activitySeenAfter)
	require.Equal(t, activityEpochBefore, activityEpochAfter)
}

func TestWakeupHold_DurableActivePromptOutputProjectsBeforeHoldRelease(t *testing.T) {
	tests := []struct {
		name              string
		path              string
		holdState         models.WakeupHoldState
		stoppedGeneration uint64
		generation        uint64
		promptTurn        string
	}{
		{name: "single projection while held", path: "single", holdState: models.WakeupHoldStateHeld, stoppedGeneration: 6, generation: 7, promptTurn: "new-turn"},
		{name: "batched projection while blocked", path: "batch", holdState: models.WakeupHoldStateBlocked, stoppedGeneration: 6, generation: 7, promptTurn: "new-turn"},
		{name: "combined projection while held", path: "combined", holdState: models.WakeupHoldStateHeld, stoppedGeneration: 6, generation: 7, promptTurn: "new-turn"},
		{name: "resume after generation reset", path: "combined", holdState: models.WakeupHoldStateBlocked, stoppedGeneration: 7, generation: 1, promptTurn: "resumed-turn"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			manager, eventBus := createTestManagerWithTracking()
			execution := createTestExecution("exec-new-prompt", "task-new-prompt", "session-new-prompt")
			execution.Status = v1.AgentStatusRunning
			execution.DeliveryMode = DurableDeliveryV1
			execution.DeliveryStreamID = "new-prompt-stream"
			execution.DeliveryIncarnationID = "new-prompt-owner"
			execution.DeliveryHarnessGeneration = 1
			execution.wakeupHold = &models.WakeupHold{
				Revision: "held-stopped-turn", State: tt.holdState, TurnID: "stopped-turn",
				StoppedPromptGeneration: tt.stoppedGeneration,
			}
			execution.wakeupHoldLoaded = true
			execution.promptLifecycleMu.Lock()
			execution.promptGeneration = tt.generation
			execution.dispatchedPromptGeneration = tt.generation
			execution.promptTurnID = tt.promptTurn
			execution.promptTurnIDs = map[uint64]string{tt.generation: tt.promptTurn}
			execution.promptLifecycleMu.Unlock()
			require.NoError(t, manager.executionStore.Add(execution))

			repo, _ := openRetentionLifecycleRepository(t, filepath.Join(t.TempDir(), "wakeup-hold.db"))
			require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: execution.TaskID, Title: "fixture"}))
			require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
				ID: execution.SessionID, TaskID: execution.TaskID, QueueIncarnationID: "new-prompt-owner",
			}))
			require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
				ID: execution.SessionID, SessionID: execution.SessionID, TaskID: execution.TaskID,
				AgentExecutionID: execution.ID, Status: models.ExecutorRunningStatusRunning,
			}))
			now := time.Now().UTC()
			committed, err := repo.CommitHarnessSessionGeneration(ctx, &models.HarnessSessionGeneration{
				SessionID: execution.SessionID, IncarnationID: "new-prompt-owner", Generation: 1,
				NativeSessionID: "native-session", CreationReason: "test", CreatedAt: now, CommittedAt: now,
			}, 0)
			require.NoError(t, err)
			require.True(t, committed)
			stoppedAt, resumedAt := time.Now().UTC().Add(-time.Minute), time.Now().UTC()
			require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
				ID: "stopped-turn", TaskID: execution.TaskID, TaskSessionID: execution.SessionID,
				CompletedAt: &stoppedAt,
			}))
			require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
				ID: tt.promptTurn, TaskID: execution.TaskID, TaskSessionID: execution.SessionID,
				StartedAt: resumedAt,
			}))

			var prepared []preparedAgentEvent
			eventCount := 1
			if tt.path == "batch" {
				eventCount = 2
			}
			for index := range eventCount {
				event := agentctl.AgentEvent{
					Type: streams.EventTypeMessageChunk, SessionID: execution.SessionID,
					PromptGeneration: tt.generation, TurnID: tt.promptTurn,
					ProtocolMessageID: "assistant-reply", Text: "new prompt output",
					DeliveryStreamID:          execution.DeliveryStreamID,
					DeliveryIncarnationID:     execution.DeliveryIncarnationID,
					DeliveryHarnessGeneration: execution.DeliveryHarnessGeneration,
					DeliverySequence:          uint64(index + 1),
				}
				durableEvent := durableAgentEvent(execution, event)
				if tt.path != "combined" {
					_, err := repo.ReceiveAgentDeliveryEvent(ctx, durableEvent, durableEvent.Sequence)
					require.NoError(t, err)
				}
				prepared = append(prepared, preparedAgentEvent{
					event: event, durableEvent: durableEvent,
					deliveryEffect:  deliveryEffectForEvent(event),
					receiptDeferred: tt.path == "combined",
				})
			}

			switch tt.path {
			case "single":
				require.NoError(t, manager.streamManager.processPreparedAgentEvent(
					ctx, execution, nil, repo, prepared[0], execution.startupAttemptSnapshot(),
				))
			case "batch", "combined":
				require.NoError(t, manager.streamManager.commitPreparedAgentEvents(
					ctx, execution, prepared, repo, nil, execution.startupAttemptSnapshot(), nil,
				))
			}

			messages, err := repo.ListMessages(ctx, execution.SessionID)
			require.NoError(t, err)
			require.Len(t, messages, 1, "the active reply must be projected before hold release")
			expectedContent := "new prompt output"
			if tt.path == "batch" {
				expectedContent += expectedContent
			}
			require.Equal(t, expectedContent, messages[0].Content)
			require.Equal(t, tt.promptTurn, messages[0].TurnID)
			messageChunkCount := 0
			messageStreamingCount := 0
			for _, streamEvent := range eventBus.getStreamEvents() {
				if streamEvent.Data == nil {
					continue
				}
				switch streamEvent.Data.Type {
				case streams.EventTypeMessageChunk:
					messageChunkCount++
					require.Equal(t, "new prompt output", streamEvent.Data.Text)
					require.Equal(t, tt.promptTurn, streamEvent.Data.TurnID)
				case "message_streaming":
					messageStreamingCount++
					require.Equal(t, "new prompt output", streamEvent.Data.Text)
				}
			}
			require.Equal(t, eventCount, messageChunkCount, "active prompt output must publish every message event")
			require.Equal(t, 1, messageStreamingCount, "active prompt output must publish a transcript update")
			turns, err := repo.ListTurnsBySession(ctx, execution.SessionID)
			require.NoError(t, err)
			require.Len(t, turns, 2, "accepted prompt output must not manufacture another turn")
			require.False(t, execution.agentStartedTurnRetired.Load(), "active prompt output must not start retirement")
			execution.wakeupHoldMu.Lock()
			require.False(t, execution.wakeupHoldRetiring, "active prompt output must not start hold retirement")
			execution.wakeupHoldMu.Unlock()
		})
	}
}
