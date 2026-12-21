package process

import (
	"context"
	"runtime"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/shell"
	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/common/launchwrapper"
	"github.com/kandev/kandev/internal/common/opencode"
	"github.com/stretchr/testify/require"
)

const reloadSentinelKey = "KANDEV_WORKSPACE_SENTINEL"

func configureReload(t *testing.T, mgr *Manager, env map[string]string, reload *types.AgentEnvironmentReload) {
	t.Helper()
	require.NoError(t, mgr.ConfigureRuntimeWithAuthPolicy("", fixtureArgs(), true, env, "", nil, false, false, false,
		nil, nil, opencode.Runtime{}, launchwrapper.Spec{}, "", false, nil, nil, reload))
}

// refreshProvider runs a provider-only MCP refresh that adds a provider-scoped
// secret, so the manager retains its workspace environment.
func refreshProvider(t *testing.T, mgr *Manager) {
	t.Helper()
	ctx := context.Background()
	source, err := mgr.stopProviderForReplacement(ctx, mgr.ProcessGeneration())
	require.NoError(t, err)
	env := environmentMapFromSlice(mgr.agentEnvSnapshot())
	env["KANDEV_PROVIDER_SCOPE_SECRET"] = "provider-only"
	source, err = mgr.configureProviderForReplacement(source, fixtureArgs(), env)
	require.NoError(t, err)
	_, err = mgr.startProviderForReplacement(ctx, source)
	require.NoError(t, err)
	require.NoError(t, mgr.StopAgentProcess(ctx))
}

// @covers AC-EXECUTORS-SESSION-ENV-RELOAD-001.1
func TestEnvironmentReloadUpdatesRetainedWorkspaceEnvironment(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("this fixture requires Unix PTYs; Windows uses ConPTY")
	}
	cfg := persistentRestartConfig(t.TempDir())
	cfg.AgentEnv = append(cfg.AgentEnv, reloadSentinelKey+"=original", "KANDEV_RELOAD_REMOVED=1")
	mgr := newRestartManager(t, cfg)
	startRestartManager(t, mgr)
	refreshProvider(t, mgr)

	configureReload(t, mgr, map[string]string{reloadSentinelKey: "reloaded"},
		&types.AgentEnvironmentReload{UnsetEnv: []string{"KANDEV_RELOAD_REMOVED"}})

	commands, err := mgr.CommandEnvironment()
	require.NoError(t, err)
	require.Equal(t, "reloaded", commands[reloadSentinelKey])
	require.NotContains(t, commands, "KANDEV_RELOAD_REMOVED")
	require.NotContains(t, commands, "KANDEV_PROVIDER_SCOPE_SECRET")
	require.Equal(t, "reloaded", environmentMapFromSlice(mgr.trackerGitEnvironment())[reloadSentinelKey])
	started, err := mgr.StartTerminalShell(shell.DefaultConfig(cfg.WorkDir), types.ShellTerminalStartRequest{TerminalID: "after-reload"})
	require.NoError(t, err)
	require.True(t, started.Created)
	terminal, ok := mgr.ShellManager().Get("after-reload")
	require.True(t, ok)
	require.Equal(t, "reloaded", terminal.Config().Env[reloadSentinelKey])
	require.NotContains(t, terminal.Config().Env, "KANDEV_PROVIDER_SCOPE_SECRET")
	require.Equal(t, "provider-only", environmentMapFromSlice(mgr.agentEnvSnapshot())["KANDEV_PROVIDER_SCOPE_SECRET"])
}

// An ordinary configure after a provider refresh leaves the retained
// workspace environment unchanged.
func TestConfigureWithoutReloadKeepsRetainedWorkspaceEnvironment(t *testing.T) {
	cfg := persistentRestartConfig(t.TempDir())
	cfg.AgentEnv = append(cfg.AgentEnv, reloadSentinelKey+"=original")
	mgr := newRestartManager(t, cfg)
	startRestartManager(t, mgr)
	refreshProvider(t, mgr)

	configureReload(t, mgr, map[string]string{reloadSentinelKey: "changed"}, nil)

	commands, err := mgr.CommandEnvironment()
	require.NoError(t, err)
	require.Equal(t, "original", commands[reloadSentinelKey])
}
