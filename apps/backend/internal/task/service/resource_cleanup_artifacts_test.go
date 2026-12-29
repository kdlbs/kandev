package service

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	storageworkspaces "github.com/kandev/kandev/internal/system/storage/workspaces"
	"github.com/kandev/kandev/internal/task/models"
)

// @covers AC-TASKS-ARTIFACTS-001.4, AC-TASKS-ARTIFACTS-001.5, AC-TASKS-ARTIFACTS-001.6, AC-TASKS-ARTIFACTS-001.7
func TestTaskArtifactsDeleteCleanup(t *testing.T) {
	tests := []struct {
		name                           string
		options                        DeleteTaskOptions
		looseFile, borrower, idle      bool
		wantArtifacts, wantRoot, wants bool
	}{
		{name: "delete removes the folder and empty root"},
		{name: "delete keeps other loose files", looseFile: true, wantRoot: true, wants: true},
		{name: "keep files", options: DeleteTaskOptions{WorkspaceCleanup: models.WorkspaceCleanupRetain}, wantArtifacts: true, wantRoot: true},
		{name: "borrowed workspace", borrower: true, wantArtifacts: true, wantRoot: true},
		{name: "idle borrower keeps the folder", borrower: true, idle: true, wantArtifacts: true, wantRoot: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			svc, _, repo, _, _, wt := createArchiveReclaimFixture(t)
			root := filepath.Dir(wt.Path)
			artifact := filepath.Join(root, storageworkspaces.TaskArtifactsDirName, "runs", "log.txt")
			loose := filepath.Join(root, "notes.txt")
			writeArtifactTestFile(t, artifact)
			if tc.looseFile {
				writeArtifactTestFile(t, loose)
			}
			if tc.borrower {
				seedCleanupTaskAndSession(t, repo, "borrower", "borrower-session")
				borrower, err := repo.GetTaskSession(ctx, "borrower-session")
				if err != nil {
					t.Fatal(err)
				}
				borrower.TaskEnvironmentID = "env-" + wt.TaskID
				borrower.State = models.TaskSessionStateRunning
				if tc.idle {
					borrower.State = models.TaskSessionStateIdle
				}
				if err := repo.UpdateTaskSession(ctx, borrower); err != nil {
					t.Fatal(err)
				}
			}
			svc.StopTaskResourceCleanupWorker()
			if err := svc.DeleteTaskWithOptions(ctx, wt.TaskID, tc.options); err != nil {
				t.Fatal(err)
			}
			job := latestCleanupJob(t, repo, wt.TaskID, models.TaskResourceCleanupTriggerDelete)
			if err := svc.processTaskResourceCleanupJob(ctx, job.ID); err != nil {
				t.Fatal(err)
			}
			assertPathPresence(t, artifact, tc.wantArtifacts)
			assertPathPresence(t, root, tc.wantRoot)
			assertPathPresence(t, loose, tc.wants)
		})
	}
}

func writeArtifactTestFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("output"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func assertPathPresence(t *testing.T, path string, want bool) {
	t.Helper()
	_, err := os.Lstat(path)
	if want && err != nil {
		t.Errorf("%s should remain: %v", path, err)
	}
	if !want && !os.IsNotExist(err) {
		t.Errorf("%s should be removed: %v", path, err)
	}
}
