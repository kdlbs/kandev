package sqlite

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/analytics/models"
	"github.com/kandev/kandev/internal/common/usagecorrection"
	"github.com/kandev/kandev/internal/common/usagehistory"
)

func TestUsageHistoryReviewedCorrectionPublishesAddMoveAndUndo(t *testing.T) {
	runReviewedNativeCorrection(t, false)
}

func TestPostgresUsageHistoryReviewedCorrectionPublishesAddMoveAndUndo(t *testing.T) {
	runReviewedNativeCorrection(t, true)
}

func runReviewedNativeCorrection(t *testing.T, postgres bool) {
	t.Helper()
	repo, tasks := currentTargetDatabaseFixture(t, postgres)
	createCurrentTargetSession(t, tasks, "task-2", "session-2", "transcript-1")
	finishFixtureRetention(t, repo)
	ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
	at := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	tx, err := repo.db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = tx.Rollback() })
	require.NoError(t, repo.RetainNativeUsageTx(ctx, tx, usagehistory.NativeUsage{
		UsageEventID: "existing-native", TaskID: "task-1", SessionID: "session-1",
		ProviderThreadID: "transcript-1", Model: "gpt-5", Provider: "openai",
		UsageCompleteness: "exact", InputTokens: 10, TotalTokens: 10, OccurredAt: at,
	}))
	require.NoError(t, tx.Commit())
	entry := usagecorrection.Entry{
		Kind: "add", TargetEventID: "recovered-native", TaskID: "task-1", SessionID: "session-1",
		Provider: "openai", Model: "gpt-5", AgentType: "codex-app-server", ProviderThreadID: "transcript-1",
		ProviderTurnID: "native-recovered", ProviderResponseID: "response-recovered", NativeScope: "direct",
		MeasurementSource: "response", UsageCompleteness: "exact", CostSource: "provider_reported",
		After: usagecorrection.Values{TokensIn: 20, TokensTotal: 20, CostSubcents: 30}, OccurredAt: at.Add(time.Minute),
	}
	apply := func(entry usagecorrection.Entry, remove bool) {
		t.Helper()
		tx, err := repo.db.BeginTxx(ctx, nil)
		require.NoError(t, err)
		t.Cleanup(func() { _ = tx.Rollback() })
		require.NoError(t, ApplyReviewedNativeCorrectionTx(ctx, repo.db, tx, "ws-1", entry, remove))
		require.NoError(t, tx.Commit())
		completeFixtureProjection(t, repo)
	}
	tokens := func(session string) int64 {
		t.Helper()
		report, err := repo.ListSessionUsage(ctx, models.SessionUsageFilter{
			WorkspaceID: "ws-1", SessionIDs: []string{session}, GroupBy: "model", IncludeUndated: true,
		})
		require.NoError(t, err)
		require.Equal(t, "ready", report.ProjectionStatus)
		return valueOrZero(report.Totals.TotalTokens)
	}
	completeFixtureProjection(t, repo)
	require.EqualValues(t, 10, tokens("session-1"))
	apply(entry, false)
	require.EqualValues(t, 30, tokens("session-1"))
	move := entry
	move.Kind = "move"
	move.Before = entry.After
	move.SourceTaskID, move.SourceSessionID = entry.TaskID, entry.SessionID
	move.TaskID, move.SessionID = "task-2", "session-2"
	apply(move, false)
	require.EqualValues(t, 10, tokens("session-1"))
	require.EqualValues(t, 20, tokens("session-2"))
	apply(move.Inverse(), false)
	apply(entry.Inverse(), true)
	require.EqualValues(t, 10, tokens("session-1"))
	require.Zero(t, tokens("session-2"))
}
