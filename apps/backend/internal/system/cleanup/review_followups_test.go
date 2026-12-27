package cleanup

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPlanRevisionSameLengthRewriteSkipsApply(t *testing.T) {
	f := newCleanupFixture(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	at := now.AddDate(0, 0, -60)
	for _, taskID := range []string{"plan-bad", "plan-good"} {
		sessionID := f.seedTask(taskID, "COMPLETED", false)
		f.setTaskTimes(taskID, sessionID, "turn-"+taskID, at)
		for _, revision := range []struct {
			id      string
			number  int
			content string
		}{
			{id: taskID + "-rev-1", number: 1, content: "abcd"},
			{id: taskID + "-rev-2", number: 2, content: "head"},
		} {
			_, err := f.pool.Writer().Exec(f.pool.Writer().Rebind(`
				INSERT INTO task_plan_revisions
				(id, task_id, revision_number, title, content, author_kind, created_at, updated_at)
				VALUES (?, ?, ?, 'Plan', ?, 'agent', ?, ?)`),
				revision.id, taskID, revision.number, revision.content, at, at)
			require.NoError(t, err)
		}
	}
	svc := startRunService(t, f, Options{PageRows: 10}, now)
	previewID, err := svc.Analyze(ctx, Selection{
		Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
		Categories: []CategorySelection{{ID: CategoryPlanRevisions, Enabled: true}},
	})
	require.NoError(t, err)
	status := waitAnalysis(t, svc, previewID, 10*time.Second)
	require.Equal(t, "succeeded", status.Last.State)
	require.Equal(t, int64(2), estimateRows(status, CategoryPlanRevisions))
	_, err = f.pool.Writer().Exec(`UPDATE task_plan_revisions SET content='wxyz' WHERE id='plan-bad-rev-1'`)
	require.NoError(t, err)
	created, err := svc.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "plan-rewrite", BackupChoice: "skip"}, "admin")
	require.NoError(t, err)
	view := waitRun(t, svc, created.ID, 10*time.Second)
	require.Equal(t, "succeeded", view.State)
	require.Equal(t, int64(1), view.AppliedRows)
	require.Equal(t, int64(1), view.Skipped["changed"])
	var count int
	require.NoError(t, f.pool.Reader().Get(&count, `SELECT COUNT(*) FROM task_plan_revisions WHERE id='plan-bad-rev-1'`))
	require.Equal(t, 1, count)
	require.NoError(t, f.pool.Reader().Get(&count, `SELECT COUNT(*) FROM task_plan_revisions WHERE id='plan-good-rev-1'`))
	require.Zero(t, count)
}

func TestManifestDisposalRetriesAfterTransientDeleteFailure(t *testing.T) {
	f := newCleanupFixture(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	seedRunMessages(t, f, now, "manifest-task", "manifest first payload", "manifest second payload")
	svc := startRunService(t, f, Options{PageRows: 1}, now)
	previewID := approveToolSelection(t, svc, 30)
	_, err := f.pool.Writer().Exec(`CREATE TRIGGER fail_manifest_delete
		BEFORE DELETE ON settings
		WHEN old.key LIKE 'database_cleanup_preview_%'
		BEGIN SELECT RAISE(ABORT, 'manifest_delete_failed'); END`)
	require.NoError(t, err)
	created, err := svc.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "manifest-disposal", BackupChoice: "skip"}, "admin")
	require.NoError(t, err)
	view := waitRun(t, svc, created.ID, 10*time.Second)
	require.Equal(t, "succeeded", view.State)
	record, err := readRecord(ctx, f.pool.Reader())
	require.NoError(t, err)
	require.ElementsMatch(t, []string{previewID}, record.ManifestDisposals)
	var count int
	require.NoError(t, f.pool.Reader().Get(&count, `SELECT COUNT(*) FROM settings WHERE key=? OR key LIKE ?`,
		previewManifestKey(previewID), previewManifestPageKeyPrefix(previewID)+"%"))
	require.NotZero(t, count)

	_, err = f.pool.Writer().Exec(`DROP TRIGGER fail_manifest_delete`)
	require.NoError(t, err)
	require.NoError(t, svc.tick(ctx))
	record, err = readRecord(ctx, f.pool.Reader())
	require.NoError(t, err)
	require.Empty(t, record.ManifestDisposals)
	require.NoError(t, f.pool.Reader().Get(&count, `SELECT COUNT(*) FROM settings WHERE key=? OR key LIKE ?`,
		previewManifestKey(previewID), previewManifestPageKeyPrefix(previewID)+"%"))
	require.Zero(t, count)
}

func TestAdminRunReceiptLookupByRunID(t *testing.T) {
	f := newCleanupFixture(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	sessionID := f.seedTask("lookup-task", "COMPLETED", false)
	turnID := "turn-lookup-task"
	f.seedMessage("lookup-msg", "lookup-task", sessionID, turnID, "tool_execute", shellPayload("lookup payload content"))
	f.seedCleanupJob("lookup-job", "lookup-task", `{"workspace_id":"ws-1","status":"done","debug":"`+strings.Repeat("d", 300)+`"}`)
	f.setTaskTimes("lookup-task", sessionID, turnID, now.AddDate(0, 0, -60))
	svc := startRunService(t, f, Options{PageRows: 10}, now)

	firstPreview, err := svc.Analyze(ctx, Selection{
		Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
		Categories: []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
	})
	require.NoError(t, err)
	require.Equal(t, "succeeded", waitAnalysis(t, svc, firstPreview, 10*time.Second).Last.State)
	first, err := svc.Run(ctx, RunRequest{PreviewID: firstPreview, RequestID: "lookup-run-1", BackupChoice: "skip"}, "admin")
	require.NoError(t, err)
	firstView := waitRun(t, svc, first.ID, 10*time.Second)
	require.Equal(t, "succeeded", firstView.State)

	secondPreview, err := svc.Analyze(ctx, Selection{
		Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
		Categories: []CategorySelection{{ID: CategoryCleanupJobs, Enabled: true}},
	})
	require.NoError(t, err)
	require.Equal(t, "succeeded", waitAnalysis(t, svc, secondPreview, 10*time.Second).Last.State)
	second, err := svc.Run(ctx, RunRequest{PreviewID: secondPreview, RequestID: "lookup-run-2", BackupChoice: "skip"}, "admin")
	require.NoError(t, err)
	secondView := waitRun(t, svc, second.ID, 10*time.Second)
	require.Equal(t, "succeeded", secondView.State)

	latest, err := svc.Get(ctx, true)
	require.NoError(t, err)
	require.NotNil(t, latest.Run)
	require.Equal(t, second.ID, latest.Run.ID)
	old, err := svc.GetRun(ctx, first.ID)
	require.NoError(t, err)
	require.NotNil(t, old.Run)
	require.Equal(t, first.ID, old.Run.ID)
	require.NotNil(t, old.RunLookup)
	require.True(t, old.RunLookup.Retained)
	require.Equal(t, first.ID, old.RunLookup.RunID)
	missing, err := svc.GetRun(ctx, "aged-out-run")
	require.NoError(t, err)
	require.Nil(t, missing.Run)
	require.NotNil(t, missing.RunLookup)
	require.False(t, missing.RunLookup.Retained)
	require.Equal(t, "aged-out-run", missing.RunLookup.RunID)
}

func TestHistoryOnlyAnalysisHonorsScope(t *testing.T) {
	f := newCleanupFixture(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	old := now.AddDate(0, 0, -45)
	completedSession := f.seedTask("history-completed", "COMPLETED", false)
	f.setTaskTimes("history-completed", completedSession, "turn-history-completed", old)
	openSession := f.seedTask("history-open", "TODO", false)
	f.setTaskTimes("history-open", openSession, "turn-history-open", old)
	f.seedHistoryCandidate("change-completed", "history-completed", completedSession, "turn-history-completed", 1200, 0, old)
	f.seedHistoryCandidate("change-open", "history-open", openSession, "turn-history-open", 900, 0, old)
	svc := startRunService(t, f, Options{PageRows: 10}, now)

	finished, err := svc.Analyze(ctx, Selection{
		Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
		Categories: []CategorySelection{{ID: CategoryHistoricalDiffs, Enabled: true}},
	})
	require.NoError(t, err)
	finishedStatus := waitAnalysis(t, svc, finished, 10*time.Second)
	require.Equal(t, "succeeded", finishedStatus.Last.State)
	require.Equal(t, int64(1), estimateRows(finishedStatus, CategoryHistoricalDiffs))
	require.Equal(t, int64(1), finishedStatus.Last.Checked)

	inactive, err := svc.Analyze(ctx, Selection{
		Scope: ScopeInactive, Age: Age{Value: 30, Unit: AgeUnitDays},
		Categories: []CategorySelection{{ID: CategoryHistoricalDiffs, Enabled: true}},
	})
	require.NoError(t, err)
	inactiveStatus := waitAnalysis(t, svc, inactive, 10*time.Second)
	require.Equal(t, "succeeded", inactiveStatus.Last.State)
	require.Equal(t, int64(2), estimateRows(inactiveStatus, CategoryHistoricalDiffs))
	require.Equal(t, int64(2), inactiveStatus.Last.Checked)
}

func TestUnifiedApplyRechecksEligibility(t *testing.T) {
	f := newCleanupFixture(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	protectedSession := f.seedTask("apply-protected", "COMPLETED", false)
	f.seedMessage("apply-protected-msg", "apply-protected", protectedSession, "turn-apply-protected", "tool_execute", shellPayload("protected payload content"))
	f.setTaskTimes("apply-protected", protectedSession, "turn-apply-protected", now.AddDate(0, 0, -60))
	controlSession := f.seedTask("apply-control", "COMPLETED", false)
	f.seedMessage("apply-control-msg", "apply-control", controlSession, "turn-apply-control", "tool_execute", shellPayload("control payload content"))
	f.setTaskTimes("apply-control", controlSession, "turn-apply-control", now.AddDate(0, 0, -60))
	svc := startRunService(t, f, Options{PageRows: 10}, now)
	previewID := approveToolSelection(t, svc, 30)
	manifest := loadPersistedManifest(t, f, previewID)
	var keys []string
	for _, page := range manifest.Pages {
		for _, item := range page.Items {
			keys = append(keys, item.Key)
		}
	}
	require.ElementsMatch(t, []string{"apply-protected-msg", "apply-control-msg"}, keys)
	_, err := f.pool.Writer().Exec(`UPDATE task_sessions SET state='RUNNING' WHERE id=?`, protectedSession)
	require.NoError(t, err)
	created, err := svc.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "eligibility-recheck", BackupChoice: "skip"}, "admin")
	require.NoError(t, err)
	view := waitRun(t, svc, created.ID, 10*time.Second)
	require.Equal(t, "succeeded", view.State)
	require.Equal(t, int64(1), view.AppliedRows)
	require.Equal(t, int64(1), view.Skipped["protected_tasks"])
	requireReduced(t, f, "apply-protected-msg", false)
	requireReduced(t, f, "apply-control-msg", true)
}
