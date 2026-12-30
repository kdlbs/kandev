package routines

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/office/models"
	"github.com/kandev/kandev/internal/office/pause"
	"github.com/kandev/kandev/internal/office/service"
	"github.com/kandev/kandev/internal/office/shared"
	runsservice "github.com/kandev/kandev/internal/runs/service"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

// ErrWakeupAlreadyRequested is the routines-package-local signal that a
// WakeupEnqueuer.CreateWakeupRequest call lost an idempotency race: a
// request for this fire already exists, enqueued by another caller (a
// cron tick and a manual fire landing in the same dedup bucket, for
// example). That is success by another route, not a failure — the
// concrete adapter translates the sqlite layer's
// ErrWakeupIdempotencyConflict into this sentinel so routines never
// imports office/repository/sqlite directly (see routineWakeupAdapter).
// It is not a materialisation failure (AC-OFFICE-ROUTINE-CATCHUP-001.10
// second sentence): a duplicate wakeup request within the same
// wall-clock minute is a successful dedup, so
// materialiseLightweightRoutineRun absorbs it as a terminal "done" run
// rather than failing.
var ErrWakeupAlreadyRequested = errors.New("wakeup request already requested")

// ErrInvalidTrigger indicates a trigger create request that failed
// validation (a client error, not a server failure).
var ErrInvalidTrigger = errors.New("invalid routine trigger")

// Repository is the persistence interface required by RoutineService.
type Repository interface {
	CreateRoutine(ctx context.Context, routine *Routine) error
	// CreateRoutineWithTrigger inserts routine and, when trigger is
	// non-nil, its trigger inside a single transaction: a failed trigger
	// insert rolls the routine back rather than leaving an unscheduled
	// routine behind.
	CreateRoutineWithTrigger(ctx context.Context, routine *Routine, trigger *RoutineTrigger) error
	GetRoutine(ctx context.Context, id string) (*Routine, error)
	ListRoutines(ctx context.Context, workspaceID string) ([]*Routine, error)
	UpdateRoutine(ctx context.Context, routine *Routine) error
	DeleteRoutine(ctx context.Context, id string) error
	TouchRoutineLastRun(ctx context.Context, routineID string, at time.Time) error

	CreateRoutineTrigger(ctx context.Context, t *RoutineTrigger) error
	ListTriggersByRoutineID(ctx context.Context, routineID string) ([]*RoutineTrigger, error)
	ListTriggersByRoutineIDs(ctx context.Context, routineIDs []string) (map[string][]*RoutineTrigger, error)
	GetTriggerByPublicID(ctx context.Context, publicID string) (*RoutineTrigger, error)
	GetDueTriggers(ctx context.Context, now time.Time) ([]*RoutineTrigger, error)
	ClaimTrigger(ctx context.Context, triggerID string, oldNextRunAt time.Time) (bool, error)
	AdvanceTriggerWithoutFiring(ctx context.Context, triggerID string, oldNextRunAt, newNextRunAt time.Time) (bool, error)
	UpdateTriggerNextRun(ctx context.Context, triggerID string, nextRunAt *time.Time) error
	ListStrandedTriggers(ctx context.Context, olderThan time.Time) ([]*RoutineTrigger, error)
	ReconcileTriggerNextRun(ctx context.Context, triggerID string, nextRunAt time.Time) (bool, error)
	DeleteRoutineTrigger(ctx context.Context, id string) error

	CreateRoutineRun(ctx context.Context, run *RoutineRun) error
	ListRoutineRuns(ctx context.Context, routineID string, limit, offset int) ([]*RoutineRun, error)
	ListAllRuns(ctx context.Context, workspaceID string, limit int) ([]*RoutineRun, error)
	GetActiveRunForFingerprint(ctx context.Context, routineID, fingerprint string) (*RoutineRun, error)
	GetRoutineRunByLinkedTaskID(ctx context.Context, taskID string) (*RoutineRun, error)
	UpdateRunStatus(ctx context.Context, runID string, status models.RoutineRunStatus, linkedTaskID string) error
	// UpdateRunStatusIfTaskCreated closes out a run only while it is still
	// task_created, returning whether this call was the one that closed
	// it. Used by both the task-state-driven SyncRunStatus and the
	// concurrency gate's own inline check (applyConcurrencyPolicy), which
	// can both observe the same terminal task; the conditional WHERE
	// clause is what lets exactly one of them win instead of a
	// read-then-write race between them.
	UpdateRunStatusIfTaskCreated(ctx context.Context, runID string, status models.RoutineRunStatus, linkedTaskID string) (bool, error)
	UpdateRunCoalesced(ctx context.Context, runID, coalescedIntoRunID string) error
	// GetTaskTerminalStatus reads a task's real lifecycle state directly
	// (not via the TaskMoved event — see applyConcurrencyPolicy) and
	// reports "" when it is active, "done", "failed", "cancelled", or
	// "missing" for the other outcomes.
	GetTaskTerminalStatus(ctx context.Context, taskID string) (string, error)

	// CreatePauseSkippedRoutineRun records a fire blocked by a workspace
	// pause as a skipped run, keyed on (routine_id, pause_id) so a second
	// blocked fire under the same pause writes no duplicate row.
	CreatePauseSkippedRoutineRun(ctx context.Context, routineID, triggerID, source, pauseID string) (bool, error)

	// InstallCoordinatorRoutine looks up every existing routine at the
	// given (workspace, assignee, canonical name) identity and hands them
	// to decide, all inside one transaction serialized — across every
	// process sharing the database, not merely other goroutines in this
	// one — against every other install for the same identity, bounded to
	// a hard, non-configurable acquisition timeout
	// (AC-OFFICE-COORDINATOR-INSTALL-001.8/.9). matches is supplied in
	// office_routines.created_at, id order. decide may use the given
	// tx-scoped writer to create the routine; any error it returns aborts
	// the transaction unchanged. Deliberately does not also create the
	// canonical trigger — see EnsureCoordinatorTrigger. Returns
	// models.ErrCoordinatorInstallContention when the acquisition bound is
	// reached, or ctx.Err() when the caller's own context ended first
	// (AC-OFFICE-COORDINATOR-INSTALL-001.13).
	InstallCoordinatorRoutine(
		ctx context.Context,
		workspaceID, agentID, canonicalName string,
		decide func(ctx context.Context, matches []*Routine, tx models.CoordinatorInstallTx) error,
	) error

	// EnsureCoordinatorTrigger reads routine's existing triggers and hands
	// them to decide, inside its own transaction serialized against every
	// other call for the same routine id, separately from
	// InstallCoordinatorRoutine's transaction so a trigger-creation failure
	// can never roll back an already-committed routine
	// (AC-OFFICE-COORDINATOR-INSTALL-001.4/.8/.9/.12). decide may use the
	// given tx-scoped writer to create the canonical trigger; any error it
	// returns aborts this transaction only.
	EnsureCoordinatorTrigger(
		ctx context.Context,
		routineID string,
		decide func(ctx context.Context, triggers []*RoutineTrigger, tx models.CoordinatorInstallTx) error,
	) error
}

// WakeupEnqueuer is the slim surface routines need to enqueue + dispatch
// a wakeup-request for the lightweight (taskless) routine flow. Defined
// here (not in office/wakeup) so the routines package depends on
// wakeup only behind an interface — wakeup never imports routines.
//
// Both methods are required: Create persists the wakeup-request row;
// Dispatch hands it to the dispatcher for claim + run creation.
type WakeupEnqueuer interface {
	CreateWakeupRequest(ctx context.Context, req *WakeupRequest) error
	Dispatch(ctx context.Context, requestID string) error
	FailWakeupRequest(ctx context.Context, requestID, reason string) error
}

// WakeupRequest mirrors *office/repository/sqlite.WakeupRequest with the
// minimal field set the routines lightweight path needs to populate.
// Defined locally to keep the routines package's import graph clean —
// wiring in main.go converts to the concrete sqlite type.
type WakeupRequest struct {
	ID             string
	AgentProfileID string
	Source         string
	Reason         string
	Payload        string
	IdempotencyKey string
	RequestedAt    time.Time
	// CausationID is copied from the firing RoutineRun
	// (AC-OFFICE-LOOP-LIVENESS-002.2) so downstream runs and wakeup
	// requests correlate back to the fire that produced them.
	CausationID string
}

// RoutineWorkflowEnsurer materialises (lazily) the routine system
// workflow for a workspace. Heavy routine fires create a fresh task in
// this workflow so auto_start_agent on the start step kicks off the
// agent. The task repo's EnsureRoutineWorkflow satisfies this directly.
type RoutineWorkflowEnsurer interface {
	EnsureRoutineWorkflow(ctx context.Context, workspaceID string) (string, error)
}

// RoutineTaskCreator creates a task pinned to a specific workflow id
// (the routine workflow). Mirrors the office adapter's
// CreateOfficeTaskInWorkflow signature so the binary's existing adapter
// satisfies it for free.
//
// routineID is passed through so the created task carries the
// AC-OFFICE-RUN-CAUSATION-001.24 routine-fire carrier: no creating run,
// so the lineage roots, but the routine attribution still applies to
// whatever run a later task-assigned wake queues off this task.
type RoutineTaskCreator interface {
	CreateOfficeTaskInWorkflow(
		ctx context.Context,
		workspaceID, projectID, assigneeAgentID, workflowID, title, description, routineID string,
	) (string, error)
}

// Required assignments must be written before create-time auto-start can run.
type routineTaskCreatorWithRequirements interface {
	CreateOfficeTaskInWorkflowWithRequirements(context.Context, string, string, string, string, string, string, string, int) (string, error)
}

// RoutineService provides routine CRUD, trigger management, and dispatch logic.
type RoutineService struct {
	repo            Repository
	logger          *logger.Logger
	activity        shared.ActivityLogger
	wakeup          WakeupEnqueuer
	workflowEnsurer RoutineWorkflowEnsurer
	taskCreator     RoutineTaskCreator
	stuckLog        stuckTriggerLog
	pauseGate       shared.PauseGate
	officeGate      shared.OfficeAppGate
}

// NewRoutineService creates a new RoutineService.
func NewRoutineService(repo Repository, log *logger.Logger, activity shared.ActivityLogger) *RoutineService {
	return &RoutineService{
		repo:     repo,
		logger:   log.WithFields(zap.String("component", "routines-service")),
		activity: activity,
	}
}

// SetWakeupEnqueuer wires the wakeup-request dispatcher used by the
// lightweight routine flow. Optional — when nil the lightweight branch
// degrades to a no-op (the run row is created but no wakeup happens).
func (s *RoutineService) SetWakeupEnqueuer(w WakeupEnqueuer) { s.wakeup = w }

// SetWorkflowEnsurer wires the workspace-scoped routine-workflow ensurer
// used by the heavy routine flow. Optional — when nil the heavy branch
// falls back to the lightweight no-task behaviour.
func (s *RoutineService) SetWorkflowEnsurer(e RoutineWorkflowEnsurer) { s.workflowEnsurer = e }

// SetTaskCreator wires the per-workflow task creator used by the heavy
// routine flow. Optional — when nil the heavy branch falls back to
// lightweight behaviour (no task created).
func (s *RoutineService) SetTaskCreator(c RoutineTaskCreator) { s.taskCreator = c }

// SetPauseGate wires the workspace-pause read used to block routine
// dispatch (cron, webhook, and manual all funnel through
// dispatchRoutineRun). Optional — when nil, dispatch is never gated
// (used by tests that don't exercise the kill switch).
func (s *RoutineService) SetPauseGate(g shared.PauseGate) { s.pauseGate = g }

// CoordinatorRoutineName is the canonical name used for the
// pre-installed coordinator-heartbeat routine. The (workspace_id, name,
// cron_expression) triple is the idempotency key for
// CreateDefaultCoordinatorRoutine — re-running it on an agent that
// already owns this routine returns the existing row.
const CoordinatorRoutineName = "Coordinator heartbeat"

// CoordinatorRoutineCron is the cron expression that drives the
// pre-installed coordinator-heartbeat routine: every five minutes.
// Slower than the previous 60s agent-level heartbeat — that's
// deliberate per the spec's cadence change.
const CoordinatorRoutineCron = "*/5 * * * *"

// CreateDefaultCoordinatorRoutine installs the pre-baked
// "Coordinator heartbeat" routine for a coordinator-role agent. The
// shape is described in office-heartbeat-as-routine: lightweight
// (empty task_template), coalesce_if_active, summarize_missed
// with a max of 25, status=active, with a single cron trigger firing
// every five minutes (UTC).
//
// Identity is the (workspace, assignee, canonical name) triple only — never
// a trigger's enabled value, next_run_at, cron expression, or presence
// (AC-OFFICE-COORDINATOR-INSTALL-001.1), so a routine whose trigger
// creation previously failed, or whose trigger was later edited, still
// matches itself instead of being duplicated.
//
// Runs in two separately-locked, separately-committed phases: ensuring the
// routine exists (AC-OFFICE-COORDINATOR-INSTALL-001.2/.3/.12's routine
// half) and, only once that has committed, ensuring its canonical trigger
// exists (AC-OFFICE-COORDINATOR-INSTALL-001.4/.5/.12's trigger half). Kept
// separate so a trigger-creation failure can never roll back an
// already-committed routine.
func (s *RoutineService) CreateDefaultCoordinatorRoutine(
	ctx context.Context, workspaceID, agentID string,
) (*Routine, error) {
	if workspaceID == "" || agentID == "" {
		coordinatorInstallObserved(coordinatorInstallConditionEmptyIdentity, workspaceID, agentID)
		s.logger.Warn("coordinator install rejected: empty identity",
			zap.String("workspace_id", workspaceID), zap.String("agent_id", agentID))
		return nil, fmt.Errorf("create default coordinator routine: workspace_id and agent_id are required")
	}

	now := time.Now().UTC()

	routine, decision, err := s.ensureCoordinatorRoutine(ctx, workspaceID, agentID)
	if err != nil {
		return routine, s.reportCoordinatorLockFailure(workspaceID, agentID, decision, err,
			coordinatorInstallConditionLookupFailed, "coordinator install: identity lookup failed")
	}
	if decision.created {
		coordinatorInstallObserved(coordinatorInstallConditionRoutineCreated, workspaceID, agentID)
		s.logger.Info("coordinator-heartbeat routine created",
			zap.String("workspace_id", workspaceID),
			zap.String("agent_id", agentID),
			zap.String("routine_id", routine.ID))
	}

	var triggerDecision coordinatorInstallDecision
	triggerErr := s.repo.EnsureCoordinatorTrigger(ctx, routine.ID,
		func(ctx context.Context, triggers []*RoutineTrigger, tx models.CoordinatorInstallTx) error {
			triggerDecision.ran = true
			created, derr := s.decideCoordinatorTrigger(ctx, workspaceID, agentID, routine, triggers, tx, now)
			triggerDecision.created = created
			triggerDecision.errored = derr != nil
			return derr
		})
	if triggerErr != nil {
		return routine, s.reportCoordinatorLockFailure(workspaceID, agentID, triggerDecision, triggerErr,
			coordinatorInstallConditionTriggerReadFailed, "coordinator install: read existing routine triggers failed")
	}
	if triggerDecision.created {
		coordinatorInstallObserved(coordinatorInstallConditionTriggerCompleted, workspaceID, agentID)
		s.logger.Info("coordinator install: canonical trigger created",
			zap.String("workspace_id", workspaceID),
			zap.String("agent_id", agentID),
			zap.String("routine_id", routine.ID))
	}
	return routine, nil
}

// coordinatorInstallDecision captures what decide did inside one serialized
// section, independent of whether that section's transaction goes on to
// commit. Reused for both the routine phase (created means a new routine
// row) and the trigger phase (created means a new canonical trigger row),
// which share the same shape.
type coordinatorInstallDecision struct {
	ran     bool
	errored bool
	created bool
}

// ensureCoordinatorRoutine implements
// AC-OFFICE-COORDINATOR-INSTALL-001.2/.3/.12's routine half inside
// InstallCoordinatorRoutine's cross-process lock: no match creates a
// routine; one or more matches selects the earliest (already guaranteed by
// the repository's created_at, id ordering), reporting the duplicate
// before continuing exactly as a single match would. decision.ran is false
// only when InstallCoordinatorRoutine's own identity lookup failed before
// this ever ran; decision.created is only ever true once InstallCoordinatorRoutine
// has returned nil, i.e. once the routine it names has actually committed.
func (s *RoutineService) ensureCoordinatorRoutine(
	ctx context.Context, workspaceID, agentID string,
) (*Routine, coordinatorInstallDecision, error) {
	var result *Routine
	var decision coordinatorInstallDecision
	err := s.repo.InstallCoordinatorRoutine(ctx, workspaceID, agentID, CoordinatorRoutineName,
		func(ctx context.Context, matches []*Routine, tx models.CoordinatorInstallTx) error {
			decision.ran = true
			routine, created, err := s.selectOrCreateCoordinatorRoutine(ctx, workspaceID, agentID, matches, tx)
			result = routine
			decision.created = created
			decision.errored = err != nil
			return err
		})
	return result, decision, err
}

// selectOrCreateCoordinatorRoutine picks the earliest matched routine, or
// creates one when none matched (AC-OFFICE-COORDINATOR-INSTALL-001.2/.3/.12).
// The returned bool reports whether a new routine was created; the caller
// reports that fact only once the enclosing transaction has committed.
func (s *RoutineService) selectOrCreateCoordinatorRoutine(
	ctx context.Context, workspaceID, agentID string, matches []*Routine, tx models.CoordinatorInstallTx,
) (*Routine, bool, error) {
	if len(matches) == 0 {
		routine, err := s.createCoordinatorRoutine(ctx, workspaceID, agentID, tx)
		return routine, err == nil, err
	}
	selected := matches[0]
	if len(matches) > 1 {
		coordinatorInstallObserved(coordinatorInstallConditionDuplicateMatches, workspaceID, agentID)
		s.logger.Warn("coordinator install: more than one routine matched identity",
			zap.String("workspace_id", workspaceID),
			zap.String("agent_id", agentID),
			zap.String("routine_id", selected.ID),
			zap.Int("match_count", len(matches)))
	}
	return selected, false, nil
}

// hasAnyCronTrigger reports whether the routine owns a cron trigger of any
// kind — enabled or not, canonical expression or not. Identity depends on
// this fact alone, never on the trigger's own mutable state
// (AC-OFFICE-COORDINATOR-INSTALL-001.1/.5).
func hasAnyCronTrigger(triggers []*RoutineTrigger) bool {
	for _, t := range triggers {
		if t.Kind == triggerKindCron {
			return true
		}
	}
	return false
}

// createCoordinatorRoutine implements
// AC-OFFICE-COORDINATOR-INSTALL-001.12's routine half: no routine matched
// the identity, so create one. A routine-insert failure creates nothing;
// its canonical trigger is created separately by decideCoordinatorTrigger
// once this commits. The success report belongs to the caller, once the
// enclosing transaction has actually committed.
func (s *RoutineService) createCoordinatorRoutine(
	ctx context.Context, workspaceID, agentID string, tx models.CoordinatorInstallTx,
) (*Routine, error) {
	routine := &Routine{
		ID:                     uuid.New().String(),
		WorkspaceID:            workspaceID,
		Name:                   CoordinatorRoutineName,
		Description:            "Wakes the coordinator on a recurring schedule so it can monitor the workspace, surface blockers, and react to events while no human is driving the loop.",
		TaskTemplate:           "",
		AssigneeAgentProfileID: agentID,
		Status:                 "active",
		ConcurrencyPolicy:      models.ConcurrencyPolicyCoalesceIfActive,
		CatchUpPolicy:          models.CatchUpPolicySummarizeMissed,
		CatchUpMax:             25,
		Variables:              "{}",
	}
	if err := tx.CreateRoutine(ctx, routine); err != nil {
		coordinatorInstallObserved(coordinatorInstallConditionRoutineCreateFailed, workspaceID, agentID)
		s.logger.Warn("coordinator install: create routine failed",
			zap.String("workspace_id", workspaceID), zap.String("agent_id", agentID), zap.Error(err))
		return nil, fmt.Errorf("create coordinator routine: %w", err)
	}
	return routine, nil
}

// decideCoordinatorTrigger implements
// AC-OFFICE-COORDINATOR-INSTALL-001.4/.5/.12's trigger half inside
// EnsureCoordinatorTrigger's cross-process lock: a routine with any cron
// trigger (canonical or not, enabled or disabled) is left untouched and its
// schedule state reported; a routine with no cron trigger at all — whether
// freshly created or a previous install's half-finished routine — gets the
// canonical trigger created. The returned bool reports whether a trigger was
// newly created; the caller reports that fact only once the enclosing
// transaction has committed.
func (s *RoutineService) decideCoordinatorTrigger(
	ctx context.Context, workspaceID, agentID string, routine *Routine,
	triggers []*RoutineTrigger, tx models.CoordinatorInstallTx, now time.Time,
) (bool, error) {
	if hasAnyCronTrigger(triggers) {
		state, _ := ClassifyRoutine(triggers, now)
		coordinatorInstallObserved(coordinatorInstallConditionScheduleState, workspaceID, agentID)
		s.logger.Info("coordinator install: routine already scheduled",
			zap.String("workspace_id", workspaceID),
			zap.String("agent_id", agentID),
			zap.String("routine_id", routine.ID),
			zap.String("schedule_state", string(state)))
		return false, nil
	}
	if err := s.createCanonicalTrigger(ctx, workspaceID, agentID, routine, tx, now); err != nil {
		return false, err
	}
	return true, nil
}

// createCanonicalTrigger inserts the canonical cron trigger for routine:
// enabled, the canonical expression and timezone, and a next_run_at equal
// to the first canonical occurrence strictly after now — the single instant
// CreateDefaultCoordinatorRoutine captured once at the start of the install
// (AC-OFFICE-COORDINATOR-INSTALL-001.4). Shared by the .4 (repair) and .12
// (fresh install) branches, which both require the identical trigger shape.
func (s *RoutineService) createCanonicalTrigger(
	ctx context.Context, workspaceID, agentID string, routine *Routine, tx models.CoordinatorInstallTx, now time.Time,
) error {
	next, err := shared.NextCronTime(CoordinatorRoutineCron, "UTC", now)
	if err != nil {
		coordinatorInstallObserved(coordinatorInstallConditionNextOccurrenceFailed, workspaceID, agentID)
		s.logger.Warn("coordinator install: compute canonical trigger occurrence failed",
			zap.String("workspace_id", workspaceID),
			zap.String("agent_id", agentID),
			zap.String("routine_id", routine.ID),
			zap.Error(err))
		return fmt.Errorf("compute canonical trigger next occurrence: %w", err)
	}
	trigger := &RoutineTrigger{
		ID:             uuid.New().String(),
		RoutineID:      routine.ID,
		Kind:           triggerKindCron,
		CronExpression: CoordinatorRoutineCron,
		Timezone:       "UTC",
		Enabled:        true,
		NextRunAt:      &next,
	}
	if err := tx.CreateRoutineTrigger(ctx, trigger); err != nil {
		coordinatorInstallObserved(coordinatorInstallConditionTriggerCreateFailed, workspaceID, agentID)
		s.logger.Warn("coordinator install: create canonical trigger failed",
			zap.String("workspace_id", workspaceID),
			zap.String("agent_id", agentID),
			zap.String("routine_id", routine.ID),
			zap.Error(err))
		return fmt.Errorf("create coordinator trigger: %w", err)
	}
	return nil
}

// reportCoordinatorLockFailure classifies the error one of the two
// cross-process locks (InstallCoordinatorRoutine or EnsureCoordinatorTrigger)
// returned and reports whichever condition decide had no chance to report
// itself: lock contention (AC-OFFICE-COORDINATOR-INSTALL-001.13), the
// caller's own context ending while waiting (also .13, distinguishable
// from contention), the read that precedes decide failing before decide
// ever ran (AC-OFFICE-COORDINATOR-INSTALL-001.7, via
// fallbackCondition/fallbackMsg), or the serialized transaction failing to
// commit after decide itself succeeded. decision.errored is checked first
// and gates every other case: when decide's own failure path already
// reported its specific condition at its own failure site, nothing here
// reports again, even though classifyCoordinatorInstallWaitErr's
// busy-text/deadline heuristic can independently match decide's own error
// text and would otherwise also match the contention case below.
func (s *RoutineService) reportCoordinatorLockFailure(
	workspaceID, agentID string, decision coordinatorInstallDecision, err error, fallbackCondition, fallbackMsg string,
) error {
	switch {
	case decision.errored:
		// decide already reported at its own failure site; nothing to add.
	case errors.Is(err, models.ErrCoordinatorInstallContention):
		coordinatorInstallObserved(coordinatorInstallConditionContention, workspaceID, agentID)
		s.logger.Warn("coordinator install: lock contention",
			zap.String("workspace_id", workspaceID), zap.String("agent_id", agentID))
	case errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded):
		coordinatorInstallObserved(coordinatorInstallConditionCancelled, workspaceID, agentID)
		s.logger.Warn("coordinator install: context cancelled while waiting",
			zap.String("workspace_id", workspaceID), zap.String("agent_id", agentID))
	case !decision.ran:
		coordinatorInstallObserved(fallbackCondition, workspaceID, agentID)
		s.logger.Warn(fallbackMsg,
			zap.String("workspace_id", workspaceID), zap.String("agent_id", agentID), zap.Error(err))
	default:
		// decide ran and returned nil, so the commit that failed is the
		// only thing that went wrong (AC-OFFICE-COORDINATOR-INSTALL-001.12's
		// "insert fails" branch: the work never became durable).
		coordinatorInstallObserved(coordinatorInstallConditionCommitFailed, workspaceID, agentID)
		s.logger.Warn("coordinator install: commit failed after decide succeeded",
			zap.String("workspace_id", workspaceID), zap.String("agent_id", agentID), zap.Error(err))
	}
	return fmt.Errorf("create default coordinator routine: %w", err)
}

// -- Routine CRUD --

// CreateRoutine creates a new routine in the DB.
func (s *RoutineService) CreateRoutine(ctx context.Context, routine *Routine) error {
	if err := s.repo.CreateRoutine(ctx, routine); err != nil {
		return fmt.Errorf("create routine: %w", err)
	}
	return nil
}

// CreateRoutineWithTrigger creates a routine and its trigger atomically:
// validation runs first, so a rejected trigger (ErrInvalidTrigger) writes
// nothing at all, and the repository commits both rows or neither. This is
// what keeps a failed trigger from leaving a schedule-less routine behind.
func (s *RoutineService) CreateRoutineWithTrigger(
	ctx context.Context, routine *Routine, trigger *RoutineTrigger,
) error {
	if trigger != nil {
		if err := prepareTrigger(trigger, time.Now().UTC()); err != nil {
			return err
		}
	}
	if err := s.repo.CreateRoutineWithTrigger(ctx, routine, trigger); err != nil {
		return fmt.Errorf("create routine: %w", err)
	}
	return nil
}

// GetRoutine returns a routine by ID or name.
func (s *RoutineService) GetRoutine(ctx context.Context, id string) (*Routine, error) {
	return s.GetRoutineFromConfig(ctx, id)
}

// ListRoutines returns all routines for a workspace.
func (s *RoutineService) ListRoutines(ctx context.Context, wsID string) ([]*Routine, error) {
	return s.ListRoutinesFromConfig(ctx, wsID)
}

// UpdateRoutine updates a routine in the DB.
func (s *RoutineService) UpdateRoutine(ctx context.Context, routine *Routine) error {
	if err := s.repo.UpdateRoutine(ctx, routine); err != nil {
		return fmt.Errorf("update routine: %w", err)
	}
	return nil
}

// DeleteRoutine deletes a routine from the DB.
func (s *RoutineService) DeleteRoutine(ctx context.Context, id string) error {
	routine, err := s.GetRoutineFromConfig(ctx, id)
	if err != nil {
		return err
	}
	if err := s.repo.DeleteRoutine(ctx, routine.ID); err != nil {
		return fmt.Errorf("delete routine: %w", err)
	}
	return nil
}

// -- Config read helpers --

// GetRoutineFromConfig looks up a routine by ID or name.
func (s *RoutineService) GetRoutineFromConfig(ctx context.Context, idOrName string) (*Routine, error) {
	if routine, err := s.repo.GetRoutine(ctx, idOrName); err == nil {
		return routine, nil
	}
	routines, err := s.repo.ListRoutines(ctx, "")
	if err != nil {
		return nil, err
	}
	for _, r := range routines {
		if r.Name == idOrName {
			return r, nil
		}
	}
	return nil, fmt.Errorf("routine not found: %s", idOrName)
}

// ListRoutinesFromConfig returns all routines for a workspace.
// An empty workspaceID returns rows across all workspaces.
func (s *RoutineService) ListRoutinesFromConfig(ctx context.Context, workspaceID string) ([]*Routine, error) {
	return s.repo.ListRoutines(ctx, workspaceID)
}

// AttachScheduleState pairs each routine with Task 01's schedule-state
// classification, via one batch trigger read for the whole call so the
// query count does not grow with the number of routines
// (AC-OFFICE-ROUTINE-ARMING-002.7). A routine whose own trigger read fails
// still carries its intent alongside schedule state ScheduleStateUnknown
// (AC-OFFICE-ROUTINE-ARMING-002.12).
func (s *RoutineService) AttachScheduleState(ctx context.Context, list []*Routine) ([]*RoutineWithSchedule, error) {
	ids := make([]string, len(list))
	for i, r := range list {
		ids[i] = r.ID
	}
	classifications, err := ClassifyRoutines(ctx, s.repo, ids, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	out := make([]*RoutineWithSchedule, len(list))
	for i, r := range list {
		c := classifications[r.ID]
		out[i] = &RoutineWithSchedule{Routine: r, ScheduleState: c.State, UnarmedCronTriggers: c.Unarmed}
	}
	return out, nil
}

// -- Trigger management --

// CreateRoutineTrigger creates a trigger and computes next_run_at for cron.
// A cron trigger requires a satisfiable expression: an empty expression, or
// one that can never fire, is rejected here rather than becoming a silent
// no-op or a wrong daily fallback at tick time.
func (s *RoutineService) CreateRoutineTrigger(ctx context.Context, t *RoutineTrigger) error {
	if err := prepareTrigger(t, time.Now().UTC()); err != nil {
		return err
	}
	return s.repo.CreateRoutineTrigger(ctx, t)
}

// prepareTrigger applies the timezone default and, for a cron trigger,
// validates the expression and computes next_run_at. It mutates t on
// success and writes nothing; callers run it before any store write so a
// rejected trigger leaves no partial state.
func prepareTrigger(t *RoutineTrigger, now time.Time) error {
	if t.Timezone == "" {
		t.Timezone = "UTC"
	}
	switch t.Kind {
	case "cron":
		if t.CronExpression == "" {
			return fmt.Errorf("%w: cron trigger requires a cron_expression", ErrInvalidTrigger)
		}
		next, err := shared.NextCronTime(t.CronExpression, t.Timezone, now)
		if err != nil {
			return fmt.Errorf("%w: invalid cron expression: %v", ErrInvalidTrigger, err)
		}
		t.NextRunAt = &next
	case "webhook", "manual":
	default:
		return fmt.Errorf("%w: unsupported trigger kind %q", ErrInvalidTrigger, t.Kind)
	}
	return nil
}

// ListRoutineTriggers returns triggers for a routine.
func (s *RoutineService) ListRoutineTriggers(ctx context.Context, routineID string) ([]*RoutineTrigger, error) {
	return s.repo.ListTriggersByRoutineID(ctx, routineID)
}

// DeleteRoutineTrigger deletes a trigger.
func (s *RoutineService) DeleteRoutineTrigger(ctx context.Context, id string) error {
	return s.repo.DeleteRoutineTrigger(ctx, id)
}

// GetTriggerByPublicID returns a trigger by its public ID (for webhook lookup).
func (s *RoutineService) GetTriggerByPublicID(ctx context.Context, publicID string) (*RoutineTrigger, error) {
	return s.repo.GetTriggerByPublicID(ctx, publicID)
}

// -- Run queries --

// ListRoutineRuns returns paginated runs for a routine.
func (s *RoutineService) ListRoutineRuns(ctx context.Context, routineID string, limit, offset int) ([]*RoutineRun, error) {
	return s.repo.ListRoutineRuns(ctx, routineID, limit, offset)
}

// ListAllRoutineRuns returns recent runs across all routines in a workspace.
func (s *RoutineService) ListAllRoutineRuns(ctx context.Context, wsID string, limit int) ([]*RoutineRun, error) {
	return s.repo.ListAllRuns(ctx, wsID, limit)
}

// -- Dispatch --

// catchUpFallbackInterval is the re-arm interval computeCatchUp uses when
// the elapsed-tick walk fails for a reason other than
// shared.ErrUnsatisfiableCron (AC-OFFICE-ROUTINE-CATCHUP-001.11). The
// failure is deterministic in the trigger's stored (expression, timezone)
// pair, not in the time argument: re-arming to the original due time
// instead would make the trigger due again on the very next 30-second
// scheduler tick, retrying (and failing) forever with no backoff. 24 hours
// caps the trigger at one dispatch a day until it is deleted and recreated.
const catchUpFallbackInterval = 24 * time.Hour

// catchUpReclaimAfter is how stale a claimed-but-never-armed trigger's
// updated_at must be before the reconciliation pass in TickScheduledTriggers
// treats it as abandoned rather than a live claim still mid-tick — enough
// headroom that a claim taken this tick or the previous one is never
// reconciled (AC-OFFICE-ROUTINE-CATCHUP-001.9).
const catchUpReclaimAfter = 60 * time.Second

// TickScheduledTriggers queries due cron triggers, claims and dispatches
// each in ascending (next_run_at, id) order (AC-001.7), then reconciles
// any trigger left claimed-but-unarmed by a process that stopped mid-tick.
func (s *RoutineService) TickScheduledTriggers(ctx context.Context, now time.Time) error {
	service.IncLoopCronTick(now.Format(time.RFC3339))
	triggers, err := s.repo.GetDueTriggers(ctx, now)
	if err != nil {
		return fmt.Errorf("get due triggers: %w", err)
	}
	officeApps := s.tickOfficeApps()
	for _, trigger := range triggers {
		if err := s.processCronTriggerWith(ctx, trigger, now, officeApps); err != nil {
			s.logger.Error("process cron trigger",
				zap.String("trigger_id", trigger.ID), zap.Error(err))
		}
	}
	s.reconcileStrandedTriggers(ctx, now)
	return nil
}

// reconcileStrandedTriggers arms enabled cron triggers whose claim was
// abandoned before the re-arm write landed. It never dispatches a run by
// this path (AC-OFFICE-ROUTINE-CATCHUP-001.9): the row cannot distinguish
// "crashed after claiming" from "crashed after claiming and dispatching",
// and a spurious wake is the more expensive error. A parse failure leaves
// next_run_at null and only warns — no claim was taken by this path, so no
// run is owed and AC-001.11's fallback does not apply.
func (s *RoutineService) reconcileStrandedTriggers(ctx context.Context, now time.Time) {
	stale, err := s.repo.ListStrandedTriggers(ctx, now.Add(-catchUpReclaimAfter))
	if err != nil {
		s.logger.Warn("list stranded triggers", zap.Error(err))
		return
	}
	for _, trigger := range stale {
		next, err := shared.NextCronTime(trigger.CronExpression, trigger.Timezone, now)
		if err != nil {
			s.logger.Warn("reconcile stranded trigger: compute next run",
				zap.String("trigger_id", trigger.ID), zap.Error(err))
			continue
		}
		if _, err := s.repo.ReconcileTriggerNextRun(ctx, trigger.ID, next); err != nil {
			s.logger.Warn("reconcile stranded trigger: arm",
				zap.String("trigger_id", trigger.ID), zap.Error(err))
		}
	}
}

func (s *RoutineService) processCronTrigger(ctx context.Context, trigger *RoutineTrigger, now time.Time) error {
	return s.processCronTriggerWith(ctx, trigger, now, s.officeApp)
}

func (s *RoutineService) processCronTriggerWith(
	ctx context.Context, trigger *RoutineTrigger, now time.Time, officeApps officeAppLookup,
) error {
	if trigger.NextRunAt == nil {
		return nil
	}
	// Read the routine and decide before claiming. A read failure or a
	// missing routine leaves the cursor untouched so the trigger stays due
	// and the next tick retries — the read cannot tell "deleted" from
	// "failed", so acting on either would permanently disarm a trigger
	// whose routine is only temporarily unreadable.
	routine, err := s.GetRoutineFromConfig(ctx, trigger.RoutineID)
	if err != nil {
		if s.stuckLog.shouldLog(trigger.ID, outcomeUnreadableRoutine) {
			s.logger.Error("routine unreadable for due trigger",
				zap.String("trigger_id", trigger.ID), zap.Error(err))
		}
		return nil
	}
	if !models.RoutineStatus(routine.Status).CanFire() {
		return s.suppressCronSlot(ctx, trigger, routine, now)
	}
	if skip, err := s.skipForOffice(ctx, trigger, routine, now, officeApps); skip {
		return err
	}
	claimed, err := s.repo.ClaimTrigger(ctx, trigger.ID, *trigger.NextRunAt)
	if err != nil || !claimed {
		return err
	}
	// The routine was read and approved before the claim, so its workspace
	// is already known at the point where the persisted claim is counted.
	service.IncLoopTriggerClaimed(routine.WorkspaceID)
	result := computeCatchUp(trigger, routine, now)
	if result.Unknown {
		if errors.Is(result.Err, shared.ErrUnsatisfiableCron) {
			// The expression can never fire again. ClaimTrigger already
			// cleared next_run_at; leave it cleared rather than re-arming,
			// which would dispatch nothing but retry (and fail) forever.
			s.logger.Error("cron expression unsatisfiable; trigger permanently disarmed",
				zap.String("trigger_id", trigger.ID), zap.Error(result.Err))
			return result.Err
		}
		// AC-OFFICE-ROUTINE-CATCHUP-001.11: any other computation failure
		// (e.g. an unparseable expression/timezone, or the timezone
		// database being temporarily unavailable) arms next_run_at to
		// now+24h below rather than leaving the trigger disarmed forever
		// or retrying every 30-second tick with no backoff.
		s.logger.Warn("compute routine catch-up failed",
			zap.String("trigger_id", trigger.ID),
			zap.String("cron_expression", trigger.CronExpression),
			zap.Error(result.Err))
	}
	// The claimed tick: UpdateTriggerNextRun below advances the trigger
	// row's next_run_at to the next slot, so trigger.NextRunAt is captured
	// here, before that write, and carried through to the key builder
	// rather than re-read afterward.
	claimedTick := trigger.NextRunAt
	if err := s.repo.UpdateTriggerNextRun(ctx, trigger.ID, &result.NextRunAt); err != nil {
		// AC-001.2: an arming-write failure means this claim dispatches
		// nothing at all; next_run_at is left null for the reconciliation
		// pass (AC-001.9) to arm on a later tick. That tick is lost.
		s.logger.Warn("update trigger next_run_at failed",
			zap.String("trigger_id", trigger.ID), zap.Error(err))
		return fmt.Errorf("arm trigger: %w", err)
	}
	gap := buildGapSummary(routine, result)
	run, err := s.dispatchRoutineRun(ctx, routine, trigger, shared.RoutineSourceCron, nil, "", gap, claimedTick)
	if isBlockedFire(err) {
		return nil
	}
	if err != nil && run != nil {
		// The status flip has one home: whichever branch of dispatch
		// failed, the run created for this claim is marked failed exactly
		// once, here (AC-001.10).
		if updateErr := s.repo.UpdateRunStatus(ctx, run.ID, models.RoutineRunStatusFailed, ""); updateErr != nil {
			s.logger.Warn("mark routine run failed",
				zap.String("run_id", run.ID), zap.Error(updateErr))
		}
	}
	return err
}

// isBlockedFire reports a fire refused on purpose: a confirmed operator pause,
// whose skipped run is already recorded, or Office switched off. Neither is a
// cron-tick failure, and TickScheduledTriggers logs any returned error at
// ERROR, which would page on-call for expected behaviour.
func isBlockedFire(err error) bool {
	return errors.Is(err, shared.ErrWorkspacePaused) || errors.Is(err, shared.ErrOfficeOff)
}

// suppressCronSlot handles a due cron trigger for a routine that does not
// hold a firing status: no claim, no run row, no wakeup, no task. The
// cursor advances to the first slot the trigger's cron expression names
// strictly after now, rather than by one slot from the old cursor, so a
// suppression window collapses in one evaluation instead of being walked.
func (s *RoutineService) suppressCronSlot(
	ctx context.Context, trigger *RoutineTrigger, routine *Routine, now time.Time,
) error {
	next, err := s.computeSuppressionCursor(trigger, now)
	if err != nil {
		if s.stuckLog.shouldLog(trigger.ID, outcomeCursorNotAdvanced) {
			s.logger.Warn("routine cursor not advanced",
				zap.String("trigger_id", trigger.ID), zap.Error(err))
		}
		return nil
	}
	advanced, err := s.repo.AdvanceTriggerWithoutFiring(ctx, trigger.ID, *trigger.NextRunAt, next)
	if err != nil {
		if s.stuckLog.shouldLog(trigger.ID, outcomeCursorNotAdvanced) {
			s.logger.Warn("routine cursor not advanced",
				zap.String("trigger_id", trigger.ID), zap.Error(err))
		}
		return nil
	}
	if !advanced {
		// Lost the compare-and-set: another evaluation already advanced
		// this slot. Not a failure, so nothing is logged.
		return nil
	}
	s.logger.Info("routine slot suppressed",
		zap.String("routine_id", routine.ID),
		zap.String("trigger_id", trigger.ID),
		zap.String("status", routine.Status),
		zap.Time("old_next_run_at", *trigger.NextRunAt),
		zap.Time("new_next_run_at", next))
	return nil
}

// computeSuppressionCursor computes the first slot the trigger's cron
// expression names strictly after now, in the trigger's timezone.
// NextCronTime itself guarantees the returned time is one the expression
// actually names, or reports shared.ErrUnsatisfiableCron — there is no
// separate match check to run here.
func (s *RoutineService) computeSuppressionCursor(trigger *RoutineTrigger, now time.Time) (time.Time, error) {
	return shared.NextCronTime(trigger.CronExpression, trigger.Timezone, now)
}

// catchUpResult is what computeCatchUp returns instead of a bare
// (int, time.Time, error): a single value object so no call site can
// discard a computed re-arm time on the error path.
type catchUpResult struct {
	// ElapsedTicks is >= 1 on success (Unknown false); includes the tick
	// due now. Not meaningful when Unknown is true.
	ElapsedTicks int
	// FirstMissedAt is the armed next_run_at at claim time, read directly
	// rather than derived from the walk so it stays exact under
	// truncation. Zero when ElapsedTicks <= 1.
	FirstMissedAt time.Time
	// Truncated is true only when the walk stopped at the cap with the
	// cursor still at or before the processing instant.
	Truncated bool
	// NextRunAt is strictly after the processing instant on every path,
	// including Unknown — it is never `now`. On Unknown it is the
	// AC-001.11 fallback (now + catchUpFallbackInterval); the caller
	// overrides it with a permanent disarm only for
	// shared.ErrUnsatisfiableCron.
	NextRunAt time.Time
	// Unknown is true when the walk failed; ElapsedTicks, FirstMissedAt
	// and Truncated are not meaningful in that case.
	Unknown bool
	// Err is the underlying cron computation error when Unknown is true.
	// Nil otherwise.
	Err error
}

// computeCatchUp walks cron ticks between trigger.NextRunAt (inclusive —
// that's the tick "due now") and now, capped at
// models.NormaliseCatchUpMax(routine.CatchUpMax). It replaces
// computeRoutineMissed: catch_up_max bounds only how many elapsed ticks are
// counted, never how many runs are dispatched
// (AC-OFFICE-ROUTINE-CATCHUP-001.3).
func computeCatchUp(trigger *RoutineTrigger, routine *Routine, now time.Time) catchUpResult {
	cap := models.NormaliseCatchUpMax(routine.CatchUpMax)
	firstMissedAt := *trigger.NextRunAt
	cursor := firstMissedAt
	elapsed := 0
	for elapsed < cap && !cursor.After(now) {
		elapsed++
		next, err := shared.NextCronTime(trigger.CronExpression, trigger.Timezone, cursor)
		if err != nil {
			return catchUpResult{NextRunAt: now.Add(catchUpFallbackInterval), Unknown: true, Err: err}
		}
		cursor = next
	}
	truncated := false
	if elapsed == cap && !cursor.After(now) {
		// Hit the cap with more pending ticks. Advance the cursor to the
		// next future tick from now so the trigger leaves the catch-up
		// window cleanly, and record the count as a lower bound.
		next, err := shared.NextCronTime(trigger.CronExpression, trigger.Timezone, now)
		if err != nil {
			return catchUpResult{NextRunAt: now.Add(catchUpFallbackInterval), Unknown: true, Err: err}
		}
		cursor = next
		truncated = true
	}
	result := catchUpResult{ElapsedTicks: elapsed, NextRunAt: cursor, Truncated: truncated}
	if elapsed > 1 {
		result.FirstMissedAt = firstMissedAt
	}
	return result
}

// gapSummary is the durable measurement of one claim's gap, threaded from
// processCronTrigger through the dispatch chain into the created run's
// three catch_up_* columns and, for a lightweight routine under the
// summarizing policy, the wakeup payload. A nil *gapSummary means no gap
// summary applies for this claim.
type gapSummary struct {
	MissedTicks int
	FirstMissed time.Time
	Truncated   bool
}

// buildGapSummary decides whether a claim's computed catch-up result
// produces a gap summary. A gap summary exists only when the walk
// succeeded, the policy is summarize_missed, and at least one tick was
// missed — collapsing what would otherwise be several near-identical states
// into one rule (AC-002.1, AC-002.2, AC-002.7, AC-002.11, AC-002.12: manual
// and webhook fires never reach this function, since only processCronTrigger
// calls it).
func buildGapSummary(routine *Routine, result catchUpResult) *gapSummary {
	if result.Unknown {
		return nil // AC-001.6: never report a gap that was not measured.
	}
	if routine.CatchUpPolicy == models.CatchUpPolicySkipMissed {
		return nil // AC-002.7
	}
	missed := result.ElapsedTicks - 1
	if missed < 1 {
		return nil // AC-002.2 (zero missed); AC-002.11 (catch_up_max == 1).
	}
	return &gapSummary{MissedTicks: missed, FirstMissed: result.FirstMissedAt, Truncated: result.Truncated}
}

// DispatchRoutineRun resolves variables, applies concurrency policy, creates run.
//
// PR 3 of office-heartbeat-rework: the legacy `LinkedTaskID = "task-<runID>"`
// placeholder is replaced with two real shapes governed by routine config:
//
//   - lightweight (task_template == "") — taskless. Insert an
//     agent_wakeup_requests row and dispatch via the wakeup dispatcher;
//     the dispatcher creates a fresh taskless run against the assignee
//     agent and runs the existing claim-time coalesce machinery.
//
//   - heavy (task_template != "") — create a real task in the routine
//     system workflow (auto_start_agent on the start step kicks off the
//     agent). LinkedTaskID is the new task's id.
//
// Manual and webhook fires call this directly and never carry a gap
// summary (AC-OFFICE-ROUTINE-CATCHUP-002.12) — gap measurement applies only
// to a cron trigger's armed next_run_at, computed by processCronTrigger.
func (s *RoutineService) DispatchRoutineRun(
	ctx context.Context,
	routine *Routine,
	trigger *RoutineTrigger,
	source string,
	provided map[string]string,
) (*RoutineRun, error) {
	return s.dispatchRoutineRun(ctx, routine, trigger, source, provided, "", nil, nil)
}

// DispatchRoutineRunWithIdempotencyKey dispatches a fire with an explicit
// source request identity. Webhook callers can use this header to make
// retries idempotent without collapsing unrelated deliveries.
func (s *RoutineService) DispatchRoutineRunWithIdempotencyKey(
	ctx context.Context,
	routine *Routine,
	trigger *RoutineTrigger,
	source string,
	provided map[string]string,
	idempotencyKey string,
) (*RoutineRun, error) {
	return s.dispatchRoutineRun(ctx, routine, trigger, source, provided, idempotencyKey, nil, nil)
}

// claimedTick is the scheduled tick processCronTrigger claimed off the
// trigger row before advancing it — the dedup key's occurrence identity
// for a cron fire. It travels as a parameter rather than being re-read
// from the trigger row, which by dispatch time already names the next
// slot. nil for manual/webhook fires, which have no claimed slot.
func (s *RoutineService) dispatchRoutineRun(
	ctx context.Context,
	routine *Routine,
	trigger *RoutineTrigger,
	source string,
	provided map[string]string,
	idempotencyKey string,
	gap *gapSummary,
	claimedTick *time.Time,
) (*RoutineRun, error) {
	now := time.Now().UTC()
	defaults := parseDeclaredDefaults(routine.Variables)
	vars := shared.ResolveVariables(now, defaults, provided)

	tmpl := parseTaskTemplate(routine.TaskTemplate)
	title := taskservice.TruncateTaskTitle(shared.InterpolateTemplate(tmpl.Title, vars))
	description := shared.InterpolateTemplate(tmpl.Description, vars)
	fingerprint := computeFingerprint(title, description, routine.AssigneeAgentProfileID)

	triggerID := ""
	if trigger != nil {
		triggerID = trigger.ID
	}
	payloadJSON, _ := json.Marshal(vars)

	if err := s.checkOfficeApp(ctx, routine.WorkspaceID, routine.ID); err != nil {
		return nil, err
	}
	if err := s.checkPauseGate(ctx, routine.WorkspaceID, routine.ID, triggerID, source); err != nil {
		return nil, err
	}

	run := &RoutineRun{
		RoutineID:           routine.ID,
		TriggerID:           triggerID,
		Source:              source,
		Status:              models.RoutineRunStatusReceived,
		TriggerPayload:      string(payloadJSON),
		DispatchFingerprint: fingerprint,
		StartedAt:           &now,
		// CausationID is minted once per fire (AC-OFFICE-LOOP-LIVENESS-002.1)
		// and copied onto every wakeup request and run this fire produces.
		CausationID: uuid.New().String(),
	}
	if gap != nil {
		missed := gap.MissedTicks
		firstMissed := gap.FirstMissed
		run.CatchUpMissedTicks = &missed
		run.CatchUpFirstMissedAt = &firstMissed
		run.CatchUpTruncated = gap.Truncated
	}
	// The gap summary is written once, here, before applyConcurrencyPolicy
	// runs — a run later marked skipped, coalesced or failed still carries
	// the gap measured for its tick (AC-002.10).
	if err := s.repo.CreateRoutineRun(ctx, run); err != nil {
		return nil, fmt.Errorf("create run: %w", err) // AC-001.12: no run row exists.
	}

	// AC-003.1/AC-003.9 (Review round 3, R3-4): office_loop_routine_run_total
	// counts this fire's CreateRoutineRun above — a write that just
	// succeeded — not whatever applyConcurrencyPolicy/materialiseRoutineRun
	// do afterward. A single deferred increment fires exactly once no
	// matter which return path below is taken, labelled by whatever
	// disposition was reached; it defaults to "failed" (the existing
	// RoutineRunStatus value, not an invented one) so a fire that created
	// a real row but then errored is still counted rather than silently
	// dropped.
	disposition := string(models.RoutineRunStatusFailed)
	defer func() {
		service.IncLoopRoutineRun(routine.WorkspaceID, source, disposition)
	}()

	// AC-OFFICE-LOOP-LIVENESS-001.1: advances last_run_at for every
	// dispatch, whatever disposition the run later reaches — so it must
	// run before applyConcurrencyPolicy, which can short-circuit into a
	// coalesced or skipped return. Errors are logged and counted, never
	// returned (AC-001.7): a routine that fired must not read as having
	// failed to fire because a bookkeeping write lost a lock.
	if err := s.repo.TouchRoutineLastRun(ctx, routine.ID, *run.StartedAt); err != nil {
		service.IncLoopLastRunAtWriteFailed(routine.WorkspaceID)
		s.logger.Warn("touch routine last_run_at",
			zap.String("routine_id", routine.ID), zap.Error(err))
	}

	status, err := s.applyConcurrencyPolicy(ctx, routine, run, fingerprint)
	if err != nil {
		return run, err
	}
	if status != "" {
		disposition = string(status)
		return run, nil
	}

	if err := s.materialiseRoutineRun(ctx, routine, run, tmpl, title, description, vars, source, idempotencyKey, gap, claimedTick); err != nil {
		return run, err
	}
	// A nil error only means materialiseRoutineRun's terminal write
	// succeeded, not that the write it made was a success: the
	// lightweight path finalizes with a nil error even when the wakeup
	// enqueue itself failed, persisting run.Status=failed. Disposition
	// must reflect that instead of assuming "task_created" (the
	// dispatched-successfully label, shared by the heavy path and a
	// lightweight done) whenever this call merely didn't error.
	if run.Status == models.RoutineRunStatusFailed {
		disposition = string(models.RoutineRunStatusFailed)
	} else {
		disposition = string(models.RoutineRunStatusTaskCreated)
	}

	s.logger.Info("routine run dispatched",
		zap.String("routine", routine.Name),
		zap.String("run_id", run.ID),
		zap.String("title", title),
		zap.Bool("heavy", tmpl.Title != ""))
	return run, nil
}

// pausedDispatchError carries the blocking pause record's workspace id and
// reason alongside shared.ErrWorkspacePaused (via Unwrap), so
// writeDispatchError can render AC-OFFICE-KILL-SWITCH-002.3's "include the
// pause reason in the response body" without a second PauseState read —
// which would race a resume between the block decision and the response.
// Every existing errors.Is(err, shared.ErrWorkspacePaused) call site
// (processCronTrigger above, writeDispatchError, scheduler/wakeup) keeps
// matching unchanged, since Unwrap chains to the shared sentinel.
type pausedDispatchError struct {
	workspaceID string
	reason      string
}

func (e *pausedDispatchError) Error() string {
	return shared.ErrWorkspacePaused.Error()
}

func (e *pausedDispatchError) Unwrap() error {
	return shared.ErrWorkspacePaused
}

// checkPauseGate is the shared routine-dispatch gate — the single
// insertion point cron, webhook, and manual fires all pass through via
// dispatchRoutineRun. A confirmed pause records the blocked fire as a
// skipped run (best-effort: an insert failure is logged, not returned,
// since the fire is blocked either way) and returns a *pausedDispatchError
// wrapping shared.ErrWorkspacePaused. A gate-read error writes no row
// (nothing to retry from — the caller gets shared.ErrPauseGateUnavailable
// and the next tick/call tries again) and fails closed. An empty
// workspaceID takes the not-found branch instead: no pause record can name
// the empty workspace, so an unattributed routine proceeds ungated rather
// than failing closed on a gate-read error it has no workspace to apply.
func (s *RoutineService) checkPauseGate(ctx context.Context, workspaceID, routineID, triggerID, source string) error {
	if s.pauseGate == nil || workspaceID == "" {
		return nil
	}
	active, err := s.pauseGate.PauseState(ctx, workspaceID)
	if err != nil {
		pause.RecordGateError("routine_dispatch")
		s.logger.Warn("routine dispatch: pause gate read failed",
			zap.String("routine_id", routineID), zap.Error(err))
		return shared.ErrPauseGateUnavailable
	}
	if active == nil {
		return nil
	}
	pause.RecordBlocked("routine_dispatch")
	if _, err := s.repo.CreatePauseSkippedRoutineRun(ctx, routineID, triggerID, source, active.ID); err != nil {
		s.logger.Warn("routine dispatch: record pause-skipped run failed",
			zap.String("routine_id", routineID), zap.Error(err))
	}
	return &pausedDispatchError{workspaceID: active.WorkspaceID, reason: active.Reason}
}

// materialiseRoutineRun branches on tmpl.Title to choose the lightweight
// (taskless) or heavy (real task) path. The heavy path transitions the
// run to models.RoutineRunStatusTaskCreated and attaches the new task's
// id — that status stays until the linked task reaches a terminal state
// (see SyncRunStatus). The lightweight path has no task to wait on, so
// it resolves to a terminal status (done/failed) immediately; see
// materialiseLightweightRoutineRun.
// gap is forwarded to the lightweight wakeup payload; the heavy path
// doesn't render it — mutating a user's template text with scheduler
// metadata would be a worse contract than leaving the gap on the routine
// run where the API exposes it (AC-002.6).
func (s *RoutineService) materialiseRoutineRun(
	ctx context.Context,
	routine *Routine,
	run *RoutineRun,
	tmpl taskTemplate,
	title, description string,
	vars map[string]string,
	source string,
	idempotencyKey string,
	gap *gapSummary,
	claimedTick *time.Time,
) error {
	if tmpl.Title != "" && s.workflowEnsurer != nil && s.taskCreator != nil {
		return s.materialiseHeavyRoutineRun(ctx, routine, run, title, description)
	}
	return s.materialiseLightweightRoutineRun(ctx, routine, run, vars, source, idempotencyKey, gap, claimedTick)
}

// materialiseHeavyRoutineRun creates a real task in the routine system
// workflow and attaches its id to the routine run. The task lands in
// the workflow's start step where auto_start_agent fires the agent —
// no separate wakeup-request is needed.
func (s *RoutineService) materialiseHeavyRoutineRun(
	ctx context.Context,
	routine *Routine,
	run *RoutineRun,
	title, description string,
) error {
	var template taskTemplate
	if err := json.Unmarshal([]byte(routine.TaskTemplate), &template); err != nil {
		return fmt.Errorf("invalid routine task template: %w", err)
	}
	required := template.RequiredSubtaskCount
	if required < 0 {
		return fmt.Errorf("required subtask count must not be negative")
	}
	workflowID, err := s.workflowEnsurer.EnsureRoutineWorkflow(ctx, routine.WorkspaceID)
	if err != nil {
		return fmt.Errorf("ensure routine workflow: %w", err)
	}
	taskID, err := s.createRoutineTaskWithContext(ctx, routine, workflowID, title, description, template)
	if err != nil {
		return fmt.Errorf("create routine task: %w", err)
	}
	run.Status = models.RoutineRunStatusTaskCreated
	run.LinkedTaskID = taskID
	if err := s.repo.UpdateRunStatus(ctx, run.ID, run.Status, run.LinkedTaskID); err != nil {
		return fmt.Errorf("update run status: %w", err)
	}
	return nil
}

// materialiseLightweightRoutineRun enqueues a wakeup-request for the
// routine assignee with source="routine" and then terminates this run:
// a lightweight routine has no task to wait on, so its own lifecycle
// ends the moment the request is enqueued and handed to the wakeup
// dispatcher. From there the dispatcher owns everything downstream,
// including its own concurrency gate over the same routine policy
// (wakeup/dispatcher.go resolvePolicy/resolveRoutinePolicy) — so this
// run must not sit in an "active" status waiting for that outcome, or
// it permanently blocks the routine's next fire under skip_if_active /
// coalesce_if_active (see the office-routine-runs triage).
//
// Terminal status: `done` once the request is dispatched; `failed` when
// enqueue or dispatch fails. A failed request is marked terminal in the
// wakeup queue because no background poller retries direct dispatch.
// LinkedTaskID stays empty for lightweight runs.
//
// gap, when non-nil, surfaces in the wakeup payload as the gap this claim
// measured (catch-up policy summarize_missed). CreateWakeupRequest and
// Dispatch errors are returned rather than absorbed — the only exception is
// the idempotency-key-conflict sentinel, which is a successful dedup, not a
// failed dispatch, and stays a no-op (AC-OFFICE-ROUTINE-CATCHUP-001.10).
func (s *RoutineService) materialiseLightweightRoutineRun(
	ctx context.Context,
	routine *Routine,
	run *RoutineRun,
	vars map[string]string,
	source string,
	idempotencyKey string,
	gap *gapSummary,
	claimedTick *time.Time,
) error {
	if s.wakeup == nil || routine.AssigneeAgentProfileID == "" {
		return s.finalizeLightweightRun(ctx, run, models.RoutineRunStatusDone)
	}
	idemKey := buildRoutineIdempotencyKey(source, routine.ID, run.TriggerID, idempotencyKey, claimedTick, run.ID)
	payloadStr, _ := marshalRoutinePayload(routine.ID, vars, gap)
	req := &WakeupRequest{
		ID:             uuid.New().String(),
		AgentProfileID: routine.AssigneeAgentProfileID,
		Source:         "routine",
		Reason:         shared.RoutineDispatchReason(run.Source),
		Payload:        payloadStr,
		IdempotencyKey: idemKey,
		RequestedAt:    time.Now().UTC(),
		CausationID:    run.CausationID,
	}
	if err := s.wakeup.CreateWakeupRequest(ctx, req); err != nil {
		if errors.Is(err, ErrWakeupAlreadyRequested) {
			// A request for this explicit fire identity already exists.
			// Another delivery completed the same request.
			return s.finalizeLightweightRun(ctx, run, models.RoutineRunStatusDone)
		}
		s.logger.Warn("create routine wakeup request",
			zap.String("routine", routine.Name), zap.Error(err))
		return s.finalizeLightweightRun(ctx, run, models.RoutineRunStatusFailed)
	}
	service.IncLoopWakeupCreated(routine.WorkspaceID, req.Source)
	if err := s.wakeup.Dispatch(ctx, req.ID); err != nil {
		s.logger.Warn("dispatch routine wakeup request",
			zap.String("routine", routine.Name),
			zap.String("wakeup_id", req.ID),
			zap.Error(err))
		if failErr := s.wakeup.FailWakeupRequest(ctx, req.ID, "dispatch failed"); failErr != nil {
			s.logger.Warn("mark failed routine wakeup request",
				zap.String("routine", routine.Name),
				zap.String("wakeup_id", req.ID),
				zap.Error(failErr))
		}
		if finalizeErr := s.finalizeLightweightRun(ctx, run, models.RoutineRunStatusFailed); finalizeErr != nil {
			return finalizeErr
		}
		return fmt.Errorf("dispatch routine wakeup request: %w", err)
	}
	return s.finalizeLightweightRun(ctx, run, models.RoutineRunStatusDone)
}

// finalizeLightweightRun writes the lightweight run's terminal status.
// LinkedTaskID is always empty for lightweight runs.
func (s *RoutineService) finalizeLightweightRun(
	ctx context.Context, run *RoutineRun, status models.RoutineRunStatus,
) error {
	run.Status = status
	if err := s.repo.UpdateRunStatus(ctx, run.ID, status, ""); err != nil {
		return fmt.Errorf("update run status: %w", err)
	}
	return nil
}

// buildRoutineIdempotencyKey composes the source-level dedup key for a
// routine fire. An explicit request key (a webhook delivery header, say)
// always wins, so distinct event deliveries never collide. Otherwise the
// occurrence identity depends on the source: a cron fire claims a scheduled
// slot off the trigger row (ClaimTrigger's compare-and-swap means exactly
// one RoutineRun exists per slot, so the slot - not the run - is the
// occurrence, and a catch-up collapsing several missed ticks into one fire
// is still one occurrence). A manual or webhook fire claims no slot, so
// RoutineRun.ID is its only durable distinguishing identity, and two such
// fires are two distinct occurrences by design.
//
// A cron source with no claimed tick, or a source this table does not
// recognise, has no occurrence identity to name and goes keyless.
func buildRoutineIdempotencyKey(
	source, routineID, triggerID, explicitKey string, claimedTick *time.Time, routineRunID string,
) string {
	if explicitKey != "" {
		return fmt.Sprintf("routine:%s:%s:%s", routineID, source, explicitKey)
	}
	switch source {
	case shared.RoutineSourceCron:
		if claimedTick == nil {
			runsservice.ReportKeylessEnqueue(shared.RoutineDispatchReason(source), runsservice.KeylessCauseUnresolved, "cron_no_claimed_tick")
			return ""
		}
		return fmt.Sprintf("routine:%s:%s:tick:%d", routineID, triggerID, claimedTick.Unix())
	case "manual", "webhook":
		return fmt.Sprintf("routine:%s:run:%s", routineID, routineRunID)
	default:
		runsservice.ReportKeylessEnqueue(shared.RoutineDispatchReason(source), runsservice.KeylessCauseUnresolved, "unrecognised_routine_source")
		return ""
	}
}

// marshalRoutinePayload renders the wakeup-request payload for a
// routine fire as JSON. The shape mirrors wakeup.RoutinePayload:
// {routine_id, variables, missed_ticks, missed_since, missed_truncated}.
// The three catch-up fields are set together, from gap, only when the
// claim measured at least one missed tick under the summarize_missed
// policy — they state the ticks counted and reported, never the ticks
// fired (only one run is ever dispatched per claim).
func marshalRoutinePayload(routineID string, vars map[string]string, gap *gapSummary) (string, error) {
	body := map[string]any{
		"routine_id": routineID,
	}
	if len(vars) > 0 {
		body["variables"] = vars
	}
	if gap != nil {
		body["missed_ticks"] = gap.MissedTicks
		body["missed_since"] = gap.FirstMissed.UTC().Format(time.RFC3339)
		if gap.Truncated {
			body["missed_truncated"] = true
		}
	}
	b, err := json.Marshal(body)
	if err != nil {
		return "{}", err
	}
	return string(b), nil
}

// selfHealIfTaskTerminal is the pull-based counterpart to SyncRunStatus.
// Reading the linked task's real state here means a heavy run's gate
// self-heals at the next fire even if its task.state_changed event was
// not delivered. An empty LinkedTaskID on a task_created row is never
// produced by current code (materialiseHeavyRoutineRun always sets both
// together), so such a row can only be a stale write from before that
// invariant held. Its fingerprint would otherwise gate every future fire
// forever, so it is closed the same way an absent linked task is.
// Returns active unchanged when it is still genuinely active or its
// state can't be determined. A lookup or close-out failure fails closed,
// leaving the task active until a later fire can retry reconciliation.
// Returns nil once the run closes: the linked task is confirmed
// terminal, archived, or missing, or the run never had one.
func (s *RoutineService) selfHealIfTaskTerminal(
	ctx context.Context, routine *Routine, active *RoutineRun,
) *RoutineRun {
	if active.LinkedTaskID == "" {
		if _, err := s.closeOutRun(ctx, active, "missing"); err != nil {
			s.logger.Warn("close out legacy unlinked active run",
				zap.String("routine", routine.Name), zap.String("run_id", active.ID), zap.Error(err))
			return active
		}
		return nil
	}
	terminalStatus, err := s.repo.GetTaskTerminalStatus(ctx, active.LinkedTaskID)
	if err != nil {
		s.logger.Warn("check linked task terminal state",
			zap.String("routine", routine.Name), zap.String("run_id", active.ID), zap.Error(err))
		return active
	}
	if terminalStatus == "" {
		return active
	}
	if _, err := s.closeOutRun(ctx, active, terminalStatus); err != nil {
		s.logger.Warn("close out stale active run",
			zap.String("routine", routine.Name), zap.String("run_id", active.ID), zap.Error(err))
		return active
	}
	return nil
}

func (s *RoutineService) applyConcurrencyPolicy(
	ctx context.Context,
	routine *Routine,
	run *RoutineRun,
	fingerprint string,
) (models.RoutineRunStatus, error) {
	if routine.ConcurrencyPolicy == models.ConcurrencyPolicyAlwaysCreate {
		return "", nil
	}
	for {
		active, err := s.repo.GetActiveRunForFingerprint(ctx, routine.ID, fingerprint)
		if err != nil {
			return "", fmt.Errorf("check active run: %w", err)
		}
		if active == nil {
			return "", nil
		}
		if repaired := s.selfHealIfTaskTerminal(ctx, routine, active); repaired == nil {
			continue
		} else {
			active = repaired
		}
		switch routine.ConcurrencyPolicy {
		case models.ConcurrencyPolicySkipIfActive:
			_ = s.repo.UpdateRunStatus(ctx, run.ID, models.RoutineRunStatusSkipped, "")
			run.Status = models.RoutineRunStatusSkipped
			return models.RoutineRunStatusSkipped, nil
		case models.ConcurrencyPolicyCoalesceIfActive:
			_ = s.repo.UpdateRunCoalesced(ctx, run.ID, active.ID)
			run.Status = models.RoutineRunStatusCoalesced
			run.CoalescedIntoRunID = active.ID
			return models.RoutineRunStatusCoalesced, nil
		}
	}
}

// FireManual dispatches a routine run from a manual trigger. When the
// routine does not hold a firing status it returns *RoutineNotFiringError
// instead of dispatching — the gate sits here, on the routine this call
// already read, rather than in the handler re-reading it, so the decision
// and the dispatch share one read.
func (s *RoutineService) FireManual(
	ctx context.Context, routineID string, variableValues map[string]string,
) (*RoutineRun, error) {
	routine, err := s.GetRoutineFromConfig(ctx, routineID)
	if err != nil {
		return nil, fmt.Errorf("get routine: %w", err)
	}
	if !models.RoutineStatus(routine.Status).CanFire() {
		return nil, &RoutineNotFiringError{Status: routine.Status}
	}
	return s.DispatchRoutineRun(ctx, routine, nil, "manual", variableValues)
}

// SyncRunStatus closes out the heavy routine run linked to taskID when
// that task reaches a terminal state. This is the writer for the
// terminal side of D2 in the office-routine-runs triage: heavy runs
// stay in RoutineRunStatusTaskCreated (an active gate) until their task
// finishes, and this is what clears the gate. terminalStatus is
// "cancelled" for a cancelled task, "failed" for
// a failed task, and "done" for a completed task. A taskID with no
// linked run is not an error — most tasks aren't routine-created. An
// empty taskID is rejected outright: linked_task_id defaults to "" for
// every lightweight run, so an unguarded lookup would match (and
// rewrite) an arbitrary lightweight run instead of finding nothing.
func (s *RoutineService) SyncRunStatus(ctx context.Context, taskID, terminalStatus string) error {
	if taskID == "" {
		return nil
	}
	run, err := s.repo.GetRoutineRunByLinkedTaskID(ctx, taskID)
	if err != nil {
		return fmt.Errorf("get routine run by linked task: %w", err)
	}
	if run == nil {
		return nil
	}
	_, err = s.closeOutRun(ctx, run, terminalStatus)
	return err
}

// closeOutRun writes a run's terminal status, but only while it is still
// task_created (see Repository.UpdateRunStatusIfTaskCreated) — a replayed
// or racing terminal signal for an already-closed run must not move
// completed_at or flip a terminal result. terminalStatus maps to the
// matching routine-run terminal state. Returns whether this call was the
// one that closed the run.
func (s *RoutineService) closeOutRun(ctx context.Context, run *RoutineRun, terminalStatus string) (bool, error) {
	status := models.RoutineRunStatusDone
	switch terminalStatus {
	case "cancelled":
		status = models.RoutineRunStatusCancelled
	case "failed", "missing":
		status = models.RoutineRunStatusFailed
	}
	closed, err := s.repo.UpdateRunStatusIfTaskCreated(ctx, run.ID, status, run.LinkedTaskID)
	if err != nil {
		return false, fmt.Errorf("update run status: %w", err)
	}
	return closed, nil
}

// -- helpers --

type taskTemplate struct {
	Title                string   `json:"title"`
	Description          string   `json:"description"`
	ProjectID            string   `json:"project_id,omitempty"`
	BlockedBy            []string `json:"blocked_by,omitempty"`
	RequiredSubtaskCount int      `json:"required_subtask_count,omitempty"`
}

func parseTaskTemplate(raw string) taskTemplate {
	var tmpl taskTemplate
	_ = json.Unmarshal([]byte(raw), &tmpl)
	return tmpl
}

func parseDeclaredDefaults(variablesJSON string) map[string]string {
	defaults := make(map[string]string)
	var vars map[string]struct {
		Default string `json:"default"`
	}
	if err := json.Unmarshal([]byte(variablesJSON), &vars); err != nil {
		return defaults
	}
	for k, v := range vars {
		if v.Default != "" {
			defaults[k] = v.Default
		}
	}
	return defaults
}

// computeFingerprint is the dedup key for "an identical unit of work is
// already in flight". Lightweight runs never sit in an active status
// (see materialiseLightweightRoutineRun), so the fingerprint only gates
// heavy runs in practice: it means "a task with this exact rendered
// title, description, and assignee is still open".
func computeFingerprint(title, description, assignee string) string {
	h := sha256.Sum256([]byte(title + "|" + description + "|" + assignee))
	return fmt.Sprintf("%x", h[:16])
}
