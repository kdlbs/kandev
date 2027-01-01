package sqlite

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/models"
)

const detailPackCrashHelperEnv = "KANDEV_TEST_DETAIL_PACK_CRASH"

func openDetailPackRepo(t *testing.T, path string) (*Repository, *sqlx.DB) {
	t.Helper()
	raw, err := db.OpenSQLite(path)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	conn := sqlx.NewDb(raw, "sqlite3")
	repo, err := NewWithDB(conn, conn, nil)
	if err != nil {
		_ = conn.Close()
		t.Fatalf("new repository: %v", err)
	}
	ensureDetailPackQueueTables(t, conn)
	return repo, conn
}

func reopenDetailPackRepo(t *testing.T, path string) (*Repository, *sqlx.DB) {
	t.Helper()
	raw, err := db.OpenSQLite(path)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	conn := sqlx.NewDb(raw, "sqlite3")
	return NewWithInitializedDB(conn, conn, nil), conn
}

func ensureDetailPackQueueTables(t *testing.T, conn *sqlx.DB) {
	t.Helper()
	for _, statement := range []string{
		`CREATE TABLE IF NOT EXISTS queued_messages(task_id TEXT, session_id TEXT, queued_at TIMESTAMP, queued_by TEXT)`,
		`CREATE TABLE IF NOT EXISTS pending_moves(task_id TEXT, session_id TEXT)`,
		`CREATE TABLE IF NOT EXISTS runs(status TEXT, payload TEXT, session_id TEXT, requested_at TIMESTAMP)`,
		`CREATE INDEX IF NOT EXISTS idx_run_status_requested ON runs(status, requested_at)`,
	} {
		if _, err := conn.Exec(statement); err != nil {
			t.Fatalf("create fixture table: %v", err)
		}
	}
}

func seedDetailPackTask(t *testing.T, repo *Repository, taskID, sessionID string, activity time.Time) {
	t.Helper()
	ctx := context.Background()
	if err := repo.CreateTask(ctx, &models.Task{ID: taskID, Title: taskID}); err != nil {
		t.Fatalf("CreateTask(%s): %v", taskID, err)
	}
	environmentID := "env-" + taskID
	if err := repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: environmentID, TaskID: taskID,
		ExecutorType: string(models.ExecutorTypeLocal),
		Status:       models.TaskEnvironmentStatusReady,
	}); err != nil {
		t.Fatalf("CreateTaskEnvironment(%s): %v", environmentID, err)
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: sessionID, TaskID: taskID, TaskEnvironmentID: environmentID,
	}); err != nil {
		t.Fatalf("CreateTaskSession(%s): %v", sessionID, err)
	}
	if _, err := repo.db.ExecContext(ctx, repo.db.Rebind(`
		UPDATE tasks SET state = 'COMPLETED', archived_at = NULL,
			created_at = ?, updated_at = ?, queued_for_step_id = '', queued_at = NULL
		WHERE id = ?`), activity, activity, taskID); err != nil {
		t.Fatalf("age task %s: %v", taskID, err)
	}
	if _, err := repo.db.ExecContext(ctx, repo.db.Rebind(`
		UPDATE task_sessions SET state = 'COMPLETED', started_at = ?, completed_at = ?, updated_at = ?
		WHERE id = ?`), activity, activity, activity, sessionID); err != nil {
		t.Fatalf("age session %s: %v", sessionID, err)
	}
}

func seedDetailArchiveSnapshot(
	t *testing.T,
	repo *Repository,
	id, sessionID string,
	createdAt time.Time,
	patch string,
) map[string]interface{} {
	t.Helper()
	files := map[string]interface{}{
		"src/main.go": map[string]interface{}{
			"status": "modified", "additions": float64(12), "deletions": float64(3),
			"diff": strings.Repeat("+line\n", 40) + patch,
		},
	}
	snapshot := &models.GitSnapshot{
		ID: id, SessionID: sessionID, SnapshotType: models.SnapshotTypeArchive,
		Branch: "main", HeadCommit: "head-" + id, BaseCommit: "base-" + id,
		Files: files, CreatedAt: createdAt,
	}
	if err := repo.CreateGitSnapshot(context.Background(), snapshot); err != nil {
		t.Fatalf("CreateGitSnapshot(%s): %v", id, err)
	}
	got, err := repo.GetLatestGitSnapshot(context.Background(), sessionID)
	if err != nil {
		t.Fatalf("read seeded snapshot %s: %v", id, err)
	}
	return got.Files
}

func TestDetailPackingCrash(t *testing.T) {
	fixedNow := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	if os.Getenv(detailPackCrashHelperEnv) == "1" {
		runDetailPackCrashHelper(t, fixedNow)
		return
	}
	path := filepath.Join(t.TempDir(), "detail-pack-crash.db")
	repo, conn := openDetailPackRepo(t, path)
	ctx := context.Background()
	activity := fixedNow.AddDate(0, 0, -30)
	seedDetailPackTask(t, repo, "task-crash", "session-crash", activity)
	want := map[string]map[string]interface{}{
		"crash-1": seedDetailArchiveSnapshot(t, repo, "crash-1", "session-crash", activity, "one"),
		"crash-2": seedDetailArchiveSnapshot(t, repo, "crash-2", "session-crash", activity.Add(time.Minute), "two"),
	}
	if err := conn.Close(); err != nil {
		t.Fatalf("close seeded connection: %v", err)
	}

	runDetailPackCrashSubprocess(t, path, "before_commit")
	repo, conn = reopenDetailPackRepo(t, path)
	assertDetailPackRowsState(t, repo, want, map[string]string{"crash-1": "original", "crash-2": "original"})
	assertDetailPackRecordCount(t, repo, 0)
	if err := conn.Close(); err != nil {
		t.Fatalf("close rolled-back connection: %v", err)
	}

	runDetailPackCrashSubprocess(t, path, "after_commit")
	repo, conn = reopenDetailPackRepo(t, path)
	assertDetailPackRowsState(t, repo, want, map[string]string{"crash-1": "packed", "crash-2": "original"})
	assertDetailPackRecordCount(t, repo, 0)
	for {
		result, err := repo.RunDetailPackingBatch(ctx, models.DetailPackingBatchOptions{
			Now: fixedNow, MaxRows: 10,
		})
		if err != nil {
			t.Fatalf("resume detail packing: %v", err)
		}
		if result.RowsPacked == 0 {
			break
		}
		if result.SessionsCompleted == 1 {
			break
		}
	}
	assertDetailPackRowsState(t, repo, want, map[string]string{"crash-1": "packed", "crash-2": "packed"})
	assertDetailPackRecordCount(t, repo, 1)
	got, err := repo.GetLatestGitSnapshot(ctx, "session-crash")
	if err != nil {
		t.Fatalf("read packed latest snapshot: %v", err)
	}
	if got.ID != "crash-2" {
		t.Fatalf("latest snapshot = %s, want crash-2", got.ID)
	}
	assertJSONMapEqual(t, "latest.Files", got.Files, want["crash-2"])
	for _, table := range []string{"task_message_shell_output", "task_message_shell_output_chunks"} {
		if _, err := conn.Exec(`ALTER TABLE ` + table + ` RENAME TO ` + table + `_hidden`); err != nil {
			t.Fatalf("hide %s: %v", table, err)
		}
	}
	result, err := repo.RunDetailPackingBatch(ctx, models.DetailPackingBatchOptions{Now: fixedNow})
	if err != nil {
		t.Fatalf("idle restart scanned command output tables: %v", err)
	}
	if result.Candidates != 0 || result.RowsPacked != 0 || result.RowsSkipped != 0 || result.Continuation {
		t.Fatalf("idle restart result = %+v, want no work and no continuation", result)
	}
	if err := conn.Close(); err != nil {
		t.Fatalf("close final connection: %v", err)
	}
}

func runDetailPackCrashHelper(t *testing.T, fixedNow time.Time) {
	t.Helper()
	path := os.Getenv("KANDEV_TEST_DETAIL_PACK_PATH")
	target := os.Getenv("KANDEV_TEST_DETAIL_PACK_STEP")
	repo, conn := reopenDetailPackRepo(t, path)
	repo.detailPackingFailpoint = func(step string) error {
		if step == target {
			os.Exit(23)
		}
		return nil
	}
	if _, err := repo.RunDetailPackingBatch(context.Background(), models.DetailPackingBatchOptions{
		Now: fixedNow, MaxRows: 1,
	}); err != nil {
		fmt.Fprintf(os.Stderr, "detail packing helper failed: %v\n", err)
		os.Exit(2)
	}
	_ = conn.Close()
	os.Exit(0)
}

func runDetailPackCrashSubprocess(t *testing.T, path, step string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestDetailPackingCrash$", "-test.count=1")
	cmd.Env = append(os.Environ(),
		detailPackCrashHelperEnv+"=1",
		"KANDEV_TEST_DETAIL_PACK_PATH="+path,
		"KANDEV_TEST_DETAIL_PACK_STEP="+step,
	)
	output, err := cmd.CombinedOutput()
	exitErr, ok := err.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 23 {
		t.Fatalf("crash helper %s exited with %v, output:\n%s", step, err, output)
	}
}

func assertDetailPackRowsState(
	t *testing.T,
	repo *Repository,
	originals map[string]map[string]interface{},
	want map[string]string,
) {
	t.Helper()
	for id, state := range want {
		var filesRaw string
		var packed []byte
		if err := repo.db.QueryRow(repo.db.Rebind(`
			SELECT files, files_packed FROM task_session_git_snapshots WHERE id = ?`), id).
			Scan(&filesRaw, &packed); err != nil {
			t.Fatalf("read row %s: %v", id, err)
		}
		switch state {
		case "original":
			if packed != nil {
				t.Fatalf("row %s packed unexpectedly", id)
			}
			expected, _ := json.Marshal(originals[id])
			if filesRaw != string(expected) {
				t.Fatalf("row %s files changed from original", id)
			}
		case "packed":
			if len(packed) == 0 {
				t.Fatalf("row %s has no packed value", id)
			}
			if strings.Contains(filesRaw, `"diff"`) {
				t.Fatalf("row %s summary still contains diff: %s", id, filesRaw)
			}
		default:
			t.Fatalf("unknown expected state %q", state)
		}
	}
}

func assertDetailPackRecordCount(t *testing.T, repo *Repository, want int) {
	t.Helper()
	if got := countRows(t, repo, `SELECT COUNT(1) FROM task_session_detail_packs`); got != want {
		t.Fatalf("detail pack records = %d, want %d", got, want)
	}
}

func TestDetailPackBatchLimitsAndOversizedRows(t *testing.T) {
	fixedNow := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	activity := fixedNow.AddDate(0, 0, -30)
	t.Run("row limit leaves continuation and record for next batch", func(t *testing.T) {
		repo, conn := openDetailPackRepo(t, filepath.Join(t.TempDir(), "rows.db"))
		defer func() { _ = conn.Close() }()
		seedDetailPackTask(t, repo, "task-rows", "session-rows", activity)
		for index := 1; index <= 3; index++ {
			seedDetailArchiveSnapshot(t, repo, fmt.Sprintf("row-%d", index), "session-rows",
				activity.Add(time.Duration(index)*time.Minute), fmt.Sprintf("patch-%d", index))
		}
		first, err := repo.RunDetailPackingBatch(context.Background(), models.DetailPackingBatchOptions{
			Now: fixedNow, MaxRows: 2,
		})
		if err != nil {
			t.Fatalf("first batch: %v", err)
		}
		if first.RowsPacked != 2 || first.SessionsCompleted != 0 || !first.Continuation {
			t.Fatalf("first batch = %+v, want 2 rows and continuation", first)
		}
		if countRows(t, repo, `SELECT COUNT(1) FROM task_session_detail_packs`) != 0 {
			t.Fatal("partial session wrote a completion record")
		}
		second, err := repo.RunDetailPackingBatch(context.Background(), models.DetailPackingBatchOptions{
			Now: fixedNow, MaxRows: 2,
		})
		if err != nil {
			t.Fatalf("second batch: %v", err)
		}
		if second.RowsPacked != 1 || second.SessionsCompleted != 1 {
			t.Fatalf("second batch = %+v, want final row and completed session", second)
		}
		if countRows(t, repo, `SELECT COUNT(1) FROM task_session_detail_packs`) != 1 {
			t.Fatal("completed session did not write a record")
		}
	})
	t.Run("byte limit stops before another row and oversized row runs alone", func(t *testing.T) {
		repo, conn := openDetailPackRepo(t, filepath.Join(t.TempDir(), "bytes.db"))
		defer func() { _ = conn.Close() }()
		seedDetailPackTask(t, repo, "task-bytes", "session-bytes", activity)
		want := map[string]map[string]interface{}{}
		want["byte-1"] = seedDetailArchiveSnapshot(t, repo, "byte-1", "session-bytes", activity, strings.Repeat("a", 100))
		want["byte-2"] = seedDetailArchiveSnapshot(t, repo, "byte-2", "session-bytes", activity.Add(time.Minute), strings.Repeat("b", 3000))
		want["byte-3"] = seedDetailArchiveSnapshot(t, repo, "byte-3", "session-bytes", activity.Add(2*time.Minute), strings.Repeat("c", 100))
		first, err := repo.RunDetailPackingBatch(context.Background(), models.DetailPackingBatchOptions{
			Now: fixedNow, MaxBytes: 1024,
		})
		if err != nil {
			t.Fatalf("first batch: %v", err)
		}
		if first.RowsPacked != 1 || first.SessionsCompleted != 0 || !first.Continuation {
			t.Fatalf("first batch = %+v, want byte-bounded first row", first)
		}
		second, err := repo.RunDetailPackingBatch(context.Background(), models.DetailPackingBatchOptions{
			Now: fixedNow, MaxBytes: 1024,
		})
		if err != nil {
			t.Fatalf("oversized batch: %v", err)
		}
		if second.RowsPacked != 1 || second.SessionsCompleted != 0 || !second.Continuation {
			t.Fatalf("oversized batch = %+v, want single oversized row and continuation", second)
		}
		third, err := repo.RunDetailPackingBatch(context.Background(), models.DetailPackingBatchOptions{
			Now: fixedNow, MaxBytes: 1024,
		})
		if err != nil {
			t.Fatalf("last batch: %v", err)
		}
		if third.RowsPacked != 1 || third.SessionsCompleted != 1 {
			t.Fatalf("last batch = %+v, want final row and record", third)
		}
		assertDetailPackRowsState(t, repo, want, map[string]string{
			"byte-1": "packed", "byte-2": "packed", "byte-3": "packed",
		})
	})
}

func TestDetailPackSkipsInvalidAndUnshrinkableRowsWithoutRetry(t *testing.T) {
	fixedNow := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	activity := fixedNow.AddDate(0, 0, -30)
	repo, conn := openDetailPackRepo(t, filepath.Join(t.TempDir(), "skip.db"))
	defer func() { _ = conn.Close() }()
	seedDetailPackTask(t, repo, "task-skip", "session-skip", activity)
	valid := seedDetailArchiveSnapshot(t, repo, "skip-valid", "session-skip", activity, strings.Repeat("+valid\n", 80))
	_ = seedDetailArchiveSnapshot(t, repo, "skip-malformed", "session-skip", activity.Add(time.Minute), "bad")
	_ = seedDetailArchiveSnapshot(t, repo, "skip-small", "session-skip", activity.Add(2*time.Minute), "")
	if _, err := repo.db.Exec(repo.db.Rebind(`UPDATE task_session_git_snapshots SET files = ? WHERE id = ?`), `{not-json`, "skip-malformed"); err != nil {
		t.Fatalf("corrupt malformed row: %v", err)
	}
	if _, err := repo.db.Exec(repo.db.Rebind(`UPDATE task_session_git_snapshots SET files = ? WHERE id = ?`), `{"a":{"status":"added"}}`, "skip-small"); err != nil {
		t.Fatalf("store unshrinkable row: %v", err)
	}
	first, err := repo.RunDetailPackingBatch(context.Background(), models.DetailPackingBatchOptions{Now: fixedNow, MaxRows: 10})
	if err != nil {
		t.Fatalf("detail pack batch: %v", err)
	}
	if first.RowsPacked != 1 || first.RowsSkipped != 2 || first.SessionsCompleted != 1 {
		t.Fatalf("first batch = %+v, want 1 packed, 2 skipped, session completed", first)
	}
	assertDetailPackRowsState(t, repo, map[string]map[string]interface{}{"skip-valid": valid}, map[string]string{"skip-valid": "packed"})
	for id, want := range map[string]string{"skip-malformed": `{not-json`, "skip-small": `{"a":{"status":"added"}}`} {
		var files string
		var packed []byte
		if err := repo.db.QueryRow(repo.db.Rebind(`SELECT files, files_packed FROM task_session_git_snapshots WHERE id = ?`), id).Scan(&files, &packed); err != nil {
			t.Fatalf("read skipped row %s: %v", id, err)
		}
		if files != want || packed != nil {
			t.Fatalf("skipped row %s changed: files=%q packed=%v", id, files, packed)
		}
	}
	second, err := repo.RunDetailPackingBatch(context.Background(), models.DetailPackingBatchOptions{Now: fixedNow})
	if err != nil {
		t.Fatalf("second batch: %v", err)
	}
	if second.Candidates != 0 || second.RowsPacked != 0 || second.RowsSkipped != 0 || second.Continuation {
		t.Fatalf("second batch = %+v, want no retried rows", second)
	}
}

func TestDetailPackLeavesRowUntouchedOnPackedVerificationMismatch(t *testing.T) {
	fixedNow := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	activity := fixedNow.AddDate(0, 0, -30)
	repo, conn := openDetailPackRepo(t, filepath.Join(t.TempDir(), "mismatch.db"))
	defer func() { _ = conn.Close() }()
	seedDetailPackTask(t, repo, "task-mismatch", "session-mismatch", activity)
	original := seedDetailArchiveSnapshot(t, repo, "mismatch-row", "session-mismatch", activity, "one")
	repo.detailPackSnapshotEncoder = func(original []byte) ([]byte, error) {
		packed, err := encodePackedGitSnapshot(original)
		if err != nil {
			return nil, err
		}
		packed[0] ^= 0xff
		return packed, nil
	}
	result, err := repo.RunDetailPackingBatch(context.Background(), models.DetailPackingBatchOptions{Now: fixedNow})
	if err != nil {
		t.Fatalf("detail pack batch: %v", err)
	}
	if result.RowsPacked != 0 || result.RowsSkipped != 1 || result.SessionsCompleted != 1 {
		t.Fatalf("batch = %+v, want verification mismatch skipped and session completed", result)
	}
	assertDetailPackRowsState(t, repo, map[string]map[string]interface{}{"mismatch-row": original}, map[string]string{"mismatch-row": "original"})
	repo.detailPackSnapshotEncoder = nil
	again, err := repo.RunDetailPackingBatch(context.Background(), models.DetailPackingBatchOptions{Now: fixedNow})
	if err != nil {
		t.Fatalf("second batch: %v", err)
	}
	if again.Candidates != 0 || again.RowsSkipped != 0 {
		t.Fatalf("second batch = %+v, skipped row was retried", again)
	}
}

func TestDetailPackRechecksEligibilityBeforeCommit(t *testing.T) {
	fixedNow := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	activity := fixedNow.AddDate(0, 0, -30)
	repo, conn := openDetailPackRepo(t, filepath.Join(t.TempDir(), "resume.db"))
	defer func() { _ = conn.Close() }()
	seedDetailPackTask(t, repo, "task-resume", "session-resume", activity)
	original := seedDetailArchiveSnapshot(t, repo, "resume-row", "session-resume", activity, "one")
	repo.detailPackAfterDiffPlan = func() {
		if _, err := repo.db.Exec(repo.db.Rebind(`UPDATE tasks SET state = 'IN_PROGRESS', updated_at = ? WHERE id = ?`), fixedNow, "task-resume"); err != nil {
			t.Errorf("resume task: %v", err)
		}
		if _, err := repo.db.Exec(repo.db.Rebind(`UPDATE task_sessions SET state = 'RUNNING', updated_at = ? WHERE id = ?`), fixedNow, "session-resume"); err != nil {
			t.Errorf("resume session: %v", err)
		}
	}
	result, err := repo.RunDetailPackingBatch(context.Background(), models.DetailPackingBatchOptions{Now: fixedNow})
	if err != nil {
		t.Fatalf("detail pack batch: %v", err)
	}
	if result.RowsPacked != 0 {
		t.Fatalf("batch = %+v, resumed task row must stay unchanged", result)
	}
	assertDetailPackRowsState(t, repo, map[string]map[string]interface{}{"resume-row": original}, map[string]string{"resume-row": "original"})
	assertDetailPackRecordCount(t, repo, 0)
}

func TestDetailPackCursorCarriesAcrossManyRecentSessions(t *testing.T) {
	fixedNow := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	activity := fixedNow.AddDate(0, 0, -30)
	recentActivity := fixedNow.AddDate(0, 0, -2)
	repo, conn := openDetailPackRepo(t, filepath.Join(t.TempDir(), "cursor.db"))
	defer func() { _ = conn.Close() }()
	for index := 0; index < 80; index++ {
		id := fmt.Sprintf("a-recent-%03d", index)
		seedDetailPackTask(t, repo, "task-"+id, "session-"+id, recentActivity)
	}
	seedDetailPackTask(t, repo, "task-due", "z-due", activity)
	original := seedDetailArchiveSnapshot(t, repo, "due-row", "z-due", activity, strings.Repeat("+due\n", 80))
	ended := false
	for attempt := 0; attempt < 200; attempt++ {
		before := repo.detailPackCursor
		result, err := repo.RunDetailPackingBatch(context.Background(), models.DetailPackingBatchOptions{
			Now: fixedNow, WorkTimeout: time.Nanosecond,
		})
		if err != nil {
			t.Fatalf("batch %d: %v", attempt, err)
		}
		if result.Continuation && repo.detailPackCursor == before && result.RowsPacked == 0 && result.SessionsCompleted == 0 {
			t.Fatalf("batch %d returned continuation without progress: %+v", attempt, result)
		}
		if !result.Continuation {
			ended = true
			break
		}
	}
	if !ended {
		t.Fatal("detail packing pass did not end")
	}
	assertDetailPackRowsState(t, repo, map[string]map[string]interface{}{"due-row": original}, map[string]string{"due-row": "packed"})
	assertDetailPackRecordCount(t, repo, 1)
	var recentRecords int
	if err := repo.db.Get(&recentRecords, repo.db.Rebind(`SELECT COUNT(1) FROM task_session_detail_packs WHERE session_id LIKE 'session-a-recent-%'`)); err != nil {
		t.Fatalf("count recent records: %v", err)
	}
	if recentRecords != 0 {
		t.Fatalf("recent session records = %d, want 0", recentRecords)
	}
}

func TestDetailPackBoundsBatchesOfSessionsWithoutDetail(t *testing.T) {
	fixedNow := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	repo, conn := openDetailPackRepo(t, filepath.Join(t.TempDir(), "empty.db"))
	defer func() { _ = conn.Close() }()
	const sessions = 10
	for index := 0; index < sessions; index++ {
		id := fmt.Sprintf("empty-%02d", index)
		seedDetailPackTask(t, repo, "task-"+id, "session-"+id, fixedNow.AddDate(0, 0, -30))
	}
	completed := 0
	for attempt := 0; attempt < 5*sessions; attempt++ {
		result, err := repo.RunDetailPackingBatch(context.Background(), models.DetailPackingBatchOptions{
			Now: fixedNow, WorkTimeout: time.Nanosecond,
		})
		if err != nil {
			t.Fatalf("batch %d: %v", attempt, err)
		}
		if result.SessionsCompleted > 1 {
			t.Fatalf("batch %d completed %d sessions after its time budget", attempt, result.SessionsCompleted)
		}
		completed += result.SessionsCompleted
		if !result.Continuation {
			break
		}
	}
	if completed != sessions {
		t.Fatalf("completed sessions = %d, want %d", completed, sessions)
	}
}
