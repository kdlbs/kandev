//go:build windows

package launcher

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"syscall"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/server/winproc"
	"golang.org/x/sys/windows"
)

func startManagedCommand(cmd *exec.Cmd, _ string) (func() error, managedProcessTree, error) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_SUSPENDED
	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}
	job, err := winproc.InstallKillOnCloseJobForSuspendedCommand(cmd)
	if err != nil {
		killErr := cmd.Process.Kill()
		waitErr := cmd.Wait()
		return nil, nil, errors.Join(fmt.Errorf("assign managed process to Windows job: %w", err), killErr, waitErr)
	}
	return cmd.Wait, windowsManagedProcessTree{job: job}, nil
}

type windowsManagedProcessTree struct {
	job winproc.KillOnCloseJob
}

func (tree windowsManagedProcessTree) terminateAndWait(ctx context.Context) (bool, error) {
	return tree.job.TerminateAndWaitResult(ctx)
}
