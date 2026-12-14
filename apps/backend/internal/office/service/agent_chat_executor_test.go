package service

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/office/models"
)

func TestAgentChatExecutorUsesSelectedOrSoleActiveProject(t *testing.T) {
	ctx := t.Context()
	repo := newClearAutoPauseTestRepo(t)
	si := &SchedulerIntegration{svc: &Service{repo: repo}}
	agent := &models.AgentInstance{ID: "agent", WorkspaceID: "workspace", Name: "Developer", Role: models.AgentRoleWorker}
	require.NoError(t, repo.CreateAgentInstance(ctx, agent))
	project := &models.Project{WorkspaceID: agent.WorkspaceID, Name: "First", Status: models.ProjectStatusActive, ExecutorConfig: `{"type":"local_pc"}`}
	another := &models.Project{WorkspaceID: agent.WorkspaceID, Name: "Second", Status: models.ProjectStatusActive, ExecutorConfig: `{"type":"local_docker"}`}
	require.NoError(t, repo.CreateProject(ctx, project))
	require.NoError(t, repo.CreateProject(ctx, another))
	const payload = `{"agent_chat":true}`
	cfg, err := si.resolveExecutorForRun(ctx, agent, payload, another.ID)
	require.NoError(t, err)
	require.Equal(t, "local_docker", cfg.Type)
	_, err = si.resolveExecutorForRun(ctx, agent, payload, "")
	require.ErrorContains(t, err, "no executor configuration")
	another.Status = models.ProjectStatusArchived
	require.NoError(t, repo.UpdateProject(ctx, another))
	cfg, err = si.resolveExecutorForRun(ctx, agent, payload, "")
	require.NoError(t, err)
	require.Equal(t, "local_pc", cfg.Type)
}
