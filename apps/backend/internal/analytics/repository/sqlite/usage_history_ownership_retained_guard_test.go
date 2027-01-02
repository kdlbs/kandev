package sqlite

import (
	"bytes"
	"testing"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/common/usagehistory"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

func TestUsageOwnershipRetainedTranscriptHonorsCurrentSourceGuard(t *testing.T) {
	runUsageOwnershipRetainedTranscriptHonorsCurrentSourceGuard(t, false)
}

func TestUsageOwnershipPostgresRetainedTranscriptHonorsCurrentSourceGuard(t *testing.T) {
	runUsageOwnershipRetainedTranscriptHonorsCurrentSourceGuard(t, true)
}

// A transcript can turn out to be shared with another organization after the
// session has moved on, when the earlier binding still records it as eligible.
func runUsageOwnershipRetainedTranscriptHonorsCurrentSourceGuard(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	const oldTranscript = "77777777-7777-4777-8777-777777777777"
	const newTranscript = "88888888-8888-4888-8888-888888888888"
	require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(oldTranscript)))
	snapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	old := ownershipTargetsByTranscript(t, snapshot.Targets)[oldTranscript]
	claims := ownershipTestClaims(t, bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1), []ownershipClaimInput{{
		key: "shared-old-source", ordinal: 0, tokens: 10, usd: 0.001,
	}})
	first := beginOwnershipTestGeneration(t, repo, ctx, snapshot, uuid.NewString(), []ownershipTestSource{{
		target: old, fingerprint: "shared-old-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1, claims: claims,
	}})
	sealOwnershipTestGeneration(t, repo, ctx, first)
	receipt, err := repo.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, first.id)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, receipt.State)
	require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(newTranscript)))
	require.NoError(t, repo.refreshUsageCollectionTargets(ctx, "ws-1", "task-1", "session-1"))

	// A snapshot taken while the transcript was still private to this scope.
	before := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	stale := ownershipTargetsByTranscript(t, before.Targets)[oldTranscript]
	require.NotNil(t, stale.PriorOwnershipSource)

	require.NoError(t, tasks.CreateWorkspace(ctx, &taskmodels.Workspace{ID: "ws-2", Name: "Other", OrgID: "org-b"}))
	createCurrentTargetSessionInWorkspace(t, tasks, "ws-2", "other-task", "other-session", oldTranscript)

	replacement := ownershipTestManifestPages(t, "", []ownershipTestSource{{
		target: stale, rank: 0, fingerprint: "shared-old-v2", operation: pluginsdk.UsageOwnershipSourceReplaceV1,
		prior: stale.PriorOwnershipSource.SourceRevision,
	}}, 1)
	started, err := repo.BeginUsageOwnershipGeneration(ctx, ownershipTestCollector, pluginsdk.UsageOwnershipGenerationBeginRequestV1{
		RequestID: uuid.NewString(), WorkspaceID: "ws-1", TargetSnapshotID: before.SnapshotID, TargetSnapshotUpperBound: before.SnapshotUpperBound,
	})
	require.NoError(t, err)
	replacement[0].GenerationID = started.GenerationID
	staged, err := repo.StageUsageOwnershipManifestPage(ctx, ownershipTestCollector, replacement[0])
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusAuthorizationChangedV1, staged.Status,
		"an already granted binding cannot replace a transcript that became shared")

	after := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	require.Len(t, after.Targets, 2, "the earlier source still counts toward the inventory")
	var hidden, current pluginsdk.UsageCollectionTargetV1
	for _, target := range after.Targets {
		require.NotEqual(t, oldTranscript, valueOrEmpty(target.ExternalSessionID))
		if target.SubjectBinding == stale.SubjectBinding {
			hidden = target
		} else {
			current = target
		}
	}
	require.Equal(t, usageSourceMixed, hidden.SourceScopeStatus)
	require.NotNil(t, hidden.PriorOwnershipSource, "saved accounting stays preservable")

	generation := beginOwnershipTestGeneration(t, repo, ctx, after, uuid.NewString(), []ownershipTestSource{
		{target: hidden, rank: hidden.PriorOwnershipSource.SourceOrderRank,
			fingerprint: hidden.PriorOwnershipSource.SourceFingerprint, operation: pluginsdk.UsageOwnershipSourcePreserveV1,
			prior: hidden.PriorOwnershipSource.SourceRevision},
		{target: current, rank: 1, fingerprint: "shared-new-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1,
			claims: ownershipTestClaims(t, bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1), []ownershipClaimInput{{
				key: "shared-new-source", ordinal: 0, tokens: 20, usd: 0.002,
			}})},
	})
	sealOwnershipTestGeneration(t, repo, ctx, generation)
	receipt, err = repo.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, generation.id)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, receipt.State)
}
