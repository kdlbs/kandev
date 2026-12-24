package executor

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func TestPrepareSession_AllowsEnvironmentSetupOriginsWithoutAgentProfile(t *testing.T) {
	for _, origin := range []string{models.TaskOriginEnvironmentSetup, models.TaskOriginEnvironmentCheck} {
		t.Run(origin, func(t *testing.T) {
			repo := newMockRepository()
			task := &v1.Task{ID: "task-setup", WorkspaceID: "workspace-123", Title: "Setup"}
			repo.tasks[task.ID] = &models.Task{
				ID:          task.ID,
				WorkspaceID: task.WorkspaceID,
				Origin:      origin,
			}
			exec := newTestExecutor(t, &mockAgentManager{}, repo)

			sessionID, err := exec.PrepareSession(
				context.Background(), task, "", "executor-123", "", "step-123",
			)
			require.NoError(t, err)
			require.NotEmpty(t, sessionID)
		})
	}
}

type setupAuthorizationReader struct {
	authorized bool
	err        error
	calls      int
}

func (r *setupAuthorizationReader) ResolveEnvironmentSetupLaunch(
	context.Context, EnvironmentSetupLaunchRequest,
) (*lifecycle.EnvironmentSetupLaunch, error) {
	return nil, nil
}

func (r *setupAuthorizationReader) EnvironmentSetupSessionAuthorized(
	context.Context, string, string,
) (bool, error) {
	r.calls++
	return r.authorized, r.err
}

func TestResolveTaskSessionMCPProfile_GrantsEnvironmentSetupCapabilityByRunAuthorization(t *testing.T) {
	reader := &setupAuthorizationReader{authorized: true}
	exec := newTestExecutor(t, &mockAgentManager{}, newMockRepository())
	exec.SetEnvironmentSetupReader(reader)
	taskID := "task-setup"
	exec.repo.(*mockRepository).tasks[taskID] = &models.Task{
		ID:     taskID,
		Origin: models.TaskOriginEnvironmentSetup,
	}
	session := &models.TaskSession{ID: "session-setup", TaskID: taskID}

	profile, err := exec.resolveTaskSessionMCPProfile(context.Background(), taskID, session, false)
	require.NoError(t, err)
	require.True(t, profile.HasCapability(mcpprofile.CapabilityEnvironmentSetup))
	require.Equal(t, 1, reader.calls)

	reader.authorized = false
	profile, err = exec.resolveTaskSessionMCPProfile(context.Background(), taskID, session, false)
	require.NoError(t, err)
	require.False(t, profile.HasCapability(mcpprofile.CapabilityEnvironmentSetup))

	reader.err = errors.New("authorization lookup failed")
	_, err = exec.resolveTaskSessionMCPProfile(context.Background(), taskID, session, false)
	require.ErrorContains(t, err, "authorization lookup failed")
}

func TestResolveTaskSessionMCPProfile_DoesNotGrantEnvironmentSetupToOtherTasks(t *testing.T) {
	reader := &setupAuthorizationReader{authorized: true}
	repo := newMockRepository()
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	exec.SetEnvironmentSetupReader(reader)
	taskID := "task-normal"
	repo.tasks[taskID] = &models.Task{ID: taskID}
	session := &models.TaskSession{ID: "session-normal", TaskID: taskID}

	profile, err := exec.resolveTaskSessionMCPProfile(context.Background(), taskID, session, false)
	require.NoError(t, err)
	require.False(t, profile.HasCapability(mcpprofile.CapabilityEnvironmentSetup))
	require.Zero(t, reader.calls)
}
