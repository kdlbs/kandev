//go:build linux || darwin

package process

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/server/process/probe"
	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/pkg/agent"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProviderReplacementWorkloadIdentityExcludesWorkspaceProcesses(t *testing.T) {
	// A suite run from inside a Kandev session inherits that session's marker.
	t.Setenv(probe.ProviderWorkloadEnvKey, "")
	require.NoError(t, os.Unsetenv(probe.ProviderWorkloadEnvKey))
	cfg := persistentRestartConfig(t.TempDir())
	cfg.Protocol = agent.ProtocolCodexAppServer
	cfg.SessionID = "same-session"
	cfg.AgentEnv = append(cfg.AgentEnv, "KANDEV_SESSION_ID=same-session")
	mgr := newRestartManager(t, cfg)
	start := time.Now()
	startRestartManager(t, mgr)
	command, env := fixtureShellExec("sleep 60")
	_, err := mgr.StartProcess(context.Background(), StartProcessRequest{SessionID: "same-session", Kind: types.ProcessKindDev, Command: command, Env: env})
	require.NoError(t, err)
	providerEnv := mgr.cmd.Env
	require.Equal(t, mgr.ProcessManagerID(), environmentMapFromSlice(providerEnv)["KANDEV_PROVIDER_WORKLOAD_ID"], "only the provider command must carry its workload identity")
	workspace, err := mgr.CommandEnvironment()
	require.NoError(t, err)
	for key := range workspace {
		require.False(t, strings.HasPrefix(key, "KANDEV_PROVIDER_WORKLOAD"))
	}
	observer, ok := any(mgr).(interface {
		ProviderBackgroundWorkloads(time.Time) (probe.Result, error)
	})
	require.True(t, ok)
	result, err := observer.ProviderBackgroundWorkloads(start)
	require.NoError(t, err)
	require.Equal(t, probe.ResultSettled, result, "same-session workspace work must not block provider replacement")
	orphan := fixtureCmd("sleep 60")
	orphan.Env = append(orphan.Env, "KANDEV_PROVIDER_WORKLOAD_ID="+mgr.ProcessManagerID())
	require.NoError(t, orphan.Start())
	t.Cleanup(func() { _ = orphan.Process.Kill(); _ = orphan.Wait() })
	// The child must be visible to the process table and its environment reader.
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		result, err := observer.ProviderBackgroundWorkloads(start)
		if assert.NoError(c, err) {
			assert.Equal(c, probe.ResultLive, result, "a reparented provider workload must still block retirement")
		}
	}, 5*time.Second, 25*time.Millisecond)
}
