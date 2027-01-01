//go:build !windows

package lifecycle

import (
	"os/exec"
	"syscall"
)

func killRunnerTestGroup(pid int) {
	_ = syscall.Kill(-pid, syscall.SIGKILL)
}

func runnerTestGroupStopped(pid int) bool {
	output, err := exec.Command("ps", "-axo", "pgid=,stat=").Output()
	return err == nil && !hasLiveProcessInGroup(string(output), pid)
}
