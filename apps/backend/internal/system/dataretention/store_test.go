package dataretention

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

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

func validRunningCleanupRecord() record {
	policy := DefaultPolicy()
	policy.CleanupSnapshots.Enabled = true
	policy.Revision = 3
	startedAt := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	r := record{
		Status: Status{
			Policy:      policy,
			Supported:   true,
			Preparation: Preparation{State: stateReady, Choice: choiceSkip},
		},
		Version:          recordVersion,
		ApprovedRevision: policy.Revision,
		Progress: progress{
			SchemaVersion: 1,
			Phase:         TargetCleanupSnapshots,
			Revision:      policy.Revision,
			Started:       true,
		},
	}
	r.Operation = &Operation{
		ID:             "operation-1",
		Kind:           kindCleanup,
		State:          stateRunning,
		Targets:        []string{TargetCleanupSnapshots},
		Results:        map[string]*TargetResult{TargetCleanupSnapshots: {}},
		Cutoffs:        policy.cutoffs(startedAt),
		PolicyRevision: policy.Revision,
		StartedAt:      startedAt,
	}
	return r
}

// requireStoredPolicyReset checks that an unreadable record reads as the
// default record, every target off, and says it was reset.
func requireStoredPolicyReset(t *testing.T, s *Service) Status {
	t.Helper()
	status, err := s.Get(context.Background())
	require.NoError(t, err)
	require.True(t, status.StoredPolicyReset)
	expectedPolicy := DefaultPolicy()
	expectedPolicy.Revision = status.Policy.Revision
	require.Equal(t, expectedPolicy, status.Policy)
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
		"unknown policy key":   `{"version":1,"policy":{"cleanup_snapshots":{"enabled":false,"age":{"days":7}},"cleanup_jobs":{"enabled":true,"age":{"days":30}},"revision":0},"preparation":{"state":"none"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			s, d := testService(t, Options{})
			storeRaw(t, d, raw)
			requireStoredPolicyReset(t, s)
		})
	}
}

func TestUnreadableStoredOperationResetsToDefaults(t *testing.T) {
	mutations := []struct {
		name   string
		mutate func(*record)
	}{
		{
			name: "nil result",
			mutate: func(r *record) {
				r.Operation.Results[TargetCleanupSnapshots] = nil
			},
		},
		{
			name: "missing targets",
			mutate: func(r *record) {
				r.Operation.Targets = nil
			},
		},
		{
			name: "missing phase",
			mutate: func(r *record) {
				r.Progress.Phase = ""
			},
		},
		{
			name: "phase outside targets",
			mutate: func(r *record) {
				r.Progress.Phase = TargetMessages
			},
		},
		{
			name: "operation policy revision mismatch",
			mutate: func(r *record) {
				r.Operation.PolicyRevision--
			},
		},
		{
			name: "progress policy revision mismatch",
			mutate: func(r *record) {
				r.Progress.Revision--
			},
		},
		{
			name: "cutoff mismatch",
			mutate: func(r *record) {
				r.Operation.Cutoffs[TargetCleanupSnapshots] = r.Operation.Cutoffs[TargetCleanupSnapshots].Add(time.Hour)
			},
		},
		{
			name: "disabled target",
			mutate: func(r *record) {
				r.Policy.Messages.Enabled = true
				r.ApprovedRevision = r.Policy.Revision
			},
		},
	}
	for _, test := range mutations {
		t.Run(test.name, func(t *testing.T) {
			s, d := testService(t, Options{})
			r := validRunningCleanupRecord()
			test.mutate(&r)
			encoded, err := json.Marshal(r)
			require.NoError(t, err)
			storeRaw(t, d, string(encoded))
			requireStoredPolicyReset(t, s)
		})
	}
}

func TestUnreadableReadyBackupWithoutReceiptResetsToDefaults(t *testing.T) {
	r := defaultRecord()
	r.Policy.CleanupSnapshots.Enabled = true
	r.Policy.Revision = 3
	r.Preparation = Preparation{State: stateReady, Choice: choiceBackup}
	r.ApprovedRevision = r.Policy.Revision
	encoded, err := json.Marshal(r)
	require.NoError(t, err)
	_, err = decodeRecord(string(encoded))
	require.Error(t, err)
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
	storeRaw(t, d, olderShapeRecord)
	status := requireStoredPolicyReset(t, s)
	secondRead, err := s.Get(ctx)
	require.NoError(t, err)
	require.Equal(t, status.Policy.Revision, secondRead.Policy.Revision)

	saved, err := s.Save(ctx, Update{Policy: status.Policy})
	require.NoError(t, err)
	require.False(t, saved.StoredPolicyReset)
	require.Greater(t, saved.Policy.Revision, int64(1))
	stale := DefaultPolicy()
	stale.Revision = 1
	_, err = s.Save(ctx, Update{Policy: stale})
	require.EqualError(t, err, "conflict")

	status, err = s.Get(ctx)
	require.NoError(t, err)
	require.False(t, status.StoredPolicyReset)
	require.Equal(t, saved.Policy.Revision, status.Policy.Revision)
}
