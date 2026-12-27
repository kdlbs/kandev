package orchestrator

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

const (
	freshStartTaskID      = "task-fresh-start-generation"
	freshStartSessionID   = "session-fresh-start-generation"
	freshStartIncarnation = "incarnation-fresh-start"
)

func seedCommittedFirstGeneration(t *testing.T) (*Service, *sqliterepo.Repository, watcher.ACPSessionEventData) {
	t.Helper()
	svc, repo, data := freshStartCommitFixture(t)
	require.NoError(t, repo.UpdateResumeToken(t.Context(), data.SessionID, data.AgentExecutionID, data.ACPSessionID, ""))
	return svc, repo, data
}

func freshStartSessionCreated(generation uint64, replaces bool) watcher.ACPSessionEventData {
	return watcher.ACPSessionEventData{
		TaskID:                             freshStartTaskID,
		SessionID:                          freshStartSessionID,
		AgentExecutionID:                   "fresh-start-execution",
		ACPSessionID:                       "replacement-native",
		DeliveryIncarnationID:              freshStartIncarnation,
		DeliveryHarnessGeneration:          generation,
		AdapterVersion:                     "antigravity-cli/1.5.15",
		DeliveryReplacesNativeConversation: replaces,
	}
}

func TestFreshStartSessionCreatedCommitsReplacementGeneration(t *testing.T) {
	svc, repo, data := seedCommittedFirstGeneration(t)

	svc.persistInitialHarnessGeneration(context.Background(), data, true)

	current, err := repo.GetCurrentHarnessSessionGeneration(context.Background(), freshStartSessionID, data.DeliveryIncarnationID)
	if err != nil {
		t.Fatal(err)
	}
	if current.Generation != 2 || current.PredecessorGeneration != 1 ||
		current.NativeSessionID != "replacement-native" || current.CreationReason != "native_replaced" {
		t.Fatalf("current generation = %+v, want committed replacement 2 after 1", current)
	}
	if current.AdapterVersion != data.AdapterVersion {
		t.Fatalf("adapter version = %q, want %q", current.AdapterVersion, data.AdapterVersion)
	}
}

func TestSessionCreatedWithoutReplacementKeepsCommittedGeneration(t *testing.T) {
	cases := []struct {
		name string
		data watcher.ACPSessionEventData
	}{
		{"unmarked successor", freshStartSessionCreated(2, false)},
		{"non-adjacent replacement", freshStartSessionCreated(3, true)},
		{"same-generation replacement", freshStartSessionCreated(1, true)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo, data := seedCommittedFirstGeneration(t)

			tc.data.DeliveryIncarnationID = data.DeliveryIncarnationID
			svc.persistInitialHarnessGeneration(context.Background(), tc.data, true)

			current, err := repo.GetCurrentHarnessSessionGeneration(context.Background(), freshStartSessionID, data.DeliveryIncarnationID)
			if err != nil {
				t.Fatal(err)
			}
			if current.Generation != 1 || current.NativeSessionID != "previous-native" {
				t.Fatalf("current generation = %+v, want untouched generation 1", current)
			}
		})
	}
}

const (
	taskIDReset    = "fresh-start-generation-task"
	sessionIDReset = "fresh-start-generation-session"
)

func seedFreshStartSession(t *testing.T, state models.TaskSessionState) (*sqliterepo.Repository, string) {
	t.Helper()
	ctx := t.Context()
	const taskID, sessionID = taskIDReset, sessionIDReset
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, sessionID, state)
	task, err := repo.GetTask(ctx, taskID)
	require.NoError(t, err)
	task.WorkspaceID = "ws1"
	require.NoError(t, repo.UpdateTask(ctx, task))
	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	session.AgentProfileID = "fresh-start-profile"
	session.TaskEnvironmentID = "fresh-start-generation-environment"
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	incarnationID := session.QueueIncarnationID
	require.NotEmpty(t, incarnationID)
	require.NoError(t, repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: session.TaskEnvironmentID, TaskID: taskID,
		ExecutorType: string(models.ExecutorTypeLocal), Status: models.TaskEnvironmentStatusReady,
	}))
	return repo, incarnationID
}

func seedFreshStartPredecessor(t *testing.T, repo *sqliterepo.Repository, incarnationID string) {
	t.Helper()
	ctx := t.Context()
	const sessionID = sessionIDReset
	now := time.Now().UTC()
	committed, err := repo.CommitHarnessSessionGeneration(ctx, &models.HarnessSessionGeneration{
		SessionID: sessionID, IncarnationID: incarnationID, Generation: 1,
		NativeSessionID: "previous-native", CreationReason: "native_started", CreatedAt: now, CommittedAt: now,
	}, 0)
	require.NoError(t, err)
	require.True(t, committed)
}

func TestRecoverSessionFreshStartLaunchesReplacementGeneration(t *testing.T) {
	ctx := context.Background()
	const taskID, sessionID = taskIDReset, sessionIDReset
	repo, incarnationID := seedFreshStartSession(t, models.TaskSessionStateFailed)
	seedExecutorRunning(t, repo, sessionID, taskID, "fresh-start-previous-execution")
	require.NoError(t, repo.SetSessionMetadataKey(ctx, sessionID, models.SessionMetaKeyInitialPromptSubmission, map[string]interface{}{
		"version": 1, "content": "original request", "state": "pending",
	}))
	seedFreshStartPredecessor(t, repo, incarnationID)
	launched := make(chan *executor.LaunchAgentRequest, 1)
	agentManager := &mockAgentManager{
		repoForExecutionLookup: repo,
		isAgentRunning:         true,
		isAgentReadyFn:         func(context.Context, string) bool { return true },
		launchAgentFunc: func(_ context.Context, request *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			copied := *request
			launched <- &copied
			return &executor.LaunchAgentResponse{AgentExecutionID: "fresh-start-generation-execution"}, nil
		},
	}
	taskRepo := newMockTaskRepo()
	taskRepo.tasks[taskID] = &v1.Task{ID: taskID, WorkspaceID: "ws1", Title: "Fresh start task", State: v1.TaskStateInProgress}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, agentManager)
	svc.messageCreator = &mockMessageCreator{}
	svc.turnService = &repoTurnService{repo: repo}

	recoveryDone := make(chan error, 1)
	go func() {
		_, recoverErr := svc.RecoverSessionWithOptions(ctx, taskID, sessionID, "fresh_start", RecoverSessionOptions{})
		recoveryDone <- recoverErr
	}()
	var request *executor.LaunchAgentRequest
	select {
	case request = <-launched:
	case err := <-recoveryDone:
		t.Fatalf("fresh start ended before launch: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the fresh-start launch")
	}
	require.True(t, request.ReplaceNativeConversation)
	require.Empty(t, request.ACPSessionID, "fresh start must not load the replaced native conversation")
	require.EqualValues(t, 2, request.DeliveryHarnessGeneration)
	require.Equal(t, incarnationID+":g2", request.DeliveryStreamID)

	svc.invalidateResumeAttempt(sessionID)
	select {
	case <-recoveryDone:
	case <-time.After(5 * time.Second):
		t.Fatal("cancelled fresh start did not settle")
	}
}

func TestRecoverSessionFreshStartAfterReset(t *testing.T) {
	for _, outcome := range []string{"failure", "shutdown", "cancel", "successor", "first", "replacement"} {
		t.Run(outcome, func(t *testing.T) { checkFreshStartAfterReset(t, outcome) })
	}
}

func checkFreshStartAfterReset(t *testing.T, outcome string) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	repo, incarnation := seedFreshStartSession(t, models.TaskSessionStateWaitingForInput)
	if outcome == "replacement" {
		seedFreshStartPredecessor(t, repo, incarnation)
	}
	require.NoError(t, repo.SetSessionMetadataKey(ctx, sessionIDReset, "acp", map[string]string{"session_id": "discarded"}))
	agent := &mockAgentManager{repoForExecutionLookup: repo, isAgentReadyFn: func(context.Context, string) bool { return true }}
	taskRepo := newMockTaskRepo()
	taskRepo.tasks[taskIDReset] = &v1.Task{ID: taskIDReset, WorkspaceID: "ws1", Title: "Reset", State: v1.TaskStateInProgress}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, agent)
	svc.messageCreator = &mockMessageCreator{}
	svc.turnService = &repoTurnService{repo: repo}
	var launch *executor.LaunchAgentRequest
	var attemptID string
	agent.launchAgentFunc = func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
		launch = req
		return &executor.LaunchAgentResponse{AgentExecutionID: "candidate"}, nil
	}
	fault := errors.New("fresh bootstrap rejected")
	if outcome == "shutdown" {
		fault = errors.Join(lifecycle.ErrAgentStartupInterruptedByShutdown, context.Canceled)
	}
	agent.startAgentProcessFunc = func(ctx context.Context, id string) error {
		attemptID = executor.ResumeAttemptIDFromContext(ctx)
		switch outcome {
		case "cancel":
			if err := repo.UpdateTaskSessionState(ctx, sessionIDReset, models.TaskSessionStateCancelled, ""); err != nil {
				return err
			}
		case "successor":
			if err := repo.SetSessionMetadataKey(ctx, sessionIDReset, models.SessionMetaKeyAgentStartAttemptID, "newer"); err != nil {
				return err
			}
			if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
				ID: sessionIDReset, SessionID: sessionIDReset, TaskID: taskIDReset,
				AgentExecutionID: "successor", Status: "ready",
			}); err != nil {
				return err
			}
		case "first", "replacement":
			return repo.UpdateTaskSessionState(ctx, sessionIDReset, models.TaskSessionStateWaitingForInput, "")
		}
		return fault
	}
	timer := time.AfterFunc(5*time.Second, func() { svc.invalidateResumeAttempt(sessionIDReset) })
	defer timer.Stop()
	_, err := svc.RecoverSessionWithOptions(ctx, taskIDReset, sessionIDReset, "fresh_start", RecoverSessionOptions{})
	require.NotNil(t, launch, "launch error: %v", err)
	current, readErr := repo.GetTaskSession(t.Context(), sessionIDReset)
	require.NoError(t, readErr)
	if outcome == "first" || outcome == "replacement" {
		require.NoError(t, err)
		require.Empty(t, launch.ACPSessionID)
		require.Empty(t, launch.TaskDescription)
		verifyFreshStartIdentity(t, svc, repo, launch, attemptID, outcome == "replacement")
		return
	}
	require.ErrorContains(t, err, fault.Error())
	switch outcome {
	case "shutdown":
		require.Equal(t, models.TaskSessionStateStarting, current.State)
		require.Empty(t, current.ErrorMessage)
		_, found := models.LoadLastAgentError(current.Metadata)
		require.False(t, found)
	case "cancel":
		require.Equal(t, models.TaskSessionStateCancelled, current.State)
	case "successor":
		require.Equal(t, "successor", current.AgentExecutionID)
		require.Equal(t, models.TaskSessionStateStarting, current.State)
		require.Equal(t, "newer", current.Metadata[models.SessionMetaKeyAgentStartAttemptID])
	default:
		require.Equal(t, models.TaskSessionStateWaitingForInput, current.State)
		require.Contains(t, current.ErrorMessage, fault.Error())
	}
	agent.mu.Lock()
	defer agent.mu.Unlock()
	require.Len(t, agent.stopAgentWithReasonArgs, 1)
	require.Equal(t, "candidate", agent.stopAgentWithReasonArgs[0].ExecutionID)
}

func verifyFreshStartIdentity(t *testing.T, svc *Service, repo *sqliterepo.Repository, launch *executor.LaunchAgentRequest, attemptID string, replaces bool) {
	t.Helper()
	ctx := t.Context()
	require.Equal(t, replaces, launch.ReplaceNativeConversation)
	seedExecutorRunning(t, repo, sessionIDReset, taskIDReset, "candidate")
	data := watcher.ACPSessionEventData{
		AttemptID: attemptID, TaskID: taskIDReset, SessionID: sessionIDReset,
		AgentExecutionID: "candidate", ACPSessionID: "new-native",
		DeliveryIncarnationID:              launch.DeliveryIncarnationID,
		DeliveryHarnessGeneration:          launch.DeliveryHarnessGeneration,
		DeliveryReplacesNativeConversation: replaces,
	}
	svc.handleACPSessionCreated(ctx, data)
	svc.handleACPSessionCreated(ctx, data)
	gen, err := repo.GetCurrentHarnessSessionGeneration(ctx, sessionIDReset, launch.DeliveryIncarnationID)
	require.NoError(t, err)
	require.NotNil(t, gen)
	require.Equal(t, "new-native", gen.NativeSessionID)
	want := 1
	if replaces {
		want++
	}
	require.EqualValues(t, want, gen.Generation)
	running, err := repo.GetExecutorRunningBySessionID(ctx, sessionIDReset)
	require.NoError(t, err)
	require.Equal(t, "new-native", running.ResumeToken)
	require.NoError(t, repo.DeleteExecutorRunningBySessionID(ctx, sessionIDReset))
	session, err := repo.GetTaskSession(ctx, sessionIDReset)
	require.NoError(t, err)
	require.Equal(t, "new-native", session.Metadata["acp"].(map[string]any)["session_id"])
}
