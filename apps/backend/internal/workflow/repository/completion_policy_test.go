package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	"github.com/kdlbs/kandev/apps/backend/internal/workflow/models"
)

func TestCompletionPolicyMigration(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:?_foreign_keys=on")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	db.SetMaxOpenConns(1)
	database := sqlx.NewDb(db, "sqlite3")
	t.Cleanup(func() { _ = database.Close() })

	_, err = database.Exec(`
		CREATE TABLE workflows (
			id TEXT PRIMARY KEY,
			workspace_id TEXT NOT NULL DEFAULT '',
			workflow_template_id TEXT DEFAULT '',
			name TEXT NOT NULL,
			description TEXT DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		);
		CREATE TABLE task_sessions (id TEXT PRIMARY KEY);
		CREATE TABLE workflow_templates (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			description TEXT,
			is_system INTEGER DEFAULT 0,
			steps TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		);
		INSERT INTO workflows (id, name, created_at, updated_at)
		VALUES ('workflow-completion-migration', 'Legacy', datetime('now'), datetime('now'));
		INSERT INTO workflow_templates (id, name, description, steps, created_at, updated_at)
		VALUES ('legacy-template', 'Legacy template', '', '[
			{"id":"template-work","name":"Work","position":0,"custom":"preserve"},
			{"id":"template-done","name":"  dOnE  ","position":1}
		]', datetime('now'), datetime('now'));
		CREATE TABLE workflow_steps (
			id TEXT PRIMARY KEY,
			workflow_id TEXT NOT NULL,
			name TEXT NOT NULL,
			position INTEGER NOT NULL,
			color TEXT,
			prompt TEXT,
			events TEXT,
			allow_manual_move INTEGER DEFAULT 1,
			is_start_step INTEGER DEFAULT 0,
			show_in_command_panel INTEGER DEFAULT 1,
			auto_archive_after_hours INTEGER DEFAULT 0,
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL,
			FOREIGN KEY (workflow_id) REFERENCES workflows(id) ON DELETE CASCADE
		);
		INSERT INTO workflow_steps (id, workflow_id, name, position, created_at, updated_at)
		VALUES
			('legacy-work', 'workflow-completion-migration', 'Work', 0, datetime('now'), datetime('now')),
			('legacy-done', 'workflow-completion-migration', '  dOnE  ', 1, datetime('now'), datetime('now'));
	`)
	if err != nil {
		t.Fatalf("seed legacy schema: %v", err)
	}

	repo, err := NewWithDB(database, database, nil)
	if err != nil {
		t.Fatalf("initialize workflow repository: %v", err)
	}
	ctx := context.Background()
	work, err := repo.GetStep(ctx, "legacy-work")
	if err != nil {
		t.Fatalf("get legacy work step: %v", err)
	}
	done, err := repo.GetStep(ctx, "legacy-done")
	if err != nil {
		t.Fatalf("get legacy done step: %v", err)
	}
	if work.CompleteTaskOnEnter {
		t.Fatal("non-terminal legacy step was enabled")
	}
	if !done.CompleteTaskOnEnter {
		t.Fatal("legacy final Done step was not enabled")
	}
	template, err := repo.GetTemplate(ctx, "legacy-template")
	if err != nil {
		t.Fatalf("get migrated template: %v", err)
	}
	if template.Steps[0].CompleteTaskOnEnter {
		t.Fatal("non-final template step was enabled")
	}
	if !template.Steps[1].CompleteTaskOnEnter {
		t.Fatal("legacy final template step was not enabled")
	}
	var stepsJSON string
	if err := database.Get(&stepsJSON, `SELECT steps FROM workflow_templates WHERE id = 'legacy-template'`); err != nil {
		t.Fatalf("read migrated template JSON: %v", err)
	}
	var rawSteps []map[string]json.RawMessage
	if err := json.Unmarshal([]byte(stepsJSON), &rawSteps); err != nil {
		t.Fatalf("decode migrated template JSON: %v", err)
	}
	var custom string
	if err := json.Unmarshal(rawSteps[0]["custom"], &custom); err != nil {
		t.Fatalf("decode preserved template field: %v", err)
	}
	if custom != "preserve" {
		t.Fatalf("preserved template field = %q, want preserve", custom)
	}
	for i, rawStep := range rawSteps {
		if _, ok := rawStep["complete_task_on_enter"]; !ok {
			t.Fatalf("template step %d is missing completion policy", i)
		}
	}
}

func TestCompletionPolicyReplayPreservesDisabled(t *testing.T) {
	repo, database := setupTestRepoWithDB(t)
	ctx := context.Background()
	step := &models.WorkflowStep{
		WorkflowID:          "wf-test",
		Name:                "Done",
		Position:            0,
		CompleteTaskOnEnter: true,
	}
	if err := repo.CreateStep(ctx, step); err != nil {
		t.Fatalf("create completion step: %v", err)
	}
	step.CompleteTaskOnEnter = false
	if err := repo.UpdateStep(ctx, step); err != nil {
		t.Fatalf("disable completion step: %v", err)
	}
	if err := repo.backfillCompletionPolicy(); err != nil {
		t.Fatalf("replay completion policy backfill: %v", err)
	}
	got, err := repo.GetStep(ctx, step.ID)
	if err != nil {
		t.Fatalf("reload disabled completion step: %v", err)
	}
	if got.CompleteTaskOnEnter {
		t.Fatal("replayed backfill overwrote an explicit false")
	}
	var marker string
	if err := database.Get(&marker, database.Rebind(`SELECT value FROM kandev_meta WHERE key = ?`), completionPolicyBackfillMetaKey); err != nil {
		t.Fatalf("read completion policy marker: %v", err)
	}
	if marker == "" {
		t.Fatal("completion policy marker is empty")
	}
}

func TestBackfillTemplateCompletionPolicyUpdatesMultipleTemplates(t *testing.T) {
	repo, database := setupTestRepoWithDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	for _, template := range []struct {
		id    string
		steps string
	}{
		{id: "template-one", steps: `[{"name":"Work","position":0},{"name":"Done","position":1}]`},
		{id: "template-two", steps: `[{"name":"Queue","position":0},{"name":"Approved","position":1}]`},
	} {
		_, err := database.ExecContext(ctx, `
			INSERT INTO workflow_templates (id, name, description, is_system, steps, created_at, updated_at)
			VALUES (?, ?, '', 0, ?, ?, ?)
		`, template.id, template.id, template.steps, now, now)
		if err != nil {
			t.Fatalf("insert %s: %v", template.id, err)
		}
	}

	tx, err := database.Beginx()
	if err != nil {
		t.Fatalf("begin template backfill: %v", err)
	}
	if err := repo.backfillTemplateCompletionPolicy(tx); err != nil {
		_ = tx.Rollback()
		t.Fatalf("backfill template completion policy: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit template backfill: %v", err)
	}

	for _, templateID := range []string{"template-one", "template-two"} {
		var stepsJSON string
		if err := database.Get(&stepsJSON, database.Rebind(`SELECT steps FROM workflow_templates WHERE id = ?`), templateID); err != nil {
			t.Fatalf("read %s: %v", templateID, err)
		}
		var steps []map[string]json.RawMessage
		if err := json.Unmarshal([]byte(stepsJSON), &steps); err != nil {
			t.Fatalf("decode %s: %v", templateID, err)
		}
		if len(steps) != 2 {
			t.Fatalf("%s step count = %d, want 2", templateID, len(steps))
		}
		var enabled bool
		if err := json.Unmarshal(steps[1]["complete_task_on_enter"], &enabled); err != nil {
			t.Fatalf("decode %s completion policy: %v", templateID, err)
		}
		if !enabled {
			t.Fatalf("%s final step completion policy = false, want true", templateID)
		}
	}
}

func TestCompletionPolicyMigrationRollsBackAndRetries(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:?_foreign_keys=on")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	db.SetMaxOpenConns(1)
	database := sqlx.NewDb(db, "sqlite3")
	t.Cleanup(func() { _ = database.Close() })

	_, err = database.Exec(`
		CREATE TABLE workflows (
			id TEXT PRIMARY KEY,
			workspace_id TEXT NOT NULL DEFAULT '',
			workflow_template_id TEXT DEFAULT '',
			name TEXT NOT NULL,
			description TEXT DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		);
		CREATE TABLE task_sessions (id TEXT PRIMARY KEY);
		CREATE TABLE kandev_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL DEFAULT '');
		INSERT INTO workflows (id, name, created_at, updated_at)
		VALUES ('workflow-completion-retry', 'Legacy', datetime('now'), datetime('now'));
		CREATE TABLE workflow_steps (
			id TEXT PRIMARY KEY,
			workflow_id TEXT NOT NULL,
			name TEXT NOT NULL,
			position INTEGER NOT NULL,
			color TEXT,
			prompt TEXT,
			events TEXT,
			allow_manual_move INTEGER DEFAULT 1,
			is_start_step INTEGER DEFAULT 0,
			show_in_command_panel INTEGER DEFAULT 1,
			auto_archive_after_hours INTEGER DEFAULT 0,
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL,
			FOREIGN KEY (workflow_id) REFERENCES workflows(id) ON DELETE CASCADE
		);
		INSERT INTO workflow_steps (id, workflow_id, name, position, created_at, updated_at)
		VALUES ('legacy-retry-done', 'workflow-completion-retry', 'Done', 0, datetime('now'), datetime('now'));
		CREATE TRIGGER fail_completion_policy_marker
		BEFORE INSERT ON kandev_meta
		WHEN NEW.key = 'workflow_complete_task_on_enter_backfill_v1'
		BEGIN
			SELECT RAISE(ABORT, 'injected completion policy failure');
		END;
	`)
	if err != nil {
		t.Fatalf("seed retry schema: %v", err)
	}

	if _, err := NewWithDB(database, database, nil); err == nil {
		t.Fatal("completion policy migration succeeded despite injected failure")
	}
	var enabled int
	if err := database.Get(&enabled, `SELECT complete_task_on_enter FROM workflow_steps WHERE id = 'legacy-retry-done'`); err != nil {
		t.Fatalf("read rolled-back completion policy: %v", err)
	}
	if enabled != 0 {
		t.Fatalf("rolled-back completion policy = %d, want 0", enabled)
	}
	var marker string
	if err := database.Get(&marker, database.Rebind(`SELECT value FROM kandev_meta WHERE key = ?`), completionPolicyBackfillMetaKey); err != sql.ErrNoRows {
		t.Fatalf("rolled-back marker error = %v, want sql.ErrNoRows", err)
	}

	if _, err := database.Exec(`DROP TRIGGER fail_completion_policy_marker`); err != nil {
		t.Fatalf("remove injected failure: %v", err)
	}
	repo, err := NewWithDB(database, database, nil)
	if err != nil {
		t.Fatalf("retry completion policy migration: %v", err)
	}
	step, err := repo.GetStep(context.Background(), "legacy-retry-done")
	if err != nil {
		t.Fatalf("read retried completion policy: %v", err)
	}
	if !step.CompleteTaskOnEnter {
		t.Fatal("retried completion policy was not enabled")
	}
	if err := database.Get(&marker, database.Rebind(`SELECT value FROM kandev_meta WHERE key = ?`), completionPolicyBackfillMetaKey); err != nil {
		t.Fatalf("read retried marker: %v", err)
	}
}

func TestHoldStageTypeBackfillScopesToDefaultNature(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:?_foreign_keys=on")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	db.SetMaxOpenConns(1)
	database := sqlx.NewDb(db, "sqlite3")
	t.Cleanup(func() { _ = database.Close() })

	_, err = database.Exec(`
		CREATE TABLE workflows (
			id TEXT PRIMARY KEY,
			workspace_id TEXT NOT NULL DEFAULT '',
			workflow_template_id TEXT DEFAULT '',
			name TEXT NOT NULL,
			description TEXT DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		);
		CREATE TABLE task_sessions (id TEXT PRIMARY KEY);
		CREATE TABLE workflow_templates (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			description TEXT,
			is_system INTEGER DEFAULT 0,
			steps TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		);
		INSERT INTO workflows (id, name, created_at, updated_at)
		VALUES ('wf-hold', 'Hold flow', datetime('now'), datetime('now'));
		INSERT INTO workflow_templates (id, name, description, steps, created_at, updated_at)
		VALUES ('hold-template', 'Hold template', '', '[
			{"id":"t-custom","name":"Blocked","position":0,"stage_type":"custom"},
			{"id":"t-empty","name":"On Hold","position":1,"stage_type":""},
			{"id":"t-review","name":"Paused","position":2,"stage_type":"review"},
			{"id":"t-approval","name":"Hold","position":3,"stage_type":"approval"},
			{"id":"t-none","name":"보류","position":4},
			{"id":"t-number","name":"Paused","position":5,"stage_type":123},
			{"id":"t-null","name":"Paused","position":6,"stage_type":null}
		]', datetime('now'), datetime('now'));
		CREATE TABLE workflow_steps (
			id TEXT PRIMARY KEY,
			workflow_id TEXT NOT NULL,
			name TEXT NOT NULL,
			position INTEGER NOT NULL,
			color TEXT,
			prompt TEXT,
			events TEXT,
			allow_manual_move INTEGER DEFAULT 1,
			is_start_step INTEGER DEFAULT 0,
			show_in_command_panel INTEGER DEFAULT 1,
			auto_archive_after_hours INTEGER DEFAULT 0,
			stage_type TEXT NOT NULL DEFAULT 'custom',
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL,
			FOREIGN KEY (workflow_id) REFERENCES workflows(id) ON DELETE CASCADE
		);
		INSERT INTO workflow_steps (id, workflow_id, name, position, stage_type, created_at, updated_at)
		VALUES
			('step-custom', 'wf-hold', 'Blocked', 0, 'custom', datetime('now'), datetime('now')),
			('step-empty', 'wf-hold', 'On Hold', 1, '', datetime('now'), datetime('now')),
			('step-review', 'wf-hold', 'Paused', 2, 'review', datetime('now'), datetime('now')),
			('step-approval', 'wf-hold', 'Hold', 3, 'approval', datetime('now'), datetime('now')),
			('step-work', 'wf-hold', '보류', 4, 'work', datetime('now'), datetime('now')),
			('step-hold', 'wf-hold', 'hold', 5, 'hold', datetime('now'), datetime('now')),
			('step-plain', 'wf-hold', 'Work', 6, 'custom', datetime('now'), datetime('now'));
	`)
	if err != nil {
		t.Fatalf("seed hold schema: %v", err)
	}

	repo, err := NewWithDB(database, database, nil)
	if err != nil {
		t.Fatalf("initialize workflow repository: %v", err)
	}
	ctx := context.Background()

	for id, want := range map[string]string{
		"step-custom":   "hold",
		"step-empty":    "hold",
		"step-review":   "review",
		"step-approval": "approval",
		"step-work":     "work",
		"step-hold":     "hold",
		"step-plain":    "custom",
	} {
		step, err := repo.GetStep(ctx, id)
		if err != nil {
			t.Fatalf("get %s: %v", id, err)
		}
		if string(step.StageType) != want {
			t.Fatalf("%s stage_type = %q, want %q", id, step.StageType, want)
		}
	}

	var stepsJSON string
	if err := database.Get(&stepsJSON, `SELECT steps FROM workflow_templates WHERE id = 'hold-template'`); err != nil {
		t.Fatalf("read template steps: %v", err)
	}
	var rawSteps []map[string]json.RawMessage
	if err := json.Unmarshal([]byte(stepsJSON), &rawSteps); err != nil {
		t.Fatalf("decode template steps: %v", err)
	}
	templateStage := func(id string) (string, json.RawMessage) {
		for _, raw := range rawSteps {
			var stepID string
			if err := json.Unmarshal(raw["id"], &stepID); err != nil {
				t.Fatalf("decode template step id: %v", err)
			}
			if stepID != id {
				continue
			}
			rawType, ok := raw["stage_type"]
			if !ok {
				return "", nil
			}
			var value string
			_ = json.Unmarshal(rawType, &value)
			return value, rawType
		}
		t.Fatalf("template step %s not found", id)
		return "", nil
	}
	// A default-nature hold-named template step becomes hold; an explicit
	// nature (review, approval) and a non-string value are left alone.
	for id, want := range map[string]string{
		"t-custom":   "hold",
		"t-empty":    "hold",
		"t-none":     "hold",
		"t-review":   "review",
		"t-approval": "approval",
		"t-number":   "",
		"t-null":     "",
	} {
		got, _ := templateStage(id)
		if got != want {
			t.Fatalf("template %s stage_type = %q, want %q", id, got, want)
		}
	}
	if _, rawType := templateStage("t-number"); string(rawType) != "123" {
		t.Fatalf("template non-string stage_type = %s, want 123", rawType)
	}
	if _, rawType := templateStage("t-null"); string(rawType) != "null" {
		t.Fatalf("template null stage_type = %s, want null", rawType)
	}

	var marker string
	if err := database.Get(&marker, database.Rebind(`SELECT value FROM kandev_meta WHERE key = ?`), holdStageTypeBackfillMetaKey); err != nil {
		t.Fatalf("read hold backfill marker: %v", err)
	}
	if marker != "completed" {
		t.Fatalf("hold backfill marker = %q, want completed", marker)
	}

	// A second run is a no-op through the marker: reset a converted row and
	// prove the replayed backfill does not convert it again.
	if _, err := database.Exec(`UPDATE workflow_steps SET stage_type = 'custom' WHERE id = 'step-custom'`); err != nil {
		t.Fatalf("reset converted step: %v", err)
	}
	if err := repo.backfillHoldStageType(); err != nil {
		t.Fatalf("replay hold backfill: %v", err)
	}
	replayed, err := repo.GetStep(ctx, "step-custom")
	if err != nil {
		t.Fatalf("reload replayed step: %v", err)
	}
	if string(replayed.StageType) != "custom" {
		t.Fatalf("replayed backfill re-converted step-custom = %q, want custom", replayed.StageType)
	}
}
