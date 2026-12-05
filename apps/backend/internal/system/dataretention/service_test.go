package dataretention

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"

	"github.com/kandev/kandev/internal/db"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
)

func TestMain(m *testing.M) { goleak.VerifyTestMain(m) }

const oldTime = "2000-01-01T00:00:00Z"

func testService(t *testing.T, opts Options) (*Service, *sqlx.DB) {
	t.Helper()
	d, err := sqlx.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	d.SetMaxOpenConns(1)
	t.Cleanup(func() { require.NoError(t, d.Close()) })
	for _, ddl := range []string{
		`CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL, updated_at TEXT NOT NULL DEFAULT '')`,
		`CREATE TABLE task_resource_cleanup_jobs (id TEXT PRIMARY KEY, task_id TEXT NOT NULL DEFAULT '', state TEXT NOT NULL DEFAULT '',
			 completed_at TEXT, resource_snapshot TEXT, workspace_protection TEXT NOT NULL DEFAULT 'unclassified',
			 created_at TEXT NOT NULL DEFAULT '2000-01-01T00:00:00Z')`,
		`CREATE TABLE tasks (id TEXT PRIMARY KEY, state TEXT NOT NULL DEFAULT '', archived_at TEXT)`,
		`CREATE TABLE task_session_messages (id TEXT PRIMARY KEY, task_session_id TEXT, metadata TEXT)`,
	} {
		_, err = d.Exec(ddl)
		require.NoError(t, err)
	}
	return New(db.NewPool(d, d), opts), d
}

func insertJob(t *testing.T, d *sqlx.DB, id, task, state, completed, snapshot, protection string) {
	t.Helper()
	_, err := d.Exec(`INSERT INTO task_resource_cleanup_jobs(id,task_id,state,completed_at,resource_snapshot,workspace_protection) VALUES(?,?,?,?,?,?)`,
		id, task, state, completed, snapshot, protection)
	require.NoError(t, err)
}

func snapshotOf(t *testing.T, d *sqlx.DB, id string) string {
	t.Helper()
	var snapshot string
	require.NoError(t, d.Get(&snapshot, `SELECT resource_snapshot FROM task_resource_cleanup_jobs WHERE id=?`, id))
	return snapshot
}

func enabledSnapshots(days int, revision int64, choice string) Update {
	policy := DefaultPolicy()
	policy.CleanupSnapshots = TargetPolicy{Enabled: true, Age: Age{Days: days}}
	policy.Revision = revision
	return Update{Policy: policy, BackupChoice: choice}
}

// runTicks drives the worker synchronously until the condition holds.
func runTicks(t *testing.T, s *Service, done func(Status) bool) Status {
	t.Helper()
	ctx := context.Background()
	for i := 0; i < 50; i++ {
		status, err := s.Get(ctx)
		require.NoError(t, err)
		if done(status) {
			return status
		}
		_, err = s.tick(ctx)
		require.NoError(t, err)
	}
	t.Fatal("worker did not settle")
	return Status{}
}

func lastRunEnded(s Status) bool { return s.LastRun != nil && s.LastRun.State != stateRunning }

func retentionSnapshotEvidence(taskID, cleanupJobID string) string {
	return `"archive_source_manifest":[{"task_id":"` + taskID + `","cleanup_job_id":"` + cleanupJobID + `","worktree_id":"w1","repository_id":"repo-1"}],` +
		`"workspace_id":"ws-1","worktrees":[{"id":"w1","task_id":"` + taskID + `","repository_id":"repo-1"}]`
}

func TestDefaultPolicyIsDisabled(t *testing.T) {
	s, _ := testService(t, Options{})
	status, err := s.Get(context.Background())
	require.NoError(t, err)
	require.False(t, status.Policy.CleanupSnapshots.Enabled)
	require.Equal(t, 7, status.Policy.CleanupSnapshots.Age.Days)
	require.False(t, status.Active)
}

func TestReadRecordDefaultsMissingCleanupSnapshotTarget(t *testing.T) {
	s, d := testService(t, Options{})
	_, err := d.Exec(`INSERT INTO settings(key,value) VALUES(?,?)`, settingsKey,
		`{"version":1,"policy":{"revision":0},"preparation":{"state":"none"}}`)
	require.NoError(t, err)

	status, err := s.Get(context.Background())
	require.NoError(t, err)
	require.False(t, status.Policy.CleanupSnapshots.Enabled)
	require.Equal(t, defaultCleanupSnapshotDays, status.Policy.CleanupSnapshots.Age.Days)
}

func TestReadRecordDefaultsMessageMetadataForLegacyPolicy(t *testing.T) {
	s, d := testService(t, Options{})
	_, err := d.Exec(`INSERT INTO settings(key,value) VALUES(?,?)`, settingsKey,
		`{"version":1,"policy":{"cleanup_snapshots":{"enabled":false,"age":{"days":7}},"revision":0},"preparation":{"state":"none"}}`)
	require.NoError(t, err)

	status, err := s.Get(context.Background())
	require.NoError(t, err)
	require.False(t, status.Policy.Messages.Enabled)
	require.Equal(t, defaultMessageDays, status.Policy.Messages.Age.Days)
}

func TestReadRecordResetsNullCleanupSnapshotTarget(t *testing.T) {
	s, d := testService(t, Options{})
	_, err := d.Exec(`INSERT INTO settings(key,value) VALUES(?,?)`, settingsKey,
		`{"version":1,"policy":{"cleanup_snapshots":null,"revision":0},"preparation":{"state":"none"}}`)
	require.NoError(t, err)

	requireStoredPolicyReset(t, s)
}

func TestReadRecordResetsPartialStoredTarget(t *testing.T) {
	s, d := testService(t, Options{})
	_, err := d.Exec(`INSERT INTO settings(key,value) VALUES(?,?)`, settingsKey,
		`{"version":1,"policy":{"cleanup_snapshots":{"enabled":false},"revision":0},"preparation":{"state":"none"}}`)
	require.NoError(t, err)

	requireStoredPolicyReset(t, s)
}

func TestPreparationReportsTerminalBeforeCleanupOperation(t *testing.T) {
	for _, choice := range []string{choiceSkip, choiceBackup} {
		t.Run(choice, func(t *testing.T) {
			var reports []Operation
			backups := 0
			s, _ := testService(t, Options{
				CreateBackup: func(context.Context) (string, error) {
					backups++
					return "backup-receipt", nil
				},
				Report: func(_ context.Context, op *Operation) {
					reports = append(reports, *op)
				},
			})
			_, err := s.Save(context.Background(), enabledSnapshots(7, 0, choice))
			require.NoError(t, err)
			_, err = s.tick(context.Background())
			require.NoError(t, err)

			require.Len(t, reports, 3)
			require.Equal(t, stateRunning, reports[0].State)
			require.Equal(t, reports[0].ID, reports[1].ID)
			require.Equal(t, stateSucceeded, reports[1].State)
			require.NotEqual(t, reports[1].ID, reports[2].ID)
			require.Equal(t, stateRunning, reports[2].State)
			if choice == choiceBackup {
				require.Equal(t, 1, backups)
			} else {
				require.Zero(t, backups)
			}
		})
	}
}

func TestStalePreparationTickDoesNotStartNewerRevision(t *testing.T) {
	s, _ := testService(t, Options{})
	ctx := context.Background()
	_, err := s.Save(ctx, enabledSnapshots(7, 0, choiceSkip))
	require.NoError(t, err)
	observed, err := readRecord(ctx, s.pool.Reader())
	require.NoError(t, err)
	require.EqualValues(t, 1, observed.Policy.Revision)

	_, err = s.Save(ctx, enabledSnapshots(7, observed.Policy.Revision, choiceSkip))
	require.NoError(t, err)

	// This call represents the old tick after the newer pending revision commits.
	err = s.stepPreparation(ctx, ctx, observed.Policy.Revision)
	require.NoError(t, err)
	current, err := s.Get(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 2, current.Policy.Revision)
	require.Equal(t, statePending, current.Preparation.State)
	require.Nil(t, current.LastRun)
}

func TestSuccessfulBackupPersistsWhenWorkerStops(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	s, _ := testService(t, Options{CreateBackup: func(context.Context) (string, error) {
		stop()
		return "backup-receipt", nil
	}})
	_, err := s.Save(context.Background(), enabledSnapshots(7, 0, choiceBackup))
	require.NoError(t, err)

	_, err = s.tick(ctx)

	require.NoError(t, err)
	status, err := s.Get(context.Background())
	require.NoError(t, err)
	require.Equal(t, stateReady, status.Preparation.State)
	require.True(t, status.Active)
	stored, err := readRecord(context.Background(), s.pool.Reader())
	require.NoError(t, err)
	require.Equal(t, "backup-receipt", stored.Receipt)
}

func TestRunAndCancelOperationLifecycle(t *testing.T) {
	ctx := context.Background()
	s, _ := testService(t, Options{})
	_, err := s.Save(ctx, enabledSnapshots(7, 0, choiceSkip))
	require.NoError(t, err)
	status := runTicks(t, s, lastRunEnded)
	require.True(t, status.Active)

	_, err = s.Run(ctx, status.Policy.Revision-1)
	require.EqualError(t, err, "conflict")
	id, err := s.Run(ctx, status.Policy.Revision)
	require.NoError(t, err)
	require.NotEmpty(t, id)
	_, err = s.Run(ctx, status.Policy.Revision)
	require.EqualError(t, err, "busy")
	_, err = s.Cancel(ctx, "missing")
	require.EqualError(t, err, "not_found")

	status, err = s.Cancel(ctx, id)
	require.NoError(t, err)
	require.Equal(t, id, status.Operation.ID)
	require.Equal(t, stateCancelled, status.Operation.State)
	require.Empty(t, status.Operation.Error)
	_, err = s.Cancel(ctx, id)
	require.EqualError(t, err, "conflict")
}

func TestCancelDuringRunningAnalysis(t *testing.T) {
	ctx := context.Background()
	s, _ := testService(t, Options{})
	id, err := s.Analyze(ctx, DefaultPolicy())
	require.NoError(t, err)

	status, err := s.Cancel(ctx, id)
	require.NoError(t, err)
	require.Equal(t, id, status.Operation.ID)
	require.Equal(t, stateCancelled, status.Operation.State)
	require.Empty(t, status.Operation.Error)
	require.NotNil(t, status.LastAnalysis)
	require.Equal(t, stateCancelled, status.LastAnalysis.State)
	require.Empty(t, status.LastAnalysis.Error)
}

func TestSavingPolicyCancelsAnalysisWithoutFailureCode(t *testing.T) {
	ctx := context.Background()
	s, _ := testService(t, Options{})
	_, err := s.Save(ctx, enabledSnapshots(7, 0, choiceSkip))
	require.NoError(t, err)
	status := runTicks(t, s, lastRunEnded)
	_, err = s.Analyze(ctx, status.Policy)
	require.NoError(t, err)

	disabled := DefaultPolicy()
	disabled.Revision = status.Policy.Revision
	status, err = s.Save(ctx, Update{Policy: disabled})
	require.NoError(t, err)
	require.Equal(t, stateCancelled, status.Operation.State)
	require.Empty(t, status.Operation.Error)
}

func TestCleanupPassReducesOnlyEligibleSnapshots(t *testing.T) {
	s, d := testService(t, Options{})
	operational := strings.Repeat("x", 4096)
	eligible := `{` + retentionSnapshotEvidence("task-a", "job-a") + `,"progress":"` + operational + `"}`
	protected := `{` + retentionSnapshotEvidence("task-b", "job-b") + `,"progress":"kept"}`
	running := `{` + retentionSnapshotEvidence("task-c", "job-c") + `,"progress":"kept"}`
	future := `{` + retentionSnapshotEvidence("task-d", "job-d") + `,"progress":"kept"}`
	insertJob(t, d, "job-a", "task-a", "succeeded", oldTime, eligible, "cleanup")
	insertJob(t, d, "job-b", "task-b", "succeeded", oldTime, protected, "retain")
	insertJob(t, d, "job-c", "task-c", "running", oldTime, running, "cleanup")
	insertJob(t, d, "job-d", "task-d", "succeeded", time.Now().UTC().Format(time.RFC3339), future, "cleanup")

	_, err := s.Save(context.Background(), enabledSnapshots(7, 0, choiceSkip))
	require.NoError(t, err)
	status := runTicks(t, s, lastRunEnded)
	require.True(t, status.Active)
	require.Equal(t, stateSucceeded, status.LastRun.State)
	require.Equal(t, []string{TargetCleanupSnapshots}, status.LastRun.Targets)
	result := status.LastRun.Results[TargetCleanupSnapshots]
	require.EqualValues(t, 1, result.Reduced)
	require.EqualValues(t, 1, result.Skipped[skipProtected])
	require.True(t, result.Complete)
	require.Positive(t, result.Bytes)

	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(snapshotOf(t, d, "job-a")), &fields))
	require.Equal(t, `[{"task_id":"task-a","cleanup_job_id":"job-a","worktree_id":"w1","repository_id":"repo-1"}]`, string(fields["archive_source_manifest"]))
	require.Equal(t, `"ws-1"`, string(fields["workspace_id"]))
	require.Equal(t, `[{"id":"w1","task_id":"task-a","repository_id":"repo-1"}]`, string(fields["worktrees"]))
	require.NotContains(t, fields, "progress")
	var marker struct {
		RemovedFields []string `json:"removed_fields"`
	}
	require.NoError(t, json.Unmarshal(fields["snapshot_reduced"], &marker))
	require.Equal(t, []string{"progress"}, marker.RemovedFields)
	for _, row := range []struct{ id, snapshot string }{{"job-b", protected}, {"job-c", running}, {"job-d", future}} {
		require.Equal(t, row.snapshot, snapshotOf(t, d, row.id), row.id)
	}
	require.NotNil(t, status.NextDueAt)
}

func TestReduceCleanupJobSkipsRowRemovedBeforeSizeRead(t *testing.T) {
	s, d := testService(t, Options{})
	r := record{Status: Status{Operation: &Operation{Results: map[string]*TargetResult{}}}}
	r.Progress.Job = "removed"

	deferred, err := s.reduceCleanupJob(context.Background(), d, &r, &batch{started: time.Now()})
	require.NoError(t, err)
	require.False(t, deferred)
	require.EqualValues(t, 1, r.Operation.Results[TargetCleanupSnapshots].Skipped[skipChanged])
	require.Equal(t, "removed", r.Progress.JobAfter)
	require.Empty(t, r.Progress.Job)
}

func TestFailActiveLogsWhenFailureCannotBeSaved(t *testing.T) {
	var logged []error
	s, d := testService(t, Options{Log: func(_ context.Context, _ string, err error) { logged = append(logged, err) }})
	r := validRunningCleanupRecord()
	r.Operation.ID = "op"
	encoded, err := json.Marshal(r)
	require.NoError(t, err)
	_, err = d.Exec(`INSERT INTO settings(key,value) VALUES(?,?)`, settingsKey, string(encoded))
	require.NoError(t, err)
	_, err = d.Exec(`CREATE TRIGGER retention_write_failure BEFORE UPDATE ON settings
	 WHEN OLD.key='archived_data_retention' BEGIN SELECT RAISE(ABORT,'write blocked'); END`)
	require.NoError(t, err)

	cause := errors.New("scan failed")
	s.failActive(context.Background(), "op", cause)
	require.Len(t, logged, 1)
	require.ErrorIs(t, logged[0], cause)
	require.Contains(t, logged[0].Error(), "write blocked")
}

func TestAnalysisMeasuresDisabledTargetWithoutWriting(t *testing.T) {
	s, d := testService(t, Options{})
	original := `{` + retentionSnapshotEvidence("task-a", "job-a") + `,"progress":"` + strings.Repeat("x", 2048) + `"}`
	insertJob(t, d, "job-a", "task-a", "succeeded", oldTime, original, "cleanup")

	draft := DefaultPolicy()
	_, err := s.Analyze(context.Background(), draft)
	require.NoError(t, err)
	status := runTicks(t, s, func(s Status) bool { return s.LastAnalysis != nil })
	require.Equal(t, stateSucceeded, status.LastAnalysis.State)
	result := status.LastAnalysis.Results[TargetCleanupSnapshots]
	require.EqualValues(t, 1, result.Eligible)
	require.Zero(t, result.Reduced)
	require.Positive(t, result.Bytes)
	require.Equal(t, original, snapshotOf(t, d, "job-a"))
	require.False(t, status.Policy.CleanupSnapshots.Enabled)
}

func TestPolicyChangesNeedChoiceOnlyWhenTheyRemoveDataSooner(t *testing.T) {
	s, _ := testService(t, Options{})
	ctx := context.Background()

	_, err := s.Save(ctx, enabledSnapshots(7, 0, ""))
	require.EqualError(t, err, "backup_choice_required")
	_, err = s.Save(ctx, enabledSnapshots(7, 0, choiceSkip))
	require.NoError(t, err)
	status := runTicks(t, s, lastRunEnded)
	require.True(t, status.Active)

	// A longer window removes nothing sooner and stays armed without a choice.
	status, err = s.Save(ctx, enabledSnapshots(30, status.Policy.Revision, ""))
	require.NoError(t, err)
	require.True(t, status.Active)
	require.Equal(t, stateReady, status.Preparation.State)

	// An equal window does not widen the policy and keeps it armed.
	status, err = s.Save(ctx, enabledSnapshots(30, status.Policy.Revision, ""))
	require.NoError(t, err)
	require.True(t, status.Active)

	// A shorter window needs a fresh choice and disarms until it is satisfied.
	_, err = s.Save(ctx, enabledSnapshots(3, status.Policy.Revision, ""))
	require.EqualError(t, err, "backup_choice_required")
	status, err = s.Save(ctx, enabledSnapshots(3, status.Policy.Revision, choiceSkip))
	require.NoError(t, err)
	require.False(t, status.Active)
	require.Equal(t, statePending, status.Preparation.State)

	// Turning the target off disarms and clears the preparation.
	off := enabledSnapshots(3, status.Policy.Revision, "")
	off.CleanupSnapshots.Enabled = false
	status, err = s.Save(ctx, off)
	require.NoError(t, err)
	require.False(t, status.Active)
	require.Equal(t, stateNone, status.Preparation.State)
	require.Nil(t, status.NextDueAt)

	// Changes to a disabled policy still need no choice.
	off.Revision = status.Policy.Revision
	off.CleanupSnapshots.Age.Days = 30
	status, err = s.Save(ctx, off)
	require.NoError(t, err)
	require.False(t, status.Active)
	require.Equal(t, stateNone, status.Preparation.State)

	_, err = s.Save(ctx, enabledSnapshots(3, 0, choiceSkip))
	require.EqualError(t, err, "conflict")
}

func TestFailedBackupLeavesSwitchUnarmed(t *testing.T) {
	s, d := testService(t, Options{
		CreateBackup: func(context.Context) (string, error) { return "", errors.New("disk full") },
	})
	ctx := context.Background()
	original := `{` + retentionSnapshotEvidence("task-a", "job-a") + `,"progress":"` + strings.Repeat("x", 512) + `"}`
	insertJob(t, d, "job-a", "task-a", "succeeded", oldTime, original, "cleanup")
	_, err := s.Save(ctx, enabledSnapshots(7, 0, choiceBackup))
	require.NoError(t, err)
	_, err = s.tick(ctx)
	require.EqualError(t, err, "backup_failed")

	status, err := s.Get(ctx)
	require.NoError(t, err)
	require.Equal(t, stateFailed, status.Preparation.State)
	require.True(t, status.Policy.CleanupSnapshots.Enabled, "the saved switch keeps the administrator's choice")
	require.False(t, status.Active)
	_, err = s.Run(ctx, status.Policy.Revision)
	require.EqualError(t, err, "preparation_required")
	// Saving the same draft again cannot arm it without a new choice.
	_, err = s.Save(ctx, enabledSnapshots(7, status.Policy.Revision, ""))
	require.EqualError(t, err, "backup_choice_required")
	require.Equal(t, original, snapshotOf(t, d, "job-a"))
}

func TestBackupReceiptIsVerifiedBeforeFirstMutation(t *testing.T) {
	verified := 0
	s, d := testService(t, Options{
		CreateBackup: func(context.Context) (string, error) { return "receipt", nil },
		VerifyBackup: func(_ context.Context, receipt string) error {
			verified++
			if receipt != "receipt" {
				return errors.New("wrong receipt")
			}
			return errors.New("backup missing")
		},
	})
	ctx := context.Background()
	original := `{` + retentionSnapshotEvidence("task-a", "job-a") + `,"progress":"` + strings.Repeat("x", 512) + `"}`
	insertJob(t, d, "job-a", "task-a", "succeeded", oldTime, original, "cleanup")
	_, err := s.Save(ctx, enabledSnapshots(7, 0, choiceBackup))
	require.NoError(t, err)
	_, err = s.tick(ctx) // preparation
	require.NoError(t, err)
	_, verifyErr := s.tick(ctx) // first batch
	require.ErrorIs(t, verifyErr, errBackupVerificationFailed)
	require.Equal(t, 1, verified)
	require.Equal(t, original, snapshotOf(t, d, "job-a"))

	status, err := s.Get(ctx)
	require.NoError(t, err)
	s.failActive(ctx, status.Operation.ID, verifyErr)
	status, err = s.Get(ctx)
	require.NoError(t, err)
	require.Equal(t, stateFailed, status.LastRun.State)
	require.Equal(t, "backup_verification_failed", status.LastRun.Error)
	require.Equal(t, stateFailed, status.Preparation.State)
	require.Equal(t, "backup_verification_failed", status.Preparation.Error)
	require.False(t, status.Active)
	stored, err := readRecord(ctx, s.pool.Reader())
	require.NoError(t, err)
	require.Zero(t, stored.ApprovedRevision)
	require.Empty(t, stored.Receipt)
	_, err = s.Save(ctx, enabledSnapshots(7, status.Policy.Revision, ""))
	require.EqualError(t, err, "backup_choice_required")
}

func TestBackupReceiptUsesCurrentBatchEligibility(t *testing.T) {
	verified := 0
	s, d := testService(t, Options{VerifyBackup: func(context.Context, string) error {
		verified++
		return nil
	}})
	var schemaVersion int
	require.NoError(t, d.Get(&schemaVersion, `PRAGMA schema_version`))
	r := record{
		Status: Status{
			Operation: &Operation{
				ID: "cleanup", Kind: kindCleanup, State: stateRunning,
				Targets: []string{TargetCleanupSnapshots}, Cutoffs: map[string]time.Time{TargetCleanupSnapshots: time.Now()},
				Results: map[string]*TargetResult{TargetCleanupSnapshots: {Eligible: 1}},
			},
			Preparation: Preparation{Choice: choiceBackup},
		},
		Receipt:  "receipt",
		Progress: progress{SchemaVersion: schemaVersion, Phase: TargetCleanupSnapshots},
	}

	handled, err := s.prepareFirstBatch(context.Background(), r)

	require.NoError(t, err)
	require.True(t, handled)
	require.Zero(t, verified, "prior eligible rows do not make an empty batch verify the backup again")
}

func TestCancelDuringPendingBackupClearsPreparation(t *testing.T) {
	s, _ := testService(t, Options{CreateBackup: func(context.Context) (string, error) { return "receipt", nil }})
	ctx := context.Background()
	_, err := s.Save(ctx, enabledSnapshots(7, 0, choiceBackup))
	require.NoError(t, err)
	// Commit a running backup operation without its worker, as a cancel races it.
	_, err = s.change(ctx, func(r *record, tx *sqlx.Tx) error {
		r.Preparation.State = stateRunning
		return s.startOperation(ctx, tx, r, choiceBackup, r.Policy, r.Policy.enabledTargets(), s.opts.Now())
	})
	require.NoError(t, err)
	status, err := s.Get(ctx)
	require.NoError(t, err)
	id := status.Operation.ID

	status, err = s.Cancel(ctx, id)
	require.NoError(t, err)
	require.Equal(t, stateNone, status.Preparation.State)
	require.Equal(t, id, status.Operation.ID)
	require.Equal(t, stateCancelled, status.Operation.State)
	require.False(t, status.Active)
	_, err = s.Analyze(ctx, DefaultPolicy())
	require.NoError(t, err, "a cancelled backup frees the operation slot")
}

func TestCancelPreparationPreservesSavedPolicy(t *testing.T) {
	s, _ := testService(t, Options{})
	ctx := context.Background()
	_, err := s.Save(ctx, enabledSnapshots(7, 0, choiceBackup))
	require.NoError(t, err)

	status, err := s.CancelPreparation(ctx, 1)

	require.NoError(t, err)
	require.True(t, status.Policy.CleanupSnapshots.Enabled)
	require.Equal(t, stateNone, status.Preparation.State)
	require.False(t, status.Active)
	_, err = s.Run(ctx, status.Policy.Revision)
	require.EqualError(t, err, "preparation_required")
}

func TestCancelRunningPreparationPreservesSavedPolicy(t *testing.T) {
	s, _ := testService(t, Options{})
	ctx := context.Background()
	_, err := s.Save(ctx, enabledSnapshots(7, 0, choiceBackup))
	require.NoError(t, err)
	_, err = s.change(ctx, func(r *record, tx *sqlx.Tx) error {
		r.Preparation.State = stateRunning
		return s.startOperation(ctx, tx, r, choiceBackup, r.Policy, r.Policy.enabledTargets(), s.opts.Now())
	})
	require.NoError(t, err)
	before, err := s.Get(ctx)
	require.NoError(t, err)

	status, err := s.CancelPreparation(ctx, before.Policy.Revision)

	require.NoError(t, err)
	require.True(t, status.Policy.CleanupSnapshots.Enabled)
	require.Equal(t, stateNone, status.Preparation.State)
	require.Equal(t, before.Operation.ID, status.Operation.ID)
	require.Equal(t, stateCancelled, status.Operation.State)
	require.False(t, status.Active)
}

func TestAnalyzeRefusedWhilePreparationPending(t *testing.T) {
	s, _ := testService(t, Options{})
	ctx := context.Background()
	_, err := s.Save(ctx, enabledSnapshots(7, 0, choiceBackup))
	require.NoError(t, err)
	_, err = s.Analyze(ctx, DefaultPolicy())
	require.EqualError(t, err, "busy")
	status, err := s.Get(ctx)
	require.NoError(t, err)
	require.Equal(t, statePending, status.Preparation.State)
	require.Nil(t, status.Operation)
}

func TestFailActiveFinishesOnlyTheFailedOperation(t *testing.T) {
	var reports []Operation
	s, _ := testService(t, Options{Report: func(_ context.Context, op *Operation) {
		reports = append(reports, *op.clone())
	}})
	ctx := context.Background()
	_, err := s.change(ctx, func(r *record, tx *sqlx.Tx) error {
		if err := s.startOperation(ctx, tx, r, kindAnalysis, r.Policy, r.Policy.allTargets(), time.Now()); err != nil {
			return err
		}
		r.Operation.ID = "new"
		return nil
	})
	require.NoError(t, err)
	s.failActive(ctx, "old", errors.New("boom"))
	require.Empty(t, reports, "a stale failure must not report a replacement operation")
	status, err := s.Get(ctx)
	require.NoError(t, err)
	require.Equal(t, stateRunning, status.Operation.State)
	s.failActive(ctx, "new", errors.New("boom"))
	require.Len(t, reports, 1)
	require.Equal(t, "new", reports[0].ID)
	require.Equal(t, stateFailed, reports[0].State)
	status, err = s.Get(ctx)
	require.NoError(t, err)
	require.Equal(t, stateFailed, status.Operation.State)
	require.Equal(t, "scan_failed", status.Operation.Error)
}

func TestFailActiveLogsTerminalWriteErrors(t *testing.T) {
	var logMessage string
	var logged error
	s, d := testService(t, Options{Log: func(_ context.Context, message string, err error) {
		logMessage, logged = message, err
	}})
	ctx := context.Background()
	_, err := s.change(ctx, func(r *record, _ *sqlx.Tx) error {
		*r = validRunningCleanupRecord()
		r.Operation.ID = "cleanup"
		return nil
	})
	require.NoError(t, err)
	_, err = d.Exec(`CREATE TRIGGER reject_settings_update BEFORE UPDATE ON settings
		BEGIN SELECT RAISE(FAIL,'settings write failed'); END`)
	require.NoError(t, err)

	s.failActive(ctx, "cleanup", errors.New("scan failed"))

	require.Equal(t, "archived data retention failure could not be recorded", logMessage)
	require.ErrorContains(t, logged, "settings write failed")
	require.ErrorContains(t, logged, "scan failed")
	status, err := s.Get(ctx)
	require.NoError(t, err)
	require.Equal(t, stateRunning, status.Operation.State)
}

func TestTickLogsStateReadErrorsWithoutAnOperationIdentity(t *testing.T) {
	var logMessage string
	var logged error
	s, d := testService(t, Options{Log: func(_ context.Context, message string, err error) {
		logMessage, logged = message, err
	}})
	_, err := d.Exec(`INSERT INTO settings(key,value) VALUES(?,?)`, settingsKey, `not-json`)
	require.NoError(t, err)

	_, err = s.tick(context.Background())

	require.Error(t, err)
	require.Equal(t, "archived data retention state could not be read", logMessage)
	require.Error(t, logged)
}

func TestLoopLogsStartupReconciliationFailures(t *testing.T) {
	messages := make(chan string, 1)
	s, d := testService(t, Options{Log: func(_ context.Context, message string, _ error) {
		messages <- message
	}})
	_, err := d.Exec(`INSERT INTO settings(key,value) VALUES(?,?)`, settingsKey, `not-json`)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	s.wg.Add(1)
	go func() {
		s.loop(ctx)
		close(done)
	}()
	defer func() {
		cancel()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("scheduler loop did not stop")
		}
	}()
	s.notify()

	select {
	case message := <-messages:
		require.Equal(t, "archived data retention startup reconciliation failed", message)
	case <-time.After(3 * time.Second):
		t.Fatal("startup reconciliation error was not logged")
	}
}

func TestNotifyChangedUsesContextThatSurvivesWorkerCancellation(t *testing.T) {
	type contextKey string
	var receivedErr error
	var receivedValue any
	s, _ := testService(t, Options{Changed: func(ctx context.Context, ids []string) {
		require.Equal(t, []string{"message"}, ids)
		receivedErr = ctx.Err()
		receivedValue = ctx.Value(contextKey("request"))
	}})
	parent, cancel := context.WithCancel(context.WithValue(context.Background(), contextKey("request"), "request-1"))
	cancel()

	s.notifyChanged(parent, []string{"message"})

	require.ErrorIs(t, parent.Err(), context.Canceled)
	require.NoError(t, receivedErr)
	require.Equal(t, "request-1", receivedValue)
}

func TestCleanupScanSkipsJobDeletedAfterCursorRead(t *testing.T) {
	s, d := testService(t, Options{})
	insertJob(t, d, "job-a", "task-a", "succeeded", oldTime, `{"progress":"old"}`, "cleanup")
	cutoff := time.Now()
	upper, err := tasksqlite.SucceededCleanupUpperJobID(context.Background(), d)
	require.NoError(t, err)
	jobID, err := tasksqlite.NextSucceededCleanupJobID(context.Background(), d, "", upper, cutoff, cutoff)
	require.NoError(t, err)
	_, err = d.Exec(`DELETE FROM task_resource_cleanup_jobs WHERE id=?`, jobID)
	require.NoError(t, err)
	r := record{
		Status:   Status{Operation: &Operation{Results: map[string]*TargetResult{TargetCleanupSnapshots: {}}, Cutoffs: map[string]time.Time{TargetCleanupSnapshots: time.Now()}}},
		Progress: progress{Job: jobID},
	}
	b := &batch{started: time.Now()}

	deferred, err := s.reduceCleanupJob(context.Background(), d, &r, b)

	require.NoError(t, err)
	require.False(t, deferred)
	require.Equal(t, int64(1), r.Operation.Results[TargetCleanupSnapshots].Skipped[skipChanged])
	require.Equal(t, int64(1), r.Operation.Results[TargetCleanupSnapshots].Rows)
	require.Empty(t, r.Progress.Job)
}

func TestFailActiveReportsCommittedTerminalCleanupState(t *testing.T) {
	for _, tc := range []struct {
		name    string
		reduced int64
		state   string
	}{
		{name: "failed", state: stateFailed},
		{name: "partial", reduced: 1, state: statePartial},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			var s *Service
			var reports []Operation
			s, _ = testService(t, Options{Report: func(reportCtx context.Context, op *Operation) {
				status, err := s.Get(reportCtx)
				require.NoError(t, err)
				require.NotNil(t, status.LastRun)
				require.Equal(t, op.State, status.LastRun.State, "report follows the durable state update")
				reports = append(reports, *op.clone())
			}})
			_, err := s.change(ctx, func(r *record, _ *sqlx.Tx) error {
				*r = validRunningCleanupRecord()
				r.Operation.ID = "cleanup"
				r.Operation.Results[TargetCleanupSnapshots].Reduced = tc.reduced
				return nil
			})
			require.NoError(t, err)

			s.failActive(ctx, "cleanup", errors.New("scan failed"))

			require.Len(t, reports, 1)
			require.Equal(t, "cleanup", reports[0].ID)
			require.Equal(t, tc.state, reports[0].State)
		})
	}
}

func TestWorkerStopsAndRestarts(t *testing.T) {
	s, _ := testService(t, Options{})
	for i := 0; i < 2; i++ {
		s.Start(context.Background())
		s.Start(context.Background())
		s.Stop()
		s.Stop()
	}
}

func TestLimitPreparationDetailStaysValidUTF8(t *testing.T) {
	long := strings.Repeat("a", preparationDetailLimit-1) + "éé"
	got := limitPreparationDetail(long)
	require.LessOrEqual(t, len(got), preparationDetailLimit)
	require.True(t, utf8.ValidString(got))
	require.Equal(t, "bad � byte", limitPreparationDetail("bad \xff byte"))
}

func TestSaveRequestRequiresEveryTarget(t *testing.T) {
	gin.SetMode(gin.TestMode)
	s, _ := testService(t, Options{})
	router := gin.New()
	RegisterRoutes(router.Group(""), router.Group(""), s, nil)
	for _, body := range []string{
		`{"revision":0}`,
		`{"cleanup_snapshots":{"enabled":false,"age":{"days":7}},"message_metadata":{"enabled":false,"age":{"days":14}}}`,
		`{"cleanup_snapshots":{"enabled":false,"age":{"days":7}},"revision":0}`,
		`{"cleanup_snapshots":{"enabled":false,"age":{"days":7}},"message_metadata":{"enabled":false,"age":{"days":14}},"revision":0,"enabled":true}`,
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/database/archived-data-retention", strings.NewReader(body)))
		require.Equal(t, http.StatusBadRequest, w.Code, body)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/database/archived-data-retention",
		strings.NewReader(`{"cleanup_snapshots":{"enabled":false,"age":{"days":0}},"message_metadata":{"enabled":false,"age":{"days":14}},"revision":0}`)))
	require.Equal(t, http.StatusBadRequest, w.Code)
	require.Equal(t, "invalid_age", handlerErrorCode(t, w))
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/database/archived-data-retention",
		strings.NewReader(`{"cleanup_snapshots":{"enabled":true,"age":{"days":7}},"message_metadata":{"enabled":false,"age":{"days":14}},"revision":0}`)))
	require.Equal(t, http.StatusBadRequest, w.Code)
	require.Equal(t, "backup_choice_required", handlerErrorCode(t, w))
}

func handlerErrorCode(t *testing.T, response *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Code string `json:"code"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
	return body.Code
}
