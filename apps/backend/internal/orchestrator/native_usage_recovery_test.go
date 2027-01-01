package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events/bus"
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

func TestNativeUsagePendingWaitsForAdmission(t *testing.T) {
	ctx := t.Context()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-admit", "session-admit", "")
	now := time.Now().UTC()
	turn := &models.Turn{ID: "turn-admit", TaskID: "task-admit", TaskSessionID: "session-admit",
		StartedAt: now, CreatedAt: now, UpdatedAt: now}
	require.NoError(t, repo.CreateTurn(ctx, turn))
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	events := &recordingEventBus{}
	svc.eventBus, svc.turnService = events, &repoTurnService{repo: repo}
	svc.SetUsageAdmission(func(context.Context, *bus.Event) error { return errors.New("staging unavailable") })
	observation := &streams.NativeUsageObservation{
		SchemaVersion: 1, Source: "response", ProviderThreadID: "thread-admit", ProviderTurnID: "native-admit",
		ProviderResponseID: "response-admit", Scope: "child", Completeness: "exact",
	}
	frame := nativeUsageFrame(turn.TaskID, turn.TaskSessionID, turn.ID, "execution", observation)
	frame.Data.ParentToolCallID = "child-spawn"
	svc.publishNativeUsageObservation(ctx, frame)
	require.Empty(t, events.events)
	pending, err := repo.ListTaskUsagePendingObservations(ctx, 10)
	require.NoError(t, err)
	require.Len(t, pending, 1)

	svc.SetUsageAdmission(func(_ context.Context, event *bus.Event) error {
		payload := event.Data.(lifecycle.SessionPromptUsageEventPayload)
		require.Empty(t, payload.Model, "an unknown child model must not use its parent's rate")
		require.Equal(t, turn.ID, payload.TurnID)
		return nil
	})
	svc.retryPendingNativeUsageObservations(ctx)
	pending, err = repo.ListTaskUsagePendingObservations(ctx, 10)
	require.NoError(t, err)
	require.Empty(t, pending)
	require.Len(t, events.events, 1)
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

func TestNativeUsagePendingRestartAndExpiry(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-restart", "session-restart", "")
	now := time.Now().UTC()
	turn := &models.Turn{ID: "turn-restart", TaskID: "task-restart", TaskSessionID: "session-restart",
		StartedAt: now, CreatedAt: now, UpdatedAt: now}
	require.NoError(t, repo.CreateTurn(ctx, turn))

	obs := &streams.NativeUsageObservation{
		SchemaVersion: 1, Source: "response", ProviderThreadID: "thread-restart",
		ProviderTurnID: "native-restart", ProviderResponseID: "resp-restart",
		Scope: "direct", Completeness: "exact",
	}
	eb1 := &recordingEventBus{}
	svc1 := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	svc1.eventBus = eb1
	svc1.turnService = &repoTurnService{repo: repo}
	svc1.publishNativeUsageObservation(ctx, nativeUsageFrame("task-restart", "session-restart", "", "exec-restart", obs))
	var pending int
	require.NoError(t, repo.DB().QueryRow(`SELECT COUNT(*) FROM task_usage_pending_observations WHERE task_id='task-restart'`).Scan(&pending))
	require.Equal(t, 1, pending)

	// A fresh service recovers the persisted observation once the immutable
	// binding is persisted; no RAM state survives from svc1.
	eb2 := &recordingEventBus{}
	svc2 := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	svc2.eventBus = eb2
	svc2.turnService = &repoTurnService{repo: repo}
	svc2.persistNativeUsageBinding(ctx, &lifecycle.AgentStreamEventPayload{
		TaskID: "task-restart", SessionID: "session-restart", ExecutionID: "exec-restart-2",
		AgentType: "codex-app-server",
		Data: &lifecycle.AgentStreamEventData{
			Type: streams.EventTypeTurnStarted, ACPSessionID: "thread-restart",
			OperationID: "native-restart", TurnID: turn.ID, PromptGeneration: 2,
			CurrentModelID: "gpt-5-codex",
		},
	})
	require.Len(t, eb2.events, 1)
	recovered := eb2.events[0].event.Data.(lifecycle.SessionPromptUsageEventPayload)
	require.Equal(t, turn.ID, recovered.TurnID)
	require.NoError(t, repo.DB().QueryRow(`SELECT COUNT(*) FROM task_usage_pending_observations WHERE task_id='task-restart'`).Scan(&pending))
	require.Equal(t, 0, pending)

	// Expired persisted work becomes a reasoned gap and is removed.
	expiredObs := *obs
	expiredObs.ProviderTurnID = "native-expired"
	expiredObs.ProviderResponseID = "resp-expired"
	expired := persistedPendingNativeUsage{
		TaskID: "task-restart", SessionID: "session-restart", ExecutionID: "exec-expired",
		AgentID: "codex-app-server", AgentType: "codex-app-server",
		Data: &nativeUsageStreamData{Usage: &streams.PromptUsage{InputTokens: 5, TotalTokens: 5},
			UsageObservation: &expiredObs, CurrentModelID: "gpt-5"},
	}
	raw, err := json.Marshal(expired)
	require.NoError(t, err)
	require.NoError(t, repo.SaveTaskUsagePendingObservation(ctx, "pending-expired", "task-restart\x00session-restart",
		"task-restart", "session-restart", raw, now.Add(-time.Minute)))
	svc3 := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	svc3.eventBus = &recordingEventBus{}
	svc3.turnService = &repoTurnService{repo: repo}
	svc3.retryPendingNativeUsageObservations(ctx)
	var gaps int
	require.NoError(t, repo.DB().QueryRow(`SELECT COUNT(*) FROM task_usage_receipts WHERE task_id='task-restart' AND status='gap' AND reason='pending_expired'`).Scan(&gaps))
	require.GreaterOrEqual(t, gaps, 1)

	// A start without an explicit TurnID never binds to the active turn.
	svc3.persistNativeUsageBinding(ctx, &lifecycle.AgentStreamEventPayload{
		TaskID: "task-restart", SessionID: "session-restart", ExecutionID: "exec-no-turn",
		AgentType: "codex-app-server",
		Data: &lifecycle.AgentStreamEventData{
			Type: streams.EventTypeTurnStarted, ACPSessionID: "thread-no-turn",
			OperationID: "native-no-turn", PromptGeneration: 3,
		},
	})
	unbound, err := repo.FindTaskUsageTurnBinding(ctx, "task-restart", "session-restart", "thread-no-turn", "native-no-turn")
	require.NoError(t, err)
	require.Nil(t, unbound)
}

type failingUsagePublishBus struct {
	err error
}

func (b *failingUsagePublishBus) Publish(context.Context, string, *bus.Event) error { return b.err }
func (b *failingUsagePublishBus) Subscribe(string, bus.EventHandler) (bus.Subscription, error) {
	return nil, nil
}
func (b *failingUsagePublishBus) QueueSubscribe(string, string, bus.EventHandler) (bus.Subscription, error) {
	return nil, nil
}
func (b *failingUsagePublishBus) Request(context.Context, string, *bus.Event, time.Duration) (*bus.Event, error) {
	return nil, nil
}
func (b *failingUsagePublishBus) Close()            {}
func (b *failingUsagePublishBus) IsConnected() bool { return false }

func TestPromptUsagePublishFailureFencesCumulativeCounter(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-fence", "session-fence", "")
	session, err := repo.GetTaskSession(ctx, "session-fence")
	require.NoError(t, err)
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	svc.eventBus = &failingUsagePublishBus{err: context.DeadlineExceeded}
	usage := &streams.PromptUsage{
		InputTokens: 10, OutputTokensPresent: true, TotalTokens: 10,
		ProviderReportedCostCumulativeSubcents: 100, ProviderReportedCostCumulativePresent: true,
		CostCurrency: "USD", CounterKey: "oc-fence", CounterMode: "cumulative",
		CounterEpoch: "epoch-1", CounterStartMode: "fresh", UsageTransport: "acp",
		UsageLifecycle: "live", CorrelationID: "corr-fence",
	}
	payload := &lifecycle.AgentStreamEventPayload{
		TaskID: "task-fence", SessionID: "session-fence", ExecutionID: "exec-fence",
		AgentID: "opencode-acp", AgentType: "opencode-acp",
		Data: &lifecycle.AgentStreamEventData{Usage: usage, PromptGeneration: 2},
	}
	svc.publishPromptUsage(ctx, payload, session, "turn-fence")

	usage.ProviderReportedCostCumulativePresent = false
	usage.CounterGapReason = "missing_counter_endpoint"
	payload.Data.PromptGeneration++
	svc.publishPromptUsage(ctx, payload, session, "turn-fence")

	for _, generation := range []uint64{2, 3} {
		var reason string
		var highWater int64
		eventID := usageEventIDFor(payload.SessionID, payload.ExecutionID, payload.Data.TurnID, generation)
		require.NoError(t, repo.DB().QueryRowContext(ctx, `
			SELECT reason, counter_high_water FROM task_usage_receipts
			WHERE usage_event_id = ? AND status = 'gap'`, eventID).Scan(&reason, &highWater))
		require.EqualValues(t, 100, highWater)
		require.Equal(t, "usage_admission_failed", reason)
	}

	// A late lower endpoint cannot become the baseline and make a rebound billable.
	for _, step := range []struct {
		id     string
		amount int64
		reason string
		cost   int64
	}{
		{"late", 80, "counter_decrease", 0},
		{"reanchor", 120, "unknown_counter_interval", 0},
		{"next", 135, "", 15},
	} {
		result, err := repo.AcceptTaskUsageEvent(ctx, &models.TaskUsageEvent{
			UsageEventID: step.id, TaskID: payload.TaskID, SessionID: payload.SessionID,
			CounterKey: usage.CounterKey, CounterMode: usage.CounterMode,
			CounterCurrency: usage.CostCurrency, CounterEpoch: usage.CounterEpoch,
			CumulativeCostCents: &step.amount, OccurredAt: time.Now().UTC(),
		})
		require.NoError(t, err, step.id)
		if step.reason != "" {
			require.Equal(t, models.UsageAcceptanceGap, result.Status, step.id)
			require.Equal(t, step.reason, result.Reason, step.id)
		} else {
			require.Equal(t, models.UsageAcceptanceAccepted, result.Status, step.id)
		}
		require.Equal(t, step.cost, result.AcceptedCost, step.id)
	}
	var rows int
	require.NoError(t, repo.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM task_usage_events WHERE task_id = 'task-fence'`).Scan(&rows))
	require.Equal(t, 1, rows)
}
