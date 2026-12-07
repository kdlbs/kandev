package service

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"time"

	runsmodels "github.com/kandev/kandev/internal/runs/models"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/office/models"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/worktree"
)

// MaxRetryCount is the maximum number of retry attempts before marking failed.
const MaxRetryCount = 4

// retryDelays defines the backoff schedule for run retries.
var retryDelays = []time.Duration{
	2 * time.Minute,
	10 * time.Minute,
	30 * time.Minute,
	2 * time.Hour,
}

// HandleRunFailure handles a failed run by scheduling a retry or
// marking it as permanently failed and escalating to the CEO agent.
// A launch-validation failure and an explicitly permanent workspace refusal
// (including a required worktree proven unavailable for reuse) are never
// retried. Other workspace errors may be inconclusive repository
// reads or ownership races, so they keep the bounded retry path. Inheritance
// that is still pending on a live parent is recorded once before retry.
func (s *Service) HandleRunFailure(
	ctx context.Context, run *runsmodels.Run, runErr error,
) error {
	if errors.Is(runErr, ErrRunSessionSettlementUnconfirmed) {
		s.logger.Warn("holding taskless run until run-session settlement is confirmed",
			zap.String("run_id", run.ID), zap.Error(runErr))
		return nil
	}
	pendingInheritance := errors.Is(runErr, taskmodels.ErrInheritedWorkspacePending)
	if routingerr.IsBuiltCommandValidationError(runErr) ||
		errors.Is(runErr, taskmodels.ErrWorkspaceReusePermanent) ||
		errors.Is(runErr, worktree.ErrReuseWorktreeUnavailable) {
		return s.escalateFailure(ctx, run, runErr)
	}
	if pendingInheritance && run.RetryCount == 0 {
		s.recordInheritancePending(ctx, run, runErr)
	}
	if run.RetryCount < MaxRetryCount {
		errMsg := ""
		if runErr != nil {
			errMsg = runErr.Error()
		}
		if isRateLimitError(errMsg) {
			if resetAt := parseRateLimitResetTime(errMsg, time.Now().UTC()); resetAt != nil {
				return s.scheduleRetryAt(ctx, run, *resetAt, "rate_limit_parsed")
			}
		}
		return s.scheduleRetry(ctx, run)
	}
	return s.escalateFailure(ctx, run, runErr)
}

// recordInheritancePending makes a launch that waits for its parent's
// workspace visible on its first deferral without escalating it: a warn run
// event and a run-scoped activity entry both carry the refusal reason.
func (s *Service) recordInheritancePending(ctx context.Context, run *runsmodels.Run, runErr error) {
	reason := runErr.Error()
	s.AppendRunEvent(ctx, run.ID, "workspace.inheritance_pending", "warn", map[string]interface{}{
		runEventFieldErrorMessage: reason,
	})
	agent, err := s.GetAgentFromConfig(ctx, run.AgentProfileID)
	if err != nil {
		return
	}
	s.LogActivityWithRun(ctx, agent.WorkspaceID, "system", "scheduler",
		"run.workspace_pending", "agent", run.AgentProfileID,
		mustJSON(map[string]string{"run_id": run.ID, "reason": run.Reason, "error": reason}), run.ID, "")
}

// scheduleRetry re-queues the run with exponential backoff + jitter.
func (s *Service) scheduleRetry(ctx context.Context, run *runsmodels.Run) error {
	if stale, reason := isRetryStale(run); stale {
		return s.cancelRetry(ctx, run, reason)
	}
	delay := retryDelayWithJitter(run.RetryCount)
	retryAt := time.Now().UTC().Add(delay)
	newCount := run.RetryCount + 1

	s.logger.Info("scheduling run retry",
		zap.String("run_id", run.ID),
		zap.Int("retry_count", newCount),
		zap.Duration("delay", delay),
		zap.Time("retry_at", retryAt),
		zap.String("source", "backoff"))

	return s.repo.ScheduleRetry(ctx, run.ID, retryAt, newCount)
}

// scheduleRetryAt re-queues the run for an explicit absolute time,
// logging the source and the parsed reset time for observability.
func (s *Service) scheduleRetryAt(
	ctx context.Context,
	run *runsmodels.Run,
	retryAt time.Time,
	source string,
) error {
	if stale, reason := isRetryStale(run); stale {
		return s.cancelRetry(ctx, run, reason)
	}
	newCount := run.RetryCount + 1

	s.logger.Info("scheduling run retry",
		zap.String("run_id", run.ID),
		zap.Int("retry_count", newCount),
		zap.Time("retry_at", retryAt),
		zap.Time("parsed_reset_at", retryAt),
		zap.String("source", source))

	return s.repo.ScheduleRetry(ctx, run.ID, retryAt, newCount)
}

// retryMaxAge is the maximum age of the original run before retries are abandoned.
const retryMaxAge = 24 * time.Hour

// isRetryStale returns (true, reason) when retrying the run would be pointless.
func isRetryStale(run *runsmodels.Run) (bool, string) {
	if time.Since(run.RequestedAt) > retryMaxAge {
		return true, "run_too_old"
	}
	return false, ""
}

// cancelRetry cancels a run that is too stale to retry. Terminal-shape
// recording and the OfficeRunProcessed broadcast only happen when the
// cancel actually applied: a run another writer already finished or
// failed must not be reported to subscribers as cancelled.
func (s *Service) cancelRetry(ctx context.Context, run *runsmodels.Run, reason string) error {
	s.logger.Info("cancelling stale run retry",
		zap.String("run_id", run.ID),
		zap.String("reason", reason))
	cancelled, err := s.repo.CancelRun(ctx, run.ID, reason)
	if err != nil {
		return err
	}
	s.clearAgentWorking(ctx, run.AgentProfileID, run.ID)
	if !cancelled {
		return nil
	}
	s.recordTerminalShape(ctx, run, RunStatusCancelled, nil)
	s.publishRunProcessed(ctx, run.ID, RunStatusCancelled, run)
	return nil
}

// escalateFailure marks the run as permanently failed, logs an inbox
// item, and queues an agent_error run for the CEO agent.
func (s *Service) escalateFailure(
	ctx context.Context, run *runsmodels.Run, runErr error,
) error {
	wrote, err := s.FailRun(ctx, run.ID)
	if err != nil {
		return fmt.Errorf("fail run: %w", err)
	}
	s.clearAgentWorking(ctx, run.AgentProfileID, run.ID)
	if !wrote {
		// Already terminal via another writer (e.g. a concurrent cancel)
		// between the retry decision and this write — nothing left to
		// escalate (Review round 3, R3-1).
		return nil
	}

	agent, err := s.GetAgentFromConfig(ctx, run.AgentProfileID)
	if err != nil {
		s.logger.Error("failed to get agent for escalation",
			zap.String("agent_id", run.AgentProfileID), zap.Error(err))
		return nil
	}

	// Log activity as agent error for inbox visibility.
	errMsg := "unknown"
	if runErr != nil {
		errMsg = runErr.Error()
	}
	s.LogActivityWithRun(ctx, agent.WorkspaceID, "system", "scheduler",
		"agent.error", "agent", run.AgentProfileID,
		mustJSON(map[string]string{
			"run_id": run.ID,
			"reason": run.Reason,
			"error":  errMsg,
		}), run.ID, "")

	s.logger.Warn("run permanently failed after max retries",
		zap.String("run_id", run.ID),
		zap.String("agent", agent.Name),
		zap.Int("retry_count", run.RetryCount))

	// Queue agent_error run for CEO if one exists.
	s.queueCEOAgentError(ctx, agent, run, errMsg)
	return nil
}

// failRunNoEscalation performs escalateFailure's non-escalating half for a
// budget-admission fault (AC-OFFICE-BUDGET-001.17/-006.4): it marks the run
// permanently failed and records one operator-visible activity entry
// naming cause, but does not re-fetch the agent and does not call
// queueCEOAgentError. A run failed by a budget-admission fault must not
// queue any new run, by any path.
func (s *Service) failRunNoEscalation(
	ctx context.Context, run *runsmodels.Run, agent *models.AgentInstance,
	cause budgetDeferralCause, policyID string,
) error {
	wrote, err := s.FailRun(ctx, run.ID)
	if err != nil {
		return fmt.Errorf("fail run: %w", err)
	}
	s.clearAgentWorking(ctx, run.AgentProfileID, run.ID)
	if !wrote {
		// Already terminal via another writer (e.g. a concurrent cancel)
		// between the budget decision and this write — nothing left to
		// report (Review round 3, R3-1).
		return nil
	}

	fields := map[string]string{activityFieldCeiling: ceilingNotDetermined}
	if policyID != "" {
		fields["policy_id"] = policyID
	}
	s.LogActivityWithRun(ctx, agent.WorkspaceID, "system", "scheduler",
		cause.failedAction(), "agent", run.AgentProfileID,
		mustJSON(fields), run.ID, "")

	s.logger.Warn("run permanently failed by budget admission fault",
		zap.String("run_id", run.ID),
		zap.String("agent", agent.Name),
		zap.Int("retry_count", run.RetryCount))
	return nil
}

// queueCEOAgentError finds the CEO agent in the workspace and queues an
// agent_error run for it. When the failing run's agent IS the CEO, the
// escalation is skipped rather than re-queuing the CEO to handle its own
// failure — the run failure and inbox activity are already recorded by the
// caller, so skipping here loses no visibility, only the self-escalation
// loop.
func (s *Service) queueCEOAgentError(
	ctx context.Context, agent *models.AgentInstance,
	run *runsmodels.Run, errMsg string,
) {
	ceos, err := s.ListAgentInstancesFiltered(ctx, agent.WorkspaceID,
		AgentListFilter{Role: string(models.AgentRoleCEO)})
	if err != nil || len(ceos) == 0 {
		return
	}
	if run.AgentProfileID == ceos[0].ID {
		s.logger.Warn("skipped agent_error self-escalation for CEO's own failure",
			zap.String("run_id", run.ID),
			zap.String("ceo_agent_id", ceos[0].ID))
		return
	}
	payload := mustJSON(map[string]string{
		"failed_agent_id":   run.AgentProfileID,
		"failed_session_id": run.SessionID,
		"run_id":            run.ID,
		"error":             errMsg,
	})
	// The failed run's own id makes this occurrence identity: one escalation
	// per failed run per CEO, but a later run by the same agent that also
	// fails escalates again instead of being silently swallowed by a
	// permanently-unique-per-pair key.
	key := fmt.Sprintf("agent_error:%s:%s", run.ID, ceos[0].ID)
	_, _ = s.QueueRun(ctx, ceos[0].ID, RunReasonAgentError, payload, key)
}

// retryDelayWithJitter returns the base delay for a given retry index
// plus up to 25% random jitter.
func retryDelayWithJitter(retryIndex int) time.Duration {
	if retryIndex < 0 || retryIndex >= len(retryDelays) {
		retryIndex = len(retryDelays) - 1
	}
	base := retryDelays[retryIndex]
	jitter := time.Duration(rand.Int63n(int64(base / 4)))
	return base + jitter
}
