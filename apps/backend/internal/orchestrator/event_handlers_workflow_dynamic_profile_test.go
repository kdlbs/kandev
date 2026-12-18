package orchestrator

import (
	"context"
	"fmt"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	agentsettingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	agentsettingsstore "github.com/kandev/kandev/internal/agent/settings/store"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// @covers AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.1
// @covers AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.3
func TestCreateNewSessionForStep_ResolvesDynamicProfileBeforeWorkspaceAttach(t *testing.T) {
	ctx := context.Background()
	taskRepo, current := seedDynamicWorkflowSwitch(t)
	const dynamicProfileID = "profile-dynamic"
	const concreteProfileID = "profile-concrete"

	resolver := newWorkflowDynamicProfileResolver(t, dynamicProfileID, concreteProfileID)
	agentManager := &mockAgentManager{
		repoForExecutionLookup: taskRepo,
		launchAgentFunc: func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			if req.AgentProfileID != concreteProfileID {
				return nil, fmt.Errorf("failed to resolve agent profile: profile %s: %w", req.AgentProfileID, lifecycle.ErrVirtualProfile)
			}
			return &executor.LaunchAgentResponse{AgentExecutionID: "replacement-execution"}, nil
		},
	}
	schedulerRepo := newMockTaskRepo()
	schedulerRepo.tasks[current.TaskID] = &v1.Task{ID: current.TaskID, WorkspaceID: "ws1", Title: "Test Task"}
	stepGetter := newMockStepGetter()
	stepGetter.steps["step-work"] = &wfmodels.WorkflowStep{ID: "step-work", WorkflowID: "wf1", Name: "Work"}
	svc := createTestServiceWithScheduler(taskRepo, stepGetter, schedulerRepo, agentManager)
	svc.SetProfileExecutionResolver(resolver)

	created, err := svc.createNewSessionForStep(ctx, current.TaskID, current, dynamicProfileID)
	if err != nil {
		t.Fatalf("createNewSessionForStep: %v", err)
	}
	initialGeneration := created.RouteGeneration
	if _, err := svc.StartCreatedSession(ctx, current.TaskID, created.ID, dynamicProfileID, "start", true, false, true, nil, nil); err != nil {
		t.Fatalf("StartCreatedSession: %v", err)
	}
	persisted, err := taskRepo.GetTaskSession(ctx, created.ID)
	if err != nil {
		t.Fatalf("re-read session: %v", err)
	}
	resolvedProfileID, err := svc.resolveDynamicLaunchExecution(ctx, persisted, persisted.AgentProfileID, true)
	if err != nil {
		t.Fatalf("resolve persisted route: %v", err)
	}
	if persisted.AgentProfileID != dynamicProfileID ||
		persisted.ExecutionProfileID != concreteProfileID ||
		resolvedProfileID != concreteProfileID ||
		persisted.RouteGeneration != initialGeneration || initialGeneration == 0 {
		t.Fatalf("resolved session = logical %q concrete %q returned %q generation %d→%d",
			persisted.AgentProfileID, persisted.ExecutionProfileID, resolvedProfileID,
			initialGeneration, persisted.RouteGeneration)
	}
	if got := persisted.AgentProfileSnapshot["agent_name"]; got != "concrete-agent" {
		t.Fatalf("persisted dynamic snapshot agent_name = %v, want concrete-agent", got)
	}
}

// TestCreateNewSessionForStep_MarksRouteActionRequiredWhenWorkspaceAttachFails
// is the regression test for review finding F2: a dynamic route resolved and
// claimed as "starting" by prepareWorkflowReplacementSession must not stay
// there forever when the workspace attach that follows fails, since nothing
// else transitions it — the replacement session is never actually started.
//
// @covers AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.3
func TestCreateNewSessionForStep_MarksRouteActionRequiredWhenWorkspaceAttachFails(t *testing.T) {
	ctx := context.Background()
	taskRepo, current := seedDynamicWorkflowSwitch(t)
	const dynamicProfileID = "profile-dynamic"
	const concreteProfileID = "profile-concrete"

	resolver := newWorkflowDynamicProfileResolver(t, dynamicProfileID, concreteProfileID)
	attachErr := fmt.Errorf("workspace attach failed")
	agentManager := &mockAgentManager{
		repoForExecutionLookup: taskRepo,
		launchAgentFunc: func(_ context.Context, _ *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			return nil, attachErr
		},
	}
	schedulerRepo := newMockTaskRepo()
	schedulerRepo.tasks[current.TaskID] = &v1.Task{ID: current.TaskID, WorkspaceID: "ws1", Title: "Test Task"}
	stepGetter := newMockStepGetter()
	stepGetter.steps["step-work"] = &wfmodels.WorkflowStep{ID: "step-work", WorkflowID: "wf1", Name: "Work"}
	svc := createTestServiceWithScheduler(taskRepo, stepGetter, schedulerRepo, agentManager)
	svc.SetProfileExecutionResolver(resolver)
	svc.messageCreator = newServiceBackedMessageCreator(taskRepo)
	eventBus := bus.NewMemoryEventBus(testLogger())
	t.Cleanup(eventBus.Close)
	svc.eventBus = eventBus
	stateEvents := make(chan map[string]interface{}, 4)
	if _, err := eventBus.Subscribe(events.TaskSessionStateChanged, func(_ context.Context, event *bus.Event) error {
		if data, ok := event.Data.(map[string]interface{}); ok {
			stateEvents <- data
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	svc.executor.SetOnSessionStateTransition(svc.transitionTaskSessionState)
	svc.executor.SetOnLaunchFailed(svc.handleLaunchFailed)
	svc.executor.SetOnEarlyLaunchTaskStateReconcile(svc.reconcileTaskStateForEarlyLaunchFailure)

	if _, err := svc.createNewSessionForStep(ctx, current.TaskID, current, dynamicProfileID); err == nil {
		t.Fatal("createNewSessionForStep succeeded despite a failed workspace attach")
	}

	sessions, err := taskRepo.ListTaskSessions(ctx, current.TaskID)
	if err != nil {
		t.Fatalf("list task sessions: %v", err)
	}
	var replacement *models.TaskSession
	for _, session := range sessions {
		if session.ID != current.ID {
			replacement = session
		}
	}
	if replacement == nil {
		t.Fatalf("expected the replacement session to remain for inspection, sessions = %+v", sessions)
	}
	if replacement.RouteGeneration == 0 {
		t.Fatal("expected the replacement session to have claimed a route generation")
	}
	if replacement.RouteState != "action_required" {
		t.Fatalf("replacement session route_state = %q, want action_required", replacement.RouteState)
	}
	if replacement.State != models.TaskSessionStateFailed {
		t.Fatalf("replacement session state = %q, want FAILED", replacement.State)
	}
	if replacement.IsPrimary {
		t.Fatal("the failed replacement must not become primary")
	}
	if replacement.ErrorMessage != workflowReplacementAttachFailureMessage {
		t.Fatalf("replacement error = %q, want the workspace-attach summary", replacement.ErrorMessage)
	}
	lastError, ok := models.LoadLastAgentError(replacement.Metadata)
	if !ok || lastError.Code != models.LaunchErrorCategoryGenericLaunchFailure ||
		lastError.Phase != models.LaunchErrorPhaseBootstrap || lastError.Stamp() == "" {
		t.Fatalf("replacement last_agent_error = %+v, found=%t", lastError, ok)
	}
	history := sessionStatusMessages(t, taskRepo, replacement.ID)
	if len(history) != 1 || history[0].Metadata["error_stamp"] != lastError.Stamp() {
		t.Fatalf("replacement failure history = %+v", history)
	}
	sourceNotices := sessionStatusMessages(t, taskRepo, current.ID)
	if len(sourceNotices) != 1 || sourceNotices[0].Metadata["kind"] != workflowReplacementAttachFailureKind {
		t.Fatalf("source notices = %+v", sourceNotices)
	}
	states := drainWorkflowStateEvents(stateEvents, replacement.ID)
	failedEvents := 0
	for _, event := range states {
		if event["new_state"] == string(models.TaskSessionStateFailed) {
			failedEvents++
		}
	}
	if failedEvents != 1 {
		t.Fatalf("failed state events = %d, events = %+v", failedEvents, states)
	}
}

// @covers AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.1
func TestCreateNewSessionForStep_RemovesPreparedSessionWhenDynamicResolutionFails(t *testing.T) {
	ctx := context.Background()
	taskRepo, current := seedDynamicWorkflowSwitch(t)
	const dynamicProfileID = "profile-dynamic"
	const concreteProfileID = "profile-concrete"

	resolver := newWorkflowNoCandidateProfileResolver(t, dynamicProfileID, concreteProfileID)
	launchCalled := false
	agentManager := &mockAgentManager{
		repoForExecutionLookup: taskRepo,
		launchAgentFunc: func(_ context.Context, _ *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			launchCalled = true
			return &executor.LaunchAgentResponse{AgentExecutionID: "unexpected-launch"}, nil
		},
	}
	schedulerRepo := newMockTaskRepo()
	schedulerRepo.tasks[current.TaskID] = &v1.Task{ID: current.TaskID, WorkspaceID: "ws1", Title: "Test Task"}
	svc := createTestServiceWithScheduler(taskRepo, newMockStepGetter(), schedulerRepo, agentManager)
	svc.SetProfileExecutionResolver(resolver)

	if _, err := svc.createNewSessionForStep(ctx, current.TaskID, current, dynamicProfileID); err == nil {
		t.Fatal("createNewSessionForStep succeeded without an eligible dynamic candidate")
	}
	if launchCalled {
		t.Fatal("lifecycle launch ran after dynamic profile resolution failed")
	}
	sessions, err := taskRepo.ListTaskSessions(ctx, current.TaskID)
	if err != nil {
		t.Fatalf("list task sessions: %v", err)
	}
	if len(sessions) != 1 || sessions[0].ID != current.ID {
		t.Fatalf("sessions after failed resolution = %+v, want only %q", sessions, current.ID)
	}
	active, err := taskRepo.GetActiveTaskSessionByTaskID(ctx, current.TaskID)
	if err != nil {
		t.Fatalf("get active session: %v", err)
	}
	if active == nil || active.ID != current.ID || active.State != models.TaskSessionStateRunning {
		t.Fatalf("active session after failed resolution = %+v, want running %q", active, current.ID)
	}
	if reusable, err := svc.findReusableSessionForProfile(ctx, current.TaskID, dynamicProfileID, current.ID); err != nil {
		t.Fatalf("find reusable session: %v", err)
	} else if reusable != nil {
		t.Fatalf("stale replacement session remained reusable: %+v", reusable)
	}
}

// TestResolveDynamicLaunchExecution_FollowsOfficeBinding reproduces the Office
// defect where a routine task's auto-start cannot resolve the CEO row because
// the row inherits agent_id=dynamic without a dynamic profile of its own. With
// the Office binding the resolver selects the bound dynamic profile's concrete
// candidate while the session keeps the Office ID.
//
// @covers AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.1
func TestResolveDynamicLaunchExecution_FollowsOfficeBinding(t *testing.T) {
	ctx := context.Background()
	taskRepo, current := seedDynamicWorkflowSwitch(t)
	const dynamicProfileID = "profile-dynamic"
	const concreteProfileID = "profile-concrete"
	const officeProfileID = "profile-office-ceo"

	resolver := newWorkflowOfficeDynamicProfileResolver(t, dynamicProfileID, concreteProfileID, officeProfileID)
	schedulerRepo := newMockTaskRepo()
	schedulerRepo.tasks[current.TaskID] = &v1.Task{ID: current.TaskID, WorkspaceID: "ws1", Title: "Test Task"}
	svc := createTestServiceWithScheduler(taskRepo, newMockStepGetter(), schedulerRepo, &mockAgentManager{repoForExecutionLookup: taskRepo})
	svc.SetProfileExecutionResolver(resolver)

	current.AgentProfileID = officeProfileID
	current.ExecutionProfileID = ""
	current.RouteGeneration = 0
	if err := taskRepo.UpdateTaskSession(ctx, current); err != nil {
		t.Fatalf("set office session profile: %v", err)
	}
	persisted, err := taskRepo.GetTaskSession(ctx, current.ID)
	if err != nil {
		t.Fatalf("re-read session: %v", err)
	}
	resolvedProfileID, err := svc.resolveDynamicLaunchExecution(ctx, persisted, persisted.AgentProfileID, true)
	if err != nil {
		t.Fatalf("resolve office-bound launch: %v", err)
	}
	if resolvedProfileID != concreteProfileID || persisted.ExecutionProfileID != concreteProfileID {
		t.Fatalf("office-bound resolution = %q (%q), want %q", resolvedProfileID, persisted.ExecutionProfileID, concreteProfileID)
	}
	if persisted.AgentProfileID != officeProfileID {
		t.Fatalf("logical profile = %q, want office ID %q", persisted.AgentProfileID, officeProfileID)
	}
}

func newWorkflowOfficeDynamicProfileResolver(
	t *testing.T, dynamicProfileID, concreteProfileID, officeProfileID string,
) *agentruntime.ProfileExecutionResolver {
	t.Helper()
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	repo, cleanup, err := agentsettingsstore.Provide(db, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cleanup() })
	ctx := context.Background()
	for _, agent := range []*agentsettingsmodels.Agent{
		{ID: "dynamic", Name: "dynamic"},
		{ID: "concrete-agent", Name: "concrete-agent"},
	} {
		if err := repo.CreateAgent(ctx, agent); err != nil {
			t.Fatal(err)
		}
	}
	for _, profile := range []*agentsettingsmodels.AgentProfile{
		{ID: dynamicProfileID, AgentID: "dynamic", Name: "Cascade", Enabled: true},
		{ID: concreteProfileID, AgentID: "concrete-agent", Name: concreteProfileID, Enabled: true},
		{
			ID: officeProfileID, AgentID: "dynamic", Name: "CEO", Enabled: true,
			ExecutionAgentProfileID: dynamicProfileID,
		},
	} {
		if err := repo.CreateAgentProfile(ctx, profile); err != nil {
			t.Fatal(err)
		}
	}
	if err := repo.CreateDynamicAgentProfile(ctx,
		&agentsettingsmodels.DynamicAgentProfile{ProfileID: dynamicProfileID, Version: 1},
		[]agentsettingsmodels.DynamicAgentRoute{{
			DynamicProfileID: dynamicProfileID, ExecutionProfileID: concreteProfileID, Enabled: true,
		}},
	); err != nil {
		t.Fatal(err)
	}
	return agentruntime.NewProfileExecutionResolver(repo, dynamicruntime.NewEngine(), true)
}

func TestOverlappingTaskStartFailuresRestorePriorStateOnce(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, "task-restore", v1.TaskStateReview)
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, &mockAgentManager{repoForExecutionLookup: repo})

	first := svc.beginTaskScheduling(ctx, "task-restore")
	second := svc.beginTaskScheduling(ctx, "task-restore")
	if first == nil || second == nil {
		t.Fatal("expected both task starts to hold a scheduling claim")
	}

	svc.finishTaskScheduling(ctx, "task-restore", first, false)
	if got := taskRepo.tasks["task-restore"].State; got != v1.TaskStateScheduling {
		t.Fatalf("state after first failed start = %q, want SCHEDULING while the second start is active", got)
	}
	svc.finishTaskScheduling(ctx, "task-restore", second, false)

	if got := taskRepo.tasks["task-restore"].State; got != v1.TaskStateReview {
		t.Fatalf("state after both starts failed = %q, want REVIEW", got)
	}
}

func TestSuccessfulOverlappingTaskStartCommitsSchedulingTransition(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, "task-concurrent", v1.TaskStateReview)
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, &mockAgentManager{repoForExecutionLookup: repo})

	first := svc.beginTaskScheduling(ctx, "task-concurrent")
	second := svc.beginTaskScheduling(ctx, "task-concurrent")
	if first == nil || second == nil {
		t.Fatal("expected both task starts to hold a scheduling claim")
	}

	svc.finishTaskScheduling(ctx, "task-concurrent", first, true)
	svc.finishTaskScheduling(ctx, "task-concurrent", second, false)

	if got := taskRepo.tasks["task-concurrent"].State; got != v1.TaskStateScheduling {
		t.Fatalf("state after one start resolved = %q, want SCHEDULING preserved", got)
	}
}

func seedDynamicWorkflowSwitch(t *testing.T) (*sqliterepo.Repository, *models.TaskSession) {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-dynamic-switch", "session-current", "step-work")
	current, err := repo.GetTaskSession(ctx, "session-current")
	if err != nil {
		t.Fatal(err)
	}
	current.State = models.TaskSessionStateRunning
	current.AgentProfileID = "profile-old"
	current.ExecutorID = models.ExecutorIDWorktree
	current.TaskEnvironmentID = "environment-dynamic-switch"
	if err := repo.UpdateTaskSession(ctx, current); err != nil {
		t.Fatal(err)
	}
	if err := repo.SetSessionPrimary(ctx, current.ID); err != nil {
		t.Fatal(err)
	}
	current.IsPrimary = true
	if err := repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: current.TaskEnvironmentID, TaskID: current.TaskID,
		ExecutorType: string(models.ExecutorTypeLocal), Status: models.TaskEnvironmentStatusReady,
	}); err != nil {
		t.Fatal(err)
	}
	return repo, current
}

func newWorkflowDynamicProfileResolver(
	t *testing.T,
	dynamicProfileID, concreteProfileID string,
) *agentruntime.ProfileExecutionResolver {
	return newWorkflowDynamicProfileResolverWithCandidate(t, dynamicProfileID, concreteProfileID, true)
}

func newWorkflowNoCandidateProfileResolver(
	t *testing.T,
	dynamicProfileID, concreteProfileID string,
) *agentruntime.ProfileExecutionResolver {
	return newWorkflowDynamicProfileResolverWithCandidate(t, dynamicProfileID, concreteProfileID, false)
}

func newWorkflowDynamicProfileResolverWithCandidate(
	t *testing.T,
	dynamicProfileID, concreteProfileID string,
	candidateEnabled bool,
	engineOptions ...dynamicruntime.EngineOption,
) *agentruntime.ProfileExecutionResolver {
	return newWorkflowDynamicProfileResolverWithCandidates(
		t,
		dynamicProfileID,
		[]workflowDynamicCandidate{{
			executionProfileID: concreteProfileID,
			enabled:            candidateEnabled,
		}},
		engineOptions...,
	)
}

type workflowDynamicCandidate struct {
	executionProfileID string
	enabled            bool
	rulesJSON          string
	cliPassthrough     bool
}

func newWorkflowDynamicProfileResolverWithCandidates(
	t *testing.T,
	dynamicProfileID string,
	candidates []workflowDynamicCandidate,
	engineOptions ...dynamicruntime.EngineOption,
) *agentruntime.ProfileExecutionResolver {
	t.Helper()
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	repo, cleanup, err := agentsettingsstore.Provide(db, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cleanup() })
	ctx := context.Background()
	for _, agent := range []*agentsettingsmodels.Agent{
		{ID: "dynamic", Name: "dynamic"},
		{ID: "concrete-agent", Name: "concrete-agent"},
	} {
		if err := repo.CreateAgent(ctx, agent); err != nil {
			t.Fatal(err)
		}
	}
	profiles := []*agentsettingsmodels.AgentProfile{{
		ID: dynamicProfileID, AgentID: "dynamic", Name: "Cascade", Enabled: true,
	}}
	for _, candidate := range candidates {
		profiles = append(profiles, &agentsettingsmodels.AgentProfile{
			ID: candidate.executionProfileID, AgentID: "concrete-agent",
			Name: candidate.executionProfileID, Enabled: true, CLIPassthrough: candidate.cliPassthrough,
		})
	}
	for _, profile := range profiles {
		if err := repo.CreateAgentProfile(ctx, profile); err != nil {
			t.Fatal(err)
		}
	}
	routes := make([]agentsettingsmodels.DynamicAgentRoute, 0, len(candidates))
	for position, candidate := range candidates {
		routes = append(routes, agentsettingsmodels.DynamicAgentRoute{
			DynamicProfileID:   dynamicProfileID,
			Position:           position,
			ExecutionProfileID: candidate.executionProfileID,
			Enabled:            candidate.enabled,
			RulesJSON:          candidate.rulesJSON,
		})
	}
	if err := repo.CreateDynamicAgentProfile(ctx,
		&agentsettingsmodels.DynamicAgentProfile{ProfileID: dynamicProfileID, Version: 1},
		routes,
	); err != nil {
		t.Fatal(err)
	}
	return agentruntime.NewProfileExecutionResolver(repo, dynamicruntime.NewEngine(engineOptions...), true)
}

// newWorkflowDynamicProfileResolverAndStore is
// newWorkflowDynamicProfileResolverWithCandidates that also returns the
// settings store, so a test can change the dynamic profile document.
func newWorkflowDynamicProfileResolverAndStore(
	t *testing.T,
	dynamicProfileID string,
	candidates []workflowDynamicCandidate,
	engineOptions ...dynamicruntime.EngineOption,
) (*agentruntime.ProfileExecutionResolver, agentsettingsstore.Repository) {
	t.Helper()
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	repo, cleanup, err := agentsettingsstore.Provide(db, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cleanup() })
	ctx := context.Background()
	for _, agent := range []*agentsettingsmodels.Agent{
		{ID: "dynamic", Name: "dynamic"},
		{ID: "concrete-agent", Name: "concrete-agent"},
	} {
		if err := repo.CreateAgent(ctx, agent); err != nil {
			t.Fatal(err)
		}
	}
	profiles := []*agentsettingsmodels.AgentProfile{{
		ID: dynamicProfileID, AgentID: "dynamic", Name: "Cascade", Enabled: true,
	}}
	for _, candidate := range candidates {
		profiles = append(profiles, &agentsettingsmodels.AgentProfile{
			ID: candidate.executionProfileID, AgentID: "concrete-agent",
			Name: candidate.executionProfileID, Enabled: true, CLIPassthrough: candidate.cliPassthrough,
		})
	}
	for _, profile := range profiles {
		if err := repo.CreateAgentProfile(ctx, profile); err != nil {
			t.Fatal(err)
		}
	}
	routes := make([]agentsettingsmodels.DynamicAgentRoute, 0, len(candidates))
	for position, candidate := range candidates {
		routes = append(routes, agentsettingsmodels.DynamicAgentRoute{
			DynamicProfileID:   dynamicProfileID,
			Position:           position,
			ExecutionProfileID: candidate.executionProfileID,
			Enabled:            candidate.enabled,
			RulesJSON:          candidate.rulesJSON,
		})
	}
	if err := repo.CreateDynamicAgentProfile(ctx,
		&agentsettingsmodels.DynamicAgentProfile{ProfileID: dynamicProfileID, Version: 1},
		routes,
	); err != nil {
		t.Fatal(err)
	}
	return agentruntime.NewProfileExecutionResolver(repo, dynamicruntime.NewEngine(engineOptions...), true), repo
}

