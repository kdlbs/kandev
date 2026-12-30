package orchestrator

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

type watchReadInventory struct {
	repoStore
	sessionReads, worktreeReads int
	repositoryReads             map[string]int
}

func (r *watchReadInventory) GetTaskSession(ctx context.Context, id string) (*models.TaskSession, error) {
	r.sessionReads++
	return r.repoStore.GetTaskSession(ctx, id)
}

func (r *watchReadInventory) ListSessionWatchWorktrees(ctx context.Context, id string) ([]models.SessionWatchWorktree, error) {
	r.worktreeReads++
	return r.repoStore.ListSessionWatchWorktrees(ctx, id)
}

func (r *watchReadInventory) GetRepository(ctx context.Context, id string) (*models.Repository, error) {
	r.repositoryReads[id]++
	return r.repoStore.GetRepository(ctx, id)
}

func TestMonitoringReadInventoryWatch(t *testing.T) {
	svc := checkoutPushService(t)
	store := svc.repo.(repoStore)
	inventory := &watchReadInventory{repoStore: store, repositoryReads: make(map[string]int)}
	svc.repo = inventory
	targets := svc.resolveSessionWatchTargets(t.Context(), "t1", "s1", "")
	require.Len(t, targets, 2)
	require.Equal(t, 0, inventory.sessionReads)
	require.Equal(t, 1, inventory.worktreeReads)
	for _, count := range inventory.repositoryReads {
		require.Equal(t, 1, count)
	}
}

func TestMonitoringReadInventoryMultiBranchWatch(t *testing.T) {
	svc := checkoutPushService(t)
	store := svc.repo.(repoStore)
	require.NoError(t, store.CreateTaskEnvironmentRepo(t.Context(), &models.TaskEnvironmentRepo{
		ID: "env-repo-extra", TaskEnvironmentID: "env", RepositoryID: "repo1",
		WorktreeID: "wt-extra", WorktreePath: t.TempDir(), WorktreeBranch: "another-branch", BranchSlug: "another-branch", Position: 2,
	}))
	inventory := &watchReadInventory{repoStore: store, repositoryReads: make(map[string]int)}
	svc.repo = inventory
	targets := svc.resolveSessionWatchTargets(t.Context(), "t1", "s1", "")
	require.Len(t, targets, 3)
	require.Equal(t, 0, inventory.sessionReads)
	require.Equal(t, 1, inventory.worktreeReads)
	require.Equal(t, 1, inventory.repositoryReads["repo1"])
	require.Equal(t, 1, inventory.repositoryReads["plugin"])
}
