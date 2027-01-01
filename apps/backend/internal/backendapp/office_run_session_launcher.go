package backendapp

import (
	"context"
	"errors"
	"fmt"
	"time"

	runsmodels "github.com/kandev/kandev/internal/runs/models"

	"github.com/google/uuid"
	"go.uber.org/zap"

	runtimeapi "github.com/kandev/kandev/internal/agent/runtime"
	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/office/models"
	officesqlite "github.com/kandev/kandev/internal/office/repository/sqlite"
	officeservice "github.com/kandev/kandev/internal/office/service"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type tasklessRouteResolver interface {
	MarkRouteActive(context.Context, string, int64) error
	NativeRouteOwnersEnabled() bool
	ResolveScheduledExecution(context.Context, string, string) (runtimeapi.ProfileExecution, error)
	ResolveExecutionAfterFailureForRoute(
		context.Context, string, string, string, *routingerr.Error,
	) (runtimeapi.ProfileExecution, error)
}

// officeRunSessionLauncher is the backend composition seam for taskless
// Office runs. It reserves the Office-owned attempt first, then delegates
// process allocation and prompt delivery to the shared runtime.
type officeRunSessionLauncher struct {
	repo     *officesqlite.Repository
	runtime  runtimeapi.Runtime
	recovery runtimeapi.RunOwnerRecovery
	resolver tasklessRouteResolver
	logger   *logger.Logger
}

var _ officeservice.RunSessionLauncher = (*officeRunSessionLauncher)(nil)
var _ officeservice.RunSessionFailureRouter = (*officeRunSessionLauncher)(nil)
var _ runtimeapi.OwnerAdmission = (*officeRunSessionLauncher)(nil)

func newOfficeRunSessionLauncher(
	repo *officesqlite.Repository, runtimeBackend runtimeapi.Backend,
	resolver *runtimeapi.ProfileExecutionResolver, log *logger.Logger,
) *officeRunSessionLauncher {
	recovery, _ := runtimeBackend.(runtimeapi.RunOwnerRecovery)
	return &officeRunSessionLauncher{
		repo:     repo,
		runtime:  runtimeapi.New(runtimeBackend),
		recovery: recovery,
		resolver: resolver,
		logger:   log.WithFields(zap.String("component", "office-run-session-launcher")),
	}
}

//nolint:cyclop,funlen // The launch sequence keeps reservation, identity binding, admission, cleanup, and fallback together.
func (l *officeRunSessionLauncher) StartRunSession(
	ctx context.Context,
	run *runsmodels.Run,
	agent *models.AgentInstance,
	launch officeservice.LaunchContext,
) (officeservice.RunSessionLaunch, error) {
	if run == nil || agent == nil {
		return officeservice.RunSessionLaunch{}, errors.New("run-session launch requires run and agent")
	}
	if run.ID == "" || agent.ID == "" || agent.WorkspaceID == "" {
		return officeservice.RunSessionLaunch{}, errors.New("run-session launch has incomplete owner identity")
	}
	sessions, err := l.repo.ListRunSessions(ctx, run.ID)
	if err != nil {
		return officeservice.RunSessionLaunch{}, fmt.Errorf("list run sessions: %w", err)
	}
	attempt := 1
	for _, existing := range sessions {
		if existing.Attempt >= attempt {
			attempt = existing.Attempt + 1
		}
	}
	ownerSessionID := ""
	if len(sessions) > 0 {
		ownerSessionID = sessions[0].ID
	}
	var pending *runtimeapi.ProfileExecution
	triedProfiles := make(map[string]struct{})
	for {
		now := time.Now().UTC()
		session := &models.RunSession{
			ID:             uuid.NewString(),
			WorkspaceID:    agent.WorkspaceID,
			AgentProfileID: agent.ID,
			RunID:          run.ID,
			Attempt:        attempt,
			State:          models.RunSessionStatePreparing,
			CreatedAt:      now,
			Version:        1,
		}
		reserved, err := l.repo.ReserveRunSession(ctx, session)
		if err != nil {
			return officeservice.RunSessionLaunch{}, err
		}
		if !reserved {
			return officeservice.RunSessionLaunch{}, fmt.Errorf("run %q attempt %d was not admitted", run.ID, attempt)
		}
		if ownerSessionID == "" {
			ownerSessionID = session.ID
		}
		executionProfileID := launch.ProfileID
		adapterOverride := ""
		modelOverride := ""
		routeID := ""
		routeProviderID := ""
		generation := int64(0)
		if agent.ExecutionAgentProfileID != "" {
			// An Office identity bound to a concrete or dynamic execution profile
			// resolves through the shared resolver. The Office ID stays the run
			// session's logical identity while the resolved concrete profile owns
			// the process.
			resolved, resolveErr := l.resolveTasklessExecution(ctx, agent, ownerSessionID, pending)
			if resolveErr != nil {
				_, _ = l.repo.FinishRunSession(context.WithoutCancel(ctx), session.ID, models.RunSessionStateFailed, resolveErr.Error())
				return officeservice.RunSessionLaunch{}, fmt.Errorf("resolve taskless execution profile: %w", resolveErr)
			}
			routeID = resolved.RouteSessionID
			routeProviderID = resolved.AgentName
			generation = resolved.Generation
			executionProfileID = resolved.ExecutionProfileID
			if resolved.Profile != nil {
				adapterOverride = resolved.Profile.AgentID
				modelOverride = resolved.Profile.Model
			}
		}
		if executionProfileID != "" {
			triedProfiles[executionProfileID] = struct{}{}
		}
		result, launchErr := l.startReservedRunSession(
			ctx, run, agent, session, launch, executionProfileID,
			adapterOverride, modelOverride,
		)
		if launchErr == nil {
			if routeID != "" && generation > 0 && l.resolver != nil {
				if markErr := l.resolver.MarkRouteActive(ctx, routeID, generation); markErr != nil {
					l.logger.Warn("failed to mark taskless Office route active",
						zap.String("run_id", run.ID), zap.String("route_id", routeID),
						zap.Int64("generation", generation), zap.Error(markErr))
				}
			}
			l.logger.Info("started taskless Office run",
				zap.String("run_id", run.ID), zap.String("run_session_id", session.ID),
				zap.String("execution_id", result.ExecutionID), zap.Int("attempt", attempt))
			return result, nil
		}
		if next, ok := l.nextTasklessLaunchCandidate(
			ctx, run, agent, routeID, routeProviderID, executionProfileID, generation, launchErr, triedProfiles,
		); ok {
			pending = &next
			attempt++
			continue
		}
		return result, launchErr
	}
}

func (l *officeRunSessionLauncher) resolveTasklessExecution(
	ctx context.Context,
	agent *models.AgentInstance,
	ownerSessionID string,
	pending *runtimeapi.ProfileExecution,
) (runtimeapi.ProfileExecution, error) {
	if pending != nil {
		return *pending, nil
	}
	return l.resolveTasklessDynamicExecution(ctx, agent, ownerSessionID)
}

func (l *officeRunSessionLauncher) nextTasklessLaunchCandidate(
	ctx context.Context,
	run *runsmodels.Run,
	agent *models.AgentInstance,
	routeID, routeProviderID, executionProfileID string,
	generation int64,
	launchErr error,
	triedProfiles map[string]struct{},
) (runtimeapi.ProfileExecution, bool) {
	if routeID == "" || generation <= 0 || l.resolver == nil ||
		errors.Is(launchErr, officeservice.ErrRunSessionSettlementUnconfirmed) {
		return runtimeapi.ProfileExecution{}, false
	}
	if routeProviderID == "" {
		routeProviderID = executionProfileID
	}
	classified := classifyTasklessLaunchError(routeProviderID, launchErr)
	if classified == nil || !classified.FallbackAllowed {
		return runtimeapi.ProfileExecution{}, false
	}
	next, err := l.resolver.ResolveExecutionAfterFailureForRoute(
		ctx, routeID, agent.ID, executionProfileID, classified,
	)
	if err != nil || next.ExecutionProfileID == "" || next.Generation <= 0 {
		return runtimeapi.ProfileExecution{}, false
	}
	if _, tried := triedProfiles[next.ExecutionProfileID]; tried {
		return runtimeapi.ProfileExecution{}, false
	}
	l.logger.Info("taskless Office launch falling back to next candidate",
		zap.String("run_id", run.ID), zap.String("route_id", routeID),
		zap.String("failed_profile_id", executionProfileID),
		zap.String("next_profile_id", next.ExecutionProfileID),
		zap.Int64("generation", next.Generation))
	return next, true
}

//nolint:cyclop,funlen // The launch sequence keeps reservation, identity binding, admission, and cleanup together.
func (l *officeRunSessionLauncher) startReservedRunSession(
	ctx context.Context,
	run *runsmodels.Run,
	agent *models.AgentInstance,
	session *models.RunSession,
	launch officeservice.LaunchContext,
	executionProfileID, adapterOverride, modelOverride string,
) (officeservice.RunSessionLaunch, error) {
	env := cloneStringMap(launch.Env)
	owner := runtimeapi.ExecutionOwner{
		Kind:           runtimeapi.ExecutionOwnerRun,
		WorkspaceID:    agent.WorkspaceID,
		RunID:          run.ID,
		RunSessionID:   session.ID,
		Attempt:        session.Attempt,
		AgentProfileID: agent.ID,
	}
	request := &runtimeapi.LaunchRequest{
		WorkspaceID:          agent.WorkspaceID,
		AgentProfileID:       agent.ID,
		ExecutionProfileID:   executionProfileID,
		StartAgent:           true,
		TaskDescription:      launch.Prompt,
		Env:                  env,
		AdditionalSkillSlugs: append([]string(nil), launch.AdditionalSkillSlugs...),
		ExecutorType:         launch.ExecutorID,
		McpMode:              "office",
		Owner:                owner,
		OwnerAdmission:       l,
		Metadata: map[string]interface{}{
			"office_run_id":         run.ID,
			"office_run_session_id": session.ID,
			"office_run_attempt":    session.Attempt,
		},
	}
	ref, err := l.runtime.Launch(ctx, runtimeapi.LaunchSpec{
		AgentProfileID: agent.ID,
		ExecutorID:     launch.ExecutorID,
		Prompt:         launch.Prompt,
		McpMode:        "office",
		Metadata:       map[string]any{"launch_request": request},
		Owner:          owner,
		OwnerAdmission: l,
	})
	if err != nil {
		_, _ = l.repo.FinishRunSession(context.WithoutCancel(ctx), session.ID, models.RunSessionStateFailed, err.Error())
		return officeservice.RunSessionLaunch{}, fmt.Errorf("start run session: %w", err)
	}
	execution, err := l.runtime.GetExecution(ctx, ref.ID)
	if err != nil {
		cause := fmt.Errorf("read started run session: %w", err)
		return officeservice.RunSessionLaunch{}, l.stopAndSettleRunSession(
			ctx, ref.ID, session.ID, "run_session_state_read_failed", models.RunSessionStateFailed, cause,
		)
	}
	adapter := agent.AgentID
	model := agent.Model
	if adapterOverride != "" {
		adapter = adapterOverride
	}
	if modelOverride != "" {
		model = modelOverride
	}
	bound, err := l.repo.BindRunSessionExecution(
		ctx, session.ID, ref.ID, executionProfileID, adapter, model, execution.ACPSessionID,
	)
	if err != nil {
		return officeservice.RunSessionLaunch{}, l.stopAndSettleRunSession(
			ctx, ref.ID, session.ID, "run_session_identity_persist_failed", models.RunSessionStateFailed, err,
		)
	}
	if !bound {
		cause := fmt.Errorf("run session %q was no longer preparing", session.ID)
		return officeservice.RunSessionLaunch{}, l.stopAndSettleRunSession(
			ctx, ref.ID, session.ID, "run_session_not_admitted", models.RunSessionStateInterrupted, cause,
		)
	}
	if err := l.AdmitExecution(ctx, owner); err != nil {
		return officeservice.RunSessionLaunch{}, l.stopAndSettleRunSession(
			ctx, ref.ID, session.ID, "run_session_start_admission_failed", models.RunSessionStateInterrupted, err,
		)
	}
	if err := l.runtime.StartExecution(ctx, ref.ID); err != nil {
		cause := fmt.Errorf("start run session: %w", err)
		return officeservice.RunSessionLaunch{}, l.stopAndSettleRunSession(
			ctx, ref.ID, session.ID, "run_session_start_failed", models.RunSessionStateFailed, cause,
		)
	}
	execution, err = l.runtime.GetExecution(ctx, ref.ID)
	if err != nil {
		cause := fmt.Errorf("read started run session: %w", err)
		return officeservice.RunSessionLaunch{}, l.stopAndSettleRunSession(
			ctx, ref.ID, session.ID, "run_session_state_read_failed", models.RunSessionStateFailed, cause,
		)
	}
	started, err := l.repo.MarkRunSessionStarted(ctx, session.ID, ref.ID, executionProfileID, adapter, model, execution.ACPSessionID)
	if err != nil {
		return officeservice.RunSessionLaunch{}, l.stopAndSettleRunSession(
			ctx, ref.ID, session.ID, "run_session_persist_failed", models.RunSessionStateFailed, err,
		)
	}
	if !started {
		cause := fmt.Errorf("run session %q was no longer preparing", session.ID)
		return officeservice.RunSessionLaunch{}, l.stopAndSettleRunSession(
			ctx, ref.ID, session.ID, "run_session_not_admitted", models.RunSessionStateInterrupted, cause,
		)
	}
	return officeservice.RunSessionLaunch{
		SessionID:          session.ID,
		ExecutionID:        ref.ID,
		ExecutionProfileID: executionProfileID,
		Adapter:            adapter,
		Model:              model,
		ACPSessionID:       execution.ACPSessionID,
	}, nil
}

func classifyTasklessLaunchError(providerID string, launchErr error) *routingerr.Error {
	var classified *routingerr.Error
	if errors.As(launchErr, &classified) {
		return classified
	}
	return routingerr.Classify(routingerr.Input{
		Phase: routingerr.PhaseProcessStart, ProviderID: providerID, Stderr: launchErr.Error(),
	})
}

func classifyTasklessRunFailure(
	providerID, message string, providerError *streams.ProviderError,
) *routingerr.Error {
	if providerError != nil {
		return routingerr.Classify(providerError.RoutingInput(routingerr.PhaseStreaming, providerID, message))
	}
	return routingerr.Classify(routingerr.Input{
		Phase: routingerr.PhaseStreaming, ProviderID: providerID, Stderr: message,
	})
}

// RouteRunSessionFailure advances the run's shared dynamic route after a
// classified post-start provider failure. The caller requeues the run and the
// next dispatch starts a fresh run-owned session for the selected successor.
//
//nolint:cyclop // Each guard rejects a non-provider or stale failure before route mutation.
func (l *officeRunSessionLauncher) RouteRunSessionFailure(
	ctx context.Context,
	run *runsmodels.Run,
	session *models.RunSession,
	errorMessage, agentID string,
	providerError *streams.ProviderError,
) (bool, error) {
	if l.resolver == nil || !l.resolver.NativeRouteOwnersEnabled() || run == nil || session == nil ||
		session.ExecutionProfileID == "" {
		return false, nil
	}
	sessions, err := l.repo.ListRunSessions(ctx, run.ID)
	if err != nil {
		return false, fmt.Errorf("list run sessions for route failure: %w", err)
	}
	if len(sessions) == 0 {
		return false, nil
	}
	routeID := "native:office-run-session:" + sessions[0].ID
	providerID := session.Adapter
	if providerID == "" {
		providerID = agentID
	}
	classified := classifyTasklessRunFailure(providerID, errorMessage, providerError)
	if classified == nil || !classified.FallbackAllowed {
		return false, nil
	}
	next, routeErr := l.resolver.ResolveExecutionAfterFailureForRoute(
		ctx, routeID, run.AgentProfileID, session.ExecutionProfileID, classified,
	)
	if routeErr != nil {
		if errors.Is(routeErr, dynamicruntime.ErrNoEligibleCandidate) ||
			errors.Is(routeErr, dynamicruntime.ErrRecoveryPending) ||
			errors.Is(routeErr, dynamicruntime.ErrStaleGeneration) ||
			errors.Is(routeErr, dynamicruntime.ErrRouteStateNotFound) {
			return false, nil
		}
		return false, routeErr
	}
	if next.ExecutionProfileID == "" || next.Generation <= 0 {
		return false, nil
	}
	for _, prior := range sessions {
		if prior.ExecutionProfileID == next.ExecutionProfileID {
			return false, nil
		}
	}
	l.logger.Info("taskless Office failure falling back to next candidate",
		zap.String("run_id", run.ID), zap.String("run_session_id", session.ID),
		zap.String("route_id", routeID),
		zap.String("failed_profile_id", session.ExecutionProfileID),
		zap.String("next_profile_id", next.ExecutionProfileID),
		zap.Int64("generation", next.Generation))
	return true, nil
}

// stopAndSettleRunSession releases the capacity row only after runtime cleanup
// succeeds or the execution is already absent.
func (l *officeRunSessionLauncher) stopAndSettleRunSession(
	ctx context.Context,
	executionID, sessionID, reason string,
	state models.RunSessionState,
	cause error,
) error {
	cleanupCtx := context.WithoutCancel(ctx)
	if err := l.runtime.Stop(cleanupCtx, executionID, reason); err != nil && !runtimeapi.IsNotFound(err) {
		return errors.Join(cause, fmt.Errorf("%w: stop run-session execution: %w",
			officeservice.ErrRunSessionSettlementUnconfirmed, err))
	}
	if _, err := l.repo.FinishRunSession(cleanupCtx, sessionID, state, cause.Error()); err != nil {
		return errors.Join(cause, fmt.Errorf("%w: settle run session after stop: %w",
			officeservice.ErrRunSessionSettlementUnconfirmed, err))
	}
	return cause
}

// ReconcileRunSessions runs after lifecycle recovery and before the Office
// scheduler can claim work. A replacement is allowed only after the exact
// predecessor is proven absent or terminal.
//
//nolint:cyclop,gocognit // Recovery must handle each durable predecessor state before replacement.
func (l *officeRunSessionLauncher) ReconcileRunSessions(ctx context.Context) error {
	sessions, err := l.repo.ListUnfinishedRunSessions(ctx)
	if err != nil {
		return err
	}
	for _, session := range sessions {
		if session.ExecutionID == "" {
			if err := l.stopRecoveredRunSession(ctx, session); err != nil {
				return err
			}
			if _, err := l.repo.FinishRunSession(ctx, session.ID, models.RunSessionStateInterrupted, "runtime execution was not registered"); err != nil {
				return err
			}
			_, _ = l.repo.RequeueClaimedRun(ctx, session.RunID)
			continue
		}
		execution, err := l.runtime.GetExecution(ctx, session.ExecutionID)
		if err != nil {
			if !runtimeapi.IsNotFound(err) {
				return fmt.Errorf("reconcile run session %q: inspect execution: %w", session.ID, err)
			}
			if err := l.stopRecoveredRunSession(ctx, session); err != nil {
				return err
			}
			if _, finishErr := l.repo.FinishRunSession(ctx, session.ID, models.RunSessionStateInterrupted, "runtime execution was not found after restart"); finishErr != nil {
				return finishErr
			}
			_, _ = l.repo.RequeueClaimedRun(ctx, session.RunID)
			continue
		}
		if !sameRunOwner(execution.Owner, session) {
			return fmt.Errorf("reconcile run session %q: runtime owner identity is uncertain", session.ID)
		}
		if isLiveExecution(execution.Status) {
			continue
		}
		state := models.RunSessionStateInterrupted
		message := "runtime execution ended during restart"
		switch execution.Status {
		case v1.AgentStatusCompleted:
			state = models.RunSessionStateFinished
			message = ""
		case v1.AgentStatusFailed:
			state = models.RunSessionStateFailed
			message = execution.ErrorMessage
		}
		if _, finishErr := l.repo.FinishRunSession(ctx, session.ID, state, message); finishErr != nil {
			return finishErr
		}
		if state == models.RunSessionStateFinished {
			outcome := officeservice.RunOutcomeProcessed
			if _, finishErr := l.repo.FinishRun(ctx, session.RunID, officeservice.RunStatusFinished, &outcome); finishErr != nil {
				return finishErr
			}
		}
		if state == models.RunSessionStateInterrupted || state == models.RunSessionStateFailed {
			_, _ = l.repo.RequeueClaimedRun(ctx, session.RunID)
		}
	}
	return nil
}

func sameRunOwner(owner runtimeapi.ExecutionOwner, session models.RunSession) bool {
	return owner.Kind == runtimeapi.ExecutionOwnerRun && owner.WorkspaceID == session.WorkspaceID &&
		owner.RunID == session.RunID && owner.RunSessionID == session.ID && owner.Attempt == session.Attempt &&
		owner.AgentProfileID == session.AgentProfileID
}

func isLiveExecution(status v1.AgentStatus) bool {
	return status == v1.AgentStatusPending || status == v1.AgentStatusStarting ||
		status == v1.AgentStatusRunning || status == v1.AgentStatusReady
}

// AdmitExecution is the fail-closed owner check used before allocation, at
// lifecycle registration, and immediately before process start.
//
//nolint:cyclop // The ordered fail-closed checks are the owner admission invariant.
func (l *officeRunSessionLauncher) AdmitExecution(ctx context.Context, owner runtimeapi.ExecutionOwner) error {
	if owner.Kind != runtimeapi.ExecutionOwnerRun || owner.WorkspaceID == "" || owner.RunID == "" ||
		owner.RunSessionID == "" || owner.Attempt <= 0 || owner.AgentProfileID == "" {
		return errors.New("run execution owner is incomplete")
	}
	run, err := l.repo.GetRun(ctx, owner.RunID)
	if err != nil {
		return fmt.Errorf("admit run execution: read run: %w", err)
	}
	if run.Status != "claimed" || run.AgentProfileID != owner.AgentProfileID {
		return fmt.Errorf("admit run execution: run %q is not the claimed owner", owner.RunID)
	}
	session, err := l.repo.GetRunSession(ctx, owner.RunSessionID)
	if err != nil {
		return fmt.Errorf("admit run execution: read session: %w", err)
	}
	if session == nil || session.RunID != owner.RunID || session.Attempt != owner.Attempt ||
		session.WorkspaceID != owner.WorkspaceID || session.AgentProfileID != owner.AgentProfileID ||
		session.CancelRequestedAt != nil ||
		(session.State != models.RunSessionStatePreparing && session.State != models.RunSessionStateRunning) {
		return fmt.Errorf("admit run execution: run session %q is stale", owner.RunSessionID)
	}
	paused, err := l.repo.GetActiveWorkspacePause(ctx, owner.WorkspaceID)
	if err != nil {
		return fmt.Errorf("admit run execution: read workspace pause: %w", err)
	}
	if paused != nil {
		return fmt.Errorf("admit run execution: workspace %q is paused", owner.WorkspaceID)
	}
	agent, err := l.repo.GetAgentInstance(ctx, owner.AgentProfileID)
	if err != nil {
		return fmt.Errorf("admit run execution: read agent: %w", err)
	}
	if agent.Status != models.AgentStatusIdle && agent.Status != models.AgentStatusWorking {
		return fmt.Errorf("admit run execution: agent %q is not eligible", owner.AgentProfileID)
	}
	return nil
}

// resolveTasklessDynamicExecution selects a concrete candidate for a taskless
// Office run whose agent is bound to a dynamic execution profile. The resolver
// uses the actual run-session owner when ordered tiers are enabled, keeping
// task generation and Office run-session attribution separate.
func (l *officeRunSessionLauncher) resolveTasklessDynamicExecution(
	ctx context.Context, agent *models.AgentInstance, ownerSessionID string,
) (runtimeapi.ProfileExecution, error) {
	if l.resolver == nil {
		return runtimeapi.ProfileExecution{}, errors.New("dynamic execution resolver is not configured")
	}
	routeID := ""
	if l.resolver.NativeRouteOwnersEnabled() {
		if ownerSessionID == "" {
			return runtimeapi.ProfileExecution{}, errors.New("office route requires a run session owner")
		}
		routeID = "native:office-run-session:" + ownerSessionID
	}
	return l.resolver.ResolveScheduledExecution(ctx, routeID, agent.ID)
}

func cloneStringMap(input map[string]string) map[string]string {
	if len(input) == 0 {
		return map[string]string{}
	}
	output := make(map[string]string, len(input))
	for key, value := range input {
		output[key] = value
	}
	return output
}

func (l *officeRunSessionLauncher) stopRecoveredRunSession(ctx context.Context, session models.RunSession) error {
	if l.recovery == nil {
		return errors.New("run recovery requires runtime inventory reconciliation")
	}
	return l.recovery.StopRunOwnerForRecovery(ctx, runtimeapi.ExecutionOwner{
		Kind: runtimeapi.ExecutionOwnerRun, WorkspaceID: session.WorkspaceID,
		RunID: session.RunID, RunSessionID: session.ID, Attempt: session.Attempt,
		AgentProfileID: session.AgentProfileID,
	})
}
