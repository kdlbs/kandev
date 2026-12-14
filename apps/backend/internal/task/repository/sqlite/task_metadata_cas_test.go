package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kdlbs/kandev/apps/backend/internal/db"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/messagequeue"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
	"github.com/stretchr/testify/require"
)

const casTaskID = "task-metadata-cas"

// seedMetadataCASTask creates the task the contract runs against, along with
// the workspace and workflow it references.
//
// Those parent rows are not optional scaffolding: PostgreSQL enforces the
// foreign keys and rejects the task outright without them, while this SQLite
// path does not. Skipping them made the Postgres test fail in its fixture
// ("workspace not found") before reaching a single assertion, so the dialect it
// exists to cover was never actually exercised.
func seedMetadataCASTask(t *testing.T, repo *Repository, metadata map[string]interface{}) {
	t.Helper()
	ctx := context.Background()
	if err := repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-cas", Name: "CAS"}); err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	if err := repo.CreateWorkflow(ctx, &models.Workflow{
		ID: "wf-cas", WorkspaceID: "ws-cas", Name: "CAS flow",
	}); err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	if err := repo.CreateTask(ctx, &models.Task{
		ID: casTaskID, WorkspaceID: "ws-cas", WorkflowID: "wf-cas",
		Title: "CAS", Metadata: metadata,
	}); err != nil {
		t.Fatalf("create task: %v", err)
	}
}

func metadataValue(t *testing.T, repo *Repository, key string) (interface{}, bool) {
	t.Helper()
	task, err := repo.GetTask(context.Background(), casTaskID)
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	value, ok := task.Metadata[key]
	return value, ok
}

// runMetadataCASContract is the shared behaviour both dialects must satisfy.
// SetTaskMetadataKeyIfPresent is the guard that stops a deferred-launch prompt
// edit from re-creating an intent a concurrent start already consumed, so its
// two halves — rewrite when present, refuse when absent — are what matter.
func runMetadataCASContract(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()

	written, err := repo.SetTaskMetadataKeyIfPresent(ctx, casTaskID, "deferred_launch",
		map[string]interface{}{"prompt": "refreshed"})
	if err != nil {
		t.Fatalf("SetTaskMetadataKeyIfPresent on a present key: %v", err)
	}
	if !written {
		t.Fatal("a present key must be rewritten")
	}
	value, ok := metadataValue(t, repo, "deferred_launch")
	if !ok {
		t.Fatal("the rewritten key vanished")
	}
	launch, _ := value.(map[string]interface{})
	if launch["prompt"] != "refreshed" {
		t.Fatalf("prompt = %v, want the rewritten value", launch["prompt"])
	}
	if _, untouched := metadataValue(t, repo, "other_key"); !untouched {
		t.Fatal("the patch must not disturb neighbouring metadata keys")
	}

	// The case the guard exists for: a concurrent claim removed the key.
	if _, err := repo.RemoveTaskMetadataKey(ctx, casTaskID, "deferred_launch"); err != nil {
		t.Fatalf("RemoveTaskMetadataKey: %v", err)
	}
	written, err = repo.SetTaskMetadataKeyIfPresent(ctx, casTaskID, "deferred_launch",
		map[string]interface{}{"prompt": "too late"})
	if err != nil {
		t.Fatalf("SetTaskMetadataKeyIfPresent on an absent key: %v", err)
	}
	if written {
		t.Fatal("an absent key must not be re-created")
	}
	if _, resurrected := metadataValue(t, repo, "deferred_launch"); resurrected {
		t.Fatal("the patch resurrected a key a concurrent claim had consumed")
	}
	if _, untouched := metadataValue(t, repo, "other_key"); !untouched {
		t.Fatal("a refused patch must leave the rest of the metadata alone")
	}
}

func runMetadataNoActiveSessionContract(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	if _, err := repo.db.ExecContext(ctx, repo.db.Rebind(`
		INSERT INTO task_sessions (id, task_id, state, started_at, updated_at)
		VALUES ('session-cas', ?, 'STARTING', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`), casTaskID); err != nil {
		t.Fatalf("insert starting session: %v", err)
	}

	written, err := repo.SetTaskMetadataKeyIfNoActiveSession(ctx, casTaskID, "auto_start_failed", true)
	if err != nil {
		t.Fatalf("SetTaskMetadataKeyIfNoActiveSession while starting: %v", err)
	}
	if written {
		t.Fatal("active STARTING session must block the marker write")
	}
	if _, present := metadataValue(t, repo, "auto_start_failed"); present {
		t.Fatal("blocked marker write changed metadata")
	}

	if _, err := repo.db.ExecContext(ctx, repo.db.Rebind(`UPDATE task_sessions SET state = 'RUNNING' WHERE id = 'session-cas'`)); err != nil {
		t.Fatalf("update running session: %v", err)
	}
	written, err = repo.SetTaskMetadataKeyIfNoActiveSession(ctx, casTaskID, "auto_start_failed", true)
	if err != nil {
		t.Fatalf("SetTaskMetadataKeyIfNoActiveSession while running: %v", err)
	}
	if written {
		t.Fatal("active RUNNING session must block the marker write")
	}

	if _, err := repo.db.ExecContext(ctx, repo.db.Rebind(`UPDATE task_sessions SET state = 'COMPLETED' WHERE id = 'session-cas'`)); err != nil {
		t.Fatalf("complete session: %v", err)
	}
	written, err = repo.SetTaskMetadataKeyIfNoActiveSession(ctx, casTaskID, "auto_start_failed", true)
	if err != nil {
		t.Fatalf("SetTaskMetadataKeyIfNoActiveSession after completion: %v", err)
	}
	if !written {
		t.Fatal("completed session must allow the marker write")
	}
}

func runInterruptedMarkerCASContract(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	if err := repo.SetTaskMetadataKey(ctx, casTaskID, models.MetaKeyInterruptedAt, "old-marker"); err != nil {
		t.Fatalf("seed interrupted marker: %v", err)
	}
	removed, err := repo.RemoveTaskMetadataKeyIfValue(ctx, casTaskID, models.MetaKeyInterruptedAt, "new-marker")
	if err != nil {
		t.Fatalf("remove with stale marker: %v", err)
	}
	if removed {
		t.Fatal("stale marker comparison must not remove the current value")
	}
	if value, ok := metadataValue(t, repo, models.MetaKeyInterruptedAt); !ok || value != "old-marker" {
		t.Fatalf("marker after stale removal = %v (present=%v), want old-marker", value, ok)
	}
	removed, err = repo.RemoveTaskMetadataKeyIfValue(ctx, casTaskID, models.MetaKeyInterruptedAt, "old-marker")
	if err != nil {
		t.Fatalf("remove with current marker: %v", err)
	}
	if !removed {
		t.Fatal("current marker comparison must remove the marker")
	}
}

func runRecoveryMarkerCASContract(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	settlement := models.InterruptedRecoverySettlement{
		Token:              "recovery-token",
		ExpectedState:      models.TaskSessionStateRunning,
		RecoveredUpdatedAt: now,
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-recovery-cas", TaskID: casTaskID,
		State: models.TaskSessionStateWaitingForInput, UpdatedAt: now,
		Metadata: map[string]interface{}{
			models.SessionMetaKeyRecoverySettlementPending: settlement,
		},
	}); err != nil {
		t.Fatalf("create recovery session: %v", err)
	}
	session, err := repo.GetTaskSession(ctx, "session-recovery-cas")
	if err != nil {
		t.Fatalf("load recovery session: %v", err)
	}
	written, err := repo.SetTaskMetadataKeyIfRecoveryCurrent(
		ctx, casTaskID, session.ID, session.UpdatedAt, settlement.Token,
		models.MetaKeyInterruptedAt, "recovery-marker",
	)
	if err != nil {
		t.Fatalf("write recovery marker: %v", err)
	}
	if !written {
		t.Fatal("current recovery generation must write its marker")
	}
	if value, ok := metadataValue(t, repo, models.MetaKeyInterruptedAt); !ok || value != "recovery-marker" {
		t.Fatalf("recovery marker = %v (present=%v), want recovery-marker", value, ok)
	}

	if err := repo.UpdateTaskSessionState(ctx, session.ID, models.TaskSessionStateStarting, ""); err != nil {
		t.Fatalf("advance successor session: %v", err)
	}
	written, err = repo.SetTaskMetadataKeyIfRecoveryCurrent(
		ctx, casTaskID, session.ID, session.UpdatedAt, settlement.Token,
		"later_marker", "stale-marker",
	)
	if err != nil {
		t.Fatalf("write stale recovery marker: %v", err)
	}
	if written {
		t.Fatal("a successor session state must block a stale recovery marker")
	}
}

func runManualMoveLifecycleMarkerContract(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	if _, err := messagequeue.NewSQLiteRepository(repo.db, repo.db); err != nil {
		t.Fatalf("initialize queued message schema: %v", err)
	}
	activityAt := time.Now().UTC().Add(-24 * time.Hour).Truncate(time.Microsecond)
	if _, err := repo.db.ExecContext(ctx, repo.db.Rebind(`
		UPDATE tasks SET created_at = ?, updated_at = ? WHERE id = ?
	`), activityAt, activityAt, casTaskID); err != nil {
		t.Fatalf("seed stable task activity: %v", err)
	}
	task, err := repo.GetTask(ctx, casTaskID)
	if err != nil {
		t.Fatalf("load task generation: %v", err)
	}
	if !task.UpdatedAt.Equal(activityAt) {
		t.Fatalf("task updated_at before clear = %s, want %s", task.UpdatedAt, activityAt)
	}
	assertManualMoveActivityReconstruction(t, ctx, repo, activityAt, "before clear")
	assertCompletedMarkerClearPreservesActivity(t, ctx, repo, activityAt)
	assertTaskEditAfterRecoveryAdvancesActivity(t, ctx, repo, activityAt)
	assertStaleManualMoveClearRefused(t, ctx, repo, activityAt)
	if _, err := repo.RemoveTaskMetadataKey(ctx, casTaskID, models.MetaKeyManualMoveLifecycleCompleted); err != nil {
		t.Fatalf("remove newer completed marker: %v", err)
	}
	assertPendingOnlyMarkerRetained(t, ctx, repo)
}

func assertManualMoveActivityReconstruction(t *testing.T, ctx context.Context, repo *Repository, expected time.Time, when string) {
	t.Helper()
	activityByTask, err := repo.LoadTaskLastActivity(ctx, []string{casTaskID})
	if err != nil {
		t.Fatalf("load task activity %s: %v", when, err)
	}
	if !activityByTask[casTaskID].Equal(expected) {
		t.Fatalf("reconstructed activity %s = %s, want %s", when, activityByTask[casTaskID], expected)
	}
}

// A completed marker is internal recovery state, so clearing it must leave
// both the task activity source and its reconstruction input unchanged.
func assertCompletedMarkerClearPreservesActivity(t *testing.T, ctx context.Context, repo *Repository, activityAt time.Time) {
	t.Helper()
	cleared, err := repo.ClearManualMoveLifecycleMarkersIfCompleted(ctx, casTaskID, activityAt)
	if err != nil {
		t.Fatalf("clear manual move markers: %v", err)
	}
	if !cleared {
		t.Fatal("completed manual move markers were not cleared")
	}
	if _, present := metadataValue(t, repo, models.MetaKeyManualMoveLifecyclePending); present {
		t.Fatal("manual move pending marker remained after atomic clear")
	}
	if _, present := metadataValue(t, repo, models.MetaKeyManualMoveLifecycleCompleted); present {
		t.Fatal("manual move completed marker remained after atomic clear")
	}
	if _, preserved := metadataValue(t, repo, "other_key"); !preserved {
		t.Fatal("atomic clear removed unrelated task metadata")
	}
	afterClear, err := repo.GetTask(ctx, casTaskID)
	if err != nil {
		t.Fatalf("reload task after marker clear: %v", err)
	}
	if !afterClear.UpdatedAt.Equal(activityAt) {
		t.Fatalf("task updated_at after marker clear = %s, want unchanged %s", afterClear.UpdatedAt, activityAt)
	}
	assertManualMoveActivityReconstruction(t, ctx, repo, activityAt, "after marker clear")
	cleared, err = repo.ClearManualMoveLifecycleMarkersIfCompleted(ctx, casTaskID, activityAt)
	if err != nil {
		t.Fatalf("repeat clear without completion marker: %v", err)
	}
	if cleared {
		t.Fatal("completed marker clear succeeded after the marker was absent")
	}
}

func assertTaskEditAfterRecoveryAdvancesActivity(t *testing.T, ctx context.Context, repo *Repository, activityAt time.Time) {
	t.Helper()
	task, err := repo.GetTask(ctx, casTaskID)
	if err != nil {
		t.Fatalf("load task before genuine edit: %v", err)
	}
	task.Title = "genuine task edit"
	if err := repo.UpdateTask(ctx, task); err != nil {
		t.Fatalf("update task after recovery: %v", err)
	}
	editedTask, err := repo.GetTask(ctx, casTaskID)
	if err != nil {
		t.Fatalf("reload edited task: %v", err)
	}
	if !editedTask.UpdatedAt.After(activityAt) {
		t.Fatalf("task updated_at after a genuine edit = %s, want later than %s", editedTask.UpdatedAt, activityAt)
	}
	assertManualMoveActivityAdvanced(t, ctx, repo, activityAt, "after genuine edit")
}

func assertManualMoveActivityAdvanced(t *testing.T, ctx context.Context, repo *Repository, previous time.Time, when string) {
	t.Helper()
	activityByTask, err := repo.LoadTaskLastActivity(ctx, []string{casTaskID})
	if err != nil {
		t.Fatalf("reconstruct task activity %s: %v", when, err)
	}
	if !activityByTask[casTaskID].After(previous) {
		t.Fatalf("reconstructed activity %s = %s, want later than %s", when, activityByTask[casTaskID], previous)
	}
}

// The timestamp remains the generation guard when a newer move reuses the
// completed marker's boolean value.
func assertStaleManualMoveClearRefused(t *testing.T, ctx context.Context, repo *Repository, oldGeneration time.Time) {
	t.Helper()
	if err := repo.SetTaskMetadataKey(ctx, casTaskID, models.MetaKeyManualMoveLifecycleCompleted, true); err != nil {
		t.Fatalf("seed newer completed marker: %v", err)
	}
	cleared, err := repo.ClearManualMoveLifecycleMarkersIfCompleted(ctx, casTaskID, oldGeneration)
	if err != nil {
		t.Fatalf("clear newer generation with stale snapshot: %v", err)
	}
	if cleared {
		t.Fatal("stale recovery generation cleared a newer completed marker")
	}
	if _, present := metadataValue(t, repo, models.MetaKeyManualMoveLifecycleCompleted); !present {
		t.Fatal("stale recovery generation removed the newer completed marker")
	}
}

func assertPendingOnlyMarkerRetained(t *testing.T, ctx context.Context, repo *Repository) {
	t.Helper()
	if err := repo.SetTaskMetadataKey(ctx, casTaskID, models.MetaKeyManualMoveLifecyclePending,
		map[string]interface{}{"from_step_id": "new-source"}); err != nil {
		t.Fatalf("seed pending-only marker: %v", err)
	}
	cleared, err := repo.ClearManualMoveLifecycleMarkersIfCompleted(ctx, casTaskID, time.Now().UTC())
	if err != nil {
		t.Fatalf("clear pending-only markers: %v", err)
	}
	if cleared {
		t.Fatal("pending-only marker was cleared without a completed marker")
	}
	if _, present := metadataValue(t, repo, models.MetaKeyManualMoveLifecyclePending); !present {
		t.Fatal("pending-only marker disappeared")
	}
}

func newRepoForMetadataCASTests(t *testing.T) *Repository {
	t.Helper()
	dbConn, err := db.OpenSQLite(filepath.Join(t.TempDir(), "metadata-cas-test.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlxDB := sqlx.NewDb(dbConn, "sqlite3")
	repo, err := NewWithDB(sqlxDB, sqlxDB, nil)
	if err != nil {
		t.Fatalf("new repo: %v", err)
	}
	t.Cleanup(func() { _ = sqlxDB.Close() })
	return repo
}

func TestSetTaskMetadataKeyIfPresentSQLite(t *testing.T) {
	repo := newRepoForMetadataCASTests(t)
	seedMetadataCASTask(t, repo, map[string]interface{}{
		"deferred_launch":                          map[string]interface{}{"prompt": "stale"},
		models.MetaKeyManualMoveLifecyclePending:   map[string]interface{}{"from_step_id": "source"},
		models.MetaKeyManualMoveLifecycleCompleted: true,
		"other_key": "keep me",
	})
	runMetadataCASContract(t, repo)
	runMetadataNoActiveSessionContract(t, repo)
	runInterruptedMarkerCASContract(t, repo)
	runRecoveryMarkerCASContract(t, repo)
}

// The JSON patch and its presence predicate are written per dialect, so SQLite
// coverage says nothing about the PostgreSQL statement. Skips unless
// KANDEV_TEST_POSTGRES_DSN is set.
func TestPostgresSetTaskMetadataKeyIfPresent(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo := newPostgresMetadataCASRepo(t, db)
	seedMetadataCASTask(t, repo, map[string]interface{}{
		"deferred_launch":                          map[string]interface{}{"prompt": "stale"},
		models.MetaKeyManualMoveLifecyclePending:   map[string]interface{}{"from_step_id": "source"},
		models.MetaKeyManualMoveLifecycleCompleted: true,
		"other_key": "keep me",
	})
	runMetadataCASContract(t, repo)
	runMetadataNoActiveSessionContract(t, repo)
	runInterruptedMarkerCASContract(t, repo)
	runRecoveryMarkerCASContract(t, repo)
}

func TestTaskInterruptionRepository(t *testing.T) {
	repo := newRepoForMetadataCASTests(t)
	seedMetadataCASTask(t, repo, map[string]interface{}{})
	runTaskInterruptionRepositoryContract(t, repo)
}

func TestPostgresTaskInterruptionRepository(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo := newPostgresMetadataCASRepo(t, db)
	seedMetadataCASTask(t, repo, map[string]interface{}{})
	runTaskInterruptionRepositoryContract(t, repo)
}

func runTaskInterruptionRepositoryContract(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	first := models.InterruptedSessionMarker{
		IncarnationID: "inc-1",
		InterruptedAt: "2026-11-25T10:00:00Z",
		Token:         "token-1",
	}
	second := models.InterruptedSessionMarker{
		IncarnationID: "inc-2",
		InterruptedAt: "2026-11-25T11:00:00Z",
		Token:         "token-2",
	}
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-1", TaskID: casTaskID, QueueIncarnationID: first.IncarnationID,
	}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-2", TaskID: casTaskID, QueueIncarnationID: second.IncarnationID,
	}))
	staleIncarnation := first
	staleIncarnation.IncarnationID = "stale-incarnation"
	changed, err := repo.SetTaskInterruptedSessionIfNotArchived(ctx, casTaskID, "session-1", staleIncarnation)
	require.NoError(t, err)
	require.False(t, changed, "an interruption must match the current session incarnation")
	changed, err = repo.SetTaskInterruptedSessionIfNotArchived(ctx, casTaskID, "deleted-session", first)
	require.NoError(t, err)
	require.False(t, changed, "an interruption must not be written after its session is deleted")
	assertTaskInterruption(t, repo, nil, "")

	changed, err = repo.SetTaskInterruptedSessionIfNotArchived(ctx, casTaskID, "session-1", first)
	require.NoError(t, err)
	require.True(t, changed)
	changed, err = repo.SetTaskInterruptedSessionIfNotArchived(ctx, casTaskID, "session-2", second)
	require.NoError(t, err)
	require.True(t, changed)
	changed, err = repo.SetTaskInterruptedSessionIfNotArchived(ctx, casTaskID, "session-1", models.InterruptedSessionMarker{
		IncarnationID: first.IncarnationID,
		InterruptedAt: "2026-11-25T12:00:00Z",
		Token:         first.Token,
	})
	require.NoError(t, err)
	require.False(t, changed, "a duplicate interruption episode must keep its original time")
	assertTaskInterruption(t, repo, map[string]models.InterruptedSessionMarker{
		"session-1": first,
		"session-2": second,
	}, second.InterruptedAt)

	replacement := models.InterruptedSessionMarker{
		IncarnationID: first.IncarnationID,
		InterruptedAt: "2026-11-25T12:00:00Z",
		Token:         "replacement-token",
	}
	changed, err = repo.SetTaskInterruptedSessionIfNotArchived(ctx, casTaskID, "session-1", replacement)
	require.NoError(t, err)
	require.True(t, changed, "a distinct interruption episode in the same incarnation must rotate its token")
	assertTaskInterruption(t, repo, map[string]models.InterruptedSessionMarker{
		"session-1": replacement,
		"session-2": second,
	}, replacement.InterruptedAt)
	changed, err = repo.ResolveTaskInterruptedSession(ctx, casTaskID, "session-1", first.IncarnationID, first.Token, "")
	require.NoError(t, err)
	require.False(t, changed, "an old callback cannot clear the rotated interruption token")
	assertTaskInterruption(t, repo, map[string]models.InterruptedSessionMarker{
		"session-1": replacement,
		"session-2": second,
	}, replacement.InterruptedAt)

	changed, err = repo.ResolveTaskInterruptedSession(ctx, casTaskID, "session-1", first.IncarnationID, "stale-token", "")
	require.NoError(t, err)
	require.False(t, changed)
	changed, err = repo.ResolveTaskInterruptedSession(ctx, casTaskID, "session-1", "old-incarnation", replacement.Token, "")
	require.NoError(t, err)
	require.False(t, changed)
	changed, err = repo.ResolveTaskInterruptedSession(ctx, casTaskID, "session-1", replacement.IncarnationID, replacement.Token, "")
	require.NoError(t, err)
	require.True(t, changed)
	assertTaskInterruption(t, repo, map[string]models.InterruptedSessionMarker{"session-2": second}, second.InterruptedAt)

	deleted, err := repo.DeleteTaskSessionWithAttachments(ctx, &models.TaskSession{
		ID: "session-2", TaskID: casTaskID, QueueIncarnationID: second.IncarnationID,
	})
	require.NoError(t, err)
	require.Empty(t, deleted)
	assertTaskInterruption(t, repo, nil, "")

	recoveryAt := time.Now().UTC()
	recoverySettlement := models.InterruptedRecoverySettlement{
		Token:              "interruption-recovery-token",
		ExpectedState:      models.TaskSessionStateRunning,
		RecoveredUpdatedAt: recoveryAt,
	}
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-recovery", TaskID: casTaskID,
		QueueIncarnationID: "recovery-incarnation",
		State:              models.TaskSessionStateWaitingForInput,
		UpdatedAt:          recoveryAt,
		Metadata: map[string]interface{}{
			models.SessionMetaKeyRecoverySettlementPending: recoverySettlement,
		},
	}))
	recoverySession, err := repo.GetTaskSession(ctx, "session-recovery")
	require.NoError(t, err)
	recoveryMarker := models.InterruptedSessionMarker{
		IncarnationID: recoverySession.QueueIncarnationID,
		InterruptedAt: "2026-11-25T12:00:00Z",
		Token:         "interruption-recovery-token",
	}
	changed, err = repo.SetTaskInterruptedSessionIfRecoveryCurrent(
		ctx, casTaskID, recoverySession.ID, recoverySession.UpdatedAt,
		recoverySettlement.Token, recoveryMarker,
	)
	require.NoError(t, err)
	require.True(t, changed)
	require.NoError(t, repo.UpdateTaskSessionState(ctx, recoverySession.ID, models.TaskSessionStateStarting, ""))
	changed, err = repo.SetTaskInterruptedSessionIfRecoveryCurrent(
		ctx, casTaskID, recoverySession.ID, recoverySession.UpdatedAt,
		recoverySettlement.Token, models.InterruptedSessionMarker{
			IncarnationID: recoverySession.QueueIncarnationID,
			InterruptedAt: "2026-11-25T13:00:00Z",
			Token:         "stale-recovery-token",
		},
	)
	require.NoError(t, err)
	require.False(t, changed, "a successor session state must block a stale interruption write")
	assertTaskInterruption(t, repo, map[string]models.InterruptedSessionMarker{
		"session-recovery": recoveryMarker,
	}, recoveryMarker.InterruptedAt)

	legacyTaskID := "task-interruption-legacy"
	legacyTask := &models.Task{ID: legacyTaskID, WorkspaceID: "ws-cas", WorkflowID: "wf-cas", Title: "Legacy"}
	require.NoError(t, repo.CreateTask(ctx, legacyTask))
	legacyTimestamp := "2026-11-24T10:00:00Z"
	require.NoError(t, repo.SetTaskMetadataKey(ctx, legacyTaskID, models.MetaKeyInterruptedAt, legacyTimestamp))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "legacy-session", TaskID: legacyTaskID, QueueIncarnationID: "legacy-incarnation",
	}))
	changed, err = repo.SetTaskInterruptedSessionIfNotArchived(ctx, legacyTaskID, "legacy-session", models.InterruptedSessionMarker{
		IncarnationID: "legacy-incarnation",
		InterruptedAt: "2026-11-25T10:00:00Z",
		Token:         "legacy-scoped-token",
	})
	require.NoError(t, err)
	require.True(t, changed)
	task, err := repo.GetTask(ctx, legacyTaskID)
	require.NoError(t, err)
	require.Equal(t, legacyTimestamp, task.Metadata[models.MetaKeyLegacyInterruptedAt])
	changed, err = repo.ResolveTaskInterruptedSession(ctx, legacyTaskID, "legacy-session", "legacy-incarnation", "legacy-scoped-token", "")
	require.NoError(t, err)
	require.True(t, changed)
	task, err = repo.GetTask(ctx, legacyTaskID)
	require.NoError(t, err)
	require.Equal(t, legacyTimestamp, task.Metadata[models.MetaKeyInterruptedAt])
	changed, err = repo.ResolveTaskInterruptedSession(ctx, legacyTaskID, "healthy-session", "healthy-incarnation", "", legacyTimestamp)
	require.NoError(t, err)
	require.True(t, changed)
	assertTaskInterruptionForID(t, repo, legacyTaskID, nil, "")
}

func assertTaskInterruption(
	t *testing.T,
	repo *Repository,
	want map[string]models.InterruptedSessionMarker,
	wantProjection string,
) {
	t.Helper()
	assertTaskInterruptionForID(t, repo, casTaskID, want, wantProjection)
}

func assertTaskInterruptionForID(
	t *testing.T,
	repo *Repository,
	taskID string,
	want map[string]models.InterruptedSessionMarker,
	wantProjection string,
) {
	t.Helper()
	task, err := repo.GetTask(context.Background(), taskID)
	require.NoError(t, err)
	got, _, err := models.LoadInterruptedSessionMarkers(task.Metadata)
	require.NoError(t, err)
	require.Equal(t, want, got)
	if wantProjection == "" {
		_, present := task.Metadata[models.MetaKeyInterruptedAt]
		require.False(t, present)
		return
	}
	require.Equal(t, wantProjection, task.Metadata[models.MetaKeyInterruptedAt])
}

// TestClearManualMoveLifecycleMarkersPreservesActivitySQLite covers
// AC-UI-SIDEBAR-LAST-ACTIVITY-SORT-001.9 for SQLite.
func TestClearManualMoveLifecycleMarkersPreservesActivitySQLite(t *testing.T) {
	repo := newRepoForMetadataCASTests(t)
	seedMetadataCASTask(t, repo, map[string]interface{}{
		models.MetaKeyManualMoveLifecyclePending:   map[string]interface{}{"from_step_id": "source"},
		models.MetaKeyManualMoveLifecycleCompleted: true,
		"other_key": "keep me",
	})
	runManualMoveLifecycleMarkerContract(t, repo)
}

// TestClearManualMoveLifecycleMarkersPreservesActivityPostgres covers
// AC-UI-SIDEBAR-LAST-ACTIVITY-SORT-001.9 for PostgreSQL.
func TestClearManualMoveLifecycleMarkersPreservesActivityPostgres(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo := newPostgresMetadataCASRepo(t, db)
	seedMetadataCASTask(t, repo, map[string]interface{}{
		models.MetaKeyManualMoveLifecyclePending:   map[string]interface{}{"from_step_id": "source"},
		models.MetaKeyManualMoveLifecycleCompleted: true,
		"other_key": "keep me",
	})
	runManualMoveLifecycleMarkerContract(t, repo)
}

func newPostgresMetadataCASRepo(t *testing.T, db *sqlx.DB) *Repository {
	t.Helper()
	repo, err := NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("init postgres schema: %v", err)
	}
	return repo
}
