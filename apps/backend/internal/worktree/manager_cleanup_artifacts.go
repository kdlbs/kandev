package worktree

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	storageworkspaces "github.com/kandev/kandev/internal/system/storage/workspaces"
	"github.com/kandev/kandev/internal/task/retention"
)

// RemoveTaskArtifacts removes the artifact folder of a task root that taskID
// owns. Every other entry of the root is preserved.
func (m *Manager) RemoveTaskArtifacts(ctx context.Context, taskID, taskDirName string) error {
	ctx, releaseRetention, err := retention.AcquireMutation(ctx)
	if err != nil {
		return err
	}
	defer releaseRetention()

	base, err := m.config.ExpandedTasksBasePath()
	if err != nil {
		return err
	}
	root := filepath.Join(filepath.Clean(base), taskDirName)
	base, err = m.taskDirectoryCleanupBase(root, taskDirName)
	if errors.Is(err, errTaskDirectoryNotManaged) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := m.checkWorkspaceRetention(ctx, taskID, "", root); err != nil {
		return err
	}
	releaseRoot, err := acquireWorktreeTargetPath(ctx, root)
	if err != nil {
		return err
	}
	defer releaseRoot()
	return removeOwnedArtifacts(base, root, taskID)
}

func removeOwnedArtifacts(base, root, taskID string) error {
	handle, err := storageworkspaces.OpenDirectoryNoFollow(base, root)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = handle.Close() }()
	owner, err := readTaskDirectoryOwner(handle)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, errTaskDirectoryNotManaged) {
		return nil
	}
	if err != nil || owner.TaskID != taskID {
		return err
	}
	// os.Root confines removal to this task root even if entries are links.
	dir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()
	if err := handle.VerifyPath(root); err != nil {
		return err
	}
	return dir.RemoveAll(storageworkspaces.TaskArtifactsDirName)
}
