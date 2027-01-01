package runtime

import (
	"context"
	"errors"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/task/models"
	"golang.org/x/crypto/ssh"
)

// SSHUnsupportedPlatformReason is the removal verdict for hosts whose task
// directories cannot be removed.
const SSHUnsupportedPlatformReason = string(lifecycle.SSHReclaimSkipUnsupportedPlatform)

// ScanSSHWorkspaces lists the task directories under an executor's workspace roots.
func ScanSSHWorkspaces(ctx context.Context, client *ssh.Client, config map[string]string, profiles []*models.ExecutorProfile) (models.SSHWorkspaceScan, error) {
	return lifecycle.ScanSSHWorkspaces(ctx, client, config, profiles)
}

// TryLockSSHWorkspaceRemoval excludes launches from a task directory while it
// is being removed.
func TryLockSSHWorkspaceRemoval(directory string) (func(), bool) {
	return lifecycle.TryLockSSHWorkspaceRemoval(directory)
}

// SSHWorkspaceRemovalShell resolves the remote shell for removing a task
// directory. supported is false when the host platform cannot remove one.
func SSHWorkspaceRemovalShell(ctx context.Context, client *ssh.Client, configured string) (shell string, supported bool, err error) {
	info, err := lifecycle.SSHProbeRemote(ctx, client)
	if err != nil {
		return "", false, err
	}
	if info.Platform.GOOS == "windows" {
		return "", false, nil
	}
	if configured == "" {
		configured = lifecycle.SSHDefaultShellForPlatform(info.Platform)
	}
	return configured, true, nil
}

// RemoveSSHWorkspace applies the guarded reclamation checks to one task
// directory. The caller holds the removal lock and has checked ownership.
func RemoveSSHWorkspace(ctx context.Context, client *ssh.Client, shell, workdirRoot, taskDir string, log *logger.Logger) (SSHTaskDirReclaimResult, error) {
	outcome, verdict, err := lifecycle.NewSSHTaskDirReclaimer(client, shell, log).Reclaim(ctx, workdirRoot, taskDir)
	if errors.Is(err, lifecycle.ErrSSHWorkspaceLiveProcess) {
		return SSHTaskDirReclaimResult{SkipReason: "live_process"}, nil
	}
	if err != nil {
		return SSHTaskDirReclaimResult{}, err
	}
	return SSHTaskDirReclaimResult{
		Removed:    outcome == lifecycle.SSHReclaimOutcomeRemoved,
		SkipReason: string(verdict.Reason),
		Detail:     verdict.Detail,
	}, nil
}
