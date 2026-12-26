//go:build unix

package mcpconfig

import (
	"context"
	"errors"
	"os/exec"
	"syscall"
	"time"
)

const nativeMCPGroupProbeInterval = 10 * time.Millisecond

func prepareNativeMCPProcess(cmd *exec.Cmd) error {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	attr := *cmd.SysProcAttr
	if attr.Setctty || attr.Foreground || attr.Ctty != 0 {
		return errors.New("native MCP command requested a controlling terminal")
	}
	attr.Setsid = true
	attr.Setpgid = false
	attr.Pgid = 0
	cmd.SysProcAttr = &attr
	return nil
}

func attachNativeMCPProcess(cmd *exec.Cmd) (nativeMCPProcessGuard, error) {
	if cmd == nil || cmd.Process == nil {
		return nativeMCPProcessGuard{}, errors.New("native MCP process did not start")
	}
	pid := cmd.Process.Pid
	return nativeMCPProcessGuard{terminate: func(ctx context.Context) error {
		return terminateNativeMCPProcessGroup(ctx, pid, syscall.Kill)
	}}, nil
}

// terminateNativeMCPProcessGroup succeeds once the group is gone. A signal error
// other than ESRCH is inconclusive: macOS returns EPERM for a group that holds
// only exited, unreaped processes. The group is then probed until ctx ends.
func terminateNativeMCPProcessGroup(
	ctx context.Context, pid int, signal func(int, syscall.Signal) error,
) error {
	err := signal(-pid, syscall.SIGKILL)
	if err == nil || errors.Is(err, syscall.ESRCH) {
		return nil
	}
	ticker := time.NewTicker(nativeMCPGroupProbeInterval)
	defer ticker.Stop()
	for !errors.Is(signal(-pid, 0), syscall.ESRCH) {
		select {
		case <-ctx.Done():
			return err
		case <-ticker.C:
		}
	}
	return nil
}
