package process

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/server/process/probe"
	"github.com/stretchr/testify/require"
)

func TestProviderReplacementWindowsJob(t *testing.T) {
	const key = "KANDEV_TEST_PROVIDER_JOB"
	switch os.Getenv(key) {
	case "child":
		time.Sleep(time.Minute)
		return
	case "parent":
		child := exec.Command(os.Args[0], "-test.run=^TestProviderReplacementWindowsJob$")
		child.Env = append(os.Environ(), key+"=child")
		require.NoError(t, child.Run())
		return
	}
	for _, role := range []string{"child", "parent"} {
		t.Run(role, func(t *testing.T) {
			start := time.Now().Add(-time.Second)
			cmd := exec.Command(os.Args[0], "-test.run=^TestProviderReplacementWindowsJob$")
			cmd.Env = append(os.Environ(), key+"="+role)
			setAgentProcGroup(cmd)
			require.NoError(t, cmd.Start())
			t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
			lifecycle, err := installProcessLifecycle(cmd)
			require.NoError(t, err)
			t.Cleanup(func() { releaseProcessLifecycle(lifecycle) })
			want := probe.ResultSettled
			if role == "parent" {
				want = probe.ResultLive
			}
			require.Eventually(t, func() bool {
				got, err := probe.ProbeProviderJob(lifecycle.job.RawHandle(), cmd.Process.Pid, start)
				return err == nil && got == want
			}, 5*time.Second, 25*time.Millisecond)
		})
	}
}
