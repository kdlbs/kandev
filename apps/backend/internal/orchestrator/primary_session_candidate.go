package orchestrator

import (
	"context"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/task/models"
)

// primaryCandidateRank orders sessions for an automatic primary promotion. The
// ranking prefers a workflow-compatible session, then an unmatched session,
// then a parked session. A removal can fall back to a session awaiting recovery;
// a stop excludes that last rank.
type primaryCandidateRank int

const (
	// primaryCandidateAwaitingRecovery is available only as a removal fallback.
	primaryCandidateAwaitingRecovery primaryCandidateRank = iota
	// primaryCandidateParked stays available after workflow parking, ahead of
	// sessions awaiting recovery but below every other healthy candidate.
	primaryCandidateParked
	// primaryCandidateOther is a session whose profile is not the current
	// step's effective profile.
	primaryCandidateOther
	// primaryCandidateCompatible is a session that already uses the current
	// step's effective profile.
	primaryCandidateCompatible
)

type primarySessionCandidate struct {
	sessionID              string
	state                  models.TaskSessionState
	rank                   primaryCandidateRank
	awaitingRecoveryAction bool
}

type primaryCandidateAttemptKey struct {
	sessionID string
	state     models.TaskSessionState
	rank      primaryCandidateRank
}

// sessionStatePreference keeps the RUNNING > active > idle order as the
// tiebreak inside one rank, so the selector changes which rank wins and never
// how equal sessions are ordered.
func sessionStatePreference(state models.TaskSessionState) int {
	if state == models.TaskSessionStateRunning {
		return 2
	}
	if isActiveSessionState(state) {
		return 1
	}
	return 0
}

// workflowCompatibleSession reports whether a session uses the profile the
// task's current step expects. A task without a step, or with no resolvable
// profile, imposes no constraint.
func workflowCompatibleSession(task *models.Task, session *models.TaskSession, effectiveProfileID string) bool {
	if task == nil || task.WorkflowStepID == "" || effectiveProfileID == "" {
		return true
	}
	return session != nil && session.AgentProfileID == effectiveProfileID
}

// effectiveWorkflowProfileForTask resolves the profile the task's current step
// expects, or "" when the task has no step, the step cannot be read, or a
// completing entry has no agent work.
func (s *Service) effectiveWorkflowProfileForTask(ctx context.Context, task *models.Task) string {
	if task == nil || task.WorkflowStepID == "" || s.workflowStepGetter == nil {
		return ""
	}
	step, err := s.workflowStepGetter.GetStep(ctx, task.WorkflowStepID)
	if err != nil || step == nil {
		return ""
	}
	profile, err := s.resolveWorkflowStepProfileForTask(ctx, task, step)
	if err != nil {
		s.logger.Warn("failed to resolve workflow profile for primary selection",
			zap.String("task_id", task.ID),
			zap.String("step_id", step.ID),
			zap.Error(err))
		return ""
	}
	return profile
}

// bestPrimarySessionCandidate returns the highest-ranked eligible session.
//
// Terminal sessions are never candidates. activeOnly keeps each caller's
// eligibility: maybePromotePrimary passes true, so only an active session can
// inherit the role after a stop; promoteNextPrimaryAfterRemoval passes false,
// so any nonterminal session can inherit it after a deletion. Stop promotions
// exclude sessions awaiting recovery; removal promotions rank them last.
func (s *Service) bestPrimarySessionCandidate(
	ctx context.Context,
	taskID string,
	sessions []*models.TaskSession,
	excludedSessionID string,
	attemptedCandidates map[primaryCandidateAttemptKey]struct{},
	activeOnly, excludeAwaitingRecovery bool,
) primarySessionCandidate {
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		task = nil
	}
	effectiveProfileID := s.effectiveWorkflowProfileForTask(ctx, task)

	var (
		best                 *models.TaskSession
		bestRank             primaryCandidateRank
		bestState            int
		bestAwaitingRecovery bool
	)
	for _, session := range sessions {
		if session == nil || session.ID == excludedSessionID || isTerminalSessionState(session.State) {
			continue
		}
		if activeOnly && !isActiveSessionState(session.State) {
			continue
		}
		rank, awaitingRecovery := s.rankPrimarySessionCandidate(ctx, task, session, effectiveProfileID)
		if excludeAwaitingRecovery && rank == primaryCandidateAwaitingRecovery {
			continue
		}
		attemptKey := primaryCandidateAttemptKey{sessionID: session.ID, state: session.State, rank: rank}
		if _, attempted := attemptedCandidates[attemptKey]; attempted {
			continue
		}
		state := sessionStatePreference(session.State)
		if best == nil || rank > bestRank || (rank == bestRank && state > bestState) {
			best, bestRank, bestState, bestAwaitingRecovery = session, rank, state, awaitingRecovery
		}
	}
	if best == nil {
		return primarySessionCandidate{}
	}
	return primarySessionCandidate{
		sessionID: best.ID, state: best.State, rank: bestRank,
		awaitingRecoveryAction: bestAwaitingRecovery,
	}
}

// rankPrimarySessionCandidate keeps recovery availability ahead of workflow
// preference while preserving the existing ordering among healthy sessions.
func (s *Service) rankPrimarySessionCandidate(
	ctx context.Context, task *models.Task, session *models.TaskSession, effectiveProfileID string,
) (primaryCandidateRank, bool) {
	awaitingRecovery := s.sessionAwaitsRecoveryAction(ctx, session)
	if awaitingRecovery {
		return primaryCandidateAwaitingRecovery, true
	}
	if _, parked := models.LoadWorkflowParking(session.Metadata); parked {
		return primaryCandidateParked, false
	}
	if workflowCompatibleSession(task, session, effectiveProfileID) {
		return primaryCandidateCompatible, false
	}
	return primaryCandidateOther, false
}

func (s *Service) promotePrimaryFromRemainingSessions(
	ctx context.Context, taskID, excludedSessionID string, activeOnly, excludeAwaitingRecovery bool,
) (string, error) {
	attemptedCandidates := make(map[primaryCandidateAttemptKey]struct{})
	for {
		sessions, err := s.repo.ListTaskSessions(ctx, taskID)
		if err != nil {
			return "", err
		}
		candidate := s.bestPrimarySessionCandidate(
			ctx, taskID, sessions, excludedSessionID, attemptedCandidates, activeOnly, excludeAwaitingRecovery,
		)
		if candidate.sessionID == "" {
			return "", nil
		}
		if err := s.authorizeSession(ctx, candidate.sessionID); err != nil {
			return "", err
		}
		s.primarySwitchMu.Lock()
		promoted, err := s.repo.SetSessionPrimaryIfAutomaticCandidate(
			ctx, taskID, candidate.sessionID, activeOnly,
			!excludeAwaitingRecovery, candidate.awaitingRecoveryAction,
		)
		s.primarySwitchMu.Unlock()
		if err != nil {
			return "", err
		}
		if promoted {
			s.publishPrimarySessionUpdate(ctx, taskID, candidate.sessionID)
			return candidate.sessionID, nil
		}
		attemptedCandidates[primaryCandidateAttemptKey{
			sessionID: candidate.sessionID, state: candidate.state, rank: candidate.rank,
		}] = struct{}{}
	}
}
