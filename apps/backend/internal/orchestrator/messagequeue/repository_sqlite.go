package messagequeue

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jmoiron/sqlx"
	internaldb "github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
)

// sqliteRepository persists queued messages and pending moves.
type sqliteRepository struct {
	db *sqlx.DB // writer
	ro *sqlx.DB // reader

	mu           sync.Mutex
	sessionLocks map[string]*sync.Mutex

	// statusGenerations orders queue snapshots on SQLite without writing
	// queue_session_state.status_generation on every read. It is floored by the
	// persisted value and evicted when a session or task is purged.
	statusGenerationsMu sync.Mutex
	statusGenerations   map[string]int64

	// tasksTablePresent is whether the owning tasks table exists, resolved at
	// construction. The queue repository's isolated tests create only queue
	// tables; production databases always have the task schema. It is checked
	// OUTSIDE any transaction because a failed statement on PostgreSQL aborts
	// the whole transaction — the guard must never issue its UPDATE against a
	// missing table inside a tx.
	tasksTablePresent           bool
	taskSessionsTablePresent    bool
	taskSessionsTaskIDPresent   bool
	queuedMessagesTaskIDPresent bool
	taskStepTransitionsPresent  bool
}

// NewSQLiteRepository creates a SQLite-backed Repository. The supplied writer
// and reader are taken from the shared DB pool. initSchema runs idempotently.
func NewSQLiteRepository(writer, reader *sqlx.DB) (Repository, error) {
	r := &sqliteRepository{
		db:                writer,
		ro:                reader,
		sessionLocks:      make(map[string]*sync.Mutex),
		statusGenerations: make(map[string]int64),
	}
	if err := r.initSchema(); err != nil {
		return nil, fmt.Errorf("messagequeue: init schema: %w", err)
	}
	if err := r.ensureSessionTransferCompensationSchema(context.Background()); err != nil {
		return nil, fmt.Errorf("messagequeue: init session transfer schema: %w", err)
	}
	if err := r.ensureEditLeaseSchema(context.Background()); err != nil {
		return nil, fmt.Errorf("messagequeue: init edit lease schema: %w", err)
	}
	if err := r.ensureQueueDispatchRecoverySchema(context.Background()); err != nil {
		return nil, fmt.Errorf("messagequeue: init dispatch recovery schema: %w", err)
	}
	if err := r.ensureSendNowClaimRecoverySchema(context.Background()); err != nil {
		return nil, fmt.Errorf("messagequeue: init Send Now recovery schema: %w", err)
	}
	var present bool
	var err error
	if writer.DriverName() == "pgx" {
		err = writer.Get(&present, `SELECT to_regclass('tasks') IS NOT NULL AND to_regclass('task_sessions') IS NOT NULL`)
	} else {
		err = writer.Get(&present, `SELECT
			EXISTS (SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'tasks')
			AND EXISTS (SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'task_sessions')`)
	}
	if err != nil {
		return nil, fmt.Errorf("messagequeue: resolve tasks table presence: %w", err)
	}
	r.tasksTablePresent = present
	if writer.DriverName() == "pgx" {
		err = writer.Get(&present, `SELECT to_regclass('task_sessions') IS NOT NULL`)
	} else {
		err = writer.Get(&present, `SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'task_sessions')`)
	}
	if err != nil {
		return nil, fmt.Errorf("messagequeue: resolve task_sessions table presence: %w", err)
	}
	r.taskSessionsTablePresent = present
	if present {
		r.taskSessionsTaskIDPresent, err = internaldb.ColumnExists(writer, "task_sessions", "task_id")
		if err != nil {
			return nil, fmt.Errorf("messagequeue: resolve task session task id column: %w", err)
		}
	}
	r.queuedMessagesTaskIDPresent, err = internaldb.ColumnExists(writer, "queued_messages", "task_id")
	if err != nil {
		return nil, fmt.Errorf("messagequeue: resolve queue task id column: %w", err)
	}
	r.taskStepTransitionsPresent, err = r.sharedTablePresent("task_step_transitions")
	if err != nil {
		return nil, fmt.Errorf("messagequeue: resolve task step transitions table presence: %w", err)
	}
	if present {
		// Older isolated queue fixtures can provide a task_sessions table
		// without the incarnation column. They still use the legacy queue API,
		// so there is no identity to backfill until the owning schema migrates.
		incarnationColumn, columnErr := internaldb.ColumnExists(writer, "task_sessions", "queue_incarnation_id")
		if columnErr != nil {
			return nil, fmt.Errorf("messagequeue: resolve task session incarnation column: %w", columnErr)
		}
		if incarnationColumn {
			if err := r.migratePendingMoveIdentities(); err != nil {
				return nil, fmt.Errorf("messagequeue: migrate pending move identities: %w", err)
			}
		}
	}
	return r, nil
}

func (r *sqliteRepository) sharedTablePresent(name string) (bool, error) {
	present, err := internaldb.TableExists(r.db, name)
	if err != nil {
		return false, fmt.Errorf("resolve shared table %s presence: %w", name, err)
	}
	return present, nil
}

func (r *sqliteRepository) migratePendingMoveIdentities() error {
	if _, err := r.db.Exec(r.db.Rebind(`
		UPDATE pending_moves
		   SET session_incarnation_id = (
		       SELECT queue_incarnation_id FROM task_sessions
		        WHERE task_sessions.id = pending_moves.session_id
		          AND task_sessions.task_id = pending_moves.task_id
		   )
		 WHERE session_incarnation_id = ''
		   AND EXISTS (
		       SELECT 1 FROM task_sessions
		        WHERE task_sessions.id = pending_moves.session_id
		          AND task_sessions.task_id = pending_moves.task_id
		   )
	`)); err != nil {
		return fmt.Errorf("backfill pending move session incarnations: %w", err)
	}
	if _, err := r.db.Exec(`DELETE FROM pending_moves WHERE session_incarnation_id = ''`); err != nil {
		return fmt.Errorf("delete unmatched legacy pending moves: %w", err)
	}
	return nil
}

// withSessionLock serializes the queue mutations of one session so a concurrent
// merge and drain cannot interleave between their reads and writes. It is
// per-session (not global), so unrelated sessions proceed in parallel. The
// affected-row checks remain the authoritative guard across processes (e.g.
// multiple backends sharing a Postgres queue); the lock makes in-process
// merge-wins/drain-wins ordering deterministic.
//
// lockSessionTx is the cross-process counterpart: every mutating method takes
// the per-session queue_session_locks row inside its transaction and rejects
// mutations while a durable transfer owns that session. SQLite serializes
// writers globally; PostgreSQL locks the session row with FOR UPDATE.
func (r *sqliteRepository) lockSessionTx(ctx context.Context, tx *sqlx.Tx, sessionID string) error {
	if err := r.lockSessionTxUnfenced(ctx, tx, sessionID); err != nil {
		return err
	}
	return guardSessionTransferTx(ctx, tx, r.db, sessionID)
}

func (r *sqliteRepository) lockSessionTxUnfenced(ctx context.Context, tx *sqlx.Tx, sessionID string) error {
	return lockSessionTxIn(ctx, tx, r.db, sessionID)
}

func (r *sqliteRepository) beginSessionMutationTx(
	ctx context.Context,
	sessionID, operation string,
) (*sqlx.Tx, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin %s: %w", operation, err)
	}
	if err := r.lockSessionTx(ctx, tx, sessionID); err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	return tx, nil
}

func (r *sqliteRepository) withSessionTransferFence(
	ctx context.Context,
	sessionID string,
	fn func(context.Context) error,
) error {
	tx, err := r.beginSessionMutationTx(ctx, sessionID, "session transfer fence")
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(ctx); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *sqliteRepository) validateSessionEntryForEditReplay(
	ctx context.Context,
	sessionID, entryID string,
) error {
	tx, err := r.beginSessionMutationTx(ctx, sessionID, "validate edit replay")
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var present bool
	if err := tx.GetContext(ctx, &present, r.db.Rebind(`
		SELECT EXISTS (
			SELECT 1 FROM queued_messages WHERE session_id = ? AND id = ?
		)
	`), sessionID, entryID); err != nil {
		return fmt.Errorf("validate edit replay entry: %w", err)
	}
	if !present {
		return ErrEntryNotFound
	}
	return tx.Commit()
}

// guardActiveTaskTx rejects queue admissions whose owning task is not live
// (archived or deleted). It takes the task-row lock, so admission serializes
// with task lifecycle cleanup in the global task-row -> session-lock order and
// a post-delete/post-archive admission cannot leave a queue row that survives
// the task's purge. SQLite's single writer is the serialization. When the
// owning tasks table is absent (the queue repository's isolated tests create
// only queue tables) the guard is skipped — the presence check happens at
// construction, never inside the transaction, because a failed statement
// would abort the whole PostgreSQL transaction.
func (r *sqliteRepository) guardActiveTaskTx(ctx context.Context, tx *sqlx.Tx, taskID string) error {
	if !r.tasksTablePresent {
		return nil
	}
	res, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE tasks SET updated_at = updated_at
		WHERE id = ? AND archived_at IS NULL
	`), taskID)
	if err != nil {
		return fmt.Errorf("guard active task for queue admission: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("guard active task rows affected: %w", err)
	}
	if affected == 0 {
		return ErrTaskInactive
	}
	return nil
}

// guardActiveTaskReadTx rejects snapshots whose owning task is not live. Unlike
// guardActiveTaskTx it takes no task-row write lock, so it can run inside a
// read-only snapshot transaction.
func (r *sqliteRepository) guardActiveTaskReadTx(ctx context.Context, tx *sqlx.Tx, taskID string) error {
	if !r.tasksTablePresent {
		return nil
	}
	var active bool
	if err := tx.GetContext(ctx, &active, r.db.Rebind(`
		SELECT EXISTS (SELECT 1 FROM tasks WHERE id = ? AND archived_at IS NULL)
	`), taskID); err != nil {
		return fmt.Errorf("guard active task for queue snapshot: %w", err)
	}
	if !active {
		return ErrTaskInactive
	}
	return nil
}

// validateWorkflowEntryTx checks the launch-time entry after the task row has
// been locked by guardActiveTaskTx. Workflow moves take the same task-row lock
// before writing their transition ledger row, so this check and queue insert
// form one admission boundary rather than a read-then-write race.
func (r *sqliteRepository) validateWorkflowEntryTx(
	ctx context.Context,
	tx *sqlx.Tx,
	taskID string,
	sessionID string,
	entry *WorkflowEntryIdentity,
) error {
	if entry == nil {
		return nil
	}
	if !r.tasksTablePresent || !r.taskStepTransitionsPresent ||
		(entry.TransitionID <= 0 && entry.ExpectedTaskResourceVersion == "") {
		return ErrWorkflowEntryMismatch
	}
	query := `SELECT COALESCE(workflow_id, ''), COALESCE(workflow_step_id, ''), updated_at
		FROM tasks WHERE id = ? AND archived_at IS NULL`
	if r.db.DriverName() == "pgx" {
		query += ` FOR UPDATE`
	}
	var workflowID, workflowStepID string
	var taskUpdatedAt time.Time
	if err := tx.QueryRowxContext(ctx, r.db.Rebind(query), taskID).Scan(&workflowID, &workflowStepID, &taskUpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrTaskInactive
		}
		return fmt.Errorf("read workflow entry for queue admission: %w", err)
	}
	if workflowID != entry.WorkflowID || workflowStepID != entry.WorkflowStepID {
		return ErrWorkflowEntryMismatch
	}
	if entry.ExpectedTaskResourceVersion != "" {
		expected, err := time.Parse(time.RFC3339Nano, entry.ExpectedTaskResourceVersion)
		if err != nil || !taskUpdatedAt.Equal(expected) {
			return ErrWorkflowEntryMismatch
		}
	}
	if entry.EnforceTaskManagementClaim {
		var ownerKind, installationID, instanceKey string
		var claimGeneration int64
		claimErr := tx.QueryRowContext(ctx, r.db.Rebind(`
			SELECT owner_kind, installation_id, instance_key, generation
			FROM task_management_claims WHERE task_id = ?
		`), taskID).Scan(&ownerKind, &installationID, &instanceKey, &claimGeneration)
		if claimErr != nil && !errors.Is(claimErr, sql.ErrNoRows) {
			return fmt.Errorf("read task management claim during queue admission: %w", claimErr)
		}
		if errors.Is(claimErr, sql.ErrNoRows) &&
			(entry.ManagementInstallationID != "" || entry.ManagementInstanceKey != "" || entry.ExpectedClaimGeneration != 0) {
			return ErrTaskManagementClaimChanged
		}
		if claimErr == nil && ownerKind != "" &&
			(ownerKind != "plugin" || entry.ManagementInstallationID != installationID || entry.ManagementInstanceKey != instanceKey || entry.ExpectedClaimGeneration != claimGeneration) {
			return ErrTaskManagementClaimChanged
		}
		if claimErr == nil && ownerKind == "" &&
			(entry.ManagementInstallationID != "" || entry.ManagementInstanceKey != "" || entry.ExpectedClaimGeneration != claimGeneration) {
			return ErrTaskManagementClaimChanged
		}
	}
	if entry.ExpectedSessionResourceVersion != "" {
		sessionQuery := `SELECT updated_at FROM task_sessions WHERE id = ? AND task_id = ?`
		if r.db.DriverName() == postgresDriverName {
			sessionQuery += ` FOR UPDATE`
		}
		var sessionUpdatedAt time.Time
		if err := tx.QueryRowxContext(ctx, r.db.Rebind(sessionQuery), sessionID, taskID).Scan(&sessionUpdatedAt); err != nil {
			return ErrWorkflowEntryMismatch
		}
		expected, err := time.Parse(time.RFC3339Nano, entry.ExpectedSessionResourceVersion)
		if err != nil || !sessionUpdatedAt.Equal(expected) {
			return ErrWorkflowEntryMismatch
		}
	}
	if entry.RejectPendingMove {
		var pending bool
		if err := tx.GetContext(ctx, &pending, r.db.Rebind(`
			SELECT EXISTS (SELECT 1 FROM pending_moves WHERE task_id = ? AND session_id = ?)
		`), taskID, sessionID); err != nil {
			return fmt.Errorf("check pending workflow transition: %w", err)
		}
		if pending {
			return ErrWorkflowEntryMismatch
		}
	}
	if entry.TransitionID > 0 {
		var transitionID int64
		if err := tx.GetContext(ctx, &transitionID, r.db.Rebind(`
			SELECT id FROM task_step_transitions
			WHERE task_id = ?
			ORDER BY id DESC
			LIMIT 1
		`), taskID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrWorkflowEntryMismatch
			}
			return fmt.Errorf("read workflow transition for queue admission: %w", err)
		}
		if transitionID != entry.TransitionID {
			return ErrWorkflowEntryMismatch
		}
	}
	generation, err := getLifecycleGenerationTx(ctx, tx, r.db, taskID)
	if err != nil {
		return err
	}
	if generation != entry.LifecycleGeneration {
		return ErrLifecycleCancelled
	}
	return nil
}

func persistTaskManagementFenceTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	queueID, taskID string,
	entry WorkflowEntryIdentity,
) error {
	if !entry.EnforceTaskManagementClaim {
		return nil
	}
	if queueID == "" || taskID == "" || entry.ExpectedClaimGeneration < 0 ||
		(entry.ManagementInstallationID == "") != (entry.ManagementInstanceKey == "") {
		return ErrTaskManagementClaimChanged
	}
	if _, err := tx.ExecContext(ctx, db.Rebind(`
		INSERT INTO queue_task_management_fences (queue_id, task_id, installation_id, instance_key, generation)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(queue_id) DO UPDATE SET
			task_id = excluded.task_id,
			installation_id = excluded.installation_id,
			instance_key = excluded.instance_key,
			generation = excluded.generation
	`), queueID, taskID, entry.ManagementInstallationID, entry.ManagementInstanceKey, entry.ExpectedClaimGeneration); err != nil {
		return fmt.Errorf("persist queue task management fence: %w", err)
	}
	return nil
}

func (r *sqliteRepository) taskManagementFenceIsStaleTx(
	ctx context.Context,
	tx *sqlx.Tx,
	queueID, taskID string,
) (bool, error) {
	var installationID, instanceKey string
	var expectedGeneration int64
	err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT installation_id, instance_key, generation
		FROM queue_task_management_fences WHERE queue_id = ? AND task_id = ?
	`), queueID, taskID).Scan(&installationID, &instanceKey, &expectedGeneration)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read queue task management fence: %w", err)
	}
	var ownerKind, currentInstallation, currentInstance string
	var currentGeneration int64
	err = tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT owner_kind, installation_id, instance_key, generation
		FROM task_management_claims WHERE task_id = ?
	`), taskID).Scan(&ownerKind, &currentInstallation, &currentInstance, &currentGeneration)
	if errors.Is(err, sql.ErrNoRows) {
		return installationID != "" || instanceKey != "" || expectedGeneration != 0, nil
	}
	if err != nil {
		return false, fmt.Errorf("read current task management claim for queued message: %w", err)
	}
	if ownerKind == "plugin" {
		return installationID != currentInstallation || instanceKey != currentInstance || expectedGeneration != currentGeneration, nil
	}
	return ownerKind != "" || installationID != "" || instanceKey != "" || expectedGeneration != currentGeneration, nil
}

// guardSessionTx verifies that the owning task session still exists. The
// session lock acquired before this call already rejects active transfers.
func (r *sqliteRepository) guardSessionTx(ctx context.Context, tx *sqlx.Tx, sessionID, taskID string) error {
	return r.guardSessionOwnerTx(ctx, tx, sessionID, taskID)
}

func (r *sqliteRepository) guardSessionOwnerTx(ctx context.Context, tx *sqlx.Tx, sessionID, taskID string) error {
	if !r.tasksTablePresent || !r.taskSessionsTablePresent || !r.taskSessionsTaskIDPresent {
		return nil
	}
	query := `SELECT EXISTS (SELECT 1 FROM task_sessions WHERE id = ?`
	args := []interface{}{sessionID}
	if taskID != "" {
		query += ` AND task_id = ?`
		args = append(args, taskID)
	}
	query += `)`
	var present bool
	if err := tx.GetContext(ctx, &present, r.db.Rebind(query), args...); err != nil {
		return fmt.Errorf("guard task session for queue write: %w", err)
	}
	if !present {
		return ErrTaskInactive
	}
	return nil
}
func (r *sqliteRepository) captureReservationGenerationsTx(
	ctx context.Context,
	tx *sqlx.Tx,
	msg *QueuedMessage,
) error {
	sessionGeneration, err := r.getSendNowGenerationTx(ctx, tx, msg.SessionID)
	if err != nil {
		return err
	}
	var lifecycleGeneration int64
	if msg.TaskID != "" {
		lifecycleGeneration, err = getLifecycleGenerationTx(ctx, tx, r.db, msg.TaskID)
		if err != nil {
			return err
		}
	}
	msg.reservationSessionGeneration = sessionGeneration
	msg.reservationLifecycleGeneration = lifecycleGeneration
	msg.reservationGenerationsCaptured = true
	return nil
}

// LockSessionInTransaction acquires the queue's cross-process session lock
// inside an existing transaction and rejects mutations during an active
// durable transfer.
func LockSessionInTransaction(ctx context.Context, tx *sqlx.Tx, db *sqlx.DB, sessionID string) error {
	if err := lockSessionTxIn(ctx, tx, db, sessionID); err != nil {
		return err
	}
	return GuardSessionTransferInTransaction(ctx, tx, db, sessionID)
}

// LockSessionPairInTransaction acquires both transfer-session locks without
// applying the mutation fence. It is reserved for the owned transfer itself,
// which must mutate attachment claims while its compensation row is active.
func LockSessionPairInTransaction(
	ctx context.Context, tx *sqlx.Tx, db *sqlx.DB, firstSessionID, secondSessionID string,
) error {
	first, second := firstSessionID, secondSessionID
	if first > second {
		first, second = second, first
	}
	if err := lockSessionTxIn(ctx, tx, db, first); err != nil {
		return err
	}
	if first != second {
		if err := lockSessionTxIn(ctx, tx, db, second); err != nil {
			return err
		}
	}
	return nil
}

func (r *sqliteRepository) validateSessionIdentityTx(
	ctx context.Context,
	tx *sqlx.Tx,
	identity QueueSessionIdentity,
) error {
	if !r.tasksTablePresent {
		return ErrSessionIdentityMismatch
	}
	var incarnationID string
	query := `
		SELECT queue_incarnation_id
		  FROM task_sessions
		 WHERE id = ? AND task_id = ?`
	if r.db.DriverName() == "pgx" {
		query += postgresForUpdateSuffix
	}
	err := tx.GetContext(
		ctx,
		&incarnationID,
		r.db.Rebind(query),
		identity.SessionID,
		identity.TaskID,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrSessionIdentityMismatch
	}
	if err != nil {
		return fmt.Errorf("validate queue session identity: %w", err)
	}
	if incarnationID != identity.SessionIncarnationID {
		return ErrSessionIdentityMismatch
	}
	return nil
}

func (r *sqliteRepository) guardOptionalActiveTaskTx(
	ctx context.Context,
	tx *sqlx.Tx,
	identity *QueueSessionIdentity,
) error {
	if identity == nil {
		return nil
	}
	return r.guardActiveTaskTx(ctx, tx, identity.TaskID)
}

func (r *sqliteRepository) validateOptionalSessionIdentityTx(
	ctx context.Context,
	tx *sqlx.Tx,
	identity *QueueSessionIdentity,
) error {
	if identity == nil {
		return nil
	}
	return r.validateSessionIdentityTx(ctx, tx, *identity)
}

func (r *sqliteRepository) ResolveSessionIdentity(ctx context.Context, taskID, sessionID string) (QueueSessionIdentity, error) {
	if taskID == "" || sessionID == "" {
		return QueueSessionIdentity{}, ErrSessionIdentityMismatch
	}
	if !r.tasksTablePresent {
		return QueueSessionIdentity{}, ErrSessionIdentityMismatch
	}
	var incarnationID string
	err := r.ro.GetContext(ctx, &incarnationID, r.db.Rebind(`
		SELECT queue_incarnation_id FROM task_sessions WHERE id = ? AND task_id = ?
	`), sessionID, taskID)
	if errors.Is(err, sql.ErrNoRows) {
		return QueueSessionIdentity{}, ErrSessionIdentityMismatch
	}
	if err != nil {
		return QueueSessionIdentity{}, fmt.Errorf("resolve queue session identity: %w", err)
	}
	if incarnationID == "" {
		return QueueSessionIdentity{}, ErrSessionIdentityMismatch
	}
	return QueueSessionIdentity{
		TaskID: taskID, SessionID: sessionID, SessionIncarnationID: incarnationID,
	}, nil
}

// lockSessionTxIn takes the per-session cross-process lock inside an existing
// transaction (see lockSessionTx). It is the shared core used by the
// repository methods and by PurgeTaskInTransaction, which runs inside the task
// repository's archive transaction.
func lockSessionTxIn(ctx context.Context, tx *sqlx.Tx, db *sqlx.DB, sessionID string) error {
	if _, err := tx.ExecContext(ctx, db.Rebind(`
		INSERT INTO queue_session_locks (session_id) VALUES (?)
		ON CONFLICT(session_id) DO NOTHING
	`), sessionID); err != nil {
		return fmt.Errorf("ensure queue session lock row: %w", err)
	}
	if db.DriverName() != "pgx" {
		// SQLite has a single writer: the INSERT above already holds the
		// database write lock for this transaction, serializing it against
		// every other writer. FOR UPDATE is not valid SQLite syntax.
		return nil
	}
	var one int
	if err := tx.GetContext(ctx, &one, db.Rebind(`
		SELECT 1 FROM queue_session_locks WHERE session_id = ? FOR UPDATE
	`), sessionID); err != nil {
		return fmt.Errorf("acquire queue session lock: %w", err)
	}
	return nil
}

func (r *sqliteRepository) withSessionLock(sessionID string) func() {
	r.mu.Lock()
	lock := r.sessionLocks[sessionID]
	if lock == nil {
		lock = &sync.Mutex{}
		r.sessionLocks[sessionID] = lock
	}
	r.mu.Unlock()
	lock.Lock()
	return func() { lock.Unlock() }
}

// initSchema creates the queue tables and indexes idempotently.
func (r *sqliteRepository) initSchema() error {
	_, err := r.db.Exec(`
	CREATE TABLE IF NOT EXISTS queued_messages (
		id               TEXT PRIMARY KEY,
		session_id       TEXT NOT NULL,
		task_id          TEXT NOT NULL,
		position         INTEGER NOT NULL,
		content          TEXT NOT NULL DEFAULT '',
		model            TEXT NOT NULL DEFAULT '',
		plan_mode        INTEGER NOT NULL DEFAULT 0,
		attachments_json TEXT NOT NULL DEFAULT '[]',
		metadata_json    TEXT NOT NULL DEFAULT '{}',
		queued_at        TIMESTAMP NOT NULL,
		queued_by        TEXT NOT NULL DEFAULT ''
	);
	CREATE TABLE IF NOT EXISTS queue_task_management_fences (
		queue_id TEXT PRIMARY KEY REFERENCES queued_messages(id) ON DELETE CASCADE,
		task_id TEXT NOT NULL,
		installation_id TEXT NOT NULL DEFAULT '',
		instance_key TEXT NOT NULL DEFAULT '',
		generation BIGINT NOT NULL DEFAULT 0
	);
	DROP INDEX IF EXISTS idx_queued_messages_session_position;
	CREATE INDEX IF NOT EXISTS idx_queued_messages_session_order ON queued_messages(session_id, position, id);
	CREATE INDEX IF NOT EXISTS idx_queued_messages_task_activity ON queued_messages(task_id, queued_by, queued_at);

	CREATE TABLE IF NOT EXISTS lifecycle_queue_generations (
		task_id    TEXT PRIMARY KEY,
		generation INTEGER NOT NULL DEFAULT 0
	);

	CREATE TABLE IF NOT EXISTS pending_moves (
		id               TEXT PRIMARY KEY,
		move_id          TEXT NOT NULL DEFAULT '',
		session_incarnation_id TEXT NOT NULL DEFAULT '',
		session_id       TEXT NOT NULL UNIQUE,
		task_id          TEXT NOT NULL DEFAULT '',
		workflow_id      TEXT NOT NULL DEFAULT '',
		workflow_step_id TEXT NOT NULL DEFAULT '',
		from_step_id     TEXT NOT NULL DEFAULT '',
		from_transition_id BIGINT NOT NULL DEFAULT 0,
		step_position    INTEGER NOT NULL DEFAULT 0,
		queued_at        TIMESTAMP NOT NULL,
		actor            TEXT NOT NULL DEFAULT '',
		sender_session_id TEXT NOT NULL DEFAULT '',
		entry_options_json TEXT NOT NULL DEFAULT '{}'
	);

	-- Per-session cross-process mutex. Every queue mutation takes this row
	-- inside its transaction, so a tail scan and a tail change (insert,
	-- drain, reorder, transfer) cannot interleave between backend instances
	-- sharing one queue database. SQLite treats FOR UPDATE as a no-op and
	-- serializes writes at the DB level anyway; Postgres enforces the row lock.
	CREATE TABLE IF NOT EXISTS queue_session_locks (
		session_id TEXT PRIMARY KEY
	);

	CREATE TABLE IF NOT EXISTS queue_session_state (
		session_id             TEXT PRIMARY KEY,
		session_incarnation_id TEXT NOT NULL DEFAULT '',
		auto_run              INTEGER NOT NULL DEFAULT 1,
		auto_run_stop_id      TEXT NOT NULL DEFAULT '',
		auto_merge_override   INTEGER,
		auto_merge_revision   BIGINT NOT NULL DEFAULT 0,
		send_now_generation   BIGINT NOT NULL DEFAULT 0,
		status_generation     BIGINT NOT NULL DEFAULT 0,
		next_position         BIGINT NOT NULL DEFAULT 0
	);

	-- One durable handoff per session. reserveHeadTx decodes claim_json to
	-- keep FIFO from taking a row an open Send Now claim still owns.
	CREATE TABLE IF NOT EXISTS queue_send_now_claims (
		session_id  TEXT PRIMARY KEY,
		claim_id    TEXT NOT NULL,
		claim_json  TEXT NOT NULL,
		accepted    INTEGER NOT NULL DEFAULT 0,
		created_at  TIMESTAMP NOT NULL
	);
	`)
	if err != nil {
		return err
	}
	if _, err := r.db.Exec(queueAdmissionReceiptSchema); err != nil {
		return fmt.Errorf("create queue admission receipts: %w", err)
	}
	if err := initManagedInputSchema(r.db); err != nil {
		return err
	}
	// Existing installations may have the pre-audit shape; fresh installs
	// already get both audit columns from CREATE TABLE above, so these replay
	// as duplicate-column errors there.
	if _, alterErr := r.db.Exec(`ALTER TABLE pending_moves ADD COLUMN actor TEXT NOT NULL DEFAULT ''`); alterErr != nil && !internaldb.IsDuplicateColumnError(alterErr) {
		return alterErr
	}
	if _, alterErr := r.db.Exec(`ALTER TABLE pending_moves ADD COLUMN sender_session_id TEXT NOT NULL DEFAULT ''`); alterErr != nil && !internaldb.IsDuplicateColumnError(alterErr) {
		return alterErr
	}
	if _, alterErr := r.db.Exec(`ALTER TABLE pending_moves ADD COLUMN move_id TEXT NOT NULL DEFAULT ''`); alterErr != nil && !internaldb.IsDuplicateColumnError(alterErr) {
		return alterErr
	}
	if _, alterErr := r.db.Exec(`ALTER TABLE pending_moves ADD COLUMN entry_options_json TEXT NOT NULL DEFAULT '{}'`); alterErr != nil && !internaldb.IsDuplicateColumnError(alterErr) {
		return alterErr
	}
	if _, alterErr := r.db.Exec(`ALTER TABLE pending_moves ADD COLUMN session_incarnation_id TEXT NOT NULL DEFAULT ''`); alterErr != nil && !internaldb.IsDuplicateColumnError(alterErr) {
		return alterErr
	}
	if _, alterErr := r.db.Exec(`ALTER TABLE pending_moves ADD COLUMN from_step_id TEXT NOT NULL DEFAULT ''`); alterErr != nil && !internaldb.IsDuplicateColumnError(alterErr) {
		return alterErr
	}
	if _, alterErr := r.db.Exec(`ALTER TABLE pending_moves ADD COLUMN from_transition_id BIGINT NOT NULL DEFAULT 0`); alterErr != nil && !internaldb.IsDuplicateColumnError(alterErr) {
		return alterErr
	}
	for _, migration := range []struct {
		name string
		sql  string
	}{
		{"session incarnation", `ALTER TABLE queue_session_state ADD COLUMN session_incarnation_id TEXT NOT NULL DEFAULT ''`},
		{"Auto-merge override", `ALTER TABLE queue_session_state ADD COLUMN auto_merge_override INTEGER`},
		{"Auto-merge revision", `ALTER TABLE queue_session_state ADD COLUMN auto_merge_revision BIGINT NOT NULL DEFAULT 0`},
		{"Send Now generation", `ALTER TABLE queue_session_state ADD COLUMN send_now_generation BIGINT NOT NULL DEFAULT 0`},
		{"Status generation", `ALTER TABLE queue_session_state ADD COLUMN status_generation BIGINT NOT NULL DEFAULT 0`},
		{"Queue position", `ALTER TABLE queue_session_state ADD COLUMN next_position BIGINT NOT NULL DEFAULT 0`},
		{"Auto-run Stop ID", `ALTER TABLE queue_session_state ADD COLUMN auto_run_stop_id TEXT NOT NULL DEFAULT ''`},
	} {
		if _, alterErr := r.db.Exec(migration.sql); alterErr != nil && !internaldb.IsDuplicateColumnError(alterErr) {
			return fmt.Errorf("add queue state %s: %w", migration.name, alterErr)
		}
	}
	return nil
}
func (r *sqliteRepository) nextQueuePositionTx(ctx context.Context, tx *sqlx.Tx, sessionID string) (int64, error) {
	var maxPos sql.NullInt64
	if err := tx.GetContext(ctx, &maxPos,
		r.db.Rebind(`SELECT MAX(position) FROM queued_messages WHERE session_id = ?`), sessionID,
	); err != nil {
		return 0, fmt.Errorf("max queue position: %w", err)
	}
	var nextPosition int64
	err := tx.GetContext(ctx, &nextPosition, r.db.Rebind(`
		SELECT next_position FROM queue_session_state WHERE session_id = ?
	`), sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		nextPosition = 0
	} else if err != nil {
		return 0, fmt.Errorf("read next queue position: %w", err)
	}
	if maxPos.Valid && maxPos.Int64 > nextPosition {
		nextPosition = maxPos.Int64
	}
	nextPosition++
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO queue_session_state (session_id, next_position) VALUES (?, ?)
		ON CONFLICT(session_id) DO UPDATE SET next_position = excluded.next_position
	`), sessionID, nextPosition); err != nil {
		return 0, fmt.Errorf("advance next queue position: %w", err)
	}
	return nextPosition, nil
}

func (r *sqliteRepository) bumpQueuePositionTx(ctx context.Context, tx *sqlx.Tx, sessionID string, position int64) error {
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO queue_session_state (session_id, next_position) VALUES (?, ?)
		ON CONFLICT(session_id) DO UPDATE SET next_position =
			CASE WHEN queue_session_state.next_position < excluded.next_position
				THEN excluded.next_position ELSE queue_session_state.next_position END
	`), sessionID, position); err != nil {
		return fmt.Errorf("record queue position: %w", err)
	}
	return nil
}

// marshalEntryOptions encodes one-shot move overrides for the pending_moves
// row. Option-less moves round-trip through the empty object so an existing
// row (or an ordinary move) decodes back to nil.
func marshalEntryOptions(options *workflowmove.EntryOptions) string {
	encoded, err := workflowmove.EncodeEntryOptionsJSON(options)
	if err != nil {
		return "{}"
	}
	return string(encoded)
}

func decodeEntryOptions(encoded string) (*workflowmove.EntryOptions, error) {
	return workflowmove.DecodeEntryOptionsJSON([]byte(encoded))
}

// Insert appends a new entry at the tail of the session's FIFO queue.
func (r *sqliteRepository) Insert(ctx context.Context, msg *QueuedMessage, maxPerSession int) error {
	return r.insert(ctx, nil, msg, nil, maxPerSession, nil, nil)
}

func (r *sqliteRepository) InsertForSession(ctx context.Context, identity QueueSessionIdentity, msg *QueuedMessage, maxPerSession int) error {
	if msg == nil || msg.SessionID != identity.SessionID || msg.TaskID != identity.TaskID {
		return ErrSessionIdentityMismatch
	}
	return r.insert(ctx, &identity, msg, nil, maxPerSession, nil, nil)
}

func (r *sqliteRepository) InsertForSessionWithClaim(ctx context.Context, identity QueueSessionIdentity, msg *QueuedMessage, claim QueueAttachmentClaim, maxPerSession int) error {
	if msg == nil || msg.SessionID != identity.SessionID || msg.TaskID != identity.TaskID {
		return ErrSessionIdentityMismatch
	}
	return r.insert(ctx, &identity, msg, &claim, maxPerSession, nil, nil)
}

func (r *sqliteRepository) InsertForSessionWithPolicy(
	ctx context.Context,
	identity QueueSessionIdentity,
	msg *QueuedMessage,
	claim *QueueAttachmentClaim,
	maxPerSession int,
	policy AdmissionPolicy,
) error {
	if msg == nil || msg.SessionID != identity.SessionID || msg.TaskID != identity.TaskID {
		return ErrSessionIdentityMismatch
	}
	return r.insert(ctx, &identity, msg, claim, maxPerSession, &policy, nil)
}

func (r *sqliteRepository) InsertForSessionWithWorkflowEntry(
	ctx context.Context,
	identity QueueSessionIdentity,
	entry WorkflowEntryIdentity,
	msg *QueuedMessage,
	claim *QueueAttachmentClaim,
	maxPerSession int,
	policy *AdmissionPolicy,
) error {
	if msg == nil || msg.SessionID != identity.SessionID || msg.TaskID != identity.TaskID {
		return ErrSessionIdentityMismatch
	}
	return r.insert(ctx, &identity, msg, claim, maxPerSession, policy, &entry)
}

func (r *sqliteRepository) insert(
	ctx context.Context,
	identity *QueueSessionIdentity,
	msg *QueuedMessage,
	claim *QueueAttachmentClaim,
	maxPerSession int,
	policy *AdmissionPolicy,
	workflowEntry *WorkflowEntryIdentity,
) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin insert tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.guardActiveTaskTx(ctx, tx, msg.TaskID); err != nil {
		return err
	}
	if err := r.validateWorkflowEntryTx(ctx, tx, msg.TaskID, msg.SessionID, workflowEntry); err != nil {
		return err
	}
	if err := r.lockSessionTx(ctx, tx, msg.SessionID); err != nil {
		return err
	}
	if err := r.guardSessionTx(ctx, tx, msg.SessionID, msg.TaskID); err != nil {
		return err
	}
	if err := r.validateOptionalSessionIdentityTx(ctx, tx, identity); err != nil {
		return err
	}
	if err := r.validateAutoMergePolicyTx(ctx, tx, identity, policy); err != nil {
		return err
	}

	if err := r.ensureQueueCapacityTx(ctx, tx, msg.SessionID, maxPerSession); err != nil {
		return err
	}
	if err := claimOptionalMessageAttachmentsTx(ctx, tx, identity, claim, msg.TaskID, msg.SessionID); err != nil {
		return err
	}

	position, err := r.nextQueuePositionTx(ctx, tx, msg.SessionID)
	if err != nil {
		return err
	}
	msg.Position = position
	if msg.ID == "" {
		msg.ID = uuid.New().String()
	}
	if msg.QueuedAt.IsZero() {
		msg.QueuedAt = time.Now().UTC()
	}

	attachmentsJSON, err := marshalAttachments(msg.Attachments)
	if err != nil {
		return err
	}
	metadataJSON, err := marshalMetadata(msg.Metadata)
	if err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO queued_messages
			(id, session_id, task_id, position, content, model, plan_mode, attachments_json, metadata_json, queued_at, queued_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`),
		msg.ID, msg.SessionID, msg.TaskID, msg.Position, msg.Content, msg.Model,
		boolToInt(msg.PlanMode), attachmentsJSON, metadataJSON, msg.QueuedAt, msg.QueuedBy,
	); err != nil {
		return fmt.Errorf("insert queued_messages: %w", err)
	}
	if workflowEntry != nil {
		if err := persistTaskManagementFenceTx(ctx, tx, r.db, msg.ID, msg.TaskID, *workflowEntry); err != nil {
			return err
		}
	}
	if _, err := resumeAutoRunAfterStopTx(ctx, tx, r.db, identity, msg.SessionID, msg.ResumeStopID); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *sqliteRepository) validateAutoMergePolicyTx(
	ctx context.Context,
	tx *sqlx.Tx,
	identity *QueueSessionIdentity,
	policy *AdmissionPolicy,
) error {
	if identity == nil || policy == nil {
		return nil
	}
	var enabled sql.NullInt64
	var revision int64
	err := tx.QueryRowxContext(ctx, tx.Rebind(`
		SELECT auto_merge_override, auto_merge_revision
		FROM queue_session_state
		WHERE session_id = ? AND session_incarnation_id = ?
	`), identity.SessionID, identity.SessionIncarnationID).Scan(&enabled, &revision)
	if errors.Is(err, sql.ErrNoRows) {
		if policy.AutoMerge.Source == AutoMergeSourceGlobal {
			return nil
		}
		return ErrAutoMergePolicyChanged
	}
	if err != nil {
		return fmt.Errorf("validate queue Auto-merge policy: %w", err)
	}
	switch policy.AutoMerge.Source {
	case AutoMergeSourceGlobal:
		if enabled.Valid {
			return ErrAutoMergePolicyChanged
		}
	case AutoMergeSourceSession:
		if !enabled.Valid || enabled.Int64 != int64(boolToInt(policy.AutoMerge.Enabled)) || revision != policy.AutoMerge.Revision {
			return ErrAutoMergePolicyChanged
		}
	default:
		return ErrAutoMergePolicyChanged
	}
	return nil
}

func claimStagedMessageAttachmentTx(
	ctx context.Context,
	tx *sqlx.Tx,
	claim QueueAttachmentClaim,
	taskID, sessionID, attachmentID string,
	attachment models.TaskMessageAttachment,
	now time.Time,
) (int64, error) {
	if !attachment.ExpiresAt.IsZero() && !attachment.ExpiresAt.After(now) {
		return 0, models.ErrAttachmentClaimConflict
	}
	if attachment.SizeBytes < 0 || attachment.SizeBytes > models.MaxMessageAttachmentBytes {
		return 0, models.ErrAttachmentTooLarge
	}
	result, err := tx.ExecContext(ctx, tx.Rebind(`
		UPDATE task_message_attachments
		SET task_id = ?, session_id = ?, state = ?, updated_at = ?
		WHERE id = ? AND owner_id = ? AND workspace_id = ? AND state = ?
	`), taskID, sessionID, models.AttachmentStateClaimed, now, attachmentID,
		claim.OwnerID, claim.WorkspaceID, models.AttachmentStateStaged)
	if err != nil {
		return 0, fmt.Errorf("claim attachment for queued message: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil || affected != 1 {
		return 0, models.ErrAttachmentClaimConflict
	}
	return attachment.SizeBytes, nil
}

func validateClaimedMessageAttachment(
	attachment models.TaskMessageAttachment,
	taskID, sessionID string,
) error {
	if attachment.TaskID != taskID ||
		(attachment.SessionID != "" && attachment.SessionID != sessionID) {
		return models.ErrAttachmentClaimConflict
	}
	return nil
}

func claimMessageAttachmentTx(
	ctx context.Context,
	tx *sqlx.Tx,
	claim QueueAttachmentClaim,
	taskID, sessionID, attachmentID string,
	now time.Time,
) (int64, error) {
	var attachment models.TaskMessageAttachment
	if err := tx.GetContext(ctx, &attachment, tx.Rebind(`
		SELECT id, owner_id, workspace_id, task_id, session_id, state, size_bytes, expires_at
		FROM task_message_attachments WHERE id = ?
	`), attachmentID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, models.ErrAttachmentNotFound
		}
		return 0, fmt.Errorf("load attachment for queue claim: %w", err)
	}
	if attachment.OwnerID != claim.OwnerID || attachment.WorkspaceID != claim.WorkspaceID {
		return 0, models.ErrAttachmentClaimConflict
	}
	switch attachment.State {
	case models.AttachmentStateStaged:
		return claimStagedMessageAttachmentTx(
			ctx, tx, claim, taskID, sessionID, attachmentID, attachment, now,
		)
	case models.AttachmentStateClaimed:
		if err := validateClaimedMessageAttachment(attachment, taskID, sessionID); err != nil {
			return 0, err
		}
		if attachment.SizeBytes < 0 || attachment.SizeBytes > models.MaxMessageAttachmentBytes {
			return 0, models.ErrAttachmentTooLarge
		}
		return attachment.SizeBytes, nil
	default:
		return 0, models.ErrAttachmentClaimConflict
	}
}

func claimMessageAttachmentsTx(ctx context.Context, tx *sqlx.Tx, claim QueueAttachmentClaim, taskID, sessionID string) error {
	if len(claim.IDs) == 0 {
		return nil
	}
	if claim.OwnerID == "" || claim.WorkspaceID == "" || len(claim.IDs) > models.MaxMessageAttachmentCount {
		return models.ErrAttachmentClaimConflict
	}
	seen := make(map[string]struct{}, len(claim.IDs))
	var totalSize int64
	now := time.Now().UTC()
	for _, id := range claim.IDs {
		if id == "" {
			return models.ErrAttachmentClaimConflict
		}
		if _, duplicate := seen[id]; duplicate {
			return models.ErrAttachmentClaimConflict
		}
		seen[id] = struct{}{}
		size, err := claimMessageAttachmentTx(ctx, tx, claim, taskID, sessionID, id, now)
		if err != nil {
			return err
		}
		totalSize += size
		if totalSize > models.MaxMessageAttachmentBytes {
			return models.ErrAttachmentTotalTooLarge
		}
	}
	return nil
}

func claimOptionalMessageAttachmentsTx(
	ctx context.Context,
	tx *sqlx.Tx,
	identity *QueueSessionIdentity,
	claim *QueueAttachmentClaim,
	taskID, sessionID string,
) error {
	if claim == nil || len(claim.IDs) == 0 {
		return nil
	}
	if identity == nil {
		return ErrSessionIdentityMismatch
	}
	if taskID == "" {
		taskID = identity.TaskID
	}
	return claimMessageAttachmentsTx(ctx, tx, *claim, taskID, sessionID)
}

func (r *sqliteRepository) ensureQueueCapacityTx(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID string,
	maxPerSession int,
) error {
	if maxPerSession <= 0 {
		return nil
	}
	var count int
	if err := tx.GetContext(
		ctx,
		&count,
		r.db.Rebind(`SELECT COUNT(*) FROM queued_messages WHERE session_id = ?`),
		sessionID,
	); err != nil {
		return fmt.Errorf("count: %w", err)
	}
	if count >= maxPerSession {
		return ErrQueueFull
	}
	return nil
}

// RequeuePreservingFIFO re-enqueues an entry, preserving both FIFO order
// across the supersede→requeue cycle AND coalesce-replace semantics on
// the original retry. Used by Service.requeueMessage when a queued
// dispatch was superseded by a newer dispatch before it could be
// claimed — without this hook the requeue landed at MAX+1 (tail) and a
// busy session could starve the original message indefinitely.
//
// Decision under the session tx lock (delegated to helpers):
//   - existing entry with same (session_id, queued_by, coalesce_key)
//     → UPDATE in place (preserves position; coalesce semantics
//     expected by lifecycle / CI-feedback retries)
//   - empty queue                → INSERT at position 1
//   - non-empty queue, no match  → INSERT before the current head
//
// When MIN-1 is not positive, existing positions are shifted up before the
// insert. This keeps positions positive for TransferSession and future queue
// mutations while preserving the current order.
func (r *sqliteRepository) RequeuePreservingFIFO(ctx context.Context, msg *QueuedMessage) error {
	if err := r.ensureQueueDispatchRecoverySchema(ctx); err != nil {
		return err
	}
	return r.requeuePreservingFIFO(ctx, nil, msg)
}

func (r *sqliteRepository) RequeuePreservingFIFOForSession(
	ctx context.Context,
	identity QueueSessionIdentity,
	msg *QueuedMessage,
) error {
	if msg == nil || msg.SessionID != identity.SessionID || msg.TaskID != identity.TaskID {
		return ErrSessionIdentityMismatch
	}
	return r.requeuePreservingFIFO(ctx, &identity, msg)
}

func (r *sqliteRepository) requeuePreservingFIFO(
	ctx context.Context,
	identity *QueueSessionIdentity,
	msg *QueuedMessage,
) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin requeue-fifo tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.guardActiveTaskTx(ctx, tx, msg.TaskID); err != nil {
		return err
	}
	if err := r.lockSessionTx(ctx, tx, msg.SessionID); err != nil {
		return err
	}
	// Reserved deliveries keep their row and are owned by its reservation
	// token, not by an ordinary dispatch claim; the release below checks it.
	ordinaryDispatch := msg.reservationGenerationsCaptured && !msg.IsDurableLifecycle() &&
		!msg.IsReservedDelivery()
	if ordinaryDispatch {
		if err := r.validatePendingQueueDispatchTx(ctx, tx, msg); err != nil {
			return err
		}
	}
	if err := r.guardSessionTx(ctx, tx, msg.SessionID, msg.TaskID); err != nil {
		return err
	}
	if ordinaryDispatch {
		if err := r.deletePendingQueueDispatchTx(ctx, tx, msg); err != nil {
			return err
		}
	}
	if identity != nil {
		if err := r.validateSessionIdentityTx(ctx, tx, *identity); err != nil {
			return err
		}
	}
	if msg.IsReservedDelivery() {
		return r.releaseLifecycleReservationForRetryTx(ctx, tx, identity, msg)
	}

	// Coalesce-replace: only when caller supplied a coalesce key.
	// Matches the original RequeueMessage's branching (coalesceKey !=
	// "" takes the coalesce-replace path; empty coalesceKey takes the
	// tail-append path). A bare requeue with no coalesce key must NOT
	// collapse onto an unrelated same-sender entry.
	coalesceKey := metadataString(msg.Metadata, MetadataCoalesceKey)
	var existingID string
	if coalesceKey != "" {
		existing, _, findErr := r.findCoalesced(ctx, tx, msg.SessionID, msg.QueuedBy, coalesceKey)
		if findErr != nil {
			return findErr
		}
		if existing != nil {
			existingID = existing.ID
		}
	}
	if existingID != "" {
		return r.applyCoalesceReplaceTx(ctx, tx, msg, existingID)
	}
	return r.applyHeadInsertTx(ctx, tx, msg)
}
func (r *sqliteRepository) releaseLifecycleReservationForRetryTx(
	ctx context.Context,
	tx *sqlx.Tx,
	identity *QueueSessionIdentity,
	msg *QueuedMessage,
) error {
	var metadataJSON string
	if err := tx.GetContext(ctx, &metadataJSON, r.db.Rebind(`
		SELECT metadata_json FROM queued_messages WHERE id = ? AND session_id = ?
	`), msg.ID, msg.SessionID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrEntryNotFound
		}
		return fmt.Errorf("read lifecycle reservation for retry: %w", err)
	}
	metadata := make(map[string]interface{})
	if metadataJSON != "" && metadataJSON != "{}" {
		if err := json.Unmarshal([]byte(metadataJSON), &metadata); err != nil {
			return fmt.Errorf("unmarshal lifecycle reservation for retry: %w", err)
		}
	}
	reserved, _ := metadata[MetadataLifecycleReserved].(bool)
	attempted, _ := metadata[MetadataDeliveryAttempted].(bool)
	if !reserved || attempted {
		return ErrEntryNotFound
	}
	if identity != nil &&
		lifecycleReservationIncarnation(metadata) != identity.SessionIncarnationID {
		return ErrEntryNotFound
	}
	if !msg.reservationMatches(metadata) {
		return ErrEntryNotFound
	}
	for key, value := range msg.Metadata {
		metadata[key] = value
	}

	successor, err := r.findPendingCoalescedSuccessor(
		ctx,
		tx,
		msg.SessionID,
		msg.QueuedBy,
		metadata,
	)
	if err != nil {
		return err
	}
	if err := r.releaseReservedQueueRowTx(
		ctx,
		tx,
		msg.SessionID,
		msg.ID,
		metadataJSON,
		metadata,
		successor != nil,
	); err != nil {
		return fmt.Errorf("release lifecycle reservation for retry: %w", err)
	}
	return tx.Commit()
}

func (r *sqliteRepository) releaseReservedQueueRowTx(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID, entryID, metadataJSON string,
	metadata map[string]interface{},
	discard bool,
) error {
	var (
		result sql.Result
		err    error
	)
	if discard {
		result, err = tx.ExecContext(ctx, r.db.Rebind(`
			DELETE FROM queued_messages
			WHERE id = ? AND session_id = ? AND metadata_json = ?
		`), entryID, sessionID, metadataJSON)
	} else {
		releasedJSON, marshalErr := marshalMetadata(clearReservedMetadata(metadata))
		if marshalErr != nil {
			return marshalErr
		}
		result, err = tx.ExecContext(ctx, r.db.Rebind(`
			UPDATE queued_messages SET metadata_json = ?
			WHERE id = ? AND session_id = ? AND metadata_json = ?
		`), releasedJSON, entryID, sessionID, metadataJSON)
	}
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrEntryNotFound
	}
	return nil
}

// applyCoalesceReplaceTx UPDATEs the existing entry in place,
// preserving its position and ID. The retry stays at the most head-of-
// queue position for this coalesce key — supersede→requeue of the same
// content keeps FIFO at the same slot. Caller owns the tx.
func (r *sqliteRepository) applyCoalesceReplaceTx(ctx context.Context, tx *sqlx.Tx, msg *QueuedMessage, existingID string) error {
	if err := r.deleteEditLeaseForEntryTx(ctx, tx, msg.SessionID, existingID); err != nil {
		return err
	}
	attachmentsJSON, err := marshalAttachments(msg.Attachments)
	if err != nil {
		return err
	}
	metadataJSON, err := marshalMetadata(msg.Metadata)
	if err != nil {
		return err
	}
	if msg.QueuedAt.IsZero() {
		msg.QueuedAt = time.Now().UTC()
	}
	res, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE queued_messages
		SET task_id = ?, content = ?, model = ?, plan_mode = ?, attachments_json = ?, metadata_json = ?, queued_at = ?
		WHERE id = ?
	`),
		msg.TaskID, msg.Content, msg.Model, boolToInt(msg.PlanMode),
		attachmentsJSON, metadataJSON, msg.QueuedAt, existingID,
	)
	if err != nil {
		return fmt.Errorf("update coalesced entry: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if rows == 0 {
		return fmt.Errorf("coalesce hit vanished: %s", existingID)
	}
	// Re-read the canonical position so the caller can log it.
	var existingPosition int64
	if err := tx.GetContext(ctx, &existingPosition,
		r.db.Rebind(`SELECT position FROM queued_messages WHERE id = ?`), existingID,
	); err != nil {
		return fmt.Errorf("re-read coalesced position: %w", err)
	}
	msg.ID = existingID
	msg.Position = existingPosition
	return tx.Commit()
}

// applyHeadInsertTx inserts the entry before the current head (or at position
// 1 for an empty queue). Caller owns the tx.
func (r *sqliteRepository) applyHeadInsertTx(ctx context.Context, tx *sqlx.Tx, msg *QueuedMessage) error {
	var minPos sql.NullInt64
	if err := tx.GetContext(ctx, &minPos,
		r.db.Rebind(`SELECT MIN(position) FROM queued_messages WHERE session_id = ?`),
		msg.SessionID,
	); err != nil {
		return fmt.Errorf("min position: %w", err)
	}
	if minPos.Valid {
		msg.Position = minPos.Int64 - 1
		if msg.Position <= 0 {
			shift := 1 - msg.Position
			if _, err := tx.ExecContext(ctx, r.db.Rebind(`
				UPDATE queued_messages
				SET position = position + ?
				WHERE session_id = ?
			`), shift, msg.SessionID); err != nil {
				return fmt.Errorf("shift queued positions for requeue-fifo: %w", err)
			}
			msg.Position = 1
		}
	} else {
		msg.Position = 1
	}
	var maxPosition sql.NullInt64
	if err := tx.GetContext(ctx, &maxPosition, r.db.Rebind(`SELECT MAX(position) FROM queued_messages WHERE session_id = ?`), msg.SessionID); err != nil {
		return fmt.Errorf("max position after requeue shift: %w", err)
	}
	if maxPosition.Valid {
		if err := r.bumpQueuePositionTx(ctx, tx, msg.SessionID, maxPosition.Int64); err != nil {
			return err
		}
	} else if err := r.bumpQueuePositionTx(ctx, tx, msg.SessionID, msg.Position); err != nil {
		return err
	}
	if msg.ID == "" {
		msg.ID = uuid.New().String()
	}
	if msg.QueuedAt.IsZero() {
		msg.QueuedAt = time.Now().UTC()
	}

	attachmentsJSON, err := marshalAttachments(msg.Attachments)
	if err != nil {
		return err
	}
	metadataJSON, err := marshalMetadata(msg.Metadata)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO queued_messages
			(id, session_id, task_id, position, content, model, plan_mode, attachments_json, metadata_json, queued_at, queued_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`),
		msg.ID, msg.SessionID, msg.TaskID, msg.Position, msg.Content, msg.Model,
		boolToInt(msg.PlanMode), attachmentsJSON, metadataJSON, msg.QueuedAt, msg.QueuedBy,
	); err != nil {
		return fmt.Errorf("insert queued_messages (requeue-fifo): %w", err)
	}
	return tx.Commit()
}

// Restore reinserts a previously dequeued entry at its original FIFO position.
func (r *sqliteRepository) Restore(ctx context.Context, msg *QueuedMessage, maxPerSession int) error {
	if err := r.ensureQueueDispatchRecoverySchema(ctx); err != nil {
		return err
	}
	if err := r.ensureEditLeaseSchema(ctx); err != nil {
		return err
	}
	return r.restore(ctx, nil, msg, maxPerSession)
}

func (r *sqliteRepository) RestoreForSession(
	ctx context.Context,
	identity QueueSessionIdentity,
	msg *QueuedMessage,
	maxPerSession int,
) error {
	if msg == nil || msg.SessionID != identity.SessionID || msg.TaskID != identity.TaskID {
		return ErrSessionIdentityMismatch
	}
	return r.restore(ctx, &identity, msg, maxPerSession)
}

func (r *sqliteRepository) restore(
	ctx context.Context,
	identity *QueueSessionIdentity,
	msg *QueuedMessage,
	maxPerSession int,
) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin restore tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.guardActiveTaskTx(ctx, tx, msg.TaskID); err != nil {
		return err
	}
	if err := r.lockSessionTx(ctx, tx, msg.SessionID); err != nil {
		return err
	}
	if msg.reservationGenerationsCaptured && !msg.IsDurableLifecycle() {
		if err := r.validatePendingQueueDispatchTx(ctx, tx, msg); err != nil {
			return err
		}
	}
	if err := r.guardSessionTx(ctx, tx, msg.SessionID, msg.TaskID); err != nil {
		return err
	}
	if err := r.deleteEditLeaseForEntryTx(ctx, tx, msg.SessionID, msg.ID); err != nil {
		return err
	}
	if msg.reservationGenerationsCaptured && !msg.IsDurableLifecycle() {
		if err := r.deletePendingQueueDispatchTx(ctx, tx, msg); err != nil {
			return err
		}
	}
	if identity != nil {
		if err := r.validateSessionIdentityTx(ctx, tx, *identity); err != nil {
			return err
		}
	}

	if maxPerSession > 0 {
		var count int
		if err := tx.GetContext(ctx, &count, r.db.Rebind(`SELECT COUNT(*) FROM queued_messages WHERE session_id = ?`), msg.SessionID); err != nil {
			return fmt.Errorf("count: %w", err)
		}
		if count >= maxPerSession {
			return ErrQueueFull
		}
	}
	if err := r.bumpQueuePositionTx(ctx, tx, msg.SessionID, msg.Position); err != nil {
		return err
	}
	if msg.ID == "" {
		msg.ID = uuid.New().String()
	}
	if msg.QueuedAt.IsZero() {
		msg.QueuedAt = time.Now().UTC()
	}
	attachmentsJSON, err := marshalAttachments(msg.Attachments)
	if err != nil {
		return err
	}
	metadataJSON, err := marshalMetadata(msg.Metadata)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO queued_messages
			(id, session_id, task_id, position, content, model, plan_mode, attachments_json, metadata_json, queued_at, queued_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), msg.ID, msg.SessionID, msg.TaskID, msg.Position, msg.Content, msg.Model,
		boolToInt(msg.PlanMode), attachmentsJSON, metadataJSON, msg.QueuedAt, msg.QueuedBy,
	); err != nil {
		return fmt.Errorf("restore queued_messages: %w", err)
	}
	return tx.Commit()
}

func (r *sqliteRepository) appendMatchingTailTx(
	ctx context.Context,
	tx *sqlx.Tx,
	tail *QueuedMessage,
	queuedBy, content string,
	metadata map[string]interface{},
) (bool, error) {
	if tail == nil || tail.QueuedBy != queuedBy {
		return false, nil
	}
	newContent := tail.Content + "\n\n---\n\n" + content
	newMetadata := retainDirectUserInput(tail.Metadata, directUserInput(metadata))
	metadataJSON, err := marshalMetadata(newMetadata)
	if err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(
		ctx,
		r.db.Rebind(`UPDATE queued_messages SET content = ?, metadata_json = ? WHERE id = ?`),
		newContent,
		metadataJSON,
		tail.ID,
	); err != nil {
		return false, fmt.Errorf("append update: %w", err)
	}
	tail.Content = newContent
	tail.Metadata = newMetadata
	return true, nil
}

// AppendOrInsertTail concatenates onto the tail entry when its owner matches, otherwise inserts a new entry.
func (r *sqliteRepository) AppendOrInsertTail(ctx context.Context, sessionID, taskID, content, model, queuedBy string, planMode bool, attachments []MessageAttachment, metadata map[string]interface{}, maxPerSession int) (*QueuedMessage, bool, error) {
	if err := r.ensureEditLeaseSchema(ctx); err != nil {
		return nil, false, err
	}
	return r.appendOrInsertTail(ctx, nil, sessionID, taskID, content, model, queuedBy, planMode, attachments, metadata, maxPerSession)
}

func (r *sqliteRepository) AppendOrInsertTailForSession(ctx context.Context, identity QueueSessionIdentity, content, model, queuedBy string, planMode bool, attachments []MessageAttachment, metadata map[string]interface{}, maxPerSession int) (*QueuedMessage, bool, error) {
	return r.appendOrInsertTail(ctx, &identity, identity.SessionID, identity.TaskID, content, model, queuedBy, planMode, attachments, metadata, maxPerSession)
}

func (r *sqliteRepository) appendOrInsertTail(ctx context.Context, identity *QueueSessionIdentity, sessionID, taskID, content, model, queuedBy string, planMode bool, attachments []MessageAttachment, metadata map[string]interface{}, maxPerSession int) (*QueuedMessage, bool, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, false, fmt.Errorf("begin append tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.guardActiveTaskTx(ctx, tx, taskID); err != nil {
		return nil, false, err
	}
	if err := r.lockSessionTx(ctx, tx, sessionID); err != nil {
		return nil, false, err
	}
	if err := r.guardSessionTx(ctx, tx, sessionID, taskID); err != nil {
		return nil, false, err
	}
	if err := r.validateOptionalSessionIdentityTx(ctx, tx, identity); err != nil {
		return nil, false, err
	}

	tail, err := r.scanTail(ctx, tx, sessionID)
	if err != nil {
		return nil, false, err
	}
	if tail != nil && tail.QueuedBy == queuedBy {
		blocked, err := r.editLeaseBlocksEntryTx(ctx, tx, sessionID, tail.ID)
		if err != nil {
			return nil, false, err
		}
		if blocked {
			return nil, false, ErrEditConflict
		}
	}
	appended, err := r.appendMatchingTailTx(ctx, tx, tail, queuedBy, content, metadata)
	if err != nil {
		return nil, false, err
	}
	if appended {
		if _, err := resumeAutoRunAfterStopTx(ctx, tx, r.db, identity, sessionID, ResumeStopIDFromContext(ctx)); err != nil {
			return nil, false, err
		}
		if err := tx.Commit(); err != nil {
			return nil, false, err
		}
		return tail, true, nil
	}

	// No matching tail — insert a fresh entry while still inside the same tx.
	if err := r.ensureQueueCapacityTx(ctx, tx, sessionID, maxPerSession); err != nil {
		return nil, false, err
	}
	position, err := r.nextQueuePositionTx(ctx, tx, sessionID)
	if err != nil {
		return nil, false, err
	}

	msg := &QueuedMessage{
		ID:          uuid.New().String(),
		SessionID:   sessionID,
		TaskID:      taskID,
		Position:    position,
		Content:     content,
		Model:       model,
		PlanMode:    planMode,
		Attachments: attachments,
		Metadata:    metadata,
		QueuedAt:    time.Now().UTC(),
		QueuedBy:    queuedBy,
	}
	attachmentsJSON, err := marshalAttachments(attachments)
	if err != nil {
		return nil, false, err
	}
	metadataJSON, err := marshalMetadata(metadata)
	if err != nil {
		return nil, false, err
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO queued_messages
			(id, session_id, task_id, position, content, model, plan_mode, attachments_json, metadata_json, queued_at, queued_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`),
		msg.ID, msg.SessionID, msg.TaskID, msg.Position, msg.Content, msg.Model,
		boolToInt(msg.PlanMode), attachmentsJSON, metadataJSON, msg.QueuedAt, msg.QueuedBy,
	); err != nil {
		return nil, false, fmt.Errorf("insert queued_messages: %w", err)
	}
	if _, err := resumeAutoRunAfterStopTx(ctx, tx, r.db, identity, sessionID, ResumeStopIDFromContext(ctx)); err != nil {
		return nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return msg, false, nil
}

// InsertOrReplaceByCoalesceKey replaces an entry with the same session/queued_by/coalesce key, or inserts when allowInsert is set.
func (r *sqliteRepository) InsertOrReplaceByCoalesceKey(ctx context.Context, msg *QueuedMessage, coalesceKey string, maxPerSession int, allowInsert bool) (*QueuedMessage, bool, error) {
	if err := r.ensureEditLeaseSchema(ctx); err != nil {
		return nil, false, err
	}
	return r.insertOrReplaceByCoalesceKey(ctx, nil, msg, coalesceKey, maxPerSession, allowInsert)
}

func (r *sqliteRepository) InsertOrReplaceByCoalesceKeyForSession(
	ctx context.Context,
	identity QueueSessionIdentity,
	msg *QueuedMessage,
	coalesceKey string,
	maxPerSession int,
	allowInsert bool,
) (*QueuedMessage, bool, error) {
	if msg == nil || msg.SessionID != identity.SessionID || msg.TaskID != identity.TaskID {
		return nil, false, ErrSessionIdentityMismatch
	}
	return r.insertOrReplaceByCoalesceKey(ctx, &identity, msg, coalesceKey, maxPerSession, allowInsert)
}

func (r *sqliteRepository) insertOrReplaceByCoalesceKey(
	ctx context.Context,
	identity *QueueSessionIdentity,
	msg *QueuedMessage,
	coalesceKey string,
	maxPerSession int,
	allowInsert bool,
) (*QueuedMessage, bool, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, false, fmt.Errorf("begin coalesce tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.guardActiveTaskTx(ctx, tx, msg.TaskID); err != nil {
		return nil, false, err
	}
	if err := r.lockSessionTx(ctx, tx, msg.SessionID); err != nil {
		return nil, false, err
	}
	if err := r.guardSessionTx(ctx, tx, msg.SessionID, msg.TaskID); err != nil {
		return nil, false, err
	}
	if err := r.validateOptionalSessionIdentityTx(ctx, tx, identity); err != nil {
		return nil, false, err
	}

	existing, reservedMatch, err := r.findCoalesced(ctx, tx, msg.SessionID, msg.QueuedBy, coalesceKey)
	if err != nil {
		return nil, false, err
	}
	if existing != nil {
		if err := r.deleteEditLeaseForEntryTx(ctx, tx, msg.SessionID, existing.ID); err != nil {
			return nil, false, err
		}
		updated, err := r.replaceCoalesced(ctx, tx, existing, msg)
		if err != nil {
			return nil, false, err
		}
		if err := tx.Commit(); err != nil {
			return nil, false, err
		}
		return updated, true, nil
	}
	if !allowInsert {
		return nil, false, ErrEntryNotFound
	}
	maxPerSession = coalescedInsertCapacity(maxPerSession, reservedMatch)
	if err := r.insertCoalesced(ctx, tx, msg, maxPerSession); err != nil {
		return nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return msg, false, nil
}

func coalescedInsertCapacity(maxPerSession int, reservedMatch bool) int {
	if reservedMatch {
		return 0
	}
	return maxPerSession
}

// InsertOrReplaceLifecycleByCoalesceKey serializes lifecycle acceptance with
// task archival. The no-op UPDATE takes SQLite's writer lock only when the
// referenced task is still active; archive either commits first (this returns
// ErrTaskInactive) or queues first (the archive then follows normal
// cancellation semantics).
func (r *sqliteRepository) InsertOrReplaceLifecycleByCoalesceKey(ctx context.Context, msg *QueuedMessage, coalesceKey string, maxPerSession int, allowInsert bool) (*QueuedMessage, bool, error) {
	return r.insertOrReplaceLifecycleByCoalesceKey(ctx, nil, msg, coalesceKey, maxPerSession, allowInsert)
}

func (r *sqliteRepository) InsertOrReplaceLifecycleByCoalesceKeyForSession(
	ctx context.Context,
	identity QueueSessionIdentity,
	msg *QueuedMessage,
	coalesceKey string,
	maxPerSession int,
	allowInsert bool,
) (*QueuedMessage, bool, error) {
	if msg == nil || msg.SessionID != identity.SessionID || msg.TaskID != identity.TaskID {
		return nil, false, ErrSessionIdentityMismatch
	}
	return r.insertOrReplaceLifecycleByCoalesceKey(ctx, &identity, msg, coalesceKey, maxPerSession, allowInsert)
}

func (r *sqliteRepository) insertOrReplaceLifecycleByCoalesceKey(
	ctx context.Context,
	identity *QueueSessionIdentity,
	msg *QueuedMessage,
	coalesceKey string,
	maxPerSession int,
	allowInsert bool,
) (*QueuedMessage, bool, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, false, fmt.Errorf("begin lifecycle coalesce tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Global lock order: task row first, then per-session queue locks.
	// ArchiveTaskIfActive locks the task row and then (via
	// PurgeTaskInTransaction) the affected session locks; taking the session
	// lock here before the task guard would invert that order and deadlock
	// the two on Postgres (each waiting on the other's held lock).
	guard, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE tasks SET updated_at = updated_at
		WHERE id = ? AND archived_at IS NULL
	`), msg.TaskID)
	if err != nil {
		return nil, false, fmt.Errorf("guard active lifecycle task: %w", err)
	}
	rows, err := guard.RowsAffected()
	if err != nil {
		return nil, false, fmt.Errorf("active lifecycle task rows affected: %w", err)
	}
	if rows == 0 {
		return nil, false, ErrTaskInactive
	}
	if err := r.lockSessionTx(ctx, tx, msg.SessionID); err != nil {
		return nil, false, err
	}
	if err := r.guardSessionTx(ctx, tx, msg.SessionID, msg.TaskID); err != nil {
		return nil, false, err
	}
	if err := r.validateOptionalSessionIdentityTx(ctx, tx, identity); err != nil {
		return nil, false, err
	}
	if err := r.validateLifecycleGenerationTx(ctx, tx, msg); err != nil {
		return nil, false, err
	}

	existing, reservedMatch, err := r.findCoalesced(ctx, tx, msg.SessionID, msg.QueuedBy, coalesceKey)
	if err != nil {
		return nil, false, err
	}
	if existing != nil {
		updated, err := r.replaceCoalesced(ctx, tx, existing, msg)
		if err != nil {
			return nil, false, err
		}
		if err := tx.Commit(); err != nil {
			return nil, false, err
		}
		return updated, true, nil
	}
	if !allowInsert {
		return nil, false, ErrEntryNotFound
	}
	maxPerSession = coalescedInsertCapacity(maxPerSession, reservedMatch)
	if err := r.insertCoalesced(ctx, tx, msg, maxPerSession); err != nil {
		return nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return msg, false, nil
}

func (r *sqliteRepository) validateLifecycleGenerationTx(
	ctx context.Context,
	tx *sqlx.Tx,
	msg *QueuedMessage,
) error {
	expected, ok := lifecycleGenerationFromMetadata(msg.Metadata)
	if !ok {
		return ErrLifecycleCancelled
	}
	generation, err := lifecycleGenerationInTx(ctx, tx, r.db, msg.TaskID)
	if err != nil {
		return err
	}
	if expected != generation {
		return ErrLifecycleCancelled
	}
	return nil
}

// LifecycleGeneration returns the current archive/delete generation for a task.
func (r *sqliteRepository) LifecycleGeneration(ctx context.Context, taskID string) (int64, error) {
	var generation int64
	err := r.ro.GetContext(ctx, &generation, r.ro.Rebind(`
		SELECT generation FROM lifecycle_queue_generations WHERE task_id = ?
	`), taskID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("get lifecycle queue generation: %w", err)
	}
	return generation, nil
}

func getLifecycleGenerationTx(ctx context.Context, tx *sqlx.Tx, db *sqlx.DB, taskID string) (int64, error) {
	var generation int64
	err := tx.GetContext(ctx, &generation, db.Rebind(`
		SELECT generation FROM lifecycle_queue_generations WHERE task_id = ?
	`), taskID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("get lifecycle queue generation in transaction: %w", err)
	}
	return generation, nil
}

// SessionGeneration returns the current destructive-mutation generation for a
// session.
func (r *sqliteRepository) SessionGeneration(ctx context.Context, sessionID string) (int64, error) {
	unlock := r.withSessionLock(sessionID)
	defer unlock()

	var generation int64
	err := r.ro.GetContext(ctx, &generation, r.ro.Rebind(`
		SELECT send_now_generation FROM queue_session_state WHERE session_id = ?
	`), sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("get send-now session generation: %w", err)
	}
	return generation, nil
}

// PurgeTask removes all task rows and advances its generation.
func (r *sqliteRepository) PurgeTask(ctx context.Context, taskID string) (int, error) {
	sessionIDs := r.discoverTaskSessionIDs(ctx, taskID)
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin lifecycle queue purge: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	removed, err := PurgeTaskInTransaction(ctx, tx, r.db, taskID, nil)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	for _, sessionID := range sessionIDs {
		r.evictStatusGeneration(sessionID)
	}
	return removed, nil
}

// discoverTaskSessionIDs lists every session that may hold queue state for a
// task. It runs on the reader pool and is best-effort: a table that is absent
// in an isolated fixture just contributes no IDs.
func (r *sqliteRepository) discoverTaskSessionIDs(ctx context.Context, taskID string) []string {
	if taskID == "" {
		return nil
	}
	reader := r.ro
	if reader == nil {
		reader = r.db
	}
	seen := make(map[string]struct{})
	collect := func(query string) {
		rows, err := reader.QueryxContext(ctx, reader.Rebind(query), taskID)
		if err != nil {
			return
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var sessionID string
			if err := rows.Scan(&sessionID); err != nil {
				return
			}
			seen[sessionID] = struct{}{}
		}
	}
	if r.taskSessionsTablePresent && r.taskSessionsTaskIDPresent {
		collect(`SELECT id FROM task_sessions WHERE task_id = ?`)
	}
	if r.queuedMessagesTaskIDPresent {
		collect(`SELECT DISTINCT session_id FROM queued_messages WHERE task_id = ?`)
	}
	collect(`SELECT DISTINCT session_id FROM pending_moves WHERE task_id = ?`)
	ids := make([]string, 0, len(seen))
	for sessionID := range seen {
		ids = append(ids, sessionID)
	}
	sort.Strings(ids)
	return ids
}

// lifecycleGenerationInTx reads the lifecycle generation inside an existing transaction.
func lifecycleGenerationInTx(ctx context.Context, tx *sqlx.Tx, db *sqlx.DB, taskID string) (int64, error) {
	var generation int64
	err := tx.GetContext(ctx, &generation, db.Rebind(`
		SELECT generation FROM lifecycle_queue_generations WHERE task_id = ?
	`), taskID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("get lifecycle queue generation: %w", err)
	}
	return generation, nil
}

// purgeQueueRowSessions lists the distinct sessions holding queued rows for
// the task, checking rows.Err() after iteration.
func purgeQueueRowSessions(ctx context.Context, tx *sqlx.Tx, db *sqlx.DB, taskID string) ([]string, error) {
	rows, err := tx.QueryxContext(ctx, db.Rebind(`
		SELECT DISTINCT session_id FROM queued_messages WHERE task_id = ?
	`), taskID)
	if err != nil {
		return nil, fmt.Errorf("list purge sessions: %w", err)
	}
	var sessions []string
	for rows.Next() {
		var sessionID string
		if err := rows.Scan(&sessionID); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("scan purge session: %w", err)
		}
		sessions = append(sessions, sessionID)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, fmt.Errorf("iterate purge sessions: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close purge sessions: %w", err)
	}
	return sessions, nil
}

func ensureTaskPurgeRecoverySchemas(ctx context.Context, tx *sqlx.Tx) error {
	if _, err := tx.ExecContext(ctx, queueAdmissionReceiptSchema); err != nil {
		return fmt.Errorf("ensure queue admission receipt schema: %w", err)
	}
	if _, err := tx.ExecContext(ctx, queueDispatchRecoverySchema); err != nil {
		return fmt.Errorf("ensure task purge dispatch recovery schema: %w", err)
	}
	if _, err := tx.ExecContext(ctx, sendNowClaimRecoverySchema); err != nil {
		return fmt.Errorf("ensure task purge Send Now recovery schema: %w", err)
	}
	if _, err := tx.ExecContext(ctx, attachmentCleanupSchema); err != nil {
		return fmt.Errorf("ensure task purge attachment cleanup schema: %w", err)
	}
	if _, err := tx.ExecContext(ctx, sessionTransferCompensationSchema); err != nil {
		return fmt.Errorf("ensure task purge transfer compensation schema: %w", err)
	}
	if _, err := tx.ExecContext(ctx, editLeaseSchema); err != nil {
		return fmt.Errorf("ensure task purge edit lease schema: %w", err)
	}
	return nil
}

// Attachment cleanup obligations intentionally survive task purge. Archive
// preserves task attachment storage, while already-obsolete queue claims still
// need the retry worker to release them; deletion removes attachment bytes
// through the task attachment service after the database mutation.
func deleteTaskRecoveryRowsTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	dispatchEntryIDs []string,
) error {
	for _, entryID := range dispatchEntryIDs {
		if _, err := tx.ExecContext(ctx, db.Rebind(`
			DELETE FROM queue_dispatch_claims WHERE entry_id = ?
		`), entryID); err != nil {
			return fmt.Errorf("purge task dispatch claim: %w", err)
		}
	}
	return nil
}

// PurgeTaskInTransaction lets the task repository make archive/delete and
// durable queue invalidation one SQLite transaction. It is backend-internal:
// user queue handlers must keep using ownership-checked deletion methods.
//
// taskSessions is the task's authoritative session set, discovered by the
// caller from its own task_sessions schema. The queue repository never reaches
// across schemas because a failed cross-schema query would abort the caller's
// transaction on PostgreSQL. Standalone purges discover sessions from visible
// queue rows and durable recovery records.
// caller from its own task_sessions schema — the queue repository never
// reaches across schemas, and a failed cross-schema query would abort the
// caller's transaction on PostgreSQL. The standalone PurgeTask passes nil and
// locks only the sessions that currently hold queue rows.
// DeleteSessionInTransaction removes queue state only when the authoritative
// task-session row still matches identity. The caller must lock the task row first.
func DeleteSessionInTransaction(ctx context.Context, tx *sqlx.Tx, db *sqlx.DB, identity QueueSessionIdentity) error {
	if identity.TaskID == "" || identity.SessionID == "" || identity.SessionIncarnationID == "" {
		return ErrSessionIdentityMismatch
	}
	available, err := sessionQueueSchemaAvailable(ctx, tx)
	if err != nil {
		return err
	}
	if !available {
		return nil
	}
	if err := lockSessionTxIn(ctx, tx, db, identity.SessionID); err != nil {
		return err
	}
	var incarnationID string
	query := `SELECT queue_incarnation_id FROM task_sessions WHERE id = ? AND task_id = ?`
	if db.DriverName() == "pgx" {
		query += postgresForUpdateSuffix
	}
	err = tx.GetContext(ctx, &incarnationID, db.Rebind(query), identity.SessionID, identity.TaskID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrSessionIdentityMismatch
	}
	if err != nil {
		return fmt.Errorf("validate deleted queue session identity: %w", err)
	}
	if incarnationID != identity.SessionIncarnationID {
		return ErrSessionIdentityMismatch
	}
	if _, err := PurgeSessionInTransaction(ctx, tx, db, identity.SessionID); err != nil {
		return fmt.Errorf("delete queue session state: %w", err)
	}
	return nil
}

func PurgeTaskInTransaction(ctx context.Context, tx *sqlx.Tx, db *sqlx.DB, taskID string, taskSessions []string) (int, error) {
	// Task lifecycle operations can run before the optional queue repository has
	// been initialized. PostgreSQL aborts a transaction on a missing-table
	// statement, so inspect every queue table before issuing any queue query.
	for _, table := range []string{
		"queued_messages",
		"lifecycle_queue_generations",
		"queue_session_locks",
	} {
		present, err := internaldb.TableExists(tx, table)
		if err != nil {
			return 0, fmt.Errorf("check %s table: %w", table, err)
		}
		if !present {
			return 0, nil
		}
	}

	if err := ensureTaskPurgeRecoverySchemas(ctx, tx); err != nil {
		return 0, err
	}
	// Serialize with per-session tail operations: a purge that races a fold
	// or insert could otherwise delete a row an admission just accepted, or
	// admit into a queue being purged. Lock the AUTHORITATIVE session set —
	// the union of sessions currently holding queue rows and the task's
	// sessions (taskSessions, discovered by the caller from its own
	// task_sessions schema): a session that is empty at discovery time could
	// otherwise admit a task row during the purge and have it survive the
	// DELETE snapshot. Locks are taken in sorted order — the same ordering
	// every multi-session lock uses — so concurrent purges and queue
	// mutations cannot deadlock.
	rowSessions, err := purgeQueueRowSessions(ctx, tx, db, taskID)
	if err != nil {
		return 0, err
	}
	dispatchEntryIDs, dispatchSessions, err := pendingQueueDispatchesForTaskTx(ctx, tx, taskID)
	if err != nil {
		return 0, err
	}
	sendNowSessions, err := pendingSendNowSessionsForTaskTx(ctx, tx, taskID)
	if err != nil {
		return 0, err
	}
	rowSessions = append(rowSessions, sendNowSessions...)
	rowSessions = append(rowSessions, dispatchSessions...)
	seen := make(map[string]struct{}, len(rowSessions)+len(taskSessions))
	for _, sessionID := range rowSessions {
		seen[sessionID] = struct{}{}
	}
	for _, sessionID := range taskSessions {
		seen[sessionID] = struct{}{}
	}
	ordered := make([]string, 0, len(seen))
	for sessionID := range seen {
		ordered = append(ordered, sessionID)
	}
	sort.Strings(ordered)
	for _, sessionID := range ordered {
		if err := lockSessionTxIn(ctx, tx, db, sessionID); err != nil {
			return 0, err
		}
	}
	for _, sessionID := range ordered {
		if err := guardSessionTransferTx(ctx, tx, db, sessionID); err != nil {
			return 0, err
		}
	}
	if err := deleteEditLeasesForSessionIDsTx(ctx, tx, db, ordered); err != nil {
		return 0, err
	}
	result, err := tx.ExecContext(ctx, db.Rebind(`DELETE FROM queued_messages WHERE task_id = ?`), taskID)
	if err != nil {
		return 0, fmt.Errorf("purge queued task entries: %w", err)
	}
	removed, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("purge queued task entries rows affected: %w", err)
	}
	if _, err := tx.ExecContext(ctx, db.Rebind(`
		DELETE FROM queue_admission_receipts WHERE task_id = ?
	`), taskID); err != nil {
		return 0, fmt.Errorf("purge task queue admission receipts: %w", err)
	}
	if _, err := tx.ExecContext(ctx, db.Rebind(`DELETE FROM pending_moves WHERE task_id = ?`), taskID); err != nil {
		return 0, fmt.Errorf("purge pending task moves: %w", err)
	}
	if err := deleteTaskRecoveryRowsTx(ctx, tx, db, dispatchEntryIDs); err != nil {
		return 0, err
	}
	for _, sessionID := range ordered {
		if _, err := tx.ExecContext(ctx, db.Rebind(`
			DELETE FROM queue_send_now_claims WHERE session_id = ?
		`), sessionID); err != nil {
			return 0, fmt.Errorf("purge task Send Now claim: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, db.Rebind(`
		INSERT INTO lifecycle_queue_generations (task_id, generation) VALUES (?, 1)
		ON CONFLICT(task_id) DO UPDATE SET generation = lifecycle_queue_generations.generation + 1
	`), taskID); err != nil {
		return 0, fmt.Errorf("advance lifecycle queue generation: %w", err)
	}
	return int(removed), nil
}

// PurgeSessionInTransaction removes all durable queue state for a deleted
// session while the owning task repository transaction is still open. The
// caller must hold the session lock and must commit the surrounding
// transaction after this function returns successfully.
func PurgeSessionInTransaction(ctx context.Context, tx *sqlx.Tx, db *sqlx.DB, sessionID string) (int, error) {
	available, err := sessionQueueSchemaAvailable(ctx, tx)
	if err != nil {
		return 0, err
	}
	if !available {
		return 0, nil
	}

	if err := ensureTaskPurgeRecoverySchemas(ctx, tx); err != nil {
		return 0, err
	}
	if err := lockSessionTxIn(ctx, tx, db, sessionID); err != nil {
		return 0, err
	}
	if err := guardSessionTransferTx(ctx, tx, db, sessionID); err != nil {
		return 0, err
	}
	if err := deleteEditLeasesForSessionIDsTx(ctx, tx, db, []string{sessionID}); err != nil {
		return 0, err
	}

	result, err := tx.ExecContext(ctx, db.Rebind(`
		DELETE FROM queued_messages WHERE session_id = ?
	`), sessionID)
	if err != nil {
		return 0, fmt.Errorf("purge queued session entries: %w", err)
	}
	removed, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("purge queued session entries rows affected: %w", err)
	}
	if _, err := tx.ExecContext(ctx, db.Rebind(`
		DELETE FROM queue_admission_receipts WHERE session_id = ?
	`), sessionID); err != nil {
		return 0, fmt.Errorf("purge session queue admission receipts: %w", err)
	}
	if _, err := tx.ExecContext(ctx, db.Rebind(`
		DELETE FROM pending_moves WHERE session_id = ?
	`), sessionID); err != nil {
		return 0, fmt.Errorf("purge session pending move: %w", err)
	}
	if _, err := tx.ExecContext(ctx, db.Rebind(`
		INSERT INTO queue_session_state (session_id, auto_run, send_now_generation)
		VALUES (?, 1, 1)
		ON CONFLICT(session_id) DO UPDATE SET
			auto_run = 1,
			send_now_generation = queue_session_state.send_now_generation + 1
	`), sessionID); err != nil {
		return 0, fmt.Errorf("advance deleted session queue generation: %w", err)
	}
	if _, err := tx.ExecContext(ctx, db.Rebind(`
		DELETE FROM queue_send_now_claims WHERE session_id = ?
	`), sessionID); err != nil {
		return 0, fmt.Errorf("purge session Send Now claim: %w", err)
	}
	if _, err := tx.ExecContext(ctx, db.Rebind(`
		DELETE FROM queue_dispatch_claims WHERE session_id = ?
	`), sessionID); err != nil {
		return 0, fmt.Errorf("purge session dispatch claims: %w", err)
	}
	return int(removed), nil
}

func sessionQueueSchemaAvailable(ctx context.Context, tx *sqlx.Tx) (bool, error) {
	for _, table := range []string{"queued_messages", "queue_session_locks"} {
		present, err := internaldb.TableExistsContext(ctx, tx, table)
		if err != nil {
			return false, fmt.Errorf("check %s table: %w", table, err)
		}
		if !present {
			return false, nil
		}
	}
	return true, nil
}

// replaceCoalesced overwrites the existing coalesced row with msg inside the transaction.
func (r *sqliteRepository) replaceCoalesced(ctx context.Context, tx *sqlx.Tx, existing, msg *QueuedMessage) (*QueuedMessage, error) {
	if msg.QueuedAt.IsZero() {
		msg.QueuedAt = time.Now().UTC()
	}
	attachmentsJSON, err := marshalAttachments(msg.Attachments)
	if err != nil {
		return nil, err
	}
	metadataJSON, err := marshalMetadata(msg.Metadata)
	if err != nil {
		return nil, err
	}
	res, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE queued_messages
		SET task_id = ?, content = ?, model = ?, plan_mode = ?,
		    attachments_json = ?, metadata_json = ?, queued_at = ?
		WHERE id = ? AND session_id = ? AND queued_by = ?
	`),
		msg.TaskID, msg.Content, msg.Model, boolToInt(msg.PlanMode),
		attachmentsJSON, metadataJSON, msg.QueuedAt,
		existing.ID, msg.SessionID, msg.QueuedBy,
	)
	if err != nil {
		return nil, fmt.Errorf("replace coalesced queued: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("replace coalesced rows affected: %w", err)
	}
	if rows == 0 {
		return nil, ErrEntryNotFound
	}
	existing.TaskID = msg.TaskID
	existing.Content = msg.Content
	existing.Model = msg.Model
	existing.PlanMode = msg.PlanMode
	existing.Attachments = msg.Attachments
	existing.Metadata = msg.Metadata
	existing.QueuedAt = msg.QueuedAt
	return existing, nil
}

// insertCoalesced inserts msg as a new tail entry inside the transaction, honoring the capacity cap.
func (r *sqliteRepository) insertCoalesced(ctx context.Context, tx *sqlx.Tx, msg *QueuedMessage, maxPerSession int) error {
	return insertQueuedMessageInTransaction(ctx, tx, r.db, msg, maxPerSession)
}

// InsertTaskOwnedInTransaction appends an exact queue row inside a transaction
// owned by another repository. Task message admission uses it to commit the
// visible user message and its deferred queue delivery as one durable unit.
// The caller must lock the owning task before entering this boundary.
func InsertTaskOwnedInTransaction(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	msg *QueuedMessage,
	maxPerSession int,
) error {
	if msg == nil || msg.ID == "" {
		return errors.New("queued message id is required")
	}
	if err := lockSessionTxIn(ctx, tx, db, msg.SessionID); err != nil {
		return err
	}
	return insertQueuedMessageInTransaction(ctx, tx, db, msg, maxPerSession)
}

func insertQueuedMessageInTransaction(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	msg *QueuedMessage,
	maxPerSession int,
) error {
	if err := ensureQueueCapacityInTransaction(ctx, tx, db, msg.SessionID, maxPerSession); err != nil {
		return err
	}
	position, err := (&sqliteRepository{db: db}).nextQueuePositionTx(ctx, tx, msg.SessionID)
	if err != nil {
		return err
	}
	msg.Position = position
	if msg.ID == "" {
		msg.ID = uuid.New().String()
	}
	if msg.QueuedAt.IsZero() {
		msg.QueuedAt = time.Now().UTC()
	}
	attachmentsJSON, err := marshalAttachments(msg.Attachments)
	if err != nil {
		return err
	}
	metadataJSON, err := marshalMetadata(msg.Metadata)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, db.Rebind(`
		INSERT INTO queued_messages
			(id, session_id, task_id, position, content, model, plan_mode, attachments_json, metadata_json, queued_at, queued_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`),
		msg.ID, msg.SessionID, msg.TaskID, msg.Position, msg.Content, msg.Model,
		boolToInt(msg.PlanMode), attachmentsJSON, metadataJSON, msg.QueuedAt, msg.QueuedBy,
	); err != nil {
		if isQueuedMessageIDViolation(err) {
			return ErrQueueIDConflict
		}
		return fmt.Errorf("insert coalesced queued: %w", err)
	}
	_, err = resumeAutoRunAfterStopTx(ctx, tx, db, nil, msg.SessionID, msg.ResumeStopID)
	return err
}

// ensureQueueCapacity rejects the insert when the session already holds maxPerSession entries.
func (r *sqliteRepository) ensureQueueCapacity(ctx context.Context, tx *sqlx.Tx, sessionID string, maxPerSession int) error {
	return ensureQueueCapacityInTransaction(ctx, tx, r.db, sessionID, maxPerSession)
}

func ensureQueueCapacityInTransaction(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	sessionID string,
	maxPerSession int,
) error {
	if maxPerSession <= 0 {
		return nil
	}
	var count int
	if err := tx.GetContext(ctx, &count, db.Rebind(`SELECT COUNT(*) FROM queued_messages WHERE session_id = ?`), sessionID); err != nil {
		return fmt.Errorf("count: %w", err)
	}
	if count >= maxPerSession {
		return ErrQueueFull
	}
	return nil
}

func isQueuedMessageIDViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505" && pgErr.ConstraintName == "queued_messages_pkey"
	}
	return strings.Contains(err.Error(), "UNIQUE constraint failed: queued_messages.id")
}

// ListBySession returns all entries for a session ordered by position ascending.
func (r *sqliteRepository) ListBySession(ctx context.Context, sessionID string) ([]QueuedMessage, error) {
	rows, err := r.ro.QueryxContext(ctx, r.ro.Rebind(`
		SELECT id, session_id, task_id, position, content, model, plan_mode,
		       attachments_json, metadata_json, queued_at, queued_by
		FROM queued_messages
		WHERE session_id = ?
		ORDER BY position ASC, id ASC
	`), sessionID)
	if err != nil {
		return nil, fmt.Errorf("list queued: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []QueuedMessage
	for rows.Next() {
		msg, err := scanQueuedRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *msg)
	}
	return out, rows.Err()
}

func (r *sqliteRepository) Snapshot(
	ctx context.Context,
	identity QueueSessionIdentity,
) (RepositorySnapshot, error) {
	unlock := r.withSessionLock(identity.SessionID)
	defer unlock()

	if dialect.IsPostgres(r.db.DriverName()) {
		return r.snapshotTransactional(ctx, identity)
	}
	return r.snapshotReadOnly(ctx, identity)
}

// snapshotTransactional keeps status generation in the writer transaction so
// PostgreSQL replicas sharing one queue database observe one ordering.
func (r *sqliteRepository) snapshotTransactional(
	ctx context.Context,
	identity QueueSessionIdentity,
) (RepositorySnapshot, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return RepositorySnapshot{}, fmt.Errorf("begin queue snapshot tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.guardActiveTaskTx(ctx, tx, identity.TaskID); err != nil {
		return RepositorySnapshot{}, err
	}
	if err := r.lockSessionTx(ctx, tx, identity.SessionID); err != nil {
		return RepositorySnapshot{}, err
	}
	if err := r.validateSessionIdentityTx(ctx, tx, identity); err != nil {
		return RepositorySnapshot{}, err
	}

	entries, err := r.listBySessionTx(ctx, tx, identity.SessionID)
	if err != nil {
		return RepositorySnapshot{}, err
	}
	pendingMove, err := r.getPendingMoveTx(ctx, tx, identity.SessionID)
	if err != nil {
		return RepositorySnapshot{}, err
	}
	snapshot := RepositorySnapshot{Entries: entries, PendingMove: pendingMove, AutoRun: true}
	snapshot.AutoRun, err = r.getAutoRunTx(ctx, tx, &identity, identity.SessionID)
	if err != nil {
		return RepositorySnapshot{}, fmt.Errorf("get queue snapshot Auto-run: %w", err)
	}
	snapshot.StatusGeneration, err = r.nextStatusGenerationTx(ctx, tx, identity)
	if err != nil {
		return RepositorySnapshot{}, err
	}

	var (
		enabled  sql.NullInt64
		revision int64
	)
	err = tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT auto_merge_override, auto_merge_revision
		  FROM queue_session_state
		 WHERE session_id = ? AND session_incarnation_id = ?
	`), identity.SessionID, identity.SessionIncarnationID).Scan(&enabled, &revision)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		snapshot.AutoMergeError = fmt.Errorf("get queue snapshot Auto-merge override: %w", err)
	} else if err == nil && enabled.Valid {
		snapshot.AutoMergeOverride = &AutoMergeOverride{
			Enabled: enabled.Int64 != 0, Revision: revision,
		}
	}
	if err := tx.Commit(); err != nil {
		return RepositorySnapshot{}, err
	}
	return snapshot, nil
}

// snapshotReadOnly runs the identity-guarded queue read on the reader pool so a
// SQLite snapshot never waits for the single writer. It issues no writes:
// status-generation ordering lives in statusGenerations.
func (r *sqliteRepository) snapshotReadOnly(
	ctx context.Context,
	identity QueueSessionIdentity,
) (RepositorySnapshot, error) {
	reader := r.ro
	if reader == nil {
		reader = r.db
	}
	tx, err := reader.BeginTxx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return RepositorySnapshot{}, fmt.Errorf("begin read-only queue snapshot tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.guardActiveTaskReadTx(ctx, tx, identity.TaskID); err != nil {
		return RepositorySnapshot{}, err
	}
	if err := guardSessionTransferTx(ctx, tx, r.db, identity.SessionID); err != nil {
		return RepositorySnapshot{}, err
	}
	if err := r.validateSessionIdentityTx(ctx, tx, identity); err != nil {
		return RepositorySnapshot{}, err
	}

	entries, err := r.listBySessionTx(ctx, tx, identity.SessionID)
	if err != nil {
		return RepositorySnapshot{}, err
	}
	pendingMove, err := r.getPendingMoveTx(ctx, tx, identity.SessionID)
	if err != nil {
		return RepositorySnapshot{}, err
	}
	snapshot := RepositorySnapshot{Entries: entries, PendingMove: pendingMove, AutoRun: true}
	autoRun, override, persistedGeneration, err := r.readQueueSessionStateReadTx(ctx, tx, identity)
	if err != nil {
		return RepositorySnapshot{}, err
	}
	snapshot.AutoRun = autoRun
	snapshot.AutoMergeOverride = override
	snapshot.StatusGeneration = r.advanceStatusGeneration(identity.SessionID, persistedGeneration)
	if err := tx.Commit(); err != nil {
		return RepositorySnapshot{}, err
	}
	return snapshot, nil
}

// readQueueSessionStateReadTx returns the effective queue policy without
// binding the queue state row to the current incarnation, which only mutations
// do. A missing row uses defaults. A non-empty different incarnation is stale
// and uses defaults while still returning its persisted status generation as
// the ordering floor. An empty legacy incarnation is treated as current,
// matching getAutoRunTx's bind-on-read behavior without writing.
func (r *sqliteRepository) readQueueSessionStateReadTx(
	ctx context.Context,
	tx *sqlx.Tx,
	identity QueueSessionIdentity,
) (bool, *AutoMergeOverride, int64, error) {
	var (
		enabled             int
		storedIncarnationID string
		persistedGeneration int64
		override            sql.NullInt64
		revision            int64
	)
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT auto_run, session_incarnation_id, status_generation,
		       auto_merge_override, auto_merge_revision
		  FROM queue_session_state
		 WHERE session_id = ?
	`), identity.SessionID).Scan(&enabled, &storedIncarnationID, &persistedGeneration, &override, &revision)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil, 0, nil
	}
	if err != nil {
		return false, nil, 0, fmt.Errorf("get queue snapshot state: %w", err)
	}
	if storedIncarnationID != "" && storedIncarnationID != identity.SessionIncarnationID {
		return true, nil, persistedGeneration, nil
	}
	policy := enabled != 0
	if !override.Valid {
		return policy, nil, persistedGeneration, nil
	}
	return policy, &AutoMergeOverride{Enabled: override.Int64 != 0, Revision: revision}, persistedGeneration, nil
}

// advanceStatusGeneration returns a strictly increasing generation for the
// session, floored by the persisted value so a restart cannot order a snapshot
// behind one that was already delivered.
func (r *sqliteRepository) advanceStatusGeneration(sessionID string, persisted int64) int64 {
	r.statusGenerationsMu.Lock()
	defer r.statusGenerationsMu.Unlock()
	generation := r.statusGenerations[sessionID]
	if persisted > generation {
		generation = persisted
	}
	generation++
	r.statusGenerations[sessionID] = generation
	return generation
}

func (r *sqliteRepository) evictStatusGeneration(sessionID string) {
	r.statusGenerationsMu.Lock()
	delete(r.statusGenerations, sessionID)
	r.statusGenerationsMu.Unlock()
}

func (r *sqliteRepository) nextStatusGenerationTx(
	ctx context.Context,
	tx *sqlx.Tx,
	identity QueueSessionIdentity,
) (int64, error) {
	var generation int64
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`
		INSERT INTO queue_session_state (
			session_id, session_incarnation_id, status_generation
		) VALUES (?, ?, 1)
		ON CONFLICT(session_id) DO UPDATE SET
			auto_run = CASE
				WHEN queue_session_state.session_incarnation_id = excluded.session_incarnation_id
				THEN queue_session_state.auto_run
				ELSE 1
			END,
			auto_run_stop_id = CASE
				WHEN queue_session_state.session_incarnation_id = excluded.session_incarnation_id
				THEN queue_session_state.auto_run_stop_id
				ELSE ''
			END,
			auto_merge_override = CASE
				WHEN queue_session_state.session_incarnation_id = excluded.session_incarnation_id
				THEN queue_session_state.auto_merge_override
				ELSE NULL
			END,
			auto_merge_revision = CASE
				WHEN queue_session_state.session_incarnation_id = excluded.session_incarnation_id
				THEN queue_session_state.auto_merge_revision
				ELSE 0
			END,
			send_now_generation = CASE
				WHEN queue_session_state.session_incarnation_id = excluded.session_incarnation_id
				THEN queue_session_state.send_now_generation
				ELSE 0
			END,
			status_generation = queue_session_state.status_generation + 1,
			session_incarnation_id = excluded.session_incarnation_id
		RETURNING status_generation
	`), identity.SessionID, identity.SessionIncarnationID).Scan(&generation)
	if err != nil {
		return 0, fmt.Errorf("advance queue status generation: %w", err)
	}
	return generation, nil
}

func (r *sqliteRepository) getPendingMoveTx(ctx context.Context, tx *sqlx.Tx, sessionID string) (*PendingMove, error) {
	var (
		moveID, sessionIncarnationID, taskID, workflowID, workflowStepID string
		fromStepID                                                       string
		fromTransitionID                                                 int64
		position                                                         int
		queuedAt                                                         time.Time
		actor, senderSessionID, optionsJSON                              string
	)
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT move_id, session_incarnation_id, task_id, workflow_id, workflow_step_id,
		       from_step_id, from_transition_id, step_position, queued_at, actor, sender_session_id, entry_options_json
		FROM pending_moves WHERE session_id = ?
	`), sessionID).Scan(
		&moveID, &sessionIncarnationID, &taskID, &workflowID, &workflowStepID,
		&fromStepID, &fromTransitionID, &position, &queuedAt, &actor, &senderSessionID, &optionsJSON,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read pending move snapshot: %w", err)
	}
	entryOptions, err := decodeEntryOptions(optionsJSON)
	if err != nil {
		return nil, fmt.Errorf("decode pending move entry options: %w", err)
	}
	return &PendingMove{
		MoveID: moveID, SessionIncarnationID: sessionIncarnationID, TaskID: taskID,
		WorkflowID: workflowID, WorkflowStepID: workflowStepID, FromStepID: fromStepID,
		FromTransitionID: fromTransitionID,
		Position:         position,
		QueuedAt:         queuedAt, Actor: actor, SenderSessionID: senderSessionID,
		EntryOptions: entryOptions,
	}, nil
}

func (r *sqliteRepository) listBySessionTx(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID string,
) ([]QueuedMessage, error) {
	rows, err := tx.QueryxContext(ctx, r.db.Rebind(`
		SELECT id, session_id, task_id, position, content, model, plan_mode,
		       attachments_json, metadata_json, queued_at, queued_by
		  FROM queued_messages
		 WHERE session_id = ?
		 ORDER BY position ASC, id ASC
	`), sessionID)
	if err != nil {
		return nil, fmt.Errorf("list queued snapshot: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var entries []QueuedMessage
	for rows.Next() {
		message, scanErr := scanQueuedRow(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		entries = append(entries, *message)
	}
	return entries, rows.Err()
}

// ListDurableLifecycleEntries returns durable lifecycle rows in stable FIFO
// order across sessions. Startup recovery uses this view to remove queue rows
// left by a crash between queue admission and attempt persistence.
func (r *sqliteRepository) ListDurableLifecycleEntries(ctx context.Context) ([]QueuedMessage, error) {
	rows, err := r.ro.QueryxContext(ctx, r.ro.Rebind(`
		SELECT id, session_id, task_id, position, content, model, plan_mode,
		       attachments_json, metadata_json, queued_at, queued_by
		FROM queued_messages
		ORDER BY session_id ASC, position ASC, id ASC
	`))
	if err != nil {
		return nil, fmt.Errorf("list durable lifecycle queued: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []QueuedMessage
	for rows.Next() {
		msg, err := scanQueuedRow(rows)
		if err != nil {
			return nil, err
		}
		if msg.IsDurableLifecycle() {
			out = append(out, *msg)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list durable lifecycle queued rows: %w", err)
	}
	return out, nil
}

func (r *sqliteRepository) FindByID(ctx context.Context, entryID string) (*QueuedMessage, error) {
	row := r.ro.QueryRowxContext(ctx, r.ro.Rebind(`
		SELECT id, session_id, task_id, position, content, model, plan_mode,
		       attachments_json, metadata_json, queued_at, queued_by
		FROM queued_messages
		WHERE id = ?
	`), entryID)
	message, err := scanQueuedRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrEntryNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find queued entry: %w", err)
	}
	return message, nil
}

// ListDurableDeliveryEntries returns every retained managed-input, lifecycle,
// or plan-comment receipt across sessions.
func (r *sqliteRepository) ListDurableDeliveryEntries(ctx context.Context) ([]QueuedMessage, error) {
	rows, err := r.ro.QueryxContext(ctx, r.ro.Rebind(`
		SELECT id, session_id, task_id, position, content, model, plan_mode,
		       attachments_json, metadata_json, queued_at, queued_by
		FROM queued_messages
		ORDER BY session_id ASC, position ASC, id ASC
	`))
	if err != nil {
		return nil, fmt.Errorf("list durable delivery queued: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []QueuedMessage
	for rows.Next() {
		msg, scanErr := scanQueuedRow(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		if msg.IsDurableDelivery() {
			msg.bindDeliveryReservation(msg.Metadata)
			out = append(out, *msg)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list durable delivery queued rows: %w", err)
	}
	return out, nil
}

// CountBySession returns the number of entries for a session.
func (r *sqliteRepository) CountBySession(ctx context.Context, sessionID string) (int, error) {
	var n int
	err := r.ro.GetContext(ctx, &n, r.ro.Rebind(`SELECT COUNT(*) FROM queued_messages WHERE session_id = ?`), sessionID)
	return n, err
}

func (r *sqliteRepository) CountQueueDepth(ctx context.Context) (int, error) {
	rows, err := r.ro.QueryxContext(ctx, `SELECT metadata_json FROM queued_messages`)
	if err != nil {
		return 0, err
	}
	defer func() { _ = rows.Close() }()
	count := 0
	for rows.Next() {
		var metadataJSON string
		if err := rows.Scan(&metadataJSON); err != nil {
			return 0, err
		}
		metadata := make(map[string]interface{})
		if metadataJSON != "" && metadataJSON != "{}" {
			if err := json.Unmarshal([]byte(metadataJSON), &metadata); err != nil {
				return 0, fmt.Errorf("unmarshal queue depth metadata: %w", err)
			}
		}
		if reserved, _ := metadata[MetadataLifecycleReserved].(bool); !reserved {
			count++
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	return count, nil
}

// CountPendingByTaskIDs counts pending entries per task, excluding durable
// lifecycle rows reserved in flight (filtered in Go via IsReservedInFlight).
func (r *sqliteRepository) CountPendingByTaskIDs(ctx context.Context, taskIDs []string) (map[string]int, error) {
	counts := make(map[string]int, len(taskIDs))
	for _, taskID := range taskIDs {
		counts[taskID] = 0
	}
	if len(taskIDs) == 0 {
		return counts, nil
	}
	// Join task_sessions so rows left on deleted sessions cannot inflate the
	// sidebar badge. Pre-fix session deletes left orphans keyed only by task_id.
	query, args, err := sqlx.In(`
		SELECT q.id, q.session_id, q.task_id, q.position, q.content, q.model, q.plan_mode,
		       q.attachments_json, q.metadata_json, q.queued_at, q.queued_by
		FROM queued_messages q
		INNER JOIN task_sessions s ON s.id = q.session_id
		WHERE q.task_id IN (?)
	`, taskIDs)
	if err != nil {
		return nil, fmt.Errorf("count pending by task ids: %w", err)
	}
	rows, err := r.ro.QueryxContext(ctx, r.ro.Rebind(query), args...)
	if err != nil {
		return nil, fmt.Errorf("count pending by task ids: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		msg, err := scanQueuedRow(rows)
		if err != nil {
			return nil, fmt.Errorf("count pending by task ids scan: %w", err)
		}
		if msg.IsReservedInFlight() {
			continue
		}
		counts[msg.TaskID]++
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("count pending by task ids rows: %w", err)
	}
	return counts, nil
}

// TakeHead atomically returns and deletes the lowest-position entry for the session.
//
//nolint:nestif // Queue ownership and head advancement must remain in one transaction.
func (r *sqliteRepository) TakeHead(ctx context.Context, sessionID string) (*QueuedMessage, error) {
	// Share the per-session lock with MergeIntoAbove so a drain and a merge on
	// the same queue are serialized in-process, not just at the DB layer.
	unlock := r.withSessionLock(sessionID)
	defer unlock()
	if err := r.ensureQueueDispatchRecoverySchema(ctx); err != nil {
		return nil, err
	}

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin take tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if r.taskSessionsTablePresent && r.taskSessionsTaskIDPresent {
		var taskID string
		if err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT task_id FROM task_sessions WHERE id = ?`), sessionID).Scan(&taskID); err == nil {
			if err := r.guardActiveTaskTx(ctx, tx, taskID); err != nil {
				return nil, err
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("resolve task before queue take: %w", err)
		}
	}
	if err := r.lockSessionTx(ctx, tx, sessionID); err != nil {
		return nil, err
	}
	if r.taskSessionsTablePresent && r.taskSessionsTaskIDPresent {
		var taskID string
		if err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT task_id FROM task_sessions WHERE id = ?`), sessionID).Scan(&taskID); err == nil {
			if err := r.guardSessionTx(ctx, tx, sessionID, taskID); err != nil {
				return nil, err
			}
		}
	}
	var msg *QueuedMessage
	discardedStaleManagerEntry := false
	for {
		row := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT id, session_id, task_id, position, content, model, plan_mode,
		       attachments_json, metadata_json, queued_at, queued_by
		FROM queued_messages
		WHERE session_id = ? AND `+r.dispatchableEntryPredicate()+`
		ORDER BY position ASC, id ASC
		LIMIT 1
		`), sessionID)
		msg, err = scanQueuedRow(row)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				if discardedStaleManagerEntry {
					if err := tx.Commit(); err != nil {
						return nil, err
					}
				}
				return nil, nil
			}
			return nil, fmt.Errorf("take head: %w", err)
		}
		staleFence, err := r.taskManagementFenceIsStaleTx(ctx, tx, msg.ID, msg.TaskID)
		if err != nil {
			return nil, err
		}
		if !staleFence {
			break
		}
		if _, err := tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM queued_messages WHERE id = ? AND session_id = ?`), msg.ID, sessionID); err != nil {
			return nil, fmt.Errorf("discard stale manager queue entry: %w", err)
		}
		discardedStaleManagerEntry = true
	}
	blocked, err := r.editLeaseBlocksEntryTx(ctx, tx, sessionID, msg.ID)
	if err != nil {
		return nil, err
	}
	if blocked {
		return nil, nil
	}
	if err := r.captureReservationGenerationsTx(ctx, tx, msg); err != nil {
		return nil, err
	}
	// Two concurrent TakeHead calls can both observe the same head row in
	// their respective DEFERRED transactions; one wins the DELETE, the other
	// finds RowsAffected()==0 after waiting on the writer lock. Returning the
	// already-drained message in that case would let the orchestrator dispatch
	// it twice. Treat the lost race as "queue empty for now" so the caller
	// retries on the next agent.ready instead.
	if !msg.IsDurableLifecycle() {
		if err := r.persistQueueDispatchClaimTx(ctx, tx, msg); err != nil {
			return nil, err
		}
	}
	res, err := tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM queued_messages WHERE id = ?`), msg.ID)
	if err != nil {
		return nil, fmt.Errorf("delete head: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("delete head rows affected: %w", err)
	}
	if affected == 0 {
		return nil, nil
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return msg, nil
}

// ReserveHead returns the lowest-position entry, deleting ordinary rows and retaining durable deliveries.
func (r *sqliteRepository) ReserveHead(ctx context.Context, sessionID string) (*QueuedMessage, error) {
	msg, _, err := r.reserveHead(ctx, nil, sessionID, false, false)
	return msg, err
}

// GetAutoRun returns true when no explicit per-session state exists.
func (r *sqliteRepository) GetAutoRun(ctx context.Context, sessionID string) (bool, error) {
	var enabled int
	err := r.ro.GetContext(ctx, &enabled, r.db.Rebind(`
		SELECT auto_run FROM queue_session_state WHERE session_id = ?
	`), sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("get queue auto-run: %w", err)
	}
	return enabled != 0, nil
}

// SetAutoRun persists policy while holding the queue's per-session lock.
func (r *sqliteRepository) SetAutoRun(ctx context.Context, sessionID string, enabled bool) error {
	return r.setAutoRun(ctx, nil, sessionID, enabled)
}

func (r *sqliteRepository) SetAutoRunForSession(ctx context.Context, identity QueueSessionIdentity, enabled bool) error {
	return r.setAutoRun(ctx, &identity, identity.SessionID, enabled)
}

func (r *sqliteRepository) setAutoRun(ctx context.Context, identity *QueueSessionIdentity, sessionID string, enabled bool) error {
	unlock := r.withSessionLock(sessionID)
	defer unlock()

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin set auto-run tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.guardOptionalActiveTaskTx(ctx, tx, identity); err != nil {
		return err
	}
	if err := r.lockSessionTx(ctx, tx, sessionID); err != nil {
		return err
	}
	if err := r.validateOptionalSessionIdentityTx(ctx, tx, identity); err != nil {
		return err
	}
	if err := r.setAutoRunTx(ctx, tx, identity, sessionID, enabled); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *sqliteRepository) GetAutoMergeOverride(
	ctx context.Context,
	identity QueueSessionIdentity,
) (*AutoMergeOverride, error) {
	unlock := r.withSessionLock(identity.SessionID)
	defer unlock()

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin get Auto-merge override: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.validateSessionIdentityTx(ctx, tx, identity); err != nil {
		return nil, err
	}

	var (
		enabled  sql.NullInt64
		revision int64
	)
	err = tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT auto_merge_override, auto_merge_revision
		  FROM queue_session_state
		 WHERE session_id = ? AND session_incarnation_id = ?
	`), identity.SessionID, identity.SessionIncarnationID).Scan(&enabled, &revision)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get queue Auto-merge override: %w", err)
	}
	if !enabled.Valid {
		return nil, nil
	}
	return &AutoMergeOverride{Enabled: enabled.Int64 != 0, Revision: revision}, nil
}

// PauseAutoRunIfPending persists OFF only when a visible pending row exists.
func (r *sqliteRepository) PauseAutoRunIfPending(ctx context.Context, sessionID string) (bool, error) {
	return r.pauseAutoRunIfPending(ctx, nil, sessionID)
}

func (r *sqliteRepository) PauseAutoRunIfPendingForSession(
	ctx context.Context,
	identity QueueSessionIdentity,
) (bool, error) {
	return r.pauseAutoRunIfPending(ctx, &identity, identity.SessionID)
}

func (r *sqliteRepository) pauseAutoRunIfPending(
	ctx context.Context,
	identity *QueueSessionIdentity,
	sessionID string,
) (bool, error) {
	unlock := r.withSessionLock(sessionID)
	defer unlock()
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin conditional auto-run pause tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.guardOptionalActiveTaskTx(ctx, tx, identity); err != nil {
		return false, err
	}
	if err := r.lockSessionTx(ctx, tx, sessionID); err != nil {
		return false, err
	}
	if err := r.validateOptionalSessionIdentityTx(ctx, tx, identity); err != nil {
		return false, err
	}
	rows, err := tx.QueryxContext(ctx, r.db.Rebind(`
		SELECT metadata_json FROM queued_messages WHERE session_id = ?
	`), sessionID)
	if err != nil {
		return false, fmt.Errorf("list queue metadata for auto-run pause: %w", err)
	}
	hasPending := false
	for rows.Next() {
		var metadataJSON string
		if err := rows.Scan(&metadataJSON); err != nil {
			_ = rows.Close()
			return false, fmt.Errorf("scan queue metadata for auto-run pause: %w", err)
		}
		reserved, err := isReservedMetadataJSON(metadataJSON)
		if err != nil {
			_ = rows.Close()
			return false, err
		}
		if !reserved {
			hasPending = true
			break
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return false, fmt.Errorf("iterate queue metadata for auto-run pause: %w", err)
	}
	if err := rows.Close(); err != nil {
		return false, fmt.Errorf("close queue metadata for auto-run pause: %w", err)
	}
	if !hasPending {
		return false, nil
	}
	if err := r.setAutoRunTx(ctx, tx, identity, sessionID, false); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (r *sqliteRepository) setAutoRunTx(
	ctx context.Context,
	tx *sqlx.Tx,
	identity *QueueSessionIdentity,
	sessionID string,
	enabled bool,
) error {
	return r.setAutoRunStateTx(ctx, tx, identity, sessionID, enabled, "")
}

func (r *sqliteRepository) setAutoRunStateTx(
	ctx context.Context,
	tx *sqlx.Tx,
	identity *QueueSessionIdentity,
	sessionID string,
	enabled bool,
	stopID string,
) error {
	if enabled {
		stopID = ""
	}
	if identity == nil {
		if _, err := tx.ExecContext(ctx, r.db.Rebind(`
			INSERT INTO queue_session_state (session_id, auto_run, auto_run_stop_id) VALUES (?, ?, ?)
			ON CONFLICT(session_id) DO UPDATE SET
				auto_run = excluded.auto_run,
				auto_run_stop_id = excluded.auto_run_stop_id
		`), sessionID, boolToInt(enabled), stopID); err != nil {
			return fmt.Errorf("set queue auto-run: %w", err)
		}
		return nil
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO queue_session_state (session_id, session_incarnation_id, auto_run, auto_run_stop_id)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(session_id) DO UPDATE SET
			auto_run = excluded.auto_run,
			auto_run_stop_id = excluded.auto_run_stop_id,
			auto_merge_override = CASE
				WHEN queue_session_state.session_incarnation_id = excluded.session_incarnation_id
				THEN queue_session_state.auto_merge_override
				ELSE NULL
			END,
			auto_merge_revision = CASE
				WHEN queue_session_state.session_incarnation_id = excluded.session_incarnation_id
				THEN queue_session_state.auto_merge_revision
				ELSE 0
			END,
			send_now_generation = CASE
				WHEN queue_session_state.session_incarnation_id = excluded.session_incarnation_id
				THEN queue_session_state.send_now_generation
				ELSE 0
			END,
			session_incarnation_id = excluded.session_incarnation_id
	`), sessionID, identity.SessionIncarnationID, boolToInt(enabled), stopID); err != nil {
		return fmt.Errorf("set queue auto-run: %w", err)
	}
	return nil
}

// GetAutoRunStopID returns the durable Stop pause ID while Auto-run is OFF due to Stop.
func (r *sqliteRepository) GetAutoRunStopID(ctx context.Context, sessionID string) (string, error) {
	var (
		enabled int
		stopID  string
	)
	err := r.ro.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT auto_run, auto_run_stop_id FROM queue_session_state WHERE session_id = ?
	`), sessionID).Scan(&enabled, &stopID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("get queue auto-run stop id: %w", err)
	}
	if enabled != 0 {
		return "", nil
	}
	return stopID, nil
}

// PauseAutoRunForStop pauses Auto-run with a fresh Stop ID when ON and eligible,
// or rotates the Stop ID when already Stop-paused. A deliberate switch OFF is kept.
func (r *sqliteRepository) PauseAutoRunForStop(ctx context.Context, sessionID string, requirePending bool) (bool, error) {
	return r.pauseAutoRunForStop(ctx, nil, sessionID, requirePending)
}

func (r *sqliteRepository) PauseAutoRunForStopForSession(
	ctx context.Context,
	identity QueueSessionIdentity,
	requirePending bool,
) (bool, error) {
	return r.pauseAutoRunForStop(ctx, &identity, identity.SessionID, requirePending)
}

func (r *sqliteRepository) pauseAutoRunForStop(
	ctx context.Context,
	identity *QueueSessionIdentity,
	sessionID string,
	requirePending bool,
) (bool, error) {
	unlock := r.withSessionLock(sessionID)
	defer unlock()
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin stop auto-run pause tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.guardOptionalActiveTaskTx(ctx, tx, identity); err != nil {
		return false, err
	}
	if err := r.lockSessionTx(ctx, tx, sessionID); err != nil {
		return false, err
	}
	if err := r.validateOptionalSessionIdentityTx(ctx, tx, identity); err != nil {
		return false, err
	}
	enabled, currentStopID, err := r.getAutoRunStateTx(ctx, tx, identity, sessionID)
	if err != nil {
		return false, err
	}
	if !enabled {
		if currentStopID == "" {
			return false, nil
		}
		if err := r.setAutoRunStateTx(ctx, tx, identity, sessionID, false, uuid.New().String()); err != nil {
			return false, err
		}
		return false, tx.Commit()
	}
	if requirePending {
		hasPending, pendingErr := r.hasVisiblePendingTx(ctx, tx, sessionID)
		if pendingErr != nil {
			return false, pendingErr
		}
		if !hasPending {
			return false, nil
		}
	}
	if err := r.setAutoRunStateTx(ctx, tx, identity, sessionID, false, uuid.New().String()); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (r *sqliteRepository) hasVisiblePendingTx(ctx context.Context, tx *sqlx.Tx, sessionID string) (bool, error) {
	rows, err := tx.QueryxContext(ctx, r.db.Rebind(`
		SELECT metadata_json FROM queued_messages WHERE session_id = ?
	`), sessionID)
	if err != nil {
		return false, fmt.Errorf("list queue metadata for auto-run pause: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var metadataJSON string
		if err := rows.Scan(&metadataJSON); err != nil {
			return false, fmt.Errorf("scan queue metadata for auto-run pause: %w", err)
		}
		reserved, err := isReservedMetadataJSON(metadataJSON)
		if err != nil {
			return false, err
		}
		if !reserved {
			return true, nil
		}
	}
	return false, rows.Err()
}

// ResumeAutoRunAfterStop turns Auto-run ON only when OFF with the exact expected Stop ID.
func (r *sqliteRepository) ResumeAutoRunAfterStop(ctx context.Context, sessionID, expectedStopID string) (bool, error) {
	return r.resumeAutoRunAfterStop(ctx, nil, sessionID, expectedStopID)
}

func (r *sqliteRepository) ResumeAutoRunAfterStopForSession(
	ctx context.Context,
	identity QueueSessionIdentity,
	expectedStopID string,
) (bool, error) {
	return r.resumeAutoRunAfterStop(ctx, &identity, identity.SessionID, expectedStopID)
}

func (r *sqliteRepository) resumeAutoRunAfterStop(
	ctx context.Context,
	identity *QueueSessionIdentity,
	sessionID, expectedStopID string,
) (bool, error) {
	if expectedStopID == "" {
		return false, nil
	}
	unlock := r.withSessionLock(sessionID)
	defer unlock()
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin stop auto-run resume tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.guardOptionalActiveTaskTx(ctx, tx, identity); err != nil {
		return false, err
	}
	if err := r.lockSessionTx(ctx, tx, sessionID); err != nil {
		return false, err
	}
	if err := r.validateOptionalSessionIdentityTx(ctx, tx, identity); err != nil {
		return false, err
	}
	resumed, err := resumeAutoRunAfterStopTx(ctx, tx, r.db, identity, sessionID, expectedStopID)
	if err != nil {
		return false, err
	}
	if !resumed {
		return false, nil
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func resumeAutoRunAfterStopTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	identity *QueueSessionIdentity,
	sessionID, expectedStopID string,
) (bool, error) {
	if expectedStopID == "" {
		return false, nil
	}
	query := `
		UPDATE queue_session_state
		SET auto_run = 1, auto_run_stop_id = ''
		WHERE session_id = ? AND auto_run = 0 AND auto_run_stop_id = ?`
	args := []any{sessionID, expectedStopID}
	if identity != nil {
		query += ` AND (session_incarnation_id = '' OR session_incarnation_id = ?)`
		args = append(args, identity.SessionIncarnationID)
	}
	res, err := tx.ExecContext(ctx, db.Rebind(query), args...)
	if err != nil {
		return false, fmt.Errorf("resume queue auto-run after stop: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("resume queue auto-run rows affected: %w", err)
	}
	return affected > 0, nil
}

func transferredStopID(sourceAutoRun bool, sourceStopID string, destAutoRun bool, destStopID string) string {
	if sourceAutoRun && destAutoRun {
		return ""
	}
	sourceOffByStop := sourceAutoRun || sourceStopID != ""
	destOffByStop := destAutoRun || destStopID != ""
	if sourceOffByStop && destOffByStop {
		return uuid.New().String()
	}
	return ""
}

func (r *sqliteRepository) getAutoRunStateTx(
	ctx context.Context,
	tx *sqlx.Tx,
	identity *QueueSessionIdentity,
	sessionID string,
) (bool, string, error) {
	if identity == nil {
		var (
			enabled int
			stopID  string
		)
		err := tx.QueryRowxContext(ctx, r.db.Rebind(`
			SELECT auto_run, auto_run_stop_id FROM queue_session_state WHERE session_id = ?
		`), sessionID).Scan(&enabled, &stopID)
		if errors.Is(err, sql.ErrNoRows) {
			return true, "", nil
		}
		if err != nil {
			return false, "", fmt.Errorf("get queue auto-run state in transaction: %w", err)
		}
		return enabled != 0, stopID, nil
	}
	var (
		enabled             int
		stopID              string
		storedIncarnationID string
	)
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT auto_run, auto_run_stop_id, session_incarnation_id
		FROM queue_session_state
		WHERE session_id = ?
	`), sessionID).Scan(&enabled, &stopID, &storedIncarnationID)
	if errors.Is(err, sql.ErrNoRows) {
		return true, "", nil
	}
	if err != nil {
		return false, "", fmt.Errorf("get queue auto-run state in transaction: %w", err)
	}
	if storedIncarnationID == "" {
		if _, err := tx.ExecContext(ctx, r.db.Rebind(`
			UPDATE queue_session_state
			SET session_incarnation_id = ?
			WHERE session_id = ? AND session_incarnation_id = ''
		`), identity.SessionIncarnationID, sessionID); err != nil {
			return false, "", fmt.Errorf("bind queue auto-run incarnation: %w", err)
		}
		return enabled != 0, stopID, nil
	}
	if storedIncarnationID != identity.SessionIncarnationID {
		return true, "", nil
	}
	return enabled != 0, stopID, nil
}
func (r *sqliteRepository) getSendNowGenerationTx(ctx context.Context, tx *sqlx.Tx, sessionID string) (int64, error) {
	var generation int64
	err := tx.GetContext(ctx, &generation, r.db.Rebind(`
		SELECT send_now_generation FROM queue_session_state WHERE session_id = ?
	`), sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("get send-now generation: %w", err)
	}
	return generation, nil
}

func (r *sqliteRepository) bumpSendNowGenerationTx(ctx context.Context, tx *sqlx.Tx, sessionID string) error {
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO queue_session_state (session_id, send_now_generation)
		VALUES (?, 1)
		ON CONFLICT(session_id) DO UPDATE
		SET send_now_generation = queue_session_state.send_now_generation + 1
	`), sessionID); err != nil {
		return fmt.Errorf("advance send-now generation: %w", err)
	}
	return nil
}

func (r *sqliteRepository) getAutoRunTx(
	ctx context.Context,
	tx *sqlx.Tx,
	identity *QueueSessionIdentity,
	sessionID string,
) (bool, error) {
	if identity == nil {
		var enabled int
		err := tx.GetContext(ctx, &enabled, r.db.Rebind(`
			SELECT auto_run FROM queue_session_state WHERE session_id = ?
		`), sessionID)
		if errors.Is(err, sql.ErrNoRows) {
			return true, nil
		}
		if err != nil {
			return false, fmt.Errorf("get queue auto-run in transaction: %w", err)
		}
		return enabled != 0, nil
	}

	var (
		enabled             int
		storedIncarnationID string
	)
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT auto_run, session_incarnation_id
		FROM queue_session_state
		WHERE session_id = ?
	`), sessionID).Scan(&enabled, &storedIncarnationID)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("get queue auto-run in transaction: %w", err)
	}
	if storedIncarnationID == "" {
		if _, err := tx.ExecContext(ctx, r.db.Rebind(`
			UPDATE queue_session_state
			SET session_incarnation_id = ?
			WHERE session_id = ? AND session_incarnation_id = ''
		`), identity.SessionIncarnationID, sessionID); err != nil {
			return false, fmt.Errorf("bind queue auto-run incarnation: %w", err)
		}
		return enabled != 0, nil
	}
	if storedIncarnationID != identity.SessionIncarnationID {
		return true, nil
	}
	return enabled != 0, nil
}

// ReserveHeadIfAutoRun reads policy and reserves the FIFO head under one lock.
func (r *sqliteRepository) ReserveHeadIfAutoRun(ctx context.Context, sessionID string) (*QueuedMessage, bool, error) {
	return r.reserveHead(ctx, nil, sessionID, true, false)
}

func (r *sqliteRepository) ReserveHeadIfAutoRunForSession(ctx context.Context, identity QueueSessionIdentity) (*QueuedMessage, bool, error) {
	return r.reserveHead(ctx, &identity, identity.SessionID, true, false)
}

func (r *sqliteRepository) ReserveHeadForDeliveryIfAutoRunForSession(
	ctx context.Context,
	identity QueueSessionIdentity,
) (*QueuedMessage, bool, error) {
	return r.reserveHead(ctx, &identity, identity.SessionID, true, true)
}

func (r *sqliteRepository) reserveHead(
	ctx context.Context,
	identity *QueueSessionIdentity,
	sessionID string,
	requireAutoRun bool,
	retainOrdinary bool,
) (*QueuedMessage, bool, error) {
	unlock := r.withSessionLock(sessionID)
	defer unlock()
	if err := r.ensureQueueDispatchRecoverySchema(ctx); err != nil {
		return nil, true, err
	}

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, true, fmt.Errorf("begin reserve tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.guardOptionalActiveTaskTx(ctx, tx, identity); err != nil {
		return nil, true, err
	}
	if identity == nil && r.taskSessionsTablePresent && r.taskSessionsTaskIDPresent {
		var taskID string
		err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT task_id FROM task_sessions WHERE id = ?`), sessionID).Scan(&taskID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, true, fmt.Errorf("resolve task before queue reservation: %w", err)
		}
		if err == nil {
			if err := r.guardActiveTaskTx(ctx, tx, taskID); err != nil {
				return nil, true, err
			}
		}
	}
	if err := r.lockSessionTx(ctx, tx, sessionID); err != nil {
		return nil, true, err
	}
	if err := r.validateOptionalSessionIdentityTx(ctx, tx, identity); err != nil {
		return nil, true, err
	}
	if requireAutoRun {
		enabled, err := r.getAutoRunTx(ctx, tx, identity, sessionID)
		if err != nil {
			return nil, true, err
		}
		if !enabled {
			return nil, false, nil
		}
	}

	return r.reserveHeadTx(ctx, tx, identity, sessionID, retainOrdinary)
}

// dispatchableEntryPredicate excludes held prompts from head selection.
func (r *sqliteRepository) dispatchableEntryPredicate() string {
	return dialect.ExcludeTruthyMetadataPredicate(
		r.db.DriverName(), "metadata_json", MetadataWorkflowEndpointHeld,
	)
}

func (r *sqliteRepository) reserveHeadTx(
	ctx context.Context,
	tx *sqlx.Tx,
	identity *QueueSessionIdentity,
	sessionID string,
	retainOrdinary bool,
) (*QueuedMessage, bool, error) {
	discardedStaleReservation := false
	for {
		row := tx.QueryRowxContext(ctx, r.db.Rebind(`
			SELECT id, session_id, task_id, position, content, model, plan_mode,
			       attachments_json, metadata_json, queued_at, queued_by
			FROM queued_messages
			WHERE session_id = ? AND `+r.dispatchableEntryPredicate()+`
			ORDER BY position ASC, id ASC
			LIMIT 1
		`), sessionID)
		msg, storedMetadataJSON, err := scanQueuedRowWithMetadataJSON(row)
		if errors.Is(err, sql.ErrNoRows) {
			if discardedStaleReservation {
				if err := tx.Commit(); err != nil {
					return nil, true, err
				}
			}
			return nil, true, nil
		}
		if err != nil {
			return nil, true, fmt.Errorf("reserve head: %w", err)
		}
		staleFence, err := r.taskManagementFenceIsStaleTx(ctx, tx, msg.ID, msg.TaskID)
		if err != nil {
			return nil, true, err
		}
		if staleFence {
			deleted, err := tx.ExecContext(ctx, r.db.Rebind(`
				DELETE FROM queued_messages WHERE id = ? AND session_id = ? AND metadata_json = ?
			`), msg.ID, msg.SessionID, storedMetadataJSON)
			if err != nil {
				return nil, true, fmt.Errorf("discard stale manager queue entry: %w", err)
			}
			if affected, err := deleted.RowsAffected(); err != nil || affected != 1 {
				if err != nil {
					return nil, true, err
				}
				return nil, true, ErrQueueChanged
			}
			discardedStaleReservation = true
			continue
		}
		if hasLivePlanCommentReservation(msg, identity, time.Now()) {
			return nil, true, commitReservationDiscardIfNeeded(tx, discardedStaleReservation)
		}
		claimOwned, err := r.sendNowClaimOwnsEntryTx(ctx, tx, sessionID, msg.ID)
		if err != nil {
			return nil, true, err
		}
		if claimOwned {
			return nil, true, commitReservationDiscardIfNeeded(tx, discardedStaleReservation)
		}
		discarded, err := r.discardStaleReservationHead(
			ctx,
			tx,
			identity,
			msg,
			storedMetadataJSON,
		)
		if err != nil {
			return nil, true, err
		}
		if discarded {
			discardedStaleReservation = true
			continue
		}
		retainedDurable := msg.IsDurableDelivery()
		blocked, err := r.editLeaseBlocksEntryTx(ctx, tx, sessionID, msg.ID)
		if err != nil {
			return nil, true, err
		}
		if blocked {
			return nil, true, nil
		}
		if err := r.captureReservationGenerationsTx(ctx, tx, msg); err != nil {
			return nil, true, err
		}
		if retainedDurable || retainOrdinary {
			reserved, err := r.reserveRetainedHead(
				ctx, tx, identity, msg, storedMetadataJSON, msg.IsDurableLifecycle(),
			)
			return reserved, true, err
		}
		reserved, err := r.reserveOrdinaryHead(ctx, tx, msg)
		return reserved, true, err
	}
}

func hasLivePlanCommentReservation(
	msg *QueuedMessage,
	identity *QueueSessionIdentity,
	now time.Time,
) bool {
	if !msg.IsDurablePlanComment() || !msg.IsReservedInFlight() || msg.IsDeliveryAttempted() {
		return false
	}
	reservationIncarnation := lifecycleReservationIncarnation(msg.Metadata)
	identityMatches := identity == nil || reservationIncarnation == "" ||
		reservationIncarnation == identity.SessionIncarnationID
	return identityMatches && deliveryReservationToken(msg.Metadata) != "" &&
		deliveryReservationExpiresAt(msg.Metadata).After(now)
}

func commitReservationDiscardIfNeeded(tx *sqlx.Tx, discarded bool) error {
	if !discarded {
		return nil
	}
	return tx.Commit()
}

func (r *sqliteRepository) discardStaleReservationHead(
	ctx context.Context,
	tx *sqlx.Tx,
	identity *QueueSessionIdentity,
	msg *QueuedMessage,
	storedMetadataJSON string,
) (bool, error) {
	if msg.IsDeliveryAttempted() && !isManagedInputQueueEntry(msg) {
		result, err := tx.ExecContext(ctx, r.db.Rebind(`
			DELETE FROM queued_messages
			WHERE id = ? AND session_id = ? AND metadata_json = ?
		`), msg.ID, msg.SessionID, storedMetadataJSON)
		if err != nil {
			return false, fmt.Errorf("discard attempted delivery receipt: %w", err)
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return false, err
		}
		if affected == 0 {
			return false, ErrQueueChanged
		}
		return true, nil
	}
	if identity == nil || !msg.IsReservedInFlight() {
		return false, nil
	}
	reservationIncarnation := lifecycleReservationIncarnation(msg.Metadata)
	if reservationIncarnation == "" ||
		reservationIncarnation == identity.SessionIncarnationID {
		return false, nil
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		DELETE FROM queued_messages
		WHERE id = ? AND session_id = ? AND metadata_json = ?
	`), msg.ID, msg.SessionID, storedMetadataJSON)
	if err != nil {
		return false, fmt.Errorf("discard stale delivery reservation: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if affected == 0 {
		return false, ErrQueueChanged
	}
	return true, nil
}

func (r *sqliteRepository) reserveRetainedHead(
	ctx context.Context,
	tx *sqlx.Tx,
	identity *QueueSessionIdentity,
	msg *QueuedMessage,
	storedMetadataJSON string,
	lifecycle bool,
) (*QueuedMessage, error) {
	// Keep the row for crash recovery but stop reporting it as pending.
	// Strip metadata persisted by an interrupted prior process from the
	// returned copy so a failed retry becomes visible again.
	msg.Metadata = clearReservedMetadata(msg.Metadata)
	incarnationID := ""
	if identity != nil {
		incarnationID = identity.SessionIncarnationID
	}
	msg.lifecycleReservationID = uuid.NewString()
	reservedMetadata := markReservedMetadata(msg.Metadata, msg.lifecycleReservationID)
	var token string
	var expiresAt time.Time
	if identity != nil {
		reservedMetadata = markReservedMetadataForIncarnation(reservedMetadata, incarnationID)
	}
	if msg.IsDurablePlanComment() {
		reservedMetadata, token, expiresAt = markReservedMetadataWithLease(
			reservedMetadata, incarnationID, time.Now(),
		)
	}
	reservedJSON, err := marshalMetadata(reservedMetadata)
	if err != nil {
		return nil, err
	}
	res, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE queued_messages SET metadata_json = ?
		WHERE id = ? AND session_id = ? AND metadata_json = ?
	`), reservedJSON, msg.ID, msg.SessionID, storedMetadataJSON)
	if err != nil {
		return nil, fmt.Errorf("mark delivery reservation in flight: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("mark delivery reservation rows affected: %w", err)
	}
	if affected == 0 {
		return nil, nil
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	msg.reservedDelivery = true
	msg.reservedLifecycleDelivery = lifecycle
	msg.reservationToken = token
	msg.reservationExpiresAt = expiresAt
	if identity != nil {
		msg.reservationIdentity = *identity
	}
	return msg, nil
}

func (r *sqliteRepository) reserveOrdinaryHead(
	ctx context.Context,
	tx *sqlx.Tx,
	msg *QueuedMessage,
) (*QueuedMessage, error) {
	if err := r.persistQueueDispatchClaimTx(ctx, tx, msg); err != nil {
		return nil, err
	}
	res, err := tx.ExecContext(ctx, r.db.Rebind(`
		DELETE FROM queued_messages WHERE id = ? AND session_id = ?
	`), msg.ID, msg.SessionID)
	if err != nil {
		return nil, fmt.Errorf("delete reserved ordinary head: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("delete reserved ordinary head rows affected: %w", err)
	}
	if affected == 0 {
		return nil, nil
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return msg, nil
}

// AcknowledgeReserved removes only the exact lifecycle reservation accepted by
// the executor. A newer retry with the same queue entry ID must survive.
func (r *sqliteRepository) AcknowledgeReserved(ctx context.Context, msg *QueuedMessage) error {
	unlock := r.withSessionLock(msg.SessionID)
	defer unlock()

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin acknowledge tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockSessionTx(ctx, tx, msg.SessionID); err != nil {
		return err
	}
	var storedMetadataJSON string
	err = tx.GetContext(ctx, &storedMetadataJSON, r.db.Rebind(`
		SELECT metadata_json FROM queued_messages WHERE id = ? AND session_id = ?
	`), msg.ID, msg.SessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrEntryNotFound
	}
	if err != nil {
		return fmt.Errorf("read reserved lifecycle entry: %w", err)
	}
	storedMetadata := make(map[string]interface{})
	if storedMetadataJSON != "" && storedMetadataJSON != "{}" {
		if err := json.Unmarshal([]byte(storedMetadataJSON), &storedMetadata); err != nil {
			return fmt.Errorf("unmarshal reserved lifecycle metadata: %w", err)
		}
	}
	storedReservationID, _ := storedMetadata[metadataLifecycleReservationID].(string)
	if msg.lifecycleReservationID == "" || storedReservationID != msg.lifecycleReservationID {
		return ErrLifecycleReservationChanged
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		DELETE FROM queued_messages
		WHERE id = ? AND session_id = ? AND metadata_json = ?
	`), msg.ID, msg.SessionID, storedMetadataJSON)
	if err != nil {
		return fmt.Errorf("acknowledge queued: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return ErrLifecycleReservationChanged
	}
	return tx.Commit()
}

func (r *sqliteRepository) AcknowledgeByID(ctx context.Context, sessionID, entryID string) error {
	unlock := r.withSessionLock(sessionID)
	defer unlock()
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin acknowledge-by-id tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockSessionTx(ctx, tx, sessionID); err != nil {
		return err
	}
	var metadataJSON string
	err = tx.GetContext(ctx, &metadataJSON, r.db.Rebind(`
		SELECT metadata_json FROM queued_messages WHERE id = ? AND session_id = ?
	`), entryID, sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrEntryNotFound
	}
	if err != nil {
		return fmt.Errorf("read acknowledge-by-id entry: %w", err)
	}
	reserved, err := isReservedMetadataJSON(metadataJSON)
	if err != nil {
		return err
	}
	if !reserved {
		return ErrEntryNotFound
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		DELETE FROM queued_messages WHERE id = ? AND session_id = ? AND metadata_json = ?
	`), entryID, sessionID, metadataJSON)
	if err != nil {
		return fmt.Errorf("acknowledge-by-id: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return ErrEntryNotFound
	}
	return tx.Commit()
}

func (r *sqliteRepository) AcknowledgeByIDForSession(
	ctx context.Context,
	identity QueueSessionIdentity,
	reserved *QueuedMessage,
) error {
	if reserved == nil {
		return ErrEntryNotFound
	}
	unlock := r.withSessionLock(identity.SessionID)
	defer unlock()

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin identity-bound acknowledge tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockSessionTx(ctx, tx, identity.SessionID); err != nil {
		return err
	}
	if err := r.validateSessionIdentityTx(ctx, tx, identity); err != nil {
		return err
	}
	var metadataJSON string
	err = tx.GetContext(ctx, &metadataJSON, r.db.Rebind(`
		SELECT metadata_json FROM queued_messages WHERE id = ? AND session_id = ?
	`), reserved.ID, identity.SessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrEntryNotFound
	}
	if err != nil {
		return fmt.Errorf("read identity-bound lifecycle reservation: %w", err)
	}
	reservationIncarnation, isReserved, err := lifecycleReservationFromMetadataJSON(metadataJSON)
	if err != nil {
		return err
	}
	metadata := make(map[string]interface{})
	if metadataJSON != "" && metadataJSON != "{}" {
		if err := json.Unmarshal([]byte(metadataJSON), &metadata); err != nil {
			return fmt.Errorf("unmarshal identity-bound reservation: %w", err)
		}
	}
	if !isReserved || reservationIncarnation != identity.SessionIncarnationID ||
		!reserved.reservationMatches(metadata) {
		return ErrEntryNotFound
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		DELETE FROM queued_messages
		WHERE id = ? AND session_id = ? AND metadata_json = ?
	`), reserved.ID, identity.SessionID, metadataJSON)
	if err != nil {
		return fmt.Errorf("acknowledge identity-bound queued message: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrEntryNotFound
	}
	return tx.Commit()
}

func (r *sqliteRepository) MarkDeliveryAttemptedForSession(
	ctx context.Context,
	identity QueueSessionIdentity,
	messages []QueuedMessage,
) error {
	if len(messages) == 0 {
		return nil
	}
	unlock := r.withSessionLock(identity.SessionID)
	defer unlock()
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delivery-attempt tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.guardActiveTaskTx(ctx, tx, identity.TaskID); err != nil {
		return err
	}
	if err := r.lockSessionTx(ctx, tx, identity.SessionID); err != nil {
		return err
	}
	if err := r.validateSessionIdentityTx(ctx, tx, identity); err != nil {
		return err
	}
	seen := make(map[string]struct{}, len(messages))
	for index := range messages {
		candidate := &messages[index]
		if err := validateDeliveryAttemptCandidate(candidate, identity); err != nil {
			return err
		}
		if _, duplicate := seen[candidate.ID]; duplicate {
			return ErrQueueChanged
		}
		seen[candidate.ID] = struct{}{}
		if err := r.markDeliveryAttemptedTx(ctx, tx, identity, candidate); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func validateDeliveryAttemptCandidate(candidate *QueuedMessage, identity QueueSessionIdentity) error {
	if candidate == nil || candidate.ID == "" || candidate.SessionID != identity.SessionID ||
		candidate.TaskID != identity.TaskID ||
		(!candidate.IsDurablePlanComment() && !isManagedInputQueueEntry(candidate)) {
		return ErrEntryNotFound
	}
	return nil
}

func (r *sqliteRepository) markDeliveryAttemptedTx(
	ctx context.Context,
	tx *sqlx.Tx,
	identity QueueSessionIdentity,
	candidate *QueuedMessage,
) error {
	var metadataJSON string
	if err := tx.GetContext(ctx, &metadataJSON, r.db.Rebind(`
		SELECT metadata_json FROM queued_messages WHERE id = ? AND session_id = ?
	`), candidate.ID, identity.SessionID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrEntryNotFound
		}
		return fmt.Errorf("read delivery-attempt receipt: %w", err)
	}
	metadata := make(map[string]interface{})
	if metadataJSON != "" && metadataJSON != "{}" {
		if err := json.Unmarshal([]byte(metadataJSON), &metadata); err != nil {
			return fmt.Errorf("unmarshal delivery-attempt receipt: %w", err)
		}
	}
	reserved, _ := metadata[MetadataLifecycleReserved].(bool)
	if !reserved || lifecycleReservationIncarnation(metadata) != identity.SessionIncarnationID ||
		!candidate.reservationMatches(metadata) {
		return ErrEntryNotFound
	}
	metadata[MetadataDeliveryAttempted] = true
	metadata[metadataUserMessageRecorded] = true
	updatedJSON, err := marshalMetadata(metadata)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE queued_messages SET metadata_json = ?
		WHERE id = ? AND session_id = ? AND metadata_json = ?
	`), updatedJSON, candidate.ID, identity.SessionID, metadataJSON)
	if err != nil {
		return fmt.Errorf("mark delivery attempted: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return ErrEntryNotFound
	}
	return nil
}

func (r *sqliteRepository) ReleaseDeliveryReservationForSession(
	ctx context.Context,
	identity QueueSessionIdentity,
	reserved *QueuedMessage,
) error {
	if reserved == nil {
		return ErrEntryNotFound
	}
	unlock := r.withSessionLock(identity.SessionID)
	defer unlock()

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin release delivery reservation tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockSessionTx(ctx, tx, identity.SessionID); err != nil {
		return err
	}
	if err := r.validateSessionIdentityTx(ctx, tx, identity); err != nil {
		return err
	}
	var metadataJSON, queuedBy string
	err = tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT metadata_json, queued_by FROM queued_messages WHERE id = ? AND session_id = ?
	`), reserved.ID, identity.SessionID).Scan(&metadataJSON, &queuedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrEntryNotFound
	}
	if err != nil {
		return fmt.Errorf("read delivery reservation: %w", err)
	}
	metadata := make(map[string]interface{})
	if metadataJSON != "" && metadataJSON != "{}" {
		if err := json.Unmarshal([]byte(metadataJSON), &metadata); err != nil {
			return fmt.Errorf("unmarshal delivery reservation metadata: %w", err)
		}
	}
	if isReserved, _ := metadata[MetadataLifecycleReserved].(bool); !isReserved ||
		metadata[MetadataDeliveryAttempted] == true ||
		lifecycleReservationIncarnation(metadata) != identity.SessionIncarnationID ||
		!reserved.reservationMatches(metadata) {
		return ErrEntryNotFound
	}
	successor, err := r.findPendingCoalescedSuccessor(
		ctx,
		tx,
		identity.SessionID,
		queuedBy,
		metadata,
	)
	if err != nil {
		return err
	}
	if err := r.releaseReservedQueueRowTx(
		ctx,
		tx,
		identity.SessionID,
		reserved.ID,
		metadataJSON,
		metadata,
		successor != nil,
	); err != nil {
		return fmt.Errorf("release delivery reservation: %w", err)
	}
	return tx.Commit()
}
func (r *sqliteRepository) DiscardLifecycleReservation(
	ctx context.Context,
	identity QueueSessionIdentity,
	reserved *QueuedMessage,
) error {
	if reserved == nil {
		return ErrEntryNotFound
	}
	unlock := r.withSessionLock(identity.SessionID)
	defer unlock()

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin discard lifecycle reservation tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockSessionTx(ctx, tx, identity.SessionID); err != nil {
		return err
	}
	var metadataJSON string
	err = tx.GetContext(ctx, &metadataJSON, r.db.Rebind(`
		SELECT metadata_json FROM queued_messages WHERE id = ? AND session_id = ?
	`), reserved.ID, identity.SessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrEntryNotFound
	}
	if err != nil {
		return fmt.Errorf("read lifecycle reservation: %w", err)
	}
	reservationIncarnation, isReserved, err := lifecycleReservationFromMetadataJSON(metadataJSON)
	if err != nil {
		return err
	}
	metadata := make(map[string]interface{})
	if metadataJSON != "" && metadataJSON != "{}" {
		if err := json.Unmarshal([]byte(metadataJSON), &metadata); err != nil {
			return fmt.Errorf("unmarshal lifecycle reservation: %w", err)
		}
	}
	if !isReserved || reservationIncarnation != identity.SessionIncarnationID ||
		!reserved.reservationMatches(metadata) {
		return ErrEntryNotFound
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		DELETE FROM queued_messages
		WHERE id = ? AND session_id = ? AND metadata_json = ?
	`), reserved.ID, identity.SessionID, metadataJSON)
	if err != nil {
		return fmt.Errorf("discard lifecycle reservation: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrEntryNotFound
	}
	return tx.Commit()
}

// TakeByID atomically returns and deletes the entry identified by entryID,
// regardless of its FIFO position. Mirrors TakeHead's race handling: if a
// concurrent take already removed the row between the SELECT and DELETE,
// RowsAffected()==0 is treated as "already taken" (nil, nil) rather than an
// error, so two racing takers can never both dispatch the same entry. The
// DELETE is also scoped by session_id (not just id) so a concurrent
// TransferSession that reassigns this row to a different session between
// the SELECT and DELETE can't have it removed out from under the new
// session — same session-scope invariant DeleteByID/UpdateContent enforce.
func (r *sqliteRepository) TakeByID(ctx context.Context, sessionID, entryID string) (*QueuedMessage, error) {
	return r.takeByID(ctx, nil, sessionID, entryID)
}

func (r *sqliteRepository) TakeByIDForSession(
	ctx context.Context,
	identity QueueSessionIdentity,
	entryID string,
) (*QueuedMessage, error) {
	return r.takeByID(ctx, &identity, identity.SessionID, entryID)
}

func (r *sqliteRepository) takeByID(
	ctx context.Context,
	identity *QueueSessionIdentity,
	sessionID, entryID string,
) (*QueuedMessage, error) {
	unlock := r.withSessionLock(sessionID)
	defer unlock()
	if err := r.ensureQueueDispatchRecoverySchema(ctx); err != nil {
		return nil, err
	}

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin take tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var taskID string
	if identity != nil {
		taskID = identity.TaskID
	} else if r.tasksTablePresent && r.queuedMessagesTaskIDPresent {
		if err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT task_id FROM queued_messages WHERE id = ? AND session_id = ?`), entryID, sessionID).Scan(&taskID); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("resolve task before queue take by id: %w", err)
		}
	}
	if taskID != "" {
		if err := r.guardActiveTaskTx(ctx, tx, taskID); err != nil {
			return nil, err
		}
	}
	if err := r.lockSessionTx(ctx, tx, sessionID); err != nil {
		return nil, err
	}
	if err := r.validateOptionalSessionIdentityTx(ctx, tx, identity); err != nil {
		return nil, err
	}
	if taskID != "" {
		if err := r.guardSessionTx(ctx, tx, sessionID, taskID); err != nil {
			return nil, err
		}
	}

	row := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT id, session_id, task_id, position, content, model, plan_mode,
		       attachments_json, metadata_json, queued_at, queued_by
		FROM queued_messages
		WHERE id = ? AND session_id = ?
	`), entryID, sessionID)
	msg, err := scanQueuedRow(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("take by id: %w", err)
	}
	staleFence, err := r.taskManagementFenceIsStaleTx(ctx, tx, msg.ID, msg.TaskID)
	if err != nil {
		return nil, err
	}
	if staleFence {
		if _, err := tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM queued_messages WHERE id = ? AND session_id = ?`), msg.ID, sessionID); err != nil {
			return nil, fmt.Errorf("discard stale manager queue entry: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return nil, nil
	}
	blocked, err := r.editLeaseBlocksEntryTx(ctx, tx, sessionID, entryID)
	if err != nil {
		return nil, err
	}
	if blocked {
		return nil, ErrEditConflict
	}
	if err := r.captureReservationGenerationsTx(ctx, tx, msg); err != nil {
		return nil, err
	}
	if !msg.IsDurableLifecycle() {
		if err := r.persistQueueDispatchClaimTx(ctx, tx, msg); err != nil {
			return nil, err
		}
	}
	res, err := tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM queued_messages WHERE id = ? AND session_id = ?`), msg.ID, sessionID)
	if err != nil {
		return nil, fmt.Errorf("delete by id: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("delete by id rows affected: %w", err)
	}
	if affected == 0 {
		return nil, nil
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return msg, nil
}

func lifecycleGenerationsForSourcesTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	sources []QueuedMessage,
) (map[string]int64, error) {
	generations := make(map[string]int64)
	for _, source := range sources {
		if source.TaskID == "" {
			continue
		}
		generation, err := lifecycleGenerationInTx(ctx, tx, db, source.TaskID)
		if err != nil {
			return nil, err
		}
		generations[source.TaskID] = generation
	}
	return generations, nil
}

// ClaimSendNow atomically claims the exact ordered source snapshot for a send-now dispatch.
func (r *sqliteRepository) ClaimSendNow(ctx context.Context, sessionID string, expected []QueuedMessage) (*SendNowClaim, error) {
	return r.claimSendNow(ctx, nil, sessionID, expected, false)
}

func (r *sqliteRepository) ClaimSendNowForSession(ctx context.Context, identity QueueSessionIdentity, expected []QueuedMessage) (*SendNowClaim, error) {
	return r.claimSendNow(ctx, &identity, identity.SessionID, expected, false)
}

func (r *sqliteRepository) ClaimSendNowForSessionPreservingAutoRun(
	ctx context.Context,
	identity QueueSessionIdentity,
	expected []QueuedMessage,
) (*SendNowClaim, error) {
	return r.claimSendNow(ctx, &identity, identity.SessionID, expected, true)
}

func queueSessionIdentityValue(identity *QueueSessionIdentity) QueueSessionIdentity {
	if identity == nil {
		return QueueSessionIdentity{}
	}
	return *identity
}

func (r *sqliteRepository) claimSendNow(
	ctx context.Context,
	identity *QueueSessionIdentity,
	sessionID string,
	expected []QueuedMessage,
	preserveAutoRun bool,
) (*SendNowClaim, error) {
	if len(expected) == 0 {
		return nil, ErrSendNowEmpty
	}
	if err := r.ensureSendNowClaimRecoverySchema(ctx); err != nil {
		return nil, err
	}
	unlock := r.withSessionLock(sessionID)
	defer unlock()

	requested, err := requestedSendNowIDs(expected)
	if err != nil {
		return nil, err
	}

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin send-now claim tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.guardOptionalActiveTaskTx(ctx, tx, identity); err != nil {
		return nil, err
	}
	if err := r.lockSessionTx(ctx, tx, sessionID); err != nil {
		return nil, err
	}
	if err := r.validateOptionalSessionIdentityTx(ctx, tx, identity); err != nil {
		return nil, err
	}

	claim, storedByID, err := r.buildSendNowClaimTx(ctx, tx, identity, sessionID, requested, expected)
	if err != nil {
		return nil, err
	}
	if err := r.applySQLiteSendNowClaim(ctx, tx, identity, sessionID, claim.Sources, storedByID); err != nil {
		return nil, err
	}
	if !preserveAutoRun {
		if err := r.setAutoRunTx(ctx, tx, identity, sessionID, true); err != nil {
			return nil, err
		}
	}
	operationGeneration, err := incrementSendNowGenerationTx(ctx, tx, r.db, sessionID)
	if err != nil {
		return nil, err
	}
	claim.OperationGeneration = operationGeneration
	claim.SessionGeneration = operationGeneration
	if err := r.persistSendNowClaimTx(ctx, tx, claim); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return claim, nil
}

func (r *sqliteRepository) buildSendNowClaimTx(
	ctx context.Context,
	tx *sqlx.Tx,
	identity *QueueSessionIdentity,
	sessionID string,
	requested map[string]struct{},
	expected []QueuedMessage,
) (*SendNowClaim, map[string]storedQueueEntry, error) {
	ordered, storedByID, err := r.listOrderedStoredSessionEntries(ctx, tx, sessionID)
	if err != nil {
		return nil, nil, err
	}
	sources, err := selectSQLiteSendNowSources(ordered, storedByID, requested, expected)
	if err != nil {
		return nil, nil, err
	}
	for _, source := range sources {
		blocked, err := r.editLeaseBlocksEntryTx(ctx, tx, sessionID, source.ID)
		if err != nil {
			return nil, nil, err
		}
		if blocked {
			return nil, nil, ErrEditConflict
		}
	}
	claimIdentity := queueSessionIdentityValue(identity)
	bindSendNowDeliveryReservations(sources, claimIdentity)
	envelope, err := BuildSendNowEnvelope(sources)
	if err != nil {
		return nil, nil, err
	}
	sessionGeneration, err := r.getSendNowGenerationTx(ctx, tx, sessionID)
	if err != nil {
		return nil, nil, err
	}
	generations, err := lifecycleGenerationsForSourcesTx(ctx, tx, r.db, sources)
	if err != nil {
		return nil, nil, err
	}
	claim := &SendNowClaim{
		ClaimID:           uuid.NewString(),
		Identity:          claimIdentity,
		Sources:           sources,
		Dispatch:          *envelope,
		SourceGenerations: generations,
		SessionGeneration: sessionGeneration,
	}
	claim.setDeliverySubmission(DeliveryProtocolPending, "send-now:"+claim.ClaimID, "")
	return claim, storedByID, nil
}

const sendNowRestoreAction = "restore"

// RestoreSendNowClaim puts every claimed source back at its original position.
func (r *sqliteRepository) RestoreSendNowClaim(ctx context.Context, claim *SendNowClaim) error {
	tx, sessionID, unlock, err := r.beginSendNowClaimTx(ctx, claim, sendNowRestoreAction)
	if err != nil {
		return err
	}
	defer unlock()
	defer func() { _ = tx.Rollback() }()
	stored, err := r.listStoredSessionEntries(ctx, tx, sessionID)
	if err != nil {
		return err
	}
	sessionGeneration, err := r.getSendNowGenerationTx(ctx, tx, sessionID)
	if err != nil {
		return err
	}
	sessionChanged := claim.SessionGeneration != sessionGeneration
	generations := make(map[string]int64)
	for _, source := range claim.Sources {
		if source.TaskID == "" {
			continue
		}
		generation, generationErr := lifecycleGenerationInTx(ctx, tx, r.db, source.TaskID)
		if generationErr != nil {
			return generationErr
		}
		generations[source.TaskID] = generation
	}
	if sessionChanged && !sendNowClaimSourcesAllInvalidated(claim, generations) {
		return ErrSendNowClaimChanged
	}
	if err := validateSQLiteSendNowRestore(claim, sessionID, stored, generations); err != nil {
		return err
	}

	for _, source := range claim.Sources {
		if sendNowSourceGenerationChanged(claim, source, generations[source.TaskID]) {
			continue
		}
		if err := r.restoreSQLiteSendNowSource(ctx, tx, sessionID, source, stored); err != nil {
			return err
		}
	}
	if claim.ClaimID != "" {
		if err := r.deleteSendNowClaimTx(ctx, tx, sessionID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// AcknowledgeSendNowClaim removes every durable source after the replacement prompt is accepted.
func (r *sqliteRepository) AcknowledgeSendNowClaim(ctx context.Context, claim *SendNowClaim) error {
	if claim != nil && claim.ClaimID == "" {
		return ErrSendNowClaimChanged
	}
	tx, sessionID, unlock, err := r.beginSendNowClaimTx(ctx, claim, "acknowledge")
	if err != nil {
		return err
	}
	defer unlock()
	defer func() { _ = tx.Rollback() }()
	stored, err := r.listStoredSessionEntries(ctx, tx, sessionID)
	if err != nil {
		return err
	}
	sessionGeneration, err := r.getSendNowGenerationTx(ctx, tx, sessionID)
	if err != nil {
		return err
	}
	sessionChanged := claim.SessionGeneration != sessionGeneration
	generations := make(map[string]int64)
	for _, source := range claim.Sources {
		if source.TaskID == "" {
			continue
		}
		generation, generationErr := lifecycleGenerationInTx(ctx, tx, r.db, source.TaskID)
		if generationErr != nil {
			return generationErr
		}
		generations[source.TaskID] = generation
	}
	if sessionChanged && !sendNowClaimSourcesAllInvalidated(claim, generations) {
		if claim.ClaimID != "" {
			if err := r.deleteExactSendNowClaimTx(ctx, tx, sessionID, claim.ClaimID); err != nil {
				return err
			}
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		return ErrSendNowClaimChanged
	}
	if err := validateSQLiteSendNowAcknowledge(claim, sessionID, stored, generations); err != nil {
		return err
	}
	for _, source := range claim.Sources {
		if sendNowSourceGenerationChanged(claim, source, generations[source.TaskID]) {
			continue
		}
		if err := r.acknowledgeSQLiteSendNowSource(ctx, tx, sessionID, source, stored); err != nil {
			return err
		}
	}
	if claim.ClaimID != "" {
		if err := r.deleteExactSendNowClaimTx(ctx, tx, sessionID, claim.ClaimID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// beginSendNowClaimTx starts the claim transaction and takes the per-session lock.
//
//nolint:nestif // Claim fencing must keep the transaction and unlock paths paired.
func (r *sqliteRepository) beginSendNowClaimTx(
	ctx context.Context,
	claim *SendNowClaim,
	action string,
) (*sqlx.Tx, string, func(), error) {
	if claim == nil || len(claim.Sources) == 0 {
		return nil, "", nil, ErrSendNowEmpty
	}
	sessionID := claim.Sources[0].SessionID
	unlock := r.withSessionLock(sessionID)
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		unlock()
		return nil, "", nil, fmt.Errorf("begin send-now %s tx: %w", action, err)
	}
	if err := r.lockSessionTx(ctx, tx, sessionID); err != nil {
		// Roll back the started transaction: callers register
		// `defer tx.Rollback()` only after this function succeeds, so an
		// abandoned tx would keep the pooled connection inside an open
		// transaction.
		_ = tx.Rollback()
		unlock()
		return nil, "", nil, err
	}
	if claim.ClaimID != "" {
		var currentClaimID string
		err := tx.QueryRowxContext(ctx, r.db.Rebind(`
			SELECT claim_id FROM queue_send_now_claims WHERE session_id = ?
		`), sessionID).Scan(&currentClaimID)
		if errors.Is(err, sql.ErrNoRows) && action == sendNowRestoreAction {
			var movedSessionID string
			movedErr := tx.QueryRowxContext(ctx, r.db.Rebind(`
				SELECT session_id FROM queue_send_now_claims WHERE claim_id = ?
			`), claim.ClaimID).Scan(&movedSessionID)
			if movedErr == nil || !errors.Is(movedErr, sql.ErrNoRows) {
				_ = tx.Rollback()
				unlock()
				if movedErr != nil {
					return nil, "", nil, fmt.Errorf("validate transferred send-now %s claim: %w", action, movedErr)
				}
				return nil, "", nil, ErrSendNowClaimChanged
			}
		}
		if errors.Is(err, sql.ErrNoRows) && action != sendNowRestoreAction {
			_ = tx.Rollback()
			unlock()
			return nil, "", nil, ErrSendNowClaimChanged
		}
		if err == nil && currentClaimID != claim.ClaimID {
			_ = tx.Rollback()
			unlock()
			return nil, "", nil, ErrSendNowClaimChanged
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			_ = tx.Rollback()
			unlock()
			return nil, "", nil, fmt.Errorf("validate send-now %s claim: %w", action, err)
		}
	}
	// A task purge deletes the durable claim row along with its source rows.
	// Restore validates the session and task generations below, so it can
	// distinguish that destructive invalidation from an unrelated claim race.
	if claim.Identity.SessionIncarnationID != "" {
		if err := r.validateSessionIdentityTx(ctx, tx, claim.Identity); err != nil {
			_ = tx.Rollback()
			unlock()
			return nil, "", nil, err
		}
	}
	if claim.OperationGeneration > 0 {
		var operationGeneration int64
		err = tx.GetContext(ctx, &operationGeneration, r.db.Rebind(`
			SELECT send_now_generation
			  FROM queue_session_state
			 WHERE session_id = ?
		`), sessionID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			_ = tx.Rollback()
			unlock()
			return nil, "", nil, fmt.Errorf("validate send-now generation: %w", err)
		}
		if errors.Is(err, sql.ErrNoRows) || operationGeneration != claim.OperationGeneration {
			if err == nil {
				if deleteErr := r.deleteExactSendNowClaimTx(ctx, tx, sessionID, claim.ClaimID); deleteErr != nil {
					_ = tx.Rollback()
					unlock()
					return nil, "", nil, deleteErr
				}
				if commitErr := tx.Commit(); commitErr != nil {
					unlock()
					return nil, "", nil, commitErr
				}
				unlock()
				return nil, "", nil, ErrSendNowClaimChanged
			}
			_ = tx.Rollback()
			unlock()
			return nil, "", nil, ErrSendNowClaimChanged
		}
	}
	return tx, sessionID, unlock, nil
}

func incrementSendNowGenerationTx(
	ctx context.Context,
	tx *sqlx.Tx,
	db *sqlx.DB,
	sessionID string,
) (int64, error) {
	if _, err := tx.ExecContext(ctx, db.Rebind(`
		UPDATE queue_session_state
		   SET send_now_generation = send_now_generation + 1
		 WHERE session_id = ?
	`), sessionID); err != nil {
		return 0, fmt.Errorf("advance send-now generation: %w", err)
	}
	var generation int64
	if err := tx.GetContext(ctx, &generation, db.Rebind(`
		SELECT send_now_generation
		  FROM queue_session_state
		 WHERE session_id = ?
	`), sessionID); err != nil {
		return 0, fmt.Errorf("read send-now generation: %w", err)
	}
	return generation, nil
}

type storedQueueEntry struct {
	message         *QueuedMessage
	raw             string
	attachmentsJSON string
}

// listStoredSessionEntries reads a session's entries by id inside a transaction.
func (r *sqliteRepository) listStoredSessionEntries(ctx context.Context, tx *sqlx.Tx, sessionID string) (map[string]storedQueueEntry, error) {
	_, entries, err := r.listOrderedStoredSessionEntries(ctx, tx, sessionID)
	return entries, err
}

// listOrderedStoredSessionEntries reads a session's entries ordered by position, plus an id index.
func (r *sqliteRepository) listOrderedStoredSessionEntries(ctx context.Context, tx *sqlx.Tx, sessionID string) ([]storedQueueEntry, map[string]storedQueueEntry, error) {
	rows, err := tx.QueryxContext(ctx, r.db.Rebind(`
		SELECT id, session_id, task_id, position, content, model, plan_mode,
		       attachments_json, metadata_json, queued_at, queued_by
		FROM queued_messages
		WHERE session_id = ?
		ORDER BY position ASC, id ASC
	`), sessionID)
	if err != nil {
		return nil, nil, fmt.Errorf("list stored send-now entries: %w", err)
	}
	defer func() { _ = rows.Close() }()
	ordered := make([]storedQueueEntry, 0)
	entries := make(map[string]storedQueueEntry)
	for rows.Next() {
		message, raw, scanErr := scanQueuedRowWithMetadataJSON(rows)
		if scanErr != nil {
			return nil, nil, scanErr
		}
		attachmentsJSON, marshalErr := marshalAttachments(message.Attachments)
		if marshalErr != nil {
			return nil, nil, marshalErr
		}
		entry := storedQueueEntry{message: message, raw: raw, attachmentsJSON: attachmentsJSON}
		ordered = append(ordered, entry)
		entries[message.ID] = entry
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	return ordered, entries, nil
}

// selectSQLiteSendNowSources picks the requested sources in FIFO order and validates them against the expected snapshot.
func selectSQLiteSendNowSources(
	ordered []storedQueueEntry,
	byID map[string]storedQueueEntry,
	requested map[string]struct{},
	expected []QueuedMessage,
) ([]QueuedMessage, error) {
	for _, expectedEntry := range expected {
		entryID := expectedEntry.ID
		entry, ok := byID[entryID]
		if !ok {
			return nil, ErrSendNowClaimChanged
		}
		if entry.message.IsReservedInFlight() {
			return nil, ErrSendNowReservationConflict
		}
	}

	selected := make([]*QueuedMessage, 0, len(expected))
	for _, entry := range ordered {
		if _, ok := requested[entry.message.ID]; ok {
			selected = append(selected, entry.message)
		}
	}
	if len(selected) != len(expected) {
		return nil, ErrSendNowClaimChanged
	}
	if err := validateSendNowSnapshot(selected, expected); err != nil {
		return nil, err
	}
	return cloneSendNowSources(selected), nil
}

// applySQLiteSendNowClaim removes or reserves every claimed source inside the transaction.
func (r *sqliteRepository) applySQLiteSendNowClaim(
	ctx context.Context,
	tx *sqlx.Tx,
	identity *QueueSessionIdentity,
	sessionID string,
	sources []QueuedMessage,
	storedByID map[string]storedQueueEntry,
) error {
	for index := range sources {
		source := &sources[index]
		storedEntry := storedByID[source.ID]
		if source.IsDurableDelivery() {
			if err := r.reserveSQLiteSendNowSource(ctx, tx, identity, sessionID, source, storedEntry); err != nil {
				return err
			}
			continue
		}
		if err := r.removeSQLiteSendNowSource(ctx, tx, sessionID, *source, storedEntry); err != nil {
			return err
		}
	}
	return nil
}

// reserveSQLiteSendNowSource marks a durable lifecycle source as in flight.
func (r *sqliteRepository) reserveSQLiteSendNowSource(
	ctx context.Context,
	tx *sqlx.Tx,
	identity *QueueSessionIdentity,
	sessionID string,
	source *QueuedMessage,
	stored storedQueueEntry,
) error {
	incarnationID := ""
	if identity != nil {
		incarnationID = identity.SessionIncarnationID
	}
	source.lifecycleReservationID = uuid.NewString()
	metadata := markReservedMetadata(source.Metadata, source.lifecycleReservationID)
	var token string
	var expiresAt time.Time
	if identity != nil {
		metadata = markReservedMetadataForIncarnation(metadata, incarnationID)
	}
	if source.IsDurablePlanComment() {
		metadata, token, expiresAt = markReservedMetadataWithLease(
			metadata, incarnationID, time.Now(),
		)
	}
	metadataJSON, err := marshalMetadata(metadata)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE queued_messages SET metadata_json = ?
		WHERE id = ? AND session_id = ? AND metadata_json = ?
	`), metadataJSON, source.ID, sessionID, stored.raw)
	if err != nil {
		return fmt.Errorf("reserve send-now lifecycle entry: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return ErrSendNowClaimChanged
	}
	source.reservationToken = token
	source.reservationExpiresAt = expiresAt
	return nil
}

// removeSQLiteSendNowSource deletes an ordinary source, failing when its stored content changed.
func (r *sqliteRepository) removeSQLiteSendNowSource(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID string,
	source QueuedMessage,
	stored storedQueueEntry,
) error {
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		DELETE FROM queued_messages
		WHERE id = ? AND session_id = ? AND content = ? AND attachments_json = ? AND metadata_json = ?
	`), source.ID, sessionID, source.Content, stored.attachmentsJSON, stored.raw)
	if err != nil {
		return fmt.Errorf("remove send-now entry: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return ErrSendNowClaimChanged
	}
	return nil
}

// validateSQLiteSendNowRestore verifies stored entries still match the claim before restoring.
func validateSQLiteSendNowRestore(
	claim *SendNowClaim,
	sessionID string,
	stored map[string]storedQueueEntry,
	generations map[string]int64,
) error {
	for _, source := range claim.Sources {
		if source.SessionID != sessionID {
			return ErrSendNowClaimChanged
		}
		if sendNowSourceGenerationChanged(claim, source, generations[source.TaskID]) {
			continue
		}
		entry, ok := stored[source.ID]
		if !ok {
			if source.IsDurableDelivery() {
				return ErrSendNowClaimChanged
			}
			continue
		}
		if source.IsDurableDelivery() &&
			(entry.message.IsDeliveryAttempted() || !source.reservationMatches(entry.message.Metadata)) {
			return ErrSendNowClaimChanged
		}
		if entry.message.IsReservedInFlight() && !source.IsDurableDelivery() {
			return ErrSendNowClaimChanged
		}
	}
	return nil
}

// restoreSQLiteSendNowSource reinserts or unmarks a claimed source at its original position.
func (r *sqliteRepository) restoreSQLiteSendNowSource(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID string,
	source QueuedMessage,
	stored map[string]storedQueueEntry,
) error {
	entry, ok := stored[source.ID]
	if !ok {
		return r.insertSQLiteSendNowSource(ctx, tx, source)
	}
	if !source.IsDurableDelivery() || !entry.message.IsReservedInFlight() {
		return nil
	}
	metadataJSON, err := marshalMetadata(restoreSendNowMetadata(entry.message.Metadata, source.Metadata))
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE queued_messages SET metadata_json = ?
		WHERE id = ? AND session_id = ? AND metadata_json = ?
	`), metadataJSON, source.ID, sessionID, entry.raw)
	if err != nil {
		return fmt.Errorf("clear send-now lifecycle reservation: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return ErrSendNowClaimChanged
	}
	return nil
}

// insertSQLiteSendNowSource reinserts a restored source row.
func (r *sqliteRepository) insertSQLiteSendNowSource(ctx context.Context, tx *sqlx.Tx, source QueuedMessage) error {
	attachmentsJSON, err := marshalAttachments(source.Attachments)
	if err != nil {
		return err
	}
	if err := r.bumpQueuePositionTx(ctx, tx, source.SessionID, source.Position); err != nil {
		return err
	}
	metadataJSON, err := marshalMetadata(clearReservedMetadata(source.Metadata))
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO queued_messages
			(id, session_id, task_id, position, content, model, plan_mode, attachments_json, metadata_json, queued_at, queued_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), source.ID, source.SessionID, source.TaskID, source.Position, source.Content, source.Model,
		boolToInt(source.PlanMode), attachmentsJSON, metadataJSON, source.QueuedAt, source.QueuedBy); err != nil {
		return fmt.Errorf("restore send-now entry: %w", err)
	}
	return nil
}

// validateSQLiteSendNowAcknowledge verifies every durable source is still reserved before acknowledgement.
func validateSQLiteSendNowAcknowledge(
	claim *SendNowClaim,
	sessionID string,
	stored map[string]storedQueueEntry,
	generations map[string]int64,
) error {
	for _, source := range claim.Sources {
		if source.SessionID != sessionID {
			return ErrSendNowClaimChanged
		}
		if sendNowSourceGenerationChanged(claim, source, generations[source.TaskID]) {
			continue
		}
		if !source.IsDurableDelivery() {
			continue
		}
		entry, ok := stored[source.ID]
		if !ok || !entry.message.IsReservedInFlight() || !source.reservationMatches(entry.message.Metadata) {
			return ErrSendNowClaimChanged
		}
	}
	return nil
}

// acknowledgeSQLiteSendNowSource deletes a reserved durable source row.
func (r *sqliteRepository) acknowledgeSQLiteSendNowSource(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID string,
	source QueuedMessage,
	stored map[string]storedQueueEntry,
) error {
	if !source.IsDurableDelivery() {
		return nil
	}
	entry, ok := stored[source.ID]
	if !ok {
		return nil
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		DELETE FROM queued_messages WHERE id = ? AND session_id = ? AND metadata_json = ?
	`), source.ID, sessionID, entry.raw)
	if err != nil {
		return fmt.Errorf("acknowledge send-now lifecycle entry: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return ErrSendNowClaimChanged
	}
	return nil
}

func updatedQueueMetadataJSON(raw string, updates map[string]interface{}) (string, error) {
	var metadata map[string]interface{}
	if raw != "" && raw != "{}" {
		if err := json.Unmarshal([]byte(raw), &metadata); err != nil {
			return "", fmt.Errorf("unmarshal queued metadata: %w", err)
		}
	}
	return marshalMetadata(applyMetadataUpdates(metadata, updates))
}

func (r *sqliteRepository) updateQueuedEntryTx(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID, entryID, content, attachmentsJSON, metadataJSON, queuedBy string,
) error {
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE queued_messages
		SET content = ?, attachments_json = ?, metadata_json = ?
		WHERE id = ? AND session_id = ? AND queued_by = ? AND queued_by NOT IN (?, ?, ?)
	`), content, attachmentsJSON, metadataJSON, entryID, sessionID, queuedBy,
		QueuedByAgent, QueuedByWorkflow, QueuedByServer)
	if err != nil {
		return fmt.Errorf("update queued: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrEntryNotFound
	}
	return nil
}

// UpdateContent replaces the content of an entry owned by queuedBy.
func (r *sqliteRepository) UpdateContent(ctx context.Context, sessionID, entryID, content string, attachments []MessageAttachment, queuedBy string) error {
	return r.UpdateContentAndMetadata(ctx, sessionID, entryID, content, attachments, nil, queuedBy)
}

// UpdateContentAndMetadata replaces content and applies metadata updates to an entry owned by queuedBy.
func (r *sqliteRepository) UpdateContentAndMetadata(ctx context.Context, sessionID, entryID, content string, attachments []MessageAttachment, metadataUpdates map[string]interface{}, queuedBy string) error {
	return r.updateContentAndMetadataWithLease(ctx, sessionID, entryID, "", content, attachments, metadataUpdates, queuedBy)
}

func (r *sqliteRepository) UpdateContentAndMetadataForSession(ctx context.Context, identity QueueSessionIdentity, entryID, content string, attachments []MessageAttachment, metadataUpdates map[string]interface{}, queuedBy string) error {
	return r.updateContentAndMetadata(ctx, &identity, identity.SessionID, entryID, content, attachments, metadataUpdates, queuedBy, nil)
}

func (r *sqliteRepository) UpdateContentAndMetadataForSessionWithClaim(ctx context.Context, identity QueueSessionIdentity, entryID, content string, attachments []MessageAttachment, metadataUpdates map[string]interface{}, queuedBy string, claim QueueAttachmentClaim) error {
	return r.updateContentAndMetadata(ctx, &identity, identity.SessionID, entryID, content, attachments, metadataUpdates, queuedBy, &claim)
}

func (r *sqliteRepository) updateContentAndMetadata(ctx context.Context, identity *QueueSessionIdentity, sessionID, entryID, content string, attachments []MessageAttachment, metadataUpdates map[string]interface{}, queuedBy string, claim *QueueAttachmentClaim) error {
	if queuedBy == "" || IsReservedQueuedBy(queuedBy) {
		return ErrEntryNotFound
	}
	attachmentsJSON, err := marshalAttachments(attachments)
	if err != nil {
		return err
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin update queued tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.guardOptionalActiveTaskTx(ctx, tx, identity); err != nil {
		return err
	}
	// Content edits serialize with merges/folds on the same session: without
	// the cross-process session lock a merge's scan-to-write window could
	// silently overwrite a concurrent edit (the merge's affected-row check
	// only detects deletion, not stale content).
	if err := r.lockSessionTx(ctx, tx, sessionID); err != nil {
		return err
	}
	if err := r.validateOptionalSessionIdentityTx(ctx, tx, identity); err != nil {
		return err
	}
	var metadataJSON string
	query := `SELECT metadata_json FROM queued_messages WHERE id = ? AND session_id = ? AND queued_by = ? AND queued_by NOT IN (?, ?, ?)`
	if err := tx.GetContext(ctx, &metadataJSON, r.db.Rebind(query), entryID, sessionID, queuedBy, QueuedByAgent, QueuedByWorkflow, QueuedByServer); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrEntryNotFound
		}
		return fmt.Errorf("read queued metadata: %w", err)
	}
	reserved, err := isReservedMetadataJSON(metadataJSON)
	if err != nil {
		return err
	}
	if reserved {
		return ErrEntryNotFound
	}
	if err := claimOptionalMessageAttachmentsTx(ctx, tx, identity, claim, "", sessionID); err != nil {
		return err
	}
	metadataJSON, err = updatedQueueMetadataJSON(metadataJSON, metadataUpdates)
	if err != nil {
		return err
	}
	if err := r.updateQueuedEntryTx(ctx, tx, sessionID, entryID, content, attachmentsJSON, metadataJSON, queuedBy); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *sqliteRepository) authorizeQueueEditLeaseTx(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID, entryID, leaseID string,
) error {
	if leaseID == "" {
		blocked, err := r.editLeaseBlocksEntryTx(ctx, tx, sessionID, entryID)
		if err != nil {
			return err
		}
		if blocked {
			return ErrEditConflict
		}
		return nil
	}
	var authorized bool
	if err := tx.GetContext(ctx, &authorized, tx.Rebind(`
		SELECT EXISTS (
			SELECT 1 FROM queue_edit_leases
			WHERE session_id = ? AND entry_id = ? AND lease_id = ? AND expires_at > ?
		)
	`), sessionID, entryID, leaseID, time.Now().UTC()); err != nil {
		return fmt.Errorf("authorize queue edit lease: %w", err)
	}
	if !authorized {
		return ErrEditLeaseNotFound
	}
	return nil
}

func (r *sqliteRepository) updateContentAndMetadataTx(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID, entryID, content, queuedBy string,
	attachmentsJSON string,
	metadataUpdates map[string]interface{},
) error {
	var metadataJSON string
	query := `SELECT metadata_json FROM queued_messages WHERE id = ? AND session_id = ? AND queued_by = ? AND queued_by NOT IN (?, ?, ?)`
	if err := tx.GetContext(ctx, &metadataJSON, r.db.Rebind(query), entryID, sessionID, queuedBy, QueuedByAgent, QueuedByWorkflow, QueuedByServer); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrEntryNotFound
		}
		return fmt.Errorf("read queued metadata: %w", err)
	}
	var metadata map[string]interface{}
	if metadataJSON != "" && metadataJSON != "{}" {
		if err := json.Unmarshal([]byte(metadataJSON), &metadata); err != nil {
			return fmt.Errorf("unmarshal queued metadata: %w", err)
		}
	}
	metadataJSON, err := marshalMetadata(applyMetadataUpdates(metadata, metadataUpdates))
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, r.db.Rebind(`UPDATE queued_messages SET content = ?, attachments_json = ?, metadata_json = ?
		WHERE id = ? AND session_id = ? AND queued_by = ? AND queued_by NOT IN (?, ?, ?)`),
		content, attachmentsJSON, metadataJSON, entryID, sessionID, queuedBy, QueuedByAgent, QueuedByWorkflow, QueuedByServer)
	if err != nil {
		return fmt.Errorf("update queued: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrEntryNotFound
	}
	return tx.Commit()
}

func (r *sqliteRepository) updateContentAndMetadataWithLease(ctx context.Context, sessionID, entryID, leaseID, content string, attachments []MessageAttachment, metadataUpdates map[string]interface{}, queuedBy string) error {
	if queuedBy == "" || IsReservedQueuedBy(queuedBy) {
		return ErrEntryNotFound
	}
	if err := r.ensureEditLeaseSchema(ctx); err != nil {
		return err
	}
	attachmentsJSON, err := marshalAttachments(attachments)
	if err != nil {
		return err
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin update queued tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockSessionTx(ctx, tx, sessionID); err != nil {
		return err
	}
	if err := r.authorizeQueueEditLeaseTx(ctx, tx, sessionID, entryID, leaseID); err != nil {
		return err
	}
	return r.updateContentAndMetadataTx(
		ctx, tx, sessionID, entryID, content, queuedBy, attachmentsJSON, metadataUpdates,
	)
}

// MergeIntoAbove folds the source entry into the entry directly above it within
// the same session, updating the target row and deleting the source row in one
// transaction so a concurrent drain can never observe a half-merged queue.
// The per-session lock serializes against drains (TakeHead/ReserveHead/
// TakeByID) and the affected-row checks turn a lost write into an
// ErrEntryNotFound rollback rather than a silent content loss. See
// Repository.MergeIntoAbove for the merge rules and error mapping.
func (r *sqliteRepository) MergeIntoAbove(ctx context.Context, sessionID, sourceID, queuedBy string) (*QueuedMessage, error) {
	return r.mergeIntoAbove(ctx, nil, sessionID, sourceID, queuedBy)
}

func (r *sqliteRepository) MergeIntoAboveForSession(ctx context.Context, identity QueueSessionIdentity, sourceID, queuedBy string) (*QueuedMessage, error) {
	return r.mergeIntoAbove(ctx, &identity, identity.SessionID, sourceID, queuedBy)
}

func (r *sqliteRepository) mergeIntoAbove(ctx context.Context, identity *QueueSessionIdentity, sessionID, sourceID, queuedBy string) (*QueuedMessage, error) {
	unlock := r.withSessionLock(sessionID)
	defer unlock()

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin merge tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.guardOptionalActiveTaskTx(ctx, tx, identity); err != nil {
		return nil, err
	}
	if err := r.lockSessionTx(ctx, tx, sessionID); err != nil {
		return nil, err
	}
	if err := r.validateOptionalSessionIdentityTx(ctx, tx, identity); err != nil {
		return nil, err
	}

	source, err := readMergeSource(ctx, r, tx, sessionID, sourceID)
	if err != nil {
		return nil, err
	}

	target, err := readMergeTarget(ctx, r, tx, sessionID, source.Position, source.ID)
	if err != nil {
		return nil, err
	}

	if !mergeAllowed(source, target, queuedBy) {
		return nil, ErrNoMergeTarget
	}
	for _, entryID := range []string{source.ID, target.ID} {
		blocked, err := r.editLeaseBlocksEntryTx(ctx, tx, sessionID, entryID)
		if err != nil {
			return nil, err
		}
		if blocked {
			return nil, ErrEditConflict
		}
	}

	content, attachments, metadata, err := buildMergedEntry(target, source)
	if err != nil {
		return nil, err
	}
	if err := applyMergeWrites(ctx, r, tx, target, source, content, attachments, metadata, sessionID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	merged := *target
	merged.Content = content
	merged.Attachments = attachments
	merged.Metadata = metadata
	merged.QueuedAt = latestQueuedAt(target.QueuedAt, source.QueuedAt)
	return &merged, nil
}

// AutoMergeIntoAbove folds one exact source into its immediate compatible
// predecessor in one transaction. Missing or incompatible candidates are
// successful skips and leave storage unchanged.
func (r *sqliteRepository) AutoMergeIntoAbove(ctx context.Context, sessionID, sourceID string) (*QueuedMessage, bool, error) {
	if err := r.ensureEditLeaseSchema(ctx); err != nil {
		return nil, false, err
	}
	return r.autoMergeIntoAbove(ctx, nil, sessionID, sourceID, nil)
}

func (r *sqliteRepository) AutoMergeIntoAboveForSession(ctx context.Context, identity QueueSessionIdentity, sourceID string) (*QueuedMessage, bool, error) {
	return r.autoMergeIntoAbove(ctx, &identity, identity.SessionID, sourceID, nil)
}

func (r *sqliteRepository) AutoMergeIntoAboveForSessionWithPolicy(
	ctx context.Context,
	identity QueueSessionIdentity,
	sourceID string,
	policy AdmissionPolicy,
) (*QueuedMessage, bool, error) {
	return r.autoMergeIntoAbove(ctx, &identity, identity.SessionID, sourceID, &policy)
}

func (r *sqliteRepository) autoMergeIntoAbove(
	ctx context.Context,
	identity *QueueSessionIdentity,
	sessionID, sourceID string,
	policy *AdmissionPolicy,
) (*QueuedMessage, bool, error) {
	unlock := r.withSessionLock(sessionID)
	defer unlock()

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, false, fmt.Errorf("begin automatic merge tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.guardOptionalActiveTaskTx(ctx, tx, identity); err != nil {
		return nil, false, err
	}
	if err := r.lockSessionTx(ctx, tx, sessionID); err != nil {
		return nil, false, err
	}
	if err := r.validateOptionalSessionIdentityTx(ctx, tx, identity); err != nil {
		return nil, false, err
	}
	if err := r.validateAutoMergePolicyTx(ctx, tx, identity, policy); err != nil {
		return nil, false, err
	}

	source, err := readMergeSource(ctx, r, tx, sessionID, sourceID)
	if errors.Is(err, ErrEntryNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	target, values, err := r.readAutoFoldTargetTx(ctx, tx, source, policy)
	if err != nil {
		return nil, false, err
	}
	if values == nil {
		return source, false, nil
	}
	blocked, err := r.editLeaseBlocksEntryTx(ctx, tx, sessionID, source.ID)
	if err != nil {
		return nil, false, err
	}
	if blocked {
		return nil, false, ErrEditConflict
	}
	if err := applyMergeWrites(ctx, r, tx, target, source, values.content, values.attachments, values.metadata, sessionID); err != nil {
		if errors.Is(err, ErrEntryNotFound) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	target.Content = values.content
	target.Attachments = values.attachments
	target.Metadata = values.metadata
	target.QueuedAt = values.queuedAt
	return target, true, nil
}

// AutoMergeCandidateIntoAbove folds a not-yet-admitted candidate into the
// session's tail entry when compatible. Unlike AutoMergeIntoAbove there is no
// source row to delete: admission at full capacity could not insert one, so
// the fold is the admission. Missing or incompatible tails are successful
// skips and leave storage unchanged.
func (r *sqliteRepository) AutoMergeCandidateIntoAbove(ctx context.Context, candidate *QueuedMessage) (*QueuedMessage, bool, error) {
	if err := r.ensureEditLeaseSchema(ctx); err != nil {
		return nil, false, err
	}
	return r.autoMergeCandidateIntoAbove(ctx, nil, candidate, nil, nil, nil)
}

func (r *sqliteRepository) AutoMergeCandidateIntoAboveForSession(ctx context.Context, identity QueueSessionIdentity, candidate *QueuedMessage) (*QueuedMessage, bool, error) {
	if candidate == nil || candidate.SessionID != identity.SessionID || candidate.TaskID != identity.TaskID {
		return nil, false, ErrSessionIdentityMismatch
	}
	return r.autoMergeCandidateIntoAbove(ctx, &identity, candidate, nil, nil, nil)
}

func (r *sqliteRepository) AutoMergeCandidateIntoAboveForSessionWithClaim(ctx context.Context, identity QueueSessionIdentity, candidate *QueuedMessage, claim QueueAttachmentClaim) (*QueuedMessage, bool, error) {
	if candidate == nil || candidate.SessionID != identity.SessionID || candidate.TaskID != identity.TaskID {
		return nil, false, ErrSessionIdentityMismatch
	}
	return r.autoMergeCandidateIntoAbove(ctx, &identity, candidate, &claim, nil, nil)
}

func (r *sqliteRepository) AutoMergeCandidateIntoAboveForSessionWithPolicy(
	ctx context.Context,
	identity QueueSessionIdentity,
	candidate *QueuedMessage,
	claim *QueueAttachmentClaim,
	policy AdmissionPolicy,
) (*QueuedMessage, bool, error) {
	if candidate == nil || candidate.SessionID != identity.SessionID || candidate.TaskID != identity.TaskID {
		return nil, false, ErrSessionIdentityMismatch
	}
	return r.autoMergeCandidateIntoAbove(ctx, &identity, candidate, claim, &policy, nil)
}

func (r *sqliteRepository) AutoMergeCandidateIntoAboveForSessionWithWorkflowEntry(
	ctx context.Context,
	identity QueueSessionIdentity,
	entry WorkflowEntryIdentity,
	candidate *QueuedMessage,
	claim *QueueAttachmentClaim,
	policy *AdmissionPolicy,
) (*QueuedMessage, bool, error) {
	if candidate == nil || candidate.SessionID != identity.SessionID || candidate.TaskID != identity.TaskID {
		return nil, false, ErrSessionIdentityMismatch
	}
	return r.autoMergeCandidateIntoAbove(ctx, &identity, candidate, claim, policy, &entry)
}

//nolint:cyclop,funlen // the transaction's guards intentionally surround the one durable fold.
func (r *sqliteRepository) autoMergeCandidateIntoAbove(
	ctx context.Context,
	identity *QueueSessionIdentity,
	candidate *QueuedMessage,
	claim *QueueAttachmentClaim,
	policy *AdmissionPolicy,
	workflowEntry *WorkflowEntryIdentity,
) (*QueuedMessage, bool, error) {
	unlock := r.withSessionLock(candidate.SessionID)
	defer unlock()

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, false, fmt.Errorf("begin automatic candidate merge tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	// The full-queue fold is its own admission and runs in its own
	// transaction after the guarded insert failed, so it must re-guard the
	// task row: an archive/delete can commit between the failed insert and
	// the fold, and the fold must not accept a message the purge will then
	// silently delete. Task row first, then the session lock.
	if err := r.guardActiveTaskTx(ctx, tx, candidate.TaskID); err != nil {
		return nil, false, err
	}
	if err := r.validateWorkflowEntryTx(ctx, tx, candidate.TaskID, candidate.SessionID, workflowEntry); err != nil {
		return nil, false, err
	}
	if err := r.lockSessionTx(ctx, tx, candidate.SessionID); err != nil {
		return nil, false, err
	}
	if err := r.guardSessionTx(ctx, tx, candidate.SessionID, candidate.TaskID); err != nil {
		return nil, false, err
	}
	if err := r.validateOptionalSessionIdentityTx(ctx, tx, identity); err != nil {
		return nil, false, err
	}
	if err := r.validateAutoMergePolicyTx(ctx, tx, identity, policy); err != nil {
		return nil, false, err
	}

	fold, err := r.readCandidateFoldTx(ctx, tx, candidate, policy)
	if err != nil {
		return nil, false, err
	}
	if fold == nil {
		return nil, false, nil
	}
	target, values := fold.target, fold.values
	storedContent, storedAttachmentsJSON, storedMetadataJSON := fold.rawContent, fold.rawAttachments, fold.rawMetadata
	if err := claimOptionalMessageAttachmentsTx(
		ctx, tx, identity, claim, candidate.TaskID, candidate.SessionID,
	); err != nil {
		return nil, false, err
	}
	attachmentsJSON, err := marshalAttachments(values.attachments)
	if err != nil {
		return nil, false, err
	}
	metadataJSON, err := marshalMetadata(values.metadata)
	if err != nil {
		return nil, false, err
	}
	// The UPDATE is compare-and-swapped against the snapshot read in this
	// transaction. Across backend processes the session mutex is process-local,
	// so two instances can read the same tail and both attempt a fold; the
	// CAS makes the loser's UPDATE affect zero rows and roll back instead of
	// silently overwriting the winner's accepted message. Position is part of
	// the CAS because a concurrent reorder only changes positions: without it
	// a fold could land on a row that is no longer the tail (e.g. it became
	// the head), violating FIFO drain order.
	res, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE queued_messages
		SET content = ?, attachments_json = ?, metadata_json = ?, queued_at = ?
		WHERE id = ? AND session_id = ?
		  AND position = ?
		  AND content = ?
		  AND attachments_json = ?
		  AND metadata_json = ?
		  AND queued_at = ?
	`), values.content, attachmentsJSON, metadataJSON, values.queuedAt,
		target.ID, candidate.SessionID, target.Position,
		storedContent, storedAttachmentsJSON, storedMetadataJSON, target.QueuedAt)
	if err != nil {
		return nil, false, fmt.Errorf("update automatic candidate merge target: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, false, fmt.Errorf("update automatic candidate merge rows affected: %w", err)
	}
	if affected == 0 {
		// The tail changed between our read and write — a concurrent fold
		// committed first or the row was drained. Roll back and report the
		// skip so the caller rejects (or retries) rather than overwriting the
		// concurrently accepted message.
		return nil, false, nil
	}
	if _, err := resumeAutoRunAfterStopTx(ctx, tx, r.db, identity, candidate.SessionID, candidate.ResumeStopID); err != nil {
		return nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	target.Content = values.content
	target.Attachments = values.attachments
	target.Metadata = values.metadata
	target.QueuedAt = values.queuedAt
	return target, true, nil
}

// readReorderEntriesTx loads the ordered session snapshot under the caller's lock.
func (r *sqliteRepository) readReorderEntriesTx(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID string,
) ([]*QueuedMessage, error) {
	rows, err := tx.QueryxContext(ctx, r.db.Rebind(`
		SELECT id, session_id, task_id, position, content, model, plan_mode,
		       attachments_json, metadata_json, queued_at, queued_by
		FROM queued_messages
		WHERE session_id = ?
		ORDER BY position ASC, id ASC
	`), sessionID)
	if err != nil {
		return nil, fmt.Errorf("read reorder rows: %w", err)
	}
	stored := make([]*QueuedMessage, 0, 4)
	for rows.Next() {
		msg, scanErr := scanQueuedRow(rows)
		if scanErr != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("scan reorder row: %w", scanErr)
		}
		stored = append(stored, msg)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close reorder rows: %w", err)
	}
	return stored, nil
}

// ReorderEntries atomically rewrites the FIFO positions of the session's
// visible pending entries to match orderedIDs. Reserved in-flight lifecycle
// rows keep their place in the sequence; visible rows are interleaved in the
// submitted order and all positions are compacted to 1..N in one transaction.
// Any drift — a missing, extra, or duplicate id, or an id belonging to a
// reserved in-flight row — returns ErrQueueChanged and leaves the queue
// untouched. The per-session lock plus the in-transaction read make the
// validation and the position rewrite one atomic snapshot in-process; across
// backend instances sharing the same database (Postgres), each UPDATE carries
// the row's read-time position as a compare-and-swap precondition, so a stale
// reorder rolls back with ErrQueueChanged instead of clobbering a newer order.
// A row that vanished mid-transaction (a drain racing the lock) fails the same
// precondition and rolls back.
func (r *sqliteRepository) ReorderEntries(ctx context.Context, sessionID string, orderedIDs []string) error {
	return r.reorderEntries(ctx, nil, sessionID, orderedIDs)
}

func (r *sqliteRepository) ReorderEntriesForSession(ctx context.Context, identity QueueSessionIdentity, orderedIDs []string) error {
	return r.reorderEntries(ctx, &identity, identity.SessionID, orderedIDs)
}

func (r *sqliteRepository) reorderEntries(ctx context.Context, identity *QueueSessionIdentity, sessionID string, orderedIDs []string) error {
	unlock := r.withSessionLock(sessionID)
	defer unlock()

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin reorder tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.guardOptionalActiveTaskTx(ctx, tx, identity); err != nil {
		return err
	}
	if err := r.lockSessionTx(ctx, tx, sessionID); err != nil {
		return err
	}
	if err := r.validateOptionalSessionIdentityTx(ctx, tx, identity); err != nil {
		return err
	}

	stored, err := r.readReorderEntriesTx(ctx, tx, sessionID)
	if err != nil {
		return err
	}

	visible, _ := splitVisibleAndReserved(stored)
	ordered, err := validateReorderSet(visible, orderedIDs)
	if err != nil {
		return err
	}
	for _, msg := range visible {
		blocked, err := r.editLeaseBlocksEntryTx(ctx, tx, sessionID, msg.ID)
		if err != nil {
			return err
		}
		if blocked {
			return ErrEditConflict
		}
	}

	// Interleave reserved rows at their current places; visible rows emit in
	// the submitted order. Positions are compacted to 1..N.
	sequence := make([]*QueuedMessage, 0, len(stored))
	visibleCursor := 0
	for _, msg := range stored {
		if msg.IsReservedInFlight() {
			sequence = append(sequence, msg)
		} else {
			sequence = append(sequence, ordered[visibleCursor])
			visibleCursor++
		}
	}

	for i, msg := range sequence {
		res, err := tx.ExecContext(ctx, r.db.Rebind(`
			UPDATE queued_messages
			SET position = ?
			WHERE id = ? AND session_id = ? AND position = ?
		`), int64(i+1), msg.ID, sessionID, msg.Position)
		if err != nil {
			return fmt.Errorf("reorder position %d: %w", i+1, err)
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("reorder position %d rows affected: %w", i+1, err)
		}
		if affected == 0 {
			// The row vanished or its position drifted since the in-transaction
			// read — a concurrent drain, or another backend instance committed a
			// reorder for this session in between. The per-session lock only
			// serializes in-process; the position precondition is the
			// cross-instance compare-and-swap, so a stale reorder rolls back
			// with ErrQueueChanged instead of clobbering the newer order.
			return ErrQueueChanged
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit reorder: %w", err)
	}
	return nil
}

// readMergeSource loads the source entry by id, mapping a missing row to
// ErrEntryNotFound so the caller can report it without wrapping.
func readMergeSource(ctx context.Context, r *sqliteRepository, tx *sqlx.Tx, sessionID, sourceID string) (*QueuedMessage, error) {
	row := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT id, session_id, task_id, position, content, model, plan_mode,
		       attachments_json, metadata_json, queued_at, queued_by
		FROM queued_messages
		WHERE id = ? AND session_id = ?
	`), sourceID, sessionID)
	source, err := scanQueuedRow(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrEntryNotFound
		}
		return nil, fmt.Errorf("read merge source: %w", err)
	}
	return source, nil
}

// readMergeTarget loads the entry with the greatest position strictly below
// the source, mapping a missing row to ErrNoMergeTarget.
// readMergeTarget reads the row directly above (sourcePosition, sourceID) in
// the queue's total (position, id) order; positions alone can tie.
func readMergeTarget(ctx context.Context, r *sqliteRepository, tx *sqlx.Tx, sessionID string, sourcePosition int64, sourceID string) (*QueuedMessage, error) {
	row := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT id, session_id, task_id, position, content, model, plan_mode,
		       attachments_json, metadata_json, queued_at, queued_by
		FROM queued_messages
		WHERE session_id = ? AND (position, id) < (?, ?)
		ORDER BY position DESC, id DESC
		LIMIT 1
	`), sessionID, sourcePosition, sourceID)
	target, err := scanQueuedRow(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNoMergeTarget
		}
		return nil, fmt.Errorf("read merge target: %w", err)
	}
	return target, nil
}

// buildMergedEntry computes the merged content, attachments, and metadata for
// a source folded into its target, returning the metadata marshalled to JSON
// so the caller can write both rows in the same transaction.
func buildMergedEntry(target, source *QueuedMessage) (string, []MessageAttachment, map[string]interface{}, error) {
	content := joinMergeContent(target.Content, source.Content)
	attachments := append(append([]MessageAttachment{}, target.Attachments...), source.Attachments...)
	metadata, err := mergeEntryMetadata(target.Metadata, source.Metadata)
	if err != nil {
		return "", nil, nil, err
	}
	return content, attachments, metadata, nil
}

// applyMergeWrites updates the target row and deletes the source row, turning
// a lost write into ErrEntryNotFound so the transaction rolls back cleanly
// instead of silently dropping a queued message.
func applyMergeWrites(ctx context.Context, r *sqliteRepository, tx *sqlx.Tx, target, source *QueuedMessage, content string, attachments []MessageAttachment, metadata map[string]interface{}, sessionID string) error {
	attachmentsJSON, err := marshalAttachments(attachments)
	if err != nil {
		return err
	}
	metadataJSON, err := marshalMetadata(metadata)
	if err != nil {
		return err
	}
	queuedAt := latestQueuedAt(target.QueuedAt, source.QueuedAt)
	res, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE queued_messages
		SET content = ?, attachments_json = ?, metadata_json = ?, queued_at = ?
		WHERE id = ? AND session_id = ?
	`), content, attachmentsJSON, metadataJSON, queuedAt, target.ID, sessionID)
	if err != nil {
		return fmt.Errorf("update merge target: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update merge target rows affected: %w", err)
	}
	if affected == 0 {
		// The target was drained concurrently. Rolling back leaves the source
		// untouched instead of folding into a row that no longer exists.
		return ErrEntryNotFound
	}
	res, err = tx.ExecContext(ctx, r.db.Rebind(`
		DELETE FROM queued_messages
		WHERE id = ? AND session_id = ?
	`), source.ID, sessionID)
	if err != nil {
		return fmt.Errorf("delete merge source: %w", err)
	}
	affected, err = res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete merge source rows affected: %w", err)
	}
	if affected == 0 {
		// The source was drained concurrently; rollback restores the target
		// update so the merge is all-or-nothing.
		return ErrEntryNotFound
	}
	return nil
}

// DeleteByID removes a single pending entry scoped to its session.
func (r *sqliteRepository) DeleteByID(ctx context.Context, sessionID, entryID string) error {
	_, err := r.deleteByID(ctx, nil, sessionID, entryID)
	return err
}

func (r *sqliteRepository) DeleteByIDForSession(ctx context.Context, identity QueueSessionIdentity, entryID string) (*QueueRemovalResult, error) {
	return r.deleteByID(ctx, &identity, identity.SessionID, entryID)
}

func (r *sqliteRepository) deleteByID(ctx context.Context, identity *QueueSessionIdentity, sessionID, entryID string) (*QueueRemovalResult, error) {
	unlock := r.withSessionLock(sessionID)
	defer unlock()

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin delete queued tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.guardOptionalActiveTaskTx(ctx, tx, identity); err != nil {
		return nil, err
	}
	if err := r.lockSessionTx(ctx, tx, sessionID); err != nil {
		return nil, err
	}
	if err := r.validateOptionalSessionIdentityTx(ctx, tx, identity); err != nil {
		return nil, err
	}

	row := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT id, session_id, task_id, position, content, model, plan_mode,
		       attachments_json, metadata_json, queued_at, queued_by
		FROM queued_messages
		WHERE id = ? AND session_id = ?
	`), entryID, sessionID)
	removed, metadataJSON, err := scanQueuedRowWithMetadataJSON(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrEntryNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read queued cancellation candidate: %w", err)
	}
	reserved, err := isReservedMetadataJSON(metadataJSON)
	if err != nil {
		return nil, err
	}
	if reserved {
		return nil, ErrEntryNotFound
	}
	blocked, err := r.editLeaseBlocksEntryTx(ctx, tx, sessionID, entryID)
	if err != nil {
		return nil, err
	}
	if blocked {
		return nil, ErrEditConflict
	}

	res, err := tx.ExecContext(ctx, r.db.Rebind(`
		DELETE FROM queued_messages
		WHERE id = ? AND session_id = ? AND metadata_json = ?
	`), entryID, sessionID, metadataJSON)
	if err != nil {
		return nil, fmt.Errorf("delete queued: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, ErrEntryNotFound
	}
	retained, err := listQueuedMessagesBySessionTx(ctx, r, tx, sessionID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &QueueRemovalResult{
		Removed:  []QueuedMessage{*removed},
		Retained: retained,
	}, nil
}

func listQueuedMessagesBySessionTx(
	ctx context.Context,
	r *sqliteRepository,
	tx *sqlx.Tx,
	sessionID string,
) ([]QueuedMessage, error) {
	rows, err := tx.QueryxContext(ctx, r.db.Rebind(`
		SELECT id, session_id, task_id, position, content, model, plan_mode,
		       attachments_json, metadata_json, queued_at, queued_by
		FROM queued_messages
		WHERE session_id = ?
		ORDER BY position ASC, id ASC
	`), sessionID)
	if err != nil {
		return nil, fmt.Errorf("list retained queue entries: %w", err)
	}
	defer func() { _ = rows.Close() }()
	retained := make([]QueuedMessage, 0)
	for rows.Next() {
		message, scanErr := scanQueuedRow(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		retained = append(retained, *message)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate retained queue entries: %w", err)
	}
	return retained, nil
}

// DeleteAllBySession removes every pending entry for a session, keeping reserved in-flight rows.
func (r *sqliteRepository) DeleteAllBySession(ctx context.Context, sessionID string) (int, error) {
	result, err := r.deleteAllBySession(ctx, nil, sessionID)
	if err != nil {
		return 0, err
	}
	return len(result.Removed), nil
}

func (r *sqliteRepository) DeleteAllBySessionForIdentity(ctx context.Context, identity QueueSessionIdentity) (*QueueRemovalResult, error) {
	return r.deleteAllBySession(ctx, &identity, identity.SessionID)
}

func (r *sqliteRepository) deleteAllBySession(ctx context.Context, identity *QueueSessionIdentity, sessionID string) (*QueueRemovalResult, error) {
	unlock := r.withSessionLock(sessionID)
	defer unlock()
	if err := r.ensureQueueDispatchRecoverySchema(ctx); err != nil {
		return nil, err
	}

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin delete all queued tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if identity != nil {
		if err := r.guardActiveTaskTx(ctx, tx, identity.TaskID); err != nil {
			return nil, err
		}
	}
	if err := r.lockSessionTx(ctx, tx, sessionID); err != nil {
		return nil, err
	}
	if identity != nil {
		if err := r.validateSessionIdentityTx(ctx, tx, *identity); err != nil {
			return nil, err
		}
	}

	candidates, err := cancellationCandidates(ctx, r, tx, sessionID)
	if err != nil {
		return nil, err
	}
	for _, candidate := range candidates {
		blocked, err := r.editLeaseBlocksEntryTx(ctx, tx, sessionID, candidate.message.ID)
		if err != nil {
			return nil, err
		}
		if blocked {
			return nil, ErrEditConflict
		}
	}
	result := &QueueRemovalResult{}
	for _, candidate := range candidates {
		if candidate.reserved {
			result.Retained = append(result.Retained, candidate.message)
			continue
		}
		res, err := tx.ExecContext(ctx, r.db.Rebind(`
			DELETE FROM queued_messages
			WHERE id = ? AND session_id = ? AND metadata_json = ?
		`), candidate.message.ID, sessionID, candidate.metadataJSON)
		if err != nil {
			return nil, fmt.Errorf("delete queued candidate: %w", err)
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return nil, fmt.Errorf("delete queued candidate rows affected: %w", err)
		}
		if affected == 0 {
			result.Retained = append(result.Retained, candidate.message)
			continue
		}
		result.Removed = append(result.Removed, candidate.message)
	}
	if err := r.bumpSendNowGenerationTx(ctx, tx, sessionID); err != nil {
		return nil, err
	}
	if err := r.deletePendingQueueDispatchesBySessionTx(ctx, tx, sessionID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

// PurgeSession removes all queue rows for a deleted session, including
// reserved lifecycle deliveries, and its pending workflow move.
func (r *sqliteRepository) PurgeSession(ctx context.Context, sessionID string) (int, error) {
	unlock := r.withSessionLock(sessionID)
	defer unlock()
	if err := r.ensureQueueDispatchRecoverySchema(ctx); err != nil {
		return 0, err
	}
	if err := r.ensureSendNowClaimRecoverySchema(ctx); err != nil {
		return 0, err
	}

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin purge session queue tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockSessionTx(ctx, tx, sessionID); err != nil {
		return 0, err
	}
	if err := r.deleteEditLeasesForSessionTx(ctx, tx, sessionID); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, r.db.Rebind(`
		DELETE FROM queued_messages WHERE session_id = ?
	`), sessionID)
	if err != nil {
		return 0, fmt.Errorf("purge session queued messages: %w", err)
	}
	removed, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("purge session queue rows affected: %w", err)
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		DELETE FROM queue_admission_receipts WHERE session_id = ?
	`), sessionID); err != nil {
		return 0, fmt.Errorf("purge session queue admission receipts: %w", err)
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		DELETE FROM pending_moves WHERE session_id = ?
	`), sessionID); err != nil {
		return 0, fmt.Errorf("purge session pending move: %w", err)
	}
	// A deleted session must not retain an explicit OFF policy if its queue
	// state is later observed during cleanup or an ID is reused. Keep the
	// generation row for send-now fencing, but reset the independent policy to
	// its default ON value before advancing that generation.
	if err := r.setAutoRunTx(ctx, tx, nil, sessionID, true); err != nil {
		return 0, err
	}
	if err := r.bumpSendNowGenerationTx(ctx, tx, sessionID); err != nil {
		return 0, err
	}
	if err := r.deleteSendNowClaimTx(ctx, tx, sessionID); err != nil {
		return 0, err
	}
	if err := r.deletePendingQueueDispatchesBySessionTx(ctx, tx, sessionID); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	r.evictStatusGeneration(sessionID)
	return int(removed), nil
}

type cancellationCandidate struct {
	message      QueuedMessage
	metadataJSON string
	reserved     bool
}

// cancellationCandidates lists every entry so cancellation can return both
// removed pending work and retained in-flight work from one transaction.
func cancellationCandidates(
	ctx context.Context,
	r *sqliteRepository,
	tx *sqlx.Tx,
	sessionID string,
) ([]cancellationCandidate, error) {
	rows, err := tx.QueryxContext(ctx, r.db.Rebind(`
		SELECT id, session_id, task_id, position, content, model, plan_mode,
		       attachments_json, metadata_json, queued_at, queued_by
		FROM queued_messages
		WHERE session_id = ?
		ORDER BY position ASC, id ASC
	`), sessionID)
	if err != nil {
		return nil, fmt.Errorf("list queued cancellation candidates: %w", err)
	}
	defer func() { _ = rows.Close() }()

	candidates := make([]cancellationCandidate, 0)
	for rows.Next() {
		message, metadataJSON, scanErr := scanQueuedRowWithMetadataJSON(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("scan queued cancellation candidate: %w", scanErr)
		}
		reserved, err := isReservedMetadataJSON(metadataJSON)
		if err != nil {
			return nil, err
		}
		candidates = append(candidates, cancellationCandidate{
			message: *message, metadataJSON: metadataJSON, reserved: reserved,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate queued cancellation candidates: %w", err)
	}
	return candidates, nil
}

// isReservedMetadataJSON reports whether serialized metadata marks a reserved in-flight row.
func isReservedMetadataJSON(metadataJSON string) (bool, error) {
	metadata := make(map[string]interface{})
	if metadataJSON != "" && metadataJSON != "{}" {
		if err := json.Unmarshal([]byte(metadataJSON), &metadata); err != nil {
			return false, fmt.Errorf("unmarshal cancellation metadata: %w", err)
		}
	}
	return (&QueuedMessage{Metadata: metadata}).IsReservedInFlight(), nil
}
func lifecycleReservationFromMetadataJSON(metadataJSON string) (string, bool, error) {
	metadata := make(map[string]interface{})
	if metadataJSON != "" && metadataJSON != "{}" {
		if err := json.Unmarshal([]byte(metadataJSON), &metadata); err != nil {
			return "", false, fmt.Errorf("unmarshal lifecycle reservation metadata: %w", err)
		}
	}
	message := &QueuedMessage{Metadata: metadata}
	return lifecycleReservationIncarnation(metadata), message.IsReservedInFlight(), nil
}

func (r *sqliteRepository) transferSessionOwned(
	ctx context.Context,
	oldSessionID, newSessionID, operationID string,
	source, destination *QueueSessionIdentity,
) error {
	return r.transferSessionOwnedTx(ctx, oldSessionID, newSessionID, operationID, source, destination)
}

func (r *sqliteRepository) beginAuthorizedSessionTransferTx(
	ctx context.Context,
	oldSessionID, newSessionID, operationID string,
) (*sqlx.Tx, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin transfer tx: %w", err)
	}
	if _, _, err := r.lockSessionTransferPairTx(ctx, tx, oldSessionID, newSessionID); err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	if err := authorizeSessionTransferTx(
		ctx, tx, r.db, oldSessionID, newSessionID, operationID,
	); err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	if err := r.guardSessionOwnerTx(ctx, tx, oldSessionID, ""); err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	if oldSessionID != newSessionID {
		if err := r.guardSessionOwnerTx(ctx, tx, newSessionID, ""); err != nil {
			_ = tx.Rollback()
			return nil, err
		}
	}
	return tx, nil
}

func (r *sqliteRepository) guardTransferTasksTx(
	ctx context.Context,
	tx *sqlx.Tx,
	source, destination *QueueSessionIdentity,
) error {
	if source == nil || destination == nil {
		return nil
	}
	if source.TaskID != destination.TaskID {
		return ErrSessionIdentityMismatch
	}
	return r.guardActiveTaskTx(ctx, tx, source.TaskID)
}

func (r *sqliteRepository) lockAndValidateTransferSessionsTx(
	ctx context.Context,
	tx *sqlx.Tx,
	source, destination *QueueSessionIdentity,
	first, second string,
) error {
	if err := r.lockSessionTx(ctx, tx, first); err != nil {
		return err
	}
	if first != second {
		if err := r.lockSessionTx(ctx, tx, second); err != nil {
			return err
		}
	}
	if source == nil || destination == nil {
		return nil
	}
	if err := r.validateSessionIdentityTx(ctx, tx, *source); err != nil {
		return err
	}
	return r.validateSessionIdentityTx(ctx, tx, *destination)
}

func (r *sqliteRepository) lockTransferSessions(oldSessionID, newSessionID string) (
	first string,
	second string,
	release func(),
) {
	first, second = oldSessionID, newSessionID
	if first > second {
		first, second = second, first
	}
	unlockFirst := r.withSessionLock(first)
	if first == second {
		return first, second, unlockFirst
	}
	unlockSecond := r.withSessionLock(second)
	return first, second, func() {
		unlockSecond()
		unlockFirst()
	}
}

func (r *sqliteRepository) transferSessionRecoveryRowsTx(
	ctx context.Context,
	tx *sqlx.Tx,
	oldSessionID, newSessionID string,
) error {
	if err := r.transferPendingQueueDispatchesTx(ctx, tx, oldSessionID, newSessionID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE queue_attachment_cleanups
		SET current_session_id = ?
		WHERE current_session_id = ?
	`), newSessionID, oldSessionID); err != nil {
		return fmt.Errorf("transfer attachment cleanup session: %w", err)
	}
	return nil
}

func (r *sqliteRepository) transferSessionQueueRowsTx(
	ctx context.Context,
	tx *sqlx.Tx,
	oldSessionID, newSessionID string,
) (int64, error) {
	var destinationMax sql.NullInt64
	if err := tx.GetContext(ctx, &destinationMax, r.db.Rebind(`
		SELECT MAX(position) FROM queued_messages WHERE session_id = ?
	`), newSessionID); err != nil {
		return 0, fmt.Errorf("transfer max: %w", err)
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE queued_messages
		SET session_id = ?, position = position + ?
		WHERE session_id = ?
	`), newSessionID, destinationMax.Int64, oldSessionID); err != nil {
		return 0, fmt.Errorf("transfer queued: %w", err)
	}
	var transferredMax sql.NullInt64
	if err := tx.GetContext(ctx, &transferredMax, r.db.Rebind(`
		SELECT MAX(position) FROM queued_messages WHERE session_id = ?
	`), newSessionID); err != nil {
		return 0, fmt.Errorf("transfer destination max after move: %w", err)
	}
	if transferredMax.Valid {
		if err := r.bumpQueuePositionTx(ctx, tx, newSessionID, transferredMax.Int64); err != nil {
			return 0, err
		}
	}
	return destinationMax.Int64, nil
}

func (r *sqliteRepository) transferSessionStateTx(
	ctx context.Context,
	tx *sqlx.Tx,
	oldSessionID, newSessionID string,
) error {
	sourceAutoRun, sourceStopID, err := r.getAutoRunStateTx(ctx, tx, nil, oldSessionID)
	if err != nil {
		return err
	}
	destinationAutoRun, destStopID, err := r.getAutoRunStateTx(ctx, tx, nil, newSessionID)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		DELETE FROM pending_moves WHERE session_id = ?
	`), newSessionID); err != nil {
		return fmt.Errorf("clear dest pending move: %w", err)
	}
	if err := r.transferPendingMoveTx(ctx, tx, oldSessionID, newSessionID); err != nil {
		return err
	}
	if err := r.setAutoRunStateTx(ctx, tx, nil, newSessionID, sourceAutoRun && destinationAutoRun,
		transferredStopID(sourceAutoRun, sourceStopID, destinationAutoRun, destStopID)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		DELETE FROM queue_session_state WHERE session_id = ?
	`), oldSessionID); err != nil {
		return fmt.Errorf("clear source queue auto-run: %w", err)
	}
	if err := r.bumpSendNowGenerationTx(ctx, tx, oldSessionID); err != nil {
		return err
	}
	return r.bumpSendNowGenerationTx(ctx, tx, newSessionID)
}

// TransferSession moves all entries (and any pending move) from one session to another.
func (r *sqliteRepository) TransferSession(ctx context.Context, oldSessionID, newSessionID string) error {
	return r.transferSession(ctx, nil, nil, oldSessionID, newSessionID)
}

func (r *sqliteRepository) TransferSessionIdentities(ctx context.Context, source, destination QueueSessionIdentity) error {
	return r.transferSession(ctx, &source, &destination, source.SessionID, destination.SessionID)
}

//nolint:cyclop,funlen // transfer preserves queue, policy, recovery, and attachment invariants atomically.
func (r *sqliteRepository) transferSession(
	ctx context.Context,
	source, destination *QueueSessionIdentity,
	oldSessionID, newSessionID string,
) error {
	if err := r.ensureQueueDispatchRecoverySchema(ctx); err != nil {
		return err
	}
	if err := r.ensureSendNowClaimRecoverySchema(ctx); err != nil {
		return err
	}
	if err := r.ensureAttachmentCleanupSchema(ctx); err != nil {
		return err
	}
	first, second, release := r.lockTransferSessions(oldSessionID, newSessionID)
	defer release()
	attachmentsTablePresent, err := r.sharedTablePresent("task_message_attachments")
	if err != nil {
		return err
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transfer tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.guardTransferTasksTx(ctx, tx, source, destination); err != nil {
		return err
	}
	if err := r.lockAndValidateTransferSessionsTx(ctx, tx, source, destination, first, second); err != nil {
		return err
	}
	sourceGeneration := int64(0)
	if source != nil {
		sourceGeneration, err = r.getSendNowGenerationTx(ctx, tx, oldSessionID)
		if err != nil {
			return err
		}
	}
	if oldSessionID == newSessionID {
		return tx.Commit()
	}
	if err := rejectReservedLifecycleTransferTx(ctx, tx, oldSessionID); err != nil {
		return err
	}
	sourceAutoRun, sourceStopID, err := r.getAutoRunStateTx(ctx, tx, source, oldSessionID)
	if err != nil {
		return err
	}
	destinationAutoRun, destStopID, err := r.getAutoRunStateTx(ctx, tx, destination, newSessionID)
	if err != nil {
		return err
	}
	if attachmentsTablePresent {
		if err := r.transferQueuedAttachmentClaimsTx(ctx, tx, oldSessionID, newSessionID); err != nil {
			return err
		}
	}
	if err := r.transferSessionRecoveryRowsTx(ctx, tx, oldSessionID, newSessionID); err != nil {
		return err
	}
	if err := r.deleteEditLeasesForTransferTx(ctx, tx, oldSessionID, newSessionID); err != nil {
		return err
	}
	queuePositionOffset, err := r.transferSessionQueueRowsTx(ctx, tx, oldSessionID, newSessionID)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM pending_moves WHERE session_id = ?`), newSessionID); err != nil {
		return fmt.Errorf("clear dest pending move: %w", err)
	}
	if err := r.transferPendingMoveTx(ctx, tx, oldSessionID, newSessionID); err != nil {
		return err
	}
	if err := r.setAutoRunStateTx(ctx, tx, destination, newSessionID, sourceAutoRun && destinationAutoRun,
		transferredStopID(sourceAutoRun, sourceStopID, destinationAutoRun, destStopID)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM queue_session_state WHERE session_id = ?`), oldSessionID); err != nil {
		return fmt.Errorf("clear source queue auto-run: %w", err)
	}
	if err := r.bumpSendNowGenerationTx(ctx, tx, oldSessionID); err != nil {
		return err
	}
	if err := r.bumpSendNowGenerationTx(ctx, tx, newSessionID); err != nil {
		return err
	}
	if err := r.transferPendingSendNowClaimTx(
		ctx, tx, oldSessionID, newSessionID, source, destination, sourceGeneration, queuePositionOffset,
	); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *sqliteRepository) transferSessionOwnedTx(
	ctx context.Context,
	oldSessionID, newSessionID, operationID string,
	source, destination *QueueSessionIdentity,
) error {
	if err := r.ensureQueueDispatchRecoverySchema(ctx); err != nil {
		return err
	}
	if err := r.ensureSendNowClaimRecoverySchema(ctx); err != nil {
		return err
	}
	if err := r.ensureAttachmentCleanupSchema(ctx); err != nil {
		return err
	}
	// The transfer moves rows out of the source and into the destination, so
	// it must hold BOTH sessions' locks: a concurrent source-side insert
	// (holding the source lock) could otherwise commit a row the transfer's
	// READ COMMITTED UPDATE missed, orphaning it on the old session. Acquire
	// in stable sorted order — in-process and cross-process alike — so
	// concurrent transfers in opposite directions cannot deadlock.
	first, second := oldSessionID, newSessionID
	if first > second {
		first, second = second, first
	}
	unlockFirst := r.withSessionLock(first)
	defer unlockFirst()
	if first != second {
		unlockSecond := r.withSessionLock(second)
		defer unlockSecond()
	}

	tx, err := r.beginAuthorizedSessionTransferTx(
		ctx, oldSessionID, newSessionID, operationID,
	)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if source != nil {
		if err := r.validateSessionIdentityTx(ctx, tx, *source); err != nil {
			return err
		}
	}
	if destination != nil {
		if err := r.validateSessionIdentityTx(ctx, tx, *destination); err != nil {
			return err
		}
	}
	sourceGeneration := int64(0)
	if source != nil {
		sourceGeneration, err = r.getSendNowGenerationTx(ctx, tx, oldSessionID)
		if err != nil {
			return err
		}
	}
	if oldSessionID == newSessionID {
		return commitAuthorizedSessionTransferTx(
			ctx, tx, r.db, oldSessionID, newSessionID, operationID,
		)
	}
	if err := r.transferSessionRecoveryRowsTx(ctx, tx, oldSessionID, newSessionID); err != nil {
		return err
	}
	if err := r.deleteEditLeasesForTransferTx(ctx, tx, oldSessionID, newSessionID); err != nil {
		return err
	}
	queuePositionOffset, err := r.transferSessionQueueRowsTx(ctx, tx, oldSessionID, newSessionID)
	if err != nil {
		return err
	}
	if err := r.transferSessionStateTx(ctx, tx, oldSessionID, newSessionID); err != nil {
		return err
	}
	if err := r.transferPendingSendNowClaimTx(
		ctx, tx, oldSessionID, newSessionID, source, destination, sourceGeneration, queuePositionOffset,
	); err != nil {
		return err
	}
	return commitAuthorizedSessionTransferTx(
		ctx, tx, r.db, oldSessionID, newSessionID, operationID,
	)
}

func queuedSnapshotTaskIDs(entries []QueuedMessage, pendingMove *PendingMove) []string {
	taskIDs := make(map[string]struct{}, len(entries)+1)
	for _, entry := range entries {
		if entry.TaskID != "" {
			taskIDs[entry.TaskID] = struct{}{}
		}
	}
	if pendingMove != nil && pendingMove.TaskID != "" {
		taskIDs[pendingMove.TaskID] = struct{}{}
	}
	ids := make([]string, 0, len(taskIDs))
	for taskID := range taskIDs {
		ids = append(ids, taskID)
	}
	sort.Strings(ids)
	return ids
}

//nolint:cyclop // every malformed or conflicting attachment reference must roll back transfer.
func (r *sqliteRepository) transferQueuedAttachmentClaimsTx(
	ctx context.Context,
	tx *sqlx.Tx,
	oldSessionID, newSessionID string,
) error {
	rows, err := tx.QueryxContext(ctx, tx.Rebind(`
		SELECT task_id, attachments_json
		FROM queued_messages
		WHERE session_id = ?
	`), oldSessionID)
	if err != nil {
		return fmt.Errorf("list queued attachment claims for transfer: %w", err)
	}
	attachmentTasks := make(map[string]string)
	for rows.Next() {
		var taskID, encoded string
		if err := rows.Scan(&taskID, &encoded); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan queued attachment claims for transfer: %w", err)
		}
		var attachments []MessageAttachment
		if err := json.Unmarshal([]byte(encoded), &attachments); err != nil {
			_ = rows.Close()
			return fmt.Errorf("decode queued attachment claims for transfer: %w", err)
		}
		for _, attachment := range attachments {
			if attachment.AttachmentID == "" {
				continue
			}
			if existingTaskID, ok := attachmentTasks[attachment.AttachmentID]; ok && existingTaskID != taskID {
				_ = rows.Close()
				return models.ErrAttachmentClaimConflict
			}
			attachmentTasks[attachment.AttachmentID] = taskID
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("iterate queued attachment claims for transfer: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close queued attachment claims for transfer: %w", err)
	}
	for attachmentID, taskID := range attachmentTasks {
		var storedTaskID, storedSessionID, state string
		err := tx.QueryRowxContext(ctx, tx.Rebind(`
			SELECT task_id, session_id, state
			FROM task_message_attachments
			WHERE id = ?
		`), attachmentID).Scan(&storedTaskID, &storedSessionID, &state)
		if errors.Is(err, sql.ErrNoRows) {
			return models.ErrAttachmentClaimConflict
		}
		if err != nil {
			return fmt.Errorf("load queued attachment claim for transfer: %w", err)
		}
		if storedTaskID != taskID || state != string(models.AttachmentStateClaimed) {
			return models.ErrAttachmentClaimConflict
		}
		switch storedSessionID {
		case "", newSessionID:
			continue
		case oldSessionID:
			if _, err := tx.ExecContext(ctx, tx.Rebind(`
				UPDATE task_message_attachments
				SET session_id = ?, updated_at = ?
				WHERE id = ? AND task_id = ? AND session_id = ? AND state = ?
			`), newSessionID, time.Now().UTC(), attachmentID, taskID, oldSessionID, models.AttachmentStateClaimed); err != nil {
				return fmt.Errorf("transfer queued attachment claim: %w", err)
			}
		default:
			return models.ErrAttachmentClaimConflict
		}
	}
	return nil
}
func rejectReservedLifecycleTransferTx(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID string,
) error {
	claimedIDs := make(map[string]struct{})
	var claimJSON string
	err := tx.QueryRowxContext(ctx, tx.Rebind(`
		SELECT claim_json FROM queue_send_now_claims WHERE session_id = ?
	`), sessionID).Scan(&claimJSON)
	if err == nil {
		var claim SendNowClaim
		if unmarshalErr := json.Unmarshal([]byte(claimJSON), &claim); unmarshalErr != nil {
			return fmt.Errorf("unmarshal Send Now claim before transfer: %w", unmarshalErr)
		}
		for _, source := range claim.Sources {
			claimedIDs[source.ID] = struct{}{}
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("read Send Now claim before transfer: %w", err)
	}
	rows, err := tx.QueryxContext(ctx, tx.Rebind(`
		SELECT id, metadata_json FROM queued_messages WHERE session_id = ?
	`), sessionID)
	if err != nil {
		return fmt.Errorf("list lifecycle reservations before transfer: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var entryID, metadataJSON string
		if err := rows.Scan(&entryID, &metadataJSON); err != nil {
			return fmt.Errorf("scan lifecycle reservation before transfer: %w", err)
		}
		reserved, err := isReservedMetadataJSON(metadataJSON)
		if err != nil {
			return err
		}
		if reserved {
			if _, claimed := claimedIDs[entryID]; claimed {
				continue
			}
			return ErrQueueChanged
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate lifecycle reservations before transfer: %w", err)
	}
	return nil
}

func (r *sqliteRepository) transferPendingMoveTx(
	ctx context.Context,
	tx *sqlx.Tx,
	oldSessionID, newSessionID string,
) error {
	if !r.tasksTablePresent {
		if _, err := tx.ExecContext(ctx, r.db.Rebind(`
			UPDATE pending_moves SET session_id = ? WHERE session_id = ?
		`), newSessionID, oldSessionID); err != nil {
			return fmt.Errorf("transfer pending move: %w", err)
		}
		return nil
	}
	var destinationIncarnationID string
	if err := tx.GetContext(ctx, &destinationIncarnationID, r.db.Rebind(`
		SELECT queue_incarnation_id FROM task_sessions WHERE id = ?
	`), newSessionID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrSessionIdentityMismatch
		}
		return fmt.Errorf("load destination session incarnation: %w", err)
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE pending_moves
		SET session_id = ?, session_incarnation_id = ?
		WHERE session_id = ?
	`), newSessionID, destinationIncarnationID, oldSessionID); err != nil {
		return fmt.Errorf("transfer pending move: %w", err)
	}
	return nil
}

// ReplaceSession replaces a session's queue with the supplied snapshot.
func (r *sqliteRepository) ReplaceSession(ctx context.Context, sessionID string, entries []QueuedMessage, pendingMove *PendingMove) error {
	return r.replaceSession(ctx, nil, sessionID, entries, pendingMove)
}

func (r *sqliteRepository) ReplaceSessionForIdentity(ctx context.Context, identity QueueSessionIdentity, entries []QueuedMessage, pendingMove *PendingMove) error {
	return r.replaceSession(ctx, &identity, identity.SessionID, entries, pendingMove)
}

func validateReplacementSnapshot(
	identity *QueueSessionIdentity,
	entries []QueuedMessage,
	pendingMove *PendingMove,
) error {
	if identity == nil {
		return nil
	}
	for index := range entries {
		if entries[index].SessionID != identity.SessionID || entries[index].TaskID != identity.TaskID {
			return ErrSessionIdentityMismatch
		}
	}
	if pendingMove != nil &&
		(pendingMove.TaskID != identity.TaskID ||
			pendingMove.SessionIncarnationID != identity.SessionIncarnationID) {
		return ErrSessionIdentityMismatch
	}
	return nil
}

func (r *sqliteRepository) restoreQueueEntriesTx(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID string,
	entries []QueuedMessage,
) error {
	for _, entry := range entries {
		attachmentsJSON, err := marshalAttachments(entry.Attachments)
		if err != nil {
			return err
		}
		metadataJSON, err := marshalMetadata(entry.Metadata)
		if err != nil {
			return err
		}
		queuedAt := entry.QueuedAt
		if queuedAt.IsZero() {
			queuedAt = time.Now().UTC()
		}
		if _, err := tx.ExecContext(ctx, r.db.Rebind(`
			INSERT INTO queued_messages
				(id, session_id, task_id, position, content, model, plan_mode, attachments_json, metadata_json, queued_at, queued_by)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`),
			entry.ID, sessionID, entry.TaskID, entry.Position, entry.Content, entry.Model,
			boolToInt(entry.PlanMode), attachmentsJSON, metadataJSON, queuedAt, entry.QueuedBy,
		); err != nil {
			return fmt.Errorf("restore queued message: %w", err)
		}
	}
	return nil
}

func (r *sqliteRepository) restorePendingMoveTx(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID string,
	pendingMove *PendingMove,
) error {
	if pendingMove == nil {
		return nil
	}
	queuedAt := pendingMove.QueuedAt
	if queuedAt.IsZero() {
		queuedAt = time.Now().UTC()
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO pending_moves (
			id, move_id, session_incarnation_id, session_id, task_id, workflow_id,
			workflow_step_id, from_step_id, from_transition_id, step_position, queued_at, actor, sender_session_id, entry_options_json
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`),
		uuid.New().String(), pendingMove.MoveID, pendingMove.SessionIncarnationID, sessionID,
		pendingMove.TaskID, pendingMove.WorkflowID, pendingMove.WorkflowStepID, pendingMove.FromStepID,
		pendingMove.FromTransitionID, pendingMove.Position, queuedAt, pendingMove.Actor, pendingMove.SenderSessionID,
		marshalEntryOptions(pendingMove.EntryOptions),
	); err != nil {
		return fmt.Errorf("restore pending move: %w", err)
	}
	return nil
}

func (r *sqliteRepository) replaceSession(ctx context.Context, identity *QueueSessionIdentity, sessionID string, entries []QueuedMessage, pendingMove *PendingMove) error {
	if err := r.ensureQueueDispatchRecoverySchema(ctx); err != nil {
		return err
	}
	if err := r.ensureEditLeaseSchema(ctx); err != nil {
		return err
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin replace session tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := validateReplacementSnapshot(identity, entries, pendingMove); err != nil {
		return err
	}
	for _, taskID := range queuedSnapshotTaskIDs(entries, pendingMove) {
		if err := r.guardActiveTaskTx(ctx, tx, taskID); err != nil {
			return err
		}
	}
	if err := r.guardOptionalActiveTaskTx(ctx, tx, identity); err != nil {
		return err
	}
	if err := r.lockSessionTx(ctx, tx, sessionID); err != nil {
		return err
	}
	if err := r.guardSessionTx(ctx, tx, sessionID, ""); err != nil {
		return err
	}
	if err := r.validateOptionalSessionIdentityTx(ctx, tx, identity); err != nil {
		return err
	}
	if err := r.deleteEditLeasesForSessionTx(ctx, tx, sessionID); err != nil {
		return err
	}
	if err := r.deletePendingQueueDispatchesBySessionTx(ctx, tx, sessionID); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM queued_messages WHERE session_id = ?`), sessionID); err != nil {
		return fmt.Errorf("clear queued messages: %w", err)
	}
	var maxPosition int64
	for _, entry := range entries {
		if entry.Position > maxPosition {
			maxPosition = entry.Position
		}
	}
	if err := r.restoreQueueEntriesTx(ctx, tx, sessionID, entries); err != nil {
		return err
	}

	if err := r.bumpQueuePositionTx(ctx, tx, sessionID, maxPosition); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM pending_moves WHERE session_id = ?`), sessionID); err != nil {
		return fmt.Errorf("clear pending move: %w", err)
	}
	if err := r.restorePendingMoveTx(ctx, tx, sessionID, pendingMove); err != nil {
		return err
	}
	if err := r.bumpSendNowGenerationTx(ctx, tx, sessionID); err != nil {
		return err
	}
	return tx.Commit()
}

// SetPendingMove upserts the deferred workflow move for a session.
func (r *sqliteRepository) SetPendingMove(ctx context.Context, sessionID string, move *PendingMove) error {
	if move == nil || move.TaskID == "" || sessionID == "" {
		return ErrSessionIdentityMismatch
	}
	if move.SessionIncarnationID == "" && !r.tasksTablePresent {
		move.SessionIncarnationID = "legacy:" + sessionID
	}
	if move.QueuedAt.IsZero() {
		move.QueuedAt = time.Now().UTC()
	}
	// The pending move is session-scoped and TransferSession moves it with
	// the session's queue, so it must serialize on the same per-session lock:
	// an unlocked upsert could land on the old session after a transfer
	// committed, orphaning the move.
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin set pending move tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.guardActiveTaskTx(ctx, tx, move.TaskID); err != nil {
		return err
	}
	if err := r.lockSessionTx(ctx, tx, sessionID); err != nil {
		return err
	}
	if err := r.guardSessionTx(ctx, tx, sessionID, ""); err != nil {
		return err
	}
	if r.tasksTablePresent {
		if move.SessionIncarnationID == "" {
			var incarnationID string
			if err := tx.GetContext(ctx, &incarnationID, r.db.Rebind(`
				SELECT queue_incarnation_id FROM task_sessions WHERE id = ? AND task_id = ?
			`), sessionID, move.TaskID); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return ErrTaskInactive
				}
				return fmt.Errorf("resolve pending move session identity: %w", err)
			}
			move.SessionIncarnationID = incarnationID
		}
		if err := r.validateSessionIdentityTx(ctx, tx, QueueSessionIdentity{
			TaskID:               move.TaskID,
			SessionID:            sessionID,
			SessionIncarnationID: move.SessionIncarnationID,
		}); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO pending_moves (
			id, move_id, session_incarnation_id, session_id, task_id, workflow_id,
			workflow_step_id, from_step_id, from_transition_id, step_position, queued_at, actor, sender_session_id, entry_options_json
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(session_id) DO UPDATE SET
			task_id = excluded.task_id,
			session_incarnation_id = excluded.session_incarnation_id,
			workflow_id = excluded.workflow_id,
			workflow_step_id = excluded.workflow_step_id,
			from_step_id = excluded.from_step_id,
			from_transition_id = excluded.from_transition_id,
			step_position = excluded.step_position,
			queued_at = excluded.queued_at,
			actor = excluded.actor,
			sender_session_id = excluded.sender_session_id,
			move_id = excluded.move_id,
			entry_options_json = excluded.entry_options_json
	`),
		uuid.New().String(), move.MoveID, move.SessionIncarnationID, sessionID, move.TaskID,
		move.WorkflowID, move.WorkflowStepID, move.FromStepID, move.FromTransitionID, move.Position, move.QueuedAt, move.Actor,
		move.SenderSessionID, marshalEntryOptions(move.EntryOptions),
	); err != nil {
		return fmt.Errorf("upsert pending move: %w", err)
	}
	return tx.Commit()
}

// GetPendingMove returns the deferred workflow move for a session, or nil when absent.
func (r *sqliteRepository) GetPendingMove(ctx context.Context, sessionID string) (*PendingMove, error) {
	var (
		moveID, sessionIncarnationID, taskID, workflowID, workflowStepID string
		fromStepID                                                       string
		fromTransitionID                                                 int64
		position                                                         int
		queuedAt                                                         time.Time
		actor, senderSessionID, optionsJSON                              string
	)
	if err := r.ro.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT move_id, session_incarnation_id, task_id, workflow_id, workflow_step_id,
		       from_step_id, from_transition_id, step_position, queued_at, actor, sender_session_id, entry_options_json
		FROM pending_moves WHERE session_id = ?
	`), sessionID).Scan(
		&moveID, &sessionIncarnationID, &taskID, &workflowID, &workflowStepID,
		&fromStepID, &fromTransitionID, &position, &queuedAt, &actor, &senderSessionID, &optionsJSON,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("read pending move: %w", err)
	}
	entryOptions, err := decodeEntryOptions(optionsJSON)
	if err != nil {
		return nil, fmt.Errorf("decode pending move entry options: %w", err)
	}
	return &PendingMove{
		MoveID:               moveID,
		SessionIncarnationID: sessionIncarnationID,
		TaskID:               taskID,
		WorkflowID:           workflowID,
		WorkflowStepID:       workflowStepID,
		FromStepID:           fromStepID,
		FromTransitionID:     fromTransitionID,
		Position:             position,
		QueuedAt:             queuedAt,
		Actor:                actor,
		SenderSessionID:      senderSessionID,
		EntryOptions:         entryOptions,
	}, nil
}

// TakePendingMove returns and removes the deferred workflow move for a session.
func (r *sqliteRepository) TakePendingMove(ctx context.Context, sessionID string) (*PendingMove, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin take pending tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	// Serialize on the per-session lock so two backend instances cannot both
	// read and delete the same pending move, or race a transfer that moves it.
	if err := r.lockSessionTx(ctx, tx, sessionID); err != nil {
		return nil, err
	}

	var (
		moveID, sessionIncarnationID, taskID, workflowID, workflowStepID string
		fromStepID                                                       string
		fromTransitionID                                                 int64
		position                                                         int
		queuedAt                                                         time.Time
		actor, senderSessionID, optionsJSON                              string
	)
	if err := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT move_id, session_incarnation_id, task_id, workflow_id, workflow_step_id,
		       from_step_id, from_transition_id, step_position, queued_at, actor, sender_session_id, entry_options_json
		FROM pending_moves WHERE session_id = ?
	`), sessionID).Scan(
		&moveID, &sessionIncarnationID, &taskID, &workflowID, &workflowStepID,
		&fromStepID, &fromTransitionID, &position, &queuedAt, &actor, &senderSessionID, &optionsJSON,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("read pending move: %w", err)
	}
	entryOptions, err := decodeEntryOptions(optionsJSON)
	if err != nil {
		return nil, fmt.Errorf("decode pending move entry options: %w", err)
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM pending_moves WHERE session_id = ?`), sessionID); err != nil {
		return nil, fmt.Errorf("delete pending move: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &PendingMove{
		MoveID:               moveID,
		SessionIncarnationID: sessionIncarnationID,
		TaskID:               taskID,
		WorkflowID:           workflowID,
		WorkflowStepID:       workflowStepID,
		FromStepID:           fromStepID,
		FromTransitionID:     fromTransitionID,
		Position:             position,
		QueuedAt:             queuedAt,
		Actor:                actor,
		SenderSessionID:      senderSessionID,
		EntryOptions:         entryOptions,
	}, nil
}

// scanTail reads the highest-position entry for a session within an active
// transaction. Returns nil, nil when the queue is empty.
func (r *sqliteRepository) scanTail(ctx context.Context, tx *sqlx.Tx, sessionID string) (*QueuedMessage, error) {
	row := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT id, session_id, task_id, position, content, model, plan_mode,
		       attachments_json, metadata_json, queued_at, queued_by
		FROM queued_messages
		WHERE session_id = ?
		ORDER BY position DESC, id DESC
		LIMIT 1
	`), sessionID)
	msg, err := scanQueuedRow(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("scan tail: %w", err)
	}
	return msg, nil
}

// scanTailWithRawJSON reads the highest-position entry for a session plus its
// exact stored content/attachments_json/metadata_json bytes in one query, so
// the CAS condition in AutoMergeCandidateIntoAbove never needs a second
// round-trip for the same row. Returns nil, "", "", "", nil when the queue is
// empty.
func (r *sqliteRepository) scanTailWithRawJSON(ctx context.Context, tx *sqlx.Tx, sessionID string) (*QueuedMessage, string, string, string, error) {
	row := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT id, session_id, task_id, position, content, model, plan_mode,
		       attachments_json, metadata_json, queued_at, queued_by,
		       content, attachments_json, metadata_json
		FROM queued_messages
		WHERE session_id = ?
		ORDER BY position DESC, id DESC
		LIMIT 1
	`), sessionID)
	msg, rawContent, rawAttachments, rawMetadata, err := scanQueuedRowWithRawJSON(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, "", "", "", nil
		}
		return nil, "", "", "", fmt.Errorf("scan tail with raw bytes: %w", err)
	}
	return msg, rawContent, rawAttachments, rawMetadata, nil
}

func (r *sqliteRepository) findPendingCoalescedSuccessor(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID, queuedBy string,
	metadata map[string]interface{},
) (*QueuedMessage, error) {
	coalesceKey := metadataString(metadata, MetadataCoalesceKey)
	if coalesceKey == "" {
		return nil, nil
	}
	successor, _, err := r.findCoalesced(ctx, tx, sessionID, queuedBy, coalesceKey)
	return successor, err
}

// findCoalesced locates the pending entry matching the session, owner, and
// coalesce key and reports whether an in-flight match was skipped.
func (r *sqliteRepository) findCoalesced(
	ctx context.Context,
	tx *sqlx.Tx,
	sessionID, queuedBy, coalesceKey string,
) (*QueuedMessage, bool, error) {
	rows, err := tx.QueryxContext(ctx, r.db.Rebind(`
		SELECT id, session_id, task_id, position, content, model, plan_mode,
		       attachments_json, metadata_json, queued_at, queued_by
		FROM queued_messages
		WHERE session_id = ? AND queued_by = ?
		ORDER BY position ASC, id ASC
	`), sessionID, queuedBy)
	if err != nil {
		return nil, false, fmt.Errorf("scan coalesced queued: %w", err)
	}
	defer func() { _ = rows.Close() }()
	reservedMatch := false
	for rows.Next() {
		msg, err := scanQueuedRow(rows)
		if err != nil {
			return nil, false, err
		}
		if metadataString(msg.Metadata, MetadataCoalesceKey) != coalesceKey {
			continue
		}
		if msg.IsReservedInFlight() {
			reservedMatch = true
			continue
		}
		return msg, reservedMatch, nil
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	return nil, reservedMatch, nil
}

// scanQueuedRow scans a single queued_messages row from any sqlx-compatible row source.
func scanQueuedRow(scanner interface{ Scan(dest ...any) error }) (*QueuedMessage, error) {
	msg, _, err := scanQueuedRowWithMetadataJSON(scanner)
	return msg, err
}

// scanQueuedRowWithMetadataJSON scans a queue row plus its raw metadata JSON.
func scanQueuedRowWithMetadataJSON(
	scanner interface{ Scan(dest ...any) error },
) (*QueuedMessage, string, error) {
	var (
		msg                       QueuedMessage
		planModeInt               int
		attachmentsJSON, metaJSON string
	)
	if err := scanner.Scan(
		&msg.ID, &msg.SessionID, &msg.TaskID, &msg.Position, &msg.Content, &msg.Model,
		&planModeInt, &attachmentsJSON, &metaJSON, &msg.QueuedAt, &msg.QueuedBy,
	); err != nil {
		return nil, "", err
	}
	msg.PlanMode = planModeInt != 0
	if attachmentsJSON != "" && attachmentsJSON != "[]" {
		if err := json.Unmarshal([]byte(attachmentsJSON), &msg.Attachments); err != nil {
			return nil, "", fmt.Errorf("unmarshal attachments: %w", err)
		}
	}
	if metaJSON != "" && metaJSON != "{}" {
		if err := json.Unmarshal([]byte(metaJSON), &msg.Metadata); err != nil {
			return nil, "", fmt.Errorf("unmarshal metadata: %w", err)
		}
	}
	return &msg, metaJSON, nil
}

// scanQueuedRowWithRawJSON scans a queue row plus its exact stored
// content/attachments_json/metadata_json strings. The raw strings back the
// compare-and-swap in AutoMergeCandidateIntoAbove: metadata values round-trip
// through JSON as maps whose key order differs from the struct field order
// used at write time, so only raw bytes compare exactly. The caller's SELECT
// must project those three columns a second time after the regular eleven.
func scanQueuedRowWithRawJSON(
	scanner interface{ Scan(dest ...any) error },
) (*QueuedMessage, string, string, string, error) {
	var (
		msg                       QueuedMessage
		planModeInt               int
		attachmentsJSON, metaJSON string
		rawContent                string
		rawAttachments, rawMeta   string
	)
	if err := scanner.Scan(
		&msg.ID, &msg.SessionID, &msg.TaskID, &msg.Position, &msg.Content, &msg.Model,
		&planModeInt, &attachmentsJSON, &metaJSON, &msg.QueuedAt, &msg.QueuedBy,
		&rawContent, &rawAttachments, &rawMeta,
	); err != nil {
		return nil, "", "", "", err
	}
	msg.PlanMode = planModeInt != 0
	if attachmentsJSON != "" && attachmentsJSON != "[]" {
		if err := json.Unmarshal([]byte(attachmentsJSON), &msg.Attachments); err != nil {
			return nil, "", "", "", fmt.Errorf("unmarshal attachments: %w", err)
		}
	}
	if metaJSON != "" && metaJSON != "{}" {
		if err := json.Unmarshal([]byte(metaJSON), &msg.Metadata); err != nil {
			return nil, "", "", "", fmt.Errorf("unmarshal metadata: %w", err)
		}
	}
	return &msg, rawContent, rawAttachments, rawMeta, nil
}

// marshalAttachments serializes attachments for storage.
func marshalAttachments(att []MessageAttachment) (string, error) {
	if len(att) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(att)
	if err != nil {
		return "", fmt.Errorf("marshal attachments: %w", err)
	}
	return string(b), nil
}

// marshalMetadata serializes metadata for storage.
func marshalMetadata(meta map[string]interface{}) (string, error) {
	if len(meta) == 0 {
		return "{}", nil
	}
	b, err := json.Marshal(meta)
	if err != nil {
		return "", fmt.Errorf("marshal metadata: %w", err)
	}
	return string(b), nil
}

// boolToInt converts a boolean to its integer storage form.
func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// metadataString reads a string metadata key, returning empty when absent.
func metadataString(meta map[string]interface{}, key string) string {
	if meta == nil {
		return ""
	}
	value, _ := meta[key].(string)
	return value
}
