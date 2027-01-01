//go:build unix

package subproc

import (
	"errors"
	"fmt"
	"os/exec"
	"syscall"
	"time"
)

// gitGroupExitLimit stays below gitCleanupLimit so that the caller receives the
// signal error rather than a cleanup timeout.
const (
	gitGroupExitLimit    = time.Second
	gitGroupExitInterval = 10 * time.Millisecond
)

type gitLifecycleHandle struct {
	pid int
}

func prepareGitLifecycleCommand(cmd *exec.Cmd) error {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	attr := *cmd.SysProcAttr
	if attr.Setctty || attr.Foreground || attr.Ctty != 0 {
		return errors.New("Git command requests a controlling terminal")
	}
	if attr.Setpgid || attr.Pgid != 0 {
		return errors.New("Git command requests caller-owned process-group attributes")
	}
	// setsid creates a new session and process group whose ID is the child
	// PID. Combining it with Setpgid is rejected by the kernel on several
	// Unix platforms, so the session is the ownership boundary we signal.
	attr.Setsid = true
	attr.Setpgid = false
	attr.Pgid = 0
	cmd.SysProcAttr = &attr
	setGitWaitDelay(cmd)
	return nil
}

func installGitLifecycle(cmd *exec.Cmd) (gitLifecycleHandle, error) {
	return gitLifecycleHandle{pid: cmd.Process.Pid}, nil
}

func cancelGitLifecycle(lifecycle gitLifecycleHandle) error {
	if lifecycle.pid <= 0 {
		return nil
	}
	return killGitProcessGroup(lifecycle.pid, syscall.Kill)
}

// killGitProcessGroup succeeds once the group is gone. macOS returns EPERM for
// a group that holds only exited, unreaped processes, so that result is
// confirmed by probing the group until it disappears.
func killGitProcessGroup(pid int, signal func(int, syscall.Signal) error) error {
	err := signal(-pid, syscall.SIGKILL)
	if err == nil || errors.Is(err, syscall.ESRCH) {
		return nil
	}
	if errors.Is(err, syscall.EPERM) && waitForGitProcessGroupExit(pid, signal) {
		return nil
	}
	return fmt.Errorf("kill Git process group %d: %w", pid, err)
}

func waitForGitProcessGroupExit(pid int, signal func(int, syscall.Signal) error) bool {
	deadline := time.Now().Add(gitGroupExitLimit)
	for !errors.Is(signal(-pid, 0), syscall.ESRCH) {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(gitGroupExitInterval)
	}
	return true
}

func releaseGitLifecycle(lifecycle gitLifecycleHandle) error {
	// A Git leader can exit while a helper or hook still owns an inherited
	// output pipe. Terminate the owned process group on every terminal path so
	// normal exit cannot leave descendants behind until the next cancellation.
	return cancelGitLifecycle(lifecycle)
}

func abortStartedGit(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	return waitForStartedGit(cmd)
}

func waitForStartedGit(cmd *exec.Cmd) error {
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(gitCleanupLimit):
		return fmt.Errorf("Git process %d was not reaped after startup failure", cmd.Process.Pid)
	}
}
