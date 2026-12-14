package service

import (
	"context"
	"database/sql"
	"errors"
	"time"

	runsmodels "github.com/kdlbs/kandev/apps/backend/internal/runs/models"

	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/events"
	"github.com/kdlbs/kandev/apps/backend/internal/events/bus"
	"github.com/kdlbs/kandev/apps/backend/internal/office/models"
	"github.com/kdlbs/kandev/apps/backend/internal/runs/commentkeys"
	runssqlite "github.com/kdlbs/kandev/apps/backend/internal/runs/repository/sqlite"
)

// ClaimNextRun atomically claims the next eligible run from the queue.
// Returns nil, nil if no run is available.
func (s *Service) ClaimNextRun(ctx context.Context) (*runsmodels.Run, error) {
	req, err := s.repo.ClaimNextEligibleRun(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s.logger.Info("run claimed",
		zap.String("id", req.ID),
		zap.String("agent", req.AgentProfileID),
		zap.String("reason", req.Reason))
	workspaceID := LoopUnattributedWorkspace
	if agent, err := s.GetAgentFromConfig(ctx, req.AgentProfileID); err == nil && agent != nil {
		workspaceID = agent.WorkspaceID
	}
	IncLoopRunClaimed(workspaceID)
	return req, nil
}

// FinishRun marks a claimed run as finished, records outcome (one of the
// eight docs/specs/task-delivery-ledger/spec.md "Office run outcome"
// values — the call site's semantic label, never invented), and publishes
// an OfficeRunProcessed bus event. The run row is fetched first so the
// published payload carries enough context (agent, task, comment, reason)
// for downstream WS consumers to scope updates.
//
// Returns wrote=false when the guarded write was a no-op — the run was
// no longer claimed (already terminal via a concurrent writer, e.g. a
// cancel) by the time this statement ran — so there is nothing to
// classify or publish (Review round 3, R3-1).
func (s *Service) FinishRun(ctx context.Context, id, outcome string) (bool, error) {
	return s.transitionRunTerminal(ctx, id, RunStatusFinished, &outcome)
}

// FailRun marks a claimed run as failed and publishes an
// OfficeRunProcessed event. outcome is written as NULL: a failed run is
// bucketed by RunCountsByDayForAgent on status alone and never reaches the
// outcome-derived buckets, so no value from the five-value vocabulary is
// invented for it. See FinishRun for the lifecycle contract and the
// wrote=false no-op case.
func (s *Service) FailRun(ctx context.Context, id string) (bool, error) {
	return s.transitionRunTerminal(ctx, id, RunStatusFailed, nil)
}

// transitionRunTerminal updates the run row to the given terminal status
// and outcome (nil writes SQL NULL) and emits OfficeRunProcessed.
// FinishRun returns the row as it stands right after that write (via
// RETURNING), so the published payload and the terminal-shape
// classification both read the same statement that persisted the change —
// neither depends on a separate read succeeding independently of it.
// Publish errors are logged at debug and swallowed; persistence errors are
// returned to the caller.
//
// FinishRun's guarded write (status = 'claimed') returns a nil run when
// another writer already moved the row to a different terminal state
// between the caller's read and this statement — nothing to classify or
// publish in that case, so this returns wrote=false without touching
// recordTerminalShape or publishRunProcessed (Review round 3, R3-1).
//
// Deliberately does NOT release the task checkout: transitionRunTerminal
// is reached by every terminal run, including ones that never held the
// checkout in the first place (the "agent not active" / idle-skip /
// tree-gated / checkout-contended-error branches in processRun, all of
// which finish a run before it ever reaches checkoutTask). Owner-scoping
// releaseTaskCheckoutForRun by run.AgentProfileID guards a DIFFERENT
// agent's live lock, but not the case where a second, pre-checkout run
// for the SAME agent + task races a first run that is genuinely still
// executing and holds the checkout — that second run's release matches
// the first run's own checkout_agent_id and steals its own live lock out
// from under it. Callers that KNOW their run actually held the checkout
// call releaseTaskCheckoutForRun explicitly instead, and only when this
// method reports wrote=true: handleAgentCompleted /
// handleTasklessAgentCompleted (event_subscribers.go) for the
// launched-run completion path, and HandleAgentFailure (failure.go) for
// the launched-run failure path.
func (s *Service) transitionRunTerminal(ctx context.Context, id, status string, outcome *string) (bool, error) {
	run, err := s.repo.FinishRun(ctx, id, status, outcome)
	if err != nil {
		return false, err
	}
	if run == nil {
		return false, nil
	}
	s.recordTerminalShape(ctx, run, status, outcome)
	s.publishRunProcessed(ctx, id, status, run)
	return true, nil
}

// recordTerminalShape classifies the just-persisted terminal transition
// (REQ-OFFICE-LOOP-LIVENESS-005) and increments office_loop_terminal_total
// by the resulting shape. run is nil when transitionRunTerminal's
// pre-fetch failed; there is nothing to classify in that case. The
// workspace label falls back to LoopUnattributedWorkspace when the
// owning agent can't be resolved, matching AC-003.8 — never dropped,
// never guessed into a real workspace's totals.
func (s *Service) recordTerminalShape(ctx context.Context, run *runsmodels.Run, status string, outcome *string) {
	if run == nil {
		return
	}
	activationInstant, activationPublished := s.repo.LoopLivenessActivation()
	shape := ClassifyTerminalRun(status, outcome, run.SessionID, run.RequestedAt, activationInstant, activationPublished)
	workspaceID := LoopUnattributedWorkspace
	if agent, err := s.GetAgentFromConfig(ctx, run.AgentProfileID); err == nil && agent != nil {
		workspaceID = agent.WorkspaceID
	}
	IncLoopTerminal(workspaceID, string(shape))
}

// recordTerminalShapesForCancelledRuns classifies and counts one
// cancelled-transition shape per row a bulk cancel (CancelRunsForTasks,
// BulkCancelRuns) actually persisted — a bulk write covers rows whose
// session_id can differ per row (a claimed run may have already launched),
// so each row is classified individually rather than assuming one shape
// for the whole batch.
func (s *Service) recordTerminalShapesForCancelledRuns(ctx context.Context, cancelled []runssqlite.CancelledRun) {
	for _, row := range cancelled {
		s.recordTerminalShape(ctx, &runsmodels.Run{
			AgentProfileID: row.AgentProfileID,
			SessionID:      row.SessionID,
			RequestedAt:    row.RequestedAt,
		}, RunStatusCancelled, nil)
	}
}

// RecordCancelledRunTerminalShapes is recordTerminalShapesForCancelledRuns,
// exported for the dashboard package's TerminalShapeRecorder seam — a
// dashboard-driven cancellation (displaced participant) reaches the same
// counter every other cancellation path reaches, without a second,
// divergence-prone classification implementation in dashboard.
func (s *Service) RecordCancelledRunTerminalShapes(ctx context.Context, cancelled []runssqlite.CancelledRun) {
	s.recordTerminalShapesForCancelledRuns(ctx, cancelled)
}

// releaseTaskCheckoutForRun releases the run's task checkout. Call this
// only when the caller knows run genuinely held the checkout (a launched
// run that reached checkoutTask) — see transitionRunTerminal's doc for why
// it is not called unconditionally on every terminal transition. Safe to call
// redundantly alongside the scheduler's checkout and terminal paths: the
// update is idempotent and owner-scoped.
//
// Owner-scoped by run ID and run.AgentProfileID: a run that never
// held the checkout (the loser of a checkout-contention race escalating via
// escalateFailure, or a run for an agent that turned out to be
// inactive/idle and never reached the checkout attempt in processRun) must
// not clear a different, currently-active agent's lock out from under it —
// that inverted the invariant this whole release path exists to protect.
func (s *Service) releaseTaskCheckoutForRun(ctx context.Context, run *runsmodels.Run) {
	if run == nil {
		return
	}
	taskID := taskIDFromRunPayload(run.Payload)
	if taskID == "" {
		return
	}
	if err := s.repo.ReleaseTaskCheckoutForRun(ctx, taskID, run.AgentProfileID, run.ID); err != nil {
		s.logger.Error("failed to release task checkout on terminal transition",
			zap.String("run_id", run.ID),
			zap.String("task_id", taskID),
			zap.Error(err))
	}
}

// stampRunFinished closes out a launched run for its agent: it records the
// cooldown timestamp and returns the agent from "working" to "idle". It is
// shared by the AgentCompleted/AgentStopped event subscribers so their
// completion paths cannot drift apart — which is exactly why the status
// reset belongs here rather than duplicated at each call site. AgentStopped
// routes to handleAgentCompleted (see event_subscribers.go), so this one
// seam covers both normal completion and cancellation; the failure path
// clears the status in HandleAgentFailure instead.
//
// run.AgentProfileID is the launching agent's own identity (processRun
// resolves the agent from the run), so no extra agent load is needed here.
func (s *Service) stampRunFinished(ctx context.Context, run *runsmodels.Run) {
	if run == nil || run.AgentProfileID == "" {
		return
	}
	if err := s.repo.UpdateRuntimeLastRunFinished(ctx, run.AgentProfileID, time.Now().UTC()); err != nil {
		s.logger.Error("failed to stamp agent runtime last_run_finished_at",
			zap.String("run_id", run.ID),
			zap.String("agent_id", run.AgentProfileID),
			zap.Error(err))
	}
	s.clearAgentWorking(ctx, run.AgentProfileID, run.ID)
}

// publishRunProcessed emits an OfficeRunProcessed bus event with the
// per-run context the WS gateway needs to fan the update out. Delegates to
// publishRunProcessedForWorkspace with no workspace_id: every existing
// caller (transitionRunTerminal, retry.go, scheduler_staleness.go) reaches
// this on a task-bound run, and the WS gateway's workspaceForEvent already
// resolves those via the task_id this payload carries.
// Best-effort: skips silently when no bus is configured.
func (s *Service) publishRunProcessed(
	ctx context.Context, id, status string, run *runsmodels.Run,
) {
	s.publishRunProcessedForWorkspace(ctx, id, status, run, "")
}

// publishRunProcessedForWorkspace is publishRunProcessed plus an explicit
// workspace_id. A taskless run (WO-35) has no task_id for the WS gateway's
// workspaceForEvent to resolve a workspace from, so failTasklessRun and
// failUnlaunchableRun (scheduler_integration.go) must pass the launching
// agent's workspace directly or the event is dropped rather than fanned out
// (see office_notifications.go's workspaceForEvent / BroadcastToWorkspaceOrDrop).
// Best-effort: skips silently when no bus is configured.
func (s *Service) publishRunProcessedForWorkspace(
	ctx context.Context, id, status string, run *runsmodels.Run, workspaceID string,
) {
	if s.eb == nil {
		return
	}
	data := map[string]interface{}{
		"run_id": id,
		"status": status,
	}
	if workspaceID != "" {
		data["workspace_id"] = workspaceID
	}
	if run != nil {
		taskID, commentID := commentkeys.IdentityFromPayload(run.Payload)
		data["agent_profile_id"] = run.AgentProfileID
		data["reason"] = run.Reason
		data["task_id"] = taskID
		data["comment_id"] = commentID
		if run.ErrorMessage != "" {
			data[runEventFieldErrorMessage] = run.ErrorMessage
		}
	}
	event := bus.NewEvent(events.OfficeRunProcessed, "office-service", data)
	if err := s.eb.Publish(ctx, events.OfficeRunProcessed, event); err != nil {
		s.logger.Debug("publish run processed event failed",
			zap.String("run_id", id),
			zap.Error(err))
	}
}

// ProcessRunGuard checks if the agent is still eligible to be woken.
// Returns true if the run should proceed, false if it should be skipped.
func (s *Service) ProcessRunGuard(ctx context.Context, run *runsmodels.Run) (bool, error) {
	agent, err := s.GetAgentFromConfig(ctx, run.AgentProfileID)
	if err != nil {
		return false, err
	}
	switch agent.Status {
	case models.AgentStatusPaused, models.AgentStatusStopped, models.AgentStatusPendingApproval:
		s.logger.Info("run skipped (agent not active)",
			zap.String("run_id", run.ID),
			zap.String("agent_status", string(agent.Status)))
		return false, nil
	}
	return true, nil
}
