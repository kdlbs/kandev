package sqlite

import (
	"fmt"

	"github.com/kandev/kandev/internal/db/dialect"
)

// initStepUsageSchema creates the evidence tables behind workflow step usage
// and the triggers that maintain turn pauses. It runs after every table
// rebuild migration so the triggers are not dropped with their tables.
func (r *Repository) initStepUsageSchema() error {
	ctx := r.migrationContext()
	_, err := r.db.ExecContext(ctx, `
	CREATE TABLE IF NOT EXISTS task_closure_events (
		`+dialect.AutoIncrementIDColumn(r.db.DriverName())+`,
		task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
		kind TEXT NOT NULL,
		occurred_at TIMESTAMP NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_task_closure_events_task ON task_closure_events(task_id, id);
	CREATE INDEX IF NOT EXISTS idx_task_closure_events_kind ON task_closure_events(kind, occurred_at);
	CREATE TABLE IF NOT EXISTS task_turn_pauses (
		turn_id TEXT NOT NULL,
		task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
		session_id TEXT NOT NULL,
		kind TEXT NOT NULL,
		pending_id TEXT NOT NULL,
		started_at TIMESTAMP NOT NULL,
		ended_at TIMESTAMP,
		PRIMARY KEY (turn_id, kind, pending_id)
	);
	CREATE INDEX IF NOT EXISTS idx_task_turn_pauses_task ON task_turn_pauses(task_id);
	CREATE TABLE IF NOT EXISTS task_deleted_session_intervals (
		task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
		session_id TEXT NOT NULL,
		turn_id TEXT NOT NULL,
		kind TEXT NOT NULL,
		source_id TEXT NOT NULL,
		agent_profile_id TEXT NOT NULL DEFAULT '',
		workflow_step_id TEXT,
		workflow_transition_id BIGINT,
		started_at TIMESTAMP NOT NULL,
		ended_at TIMESTAMP,
		end_unknown INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (task_id, session_id, kind, source_id)
	);
	`)
	if err != nil {
		return fmt.Errorf("init step usage schema: %w", err)
	}
	if err := r.initWorkflowWaitEndTriggers(); err != nil {
		return err
	}
	if dialect.IsPostgres(r.db.DriverName()) {
		return r.initPostgresTurnPauseTriggers()
	}
	return r.initSQLiteTurnPauseTriggers()
}

// A wait's end is the first write that leaves registered or waiting. Later
// dispatch and delivery writes move updated_at, so the trigger freezes it here.
const sqliteWorkflowWaitEndTriggerSQL = `
CREATE TRIGGER IF NOT EXISTS workflow_wait_record_end AFTER UPDATE OF state ON workflow_waits
WHEN OLD.state IN ('registered', 'waiting') AND NEW.state NOT IN ('registered', 'waiting')
BEGIN
	UPDATE workflow_waits SET ended_at = NEW.updated_at WHERE wait_id = NEW.wait_id AND ended_at IS NULL;
END;
`

var postgresWorkflowWaitEndStatements = []string{
	`CREATE OR REPLACE FUNCTION workflow_wait_record_end() RETURNS trigger LANGUAGE plpgsql AS $$
	BEGIN
		IF OLD.state IN ('registered', 'waiting') AND NEW.state NOT IN ('registered', 'waiting')
			AND NEW.ended_at IS NULL THEN
			NEW.ended_at := NEW.updated_at;
		END IF;
		RETURN NEW;
	END $$`,
	`DROP TRIGGER IF EXISTS workflow_wait_record_end ON workflow_waits`,
	`CREATE TRIGGER workflow_wait_record_end BEFORE UPDATE OF state ON workflow_waits
		FOR EACH ROW EXECUTE FUNCTION workflow_wait_record_end()`,
}

func (r *Repository) initWorkflowWaitEndTriggers() error {
	if dialect.IsPostgres(r.db.DriverName()) {
		for _, statement := range postgresWorkflowWaitEndStatements {
			if _, err := r.db.ExecContext(r.migrationContext(), statement); err != nil {
				return fmt.Errorf("init workflow wait end trigger: %w", err)
			}
		}
		return nil
	}
	if _, err := r.db.ExecContext(r.migrationContext(), sqliteWorkflowWaitEndTriggerSQL); err != nil {
		return fmt.Errorf("init workflow wait end trigger: %w", err)
	}
	return nil
}

// A permission or clarification row without a terminal status holds its turn
// for a person. Triggers keep the pause beside every message writer.
const sqliteTurnPauseTriggerSQL = `
CREATE TRIGGER IF NOT EXISTS step_usage_pause_open
AFTER INSERT ON task_session_messages
WHEN NEW.type IN ('permission_request','clarification_request')
  AND COALESCE(NEW.turn_id, '') != ''
  AND COALESCE(json_extract(CASE WHEN json_valid(NEW.metadata) THEN NEW.metadata ELSE '{}' END, '$.status'), '') IN ('', 'pending')
BEGIN
	INSERT INTO task_turn_pauses (turn_id, task_id, session_id, kind, pending_id, started_at)
	SELECT NEW.turn_id, t.task_id, NEW.task_session_id,
		CASE NEW.type WHEN 'permission_request' THEN 'permission' ELSE 'user_input' END,
		COALESCE(NULLIF(json_extract(CASE WHEN json_valid(NEW.metadata) THEN NEW.metadata ELSE '{}' END, '$.pending_id'), ''), NEW.id),
		NEW.created_at
	FROM task_session_turns t WHERE t.id = NEW.turn_id
	ON CONFLICT(turn_id, kind, pending_id) DO NOTHING;
END;

CREATE TRIGGER IF NOT EXISTS step_usage_pause_status
AFTER UPDATE OF metadata ON task_session_messages
WHEN NEW.type IN ('permission_request','clarification_request') AND COALESCE(NEW.turn_id, '') != ''
BEGIN
	UPDATE task_turn_pauses
	SET ended_at = CASE
		WHEN COALESCE(json_extract(CASE WHEN json_valid(NEW.metadata) THEN NEW.metadata ELSE '{}' END, '$.status'), '') IN ('', 'pending') THEN NULL
		ELSE COALESCE(ended_at, NEW.updated_at) END
	WHERE turn_id = NEW.turn_id
	  AND kind = CASE NEW.type WHEN 'permission_request' THEN 'permission' ELSE 'user_input' END
	  AND pending_id = COALESCE(NULLIF(json_extract(CASE WHEN json_valid(NEW.metadata) THEN NEW.metadata ELSE '{}' END, '$.pending_id'), ''), NEW.id)
	  AND COALESCE(json_extract(CASE WHEN json_valid(OLD.metadata) THEN OLD.metadata ELSE '{}' END, '$.status'), '')
	      IS NOT COALESCE(json_extract(CASE WHEN json_valid(NEW.metadata) THEN NEW.metadata ELSE '{}' END, '$.status'), '');
END;

CREATE TRIGGER IF NOT EXISTS step_usage_pause_turn_end
AFTER UPDATE OF completed_at ON task_session_turns
WHEN NEW.completed_at IS NOT NULL
BEGIN
	UPDATE task_turn_pauses SET ended_at = NEW.updated_at WHERE turn_id = NEW.id AND ended_at IS NULL;
END;
`

func (r *Repository) initSQLiteTurnPauseTriggers() error {
	if _, err := r.db.ExecContext(r.migrationContext(), sqliteTurnPauseTriggerSQL); err != nil {
		return fmt.Errorf("init turn pause triggers: %w", err)
	}
	return nil
}

// The exception handlers keep a pause write failure from blocking the request.
var postgresTurnPauseStatements = []string{
	`CREATE OR REPLACE FUNCTION step_usage_message_pause() RETURNS trigger LANGUAGE plpgsql AS $$
	DECLARE
		meta jsonb;
		previous jsonb;
		pause_kind text;
		pending text;
		status text;
	BEGIN
		IF NEW.type NOT IN ('permission_request','clarification_request') OR COALESCE(NEW.turn_id, '') = '' THEN
			RETURN NEW;
		END IF;
		BEGIN
			meta := COALESCE(NULLIF(NEW.metadata, ''), '{}')::jsonb;
			status := COALESCE(meta->>'status', '');
			pending := COALESCE(NULLIF(meta->>'pending_id', ''), NEW.id);
			pause_kind := CASE NEW.type WHEN 'permission_request' THEN 'permission' ELSE 'user_input' END;
			IF TG_OP = 'INSERT' THEN
				IF status IN ('', 'pending') THEN
					INSERT INTO task_turn_pauses (turn_id, task_id, session_id, kind, pending_id, started_at)
					SELECT NEW.turn_id, t.task_id, NEW.task_session_id, pause_kind, pending, NEW.created_at
					FROM task_session_turns t WHERE t.id = NEW.turn_id
					ON CONFLICT (turn_id, kind, pending_id) DO NOTHING;
				END IF;
			ELSE
				previous := COALESCE(NULLIF(OLD.metadata, ''), '{}')::jsonb;
				IF COALESCE(previous->>'status', '') IS DISTINCT FROM status THEN
					UPDATE task_turn_pauses
					SET ended_at = CASE WHEN status IN ('', 'pending') THEN NULL ELSE COALESCE(ended_at, NEW.updated_at) END
					WHERE turn_id = NEW.turn_id AND kind = pause_kind AND pending_id = pending;
				END IF;
			END IF;
		EXCEPTION WHEN OTHERS THEN
			RAISE WARNING 'step usage pause write failed: %', SQLERRM;
		END;
		RETURN NEW;
	END $$`,
	`DROP TRIGGER IF EXISTS step_usage_message_pause ON task_session_messages`,
	`CREATE TRIGGER step_usage_message_pause AFTER INSERT OR UPDATE OF metadata ON task_session_messages
		FOR EACH ROW EXECUTE FUNCTION step_usage_message_pause()`,
	`CREATE OR REPLACE FUNCTION step_usage_turn_end() RETURNS trigger LANGUAGE plpgsql AS $$
	BEGIN
		IF NEW.completed_at IS NOT NULL THEN
			BEGIN
				UPDATE task_turn_pauses SET ended_at = NEW.updated_at WHERE turn_id = NEW.id AND ended_at IS NULL;
			EXCEPTION WHEN OTHERS THEN
				RAISE WARNING 'step usage pause close failed: %', SQLERRM;
			END;
		END IF;
		RETURN NEW;
	END $$`,
	`DROP TRIGGER IF EXISTS step_usage_turn_end ON task_session_turns`,
	`CREATE TRIGGER step_usage_turn_end AFTER UPDATE OF completed_at ON task_session_turns
		FOR EACH ROW EXECUTE FUNCTION step_usage_turn_end()`,
}

func (r *Repository) initPostgresTurnPauseTriggers() error {
	for _, statement := range postgresTurnPauseStatements {
		if _, err := r.db.ExecContext(r.migrationContext(), statement); err != nil {
			return fmt.Errorf("init turn pause triggers: %w", err)
		}
	}
	return nil
}
