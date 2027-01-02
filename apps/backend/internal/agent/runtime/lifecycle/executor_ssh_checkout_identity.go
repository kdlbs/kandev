package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
	"golang.org/x/crypto/ssh"
)

var errSSHCloneCheckoutIdentity = errors.New("ssh clone checkout identity is unverified")

func sshCloneIdentityCheckError(check string) error {
	return fmt.Errorf("%w: %s check failed", errSSHCloneCheckoutIdentity, check)
}

// VerifySSHCloneCheckoutIdentity verifies a clone-based checkout through the
// SSH connection already owned by an execution. It issues read-only Git probes.
func (r *SSHExecutor) VerifySSHCloneCheckoutIdentity(
	ctx context.Context,
	instanceID, workspaceRelativePath, repositoryURL, branch string,
) error {
	if strings.TrimSpace(instanceID) == "" || strings.TrimSpace(repositoryURL) == "" ||
		strings.TrimSpace(branch) == "" {
		return sshCloneIdentityCheckError("request")
	}
	client, taskDir, platform, shell := r.sshCloneCheckoutSession(instanceID)
	if client == nil || strings.TrimSpace(taskDir) == "" {
		return sshCloneIdentityCheckError("session")
	}
	checkoutPath, err := sshCloneCheckoutPath(taskDir, workspaceRelativePath, platform)
	if err != nil {
		return sshCloneIdentityCheckError("path")
	}
	probe := newSSHCheckoutProbe(ctx, client, shell, checkoutPath)
	if err := verifySSHCloneCheckoutPath(probe, checkoutPath, platform); err != nil {
		return err
	}
	if err := verifySSHCloneCheckoutValue(probe, probe.gitOrigin, repositoryURL, "origin"); err != nil {
		return err
	}
	return verifySSHCloneCheckoutValue(probe, probe.gitBranch, branch, "branch")
}

func (r *SSHExecutor) sshCloneCheckoutSession(instanceID string) (*ssh.Client, string, SSHRemotePlatform, string) {
	r.mu.Lock()
	state := r.sessions[instanceID]
	var client *ssh.Client
	var taskDir, shell string
	var platform SSHRemotePlatform
	if state != nil && !state.transportLost {
		client = state.client
		taskDir = state.remoteTaskDir
		platform = state.platform
		shell = sshShellForRemote(state.metadata, platform)
	}
	r.mu.Unlock()
	return client, taskDir, platform, shell
}

func verifySSHCloneCheckoutPath(probe sshCheckoutProbe, checkoutPath string, platform SSHRemotePlatform) error {
	for _, command := range []string{probe.canonicalDir, probe.gitRoot} {
		observed, _, err := probe.run(command)
		if err != nil || !sshRemotePathsEqual(strings.TrimSpace(observed), checkoutPath, platform) {
			return sshCloneIdentityCheckError("path")
		}
	}
	return nil
}

func verifySSHCloneCheckoutValue(
	probe sshCheckoutProbe,
	command, expected, failure string,
) error {
	observed, _, err := probe.run(command)
	if err != nil || strings.TrimSpace(observed) != strings.TrimSpace(expected) {
		return sshCloneIdentityCheckError(failure)
	}
	return nil
}

func sshCloneCheckoutPath(taskDir, workspaceRelativePath string, platform SSHRemotePlatform) (string, error) {
	taskDir = strings.TrimSpace(taskDir)
	if taskDir == "" {
		return "", errors.New("task directory is missing")
	}
	if strings.TrimSpace(workspaceRelativePath) == "" {
		return normalizeSSHRemotePath(taskDir), nil
	}
	relativePath, ok := sshSafeRelativePath(workspaceRelativePath)
	if !ok {
		return "", errors.New("workspace relative path is unsafe")
	}
	joined := joinRemotePath(taskDir, relativePath)
	if joined == "" {
		return "", errors.New("checkout path is empty")
	}
	if isWindowsRemotePlatform(platform) || isWindowsRemotePath(taskDir) {
		if !isWindowsRemotePath(joined) {
			return "", errors.New("windows checkout path is invalid")
		}
		return cleanWindowsRemotePath(joined), nil
	}
	if !path.IsAbs(joined) || path.Clean(joined) != joined {
		return "", errors.New("checkout path is not canonical")
	}
	return joined, nil
}

type sshCloneCheckoutInspector interface {
	VerifySSHCloneCheckoutIdentity(context.Context, string, string, string, string) error
}

// VerifySSHCloneCheckoutIdentity scopes the remote identity probe to a
// currently registered SSH execution bound to the task's owning environment.
func (m *Manager) VerifySSHCloneCheckoutIdentity(
	ctx context.Context,
	sessionID, taskID, taskEnvironmentID, workspaceRelativePath, repositoryURL, branch string,
) error {
	execution, ok := m.GetExecutionBySessionID(sessionID)
	if !ok || execution == nil {
		return sshCloneIdentityCheckError("session")
	}
	if execution.TaskID != taskID || execution.TaskEnvironmentID != taskEnvironmentID ||
		execution.RuntimeName != agentruntime.RuntimeSSH {
		return sshCloneIdentityCheckError("environment")
	}
	if err := execution.remoteInstanceLifecycleMu.LockContext(ctx); err != nil {
		return err
	}
	defer execution.remoteInstanceLifecycleMu.Unlock()
	current, ok := m.GetExecutionBySessionID(sessionID)
	if !ok || current != execution {
		return sshCloneIdentityCheckError("session")
	}
	backend, err := m.getExecutorBackend(string(models.ExecutorTypeSSH))
	if err != nil {
		return sshCloneIdentityCheckError("runtime")
	}
	inspector, ok := backend.(sshCloneCheckoutInspector)
	if !ok {
		return sshCloneIdentityCheckError("runtime")
	}
	return inspector.VerifySSHCloneCheckoutIdentity(ctx, execution.ID, workspaceRelativePath, repositoryURL, branch)
}
