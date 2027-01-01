package repository

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/testutil"
	"github.com/kandev/kandev/internal/workflow/models"
	_ "github.com/mattn/go-sqlite3"
)

func TestWorkflowConditions(t *testing.T) {
	t.Run("conditions-1", func(t *testing.T) {
		repo, database := setupTestRepoWithDB(t)
		ctx := context.Background()
		conditions := &models.CompletionConditions{
			Version:         models.CompletionConditionsVersion,
			State:           models.CompletionRequestStateReady,
			RequiredCI:      true,
			ResolvedThreads: true,
			HumanApproval:   true,
		}
		step := &models.WorkflowStep{
			WorkflowID:           "wf-test",
			Name:                 "Review",
			Position:             0,
			CompletionConditions: conditions,
		}
		if err := repo.CreateStep(ctx, step); err != nil {
			t.Fatalf("create step with completion conditions: %v", err)
		}
		got, err := repo.GetStep(ctx, step.ID)
		if err != nil {
			t.Fatalf("get step with completion conditions: %v", err)
		}
		if got.CompletionConditions == nil || *got.CompletionConditions != *conditions {
			t.Fatalf("completion conditions = %+v, want %+v", got.CompletionConditions, conditions)
		}

		var persisted string
		if err := database.GetContext(ctx, &persisted, database.Rebind(`SELECT completion_conditions FROM workflow_steps WHERE id = ?`), step.ID); err != nil {
			t.Fatalf("read persisted completion conditions: %v", err)
		}
		if persisted == "" {
			t.Fatal("completion conditions were not persisted")
		}

		got.CompletionConditions = nil
		got.CompletionConditionsSet = false
		if err := repo.UpdateStep(ctx, got); err != nil {
			t.Fatalf("legacy update without conditions: %v", err)
		}
		got, err = repo.GetStep(ctx, step.ID)
		if err != nil {
			t.Fatalf("reload after legacy update: %v", err)
		}
		if got.CompletionConditions == nil || *got.CompletionConditions != *conditions {
			t.Fatalf("legacy update cleared completion conditions: %+v", got.CompletionConditions)
		}

		got.CompletionConditions = nil
		got.CompletionConditionsSet = true
		if err := repo.UpdateStep(ctx, got); err != nil {
			t.Fatalf("explicit reset: %v", err)
		}
		got, err = repo.GetStep(ctx, step.ID)
		if err != nil {
			t.Fatalf("reload after explicit reset: %v", err)
		}
		if got.CompletionConditions != nil {
			t.Fatalf("explicit reset retained completion conditions: %+v", got.CompletionConditions)
		}
	})

	t.Run("postgres two-connection replay", func(t *testing.T) {
		repo := setupPostgresDecisionTestRepo(t, testutil.PostgresDSNFromEnv(t), 2)
		ctx := context.Background()
		conditions := &models.CompletionConditions{
			Version: models.CompletionConditionsVersion, State: models.CompletionRequestStateReady,
			RequiredCI: true, ResolvedThreads: true,
		}
		step := &models.WorkflowStep{
			WorkflowID: "wf-test", Name: "Review", Position: 0, CompletionConditions: conditions,
		}
		if err := repo.CreateStep(ctx, step); err != nil {
			t.Fatalf("create step with completion conditions: %v", err)
		}

		reopened, err := NewWithDB(repo.db, repo.db, nil)
		if err != nil {
			t.Fatalf("reopen repository to replay migrations: %v", err)
		}
		got, err := reopened.GetStep(ctx, step.ID)
		if err != nil {
			t.Fatalf("read conditions after migration replay: %v", err)
		}
		if got.CompletionConditions == nil || *got.CompletionConditions != *conditions {
			t.Fatalf("conditions after migration replay = %+v, want %+v", got.CompletionConditions, conditions)
		}
	})

	t.Run("legacy upgrade and replay", func(t *testing.T) {
		raw, err := sql.Open("sqlite3", ":memory:?_foreign_keys=on")
		if err != nil {
			t.Fatalf("open sqlite: %v", err)
		}
		raw.SetMaxOpenConns(1)
		database := sqlx.NewDb(raw, "sqlite3")
		t.Cleanup(func() { _ = database.Close() })
		_, err = database.Exec(`
			CREATE TABLE workflows (
				id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL DEFAULT '',
				workflow_template_id TEXT DEFAULT '', name TEXT NOT NULL,
				description TEXT DEFAULT '', created_at TIMESTAMP NOT NULL, updated_at TIMESTAMP NOT NULL
			);
			CREATE TABLE task_sessions (id TEXT PRIMARY KEY);
			CREATE TABLE workflow_steps (
				id TEXT PRIMARY KEY, workflow_id TEXT NOT NULL, name TEXT NOT NULL,
				position INTEGER NOT NULL, color TEXT, prompt TEXT, events TEXT,
				allow_manual_move INTEGER DEFAULT 1, is_start_step INTEGER DEFAULT 0,
				show_in_command_panel INTEGER DEFAULT 1, auto_archive_after_hours INTEGER DEFAULT 0,
				agent_profile_id TEXT DEFAULT '', profile_session_start_policy TEXT NOT NULL DEFAULT 'reuse',
				profile_session_end_policy TEXT NOT NULL DEFAULT 'park',
				disable_unclassified_fallback INTEGER NOT NULL DEFAULT 0,
				stage_type TEXT NOT NULL DEFAULT 'custom',
				auto_advance_requires_signal INTEGER NOT NULL DEFAULT 0,
				cancel_triggers_turn_complete INTEGER NOT NULL DEFAULT 0,
				complete_task_on_enter INTEGER NOT NULL DEFAULT 0,
				wip_limit INTEGER NOT NULL DEFAULT 0,
				pull_from_step_id TEXT NOT NULL DEFAULT '', session_target TEXT,
				created_at TIMESTAMP NOT NULL, updated_at TIMESTAMP NOT NULL,
				FOREIGN KEY (workflow_id) REFERENCES workflows(id) ON DELETE CASCADE
			);
			INSERT INTO workflows (id, workspace_id, name, created_at, updated_at)
				VALUES ('wf-legacy-conditions', '', 'Legacy', datetime('now'), datetime('now'));
			INSERT INTO workflow_steps (id, workflow_id, name, position, color, prompt, created_at, updated_at)
				VALUES ('legacy-condition-step', 'wf-legacy-conditions', 'Work', 3, 'blue', 'preserve me', datetime('now'), datetime('now'));
		`)
		if err != nil {
			t.Fatalf("seed pre-conditions schema: %v", err)
		}

		upgraded, err := NewWithDB(database, database, nil)
		if err != nil {
			t.Fatalf("upgrade legacy schema: %v", err)
		}
		if _, err := NewWithDB(database, database, nil); err != nil {
			t.Fatalf("replay workflow migrations: %v", err)
		}
		got, err := upgraded.GetStep(context.Background(), "legacy-condition-step")
		if err != nil {
			t.Fatalf("read migrated step: %v", err)
		}
		if got.Name != "Work" || got.Position != 3 || got.Color != "blue" || got.Prompt != "preserve me" {
			t.Fatalf("legacy fields changed during schema upgrade: %+v", got)
		}
		if got.CompletionConditions != nil {
			t.Fatalf("legacy step gained conditions during schema upgrade: %+v", got.CompletionConditions)
		}
	})
}

func TestStarterWorkflowTransitions(t *testing.T) {
	repo, db := setupTestRepoWithDB(t)
	ctx := context.Background()
	db.MustExec("UPDATE workflow_templates SET steps = '[]' WHERE id = 'feature-dev'")
	saved := &models.WorkflowStep{WorkflowID: "wf-test", Name: "My custom step"}
	if err := repo.CreateStep(ctx, saved); err != nil {
		t.Fatal(err)
	}
	if err := repo.seedSystemTemplates(); err != nil {
		t.Fatal(err)
	}
	for id, expected := range map[string]string{
		"standard":     "implementation",
		"architecture": "planning",
		"feature-dev":  "work review qa pr ci-fixup",
		"pr-review":    "",
		"simple":       "",
	} {
		template, err := repo.GetTemplate(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		var signals []string
		for _, step := range template.Steps {
			if id == "feature-dev" && step.ID == "todo" && (len(step.Events.OnTurnStart) != 1 || step.Events.OnTurnStart[0].Type != models.OnTurnStartMoveToNext) {
				t.Error("starting Todo should enter Spec")
			}
			if step.AutoAdvanceRequiresSignal {
				signals = append(signals, step.ID)
				moves := step.Events.OnTurnComplete
				if len(moves) != 1 || moves[0].Type != models.OnTurnCompleteMoveToNext || step.CancelTriggersTurnComplete ||
					!strings.Contains(step.Prompt, "step_complete_kandev") {
					t.Errorf("%s/%s missing a safe completion handoff", id, step.ID)
				}
			}
			if step.ID == "pr" || step.ID == "ci-fixup" {
				policy := step.CompletionConditions
				if policy == nil || (step.ID == "pr" && policy.State != "draft") ||
					(step.ID == "ci-fixup" && (policy.State != "ready" || !policy.RequiredCI)) {
					t.Errorf("missing delivery policy for %s", step.ID)
				}
			}
			if id == "pr-review" && step.ID == "review" {
				for _, moves := range [][]models.GenericAction{step.Events.OnPRMerged, step.Events.OnPRClosed} {
					if len(moves) != 1 || moves[0].Type != models.GenericActionMoveToNext {
						t.Error("missing PR lifecycle move to Done")
					}
				}
			}
		}
		if strings.Join(signals, " ") != expected {
			t.Errorf("%s signal steps = %v, want %s", id, signals, expected)
		}
	}

	got, err := repo.GetStep(ctx, saved.ID)
	if err != nil || got.Name != saved.Name || got.AutoAdvanceRequiresSignal {
		t.Fatalf("changed saved step: %+v, %v", got, err)
	}
	db.MustExec("UPDATE workflow_templates SET steps = '[]', is_system = 0 WHERE id = 'feature-dev'")
	if err := repo.seedSystemTemplates(); err != nil {
		t.Fatal(err)
	}
	personal, err := repo.GetTemplate(ctx, "feature-dev")
	if err != nil || len(personal.Steps) != 0 {
		t.Fatalf("overwrote custom template: %+v, %v", personal, err)
	}
}
