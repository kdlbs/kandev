package orchestrator

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// @covers AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.11
// @covers AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.12
func TestQueueStopPause_OnlyAcceptedUserResumes(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-sp", "session-sp", models.TaskSessionStateRunning)
	agentMgr := &mockAgentManager{isAgentRunning: true, repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
	svc.turnService = &repoTurnService{repo: repo}
	seedExecutorRunning(t, repo, "session-sp", "task-sp", "exec-sp")

	// Queue A, then Stop to pause it.
	entryA, err := svc.messageQueue.QueueMessageWithMetadata(ctx, "session-sp", "task-sp", "A", "", messagequeue.QueuedByAgent, false, nil, map[string]interface{}{"sender_task_id": "peer-1"})
	require.NoError(t, err)
	require.NoError(t, svc.CancelAgent(ctx, "session-sp"))
	require.False(t, svc.messageQueue.GetStatus(ctx, "session-sp").AutoRun)
	stopID, err := svc.messageQueue.GetAutoRunStopID(ctx, "session-sp")
	require.NoError(t, err)
	require.NotEmpty(t, stopID)

	// Agent prompt does not resume.
	_, err = svc.promptTask(ctx, "task-sp", "session-sp", "agent prompt", "", false, nil, false, launchOriginAutomatic, promptTaskOptions{})
	require.NoError(t, err)
	require.False(t, svc.messageQueue.GetStatus(ctx, "session-sp").AutoRun)

	// Queued user prompt through QueueUserPrompt (no stopID) does not resume.
	require.NoError(t, svc.QueueUserPrompt(ctx, "task-sp", "session-sp", "peer queued", "", false, nil, nil, false))
	require.False(t, svc.messageQueue.GetStatus(ctx, "session-sp").AutoRun)

	// Direct user prompt B carrying stopID turns Auto-run ON on acceptance.
	var delivered []string
	agentMgr.promptAgentFunc = func(_ context.Context, _ string, prompt string, _ []v1.MessageAttachment, _ bool) (*executor.PromptResult, error) {
		delivered = append(delivered, prompt)
		return &executor.PromptResult{}, nil
	}
	require.NoError(t, repo.UpdateTaskSessionState(ctx, "session-sp", models.TaskSessionStateWaitingForInput, ""))
	_, err = svc.PromptTaskWithDeliverySubmissionID(
		ctx, "task-sp", "session-sp", "B", "", false, nil, false, "msg-b",
		DirectPromptStartOptions{ResumeStopID: stopID},
	)
	require.NoError(t, err)
	assert.True(t, svc.messageQueue.GetStatus(ctx, "session-sp").AutoRun)
	assert.Equal(t, []string{"B"}, delivered)

	// Pending A remains in the queue ahead of any subsequent queued entries.
	entries := svc.messageQueue.GetStatus(ctx, "session-sp").Entries
	require.NotEmpty(t, entries)
	assert.Equal(t, entryA.ID, entries[0].ID)
}

// @covers AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.12
func TestQueueStopPause_NewerStopWinsRace(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-race", "session-race", models.TaskSessionStateRunning)
	agentMgr := &mockAgentManager{isAgentRunning: true, repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, testLogger(), executor.ExecutorConfig{}))
	svc.turnService = &repoTurnService{repo: repo}
	seedExecutorRunning(t, repo, "session-race", "task-race", "exec-race")

	// Stop 1 parks A.
	_, err := svc.messageQueue.QueueMessageWithMetadata(ctx, "session-race", "task-race", "A", "", messagequeue.QueuedByAgent, false, nil, map[string]interface{}{"sender_task_id": "peer-1"})
	require.NoError(t, err)
	require.NoError(t, svc.CancelAgent(ctx, "session-race"))
	stop1, err := svc.messageQueue.GetAutoRunStopID(ctx, "session-race")
	require.NoError(t, err)
	require.NotEmpty(t, stop1)

	// Stop 2 rotates the ID while user message B is in flight holding stop1.
	require.NoError(t, repo.UpdateTaskSessionState(ctx, "session-race", models.TaskSessionStateRunning, ""))
	require.NoError(t, svc.CancelAgent(ctx, "session-race"))
	stop2, err := svc.messageQueue.GetAutoRunStopID(ctx, "session-race")
	require.NoError(t, err)
	require.NotEmpty(t, stop2)
	require.NotEqual(t, stop1, stop2)

	// Release B through queued composer path carrying stop1: queue stays OFF with stop2.
	require.NoError(t, svc.QueueComposerPrompt(ctx, "task-race", "session-race", "B queued", "", false, nil, nil, false, UserQueueResume{StopID: stop1}))
	assert.False(t, svc.messageQueue.GetStatus(ctx, "session-race").AutoRun)
	gotID, err := svc.messageQueue.GetAutoRunStopID(ctx, "session-race")
	require.NoError(t, err)
	assert.Equal(t, stop2, gotID)
	entries := svc.messageQueue.GetStatus(ctx, "session-race").Entries
	require.Len(t, entries, 2)
	assert.Equal(t, "A", entries[0].Content)
	assert.Equal(t, "B queued", entries[1].Content)

	// Release B through direct acceptance callback carrying stop1: queue stays OFF with stop2.
	require.NoError(t, repo.UpdateTaskSessionState(ctx, "session-race", models.TaskSessionStateWaitingForInput, ""))
	_, err = svc.PromptTaskWithDeliverySubmissionID(
		ctx, "task-race", "session-race", "B direct", "", false, nil, false, "msg-direct-b",
		DirectPromptStartOptions{ResumeStopID: stop1},
	)
	require.NoError(t, err)
	assert.False(t, svc.messageQueue.GetStatus(ctx, "session-race").AutoRun)
	gotID, err = svc.messageQueue.GetAutoRunStopID(ctx, "session-race")
	require.NoError(t, err)
	assert.Equal(t, stop2, gotID)
}

// @covers AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.11
func TestQueueStopPause_ResumeAndPromptRetryEndsObservedStop(t *testing.T) {
	ctx := t.Context()
	const taskID, sessionID, executionID = "task-retry", "session-retry", "exec-retry"
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateFailed)
	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	session.AgentProfileID = "profile-retry"
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	var running atomic.Bool
	manager := &mockAgentManager{
		repoForExecutionLookup: repo,
		isAgentRunningFn:       func(context.Context, string) bool { return running.Load() },
		isAgentReadyFn:         func(context.Context, string) bool { return running.Load() },
		launchAgentFunc: func(launchCtx context.Context, _ *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			running.Store(true)
			if err := repo.UpsertExecutorRunning(launchCtx, &models.ExecutorRunning{
				ID: sessionID, SessionID: sessionID, TaskID: taskID, AgentExecutionID: executionID, Status: "ready",
			}); err != nil {
				return nil, err
			}
			if err := repo.UpdateTaskSessionState(launchCtx, sessionID, models.TaskSessionStateWaitingForInput, ""); err != nil {
				return nil, err
			}
			return &executor.LaunchAgentResponse{AgentExecutionID: executionID}, nil
		},
	}
	taskRepo := newMockTaskRepo()
	taskRepo.tasks[taskID] = &v1.Task{ID: taskID, State: v1.TaskStateInProgress}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, manager)
	svc.messageCreator = &mockMessageCreator{}
	svc.turnService = &repoTurnService{repo: repo}
	paused, err := svc.messageQueue.PauseAutoRunForStop(ctx, sessionID, false)
	require.NoError(t, err)
	require.True(t, paused)
	stopID, err := svc.messageQueue.GetAutoRunStopID(ctx, sessionID)
	require.NoError(t, err)

	_, err = svc.ResumeTaskSessionAndPromptWithPromptContext(
		ctx, taskID, sessionID, "continue", "", false, nil, "", true, nil, false, "msg-retry", stopID,
	)
	require.NoError(t, err)
	require.True(t, svc.messageQueue.GetStatus(ctx, sessionID).AutoRun)
}

type resumeFailingQueueRepository struct {
	messagequeue.Repository
	failures int
	attempts int
}

func (r *resumeFailingQueueRepository) ResumeAutoRunAfterStop(ctx context.Context, sessionID, stopID string) (bool, error) {
	r.attempts++
	if r.attempts <= r.failures {
		return false, errors.New("database is locked")
	}
	return r.Repository.ResumeAutoRunAfterStop(ctx, sessionID, stopID)
}

// @covers AC-UI-MESSAGE-QUEUE-AUTOMATION-CONTROLS-001.11
func TestQueueStopPause_AcceptedPromptRetriesResumeWrite(t *testing.T) {
	for _, tc := range []struct {
		name         string
		failures     int
		wantAttempts int
		wantAutoRun  bool
	}{
		{name: "transient failure", failures: 1, wantAttempts: 2, wantAutoRun: true},
		{name: "persistent failure is bounded", failures: 100, wantAttempts: autoRunResumeAttempts},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			repo := setupTestRepo(t)
			svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
			queueRepo := &resumeFailingQueueRepository{Repository: messagequeue.NewMemoryRepository(), failures: tc.failures}
			svc.messageQueue = messagequeue.NewService(queueRepo, messagequeue.DefaultMaxPerSession, testLogger())
			_, err := svc.messageQueue.PauseAutoRunForStop(ctx, "s1", false)
			require.NoError(t, err)
			stopID, err := svc.messageQueue.GetAutoRunStopID(ctx, "s1")
			require.NoError(t, err)

			svc.resumeAutoRunAfterStopOnAccept(ctx, "s1", stopID)

			require.Equal(t, tc.wantAttempts, queueRepo.attempts)
			require.Equal(t, tc.wantAutoRun, svc.messageQueue.GetStatus(ctx, "s1").AutoRun)
		})
	}
}
