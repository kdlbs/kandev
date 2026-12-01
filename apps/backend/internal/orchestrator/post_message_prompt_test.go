package orchestrator

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newPostMessageGuidanceService(t *testing.T, agentID string) *Service {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task", "session", models.TaskSessionStateCreated)
	session, err := repo.GetTaskSession(ctx, "session")
	require.NoError(t, err)
	session.AgentProfileSnapshot = map[string]interface{}{"agent_id": "agent-row-uuid", "agent_name": agentID}
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	return createTestServiceWithScheduler(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{repoForExecutionLookup: repo})
}

func TestPostMessageGuidanceFollowsResolvedCapability(t *testing.T) {
	for _, tt := range []struct {
		agentID string
		want    bool
	}{
		{agentID: "claude-acp", want: true},
		{agentID: "codex-acp", want: false},
	} {
		t.Run(tt.agentID, func(t *testing.T) {
			svc := newPostMessageGuidanceService(t, tt.agentID)

			enabled, err := svc.TaskSessionPostMessageGuidance(context.Background(), "task", "session")
			require.NoError(t, err)
			assert.Equal(t, tt.want, enabled)

			prompt := svc.applyLaunchPromptContext(context.Background(), launchPromptContext{
				prompt: "explain then ask", taskID: "task", sessionID: "session",
			})
			if tt.want {
				assert.Contains(t, prompt, "- post_message_kandev(content):")
			} else {
				assert.NotContains(t, prompt, "post_message_kandev")
			}
		})
	}
}

func TestTaskSessionPostMessageGuidanceRejectsMismatchedPair(t *testing.T) {
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-a", "session-a", models.TaskSessionStateCreated)
	seedTaskAndSession(t, repo, "task-b", "session-b", models.TaskSessionStateCreated)

	_, err := (&Service{repo: repo}).TaskSessionPostMessageGuidance(context.Background(), "task-a", "session-b")
	require.ErrorIs(t, err, ErrTaskSessionPairMismatch)
}

func TestPostMessageGuidanceWithoutExecutorIsDisabled(t *testing.T) {
	assert.False(t, (&Service{}).postMessageGuidance(context.Background(), "task", "session"))
}
