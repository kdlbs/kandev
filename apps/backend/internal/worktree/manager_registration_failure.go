package worktree

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	storageworkspaces "github.com/kdlbs/kandev/apps/backend/internal/system/storage/workspaces"
)

const worktreeRegistrationCleanupTimeout = 10 * time.Second

// The caller holds the repository lock. The target-path lock also fences
// retained checkout registration in this process.
func (m *Manager) compensateWorktreeRegistration(
	ctx context.Context, wt *Worktree, req CreateRequest,
	handle storageworkspaces.DirectoryHandle, head string,
) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), worktreeRegistrationCleanupTimeout)
	defer cancel()
	release, err := acquireWorktreeTargetPath(ctx, wt.Path)
	if err != nil {
		return fmt.Errorf("lock unregistered checkout: %w", err)
	}
	defer release()

	rows, err := m.store.GetWorktreesByTaskID(ctx, req.TaskID)
	if err != nil {
		return fmt.Errorf("read back worktree registration: %w", err)
	}
	for _, row := range rows {
		if row == nil {
			continue
		}
		if row.ID == wt.ID || filepath.Clean(row.Path) == filepath.Clean(wt.Path) ||
			(row.TaskEnvironmentID == wt.TaskEnvironmentID && retainedCheckoutSlotMatches(row, req)) {
			return nil
		}
	}
	if err := m.verifyUnregisteredCheckout(ctx, wt, handle, head); err != nil {
		return err
	}
	cmd := m.newNonInteractiveGitCmd(ctx, wt.RepositoryPath, "worktree", "remove", "--", wt.Path)
	if err := runGitCmd(ctx, cmd); err != nil {
		return fmt.Errorf("remove unregistered checkout safely: %w", err)
	}
	m.evictRolledBackWorktree(wt)
	m.tryRemoveEmptyTaskDir(wt.Path)
	return nil
}

func (m *Manager) verifyUnregisteredCheckout(
	ctx context.Context, wt *Worktree, handle storageworkspaces.DirectoryHandle, head string,
) error {
	if handle == nil || head == "" || handle.VerifyPath(wt.Path) != nil ||
		inspectLinkedWorktree(wt.Path).class != linkedWorktreeHealthy {
		return fmt.Errorf("cannot prove ownership of unregistered checkout")
	}
	if matches, resolved := checkoutIdentityMatches(wt.Path, wt.RepositoryPath); !matches || !resolved {
		return fmt.Errorf("unregistered checkout source changed")
	}
	if err := m.validateRetainedCheckoutBranch(ctx, wt.TaskID, wt.Path, wt.Branch); err != nil {
		return err
	}
	currentHead, err := gitText(ctx, wt.Path, "rev-parse", "--verify", "HEAD")
	if err != nil || currentHead != head {
		return fmt.Errorf("unregistered checkout HEAD changed or is unavailable")
	}
	if err := rejectPreservationFilters(ctx, wt.Path); err != nil {
		return err
	}
	status, err := gitBytes(ctx, wt.Path, "status", "--porcelain=v1", "--untracked-files=all", "--ignored=traditional", "--ignore-submodules=none")
	if err != nil || len(status) != 0 {
		return fmt.Errorf("unregistered checkout contains changes or its status is unavailable")
	}
	return handle.VerifyPath(wt.Path)
}
