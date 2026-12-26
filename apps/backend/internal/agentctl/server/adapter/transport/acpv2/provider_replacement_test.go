package acpv2

import (
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	p "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/stretchr/testify/require"
)

func TestProviderReplacementV2(t *testing.T) {
	f := newWireFixture(t)
	a := f.adapter
	a.cfg.AgentBackgroundWorkEnabled = true
	require.False(t, a.ProviderMCPReplacementSupported())
	f.initialize()
	require.Equal(t, shared.ProviderWorkloadProbeSupported(), a.ProviderMCPReplacementSupported())
	for _, name := range []string{"kandev-configuration", "kandev-diagnostics"} {
		servers := []types.McpServer{{Name: "kandev", Type: "http", URL: "http://localhost/core", BuiltinPackage: p.PackageCore}, {Name: name, Type: "http", URL: "http://localhost/" + name, BuiltinPackage: p.BuiltinPackageForRuntimeName(name)}}
		done := asyncCall(func() error { return a.ResumeWithMCPConfig(f.ctx, fixtureSession, servers) })
		req := f.read("session/resume")
		require.Equal(t, fixtureSession, req.Params["sessionId"])
		list := req.Params["mcpServers"].([]any)
		require.Len(t, list, 2)
		require.Equal(t, name, list[1].(map[string]any)["name"])
		f.reply(req, map[string]any{})
		require.Error(t, a.ProviderMCPReplacementReady(f.ctx))
		f.update(fixtureSession, map[string]any{"sessionUpdate": "replay_complete"})
		require.NoError(t, f.wait(done))
		f.event(streams.EventTypeSessionStatus)
		f.event(streams.EventTypeSessionModels)
		require.NoError(t, a.ProviderMCPReplacementReady(f.ctx))
		_, ok := a.RecordedProviderSettlementStart(fixtureSession)
		require.True(t, ok)
		_, ok = a.RecordedProviderSettlementStart("wrong-session")
		require.False(t, ok)
		_, ok = a.RecordedTurnStart(fixtureSession)
		require.False(t, ok)
	}
	addBackgroundTerminal(f, "terminal")
	f.update(fixtureSession, backgroundState(backgroundEntries("terminal"), true))
	require.NotEmpty(t, backgroundEventsBeforeMarker(f, "marker"))
	require.Error(t, a.ProviderMCPReplacementReady(f.ctx))
}

func TestProviderReplacementReplayRetainsActivityWithoutDisplay(t *testing.T) {
	f := newWireFixture(t)
	f.initialize()
	done := asyncCall(func() error { return f.adapter.ResumeWithMCPConfig(f.ctx, fixtureSession, nil) })
	req := f.read("session/resume")
	f.update(fixtureSession, backgroundState(backgroundEntries("terminal"), true))
	f.update(fixtureSession, map[string]any{"sessionUpdate": "replay_complete"})
	f.reply(req, map[string]any{})
	require.NoError(t, f.wait(done))
	require.Error(t, f.adapter.ProviderMCPReplacementReady(f.ctx))
}
