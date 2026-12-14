package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	runsmodels "github.com/kdlbs/kandev/apps/backend/internal/runs/models"

	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/routingerr"
	"github.com/kdlbs/kandev/apps/backend/internal/office/models"
	sqliterepo "github.com/kdlbs/kandev/apps/backend/internal/office/repository/sqlite"
	"github.com/kdlbs/kandev/apps/backend/internal/office/routing"
	"github.com/kdlbs/kandev/apps/backend/internal/office/service"
)

// TaskStarterWithSession optionally returns the id of the agent session
// a routed launch created, mirroring service.TaskStarterWithSession for
// the legacy launch path (AC-OFFICE-LOOP-LIVENESS-002.7). A starter that
// does not implement this falls back to StartTaskWithRoute, and the
// run's session id stays empty.
type TaskStarterWithSession interface {
	StartTaskWithRouteReturningSession(
		ctx context.Context,
		taskID, agentProfileID string,
		launch LaunchContext,
		route RouteOverride,
	) (sessionID string, err error)
}

// RouteAttemptOutcomeLaunched is the in-flight outcome string the
// dispatcher writes when an attempt is appended. It is overwritten with
// failed_provider_unavailable / failed_other on classifier verdict.
const (
	RouteAttemptOutcomeLaunched              = "launched"
	RouteAttemptOutcomeFailedProviderUnavail = "failed_provider_unavailable"
	RouteAttemptOutcomeFailedOther           = "failed_other"
	RouteAttemptOutcomeSkippedDegraded       = "skipped_degraded"
	RouteAttemptOutcomeSkippedUserAction     = "skipped_user_action"
	RouteAttemptOutcomeSkippedMissingMapping = "skipped_missing_mapping"
	RouteAttemptOutcomeMaxAttempts           = "skipped_max_attempts"
	RouteAttemptOutcomeDeferredCapacity      = models.RouteAttemptOutcomeDeferredCapacity
	RouteAttemptOutcomeDeferredCircuit       = models.RouteAttemptOutcomeDeferredCircuit
)

// MaxAttemptsPerRun caps provider attempts, excluding circuit deferrals. A single run
// can accumulate. A pathological cycle (provider flapping, post-start
// fallback racing with re-park) could otherwise append rows forever.
// Once the cap is reached the dispatcher parks the run as
// blocked_provider_action_required so a human notices.
const MaxAttemptsPerRun = 20

const providerFallbackPromptMarker = "[Kandev provider fallback]"

// DispatchWithRouting attempts the configured providers in order. Three
// outcomes are possible:
//   - launched=true, parked=false → run is in flight; caller skips legacy.
//   - launched=false, parked=false, err=nil → routing disabled / not
//     wired. Caller falls through to the legacy concrete-profile path.
//   - launched=false, parked=true, err=nil → run parked under
//     routing_blocked_status. Caller treats as handled.
//   - launched=false, err!=nil → infrastructure failure; caller invokes
//     existing HandleRunFailure.
//
// launch carries the Office-built prompt/env/profile/workflow context so
// routed launches behave identically to the legacy concrete-profile path
// for everything except the provider/model/mode selection.
func (ss *SchedulerService) DispatchWithRouting(
	ctx context.Context, run *runsmodels.Run, agent *models.AgentInstance,
	launch LaunchContext,
) (bool, bool, error) {
	if ss.resolver == nil || (ss.taskStarter == nil && ss.runSessionLauncher == nil) {
		return false, false, nil
	}
	if agent == nil || run == nil {
		return false, false, fmt.Errorf("dispatch: nil run or agent")
	}
	if extractRunTaskID(run.Payload) != "" && ss.taskStarter == nil {
		return false, false, nil
	}
	prior, err := ss.repo.ListRouteAttempts(ctx, run.ID)
	if err != nil {
		return false, false, fmt.Errorf("dispatch: list prior: %w", err)
	}
	attemptCount := 0
	for _, attempt := range prior {
		if attempt.Outcome != RouteAttemptOutcomeDeferredCircuit {
			attemptCount++
		}
	}
	if attemptCount >= MaxAttemptsPerRun {
		if perr := ss.parkRunMaxAttempts(ctx, run, agent.WorkspaceID); perr != nil {
			return false, false, perr
		}
		return false, true, nil
	}
	excl, err := ss.resolveAuthorExclusion(ctx, run, agent)
	if err != nil {
		return false, false, fmt.Errorf("dispatch: author exclusion: %w", err)
	}
	opts := routing.ResolveOptions{
		ExcludeProviders: excludedFromAttempts(prior, run.RouteCycleBaselineSeq),
		Reason:           run.Reason,
	}
	if excl.Applies {
		opts.AuthorProvider = excl.AuthorProvider
	}
	res, err := ss.resolver.Resolve(ctx, agent.WorkspaceID, *agent, opts)
	if err != nil {
		return false, false, fmt.Errorf("dispatch: resolve: %w", err)
	}
	if excl.Applies {
		ss.recordAuthorExclusion(ctx, run.ID, excl, res.Enabled)
	}
	if !res.Enabled && len(res.Candidates) == 0 {
		if res.BlockReason.Status == routing.StatusWaitingForCapacity {
			_, _, perr := ss.parkRunBlocked(ctx, run, agent.WorkspaceID, res)
			return false, true, perr
		}
		return false, false, nil
	}
	if err := ss.persistRoutingDecision(ctx, run, res); err != nil {
		return false, false, err
	}
	if len(res.Candidates) == 0 {
		_, _, perr := ss.parkRunBlocked(ctx, run, agent.WorkspaceID, res)
		return false, true, perr
	}
	launched, _, terr := ss.tryCandidates(ctx, run, agent, res, launch, prior)
	if terr != nil {
		return false, false, terr
	}
	if launched {
		return true, false, nil
	}
	return false, true, nil
}

// excludedFromAttempts returns the providers that have already failed
// for this run within the current retry cycle. Attempts with seq at or
// below baseline belong to an earlier cycle (a previous park-and-lift
// pass) and are intentionally NOT counted — when the scheduler lifts a
// parked run it bumps the baseline so the run can re-try every provider
// in its order. The dispatcher already loaded the attempts slice once
// (for the MaxAttemptsPerRun cap), so we walk that in-memory slice
// instead of re-querying.
func excludedFromAttempts(prior []models.RouteAttempt, baseline int) []routing.ProviderID {
	excluded := make([]routing.ProviderID, 0, len(prior))
	for _, a := range prior {
		if a.Seq <= baseline {
			continue
		}
		if a.Outcome == RouteAttemptOutcomeFailedProviderUnavail ||
			a.Outcome == RouteAttemptOutcomeFailedOther {
			excluded = append(excluded, routing.ProviderID(a.ProviderID))
		}
	}
	return excluded
}

// parkRunMaxAttempts records a terminal `skipped_max_attempts` row and
// parks the run under blocked_provider_action_required. No earliest-retry
// is set: the cap exists to force human attention, not to schedule yet
// another retry. Operators clear the parked status manually (Retry now
// in the UI) once the underlying cause is fixed.
func (ss *SchedulerService) parkRunMaxAttempts(
	ctx context.Context, run *runsmodels.Run, workspaceID string,
) error {
	seq, err := ss.repo.IncrementRouteAttemptSeq(ctx, run.ID)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	attempt := models.RouteAttempt{
		RunID:      run.ID,
		Seq:        seq,
		Outcome:    RouteAttemptOutcomeMaxAttempts,
		ErrorCode:  "max_attempts_exceeded",
		StartedAt:  now,
		FinishedAt: &now,
	}
	if err := ss.repo.AppendRouteAttempt(ctx, &attempt); err != nil {
		return err
	}
	ss.publishRouteAttemptAppended(ctx, run.ID, attempt)
	if err := ss.repo.ParkRunForProviderCapacity(ctx,
		run.ID, routing.StatusBlockedActionRequired, time.Time{}); err != nil {
		return err
	}
	ss.logger.Warn("run parked after route attempts cap",
		zap.String("run_id", run.ID),
		zap.Int("cap", MaxAttemptsPerRun))
	ss.recordRouteParked(workspaceID, run.ID, routing.StatusBlockedActionRequired)
	return nil
}

// persistRoutingDecision snapshots the resolver's effective order + tier
// onto the run row on first dispatch. Subsequent post-start fallbacks
// keep the original snapshot (idempotent overwrite is safe).
func (ss *SchedulerService) persistRoutingDecision(
	ctx context.Context, run *runsmodels.Run, res *routing.Resolution,
) error {
	if run.LogicalProviderOrder != nil && *run.LogicalProviderOrder != "" {
		return nil
	}
	orderJSON, err := json.Marshal(res.ProviderOrder)
	if err != nil {
		return fmt.Errorf("dispatch: encode order: %w", err)
	}
	if err := ss.repo.SetRunRoutingDecision(ctx,
		run.ID, string(orderJSON), string(res.RequestedTier)); err != nil {
		return err
	}
	orderStr := string(orderJSON)
	tierStr := string(res.RequestedTier)
	run.LogicalProviderOrder = &orderStr
	run.RequestedTier = &tierStr
	return nil
}

// parkRunBlocked records skip attempts and parks the run with the
// resolver's block reason. Called when len(Candidates)==0.
func (ss *SchedulerService) parkRunBlocked(
	ctx context.Context, run *runsmodels.Run, workspaceID string, res *routing.Resolution,
) (bool, *routing.BlockReason, error) {
	br := res.BlockReason
	if err := ss.recordSkippedAttempts(ctx, run, res, res.SkippedDegraded); err != nil {
		return false, nil, err
	}
	if err := ss.repo.ParkRunForProviderCapacity(ctx,
		run.ID, br.Status, br.EarliestRetry); err != nil {
		return false, nil, err
	}
	ss.logger.Info("run parked for provider capacity",
		zap.String("run_id", run.ID),
		zap.String("status", br.Status),
		zap.Time("earliest_retry_at", br.EarliestRetry))
	ss.recordRouteParked(workspaceID, run.ID, br.Status)
	return false, &br, nil
}

// recordSkippedAttempts appends one route attempt per skipped provider.
func (ss *SchedulerService) recordSkippedAttempts(
	ctx context.Context, run *runsmodels.Run, res *routing.Resolution, skipped []routing.SkippedCandidate,
) error {
	for _, sk := range skipped {
		seq, err := ss.repo.IncrementRouteAttemptSeq(ctx, run.ID)
		if err != nil {
			return err
		}
		attempt := models.RouteAttempt{
			RunID:      run.ID,
			Seq:        seq,
			ProviderID: string(sk.ProviderID),
			Tier:       string(res.RequestedTier),
			TierSource: res.TierSource,
			Outcome:    skipOutcome(sk.Reason),
			ErrorCode:  sk.ErrorCode,
			RawExcerpt: sk.RawExcerpt,
			StartedAt:  time.Now().UTC(),
		}
		if err := ss.repo.AppendRouteAttempt(ctx, &attempt); err != nil {
			return err
		}
		ss.publishRouteAttemptAppended(ctx, run.ID, attempt)
	}
	return nil
}

// authorSkips returns the resolver's skip entries for the author's provider.
func authorSkips(res *routing.Resolution) []routing.SkippedCandidate {
	var out []routing.SkippedCandidate
	for _, sk := range res.SkippedDegraded {
		if sk.Reason == routing.SkipReasonAuthorProvider {
			out = append(out, sk)
		}
	}
	return out
}

func skipOutcome(reason string) models.RouteAttemptOutcome {
	switch reason {
	case routing.SkipReasonDegraded:
		return RouteAttemptOutcomeSkippedDegraded
	case routing.SkipReasonUserAction:
		return RouteAttemptOutcomeSkippedUserAction
	case routing.SkipReasonMissingModelMapping:
		return RouteAttemptOutcomeSkippedMissingMapping
	case routing.SkipReasonAuthorProvider:
		return RouteAttemptOutcomeSkippedAuthorProvider
	}
	return RouteAttemptOutcomeSkippedDegraded
}

// tryCandidates walks the resolved candidates in order, launching the
// first that does not classify as a fallback-allowed failure. When all
// candidates exhaust with fallback-allowed errors, the run is parked
// using the same block-reason aggregation as parkRunBlocked.
func (ss *SchedulerService) tryCandidates(
	ctx context.Context, run *runsmodels.Run,
	agent *models.AgentInstance, res *routing.Resolution,
	launch LaunchContext, prior []models.RouteAttempt,
) (bool, *routing.BlockReason, error) {
	var prev *routing.Candidate
	for i := range res.Candidates {
		candidate := res.Candidates[i]
		candidateLaunch := continuationLaunchContext(
			launch, prior, run.RouteCycleBaselineSeq, candidate,
		)
		seq, err := ss.recordAttemptStart(ctx, run, candidate, res.RequestedTier, res.TierSource)
		if err != nil {
			return false, nil, err
		}
		sessionID, launchErr := ss.launchCandidate(ctx, run, agent, candidate, candidateLaunch)
		var circuitWait interface{ CircuitSuspendedUntil() time.Time }
		if errors.As(launchErr, &circuitWait) {
			now := time.Now().UTC()
			attempt := models.RouteAttempt{RunID: run.ID, Seq: seq, Outcome: RouteAttemptOutcomeDeferredCircuit, FinishedAt: &now}
			if err := ss.repo.UpdateRouteAttemptOutcome(ctx, &attempt); err != nil {
				return false, nil, err
			}
			return false, nil, launchErr
		}
		if errors.Is(launchErr, service.ErrLaunchDeferredByCapacity) {
			return ss.handleLaunchDeferred(ctx, run, agent.WorkspaceID, seq)
		}
		if launchErr == nil {
			if prev != nil {
				// We walked past at least one prior candidate — that's
				// a fallback hop. Recorded once per hop, regardless of
				// whether the prior failure was fatal-skipped or
				// fallback-allowed (both led us here).
				ss.recordRouteFallback(agent.WorkspaceID,
					string(prev.ProviderID), string(candidate.ProviderID),
					"")
			}
			ss.recordRouteAttempt(agent.WorkspaceID,
				string(candidate.ProviderID), metricOutcomeSuccess, "")
			return ss.handleLaunchSuccess(ctx, run, agent, candidate, sessionID)
		}
		// Emit the failure-side route_attempt before classifying. The
		// outcome label is refined by handleLaunchFailure.
		classified := classifyLaunchError(string(candidate.ProviderID), launchErr)
		outcome := metricOutcomeFallbackErr
		if !classified.FallbackAllowed {
			outcome = metricOutcomeFatalErr
		}
		ss.recordRouteAttempt(agent.WorkspaceID,
			string(candidate.ProviderID), outcome, string(classified.Code))
		if officeShortRetryAllowed(classified) {
			retryCount, countErr := ss.shortRouteRetryCount(ctx, run, candidate)
			if countErr != nil {
				return false, nil, countErr
			}
			if retryCount < officeShortRetryMaxAttempts {
				if applyErr := ss.applyShortRouteRetry(ctx, run, agent, candidate, classified, retryCount+1); applyErr != nil {
					return false, nil, applyErr
				}
				return false, nil, nil
			}
		}
		fatal, err := ss.handleLaunchFailure(ctx, run, agent, candidate, seq, launchErr)
		if err != nil {
			return false, nil, err
		}
		if fatal {
			return false, nil, launchErr
		}
		prior = append(prior, models.RouteAttempt{
			RunID:              run.ID,
			Seq:                seq,
			ExecutionProfileID: candidate.ExecutionProfileID,
			ProviderID:         string(candidate.ProviderID),
			Model:              candidate.Model,
			Tier:               string(res.RequestedTier),
			Outcome:            RouteAttemptOutcomeFailedProviderUnavail,
		})
		// Remember this candidate so the next loop iteration can record
		// the fallback hop on success.
		c := candidate
		prev = &c
	}
	// Every launched candidate failed and the run parks, so its history must
	// still show that the author's provider was skipped rather than tried.
	if err := ss.recordSkippedAttempts(ctx, run, res, authorSkips(res)); err != nil {
		return false, nil, err
	}
	return ss.exhaustedCandidates(ctx, run, agent, res.RequestedTier)
}

func continuationLaunchContext(
	launch LaunchContext, prior []models.RouteAttempt, baseline int,
	candidate routing.Candidate,
) LaunchContext {
	previous, ok := latestFailedExecutionProfile(prior, baseline)
	if !ok || previous.ExecutionProfileID == "" ||
		previous.ExecutionProfileID == candidate.ExecutionProfileID ||
		strings.Contains(launch.Prompt, providerFallbackPromptMarker) {
		return launch
	}
	launch.Prompt += fmt.Sprintf("\n\n%s\n"+
		"This is a fresh provider-native session replacing execution profile %q (%s). "+
		"Its provider chat and resume token are not available here. Before continuing, "+
		"inspect the durable task description, comments/messages, task status, current "+
		"run state, and the current worktree with git status, git diff, and recent git log. "+
		"Continue the same task from that durable state; do not redo completed work unless "+
		"the repository evidence requires it.",
		providerFallbackPromptMarker, previous.ExecutionProfileID, previous.ProviderID)
	return launch
}

func latestFailedExecutionProfile(
	prior []models.RouteAttempt, baseline int,
) (models.RouteAttempt, bool) {
	for i := len(prior) - 1; i >= 0; i-- {
		if prior[i].Seq <= baseline {
			break
		}
		if prior[i].Outcome == RouteAttemptOutcomeFailedProviderUnavail {
			return prior[i], true
		}
	}
	return models.RouteAttempt{}, false
}

// recordAttemptStart increments the attempt sequence and appends the
// in-flight attempt row with outcome=launched. tierSource is the
// resolution's precedence level (routing.Resolution.TierSource) —
// threaded in from the caller, which has the *routing.Resolution in
// scope, rather than re-derived here (AC-20d names effectiveTier as
// the sole producer).
func (ss *SchedulerService) recordAttemptStart(
	ctx context.Context, run *runsmodels.Run,
	candidate routing.Candidate, tier routing.Tier, tierSource string,
) (int, error) {
	seq, err := ss.repo.IncrementRouteAttemptSeq(ctx, run.ID)
	if err != nil {
		return 0, err
	}
	run.CurrentRouteAttemptSeq = seq
	attempt := models.RouteAttempt{
		RunID:              run.ID,
		Seq:                seq,
		ExecutionProfileID: candidate.ExecutionProfileID,
		ProviderID:         string(candidate.ProviderID),
		Model:              candidate.Model,
		Tier:               string(tier),
		TierSource:         tierSource,
		Outcome:            RouteAttemptOutcomeLaunched,
		StartedAt:          time.Now().UTC(),
	}
	if err := ss.repo.AppendRouteAttempt(ctx, &attempt); err != nil {
		return 0, err
	}
	ss.publishRouteAttemptAppended(ctx, run.ID, attempt)
	return seq, nil
}

// launchCandidate invokes the task starter with the candidate's route
// override. Returns ErrRoutingNotSupported as-is so the caller can
// treat it as a configuration error rather than a provider failure.
//
// Honors KANDEV_PROVIDER_FAILURES (routingerr.InjectedCode) pre-launch
// so deterministic E2E specs can fail a specific provider without
// requiring the agent binary itself to fail. The injected error is
// returned as a *routingerr.Error wrapped via errors.As so
// classifyLaunchError picks it up unchanged.
//
// launch supplies the Office-built prompt/env/workflow-step/attachments
// so routed launches behave identically to the legacy launch path for
// everything except provider/model selection. Without this, the routed
// path would fall back to task.Description and lose role framing.
func (ss *SchedulerService) launchCandidate(
	ctx context.Context, run *runsmodels.Run, agent *models.AgentInstance,
	candidate routing.Candidate, launch LaunchContext,
) (string, error) {
	taskID := extractRunTaskID(run.Payload)
	agentID := agent.ID
	if taskID == "" {
		if ss.runSessionLauncher == nil {
			return "", fmt.Errorf("dispatch: taskless run-session launcher is not configured")
		}
		route := &RouteOverride{
			ExecutionProfileID: candidate.ExecutionProfileID,
			ProviderID:         string(candidate.ProviderID),
			Model:              candidate.Model,
			Tier:               string(candidate.Tier),
			Mode:               candidate.Mode,
			Flags:              candidate.Flags,
			Env:                candidate.Env,
		}
		result, err := ss.runSessionLauncher.StartRunSession(ctx, run, agent, launch, route)
		if err != nil {
			return "", err
		}
		return result.SessionID, nil
	}
	if _, ok := routingerr.InjectedCode(string(candidate.ProviderID)); ok {
		// Synthesize a launch failure via Classify so injection is
		// honoured for deterministic E2E specs. Classify short-circuits
		// to the injected code at the head of its decision chain.
		return "", routingerr.Classify(routingerr.Input{
			Phase:      routingerr.PhaseProcessStart,
			ProviderID: string(candidate.ProviderID),
		})
	}
	route := RouteOverride{
		ExecutionProfileID: candidate.ExecutionProfileID,
		ProviderID:         string(candidate.ProviderID),
		Model:              candidate.Model,
		Tier:               string(candidate.Tier),
		Mode:               candidate.Mode,
		Flags:              candidate.Flags,
		Env:                candidate.Env,
	}
	if starter, ok := ss.taskStarter.(TaskStarterWithSession); ok {
		return starter.StartTaskWithRouteReturningSession(ctx, taskID, agentID, launch, route)
	}
	return "", ss.taskStarter.StartTaskWithRoute(ctx, taskID, agentID, launch, route)
}

// handleLaunchSuccess persists the launched session id, counts the
// launch, records the resolved provider/model on the run row, and
// flips every health scope this candidate touched back to healthy.
// Always returns (launched=true, nil, nil): by the time this is called
// launchCandidate has already started a real agent session, so nothing
// downstream may report the launch as failed or leave it uncounted
// (AC-002.7, AC-003.9). The session id and the launch counter are
// persisted first and unconditionally — they are the correlation this
// capability exists to preserve — before the best-effort
// resolved-route snapshot, whose own failure (Review round 3, R3-2)
// must not undo them or cause a caller to retry-launch an agent that
// is already running.
func (ss *SchedulerService) handleLaunchSuccess(
	ctx context.Context, run *runsmodels.Run,
	agent *models.AgentInstance, candidate routing.Candidate, sessionID string,
) (bool, *routing.BlockReason, error) {
	service.IncLoopLaunch(agent.WorkspaceID)
	if sessionID == "" || run.SessionID != sessionID {
		ss.persistLaunchedSession(ctx, run.ID, agent.WorkspaceID, sessionID)
	}
	if err := ss.repo.SetRunResolvedRoute(ctx,
		run.ID, candidate.ExecutionProfileID, string(candidate.ProviderID), candidate.Model); err != nil {
		ss.logger.Warn("persist resolved route failed",
			zap.String("run_id", run.ID), zap.String("provider_id", string(candidate.ProviderID)), zap.Error(err))
	}
	ss.markHealthScopes(ctx, agent.WorkspaceID, candidate)
	return true, nil, nil
}

// handleLaunchDeferred is tryCandidates' disposition when the task starter
// reports ErrLaunchDeferredByCapacity: the orchestrator's own session
// ceiling already persisted a replay record for this exact launch and owns
// retrying it, so this attempt must not be counted as launched (no session
// was created) and this run must not be retried by the scheduler's own
// routing/park wake-up loop — a second automatic attempt here would race
// the ceiling's own replay into a double launch. Parking under
// blocked_provider_action_required (the same status parkRunMaxAttempts
// uses) keeps LiftParkedRuns from ever picking the run back up on its own.
// The orchestrator's ceiling replay owns reconciliation: it settles the
// exact run when the launch is admitted, and ready or terminal events recover
// failed settlement writes. A terminal drop fails the parked run.
func (ss *SchedulerService) handleLaunchDeferred(
	ctx context.Context, run *runsmodels.Run, workspaceID string, seq int,
) (bool, *routing.BlockReason, error) {
	now := time.Now().UTC()
	attempt := models.RouteAttempt{
		RunID:      run.ID,
		Seq:        seq,
		Outcome:    RouteAttemptOutcomeDeferredCapacity,
		FinishedAt: &now,
	}
	if err := ss.repo.UpdateRouteAttemptOutcome(ctx, &attempt); err != nil {
		return false, nil, err
	}
	ss.svc.AppendRunEvent(ctx, run.ID, "adapter.invoke", "info", map[string]interface{}{
		"phase":  "deferred",
		"reason": "session_ceiling",
	})
	hydrated := ss.hydrateAttempt(ctx, run.ID, seq, attempt)
	ss.publishRouteAttemptAppended(ctx, run.ID, hydrated)
	if err := ss.repo.ParkRunForProviderCapacity(ctx,
		run.ID, routing.StatusBlockedActionRequired, time.Time{}); err != nil {
		return false, nil, err
	}
	ss.logger.Info("run parked: launch deferred by session ceiling",
		zap.String("run_id", run.ID))
	ss.recordRouteParked(workspaceID, run.ID, routing.StatusBlockedActionRequired)
	return false, &routing.BlockReason{Status: routing.StatusBlockedActionRequired}, nil
}

// persistLaunchedSession stores the session id a successful launch
// produced (AC-OFFICE-LOOP-LIVENESS-002.7). An empty id is counted as a
// without-session launch (AC-002.8) rather than attempted as a write.
// A write failure does not fail the launch — the agent is already
// running — and is counted separately from the without-session case
// (AC-002.11) so the two causes of an identical "processed, no
// session" row stay distinguishable in the counters. A non-empty id
// whose write affects zero rows (e.g. the run row vanished between
// claim and this write) is the same AC-002.11 case as a hard write
// error — a real session id that failed to persist — not the AC-002.8
// case, so it counts under the same persist-failed counter.
func (ss *SchedulerService) persistLaunchedSession(
	ctx context.Context, runID, workspaceID, sessionID string,
) {
	if sessionID == "" {
		service.IncLoopLaunchWithoutSession(workspaceID)
		return
	}
	wrote, err := ss.repo.SetRunSessionID(ctx, runID, sessionID)
	if err != nil {
		ss.logger.Warn("persist launched session id failed",
			zap.String("run_id", runID), zap.String("session_id", sessionID), zap.Error(err))
		service.IncLoopSessionPersistFailed(workspaceID)
		return
	}
	if !wrote {
		ss.logger.Warn("persist launched session id matched no row",
			zap.String("run_id", runID), zap.String("session_id", sessionID))
		service.IncLoopSessionPersistFailed(workspaceID)
	}
}

// markHealthScopes marks the provider, tier, and model scopes healthy
// for the launched candidate. Best-effort: errors are logged but do
// not fail the launch.
func (ss *SchedulerService) markHealthScopes(
	ctx context.Context, workspaceID string, candidate routing.Candidate,
) {
	scopes := []struct{ scope, value string }{
		{sqliterepo.HealthScopeProvider, ""},
		{sqliterepo.HealthScopeTier, string(candidate.Tier)},
		{sqliterepo.HealthScopeModel, candidate.Model},
	}
	for _, s := range scopes {
		if err := ss.repo.MarkProviderHealthy(ctx,
			workspaceID, string(candidate.ProviderID), s.scope, s.value); err != nil {
			ss.logger.Warn("mark healthy failed",
				zap.String("provider", string(candidate.ProviderID)),
				zap.String("scope", s.scope),
				zap.Error(err))
			continue
		}
		ss.publishProviderHealthy(ctx, workspaceID,
			string(candidate.ProviderID), s.scope, s.value)
	}
	// Emit once per workspace+provider when the provider scope flips
	// back to healthy, not once per scope, so a metrics consumer can
	// observe the high-level recover event.
	recordProviderRecovered(ss.logger, workspaceID, string(candidate.ProviderID))
}

// handleLaunchFailure classifies the launch error and either records
// the candidate as failed-with-fallback (continue loop) or as
// failed-other (fatal, escalate to caller). Returns (fatal, err).
func (ss *SchedulerService) handleLaunchFailure(
	ctx context.Context, run *runsmodels.Run,
	agent *models.AgentInstance, candidate routing.Candidate,
	seq int, launchErr error,
) (bool, error) {
	classified := classifyLaunchError(string(candidate.ProviderID), launchErr)
	now := time.Now().UTC()
	if !classified.FallbackAllowed {
		return true, ss.finishAttempt(ctx, run.ID, seq,
			RouteAttemptOutcomeFailedOther, classified, now)
	}
	if err := ss.degradeProviderForCandidate(ctx, agent.WorkspaceID,
		candidate, classified, now); err != nil {
		return false, err
	}
	return false, ss.finishAttempt(ctx, run.ID, seq,
		RouteAttemptOutcomeFailedProviderUnavail, classified, now)
}

// classifyLaunchError runs routingerr.Classify on a launch error using
// the process-start phase. Adapter-classified errors (when threaded
// through) are honoured via errors.As lookup.
func classifyLaunchError(providerID string, launchErr error) *routingerr.Error {
	if errors.Is(launchErr, service.ErrRunSessionSettlementUnconfirmed) {
		return &routingerr.Error{
			Code: routingerr.CodeAgentRuntime, Class: routingerr.ClassUnclassified,
			Confidence: routingerr.ConfHigh, Phase: routingerr.PhaseShutdown,
			FallbackAllowed: false, ClassifierRule: "run_session_settlement_unconfirmed",
		}
	}
	var pre *routingerr.Error
	if errors.As(launchErr, &pre) {
		return pre
	}
	return routingerr.Classify(routingerr.Input{
		Phase:      routingerr.PhaseProcessStart,
		ProviderID: providerID,
		Stderr:     launchErr.Error(),
	})
}

// degradeProviderForCandidate writes a degraded health row for the
// scope (provider/tier/model) that matches the classifier code.
func (ss *SchedulerService) degradeProviderForCandidate(
	ctx context.Context, workspaceID string,
	candidate routing.Candidate, e *routingerr.Error, now time.Time,
) error {
	scope, scopeVal := sqliterepo.ScopeFromCode(
		string(e.Code), candidate.Model, candidate.Tier)
	current, _ := ss.repo.GetProviderHealth(ctx,
		workspaceID, string(candidate.ProviderID), scope, scopeVal)
	var currentHealth models.ProviderHealth
	if current != nil {
		currentHealth = *current
	}
	retryAt, step := routing.Schedule(currentHealth, e, now)
	row := models.ProviderHealth{
		WorkspaceID: workspaceID,
		ProviderID:  string(candidate.ProviderID),
		Scope:       models.ProviderHealthScope(scope),
		ScopeValue:  scopeVal,
		State:       models.ProviderHealthState(healthStateFor(e)),
		ErrorCode:   string(e.Code),
		RetryAt:     timePtrIfNonZero(retryAt),
		BackoffStep: step,
		LastFailure: &now,
		RawExcerpt:  e.RawExcerpt,
	}
	if err := ss.repo.MarkProviderDegraded(ctx, row); err != nil {
		return err
	}
	ss.publishProviderHealthChanged(ctx, row)
	recordProviderDegraded(ss.logger,
		workspaceID, string(candidate.ProviderID), string(e.Code))
	return nil
}

func healthStateFor(e *routingerr.Error) string {
	if e.UserAction && !e.AutoRetryable {
		return sqliterepo.HealthStateUserActionRequired
	}
	return sqliterepo.HealthStateDegraded
}

func timePtrIfNonZero(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// finishAttempt updates the in-flight attempt row with the classifier
// outcome. The same path covers both fallback-allowed and fatal errors.
//
// After the DB write, the row is re-read so the WS publish carries a
// fully-hydrated attempt (provider_id / model / tier / started_at,
// which UpdateRouteAttemptOutcome does not touch). Without the
// re-read, the WS reducer on the frontend replaces the existing
// attempt entry with a partial one, clobbering the provider/model
// that was set when the launch attempt began.
func (ss *SchedulerService) finishAttempt(
	ctx context.Context, runID string, seq int,
	outcome string, e *routingerr.Error, finishedAt time.Time,
) error {
	attempt := models.RouteAttempt{
		RunID:           runID,
		Seq:             seq,
		Outcome:         models.RouteAttemptOutcome(outcome),
		ErrorCode:       string(e.Code),
		ErrorConfidence: models.ErrorConfidence(e.Confidence),
		AdapterPhase:    models.AdapterPhase(e.Phase),
		ClassifierRule:  e.ClassifierRule,
		ExitCode:        e.ExitCode,
		RawExcerpt:      e.RawExcerpt,
		ResetHint:       e.ResetHint,
		FinishedAt:      &finishedAt,
	}
	if err := ss.repo.UpdateRouteAttemptOutcome(ctx, &attempt); err != nil {
		return err
	}
	hydrated := ss.hydrateAttempt(ctx, runID, seq, attempt)
	ss.publishRouteAttemptAppended(ctx, runID, hydrated)
	return nil
}

// hydrateAttempt re-reads the (run_id, seq) row so the WS publish has
// the full attempt shape. Falls back to the partial row when the
// re-read fails — better to broadcast something than nothing.
func (ss *SchedulerService) hydrateAttempt(
	ctx context.Context, runID string, seq int, fallback models.RouteAttempt,
) models.RouteAttempt {
	rows, err := ss.repo.ListRouteAttempts(ctx, runID)
	if err != nil {
		return fallback
	}
	for _, row := range rows {
		if row.Seq == seq {
			return row
		}
	}
	return fallback
}

// exhaustedCandidates parks the run when every candidate failed with
// fallback-allowed errors. The block reason is rebuilt from the just-
// recorded health rows so the surfaced earliest-retry is current.
func (ss *SchedulerService) exhaustedCandidates(
	ctx context.Context, run *runsmodels.Run,
	agent *models.AgentInstance, tier routing.Tier,
) (bool, *routing.BlockReason, error) {
	rows, err := ss.repo.ListProviderHealth(ctx, agent.WorkspaceID)
	if err != nil {
		return false, nil, err
	}
	br := blockReasonFromHealth(rows, tier)
	if err := ss.repo.ParkRunForProviderCapacity(ctx,
		run.ID, br.Status, br.EarliestRetry); err != nil {
		return false, nil, err
	}
	ss.logger.Info("run parked after candidate exhaustion",
		zap.String("run_id", run.ID),
		zap.String("status", br.Status))
	ss.recordRouteParked(agent.WorkspaceID, run.ID, br.Status)
	return false, &br, nil
}

// blockReasonFromHealth aggregates a workspace's non-healthy rows into
// the same shape the resolver returns. Any auto-retryable code marks
// the run as waiting_for_provider_capacity; otherwise blocked.
func blockReasonFromHealth(
	rows []models.ProviderHealth, _ routing.Tier,
) routing.BlockReason {
	br := routing.BlockReason{Status: routing.StatusBlockedActionRequired}
	for _, row := range rows {
		if !routing.IsAutoRetryableCode(row.ErrorCode) {
			continue
		}
		br.Status = routing.StatusWaitingForCapacity
		if row.RetryAt != nil && !row.RetryAt.IsZero() {
			if br.EarliestRetry.IsZero() || row.RetryAt.Before(br.EarliestRetry) {
				br.EarliestRetry = *row.RetryAt
			}
		}
	}
	return br
}

// extractRunTaskID parses task_id from the run payload JSON. Returns
// "" when the payload is empty or missing the field.
func extractRunTaskID(payload string) string {
	if payload == "" {
		return ""
	}
	var p struct {
		TaskID string `json:"task_id"`
	}
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return ""
	}
	return p.TaskID
}
