package orchestrator

import (
	"context"
	"errors"
	"testing"

	agentruntime "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/executor"
	sqliterepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newPostMessageGuidanceService(t *testing.T, agentID string) *Service {
	t.Helper()
	return newPostMessageGuidanceServiceWith(t, agentID, func(repo *sqliterepo.Repository) executor.AgentManagerClient {
		return &mockAgentManager{repoForExecutionLookup: repo}
	})
}

func newPostMessageGuidanceServiceWith(t *testing.T, agentID string, agents func(*sqliterepo.Repository) executor.AgentManagerClient) *Service {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task", "session", models.TaskSessionStateCreated)
	session, err := repo.GetTaskSession(ctx, "session")
	require.NoError(t, err)
	session.AgentProfileSnapshot = map[string]interface{}{"agent_id": "agent-row-uuid", "agent_name": agentID}
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	return createTestServiceWithScheduler(repo, newMockStepGetter(), newMockTaskRepo(), agents(repo))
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

func TestPostMessageGuidanceFollowsTheExecutionsDurableDelivery(t *testing.T) {
	for _, tt := range []struct {
		name       string
		execution  string
		capability agentruntime.DurableDeliveryCapability
		advertised bool
		want       bool
	}{
		{name: "durable execution", execution: "exec", capability: agentruntime.DurableDeliveryCapability{Durable: true}, advertised: true, want: true},
		{name: "execution without durable storage", execution: "exec", advertised: true, want: false},
		{name: "legacy execution", execution: "exec", want: false},
		{name: "no execution yet", want: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc := newPostMessageGuidanceServiceWith(t, "claude-acp", func(*sqliterepo.Repository) executor.AgentManagerClient {
				return &durableDeliveryTestAgentManager{
					mockAgentManager: &mockAgentManager{getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
						if tt.execution == "" {
							return "", errors.New("no execution found")
						}
						return tt.execution, nil
					}},
					capability: tt.capability,
					advertised: tt.advertised,
				}
			})

			enabled, err := svc.TaskSessionPostMessageGuidance(context.Background(), "task", "session")
			require.NoError(t, err)
			assert.Equal(t, tt.want, enabled)
		})
	}
}
