package detailpacking

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	analyticsmodels "github.com/kandev/kandev/internal/analytics/models"
	analyticsqlite "github.com/kandev/kandev/internal/analytics/repository/sqlite"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
)

type detailPackFixture struct {
	t        *testing.T
	repo     *tasksqlite.Repository
	conn     *sqlx.DB
	now      time.Time
	activity time.Time
}

func newDetailPackFixture(t *testing.T) *detailPackFixture {
	t.Helper()
	fixedNow := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "detail-pack.db")
	raw, err := db.OpenSQLite(path)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	conn := sqlx.NewDb(raw, "sqlite3")
	repo, err := tasksqlite.NewWithDB(conn, conn, nil)
	if err != nil {
		_ = conn.Close()
		t.Fatalf("new task repository: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	ensureDetailPackTables(t, conn)
	return &detailPackFixture{t: t, repo: repo, conn: conn, now: fixedNow, activity: fixedNow.AddDate(0, 0, -30)}
}

func ensureDetailPackTables(t *testing.T, conn *sqlx.DB) {
	t.Helper()
	for _, statement := range []string{
		`CREATE TABLE IF NOT EXISTS queued_messages(task_id TEXT, session_id TEXT, queued_at TIMESTAMP, queued_by TEXT)`,
		`CREATE TABLE IF NOT EXISTS pending_moves(task_id TEXT, session_id TEXT)`,
		`CREATE TABLE IF NOT EXISTS runs(status TEXT, payload TEXT, session_id TEXT, requested_at TIMESTAMP)`,
		`CREATE INDEX IF NOT EXISTS idx_run_status_requested ON runs(status, requested_at)`,
		`CREATE TABLE IF NOT EXISTS settings(key TEXT PRIMARY KEY, value TEXT, updated_at TIMESTAMP)`,
	} {
		if _, err := conn.Exec(statement); err != nil {
			t.Fatalf("create fixture table: %v", err)
		}
	}
}

type detailTaskSeed struct {
	taskID, sessionID string
	state             string
	archivedAt        *time.Time
	queued            bool
	createdAt         time.Time
	updatedAt         time.Time
}

func (f *detailPackFixture) seedTask(seed detailTaskSeed) {
	f.t.Helper()
	ctx := context.Background()
	if err := f.repo.CreateTask(ctx, &models.Task{ID: seed.taskID, Title: seed.taskID}); err != nil {
		f.t.Fatalf("CreateTask(%s): %v", seed.taskID, err)
	}
	environmentID := "env-" + seed.taskID
	if err := f.repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: environmentID, TaskID: seed.taskID,
		ExecutorType: string(models.ExecutorTypeLocal),
		Status:       models.TaskEnvironmentStatusReady,
	}); err != nil {
		f.t.Fatalf("CreateTaskEnvironment(%s): %v", environmentID, err)
	}
	if err := f.repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: seed.sessionID, TaskID: seed.taskID, TaskEnvironmentID: environmentID,
	}); err != nil {
		f.t.Fatalf("CreateTaskSession(%s): %v", seed.sessionID, err)
	}
	queuedFor := ""
	var queuedAt interface{}
	if seed.queued {
		queuedFor = "step-queue"
		queuedAt = seed.updatedAt
	}
	if _, err := f.conn.Exec(f.conn.Rebind(`
		UPDATE tasks SET state = ?, archived_at = ?, created_at = ?, updated_at = ?,
			queued_for_step_id = ?, queued_at = ?
		WHERE id = ?`), seed.state, seed.archivedAt, seed.createdAt, seed.updatedAt, queuedFor, queuedAt, seed.taskID); err != nil {
		f.t.Fatalf("update task %s: %v", seed.taskID, err)
	}
	if _, err := f.conn.Exec(f.conn.Rebind(`
		UPDATE task_sessions SET state = 'COMPLETED', started_at = ?, completed_at = ?, updated_at = ?
		WHERE id = ?`), seed.createdAt, seed.createdAt, seed.createdAt, seed.sessionID); err != nil {
		f.t.Fatalf("update session %s: %v", seed.sessionID, err)
	}
}

func detailPackFiles(marker string, patchLines int) map[string]interface{} {
	return map[string]interface{}{
		"src/main.go": map[string]interface{}{
			"path": "src/main.go", "status": "modified",
			"additions": float64(12), "deletions": float64(3),
			"diff": strings.Repeat("+line\n", patchLines) + marker,
			"staged_change": map[string]interface{}{
				"status": "modified", "additions": float64(2), "deletions": float64(1),
				"diff": "@@ staged " + marker,
			},
		},
		"diff": map[string]interface{}{
			"path": "diff", "status": "added", "additions": float64(1), "deletions": float64(0),
			"diff": "@@ file named diff " + marker,
		},
	}
}

type seededSnapshot struct {
	ID         string
	SessionID  string
	Type       models.SnapshotType
	Repository string
	Files      map[string]interface{}
}

func (f *detailPackFixture) seedSnapshot(snapshot seededSnapshot) {
	f.t.Helper()
	metadata := map[string]interface{}{"repository_name": snapshot.Repository}
	item := &models.GitSnapshot{
		ID: snapshot.ID, SessionID: snapshot.SessionID,
		SnapshotType: snapshot.Type, Branch: "main",
		HeadCommit: "head-" + snapshot.ID, BaseCommit: "base-" + snapshot.ID,
		Files: snapshot.Files, Metadata: metadata,
		CreatedAt: f.activity.Add(time.Duration(len(snapshot.ID)) * time.Second),
	}
	if snapshot.Files == nil {
		item.Files = nil
	}
	if err := f.repo.CreateGitSnapshot(context.Background(), item); err != nil {
		f.t.Fatalf("CreateGitSnapshot(%s): %v", snapshot.ID, err)
	}
}

type rawDetailRow struct {
	ID         string
	Files      string
	Digest     string
	PackedNull bool
	PackedLen  int
}

func (f *detailPackFixture) rawRows() map[string]rawDetailRow {
	f.t.Helper()
	rows, err := f.conn.Query(`SELECT id, files, content_digest, files_packed IS NULL, COALESCE(LENGTH(files_packed), 0) FROM task_session_git_snapshots`)
	if err != nil {
		f.t.Fatalf("query raw snapshots: %v", err)
	}
	defer func() { _ = rows.Close() }()
	result := map[string]rawDetailRow{}
	for rows.Next() {
		var row rawDetailRow
		if err := rows.Scan(&row.ID, &row.Files, &row.Digest, &row.PackedNull, &row.PackedLen); err != nil {
			f.t.Fatalf("scan raw snapshot: %v", err)
		}
		result[row.ID] = row
	}
	if err := rows.Err(); err != nil {
		f.t.Fatalf("iterate raw snapshots: %v", err)
	}
	return result
}

func filesBySnapshot(t *testing.T, repo *tasksqlite.Repository, sessions []string) map[string]map[string]interface{} {
	t.Helper()
	result := map[string]map[string]interface{}{}
	for _, sessionID := range sessions {
		rows, err := repo.GetGitSnapshotsBySession(context.Background(), sessionID, 0)
		if err != nil {
			t.Fatalf("GetGitSnapshotsBySession(%s): %v", sessionID, err)
		}
		for _, row := range rows {
			result[row.ID] = row.Files
		}
	}
	return result
}

func TestDetailPackingDiffContent(t *testing.T) {
	f := newDetailPackFixture(t)
	ctx := context.Background()
	oldArchived := f.activity
	f.seedTask(detailTaskSeed{taskID: "task-quiet", sessionID: "session-quiet", state: "COMPLETED", createdAt: f.activity, updatedAt: f.activity})
	f.seedTask(detailTaskSeed{taskID: "task-archived", sessionID: "session-archived", state: "IN_PROGRESS", archivedAt: &oldArchived, createdAt: f.activity, updatedAt: f.activity})
	f.seedTask(detailTaskSeed{taskID: "task-multi", sessionID: "session-multi", state: "COMPLETED", createdAt: f.activity, updatedAt: f.activity})
	f.seedTask(detailTaskSeed{taskID: "task-empty", sessionID: "session-empty", state: "COMPLETED", createdAt: f.activity, updatedAt: f.activity})
	f.seedTask(detailTaskSeed{taskID: "task-active", sessionID: "session-active", state: "IN_PROGRESS", createdAt: f.activity, updatedAt: f.now})
	f.seedTask(detailTaskSeed{taskID: "task-queued", sessionID: "session-queued", state: "COMPLETED", archivedAt: &oldArchived, queued: true, createdAt: f.activity, updatedAt: f.activity})
	f.seedTask(detailTaskSeed{taskID: "task-recent", sessionID: "session-recent", state: "COMPLETED", createdAt: f.activity, updatedAt: f.now.AddDate(0, 0, -1)})

	f.seedSnapshot(seededSnapshot{ID: "snap-quiet", SessionID: "session-quiet", Type: models.SnapshotTypeArchive, Files: detailPackFiles("quiet", 200)})
	f.seedSnapshot(seededSnapshot{ID: "snap-archived", SessionID: "session-archived", Type: models.SnapshotTypeArchive, Files: detailPackFiles("archived", 180)})
	f.seedSnapshot(seededSnapshot{ID: "snap-multi-a", SessionID: "session-multi", Type: models.SnapshotTypeArchive, Repository: "repo-a", Files: detailPackFiles("multi-a", 160)})
	f.seedSnapshot(seededSnapshot{ID: "snap-multi-b", SessionID: "session-multi", Type: models.SnapshotTypeArchive, Repository: "repo-b", Files: detailPackFiles("multi-b", 170)})
	f.seedSnapshot(seededSnapshot{ID: "snap-multi-status", SessionID: "session-multi", Type: models.SnapshotTypeStatusUpdate, Repository: "repo-a", Files: detailPackFiles("status", 5)})
	f.seedSnapshot(seededSnapshot{ID: "snap-empty", SessionID: "session-empty", Type: models.SnapshotTypeArchive, Files: nil})
	f.seedSnapshot(seededSnapshot{ID: "snap-active", SessionID: "session-active", Type: models.SnapshotTypeArchive, Files: detailPackFiles("active", 120)})
	f.seedSnapshot(seededSnapshot{ID: "snap-queued", SessionID: "session-queued", Type: models.SnapshotTypeArchive, Files: detailPackFiles("queued", 120)})
	f.seedSnapshot(seededSnapshot{ID: "snap-recent", SessionID: "session-recent", Type: models.SnapshotTypeArchive, Files: detailPackFiles("recent", 120)})

	sessions := []string{"session-quiet", "session-archived", "session-multi", "session-empty", "session-active", "session-queued", "session-recent"}
	taskIDs := []string{"task-quiet", "task-archived", "task-multi", "task-empty", "task-active", "task-queued", "task-recent"}
	originals := filesBySnapshot(t, f.repo, sessions)
	rawBefore := f.rawRows()
	activityBefore, err := f.repo.LoadTaskLastActivity(ctx, taskIDs)
	if err != nil {
		t.Fatalf("LoadTaskLastActivity before: %v", err)
	}
	latestBefore, err := f.repo.GetLatestGitSnapshot(ctx, "session-quiet")
	if err != nil {
		t.Fatalf("latest before: %v", err)
	}
	statusBefore, err := f.repo.GetLatestGitStatusSnapshotsByTaskEnvironmentIDs(ctx, []string{"env-task-multi"})
	if err != nil {
		t.Fatalf("status before: %v", err)
	}
	analytics, err := analyticsqlite.NewWithDB(f.conn, f.conn)
	if err != nil {
		t.Fatalf("new analytics repository: %v", err)
	}
	statsBefore, err := analytics.ListSessionCodeStats(ctx, analyticsmodels.SessionCodeStatsFilter{})
	if err != nil {
		t.Fatalf("code stats before: %v", err)
	}

	runDetailWorkerUntilIdle(t, f, sessions)
	assertDetailDiffRowsAfter(t, f, originals, rawBefore)
	assertDetailProtectedRowsAfter(t, f, rawBefore, originals)
	assertDetailReadsAfter(t, f, originals, latestBefore, statusBefore)
	assertDetailStatsAfter(t, f, taskIDs, activityBefore, analytics, statsBefore)
}

func runDetailWorkerUntilIdle(t *testing.T, f *detailPackFixture, sessions []string) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pool := db.NewPool(f.conn, f.conn)
	events := make(chan Snapshot, 16)
	worker := New(f.repo, pool, Options{
		Interval: 5 * time.Millisecond, PauseInterval: 5 * time.Millisecond,
		Yield: time.Millisecond, Now: func() time.Time { return f.now },
		OnSnapshot: func(snapshot Snapshot) { events <- snapshot },
	})
	if err := worker.Start(ctx); err != nil {
		t.Fatalf("start detail packing worker: %v", err)
	}
	deadline := time.After(5 * time.Second)
	for {
		select {
		case snapshot := <-events:
			if snapshot.Failed {
				worker.Stop()
				t.Fatalf("detail packing failed: %s", snapshot.FailureReason)
			}
			if snapshot.Candidates == 0 && snapshot.RowsPacked == 0 && snapshot.RowsSkipped == 0 {
				worker.Stop()
				return
			}
		case <-deadline:
			worker.Stop()
			t.Fatalf("worker did not become idle")
		}
	}
}

func assertDetailDiffRowsAfter(t *testing.T, f *detailPackFixture, originals map[string]map[string]interface{}, before map[string]rawDetailRow) {
	t.Helper()
	rawAfter := f.rawRows()
	for _, id := range []string{"snap-quiet", "snap-archived", "snap-multi-a", "snap-multi-b"} {
		row := rawAfter[id]
		if row.PackedNull || row.PackedLen == 0 {
			t.Fatalf("quiet snapshot %s was not packed", id)
		}
		if row.Digest != before[id].Digest {
			t.Fatalf("snapshot %s content_digest changed", id)
		}
		if hasNestedDiffKey(t, row.Files) {
			t.Fatalf("summary %s still contains diff text: %s", id, row.Files)
		}
		if len(row.Files)+row.PackedLen >= len(before[id].Files) {
			t.Fatalf("quiet snapshot %s did not shrink: before=%d after=%d", id, len(before[id].Files), len(row.Files)+row.PackedLen)
		}
		if originals[id] == nil {
			t.Fatalf("missing original files for %s", id)
		}
	}
	empty := rawAfter["snap-empty"]
	if !empty.PackedNull || empty.Files != "{}" || empty.Digest != before["snap-empty"].Digest {
		t.Fatalf("empty snapshot changed: %+v", empty)
	}
}

func hasNestedDiffKey(t *testing.T, raw string) bool {
	t.Helper()
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		t.Fatalf("summary is not JSON object: %v", err)
	}
	for _, value := range parsed {
		if containsDiffField(value) {
			return true
		}
	}
	return false
}

func containsDiffField(value interface{}) bool {
	switch typed := value.(type) {
	case map[string]interface{}:
		if _, exists := typed["diff"]; exists {
			return true
		}
		for _, nested := range typed {
			if containsDiffField(nested) {
				return true
			}
		}
	case []interface{}:
		for _, nested := range typed {
			if containsDiffField(nested) {
				return true
			}
		}
	}
	return false
}

func assertDetailProtectedRowsAfter(t *testing.T, f *detailPackFixture, before map[string]rawDetailRow, originals map[string]map[string]interface{}) {
	t.Helper()
	rawAfter := f.rawRows()
	for _, id := range []string{"snap-active", "snap-queued", "snap-recent", "snap-multi-status"} {
		if !rawAfter[id].PackedNull {
			t.Fatalf("protected snapshot %s was packed", id)
		}
		if rawAfter[id].Files != before[id].Files || rawAfter[id].Digest != before[id].Digest {
			t.Fatalf("protected snapshot %s changed", id)
		}
	}
	for sessionID, wantCount := range map[string]int{
		"session-quiet": 1, "session-archived": 1, "session-multi": 1, "session-empty": 1,
		"session-active": 0, "session-queued": 0, "session-recent": 0,
	} {
		var count int
		if err := f.conn.Get(&count, f.conn.Rebind(`SELECT COUNT(1) FROM task_session_detail_packs WHERE session_id = ?`), sessionID); err != nil {
			t.Fatalf("count pack records for %s: %v", sessionID, err)
		}
		if count != wantCount {
			t.Fatalf("pack records for %s = %d, want %d", sessionID, count, wantCount)
		}
	}
	for id, original := range originals {
		if id == "snap-empty" {
			continue
		}
		row := rawAfter[id]
		var parsed map[string]interface{}
		if err := json.Unmarshal([]byte(row.Files), &parsed); err == nil && row.PackedNull {
			if !reflect.DeepEqual(parsed, original) {
				t.Fatalf("protected files changed for %s", id)
			}
		}
	}
}

func assertDetailReadsAfter(t *testing.T, f *detailPackFixture, originals map[string]map[string]interface{}, latestBefore *models.GitSnapshot, statusBefore []*models.GitSnapshot) {
	t.Helper()
	ctx := context.Background()
	read := filesBySnapshot(t, f.repo, []string{"session-quiet", "session-archived", "session-multi", "session-empty", "session-active", "session-queued", "session-recent"})
	for id, want := range originals {
		if !reflect.DeepEqual(read[id], want) {
			t.Fatalf("snapshot %s read back differently after packing", id)
		}
	}
	latestAfter, err := f.repo.GetLatestGitSnapshot(ctx, "session-quiet")
	if err != nil || latestAfter.ID != latestBefore.ID || !reflect.DeepEqual(latestAfter.Files, latestBefore.Files) {
		t.Fatalf("latest snapshot changed: before=%+v after=%+v err=%v", latestBefore, latestAfter, err)
	}
	statusAfter, err := f.repo.GetLatestGitStatusSnapshotsByTaskEnvironmentIDs(ctx, []string{"env-task-multi"})
	if err != nil {
		t.Fatalf("status after: %v", err)
	}
	indexStatus := func(rows []*models.GitSnapshot) map[string]*models.GitSnapshot {
		out := map[string]*models.GitSnapshot{}
		for _, row := range rows {
			name, _ := row.Metadata["repository_name"].(string)
			out[name] = row
		}
		return out
	}
	beforeByRepo, afterByRepo := indexStatus(statusBefore), indexStatus(statusAfter)
	if len(beforeByRepo) != 2 || len(afterByRepo) != 2 {
		t.Fatalf("multi repository status count changed: before=%d after=%d", len(beforeByRepo), len(afterByRepo))
	}
	for repoName, before := range beforeByRepo {
		after := afterByRepo[repoName]
		if after == nil || after.ID != before.ID || !reflect.DeepEqual(after.Files, before.Files) {
			t.Fatalf("repository %q status changed: before=%+v after=%+v", repoName, before, after)
		}
	}
}

func assertDetailStatsAfter(
	t *testing.T,
	f *detailPackFixture,
	taskIDs []string,
	activityBefore map[string]time.Time,
	analytics *analyticsqlite.Repository,
	statsBefore []*analyticsmodels.SessionCodeStats,
) {
	t.Helper()
	activityAfter, err := f.repo.LoadTaskLastActivity(context.Background(), taskIDs)
	if err != nil {
		t.Fatalf("LoadTaskLastActivity after: %v", err)
	}
	if len(activityAfter) != len(activityBefore) {
		t.Fatalf("activity task count changed: %d -> %d", len(activityBefore), len(activityAfter))
	}
	for taskID, before := range activityBefore {
		if !activityAfter[taskID].Equal(before) {
			t.Fatalf("activity for %s changed: %v -> %v", taskID, before, activityAfter[taskID])
		}
	}
	statsAfter, err := analytics.ListSessionCodeStats(context.Background(), analyticsmodels.SessionCodeStatsFilter{})
	if err != nil {
		t.Fatalf("code stats after: %v", err)
	}
	bySession := func(rows []*analyticsmodels.SessionCodeStats) map[string]*analyticsmodels.SessionCodeStats {
		out := map[string]*analyticsmodels.SessionCodeStats{}
		for _, row := range rows {
			out[row.SessionID] = row
		}
		return out
	}
	before, after := bySession(statsBefore), bySession(statsAfter)
	for sessionID, want := range before {
		got := after[sessionID]
		if got == nil || got.LinesAddedPeakPending != want.LinesAddedPeakPending || got.LinesDeletedPeakPending != want.LinesDeletedPeakPending {
			t.Fatalf("code stats for %s changed: before=%+v after=%+v", sessionID, want, got)
		}
	}
	quiet := after["session-quiet"]
	if quiet == nil || quiet.LinesAddedPeakPending != 13 || quiet.LinesDeletedPeakPending != 3 {
		t.Fatalf("quiet code stats = %+v, want additions 13 deletions 3", quiet)
	}
}
