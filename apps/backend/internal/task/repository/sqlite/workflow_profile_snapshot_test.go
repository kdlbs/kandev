package sqlite

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func openWorkflowSnapshotTestRepo(t *testing.T) *Repository {
	t.Helper()
	raw, err := db.OpenSQLite(filepath.Join(t.TempDir(), "snapshot.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	database := sqlx.NewDb(raw, "sqlite3")
	repo, err := NewWithDB(database, database, nil)
	if err != nil {
		_ = database.Close()
		t.Fatalf("new repository: %v", err)
	}
	t.Cleanup(func() {
		_ = repo.Close()
		_ = database.Close()
	})
	return repo
}

func seedWorkflowSnapshotFixture(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	if err := repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-snap", Name: "Snap", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	if err := repo.CreateWorkflow(ctx, &models.Workflow{
		ID: "wf-snap", WorkspaceID: "ws-snap", Name: "Workflow", AgentProfileID: "profile-default",
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	for _, step := range []struct {
		id, profile string
		position    int
		target      interface{}
	}{
		{"implement", "profile-luna", 0, nil},
		{"review", "", 1, `{"kind":"initial"}`},
	} {
		if _, err := repo.DB().ExecContext(ctx, repo.db.Rebind(`
			INSERT INTO workflow_steps (id, workflow_id, name, position, agent_profile_id, session_target, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		`), step.id, "wf-snap", step.id, step.position, step.profile, step.target, now, now); err != nil {
			t.Fatalf("seed step %s: %v", step.id, err)
		}
	}
}

func TestCaptureWorkflowProfileSnapshotIsWriteOnceAndPreservedByGenericUpdate(t *testing.T) {
	for _, tc := range workflowStepChoiceRepoCases() {
		t.Run(tc.name, func(t *testing.T) {
			assertCaptureWorkflowProfileSnapshotIsWriteOnceAndPreservedByGenericUpdate(t, tc.open(t))
		})
	}
}

func assertCaptureWorkflowProfileSnapshotIsWriteOnceAndPreservedByGenericUpdate(t *testing.T, repo *Repository) {
	t.Helper()
	seedWorkflowSnapshotFixture(t, repo)
	ctx := context.Background()
	task := &models.Task{
		ID: "task-snap", WorkspaceID: "ws-snap", WorkflowID: "wf-snap", WorkflowStepID: "implement",
		Title: "Task", State: v1.TaskStateTODO,
	}
	if err := repo.CreateTask(ctx, task); err != nil {
		t.Fatalf("create task: %v", err)
	}
	stored, err := repo.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatalf("get task: %v", err)
	}
	if stored.WorkflowProfilePinning != models.WorkflowProfilePinningEligible || stored.WorkflowProfileSnapshot != nil {
		t.Fatalf("new task pinning/snapshot = %q/%#v", stored.WorkflowProfilePinning, stored.WorkflowProfileSnapshot)
	}

	if _, err := repo.DB().ExecContext(ctx, `UPDATE workflow_steps SET events = '{"on_enter":[{"type":"select_agent_profile","config":{"rules":[{"initial_agent_name":"codex","agent_profile_id":"profile-ruled"}]}}]}' WHERE id = 'implement'`); err != nil {
		t.Fatalf("edit step rules: %v", err)
	}
	snapshot, _, err := repo.CaptureWorkflowProfileSnapshot(ctx, task.ID, false)
	if err != nil || snapshot == nil {
		t.Fatalf("capture snapshot = %#v, %v", snapshot, err)
	}
	wantRules := []models.WorkflowProfileSnapshotRule{{InitialAgentName: "codex", ProfileID: "profile-ruled"}}
	if !slices.Equal(snapshot.Steps[0].AgentRules, wantRules) {
		t.Fatalf("captured rules = %#v", snapshot.Steps[0].AgentRules)
	}
	if snapshot.WorkflowID != "wf-snap" || snapshot.DefaultProfileID != "profile-default" || len(snapshot.Steps) != 1 ||
		snapshot.Steps[0].StepID != "implement" || snapshot.Steps[0].ProfileID != "profile-luna" {
		t.Fatalf("captured snapshot = %#v", snapshot)
	}

	if _, err := repo.DB().ExecContext(ctx, `UPDATE workflows SET agent_profile_id = 'profile-new' WHERE id = 'wf-snap'`); err != nil {
		t.Fatalf("edit workflow default: %v", err)
	}
	if _, err := repo.DB().ExecContext(ctx, `UPDATE workflow_steps SET agent_profile_id = 'profile-new' WHERE id = 'implement'`); err != nil {
		t.Fatalf("edit step profile: %v", err)
	}
	if _, err := repo.DB().ExecContext(ctx, `UPDATE workflow_steps SET events = '{"on_enter":[{"type":"select_agent_profile","config":{"rules":[{"initial_agent_name":"codex","agent_profile_id":"profile-new-rule"}]}}]}' WHERE id = 'implement'`); err != nil {
		t.Fatalf("edit step rules: %v", err)
	}
	again, capturedAgain, err := repo.CaptureWorkflowProfileSnapshot(ctx, task.ID, false)
	if err != nil || capturedAgain || again == nil || again.DefaultProfileID != "profile-default" ||
		again.Steps[0].ProfileID != "profile-luna" {
		t.Fatalf("second capture changed record: %#v, %v", again, err)
	}
	updated, err := repo.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatalf("reload task: %v", err)
	}
	updated.Title = "Renamed"
	if err := repo.UpdateTask(ctx, updated); err != nil {
		t.Fatalf("generic update: %v", err)
	}
	reloaded, err := repo.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatalf("reload updated task: %v", err)
	}
	if reloaded.WorkflowProfileSnapshot == nil || reloaded.WorkflowProfileSnapshot.Steps[0].ProfileID != "profile-luna" {
		t.Fatalf("generic update erased snapshot: %#v", reloaded.WorkflowProfileSnapshot)
	}
	if !slices.Equal(reloaded.WorkflowProfileSnapshot.Steps[0].AgentRules, wantRules) {
		t.Fatalf("recorded rules changed: %#v", reloaded.WorkflowProfileSnapshot.Steps[0].AgentRules)
	}
	if reloaded.WorkflowProfilePinning != models.WorkflowProfilePinningEligible {
		t.Fatalf("generic update changed pinning = %q", reloaded.WorkflowProfilePinning)
	}
}

func TestCaptureWorkflowProfileSnapshotSkipsAdHocAndLiveTasks(t *testing.T) {
	repo := openWorkflowSnapshotTestRepo(t)
	seedWorkflowSnapshotFixture(t, repo)
	ctx := context.Background()
	for _, tc := range []struct {
		id      string
		adHoc   bool
		pinning string
	}{
		{"task-adhoc", true, models.WorkflowProfilePinningEligible},
		{"task-live", false, models.WorkflowProfilePinningLive},
	} {
		if err := repo.CreateTask(ctx, &models.Task{
			ID: tc.id, WorkspaceID: "ws-snap", WorkflowID: "wf-snap", WorkflowStepID: "implement",
			Title: tc.id, State: v1.TaskStateTODO, WorkflowProfilePinning: tc.pinning,
		}); err != nil {
			t.Fatalf("create %s: %v", tc.id, err)
		}
		snapshot, _, err := repo.CaptureWorkflowProfileSnapshot(ctx, tc.id, tc.adHoc)
		if err != nil || snapshot != nil {
			t.Fatalf("%s capture = %#v, %v; want nil", tc.id, snapshot, err)
		}
		stored, err := repo.GetTask(ctx, tc.id)
		if err != nil {
			t.Fatalf("get %s: %v", tc.id, err)
		}
		if stored.WorkflowProfileSnapshot != nil {
			t.Fatalf("%s unexpectedly pinned", tc.id)
		}
	}
}

func TestClassifyWorkflowProfilePinningKeepsStartedTasksLive(t *testing.T) {
	repo := openWorkflowSnapshotTestRepo(t)
	seedWorkflowSnapshotFixture(t, repo)
	ctx := context.Background()
	now := time.Now().UTC()
	insertLegacyTask := func(id, state string) {
		t.Helper()
		if _, err := repo.DB().ExecContext(ctx, `
			INSERT INTO tasks (id, workspace_id, workflow_id, workflow_step_id, workflow_profile_pinning, title, state, created_at, updated_at)
			VALUES (?, 'ws-snap', 'wf-snap', 'implement', NULL, ?, ?, ?, ?)
		`, id, id, state, now, now); err != nil {
			t.Fatalf("insert %s: %v", id, err)
		}
	}
	insertLegacyTask("task-unstarted", "TODO")
	insertLegacyTask("task-started", "IN_PROGRESS")
	insertLegacyTask("task-prepared-deleted", "TODO")
	insertLegacyTask("task-started-deleted", "TODO")

	insertSession := func(id, taskID, state, metadata string) {
		t.Helper()
		if _, err := repo.DB().ExecContext(ctx, `
			INSERT INTO task_sessions (id, task_id, state, metadata, started_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)
		`, id, taskID, state, metadata, now, now); err != nil {
			t.Fatalf("insert session %s: %v", id, err)
		}
	}
	insertSession("session-unstarted", "task-unstarted", "CREATED", `{}`)
	insertSession("session-prepared-deleted", "task-prepared-deleted", "CREATED", `{}`)
	insertSession("session-started", "task-started", "COMPLETED", `{}`)
	if _, err := repo.DB().ExecContext(ctx, `
		INSERT INTO task_workflow_session_bindings (task_id, target_key, workflow_id, agent_profile_id, session_id, operation_id, updated_at)
		VALUES ('task-prepared-deleted', 'step:implement', 'wf-snap', 'profile-luna', NULL, 'removed', ?)
	`, now); err != nil {
		t.Fatalf("insert binding: %v", err)
	}
	// The started task had its session deleted after an old start; initial
	// session metadata still names a missing session, keeping it live.
	if _, err := repo.DB().ExecContext(ctx, `
		UPDATE tasks SET metadata = ? WHERE id = 'task-started-deleted'
	`, `{"workflow_initial_session":{"session_id":"gone","agent_profile_id":"profile-luna"}}`); err != nil {
		t.Fatalf("seed initial session metadata: %v", err)
	}

	if err := repo.classifyWorkflowProfilePinning(ctx); err != nil {
		t.Fatalf("classify: %v", err)
	}
	want := map[string]string{
		"task-unstarted":        models.WorkflowProfilePinningEligible,
		"task-started":          models.WorkflowProfilePinningLive,
		"task-prepared-deleted": models.WorkflowProfilePinningLive,
		"task-started-deleted":  models.WorkflowProfilePinningLive,
	}
	for id, expected := range want {
		stored, err := repo.GetTask(ctx, id)
		if err != nil {
			t.Fatalf("get %s: %v", id, err)
		}
		if stored.WorkflowProfilePinning != expected {
			t.Fatalf("%s pinning = %q, want %q", id, stored.WorkflowProfilePinning, expected)
		}
	}
	// Replaying classification must not move already classified rows.
	eraseStartEvidence(t, repo, "task-started")
	if err := repo.classifyWorkflowProfilePinning(ctx); err != nil {
		t.Fatalf("classify replay: %v", err)
	}
	stored, err := repo.GetTask(ctx, "task-started")
	if err != nil {
		t.Fatalf("get task-started: %v", err)
	}
	if stored.WorkflowProfilePinning != models.WorkflowProfilePinningLive {
		t.Fatalf("classified row moved on replay: %q", stored.WorkflowProfilePinning)
	}
}

func TestWorkflowChangeRecapturesPinnedTaskSnapshot(t *testing.T) {
	for _, tc := range workflowStepChoiceRepoCases() {
		t.Run(tc.name, func(t *testing.T) { assertWorkflowChangeRecapturesPinnedTaskSnapshot(t, tc.open(t)) })
	}
}

func assertWorkflowChangeRecapturesPinnedTaskSnapshot(t *testing.T, repo *Repository) {
	t.Helper()
	seedWorkflowSnapshotFixture(t, repo)
	ctx := context.Background()
	now := time.Now().UTC()
	if err := repo.CreateWorkflow(ctx, &models.Workflow{
		ID: "wf-dest", WorkspaceID: "ws-snap", Name: "Destination", AgentProfileID: "profile-dest-default",
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("create destination workflow: %v", err)
	}
	if _, err := repo.DB().ExecContext(ctx, repo.db.Rebind(`
		INSERT INTO workflow_steps (id, workflow_id, name, position, agent_profile_id, created_at, updated_at)
		VALUES ('dest-step', 'wf-dest', 'Dest', 0, 'profile-dest-step', ?, ?)
	`), now, now); err != nil {
		t.Fatalf("seed destination step: %v", err)
	}
	task := &models.Task{
		ID: "task-move-snap", WorkspaceID: "ws-snap", WorkflowID: "wf-snap", WorkflowStepID: "implement",
		Title: "Task", State: v1.TaskStateTODO,
	}
	if err := repo.CreateTask(ctx, task); err != nil {
		t.Fatalf("create task: %v", err)
	}
	if _, _, err := repo.CaptureWorkflowProfileSnapshot(ctx, task.ID, false); err != nil {
		t.Fatalf("capture: %v", err)
	}
	if err := repo.AddTaskToWorkflow(ctx, task.ID, "wf-dest", "dest-step", 0); err != nil {
		t.Fatalf("add to destination workflow: %v", err)
	}
	stored, err := repo.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatalf("get moved task: %v", err)
	}
	if stored.WorkflowProfileSnapshot == nil || stored.WorkflowProfileSnapshot.WorkflowID != "wf-dest" ||
		stored.WorkflowProfileSnapshot.DefaultProfileID != "profile-dest-default" ||
		len(stored.WorkflowProfileSnapshot.Steps) != 1 ||
		stored.WorkflowProfileSnapshot.Steps[0].ProfileID != "profile-dest-step" {
		t.Fatalf("recaptured snapshot = %#v", stored.WorkflowProfileSnapshot)
	}

	unpinned := &models.Task{
		ID: "task-live-move", WorkspaceID: "ws-snap", WorkflowID: "wf-snap", WorkflowStepID: "implement",
		Title: "Live", State: v1.TaskStateTODO, WorkflowProfilePinning: models.WorkflowProfilePinningLive,
	}
	if err := repo.CreateTask(ctx, unpinned); err != nil {
		t.Fatalf("create live task: %v", err)
	}
	if err := repo.AddTaskToWorkflow(ctx, unpinned.ID, "wf-dest", "dest-step", 0); err != nil {
		t.Fatalf("move live task: %v", err)
	}
	liveStored, err := repo.GetTask(ctx, unpinned.ID)
	if err != nil {
		t.Fatalf("get live task: %v", err)
	}
	if liveStored.WorkflowProfileSnapshot != nil {
		t.Fatalf("unpinned task gained snapshot: %#v", liveStored.WorkflowProfileSnapshot)
	}
}

func TestCaptureWorkflowProfileSnapshotLeavesTaskUnpinnedWhenWorkflowIsMissing(t *testing.T) {
	for _, tc := range workflowStepChoiceRepoCases() {
		t.Run(tc.name, func(t *testing.T) {
			assertCaptureWorkflowProfileSnapshotLeavesTaskUnpinnedWhenWorkflowIsMissing(t, tc.open(t))
		})
	}
}

func assertCaptureWorkflowProfileSnapshotLeavesTaskUnpinnedWhenWorkflowIsMissing(t *testing.T, repo *Repository) {
	t.Helper()
	seedWorkflowSnapshotFixture(t, repo)
	ctx := context.Background()
	task := &models.Task{
		ID: "task-dangling", WorkspaceID: "ws-snap", WorkflowID: "wf-removed",
		Title: "Task", State: v1.TaskStateTODO,
	}
	if err := repo.CreateTask(ctx, task); err != nil {
		t.Fatalf("create task: %v", err)
	}
	snapshot, captured, err := repo.CaptureWorkflowProfileSnapshot(ctx, task.ID, false)
	if err != nil || captured || snapshot != nil {
		t.Fatalf("capture without a workflow = %#v, %v, %v", snapshot, captured, err)
	}
}

// eraseStartEvidence removes everything that shows a task started, so only the
// stored classification can keep it live.
func eraseStartEvidence(t *testing.T, repo *Repository, taskID string) {
	t.Helper()
	ctx := context.Background()
	result, err := repo.DB().ExecContext(ctx, repo.db.Rebind(`DELETE FROM task_sessions WHERE task_id = ?`), taskID)
	if err != nil {
		t.Fatalf("delete session: %v", err)
	}
	if deleted, err := result.RowsAffected(); err != nil || deleted != 1 {
		t.Fatalf("deleted sessions = %d, %v, want 1", deleted, err)
	}
	if _, err := repo.DB().ExecContext(ctx, repo.db.Rebind(`UPDATE tasks SET state = 'TODO' WHERE id = ?`), taskID); err != nil {
		t.Fatalf("reset task state: %v", err)
	}
}
