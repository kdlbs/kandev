package process

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/acp"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/stretchr/testify/require"
)

type wakeupHoldTestACPAdapter struct {
	*acp.Adapter
}

func (a *wakeupHoldTestACPAdapter) GetAgentInfo() *adapter.AgentInfo {
	info := a.Adapter.GetAgentInfo()
	if info == nil {
		return nil
	}
	return &adapter.AgentInfo{Name: info.Name, Version: info.Version}
}

func TestControlWakeupsAppliesNativeClaudeHold(t *testing.T) {
	manager := NewManager(&config.InstanceConfig{WorkDir: t.TempDir()}, logger.Default())
	transport := acp.NewAdapter(&shared.Config{AgentID: "claude-acp"}, logger.Default())
	agentAdapter := &wakeupHoldTestACPAdapter{Adapter: transport}
	t.Cleanup(func() { _ = transport.Close() })
	manager.SetAdapterForTest(agentAdapter)

	paused := manager.ControlWakeups(context.Background(), streams.BackgroundWorkActionRequest{
		Action: streams.SessionActionWakeups, Data: streams.WakeupPaused,
	})
	require.True(t, paused.Success)
	require.Equal(t, streams.WakeupPaused, paused.Wakeups)

	enabled := manager.ControlWakeups(context.Background(), streams.BackgroundWorkActionRequest{
		Action: streams.SessionActionWakeups, Data: streams.WakeupEnabled,
	})
	require.True(t, enabled.Success)
	require.Equal(t, streams.WakeupEnabled, enabled.Wakeups)
}
