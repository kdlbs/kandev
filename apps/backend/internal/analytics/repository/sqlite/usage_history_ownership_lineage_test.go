package sqlite

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/common/usagehistory"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

// @covers AC-COSTS-USAGE-HISTORY-004.8
func TestUsageOwnershipLineageAcrossAttributionAndCoverageChanges(t *testing.T) {
	runUsageOwnershipLineageAcrossAttributionAndCoverageChanges(t, false)
}

func TestUsageOwnershipLineagePostgresAcrossAttributionAndCoverageChanges(t *testing.T) {
	runUsageOwnershipLineageAcrossAttributionAndCoverageChanges(t, true)
}

func runUsageOwnershipLineageAcrossAttributionAndCoverageChanges(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	const transcript = "11111111-1111-4111-8111-111111111111"
	require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(transcript)))
	actorAt := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	admitLineageActor(t, repo, ctx, "lineage-actor-a", actorAt)
	require.NoError(t, repo.refreshUsageCollectionTargets(ctx, "ws-1", "task-1", "session-1"))

	snapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	require.Len(t, snapshot.Targets, 1, "unexpected targets: %+v", snapshot.Targets)
	target := ownershipTargetsByTranscript(t, snapshot.Targets)[transcript]
	require.Len(t, target.OwnershipSourceHandle, pluginsdk.UsageOwnershipDigestSizeV1, "target: %+v", target)
	namespace := bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1)
	claims := ownershipTestClaims(t, namespace, []ownershipClaimInput{{key: "lineage", ordinal: 0, tokens: 40, usd: 0.004, day: "2026-01-02"}})
	first := beginOwnershipTestGeneration(t, repo, ctx, snapshot, uuid.NewString(), []ownershipTestSource{{
		target: target, rank: 0, fingerprint: "lineage-v1", operation: pluginsdk.UsageOwnershipSourceReplaceV1,
		dailyCoverage: ownershipTestDayRange("2026-01-02", "2026-01-02", "UTC"), claims: claims,
	}})
	sealOwnershipTestGeneration(t, repo, ctx, first)
	receipt, err := repo.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, first.id)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, receipt.State)

	admitLineageActor(t, repo, ctx, "lineage-actor-b", actorAt.Add(time.Hour))
	retainOwnershipTestNativeEvidence(t, repo)
	require.NoError(t, repo.refreshUsageCollectionTargets(ctx, "ws-1", "task-1", "session-1"))
	snapshot = ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	current := ownershipTargetsByTranscript(t, snapshot.Targets)[transcript]
	require.NotEqual(t, target.SubjectBinding, current.SubjectBinding)
	require.Equal(t, "mixed", current.ActorAttributionStatus)
	require.NotNil(t, current.CoverageStart)
	require.NotNil(t, current.CoverageEnd)
	require.NotNil(t, current.PriorOwnershipSource)

	second := beginOwnershipTestGeneration(t, repo, ctx, snapshot, uuid.NewString(), []ownershipTestSource{{
		target: current, rank: current.PriorOwnershipSource.SourceOrderRank,
		fingerprint: current.PriorOwnershipSource.SourceFingerprint, operation: pluginsdk.UsageOwnershipSourcePreserveV1,
		prior:         current.PriorOwnershipSource.SourceRevision,
		dailyCoverage: ownershipTestDayRange("2026-01-02", "2026-01-02", "UTC"),
	}})
	sealOwnershipTestGeneration(t, repo, ctx, second)
	receipt, err = repo.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, second.id)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, receipt.State)
	drainOwnershipGenerationCompaction(t, repo)
	assertLineageRefreshTotals(t, repo, ctx)

	snapshot = ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	current = ownershipTargetsByTranscript(t, snapshot.Targets)[transcript]
	require.NotNil(t, current.PriorOwnershipSource)
	third := beginOwnershipTestGeneration(t, repo, ctx, snapshot, uuid.NewString(), []ownershipTestSource{{
		target: current, rank: current.PriorOwnershipSource.SourceOrderRank,
		fingerprint: current.PriorOwnershipSource.SourceFingerprint, operation: pluginsdk.UsageOwnershipSourcePreserveV1,
		prior: current.PriorOwnershipSource.SourceRevision,
	}})
	sealOwnershipTestGeneration(t, repo, ctx, third)
	receipt, err = repo.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, third.id)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, receipt.State)
	drainOwnershipGenerationCompaction(t, repo)
	assertLineageRefreshTotals(t, repo, ctx)
}

func admitLineageActor(t *testing.T, repo *Repository, ctx context.Context, actor string, at time.Time) {
	t.Helper()
	var taskIncarnation, sessionIncarnation string
	require.NoError(t, repo.db.QueryRowxContext(ctx, `SELECT task_incarnation_id,session_incarnation_id
		FROM usage_subjects WHERE task_id='task-1' AND session_id='session-1'`).Scan(&taskIncarnation, &sessionIncarnation))
	tx, err := repo.db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	require.NoError(t, repo.AdmitBindingTx(ctx, tx, usagehistory.Binding{
		ID: actor, Kind: usagehistory.BindingKindTurn, WorkspaceID: "ws-1", OrganizationID: "org-a", TaskID: "task-1",
		TaskIncarnationID: taskIncarnation, SessionID: "session-1", SessionIncarnationID: sessionIncarnation,
		ActorID: actor, ActorStatus: "attributed", ActorKind: "user", ActorSource: "authenticated-turn", CapturedAt: at,
	}))
	require.NoError(t, tx.Commit())
}

func assertLineageRefreshTotals(t *testing.T, repo *Repository, ctx context.Context) {
	t.Helper()
	report := preparedOwnershipTestReport(t, repo, ctx, "model")
	assertOwnershipReportTotals(t, report, 50, 41)
	assertOwnershipSessionTotals(t, repo, ctx, map[string][2]int64{"session-1": {50, 41}})
	assertOwnershipDatedTotals(t, repo, ctx, "2026-01-02", 40, 40)
	var mixed int64
	require.NoError(t, repo.db.Get(&mixed, repo.db.Rebind(`SELECT COUNT(*) FROM usage_projection_contributions
		WHERE scope_id=? AND source=? AND actor_status='mixed' AND metric_kind='tokens'`),
		usageScopeID("ws-1", "org-a"), "plugin:"+ownershipTestCollector))
	require.Positive(t, mixed, "the preserved source must use the current mixed attribution")
}

// @covers AC-COSTS-USAGE-HISTORY-004.9
func TestUsageOwnershipLineageRejectsOtherSubjectsTranscriptsAndIneligibleSources(t *testing.T) {
	runUsageOwnershipLineageRejectsOtherSubjectsTranscriptsAndIneligibleSources(t, false)
}

func TestUsageOwnershipLineagePostgresRejectsOtherSubjectsTranscriptsAndIneligibleSources(t *testing.T) {
	runUsageOwnershipLineageRejectsOtherSubjectsTranscriptsAndIneligibleSources(t, true)
}

func runUsageOwnershipLineageRejectsOtherSubjectsTranscriptsAndIneligibleSources(t *testing.T, postgres bool) {
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	const original = "22222222-2222-4222-8222-222222222222"
	const changed = "33333333-3333-4333-8333-333333333333"
	const ineligible = "44444444-4444-4444-8444-444444444444"
	require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(original)))
	snapshot := ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	target := ownershipTargetsByTranscript(t, snapshot.Targets)[original]
	claims := ownershipTestClaims(t, bytes.Repeat([]byte{0x42}, pluginsdk.UsageOwnershipNamespaceKeySizeV1), []ownershipClaimInput{{key: "subject-bound", ordinal: 0, tokens: 10}})
	first := beginOwnershipTestGeneration(t, repo, ctx, snapshot, uuid.NewString(), []ownershipTestSource{{
		target: target, fingerprint: "subject-bound", operation: pluginsdk.UsageOwnershipSourceReplaceV1, claims: claims,
	}})
	sealOwnershipTestGeneration(t, repo, ctx, first)
	receipt, err := repo.PublishUsageOwnershipGeneration(ctx, ownershipTestCollector, first.id)
	require.NoError(t, err)
	require.Equal(t, pluginsdk.UsageOwnershipReceiptStateCommittedV1, receipt.State)

	createCurrentTargetSession(t, tasks, "task-2", "session-2", original)
	require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-1", transcriptMetadata(changed)))
	createCurrentTargetSession(t, tasks, "task-3", "session-3", ineligible)
	require.NoError(t, tasks.UpdateSessionMetadata(ctx, "session-3", map[string]any{
		"acp": map[string]any{"session_id": ineligible}, "codex_fork_source_session_id": "foreign-source",
	}))
	require.NoError(t, repo.refreshUsageCollectionTargets(ctx, "ws-1", "", ""))
	snapshot = ownershipTargetSnapshotForTest(t, repo, ctx, ownershipTestCollector)
	bySession := make(map[string]pluginsdk.UsageCollectionTargetV1, len(snapshot.Targets))
	for _, candidate := range snapshot.Targets {
		if candidate.SessionID != nil {
			bySession[*candidate.SessionID] = candidate
		}
	}
	require.Len(t, bySession, 3)
	require.Nil(t, bySession["session-1"].PriorOwnershipSource, "a new transcript cannot inherit the earlier source")
	require.Nil(t, bySession["session-2"].PriorOwnershipSource, "a different subject cannot inherit the source")
	require.NotEqual(t, "eligible", bySession["session-3"].SourceScopeStatus)
	require.Nil(t, bySession["session-3"].ExternalSessionID)
	require.Nil(t, bySession["session-3"].PriorOwnershipSource)
}
