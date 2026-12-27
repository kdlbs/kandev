package executor

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func TestExistingWorkspaceStart_ActiveAgent(t *testing.T) {
	ctx := context.Background()
	var descriptionWrites atomic.Int32
	var environmentWrites atomic.Int32
	var processStarts atomic.Int32
	var stopCalls atomic.Int32
	started := make(chan struct{})
	agentManager := &mockAgentManager{
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
			return "execution-active", nil
		},
		isAgentRunningForSessionFunc: func(context.Context, string) bool { return true },
		setExecutionDescriptionFunc: func(context.Context, string, string) error {
			descriptionWrites.Add(1)
			return nil
		},
		setExecutionEnvFunc: func(context.Context, string, map[string]string) error {
			environmentWrites.Add(1)
			return nil
		},
		startAgentProcessFunc: func(context.Context, string) error {
			processStarts.Add(1)
			close(started)
			return nil
		},
		stopAgentWithReasonFunc: func(context.Context, string, string, bool) error {
			stopCalls.Add(1)
			return nil
		},
	}
	repo := newMockRepository()
	exec := newTestExecutor(t, agentManager, repo)
	task := &v1.Task{ID: "task-active", WorkspaceID: "workspace-active"}
	session := &models.TaskSession{
		ID: "session-active", TaskID: task.ID, State: models.TaskSessionStateWaitingForInput,
		AgentProfileID: "profile-active",
	}
	repo.sessions[session.ID] = cloneMockTaskSession(session)
	request := &LaunchAgentRequest{
		TaskID: task.ID, WorkspaceID: task.WorkspaceID, SessionID: session.ID,
		TaskEnvironmentID: "environment-active", ExecutorType: "local_pc",
	}

	_, err := exec.startAgentOnExistingWorkspaceWithRequest(
		ctx, task, session, "queued follow-up", true, "", request, nil, nil, nil, nil, nil, nil, true, session.State,
	)
	if err == nil {
		<-started
	}

	require.Zero(t, descriptionWrites.Load(), "active execution description must be preserved")
	require.Zero(t, environmentWrites.Load(), "active execution environment must be preserved")
	require.Zero(t, processStarts.Load(), "a second agent process must not start")
	require.Zero(t, stopCalls.Load(), "a losing start must not stop the active execution")
	require.ErrorIs(t, err, ErrExecutionAlreadyRunning)
}

func TestExistingWorkspaceStart_PreparedWorkspaceCanStart(t *testing.T) {
	ctx := context.Background()
	started := make(chan struct{}, 1)
	agentManager := &mockAgentManager{
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
			return "execution-prepared", nil
		},
		isAgentRunningForSessionFunc: func(context.Context, string) bool { return false },
		startAgentProcessFunc: func(context.Context, string) error {
			started <- struct{}{}
			return nil
		},
	}
	repo := newMockRepository()
	exec := newTestExecutor(t, agentManager, repo)
	task := &v1.Task{ID: "task-prepared", WorkspaceID: "workspace-prepared"}
	session := &models.TaskSession{
		ID: "session-prepared", TaskID: task.ID, State: models.TaskSessionStateWaitingForInput,
		AgentProfileID: "profile-prepared",
	}
	repo.sessions[session.ID] = cloneMockTaskSession(session)
	repo.executorsRunning[session.ID] = &models.ExecutorRunning{
		ID: "runtime-prepared", TaskID: task.ID, SessionID: session.ID,
		Status: models.ExecutorRunningStatusPrepared, AgentExecutionID: "execution-prepared",
	}
	request := &LaunchAgentRequest{
		TaskID: task.ID, WorkspaceID: task.WorkspaceID, SessionID: session.ID,
		TaskEnvironmentID: "environment-prepared", ExecutorType: "local_pc",
	}

	execution, err := exec.startAgentOnExistingWorkspaceWithRequest(
		ctx, task, session, "initial brief", true, "", request, nil, nil, nil, nil, nil, nil, true, session.State,
	)

	require.NoError(t, err)
	require.NotNil(t, execution)
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("prepared workspace did not start an agent process")
	}
}

func TestExistingWorkspaceStart_MissingAgentCommandSkipsCredentialResolution(t *testing.T) {
	var profileEnvReads atomic.Int32
	agentManager := &mockAgentManager{
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
			return "execution-prepared", nil
		},
		isAgentRunningForSessionFunc: func(context.Context, string) bool { return false },
		isAgentCommandConfiguredFunc: func(string) bool { return false },
		executorProfileEnvFunc: func(context.Context, string, string) (map[string]string, error) {
			profileEnvReads.Add(1)
			return map[string]string{"TEAM_TOKEN": "synthetic-secret"}, nil
		},
	}
	repo := newMockRepository()
	task := &v1.Task{ID: "task-prepared", WorkspaceID: "workspace-prepared"}
	session := &models.TaskSession{
		ID: "session-prepared", TaskID: task.ID, State: models.TaskSessionStateWaitingForInput,
		AgentProfileID: "profile-prepared",
	}
	repo.sessions[session.ID] = cloneMockTaskSession(session)
	repo.executorsRunning[session.ID] = &models.ExecutorRunning{
		ID: "runtime-prepared", TaskID: task.ID, SessionID: session.ID,
		Status: models.ExecutorRunningStatusPrepared, AgentExecutionID: "execution-prepared",
	}
	request := &LaunchAgentRequest{
		TaskID: task.ID, WorkspaceID: task.WorkspaceID, SessionID: session.ID,
		TaskEnvironmentID: "environment-prepared", ExecutorType: "local_pc",
	}
	exec := newTestExecutor(t, agentManager, repo)

	_, err := exec.startAgentOnExistingWorkspaceWithRequest(
		context.Background(), task, session, "initial brief", true, "", request,
		nil, nil, nil, nil, nil, nil, true, session.State,
	)

	require.ErrorIs(t, err, ErrAgentCommandMissing)
	require.Zero(t, profileEnvReads.Load(), "full launch owns credentials for a workspace-only helper")
	require.Zero(t, agentManager.setExecutionEnvCallCount)
}

func TestExistingWorkspaceStart_BindsInitialDeliveryBeforeAdmission(t *testing.T) {
	ctx := context.Background()
	repo := newMockRepository()
	task := &v1.Task{ID: "task-delivery", WorkspaceID: "workspace-delivery"}
	session := &models.TaskSession{
		ID: "session-delivery", TaskID: task.ID, State: models.TaskSessionStateCreated,
		AgentProfileID: "profile-delivery",
	}
	repo.sessions[session.ID] = cloneMockTaskSession(session)
	repo.executorsRunning[session.ID] = &models.ExecutorRunning{
		ID: "runtime-delivery", TaskID: task.ID, SessionID: session.ID,
		Status: models.ExecutorRunningStatusPrepared, AgentExecutionID: "execution-delivery",
	}
	var order atomic.Int32
	var identityOrder, admissionOrder, startOrder atomic.Int32
	started := make(chan struct{}, 1)
	manager := &mockAgentManager{
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
			return "execution-delivery", nil
		},
		setInitialDeliverySubmissionIDFunc: func(_ context.Context, executionID, submissionID string) error {
			if executionID != "execution-delivery" || submissionID != "message-delivery" {
				t.Fatalf("initial delivery identity = %q/%q", executionID, submissionID)
			}
			identityOrder.Store(order.Add(1))
			return nil
		},
		startAgentProcessFunc: func(context.Context, string) error {
			startOrder.Store(order.Add(1))
			started <- struct{}{}
			return nil
		},
	}
	request := &LaunchAgentRequest{
		TaskID: task.ID, WorkspaceID: task.WorkspaceID, SessionID: session.ID,
		InitialDeliverySubmissionID: "message-delivery",
		BeforeAgentStart: func(_ context.Context, _ string, prompt string) error {
			require.Equal(t, "initial prompt", prompt)
			admissionOrder.Store(order.Add(1))
			return nil
		},
	}
	exec := newTestExecutor(t, manager, repo)
	_, err := exec.startAgentOnExistingWorkspaceWithRequest(
		ctx, task, session, "initial prompt", true, "", request, nil, nil, nil, nil, nil, nil, false, session.State,
	)
	require.NoError(t, err)
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("existing workspace did not start the agent")
	}
	if identityOrder.Load() == 0 || admissionOrder.Load() <= identityOrder.Load() || startOrder.Load() <= admissionOrder.Load() {
		t.Fatalf("initial identity/admission/start ordering = %d/%d/%d", identityOrder.Load(), admissionOrder.Load(), startOrder.Load())
	}
}

func TestExistingWorkspaceStartBindsOnlyExplicitCurrentAttachments(t *testing.T) {
	attachment := v1.MessageAttachment{
		Type: "resource", AttachmentID: "current-attachment", Name: "current.txt", DeliveryMode: "path",
	}
	for _, test := range []struct {
		name        string
		attachments []v1.MessageAttachment
		wantBound   bool
	}{
		{name: "attachment-only runtime reuse", attachments: []v1.MessageAttachment{attachment}, wantBound: true},
		{name: "passive resume", wantBound: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := newMockRepository()
			task := &v1.Task{ID: "task-initial-attachments", WorkspaceID: "workspace-initial-attachments"}
			session := &models.TaskSession{
				ID: "session-initial-attachments", TaskID: task.ID,
				State: models.TaskSessionStateCreated, AgentProfileID: "profile-initial-attachments",
			}
			repo.sessions[session.ID] = cloneMockTaskSession(session)
			repo.executorsRunning[session.ID] = &models.ExecutorRunning{
				ID: "runtime-initial-attachments", TaskID: task.ID, SessionID: session.ID,
				Status: models.ExecutorRunningStatusPrepared, AgentExecutionID: "execution-initial-attachments",
			}
			started := make(chan struct{}, 1)
			var bindCalls atomic.Int32
			manager := &mockAgentManager{
				getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
					return "execution-initial-attachments", nil
				},
				bindInitialPromptInputFunc: func(_ context.Context, executionID, prompt string, attachments []v1.MessageAttachment) error {
					require.Equal(t, "execution-initial-attachments", executionID)
					require.Empty(t, prompt)
					require.Equal(t, test.attachments, attachments)
					bindCalls.Add(1)
					return nil
				},
				startAgentProcessFunc: func(context.Context, string) error {
					started <- struct{}{}
					return nil
				},
			}
			executor := newTestExecutor(t, manager, repo)
			request := &LaunchAgentRequest{
				TaskID: task.ID, WorkspaceID: task.WorkspaceID, SessionID: session.ID,
				Attachments: test.attachments,
			}

			_, err := executor.startAgentOnExistingWorkspaceWithRequest(
				context.Background(), task, session, "", true, "", request,
				nil, nil, nil, nil, nil, nil, false, session.State,
			)
			require.NoError(t, err)
			select {
			case <-started:
			case <-time.After(time.Second):
				t.Fatal("existing workspace did not start the agent")
			}
			if test.wantBound {
				require.EqualValues(t, 1, bindCalls.Load())
			} else {
				require.Zero(t, bindCalls.Load(), "passive resume must not bind prior startup metadata")
			}
		})
	}
}

type cancelledResumeStartupCase struct {
	name             string
	startErr         error
	currentAttemptID string
	wantCleanup      bool
}

type cancelledResumeStartupFixture struct {
	startEntered  chan struct{}
	releaseStart  chan struct{}
	releaseOnce   sync.Once
	cleanupCalled chan struct{}
	cleanupCalls  int
	processStops  int
	result        <-chan error
	cancel        context.CancelFunc
}

func TestCancelledResumeStartupDelegatesExactCleanup(t *testing.T) {
	cases := []cancelledResumeStartupCase{
		{name: "startup error after cancellation", startErr: errors.New("startup failed"), currentAttemptID: "attempt-current", wantCleanup: true},
		{name: "late startup success", currentAttemptID: "attempt-current", wantCleanup: true},
		{name: "stale attempt with reused execution", currentAttemptID: "attempt-successor"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { assertCancelledResumeStartupCleanup(t, tc) })
	}
}

func assertCancelledResumeStartupCleanup(t *testing.T, tc cancelledResumeStartupCase) {
	f := newCancelledResumeStartupFixture(t, tc)
	t.Cleanup(func() { f.cancelAndJoin(t) })
	select {
	case <-f.startEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("StartAgentProcess did not reach its barrier")
	}
	f.cancel()
	f.releaseOnce.Do(func() { close(f.releaseStart) })
	select {
	case <-f.result:
	case <-time.After(5 * time.Second):
		t.Fatal("cancelled startup worker did not return")
	}
	assertCancelledResumeCleanupOwnership(t, f, tc.wantCleanup)
}

func newCancelledResumeStartupFixture(t *testing.T, tc cancelledResumeStartupCase) *cancelledResumeStartupFixture {
	const taskID, sessionID, executionID, attemptID = "task-cancelled-start", "session-cancelled-start", "execution-reused", "attempt-current"
	f := &cancelledResumeStartupFixture{
		startEntered: make(chan struct{}), releaseStart: make(chan struct{}), cleanupCalled: make(chan struct{}, 1),
	}
	manager := &mockAgentManager{
		startAgentProcessFunc: func(context.Context, string) error {
			close(f.startEntered)
			<-f.releaseStart
			return tc.startErr
		},
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) { return executionID, nil },
		stopAgentWithReasonFunc:      func(context.Context, string, string, bool) error { f.processStops++; return nil },
	}
	repo := newMockRepository()
	repo.sessions[sessionID] = &models.TaskSession{
		ID: sessionID, TaskID: taskID, State: models.TaskSessionStateStarting, AgentExecutionID: executionID,
		Metadata: map[string]interface{}{models.SessionMetaKeyAgentStartAttemptID: tc.currentAttemptID},
	}
	exec := newTestExecutor(t, manager, repo)
	exec.SetOnCancelledResumeExecutionCleanup(func(
		_ context.Context, gotTaskID, gotSessionID, gotExecutionID, gotAttemptID string,
	) {
		if gotTaskID != taskID || gotSessionID != sessionID || gotExecutionID != executionID || gotAttemptID != attemptID {
			t.Errorf("cleanup identity = (%q, %q, %q, %q), want exact startup identity", gotTaskID, gotSessionID, gotExecutionID, gotAttemptID)
		}
		f.cleanupCalls++
		f.cleanupCalled <- struct{}{}
	})
	ctx, cancel := context.WithCancel(context.Background())
	f.cancel = cancel
	ctx = WithCancellableResumeContext(WithResumeAttemptID(ctx, attemptID))
	f.result = exec.runAgentProcessAsyncWithObservation(
		ctx, taskID, sessionID, executionID, "", func(context.Context) {}, false, true, attemptID,
	)
	return f
}

func (f *cancelledResumeStartupFixture) cancelAndJoin(t *testing.T) {
	t.Helper()
	f.cancel()
	f.releaseOnce.Do(func() { close(f.releaseStart) })
	select {
	case <-f.result:
	case <-time.After(5 * time.Second):
		t.Error("cancelled startup worker did not finish")
	}
}

func assertCancelledResumeCleanupOwnership(t *testing.T, f *cancelledResumeStartupFixture, wantCleanup bool) {
	t.Helper()
	if wantCleanup {
		select {
		case <-f.cleanupCalled:
		default:
			t.Fatal("current cancelled attempt did not delegate cleanup")
		}
		if f.cleanupCalls != 1 {
			t.Fatalf("cleanup callback calls = %d, want 1", f.cleanupCalls)
		}
	} else if f.cleanupCalls != 0 {
		t.Fatalf("stale attempt cleanup callback calls = %d, want 0", f.cleanupCalls)
	}
	if f.processStops != 0 {
		t.Fatalf("executor raw stop calls = %d, want callback-owned cleanup only", f.processStops)
	}
}

type runningStateRaceRepository struct{ *mockRepository }

func (r *runningStateRaceRepository) advanceToRunningAndReject(
	session *models.TaskSession,
	expected models.TaskSessionState,
) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	current := r.sessions[session.ID]
	if current == nil || current.State != expected {
		return false, nil
	}
	current = cloneMockTaskSession(current)
	current.State = models.TaskSessionStateRunning
	r.sessions[session.ID] = current
	return false, nil
}

func (r *runningStateRaceRepository) UpdateTaskSessionIfCurrentState(
	_ context.Context,
	session *models.TaskSession,
	expected models.TaskSessionState,
) (bool, error) {
	return r.advanceToRunningAndReject(session, expected)
}

func (r *runningStateRaceRepository) UpdateTaskSessionIfCurrentStateForLaunch(
	_ context.Context,
	session *models.TaskSession,
	expected models.TaskSessionState,
	_ string,
) (bool, error) {
	return r.advanceToRunningAndReject(session, expected)
}

func (r *runningStateRaceRepository) UpdateTaskSessionAgentStartAttemptIfCurrentStateForLaunch(
	_ context.Context,
	session *models.TaskSession,
	expected models.TaskSessionState,
	_ string,
) (bool, error) {
	return r.advanceToRunningAndReject(session, expected)
}

func TestSessionStartingRaceWithRunningStateReturnsBusy(t *testing.T) {
	repo := &runningStateRaceRepository{mockRepository: newMockRepository()}
	session := &models.TaskSession{ID: "session-race", TaskID: "task-race", State: models.TaskSessionStateWaitingForInput}
	repo.sessions[session.ID] = session
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	starting := cloneMockTaskSession(session)
	starting.State = models.TaskSessionStateStarting

	err := exec.updateSessionStarting(context.Background(), session.TaskID, starting, models.TaskSessionStateWaitingForInput, true)

	require.ErrorIs(t, err, ErrExecutionAlreadyRunning)
	require.ErrorIs(t, err, errSessionAdvancedToRunning)
}

func TestInitialAdmissionReceivesTheFinalHandoverPrompt(t *testing.T) {
	for _, existing := range []bool{false, true} {
		t.Run(fmt.Sprintf("existing_%t", existing), func(t *testing.T) {
			repo := newMockRepository()
			task := &v1.Task{ID: "task-handover", WorkspaceID: "workspace-handover"}
			repo.tasks[task.ID] = &models.Task{ID: task.ID}
			repo.sessions["prior-session"] = &models.TaskSession{ID: "prior-session", TaskID: task.ID}
			session := &models.TaskSession{ID: "new-session", TaskID: task.ID, AgentProfileID: "profile", State: models.TaskSessionStateCreated}
			repo.sessions[session.ID] = session
			if existing {
				repo.executorsRunning[session.ID] = &models.ExecutorRunning{ID: "runtime", TaskID: task.ID, SessionID: session.ID, AgentExecutionID: "execution", Status: models.ExecutorRunningStatusPrepared}
			}
			var dispatchedPrompt string
			manager := &mockAgentManager{
				getExecutionIDForSessionFunc: func(context.Context, string) (string, error) { return "execution", nil },
				setExecutionDescriptionFunc:  func(_ context.Context, _ string, prompt string) error { dispatchedPrompt = prompt; return nil },
				launchAgentFunc: func(_ context.Context, req *LaunchAgentRequest) (*LaunchAgentResponse, error) {
					dispatchedPrompt = req.TaskDescription
					return &LaunchAgentResponse{AgentExecutionID: "execution", Status: v1.AgentStatusStarting}, nil
				},
			}
			exec := newTestExecutor(t, manager, repo)
			admitted := false
			_, err := exec.LaunchPreparedSession(context.Background(), task, session.ID, LaunchOptions{
				AgentProfileID: "profile", Prompt: "original instruction", StartAgent: true,
				BeforeAgentStart: func(_ context.Context, executionID, prompt string) error {
					require.Equal(t, "execution", executionID)
					require.NotEqual(t, "original instruction", prompt, "sibling history must be included")
					require.Contains(t, prompt, "original instruction")
					require.Equal(t, dispatchedPrompt, prompt, "canonical admission must match the final runtime instruction")
					admitted = true
					return nil
				},
			})
			require.NoError(t, err)
			require.True(t, admitted)
		})
	}
}

type officeStartManager struct {
	*mockAgentManager
	bindings []string
}

func (m *officeStartManager) BindOfficeWake(_ context.Context, executionID, runID, turnID, prompt string) error {
	m.bindings = append(m.bindings, executionID+"/"+runID+"/"+turnID+"/"+prompt)
	return nil
}

func TestExistingWorkspaceStart_OnlyWinningOfficeWakeBinds(t *testing.T) {
	repo := newMockRepository()
	task := &v1.Task{ID: "task", WorkspaceID: "ws"}
	session := &models.TaskSession{ID: "session", TaskID: task.ID, AgentProfileID: "agent", State: models.TaskSessionStateWaitingForInput}
	repo.sessions[session.ID] = cloneMockTaskSession(session)
	started := make(chan struct{}, 1)
	manager := &officeStartManager{mockAgentManager: &mockAgentManager{
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) { return "exec", nil },
		startAgentProcessFunc:        func(context.Context, string) error { started <- struct{}{}; return nil },
		setExecutionDescriptionFunc: func(context.Context, string, string) error {
			t.Fatal("Office prompt written outside the winning start")
			return nil
		},
	}}
	exec := newTestExecutor(t, manager, repo)
	start := func(run string) error {
		snapshot := cloneMockTaskSession(session)
		req := &LaunchAgentRequest{TaskID: task.ID, SessionID: session.ID, WorkspaceID: task.WorkspaceID, CausingRunID: run, TurnID: "turn-" + run}
		_, err := exec.startAgentOnExistingWorkspaceWithRequest(t.Context(), task, snapshot, "prompt-"+run, true, McpModeOffice, req, nil, nil, nil, nil, nil, nil, false, snapshot.State, req.TurnID)
		return err
	}
	exec.onSessionStarting = func(context.Context, string, *models.TaskSession, models.TaskSessionState, bool) error {
		return errSessionAdvancedToRunning
	}
	require.ErrorIs(t, start("lost"), ErrExecutionAlreadyRunning)
	require.Empty(t, manager.bindings)
	exec.onSessionStarting = nil
	require.NoError(t, start("won"))
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("agent did not start")
	}
	require.Equal(t, []string{"exec/won/turn-won/prompt-won"}, manager.bindings)
}
