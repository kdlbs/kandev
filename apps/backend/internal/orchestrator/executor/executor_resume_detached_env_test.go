package executor

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

// A session whose environment was reset has no environment binding. Its resume
// creates a new environment, and the agent execution must carry that
// environment's ID so terminals and workspace lookups bind to it.
func TestResumeSession_DetachedSessionLaunchesWithNewEnvironmentID(t *testing.T) {
	repo := newMockRepository()
	setupLiveResumeTestFixture(repo)
	session := repo.sessions["sess-1"]
	session.State = models.TaskSessionStateCancelled
	require.Empty(t, session.TaskEnvironmentID)

	var launchedEnvironmentID string
	agentMgr := &mockAgentManager{launchAgentFunc: func(_ context.Context, req *LaunchAgentRequest) (*LaunchAgentResponse, error) {
		launchedEnvironmentID = req.TaskEnvironmentID
		return &LaunchAgentResponse{AgentExecutionID: "exec-detached", Status: v1.AgentStatusStarting}, nil
	}}
	exec := newTestExecutor(t, agentMgr, repo)

	_, err := exec.ResumeSession(t.Context(), session, true)
	require.NoError(t, err)

	require.NotEmpty(t, launchedEnvironmentID, "the resumed execution has no environment ID")
	environment, err := repo.GetTaskEnvironmentByTaskID(t.Context(), "task-1")
	require.NoError(t, err)
	require.NotNil(t, environment)
	require.Equal(t, environment.ID, launchedEnvironmentID)
	require.Equal(t, environment.ID, repo.sessions["sess-1"].TaskEnvironmentID)
}
