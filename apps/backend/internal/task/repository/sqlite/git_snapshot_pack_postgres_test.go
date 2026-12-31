package sqlite

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/testutil"
)

func TestPackedGitSnapshotPostgresRead(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo, err := NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("init postgres schema: %v", err)
	}
	ctx := context.Background()
	const (
		taskID      = "task-pack-pg"
		environment = "env-task-pack-pg"
		sessionID   = "session-pack-pg"
	)
	seedPostgresTask(t, repo, taskID)
	if err := repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: environment, TaskID: taskID,
		ExecutorType: string(models.ExecutorTypeLocal),
		Status:       models.TaskEnvironmentStatusReady,
	}); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: sessionID, TaskID: taskID, TaskEnvironmentID: environment,
	}); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}

	files := map[string]interface{}{
		"src/main.go": map[string]interface{}{
			"status": "modified", "additions": float64(8), "deletions": float64(2),
			"diff": strings.Repeat("+line\n", 128),
		},
	}
	snapshot := &models.GitSnapshot{
		ID: "snap-pack-pg", SessionID: sessionID, TaskEnvironmentID: environment,
		SnapshotType: models.SnapshotTypeArchive, Branch: "main",
		HeadCommit: "head-pack-pg", BaseCommit: "base-pack-pg", Files: files,
		CreatedAt: time.Date(2026, 4, 5, 6, 7, 8, 0, time.UTC),
	}
	if err := repo.CreateGitSnapshot(ctx, snapshot); err != nil {
		t.Fatalf("CreateGitSnapshot: %v", err)
	}
	raw, err := json.Marshal(files)
	if err != nil {
		t.Fatal(err)
	}
	summary, packed, err := packGitSnapshotFiles(string(raw))
	if err != nil {
		t.Fatalf("packGitSnapshotFiles: %v", err)
	}
	if _, err := repo.db.Exec(repo.db.Rebind(`
		UPDATE task_session_git_snapshots SET files = ?, files_packed = ? WHERE id = ?`),
		summary, packed, snapshot.ID); err != nil {
		t.Fatalf("store packed postgres snapshot: %v", err)
	}

	latest, err := repo.GetLatestGitSnapshot(ctx, sessionID)
	if err != nil {
		t.Fatalf("GetLatestGitSnapshot: %v", err)
	}
	assertJSONMapEqual(t, "latest.Files", latest.Files, files)
	listed, err := repo.GetGitSnapshotsBySession(ctx, sessionID, 0)
	if err != nil || len(listed) != 1 {
		t.Fatalf("GetGitSnapshotsBySession = (%d rows, %v), want 1", len(listed), err)
	}
	assertJSONMapEqual(t, "listed.Files", listed[0].Files, files)
	batch, err := repo.GetLatestGitSnapshotsBySessionIDs(ctx, []string{sessionID})
	if err != nil || batch[sessionID] == nil {
		t.Fatalf("GetLatestGitSnapshotsBySessionIDs = (%v, %v)", batch, err)
	}
	assertJSONMapEqual(t, "batch.Files", batch[sessionID].Files, files)
	status, err := repo.GetLatestGitStatusSnapshotsByTaskEnvironmentIDs(ctx, []string{environment})
	if err != nil || len(status) != 1 {
		t.Fatalf("GetLatestGitStatusSnapshotsByTaskEnvironmentIDs = (%d rows, %v)", len(status), err)
	}
	assertJSONMapEqual(t, "status.Files", status[0].Files, files)
	if countRows(t, repo, `SELECT COUNT(1) FROM task_session_detail_packs`) != 0 {
		t.Fatal("postgres read test must not create detail pack records")
	}
}
