package sqlite

import (
	"bytes"
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/common/usagehistory"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

func TestUsageDeltaGeneration(t *testing.T) {
	runUsageDeltaGeneration(t, false)
}

func TestUsageDeltaGenerationPostgres(t *testing.T) {
	runUsageDeltaGeneration(t, true)
}

func runUsageDeltaGeneration(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	const firstTranscript = "11111111-1111-4111-8111-111111111111"
	const secondTranscript = "22222222-2222-4222-8222-222222222222"
	require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(firstTranscript)))
	createCurrentTargetSession(t, tasks, "task-2", "session-2", secondTranscript)
	snapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	targets := ownershipTargetsByTranscript(t, snapshot.Targets)
	first, second := targets[firstTranscript], targets[secondTranscript]
	require.NotEmpty(t, first.SubjectBinding)
	require.NotEmpty(t, second.SubjectBinding)

	namespaceKey := bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1)
	firstClaims := ownershipTestClaims(t, namespaceKey, []ownershipClaimInput{
		{key: "shared", ordinal: 0, tokens: 10, usd: 0.001},
	})
	secondClaims := ownershipTestClaims(t, namespaceKey, []ownershipClaimInput{
		{key: "second", ordinal: 0, tokens: 5, usd: 0.002},
	})
	full := beginOwnershipTestGeneration(t, repo, ctx, snapshot, uuid.NewString(), []ownershipTestSource{
		{target: first, rank: 0, fingerprint: "first-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1, claims: firstClaims},
		{target: second, rank: 1, fingerprint: "second-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1, claims: secondClaims},
	})
	sealOwnershipTestGeneration(t, repo, ctx, full)
	publisher := requireOwnershipTestPublisher(t, repo)
	requireOwnershipStagedCounts(t, repo, full.id, 2, 2)
	receipt, err := publisher.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, full.id)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, receipt.State)
	requireOwnershipReportTokenTotal(t, repo, ctx, 15)

	scope, source := usageScopeID("ws-1", "org-a"), "plugin:"+ownershipTestCollector
	var secondOutputGeneration string
	var secondRevision int64
	require.NoError(t, repo.db.Get(&secondOutputGeneration, repo.db.Rebind(`SELECT generation_id FROM usage_ownership_outputs WHERE scope_id=? AND collector=? AND binding_id=?`), scope, source, second.SubjectBinding))
	require.NoError(t, repo.db.Get(&secondRevision, repo.db.Rebind(`SELECT source_revision FROM usage_ownership_outputs WHERE scope_id=? AND collector=? AND binding_id=?`), scope, source, second.SubjectBinding))

	// Delta names only the changed source; the unchanged source is carried
	// forward from the effective previous generation.
	firstRevision := ownershipTestSourceRevision(t, repo, first.SubjectBinding)
	changedClaims := ownershipTestClaims(t, namespaceKey, []ownershipClaimInput{
		{key: "shared", ordinal: 0, tokens: 20, usd: 0.003},
	})
	delta := beginDeltaOwnershipTestGeneration(t, repo, ctx, ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector), []ownershipTestSource{
		{target: first, rank: 0, fingerprint: "first-v2", operation: pluginsdk.UsageOwnershipSourceReplaceV1, prior: firstRevision, claims: changedClaims},
	})
	sealOwnershipTestGeneration(t, repo, ctx, delta)
	deltaReceipt, err := publisher.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, delta.id)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, deltaReceipt.State)
	requireOwnershipStagedCounts(t, repo, delta.id, 1, 1)
	requireOwnershipReportTokenTotal(t, repo, ctx, 25)
	var changedOutputGeneration, unchangedOutputGeneration string
	require.NoError(t, repo.db.Get(&changedOutputGeneration, repo.db.Rebind(`SELECT generation_id FROM usage_ownership_outputs WHERE scope_id=? AND collector=? AND binding_id=?`), scope, source, first.SubjectBinding))
	require.NoError(t, repo.db.Get(&unchangedOutputGeneration, repo.db.Rebind(`SELECT generation_id FROM usage_ownership_outputs WHERE scope_id=? AND collector=? AND binding_id=?`), scope, source, second.SubjectBinding))
	require.Equal(t, delta.id, changedOutputGeneration)
	require.Equal(t, secondOutputGeneration, unchangedOutputGeneration, "unchanged aggregate is not rewritten")
	var unchangedRevision int64
	require.NoError(t, repo.db.Get(&unchangedRevision, repo.db.Rebind(`SELECT source_revision FROM usage_ownership_outputs WHERE scope_id=? AND collector=? AND binding_id=?`), scope, source, second.SubjectBinding))
	require.Equal(t, secondRevision, unchangedRevision)

	// A full generation after a delta still sees the carried-forward source.
	firstRevision = ownershipTestSourceRevision(t, repo, first.SubjectBinding)
	secondRevision = ownershipTestSourceRevision(t, repo, second.SubjectBinding)
	nextFull := beginOwnershipTestGeneration(t, repo, ctx, ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector), uuid.NewString(), []ownershipTestSource{
		{target: first, rank: 0, fingerprint: "first-v2", operation: pluginsdk.UsageOwnershipSourcePreserveV1, prior: firstRevision},
		{target: second, rank: 1, fingerprint: "second-v1", operation: pluginsdk.UsageOwnershipSourcePreserveV1, prior: secondRevision},
	})
	sealOwnershipTestGeneration(t, repo, ctx, nextFull)
	_, err = publisher.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, nextFull.id)
	require.NoError(t, err)
	requireOwnershipReportTokenTotal(t, repo, ctx, 25)

	// A changed existing source cannot change its rank, and a new source must
	// append after every existing rank.
	badRank := ownershipTestSourceRevision(t, repo, first.SubjectBinding)
	invalid := beginDeltaOwnershipTestGeneration(t, repo, ctx, ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector), []ownershipTestSource{
		{target: first, rank: 2, fingerprint: "first-v3", operation: pluginsdk.UsageOwnershipSourceReplaceV1, prior: badRank, claims: ownershipTestClaims(t, namespaceKey, []ownershipClaimInput{{key: "bad-rank", ordinal: 0, tokens: 1, usd: 0.0001}})},
	})
	sealed, err := repo.SealUsageOwnershipGeneration(ctx, ownershipTestCollector, invalid.seal)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusConflictV1, sealed.Status)

	// A delta naming a stale prior revision conflicts before publication.
	stalePages := ownershipTestManifestPages(t, "", []ownershipTestSource{{
		target: first, rank: 0, fingerprint: "first-stale", operation: pluginsdk.UsageOwnershipSourceReplaceV1,
		prior:  ownershipTestSourceRevision(t, repo, first.SubjectBinding) - 1,
		claims: ownershipTestClaims(t, namespaceKey, []ownershipClaimInput{{key: "stale", ordinal: 0, tokens: 1, usd: 0.0001}}),
	}}, 1)
	staleStarted, err := repo.BeginUsageOwnershipGeneration(ctx, ownershipTestCollector, pluginsdk.UsageOwnershipGenerationBeginRequestV1{
		RequestID: uuid.NewString(), WorkspaceID: "ws-1", TargetSnapshotID: snapshot.SnapshotID,
		TargetSnapshotUpperBound: snapshot.SnapshotUpperBound, DeltaGeneration: true,
	})
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusAcceptedV1, staleStarted.Status)
	stalePages[0].GenerationID = staleStarted.GenerationID
	stalePage, err := repo.StageUsageOwnershipManifestPage(ctx, ownershipTestCollector, stalePages[0])
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusConflictV1, stalePage.Status)
	_, _ = repo.AbortUsageOwnershipGeneration(ctx, ownershipTestCollector, staleStarted.GenerationID)

	// New source is appended after existing ranks.
	thirdTranscript := uuid.NewString()
	createCurrentTargetSession(t, tasks, "task-3", "session-3", thirdTranscript)
	nextSnapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	third := ownershipTargetsByTranscript(t, nextSnapshot.Targets)[thirdTranscript]
	newClaims := ownershipTestClaims(t, namespaceKey, []ownershipClaimInput{{key: "third", ordinal: 0, tokens: 7, usd: 0.004}})
	appended := beginDeltaOwnershipTestGeneration(t, repo, ctx, nextSnapshot, []ownershipTestSource{
		{target: third, rank: 2, fingerprint: "third-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1, claims: newClaims},
	})
	sealOwnershipTestGeneration(t, repo, ctx, appended)
	requireOwnershipStagedCounts(t, repo, appended.id, 1, 1)
	_, err = publisher.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, appended.id)
	require.NoError(t, err)
	requireOwnershipReportTokenTotal(t, repo, ctx, 32)
	var thirdOutputGeneration string
	require.NoError(t, repo.db.Get(&thirdOutputGeneration, repo.db.Rebind(`SELECT generation_id FROM usage_ownership_outputs WHERE scope_id=? AND collector=? AND binding_id=?`),
		scope, source, third.SubjectBinding))

	// Give the lower-ranked source a claim with the key currently owned by the
	// higher-ranked source. A full generation keeps the higher-ranked winner.
	firstRevision = ownershipTestSourceRevision(t, repo, first.SubjectBinding)
	secondRevision = ownershipTestSourceRevision(t, repo, second.SubjectBinding)
	thirdRevision := ownershipTestSourceRevision(t, repo, third.SubjectBinding)
	sharedForSecond := ownershipTestClaims(t, namespaceKey, []ownershipClaimInput{
		{key: "shared", ordinal: 0, tokens: 8, usd: 0.0008},
		{key: "second", ordinal: 1, tokens: 5, usd: 0.002},
	})
	sharedFull := beginOwnershipTestGeneration(t, repo, ctx, ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector), uuid.NewString(), []ownershipTestSource{
		{target: first, rank: 0, fingerprint: "first-v2", operation: pluginsdk.UsageOwnershipSourcePreserveV1, prior: firstRevision},
		{target: second, rank: 1, fingerprint: "second-v2", operation: pluginsdk.UsageOwnershipSourceReplaceV1, prior: secondRevision, claims: sharedForSecond},
		{target: third, rank: 2, fingerprint: "third-v1", operation: pluginsdk.UsageOwnershipSourcePreserveV1, prior: thirdRevision},
	})
	sealOwnershipTestGeneration(t, repo, ctx, sharedFull)
	_, err = publisher.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, sharedFull.id)
	require.NoError(t, err)
	requireOwnershipReportTokenTotal(t, repo, ctx, 32)
	var secondBeforeReveal string
	require.NoError(t, repo.db.Get(&secondBeforeReveal, repo.db.Rebind(`SELECT generation_id FROM usage_ownership_outputs WHERE scope_id=? AND collector=? AND binding_id=?`), scope, source, second.SubjectBinding))

	// Removing the winning shared key in a delta reveals the preserved lower-ranked
	// source's claim, matching the full-generation result.
	firstRevision = ownershipTestSourceRevision(t, repo, first.SubjectBinding)
	revealedClaims := ownershipTestClaims(t, namespaceKey, []ownershipClaimInput{
		{key: "other", ordinal: 0, tokens: 4, usd: 0.0004},
	})
	revealed := beginDeltaOwnershipTestGeneration(t, repo, ctx, ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector), []ownershipTestSource{
		{target: first, rank: 0, fingerprint: "first-v3", operation: pluginsdk.UsageOwnershipSourceReplaceV1, prior: firstRevision, claims: revealedClaims},
	})
	sealOwnershipTestGeneration(t, repo, ctx, revealed)
	requireOwnershipStagedCounts(t, repo, revealed.id, 1, 1)
	_, err = publisher.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, revealed.id)
	require.NoError(t, err)
	requireOwnershipReportTokenTotal(t, repo, ctx, 24)
	var secondOutputCount int
	require.NoError(t, repo.db.Get(&secondOutputCount, repo.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_outputs WHERE scope_id=? AND collector=? AND binding_id=?`), scope, source, second.SubjectBinding))
	require.Equal(t, 1, secondOutputCount)
	var secondAfterReveal string
	require.NoError(t, repo.db.Get(&secondAfterReveal, repo.db.Rebind(`SELECT generation_id FROM usage_ownership_outputs WHERE scope_id=? AND collector=? AND binding_id=?`), scope, source, second.SubjectBinding))
	require.NotEqual(t, secondBeforeReveal, secondAfterReveal, "the newly winning lower-ranked aggregate is republished by the delta")
	require.Equal(t, revealed.id, secondAfterReveal)
	var thirdAfter string
	require.NoError(t, repo.db.Get(&thirdAfter, repo.db.Rebind(`SELECT generation_id FROM usage_ownership_outputs WHERE scope_id=? AND collector=? AND binding_id=?`), scope, source, third.SubjectBinding))
	require.Equal(t, thirdOutputGeneration, thirdAfter, "an unaffected aggregate is not rewritten")

	// A following full generation preserving every source publishes the same totals.
	firstRevision = ownershipTestSourceRevision(t, repo, first.SubjectBinding)
	secondRevision = ownershipTestSourceRevision(t, repo, second.SubjectBinding)
	thirdRevision = ownershipTestSourceRevision(t, repo, third.SubjectBinding)
	sameFull := beginOwnershipTestGeneration(t, repo, ctx, ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector), uuid.NewString(), []ownershipTestSource{
		{target: first, rank: 0, fingerprint: "first-v3", operation: pluginsdk.UsageOwnershipSourcePreserveV1, prior: firstRevision},
		{target: second, rank: 1, fingerprint: "second-v2", operation: pluginsdk.UsageOwnershipSourcePreserveV1, prior: secondRevision},
		{target: third, rank: 2, fingerprint: "third-v1", operation: pluginsdk.UsageOwnershipSourcePreserveV1, prior: thirdRevision},
	})
	sealOwnershipTestGeneration(t, repo, ctx, sameFull)
	_, err = publisher.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, sameFull.id)
	require.NoError(t, err)
	requireOwnershipReportTokenTotal(t, repo, ctx, 24)
	var thirdFinal string
	require.NoError(t, repo.db.Get(&thirdFinal, repo.db.Rebind(`SELECT generation_id FROM usage_ownership_outputs WHERE scope_id=? AND collector=? AND binding_id=?`), scope, source, third.SubjectBinding))
	require.Equal(t, thirdOutputGeneration, thirdFinal)
}

func beginDeltaOwnershipTestGeneration(t *testing.T, repo *Repository, ctx context.Context, snapshot pluginsdk.UsageCollectionTargetPageV1, sources []ownershipTestSource) ownershipTestGeneration {
	t.Helper()
	pages := ownershipTestManifestPages(t, "", sources, 1)
	started, err := repo.BeginUsageOwnershipGeneration(ctx, ownershipTestCollector, pluginsdk.UsageOwnershipGenerationBeginRequestV1{
		RequestID: uuid.NewString(), WorkspaceID: "ws-1", TargetSnapshotID: snapshot.SnapshotID,
		TargetSnapshotUpperBound: snapshot.SnapshotUpperBound, DeltaGeneration: true,
	})
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusAcceptedV1, started.Status)
	for index := range pages {
		pages[index].GenerationID = started.GenerationID
		result, err := repo.StageUsageOwnershipManifestPage(ctx, ownershipTestCollector, pages[index])
		require.NoError(t, err)
		require.Equal(t, pluginsdk.UsageOwnershipStatusAcceptedV1, result.Status, fmt.Sprintf("page %d", index))
	}
	for _, source := range sources {
		if len(source.claims) == 0 {
			continue
		}
		result, err := stageOwnershipTestClaims(ctx, repo, started.GenerationID, source.target, source.claims)
		require.NoError(t, err)
		require.Equal(t, pluginsdk.UsageOwnershipStatusAcceptedV1, result.Status)
	}
	digest, err := pluginsdk.ComputeUsageOwnershipManifestDigestV1(pages)
	require.NoError(t, err)
	return ownershipTestGeneration{id: started.GenerationID, pages: pages, seal: pluginsdk.UsageOwnershipSealRequestV1{
		GenerationID: started.GenerationID, ManifestPageCount: uint32(len(pages)),
		SourceCount: pluginsdk.CountUsageOwnershipSourceHandlesV1(pages), ManifestDigest: digest,
	}, sources: sources}
}

func requireOwnershipStagedCounts(t *testing.T, repo *Repository, generationID string, wantSources, wantClaims int64) {
	t.Helper()
	var sources, claims int64
	require.NoError(t, repo.db.Get(&sources, repo.db.Rebind(`SELECT source_count FROM usage_ownership_generations WHERE generation_id=?`), generationID))
	require.NoError(t, repo.db.Get(&claims, repo.db.Rebind(`SELECT claim_count FROM usage_ownership_generations WHERE generation_id=?`), generationID))
	require.Equal(t, wantSources, sources, "staged source count follows the generation manifest")
	require.Equal(t, wantClaims, claims, "processed claim count follows changed sources")
}

func requireOwnershipReportTokenTotal(t *testing.T, repo *Repository, ctx context.Context, want int64) {
	t.Helper()
	report := preparedOwnershipTestReport(t, repo, ctx, "model")
	require.NotNil(t, report.Totals.TotalTokens)
	require.EqualValues(t, want, *report.Totals.TotalTokens)
}
