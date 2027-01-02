package sqlite

import (
	"bytes"
	"testing"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/common/usagehistory"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

// @covers AC-COSTS-USAGE-HISTORY-004.7 AC-COSTS-USAGE-HISTORY-004.8
func TestUsageOwnershipRetainsPriorTranscriptSourceAfterTranscriptChange(t *testing.T) {
	runUsageOwnershipRetainsPriorTranscriptSourceAfterTranscriptChange(t, false)
}

func TestUsageOwnershipPostgresRetainsPriorTranscriptSourceAfterTranscriptChange(t *testing.T) {
	runUsageOwnershipRetainsPriorTranscriptSourceAfterTranscriptChange(t, true)
}

func runUsageOwnershipRetainsPriorTranscriptSourceAfterTranscriptChange(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	const oldTranscript = "11111111-1111-4111-8111-111111111111"
	const newTranscript = "22222222-2222-4222-8222-222222222222"
	require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(oldTranscript)))

	namespace := bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1)
	snapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	old := ownershipTargetsByTranscript(t, snapshot.Targets)[oldTranscript]
	oldClaims := ownershipTestClaims(t, namespace, []ownershipClaimInput{
		{key: "shared", ordinal: 0, tokens: 40, usd: 0.004},
		{key: "old-only", ordinal: 1, tokens: 20, usd: 0.002},
	})
	first := beginOwnershipTestGeneration(t, repo, ctx, snapshot, uuid.NewString(), []ownershipTestSource{{
		target: old, rank: 0, fingerprint: "old-reader-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1,
		dailyCoverage: ownershipTestDayRange("2026-01-02", "2026-01-02", "UTC"), claims: oldClaims,
	}})
	sealOwnershipTestGeneration(t, repo, ctx, first)
	receipt, err := repo.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, first.id)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, receipt.State)

	require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(newTranscript)))
	require.NoError(t, repo.refreshUsageCollectionTargets(ctx, "ws-1", "task-1", "session-1"))
	snapshot = ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	require.Len(t, snapshot.Targets, 2, "the earlier saved source and latest transcript need separate targets")
	targets := ownershipTargetsByTranscript(t, snapshot.Targets)
	retained, current := targets[oldTranscript], targets[newTranscript]
	require.NotEmpty(t, retained.SubjectBinding)
	require.NotEmpty(t, current.SubjectBinding)
	require.NotEqual(t, retained.SubjectBinding, current.SubjectBinding)
	require.NotNil(t, retained.PriorOwnershipSource, "the earlier binding must retain its committed source metadata")
	require.Nil(t, current.PriorOwnershipSource, "different transcripts do not inherit each other's source metadata")

	newClaims := ownershipTestClaims(t, namespace, []ownershipClaimInput{
		{key: "shared", ordinal: 0, tokens: 80, usd: 0.008},
		{key: "new-only", ordinal: 1, tokens: 30, usd: 0.003},
	})
	second := beginOwnershipTestGeneration(t, repo, ctx, snapshot, uuid.NewString(), []ownershipTestSource{
		{target: retained, rank: 0, fingerprint: retained.PriorOwnershipSource.SourceFingerprint,
			operation: pluginsdk.UsageOwnershipSourcePreserveV1, prior: retained.PriorOwnershipSource.SourceRevision},
		{target: current, rank: 1, fingerprint: "new-reader-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1,
			dailyCoverage: ownershipTestDayRange("2026-01-02", "2026-01-02", "UTC"), claims: newClaims},
	})
	sealOwnershipTestGeneration(t, repo, ctx, second)
	receipt, err = repo.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, second.id)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, receipt.State)
	var sharedWinnerCount int64
	require.NoError(t, repo.db.GetContext(ctx, &sharedWinnerCount, repo.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_claims
		WHERE scope_id=? AND collector=? AND source_ordinal=0 AND key_present=1 AND ownership_winner=1`),
		usageScopeID("ws-1", "org-a"), "plugin:"+ownershipTestCollector))
	require.EqualValues(t, 1, sharedWinnerCount)
	var sharedWinnerBinding string
	require.NoError(t, repo.db.GetContext(ctx, &sharedWinnerBinding, repo.db.Rebind(`SELECT binding_id FROM usage_ownership_claims
		WHERE scope_id=? AND collector=? AND source_ordinal=0 AND key_present=1 AND ownership_winner=1`),
		usageScopeID("ws-1", "org-a"), "plugin:"+ownershipTestCollector))
	require.Equal(t, retained.SubjectBinding, sharedWinnerBinding, "the lower pinned rank keeps the duplicate key")
	drainOwnershipGenerationCompaction(t, repo)
	assertOwnershipReportTotals(t, preparedOwnershipTestReport(t, repo, ctx, "model"), 90, 90)
	assertOwnershipSessionTotals(t, repo, ctx, map[string][2]int64{"session-1": {90, 90}})
	assertOwnershipDatedTotals(t, repo, ctx, "2026-01-02", 90, 90)

	snapshot = ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	targets = ownershipTargetsByTranscript(t, snapshot.Targets)
	retained, current = targets[oldTranscript], targets[newTranscript]
	require.NotNil(t, retained.PriorOwnershipSource)
	require.NotNil(t, current.PriorOwnershipSource)
	third := beginOwnershipTestGeneration(t, repo, ctx, snapshot, uuid.NewString(), []ownershipTestSource{
		{target: retained, rank: retained.PriorOwnershipSource.SourceOrderRank,
			fingerprint: retained.PriorOwnershipSource.SourceFingerprint, operation: pluginsdk.UsageOwnershipSourcePreserveV1,
			prior: retained.PriorOwnershipSource.SourceRevision},
		{target: current, rank: current.PriorOwnershipSource.SourceOrderRank,
			fingerprint: current.PriorOwnershipSource.SourceFingerprint, operation: pluginsdk.UsageOwnershipSourcePreserveV1,
			prior: current.PriorOwnershipSource.SourceRevision},
	})
	sealOwnershipTestGeneration(t, repo, ctx, third)
	receipt, err = repo.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, third.id)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, receipt.State)
	drainOwnershipGenerationCompaction(t, repo)
	assertOwnershipReportTotals(t, preparedOwnershipTestReport(t, repo, ctx, "model"), 90, 90)
	assertOwnershipSessionTotals(t, repo, ctx, map[string][2]int64{"session-1": {90, 90}})
	assertOwnershipDatedTotals(t, repo, ctx, "2026-01-02", 90, 90)
}

// @covers AC-COSTS-USAGE-HISTORY-004.9
func TestUsageOwnershipTranscriptTargetsHonorErasureAndSourceScope(t *testing.T) {
	runUsageOwnershipTranscriptTargetsHonorErasureAndSourceScope(t, false)
}

func TestUsageOwnershipPostgresTranscriptTargetsHonorErasureAndSourceScope(t *testing.T) {
	runUsageOwnershipTranscriptTargetsHonorErasureAndSourceScope(t, true)
}

func runUsageOwnershipTranscriptTargetsHonorErasureAndSourceScope(t *testing.T, postgres bool) {
	t.Run("erasure", func(t *testing.T) {
		repo, tasks := currentTargetDatabaseFixture(t, postgres)
		ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
		const oldTranscript = "33333333-3333-4333-8333-333333333333"
		const newTranscript = "44444444-4444-4444-8444-444444444444"
		require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(oldTranscript)))
		snapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
		old := ownershipTargetsByTranscript(t, snapshot.Targets)[oldTranscript]
		claims := ownershipTestClaims(t, bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1), []ownershipClaimInput{{
			key: "erasure-old-source", ordinal: 0, tokens: 10, usd: 0.001,
		}})
		first := beginOwnershipTestGeneration(t, repo, ctx, snapshot, uuid.NewString(), []ownershipTestSource{{
			target: old, fingerprint: "erasure-old-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1,
			claims: claims,
		}})
		sealOwnershipTestGeneration(t, repo, ctx, first)
		receipt, err := repo.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, first.id)
		require.NoError(t, err)
		require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, receipt.State)

		require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(newTranscript)))
		require.NoError(t, repo.refreshUsageCollectionTargets(ctx, "ws-1", "task-1", "session-1"))
		snapshot = ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
		require.Len(t, snapshot.Targets, 2)
		targets := ownershipTargetsByTranscript(t, snapshot.Targets)
		retained, current := targets[oldTranscript], targets[newTranscript]
		require.NotNil(t, retained.PriorOwnershipSource)
		generation := beginOwnershipTestGeneration(t, repo, ctx, snapshot, uuid.NewString(), []ownershipTestSource{
			{target: retained, rank: retained.PriorOwnershipSource.SourceOrderRank,
				fingerprint: retained.PriorOwnershipSource.SourceFingerprint, operation: pluginsdk.UsageOwnershipSourcePreserveV1,
				prior: retained.PriorOwnershipSource.SourceRevision},
			{target: current, rank: 1, fingerprint: "erasure-new-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1},
		})
		sealOwnershipTestGeneration(t, repo, ctx, generation)
		require.NoError(t, repo.BeginOrganizationUsageErasure(ctx, "org-a"))
		_, err = repo.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, generation.id)
		require.ErrorIs(t, err, ErrUsageNotVisible)
		var state, currentGeneration string
		var scopeGeneration, outputs, items int64
		scope := usageScopeID("ws-1", "org-a")
		require.NoError(t, repo.db.GetContext(ctx, &state, repo.db.Rebind(`SELECT state FROM usage_ownership_generations WHERE generation_id=?`), generation.id))
		require.NoError(t, repo.db.GetContext(ctx, &currentGeneration, repo.db.Rebind(`SELECT current_generation_id FROM usage_ownership_scope_state WHERE scope_id=?`), scope))
		require.NoError(t, repo.db.GetContext(ctx, &scopeGeneration, repo.db.Rebind(`SELECT scope_generation FROM usage_ownership_scope_state WHERE scope_id=?`), scope))
		require.NoError(t, repo.db.GetContext(ctx, &outputs, repo.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_outputs WHERE scope_id=? AND collector=?`), scope, "plugin:"+ownershipTestCollector))
		require.NoError(t, repo.db.GetContext(ctx, &items, repo.db.Rebind(`SELECT COUNT(*) FROM usage_observation_items WHERE scope_id=? AND source=?`), scope, "plugin:"+ownershipTestCollector))
		require.Equal(t, usageOwnershipGenerationSealed, state)
		require.Equal(t, first.id, currentGeneration)
		require.EqualValues(t, 1, scopeGeneration)
		require.EqualValues(t, 1, outputs)
		require.EqualValues(t, 1, items)
	})

	t.Run("source-scope", func(t *testing.T) {
		repo, tasks := currentTargetDatabaseFixture(t, postgres)
		ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
		const oldTranscript = "55555555-5555-4555-8555-555555555555"
		const newTranscript = "66666666-6666-4666-8666-666666666666"
		require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(oldTranscript)))
		snapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
		old := ownershipTargetsByTranscript(t, snapshot.Targets)[oldTranscript]
		claims := ownershipTestClaims(t, bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1), []ownershipClaimInput{{
			key: "transferred-old-source", ordinal: 0, tokens: 10, usd: 0.001,
		}})
		first := beginOwnershipTestGeneration(t, repo, ctx, snapshot, uuid.NewString(), []ownershipTestSource{{
			target: old, fingerprint: "transferred-old-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1,
			claims: claims,
		}})
		sealOwnershipTestGeneration(t, repo, ctx, first)
		receipt, err := repo.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, first.id)
		require.NoError(t, err)
		require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, receipt.State)
		require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(newTranscript)))
		require.NoError(t, repo.refreshUsageCollectionTargets(ctx, "ws-1", "task-1", "session-1"))

		_, err = repo.db.ExecContext(ctx, repo.db.Rebind(`UPDATE workspaces SET org_id='org-b' WHERE id='ws-1'`))
		require.NoError(t, err)
		transferred := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
		for _, target := range transferred.Targets {
			require.Nil(t, target.PriorOwnershipSource, "a different source scope cannot inherit a prior target")
			require.NotEqual(t, oldTranscript, valueOrEmpty(target.ExternalSessionID), "the prior transcript must stay in the original scope")
		}
		var priorGrants int64
		require.NoError(t, repo.db.GetContext(ctx, &priorGrants, repo.db.Rebind(`SELECT COUNT(*) FROM usage_collection_snapshot_grants
			WHERE snapshot_id=? AND scope_id=? AND source=? AND binding_id=?`), transferred.SnapshotID,
			usageScopeID("ws-1", "org-b"), "plugin:"+ownershipTestCollector, old.SubjectBinding))
		require.Zero(t, priorGrants, "a transferred workspace cannot grant the prior-scope binding")
	})
}

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
