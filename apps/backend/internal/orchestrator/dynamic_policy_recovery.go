package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/agent/runtime/routingpolicy"
	"github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

type dynamicRouteStateLister interface {
	ListPendingRouteStates(context.Context) ([]dynamicruntime.RouteState, error)
}

type dynamicStartingRouteLister interface {
	ListStartingRouteStates(context.Context) ([]dynamicruntime.RouteState, error)
}

// startDynamicPolicyRecovery restores only durable waits whose dispatch has
// not started. A persisted retrying state is intentionally left for manual
// recovery because a process restart cannot prove whether its launch crossed
// the provider boundary.
func (s *Service) startDynamicPolicyRecovery(ctx context.Context) {
	if s.profileExecutionResolver == nil || !s.profileExecutionResolver.Enabled() {
		return
	}
	lister, ok := s.repo.(dynamicRouteStateLister)
	if !ok {
		return
	}
	recoveryCtx, cancel := context.WithCancel(context.Background())
	s.dynamicRecoveryMu.Lock()
	s.dynamicRecoveryCtx = recoveryCtx
	s.dynamicRecoveryCancel = cancel
	if s.dynamicRecoveryTimers == nil {
		s.dynamicRecoveryTimers = make(map[string]*dynamicRecoveryTimer)
	}
	s.dynamicRecoveryMu.Unlock()
	recoveryLister, hasRecovery := s.repo.(dynamicRecoveryRouteLister)
	var recoveryStates []dynamicruntime.RouteState
	if hasRecovery {
		var recoveryErr error
		recoveryStates, recoveryErr = recoveryLister.ListRecoveryRouteStates(ctx)
		if recoveryErr != nil {
			s.logger.Warn("failed to restore automatic failed-route retries", zap.Error(recoveryErr))
			recoveryStates = nil
		}
	}
	pendingStates, err := lister.ListPendingRouteStates(ctx)
	if err != nil {
		s.logger.Warn("failed to restore dynamic policy recovery deadlines", zap.Error(err))
		return
	}
	conductor := s.dynamicConductorRuntime()
	if conductor == nil {
		return
	}
	plan := conductor.PlanStartupRecovery(ctx, pendingStates, recoveryStates)
	for _, state := range plan.PendingWaits {
		s.scheduleDynamicPolicyRecovery(state.SessionID, state.Generation, state.PolicyStateJSON)
		s.recordDynamicRestartReconciliation(state.SessionID, "pending_wait_restored", state.Generation)
	}
	for _, restore := range plan.FailedRetryRestores {
		s.armFailedRouteAutoRetry(restore.SessionID, restore.Pending)
		s.recordDynamicRestartReconciliation(restore.SessionID, "failed_route_retry_restored", restore.Pending.Generation)
	}
	for _, state := range plan.FailedRetryExpired {
		s.publishFailedRouteRetryTurnFailure(ctx, state.SessionID)
		s.recordDynamicRestartReconciliation(state.SessionID, "failed_route_retry_expired", state.Generation)
	}
}

func (s *Service) recordDynamicRestartReconciliation(sessionID, outcome string, generation int64) {
	var zapLogger *zap.Logger
	if s != nil && s.logger != nil {
		zapLogger = s.logger.Zap()
	}
	dynamicruntime.RecordRestartReconciliation(zapLogger, sessionID, outcome, generation)
}

// reconcileOrphanedDynamicStartingRoutes recovers routes left at "starting"
// with no launch owner: a launch that failed after claiming a generation but
// before reaching a terminal route status (see routeDynamicAgentFailure and
// LaunchDynamicRouteAction) can strand a route this way, and no timer or
// event fires for a durable status that is not a pending wait. A route that
// reached MarkActive is no longer "starting", so this sweep cannot demote a
// healthy idling dynamic session. Dynamic routing disabled means any
// recovery action this sweep produces is guaranteed to fail
// (LaunchDynamicRouteAction returns ErrDynamicRoutingDisabled), so it must
// stay a no-op exactly like startDynamicPolicyRecovery.
func (s *Service) reconcileOrphanedDynamicStartingRoutes(ctx context.Context) {
	if s.profileExecutionResolver == nil || !s.profileExecutionResolver.Enabled() {
		return
	}
	lister, ok := s.repo.(dynamicStartingRouteLister)
	if !ok {
		return
	}
	states, err := lister.ListStartingRouteStates(ctx)
	if err != nil {
		s.logger.Warn("failed to list starting dynamic route states", zap.Error(err))
		return
	}
	snapshots := make(map[string]dynamicruntime.RestartSessionSnapshot, len(states))
	for _, state := range states {
		session, err := s.repo.GetTaskSession(ctx, state.SessionID)
		if err != nil || session == nil {
			continue
		}
		snapshot := dynamicruntime.RestartSessionSnapshot{
			SessionID: state.SessionID, State: string(session.State),
			RouteGeneration:    session.RouteGeneration,
			ExecutionProfileID: session.ExecutionProfileID,
			AgentExecutionID:   session.AgentExecutionID,
		}
		if session.State == models.TaskSessionStateWaitingForInput {
			_, runningErr := s.repo.GetExecutorRunningBySessionID(ctx, session.ID)
			snapshot.HasExecutorRow = runningErr == nil
			snapshot.ExecutorLookupFail = runningErr != nil && !errors.Is(runningErr, models.ErrExecutorRunningNotFound)
		}
		snapshots[state.SessionID] = snapshot
	}
	conductor := s.dynamicConductorRuntime()
	if conductor == nil {
		return
	}
	orphans, err := conductor.ReconcileOrphanedStartingRoutes(ctx, states, snapshots)
	if err != nil {
		s.logger.Warn("failed to reconcile orphaned dynamic starting routes", zap.Error(err))
	}
	for _, orphan := range orphans {
		session, changed := s.projectDynamicRouteActionRequired(
			ctx, orphan.SessionID, orphan.Generation, dynamicruntime.ReasonOrphanedStartingRoute,
		)
		if session != nil && changed {
			updatedAt := session.UpdatedAt
			s.publishTaskSessionStateChanged(
				ctx, session.TaskID, session.ID, session.State, session.State,
				session.ErrorMessage, &updatedAt, session,
			)
		}
		s.recordDynamicRestartReconciliation(orphan.SessionID, "orphaned_starting", orphan.Generation)
	}
}

// dynamicStartingRouteIsStranded reports true only for a WAITING_FOR_INPUT
// session with no executors_running row. A live row or a read error reports
// false, so the session keeps its route.
func (s *Service) dynamicStartingRouteIsStranded(ctx context.Context, session *models.TaskSession) bool {
	if session == nil || session.State != models.TaskSessionStateWaitingForInput {
		return false
	}
	_, err := s.repo.GetExecutorRunningBySessionID(ctx, session.ID)
	return errors.Is(err, models.ErrExecutorRunningNotFound)
}

// isOrphanableDynamicSessionState reports whether a session's current state
// is consistent with "a route claimed as starting has no in-flight launch
// owner". STARTING means a launch was under way when the process that owned
// it stopped; IDLE (office runs only) means the executor was already torn
// down between turns with no successor launched. Every other state either
// already has a live owner (RUNNING), has not attempted a launch for this
// claim yet (CREATED — PrepareSession's background workspace launch claims a
// route ahead of the user's first prompt, which can sit unstarted for a
// long time by design), or is a terminal/parked outcome the ordinary
// session UI already explains (WAITING_FOR_INPUT, COMPLETED, FAILED,
// CANCELLED). Flagging those would put a stale "Retry / Try next / Stop"
// banner on a session with nothing left to recover — including every
// dynamic session that predates MarkActive, which is "starting" for exactly
// this reason and not because anything is actually stuck.
func isOrphanableDynamicSessionState(state models.TaskSessionState) bool {
	return state == models.TaskSessionStateStarting || state == models.TaskSessionStateIdle
}

func (s *Service) stopDynamicPolicyRecovery() {
	s.dynamicRecoveryMu.Lock()
	defer s.dynamicRecoveryMu.Unlock()
	if s.dynamicRecoveryCancel != nil {
		s.dynamicRecoveryCancel()
	}
	for sessionID, entry := range s.dynamicRecoveryTimers {
		entry.timer.Stop()
		delete(s.dynamicRecoveryTimers, sessionID)
	}
	s.dynamicRecoveryCtx = nil
	s.dynamicRecoveryCancel = nil
}

func (s *Service) scheduleDynamicPolicyRecovery(sessionID string, generation int64, rawPolicyState string) {
	if sessionID == "" || generation <= 0 {
		return
	}
	var policyState dynamicruntime.PolicyState
	if err := json.Unmarshal([]byte(rawPolicyState), &policyState); err != nil || policyState.Deadline == nil {
		return
	}
	s.armDynamicRecoveryTimer(sessionID, generation, policyState.Deadline.UTC(), func(ctx context.Context) {
		s.runDynamicPolicyRecovery(ctx, sessionID, generation)
	})
}

// armDynamicRecoveryTimer is the single per-session timer of durable dynamic
// route recovery: a policy wait's deadline or an opted-in automatic
// failed-route retry. A session holds at most one; arming replaces it, except
// that a timer armed for an older route generation never replaces a newer
// one. Every run re-reads the durable route before acting, so a replaced or
// stale timer never acts on a later route state. Nothing is armed before
// startDynamicPolicyRecovery or after stopDynamicPolicyRecovery.
func (s *Service) armDynamicRecoveryTimer(
	sessionID string,
	generation int64,
	due time.Time,
	run func(context.Context),
) {
	s.dynamicRecoveryMu.Lock()
	defer s.dynamicRecoveryMu.Unlock()
	ctx := s.dynamicRecoveryCtx
	if ctx == nil {
		return
	}
	if previous := s.dynamicRecoveryTimers[sessionID]; previous != nil {
		if previous.generation > generation {
			return
		}
		previous.timer.Stop()
	}
	delay := time.Until(due)
	if delay < 0 {
		delay = 0
	}
	timer := time.AfterFunc(delay, func() { run(ctx) })
	s.dynamicRecoveryTimers[sessionID] = &dynamicRecoveryTimer{timer: timer, generation: generation}
}

func (s *Service) runDynamicPolicyRecovery(ctx context.Context, sessionID string, generation int64) {
	s.removeDynamicPolicyRecoveryTimer(sessionID, generation)
	if !s.dynamicPolicyRecoveryActive(ctx) {
		return
	}
	loader, ok := s.repo.(dynamicRouteStateLoader)
	if !ok {
		return
	}
	// Explicit recovery and route actions use the same session lock. Keep the
	// policy claim, session projection, and successor launch in that ownership
	// window so a timer cannot reset a session owned by explicit recovery.
	releaseRouteAction := s.acquireRouteActionOperationLock(sessionID)
	defer releaseRouteAction()
	// The cancel guard protects projection writes. Release it before launch,
	// which takes the session lifecycle lock; keep route-operation ownership.
	lock, release := s.acquireCancelInFlightGuard(sessionID)
	lock.Lock()
	locked := true
	defer func() {
		if locked {
			lock.Unlock()
			release()
		}
	}()
	state, ok := loadDueDynamicPolicyState(ctx, loader, sessionID, generation)
	if !ok {
		return
	}
	if s.rescheduleEarlyDynamicPolicyRecovery(sessionID, generation, state.PolicyStateJSON) {
		return
	}
	resolved, err := s.profileExecutionResolver.ResumePendingRoute(ctx, sessionID, generation)
	if s.handleDynamicPolicyResumeError(ctx, loader, sessionID, generation, err) {
		return
	}
	if !s.persistDynamicPolicyRecovery(ctx, sessionID, generation, resolved) {
		return
	}
	lock.Unlock()
	release()
	locked = false
	if err := s.LaunchDynamicRouteActionForRecovery(ctx, sessionID); err != nil {
		s.markDynamicPolicyRecoveryActionRequired(ctx, sessionID, generation, err)
	}
}

// removeDynamicPolicyRecoveryTimer forgets the timer that is now running. A
// stale timer for an older route generation leaves a newer generation's armed
// timer in place, so stopDynamicPolicyRecovery can still cancel it.
func (s *Service) removeDynamicPolicyRecoveryTimer(sessionID string, generation int64) {
	s.dynamicRecoveryMu.Lock()
	if current := s.dynamicRecoveryTimers[sessionID]; current != nil && current.generation == generation {
		delete(s.dynamicRecoveryTimers, sessionID)
	}
	s.dynamicRecoveryMu.Unlock()
}

// cancelDynamicRecoveryTimer stops only the generation the caller owns, so an
// operator's Stop/Cancel never disarms a newer route's timer.
func (s *Service) cancelDynamicRecoveryTimer(sessionID string, generation int64) {
	s.dynamicRecoveryMu.Lock()
	if current := s.dynamicRecoveryTimers[sessionID]; current != nil && current.generation == generation {
		current.timer.Stop()
		delete(s.dynamicRecoveryTimers, sessionID)
	}
	s.dynamicRecoveryMu.Unlock()
}

func (s *Service) dynamicPolicyRecoveryActive(ctx context.Context) bool {
	return ctx != nil && ctx.Err() == nil &&
		s.profileExecutionResolver != nil && s.profileExecutionResolver.Enabled()
}

func loadDueDynamicPolicyState(
	ctx context.Context,
	loader dynamicRouteStateLoader,
	sessionID string,
	generation int64,
) (*dynamicruntime.RouteState, bool) {
	state, err := loader.LoadRouteState(ctx, sessionID)
	if err != nil || state == nil || state.Generation != generation {
		return nil, false
	}
	if state.Status != string(routingpolicy.DecisionRetry) && state.Status != string(routingpolicy.DecisionWaitForReset) {
		return nil, false
	}
	return state, true
}

func (s *Service) rescheduleEarlyDynamicPolicyRecovery(sessionID string, generation int64, rawPolicyState string) bool {
	deadline := dynamicPolicyDeadline(rawPolicyState)
	if deadline == nil || !time.Now().UTC().Before(*deadline) {
		return false
	}
	s.scheduleDynamicPolicyRecovery(sessionID, generation, rawPolicyState)
	return true
}

func (s *Service) handleDynamicPolicyResumeError(
	ctx context.Context,
	loader dynamicRouteStateLoader,
	sessionID string,
	generation int64,
	err error,
) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, dynamicruntime.ErrExecutionProfileHeld) {
		// The engine returned the route to manual recovery; show it on the
		// session so the operator can skip or release the held profile.
		if session, loadErr := s.repo.GetTaskSession(ctx, sessionID); loadErr == nil {
			s.mirrorDynamicRouteProjection(ctx, session, generation, dynamicRouteStatusActionRequired, "execution_profile_held")
		}
		return true
	}
	if errors.Is(err, dynamicruntime.ErrRecoveryNotDue) {
		if refreshed, loadErr := loader.LoadRouteState(ctx, sessionID); loadErr == nil && refreshed != nil {
			s.scheduleDynamicPolicyRecovery(sessionID, generation, refreshed.PolicyStateJSON)
		}
	}
	if errors.Is(err, dynamicruntime.ErrRecoveryPending) {
		s.mirrorDynamicPolicyRecoveryProjection(ctx, loader, sessionID, generation)
	}
	if !errors.Is(err, dynamicruntime.ErrStaleGeneration) && !errors.Is(err, dynamicruntime.ErrRouteStateNotFound) {
		s.logger.Warn("dynamic policy recovery could not resume route",
			zap.String("session_id", sessionID), zap.Error(err))
	}
	return true
}

func (s *Service) mirrorDynamicPolicyRecoveryProjection(
	ctx context.Context,
	loader dynamicRouteStateLoader,
	sessionID string,
	generation int64,
) {
	if loader == nil || s.repo == nil {
		return
	}
	state, err := loader.LoadRouteState(ctx, sessionID)
	if err != nil || state == nil || state.Generation != generation || state.Status != dynamicRouteStatusActionRequired {
		return
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || session.RouteGeneration != generation {
		return
	}
	s.mirrorDynamicRouteProjection(ctx, session, generation, state.Status, session.RouteReason)
}

func (s *Service) persistDynamicPolicyRecovery(
	ctx context.Context,
	sessionID string,
	generation int64,
	resolved agentruntime.ProfileExecution,
) bool {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || session.RouteGeneration != generation || session.ExecutionProfileID != resolved.ExecutionProfileID {
		return false
	}
	applyDynamicRouteDecisionProjection(session, resolved.Decision)
	session.RouteState = resolved.Decision.Status
	session.State = models.TaskSessionStateCreated
	session.DownstreamACPSessionID = ""
	if err := s.repo.UpdateTaskSession(ctx, session); err != nil {
		s.logger.Warn("failed to persist dynamic policy retry state",
			zap.String("session_id", sessionID), zap.Error(err))
		return false
	}
	return true
}

func dynamicPolicyDeadline(rawPolicyState string) *time.Time {
	var policyState dynamicruntime.PolicyState
	if err := json.Unmarshal([]byte(rawPolicyState), &policyState); err != nil || policyState.Deadline == nil {
		return nil
	}
	deadline := policyState.Deadline.UTC()
	return &deadline
}

func (s *Service) markDynamicPolicyRecoveryActionRequired(
	ctx context.Context, sessionID string, generation int64, launchErr error,
) {
	if s.profileExecutionResolver != nil {
		if err := s.profileExecutionResolver.MarkRouteRecoveryActionRequired(ctx, sessionID, generation); err != nil {
			s.logger.Warn("failed to sync durable route state to action_required after launch failure",
				zap.String("session_id", sessionID), zap.Error(err))
		}
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return
	}
	if session.RouteGeneration != generation {
		return
	}
	session.RouteState = "action_required"
	session.RouteReason = RouteActionLaunchFailedReason
	session.State = models.TaskSessionStateWaitingForInput
	session.ErrorMessage = launchErr.Error()
	session.DownstreamACPSessionID = ""
	if err := s.repo.UpdateTaskSession(ctx, session); err != nil {
		s.logger.Warn("failed to persist dynamic policy launch failure",
			zap.String("session_id", sessionID), zap.Error(err))
	}
}
