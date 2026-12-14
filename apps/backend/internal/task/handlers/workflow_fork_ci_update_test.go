package handlers

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestRegisteredWorkflowForkCIOptInHTTP(t *testing.T) {
	registeredWorkflowForkCIOptIn(t, "HTTP")
}

func TestRegisteredWorkflowForkCIOptInWS(t *testing.T) {
	registeredWorkflowForkCIOptIn(t, "WS")
}

func registeredWorkflowForkCIOptIn(t *testing.T, transport string) {
	t.Helper()
	fixtures := registeredWorkflowFixtures(t)
	ctx := context.Background()
	f := fixtures[0]

	before, err := f.repo.GetWorkflow(ctx, "transport-fields")
	require.NoError(t, err)
	require.False(t, before.AutoApproveForkCI, "existing workflows start with approval off")

	result, ok := f.update(ctx, t, transport, `{"auto_approve_fork_ci":true}`)
	require.True(t, ok)
	require.True(t, result.AutoApproveForkCI)
	stored, err := fixtures[1].repo.GetWorkflow(ctx, before.ID)
	require.NoError(t, err)
	require.True(t, stored.AutoApproveForkCI)
	f.mu.Lock()
	firstEvent := f.seen[len(f.seen)-1].Data.(map[string]interface{})
	require.True(t, firstEvent["auto_approve_fork_ci"].(bool))
	require.True(t, firstEvent["auto_approve_fork_ci_changed"].(bool))
	require.True(t, firstEvent["auto_approve_fork_ci_enabled"].(bool))
	f.mu.Unlock()

	result, ok = f.update(ctx, t, transport, `{"name":"after approval"}`)
	require.True(t, ok)
	require.True(t, result.AutoApproveForkCI, "an omitted field preserves the saved opt-in")
	f.mu.Lock()
	unrelatedEvent := f.seen[len(f.seen)-1].Data.(map[string]interface{})
	require.False(t, unrelatedEvent["auto_approve_fork_ci_changed"].(bool))
	require.False(t, unrelatedEvent["auto_approve_fork_ci_enabled"].(bool))
	f.mu.Unlock()

	result, ok = f.update(ctx, t, transport, `{"auto_approve_fork_ci":false}`)
	require.True(t, ok)
	require.False(t, result.AutoApproveForkCI)
	f.mu.Lock()
	disabledEvent := f.seen[len(f.seen)-1].Data.(map[string]interface{})
	require.True(t, disabledEvent["auto_approve_fork_ci_changed"].(bool))
	require.False(t, disabledEvent["auto_approve_fork_ci_enabled"].(bool))
	f.mu.Unlock()

	source := models.WorkflowSourceGitHub
	_, err = f.repo.UpdateWorkflowFields(ctx, before.ID, models.WorkflowFieldUpdate{Source: &source})
	require.NoError(t, err)
	_, ok = f.update(ctx, t, transport, `{"auto_approve_fork_ci":true}`)
	require.False(t, ok, "a synced workflow rejects the opt-in")
	stored, err = f.repo.GetWorkflow(ctx, before.ID)
	require.NoError(t, err)
	require.False(t, stored.AutoApproveForkCI)
}
