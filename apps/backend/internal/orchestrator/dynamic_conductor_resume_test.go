package orchestrator

import (
	"context"
	"errors"
	"testing"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/pkg/api/v1"
)

type conductorResumeRecorder struct {
	requests []dynamicruntime.DownstreamResume
	err      error
}

func (*conductorResumeRecorder) Launch(context.Context, dynamicruntime.DownstreamLaunch) (dynamicruntime.DownstreamExecution, error) {
	return dynamicruntime.DownstreamExecution{}, nil
}
func (r *conductorResumeRecorder) Resume(_ context.Context, request dynamicruntime.DownstreamResume) (dynamicruntime.DownstreamExecution, error) {
	r.requests = append(r.requests, request)
	if r.err != nil {
		return dynamicruntime.DownstreamExecution{}, r.err
	}
	if resume, ok := request.Options.(dynamicTaskResumeOptions); ok {
		if resume.result != nil {
			*resume.result = &executor.TaskExecution{AgentExecutionID: "resumed-execution"}
		}
	}
	return dynamicruntime.DownstreamExecution{
		ID: "resumed-execution", ExecutionProfileID: request.Execution.ExecutionProfileID,
		RouteGeneration: request.Generation, LogicalProfileID: "dynamic-logical",
	}, nil
}
func (*conductorResumeRecorder) Stop(context.Context, dynamicruntime.DownstreamStop) error {
	return nil
}
func (*conductorResumeRecorder) LoadExecution(context.Context, string) (dynamicruntime.DownstreamExecution, bool, error) {
	return dynamicruntime.DownstreamExecution{}, false, nil
}

func TestResumeSessionWithDynamicRouteForwardsLaunchOptionsAndFencesGeneration(t *testing.T) {
	ctx := context.Background()
	const taskID, sessionID = "task-dynamic-conductor-resume", "session-dynamic-conductor-resume"
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	seedExecutorRunning(t, repo, sessionID, taskID, "execution-current")
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, taskID, v1.TaskStateInProgress)
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, &mockAgentManager{})
	engine := dynamicruntime.NewEngine(dynamicruntime.WithPersistence(repo))
	resolver := agentruntime.NewProfileExecutionResolver(nil, engine, true)
	svc.SetProfileExecutionResolver(resolver)
	recorder := &conductorResumeRecorder{}
	svc.dynamicConductorMu.Lock()
	svc.dynamicConductor = dynamicruntime.NewConductor(engine, nil, recorder)
	svc.dynamicConductorResolver = resolver
	svc.dynamicConductorMu.Unlock()
	decision := seedClaimedDynamicRoute(t, ctx, repo, engine, sessionID, "execution-current")
	session, err := repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	if session.RouteGeneration != decision.Generation {
		t.Fatalf("seeded route generation = %d, want %d", session.RouteGeneration, decision.Generation)
	}
	options := executor.ResumeOptions{NoInitialPrompt: true, Origin: "manual"}
	result, err := svc.resumeSessionWithDynamicRoute(ctx, session, true, options)
	if err != nil {
		t.Fatalf("resumeSessionWithDynamicRoute: %v", err)
	}
	if result == nil || result.AgentExecutionID != "resumed-execution" {
		t.Fatalf("resume result = %+v", result)
	}
	if len(recorder.requests) != 1 {
		t.Fatalf("conductor resume requests = %d, want 1", len(recorder.requests))
	}
	request := recorder.requests[0]
	if request.SessionID != sessionID || request.Generation != session.RouteGeneration ||
		request.Execution.ID != "execution-current" ||
		request.Execution.ExecutionProfileID != decision.ExecutionProfileID {
		t.Fatalf("downstream resume request = %+v", request)
	}
	resume, ok := request.Options.(dynamicTaskResumeOptions)
	if !ok || !resume.startAgent || resume.session.ID != sessionID ||
		resume.options.NoInitialPrompt != true || resume.options.Origin != "manual" {
		t.Fatalf("forwarded launch options = %#v", request.Options)
	}
	stale := *session
	stale.RouteGeneration++
	if _, err := svc.resumeSessionWithDynamicRoute(ctx, &stale, true, options); !errors.Is(err, dynamicruntime.ErrStaleGeneration) {
		t.Fatalf("stale resume error = %v, want ErrStaleGeneration", err)
	}
	if len(recorder.requests) != 1 {
		t.Fatalf("stale resume reached conductor downstream: %+v", recorder.requests[1:])
	}
}
