package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/db/dialect"
)

// Workflow review admission binds reviewed inputs through both a canonical
// digest and a durable monotonic observation generation. Raw provider or local
// observation writes advance the generation through database triggers so even
// A -> B -> A writes between guard preparation and final admission cannot
// restore prior authority.

const workflowReviewSnapshotTable = "task_session_git_snapshots"

func (r *Repository) ensureWorkflowReviewInputTriggers(ctx context.Context) error {
	if r == nil || r.db == nil {
		return nil
	}
	r.workflowReviewTriggerMu.Lock()
	defer r.workflowReviewTriggerMu.Unlock()
	if dialect.IsPostgres(r.db.DriverName()) {
		return r.ensurePostgresWorkflowReviewTriggers(ctx)
	}
	if !r.workflowReviewSnapTriggers {
		ready, err := r.ensureSQLiteWorkflowReviewSnapshotTriggers(ctx)
		if err != nil {
			return err
		}
		r.workflowReviewSnapTriggers = ready
	}
	if err := r.ensureSQLiteWorkflowReviewPRTriggers(ctx); err != nil {
		return err
	}
	if !r.workflowReviewTaskTriggers {
		ready, err := r.ensureSQLiteWorkflowReviewTableTriggers(ctx, "tasks", "archived_at",
			sqliteWorkflowReviewTaskTriggerDDL)
		if err != nil {
			return err
		}
		r.workflowReviewTaskTriggers = ready
	}
	if !r.workflowReviewFallbackTriggers {
		ready, err := r.ensureSQLiteWorkflowReviewTableTriggers(ctx, "task_workflow_completions", "",
			sqliteWorkflowReviewCompletionTriggerDDL)
		if err != nil {
			return err
		}
		r.workflowReviewFallbackTriggers = ready
	}
	return nil
}

func (r *Repository) ensureSQLiteWorkflowReviewPRTriggers(ctx context.Context) error {
	if r.workflowReviewPRTriggers {
		return nil
	}
	exists, err := r.sqliteTableExists(ctx, "github_task_prs")
	if err != nil || !exists {
		return err
	}
	if err := r.createSQLiteWorkflowReviewPRTriggers(ctx); err != nil {
		return err
	}
	r.workflowReviewPRTriggers = true
	return nil
}

func (r *Repository) ensureSQLiteWorkflowReviewTableTriggers(
	ctx context.Context,
	table, requiredColumn string,
	statements []string,
) (bool, error) {
	exists, err := r.sqliteTableExists(ctx, table)
	if err != nil || !exists {
		return false, err
	}
	if requiredColumn != "" {
		hasColumn, err := r.sqliteColumnExists(ctx, table, requiredColumn)
		if err != nil || !hasColumn {
			return false, err
		}
	}
	for _, statement := range statements {
		if _, err := r.db.ExecContext(ctx, statement); err != nil {
			return false, err
		}
	}
	return true, nil
}

func (r *Repository) sqliteTableExists(ctx context.Context, table string) (bool, error) {
	return db.TableExistsContext(ctx, r.db, table)
}

func (r *Repository) sqliteColumnExists(ctx context.Context, table, column string) (bool, error) {
	return db.ColumnExistsContext(ctx, r.db, table, column)
}

func (r *Repository) ensureSQLiteWorkflowReviewSnapshotTriggers(ctx context.Context) (bool, error) {
	exists, err := r.sqliteTableExists(ctx, workflowReviewSnapshotTable)
	if err != nil || !exists {
		return false, err
	}
	hasDigest, err := r.sqliteColumnExists(ctx, workflowReviewSnapshotTable, "content_digest")
	if err != nil || !hasDigest {
		return false, err
	}
	for _, statement := range sqliteWorkflowReviewSnapshotTriggerDDL {
		if _, err := r.db.ExecContext(ctx, statement); err != nil {
			return false, err
		}
	}
	return true, nil
}

func (r *Repository) createSQLiteWorkflowReviewPRTriggers(ctx context.Context) error {
	baseOld := `COALESCE(CASE WHEN json_valid(COALESCE(OLD.inbox_evidence, '')) THEN json_extract(OLD.inbox_evidence, '$.base_sha') ELSE '' END, '')`
	baseNew := `COALESCE(CASE WHEN json_valid(COALESCE(NEW.inbox_evidence, '')) THEN json_extract(NEW.inbox_evidence, '$.base_sha') ELSE '' END, '')`
	statements := []string{
		`CREATE TRIGGER IF NOT EXISTS workflow_review_pr_input_insert
			AFTER INSERT ON github_task_prs
			WHEN COALESCE(NEW.task_id, '') <> ''
			BEGIN
				INSERT INTO workflow_review_input_generations(task_id, generation) VALUES (NEW.task_id, 0) ON CONFLICT(task_id) DO NOTHING;
				UPDATE workflow_review_input_generations SET generation = generation + 1 WHERE task_id = NEW.task_id;
			END`,
		`CREATE TRIGGER IF NOT EXISTS workflow_review_pr_input_delete
			AFTER DELETE ON github_task_prs
			WHEN COALESCE(OLD.task_id, '') <> ''
			BEGIN
				UPDATE workflow_review_input_generations SET generation = generation + 1 WHERE task_id = OLD.task_id;
			END`,
		`CREATE TRIGGER IF NOT EXISTS workflow_review_pr_input_update
			AFTER UPDATE ON github_task_prs
			WHEN (COALESCE(OLD.task_id, '') <> '' OR COALESCE(NEW.task_id, '') <> '') AND (
				COALESCE(OLD.task_id, '') <> COALESCE(NEW.task_id, '') OR
				COALESCE(OLD.id, '') <> COALESCE(NEW.id, '') OR
				COALESCE(OLD.state, '') <> COALESCE(NEW.state, '') OR
				COALESCE(OLD.head_sha, '') <> COALESCE(NEW.head_sha, '') OR
				` + baseOld + ` <> ` + baseNew + ` OR
				(OLD.detached_at IS NULL) <> (NEW.detached_at IS NULL)
			)
			BEGIN
				INSERT INTO workflow_review_input_generations(task_id, generation)
					SELECT NEW.task_id, 0 WHERE COALESCE(NEW.task_id, '') <> ''
					ON CONFLICT(task_id) DO NOTHING;
				UPDATE workflow_review_input_generations SET generation = generation + 1
					WHERE task_id = NEW.task_id AND COALESCE(NEW.task_id, '') <> '';
				UPDATE workflow_review_input_generations SET generation = generation + 1
					WHERE task_id = OLD.task_id AND COALESCE(OLD.task_id, '') <> COALESCE(NEW.task_id, '')
					  AND COALESCE(OLD.task_id, '') <> '';
			END`,
	}
	for _, statement := range statements {
		if _, err := r.db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

var sqliteWorkflowReviewTaskTriggerDDL = []string{
	`CREATE TRIGGER IF NOT EXISTS workflow_review_task_archive_input_update
		AFTER UPDATE ON tasks
		WHEN (COALESCE(OLD.id, '') <> '' OR COALESCE(NEW.id, '') <> '') AND (
			OLD.archived_at IS NOT NEW.archived_at OR
			COALESCE(OLD.id, '') <> COALESCE(NEW.id, '')
		)
		BEGIN
			INSERT INTO workflow_review_input_generations(task_id, generation)
				SELECT NEW.id, 0 WHERE COALESCE(NEW.id, '') <> ''
				ON CONFLICT(task_id) DO NOTHING;
			UPDATE workflow_review_input_generations SET generation = generation + 1
				WHERE task_id = NEW.id AND COALESCE(NEW.id, '') <> '';
			UPDATE workflow_review_input_generations SET generation = generation + 1
				WHERE task_id = OLD.id AND COALESCE(OLD.id, '') <> COALESCE(NEW.id, '')
				  AND COALESCE(OLD.id, '') <> '';
		END`,
}

var sqliteWorkflowReviewCompletionTriggerDDL = []string{
	`CREATE TRIGGER IF NOT EXISTS workflow_review_completion_input_insert
		AFTER INSERT ON task_workflow_completions
		WHEN COALESCE(NEW.task_id, '') <> '' AND (
			COALESCE(NEW.candidate_id, '') <> '' OR
			COALESCE(NEW.candidate_head_sha, '') <> '' OR
			COALESCE(NEW.candidate_base_sha, '') <> ''
		)
		BEGIN
			INSERT INTO workflow_review_input_generations(task_id, generation) VALUES (NEW.task_id, 0) ON CONFLICT(task_id) DO NOTHING;
			UPDATE workflow_review_input_generations SET generation = generation + 1 WHERE task_id = NEW.task_id;
		END`,
	`CREATE TRIGGER IF NOT EXISTS workflow_review_completion_input_delete
		AFTER DELETE ON task_workflow_completions
		WHEN COALESCE(OLD.task_id, '') <> '' AND (
			COALESCE(OLD.candidate_id, '') <> '' OR
			COALESCE(OLD.candidate_head_sha, '') <> '' OR
			COALESCE(OLD.candidate_base_sha, '') <> ''
		)
		BEGIN
			UPDATE workflow_review_input_generations SET generation = generation + 1 WHERE task_id = OLD.task_id;
		END`,
	`CREATE TRIGGER IF NOT EXISTS workflow_review_completion_input_update
		AFTER UPDATE ON task_workflow_completions
		WHEN (
			COALESCE(OLD.task_id, '') <> COALESCE(NEW.task_id, '') OR
			COALESCE(OLD.candidate_id, '') <> COALESCE(NEW.candidate_id, '') OR
			COALESCE(OLD.candidate_head_sha, '') <> COALESCE(NEW.candidate_head_sha, '') OR
			COALESCE(OLD.candidate_base_sha, '') <> COALESCE(NEW.candidate_base_sha, '')
		) AND (
			COALESCE(OLD.candidate_id, '') <> '' OR COALESCE(OLD.candidate_head_sha, '') <> '' OR
			COALESCE(OLD.candidate_base_sha, '') <> '' OR COALESCE(NEW.candidate_id, '') <> '' OR
			COALESCE(NEW.candidate_head_sha, '') <> '' OR COALESCE(NEW.candidate_base_sha, '') <> ''
		)
		BEGIN
			INSERT INTO workflow_review_input_generations(task_id, generation)
				SELECT NEW.task_id, 0 WHERE COALESCE(NEW.task_id, '') <> ''
				ON CONFLICT(task_id) DO NOTHING;
			UPDATE workflow_review_input_generations SET generation = generation + 1
				WHERE task_id = NEW.task_id AND COALESCE(NEW.task_id, '') <> '';
			UPDATE workflow_review_input_generations SET generation = generation + 1
				WHERE task_id = OLD.task_id AND COALESCE(OLD.task_id, '') <> COALESCE(NEW.task_id, '')
				  AND COALESCE(OLD.task_id, '') <> '';
		END`,
}

var sqliteWorkflowReviewSnapshotTriggerDDL = []string{
	`CREATE TRIGGER IF NOT EXISTS workflow_review_snapshot_insert
		AFTER INSERT ON task_session_git_snapshots
		WHEN COALESCE(NEW.session_id, '') <> '' AND COALESCE(NEW.content_digest, '') <> ''
		BEGIN
			INSERT INTO workflow_review_input_generations(task_id, generation)
				SELECT task_id, 0 FROM task_sessions WHERE id = NEW.session_id
				ON CONFLICT(task_id) DO NOTHING;
			UPDATE workflow_review_input_generations SET generation = generation + 1
				WHERE task_id = (SELECT task_id FROM task_sessions WHERE id = NEW.session_id);
		END`,
	`CREATE TRIGGER IF NOT EXISTS workflow_review_snapshot_update
		AFTER UPDATE OF content_digest, session_id, snapshot_type, triggered_by, created_at, id ON task_session_git_snapshots
		WHEN COALESCE(OLD.content_digest, '') <> COALESCE(NEW.content_digest, '') OR
			COALESCE(OLD.session_id, '') <> COALESCE(NEW.session_id, '') OR
			COALESCE(OLD.snapshot_type, '') <> COALESCE(NEW.snapshot_type, '') OR
			COALESCE(OLD.triggered_by, '') <> COALESCE(NEW.triggered_by, '') OR
			OLD.created_at IS NOT NEW.created_at OR
			COALESCE(OLD.id, '') <> COALESCE(NEW.id, '')
		BEGIN
			UPDATE workflow_review_input_generations SET generation = generation + 1
				WHERE task_id = (SELECT task_id FROM task_sessions WHERE id = OLD.session_id)
				  AND COALESCE(OLD.content_digest, '') <> '';
			INSERT INTO workflow_review_input_generations(task_id, generation)
				SELECT task_id, 0 FROM task_sessions
				WHERE id = NEW.session_id AND COALESCE(NEW.content_digest, '') <> ''
				ON CONFLICT(task_id) DO NOTHING;
			UPDATE workflow_review_input_generations SET generation = generation + 1
				WHERE task_id = (SELECT task_id FROM task_sessions WHERE id = NEW.session_id)
				  AND COALESCE(NEW.content_digest, '') <> ''
				  AND (
					COALESCE(OLD.content_digest, '') = '' OR
					(SELECT task_id FROM task_sessions WHERE id = OLD.session_id)
						IS NOT (SELECT task_id FROM task_sessions WHERE id = NEW.session_id)
				  );
		END`,
	`CREATE TRIGGER IF NOT EXISTS workflow_review_snapshot_delete
		AFTER DELETE ON task_session_git_snapshots
		WHEN COALESCE(OLD.session_id, '') <> '' AND COALESCE(OLD.content_digest, '') <> ''
		BEGIN
			UPDATE workflow_review_input_generations SET generation = generation + 1
				WHERE task_id = (SELECT task_id FROM task_sessions WHERE id = OLD.session_id);
		END`,
}

func (r *Repository) ensurePostgresWorkflowReviewTriggers(ctx context.Context) error {
	if !r.workflowReviewPGFunctions {
		if _, err := r.db.ExecContext(ctx, postgresWorkflowReviewFunctionsDDL); err != nil {
			return err
		}
		r.workflowReviewPGFunctions = true
	}
	if err := r.ensurePostgresWorkflowReviewTableTrigger(ctx, "github_task_prs",
		&r.workflowReviewPRTriggers, postgresWorkflowReviewPRTriggerDDL); err != nil {
		return err
	}
	if err := r.ensurePostgresWorkflowReviewTableTrigger(ctx, workflowReviewSnapshotTable,
		&r.workflowReviewSnapTriggers, postgresWorkflowReviewSnapshotTriggerDDL); err != nil {
		return err
	}
	if err := r.ensurePostgresWorkflowReviewTableTrigger(ctx, "tasks",
		&r.workflowReviewTaskTriggers, postgresWorkflowReviewTaskTriggerDDL); err != nil {
		return err
	}
	if err := r.ensurePostgresWorkflowReviewTableTrigger(ctx, "task_workflow_completions",
		&r.workflowReviewFallbackTriggers, postgresWorkflowReviewCompletionTriggerDDL); err != nil {
		return err
	}
	return nil
}

func (r *Repository) ensurePostgresWorkflowReviewTableTrigger(
	ctx context.Context,
	table string,
	installed *bool,
	ddl string,
) error {
	if *installed {
		return nil
	}
	exists, err := r.postgresTableExists(ctx, table)
	if err != nil || !exists {
		return err
	}
	if _, err := r.db.ExecContext(ctx, ddl); err != nil {
		return err
	}
	*installed = true
	return nil
}

func (r *Repository) postgresTableExists(ctx context.Context, table string) (bool, error) {
	var exists bool
	err := r.db.GetContext(ctx, &exists, `SELECT to_regclass($1) IS NOT NULL`, table)
	return exists, err
}

const postgresWorkflowReviewFunctionsDDL = `
CREATE OR REPLACE FUNCTION workflow_review_pr_base_sha(evidence TEXT) RETURNS TEXT AS $$
DECLARE value TEXT;
BEGIN
	IF evidence IS NULL OR btrim(evidence) = '' THEN
		RETURN '';
	END IF;
	value := (evidence::jsonb ->> 'base_sha');
	RETURN COALESCE(value, '');
EXCEPTION WHEN others THEN
	RETURN '';
END;
$$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION workflow_review_bump_input_generation(target_task_id TEXT) RETURNS VOID AS $$
BEGIN
	IF target_task_id IS NULL OR btrim(target_task_id) = '' THEN
		RETURN;
	END IF;
	INSERT INTO workflow_review_input_generations(task_id, generation)
	VALUES (target_task_id, 1)
	ON CONFLICT (task_id) DO UPDATE
	SET generation = workflow_review_input_generations.generation + 1;
END;
$$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION workflow_review_pr_input_changed() RETURNS TRIGGER AS $$
BEGIN
	IF TG_OP = 'INSERT' THEN
		PERFORM workflow_review_bump_input_generation(NEW.task_id);
	ELSIF TG_OP = 'DELETE' THEN
		PERFORM workflow_review_bump_input_generation(OLD.task_id);
	ELSIF TG_OP = 'UPDATE' THEN
		IF COALESCE(OLD.task_id, '') <> COALESCE(NEW.task_id, '') OR
			COALESCE(OLD.id, '') <> COALESCE(NEW.id, '') OR
			COALESCE(OLD.state, '') <> COALESCE(NEW.state, '') OR
			COALESCE(OLD.head_sha, '') <> COALESCE(NEW.head_sha, '') OR
			workflow_review_pr_base_sha(OLD.inbox_evidence) <> workflow_review_pr_base_sha(NEW.inbox_evidence) OR
			(OLD.detached_at IS NULL) <> (NEW.detached_at IS NULL) THEN
			PERFORM workflow_review_bump_input_generation(OLD.task_id);
			IF COALESCE(NEW.task_id, '') <> COALESCE(OLD.task_id, '') THEN
				PERFORM workflow_review_bump_input_generation(NEW.task_id);
			END IF;
		END IF;
	END IF;
	RETURN NULL;
END;
$$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION workflow_review_snapshot_input_changed() RETURNS TRIGGER AS $$
DECLARE old_task TEXT;
DECLARE new_task TEXT;
BEGIN
	IF TG_OP = 'INSERT' THEN
		IF COALESCE(NEW.session_id, '') <> '' AND COALESCE(NEW.content_digest, '') <> '' THEN
			SELECT task_id INTO new_task FROM task_sessions WHERE id = NEW.session_id;
			PERFORM workflow_review_bump_input_generation(new_task);
		END IF;
	ELSIF TG_OP = 'DELETE' THEN
		IF COALESCE(OLD.session_id, '') <> '' AND COALESCE(OLD.content_digest, '') <> '' THEN
			SELECT task_id INTO old_task FROM task_sessions WHERE id = OLD.session_id;
			PERFORM workflow_review_bump_input_generation(old_task);
		END IF;
	ELSIF TG_OP = 'UPDATE' THEN
		IF COALESCE(OLD.content_digest, '') <> COALESCE(NEW.content_digest, '') OR
			COALESCE(OLD.session_id, '') <> COALESCE(NEW.session_id, '') OR
			COALESCE(OLD.snapshot_type, '') <> COALESCE(NEW.snapshot_type, '') OR
			COALESCE(OLD.triggered_by, '') <> COALESCE(NEW.triggered_by, '') OR
			OLD.created_at IS DISTINCT FROM NEW.created_at OR
			COALESCE(OLD.id, '') <> COALESCE(NEW.id, '') THEN
			SELECT task_id INTO old_task FROM task_sessions WHERE id = OLD.session_id;
			SELECT task_id INTO new_task FROM task_sessions WHERE id = NEW.session_id;
			IF COALESCE(OLD.content_digest, '') <> '' THEN
				PERFORM workflow_review_bump_input_generation(old_task);
			END IF;
			IF COALESCE(NEW.content_digest, '') <> '' AND
				(COALESCE(OLD.content_digest, '') = '' OR new_task IS DISTINCT FROM old_task) THEN
				PERFORM workflow_review_bump_input_generation(new_task);
			END IF;
		END IF;
	END IF;
	RETURN NULL;
END;
$$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION workflow_review_task_input_changed() RETURNS TRIGGER AS $$
BEGIN
	IF OLD.archived_at IS DISTINCT FROM NEW.archived_at OR
		COALESCE(OLD.id, '') <> COALESCE(NEW.id, '') THEN
		PERFORM workflow_review_bump_input_generation(OLD.id);
		IF COALESCE(NEW.id, '') <> COALESCE(OLD.id, '') THEN
			PERFORM workflow_review_bump_input_generation(NEW.id);
		END IF;
	END IF;
	RETURN NULL;
END;
$$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION workflow_review_completion_input_changed() RETURNS TRIGGER AS $$
BEGIN
	IF TG_OP = 'INSERT' THEN
		IF COALESCE(NEW.candidate_id, '') <> '' OR COALESCE(NEW.candidate_head_sha, '') <> '' OR
			COALESCE(NEW.candidate_base_sha, '') <> '' THEN
			PERFORM workflow_review_bump_input_generation(NEW.task_id);
		END IF;
	ELSIF TG_OP = 'DELETE' THEN
		IF COALESCE(OLD.candidate_id, '') <> '' OR COALESCE(OLD.candidate_head_sha, '') <> '' OR
			COALESCE(OLD.candidate_base_sha, '') <> '' THEN
			PERFORM workflow_review_bump_input_generation(OLD.task_id);
		END IF;
	ELSIF TG_OP = 'UPDATE' THEN
		IF (COALESCE(OLD.task_id, '') <> COALESCE(NEW.task_id, '') OR
			COALESCE(OLD.candidate_id, '') <> COALESCE(NEW.candidate_id, '') OR
			COALESCE(OLD.candidate_head_sha, '') <> COALESCE(NEW.candidate_head_sha, '') OR
			COALESCE(OLD.candidate_base_sha, '') <> COALESCE(NEW.candidate_base_sha, '')) AND
			(COALESCE(OLD.candidate_id, '') <> '' OR COALESCE(OLD.candidate_head_sha, '') <> '' OR
			COALESCE(OLD.candidate_base_sha, '') <> '' OR COALESCE(NEW.candidate_id, '') <> '' OR
			COALESCE(NEW.candidate_head_sha, '') <> '' OR COALESCE(NEW.candidate_base_sha, '') <> '') THEN
			PERFORM workflow_review_bump_input_generation(OLD.task_id);
			IF COALESCE(NEW.task_id, '') <> COALESCE(OLD.task_id, '') THEN
				PERFORM workflow_review_bump_input_generation(NEW.task_id);
			END IF;
		END IF;
	END IF;
	RETURN NULL;
END;
$$ LANGUAGE plpgsql;
`

const postgresWorkflowReviewPRTriggerDDL = `
CREATE OR REPLACE TRIGGER workflow_review_pr_input_trigger
AFTER INSERT OR UPDATE OR DELETE ON github_task_prs
FOR EACH ROW EXECUTE FUNCTION workflow_review_pr_input_changed()`

const postgresWorkflowReviewSnapshotTriggerDDL = `
CREATE OR REPLACE TRIGGER workflow_review_snapshot_input_trigger
AFTER INSERT OR UPDATE OR DELETE ON task_session_git_snapshots
FOR EACH ROW EXECUTE FUNCTION workflow_review_snapshot_input_changed()`

const postgresWorkflowReviewTaskTriggerDDL = `
CREATE OR REPLACE TRIGGER workflow_review_task_input_trigger
AFTER UPDATE ON tasks
FOR EACH ROW EXECUTE FUNCTION workflow_review_task_input_changed()`

const postgresWorkflowReviewCompletionTriggerDDL = `
CREATE OR REPLACE TRIGGER workflow_review_completion_input_trigger
AFTER INSERT OR UPDATE OR DELETE ON task_workflow_completions
FOR EACH ROW EXECUTE FUNCTION workflow_review_completion_input_changed()`

// GetWorkflowReviewInputGeneration returns the durable monotonic generation
// for one task's observed review inputs.
func (r *Repository) GetWorkflowReviewInputGeneration(ctx context.Context, taskID string) (int64, error) {
	if strings.TrimSpace(taskID) == "" {
		return 0, nil
	}
	if err := r.ensureWorkflowReviewInputTriggers(ctx); err != nil {
		return 0, err
	}
	return workflowReviewInputGenerationQuery(ctx, r.ro, r.ro.Rebind, r.db.DriverName(), taskID, false)
}

func workflowReviewInputGenerationQuery(
	ctx context.Context,
	queryer interface {
		ExecContext(context.Context, string, ...interface{}) (sql.Result, error)
		QueryRowContext(context.Context, string, ...any) *sql.Row
	},
	rebind func(string) string,
	driver, taskID string,
	lock bool,
) (int64, error) {
	if strings.TrimSpace(taskID) == "" {
		return 0, nil
	}
	if lock {
		_, err := queryer.ExecContext(ctx, rebind(`
			INSERT INTO workflow_review_input_generations(task_id, generation)
			VALUES (?, 0)
			ON CONFLICT(task_id) DO NOTHING
		`), taskID)
		if err != nil && !workflowReviewMissingSchema(err) {
			return 0, err
		}
	}
	query := `SELECT generation FROM workflow_review_input_generations WHERE task_id = ?`
	if lock && dialect.IsPostgres(driver) {
		query += ` FOR UPDATE`
	}
	var generation int64
	err := queryer.QueryRowContext(ctx, rebind(query), taskID).Scan(&generation)
	if errors.Is(err, sql.ErrNoRows) || workflowReviewMissingSchema(err) {
		return 0, nil
	}
	return generation, err
}
