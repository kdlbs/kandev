package sqlite

import (
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/common/usagehistory"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

func TestUsageOwnershipPublicationCommitsScaledGeneration(t *testing.T) {
	repo, tasks := currentTargetDatabaseFixture(t, false)
	require.NoError(t, tasks.UpdateSessionMetadata(t.Context(), "session-1", transcriptMetadata(uuid.NewString())))
	for index := 2; index <= 8; index++ {
		createCurrentTargetSession(t, tasks, fmt.Sprintf("scale-task-%02d", index), fmt.Sprintf("scale-session-%02d", index), uuid.NewString())
	}
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	snapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	eligible := ownershipTargetsByTranscript(t, snapshot.Targets)
	targets := make([]pluginsdk.UsageCollectionTargetV1, 0, len(eligible))
	for _, target := range eligible {
		targets = append(targets, target)
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i].SubjectBinding < targets[j].SubjectBinding })
	if len(targets) != 8 {
		t.Fatalf("expected eight eligible ownership targets, got %d", len(targets))
	}

	started, err := repo.BeginUsageOwnershipGeneration(ctx, ownershipTestCollector, pluginsdk.UsageOwnershipGenerationBeginRequestV1{
		RequestID: uuid.NewString(), WorkspaceID: "ws-1", TargetSnapshotID: snapshot.SnapshotID,
		TargetSnapshotUpperBound: snapshot.SnapshotUpperBound,
	})
	require.NoError(t, err)
	counts := []int{1, 1, 1, 1, 1, 200, 200, 1320}
	sources := make([]ownershipTestSource, len(targets))
	for index, target := range targets {
		inputs := make([]ownershipClaimInput, counts[index])
		for ordinal := range inputs {
			inputs[ordinal] = ownershipClaimInput{
				key: fmt.Sprintf("scale-%02d-%04d", index, ordinal), ordinal: uint64(ordinal), tokens: 1,
				day: "2026-01-02", timezone: "UTC",
			}
		}
		sources[index] = ownershipTestSource{
			target: target, rank: uint64(index), fingerprint: fmt.Sprintf("scale-fingerprint-%02d", index),
			operation: pluginsdk.UsageOwnershipSourceReplaceV1,
			claims:    ownershipTestClaims(t, started.NamespaceKey, inputs),
		}
	}
	pages := ownershipTestManifestPages(t, started.GenerationID, sources, 1)
	for index, source := range sources {
		pages[0].Sources[index].ExpectedChunkCount = uint32((len(source.claims) + int(pluginsdk.UsageOwnershipMaxClaimsPerChunkV1) - 1) / int(pluginsdk.UsageOwnershipMaxClaimsPerChunkV1))
	}
	manifestResult, err := repo.StageUsageOwnershipManifestPage(ctx, ownershipTestCollector, pages[0])
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusAcceptedV1, manifestResult.Status)

	chunkCount := 0
	for _, source := range sources {
		for start, index := 0, uint32(0); start < len(source.claims); index++ {
			end := min(start+int(pluginsdk.UsageOwnershipMaxClaimsPerChunkV1), len(source.claims))
			chunk := pluginsdk.UsageOwnershipClaimChunkV1{
				GenerationID: started.GenerationID, SourceHandle: source.target.OwnershipSourceHandle,
				SubjectBinding: source.target.SubjectBinding, ChunkIndex: index, Claims: source.claims[start:end],
			}
			result, stageErr := repo.StageUsageOwnershipClaimChunk(ctx, ownershipTestCollector, chunk)
			require.NoError(t, stageErr)
			require.Equal(t, pluginsdk.UsageOwnershipStatusAcceptedV1, result.Status)
			chunkCount++
			start = end
		}
	}
	require.Equal(t, 14, chunkCount)

	digest, err := pluginsdk.ComputeUsageOwnershipManifestDigestV1(pages)
	require.NoError(t, err)
	request := pluginsdk.UsageOwnershipSealRequestV1{
		GenerationID: started.GenerationID, ManifestPageCount: 1,
		SourceCount: 8, ManifestDigest: digest,
	}
	sealed, err := repo.SealUsageOwnershipGeneration(ctx, ownershipTestCollector, request)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusSealedV1, sealed.Status)
	require.NotNil(t, sealed.Receipt)
	begin := time.Now()
	result, err := requireOwnershipTestPublisher(t, repo).PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, request.GenerationID)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, result.State)
	require.NotNil(t, result.PublishedScopeGeneration)
	require.EqualValues(t, 1, *result.PublishedScopeGeneration)
	firstPublicationElapsed := time.Since(begin)

	var outputCount, claimCount, itemCount int64
	require.NoError(t, repo.db.GetContext(ctx, &outputCount, repo.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_outputs WHERE scope_id=? AND collector=?`), usageScopeID("ws-1", "org-a"), "plugin:"+ownershipTestCollector))
	require.NoError(t, repo.db.GetContext(ctx, &claimCount, repo.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_claims WHERE generation_id=?`), started.GenerationID))
	require.NoError(t, repo.db.GetContext(ctx, &itemCount, repo.db.Rebind(`SELECT COUNT(*) FROM usage_observation_items WHERE scope_id=? AND source=? AND retired=0`), usageScopeID("ws-1", "org-a"), "plugin:"+ownershipTestCollector))
	require.EqualValues(t, 1725, claimCount)
	require.EqualValues(t, 8, outputCount)
	require.EqualValues(t, 8, itemCount)
	assertOwnershipReportTotals(t, preparedOwnershipTestReport(t, repo, ctx, "model"), 1725, 0)

	secondSnapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	secondTargets := ownershipTargetsByTranscript(t, secondSnapshot.Targets)
	unchangedSources := make([]ownershipTestSource, 0, len(targets))
	for index := range targets {
		target := secondTargets[*targets[index].ExternalSessionID]
		unchangedSources = append(unchangedSources, ownershipTestSource{
			target: target, rank: uint64(index), fingerprint: fmt.Sprintf("scale-fingerprint-%02d", index),
			operation: pluginsdk.UsageOwnershipSourcePreserveV1,
			prior:     ownershipTestSourceRevision(t, repo, target.SubjectBinding),
		})
	}
	second := beginOwnershipTestGeneration(t, repo, ctx, secondSnapshot, uuid.NewString(), unchangedSources)
	sealOwnershipTestGeneration(t, repo, ctx, second)
	_, err = requireOwnershipTestPublisher(t, repo).PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, second.id)
	require.NoError(t, err)
	var rewrittenOutputCount int64
	require.NoError(t, repo.db.GetContext(ctx, &rewrittenOutputCount, repo.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_outputs WHERE scope_id=? AND collector=? AND generation_id<>?`),
		usageScopeID("ws-1", "org-a"), "plugin:"+ownershipTestCollector, started.GenerationID))
	require.Zero(t, rewrittenOutputCount, "unchanged aggregates keep their existing output rows")
	t.Logf("scaled publication committed: sources=8 claims=1725 aggregates=8 chunks=%d first_publish=%s", chunkCount, firstPublicationElapsed.Round(time.Millisecond))
}
