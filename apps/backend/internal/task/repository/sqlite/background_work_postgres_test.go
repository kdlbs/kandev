package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/testutil"
)

func TestPostgresBackgroundWorkRepositoryRoundTrip(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS kandev_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL DEFAULT '')`); err != nil {
		t.Fatalf("create kandev_meta: %v", err)
	}
	repo, err := NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("NewWithDB on postgres: %v", err)
	}

	ctx := context.Background()
	wsID := uuid.New().String()
	taskID := uuid.New().String()
	sessionID := uuid.New().String()

	err = repo.CreateWorkspace(ctx, &models.Workspace{ID: wsID, Name: "Postgres WS"})
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	err = repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: wsID, Title: "Postgres Task"})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	err = repo.CreateTaskSession(ctx, &models.TaskSession{ID: sessionID, TaskID: taskID})
	if err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}

	workID := uuid.New().String()
	now := time.Now().UTC().Truncate(time.Second)
	workload := &models.BackgroundWorkload{
		ID:               workID,
		TaskID:           taskID,
		SessionID:        sessionID,
		Kind:             "shell",
		Title:            "pg test",
		State:            "running",
		SourceProvenance: models.BackgroundWorkProvenanceClaudeVerified,
		Output:           "Running pg test...\n",
		OutputTruncated:  true,
		StartedAt:        &now,
		Revision:         1,
	}

	if err := repo.UpsertBackgroundWorkload(ctx, workload); err != nil {
		t.Fatalf("UpsertBackgroundWorkload: %v", err)
	}

	got, err := repo.GetBackgroundWorkload(ctx, sessionID, workID)
	if err != nil {
		t.Fatalf("GetBackgroundWorkload: %v", err)
	}
	if got == nil || got.ID != workID || got.Title != "pg test" || got.State != "running" ||
		!got.OutputTruncated || got.SourceProvenance != models.BackgroundWorkProvenanceClaudeVerified {
		t.Fatalf("GetBackgroundWorkload returned unexpected record: %#v", got)
	}

	list, err := repo.ListBackgroundWorkloadsBySession(ctx, sessionID)
	if err != nil {
		t.Fatalf("ListBackgroundWorkloadsBySession: %v", err)
	}
	if len(list) != 1 || list[0].ID != workID ||
		list[0].SourceProvenance != models.BackgroundWorkProvenanceClaudeVerified {
		t.Fatalf("ListBackgroundWorkloadsBySession = %#v, want one verified workload", list)
	}

	runID := uuid.New().String()
	run := &models.BackgroundRun{
		ID:         runID,
		WorkloadID: workID,
		SessionID:  sessionID,
		State:      "running",
		StartedAt:  &now,
	}
	if err := repo.UpsertBackgroundRun(ctx, run); err != nil {
		t.Fatalf("UpsertBackgroundRun: %v", err)
	}

	runs, err := repo.ListBackgroundRunsByWorkload(ctx, sessionID, workID)
	if err != nil {
		t.Fatalf("ListBackgroundRunsByWorkload: %v", err)
	}
	if len(runs) != 1 || runs[0].ID != runID {
		t.Fatalf("ListBackgroundRunsByWorkload count = %d, want 1", len(runs))
	}

	receipt := &models.BackgroundActionReceipt{
		ID:          uuid.New().String(),
		SessionID:   sessionID,
		WorkloadID:  workID,
		RunID:       runID,
		Action:      "cancel",
		OperationID: uuid.New().String(),
		Status:      "uncertain",
		Uncertain:   true,
	}
	if err := repo.ReserveBackgroundActionReceipt(ctx, receipt); err != nil {
		t.Fatalf("ReserveBackgroundActionReceipt: %v", err)
	}
	gotReceipt, err := repo.GetBackgroundActionReceipt(ctx, sessionID, receipt.OperationID)
	if err != nil {
		t.Fatalf("GetBackgroundActionReceipt: %v", err)
	}
	if gotReceipt == nil || !gotReceipt.Uncertain {
		t.Fatalf("GetBackgroundActionReceipt returned unexpected record: %#v", gotReceipt)
	}

	finished := now.Add(10 * time.Second)
	exitCode := 0
	workload.State = "completed"
	workload.FinishedAt = &finished
	workload.ExitCode = &exitCode
	workload.Output += "Done.\n"
	workload.SourceProvenance = ""
	workload.Revision = 2

	if err := repo.UpsertBackgroundWorkload(ctx, workload); err != nil {
		t.Fatalf("UpsertBackgroundWorkload update: %v", err)
	}

	updated, err := repo.GetBackgroundWorkload(ctx, sessionID, workID)
	if err != nil {
		t.Fatalf("GetBackgroundWorkload after update: %v", err)
	}
	if updated.State != "completed" || updated.ExitCode == nil || *updated.ExitCode != 0 || updated.Revision != 2 {
		t.Fatalf("updated workload = %#v, want completed state and exit code 0", updated)
	}
	if updated.SourceProvenance != models.BackgroundWorkProvenanceClaudeVerified {
		t.Fatalf("source provenance = %q, want preserved claude_verified on update without one",
			updated.SourceProvenance)
	}

	if err := repo.DeleteBackgroundWorkloadsBySession(ctx, sessionID); err != nil {
		t.Fatalf("DeleteBackgroundWorkloadsBySession: %v", err)
	}
	afterDelete, err := repo.ListBackgroundWorkloadsBySession(ctx, sessionID)
	if err != nil {
		t.Fatalf("ListBackgroundWorkloadsBySession after delete: %v", err)
	}
	if len(afterDelete) != 0 {
		t.Fatalf("expected 0 workloads after delete, got %d", len(afterDelete))
	}
}

func TestPostgresListSessionIDsWithOpenBackgroundWork(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS kandev_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL DEFAULT '')`); err != nil {
		t.Fatalf("create kandev_meta: %v", err)
	}
	repo, err := NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("NewWithDB on postgres: %v", err)
	}
	assertListSessionIDsWithOpenBackgroundWork(t, repo)
}

func TestPostgresBackgroundWorkSourceProvenanceMigrationReplay(t *testing.T) {
	database := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	if _, err := database.Exec(`CREATE TABLE task_session_background_work (
		id TEXT NOT NULL,
		task_id TEXT NOT NULL,
		session_id TEXT NOT NULL,
		kind TEXT NOT NULL DEFAULT 'unknown',
		title TEXT NOT NULL DEFAULT '',
		state TEXT NOT NULL DEFAULT 'unknown',
		parent_work_id TEXT,
		origin_turn_id TEXT NOT NULL DEFAULT '',
		source_message_id TEXT NOT NULL DEFAULT '',
		source_call_id TEXT NOT NULL DEFAULT '',
		capabilities TEXT NOT NULL DEFAULT '',
		exit_code INTEGER,
		output TEXT NOT NULL DEFAULT '',
		output_offset BIGINT NOT NULL DEFAULT 0,
		started_at TIMESTAMP,
		finished_at TIMESTAMP,
		revision BIGINT NOT NULL DEFAULT 0,
		output_truncated BOOLEAN NOT NULL DEFAULT FALSE,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (session_id, id)
	)`); err != nil {
		t.Fatalf("create legacy background table: %v", err)
	}
	repo, err := NewWithDB(database, database, nil)
	if err != nil {
		t.Fatalf("NewWithDB on postgres: %v", err)
	}
	ctx := context.Background()
	assertColumn := func() {
		t.Helper()
		exists, err := db.ColumnExistsContext(ctx, database, "task_session_background_work", "source_provenance")
		if err != nil || !exists {
			t.Fatalf("source_provenance column missing: exists=%v err=%v", exists, err)
		}
	}
	assertColumn()
	if err := repo.initBackgroundWorkSchema(); err != nil {
		t.Fatalf("replay background schema: %v", err)
	}
	if err := repo.runMigrations(ctx); err != nil {
		t.Fatalf("replay migrations: %v", err)
	}
	assertColumn()
}

func TestPostgresReconcileBackgroundWorkloadAlias(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo, err := NewWithDB(db, db, nil)
	require.NoError(t, err)
	ctx := context.Background()
	wsID, taskID, sessionID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: wsID, Name: "pg alias"}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: wsID, Title: "pg alias"}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: sessionID, TaskID: taskID}))

	launchID := `"native-pg":call-1`
	providerID := `"native-pg":shell:terminal-1`
	started := time.Now().UTC().Add(-time.Minute).Truncate(time.Second)
	finished := time.Now().UTC().Truncate(time.Second)
	require.NoError(t, repo.UpsertBackgroundWorkload(ctx, &models.BackgroundWorkload{
		ID: launchID, TaskID: taskID, SessionID: sessionID, Kind: "shell",
		Title: "go test ./...", State: "running", OriginTurnID: "turn-1",
		SourceCallID: launchID, StartedAt: &started, Revision: 1,
	}))
	require.NoError(t, repo.UpsertBackgroundWorkload(ctx, &models.BackgroundWorkload{
		ID: providerID, TaskID: taskID, SessionID: sessionID, Kind: "shell",
		Title: "go test ./...", State: "ended", OriginTurnID: "turn-1",
		SourceCallID: launchID, Output: "retained output", StartedAt: &started,
		FinishedAt: &finished, Revision: 1,
	}))
	require.NoError(t, repo.UpsertBackgroundRun(ctx, &models.BackgroundRun{
		ID: "run-1", WorkloadID: providerID, SessionID: sessionID,
		ProviderRunKey: launchID, State: "ended", StartedAt: &started, FinishedAt: &finished,
	}))
	require.NoError(t, repo.ReserveBackgroundActionReceipt(ctx, &models.BackgroundActionReceipt{
		ID: uuid.NewString(), SessionID: sessionID, WorkloadID: providerID, RunID: "run-1",
		Action: "stop", OperationID: "op-1", Status: "success",
	}))

	target := func() *models.BackgroundWorkload {
		return &models.BackgroundWorkload{
			ID: launchID, TaskID: taskID, SessionID: sessionID, Kind: "shell",
			Title: "go test ./...", State: "ended", OriginTurnID: "turn-1",
			SourceCallID: launchID, SourceProvenance: models.BackgroundWorkProvenanceClaudeVerified,
			Capabilities: `{"discovery":"snapshot","output":"stream","transcript":true}`,
			Output:       "retained output", StartedAt: &started, FinishedAt: &finished, Revision: 2,
		}
	}
	expectedLaunch := int64(1)
	conflict, err := repo.ReconcileBackgroundWorkloadAlias(ctx, target(), providerID, &expectedLaunch, 99)
	require.Nil(t, conflict)
	require.ErrorIs(t, err, repoerrors.ErrBackgroundWorkVersionConflict)
	requireWorkloadExists(t, repo, ctx, sessionID, launchID)
	requireWorkloadExists(t, repo, ctx, sessionID, providerID)

	committed, err := repo.ReconcileBackgroundWorkloadAlias(ctx, target(), providerID, &expectedLaunch, 1)
	require.NoError(t, err)
	require.Equal(t, launchID, committed.ID)
	require.Equal(t, models.BackgroundWorkProvenanceClaudeVerified, committed.SourceProvenance)
	require.Equal(t, "ended", committed.State)
	require.Equal(t, "retained output", committed.Output)
	require.Equal(t, int64(2), committed.Revision)

	source, err := repo.GetBackgroundWorkload(ctx, sessionID, providerID)
	require.NoError(t, err)
	require.Nil(t, source)
	run, err := repo.GetBackgroundRun(ctx, sessionID, "run-1")
	require.NoError(t, err)
	require.Equal(t, launchID, run.WorkloadID)
	receipt, err := repo.GetBackgroundActionReceipt(ctx, sessionID, "op-1")
	require.NoError(t, err)
	require.Equal(t, launchID, receipt.WorkloadID)
}

func requireWorkloadExists(
	t *testing.T,
	repo *Repository,
	ctx context.Context,
	sessionID, id string,
) *models.BackgroundWorkload {
	t.Helper()
	work, err := repo.GetBackgroundWorkload(ctx, sessionID, id)
	require.NoError(t, err)
	require.NotNil(t, work, "workload %q must remain present", id)
	return work
}

func TestPostgresBackgroundAliasReconcileSerializesAcrossConnections(t *testing.T) {
	db := openIsolatedPostgresMultiConn(t, testutil.PostgresDSNFromEnv(t), 4)
	repo, err := NewWithDB(db, db, nil)
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	const taskID, sessionID = "task-alias-lock", "session-alias-lock"
	seedSessionForTurns(t, repo, taskID, sessionID)
	const launchID, providerID = "alias-launch", "alias-shell"
	require.NoError(t, repo.UpsertBackgroundWorkload(ctx, &models.BackgroundWorkload{
		ID: launchID, TaskID: taskID, SessionID: sessionID, Kind: "shell",
		State: "running", OriginTurnID: "turn-1", SourceCallID: launchID, Revision: 1,
	}))
	require.NoError(t, repo.UpsertBackgroundWorkload(ctx, &models.BackgroundWorkload{
		ID: providerID, TaskID: taskID, SessionID: sessionID, Kind: "shell",
		State: "ended", OriginTurnID: "turn-1", SourceCallID: launchID,
		Output: "retained output", Revision: 1,
	}))

	blocker, err := db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = blocker.Rollback() }()
	_, err = blocker.ExecContext(ctx,
		`SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "background-work:"+sessionID)
	require.NoError(t, err)

	expectedLaunch := int64(1)
	done := make(chan error, 1)
	go func() {
		_, reconcileErr := repo.ReconcileBackgroundWorkloadAlias(ctx, &models.BackgroundWorkload{
			ID: launchID, TaskID: taskID, SessionID: sessionID, Kind: "shell",
			State: "ended", OriginTurnID: "turn-1", SourceCallID: launchID,
			SourceProvenance: models.BackgroundWorkProvenanceClaudeVerified,
			Output:           "retained output", Revision: 2,
		}, providerID, &expectedLaunch, 1)
		done <- reconcileErr
	}()
	waitForPostgresLockWait(t, ctx, repo, "pg_advisory_xact_lock")
	_, err = blocker.ExecContext(ctx, `UPDATE task_session_background_work
		SET revision = revision + 1 WHERE session_id = $1 AND id = $2`, sessionID, providerID)
	require.NoError(t, err)
	require.NoError(t, blocker.Commit())

	require.ErrorIs(t, <-done, repoerrors.ErrBackgroundWorkVersionConflict)
	launch := requireWorkloadExists(t, repo, ctx, sessionID, launchID)
	require.Equal(t, "running", launch.State)
	require.Equal(t, int64(1), launch.Revision)
	provider := requireWorkloadExists(t, repo, ctx, sessionID, providerID)
	require.Equal(t, int64(2), provider.Revision)
}
