package acp

import (
	"strings"
	"testing"

	acp "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/stretchr/testify/require"
)

func TestProviderReplacementACPRequiresNativeRestoreAndHTTP(t *testing.T) {
	a := &Adapter{cfg: &shared.Config{}, agentID: "opencode-acp", agentInfo: &AgentInfo{Name: "agent"}}
	a.capabilities.McpCapabilities.Http = true
	require.False(t, a.ProviderMCPReplacementSupported())
	a.capabilities.LoadSession = true
	require.Equal(t, shared.ProviderWorkloadProbeSupported(), a.ProviderMCPReplacementSupported())
	a.capabilities.LoadSession = false
	a.capabilities.SessionCapabilities.Resume = &acp.SessionResumeCapabilities{}
	require.Equal(t, shared.ProviderWorkloadProbeSupported(), a.ProviderMCPReplacementSupported())
	a.cfg.ProjectMCPDelivery = &types.ProjectMCPDelivery{}
	require.False(t, a.ProviderMCPReplacementSupported())
	a.cfg.ProjectMCPDelivery = nil
	a.capabilities.McpCapabilities.Http = false
	require.False(t, a.ProviderMCPReplacementSupported())
}

func TestProviderReplacementACPPiUsesBoundProjectDelivery(t *testing.T) {
	a := &Adapter{cfg: &shared.Config{}, agentID: types.ProjectMCPDeliveryAgentPi, agentInfo: &AgentInfo{Name: "Pi"}}
	a.capabilities.LoadSession = true
	require.False(t, a.ProviderMCPReplacementSupported())
	a.cfg.ProjectMCPDelivery = &types.ProjectMCPDelivery{Version: 1, Strategy: types.ProjectMCPDeliveryStrategyPi, Workspace: t.TempDir(), TaskID: "task", InstanceID: "instance", BindingDigest: strings.Repeat("a", 64), Packages: []string{"core"}}
	require.NoError(t, a.cfg.ProjectMCPDelivery.Validate())
	require.True(t, a.ProviderMCPReplacementSupported())
	a.agentID = "opencode-acp"
	require.False(t, a.ProviderMCPReplacementSupported())
	a.agentID = cursorAgentID
	a.cfg.ProjectMCPDelivery = nil
	a.capabilities.McpCapabilities.Http = true
	require.True(t, a.ProviderMCPReplacementSupported())
}
