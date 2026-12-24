package sqlite

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/common/usagehistory"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

func TestUsageOwnershipAgentMetadataPreservesBinding(t *testing.T) {
	runUsageOwnershipAgentMetadataPreservesBinding(t, false)
}

func TestUsageOwnershipPostgresAgentMetadataPreservesBinding(t *testing.T) {
	runUsageOwnershipAgentMetadataPreservesBinding(t, true)
}

func runUsageOwnershipAgentMetadataPreservesBinding(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	const transcriptID = "11111111-1111-4111-8111-111111111111"
	const collector = "ownership-reader"
	require.NoError(t, tasks.UpdateSessionMetadata(t.Context(), "session-1", map[string]any{"acp": map[string]any{"session_id": transcriptID}}))
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	page := ownershipTargetSnapshotForTest(t, repo, ctx, collector)
	require.Len(t, page.Targets, 1)
	target := page.Targets[0]
	source, err := collectorSource(collector)
	require.NoError(t, err)
	seedUsageOwnershipPriorSource(t, repo, ctx, usageScopeID("ws-1", "org-a"), source, page, target, 0, "prior", "prior-reader", 1)

	query := pluginsdk.UsageCollectionTargetQueryV1{WorkspaceID: "ws-1", CurrentTarget: &pluginsdk.UsageCollectionCurrentTargetQueryV1{TaskID: "task-1", SessionID: "session-1"}}
	byBinding := query
	selector := *query.CurrentTarget
	selector.SubjectBinding = target.SubjectBinding
	byBinding.CurrentTarget = &selector
	for _, tc := range []struct{ snapshot, wantAgent string }{
		{`{"agent_name":"copilot-acp"}`, "copilot-acp"},
		{`{"agent_name":42}`, ""},
	} {
		_, err := repo.db.ExecContext(ctx, repo.db.Rebind(`UPDATE task_sessions SET agent_profile_snapshot = ? WHERE id = ?`), tc.snapshot, "session-1")
		require.NoError(t, err)
		current, err := repo.ListUsageCollectionTargets(ctx, collector, query)
		require.NoError(t, err)
		retained, err := repo.ListUsageCollectionTargets(ctx, collector, byBinding)
		require.NoError(t, err)
		fresh := ownershipTargetSnapshotForTest(t, repo, ctx, collector)
		for _, result := range []pluginsdk.UsageCollectionTargetPageV1{current, retained, fresh} {
			require.Len(t, result.Targets, 1)
			got := result.Targets[0]
			require.Equal(t, tc.wantAgent, got.AgentRegistryID)
			require.Equal(t, target.SubjectBinding, got.SubjectBinding)
			require.Equal(t, target.OwnershipSourceHandle, got.OwnershipSourceHandle)
			require.NotNil(t, got.PriorOwnershipSource)
		}
	}
	// The binding hash is based on this JSON and predates agent metadata.
	createdAt := time.Now()
	encoded, err := json.Marshal(retainedTarget{AgentProfileSnapshot: []byte(`{"agent_name":"copilot-acp"}`), SourceTaskCreatedAt: &createdAt})
	require.NoError(t, err)
	require.NotContains(t, string(encoded), `"AgentRegistryID"`)
	require.NotContains(t, string(encoded), `"AgentProfileSnapshot"`)
	require.NotContains(t, string(encoded), `"SourceTaskCreatedAt"`)
}

// @covers AC-COSTS-USAGE-HISTORY-004.7 AC-COSTS-USAGE-HISTORY-004.9
func TestUsageOwnershipTargetReturnsOnlyOpaquePriorMetadataWhenSourceIDIsRedacted(t *testing.T) {
	runUsageOwnershipTargetReturnsOnlyOpaquePriorMetadata(t, false)
}

func TestUsageOwnershipPostgresTargetReturnsOnlyOpaquePriorMetadataWhenSourceIDIsRedacted(t *testing.T) {
	runUsageOwnershipTargetReturnsOnlyOpaquePriorMetadata(t, true)
}

func runUsageOwnershipTargetReturnsOnlyOpaquePriorMetadata(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	const transcriptID = "11111111-1111-4111-8111-111111111111"
	require.NoError(t, tasks.UpdateSessionMetadata(t.Context(), "session-1", map[string]any{"acp": map[string]any{"session_id": transcriptID}}))
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	page := ownershipTargetSnapshotForTest(t, repo, ctx, "ownership-reader")
	require.Len(t, page.Targets, 1)
	target := page.Targets[0]
	require.Nil(t, target.PriorOwnershipSource)
	require.Len(t, target.OwnershipSourceHandle, pluginsdk.UsageOwnershipDigestSizeV1)

	source, err := collectorSource("ownership-reader")
	require.NoError(t, err)
	scope := usageScopeID("ws-1", "org-a")
	seedUsageOwnershipPriorSource(t, repo, ctx, scope, source, page, target, 7, "prior-fingerprint", "prior-reader-v1", 3)

	var txTarget retainedTarget
	require.NoError(t, repo.db.GetContext(ctx, &txTarget, repo.db.Rebind(`SELECT * FROM usage_collection_bindings WHERE binding_id = ?`), target.SubjectBinding))
	txTarget.ExternalSessionID = ""
	txTarget.SourceScopeStatus = "unknown"
	tx, err := repo.db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	require.NoError(t, repo.attachUsageOwnershipSourceHandleTx(ctx, tx, source, &txTarget))
	redacted := txTarget.dto()
	require.Nil(t, redacted.ExternalSessionID, "the raw transcript identifier stays redacted")
	require.Equal(t, target.OwnershipSourceHandle, redacted.OwnershipSourceHandle)
	require.Equal(t, &pluginsdk.UsageOwnershipPriorSourceV1{
		SourceOrderRank: 7, SourceFingerprint: "prior-fingerprint", ReaderSemanticsVersion: "prior-reader-v1", SourceRevision: 3,
	}, redacted.PriorOwnershipSource)

	neverCovered := txTarget
	neverCovered.BindingID = "never-covered-binding"
	neverCovered.OwnershipSourceHandle = nil
	neverCovered.PriorOwnershipSource = nil
	require.NoError(t, repo.attachUsageOwnershipSourceHandleTx(ctx, tx, source, &neverCovered))
	require.Empty(t, neverCovered.OwnershipSourceHandle)
	require.Nil(t, neverCovered.PriorOwnershipSource, "an uncovered redacted source does not block unrelated imports")
}

func seedUsageOwnershipPriorSource(
	t *testing.T, repo *Repository, ctx context.Context, scope, source string,
	page pluginsdk.UsageCollectionTargetPageV1, target pluginsdk.UsageCollectionTargetV1, rank int64,
	fingerprint, semantics string, revision int64,
) string {
	t.Helper()
	generationID := uuid.NewString()
	now := time.Now().UTC()
	_, err := repo.db.ExecContext(ctx, repo.db.Rebind(`INSERT INTO usage_ownership_scope_state
		(scope_id,scope_generation,current_generation_id,updated_at) VALUES (?,1,?,?)`), scope, generationID, now)
	require.NoError(t, err)
	_, err = repo.db.ExecContext(ctx, repo.db.Rebind(`INSERT INTO usage_ownership_generations
		(generation_id,scope_id,workspace_id,collector,schema_version,state,base_scope_generation,target_snapshot_id,snapshot_upper_bound,
		 inventory_digest,expected_source_count,expected_manifest_page_count,sealed_manifest_digest,receipt_id,published_scope_generation,
		 source_count,chunk_count,claim_count,byte_count,created_at,updated_at,expires_at)
		VALUES (?,?,?, ?,1,'committed',0,?,?,'inventory',1,1,?,?,1,1,0,1,128,?,?,?)`), generationID, scope, "ws-1", source,
		page.SnapshotID, page.SnapshotUpperBound, strings.Repeat("a", 64), "receipt-"+generationID, now, now, now.Add(time.Hour))
	require.NoError(t, err)
	_, err = repo.db.ExecContext(ctx, repo.db.Rebind(`INSERT INTO usage_ownership_manifests
		(generation_id,scope_id,page_index,page_ordinal,binding_id,source_handle,source_order_rank,source_fingerprint,reader_semantics_version,
		 operation,expected_claim_count,expected_chunk_count,expected_prior_source_revision,source_revision,received_claim_count,received_chunk_count)
		VALUES (?,?,0,0,?,?,?,?,?,'replace',1,1,0,?,1,1)`), generationID, scope, target.SubjectBinding,
		ownershipHexDigest(target.OwnershipSourceHandle), rank, fingerprint, semantics, revision)
	require.NoError(t, err)
	return generationID
}

// @covers AC-COSTS-USAGE-HISTORY-004.7 AC-COSTS-USAGE-HISTORY-004.9
func TestUsageOwnershipRevokedSourcePreservesPriorClaimsWithoutReadingSource(t *testing.T) {
	runUsageOwnershipRevokedSourcePreservesPriorClaims(t, false)
}

func TestUsageOwnershipPostgresRevokedSourcePreservesPriorClaimsWithoutReadingSource(t *testing.T) {
	runUsageOwnershipRevokedSourcePreservesPriorClaims(t, true)
}

func runUsageOwnershipRevokedSourcePreservesPriorClaims(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	const transcriptID = "11111111-1111-4111-8111-111111111111"
	require.NoError(t, tasks.UpdateSessionMetadata(t.Context(), "session-1", map[string]any{"acp": map[string]any{"session_id": transcriptID}}))
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	page := ownershipTargetSnapshotForTest(t, repo, ctx, "ownership-reader")
	require.Len(t, page.Targets, 1)
	target := page.Targets[0]
	source, err := collectorSource("ownership-reader")
	require.NoError(t, err)
	scope := usageScopeID("ws-1", "org-a")
	priorGenerationID := seedUsageOwnershipPriorSource(t, repo, ctx, scope, source, page, target, 0, "prior-fingerprint", "prior-reader-v1", 3)
	_, err = repo.db.ExecContext(ctx, repo.db.Rebind(`INSERT INTO usage_ownership_claims
		(claim_id,generation_id,scope_id,collector,binding_id,source_handle,source_order_rank,reader_semantics_version,source_ordinal,
		 key_present,key_digest,payload_digest,payload,encoded_bytes,created_at)
		VALUES (?,?,?,?,?,?,0,'prior-reader-v1',0,0,'',?,'{"source":"prior"}',128,?)`),
		uuid.NewString(), priorGenerationID, scope, source, target.SubjectBinding, ownershipHexDigest(target.OwnershipSourceHandle),
		strings.Repeat("b", 64), time.Now().UTC())
	require.NoError(t, err)
	_, err = repo.db.ExecContext(ctx, repo.db.Rebind(`UPDATE usage_collection_bindings SET source_scope_status = 'unknown' WHERE binding_id = ?`), target.SubjectBinding)
	require.NoError(t, err)
	redactedPage, err := repo.ListUsageCollectionTargets(ctx, "ownership-reader", pluginsdk.UsageCollectionTargetQueryV1{
		WorkspaceID: "ws-1", Limit: 200, SnapshotID: page.SnapshotID,
	})
	require.NoError(t, err)
	require.Len(t, redactedPage.Targets, 1)
	redacted := redactedPage.Targets[0]
	require.Nil(t, redacted.ExternalSessionID)
	require.NotNil(t, redacted.PriorOwnershipSource)

	started, err := repo.BeginUsageOwnershipGeneration(ctx, "ownership-reader", pluginsdk.UsageOwnershipGenerationBeginRequestV1{
		RequestID: uuid.NewString(), WorkspaceID: "ws-1", TargetSnapshotID: page.SnapshotID, TargetSnapshotUpperBound: page.SnapshotUpperBound,
	})
	require.NoError(t, err)
	_, err = repo.db.ExecContext(ctx, repo.db.Rebind(`DELETE FROM usage_collection_grants WHERE source = ? AND binding_id = ? AND scope_id = ?`),
		source, redacted.SubjectBinding, scope)
	require.NoError(t, err)
	manifest := pluginsdk.UsageOwnershipManifestPageV1{GenerationID: started.GenerationID, PageIndex: 0, Sources: []pluginsdk.UsageOwnershipSourceManifestV1{{
		SourceHandle: redacted.OwnershipSourceHandle, SubjectBinding: redacted.SubjectBinding,
		SourceOrderRank: redacted.PriorOwnershipSource.SourceOrderRank, SourceFingerprint: redacted.PriorOwnershipSource.SourceFingerprint,
		ReaderSemanticsVersion: redacted.PriorOwnershipSource.ReaderSemanticsVersion, Operation: pluginsdk.UsageOwnershipSourcePreserveV1,
		ExpectedPriorSourceRevision: redacted.PriorOwnershipSource.SourceRevision,
	}}}
	staged, err := repo.StageUsageOwnershipManifestPage(ctx, "ownership-reader", manifest)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusAcceptedV1, staged.Status)
	digest, err := pluginsdk.ComputeUsageOwnershipManifestDigestV1([]pluginsdk.UsageOwnershipManifestPageV1{manifest})
	require.NoError(t, err)
	sealed, err := repo.SealUsageOwnershipGeneration(ctx, "ownership-reader", pluginsdk.UsageOwnershipSealRequestV1{
		GenerationID: started.GenerationID, ManifestPageCount: 1, SourceCount: 1, ManifestDigest: digest,
	})
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusSealedV1, sealed.Status)
	var priorClaims, newClaims int64
	require.NoError(t, repo.db.GetContext(ctx, &priorClaims, repo.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_claims WHERE generation_id = ?`), priorGenerationID))
	require.NoError(t, repo.db.GetContext(ctx, &newClaims, repo.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_claims WHERE generation_id = ?`), started.GenerationID))
	require.EqualValues(t, 1, priorClaims, "preserve does not read or replace the prior claim")
	require.Zero(t, newClaims, "the revoked source contributes no new claims")
}
