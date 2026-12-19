package sqlite

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/common/usagehistory"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

func TestUsageOwnershipSnapshotSurvivesNewerDiscoverySnapshot(t *testing.T) {
	repo, _, ctx := openSnapshotValidationFixture(t)
	first := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)

	second := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	require.NotEqual(t, first.SnapshotID, second.SnapshotID)

	validated, err := repo.ListUsageCollectionTargets(ctx, ownershipTestCollector, snapshotValidationQuery(first.SnapshotID))
	require.NoError(t, err, "opening a newer snapshot must not invalidate persisted import authorization")
	require.Equal(t, first.SnapshotID, validated.SnapshotID)
	require.Equal(t, first.SnapshotUpperBound, validated.SnapshotUpperBound)
}

func TestUsageOwnershipPostgresSnapshotSurvivesNewerDiscoverySnapshot(t *testing.T) {
	repo, _ := currentTargetDatabaseFixture(t, true)
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	first := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)

	second := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	require.NotEqual(t, first.SnapshotID, second.SnapshotID)

	validated, err := repo.ListUsageCollectionTargets(ctx, ownershipTestCollector, snapshotValidationQuery(first.SnapshotID))
	require.NoError(t, err, "opening a newer snapshot must not invalidate persisted import authorization")
	require.Equal(t, first.SnapshotID, validated.SnapshotID)
	require.Equal(t, first.SnapshotUpperBound, validated.SnapshotUpperBound)
}

func TestUsageOwnershipSnapshotRetentionBoundsEphemeralSnapshots(t *testing.T) {
	runUsageOwnershipSnapshotRetentionBoundsEphemeralSnapshots(t, false)
}

func TestUsageOwnershipPostgresSnapshotRetentionBoundsEphemeralSnapshots(t *testing.T) {
	runUsageOwnershipSnapshotRetentionBoundsEphemeralSnapshots(t, true)
}

func runUsageOwnershipSnapshotRetentionBoundsEphemeralSnapshots(t *testing.T, postgres bool) {
	var repo *Repository
	var ctx = usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	if postgres {
		repo, _ = currentTargetDatabaseFixture(t, true)
	} else {
		repo, _, ctx = openSnapshotValidationFixture(t)
	}
	first := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	latest := first
	for range usageTargetSnapshotEphemeralRetention + 2 {
		latest = ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	}
	var count int64
	require.NoError(t, repo.db.GetContext(ctx, &count, repo.db.Rebind(`SELECT COUNT(*) FROM usage_collection_snapshots WHERE scope_id=? AND source=?`),
		usageScopeID("ws-1", "org-a"), "plugin:"+ownershipTestCollector))
	require.LessOrEqual(t, count, int64(usageTargetSnapshotEphemeralRetention))
	validated, err := repo.ListUsageCollectionTargets(ctx, ownershipTestCollector, snapshotValidationQuery(latest.SnapshotID))
	require.NoError(t, err)
	require.Equal(t, latest.SnapshotUpperBound, validated.SnapshotUpperBound)
	_, err = repo.ListUsageCollectionTargets(ctx, ownershipTestCollector, snapshotValidationQuery(first.SnapshotID))
	require.ErrorIs(t, err, ErrUsageNotVisible, "evicted ephemeral snapshots must fail closed")
}

func TestUsageOwnershipPinnedImportSnapshotSurvivesEphemeralCompaction(t *testing.T) {
	runUsageOwnershipPinnedImportSnapshotSurvivesEphemeralCompaction(t, false)
}

func TestUsageOwnershipPostgresPinnedImportSnapshotSurvivesEphemeralCompaction(t *testing.T) {
	runUsageOwnershipPinnedImportSnapshotSurvivesEphemeralCompaction(t, true)
}

func runUsageOwnershipPinnedImportSnapshotSurvivesEphemeralCompaction(t *testing.T, postgres bool) {
	var repo *Repository
	var ctx = usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	if postgres {
		repo, _ = currentTargetDatabaseFixture(t, true)
	} else {
		repo, _, ctx = openSnapshotValidationFixture(t)
	}
	first := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	retained, err := repo.ListUsageCollectionTargets(ctx, ownershipTestCollector, retainUsageSnapshotQuery(first.SnapshotID, usageSnapshotRetentionImportCurrent))
	require.NoError(t, err)
	require.Equal(t, first.SnapshotID, retained.SnapshotID)
	require.Equal(t, first.SnapshotUpperBound, retained.SnapshotUpperBound)
	require.Empty(t, retained.Targets)
	var pending pluginsdk.UsageCollectionTargetPageV1
	for range 8 {
		pending, err = repo.ListUsageCollectionTargets(ctx, ownershipTestCollector, pluginsdk.UsageCollectionTargetQueryV1{
			WorkspaceID: "ws-1", Limit: 1, SnapshotRetentionRole: usageSnapshotRetentionImportPending,
		})
		require.NoError(t, err)
		if !pending.Preparing {
			break
		}
	}
	require.False(t, pending.Preparing)
	require.NotEmpty(t, pending.SnapshotID)
	for range usageTargetSnapshotEphemeralRetention + 2 {
		ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	}
	validated, err := repo.ListUsageCollectionTargets(ctx, ownershipTestCollector, snapshotValidationQuery(first.SnapshotID))
	require.NoError(t, err)
	require.Equal(t, first.SnapshotUpperBound, validated.SnapshotUpperBound)
	var pinCount int64
	require.NoError(t, repo.db.GetContext(ctx, &pinCount, repo.db.Rebind(`SELECT COUNT(*) FROM usage_collection_snapshot_pins WHERE scope_id=? AND source=? AND retention_role=?`),
		usageScopeID("ws-1", "org-a"), "plugin:"+ownershipTestCollector, usageSnapshotRetentionImportCurrent))
	require.EqualValues(t, 1, pinCount)
	validated, err = repo.ListUsageCollectionTargets(ctx, ownershipTestCollector, snapshotValidationQuery(pending.SnapshotID))
	require.NoError(t, err)
	require.Equal(t, pending.SnapshotUpperBound, validated.SnapshotUpperBound)
	require.NoError(t, repo.db.GetContext(ctx, &pinCount, repo.db.Rebind(`SELECT COUNT(*) FROM usage_collection_snapshot_pins WHERE scope_id=? AND source=? AND retention_role=?`),
		usageScopeID("ws-1", "org-a"), "plugin:"+ownershipTestCollector, usageSnapshotRetentionImportPending))
	require.EqualValues(t, 1, pinCount)
}

func TestUsageOwnershipSnapshotRetentionRechecksAuthorizationAndReleasesExactPin(t *testing.T) {
	repo, writer, ctx := openSnapshotValidationFixture(t)
	first := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	second := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	_, err := repo.ListUsageCollectionTargets(ctx, ownershipTestCollector, retainUsageSnapshotQuery(first.SnapshotID, usageSnapshotRetentionReconciliation))
	require.NoError(t, err)
	_, err = repo.ListUsageCollectionTargets(ctx, ownershipTestCollector, retainUsageSnapshotQuery(second.SnapshotID, usageSnapshotRetentionReconciliation))
	require.NoError(t, err)
	_, err = repo.ListUsageCollectionTargets(ctx, ownershipTestCollector, releaseUsageSnapshotQuery(first.SnapshotID, usageSnapshotRetentionReconciliation))
	require.NoError(t, err)
	var retained string
	require.NoError(t, repo.db.GetContext(ctx, &retained, repo.db.Rebind(`SELECT snapshot_id FROM usage_collection_snapshot_pins WHERE scope_id=? AND source=? AND retention_role=?`),
		usageScopeID("ws-1", "org-a"), "plugin:"+ownershipTestCollector, usageSnapshotRetentionReconciliation))
	require.Equal(t, second.SnapshotID, retained, "releasing an old checkpoint cannot clear a newer pin")
	_, err = writer.ExecContext(ctx, writer.Rebind(`DELETE FROM usage_collection_grants WHERE source=? AND scope_id=?`), "plugin:"+ownershipTestCollector, usageScopeID("ws-1", "org-a"))
	require.NoError(t, err)
	_, err = repo.ListUsageCollectionTargets(ctx, ownershipTestCollector, retainUsageSnapshotQuery(second.SnapshotID, usageSnapshotRetentionReconciliation))
	require.ErrorIs(t, err, ErrUsageNotVisible, "pin operations must recheck current grants")
}

func TestUsageOwnershipLegacyReconstructionPromotesPendingSnapshotAfterCommit(t *testing.T) {
	runUsageOwnershipLegacyReconstructionPromotesPendingSnapshotAfterCommit(t, false)
}

func TestUsageOwnershipPostgresLegacyReconstructionPromotesPendingSnapshotAfterCommit(t *testing.T) {
	runUsageOwnershipLegacyReconstructionPromotesPendingSnapshotAfterCommit(t, true)
}

func runUsageOwnershipLegacyReconstructionPromotesPendingSnapshotAfterCommit(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	transcript := "99999999-9999-4999-8999-999999999999"
	require.NoError(t, tasks.UpdateSessionMetadata(t.Context(), "session-1", transcriptMetadata(transcript)))
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	current := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	_, err := repo.ListUsageCollectionTargets(ctx, ownershipTestCollector, retainUsageSnapshotQuery(current.SnapshotID, usageSnapshotRetentionImportCurrent))
	require.NoError(t, err)
	target := ownershipTargetsByTranscript(t, current.Targets)[transcript]
	recordLegacyUsageObservation(t, repo, ctx, target, "legacy-before-reconstruction", 100)

	pending := ownershipTargetSnapshotWithRetentionForTest(t, repo, ctx, ownershipTestCollector, usageSnapshotRetentionImportPending)
	pendingTarget := ownershipTargetsByTranscript(t, pending.Targets)[transcript]
	claims := ownershipTestClaims(t, make([]byte, pluginsdk.UsageOwnershipNamespaceKeySizeV1), []ownershipClaimInput{{key: "reconstructed", ordinal: 0, tokens: 10}})
	generation := beginLegacyOwnershipTestGeneration(t, repo, ctx, ownershipBeginRequest(pending, true), pendingTarget, claims, nil)
	sealOwnershipTestGeneration(t, repo, ctx, generation)
	_, err = repo.db.ExecContext(ctx, repo.db.Rebind(`DELETE FROM usage_collection_snapshot_pins
		WHERE scope_id=? AND source=? AND retention_role=? AND snapshot_id=?`),
		usageScopeID("ws-1", "org-a"), "plugin:"+ownershipTestCollector, usageSnapshotRetentionImportPending, pending.SnapshotID)
	require.NoError(t, err)
	_, err = requireOwnershipTestPublisher(t, repo).PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, generation.id)
	require.ErrorIs(t, err, ErrUsageNotVisible, "legacy reconstruction requires the exact durable pending-import snapshot pin")
	assertUsageSnapshotPin(t, repo, usageSnapshotRetentionImportCurrent, current.SnapshotID)
	assertUsageSnapshotPinAbsent(t, repo, usageSnapshotRetentionImportPending)
	var activeLegacy, scopeGeneration int64
	require.NoError(t, repo.db.GetContext(ctx, &activeLegacy, repo.db.Rebind(`SELECT COUNT(*) FROM usage_observation_items
		WHERE source=? AND item_id=? AND retired=0`), "plugin:"+ownershipTestCollector, "legacy-before-reconstruction"))
	require.EqualValues(t, 1, activeLegacy)
	require.NoError(t, repo.db.GetContext(ctx, &scopeGeneration, repo.db.Rebind(`SELECT scope_generation FROM usage_ownership_scope_state WHERE scope_id=?`), usageScopeID("ws-1", "org-a")))
	require.Zero(t, scopeGeneration)
	wrongPin, err := repo.ListUsageCollectionTargets(ctx, ownershipTestCollector, retainUsageSnapshotQuery(current.SnapshotID, usageSnapshotRetentionImportPending))
	require.NoError(t, err)
	require.True(t, wrongPin.SnapshotRetentionApplied)
	_, err = requireOwnershipTestPublisher(t, repo).PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, generation.id)
	require.ErrorIs(t, err, ErrUsageNotVisible, "a pending pin to a different snapshot cannot authorize legacy reconstruction")
	assertUsageSnapshotPin(t, repo, usageSnapshotRetentionImportCurrent, current.SnapshotID)
	assertUsageSnapshotPin(t, repo, usageSnapshotRetentionImportPending, current.SnapshotID)
	require.NoError(t, repo.db.GetContext(ctx, &scopeGeneration, repo.db.Rebind(`SELECT scope_generation FROM usage_ownership_scope_state WHERE scope_id=?`), usageScopeID("ws-1", "org-a")))
	require.Zero(t, scopeGeneration)
	restored, err := repo.ListUsageCollectionTargets(ctx, ownershipTestCollector, retainUsageSnapshotQuery(pending.SnapshotID, usageSnapshotRetentionImportPending))
	require.NoError(t, err)
	require.True(t, restored.SnapshotRetentionApplied)

	createOwnershipPublicationFailureTrigger(t, repo, postgres)
	_, err = requireOwnershipTestPublisher(t, repo).PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, generation.id)
	require.ErrorContains(t, err, "ownership publish crash")
	assertUsageSnapshotPin(t, repo, usageSnapshotRetentionImportCurrent, current.SnapshotID)
	assertUsageSnapshotPin(t, repo, usageSnapshotRetentionImportPending, pending.SnapshotID)
	require.NoError(t, repo.db.GetContext(ctx, &scopeGeneration, repo.db.Rebind(`SELECT scope_generation FROM usage_ownership_scope_state WHERE scope_id=?`), usageScopeID("ws-1", "org-a")))
	require.Zero(t, scopeGeneration, "failed publication must not advance the visible ownership generation")
	dropOwnershipPublicationFailureTrigger(t, repo, postgres)

	receipt, err := requireOwnershipTestPublisher(t, repo).PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, generation.id)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, receipt.State)
	assertUsageSnapshotPin(t, repo, usageSnapshotRetentionImportCurrent, pending.SnapshotID)
	assertUsageSnapshotPinAbsent(t, repo, usageSnapshotRetentionImportPending)
	replayed, err := requireOwnershipTestPublisher(t, repo).PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, generation.id)
	require.NoError(t, err)
	require.Equal(t, receipt.ReceiptID, replayed.ReceiptID, "a committed reconstruction retry must preserve its receipt and current pin")
	assertUsageSnapshotPin(t, repo, usageSnapshotRetentionImportCurrent, pending.SnapshotID)
	require.NoError(t, repo.db.GetContext(ctx, &activeLegacy, repo.db.Rebind(`SELECT COUNT(*) FROM usage_observation_items WHERE source=? AND item_id=? AND retired=0`),
		"plugin:"+ownershipTestCollector, "legacy-before-reconstruction"))
	require.Zero(t, activeLegacy)
	report := preparedOwnershipTestReport(t, repo, ctx, "model")
	assertOwnershipReportInputTokens(t, report, 10)
}

func ownershipTargetSnapshotWithRetentionForTest(
	t *testing.T,
	repo *Repository,
	ctx context.Context,
	collector string,
	role string,
) pluginsdk.UsageCollectionTargetPageV1 {
	t.Helper()
	query := pluginsdk.UsageCollectionTargetQueryV1{WorkspaceID: "ws-1", Limit: 200, SnapshotRetentionRole: role}
	var page pluginsdk.UsageCollectionTargetPageV1
	for range 8 {
		var err error
		page, err = repo.ListUsageCollectionTargets(ctx, collector, query)
		require.NoError(t, err)
		if !page.Preparing {
			break
		}
	}
	require.False(t, page.Preparing, "retained target snapshot should be prepared within bounded pages")
	require.True(t, page.SnapshotRetentionApplied)
	for page.HasMore {
		query.SnapshotID, query.Cursor, query.SnapshotRetentionRole = page.SnapshotID, page.NextCursor, ""
		next, err := repo.ListUsageCollectionTargets(ctx, collector, query)
		require.NoError(t, err)
		page.Targets = append(page.Targets, next.Targets...)
		page.HasMore, page.NextCursor = next.HasMore, next.NextCursor
	}
	return page
}

func assertUsageSnapshotPin(t *testing.T, repo *Repository, role, snapshot string) {
	t.Helper()
	var actual string
	require.NoError(t, repo.db.Get(&actual, repo.db.Rebind(`SELECT snapshot_id FROM usage_collection_snapshot_pins
		WHERE scope_id=? AND source=? AND retention_role=?`), usageScopeID("ws-1", "org-a"), "plugin:"+ownershipTestCollector, role))
	require.Equal(t, snapshot, actual)
}

func assertUsageSnapshotPinAbsent(t *testing.T, repo *Repository, role string) {
	t.Helper()
	var count int64
	require.NoError(t, repo.db.Get(&count, repo.db.Rebind(`SELECT COUNT(*) FROM usage_collection_snapshot_pins
		WHERE scope_id=? AND source=? AND retention_role=?`), usageScopeID("ws-1", "org-a"), "plugin:"+ownershipTestCollector, role))
	require.Zero(t, count)
}

func retainUsageSnapshotQuery(snapshotID, role string) pluginsdk.UsageCollectionTargetQueryV1 {
	return pluginsdk.UsageCollectionTargetQueryV1{
		WorkspaceID: "ws-1", Limit: 1, SnapshotID: snapshotID, SnapshotRetentionRole: role,
	}
}

func releaseUsageSnapshotQuery(snapshotID, role string) pluginsdk.UsageCollectionTargetQueryV1 {
	query := retainUsageSnapshotQuery(snapshotID, role)
	query.ReleaseSnapshotRetention = true
	return query
}
