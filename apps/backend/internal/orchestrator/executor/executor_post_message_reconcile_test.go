package executor

import (
	"context"
	"testing"

	mcpprofile "github.com/kdlbs/kandev/apps/backend/internal/mcp/profile"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

func postMessageSession(agentName string) *models.TaskSession {
	return &models.TaskSession{ID: "session", TaskID: "task",
		AgentProfileSnapshot: map[string]interface{}{"agent_id": "agent-row-uuid", "agent_name": agentName}}
}

func TestPreparedLaunchFollowsTheSessionsCurrentAgent(t *testing.T) {
	for _, tt := range []struct {
		prepared, launched string
		want               bool
	}{
		{prepared: "claude-acp", launched: "codex-acp", want: false},
		{prepared: "codex-acp", launched: "claude-acp", want: true},
	} {
		t.Run(tt.prepared+" to "+tt.launched, func(t *testing.T) {
			repo := newMockRepository()
			repo.tasks["task"] = &models.Task{ID: "task"}
			session := postMessageSession(tt.prepared)
			repo.sessions["session"] = session
			exec := newTestExecutor(t, &mockAgentManager{}, repo)

			ctx, err := exec.PrepareMCPLaunch(context.Background(), "task", session, true)
			require.NoError(t, err)
			switched := postMessageSession(tt.launched)

			profile, err := exec.launchMCPProfile(ctx, "task", switched, true)
			require.NoError(t, err)
			require.Equal(t, tt.want, profile.HasCapability(mcpprofile.CapabilityPostMessage))
			offered, err := exec.PromptOffersPostMessage(ctx, "task", switched)
			require.NoError(t, err)
			require.Equal(t, tt.want, offered)
		})
	}
}

func TestPromptOffersPostMessageKeepsTheRetainedBinding(t *testing.T) {
	repo := newMockRepository()
	repo.tasks["task"] = &models.Task{ID: "task"}
	session := postMessageSession("claude-acp")
	repo.sessions["session"] = session
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	retained := mcpprofile.New(mcpprofile.SurfaceKanbanTask, []mcpprofile.Capability{mcpprofile.CapabilityUserQuestion}, nil)
	ctx := context.WithValue(context.Background(), preparedMCPContextKey{},
		preparedMCPContext{taskID: "task", sessionID: "session", profile: retained, continuation: true})

	offered, err := exec.PromptOffersPostMessage(ctx, "task", session)
	require.NoError(t, err)
	require.False(t, offered, "a process launched without the tool must not be told to call it")

	offered, err = exec.PromptOffersPostMessage(context.Background(), "task", session)
	require.NoError(t, err)
	require.True(t, offered)
}
