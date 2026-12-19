package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

func nativeUsageFrame(taskID, sessionID, turnID, executionID string, observation *streams.NativeUsageObservation) *lifecycle.AgentStreamEventPayload {
	return &lifecycle.AgentStreamEventPayload{
		TaskID: taskID, SessionID: sessionID, ExecutionID: executionID, AgentID: "codex-app-server",
		AgentType: "codex-app-server",
		Data: &lifecycle.AgentStreamEventData{
			Type: streams.EventTypeUsageObservation, TurnID: turnID,
			CurrentModelID:   "model-later-prompt",
			Usage:            &streams.PromptUsage{InputTokens: 40, OutputTokens: 5, OutputTokensPresent: true, TotalTokens: 45},
			UsageObservation: observation,
		},
	}
}

func TestNativeUsageRecoveryOwnership(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-own", "session-own", "")
	now := time.Now().UTC()
	turn1 := &models.Turn{ID: "turn-own-1", TaskID: "task-own", TaskSessionID: "session-own",
		StartedAt: now, CreatedAt: now, UpdatedAt: now}
	require.NoError(t, repo.CreateTurn(ctx, turn1))
	_, err := repo.DB().ExecContext(ctx, `UPDATE task_session_turns SET usage_binding_id = ? WHERE id = ?`, "binding-own-1", turn1.ID)
	require.NoError(t, err)
	turn2 := &models.Turn{ID: "turn-own-2", TaskID: "task-own", TaskSessionID: "session-own",
		StartedAt: now.Add(time.Minute), CreatedAt: now.Add(time.Minute), UpdatedAt: now.Add(time.Minute)}
	require.NoError(t, repo.CreateTurn(ctx, turn2))

	eb := &recordingEventBus{}
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	svc.eventBus = eb
	svc.turnService = &repoTurnService{repo: repo}

	// Persist immutable dispatch/start ownership for the root provider turn.
	svc.persistNativeUsageBinding(ctx, &lifecycle.AgentStreamEventPayload{
		TaskID: "task-own", SessionID: "session-own", ExecutionID: "exec-own-1",
		AgentType: "codex-app-server",
		Data: &lifecycle.AgentStreamEventData{
			Type: streams.EventTypeTurnStarted, ACPSessionID: "thread-root",
			OperationID: "native-root-turn", TurnID: turn1.ID, PromptGeneration: 4,
			CurrentModelID: "gpt-5-codex",
		},
	})
	stored, err := repo.FindTaskUsageTurnBinding(ctx, "task-own", "session-own", "thread-root", "native-root-turn")
	require.NoError(t, err)
	require.NotNil(t, stored)
	require.Equal(t, turn1.ID, stored.TurnID)
	require.Equal(t, "binding-own-1", stored.UsageBindingID)
	require.Equal(t, "gpt-5-codex", stored.Model)
	require.EqualValues(t, 4, stored.PromptGeneration)

	// A delayed root response arriving while turn-2 is active still binds to
	// turn-1 with its captured model, not the unrelated active turn.
	rootObservation := &streams.NativeUsageObservation{
		SchemaVersion: 1, Source: "response", ProviderThreadID: "thread-root",
		ProviderTurnID: "native-root-turn", ProviderResponseID: "resp-root-1",
		Scope: "direct", Completeness: "exact", PriceSuppressed: true,
	}
	svc.publishNativeUsageObservation(ctx, nativeUsageFrame("task-own", "session-own", "", "exec-own-2", rootObservation))
	require.Len(t, eb.events, 1)
	rootEvent := eb.events[0].event.Data.(lifecycle.SessionPromptUsageEventPayload)
	require.Equal(t, turn1.ID, rootEvent.TurnID)
	require.Equal(t, "gpt-5-codex", rootEvent.Model)
	require.Equal(t, "binding-own-1", rootEvent.UsageBindingID)

	// Child turn binds once to the originating root turn and survives reload
	// with generation and current active turn unrelated.
	childObservation := &streams.NativeUsageObservation{
		SchemaVersion: 1, Source: "response", ProviderThreadID: "thread-child",
		ProviderTurnID: "native-child-turn", ProviderResponseID: "resp-child-1",
		Scope: "child", Completeness: "exact", Model: "child-model",
	}
	childFrame := nativeUsageFrame("task-own", "session-own", turn1.ID, "exec-own-2", childObservation)
	childFrame.Data.ACPSessionID = "thread-root"
	childFrame.Data.ParentToolCallID = "spawn-call-1"
	svc.publishNativeUsageObservation(ctx, childFrame)
	require.Len(t, eb.events, 2)
	childEvent := eb.events[1].event.Data.(lifecycle.SessionPromptUsageEventPayload)
	require.Equal(t, turn1.ID, childEvent.TurnID)
	require.Equal(t, "child-model", childEvent.Model)
	childBinding, err := repo.FindTaskUsageTurnBinding(ctx, "task-own", "session-own", "thread-child", "native-child-turn")
	require.NoError(t, err)
	require.NotNil(t, childBinding)
	require.Equal(t, turn1.ID, childBinding.TurnID)
	require.Equal(t, "spawn-call-1", childBinding.ParentToolCallID)

	// Reload with fresh service and no generation/TurnID: the durable binding
	// restores original ownership instead of using active turn-2.
	reloaded := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	reloaded.eventBus = eb
	reloaded.turnService = &repoTurnService{repo: repo}
	replay := nativeUsageFrame("task-own", "session-own", "", "exec-own-3", childObservation)
	reloaded.publishNativeUsageObservation(ctx, replay)
	require.Len(t, eb.events, 3)
	replayed := eb.events[2].event.Data.(lifecycle.SessionPromptUsageEventPayload)
	require.Equal(t, turn1.ID, replayed.TurnID)
	require.Equal(t, "child-model", replayed.Model)
	require.Equal(t, "binding-own-1", replayed.UsageBindingID)

	// An unrelated session cannot reuse the verified binding.
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-other", TaskID: "task-own", State: models.TaskSessionStateWaitingForInput,
	}))
	before := len(eb.events)
	staleFrame := nativeUsageFrame("task-own", "session-other", turn1.ID, "exec-stale", rootObservation)
	svc.publishNativeUsageObservation(ctx, staleFrame)
	require.Len(t, eb.events, before, "stale session resume must not publish")

	// An unresolved observation is bounded and later recovered when its
	// binding arrives; overflow produces an explicit gap receipt.
	unresolvedObservation := &streams.NativeUsageObservation{
		SchemaVersion: 1, Source: "response", ProviderThreadID: "thread-late",
		ProviderTurnID: "native-late-turn", ProviderResponseID: "resp-late-1",
		Scope: "direct", Completeness: "exact",
	}
	unresolved := nativeUsageFrame("task-own", "session-own", "", "exec-late", unresolvedObservation)
	svc.publishNativeUsageObservation(ctx, unresolved)
	var pendingCount int
	require.NoError(t, repo.DB().QueryRow(`SELECT COUNT(*) FROM task_usage_pending_observations WHERE task_id='task-own'`).Scan(&pendingCount))
	require.Equal(t, 1, pendingCount)
	require.Len(t, eb.events, before)
	svc.persistNativeUsageBinding(ctx, &lifecycle.AgentStreamEventPayload{
		TaskID: "task-own", SessionID: "session-own", ExecutionID: "exec-late",
		AgentType: "codex-app-server",
		Data: &lifecycle.AgentStreamEventData{
			Type: streams.EventTypeTurnStarted, ACPSessionID: "thread-late",
			OperationID: "native-late-turn", TurnID: turn2.ID, PromptGeneration: 9,
			CurrentModelID: "model-late",
		},
	})
	require.Len(t, eb.events, before+1, "late observation must publish once binding is verified")
	lateEvent := eb.events[len(eb.events)-1].event.Data.(lifecycle.SessionPromptUsageEventPayload)
	require.Equal(t, turn2.ID, lateEvent.TurnID)
	require.NoError(t, repo.DB().QueryRow(`SELECT COUNT(*) FROM task_usage_pending_observations WHERE task_id='task-own'`).Scan(&pendingCount))
	require.Equal(t, 0, pendingCount)

	for i := 0; i < nativeUsagePendingScopeLimit+1; i++ {
		overflowObservation := *unresolvedObservation
		overflowObservation.ProviderTurnID = "over-" + string(rune('a'+i%26)) + string(rune('0'+i/26))
		overflowObservation.ProviderResponseID = "resp-over-" + string(rune('a'+i%26)) + string(rune('0'+i/26))
		frame := nativeUsageFrame("task-own", "session-own", "", "exec-over", &overflowObservation)
		svc.publishNativeUsageObservation(ctx, frame)
	}
	var gapCount int
	require.NoError(t, repo.DB().QueryRow(`SELECT COUNT(*) FROM task_usage_receipts WHERE task_id='task-own' AND status='gap' AND reason='pending_overflow'`).Scan(&gapCount))
	require.GreaterOrEqual(t, gapCount, 1)
}
