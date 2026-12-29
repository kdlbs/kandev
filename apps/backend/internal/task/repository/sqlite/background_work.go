package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

const (
	postgresBackgroundWorkSchema = `CREATE TABLE IF NOT EXISTS task_session_background_work (
		id TEXT NOT NULL,
		task_id TEXT NOT NULL,
		session_id TEXT NOT NULL,
		kind TEXT NOT NULL DEFAULT 'unknown',
		title TEXT NOT NULL DEFAULT '',
		command TEXT NOT NULL DEFAULT '',
		state TEXT NOT NULL DEFAULT 'unknown',
		parent_work_id TEXT,
		origin_turn_id TEXT NOT NULL DEFAULT '',
		source_message_id TEXT NOT NULL DEFAULT '',
		source_call_id TEXT NOT NULL DEFAULT '',
		source_provenance TEXT NOT NULL DEFAULT '',
		capabilities TEXT NOT NULL DEFAULT '',
		exit_code INTEGER,
		output TEXT NOT NULL DEFAULT '',
		output_offset BIGINT NOT NULL DEFAULT 0,
		started_at TIMESTAMP,
		finished_at TIMESTAMP,
		revision BIGINT NOT NULL DEFAULT 0,
		output_truncated BOOLEAN NOT NULL DEFAULT FALSE,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (session_id, id),
		FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
	);
	CREATE INDEX IF NOT EXISTS idx_background_work_session ON task_session_background_work(session_id);
	CREATE INDEX IF NOT EXISTS idx_background_work_task ON task_session_background_work(task_id);

	CREATE TABLE IF NOT EXISTS task_session_background_runs (
		id TEXT NOT NULL,
		workload_id TEXT NOT NULL,
		session_id TEXT NOT NULL,
		provider_run_key TEXT NOT NULL DEFAULT '',
		command_wait_json TEXT,
		state TEXT NOT NULL DEFAULT 'unknown',
		exit_code INTEGER,
		started_at TIMESTAMP,
		finished_at TIMESTAMP,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (session_id, id),
		FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
	);
	CREATE INDEX IF NOT EXISTS idx_background_runs_workload ON task_session_background_runs(session_id, workload_id);
	CREATE INDEX IF NOT EXISTS idx_background_runs_session ON task_session_background_runs(session_id);

	CREATE TABLE IF NOT EXISTS task_session_background_action_receipts (
		id TEXT NOT NULL,
		session_id TEXT NOT NULL,
		workload_id TEXT NOT NULL,
		run_id TEXT NOT NULL DEFAULT '',
		action TEXT NOT NULL,
		operation_id TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT '',
		error TEXT NOT NULL DEFAULT '',
		uncertain BOOLEAN NOT NULL DEFAULT FALSE,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (session_id, id),
		FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
	);
	CREATE UNIQUE INDEX IF NOT EXISTS idx_background_action_receipts_session_op ON task_session_background_action_receipts(session_id, operation_id);
	CREATE INDEX IF NOT EXISTS idx_background_action_receipts_session ON task_session_background_action_receipts(session_id);`

	sqliteBackgroundWorkSchema = `CREATE TABLE IF NOT EXISTS task_session_background_work (
		id TEXT NOT NULL,
		task_id TEXT NOT NULL,
		session_id TEXT NOT NULL,
		kind TEXT NOT NULL DEFAULT 'unknown',
		title TEXT NOT NULL DEFAULT '',
		command TEXT NOT NULL DEFAULT '',
		state TEXT NOT NULL DEFAULT 'unknown',
		parent_work_id TEXT,
		origin_turn_id TEXT NOT NULL DEFAULT '',
		source_message_id TEXT NOT NULL DEFAULT '',
		source_call_id TEXT NOT NULL DEFAULT '',
		source_provenance TEXT NOT NULL DEFAULT '',
		capabilities TEXT NOT NULL DEFAULT '',
		exit_code INTEGER,
		output TEXT NOT NULL DEFAULT '',
		output_truncated INTEGER NOT NULL DEFAULT 0,
		output_offset INTEGER NOT NULL DEFAULT 0,
		started_at TIMESTAMP,
		finished_at TIMESTAMP,
		revision INTEGER NOT NULL DEFAULT 0,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (session_id, id),
		FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
	);
	CREATE INDEX IF NOT EXISTS idx_background_work_session ON task_session_background_work(session_id);
	CREATE INDEX IF NOT EXISTS idx_background_work_task ON task_session_background_work(task_id);

	CREATE TABLE IF NOT EXISTS task_session_background_runs (
		id TEXT NOT NULL,
		workload_id TEXT NOT NULL,
		session_id TEXT NOT NULL,
		provider_run_key TEXT NOT NULL DEFAULT '',
		command_wait_json TEXT,
		state TEXT NOT NULL DEFAULT 'unknown',
		exit_code INTEGER,
		started_at TIMESTAMP,
		finished_at TIMESTAMP,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (session_id, id),
		FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
	);
	CREATE INDEX IF NOT EXISTS idx_background_runs_workload ON task_session_background_runs(session_id, workload_id);
	CREATE INDEX IF NOT EXISTS idx_background_runs_session ON task_session_background_runs(session_id);

	CREATE TABLE IF NOT EXISTS task_session_background_action_receipts (
		id TEXT NOT NULL,
		session_id TEXT NOT NULL,
		workload_id TEXT NOT NULL,
		run_id TEXT NOT NULL DEFAULT '',
		action TEXT NOT NULL,
		operation_id TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT '',
		error TEXT NOT NULL DEFAULT '',
		uncertain INTEGER NOT NULL DEFAULT 0,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (session_id, id),
		FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
	);
	CREATE UNIQUE INDEX IF NOT EXISTS idx_background_action_receipts_session_op ON task_session_background_action_receipts(session_id, operation_id);
	CREATE INDEX IF NOT EXISTS idx_background_action_receipts_session ON task_session_background_action_receipts(session_id);`
)

func (r *Repository) initBackgroundWorkSchema() error {
	schema := sqliteBackgroundWorkSchema
	if dialect.IsPostgres(r.db.DriverName()) {
		schema = postgresBackgroundWorkSchema
	}
	if _, err := r.db.Exec(schema); err != nil {
		return err
	}
	const add = "ALTER TABLE task_session_background_runs ADD COLUMN "
	if dialect.IsPostgres(r.db.DriverName()) {
		_, err := r.db.Exec(add + "IF NOT EXISTS command_wait_json TEXT")
		return err
	}
	exists, err := r.sqliteColumnExists(context.Background(), "task_session_background_runs", "command_wait_json")
	if err != nil || exists {
		return err
	}
	_, err = r.db.Exec(add + "command_wait_json TEXT")
	return err
}

func (r *Repository) UpsertBackgroundWorkload(ctx context.Context, workload *models.BackgroundWorkload) error {
	if workload == nil {
		return errors.New("background workload is nil")
	}
	tx, err := r.beginBackgroundWorkTx(ctx, workload.SessionID)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := upsertBackgroundWorkloadTx(ctx, tx, workload); err != nil {
		return err
	}
	return tx.Commit()
}

// UpsertBackgroundWorkloadAndRun commits the workload projection and its run
// in one transaction so a reader never sees a half-applied observation.
func (r *Repository) UpsertBackgroundWorkloadAndRun(
	ctx context.Context,
	workload *models.BackgroundWorkload,
	run *models.BackgroundRun,
) error {
	if workload == nil {
		return errors.New("background workload is nil")
	}
	tx, err := r.beginBackgroundWorkTx(ctx, workload.SessionID)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := upsertBackgroundWorkloadTx(ctx, tx, workload); err != nil {
		return err
	}
	if run != nil {
		if _, err := upsertBackgroundRunTx(ctx, tx, run); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// CompareAndSwapBackgroundWorkloadAndRun applies the paired projection only
// when the workload revision still matches the caller's merge base. It returns
// the committed rows from inside the same transaction so callers never need an
// unlocked reread after a write.
func (r *Repository) CompareAndSwapBackgroundWorkloadAndRun(
	ctx context.Context,
	workload *models.BackgroundWorkload,
	run *models.BackgroundRun,
	expectedRevision *int64,
) (*models.BackgroundWorkload, *models.BackgroundRun, error) {
	if workload == nil {
		return nil, nil, errors.New("background workload is nil")
	}
	tx, err := r.beginBackgroundWorkTx(ctx, workload.SessionID)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback() }()

	current, err := backgroundWorkloadTx(ctx, tx, workload.SessionID, workload.ID, true)
	if err != nil {
		return nil, nil, err
	}
	if !backgroundWorkRevisionMatches(current, expectedRevision) {
		return nil, nil, repoerrors.ErrBackgroundWorkVersionConflict
	}

	if run != nil && run.CommandWaitJSON != nil {
		prior, err := backgroundRunTx(ctx, tx, run.SessionID, run.ID)
		if err != nil {
			return nil, nil, err
		}
		if prior != nil && prior.CommandWaitJSON != nil && (run.PreviousCommandWait == nil || *prior.CommandWaitJSON != *run.PreviousCommandWait) {
			return nil, nil, repoerrors.ErrBackgroundWorkVersionConflict
		}
	}
	if err := upsertBackgroundWorkloadTx(ctx, tx, workload); err != nil {
		return nil, nil, err
	}
	if run != nil {
		if _, err := upsertBackgroundRunTx(ctx, tx, run); err != nil {
			return nil, nil, err
		}
	}
	committedWork, err := backgroundWorkloadTx(ctx, tx, workload.SessionID, workload.ID, false)
	if err != nil {
		return nil, nil, err
	}
	var committedRun *models.BackgroundRun
	if run != nil {
		committedRun, err = backgroundRunTx(ctx, tx, run.SessionID, run.ID)
		if err != nil {
			return nil, nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}
	return committedWork, committedRun, nil
}

func backgroundWorkRevisionMatches(current *models.BackgroundWorkload, expected *int64) bool {
	switch {
	case expected == nil:
		return current == nil
	case current == nil:
		return false
	default:
		return current.Revision == *expected
	}
}

// ReconcileBackgroundWorkloadAlias atomically moves one retained duplicate
// workload into its canonical identity. The target, source revision, runs and
// action receipts commit together; any stale revision or failed reference
// update leaves both rows unchanged.
func (r *Repository) ReconcileBackgroundWorkloadAlias(
	ctx context.Context,
	target *models.BackgroundWorkload,
	sourceID string,
	expectedTargetRevision *int64,
	expectedSourceRevision int64,
) (*models.BackgroundWorkload, error) {
	if !backgroundWorkloadAliasTargetValid(target, sourceID) {
		return nil, errors.New("background workload alias identity is invalid")
	}
	tx, err := r.beginBackgroundWorkTx(ctx, target.SessionID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	currentTarget, err := backgroundWorkloadTx(ctx, tx, target.SessionID, target.ID, true)
	if err != nil {
		return nil, err
	}
	if !backgroundWorkRevisionMatches(currentTarget, expectedTargetRevision) {
		return nil, repoerrors.ErrBackgroundWorkVersionConflict
	}
	source, err := backgroundWorkloadTx(ctx, tx, target.SessionID, sourceID, true)
	if err != nil {
		return nil, err
	}
	if source == nil || source.Revision != expectedSourceRevision {
		return nil, repoerrors.ErrBackgroundWorkVersionConflict
	}
	if err := upsertBackgroundWorkloadTx(ctx, tx, target); err != nil {
		return nil, err
	}
	if err := repointBackgroundWorkloadAliasReferencesTx(
		ctx, tx, target.SessionID, target.ID, sourceID,
	); err != nil {
		return nil, err
	}
	committed, err := backgroundWorkloadTx(ctx, tx, target.SessionID, target.ID, false)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return committed, nil
}

func backgroundWorkloadAliasTargetValid(
	target *models.BackgroundWorkload,
	sourceID string,
) bool {
	return target != nil && target.SessionID != "" && target.ID != "" &&
		sourceID != "" && sourceID != target.ID
}

func repointBackgroundWorkloadAliasReferencesTx(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID, targetID, sourceID string,
) error {
	now := time.Now().UTC()
	if _, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE task_session_background_runs
   SET workload_id = ?, updated_at = ? WHERE session_id = ? AND workload_id = ?`),
		targetID, now, sessionID, sourceID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE task_session_background_action_receipts
   SET workload_id = ?, updated_at = ? WHERE session_id = ? AND workload_id = ?`),
		targetID, now, sessionID, sourceID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM task_session_background_work
   WHERE session_id = ? AND id = ?`), sessionID, sourceID)
	return err
}

func backgroundWorkloadTx(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID, id string,
	lock bool,
) (*models.BackgroundWorkload, error) {
	query := `SELECT id, task_id, session_id, kind, title, command, state, parent_work_id,
				origin_turn_id, source_message_id, source_call_id, source_provenance, capabilities, exit_code,
				output, output_truncated, output_offset, started_at, finished_at,
				revision, created_at, updated_at
	   FROM task_session_background_work WHERE session_id = ? AND id = ?`
	if lock && dialect.IsPostgres(tx.DriverName()) {
		query += forUpdateClause
	}
	var work models.BackgroundWorkload
	if err := tx.GetContext(ctx, &work, tx.Rebind(query), sessionID, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &work, nil
}

func backgroundRunTx(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID, id string,
) (*models.BackgroundRun, error) {
	const query = `SELECT id, workload_id, session_id, provider_run_key, command_wait_json, state, exit_code,
				started_at, finished_at, created_at, updated_at
	   FROM task_session_background_runs WHERE session_id = ? AND id = ?`
	var run models.BackgroundRun
	if err := tx.GetContext(ctx, &run, tx.Rebind(query), sessionID, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &run, nil
}

func upsertBackgroundWorkloadTx(
	ctx context.Context,
	tx *sqlx.Tx,
	workload *models.BackgroundWorkload,
) error {
	if workload.ID == "" {
		workload.ID = uuid.New().String()
	}
	now := time.Now().UTC()
	if workload.CreatedAt.IsZero() {
		workload.CreatedAt = now
	}
	workload.UpdatedAt = now

	query := `INSERT INTO task_session_background_work (
			id, task_id, session_id, kind, title, command, state, parent_work_id,
			origin_turn_id, source_message_id, source_call_id, source_provenance, capabilities, exit_code,
			output, output_truncated, output_offset, started_at, finished_at,
			revision, created_at, updated_at
		) VALUES (
			?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?
		) ON CONFLICT (session_id, id) DO UPDATE SET
			title = excluded.title,
			command = CASE WHEN ? THEN '' WHEN excluded.command = '' THEN task_session_background_work.command ELSE excluded.command END,
			state = CASE WHEN task_session_background_work.state IN (?) AND excluded.state NOT IN (?)
  THEN task_session_background_work.state ELSE excluded.state END,
			parent_work_id = CASE WHEN excluded.parent_work_id IS NULL THEN task_session_background_work.parent_work_id ELSE excluded.parent_work_id END,
			origin_turn_id = CASE WHEN task_session_background_work.origin_turn_id = '' THEN excluded.origin_turn_id ELSE task_session_background_work.origin_turn_id END,
			source_message_id = CASE WHEN excluded.source_message_id = '' THEN task_session_background_work.source_message_id ELSE excluded.source_message_id END,
			source_call_id = CASE WHEN excluded.source_call_id = '' THEN task_session_background_work.source_call_id ELSE excluded.source_call_id END,
			source_provenance = CASE WHEN task_session_background_work.source_provenance = '' THEN excluded.source_provenance ELSE task_session_background_work.source_provenance END,
			capabilities = CASE WHEN excluded.capabilities = '' THEN task_session_background_work.capabilities ELSE excluded.capabilities END,
			exit_code = CASE WHEN task_session_background_work.state IN (?) AND excluded.state NOT IN (?)
  THEN task_session_background_work.exit_code ELSE excluded.exit_code END,
			output = excluded.output,
			output_truncated = excluded.output_truncated,
			output_offset = excluded.output_offset,
			started_at = COALESCE(task_session_background_work.started_at, excluded.started_at),
			finished_at = CASE WHEN task_session_background_work.state IN (?) AND excluded.state NOT IN (?)
  THEN task_session_background_work.finished_at ELSE excluded.finished_at END,
			revision = excluded.revision,
			updated_at = excluded.updated_at
		WHERE excluded.revision >= task_session_background_work.revision`

	query, args, err := sqlx.In(query,
		workload.ID, workload.TaskID, workload.SessionID, workload.Kind, workload.Title, workload.Command, workload.State,
		workload.ParentWorkID, workload.OriginTurnID, workload.SourceMessageID, workload.SourceCallID,
		workload.SourceProvenance, workload.Capabilities, workload.ExitCode, workload.Output, workload.OutputTruncated, workload.OutputOffset,
		workload.StartedAt, workload.FinishedAt, workload.Revision, workload.CreatedAt, workload.UpdatedAt,
		workload.ClearCommand,
		streams.TerminalRunStates, streams.TerminalRunStates,
		streams.TerminalRunStates, streams.TerminalRunStates,
		streams.TerminalRunStates, streams.TerminalRunStates,
	)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, tx.Rebind(query), args...)
	return err
}

const backgroundWorkProjectionQuery = `SELECT id, task_id, session_id, kind, title, command, state, parent_work_id,
		origin_turn_id, source_message_id, source_call_id, source_provenance, capabilities, exit_code,
		output, output_truncated, output_offset, started_at, finished_at,
		revision, created_at, updated_at,
		COALESCE((
			SELECT run.id FROM task_session_background_runs AS run
			WHERE run.session_id = task_session_background_work.session_id
				AND run.workload_id = task_session_background_work.id
			ORDER BY run.created_at DESC, run.id DESC
			LIMIT 1
		), '') AS run_id
	   FROM task_session_background_work`

func (r *Repository) GetBackgroundWorkload(ctx context.Context, sessionID, id string) (*models.BackgroundWorkload, error) {
	query := backgroundWorkProjectionQuery + ` WHERE session_id = ? AND id = ?`
	var work models.BackgroundWorkload
	err := r.ro.GetContext(ctx, &work, r.ro.Rebind(query), sessionID, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &work, nil
}

func (r *Repository) ListBackgroundWorkloadsBySession(ctx context.Context, sessionID string) ([]*models.BackgroundWorkload, error) {
	query := backgroundWorkProjectionQuery + ` WHERE session_id = ? ORDER BY created_at ASC`
	var workloads []*models.BackgroundWorkload
	err := r.ro.SelectContext(ctx, &workloads, r.ro.Rebind(query), sessionID)
	if err != nil {
		return nil, err
	}
	return workloads, nil
}

// ListSessionIDsWithOpenBackgroundWork returns the sessions that still have a
// workload in a non-terminal state.
func (r *Repository) ListSessionIDsWithOpenBackgroundWork(ctx context.Context) ([]string, error) {
	query, args, err := sqlx.In(`SELECT session_id FROM task_session_background_work WHERE state NOT IN (?)
 UNION SELECT session_id FROM task_session_background_runs WHERE state NOT IN (?)`, streams.TerminalRunStates, streams.TerminalRunStates)
	if err != nil {
		return nil, err
	}
	var sessionIDs []string
	if err := r.ro.SelectContext(ctx, &sessionIDs, r.ro.Rebind(query), args...); err != nil {
		return nil, err
	}
	return sessionIDs, nil
}

func (r *Repository) DeleteBackgroundWorkloadsBySession(ctx context.Context, sessionID string) error {
	const (
		q1 = `DELETE FROM task_session_background_action_receipts WHERE session_id = ?`
		q2 = `DELETE FROM task_session_background_runs WHERE session_id = ?`
		q3 = `DELETE FROM task_session_background_work WHERE session_id = ?`
	)
	_, _ = r.db.ExecContext(ctx, r.db.Rebind(q1), sessionID)
	_, _ = r.db.ExecContext(ctx, r.db.Rebind(q2), sessionID)
	_, err := r.db.ExecContext(ctx, r.db.Rebind(q3), sessionID)
	return err
}

func (r *Repository) UpsertBackgroundRun(ctx context.Context, run *models.BackgroundRun) error {
	if run == nil {
		return errors.New("background run is nil")
	}
	tx, err := r.beginBackgroundWorkTx(ctx, run.SessionID)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := upsertBackgroundRunTx(ctx, tx, run); err != nil {
		return err
	}
	return tx.Commit()
}

func upsertBackgroundRunTx(
	ctx context.Context,
	tx *sqlx.Tx,
	run *models.BackgroundRun,
) (bool, error) {
	if run.ID == "" {
		run.ID = uuid.New().String()
	}
	now := time.Now().UTC()
	if run.CreatedAt.IsZero() {
		run.CreatedAt = now
	}
	run.UpdatedAt = now
	write, err := reconcileBackgroundRun(ctx, tx, run)
	if err != nil {
		return false, err
	}
	if !write {
		return false, nil
	}

	query := `INSERT INTO task_session_background_runs (
			id, workload_id, session_id, provider_run_key, command_wait_json, state, exit_code,
			started_at, finished_at, created_at, updated_at
		) VALUES (
			?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?
		) ON CONFLICT (session_id, id) DO UPDATE SET
			command_wait_json = COALESCE(excluded.command_wait_json, task_session_background_runs.command_wait_json),
			state = excluded.state,
			exit_code = excluded.exit_code,
			started_at = COALESCE(task_session_background_runs.started_at, excluded.started_at),
			finished_at = excluded.finished_at,
			updated_at = excluded.updated_at`

	_, err = tx.ExecContext(ctx, tx.Rebind(query),
		run.ID, run.WorkloadID, run.SessionID, run.ProviderRunKey, run.CommandWaitJSON, run.State, run.ExitCode,
		run.StartedAt, run.FinishedAt, run.CreatedAt, run.UpdatedAt,
	)
	if err != nil {
		return false, err
	}
	return true, nil
}

func (r *Repository) GetBackgroundRun(ctx context.Context, sessionID, id string) (*models.BackgroundRun, error) {
	query := `SELECT id, workload_id, session_id, provider_run_key, command_wait_json, state, exit_code,
				started_at, finished_at, created_at, updated_at
	   FROM task_session_background_runs WHERE session_id = ? AND id = ?`
	var run models.BackgroundRun
	err := r.ro.GetContext(ctx, &run, r.ro.Rebind(query), sessionID, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &run, nil
}

func (r *Repository) ListBackgroundRunsByWorkload(ctx context.Context, sessionID, workloadID string) ([]*models.BackgroundRun, error) {
	query := `SELECT id, workload_id, session_id, provider_run_key, command_wait_json, state, exit_code,
				started_at, finished_at, created_at, updated_at
	   FROM task_session_background_runs WHERE session_id = ? AND workload_id = ? ORDER BY created_at ASC`
	var runs []*models.BackgroundRun
	err := r.ro.SelectContext(ctx, &runs, r.ro.Rebind(query), sessionID, workloadID)
	if err != nil {
		return nil, err
	}
	return runs, nil
}

func (r *Repository) executeActionReceiptWrite(ctx context.Context, receipt *models.BackgroundActionReceipt, upsert bool) error {
	if receipt == nil {
		return errors.New("background action receipt is nil")
	}
	if receipt.ID == "" {
		receipt.ID = uuid.New().String()
	}
	now := time.Now().UTC()
	if receipt.CreatedAt.IsZero() {
		receipt.CreatedAt = now
	}
	receipt.UpdatedAt = now

	query := `INSERT INTO task_session_background_action_receipts (
			id, session_id, workload_id, run_id, action, operation_id, status, error, uncertain, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	if upsert {
		query += ` ON CONFLICT (session_id, operation_id) DO UPDATE SET
			status = excluded.status,
			error = excluded.error,
			uncertain = excluded.uncertain,
			updated_at = excluded.updated_at`
	}

	_, err := r.db.ExecContext(ctx, r.db.Rebind(query),
		receipt.ID, receipt.SessionID, receipt.WorkloadID, receipt.RunID, receipt.Action,
		receipt.OperationID, receipt.Status, receipt.Error, receipt.Uncertain,
		receipt.CreatedAt, receipt.UpdatedAt,
	)
	return err
}

func (r *Repository) ReserveBackgroundActionReceipt(ctx context.Context, receipt *models.BackgroundActionReceipt) error {
	return r.executeActionReceiptWrite(ctx, receipt, false)
}

func (r *Repository) RecordBackgroundActionReceipt(ctx context.Context, receipt *models.BackgroundActionReceipt) error {
	return r.executeActionReceiptWrite(ctx, receipt, true)
}

func (r *Repository) GetBackgroundActionReceipt(ctx context.Context, sessionID, operationID string) (*models.BackgroundActionReceipt, error) {
	query := `SELECT id, session_id, workload_id, run_id, action, operation_id, status, error, uncertain, created_at, updated_at
	   FROM task_session_background_action_receipts WHERE session_id = ? AND operation_id = ?`
	var receipt models.BackgroundActionReceipt
	err := r.ro.GetContext(ctx, &receipt, r.ro.Rebind(query), sessionID, operationID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &receipt, nil
}
