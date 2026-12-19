package acp

import (
	"runtime"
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
	require.Equal(t, runtime.GOOS == "linux", a.ProviderMCPReplacementSupported())
	a.capabilities.LoadSession = false
	a.capabilities.SessionCapabilities.Resume = &acp.SessionResumeCapabilities{}
	require.Equal(t, runtime.GOOS == "linux", a.ProviderMCPReplacementSupported())
	a.cfg.ProjectMCPDelivery = &types.ProjectMCPDelivery{}
	require.False(t, a.ProviderMCPReplacementSupported())
	a.cfg.ProjectMCPDelivery = nil
	a.capabilities.McpCapabilities.Http = false
	require.False(t, a.ProviderMCPReplacementSupported())
}
