package orchestrator

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

// ErrFixedProfileHeld refuses a manual attempt on a resource that only its
// owner can release.
var ErrFixedProfileHeld = errors.New("the provider account is held until its owner releases it")

const fixedAttemptReadyState = "ready"

// fixedProfileAttempt is one user's permission for one turn in one session while
// its provider resource waits. It is held in memory: a restart discards it.
type fixedProfileAttempt struct {
	incarnationID string
	resourceKey   string
	observation   uint64
	// claimed means a prompt is using the permission; turnID binds it to the
	// turn whose outcome settles it.
	claimed bool
	turnID  string
}

func (a fixedProfileAttempt) covers(session *models.TaskSession, suspension dynamicruntime.Suspension) bool {
	return a.incarnationID == session.QueueIncarnationID &&
		a.resourceKey == suspension.ResourceKey && a.observation == suspension.Observation
}

// fixedAttemptClaim is one dispatch's use of a permission.
type fixedAttemptClaim struct {
	release func()
	// accepted reports that the provider received the prompt.
	accepted *atomic.Bool
}

func (s *Service) newFixedAttemptClaim(sessionID string) *fixedAttemptClaim {
	return &fixedAttemptClaim{release: func() { s.returnFixedProfileAttempt(sessionID) }}
}

// finish returns the permission unless the provider accepted the prompt.
func (c *fixedAttemptClaim) finish() {
	if c == nil || (c.accepted != nil && c.accepted.Load()) {
		return
	}
	c.release()
}

func (c *fixedAttemptClaim) watch(accepted *atomic.Bool) {
	if c != nil {
		c.accepted = accepted
	}
}

type fixedProfileAttempts struct {
	mu        sync.Mutex
	bySession map[string]fixedProfileAttempt
}

func (a *fixedProfileAttempts) get(sessionID string) (fixedProfileAttempt, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	attempt, ok := a.bySession[sessionID]
	return attempt, ok
}

// update applies change to the session's attempt under the lock. Returning
// keep=false removes it.
func (a *fixedProfileAttempts) update(sessionID string, change func(fixedProfileAttempt, bool) (fixedProfileAttempt, bool)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	current, ok := a.bySession[sessionID]
	next, keep := change(current, ok)
	if !keep {
		delete(a.bySession, sessionID)
		return
	}
	if a.bySession == nil {
		a.bySession = map[string]fixedProfileAttempt{}
	}
	a.bySession[sessionID] = next
}

func (a *fixedProfileAttempts) claimedSessions() map[string]fixedProfileAttempt {
	a.mu.Lock()
	defer a.mu.Unlock()
	claimed := map[string]fixedProfileAttempt{}
	for sessionID, attempt := range a.bySession {
		if attempt.claimed {
			claimed[sessionID] = attempt
		}
	}
	return claimed
}

func (s *Service) grantFixedProfileAttempt(session *models.TaskSession, suspension dynamicruntime.Suspension) {
	s.fixedAttempts.update(session.ID, func(current fixedProfileAttempt, ok bool) (fixedProfileAttempt, bool) {
		if ok && current.covers(session, suspension) {
			return current, true
		}
		return fixedProfileAttempt{
			incarnationID: session.QueueIncarnationID,
			resourceKey:   suspension.ResourceKey,
			observation:   suspension.Observation,
		}, true
	})
}

// fixedProfileAttemptState reports whether the session's permission covers this
// suspension, and whether a prompt already uses it.
func (s *Service) fixedProfileAttemptState(session *models.TaskSession, suspension dynamicruntime.Suspension) (covered, claimed bool) {
	attempt, ok := s.fixedAttempts.get(session.ID)
	if !ok || !attempt.covers(session, suspension) {
		return false, false
	}
	return true, attempt.claimed
}

func (s *Service) claimFixedProfileAttempt(session *models.TaskSession, suspension dynamicruntime.Suspension) bool {
	claimed := false
	s.fixedAttempts.update(session.ID, func(current fixedProfileAttempt, ok bool) (fixedProfileAttempt, bool) {
		if ok && !current.claimed && current.covers(session, suspension) {
			current.claimed = true
			claimed = true
		}
		return current, ok
	})
	return claimed
}

func (s *Service) bindFixedProfileAttempt(sessionID, turnID string) {
	s.fixedAttempts.update(sessionID, func(current fixedProfileAttempt, ok bool) (fixedProfileAttempt, bool) {
		if ok && current.claimed && current.turnID == "" {
			current.turnID = turnID
		}
		return current, ok
	})
}

// returnFixedProfileAttempt makes a claim available again after a failure that
// never reached the provider.
func (s *Service) returnFixedProfileAttempt(sessionID string) {
	s.fixedAttempts.update(sessionID, func(current fixedProfileAttempt, ok bool) (fixedProfileAttempt, bool) {
		current.claimed, current.turnID = false, ""
		return current, ok
	})
}

func (s *Service) dropFixedProfileAttempt(sessionID string) {
	s.fixedAttempts.update(sessionID, func(current fixedProfileAttempt, _ bool) (fixedProfileAttempt, bool) {
		return current, false
	})
}

// settleCleanFixedProfileAttempt takes the permission bound to a turn that is
// about to complete cleanly. The caller reports whether checked settlement
// succeeded; only then does the proof close the circuit it was permitted on.
func (s *Service) settleCleanFixedProfileAttempt(sessionID, turnID, resourceKey string) func(settled bool) {
	var taken fixedProfileAttempt
	found := false
	s.fixedAttempts.update(sessionID, func(current fixedProfileAttempt, ok bool) (fixedProfileAttempt, bool) {
		if ok && turnID != "" && current.claimed && current.resourceKey == resourceKey &&
			(current.turnID == turnID || current.turnID == "") {
			taken, found = current, true
			return current, false
		}
		return current, ok
	})
	return func(settled bool) {
		if !found {
			return
		}
		if !settled {
			s.fixedAttempts.update(sessionID, func(current fixedProfileAttempt, ok bool) (fixedProfileAttempt, bool) {
				if ok {
					return current, true
				}
				return taken, true
			})
			return
		}
		if s.profileExecutionResolver.CloseFixedProfileCircuit(taken.resourceKey, taken.observation) {
			s.signalCeilingSweep()
		}
	}
}

// reconcileFixedProfileAttempts ends permissions whose turn ended without proof
// and records the wait again while the resource is still suspended.
func (s *Service) reconcileFixedProfileAttempts(ctx context.Context) {
	if s.turnService == nil {
		return
	}
	for sessionID, attempt := range s.fixedAttempts.claimedSessions() {
		turn, err := s.turnService.GetActiveTurn(ctx, sessionID)
		if err != nil && !isNoActiveTurnError(err) {
			s.logger.Warn("could not check the turn of a manual provider attempt",
				zap.String("session_id", sessionID), zap.Error(err))
			continue
		}
		if turn != nil && (attempt.turnID == "" || turn.ID == attempt.turnID) {
			s.bindFixedProfileAttempt(sessionID, turn.ID)
			continue
		}
		if attempt.turnID == "" {
			// The dispatch has not opened its turn yet.
			continue
		}
		s.dropSettledFixedProfileAttempt(sessionID, attempt.turnID)
		session, err := s.repo.GetTaskSession(ctx, sessionID)
		if err != nil || session == nil {
			continue
		}
		if suspension, known := s.fixedProfileSuspensionForSession(ctx, session); known && suspension.Blocked() {
			s.surfaceFixedProfileSuspension(ctx, sessionID, suspension)
		}
	}
}

// dropSettledFixedProfileAttempt removes the permission only while it is still
// bound to the observed turn; a later prompt may have claimed it again.
func (s *Service) dropSettledFixedProfileAttempt(sessionID, turnID string) {
	s.fixedAttempts.update(sessionID, func(current fixedProfileAttempt, ok bool) (fixedProfileAttempt, bool) {
		return current, ok && current.turnID != turnID
	})
}

// releaseFixedProfileWaitForAttempt closes the notice and requests delivery,
// reloading once when another writer changed the session.
func (s *Service) releaseFixedProfileWaitForAttempt(ctx context.Context, session *models.TaskSession) error {
	for attemptNumber := 0; attemptNumber < 2; attemptNumber++ {
		if fixedProfileWaitOf(session) == nil {
			return nil
		}
		if s.clearFixedProfileWaitForAttempt(ctx, session) {
			s.drainReleasedFixedProfileSession(ctx, session)
			return nil
		}
		current, err := s.repo.GetTaskSession(ctx, session.ID)
		if err != nil {
			return err
		}
		session = current
	}
	return ErrRouteActionActiveTurn
}

// retryFixedProfileWait is the fixed-profile form of the retry route action: it
// permits one turn now instead of waiting for the reported reset.
func (s *Service) retryFixedProfileWait(ctx context.Context, sessionID string) (*RouteActionResult, error) {
	if err := s.authorizeSessionPrompt(ctx, sessionID); err != nil {
		return nil, err
	}
	releaseRouteAction := s.acquireRouteActionOperationLock(sessionID)
	defer releaseRouteAction()
	if attempt, ok := s.fixedAttempts.get(sessionID); ok && attempt.claimed {
		return nil, ErrRouteActionActiveTurn
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	// An open turn is not proof of work: a message sent during the wait holds
	// one until it is delivered.
	if session.State == models.TaskSessionStateRunning || session.State == models.TaskSessionStateStarting {
		return nil, ErrRouteActionActiveTurn
	}
	suspension, known := s.fixedProfileSuspensionForSession(ctx, session)
	if known && suspension.Blocked() {
		if suspension.Until.IsZero() {
			return nil, ErrFixedProfileHeld
		}
		s.grantFixedProfileAttempt(session, suspension)
	}
	if err := s.releaseFixedProfileWaitForAttempt(ctx, session); err != nil {
		return nil, err
	}
	return &RouteActionResult{
		SessionID: session.ID, LogicalProfileID: session.AgentProfileID,
		ExecutionProfileID: fixedSessionProfileID(session), State: fixedAttemptReadyState,
	}, nil
}

// retryFixedProfileRoute claims the retry action of a fixed-profile session.
// Dynamic sessions stay with the route handler.
func (s *Service) retryFixedProfileRoute(ctx context.Context, sessionID string) (*RouteActionResult, bool, error) {
	if s.repo == nil {
		return nil, false, nil
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		if s.routeActionHandler != nil {
			return nil, false, nil
		}
		return nil, true, err
	}
	if session.RouteGeneration > 0 {
		return nil, false, nil
	}
	if s.profileExecutionResolver == nil || !s.profileExecutionResolver.Enabled() {
		if s.routeActionHandler != nil {
			return nil, false, nil
		}
		return nil, true, ErrRouteActionRequiresDynamicProfile
	}
	result, err := s.retryFixedProfileWait(ctx, sessionID)
	return result, true, err
}

// grantRecoveryAttempt permits the turn that a user's recovery action starts.
// The returned function removes the permission when the recovery fails.
func (s *Service) grantRecoveryAttempt(ctx context.Context, session *models.TaskSession) func() {
	noop := func() {}
	if s.profileExecutionResolver == nil || s.isDynamicPromptSession(session) ||
		s.authorizeSessionPrompt(ctx, session.ID) != nil {
		return noop
	}
	profileID := fixedSessionProfileID(session)
	suspension, known := s.profileExecutionResolver.FixedProfileSuspension(ctx, profileID, time.Now())
	if !known || !suspension.Blocked() || suspension.Until.IsZero() {
		return noop
	}
	s.grantFixedProfileAttempt(session, suspension)
	if fixedProfileWaitOf(session) != nil {
		s.clearFixedProfileWaitForAttempt(ctx, session)
	}
	return func() { s.dropFixedProfileAttempt(session.ID) }
}

// drainReleasedFixedProfileSession requests one ordinary queue delivery for a
// session whose wait was just cleared.
func (s *Service) drainReleasedFixedProfileSession(ctx context.Context, session *models.TaskSession) {
	if s.messageQueue == nil {
		return
	}
	current, err := s.repo.GetTaskSession(ctx, session.ID)
	if err == nil && current != nil && current.State == models.TaskSessionStateCreated {
		s.NotifyQueuedUserPrompt(ctx, session.TaskID, session.ID)
		return
	}
	s.CheckQueueAdmissionReadiness(ctx, messagequeue.QueueSessionIdentity{
		TaskID: session.TaskID, SessionID: session.ID, SessionIncarnationID: session.QueueIncarnationID,
	})
}
