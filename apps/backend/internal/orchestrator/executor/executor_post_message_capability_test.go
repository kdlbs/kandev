package executor

import (
	"context"
	"testing"

	mcpprofile "github.com/kdlbs/kandev/apps/backend/internal/mcp/profile"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestResolveTaskSessionMCPProfile_PostMessageOnlyForClaudeACPQuestionSessions(t *testing.T) {
	claude := map[string]interface{}{"agent_id": "agent-row-uuid", "agent_name": "claude-acp"}
	codex := map[string]interface{}{"agent_id": "claude-acp", "agent_name": "codex-acp"}
	tests := []struct {
		name     string
		task     *models.Task
		session  *models.TaskSession
		wantPost bool
	}{
		{
			name:     "claude kanban task",
			task:     &models.Task{ID: "task"},
			session:  &models.TaskSession{ID: "session", TaskID: "task", AgentProfileSnapshot: claude},
			wantPost: true,
		},
		{
			name:     "claude office task",
			task:     &models.Task{ID: "task", IsFromOffice: true},
			session:  &models.TaskSession{ID: "session", TaskID: "task", AgentProfileSnapshot: claude},
			wantPost: true,
		},
		{
			name: "claude configuration session",
			task: &models.Task{ID: "task"},
			session: &models.TaskSession{ID: "session", TaskID: "task", AgentProfileSnapshot: claude,
				Metadata: map[string]interface{}{"config_mode": true}},
			wantPost: true,
		},
		{
			name:     "codex kanban task",
			task:     &models.Task{ID: "task"},
			session:  &models.TaskSession{ID: "session", TaskID: "task", AgentProfileSnapshot: codex},
			wantPost: false,
		},
		{
			name:     "session without agent snapshot",
			task:     &models.Task{ID: "task"},
			session:  &models.TaskSession{ID: "session", TaskID: "task"},
			wantPost: false,
		},
		{
			name:     "claude autopilot root has no question tool",
			task:     &models.Task{ID: "task", Autopilot: true},
			session:  &models.TaskSession{ID: "session", TaskID: "task", AgentProfileSnapshot: claude},
			wantPost: false,
		},
		{
			name:     "claude passthrough session has no question tool",
			task:     &models.Task{ID: "task"},
			session:  &models.TaskSession{ID: "session", TaskID: "task", AgentProfileSnapshot: claude, IsPassthrough: true},
			wantPost: false,
		},
		{
			name:     "claude automation task has no question tool",
			task:     &models.Task{ID: "task", Origin: models.TaskOriginAutomationRun},
			session:  &models.TaskSession{ID: "session", TaskID: "task", AgentProfileSnapshot: claude},
			wantPost: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newMockRepository()
			repo.tasks[tt.task.ID] = tt.task
			repo.sessions[tt.session.ID] = tt.session
			exec := newTestExecutor(t, &mockAgentManager{}, repo)

			profile, err := exec.ResolveTaskSessionMCPProfile(context.Background(), tt.task.ID, tt.session, false)
			require.NoError(t, err)
			require.Equal(t, tt.wantPost, profile.HasCapability(mcpprofile.CapabilityPostMessage))
			if tt.wantPost {
				require.True(t, profile.HasCapability(mcpprofile.CapabilityUserQuestion))
			}
		})
	}
}
