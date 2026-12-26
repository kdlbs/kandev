package lifecycle

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/mcpconfig"
	agentruntime "github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/worktree"
)

var errUnsafePassthroughWorkspace = errors.New(
	"the Grok terminal needs its own local worktree; use chat or start a task with a new worktree")

// passthroughBaseCommand returns the verified or managed executable a terminal
// launch must use, or an empty command for the agent's default.
func (m *Manager) passthroughBaseCommand(ctx context.Context, agentConfig agents.Agent, execution *AgentExecution, profile *AgentProfileInfo) (agents.Command, error) {
	if verified, ok := agentConfig.(agents.PassthroughRuntimeAgent); ok {
		if execution.RuntimeName != agentruntime.RuntimeStandalone {
			return agents.Command{}, errUnsafePassthroughWorkspace
		}
		return verified.ResolvePassthroughCommand(ctx)
	}
	command, err := m.openCodePassthroughCommand(ctx, agentConfig, execution.RuntimeName)
	if err != nil || !command.IsEmpty() {
		return command, err
	}
	return m.copilotPassthroughBaseCommand(ctx, agentConfig, profile)
}

// passthroughMCPPathsFor adds verified isolation for strategies that need it.
func (m *Manager) passthroughMCPPathsFor(ctx context.Context, execution *AgentExecution, strategy mcpconfig.PassthroughMCPStrategy) (mcpconfig.PassthroughPaths, error) {
	paths := m.passthroughMCPPaths(execution)
	if _, ok := strategy.(mcpconfig.IsolatedWorktreeStrategy); !ok {
		return paths, nil
	}
	root, err := m.isolatedWorktreeRoot(ctx, execution)
	if err != nil {
		return mcpconfig.PassthroughPaths{}, err
	}
	paths.WorkspaceDir, paths.IsolatedRoot = root, root
	return paths, nil
}

// isolatedWorktreeRoot returns the canonical workspace only when it is the
// execution's own managed local worktree and no other agent runs there.
func (m *Manager) isolatedWorktreeRoot(ctx context.Context, execution *AgentExecution) (string, error) {
	worktreeID := execution.metadataString(MetadataKeyWorktreeID)
	if runtime.GOOS == "windows" || execution.RuntimeName != agentruntime.RuntimeStandalone ||
		worktreeID == "" || m.worktreeMgr == nil {
		return "", errUnsafePassthroughWorkspace
	}
	record, err := m.worktreeMgr.GetByID(ctx, worktreeID)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errUnsafePassthroughWorkspace, err)
	}
	if record.Status != worktree.StatusActive || record.TaskID != execution.TaskID ||
		(record.TaskEnvironmentID != "" && execution.TaskEnvironmentID != "" && record.TaskEnvironmentID != execution.TaskEnvironmentID) {
		return "", errUnsafePassthroughWorkspace
	}
	root, err := filepath.EvalSymlinks(execution.WorkspacePath)
	if err != nil || !sameDirectory(record.Path, root) || m.hasOtherAgentIn(execution.ID, root) {
		return "", errUnsafePassthroughWorkspace
	}
	return root, nil
}

func (m *Manager) hasOtherAgentIn(executionID, root string) bool {
	for _, candidate := range m.executionStore.List() {
		var workspace string
		var running bool
		if err := m.executionStore.WithRLock(candidate.ID, func(other *AgentExecution) {
			workspace = other.WorkspacePath
			running = other.ID != executionID && (other.AgentCommand != "" || other.PassthroughProcessID != "")
		}); err != nil {
			continue
		}
		if running && sameDirectory(workspace, root) {
			return true
		}
	}
	return false
}

// releaseExclusivePassthroughMCP removes session-owned project config after a
// failed launch. Other strategies keep their config for the next attempt.
func (m *Manager) releaseExclusivePassthroughMCP(execution *AgentExecution, strategy mcpconfig.PassthroughMCPStrategy) {
	if _, ok := strategy.(mcpconfig.IsolatedWorktreeStrategy); ok {
		m.cleanupPassthroughMCPConfig(execution)
	}
}

// createExclusivePassthroughFileLocked creates a private file inside the
// workspace without following links. Only the same execution's unchanged
// earlier generation may be replaced.
func (m *Manager) createExclusivePassthroughFileLocked(execution *AgentExecution, f mcpconfig.PassthroughConfigFile) (bool, bool, error) {
	conflict := fmt.Errorf("%s already exists or is not safe to write; move it, use a new worktree or use chat", f.Path)
	workspace, err := filepath.EvalSymlinks(execution.WorkspacePath)
	if err != nil {
		return false, false, fmt.Errorf("resolve workspace: %w", err)
	}
	name, err := filepath.Rel(workspace, f.Path)
	if err != nil || !filepath.IsLocal(name) {
		return false, false, conflict
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return false, false, fmt.Errorf("open workspace: %w", err)
	}
	defer func() { _ = root.Close() }()

	claim := passthroughMCPFileClaim{Path: f.Path, Fingerprint: passthroughMCPFingerprint(f.Content), Owned: true}
	dir := filepath.Dir(name)
	switch info, err := root.Lstat(dir); {
	case errors.Is(err, fs.ErrNotExist):
		if err := root.Mkdir(dir, 0o700); err != nil {
			return false, false, conflict
		}
		claim.CreatedDir = true
	case err != nil || !info.IsDir():
		return false, false, conflict
	}
	if info, err := root.Lstat(name); err == nil {
		previous, owned := ownedExclusiveClaim(execution, root, name, f.Path, info)
		if !owned {
			return false, false, conflict
		}
		claim.CreatedDir = previous.CreatedDir
		if err := root.Remove(name); err != nil {
			return false, false, conflict
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return false, false, conflict
	}

	identity, err := writeExclusiveFile(root, name, f.Content)
	if err != nil {
		m.logger.Warn("failed to create passthrough MCP config", zap.String("path", f.Path), zap.Error(err))
		return false, false, conflict
	}
	claim.Identity = identity
	m.recordPassthroughMCPClaimLocked(execution, claim)
	return true, true, nil
}

// ownedExclusiveClaim reports whether the existing target is still the file
// this execution created.
func ownedExclusiveClaim(execution *AgentExecution, root *os.Root, name, path string, info fs.FileInfo) (passthroughMCPFileClaim, bool) {
	if !info.Mode().IsRegular() {
		return passthroughMCPFileClaim{}, false
	}
	content, err := root.ReadFile(name)
	if err != nil {
		return passthroughMCPFileClaim{}, false
	}
	for _, claim := range getPassthroughMCPClaims(execution) {
		if claim.Path == passthroughMCPClaimPath(path) && claim.Identity == passthroughFileIdentity(info) &&
			claim.Identity != "" && claim.Fingerprint == passthroughMCPFingerprint(content) {
			return claim, true
		}
	}
	return passthroughMCPFileClaim{}, false
}

func writeExclusiveFile(root *os.Root, name string, content []byte) (string, error) {
	file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	_, writeErr := io.Copy(file, bytes.NewReader(content))
	info, statErr := file.Stat()
	if err := errors.Join(writeErr, statErr, file.Close()); err != nil {
		_ = root.Remove(name)
		return "", err
	}
	return passthroughFileIdentity(info), nil
}
