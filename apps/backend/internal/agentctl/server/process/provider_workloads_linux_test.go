package process

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/server/process/probe"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func TestProviderReplacementProtectedCursor(t *testing.T) {
	const flag = "KANDEV_TEST_PROTECTED_PROVIDER"
	if root := os.Getenv(flag); root != "" {
		require.NoError(t, unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0))
		require.NoError(t, os.WriteFile(filepath.Join(root, "ready"), nil, 0600))
		for {
			if _, err := os.Stat(filepath.Join(root, "launch")); err == nil {
				require.NoError(t, exec.Command("sleep", "60").Run())
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	cfg := persistentRestartConfig(t.TempDir())
	cfg.AgentType = cursorProjectAgent
	cfg.AgentArgs = []string{os.Args[0], "-test.run=^TestProviderReplacementProtectedCursor$"}
	cfg.AgentEnv = []string{flag + "=" + cfg.WorkDir, "PATH=" + os.Getenv("PATH")}
	mgr := newRestartManager(t, cfg)
	start := time.Now()
	mgr.cmd = exec.Command(cfg.AgentArgs[0], cfg.AgentArgs[1:]...)
	mgr.cmd.Env = append(slices.Clone(cfg.AgentEnv), probe.ProviderWorkloadEnvKey+"="+mgr.ProcessManagerID())
	setAgentProcGroup(mgr.cmd)
	require.NoError(t, mgr.cmd.Start())
	t.Cleanup(func() { _ = killProcessGroup(mgr.cmd.Process.Pid); _ = mgr.cmd.Wait() })
	require.Eventually(t, func() bool { _, err := os.Stat(filepath.Join(cfg.WorkDir, "ready")); return err == nil }, 5*time.Second, 20*time.Millisecond)
	result, err := mgr.ProviderBackgroundWorkloads(start)
	require.NoError(t, err)
	require.Equal(t, probe.ResultSettled, result)
	result, _ = probe.ProbeCursorWorkloads(mgr.cmd, start, "foreign")
	require.Equal(t, probe.ResultUnknown, result)
	require.NoError(t, os.WriteFile(filepath.Join(cfg.WorkDir, "launch"), nil, 0600))
	require.Eventually(t, func() bool {
		result, err := mgr.ProviderBackgroundWorkloads(start)
		return err == nil && result == probe.ResultLive
	}, 5*time.Second, 25*time.Millisecond)
}
