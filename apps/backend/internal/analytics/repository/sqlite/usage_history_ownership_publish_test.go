package sqlite

import (
	"bytes"
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/analytics/models"
	"github.com/kandev/kandev/internal/common/usagehistory"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

const ownershipTestCollector = "ownership-reader"
const ownershipReaderSemantics = "tokscale-4.23.0"

type ownershipTestSource struct {
	target        pluginsdk.UsageCollectionTargetV1
	rank          uint64
	fingerprint   string
	operation     string
	prior         int64
	dailyCoverage []pluginsdk.UsageOwnershipDayRangeV1
	claims        []pluginsdk.UsageOwnershipClaimV1
}

type ownershipTestGeneration struct {
	id      string
	pages   []pluginsdk.UsageOwnershipManifestPageV1
	seal    pluginsdk.UsageOwnershipSealRequestV1
	sources []ownershipTestSource
}

type ownershipTestPublisher interface {
	PublishUsageOwnershipGeneration(context.Context, string, string) (pluginsdk.UsageOwnershipGenerationReceiptV1, error)
}

// @covers AC-COSTS-USAGE-HISTORY-004.7 AC-COSTS-USAGE-HISTORY-004.8 AC-COSTS-USAGE-HISTORY-004.9
func TestUsageOwnershipPublicationMovesClaimsAndRetainsCompleteHistory(t *testing.T) {
	runUsageOwnershipPublicationMovesClaimsAndRetainsCompleteHistory(t, false)
}

func TestUsageOwnershipPostgresPublicationMovesClaimsAndRetainsCompleteHistory(t *testing.T) {
	runUsageOwnershipPublicationMovesClaimsAndRetainsCompleteHistory(t, true)
}

func TestUsageOwnershipPublicationRejectsStaleGrant(t *testing.T) {
	runUsageOwnershipPublicationRejectsStaleGrant(t, false)
}

func TestUsageOwnershipPostgresPublicationRejectsStaleGrant(t *testing.T) {
	runUsageOwnershipPublicationRejectsStaleGrant(t, true)
}

func TestUsageOwnershipPublicationRejectsErasureFence(t *testing.T) {
	runUsageOwnershipPublicationRejectsErasureFence(t, false)
}

func TestUsageOwnershipPostgresPublicationRejectsErasureFence(t *testing.T) {
	runUsageOwnershipPublicationRejectsErasureFence(t, true)
}

func runUsageOwnershipPublicationRejectsErasureFence(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	const transcript = "88888888-8888-4888-8888-888888888888"
	require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(transcript)))
	snapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	targets := ownershipTargetsByTranscript(t, snapshot.Targets)
	claims := ownershipTestClaims(t, bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1), []ownershipClaimInput{
		{key: "erasure-fence", ordinal: 0, tokens: 40, usd: 0.004},
	})
	generation := beginOwnershipTestGeneration(t, repo, ctx, snapshot, uuid.NewString(), []ownershipTestSource{
		{target: targets[transcript], rank: 0, fingerprint: "erasure-fence-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1, claims: claims},
	})
	sealOwnershipTestGeneration(t, repo, ctx, generation)
	require.NoError(t, repo.BeginOrganizationUsageErasure(ctx, "org-a"))
	_, err := requireOwnershipTestPublisher(t, repo).PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, generation.id)
	require.ErrorIs(t, err, ErrUsageNotVisible)
	assertOwnershipPublicationUnchanged(t, repo, generation.id, "sealed", "", 0, 0)
}

func TestUsageOwnershipPublicationPreservesRevokedSource(t *testing.T) {
	runUsageOwnershipPublicationPreservesRevokedSource(t, false)
}

func TestUsageOwnershipPostgresPublicationPreservesRevokedSource(t *testing.T) {
	runUsageOwnershipPublicationPreservesRevokedSource(t, true)
}

func runUsageOwnershipPublicationPreservesRevokedSource(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	const transcript = "77777777-7777-4777-8777-777777777777"
	require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(transcript)))
	snapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	targets := ownershipTargetsByTranscript(t, snapshot.Targets)
	claims := ownershipTestClaims(t, bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1), []ownershipClaimInput{
		{key: "preserved-after-revoke", ordinal: 0, tokens: 35, usd: 0.0035, day: "2026-01-01"},
	})
	first := beginOwnershipTestGeneration(t, repo, ctx, snapshot, uuid.NewString(), []ownershipTestSource{
		{target: targets[transcript], rank: 0, fingerprint: "preserved-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1,
			dailyCoverage: ownershipTestDayRange("2026-01-02", "2026-01-02", "UTC"), claims: claims},
	})
	sealOwnershipTestGeneration(t, repo, ctx, first)
	publisher := requireOwnershipTestPublisher(t, repo)
	_, err := publisher.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, first.id)
	require.NoError(t, err)
	firstRevision := ownershipTestSourceRevision(t, repo, targets[transcript].SubjectBinding)
	report := preparedOwnershipTestReport(t, repo, ctx, "model")
	assertOwnershipReportTotals(t, report, 35, 35)
	assertOwnershipNoDatedTotals(t, repo, ctx, "2026-01-01")
	second := beginOwnershipTestGeneration(t, repo, ctx, snapshot, uuid.NewString(), []ownershipTestSource{
		{target: targets[transcript], rank: 0, fingerprint: "preserved-v1", operation: pluginsdk.UsageOwnershipSourcePreserveV1,
			prior: firstRevision, dailyCoverage: ownershipTestDayRange("2026-01-01", "2026-01-01", "UTC")},
	})
	sealOwnershipTestGeneration(t, repo, ctx, second)
	secondReceipt, err := publisher.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, second.id)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, secondReceipt.State)
	completeFixtureProjection(t, repo)
	updated := ownershipVisibleReport(t, repo, ctx)
	assertOwnershipReportTotals(t, updated, 35, 35)
	assertOwnershipDatedTotals(t, repo, ctx, "2026-01-01", 35, 35)
	secondRevision := ownershipTestSourceRevision(t, repo, targets[transcript].SubjectBinding)
	third := beginOwnershipTestGeneration(t, repo, ctx, snapshot, uuid.NewString(), []ownershipTestSource{
		{target: targets[transcript], rank: 0, fingerprint: "preserved-v1", operation: pluginsdk.UsageOwnershipSourcePreserveV1, prior: secondRevision},
	})
	sealOwnershipTestGeneration(t, repo, ctx, third)
	_, err = repo.db.ExecContext(ctx, repo.db.Rebind(`DELETE FROM usage_collection_grants WHERE source=? AND scope_id=? AND binding_id=?`),
		"plugin:"+ownershipTestCollector, usageScopeID("ws-1", "org-a"), targets[transcript].SubjectBinding)
	require.NoError(t, err)
	receipt, err := publisher.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, third.id)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, receipt.State)
	assertOwnershipPublicationState(t, repo, third.id, 3, 1, 1)
	report = ownershipVisibleReport(t, repo, ctx)
	assertOwnershipReportTotals(t, report, 35, 35)
	assertOwnershipDatedTotals(t, repo, ctx, "2026-01-01", 35, 35)
}

func runUsageOwnershipPublicationRejectsStaleGrant(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	const transcript = "55555555-5555-4555-8555-555555555555"
	require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(transcript)))
	snapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	targets := ownershipTargetsByTranscript(t, snapshot.Targets)
	claims := ownershipTestClaims(t, bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1), []ownershipClaimInput{
		{key: "stale-grant", ordinal: 0, tokens: 40, usd: 0.004},
	})
	generation := beginOwnershipTestGeneration(t, repo, ctx, snapshot, uuid.NewString(), []ownershipTestSource{
		{target: targets[transcript], rank: 0, fingerprint: "stale-grant-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1, claims: claims},
	})
	sealOwnershipTestGeneration(t, repo, ctx, generation)
	_, err := repo.db.ExecContext(ctx, repo.db.Rebind(`DELETE FROM usage_collection_grants WHERE source=? AND scope_id=? AND binding_id=?`),
		"plugin:"+ownershipTestCollector, usageScopeID("ws-1", "org-a"), targets[transcript].SubjectBinding)
	require.NoError(t, err)
	_, err = requireOwnershipTestPublisher(t, repo).PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, generation.id)
	require.ErrorIs(t, err, ErrUsageNotVisible)
	assertOwnershipPublicationUnchanged(t, repo, generation.id, "sealed", "", 0, 0)
}

func TestUsageOwnershipPublicationRecoversAfterAtomicFailure(t *testing.T) {
	runUsageOwnershipPublicationRecoversAfterAtomicFailure(t, false)
}

func TestUsageOwnershipPostgresPublicationRecoversAfterAtomicFailure(t *testing.T) {
	runUsageOwnershipPublicationRecoversAfterAtomicFailure(t, true)
}

func runUsageOwnershipPublicationRecoversAfterAtomicFailure(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	const transcript = "66666666-6666-4666-8666-666666666666"
	require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(transcript)))
	snapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	targets := ownershipTargetsByTranscript(t, snapshot.Targets)
	claims := ownershipTestClaims(t, bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1), []ownershipClaimInput{
		{key: "retry", ordinal: 0, tokens: 40, usd: 0.004},
	})
	generation := beginOwnershipTestGeneration(t, repo, ctx, snapshot, uuid.NewString(), []ownershipTestSource{
		{target: targets[transcript], rank: 0, fingerprint: "retry-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1, claims: claims},
	})
	sealOwnershipTestGeneration(t, repo, ctx, generation)
	createOwnershipPublicationFailureTrigger(t, repo, postgres)
	_, err := requireOwnershipTestPublisher(t, repo).PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, generation.id)
	require.ErrorContains(t, err, "ownership publish crash")
	assertOwnershipPublicationUnchanged(t, repo, generation.id, "sealed", "", 0, 0)
	dropOwnershipPublicationFailureTrigger(t, repo, postgres)
	receipt, err := requireOwnershipTestPublisher(t, repo).PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, generation.id)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, receipt.State)
	assertOwnershipPublicationState(t, repo, generation.id, 1, 1, 0)
	report := preparedOwnershipTestReport(t, repo, ctx, "model")
	assertOwnershipReportTotals(t, report, 40, 40)
}

func createOwnershipPublicationFailureTrigger(t *testing.T, repo *Repository, postgres bool) {
	t.Helper()
	if postgres {
		_, err := repo.db.Exec(`CREATE FUNCTION ownership_publish_crash() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'ownership publish crash'; END $$`)
		require.NoError(t, err)
		_, err = repo.db.Exec(`CREATE TRIGGER ownership_publish_crash BEFORE UPDATE OF scope_generation ON usage_ownership_scope_state
			FOR EACH ROW EXECUTE FUNCTION ownership_publish_crash()`)
		require.NoError(t, err)
		return
	}
	_, err := repo.db.Exec(`CREATE TRIGGER ownership_publish_crash BEFORE UPDATE OF scope_generation ON usage_ownership_scope_state
		BEGIN SELECT RAISE(ABORT, 'ownership publish crash'); END`)
	require.NoError(t, err)
}

func dropOwnershipPublicationFailureTrigger(t *testing.T, repo *Repository, postgres bool) {
	t.Helper()
	if postgres {
		_, err := repo.db.Exec(`DROP TRIGGER ownership_publish_crash ON usage_ownership_scope_state`)
		require.NoError(t, err)
		_, err = repo.db.Exec(`DROP FUNCTION ownership_publish_crash()`)
		require.NoError(t, err)
		return
	}
	_, err := repo.db.Exec(`DROP TRIGGER ownership_publish_crash`)
	require.NoError(t, err)
}

func assertOwnershipPublicationUnchanged(t *testing.T, repo *Repository, generationID, generationState, currentGeneration string, scopeGeneration, outputs int64) {
	t.Helper()
	var state, current string
	var generation, outputCount, itemCount int64
	scope := usageScopeID("ws-1", "org-a")
	require.NoError(t, repo.db.Get(&state, repo.db.Rebind(`SELECT state FROM usage_ownership_generations WHERE generation_id=?`), generationID))
	require.NoError(t, repo.db.Get(&current, repo.db.Rebind(`SELECT current_generation_id FROM usage_ownership_scope_state WHERE scope_id=?`), scope))
	require.NoError(t, repo.db.Get(&generation, repo.db.Rebind(`SELECT scope_generation FROM usage_ownership_scope_state WHERE scope_id=?`), scope))
	require.NoError(t, repo.db.Get(&outputCount, repo.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_outputs WHERE scope_id=? AND collector=?`), scope, "plugin:"+ownershipTestCollector))
	require.NoError(t, repo.db.Get(&itemCount, repo.db.Rebind(`SELECT COUNT(*) FROM usage_observation_items WHERE scope_id=? AND source=?`), scope, "plugin:"+ownershipTestCollector))
	require.Equal(t, generationState, state)
	require.Equal(t, currentGeneration, current)
	require.Equal(t, scopeGeneration, generation)
	require.Equal(t, outputs, outputCount)
	require.Zero(t, itemCount)
}

func runUsageOwnershipPublicationMovesClaimsAndRetainsCompleteHistory(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	if postgres {
		var version string
		require.NoError(t, repo.db.Get(&version, "SHOW server_version"))
		require.NotEmpty(t, version)
		t.Logf("PostgreSQL %s", version)
	}
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	const lateTranscript = "11111111-1111-4111-8111-111111111111"
	const unreadableTranscript = "22222222-2222-4222-8222-222222222222"
	const earlyTranscript = "33333333-3333-4333-8333-333333333333"
	require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(lateTranscript)))
	createCurrentTargetSession(t, tasks, "task-unreadable", "session-unreadable", unreadableTranscript)
	retainOwnershipTestNativeEvidence(t, repo)
	firstSnapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	lateAndUnreadable := ownershipTargetsByTranscript(t, firstSnapshot.Targets)
	require.Equal(t, 2, len(lateAndUnreadable), "two external source targets should be eligible")

	namespaceKey := bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1)
	firstClaims := ownershipTestClaims(t, namespaceKey, []ownershipClaimInput{
		{key: "shared", ordinal: 0, tokens: 100, usd: 0.01},
		{key: "late-only", ordinal: 1, tokens: 20, usd: 0.002},
	})
	unreadableClaims := ownershipTestClaims(t, namespaceKey, []ownershipClaimInput{
		{ordinal: 0, tokens: 30, usd: 0.003, keyless: true},
	})
	first := beginOwnershipTestGeneration(t, repo, ctx, firstSnapshot, uuid.NewString(), []ownershipTestSource{
		{target: lateAndUnreadable[lateTranscript], rank: 0, fingerprint: "late-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1, dailyCoverage: ownershipTestDayRange("2026-01-02", "2026-01-02", "UTC"), claims: firstClaims},
		{target: lateAndUnreadable[unreadableTranscript], rank: 1, fingerprint: "unreadable-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1, dailyCoverage: ownershipTestDayRange("2026-01-02", "2026-01-02", "UTC"), claims: unreadableClaims},
	})
	sealOwnershipTestGeneration(t, repo, ctx, first)
	publisher := requireOwnershipTestPublisher(t, repo)
	baseline := preparedOwnershipTestReport(t, repo, ctx, "model")
	assertOwnershipReportTotals(t, baseline, 10, 1)
	firstReceipt, err := publisher.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, first.id)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, firstReceipt.State)
	require.NotEmpty(t, firstReceipt.ReceiptID)
	require.NotNil(t, firstReceipt.PublishedScopeGeneration)
	require.EqualValues(t, 1, *firstReceipt.PublishedScopeGeneration)
	assertOwnershipPublicationState(t, repo, first.id, 1, 2, 0)

	initial := preparedOwnershipTestReport(t, repo, ctx, "model")
	assertOwnershipReportTotals(t, initial, 160, 151)
	assertOwnershipSessionTotals(t, repo, ctx, map[string][2]int64{
		"session-1":          {130, 121},
		"session-unreadable": {30, 30},
	})
	assertOwnershipDatedTotals(t, repo, ctx, "2026-01-02", 150, 150)
	assertOwnershipDatedTotals(t, repo, ctx, "2026-01-03", 10, 1)

	createCurrentTargetSession(t, tasks, "task-early", "session-early", earlyTranscript)
	allTargets := ownershipTargetsByTranscript(t, ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector).Targets)
	require.Equal(t, 3, len(allTargets), "all three external source targets should be eligible")
	lateRevision := ownershipTestSourceRevision(t, repo, lateAndUnreadable[lateTranscript].SubjectBinding)
	unreadableRevision := ownershipTestSourceRevision(t, repo, lateAndUnreadable[unreadableTranscript].SubjectBinding)
	keyClaims := ownershipTestClaims(t, namespaceKey, []ownershipClaimInput{
		{key: "shared", ordinal: 0, tokens: 100, usd: 0.01, day: "2026-01-01"},
		{key: "early-only", ordinal: 1, tokens: 50, usd: 0.005, day: "2026-01-01"},
	})
	secondSources := []ownershipTestSource{
		{target: allTargets[earlyTranscript], rank: 0, fingerprint: "early-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1, dailyCoverage: ownershipTestDayRange("2026-01-02", "2026-01-02", "UTC"), claims: keyClaims},
		{target: allTargets[lateTranscript], rank: 1, fingerprint: "late-v1", operation: pluginsdk.UsageOwnershipSourcePreserveV1, prior: lateRevision},
		{target: allTargets[unreadableTranscript], rank: 2, fingerprint: "unreadable-v1", operation: pluginsdk.UsageOwnershipSourcePreserveV1, prior: unreadableRevision},
	}
	second := beginOwnershipTestGeneration(t, repo, ctx, ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector), uuid.NewString(), secondSources)
	sealOwnershipTestGeneration(t, repo, ctx, second)
	secondReceipt, err := publisher.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, second.id)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, secondReceipt.State)
	require.NotEmpty(t, secondReceipt.ReceiptID)
	require.NotNil(t, secondReceipt.PublishedScopeGeneration)
	require.EqualValues(t, 2, *secondReceipt.PublishedScopeGeneration)
	assertOwnershipPublicationState(t, repo, second.id, 2, 3, 0)
	oldGeneration := ownershipVisibleReport(t, repo, ctx)
	assertOwnershipReportTotals(t, oldGeneration, 160, 151)
	require.True(t, oldGeneration.ProjectionPending, "saved report must retain the previous complete projection during transfer")
	completeFixtureProjection(t, repo)
	transferred := ownershipVisibleReport(t, repo, ctx)
	assertOwnershipReportTotals(t, transferred, 210, 201)
	assertOwnershipSessionTotals(t, repo, ctx, map[string][2]int64{
		"session-early":      {150, 150},
		"session-1":          {30, 21},
		"session-unreadable": {30, 30},
	})
	assertOwnershipDatedTotals(t, repo, ctx, "2026-01-02", 50, 50)
	assertOwnershipDatedTotals(t, repo, ctx, "2026-01-03", 10, 1)
	assertOwnershipNoDatedTotals(t, repo, ctx, "2026-01-01")
	assertOwnershipPriceAndDimensions(t, transferred)

	// An empty replacement cannot become visible while another manifest page is missing.
	emptyEarlyRevision := ownershipTestSourceRevision(t, repo, allTargets[earlyTranscript].SubjectBinding)
	lateRevision = ownershipTestSourceRevision(t, repo, allTargets[lateTranscript].SubjectBinding)
	unreadableRevision = ownershipTestSourceRevision(t, repo, allTargets[unreadableTranscript].SubjectBinding)
	finalSources := []ownershipTestSource{
		{target: allTargets[earlyTranscript], rank: 0, fingerprint: "early-empty-v2", operation: pluginsdk.UsageOwnershipSourceReplaceV1, prior: emptyEarlyRevision, dailyCoverage: ownershipTestDayRange("2026-01-02", "2026-01-02", "UTC")},
		{target: allTargets[lateTranscript], rank: 1, fingerprint: "late-v1", operation: pluginsdk.UsageOwnershipSourcePreserveV1, prior: lateRevision},
		{target: allTargets[unreadableTranscript], rank: 2, fingerprint: "unreadable-v1", operation: pluginsdk.UsageOwnershipSourcePreserveV1, prior: unreadableRevision},
	}
	finalPages := ownershipTestManifestPages(t, uuid.NewString(), finalSources, 2)
	final, err := beginOwnershipTestGenerationPages(t, repo, ctx, ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector), uuid.NewString(), finalPages, finalSources, -1, 1)
	require.NoError(t, err)
	incomplete, err := repo.SealUsageOwnershipGeneration(ctx, ownershipTestCollector, final.seal)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusIncompleteV1, incomplete.Status)
	unchanged := ownershipVisibleReport(t, repo, ctx)
	assertOwnershipReportTotals(t, unchanged, 210, 201)
	require.False(t, unchanged.ProjectionPending)
	require.Equal(t, pluginsdk.UsageOwnershipStatusAcceptedV1, stageOwnershipTestManifest(t, repo, ctx, ownershipTestCollector, final.id, finalPages[1]).Status)
	sealed, err := repo.SealUsageOwnershipGeneration(ctx, ownershipTestCollector, final.seal)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusSealedV1, sealed.Status)
	finalReceipt, err := publisher.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, final.id)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, finalReceipt.State)
	require.NotEmpty(t, finalReceipt.ReceiptID)
	require.NotNil(t, finalReceipt.PublishedScopeGeneration)
	require.EqualValues(t, 3, *finalReceipt.PublishedScopeGeneration)
	assertOwnershipPublicationState(t, repo, final.id, 3, 2, 1)
	previousAssignment := ownershipVisibleReport(t, repo, ctx)
	assertOwnershipReportTotals(t, previousAssignment, 210, 201)
	require.True(t, previousAssignment.ProjectionPending)
	completeFixtureProjection(t, repo)
	retired := ownershipVisibleReport(t, repo, ctx)
	assertOwnershipReportTotals(t, retired, 160, 151)
	assertOwnershipSessionTotals(t, repo, ctx, map[string][2]int64{
		"session-1":          {130, 121},
		"session-unreadable": {30, 30},
	})
	assertOwnershipDatedTotals(t, repo, ctx, "2026-01-02", 150, 150)
	assertOwnershipDatedTotals(t, repo, ctx, "2026-01-03", 10, 1)

	restarted, err := NewWithDB(repo.db, repo.ro)
	require.NoError(t, err)
	replayedReceipt, err := requireOwnershipTestPublisher(t, restarted).PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, final.id)
	require.NoError(t, err)
	require.Equal(t, finalReceipt.ReceiptID, replayedReceipt.ReceiptID)
	require.Equal(t, finalReceipt.PublishedScopeGeneration, replayedReceipt.PublishedScopeGeneration)
}

func assertOwnershipPublicationState(t *testing.T, repo *Repository, generationID string, publishedGeneration, outputs, tombstones int64) {
	t.Helper()
	var state, current string
	var scopeGeneration, outputCount, tombstoneCount int64
	require.NoError(t, repo.db.Get(&state, repo.db.Rebind(`SELECT state FROM usage_ownership_generations WHERE generation_id=?`), generationID))
	require.NoError(t, repo.db.Get(&current, repo.db.Rebind(`SELECT current_generation_id FROM usage_ownership_scope_state WHERE scope_id=?`), usageScopeID("ws-1", "org-a")))
	require.NoError(t, repo.db.Get(&scopeGeneration, repo.db.Rebind(`SELECT scope_generation FROM usage_ownership_scope_state WHERE scope_id=?`), usageScopeID("ws-1", "org-a")))
	require.NoError(t, repo.db.Get(&outputCount, repo.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_outputs WHERE scope_id=? AND collector=?`), usageScopeID("ws-1", "org-a"), "plugin:"+ownershipTestCollector))
	require.NoError(t, repo.db.Get(&tombstoneCount, repo.db.Rebind(`SELECT COUNT(*) FROM usage_observation_items WHERE scope_id=? AND source=? AND retired=1`), usageScopeID("ws-1", "org-a"), "plugin:"+ownershipTestCollector))
	require.Equal(t, usageOwnershipGenerationCommitted, state)
	require.Equal(t, generationID, current)
	require.Equal(t, publishedGeneration, scopeGeneration)
	require.Equal(t, outputs, outputCount)
	require.Equal(t, tombstones, tombstoneCount)
}

func TestUsageOwnershipPublicationLeavesAmbiguousAliasesUnallocated(t *testing.T) {
	runUsageOwnershipPublicationLeavesAmbiguousAliasesUnallocated(t, false)
}

func TestUsageOwnershipPostgresPublicationLeavesAmbiguousAliasesUnallocated(t *testing.T) {
	runUsageOwnershipPublicationLeavesAmbiguousAliasesUnallocated(t, true)
}

func TestOwnershipClaimCoverageUsesInclusiveSourceCalendarDays(t *testing.T) {
	day := "2026-03-29"
	claim := pluginsdk.UsageOwnershipClaimV1{SourceDay: &day, SourceTimezone: "Europe/Lisbon"}
	coverage, err := ownershipClaimCoverage(claim, `[{"StartDay":"2026-03-29","EndDay":"2026-03-29","SourceTimezone":"Europe/Lisbon"}]`)
	require.NoError(t, err)
	require.NotNil(t, coverage)
	require.Equal(t, "2026-03-29", *coverage.SourceDate)
	require.Equal(t, "Europe/Lisbon", *coverage.SourceTimezone)
	require.Equal(t, "2026-03-29T00:00:00Z", *coverage.CoverageStart)
	require.Equal(t, "2026-03-29T23:00:00Z", *coverage.CoverageEnd)
	outside, err := ownershipClaimCoverage(claim, `[{"StartDay":"2026-03-30","EndDay":"2026-03-30","SourceTimezone":"Europe/Lisbon"}]`)
	require.NoError(t, err)
	require.Nil(t, outside)
}

func runUsageOwnershipPublicationLeavesAmbiguousAliasesUnallocated(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	const transcript = "44444444-4444-4444-8444-444444444444"
	require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(transcript)))
	createCurrentTargetSession(t, tasks, "task-alias", "session-alias", transcript)
	snapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	aliases := ownershipTargetsForTranscript(snapshot.Targets, transcript)
	require.Equal(t, 2, len(aliases), "one source transcript should have two authorized session aliases")
	require.True(t, bytes.Equal(aliases[0].OwnershipSourceHandle, aliases[1].OwnershipSourceHandle))
	claims := ownershipTestClaims(t, bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1), []ownershipClaimInput{
		{key: "alias-work", ordinal: 0, tokens: 90, usd: 0.009},
	})
	sources := []ownershipTestSource{
		{target: aliases[0], rank: 0, fingerprint: "alias-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1, claims: claims},
		{target: aliases[1], rank: 0, fingerprint: "alias-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1, claims: claims},
	}
	generation := beginOwnershipTestGeneration(t, repo, ctx, snapshot, uuid.NewString(), sources)
	sealOwnershipTestGeneration(t, repo, ctx, generation)
	publisher := requireOwnershipTestPublisher(t, repo)
	_, err := publisher.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, generation.id)
	require.NoError(t, err)
	var selectedBinding string
	var selectedCount int64
	require.NoError(t, repo.db.Get(&selectedBinding, repo.db.Rebind(`SELECT binding_id FROM usage_ownership_claims
		WHERE scope_id=? AND collector=? AND ownership_winner=1`), usageScopeID("ws-1", "org-a"), "plugin:"+ownershipTestCollector))
	require.NoError(t, repo.db.Get(&selectedCount, repo.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_claims
		WHERE scope_id=? AND collector=? AND ownership_winner=1`), usageScopeID("ws-1", "org-a"), "plugin:"+ownershipTestCollector))
	require.EqualValues(t, 1, selectedCount)
	report := preparedOwnershipTestReport(t, repo, ctx, "session")
	assertOwnershipReportTotals(t, report, 90, 90)
	require.Equal(t, 1, len(report.Rows), "an ambiguous transcript is counted once")
	require.Empty(t, report.Rows[0].TaskID, "ambiguous ownership must not invent a task")
	require.Empty(t, report.Rows[0].SessionID, "ambiguous ownership must not invent a session")
	require.False(t, report.Rows[0].TaskAvailable)
	require.False(t, report.Rows[0].SessionAvailable)

	secondSnapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	secondAliases := ownershipTargetsForTranscript(secondSnapshot.Targets, transcript)
	secondSources := make([]ownershipTestSource, 0, len(secondAliases))
	for _, target := range secondAliases {
		secondSources = append(secondSources, ownershipTestSource{
			target: target, rank: 0, fingerprint: "alias-v1", operation: pluginsdk.UsageOwnershipSourcePreserveV1,
			prior: ownershipTestSourceRevision(t, repo, target.SubjectBinding),
		})
	}
	second := beginOwnershipTestGeneration(t, repo, ctx, secondSnapshot, uuid.NewString(), secondSources)
	sealOwnershipTestGeneration(t, repo, ctx, second)
	_, err = publisher.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, second.id)
	require.NoError(t, err)
	var selectedAfterPreserve string
	require.NoError(t, repo.db.Get(&selectedAfterPreserve, repo.db.Rebind(`SELECT binding_id FROM usage_ownership_claims
		WHERE scope_id=? AND collector=? AND ownership_winner=1`), usageScopeID("ws-1", "org-a"), "plugin:"+ownershipTestCollector))
	require.NoError(t, repo.db.Get(&selectedCount, repo.db.Rebind(`SELECT COUNT(*) FROM usage_ownership_claims
		WHERE scope_id=? AND collector=? AND ownership_winner=1`), usageScopeID("ws-1", "org-a"), "plugin:"+ownershipTestCollector))
	require.EqualValues(t, 1, selectedCount)
	require.Equal(t, selectedBinding, selectedAfterPreserve, "the proven alias assignment survives a preserve generation")
}

type ownershipClaimInput struct {
	key      string
	ordinal  uint64
	tokens   int64
	usd      float64
	keyless  bool
	day      string
	timezone string
}

func ownershipTestClaims(t *testing.T, namespace []byte, inputs []ownershipClaimInput) []pluginsdk.UsageOwnershipClaimV1 {
	t.Helper()
	claims := make([]pluginsdk.UsageOwnershipClaimV1, 0, len(inputs))
	for _, input := range inputs {
		var digest []byte
		var err error
		if !input.keyless {
			digest, err = pluginsdk.ComputeUsageOwnershipKeyDigestV1(namespace, ownershipReaderSemantics, []byte(input.key), true)
			require.NoError(t, err)
		}
		usd, priceVersion := input.usd, "fixture-price-v1"
		date, timezone := input.day, input.timezone
		if date == "" {
			date = "2026-01-02"
		}
		if timezone == "" {
			timezone = "UTC"
		}
		zero := int64(0)
		claims = append(claims, pluginsdk.UsageOwnershipClaimV1{
			SourceOrdinal: input.ordinal, MessageCount: 1, KeyPresent: !input.keyless, KeyDigest: digest,
			ModelGroup: "fixture-model", RawModelID: "fixture-model", ModelProvider: "fixture-provider", Client: "codex",
			SourceDay: &date, SourceTimezone: timezone,
			Tokens: &pluginsdk.UsageTokenAmountsV1{
				InputTokens: models.Int64(input.tokens), OutputTokens: &zero, CacheReadTokens: &zero, CacheWriteTokens: &zero,
				ReasoningTokens: &zero, TotalTokens: models.Int64(input.tokens),
			},
			Cost: &pluginsdk.UsageOwnershipCostV1{
				ExactUSD: &usd, Source: pluginsdk.UsageOwnershipCostEstimatedV1,
				PriceVersion: &priceVersion, PriceCoverageComplete: true,
			},
		})
	}
	return claims
}

func ownershipTargetsByTranscript(t *testing.T, targets []pluginsdk.UsageCollectionTargetV1) map[string]pluginsdk.UsageCollectionTargetV1 {
	t.Helper()
	result := make(map[string]pluginsdk.UsageCollectionTargetV1, len(targets))
	for _, target := range targets {
		if target.ExternalSessionID == nil || len(target.OwnershipSourceHandle) != pluginsdk.UsageOwnershipDigestSizeV1 {
			continue
		}
		result[*target.ExternalSessionID] = target
	}
	return result
}

func ownershipTargetsForTranscript(targets []pluginsdk.UsageCollectionTargetV1, transcript string) []pluginsdk.UsageCollectionTargetV1 {
	result := make([]pluginsdk.UsageCollectionTargetV1, 0, 2)
	for _, target := range targets {
		if target.ExternalSessionID != nil && *target.ExternalSessionID == transcript && len(target.OwnershipSourceHandle) == pluginsdk.UsageOwnershipDigestSizeV1 {
			result = append(result, target)
		}
	}
	return result
}

func beginOwnershipTestGeneration(t *testing.T, repo *Repository, ctx context.Context, snapshot pluginsdk.UsageCollectionTargetPageV1, requestID string, sources []ownershipTestSource) ownershipTestGeneration {
	t.Helper()
	pages := ownershipTestManifestPages(t, "", sources, 1)
	generation, err := beginOwnershipTestGenerationPages(t, repo, ctx, snapshot, requestID, pages, sources, -1, -1)
	require.NoError(t, err)
	return generation
}

func beginOwnershipTestGenerationPages(t *testing.T, repo *Repository, ctx context.Context, snapshot pluginsdk.UsageCollectionTargetPageV1, requestID string, pages []pluginsdk.UsageOwnershipManifestPageV1, sources []ownershipTestSource, skipClaimIndex, skipManifestPage int) (ownershipTestGeneration, error) {
	t.Helper()
	started, err := repo.BeginUsageOwnershipGeneration(ctx, ownershipTestCollector, pluginsdk.UsageOwnershipGenerationBeginRequestV1{
		RequestID: requestID, WorkspaceID: "ws-1", TargetSnapshotID: snapshot.SnapshotID, TargetSnapshotUpperBound: snapshot.SnapshotUpperBound,
	})
	if err != nil {
		return ownershipTestGeneration{}, err
	}
	for index := range pages {
		pages[index].GenerationID = started.GenerationID
		if index == skipManifestPage {
			continue
		}
		if _, err := repo.StageUsageOwnershipManifestPage(ctx, ownershipTestCollector, pages[index]); err != nil {
			return ownershipTestGeneration{}, err
		}
	}
	for index, source := range sources {
		if len(source.claims) == 0 || index == skipClaimIndex {
			continue
		}
		result, err := stageOwnershipTestClaims(ctx, repo, started.GenerationID, source.target, source.claims)
		if err != nil {
			return ownershipTestGeneration{}, err
		}
		if result.Status != pluginsdk.UsageOwnershipStatusAcceptedV1 {
			return ownershipTestGeneration{}, fmt.Errorf("claim staging was not accepted")
		}
	}
	digest, err := pluginsdk.ComputeUsageOwnershipManifestDigestV1(pages)
	if err != nil {
		return ownershipTestGeneration{}, err
	}
	seal := pluginsdk.UsageOwnershipSealRequestV1{GenerationID: started.GenerationID, ManifestPageCount: uint32(len(pages)), SourceCount: pluginsdk.CountUsageOwnershipSourceHandlesV1(pages), ManifestDigest: digest}
	return ownershipTestGeneration{id: started.GenerationID, pages: pages, seal: seal, sources: sources}, nil
}

func ownershipTestManifestPages(t *testing.T, generation string, sources []ownershipTestSource, pageCount int) []pluginsdk.UsageOwnershipManifestPageV1 {
	t.Helper()
	pages := make([]pluginsdk.UsageOwnershipManifestPageV1, pageCount)
	for index := range pages {
		pages[index] = pluginsdk.UsageOwnershipManifestPageV1{GenerationID: generation, PageIndex: uint32(index)}
	}
	for index, source := range sources {
		pageIndex := 0
		if pageCount > 1 && index == len(sources)-1 {
			pageIndex = 1
		}
		claims, chunks := uint64(len(source.claims)), uint32(0)
		if claims > 0 {
			chunks = 1
		}
		pages[pageIndex].Sources = append(pages[pageIndex].Sources, pluginsdk.UsageOwnershipSourceManifestV1{
			SourceHandle: source.target.OwnershipSourceHandle, SubjectBinding: source.target.SubjectBinding,
			SourceOrderRank: source.rank, SourceFingerprint: source.fingerprint, ReaderSemanticsVersion: ownershipReaderSemantics,
			Operation: source.operation, ExpectedClaimCount: claims, ExpectedChunkCount: chunks, ExpectedPriorSourceRevision: source.prior,
			DailyCoverage: source.dailyCoverage,
		})
	}
	return pages
}

func ownershipTestDayRange(start, end, timezone string) []pluginsdk.UsageOwnershipDayRangeV1 {
	return []pluginsdk.UsageOwnershipDayRangeV1{{StartDay: start, EndDay: end, SourceTimezone: timezone}}
}

func stageOwnershipTestClaims(ctx context.Context, repo *Repository, generation string, target pluginsdk.UsageCollectionTargetV1, claims []pluginsdk.UsageOwnershipClaimV1) (pluginsdk.UsageOwnershipClaimChunkResultV1, error) {
	return repo.StageUsageOwnershipClaimChunk(ctx, ownershipTestCollector, pluginsdk.UsageOwnershipClaimChunkV1{
		GenerationID: generation, SourceHandle: target.OwnershipSourceHandle, SubjectBinding: target.SubjectBinding,
		ChunkIndex: 0, Claims: claims,
	})
}

func stageOwnershipTestManifest(t *testing.T, repo *Repository, ctx context.Context, collector, generation string, page pluginsdk.UsageOwnershipManifestPageV1) pluginsdk.UsageOwnershipManifestPageResultV1 {
	t.Helper()
	page.GenerationID = generation
	result, err := repo.StageUsageOwnershipManifestPage(ctx, collector, page)
	require.NoError(t, err)
	return result
}

func sealOwnershipTestGeneration(t *testing.T, repo *Repository, ctx context.Context, generation ownershipTestGeneration) {
	t.Helper()
	sealed, err := repo.SealUsageOwnershipGeneration(ctx, ownershipTestCollector, generation.seal)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipStatusSealedV1, sealed.Status)
	require.NotNil(t, sealed.Receipt)
}

func requireOwnershipTestPublisher(t *testing.T, repo *Repository) ownershipTestPublisher {
	t.Helper()
	publisher, ok := any(repo).(ownershipTestPublisher)
	require.True(t, ok, "retained usage repository must publish ownership generations")
	return publisher
}

func ownershipTestSourceRevision(t *testing.T, repo *Repository, binding string) int64 {
	t.Helper()
	var revision int64
	require.NoError(t, repo.db.Get(&revision, repo.db.Rebind(`SELECT m.source_revision FROM usage_ownership_scope_state s
		JOIN usage_ownership_manifests m ON m.generation_id=s.current_generation_id WHERE m.binding_id=?`), binding))
	return revision
}

func retainOwnershipTestNativeEvidence(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := t.Context()
	point := time.Date(2026, 1, 3, 12, 0, 0, 0, time.UTC)
	tx, err := repo.db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	require.NoError(t, repo.RetainNativeUsageTx(ctx, tx, usagehistory.NativeUsage{
		UsageEventID: "ownership-native-event", TaskID: "task-1", SessionID: "session-1",
		Model: "native-model", Provider: "native-provider", InputTokens: 10, TotalTokens: 10, UsageCompleteness: "complete",
		CostSubcents: 1, CostPresent: true, CostBasis: models.UsageCostBasisReported, CostSource: usageCostSourceReported,
		OccurredAt: point, CollectedAt: point,
	}))
	require.NoError(t, tx.Commit())
	var retained int
	require.NoError(t, repo.db.Get(&retained, repo.db.Rebind(`SELECT COUNT(*) FROM session_usage_buckets WHERE source='native' AND source_record_id=?`), "ownership-native-event"))
	require.Equal(t, 1, retained, "native control evidence must be retained before publication")
}

func preparedOwnershipTestReport(t *testing.T, repo *Repository, ctx context.Context, group string) *models.TokenUsageReport {
	t.Helper()
	finishFixtureRetention(t, repo)
	finishUsageFixtureSelection(t, repo)
	completeFixtureProjection(t, repo)
	completeOwnershipReportMigration(t, repo)
	report, err := repo.ListSessionUsage(ctx, models.SessionUsageFilter{WorkspaceID: "ws-1", GroupBy: group, Timezone: "UTC"})
	require.NoError(t, err)
	return report
}

func completeOwnershipReportMigration(t *testing.T, repo *Repository) {
	t.Helper()
	for _, source := range []string{"native", "measurements", "buckets"} {
		_, err := repo.db.Exec(repo.db.Rebind(`INSERT INTO usage_history_migration_state(source_key,high_water,last_key,complete,updated_at)
			VALUES (?,'','',1,CURRENT_TIMESTAMP) ON CONFLICT(source_key) DO UPDATE SET complete=1`), source)
		require.NoError(t, err)
	}
}

func ownershipVisibleReport(t *testing.T, repo *Repository, ctx context.Context) *models.TokenUsageReport {
	t.Helper()
	report, err := repo.ListSessionUsage(ctx, models.SessionUsageFilter{WorkspaceID: "ws-1", GroupBy: "model", Timezone: "UTC"})
	require.NoError(t, err)
	return report
}

func assertOwnershipReportTotals(t *testing.T, report *models.TokenUsageReport, tokens, cost int64) {
	t.Helper()
	require.NotNil(t, report.Totals.InputTokens)
	require.NotNil(t, report.Totals.TotalTokens)
	require.NotNil(t, report.Totals.CostSubcents)
	require.EqualValues(t, tokens, *report.Totals.InputTokens)
	require.EqualValues(t, tokens, *report.Totals.TotalTokens)
	require.EqualValues(t, cost, *report.Totals.CostSubcents)
}

func assertOwnershipSessionTotals(t *testing.T, repo *Repository, ctx context.Context, expected map[string][2]int64) {
	t.Helper()
	report, err := repo.ListSessionUsage(ctx, models.SessionUsageFilter{WorkspaceID: "ws-1", GroupBy: "session", Timezone: "UTC"})
	require.NoError(t, err)
	actual := make(map[string][2]int64, len(report.Rows))
	for _, row := range report.Rows {
		var tokens, cost int64
		if row.TotalTokens != nil {
			tokens = *row.TotalTokens
		}
		if row.CostSubcents != nil {
			cost = *row.CostSubcents
		}
		previous := actual[row.SessionID]
		actual[row.SessionID] = [2]int64{previous[0] + tokens, previous[1] + cost}
	}
	require.Equal(t, len(expected), len(actual), "session totals must not add or drop owners")
	for session, amounts := range expected {
		actualAmounts, ok := actual[session]
		require.True(t, ok, "expected session usage row is missing")
		require.Equal(t, amounts, actualAmounts)
	}
}

func assertOwnershipDatedTotals(t *testing.T, repo *Repository, ctx context.Context, day string, tokens, cost int64) {
	t.Helper()
	start, err := time.Parse(time.DateOnly, day)
	require.NoError(t, err)
	end := start.AddDate(0, 0, 1)
	filter := models.SessionUsageFilter{WorkspaceID: "ws-1", Start: &start, End: &end, GroupBy: "day", Timezone: "UTC", Limit: 200}
	report, err := repo.ListSessionUsage(ctx, filter)
	require.NoError(t, err)
	assertOwnershipReportTotals(t, report, tokens, cost)
	summaries, _, err := repo.ListUsageDailySummaries(ctx, filter)
	require.NoError(t, err)
	var summaryTokens, summaryCost int64
	for _, summary := range summaries {
		if summary.MetricKind == "tokens" && summary.TotalTokens != nil {
			summaryTokens += *summary.TotalTokens
		}
		if summary.MetricKind == "cost" && summary.CostSubcents != nil {
			summaryCost += *summary.CostSubcents
		}
	}
	require.EqualValues(t, tokens, summaryTokens)
	require.EqualValues(t, cost, summaryCost)
}

func assertOwnershipNoDatedTotals(t *testing.T, repo *Repository, ctx context.Context, day string) {
	t.Helper()
	start, err := time.Parse(time.DateOnly, day)
	require.NoError(t, err)
	end := start.AddDate(0, 0, 1)
	filter := models.SessionUsageFilter{WorkspaceID: "ws-1", Start: &start, End: &end, GroupBy: "day", Timezone: "UTC", Limit: 200}
	report, err := repo.ListSessionUsage(ctx, filter)
	require.NoError(t, err)
	require.Empty(t, report.Rows)
	require.Zero(t, report.TotalRows)
	require.False(t, report.HasRangeData)
	summaries, _, err := repo.ListUsageDailySummaries(ctx, filter)
	require.NoError(t, err)
	require.Empty(t, summaries)
}

func assertOwnershipPriceAndDimensions(t *testing.T, report *models.TokenUsageReport) {
	t.Helper()
	found := false
	for _, row := range report.Rows {
		if row.Model != "fixture-model" || row.Provider != "fixture-provider" {
			continue
		}
		found = true
		require.Equal(t, "USD", row.Currency)
		require.Equal(t, models.UsageCostBasisEstimated, row.CostBasis)
		require.NotNil(t, row.EffectiveCostPerMillion)
		require.Equal(t, float64(100), *row.EffectiveCostPerMillion)
	}
	require.True(t, found, "published model and provider dimensions are missing")
}

func transcriptMetadata(transcript string) map[string]any {
	return map[string]any{"acp": map[string]any{"session_id": transcript}}
}

// A completed_at update creates a new binding even though the same session
// and transcript still own the saved claims.
func TestUsageOwnershipRefreshAfterSessionCompletion(t *testing.T) {
	runUsageOwnershipRefreshAfterSessionCompletion(t, false)
}

func TestUsageOwnershipPostgresRefreshAfterSessionCompletion(t *testing.T) {
	runUsageOwnershipRefreshAfterSessionCompletion(t, true)
}

func runUsageOwnershipRefreshAfterSessionCompletion(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	const oldID = "11111111-1111-4111-8111-111111111111"
	const newID = "22222222-2222-4222-8222-222222222222"
	require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(oldID)))
	snapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	old := ownershipTargetsByTranscript(t, snapshot.Targets)[oldID]
	publish := func(sources ...ownershipTestSource) {
		g := beginOwnershipTestGeneration(t, repo, ctx, snapshot, uuid.NewString(), sources)
		sealOwnershipTestGeneration(t, repo, ctx, g)
		receipt, err := repo.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, g.id)
		require.NoError(t, err)
		require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, receipt.State)
	}
	claims := func(key string) []pluginsdk.UsageOwnershipClaimV1 {
		return ownershipTestClaims(t, bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1), []ownershipClaimInput{{key: key, tokens: 40, usd: 0.004}})
	}
	publish(ownershipTestSource{target: old, fingerprint: "old", operation: "replace", claims: claims("old")})
	_, err := repo.db.ExecContext(ctx, repo.db.Rebind("UPDATE task_sessions SET completed_at=? WHERE id='session-1'"), time.Now().UTC())
	require.NoError(t, err)
	require.NoError(t, repo.refreshUsageCollectionTargets(ctx, "ws-1", "task-1", "session-1"))
	createCurrentTargetSession(t, tasks, "task-2", "session-2", newID)
	snapshot = ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	targets := ownershipTargetsByTranscript(t, snapshot.Targets)
	current := targets[oldID]
	require.NotEqual(t, old.SubjectBinding, current.SubjectBinding)
	require.NotNil(t, current.PriorOwnershipSource)
	source, err := collectorSource(ownershipTestCollector)
	require.NoError(t, err)
	_, err = repo.db.ExecContext(ctx, repo.db.Rebind("DELETE FROM usage_collection_grants WHERE source=? AND binding_id=?"), source, old.SubjectBinding)
	require.NoError(t, err)
	coverage := ownershipTestDayRange("2026-01-02", "2026-01-02", "UTC")
	publish(ownershipTestSource{target: current, fingerprint: "old", operation: "preserve", prior: current.PriorOwnershipSource.SourceRevision, dailyCoverage: coverage},
		ownershipTestSource{target: targets[newID], rank: 1, fingerprint: "new", operation: "replace", claims: claims("new")})
	drainOwnershipGenerationCompaction(t, repo)
	snapshot = ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	targets = ownershipTargetsByTranscript(t, snapshot.Targets)
	publish(ownershipTestSource{target: targets[oldID], fingerprint: "old", operation: "preserve", prior: targets[oldID].PriorOwnershipSource.SourceRevision},
		ownershipTestSource{target: targets[newID], rank: 1, fingerprint: "new", operation: "preserve", prior: targets[newID].PriorOwnershipSource.SourceRevision})
	assertOwnershipReportTotals(t, preparedOwnershipTestReport(t, repo, ctx, "model"), 80, 80)
	assertOwnershipDatedTotals(t, repo, ctx, "2026-01-02", 40, 40)
	assertOwnershipSessionTotals(t, repo, ctx, map[string][2]int64{"session-1": {40, 40}, "session-2": {40, 40}})
}
