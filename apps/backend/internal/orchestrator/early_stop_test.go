package orchestrator

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func TestMissingSignalRecordsEarlyStopForCurrentEntry(t *testing.T) {
	fixture := newMissingSignalFixture(t, "early-stop-record")
	fixture.step.steps[missingSignalStep].EarlyStop = &wfmodels.EarlyStopPolicy{
		MaxContinues: 5,
		Then:         wfmodels.EarlyStopThenUser,
	}
	fixture.commitOwner(t, fixture.session.ID)

	require.False(t, fixture.endTurn(t))
	session, err := fixture.repo.GetTaskSession(fixture.ctx, fixture.session.ID)
	require.NoError(t, err)
	record, ok := session.Metadata["early_stop"].(map[string]interface{})
	require.True(t, ok, "missing early-stop record: %#v", session.Metadata)
	require.Equal(t, missingSignalStep, record["step_id"])
	require.Equal(t, fixture.effect.TurnID, record["turn_id"])
	require.EqualValues(t, fixture.requireStep(t, missingSignalStep), record["entry_id"])
	pending, ok := record["pending"].(bool)
	require.True(t, ok)
	require.True(t, pending)
	require.Zero(t, record["count"])
}

func TestWorkflowEarlyStopDoesNotRecordForSiblingSession(t *testing.T) {
	fixture := newEarlyStopFixture(t, "non-owner", 2, wfmodels.EarlyStopThenUser)
	siblingID := "early-stop-non-owner-sibling"
	require.NoError(t, fixture.repo.CreateTaskSession(fixture.ctx, &models.TaskSession{
		ID: siblingID, TaskID: fixture.taskID, State: models.TaskSessionStateWaitingForInput,
	}))
	turnStarted := time.Now().UTC().Add(-time.Minute)
	created, err := fixture.repo.CreateTurnWithStepStamp(fixture.ctx, &models.Turn{
		ID: "early-stop-non-owner-turn", TaskID: fixture.taskID, TaskSessionID: siblingID,
		StartedAt: turnStarted, CreatedAt: turnStarted, UpdatedAt: turnStarted,
	})
	require.NoError(t, err)
	require.True(t, created)
	require.NoError(t, fixture.repo.CompleteTurn(fixture.ctx, "early-stop-non-owner-turn"))
	task, err := fixture.repo.GetTask(fixture.ctx, fixture.taskID)
	require.NoError(t, err)
	session, err := fixture.repo.GetTaskSession(fixture.ctx, siblingID)
	require.NoError(t, err)
	fixture.service.recordWorkflowEarlyStop(fixture.ctx, task, session, fixture.step.steps[missingSignalStep])

	session, err = fixture.repo.GetTaskSession(fixture.ctx, siblingID)
	require.NoError(t, err)
	_, exists := models.LoadWorkflowEarlyStopRecord(session.Metadata)
	require.False(t, exists)
}

func TestWorkflowEarlyStopQueuesOneContinuationWithoutMovingStep(t *testing.T) {
	fixture := newEarlyStopFixture(t, "continue-once", 2, wfmodels.EarlyStopThenUser)
	workerDone := make(chan struct{}, 1)
	fixture.service.onQueuedMessageExecutionComplete = func() {
		select {
		case workerDone <- struct{}{}:
		default:
		}
	}
	require.False(t, fixture.endTurn(t))

	fixture.service.recoverWorkflowEarlyStops(fixture.ctx)
	select {
	case <-workerDone:
	case <-time.After(5 * time.Second):
		t.Fatal("queued continuation did not finish dispatch")
	}
	fixture.service.onAgentSubscriptionSignal(fixture.ctx, fixture.taskID, fixture.session.ID)

	stored, err := fixture.repo.GetTaskSession(fixture.ctx, fixture.session.ID)
	require.NoError(t, err)
	record, ok := models.LoadWorkflowEarlyStopRecord(stored.Metadata)
	require.True(t, ok)
	require.False(t, record.Pending)
	require.Equal(t, 1, record.Count)
	require.Equal(t, fixture.effect.TurnID, record.TurnID)
	require.Equal(t, missingSignalStep, fixture.requireStepName(t))

	entries, err := fixture.service.messageQueue.ListEntries(fixture.ctx, fixture.session.ID)
	require.NoError(t, err)
	var continuations int
	for _, entry := range entries {
		if _, ok := entry.Metadata[workflowEarlyStopPromptMetadataKey]; ok {
			continuations++
			require.Contains(t, entry.Content, "(1 of 2)")
			require.Equal(t, missingSignalStep, entry.Metadata["workflow_step_name"])
			require.Contains(t, entry.Content, "step_complete_kandev")
		}
	}
	manager := fixture.service.agentManager.(*mockAgentManager)
	manager.mu.Lock()
	for _, prompt := range manager.capturedPrompts {
		if strings.Contains(prompt, "(1 of 2)") {
			continuations++
			require.Contains(t, prompt, "step_complete_kandev")
		}
	}
	manager.mu.Unlock()
	require.Equal(t, 1, continuations)
}

func TestWorkflowEarlyStopDoesNotRependClaimedTurn(t *testing.T) {
	fixture := newEarlyStopFixture(t, "same-turn-after-claim", 2, wfmodels.EarlyStopThenUser)
	require.False(t, fixture.endTurn(t))

	fixture.service.evaluateWorkflowEarlyStop(fixture.ctx, fixture.taskID, fixture.session.ID)
	stored, err := fixture.repo.GetTaskSession(fixture.ctx, fixture.session.ID)
	require.NoError(t, err)
	claimed, ok := models.LoadWorkflowEarlyStopRecord(stored.Metadata)
	require.True(t, ok)
	require.False(t, claimed.Pending)
	require.Equal(t, 1, claimed.Count)

	fixture.service.storeWorkflowEarlyStopRecord(fixture.ctx, fixture.taskID, fixture.session.ID,
		models.WorkflowEarlyStopRecord{
			StepID: claimed.StepID, EntryID: claimed.EntryID, TurnID: claimed.TurnID,
			Pending: true, Count: claimed.Count,
		})

	stored, err = fixture.repo.GetTaskSession(fixture.ctx, fixture.session.ID)
	require.NoError(t, err)
	repeated, ok := models.LoadWorkflowEarlyStopRecord(stored.Metadata)
	require.True(t, ok)
	require.Equal(t, claimed, repeated,
		"a repeated turn-complete event must not re-pend an already claimed stopped turn")
}

func TestWorkflowEarlyStopDrainDoesNotBlockTurnCompletionGuard(t *testing.T) {
	fixture := newEarlyStopFixture(t, "ready-guard", 2, wfmodels.EarlyStopThenUser)
	manager := fixture.service.agentManager.(*mockAgentManager)
	fixture.session.AgentProfileID = "early-stop-test-profile"
	require.NoError(t, fixture.repo.UpdateTaskSession(fixture.ctx, fixture.session))
	fixture.step.steps[missingSignalStep].AgentProfileID = fixture.session.AgentProfileID
	manager.isAgentRunning = true
	taskRepo := fixture.service.taskRepo.(*mockTaskRepo)
	fixture.service.stopWorkflowEarlyStopDrainWorkers()
	fixture.service = createEngineServiceWithScheduler(
		t, fixture.repo, fixture.step, taskRepo, manager,
	)
	fixture.service.turnService = &repoTurnService{repo: fixture.repo}
	t.Cleanup(fixture.service.stopWorkflowEarlyStopDrainWorkers)
	eventBus := bus.NewMemoryEventBus(testLogger())
	fixture.service.eventBus = eventBus
	fixture.service.subscribeAgentSubscriptionEvents()
	t.Cleanup(eventBus.Close)
	workerDone := make(chan struct{}, 1)
	fixture.service.onQueuedMessageExecutionComplete = func() {
		select {
		case workerDone <- struct{}{}:
		default:
		}
	}

	guard, release := fixture.service.acquireCancelInFlightGuard(fixture.session.ID)
	guard.Lock()
	guardHeld := true
	defer func() {
		if guardHeld {
			guard.Unlock()
			release()
		}
	}()
	turnComplete := make(chan bool, 1)
	go func() {
		turnComplete <- fixture.service.processOnTurnCompleteViaEngine(
			withWorkflowEffect(fixture.ctx, fixture.effect), fixture.taskID, fixture.session,
		)
	}()
	select {
	case transitioned := <-turnComplete:
		require.False(t, transitioned)
	case <-time.After(time.Second):
		guard.Unlock()
		release()
		guardHeld = false
		select {
		case <-turnComplete:
		case <-time.After(5 * time.Second):
		}
		t.Fatal("turn completion blocked while its synchronous state event drained the early-stop prompt")
	}

	status := fixture.service.messageQueue.GetStatus(fixture.ctx, fixture.session.ID)
	require.Equal(t, 1, len(status.Entries), "the worker should wait for the guard after persisting the continuation")
	guard.Unlock()
	release()
	guardHeld = false
	select {
	case <-workerDone:
	case <-time.After(5 * time.Second):
		t.Fatal("detached early-stop drain did not dispatch after the ready guard was released")
	}
	stored, err := fixture.repo.GetTaskSession(fixture.ctx, fixture.session.ID)
	require.NoError(t, err)
	record, ok := models.LoadWorkflowEarlyStopRecord(stored.Metadata)
	require.True(t, ok)
	require.False(t, record.Pending)
	require.Equal(t, 1, record.Count)

	manager.mu.Lock()
	defer manager.mu.Unlock()
	var continuations int
	for _, prompt := range manager.capturedPrompts {
		if strings.Contains(prompt, "(1 of 2)") {
			continuations++
		}
	}
	require.Equal(t, 1, continuations)
}

func TestWorkflowEarlyStopWaitsForQueueAutoRun(t *testing.T) {
	fixture := newEarlyStopFixture(t, "paused-queue", 2, wfmodels.EarlyStopThenUser)
	workerDone := make(chan struct{}, 1)
	fixture.service.onQueuedMessageExecutionComplete = func() {
		select {
		case workerDone <- struct{}{}:
		default:
		}
	}
	require.NoError(t, fixture.service.messageQueue.SetAutoRun(fixture.ctx, fixture.session.ID, false))
	require.False(t, fixture.endTurn(t))

	fixture.service.onAgentSubscriptionSignal(fixture.ctx, fixture.taskID, fixture.session.ID)
	stored, err := fixture.repo.GetTaskSession(fixture.ctx, fixture.session.ID)
	require.NoError(t, err)
	record, ok := models.LoadWorkflowEarlyStopRecord(stored.Metadata)
	require.True(t, ok)
	require.True(t, record.Pending)
	require.Zero(t, record.Count)

	require.NoError(t, fixture.service.messageQueue.SetAutoRun(fixture.ctx, fixture.session.ID, true))
	fixture.service.evaluateWorkflowEarlyStop(fixture.ctx, fixture.taskID, fixture.session.ID)
	select {
	case <-workerDone:
	case <-time.After(5 * time.Second):
		t.Fatal("resumed continuation did not finish dispatch")
	}
	stored, err = fixture.repo.GetTaskSession(fixture.ctx, fixture.session.ID)
	require.NoError(t, err)
	record, ok = models.LoadWorkflowEarlyStopRecord(stored.Metadata)
	require.True(t, ok)
	require.False(t, record.Pending)
	require.Equal(t, 1, record.Count)
}

func TestWorkflowEarlyStopWaitsForBlockingSubscriptionThenContinues(t *testing.T) {
	fixture := newEarlyStopFixture(t, "blocking-subscription", 2, wfmodels.EarlyStopThenUser)
	const targetTaskID = "early-stop-subscription-target"
	const targetSessionID = "early-stop-subscription-target-session"
	require.NoError(t, fixture.repo.CreateTask(fixture.ctx, &models.Task{
		ID: targetTaskID, WorkspaceID: "ws1", WorkflowID: "wf1", WorkflowStepID: missingSignalStep,
		Title: "Subscription target", State: v1.TaskStateInProgress, Priority: "medium",
	}))
	require.NoError(t, fixture.repo.CreateTaskSession(fixture.ctx, &models.TaskSession{
		ID: targetSessionID, TaskID: targetTaskID, State: models.TaskSessionStateWaitingForInput,
	}))
	subscription, _, err := fixture.repo.AdmitAgentSubscription(fixture.ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: fixture.taskID, SubscriberSessionID: fixture.session.ID,
		TargetKind: models.AgentSubscriptionTargetSession, TargetKey: "session:" + targetSessionID,
		TargetTaskID: targetTaskID, TargetSessionID: targetSessionID,
		Events: []string{agentSubscriptionEventSettled},
		Mode:   models.AgentSubscriptionModeWait,
	}, 20)
	require.NoError(t, err)
	workerDone := make(chan struct{}, 1)
	fixture.service.onQueuedMessageExecutionComplete = func() {
		select {
		case workerDone <- struct{}{}:
		default:
		}
	}
	require.False(t, fixture.endTurn(t))

	fixture.service.evaluateWorkflowEarlyStop(fixture.ctx, fixture.taskID, fixture.session.ID)
	stored, err := fixture.repo.GetTaskSession(fixture.ctx, fixture.session.ID)
	require.NoError(t, err)
	record, ok := models.LoadWorkflowEarlyStopRecord(stored.Metadata)
	require.True(t, ok)
	require.True(t, record.Pending)
	require.Zero(t, record.Count)

	_, ended, err := fixture.repo.EndAgentSubscription(fixture.ctx, subscription.ID,
		models.AgentSubscriptionEndUnsubscribed, "", "")
	require.NoError(t, err)
	require.True(t, ended)
	fixture.service.evaluateWorkflowEarlyStop(fixture.ctx, fixture.taskID, fixture.session.ID)
	select {
	case <-workerDone:
	case <-time.After(5 * time.Second):
		t.Fatal("continuation did not finish dispatch after the blocking subscription ended")
	}
	stored, err = fixture.repo.GetTaskSession(fixture.ctx, fixture.session.ID)
	require.NoError(t, err)
	record, ok = models.LoadWorkflowEarlyStopRecord(stored.Metadata)
	require.True(t, ok)
	require.False(t, record.Pending)
	require.Equal(t, 1, record.Count)
}

func TestWorkflowEarlyStopHoldsForQueuedSiblingMessageThenContinues(t *testing.T) {
	fixture := newEarlyStopFixture(t, "sibling-queue", 2, wfmodels.EarlyStopThenUser)
	peer := &models.TaskSession{
		ID: "early-stop-sibling-queue", TaskID: fixture.taskID,
		State: models.TaskSessionStateWaitingForInput,
	}
	require.NoError(t, fixture.repo.CreateTaskSession(fixture.ctx, peer))
	queued, err := fixture.service.messageQueue.QueueMessageWithMetadata(
		fixture.ctx, peer.ID, fixture.taskID, "Review this change", "", messagequeue.QueuedByWorkflow,
		false, nil, map[string]interface{}{messagequeue.MetadataSenderSessionID: fixture.session.ID},
	)
	require.NoError(t, err)
	require.False(t, fixture.endTurn(t))

	fixture.service.evaluateWorkflowEarlyStop(fixture.ctx, fixture.taskID, fixture.session.ID)
	stored, err := fixture.repo.GetTaskSession(fixture.ctx, fixture.session.ID)
	require.NoError(t, err)
	record, ok := models.LoadWorkflowEarlyStopRecord(stored.Metadata)
	require.True(t, ok)
	require.True(t, record.Pending)
	require.Zero(t, record.Count)

	err = fixture.service.messageQueue.RemoveEntry(fixture.ctx, peer.ID, queued.ID)
	require.NoError(t, err)
	workerDone := make(chan struct{}, 1)
	fixture.service.onQueuedMessageExecutionComplete = func() {
		select {
		case workerDone <- struct{}{}:
		default:
		}
	}
	fixture.service.evaluateWorkflowEarlyStop(fixture.ctx, fixture.taskID, fixture.session.ID)
	select {
	case <-workerDone:
	case <-time.After(5 * time.Second):
		t.Fatal("continuation did not finish dispatch after sibling queue cleared")
	}
	stored, err = fixture.repo.GetTaskSession(fixture.ctx, fixture.session.ID)
	require.NoError(t, err)
	record, ok = models.LoadWorkflowEarlyStopRecord(stored.Metadata)
	require.True(t, ok)
	require.False(t, record.Pending)
	require.Equal(t, 1, record.Count)
}

func TestWorkflowEarlyStopCancelsAfterMessageToAnotherTask(t *testing.T) {
	fixture := newEarlyStopFixture(t, "other-task-message", 2, wfmodels.EarlyStopThenUser)
	require.False(t, fixture.endTurn(t))
	started, completed, found, err := fixture.service.workflowEarlyStopTurnInterval(fixture.ctx, fixture.effect.TurnID)
	require.NoError(t, err)
	require.True(t, found)

	otherTaskID, otherSessionID, otherTurnID := "early-stop-other-task", "early-stop-other-session", "early-stop-other-turn"
	require.NoError(t, fixture.repo.CreateTask(fixture.ctx, &models.Task{ID: otherTaskID, Title: otherTaskID}))
	require.NoError(t, fixture.repo.CreateTaskSession(fixture.ctx, &models.TaskSession{
		ID: otherSessionID, TaskID: otherTaskID, State: models.TaskSessionStateWaitingForInput,
	}))
	otherCompleted := completed.Add(time.Second)
	require.NoError(t, fixture.repo.CreateTurn(fixture.ctx, &models.Turn{
		ID: otherTurnID, TaskID: otherTaskID, TaskSessionID: otherSessionID,
		StartedAt: started, CompletedAt: &otherCompleted,
	}))
	require.NoError(t, fixture.repo.CreateMessage(fixture.ctx, &models.Message{
		ID: "early-stop-cross-task-message", TaskID: otherTaskID, TaskSessionID: otherSessionID,
		TurnID: otherTurnID, AuthorType: models.MessageAuthorUser, Type: models.MessageTypeMessage,
		Metadata:  map[string]interface{}{messagequeue.MetadataSenderSessionID: fixture.session.ID},
		CreatedAt: started.Add(completed.Sub(started) / 2), UpdatedAt: started.Add(completed.Sub(started) / 2),
	}))

	fixture.service.evaluateWorkflowEarlyStop(fixture.ctx, fixture.taskID, fixture.session.ID)
	stored, err := fixture.repo.GetTaskSession(fixture.ctx, fixture.session.ID)
	require.NoError(t, err)
	record, ok := models.LoadWorkflowEarlyStopRecord(stored.Metadata)
	require.True(t, ok)
	require.False(t, record.Pending)
	require.Zero(t, record.Count)
}

func TestWorkflowEarlyStopAsksUserAtContinuationLimit(t *testing.T) {
	for _, test := range []struct {
		count int
		text  string
	}{
		{count: 1, text: "limit of 1 was reached"},
		{count: 2, text: "limit of 2 was reached"},
	} {
		t.Run(test.text, func(t *testing.T) {
			fixture := newEarlyStopFixture(t, "limit-user-"+strconv.Itoa(test.count), test.count, wfmodels.EarlyStopThenUser)
			require.False(t, fixture.endTurn(t))
			record := models.WorkflowEarlyStopRecord{
				StepID: missingSignalStep, EntryID: fixture.requireStep(t, missingSignalStep),
				TurnID: fixture.effect.TurnID, Pending: true, Count: test.count,
			}
			require.NoError(t, fixture.repo.SetSessionMetadataKey(fixture.ctx, fixture.session.ID,
				models.SessionMetaKeyWorkflowEarlyStop, record))
			creator := &mockMessageCreator{}
			fixture.service.messageCreator = creator

			fixture.service.evaluateWorkflowEarlyStop(fixture.ctx, fixture.taskID, fixture.session.ID)
			stored, err := fixture.repo.GetTaskSession(fixture.ctx, fixture.session.ID)
			require.NoError(t, err)
			claimed, ok := models.LoadWorkflowEarlyStopRecord(stored.Metadata)
			require.True(t, ok)
			require.False(t, claimed.Pending)
			require.Equal(t, test.count, claimed.Count)
			require.False(t, claimed.AskedInitial)
			creator.mu.Lock()
			require.Len(t, creator.sessionMessages, 1)
			require.Contains(t, creator.sessionMessages[0].content, test.text)
			require.Equal(t, fixture.session.ID, creator.sessionMessages[0].sessionID)
			creator.mu.Unlock()
		})
	}
}

func TestWorkflowEarlyStopAsksAvailableInitialAgentAtLimit(t *testing.T) {
	fixture := newEarlyStopFixture(t, "limit-initial", 1, wfmodels.EarlyStopThenInitialAgent)
	require.False(t, fixture.endTurn(t))
	record := models.WorkflowEarlyStopRecord{
		StepID: missingSignalStep, EntryID: fixture.requireStep(t, missingSignalStep),
		TurnID: fixture.effect.TurnID, Pending: true, Count: 1,
	}
	require.NoError(t, fixture.repo.SetSessionMetadataKey(fixture.ctx, fixture.session.ID,
		models.SessionMetaKeyWorkflowEarlyStop, record))
	initialSessionID := "early-stop-initial-agent"
	require.NoError(t, fixture.repo.CreateTaskSession(fixture.ctx, &models.TaskSession{
		ID: initialSessionID, TaskID: fixture.taskID, State: models.TaskSessionStateWaitingForInput,
	}))
	startedAt := time.Now().UTC().Add(-time.Minute)
	completedAt := startedAt.Add(time.Second)
	require.NoError(t, fixture.repo.CreateTurn(fixture.ctx, &models.Turn{
		ID: "early-stop-initial-turn", TaskID: fixture.taskID, TaskSessionID: initialSessionID,
		StartedAt: startedAt, CompletedAt: &completedAt,
	}))
	require.NoError(t, fixture.repo.SetTaskMetadataKey(fixture.ctx, fixture.taskID,
		models.MetaKeyWorkflowInitialSession, models.WorkflowInitialSessionSnapshot{SessionID: initialSessionID}))
	seedExecutorRunning(t, fixture.repo, initialSessionID, fixture.taskID, "early-stop-initial-exec")
	workerDone := make(chan struct{}, 1)
	fixture.service.onQueuedMessageExecutionComplete = func() {
		select {
		case workerDone <- struct{}{}:
		default:
		}
	}

	fixture.service.evaluateWorkflowEarlyStop(fixture.ctx, fixture.taskID, fixture.session.ID)
	select {
	case <-workerDone:
	case <-time.After(5 * time.Second):
		t.Fatal("initial-agent help request did not finish dispatch")
	}
	stored, err := fixture.repo.GetTaskSession(fixture.ctx, fixture.session.ID)
	require.NoError(t, err)
	claimed, ok := models.LoadWorkflowEarlyStopRecord(stored.Metadata)
	require.True(t, ok)
	require.False(t, claimed.Pending)
	require.True(t, claimed.AskedInitial)
	entries, err := fixture.service.messageQueue.ListEntries(fixture.ctx, initialSessionID)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Contains(t, entries[0].Content, "step agent session")
	require.Contains(t, entries[0].Content, "after 1 continuation")
	require.Contains(t, entries[0].Content, fixture.session.ID)
	require.Contains(t, entries[0].Metadata, workflowEarlyStopPromptMetadataKey)
	identity, err := fixture.service.resolveQueueIdentityForSession(fixture.ctx, &models.TaskSession{
		ID: initialSessionID, TaskID: fixture.taskID,
	})
	require.NoError(t, err)
	stale, err := fixture.service.workflowEarlyStopPromptIsStale(fixture.ctx, identity, &entries[0])
	require.NoError(t, err)
	require.False(t, stale)

	_, completedAt, found, err := fixture.service.workflowEarlyStopTurnInterval(fixture.ctx, fixture.effect.TurnID)
	require.NoError(t, err)
	require.True(t, found)
	userMessageAt := completedAt.Add(time.Second)
	require.NoError(t, fixture.repo.CreateMessage(fixture.ctx, &models.Message{
		ID: "early-stop-user-after-help-queued", TaskID: fixture.taskID, TaskSessionID: fixture.session.ID,
		TurnID: fixture.effect.TurnID, AuthorType: models.MessageAuthorUser, Type: models.MessageTypeMessage,
		Metadata:  map[string]interface{}{models.MessageMetaKeyDirectUserInput: true},
		CreatedAt: userMessageAt, UpdatedAt: userMessageAt,
	}))
	require.NoError(t, fixture.service.handleAgentSubscriptionMessageAdded(fixture.ctx,
		bus.NewEvent(events.MessageAdded, "test", map[string]interface{}{
			"task_id": fixture.taskID, "session_id": fixture.session.ID,
			"author_type": string(models.MessageAuthorUser),
			"metadata":    map[string]interface{}{models.MessageMetaKeyDirectUserInput: true},
		})))
	stale, err = fixture.service.workflowEarlyStopPromptIsStale(fixture.ctx, identity, &entries[0])
	require.NoError(t, err)
	require.True(t, stale)
}

func TestWorkflowEarlyStopFallsBackToUserWhenInitialAgentIsUnavailable(t *testing.T) {
	for _, test := range []struct {
		name             string
		initialSessionID string
		initialState     models.TaskSessionState
		askedInitial     bool
	}{
		{name: "step agent is initial", initialSessionID: "step"},
		{name: "initial session ended", initialSessionID: "ended", initialState: models.TaskSessionStateCompleted},
		{name: "already asked for this count", initialSessionID: "ready", initialState: models.TaskSessionStateWaitingForInput, askedInitial: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newEarlyStopFixture(t, "limit-fallback-"+strings.ReplaceAll(test.name, " ", "-"), 1,
				wfmodels.EarlyStopThenInitialAgent)
			require.False(t, fixture.endTurn(t))
			initialSessionID := fixture.session.ID
			if test.initialSessionID != "step" {
				initialSessionID = "early-stop-fallback-" + strings.ReplaceAll(test.initialSessionID, " ", "-")
				require.NoError(t, fixture.repo.CreateTaskSession(fixture.ctx, &models.TaskSession{
					ID: initialSessionID, TaskID: fixture.taskID, State: test.initialState,
				}))
			}
			require.NoError(t, fixture.repo.SetTaskMetadataKey(fixture.ctx, fixture.taskID,
				models.MetaKeyWorkflowInitialSession, models.WorkflowInitialSessionSnapshot{SessionID: initialSessionID}))
			record := models.WorkflowEarlyStopRecord{
				StepID: missingSignalStep, EntryID: fixture.requireStep(t, missingSignalStep),
				TurnID: fixture.effect.TurnID, Pending: true, Count: 1, AskedInitial: test.askedInitial,
			}
			require.NoError(t, fixture.repo.SetSessionMetadataKey(fixture.ctx, fixture.session.ID,
				models.SessionMetaKeyWorkflowEarlyStop, record))
			creator := &mockMessageCreator{}
			fixture.service.messageCreator = creator

			fixture.service.evaluateWorkflowEarlyStop(fixture.ctx, fixture.taskID, fixture.session.ID)
			stored, err := fixture.repo.GetTaskSession(fixture.ctx, fixture.session.ID)
			require.NoError(t, err)
			claimed, ok := models.LoadWorkflowEarlyStopRecord(stored.Metadata)
			require.True(t, ok)
			require.False(t, claimed.Pending)
			require.False(t, claimed.AskedInitial)
			creator.mu.Lock()
			require.Len(t, creator.sessionMessages, 1)
			require.Contains(t, creator.sessionMessages[0].content, "needs you")
			creator.mu.Unlock()
		})
	}
}

func TestWorkflowEarlyStopDirectUserMessageQueuedForLaterResetsCount(t *testing.T) {
	fixture := newEarlyStopFixture(t, "user-first", 3, wfmodels.EarlyStopThenUser)
	oldTurn := models.WorkflowEarlyStopRecord{
		StepID: missingSignalStep, EntryID: fixture.requireStep(t, missingSignalStep),
		TurnID: "previous-turn", Count: 2,
	}
	require.NoError(t, fixture.repo.SetSessionMetadataKey(fixture.ctx, fixture.session.ID,
		models.SessionMetaKeyWorkflowEarlyStop, oldTurn))
	require.False(t, fixture.endTurn(t))

	metadata := map[string]interface{}{models.MessageMetaKeyDirectUserInput: true}
	queued, err := fixture.service.messageQueue.QueueMessageWithMetadata(
		fixture.ctx, fixture.session.ID, fixture.taskID, "Please pause and wait.", "",
		messagequeue.QueuedByUser, false, nil, metadata,
	)
	require.NoError(t, err)
	fixture.service.messageCreator = &repositoryBackedMessageCreator{
		mockMessageCreator: &mockMessageCreator{}, repo: fixture.repo,
	}
	require.NoError(t, fixture.service.recordQueuedUserMessage(fixture.ctx, queued, nil))
	messages, err := fixture.repo.ListMessages(fixture.ctx, fixture.session.ID)
	require.NoError(t, err)
	require.NotEmpty(t, messages)
	message := messages[len(messages)-1]
	require.Equal(t, models.MessageAuthorUser, message.AuthorType)
	require.Equal(t, true, message.Metadata[models.MessageMetaKeyDirectUserInput],
		"dispatch must copy the queue's direct-user marker into the transcript")
	require.NoError(t, fixture.service.handleAgentSubscriptionMessageAdded(fixture.ctx,
		bus.NewEvent(events.MessageAdded, "test", map[string]interface{}{
			"task_id": fixture.taskID, "session_id": fixture.session.ID,
			"author_type": string(models.MessageAuthorUser), "metadata": message.Metadata,
		})))

	stored, err := fixture.repo.GetTaskSession(fixture.ctx, fixture.session.ID)
	require.NoError(t, err)
	record, ok := models.LoadWorkflowEarlyStopRecord(stored.Metadata)
	require.True(t, ok)
	require.False(t, record.Pending)
	require.Zero(t, record.Count)
	require.False(t, record.AskedInitial)
	_, completedAt, found, err := fixture.service.workflowEarlyStopTurnInterval(fixture.ctx, fixture.effect.TurnID)
	require.NoError(t, err)
	require.True(t, found)
	direct, err := fixture.service.hasDirectUserMessageAfter(fixture.ctx, fixture.session.ID, completedAt)
	require.NoError(t, err)
	require.True(t, direct)
	entries, err := fixture.service.messageQueue.ListEntries(fixture.ctx, fixture.session.ID)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, queued.ID, entries[0].ID)
	require.Equal(t, true, entries[0].Metadata[models.MessageMetaKeyDirectUserInput])
}

func TestWorkflowEarlyStopAutomatedUserMessagesDoNotResetCount(t *testing.T) {
	fixture := newEarlyStopFixture(t, "automated-message", 3, wfmodels.EarlyStopThenUser)
	require.False(t, fixture.endTurn(t))
	_, completedAt, found, err := fixture.service.workflowEarlyStopTurnInterval(fixture.ctx, fixture.effect.TurnID)
	require.NoError(t, err)
	require.True(t, found)
	record := models.WorkflowEarlyStopRecord{
		StepID: missingSignalStep, EntryID: fixture.requireStep(t, missingSignalStep),
		TurnID: fixture.effect.TurnID, Count: 2,
	}
	require.NoError(t, fixture.repo.SetSessionMetadataKey(fixture.ctx, fixture.session.ID,
		models.SessionMetaKeyWorkflowEarlyStop, record))
	fixture.service.messageCreator = &repositoryBackedMessageCreator{
		mockMessageCreator: &mockMessageCreator{}, repo: fixture.repo,
	}
	for _, test := range []struct {
		queuedBy string
		metadata map[string]interface{}
	}{
		{messagequeue.QueuedByWorkflow, map[string]interface{}{
			workflowEarlyStopPromptMetadataKey: map[string]interface{}{"kind": workflowEarlyStopPromptContinue},
		}},
		{messagequeue.QueuedByServer, map[string]interface{}{"agent_subscription_wake": true}},
		{messagequeue.QueuedByAgent, map[string]interface{}{"auto_start": true}},
	} {
		queued, queueErr := fixture.service.messageQueue.QueueMessageWithMetadata(
			fixture.ctx, fixture.session.ID, fixture.taskID, "automated prompt", "",
			test.queuedBy, false, nil, test.metadata,
		)
		require.NoError(t, queueErr)
		require.NoError(t, fixture.service.recordQueuedUserMessage(fixture.ctx, queued, nil))
		messages, listErr := fixture.repo.ListMessages(fixture.ctx, fixture.session.ID)
		require.NoError(t, listErr)
		require.NotEmpty(t, messages)
		message := messages[len(messages)-1]
		require.False(t, models.IsDirectUserInputMessage(message.AuthorType, message.Metadata),
			"automated queue dispatch must not acquire the direct-user marker")
		require.NoError(t, fixture.service.handleAgentSubscriptionMessageAdded(fixture.ctx,
			bus.NewEvent(events.MessageAdded, "test", map[string]interface{}{
				"task_id": fixture.taskID, "session_id": fixture.session.ID,
				"author_type": string(models.MessageAuthorUser), "metadata": message.Metadata,
			})))
	}

	stored, err := fixture.repo.GetTaskSession(fixture.ctx, fixture.session.ID)
	require.NoError(t, err)
	got, ok := models.LoadWorkflowEarlyStopRecord(stored.Metadata)
	require.True(t, ok)
	require.Equal(t, 2, got.Count)
	direct, err := fixture.service.hasDirectUserMessageAfter(fixture.ctx, fixture.session.ID, completedAt)
	require.NoError(t, err)
	require.False(t, direct)
}

func newEarlyStopFixture(t *testing.T, suffix string, maxContinues int, then wfmodels.EarlyStopRecipient) *missingSignalFixture {
	t.Helper()
	fixture := newMissingSignalFixture(t, suffix)
	fixture.step.steps[missingSignalStep].EarlyStop = &wfmodels.EarlyStopPolicy{
		MaxContinues: maxContinues,
		Then:         then,
	}
	fixture.commitOwner(t, fixture.session.ID)
	manager := fixture.service.agentManager.(*mockAgentManager)
	manager.repoForExecutionLookup = fixture.repo
	seedExecutorRunning(t, fixture.repo, fixture.session.ID, fixture.taskID, "early-stop-exec-"+suffix)
	t.Cleanup(fixture.service.stopWorkflowEarlyStopDrainWorkers)
	return fixture
}

func (f *missingSignalFixture) requireStepName(t *testing.T) string {
	t.Helper()
	_, stepID, _, err := f.repo.GetTaskWorkflowStepEntry(f.ctx, f.taskID)
	require.NoError(t, err)
	return stepID
}
