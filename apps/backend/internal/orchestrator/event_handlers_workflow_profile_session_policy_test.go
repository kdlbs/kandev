package orchestrator

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/messagequeue"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/watcher"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	sqliterepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	wfmodels "github.com/kdlbs/kandev/apps/backend/internal/workflow/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

type failParkIntentRepo struct {
	repoStore
	remover workflowProfileSwitchStopIntentRemover
	marker  workflowProfileSwitchStopIntentMarker
}

func (r failParkIntentRepo) SetSessionMetadataKey(context.Context, string, string, interface{}) error {
	return errors.New("parked switch metadata write failed")
}

func (r failParkIntentRepo) GetLatestTaskStepTransitionID(ctx context.Context, taskID string) (int64, error) {
	reader, ok := r.repoStore.(workflowStepTransitionReader)
	if !ok {
		return 0, errors.New("wrapped repository does not read workflow transitions")
	}
	return reader.GetLatestTaskStepTransitionID(ctx, taskID)
}

func (r failParkIntentRepo) RemoveSessionMetadataKeyIfStamp(ctx context.Context, sessionID, key, stamp string) (bool, error) {
	return r.remover.RemoveSessionMetadataKeyIfStamp(ctx, sessionID, key, stamp)
}

func (r failParkIntentRepo) SetSessionMetadataKeyIfStamp(ctx context.Context, sessionID, key, expectedStamp string, value interface{}) (bool, error) {
	return r.marker.SetSessionMetadataKeyIfStamp(ctx, sessionID, key, expectedStamp, value)
}

type terminalBeforeWorkflowRoutePromotionRepo struct {
	repoStore
	repo              *sqliterepo.Repository
	terminalSessionID string
}

func (r terminalBeforeWorkflowRoutePromotionRepo) GetLatestTaskStepTransitionID(ctx context.Context, taskID string) (int64, error) {
	return r.repo.GetLatestTaskStepTransitionID(ctx, taskID)
}

func (r terminalBeforeWorkflowRoutePromotionRepo) SetSessionPrimaryWithWorkflowSessionRouteIfNonterminal(
	ctx context.Context,
	sessionID string,
	route models.WorkflowSessionRoute,
) (bool, error) {
	if sessionID == r.terminalSessionID {
		if err := r.repo.UpdateTaskSessionState(ctx, sessionID, models.TaskSessionStateCompleted, "terminal before promotion"); err != nil {
			return false, err
		}
	}
	return r.repo.SetSessionPrimaryWithWorkflowSessionRouteIfNonterminal(ctx, sessionID, route)
}

type failProfileSwitchPromotionRepo struct {
	repoStore
	err error
}

func (r failProfileSwitchPromotionRepo) GetLatestTaskStepTransitionID(ctx context.Context, taskID string) (int64, error) {
	reader, ok := r.repoStore.(workflowStepTransitionReader)
	if !ok {
		return 0, errors.New("wrapped repository does not read workflow transitions")
	}
	return reader.GetLatestTaskStepTransitionID(ctx, taskID)
}

func (r failProfileSwitchPromotionRepo) SetSessionPrimary(context.Context, string) error {
	return r.err
}

func (r failProfileSwitchPromotionRepo) SetSessionPrimaryIfNonterminal(context.Context, string) (bool, error) {
	return false, r.err
}

type profileSwitchFixture struct {
	repo        *sqliterepo.Repository
	svc         *Service
	agentMgr    *mockAgentManager
	stepGetter  *mockStepGetter
	current     *models.TaskSession
	startPolicy models.WorkflowProfileSessionStartPolicy
	endPolicy   models.WorkflowProfileSessionEndPolicy
}

func newProfileSwitchFixture(t *testing.T, startPolicy models.WorkflowProfileSessionStartPolicy, endPolicy models.WorkflowProfileSessionEndPolicy) *profileSwitchFixture {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	now := time.Now().UTC()
	if err := repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws1", Name: "Test", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	if err := repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf1", WorkspaceID: "ws1", Name: "Workflow", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	if err := repo.CreateTask(ctx, &models.Task{
		ID: "t1", WorkspaceID: "ws1", WorkflowID: "wf1", WorkflowStepID: "step-a",
		Title: "Test", Description: "Test", State: v1.TaskStateInProgress, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("create task: %v", err)
	}
	if err := repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: "env-1", TaskID: "t1", ExecutorType: string(models.ExecutorTypeLocal), Status: models.TaskEnvironmentStatusReady,
	}); err != nil {
		t.Fatalf("create task environment: %v", err)
	}
	current := &models.TaskSession{
		ID: "session-a", TaskID: "t1", AgentProfileID: "profile-a", ExecutorID: "exec-local",
		ExecutorProfileID: "ep1", TaskEnvironmentID: "env-1", State: models.TaskSessionStateRunning,
		IsPrimary: true, StartedAt: now, UpdatedAt: now,
	}
	if err := repo.CreateTaskSession(ctx, current); err != nil {
		t.Fatalf("create current session: %v", err)
	}
	seedExecutorRunning(t, repo, current.ID, current.TaskID, "execution-a")
	running, err := repo.GetExecutorRunningBySessionID(ctx, current.ID)
	if err != nil {
		t.Fatalf("load current execution: %v", err)
	}
	running.ResumeToken = "acp-session-a"
	running.Resumable = true
	if err := repo.UpsertExecutorRunning(ctx, running); err != nil {
		t.Fatalf("persist current resume token: %v", err)
	}

	stepGetter := newMockStepGetter()
	stepGetter.workflowAgentProfileID = "profile-b"
	taskRepo := newMockTaskRepo()
	taskRepo.tasks["t1"] = &v1.Task{ID: "t1", WorkspaceID: "ws1", WorkflowID: "wf1", Title: "Test", Description: "Test", State: v1.TaskStateInProgress}
	agentMgr := &mockAgentManager{
		repoForExecutionLookup: repo,
		getExecutionIDForSessionFunc: func(_ context.Context, sessionID string) (string, error) {
			if sessionID == "session-a" {
				return "execution-a", nil
			}
			return "execution-b", nil
		},
		launchAgentFunc: func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			return &executor.LaunchAgentResponse{AgentExecutionID: "execution-" + req.AgentProfileID}, nil
		},
	}
	svc := createTestServiceWithScheduler(repo, stepGetter, taskRepo, agentMgr)
	svc.messageQueue = newAuthoritativeMemoryQueue(repo, svc.logger)
	return &profileSwitchFixture{
		repo: repo, stepGetter: stepGetter, current: current, agentMgr: agentMgr, startPolicy: startPolicy, endPolicy: endPolicy,
		svc: svc,
	}
}

func newParkedProfileSwitchEventFixture(t *testing.T) (*sqliterepo.Repository, *Service, string) {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "session-a", "step-destination")
	session, err := repo.GetTaskSession(ctx, "session-a")
	if err != nil {
		t.Fatalf("load session: %v", err)
	}
	session.State = models.TaskSessionStateWaitingForInput
	session.IsPrimary = false
	session.AgentProfileID = "profile-a"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("park session: %v", err)
	}
	if err := repo.SetSessionMetadataKey(ctx, session.ID, models.SessionMetaKeyWorkflowProfileSwitchStopIntent, models.WorkflowProfileSwitchStopIntent{
		ExecutionID: "execution-a",
		Stamp:       "stop-stamp-a",
	}); err != nil {
		t.Fatalf("seed stop intent: %v", err)
	}
	turnID := "turn-profile-switch"
	now := time.Now().UTC()
	if err := repo.CreateTurn(ctx, &models.Turn{
		ID: turnID, TaskID: "t1", TaskSessionID: session.ID,
		StartedAt: now, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("create active turn: %v", err)
	}

	taskRepo := newMockTaskRepo()
	taskRepo.tasks["t1"] = &v1.Task{ID: "t1", WorkspaceID: "ws1", WorkflowID: "wf1", State: v1.TaskStateInProgress}
	agentMgr := &mockAgentManager{repoForExecutionLookup: repo}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.turnService = &repoTurnService{repo: repo}
	return repo, svc, turnID
}

func TestSwitchSessionForStep_ReuseOnStartParkOnEnd(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	now := time.Now().UTC()

	if err := repo.CreateWorkspace(ctx, &models.Workspace{
		ID: "ws1", Name: "Test", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	if err := repo.CreateWorkflow(ctx, &models.Workflow{
		ID: "wf1", WorkspaceID: "ws1", Name: "Workflow", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	if err := repo.CreateTask(ctx, &models.Task{
		ID: "t1", WorkspaceID: "ws1", WorkflowID: "wf1", WorkflowStepID: "step-b",
		Title: "Test", Description: "Test", State: v1.TaskStateInProgress,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("create task: %v", err)
	}
	if err := repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: "env-1", TaskID: "t1", ExecutorType: string(models.ExecutorTypeLocal),
		Status: models.TaskEnvironmentStatusReady,
	}); err != nil {
		t.Fatalf("create task environment: %v", err)
	}

	current := &models.TaskSession{
		ID: "session-a", TaskID: "t1", AgentProfileID: "profile-a",
		ExecutorID: "exec-local", ExecutorProfileID: "ep1", TaskEnvironmentID: "env-1",
		State: models.TaskSessionStateRunning, IsPrimary: true,
		StartedAt: now, UpdatedAt: now,
	}
	if err := repo.CreateTaskSession(ctx, current); err != nil {
		t.Fatalf("create current session: %v", err)
	}
	seedExecutorRunning(t, repo, current.ID, current.TaskID, "execution-a")

	stepGetter := newMockStepGetter()
	stepGetter.workflowAgentProfileID = "profile-b"
	taskRepo := newMockTaskRepo()
	taskRepo.tasks["t1"] = &v1.Task{
		ID: "t1", WorkspaceID: "ws1", WorkflowID: "wf1", State: v1.TaskStateInProgress,
		Title: "Test", Description: "Test",
	}
	agentMgr := &mockAgentManager{
		repoForExecutionLookup: repo,
		launchAgentFunc: func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			return &executor.LaunchAgentResponse{AgentExecutionID: "execution-b"}, nil
		},
	}
	svc := createTestServiceWithScheduler(repo, stepGetter, taskRepo, agentMgr)
	step := &wfmodels.WorkflowStep{ID: "step-b", WorkflowID: "wf1", Position: 1, ProfileSessionStartPolicy: models.WorkflowProfileSessionStartPolicyReuse, ProfileSessionEndPolicy: models.WorkflowProfileSessionEndPolicyPark}

	selected, switched, err := svc.prepareWorkflowStepSession(ctx, "t1", current, step,
		&wfmodels.WorkflowStep{ID: "step-a", WorkflowID: "wf1", ProfileSessionEndPolicy: models.WorkflowProfileSessionEndPolicyPark},
	)
	if err != nil {
		t.Fatalf("prepareWorkflowStepSession: %v", err)
	}
	if !switched {
		t.Fatal("prepareWorkflowStepSession switched = false, want true")
	}
	if selected == nil || selected.ID == current.ID {
		t.Fatalf("selected session = %+v, want a new destination session", selected)
	}

	parked, err := repo.GetTaskSession(ctx, current.ID)
	if err != nil {
		t.Fatalf("reload parked session: %v", err)
	}
	if parked.State != models.TaskSessionStateWaitingForInput {
		t.Fatalf("parked session state = %s, want WAITING_FOR_INPUT", parked.State)
	}
	if parked.CompletedAt != nil {
		t.Fatal("parked session must not have CompletedAt")
	}
	if parked.IsPrimary {
		t.Fatal("parked session must not remain primary")
	}
	intent, ok := parked.Metadata["workflow_profile_switch_stop_intent"].(map[string]interface{})
	if !ok {
		t.Fatalf("parked session stop intent = %#v, want stamped metadata", parked.Metadata["workflow_profile_switch_stop_intent"])
	}
	if intent["execution_id"] != "execution-a" || intent["stamp"] == "" {
		t.Fatalf("parked stop intent = %#v, want execution-a and a non-empty stamp", intent)
	}

	agentMgr.mu.Lock()
	defer agentMgr.mu.Unlock()
	if len(agentMgr.stopAgentArgs) != 1 || agentMgr.stopAgentArgs[0].ExecutionID != "execution-a" {
		t.Fatalf("StopAgent calls = %+v, want execution-a", agentMgr.stopAgentArgs)
	}
}

func TestHandleAgentCompleted_ProfileSessionStopIntentSuppressesParkedSwitch(t *testing.T) {
	ctx := context.Background()
	repo, svc, turnID := newParkedProfileSwitchEventFixture(t)

	svc.handleAgentCompleted(ctx, watcher.AgentEventData{
		TaskID: "t1", SessionID: "session-a", AgentExecutionID: "execution-a",
	})

	turn, err := repo.GetTurn(ctx, turnID)
	if err != nil {
		t.Fatalf("reload turn: %v", err)
	}
	if turn.CompletedAt != nil {
		t.Fatal("parked-switch completion must not complete the source turn")
	}
	session, err := repo.GetTaskSession(ctx, "session-a")
	if err != nil {
		t.Fatalf("reload session: %v", err)
	}
	if session.State != models.TaskSessionStateWaitingForInput {
		t.Fatalf("session state = %s, want WAITING_FOR_INPUT", session.State)
	}
	intent, ok := workflowProfileSwitchStopIntentFromMetadata(session.Metadata)
	if !ok || !intent.Consumed {
		t.Fatalf("matching completion stop intent = %#v, want durable consumed tombstone", session.Metadata[models.SessionMetaKeyWorkflowProfileSwitchStopIntent])
	}
}

func TestHandleAgentStopped_ProfileSessionStopIntentSuppressesParkedSwitch(t *testing.T) {
	ctx := context.Background()
	repo, svc, turnID := newParkedProfileSwitchEventFixture(t)
	observer := &settlingBackgroundWorkObserver{}
	svc.SetBackgroundWorkObserver(observer)

	svc.handleAgentStopped(ctx, watcher.AgentEventData{
		TaskID: "t1", SessionID: "session-a", AgentExecutionID: "execution-a",
	})

	turn, err := repo.GetTurn(ctx, turnID)
	if err != nil {
		t.Fatalf("reload turn: %v", err)
	}
	if turn.CompletedAt != nil {
		t.Fatal("parked-switch stopped event must not complete the source turn")
	}
	session, err := repo.GetTaskSession(ctx, "session-a")
	if err != nil {
		t.Fatalf("reload session: %v", err)
	}
	if session.State != models.TaskSessionStateWaitingForInput {
		t.Fatalf("session state = %s, want WAITING_FOR_INPUT", session.State)
	}
	intent, ok := workflowProfileSwitchStopIntentFromMetadata(session.Metadata)
	if !ok || !intent.Consumed {
		t.Fatalf("matching stopped stop intent = %#v, want durable consumed tombstone", session.Metadata[models.SessionMetaKeyWorkflowProfileSwitchStopIntent])
	}
	if got := observer.settledSessions(); len(got) != 1 || got[0] != session.ID {
		t.Fatalf("settled background workloads = %v, want matching stopped session", got)
	}
}

// @covers AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.4
func TestHandleAgentFailed_ProfileSessionStopIntentSuppressesParkedSwitch(t *testing.T) {
	ctx := context.Background()
	repo, svc, turnID := newParkedProfileSwitchEventFixture(t)

	svc.handleAgentFailed(ctx, watcher.AgentEventData{
		TaskID: "t1", SessionID: "session-a", AgentExecutionID: "execution-a",
		ErrorMessage: "agent updates stream disconnected during profile switch",
	})

	turn, err := repo.GetTurn(ctx, turnID)
	if err != nil {
		t.Fatalf("reload turn: %v", err)
	}
	if turn.CompletedAt != nil {
		t.Fatal("parked-switch failure must not complete the source turn")
	}
	session, err := repo.GetTaskSession(ctx, "session-a")
	if err != nil {
		t.Fatalf("reload session: %v", err)
	}
	if session.State != models.TaskSessionStateWaitingForInput {
		t.Fatalf("session state = %s, want WAITING_FOR_INPUT", session.State)
	}
	intent, ok := workflowProfileSwitchStopIntentFromMetadata(session.Metadata)
	if !ok || !intent.Consumed {
		t.Fatalf("matching failure stop intent = %#v, want durable consumed tombstone", session.Metadata[models.SessionMetaKeyWorkflowProfileSwitchStopIntent])
	}
	messages, err := repo.ListMessages(ctx, session.ID)
	if err != nil {
		t.Fatalf("list parked session messages: %v", err)
	}
	if len(messages) != 0 {
		t.Fatalf("parked-switch failure messages = %d, want no user-visible recovery message", len(messages))
	}
}

func TestHandleAgentFailed_ProfileSessionStopIntentDoesNotConsumeForDifferentExecution(t *testing.T) {
	ctx := context.Background()
	repo, svc, _ := newParkedProfileSwitchEventFixture(t)

	svc.handleAgentFailed(ctx, watcher.AgentEventData{
		TaskID: "t1", SessionID: "session-a", AgentExecutionID: "execution-new",
		ErrorMessage: "stale execution stream disconnected",
	})

	session, err := repo.GetTaskSession(ctx, "session-a")
	if err != nil {
		t.Fatalf("reload session: %v", err)
	}
	intent, ok := workflowProfileSwitchStopIntentFromMetadata(session.Metadata)
	if !ok || intent.Consumed {
		t.Fatalf("stop intent after a different execution failed = %#v, want active intent", session.Metadata[models.SessionMetaKeyWorkflowProfileSwitchStopIntent])
	}
}

func TestHandleAgentCompleted_ProfileSessionStopIntentSuppressesParkedSwitchAfterRestart(t *testing.T) {
	ctx := context.Background()
	repo, svc, turnID := newParkedProfileSwitchEventFixture(t)
	event := watcher.AgentEventData{
		TaskID: "t1", SessionID: "session-a", AgentExecutionID: "execution-a",
	}

	svc.handleAgentCompleted(ctx, event)

	// A new Service has no in-memory duplicate marker. The persisted consumed
	// tombstone must still suppress a delayed callback after a restart.
	taskRepo := newMockTaskRepo()
	taskRepo.tasks["t1"] = &v1.Task{ID: "t1", WorkspaceID: "ws1", WorkflowID: "wf1", State: v1.TaskStateInProgress}
	svcAfterRestart := createTestServiceWithScheduler(
		repo,
		newMockStepGetter(),
		taskRepo,
		&mockAgentManager{repoForExecutionLookup: repo},
	)
	svcAfterRestart.turnService = &repoTurnService{repo: repo}
	svcAfterRestart.handleAgentCompleted(ctx, event)

	turn, err := repo.GetTurn(ctx, turnID)
	if err != nil {
		t.Fatalf("reload turn: %v", err)
	}
	if turn.CompletedAt != nil {
		t.Fatal("delayed completion after restart must not complete the source turn")
	}
	session, err := repo.GetTaskSession(ctx, event.SessionID)
	if err != nil {
		t.Fatalf("reload session: %v", err)
	}
	intent, ok := workflowProfileSwitchStopIntentFromMetadata(session.Metadata)
	if !ok || !intent.Consumed {
		t.Fatalf("restart stop intent = %#v, want durable consumed tombstone", session.Metadata[models.SessionMetaKeyWorkflowProfileSwitchStopIntent])
	}
}

func TestHandleAgentCompleted_ProfileSessionStopIntentAllowsDifferentExecution(t *testing.T) {
	ctx := context.Background()
	repo, svc, turnID := newParkedProfileSwitchEventFixture(t)

	svc.handleAgentCompleted(ctx, watcher.AgentEventData{
		TaskID: "t1", SessionID: "session-a", AgentExecutionID: "execution-new",
	})

	turn, err := repo.GetTurn(ctx, turnID)
	if err != nil {
		t.Fatalf("reload turn: %v", err)
	}
	if turn.CompletedAt == nil {
		t.Fatal("completion from a different execution must remain eligible for normal turn completion")
	}
	session, err := repo.GetTaskSession(ctx, "session-a")
	if err != nil {
		t.Fatalf("reload session: %v", err)
	}
	if _, ok := session.Metadata[models.SessionMetaKeyWorkflowProfileSwitchStopIntent]; !ok {
		t.Fatal("different execution must not consume the parked-switch stop intent")
	}
}

func TestParkSessionForProfileSwitch_RejectsNaturalCompletionBeforeClaim(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	event := watcher.AgentEventData{
		TaskID:           "t1",
		SessionID:        fixture.current.ID,
		AgentExecutionID: "execution-a",
	}

	// The natural terminal callback wins the shared session guard before the
	// profile-switch path starts its park claim. The callback records the exact
	// execution as terminal; the later claim must not turn that completed
	// conversation into a reusable parked session.
	fixture.svc.handleAgentCompleted(ctx, event)

	parked, err := fixture.svc.parkSessionForProfileSwitch(ctx, "t1", fixture.current)
	if err == nil {
		t.Fatal("park after natural completion error = nil, want terminal execution rejection")
	}
	if parked {
		t.Fatal("park after natural completion = true, want false")
	}

	session, err := fixture.repo.GetTaskSession(ctx, fixture.current.ID)
	if err != nil {
		t.Fatalf("reload source session: %v", err)
	}
	if _, ok := workflowProfileSwitchStopIntentFromMetadata(session.Metadata); ok {
		t.Fatal("natural completion before park claim must not leave a stop intent")
	}
	fixture.agentMgr.mu.Lock()
	defer fixture.agentMgr.mu.Unlock()
	if len(fixture.agentMgr.stopAgentArgs) != 0 {
		t.Fatalf("StopAgent calls after rejected park = %+v, want none", fixture.agentMgr.stopAgentArgs)
	}
}

func TestParkSessionForProfileSwitch_DelayedTerminalEventsConsumeClaim(t *testing.T) {
	tests := []struct {
		name   string
		handle func(*Service, context.Context, watcher.AgentEventData)
	}{
		{name: "completed", handle: (*Service).handleAgentCompleted},
		{name: "stopped", handle: (*Service).handleAgentStopped},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
			event := watcher.AgentEventData{
				TaskID:           "t1",
				SessionID:        fixture.current.ID,
				AgentExecutionID: "execution-a",
			}

			// Hold the same guard used by the park claim. The terminal callback
			// can register its waiter, but it cannot inspect or mutate the
			// session until the park claim has committed.
			guard, release := fixture.svc.acquireCancelInFlightGuard(fixture.current.ID)
			guard.Lock()
			guardHeld := true
			t.Cleanup(func() {
				if guardHeld {
					guard.Unlock()
					release()
				}
			})

			eventDone := make(chan struct{})
			go func() {
				tt.handle(fixture.svc, ctx, event)
				close(eventDone)
			}()
			coordinatorStopWaitForGuardRefs(t, fixture.svc, fixture.current.ID, 2)

			parked, _, err := fixture.svc.parkSessionForProfileSwitchClaimLocked(
				withWorkflowProfileSwitchGuardHeld(ctx, fixture.current.ID, ""),
				"t1",
				fixture.current,
			)
			if err != nil {
				t.Fatalf("park before delayed %s event: %v", tt.name, err)
			}
			if !parked {
				t.Fatalf("park before delayed %s event = false, want true", tt.name)
			}
			if !fixture.svc.hasExecutionTeardownOwner(fixture.current.ID, event.AgentExecutionID) {
				t.Fatalf("park before delayed %s event did not claim exact execution teardown ownership", tt.name)
			}

			guard.Unlock()
			guardHeld = false
			release()
			coordinatorStopAwaitSignal(t, eventDone, "delayed "+tt.name+" event")
			require.Eventually(t, func() bool {
				session, err := fixture.repo.GetTaskSession(ctx, fixture.current.ID)
				if err != nil {
					return false
				}
				intent, ok := workflowProfileSwitchStopIntentFromMetadata(session.Metadata)
				return ok && intent.Consumed
			}, 2*time.Second, 10*time.Millisecond, "delayed %s event did not consume the stop intent", tt.name)

			session, err := fixture.repo.GetTaskSession(ctx, fixture.current.ID)
			if err != nil {
				t.Fatalf("reload parked session: %v", err)
			}
			if session.State != models.TaskSessionStateWaitingForInput {
				t.Fatalf("session state after delayed %s event = %s, want WAITING_FOR_INPUT", tt.name, session.State)
			}
			intent, ok := workflowProfileSwitchStopIntentFromMetadata(session.Metadata)
			if !ok || !intent.Consumed {
				t.Fatalf("stop intent after delayed %s event = %#v, want consumed durable tombstone", tt.name, session.Metadata[models.SessionMetaKeyWorkflowProfileSwitchStopIntent])
			}
		})
	}
}

func TestParkSessionForProfileSwitch_StopsAfterReleasingGuard(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	event := watcher.AgentEventData{
		TaskID:           "t1",
		SessionID:        fixture.current.ID,
		AgentExecutionID: "execution-a",
	}
	fixture.agentMgr.stopAgentFunc = func(stopCtx context.Context, _ string, _ bool) error {
		// The lifecycle manager may synchronously publish the stopped event from
		// StopAgent. Calling the real handler here proves the park claim does not
		// hold its guard across runtime teardown.
		fixture.svc.handleAgentStopped(stopCtx, event)
		return nil
	}

	type parkResult struct {
		parked bool
		err    error
	}
	resultCh := make(chan parkResult, 1)
	go func() {
		parked, err := fixture.svc.parkSessionForProfileSwitch(ctx, "t1", fixture.current)
		resultCh <- parkResult{parked: parked, err: err}
	}()

	select {
	case result := <-resultCh:
		if result.err != nil {
			t.Fatalf("park with synchronous stopped callback: %v", result.err)
		}
		if !result.parked {
			t.Fatal("park with synchronous stopped callback = false, want true")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("park remained blocked while StopAgent delivered a synchronous stopped callback")
	}

	session, err := fixture.repo.GetTaskSession(ctx, fixture.current.ID)
	if err != nil {
		t.Fatalf("reload stopped session: %v", err)
	}
	intent, ok := workflowProfileSwitchStopIntentFromMetadata(session.Metadata)
	if !ok || !intent.Consumed {
		t.Fatalf("stop intent after synchronous stopped callback = %#v, want consumed durable tombstone", session.Metadata[models.SessionMetaKeyWorkflowProfileSwitchStopIntent])
	}
}

func TestSwitchSessionForStep_ReuseOnStartParkOnEndRoundTrip(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	stepB := &wfmodels.WorkflowStep{ID: "step-b", WorkflowID: "wf1", Position: 1, ProfileSessionStartPolicy: fixture.startPolicy, ProfileSessionEndPolicy: fixture.endPolicy}
	commitProfileSwitchEntry(t, fixture, stepB.ID)

	profileB, switched, err := fixture.svc.prepareWorkflowStepSession(ctx, "t1", fixture.current, stepB,
		&wfmodels.WorkflowStep{ID: "step-a", WorkflowID: "wf1", ProfileSessionEndPolicy: fixture.endPolicy},
	)
	if err != nil {
		t.Fatalf("switch to profile-b: %v", err)
	}
	if !switched || profileB == nil || profileB.ID == fixture.current.ID {
		t.Fatalf("profile-b selection = session=%+v switched=%t, want new session", profileB, switched)
	}
	originalA, err := fixture.repo.GetTaskSession(ctx, fixture.current.ID)
	if err != nil {
		t.Fatalf("reload parked profile-a session: %v", err)
	}
	if originalA.State != models.TaskSessionStateWaitingForInput || originalA.CompletedAt != nil {
		t.Fatalf("profile-a after first switch = state %s completed_at %v, want parked", originalA.State, originalA.CompletedAt)
	}
	runningA, err := fixture.repo.GetExecutorRunningBySessionID(ctx, fixture.current.ID)
	if err != nil {
		t.Fatalf("reload profile-a runtime: %v", err)
	}
	if runningA.ResumeToken != "acp-session-a" {
		t.Fatalf("profile-a resume token = %q, want preserved provider identity", runningA.ResumeToken)
	}

	fixture.stepGetter.workflowAgentProfileID = "profile-a"
	stepA := &wfmodels.WorkflowStep{ID: "step-a", WorkflowID: "wf1", Position: 2, ProfileSessionStartPolicy: fixture.startPolicy, ProfileSessionEndPolicy: fixture.endPolicy}
	commitProfileSwitchEntry(t, fixture, stepA.ID)
	profileA, switched, err := fixture.svc.prepareWorkflowStepSession(ctx, "t1", profileB, stepA,
		&wfmodels.WorkflowStep{ID: "step-b", WorkflowID: "wf1", ProfileSessionEndPolicy: fixture.endPolicy},
	)
	if err != nil {
		t.Fatalf("switch back to profile-a: %v", err)
	}
	if !switched || profileA == nil || profileA.ID != fixture.current.ID {
		t.Fatalf("profile-a re-entry = session=%+v switched=%t, want original session %q", profileA, switched, fixture.current.ID)
	}

	sessions, err := fixture.repo.ListTaskSessions(ctx, "t1")
	if err != nil {
		t.Fatalf("list round-trip sessions: %v", err)
	}
	if len(sessions) != 2 {
		t.Fatalf("round-trip session count = %d, want 2", len(sessions))
	}
	activeA, err := fixture.repo.GetTaskSession(ctx, fixture.current.ID)
	if err != nil {
		t.Fatalf("reload active profile-a session: %v", err)
	}
	if !activeA.IsPrimary || activeA.State != models.TaskSessionStateWaitingForInput {
		t.Fatalf("active profile-a session = primary %t state %s, want primary waiting", activeA.IsPrimary, activeA.State)
	}
	parkedB, err := fixture.repo.GetTaskSession(ctx, profileB.ID)
	if err != nil {
		t.Fatalf("reload parked profile-b session: %v", err)
	}
	if parkedB.IsPrimary || parkedB.State != models.TaskSessionStateWaitingForInput {
		t.Fatalf("parked profile-b session = primary %t state %s, want nonprimary waiting", parkedB.IsPrimary, parkedB.State)
	}
}

// TestPrepareWorkflowStepSession_QAToPRDoesNotReuseSolRuntime verifies that a
// completion-driven QA to PR transition owns a new exact-profile session.
// The source session's runtime model and ACP resume identity must never become
// PR launch state merely because the workflow transition is immediate.
func TestPrepareWorkflowStepSession_QAToPRDoesNotReuseSolRuntime(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyNew, models.WorkflowProfileSessionEndPolicyPark)

	fixture.current.AgentProfileID = "qa-sol-profile"
	fixture.current.AgentProfileSnapshot = map[string]interface{}{"model": "gpt-5.6-sol"}
	fixture.current.Metadata = map[string]interface{}{
		models.SessionMetaKeyRuntimeConfig: models.SessionRuntimeConfig{Model: "gpt-5.6-sol"},
	}
	require.NoError(t, fixture.repo.UpdateTaskSession(ctx, fixture.current))

	qaRuntime, err := fixture.repo.GetExecutorRunningBySessionID(ctx, fixture.current.ID)
	require.NoError(t, err)
	qaRuntime.ResumeToken = "qa-sol-acp-token"
	require.NoError(t, fixture.repo.UpsertExecutorRunning(ctx, qaRuntime))

	prStep := &wfmodels.WorkflowStep{
		ID:                        "step-pr",
		WorkflowID:                "wf1",
		AgentProfileID:            "pr-gpt-5.4-profile",
		ProfileSessionStartPolicy: models.WorkflowProfileSessionStartPolicyNew,
	}
	qaStep := &wfmodels.WorkflowStep{
		ID: "step-qa", WorkflowID: "wf1", AgentProfileID: "qa-sol-profile",
		ProfileSessionEndPolicy: models.WorkflowProfileSessionEndPolicyPark,
	}

	commitProfileSwitchEntry(t, fixture, prStep.ID)
	prSession, switched, err := fixture.svc.prepareWorkflowStepSession(ctx, "t1", fixture.current, prStep, qaStep)
	require.NoError(t, err)
	require.True(t, switched)
	require.NotNil(t, prSession)
	require.NotEqual(t, fixture.current.ID, prSession.ID)
	require.Equal(t, "pr-gpt-5.4-profile", prSession.AgentProfileID)
	require.Empty(t, prSession.AgentProfileSnapshot["model"])
	_, inheritedRuntime := models.LoadSessionRuntimeConfig(prSession.Metadata)
	require.False(t, inheritedRuntime)

	qaSession, err := fixture.repo.GetTaskSession(ctx, fixture.current.ID)
	require.NoError(t, err)
	require.False(t, qaSession.IsPrimary)
	require.Equal(t, "gpt-5.6-sol", qaSession.AgentProfileSnapshot["model"])

	_, err = fixture.repo.GetExecutorRunningBySessionID(ctx, prSession.ID)
	require.Error(t, err, "the destination must not inherit the QA ACP resume identity before launch")
}

// TestPrepareWorkflowStepSession_HumanQAToWorkReplacesExactProfileRuntimeOverride
// covers a parked primary whose profile ID is already the Work profile but
// whose prior Human-QA turn persisted a different runtime model. Entering an
// exact Work lane must create a clean session before any auto-start prompt can
// resume that stale ACP identity.
func TestPrepareWorkflowStepSession_HumanQAToWorkReplacesExactProfileRuntimeOverride(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	fixture.agentMgr.resolveProfileInfo = &executor.AgentProfileInfo{
		Model: "gpt-5.6-terra", RequireExactModel: true,
	}
	fixture.current.AgentProfileID = "terra-work-profile"
	fixture.current.AgentProfileSnapshot = map[string]interface{}{"model": "gpt-5.6-terra"}
	fixture.current.Metadata = map[string]interface{}{
		models.SessionMetaKeyRuntimeConfig: models.SessionRuntimeConfig{Model: "gpt-5.6-luna"},
	}
	require.NoError(t, fixture.repo.UpdateTaskSession(ctx, fixture.current))

	workStep := &wfmodels.WorkflowStep{
		ID:                        "step-work",
		WorkflowID:                "wf1",
		AgentProfileID:            "terra-work-profile",
		ProfileSessionStartPolicy: models.WorkflowProfileSessionStartPolicyReuse,
	}
	humanQAStep := &wfmodels.WorkflowStep{
		ID: "step-human-qa", WorkflowID: "wf1", AgentProfileID: "terra-work-profile",
		ProfileSessionEndPolicy: models.WorkflowProfileSessionEndPolicyPark,
	}

	commitProfileSwitchEntry(t, fixture, workStep.ID)
	workSession, switched, err := fixture.svc.prepareWorkflowStepSession(ctx, "t1", fixture.current, workStep, humanQAStep)
	require.NoError(t, err)
	require.True(t, switched)
	require.NotNil(t, workSession)
	require.NotEqual(t, fixture.current.ID, workSession.ID)
	require.Equal(t, "terra-work-profile", workSession.AgentProfileID)
	_, inheritedRuntime := models.LoadSessionRuntimeConfig(workSession.Metadata)
	require.False(t, inheritedRuntime, "a Work launch must not inherit Human-QA's Luna runtime model")

	previous, err := fixture.repo.GetTaskSession(ctx, fixture.current.ID)
	require.NoError(t, err)
	require.False(t, previous.IsPrimary)
}

func TestPrepareWorkflowStepSession_ExactProfileModelMismatchDoesNotReuseWhenProfileLookupFails(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	fixture.agentMgr.resolveProfileErr = errors.New("agent profile lookup failed")
	fixture.current.AgentProfileID = "terra-work-profile"
	fixture.current.Metadata = map[string]interface{}{
		models.SessionMetaKeyRuntimeConfig: models.SessionRuntimeConfig{Model: "gpt-5.6-luna"},
	}
	require.NoError(t, fixture.repo.UpdateTaskSession(ctx, fixture.current))

	workStep := &wfmodels.WorkflowStep{ID: "step-work", WorkflowID: "wf1", AgentProfileID: "terra-work-profile"}
	humanQAStep := &wfmodels.WorkflowStep{ID: "step-human-qa", WorkflowID: "wf1", AgentProfileID: "terra-work-profile"}

	_, switched, err := fixture.svc.prepareWorkflowStepSession(ctx, "t1", fixture.current, workStep, humanQAStep)
	require.ErrorContains(t, err, "resolve exact workflow profile")
	require.False(t, switched)

	stored, err := fixture.repo.GetTaskSession(ctx, fixture.current.ID)
	require.NoError(t, err)
	require.True(t, stored.IsPrimary)
	require.Equal(t, models.TaskSessionStateRunning, stored.State)
}

func TestPrepareWorkflowStepSession_ExactProfileDoesNotPromoteParkedMismatchedRuntime(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	fixture.agentMgr.resolveProfileInfo = &executor.AgentProfileInfo{Model: "gpt-5.6-terra", RequireExactModel: true}

	parked := &models.TaskSession{
		ID: "session-parked-terra", TaskID: "t1", AgentProfileID: "terra-work-profile",
		ExecutorID: "exec-local", ExecutorProfileID: "ep1", TaskEnvironmentID: "env-1",
		State: models.TaskSessionStateWaitingForInput, StartedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
		Metadata: map[string]interface{}{
			models.SessionMetaKeyRuntimeConfig: models.SessionRuntimeConfig{Model: "gpt-5.6-luna"},
		},
	}
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, parked))
	seedExecutorRunning(t, fixture.repo, parked.ID, parked.TaskID, "execution-parked-terra")
	parkedRuntime, err := fixture.repo.GetExecutorRunningBySessionID(ctx, parked.ID)
	require.NoError(t, err)
	parkedRuntime.ResumeToken = "stale-luna-acp-token"
	require.NoError(t, fixture.repo.UpsertExecutorRunning(ctx, parkedRuntime))

	workStep := &wfmodels.WorkflowStep{
		ID: "step-work", WorkflowID: "wf1", AgentProfileID: "terra-work-profile",
		ProfileSessionStartPolicy: models.WorkflowProfileSessionStartPolicyReuse,
	}
	qaStep := &wfmodels.WorkflowStep{
		ID: "step-qa", WorkflowID: "wf1", AgentProfileID: "qa-profile",
		ProfileSessionEndPolicy: models.WorkflowProfileSessionEndPolicyPark,
	}

	commitProfileSwitchEntry(t, fixture, workStep.ID)
	workSession, switched, err := fixture.svc.prepareWorkflowStepSession(ctx, "t1", fixture.current, workStep, qaStep)
	require.NoError(t, err)
	require.True(t, switched)
	require.NotNil(t, workSession)
	require.NotEqual(t, parked.ID, workSession.ID, "a parked ACP session with a mismatched runtime model must not be promoted")
	require.Equal(t, "terra-work-profile", workSession.AgentProfileID)
	_, inheritedRuntime := models.LoadSessionRuntimeConfig(workSession.Metadata)
	require.False(t, inheritedRuntime, "the fresh session must not inherit the parked ACP runtime model")

	storedParked, err := fixture.repo.GetTaskSession(ctx, parked.ID)
	require.NoError(t, err)
	require.False(t, storedParked.IsPrimary, "the stale parked session must remain unpromoted")
	storedRuntime, err := fixture.repo.GetExecutorRunningBySessionID(ctx, parked.ID)
	require.NoError(t, err)
	require.Equal(t, "stale-luna-acp-token", storedRuntime.ResumeToken, "the stale ACP identity must not be selected for the new step")
}

func TestPrepareWorkflowStepSession_HumanQAToWorkKeepsAuthorizedFallbackSession(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	fixture.agentMgr.resolveProfileInfo = &executor.AgentProfileInfo{
		Model: "gpt-5.6-terra", FallbackModel: "gpt-5.6-luna",
	}
	fixture.current.AgentProfileID = "terra-with-luna-fallback"
	fixture.current.Metadata = map[string]interface{}{
		models.SessionMetaKeyRuntimeConfig: models.SessionRuntimeConfig{Model: "gpt-5.6-luna"},
	}
	require.NoError(t, fixture.repo.UpdateTaskSession(ctx, fixture.current))

	workStep := &wfmodels.WorkflowStep{
		ID: "step-work", WorkflowID: "wf1", AgentProfileID: "terra-with-luna-fallback",
	}
	humanQAStep := &wfmodels.WorkflowStep{ID: "step-human-qa", WorkflowID: "wf1"}

	workSession, switched, err := fixture.svc.prepareWorkflowStepSession(ctx, "t1", fixture.current, workStep, humanQAStep)
	require.NoError(t, err)
	require.False(t, switched)
	require.Equal(t, fixture.current.ID, workSession.ID)
}

func TestPrepareWorkflowStepSession_FallbackProfileDoesNotReuseUnauthorizedRuntime(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	fixture.agentMgr.resolveProfileInfo = &executor.AgentProfileInfo{
		Model: "gpt-5.6-terra", FallbackModel: "gpt-5.6-luna", RequireExactModel: true,
	}

	parked := &models.TaskSession{
		ID: "session-parked-terra", TaskID: "t1", AgentProfileID: "terra-with-luna-fallback",
		ExecutorID: "exec-local", ExecutorProfileID: "ep1", TaskEnvironmentID: "env-1",
		State: models.TaskSessionStateWaitingForInput, StartedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
		Metadata: map[string]interface{}{
			models.SessionMetaKeyRuntimeConfig: models.SessionRuntimeConfig{Model: "gpt-5.6-sol"},
		},
	}
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, parked))
	seedExecutorRunning(t, fixture.repo, parked.ID, parked.TaskID, "execution-parked-terra")

	workStep := &wfmodels.WorkflowStep{
		ID: "step-work", WorkflowID: "wf1", AgentProfileID: "terra-with-luna-fallback",
		ProfileSessionStartPolicy: models.WorkflowProfileSessionStartPolicyReuse,
	}
	qaStep := &wfmodels.WorkflowStep{
		ID: "step-qa", WorkflowID: "wf1", AgentProfileID: "qa-profile",
		ProfileSessionEndPolicy: models.WorkflowProfileSessionEndPolicyPark,
	}

	commitProfileSwitchEntry(t, fixture, workStep.ID)
	workSession, switched, err := fixture.svc.prepareWorkflowStepSession(ctx, "t1", fixture.current, workStep, qaStep)
	require.NoError(t, err)
	require.True(t, switched)
	require.NotNil(t, workSession)
	require.NotEqual(t, parked.ID, workSession.ID, "a parked ACP session with an unauthorized runtime model must not be promoted")
	require.Equal(t, "terra-with-luna-fallback", workSession.AgentProfileID)

	storedParked, err := fixture.repo.GetTaskSession(ctx, parked.ID)
	require.NoError(t, err)
	require.False(t, storedParked.IsPrimary, "the stale parked session must remain unpromoted")
}

func TestSwitchSessionForStep_NewOnStartParkOnEndRoundTrip(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyNew, models.WorkflowProfileSessionEndPolicyPark)
	stepB := &wfmodels.WorkflowStep{ID: "step-b", WorkflowID: "wf1", Position: 1, ProfileSessionStartPolicy: fixture.startPolicy, ProfileSessionEndPolicy: fixture.endPolicy}
	commitProfileSwitchEntry(t, fixture, stepB.ID)

	profileB, switched, err := fixture.svc.prepareWorkflowStepSession(ctx, "t1", fixture.current, stepB,
		&wfmodels.WorkflowStep{ID: "step-a", WorkflowID: "wf1", ProfileSessionEndPolicy: fixture.endPolicy},
	)
	if err != nil {
		t.Fatalf("switch to profile-b: %v", err)
	}
	if !switched || profileB == nil || profileB.ID == fixture.current.ID {
		t.Fatalf("profile-b selection = session=%+v switched=%t, want new session", profileB, switched)
	}

	fixture.stepGetter.workflowAgentProfileID = "profile-a"
	stepA := &wfmodels.WorkflowStep{ID: "step-a", WorkflowID: "wf1", Position: 2, ProfileSessionStartPolicy: fixture.startPolicy, ProfileSessionEndPolicy: fixture.endPolicy}
	commitProfileSwitchEntry(t, fixture, stepA.ID)
	profileA, switched, err := fixture.svc.prepareWorkflowStepSession(ctx, "t1", profileB, stepA,
		&wfmodels.WorkflowStep{ID: "step-b", WorkflowID: "wf1", ProfileSessionEndPolicy: fixture.endPolicy},
	)
	if err != nil {
		t.Fatalf("switch back to profile-a: %v", err)
	}
	if !switched || profileA == nil || profileA.ID == fixture.current.ID {
		t.Fatalf("profile-a re-entry = session=%+v switched=%t, want fresh session", profileA, switched)
	}

	sessions, err := fixture.repo.ListTaskSessions(ctx, "t1")
	if err != nil {
		t.Fatalf("list round-trip sessions: %v", err)
	}
	if len(sessions) != 3 {
		t.Fatalf("round-trip session count = %d, want 3", len(sessions))
	}
	freshA, err := fixture.repo.GetTaskSession(ctx, profileA.ID)
	if err != nil {
		t.Fatalf("reload fresh profile-a session: %v", err)
	}
	if !freshA.IsPrimary || freshA.AgentProfileID != "profile-a" {
		t.Fatalf("fresh profile-a session = primary %t profile %q, want primary profile-a", freshA.IsPrimary, freshA.AgentProfileID)
	}
	originalA, err := fixture.repo.GetTaskSession(ctx, fixture.current.ID)
	if err != nil {
		t.Fatalf("reload original profile-a session: %v", err)
	}
	if originalA.State != models.TaskSessionStateWaitingForInput || originalA.IsPrimary {
		t.Fatalf("original profile-a session = state %s primary %t, want parked nonprimary", originalA.State, originalA.IsPrimary)
	}
}

func TestSwitchSessionForStep_UsesDestinationStartAndSourceEndIndependently(t *testing.T) {
	tests := []struct {
		name            string
		startPolicy     models.WorkflowProfileSessionStartPolicy
		endPolicy       models.WorkflowProfileSessionEndPolicy
		wantSourceState models.TaskSessionState
		wantExistingID  bool
	}{
		{
			name:            "reuse and complete",
			startPolicy:     models.WorkflowProfileSessionStartPolicyReuse,
			endPolicy:       models.WorkflowProfileSessionEndPolicyComplete,
			wantSourceState: models.TaskSessionStateCompleted,
			wantExistingID:  true,
		},
		{
			name:            "reuse and park",
			startPolicy:     models.WorkflowProfileSessionStartPolicyReuse,
			endPolicy:       models.WorkflowProfileSessionEndPolicyPark,
			wantSourceState: models.TaskSessionStateWaitingForInput,
			wantExistingID:  true,
		},
		{
			name:            "new and complete",
			startPolicy:     models.WorkflowProfileSessionStartPolicyNew,
			endPolicy:       models.WorkflowProfileSessionEndPolicyComplete,
			wantSourceState: models.TaskSessionStateCompleted,
			wantExistingID:  false,
		},
		{
			name:            "new and park",
			startPolicy:     models.WorkflowProfileSessionStartPolicyNew,
			endPolicy:       models.WorkflowProfileSessionEndPolicyPark,
			wantSourceState: models.TaskSessionStateWaitingForInput,
			wantExistingID:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			fixture := newProfileSwitchFixture(t, tt.startPolicy, tt.endPolicy)
			candidate := &models.TaskSession{
				ID: "session-b-existing", TaskID: "t1", AgentProfileID: "profile-b",
				ExecutorID: "exec-local", ExecutorProfileID: "ep1", State: models.TaskSessionStateWaitingForInput,
				StartedAt: time.Now().UTC().Add(-time.Minute), UpdatedAt: time.Now().UTC().Add(-time.Minute),
			}
			require.NoError(t, fixture.repo.CreateTaskSession(ctx, candidate))

			// Deliberately put the opposite end value on the destination. Only
			// the source step is allowed to decide how session-a is retired.
			targetEndPolicy := models.WorkflowProfileSessionEndPolicyComplete
			if tt.endPolicy == models.WorkflowProfileSessionEndPolicyComplete {
				targetEndPolicy = models.WorkflowProfileSessionEndPolicyPark
			}
			target := &wfmodels.WorkflowStep{
				ID: "step-b", WorkflowID: "wf1", Position: 1,
				AgentProfileID: "profile-b", ProfileSessionStartPolicy: tt.startPolicy,
				ProfileSessionEndPolicy: targetEndPolicy,
			}
			source := &wfmodels.WorkflowStep{
				ID: "step-a", WorkflowID: "wf1", Position: 0,
				AgentProfileID: "profile-a", ProfileSessionStartPolicy: models.WorkflowProfileSessionStartPolicyNew,
				ProfileSessionEndPolicy: tt.endPolicy,
			}
			commitProfileSwitchEntry(t, fixture, target.ID)

			selected, switched, err := fixture.svc.prepareWorkflowStepSession(ctx, "t1", fixture.current, target, source)
			require.NoError(t, err)
			require.True(t, switched)
			require.NotNil(t, selected)
			if tt.wantExistingID {
				require.Equal(t, candidate.ID, selected.ID)
			} else {
				require.NotEqual(t, candidate.ID, selected.ID)
			}

			sourceSession, err := fixture.repo.GetTaskSession(ctx, fixture.current.ID)
			require.NoError(t, err)
			require.Equal(t, tt.wantSourceState, sourceSession.State)
		})
	}
}

func TestSwitchSessionForStep_ParkOnEndPreservesSourceWhenIntentWriteFails(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	if _, err := fixture.svc.messageQueue.QueueMessage(
		ctx, fixture.current.ID, "t1", "queued handoff", "", messagequeue.QueuedByUser, false, nil,
	); err != nil {
		t.Fatalf("queue handoff: %v", err)
	}
	commitProfileSwitchEntry(t, fixture, "step-b")
	fixture.svc.repo = failParkIntentRepo{repoStore: fixture.repo, remover: fixture.repo, marker: fixture.repo}

	_, _, err := fixture.svc.prepareWorkflowStepSession(ctx, "t1", fixture.current, &wfmodels.WorkflowStep{
		ID: "step-b", WorkflowID: "wf1", Position: 1, ProfileSessionStartPolicy: fixture.startPolicy,
	}, &wfmodels.WorkflowStep{ID: "step-a", WorkflowID: "wf1", ProfileSessionEndPolicy: fixture.endPolicy})
	require.ErrorContains(t, err, "parked switch metadata write failed")

	source, err := fixture.repo.GetTaskSession(ctx, fixture.current.ID)
	if err != nil {
		t.Fatalf("reload source session: %v", err)
	}
	if source.State != models.TaskSessionStateRunning || !source.IsPrimary {
		t.Fatalf("source after intent failure = state %s primary %t, want running primary", source.State, source.IsPrimary)
	}
	if source.CompletedAt != nil {
		t.Fatal("source after intent failure must not be completed")
	}
	if _, ok := source.Metadata[models.SessionMetaKeyWorkflowProfileSwitchStopIntent]; ok {
		t.Fatal("failed intent write must not leave stop metadata")
	}
	if fixture.svc.hasExecutionTeardownOwner(fixture.current.ID, "execution-a") {
		t.Fatal("failed intent write must release the exact execution teardown claim")
	}
	status := fixture.svc.messageQueue.GetStatus(ctx, fixture.current.ID)
	if status.Count != 1 || status.Entries[0].Content != "queued handoff" {
		t.Fatalf("source queue after intent failure = %+v, want queued handoff restored", status.Entries)
	}
}

func TestSwitchSessionForStep_TerminalReuseBeforePromotionDoesNotAllocateReplacement(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	candidate := &models.TaskSession{
		ID: "session-b-terminal", TaskID: "t1", AgentProfileID: "profile-b",
		ExecutorID: "exec-local", ExecutorProfileID: "ep1", State: models.TaskSessionStateWaitingForInput,
		StartedAt: time.Now().UTC().Add(-time.Minute), UpdatedAt: time.Now().UTC().Add(-time.Minute),
	}
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, candidate))
	commitProfileSwitchEntry(t, fixture, "step-b")
	fixture.svc.repo = terminalBeforeWorkflowRoutePromotionRepo{
		repoStore: fixture.repo, repo: fixture.repo, terminalSessionID: candidate.ID,
	}

	_, _, err := fixture.svc.prepareWorkflowStepSession(ctx, "t1", fixture.current, &wfmodels.WorkflowStep{
		ID: "step-b", WorkflowID: "wf1", Position: 1,
		AgentProfileID: "profile-b", ProfileSessionStartPolicy: fixture.startPolicy,
	}, &wfmodels.WorkflowStep{ID: "step-a", WorkflowID: "wf1", ProfileSessionEndPolicy: fixture.endPolicy})
	require.ErrorIs(t, err, repoerrors.ErrWorkflowAllocationRecorded)

	sessions, err := fixture.repo.ListTaskSessions(ctx, "t1")
	require.NoError(t, err)
	require.Len(t, sessions, 2, "the accepted entry must not allocate a replacement")

	source, err := fixture.repo.GetTaskSession(ctx, fixture.current.ID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateRunning, source.State)
	require.True(t, source.IsPrimary)

	terminal, err := fixture.repo.GetTaskSession(ctx, candidate.ID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateCompleted, terminal.State)
	require.False(t, terminal.IsPrimary)

	task, err := fixture.repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	route, ok := models.LoadWorkflowSessionRoute(task.Metadata)
	require.True(t, ok)
	require.Equal(t, candidate.ID, route.DestinationID)
	require.Equal(t, workflowSessionRoutePrepared, route.Phase)
}

func TestSwitchSessionForStep_ParkOnEndRestoresQueueAfterReuseParkingFails(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	stepB := &wfmodels.WorkflowStep{ID: "step-b", WorkflowID: "wf1", Position: 1, ProfileSessionStartPolicy: fixture.startPolicy}
	commitProfileSwitchEntry(t, fixture, stepB.ID)

	profileB, switched, err := fixture.svc.prepareWorkflowStepSession(ctx, "t1", fixture.current, stepB, &wfmodels.WorkflowStep{
		ID: "step-a", WorkflowID: "wf1", ProfileSessionEndPolicy: fixture.endPolicy,
	})
	if err != nil || !switched || profileB == nil {
		t.Fatalf("initial switch to profile-b = session=%+v switched=%t err=%v", profileB, switched, err)
	}
	currentB, err := fixture.repo.GetTaskSession(ctx, profileB.ID)
	if err != nil {
		t.Fatalf("reload profile-b source: %v", err)
	}
	if _, err := fixture.svc.messageQueue.QueueMessage(
		ctx, currentB.ID, "t1", "queued reuse handoff", "", messagequeue.QueuedByUser, false, nil,
	); err != nil {
		t.Fatalf("queue reuse handoff: %v", err)
	}
	if _, err := fixture.svc.messageQueue.QueueMessage(
		ctx, fixture.current.ID, "t1", "destination arrival", "", messagequeue.QueuedByUser, false, nil,
	); err != nil {
		t.Fatalf("queue destination arrival: %v", err)
	}

	fixture.svc.repo = failParkIntentRepo{repoStore: fixture.repo, remover: fixture.repo, marker: fixture.repo}
	fixture.stepGetter.workflowAgentProfileID = "profile-a"
	commitProfileSwitchEntry(t, fixture, "step-a")
	_, _, err = fixture.svc.prepareWorkflowStepSession(ctx, "t1", currentB, &wfmodels.WorkflowStep{
		ID: "step-a", WorkflowID: "wf1", Position: 2, ProfileSessionStartPolicy: fixture.startPolicy,
	}, &wfmodels.WorkflowStep{ID: "step-b", WorkflowID: "wf1", ProfileSessionEndPolicy: fixture.endPolicy})
	require.ErrorContains(t, err, "parked switch metadata write failed")

	restored, err := fixture.repo.GetTaskSession(ctx, currentB.ID)
	if err != nil {
		t.Fatalf("reload restored source: %v", err)
	}
	if !restored.IsPrimary || restored.State != models.TaskSessionStateCreated {
		t.Fatalf("restored source = primary %t state %s, want primary created", restored.IsPrimary, restored.State)
	}
	status := fixture.svc.messageQueue.GetStatus(ctx, currentB.ID)
	if status.Count != 1 || status.Entries[0].Content != "queued reuse handoff" {
		t.Fatalf("source queue after reuse parking failure = %+v, want queued reuse handoff restored", status.Entries)
	}
	originalAStatus := fixture.svc.messageQueue.GetStatus(ctx, fixture.current.ID)
	if originalAStatus.Count != 1 || originalAStatus.Entries[0].Content != "destination arrival" {
		t.Fatalf("reused destination queue after rollback = %+v, want destination arrival preserved", originalAStatus.Entries)
	}
}

func TestSwitchSessionForStep_ParkOnEndContinuesWhenRuntimeStopFails(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	fixture.agentMgr.stopAgentErr = errors.New("runtime teardown failed")
	fixture.agentMgr.isAgentRunning = false
	fixture.agentMgr.rowLivenessFn = func(*models.ExecutorRunning) models.ProcessLiveness {
		return models.ProcessLivenessDead
	}
	observer := &settlingBackgroundWorkObserver{}
	fixture.svc.SetBackgroundWorkObserver(observer)
	commitProfileSwitchEntry(t, fixture, "step-b")

	selected, switched, err := fixture.svc.prepareWorkflowStepSession(ctx, "t1", fixture.current, &wfmodels.WorkflowStep{
		ID: "step-b", WorkflowID: "wf1", Position: 1, ProfileSessionStartPolicy: fixture.startPolicy,
	}, &wfmodels.WorkflowStep{ID: "step-a", WorkflowID: "wf1", ProfileSessionEndPolicy: fixture.endPolicy})
	if err != nil {
		t.Fatalf("profile switch with runtime stop failure: %v", err)
	}
	if !switched || selected == nil || selected.ID == fixture.current.ID {
		t.Fatalf("selected session = %+v switched=%t, want destination session", selected, switched)
	}
	source, err := fixture.repo.GetTaskSession(ctx, fixture.current.ID)
	if err != nil {
		t.Fatalf("reload parked source: %v", err)
	}
	if source.State != models.TaskSessionStateWaitingForInput || source.IsPrimary {
		t.Fatalf("source after runtime stop failure = state %s primary %t, want parked nonprimary", source.State, source.IsPrimary)
	}
	intent, ok := workflowProfileSwitchStopIntentFromMetadata(source.Metadata)
	if !ok || intent.Consumed {
		t.Fatalf("source stop intent after runtime stop failure = %#v, want active intent", source.Metadata[models.SessionMetaKeyWorkflowProfileSwitchStopIntent])
	}
	if got := observer.settledSessions(); len(got) != 1 || got[0] != fixture.current.ID {
		t.Fatalf("settled background workloads = %v, want the parked source session", got)
	}
}
