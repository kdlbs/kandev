package gitlab

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/github"
	"github.com/stretchr/testify/require"
)

func TestStoreTaskMRCheckSettlementKeepsNewestObservation(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	base := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	mr := newTestMR("task-1", "repo-1", "group/project", 7)
	mr.CheckSettlement = &github.CheckSettlement{
		HeadSHA: "head-a", SetDigest: "newer", Unfinished: 1,
		UnchangedSince: base, ObservedAt: base.Add(10 * time.Minute),
	}
	require.NoError(t, store.UpsertTaskMR(ctx, mr))

	stale := newTestMR("task-1", "repo-1", "group/project", 7)
	stale.CheckSettlement = &github.CheckSettlement{
		HeadSHA: "head-a", SetDigest: "older", Finished: 1, Passed: 1,
		UnchangedSince: base, ObservedAt: base.Add(9 * time.Minute),
	}
	require.NoError(t, store.UpsertTaskMR(ctx, stale))

	stored, err := store.GetTaskMR(ctx, "task-1", "repo-1", "group/project", 7)
	require.NoError(t, err)
	require.NotNil(t, stored)
	require.NotNil(t, stored.CheckSettlement)
	require.Equal(t, "newer", stored.CheckSettlement.SetDigest)
	require.Equal(t, base.Add(10*time.Minute), stored.CheckSettlement.ObservedAt)

	unchanged := newTestMR("task-1", "repo-1", "group/project", 7)
	unchanged.CheckSettlement = &github.CheckSettlement{
		HeadSHA: "head-a", SetDigest: "newer", Unfinished: 1,
		UnchangedSince: base, ObservedAt: base.Add(11 * time.Minute),
	}
	require.NoError(t, store.UpsertTaskMR(ctx, unchanged))
	stored, err = store.GetTaskMR(ctx, "task-1", "repo-1", "group/project", 7)
	require.NoError(t, err)
	require.NotNil(t, stored.CheckSettlement)
	require.Equal(t, base, stored.CheckSettlement.UnchangedSince,
		"same-head, same-set observations retain the original quiet-window start")
	require.Equal(t, base.Add(11*time.Minute), stored.CheckSettlement.ObservedAt)
}
