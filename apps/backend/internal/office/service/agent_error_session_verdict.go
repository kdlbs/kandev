package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"

	runmodels "github.com/kandev/kandev/internal/runs/models"
)

// defaultAgentErrorVerdictTimeout bounds how long a deferred failure waits for
// a session-state event before the session row is read again.
const defaultAgentErrorVerdictTimeout = 2 * time.Minute

// Session states that decide a deferred failure. Literals mirror the task
// session states published on task_session.state_changed.
const (
	taskSessionStateCreated   = "CREATED"
	taskSessionStateStarting  = "STARTING"
	taskSessionStateFailed    = "FAILED"
	taskSessionStateCancelled = "CANCELLED"
)

const (
	runEventAgentErrorDeferred   = "agent_error.deferred"
	runEventAgentErrorSuperseded = "agent_error.superseded"
)

// agentErrorVerdictState holds the session-verdict guard. A task run's agent
// failure is not made terminal (and no on_agent_error replacement is
// dispatched) until the failed session records a failure verdict. A successor
// launched in the same session, for example by dynamic routing failover, keeps
// the run claimed so the successor's completion settles it instead of a second
// agent repeating the work. The guard is installed only inside Office startup;
// the global run scheduler remains unchanged while Office is disabled.
type agentErrorVerdictState struct {
	timeout  time.Duration
	pending  sync.Map // session ID -> *pendingAgentFailure
	markerMu sync.Mutex
}

type pendingAgentFailure struct {
	runID         string
	data          AgentLifecycleData
	failedAt      time.Time
	mu            sync.Mutex
	timer         *time.Timer
	markerWritten bool
}

// SetAgentErrorVerdictTimeout overrides the re-check delay for a deferred
// failure. Non-positive values restore the default.
func (s *Service) SetAgentErrorVerdictTimeout(timeout time.Duration) {
	s.agentErrorVerdict.timeout = timeout
}

// sessionVerdict classifies a session state observed after an agent failure.
type sessionVerdict int

const (
	sessionVerdictPending    sessionVerdict = iota // the failed execution's state is still current
	sessionVerdictFailed                           // the orchestrator recorded the failure
	sessionVerdictSuperseded                       // a successor owns the session
)

func classifySessionVerdict(state, errorMessage string) sessionVerdict {
	switch state {
	case taskSessionStateFailed, taskSessionStateCancelled:
		return sessionVerdictFailed
	case taskSessionStateWaitingForInput:
		if errorMessage != "" {
			return sessionVerdictFailed
		}
		return sessionVerdictSuperseded
	case "", taskSessionStateCreated, taskSessionStateStarting, taskSessionStateRunning:
		return sessionVerdictPending
	default:
		return sessionVerdictSuperseded
	}
}

func (s *Service) armPendingTimeout(sessionID string, pending *pendingAgentFailure) {
	timer := time.AfterFunc(s.agentErrorVerdictTimeout(), func() {
		s.recheckPendingAgentFailure(context.Background(), sessionID, pending)
	})
	pending.mu.Lock()
	old := pending.timer
	pending.timer = timer
	pending.mu.Unlock()
	if old != nil {
		old.Stop()
	}
}

func (s *Service) parkPendingAgentFailure(
	runID string,
	data AgentLifecycleData,
	failedAt time.Time,
	markerWritten bool,
) *pendingAgentFailure {
	pending := &pendingAgentFailure{
		runID: runID, data: data, failedAt: failedAt, markerWritten: markerWritten,
	}
	// The timer is armed before the entry is published so no taker ever
	// observes a partially initialized entry.
	pending.mu.Lock()
	pending.timer = time.AfterFunc(s.agentErrorVerdictTimeout(), func() {
		s.recheckPendingAgentFailure(context.Background(), data.SessionID, pending)
	})
	pending.mu.Unlock()
	if previous, loaded := s.agentErrorVerdict.pending.Swap(data.SessionID, pending); loaded {
		stopPendingTimer(previous.(*pendingAgentFailure))
	}
	return pending
}

// persistPendingDeferredMarker records the durable pending-failure marker and
// reschedules a bounded retry when persistence fails. The marker must exist
// before a restart can reconcile the parked failure.
func (s *Service) persistPendingDeferredMarker(
	ctx context.Context, sessionID string, pending *pendingAgentFailure,
) {
	if err := s.writePendingDeferredMarker(ctx, sessionID, pending); err != nil {
		s.logger.Warn("deferred Office run failure: pending marker write failed; keeping pending and re-checking",
			zap.String("run_id", pending.runID),
			zap.String("session_id", sessionID),
			zap.Error(err))
		if s.isCurrentPendingAgentFailure(sessionID, pending) {
			s.armPendingTimeout(sessionID, pending)
		}
	}
}

// writePendingDeferredMarker serializes deferred marker writes with superseded
// marker writes and skips writing when another taker already consumed the
// pending entry. That prevents a late deferred marker from overtaking a
// superseded marker and reviving a discarded failure after a restart.
func (s *Service) writePendingDeferredMarker(
	ctx context.Context, sessionID string, pending *pendingAgentFailure,
) error {
	s.agentErrorVerdict.markerMu.Lock()
	defer s.agentErrorVerdict.markerMu.Unlock()
	if !s.isCurrentPendingAgentFailure(sessionID, pending) {
		return nil
	}
	pending.mu.Lock()
	written := pending.markerWritten
	pending.mu.Unlock()
	if written {
		return nil
	}
	if err := s.appendRunEventStrict(ctx, pending.runID, runEventAgentErrorDeferred, "info",
		map[string]interface{}{"session_id": sessionID}); err != nil {
		return err
	}
	pending.mu.Lock()
	pending.markerWritten = true
	pending.mu.Unlock()
	return nil
}

func (s *Service) appendSupersededMarker(ctx context.Context, runID, sessionID string) {
	s.agentErrorVerdict.markerMu.Lock()
	defer s.agentErrorVerdict.markerMu.Unlock()
	if err := s.appendRunEventStrict(ctx, runID, runEventAgentErrorSuperseded, "info",
		map[string]interface{}{"session_id": sessionID}); err != nil {
		s.logger.Warn("deferred Office run failure: superseded marker write failed",
			zap.String("run_id", runID), zap.String("session_id", sessionID), zap.Error(err))
	}
}

// deferAgentFailureUntilSessionVerdict parks the failure while the session has
// not recorded its verdict yet. It returns false when the caller must apply the
// failure now. Exactly one of this call, the session-state handler, the
// bounded re-check, or startup reconciliation takes a parked failure. A session
// read error is not a verdict: the failure stays parked and the bounded
// re-check retries it.
func (s *Service) deferAgentFailureUntilSessionVerdict(
	ctx context.Context, run *runmodels.Run, data AgentLifecycleData, failedAt time.Time,
) bool {
	if data.SessionID == "" || run == nil {
		return false
	}
	pending := s.parkPendingAgentFailure(run.ID, data, failedAt, false)
	state, errorMessage, err := s.repo.GetTaskSessionState(ctx, data.SessionID)
	if err != nil {
		s.logger.Warn("deferred Office run failure: session verdict read failed; keeping pending and re-checking",
			zap.String("run_id", run.ID), zap.String("session_id", data.SessionID), zap.Error(err))
		s.persistPendingDeferredMarker(ctx, data.SessionID, pending)
		return true
	}
	verdict := classifySessionVerdict(state, errorMessage)
	if state == "" || verdict == sessionVerdictFailed {
		// A recorded failure keeps the immediate failure path. Another taker
		// already owns the failure otherwise.
		if s.agentErrorVerdict.pending.CompareAndDelete(data.SessionID, pending) {
			stopPendingTimer(pending)
			return false
		}
		return true
	}
	if verdict == sessionVerdictSuperseded {
		// A clean park or terminal successor verdict is already recorded, so
		// this failure belongs to a predecessor turn and must be consumed
		// instead of failing the successor's run.
		s.takePendingAgentFailure(ctx, data.SessionID, pending, sessionVerdictSuperseded, "")
		return true
	}
	s.logger.Info("deferring Office run failure until the session records its verdict",
		zap.String("run_id", run.ID), zap.String("session_id", data.SessionID))
	s.persistPendingDeferredMarker(ctx, data.SessionID, pending)
	return true
}

func (s *Service) runHasPendingDeferredFailure(ctx context.Context, runID string) (bool, error) {
	if runID == "" {
		return false, nil
	}
	events, err := s.repo.ListRunEvents(ctx, runID, -1, 0)
	if err != nil {
		return false, err
	}
	pending := false
	for _, event := range events {
		switch string(event.EventType) {
		case runEventAgentErrorDeferred:
			pending = true
		case runEventAgentErrorSuperseded:
			pending = false
		}
	}
	return pending, nil
}

// resolvePendingAgentFailure applies the verdict a session-state event carries
// to a failure parked for that session. After a restart the in-memory entry is
// gone; only a run with a durable deferred marker can be reconciled from the
// persisted session, so an ordinary terminal session event never races the
// AgentFailed event's own fallback path.
func (s *Service) resolvePendingAgentFailure(ctx context.Context, data TaskSessionStateData) {
	value, ok := s.agentErrorVerdict.pending.Load(data.SessionID)
	if !ok {
		s.reconcileLateSessionStateFailure(ctx, data)
		return
	}
	pending := value.(*pendingAgentFailure)
	verdict := classifySessionVerdict(data.NewState, data.ErrorMessage)
	if verdict == sessionVerdictPending && data.NewState != taskSessionStateStarting {
		return
	}
	if verdict == sessionVerdictPending {
		// A STARTING write can arrive after AgentFailed even when the session
		// transition itself predates the failed attempt. Use the committed
		// state-write timestamp, not event delivery order, to prove succession.
		stateAt, err := time.Parse(time.RFC3339Nano, data.UpdatedAt)
		if err != nil || pending.failedAt.IsZero() || stateAt.Before(pending.failedAt) {
			return
		}
		// STARTING after the failure is a successor launch in the same session.
		verdict = sessionVerdictSuperseded
	}
	s.takePendingAgentFailure(ctx, data.SessionID, pending, verdict, data.ErrorMessage)
}

// reconcileLateSessionStateFailure settles a failure verdict that arrives
// after a restart, when no in-memory pending entry exists. It only acts for a
// current claimed run carrying a durable pending-failure marker, and checks the
// persisted session state and current claimed-run ownership first. A read error
// keeps the work parked for a bounded retry.
func (s *Service) reconcileLateSessionStateFailure(ctx context.Context, data TaskSessionStateData) {
	if data.TaskID == "" || data.SessionID == "" {
		return
	}
	if classifySessionVerdict(data.NewState, data.ErrorMessage) != sessionVerdictFailed {
		return
	}
	run, err := s.repo.GetClaimedRunByTaskAndSession(ctx, data.TaskID, data.SessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return
	}
	if err != nil {
		s.logger.Warn("late Office session verdict: claimed run lookup failed",
			zap.String("task_id", data.TaskID), zap.String("session_id", data.SessionID), zap.Error(err))
		return
	}
	if run.SessionID == "" || run.SessionID != data.SessionID {
		return
	}
	genuine, err := s.runHasPendingDeferredFailure(ctx, run.ID)
	if err != nil {
		s.logger.Warn("late Office session verdict: pending marker read failed",
			zap.String("run_id", run.ID), zap.Error(err))
		return
	}
	if !genuine {
		return
	}
	state, errorMessage, err := s.repo.GetTaskSessionState(ctx, data.SessionID)
	if err != nil {
		s.parkPendingAgentFailure(run.ID, AgentLifecycleData{
			RunID: run.ID, TaskID: data.TaskID, SessionID: data.SessionID,
			AgentProfileID: run.AgentProfileID, ErrorMessage: data.ErrorMessage,
		}, time.Now().UTC(), true)
		s.logger.Warn("deferred Office run failure: session verdict read failed; re-check rescheduled",
			zap.String("run_id", run.ID), zap.String("session_id", data.SessionID), zap.Error(err))
		return
	}
	s.settleLateSessionVerdict(ctx, run, data, state, errorMessage)
}

func (s *Service) settleLateSessionVerdict(
	ctx context.Context,
	run *runmodels.Run,
	data TaskSessionStateData,
	state, errorMessage string,
) {
	switch classifySessionVerdict(state, errorMessage) {
	case sessionVerdictFailed:
		message := errorMessage
		if message == "" {
			message = data.ErrorMessage
		}
		failureData := AgentLifecycleData{
			RunID: run.ID, TaskID: data.TaskID, SessionID: data.SessionID,
			AgentProfileID: run.AgentProfileID, ErrorMessage: message,
		}
		if err := s.applyDeferredFailure(ctx, run, failureData); err != nil {
			s.logger.Warn("deferred Office run failure could not be applied; re-check rescheduled",
				zap.String("run_id", run.ID), zap.Error(err))
			s.parkPendingAgentFailure(run.ID, failureData, time.Now().UTC(), true)
		}
	case sessionVerdictPending:
		s.parkPendingAgentFailure(run.ID, AgentLifecycleData{
			RunID: run.ID, TaskID: data.TaskID, SessionID: data.SessionID,
			AgentProfileID: run.AgentProfileID, ErrorMessage: data.ErrorMessage,
		}, time.Now().UTC(), true)
	case sessionVerdictSuperseded:
		s.appendSupersededMarker(ctx, run.ID, data.SessionID)
	}
}

// ReconcileAgentErrorSessionVerdicts converges pending deferred failures after
// a restart. Only claimed task runs carrying a durable pending-failure marker
// are candidates; each is checked against persisted session state and current
// claimed-run ownership. A terminal failure settles through the existing
// conditional claim transition, a successor keeps the claim, and a claim or
// session read error keeps the failure parked for bounded retry. A pending
// marker read error aborts startup reconciliation so the next startup retries
// instead of abandoning pending work.
func (s *Service) ReconcileAgentErrorSessionVerdicts(ctx context.Context) error {
	runs, err := s.repo.RunsRepository().ListClaimedTaskRuns(ctx)
	if err != nil {
		return err
	}
	for _, run := range runs {
		if run == nil || run.SessionID == "" {
			continue
		}
		taskID := taskIDFromRunPayload(run.Payload)
		if taskID == "" {
			continue
		}
		genuine, markerErr := s.runHasPendingDeferredFailure(ctx, run.ID)
		if markerErr != nil {
			return fmt.Errorf("read pending failure marker for run %s: %w", run.ID, markerErr)
		}
		if !genuine {
			continue
		}
		if err := s.reconcilePendingRun(ctx, run, taskID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) reconcilePendingRun(ctx context.Context, run *runmodels.Run, taskID string) error {
	current, err := s.repo.GetClaimedRunByTaskAndSession(ctx, taskID, run.SessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		s.parkPendingAgentFailure(run.ID, AgentLifecycleData{
			RunID: run.ID, TaskID: taskID, SessionID: run.SessionID,
			AgentProfileID: run.AgentProfileID,
		}, time.Now().UTC(), true)
		s.logger.Warn("Office session verdict reconciliation: claimed run lookup failed; re-check rescheduled",
			zap.String("run_id", run.ID), zap.String("session_id", run.SessionID), zap.Error(err))
		return nil
	}
	if current.ID != run.ID {
		return nil
	}
	state, errorMessage, err := s.repo.GetTaskSessionState(ctx, run.SessionID)
	if err != nil {
		s.parkPendingAgentFailure(run.ID, AgentLifecycleData{
			RunID: run.ID, TaskID: taskID, SessionID: run.SessionID,
			AgentProfileID: run.AgentProfileID,
		}, time.Now().UTC(), true)
		s.logger.Warn("Office session verdict reconciliation: session read failed; re-check rescheduled",
			zap.String("run_id", run.ID), zap.String("session_id", run.SessionID), zap.Error(err))
		return nil
	}
	switch classifySessionVerdict(state, errorMessage) {
	case sessionVerdictFailed:
		if err := s.applyDeferredFailure(ctx, current, AgentLifecycleData{
			RunID: current.ID, TaskID: taskID, SessionID: run.SessionID,
			AgentProfileID: current.AgentProfileID, ErrorMessage: errorMessage,
		}); err != nil {
			return fmt.Errorf("apply deferred failure for run %s: %w", current.ID, err)
		}
	case sessionVerdictPending:
		s.parkPendingAgentFailure(run.ID, AgentLifecycleData{
			RunID: run.ID, TaskID: taskID, SessionID: run.SessionID,
			AgentProfileID: run.AgentProfileID,
		}, time.Now().UTC(), true)
	case sessionVerdictSuperseded:
		s.appendSupersededMarker(ctx, run.ID, run.SessionID)
	}
	return nil
}

func (s *Service) applyDeferredFailure(ctx context.Context, run *runmodels.Run, data AgentLifecycleData) error {
	if data.RunID == "" {
		data.RunID = run.ID
	}
	if data.AgentProfileID == "" {
		data.AgentProfileID = run.AgentProfileID
	}
	return s.failClaimedTaskRun(ctx, run, data)
}

// agentErrorVerdictTimeout is the effective re-check delay.
func (s *Service) agentErrorVerdictTimeout() time.Duration {
	if s.agentErrorVerdict.timeout > 0 {
		return s.agentErrorVerdict.timeout
	}
	return defaultAgentErrorVerdictTimeout
}

// recheckPendingAgentFailure reads the session again when no state event
// arrived in time. A recorded failure applies the deferred failure; a
// still-live or already-superseded session is consumed as superseded after the
// bounded wait so the run stays claimed for its current execution instead of
// remaining parked forever. A read error is not a verdict: the parked failure
// and its run identity stay in place and a new bounded re-check is scheduled,
// so an unreadable session is neither applied as a failure nor discarded as a
// successor. A failed durable marker write keeps the entry parked and retries
// on the next bounded tick.
func (s *Service) recheckPendingAgentFailure(ctx context.Context, sessionID string, pending *pendingAgentFailure) {
	if !s.isCurrentPendingAgentFailure(sessionID, pending) {
		return
	}
	if err := s.writePendingDeferredMarker(ctx, sessionID, pending); err != nil {
		if s.isCurrentPendingAgentFailure(sessionID, pending) {
			s.armPendingTimeout(sessionID, pending)
			s.logger.Warn("deferred Office run failure: pending marker write failed; re-check rescheduled",
				zap.String("run_id", pending.runID),
				zap.String("session_id", sessionID),
				zap.Error(err))
		}
		return
	}
	if !s.isCurrentPendingAgentFailure(sessionID, pending) {
		return
	}
	state, errorMessage, err := s.repo.GetTaskSessionState(ctx, sessionID)
	if err != nil {
		if s.isCurrentPendingAgentFailure(sessionID, pending) {
			s.armPendingTimeout(sessionID, pending)
			s.logger.Warn("deferred Office run failure: session verdict read failed; re-check rescheduled",
				zap.String("run_id", pending.runID),
				zap.String("session_id", sessionID),
				zap.Error(err))
		}
		return
	}
	verdict := sessionVerdictFailed
	if state == "" || classifySessionVerdict(state, errorMessage) != sessionVerdictFailed {
		verdict = sessionVerdictSuperseded
	}
	s.takePendingAgentFailure(ctx, sessionID, pending, verdict, errorMessage)
}

// isCurrentPendingAgentFailure reports whether the session still parks this
// exact failure. A stale timer callback must not touch a replacement entry.
func (s *Service) isCurrentPendingAgentFailure(sessionID string, pending *pendingAgentFailure) bool {
	value, ok := s.agentErrorVerdict.pending.Load(sessionID)
	return ok && value == pending
}

// hasPendingAgentFailure reports whether a failure is parked for the session.
func (s *Service) hasPendingAgentFailure(sessionID string) bool {
	if sessionID == "" {
		return false
	}
	_, ok := s.agentErrorVerdict.pending.Load(sessionID)
	return ok
}

// dropPendingAgentFailure discards a parked failure once the session's run
// completed through a successor. The pending entry is keyed by session, but a
// completed event names one run: only that run may consume the entry. A
// completion without a trustworthy run identity (legacy task+agent fallback)
// leaves the entry parked, so a delayed completion for a finished run cannot
// erase the next run's failure.
func (s *Service) dropPendingAgentFailure(sessionID, runID string) {
	if sessionID == "" || runID == "" {
		return
	}
	value, loaded := s.agentErrorVerdict.pending.Load(sessionID)
	if !loaded {
		return
	}
	pending := value.(*pendingAgentFailure)
	if pending.runID != runID {
		return
	}
	if s.agentErrorVerdict.pending.CompareAndDelete(sessionID, pending) {
		stopPendingTimer(pending)
	}
}

func (s *Service) takePendingAgentFailure(
	ctx context.Context,
	sessionID string,
	pending *pendingAgentFailure,
	verdict sessionVerdict,
	fallbackMessage string,
) {
	if verdict != sessionVerdictFailed {
		if !s.agentErrorVerdict.pending.CompareAndDelete(sessionID, pending) {
			return
		}
		stopPendingTimer(pending)
		s.logger.Info("Office run failure superseded by a successor in the same session",
			zap.String("run_id", pending.runID), zap.String("session_id", sessionID))
		s.appendSupersededMarker(ctx, pending.runID, sessionID)
		return
	}
	// Verify the claimed run and session ownership before consuming the parked
	// failure. A database read error is not a verdict: keep the failure parked
	// and retry instead of losing it.
	run, err := s.repo.GetClaimedRunByID(ctx, pending.runID)
	if errors.Is(err, sql.ErrNoRows) {
		if s.agentErrorVerdict.pending.CompareAndDelete(sessionID, pending) {
			stopPendingTimer(pending)
		}
		return
	}
	if err != nil {
		s.logger.Warn("deferred Office run failure: claimed run lookup failed; keeping pending",
			zap.String("run_id", pending.runID), zap.Error(err))
		if s.isCurrentPendingAgentFailure(sessionID, pending) {
			s.armPendingTimeout(sessionID, pending)
		}
		return
	}
	if run.SessionID != "" && run.SessionID != sessionID {
		if s.agentErrorVerdict.pending.CompareAndDelete(sessionID, pending) {
			stopPendingTimer(pending)
		}
		s.logger.Info("deferred Office run failure no longer owns the session",
			zap.String("run_id", run.ID), zap.String("session_id", sessionID))
		return
	}
	taskID := taskIDFromRunPayload(run.Payload)
	if !s.pendingFailureStillOwnsClaim(ctx, run, sessionID, taskID, pending) {
		return
	}
	if !s.agentErrorVerdict.pending.CompareAndDelete(sessionID, pending) {
		return
	}
	stopPendingTimer(pending)
	data := pending.data
	if data.RunID == "" {
		data.RunID = run.ID
	}
	if data.TaskID == "" {
		data.TaskID = taskID
	}
	if data.AgentProfileID == "" {
		data.AgentProfileID = run.AgentProfileID
	}
	if data.ErrorMessage == "" {
		data.ErrorMessage = fallbackMessage
	}
	if err := s.applyDeferredFailure(ctx, run, data); err != nil {
		s.logger.Warn("deferred Office run failure could not be applied; keeping pending",
			zap.String("run_id", run.ID), zap.String("session_id", sessionID), zap.Error(err))
		s.requeuePendingFailure(sessionID, pending)
	}
}

func (s *Service) requeuePendingFailure(sessionID string, pending *pendingAgentFailure) {
	if _, loaded := s.agentErrorVerdict.pending.LoadOrStore(sessionID, pending); loaded {
		return
	}
	s.armPendingTimeout(sessionID, pending)
}

func (s *Service) pendingFailureStillOwnsClaim(
	ctx context.Context,
	run *runmodels.Run,
	sessionID, taskID string,
	pending *pendingAgentFailure,
) bool {
	if taskID == "" {
		return true
	}
	current, err := s.repo.GetClaimedRunByTaskAndSession(ctx, taskID, sessionID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		s.logger.Warn("deferred Office run failure: current claim lookup failed; keeping pending",
			zap.String("run_id", run.ID), zap.String("session_id", sessionID), zap.Error(err))
		if s.isCurrentPendingAgentFailure(sessionID, pending) {
			s.armPendingTimeout(sessionID, pending)
		}
		return false
	}
	if err == nil && current.ID != run.ID {
		if s.agentErrorVerdict.pending.CompareAndDelete(sessionID, pending) {
			stopPendingTimer(pending)
		}
		s.logger.Info("deferred Office run failure superseded by a newer claimed run",
			zap.String("run_id", run.ID), zap.String("current_run_id", current.ID))
		return false
	}
	return true
}

func stopPendingTimer(pending *pendingAgentFailure) {
	if pending == nil {
		return
	}
	pending.mu.Lock()
	timer := pending.timer
	pending.timer = nil
	pending.mu.Unlock()
	if timer != nil {
		timer.Stop()
	}
}
