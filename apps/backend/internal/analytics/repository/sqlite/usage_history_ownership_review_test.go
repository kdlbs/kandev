package sqlite

import (
	"bytes"
	"testing"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/common/usagehistory"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

func TestUsageOwnershipGenerationAccessIsCollectorAndWorkspaceBound(t *testing.T) {
	runUsageOwnershipGenerationAccessIsCollectorAndWorkspaceBound(t, false)
}

func TestUsageOwnershipPostgresGenerationAccessIsCollectorAndWorkspaceBound(t *testing.T) {
	runUsageOwnershipGenerationAccessIsCollectorAndWorkspaceBound(t, true)
}

func runUsageOwnershipGenerationAccessIsCollectorAndWorkspaceBound(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(uuid.NewString())))
	snapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	target := snapshot.Targets[0]
	generation, err := repo.BeginUsageOwnershipGeneration(ctx, ownershipTestCollector, pluginsdk.UsageOwnershipGenerationBeginRequestV1{
		RequestID: uuid.NewString(), WorkspaceID: "ws-1", TargetSnapshotID: snapshot.SnapshotID,
		TargetSnapshotUpperBound: snapshot.SnapshotUpperBound,
	})
	require.NoError(t, err)
	manifest := ownershipManifestPageForTest(generation.GenerationID, target)
	chunk := ownershipClaimChunkForTest(generation.GenerationID, target.OwnershipSourceHandle, target.SubjectBinding, 0, 0)
	manifestDigest, err := pluginsdk.ComputeUsageOwnershipManifestDigestV1([]pluginsdk.UsageOwnershipManifestPageV1{manifest})
	require.NoError(t, err)
	seal := pluginsdk.UsageOwnershipSealRequestV1{
		GenerationID: generation.GenerationID, ManifestPageCount: 1, SourceCount: 1, ManifestDigest: manifestDigest,
	}

	for _, operation := range []struct {
		name string
		run  func() error
	}{
		{"stage manifest for another collector", func() error {
			_, err := repo.StageUsageOwnershipManifestPage(ctx, "ownership-reader-two", manifest)
			return err
		}},
		{"stage claims for another collector", func() error {
			_, err := repo.StageUsageOwnershipClaimChunk(ctx, "ownership-reader-two", chunk)
			return err
		}},
		{"seal another collector's generation", func() error {
			_, err := repo.SealUsageOwnershipGeneration(ctx, "ownership-reader-two", seal)
			return err
		}},
	} {
		t.Run(operation.name, func(t *testing.T) {
			require.ErrorIs(t, operation.run(), ErrUsageNotVisible)
		})
	}
	receipt, err := repo.GetUsageOwnershipGenerationReceipt(ctx, "ownership-reader-two", generation.GenerationID)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusNotFoundV1, receipt.Status)
	abort, err := repo.AbortUsageOwnershipGeneration(ctx, "ownership-reader-two", generation.GenerationID)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusNotFoundV1, abort.Status)

	noWorkspaceAccess := usagehistory.WithWorkspaceAccess(t.Context(), nil)
	for _, operation := range []struct {
		name string
		run  func() error
	}{
		{"stage manifest after workspace access is revoked", func() error {
			_, err := repo.StageUsageOwnershipManifestPage(noWorkspaceAccess, ownershipTestCollector, manifest)
			return err
		}},
		{"stage claims after workspace access is revoked", func() error {
			_, err := repo.StageUsageOwnershipClaimChunk(noWorkspaceAccess, ownershipTestCollector, chunk)
			return err
		}},
		{"seal after workspace access is revoked", func() error {
			_, err := repo.SealUsageOwnershipGeneration(noWorkspaceAccess, ownershipTestCollector, seal)
			return err
		}},
	} {
		t.Run(operation.name, func(t *testing.T) {
			require.ErrorIs(t, operation.run(), ErrUsageNotVisible)
		})
	}
	receipt, err = repo.GetUsageOwnershipGenerationReceipt(noWorkspaceAccess, ownershipTestCollector, generation.GenerationID)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusNotFoundV1, receipt.Status)
	abort, err = repo.AbortUsageOwnershipGeneration(noWorkspaceAccess, ownershipTestCollector, generation.GenerationID)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusNotFoundV1, abort.Status)

	var stagedPages, stagedChunks int
	require.NoError(t, repo.db.Get(&stagedPages, repo.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_manifest_pages WHERE generation_id=?`), generation.GenerationID))
	require.NoError(t, repo.db.Get(&stagedChunks, repo.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_chunks WHERE generation_id=?`), generation.GenerationID))
	require.Zero(t, stagedPages)
	require.Zero(t, stagedChunks)
}

func TestUsageOwnershipPreserveUsesCollectorSpecificPredecessor(t *testing.T) {
	runUsageOwnershipPreserveUsesCollectorSpecificPredecessor(t, false)
}

func TestUsageOwnershipPostgresPreserveUsesCollectorSpecificPredecessor(t *testing.T) {
	runUsageOwnershipPreserveUsesCollectorSpecificPredecessor(t, true)
}

func runUsageOwnershipPreserveUsesCollectorSpecificPredecessor(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	transcript := uuid.NewString()
	require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(transcript)))
	key := bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1)
	publisher := requireOwnershipTestPublisher(t, repo)

	firstSnapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	firstTarget := ownershipTargetsByTranscript(t, firstSnapshot.Targets)[transcript]
	first := beginOwnershipTestGeneration(t, repo, ctx, firstSnapshot, uuid.NewString(), []ownershipTestSource{{
		target: firstTarget, rank: 0, fingerprint: "collector-a-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1,
		claims: ownershipTestClaims(t, key, []ownershipClaimInput{{key: "first", ordinal: 0, tokens: 10}}),
	}})
	sealOwnershipTestGeneration(t, repo, ctx, first)
	_, err := publisher.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, first.id)
	require.NoError(t, err)
	firstRevision := ownershipTestGenerationSourceRevision(t, repo, first.id, firstTarget.SubjectBinding)

	const secondCollector = "ownership-reader-two"
	secondSnapshot := ownershipTargetSnapshotForTest(t, repo, ctx, secondCollector)
	secondTarget := ownershipTargetsByTranscript(t, secondSnapshot.Targets)[transcript]
	second := beginOwnershipTestGenerationForCollector(t, repo, ctx, secondCollector, secondSnapshot, uuid.NewString(), []ownershipTestSource{{
		target: secondTarget, rank: 0, fingerprint: "collector-b-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1,
		claims: ownershipTestClaims(t, key, []ownershipClaimInput{{key: "second", ordinal: 0, tokens: 20}}),
	}})
	sealOwnershipTestGenerationForCollector(t, repo, ctx, secondCollector, second)
	_, err = publisher.PublishUsageOwnershipGeneration(ctx, secondCollector, second.id)
	require.NoError(t, err)

	preserveSnapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	preserveTarget := ownershipTargetsByTranscript(t, preserveSnapshot.Targets)[transcript]
	preserve := beginOwnershipTestGenerationForCollector(t, repo, ctx, ownershipTestCollector, preserveSnapshot, uuid.NewString(), []ownershipTestSource{{
		target: preserveTarget, rank: 0, fingerprint: "collector-a-v1", operation: pluginsdk.UsageOwnershipSourcePreserveV1,
		prior: firstRevision,
	}})
	sealOwnershipTestGenerationForCollector(t, repo, ctx, ownershipTestCollector, preserve)
	receipt, err := publisher.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, preserve.id)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, receipt.State)
}

func ownershipTestGenerationSourceRevision(t *testing.T, repo *Repository, generationID, binding string) int64 {
	t.Helper()
	var revision int64
	require.NoError(t, repo.db.Get(&revision, repo.db.Rebind(`SELECT source_revision FROM usage_ownership_manifests
		WHERE generation_id=? AND binding_id=? AND operation='replace'`), generationID, binding))
	return revision
}

func TestUsageOwnershipAggregateRepairPreservesTrustedIdentity(t *testing.T) {
	runUsageOwnershipAggregateRepairPreservesTrustedIdentity(t, false)
}

func TestUsageOwnershipPostgresAggregateRepairPreservesTrustedIdentity(t *testing.T) {
	runUsageOwnershipAggregateRepairPreservesTrustedIdentity(t, true)
}

func runUsageOwnershipAggregateRepairPreservesTrustedIdentity(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	transcript := uuid.NewString()
	require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(transcript)))
	snapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	target := ownershipTargetsByTranscript(t, snapshot.Targets)[transcript]
	claims := ownershipTestClaims(t, bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1), []ownershipClaimInput{{
		key: "aggregate-identity", ordinal: 0, tokens: 20, usd: 0.002,
	}})
	generation := beginOwnershipTestGeneration(t, repo, ctx, snapshot, uuid.NewString(), []ownershipTestSource{{
		target: target, rank: 0, fingerprint: "aggregate-identity-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1, claims: claims,
	}})
	sealOwnershipTestGeneration(t, repo, ctx, generation)
	_, err := requireOwnershipTestPublisher(t, repo).PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, generation.id)
	require.NoError(t, err)
	preparedOwnershipTestReport(t, repo, ctx, "model")

	scope := usageScopeID("ws-1", "org-a")
	var output struct {
		ItemID      string `db:"item_id"`
		SourceTable string `db:"source_table"`
	}
	require.NoError(t, repo.db.Get(&output, repo.db.Rebind(`SELECT o.item_id,i.source_table FROM usage_ownership_outputs o
		JOIN usage_observation_items i ON i.source=o.collector AND i.item_id=o.item_id
		WHERE o.scope_id=? AND o.collector=?`), scope, "plugin:"+ownershipTestCollector))
	var observationID string
	require.NoError(t, repo.db.Get(&observationID, repo.db.Rebind(`SELECT id FROM `+output.SourceTable+` WHERE item_id=?`), output.ItemID))
	tx, err := repo.db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = repo.repairUsageWorkRowTx(ctx, tx, selectionReference{ID: observationID, Table: output.SourceTable})
	require.NoError(t, err)
	require.NoError(t, tx.Commit())

	var workStatus string
	require.NoError(t, repo.db.Get(&workStatus, repo.db.Rebind(`SELECT work_status FROM `+output.SourceTable+` WHERE id=?`), observationID))
	require.Equal(t, usageIdentityProven, workStatus)
}
