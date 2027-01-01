package sqlite

import (
	"bytes"
	"context"
	"encoding/base64"
	"strconv"
	"testing"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/common/usagehistory"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

func TestUsageOwnershipSnapshotCompletenessIgnoresSupersededGrant(t *testing.T) {
	runUsageOwnershipSnapshotCompletenessIgnoresSupersededGrant(t, false)
}

func TestUsageOwnershipPostgresSnapshotCompletenessIgnoresSupersededGrant(t *testing.T) {
	runUsageOwnershipSnapshotCompletenessIgnoresSupersededGrant(t, true)
}

func runUsageOwnershipSnapshotCompletenessIgnoresSupersededGrant(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	const oldTranscript = "11111111-1111-4111-8111-111111111111"
	const newTranscript = "22222222-2222-4222-8222-222222222222"
	require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(oldTranscript)))
	firstSnapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	oldTarget := ownershipTargetsByTranscript(t, firstSnapshot.Targets)[oldTranscript]
	firstGeneration := beginOwnershipTestGeneration(t, repo, ctx, firstSnapshot, uuid.NewString(), []ownershipTestSource{{
		target: oldTarget, fingerprint: "snapshot-reader-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1,
		claims: snapshotMembershipClaims(t, "initial"),
	}})
	sealOwnershipTestGeneration(t, repo, ctx, firstGeneration)
	receipt, err := requireOwnershipTestPublisher(t, repo).PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, firstGeneration.id)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, receipt.State)

	require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(newTranscript)))
	require.NoError(t, repo.refreshUsageCollectionTargets(ctx, "ws-1", "task-1", "session-1"))
	firstPage := ownershipTargetSnapshotPageLimitForTest(t, repo, ctx, 1)
	require.Len(t, firstPage.Targets, 1)
	require.True(t, firstPage.HasMore)
	require.Equal(t, oldTarget.SubjectBinding, firstPage.Targets[0].SubjectBinding)
	staleID, staleUpper := firstPage.SnapshotID, firstPage.SnapshotUpperBound
	latestSnapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	latestTargets := ownershipTargetsByTranscript(t, latestSnapshot.Targets)
	prior := latestTargets[oldTranscript].PriorOwnershipSource
	require.NotNil(t, prior)
	secondGeneration := beginOwnershipTestGeneration(t, repo, ctx, latestSnapshot, uuid.NewString(), []ownershipTestSource{
		{target: latestTargets[oldTranscript], rank: prior.SourceOrderRank, fingerprint: prior.SourceFingerprint,
			operation: pluginsdk.UsageOwnershipSourceRetireV1, prior: prior.SourceRevision},
		{target: latestTargets[newTranscript], rank: 1, fingerprint: "snapshot-reader-v2",
			operation: pluginsdk.UsageOwnershipSourceReplaceV1, claims: snapshotMembershipClaims(t, "second")},
	})
	sealOwnershipTestGeneration(t, repo, ctx, secondGeneration)
	receipt, err = requireOwnershipTestPublisher(t, repo).PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, secondGeneration.id)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, receipt.State)

	extraPage, err := repo.ListUsageCollectionTargets(ctx, ownershipTestCollector, pluginsdk.UsageCollectionTargetQueryV1{
		WorkspaceID: "ws-1", SnapshotID: staleID, Cursor: firstPage.NextCursor, Limit: 1,
	})
	require.NoError(t, err)
	require.Len(t, extraPage.Targets, 1)
	require.Equal(t, staleUpper, extraPage.SnapshotUpperBound)
	current := extraPage.Targets[0]
	require.Equal(t, latestTargets[newTranscript].SubjectBinding, current.SubjectBinding)
	require.False(t, extraPage.HasMore)
	require.NotNil(t, current.PriorOwnershipSource)

	thirdGeneration := beginOwnershipTestGeneration(t, repo, ctx, extraPage, uuid.NewString(), []ownershipTestSource{{
		target: current, rank: 0, fingerprint: current.PriorOwnershipSource.SourceFingerprint,
		operation: pluginsdk.UsageOwnershipSourcePreserveV1, prior: current.PriorOwnershipSource.SourceRevision,
	}})
	sealOwnershipTestGeneration(t, repo, ctx, thirdGeneration)
	receipt, err = requireOwnershipTestPublisher(t, repo).PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, thirdGeneration.id)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, receipt.State,
		"an extra grant for the now-retired transcript does not block the complete current inventory")
}

func TestUsageOwnershipSnapshotCompletenessRejectsCandidateBehindCursor(t *testing.T) {
	runUsageOwnershipSnapshotCompletenessRejectsCandidateBehindCursor(t, false)
}

func TestUsageOwnershipPostgresSnapshotCompletenessRejectsCandidateBehindCursor(t *testing.T) {
	runUsageOwnershipSnapshotCompletenessRejectsCandidateBehindCursor(t, true)
}

func runUsageOwnershipSnapshotCompletenessRejectsCandidateBehindCursor(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	const oldTranscript = "33333333-3333-4333-8333-333333333333"
	const newTranscript = "44444444-4444-4444-8444-444444444444"
	require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(oldTranscript)))
	oldSnapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	oldTarget := ownershipTargetsByTranscript(t, oldSnapshot.Targets)[oldTranscript]
	require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(newTranscript)))
	require.NoError(t, repo.refreshUsageCollectionTargets(ctx, "ws-1", "task-1", "session-1"))
	snapshot := ownershipTargetSnapshotPageLimitForTest(t, repo, ctx, 1)
	require.Len(t, snapshot.Targets, 1)
	require.False(t, snapshot.HasMore, "only the newest transcript is initially a candidate")

	source, err := collectorSource(ownershipTestCollector)
	require.NoError(t, err)
	seedUsageOwnershipPriorSource(t, repo, ctx, usageScopeID("ws-1", "org-a"), source, oldSnapshot, oldTarget,
		0, "newly-current-reader", "reader-v1", 1)

	sequence := int64(0)
	require.NoError(t, repo.db.GetContext(ctx, &sequence, repo.db.Rebind(`SELECT sequence FROM usage_collection_bindings WHERE binding_id=?`), snapshot.Targets[0].SubjectBinding))
	cursor := base64.RawURLEncoding.EncodeToString([]byte(snapshot.SnapshotID + ":" + strconv.FormatInt(sequence, 10)))
	behind, err := repo.ListUsageCollectionTargets(ctx, ownershipTestCollector, pluginsdk.UsageCollectionTargetQueryV1{
		WorkspaceID: "ws-1", SnapshotID: snapshot.SnapshotID, Cursor: cursor, Limit: 1,
	})
	require.NoError(t, err)
	require.Empty(t, behind.Targets)

	started, err := repo.BeginUsageOwnershipGeneration(ctx, ownershipTestCollector, pluginsdk.UsageOwnershipGenerationBeginRequestV1{
		RequestID: uuid.NewString(), WorkspaceID: "ws-1", TargetSnapshotID: snapshot.SnapshotID, TargetSnapshotUpperBound: snapshot.SnapshotUpperBound,
	})
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusIncompleteV1, started.Status,
		"the current candidate set contains a newly required binding that the snapshot never granted")
}

func TestUsageOwnershipSnapshotCompletenessRejectsUnreadPage(t *testing.T) {
	runUsageOwnershipSnapshotCompletenessRejectsUnreadPage(t, false)
}

func TestUsageOwnershipPostgresSnapshotCompletenessRejectsUnreadPage(t *testing.T) {
	runUsageOwnershipSnapshotCompletenessRejectsUnreadPage(t, true)
}

func runUsageOwnershipSnapshotCompletenessRejectsUnreadPage(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	createCurrentTargetSession(t, tasks, "other-task", "other-session", "other-transcript")
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	page := ownershipTargetSnapshotPageLimitForTest(t, repo, ctx, 1)
	require.Len(t, page.Targets, 1)
	require.True(t, page.HasMore)
	started, err := repo.BeginUsageOwnershipGeneration(ctx, ownershipTestCollector, pluginsdk.UsageOwnershipGenerationBeginRequestV1{
		RequestID: uuid.NewString(), WorkspaceID: "ws-1", TargetSnapshotID: page.SnapshotID, TargetSnapshotUpperBound: page.SnapshotUpperBound,
	})
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusIncompleteV1, started.Status,
		"Begin rejects a candidate snapshot while another page remains unread")
}

func snapshotMembershipClaims(t *testing.T, key string) []pluginsdk.UsageOwnershipClaimV1 {
	t.Helper()
	return ownershipTestClaims(t, bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1), []ownershipClaimInput{{
		key: key, ordinal: 0, tokens: 10, usd: 0.001,
	}})
}

func ownershipTargetSnapshotPageLimitForTest(t *testing.T, repo *Repository, ctx context.Context, limit int32) pluginsdk.UsageCollectionTargetPageV1 {
	t.Helper()
	query := pluginsdk.UsageCollectionTargetQueryV1{WorkspaceID: "ws-1", Limit: limit}
	for range 8 {
		page, err := repo.ListUsageCollectionTargets(ctx, ownershipTestCollector, query)
		require.NoError(t, err)
		if !page.Preparing {
			return page
		}
		require.Empty(t, page.SnapshotID)
		require.Empty(t, page.Targets)
	}
	t.Fatal("target snapshot was not prepared within bounded passes")
	return pluginsdk.UsageCollectionTargetPageV1{}
}
