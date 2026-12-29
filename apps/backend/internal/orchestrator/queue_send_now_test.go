package orchestrator

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/sysprompt"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/plancomments"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func TestSelectSendNowEntriesUsesExactEntryOrSnapshot(t *testing.T) {
	status := &messagequeue.QueueStatus{Entries: []messagequeue.QueuedMessage{
		{ID: "first", Content: "one"},
		{ID: "second", Content: "two"},
	}}

	entry, ids, err := selectSendNowEntries(status, QueueSendNowScopeEntry, "second")
	if err != nil {
		t.Fatalf("entry selection error = %v", err)
	}
	if len(entry) != 1 || entry[0].ID != "second" || len(ids) != 1 || ids[0] != "second" {
		t.Fatalf("entry selection = %#v, %#v", entry, ids)
	}

	all, ids, err := selectSendNowEntries(status, QueueSendNowScopeAll, "")
	if err != nil {
		t.Fatalf("all selection error = %v", err)
	}
	if len(all) != 2 || ids[0] != "first" || ids[1] != "second" {
		t.Fatalf("all selection = %#v, %#v", all, ids)
	}
	all[0].Content = "mutated copy"
	if status.Entries[0].Content != "one" {
		t.Fatal("all selection mutated the authoritative status snapshot")
	}
}

func TestSelectSendNowEntriesRejectsEmptyAndRacedEntry(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  *messagequeue.QueueStatus
		scope   string
		entryID string
		want    error
	}{
		{name: "empty queue", status: &messagequeue.QueueStatus{}, scope: QueueSendNowScopeAll, want: ErrSendNowQueueEmpty},
		{name: "missing entry", status: &messagequeue.QueueStatus{Entries: []messagequeue.QueuedMessage{{ID: "other"}}}, scope: QueueSendNowScopeEntry, entryID: "gone", want: ErrSendNowEntryNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := selectSendNowEntries(tc.status, tc.scope, tc.entryID)
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestSendNowWorkersCanRestartAfterStop(t *testing.T) {
	svc := &Service{logger: testLogger()}

	svc.stopSendNowWorkers()
	if !svc.sendNowStopped {
		t.Fatal("stopping Send Now workers did not mark the worker owner stopped")
	}

	if err := svc.resetSendNowWorkers(); err != nil {
		t.Fatal(err)
	}
	if svc.sendNowStopped {
		t.Fatal("resetting Send Now workers left the worker owner stopped")
	}
	if svc.sendNowCtx == nil || svc.sendNowCancel == nil {
		t.Fatal("resetting Send Now workers did not create a fresh cancellable context")
	}
	select {
	case <-svc.sendNowCtx.Done():
		t.Fatal("fresh Send Now worker context is already cancelled")
	default:
	}

	svc.stopSendNowWorkers()
}

func TestSendNowRecoveryDetachesWorkerCancellation(t *testing.T) {
	svc := &Service{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var mutationCtxErr error

	err := svc.retrySendNowClaimMutation(ctx, func(recoveryCtx context.Context) error {
		mutationCtxErr = recoveryCtx.Err()
		return nil
	})

	if err != nil {
		t.Fatalf("detached recovery error = %v", err)
	}
	if mutationCtxErr != nil {
		t.Fatalf("recovery inherited worker cancellation: %v", mutationCtxErr)
	}
}

func TestStopSendNowWorkersReturnsWhenProviderIgnoresCancellation(t *testing.T) {
	svc := &Service{logger: testLogger()}
	if err := svc.resetSendNowWorkers(); err != nil {
		t.Fatal(err)
	}
	providerStarted := make(chan struct{})
	releaseProvider := make(chan struct{})
	svc.sendNowWorkers.Add(1)
	go func() {
		defer svc.sendNowWorkers.Done()
		close(providerStarted)
		<-releaseProvider
	}()
	<-providerStarted
	stopped := make(chan struct{})
	go func() {
		svc.stopSendNowWorkers()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		close(releaseProvider)
		<-stopped
		t.Fatal("Send Now shutdown waited indefinitely for a stuck provider")
	}
	if err := svc.resetSendNowWorkers(); err == nil {
		t.Fatal("restart accepted while the prior Send Now worker still owned recovery")
	}
	close(releaseProvider)
}

func TestExplicitCancellationDoesNotJoinSendNowOperation(t *testing.T) {
	operation := &cancelOperation{
		done:   make(chan struct{}),
		joined: make(chan struct{}),
		kind:   cancellationKindQueueSendNow,
	}
	svc := &Service{
		cancellationOperations: map[string]*cancelOperation{"session": operation},
	}

	_, owner, action := svc.claimExplicitCancellation("session", func(context.Context, *cancelOperation) (bool, error) {
		t.Fatal("explicit cancellation action must not be registered for Send Now")
		return false, nil
	})
	if owner {
		t.Fatal("explicit cancellation unexpectedly claimed the Send Now operation")
	}
	if action != nil {
		t.Fatal("explicit cancellation unexpectedly joined the Send Now operation")
	}
	if len(operation.actions) != 0 {
		t.Fatalf("Send Now operation gained %d explicit actions", len(operation.actions))
	}
	select {
	case <-operation.joined:
		t.Fatal("explicit cancellation should not mark Send Now as joined")
	default:
	}
}

func TestExecuteSendNowClaimRestorePreservesRecordedSources(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-1", "session-1", "step-1")
	seedExecutorRunning(t, repo, "session-1", "task-1", "exec-1")
	session, err := repo.GetTaskSession(ctx, "session-1")
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	session.State = models.TaskSessionStateWaitingForInput
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("set session waiting: %v", err)
	}

	agentMgr := &mockAgentManager{
		isAgentRunning:         true,
		promptErr:              errors.New("replacement prompt rejected"),
		repoForExecutionLookup: repo,
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
	messageCreator := &mockMessageCreator{}
	svc.messageCreator = messageCreator
	svc.activeTurns.Store("session-1", "turn-1")
	if err := svc.messageQueue.SetAutoRun(ctx, "session-1", false); err != nil {
		t.Fatalf("pause Auto-run: %v", err)
	}

	if _, err := svc.messageQueue.QueueMessageWithMetadata(ctx, "session-1", "task-1", "first", "", messagequeue.QueuedByUser, false, nil, nil); err != nil {
		t.Fatalf("seed ordinary replacement source: %v", err)
	}
	if _, err := svc.messageQueue.QueueMessageWithMetadata(ctx, "session-1", "task-1", "second", "", messagequeue.QueuedByWorkflow, false, nil,
		map[string]interface{}{messagequeue.MetadataLifecycleDurable: true}); err != nil {
		t.Fatalf("seed durable replacement source: %v", err)
	}
	sources := svc.messageQueue.GetStatus(ctx, "session-1").Entries
	if len(sources) != 2 {
		t.Fatalf("seeded replacement source count = %d, want 2", len(sources))
	}
	claimed, err := svc.messageQueue.ClaimSendNow(ctx, "session-1", []messagequeue.QueuedMessage{sources[0], sources[1]})
	if err != nil {
		t.Fatalf("claim replacement sources: %v", err)
	}
	if !svc.messageQueue.GetStatus(ctx, "session-1").AutoRun {
		t.Fatal("accepted Send Now claim did not resume Auto-run")
	}

	// Production dispatch registers the handoff before starting the worker;
	// preserve that ownership precondition for this direct worker test.
	svc.markQueuedDispatchInFlight("session-1", claimed.Dispatch.ID)
	// This test covers restore bookkeeping, not delivery. A claimed entry
	// resumes Auto-run, so pause it again: the restore-drain then leaves the
	// restored entries pending instead of dispatching their FIFO head.
	if err := svc.messageQueue.SetAutoRun(ctx, "session-1", false); err != nil {
		t.Fatalf("pause Auto-run before the worker: %v", err)
	}
	svc.executeSendNowClaim(claimed)
	if len(messageCreator.userMessages) != 1 {
		t.Fatalf("replacement retry created %d user messages, want 1", len(messageCreator.userMessages))
	}
	entries := svc.messageQueue.GetStatus(ctx, "session-1").Entries
	if len(entries) != 2 {
		t.Fatalf("restored source count = %d, want 2", len(entries))
	}
	for _, entry := range entries {
		if recorded, _ := entry.Metadata[metaKeyUserMessageRecorded].(bool); !recorded {
			t.Fatalf("restored source %q lost user_message_recorded marker: %#v", entry.ID, entry.Metadata)
		}
	}
	if svc.messageQueue.GetStatus(ctx, "session-1").AutoRun {
		t.Fatal("restoring accepted Send Now claim changed the paused Auto-run setting")
	}
}

func TestExecuteSendNowClaimRejectsRecreatedSessionBeforePrompt(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-1", "session-1", models.TaskSessionStateWaitingForInput)
	seedExecutorRunning(t, repo, "session-1", "task-1", "exec-1")
	session, err := repo.GetTaskSession(ctx, "session-1")
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	agentMgr := &mockAgentManager{isAgentRunning: true, repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
	svc.messageQueue = newAuthoritativeMemoryQueue(repo, testLogger())
	identity, err := svc.messageQueue.ResolveSessionIdentity(ctx, session.TaskID, session.ID)
	if err != nil {
		t.Fatalf("resolve queue identity: %v", err)
	}
	messageCreator := &mockMessageCreator{}
	svc.messageCreator = messageCreator
	source, err := svc.messageQueue.QueueMessageWithMetadataForSession(
		ctx, identity, "old prompt", "", messagequeue.QueuedByUser, false, nil, nil,
	)
	if err != nil {
		t.Fatalf("queue old prompt: %v", err)
	}
	claim, err := svc.messageQueue.ClaimSendNowForSession(
		ctx,
		identity,
		[]messagequeue.QueuedMessage{*source},
	)
	if err != nil {
		t.Fatalf("claim old prompt: %v", err)
	}
	reservation := svc.markQueuedDispatchInFlightWithIdentityLocked(context.Background(), identity, claim.Dispatch.ID, nil)

	if _, err := repo.DB().ExecContext(
		ctx,
		`UPDATE task_sessions SET queue_incarnation_id = ? WHERE id = ?`,
		"replacement-incarnation",
		session.ID,
	); err != nil {
		t.Fatalf("replace session incarnation: %v", err)
	}
	svc.executeSendNowClaimWithContext(ctx, claim, reservation)

	if got := len(agentMgr.capturedPrompts); got != 0 {
		t.Fatalf("replacement session prompts = %d, want 0", got)
	}
	if got := len(messageCreator.userMessages); got != 0 {
		t.Fatalf("replacement user messages = %d, want 0", got)
	}
	if got := svc.messageQueue.GetStatus(ctx, identity.SessionID).Count; got != 0 {
		t.Fatalf("old claim restored into replacement queue: count=%d", got)
	}
}

func TestPromptSendNowClaimSkipsOnTurnStartWhenAlreadyProcessed(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-1", "session-1", "step-1")
	seedExecutorRunning(t, repo, "session-1", "task-1", "exec-1")
	session, err := repo.GetTaskSession(ctx, "session-1")
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	session.State = models.TaskSessionStateWaitingForInput
	session.AgentExecutionID = "exec-1"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("set session waiting: %v", err)
	}

	stepGetter := newMockStepGetter()
	stepGetter.steps["step-1"] = &wfmodels.WorkflowStep{
		ID: "step-1", WorkflowID: "wf-1", Name: "Step 1", Position: 0,
		Events: wfmodels.StepEvents{
			OnTurnStart: []wfmodels.OnTurnStartAction{
				{Type: wfmodels.OnTurnStartMoveToNext},
			},
		},
	}
	stepGetter.steps["step-2"] = &wfmodels.WorkflowStep{
		ID: "step-2", WorkflowID: "wf-1", Name: "Step 2", Position: 1,
	}
	agentMgr := &mockAgentManager{isAgentRunning: true, repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, stepGetter, newMockTaskRepo(), agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	claim := &messagequeue.SendNowClaim{
		Dispatch: messagequeue.QueuedMessage{
			ID:        "q-1",
			SessionID: "session-1",
			TaskID:    "task-1",
			Content:   "already admitted",
			Metadata: map[string]interface{}{
				MetaKeyTurnStartAlreadyProcessed: true,
			},
		},
	}
	reservation := svc.markQueuedDispatchInFlight("session-1", claim.Dispatch.ID)
	if tracked, err := svc.claimQueuedDispatchForExecution("session-1", claim.Dispatch.ID, reservation); err != nil || !tracked {
		t.Fatalf("claim send-now dispatch: tracked=%v err=%v", tracked, err)
	}

	if _, err := svc.promptSendNowClaim(ctx, claim); err != nil {
		t.Fatalf("prompt send-now claim: %v", err)
	}

	task, err := repo.GetTask(ctx, "task-1")
	if err != nil {
		t.Fatalf("get task: %v", err)
	}
	if task.WorkflowStepID != "step-1" {
		t.Fatalf("on_turn_start fired a second time: task moved to %q, want it to stay on step-1", task.WorkflowStepID)
	}
	if len(agentMgr.capturedPrompts) != 1 {
		t.Fatalf("expected the prompt to reach PromptAgent once, captured=%d", len(agentMgr.capturedPrompts))
	}
}

func TestPromptSendNowClaimStartsCreatedSessionManually(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSessionWithStep(t, repo, "task-created", "session-created", "step-created")
	seedExecutorRunning(t, repo, "session-created", "task-created", "exec-created")

	stepGetter := newMockStepGetter()
	stepGetter.steps["step-created"] = &wfmodels.WorkflowStep{
		ID: "step-created", WorkflowID: "wf1", Name: "Created step", Position: 0,
	}
	stepGetter.workflowAgentProfileID = "profile-created"
	setWorkflowDefaultProfile(t, repo, "wf1", "profile-created")
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, "task-created", v1.TaskStateInProgress)
	agentMgr := &mockAgentManager{repoForExecutionLookup: repo}
	agentMgr.startAgentProcessFunc = func(context.Context, string) error {
		agentMgr.mu.Lock()
		accepted := agentMgr.initialPromptDispatchCallback
		agentMgr.mu.Unlock()
		if accepted != nil {
			accepted()
		}
		return nil
	}
	svc := createTestServiceWithScheduler(repo, stepGetter, taskRepo, agentMgr)
	messages := &mockMessageCreator{}
	svc.messageCreator = messages

	identity, err := svc.messageQueue.ResolveSessionIdentity(ctx, "task-created", "session-created")
	if err != nil {
		t.Fatalf("resolve session identity: %v", err)
	}
	claim := &messagequeue.SendNowClaim{
		Identity: identity,
		Dispatch: messagequeue.QueuedMessage{
			ID:        "queued-created",
			TaskID:    "task-created",
			SessionID: "session-created",
			Content:   "manual capacity override",
		},
	}

	deliveryAttempted, err := svc.promptSendNowClaim(ctx, claim)
	if err != nil {
		t.Fatalf("prompt Send Now claim: %v", err)
	}
	if !deliveryAttempted {
		t.Fatal("created-session Send Now did not report delivery")
	}
	if len(messages.userMessages) != 1 {
		t.Fatalf("created-session Send Now recorded %d user messages, want 1", len(messages.userMessages))
	}

	session, err := repo.GetTaskSession(ctx, "session-created")
	if err != nil {
		t.Fatalf("reload created session: %v", err)
	}
	if session.State == models.TaskSessionStateCreated {
		t.Fatal("created-session Send Now left the session in CREATED")
	}
	agentMgr.mu.Lock()
	descriptionCalls := len(agentMgr.setExecutionDescriptionCalls)
	agentMgr.mu.Unlock()
	if descriptionCalls != 1 {
		t.Fatalf("created-session Send Now made %d launch description calls, want 1", descriptionCalls)
	}
}

func TestSendQueuedNowConsumesCeilingLaunchAndPreservesWorkflowPrompt(t *testing.T) {
	ctx := context.Background()
	const promptReferenceContext = "EXPANDED PROMPT REFERENCES: The message above references saved prompts by @name. " +
		"Use these expansions as hidden context while preserving the original @mentions.\n\n### @principles\nApply the repository principles."
	repo := setupTestRepo(t)
	seedTaskAndSessionWithStep(t, repo, "queued-created", "queued-session", "queued-step")
	seedExecutorRunning(t, repo, "queued-session", "queued-created", "prepared-exec")

	stepGetter := newMockStepGetter()
	stepGetter.steps["queued-step"] = &wfmodels.WorkflowStep{
		ID: "queued-step", WorkflowID: "wf1", Name: "Queued workflow step", Position: 0,
	}
	stepGetter.workflowAgentProfileID = "profile-queued"
	setWorkflowDefaultProfile(t, repo, "wf1", "profile-queued")
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, "queued-created", v1.TaskStateScheduling)
	agentMgr := &mockAgentManager{repoForExecutionLookup: repo}
	agentMgr.startAgentProcessFunc = func(context.Context, string) error {
		agentMgr.mu.Lock()
		accepted := agentMgr.initialPromptDispatchCallback
		agentMgr.mu.Unlock()
		if accepted != nil {
			accepted()
		}
		return nil
	}
	svc := createTestServiceWithScheduler(repo, stepGetter, taskRepo, agentMgr)
	svc.messageCreator = &mockMessageCreator{}
	t.Cleanup(svc.stopSendNowWorkers)

	queuedAt := time.Date(2026, 9, 17, 12, 0, 0, 0, time.UTC)
	deferral := models.CeilingDeferral{
		Kind: models.CeilingLaunchStartCreated,
		Payload: map[string]interface{}{
			metaKeySessionID:           "queued-session",
			metaKeyAgentProfileID:      "profile-queued",
			metaKeyPrompt:              "workflow prompt @principles\n\n" + sysprompt.Wrap(promptReferenceContext),
			"prompt_already_composed":  true,
			"prompt_reference_context": promptReferenceContext,
			"skip_message_record":      true,
		},
		Origin:          string(launchOriginAutomatic),
		ReasonCode:      ceilingReasonRefused,
		QueuedAt:        queuedAt,
		Ceiling:         5,
		Population:      6,
		PopulationKnown: true,
	}
	if err := repo.SetTaskMetadataKey(ctx, "queued-created", models.MetaKeyDeferredLaunch, models.CeilingRecordKeys(deferral)); err != nil {
		t.Fatalf("persist ceiling deferral: %v", err)
	}
	queued, err := svc.messageQueue.QueueMessage(
		ctx, "queued-session", "queued-created", "pending Continue", "", messagequeue.QueuedByUser, false, nil,
	)
	if err != nil {
		t.Fatalf("queue Continue: %v", err)
	}

	sent, err := svc.SendQueuedNow(ctx, "queued-session", QueueSendNowScopeEntry, queued.ID)
	if err != nil {
		t.Fatalf("SendQueuedNow: %v", err)
	}
	if sent != 1 {
		t.Fatalf("SendQueuedNow sent %d entries, want 1", sent)
	}

	deadline := time.Now().Add(3 * time.Second)
	launched := false
	for time.Now().Before(deadline) {
		agentMgr.mu.Lock()
		descriptionCalls := len(agentMgr.setExecutionDescriptionCalls)
		descriptions := make([]string, 0, descriptionCalls)
		for _, call := range agentMgr.setExecutionDescriptionCalls {
			descriptions = append(descriptions, call.Prompt)
		}
		agentMgr.mu.Unlock()
		if descriptionCalls == 1 {
			if !strings.Contains(descriptions[0], "workflow prompt @principles") || !strings.Contains(descriptions[0], "pending Continue") ||
				!strings.Contains(descriptions[0], "Apply the repository principles.") ||
				strings.Count(descriptions[0], promptReferenceContext) != 1 {
				t.Fatalf("created-session launch prompt = %q, want workflow prompt, trusted context once, and Continue", descriptions[0])
			}
			launched = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !launched {
		session, sessionErr := repo.GetTaskSession(ctx, "queued-session")
		status := svc.messageQueue.GetStatus(ctx, "queued-session")
		agentMgr.mu.Lock()
		capturedPrompts := append([]string(nil), agentMgr.capturedPrompts...)
		descriptionCalls := append([]promptCall(nil), agentMgr.setExecutionDescriptionCalls...)
		agentMgr.mu.Unlock()
		t.Fatalf("SendQueuedNow did not accept the created-session launch before the timeout: record=%#v session=%#v session_err=%v queue=%#v prompts=%#v descriptions=%#v", deferredLaunchOf(t, svc, "queued-created"), session, sessionErr, status, capturedPrompts, descriptionCalls)
	}

	// The created-session launch is owned by the Send Now worker. The agent
	// manager callback above happens before that worker returns and settles the
	// exact ceiling record, so wait for the durable settlement boundary before
	// asserting the replay is gone.
	settleDeadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(settleDeadline) {
		record := deferredLaunchOf(t, svc, "queued-created")
		if record == nil || !models.HasCeilingDeferredIntent(&models.Task{Metadata: map[string]interface{}{
			models.MetaKeyDeferredLaunch: record,
		}}) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	record := deferredLaunchOf(t, svc, "queued-created")
	if record != nil && models.HasCeilingDeferredIntent(&models.Task{Metadata: map[string]interface{}{
		models.MetaKeyDeferredLaunch: record,
	}}) {
		t.Fatalf("SendQueuedNow left the original ceiling launch replayable: %#v", record)
	}
	agentMgr.mu.Lock()
	beforeSweeps := len(agentMgr.setExecutionDescriptionCalls)
	agentMgr.mu.Unlock()

	// Completion and every later sweep must observe an empty ceiling half. In
	// particular, a replay must not send the old workflow prompt a second time.
	svc.drainDeferredCeilingLaunches(ctx)
	svc.drainDeferredCeilingLaunches(ctx)
	agentMgr.mu.Lock()
	afterSweeps := len(agentMgr.setExecutionDescriptionCalls)
	agentMgr.mu.Unlock()
	if afterSweeps != beforeSweeps {
		t.Fatalf("subsequent ceiling sweeps dispatched %d duplicate launches", afterSweeps-beforeSweeps)
	}
}

func TestPromptSendNowClaimRejectsPlanCommentWhenTranscriptPersistenceFails(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-1", "session-1", "step-1")
	seedExecutorRunning(t, repo, "session-1", "task-1", "exec-1")
	session, err := repo.GetTaskSession(ctx, "session-1")
	if err != nil {
		t.Fatal(err)
	}
	session.State = models.TaskSessionStateWaitingForInput
	session.AgentExecutionID = "exec-1"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatal(err)
	}

	agentMgr := &mockAgentManager{isAgentRunning: true, repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(
		repo, newMockStepGetter(), newMockTaskRepo(), agentMgr,
	)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
	svc.messageCreator = &mockMessageCreator{userMessageErr: errors.New("transcript unavailable")}
	claim := &messagequeue.SendNowClaim{
		Sources: []messagequeue.QueuedMessage{
			{ID: "q-ordinary", Metadata: map[string]interface{}{}},
			{ID: "q-plan-comment", Metadata: map[string]interface{}{
				plancomments.MetadataClientQueueID:      "q-plan-comment",
				plancomments.MetadataRequestFingerprint: "fingerprint-plan-comment",
			}},
		},
		Dispatch: messagequeue.QueuedMessage{
			ID: "q-combined", SessionID: "session-1", TaskID: "task-1", Content: "ordinary\n\nplan feedback",
			Metadata: map[string]interface{}{},
		},
	}
	reservation := svc.markQueuedDispatchInFlight("session-1", claim.Dispatch.ID)
	tracked, err := svc.claimQueuedDispatchForExecution(
		"session-1", claim.Dispatch.ID, reservation,
	)
	if err != nil || !tracked {
		t.Fatalf("claim send-now dispatch: tracked=%v err=%v", tracked, err)
	}

	_, err = svc.promptSendNowClaim(ctx, claim)
	if !errors.Is(err, errLifecyclePromptMessagePersistence) {
		t.Fatalf("prompt send-now plan comment error = %v", err)
	}
	if got := len(agentMgr.capturedPromptCalls); got != 0 {
		t.Fatalf("prompt calls after transcript failure = %d, want 0", got)
	}
}

func TestSendQueuedNowMissingEntryPreservesAutoRunOff(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-1", "session-1", models.TaskSessionStateWaitingForInput)
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	if _, err := svc.messageQueue.QueueMessage(
		ctx, "session-1", "task-1", "pending", "", messagequeue.QueuedByUser, false, nil,
	); err != nil {
		t.Fatalf("queue message: %v", err)
	}
	if err := svc.messageQueue.SetAutoRun(ctx, "session-1", false); err != nil {
		t.Fatalf("pause Auto-run: %v", err)
	}

	if _, err := svc.SendQueuedNow(ctx, "session-1", QueueSendNowScopeEntry, "missing"); !errors.Is(err, ErrSendNowEntryNotFound) {
		t.Fatalf("SendQueuedNow error = %v, want %v", err, ErrSendNowEntryNotFound)
	}
	status := svc.messageQueue.GetStatus(ctx, "session-1")
	if status.AutoRun {
		t.Fatal("rejected Send Now selection resumed Auto-run")
	}
	if status.Count != 1 {
		t.Fatalf("rejected Send Now changed queue count to %d", status.Count)
	}
}
func TestSendNowRestoresPendingFIFOWithSessionGeneration(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-1", "session-1", "step-1")
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())

	if _, err := svc.messageQueue.QueueMessage(
		ctx, "session-1", "task-1", "pending", "", messagequeue.QueuedByUser, false, nil,
	); err != nil {
		t.Fatalf("queue message: %v", err)
	}
	if _, err := svc.messageQueue.PurgeSession(ctx, "session-1"); err != nil {
		t.Fatalf("purge session: %v", err)
	}
	source, err := svc.messageQueue.QueueMessage(
		ctx, "session-1", "task-1", "replacement", "", messagequeue.QueuedByUser, false, nil,
	)
	if err != nil {
		t.Fatalf("queue replacement: %v", err)
	}
	reserved, ok := svc.messageQueue.ReserveQueued(ctx, "session-1")
	if !ok {
		t.Fatal("reserve pending FIFO handoff")
	}
	reservation := svc.markQueuedDispatchInFlightWithSource("session-1", reserved.ID, reserved)

	claim, err := svc.sendNowRestoreClaimForReservation(ctx, reservation)
	if err != nil {
		t.Fatalf("build pending Send Now restore claim: %v", err)
	}
	if claim.SessionGeneration == 0 {
		t.Fatal("pending Send Now restore claim omitted the session generation")
	}
	if err := svc.messageQueue.RestoreSendNowClaim(ctx, claim); err != nil {
		t.Fatalf("restore pending Send Now claim: %v", err)
	}
	status := svc.messageQueue.GetStatus(ctx, "session-1")
	if len(status.Entries) != 1 || status.Entries[0].ID != source.ID {
		t.Fatalf("restored queue = %#v, want replacement entry", status.Entries)
	}
}

func TestPendingSendNowRestoreUsesReservationGeneration(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-1", "session-1", "step-1")
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	if _, err := svc.messageQueue.QueueMessage(
		ctx, "session-1", "task-1", "pending", "", messagequeue.QueuedByUser, false, nil,
	); err != nil {
		t.Fatalf("queue message: %v", err)
	}
	reserved, ok := svc.messageQueue.ReserveQueued(ctx, "session-1")
	if !ok {
		t.Fatal("reserve pending FIFO handoff")
	}
	reservation := svc.markQueuedDispatchInFlightWithSource("session-1", reserved.ID, reserved)
	if _, err := svc.messageQueue.PurgeTask(ctx, "task-1"); err != nil {
		t.Fatalf("purge task: %v", err)
	}

	claim, err := svc.sendNowRestoreClaimForReservation(ctx, reservation)
	if err != nil {
		t.Fatalf("build pending Send Now restore claim: %v", err)
	}
	if claim.SessionGeneration != 0 {
		t.Fatalf("restore session generation = %d, want reservation generation 0", claim.SessionGeneration)
	}
	if claim.SourceGenerations["task-1"] != 0 {
		t.Fatalf("restore task generation = %d, want reservation generation 0", claim.SourceGenerations["task-1"])
	}
}

func TestSendQueuedNowSupersedesPendingFIFOHandoff(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-1", "session-1", "step-1")
	seedExecutorRunning(t, repo, "session-1", "task-1", "exec-1")
	session, err := repo.GetTaskSession(ctx, "session-1")
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	session.State = models.TaskSessionStateWaitingForInput
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("set session waiting: %v", err)
	}

	agentMgr := &mockAgentManager{
		isAgentRunning:         true,
		promptDone:             make(chan struct{}),
		repoForExecutionLookup: repo,
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
	svc.messageCreator = &mockMessageCreator{}

	reservationMetadata := map[string]interface{}{
		messagequeue.MetadataLifecycleDurable: true,
	}
	if _, err := svc.messageQueue.QueueMessageWithMetadata(
		ctx, "session-1", "task-1", "first queued", "", messagequeue.QueuedByWorkflow, false, nil, reservationMetadata,
	); err != nil {
		t.Fatalf("queue first message: %v", err)
	}
	if _, err := svc.messageQueue.QueueMessageWithMetadata(
		ctx, "session-1", "task-1", "second queued", "", messagequeue.QueuedByUser, false, nil, nil,
	); err != nil {
		t.Fatalf("queue second message: %v", err)
	}

	reserved, ok := svc.messageQueue.ReserveQueued(ctx, "session-1")
	if !ok || reserved == nil || reserved.Content != "first queued" {
		t.Fatalf("reserve FIFO head: message=%#v ok=%v", reserved, ok)
	}
	reservation := svc.markQueuedDispatchInFlightWithSource("session-1", reserved.ID, reserved)

	sent, err := svc.SendQueuedNow(ctx, "session-1", QueueSendNowScopeAll, "")
	if err != nil {
		t.Fatalf("send now: %v", err)
	}
	if sent != 2 {
		t.Fatalf("send now sent_count = %d, want 2", sent)
	}
	// The real FIFO worker may already be runnable when Send Now wins. Run its
	// stale handoff synchronously here as well: it must observe the superseded
	// phase and neither requeue the durable source nor create side effects.
	svc.executeQueuedMessageWithReservation("session-1", reserved, reservation)

	select {
	case <-agentMgr.promptDone:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for aggregate replacement prompt")
	}
	if len(agentMgr.capturedPrompts) != 1 {
		t.Fatalf("replacement prompt count = %d, want 1", len(agentMgr.capturedPrompts))
	}
	if got := agentMgr.capturedPrompts[0]; got != "first queued\n\nsecond queued" {
		t.Fatalf("replacement prompt = %q, want FIFO aggregate", got)
	}
	if !strings.Contains(agentMgr.capturedPrompts[0], "first queued") ||
		!strings.Contains(agentMgr.capturedPrompts[0], "second queued") {
		t.Fatalf("replacement prompt lost a queued body: %q", agentMgr.capturedPrompts[0])
	}
	if got := svc.messageQueue.GetStatus(ctx, "session-1").Count; got != 0 {
		t.Fatalf("queue count after aggregate dispatch = %d, want 0", got)
	}
	if got := len(svc.messageCreator.(*mockMessageCreator).userMessages); got != 1 {
		t.Fatalf("visible replacement message count = %d, want 1", got)
	}
}

// callbackAfterPromptEntryAgentManager models a provider that accepts a prompt
// after entering its turn and before the turn finishes. The callback must be
// able to release admission while the provider call remains in progress.
type callbackAfterPromptEntryAgentManager struct {
	*mockAgentManager
	promptEntries []<-chan struct{}
	promptCalls   atomic.Int32
}

func (m *callbackAfterPromptEntryAgentManager) PromptAgentWithDispatchCallback(
	ctx context.Context,
	executionID, prompt string,
	attachments []v1.MessageAttachment,
	dispatchOnly bool,
	onDispatched func(),
) (*executor.PromptResult, error) {
	type promptResult struct {
		result *executor.PromptResult
		err    error
	}
	resultCh := make(chan promptResult, 1)
	go func() {
		result, err := m.PromptAgent(ctx, executionID, prompt, attachments, dispatchOnly)
		resultCh <- promptResult{result: result, err: err}
	}()

	call := int(m.promptCalls.Add(1)) - 1
	if call < len(m.promptEntries) {
		select {
		case <-m.promptEntries[call]:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if onDispatched != nil {
		onDispatched()
	}
	result := <-resultCh
	return result.result, result.err
}

func (m *callbackAfterPromptEntryAgentManager) PromptAgentWithAdmissionCallback(
	ctx context.Context,
	executionID, prompt string,
	attachments []v1.MessageAttachment,
	dispatchOnly bool,
	beforeAdmission func(context.Context, string, []v1.MessageAttachment) error,
	onDispatched func(),
) (*executor.PromptResult, error) {
	if beforeAdmission != nil {
		if err := beforeAdmission(ctx, prompt, attachments); err != nil {
			return nil, err
		}
	}
	return m.PromptAgentWithDispatchCallback(
		ctx, executionID, prompt, attachments, dispatchOnly, onDispatched,
	)
}

// @covers AC-UI-MESSAGE-QUEUE-SEND-NOW-001.2
// @covers AC-UI-MESSAGE-QUEUE-SEND-NOW-001.7
// @covers AC-UI-MESSAGE-QUEUE-SEND-NOW-001.9
func TestSendQueuedNowCancelsLiveFIFOTurn(t *testing.T) {
	for _, tc := range []struct {
		name               string
		scope              string
		entryID            string
		logicalProfileID   string
		executionProfileID string
		wantSentCount      int
		wantPrompt         string
		wantRemaining      string
	}{
		{
			name:               "entry with fixed profile",
			scope:              QueueSendNowScopeEntry,
			logicalProfileID:   "fixed-profile",
			executionProfileID: "fixed-profile",
			wantSentCount:      1,
			wantPrompt:         "urgent B",
			wantRemaining:      "later C",
		},
		{
			name:               "all with dynamic Cursor execution",
			scope:              QueueSendNowScopeAll,
			logicalProfileID:   "dynamic-profile",
			executionProfileID: "cursor-profile",
			wantSentCount:      2,
			wantPrompt:         "urgent B\n\nlater C",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			repo := setupTestRepo(t)
			seedSession(t, repo, "task-1", "session-1", "step-1")
			seedExecutorRunning(t, repo, "session-1", "task-1", "exec-cursor")
			session, err := repo.GetTaskSession(ctx, "session-1")
			if err != nil {
				t.Fatalf("get session: %v", err)
			}
			session.State = models.TaskSessionStateWaitingForInput
			session.AgentProfileID = tc.logicalProfileID
			session.ExecutionProfileID = tc.executionProfileID
			if err := repo.UpdateTaskSession(ctx, session); err != nil {
				t.Fatalf("set session ready with execution attribution: %v", err)
			}

			firstPromptEntered := make(chan struct{})
			allowFirstPrompt := make(chan struct{})
			secondPromptEntered := make(chan struct{})
			allowSecondPrompt := make(chan struct{})
			var releaseFirstPrompt, releaseSecondPrompt sync.Once
			var promptCount atomic.Int32
			baseAgentMgr := &mockAgentManager{
				isAgentRunning:         true,
				repoForExecutionLookup: repo,
				promptAgentFunc: func(context.Context, string, string, []v1.MessageAttachment, bool) (*executor.PromptResult, error) {
					switch promptCount.Add(1) {
					case 1:
						close(firstPromptEntered)
						<-allowFirstPrompt
					case 2:
						close(secondPromptEntered)
						<-allowSecondPrompt
					default:
						t.Errorf("FIFO/Send Now dispatched more than two prompts")
					}
					return &executor.PromptResult{}, nil
				},
			}
			agentMgr := &callbackAfterPromptEntryAgentManager{
				mockAgentManager: baseAgentMgr,
				promptEntries:    []<-chan struct{}{firstPromptEntered, secondPromptEntered},
			}
			svc := createTestServiceWithAgent(repo, newQueueTestStepGetter("step-1"), newMockTaskRepo(), agentMgr)
			svc.messageQueue.SetAutoMergeEnabled(false)
			svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
			svc.messageCreator = &mockMessageCreator{}
			t.Cleanup(func() {
				releaseFirstPrompt.Do(func() { close(allowFirstPrompt) })
				releaseSecondPrompt.Do(func() { close(allowSecondPrompt) })
				svc.stopSendNowWorkers()
			})

			if _, err := svc.messageQueue.QueueMessageWithMetadata(
				ctx, "session-1", "task-1", "running A", "", messagequeue.QueuedByUser, false, nil, nil,
			); err != nil {
				t.Fatalf("queue FIFO message A: %v", err)
			}
			if !svc.drainQueuedMessageForPromptableSession(ctx, "session-1") {
				t.Fatal("ordinary FIFO drain did not start A")
			}
			select {
			case <-firstPromptEntered:
			case <-time.After(5 * time.Second):
				t.Fatal("timed out waiting for FIFO prompt A")
			}

			if _, err := svc.messageQueue.QueueMessageWithMetadata(
				ctx, "session-1", "task-1", "urgent B", "", messagequeue.QueuedByUser, false, nil, nil,
			); err != nil {
				t.Fatalf("queue Send Now message B: %v", err)
			}
			if _, err := svc.messageQueue.QueueMessageWithMetadata(
				ctx, "session-1", "task-1", "later C", "", messagequeue.QueuedByUser, false, nil, nil,
			); err != nil {
				t.Fatalf("queue FIFO remainder C: %v", err)
			}
			status := svc.messageQueue.GetStatus(ctx, "session-1")
			if len(status.Entries) != 2 {
				t.Fatalf("queued remainder before Send Now = %#v, want B and C", status.Entries)
			}
			if tc.scope == QueueSendNowScopeEntry {
				tc.entryID = status.Entries[0].ID
			}

			sent, err := svc.SendQueuedNow(ctx, "session-1", tc.scope, tc.entryID)
			if err != nil {
				t.Fatalf("Send Now error = %v, want successful replacement", err)
			}
			if sent != tc.wantSentCount {
				t.Fatalf("Send Now sent count = %d, want %d", sent, tc.wantSentCount)
			}
			if got := agentMgr.cancelAgentCalls.Load(); got == 0 {
				t.Fatal("Send Now did not cancel the live FIFO turn A")
			}

			status = svc.messageQueue.GetStatus(ctx, "session-1")
			if tc.wantRemaining == "" {
				if status.Count != 0 {
					t.Fatalf("queue while replacement B is held = %#v, want empty", status.Entries)
				}
			} else if status.Count != 1 || status.Entries[0].Content != tc.wantRemaining {
				t.Fatalf("queue while replacement B is held = %#v, want %q", status.Entries, tc.wantRemaining)
			}

			releaseFirstPrompt.Do(func() { close(allowFirstPrompt) })
			select {
			case <-secondPromptEntered:
			case <-time.After(5 * time.Second):
				t.Fatal("timed out waiting for Send Now replacement prompt")
			}

			agentMgr.mu.Lock()
			prompts := append([]string(nil), agentMgr.capturedPrompts...)
			agentMgr.mu.Unlock()
			if len(prompts) != 2 {
				t.Fatalf("captured prompt count = %d, want FIFO A and replacement", len(prompts))
			}
			if prompts[1] != tc.wantPrompt {
				t.Fatalf("replacement prompt = %q, want %q", prompts[1], tc.wantPrompt)
			}

			releaseSecondPrompt.Do(func() { close(allowSecondPrompt) })
		})
	}
}

func TestSendQueuedNowCancelsActiveTurnWhenSessionProjectionIsPromptable(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-1", "session-1", "step-1")
	seedExecutorRunning(t, repo, "session-1", "task-1", "exec-1")
	turns := &repoTurnService{repo: repo}
	if _, err := turns.StartTurn(ctx, "session-1"); err != nil {
		t.Fatalf("start active turn: %v", err)
	}

	// The turn store can observe a live turn before the session projection moves
	// out of WAITING_FOR_INPUT. Send Now must use the authoritative active turn
	// identity instead of admitting a concurrent prompt from the stale projection.
	session, err := repo.GetTaskSession(ctx, "session-1")
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	session.State = models.TaskSessionStateWaitingForInput
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("persist stale promptable projection: %v", err)
	}

	agentMgr := &mockAgentManager{
		isAgentRunning:         true,
		repoForExecutionLookup: repo,
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	svc.turnService = turns
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
	svc.messageCreator = &mockMessageCreator{}
	svc.messageQueue.SetAutoMergeEnabled(false)
	t.Cleanup(func() { svc.stopSendNowWorkers() })

	for _, content := range []string{"queued A", "urgent B", "queued C"} {
		if _, err := svc.messageQueue.QueueMessageWithMetadata(
			ctx, "session-1", "task-1", content, "", messagequeue.QueuedByUser, false, nil, nil,
		); err != nil {
			t.Fatalf("queue %q: %v", content, err)
		}
	}
	status := svc.messageQueue.GetStatus(ctx, "session-1")
	if len(status.Entries) != 3 {
		t.Fatalf("queued entries = %#v, want A, B, C", status.Entries)
	}

	if _, err := svc.SendQueuedNow(ctx, "session-1", QueueSendNowScopeEntry, status.Entries[1].ID); err != nil {
		t.Fatalf("Send Now error = %v", err)
	}
	if got := agentMgr.cancelAgentCalls.Load(); got != 1 {
		t.Fatalf("cancel calls = %d, want one for the active turn despite the promptable session projection", got)
	}
}

func TestSendQueuedNowConflictsAfterFIFOHandoffAccepted(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-1", "session-1", "step-1")
	seedExecutorRunning(t, repo, "session-1", "task-1", "exec-1")
	session, err := repo.GetTaskSession(ctx, "session-1")
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	session.State = models.TaskSessionStateWaitingForInput
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("set session waiting: %v", err)
	}

	preClaimEntered := make(chan struct{})
	releasePreClaim := make(chan struct{})
	var releasePreClaimOnce sync.Once
	var executionLookupCalls atomic.Int32
	promptDone := make(chan struct{})
	agentMgr := &mockAgentManager{
		isAgentRunning:         true,
		repoForExecutionLookup: repo,
		promptDone:             promptDone,
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
			if executionLookupCalls.Add(1) == 1 {
				close(preClaimEntered)
				<-releasePreClaim
			}
			return "exec-1", nil
		},
	}
	svc := createTestServiceWithAgent(repo, newQueueTestStepGetter("step-1"), newMockTaskRepo(), agentMgr)
	svc.messageQueue.SetAutoMergeEnabled(false)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
	svc.messageCreator = &mockMessageCreator{}
	t.Cleanup(func() {
		releasePreClaimOnce.Do(func() { close(releasePreClaim) })
		svc.stopSendNowWorkers()
	})

	for _, content := range []string{"first queued", "second queued"} {
		if _, err := svc.messageQueue.QueueMessageWithMetadata(
			ctx, "session-1", "task-1", content, "", messagequeue.QueuedByUser, false, nil, nil,
		); err != nil {
			t.Fatalf("queue %q: %v", content, err)
		}
	}
	if !svc.drainQueuedMessageForPromptableSession(ctx, "session-1") {
		t.Fatal("normal FIFO drain did not start")
	}
	select {
	case <-preClaimEntered:
		// GetExecutionIDForSession fires before claimSessionRunningForPrompt
		// acquires the cancelInFlight guard. Blocking here lets Send Now detect
		// the accepted FIFO reservation without waiting on the guard held through
		// provider acceptance.
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for FIFO prompt claim barrier")
	}

	if _, err := svc.SendQueuedNow(ctx, "session-1", QueueSendNowScopeAll, ""); !errors.Is(err, ErrSendNowConflict) {
		t.Fatalf("send now error = %v, want %v", err, ErrSendNowConflict)
	}
	if got := agentMgr.cancelAgentCalls.Load(); got != 0 {
		t.Fatalf("send now cancelled accepted FIFO turn %d times, want 0", got)
	}
	status := svc.messageQueue.GetStatus(ctx, "session-1")
	if status.Count != 1 || status.Entries[0].Content != "second queued" {
		t.Fatalf("remaining queue = %#v, want second queued only", status.Entries)
	}

	releasePreClaimOnce.Do(func() { close(releasePreClaim) })
	select {
	case <-promptDone:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for FIFO prompt")
	}
}

func TestStreamCompletePreservesAcceptedSendNowDispatch(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task1", "session1", "step1")
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	svc.turnService = &repoTurnService{repo: repo}
	reservation := svc.markQueuedDispatchInFlight("session1", "dispatch-1")
	tracked, err := svc.claimQueuedDispatchForExecution("session1", "dispatch-1", reservation)
	if err != nil || !tracked {
		t.Fatalf("claim accepted dispatch: tracked=%v err=%v", tracked, err)
	}
	successor, err := svc.turnService.StartTurn(ctx, "session1")
	if err != nil {
		t.Fatalf("start successor turn: %v", err)
	}
	reservation.bindSuccessorTurn(successor.ID)
	if !svc.isCurrentQueuedDispatch("session1", "dispatch-1") {
		t.Fatal("accepted send-now dispatch was not current before stream complete")
	}

	svc.completeTurnForTaskSession(ctx, "task1", "session1")
	if !svc.isCurrentQueuedDispatch("session1", "dispatch-1") {
		t.Fatal("stream-only predecessor complete wiped accepted send-now dispatch")
	}
	active, err := svc.turnService.GetActiveTurn(ctx, "session1")
	if err != nil {
		t.Fatalf("get active turn: %v", err)
	}
	if active == nil || active.ID != successor.ID {
		t.Fatalf("active successor = %#v, want %s", active, successor.ID)
	}
	svc.completeTurnForSession(ctx, "session1")
	if svc.isCurrentQueuedDispatch("session1", "dispatch-1") {
		t.Fatal("ready-path successor complete left accepted send-now dispatch blocking the next queue action")
	}
}

func TestLiveSendNowSuccessorDoesNotConflictAndStaysProtected(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task1", "session1", "step1")
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	svc.turnService = &repoTurnService{repo: repo}
	reservation := svc.markQueuedDispatchInFlight("session1", "dispatch-1")
	if _, err := svc.claimQueuedDispatchForExecution("session1", "dispatch-1", reservation); err != nil {
		t.Fatalf("claim accepted dispatch: %v", err)
	}
	successor, err := svc.turnService.StartTurn(ctx, "session1")
	if err != nil {
		t.Fatalf("start successor turn: %v", err)
	}
	reservation.bindSuccessorTurn(successor.ID)
	if !svc.isQueuedDispatchAccepted("session1") {
		t.Fatal("handoff reservation should conflict before it is live")
	}

	svc.markAcceptedDispatchLive("session1", reservation)
	if svc.isQueuedDispatchAccepted("session1") {
		t.Fatal("live send-now successor still reported as a handoff conflict")
	}
	if _, err := svc.pendingQueuedDispatchForSendNow("session1"); err != nil {
		t.Fatalf("live successor blocked send-now restore: %v", err)
	}

	svc.completeTurnForTaskSession(ctx, "task1", "session1")
	if !svc.isCurrentQueuedDispatch("session1", "dispatch-1") {
		t.Fatal("stream-only predecessor complete wiped live send-now dispatch")
	}
	active, err := svc.turnService.GetActiveTurn(ctx, "session1")
	if err != nil {
		t.Fatalf("get active successor turn: %v", err)
	}
	if active == nil || active.ID != successor.ID {
		t.Fatalf("active successor = %#v, want %s", active, successor.ID)
	}
}

func TestSendQueuedNowCancelsLiveReplacementTurn(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-1", "session-1", "step-1")
	seedExecutorRunning(t, repo, "session-1", "task-1", "exec-1")
	session, err := repo.GetTaskSession(ctx, "session-1")
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	session.State = models.TaskSessionStateWaitingForInput
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("set session waiting: %v", err)
	}

	firstPromptEntered := make(chan struct{})
	allowFirstPrompt := make(chan struct{})
	secondPromptEntered := make(chan struct{})
	allowSecondPrompt := make(chan struct{})
	var releaseFirstPrompt, releaseSecondPrompt, markSecondPrompt sync.Once
	var stopSendNowWorkers func()
	t.Cleanup(func() {
		releaseFirstPrompt.Do(func() { close(allowFirstPrompt) })
		releaseSecondPrompt.Do(func() { close(allowSecondPrompt) })
		if stopSendNowWorkers != nil {
			stopSendNowWorkers()
		}
	})
	var promptCount atomic.Int32
	baseAgentMgr := &mockAgentManager{
		isAgentRunning:         true,
		repoForExecutionLookup: repo,
		promptAgentFunc: func(context.Context, string, string, []v1.MessageAttachment, bool) (*executor.PromptResult, error) {
			n := promptCount.Add(1)
			if n == 1 {
				close(firstPromptEntered)
				<-allowFirstPrompt
				return &executor.PromptResult{}, nil
			}
			markSecondPrompt.Do(func() { close(secondPromptEntered) })
			<-allowSecondPrompt
			return &executor.PromptResult{}, nil
		},
	}
	agentMgr := &callbackAfterPromptEntryAgentManager{
		mockAgentManager: baseAgentMgr,
		promptEntries:    []<-chan struct{}{firstPromptEntered, secondPromptEntered},
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	svc.messageQueue.SetAutoMergeEnabled(false)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
	svc.messageCreator = &mockMessageCreator{}
	stopSendNowWorkers = svc.stopSendNowWorkers

	if _, err := svc.messageQueue.QueueMessageWithMetadata(
		ctx, "session-1", "task-1", "first send now", "", messagequeue.QueuedByUser, false, nil, nil,
	); err != nil {
		t.Fatalf("queue first message: %v", err)
	}
	if _, err := svc.SendQueuedNow(ctx, "session-1", QueueSendNowScopeAll, ""); err != nil {
		t.Fatalf("first send now: %v", err)
	}
	select {
	case <-firstPromptEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for first replacement prompt")
	}

	if _, err := svc.messageQueue.QueueMessageWithMetadata(
		ctx, "session-1", "task-1", "second send now", "", messagequeue.QueuedByUser, false, nil, nil,
	); err != nil {
		t.Fatalf("queue second message: %v", err)
	}
	if _, err := svc.SendQueuedNow(ctx, "session-1", QueueSendNowScopeAll, ""); err != nil {
		t.Fatalf("later send now: %v", err)
	}
	if got := agentMgr.cancelAgentCalls.Load(); got == 0 {
		t.Fatal("later send now did not cancel the live replacement turn")
	}

	releaseFirstPrompt.Do(func() { close(allowFirstPrompt) })
	select {
	case <-secondPromptEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for later replacement prompt")
	}
	releaseSecondPrompt.Do(func() { close(allowSecondPrompt) })
}

func TestSendQueuedNowConflictsBeforeReplacementClaimsPrompt(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-1", "session-1", "step-1")
	seedExecutorRunning(t, repo, "session-1", "task-1", "exec-1")
	session, err := repo.GetTaskSession(ctx, "session-1")
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	session.State = models.TaskSessionStateWaitingForInput
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("set session waiting: %v", err)
	}

	preClaimEntered := make(chan struct{})
	releasePreClaim := make(chan struct{})
	var releasePreClaimOnce sync.Once
	var executionLookupCalls atomic.Int32
	promptDone := make(chan struct{})
	agentMgr := &mockAgentManager{
		isAgentRunning:         true,
		repoForExecutionLookup: repo,
		promptDone:             promptDone,
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
			if executionLookupCalls.Add(1) == 1 {
				close(preClaimEntered)
				<-releasePreClaim
			}
			return "exec-1", nil
		},
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	svc.messageQueue.SetAutoMergeEnabled(false)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
	svc.messageCreator = &mockMessageCreator{}
	t.Cleanup(func() {
		releasePreClaimOnce.Do(func() { close(releasePreClaim) })
		svc.stopSendNowWorkers()
	})

	if _, err := svc.messageQueue.QueueMessageWithMetadata(
		ctx, "session-1", "task-1", "first send now", "", messagequeue.QueuedByUser, false, nil, nil,
	); err != nil {
		t.Fatalf("queue first message: %v", err)
	}
	if _, err := svc.SendQueuedNow(ctx, "session-1", QueueSendNowScopeAll, ""); err != nil {
		t.Fatalf("first send now: %v", err)
	}
	select {
	case <-preClaimEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for replacement prompt claim barrier")
	}

	if _, err := svc.messageQueue.QueueMessageWithMetadata(
		ctx, "session-1", "task-1", "second send now", "", messagequeue.QueuedByUser, false, nil, nil,
	); err != nil {
		t.Fatalf("queue second message: %v", err)
	}
	if _, err := svc.SendQueuedNow(ctx, "session-1", QueueSendNowScopeAll, ""); !errors.Is(err, ErrSendNowConflict) {
		t.Fatalf("send now while replacement is pre-claim error = %v, want %v", err, ErrSendNowConflict)
	}

	releasePreClaimOnce.Do(func() { close(releasePreClaim) })
	select {
	case <-promptDone:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for first replacement prompt")
	}
}

func TestStreamCompleteSettlesCurrentSendNowSuccessor(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task1", "session1", "step1")
	agentMgr := &mockAgentManager{currentPromptExecutionID: "exec-1"}
	agentMgr.currentPromptGeneration.Store(2)
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	svc.turnService = &repoTurnService{repo: repo}
	reservation := svc.markQueuedDispatchInFlight("session1", "dispatch-1")
	if tracked, err := svc.claimQueuedDispatchForExecution("session1", "dispatch-1", reservation); err != nil || !tracked {
		t.Fatalf("claim accepted dispatch: tracked=%v err=%v", tracked, err)
	}
	successor, err := svc.turnService.StartTurn(ctx, "session1")
	if err != nil {
		t.Fatalf("start successor turn: %v", err)
	}
	reservation.bindSuccessorTurn(successor.ID)

	svc.handleAgentStreamEvent(ctx, &lifecycle.AgentStreamEventPayload{
		TaskID:      "task1",
		SessionID:   "session1",
		ExecutionID: "exec-1",
		Data: &lifecycle.AgentStreamEventData{
			Type:             agentEventComplete,
			PromptGeneration: 2,
		},
	})

	active, err := svc.turnService.GetActiveTurn(ctx, "session1")
	if err != nil {
		t.Fatalf("get active successor turn: %v", err)
	}
	if active != nil {
		t.Fatalf("current successor complete left turn %q active", active.ID)
	}
	if svc.acceptedDispatchInFlight("session1") {
		t.Fatal("current successor complete left accepted dispatch marker active")
	}
}

// @covers AC-UI-MESSAGE-QUEUE-SEND-NOW-001.10
func TestStreamCompletePreservesLiveFIFOSuccessorForStalePromptGeneration(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task1", "session1", "step1")
	agentMgr := &mockAgentManager{currentPromptExecutionID: "exec-1"}
	agentMgr.currentPromptGeneration.Store(2)
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	svc.turnService = &repoTurnService{repo: repo}
	reservation := svc.markQueuedDispatchInFlight("session1", "dispatch-1")
	if tracked, err := svc.claimQueuedDispatchForExecution("session1", "dispatch-1", reservation); err != nil || !tracked {
		t.Fatalf("claim accepted dispatch: tracked=%v err=%v", tracked, err)
	}
	svc.markAcceptedDispatchLive("session1", reservation)
	successor, err := svc.turnService.StartTurn(ctx, "session1")
	if err != nil {
		t.Fatalf("start successor turn: %v", err)
	}
	reservation.bindSuccessorTurn(successor.ID)

	svc.handleAgentStreamEvent(ctx, &lifecycle.AgentStreamEventPayload{
		TaskID:      "task1",
		SessionID:   "session1",
		ExecutionID: "exec-1",
		Data: &lifecycle.AgentStreamEventData{
			Type:             agentEventComplete,
			PromptGeneration: 1,
		},
	})

	active, err := svc.turnService.GetActiveTurn(ctx, "session1")
	if err != nil {
		t.Fatalf("get active successor turn: %v", err)
	}
	if active == nil || active.ID != successor.ID {
		t.Fatalf("stale FIFO predecessor complete changed active turn to %#v, want %s", active, successor.ID)
	}
	if !svc.acceptedDispatchInFlight("session1") {
		t.Fatal("stale FIFO predecessor complete cleared live successor dispatch")
	}
}

func TestCompleteTurnsExceptReportsIterationExhaustion(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task1", "session1", "step1")
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	svc.turnService = &repoTurnService{repo: repo}
	keep, err := svc.turnService.StartTurn(ctx, "session1")
	if err != nil {
		t.Fatalf("start keep turn: %v", err)
	}
	for i := 0; i < 17; i++ {
		if _, err := svc.turnService.StartTurn(ctx, "session1"); err != nil {
			t.Fatalf("start predecessor turn %d: %v", i, err)
		}
	}

	if err := svc.completeTurnsExcept(ctx, "session1", keep.ID); err == nil {
		t.Fatal("completeTurnsExcept returned nil after hitting its iteration limit")
	}
	active, err := svc.turnService.GetActiveTurn(ctx, "session1")
	if err != nil {
		t.Fatalf("get active turn after exhaustion: %v", err)
	}
	if active == nil || active.ID == keep.ID {
		t.Fatalf("iteration exhaustion incorrectly reported successor as settled: %#v", active)
	}
}
