package sqlite

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/common/usagehistory"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

// @covers AC-COSTS-USAGE-HISTORY-004.7 AC-COSTS-USAGE-HISTORY-004.9
func TestUsageOwnershipGenerationStagesCompleteInventoryBeforeSeal(t *testing.T) {
	runUsageOwnershipGenerationStagesCompleteInventoryBeforeSeal(t, false)
}

func TestUsageOwnershipOpaqueAgentSession(t *testing.T) {
	repo, tasks := currentTargetDatabaseFixture(t, false)
	_, err := repo.db.Exec(`UPDATE task_sessions SET agent_profile_snapshot='{"agent_name":"opencode-acp","agent_display_name":"Custom"}' WHERE id='session-1'`)
	require.NoError(t, err)
	require.NoError(t, tasks.UpdateSessionMetadata(t.Context(), "session-1", map[string]any{"acp": map[string]any{"session_id": "ses_AbC"}}))
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	page := ownershipTargetSnapshotForTest(t, repo, ctx, "ownership-reader")
	require.Len(t, page.Targets, 1)
	target := page.Targets[0]
	require.Equal(t, "opencode-acp", target.AgentRegistryID)
	started, err := repo.BeginUsageOwnershipGeneration(ctx, "ownership-reader", ownershipBeginRequest(page, false))
	require.NoError(t, err)
	require.Len(t, target.OwnershipSourceHandle, pluginsdk.UsageOwnershipDigestSizeV1)
	chunk := ownershipClaimChunkForTest(started.GenerationID, target.OwnershipSourceHandle, target.SubjectBinding, 1, 1)
	result, err := repo.StageUsageOwnershipClaimChunk(ctx, "ownership-reader", chunk)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusAcceptedV1, result.Status)
}

func TestUsageOwnershipPostgresGenerationStagesCompleteInventoryBeforeSeal(t *testing.T) {
	runUsageOwnershipGenerationStagesCompleteInventoryBeforeSeal(t, true)
}

func TestUsageOwnershipSealRevalidatesRevokedSourceGrant(t *testing.T) {
	runUsageOwnershipSealRevalidatesRevokedSourceGrant(t, false)
}

func TestUsageOwnershipPostgresSealRevalidatesRevokedSourceGrant(t *testing.T) {
	runUsageOwnershipSealRevalidatesRevokedSourceGrant(t, true)
}

func runUsageOwnershipGenerationStagesCompleteInventoryBeforeSeal(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	const transcriptID = "11111111-1111-4111-8111-111111111111"
	require.NoError(t, tasks.UpdateSessionMetadata(t.Context(), "session-1", map[string]any{"acp": map[string]any{"session_id": transcriptID}}))
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	page := ownershipTargetSnapshotForTest(t, repo, ctx, "ownership-reader")
	require.Len(t, page.Targets, 1)
	target := page.Targets[0]
	require.Len(t, target.OwnershipSourceHandle, pluginsdk.UsageOwnershipDigestSizeV1)

	request := pluginsdk.UsageOwnershipGenerationBeginRequestV1{
		RequestID: uuid.NewString(), WorkspaceID: "ws-1", TargetSnapshotID: page.SnapshotID, TargetSnapshotUpperBound: page.SnapshotUpperBound,
	}
	started, err := repo.BeginUsageOwnershipGeneration(ctx, "ownership-reader", request)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusAcceptedV1, started.Status)
	require.Len(t, started.NamespaceKey, pluginsdk.UsageOwnershipNamespaceKeySizeV1)
	require.EqualValues(t, 0, started.BaseScopeGeneration)
	replayed, err := repo.BeginUsageOwnershipGeneration(ctx, "ownership-reader", request)
	require.NoError(t, err)
	require.Equal(t, started.GenerationID, replayed.GenerationID)
	require.Equal(t, started.NamespaceKey, replayed.NamespaceKey)

	chunk := ownershipClaimChunkForTest(started.GenerationID, target.OwnershipSourceHandle, target.SubjectBinding, 1, 1)
	chunkResult, err := repo.StageUsageOwnershipClaimChunk(ctx, "ownership-reader", chunk)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusAcceptedV1, chunkResult.Status)
	require.Equal(t, target.SubjectBinding, chunkResult.SubjectBinding)
	replayedChunk, err := repo.StageUsageOwnershipClaimChunk(ctx, "ownership-reader", chunk)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusAcceptedV1, replayedChunk.Status)
	conflictChunk := ownershipClaimChunkForTest(started.GenerationID, target.OwnershipSourceHandle, target.SubjectBinding, 1, 2)
	conflict, err := repo.StageUsageOwnershipClaimChunk(ctx, "ownership-reader", conflictChunk)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusConflictV1, conflict.Status)

	manifest := ownershipManifestPageForTest(started.GenerationID, target)
	manifest.Sources[0].ExpectedClaimCount = 2
	manifest.Sources[0].ExpectedChunkCount = 2
	manifestResult, err := repo.StageUsageOwnershipManifestPage(ctx, "ownership-reader", manifest)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusAcceptedV1, manifestResult.Status)
	replayedManifest, err := repo.StageUsageOwnershipManifestPage(ctx, "ownership-reader", manifest)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusAcceptedV1, replayedManifest.Status)

	manifestDigest, err := pluginsdk.ComputeUsageOwnershipManifestDigestV1([]pluginsdk.UsageOwnershipManifestPageV1{manifest})
	require.NoError(t, err)
	sealRequest := pluginsdk.UsageOwnershipSealRequestV1{GenerationID: started.GenerationID, ManifestPageCount: 1, SourceCount: 1, ManifestDigest: manifestDigest}
	incomplete, err := repo.SealUsageOwnershipGeneration(ctx, "ownership-reader", sealRequest)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusIncompleteV1, incomplete.Status)
	require.Nil(t, incomplete.Receipt)
	var state string
	require.NoError(t, repo.db.GetContext(ctx, &state, repo.db.Rebind(`SELECT state FROM usage_ownership_generations WHERE generation_id = ?`), started.GenerationID))
	require.Equal(t, "staging", state)
	secondChunk := ownershipClaimChunkForTest(started.GenerationID, target.OwnershipSourceHandle, target.SubjectBinding, 0, 0)
	secondChunkResult, err := repo.StageUsageOwnershipClaimChunk(ctx, "ownership-reader", secondChunk)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusAcceptedV1, secondChunkResult.Status)

	sealed, err := repo.SealUsageOwnershipGeneration(ctx, "ownership-reader", sealRequest)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusSealedV1, sealed.Status)
	require.NotNil(t, sealed.Receipt)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateSealedV1, sealed.Receipt.State)
	require.Nil(t, sealed.Receipt.PublishedScopeGeneration)
	var currentGeneration string
	var scopeGeneration int64
	require.NoError(t, repo.db.QueryRowxContext(ctx, repo.db.Rebind(`SELECT scope_generation,current_generation_id FROM usage_ownership_scope_state WHERE scope_id = ?`), usageScopeID("ws-1", "org-a")).Scan(&scopeGeneration, &currentGeneration))
	require.Zero(t, scopeGeneration)
	require.Empty(t, currentGeneration, "sealing must not publish ownership or acknowledge credit")

	receipt, err := repo.GetUsageOwnershipGenerationReceipt(ctx, "ownership-reader", started.GenerationID)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusFoundV1, receipt.Status)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateSealedV1, receipt.Receipt.State)
	aborted, err := repo.AbortUsageOwnershipGeneration(ctx, "ownership-reader", started.GenerationID)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusSealedV1, aborted.Status, "a sealed generation cannot be aborted")
	committedReceipt, err := requireOwnershipTestPublisher(t, repo).PublishUsageOwnershipGeneration(ctx, "ownership-reader", started.GenerationID)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, committedReceipt.State)
	aborted, err = repo.AbortUsageOwnershipGeneration(ctx, "ownership-reader", started.GenerationID)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusCommittedV1, aborted.Status, "a committed generation cannot be aborted")
}

func runUsageOwnershipSealRevalidatesRevokedSourceGrant(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	const transcriptID = "11111111-1111-4111-8111-111111111111"
	require.NoError(t, tasks.UpdateSessionMetadata(t.Context(), "session-1", map[string]any{"acp": map[string]any{"session_id": transcriptID}}))
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	targetPage := ownershipTargetSnapshotForTest(t, repo, ctx, "ownership-reader")
	require.Len(t, targetPage.Targets, 1)
	target := targetPage.Targets[0]
	started, err := repo.BeginUsageOwnershipGeneration(ctx, "ownership-reader", pluginsdk.UsageOwnershipGenerationBeginRequestV1{
		RequestID: uuid.NewString(), WorkspaceID: "ws-1", TargetSnapshotID: targetPage.SnapshotID,
		TargetSnapshotUpperBound: targetPage.SnapshotUpperBound,
	})
	require.NoError(t, err)
	chunk := ownershipClaimChunkForTest(started.GenerationID, target.OwnershipSourceHandle, target.SubjectBinding, 0, 0)
	chunkResult, err := repo.StageUsageOwnershipClaimChunk(ctx, "ownership-reader", chunk)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusAcceptedV1, chunkResult.Status)
	manifest := ownershipManifestPageForTest(started.GenerationID, target)
	manifestResult, err := repo.StageUsageOwnershipManifestPage(ctx, "ownership-reader", manifest)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusAcceptedV1, manifestResult.Status)

	source, err := collectorSource("ownership-reader")
	require.NoError(t, err)
	result, err := repo.db.ExecContext(ctx, repo.db.Rebind(`DELETE FROM usage_collection_grants WHERE source = ? AND binding_id = ? AND scope_id = ?`),
		source, target.SubjectBinding, usageScopeID("ws-1", "org-a"))
	require.NoError(t, err)
	deleted, err := result.RowsAffected()
	require.NoError(t, err)
	require.EqualValues(t, 1, deleted)
	digest, err := pluginsdk.ComputeUsageOwnershipManifestDigestV1([]pluginsdk.UsageOwnershipManifestPageV1{manifest})
	require.NoError(t, err)
	seal, err := repo.SealUsageOwnershipGeneration(ctx, "ownership-reader", pluginsdk.UsageOwnershipSealRequestV1{
		GenerationID: started.GenerationID, ManifestPageCount: 1, SourceCount: 1, ManifestDigest: digest,
	})
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusAuthorizationChangedV1, seal.Status)
	require.Nil(t, seal.Receipt)
	var state string
	require.NoError(t, repo.db.GetContext(ctx, &state, repo.db.Rebind(`SELECT state FROM usage_ownership_generations WHERE generation_id = ?`), started.GenerationID))
	require.Equal(t, usageOwnershipGenerationStaging, state)
	var scopeGeneration int64
	require.NoError(t, repo.db.GetContext(ctx, &scopeGeneration, repo.db.Rebind(`SELECT scope_generation FROM usage_ownership_scope_state WHERE scope_id = ?`), usageScopeID("ws-1", "org-a")))
	require.Zero(t, scopeGeneration)
}

func ownershipTargetSnapshotForTest(t *testing.T, repo *Repository, ctx context.Context, collector string) pluginsdk.UsageCollectionTargetPageV1 {
	t.Helper()
	query := pluginsdk.UsageCollectionTargetQueryV1{WorkspaceID: "ws-1", Limit: 200}
	var page pluginsdk.UsageCollectionTargetPageV1
	for range 8 {
		var err error
		page, err = repo.ListUsageCollectionTargets(ctx, collector, query)
		require.NoError(t, err)
		if !page.Preparing {
			break
		}
	}
	require.False(t, page.Preparing, "fixture target snapshot should be prepared within bounded pages")
	for page.HasMore {
		query.SnapshotID, query.Cursor = page.SnapshotID, page.NextCursor
		next, err := repo.ListUsageCollectionTargets(ctx, collector, query)
		require.NoError(t, err)
		page.Targets = append(page.Targets, next.Targets...)
		page.HasMore, page.NextCursor = next.HasMore, next.NextCursor
	}
	return page
}

func ownershipManifestPageForTest(generation string, target pluginsdk.UsageCollectionTargetV1) pluginsdk.UsageOwnershipManifestPageV1 {
	return pluginsdk.UsageOwnershipManifestPageV1{GenerationID: generation, PageIndex: 0, Sources: []pluginsdk.UsageOwnershipSourceManifestV1{{
		SourceHandle: target.OwnershipSourceHandle, SubjectBinding: target.SubjectBinding, SourceOrderRank: 0,
		SourceFingerprint: "fixture-fingerprint", ReaderSemanticsVersion: "fixture-semantics",
		Operation: pluginsdk.UsageOwnershipSourceReplaceV1, ExpectedClaimCount: 1, ExpectedChunkCount: 1,
	}}}
}

func ownershipClaimChunkForTest(generation string, handle []byte, binding string, chunkIndex uint32, ordinal uint64) pluginsdk.UsageOwnershipClaimChunkV1 {
	return pluginsdk.UsageOwnershipClaimChunkV1{
		GenerationID: generation, SourceHandle: append([]byte(nil), handle...), SubjectBinding: binding, ChunkIndex: chunkIndex,
		Claims: []pluginsdk.UsageOwnershipClaimV1{{
			SourceOrdinal: ordinal, MessageCount: 1, ModelGroup: "fixture-model", RawModelID: "fixture-model",
			ModelProvider: "fixture-provider", Client: "codex", Undated: true,
			Tokens: &pluginsdk.UsageTokenAmountsV1{}, Cost: &pluginsdk.UsageOwnershipCostV1{Source: pluginsdk.UsageOwnershipCostUnknownV1},
		}},
	}
}
