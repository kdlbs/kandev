package orchestrator

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	wfrepo "github.com/kandev/kandev/internal/workflow/repository"
	"github.com/stretchr/testify/require"
)

func TestWakeupHold_ArmsBeforeStopAndPersistsHeld(t *testing.T) {
	fixture := newCancelTurnFixture(t)
	eventBus := &recordingEventBus{}
	fixture.svc.eventBus = eventBus
	fixture.agentMgr.currentPromptGeneration.Store(7)
	armedBeforeStop := false
	fixture.agentMgr.cancelAgentFunc = func(ctx context.Context, sessionID string) error {
		session, err := fixture.repo.GetTaskSession(ctx, sessionID)
		if err != nil {
			return err
		}
		hold, _ := session.Metadata["wakeup_hold"].(map[string]interface{})
		armedBeforeStop = hold["state"] == "arming"
		return nil
	}

	if err := fixture.svc.CancelAgent(t.Context(), "s1"); err != nil {
		t.Fatalf("cancel agent: %v", err)
	}
	if !armedBeforeStop {
		t.Fatal("wakeup hold was not persisted before cancellation")
	}
	session, err := fixture.repo.GetTaskSession(t.Context(), "s1")
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	hold, ok := session.Metadata["wakeup_hold"].(map[string]interface{})
	if !ok {
		t.Fatal("successful Stop did not persist a wakeup hold")
	}
	if hold["state"] != "held" {
		t.Fatalf("hold state = %v, want held", hold["state"])
	}
	if hold["revision"] == "" || hold["turn_id"] != "turn-1" {
		t.Fatalf("hold identity = %#v", hold)
	}
	if hold["stopped_prompt_generation"] != float64(7) {
		t.Fatalf("stopped prompt generation = %v, want 7", hold["stopped_prompt_generation"])
	}
	if hold["turn_started_at"] == "" {
		t.Fatalf("hold did not preserve the stopped turn start time: %#v", hold)
	}
	if session.State != models.TaskSessionStateWaitingForInput {
		t.Fatalf("session state = %q, want WAITING_FOR_INPUT", session.State)
	}
	var stateEvents []map[string]interface{}
	for _, published := range eventBus.events {
		if published.subject != events.TaskSessionStateChanged {
			continue
		}
		data, ok := published.event.Data.(map[string]interface{})
		require.True(t, ok)
		stateEvents = append(stateEvents, data)
	}
	require.NotEmpty(t, stateEvents)
	latestMetadata, ok := stateEvents[len(stateEvents)-1]["session_metadata"].(map[string]interface{})
	require.True(t, ok, "the final session state event must include session metadata")
	latestHold, err := decodeWakeupHoldMetadata(latestMetadata[models.SessionMetaKeyWakeupHold])
	require.NoError(t, err)
	require.Equal(t, models.WakeupHoldStateHeld, latestHold.State,
		"open clients must receive the finalized hold instead of the earlier arming projection")
}

func TestWakeupHold_StopRecordsCancellationMessageWithoutActiveTurn(t *testing.T) {
	ctx := t.Context()
	fixture := newCancelTurnFixture(t)
	require.NoError(t, fixture.repo.CompleteTurn(ctx, "turn-1"))
	require.NoError(t, fixture.repo.UpdateTaskSessionState(ctx, "s1", models.TaskSessionStateRunning, ""))
	fixture.svc.messageCreator = newServiceBackedMessageCreator(fixture.repo)

	require.NoError(t, fixture.svc.CancelAgent(ctx, "s1"))

	turns, err := fixture.repo.ListTurnsBySession(ctx, "s1")
	require.NoError(t, err)
	require.Len(t, turns, 2, "visible cancellation evidence belongs to one completed lifecycle turn")
	messages, err := fixture.repo.ListMessages(ctx, "s1")
	require.NoError(t, err)
	require.Len(t, messages, 1, "Stop without an active turn still records cancellation evidence")
	require.Equal(t, "Turn cancelled by user", messages[0].Content)
	require.NotEmpty(t, messages[0].TurnID)
	require.NotEqual(t, "turn-1", messages[0].TurnID)
	require.Contains(t, []string{turns[0].ID, turns[1].ID}, messages[0].TurnID)
	holdSession, err := fixture.repo.GetTaskSession(ctx, "s1")
	require.NoError(t, err)
	hold, err := decodeWakeupHoldMetadata(holdSession.Metadata[models.SessionMetaKeyWakeupHold])
	require.NoError(t, err)
	require.Equal(t, models.WakeupHoldStateHeld, hold.State)
}

// @covers AC-AGENTS-WAKEUP-HOLD-001.1
func TestWakeupHold_StopAcceptsBlockedStateWonByConcurrentGuard(t *testing.T) {
	fixture := newCancelTurnFixture(t)
	fixture.agentMgr.cancelAgentFunc = func(ctx context.Context, sessionID string) error {
		session, err := fixture.repo.GetTaskSession(ctx, sessionID)
		if err != nil {
			return err
		}
		raw := session.Metadata[models.SessionMetaKeyWakeupHold]
		if raw == nil {
			return errors.New("wakeup hold was not armed before cancellation")
		}
		blocked := &models.WakeupHold{
			Revision: wakeupHoldRevision(session),
			State:    models.WakeupHoldStateBlocked,
			Blocked:  &models.BlockedWakeupInfo{Cause: "background_work"},
		}
		updated, err := fixture.repo.SetSessionMetadataKeyIfJSONValue(
			ctx, sessionID, models.SessionMetaKeyWakeupHold, raw, blocked,
		)
		if err != nil {
			return err
		}
		if !updated {
			return errors.New("concurrent guard could not persist blocked wakeup")
		}
		return nil
	}

	require.NoError(t, fixture.svc.CancelAgent(context.Background(), "s1"))
	session, err := fixture.repo.GetTaskSession(context.Background(), "s1")
	require.NoError(t, err)
	hold, ok := session.Metadata[models.SessionMetaKeyWakeupHold].(map[string]interface{})
	require.True(t, ok)
	require.Equal(t, string(models.WakeupHoldStateBlocked), hold["state"],
		"Stop must not overwrite a concurrent guard's blocked state")
	require.NotNil(t, hold["blocked"])
}

func TestWakeupHold_NotCreated(t *testing.T) {
	t.Run("turn finalization fails", func(t *testing.T) {
		fixture := newCancelTurnFixture(t)
		fixture.svc.turnService = &wakeupHoldFailingTurnService{
			repoTurnService: &repoTurnService{repo: fixture.repo},
			completeErr:     errWakeupHoldTurnClose,
		}

		err := fixture.svc.CancelAgent(context.Background(), "s1")
		if err == nil || !errors.Is(err, errWakeupHoldTurnClose) {
			t.Fatalf("cancel error = %v, want turn close failure", err)
		}
		session, err := fixture.repo.GetTaskSession(context.Background(), "s1")
		if err != nil {
			t.Fatalf("get session after failed turn finalization: %v", err)
		}
		if got := wakeupHoldRevision(session); got != "" {
			t.Fatalf("failed Stop left wakeup hold revision %q", got)
		}
	})

	t.Run("request context expires before cleanup", func(t *testing.T) {
		fixture := newCancelTurnFixture(t)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		cancelAgentEntered := make(chan struct{})
		fixture.agentMgr.cancelAgentFunc = func(context.Context, string) error {
			close(cancelAgentEntered)
			cancel()
			return errors.New("cancel rejected")
		}

		err := fixture.svc.CancelAgent(ctx, "s1")
		require.ErrorIs(t, err, context.Canceled)
		select {
		case <-cancelAgentEntered:
		case <-time.After(time.Second):
			t.Fatal("lifecycle cancellation did not run")
		}
		var readErr error
		require.Eventually(t, func() bool {
			session, err := fixture.repo.GetTaskSession(context.Background(), "s1")
			readErr = err
			return err == nil && wakeupHoldRevision(session) == ""
		}, time.Second, 10*time.Millisecond, "failed Stop must remove its hold using a context independent of the cancelled request")
		require.NoError(t, readErr)
	})
}

var errWakeupHoldTurnClose = errors.New("turn close failed")

type wakeupHoldFailingTurnService struct {
	*repoTurnService
	completeErr error
}

func (s *wakeupHoldFailingTurnService) CompleteTurn(context.Context, string) error {
	return s.completeErr
}

func TestWakeupHold_RearmsAfterPreviousHoldWasCleared(t *testing.T) {
	fixture := newCancelTurnFixture(t)
	ctx := context.Background()
	if err := fixture.repo.SetSessionMetadataKey(ctx, "s1", models.SessionMetaKeyWakeupHold, nil); err != nil {
		t.Fatalf("clear previous wakeup hold: %v", err)
	}
	session, err := fixture.repo.GetTaskSession(ctx, "s1")
	if err != nil {
		t.Fatalf("reload session: %v", err)
	}

	hold, err := fixture.svc.beginWakeupHold(ctx, session, "turn-1", 0)
	if err != nil {
		t.Fatalf("arm a new wakeup hold after a failed Stop: %v", err)
	}
	persisted, err := fixture.repo.GetTaskSession(ctx, "s1")
	if err != nil {
		t.Fatalf("reload session with new hold: %v", err)
	}
	if got := wakeupHoldRevision(persisted); got != hold.Revision {
		t.Fatalf("persisted hold revision = %q, want %q", got, hold.Revision)
	}
}

func TestWakeupHold_PreventsUnattendedQueueDrain(t *testing.T) {
	ctx := t.Context()
	repo := setupTestRepo(t)
	agentMgr := &mockAgentManager{isAgentRunning: true}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	seedTaskAndSession(t, repo, "task-held-queue", "session-held-queue", models.TaskSessionStateWaitingForInput)
	if err := repo.CreateTurn(ctx, &models.Turn{
		ID: "turn-held-queue", TaskID: "task-held-queue", TaskSessionID: "session-held-queue", StartedAt: time.Now(),
	}); err != nil {
		t.Fatalf("create completed turn: %v", err)
	}
	if err := repo.CompleteTurn(ctx, "turn-held-queue"); err != nil {
		t.Fatalf("complete turn: %v", err)
	}
	if err := repo.SetSessionMetadataKey(ctx, "session-held-queue", models.SessionMetaKeyWakeupHold,
		&models.WakeupHold{Revision: "hold-queue", State: models.WakeupHoldStateHeld}); err != nil {
		t.Fatalf("persist wakeup hold: %v", err)
	}
	if _, err := svc.messageQueue.QueueMessage(ctx, "session-held-queue", "task-held-queue", "queued", "",
		messagequeue.QueuedByUser, false, nil); err != nil {
		t.Fatalf("queue message: %v", err)
	}
	if err := svc.messageQueue.SetAutoRun(ctx, "session-held-queue", true); err != nil {
		t.Fatalf("enable auto-run: %v", err)
	}

	if outcome := svc.drainQueuedMessageForPromptableSessionLockedOutcome(ctx, "session-held-queue"); outcome != queueDrainPaused {
		t.Fatalf("queue drain outcome = %q, want paused while wakeup hold is active", outcome)
	}
	if entries := svc.messageQueue.GetStatus(ctx, "session-held-queue").Entries; len(entries) != 1 {
		t.Fatalf("queued entries after unattended drain = %d, want 1", len(entries))
	}
}

func TestWakeupHold_BlocksAutomaticWorkflowCompletion(t *testing.T) {
	ctx := t.Context()
	repo := setupTestRepo(t)
	taskID, sessionID := "task-held-completion", "session-held-completion"
	seedSession(t, repo, taskID, sessionID, "step1")
	svc := createEngineService(t, repo, cancelCompletionStepGetter(true, false), &mockAgentManager{})
	require.NoError(t, repo.SetSessionMetadataKey(ctx, sessionID, models.SessionMetaKeyWakeupHold,
		&models.WakeupHold{Revision: "hold-completion", State: models.WakeupHoldStateHeld}))
	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)

	transitioned := svc.processOnTurnCompleteViaEngineWithCause(
		ctx, taskID, session, turnCompletionCauseAgentTurn,
	)
	require.False(t, transitioned, "held completion must not run workflow transitions")
	task, err := repo.GetTask(ctx, taskID)
	require.NoError(t, err)
	require.Equal(t, "step1", task.WorkflowStepID)
	session, err = repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)
}

func TestWakeupHold_UserStopStillRunsConfiguredCompletion(t *testing.T) {
	ctx := t.Context()
	repo := setupTestRepo(t)
	taskID, sessionID := "task-held-user-stop", "session-held-user-stop"
	seedSession(t, repo, taskID, sessionID, "step1")
	svc := createEngineService(t, repo, cancelCompletionStepGetter(true, true), &mockAgentManager{})
	require.NoError(t, repo.SetSessionMetadataKey(ctx, sessionID, models.SessionMetaKeyWakeupHold,
		&models.WakeupHold{Revision: "held-user-stop", State: models.WakeupHoldStateHeld}))
	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)

	transitioned := svc.processOnTurnCompleteViaEngineWithCause(
		ctx, taskID, session, turnCompletionCauseUserCancellation,
	)
	require.True(t, transitioned, "user cancellation keeps its configured completion path")
	task, err := repo.GetTask(ctx, taskID)
	require.NoError(t, err)
	require.Equal(t, "step2", task.WorkflowStepID)
}

func TestWakeupHold_StopDestinationAutoStartIsAcceptedAndReleasesHold(t *testing.T) {
	ctx := t.Context()
	fixture := newProfileSwitchFixture(
		t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark,
	)
	configureReviewDestination(t, fixture, "step-review", "Continue after Stop.")
	fixture.stepGetter.steps["step-a"].CancelTriggersTurnComplete = true
	fixture.stepGetter.steps["step-review"].AgentProfileID = "profile-a"
	fixture.svc.turnService = &repoTurnService{repo: fixture.repo}
	workflowRepo, err := wfrepo.NewWithDB(fixture.repo.DBX(), fixture.repo.DBX(), nil)
	require.NoError(t, err)
	require.NoError(t, workflowRepo.UpdateStep(ctx, fixture.stepGetter.steps["step-a"]))
	require.NoError(t, workflowRepo.UpdateStep(ctx, fixture.stepGetter.steps["step-review"]))
	fixture.svc.initWorkflowEngine()
	fixture.agentMgr.promptAcceptedBeforeResult = true
	require.NoError(t, fixture.repo.SetSessionMetadataKey(ctx, fixture.current.ID, models.SessionMetaKeyWakeupHold,
		&models.WakeupHold{Revision: "hold-stop-auto-start", State: models.WakeupHoldStateHeld}))
	session, err := fixture.repo.GetTaskSession(ctx, fixture.current.ID)
	require.NoError(t, err)
	onEnterDone := armOnEnterWait(fixture)

	transitioned := fixture.svc.processOnTurnCompleteViaEngineWithCause(
		ctx, "t1", session, turnCompletionCauseUserCancellation,
	)
	require.True(t, transitioned, "the current step's cancellation policy must run")
	waitForOnEnter(t, onEnterDone)

	task, err := fixture.repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	require.Equal(t, "step-review", task.WorkflowStepID)
	fixture.agentMgr.mu.Lock()
	calls := append([]promptCall(nil), fixture.agentMgr.capturedPromptCalls...)
	fixture.agentMgr.mu.Unlock()
	require.Len(t, calls, 1, "the destination auto-start must dispatch an accepted prompt")
	require.Equal(t, "execution-a", calls[0].ExecutionID)
	persisted, err := fixture.repo.GetTaskSession(ctx, fixture.current.ID)
	require.NoError(t, err)
	require.Empty(t, wakeupHoldRevision(persisted), "accepted auto-start must release the Stop hold")
}

type wakeupHoldSessionReadFailureRepo struct {
	repoStore
	err error
}

func (r *wakeupHoldSessionReadFailureRepo) GetTaskSession(context.Context, string) (*models.TaskSession, error) {
	return nil, r.err
}

func TestWorkflowCompletionLeavesEffectPendingWhenWakeupHoldReadFails(t *testing.T) {
	ctx := t.Context()
	baseRepo := setupTestRepo(t)
	taskID, sessionID := "task-hold-read-failure", "session-hold-read-failure"
	seedSession(t, baseRepo, taskID, sessionID, "step1")
	session, err := baseRepo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	readErr := errors.New("temporary session read failure")
	svc := createEngineService(t, baseRepo, cancelCompletionStepGetter(true, false), &mockAgentManager{})
	svc.repo = &wakeupHoldSessionReadFailureRepo{repoStore: baseRepo, err: readErr}
	effect := &models.AgentDeliveryEffect{
		EffectKey: "workflow.on_turn_complete:turn-read-failure",
		TaskID:    taskID, SessionID: sessionID, EffectType: "workflow.on_turn_complete",
		StreamID: "stream-read-failure", Sequence: 1, State: models.DeliveryEffectPending,
	}
	_, err = baseRepo.PutAgentDeliveryEffect(ctx, effect)
	require.NoError(t, err)

	transitioned := svc.processOnTurnCompleteViaEngineWithCause(
		withWorkflowEffect(ctx, effect), taskID, session, turnCompletionCauseAgentTurn,
	)
	require.False(t, transitioned)
	persisted, err := baseRepo.GetAgentDeliveryEffect(ctx, effect.EffectKey)
	require.NoError(t, err)
	require.Equal(t, models.DeliveryEffectPending, persisted.State)
}

func TestWakeupHold_ReleasesOnlyWhenPromptIsAccepted(t *testing.T) {
	ctx := t.Context()
	repo := setupTestRepo(t)
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	seedTaskAndSession(t, repo, "task-held-prompt", "session-held-prompt", models.TaskSessionStateWaitingForInput)
	hold := &models.WakeupHold{Revision: "hold-prompt", State: models.WakeupHoldStateHeld}
	if err := repo.SetSessionMetadataKey(ctx, "session-held-prompt", models.SessionMetaKeyWakeupHold, hold); err != nil {
		t.Fatalf("persist wakeup hold: %v", err)
	}
	session, err := repo.GetTaskSession(ctx, "session-held-prompt")
	if err != nil {
		t.Fatalf("load session: %v", err)
	}

	outcome, _ := svc.preparePromptDispatchAcceptance(
		ctx, "task-held-prompt", "session-held-prompt", session,
		promptClaimRollback{turnID: "accepted-turn"}, promptTaskOptions{}, nil,
	)
	if outcome.onAccepted == nil {
		t.Fatal("held session did not register prompt acceptance cleanup")
	}
	// A rejected dispatch never invokes this callback and leaves the hold intact.
	persisted, err := repo.GetTaskSession(ctx, "session-held-prompt")
	if err != nil {
		t.Fatalf("reload rejected session: %v", err)
	}
	if wakeupHoldRevision(persisted) != hold.Revision {
		t.Fatal("unaccepted prompt released the wakeup hold")
	}

	outcome.onAccepted("execution", "accepted-turn")
	persisted, err = repo.GetTaskSession(ctx, "session-held-prompt")
	if err != nil {
		t.Fatalf("reload accepted session: %v", err)
	}
	if wakeupHoldRevision(persisted) != "" {
		t.Fatal("accepted prompt did not release its wakeup hold")
	}
}

// Turning Auto-run on is the user continuing the session. When the queue cannot
// dispatch yet, the hold must not strand it behind later automatic drains.
func TestWakeupHold_EnablingQueueAutoRunReleasesHold(t *testing.T) {
	ctx := t.Context()
	repo := setupTestRepo(t)
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{isAgentRunning: true})
	taskID, sessionID := "task-held-switch", "session-held-switch"
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateStarting)
	require.NoError(t, repo.SetSessionMetadataKey(ctx, sessionID, models.SessionMetaKeyWakeupHold,
		&models.WakeupHold{Revision: "hold-switch", State: models.WakeupHoldStateHeld}))
	_, err := svc.messageQueue.QueueMessage(ctx, sessionID, taskID, "queued", "", messagequeue.QueuedByUser, false, nil)
	require.NoError(t, err)
	require.NoError(t, svc.messageQueue.SetAutoRun(ctx, sessionID, false))
	identity, err := svc.messageQueue.ResolveSessionIdentity(ctx, taskID, sessionID)
	require.NoError(t, err)

	autoRun, dispatched, err := svc.SetQueueAutoRunForSession(ctx, identity, true)
	require.NoError(t, err)
	require.True(t, autoRun)
	require.False(t, dispatched, "a starting session cannot dispatch yet")

	blocked, err := svc.wakeupHoldBlocksAutomaticContinuation(ctx, sessionID)
	require.NoError(t, err)
	require.False(t, blocked, "the later automatic drain must be able to run the queued message")
}
