package orchestrator

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/lifecycle"
	"github.com/kdlbs/kandev/apps/backend/internal/github"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/messagequeue"
	"github.com/kdlbs/kandev/apps/backend/internal/sysprompt"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	wfmodels "github.com/kdlbs/kandev/apps/backend/internal/workflow/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

type sessionIdentityTransitionHookRepository struct {
	repoStore
	afterTransition func()
}

func (r *sessionIdentityTransitionHookRepository) UpdateTaskSessionStateIfCurrentIdentity(
	ctx context.Context,
	taskID, sessionID, incarnationID string,
	expected, state models.TaskSessionState,
	errorMessage string,
) (bool, time.Time, error) {
	changed, updatedAt, err := r.repoStore.UpdateTaskSessionStateIfCurrentIdentity(
		ctx, taskID, sessionID, incarnationID, expected, state, errorMessage,
	)
	if err == nil && changed && r.afterTransition != nil {
		r.afterTransition()
	}
	return changed, updatedAt, err
}

func TestExecuteQueuedMessage_RequeuesWhenResetInProgress(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")
	seedExecutorRunning(t, repo, "s1", "t1", "exec-1")

	session, err := repo.GetTaskSession(ctx, "s1")
	if err != nil {
		t.Fatalf("failed to get session: %v", err)
	}
	session.State = models.TaskSessionStateWaitingForInput
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("failed to update session: %v", err)
	}

	taskRepo := newMockTaskRepo()
	agentMgr := &mockAgentManager{isAgentRunning: true, promptErr: ErrSessionResetInProgress}
	svc := createTestServiceWithAgent(repo, newQueueTestStepGetter("step1"), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	queuedMsg := &messagequeue.QueuedMessage{
		ID:        "q1",
		SessionID: "s1",
		TaskID:    "t1",
		Content:   "hello",
		QueuedBy:  "test",
	}

	svc.executeQueuedMessage("s1", queuedMsg)

	status := svc.messageQueue.GetStatus(ctx, "s1")
	if status.Count != 1 {
		t.Fatalf("expected queued message to be requeued when reset is in progress, count=%d", status.Count)
	}
	if status.Entries[0].Content != "hello" {
		t.Fatalf("expected queued content to be preserved, got %q", status.Entries[0].Content)
	}
}

func TestExecuteQueuedMessage_DoesNotPublishVisibleEffectsForReplacedIdentity(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t-replaced", "s-replaced", "step-replaced")
	seedExecutorRunning(t, repo, "s-replaced", "t-replaced", "exec-replaced")
	session, err := repo.GetTaskSession(ctx, "s-replaced")
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	session.State = models.TaskSessionStateWaitingForInput
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("set waiting session: %v", err)
	}
	agentMgr := &mockAgentManager{isAgentRunning: true, repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, newQueueTestStepGetter("step1"), newMockTaskRepo(), agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
	messages := &mockMessageCreator{}
	svc.messageCreator = messages
	svc.repo = &sessionIdentityTransitionHookRepository{
		repoStore: repo,
		afterTransition: func() {
			if _, updateErr := repo.DB().Exec(
				`UPDATE task_sessions
				    SET queue_incarnation_id = ?, state = ?
				  WHERE id = ?`,
				"replacement-incarnation",
				models.TaskSessionStateWaitingForInput,
				"s-replaced",
			); updateErr != nil {
				t.Fatalf("replace session identity: %v", updateErr)
			}
		},
	}
	identity, err := svc.messageQueue.ResolveSessionIdentity(ctx, "t-replaced", "s-replaced")
	if err != nil {
		t.Fatalf("resolve queue identity: %v", err)
	}
	queued := &messagequeue.QueuedMessage{
		ID: "replaced-dispatch", SessionID: "s-replaced", TaskID: "t-replaced", Content: "stale prompt",
	}
	lock, release := svc.acquireCancelInFlightGuard(identity.SessionID)
	lock.Lock()
	reservation := svc.markQueuedDispatchInFlightWithIdentityLocked(context.Background(), identity, queued.ID, nil)
	lock.Unlock()
	release()

	svc.executeQueuedMessageWithReservation(identity.SessionID, queued, reservation)

	if len(messages.userMessages) != 0 {
		t.Fatalf("replacement received %d stale visible messages, want 0", len(messages.userMessages))
	}
}

func TestExecuteQueuedMessage_RequeuesCancelReleaseFailure(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")

	session, err := repo.GetTaskSession(ctx, "s1")
	if err != nil {
		t.Fatalf("failed to get session: %v", err)
	}
	session.State = models.TaskSessionStateWaitingForInput
	session.AgentExecutionID = "exec-1"
	seedExecutorRunning(t, repo, session.ID, session.TaskID, "exec-1")
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("failed to update session: %v", err)
	}

	taskRepo := newMockTaskRepo()
	agentMgr := &mockAgentManager{
		isAgentRunning: true,
		promptErr:      fmt.Errorf("failed to trigger prompt: prompt abandoned after cancel: %w", lifecycle.ErrCancelEscalated),
	}
	svc := createTestServiceWithAgent(repo, newQueueTestStepGetter("step1"), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	queuedMsg := &messagequeue.QueuedMessage{
		ID:        "q-cancel",
		SessionID: "s1",
		TaskID:    "t1",
		Content:   "hello after cancel",
		QueuedBy:  "test",
	}

	svc.markQueuedDispatchInFlight("s1", queuedMsg.ID)
	svc.executeQueuedMessage("s1", queuedMsg)

	status := svc.messageQueue.GetStatus(ctx, "s1")
	if status.Count != 1 {
		t.Fatalf("expected queued message to be requeued after cancel-release failure, count=%d", status.Count)
	}
	if status.Entries[0].Content != "hello after cancel" {
		t.Fatalf("expected queued content to be preserved, got %q", status.Entries[0].Content)
	}
}

// TestExecuteQueuedMessage_SkipsUserMessageWhenAlreadyRecorded pins the
// duplicate-prompt fix: when a queued workflow auto-start carries
// metadata[user_message_recorded]=true (set by autoStartStepPrompt's
// post-recordAutoStartMessage retry branches), executeQueuedMessage must NOT
// call CreateUserMessage. Without this guard, the boot_ready drain produces
// the second identical "Merge"-step user row observed on the ACP-removal task.
func TestExecuteQueuedMessage_SkipsUserMessageWhenAlreadyRecorded(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")

	session, err := repo.GetTaskSession(ctx, "s1")
	if err != nil {
		t.Fatalf("failed to get session: %v", err)
	}
	session.State = models.TaskSessionStateWaitingForInput
	session.AgentExecutionID = "exec-1"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("failed to update session: %v", err)
	}

	taskRepo := newMockTaskRepo()
	agentMgr := &mockAgentManager{isAgentRunning: true, repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, newQueueTestStepGetter("step1"), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
	seedExecutorRunning(t, repo, "s1", "t1", "exec-1")

	mc := &mockMessageCreator{}
	svc.messageCreator = mc

	queuedMsg := &messagequeue.QueuedMessage{
		ID:        "q1",
		SessionID: "s1",
		TaskID:    "t1",
		Content:   "merge it",
		QueuedBy:  messagequeue.QueuedByWorkflow,
		Metadata: map[string]interface{}{
			"workflow_step_name":       "Merge",
			metaKeyUserMessageRecorded: true,
		},
	}

	svc.markQueuedDispatchInFlight("s1", queuedMsg.ID)
	svc.executeQueuedMessage("s1", queuedMsg)

	if len(mc.userMessages) != 0 {
		t.Fatalf("expected 0 user messages (already recorded before queueing), got %d", len(mc.userMessages))
	}
	if len(agentMgr.capturedPrompts) != 1 {
		t.Fatalf("expected the prompt to still reach PromptAgent, captured=%d", len(agentMgr.capturedPrompts))
	}
}

// TestExecuteQueuedMessage_SkipsOnTurnStartWhenAlreadyProcessed pins the
// double-fire fix: wsAddMessage's queuePromptIfRuntimeUnavailable path queues
// a prompt after ProcessOnTurnStart already ran synchronously for it, so the
// queued-dispatch path must not fire on_turn_start a second time. Without the
// MetaKeyTurnStartAlreadyProcessed guard, this drain would move the task's
// step twice for one prompt.
func TestExecuteQueuedMessage_SkipsOnTurnStartWhenAlreadyProcessed(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")

	session, err := repo.GetTaskSession(ctx, "s1")
	if err != nil {
		t.Fatalf("failed to get session: %v", err)
	}
	session.State = models.TaskSessionStateWaitingForInput
	session.AgentExecutionID = "exec-1"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("failed to update session: %v", err)
	}

	stepGetter := newQueueTestStepGetter("step1")
	stepGetter.steps["step1"] = &wfmodels.WorkflowStep{
		ID: "step1", WorkflowID: "wf1", Name: "Step 1", Position: 0,
		Events: wfmodels.StepEvents{
			OnTurnStart: []wfmodels.OnTurnStartAction{
				{Type: wfmodels.OnTurnStartMoveToNext},
			},
		},
	}
	stepGetter.steps["step2"] = &wfmodels.WorkflowStep{
		ID: "step2", WorkflowID: "wf1", Name: "Step 2", Position: 1,
		Events: wfmodels.StepEvents{},
	}

	taskRepo := newMockTaskRepo()
	agentMgr := &mockAgentManager{isAgentRunning: true, repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, stepGetter, taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
	seedExecutorRunning(t, repo, "s1", "t1", "exec-1")

	queuedMsg := &messagequeue.QueuedMessage{
		ID:        "q1",
		SessionID: "s1",
		TaskID:    "t1",
		Content:   "hello",
		QueuedBy:  "test",
		Metadata: map[string]interface{}{
			MetaKeyTurnStartAlreadyProcessed: true,
		},
	}

	svc.markQueuedDispatchInFlight("s1", queuedMsg.ID)
	svc.executeQueuedMessage("s1", queuedMsg)

	task, err := repo.GetTask(ctx, "t1")
	if err != nil {
		t.Fatalf("failed to get task: %v", err)
	}
	if task.WorkflowStepID != "step1" {
		t.Fatalf("on_turn_start fired a second time: task moved to %q, want it to stay on step1", task.WorkflowStepID)
	}
	if len(agentMgr.capturedPrompts) != 1 {
		t.Fatalf("expected the prompt to still reach PromptAgent, captured=%d", len(agentMgr.capturedPrompts))
	}
}

func TestExecuteQueuedMessage_RecordsCIAutomationPromptOnDrain(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")

	session, err := repo.GetTaskSession(ctx, "s1")
	if err != nil {
		t.Fatalf("failed to get session: %v", err)
	}
	session.State = models.TaskSessionStateWaitingForInput
	session.AgentExecutionID = "exec-1"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("failed to update session: %v", err)
	}

	taskRepo := newMockTaskRepo()
	agentMgr := &mockAgentManager{isAgentRunning: true, repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, newQueueTestStepGetter("step1"), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
	seedExecutorRunning(t, repo, "s1", "t1", "exec-1")

	mc := &mockMessageCreator{}
	svc.messageCreator = mc

	queuedMsg := &messagequeue.QueuedMessage{
		ID:        "q1",
		SessionID: "s1",
		TaskID:    "t1",
		Content: ciAutomationChatPrompt(ciAutomationRenderPrompt(
			"Fix the PR\n\n{{pr.feedback}}",
			&github.TaskPR{Owner: "acme", Repo: "widget", PRNumber: 42},
			ciAutomationCheckpoint{
				FailedChecks: []ciAutomationCheckSnapshot{{Name: "unit", Conclusion: "failure"}},
			},
		)),
		QueuedBy: messagequeue.QueuedByWorkflow,
		Metadata: map[string]interface{}{
			"origin":     ciAutomationOrigin,
			"auto_start": true,
		},
	}

	svc.markQueuedDispatchInFlight("s1", queuedMsg.ID)
	svc.executeQueuedMessage("s1", queuedMsg)

	if len(mc.userMessages) != 1 {
		t.Fatalf("expected CI automation user message to be recorded on drain, got %d", len(mc.userMessages))
	}
	chatMessage := mc.userMessages[0]
	visible := sysprompt.StripSystemContent(chatMessage.content)
	if !strings.Contains(visible, "@ci-auto-fix") || !strings.Contains(visible, "PR: acme/widget#42") || !strings.Contains(visible, "unit: failure") {
		t.Fatalf("expected visible chat prompt to include @ci-auto-fix and PR snapshot, got %q", visible)
	}
	if strings.Contains(visible, "Fix the PR") {
		t.Fatalf("expected shared CI prompt to stay hidden, got %q", visible)
	}
	if !strings.Contains(chatMessage.content, "<kandev-system>") || !strings.Contains(chatMessage.content, "Fix the PR") || !strings.Contains(chatMessage.content, "unit") {
		t.Fatalf("expected raw chat message to preserve hidden CI prompt, got %q", chatMessage.content)
	}
	if chatMessage.metadata["origin"] != ciAutomationOrigin || chatMessage.metadata["auto_start"] != true {
		t.Fatalf("expected CI automation metadata, got %+v", chatMessage.metadata)
	}
	if len(agentMgr.capturedPrompts) != 1 {
		t.Fatalf("expected the prompt to reach PromptAgent, captured=%d", len(agentMgr.capturedPrompts))
	}
}

func TestExecuteQueuedMessage_StoresAttachmentsInUserMessageMetadata(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")
	seedExecutorRunning(t, repo, "s1", "t1", "exec-1")

	session, err := repo.GetTaskSession(ctx, "s1")
	if err != nil {
		t.Fatalf("failed to get session: %v", err)
	}
	session.State = models.TaskSessionStateWaitingForInput
	session.AgentExecutionID = "exec-1"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("failed to update session: %v", err)
	}

	taskRepo := newMockTaskRepo()
	agentMgr := &mockAgentManager{isAgentRunning: true}
	svc := createTestServiceWithAgent(repo, newQueueTestStepGetter("step1"), taskRepo, agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))

	mc := &mockMessageCreator{}
	svc.messageCreator = mc

	queuedAtts := []messagequeue.MessageAttachment{
		{Type: "image", Data: "base64payload", MimeType: "image/png"},
	}
	queuedMsg := &messagequeue.QueuedMessage{
		ID:          "q1",
		SessionID:   "s1",
		TaskID:      "t1",
		Content:     "look at this screenshot",
		Attachments: queuedAtts,
		QueuedBy:    "test",
	}

	svc.executeQueuedMessage("s1", queuedMsg)

	if len(mc.userMessages) != 1 {
		t.Fatalf("expected 1 user message recorded, got %d", len(mc.userMessages))
	}
	meta := mc.userMessages[0].metadata
	if meta == nil {
		t.Fatalf("expected metadata on user message, got nil")
	}
	raw, ok := meta["attachments"]
	if !ok {
		t.Fatalf("expected metadata to contain 'attachments' key, got %v", meta)
	}
	got, ok := raw.([]v1.MessageAttachment)
	if !ok {
		t.Fatalf("expected attachments to be []v1.MessageAttachment, got %T", raw)
	}
	want := []v1.MessageAttachment{
		{Type: "image", Data: "base64payload", MimeType: "image/png"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("attachments mismatch\n got: %+v\nwant: %+v", got, want)
	}
}

func TestRecordQueuedUserMessagePreservesOrdinaryAdmissionProvenance(t *testing.T) {
	ctx := context.Background()
	svc := createTestService(setupTestRepo(t), newQueueTestStepGetter("step1"), newMockTaskRepo())
	messages := &mockMessageCreator{}
	svc.messageCreator = messages
	queued := &messagequeue.QueuedMessage{
		ID: "ordinary-queue-row", SessionID: "s1", TaskID: "t1", Content: "queued prompt",
		QueuedBy: messagequeue.QueuedByUser,
		Metadata: map[string]interface{}{
			messagequeue.MetadataQueueAdmissionIDs: []string{"client-first", "client-second"},
		},
	}

	if err := svc.recordQueuedUserMessage(ctx, queued, nil); err != nil {
		t.Fatalf("record ordinary transcript: %v", err)
	}
	if len(messages.userMessages) != 1 {
		t.Fatalf("recorded messages = %d, want 1", len(messages.userMessages))
	}
	ids, ok := messages.userMessages[0].metadata[messagequeue.MetadataQueueAdmissionIDs].([]string)
	if !ok || !reflect.DeepEqual(ids, []string{"client-first", "client-second"}) {
		t.Fatalf("ordinary admission provenance = %v, valid=%v", ids, ok)
	}
}

func TestExecuteQueuedMessageTransientRetryDoesNotDuplicateRecordedUserMessage(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")
	seedExecutorRunning(t, repo, "s1", "t1", "exec-1")
	session, err := repo.GetTaskSession(ctx, "s1")
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	session.State = models.TaskSessionStateWaitingForInput
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("set waiting session: %v", err)
	}
	agentMgr := &mockAgentManager{
		isAgentRunning:         true,
		promptErr:              fmt.Errorf("agent stream disconnected while prompting"),
		repoForExecutionLookup: repo,
	}
	svc := createTestServiceWithAgent(repo, newQueueTestStepGetter("step1"), newMockTaskRepo(), agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
	mc := &mockMessageCreator{}
	svc.messageCreator = mc
	queued := &messagequeue.QueuedMessage{
		ID: "q1", SessionID: "s1", TaskID: "t1", Content: "lifecycle prompt",
		QueuedBy: messagequeue.QueuedByWorkflow,
		Metadata: map[string]interface{}{messagequeue.MetadataCoalesceKey: "github-pr:repo:1:merged"},
	}

	svc.markQueuedDispatchInFlight("s1", queued.ID)
	svc.executeQueuedMessage("s1", queued)
	if len(mc.userMessages) != 1 || queued.Metadata[metaKeyUserMessageRecorded] != true {
		t.Fatalf("first transient attempt should record exactly one chat message: %+v", queued.Metadata)
	}
	retry, ok := svc.messageQueue.TakeQueued(ctx, "s1")
	if !ok {
		t.Fatal("expected transient failure to requeue lifecycle prompt")
	}
	agentMgr.promptErr = nil
	svc.markQueuedDispatchInFlight("s1", retry.ID)
	svc.executeQueuedMessage("s1", retry)
	if len(mc.userMessages) != 1 {
		t.Fatalf("retry created duplicate user messages: %d", len(mc.userMessages))
	}
}
