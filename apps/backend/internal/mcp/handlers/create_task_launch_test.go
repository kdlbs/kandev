package handlers

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/service"
	"github.com/stretchr/testify/require"
)

type namedAgentProfiles map[string]string

func (profiles namedAgentProfiles) AgentProfileExists(_ context.Context, id string) (bool, error) {
	_, ok := profiles[id]
	return ok, nil
}

func (profiles namedAgentProfiles) AgentProfileName(_ context.Context, id string) (string, error) {
	return profiles[id], nil
}

func TestMCPCreateTaskReportsEffectiveLaunchAndDeferredState(t *testing.T) {
	ctx := context.Background()
	svc, repo := newTestTaskService(t)
	svc.SetBlockerRepository(&memBlockerRepo{})
	workspace, workflow := defaultWorkspaceAndWorkflow(t, ctx, svc)
	executor, err := svc.CreateExecutor(ctx, &service.CreateExecutorRequest{
		Name: "Docker", Type: models.ExecutorTypeLocalDocker, Status: models.ExecutorStatusActive,
	})
	require.NoError(t, err)
	executorProfile, err := svc.CreateExecutorProfile(ctx, &service.CreateExecutorProfileRequest{
		ExecutorID: executor.ID, Name: "default",
	})
	require.NoError(t, err)
	blocker, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID: workspace.ID,
		WorkflowID:  workflow.ID,
		Title:       "Blocker",
	})
	require.NoError(t, err)
	h := NewHandlers(svc, nil, nil, nil, nil, repo, repo, nil, nil, nil, nil, nil, testLogger(t))
	h.SetAgentProfileVerifier(namedAgentProfiles{"agent-profile": "Copilot"})

	resp, err := h.handleCreateTask(mcpTestExternalContext(ctx), makeWSMessage(t, "mcp.create_task", map[string]any{
		"workspace_id":         workspace.ID,
		"workflow_id":          workflow.ID,
		"title":                "Child work",
		"agent_profile_id":     "agent-profile",
		"executor_profile_id":  executorProfile.ID,
		"blocked_by":           []string{blocker.Task.ID},
		"start_when_unblocked": true,
		"start_agent":          true,
	}))
	require.NoError(t, err)
	result := selfPlacementResult(t, resp)
	require.NotNil(t, result.Launch)
	require.Equal(t, "Copilot", result.Launch.AgentProfileName)
	require.Equal(t, "Docker", result.Launch.ExecutorName)
	require.Equal(t, "default", result.Launch.ExecutorProfileName)
	require.False(t, result.Launch.Inherited)
	require.True(t, result.Launch.Deferred)
}

func TestMCPCreateTaskOmitsLaunchWhenNotStartedOrDeduplicated(t *testing.T) {
	ctx := context.Background()
	svc, repo := newTestTaskService(t)
	workspace, workflow := defaultWorkspaceAndWorkflow(t, ctx, svc)
	h := NewHandlers(svc, nil, nil, nil, nil, repo, repo, nil, nil, nil, nil, nil, testLogger(t))
	h.SetAgentProfileVerifier(namedAgentProfiles{"agent-profile": "Copilot"})
	base := map[string]any{
		"workspace_id":     workspace.ID,
		"workflow_id":      workflow.ID,
		"title":            "No launch",
		"agent_profile_id": "agent-profile",
		"start_agent":      false,
		"external_id":      "create-task-launch-no-start",
	}
	first, err := h.handleCreateTask(mcpTestExternalContext(ctx), makeWSMessage(t, "mcp.create_task", base))
	require.NoError(t, err)
	firstResult := selfPlacementResult(t, first)
	require.Nil(t, firstResult.Launch)

	startedRequest := make(map[string]any, len(base))
	for key, value := range base {
		startedRequest[key] = value
	}
	startedRequest["title"] = "Deduplicated start"
	startedRequest["start_agent"] = true
	startedRequest["external_id"] = "create-task-launch-deduplicated"
	created, err := h.handleCreateTask(mcpTestExternalContext(ctx), makeWSMessage(t, "mcp.create_task", startedRequest))
	require.NoError(t, err)
	createdResult := selfPlacementResult(t, created)
	require.NotNil(t, createdResult.Launch)

	retry, err := h.handleCreateTask(mcpTestExternalContext(ctx), makeWSMessage(t, "mcp.create_task", startedRequest))
	require.NoError(t, err)
	retryResult := selfPlacementResult(t, retry)
	require.True(t, retryResult.Deduplicated)
	require.Nil(t, retryResult.Launch)
}

func TestResolveMCPInheritedExecutorsReportsInheritedSelection(t *testing.T) {
	f := newSelfPlacementFixture(t)
	require.NoError(t, f.repo.CreateExecutor(f.ctx, &models.Executor{
		ID: "inherited-executor", Name: "Remote", Type: models.ExecutorTypeSSH,
		Status: models.ExecutorStatusActive, Resumable: true,
	}))
	require.NoError(t, f.repo.CreateExecutorProfile(f.ctx, &models.ExecutorProfile{
		ID: "inherited-profile", ExecutorID: "inherited-executor", Name: "Build",
	}))
	require.NoError(t, f.repo.CreateTaskSession(f.ctx, &models.TaskSession{
		ID: "parent-session", TaskID: f.parent.ID, ExecutorProfileID: "inherited-profile",
		AgentProfileID: "parent-agent", State: models.TaskSessionStateWaitingForInput, IsPrimary: true,
	}))
	agentProfileID := ""
	executorID, profileID, inherited, err := f.h.resolveMCPInheritedExecutors(
		f.ctx, &models.Task{ParentID: f.parent.ID}, &agentProfileID, "", "",
	)
	require.NoError(t, err)
	require.Empty(t, executorID)
	require.Equal(t, "inherited-profile", profileID)
	require.True(t, inherited)

	agentProfileID = ""
	executorID, profileID, inherited, err = f.h.resolveMCPInheritedExecutors(
		f.ctx, &models.Task{ParentID: f.parent.ID}, &agentProfileID, "explicit-profile", "",
	)
	require.NoError(t, err)
	require.Empty(t, executorID)
	require.Equal(t, "explicit-profile", profileID)
	require.False(t, inherited)
}
