//go:build linux

package process

import (
	"os/exec"
	"syscall"
)

func setWorkloadProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}
