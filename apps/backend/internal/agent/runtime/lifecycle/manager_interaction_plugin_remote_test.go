package lifecycle

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/executor"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

func pluginRemoteExecutionManager(t *testing.T) *Manager {
	t.Helper()
	store := NewExecutionStore()
	require.NoError(t, store.Add(&AgentExecution{
		ID:          "exec-plugin",
		SessionID:   "session-plugin",
		RuntimeName: executor.NamePluginRemote,
		Status:      v1.AgentStatusRunning,
	}))
	return &Manager{executionStore: store}
}

func TestIsRemoteSession_PluginRemoteRuntime(t *testing.T) {
	require.True(t, pluginRemoteExecutionManager(t).IsRemoteSession(context.Background(), "session-plugin"))
}

func TestShouldUseContainerShell_PluginRemoteRuntime(t *testing.T) {
	t.Run("in-memory execution", func(t *testing.T) {
		require.True(t, pluginRemoteExecutionManager(t).ShouldUseContainerShell(context.Background(), "session-plugin"))
	})

	t.Run("not in memory, DB returns plugin remote runtime only", func(t *testing.T) {
		provider := &mockWorkspaceInfoProvider{infos: map[string]*WorkspaceInfo{
			"session-plugin-db": {RuntimeName: executor.NamePluginRemote},
		}}
		mgr := &Manager{executionStore: NewExecutionStore(), workspaceInfoProvider: provider}
		require.True(t, mgr.IsRemoteSession(context.Background(), "session-plugin-db"))
		require.True(t, mgr.ShouldUseContainerShell(context.Background(), "session-plugin-db"))
	})
}
