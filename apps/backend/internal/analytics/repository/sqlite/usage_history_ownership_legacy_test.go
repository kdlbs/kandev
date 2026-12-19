package sqlite

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/common/usagehistory"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

func TestUsageOwnershipLegacyRowsRequireExplicitReconstruction(t *testing.T) {
	runUsageOwnershipLegacyRowsRequireExplicitReconstruction(t, false)
}

func TestUsageOwnershipPostgresLegacyRowsRequireExplicitReconstruction(t *testing.T) {
	runUsageOwnershipLegacyRowsRequireExplicitReconstruction(t, true)
}

func runUsageOwnershipLegacyRowsRequireExplicitReconstruction(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	transcript := uuid.NewString()
	require.NoError(t, tasks.UpdateSessionMetadata(t.Context(), "session-1", transcriptMetadata(transcript)))
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	snapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	target := ownershipTargetsByTranscript(t, snapshot.Targets)[transcript]
	recordLegacyUsageObservation(t, repo, ctx, target, "legacy-item", 100)

	blocked, err := repo.BeginUsageOwnershipGeneration(ctx, ownershipTestCollector, ownershipBeginRequest(snapshot, false))
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusLegacyReconstructionRequiredV1, blocked.Status)
	require.True(t, blocked.LegacyReconstructionRequired)
	require.Empty(t, blocked.GenerationID)
	require.Empty(t, blocked.NamespaceKey)
	var generations int64
	require.NoError(t, repo.db.GetContext(ctx, &generations, repo.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_generations WHERE scope_id=?`), usageScopeID("ws-1", "org-a")))
	require.Zero(t, generations, "ordinary acquisition does not create ownership staging over legacy items")

	namespaceKey := make([]byte, pluginsdk.UsageOwnershipNamespaceKeySizeV1)
	claims := ownershipTestClaims(t, namespaceKey, []ownershipClaimInput{{key: "reconstructed", ordinal: 0, tokens: 10}})
	reconstructionRequest := ownershipBeginRequest(snapshot, true)
	generation := beginLegacyOwnershipTestGeneration(t, repo, ctx, reconstructionRequest, target, claims, nil)
	replayed, err := repo.BeginUsageOwnershipGeneration(ctx, ownershipTestCollector, reconstructionRequest)
	require.NoError(t, err)
	require.Equal(t, generation.id, replayed.GenerationID)
	require.True(t, replayed.LegacyReconstructionRequired)
	changedRequest := reconstructionRequest
	changedRequest.ReconstructLegacyObservations = false
	conflict, err := repo.BeginUsageOwnershipGeneration(ctx, ownershipTestCollector, changedRequest)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusConflictV1, conflict.Status,
		"legacy reconstruction mode is bound to the stable Begin retry identity")

	blockedWrite := contractObservation(t, target.SubjectBinding, "legacy-during-staging", 1, "legacy-model", 50)
	_, err = repo.ReportUsageObservations(ctx, ownershipTestCollector, pluginsdk.UsageObservationBatchV1{
		SchemaVersion: pluginsdk.UsageObservationSchemaVersionV1, Observations: []pluginsdk.UsageObservationV1{blockedWrite},
	})
	require.ErrorIs(t, err, ErrUsageNotVisible, "legacy writes serialize behind the ownership generation")

	sealOwnershipTestGeneration(t, repo, ctx, generation)
	_, err = requireOwnershipTestPublisher(t, repo).PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, generation.id)
	require.NoError(t, err)

	var activeLegacy, retiredLegacy int64
	require.NoError(t, repo.db.GetContext(ctx, &activeLegacy, repo.db.Rebind(`SELECT COUNT(*) FROM usage_observation_items WHERE source=? AND item_id='legacy-item' AND retired=0`), "plugin:"+ownershipTestCollector))
	require.NoError(t, repo.db.GetContext(ctx, &retiredLegacy, repo.db.Rebind(`SELECT COUNT(*) FROM usage_observation_items WHERE source=? AND item_id='legacy-item' AND retired=1`), "plugin:"+ownershipTestCollector))
	require.Zero(t, activeLegacy)
	require.EqualValues(t, 1, retiredLegacy)

	blockedAfterPublish := contractObservation(t, target.SubjectBinding, "legacy-after-publish", 1, "legacy-model", 50)
	_, err = repo.ReportUsageObservations(ctx, ownershipTestCollector, pluginsdk.UsageObservationBatchV1{
		SchemaVersion: pluginsdk.UsageObservationSchemaVersionV1, Observations: []pluginsdk.UsageObservationV1{blockedAfterPublish},
	})
	require.ErrorIs(t, err, ErrUsageNotVisible, "the v1 path cannot add credits after ownership is active")

	report := preparedOwnershipTestReport(t, repo, ctx, "model")
	assertOwnershipReportInputTokens(t, report, 10)
}

func TestUsageOwnershipIncompleteLegacyReconstructionRetainsPriorReport(t *testing.T) {
	runUsageOwnershipIncompleteLegacyReconstructionRetainsPriorReport(t, false)
}

func TestUsageOwnershipPostgresIncompleteLegacyReconstructionRetainsPriorReport(t *testing.T) {
	runUsageOwnershipIncompleteLegacyReconstructionRetainsPriorReport(t, true)
}

func runUsageOwnershipIncompleteLegacyReconstructionRetainsPriorReport(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	legacyTranscript, newTranscript := uuid.NewString(), uuid.NewString()
	require.NoError(t, tasks.UpdateSessionMetadata(t.Context(), "session-1", transcriptMetadata(legacyTranscript)))
	createCurrentTargetSession(t, tasks, "task-new", "session-new", newTranscript)
	require.NoError(t, tasks.UpdateSessionMetadata(t.Context(), "session-new", transcriptMetadata(newTranscript)))
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	snapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	targets := ownershipTargetsByTranscript(t, snapshot.Targets)
	legacyTarget, newTarget := targets[legacyTranscript], targets[newTranscript]
	recordLegacyUsageObservation(t, repo, ctx, legacyTarget, "legacy-incomplete", 100)

	claims := ownershipTestClaims(t, make([]byte, pluginsdk.UsageOwnershipNamespaceKeySizeV1), []ownershipClaimInput{{key: "only-new", ordinal: 0, tokens: 5}})
	generation := beginLegacyOwnershipTestGeneration(t, repo, ctx, ownershipBeginRequest(snapshot, true), newTarget, claims, nil)
	seal, err := repo.SealUsageOwnershipGeneration(ctx, ownershipTestCollector, generation.seal)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusIncompleteV1, seal.Status,
		"legacy reconstruction cannot retire a binding absent from the complete admitted set")
	require.Nil(t, seal.Receipt)
	var activeLegacy, scopeGeneration int64
	require.NoError(t, repo.db.GetContext(ctx, &activeLegacy, repo.db.Rebind(`SELECT COUNT(*) FROM usage_observation_items WHERE source=? AND item_id='legacy-incomplete' AND retired=0`), "plugin:"+ownershipTestCollector))
	require.EqualValues(t, 1, activeLegacy)
	require.NoError(t, repo.db.GetContext(ctx, &scopeGeneration, repo.db.Rebind(`SELECT scope_generation FROM usage_ownership_scope_state WHERE scope_id=?`), usageScopeID("ws-1", "org-a")))
	require.Zero(t, scopeGeneration)
	report := preparedOwnershipTestReport(t, repo, ctx, "model")
	assertOwnershipReportInputTokens(t, report, 100)
}

func ownershipBeginRequest(snapshot pluginsdk.UsageCollectionTargetPageV1, reconstructLegacy bool) pluginsdk.UsageOwnershipGenerationBeginRequestV1 {
	return pluginsdk.UsageOwnershipGenerationBeginRequestV1{
		RequestID: uuid.NewString(), WorkspaceID: "ws-1", TargetSnapshotID: snapshot.SnapshotID,
		TargetSnapshotUpperBound: snapshot.SnapshotUpperBound, ReconstructLegacyObservations: reconstructLegacy,
	}
}

func beginLegacyOwnershipTestGeneration(t *testing.T, repo *Repository, ctx context.Context, request pluginsdk.UsageOwnershipGenerationBeginRequestV1, target pluginsdk.UsageCollectionTargetV1, claims []pluginsdk.UsageOwnershipClaimV1, dailyCoverage []pluginsdk.UsageOwnershipDayRangeV1) ownershipTestGeneration {
	t.Helper()
	if request.ReconstructLegacyObservations {
		retained, err := repo.ListUsageCollectionTargets(ctx, ownershipTestCollector, retainUsageSnapshotQuery(request.TargetSnapshotID, usageSnapshotRetentionImportPending))
		require.NoError(t, err)
		require.Equal(t, request.TargetSnapshotID, retained.SnapshotID)
		require.Empty(t, retained.Targets)
		require.True(t, retained.SnapshotRetentionApplied)
	}
	sources := []ownershipTestSource{{
		target: target, rank: 0, fingerprint: "legacy-rebuild-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1,
		dailyCoverage: dailyCoverage, claims: claims,
	}}
	pages := ownershipTestManifestPages(t, "", sources, 1)
	started, err := repo.BeginUsageOwnershipGeneration(ctx, ownershipTestCollector, request)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusAcceptedV1, started.Status)
	require.True(t, started.LegacyReconstructionRequired)
	pages[0].GenerationID = started.GenerationID
	manifestResult, err := repo.StageUsageOwnershipManifestPage(ctx, ownershipTestCollector, pages[0])
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusAcceptedV1, manifestResult.Status)
	chunkResult, err := stageOwnershipTestClaims(ctx, repo, started.GenerationID, target, claims)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusAcceptedV1, chunkResult.Status)
	digest, err := pluginsdk.ComputeUsageOwnershipManifestDigestV1(pages)
	require.NoError(t, err)
	seal := pluginsdk.UsageOwnershipSealRequestV1{
		GenerationID: started.GenerationID, ManifestPageCount: 1,
		SourceCount: 1, ManifestDigest: digest,
	}
	return ownershipTestGeneration{id: started.GenerationID, pages: pages, seal: seal, sources: sources}
}

// @covers AC-COSTS-USAGE-HISTORY-004.8 AC-COSTS-USAGE-HISTORY-004.9
func TestUsageOwnershipLegacyReconstructionRequiresProvenDatedCoverage(t *testing.T) {
	runUsageOwnershipLegacyReconstructionRequiresProvenDatedCoverage(t, false)
}

func TestUsageOwnershipPostgresLegacyReconstructionRequiresProvenDatedCoverage(t *testing.T) {
	runUsageOwnershipLegacyReconstructionRequiresProvenDatedCoverage(t, true)
}

func runUsageOwnershipLegacyReconstructionRequiresProvenDatedCoverage(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	transcript := uuid.NewString()
	require.NoError(t, tasks.UpdateSessionMetadata(t.Context(), "session-1", transcriptMetadata(transcript)))
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	snapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	target := ownershipTargetsByTranscript(t, snapshot.Targets)[transcript]
	recordLegacyDatedUsageObservation(t, repo, ctx, target, "legacy-dated", 17, "2026-03-29", "UTC")

	claims := ownershipTestClaims(t, make([]byte, pluginsdk.UsageOwnershipNamespaceKeySizeV1), []ownershipClaimInput{{key: "reconstructed-day", ordinal: 0, tokens: 17}})
	generation := beginLegacyOwnershipTestGeneration(t, repo, ctx, ownershipBeginRequest(snapshot, true), target, claims, nil)
	seal, err := repo.SealUsageOwnershipGeneration(ctx, ownershipTestCollector, generation.seal)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusIncompleteV1, seal.Status,
		"legacy dated usage cannot be retired until the replacement carries proof for its source day")
	require.Nil(t, seal.Receipt)
	var activeLegacy, scopeGeneration int64
	require.NoError(t, repo.db.GetContext(ctx, &activeLegacy, repo.db.Rebind(`SELECT COUNT(*) FROM usage_observation_items WHERE source=? AND item_id='legacy-dated' AND retired=0`), "plugin:"+ownershipTestCollector))
	require.EqualValues(t, 1, activeLegacy)
	require.NoError(t, repo.db.GetContext(ctx, &scopeGeneration, repo.db.Rebind(`SELECT scope_generation FROM usage_ownership_scope_state WHERE scope_id=?`), usageScopeID("ws-1", "org-a")))
	require.Zero(t, scopeGeneration)

	dayClaims := ownershipTestClaims(t, make([]byte, pluginsdk.UsageOwnershipNamespaceKeySizeV1), []ownershipClaimInput{{
		key: "reconstructed-day", ordinal: 0, tokens: 17, day: "2026-03-29", timezone: "UTC",
	}})
	covered := beginLegacyOwnershipTestGeneration(t, repo, ctx, ownershipBeginRequest(snapshot, true), target, dayClaims,
		ownershipTestDayRange("2026-03-29", "2026-03-29", "UTC"))
	coveredSeal, err := repo.SealUsageOwnershipGeneration(ctx, ownershipTestCollector, covered.seal)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusSealedV1, coveredSeal.Status)
	require.NotNil(t, coveredSeal.Receipt)
	receipt, err := requireOwnershipTestPublisher(t, repo).PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, covered.id)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, receipt.State)
	require.NoError(t, repo.db.GetContext(ctx, &activeLegacy, repo.db.Rebind(`SELECT COUNT(*) FROM usage_observation_items WHERE source=? AND item_id='legacy-dated' AND retired=0`), "plugin:"+ownershipTestCollector))
	require.Zero(t, activeLegacy)
	var datedOutputs int64
	query := `SELECT
		(SELECT COUNT(*) FROM session_usage_measurements WHERE source=? AND usage_binding_id=? AND source_date=? AND retired=0)+
		(SELECT COUNT(*) FROM session_usage_buckets WHERE source=? AND usage_binding_id=? AND source_date=? AND retired=0)`
	source := "plugin:" + ownershipTestCollector
	require.NoError(t, repo.db.GetContext(ctx, &datedOutputs, repo.db.Rebind(query), source, target.SubjectBinding, "2026-03-29", source, target.SubjectBinding, "2026-03-29"))
	require.EqualValues(t, 1, datedOutputs, "the proven source day is published after atomic legacy retirement")
}

func recordLegacyDatedUsageObservation(t *testing.T, repo *Repository, ctx context.Context, target pluginsdk.UsageCollectionTargetV1, itemID string, tokens int64, sourceDate, timezone string) {
	t.Helper()
	item := contractObservation(t, target.SubjectBinding, itemID, 1, "legacy-model", tokens)
	coverageStart, coverageEnd := sourceDate+"T00:00:00Z", "2026-03-30T00:00:00Z"
	item.Coverage = &pluginsdk.UsageCoverageV1{
		CoverageStart: &coverageStart, CoverageEnd: &coverageEnd,
		SourceDate: &sourceDate, SourceTimezone: &timezone,
	}
	sealContractObservation(t, &item)
	result, err := repo.ReportUsageObservations(ctx, ownershipTestCollector, pluginsdk.UsageObservationBatchV1{
		SchemaVersion: pluginsdk.UsageObservationSchemaVersionV1, Observations: []pluginsdk.UsageObservationV1{item},
	})
	require.NoError(t, err)
	require.Equal(t, "accepted", result.Status)
}

func recordLegacyUsageObservation(t *testing.T, repo *Repository, ctx context.Context, target pluginsdk.UsageCollectionTargetV1, itemID string, tokens int64) {
	t.Helper()
	item := contractObservation(t, target.SubjectBinding, itemID, 1, "legacy-model", tokens)
	result, err := repo.ReportUsageObservations(ctx, ownershipTestCollector, pluginsdk.UsageObservationBatchV1{
		SchemaVersion: pluginsdk.UsageObservationSchemaVersionV1, Observations: []pluginsdk.UsageObservationV1{item},
	})
	require.NoError(t, err)
	require.Equal(t, "accepted", result.Status)
}
