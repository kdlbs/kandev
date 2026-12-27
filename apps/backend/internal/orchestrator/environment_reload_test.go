package orchestrator

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

type reloadAgentManager struct {
	*mockAgentManager
	mu          sync.Mutex
	eligibility agentruntime.EnvironmentReloadEligibility
	pending     bool
	err         error
	reloads     []string
	// gate, when set, receives one value as each reload starts and then
	// blocks that reload until the test sends on it again.
	gate chan struct{}
}

func (m *reloadAgentManager) EnvironmentReloadEligibility(context.Context, string) agentruntime.EnvironmentReloadEligibility {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.eligibility
}

func (m *reloadAgentManager) EnvironmentReloadPending(context.Context, string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.pending, nil
}

func (m *reloadAgentManager) ReloadAgentEnvironment(_ context.Context, sessionID string) error {
	if m.gate != nil {
		m.gate <- struct{}{}
		<-m.gate
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reloads = append(m.reloads, sessionID)
	if m.err == nil {
		m.pending = false
	}
	return m.err
}

func (m *reloadAgentManager) reloadedSessions() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.reloads...)
}

type environmentReloadFixture struct {
	svc    *Service
	repo   *sqliterepo.Repository
	agents *reloadAgentManager
	steps  *mockStepGetter
	events *recordingEventBus
}

func newEnvironmentReloadFixture(t *testing.T) *environmentReloadFixture {
	t.Helper()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task1", "session1", "step1")
	seedExecutorRunning(t, repo, "session1", "task1", "execution1")
	setSessionState(t, context.Background(), repo, "session1", models.TaskSessionStateWaitingForInput)
	agents := &reloadAgentManager{
		mockAgentManager: &mockAgentManager{repoForExecutionLookup: repo},
		eligibility:      agentruntime.EnvironmentReloadAvailable,
		pending:          true,
	}
	steps := newQueueTestStepGetter("step1", "step2")
	svc := createTestServiceWithAgent(repo, steps, newMockTaskRepo(), agents)
	svc.turnService = &repoTurnService{repo: repo}
	events := &recordingEventBus{}
	svc.eventBus = events
	return &environmentReloadFixture{svc: svc, repo: repo, agents: agents, steps: steps, events: events}
}

func (f *environmentReloadFixture) sessionState(t *testing.T, sessionID string) models.TaskSessionState {
	t.Helper()
	session, err := f.repo.GetTaskSession(context.Background(), sessionID)
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	return session.State
}

func requireReloadCode(t *testing.T, err error, code string) {
	t.Helper()
	var reloadErr *EnvironmentReloadError
	if !errors.As(err, &reloadErr) || reloadErr.Code != code {
		t.Fatalf("reload err = %v, want code %q", err, code)
	}
}

func TestEnvironmentReloadAdmission(t *testing.T) {
	denied := errors.New("session control denied")
	cases := []struct {
		name        string
		setup       func(t *testing.T, f *environmentReloadFixture)
		executionID string
		code        string
		wantErr     error
	}{
		{name: "active turn", code: EnvironmentReloadCodeBusy, setup: func(t *testing.T, f *environmentReloadFixture) {
			setSessionState(t, context.Background(), f.repo, "session1", models.TaskSessionStateRunning)
		}},
		{name: "pending permission", code: EnvironmentReloadCodeBusy, setup: func(_ *testing.T, f *environmentReloadFixture) {
			f.agents.listPermissionsFunc = func(context.Context, string) ([]streams.PendingAgentPermission, error) {
				return []streams.PendingAgentPermission{{PendingID: "permission-1"}}, nil
			}
		}},
		{name: "pending clarification", code: EnvironmentReloadCodeBusy, setup: seedPendingClarification},
		{name: "queued message", code: EnvironmentReloadCodeBusy, setup: func(t *testing.T, f *environmentReloadFixture) {
			if _, err := f.svc.messageQueue.QueueMessage(context.Background(), "session1", "task1", "next", "", "user", false, nil); err != nil {
				t.Fatalf("queue message: %v", err)
			}
		}},
		{name: "outdated execution", executionID: "execution0", code: EnvironmentReloadCodeStaleView},
		{name: "not eligible", code: string(agentruntime.EnvironmentReloadCannotRestore), setup: func(_ *testing.T, f *environmentReloadFixture) {
			f.agents.eligibility = agentruntime.EnvironmentReloadCannotRestore
		}},
		{name: "nothing pending", code: EnvironmentReloadCodeNotPending, setup: func(_ *testing.T, f *environmentReloadFixture) {
			f.agents.pending = false
		}},
		{name: "unauthorized caller", wantErr: denied, setup: func(_ *testing.T, f *environmentReloadFixture) {
			f.svc.sessionControlCheck = func(context.Context, string) error { return denied }
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newEnvironmentReloadFixture(t)
			if tc.setup != nil {
				tc.setup(t, f)
			}
			before := f.sessionState(t, "session1")
			executionID := tc.executionID
			if executionID == "" {
				executionID = "execution1"
			}

			err := f.svc.RequestEnvironmentReload(context.Background(), "session1", executionID)

			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("reload err = %v, want %v", err, tc.wantErr)
				}
			} else {
				requireReloadCode(t, err, tc.code)
			}
			if reloads := f.agents.reloadedSessions(); len(reloads) != 0 {
				t.Fatalf("a refused request reloaded %v", reloads)
			}
			if state := f.sessionState(t, "session1"); state != before {
				t.Fatalf("session state = %s, want %s unchanged", state, before)
			}
		})
	}
}

func seedPendingClarification(t *testing.T, f *environmentReloadFixture) {
	t.Helper()
	ctx := context.Background()
	startedAt := time.Now().UTC().Add(-time.Minute)
	completedAt := startedAt.Add(time.Second)
	if err := f.repo.CreateTurn(ctx, &models.Turn{
		ID: "turn-1", TaskSessionID: "session1", TaskID: "task1", StartedAt: startedAt, CompletedAt: &completedAt,
	}); err != nil {
		t.Fatalf("create turn: %v", err)
	}
	if err := f.repo.CreateMessage(ctx, &models.Message{
		ID: "clarification-1", TaskSessionID: "session1", TaskID: "task1", TurnID: "turn-1",
		AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeClarificationRequest,
		Metadata:  map[string]interface{}{"pending_id": "pending-1", "question_id": "q1", "status": "pending"},
		CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("create clarification: %v", err)
	}
}

func TestEnvironmentReloadRunsOnce(t *testing.T) {
	f := newEnvironmentReloadFixture(t)
	f.agents.gate = make(chan struct{})
	ctx := context.Background()
	first := make(chan error, 1)
	go func() { first <- f.svc.RequestEnvironmentReload(ctx, "session1", "execution1") }()
	<-f.agents.gate

	requireReloadCode(t, f.svc.RequestEnvironmentReload(ctx, "session1", "execution1"), EnvironmentReloadCodeInProgress)
	if state := f.sessionState(t, "session1"); state != models.TaskSessionStateStarting {
		t.Fatalf("session state during reload = %s, want STARTING", state)
	}
	f.agents.gate <- struct{}{}
	if err := <-first; err != nil {
		t.Fatalf("first reload: %v", err)
	}
	f.agents.gate = nil

	requireReloadCode(t, f.svc.RequestEnvironmentReload(ctx, "session1", "execution1"), EnvironmentReloadCodeNotPending)
	if reloads := f.agents.reloadedSessions(); len(reloads) != 1 {
		t.Fatalf("reloads = %v, want exactly one", reloads)
	}
	if state := f.sessionState(t, "session1"); state != models.TaskSessionStateWaitingForInput {
		t.Fatalf("session state after reload = %s, want WAITING_FOR_INPUT", state)
	}
}

func TestEnvironmentReloadRejectsWhileResetClaimed(t *testing.T) {
	f := newEnvironmentReloadFixture(t)
	ctx := context.Background()
	if err := f.repo.CreateTaskResourceCleanupJob(ctx, &models.TaskResourceCleanupJob{
		ID: "reset-job", OperationID: "task-environment-reset:test", TaskID: "task1",
		Trigger: models.TaskResourceCleanupTriggerReconcile, State: models.TaskResourceCleanupStatePrepared,
		ResourceSnapshot: `{}`,
	}); err != nil {
		t.Fatalf("create cleanup job: %v", err)
	}

	requireReloadCode(t, f.svc.RequestEnvironmentReload(ctx, "session1", "execution1"), EnvironmentReloadCodeResetActive)

	if reloads := f.agents.reloadedSessions(); len(reloads) != 0 {
		t.Fatalf("reload ran during a claimed reset: %v", reloads)
	}
	if state := f.sessionState(t, "session1"); state != models.TaskSessionStateWaitingForInput {
		t.Fatalf("session state = %s, want WAITING_FOR_INPUT", state)
	}
}

// A reset claims the barrier of the task that owns the environment, which is
// not the session's own task when the environment was inherited.
func TestEnvironmentReloadRejectsWhileTheInheritedEnvironmentIsReset(t *testing.T) {
	f := newEnvironmentReloadFixture(t)
	ctx := context.Background()
	if err := f.repo.CreateTask(ctx, &models.Task{
		ID: "parent", WorkspaceID: "ws1", WorkflowID: "wf1", WorkflowStepID: "step1", Title: "Parent",
	}); err != nil {
		t.Fatalf("create parent task: %v", err)
	}
	if err := f.repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: "env-parent", TaskID: "parent", ExecutorType: string(models.ExecutorTypeWorktree), WorkspacePath: "/work/parent",
	}); err != nil {
		t.Fatalf("create environment: %v", err)
	}
	session, err := f.repo.GetTaskSession(ctx, "session1")
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	session.TaskEnvironmentID = "env-parent"
	if err := f.repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("bind session: %v", err)
	}
	if err := f.repo.CreateTaskResourceCleanupJob(ctx, &models.TaskResourceCleanupJob{
		ID: "reset-job", OperationID: "task-environment-reset:test", TaskID: "parent",
		Trigger: models.TaskResourceCleanupTriggerReconcile, State: models.TaskResourceCleanupStatePrepared,
		ResourceSnapshot: `{}`,
	}); err != nil {
		t.Fatalf("create cleanup job: %v", err)
	}

	requireReloadCode(t, f.svc.RequestEnvironmentReload(ctx, "session1", "execution1"), EnvironmentReloadCodeResetActive)

	if reloads := f.agents.reloadedSessions(); len(reloads) != 0 {
		t.Fatalf("reload ran while its environment was reset: %v", reloads)
	}
}

func TestEnvironmentReloadLeavesSiblingSession(t *testing.T) {
	f := newEnvironmentReloadFixture(t)
	ctx := context.Background()
	if err := f.repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session2", TaskID: "task1", State: models.TaskSessionStateWaitingForInput,
		StartedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("create sibling session: %v", err)
	}
	seedExecutorRunning(t, f.repo, "session2", "task1", "execution2")

	if err := f.svc.RequestEnvironmentReload(ctx, "session1", "execution1"); err != nil {
		t.Fatalf("reload: %v", err)
	}

	if reloads := f.agents.reloadedSessions(); len(reloads) != 1 || reloads[0] != "session1" {
		t.Fatalf("reloaded sessions = %v, want only session1", reloads)
	}
	if state := f.sessionState(t, "session2"); state != models.TaskSessionStateWaitingForInput {
		t.Fatalf("sibling state = %s, want WAITING_FOR_INPUT", state)
	}
	for _, recorded := range f.events.events {
		if data, ok := recorded.event.Data.(map[string]any); ok && data["session_id"] == "session2" {
			t.Fatalf("reload published %s for the sibling session", recorded.subject)
		}
	}
}

func TestEnvironmentReloadKeepsWorkflowStep(t *testing.T) {
	f := newEnvironmentReloadFixture(t)
	f.steps.steps["step1"] = &wfmodels.WorkflowStep{ID: "step1", WorkflowID: "wf1", Events: wfmodels.StepEvents{
		OnTurnComplete: []wfmodels.OnTurnCompleteAction{{
			Type: wfmodels.OnTurnCompleteMoveToStep, Config: map[string]interface{}{"step_id": "step2"},
		}},
	}}
	ctx := context.Background()

	if err := f.svc.RequestEnvironmentReload(ctx, "session1", "execution1"); err != nil {
		t.Fatalf("reload: %v", err)
	}

	task, err := f.repo.GetTask(ctx, "task1")
	if err != nil || task.WorkflowStepID != "step1" {
		t.Fatalf("task step = %q (%v), want step1", task.WorkflowStepID, err)
	}
	states := []string{}
	for _, recorded := range f.events.events {
		if data, ok := recorded.event.Data.(map[string]any); ok && recorded.event.Type == "session.environment_reload" {
			states = append(states, data["state"].(string))
		}
		switch recorded.event.Type {
		case "turn.completed", "task.moved", "agent.turn_failed":
			t.Fatalf("reload published %s", recorded.event.Type)
		}
	}
	if len(states) != 2 || states[0] != "running" || states[1] != "succeeded" {
		t.Fatalf("reload events = %v, want running then succeeded", states)
	}
}
