package orchestrator

import (
	"context"
	"testing"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	runtimekind "github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// When the engine already resolved the route, the failed-start retry pre-step
// must not rewrite the session projection with its own reason.
//
// @covers AC-AGENTS-DYNAMIC-AGENT-ROUTING-001.29
func TestPrepareFailedDynamicRouteRetryDoesNotMirrorAlreadyResolvedRoute(t *testing.T) {
	ctx := context.Background()
	const (
		taskID      = "task-failed-resolved"
		sessionID   = "session-failed-resolved"
		executionID = "execution-failed-resolved"
	)
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateFailed)
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, taskID, v1.TaskStateFailed)
	agentMgr := &mockAgentManager{isAgentRunningFn: func(context.Context, string) bool { return false }}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), taskRepo, agentMgr)
	engine := dynamicruntime.NewEngine(dynamicruntime.WithPersistence(repo))
	svc.SetProfileExecutionResolver(agentruntime.NewProfileExecutionResolver(nil, engine, true))
	decision := seedClaimedDynamicRoute(t, ctx, repo, engine, sessionID, executionID)
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: sessionID, SessionID: sessionID, TaskID: taskID, AgentExecutionID: executionID,
		ExecutorID: models.ExecutorIDWorktree, Runtime: runtimekind.RuntimeStandalone,
		Status: models.ExecutorRunningStatusStopped,
	}); err != nil {
		t.Fatalf("seed executors_running: %v", err)
	}
	// The engine resolves the route, but the session projection still reads starting.
	if err := engine.MarkActive(ctx, sessionID, decision.Generation); err != nil {
		t.Fatalf("MarkActive: %v", err)
	}

	err := svc.prepareFailedDynamicRouteRetry(ctx, RouteActionRequest{
		SessionID: sessionID, Action: RouteActionRetry, ExpectedGeneration: decision.Generation,
	})
	if err != nil {
		t.Fatalf("prepareFailedDynamicRouteRetry: %v", err)
	}
	session, err := repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		t.Fatalf("GetTaskSession = %#v, %v", session, err)
	}
	if session.RouteState != dynamicRouteStatusStarting {
		t.Fatalf("projection RouteState = %q, want the untouched %q", session.RouteState, dynamicRouteStatusStarting)
	}
	if session.RouteReason == dynamicRouteFailedStartRetryReason {
		t.Fatalf("projection RouteReason = %q, want no mirror of an already resolved route", session.RouteReason)
	}
}
