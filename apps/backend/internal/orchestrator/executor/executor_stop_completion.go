package executor

import (
	"context"
	"errors"
	"fmt"
	"strings"

	runtimeapi "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/task/models"
)

// ErrSessionShutdownIdentityChanged reports that a shutdown request's captured
// queue/execution identity no longer matches the target session. The caller
// must not start or repeat cleanup against the replacement.
var ErrSessionShutdownIdentityChanged = errors.New("session shutdown identity changed")

// ErrSessionStopBusy reports that the session stop lock could not be acquired
// within the caller's request context, before any stop side effects started.
var ErrSessionStopBusy = errors.New("session stop busy")

// SessionShutdownIdentity captures the immutable target evidence supplied by
// a client for a stop or delete request. Nil fields are not checked for legacy
// callers that do not send identity evidence.
type SessionShutdownIdentity struct {
	QueueIncarnationID *string
	AgentExecutionID   *string
}

// ValidateSessionShutdownIdentity checks the expected target identity against
// the current persisted session projection under the caller's admission fence.
func ValidateSessionShutdownIdentity(session *models.TaskSession, expected *SessionShutdownIdentity) error {
	if session == nil || expected == nil {
		return nil
	}
	if expected.QueueIncarnationID != nil &&
		strings.TrimSpace(session.QueueIncarnationID) != strings.TrimSpace(*expected.QueueIncarnationID) {
		return fmt.Errorf("%w: queue incarnation changed", ErrSessionShutdownIdentityChanged)
	}
	if expected.AgentExecutionID != nil &&
		strings.TrimSpace(session.AgentExecutionID) != strings.TrimSpace(*expected.AgentExecutionID) {
		return fmt.Errorf("%w: execution identity changed", ErrSessionShutdownIdentityChanged)
	}
	return nil
}

// LaunchAdmissionLeaseKey carries a retainer for an admitted session launch
// through asynchronous startup work. Deletion claims conflict with retained
// lease references until the startup owner finishes.
type LaunchAdmissionLeaseKey struct{}

type launchAdmissionLease interface {
	Retain() (func(), bool)
}

func retainLaunchAdmission(ctx context.Context) (func(), bool) {
	if ctx == nil {
		return func() {}, true
	}
	lease, _ := ctx.Value(LaunchAdmissionLeaseKey{}).(launchAdmissionLease)
	if lease == nil {
		return func() {}, true
	}
	return lease.Retain()
}

// SessionStopPlan is the single prepared interactive stop of one captured
// execution. Run may be invoked once after the caller has released session
// locks and owns a detached completion goroutine.
type SessionStopPlan struct {
	Changed              bool
	FinalState           models.TaskSessionState
	ExecutionID          string
	SessionIncarnationID string
	stop                 func(context.Context) error
}

// Run executes the prepared StopAgentWithReason call with a detached context so
// a disconnected waiter cannot cancel cleanup.
func (p *SessionStopPlan) Run(ctx context.Context) error {
	if p == nil || p.stop == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return p.stop(context.WithoutCancel(ctx))
}

// PrepareSessionStop performs the logical stop transition under the session
// lock, registers stop ownership before cancellation, and propagates
// persistence failures. Ownership of the runtime teardown is returned to the
// caller as a single plan executed after the lock is released.
func (e *Executor) PrepareSessionStop(
	ctx context.Context,
	sessionID, reason string,
	force bool,
) (*SessionStopPlan, error) {
	return e.PrepareSessionStopWithIdentity(ctx, sessionID, reason, force, nil)
}

// PrepareSessionStopWithIdentity prepares the single stop only after the
// current session and resolved execution still match the captured identity.
func (e *Executor) PrepareSessionStopWithIdentity(
	ctx context.Context,
	sessionID, reason string,
	force bool,
	expected *SessionShutdownIdentity,
) (*SessionStopPlan, error) {
	sessionLock := e.getSessionLock(sessionID)
	if err := sessionLock.LockContext(ctx); err != nil {
		return nil, fmt.Errorf("%w: session %s lock unavailable: %w",
			ErrSessionStopBusy, sessionID, err)
	}
	defer sessionLock.Unlock()
	session, err := e.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		if errors.Is(err, models.ErrTaskSessionNotFound) {
			return nil, fmt.Errorf("%w: %w: %w", ErrExecutionNotFound, runtimeapi.ErrNotFound, err)
		}
		return nil, ErrExecutionNotFound
	}
	if err := ValidateSessionShutdownIdentity(session, expected); err != nil {
		return nil, err
	}
	executionID, err := e.resolveExecutionIDForStop(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if expected != nil && expected.AgentExecutionID != nil &&
		strings.TrimSpace(executionID) != strings.TrimSpace(*expected.AgentExecutionID) {
		return nil, fmt.Errorf("%w: resolved execution changed", ErrSessionShutdownIdentityChanged)
	}
	e.logStop(session, executionID, reason, force)
	releaseStopOwner := e.registerStopOwner(sessionID, executionID, force)
	changed, finalState, stateErr := e.transitionSessionState(
		ctx, session.TaskID, sessionID, models.TaskSessionStateCancelled, reason,
	)
	if stateErr != nil {
		if releaseStopOwner != nil {
			releaseStopOwner()
		}
		return nil, fmt.Errorf("cancel session %q: %w", sessionID, stateErr)
	}
	incarnationID := session.QueueIncarnationID
	if incarnationID == "" {
		incarnationID = session.ID
	}
	plan := &SessionStopPlan{
		Changed:              changed,
		FinalState:           finalState,
		ExecutionID:          executionID,
		SessionIncarnationID: incarnationID,
	}
	plan.stop = func(stopCtx context.Context) error {
		return e.agentManager.StopAgentWithReason(stopCtx, executionID, reason, force)
	}
	return plan, nil
}
