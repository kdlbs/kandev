package executor

import (
	"context"
	"testing"

	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestAuthorToolsCapabilityAdmission(t *testing.T) {
	kanbanTask := &models.Task{ID: "task"}
	kanbanSession := &models.TaskSession{ID: "session", TaskID: "task"}

	t.Run("granted only when the check allows", func(t *testing.T) {
		repo := newMockRepository()
		repo.tasks[kanbanTask.ID] = kanbanTask
		repo.sessions[kanbanSession.ID] = kanbanSession
		exec := newTestExecutor(t, &mockAgentManager{}, repo)
		var checkedTask, checkedSession string
		allow := true
		exec.SetPluginAuthoring(func(_ context.Context, taskID, sessionID string) bool {
			checkedTask, checkedSession = taskID, sessionID
			return allow
		})

		profile, err := exec.ResolveTaskSessionMCPProfile(context.Background(), kanbanTask.ID, kanbanSession, true)
		require.NoError(t, err)
		require.True(t, profile.HasCapability(mcpprofile.CapabilityPluginAuthoring))
		require.Equal(t, "task", checkedTask)
		require.Equal(t, "session", checkedSession)

		allow = false
		profile, err = exec.ResolveTaskSessionMCPProfile(context.Background(), kanbanTask.ID, kanbanSession, true)
		require.NoError(t, err)
		require.False(t, profile.HasCapability(mcpprofile.CapabilityPluginAuthoring))
	})

	t.Run("never granted to passthrough sessions", func(t *testing.T) {
		passthrough := &models.TaskSession{ID: "session", TaskID: "task", IsPassthrough: true}
		repo := newMockRepository()
		repo.tasks[kanbanTask.ID] = kanbanTask
		repo.sessions[passthrough.ID] = passthrough
		exec := newTestExecutor(t, &mockAgentManager{}, repo)
		called := false
		exec.SetPluginAuthoring(func(context.Context, string, string) bool {
			called = true
			return true
		})
		profile, err := exec.ResolveTaskSessionMCPProfile(context.Background(), kanbanTask.ID, passthrough, true)
		require.NoError(t, err)
		require.False(t, profile.HasCapability(mcpprofile.CapabilityPluginAuthoring))
		require.False(t, called)
	})

	t.Run("never granted outside kanban task surface", func(t *testing.T) {
		cases := []struct {
			name    string
			task    *models.Task
			session *models.TaskSession
		}{
			{"office task", &models.Task{ID: "task", IsFromOffice: true}, &models.TaskSession{ID: "session", TaskID: "task"}},
			{"config session", &models.Task{ID: "task"}, &models.TaskSession{ID: "session", TaskID: "task", Metadata: map[string]interface{}{"config_mode": true}}},
			{"automation task", &models.Task{ID: "task", Origin: models.TaskOriginAutomationRun}, &models.TaskSession{ID: "session", TaskID: "task"}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				repo := newMockRepository()
				repo.tasks[tc.task.ID] = tc.task
				repo.sessions[tc.session.ID] = tc.session
				exec := newTestExecutor(t, &mockAgentManager{}, repo)
				called := false
				exec.SetPluginAuthoring(func(context.Context, string, string) bool {
					called = true
					return true
				})
				profile, err := exec.ResolveTaskSessionMCPProfile(context.Background(), tc.task.ID, tc.session, true)
				require.NoError(t, err)
				require.False(t, profile.HasCapability(mcpprofile.CapabilityPluginAuthoring))
				require.False(t, called)
			})
		}
	})

	t.Run("nil check grants nothing", func(t *testing.T) {
		repo := newMockRepository()
		repo.tasks[kanbanTask.ID] = kanbanTask
		repo.sessions[kanbanSession.ID] = kanbanSession
		exec := newTestExecutor(t, &mockAgentManager{}, repo)
		profile, err := exec.ResolveTaskSessionMCPProfile(context.Background(), kanbanTask.ID, kanbanSession, true)
		require.NoError(t, err)
		require.False(t, profile.HasCapability(mcpprofile.CapabilityPluginAuthoring))
	})
}
