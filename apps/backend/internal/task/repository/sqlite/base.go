// Package sqlite provides SQLite-based repository implementations.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/usagehistory"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/repository/completion"
)

// Repository provides SQLite-based task storage operations.
type Repository struct {
	completionPolicies      []completion.Policy
	executorBindingGuard    ExecutorBindingGuard
	db                      *sqlx.DB // writer
	ro                      *sqlx.DB // reader (read-only pool)
	ownsDB                  bool
	workspaceAppsIgnored    bool
	log                     *logger.Logger
	usageHistoryRetainer    usagehistory.Retainer
	usageHistoryLifecycle   usagehistory.Lifecycle
	usageHistoryEnabledFlag *bool
	migrate                 *db.MigrateLogger
	queuePurgeMu            sync.RWMutex
	clarificationAdmission  clarificationReadAdmission
	queuePurger             func(context.Context, string)
	queuePurgePrepare       func(context.Context, string)
	queuePurgeNotify        func(context.Context, string)
	queueSessionPurgeNotify func(context.Context, string, string)
	// workflowReviewTriggerMu guards the lazy idempotent installation of
	// durable database triggers that advance review input generations when
	// provider/local identity rows change.
	workflowReviewTriggerMu        sync.Mutex
	workflowReviewPGFunctions      bool
	workflowReviewPRTriggers       bool
	workflowReviewSnapTriggers     bool
	workflowReviewTaskTriggers     bool
	workflowReviewFallbackTriggers bool
	// stepArrivalLocks holds one *sync.Mutex per workflow step, serializing
	// this process's own arrival-position writes (assignArrivalPosition)
	// against each other for the same step. lockWorkflowStepForWrite alone
	// only serializes within a single transaction; a caller assigning
	// positions to several tasks across several sequential transactions (a
	// bulk move) needs this held across the whole sequence — see
	// LockStepArrivalsForBatch.
	stepArrivalLocks sync.Map
	// clockNow is a test-only clock seam. Set it before any concurrent
	// repository call; it carries no synchronization.
	clockNow func() time.Time
	// sidebarQueryStage injects failures at resource boundaries in repository tests.
	sidebarQueryStage func(string, *sqlx.Tx) error
	// failCutoverAfter is a test-only failpoint for the worktree ownership
	// cutover: when set to a cutover step name, the migration aborts at that
	// step so tests can prove rollback restores the pre-upgrade state.
	failCutoverAfter string
	// failGitSnapshotCutoverAfter is a test-only failpoint for the Git snapshot
	// ownership cutover. It is separate from the worktree failpoint because the
	// two migrations can be exercised independently in the same repository.
	failGitSnapshotCutoverAfter string
	// failNativeRouteOwnersAfter injects an error after a native route owner migration step.
	failNativeRouteOwnersAfter string
	// Test-only seams around detail packing plans and commits.
	detailPackingFailpoint     func(string) error
	detailPackSnapshotEncoder  func([]byte) ([]byte, error)
	detailPackAfterDiffPlan    func()
	detailPackAfterMessagePlan func()
	// detailPackMu guards the scan position kept between packing batches.
	detailPackMu     sync.Mutex
	detailPackCursor string
	detailPackActive *detailPackActiveSession
	// failConversationJournalCleanupAfter is a test-only failpoint for the
	// atomic removal of the retired conversation journal. It lets migration
	// tests prove that a failed cleanup leaves the source tables and legacy
	// tables unchanged for a retry.
	failConversationJournalCleanupAfter string
	// agentDeliveryRetentionFailpoint injects transaction failures at durable
	// retention write boundaries for rollback tests.
	agentDeliveryRetentionFailpoint func(string) error
	// agentDeliveryRetentionBeginTxHook observes retention writer transaction
	// admission so tests can prove an idle pass opens none. Nil in production.
	agentDeliveryRetentionBeginTxHook func()
	// agentDeliveryRetentionForceFullPath makes benchmarks run the ordinary
	// locked proof path even when the preflight proved a protected page. False
	// in production.
	agentDeliveryRetentionForceFullPath bool
	// agentDeliveryCombinedProjectionFailpoint injects a combined
	// receipt-and-projection failure after the batch receipts are written, so
	// tests can prove the whole batch rolls back.
	agentDeliveryCombinedProjectionFailpoint func(string) error
	// agentDeliveryWarningProjectionFailpoint injects a failure after a
	// Copilot warning writes its session value but before its receipt and
	// cursor commit, so tests can prove both roll back together.
	agentDeliveryWarningProjectionFailpoint func(string) error
	agentDeliveryReloadStatements           agentDeliveryReloadStatementCache
	agentDeliveryOwnerStatements            agentDeliveryOwnerStatementCache
	agentDeliveryReceiptStatements          agentDeliveryReceiptStatementCache
	durabilityBarrierOnce                   sync.Once
	durabilityBarrier                       *db.DurabilityBarrier
	// failUsageEventAttempts/failUsageEventErr are a test-only failpoint for
	// CreateTaskUsageEvent's AC-32 transient-retry loop: while
	// failUsageEventAttempts > 0, insertUsageEventAndRollup returns
	// failUsageEventErr before opening a transaction, without touching the
	// database, and decrements the counter. A genuine SQLITE_BUSY/serialization
	// race cannot be triggered deterministically against this package's
	// single-connection test repositories, so this stands in for one. Use this
	// (not the mid-transaction seam below) when a scenario needs the injected
	// failure to happen before any real driver-level activity - e.g. before a
	// same-attempt foreign-key violation the test also wants to observe.
	failUsageEventAttempts int
	failUsageEventErr      error
	// failUsageEventRollupAttempts/failUsageEventRollupErr are a test-only
	// failpoint inside insertUsageEventAndRollup's transaction, checked after
	// the ledger row insert succeeds but before the task_sessions rollup
	// increment: while failUsageEventRollupAttempts > 0, the function returns
	// failUsageEventRollupErr and decrements the counter, so the deferred
	// tx.Rollback() unwinds a real, already-attempted INSERT. Unlike
	// failUsageEventAttempts (which fires before BeginTxx and so cannot tell
	// an atomic single-transaction implementation from a hypothetical
	// two-transaction one, since neither has touched the database yet), this
	// seam proves AC-11's atomicity: an implementation that committed the
	// insert in its own transaction before attempting the rollup would leave a
	// row behind here, while the real single-transaction implementation rolls
	// it back with everything else.
	// failParticipantSeatReconcileAttempts is a test-only failpoint for the
	// participant-seat reconciler's AC-OFFICE-REVIEW-SEATS-005.9 bounded
	// retry loop: while > 0, tryHealParticipantSeatRow reports a synthetic
	// concurrent-modification retry without touching the database, and
	// decrements the counter. A genuine SQLite write race is not
	// reproducible deterministically against this package's
	// single-connection test repositories (SetMaxOpenConns(1) serializes
	// all writes), so this stands in for one.
	failParticipantSeatReconcileAttempts int
	// failAgentErrorReconcileAttempts is a test-only failpoint for the
	// on_agent_error reconciler's bounded retry loop (WO-05-2): while > 0,
	// tryHealAgentErrorRow reports a synthetic concurrent-modification retry
	// without touching the database, and decrements the counter. Same
	// rationale as failParticipantSeatReconcileAttempts above.
	failAgentErrorReconcileAttempts int
	// failOnCommentReconcileAttempts is a test-only failpoint for the
	// on_comment fan-out reconciler's bounded retry loop
	// (REQ-OFFICE-GATE-COMMENT-004): while > 0, tryHealOnCommentRow reports a
	// synthetic concurrent-modification retry without touching the database,
	// and decrements the counter. Same rationale as
	// failAgentErrorReconcileAttempts above.
	failOnCommentReconcileAttempts int
	failUsageEventRollupAttempts   int
	failUsageEventRollupErr        error
	// usageEventPreRollupHook is a test-only synchronization seam, called (if
	// set) inside insertUsageEventAndRollup's transaction at the same point as
	// the failUsageEventRollup* failpoint - after the ledger row insert
	// succeeds, before the task_sessions rollup increment. Unlike the
	// failpoints, it does not alter control flow; it exists so a Postgres test
	// can pause a real production transaction at this exact boundary and open
	// a second, genuinely concurrent connection to construct a real lock
	// conflict there (a real SQLITE_BUSY/serialization race cannot be
	// provoked deterministically against SQLite's single test connection, but
	// Postgres supports true concurrent connections, so this proves AC-32's
	// retry classification against a real driver-reported 40001/40P01 rather
	// than only the injected failpoint errors). Nil in production and in
	// every test but the one that sets it.
	usageEventPreRollupHook func()
	// reorderPreWriteHook is a test-only synchronization seam, called (if
	// set) inside ReorderStepTasks after stepID's current membership has
	// been read and resolved against the caller's ordered id list, but
	// before the renumbering write loop begins. Like usageEventPreRollupHook
	// above, it does not alter control flow; it exists so a Postgres test
	// can pause a real production reorder transaction at this exact
	// boundary - after it has locked stepID and observed a task's
	// still-current membership, but before it writes - to construct a real
	// interleaving against a concurrent writer that changes that task's step
	// membership in between. Nil in production and in every test but the
	// one that sets it.
	reorderPreWriteHook func()
	// taskStepLockBeforeAcquireHook is a test-only synchronization seam,
	// called (if set) inside lockTaskStepForWrite's retry loop after it has
	// read a task's candidate step but before it locks that step - the exact
	// gap a concurrent move of the same task can land in. It exists so a
	// Postgres test can pause there and commit a real concurrent move,
	// proving the confirm-and-retry loop settles on the task's post-move
	// step rather than the stale one it read. Nil in production and in
	// every test but the one that sets it.
	taskStepLockBeforeAcquireHook func(candidateStepID string)
	// taskRowReconfirmHook is a test-only synchronization seam, called (if
	// set) inside lockTaskRowIfStepless right before it re-locks a task's
	// own row to confirm the task still has no step - the exact gap a
	// concurrent reattachment of that task can land in, between
	// lockTaskStepForWrite releasing a stale step's lock (or finding none on
	// its first read) and re-verifying there is truly nothing left to
	// protect. It exists so a Postgres test can pause there and commit a
	// real concurrent reattachment, proving the retry locks the task's new
	// step instead of returning as if there were none. Nil in production
	// and in every test but the one that sets it.
	taskRowReconfirmHook func()
	// agentPlanUpsertAfterRead is a test-only synchronization seam used to
	// pause a plan upsert while its identity lock and transaction are held.
	agentPlanUpsertAfterRead func()
	// stepEntryDispatcher fires a step's session-independent on_enter
	// sequence after a registered step-transition writer commits. Nil-safe
	// (see dispatchStepEntry in step_entry_dispatch.go): unset in every
	// test that doesn't exercise it, and in production until
	// SetStepEntryDispatcher is called during boot wiring.
	stepEntryDispatcher StepEntryDispatcher
	// managedWriteBeforeAdmissionHook and managedWriteBeforeCommitHook are
	// test-only synchronization seams around the shared auth mutation guard
	// acquired by authorized protected writes. Nil in production.
	managedWriteBeforeAdmissionHook func()
	managedWriteBeforeCommitHook    func()
}

func (r *Repository) nowUTC() time.Time {
	if r.clockNow != nil {
		return r.clockNow().UTC()
	}
	return time.Now().UTC()
}

func (r *Repository) migrationContext() context.Context {
	if r.migrate == nil {
		return context.Background()
	}
	return r.migrate.Context()
}

// SetTaskQueuePurger registers the orchestrator-owned queue cleanup for
// in-memory queues. SQLite queues are also purged in the task mutation
// transaction; this callback keeps the explicitly ephemeral queue equivalent.
func (r *Repository) SetTaskQueuePurger(purger func(context.Context, string)) {
	r.queuePurgeMu.Lock()
	defer r.queuePurgeMu.Unlock()
	r.queuePurger = purger
}

// SetTaskQueuePurgePreparer registers a bounded in-process cancellation hook
// invoked before a task lifecycle transaction purges queue rows.
func (r *Repository) SetTaskQueuePurgePreparer(prepare func(context.Context, string)) {
	r.queuePurgeMu.Lock()
	defer r.queuePurgeMu.Unlock()
	r.queuePurgePrepare = prepare
}

// SetTaskQueuePurgeNotifier registers a post-commit observer for every path
// that purges a task's queued_messages (archive/delete/workspace cascade).
// Callers must not purge the production SQLite queue again — that already
// happened in-transaction. The intended use is publishing
// message.queue.status_changed so the status-summary projector zeros
// queued_prompt_count on live clients.
func (r *Repository) SetTaskQueuePurgeNotifier(notifier func(context.Context, string)) {
	r.queuePurgeMu.Lock()
	defer r.queuePurgeMu.Unlock()
	r.queuePurgeNotify = notifier
}

func (r *Repository) notifyTaskQueuePurging(ctx context.Context, taskID string) {
	r.queuePurgeMu.RLock()
	prepare := r.queuePurgePrepare
	r.queuePurgeMu.RUnlock()
	if prepare != nil {
		prepare(ctx, taskID)
	}
}

func (r *Repository) notifyTaskQueuePurged(ctx context.Context, taskID string) {
	r.queuePurgeMu.RLock()
	purger := r.queuePurger
	notifier := r.queuePurgeNotify
	r.queuePurgeMu.RUnlock()
	if purger != nil {
		purger(ctx, taskID)
	}
	if notifier != nil {
		notifier(ctx, taskID)
	}
}

// SetTaskSessionQueuePurgeNotifier registers a post-commit observer for queue
// rows removed by DeleteTaskSession.
func (r *Repository) SetTaskSessionQueuePurgeNotifier(notifier func(context.Context, string, string)) {
	r.queuePurgeMu.Lock()
	defer r.queuePurgeMu.Unlock()
	r.queueSessionPurgeNotify = notifier
}

func (r *Repository) notifyTaskSessionQueuePurged(ctx context.Context, taskID, sessionID string) {
	r.queuePurgeMu.RLock()
	notifier := r.queueSessionPurgeNotify
	r.queuePurgeMu.RUnlock()
	if notifier != nil {
		notifier(ctx, taskID, sessionID)
	}
}

// NewWithDB creates a new SQLite repository with an existing database connection (shared ownership).
func NewWithDB(writer, reader *sqlx.DB, log *logger.Logger) (*Repository, error) {
	return NewWithDBContext(context.Background(), writer, reader, log)
}

// NewWithDBContext creates a repository with an existing database connection
// while observing cancellation at schema-step boundaries and in
// context-aware migration statements. A statement that has already entered
// the database driver can finish before that driver reports cancellation; the
// caller retains pool ownership until this constructor returns.
func NewWithDBContext(ctx context.Context, writer, reader *sqlx.DB, log *logger.Logger) (*Repository, error) {
	return newRepositoryContext(ctx, writer, reader, log, false, true)
}

// NewForStartup defers the workspace app migration until ConfigureWorkspaceApps
// receives the effective Workbench setting.
func NewForStartup(ctx context.Context, writer, reader *sqlx.DB, log *logger.Logger) (*Repository, error) {
	return newRepositoryContext(ctx, writer, reader, log, false, false)
}

// NewWithInitializedDB binds a repository to a database whose complete task
// schema has already been initialized. It does not run startup migrations.
// Callers own the database connection and must guarantee the schema version.
func NewWithInitializedDB(writer, reader *sqlx.DB, log *logger.Logger) *Repository {
	return &Repository{
		db:      writer,
		ro:      reader,
		ownsDB:  false,
		log:     log,
		migrate: db.NewRequiredMigrateLogger(writer, log),
	}
}

// NewReadOnlyWithDB creates a repository over an existing read-only connection
// without initializing or migrating its schema. Write methods remain guarded by
// the connection's SQLite read-only mode.
func NewReadOnlyWithDB(reader *sqlx.DB, log *logger.Logger) *Repository {
	return &Repository{
		db:      reader,
		ro:      reader,
		ownsDB:  false,
		log:     log,
		migrate: db.NewMigrateLogger(reader, log),
	}
}

func newRepository(writer, reader *sqlx.DB, log *logger.Logger, ownsDB bool) (*Repository, error) {
	return newRepositoryContext(context.Background(), writer, reader, log, ownsDB, true)
}

func newRepositoryContext(ctx context.Context, writer, reader *sqlx.DB, log *logger.Logger, ownsDB, workspaceAppsEnabled bool) (*Repository, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	repo := &Repository{
		db:                   writer,
		ro:                   reader,
		ownsDB:               ownsDB,
		workspaceAppsIgnored: !workspaceAppsEnabled,
		log:                  log,
		migrate:              db.NewRequiredMigrateLoggerContext(writer, log, ctx),
	}
	if err := repo.initSchemaContext(ctx); err != nil {
		if ownsDB {
			if closeErr := writer.Close(); closeErr != nil {
				return nil, fmt.Errorf("failed to close database after schema error: %w", closeErr)
			}
		}
		return nil, fmt.Errorf("failed to initialize schema: %w", err)
	}
	return repo, nil
}

// Close closes the database connection
func (r *Repository) Close() error {
	statementErr := errors.Join(r.closeAgentDeliveryReloadStatement(), r.closeAgentDeliveryOwnerStatements(), r.closeAgentDeliveryReceiptStatement())
	if !r.ownsDB {
		return statementErr
	}
	if err := r.db.Close(); err != nil {
		return errors.Join(statementErr, err)
	}
	return statementErr
}

// DB returns the underlying sql.DB instance for shared access
func (r *Repository) DB() *sql.DB {
	return r.db.DB
}

// DBX returns the writer for repositories that share the task database and
// need dialect-aware query rebinding.
func (r *Repository) DBX() *sqlx.DB {
	return r.db
}
