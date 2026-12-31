package cleanup

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/system/dataretention"
	"github.com/kandev/kandev/internal/system/toolretention"
	"github.com/kandev/kandev/internal/task/models"
)

func seedLegacyRecords(t *testing.T, f *cleanupFixture, toolRaw, archivedRaw string) {
	t.Helper()
	writer := f.pool.Writer()
	if toolRaw != "" {
		_, err := writer.Exec(writer.Rebind(`INSERT INTO settings(key,value,updated_at) VALUES(?,?,CURRENT_TIMESTAMP)`), legacyToolSettingsKey, toolRaw)
		require.NoError(t, err)
	}
	if archivedRaw != "" {
		_, err := writer.Exec(writer.Rebind(`INSERT INTO settings(key,value,updated_at) VALUES(?,?,CURRENT_TIMESTAMP)`), legacyArchivedSettingsKey, archivedRaw)
		require.NoError(t, err)
	}
}

const legacyToolRecordRaw = `{
  "version": 2,
  "policy": {"enabled": true, "age": {"value": 2, "unit": "weeks"}, "revision": 3},
  "preparation": {"state": "ready", "choice": "backup"},
  "approved_revision": 3,
  "receipt": "tool-receipt",
  "next_due_at": "2026-12-18T10:00:00Z",
  "operation": {"id": "legacy-op", "kind": "analysis", "state": "succeeded"}
}`

const legacyArchivedRecordRaw = `{
  "version": 1,
  "policy": {
    "cleanup_snapshots": {"enabled": true, "age": {"days": 7}},
    "message_metadata": {"enabled": true, "age": {"days": 14}},
    "revision": 5
  },
  "preparation": {"state": "ready", "choice": "skip"},
  "approved_revision": 5,
  "receipt": "",
  "next_due_at": "2026-12-18T11:00:00Z",
  "operation": {"id": "legacy-archived-op", "kind": "cleanup", "state": "succeeded"}
}`

// @covers AC-SYSTEM-PAGE-DATABASE-CLEANUP-004.1
func TestScheduleAdoption(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	ctx := context.Background()

	t.Run("preserve both legacy approvals and disarm legacy records", func(t *testing.T) {
		f := newCleanupFixture(t)
		seedLegacyRecords(t, f, legacyToolRecordRaw, legacyArchivedRecordRaw)
		svc := New(f.pool, Options{
			Candidates: repoPreviewAdapter{repo: f.tasks}, DatabasePath: f.path,
			HomeDir: filepath.Dir(f.path), Now: func() time.Time { return now },
		})
		require.NoError(t, svc.AdoptLegacy(ctx))
		require.NoError(t, svc.AdoptLegacy(ctx), "repeat upgrade is idempotent")
		status, err := svc.Get(ctx, true)
		require.NoError(t, err)
		require.NotNil(t, status.Adoption)
		require.True(t, status.Adoption.Adopted)
		require.Equal(t, "adopted", status.Adoption.Status)
		require.NotNil(t, status.Schedule)
		require.False(t, status.Schedule.Enabled, "new schedule defaults off")
		require.Len(t, status.Schedule.Rules, 2)

		toolRule := findRule(status.Schedule.Rules, legacyToolRuleID)
		require.NotNil(t, toolRule)
		require.Equal(t, ScopeInactive, toolRule.Scope)
		require.True(t, toolRule.Enabled)
		require.Equal(t, Age{Value: 2, Unit: AgeUnitWeeks}, toolRule.Age)
		require.Equal(t, "backup", toolRule.BackupChoice)
		require.Equal(t, "ready", toolRule.PreparationState)
		require.Equal(t, int64(3), toolRule.ApprovedRevision)
		require.Equal(t, int64(3), toolRule.PolicyRevision)
		require.Equal(t, time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC), *toolRule.NextDueAt)
		require.Len(t, toolRule.Categories, 2)
		for _, category := range toolRule.Categories {
			require.True(t, category.Enabled)
			require.Equal(t, Age{Value: 2, Unit: AgeUnitWeeks}, category.Age)
		}

		archivedRule := findRule(status.Schedule.Rules, legacyArchivedRuleID)
		require.NotNil(t, archivedRule)
		require.Equal(t, ScopeFinishedOrArchived, archivedRule.Scope)
		require.True(t, archivedRule.Enabled)
		require.Equal(t, "skip", archivedRule.BackupChoice)
		require.Equal(t, int64(5), archivedRule.ApprovedRevision)
		require.Equal(t, int64(5), archivedRule.PolicyRevision)
		require.Equal(t, time.Date(2026, 12, 18, 11, 0, 0, 0, time.UTC), *archivedRule.NextDueAt)
		require.Len(t, archivedRule.Categories, 2)
		snapshots := findCategory(archivedRule.Categories, CategoryCleanupJobs)
		require.NotNil(t, snapshots)
		require.True(t, snapshots.Enabled)
		require.Equal(t, Age{Value: 7, Unit: AgeUnitDays}, snapshots.Age)
		messages := findCategory(archivedRule.Categories, CategoryToolPayloads)
		require.NotNil(t, messages)
		require.True(t, messages.Enabled)
		require.Equal(t, Age{Value: 14, Unit: AgeUnitDays}, messages.Age)

		// Legacy records are disarmed transactionally after success.
		toolRaw := storedSetting(t, f, legacyToolSettingsKey)
		var toolStored map[string]any
		require.NoError(t, json.Unmarshal([]byte(toolRaw), &toolStored))
		require.False(t, toolStored["policy"].(map[string]any)["enabled"].(bool))
		require.Equal(t, "none", toolStored["preparation"].(map[string]any)["state"])
		require.NotContains(t, toolStored, "operation")
		archivedRaw := storedSetting(t, f, legacyArchivedSettingsKey)
		var archivedStored map[string]any
		require.NoError(t, json.Unmarshal([]byte(archivedRaw), &archivedStored))
		archivedPolicy := archivedStored["policy"].(map[string]any)
		require.False(t, archivedPolicy["cleanup_snapshots"].(map[string]any)["enabled"].(bool))
		require.False(t, archivedPolicy["message_metadata"].(map[string]any)["enabled"].(bool))
		require.Equal(t, "none", archivedStored["preparation"].(map[string]any)["state"])

		// Old services can still read status but refuse every write.
		toolSvc := toolretention.New(f.pool, toolretention.Options{
			Now: func() time.Time { return now }, AdoptionProbe: svc.IsAdopted,
		})
		toolStatus, err := toolSvc.Get(ctx)
		require.NoError(t, err)
		require.False(t, toolStatus.Policy.Enabled)
		_, err = toolSvc.Save(ctx, toolretention.Update{Enabled: true, Age: toolretention.Age{Value: 3, Unit: "months"}, Revision: toolStatus.Policy.Revision, BackupChoice: "skip"})
		require.ErrorContains(t, err, "cleanup_policy_adopted")
		_, err = toolSvc.Analyze(ctx, toolretention.Age{Value: 3, Unit: "months"})
		require.ErrorContains(t, err, "cleanup_policy_adopted")
		_, err = toolSvc.Run(ctx, toolStatus.Policy.Revision)
		require.ErrorContains(t, err, "cleanup_policy_adopted")
		_, err = toolSvc.Cancel(ctx, "operation")
		require.ErrorContains(t, err, "cleanup_policy_adopted")
		toolSvc.Start(ctx)
		time.Sleep(20 * time.Millisecond)
		toolSvc.Stop()
		afterTool, err := toolSvc.Get(ctx)
		require.NoError(t, err)
		require.Nil(t, afterTool.Operation)
		require.Nil(t, afterTool.LastRun)

		dataSvc := dataretention.New(f.pool, dataretention.Options{
			Now: func() time.Time { return now }, AdoptionProbe: svc.IsAdopted,
		})
		dataStatus, err := dataSvc.Get(ctx)
		require.NoError(t, err)
		require.False(t, dataStatus.Active)
		_, err = dataSvc.Save(ctx, dataretention.Update{Policy: dataretention.DefaultPolicy(), BackupChoice: "skip"})
		require.ErrorContains(t, err, "cleanup_policy_adopted")
		_, err = dataSvc.Analyze(ctx, dataretention.DefaultPolicy())
		require.ErrorContains(t, err, "cleanup_policy_adopted")
		_, err = dataSvc.Run(ctx, dataStatus.Policy.Revision)
		require.ErrorContains(t, err, "cleanup_policy_adopted")
		_, err = dataSvc.Cancel(ctx, "operation")
		require.ErrorContains(t, err, "cleanup_policy_adopted")
		_, err = dataSvc.CancelPreparation(ctx, dataStatus.Policy.Revision)
		require.ErrorContains(t, err, "cleanup_policy_adopted")

		// Overlapping due checks claim each preserved rule at most once.
		var wg sync.WaitGroup
		for i := 0; i < 12; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				require.NoError(t, svc.CheckSchedule(ctx))
			}()
		}
		wg.Wait()
		due, err := svc.Get(ctx, true)
		require.NoError(t, err)
		require.NotNil(t, due.Schedule)
		require.False(t, due.Schedule.Enabled, "preserved rules must not enable the new schedule")
		claimedTool := findRule(due.Schedule.Rules, legacyToolRuleID)
		require.NotNil(t, claimedTool)
		require.Equal(t, now.Add(24*time.Hour), *claimedTool.NextDueAt)
		require.Equal(t, "succeeded", claimedTool.LastOutcome)
		claimedArchived := findRule(due.Schedule.Rules, legacyArchivedRuleID)
		require.NotNil(t, claimedArchived)
		require.Equal(t, now.Add(24*time.Hour), *claimedArchived.NextDueAt)
		require.Equal(t, "succeeded", claimedArchived.LastOutcome)

		// One-time drafts never change the preserved schedule.
		beforeSchedule := *due.Schedule
		_, err = svc.Analyze(ctx, Selection{
			Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
			Categories: []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
		})
		require.NoError(t, err)
		afterDraft, err := svc.Get(ctx, true)
		require.NoError(t, err)
		require.Equal(t, beforeSchedule, *afterDraft.Schedule)

		// Reopening the database keeps ownership, rules and next due times.
		reopened := f.reopen()
		restarted := New(reopened.pool, Options{
			Candidates: repoPreviewAdapter{repo: reopened.tasks}, DatabasePath: reopened.path,
			HomeDir: filepath.Dir(reopened.path), Now: func() time.Time { return now },
		})
		restartedStatus, err := restarted.Get(ctx, true)
		require.NoError(t, err)
		require.True(t, restartedStatus.Adoption.Adopted)
		require.Equal(t, due.Adoption.AdoptedAt, restartedStatus.Adoption.AdoptedAt)
		require.NotNil(t, restartedStatus.Schedule)
		require.Equal(t, due.Schedule.Rules, restartedStatus.Schedule.Rules)
		require.Equal(t, due.Schedule.Revision, restartedStatus.Schedule.Revision)

		// Explicit replacement is revision checked and clears legacy rules.
		_, err = restarted.SaveSchedule(ctx, ScheduleUpdate{
			Revision: restartedStatus.Schedule.Revision + 1, Enabled: true,
			Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
			Categories:   []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
			BackupChoice: "skip",
		})
		require.ErrorContains(t, err, "conflict")
		saved, err := restarted.SaveSchedule(ctx, ScheduleUpdate{
			Revision: restartedStatus.Schedule.Revision, Enabled: true,
			Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
			Categories:   []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
			BackupChoice: "skip",
		})
		require.NoError(t, err)
		require.True(t, saved.Enabled)
		require.Empty(t, saved.Rules)
		require.True(t, saved.Replaced)
		require.Equal(t, "ready", saved.PreparationState)
		require.Equal(t, now.Add(24*time.Hour), *saved.NextDueAt)
	})

	t.Run("disabled installation adopts with new schedule off", func(t *testing.T) {
		f := newCleanupFixture(t)
		svc := New(f.pool, Options{
			Candidates: repoPreviewAdapter{repo: f.tasks}, DatabasePath: f.path,
			HomeDir: filepath.Dir(f.path), Now: func() time.Time { return now },
		})
		require.NoError(t, svc.AdoptLegacy(ctx))
		status, err := svc.Get(ctx, true)
		require.NoError(t, err)
		require.True(t, status.Adoption.Adopted)
		require.Empty(t, status.Schedule.Rules)
		require.False(t, status.Schedule.Enabled)
		require.Equal(t, "none", status.Schedule.PreparationState)
	})

	t.Run("ambiguous legacy state blocks adoption and keeps records", func(t *testing.T) {
		f := newCleanupFixture(t)
		interrupted := `{"version":2,"policy":{"enabled":true,"age":{"value":3,"unit":"months"},"revision":1},"preparation":{"state":"running","choice":"backup"},"approved_revision":1,"receipt":""}`
		seedLegacyRecords(t, f, interrupted, "")
		svc := New(f.pool, Options{
			Candidates: repoPreviewAdapter{repo: f.tasks}, DatabasePath: f.path,
			HomeDir: filepath.Dir(f.path), Now: func() time.Time { return now },
		})
		err := svc.AdoptLegacy(ctx)
		require.ErrorIs(t, err, ErrAdoptionBlocked)
		require.ErrorContains(t, err, "legacy_preparation_running")
		status, err := svc.Get(ctx, true)
		require.NoError(t, err)
		require.NotNil(t, status.Adoption)
		require.False(t, status.Adoption.Adopted)
		require.Equal(t, "blocked", status.Adoption.Status)
		require.Equal(t, "legacy_preparation_running", status.Adoption.Reason)
		require.Equal(t, interrupted, storedSetting(t, f, legacyToolSettingsKey))

		// Once the legacy interruption is resolved, adoption succeeds and
		// preserves the failed/missing approval as disabled.
		repaired := `{"version":2,"policy":{"enabled":false,"age":{"value":3,"unit":"months"},"revision":1},"preparation":{"state":"failed","choice":"backup","error":"backup_interrupted"},"approved_revision":0,"receipt":""}`
		_, err = f.pool.Writer().Exec(f.pool.Writer().Rebind(`UPDATE settings SET value=? WHERE key=?`), repaired, legacyToolSettingsKey)
		require.NoError(t, err)
		require.NoError(t, svc.AdoptLegacy(ctx))
		adopted, err := svc.Get(ctx, true)
		require.NoError(t, err)
		require.True(t, adopted.Adoption.Adopted)
		require.Len(t, adopted.Schedule.Rules, 1)
		require.False(t, adopted.Schedule.Rules[0].Enabled)
		require.Equal(t, Age{Value: 3, Unit: AgeUnitMonths}, adopted.Schedule.Rules[0].Age)
	})

	t.Run("active legacy operation blocks adoption", func(t *testing.T) {
		f := newCleanupFixture(t)
		runningTool := `{"version":2,"policy":{"enabled":true,"age":{"value":3,"unit":"months"},"revision":1},"preparation":{"state":"ready","choice":"skip"},"approved_revision":1,"receipt":"","operation":{"id":"op-1","kind":"cleanup","state":"running"}}`
		seedLegacyRecords(t, f, runningTool, "")
		svc := New(f.pool, Options{
			Candidates: repoPreviewAdapter{repo: f.tasks}, DatabasePath: f.path,
			HomeDir: filepath.Dir(f.path), Now: func() time.Time { return now },
		})
		err := svc.AdoptLegacy(ctx)
		require.True(t, errors.Is(err, ErrAdoptionBlocked))
		status, err := svc.Get(ctx, true)
		require.NoError(t, err)
		require.Equal(t, "legacy_operation_active", status.Adoption.Reason)
	})

	t.Run("new schedule defaults off and validates updates", func(t *testing.T) {
		f := newCleanupFixture(t)
		svc := New(f.pool, Options{
			Candidates: repoPreviewAdapter{repo: f.tasks}, DatabasePath: f.path,
			HomeDir: filepath.Dir(f.path), Now: func() time.Time { return now },
		})
		initial, err := svc.Get(ctx, true)
		require.NoError(t, err)
		require.Nil(t, initial.Schedule)
		disabled, err := svc.SaveSchedule(ctx, ScheduleUpdate{Revision: 0, Enabled: false})
		require.NoError(t, err)
		require.False(t, disabled.Enabled)
		require.Equal(t, int64(1), disabled.Revision)
		_, err = svc.SaveSchedule(ctx, ScheduleUpdate{
			Revision: 1, Enabled: true, Scope: ScopeFinishedOrArchived,
			Age: Age{Value: 30, Unit: AgeUnitDays}, BackupChoice: "backup",
			Categories: []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
		})
		require.NoError(t, err)
		_, err = svc.SaveSchedule(ctx, ScheduleUpdate{
			Revision: 1, Enabled: true, Scope: ScopeFinishedOrArchived,
			Age:        Age{Value: 30, Unit: AgeUnitDays},
			Categories: []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
		})
		require.ErrorContains(t, err, "backup_choice_required")
	})
}

// @covers AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.4
func TestScheduleKeepsApprovedRemovalRules(t *testing.T) {
	ctx := context.Background()
	baseNow := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	t.Run("legacy and unversioned rules keep GitHub results until resaved", func(t *testing.T) {
		f := newCleanupFixture(t)
		seedLegacyRecords(t, f, legacyToolRecordRaw, "")
		sessionID := f.seedTask("schedule-github", "COMPLETED", false)
		metadata := githubResultMetadata("codex_apps/github.list_issues", githubResultOutput("schedule-secret", nil))
		original := mustJSON(t, seededMetadata("schedule-github-msg", metadata))
		f.seedMessage("schedule-github-msg", "schedule-github", sessionID, "turn-schedule-github", "tool_call", metadata)
		f.setTaskTimes("schedule-github", sessionID, "turn-schedule-github", baseNow.AddDate(0, 0, -60))
		now := baseNow
		svc := New(f.pool, Options{
			Candidates: repoPreviewAdapter{repo: f.tasks}, DatabasePath: f.path,
			HomeDir: filepath.Dir(f.path), Now: func() time.Time { return now },
			PageRows: 10, RunStepDelay: time.Millisecond,
		})
		require.NoError(t, svc.AdoptLegacy(ctx))
		_, err := svc.change(ctx, func(r *record, _ *sqlx.Tx) error {
			schedule := r.Schedule
			if schedule == nil {
				return errors.New("missing_schedule")
			}
			schedule.Revision = 1
			schedule.Enabled = true
			schedule.Scope = ScopeFinishedOrArchived
			schedule.Age = Age{Value: 30, Unit: AgeUnitDays}
			schedule.Categories = []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}}
			schedule.BackupChoice = backupChoiceSkip
			schedule.PreparationState = preparationReady
			schedule.ApprovedRevision = schedule.Revision
			due := now.Add(-time.Hour)
			schedule.NextDueAt = &due
			schedule.RuleSetVersion = 0
			return nil
		})
		require.NoError(t, err)
		scheduleRecord := runScheduleTicks(t, ctx, svc, 80, func(r record) bool {
			if r.ActiveRun != nil || r.Schedule == nil || r.Schedule.LastOutcome != "succeeded" {
				return false
			}
			return len(r.Schedule.Rules) == 1 && r.Schedule.Rules[0].LastOutcome == "succeeded"
		})
		require.Zero(t, scheduleRecord.Schedule.RuleSetVersion)
		require.Equal(t, original, f.messageMetadata("schedule-github-msg"))

		previewID, err := svc.Analyze(ctx, Selection{
			Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
			Categories: []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
		})
		require.NoError(t, err)
		_, err = svc.change(ctx, func(r *record, _ *sqlx.Tx) error {
			if r.Operation == nil || r.Operation.ID != previewID {
				return errors.New("missing_operation")
			}
			r.Operation.Selection.RuleSetVersion = int(models.ToolPayloadRuleSetV1)
			return nil
		})
		require.NoError(t, err)
		runScheduleTicks(t, ctx, svc, 80, func(r record) bool {
			return r.Operation != nil && r.Operation.ID == previewID && r.Operation.State != stateRunning
		})
		status, err := svc.Get(ctx, true)
		require.NoError(t, err)
		require.Equal(t, "succeeded", status.Last.State)
		require.True(t, status.Last.Stale)
		require.True(t, status.PreviewStale)
		require.Equal(t, int64(0), estimateRows(status, CategoryToolPayloads))
		_, err = svc.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "old-estimate", BackupChoice: "skip"}, "admin")
		require.ErrorContains(t, err, "stale_preview")

		saved, err := svc.SaveSchedule(ctx, ScheduleUpdate{
			Revision: 1, Enabled: true, Scope: ScopeFinishedOrArchived,
			Age:          Age{Value: 30, Unit: AgeUnitDays},
			Categories:   []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
			BackupChoice: backupChoiceSkip,
		})
		require.NoError(t, err)
		require.NotNil(t, saved.NextDueAt)
		persisted, err := readRecord(ctx, svc.pool.Reader())
		require.NoError(t, err)
		require.Equal(t, int(models.CurrentToolPayloadRuleSet), persisted.Schedule.RuleSetVersion)
		previousRunID := ""
		if persisted.LastRun != nil {
			previousRunID = persisted.LastRun.ID
		}
		now = saved.NextDueAt.Add(time.Minute)
		scheduleRecord = runScheduleTicks(t, ctx, svc, 80, func(r record) bool {
			if r.ActiveRun != nil || r.LastRun == nil || r.LastRun.ID == previousRunID {
				return false
			}
			return r.Schedule != nil && r.Schedule.LastOutcome == "succeeded"
		})
		require.Equal(t, "succeeded", scheduleRecord.LastRun.State)
		require.Equal(t, int64(1), scheduleRecord.LastRun.AppliedRows)
		raw := f.messageMetadata("schedule-github-msg")
		require.Contains(t, raw, "payload_retention")
		require.NotContains(t, raw, "schedule-secret")
		requireGitHubToolIdentity(t, raw, "codex_apps/github.list_issues")
	})
}

// @covers AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.4
func TestSelectionDigestIncludesRuleSetVersion(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	selection := Selection{
		Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
		Categories: []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
	}
	current, err := NormalizeSelection(selection, now)
	require.NoError(t, err)
	require.Equal(t, int(models.CurrentToolPayloadRuleSet), current.RuleSetVersion)
	require.Equal(t, selectionDigest(current), current.Digest)

	legacy, err := selectionFromNewSchedule(&ScheduleState{
		Scope: selection.Scope, Age: selection.Age, Categories: selection.Categories,
		RuleSetVersion: 0,
	}, now)
	require.NoError(t, err)
	require.Equal(t, int(models.ToolPayloadRuleSetV1), legacy.RuleSetVersion)
	require.Equal(t, selectionDigest(legacy), legacy.Digest)
	require.NotEqual(t, current.Digest, legacy.Digest)

	saved, err := selectionFromNewSchedule(&ScheduleState{
		Scope: selection.Scope, Age: selection.Age, Categories: selection.Categories,
		RuleSetVersion: int(models.ToolPayloadRuleSetV2),
	}, now)
	require.NoError(t, err)
	require.Equal(t, current.Digest, saved.Digest)

	legacyRule := &ScheduleRule{
		Scope: selection.Scope, Age: selection.Age,
		Categories:     []CategorySchedule{{ID: CategoryToolPayloads, Enabled: true, Age: selection.Age}},
		RuleSetVersion: 0,
	}
	ruleSelection, err := selectionFromLegacyRule(legacyRule, now)
	require.NoError(t, err)
	require.Equal(t, int(models.ToolPayloadRuleSetV1), ruleSelection.RuleSetVersion)
	require.Equal(t, selectionDigest(ruleSelection), ruleSelection.Digest)
	require.NotEqual(t, current.Digest, ruleSelection.Digest)
}

func runScheduleTicks(t *testing.T, ctx context.Context, svc *Service, maxTicks int, done func(record) bool) record {
	t.Helper()
	for i := 0; i < maxTicks; i++ {
		require.NoError(t, svc.tick(ctx))
		r, err := readRecord(ctx, svc.pool.Reader())
		require.NoError(t, err)
		if done(r) {
			return r
		}
	}
	t.Fatal("cleanup schedule did not reach the expected state")
	return record{}
}

func storedSetting(t *testing.T, f *cleanupFixture, key string) string {
	t.Helper()
	var raw string
	require.NoError(t, f.pool.Reader().Get(&raw, `SELECT value FROM settings WHERE key=?`, key))
	return raw
}

func findRule(rules []ScheduleRuleView, id string) *ScheduleRuleView {
	for index := range rules {
		if rules[index].ID == id {
			return &rules[index]
		}
	}
	return nil
}

func findCategory(categories []CategorySchedule, id string) *CategorySchedule {
	for index := range categories {
		if categories[index].ID == id {
			return &categories[index]
		}
	}
	return nil
}
