package process

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

// @covers AC-AGENTS-ACP-V2-002.7
func TestCancelForegroundPermissionsKeepsBackgroundRequests(t *testing.T) {
	m := antigravityPermissionManager(t, &config.InstanceConfig{AgentType: "other-agent"})
	ask := func(pendingID string, background bool) <-chan permissionCallResult {
		result := startPermissionCall(m, context.Background(), &adapter.PermissionRequest{
			SessionID: "session-1", ToolCallID: pendingID, PendingID: pendingID, Title: "Read file",
			Background: background,
			Options: []adapter.PermissionOption{
				{OptionID: "allow", Name: "Allow", Kind: streams.PermissionOptionKindAllowOnce},
			},
		})
		waitPermissionEvent(t, m)
		return result
	}
	foreground, background := ask("foreground", false), ask("background", true)

	m.CancelForegroundPermissions()
	require.True(t, waitPermissionCall(t, foreground).response.Cancelled)
	pending := m.ListPendingPermissions()
	require.Len(t, pending, 1)
	require.Equal(t, "background", pending[0].PendingID)
	require.True(t, pending[0].Background)

	m.CancelPendingPermissions()
	require.True(t, waitPermissionCall(t, background).response.Cancelled)
}
