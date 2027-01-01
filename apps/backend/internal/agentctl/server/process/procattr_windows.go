//go:build windows

package process

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"syscall"
	"time"

	"github.com/kandev/kandev/internal/agentctl/server/winproc"
	commonwinproc "github.com/kandev/kandev/internal/common/winproc"
	"golang.org/x/sys/windows"
)

// setProcGroup configures the command to run in its own process group. HideWindow
// hides a newly created console while keeping the process attached to it. When
// agentctl has no console window to share, CREATE_NO_WINDOW keeps the child's
// new console from opening as a visible terminal window.
func setProcGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP | commonwinproc.NoConsoleWindowFlag(),
	}
}

// setAgentProcGroup configures long-running agent processes for process-tree
// cleanup. On Windows, agents start suspended so installProcessLifecycle can
// bind them to a kill-on-close Job Object before they can spawn descendants.
func setAgentProcGroup(cmd *exec.Cmd) {
	setManagedProcGroup(cmd)
}

func setManagedProcGroup(cmd *exec.Cmd) {
	setProcGroup(cmd)
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_SUSPENDED
}

type processLifecycleHandle struct {
	job winproc.KillOnCloseJob
}

func installProcessLifecycle(cmd *exec.Cmd) (processLifecycleHandle, error) {
	job, err := winproc.InstallKillOnCloseJobForSuspendedCommand(cmd)
	if err != nil {
		return processLifecycleHandle{}, err
	}
	return processLifecycleHandle{job: job}, nil
}

func releaseProcessLifecycle(lifecycle processLifecycleHandle) {
	_ = lifecycle.job.Close()
}

func reapProcessLifecycle(lifecycle processLifecycleHandle) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return lifecycle.job.TerminateAndWait(ctx)
}

func ownsProcessLifecycle(lifecycle processLifecycleHandle) bool {
	return lifecycle.job.Valid()
}

// killProcessGroup kills the entire process tree for the given PID.
// On Windows, we use taskkill with /T flag to kill the process tree.
func killProcessGroup(pid int) error {
	return runProcessTaskkill("/F", "/T", "/PID", fmt.Sprintf("%d", pid))
}

// terminateProcessGroup sends a graceful shutdown signal to the process tree.
// Without /F, taskkill sends WM_CLOSE to console and windowed apps, which is
// the closest Windows equivalent of SIGTERM.
func terminateProcessGroup(pid int) error {
	return runProcessTaskkill("/T", "/PID", fmt.Sprintf("%d", pid))
}

func processGroupAlive(_ int) bool {
	// taskkill /T is the authoritative process-tree operation on Windows.
	// There is no Unix-style process group to poll here.
	return false
}

func processGroupExitProbeSupported() bool { return false }

func isProcessGroupMissing(err error) bool {
	return errors.Is(err, syscall.ESRCH)
}

func runProcessTaskkill(args ...string) error {
	return winproc.RunTaskkill(args...)
}
