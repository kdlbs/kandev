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
	authorized       bool
	launchAuthorized bool
	err              error
	calls            int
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

func (r *setupAuthorizationReader) EnvironmentSetupLaunchSessionAuthorized(
	context.Context, string, *models.TaskSession,
) (bool, error) {
	return r.launchAuthorized, r.err
}

func TestPrepareMCPLaunchUsesFirstLaunchAuthorizationWithoutSavedEnvironment(t *testing.T) {
	reader := &setupAuthorizationReader{launchAuthorized: true}
	repo := newMockRepository()
	repo.tasks["task-first-launch"] = &models.Task{ID: "task-first-launch", WorkspaceID: "workspace-1"}
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	exec.SetEnvironmentSetupReader(reader)
	session := &models.TaskSession{ID: "session-first-launch", TaskID: "task-first-launch", ExecutorProfileID: "remote-profile"}

	prepared, err := exec.PrepareMCPLaunch(context.Background(), session.TaskID, session, true)
	require.NoError(t, err)
	profile := PreparedMCPProfile(prepared, session.TaskID, session.ID)
	require.NotNil(t, profile)
	require.True(t, profile.HasCapability(mcpprofile.CapabilityEnvironmentSetup))
	require.False(t, reader.authorized, "call-time authorization must remain independent")
}

func TestEnvironmentSetupLaunchCapabilityUsesPersistedEnvironmentAuthorization(t *testing.T) {
	reader := &setupAuthorizationReader{authorized: true}
	exec := newTestExecutor(t, &mockAgentManager{}, newMockRepository())
	exec.SetEnvironmentSetupReader(reader)
	session := &models.TaskSession{
		ID: "session-persisted-environment", TaskID: "task-persisted-environment",
		ExecutorProfileID: "remote-profile", TaskEnvironmentID: "environment-1",
	}
	profile := mcpprofile.New(mcpprofile.SurfaceKanbanTask, nil, nil)

	resolved, err := exec.addEnvironmentSetupLaunchCapability(context.Background(), session.TaskID, session, profile)
	require.NoError(t, err)
	require.True(t, resolved.HasCapability(mcpprofile.CapabilityEnvironmentSetup))
}

func TestWorkspaceOnlyLaunchIncludesEnvironmentSetupCapabilityForNextAgentStart(t *testing.T) {
	reader := &setupAuthorizationReader{launchAuthorized: true}
	repo := newMockRepository()
	repo.tasks["task-workspace-only"] = &models.Task{ID: "task-workspace-only", WorkspaceID: "workspace-1"}
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	exec.SetEnvironmentSetupReader(reader)
	session := &models.TaskSession{ID: "session-workspace-only", TaskID: "task-workspace-only", ExecutorProfileID: "remote-profile"}

	profile, err := exec.launchMCPProfile(context.Background(), session.TaskID, session, false)
	require.NoError(t, err)
	require.True(t, profile.HasCapability(mcpprofile.CapabilityEnvironmentSetup))
	require.False(t, reader.authorized, "call-time authorization must remain independent")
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

func TestResolveTaskSessionMCPProfileRequiresEnvironmentSetupAuthorizationForBoardTask(t *testing.T) {
	reader := &setupAuthorizationReader{}
	repo := newMockRepository()
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	exec.SetEnvironmentSetupReader(reader)
	taskID := "task-normal"
	repo.tasks[taskID] = &models.Task{ID: taskID}
	session := &models.TaskSession{ID: "session-normal", TaskID: taskID}

	profile, err := exec.resolveTaskSessionMCPProfile(context.Background(), taskID, session, false)
	require.NoError(t, err)
	require.False(t, profile.HasCapability(mcpprofile.CapabilityEnvironmentSetup))
	require.Equal(t, 1, reader.calls)

	reader.authorized = true
	profile, err = exec.resolveTaskSessionMCPProfile(context.Background(), taskID, session, false)
	require.NoError(t, err)
	require.True(t, profile.HasCapability(mcpprofile.CapabilityEnvironmentSetup))

	reader.calls = 0
	profile, err = exec.resolveTaskSessionMCPProfile(context.Background(), taskID,
		&models.TaskSession{ID: "passthrough", TaskID: taskID, IsPassthrough: true}, false)
	require.NoError(t, err)
	require.False(t, profile.HasCapability(mcpprofile.CapabilityEnvironmentSetup))
	require.Zero(t, reader.calls)
}
