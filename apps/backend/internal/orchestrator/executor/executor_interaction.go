package executor

import (
	"context"
	"errors"
	"fmt"
	"github.com/kandev/kandev/internal/sysprompt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/agent/agents"
	runtimeapi "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	agentctlshared "github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
	"github.com/kandev/kandev/internal/worktree"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"go.uber.org/zap"
)

// ErrExecutionChanged reports a stop whose expected concrete execution no
// longer owns the session. The replacement execution is left untouched.
var ErrExecutionChanged = errors.New("session execution changed before stop")

// Stop stops an active execution by session ID
func (e *Executor) Stop(ctx context.Context, sessionID string, reason string, force bool) error {
	session, err := e.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		// A genuinely missing session row means the runtime this stop would
		// target is gone; normalize to the public not-found sentinel so durable
		// cleanup can treat a confirmed-dead local runtime as already stopped.
		// An unrelated store error is NOT reclassified — it stays a plain
		// ErrExecutionNotFound so a transient failure remains retryable.
		if errors.Is(err, models.ErrTaskSessionNotFound) {
			return fmt.Errorf("%w: %w: %w", ErrExecutionNotFound, runtimeapi.ErrNotFound, err)
		}
		return ErrExecutionNotFound
	}
	return e.stopWithSession(ctx, session, reason, force)
}

// StopLoaded stops a session from an already loaded row. It avoids a second
// repository read when the caller already inspected the row for routing.
func (e *Executor) StopLoaded(
	ctx context.Context,
	session *models.TaskSession,
	reason string,
	force bool,
) error {
	if session == nil {
		return ErrExecutionNotFound
	}
	return e.stopWithSession(ctx, session, reason, force)
}

// StopExpected stops the session only while expectedExecutionID is still its
// live execution. An empty expectation means no live execution may exist, so
// a replacement that appeared after the caller's decision is never stopped.
func (e *Executor) StopExpected(
	ctx context.Context,
	sessionID, expectedExecutionID, reason string,
	force bool,
) error {
	session, err := e.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		if errors.Is(err, models.ErrTaskSessionNotFound) {
			return fmt.Errorf("%w: %w: %w", ErrExecutionNotFound, runtimeapi.ErrNotFound, err)
		}
		return ErrExecutionNotFound
	}
	sessionLock := e.getSessionLock(session.ID)
	sessionLock.Lock()
	defer sessionLock.Unlock()
	executionID, err := e.resolveExecutionIDForStop(ctx, session.ID)
	if err != nil {
		return err
	}
	if expectedExecutionID == "" || executionID != expectedExecutionID {
		return fmt.Errorf("%w: expected %q, found %q", ErrExecutionChanged, expectedExecutionID, executionID)
	}
	return e.stopWithSessionExecution(ctx, session, executionID, reason, force, true)
}

// StopExecutionExpected stops only the exact live execution id. The conductor
// owns selecting and fencing the predecessor; the runtime must never resolve a
// replacement execution from a stale session snapshot for this stop.
func (e *Executor) StopExecutionExpected(
	ctx context.Context,
	_ string,
	expectedExecutionID, reason string,
	force bool,
) error {
	if expectedExecutionID == "" {
		return ErrExecutionNotFound
	}
	return e.StopExecution(ctx, expectedExecutionID, reason, force)
}

// StopSessionSynchronously cancels a session and waits for its agent process to
// stop. Durable task cleanup uses this optional capability before it removes a
// worktree, so an agent cannot continue writing into the audited directory
// after cleanup starts. Interactive callers keep the legacy asynchronous Stop
// behavior.
func (e *Executor) StopSessionSynchronously(ctx context.Context, sessionID, reason string, force bool) error {
	session, err := e.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		if !errors.Is(err, models.ErrTaskSessionNotFound) {
			return ErrExecutionNotFound
		}
		err = e.stopMissingSessionSynchronously(ctx, sessionID, reason, force, err)
		if runtimeapi.IsNotFound(err) {
			return nil
		}
		return err
	}
	result, err := e.StopSessionDetailed(ctx, session, reason, force)
	if err != nil {
		if runtimeapi.IsNotFound(err) {
			return nil
		}
		return err
	}
	if result.ExecutionID == "" {
		return nil
	}
	return e.stopExecutionIfPresent(ctx, result.ExecutionID, reason, force)
}

// CompleteSessionSynchronously stops the runtime for a session that finished
// normally and records COMPLETED with no error text. The setup task uses this
// when a passing check saves its setup so the task conversation ends cleanly.
func (e *Executor) CompleteSessionSynchronously(ctx context.Context, sessionID, reason string, force bool) error {
	session, err := e.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		if !errors.Is(err, models.ErrTaskSessionNotFound) {
			return ErrExecutionNotFound
		}
		err = e.stopMissingSessionSynchronously(ctx, sessionID, reason, force, err)
		if runtimeapi.IsNotFound(err) {
			return nil
		}
		return err
	}
	result, err := e.completeSession(ctx, session, reason, force)
	if err != nil {
		if runtimeapi.IsNotFound(err) {
			return nil
		}
		return err
	}
	if result.ExecutionID == "" {
		if _, _, stateErr := e.transitionSessionState(
			ctx, session.TaskID, session.ID, models.TaskSessionStateCompleted, "",
		); stateErr != nil {
			return fmt.Errorf("complete session %q: %w", session.ID, stateErr)
		}
		return nil
	}
	return e.stopExecutionIfPresent(ctx, result.ExecutionID, reason, force)
}

func (e *Executor) stopMissingSessionSynchronously(
	ctx context.Context, sessionID, reason string, force bool, sessionErr error,
) error {
	// Task deletion can remove the session row before the durable cleanup
	// worker runs. Still ask the lifecycle manager for the exact execution so a
	// late process cannot keep writing to the worktree.
	executionID, lookupErr := e.agentManager.GetExecutionIDForSession(ctx, sessionID)
	switch {
	case lookupErr == nil && executionID != "":
		return e.stopExecutionIfPresent(ctx, executionID, reason, force)
	case executionID == "" || errors.Is(lookupErr, lifecycle.ErrNoExecutionForSession):
		return fmt.Errorf("%w: %w: %w", ErrExecutionNotFound, runtimeapi.ErrNotFound, sessionErr)
	default:
		return fmt.Errorf("%w: lookup execution for session %q: %w", ErrExecutionNotFound, sessionID, lookupErr)
	}
}

func (e *Executor) stopExecutionIfPresent(ctx context.Context, executionID, reason string, force bool) error {
	err := e.StopExecution(ctx, executionID, reason, force)
	if runtimeapi.IsNotFound(err) {
		return nil
	}
	return err
}

// SessionStopResult describes the synchronous, logical portion of a stop. A
// true Changed value means CANCELLED was accepted and runtime teardown is ready
// to be scheduled. FinalState is empty when no live execution exists.
type SessionStopResult struct {
	Changed     bool
	FinalState  models.TaskSessionState
	ExecutionID string
	teardown    func()
}

// ScheduleTeardown starts the detached runtime teardown prepared by
// StopSessionDetailed. It is intentionally explicit so a coordinator can
// release its session-control locks before the teardown goroutine begins.
// Repeated calls are harmless.
func (r *SessionStopResult) ScheduleTeardown() bool {
	if r == nil || r.teardown == nil {
		return false
	}
	teardown := r.teardown
	r.teardown = nil
	teardown()
	return true
}

// StopSessionDetailed stops a live session while preserving lookup and
// persistence failures for callers that need a truthful structured result.
// A naturally absent or terminal session returns Changed=false with no error.
// Callers accepting Changed=true must invoke ScheduleTeardown after releasing
// any lifecycle-arbitration locks.
func (e *Executor) StopSessionDetailed(
	ctx context.Context,
	session *models.TaskSession,
	reason string,
	force bool,
) (SessionStopResult, error) {
	if session == nil {
		return SessionStopResult{}, errors.New("stop session: session is nil")
	}
	if session.ID == "" {
		return SessionStopResult{}, errors.New("stop session: session ID is empty")
	}
	return e.stopSession(ctx, session, reason, force)
}

// stopWithSession preserves the legacy error-only contract. It intentionally
// keeps session persistence best-effort and schedules teardown whenever a live
// execution was found; existing UI and cleanup callers rely on that behavior.
//
// Stop ownership is registered before the CANCELLED write, not after: a
// concurrent StartAgentProcess failure classifies CANCELLED as terminal and
// claims forced cleanup for itself only when no owner is registered yet. If
// the state write were visible first, that failure could win the claim and
// issue its own teardown while this call also schedules one.
func (e *Executor) stopWithSession(ctx context.Context, session *models.TaskSession, reason string, force bool) error {
	sessionLock := e.getSessionLock(session.ID)
	sessionLock.Lock()
	defer sessionLock.Unlock()

	executionID, err := e.resolveExecutionIDForStop(ctx, session.ID)
	if err != nil {
		return err
	}

	return e.stopWithSessionExecution(ctx, session, executionID, reason, force, true)
}

// stopWithSessionExecution records stop ownership and schedules teardown for
// the supplied execution. When cancelSession is true, it also transitions the
// current session to CANCELLED. Callers must hold the session lock when they
// need to coordinate this decision with resume or launch.
func (e *Executor) stopWithSessionExecution(
	ctx context.Context,
	session *models.TaskSession,
	executionID, reason string,
	force, cancelSession bool,
) error {
	e.logStop(session, executionID, reason, force)
	e.registerStopOwner(session.ID, executionID, force)
	if cancelSession {
		// A session already in a terminal state carries its own outcome (for
		// example, a launch failure's error_message). transitionSessionState
		// re-reads the current row, so a terminal race cannot be clobbered.
		if _, _, err := e.transitionSessionState(ctx, session.TaskID, session.ID, models.TaskSessionStateCancelled, reason); err != nil {
			e.logger.Error("failed to update agent session status",
				zap.String("session_id", session.ID),
				zap.Error(err))
		}
	}
	e.scheduleStop(ctx, session.ID, executionID, reason, force)
	return nil
}

// resolveExecutionIDForStop looks up the live execution for sessionID,
// applying the same not-found classification stopWithSession has always
// used. Shared by stopWithSession and the registry-recovered paths in
// StopByTaskID — it takes a bare session ID rather than a loaded row because
// the registry-only path may not have one (see stopRegistryRecoveredByID).
func (e *Executor) resolveExecutionIDForStop(ctx context.Context, sessionID string) (string, error) {
	executionID, err := e.agentManager.GetExecutionIDForSession(ctx, sessionID)
	if err != nil || executionID == "" {
		if err != nil {
			if errors.Is(err, lifecycle.ErrNoExecutionForSession) {
				return "", fmt.Errorf("%w: %w: %w", ErrExecutionNotFound, runtimeapi.ErrNotFound, err)
			}
			return "", fmt.Errorf("%w: lookup execution for session %q: %w", ErrExecutionNotFound, sessionID, err)
		}
		return "", ErrExecutionNotFound
	}
	return executionID, nil
}

// registerStopOwner records advisory stop ownership ahead of a terminal
// session mutation this call is about to make. Callers with no interleaved
// mutation (stopRegistryRecoveredSession) may register and schedule together
// via registerAndScheduleStop instead.
func (e *Executor) registerStopOwner(sessionID, executionID string, force bool) func() {
	if e.onExecutionStopOwnerRegistration != nil {
		return e.onExecutionStopOwnerRegistration(sessionID, executionID, force)
	}
	return nil
}

func (e *Executor) registerReplacementStopOwner(ctx context.Context, sessionID, executionID string) bool {
	return e.onExecutionReplacementStopOwnerRegistration != nil &&
		e.onExecutionReplacementStopOwnerRegistration(ctx, sessionID, executionID)
}

// registryRecoveredSession keeps the database row paired with the exact
// execution captured from the registry snapshot.
type registryRecoveredSession struct {
	session   *models.TaskSession
	reference lifecycle.ExecutionReference
}

// stopRegistryRecoveredSession stops the execution captured for a registry
// only session. The per-session lock serializes the state and identity check
// with resume. If the session is still active and still owns the captured
// execution, use the normal cancellation transition. If a replacement owns
// the session, schedule only the captured execution and leave the replacement
// untouched.
func (e *Executor) stopRegistryRecoveredSession(
	ctx context.Context,
	recovered registryRecoveredSession,
	reason string,
	force bool,
) error {
	session := recovered.session
	reference := recovered.reference
	if session == nil || session.ID == "" || reference.SessionID != session.ID || reference.ExecutionID == "" {
		return fmt.Errorf("invalid registry recovery reference for task session")
	}

	sessionLock := e.getSessionLock(reference.SessionID)
	sessionLock.Lock()
	defer sessionLock.Unlock()

	current := session
	if refreshed, err := e.repo.GetTaskSession(ctx, session.ID); err == nil && refreshed != nil {
		current = refreshed
	} else if err != nil {
		e.logger.Warn("failed to refresh registry-recovered session before stop; preserving captured execution",
			zap.String("task_id", session.TaskID),
			zap.String("session_id", session.ID),
			zap.Error(err))
	}

	return e.stopCapturedExecution(ctx, session.TaskID, current, reference, reason, force)
}

// stopRegistryRecoveredByID stops the execution captured for a registry-only
// session whose row could not be loaded during recovery. It never resolves a
// replacement through the session index. A best-effort re-read can still
// cancel the session when the row becomes available and owns the captured
// execution; otherwise teardown is scheduled by the captured identity alone.
func (e *Executor) stopRegistryRecoveredByID(
	ctx context.Context,
	taskID string,
	reference lifecycle.ExecutionReference,
	reason string,
	force bool,
) error {
	if reference.SessionID == "" || reference.ExecutionID == "" {
		return fmt.Errorf("invalid registry recovery reference for task %q", taskID)
	}

	sessionLock := e.getSessionLock(reference.SessionID)
	sessionLock.Lock()
	defer sessionLock.Unlock()

	if session, err := e.repo.GetTaskSession(ctx, reference.SessionID); err == nil && session != nil {
		return e.stopCapturedExecution(ctx, taskID, session, reference, reason, force)
	} else if err != nil {
		e.logger.Warn("failed to refresh registry-only session before stop; preserving captured execution",
			zap.String("task_id", taskID),
			zap.String("session_id", reference.SessionID),
			zap.Error(err))
	}

	e.logger.Info("stopping registry-recovered execution with unloadable session row",
		zap.String("task_id", taskID),
		zap.String("session_id", reference.SessionID),
		zap.String("agent_execution_id", reference.ExecutionID),
		zap.String("reason", reason),
		zap.Bool("force", force))
	e.registerStopOwner(reference.SessionID, reference.ExecutionID, force)
	e.scheduleStop(ctx, reference.SessionID, reference.ExecutionID, reason, force)
	return nil
}

// stopCapturedExecution decides whether the captured execution still owns an
// active session. The current execution lookup is used only for this equality
// check; the stop target remains reference.ExecutionID in every branch.
func (e *Executor) stopCapturedExecution(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	reference lifecycle.ExecutionReference,
	reason string,
	force bool,
) error {
	if session == nil || session.ID != reference.SessionID {
		return fmt.Errorf("registry recovery session does not match captured session %q", reference.SessionID)
	}
	if session.TaskID != taskID {
		e.logger.Warn("registry recovery session task does not match captured task; preserving captured execution",
			zap.String("task_id", taskID),
			zap.String("session_id", reference.SessionID),
			zap.String("session_task_id", session.TaskID),
			zap.String("agent_execution_id", reference.ExecutionID))
		e.registerStopOwner(reference.SessionID, reference.ExecutionID, force)
		e.scheduleStop(ctx, reference.SessionID, reference.ExecutionID, reason, force)
		return nil
	}
	currentExecutionID, err := e.agentManager.GetExecutionIDForSession(ctx, reference.SessionID)
	if err == nil && currentExecutionID == reference.ExecutionID && models.IsTaskLookupActiveSessionState(session.State) {
		return e.stopWithSessionExecution(ctx, session, reference.ExecutionID, reason, force, true)
	}

	e.logger.Info("stopping registry-recovered execution",
		zap.String("task_id", session.TaskID),
		zap.String("session_id", reference.SessionID),
		zap.String("agent_execution_id", reference.ExecutionID),
		zap.String("current_agent_execution_id", currentExecutionID),
		zap.String("session_state", string(session.State)),
		zap.String("reason", reason),
		zap.Bool("force", force),
		zap.Error(err))
	e.registerStopOwner(reference.SessionID, reference.ExecutionID, force)
	e.scheduleStop(ctx, reference.SessionID, reference.ExecutionID, reason, force)
	return nil
}

func (e *Executor) stopSession(
	ctx context.Context,
	session *models.TaskSession,
	reason string,
	force bool,
) (SessionStopResult, error) {
	return e.stopSessionWithState(
		ctx, session, reason, force, models.TaskSessionStateCancelled, reason,
	)
}

func (e *Executor) completeSession(
	ctx context.Context,
	session *models.TaskSession,
	reason string,
	force bool,
) (SessionStopResult, error) {
	return e.stopSessionWithState(
		ctx, session, reason, force, models.TaskSessionStateCompleted, "",
	)
}

func (e *Executor) stopSessionWithState(
	ctx context.Context,
	session *models.TaskSession,
	reason string,
	force bool,
	finalState models.TaskSessionState,
	errorMessage string,
) (SessionStopResult, error) {
	// Look up the live execution for this session via the lifecycle manager —
	// the in-memory store is the single source of truth post-refactor.
	executionID, err := e.agentManager.GetExecutionIDForSession(ctx, session.ID)
	if err != nil {
		if errors.Is(err, lifecycle.ErrNoExecutionForSession) {
			return SessionStopResult{}, nil
		}
		return SessionStopResult{}, fmt.Errorf("lookup execution for session %q: %w", session.ID, err)
	}
	if executionID == "" {
		return SessionStopResult{}, fmt.Errorf("%w for session %q", errEmptyExecutionID, session.ID)
	}

	e.logStop(session, executionID, reason, force)
	e.registerStopOwner(session.ID, executionID, force)

	changed, finalStateResult, stateErr := e.transitionSessionState(
		ctx,
		session.TaskID,
		session.ID,
		finalState,
		errorMessage,
	)
	if stateErr != nil {
		requestedState := strings.ToLower(string(finalState))
		return SessionStopResult{FinalState: finalStateResult}, fmt.Errorf(
			"session %q could not be %s: %w", session.ID, requestedState, stateErr,
		)
	}
	result := SessionStopResult{
		Changed:     changed,
		FinalState:  finalStateResult,
		ExecutionID: executionID,
	}
	if !changed {
		return result, nil
	}

	// Preparing rather than starting teardown here lets the coordinator release
	// its per-session cancellation guard first. agentctl's stop endpoint blocks
	// until the process exits, so the actual call still runs detached.
	result.teardown = func() {
		e.scheduleStop(ctx, session.ID, executionID, reason, force)
	}
	return result, nil
}

var errEmptyExecutionID = errors.New("empty execution ID")

func (e *Executor) logStop(session *models.TaskSession, executionID, reason string, force bool) {
	e.logger.Info("stopping execution",
		zap.String("task_id", session.TaskID),
		zap.String("session_id", session.ID),
		zap.String("agent_execution_id", executionID),
		zap.String("reason", reason),
		zap.Bool("force", force))
}

func (e *Executor) scheduleStop(ctx context.Context, sessionID, executionID, reason string, force bool) {
	stopCtx := context.WithoutCancel(ctx)
	go func() {
		if err := e.agentManager.StopAgentWithReason(stopCtx, executionID, reason, force); err != nil {
			// Log the error; the agent instance may already be gone
			e.logger.Warn("failed to stop agent (may already be stopped)",
				zap.String("session_id", sessionID),
				zap.Error(err))
		}
	}()
}

// StopExecution stops a running execution by execution ID.
func (e *Executor) StopExecution(ctx context.Context, executionID string, reason string, force bool) error {
	if executionID == "" {
		return ErrExecutionNotFound
	}
	e.logger.Info("stopping execution by execution id",
		zap.String("agent_execution_id", executionID),
		zap.String("reason", reason),
		zap.Bool("force", force))
	if err := e.agentManager.StopAgentWithReason(ctx, executionID, reason, force); err != nil {
		if errors.Is(err, lifecycle.ErrExecutionAbsenceUnconfirmed) {
			e.logger.Warn("failed to stop agent by execution id",
				zap.String("agent_execution_id", executionID),
				zap.Error(err))
			return fmt.Errorf("stop execution %q: %w", executionID, err)
		}
		if errors.Is(err, lifecycle.ErrExecutionNotFound) || errors.Is(err, runtimeapi.ErrNotFound) {
			return fmt.Errorf("%w: %w: %w", ErrExecutionNotFound, runtimeapi.ErrNotFound, err)
		}
		e.logger.Warn("failed to stop agent by execution id",
			zap.String("agent_execution_id", executionID),
			zap.Error(err))
		return fmt.Errorf("stop execution %q: %w", executionID, err)
	}
	return nil
}

// StopByTaskID stops all active executions for a task. It resolves what to
// stop from the union of the database's active-session query and the
// in-memory execution registry, so a session that is terminal in the
// database but still holds a registered execution (an orphan left by a
// failed teardown attempt) is reachable too — see
// docs/specs/tasks/system-design/task-stop-reachability.md.
func (e *Executor) StopByTaskID(ctx context.Context, taskID string, reason string, force bool) error {
	// Get all active sessions for this task from database
	sessions, err := e.repo.ListActiveTaskSessionsByTaskID(ctx, taskID)
	if err != nil {
		e.logger.Warn("failed to list active sessions for task",
			zap.String("task_id", taskID),
			zap.Error(err))
		return ErrExecutionNotFound
	}

	recovered, unloadable, recoverErr := e.recoverRegistryOnlySessions(ctx, taskID, sessions)

	if len(sessions) == 0 && len(recovered) == 0 && len(unloadable) == 0 {
		return ErrExecutionNotFound
	}

	var lastErr error
	stoppedCount := 0
	for _, session := range sessions {
		if err := e.stopWithSession(ctx, session, reason, force); err != nil {
			e.logger.Warn("failed to stop session",
				zap.String("task_id", taskID),
				zap.String("session_id", session.ID),
				zap.Error(err))
			lastErr = err
		} else {
			stoppedCount++
		}
	}
	for _, recoveredSession := range recovered {
		if err := e.stopRegistryRecoveredSession(ctx, recoveredSession, reason, force); err != nil {
			e.logger.Warn("failed to stop registry-recovered session",
				zap.String("task_id", taskID),
				zap.String("session_id", recoveredSession.reference.SessionID),
				zap.Error(err))
			lastErr = err
		} else {
			stoppedCount++
		}
	}
	for _, reference := range unloadable {
		if err := e.stopRegistryRecoveredByID(ctx, taskID, reference, reason, force); err != nil {
			e.logger.Warn("failed to stop registry-recovered execution with unloadable session row",
				zap.String("task_id", taskID),
				zap.String("session_id", reference.SessionID),
				zap.Error(err))
			lastErr = err
		} else {
			stoppedCount++
		}
	}

	// A registry-only orphan whose row failed to load is still targeted by its
	// captured execution ID (stopRegistryRecoveredByID), so recoverErr no
	// longer means that execution was unreachable — only that its terminal
	// state could not be confirmed or corrected from here. Distinguish a
	// caller that already saw at least one execution stop (soft: log and
	// continue) from one where nothing could be reached at all (hard
	// failure), same as before this recovery path existed.
	if recoverErr != nil {
		if stoppedCount > 0 {
			return fmt.Errorf("%w: task %q: %w", ErrOrphanRecoveryIncomplete, taskID, recoverErr)
		}
		return fmt.Errorf("task %q has a registered execution but its session could not be loaded: %w", taskID, recoverErr)
	}

	if stoppedCount == 0 && lastErr != nil {
		return lastErr
	}

	return nil
}

// recoverRegistryOnlySessions loads the session rows for executions the
// registry still holds for taskID but that the active-session query did not
// return. Each loaded row stays paired with the exact execution reference
// captured from the registry. A row that cannot be loaded is still returned by
// that reference, rather than dropped, so teardown can be scheduled without a
// later session-index lookup. Only the last load error is kept; one surfaced
// failure is enough to stop the caller from reporting a false all-clear, and a
// caller that wants to retry re-derives the full set on the next call.
func (e *Executor) recoverRegistryOnlySessions(
	ctx context.Context, taskID string, activeSessions []*models.TaskSession,
) (recovered []registryRecoveredSession, unloadable []lifecycle.ExecutionReference, loadErr error) {
	registeredExecutions := e.agentManager.ListExecutionsForTask(taskID)
	if len(registeredExecutions) == 0 {
		return nil, nil, nil
	}

	alreadyActive := make(map[string]struct{}, len(activeSessions))
	for _, session := range activeSessions {
		alreadyActive[session.ID] = struct{}{}
	}

	for _, reference := range registeredExecutions {
		if reference.SessionID == "" || reference.ExecutionID == "" {
			loadErr = fmt.Errorf("registry returned incomplete execution reference for task %q", taskID)
			continue
		}
		if _, ok := alreadyActive[reference.SessionID]; ok {
			continue
		}
		session, err := e.repo.GetTaskSession(ctx, reference.SessionID)
		if err != nil || session == nil {
			e.logger.Warn("failed to load registry-recovered session row for task stop; stopping by captured execution ID",
				zap.String("task_id", taskID),
				zap.String("session_id", reference.SessionID),
				zap.Error(err))
			if err != nil {
				loadErr = err
			}
			unloadable = append(unloadable, reference)
			continue
		}
		recovered = append(recovered, registryRecoveredSession{
			session: session, reference: reference,
		})
	}
	return recovered, unloadable, loadErr
}

// stopReasonPassthrough is the StopReason returned by Executor.Prompt when a
// passthrough session's prompt is dispatched to PTY stdin (no ACP turn to
// observe). The submit sequence is resolved per-agent via ResolvePassthroughConfig
// — see promptPassthrough below.
const stopReasonPassthrough = "passthrough_dispatched"

var ErrPromptDispatchCallbackUnsupported = errors.New("agent manager does not support prompt dispatch callback")
var ErrPromptAdmissionCallbackUnsupported = errors.New("agent manager does not support prompt admission callback")

// Prompt sends a follow-up prompt to a running agent for a task
// Returns PromptResult indicating if the agent needs input
// Attachments (images) are passed to the agent if provided.
//
// promptTask (task_operations.go) always calls PromptWithDispatchCallback
// instead — it needs the dispatch callback to keep foreground-admission
// tracking in step. Prompt has no production caller of its own; it is kept as
// a thin nil-callback delegation for tests and any future caller that has no
// dispatch callback to provide.
func (e *Executor) Prompt(ctx context.Context, taskID, sessionID string, prompt string, attachments []v1.MessageAttachment, dispatchOnly bool, preloadedSession ...*models.TaskSession) (*PromptResult, error) {
	return e.PromptWithDispatchCallbackAndSubmissionID(
		ctx, taskID, sessionID, prompt, attachments, dispatchOnly, nil, "", preloadedSession...,
	)
}

// PromptWithDispatchCallback invokes onDispatched after agentctl accepts the
// prompt but before waiting for the turn to complete.
func (e *Executor) PromptWithDispatchCallback(ctx context.Context, taskID, sessionID string, prompt string, attachments []v1.MessageAttachment, dispatchOnly bool, onDispatched func(), preloadedSession ...*models.TaskSession) (*PromptResult, error) {
	return e.promptWithAdmissionCallbackAndSubmissionID(
		ctx, taskID, sessionID, prompt, attachments, dispatchOnly, nil, onDispatched, "", nil,
		preloadedSession...,
	)
}

// PromptWithAdmissionCallback lets the task service revalidate its dispatch
// reservation after runtime preparation and before provider admission.
func (e *Executor) PromptWithAdmissionCallback(
	ctx context.Context,
	taskID, sessionID, prompt string,
	attachments []v1.MessageAttachment,
	dispatchOnly bool,
	beforeAdmission func(context.Context, string, []v1.MessageAttachment) error,
	onDispatched func(),
	preloadedSession ...*models.TaskSession,
) (*PromptResult, error) {
	return e.promptWithAdmissionCallbackAndSubmissionID(
		ctx, taskID, sessionID, prompt, attachments, dispatchOnly, beforeAdmission, onDispatched, "", nil,
		preloadedSession...,
	)
}

// PromptWithAdmissionCallbackAndSubmissionID combines queue admission fencing
// with the queue-owned identity of a durable delivery submission.
func (e *Executor) PromptWithAdmissionCallbackAndSubmissionID(
	ctx context.Context,
	taskID, sessionID string,
	prompt string,
	attachments []v1.MessageAttachment,
	dispatchOnly bool,
	beforeAdmission func(context.Context, string, []v1.MessageAttachment) error,
	onDispatched func(),
	submissionID string,
	markPassthroughRunning func() error,
	preloadedSession ...*models.TaskSession,
) (*PromptResult, error) {
	return e.promptWithAdmissionCallbackAndSubmissionID(
		ctx, taskID, sessionID, prompt, attachments, dispatchOnly, beforeAdmission, onDispatched, submissionID, markPassthroughRunning,
		preloadedSession...,
	)
}

// PromptWithDispatchCallbackAndSubmissionID carries a queue-owned submission
// identity through the executor without changing ordinary prompt callers.
func (e *Executor) PromptWithDispatchCallbackAndSubmissionID(
	ctx context.Context,
	taskID, sessionID string,
	prompt string,
	attachments []v1.MessageAttachment,
	dispatchOnly bool,
	onDispatched func(),
	submissionID string,
	preloadedSession ...*models.TaskSession,
) (*PromptResult, error) {
	return e.promptWithAdmissionCallbackAndSubmissionID(
		ctx, taskID, sessionID, prompt, attachments, dispatchOnly, nil, onDispatched, submissionID, nil,
		preloadedSession...,
	)
}

type promptAgentWithDispatchCallback interface {
	PromptAgentWithDispatchCallback(context.Context, string, string, []v1.MessageAttachment, bool, func()) (*PromptResult, error)
}

type promptAgentWithAdmissionCallback interface {
	PromptAgentWithAdmissionCallback(context.Context, string, string, []v1.MessageAttachment, bool, func(context.Context, string, []v1.MessageAttachment) error, func()) (*PromptResult, error)
}

type promptAgentWithAdmissionCallbackAndSubmissionID interface {
	PromptAgentWithAdmissionCallbackAndSubmissionID(context.Context, string, string, []v1.MessageAttachment, bool, func(context.Context, string, []v1.MessageAttachment) error, func(), string) (*PromptResult, error)
}

type promptAgentWithDispatchCallbackAndSubmissionID interface {
	PromptAgentWithDispatchCallbackAndSubmissionID(context.Context, string, string, []v1.MessageAttachment, bool, func(), string) (*PromptResult, error)
}

type promptAgentWithSubmissionID interface {
	PromptAgentWithSubmissionID(context.Context, string, string, []v1.MessageAttachment, bool, string) (*PromptResult, error)
}

// dispatchToAgent selects the agent-manager call for an ordinary or
// callback-tagged prompt. Extracted from prompt() to keep that function under
// the cyclomatic limit.
func (e *Executor) dispatchToAgent(
	ctx context.Context,
	executionID, prompt string,
	attachments []v1.MessageAttachment,
	dispatchOnly bool,
	beforeAdmission func(context.Context, string, []v1.MessageAttachment) error,
	onDispatched func(),
	submissionID string,
) (*PromptResult, error) {
	if beforeAdmission != nil && submissionID != "" {
		notifier, ok := e.agentManager.(promptAgentWithAdmissionCallbackAndSubmissionID)
		if !ok {
			return nil, ErrPromptAdmissionCallbackUnsupported
		}
		return notifier.PromptAgentWithAdmissionCallbackAndSubmissionID(
			ctx, executionID, prompt, attachments, dispatchOnly, beforeAdmission, onDispatched, submissionID,
		)
	}
	if beforeAdmission != nil {
		notifier, ok := e.agentManager.(promptAgentWithAdmissionCallback)
		if !ok {
			return nil, ErrPromptAdmissionCallbackUnsupported
		}
		return notifier.PromptAgentWithAdmissionCallback(
			ctx, executionID, prompt, attachments, dispatchOnly, beforeAdmission, onDispatched,
		)
	}
	if submissionID != "" {
		notifier, ok := e.agentManager.(promptAgentWithDispatchCallbackAndSubmissionID)
		if !ok {
			return nil, ErrPromptDispatchCallbackUnsupported
		}
		return notifier.PromptAgentWithDispatchCallbackAndSubmissionID(
			ctx, executionID, prompt, attachments, dispatchOnly, onDispatched, submissionID,
		)
	}
	if onDispatched != nil {
		notifier, ok := e.agentManager.(promptAgentWithDispatchCallback)
		if !ok {
			return nil, ErrPromptDispatchCallbackUnsupported
		}
		return notifier.PromptAgentWithDispatchCallback(ctx, executionID, prompt, attachments, dispatchOnly, onDispatched)
	}
	if submissionID != "" {
		if notifier, ok := e.agentManager.(promptAgentWithSubmissionID); ok {
			return notifier.PromptAgentWithSubmissionID(
				ctx, executionID, prompt, attachments, dispatchOnly, submissionID,
			)
		}
		return nil, ErrPromptDispatchCallbackUnsupported
	}
	return e.agentManager.PromptAgent(ctx, executionID, prompt, attachments, dispatchOnly)
}

func (e *Executor) promptWithAdmissionCallbackAndSubmissionID(
	ctx context.Context,
	taskID, sessionID, prompt string,
	attachments []v1.MessageAttachment,
	dispatchOnly bool,
	beforeAdmission func(context.Context, string, []v1.MessageAttachment) error,
	onDispatched func(),
	submissionID string,
	markPassthroughRunning func() error,
	preloadedSession ...*models.TaskSession,
) (*PromptResult, error) {
	var session *models.TaskSession
	if len(preloadedSession) > 0 && preloadedSession[0] != nil {
		session = preloadedSession[0]
	} else {
		var err error
		session, err = e.repo.GetTaskSession(ctx, sessionID)
		if err != nil {
			return nil, ErrExecutionNotFound
		}
	}
	if session.TaskID != taskID {
		return nil, ErrExecutionNotFound
	}
	executionID, err := e.agentManager.GetExecutionIDForSession(ctx, sessionID)
	if err != nil || executionID == "" {
		return nil, ErrExecutionNotFound
	}
	if session.AgentExecutionID != "" && executionID != session.AgentExecutionID {
		return nil, ErrExecutionNotFound
	}

	e.logger.Debug("sending prompt to agent",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID),
		zap.String("agent_execution_id", executionID),
		zap.Int("prompt_length", len(prompt)),
		zap.Int("attachments_count", len(attachments)),
		zap.Bool("dispatch_only", dispatchOnly))

	// Passthrough sessions don't speak ACP — route the prompt through PTY stdin
	// so the CLI agent actually receives it. The Preview-screen chat input (and
	// any other surface that calls message.add against a passthrough session)
	// reaches this branch via Service.PromptTask → Executor.Prompt.
	// dispatchOnly is intentionally not forwarded: PTY writes are inherently
	// fire-and-forget, so the flag has no analogue in passthrough mode.
	if e.agentManager.IsPassthroughSession(ctx, sessionID) {
		result, err := e.promptPassthrough(ctx, taskID, session, prompt, attachments, beforeAdmission, markPassthroughRunning)
		if err == nil && onDispatched != nil {
			onDispatched()
		}
		return result, err
	}

	result, err := e.dispatchToAgent(
		ctx, executionID, prompt, attachments, dispatchOnly, beforeAdmission, onDispatched, submissionID,
	)
	if err != nil {
		if errors.Is(err, lifecycle.ErrExecutionNotFound) {
			return nil, ErrExecutionNotFound
		}
		return nil, err
	}
	return result, nil
}

// promptPassthrough delivers a user prompt to a passthrough (PTY) agent session.
// Passthrough mode has no structured protocol channel for attachments, so we
// save them into the session workspace and append path instructions to the
// stdin prompt.
//
// The submit sequence is resolved per-agent via ResolvePassthroughConfig — most
// TUI CLIs use "\r" but the config field lets a future agent override it
// without touching this code path.
//
// A WritePassthroughStdin failure (no live PTY, runner unavailable) is returned
// as an error so Service.handlePromptError can revert session state and surface
// the failure to the user. An explicit running callback must succeed before
// any PTY input. Legacy MarkPassthroughRunning failures remain non-fatal.
func (e *Executor) promptPassthrough(ctx context.Context, taskID string, session *models.TaskSession, prompt string, attachments []v1.MessageAttachment, beforeAdmission func(context.Context, string, []v1.MessageAttachment) error, markRunning func() error) (*PromptResult, error) {
	sessionID := session.ID
	promptWithAttachments, err := e.buildPassthroughPromptWithAttachments(ctx, session, prompt, attachments)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(promptWithAttachments) == "" {
		return nil, fmt.Errorf("passthrough prompt cannot be empty")
	}
	// Passthrough admission fences source intent; PTY text is not an agentctl journal payload.
	if beforeAdmission != nil {
		if err := beforeAdmission(ctx, prompt, attachments); err != nil {
			return nil, err
		}
	}
	pt, err := e.agentManager.ResolvePassthroughConfig(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("resolve passthrough config: %w", err)
	}
	// Mark RUNNING before the chunk loop so concurrent PromptTask calls are
	// blocked by checkSessionPromptable during the inter-chunk SubmitDelay
	// window (150ms for Claude). Otherwise a rapid double-send or workflow
	// event firing in parallel passes the WAITING_FOR_INPUT guard and writes
	// a second prompt onto the same PTY stdin mid-submit. Guarded publication
	// must preserve synchronous subscriber ownership before input is written.
	if markRunning != nil {
		if err := markRunning(); err != nil {
			return nil, err
		}
	} else if err := e.agentManager.MarkPassthroughRunning(sessionID); err != nil {
		e.logger.Warn("failed to mark passthrough as running before prompt; concurrent send window is open",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
	}
	for _, chunk := range agents.PlanPassthroughStdinChunks(promptWithAttachments, pt) {
		if err := waitPassthroughChunkDelay(ctx, chunk.DelayBefore); err != nil {
			return nil, err
		}
		if err := e.agentManager.WritePassthroughStdin(ctx, sessionID, chunk.Data); err != nil {
			return nil, fmt.Errorf("failed to write to passthrough stdin: %w", err)
		}
	}
	return &PromptResult{StopReason: stopReasonPassthrough}, nil
}

func waitPassthroughChunkDelay(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (e *Executor) buildPassthroughPromptWithAttachments(ctx context.Context, session *models.TaskSession, prompt string, attachments []v1.MessageAttachment) (string, error) {
	if len(attachments) == 0 {
		return prompt, nil
	}
	if v1.HasCommentAttachments(attachments) {
		if remote, ok := e.agentManager.(interface {
			PrepareRemotePassthroughCommentPrompt(context.Context, string, string, []v1.MessageAttachment) (string, bool, error)
		}); ok {
			rendered, handled, err := remote.PrepareRemotePassthroughCommentPrompt(ctx, session.ID, prompt, attachments)
			if handled || err != nil {
				return rendered, err
			}
		}
		executorType, _ := session.ExecutorSnapshot["executor_type"].(string)
		if session.ExecutionRuntime == string(agentruntime.RuntimeSSH) || executorType == string(models.ExecutorTypeSSH) {
			return "", errors.New("SSH terminal attachment materialization is unavailable")
		}
	}
	workDir := e.passthroughAttachmentWorkspace(ctx, session)
	if workDir == "" {
		return "", fmt.Errorf("passthrough attachments require a session workspace path")
	}
	attachMgr := agentctlshared.NewAttachmentManager(workDir, e.logger.Zap())
	attachMgr.SetSessionID(session.ID)
	saved, err := e.savePassthroughAttachments(ctx, session, attachMgr, attachments)
	if err != nil {
		return "", fmt.Errorf("save passthrough attachments: %w", err)
	}
	if len(saved) == 0 {
		if strings.TrimSpace(prompt) != "" {
			e.logger.Warn("no attachments were saved for passthrough prompt; delivering text-only",
				zap.String("session_id", session.ID),
				zap.Int("attachments_submitted", len(attachments)))
			return prompt, nil
		}
		return "", fmt.Errorf("passthrough prompt has no usable attachments")
	}
	prompt, ordinary, err := renderPassthroughCommentFiles(prompt, attachments, saved)
	if err != nil {
		return "", err
	}
	if len(ordinary) == 0 {
		return prompt, nil
	}
	attachmentPrompt := strings.TrimSpace(agentctlshared.BuildAttachmentPrompt(ordinary, true))
	if strings.TrimSpace(prompt) == "" {
		return attachmentPrompt, nil
	}
	return prompt + "\n\n" + attachmentPrompt, nil
}

func renderPassthroughCommentFiles(prompt string, attachments []v1.MessageAttachment, saved []agentctlshared.SavedAttachment) (string, []agentctlshared.SavedAttachment, error) {
	if !v1.HasCommentAttachments(attachments) {
		return prompt, saved, nil
	}
	paths := make(map[string]agentctlshared.SavedAttachment, len(saved))
	ordinary := make([]agentctlshared.SavedAttachment, 0, len(saved))
	for _, file := range saved {
		if file.CommentID == "" {
			ordinary = append(ordinary, file)
		} else {
			paths[file.AttachmentID] = file
		}
	}
	files := append([]v1.MessageAttachment(nil), attachments...)
	for index, file := range files {
		if saved, ok := paths[file.AttachmentID]; ok {
			files[index].Name = saved.DisplayName
			files[index].Path = saved.AbsPath
		}
	}
	rendered, _, err := v1.RenderCommentFiles(prompt, files)
	return rendered, ordinary, err
}

func (e *Executor) savePassthroughAttachments(
	ctx context.Context,
	session *models.TaskSession,
	attachMgr *agentctlshared.AttachmentManager,
	attachments []v1.MessageAttachment,
) ([]agentctlshared.SavedAttachment, error) {
	var saved []agentctlshared.SavedAttachment
	rollback := func() {
		for _, attachment := range saved {
			if attachment.AbsPath == "" {
				continue
			}
			if err := os.Remove(attachment.AbsPath); err != nil && !errors.Is(err, os.ErrNotExist) {
				e.logger.Debug("failed to roll back passthrough attachment",
					zap.String("path", attachment.AbsPath), zap.Error(err))
			}
		}
	}
	for _, attachment := range attachments {
		if attachment.AttachmentID != "" && attachment.Data == "" {
			streamed, err := e.savePassthroughAttachment(ctx, session, attachMgr, attachment)
			if streamed.AbsPath != "" {
				saved = append(saved, streamed)
			}
			if err != nil {
				rollback()
				return nil, err
			}
			continue
		}

		inline, inlineErr := attachMgr.SaveAttachments([]v1.MessageAttachment{attachment})
		saved = append(saved, inline...)
		if inlineErr != nil {
			rollback()
			return nil, inlineErr
		}
	}
	return saved, nil
}

func (e *Executor) savePassthroughAttachment(
	ctx context.Context,
	session *models.TaskSession,
	attachMgr *agentctlshared.AttachmentManager,
	attachment v1.MessageAttachment,
) (agentctlshared.SavedAttachment, error) {
	if e.attachmentReader == nil {
		return agentctlshared.SavedAttachment{}, fmt.Errorf("attachment reader is unavailable for %q", attachment.AttachmentID)
	}
	reader, name, mimeType, sizeBytes, err := e.attachmentReader.OpenClaimed(
		ctx, attachment.AttachmentID, session.TaskID, session.ID,
	)
	if err != nil {
		return agentctlshared.SavedAttachment{}, fmt.Errorf("open attachment %q: %w", attachment.AttachmentID, err)
	}
	materialized := attachment
	materialized.Name = name
	materialized.MimeType = mimeType
	materialized.SizeBytes = sizeBytes
	streamed, saveErr := attachMgr.SaveAttachmentStream(materialized, reader)
	closeErr := reader.Close()
	if saveErr != nil {
		return streamed, fmt.Errorf("write attachment %q: %w", attachment.AttachmentID, saveErr)
	}
	if closeErr != nil {
		return streamed, fmt.Errorf("close attachment %q: %w", attachment.AttachmentID, closeErr)
	}
	return streamed, nil
}

func (e *Executor) passthroughAttachmentWorkspace(ctx context.Context, session *models.TaskSession) string {
	if workDir := strings.TrimSpace(session.WorkspacePath); workDir != "" {
		return workDir
	}
	if workDir := workspaceFromSessionWorktrees(session); workDir != "" {
		return workDir
	}
	if session.TaskEnvironmentID != "" {
		if env, err := e.repo.GetTaskEnvironment(ctx, session.TaskEnvironmentID); err == nil {
			if workDir := workspaceFromTaskEnvironment(env); workDir != "" {
				return workDir
			}
		}
	}
	if env, err := e.repo.GetTaskEnvironmentByTaskID(ctx, session.TaskID); err == nil {
		if workDir := workspaceFromTaskEnvironment(env); workDir != "" {
			return workDir
		}
	}
	return ""
}

func workspaceFromSessionWorktrees(session *models.TaskSession) string {
	if len(session.Worktrees) == 0 {
		return ""
	}
	first := strings.TrimSpace(session.Worktrees[0].WorktreePath)
	if first == "" {
		return ""
	}
	if len(session.Worktrees) == 1 {
		return first
	}
	return filepath.Dir(first)
}

func workspaceFromTaskEnvironment(env *models.TaskEnvironment) string {
	if env == nil {
		return ""
	}
	if workDir := strings.TrimSpace(env.WorkspacePath); workDir != "" {
		return workDir
	}
	if len(env.Repos) > 0 && env.Repos[0] != nil {
		return strings.TrimSpace(env.Repos[0].WorktreePath)
	}
	return ""
}

// SwitchModel switches the model for a running session. It first attempts an
// in-place switch via ACP model selection (instant, no process restart). If
// the agent doesn't support in-place switching, it falls back to stopping and
// restarting the agent with the new model.
func (e *Executor) SwitchModel(ctx context.Context, taskID, sessionID, newModel, prompt string) (*PromptResult, error) {
	return e.switchModel(ctx, taskID, sessionID, newModel, prompt, nil, nil, nil, nil, nil)
}

// SwitchModelWithDispatchCallbacks is the model-switch variant used by a
// resume-owned prompt. The fallback startup sends its initial prompt from a
// lifecycle goroutine, so the caller must receive the actual acceptance or
// pre-acceptance failure instead of treating StartAgentProcess as acceptance.
func (e *Executor) SwitchModelWithDispatchCallbacks(
	ctx context.Context,
	taskID, sessionID, newModel, prompt string,
	onDispatched func(executionID string),
	onFailure func(),
) (*PromptResult, error) {
	return e.switchModel(ctx, taskID, sessionID, newModel, prompt, nil, nil, onDispatched, onFailure, nil)
}

// SwitchModelWithAdmissionCallbacks adds a final admission callback for the
// asynchronous initial prompt sent by a model-switch restart.
func (e *Executor) SwitchModelWithAdmissionCallbacks(
	ctx context.Context,
	taskID, sessionID, newModel, prompt string,
	attachments []v1.MessageAttachment,
	beforeAdmission func(executionID string) error,
	onDispatched func(executionID string),
	onFailure func(),
	onInPlaceSwitchFallback func(),
) (*PromptResult, error) {
	return e.switchModel(
		ctx, taskID, sessionID, newModel, prompt, attachments,
		beforeAdmission, onDispatched, onFailure, onInPlaceSwitchFallback,
	)
}

func (e *Executor) switchModel(
	ctx context.Context,
	taskID, sessionID, newModel, prompt string,
	attachments []v1.MessageAttachment,
	beforeAdmission func(executionID string) error,
	onDispatched func(executionID string),
	onFailure func(),
	onInPlaceSwitchFallback func(),
) (*PromptResult, error) {
	e.logger.Info("switching model for session",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID),
		zap.String("new_model", newModel))

	// Try in-place model switch first. A queued prompt's admission gate fences
	// the mutable ACP setting and its persisted snapshot with the same
	// cancellation identity used by the later provider prompt admission.
	if beforeAdmission != nil {
		executionID, err := e.agentManager.GetExecutionIDForSession(ctx, sessionID)
		if err != nil || executionID == "" {
			return nil, ErrExecutionNotFound
		}
		if err := beforeAdmission(executionID); err != nil {
			return nil, err
		}
	}
	if err := e.agentManager.SetSessionModelBySessionID(ctx, sessionID, newModel); err == nil {
		e.logger.Info("model switched in-place via ACP model selection",
			zap.String("session_id", sessionID),
			zap.String("new_model", newModel))
		e.persistInPlaceModelSwitch(ctx, sessionID, newModel)
		return &PromptResult{StopReason: "model_switched_in_place"}, nil
	}
	if onInPlaceSwitchFallback != nil {
		onInPlaceSwitchFallback()
	}

	e.logger.Debug("in-place model switch not available, falling back to agent restart",
		zap.String("session_id", sessionID))

	session, task, acpSessionID, executionID, existingRunning, err := e.prepareModelSwitch(ctx, taskID, sessionID)
	if err != nil {
		return nil, err
	}

	execConfig, err := e.resolveModelSwitchExecutorConfig(ctx, task, session, existingRunning)
	if err != nil {
		return nil, err
	}
	if err := validateKubernetesModelSwitchAuthority(
		task, session, executionID, existingRunning, execConfig,
	); err != nil {
		return nil, err
	}

	req, err := e.buildSwitchModelRequest(
		ctx, task, session, sessionID, newModel, prompt, attachments, acpSessionID, execConfig, existingRunning,
	)
	if err != nil {
		return nil, err
	}

	selectedEnv, err := e.resolveEnvironmentForAdmission(ctx, task.ID, req.TaskEnvironmentID)
	if err != nil {
		return nil, err
	}
	recoveryAdmission, err := e.admitSelectedWorktreeRecovery(ctx, task.ID, session, selectedEnv, req.ExecutorType, false, 0, true)
	if err != nil {
		return nil, err
	}
	syncLaunchRequestEnvironmentPaths(req, selectedEnv)
	launchCtx := ctx
	if recoveryAdmission != nil {
		launchCtx = worktree.WithRecoveryAdmission(ctx, recoveryAdmission)
	}
	defer func() { _ = releaseSelectedWorktreeRecovery(ctx, &recoveryAdmission) }()

	req.Env = e.applyPreferredShellEnv(launchCtx, req.ExecutorType, req.Env)
	if err := e.stopPreparedModelSwitchAgent(launchCtx, executionID); err != nil {
		return nil, err
	}

	e.logger.Info("launching new agent with model override",
		zap.String("task_id", task.ID),
		zap.String("session_id", sessionID),
		zap.String("model", newModel),
		zap.String("executor_type", req.ExecutorType),
		zap.String("acp_session_id", acpSessionID),
		zap.Bool("use_worktree", req.UseWorktree),
		zap.String("repository_path", req.RepositoryPath))

	if err := e.launchModelSwitchAgent(
		launchCtx, task.ID, sessionID, newModel, session, req, existingRunning,
		beforeAdmission, onDispatched, onFailure,
	); err != nil {
		return nil, err
	}

	// The agent initialization and prompt are handled as part of StartAgentProcess
	// Return success - the actual prompt response will come via ACP events
	return &PromptResult{
		StopReason:   "model_switched",
		AgentMessage: "",
	}, nil
}

// prepareModelSwitch loads the authoritative state needed to build and
// validate a replacement request. It deliberately does not stop the current
// agent; Kubernetes must prove exact recorded authority first.
func (e *Executor) prepareModelSwitch(ctx context.Context, taskID, sessionID string) (*models.TaskSession, *models.Task, string, string, *models.ExecutorRunning, error) {
	session, err := e.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, nil, "", "", nil, fmt.Errorf("failed to get session: %w", err)
	}
	if session.TaskID != taskID {
		return nil, nil, "", "", nil, fmt.Errorf("session %s does not belong to task %s", sessionID, taskID)
	}
	executionID, err := e.agentManager.GetExecutionIDForSession(ctx, sessionID)
	if err != nil || executionID == "" {
		return nil, nil, "", "", nil, ErrExecutionNotFound
	}

	task, err := e.repo.GetTask(ctx, taskID)
	if err != nil {
		return nil, nil, "", "", nil, fmt.Errorf("failed to get task: %w", err)
	}

	existingRunning, runErr := e.repo.GetExecutorRunningBySessionID(ctx, sessionID)
	if runErr != nil && !errors.Is(runErr, models.ErrExecutorRunningNotFound) {
		probe := e.resolveExecutorConfig(
			ctx, session.ExecutorID, task.WorkspaceID, cloneMetadata(session.Metadata),
		)
		if models.ExecutorType(probe.ExecutorType) == models.ExecutorTypeKubernetes ||
			hasKubernetesRuntimeMetadata(session.Metadata) {
			return nil, nil, "", "", nil, fmt.Errorf("load model-switch runtime inventory: %w", runErr)
		}
		existingRunning = nil
	}
	acpSessionID := ""
	if existingRunning != nil {
		acpSessionID = existingRunning.ResumeToken
	}
	return session, task, acpSessionID, executionID, existingRunning, nil
}

func hasKubernetesRuntimeMetadata(metadata map[string]interface{}) bool {
	for key := range metadata {
		if strings.HasPrefix(key, "kubernetes_") {
			return true
		}
	}
	return false
}

func (e *Executor) resolveModelSwitchExecutorConfig(
	ctx context.Context,
	task *models.Task,
	session *models.TaskSession,
	running *models.ExecutorRunning,
) (executorConfig, error) {
	if running == nil || running.Runtime != agentruntime.RuntimeKubernetes {
		metadata := cloneMetadata(task.Metadata)
		if session.ExecutorProfileID != "" {
			if metadata == nil {
				metadata = make(map[string]interface{})
			}
			metadata[lifecycle.MetadataKeyExecutorProfileID] = session.ExecutorProfileID
		}
		return e.resolveExecutorConfig(ctx, session.ExecutorID, task.WorkspaceID, metadata), nil
	}
	metadata := cloneMetadata(session.Metadata)
	if metadata == nil {
		metadata = make(map[string]interface{})
	}
	if session.ExecutorProfileID != "" {
		metadata[lifecycle.MetadataKeyExecutorProfileID] = session.ExecutorProfileID
	}
	applyAuthoritativeKubernetesRunningMetadata(metadata, running.Metadata)
	config, err := e.applyRecordedKubernetesExecutorConfigToResumeRequest(
		ctx, &LaunchAgentRequest{}, session, metadata, running,
	)
	if err != nil {
		return executorConfig{}, err
	}
	return config, nil
}

func validateKubernetesModelSwitchAuthority(
	task *models.Task,
	session *models.TaskSession,
	executionID string,
	running *models.ExecutorRunning,
	config executorConfig,
) error {
	resolvedKubernetes := models.ExecutorType(config.ExecutorType) == models.ExecutorTypeKubernetes
	recordedKubernetes := running != nil && running.Runtime == agentruntime.RuntimeKubernetes
	if !resolvedKubernetes && !recordedKubernetes {
		return nil
	}
	if err := validateKubernetesModelSwitchRunningIdentity(task, session, executionID, running); err != nil {
		return err
	}
	return validateKubernetesModelSwitchConfig(task, session, running, config)
}

func validateKubernetesModelSwitchRunningIdentity(
	task *models.Task,
	session *models.TaskSession,
	executionID string,
	running *models.ExecutorRunning,
) error {
	if running == nil {
		return errors.New("switch Kubernetes model: authoritative running inventory is missing")
	}
	if running.Runtime != agentruntime.RuntimeKubernetes {
		return fmt.Errorf("switch Kubernetes model: recorded runtime is %q", running.Runtime)
	}
	if running.TaskID == "" || running.TaskID != task.ID {
		return errors.New("switch Kubernetes model: recorded task identity does not match")
	}
	if running.SessionID == "" || running.SessionID != session.ID {
		return errors.New("switch Kubernetes model: recorded session identity does not match")
	}
	if running.AgentExecutionID == "" || running.AgentExecutionID != executionID {
		return errors.New("switch Kubernetes model: recorded execution identity does not match")
	}
	return nil
}

func validateKubernetesModelSwitchConfig(
	task *models.Task,
	session *models.TaskSession,
	running *models.ExecutorRunning,
	config executorConfig,
) error {
	if config.ExecutorType != string(models.ExecutorTypeKubernetes) ||
		config.ExecutorID == "" || config.ExecutorID != running.ExecutorID {
		return errors.New("switch Kubernetes model: recorded executor is not an available Kubernetes executor")
	}
	if err := lifecycle.ValidateKubernetesResumeMetadata(
		config.Metadata, task.ID, session.ID, config.ExecutorCfg,
	); err != nil {
		return fmt.Errorf("switch Kubernetes model: validate recorded runtime: %w", err)
	}
	return nil
}

func (e *Executor) stopPreparedModelSwitchAgent(
	ctx context.Context,
	executionID string,
) error {
	e.logger.Info("stopping current agent for model switch",
		zap.String("agent_execution_id", executionID))
	if err := e.agentManager.StopAgent(ctx, executionID, false); err != nil {
		e.logger.Warn("failed to stop agent for model switch",
			zap.Error(err),
			zap.String("agent_execution_id", executionID))
		return fmt.Errorf("failed to stop agent for model switch: %w", err)
	}
	return nil
}

// launchModelSwitchAgent launches the new agent, persists state, and starts the process.
func (e *Executor) launchModelSwitchAgent(
	ctx context.Context,
	taskID, sessionID, newModel string,
	session *models.TaskSession,
	req *LaunchAgentRequest,
	existingRunning *models.ExecutorRunning,
	beforeAdmission func(executionID string) error,
	onDispatched func(executionID string),
	onFailure func(),
) error {
	resp, err := e.agentManager.LaunchAgent(ctx, req)
	if err != nil {
		e.logger.Error("failed to launch agent with new model",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
		return fmt.Errorf("failed to launch agent with new model: %w", err)
	}
	if err := e.registerModelSwitchInitialPromptCallbacks(
		resp.AgentExecutionID, req.ModelSwitchAttemptID, beforeAdmission, onDispatched, onFailure,
	); err != nil {
		e.cleanupUnstartedExecutionAfterPersistError(ctx, sessionID, resp.AgentExecutionID, err)
		return err
	}

	if err := e.persistModelSwitchState(ctx, taskID, sessionID, session, newModel); err != nil {
		e.cleanupUnstartedExecutionAfterPersistError(ctx, sessionID, resp.AgentExecutionID, err)
		return err
	}

	if err := e.agentManager.StartAgentProcess(ctx, resp.AgentExecutionID); err != nil {
		e.logger.Error("failed to start agent process after model switch",
			zap.String("task_id", taskID),
			zap.String("agent_execution_id", resp.AgentExecutionID),
			zap.Error(err))
		return fmt.Errorf("failed to start agent after model switch: %w", err)
	}
	if terminalState, terminal := e.stopStartedExecutionIfSessionTerminal(
		ctx,
		sessionID,
		resp.AgentExecutionID,
		"terminal model-switch start race",
	); terminal {
		return &SessionStateSupersededError{SessionID: sessionID, State: terminalState}
	}

	e.logger.Info("model switch complete, agent started",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID),
		zap.String("new_model", newModel),
		zap.String("agent_execution_id", resp.AgentExecutionID))

	return nil
}

func (e *Executor) registerModelSwitchInitialPromptCallbacks(
	executionID string,
	attemptID string,
	beforeAdmission func(executionID string) error,
	onDispatched func(executionID string),
	onFailure func(),
) error {
	if onDispatched == nil && onFailure == nil {
		if beforeAdmission == nil {
			return nil
		}
	}
	registrar, ok := e.agentManager.(interface {
		RegisterInitialPromptAdmissionCallbacksForAttempt(
			string, string, func(context.Context, string, []v1.MessageAttachment) error, func(), func(),
		) error
	})
	if !ok {
		return errors.New("agent manager cannot register attempt-owned initial prompt callbacks")
	}
	if err := registrar.RegisterInitialPromptAdmissionCallbacksForAttempt(
		executionID,
		attemptID,
		func(_ context.Context, _ string, _ []v1.MessageAttachment) error {
			if beforeAdmission != nil {
				return beforeAdmission(executionID)
			}
			return nil
		},
		func() {
			if onDispatched != nil {
				onDispatched(executionID)
			}
		},
		onFailure,
	); err != nil {
		return fmt.Errorf("failed to register attempt-owned initial prompt callbacks: %w", err)
	}
	return nil
}

func (e *Executor) registerInitialPromptDispatchCallbacks(
	executionID string,
	onDispatched func(executionID string),
	onFailure func(),
) error {
	if onDispatched == nil && onFailure == nil {
		return nil
	}
	registrar, ok := e.agentManager.(interface {
		RegisterInitialPromptDispatchCallbacks(string, func(), func()) error
	})
	if !ok {
		return errors.New("agent manager cannot register initial prompt dispatch callbacks")
	}
	if err := registrar.RegisterInitialPromptDispatchCallbacks(
		executionID,
		func() {
			if onDispatched != nil {
				onDispatched(executionID)
			}
		},
		onFailure,
	); err != nil {
		return fmt.Errorf("failed to register initial prompt dispatch callbacks: %w", err)
	}
	return nil
}

// Launch admission carries the prepared payload; model-switch admission only fences ownership.
func (e *Executor) registerInitialPromptCallbacks(
	executionID string,
	beforeAdmission func(context.Context, string, string, []v1.MessageAttachment) error,
	onDispatched func(executionID string),
	onCompleted func(executionID string),
	onFailure func(),
) error {
	if beforeAdmission == nil {
		if err := e.registerInitialPromptDispatchCallbacks(executionID, onDispatched, onFailure); err != nil {
			return err
		}
		return e.registerInitialPromptCompletionCallback(executionID, onCompleted)
	}
	registrar, ok := e.agentManager.(interface {
		RegisterInitialPromptAdmissionCallbacks(string, func(context.Context, string, []v1.MessageAttachment) error, func(), func()) error
	})
	if !ok {
		return errors.New("agent manager cannot register initial prompt admission callbacks")
	}
	if err := registrar.RegisterInitialPromptAdmissionCallbacks(executionID,
		func(ctx context.Context, prompt string, attachments []v1.MessageAttachment) error {
			return beforeAdmission(ctx, executionID, prompt, attachments)
		}, func() {
			if onDispatched != nil {
				onDispatched(executionID)
			}
		}, onFailure); err != nil {
		return err
	}
	return e.registerInitialPromptCompletionCallback(executionID, onCompleted)
}

func (e *Executor) registerInitialPromptCompletionCallback(
	executionID string,
	onCompleted func(executionID string),
) error {
	if onCompleted == nil {
		return nil
	}
	registrar, ok := e.agentManager.(interface {
		RegisterInitialPromptCompletionCallback(string, func()) error
	})
	if !ok {
		return errors.New("agent manager cannot register initial prompt completion callback")
	}
	if err := registrar.RegisterInitialPromptCompletionCallback(executionID, func() {
		onCompleted(executionID)
	}); err != nil {
		return fmt.Errorf("failed to register initial prompt completion callback: %w", err)
	}
	return nil
}

// buildSwitchModelRequest constructs a LaunchAgentRequest for a model switch, applying
// repository and worktree config from the existing session.
func (e *Executor) buildSwitchModelRequest(
	ctx context.Context,
	task *models.Task,
	session *models.TaskSession,
	sessionID, newModel, prompt string,
	attachments []v1.MessageAttachment,
	acpSessionID string,
	execConfig executorConfig,
	running *models.ExecutorRunning,
) (*LaunchAgentRequest, error) {
	req := &LaunchAgentRequest{
		TaskID:                  task.ID,
		OwnerUserID:             e.managedRuntimeOwnerUserID(ctx, task.WorkspaceID),
		WorkspaceID:             task.WorkspaceID,
		SessionID:               sessionID,
		TaskTitle:               task.Title,
		AgentProfileID:          session.AgentProfileID,
		TaskDescription:         prompt,
		Attachments:             append([]v1.MessageAttachment(nil), attachments...),
		ModelSwitchInput:        true,
		ModelSwitchAttemptID:    uuid.NewString(),
		ModelOverride:           newModel,
		ACPSessionID:            acpSessionID,
		ExecutorType:            execConfig.ExecutorType,
		ExecutorConfig:          execConfig.ExecutorCfg,
		ExecutorProfileConfig:   execConfig.ProfileConfig,
		ExecutorProfileResolved: execConfig.ProfileResolved,
		ExecutorProfileEnvVars:  append([]models.ProfileEnvVar(nil), execConfig.ProfileEnvVars...),
		AgentAuthMode:           execConfig.AgentAuthMode,
		AgentAuthModeExplicit:   execConfig.AgentAuthModeExplicit,
		Metadata:                execConfig.Metadata,
		SetupScript:             execConfig.SetupScript,
		IsEphemeral:             task.IsEphemeral,
		IsPassthrough:           session.IsPassthrough,
		TaskEnvironmentID:       session.TaskEnvironmentID,
	}
	if running != nil && running.Runtime == agentruntime.RuntimeKubernetes {
		req.PreviousExecutionID = running.AgentExecutionID
	}

	mcpMode, err := e.resolveTaskSessionMCPMode(ctx, task.ID, session, true)
	if err != nil {
		return nil, err
	}
	req.McpMode = mcpMode
	profileContext, err := e.PrepareTaskSessionMCPProfile(ctx, task.ID, session, true)
	if err != nil {
		return nil, err
	}
	req.McpProfile = &profileContext
	req.TaskDescription = sysprompt.AppendBuiltinBindingGuidance(req.TaskDescription, profileContext.BuiltinPackages)

	repositoryPath, err := e.applyRepositoryToSwitchRequest(ctx, req, session, execConfig)
	if err != nil {
		return nil, err
	}
	e.applyWorktreeToSwitchRequest(req, session, execConfig, repositoryPath)

	// Override repository URL with the running worktree path if available
	if running != nil && running.WorktreePath != "" {
		req.RepositoryURL = running.WorktreePath
	}
	e.injectGitLabWorkspaceCredentials(ctx, req)
	allRepos, err := e.resolveAllRepoInfo(ctx, task.ID)
	if err != nil {
		return nil, err
	}
	req.McpProviders = deriveMCPProviders(allRepos)
	for _, repoInfo := range allRepos {
		if repoInfo.RepositoryID == session.RepositoryID {
			req.ComparisonTarget = repoInfo.ComparisonTarget
			req.QualifiedPRBase = repoInfo.QualifiedPRBase
			break
		}
	}
	profileContext.Providers = req.McpProviders
	if err := e.resolveLaunchEnvironment(ctx, req, execConfig.ProfileEnvVars, allRepos); err != nil {
		return nil, err
	}

	return req, nil
}

// applyRepositoryToSwitchRequest resolves the repository for a model switch and sets
// the URL and branch on the request. Returns the local repository path.
func (e *Executor) applyRepositoryToSwitchRequest(ctx context.Context, req *LaunchAgentRequest, session *models.TaskSession, execConfig executorConfig) (string, error) {
	if session.RepositoryID == "" {
		return "", nil
	}
	repository, repoErr := e.repo.GetRepository(ctx, session.RepositoryID)
	if repoErr != nil || repository == nil {
		return "", nil
	}
	req.RepositoryURL = repository.LocalPath
	req.Branch = session.BaseBranch
	if e.capabilities != nil && e.capabilities.RequiresCloneURL(execConfig.ExecutorType) {
		cloneURL := repositoryCloneURL(repository)
		if cloneURL == "" {
			return "", ErrNoCloneURL
		}
		req.RepositoryURL = cloneURL
		if req.Metadata == nil {
			req.Metadata = make(map[string]interface{})
		}
		req.Metadata["repository_clone_url"] = cloneURL
	}
	return repository.LocalPath, nil
}

// applyWorktreeToSwitchRequest configures worktree fields on the request when applicable.
func (e *Executor) applyWorktreeToSwitchRequest(req *LaunchAgentRequest, session *models.TaskSession, execConfig executorConfig, repositoryPath string) {
	if !shouldUseWorktree(execConfig.ExecutorType) || repositoryPath == "" {
		return
	}
	req.UseWorktree = true
	req.RepositoryPath = repositoryPath
	req.RepositoryID = session.RepositoryID
	if session.BaseBranch != "" {
		req.BaseBranch = session.BaseBranch
	} else {
		req.BaseBranch = defaultBaseBranch
	}
	if len(session.Worktrees) > 0 && session.Worktrees[0].WorktreeID != "" {
		if req.Metadata == nil {
			req.Metadata = make(map[string]interface{})
		}
		req.Metadata["worktree_id"] = session.Worktrees[0].WorktreeID
	}
}

// persistModelSwitchState updates the session row's model metadata and state
// after a model switch launch. The executors_running row's agent_execution_id /
// container_id / status are written by the lifecycle manager during the launch
// itself (lifecycle.persistExecutorRunning) and not touched here.
func (e *Executor) persistModelSwitchState(ctx context.Context, taskID, sessionID string, session *models.TaskSession, newModel string) error {
	expectedState := session.State
	session.State = models.TaskSessionStateStarting
	session.UpdatedAt = time.Now().UTC()

	if session.AgentProfileSnapshot == nil {
		session.AgentProfileSnapshot = make(map[string]interface{})
	}
	session.AgentProfileSnapshot["model"] = newModel

	if err := e.updateSessionStarting(ctx, taskID, session, expectedState, true); err != nil {
		e.logger.Error("failed to update session after model switch",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
		return err
	}
	e.persistRuntimeModelMetadata(ctx, sessionID, session, newModel)
	return nil
}

// persistInPlaceModelSwitch updates the session snapshot model after a successful
// in-place model switch (no agent restart). Only the model field changes.
func (e *Executor) persistInPlaceModelSwitch(ctx context.Context, sessionID, newModel string) {
	session, err := e.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		e.logger.Warn("failed to get session for in-place model switch persistence",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return
	}
	if session.AgentProfileSnapshot == nil {
		session.AgentProfileSnapshot = make(map[string]interface{})
	}
	session.AgentProfileSnapshot["model"] = newModel
	var persistErr error
	if updater, ok := e.repo.(taskSessionAgentProfileSnapshotUpdater); ok {
		persistErr = updater.UpdateTaskSessionAgentProfileSnapshot(ctx, sessionID, session.AgentProfileSnapshot)
	} else {
		persistErr = e.repo.UpdateTaskSession(ctx, session)
	}
	if persistErr != nil {
		e.logger.Warn("failed to persist in-place model switch",
			zap.String("session_id", sessionID),
			zap.Error(persistErr))
		return
	}
	e.persistRuntimeModelMetadata(ctx, sessionID, session, newModel)
}

type taskSessionAgentProfileSnapshotUpdater interface {
	UpdateTaskSessionAgentProfileSnapshot(
		ctx context.Context,
		sessionID string,
		snapshot map[string]interface{},
	) error
}

func (e *Executor) persistRuntimeModelMetadata(ctx context.Context, sessionID string, session *models.TaskSession, modelID string) {
	writeCtx := context.WithoutCancel(ctx)
	_, _, err := repository.UpdateSessionRuntimeConfig(writeCtx, e.repo, session, func(cfg *models.SessionRuntimeConfig) {
		cfg.Model = modelID
	})
	if err != nil {
		e.logger.Warn("failed to persist runtime model after model switch",
			zap.String("session_id", sessionID),
			zap.String("model", modelID),
			zap.Error(err))
		return
	}
	resetContextWindow := e.onContextWindowReset
	if resetContextWindow == nil {
		resetContextWindow = func(ctx context.Context, sessionID string) error {
			return e.repo.SetSessionMetadataKey(ctx, sessionID, models.SessionMetaKeyContextWindow, nil)
		}
	}
	if err := resetContextWindow(writeCtx, sessionID); err != nil {
		e.logger.Warn("failed to clear context window after model switch",
			zap.String("session_id", sessionID),
			zap.String("model", modelID),
			zap.Error(err))
	}
}

// RespondToPermission sends a response to a permission request for a session
func (e *Executor) RespondToPermission(ctx context.Context, sessionID, pendingID, optionID string, cancelled bool) error {
	e.logger.Debug("responding to permission request",
		zap.String("session_id", sessionID),
		zap.String("pending_id", pendingID),
		zap.String("option_id", optionID),
		zap.Bool("cancelled", cancelled))

	return e.agentManager.RespondToPermissionBySessionID(ctx, sessionID, pendingID, optionID, cancelled)
}

// ListPendingPermissions returns live safe snapshots without starting an agent.
func (e *Executor) ListPendingPermissions(ctx context.Context, sessionID string) ([]streams.PendingAgentPermission, error) {
	permissions, err := e.agentManager.ListPendingPermissionsBySessionID(ctx, sessionID)
	if errors.Is(err, lifecycle.ErrNoExecutionForSession) {
		return nil, ErrExecutionNotFound
	}
	return permissions, err
}

// ResolvePermission selects one exact option on the current live request.
func (e *Executor) ResolvePermission(ctx context.Context, sessionID, requestID, pendingID, optionID string) (*streams.PermissionResolveResponse, error) {
	result, err := e.agentManager.ResolvePermissionBySessionID(ctx, sessionID, requestID, pendingID, optionID)
	if errors.Is(err, lifecycle.ErrNoExecutionForSession) {
		return nil, ErrExecutionNotFound
	}
	return result, err
}

func (e *Executor) CancelPermission(ctx context.Context, sessionID, requestID, pendingID string) (*streams.PermissionCancelResponse, error) {
	result, err := e.agentManager.CancelPermissionBySessionID(ctx, sessionID, requestID, pendingID)
	if errors.Is(err, lifecycle.ErrNoExecutionForSession) {
		return nil, ErrExecutionNotFound
	}
	return result, err
}

// IsNoExecutionForSessionError reports whether err is (or wraps)
// lifecycle.ErrNoExecutionForSession — "no live execution is tracked for
// this session" (process gone, backend restarted), as opposed to a
// transient lookup failure. Exposed here so callers outside
// internal/agent/runtime/ can distinguish this one specific, meaningful
// absence without importing internal/agent/runtime/lifecycle directly,
// which the architecture guard reserves for the runtime tier and its
// already-approved low-level adapters (this package is one).
func IsNoExecutionForSessionError(err error) bool {
	return errors.Is(err, lifecycle.ErrNoExecutionForSession)
}

// IsCancelEscalatedError reports whether the lifecycle manager locally
// released a stuck prompt after the agent failed to acknowledge cancellation.
func IsCancelEscalatedError(err error) bool {
	return errors.Is(err, lifecycle.ErrCancelEscalated)
}
