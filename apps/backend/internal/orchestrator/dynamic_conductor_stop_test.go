package orchestrator

import (
	"context"
	"testing"
	"time"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

type conductorStopRecorder struct {
	requests    []dynamicruntime.DownstreamStop
	loaded      dynamicruntime.DownstreamExecution
	loadedFound bool
	launchID    string
}

func (r *conductorStopRecorder) Launch(_ context.Context, launch dynamicruntime.DownstreamLaunch) (dynamicruntime.DownstreamExecution, error) {
	id := r.launchID
	if id == "" {
		id = "launch-execution"
	}
	return dynamicruntime.DownstreamExecution{
		ID: id, ExecutionProfileID: launch.ExecutionProfileID,
		RouteGeneration: launch.Decision.Generation, LogicalProfileID: launch.Decision.LogicalProfileID,
	}, nil
}

type conductorStopProfiles struct{ profile dynamicruntime.Profile }

func (p conductorStopProfiles) LoadDynamicProfile(context.Context, string) (dynamicruntime.Profile, error) {
	return p.profile, nil
}
func (*conductorStopRecorder) Resume(context.Context, dynamicruntime.DownstreamResume) (dynamicruntime.DownstreamExecution, error) {
	return dynamicruntime.DownstreamExecution{}, nil
}
func (r *conductorStopRecorder) Stop(_ context.Context, request dynamicruntime.DownstreamStop) error {
	r.requests = append(r.requests, request)
	return nil
}
func (r *conductorStopRecorder) LoadExecution(context.Context, string) (dynamicruntime.DownstreamExecution, bool, error) {
	return r.loaded, r.loadedFound, nil
}

func TestStopSession_DynamicSessionDelegatesToConductor(t *testing.T) {
	ctx := context.Background()
	const taskID, sessionID, executionID = "task-dynamic-conductor-stop", "session-dynamic-conductor-stop", "execution-dynamic-conductor-stop"
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateRunning)
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, taskID, v1.TaskStateInProgress)
	agentManager := &mockAgentManager{}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, agentManager)
	engine := dynamicruntime.NewEngine(dynamicruntime.WithPersistence(repo))
	resolver := agentruntime.NewProfileExecutionResolver(nil, engine, true)
	svc.SetProfileExecutionResolver(resolver)
	decision := seedClaimedDynamicRoute(t, ctx, repo, engine, sessionID, executionID)
	recorder := &conductorStopRecorder{loaded: dynamicruntime.DownstreamExecution{
		ID: executionID, ExecutionProfileID: decision.ExecutionProfileID,
		RouteGeneration: decision.Generation, LogicalProfileID: "dynamic-logical",
	}, loadedFound: true}
	svc.dynamicConductorMu.Lock()
	svc.dynamicConductor = dynamicruntime.NewConductor(engine, nil, recorder)
	svc.dynamicConductorResolver = resolver
	svc.dynamicConductorMu.Unlock()

	if err := svc.StopSession(ctx, sessionID, "user stop", true); err != nil {
		t.Fatalf("StopSession: %v", err)
	}
	if len(recorder.requests) != 1 {
		t.Fatalf("conductor stop requests = %+v, want 1", recorder.requests)
	}
	got := recorder.requests[0]
	if got.SessionID != sessionID || got.ExecutionID != executionID ||
		got.ExecutionProfileID != decision.ExecutionProfileID ||
		got.Generation != decision.Generation || got.Reason != "user stop" ||
		!got.Force || got.ExecutionOnly {
		t.Fatalf("conductor stop request = %+v", got)
	}
	if stops := agentManager.recordedStops(); len(stops) != 0 {
		t.Fatalf("orchestrator stopped runtime directly: %+v", stops)
	}
}

func TestStopSession_FixedSessionUsesExecutorStopNotConductor(t *testing.T) {
	ctx := context.Background()
	const taskID, sessionID, executionID = "task-fixed-conductor-stop", "session-fixed-conductor-stop", "execution-fixed-conductor-stop"
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateRunning)
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, taskID, v1.TaskStateInProgress)
	agentManager := &mockAgentManager{
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) { return executionID, nil },
	}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, agentManager)
	engine := dynamicruntime.NewEngine(dynamicruntime.WithPersistence(repo))
	resolver := agentruntime.NewProfileExecutionResolver(nil, engine, true)
	svc.SetProfileExecutionResolver(resolver)
	recorder := &conductorStopRecorder{}
	svc.dynamicConductorMu.Lock()
	svc.dynamicConductor = dynamicruntime.NewConductor(engine, nil, recorder)
	svc.dynamicConductorResolver = resolver
	svc.dynamicConductorMu.Unlock()

	if err := svc.StopSession(ctx, sessionID, "fixed stop", true); err != nil {
		t.Fatalf("StopSession: %v", err)
	}
	if len(recorder.requests) != 0 {
		t.Fatalf("fixed session reached conductor stop: %+v", recorder.requests)
	}
	require.Eventually(t, func() bool {
		return len(agentManager.recordedStops()) == 1
	}, 2*time.Second, 5*time.Millisecond, "fixed session executor stop was not recorded")
	if stops := agentManager.recordedStops(); len(stops) != 1 {
		t.Fatalf("fixed session executor stops = %+v, want 1", stops)
	}
}

func TestCleanupAgentExecution_DynamicSessionReleasesConductorOwnership(t *testing.T) {
	ctx := context.Background()
	const taskID, sessionID, agentExecutionID = "task-cleanup-owner", "session-cleanup-owner", "agent-execution"
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateRunning)
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, taskID, v1.TaskStateInProgress)
	agentManager := &mockAgentManager{}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, agentManager)
	engine := dynamicruntime.NewEngine(dynamicruntime.WithPersistence(repo))
	resolver := agentruntime.NewProfileExecutionResolver(nil, engine, true)
	svc.SetProfileExecutionResolver(resolver)
	profile := dynamicruntime.Profile{
		ID: "dynamic-logical", Version: 1,
		Candidates: []dynamicruntime.Candidate{{
			ID: "candidate-1", Enabled: true, BindingKey: "candidate-1",
		}},
	}
	recorder := &conductorStopRecorder{launchID: agentExecutionID}
	conductor := dynamicruntime.NewConductor(engine, conductorStopProfiles{profile: profile}, recorder)
	svc.dynamicConductorMu.Lock()
	svc.dynamicConductor = conductor
	svc.dynamicConductorResolver = resolver
	svc.dynamicConductorMu.Unlock()
	result, err := conductor.Launch(ctx, dynamicruntime.ConductorLaunch{
		SessionID: sessionID, LogicalProfileID: profile.ID, Prompt: "initial prompt",
	})
	if err != nil {
		t.Fatalf("conductor Launch: %v", err)
	}
	session, err := repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	session.AgentProfileID = profile.ID
	session.ExecutionProfileID = result.Decision.ExecutionProfileID
	session.RouteGeneration = result.Decision.Generation
	session.RouteState = dynamicRouteStatusActive
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("UpdateTaskSession: %v", err)
	}

	if !svc.cleanupAgentExecutionWithReason(ctx, agentExecutionID, taskID, sessionID, agentruntime.StopReasonRecoverableAgentFailure) {
		t.Fatal("cleanupAgentExecutionWithReason returned false")
	}
	if len(recorder.requests) != 1 {
		t.Fatalf("conductor stop requests after cleanup = %+v, want 1", recorder.requests)
	}
	cleanupStop := recorder.requests[0]
	if cleanupStop.ExecutionID != agentExecutionID || !cleanupStop.ExecutionOnly || !cleanupStop.Force ||
		cleanupStop.Reason != agentruntime.StopReasonRecoverableAgentFailure {
		t.Fatalf("cleanup stop request = %+v", cleanupStop)
	}
	if stops := agentManager.recordedStops(); len(stops) != 0 {
		t.Fatalf("cleanup bypassed conductor: %+v", stops)
	}

	// A workspace-only execution created after the failure replaces the
	// session's execution id. The stopped predecessor must no longer fence it.
	const workspaceExecutionID = "workspace-execution"
	recorder.loaded = dynamicruntime.DownstreamExecution{
		ID: workspaceExecutionID, ExecutionProfileID: result.Decision.ExecutionProfileID,
		RouteGeneration: result.Decision.Generation, LogicalProfileID: profile.ID,
	}
	recorder.loadedFound = true
	if !svc.stopDynamicRelaunchExecution(ctx, sessionID, workspaceExecutionID) {
		t.Fatal("successor stop was fenced by a cleaned-up predecessor")
	}
	if len(recorder.requests) != 2 || recorder.requests[1].ExecutionID != workspaceExecutionID {
		t.Fatalf("conductor stop requests after successor stop = %+v", recorder.requests)
	}
}
