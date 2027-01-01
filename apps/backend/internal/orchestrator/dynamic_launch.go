package orchestrator

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/agent/planinjection"
	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"go.uber.org/zap"
)

const dynamicRouteStatusWaiting = "waiting"
const dynamicRouteStatusActive = "active"
const dynamicRouteStatusActionRequired = "action_required"
const routeStatusRetryWait = "retry_wait"
const routeDownstreamActionCreated = "created"
const routeDownstreamActionResumed = "resumed"

type dynamicStartupAttemptContextKey struct{}

type dynamicStartupAttempt struct {
	ID                 string
	SessionID          string
	LogicalProfileID   string
	ExecutionProfileID string
	Generation         int64
}

type unclassifiedFallbackLaunchClaimContextKey struct{}

func withUnclassifiedFallbackLaunchClaim(
	ctx context.Context,
	claim *unclassifiedFallbackLaunchClaim,
) context.Context {
	if claim == nil {
		return ctx
	}
	return context.WithValue(ctx, unclassifiedFallbackLaunchClaimContextKey{}, claim)
}

func unclassifiedFallbackLaunchClaimFromContext(ctx context.Context) *unclassifiedFallbackLaunchClaim {
	claim, _ := ctx.Value(unclassifiedFallbackLaunchClaimContextKey{}).(*unclassifiedFallbackLaunchClaim)
	return claim
}

func withDynamicStartupAttempt(ctx context.Context, launch dynamicruntime.DownstreamLaunch) context.Context {
	if launch.AttemptID == "" {
		return ctx
	}
	return context.WithValue(ctx, dynamicStartupAttemptContextKey{}, dynamicStartupAttempt{
		ID: launch.AttemptID, SessionID: launch.Decision.SessionID,
		LogicalProfileID:   launch.Decision.LogicalProfileID,
		ExecutionProfileID: launch.ExecutionProfileID,
		Generation:         launch.Decision.Generation,
	})
}

func dynamicStartupAttemptFromContext(ctx context.Context) (dynamicStartupAttempt, bool) {
	attempt, ok := ctx.Value(dynamicStartupAttemptContextKey{}).(dynamicStartupAttempt)
	return attempt, ok && attempt.ID != ""
}

// dynamicSuccessorDetachedTimeout bounds one detached fallback launch: the
// predecessor stop plus the successor launch. Without it the repository calls
// inside the launch could hold the session's cancel guard indefinitely and
// block every later stop or message for that session.
const dynamicSuccessorDetachedTimeout = 2 * time.Minute

// dynamicTaskDownstream adapts the task executor to the provider-neutral
// conductor. The callback updates the task-session attribution before every
// concrete launch, including a cross-profile fallback.
type dynamicTaskDownstream struct {
	service   *Service
	task      *v1.Task
	sessionID string
	options   executor.LaunchOptions
}

// dynamicTaskLaunchOptions carries one caller's launch input through the
// conductor so a single long-lived conductor can serve every dynamic session.
type dynamicTaskLaunchOptions struct {
	task    *v1.Task
	options executor.LaunchOptions
	result  **executor.TaskExecution
}

// dynamicTaskResumeOptions carries one caller's resume input and result cell
// through the conductor.
type dynamicTaskResumeOptions struct {
	session    *models.TaskSession
	startAgent bool
	options    executor.ResumeOptions
	result     **executor.TaskExecution
}

func (d *dynamicTaskDownstream) Launch(
	ctx context.Context,
	launch dynamicruntime.DownstreamLaunch,
) (dynamicruntime.DownstreamExecution, error) {
	task, sessionID, launchOptions := d.task, d.sessionID, d.options
	var result **executor.TaskExecution
	if request, ok := launch.Options.(dynamicTaskLaunchOptions); ok {
		task, launchOptions, result = request.task, request.options, request.result
	}
	if sessionID == "" {
		sessionID = launch.Decision.SessionID
	}
	ctx = withDynamicStartupAttempt(ctx, launch)
	if claim := unclassifiedFallbackLaunchClaimFromContext(ctx); claim != nil {
		if d.service.profileExecutionResolver == nil {
			claim.launchError = dynamicruntime.ErrUnclassifiedWorkflowContextUnavailable
			return dynamicruntime.DownstreamExecution{}, claim.launchError
		}
		if err := d.service.profileExecutionResolver.ClaimUnclassifiedFallbackLaunch(
			ctx, claim.decision, claim.evidence,
		); err != nil {
			claim.launchError = err
			return dynamicruntime.DownstreamExecution{}, err
		}
	}
	if err := d.service.persistDynamicLaunchDecision(ctx, sessionID, launch.Decision); err != nil {
		return dynamicruntime.DownstreamExecution{}, err
	}
	options := launchOptions
	options.AgentProfileID = launch.ExecutionProfileID
	options.Prompt = launch.Prompt
	options.PriorACPSession = launch.PriorACPSession
	if task != nil {
		if err := d.service.admitCeilingDispatch(ctx, task.ID); err != nil {
			return dynamicruntime.DownstreamExecution{}, err
		}
	}
	d.service.flushPendingDynamicStreakReset(ctx, sessionID, nil)
	startupEvidence := d.service.beginDynamicAttempt(sessionID)
	previousAdmission := options.OnExecutionAdmitted
	options.OnExecutionAdmitted = func(executionID string) {
		if startupEvidence != nil {
			d.service.bindDynamicAttemptExecution(sessionID, executionID, startupEvidence)
		}
		if previousAdmission != nil {
			previousAdmission(executionID)
		}
	}
	taskID := ""
	if task != nil {
		taskID = task.ID
	}
	dispatchCtx, releaseDispatchCommit, err := d.service.commitCeilingEntryDispatch(
		ctx, taskID, ceilingEntryBindingFromContext(ctx),
	)
	if err != nil {
		return dynamicruntime.DownstreamExecution{}, err
	}
	defer releaseDispatchCommit()
	launchCtx := withBootstrapFailureTurnID(dispatchCtx, options.TurnID)
	execution, err := d.service.executor.LaunchPreparedSession(launchCtx, task, sessionID, options)
	if err != nil {
		return dynamicruntime.DownstreamExecution{}, classifyDynamicLaunchFailure(err, launch.ExecutionProfileID, d.service.keywordContextEnabled())
	}
	if startupEvidence != nil {
		d.service.bindDynamicAttemptExecution(sessionID, execution.AgentExecutionID, startupEvidence)
		generation := d.service.promptGenerationForSession(dispatchCtx, sessionID)
		d.service.bindPromptAttemptIfCurrent(sessionID, execution.AgentExecutionID, generation, startupEvidence)
	}
	if result != nil {
		*result = execution
	}
	acpSessionID := ""
	if session, sessionErr := d.service.repo.GetTaskSession(ctx, sessionID); sessionErr == nil && session != nil {
		acpSessionID = session.DownstreamACPSessionID
	}
	if acpSessionID != "" {
		if err := d.service.persistDynamicACPSession(ctx, sessionID, launch.Decision, acpSessionID); err != nil {
			return dynamicruntime.DownstreamExecution{}, err
		}
	}
	return dynamicruntime.DownstreamExecution{
		ID:                 execution.AgentExecutionID,
		ExecutionProfileID: launch.ExecutionProfileID,
		ACPSessionID:       acpSessionID,
		RouteGeneration:    launch.Decision.Generation,
		LogicalProfileID:   launch.Decision.LogicalProfileID,
	}, nil
}

func (d *dynamicTaskDownstream) LoadExecution(
	ctx context.Context,
	sessionID string,
) (dynamicruntime.DownstreamExecution, bool, error) {
	if sessionID == "" {
		return dynamicruntime.DownstreamExecution{}, false, nil
	}
	session, err := d.service.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return dynamicruntime.DownstreamExecution{}, false, err
	}
	if session == nil {
		return dynamicruntime.DownstreamExecution{}, false, nil
	}
	return dynamicruntime.DownstreamExecution{
		ID:                 session.AgentExecutionID,
		ExecutionProfileID: session.ExecutionProfileID,
		ACPSessionID:       session.DownstreamACPSessionID,
		RouteGeneration:    session.RouteGeneration,
		LogicalProfileID:   session.AgentProfileID,
	}, session.AgentExecutionID != "", nil
}

func (d *dynamicTaskDownstream) Resume(
	ctx context.Context,
	request dynamicruntime.DownstreamResume,
) (dynamicruntime.DownstreamExecution, error) {
	resume, ok := request.Options.(dynamicTaskResumeOptions)
	if !ok || resume.session == nil {
		return dynamicruntime.DownstreamExecution{}, errors.New("dynamic task downstream resume requires a session")
	}
	session := resume.session
	if session.ID != request.SessionID {
		return dynamicruntime.DownstreamExecution{}, dynamicruntime.ErrStaleGeneration
	}
	if request.Generation > 0 && session.RouteGeneration > 0 &&
		session.RouteGeneration != request.Generation {
		return dynamicruntime.DownstreamExecution{}, dynamicruntime.ErrStaleGeneration
	}
	if request.Execution.ExecutionProfileID != "" && session.ExecutionProfileID != "" &&
		request.Execution.ExecutionProfileID != session.ExecutionProfileID {
		return dynamicruntime.DownstreamExecution{}, dynamicruntime.ErrStaleGeneration
	}
	execution, err := d.service.executor.ResumeSessionWithOptions(
		ctx, session, resume.startAgent, resume.options,
	)
	if err != nil {
		return dynamicruntime.DownstreamExecution{}, err
	}
	if resume.result != nil {
		*resume.result = execution
	}
	result := dynamicruntime.DownstreamExecution{
		ExecutionProfileID: session.ExecutionProfileID,
		ACPSessionID:       session.DownstreamACPSessionID,
		RouteGeneration:    session.RouteGeneration,
		LogicalProfileID:   session.AgentProfileID,
	}
	if execution != nil {
		result.ID = execution.AgentExecutionID
	}
	return result, nil
}

// resumeSessionWithDynamicRoute keeps concrete sessions on the unchanged
// executor path while dynamic sessions delegate option forwarding and
// generation fencing to the conductor.
func (s *Service) resumeSessionWithDynamicRoute(
	ctx context.Context,
	session *models.TaskSession,
	startAgent bool,
	options executor.ResumeOptions,
) (*executor.TaskExecution, error) {
	if s.profileExecutionResolver == nil || !s.isDynamicPromptSession(session) {
		return s.executor.ResumeSessionWithOptions(ctx, session, startAgent, options)
	}
	conductor := s.dynamicConductorRuntime()
	if conductor == nil {
		return nil, errors.New("dynamic conductor is not configured")
	}
	var result *executor.TaskExecution
	err := conductor.Resume(ctx, dynamicruntime.ConductorResume{
		SessionID: session.ID, ExecutionID: session.AgentExecutionID,
		ExecutionProfileID: session.ExecutionProfileID,
		ExpectedGeneration: session.RouteGeneration,
		Options: dynamicTaskResumeOptions{
			session: session, startAgent: startAgent, options: options, result: &result,
		},
	})
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("dynamic conductor returned no task execution")
	}
	return result, nil
}

func (d *dynamicTaskDownstream) Stop(
	ctx context.Context,
	request dynamicruntime.DownstreamStop,
) error {
	var err error
	if request.ExecutionOnly {
		err = d.service.executor.StopExecutionExpected(
			ctx, request.SessionID, request.ExecutionID, request.Reason, request.Force,
		)
		if agentruntime.IsNotFound(err) {
			// An exact execution that is already gone is stopped; reporting
			// success lets the conductor release its active ownership instead
			// of retaining a predecessor the runtime no longer has.
			return nil
		}
		return err
	}
	err = d.service.executor.StopExpected(
		ctx, request.SessionID, request.ExecutionID, request.Reason, request.Force,
	)
	return err
}

func (s *Service) dynamicConductorRuntime() *dynamicruntime.Conductor {
	s.dynamicConductorMu.Lock()
	defer s.dynamicConductorMu.Unlock()
	if s.profileExecutionResolver == nil {
		return nil
	}
	if s.dynamicConductor == nil || s.dynamicConductorResolver != s.profileExecutionResolver {
		s.dynamicConductor = s.profileExecutionResolver.NewConductor(
			&dynamicTaskDownstream{service: s},
			dynamicruntime.WithLifecycleObserver(s.handleConductorLifecycleEvent),
		)
		s.dynamicConductorResolver = s.profileExecutionResolver
	}
	return s.dynamicConductor
}

func (s *Service) persistDynamicLaunchDecision(
	ctx context.Context,
	sessionID string,
	decision dynamicruntime.RouteDecision,
) error {
	// Hold the settings lock so a mode or model event from the previous
	// candidate cannot land between this read and the candidate switch write.
	settingsLock := s.sessionSettingsSnapshotLock(sessionID)
	settingsLock.Lock()
	defer settingsLock.Unlock()
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return err
	}
	if session.ExecutionProfileID == decision.ExecutionProfileID &&
		session.RouteGeneration == decision.Generation &&
		decision.Status == "" {
		return nil
	}
	previousExecutionProfileID := session.ExecutionProfileID
	expectedState, expectedUpdatedAt := session.State, session.UpdatedAt
	session.ExecutionProfileID = decision.ExecutionProfileID
	session.RouteGeneration = decision.Generation
	session.RouteState = decision.Status
	if session.RouteState == "" {
		session.RouteState = "starting"
	}
	session.RouteReason = decision.Reason
	applyDynamicRouteDecisionProjection(session, decision)
	// The executor marks a failed provider launch terminal before the
	// conductor can claim the next candidate. Re-open the logical session for
	// that immediate retry so the second launch can persist STARTING state.
	if session.State == models.TaskSessionStateFailed {
		session.State = models.TaskSessionStateCreated
		session.ErrorMessage = ""
	}
	if previousExecutionProfileID != decision.ExecutionProfileID {
		session.DownstreamACPSessionID = ""
	}
	if DynamicCandidateRuntimeResetRequired(previousExecutionProfileID, decision.ExecutionProfileID) {
		changed, err := s.persistDynamicCandidateRuntimeReset(ctx, session, previousExecutionProfileID, expectedState, expectedUpdatedAt)
		if err != nil {
			return err
		}
		if !changed {
			return dynamicruntime.ErrStaleGeneration
		}
	} else if err := s.repo.UpdateTaskSession(ctx, session); err != nil {
		return err
	}
	if decision.PendingOutcome != "" || session.RoutePendingOutcome != "" {
		s.publishSessionRouteEvent(ctx, session, sessionRouteEventOptions{
			EventType:               events.SessionRoutePending,
			Subject:                 events.BuildSessionRoutePendingSubject,
			PriorExecutionProfileID: previousExecutionProfileID,
		})
	}
	if previousExecutionProfileID != "" && previousExecutionProfileID != decision.ExecutionProfileID {
		s.publishSessionRouteEvent(ctx, session, sessionRouteEventOptions{
			EventType:               events.SessionRouteChanging,
			Subject:                 events.BuildSessionRouteChangingSubject,
			PriorExecutionProfileID: previousExecutionProfileID,
		})
	}
	return nil
}

func (s *Service) persistDynamicACPSession(
	ctx context.Context,
	sessionID string,
	decision dynamicruntime.RouteDecision,
	acpSessionID string,
) error {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return err
	}
	if session == nil || session.RouteGeneration != decision.Generation ||
		session.ExecutionProfileID != decision.ExecutionProfileID {
		return dynamicruntime.ErrStaleGeneration
	}
	if session.DownstreamACPSessionID == acpSessionID {
		return nil
	}
	session.DownstreamACPSessionID = acpSessionID
	return s.repo.UpdateTaskSession(ctx, session)
}

// markDynamicRouteActive completes the durable "starting" -> "active"
// transition after a concrete launch has actually succeeded, and mirrors the
// status onto the task-session projection so both durable stores agree. A stale
// generation or a missing route leaves the route unchanged and is not an error.
// Any other failure to complete the transition is returned so a caller that
// owns the operation's success does not report it while the route is still
// "starting".
func (s *Service) markDynamicRouteActive(ctx context.Context, sessionID string, generation int64) error {
	if s.profileExecutionResolver == nil || sessionID == "" || generation <= 0 {
		return nil
	}
	conductor := s.dynamicConductorRuntime()
	if conductor == nil {
		return nil
	}
	// The conductor owns the durable transition; its lifecycle observer calls
	// projectDynamicRouteActive for the session projection and route events.
	return conductor.ActivateRoute(ctx, sessionID, generation)
}

// projectDynamicRouteActive mirrors an already committed active route onto
// the task-session projection and publishes the replacement capabilities.
func (s *Service) projectDynamicRouteActive(ctx context.Context, sessionID string, generation int64) {
	if sessionID == "" || generation <= 0 {
		return
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || session.RouteGeneration != generation {
		return
	}
	if loader, ok := s.repo.(dynamicRouteStateLoader); ok {
		state, loadErr := loader.LoadRouteState(ctx, sessionID)
		if loadErr != nil || state == nil || state.Generation != generation || state.Status != dynamicRouteStatusActive {
			return
		}
	}
	wasActive := session.RouteState == dynamicRouteStatusActive
	s.mirrorDynamicRouteProjection(ctx, session, generation, dynamicRouteStatusActive, session.RouteReason)
	if !wasActive {
		s.publishSessionRouteEvent(ctx, session, sessionRouteEventOptions{
			EventType:               events.SessionRouteChanged,
			Subject:                 events.BuildSessionRouteChangedSubject,
			PriorExecutionProfileID: "",
			DownstreamAction:        routeDownstreamAction(session),
			IncludeCapabilities:     true,
		})
		s.publishSessionRouteEvent(ctx, session, sessionRouteEventOptions{
			EventType:           events.SessionCapabilitiesReplaced,
			Subject:             events.BuildSessionCapabilitiesReplacedSubject,
			IncludeCapabilities: true,
		})
	}
}

func routeDownstreamAction(session *models.TaskSession) string {
	if session != nil && session.DownstreamACPSessionID != "" {
		return routeDownstreamActionResumed
	}
	return routeDownstreamActionCreated
}

// markDynamicRouteActionRequired transitions a claimed dynamic route to
// durable action_required and mirrors the status onto the task-session
// projection. It is the catch-all recovery marker every declined or failed
// dynamic launch path falls back to, so a claimed route is never left
// silently stuck at "starting" or "retrying" with no recovery affordance.
// The underlying engine call only transitions a route that is still
// "starting" or "retrying" (see Engine.MarkActionRequired), so calling this
// on a route a launch already carried to "active" is a safe no-op: neither
// store is touched, and an unrelated later failure cannot overwrite a
// healthy route's reason.
func (s *Service) markDynamicRouteActionRequired(ctx context.Context, sessionID string, generation int64, reason string) {
	session, changed := s.applyDynamicRouteActionRequired(ctx, sessionID, generation, reason)
	if session == nil || !changed {
		return
	}
	updatedAt := session.UpdatedAt
	s.publishTaskSessionStateChanged(
		ctx, session.TaskID, session.ID, session.State, session.State,
		session.ErrorMessage, &updatedAt, session,
	)
}

func (s *Service) restoreCompletedDynamicRelaunchSessionForManualRecovery(ctx context.Context, taskID, sessionID string) {
	task, taskErr := s.repo.GetTask(ctx, taskID)
	if taskErr != nil || task == nil || task.State != v1.TaskStateCompleted {
		return
	}
	session, sessionErr := s.repo.GetTaskSession(ctx, sessionID)
	if sessionErr != nil || session == nil || session.State != models.TaskSessionStateCreated {
		return
	}
	s.setSessionWaitingForInput(ctx, taskID, sessionID, session)
}

func (s *Service) leaveCompletedDynamicRelaunchInManualRecovery(ctx context.Context, taskID, sessionID string) {
	task, taskErr := s.repo.GetTask(ctx, taskID)
	if taskErr != nil || task == nil || task.State != v1.TaskStateCompleted {
		return
	}
	session, sessionErr := s.repo.GetTaskSession(ctx, sessionID)
	if sessionErr != nil || session == nil {
		return
	}
	if session.RouteGeneration > 0 && session.RouteState != dynamicRouteStatusActionRequired {
		s.markDynamicRouteActionRequired(ctx, sessionID, session.RouteGeneration, "dynamic_successor_launch_failed")
	}
	s.restoreCompletedDynamicRelaunchSessionForManualRecovery(ctx, taskID, sessionID)
}

// markDynamicRouteActionRequiredForSettlement applies the route and session
// projection without publishing. The attach-failure settlement publishes one
// authoritative FAILED transition with the returned row.
func (s *Service) markDynamicRouteActionRequiredForSettlement(
	ctx context.Context, sessionID string, generation int64, reason string,
) *models.TaskSession {
	session, _ := s.applyDynamicRouteActionRequired(ctx, sessionID, generation, reason)
	return session
}

func (s *Service) applyDynamicRouteActionRequired(
	ctx context.Context, sessionID string, generation int64, reason string,
) (*models.TaskSession, bool) {
	if s.profileExecutionResolver == nil || sessionID == "" || generation <= 0 {
		return nil, false
	}
	decision, err := s.profileExecutionResolver.MarkRouteActionRequired(ctx, sessionID, generation, reason)
	if err != nil {
		if !errors.Is(err, dynamicruntime.ErrStaleGeneration) && !errors.Is(err, dynamicruntime.ErrRouteStateNotFound) {
			s.logger.Warn("failed to mark dynamic route action_required",
				zap.String("session_id", sessionID), zap.Error(err))
		}
		return nil, false
	}
	if decision.Status != dynamicRouteStatusActionRequired {
		return nil, false
	}
	return s.projectDynamicRouteActionRequired(ctx, sessionID, generation, reason)
}

// projectDynamicRouteActionRequired mirrors an already committed
// action_required route onto the session projection and publishes it.
func (s *Service) projectDynamicRouteActionRequired(
	ctx context.Context, sessionID string, generation int64, reason string,
) (*models.TaskSession, bool) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || session.RouteGeneration != generation {
		return nil, false
	}
	return s.applyDynamicRouteProjection(ctx, session, generation, dynamicRouteStatusActionRequired, reason)
}

type dynamicRouteSessionProjector interface {
	UpdateTaskSessionDynamicRouteIfCurrent(
		context.Context,
		string,
		int64,
		string,
		string,
		string,
	) (bool, time.Time, error)
}

func (s *Service) mirrorDynamicRouteProjection(
	ctx context.Context,
	session *models.TaskSession,
	generation int64,
	status, reason string,
) {
	oldState := session.State
	updated, changed := s.applyDynamicRouteProjection(ctx, session, generation, status, reason)
	if !changed {
		return
	}
	updatedAt := updated.UpdatedAt
	s.publishTaskSessionStateChanged(
		ctx, updated.TaskID, updated.ID, oldState, updated.State,
		updated.ErrorMessage, &updatedAt, updated,
	)
	if status != dynamicRouteStatusActive && status != "starting" {
		s.publishRouteWaitingEvent(ctx, updated)
	}
}

func (s *Service) applyDynamicRouteProjection(
	ctx context.Context,
	session *models.TaskSession,
	generation int64,
	status, reason string,
) (*models.TaskSession, bool) {
	if session == nil || session.RouteGeneration != generation || status == "" {
		return session, false
	}
	if session.RouteState == status && session.RouteReason == reason {
		return session, false
	}
	if projector, ok := s.repo.(dynamicRouteSessionProjector); ok {
		changed, updatedAt, err := projector.UpdateTaskSessionDynamicRouteIfCurrent(
			ctx, session.ID, generation, session.RouteState, status, reason,
		)
		if err != nil {
			s.logger.Warn("failed to mirror dynamic route state to task session",
				zap.String("session_id", session.ID), zap.Error(err))
			return session, false
		}
		if !changed {
			return session, false
		}
		session.RouteState = status
		session.RouteReason = reason
		session.UpdatedAt = updatedAt
		return session, true
	}
	// Legacy repositories do not expose the narrow route projection update. Keep
	// the fallback for tests and older adapters, while production SQLite uses the
	// generation/status-guarded method above.
	session.RouteState = status
	session.RouteReason = reason
	if err := s.repo.UpdateTaskSession(ctx, session); err != nil {
		s.logger.Warn("failed to mirror dynamic route state to task session",
			zap.String("session_id", session.ID), zap.Error(err))
		return session, false
	}
	return session, true
}

// handleAgentProcessStarted settles a dynamic route only after the asynchronous
// process start succeeds. LaunchPreparedSession returns before this point.
func (s *Service) handleAgentProcessStarted(
	ctx context.Context,
	taskID, sessionID, agentExecutionID string,
) {
	if !s.ceilingCallbackOwnsSession(ctx, sessionID, agentExecutionID) {
		return
	}
	s.retireWorkflowStartPromptAttempt(ctx, taskID, sessionID, agentExecutionID)
	// AC-52's acceptance edge, composed first and unconditionally on
	// sessionID alone (AC-56a): profileExecutionResolver is a dynamic-routing
	// precondition, not a launch one, so an instance without it configured
	// must still confirm the reservation on every ordinary launch.
	s.confirmCeilingReservation(sessionID)
	if s.profileExecutionResolver == nil || sessionID == "" {
		return
	}
	// The executor callback preserves the launch context's attempt value. An
	// ordinary launch has no recovery identity and must be rejected while a
	// newer recovery attempt is active; borrowing that newer identity here
	// would let a delayed finalizeLaunch callback mutate the replacement route.
	if !s.resumeAttemptAllowsExecution(sessionID, agentExecutionID, executor.ResumeAttemptIDFromContext(ctx)) {
		return
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || session.RouteGeneration <= 0 || session.ExecutionProfileID == "" {
		return
	}
	if session.AgentExecutionID != "" && agentExecutionID != "" && session.AgentExecutionID != agentExecutionID {
		return
	}
	// A resumed or prepared runtime settles to WAITING_FOR_INPUT before this
	// callback runs. The process did start for this exact execution, so its
	// claimed route is active.
	if session.State != models.TaskSessionStateStarting && session.State != models.TaskSessionStateRunning &&
		session.State != models.TaskSessionStateWaitingForInput {
		return
	}
	if conductor := s.dynamicConductorRuntime(); conductor != nil {
		_ = conductor.NotifyProcessStarted(ctx, sessionID, agentExecutionID, session.RouteGeneration)
	} else {
		_ = s.markDynamicRouteActive(ctx, sessionID, session.RouteGeneration)
	}
}

// handleAgentProcessStartFailed settles a claimed dynamic route when process
// startup fails after LaunchPreparedSession already returned successfully.
func (s *Service) handleAgentProcessStartFailed(
	ctx context.Context,
	_, sessionID, agentExecutionID string,
	_ error,
) {
	if !s.ceilingCallbackOwnsSession(ctx, sessionID, agentExecutionID) {
		return
	}
	// AC-52's failure edge, composed first and unconditionally on sessionID
	// alone (AC-56a) — see handleAgentProcessStarted's acceptance edge.
	s.releaseCeilingReservation(sessionID)
	if s.profileExecutionResolver == nil || sessionID == "" {
		return
	}
	// See handleAgentProcessStarted: missing origin is intentionally fail-closed
	// during an active recovery attempt rather than being relabelled as the
	// current attempt.
	if !s.resumeAttemptAllowsExecution(sessionID, agentExecutionID, executor.ResumeAttemptIDFromContext(ctx)) {
		return
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || session.RouteGeneration <= 0 || session.ExecutionProfileID == "" {
		return
	}
	if session.AgentExecutionID != "" && agentExecutionID != "" && session.AgentExecutionID != agentExecutionID {
		return
	}
	if session.State == models.TaskSessionStateCancelled || session.State == models.TaskSessionStateCompleted {
		return
	}
	if conductor := s.dynamicConductorRuntime(); conductor != nil {
		_ = conductor.NotifyProcessStartFailed(ctx, sessionID, agentExecutionID, session.RouteGeneration, "agent_process_start_failed")
	} else {
		s.markDynamicRouteActionRequired(ctx, sessionID, session.RouteGeneration, "agent_process_start_failed")
	}
}

func applyDynamicRouteDecisionProjection(
	session *models.TaskSession,
	decision dynamicruntime.RouteDecision,
) {
	if session == nil {
		return
	}
	session.RouteErrorCode = string(decision.ErrorCode)
	session.RouteErrorClass = string(decision.ErrorClass)
	session.RouteCatalogueVersion = decision.CatalogueVersion
	session.RouteRetryOrdinal = decision.RetryOrdinal
	session.RoutePendingOutcome = string(decision.PendingOutcome)
	session.RouteDeadline = nil
	if decision.Deadline != nil {
		deadline := decision.Deadline.UTC()
		session.RouteDeadline = &deadline
	}
}

// launchPreparedSessionWithDynamicFallback keeps the logical session stable
// while delegating classified pre-result provider fallback to dynamic.Conductor.
// Concrete profiles continue through the ordinary executor path.
func (s *Service) launchPreparedSessionWithDynamicFallback(
	ctx context.Context,
	task *v1.Task,
	sessionID string,
	options executor.LaunchOptions,
) (*executor.TaskExecution, error) {
	return s.launchPreparedSessionWithDynamicFallbackWithContinuation(ctx, task, sessionID, options, nil)
}

func (s *Service) launchPreparedSessionWithDynamicFallbackWithContinuation(
	ctx context.Context,
	task *v1.Task,
	sessionID string,
	options executor.LaunchOptions,
	continuationInput *dynamicruntime.ContinuationInput,
) (*executor.TaskExecution, error) {
	if task != nil {
		if err := s.validateContextCeilingEntry(ctx, task.ID); err != nil {
			return nil, err
		}
	}
	if s.profileExecutionResolver == nil {
		return s.launchConcretePreparedSession(ctx, task, sessionID, options)
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	decision, dynamic, err := s.dynamicLaunchDecision(ctx, session)
	if err != nil {
		return nil, err
	}
	if !dynamic {
		return s.launchConcretePreparedSession(ctx, task, sessionID, options)
	}
	downstream := &dynamicTaskDownstream{service: s}
	var launchResult *executor.TaskExecution
	conductor := s.dynamicConductorRuntime()
	if conductor == nil {
		return nil, errors.New("dynamic conductor is not configured")
	}
	prebuiltContinuation, continuationInput, err := s.dynamicContinuationForLaunch(
		ctx, task, sessionID, options.Prompt, continuationInput,
	)
	if err != nil {
		return nil, err
	}
	selected := dynamicruntime.ConductorSelectedLaunch{
		SessionID: session.ID, LogicalProfileID: session.AgentProfileID,
		Decision: decision, Prompt: options.Prompt,
		PriorACPSession: session.DownstreamACPSessionID,
		Options: dynamicTaskLaunchOptions{
			task: task, options: options, result: &launchResult,
		},
	}
	if prebuiltContinuation != nil {
		selected.PrebuiltContinuation = prebuiltContinuation
	} else {
		selected.Continuation = *continuationInput
	}
	if task != nil {
		if err := s.validateContextCeilingEntry(ctx, task.ID); err != nil {
			return nil, err
		}
	}
	result, err := conductor.LaunchSelected(ctx, selected)
	if err != nil {
		return nil, err
	}
	if launchResult == nil {
		return nil, errors.New("dynamic conductor returned no task execution")
	}
	if result.Execution.ExecutionProfileID == "" {
		result.Execution.ExecutionProfileID = session.ExecutionProfileID
	}
	_ = downstream
	return launchResult, nil
}

func (s *Service) launchConcretePreparedSession(
	ctx context.Context,
	task *v1.Task,
	sessionID string,
	options executor.LaunchOptions,
) (*executor.TaskExecution, error) {
	// A fixed profile whose resource circuit is open must not be launched,
	// even though it is not routed through dynamic selection.
	hasPrompt := options.Prompt != "" || len(options.Attachments) > 0
	attempt, err := s.admitFixedProfileLaunch(
		ctx, sessionID, s.fixedLaunchProfileID(ctx, sessionID, options.AgentProfileID), options.TurnID, hasPrompt,
	)
	if err != nil {
		return nil, err
	}
	if task != nil {
		if err := s.admitCeilingDispatch(ctx, task.ID); err != nil {
			attempt.finish()
			return nil, err
		}
	}
	taskID := ""
	if task != nil {
		taskID = task.ID
	}
	dispatchCtx, releaseDispatchCommit, err := s.commitCeilingEntryDispatch(
		ctx, taskID, ceilingEntryBindingFromContext(ctx),
	)
	if err != nil {
		attempt.finish()
		return nil, err
	}
	defer releaseDispatchCommit()
	if options.StartAgent && (options.Prompt != "" || len(options.Attachments) > 0) {
		s.beginInitialPromptAttempt(ctx, sessionID, false)
	}
	launchCtx := withBootstrapFailureTurnID(dispatchCtx, options.TurnID)
	execution, err := s.executor.LaunchPreparedSession(launchCtx, task, sessionID, options)
	if execution != nil {
		s.bindPromptAttemptToExecution(launchCtx, sessionID, execution.AgentExecutionID)
	}
	if err != nil {
		attempt.finish()
	}
	return execution, err
}

func (s *Service) dynamicContinuationForLaunch(
	ctx context.Context,
	task *v1.Task,
	sessionID, prompt string,
	continuationInput *dynamicruntime.ContinuationInput,
) (*dynamicruntime.Continuation, *dynamicruntime.ContinuationInput, error) {
	if loader, ok := s.repo.(dynamicRouteStateLoader); ok {
		state, err := loader.LoadRouteState(ctx, sessionID)
		if err != nil {
			return nil, nil, err
		}
		if state != nil && state.ContinuationJSON != "" {
			var continuation dynamicruntime.Continuation
			if err := json.Unmarshal([]byte(state.ContinuationJSON), &continuation); err != nil {
				return nil, nil, fmt.Errorf("decode dynamic continuation: %w", err)
			}
			return &continuation, nil, nil
		}
	}
	if continuationInput != nil {
		return nil, continuationInput, nil
	}
	input, err := s.buildDynamicContinuation(ctx, task, sessionID, prompt, "")
	if err != nil {
		return nil, nil, err
	}
	return nil, &input, nil
}

func (s *Service) buildDynamicContinuation(
	ctx context.Context,
	task *v1.Task,
	sessionID, prompt, failureReason string,
) (dynamicruntime.ContinuationInput, error) {
	if task == nil || sessionID == "" {
		return dynamicruntime.ContinuationInput{}, errors.New("dynamic continuation requires task and session")
	}
	input := dynamicruntime.ContinuationInput{
		TaskDescription: task.Description,
		FailureReason:   failureReason,
	}
	if strings.TrimSpace(prompt) != "" {
		input.UserMessages = append(input.UserMessages, prompt)
	}
	if err := s.addDynamicTaskMetadata(ctx, task, &input); err != nil {
		return dynamicruntime.ContinuationInput{}, err
	}
	if err := s.addDynamicConversation(ctx, sessionID, &input); err != nil {
		return dynamicruntime.ContinuationInput{}, err
	}
	if err := s.addDynamicPlan(ctx, task.ID, &input); err != nil {
		return dynamicruntime.ContinuationInput{}, err
	}
	input.RepositorySummary = dynamicRepositorySummary(task)
	return input, nil
}

func limitDynamicRecoveryContext(input *dynamicruntime.ContinuationInput) {
	if input == nil {
		return
	}
	// A recovery handoff can cross providers. Keep user requests and durable
	// task artifacts, but omit agent text and tool output from the failed
	// attempt because they can contain untrusted provider diagnostics.
	input.Conversation = ""
	input.ToolSummary = ""
	input.FailureReason = "The previous agent attempt failed."
}

func (s *Service) addDynamicTaskMetadata(ctx context.Context, task *v1.Task, input *dynamicruntime.ContinuationInput) error {
	dbTask, err := s.repo.GetTask(ctx, task.ID)
	if err != nil {
		return fmt.Errorf("load task for dynamic continuation: %w", err)
	}
	if dbTask != nil {
		input.WorkflowStep = dbTask.WorkflowStepID
	}
	return nil
}

func (s *Service) addDynamicConversation(ctx context.Context, sessionID string, input *dynamicruntime.ContinuationInput) error {
	messages, err := s.repo.ListMessages(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("load conversation for dynamic continuation: %w", err)
	}
	held, err := s.queuedTranscriptMessageIDs(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("load queue ownership for dynamic continuation: %w", err)
	}
	conversation := make([]string, 0, len(messages))
	toolSummary := make([]string, 0)
	for _, message := range messages {
		if message == nil || strings.TrimSpace(message.Content) == "" {
			continue
		}
		content := strings.TrimSpace(message.Content)
		if message.AuthorType == models.MessageAuthorUser {
			if _, queued := held[message.ID]; queued {
				continue
			}
			input.UserMessages = append(input.UserMessages, content)
			continue
		}
		switch message.Type {
		case models.MessageTypeToolCall, models.MessageTypeToolEdit,
			models.MessageTypeToolRead, models.MessageTypeToolExecute:
			toolSummary = append(toolSummary, string(message.Type)+": "+content)
		default:
			conversation = append(conversation, string(message.AuthorType)+": "+content)
		}
	}
	input.Conversation = strings.Join(conversation, "\n")
	input.ToolSummary = strings.Join(toolSummary, "\n")
	return nil
}

func (s *Service) addDynamicPlan(ctx context.Context, taskID string, input *dynamicruntime.ContinuationInput) error {
	plan, err := s.repo.GetTaskPlan(ctx, taskID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("load plan for dynamic continuation: %w", err)
	}
	if plan == nil {
		return nil
	}

	composed := strings.TrimSpace(plan.Title + "\n" + plan.Content)
	// ContainTags is not called here: PlanSummary lands in the plain-text
	// continuation package (ContinuationPrompt), not in a <kandev-system>
	// block. If that ever changes, add ContainTags(composed) before Reduce.
	reducedPlan, reduced, omitted := planinjection.Reduce(composed, planinjection.DynamicBudget)
	input.PlanSummary = reducedPlan
	if reduced {
		s.logger.Info("reducing dynamic continuation plan",
			zap.String("site", "dynamic_continuation"),
			zap.String("task_id", taskID),
			zap.Int("plan_input_bytes", len(composed)),
			zap.Int("plan_output_bytes", len(reducedPlan)),
			zap.Int("plan_sections_omitted", omitted),
		)
	}
	return nil
}

func dynamicRepositorySummary(task *v1.Task) string {
	type summaryEntry struct {
		position int
		text     string
	}
	entries := make([]summaryEntry, 0, len(task.Repositories)+len(task.WorkspaceFolders))
	for _, repository := range task.Repositories {
		entries = append(entries, summaryEntry{
			position: repository.Position,
			text:     repository.RepositoryID + " @ " + repository.BaseBranch,
		})
	}
	for _, folder := range task.WorkspaceFolders {
		entries = append(entries, summaryEntry{
			position: folder.Position,
			text:     "folder: " + folder.DisplayName + " @ " + folder.LocalPath,
		})
	}
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].position < entries[j].position
	})
	summary := make([]string, 0, len(entries))
	for _, entry := range entries {
		summary = append(summary, entry.text)
	}
	return strings.Join(summary, "\n")
}

func (s *Service) dynamicLaunchDecision(
	ctx context.Context,
	session *models.TaskSession,
) (dynamicruntime.RouteDecision, bool, error) {
	decision := dynamicruntime.RouteDecision{
		SessionID:          session.ID,
		LogicalProfileID:   session.AgentProfileID,
		ExecutionProfileID: session.ExecutionProfileID,
		Generation:         session.RouteGeneration,
		Reason:             session.RouteReason,
	}
	dynamic := decision.Generation > 0 && decision.ExecutionProfileID != ""
	if s.profileExecutionResolver != nil && !s.profileExecutionResolver.Enabled() && session.RouteGeneration == 0 {
		return decision, false, nil
	}
	loader, ok := s.repo.(dynamicRouteStateLoader)
	if !ok {
		return decision, dynamic, nil
	}
	state, err := loader.LoadRouteState(ctx, session.ID)
	if err != nil {
		return dynamicruntime.RouteDecision{}, false, err
	}
	if state == nil || state.LogicalProfileID != session.AgentProfileID || state.Generation <= 0 {
		return decision, dynamic, nil
	}
	if state.ExecutionProfileID == "" {
		if state.Status != dynamicRouteStatusWaiting {
			return dynamicruntime.RouteDecision{}, false, &dynamicruntime.NoEligibleCandidateError{
				SessionID: session.ID, LogicalProfile: session.AgentProfileID,
				Generation: state.Generation,
			}
		}
		resolved, err := s.profileExecutionResolver.Resolve(
			ctx, session.ID, session.AgentProfileID, state.Generation, "",
		)
		if err != nil {
			return dynamicruntime.RouteDecision{}, false, err
		}
		decision = resolved.Decision
		if err := s.persistDynamicLaunchDecision(ctx, session.ID, decision); err != nil {
			return dynamicruntime.RouteDecision{}, false, fmt.Errorf("persist dynamic route attribution: %w", err)
		}
		return decision, true, nil
	}
	resolved, err := s.profileExecutionResolver.ResolveExisting(
		ctx, session.ID, session.AgentProfileID, state.ExecutionProfileID,
		state.Generation, state.ProfileVersion, "durable_route_state",
	)
	if err != nil {
		return dynamicruntime.RouteDecision{}, false, err
	}
	if session.ExecutionProfileID == resolved.ExecutionProfileID &&
		session.RouteGeneration == resolved.Generation {
		return resolved.Decision, true, nil
	}
	previousExecutionProfileID := session.ExecutionProfileID
	expectedState, expectedUpdatedAt := session.State, session.UpdatedAt
	applyResolvedExecution(session, resolved)
	if err := s.persistDynamicRouteProjection(
		ctx, session, previousExecutionProfileID, expectedState, expectedUpdatedAt,
	); err != nil {
		return dynamicruntime.RouteDecision{}, false, fmt.Errorf("persist dynamic route attribution: %w", err)
	}
	return resolved.Decision, true, nil
}

// routeDynamicAgentFailure applies the configured action for a classified
// task failure. It is intentionally limited to dynamic sessions and provider
// errors that explicitly allow fallback; user/runtime errors keep the normal
// recovery surface.
func (s *Service) routeDynamicAgentFailure(
	ctx context.Context,
	data watcher.AgentEventData,
	classified *routingerr.Error,
) bool {
	result := s.routeDynamicAgentFailureWithEvidence(ctx, data, classified, nil, false)
	return result.handled && !result.manualRecovery
}

type dynamicFailureRouteResult struct {
	midTurnHandoff <-chan bool
	handled        bool
	manualRecovery bool
}

func dynamicFailureRecoveryResult(handled bool, decision dynamicruntime.RouteDecision) dynamicFailureRouteResult {
	return dynamicFailureRouteResult{
		handled: handled, manualRecovery: handled && decision.Status == dynamicRouteStatusActionRequired,
	}
}

type unclassifiedFallbackLaunchClaim struct {
	decision    dynamicruntime.RouteDecision
	evidence    dynamicruntime.UnclassifiedFailureEvidence
	launchError error
}

func (s *Service) routeDynamicAgentFailureWithEvidence(
	ctx context.Context,
	data watcher.AgentEventData,
	classified *routingerr.Error,
	startupEvidence *dynamicruntime.UnclassifiedFailureEvidence,
	guardHeld bool,
) dynamicFailureRouteResult {
	unclassified := classified != nil && routingerr.ClassForCode(classified.Code) == routingerr.ClassUnclassified
	// The hold precedes every check that decides whether this failure may
	// route: a cancelled turn or a predecessor still serving the session must
	// hold its restricted profile even though its failure cannot advance the
	// current route.
	s.holdBlockedAccount(ctx, data, classified)
	if !guardHeld && data.SessionID != "" {
		lock, release := s.acquireCancelInFlightGuard(data.SessionID)
		lock.Lock()
		defer func() {
			lock.Unlock()
			release()
		}()
		if s.isCancelInFlight(data.SessionID) {
			return dynamicFailureRouteResult{}
		}
	}
	data = s.withDynamicAttemptEvidence(data)
	if !s.flushPendingDynamicStreakReset(ctx, data.SessionID, &data) {
		// A classified current attempt clears this same policy streak in
		// prepareDynamicFailureEvidence. It should not lose fallback while a
		// previous completion's equivalent reset is still finishing.
		if _, pending := s.pendingDynamicStreakResets.Load(data.SessionID); pending &&
			!s.currentClassifiedDynamicFailure(data, classified) {
			return dynamicFailureRouteResult{}
		}
	}
	// A fixed profile has no route to advance, but its classified failure
	// still records the resource circuit that gates its next dispatch.
	s.recordFixedProfileFailure(ctx, data, classified)
	session, ok := s.dynamicFailureSession(ctx, data)
	if !ok {
		return dynamicFailureRouteResult{}
	}
	reason := "dynamic_recovery_declined"
	if classified != nil {
		reason = string(classified.Code)
	}
	// The route already holds a claimed generation the moment
	// dynamicFailureSession succeeds. Every return below is a decline, so the
	// deferred guard covers every early return uniformly (including any added
	// later) instead of relying on each branch to remember its own
	// transition. `generation` is updated in place once RouteAfterFailure
	// claims a new one so the guard marks the generation actually holding the
	// failed attempt, not the one this call started from. The guard is safe
	// to arm this early even for a failure the classifier forbids fallback
	// for: markDynamicRouteActionRequired only transitions a route that is
	// still "starting" or "retrying", so it is a no-op once this generation's
	// launch has already reached "active" (an ordinary runtime failure on a
	// healthy session), and only fires for a route genuinely stranded
	// mid-launch.
	generation := session.RouteGeneration
	// Registered before the action_required guard so it runs after it and
	// sees the route's final recovery state.
	defer s.scheduleFailedRouteAutoRetryAfterFailure(ctx, session.ID, session.ExecutionProfileID, data.TurnID, classified)
	handled := false
	defer func() {
		if !handled {
			s.markDynamicRouteActionRequired(ctx, session.ID, generation, reason)
		}
	}()
	if classified == nil {
		return dynamicFailureRouteResult{}
	}
	evidence, eligible := s.prepareDynamicFailureEvidence(ctx, data, session, classified, startupEvidence, unclassified)
	if !eligible {
		s.recordIneligibleFailureCircuit(ctx, session, classified)
		if !unclassified {
			// The decline stands; an opted-in dynamic profile only queues one
			// automatic Try next for after this turn settles.
			return dynamicFailureRouteResult{midTurnHandoff: s.scheduleMidTurnProviderFailover(ctx, data, session, classified)}
		}
		return dynamicFailureRouteResult{}
	}
	data.ExecutionProfileID = session.ExecutionProfileID
	classified = s.refineKeywordFailure(ctx, data, classified)
	conductor := s.profileExecutionResolver.NewConductor(nil)
	task, err := s.scheduler.GetTask(ctx, data.TaskID)
	if err != nil {
		return dynamicFailureRouteResult{}
	}
	decision, continuationInput, err := s.routeDynamicFailureDecision(
		ctx, session, task, conductor, classified, evidence, unclassified,
	)
	if decision.Generation > 0 {
		generation = decision.Generation
	}
	if err != nil {
		handled = s.persistPendingDynamicRecovery(ctx, session, decision, err)
		return dynamicFailureRecoveryResult(handled, decision)
	}
	var launchClaim *unclassifiedFallbackLaunchClaim
	if unclassified {
		launchClaim = &unclassifiedFallbackLaunchClaim{decision: decision, evidence: evidence}
	}
	handled = s.launchDynamicSuccessorAfterFailure(ctx, data, session, conductor, decision, continuationInput, launchClaim)
	return dynamicFailureRouteResult{handled: handled}
}

func (s *Service) currentClassifiedDynamicFailure(
	data watcher.AgentEventData,
	classified *routingerr.Error,
) bool {
	return classified != nil && routingerr.ClassForCode(classified.Code) != routingerr.ClassUnclassified &&
		data.DynamicRouteAttempt && data.EvidenceKnown &&
		data.AgentExecutionID != "" && data.PromptGeneration != 0 && s.currentDynamicPromptAttempt(
		data.SessionID, data.AgentExecutionID, data.PromptGeneration,
	)
}

// holdBlockedAccount holds the execution profile whose provider account was
// restricted, whether or not this failure is routed. The hold only keeps that
// profile out of later selections; it never replays or advances this turn, so
// output and effect safety still decide what happens to the failed attempt.
// The failed execution's own profile is held; the route's current profile is
// used only when the failure carries the route's current execution.
func (s *Service) holdBlockedAccount(
	ctx context.Context,
	data watcher.AgentEventData,
	classified *routingerr.Error,
) {
	if classified == nil || !routingerr.HoldsUntilRelease(classified.Code) || s.profileExecutionResolver == nil {
		return
	}
	profileID := data.ExecutionProfileID
	if profileID == "" && data.SessionID != "" && data.AgentExecutionID != "" {
		session, err := s.repo.GetTaskSession(ctx, data.SessionID)
		if err == nil && session != nil && session.AgentExecutionID == data.AgentExecutionID {
			profileID = session.ExecutionProfileID
		}
	}
	if err := s.profileExecutionResolver.HoldAccountBlock(profileID, classified.Code); err != nil {
		// The hold already applies in memory; the registry keeps the save
		// pending and retries it on the next circuit change.
		s.logger.Warn("account-block hold is not yet durable",
			zap.String("session_id", data.SessionID),
			zap.String("execution_profile_id", profileID), zap.Error(err))
	}
}

func (s *Service) routeDynamicFailureDecision(
	ctx context.Context,
	session *models.TaskSession,
	task *v1.Task,
	conductor *dynamicruntime.Conductor,
	classified *routingerr.Error,
	evidence dynamicruntime.UnclassifiedFailureEvidence,
	unclassified bool,
) (dynamicruntime.RouteDecision, dynamicruntime.ContinuationInput, error) {
	var decision dynamicruntime.RouteDecision
	var continuationInput dynamicruntime.ContinuationInput
	var err error
	if unclassified {
		decision, err = conductor.RouteAfterUnclassifiedFailure(
			ctx, session.ID, session.AgentProfileID, session.ExecutionProfileID,
			session.RouteGeneration, classified, evidence,
		)
	} else {
		continuationInput, err = s.buildDynamicContinuation(
			ctx, task, session.ID, "", "The previous agent attempt failed.",
		)
		limitDynamicRecoveryContext(&continuationInput)
		if err == nil {
			decision, err = conductor.RouteAfterFailure(
				ctx, session.ID, session.AgentProfileID, session.ExecutionProfileID,
				session.RouteGeneration, classified,
			)
		}
	}
	if err != nil || !unclassified {
		return decision, continuationInput, err
	}
	continuationInput, err = s.buildDynamicContinuation(
		ctx, task, session.ID, "", "The previous agent attempt failed.",
	)
	limitDynamicRecoveryContext(&continuationInput)
	return decision, continuationInput, err
}

func (s *Service) prepareDynamicFailureEvidence(
	ctx context.Context,
	data watcher.AgentEventData,
	session *models.TaskSession,
	classified *routingerr.Error,
	startupEvidence *dynamicruntime.UnclassifiedFailureEvidence,
	unclassified bool,
) (dynamicruntime.UnclassifiedFailureEvidence, bool) {
	if unclassified {
		return s.prepareUnclassifiedFailureEvidence(ctx, data, session, classified, startupEvidence)
	}
	if classified != nil && classified.Code == routingerr.CodeModelUnavailable &&
		classified.Phase == routingerr.PhaseSessionInit && startupEvidence != nil {
		return *startupEvidence, classifiedStartupModelFailureSafe(classified, startupEvidence)
	}
	if !s.clearStreakAfterCurrentClassifiedFailure(ctx, data, session) {
		return dynamicruntime.UnclassifiedFailureEvidence{}, false
	}
	return dynamicruntime.UnclassifiedFailureEvidence{}, classified.FallbackAllowed && dynamicPreResultSafe(data)
}

func (s *Service) prepareUnclassifiedFailureEvidence(
	ctx context.Context,
	data watcher.AgentEventData,
	session *models.TaskSession,
	classified *routingerr.Error,
	startupEvidence *dynamicruntime.UnclassifiedFailureEvidence,
) (dynamicruntime.UnclassifiedFailureEvidence, bool) {
	evidence := s.unclassifiedFailureRouteEvidence(ctx, data, session, startupEvidence)
	if !evidence.TaskScope || !evidence.CurrentAttempt {
		return dynamicruntime.UnclassifiedFailureEvidence{}, false
	}
	if classified.Code == routingerr.CodeUnknownProvider || classified.Code == routingerr.CodeAgentRuntime {
		return evidence, true
	}
	if err := s.profileExecutionResolver.ClearUnclassifiedStreak(
		ctx, session.ID, session.RouteGeneration, session.ExecutionProfileID,
	); err != nil {
		s.logger.Warn("failed to reset unclassified route streak after an ineligible unknown failure",
			zap.String("session_id", session.ID), zap.Error(err))
	}
	return dynamicruntime.UnclassifiedFailureEvidence{}, false
}

func (s *Service) unclassifiedFailureRouteEvidence(
	ctx context.Context,
	data watcher.AgentEventData,
	session *models.TaskSession,
	startupEvidence *dynamicruntime.UnclassifiedFailureEvidence,
) dynamicruntime.UnclassifiedFailureEvidence {
	if startupEvidence != nil {
		return *startupEvidence
	}
	return s.unclassifiedPromptEvidence(ctx, data, session)
}

func (s *Service) clearStreakAfterCurrentClassifiedFailure(
	ctx context.Context,
	data watcher.AgentEventData,
	session *models.TaskSession,
) bool {
	current := data.DynamicRouteAttempt && data.EvidenceKnown && data.AgentExecutionID != "" &&
		data.PromptGeneration != 0 && s.currentDynamicPromptAttempt(
		data.SessionID, data.AgentExecutionID, data.PromptGeneration,
	)
	if !current {
		return true
	}
	if err := s.profileExecutionResolver.ClearUnclassifiedStreak(
		ctx, session.ID, session.RouteGeneration, session.ExecutionProfileID,
	); err != nil {
		s.logger.Warn("failed to reset unclassified route streak after classified failure",
			zap.String("session_id", session.ID), zap.Error(err))
		return false
	}
	s.deletePendingDynamicStreakReset(data.SessionID)
	return true
}

func (s *Service) persistPendingDynamicRecovery(
	ctx context.Context,
	session *models.TaskSession,
	decision dynamicruntime.RouteDecision,
	err error,
) bool {
	if !errors.Is(err, dynamicruntime.ErrRecoveryPending) {
		return false
	}
	oldState := session.State
	// The evaluator durably owns the retry/reset deadline. Keep the logical
	// session available for the authoritative recovery surface; no successor
	// launch is allowed until a due/manual action claims the same generation.
	session.RouteState = decision.Status
	session.RouteReason = decision.Reason
	applyDynamicRouteDecisionProjection(session, decision)
	session.State = models.TaskSessionStateWaitingForInput
	session.DownstreamACPSessionID = ""
	if updateErr := s.repo.UpdateTaskSession(ctx, session); updateErr != nil {
		s.logger.Warn("failed to persist pending dynamic recovery",
			zap.String("session_id", session.ID), zap.Error(updateErr))
		return false
	}
	s.publishTaskSessionStateChanged(ctx, session.TaskID, session.ID, oldState, session.State, session.ErrorMessage, &session.UpdatedAt, session)
	s.publishRouteWaitingEvent(ctx, session)
	s.schedulePersistedDynamicRecovery(ctx, session.ID, decision.Generation)
	return true
}

func (s *Service) schedulePersistedDynamicRecovery(ctx context.Context, sessionID string, generation int64) {
	loader, ok := s.repo.(dynamicRouteStateLoader)
	if !ok {
		return
	}
	state, err := loader.LoadRouteState(ctx, sessionID)
	if err != nil || state == nil {
		return
	}
	s.scheduleDynamicPolicyRecovery(sessionID, generation, state.PolicyStateJSON)
}

func (s *Service) launchDynamicSuccessorAfterFailure(
	ctx context.Context,
	data watcher.AgentEventData,
	session *models.TaskSession,
	conductor *dynamicruntime.Conductor,
	decision dynamicruntime.RouteDecision,
	continuationInput dynamicruntime.ContinuationInput,
	launchClaim *unclassifiedFallbackLaunchClaim,
) bool {
	continuation, err := conductor.BuildContinuation(ctx, continuationInput)
	if err != nil {
		return false
	}
	if err := conductor.PersistContinuation(ctx, decision, continuation); err != nil {
		return false
	}
	next, err := s.profileExecutionResolver.ResolveExisting(
		ctx, session.ID, session.AgentProfileID, decision.ExecutionProfileID,
		decision.Generation, decision.ProfileVersion, decision.Reason,
	)
	if err != nil || next.ExecutionProfileID == "" {
		return false
	}
	if err := s.persistDynamicLaunchDecision(ctx, session.ID, next.Decision); err != nil {
		s.logger.Warn("failed to persist dynamic fallback attribution",
			zap.String("session_id", session.ID), zap.Error(err))
		return false
	}
	return s.launchDynamicSuccessorDetachedWithClaim(ctx, data, next.ExecutionProfileID, launchClaim)
}

// launchDynamicSuccessorDetached runs the predecessor stop and successor
// launch outside the agent.failed dispatch that decided the route.
//
// The failure event is published synchronously by the lifecycle completion
// handler while it still holds the execution's prompt lifecycle lock, and the
// in-memory event bus delivers it on the publisher's goroutine. Stopping the
// predecessor from that goroutine publishes agent.stopped for the same
// execution, which needs the same lock to snapshot the prompt turn: the
// dispatch deadlocks, the successor never starts, and the session stays
// RUNNING without a process. Leaving the dispatch first lets the completion
// handler release the lock before the stop runs.
// The worker runs under the service-owned dynamicSuccessorCtx rather than
// context.WithoutCancel(ctx): the launch must survive the dispatch that
// scheduled it, but it must not outlive Stop and keep mutating session state
// after shutdown has begun. Returning false means no worker was scheduled, so
// the caller falls through to the ordinary terminal-failure path instead of
// reporting a route that will never be taken.
func (s *Service) launchDynamicSuccessorDetached(
	_ context.Context,
	data watcher.AgentEventData,
	executionProfileID string,
) bool {
	return s.launchDynamicSuccessorDetachedWithClaim(context.Background(), data, executionProfileID, nil)
}

func (s *Service) launchDynamicSuccessorDetachedWithClaim(
	_ context.Context,
	data watcher.AgentEventData,
	executionProfileID string,
	claim *unclassifiedFallbackLaunchClaim,
) bool {
	s.dynamicSuccessorMu.Lock()
	if s.dynamicSuccessorStopped {
		s.dynamicSuccessorMu.Unlock()
		s.logger.Warn("dynamic successor launch skipped; service is stopping",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("execution_profile_id", executionProfileID))
		return false
	}
	if s.dynamicSuccessorCtx == nil {
		s.dynamicSuccessorCtx, s.dynamicSuccessorCancel = context.WithCancel(context.Background())
	}
	workerCtx := s.dynamicSuccessorCtx
	s.dynamicSuccessorWorkers.Add(1)
	s.dynamicSuccessorMu.Unlock()
	go func() {
		defer s.dynamicSuccessorWorkers.Done()
		launchCtx, cancel := context.WithTimeout(workerCtx, dynamicSuccessorDetachedTimeout)
		defer cancel()
		s.runDetachedDynamicSuccessorLaunchWithClaim(launchCtx, data, executionProfileID, claim)
	}()
	return true
}

// runDetachedDynamicSuccessorLaunch serializes with the session's cancel guard
// like every other session-backed failure decision, then launches the
// successor. A launch that cannot complete falls back to the ordinary
// recoverable-failure surface instead of leaving the session RUNNING. A
// ceiling deferral is different: the durable replay record owns the retry, so
// the automation run must remain open until that replay either succeeds or
// fails for a non-ceiling reason.
func (s *Service) runDetachedDynamicSuccessorLaunch(
	ctx context.Context,
	data watcher.AgentEventData,
	executionProfileID string,
) {
	s.runDetachedDynamicSuccessorLaunchWithClaim(ctx, data, executionProfileID, nil)
}

func (s *Service) runDetachedDynamicSuccessorLaunchWithClaim(
	ctx context.Context,
	data watcher.AgentEventData,
	executionProfileID string,
	claim *unclassifiedFallbackLaunchClaim,
) {
	lock, release := s.acquireCancelInFlightGuard(data.SessionID)
	defer release()
	lock.Lock()
	defer lock.Unlock()
	if ctx.Err() != nil {
		s.logger.Warn("dynamic successor launch abandoned before validation",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("execution_profile_id", executionProfileID),
			zap.Error(ctx.Err()))
		return
	}
	// A coordinator stop can win the guard between the route decision and this
	// goroutine: it persists the session as cancelled and releases the guard
	// before the launch acquires it. Relaunching from the stale event would
	// reset that session back to CREATED and resurrect work after an
	// acknowledged stop, so re-read the current state under the guard and
	// abort unless the session is still nonterminal and still owns this
	// execution.
	if drop, _ := s.shouldDropSessionFailure(ctx, data, "dynamic.successor.detached", true); drop {
		s.logger.Debug("dropping detached dynamic successor launch for stale session",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("agent_execution_id", data.AgentExecutionID),
			zap.String("execution_profile_id", executionProfileID))
		return
	}
	if ctx.Err() != nil {
		s.logger.Warn("dynamic successor launch abandoned before start",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("execution_profile_id", executionProfileID),
			zap.Error(ctx.Err()))
		return
	}
	ctx = withUnclassifiedFallbackLaunchClaim(ctx, claim)
	ctx = withCancelInFlightGuardHeldForSession(ctx, data.SessionID)
	// Resume-attempt contexts clear general guard ownership, but this worker
	// keeps the session guard until its synchronous replacement claim completes.
	ctx = withExecutionReplacementStopOwnerGuardHeldForSession(ctx, data.SessionID)
	outcome, launchErr := s.relaunchDynamicTaskAfterFailureOutcomeWithBinding(
		ctx, data, executionProfileID, launchOriginAutomatic, ceilingEntryBindingFromContext(ctx),
	)
	switch outcome {
	case dynamicRelaunchSucceeded:
		return
	case dynamicRelaunchDeferred:
		s.logger.Debug("dynamic successor launch deferred by session ceiling",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("execution_profile_id", executionProfileID))
		return
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		s.logger.Warn("dynamic successor launch abandoned after cancellation",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("execution_profile_id", executionProfileID),
			zap.Error(ctx.Err()))
		return
	}
	if claim != nil && unclassifiedWorkflowContextRejection(claim.launchError) {
		s.settleDetachedUnclassifiedWorkflowRejection(context.WithoutCancel(ctx), data, claim)
		return
	}
	s.logger.Warn("dynamic successor launch failed; surfacing recoverable failure",
		zap.String("task_id", data.TaskID),
		zap.String("session_id", data.SessionID),
		zap.String("agent_execution_id", data.AgentExecutionID),
		zap.String("execution_profile_id", executionProfileID),
		zap.Error(launchErr))
	s.settleDetachedDynamicSuccessorFailure(context.WithoutCancel(ctx), data, executionProfileID)
}

func unclassifiedWorkflowContextRejection(err error) bool {
	return errors.Is(err, dynamicruntime.ErrUnclassifiedWorkflowContextUnavailable) ||
		errors.Is(err, dynamicruntime.ErrUnclassifiedWorkflowContextChanged)
}

func (s *Service) settleDetachedUnclassifiedWorkflowRejection(
	failureCtx context.Context,
	data watcher.AgentEventData,
	claim *unclassifiedFallbackLaunchClaim,
) {
	if claim == nil {
		return
	}
	state, err := s.repo.GetTaskSession(failureCtx, data.SessionID)
	if err != nil || state == nil || state.RouteGeneration != claim.decision.Generation ||
		state.RouteState != dynamicRouteStatusActionRequired {
		return
	}
	if err := s.profileExecutionResolver.ClearUnclassifiedStreak(
		failureCtx, data.SessionID, claim.decision.Generation, claim.decision.ExecutionProfileID,
	); err != nil && !errors.Is(err, dynamicruntime.ErrStaleGeneration) {
		s.logger.Warn("failed to clear unclassified streak after workflow-context rejection",
			zap.String("session_id", data.SessionID), zap.Error(err))
	}
	s.retireExecutionActivityAndPublish(failureCtx, data.TaskID, data.SessionID, data.AgentExecutionID)
	errMsg := data.ErrorMessage
	if errMsg == "" {
		errMsg = "workflow context was rejected before dynamic successor launch"
	}
	s.finalizeAutomationRun(failureCtx, data.TaskID, false, errMsg)
	data.ErrorMessage = errMsg
	// A workflow-context rejection is a user-owned recovery boundary, so do
	// not run the returned workflow trigger after settling the failed turn.
	_, notify, _ := s.settleRecoverableFailureLocked(failureCtx, data, agentruntime.StopReasonRecoverableAgentFailure)
	state, err = s.repo.GetTaskSession(failureCtx, data.SessionID)
	if err != nil || state == nil || state.RouteGeneration != claim.decision.Generation {
		return
	}
	oldState := state.State
	state.State = models.TaskSessionStateWaitingForInput
	state.DownstreamACPSessionID = ""
	state.RouteState = dynamicRouteStatusActionRequired
	state.RouteReason = "unclassified_workflow_context_changed"
	if errors.Is(claim.launchError, dynamicruntime.ErrUnclassifiedWorkflowContextUnavailable) {
		state.RouteReason = "unclassified_workflow_context_unavailable"
	}
	if err := s.repo.UpdateTaskSession(failureCtx, state); err != nil {
		s.logger.Warn("failed to preserve manual recovery after workflow-context rejection",
			zap.String("session_id", data.SessionID), zap.Error(err))
		return
	}
	s.publishTaskSessionStateChanged(
		failureCtx, state.TaskID, state.ID, oldState, state.State, state.ErrorMessage, &state.UpdatedAt, state,
	)
	if notify != nil {
		notify(failureCtx)
	}
}

func (s *Service) settleDetachedDynamicSuccessorFailure(
	failureCtx context.Context,
	data watcher.AgentEventData,
	executionProfileID string,
) {
	// The synchronous failure handler returned when the automatic route was
	// accepted. This worker therefore owns terminal cleanup whenever the
	// successor cannot start, including a workflow-context veto.
	s.retireExecutionActivityAndPublish(failureCtx, data.TaskID, data.SessionID, data.AgentExecutionID)
	errMsg := data.ErrorMessage
	if errMsg == "" {
		errMsg = "dynamic successor launch failed for " + executionProfileID
	}
	s.finalizeAutomationRun(failureCtx, data.TaskID, false, errMsg)
	if dispatch, _ := s.handleRecoverableFailureLockedState(failureCtx, data, agentruntime.StopReasonRecoverableAgentFailure); dispatch != nil {
		s.startAgentFailureRecovery(dispatch)
	}
}

func (s *Service) resetDynamicSuccessorWorkers() {
	s.dynamicSuccessorMu.Lock()
	defer s.dynamicSuccessorMu.Unlock()
	s.dynamicSuccessorStopped = false
	s.dynamicSuccessorCtx, s.dynamicSuccessorCancel = context.WithCancel(context.Background())
}

func (s *Service) stopDynamicSuccessorWorkers() {
	s.dynamicSuccessorMu.Lock()
	s.dynamicSuccessorStopped = true
	cancel := s.dynamicSuccessorCancel
	s.dynamicSuccessorMu.Unlock()
	if cancel != nil {
		cancel()
	}
	done := make(chan struct{})
	go func() {
		s.dynamicSuccessorWorkers.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(sendNowClaimRecoveryTimeout):
		s.logger.Warn("timed out waiting for dynamic successor workers during shutdown")
	}
}

// LaunchDynamicRouteAction completes a manual retry/try-next operation after
// the backend route-action handler has claimed the successor generation. It
// owns the predecessor shutdown, continuation persistence, successor launch,
// and final launch error surface so the UI never has to issue a second launch
// request. An unresolved recovery fence retains the selected generation for
// explicit session recovery instead of replaying the predecessor prompt.
func (s *Service) LaunchDynamicRouteAction(ctx context.Context, sessionID string) error {
	if automaticRouteActionFromContext(ctx) {
		return s.launchDynamicRouteAction(ctx, sessionID, launchOriginAutomatic)
	}
	return s.launchDynamicRouteAction(ctx, sessionID, launchOriginManual)
}

// LaunchDynamicRouteActionForRecovery is the unattended counterpart used by
// the policy recovery timer sweep: same successor-launch transaction, but the
// session was never routed by a human action in this call.
func (s *Service) LaunchDynamicRouteActionForRecovery(ctx context.Context, sessionID string) error {
	return s.launchDynamicRouteAction(ctx, sessionID, launchOriginAutomatic)
}

func (s *Service) launchDynamicRouteAction(ctx context.Context, sessionID string, origin launchOrigin) error {
	if s.profileExecutionResolver == nil || sessionID == "" {
		return errors.New("dynamic route action launch is not configured")
	}
	if !s.profileExecutionResolver.Enabled() {
		return agentruntime.ErrDynamicRoutingDisabled
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		if err != nil {
			return err
		}
		return errors.New("dynamic route action session not found")
	}
	if failedGeneration, automatic := automaticRouteActionGenerationFromContext(ctx); automatic {
		// The route selection is durable before this launch path is called. Record
		// its generation now so a fast successor failure cannot reset the chain
		// before the route-action handler returns.
		s.midTurnFailovers.recordSuccessor(sessionID, failedGeneration, session.RouteGeneration)
	}
	// The backend route-action handler has already claimed session.RouteGeneration
	// as "starting" before calling this. Every error return below leaves that
	// claim without an owner unless the deferred guard marks it action_required.
	succeeded := false
	defer func() {
		if !succeeded {
			s.markDynamicRouteActionRequired(ctx, sessionID, session.RouteGeneration, string(origin)+" dynamic route action failed")
		}
	}()
	if origin == launchOriginManual && isPendingRecoveryRouteClaim(session) {
		block, err := s.GetOpenSessionRecoveryBlock(ctx, sessionID)
		if err != nil {
			return err
		}
		if block != nil {
			// Selection is accepted, but the fence still owns prompt admission.
			// Keep the claim for explicit recovery without replaying old work.
			succeeded = true
			return nil
		}
	}
	task, err := s.scheduler.GetTask(ctx, session.TaskID)
	if err != nil {
		return err
	}
	reason := string(origin) + " dynamic route action"
	input, err := s.buildDynamicContinuation(ctx, task, sessionID, "", reason)
	if err != nil {
		return err
	}
	limitDynamicRecoveryContext(&input)
	conductor := s.profileExecutionResolver.NewConductor(nil)
	continuation, err := conductor.BuildContinuation(ctx, input)
	if err != nil {
		return err
	}
	decision := dynamicruntime.RouteDecision{
		SessionID:          session.ID,
		LogicalProfileID:   session.AgentProfileID,
		ExecutionProfileID: session.ExecutionProfileID,
		Generation:         session.RouteGeneration,
		Reason:             session.RouteReason,
	}
	if err := conductor.PersistContinuation(ctx, decision, continuation); err != nil {
		return err
	}
	data := watcher.AgentEventData{
		TaskID:             task.ID,
		SessionID:          session.ID,
		AgentExecutionID:   session.AgentExecutionID,
		AgentProfileID:     session.AgentProfileID,
		ExecutionProfileID: session.ExecutionProfileID,
		ErrorMessage:       reason,
	}
	outcome, launchErr := s.relaunchDynamicTaskAfterFailureOutcomeWithBinding(
		ctx, data, session.ExecutionProfileID, origin, ceilingEntryBindingFromContext(ctx),
	)
	if outcome == dynamicRelaunchDeferred {
		// The ceiling owns a durable deferred launch. Keep the claimed route
		// generation instead of marking it as a failed launch.
		succeeded = true
		return nil
	}
	if outcome != dynamicRelaunchSucceeded {
		s.logger.Warn("dynamic route action successor launch failed",
			zap.String("task_id", data.TaskID),
			zap.String("session_id", data.SessionID),
			zap.String("agent_execution_id", data.AgentExecutionID),
			zap.String("execution_profile_id", data.ExecutionProfileID),
			zap.Error(launchErr))
		return errors.New("dynamic route action successor launch failed")
	}
	succeeded = true
	return nil
}

func (s *Service) unclassifiedPromptEvidence(
	ctx context.Context,
	data watcher.AgentEventData,
	session *models.TaskSession,
) dynamicruntime.UnclassifiedFailureEvidence {
	currentAttempt := data.EvidenceKnown && data.AgentExecutionID != "" &&
		data.PromptGeneration != 0 && s.currentDynamicPromptAttempt(
		data.SessionID, data.AgentExecutionID, data.PromptGeneration,
	)
	providerID, diagnostic, complete := "", "", false
	if providerError := data.ProviderError; providerError != nil {
		providerID = providerError.ProviderID
		diagnostic = providerError.Message
		complete = providerError.Valid() && providerError.DiagnosticIdentityComplete &&
			completeProviderDiagnosticSource(providerError.Source)
	}
	return s.unclassifiedFailureEvidence(
		ctx, data, session, currentAttempt, dynamicruntime.UnclassifiedOriginTerminalProvider,
		routingerr.PhasePromptSend, promptUnclassifiedAttemptID(data), providerID, diagnostic, complete,
		data.EvidenceKnown, data.OutputObserved, data.EffectObserved,
	)
}

func (s *Service) unclassifiedStartupEvidence(
	ctx context.Context,
	data watcher.AgentEventData,
	session *models.TaskSession,
	attempt dynamicStartupAttempt,
	startup *routingerr.AgentStartupFailure,
) dynamicruntime.UnclassifiedFailureEvidence {
	phase, providerID, diagnostic := routingerr.Phase(""), "", ""
	diagnosticComplete := false
	if startup != nil {
		phase, providerID, diagnostic = startup.Phase, startup.ProviderID, startup.Diagnostic
		diagnosticComplete = startup.DiagnosticIdentityComplete &&
			completeProviderDiagnosticSource(startup.DiagnosticSource) &&
			streams.IsCompleteProviderDiagnostic(startup.Diagnostic)
	}
	return s.unclassifiedFailureEvidence(
		ctx, data, session, startup != nil && startup.Cause != nil && session != nil && attempt.ID != "" &&
			attempt.SessionID == data.SessionID && attempt.Generation == session.RouteGeneration &&
			attempt.LogicalProfileID == session.AgentProfileID &&
			attempt.ExecutionProfileID == session.ExecutionProfileID,
		dynamicruntime.UnclassifiedOriginAgentStartup,
		phase, attempt.ID, providerID, diagnostic, diagnosticComplete, true, false, false,
	)
}

func (s *Service) unclassifiedFailureEvidence(
	ctx context.Context,
	data watcher.AgentEventData,
	session *models.TaskSession,
	currentAttempt bool,
	origin dynamicruntime.UnclassifiedFailureOrigin,
	phase routingerr.Phase,
	attemptID, providerID, diagnostic string,
	diagnosticComplete, evidenceKnown, outputObserved, effectObserved bool,
) dynamicruntime.UnclassifiedFailureEvidence {
	evidence := dynamicruntime.UnclassifiedFailureEvidence{
		SessionID: data.SessionID, AttemptID: attemptID, Origin: origin,
		Phase: phase, ProviderID: providerID, DiagnosticText: diagnostic,
		DiagnosticComplete: diagnosticComplete, CurrentAttempt: currentAttempt,
		EvidenceKnown: evidenceKnown, OutputObserved: outputObserved, EffectObserved: effectObserved,
	}
	task, ok := s.unclassifiedFailureTask(ctx, data, session)
	if !ok {
		return evidence
	}
	evidence.TaskScope = true
	evidence.TaskID = task.ID
	evidence.WorkflowID = task.WorkflowID
	evidence.SessionID = session.ID
	evidence.LogicalProfileID = session.AgentProfileID
	evidence.ExecutionProfileID = session.ExecutionProfileID
	evidence.RouteGeneration = session.RouteGeneration
	evidence.StepID = task.WorkflowStepID
	evidence.StepKnown, evidence.StepVeto, evidence.StepUpdatedAt = s.unclassifiedStepEvidence(ctx, task)
	return evidence
}

func (s *Service) unclassifiedFailureTask(
	ctx context.Context,
	data watcher.AgentEventData,
	session *models.TaskSession,
) (*models.Task, bool) {
	if session == nil || s.repo == nil || data.TaskID == "" || data.OwnerKind != queueStatusScopeTask {
		return nil, false
	}
	task, err := s.repo.GetTask(ctx, data.TaskID)
	if err != nil || task == nil || task.ID == "" || task.ID != session.TaskID || task.ID != data.TaskID || task.IsFromOffice {
		return nil, false
	}
	return task, true
}

func (s *Service) unclassifiedStepEvidence(
	ctx context.Context,
	task *models.Task,
) (known, veto bool, updatedAt time.Time) {
	if task.WorkflowStepID == "" {
		return true, false, time.Time{}
	}
	if s.workflowStepGetter == nil {
		return false, false, time.Time{}
	}
	step, err := s.workflowStepGetter.GetStep(ctx, task.WorkflowStepID)
	if err != nil || step == nil || step.ID != task.WorkflowStepID ||
		(task.WorkflowID != "" && step.WorkflowID != task.WorkflowID) {
		return false, false, time.Time{}
	}
	return true, step.DisableUnclassifiedFallback, step.UpdatedAt
}

func (s *Service) currentDynamicPromptAttempt(sessionID, executionID string, promptGeneration uint64) bool {
	evidence, ok := s.promptAttemptForSession(sessionID)
	if !ok {
		return false
	}
	evidence.mu.Lock()
	defer evidence.mu.Unlock()
	return evidence.dynamic && evidence.evidenceKnown &&
		evidence.executionID == executionID && evidence.promptGeneration == promptGeneration
}

func completeProviderDiagnosticSource(source string) bool {
	switch source {
	case streams.ProviderErrorSourceOpenCodeStderr, streams.ProviderErrorSourceOpenCodeACP,
		streams.ProviderErrorSourceACPPrompt:
		return true
	default:
		return false
	}
}

func promptUnclassifiedAttemptID(data watcher.AgentEventData) string {
	if data.AgentExecutionID == "" || data.PromptGeneration == 0 {
		return ""
	}
	return fmt.Sprintf("prompt:%s:%d", data.AgentExecutionID, data.PromptGeneration)
}

type dynamicRelaunchOutcome uint8

type dynamicRelaunchLaunchMode uint8

const (
	dynamicRelaunchLaunchModePrepared dynamicRelaunchLaunchMode = iota
	dynamicRelaunchLaunchModeCreated
	dynamicRelaunchLaunchModePrompt
)

const (
	dynamicRelaunchFailed dynamicRelaunchOutcome = iota
	dynamicRelaunchDeferred
	dynamicRelaunchSucceeded
	dynamicRelaunchSuperseded
	dynamicRelaunchPermanentlyFailed
)

// relaunchDynamicTaskAfterFailure preserves the historical boolean API for
// synchronous route actions. Callers that own terminalization use the richer
// outcome so a durable ceiling deferral is not mistaken for a failed launch.
func (s *Service) relaunchDynamicTaskAfterFailure(
	ctx context.Context,
	data watcher.AgentEventData,
	executionProfileID string,
	origin launchOrigin,
) bool {
	return s.relaunchDynamicTaskAfterFailureOutcome(ctx, data, executionProfileID, origin) == dynamicRelaunchSucceeded
}

func (s *Service) relaunchDynamicTaskAfterFailureOutcome(
	ctx context.Context,
	data watcher.AgentEventData,
	executionProfileID string,
	origin launchOrigin,
) (outcome dynamicRelaunchOutcome) {
	outcome, _ = s.relaunchDynamicTaskAfterFailureOutcomeWithBinding(ctx, data, executionProfileID, origin, ceilingEntryBindingFromContext(ctx))
	return outcome
}

//nolint:cyclop // Dynamic relaunch keeps admission, failure recovery, and generation fencing in one boundary.
func (s *Service) relaunchDynamicTaskAfterFailureOutcomeWithBinding(
	ctx context.Context,
	data watcher.AgentEventData,
	executionProfileID string,
	origin launchOrigin,
	binding *models.CeilingWorkflowEntryBinding,
	routeReasonOverrides ...string,
) (outcome dynamicRelaunchOutcome, launchErr error) {
	if admittedCtx, releaseAdmission, admitErr := s.acquireSessionLaunchAdmission(ctx, data.SessionID); admitErr != nil {
		return dynamicRelaunchFailed, admitErr
	} else {
		defer releaseAdmission()
		ctx = admittedCtx
	}
	if binding != nil {
		if err := s.validateClaimedCeilingBinding(ctx, data.TaskID, binding); err != nil {
			if errors.Is(err, ErrCeilingLaunchSuperseded) {
				return dynamicRelaunchSuperseded, err
			}
			return dynamicRelaunchFailed, err
		}
		ctx = withCeilingEntryBinding(ctx, binding)
	}
	routeReason := ""
	if len(routeReasonOverrides) > 0 {
		routeReason = routeReasonOverrides[0]
	} else if data.SessionID != "" {
		session, sessionErr := s.repo.GetTaskSession(ctx, data.SessionID)
		if sessionErr != nil {
			return dynamicRelaunchFailed, sessionErr
		}
		if session == nil {
			return dynamicRelaunchFailed, fmt.Errorf("dynamic relaunch session %s not found", data.SessionID)
		}
		routeReason = session.RouteReason
	}
	persistedTask, taskErr := s.repo.GetTask(ctx, data.TaskID)
	if taskErr == nil && persistedTask != nil {
		if persistedTask.State == v1.TaskStateCancelled {
			return dynamicRelaunchPermanentlyFailed, errors.New("dynamic relaunch is refused on a cancelled task")
		}
		if origin != launchOriginManual && routeReason != agentruntime.RouteReasonAutoProviderFailover &&
			persistedTask.State == v1.TaskStateCompleted {
			s.leaveCompletedDynamicRelaunchInManualRecovery(ctx, data.TaskID, data.SessionID)
			return dynamicRelaunchPermanentlyFailed, errors.New("dynamic relaunch is refused on a completed task")
		}
	}
	payload := seam5DynamicRelaunchPayloadWithBinding(data, executionProfileID, binding)
	payload[ceilingDynamicRouteReasonKey] = routeReason
	seam5Res, deferredLaunch, err := s.admitOrDeferSeam5WithBinding(ctx, data.TaskID, origin, payload, binding)
	if err != nil {
		s.logger.Zap().Error("could not persist a ceiling deferral; the dynamic relaunch could not be admitted or recorded",
			zap.String("task_id", data.TaskID), zap.String("session_id", data.SessionID), zap.Error(err))
		return dynamicRelaunchFailed, err
	}
	if deferredLaunch {
		return dynamicRelaunchDeferred, nil
	}
	defer seam5Res.releaseIfNotConsumed()
	s.recordManualOverrideIfAdmitted(ctx, data.TaskID, data.SessionID, seam5Res.manualOverride, seam5Res.population, seam5Res.populationKnown, seam5Res.ceiling)

	defer func() {
		if outcome == dynamicRelaunchSucceeded || s.profileExecutionResolver == nil || data.SessionID == "" {
			return
		}
		// This helper is used by both the synchronous route-failure path and
		// the detached successor worker. The caller's deferred guard covers
		// the former, but the detached path reports handled=true before the
		// worker completes, so this helper must settle the claimed generation
		// when the relaunch fails.
		markCtx := context.WithoutCancel(ctx)
		session, err := s.repo.GetTaskSession(markCtx, data.SessionID)
		if err != nil || session == nil || session.RouteGeneration <= 0 {
			return
		}
		s.markDynamicRouteActionRequired(
			markCtx,
			data.SessionID,
			session.RouteGeneration,
			"dynamic_successor_launch_failed",
		)
		if routeReason != agentruntime.RouteReasonAutoProviderFailover {
			s.restoreCompletedDynamicRelaunchSessionForManualRecovery(markCtx, data.TaskID, data.SessionID)
		}
	}()

	task, session, prompt, launchMode, ok := s.prepareDynamicRelaunchAfterFailure(ctx, data, origin, routeReason)
	if !ok {
		if origin != launchOriginManual && routeReason != agentruntime.RouteReasonAutoProviderFailover {
			currentTask, taskErr := s.repo.GetTask(ctx, data.TaskID)
			if taskErr == nil && currentTask != nil && currentTask.State == v1.TaskStateCompleted {
				return dynamicRelaunchPermanentlyFailed, errors.New("dynamic relaunch is refused on a completed task")
			}
		}
		return dynamicRelaunchFailed, nil
	}
	if binding != nil {
		if err := s.validateClaimedCeilingBinding(ctx, data.TaskID, binding); err != nil {
			if errors.Is(err, ErrCeilingLaunchSuperseded) {
				return dynamicRelaunchSuperseded, err
			}
			return dynamicRelaunchFailed, err
		}
	}
	outcome, launchErr = s.launchPreparedDynamicRelaunch(
		ctx, data, task, session, prompt, executionProfileID, launchMode, origin, seam5Res,
	)
	if outcome == dynamicRelaunchSucceeded {
		s.finishAutomaticHandoff(context.WithoutCancel(ctx), data.TaskID, session, executionProfileID)
	}
	return outcome, launchErr
}

func (s *Service) prepareDynamicRelaunchAfterFailure(
	ctx context.Context,
	data watcher.AgentEventData,
	origin launchOrigin,
	routeReasonOverrides ...string,
) (*v1.Task, *models.TaskSession, capturedPrompt, dynamicRelaunchLaunchMode, bool) {
	prompt, promptFound := s.dynamicRelaunchPrompt(ctx, data.SessionID)
	task, err := s.scheduler.GetTask(ctx, data.TaskID)
	if err != nil {
		s.logger.Debug("dynamic relaunch declined: task lookup failed",
			zap.String("task_id", data.TaskID), zap.Error(err))
		return nil, nil, capturedPrompt{}, dynamicRelaunchLaunchModePrepared, false
	}
	session, err := s.repo.GetTaskSession(ctx, data.SessionID)
	if err != nil || session == nil {
		s.logger.Debug("dynamic relaunch declined: session lookup failed",
			zap.String("session_id", data.SessionID), zap.Error(err))
		return nil, nil, capturedPrompt{}, dynamicRelaunchLaunchModePrepared, false
	}
	routeReason := session.RouteReason
	if len(routeReasonOverrides) > 0 {
		routeReason = routeReasonOverrides[0]
	}
	if routeReason != "" {
		session.RouteReason = routeReason
	}
	if task.State == v1.TaskStateCancelled || task.State == v1.TaskStateCompleted && origin != launchOriginManual &&
		routeReason != agentruntime.RouteReasonAutoProviderFailover {
		return nil, nil, capturedPrompt{}, dynamicRelaunchLaunchModePrepared, false
	}
	if session.RouteReason == agentruntime.RouteReasonAutoProviderFailover {
		prompt, promptFound = midTurnSuccessorPrompt(session, prompt), true
	}
	if !promptFound {
		s.logger.Debug("dynamic relaunch declined: prompt unavailable",
			zap.String("session_id", data.SessionID))
		return nil, nil, capturedPrompt{}, dynamicRelaunchLaunchModePrepared, false
	}
	turnID, turnOwned := s.dynamicRelaunchTurnOwner(ctx, data.SessionID, data.TurnID)
	if !turnOwned {
		s.logger.Debug("dynamic relaunch declined: turn ownership lost",
			zap.String("session_id", data.SessionID),
			zap.String("event_turn_id", data.TurnID))
		return nil, nil, capturedPrompt{}, dynamicRelaunchLaunchModePrepared, false
	}
	isOfficeTask, officeErr := s.lookupOfficeTask(ctx, data.TaskID)
	launchMode := dynamicRelaunchLaunchModeCreated
	if officeErr != nil || isOfficeTask {
		launchMode = dynamicRelaunchLaunchModePrepared
	} else if origin == launchOriginManual {
		launchMode = dynamicRelaunchLaunchModePrompt
	}
	if !s.stopDynamicRelaunchPredecessor(ctx, data.SessionID, data.AgentExecutionID) {
		s.logger.Debug("dynamic relaunch declined: predecessor stop refused",
			zap.String("session_id", data.SessionID),
			zap.String("agent_execution_id", data.AgentExecutionID))
		return nil, nil, capturedPrompt{}, launchMode, false
	}
	if !s.dynamicRelaunchTurnStillOwned(ctx, data.SessionID, turnID) {
		s.logger.Debug("dynamic relaunch declined: turn changed during predecessor stop",
			zap.String("session_id", data.SessionID),
			zap.String("turn_id", turnID))
		return nil, nil, capturedPrompt{}, launchMode, false
	}
	targetState := models.TaskSessionStateWaitingForInput
	if launchMode != dynamicRelaunchLaunchModePrompt {
		targetState = models.TaskSessionStateCreated
	}
	if !s.resetDynamicRelaunchSessionForRecovery(ctx, data.SessionID, targetState, session.RouteGeneration, origin == launchOriginManual) {
		s.logger.Debug("dynamic relaunch declined: session reset refused",
			zap.String("session_id", data.SessionID),
			zap.String("target_state", string(targetState)),
			zap.Int64("expected_generation", session.RouteGeneration))
		return nil, nil, capturedPrompt{}, launchMode, false
	}
	s.reconcileCIAutoFixTurnBeforeCompletion(ctx, data.TaskID, data.SessionID, turnID)
	completionCtx := withCompletionEventTime(ctx, data.EventTime)
	switch {
	case s.turnService == nil:
		s.completeTurnForSession(completionCtx, data.SessionID)
	case turnID != "":
		if !s.markTurnErrorTerminatedOwned(ctx, data.SessionID, turnID) {
			s.logger.Debug("dynamic relaunch declined: predecessor turn ownership lost",
				zap.String("session_id", data.SessionID),
				zap.String("turn_id", turnID))
			return nil, nil, capturedPrompt{}, launchMode, false
		}
		s.clearAcceptedQueuedDispatch(data.SessionID)
		if err := s.completeTurnForTaskSessionCheckedOwned(completionCtx, data.TaskID, data.SessionID, turnID); err != nil {
			s.logger.Warn("failed to complete dynamic fallback predecessor turn",
				zap.String("task_id", data.TaskID),
				zap.String("session_id", data.SessionID),
				zap.String("turn_id", turnID),
				zap.Error(err))
			return nil, nil, capturedPrompt{}, launchMode, false
		}
	case !s.dynamicRelaunchTurnStillOwned(ctx, data.SessionID, ""):
		s.logger.Debug("dynamic relaunch declined: active turn is not owned",
			zap.String("session_id", data.SessionID))
		return nil, nil, capturedPrompt{}, launchMode, false
	}
	s.retireExecutionActivityAndPublish(ctx, data.TaskID, data.SessionID, data.AgentExecutionID)
	return task, session, prompt, launchMode, true
}

func (s *Service) dynamicRelaunchTurnOwner(
	ctx context.Context,
	sessionID, eventTurnID string,
) (string, bool) {
	if s.turnService == nil {
		return eventTurnID, true
	}
	activeTurnID, err := s.peekActiveTurnID(ctx, sessionID)
	if err != nil || (eventTurnID != "" && activeTurnID != eventTurnID) {
		return "", false
	}
	return activeTurnID, true
}

func (s *Service) dynamicRelaunchTurnStillOwned(ctx context.Context, sessionID, expectedTurnID string) bool {
	if s.turnService == nil {
		return true
	}
	activeTurnID, err := s.peekActiveTurnID(ctx, sessionID)
	return err == nil && activeTurnID == expectedTurnID
}

func (s *Service) markTurnErrorTerminatedOwned(ctx context.Context, sessionID, turnID string) bool {
	if s.turnService == nil || turnID == "" || !s.dynamicRelaunchTurnStillOwned(ctx, sessionID, turnID) {
		return false
	}
	if err := s.turnService.PatchTurnMetadata(ctx, sessionID, turnID, map[string]interface{}{
		models.TurnMetaKeyErrorTerminated: true,
	}); err != nil {
		s.logger.Warn("failed to mark dynamic fallback predecessor turn error-terminated",
			zap.String("session_id", sessionID),
			zap.String("turn_id", turnID),
			zap.Error(err))
		return false
	}
	return true
}

func (s *Service) stopDynamicRelaunchPredecessor(ctx context.Context, sessionID, agentExecutionID string) bool {
	return s.stopDynamicRelaunchExecution(ctx, sessionID, agentExecutionID)
}

func (s *Service) stopDynamicRelaunchExecution(ctx context.Context, sessionID, agentExecutionID string) bool {
	if s.lspLeases != nil {
		s.lspLeases.StopLSPLeasesForExecution(agentExecutionID)
	}
	conductor := s.dynamicConductorRuntime()
	var err error
	if conductor != nil {
		err = conductor.Stop(ctx, dynamicruntime.ConductorStop{
			SessionID: sessionID, ExecutionID: agentExecutionID,
			Reason: agentruntime.StopReasonDynamicRouteFallback, Force: true,
			ExecutionOnly: true,
		})
	} else {
		err = s.executor.StopExecution(ctx, agentExecutionID, agentruntime.StopReasonDynamicRouteFallback, true)
	}
	if err == nil {
		return true
	}
	if errors.Is(err, agentruntime.ErrNotFound) {
		s.logger.Debug("dynamic fallback predecessor is already absent", zap.Error(err))
		return true
	}
	s.logger.Debug("failed to stop dynamic fallback predecessor", zap.Error(err))
	return false
}

func (s *Service) resetDynamicRelaunchSessionForRecovery(
	ctx context.Context, sessionID string, targetState models.TaskSessionState,
	expectedGeneration int64, allowFailed bool,
) bool {
	// Reload immediately before the reset: StopExecution is I/O and a
	// coordinator stop can commit a terminal state while it runs. A stale
	// pre-stop snapshot would let this write resurrect a session the user
	// already cancelled, so refuse on a reloaded terminal state and CAS the
	// write on that same reload to catch a cancellation landing after it.
	preResetState, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || preResetState == nil {
		return false
	}
	if expectedGeneration > 0 && preResetState.RouteGeneration != expectedGeneration {
		return false
	}
	manualFailedRetry := allowFailed && preResetState.State == models.TaskSessionStateFailed &&
		targetState == models.TaskSessionStateWaitingForInput
	if isTerminalSessionState(preResetState.State) && !manualFailedRetry {
		return false
	}
	changed, _, err := s.repo.UpdateTaskSessionStateIfCurrent(
		ctx, sessionID, preResetState.State, targetState, "",
	)
	return err == nil && changed
}

func (s *Service) launchPreparedDynamicRelaunch(
	ctx context.Context,
	data watcher.AgentEventData,
	task *v1.Task,
	session *models.TaskSession,
	prompt capturedPrompt,
	executionProfileID string,
	launchMode dynamicRelaunchLaunchMode,
	origin launchOrigin,
	seam5Res *sessionKeyedCeilingReservation,
) (dynamicRelaunchOutcome, error) {
	switch launchMode {
	case dynamicRelaunchLaunchModePrompt:
		_, err := s.promptTask(
			ctx,
			data.TaskID,
			data.SessionID,
			prompt.text,
			"",
			prompt.planMode,
			prompt.attachments,
			true,
			origin,
			promptTaskOptions{
				capacityIntent:         turnCapacityOverride,
				allowRouteActionPrompt: true,
				continuesConversation:  origin == launchOriginManual,
				deliveryMessageID:      prompt.deliveryMessageID,
			},
		)
		if err != nil {
			return dynamicRelaunchFailed, err
		}
		if session != nil {
			_ = s.markDynamicRouteActive(context.WithoutCancel(ctx), data.SessionID, session.RouteGeneration)
		}
		seam5Res.consume()
		return dynamicRelaunchSucceeded, nil
	case dynamicRelaunchLaunchModeCreated:
		_, err := s.startDynamicRelaunchCreatedSession(
			ctx, data.TaskID, session, prompt,
		)
		if err != nil {
			return dynamicRelaunchFailed, err
		}
		seam5Res.consume()
		return dynamicRelaunchSucceeded, nil
	case dynamicRelaunchLaunchModePrepared:
		options, turnCreated, err := s.officeDynamicRelaunchOptions(ctx, data, session, prompt, executionProfileID)
		if err != nil {
			return dynamicRelaunchFailed, err
		}
		execution, err := s.launchPreparedSessionWithDynamicFallback(ctx, task, data.SessionID, options)
		if err != nil {
			if turnCreated {
				cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), promptFailureCleanupTimeout)
				defer cancel()
				s.completeTurnIfCurrent(cleanupCtx, data.SessionID, options.TurnID)
			}
			return dynamicRelaunchFailed, err
		}
		if execution != nil {
			execution.TurnID = options.TurnID
		}
		seam5Res.consume()
		return dynamicRelaunchSucceeded, nil
	default:
		return dynamicRelaunchFailed, nil
	}
}

// officeDynamicRelaunchOptions requires a durable turn before successor
// dispatch. Only a turn created by this call belongs to its failure cleanup.
func (s *Service) officeDynamicRelaunchOptions(
	ctx context.Context,
	data watcher.AgentEventData,
	session *models.TaskSession,
	prompt capturedPrompt,
	executionProfileID string,
) (executor.LaunchOptions, bool, error) {
	officeAgentProfileID := data.AgentProfileID
	if officeAgentProfileID == "" {
		officeAgentProfileID = session.AgentProfileID
	}
	turnID, turnCreated, _, err := s.startTurnForSessionWithOwnershipChecked(ctx, data.SessionID, false, nil)
	if err != nil {
		return executor.LaunchOptions{}, false, fmt.Errorf("start Office successor turn: %w", err)
	}
	if turnID == "" {
		return executor.LaunchOptions{}, false, errors.New("office successor launch requires a durable turn")
	}
	return executor.LaunchOptions{
		AgentProfileID:       executionProfileID,
		OfficeAgentProfileID: officeAgentProfileID,
		ExecutorID:           "",
		TurnID:               turnID,
		Prompt:               prompt.text,
		StartAgent:           true,
		McpMode:              executor.McpModeOffice,
	}, turnCreated, nil
}

func (s *Service) startDynamicRelaunchCreatedSession(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	prompt capturedPrompt,
) (*executor.TaskExecution, error) {
	attempt, owner, err := s.beginResumeAttempt(ctx, taskID, session.ID)
	if err != nil {
		return nil, err
	}
	if !owner {
		return nil, fmt.Errorf("%w: dynamic successor startup is already owned", ErrResumeAttemptCancelled)
	}
	defer attempt.finish(s.resumeAttemptStore())

	registry := s.resumeAttemptStore()
	launchCtx := cancellableResumeContext(attempt)
	execution, err := s.startCreatedSession(
		launchCtx, taskID, session.ID, session.AgentProfileID,
		prompt.text, true, prompt.planMode, true, prompt.attachments, nil, "", startCreatedSessionOptions{
			continuesConversation: session.RouteReason == agentruntime.RouteReasonAutoProviderFailover,
			deliveryMessageID:     prompt.deliveryMessageID,
			preserveDirectPrompt:  true,
			adHoc:                 prompt.adHoc,
			beforeInitialPromptDispatch: func() error {
				if !registry.holdForInitialPrompt(attempt) {
					return ErrResumeAttemptCancelled
				}
				return nil
			},
			onExecutionAdmitted: func(executionID string) {
				attempt.setExecutionID(executionID)
				if s.validateResumeAttempt(attempt) != nil {
					go s.cleanupCancelledResumeAttempt(attempt)
				}
			},
			acceptInitialPrompt: func(executionID string) bool {
				if !s.acceptResumeAttemptAtPromptAcceptance(executionID, attempt) {
					return false
				}
				registry.finishAfterInitialPromptAcceptance(attempt)
				return true
			},
			onInitialPromptCompleted: func(string) {
				s.markDynamicRelaunchMessageDelivered(ctx, session.ID, prompt.deliveryMessageID)
			},
			onInitialPromptFailed: func() {
				registry.abortInitialPromptHold(attempt)
			},
		},
	)
	if execution != nil {
		attempt.setExecutionID(execution.AgentExecutionID)
	} else {
		registry.releaseInitialPromptHold(attempt)
	}
	if attemptErr := s.validateResumeAttempt(attempt); attemptErr != nil {
		s.cleanupCancelledResumeAttempt(attempt)
		return nil, attemptErr
	}
	if err != nil {
		registry.abortInitialPromptHold(attempt)
	}
	return execution, err
}

func (s *Service) markDynamicRelaunchMessageDelivered(ctx context.Context, sessionID, messageID string) {
	if s.messageCreator == nil || sessionID == "" || messageID == "" {
		return
	}
	deliveryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), promptFailureCleanupTimeout)
	defer cancel()
	marked, err := s.messageCreator.SetUserMessageDeliveryStatus(
		deliveryCtx, messageID, sessionID, models.MessageDeliveryStatusDelivered,
	)
	if err != nil {
		s.logger.Warn("failed to record dynamic fallback message delivery",
			zap.String("session_id", sessionID),
			zap.String("message_id", messageID),
			zap.Error(err))
		return
	}
	if !marked {
		s.logger.Warn("dynamic fallback delivery message is no longer available",
			zap.String("session_id", sessionID),
			zap.String("message_id", messageID))
	}
}

// dynamicRelaunchPrompt prefers the in-memory prompt cache for an automatic
// fallback, but reconstructs the latest durable user prompt for a manual route
// action or a backend restart. A route action must not strand a claimed route
// merely because the process-local retry cache was lost.
func (s *Service) dynamicRelaunchPrompt(ctx context.Context, sessionID string) (capturedPrompt, bool) {
	if value, ok := s.lastTurnPrompt.Load(sessionID); ok {
		if prompt, ok := value.(capturedPrompt); ok && strings.TrimSpace(prompt.text) != "" {
			return prompt, true
		}
	}
	messages, err := s.repo.ListMessages(ctx, sessionID)
	if err != nil {
		return capturedPrompt{}, false
	}
	held, err := s.queuedTranscriptMessageIDs(ctx, sessionID)
	if err != nil {
		s.logger.Warn("cannot reconstruct dynamic relaunch prompt from unreadable queue", zap.String("session_id", sessionID), zap.Error(err))
		return capturedPrompt{}, false
	}
	for index := len(messages) - 1; index >= 0; index-- {
		message := messages[index]
		if message == nil || message.AuthorType != models.MessageAuthorUser ||
			strings.TrimSpace(message.Content) == "" {
			continue
		}
		if _, queued := held[message.ID]; queued {
			continue
		}
		return capturedPrompt{text: message.Content, deliveryMessageID: message.ID}, true
	}
	return capturedPrompt{}, false
}
