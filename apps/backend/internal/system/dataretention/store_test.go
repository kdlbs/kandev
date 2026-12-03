package dataretention

import (
	"context"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
)

// olderShapeRecord is a record from an earlier draft of this feature: one
// global switch and two windows, armed with a skip choice. The current code
// cannot read it.
const olderShapeRecord = `{"version":1,"policy":{"enabled":true,"archived_age":{"days":30},` +
	`"cleanup_age":{"days":7},"revision":1},"supported":true,` +
	`"preparation":{"state":"ready","choice":"skip"},"approved_revision":1,"active":true,` +
	`"last_run":{"id":"op-1","kind":"cleanup","state":"succeeded","targets":["cleanup_snapshots"],` +
	`"policy_revision":1,"started_at":"2026-11-30T00:00:00Z"}}`

func storeRaw(t *testing.T, d *sqlx.DB, raw string) {
	t.Helper()
	_, err := d.Exec(`INSERT INTO settings(key,value) VALUES(?,?)`, settingsKey, raw)
	require.NoError(t, err)
}

func storedRaw(t *testing.T, d *sqlx.DB) string {
	t.Helper()
	var raw string
	require.NoError(t, d.Get(&raw, `SELECT value FROM settings WHERE key=?`, settingsKey))
	return raw
}

// requireStoredPolicyReset checks that an unreadable record reads as the
// default record, every target off, and says it was reset.
func requireStoredPolicyReset(t *testing.T, s *Service) Status {
	t.Helper()
	status, err := s.Get(context.Background())
	require.NoError(t, err)
	require.True(t, status.StoredPolicyReset)
	require.Equal(t, DefaultPolicy(), status.Policy)
	require.False(t, status.Active)
	require.Equal(t, stateNone, status.Preparation.State)
	require.Nil(t, status.Operation)
	require.Nil(t, status.LastRun)
	return status
}

func TestUnreadableStoredRecordResetsToDefaults(t *testing.T) {
	for name, raw := range map[string]string{
		"malformed JSON":       `{"version":1,"policy":`,
		"older shape":          olderShapeRecord,
		"unknown version":      `{"version":2,"policy":{"revision":0},"preparation":{"state":"none"}}`,
		"invalid operation":    `{"version":1,"policy":{"revision":0},"preparation":{"state":"none"},"operation":{"id":"op","kind":"other","state":"running"}}`,
		"invalid policy value": `{"version":1,"policy":{"cleanup_snapshots":{"enabled":true,"age":{"days":0}},"revision":0},"preparation":{"state":"none"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			s, d := testService(t, Options{})
			storeRaw(t, d, raw)
			requireStoredPolicyReset(t, s)
		})
	}
}

// TestUnreadableStoredRecordKeepsWorkerIdleUntilSaved covers the record of an
// earlier draft that had cleanup switched on: nothing is reduced while it is
// unreadable, a save replaces it, and the saved policy then runs normally.
func TestUnreadableStoredRecordKeepsWorkerIdleUntilSaved(t *testing.T) {
	ctx := context.Background()
	s, d := testService(t, Options{})
	snapshot := `{` + retentionSnapshotEvidence("task-a", "job-a") + `,"progress":"` + strings.Repeat("x", 4096) + `"}`
	insertJob(t, d, "job-a", "task-a", "succeeded", oldTime, snapshot, "cleanup")
	storeRaw(t, d, olderShapeRecord)

	for i := 0; i < 3; i++ {
		_, err := s.tick(ctx)
		require.NoError(t, err)
	}
	require.Equal(t, snapshot, snapshotOf(t, d, "job-a"))
	require.Equal(t, olderShapeRecord, storedRaw(t, d))
	status := requireStoredPolicyReset(t, s)

	saved, err := s.Save(ctx, enabledSnapshots(7, status.Policy.Revision, choiceSkip))
	require.NoError(t, err)
	require.False(t, saved.StoredPolicyReset)
	require.True(t, saved.Policy.CleanupSnapshots.Enabled)
	require.NotContains(t, storedRaw(t, d), "stored_policy_reset")
	_, err = decodeRecord(storedRaw(t, d))
	require.NoError(t, err)

	status = runTicks(t, s, lastRunEnded)
	require.False(t, status.StoredPolicyReset)
	require.Equal(t, stateSucceeded, status.LastRun.State)
	require.EqualValues(t, 1, status.LastRun.Results[TargetCleanupSnapshots].Reduced)
}

func TestSaveDisabledPolicyReplacesUnreadableRecord(t *testing.T) {
	ctx := context.Background()
	s, d := testService(t, Options{})
	storeRaw(t, d, `not json`)
	requireStoredPolicyReset(t, s)

	saved, err := s.Save(ctx, Update{Policy: DefaultPolicy()})
	require.NoError(t, err)
	require.False(t, saved.StoredPolicyReset)
	require.EqualValues(t, 1, saved.Policy.Revision)

	status, err := s.Get(ctx)
	require.NoError(t, err)
	require.False(t, status.StoredPolicyReset)
	require.EqualValues(t, 1, status.Policy.Revision)
}
