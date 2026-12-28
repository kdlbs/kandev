package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

func reseedLegacyPinningTasks(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	for _, name := range []string{"workflow_profile_snapshot", "workflow_profile_pinning"} {
		if _, err := repo.DB().ExecContext(ctx, `ALTER TABLE tasks DROP COLUMN `+name); err != nil {
			t.Fatalf("simulate legacy schema (drop %s): %v", name, err)
		}
	}
	now := time.Now().UTC()
	insertTask := func(id, state string) {
		t.Helper()
		if _, err := repo.DB().ExecContext(ctx, repo.db.Rebind(`
			INSERT INTO tasks (id, workspace_id, workflow_id, workflow_step_id, title, state, created_at, updated_at)
			VALUES (?, 'ws-snap', 'wf-snap', 'implement', ?, ?, ?, ?)
		`), id, id, state, now, now); err != nil {
			t.Fatalf("insert legacy task %s: %v", id, err)
		}
	}
	insertTask("legacy-unstarted", "TODO")
	insertTask("legacy-prepared", "TODO")
	insertTask("legacy-prepared-deleted", "TODO")
	insertTask("legacy-started", "IN_PROGRESS")
	insertTask("legacy-started-session-deleted", "TODO")
	insertTask("legacy-started-attempt", "TODO")

	insertSession := func(id, taskID, state, metadata string) {
		t.Helper()
		if _, err := repo.DB().ExecContext(ctx, repo.db.Rebind(`
			INSERT INTO task_sessions (id, task_id, state, metadata, started_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)
		`), id, taskID, state, metadata, now, now); err != nil {
			t.Fatalf("insert legacy session %s: %v", id, err)
		}
	}
	insertSession("legacy-session-prepared", "legacy-prepared", "CREATED", `{}`)
	insertSession("legacy-session-prepared-deleted", "legacy-prepared-deleted", "CREATED", `{}`)
	insertSession("legacy-session-started-attempt", "legacy-started-attempt", "CREATED", `{"agent_start_attempt_id":"attempt-1"}`)
	if _, err := repo.DB().ExecContext(ctx, repo.db.Rebind(`
		INSERT INTO task_workflow_session_bindings (task_id, target_key, workflow_id, agent_profile_id, session_id, operation_id, updated_at)
		VALUES ('legacy-prepared-deleted', 'step:implement', 'wf-snap', 'profile-luna', NULL, 'removed', ?)
	`), now); err != nil {
		t.Fatalf("insert legacy binding: %v", err)
	}
	if _, err := repo.DB().ExecContext(ctx, repo.db.Rebind(`
		UPDATE tasks SET metadata = ? WHERE id = 'legacy-started-session-deleted'
	`), `{"workflow_initial_session":{"session_id":"gone","agent_profile_id":"profile-luna"}}`); err != nil {
		t.Fatalf("seed legacy task metadata: %v", err)
	}
}

func assertLegacyPinningClassifications(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	want := map[string]string{
		"legacy-unstarted":               models.WorkflowProfilePinningEligible,
		"legacy-prepared":                models.WorkflowProfilePinningEligible,
		"legacy-prepared-deleted":        models.WorkflowProfilePinningLive,
		"legacy-started":                 models.WorkflowProfilePinningLive,
		"legacy-started-session-deleted": models.WorkflowProfilePinningLive,
		"legacy-started-attempt":         models.WorkflowProfilePinningLive,
	}
	for id, expected := range want {
		stored, err := repo.GetTask(ctx, id)
		if err != nil {
			t.Fatalf("get %s after migration: %v", id, err)
		}
		if stored.WorkflowProfilePinning != expected {
			t.Errorf("%s pinning = %q, want %q", id, stored.WorkflowProfilePinning, expected)
		}
		if stored.WorkflowProfileSnapshot != nil {
			t.Errorf("%s unexpectedly gained a snapshot during migration", id)
		}
	}
	// The upgraded eligible task pins at its next admitted start.
	snapshot, err := repo.CaptureWorkflowProfileSnapshot(ctx, "legacy-unstarted", false)
	if err != nil || snapshot == nil {
		t.Fatalf("capture upgraded eligible task = %#v, %v", snapshot, err)
	}
	if snapshot.DefaultProfileID != "profile-default" || len(snapshot.Steps) != 1 ||
		snapshot.Steps[0].StepID != "implement" || snapshot.Steps[0].ProfileID != "profile-luna" {
		t.Fatalf("upgraded task snapshot = %#v", snapshot)
	}
	live, err := repo.GetTask(ctx, "legacy-started")
	if err != nil {
		t.Fatalf("get live task: %v", err)
	}
	if live.WorkflowProfileSnapshot != nil {
		t.Fatalf("live upgraded task pinned: %#v", live.WorkflowProfileSnapshot)
	}
}

func TestWorkflowProfilePinningMigrationBackfillsLegacyTasksOnSQLite(t *testing.T) {
	repo := openWorkflowSnapshotTestRepo(t)
	seedWorkflowSnapshotFixture(t, repo)
	reseedLegacyPinningTasks(t, repo)
	ctx := context.Background()

	if err := repo.runMigrations(ctx); err != nil {
		t.Fatalf("runMigrations: %v", err)
	}
	assertLegacyPinningClassifications(t, repo)

	var columns int
	if err := repo.DB().QueryRowContext(ctx, `
		SELECT COUNT(*) FROM pragma_table_info('tasks')
		WHERE name IN ('workflow_profile_snapshot', 'workflow_profile_pinning')
	`).Scan(&columns); err != nil {
		t.Fatalf("inspect migrated columns: %v", err)
	}
	if columns != 2 {
		t.Fatalf("migrated profile columns = %d, want 2", columns)
	}

	// Replaying the migration must not change already classified rows.
	if _, err := repo.DB().ExecContext(ctx, `DELETE FROM task_sessions WHERE task_id = 'legacy-started'`); err != nil {
		t.Fatalf("delete classified session: %v", err)
	}
	if err := repo.runMigrations(ctx); err != nil {
		t.Fatalf("replay runMigrations: %v", err)
	}
	stored, err := repo.GetTask(ctx, "legacy-started")
	if err != nil {
		t.Fatalf("get replayed task: %v", err)
	}
	if stored.WorkflowProfilePinning != models.WorkflowProfilePinningLive {
		t.Fatalf("replay changed pinning = %q", stored.WorkflowProfilePinning)
	}
}

func TestWorkflowProfilePinningMigrationBackfillsLegacyTasksOnPostgres(t *testing.T) {
	repo := openPostgresRepo(t)
	seedWorkflowSnapshotFixture(t, repo)
	reseedLegacyPinningTasks(t, repo)
	ctx := context.Background()

	if err := repo.runMigrations(ctx); err != nil {
		t.Fatalf("runMigrations on postgres: %v", err)
	}
	assertLegacyPinningClassifications(t, repo)

	var columns int
	if err := repo.DB().QueryRowContext(ctx, `
		SELECT COUNT(*) FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = 'tasks'
		  AND column_name IN ('workflow_profile_snapshot', 'workflow_profile_pinning')
	`).Scan(&columns); err != nil {
		t.Fatalf("inspect migrated postgres columns: %v", err)
	}
	if columns != 2 {
		t.Fatalf("migrated postgres profile columns = %d, want 2", columns)
	}
}
