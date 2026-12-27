package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

const launchAcceptTestTimeout = 10 * time.Second

type launchAcceptResult struct {
	response *LaunchSessionResponse
	err      error
}

type launchAcceptFixture struct {
	svc      *Service
	repo     sessionExecutorStore
	launched chan struct{}
	release  chan error
}

// newLaunchAcceptFixture blocks agent launch until the test sends its outcome
// or the launch context ends.
func newLaunchAcceptFixture(t *testing.T) *launchAcceptFixture {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws1", Name: "Test"}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task1", WorkspaceID: "ws1", Title: "Task"}))
	taskRepo := newMockTaskRepo()
	taskRepo.tasks["task1"] = &v1.Task{ID: "task1", WorkspaceID: "ws1", Title: "Task"}
	f := &launchAcceptFixture{repo: repo, launched: make(chan struct{}, 4), release: make(chan error, 1)}
	manager := &mockAgentManager{
		repoForExecutionLookup: repo,
		launchAgentFunc: func(ctx context.Context, _ *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			f.launched <- struct{}{}
			select {
			case err := <-f.release:
				if err != nil {
					return nil, err
				}
				return &executor.LaunchAgentResponse{AgentExecutionID: "execution-1", Status: v1.AgentStatusStarting}, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		},
	}
	log := testLogger()
	f.svc = NewService(DefaultServiceConfig(), bus.NewMemoryEventBus(log), manager, taskRepo, repo, nil, nil, nil, log)
	f.svc.SetMCPSelectionWriter(quickChatFailingMCPSelectionWriter{})
	f.svc.SetWorkflowStepGetter(newMockStepGetter())
	f.svc.SetBackgroundProbe(&spyBackgroundProbe{})
	f.svc.SetTurnService(taskservice.NewService(taskservice.Repos{
		Tasks: repo, TaskRepos: repo, Workspaces: repo, Workflows: repo, Messages: repo,
		Turns: repo, Sessions: repo, Executors: repo, TaskEnvironments: repo,
	}, bus.NewMemoryEventBus(log), log, taskservice.RepositoryDiscoveryConfig{}))
	require.NoError(t, f.svc.Start(ctx))
	t.Cleanup(func() { _ = f.svc.Stop() })
	return f
}

func (f *launchAcceptFixture) launch(t *testing.T) launchAcceptResult {
	t.Helper()
	var request LaunchSessionRequest
	require.NoError(t, json.Unmarshal([]byte(
		`{"task_id":"task1","intent":"start","agent_profile_id":"profile1","profile_explicit":true,`+
			`"prompt":"check the plan","mcp_server_ids":[],"return_on_accept":true}`), &request))
	result := make(chan launchAcceptResult, 1)
	go func() {
		response, err := f.svc.LaunchSession(context.Background(), &request)
		result <- launchAcceptResult{response, err}
	}()
	select {
	case got := <-result:
		return got
	case <-time.After(launchAcceptTestTimeout):
		f.release <- errors.New("test released the blocked launch")
		<-result
		t.Fatal("launch response waited for the agent launch")
		return launchAcceptResult{}
	}
}

func (f *launchAcceptFixture) awaitAgentLaunch(t *testing.T) {
	t.Helper()
	select {
	case <-f.launched:
	case <-time.After(launchAcceptTestTimeout):
		t.Fatal("the accepted launch never reached the agent manager")
	}
}

func (f *launchAcceptFixture) session(t *testing.T) *models.TaskSession {
	t.Helper()
	sessions, err := f.repo.ListTaskSessions(context.Background(), "task1")
	require.NoError(t, err)
	require.Len(t, sessions, 1, "one submission creates one session")
	session, err := f.repo.GetTaskSession(context.Background(), sessions[0].ID)
	require.NoError(t, err)
	return session
}

func requireLaunchPromptPreview(t *testing.T, session *models.TaskSession) {
	t.Helper()
	encoded, err := json.Marshal(session.Metadata[models.SessionMetaKeyInitialPromptPreview])
	require.NoError(t, err)
	var preview models.InitialPromptPreview
	require.NoError(t, json.Unmarshal(encoded, &preview))
	require.Equal(t, "check the plan", preview.Content)
}

// @covers AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002.1
// @covers AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002.5
func TestLaunchAcceptReturnsBeforeAgentLaunch(t *testing.T) {
	f := newLaunchAcceptFixture(t)
	got := f.launch(t)
	require.NoError(t, got.err)
	require.True(t, got.response.Success)
	require.Equal(t, "profile1", got.response.AgentProfileID)
	require.Equal(t, string(models.TaskSessionStateCreated), got.response.State)
	require.Empty(t, got.response.AgentExecutionID)

	f.awaitAgentLaunch(t)
	session := f.session(t)
	require.Equal(t, session.ID, got.response.SessionID)
	requireLaunchPromptPreview(t, session)
	require.Equal(t, true, session.Metadata[models.SessionMetaKeyAcceptedLaunchPending])
	require.True(t, f.svc.IsAcceptedLaunchPending(session.ID))

	f.release <- nil
	f.svc.acceptedLaunches.workers.Wait()
	require.False(t, f.svc.IsAcceptedLaunchPending(session.ID))
	require.Eventually(t, func() bool {
		return f.session(t).State == models.TaskSessionStateRunning
	}, launchAcceptTestTimeout, 10*time.Millisecond, "the accepted launch starts the agent")
	require.Equal(t, false, f.session(t).Metadata[models.SessionMetaKeyAcceptedLaunchPending])
	require.Empty(t, f.launched, "the accepted launch reaches the agent once")

	reconciled, err := f.svc.reconcileAcceptedLaunchAfterRestart(
		context.Background(), "task1", session, nil, models.ErrExecutorRunningNotFound,
	)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateRunning, reconciled.State,
		"a snapshot taken during launch must not mark the completed launch failed")
}

// @covers AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002.2
func TestLaunchAcceptPendingSessionNeedsNoRecovery(t *testing.T) {
	f := newLaunchAcceptFixture(t)
	ctx := context.Background()
	require.NoError(t, f.repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: "env-1", TaskID: "task1", ExecutorType: string(models.ExecutorTypeLocal),
		WorkspacePath: t.TempDir(), Status: models.TaskEnvironmentStatusReady,
	}))
	got := f.launch(t)
	require.NoError(t, got.err)
	f.awaitAgentLaunch(t)

	status, err := f.svc.GetTaskSessionStatus(ctx, "task1", got.response.SessionID)
	require.NoError(t, err)
	require.Empty(t, status.Error)
	require.False(t, status.NeedsResume)
	require.False(t, status.NeedsWorkspaceRestore, "opening the session must not compete with its launch")
	require.Equal(t, resumeReasonLaunchInProgress, status.ResumeReason)
	f.release <- nil
}

// @covers AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002.3
func TestLaunchAcceptReturnsEarlyRejection(t *testing.T) {
	f := newLaunchAcceptFixture(t)
	rejection := errors.New("selection persistence unavailable")
	f.svc.SetMCPSelectionWriter(quickChatFailingMCPSelectionWriter{err: rejection})

	got := f.launch(t)
	require.ErrorIs(t, got.err, rejection)
	require.Nil(t, got.response)
	require.Empty(t, f.launched, "a rejected launch never reaches the agent")
}

// @covers AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002.4
func TestLaunchAcceptRecordsLateFailureOnSession(t *testing.T) {
	f := newLaunchAcceptFixture(t)
	got := f.launch(t)
	require.NoError(t, got.err)
	f.awaitAgentLaunch(t)
	f.release <- errors.New("agent runtime unavailable")

	require.Eventually(t, func() bool {
		return f.session(t).State == models.TaskSessionStateFailed
	}, launchAcceptTestTimeout, 10*time.Millisecond)
	session := f.session(t)
	require.Contains(t, session.ErrorMessage, "agent runtime unavailable")
	requireLaunchPromptPreview(t, session)
}

// @covers AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002.4
func TestLaunchAcceptRecoveryMarksInterruptedStartFailedAfterRestart(t *testing.T) {
	f := newLaunchAcceptFixture(t)
	ctx := context.Background()
	sessionID := "accepted-launch-interrupted"
	now := time.Now().UTC()
	session := &models.TaskSession{
		ID: sessionID, TaskID: "task1", AgentProfileID: "profile1",
		State: models.TaskSessionStateCreated, IsPrimary: true,
		StartedAt: now, UpdatedAt: now,
		Metadata: map[string]interface{}{
			models.SessionMetaKeyInitialPromptPreview: models.NewInitialPromptPreview("check the plan", nil),
		},
	}
	sessionCreator, ok := f.svc.repo.(interface {
		CreateTaskSession(context.Context, *models.TaskSession) error
	})
	require.True(t, ok)
	require.NoError(t, sessionCreator.CreateTaskSession(ctx, session))
	require.NoError(t, f.repo.SetSessionMetadataKey(ctx, sessionID, models.SessionMetaKeyAcceptedLaunchPending, true))

	status, err := f.svc.GetTaskSessionStatus(ctx, "task1", sessionID)
	require.NoError(t, err)
	require.Equal(t, string(models.TaskSessionStateFailed), status.State)

	recovered, err := f.repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateFailed, recovered.State)
	require.Contains(t, recovered.ErrorMessage, "restarted")
	require.Equal(t, false, recovered.Metadata[models.SessionMetaKeyAcceptedLaunchPending])
	requireLaunchPromptPreview(t, recovered)
}

// @covers AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002.4
func TestLaunchAcceptRecoveryKeepsSessionWhenExecutorRecordExists(t *testing.T) {
	f := newLaunchAcceptFixture(t)
	ctx := context.Background()
	sessionID := "accepted-launch-with-executor"
	now := time.Now().UTC()
	session := &models.TaskSession{
		ID: sessionID, TaskID: "task1", AgentProfileID: "profile1",
		State: models.TaskSessionStateCreated, IsPrimary: true,
		StartedAt: now, UpdatedAt: now,
		Metadata: map[string]interface{}{
			models.SessionMetaKeyInitialPromptPreview:  models.NewInitialPromptPreview("check the plan", nil),
			models.SessionMetaKeyAcceptedLaunchPending: true,
		},
	}
	sessionCreator, ok := f.svc.repo.(interface {
		CreateTaskSession(context.Context, *models.TaskSession) error
	})
	require.True(t, ok)
	require.NoError(t, sessionCreator.CreateTaskSession(ctx, session))
	require.NoError(t, f.repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: "executor-1", SessionID: sessionID, TaskID: "task1",
		AgentExecutionID: "execution-1", Status: "ready",
		CreatedAt: now, UpdatedAt: now,
	}))

	status, err := f.svc.GetTaskSessionStatus(ctx, "task1", sessionID)
	require.NoError(t, err)
	require.Equal(t, string(models.TaskSessionStateCreated), status.State)

	recovered, err := f.repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateCreated, recovered.State)
	require.Equal(t, false, recovered.Metadata[models.SessionMetaKeyAcceptedLaunchPending])
}

// @covers AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002.5
func TestLaunchAcceptWorkerIsJoinedByStop(t *testing.T) {
	f := newLaunchAcceptFixture(t)
	got := f.launch(t)
	require.NoError(t, got.err)
	f.awaitAgentLaunch(t)

	require.NoError(t, f.svc.Stop())
	require.Equal(t, models.TaskSessionStateFailed, f.session(t).State,
		"Stop returns after the cancelled launch recorded its outcome")
}
