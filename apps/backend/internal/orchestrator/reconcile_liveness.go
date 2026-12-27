package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"

	runtimeapi "github.com/kandev/kandev/internal/agent/runtime"
	runtimekind "github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
)

// rowLivenessProber is the optional capability the orchestrator uses to classify
// an executors_running row's backing-process liveness in a runtime-aware way. It
// is satisfied by the lifecycle adapter (backendapp.lifecycleAdapter).
//
// Kept as a narrow optional interface — type-asserted off s.agentManager like
// executor.ExecutorTypeCapabilities — so the large AgentManagerClient interface
// and its many test mocks don't have to grow a method just for reconciliation.
type rowLivenessProber interface {
	RowLiveness(row *models.ExecutorRunning) models.ProcessLiveness
}

// standaloneLivenessScoper is the optional capability the orchestrator uses to
// take one adopted-server enumeration and reuse it across every row of a
// single reconciliation pass (design 02 "Persistence": "it has two kinds of
// caller, and only one of them is a pass"). Satisfied by the lifecycle
// adapter alongside rowLivenessProber. A caller outside a pass (e.g. the idle
// reclaim path) must keep using rowLivenessProber's context-free RowLiveness,
// which always takes its own fresh enumeration.
//
// Kept as its own narrow optional interface rather than widening
// rowLivenessProber's RowLiveness method, so the 17 existing test doubles
// built around that single-row, context-free signature don't have to change.
type standaloneLivenessScoper interface {
	NewStandaloneLivenessScope(ctx context.Context) interface{}
	RowLivenessScoped(row *models.ExecutorRunning, scope interface{}) models.ProcessLiveness
}

// agentRunningProber preserves runtime probe errors so reclaim can fail
// closed. The legacy boolean method remains the fallback for test doubles and
// adapters that do not expose the richer probe yet.
type agentRunningProber interface {
	ProbeAgentRunningForSession(ctx context.Context, sessionID string) (bool, error)
}

type terminalRuntimeUnavailableConfirmer interface {
	ConfirmTerminalRuntimeUnavailable(ctx context.Context, expected *models.ExecutorRunning) bool
}

type startupCleanupDisposition string

const (
	startupCleanupDispositionStopped       startupCleanupDisposition = "stopped"
	startupCleanupDispositionAlreadyAbsent startupCleanupDisposition = "already_absent"
	startupCleanupDispositionPreserved     startupCleanupDisposition = "preserved"
)

type startupCleanupDecision struct {
	disposition    startupCleanupDisposition
	liveness       string
	stopErrorClass string
	proceed        bool
	expected       bool
}

// classifyStartupCleanup is the single decision matrix for startup stop
// results. Only a typed runtime absence plus confirmed-dead local liveness
// permits cleanup to continue; every uncertain result remains preserved.
func classifyStartupCleanup(err error, liveness models.ProcessLiveness) startupCleanupDecision {
	decision := startupCleanupDecision{
		disposition:    startupCleanupDispositionPreserved,
		liveness:       processLivenessClass(liveness),
		stopErrorClass: "none",
	}
	if err == nil {
		decision.disposition = startupCleanupDispositionStopped
		decision.proceed = true
		return decision
	}
	if stopReportsRuntimeAbsent(err) {
		decision.stopErrorClass = "runtime_not_found"
		if liveness == models.ProcessLivenessDead {
			decision.disposition = startupCleanupDispositionAlreadyAbsent
			decision.proceed = true
			return decision
		}
		decision.expected = true
		return decision
	}
	decision.stopErrorClass = "unexpected"
	return decision
}

func processLivenessClass(liveness models.ProcessLiveness) string {
	switch liveness {
	case models.ProcessLivenessAlive:
		return "alive"
	case models.ProcessLivenessDead:
		return "dead"
	default:
		return "unknown"
	}
}

type startupCleanupReport struct {
	expectedPreservedCount int
	expectedOutcomes       map[string]int
}

func newStartupCleanupReport() *startupCleanupReport {
	return &startupCleanupReport{expectedOutcomes: make(map[string]int)}
}

func (r *startupCleanupReport) recordExpected(running *models.ExecutorRunning, decision startupCleanupDecision) {
	if r == nil {
		return
	}
	key := fmt.Sprintf("disposition=%s,liveness=%s,stop_error=%s,local_pid=%t",
		decision.disposition, decision.liveness, decision.stopErrorClass,
		running != nil && running.LocalPID > 0)
	r.expectedPreservedCount++
	r.expectedOutcomes[key]++
}

func (r *startupCleanupReport) flush(log *logger.Logger) {
	if r == nil || r.expectedPreservedCount == 0 {
		return
	}
	log.Warn("startup runtime cleanup summary",
		zap.Int("expected_preserved_count", r.expectedPreservedCount),
		zap.Any("expected_preserved_outcomes", r.expectedOutcomes))
}

func startupCleanupFields(running *models.ExecutorRunning, decision startupCleanupDecision) []zap.Field {
	fields := []zap.Field{
		zap.String("liveness", decision.liveness),
		zap.String("stop_error_class", decision.stopErrorClass),
		zap.String("disposition", string(decision.disposition)),
		zap.Bool("local_pid_present", running != nil && running.LocalPID > 0),
	}
	if running == nil {
		return fields
	}
	return append(fields,
		zap.String("session_id", running.SessionID),
		zap.String("task_id", running.TaskID),
		zap.String("execution_id", running.AgentExecutionID),
	)
}

// stopReportsRuntimeAbsent accepts only typed runtime/executor absence
// sentinels. Generic lookup errors remain retryable failures.
func stopReportsRuntimeAbsent(err error) bool {
	return errors.Is(err, runtimeapi.ErrNotFound) ||
		errors.Is(err, executor.ErrExecutionNotFound)
}

// rowLiveness classifies a row's backing-process liveness, returning Unknown when
// no prober is wired (unit tests, degraded startup) so a caller never mistakes
// "can't probe" for "dead". The probe is runtime-aware: a local process check
// never runs against a remote/SSH row (#1597 runtime-aware liveness).
func (s *Service) rowLiveness(row *models.ExecutorRunning) models.ProcessLiveness {
	prober, ok := s.agentManager.(rowLivenessProber)
	if !ok || prober == nil {
		return models.ProcessLivenessUnknown
	}
	return prober.RowLiveness(row)
}

// newStandaloneLivenessScope takes one adopted-server enumeration for reuse
// across every row of a single reconciliation pass, when s.agentManager
// implements standaloneLivenessScoper. Returns nil otherwise (unit tests,
// degraded startup, or a caller that doesn't support scoped enumeration);
// rowLivenessScoped treats a nil scope as "fall back to the unscoped probe".
func (s *Service) newStandaloneLivenessScope(ctx context.Context) interface{} {
	scoper, ok := s.agentManager.(standaloneLivenessScoper)
	if !ok || scoper == nil {
		return nil
	}
	return scoper.NewStandaloneLivenessScope(ctx)
}

// rowLivenessScoped classifies row's liveness reusing scope (from
// newStandaloneLivenessScope) when s.agentManager supports it, falling back
// to the ordinary context-free rowLiveness otherwise -- so a caller can
// unconditionally pass whatever newStandaloneLivenessScope returned, even a
// nil one from a prober that doesn't implement the scoped capability.
func (s *Service) rowLivenessScoped(row *models.ExecutorRunning, scope interface{}) models.ProcessLiveness {
	scoper, ok := s.agentManager.(standaloneLivenessScoper)
	if !ok || scoper == nil {
		return s.rowLiveness(row)
	}
	return scoper.RowLivenessScoped(row, scope)
}

// pruneOrRepairExecutorRow enforces the resume-safety deletion invariant
// (#1597 resume-safety invariant) at a reconciliation cleanup site: a row backing
// a resumable session, or holding a resume_token, is repaired in place (never
// deleted); only a row that is neither is pruned.
func (s *Service) pruneOrRepairExecutorRow(ctx context.Context, running *models.ExecutorRunning, sessionState models.TaskSessionState) {
	sessionID := running.SessionID
	if models.RowMustBePreserved(running, sessionState) {
		s.repairDeadRowLiveness(ctx, running)
		return
	}
	if err := s.repo.DeleteExecutorRunningBySessionID(ctx, sessionID); err != nil &&
		!errors.Is(err, models.ErrExecutorRunningNotFound) {
		s.logger.Warn("failed to prune terminal executor row during reconciliation",
			zap.String("session_id", sessionID),
			zap.Error(err))
	}
}

// repairDeadRowLiveness repairs a preserved row so it no longer claims a live
// process — status=stopped, local_pid cleared, resume_token/worktree preserved —
// satisfying #1597's "never leave a row claiming a dead process" expected
// behavior. Best-effort; a missing row is not an error. A pending exact remote
// recovery owner is never repaired as stopped.
func (s *Service) repairDeadRowLiveness(ctx context.Context, running *models.ExecutorRunning) error {
	_, err := s.repairDeadRowLivenessResult(ctx, running)
	return err
}

// Only a committed identity-checked repair proves that this execution was released.
func (s *Service) repairDeadRowLivenessResult(ctx context.Context, running *models.ExecutorRunning) (bool, error) {
	if running != nil && s.hasPendingRemoteRecovery(running.SessionID, running.AgentExecutionID) {
		s.logger.Debug("skipping executor row repair while exact remote recovery owner is pending",
			zap.String("session_id", running.SessionID),
			zap.String("execution_id", running.AgentExecutionID))
		return false, nil
	}
	var err error
	repairer, ok := s.repo.(executionIdentityRepairer)
	if ok {
		err = repairer.RepairExecutorRunningDeadIfCurrent(
			ctx,
			running.SessionID,
			running.AgentExecutionID,
			running.UpdatedAt,
		)
	} else {
		err = s.repo.RepairExecutorRunningDead(ctx, running.SessionID)
	}
	if errors.Is(err, models.ErrExecutorRunningNotFound) || errors.Is(err, models.ErrExecutionRotated) {
		return false, nil
	}
	if err != nil {
		s.logger.Warn("failed to repair executor row liveness during reconciliation",
			zap.String("session_id", running.SessionID),
			zap.Error(err))
	}
	// The repository omits its timestamp predicate when the timestamp is zero.
	return ok && err == nil && running.AgentExecutionID != "" && !running.UpdatedAt.IsZero(), err
}

type executionIdentityRepairer interface {
	RepairExecutorRunningDeadIfCurrent(
		ctx context.Context,
		sessionID, expectedExecutionID string,
		expectedUpdatedAt time.Time,
	) error
}

type executionIdentityCleaner interface {
	CleanupStaleExecutionBySessionIDIfCurrent(
		ctx context.Context,
		sessionID, expectedExecutionID string,
		expectedUpdatedAt time.Time,
	) error
}

type executionIdentityCleanerResult interface {
	CleanupStaleExecutionBySessionIDIfCurrentResult(
		ctx context.Context,
		sessionID, expectedExecutionID string,
		expectedUpdatedAt time.Time,
	) (bool, error)
}

func (s *Service) probeAgentRunning(ctx context.Context, sessionID string) (bool, error) {
	if prober, ok := s.agentManager.(agentRunningProber); ok && prober != nil {
		return prober.ProbeAgentRunningForSession(ctx, sessionID)
	}
	return s.agentManager.IsAgentRunningForSession(ctx, sessionID), nil
}

// idleReclaimDisposition captures why a session is or is not eligible for the
// idle-session reclaim path. Mirrors startupCleanupDisposition's role: keep
// every decision logged and observable without leaking resume tokens.
type idleReclaimDisposition string

const (
	idleReclaimDispositionReclaimed      idleReclaimDisposition = "reclaimed"
	idleReclaimDispositionSkippedState   idleReclaimDisposition = "skipped_state"
	idleReclaimDispositionSkippedLive    idleReclaimDisposition = "skipped_live_runtime"
	idleReclaimDispositionSkippedTurn    idleReclaimDisposition = "skipped_active_turn"
	idleReclaimDispositionSkippedNoToken idleReclaimDisposition = "skipped_no_resume_token"
)

// classifyIdleReclaim is the single decision matrix for the idle-session
// reclaim primitive. Reclaim is fail-closed: only sessions in an idle-yet-
// resumable shape without a live runtime, or a failed/cancelled session, and
// without an active turn proceed. Any uncertain signal falls into a skipped
// disposition and the caller leaves the row untouched.
//
// Why include Completed in the allowed set: the subtask terminal collapse
// in setSessionWaitingForInputIfRequested writes session.state=Completed
// when the agent's last turn did not request input, and the parent task
// has no further use for the provider-runtime reservation. A failed or
// cancelled session can retain its live runtime after the transition; the
// existing cleanup path releases that owner while preserving the session row.
func classifyIdleReclaim(
	sessionState models.TaskSessionState,
	agentRunning, hasActiveTurn, hasResumeToken bool,
	rowStatus string,
) idleReclaimDisposition {
	terminal := false
	switch sessionState {
	case models.TaskSessionStateWaitingForInput,
		models.TaskSessionStateIdle,
		models.TaskSessionStateCompleted:
	case models.TaskSessionStateFailed, models.TaskSessionStateCancelled:
		terminal = true
	default:
		return idleReclaimDispositionSkippedState
	}
	if agentRunning && !terminal {
		return idleReclaimDispositionSkippedLive
	}
	if hasActiveTurn {
		return idleReclaimDispositionSkippedTurn
	}
	// WaitingForInput and Idle rows without a resume token are reclaimed only
	// while their status is running; lifecycle cleanup deletes any other
	// tokenless row and the session could not be resumed.
	if !hasResumeToken && rowStatus != models.ExecutorRunningStatusRunning &&
		models.IsResumableSessionState(sessionState) {
		return idleReclaimDispositionSkippedNoToken
	}
	return idleReclaimDispositionReclaimed
}

// reclaimIdleSession releases the provider-runtime reservation backing an
// idle-yet-resumable or terminal session (state in {WaitingForInput, Idle,
// Completed}) when no live agent process and no active turn can be
// observed. Resume token and worktree path are preserved so a later resume
// can re-attach the session without losing context. Never touches a
// running executor. Synchronous settle points and the periodic reaper use
// the same fail-closed primitive.
//
// Synchronous call sites so far:
//   - setSessionWaitingForInputIfRequested: subtask terminal collapse to
//     Completed when the last agent message did not request input. The
//     child has no further use for the provider runtime.
//   - handleAgentCompleted: after completeTurnForSession, when the
//     session has settled into a non-active terminal/idle state.
//
// Idempotent: a session with no in-memory execution entry returns nil from
// CleanupStaleExecutionBySessionID, and a missing executor row is not an
// error for repairDeadRowLiveness.
func (s *Service) reclaimIdleSession(ctx context.Context, sessionID string) error {
	if sessionID == "" {
		return nil
	}
	if s.messageQueue == nil {
		return s.reclaimIdleSessionAdmitted(ctx, sessionID)
	}
	return s.messageQueue.WithSessionAdmission(ctx, sessionID, func(admittedCtx context.Context) error {
		return s.reclaimIdleSessionAdmitted(admittedCtx, sessionID)
	})
}

func (s *Service) reclaimIdleSessionAdmitted(ctx context.Context, sessionID string) error {
	releaseLifecycleLock, acquired := s.tryAcquireSessionLifecycleLock(sessionID)
	if !acquired {
		return nil
	}
	defer releaseLifecycleLock()
	if s.lspLeases != nil && s.lspLeases.HasActiveLSPLease(sessionID) {
		return nil
	}
	session, running, found, err := s.loadIdleReclaimState(ctx, sessionID)
	if err != nil {
		return err
	}
	if !found {
		return nil
	}
	if s.hasPendingRemoteRecovery(sessionID, running.AgentExecutionID) {
		s.logger.Debug("idle reclaim skipped; exact remote recovery owner is pending",
			zap.String("session_id", sessionID),
			zap.String("execution_id", running.AgentExecutionID))
		return nil
	}
	agentRunning, runtimeAbsent, terminal, probeErr := s.inspectIdleReclaimRuntime(ctx, sessionID, session, running)
	if probeErr != nil {
		s.logger.Warn("idle reclaim skipped; agent liveness probe failed",
			zap.String("session_id", sessionID),
			zap.Error(probeErr))
		return nil
	}
	return s.releaseReclaimableIdleSession(ctx, sessionID, session, running, agentRunning, runtimeAbsent, terminal)
}

func (s *Service) loadIdleReclaimState(
	ctx context.Context,
	sessionID string,
) (*models.TaskSession, *models.ExecutorRunning, bool, error) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		if isTaskSessionNotFound(err) {
			return nil, nil, false, nil
		}
		return nil, nil, false, fmt.Errorf("load session for idle reclaim: %w", err)
	}
	running, err := s.repo.GetExecutorRunningBySessionID(ctx, sessionID)
	if err != nil {
		// A missing executor row means there is nothing to release; skip.
		if errors.Is(err, models.ErrExecutorRunningNotFound) {
			return nil, nil, false, nil
		}
		return nil, nil, false, fmt.Errorf("load executor row for idle reclaim: %w", err)
	}
	return session, running, true, nil
}

func (s *Service) inspectIdleReclaimRuntime(
	ctx context.Context,
	sessionID string,
	session *models.TaskSession,
	running *models.ExecutorRunning,
) (bool, bool, bool, error) {
	runtimeAbsent := false
	terminal := session.State == models.TaskSessionStateFailed || session.State == models.TaskSessionStateCancelled
	if terminal && running.Runtime == runtimekind.RuntimeStandalone {
		if confirmer, ok := s.agentManager.(terminalRuntimeUnavailableConfirmer); ok && confirmer != nil {
			runtimeAbsent = confirmer.ConfirmTerminalRuntimeUnavailable(ctx, running)
		}
	}
	agentRunning := false
	var probeErr error
	if !runtimeAbsent {
		agentRunning, probeErr = s.probeAgentRunning(ctx, sessionID)
	}
	if errors.Is(probeErr, runtimeapi.ErrRuntimeLeaseRetired) && s.rowLiveness(running) == models.ProcessLivenessDead {
		probeErr = nil
		agentRunning = false
	}
	return agentRunning, runtimeAbsent, terminal, probeErr
}

func (s *Service) releaseReclaimableIdleSession(
	ctx context.Context,
	sessionID string,
	session *models.TaskSession,
	running *models.ExecutorRunning,
	agentRunning bool,
	runtimeAbsent bool,
	terminal bool,
) error {
	hasActiveTurn := s.sessionHasActiveTurn(ctx, sessionID)
	decision := classifyIdleReclaim(session.State, agentRunning, hasActiveTurn, running.ResumeToken != "", running.Status)
	if decision != idleReclaimDispositionReclaimed {
		return nil
	}
	if terminal {
		return s.releaseSettledTerminalRuntime(ctx, running, runtimeAbsent)
	}
	return s.releaseIdleRuntime(ctx, running)
}

func (s *Service) releaseSettledTerminalRuntime(ctx context.Context, running *models.ExecutorRunning, runtimeAbsent bool) error {
	if s.sessionHasActiveTurn(ctx, running.SessionID) || !s.terminalReclaimHasNoOtherWork(ctx, running, runtimeAbsent) {
		return nil
	}
	if running.Runtime == runtimekind.RuntimeStandalone {
		// The agent can exit while its instance still owns workspace work.
		return s.releaseTerminalStandalone(ctx, running)
	}
	if s.rowLiveness(running) == models.ProcessLivenessDead {
		return s.repairDeadRowLiveness(ctx, running)
	}
	return nil
}

// releaseIdleRuntime runs while queue admission and the lifecycle lock are held.
func (s *Service) releaseIdleRuntime(ctx context.Context, running *models.ExecutorRunning) error {
	sessionID := running.SessionID
	if s.hasPendingRemoteRecovery(sessionID, running.AgentExecutionID) {
		s.logger.Debug("idle reclaim skipped before cleanup; exact remote recovery owner is pending",
			zap.String("session_id", sessionID),
			zap.String("execution_id", running.AgentExecutionID))
		return nil
	}
	cleaned, cleanupErr := s.cleanupStaleIdleRuntime(ctx, sessionID, running)
	if cleanupErr != nil {
		s.logger.Warn("idle reclaim: cleanup failed; row preserved",
			zap.String("session_id", sessionID),
			zap.Error(cleanupErr))
		return nil
	}
	if s.hasPendingRemoteRecovery(sessionID, running.AgentExecutionID) {
		s.logger.Debug("idle reclaim skipped after cleanup; exact remote recovery owner became pending",
			zap.String("session_id", sessionID),
			zap.String("execution_id", running.AgentExecutionID))
		return nil
	}
	// Skipped cleanup alone provides no evidence that the owner stopped.
	if !cleaned && s.rowLiveness(running) != models.ProcessLivenessDead {
		s.logger.Debug("idle reclaim cleanup skipped without release proof; row preserved",
			zap.String("session_id", sessionID), zap.String("execution_id", running.AgentExecutionID))
		return nil
	}
	repaired, err := s.repairDeadRowLivenessResult(ctx, running)
	if err != nil {
		return fmt.Errorf("repair executor row after idle reclaim: %w", err)
	}
	if cleaned || repaired {
		s.noteIdleRuntimeReleased(ctx, running)
	}
	return nil
}

func (s *Service) cleanupStaleIdleRuntime(
	ctx context.Context,
	sessionID string,
	running *models.ExecutorRunning,
) (bool, error) {
	if resultCleaner, ok := s.agentManager.(executionIdentityCleanerResult); ok {
		return resultCleaner.CleanupStaleExecutionBySessionIDIfCurrentResult(
			ctx, sessionID, running.AgentExecutionID, running.UpdatedAt,
		)
	}
	if cleaner, ok := s.agentManager.(executionIdentityCleaner); ok {
		if err := cleaner.CleanupStaleExecutionBySessionIDIfCurrent(
			ctx, sessionID, running.AgentExecutionID, running.UpdatedAt,
		); err != nil {
			return false, err
		}
		return true, nil
	}
	if err := s.agentManager.CleanupStaleExecutionBySessionID(ctx, sessionID); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) noteIdleRuntimeReleased(ctx context.Context, running *models.ExecutorRunning) {
	if s.hasPendingRemoteRecovery(running.SessionID, running.AgentExecutionID) {
		return
	}
	sessionID := running.SessionID
	// The released runtime was the only owner of this session's workloads.
	// The lifecycle lock is already held, so settle without reacquiring it.
	if !s.settleBackgroundWorkLocked(ctx, sessionID, running.AgentExecutionID) && running.AgentExecutionID != "" {
		s.idleSettlementRetries.Store(sessionID, running.AgentExecutionID)
	}
	s.logger.Info("idle reclaim: provider runtime released; row preserved for resume",
		zap.String("session_id", sessionID),
		zap.String("task_id", running.TaskID),
		zap.Bool("has_resume_token", running.ResumeToken != ""),
		zap.Bool("has_worktree", running.WorktreePath != ""))
}

func (s *Service) releaseTerminalStandalone(ctx context.Context, running *models.ExecutorRunning) error {
	cleaner, ok := s.agentManager.(interface {
		CleanupLiveExecutionIfCurrent(context.Context, string, string, time.Time) (bool, error)
	})
	if !ok {
		return nil
	}
	confirmed, err := cleaner.CleanupLiveExecutionIfCurrent(ctx, running.SessionID, running.AgentExecutionID, running.UpdatedAt)
	if err != nil {
		s.logger.Warn("idle reclaim: cleanup failed; row preserved",
			zap.String("session_id", running.SessionID), zap.Error(err))
		return nil
	}
	if confirmed {
		// Live cleanup already checkpointed the exact stopped row.
		s.noteIdleRuntimeReleased(ctx, running)
		return nil
	}
	if s.rowLiveness(running) == models.ProcessLivenessDead {
		return s.repairDeadRowLiveness(ctx, running)
	}
	return nil
}

func (s *Service) terminalReclaimHasNoOtherWork(ctx context.Context, running *models.ExecutorRunning, runtimeAbsent bool) bool {
	if running.AgentExecutionID == "" || running.UpdatedAt.IsZero() || s.messageQueue == nil {
		return false
	}
	if _, ok := s.repo.(executionIdentityRepairer); !ok {
		return false
	}
	sessionID := running.SessionID
	block, err := s.GetOpenSessionRecoveryBlock(ctx, sessionID)
	if err != nil || block != nil || s.sessionHasKnownIdleWorkBeyondTurn(ctx, sessionID, runtimeAbsent) || s.sessionHasCancellableWorkBeyondTurn(ctx, sessionID) {
		return false
	}
	pending, err := s.messageQueue.HasPendingDispatchForSession(ctx, sessionID)
	return err == nil && !pending
}

func (s *Service) reconcileAbsentTerminalRuntime(ctx context.Context, running *models.ExecutorRunning, scope interface{}) {
	if s.rowLivenessScoped(running, scope) != models.ProcessLivenessDead || s.messageQueue == nil {
		return
	}
	err := s.messageQueue.WithSessionAdmission(ctx, running.SessionID, func(admittedCtx context.Context) error {
		release, acquired := s.tryAcquireSessionLifecycleLock(running.SessionID)
		if !acquired {
			return nil
		}
		defer release()
		current, err := s.repo.GetExecutorRunningBySessionID(admittedCtx, running.SessionID)
		if err != nil {
			return err
		}
		if current == nil || current.AgentExecutionID != running.AgentExecutionID || !current.UpdatedAt.Equal(running.UpdatedAt) {
			return nil
		}
		if s.hasPendingRemoteRecovery(running.SessionID, running.AgentExecutionID) {
			return nil
		}
		if !s.terminalReclaimHasNoOtherWork(admittedCtx, current, true) || s.turnService == nil {
			return nil
		}
		// The runtime is proved absent and no dispatch or recovery owns the
		// previous turn. Close the orphan before recording the exact stop.
		if err := s.turnService.AbandonOpenTurns(admittedCtx, running.SessionID); err != nil {
			return fmt.Errorf("abandon orphan turn before terminal repair: %w", err)
		}
		if s.sessionHasActiveTurn(admittedCtx, running.SessionID) {
			return nil
		}
		return s.repairDeadRowLiveness(admittedCtx, running)
	})
	if err != nil {
		s.logger.Warn("startup terminal runtime repair failed", zap.String("session_id", running.SessionID), zap.Error(err))
	}
}

// sessionHasActiveTurn reports whether the orchestrator has any in-flight
// turn bound to the session. Conservative default (true on lookup error)
// keeps reclaim fail-closed.
func (s *Service) sessionHasActiveTurn(ctx context.Context, sessionID string) bool {
	if s.turnService == nil {
		return true
	}
	turn, err := s.turnService.GetActiveTurn(ctx, sessionID)
	if err != nil {
		return true
	}
	return turn != nil
}
