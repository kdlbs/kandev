package orchestrator

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/apps/backend/internal/events"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/messagequeue"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/plancomments"
	wfmodels "github.com/kdlbs/kandev/apps/backend/internal/workflow/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	queuedSwitchPrompt      = "follow-up after the previous turn"
	queuedSwitchPlanComment = "plan feedback after the previous turn"
	queuedSwitchDestExecID  = "execution-b"
	queuedSwitchSourceExeID = "execution-a"
)

type queuedTurnStartSwitchFixture struct {
	*profileSwitchFixture
	messages    *mockMessageCreator
	attachments *workflowAttachmentTransferStub
}

// newQueuedTurnStartSwitchFixture builds a waiting profile-a session whose
// step moves to a profile-b step on turn start. The profile-b replacement is
// created by the switch; its runtime record appears when it is attached, as
// the lifecycle manager does in production.
func newQueuedTurnStartSwitchFixture(t *testing.T, mode queuedTurnStartSwitchMode) *queuedTurnStartSwitchFixture {
	t.Helper()
	ctx := context.Background()
	fixture := newProfileSwitchFixture(
		t,
		models.WorkflowProfileSessionStartPolicyReuse,
		models.WorkflowProfileSessionEndPolicyPark,
	)
	source, err := fixture.repo.GetTaskSession(ctx, fixture.current.ID)
	require.NoError(t, err)
	source.State = models.TaskSessionStateWaitingForInput
	require.NoError(t, fixture.repo.UpdateTaskSession(ctx, source))

	fixture.stepGetter.steps["step-a"] = &wfmodels.WorkflowStep{
		ID: "step-a", WorkflowID: "wf1", Name: "Implement", Position: 0,
		AgentProfileID:            "profile-a",
		ProfileSessionStartPolicy: fixture.startPolicy,
		ProfileSessionEndPolicy:   fixture.endPolicy,
		Events: wfmodels.StepEvents{
			OnTurnStart: []wfmodels.OnTurnStartAction{{Type: wfmodels.OnTurnStartMoveToNext}},
		},
	}
	fixture.stepGetter.steps["step-b"] = &wfmodels.WorkflowStep{
		ID: "step-b", WorkflowID: "wf1", Name: "Review", Position: 1,
		AgentProfileID:            "profile-b",
		ProfileSessionStartPolicy: fixture.startPolicy,
		ProfileSessionEndPolicy:   fixture.endPolicy,
	}
	if mode.engine {
		fixture.svc.SetWorkflowStepGetter(fixture.stepGetter)
	} else {
		fixture.svc.workflowEngine = nil
	}
	if mode.sqliteQueue {
		// Production queue: ordinary dequeues keep a durable dispatch claim
		// and reserved deliveries block transfers until they are released.
		// It shares the task database, as in production.
		db := sqlx.NewDb(fixture.repo.DB(), "sqlite3")
		queueRepo, err := messagequeue.NewSQLiteRepository(db, db)
		require.NoError(t, err)
		fixture.svc.messageQueue = messagequeue.NewService(queueRepo, messagequeue.DefaultMaxPerSession, testLogger())
	}
	fixture.agentMgr.isAgentRunning = true
	fixture.agentMgr.launchAgentFunc = func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
		seedExecutorRunning(t, fixture.repo, req.SessionID, req.TaskID, queuedSwitchDestExecID)
		return &executor.LaunchAgentResponse{AgentExecutionID: queuedSwitchDestExecID}, nil
	}
	messages := &mockMessageCreator{}
	fixture.svc.messageCreator = messages
	attachments := &workflowAttachmentTransferStub{}
	fixture.svc.SetSessionAttachmentTransferer(attachments)
	return &queuedTurnStartSwitchFixture{
		profileSwitchFixture: fixture,
		messages:             messages,
		attachments:          attachments,
	}
}

type queuedTurnStartSwitchMode struct {
	engine      bool
	sqliteQueue bool
}

func forEachWorkflowMode(
	t *testing.T,
	queueRepositories []bool,
	run func(t *testing.T, mode queuedTurnStartSwitchMode),
) {
	t.Helper()
	for _, engine := range []bool{false, true} {
		for _, sqliteQueue := range queueRepositories {
			name := "legacy"
			if engine {
				name = "engine"
			}
			if sqliteQueue {
				name += "/sqlite-queue"
			} else {
				name += "/memory-queue"
			}
			mode := queuedTurnStartSwitchMode{engine: engine, sqliteQueue: sqliteQueue}
			t.Run(name, func(t *testing.T) { run(t, mode) })
		}
	}
}

func (f *queuedTurnStartSwitchFixture) promptsContaining(content string) []promptCall {
	f.agentMgr.mu.Lock()
	defer f.agentMgr.mu.Unlock()
	var calls []promptCall
	for _, call := range f.agentMgr.capturedPromptCalls {
		if strings.Contains(call.Prompt, content) {
			calls = append(calls, call)
		}
	}
	return calls
}

func (f *queuedTurnStartSwitchFixture) userMessagesContaining(content string) []mockUserMessage {
	f.messages.mu.Lock()
	defer f.messages.mu.Unlock()
	var recorded []mockUserMessage
	for _, message := range f.messages.userMessages {
		if strings.Contains(message.content, content) {
			recorded = append(recorded, message)
		}
	}
	return recorded
}

func (f *queuedTurnStartSwitchFixture) primarySession(t *testing.T) *models.TaskSession {
	t.Helper()
	sessions, err := f.repo.ListTaskSessions(context.Background(), "t1")
	require.NoError(t, err)
	var primary *models.TaskSession
	for _, session := range sessions {
		if session.IsPrimary {
			require.Nil(t, primary, "task has more than one primary session")
			primary = session
		}
	}
	require.NotNil(t, primary, "task has no primary session")
	return primary
}

func (f *queuedTurnStartSwitchFixture) queueCount(sessionID string) int {
	return f.svc.messageQueue.GetStatus(context.Background(), sessionID).Count
}

func (f *queuedTurnStartSwitchFixture) reserveHead(t *testing.T, sessionID string) (
	messagequeue.QueueSessionIdentity,
	*messagequeue.QueuedMessage,
) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, f.svc.messageQueue.SetAutoRun(ctx, sessionID, true))
	identity, err := f.svc.messageQueue.ResolveSessionIdentity(ctx, "t1", sessionID)
	require.NoError(t, err)
	queued, ok, _, err := f.svc.messageQueue.ReserveQueuedWithAutoRunForSession(ctx, identity)
	require.NoError(t, err)
	require.True(t, ok, "the queued message must be reserved")
	return identity, queued
}

// waitForDelivery waits until the queued content reached an agent and no
// dispatch is still in flight for the task's sessions.
func (f *queuedTurnStartSwitchFixture) waitForDelivery(t *testing.T, content, sourceID string) {
	t.Helper()
	require.Eventually(t, func() bool {
		if len(f.promptsContaining(content)) == 0 || f.svc.isQueuedDispatchInFlight(sourceID) {
			return false
		}
		sessions, err := f.repo.ListTaskSessions(context.Background(), "t1")
		if err != nil {
			return false
		}
		for _, session := range sessions {
			if f.svc.isQueuedDispatchInFlight(session.ID) {
				return false
			}
		}
		return true
	}, 5*time.Second, 10*time.Millisecond,
		"queued message was never prompted after on_turn_start switched the task's profile session")
}

func (f *queuedTurnStartSwitchFixture) requireDeliveredOnceToDestination(t *testing.T, content, sourceID string) *models.TaskSession {
	t.Helper()
	ctx := context.Background()
	task, err := f.repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	require.Equal(t, "step-b", task.WorkflowStepID)
	destination := f.primarySession(t)
	require.NotEqual(t, sourceID, destination.ID, "the profile-b session must be primary after the switch")
	require.Equal(t, "profile-b", destination.AgentProfileID)

	prompts := f.promptsContaining(content)
	require.Len(t, prompts, 1, "the queued message must be prompted exactly once")
	require.Equal(t, queuedSwitchDestExecID, prompts[0].ExecutionID,
		"the queued message must be prompted to the destination profile session")
	recorded := f.userMessagesContaining(content)
	require.Len(t, recorded, 1, "the queued message must be recorded exactly once")
	require.Equal(t, destination.ID, recorded[0].sessionID,
		"the queued message must be recorded on the destination profile session")
	require.Zero(t, f.queueCount(sourceID), "nothing may remain queued on the parked source")
	require.Zero(t, f.queueCount(destination.ID), "the delivered message must leave the destination queue")

	parked, err := f.repo.GetTaskSession(ctx, sourceID)
	require.NoError(t, err)
	require.False(t, parked.IsPrimary, "the source profile session must be parked behind the destination session")
	return destination
}

// TestQueuedTurnStartProfileSwitchDeliversOnceToDestination drains a queued
// prompt whose on_turn_start moves the task to a step owned by another agent
// profile. The prompt claim holds the source session's dispatch guard while
// on_turn_start runs, so profile retirement reuses that ownership. The
// message, with its attachment, must then reach the destination profile
// session exactly once instead of being dropped between the two queues.
func TestQueuedTurnStartProfileSwitchDeliversOnceToDestination(t *testing.T) {
	forEachWorkflowMode(t, []bool{false, true}, func(t *testing.T, mode queuedTurnStartSwitchMode) {
		ctx := context.Background()
		fixture := newQueuedTurnStartSwitchFixture(t, mode)
		sourceID := fixture.current.ID
		_, err := fixture.svc.messageQueue.QueueMessageWithMetadata(
			ctx, sourceID, "t1", queuedSwitchPrompt, "",
			messagequeue.QueuedByUser, false,
			[]messagequeue.MessageAttachment{{AttachmentID: "attachment-1", Name: "notes.txt", MimeType: "text/plain"}},
			nil,
		)
		require.NoError(t, err)

		require.True(t, fixture.svc.drainQueuedMessageForPromptableSession(ctx, sourceID),
			"the waiting source session must accept the queued prompt")
		fixture.waitForDelivery(t, queuedSwitchPrompt, sourceID)
		destination := fixture.requireDeliveredOnceToDestination(t, queuedSwitchPrompt, sourceID)

		var transferred bool
		for _, call := range fixture.attachments.calls {
			if call.oldSessionID == sourceID && call.newSessionID == destination.ID {
				transferred = true
			}
		}
		require.True(t, transferred, "the queued attachment must move with the message to the destination session")
	})
}

// TestQueuedTurnStartProfileSwitchFailureKeepsMessageQueuedOnSource makes the
// destination promotion fail. The switch rolls back, so the claimed message
// must stay queued on its original session instead of being prompted to the
// old profile or dropped.
func TestQueuedTurnStartProfileSwitchFailureKeepsMessageQueuedOnSource(t *testing.T) {
	forEachWorkflowMode(t, []bool{false, true}, func(t *testing.T, mode queuedTurnStartSwitchMode) {
		ctx := context.Background()
		fixture := newQueuedTurnStartSwitchFixture(t, mode)
		fixture.svc.repo = failProfileSwitchPromotionRepo{
			repoStore: fixture.repo,
			err:       errors.New("promotion unavailable"),
		}
		sourceID := fixture.current.ID
		queued, err := fixture.svc.messageQueue.QueueMessageWithMetadata(
			ctx, sourceID, "t1", queuedSwitchPrompt, "",
			messagequeue.QueuedByUser, false, nil, nil,
		)
		require.NoError(t, err)

		require.True(t, fixture.svc.drainQueuedMessageForPromptableSession(ctx, sourceID))
		require.Eventually(t, func() bool {
			return !fixture.svc.isQueuedDispatchInFlight(sourceID) && fixture.queueCount(sourceID) == 1
		}, 5*time.Second, 10*time.Millisecond, "the failed switch must restore the source queue entry")

		require.Empty(t, fixture.promptsContaining(queuedSwitchPrompt),
			"a failed profile switch must not prompt the queued message")
		require.Empty(t, fixture.userMessagesContaining(queuedSwitchPrompt),
			"a failed profile switch must not record the queued message")
		status := fixture.svc.messageQueue.GetStatus(ctx, sourceID)
		require.Equal(t, 1, status.Count, "the message must stay queued on its original session")
		require.Equal(t, queued.ID, status.Entries[0].ID)
		require.Equal(t, queuedSwitchPrompt, status.Entries[0].Content)
		require.Equal(t, sourceID, fixture.primarySession(t).ID, "the source session must stay primary")
	})
}

// TestQueuedPlanCommentTurnStartProfileSwitchDeliversToDestination covers the
// durable plan-comment delivery. Its transcript is written only after
// on_turn_start settles the owning session, so the comment is recorded on and
// prompted to the destination profile session once.
func TestQueuedPlanCommentTurnStartProfileSwitchDeliversToDestination(t *testing.T) {
	forEachWorkflowMode(t, []bool{false, true}, func(t *testing.T, mode queuedTurnStartSwitchMode) {
		ctx := context.Background()
		fixture := newQueuedTurnStartSwitchFixture(t, mode)
		sourceID := fixture.current.ID
		_, err := fixture.svc.messageQueue.QueueMessageWithMetadata(
			ctx, sourceID, "t1", queuedSwitchPlanComment, "",
			messagequeue.QueuedByUser, false, nil,
			map[string]interface{}{
				plancomments.MetadataClientQueueID:      "client-queue-switch",
				plancomments.MetadataRequestFingerprint: "fingerprint-switch",
			},
		)
		require.NoError(t, err)

		require.True(t, fixture.svc.drainQueuedMessageForPromptableSession(ctx, sourceID))
		fixture.waitForDelivery(t, queuedSwitchPlanComment, sourceID)
		fixture.requireDeliveredOnceToDestination(t, queuedSwitchPlanComment, sourceID)
	})
}

func TestQueuedPlanCommentTurnStartProfileSwitchPrecedesModelRestart(t *testing.T) {
	forEachWorkflowMode(t, []bool{false, true}, func(t *testing.T, mode queuedTurnStartSwitchMode) {
		ctx := context.Background()
		fixture := newQueuedTurnStartSwitchFixture(t, mode)
		sourceID := fixture.current.ID
		source, err := fixture.repo.GetTaskSession(ctx, sourceID)
		require.NoError(t, err)
		source.AgentProfileSnapshot = map[string]interface{}{"model": "old-model"}
		require.NoError(t, fixture.repo.UpdateTaskSession(ctx, source))

		type launchRequest struct {
			sessionID string
			prompt    string
		}
		launches := make(chan launchRequest, 4)
		fixture.agentMgr.launchAgentFunc = func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			launches <- launchRequest{sessionID: req.SessionID, prompt: req.TaskDescription}
			seedExecutorRunning(t, fixture.repo, req.SessionID, req.TaskID, queuedSwitchDestExecID)
			return &executor.LaunchAgentResponse{AgentExecutionID: queuedSwitchDestExecID}, nil
		}
		_, err = fixture.svc.messageQueue.QueueMessageWithMetadata(
			ctx, sourceID, "t1", queuedSwitchPlanComment, "new-model",
			messagequeue.QueuedByUser, false, nil,
			map[string]interface{}{
				plancomments.MetadataClientQueueID:      "client-queue-model-switch",
				plancomments.MetadataRequestFingerprint: "fingerprint-model-switch",
			},
		)
		require.NoError(t, err)

		require.True(t, fixture.svc.drainQueuedMessageForPromptableSession(ctx, sourceID))
		var destination *models.TaskSession
		require.Eventually(t, func() bool {
			task, taskErr := fixture.repo.GetTask(ctx, "t1")
			if taskErr != nil || task.WorkflowStepID != "step-b" {
				return false
			}
			sessions, sessionsErr := fixture.repo.ListTaskSessions(ctx, "t1")
			if sessionsErr != nil {
				return false
			}
			for _, session := range sessions {
				if session.IsPrimary && session.ID != sourceID {
					destination = session
					return true
				}
			}
			return false
		}, 5*time.Second, 10*time.Millisecond, "turn-start must switch the queued comment to the destination session")

		var observedLaunches []launchRequest
		var destinationPromptLaunched bool
		if !assert.Eventually(t, func() bool {
			for {
				select {
				case launch := <-launches:
					observedLaunches = append(observedLaunches, launch)
					if launch.sessionID == destination.ID && strings.Contains(launch.prompt, queuedSwitchPlanComment) {
						destinationPromptLaunched = true
					}
				default:
					goto launchesDrained
				}
			}
		launchesDrained:
			fixture.agentMgr.mu.Lock()
			destinationStarted := len(fixture.agentMgr.startAgentProcessCalls) > 0
			fixture.agentMgr.mu.Unlock()
			return fixture.queueCount(sourceID) == 0 &&
				fixture.queueCount(destination.ID) == 0 &&
				!fixture.svc.isQueuedDispatchInFlight(sourceID) && destinationPromptLaunched && destinationStarted
		}, 5*time.Second, 10*time.Millisecond, "the model-restart path must admit the queued comment on the destination") {
			for {
				select {
				case launch := <-launches:
					observedLaunches = append(observedLaunches, launch)
				default:
					goto launchesForFailureDrained
				}
			}
		launchesForFailureDrained:
			t.Logf("source queue=%+v destination queue=%+v source in-flight=%t destination in-flight=%t destination prompt launched=%t launches=%+v prompts=%+v user messages=%+v",
				fixture.svc.messageQueue.GetStatus(ctx, sourceID),
				fixture.svc.messageQueue.GetStatus(ctx, destination.ID),
				fixture.svc.isQueuedDispatchInFlight(sourceID),
				fixture.svc.isQueuedDispatchInFlight(destination.ID),
				destinationPromptLaunched,
				observedLaunches,
				fixture.promptsContaining(queuedSwitchPlanComment),
				fixture.userMessagesContaining(queuedSwitchPlanComment))
			t.FailNow()
		}
		for {
			select {
			case launch := <-launches:
				observedLaunches = append(observedLaunches, launch)
			default:
				goto finalLaunchesDrained
			}
		}
	finalLaunchesDrained:
		var destinationPrompts []string
		for _, launch := range observedLaunches {
			if launch.sessionID == destination.ID && strings.Contains(launch.prompt, queuedSwitchPlanComment) {
				destinationPrompts = append(destinationPrompts, launch.prompt)
			}
		}
		require.Len(t, destinationPrompts, 1, "the restart must dispatch the plan comment once to the destination")
		fixture.agentMgr.mu.Lock()
		startedExecutions := append([]string(nil), fixture.agentMgr.startAgentProcessCalls...)
		fixture.agentMgr.mu.Unlock()
		require.Equal(t, []string{queuedSwitchDestExecID}, startedExecutions,
			"the restart must start the destination execution")
		recorded := fixture.userMessagesContaining(queuedSwitchPlanComment)
		require.Len(t, recorded, 1, "the queued plan comment must be recorded once")
		require.Equal(t, destination.ID, recorded[0].sessionID,
			"the queued plan comment transcript must belong to the destination")
		require.Zero(t, fixture.queueCount(sourceID))
		require.Zero(t, fixture.queueCount(destination.ID))
		parked, err := fixture.repo.GetTaskSession(ctx, sourceID)
		require.NoError(t, err)
		require.False(t, parked.IsPrimary)
	})
}

func TestQueuedTurnStartFollowUpKeepsItsOwnQueueWhenTransitionIsSkipped(t *testing.T) {
	forEachWorkflowMode(t, []bool{false, true}, func(t *testing.T, mode queuedTurnStartSwitchMode) {
		ctx := context.Background()
		fixture := newQueuedTurnStartSwitchFixture(t, mode)
		sourceID := fixture.current.ID
		source, err := fixture.repo.GetTaskSession(ctx, sourceID)
		require.NoError(t, err)
		source.IsPrimary = false
		require.NoError(t, fixture.repo.UpdateTaskSession(ctx, source))
		require.NoError(t, fixture.repo.SetSessionMetadataKey(
			ctx, sourceID, models.SessionMetaKeyCompletionFollowUp, true,
		))
		primaryID := "session-current-primary"
		require.NoError(t, fixture.repo.CreateTaskSession(ctx, &models.TaskSession{
			ID: primaryID, TaskID: "t1", AgentProfileID: "profile-a", ExecutorID: "exec-local",
			ExecutorProfileID: "ep1", TaskEnvironmentID: "env-1", State: models.TaskSessionStateWaitingForInput,
			StartedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
		}))
		require.NoError(t, fixture.repo.SetSessionPrimary(ctx, primaryID))
		storedSource, err := fixture.repo.GetTaskSession(ctx, sourceID)
		require.NoError(t, err)
		require.False(t, storedSource.IsPrimary)
		require.True(t, models.IsCompletionFollowUpSession(storedSource.Metadata))

		_, err = fixture.svc.messageQueue.QueueMessageWithMetadata(
			ctx, sourceID, "t1", queuedSwitchPrompt, "",
			messagequeue.QueuedByUser, false, nil, nil,
		)
		require.NoError(t, err)
		require.True(t, fixture.svc.drainQueuedMessageForPromptableSession(ctx, sourceID))
		fixture.waitForDelivery(t, queuedSwitchPrompt, sourceID)
		prompts := fixture.promptsContaining(queuedSwitchPrompt)
		require.Len(t, prompts, 1, "the historical completion session must receive the queued prompt")
		require.Equal(t, queuedSwitchSourceExeID, prompts[0].ExecutionID,
			"a skipped turn-start must keep delivery on the resumed session")
		recorded := fixture.userMessagesContaining(queuedSwitchPrompt)
		require.Len(t, recorded, 1)
		require.Equal(t, sourceID, recorded[0].sessionID,
			"the transcript must stay on the historical completion session")
		task, err := fixture.repo.GetTask(ctx, "t1")
		require.NoError(t, err)
		require.Equal(t, "step-a", task.WorkflowStepID, "a skipped turn-start must not move the active task")
		require.Equal(t, primaryID, fixture.primarySession(t).ID)
	})
}

func TestQueuedTurnStartUsesOneWorkflowStepEvaluation(t *testing.T) {
	forEachWorkflowMode(t, []bool{false, true}, func(t *testing.T, mode queuedTurnStartSwitchMode) {
		ctx := context.Background()
		fixture := newQueuedTurnStartSwitchFixture(t, mode)
		sourceID := fixture.current.ID
		currentStep := fixture.stepGetter.steps["step-a"]
		var stepReads atomic.Int32
		fixture.stepGetter.getStepFunc = func(_ context.Context, stepID string) (*wfmodels.WorkflowStep, error) {
			if stepID != "step-a" {
				return fixture.stepGetter.steps[stepID], nil
			}
			if stepReads.Add(1) == 1 {
				stepWithoutMove := *currentStep
				stepWithoutMove.Events.OnTurnStart = nil
				return &stepWithoutMove, nil
			}
			return currentStep, nil
		}
		_, err := fixture.svc.messageQueue.QueueMessageWithMetadata(
			ctx, sourceID, "t1", queuedSwitchPrompt, "",
			messagequeue.QueuedByUser, false, nil, nil,
		)
		require.NoError(t, err)
		identity, queued := fixture.reserveHead(t, sourceID)

		require.NoError(t, fixture.svc.applyQueuedTurnStartAfterClaim(ctx, identity, queued, false))
		task, err := fixture.repo.GetTask(ctx, "t1")
		require.NoError(t, err)
		require.Equal(t, "step-a", task.WorkflowStepID,
			"turn-start must use one workflow decision even if configuration changes between reads")
		require.EqualValues(t, 1, stepReads.Load(), "the queue path must evaluate the source workflow step once")
	})
}

func TestQueuedTurnStartSameSessionRedispatchPublishesRetainedWaitingState(t *testing.T) {
	ctx := context.Background()
	fixture := newQueuedTurnStartSwitchFixture(t, queuedTurnStartSwitchMode{})
	eventBus := &recordingEventBus{}
	fixture.svc.eventBus = eventBus
	require.NoError(t, fixture.svc.messageQueue.SetAutoRun(ctx, fixture.current.ID, false))
	queued, err := fixture.svc.messageQueue.QueueMessageWithMetadata(
		ctx, fixture.current.ID, "t1", queuedSwitchPrompt, "",
		messagequeue.QueuedByUser, false, nil, nil,
	)
	require.NoError(t, err)

	fixture.svc.finishQueuedTurnStartRestart(ctx, queued, &queuedTurnStartRestartError{
		sourceSessionID: fixture.current.ID, redrainSessionID: fixture.current.ID,
	})

	require.Equal(t, 1, fixture.queueCount(fixture.current.ID),
		"a paused queue must retain its entry after same-session redrain")
	var waitingPublished bool
	for _, published := range eventBus.events {
		if published.subject != events.TaskSessionStateChanged {
			continue
		}
		data, ok := published.event.Data.(map[string]interface{})
		if ok && data["session_id"] == fixture.current.ID &&
			data["new_state"] == string(models.TaskSessionStateWaitingForInput) {
			waitingPublished = true
		}
	}
	require.True(t, waitingPublished,
		"the retained queue must publish the settled waiting state when redrain cannot take it")
}
