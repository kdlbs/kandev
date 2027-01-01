// Package orchestrator provides the main orchestrator service that ties all components together.
package orchestrator

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/automation"
	"go.uber.org/zap"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	client "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/constants"
	"github.com/kandev/kandev/internal/editors/capabilities"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator/dto"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/orchestrator/queue"
	"github.com/kandev/kandev/internal/sysprompt"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

var (
	ErrAgentProjectsDisabled         = errors.New("agent projects are disabled")
	ErrAgentProjectLaunchUnavailable = errors.New("agent project launch policy is unavailable")
)

func (s *Service) resolveAgentProjectLaunch(
	ctx context.Context,
	task *models.Task,
	existingSession *models.TaskSession,
	profileID, executorID, executorProfileID string,
) (string, string, string, error) {
	if task == nil || task.AgentProjectID == "" {
		return profileID, executorID, executorProfileID, nil
	}
	if !s.agentProjectsEnabled {
		return "", "", "", ErrAgentProjectsDisabled
	}
	if s.agentProjectLaunchResolver == nil {
		return "", "", "", ErrAgentProjectLaunchUnavailable
	}
	return s.agentProjectLaunchResolver(ctx, task, existingSession, profileID, executorID, executorProfileID)
}

// TryAdmitProjectTask serializes new session creation with inventory and
// lifecycle changes. Never wait here while holding a session lock.
func (s *Service) TryAdmitProjectTask(taskID string) (func(), bool) {
	if _, busy := s.projectTaskAdmissions.LoadOrStore(taskID, struct{}{}); busy {
		return nil, false
	}
	return func() { s.projectTaskAdmissions.Delete(taskID) }, true
}

// PromptResult contains the result of a prompt operation
type PromptResult struct {
	StopReason   string // The reason the agent stopped (e.g., "end_turn")
	AgentMessage string // The agent's accumulated response message
	TurnID       string // The exact turn accepted for this prompt, when known.
}

// CoordinatorTaskStopStatus is the idempotent product result returned to a
// parent task that asks to halt a direct child.
type CoordinatorTaskStopStatus string

const (
	CoordinatorTaskStopStatusStopped    CoordinatorTaskStopStatus = "stopped"
	CoordinatorTaskStopStatusNotRunning CoordinatorTaskStopStatus = "not_running"
	coordinatorMCPStopReason                                      = "stopped by parent task via MCP"
)

// CoordinatorTaskStopResult reports whether at least one live child session
// accepted logical cancellation. Runtime teardown continues asynchronously.
type CoordinatorTaskStopResult struct {
	Status CoordinatorTaskStopStatus `json:"status"`
}

// resumeReasonErrorRecovery is the resume reason returned when a session is in
// error-recovery state (WAITING_FOR_INPUT with a non-empty ErrorMessage).
const resumeReasonErrorRecovery = "error_recovery"

// resumeReasonFailedSessionResumable is the resume reason returned when a
// FAILED session is auto-resumed because its runtime is Resumable. Distinct
// from "agent_not_running" so log filtering can isolate FAILED auto-resumes.
const resumeReasonFailedSessionResumable = "failed_session_resumable"

// resumeReasonArchiveCancelledResumable is the resume reason returned when a
// session cancelled by archiving (see models.IsArchiveCancelReason) is
// resumable once its task is unarchived — the cancellation was a system side
// effect of Service.ArchiveTask / HandoffService's cascade archive, not an
// explicit user/coordinator stop, so it must recover like a FAILED session
// instead of staying stuck on read-only workspace restore.
const resumeReasonArchiveCancelledResumable = "archive_cancelled_resumable"

// resumeReasonOrphanCancelledResumable is the resume reason returned when the
// session reconciliation sweep cancelled an execution-less session. Existing
// rows with this exact system reason remain eligible for same-session recovery;
// explicit user/coordinator stops continue through the terminal-state path.
const resumeReasonOrphanCancelledResumable = "orphan_cancelled_resumable"

// resumeReasonInterruptedSessionResumable is returned for a session that the
// restart/stall sweep settled to WAITING_FOR_INPUT after execution loss. The
// durable session marker keeps this shape resumable even when the executor row
// was removed before the sweep ran.
const resumeReasonInterruptedSessionResumable = "interrupted_session_resumable"

// resumeReasonTaskArchived tells clients that recovery is unavailable until
// the owning task is unarchived. It is intentionally distinct from a runtime
// failure so archived history never enters recovery UI.
const resumeReasonTaskArchived = "task_archived"

// resumeReasonLaunchInProgress tells passive callers that an authorized
// resume attempt already owns startup for the session.
const resumeReasonLaunchInProgress = "launch_in_progress"

var ErrAgentPromptInProgress = errors.New("agent is currently processing a prompt")
var ErrAgentNotReadyForPrompt = errors.New("agent not ready for prompt")
var ErrSessionResetInProgress = errors.New("session reset in progress")
var ErrInitialTaskBriefDispatchPending = errors.New("initial task brief dispatch is pending")

// ErrSessionRuntimeUnavailable is returned by promptTask when
// ensureSessionRunning fails for the single reason that is safe to treat as
// "not yet launched" (see errSessionAwaitingRuntimeLaunch) — e.g. a session
// promoted by a workflow step move whose runtime has not finished launching
// yet. Callers can safely queue the prompt for delivery once the runtime
// comes up instead of reporting it as failed, because nothing was
// dispatched. Every other ensureSessionRunning failure (a real launch
// error, an office-scheduler refusal, an exhausted resume retry) keeps
// surfacing as a plain, visible error instead.
var ErrSessionRuntimeUnavailable = errors.New("session runtime unavailable")

// ErrTargetSessionConflict means a caller pinned a wake to a session that no
// longer matches the task or recipient. The launch must not fall back to a
// different conversation.
var ErrTargetSessionConflict = errors.New("target session no longer matches the wake recipient")

// errSessionAwaitingRuntimeLaunch marks attemptColdResume's "prepared but
// not launched yet" outcome: the session has no executors_running row
// because the launch that creates one has not run yet, not because a launch
// attempt failed. This is the only ensureSessionRunning failure narrow
// enough to be classified ErrSessionRuntimeUnavailable — a session that
// tried and failed to come up (bad SSH handshake, exhausted cold-resume
// retries, an office-scheduler refusal) must not be silently queued with no
// visible error and no log, since there is no future launch that will drain
// the queue for it.
var errSessionAwaitingRuntimeLaunch = errors.New("session is not resumable: no executor record")

type primarySessionTaskStateUpdater interface {
	UpdateTaskStateIfPrimarySessionState(
		ctx context.Context,
		taskID, sessionID string,
		expectedSessionState models.TaskSessionState,
		state v1.TaskState,
	) (bool, error)
}

// dynamicRouteStateLoader exposes the durable route row without coupling the
// orchestrator to the concrete task repository. The route row is authoritative
// when a generation claim committed before task-session attribution could be
// written; launch reconciliation repairs the session from that row.
type dynamicRouteStateLoader interface {
	LoadRouteState(context.Context, string) (*dynamicruntime.RouteState, error)
}

// ErrSessionNotPromptable is returned when a session cannot accept a prompt
// because of its lifecycle state (STARTING, CREATED, FAILED, CANCELLED).
// Distinct from ErrAgentPromptInProgress, which is RUNNING-only — confusing
// the two misleads the UI and any caller doing errors.Is checks.
var ErrSessionNotPromptable = errors.New("session not promptable")

// errQueuedDispatchSuperseded is returned by promptTask when a queued
// message's dispatch loses its claim (see isCurrentQueuedDispatch) to a
// newer dispatch for the same session — e.g. a second parent interrupt
// cancelling and re-taking while the first dispatch's own goroutine was
// still settling. Not surfaced to callers of the public PromptTask; only
// executeQueuedMessage's internal call passes a claim token that can
// trigger this.
var errQueuedDispatchSuperseded = errors.New("queued dispatch superseded by a newer one for this session")
var errPromptAdmissionRejected = errors.New("prompt admission rejected")

type promptAdmissionRejection struct {
	cause error
}

func (rejection promptAdmissionRejection) Error() string { return rejection.cause.Error() }

func (rejection promptAdmissionRejection) Unwrap() []error {
	return []error{errPromptAdmissionRejected, rejection.cause}
}

func markPromptAdmissionRejected(err error) error {
	if err == nil {
		return nil
	}
	return promptAdmissionRejection{cause: err}
}

var (
	// Backend restart recovery can restore the session state before the ACP
	// stream is promptable again. Keep this above CI's slow-start tail so a
	// valid resume waits instead of surfacing "Failed to send message to agent".
	agentPromptReadyTimeout  = 30 * time.Second
	agentPromptReadyInterval = 100 * time.Millisecond
)

const promptFailureCleanupTimeout = 5 * time.Second

const (
	autoRunResumeAttempts   = 3
	autoRunResumeRetryDelay = 100 * time.Millisecond
)

const promptReadinessRecoveryStopReason = agentruntime.StopReasonPromptReadinessRecovery

type agentPromptStreamRecoverer interface {
	RecoverAgentPromptStream(ctx context.Context, sessionID string) error
}

type agentPromptStreamIdentityRecoverer interface {
	RecoverAgentPromptStreamWithIdentity(
		context.Context,
		lifecycle.AgentDeliveryRecoveryIdentity,
	) lifecycle.DeliveryReconciliationResult
}

type resumeAttemptBinder interface {
	BindResumeAttempt(ctx context.Context, sessionID, attemptID string) error
}

func isAgentPromptInProgressError(err error) bool {
	return err != nil && errors.Is(err, ErrAgentPromptInProgress)
}

// isSessionBusyError reports whether the session is in a state where a queued
// or auto-started prompt should be retried later rather than dropped. Covers
// both "the agent is mid-turn" (ErrAgentPromptInProgress, RUNNING) and "the
// session isn't yet ready to accept input" (ErrSessionNotPromptable —
// STARTING, CREATED, FAILED, CANCELLED). The pre-PR code path collapsed both
// into ErrAgentPromptInProgress; this helper preserves the requeue behaviour
// after the error split so queued messages targeting a session that is
// briefly STARTING/CREATED don't get silently dropped (see TODO about the
// missing dead-letter queue in executeQueuedMessage).
func isSessionBusyError(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, ErrAgentPromptInProgress) || errors.Is(err, ErrSessionNotPromptable)
}

func isSessionResetInProgressError(err error) bool {
	return err != nil && errors.Is(err, ErrSessionResetInProgress)
}

func isSessionRecoveryRequiredError(err error) bool {
	return err != nil && errors.Is(err, ErrSessionRecoveryRequired)
}

// isTransientPromptError reports whether a prompt error is worth retrying via
// the queue. ErrExecutionNotFound is intentionally NOT included here:
// callers that can recover (autoStartStepPrompt → fallbackFreshLaunchOnMissingExecution)
// detect it explicitly via errors.Is and route differently; callers that
// can't (executeQueuedMessage) should not infinite-requeue on it. Treating
// "execution not found" as transient blanket-applies a retry that loops
// forever when the execution is genuinely gone.
func isTransientPromptError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, lifecycle.ErrUncertainPromptDelivery) {
		return false
	}
	var pendingCompletionTimeout *lifecycle.PendingDispatchedPromptTimeoutError
	if errors.As(err, &pendingCompletionTimeout) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "agent stream disconnected") ||
		strings.Contains(msg, "use of closed network connection")
}

// isPromptAdmissionDeferredError reports a prompt that agentctl refused before
// provider dispatch because another interaction still owns admission. The
// queued follow-up must stay pending until that scope settles.
func isPromptAdmissionDeferredError(err error) bool {
	return err != nil && errors.Is(err, streams.ErrPromptAdmissionDeferred)
}

// isManualRecoveryPromptError identifies a provider error that should retain
// the queued prompt until the user explicitly resumes the session. It is
// intentionally separate from isTransientPromptError: exhausted usage does
// not become available on a short automatic retry, and repeatedly attempting
// it would consume the queue's retry budget without making progress.
func isManualRecoveryPromptError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	// Codex renders the notice with a typographic apostrophe; normalize it so
	// both forms are recognized.
	message = strings.ReplaceAll(message, "\u2019", "'")
	return strings.Contains(message, "usagelimitexceeded") ||
		strings.Contains(message, "you've hit your usage limit")
}

// isEnsureSessionRunningTimeout requires expiry recorded by a runtime wait
// and the ensure-session classifier boundary. Provider deadlines retain their
// existing disposition even when they pass through that classifier.
func isEnsureSessionRunningTimeout(err error) bool {
	var expiry *sessionRuntimeWaitExpiry
	return errors.As(err, &expiry) && errors.Is(err, context.DeadlineExceeded) &&
		strings.Contains(err.Error(), "failed to ensure session is running:")
}

func isAgentAlreadyRunningError(err error) bool {
	return err != nil && errors.Is(err, lifecycle.ErrAgentAlreadyRunning)
}

// missingSessionWorktreePaths returns the session's recorded worktree
// directories that are no longer on disk.
func missingSessionWorktreePaths(session *models.TaskSession) []string {
	var missing []string
	for _, wt := range session.Worktrees {
		if wt == nil || wt.WorktreePath == "" {
			continue
		}
		if _, err := os.Stat(wt.WorktreePath); err != nil {
			missing = append(missing, wt.WorktreePath)
		}
	}
	return missing
}

// noteMissingWorktreesBeforeResume records that a resume is about to go
// through the worktree manager's recreate path.
//
// A missing directory is NOT a resume blocker. Archive cleanup deletes the
// worktree directory while keeping the environment repository row and the git
// branch (DestroyWorktree passes removeBranch=false), so *every* resume after
// an unarchive observes exactly this shape. worktree.Manager.Create reuses the
// stored record, restores the branch — locally, or by fetching it back from
// origin — and rebuilds the directory at the same path, which is what the
// recreate path was written for. Rejecting the resume here instead made
// unarchive a dead end: the session could never be resumed and the workspace
// was never restored, even though the work itself was still intact.
func (s *Service) noteMissingWorktreesBeforeResume(sessionID string, session *models.TaskSession) {
	missing := missingSessionWorktreePaths(session)
	if len(missing) == 0 {
		return
	}
	s.logger.Info("worktree directory missing on resume; it will be recreated from the stored branch",
		zap.String("session_id", sessionID),
		zap.Strings("paths", missing))
}

type executorProfileParentReader interface {
	GetExecutorProfile(ctx context.Context, id string) (*models.ExecutorProfile, error)
}

// dropProfileForDifferentExecutor keeps an explicit executor selection
// authoritative over a stored profile that belongs to another executor. The
// profile is also removed from the task snapshot so the prepared session
// metadata cannot reapply it.
func (s *Service) dropProfileForDifferentExecutor(
	ctx context.Context,
	task *v1.Task,
	executorID, executorProfileID string,
) string {
	if executorProfileID == "" || executorID == "" {
		return executorProfileID
	}
	reader, ok := s.repo.(executorProfileParentReader)
	if !ok {
		return executorProfileID
	}
	profile, err := reader.GetExecutorProfile(ctx, executorProfileID)
	if err != nil || profile == nil || strings.TrimSpace(profile.ExecutorID) == "" {
		return executorProfileID
	}
	if profile.ExecutorID == executorID {
		return executorProfileID
	}
	if task != nil && task.Metadata != nil {
		delete(task.Metadata, models.MetaKeyExecutorProfileID)
	}
	return ""
}

// EnqueueTask manually adds a task to the queue
func (s *Service) EnqueueTask(ctx context.Context, task *v1.Task) error {
	s.logger.Debug("manually enqueueing task",
		zap.String("task_id", task.ID),
		zap.String("title", task.Title))
	return s.scheduler.EnqueueTask(task)
}

// PrepareTaskSession creates a session entry without launching the agent.
// This allows the WS handler to return the session ID immediately while workspace setup
// continues in the background. Use StartCreatedSession to continue with agent launch.
// When launchWorkspace is true, workspace infrastructure (agentctl) is launched asynchronously;
// the frontend receives preparation progress via executor.prepare.progress WS events.
func (s *Service) PrepareTaskSession(ctx context.Context, taskID string, agentProfileID string, executorID string, executorProfileID string, workflowStepID string, launchWorkspace bool) (string, error) {
	ctx = executor.WithTaskRunnerProfileExplicit(ctx, strings.TrimSpace(executorProfileID) != "")
	explicitExecutorID := strings.TrimSpace(executorID) != ""
	s.logger.Debug("preparing task session",
		zap.String("task_id", taskID),
		zap.String("agent_profile_id", agentProfileID),
		zap.String("executor_id", executorID),
		zap.String("executor_profile_id", executorProfileID),
		zap.String("workflow_step_id", workflowStepID),
		zap.Bool("launch_workspace", launchWorkspace))

	// Fetch the task to get workspace info
	task, err := s.scheduler.GetTask(ctx, taskID)
	if err != nil {
		s.logger.Error("failed to fetch task for session preparation",
			zap.String("task_id", taskID),
			zap.Error(err))
		return "", err
	}
	var projectLaunchTask *models.Task
	if task.AgentProjectID != "" {
		if s.repo == nil {
			return "", ErrAgentProjectLaunchUnavailable
		}
		projectLaunchTask, err = s.repo.GetTask(ctx, taskID)
		if err != nil || projectLaunchTask == nil {
			if err == nil {
				err = errors.New("agent project task is unavailable")
			}
			return "", fmt.Errorf("load agent project task identity: %w", err)
		}
	}
	agentProfileID, executorID, executorProfileID, err = s.resolveAgentProjectLaunch(
		ctx, projectLaunchTask, nil, agentProfileID, executorID, executorProfileID,
	)
	if err != nil {
		return "", err
	}
	// Resolve agent/executor profile from task metadata if not explicitly provided
	if agentProfileID == "" {
		if v, ok := task.Metadata[models.MetaKeyAgentProfileID].(string); ok && v != "" {
			agentProfileID = v
		}
	}
	if executorID == "" {
		if v, ok := task.Metadata[models.MetaKeyExecutorID].(string); ok && v != "" {
			executorID = v
		}
	}
	if executorProfileID == "" {
		if v, ok := task.Metadata[models.MetaKeyExecutorProfileID].(string); ok && v != "" {
			executorProfileID = v
		}
	}
	// Inherit agent/executor profile from parent task's primary session when not
	// explicitly provided. This covers subtasks created with start_agent=false that
	// are later opened manually from the UI. We check each field independently so
	// that a caller providing only some fields still gets the rest filled in.
	if (agentProfileID == "" || executorProfileID == "" || executorID == "") && task.ParentID != "" {
		agentProfileID, executorProfileID, executorID = s.inheritFromParentSession(
			ctx, task.ParentID, agentProfileID, executorProfileID, executorID,
		)

		// Fall back to workspace defaults for agent profile (subtasks only —
		// regular tasks resolve defaults downstream in the executor layer).
		if agentProfileID == "" {
			workspace, err := s.repo.GetWorkspace(ctx, task.WorkspaceID)
			if err == nil && workspace != nil && workspace.DefaultAgentProfileID != nil && *workspace.DefaultAgentProfileID != "" {
				agentProfileID = *workspace.DefaultAgentProfileID
			}
		}
		// An inherit_parent child must keep the parent's effective executor. An
		// empty executor here is meaningful: it selects the local executor when
		// the parent also used the workspace default. For other subtasks, keep
		// the historical worktree default so they receive an isolated checkout.
		if executorID == "" && executorProfileID == "" && !isInheritParentWorkspace(task) {
			executorID = models.ExecutorIDWorktree
		}
	}
	if explicitExecutorID {
		executorProfileID = s.dropProfileForDifferentExecutor(ctx, task, executorID, executorProfileID)
	}

	// Fall back to the task's current workflow step when the caller didn't provide one.
	// This ensures sessions created via the kanban card (which doesn't send workflow_step_id)
	// inherit the task's step and participate in workflow events.
	dbTask, dbTaskErr := s.repo.GetTask(ctx, taskID)
	if workflowStepID == "" && ctx.Value(adHocPrepareKey{}) != true {
		if dbTaskErr != nil {
			s.logger.Warn("failed to fetch task for workflow step fallback",
				zap.String("task_id", taskID),
				zap.Error(dbTaskErr))
		} else if dbTask.WorkflowStepID != "" {
			workflowStepID = dbTask.WorkflowStepID
		}
	}
	preservePreparedOfficeProfile := false
	if dbTaskErr == nil {
		agentProfileID, preservePreparedOfficeProfile = s.officeLaunchProfileForPrepare(ctx, dbTask, agentProfileID)
	}
	if s.profileExecutionResolver != nil {
		if err := s.profileExecutionResolver.ValidateProfile(ctx, agentProfileID); err != nil {
			return "", err
		}
	}

	// Create session entry in database. Office tasks route through
	// EnsureSessionForAgent so runs + advanced-mode reuse one row.
	// prepareSessionForStart also propagates any inherited workspace
	// environment (inherit_parent / shared_group) onto the new session.
	// A manual prepare call has no scheduler-owned Office run identity. Keep the
	// participant slot empty so createStartSession uses the task assignee, while
	// agentProfileID remains the concrete execution profile.
	sessionID, sessionCreated, err := s.prepareSessionForStart(ctx, task, agentProfileID, "", executorID, executorProfileID, workflowStepID)
	if err != nil {
		s.logger.Error("failed to prepare session",
			zap.String("task_id", taskID),
			zap.Error(err))
		return "", err
	}

	// Notify the frontend that a new CREATED session exists. The start path
	// transitions through updateTaskSessionState which broadcasts; the prepare
	// path writes the row directly, so without this the per-task session list
	// stays empty until a manual reload.
	if sessionCreated {
		s.publishSessionCreatedEvent(ctx, taskID, sessionID, workflowStepID)
	}

	if launchWorkspace {
		// Launch workspace infrastructure (agentctl) in the background so the WS response
		// returns the session ID immediately. The frontend navigates to the session page
		// and shows preparation progress via executor.prepare.progress WS events.
		go func() {
			bgCtx := context.Background()
			launchProfileID := agentProfileID
			// This workspace-only launch (StartAgent unset) never starts the
			// agent, so it never reaches "active" itself — the eventual
			// StartCreatedSession call does that. But if a route was claimed
			// below and this launch then fails, nothing else will ever move
			// it off "starting" or "retrying"; the deferred guard covers both
			// failure points uniformly. It only fires while the route is
			// still "starting" or "retrying" (see Engine.MarkActionRequired),
			// so it is a no-op if a concurrent real launch already marked it
			// active.
			var claimedRouteGeneration int64
			launchOwned := false
			defer func() {
				if claimedRouteGeneration > 0 && !launchOwned {
					s.markDynamicRouteActionRequired(bgCtx, sessionID, claimedRouteGeneration, "prepared_session_launch_failed")
				}
			}()
			if s.profileExecutionResolver != nil {
				route, routeErr := s.resolvePreparedSessionDynamicRoute(
					bgCtx, sessionID, launchProfileID, preservePreparedOfficeProfile,
				)
				if routeErr != nil {
					launchSession := route.session
					switch {
					case launchSession == nil:
						s.logger.Warn("failed to reload prepared session for dynamic route resolution",
							zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(routeErr))
					case route.resolutionErr != nil:
						s.recordDynamicRouteResolutionFailure(bgCtx, launchSession, routeErr)
						s.logger.Warn("failed to resolve dynamic route for prepared session",
							zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(routeErr))
					default:
						s.logger.Warn("failed to persist dynamic route for prepared session",
							zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(routeErr))
					}
					_ = s.handleSessionPreparationFailure(bgCtx, taskID, sessionID, routeErr, launchSession)
					return
				}
				launchProfileID = route.launchProfileID
				claimedRouteGeneration = route.claimedRouteGeneration
			}
			prepExec, launchErr := s.executor.LaunchPreparedSession(bgCtx, task, sessionID, executor.LaunchOptions{AgentProfileID: launchProfileID, ExecutorID: executorID, WorkflowStepID: workflowStepID})
			if launchErr != nil {
				if executor.IsSessionStateSwitched(launchErr) {
					// A concurrent workflow session switch owns this session now.
					// This launch is not a failure of its own dynamic route.
					launchOwned = true
					s.logger.Info("prepared session launch superseded by a concurrent workflow session switch",
						zap.String("task_id", taskID),
						zap.String("session_id", sessionID))
					return
				}
				// LaunchAgent failures persist FAILED in the executor. Earlier
				// workspace failures return here and are recorded through the same
				// session-level recovery claim.
				launchErr = s.handleSessionPreparationFailure(bgCtx, taskID, sessionID, launchErr)
				s.logger.Warn("failed to launch workspace for prepared session (file browsing may be unavailable)",
					zap.String("task_id", taskID),
					zap.String("session_id", sessionID),
					zap.Error(launchErr))
				return
			}
			launchOwned = true
			s.markWorkspaceGroupMaterialized(bgCtx, taskID)
			if prepExec != nil {
				s.ensureSessionPRWatch(bgCtx, taskID, prepExec.SessionID, prepExec.WorktreeBranch)
			}
		}()
	}

	s.logger.Info("task session prepared",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID))

	return sessionID, nil
}

type preparedSessionDynamicRoute struct {
	session                *models.TaskSession
	launchProfileID        string
	claimedRouteGeneration int64
	resolutionErr          error
}

// resolvePreparedSessionDynamicRoute keeps the prepared session snapshot and
// its durable route claim under the same ownership as a start that may change
// the logical profile.
func (s *Service) resolvePreparedSessionDynamicRoute(
	ctx context.Context,
	sessionID, launchProfileID string,
	preservePreparedOfficeProfile bool,
) (preparedSessionDynamicRoute, error) {
	route := preparedSessionDynamicRoute{launchProfileID: launchProfileID}
	releaseLifecycleLock := s.acquireSessionLifecycleLock(sessionID)
	defer releaseLifecycleLock()

	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return route, err
	}
	route.session = session
	if strings.TrimSpace(session.AgentProfileID) == "" {
		return route, nil
	}
	resolved, routeClaimed, err := s.resolveExecutionForLaunchSession(ctx, session)
	if err != nil {
		route.resolutionErr = err
		return route, err
	}
	// A non-dynamic profile resolves to itself. An Office session's owner is
	// its agent identity, so only a concrete dynamic choice may replace the
	// prepared execution profile.
	if resolved.ExecutionProfileID == "" ||
		(resolved.ExecutionProfileID == resolved.LogicalProfileID && preservePreparedOfficeProfile) {
		return route, nil
	}
	route.launchProfileID = resolved.ExecutionProfileID
	if !routeClaimed {
		return route, nil
	}
	route.claimedRouteGeneration = resolved.Generation
	applyResolvedExecution(session, resolved)
	if err := s.repo.UpdateTaskSession(ctx, session); err != nil {
		return route, err
	}
	return route, nil
}

type initialPromptPreviewContextKey struct{}

func withInitialPromptPreview(ctx context.Context, preview *models.InitialPromptPreview) context.Context {
	if preview == nil {
		return ctx
	}
	return context.WithValue(ctx, initialPromptPreviewContextKey{}, preview)
}

// preparedSessionSeedFromContext snapshots the initial prompt state before
// session persistence. Validation happens here so a malformed submission
// cannot reach the session transaction.
type adHocPrepareKey struct{}

func preparedSessionSeedFromContext(ctx context.Context) (*models.PreparedSessionSeed, error) {
	seed := &models.PreparedSessionSeed{AdHoc: ctx.Value(adHocPrepareKey{}) == true}
	if preview, ok := ctx.Value(initialPromptPreviewContextKey{}).(*models.InitialPromptPreview); ok {
		seed.InitialPromptPreview = preview
	}
	if submission, ok := ctx.Value(initialPromptSubmissionContextKey{}).(*models.InitialPromptSubmission); ok {
		seed.InitialPromptSubmission = submission
	}
	if seed.Empty() {
		return nil, nil
	}
	if err := seed.Validate(); err != nil {
		return nil, err
	}
	return seed, nil
}

type initialPromptSubmissionContextKey struct{}

func withInitialPromptSubmission(ctx context.Context, submission *models.InitialPromptSubmission) context.Context {
	if submission == nil {
		return ctx
	}
	return context.WithValue(ctx, initialPromptSubmissionContextKey{}, submission)
}

func isInheritParentWorkspace(task *v1.Task) bool {
	if task == nil {
		return false
	}
	mode, _ := workspacePolicyMode(task.Metadata)
	return mode == "inherit_parent"
}

// StartCreatedSession starts agent execution for a task using a session that is in CREATED state.
// This is used when a session was prepared (via PrepareSession) but the agent was not launched,
// and the user now wants to start the agent with a prompt (e.g., from the plan panel or chat).
// When skipMessageRecord is true, only the session state is updated (the caller already stored the user message).
// When planMode is true, plan mode instructions are injected into the prompt and session metadata is set.
// autoStart marks the launch as having been triggered by an automated path
// (only consumed when skipMessageRecord is false — callers that store their
// own message control its metadata directly).
// references contains validated entity references whose exact server-generated
// context block may survive first-turn canonicalization.
//
//nolint:cyclop,funlen,gocognit // Existing complexity inherited from session-lifecycle handling.
func (s *Service) StartCreatedSession(
	ctx context.Context,
	taskID, sessionID, agentProfileID, prompt string,
	skipMessageRecord, planMode, autoStart bool,
	attachments []v1.MessageAttachment,
	references []v1.EntityReference,
) (*executor.TaskExecution, error) {
	return s.startCreatedSession(
		ctx, taskID, sessionID, agentProfileID, prompt,
		skipMessageRecord, planMode, autoStart, attachments, references, "",
		startCreatedSessionOptions{directUserInput: !autoStart},
	)
}

// StartCreatedSessionWithPromptContext starts a prepared session while
// preserving the exact server-generated saved-prompt context prepared by the
// message handler. Direct first turns need this narrow seam because the
// session-start path canonicalizes the prompt again before dispatch.
func (s *Service) StartCreatedSessionWithPromptContext(
	ctx context.Context,
	taskID, sessionID, agentProfileID, prompt string,
	skipMessageRecord, planMode, autoStart bool,
	attachments []v1.MessageAttachment,
	references []v1.EntityReference,
	promptReferenceContext string,
	promptReferencesPrepared bool,
) (*executor.TaskExecution, error) {
	return s.startCreatedSession(
		ctx, taskID, sessionID, agentProfileID, prompt,
		skipMessageRecord, planMode, autoStart, attachments, references, promptReferenceContext,
		startCreatedSessionOptions{
			promptReferencesPrepared: promptReferencesPrepared,
			directUserInput:          !autoStart,
		},
	)
}

// StartCreatedSessionWithPromptContextAndCanvasGuidance starts a prepared
// direct-message session with the exact server-side canvas capability decision
// made while the user message was admitted. This prevents the launch-time
// canonicalizer from producing a prompt that differs from the persisted row.
func (s *Service) StartCreatedSessionWithPromptContextAndCanvasGuidance(
	ctx context.Context,
	taskID, sessionID, agentProfileID, prompt string,
	skipMessageRecord, planMode, autoStart bool,
	attachments []v1.MessageAttachment,
	references []v1.EntityReference,
	promptReferenceContext string,
	promptReferencesPrepared bool,
	canvasGuidanceResolved, includeCanvasGuidance bool,
) (*executor.TaskExecution, error) {
	return s.startCreatedSession(
		ctx, taskID, sessionID, agentProfileID, prompt,
		skipMessageRecord, planMode, autoStart, attachments, references, promptReferenceContext,
		startCreatedSessionOptions{
			canvasGuidanceResolved:   canvasGuidanceResolved,
			includeCanvasGuidance:    includeCanvasGuidance,
			promptReferencesPrepared: promptReferencesPrepared,
			directUserInput:          !autoStart,
		},
	)
}

// StartCreatedSessionWithPromptContextAndCanvasGuidancePreservingDirectPrompt
// starts a prepared direct-message session with a prompt whose visible task
// brief and instruction were already admitted and persisted together.
func (s *Service) StartCreatedSessionWithPromptContextAndCanvasGuidancePreservingDirectPrompt(
	ctx context.Context,
	taskID, sessionID, agentProfileID, prompt string,
	skipMessageRecord, planMode, autoStart bool,
	attachments []v1.MessageAttachment,
	references []v1.EntityReference,
	promptReferenceContext string,
	promptReferencesPrepared bool,
	canvasGuidanceResolved, includeCanvasGuidance bool,
) (*executor.TaskExecution, error) {
	return s.startCreatedSession(
		ctx, taskID, sessionID, agentProfileID, prompt,
		skipMessageRecord, planMode, autoStart, attachments, references, promptReferenceContext,
		startCreatedSessionOptions{
			canvasGuidanceResolved:   canvasGuidanceResolved,
			includeCanvasGuidance:    includeCanvasGuidance,
			promptReferencesPrepared: promptReferencesPrepared,
			preserveDirectPrompt:     true,
			directUserInput:          !autoStart,
		},
	)
}

// StartCreatedSessionWithDeliverySubmission binds a persisted first message
// before the initial prompt can reach agentctl.
func (s *Service) StartCreatedSessionWithDeliverySubmission(
	ctx context.Context,
	taskID, sessionID, agentProfileID, prompt string,
	start DirectPromptStartOptions,
) (*executor.TaskExecution, error) {
	return s.startCreatedSession(
		ctx, taskID, sessionID, agentProfileID, prompt,
		start.SkipMessageRecord, start.PlanMode, start.AutoStart,
		start.Attachments, start.References, start.PromptReferenceContext,
		startCreatedSessionOptions{
			canvasGuidanceResolved:   start.CanvasGuidanceResolved,
			includeCanvasGuidance:    start.IncludeCanvasGuidance,
			promptReferencesPrepared: start.PromptReferencesPrepared,
			preserveDirectPrompt:     start.PreserveDirectPrompt,
			directUserInput:          !start.AutoStart,
			deliverySubmissionID:     start.DeliverySubmissionID,
			deliveryMessageID:        start.DeliverySubmissionID,
		},
	)
}

// startCreatedSessionWithComposedPrompt launches a prepared session from an
// auto-start path whose prompt was already composed and recorded by the
// orchestrator. The ordinary public entry point intentionally applies the
// workflow/config/plan transforms itself; reapplying them here would duplicate
// wrappers and would also fall back to the task description for an empty,
// already-prompted workflow step. Keep this seam private to the auto-start
// admission path so user-initiated starts retain their existing contract.
func (s *Service) startCreatedSessionWithComposedPrompt(
	ctx context.Context,
	taskID, sessionID, agentProfileID, prompt string,
	retryPrompt string,
	promptReferenceContext string,
	skipMessageRecord, planMode, autoStart, initialCreatePrompt bool,
	attachments []v1.MessageAttachment,
	references []v1.EntityReference,
	promptReferencesPrepared bool,
) (*executor.TaskExecution, error) {
	return s.startCreatedSessionWithComposedPromptAndLifecycleOwnership(
		ctx, taskID, sessionID, agentProfileID, prompt, retryPrompt, promptReferenceContext,
		skipMessageRecord, planMode, autoStart, initialCreatePrompt, attachments, references,
		promptReferencesPrepared, startCreatedSessionOptions{},
	)
}

func (s *Service) startCreatedSessionWithComposedPromptAndLifecycleOwnership(
	ctx context.Context,
	taskID, sessionID, agentProfileID, prompt string,
	retryPrompt string,
	promptReferenceContext string,
	skipMessageRecord, planMode, autoStart, initialCreatePrompt bool,
	attachments []v1.MessageAttachment,
	references []v1.EntityReference,
	promptReferencesPrepared bool,
	options startCreatedSessionOptions,
) (*executor.TaskExecution, error) {
	options.initialCreatePrompt = initialCreatePrompt
	options.skipTaskDescriptionFallback = true
	options.promptAlreadyComposed = true
	options.retryPrompt = retryPrompt
	options.promptReferencesPrepared = promptReferencesPrepared
	return s.startCreatedSession(ctx, taskID, sessionID, agentProfileID, prompt,
		skipMessageRecord, planMode, autoStart, attachments, references, promptReferenceContext, options)
}

type startCreatedSessionOptions struct {
	adHoc bool
	// continuesConversation preserves COMPLETED for a successor replacing its active agent.
	continuesConversation          bool
	lifecycleLockHeld              bool
	directUserInput                bool
	onQuickChatStartAttemptClaimed func(string)
	refuseIfAgentRunning           bool
	requiredSessionState           *models.TaskSessionState
	initialCreatePrompt            bool
	beforeInitialPromptDispatch    func() error
	beforeProviderAdmission        func(executionID string) error
	onExecutionAdmitted            func(executionID string)
	acceptInitialPrompt            func(executionID string) bool
	onInitialPromptAccepted        func(executionID string)
	onInitialPromptCompleted       func(executionID string)
	onInitialPromptFailed          func()
	onInitialPromptAdmissionFailed func(error)
	skipTaskDescriptionFallback    bool
	promptAlreadyComposed          bool
	noInitialTurn                  bool
	retryPrompt                    string
	// canvasGuidanceResolved carries the server-side capability projection
	// from message admission. When false, this launch resolves the capability
	// locally because no earlier producer has made a trusted decision.
	canvasGuidanceResolved bool
	includeCanvasGuidance  bool
	// promptReferencesPrepared records that the caller accepted the exact
	// server-owned expansion snapshot, including an empty snapshot.
	promptReferencesPrepared bool
	preserveDirectPrompt     bool
	deliverySubmissionID     string
	deliveryMessageID        string
	deliveryProtocol         string
	deliveryPayloadHash      string
	deliveryClaimUpdater     deliveryClaimUpdater
	// ceilingEntryBinding is carried by a replay and checked at both the
	// admission boundary and immediately before runtime dispatch.
	ceilingEntryBinding *models.CeilingWorkflowEntryBinding
	// origin overrides the autoStart-derived admission origin, for example
	// for an agent-requested start. It round-trips through the replay payload.
	origin launchOrigin
}

//nolint:cyclop,funlen,gocognit // Existing complexity inherited from session-lifecycle handling.
func (s *Service) startCreatedSession(
	ctx context.Context,
	taskID, sessionID, agentProfileID, prompt string,
	skipMessageRecord, planMode, autoStart bool,
	attachments []v1.MessageAttachment,
	references []v1.EntityReference,
	promptReferenceContext string,
	options startCreatedSessionOptions,
) (*executor.TaskExecution, error) {
	if retryLaunchInContext(ctx) == nil && s.automationOwnsRetrySession(ctx, taskID, sessionID) {
		return nil, automation.ErrRetryLaunchUncertain
	}
	origin := options.origin
	if origin == "" {
		origin = originFromAutoStart(autoStart)
	}
	manualTaskID := ""
	if origin == launchOriginManual && retryLaunchInContext(ctx) == nil {
		manualTaskID = taskID
	}
	ctx = models.WithExplicitManualCreation(ctx, manualTaskID)
	if admittedCtx, releaseAdmission, admitErr := s.acquireSessionLaunchAdmission(ctx, sessionID); admitErr != nil {
		return nil, admitErr
	} else {
		defer releaseAdmission()
		ctx = admittedCtx
	}
	if options.requiredSessionState == nil {
		if required, ok := workflowRequiredSessionStateFromContext(ctx); ok {
			options.requiredSessionState = &required
		}
	}

	if !options.lifecycleLockHeld {
		releaseLifecycleLock := s.acquireSessionLifecycleLock(sessionID)
		defer releaseLifecycleLock()
	}
	if options.ceilingEntryBinding == nil {
		options.ceilingEntryBinding = ceilingEntryBindingFromContext(ctx)
	}
	if options.ceilingEntryBinding != nil {
		ctx = withCeilingEntryBinding(ctx, options.ceilingEntryBinding)
	}

	// One GetWorkflowMeta read shared by profile resolution and prompt build.
	ctx = withWorkflowMetaCache(ctx)

	s.logger.Debug("starting created session",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID),
		zap.String("agent_profile_id", agentProfileID))

	// Load and verify session
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get session: %w", err)
	}
	if session.TaskID != taskID {
		return nil, fmt.Errorf("session does not belong to task")
	}
	if options.requiredSessionState != nil && session.State != *options.requiredSessionState {
		return nil, fmt.Errorf(
			"%w: session %s changed from required %s to %s before start admission",
			executor.ErrSessionStateChangedBeforeStart, sessionID, *options.requiredSessionState, session.State,
		)
	}
	// Accept CREATED (normal) or WAITING_FOR_INPUT (after on_turn_start step transition).
	// When the user sends the first message to a prepared session, on_turn_start may fire
	// and move the step, which sets the session to WAITING_FOR_INPUT before we get here.
	if session.State != models.TaskSessionStateCreated && session.State != models.TaskSessionStateWaitingForInput {
		if session.State == models.TaskSessionStateStarting || session.State == models.TaskSessionStateRunning {
			return nil, executor.ErrExecutionAlreadyRunning
		}
		return nil, fmt.Errorf("session is not in CREATED or WAITING_FOR_INPUT state (current: %s)", session.State)
	}
	if err := s.validateClaimedCeilingBinding(ctx, taskID, options.ceilingEntryBinding); err != nil {
		return nil, err
	}
	launchTask, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	profileID := agentProfileID
	if profileID == "" {
		profileID = session.AgentProfileID
	}
	profileID, _, _, err = s.resolveAgentProjectLaunch(
		ctx, launchTask, session, profileID, session.ExecutorID, session.ExecutorProfileID,
	)
	if err != nil {
		return nil, err
	}
	agentProfileID = profileID

	// Office-owned sessions must be started by the scheduler. Reject before
	// resolving profiles or persisting any caller-derived session metadata.
	isOfficeTask, err := s.lookupOfficeTask(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("failed to determine office task status: %w", err)
	}
	if isOfficeTask {
		return nil, errOfficeTaskStartRequiresScheduler
	}

	startPayload := seam2StartCreatedPayload(sessionID, agentProfileID, prompt, skipMessageRecord, planMode, autoStart, attachments, references, promptReferenceContext, options)
	direct := session.IsAdHoc() || options.adHoc
	if direct {
		startPayload["ad_hoc"] = true
	}
	startPayload = s.enrichCeilingLaunchPayload(ctx, taskID, sessionID, startPayload)
	seam2Res, deferred, err := s.admitOrDeferSeam2(ctx, taskID, sessionID, ceilingClaimedReplayOrigin(ctx, taskID, origin), startPayload)
	if err != nil {
		return nil, err
	}
	if deferred {
		return nil, nil
	}
	defer seam2Res.releaseIfNotConsumed()

	if _, err := s.captureWorkflowProfileSnapshot(ctx, taskID, direct); err != nil {
		return nil, err
	}

	// Reserve any pending "start it later" intent for the rest of this start.
	// Taken here rather than just before the launch: everything below persists
	// session state this start owns, and a gate that claims the intent during
	// that work launches its own session alongside it. Deferred release covers
	// every failure path; see deferredLaunchClaim.
	launchClaim := s.claimDeferredLaunchForStart(ctx, taskID)
	defer launchClaim.releaseIfHeld(ctx)

	// Use agent profile from request, fall back to session's stored value.
	effectiveProfileID := agentProfileID
	if effectiveProfileID == "" {
		effectiveProfileID = session.AgentProfileID
	}

	// Resolve the workflow step override / workflow default before the
	// required-profile guard, so a session without its own agent_profile_id
	// inherits the workflow's default agent. resolveEffectiveAgentProfile keeps
	// the caller profile only when neither a step override nor a workflow
	// default applies; either of those overrides a non-empty caller.
	if !direct {
		effectiveProfileID, err = s.resolveEffectiveAgentProfile(ctx, taskID, "", effectiveProfileID, session.AgentProfileID)
	}
	if err != nil {
		return nil, err
	}

	if effectiveProfileID == "" {
		return nil, fmt.Errorf("agent_profile_id is required")
	}
	if s.profileExecutionResolver != nil {
		if err := s.profileExecutionResolver.ValidateProfile(ctx, effectiveProfileID); err != nil {
			return nil, err
		}
	}
	if err := s.refuseMaterializedRouteProfileChange(ctx, session, effectiveProfileID); err != nil {
		return nil, err
	}

	if err := s.applyWorkflowProfileToSession(ctx, session, effectiveProfileID); err != nil {
		return nil, err
	}

	// Schedule new work while preserving the task state for permitted continuations.
	if err := s.scheduleTaskForSessionStart(ctx, taskID, sessionID, options.continuesConversation); err != nil {
		s.logger.Warn("failed to update task state to SCHEDULING",
			zap.String("task_id", taskID),
			zap.Error(err))
		return nil, err
	}

	task, err := s.scheduler.GetTask(ctx, taskID)
	if err != nil {
		return nil, err
	}

	effectivePrompt := prompt
	if !direct && effectivePrompt == "" && !options.skipTaskDescriptionFallback {
		effectivePrompt = task.Description
	}

	// NOTE: on_turn_start is intentionally NOT processed here.
	//   - User-initiated path: dispatchPromptAsync (message_handlers.go) already
	//     calls ProcessOnTurnStart before invoking StartCreatedSession via
	//     forwardMessageAsPrompt, so on_turn_start has already fired.
	//   - Workflow auto-start path: autoStartStepPrompt calls us because the
	//     workflow just transitioned us into this step (via on_turn_complete or
	//     on_enter). Firing on_turn_start again here cascades the workflow back
	//     out before the step's auto-start prompt can be delivered to its agent.
	//
	// However, for the user-initiated path, on_turn_start may have switched the
	// session profile already, in which case the session ID we were called with
	// is now COMPLETED and we need to redirect to the new active session.
	session, err = s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to reload session: %w", err)
	}
	if session.State == models.TaskSessionStateCompleted {
		if direct {
			return nil, executor.ErrSessionStateChangedBeforeStart
		}
		activeSession, activeErr := s.repo.GetActiveTaskSessionByTaskID(ctx, taskID)
		if activeErr != nil || activeSession == nil {
			return nil, fmt.Errorf("session was switched but no active session found: %w", activeErr)
		}
		session = activeSession
		if err := seam2Res.rekeyToSession(ctx, activeSession.ID); err != nil {
			return nil, err
		}
		sessionID = activeSession.ID
		effectiveProfileID = activeSession.AgentProfileID
	}
	s.recordManualOverrideIfAdmitted(ctx, taskID, sessionID, seam2Res.manualOverride, seam2Res.population, seam2Res.populationKnown, seam2Res.ceiling)

	if effectiveProfileID, err = s.resolveDynamicLaunchExecution(ctx, session, effectiveProfileID, true); err != nil {
		return nil, err
	}

	// Apply workflow step prompt wrapping and plan mode injection.
	// Called unconditionally so workflow-step prompt composition (prefix/suffix)
	// applies even when plan mode is not requested.
	// Re-read the task after on_turn_start may have changed the workflow step.
	// Ephemeral tasks skip workflow step processing since they have no workflow.
	dbTask, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("failed to reload task after on_turn_start: %w", err)
	}
	configMode := false
	if cm, ok := session.Metadata["config_mode"].(bool); ok && cm {
		configMode = true
	}
	titleOwner := false
	if !configMode {
		titleOwner, err = s.ClaimTaskTitleSession(ctx, taskID, sessionID)
		if err != nil {
			return nil, fmt.Errorf("failed to claim first-turn task title: %w", err)
		}
	}
	ctx, err = s.executor.PrepareMCPLaunch(ctx, taskID, session, true)
	if err != nil {
		return nil, fmt.Errorf("prepare built-in MCP launch: %w", err)
	}
	planModeActive := planMode
	if !options.promptAlreadyComposed {
		promptStepID := dbTask.WorkflowStepID
		if direct {
			promptStepID = ""
		}
		var generatedPromptReferenceContext string
		effectivePrompt, planModeActive, generatedPromptReferenceContext = s.applyWorkflowAndPlanModeWithPromptContextOptions(
			ctx, effectivePrompt, taskID, sessionID, promptStepID,
			planMode, task.IsEphemeral, session.IsPassthrough, workflowPromptOptions{
				trustedPromptContext:     promptReferenceContext,
				promptReferencesPrepared: options.promptReferencesPrepared,
				preserveDirectPrompt:     options.preserveDirectPrompt,
			},
		)
		if generatedPromptReferenceContext != "" {
			// The workflow helper preserves a direct message's acceptance-time
			// context. Auto-started workflow prompts have no prior context, so their
			// launch-time expansion becomes the trusted value here.
			promptReferenceContext = generatedPromptReferenceContext
		}
	}

	// Inject config context for config-mode sessions (dedicated settings chat)
	if configMode {
		if !options.promptAlreadyComposed {
			effectivePrompt = sysprompt.InjectConfigContext(sessionID, effectivePrompt)
		}
	}

	// Wrap the first prompt with the Kandev MCP system block. See the
	// matching block in startTask for the rationale (DB stores wrapped form;
	// Message.ToAPI strips for display). The injectors canonicalize any upstream
	// wrap from current server state before launch.
	// Passthrough profiles skip the wrap: the prompt is typed straight into the
	// agent CLI's TTY and the user sees it verbatim — they don't want a wall of
	// MCP-tool boilerplate prepended to "hello".
	includeCanvasGuidance := false
	includeHomeCardGuidance := false
	if (effectivePrompt != "" || len(attachments) > 0) && !isOfficeTask && !session.IsPassthrough && !configMode {
		if options.canvasGuidanceResolved {
			includeCanvasGuidance = options.includeCanvasGuidance
		} else {
			includeCanvasGuidance, err = s.taskSessionCanvasGuidanceEnabled(ctx, taskID, session, true)
			if err != nil {
				return nil, fmt.Errorf("failed to resolve canvas prompt capability: %w", err)
			}
		}
		includeHomeCardGuidance, err = s.taskSessionHomeCardGuidanceEnabled(ctx, taskID, session, true)
		if err != nil {
			return nil, fmt.Errorf("failed to resolve Home card prompt capability: %w", err)
		}
	}
	if effectivePrompt != "" || len(attachments) > 0 {
		effectivePrompt = s.wrapCreatedSessionPrompt(
			ctx, effectivePrompt, taskID, sessionID, session, dbTask,
			isOfficeTask, configMode, titleOwner, includeCanvasGuidance, includeHomeCardGuidance, references, promptReferenceContext,
		)
	}
	if err := s.validateClaimedCeilingBinding(ctx, taskID, options.ceilingEntryBinding); err != nil {
		return nil, err
	}

	executorID := session.ExecutorID

	// Cache the raw prompt so a transient-provider-error (529) retry can
	// re-drive this first turn — initial launches bypass PromptTask.
	retryPrompt := prompt
	if options.promptAlreadyComposed {
		retryPrompt = options.retryPrompt
	}
	s.rememberTurnPromptWithAccepted(
		sessionID, retryPrompt, "", planMode, attachments, options.deliveryMessageID, nil, direct,
	)

	mcpMode := ""
	if isOfficeTask {
		mcpMode = executor.McpModeOffice
	}
	var initialTurnID string
	var initialTurnCreated bool
	if !options.noInitialTurn {
		initialTurnID, initialTurnCreated = s.startTurnForSessionWithOwnership(ctx, sessionID)
	}
	ctx = bindWorkflowStartPromptAttemptTurn(ctx, initialTurnID)
	if err := s.validateClaimedCeilingBinding(ctx, taskID, options.ceilingEntryBinding); err != nil {
		if initialTurnCreated {
			s.completeTurnIfCurrent(ctx, sessionID, initialTurnID)
		}
		return nil, err
	}
	if options.initialCreatePrompt && session.IsPassthrough {
		s.armInitialCreatePromptPassthroughForLaunch(ctx, session, initialTurnID)
		defer func() {
			if err != nil {
				s.retireInitialCreatePromptPassthroughForQueue(
					session.ID,
					session.QueueIncarnationID,
					initialTurnID,
					s.promptGenerationForSession(ctx, session.ID),
				)
			}
		}()
	}
	launchOptions := executor.LaunchOptions{
		AgentProfileID:           effectiveProfileID,
		ExecutorID:               executorID,
		RequiredSessionState:     options.requiredSessionState,
		Prompt:                   effectivePrompt,
		StartAgent:               true,
		RefuseIfAgentRunning:     options.refuseIfAgentRunning,
		McpMode:                  mcpMode,
		Attachments:              attachments,
		TurnID:                   initialTurnID,
		OnExecutionAdmitted:      options.onExecutionAdmitted,
		OnStartAttemptClaimed:    options.onQuickChatStartAttemptClaimed,
		OnInitialPromptCompleted: options.onInitialPromptCompleted,
	}
	if err := s.configureInitialPromptDispatch(
		ctx, taskID, session, initialTurnID, initialTurnCreated, effectivePrompt, attachments, options, &launchOptions,
	); err != nil {
		return nil, err
	}
	if effectivePrompt != "" || len(attachments) > 0 || options.deliverySubmissionID != "" {
		s.configureInitialDeliveryAdmission(session, options, &launchOptions)
	}
	if options.initialCreatePrompt && session.IsPassthrough {
		originalExecutionAdmitted := launchOptions.OnExecutionAdmitted
		launchOptions.OnExecutionAdmitted = func(executionID string) {
			s.bindInitialCreatePromptPassthroughExecution(ctx, sessionID, initialTurnID, executionID)
			if originalExecutionAdmitted != nil {
				originalExecutionAdmitted(executionID)
			}
		}
	}
	execution, err := s.launchPreparedSessionWithDynamicFallback(ctx, task, sessionID, launchOptions)
	if err != nil {
		if errors.Is(err, ErrSessionRecoveryRequired) {
			return nil, err
		}
		if errors.Is(err, executor.ErrExecutionAlreadyRunning) ||
			errors.Is(err, executor.ErrSessionStateChangedBeforeStart) ||
			isCreatedAutoStartContinuationSuperseded(ctx, err) {
			if initialTurnCreated {
				s.completeTurnIfCurrent(ctx, sessionID, initialTurnID)
			}
			return nil, err
		}
		// The executor persists LaunchAgent failures. Cover earlier prepared-session
		// failures here; the session-level claim makes either completion order safe.
		if initialTurnCreated {
			s.completeFailedLaunchTurnIfCurrent(ctx, sessionID, initialTurnID)
		}
		return nil, s.handleSessionLaunchFailure(ctx, taskID, sessionID, err)
	}

	// Record the initial user message and set plan mode metadata after launch.
	// Note: we do NOT set session state here — the executor sets it to STARTING,
	// and event handlers (handleAgentReady) transition it to WAITING_FOR_INPUT.
	s.postLaunchCreated(ctx, taskID, sessionID, effectivePrompt, skipMessageRecord, planModeActive, autoStart,
		options.directUserInput && origin == launchOriginManual && !autoStart, attachments)

	// The agent is running, so the reservation becomes a consumption.
	launchClaim.consume(ctx)
	seam2Res.consume()

	// Ensure a PR watch exists so the poller can detect PRs created by the agent.
	// PrepareTaskSession may have already created one, but if that goroutine failed
	// or hadn't completed, this guarantees coverage.
	go s.ensureSessionPRWatch(context.Background(), taskID, execution.SessionID, execution.WorktreeBranch)

	return execution, nil
}

func (s *Service) configureInitialPromptDispatch(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	turnID string,
	turnCreated bool,
	prompt string,
	attachments []v1.MessageAttachment,
	options startCreatedSessionOptions,
	launchOptions *executor.LaunchOptions,
) error {
	if prompt == "" && len(attachments) == 0 {
		return nil
	}
	if admit := autoStartStepPromptAdmissionFromContext(ctx); admit != nil {
		if err := admit(); err != nil {
			if turnCreated {
				s.completeTurnIfCurrent(ctx, sessionID(session), turnID)
			}
			return err
		}
	}
	if options.beforeInitialPromptDispatch != nil {
		if err := options.beforeInitialPromptDispatch(); err != nil {
			if turnCreated {
				s.completeTurnIfCurrent(ctx, session.ID, turnID)
			}
			return err
		}
	}
	snapshot := s.captureInterruptedTaskWarning(ctx, taskID, session, "", turnID, turnID)
	var admittedExecutionMu sync.Mutex
	var admittedExecutionID string
	if snapshot.captured {
		originalExecutionAdmitted := launchOptions.OnExecutionAdmitted
		launchOptions.OnExecutionAdmitted = func(executionID string) {
			admittedExecutionMu.Lock()
			admittedExecutionID = executionID
			admittedExecutionMu.Unlock()
			if originalExecutionAdmitted != nil {
				originalExecutionAdmitted(executionID)
			}
		}
	}
	originalPromptAccepted := options.onInitialPromptAccepted
	launchOptions.OnInitialPromptAccepted = originalPromptAccepted
	if snapshot.captured || options.acceptInitialPrompt != nil {
		launchOptions.OnInitialPromptAccepted = func(executionID string) {
			if options.acceptInitialPrompt != nil && !options.acceptInitialPrompt(executionID) {
				return
			}
			if originalPromptAccepted != nil {
				originalPromptAccepted(executionID)
			}
			if !snapshot.captured {
				return
			}
			admittedExecutionMu.Lock()
			expectedExecutionID := admittedExecutionID
			admittedExecutionMu.Unlock()
			if expectedExecutionID == "" || expectedExecutionID != executionID {
				return
			}
			s.resolveInterruptedTaskWarningAfterPromptAcceptance(
				ctx, snapshot, executionID, turnID, turnID,
			)
		}
	}
	launchOptions.OnInitialPromptFailed = options.onInitialPromptFailed
	if options.beforeProviderAdmission != nil {
		launchOptions.BeforeInitialPromptDispatch = func(_ context.Context, executionID, _ string, _ []v1.MessageAttachment) error {
			return options.beforeProviderAdmission(executionID)
		}
	}
	if attempt := workflowStartPromptAttemptFromContext(ctx); attempt != nil && attempt.cancellationFence != nil {
		previous := launchOptions.BeforeInitialPromptDispatch
		launchOptions.BeforeInitialPromptDispatch = func(
			admissionCtx context.Context, executionID, prompt string, attachments []v1.MessageAttachment,
		) error {
			if err := s.validatePromptCancellationFence(sessionID(session), attempt.cancellationFence); err != nil {
				return markPromptAdmissionRejected(fmt.Errorf("%w: %w", ErrCeilingLaunchSuperseded, err))
			}
			if previous != nil {
				return previous(admissionCtx, executionID, prompt, attachments)
			}
			return nil
		}
	}
	if admit := autoStartStepPromptAdmissionFromContext(ctx); admit != nil {
		previous := launchOptions.BeforeInitialPromptDispatch
		launchOptions.BeforeInitialPromptDispatch = func(admissionCtx context.Context, executionID, prompt string, attachments []v1.MessageAttachment) error {
			if err := admit(); err != nil {
				restoreAutoStartStepPromptHandoff(ctx)
				return markPromptAdmissionRejected(err)
			}
			if previous != nil {
				return previous(admissionCtx, executionID, prompt, attachments)
			}
			return nil
		}
	}
	return nil
}

// wrapCreatedSessionPrompt adds the first-turn context for a prepared session.
// Passthrough sessions intentionally receive only the short pending-title
// instruction; structured sessions receive the normal task or Office block.
func (s *Service) wrapCreatedSessionPrompt(
	ctx context.Context,
	prompt, taskID, sessionID string,
	session *models.TaskSession,
	dbTask *models.Task,
	isOfficeTask, configMode, titleOwner, includeCanvasGuidance, includeHomeCardGuidance bool,
	references []v1.EntityReference,
	promptReferenceContext string,
) string {
	prompt, pullRequestTargetContext := s.addTaskPullRequestTargetContext(
		ctx, taskID, prompt, session.IsPassthrough,
	)
	referenceContext := EntityReferenceContext(references)
	switch {
	case session.IsPassthrough:
		if !configMode && titleOwner {
			return sysprompt.PendingTaskTitlePassthroughInstruction() + "\n\n" + prompt
		}
		return prompt
	case isOfficeTask:
		return sysprompt.InjectOfficeContextWithPackages(
			taskID, sessionID, prompt, sysprompt.OfficeContextOptions{
				IncludePostMessageTool: s.postMessageGuidance(ctx, taskID, sessionID),
				BuiltinPackages:        preparedBuiltinPackages(ctx, taskID, sessionID),
			},
			referenceContext, promptReferenceContext, pullRequestTargetContext,
		)
	case dbTask.Origin == models.TaskOriginCoordinator:
		return s.wrapCoordinatorStandingInstructions(ctx, prompt, dbTask)
	default:
		return sysprompt.InjectKandevContextWithOptions(taskID, sessionID, prompt, sysprompt.KandevContextOptions{
			BuiltinPackages:                  preparedBuiltinPackages(ctx, taskID, sessionID),
			IncludeCoordinatorTaskControls:   !configMode,
			IncludeTaskTitleTool:             !configMode && titleOwner,
			IncludeCanvasGuidance:            includeCanvasGuidance,
			IncludeHomeCardGuidance:          includeHomeCardGuidance,
			WorkspaceID:                      dbTask.WorkspaceID,
			IncludeTaskChangeRequestGuidance: !configMode,
			IncludeWorktreeAdoption:          s.worktreeAdoptionGuidance(ctx, taskID, sessionID),
			Autopilot:                        dbTask.Autopilot,
			IncludeUserQuestionTool:          !dbTask.Autopilot && !session.IsPassthrough,
			IncludeParentQuestionTool:        dbTask.Autopilot && dbTask.ParentID != "",
			IncludePostMessageTool:           s.postMessageGuidance(ctx, taskID, sessionID),
		}, referenceContext, promptReferenceContext, pullRequestTargetContext)
	}
}

// handleSessionLaunchFailure covers launch and resume failures that have not
// already won terminal bookkeeping. The state CAS makes it safe as an
// idempotent fallback when executor bookkeeping did run.
func (s *Service) handleSessionLaunchFailure(
	ctx context.Context,
	taskID, sessionID string,
	launchErr error,
	preloadedSession ...*models.TaskSession,
) error {
	return s.handleSessionLaunchFailureWithRetry(ctx, taskID, sessionID, launchErr, true, preloadedSession...)
}

func (s *Service) handleSessionPreparationFailure(
	ctx context.Context,
	taskID, sessionID string,
	launchErr error,
	preloadedSession ...*models.TaskSession,
) error {
	return s.handleSessionLaunchFailureWithRetry(ctx, taskID, sessionID, launchErr, false, preloadedSession...)
}

func (s *Service) handleSessionLaunchFailureWithRetry(
	ctx context.Context,
	taskID, sessionID string,
	launchErr error,
	allowTransientRetry bool,
	preloadedSession ...*models.TaskSession,
) error {
	failureCtx := context.WithoutCancel(ctx)
	if isFixedProfileSuspendedError(launchErr) {
		return launchErr
	}
	// A workflow profile switch parks its source session while a replacement
	// session takes over. The losing launch must exit silently: failing the
	// task here would abort the switch and surface a spurious toast.
	if executor.IsSessionStateSwitched(launchErr) {
		s.logger.Info("ignoring launch superseded by a concurrent workflow session switch",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID))
		return routingerr.SanitizeError(launchErr)
	}
	// A retryable recovery-guard refusal is a temporary deferral, not a
	// terminal launch failure. Preserve the session, task, open turns, and
	// queue so the same attempt can be retried once reconciliation finishes.
	if isRetryableSessionRecoveryGuardError(launchErr) {
		return routingerr.SanitizeError(launchErr)
	}
	if recordErr := s.recordSessionRecoveryBlock(failureCtx, sessionID, "interactive", launchErr); recordErr != nil {
		s.logger.Warn("failed to persist session recovery block",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(recordErr))
	}
	safeErr := routingerr.SanitizeError(launchErr)
	if owned, _ := ctx.Value(continuationOwnedContextKey{}).(bool); owned {
		return safeErr
	}
	// A launch failure cannot produce a retryable prompt lifecycle. Release the
	// replay payload here so an early admission or startup failure does not keep
	// attachment data alive until a later session event.
	s.clearTransientRetryState(sessionID)
	sessionFailed, taskFailed, failedSession := s.recordSessionLaunchFailure(
		failureCtx, taskID, sessionID, safeErr, preloadedSession...,
	)
	if allowTransientRetry && sessionFailed && taskFailed {
		s.scheduleTransientLaunchRetryForFailure(
			failureCtx, taskID, sessionID, safeErr, transientLaunchIdentity(failedSession),
		)
	}
	return safeErr
}

// recordSessionLaunchFailure transitions a still-active session to FAILED and
// updates the task only while the same failed session still owns it. Typed
// launch-error persistence belongs to the executor's session transition.
// It reports whether the session and the task were durably transitioned.
func (s *Service) recordSessionLaunchFailure(ctx context.Context, taskID, sessionID string, launchErr error, preloadedSession ...*models.TaskSession) (sessionFailed, taskFailed bool, failedSession *models.TaskSession) {
	failedSession, changed := s.updateTaskSessionStateWithHook(
		ctx, taskID, sessionID, models.TaskSessionStateFailed, launchErr.Error(), false,
		nil, preloadedSession...,
	)
	retired := s.retireStartingConfigCapture(ctx, sessionID, false)
	if !changed {
		return false, false, nil
	}
	if retired {
		refreshed, err := s.repo.GetTaskSession(ctx, sessionID)
		if err != nil || refreshed == nil {
			return false, false, nil
		}
		if _, preserved := transientLaunchIdentityAfterRetirement(failedSession, refreshed, false); !preserved {
			return false, false, nil
		}
		failedSession = refreshed
	}
	updated, err := s.updateTaskStateForEarlyLaunchFailure(ctx, taskID, sessionID)
	if err != nil {
		s.logger.Warn("failed to update task state to FAILED after early launch error",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
		return true, false, failedSession
	}
	if !updated {
		return true, false, failedSession
	}
	s.processParentChildrenCompletedForTaskState(ctx, taskID, v1.TaskStateFailed)
	return true, true, failedSession
}

func (s *Service) updateTaskStateForEarlyLaunchFailure(
	ctx context.Context,
	taskID, sessionID string,
) (bool, error) {
	if updater, ok := s.taskRepo.(primarySessionTaskStateUpdater); ok {
		return updater.UpdateTaskStateIfPrimarySessionState(
			ctx, taskID, sessionID, models.TaskSessionStateFailed, v1.TaskStateFailed,
		)
	}
	// Lightweight test repositories predate the primary-aware extension.
	return s.taskRepo.UpdateTaskStateIfSessionState(
		ctx, taskID, sessionID, models.TaskSessionStateFailed, v1.TaskStateFailed,
	)
}

func (s *Service) reconcileTaskStateForEarlyLaunchFailure(
	ctx context.Context,
	taskID, sessionID string,
	state v1.TaskState,
) error {
	if state != v1.TaskStateFailed {
		return fmt.Errorf("unsupported early launch task state %q", state)
	}
	updated, err := s.updateTaskStateForEarlyLaunchFailure(ctx, taskID, sessionID)
	if err != nil || !updated {
		return err
	}
	s.processParentChildrenCompletedForTaskState(ctx, taskID, state)
	return nil
}

func (s *Service) scheduleTaskForSession(ctx context.Context, taskID, sessionID string) error {
	return s.scheduleTaskForSessionStart(ctx, taskID, sessionID, false)
}

func (s *Service) scheduleTaskForSessionStart(
	ctx context.Context,
	taskID, sessionID string,
	continuesConversation bool,
) error {
	s.taskRuntimeStateMu.Lock()
	defer s.taskRuntimeStateMu.Unlock()

	session, otherPrimary, err := s.sessionForTaskScheduling(ctx, taskID, sessionID)
	if err != nil {
		return err
	}
	return s.scheduleTaskStateForSession(ctx, taskID, sessionID, session, otherPrimary, continuesConversation)
}

func (s *Service) sessionForTaskScheduling(
	ctx context.Context,
	taskID, sessionID string,
) (*models.TaskSession, bool, error) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, false, err
	}
	if session == nil {
		return nil, false, fmt.Errorf("%w: agent session not found: %s", models.ErrTaskSessionNotFound, sessionID)
	}
	if session.State != models.TaskSessionStateCreated &&
		session.State != models.TaskSessionStateWaitingForInput {
		if isTerminalSessionState(session.State) {
			return nil, false, &executor.SessionStateSupersededError{SessionID: session.ID, State: session.State}
		}
		return nil, false, fmt.Errorf("session %s is %s; cannot schedule task", session.ID, session.State)
	}
	// While another session owns the primary role, a secondary start must not
	// move the task card to SCHEDULING, because a refusal on that attempt has
	// no task state to restore and would strand the card there. A legacy
	// session with no elected primary keeps the existing scheduling behavior.
	otherPrimary := false
	if !session.IsPrimary {
		sessions, listErr := s.repo.ListTaskSessions(ctx, taskID)
		if listErr != nil {
			return nil, false, fmt.Errorf("list task sessions before scheduling: %w", listErr)
		}
		for _, candidate := range sessions {
			if candidate != nil && candidate.IsPrimary && candidate.ID != session.ID {
				otherPrimary = true
				break
			}
		}
	}
	return session, otherPrimary, nil
}

func (s *Service) scheduleTaskStateForSession(
	ctx context.Context,
	taskID, sessionID string,
	session *models.TaskSession,
	otherPrimary, continuesConversation bool,
) error {
	task, err := s.getTaskForSessionScheduling(ctx, taskID)
	if err != nil {
		return err
	}
	if taskStateAllowsSessionStartWithoutScheduling(task.State, continuesConversation) {
		return nil
	}
	if !taskStateCanEnterScheduling(task.State) {
		return fmt.Errorf("task %s is %s; cannot schedule session %s", taskID, task.State, sessionID)
	}
	if otherPrimary {
		return nil
	}
	// A prepared session can remain non-primary after legacy rows lost their
	// primary. Promote it before scheduling so a later failure can reconcile
	// the task through the primary-aware write.
	if !session.IsPrimary {
		if err := s.SetPrimarySession(ctx, session.ID); err != nil {
			return fmt.Errorf("promote secondary session before scheduling: %w", err)
		}
		session.IsPrimary = true
	}
	updated, err := s.taskRepo.UpdateTaskStateIfCurrentIn(ctx, taskID, v1.TaskStateScheduling, []v1.TaskState{task.State})
	if err != nil || updated {
		return err
	}
	task, err = s.getTaskForSessionScheduling(ctx, taskID)
	if err != nil {
		return err
	}
	if taskStateAllowsSessionStartWithoutScheduling(task.State, continuesConversation) {
		return nil
	}
	return fmt.Errorf("task %s is %s; cannot schedule session %s", taskID, task.State, sessionID)
}

func (s *Service) getTaskForSessionScheduling(ctx context.Context, taskID string) (*v1.Task, error) {
	task, err := s.taskRepo.GetTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if task == nil {
		return nil, fmt.Errorf("task not found: %s", taskID)
	}
	return task, nil
}

func taskStateCanEnterScheduling(state v1.TaskState) bool {
	// Failed attempts may restart; terminal completed and cancelled tasks remain fenced.
	switch state {
	case "", v1.TaskStateTODO, v1.TaskStateCreated, v1.TaskStateReview, v1.TaskStateFailed:
		return true
	default:
		return false
	}
}

func taskStateAllowsSessionStartWithoutScheduling(state v1.TaskState, continuesConversation bool) bool {
	switch state {
	case v1.TaskStateScheduling, v1.TaskStateInProgress:
		return true
	case v1.TaskStateCompleted:
		return continuesConversation
	default:
		return false
	}
}

func (s *Service) promoteSessionIfTaskHasNoPrimary(ctx context.Context, taskID string, session *models.TaskSession) {
	if session == nil || session.IsPrimary {
		return
	}
	sessions, err := s.repo.ListTaskSessions(ctx, taskID)
	if err != nil {
		s.logger.Warn("failed to inspect task sessions for missing primary",
			zap.String("task_id", taskID),
			zap.String("session_id", session.ID),
			zap.Error(err))
		return
	}
	for _, existing := range sessions {
		if existing.IsPrimary {
			return
		}
	}
	if err := s.SetPrimarySession(ctx, session.ID); err != nil {
		s.logger.Warn("failed to promote workflow session as primary",
			zap.String("task_id", taskID),
			zap.String("session_id", session.ID),
			zap.Error(err))
		return
	}
	session.IsPrimary = true
}

// postLaunchCreated handles post-launch bookkeeping for a created session:
// records the initial user message (unless skipped) and sets plan mode metadata.
// It does NOT modify session state — the executor sets STARTING, and event handlers
// (handleAgentReady) handle the transition to WAITING_FOR_INPUT.
// autoStart marks the message as having been created by an automated trigger
// (preserved through to recordInitialMessage's auto_start metadata tag); the
// flag is only consumed when skipMessage is false (callers that store their
// own message control its metadata directly).
func (s *Service) postLaunchCreated(
	ctx context.Context,
	taskID, sessionID, prompt string,
	skipMessage, planModeActive, autoStart, directUserInput bool,
	attachments []v1.MessageAttachment,
) {
	if !skipMessage {
		s.recordInitialMessage(ctx, taskID, sessionID, prompt, planModeActive, autoStart, directUserInput, attachments)
	}

	if planModeActive {
		sess, err := s.repo.GetTaskSession(ctx, sessionID)
		if err == nil {
			s.setSessionPlanMode(ctx, sess, true)
		}
	}
}

// StartTask manually starts agent execution for a task.
// If workflowStepID is provided and workflowStepGetter is set, the prompt will be built
// using the step's prompt_prefix + base prompt + prompt_suffix, and plan mode will be
// applied if the step has plan_mode enabled.
// If planMode is true and the workflow step doesn't already apply plan mode,
// default plan mode instructions are injected into the prompt.
// autoStart marks the launch as having been triggered by an automated path
// (PR/issue/Jira/Linear watch, workflow auto-start) rather than direct user
// input — the seed prompt is tagged so the github cleanup loop can tell
// "agent ran on its own" from "user actually engaged".
func (s *Service) StartTask(ctx context.Context, taskID string, agentProfileID string, executorID string, executorProfileID string, priority string, prompt string, workflowStepID string, planMode, autoStart bool, attachments []v1.MessageAttachment) (*executor.TaskExecution, error) {
	return s.startTask(ctx, taskID, agentProfileID, executorID, executorProfileID, priority, prompt, workflowStepID, planMode, autoStart, attachments, startTaskOptions{})
}

// StartTaskWithEnv starts a task and carries launch-scoped environment variables
// through to the agent runtime. Existing StartTask callers keep the old behavior.
func (s *Service) StartTaskWithEnv(ctx context.Context, taskID string, agentProfileID string, executorID string, executorProfileID string, priority string, prompt string, workflowStepID string, planMode, autoStart bool, attachments []v1.MessageAttachment, env map[string]string) (*executor.TaskExecution, error) {
	return s.startTask(ctx, taskID, agentProfileID, executorID, executorProfileID, priority, prompt, workflowStepID, planMode, autoStart, attachments, startTaskOptions{Env: env})
}

// StartTaskWithEnvAndSkills starts a task with launch-scoped environment and
// skills selected by the Office run rather than by the durable profile.
//
// The Office task starter uses this legacy interface when it cannot pass the
// richer launch context. It always passes autoStart=false, so the origin is
// forced here rather than trusted from autoStart.
func (s *Service) StartTaskWithEnvAndSkills(ctx context.Context, taskID string, agentProfileID string, executorID string, executorProfileID string, priority string, prompt string, workflowStepID string, planMode, autoStart bool, attachments []v1.MessageAttachment, env map[string]string, additionalSkillSlugs []string) (*executor.TaskExecution, error) {
	return s.startTask(ctx, taskID, agentProfileID, executorID, executorProfileID, priority, prompt, workflowStepID, planMode, autoStart, attachments, startTaskOptions{
		Env:                  env,
		AdditionalSkillSlugs: append([]string(nil), additionalSkillSlugs...),
		Origin:               launchOriginAutomatic,
	})
}

// StartTaskWithLaunchContext starts an Office task with its complete launch
// context, including the immutable run that caused this execution.
func (s *Service) StartTaskWithLaunchContext(
	ctx context.Context, taskID, agentProfileID string, launch executor.LaunchContext,
) (*executor.TaskExecution, error) {
	options := startTaskOptions{
		Env:                  launch.Env,
		AdditionalSkillSlugs: append([]string(nil), launch.AdditionalSkillSlugs...),
		CausingRunID:         launch.CausingRunID,
		SessionPrepared:      launch.SessionPrepared,
		TargetSessionID:      launch.TargetSessionID,
		ExcludedProviders:    append([]string(nil), launch.ExcludedProviders...),
		SetExcludedProviders: true,
		// Office selected this execution. Keep it automatic for admission
		// policy even though the outer start path uses autoStart=false.
		Origin: launchOriginAutomatic,
	}
	return s.startTask(ctx, taskID, agentProfileID,
		launch.ExecutorID, launch.ExecutorProfileID, launch.Priority,
		launch.Prompt, launch.WorkflowStepID, launch.PlanMode, false,
		launch.Attachments, options)
}

// startTaskOptions carries the optional, server-only launch inputs that only
// some callers supply. Keeping them in one struct avoids growing startTask's
// already long positional parameter list for every new orthogonal concern.
type startTaskOptions struct {
	AdHoc                bool
	reusePreparedPrimary bool
	// onAccepted reports that every synchronous check passed and the session
	// exists. Later errors are recorded on that session.
	onAccepted func(sessionID, agentProfileID string) error
	// ProfileExplicit marks a non-empty profile selected through an explicit
	// selector-backed choice. It bypasses workflow-step profile resolution for
	// this new session.
	// Explicit MCP spawns also set this flag to bypass workflow session-target
	// routing while retaining normal defaults for an empty profile.
	ProfileExplicit bool
	// Env holds launch-scoped environment variables for the agent runtime.
	Env map[string]string
	// AdditionalSkillSlugs are materialized for this launch in addition to the
	// profile's durable skill selection.
	AdditionalSkillSlugs []string
	// CausingRunID is the trusted Office run that initiated this task-owned
	// execution. It is kept separate from runtime ownership's RunID.
	CausingRunID string
	// SessionPrepared binds the Office run to the prepared session before the
	// first prompt is dispatched.
	SessionPrepared func(context.Context, string) error
	// SpawnOrigin is set when another agent session spawned this launch; it
	// produces the spawner-attribution system block on the first turn.
	SpawnOrigin *SpawnOrigin
	// PreserveWorkflowSourceBinding marks a spawn_session_kandev launch. The
	// helper session receives the prompt but must not become the workflow
	// step's recorded recipient for later explicit targets.
	PreserveWorkflowSourceBinding bool
	// EntryOptions carries one-shot workflow-move overrides for a fresh
	// auto-started session. The profile override is applied via the profile
	// argument (with ProfileExplicit); the instructions are appended once to the
	// composed workflow prompt below because the prompt is rebuilt from the
	// durable step by ID and cannot see a transient step overlay.
	EntryOptions *workflowmove.EntryOptions
	// WorkflowEntryID pins source bindings and explicit route retries to the
	// immutable step-entry ledger row that initiated an automatic launch.
	WorkflowEntryID int64
	// Origin overrides the automatic/manual classification the session ceiling
	// would otherwise derive from autoStart (AC-13a). It exists for callers
	// AC-13d names, whose autoStart=false does not mean a human asked for this
	// process to start now: an Office scheduler launch only chose a provider.
	// Zero value means "derive from autoStart".
	Origin launchOrigin
	// AgentRequested preserves explicit MCP task-start intent independently of
	// the automatic capacity class carried by Origin.
	AgentRequested bool
	// AutomationRun names the admitted automation run this start serves. A
	// start queued by the session ceiling persists it so the replay binds the
	// session and turn it creates to that run.
	AutomationRun *automationRunLaunch
	// ceilingEntryBinding is set only by a replay that owns a persisted
	// workflow-entry record. The start path rechecks it immediately before
	// runtime admission so a stale route cannot dispatch the old payload.
	ceilingEntryBinding *models.CeilingWorkflowEntryBinding
	// MCPServerIDs replaces the selections for the task session. Nil means the
	// caller did not request a session-scoped change.
	MCPServerIDs []string
	// TargetSessionID pins the launch to an exact existing session instead of
	// selecting the task/agent primary. The comment admission layer uses it so
	// a reply cannot be redirected to another conversation.
	TargetSessionID string
	// ExcludedProviders are provider IDs this launch must not use.
	ExcludedProviders []string
	// SetExcludedProviders replaces the durable session exclusion key even when
	// ExcludedProviders is empty, clearing a stale exclusion from an earlier run.
	SetExcludedProviders bool
}

func (s *Service) prepareExplicitWorkflowStartRoute(
	ctx context.Context,
	taskID string,
	workflowSessionConfigStepID string,
	entryIDs ...int64,
) (*models.TaskSession, string, *models.WorkflowSessionRoute, error) {
	selectedSession, profileID, route, err := s.resolveExplicitWorkflowStartRoute(ctx, taskID, workflowSessionConfigStepID, nil, entryIDs...)
	if err != nil {
		return nil, "", nil, err
	}
	return s.prepareSelectedWorkflowStartRoute(ctx, taskID, selectedSession, profileID, route)
}

func (s *Service) prepareSelectedWorkflowStartRoute(
	ctx context.Context, taskID string, selectedSession *models.TaskSession, profileID string, route *models.WorkflowSessionRoute,
) (*models.TaskSession, string, *models.WorkflowSessionRoute, error) {
	if route == nil {
		return selectedSession, profileID, nil, nil
	}
	if s.profileExecutionResolver != nil {
		if err := s.profileExecutionResolver.ValidateProfile(ctx, profileID); err != nil {
			return nil, "", nil, err
		}
	}

	if selectedSession != nil || !s.supportsAtomicWorkflowSessionRouteCreation() {
		if err := s.persistWorkflowSessionRoute(ctx, taskID, *route); err != nil {
			return nil, "", nil, err
		}
	}
	return selectedSession, profileID, route, nil
}

func (s *Service) promoteSelectedExplicitWorkflowSession(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	route *models.WorkflowSessionRoute,
) (string, bool, error) {
	if err := s.preflightWorkflowSessionTarget(ctx, taskID, session); err != nil {
		return "", false, err
	}
	var promoted bool
	var err error
	if route != nil {
		promoted, err = s.promoteWorkflowSessionRoute(ctx, taskID, session, route)
	} else {
		promoted, err = s.setNonterminalSessionPrimary(ctx, session.ID)
	}
	if err != nil {
		return "", false, fmt.Errorf("promote explicit workflow session: %w", err)
	}
	if !promoted {
		return "", false, nil
	}
	s.tagSessionAsWorkflowSwitchedForSnapshot(ctx, session)
	return session.ID, true, nil
}

//nolint:cyclop,funlen,gocognit,nestif // launch path threads many orthogonal concerns (workflow-step / agent-profile / office-task / config-mode / route / system-prompt wrapping); splitting it would require shared mutable state across helpers
func (s *Service) startTask(ctx context.Context, taskID string, agentProfileID string, executorID string, executorProfileID string, priority string, prompt string, workflowStepID string, planMode, autoStart bool, attachments []v1.MessageAttachment, opts startTaskOptions) (*executor.TaskExecution, error) {
	var retryContextErr error
	ctx, retryContextErr = s.retryLaunchContext(ctx, opts.AutomationRun, taskID)
	if retryContextErr != nil {
		return nil, retryContextErr
	}
	if retryLaunchInContext(ctx) == nil && s.automationOwnsRetrySession(ctx, taskID, "") {
		return nil, automation.ErrRetryLaunchUncertain
	}
	opts.AdHoc = opts.AdHoc || opts.PreserveWorkflowSourceBinding
	if opts.AdHoc {
		opts.ProfileExplicit = true
		ctx = context.WithValue(ctx, adHocPrepareKey{}, true)
	}
	var directSubmission *models.InitialPromptSubmission
	if retryLaunchInContext(ctx) != nil || (opts.AdHoc && (prompt != "" || len(attachments) > 0)) {
		submission, err := models.NewInitialPromptSubmission(prompt, planMode, attachments)
		if err != nil {
			return nil, err
		}
		if opts.AdHoc {
			submission.DirectPrompt = true
			directSubmission = submission
		}
		ctx = withInitialPromptSubmission(ctx, submission)
	}

	if s.repo != nil {
		task, err := s.repo.GetTask(ctx, taskID)
		if err != nil {
			return nil, err
		}
		if task != nil && task.AgentProjectID != "" {
			release, admitted := s.TryAdmitProjectTask(taskID)
			if !admitted {
				return nil, ErrAgentProjectLaunchUnavailable
			}
			defer release()
			task, err = s.repo.GetTask(ctx, taskID)
			if err != nil {
				return nil, err
			}
			if task == nil || task.ArchivedAt != nil || task.AgentProjectID == "" {
				return nil, ErrAgentProjectLaunchUnavailable
			}
		}
		agentProfileID, executorID, executorProfileID, err = s.resolveAgentProjectLaunch(
			ctx, task, nil, agentProfileID, executorID, executorProfileID,
		)
		if err != nil {
			return nil, err
		}
	}
	ctx = executor.WithTaskRunnerProfileExplicit(ctx, strings.TrimSpace(executorProfileID) != "")
	if opts.ceilingEntryBinding != nil {
		ctx = withCeilingEntryBinding(ctx, opts.ceilingEntryBinding)
	}
	// One GetWorkflowMeta read shared by profile resolution and prompt build.
	ctx = withWorkflowMetaCache(ctx)
	// Fail before task-state or session mutations when the selected logical
	// profile belongs to a disabled dynamic family. The workflow step may later
	// override the caller profile, so repeat the check after that resolution —
	// unless opts.ProfileExplicit says a non-empty caller profile must be used
	// exactly as supplied, in which case the step's pin is never consulted and
	// must not gate this preflight either.
	preflightProfileID := agentProfileID
	// A launch that names no profile still needs the step or workflow default,
	// ad hoc or not.
	if (!opts.AdHoc && !opts.ProfileExplicit) || agentProfileID == "" {
		var err error
		preflightProfileID, err = s.resolveEffectiveAgentProfile(ctx, taskID, workflowStepID, agentProfileID, "")
		if err != nil {
			return nil, err
		}
	}
	if s.profileExecutionResolver != nil {
		if err := s.profileExecutionResolver.ValidateProfile(ctx, preflightProfileID); err != nil {
			return nil, err
		}
	}

	env := opts.Env
	s.logger.Debug("manually starting task",
		zap.String("task_id", taskID),
		zap.String("agent_profile_id", agentProfileID),
		zap.String("executor_id", executorID),
		zap.String("priority", priority),
		zap.Int("prompt_length", len(prompt)),
		zap.String("workflow_step_id", workflowStepID),
		zap.Bool("plan_mode", planMode),
		zap.Bool("auto_start", autoStart),
		zap.Int("attachments", len(attachments)))

	origin := opts.Origin
	if origin == "" {
		origin = originFromAutoStart(autoStart)
	}
	origin = ceilingClaimedReplayOrigin(ctx, taskID, origin)
	manualTaskID := ""
	if origin == launchOriginManual && retryLaunchInContext(ctx) == nil {
		manualTaskID = taskID
	}
	ctx = models.WithExplicitManualCreation(ctx, manualTaskID)
	claimedCeilingBinding := opts.ceilingEntryBinding != nil
	// Bind workflow-origin launches before seam 1 records a sessionless
	// deferral. The destination session does not exist yet, so this uses the
	// task's current route when available and otherwise the immutable step-entry
	// identity. A later replay must compare this binding before it allocates or
	// dispatches a destination session.
	if opts.ceilingEntryBinding == nil && (workflowStepID != "" || opts.WorkflowEntryID > 0) {
		if bindingTask, bindingErr := s.repo.GetTask(ctx, taskID); bindingErr == nil && bindingTask != nil {
			bindingPayload := map[string]interface{}{
				metaKeyWorkflowStepID: workflowStepID,
			}
			if opts.WorkflowEntryID > 0 {
				bindingPayload["workflow_entry_id"] = opts.WorkflowEntryID
			}
			if binding, bound, _ := s.deriveCeilingEntryBinding(ctx, bindingTask, bindingPayload, ""); bound {
				opts.ceilingEntryBinding = &binding
			}
		}
	}
	if claimedCeilingBinding {
		if err := s.validateClaimedCeilingBinding(ctx, taskID, opts.ceilingEntryBinding); err != nil {
			return nil, err
		}
	}
	seam1Payload := seam1StartPayload(agentProfileID, executorID, executorProfileID, priority, prompt, workflowStepID, planMode, autoStart, attachments, opts)
	seam1Res, deferred, err := s.admitOrDeferSeam1(ctx, taskID, origin, seam1Payload, preflightProfileID)
	if err != nil {
		return nil, err
	}
	if deferred {
		return nil, ErrCeilingLaunchDeferred
	}
	defer seam1Res.releaseIfNotConsumed()

	pinned, err := s.captureWorkflowProfileSnapshot(ctx, taskID, opts.AdHoc)
	if err != nil {
		return nil, err
	}
	if pinned && (!opts.ProfileExplicit || agentProfileID == "") {
		resolved, resolveErr := s.resolveEffectiveAgentProfile(ctx, taskID, workflowStepID, agentProfileID, "")
		if resolveErr != nil {
			return nil, resolveErr
		}
		preflightProfileID = resolved
		if s.profileExecutionResolver != nil {
			if err := s.profileExecutionResolver.ValidateProfile(ctx, preflightProfileID); err != nil {
				return nil, err
			}
		}
		if err := s.refreshStartSelection(ctx, taskID, workflowStepID, preflightProfileID, seam1Res.selection); err != nil {
			return nil, err
		}
	}

	// Reserve any pending "start it later" intent for the whole of this start,
	// taken before the session is prepared rather than just before the launch:
	// the gate only needs the intent to still be there, so any window in which
	// this start has already created a session is a window that ends in two.
	// The deferred release covers every failure path, including the early
	// returns just below.
	launchClaim := s.claimDeferredLaunchForStart(ctx, taskID)
	defer launchClaim.releaseIfHeld(ctx)

	isOfficeTask, err := s.lookupOfficeTask(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("failed to determine office task status: %w", err)
	}
	if isOfficeTask {
		if err := validateOfficeLaunchEnv(taskID, env); err != nil {
			return nil, err
		}
	}
	// Automated launch callers perform this check before entering startTask,
	// but several event paths can race after that check and before session
	// preparation. Keep the terminal-PR guard at the session boundary too so
	// no automated path can create a session for a closed or merged PR.
	if autoStart {
		if task, taskErr := s.repo.GetTask(ctx, taskID); taskErr != nil {
			return nil, fmt.Errorf("failed to fetch task for automatic launch gate: %w", taskErr)
		} else if taskRequiresManualForkPRStart(task) {
			return nil, errForkPRManualStartRequired
		} else if s.shouldSkipTerminalPRAutoStart(ctx, task) {
			return nil, nil
		}
	}
	workflowSessionConfigStepID := workflowStepID
	// Manual starts often omit workflow_step_id because the task is already
	// bound to its current step. Resolve that canonical step before profile
	// selection and launch-layer session configuration so a start-step rule is
	// applied before the first prompt as well.
	if workflowSessionConfigStepID == "" && !opts.AdHoc {
		if dbTask, taskErr := s.repo.GetTask(ctx, taskID); taskErr != nil {
			s.logger.Warn("failed to fetch task for workflow step fallback",
				zap.String("task_id", taskID), zap.Error(taskErr))
		} else if dbTask != nil {
			workflowSessionConfigStepID = dbTask.WorkflowStepID
		}
	}

	// Office tasks do NOT transition through SCHEDULING / IN_PROGRESS on
	// every run. Their lifecycle status (todo / in_review / done /
	// blocked / cancelled) reflects the *user-meaningful workflow*, not
	// the orchestrator's runtime cycle. Runs schedule the *agent*,
	// not the task — the agent's runtime state is shown via the topbar
	// Working spinner + inline session timeline entry. Suppressing the
	// transition here avoids gratuitous flicker (REVIEW → SCHEDULING →
	// IN_PROGRESS → REVIEW for a single comment-reply cycle) and matches
	// the user's mental model.
	var schedulingClaim *taskSchedulingClaim
	dynamicResolutionSucceeded := false
	if isOfficeTask {
		s.logger.Debug("skipping SCHEDULING transition for office task",
			zap.String("task_id", taskID))
	} else {
		schedulingClaim = s.beginTaskScheduling(ctx, taskID)
		if schedulingClaim != nil {
			defer func() {
				s.finishTaskScheduling(ctx, taskID, schedulingClaim, dynamicResolutionSucceeded)
			}()
		}
	}

	s.moveTaskToWorkflowStep(ctx, taskID, workflowStepID)

	officeAgentProfileID := ""
	if isOfficeTask {
		officeAgentProfileID = agentProfileID
	}

	// Resolve the workflow step's agent profile override.
	// The frontend may pass the workspace default profile, but the step may
	// require a different agent (e.g., Codex on "In Progress", Auggie on "Review").
	callerProfileID := agentProfileID
	if opts.ProfileExplicit && agentProfileID != "" {
		s.logger.Info("explicit selector-backed agent profile selection takes precedence over workflow step",
			zap.String("task_id", taskID),
			zap.String("agent_profile_id", agentProfileID))
	} else {
		agentProfileID = preflightProfileID
	}
	if s.profileExecutionResolver != nil {
		if err := s.profileExecutionResolver.ValidateProfile(ctx, agentProfileID); err != nil {
			return nil, err
		}
	}
	overrideApplied := agentProfileID != callerProfileID

	// Fetch the task from the repository to get complete task info
	task, err := s.scheduler.GetTask(ctx, taskID)
	if err != nil {
		s.logger.Error("failed to fetch task for manual start",
			zap.String("task_id", taskID),
			zap.Error(err))
		return nil, err
	}
	launchErrorStamp := ""
	if launchError, found := models.LoadTaskLaunchError(task.Metadata); found {
		launchErrorStamp = launchError.Stamp()
	}
	if executorID == "" {
		if v, ok := task.Metadata[models.MetaKeyExecutorID].(string); ok && v != "" {
			executorID = v
		}
	}
	if executorProfileID == "" {
		if v, ok := task.Metadata[models.MetaKeyExecutorProfileID].(string); ok && v != "" {
			executorProfileID = v
		}
	}

	// Override priority if provided in the request
	if priority != "" {
		task.Priority = priority
	}

	var explicitStartRoute *models.WorkflowSessionRoute
	var selectedExplicitSession *models.TaskSession
	var explicitProfileID string
	// opts.ProfileExplicit means the caller's agent_profile_id must be used
	// exactly as supplied, with no inheritance or defaulting from the
	// destination workflow step. SessionTarget
	// routing is itself a form of that defaulting — it can resolve to a
	// different profile (and reuse a different session) than the one the
	// caller asked for — so it must not even be consulted here, not merely
	// have its result discarded, or a step-targeted session/executor could
	// still be picked underneath the overwritten profile.
	if !opts.ProfileExplicit {
		if selection := seam1Res.selection; selection != nil && selection.resolved {
			selectedExplicitSession, explicitProfileID, explicitStartRoute, err = s.prepareSelectedWorkflowStartRoute(
				ctx, task.ID, selection.session, selection.profileID, selection.route,
			)
		} else {
			selectedExplicitSession, explicitProfileID, explicitStartRoute, err = s.prepareExplicitWorkflowStartRoute(
				ctx, task.ID, workflowSessionConfigStepID, opts.WorkflowEntryID,
			)
		}
		if err != nil {
			return nil, err
		}
		if explicitStartRoute != nil && explicitProfileID != "" {
			agentProfileID = explicitProfileID
			overrideApplied = agentProfileID != callerProfileID
		}
	}

	// A move that skips the step prompt also skips the task description fallback.
	effectivePrompt := prompt
	if !opts.AdHoc && effectivePrompt == "" && (opts.EntryOptions == nil || !opts.EntryOptions.SkipStepPrompt) {
		effectivePrompt = task.Description
	}

	// Prepare session first so we have the sessionID for config context injection.
	// For office tasks, replace the per-launch PrepareSession with the per-(task,
	// agent) EnsureSessionForAgent so runs reuse one row across turns.
	var sessionID string
	var sessionCreated bool
	failPreparedLaunch := func(err error) error {
		s.releaseStartEnvironmentClaim(ctx, task.ID, sessionID, sessionCreated, err)
		return s.handleQuickChatStartFailure(ctx, task, sessionID, sessionCreated, err)
	}
	if opts.TargetSessionID != "" {
		target, targetErr := s.repo.GetTaskSession(ctx, opts.TargetSessionID)
		if targetErr != nil {
			return nil, fmt.Errorf("load target session: %w", targetErr)
		}
		if target == nil || target.TaskID != task.ID {
			return nil, fmt.Errorf("%w: session %s is not on task %s", ErrTargetSessionConflict, opts.TargetSessionID, task.ID)
		}
		expectedProfileID := officeAgentProfileID
		if expectedProfileID == "" {
			expectedProfileID = callerProfileID
		}
		if expectedProfileID != "" && target.AgentProfileID != "" && target.AgentProfileID != expectedProfileID {
			return nil, fmt.Errorf("%w: session %s belongs to agent %s", ErrTargetSessionConflict, target.ID, target.AgentProfileID)
		}
		if targetSessionStateTerminal(target.State) {
			return nil, fmt.Errorf("%w: session %s is %s", ErrTargetSessionConflict, target.ID, target.State)
		}
		if selectedExplicitSession != nil && selectedExplicitSession.ID != target.ID {
			return nil, fmt.Errorf("%w: workflow route selected session %s", ErrTargetSessionConflict, selectedExplicitSession.ID)
		}
		sessionID = target.ID
		selectedExplicitSession = nil
	}
	if selectedExplicitSession != nil {
		var promoted bool
		var promoteErr error
		sessionID, promoted, promoteErr = s.promoteSelectedExplicitWorkflowSession(ctx, task.ID, selectedExplicitSession, explicitStartRoute)
		if promoteErr != nil {
			return nil, failPreparedLaunch(promoteErr)
		}
		if !promoted {
			selectedExplicitSession = nil
			if seam1Res.selection != nil && seam1Res.selection.resolved {
				decision := seam1Res.controller.readmitSelectedStart(ctx, seam1Res.key, admissionRequest{
					taskID: taskID, profileID: explicitProfileID, profileExplicit: true, origin: origin, seam: "startTask",
				})
				seam1Res, deferred, err = s.completeSeam1Admission(ctx, taskID, seam1Payload, decision, nil, origin)
				if err != nil {
					return nil, err
				}
				if deferred {
					return nil, ErrCeilingLaunchDeferred
				}
				defer seam1Res.releaseIfNotConsumed()
			}
		}
	}
	reusedSpawnPrimary := false
	if sessionID == "" && !isOfficeTask && explicitStartRoute == nil {
		var releasePrepared func()
		sessionID, releasePrepared, err = s.claimReusablePreparedPrimary(ctx, task.ID, agentProfileID, executorID, executorProfileID, opts)
		if err != nil {
			return nil, err
		}
		defer releasePrepared()
		if sessionID != "" && directSubmission != nil {
			stored, claimErr := s.repo.SetSessionMetadataKeyIfAbsent(ctx, sessionID, models.SessionMetaKeyInitialPromptSubmission, directSubmission)
			if claimErr != nil {
				return nil, claimErr
			}
			if !stored {
				sessionID = ""
			}
		}
		reusedSpawnPrimary = sessionID != "" && opts.PreserveWorkflowSourceBinding
	}
	if sessionID == "" {
		if explicitStartRoute != nil {
			sessionID, sessionCreated, err = s.prepareSessionForStartWithWorkflowRoute(ctx, task, agentProfileID, officeAgentProfileID, executorID, executorProfileID, workflowStepID, explicitStartRoute)
		} else {
			sessionID, sessionCreated, err = s.prepareSessionForStart(ctx, task, agentProfileID, officeAgentProfileID, executorID, executorProfileID, workflowStepID)
		}
		if err != nil {
			return nil, failPreparedLaunch(err)
		}
	}
	if explicitStartRoute != nil && selectedExplicitSession == nil {
		promoted, promoteErr := s.promoteWorkflowSessionRoute(ctx, task.ID, &models.TaskSession{ID: sessionID}, explicitStartRoute)
		if promoteErr != nil {
			return nil, failPreparedLaunch(fmt.Errorf("promote explicit workflow start session: %w", promoteErr))
		}
		if !promoted {
			return nil, failPreparedLaunch(fmt.Errorf("explicit workflow start session became terminal before promotion"))
		}
	}
	if err := seam1Res.rebindToSession(sessionID, ctx); err != nil {
		return nil, failPreparedLaunch(err)
	}
	s.recordManualOverrideIfAdmitted(ctx, taskID, sessionID, seam1Res.manualOverride, seam1Res.population, seam1Res.populationKnown, seam1Res.ceiling)

	if err := s.applyMCPServerSelectionsForTask(ctx, task, sessionID, opts.MCPServerIDs); err != nil {
		return nil, err
	}
	// Session preparation can reuse an Office session that was parked after a
	// native restore failure. Check at the shared start boundary so autonomous
	// callers return the typed recovery error to Office instead of dispatching
	// through the generic launch failure and retry paths.
	if err := s.checkSessionRecoveryBlock(ctx, sessionID); err != nil {
		return nil, err
	}
	// Seed a matching conditional session configuration before lifecycle
	// startup. The ACP manager applies this durable runtime layer after the
	// selected profile and before the first prompt, preserving the original
	// session tab. A spawn that claimed the prepared session keeps the
	// configuration it was prepared with.
	if !reusedSpawnPrimary {
		s.applyWorkflowSessionConfigBeforeLaunchForStep(ctx, taskID, sessionID, workflowSessionConfigStepID)
	}
	// Surface the newly created session before LaunchPreparedSession performs
	// potentially slow environment setup (for example, a Docker health check).
	// The frontend adopts this CREATED session and can render
	// executor.prepare.progress events while the launch request is still pending.
	if sessionCreated {
		s.publishSessionCreatedEvent(ctx, taskID, sessionID, workflowStepID)
	}

	// When the workflow step overrode the caller's profile, tag the session
	// for provenance: the profile came from workflow routing rather than
	// direct user selection.
	if overrideApplied {
		s.tagSessionAsWorkflowSwitched(ctx, sessionID)
	}

	// Passthrough sessions skip both the workflow-prompt "@name" expansion below
	// and the Kandev MCP wrap further down: the prompt is typed straight into
	// the agent CLI's TTY and the user sees it verbatim — they don't want a
	// wall of MCP-tool boilerplate or a hidden expansion block prepended to
	// "hello". Use the session snapshot, not a live profile lookup, so a
	// mid-run profile edit cannot change wrap behavior. Looked up once here and
	// reused below so we don't hit GetTaskSession twice for the same fact.
	// If the lookup fails, resolveIsPassthroughForLaunch fails safe by
	// treating the session as passthrough: skipping the wrap/expansion is
	// strictly less harmful than leaking hidden <kandev-system> content into
	// a real passthrough session's PTY.
	isPassthrough := s.resolveIsPassthroughForLaunch(ctx, sessionID)
	launchSession, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, failPreparedLaunch(fmt.Errorf("failed to reload launch session: %w", err))
	}
	if explicitStartRoute == nil && !opts.PreserveWorkflowSourceBinding &&
		workflowSessionConfigStepID != "" && s.workflowStepGetter != nil {
		if sourceStep, stepErr := s.workflowStepGetter.GetStep(ctx, workflowSessionConfigStepID); stepErr != nil {
			return nil, failPreparedLaunch(fmt.Errorf("load workflow source step for session binding: %w", stepErr))
		} else if sourceStep != nil {
			if bindErr := s.recordWorkflowSourceBinding(ctx, task.ID, sourceStep, launchSession, opts.WorkflowEntryID); bindErr != nil {
				return nil, failPreparedLaunch(bindErr)
			}
		}
	}

	if opts.SetExcludedProviders {
		excluded := opts.ExcludedProviders
		if excluded == nil {
			excluded = []string{}
		}
		if err := s.repo.SetSessionMetadataKey(ctx, sessionID, models.SessionMetaKeyDynamicExcludedProviders, excluded); err != nil {
			return nil, failPreparedLaunch(fmt.Errorf("persist excluded providers: %w", err))
		}
		refreshed, reloadErr := s.repo.GetTaskSession(ctx, sessionID)
		if reloadErr != nil {
			return nil, failPreparedLaunch(fmt.Errorf("reload launch session after exclusion write: %w", reloadErr))
		}
		launchSession = refreshed
	}
	if agentProfileID, err = s.resolveDynamicLaunchExecution(ctx, launchSession, agentProfileID, false); err != nil {
		return nil, failPreparedLaunch(err)
	}
	if schedulingClaim != nil {
		dynamicResolutionSucceeded = true
	}
	// Dynamic resolution updates the session snapshot after the initial
	// passthrough check. Use the concrete candidate's snapshot for prompt
	// wrapping and launch behavior.
	isPassthrough = launchSession.IsPassthrough

	promptWorkflowStepID := workflowStepID
	if promptWorkflowStepID == "" && !isOfficeTask && !opts.PreserveWorkflowSourceBinding {
		promptWorkflowStepID = workflowSessionConfigStepID
	}
	effectivePrompt, planModeActive, promptReferenceContext := s.prepareFreshTaskPrompt(
		ctx, effectivePrompt, task.ID, sessionID, promptWorkflowStepID,
		planMode, task.IsEphemeral, isPassthrough, opts.EntryOptions,
	)

	// Inject config context for config-mode sessions (dedicated settings chat)
	configMode := false
	if cm, ok := launchSession.Metadata["config_mode"].(bool); ok && cm {
		configMode = true
		effectivePrompt = sysprompt.InjectConfigContext(sessionID, effectivePrompt)
	}
	titleOwner := false
	if !configMode && !isOfficeTask {
		titleOwner, err = s.ClaimTaskTitleSession(ctx, task.ID, sessionID)
		if err != nil {
			return nil, failPreparedLaunch(fmt.Errorf("failed to claim first-turn task title: %w", err))
		}
	}

	preparedMCPContext, err := s.executor.PrepareMCPLaunch(ctx, task.ID, launchSession, true)
	if err != nil {
		return nil, failPreparedLaunch(fmt.Errorf("prepare built-in MCP launch: %w", err))
	}
	ctx = preparedMCPContext

	// Wrap the first prompt with the Kandev MCP system block (task/session IDs +
	// tool list). Done at the orchestrator layer so recordInitialMessage persists
	// the wrapped form to task_session_messages; Message.ToAPI strips the
	// <kandev-system> block for the UI bubble and exposes it via raw_content.
	// Only the first launch carries this wrap — follow-up prompts and resumes
	// rely on the agent CLI's conversation history retaining it.
	// Idempotent: upstream call sites (wsAddMessage on CREATED sessions,
	// recordAutoStartMessage) wrap before recording the user message so the DB
	// row carries the block; the mode-aware injector canonicalizes it instead of
	// double-wrapping.
	skipKandevMCPWrap := isPassthrough
	if effectivePrompt != "" || len(attachments) > 0 {
		includeCanvasGuidance := false
		includeHomeCardGuidance := false
		if !isOfficeTask && !skipKandevMCPWrap && !configMode {
			includeCanvasGuidance, err = s.taskSessionCanvasGuidanceEnabled(ctx, task.ID, launchSession, true)
			if err != nil {
				return nil, failPreparedLaunch(fmt.Errorf("failed to resolve canvas prompt capability: %w", err))
			}
			includeHomeCardGuidance, err = s.taskSessionHomeCardGuidanceEnabled(ctx, task.ID, launchSession, true)
			if err != nil {
				return nil, failPreparedLaunch(fmt.Errorf("failed to resolve Home card prompt capability: %w", err))
			}
		}
		effectivePrompt = s.applyLaunchPromptContext(ctx, launchPromptContext{
			prompt:                    effectivePrompt,
			taskID:                    task.ID,
			sessionID:                 sessionID,
			isOfficeTask:              isOfficeTask,
			isPassthrough:             skipKandevMCPWrap,
			configMode:                configMode,
			referenceContext:          promptReferenceContext,
			includeTaskTitleTool:      !configMode && titleOwner,
			includeCanvasGuidance:     includeCanvasGuidance,
			includeHomeCardGuidance:   includeHomeCardGuidance,
			workspaceID:               task.WorkspaceID,
			includeWorktreeAdoption:   s.worktreeAdoptionGuidance(ctx, task.ID, sessionID),
			autopilot:                 task.Autopilot,
			includeParentQuestionTool: task.Autopilot && task.ParentID != "",
			spawnOrigin:               opts.SpawnOrigin,
		})
	}
	if opts.SessionPrepared != nil {
		if err := opts.SessionPrepared(ctx, sessionID); err != nil {
			return nil, failPreparedLaunch(fmt.Errorf("bind Office run to prepared session: %w", err))
		}
	} else if err := s.bindCeilingDeferredLaunchSession(ctx, taskID, opts.CausingRunID, sessionID); err != nil {
		return nil, failPreparedLaunch(fmt.Errorf("bind ceiling-deferred Office run to prepared session: %w", err))
	}

	// Office tasks restrict the MCP toolset: kanban tools (move/update/list
	// task, etc.) are excluded because office agents call those via the
	// kandev CLI ($KANDEV_CLI). See docs/specs/office/system-design/agents-03.md.
	mcpMode := ""
	if isOfficeTask {
		mcpMode = executor.McpModeOffice
	}
	if claimedCeilingBinding {
		if err := s.validateClaimedCeilingBinding(ctx, taskID, opts.ceilingEntryBinding); err != nil {
			return nil, failPreparedLaunch(err)
		}
	}
	initialTurnID, initialTurnCreated := s.startTurnForSessionWithOwnership(ctx, sessionID)
	if claimedCeilingBinding {
		if err := s.validateClaimedCeilingBinding(ctx, taskID, opts.ceilingEntryBinding); err != nil {
			if initialTurnCreated {
				s.completeTurnIfCurrent(ctx, sessionID, initialTurnID)
			}
			return nil, failPreparedLaunch(err)
		}
	}

	// Cache the raw prompt so a transient-provider-error (529) retry can
	// re-drive this first turn — initial launches bypass PromptTask.
	s.rememberTurnPromptWithAccepted(sessionID, prompt, "", planMode, attachments, "", nil, opts.AdHoc)

	// Bind runtime credentials to this session before dispatch; a failed refresh
	// settles the owned turn and session without launching the captured token.
	remintedEnv, remintErr := s.remintLaunchCredentials(ctx, taskID, sessionID, env)
	if remintErr != nil {
		if initialTurnCreated {
			s.completeFailedLaunchTurnIfCurrent(ctx, sessionID, initialTurnID)
		}
		return nil, s.handleSessionLaunchFailure(ctx, taskID, sessionID, failPreparedLaunch(remintErr))
	}
	env = remintedEnv

	launchOptions := executor.LaunchOptions{
		AgentProfileID:       agentProfileID,
		OfficeAgentProfileID: officeAgentProfileID,
		CausingRunID:         opts.CausingRunID,
		ExecutorID:           executorID,
		TurnID:               initialTurnID,
		Prompt:               effectivePrompt,
		WorkflowStepID:       workflowStepID,
		StartAgent:           true,
		McpMode:              mcpMode,
		Attachments:          attachments,
		Env:                  env,
		AdditionalSkillSlugs: append([]string(nil), opts.AdditionalSkillSlugs...),
	}
	if err := s.configureRetryInitialLaunch(ctx, sessionID, initialTurnID, &launchOptions); err != nil {
		return nil, failPreparedLaunch(err)
	}
	if directSubmission != nil && retryLaunchInContext(ctx) == nil {
		before, accepted, callbackErr := s.initialSubmissionDispatchCallbacks(ctx, taskID, sessionID, prompt, planMode, attachments)
		if callbackErr != nil || before == nil {
			if initialTurnCreated {
				s.completeFailedLaunchTurnIfCurrent(ctx, sessionID, initialTurnID)
			}
			if callbackErr == nil {
				callbackErr = ErrInitialSubmissionAcceptanceUncertain
			}
			return nil, failPreparedLaunch(callbackErr)
		}
		launchOptions.BeforeInitialPromptDispatch = func(_ context.Context, id, _ string, _ []v1.MessageAttachment) error { return before(id) }
		launchOptions.OnInitialPromptAccepted = accepted
	}
	if opts.onAccepted != nil {
		if err := opts.onAccepted(sessionID, agentProfileID); err != nil {
			if initialTurnCreated {
				s.completeFailedLaunchTurnIfCurrent(ctx, sessionID, initialTurnID)
			}
			dynamicResolutionSucceeded = false
			return nil, failPreparedLaunch(fmt.Errorf("persist accepted launch state: %w", err))
		}
	}
	execution, err := s.launchPreparedSessionWithDynamicFallback(ctx, task, sessionID, launchOptions)
	if err != nil {
		if errors.Is(err, executor.ErrExecutionAlreadyRunning) {
			return nil, err
		}
		if initialTurnCreated {
			s.completeFailedLaunchTurnIfCurrent(ctx, sessionID, initialTurnID)
		}
		// The failed launch did not resolve this start. Let the scheduling
		// claim restore the task's prior state when another session owns the
		// primary role; a primary failure has already written FAILED, which
		// the restore CAS leaves untouched.
		dynamicResolutionSucceeded = false
		return nil, s.handleSessionLaunchFailure(ctx, taskID, sessionID, failPreparedLaunch(err))
	}

	s.markWorkspaceGroupMaterialized(ctx, taskID)
	s.postLaunchStart(ctx, taskID, execution, effectivePrompt, planModeActive || configMode, planModeActive,
		autoStart, origin == launchOriginManual && !autoStart && !opts.AgentRequested && opts.SpawnOrigin == nil, attachments)
	execution.TurnID = initialTurnID
	s.clearTaskLaunchErrorIfStamp(ctx, taskID, launchErrorStamp)

	// The agent is running, so the reservation becomes a consumption.
	launchClaim.consume(ctx)
	seam1Res.consume()

	// Note: Task stays in SCHEDULING state until the agent is fully initialized.
	// The executor will transition to IN_PROGRESS after StartAgentProcess() succeeds.

	return execution, nil
}

func (s *Service) applyWorkflowSessionConfigBeforeLaunchForStep(
	ctx context.Context,
	taskID string,
	sessionID string,
	workflowStepID string,
) {
	if s.workflowStepGetter == nil || workflowStepID == "" {
		return
	}
	workflowStep, err := s.workflowStepGetter.GetStep(ctx, workflowStepID)
	if err != nil {
		s.logger.Warn("failed to load workflow step for session configuration",
			zap.String("task_id", taskID), zap.String("step_id", workflowStepID), zap.Error(err))
		return
	}
	if workflowStep == nil {
		return
	}
	preparedSession, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		s.logger.Warn("failed to reload session for session configuration",
			zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(err))
		return
	}
	s.applyWorkflowSessionConfigBeforeLaunch(ctx, taskID, preparedSession, workflowStep)
}

// launchPromptContext carries what the first turn of a launch needs in order to
// compose its system context.
type launchPromptContext struct {
	prompt                    string
	taskID                    string
	sessionID                 string
	isOfficeTask              bool
	isPassthrough             bool
	configMode                bool
	includeTaskTitleTool      bool
	includeCanvasGuidance     bool
	includeHomeCardGuidance   bool
	workspaceID               string
	includeWorktreeAdoption   bool
	autopilot                 bool
	includeParentQuestionTool bool
	referenceContext          string
	spawnOrigin               *SpawnOrigin
}

// applyLaunchPromptContext prepends the first-turn system context to a launch
// prompt: the Kandev (or Office) MCP block, plus spawner attribution when the
// launch came from spawn_session_kandev.
//
// Passthrough profiles get attribution only, as plain text — see
// applySpawnOriginText for why they skip the MCP block entirely.
func (s *Service) applyLaunchPromptContext(ctx context.Context, p launchPromptContext) string {
	var pullRequestTargetContext string
	p.prompt, pullRequestTargetContext = s.addTaskPullRequestTargetContext(
		ctx, p.taskID, p.prompt, p.isPassthrough,
	)
	if p.isPassthrough {
		prompt := applySpawnOriginText(p.prompt, p.spawnOrigin)
		if p.includeTaskTitleTool {
			return sysprompt.PendingTaskTitlePassthroughInstruction() + "\n\n" + prompt
		}
		return prompt
	}
	// Spawner attribution is built here, not by the MCP handler that filled
	// SpawnOrigin: the injectors below strip every <kandev-system> block they do
	// not recognize, so the block has to be generated from the same server state
	// that whitelists it as trusted content.
	prompt, spawnContext := applySpawnOriginContext(p.prompt, p.spawnOrigin)
	if p.isOfficeTask {
		return sysprompt.InjectOfficeContextWithPackages(
			p.taskID, p.sessionID, prompt, sysprompt.OfficeContextOptions{
				IncludePostMessageTool: s.postMessageGuidance(ctx, p.taskID, p.sessionID),
				BuiltinPackages:        preparedBuiltinPackages(ctx, p.taskID, p.sessionID),
			},
			p.referenceContext, spawnContext, pullRequestTargetContext,
		)
	}
	return sysprompt.InjectKandevContextWithOptions(p.taskID, p.sessionID, prompt, sysprompt.KandevContextOptions{
		BuiltinPackages:                  preparedBuiltinPackages(ctx, p.taskID, p.sessionID),
		IncludeCoordinatorTaskControls:   !p.configMode,
		IncludeTaskTitleTool:             p.includeTaskTitleTool,
		IncludeCanvasGuidance:            p.includeCanvasGuidance,
		IncludeHomeCardGuidance:          p.includeHomeCardGuidance,
		WorkspaceID:                      p.workspaceID,
		IncludeTaskChangeRequestGuidance: !p.configMode,
		IncludeWorktreeAdoption:          p.includeWorktreeAdoption,
		Autopilot:                        p.autopilot,
		IncludeUserQuestionTool:          !p.autopilot && !p.isPassthrough,
		IncludeParentQuestionTool:        p.autopilot && p.includeParentQuestionTool,
		IncludePostMessageTool:           s.postMessageGuidance(ctx, p.taskID, p.sessionID),
	}, p.referenceContext, spawnContext, pullRequestTargetContext)
}

// spawnOriginContent renders the spawner-attribution text for a launch requested
// through spawn_session_kandev, or "" for ordinary launches.
func spawnOriginContent(origin *SpawnOrigin) string {
	if origin == nil {
		return ""
	}
	return sysprompt.SpawnedSessionContext(origin.TaskID, origin.SessionID, origin.SessionName)
}

// applySpawnOriginContext prepends the spawner-attribution system block for a
// launch requested through spawn_session_kandev and returns the content that
// the first-turn injector must whitelist so the block is not stripped again as
// untrusted. Ordinary launches pass through unchanged with empty content.
func applySpawnOriginContext(prompt string, origin *SpawnOrigin) (string, string) {
	content := spawnOriginContent(origin)
	if content == "" {
		return prompt, ""
	}
	return sysprompt.Wrap(content) + "\n\n" + prompt, content
}

// applySpawnOriginText prepends the same attribution as plain prompt text, for
// passthrough profiles whose prompt reaches the agent through a TTY the user is
// watching. There is no injector on that path to whitelist a system block, and
// wrapping it would only put raw <kandev-system> markup on the terminal.
func applySpawnOriginText(prompt string, origin *SpawnOrigin) string {
	content := spawnOriginContent(origin)
	if content == "" {
		return prompt
	}
	return content + "\n\n" + prompt
}

// isOfficeTask returns the repository's canonical Office ownership projection.
func (s *Service) isOfficeTask(ctx context.Context, taskID string) bool {
	isOfficeTask, err := s.lookupOfficeTask(ctx, taskID)
	return err == nil && isOfficeTask
}

func (s *Service) lookupOfficeTask(ctx context.Context, taskID string) (bool, error) {
	dbTask, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return false, err
	}
	return dbTask != nil && dbTask.IsFromOffice, nil
}

func validateOfficeRuntimeEnv(env map[string]string) error {
	required := []string{
		"KANDEV_CLI",
		"KANDEV_API_URL",
		"KANDEV_API_KEY",
		"KANDEV_AGENT_ID",
		"KANDEV_WORKSPACE_ID",
		"KANDEV_RUN_ID",
		"KANDEV_TASK_ID",
	}
	missing := make([]string, 0, len(required))
	for _, key := range required {
		if strings.TrimSpace(env[key]) == "" {
			missing = append(missing, key)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return fmt.Errorf(
		"office runtime context is incomplete (missing %s); start or wake the task through Office",
		strings.Join(missing, ", "),
	)
}

var (
	errForkPRManualStartRequired        = errors.New("fork pull request review requires a manual start")
	errOfficeTaskStartRequiresScheduler = errors.New(
		"office tasks must be started through Office; use StartTaskWithEnv with scheduler-injected credentials",
	)
	errOfficeTaskResumeRequiresScheduler = errors.New(
		"office tasks must be resumed through Office; use the Office scheduler to start a fresh run",
	)
	errOfficePreparedResumeRequiresScheduler = errors.New(
		"office tasks must be restarted through Office; prepared-workspace resume is not supported for Office-owned tasks",
	)
)

// validateOfficeLaunchEnv requires the scheduler context to be bound to the
// task being launched. StartTaskWithEnv is only wired to the internal Office
// scheduler adapter; the task binding still prevents a complete context map
// from being reused for a different task.
func validateOfficeLaunchEnv(taskID string, env map[string]string) error {
	if err := validateOfficeRuntimeEnv(env); err != nil {
		return err
	}
	if env["KANDEV_TASK_ID"] != taskID {
		return fmt.Errorf(
			"office runtime context is bound to task %q, not %q; start or wake the task through Office",
			env["KANDEV_TASK_ID"], taskID,
		)
	}
	return nil
}

// prepareSessionForStart creates the session for a launch and propagates any
// inherited workspace environment onto it.
//
// The propagation (inherit_parent / shared_group) lives here rather than only
// in PrepareTaskSession so every launch entry point inherits consistently —
// including the direct start path (startTask), which MCP-created subtasks reach
// via auto-start. Without this, an inherit_parent subtask launched through
// startTask would provision a fresh worktree instead of reusing the parent's.
// propagateInheritedEnvironment is a no-op for tasks without a workspace policy.
func (s *Service) prepareSessionForStart(
	ctx context.Context, task *v1.Task,
	agentProfileID, officeAgentProfileID, executorID, executorProfileID, workflowStepID string,
) (string, bool, error) {
	return s.prepareSessionForStartWithWorkflowRoute(ctx, task, agentProfileID, officeAgentProfileID, executorID, executorProfileID, workflowStepID, nil)
}

func (s *Service) prepareSessionForStartWithWorkflowRoute(
	ctx context.Context, task *v1.Task,
	agentProfileID, officeAgentProfileID, executorID, executorProfileID, workflowStepID string,
	workflowRoute *models.WorkflowSessionRoute,
) (string, bool, error) {
	if err := s.admitInheritedEnvironment(ctx, task, executorID, executorProfileID); err != nil {
		return "", false, err
	}
	sessionID, created, err := s.createStartSessionWithWorkflowRoute(ctx, task, agentProfileID, officeAgentProfileID, executorID, executorProfileID, workflowStepID, workflowRoute)
	if err != nil {
		return "", false, err
	}
	if err := s.propagateInheritedEnvironment(ctx, task, sessionID); err != nil {
		// This legacy creation path cannot bind an inherited ID until it has a
		// session row. Compensate before returning so callers never observe a
		// partial sibling session when the required parent/group workspace is
		// unavailable.
		if deleteErr := s.deleteSessionAndPublishRemoval(ctx, task.ID, sessionID); deleteErr != nil {
			s.logger.Warn("failed to compensate inherited workspace session",
				zap.String("session_id", sessionID), zap.Error(deleteErr))
		}
		return "", false, err
	}
	return sessionID, created, nil
}

// resolveIsPassthroughForLaunch reloads the session snapshot to decide
// whether this launch is a passthrough session (skip the Kandev MCP wrap and
// the "@name" prompt-reference expansion). If the reload fails, this fails
// safe by treating the session as passthrough: skipping the wrap/expansion is
// strictly less harmful than leaking hidden <kandev-system> content into a
// real passthrough session's PTY.
func (s *Service) resolveIsPassthroughForLaunch(ctx context.Context, sessionID string) bool {
	launchSession, sessErr := s.repo.GetTaskSession(ctx, sessionID)
	if sessErr != nil {
		s.logger.Warn("failed to reload session for passthrough check; defaulting to passthrough (skip hidden-content injection) as the safer failure mode",
			zap.String("session_id", sessionID),
			zap.Error(sessErr))
		return true
	}
	return launchSession.IsPassthrough
}

// resolveExecutionForLaunchSession keeps the logical profile on the session
// while selecting a concrete profile only once for a new dynamic route. A
// persisted route is authoritative during resume and must not advance merely
// because a caller is launching the same logical session again.
func (s *Service) resolveExecutionForLaunchSession(
	ctx context.Context,
	session *models.TaskSession,
) (agentruntime.ProfileExecution, bool, error) {
	if session == nil {
		return agentruntime.ProfileExecution{}, false, errors.New("launch session is required for profile resolution")
	}
	if s.profileExecutionResolver != nil {
		if resolved, ok, err := s.profileExecutionResolver.ResolveOfficeDynamicFallback(ctx, session.ID, session.AgentProfileID); ok {
			return resolved, false, err
		}
	}
	if resolved, routeClaimed, handled, err := s.resolveDurableExecutionForLaunch(ctx, session); handled {
		return resolved, routeClaimed, err
	}
	if session.RouteGeneration > 0 && session.ExecutionProfileID != "" {
		valid, validErr := s.profileExecutionResolver.ExistingExecutionIsCandidate(
			ctx, session.ID, session.AgentProfileID, session.ExecutionProfileID,
		)
		if validErr != nil {
			return agentruntime.ProfileExecution{}, false, validErr
		}
		if !valid {
			resolved, err := s.profileExecutionResolver.Resolve(
				ctx, session.ID, session.AgentProfileID, session.RouteGeneration, "",
			)
			return resolved, resolved.Generation > 0, err
		}
		resolved, err := s.profileExecutionResolver.ResolveExisting(
			ctx, session.ID, session.AgentProfileID, session.ExecutionProfileID,
			session.RouteGeneration, 0, session.RouteReason,
		)
		return resolved, false, err
	}
	resolved, err := s.profileExecutionResolver.Resolve(
		ctx, session.ID, session.AgentProfileID, session.RouteGeneration, "",
	)
	if err != nil {
		return agentruntime.ProfileExecution{}, false, err
	}
	return resolved, resolved.Generation > 0, nil
}

func (s *Service) resolveDurableExecutionForLaunch(
	ctx context.Context,
	session *models.TaskSession,
) (agentruntime.ProfileExecution, bool, bool, error) {
	loader, ok := s.repo.(dynamicRouteStateLoader)
	if !ok {
		return agentruntime.ProfileExecution{}, false, false, nil
	}
	state, err := loader.LoadRouteState(ctx, session.ID)
	if err != nil {
		return agentruntime.ProfileExecution{}, false, true, fmt.Errorf("load durable dynamic route state: %w", err)
	}
	if state == nil || state.LogicalProfileID != session.AgentProfileID || state.Generation <= 0 {
		return agentruntime.ProfileExecution{}, false, false, nil
	}
	if state.ExecutionProfileID == "" {
		if state.Status != dynamicRouteStatusWaiting {
			return agentruntime.ProfileExecution{}, false, true, &dynamicruntime.NoEligibleCandidateError{
				SessionID: session.ID, LogicalProfile: session.AgentProfileID,
				Generation: state.Generation,
			}
		}
		resolved, resolveErr := s.profileExecutionResolver.Resolve(
			ctx, session.ID, session.AgentProfileID, state.Generation, "",
		)
		return resolved, resolved.Generation > 0, true, resolveErr
	}
	valid, validErr := s.profileExecutionResolver.ExistingExecutionIsCandidate(
		ctx, session.ID, session.AgentProfileID, state.ExecutionProfileID,
	)
	if validErr != nil {
		return agentruntime.ProfileExecution{}, false, true, validErr
	}
	if !valid {
		resolved, resolveErr := s.profileExecutionResolver.Resolve(
			ctx, session.ID, session.AgentProfileID, state.Generation, "",
		)
		return resolved, resolved.Generation > 0, true, resolveErr
	}
	resolved, err := s.profileExecutionResolver.ResolveExisting(
		ctx, session.ID, session.AgentProfileID, state.ExecutionProfileID,
		state.Generation, state.ProfileVersion, "durable_route_state",
	)
	return resolved, true, true, err
}

func (s *Service) resolveDynamicLaunchExecution(
	ctx context.Context,
	session *models.TaskSession,
	profileID string,
	validate bool,
) (string, error) {
	if s.profileExecutionResolver == nil {
		return profileID, nil
	}
	if validate {
		if err := s.profileExecutionResolver.ValidateProfile(ctx, session.AgentProfileID); err != nil {
			return "", err
		}
	}
	resolved, routeClaimed, err := s.resolveExecutionForLaunchSession(ctx, session)
	if err != nil {
		s.recordDynamicRouteResolutionFailure(ctx, session, err)
		return "", err
	}
	if !routeClaimed {
		if resolved.ExecutionProfileID == "" {
			return profileID, nil
		}
		routeNeedsClear := resolved.Generation == 0 &&
			(session.RouteGeneration != 0 || session.RouteState != "" || session.RouteReason != "")
		if (resolved.ExecutionProfileID != session.ExecutionProfileID &&
			session.RouteGeneration == 0 && resolved.Generation == 0) || routeNeedsClear {
			previousExecutionProfileID := session.ExecutionProfileID
			session.ExecutionProfileID = resolved.ExecutionProfileID
			session.RouteGeneration = resolved.Generation
			if routeNeedsClear {
				clearDynamicRouteProjection(session)
			}
			applyResolvedProfileSnapshot(session, resolved)
			if previousExecutionProfileID != resolved.ExecutionProfileID {
				session.DownstreamACPSessionID = ""
			}
			if err := s.repo.UpdateTaskSession(ctx, session); err != nil {
				return "", fmt.Errorf("persist resolved execution profile: %w", err)
			}
		}
		return resolved.ExecutionProfileID, nil
	}
	previousExecutionProfileID := session.ExecutionProfileID
	expectedState, expectedUpdatedAt := session.State, session.UpdatedAt
	applyResolvedExecution(session, resolved)
	if err := s.persistDynamicRouteProjection(
		ctx, session, previousExecutionProfileID, expectedState, expectedUpdatedAt,
	); err != nil {
		return "", fmt.Errorf("persist dynamic route attribution: %w", err)
	}
	return resolved.ExecutionProfileID, nil
}

func clearDynamicRouteProjection(session *models.TaskSession) {
	session.RouteState = ""
	session.RouteReason = ""
	session.RouteErrorCode = ""
	session.RouteErrorClass = ""
	session.RouteCatalogueVersion = ""
	session.RouteRetryOrdinal = 0
	session.RoutePendingOutcome = ""
	session.RouteDeadline = nil
}

func applyResolvedExecution(session *models.TaskSession, resolved agentruntime.ProfileExecution) {
	if session == nil {
		return
	}
	previousExecutionProfileID := session.ExecutionProfileID
	session.ExecutionProfileID = resolved.ExecutionProfileID
	session.RouteGeneration = resolved.Generation
	session.RouteState = "starting"
	session.RouteReason = resolved.Decision.Reason
	if session.RouteReason == "" {
		session.RouteReason = "candidate_order"
	}
	applyDynamicRouteDecisionProjection(session, resolved.Decision)
	// A new concrete candidate never inherits a provider-native ACP identity.
	// Reapplying the persisted route during restart must keep the identity so
	// native conversation resume remains possible.
	if previousExecutionProfileID != resolved.ExecutionProfileID {
		session.DownstreamACPSessionID = ""
	}
	applyResolvedProfileSnapshot(session, resolved)
}

func applyResolvedProfileSnapshot(session *models.TaskSession, resolved agentruntime.ProfileExecution) {
	if session == nil || resolved.Profile == nil {
		return
	}
	session.AgentProfileSnapshot = map[string]interface{}{
		"id":                           resolved.Profile.ID,
		"name":                         resolved.Profile.Name,
		"agent_id":                     resolved.Profile.AgentID,
		"model":                        resolved.Profile.Model,
		"mode":                         resolved.Profile.Mode,
		"config_options":               resolved.Profile.ConfigOptions,
		"auto_approve":                 resolved.Profile.AutoApprove,
		"dangerously_skip_permissions": resolved.Profile.DangerouslySkipPermissions,
		"cli_passthrough":              resolved.Profile.CLIPassthrough,
	}
	if resolved.AgentName != "" {
		session.AgentProfileSnapshot["agent_name"] = resolved.AgentName
	}
	session.IsPassthrough = resolved.Profile.CLIPassthrough
}

type taskSchedulingClaim struct {
	previousState v1.TaskState
	inFlight      int
	committed     bool
	restore       bool
}

// beginTaskScheduling records all overlapping starts that temporarily move a
// task to SCHEDULING. A failed start restores the prior state only after every
// overlapping start fails. One successful profile resolution commits the
// transition and prevents a later failed start from undoing it.
func (s *Service) beginTaskScheduling(ctx context.Context, taskID string) *taskSchedulingClaim {
	if taskID == "" {
		return nil
	}
	s.taskRuntimeStateMu.Lock()
	defer s.taskRuntimeStateMu.Unlock()

	currentTask, err := s.taskRepo.GetTask(ctx, taskID)
	if err != nil {
		s.logger.Warn("failed to read task before SCHEDULING transition",
			zap.String("task_id", taskID), zap.Error(err))
		return nil
	}
	if currentTask == nil {
		return nil
	}
	previousState := currentTask.State
	if err := s.taskRepo.UpdateTaskState(ctx, taskID, v1.TaskStateScheduling); err != nil {
		s.logger.Warn("failed to update task state to SCHEDULING",
			zap.String("task_id", taskID), zap.Error(err))
		return nil
	}

	if s.taskSchedulingClaims == nil {
		s.taskSchedulingClaims = make(map[string]*taskSchedulingClaim)
	}
	claim := s.taskSchedulingClaims[taskID]
	if claim == nil {
		claim = &taskSchedulingClaim{
			previousState: previousState,
			restore:       previousState != "" && previousState != v1.TaskStateScheduling,
		}
		s.taskSchedulingClaims[taskID] = claim
	}
	claim.inFlight++
	return claim
}

func (s *Service) finishTaskScheduling(
	ctx context.Context, taskID string, claim *taskSchedulingClaim, resolved bool,
) {
	if taskID == "" || claim == nil {
		return
	}
	s.taskRuntimeStateMu.Lock()
	defer s.taskRuntimeStateMu.Unlock()

	if resolved {
		claim.committed = true
	}
	claim.inFlight--
	if claim.inFlight > 0 {
		return
	}
	delete(s.taskSchedulingClaims, taskID)
	if claim.committed || !claim.restore {
		return
	}
	updated, err := s.taskRepo.UpdateTaskStateIfCurrentIn(
		ctx, taskID, claim.previousState, []v1.TaskState{v1.TaskStateScheduling},
	)
	if err != nil {
		s.logger.Warn("failed to restore task state after launch setup failed",
			zap.String("task_id", taskID), zap.Error(err))
		return
	}
	if updated {
		s.logger.Info("restored task state after launch setup failed",
			zap.String("task_id", taskID), zap.String("state", string(claim.previousState)))
	}
}

func (s *Service) recordDynamicRouteResolutionFailure(
	ctx context.Context,
	session *models.TaskSession,
	err error,
) {
	if session == nil || err == nil {
		return
	}
	var noCandidate *dynamicruntime.NoEligibleCandidateError
	if !errors.As(err, &noCandidate) {
		return
	}
	session.RouteGeneration = noCandidate.Generation
	session.RouteState = dynamicRouteStatusWaiting
	session.RouteReason = "no_eligible_candidate"
	session.UpdatedAt = time.Now().UTC()
	if updateErr := s.repo.UpdateTaskSession(ctx, session); updateErr != nil {
		s.logger.Warn("failed to persist dynamic route waiting state",
			zap.String("session_id", session.ID), zap.Error(updateErr))
	}
}

// createStartSession picks the right session-creation path for the task:
// Office tasks use the per-(task, agent) EnsureSessionForAgent path (so runs
// reuse one row across turns); kanban / quick-chat fall through to the
// per-launch PrepareSession used since day one. An Office task can be created
// before its runner seat is projected, so the run's captured identity or its
// resolved execution profile supplies the owner until the seat is assigned.
//
// The session-owner identity passed to EnsureSessionForAgentWithCreation is,
// by default, the task's runner seat (dbTask.AssigneeAgentProfileID). For a
// reviewer/approver run, officeAgentProfileID (the run's own agent, captured
// by the caller before step/routing overrides mutate agentProfileID) is used
// instead so each participant agent gets its own session per task.
func (s *Service) createStartSession(
	ctx context.Context, task *v1.Task,
	agentProfileID, officeAgentProfileID, executorID, executorProfileID, workflowStepID string,
) (string, bool, error) {
	return s.createStartSessionWithWorkflowRoute(ctx, task, agentProfileID, officeAgentProfileID, executorID, executorProfileID, workflowStepID, nil)
}

func (s *Service) createStartSessionWithWorkflowRoute(
	ctx context.Context, task *v1.Task,
	agentProfileID, officeAgentProfileID, executorID, executorProfileID, workflowStepID string,
	workflowRoute *models.WorkflowSessionRoute,
) (string, bool, error) {
	if workflowRoute != nil {
		if err := s.workflowRouteMutationAllowed(ctx, task.ID); err != nil {
			return "", false, err
		}
	}
	seed, err := preparedSessionSeedFromContext(ctx)
	if err != nil {
		return "", false, err
	}
	dbTask, err := s.repo.GetTask(ctx, task.ID)
	if err != nil || dbTask == nil || !dbTask.IsFromOffice {
		var sessionID string
		var prepareErr error
		if workflowRoute != nil {
			sessionID, prepareErr = s.executor.PrepareSessionWithWorkflowRouteAndSeed(ctx, task, agentProfileID, executorID, executorProfileID, workflowStepID, workflowRoute, seed)
		} else {
			sessionID, prepareErr = s.executor.PrepareSessionWithSeed(ctx, task, agentProfileID, executorID, executorProfileID, workflowStepID, seed)
		}
		return sessionID, prepareErr == nil, prepareErr
	}

	sessionOwnerID := s.officeSessionOwnerID(dbTask, agentProfileID, officeAgentProfileID)
	if sessionOwnerID == "" {
		var sessionID string
		var prepareErr error
		if workflowRoute != nil {
			sessionID, prepareErr = s.executor.PrepareSessionWithWorkflowRouteAndSeed(ctx, task, agentProfileID, executorID, executorProfileID, workflowStepID, workflowRoute, seed)
		} else {
			sessionID, prepareErr = s.executor.PrepareSessionWithSeed(ctx, task, agentProfileID, executorID, executorProfileID, workflowStepID, seed)
		}
		return sessionID, prepareErr == nil, prepareErr
	}
	if workflowRoute != nil {
		// Office sessions are identity-owned and may already exist. The route
		// promotion path handles an exact selected row; a fresh Office session
		// is not created through the generic PrepareSession transaction.
		return "", false, fmt.Errorf("workflow session routes are not supported for new office sessions")
	}
	session, created, ensureErr := s.executor.EnsureSessionForAgentWithCreationAndSeed(
		ctx, task, sessionOwnerID, agentProfileID, executorID, executorProfileID, seed,
	)
	if ensureErr != nil {
		return "", false, ensureErr
	}
	return session.ID, created, nil
}

// officeSessionOwnerID selects the stable identity for an Office session. A
// projected runner wins by default. When identity separation is enabled, a
// scheduler-captured participant identity wins for assigned runs. Before a
// runner seat is projected, the captured identity or execution profile keeps
// the session on the Office path instead of creating a generic workspace row.
func (s *Service) officeSessionOwnerID(task *models.Task, agentProfileID, officeAgentProfileID string) string {
	if task.AssigneeAgentProfileID == "" {
		if officeAgentProfileID != "" {
			return officeAgentProfileID
		}
		return agentProfileID
	}
	if officeAgentProfileID != "" {
		return officeAgentProfileID
	}
	return task.AssigneeAgentProfileID
}

// moveTaskToWorkflowStep moves a task to the target workflow step if provided and different from current.
func targetSessionStateTerminal(state models.TaskSessionState) bool {
	return state == models.TaskSessionStateCompleted ||
		state == models.TaskSessionStateFailed ||
		state == models.TaskSessionStateCancelled
}

func (s *Service) moveTaskToWorkflowStep(ctx context.Context, taskID, workflowStepID string) {
	if workflowStepID == "" {
		return
	}
	dbTask, err := s.repo.GetTask(ctx, taskID)
	if err != nil || dbTask.WorkflowStepID == workflowStepID {
		return
	}
	previousStepID := dbTask.WorkflowStepID
	dbTask.WorkflowStepID = workflowStepID
	dbTask.UpdatedAt = time.Now().UTC()
	if err := s.repo.UpdateTaskPreservingDeferredLaunch(ctx, dbTask); err != nil {
		s.logger.Warn("failed to move task to workflow step",
			zap.String("task_id", taskID),
			zap.String("workflow_step_id", workflowStepID),
			zap.Error(err))
		return
	}
	s.clearLowDiskResumeForTaskStep(ctx, taskID, previousStepID)
	s.publishTaskUpdated(ctx, dbTask)
}

// resolveEffectiveAgentProfile checks whether the task's workflow step overrides
// the agent profile. If the step (or workflow default) specifies a different
// profile, that profile is returned instead of the caller-provided one.
// This ensures the initial task start uses the step's agent — not just the
// workspace default the frontend sends.
func (s *Service) resolveEffectiveAgentProfile(ctx context.Context, taskID, workflowStepID, callerProfileID, existingProfileID string) (string, error) {
	if s.workflowStepGetter == nil {
		s.logger.Debug("resolveEffectiveAgentProfile: no workflowStepGetter, using caller profile",
			zap.String("task_id", taskID),
			zap.String("caller_profile", callerProfileID))
		return callerProfileID, nil
	}

	// Determine the effective step ID: explicit param > task's current step.
	effectiveStepID := workflowStepID
	if effectiveStepID == "" {
		if s.repo == nil {
			return "", fmt.Errorf("task repository unavailable while resolving workflow profile for task %q", taskID)
		}
		dbTask, err := s.repo.GetTask(ctx, taskID)
		if err != nil {
			return "", fmt.Errorf("load task %q while resolving effective workflow profile: %w", taskID, err)
		}
		if dbTask == nil {
			return "", fmt.Errorf("task %q not found while resolving effective workflow profile", taskID)
		}
		s.logger.Debug("resolveEffectiveAgentProfile: loaded task from DB",
			zap.String("task_id", taskID),
			zap.String("db_workflow_step_id", dbTask.WorkflowStepID))
		if dbTask.WorkflowStepID == "" {
			s.logger.Debug("resolveEffectiveAgentProfile: task has no workflow step, using caller profile",
				zap.String("task_id", taskID))
			return callerProfileID, nil
		}
		effectiveStepID = dbTask.WorkflowStepID
	}

	step, err := s.workflowStepGetter.GetStep(ctx, effectiveStepID)
	if err != nil {
		return "", fmt.Errorf("load workflow step %q while resolving effective workflow profile: %w", effectiveStepID, err)
	}
	if step == nil {
		s.logger.Debug("resolveEffectiveAgentProfile: workflow step not found, using caller profile",
			zap.String("task_id", taskID),
			zap.String("step_id", effectiveStepID),
		)
		return callerProfileID, nil
	}

	s.logger.Debug("resolveEffectiveAgentProfile: loaded step",
		zap.String("task_id", taskID),
		zap.String("step_id", effectiveStepID),
		zap.String("step_name", step.Name),
		zap.String("step_agent_profile_id", step.AgentProfileID),
		zap.String("step_workflow_id", step.WorkflowID))

	profileTask, err := s.loadTaskForWorkflowProfile(ctx, taskID)
	if err != nil {
		return "", err
	}
	stepProfile, err := s.resolveStepAgentProfileForTask(ctx, profileTask, step)
	if err != nil {
		return "", err
	}
	reuse := existingProfileID != "" && existingProfileID == stepProfile
	if err := s.checkRuleProfile(ctx, profileTask, step, reuse); err != nil {
		return "", err
	}
	s.logger.Debug("resolveEffectiveAgentProfile: resolved step profile",
		zap.String("task_id", taskID),
		zap.String("step_profile", stepProfile),
		zap.String("caller_profile", callerProfileID))

	if stepProfile == "" || stepProfile == callerProfileID {
		return callerProfileID, nil
	}

	s.logger.Info("overriding agent profile with workflow step profile",
		zap.String("task_id", taskID),
		zap.String("step_id", effectiveStepID),
		zap.String("step_name", step.Name),
		zap.String("caller_profile", callerProfileID),
		zap.String("step_profile", stepProfile))
	return stepProfile, nil
}

// postLaunchStart records the initial message and sets plan mode after a successful launch.
func (s *Service) postLaunchStart(
	ctx context.Context,
	taskID string,
	execution *executor.TaskExecution,
	prompt string,
	recordPlanMode, setPlanMode, autoStart, directUserInput bool,
	attachments []v1.MessageAttachment,
) {
	if execution.SessionID != "" {
		s.recordInitialMessage(ctx, taskID, execution.SessionID, prompt, recordPlanMode, autoStart, directUserInput, attachments)

		if setPlanMode {
			session, err := s.repo.GetTaskSession(ctx, execution.SessionID)
			if err == nil {
				s.setSessionPlanMode(ctx, session, true)
			}
		}

		// Persist prepare_result using SetSessionMetadataKey (json_set) which
		// atomically sets ONE key without touching others. This avoids the
		// read-modify-write race where UpdateSessionMetadata clobbers plan_mode.
		if execution.PrepareResult != nil && execution.PrepareResult.Success {
			pr := lifecycle.SerializePrepareResult(execution.PrepareResult)
			if err := s.repo.SetSessionMetadataKey(ctx, execution.SessionID, "prepare_result", pr); err != nil {
				s.logger.Warn("failed to persist prepare_result",
					zap.String("session_id", execution.SessionID), zap.Error(err))
			}
		}
	}
	go s.ensureSessionPRWatch(context.Background(), taskID, execution.SessionID, execution.WorktreeBranch)
}

type workflowPromptOptions struct {
	skipStepPrompt           bool
	trustedPromptContext     string
	promptReferencesPrepared bool
	preserveDirectPrompt     bool
	moveInstructions         string
}

func (s *Service) prepareFreshTaskPrompt(
	ctx context.Context,
	prompt, taskID, sessionID, workflowStepID string,
	planMode, isEphemeral, isPassthrough bool,
	entryOptions *workflowmove.EntryOptions,
) (string, bool, string) {
	if entryOptions == nil {
		return s.applyWorkflowAndPlanMode(ctx, prompt, taskID, sessionID, workflowStepID,
			planMode, isEphemeral, isPassthrough, false)
	}
	return s.applyWorkflowAndPlanModeWithPromptContextOptions(
		ctx, prompt, taskID, sessionID, workflowStepID, planMode, isEphemeral, isPassthrough,
		workflowPromptOptions{
			skipStepPrompt:   entryOptions.SkipStepPrompt,
			moveInstructions: workflowmove.WrapInstructions(entryOptions.Instructions),
		},
	)
}

func appendWorkflowMoveInstructions(prompt, instructions string) string {
	if instructions == "" || strings.Contains(prompt, workflowmove.InstructionsEnd) {
		return prompt
	}
	if prompt == "" {
		return instructions
	}
	return prompt + "\n\n" + instructions
}

// applyWorkflowAndPlanMode applies workflow step configuration and plan mode injection to a prompt.
// Returns the effective prompt and whether plan mode is active (from either the step or the caller).
// For ephemeral tasks (quick chat), workflow step processing is skipped since they have no workflow.
func (s *Service) applyWorkflowAndPlanMode(
	ctx context.Context,
	prompt string,
	taskID string,
	sessionID string,
	workflowStepID string,
	planMode bool,
	isEphemeral bool,
	isPassthrough bool,
	skipStepPrompt bool,
) (string, bool, string) {
	return s.applyWorkflowAndPlanModeWithPromptContext(
		ctx, prompt, taskID, sessionID, workflowStepID, planMode,
		isEphemeral, isPassthrough, skipStepPrompt, "",
	)
}

// applyWorkflowAndPlanModeWithPromptContext composes a workflow prompt when
// available and otherwise prepares the launch prompt directly. A direct
// message already has canonical reference content, so resolving it again
// would make persistence and ACP dispatch depend on mutable prompt records.
// Workflow-only prompts still use the normal expansion path.
func (s *Service) applyWorkflowAndPlanModeWithPromptContext(
	ctx context.Context,
	prompt string,
	taskID string,
	sessionID string,
	workflowStepID string,
	planMode bool,
	isEphemeral bool,
	isPassthrough bool,
	skipStepPrompt bool,
	trustedPromptContext string,
) (string, bool, string) {
	return s.applyWorkflowAndPlanModeWithPromptContextOptions(
		ctx, prompt, taskID, sessionID, workflowStepID, planMode,
		isEphemeral, isPassthrough, workflowPromptOptions{
			skipStepPrompt:       skipStepPrompt,
			trustedPromptContext: trustedPromptContext,
		},
	)
}

func (s *Service) applyWorkflowAndPlanModeWithPromptContextOptions(
	ctx context.Context,
	prompt string,
	taskID string,
	sessionID string,
	workflowStepID string,
	planMode bool,
	isEphemeral bool,
	isPassthrough bool,
	options workflowPromptOptions,
) (string, bool, string) {
	effectivePrompt := prompt
	promptReferenceContext := ""
	if isPassthrough && options.trustedPromptContext != "" {
		trustedBlock := sysprompt.Wrap(options.trustedPromptContext)
		if strings.Contains(effectivePrompt, trustedBlock) {
			effectivePrompt = strings.TrimSpace(strings.ReplaceAll(effectivePrompt, trustedBlock, ""))
		}
		// Dynamic routing can switch a prepared structured launch to a
		// passthrough profile. Hidden saved-prompt context must not reach its PTY.
		options.trustedPromptContext = ""
		promptReferenceContext = ""
	}

	stepHasPlanMode := false
	workflowPromptComposed := false
	// Skip workflow step prompt injection for ephemeral tasks - they don't have workflows
	if !isEphemeral && workflowStepID != "" && s.workflowStepGetter != nil {
		step, err := s.workflowStepGetter.GetStep(ctx, workflowStepID)
		if err != nil {
			s.logger.Warn("failed to get workflow step for prompt building",
				zap.String("workflow_step_id", workflowStepID),
				zap.Error(err))
		} else if step != nil {
			workflowPromptComposed = true
			stepHasPlanMode = step.HasOnEnterAction(wfmodels.OnEnterEnablePlanMode)
			effectivePrompt, promptReferenceContext = s.buildWorkflowPromptWithTrustedContextOptions(
				ctx, effectivePrompt, step, taskID, sessionID, isPassthrough, options,
			)
		}
	}
	if !workflowPromptComposed {
		effectivePrompt = appendWorkflowMoveInstructions(effectivePrompt, options.moveInstructions)
		effectivePrompt, promptReferenceContext = s.applyDirectPromptReferenceContext(
			ctx, effectivePrompt, isPassthrough, options.trustedPromptContext, options.promptReferencesPrepared,
		)
	}

	if planMode && !stepHasPlanMode {
		var parts []string
		parts = append(parts, sysprompt.Wrap(sysprompt.DefaultPlanPrefix()))
		parts = append(parts, effectivePrompt)
		effectivePrompt = strings.Join(parts, "\n\n")
	}

	return effectivePrompt, planMode || stepHasPlanMode, promptReferenceContext
}

func (s *Service) applyDirectPromptReferenceContext(
	ctx context.Context,
	prompt string,
	isPassthrough bool,
	trustedPromptContext string,
	promptReferencesPrepared bool,
) (string, string) {
	if trustedPromptContext != "" {
		trustedBlock := sysprompt.Wrap(trustedPromptContext)
		if !strings.Contains(prompt, trustedBlock) {
			prompt += "\n\n" + trustedBlock
		}
		return prompt, trustedPromptContext
	}
	if promptReferencesPrepared {
		// An accepted empty snapshot is authoritative. Re-expanding here
		// would observe saved-prompt definitions changed after admission.
		return prompt, ""
	}
	return s.expandPromptReferencesWithContext(ctx, prompt, isPassthrough)
}

// backfillInitialUserMessageIfMissing records the task's description as the
// first user message when the session has no messages at all. This covers the
// edge case where the initial launch failed before recordInitialMessage was
// called (postLaunchStart only runs after a successful LaunchAgent), leaving
// the chat empty even though the task carries the prompt the user originally
// typed.
//
// The check requires *zero* messages, not just zero user messages: if any
// agent output already exists from a partial prior run, the backfilled
// message would land at the bottom of the chat (CreateMessage stamps
// CreatedAt=now), which is worse than leaving the chat alone.
func (s *Service) backfillInitialUserMessageIfMissing(ctx context.Context, taskID, sessionID, prompt string) {
	if prompt == "" || s.messageCreator == nil {
		return
	}
	msgs, err := s.repo.ListMessages(ctx, sessionID)
	if err != nil {
		s.logger.Warn("backfill initial message: list messages failed",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return
	}
	if len(msgs) > 0 {
		return
	}
	s.recordInitialMessage(ctx, taskID, sessionID, prompt, false, false, false, nil)
}

// initialSubmissionUserMessageID keeps the first conversation row idempotent
// across launch and recovery paths.
func initialSubmissionUserMessageID(taskID, sessionID string) string {
	return uuid.NewSHA1(
		uuid.NameSpaceOID,
		[]byte("kandev:initial-submission:"+taskID+":"+sessionID),
	).String()
}

// recordInitialMessage creates the initial user message and updates session state after launch.
// autoStart marks the message as having been created by an automated trigger
// (workflow auto-start, PR/issue watch, Jira/Linear integration) so cleanup
// logic can distinguish "agent ran on its own" from "user actually engaged".
func (s *Service) recordInitialMessage(
	ctx context.Context,
	taskID, sessionID, prompt string,
	planModeActive, autoStart, directUserInput bool,
	attachments []v1.MessageAttachment,
) {
	s.recordInitialMessageForTurn(
		ctx, taskID, sessionID, s.getActiveTurnID(sessionID), prompt,
		planModeActive, autoStart, directUserInput, attachments,
	)
}

func (s *Service) recordInitialMessageForTurn(
	ctx context.Context,
	taskID, sessionID, turnID, prompt string,
	planModeActive, autoStart, directUserInput bool,
	attachments []v1.MessageAttachment,
) {
	if s.messageCreator != nil && (prompt != "" || len(attachments) > 0) {
		meta := NewUserMessageMeta().WithPlanMode(planModeActive).WithAutoStart(autoStart).
			WithDirectUserInput(directUserInput).WithAttachments(attachments)
		if err := s.messageCreator.CreateUserMessageIdempotent(
			ctx, initialSubmissionUserMessageID(taskID, sessionID), taskID, prompt,
			sessionID, turnID, meta.ToMap(),
		); err != nil {
			s.logger.Error("failed to create initial user message",
				zap.String("task_id", taskID),
				zap.Error(err))
		}
	}
}

// buildWorkflowPrompt constructs the effective prompt using workflow step configuration.
// If step.Prompt contains {{task_prompt}}, its first occurrence is replaced with
// the base prompt. Otherwise, step.Prompt fully replaces the base prompt.
// Step and workflow-level templates also substitute every occurrence of the
// single-brace placeholders {task_id}, {step_entry_number} and {task_title};
// these are resolved against the templates only, never inside the base prompt.
// If the step has enable_plan_mode in on_enter events, plan mode prefix is also prepended.
// Only true internal instructions are wrapped in <kandev-system> tags so they can be stripped from the visible chat.
func (s *Service) buildWorkflowPrompt(ctx context.Context, basePrompt string, step *wfmodels.WorkflowStep, taskID string, sessionID string, isPassthrough bool) string {
	prompt, _ := s.buildWorkflowPromptWithContext(ctx, basePrompt, step, taskID, sessionID, isPassthrough, false)
	return prompt
}

// buildWorkflowEntryPrompt applies the task-description fallback for one
// workflow entry. Empty steps use the description only when this call
// atomically claims the session's first prompt slot; non-empty step prompts
// keep their existing placeholder and replacement semantics.
func (s *Service) buildWorkflowEntryPrompt(
	ctx context.Context,
	taskDescription string,
	step *wfmodels.WorkflowStep,
	taskID, sessionID, incarnationID string,
	isPassthrough bool,
) (string, string, error) {
	basePrompt := taskDescription
	if step.Prompt == "" && strings.TrimSpace(taskDescription) != "" {
		fallback, err := s.claimWorkflowPromptFallback(ctx, taskID, step.ID, sessionID, incarnationID, taskDescription)
		if err != nil {
			return "", "", fmt.Errorf("failed to claim workflow prompt fallback: %w", err)
		}
		basePrompt = fallback
	}
	// A replacement session is intentionally a fresh prompt boundary. It has
	// no prior claim, so the task description is eligible again after a reused
	// session terminalizes during workflow entry.
	prompt, promptReferenceContext := s.buildWorkflowPromptWithContext(
		ctx, basePrompt, step, taskID, sessionID, isPassthrough, false,
	)
	return prompt, promptReferenceContext, nil
}

// workflowInstructionsHeading/End are stable, agent-facing markers for the
// optional workflow-level prompt block. Chat collapses everything between
// them by default. Do not i18n (sent to the model, same as step prompt English).
// The end marker is required so multi-paragraph workflow prompts do not break
// the frontend split (a first-blank-line heuristic would cut mid-body).
const (
	workflowInstructionsHeading = "## Workflow instructions"
	workflowInstructionsEnd     = "<!-- /workflow-instructions -->"
)

func (s *Service) buildWorkflowPromptWithContext(
	ctx context.Context,
	basePrompt string,
	step *wfmodels.WorkflowStep,
	taskID string,
	sessionID string,
	isPassthrough bool,
	skipStepPrompt bool,
) (string, string) {
	return s.buildWorkflowPromptWithContextOptions(
		ctx, basePrompt, step, taskID, sessionID, isPassthrough, skipStepPrompt, false,
		false,
	)
}

func (s *Service) buildWorkflowPromptWithContextOptions(
	ctx context.Context,
	basePrompt string,
	step *wfmodels.WorkflowStep,
	taskID string,
	sessionID string,
	isPassthrough bool,
	skipStepPrompt bool,
	preserveDirectPrompt bool,
	promptReferencesPrepared bool,
) (string, string) {
	return s.buildWorkflowPromptWithTrustedContextOptions(
		ctx, basePrompt, step, taskID, sessionID, isPassthrough, workflowPromptOptions{
			skipStepPrompt:           skipStepPrompt,
			preserveDirectPrompt:     preserveDirectPrompt,
			promptReferencesPrepared: promptReferencesPrepared,
		},
	)
}

// buildWorkflowPromptWithTrustedContext composes a workflow prompt without
// re-expanding an already canonical direct message. If the workflow step
// replaces the base prompt, it restores the exact trusted block so the
// accepted saved-prompt context remains available to the agent.
func (s *Service) buildWorkflowPromptWithTrustedContext(
	ctx context.Context,
	basePrompt string,
	step *wfmodels.WorkflowStep,
	taskID string,
	sessionID string,
	isPassthrough bool,
	skipStepPrompt bool,
	trustedPromptContext string,
) (string, string) {
	return s.buildWorkflowPromptWithTrustedContextOptions(
		ctx, basePrompt, step, taskID, sessionID, isPassthrough, workflowPromptOptions{
			skipStepPrompt:       skipStepPrompt,
			trustedPromptContext: trustedPromptContext,
		},
	)
}

func (s *Service) buildWorkflowPromptWithTrustedContextOptions(
	ctx context.Context,
	basePrompt string,
	step *wfmodels.WorkflowStep,
	taskID string,
	sessionID string,
	isPassthrough bool,
	options workflowPromptOptions,
) (string, string) {
	_ = sessionID
	var parts []string
	var taskTitleReferences []string

	if block, title := s.workflowInstructionsBlock(ctx, step, taskID); block != "" {
		parts = append(parts, block)
		if title != "" {
			taskTitleReferences = append(taskTitleReferences, title)
		}
	}

	// skip_step_prompt suppresses the step prompt and its task-description
	// fallback for this entry. The workflow block and move instructions remain.
	if !options.skipStepPrompt {
		// {step_entry_number} and {task_title} are resolved against the step's
		// own template before {{task_prompt}} substitution, so a literal token
		// inside basePrompt (task description / direct message) is never treated
		// as an interpolation target. The title is spliced in last, after
		// stepPromptBodyWithOptions, so its text is never scanned for tokens.
		// The step is copied rather than mutated in place because it may be a
		// cached/shared *wfmodels.WorkflowStep.
		interpolated := s.interpolateStepEntryNumberIfPresent(ctx, step.Prompt, taskID, step.ID)
		interpolated, title, finalizeTitle := s.reserveTaskTitleInStepTemplate(ctx, interpolated, taskID)
		if title != "" {
			taskTitleReferences = append(taskTitleReferences, title)
		}
		interpolatedStep := step
		if interpolated != step.Prompt {
			stepCopy := *step
			stepCopy.Prompt = interpolated
			interpolatedStep = &stepCopy
		}
		parts = append(parts, finalizeTitle(stepPromptBodyWithOptions(interpolatedStep, taskID, basePrompt, options.preserveDirectPrompt)))
	}

	joined := appendWorkflowMoveInstructions(strings.Join(parts, "\n\n"), options.moveInstructions)
	trustedPromptContext := options.trustedPromptContext
	if trustedPromptContext == "" && !options.promptReferencesPrepared {
		return s.expandPromptReferencesWithContext(ctx, joined, isPassthrough)
	}
	acceptedContext := trustedPromptContext
	if len(taskTitleReferences) > 0 {
		trustedPromptContext = s.appendTitlePromptReferencesToTrustedContext(
			ctx, strings.Join(taskTitleReferences, "\n\n"), trustedPromptContext, isPassthrough,
		)
	}
	if acceptedContext != "" && trustedPromptContext != acceptedContext {
		joined = strings.Replace(joined, sysprompt.Wrap(acceptedContext), sysprompt.Wrap(trustedPromptContext), 1)
	}
	if trustedPromptContext == "" {
		return joined, ""
	}
	trustedBlock := sysprompt.Wrap(trustedPromptContext)
	if strings.Contains(joined, trustedBlock) {
		return joined, trustedPromptContext
	}
	return joined + "\n\n" + trustedBlock, trustedPromptContext
}

// stepPromptBody renders the visible step prompt for one entry: the step's
// prompt template with {{task_prompt}} resolved to basePrompt, a step prompt
// without that placeholder used verbatim, or the base prompt when the step has
// no prompt of its own. It substitutes {task_id} itself; callers resolve
// {step_entry_number} and {task_title} in step.Prompt beforehand.
func stepPromptBody(step *wfmodels.WorkflowStep, taskID, basePrompt string) string {
	return stepPromptBodyWithOptions(step, taskID, basePrompt, false)
}

func stepPromptBodyWithOptions(step *wfmodels.WorkflowStep, taskID, basePrompt string, preserveDirectPrompt bool) string {
	if step.Prompt == "" {
		return basePrompt
	}
	interpolatedPrompt := sysprompt.InterpolatePlaceholders(step.Prompt, taskID)
	if strings.Contains(interpolatedPrompt, "{{task_prompt}}") {
		return strings.Replace(interpolatedPrompt, "{{task_prompt}}", basePrompt, 1)
	}
	if preserveDirectPrompt && strings.TrimSpace(basePrompt) != "" {
		return interpolatedPrompt + "\n\n" + basePrompt
	}
	// A step prompt without {{task_prompt}} is treated as the full visible prompt.
	return interpolatedPrompt
}

// workflowInstructionsBlock returns the visible "## Workflow instructions"
// section when the step's workflow has a non-empty prompt. Empty/whitespace
// prompts and missing getters/workflows omit the section entirely.
func (s *Service) workflowInstructionsBlock(ctx context.Context, step *wfmodels.WorkflowStep, taskID string) (string, string) {
	if s.workflowStepGetter == nil || step == nil || step.WorkflowID == "" {
		return "", ""
	}
	meta, err := s.getWorkflowMeta(ctx, step.WorkflowID)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to get workflow prompt for prompt building",
				zap.String("workflow_id", step.WorkflowID),
				zap.Error(err))
		}
		return "", ""
	}
	prompt := strings.TrimSpace(meta.Prompt)
	if prompt == "" {
		return "", ""
	}
	interpolated := sysprompt.InterpolatePlaceholders(prompt, taskID)
	interpolated = s.interpolateStepEntryNumberIfPresent(ctx, interpolated, taskID, step.ID)
	// The title is substituted last so its text is never scanned for tokens.
	interpolated, title := s.interpolateTaskTitleIfPresent(ctx, interpolated, taskID)
	interpolated = strings.TrimSpace(interpolated)
	if interpolated == "" {
		return "", ""
	}
	// Drop any accidental end-marker text from user content so chat split
	// cannot cut the block early (frontend also prefers the final marker).
	interpolated = strings.ReplaceAll(interpolated, workflowInstructionsEnd, "")
	interpolated = strings.TrimSpace(interpolated)
	if interpolated == "" {
		return "", ""
	}
	return workflowInstructionsHeading + "\n\n" + interpolated + "\n\n" + workflowInstructionsEnd, title
}

// stepEntryNumberToken is the exact literal REQ-TWS-001 substitutes in
// workflow prompt templates.
const stepEntryNumberToken = "{step_entry_number}"

// stepEntryNumber resolves the 1-based ordinal of the task's current entry
// into stepID from the append-only task_step_transitions ledger, floored at
// 1: a task whose prompt is being built has entered the step at least once,
// so 0 recorded rows (a zero-row task, or an empty taskID/stepID) means the
// ledger under-counts, not that the task never entered. The result is
// therefore a lower bound on the true entry count for a task whose history
// predates the ledger's first row (2026-08-16).
func (s *Service) stepEntryNumber(ctx context.Context, taskID, stepID string) (int, error) {
	if taskID == "" || stepID == "" {
		return 1, nil
	}
	count, err := s.repo.CountStepEntries(ctx, taskID, stepID)
	if err != nil {
		return 0, err
	}
	if count < 1 {
		return 1, nil
	}
	return count, nil
}

// interpolateStepEntryNumberIfPresent substitutes every occurrence of
// {step_entry_number} in template, issuing the count query only when the
// token is present (NFR-1: a template that does not ask must not pay). A
// count-query failure leaves the token verbatim and logs at warn rather than
// failing prompt building, so an un-migrated prompt degrades visibly instead
// of rendering an invented number.
func (s *Service) interpolateStepEntryNumberIfPresent(ctx context.Context, template, taskID, stepID string) string {
	if !strings.Contains(template, stepEntryNumberToken) {
		return template
	}
	entryNumber, err := s.stepEntryNumber(ctx, taskID, stepID)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to compute step entry number for prompt interpolation",
				zap.String("task_id", taskID),
				zap.String("step_id", stepID),
				zap.Error(err))
		}
		return template
	}
	return sysprompt.InterpolateStepEntryNumber(template, entryNumber)
}

// expandPromptReferences resolves "@name" saved-prompt references in prompt
// via the configured PromptReferenceExpander. When no expander is set, prompt
// is returned unchanged. Passthrough sessions skip expansion entirely: the
// prompt is written raw to a PTY with no <kandev-system> stripping step, so
// the expansion's hidden wrapper block would be typed into the terminal
// verbatim instead of staying hidden.
func (s *Service) expandPromptReferences(ctx context.Context, prompt string, isPassthrough bool) string {
	expanded, _ := s.expandPromptReferencesWithContext(ctx, prompt, isPassthrough)
	return expanded
}

func (s *Service) expandPromptReferencesWithContext(
	ctx context.Context,
	prompt string,
	isPassthrough bool,
) (string, string) {
	if s.promptExpander == nil || isPassthrough {
		return prompt, ""
	}
	var zapLogger *zap.Logger
	if s.logger != nil {
		zapLogger = s.logger.Zap()
	}
	return s.promptExpander.AppendReferenceExpansionsWithContext(ctx, prompt, zapLogger)
}

type strictPromptReferenceExpander interface {
	AppendReferenceExpansionsWithContextStrict(
		context.Context, string, *zap.Logger,
	) (string, string, error)
}

// expandPromptReferencesWithContextStrict is used by recovery paths that must
// stop before reset or dispatch when a saved prompt cannot be read.
func (s *Service) expandPromptReferencesWithContextStrict(
	ctx context.Context,
	prompt string,
	isPassthrough bool,
) (string, string, error) {
	if s.promptExpander == nil || isPassthrough {
		return prompt, "", nil
	}
	var zapLogger *zap.Logger
	if s.logger != nil {
		zapLogger = s.logger.Zap()
	}
	if strict, ok := s.promptExpander.(strictPromptReferenceExpander); ok {
		return strict.AppendReferenceExpansionsWithContextStrict(ctx, prompt, zapLogger)
	}
	expanded, referenceContext := s.promptExpander.AppendReferenceExpansionsWithContext(ctx, prompt, zapLogger)
	return expanded, referenceContext, nil
}

func (s *Service) appendTitlePromptReferencesToTrustedContext(
	ctx context.Context,
	title string,
	trustedContext string,
	isPassthrough bool,
) string {
	if s.promptExpander == nil || isPassthrough || !strings.Contains(title, "@") {
		return trustedContext
	}
	var zapLogger *zap.Logger
	if s.logger != nil {
		zapLogger = s.logger.Zap()
	}
	return s.promptExpander.AppendReferenceExpansionsToTrustedContext(ctx, title, trustedContext, zapLogger)
}

// PrepareDirectPrompt applies the same backend-owned saved-prompt expansion
// used by workflow prompts to a direct user message. Message handlers call it
// before persistence so the stored content and the first dispatched prompt
// share one canonical representation.
func (s *Service) PrepareDirectPrompt(
	ctx context.Context,
	prompt string,
	isPassthrough bool,
) (string, string) {
	return s.expandPromptReferencesWithContext(ctx, prompt, isPassthrough)
}

// ResumeTaskSession restarts a specific task session using its stored worktree.
func (s *Service) ResumeTaskSession(ctx context.Context, taskID, sessionID string) (*executor.TaskExecution, error) {
	return s.ResumeTaskSessionWithOptions(ctx, taskID, sessionID, executor.ResumeOptions{})
}

// ResumeTaskSessionWithOptions restarts a task session with an explicit
// recovery permission. The default ResumeTaskSession path remains unchanged.
func (s *Service) ResumeTaskSessionWithOptions(
	ctx context.Context,
	taskID, sessionID string,
	options executor.ResumeOptions,
) (*executor.TaskExecution, error) {
	return s.resumeTaskSessionWithContinuation(ctx, taskID, sessionID, options, nil)
}

// ResumeTaskSessionAndPrompt keeps one recovery attempt alive from the initial
// resume through the prompt provider acceptance boundary. The message handler
// uses this compound operation for an internal retry so cancellation cannot
// settle the session between ResumeTaskSession and PromptTask.
func (s *Service) ResumeTaskSessionAndPrompt(
	ctx context.Context,
	taskID, sessionID, prompt, model string,
	planMode bool,
	attachments []v1.MessageAttachment,
) (*PromptResult, error) {
	return s.resumeTaskSessionAndPrompt(ctx, taskID, sessionID, prompt, model, planMode, attachments, promptTaskOptions{})
}

// ResumeTaskSessionAndPromptWithPromptContext keeps an accepted direct prompt's
// server-owned reference snapshot, validated entity references, and observed Stop
// through the compound recovery retry. The values are never inferred from prompt
// text or re-expanded after admission.
func (s *Service) ResumeTaskSessionAndPromptWithPromptContext(
	ctx context.Context,
	taskID, sessionID, prompt, model string,
	planMode bool,
	attachments []v1.MessageAttachment,
	promptReferenceContext string,
	promptReferencesPrepared bool,
	references []v1.EntityReference,
	initialTaskBriefDispatchOwner bool,
	submissionID, resumeStopID string,
) (*PromptResult, error) {
	return s.resumeTaskSessionAndPrompt(ctx, taskID, sessionID, prompt, model, planMode, attachments, promptTaskOptions{
		deliverySubmissionID:          submissionID,
		deliveryMessageID:             submissionID,
		promptAlreadyComposed:         true,
		fallbackUsesEffectivePrompt:   true,
		promptReferenceContext:        promptReferenceContext,
		promptReferencesPrepared:      promptReferencesPrepared,
		entityReferences:              append([]v1.EntityReference(nil), references...),
		initialTaskBriefDispatchOwner: initialTaskBriefDispatchOwner,
		resumeStopID:                  resumeStopID,
	})
}

func (s *Service) resumeTaskSessionAndPrompt(
	ctx context.Context,
	taskID, sessionID, prompt, model string,
	planMode bool,
	attachments []v1.MessageAttachment,
	promptOptions promptTaskOptions,
) (*PromptResult, error) {
	var result *PromptResult
	_, err := s.resumeTaskSessionWithContinuation(
		ctx,
		taskID,
		sessionID,
		executor.ResumeOptions{Origin: string(launchOriginManual)},
		func(resumeCtx context.Context, attempt *resumeAttempt, _ *executor.TaskExecution) error {
			var promptErr error
			options := promptOptions
			options.resumeAttempt = attempt
			result, promptErr = s.promptTask(
				resumeCtx,
				taskID,
				sessionID,
				prompt,
				model,
				planMode,
				attachments,
				false,
				launchOriginManual,
				options,
			)
			return promptErr
		},
	)
	return result, err
}

func (s *Service) resumeTaskSessionWithContinuation(
	ctx context.Context,
	taskID, sessionID string,
	options executor.ResumeOptions,
	continuation func(context.Context, *resumeAttempt, *executor.TaskExecution) error,
) (*executor.TaskExecution, error) {
	return s.resumeTaskSessionWithContinuationAndReservation(ctx, taskID, sessionID, options, continuation, nil)
}

//nolint:cyclop,gocognit,funlen // Resume coordinates state validation, launch recovery, and ready-state persistence.
func (s *Service) resumeTaskSessionWithContinuationAndReservation(
	ctx context.Context,
	taskID, sessionID string,
	options executor.ResumeOptions,
	continuation func(context.Context, *resumeAttempt, *executor.TaskExecution) error,
	preReserved *sessionKeyedCeilingReservation,
) (*executor.TaskExecution, error) {
	if identity, ok := transientLaunchIdentityFromResumeOptions(options); ok {
		ctx = withTransientLaunchRetryContext(ctx, identity)
	}
	if retryLaunchInContext(ctx) == nil && s.automationOwnsRetrySession(ctx, taskID, sessionID) {
		return nil, automation.ErrRetryLaunchUncertain
	}

	if err := validateSessionRecoverySettingsPolicyAction(recoveryActionResume, options.SettingsPolicy); err != nil {
		return nil, err
	}
	if admittedCtx, releaseAdmission, admitErr := s.acquireSessionLaunchAdmission(ctx, sessionID); admitErr != nil {
		return nil, admitErr
	} else {
		defer releaseAdmission()
		ctx = admittedCtx
	}
	if err := s.checkStartupRoundOwnership(ctx, sessionID); err != nil {
		return nil, err
	}
	entryBinding := ceilingEntryBindingFromContext(ctx)
	s.logger.Debug("resuming task session",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID))
	// Route actions claim ownership before they enter the lifecycle lock. Keep
	// the same order so recovery cannot pass a route claim while using a stale
	// session projection.
	releaseRouteOperationLock := s.acquireSessionRouteOperationLock(sessionID)
	defer releaseRouteOperationLock()
	releaseLifecycleLock := s.acquireSessionLifecycleLock(sessionID)
	defer releaseLifecycleLock()
	if identity, ok := transientLaunchFailureFromContext(ctx); ok {
		if err := s.validateTransientLaunchFailure(ctx, taskID, sessionID, identity); err != nil {
			return nil, err
		}
	}

	admission, err := s.prepareResumeSessionAdmission(ctx, taskID, sessionID, options, continuation != nil, entryBinding)
	if err != nil {
		return nil, err
	}
	if admission.attempt == nil {
		return admission.existingExecution, nil
	}
	session := admission.session
	options = admission.options
	attempt := admission.attempt
	defer attempt.finish(s.resumeAttemptStore())
	initialPromptHeld := false
	if options.HoldForInitialPrompt {
		if !s.resumeAttemptStore().holdForInitialPrompt(attempt) {
			return nil, ErrResumeAttemptCancelled
		}
		initialPromptHeld = true
		defer func() {
			if initialPromptHeld {
				s.resumeAttemptStore().abortInitialPromptHold(attempt)
			}
		}()
	}
	session, options, err = s.refreshProviderRestoredResumeAdmission(
		ctx, taskID, sessionID, session, options, attempt,
	)
	if err != nil {
		return nil, err
	}
	resumeCtx := cancellableResumeContext(attempt)
	decorateResumeFailure := func(failure error) error {
		return s.decorateResumeFailure(resumeCtx, taskID, sessionID, attempt, failure)
	}
	s.noteMissingWorktreesBeforeResume(sessionID, session)
	branchRecoveryBefore := s.captureBranchRecoveryBeforeResume(resumeCtx, taskID, sessionID, options)
	persistBranchRecovery := func() {
		if options.AllowBranchReplacement {
			s.persistBranchRecoveryWarnings(resumeCtx, taskID, sessionID, branchRecoveryBefore)
		}
	}

	seam4Res, deferred, err := s.admitResumeSessionLaunch(
		ctx, resumeCtx, taskID, sessionID, session, options, entryBinding, preReserved, attempt, decorateResumeFailure,
	)
	if err != nil {
		return nil, err
	}
	if deferred {
		return nil, nil
	}
	defer seam4Res.releaseIfNotConsumed()

	dispatchCtx, releaseCeilingDispatch, err := s.prepareResumeDispatch(
		resumeCtx, taskID, sessionID, session, entryBinding, attempt, decorateResumeFailure,
	)
	if err != nil {
		return nil, err
	}
	if options.BeforeInitialPromptDispatch != nil {
		releaseOnce := sync.Once{}
		release := func() { releaseOnce.Do(releaseCeilingDispatch) }
		options.OnInitialPromptDispatched = release
		options.OnInitialPromptFailed = release
		releaseCeilingDispatch = release
	}
	releaseDispatchOnReturn := true
	defer func() {
		if releaseDispatchOnReturn {
			releaseCeilingDispatch()
		}
	}()
	options.AfterRuntimeAdmitted = func(admittedCtx context.Context) {
		s.abandonOpenTurnsForResume(admittedCtx, sessionID)
	}
	execution, err := s.resumeSessionWithDynamicRoute(executor.WithStartupRecoveryRound(dispatchCtx, startupRoundFromContext(resumeCtx).attempt()), session, true, options)
	if options.BeforeInitialPromptDispatch == nil || err != nil || execution == nil {
		releaseCeilingDispatch()
	}
	if execution != nil {
		attempt.setExecutionID(execution.AgentExecutionID)
	}
	round := startupRoundFromContext(resumeCtx)
	if round != nil && err != nil {
		// Only the bare duplicate sentinel permits a join. Wrapped errors must settle the round.
		if err != executor.ErrExecutionAlreadyRunning {
			return nil, s.settleRoundCandidate(resumeCtx, round, execution, err)
		}
		s.resumeAttemptStore().observeExisting(attempt)
	}
	if attemptErr := s.validateResumeAttempt(attempt); attemptErr != nil {
		s.cleanupCancelledResumeAttempt(attempt)
		return nil, attemptErr
	}
	waitForResume := s.waitForResumedSessionStarted
	if continuation != nil {
		waitForResume = s.waitForResumedSessionReady
	}
	var readySession *models.TaskSession
	if err != nil {
		// If the execution is already running (duplicate resume request), return it as success.
		if errors.Is(err, executor.ErrExecutionAlreadyRunning) && (options.RequiredNativeConversationID == "" || round != nil) {
			execution, readySession, err = s.recoverAlreadyRunningResume(resumeCtx, taskID, sessionID, options, waitForResume)
			if round != nil && err != nil {
				return nil, &retainedResumeError{err}
			}
			if round != nil && execution != nil {
				registry := s.resumeAttemptStore()
				if !registry.beginAdoption(attempt) {
					return nil, ErrResumeAttemptCancelled
				}
				if bindErr := s.bindExistingResumeAttempt(resumeCtx, sessionID); bindErr != nil {
					// Observing preserves the prior binding. A failed join still has no teardown rights.
					registry.observeExisting(attempt)
					return nil, &retainedResumeError{bindErr}
				}
			}
			if execution != nil {
				attempt.setExecutionID(execution.AgentExecutionID)
			}
			if attemptErr := s.validateResumeAttempt(attempt); attemptErr != nil {
				s.cleanupCancelledResumeAttempt(attempt)
				return nil, attemptErr
			}
			if err != nil && errors.Is(err, ErrAgentNotReadyForPrompt) {
				persistBranchRecovery()
				return nil, decorateResumeFailure(err)
			}
		}
		if err != nil {
			if attemptErr := s.validateResumeAttempt(attempt); attemptErr != nil {
				s.cleanupCancelledResumeAttempt(attempt)
				return nil, attemptErr
			}
			// Task was archived while the resume was in flight — return the error
			// without mutating task/session state (archive already handled cleanup).
			// Check both the sentinel (early rejection) and re-read the task to catch
			// the race where archive completed after the executor's archived check.
			if errors.Is(err, executor.ErrTaskArchived) {
				return nil, err
			}
			if task, taskErr := s.repo.GetTask(resumeCtx, taskID); taskErr == nil && task != nil && task.ArchivedAt != nil {
				return nil, executor.ErrTaskArchived
			}
			if s.recordResumeCleanupFailure(resumeCtx, attempt, err) {
				return nil, decorateResumeFailure(err)
			}
			// The executor already settled this startup under its attempt fence.
			// A second launch failure transition could overwrite a later owner.
			if execution != nil && options.WaitingFreshStart(session.State) {
				return nil, decorateResumeFailure(routingerr.SanitizeError(err))
			}
			if owned, _ := resumeCtx.Value(continuationOwnedContextKey{}).(bool); owned {
				return execution, decorateResumeFailure(err)
			}
			if executor.IsSafeResumeInspectionDeferral(err) {
				return nil, decorateResumeFailure(err)
			}
			if executor.RetriesDamagedJournal(resumeCtx, err) {
				return nil, err
			}
			persistBranchRecovery()
			// Use resumeCtx (WithoutCancel) for the failure-recording writes too —
			// if the caller's ctx was already cancelled (e.g. WS client navigated
			// away), the SessionStateFailed and TaskStateFailed updates would
			// themselves fail with "context canceled" and leave the task stuck
			// looking "running" forever.
			// ResumeSession launches the workspace directly rather than through
			// LaunchPreparedSession. Record this failure with the same state CAS,
			// persisted recovery claim, and archive-safe task CAS as early launch.
			err = s.branchRecoveryError(resumeCtx, taskID, sessionID, err)
			return nil, decorateResumeFailure(s.handleSessionLaunchFailure(
				resumeCtx, taskID, sessionID, err, session,
			))
		}
	}
	if readySession == nil {
		readySession, err = waitForResume(resumeCtx, sessionID)
		if err != nil {
			if round := startupRoundFromContext(resumeCtx); round != nil {
				return nil, s.settleRoundCandidate(resumeCtx, round, execution, err)
			}
			if attemptErr := s.validateResumeAttempt(attempt); attemptErr != nil {
				s.cleanupCancelledResumeAttempt(attempt)
				return nil, attemptErr
			}
			persistBranchRecovery()
			if options.RequiredNativeConversationID != "" {
				return execution, decorateResumeFailure(err)
			}
			return nil, decorateResumeFailure(err)
		}
	}
	if attemptErr := s.validateResumeAttempt(attempt); attemptErr != nil {
		s.cleanupCancelledResumeAttempt(attempt)
		return nil, attemptErr
	}
	execution.SessionState = v1.TaskSessionState(readySession.State)
	seam4Res.consume()
	persistBranchRecovery()
	if err := s.activateResumedDynamicRoute(resumeCtx, readySession); err != nil {
		return nil, decorateResumeFailure(fmt.Errorf("resumed dynamic route activation failed: %w", err))
	}

	// Owned initial submissions are written after provider acceptance so the
	// transcript row can use the accepted turn identity. Ordinary resumes keep
	// their legacy description backfill behavior.
	if task, taskErr := s.repo.GetTask(resumeCtx, taskID); taskErr != nil {
		s.logger.Warn("resume: failed to load task for initial message backfill",
			zap.String("task_id", taskID),
			zap.Error(taskErr))
	} else if task != nil {
		if options.InitialPromptSubmission == nil && !options.SuppressInitialMessageBackfill {
			s.backfillInitialUserMessageIfMissing(resumeCtx, taskID, sessionID, task.Description)
		} else if options.InitialPromptSubmission != nil {
			recorded, recordErr := s.initialSubmissionUserMessageExists(
				resumeCtx, taskID, sessionID, options.InitialPromptSubmission,
			)
			if recordErr != nil {
				s.logger.Warn("resume: failed to check original submission transcript row",
					zap.String("task_id", taskID), zap.Error(recordErr))
			}
			resumeCtx = withInitialSubmissionTranscriptRecorded(resumeCtx, recordErr == nil && recorded)
		}
	}

	if startupRoundFromContext(ctx) == nil {
		s.supersedeStartupMarker(resumeCtx, taskID, sessionID)
	}

	s.logger.Debug("task session resumed",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID))

	go s.ensureSessionPRWatch(context.Background(), taskID, execution.SessionID, execution.WorktreeBranch)
	if continuation != nil {
		continuationErr := continuation(resumeCtx, attempt, execution)
		if initialPromptHeld {
			s.resumeAttemptStore().releaseInitialPromptHold(attempt)
			initialPromptHeld = false
		}
		return execution, decorateResumeFailure(continuationErr)
	}

	if options.BeforeInitialPromptDispatch != nil && execution != nil {
		// The executor registered provider-admission callbacks that release the
		// workflow-entry dispatch fence after the initial prompt settles.
		releaseDispatchOnReturn = false
	}
	return execution, nil
}

// abandonOpenTurnsForResume clears predecessor turns after the lifecycle
// admits a resume and before startup can publish readiness. A retryable
// recovery-guard refusal never reaches this point, so its open turns survive.
func (s *Service) abandonOpenTurnsForResume(ctx context.Context, sessionID string) {
	if s.turnService == nil {
		return
	}
	s.activeTurns.Delete(sessionID)
	if err := s.turnService.AbandonOpenTurns(ctx, sessionID); err != nil {
		s.logger.Warn("failed to abandon orphan turns on resume; continuing",
			zap.String("session_id", sessionID),
			zap.Error(err))
	}
}

func (s *Service) admitResumeSessionLaunch(
	ctx, resumeCtx context.Context,
	taskID, sessionID string,
	session *models.TaskSession,
	options executor.ResumeOptions,
	entryBinding *models.CeilingWorkflowEntryBinding,
	preReserved *sessionKeyedCeilingReservation,
	attempt *resumeAttempt,
	decorateFailure func(error) error,
) (*sessionKeyedCeilingReservation, bool, error) {
	isOfficeTask, err := s.lookupOfficeTask(resumeCtx, taskID)
	if err != nil {
		if attemptErr := s.validateResumeAttempt(attempt); attemptErr != nil {
			s.cleanupCancelledResumeAttempt(attempt)
			return nil, false, attemptErr
		}
		return nil, false, decorateFailure(fmt.Errorf("failed to determine office task status: %w", err))
	}
	if isOfficeTask {
		return nil, false, decorateFailure(errOfficeTaskResumeRequiresScheduler)
	}
	admissionCtx := ctx
	releaseAdmission := func() {}
	if isSessionOpenRecoveryContext(ctx) {
		admissionCtx, releaseAdmission = s.lockCeilingEntryAdmission(ctx, taskID)
	}
	seam4Res, deferred, err := func() (*sessionKeyedCeilingReservation, bool, error) {
		defer releaseAdmission()
		if isSessionOpenRecoveryContext(ctx) {
			if reason := s.sessionOpenRecoveryBlockReason(admissionCtx, taskID, session); reason != "" {
				return nil, false, &sessionOpenRecoveryBlockedError{reason: reason}
			}
		}
		if preReserved != nil {
			return preReserved, false, nil
		}
		return s.admitOrDeferSeam4(admissionCtx, taskID, sessionID, launchOrigin(options.Origin),
			seam4ResumePayloadWithBinding(sessionID, options, entryBinding))
	}()
	if err != nil || deferred {
		return seam4Res, deferred, err
	}
	s.recordManualOverrideIfAdmitted(ctx, taskID, sessionID, seam4Res.manualOverride,
		seam4Res.population, seam4Res.populationKnown, seam4Res.ceiling)
	return seam4Res, false, nil
}

func (s *Service) prepareResumeDispatch(
	resumeCtx context.Context,
	taskID, sessionID string,
	session *models.TaskSession,
	entryBinding *models.CeilingWorkflowEntryBinding,
	attempt *resumeAttempt,
	decorateFailure func(error) error,
) (context.Context, func(), error) {
	if _, err := s.resolveDynamicLaunchExecution(resumeCtx, session, session.AgentProfileID, true); err != nil {
		if attemptErr := s.validateResumeAttempt(attempt); attemptErr != nil {
			s.cleanupCancelledResumeAttempt(attempt)
			return nil, nil, attemptErr
		}
		return nil, nil, decorateFailure(err)
	}
	if err := s.validateClaimedCeilingBinding(resumeCtx, taskID, entryBinding); err != nil {
		s.cleanupCancelledResumeAttempt(attempt)
		return nil, nil, err
	}
	dispatchCtx, releaseCeilingDispatch, err := s.commitCeilingEntryDispatch(
		resumeCtx, taskID, entryBinding,
	)
	if err != nil {
		s.cleanupCancelledResumeAttempt(attempt)
		return nil, nil, err
	}
	return dispatchCtx, releaseCeilingDispatch, nil
}

func (s *Service) refreshProviderRestoredResumeAdmission(
	ctx context.Context,
	taskID, sessionID string,
	session *models.TaskSession,
	options executor.ResumeOptions,
	attempt *resumeAttempt,
) (*models.TaskSession, executor.ResumeOptions, error) {
	if options.SettingsPolicy != executor.ResumeSettingsPolicyProviderRestored {
		return session, options, nil
	}
	currentSession, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, options, fmt.Errorf("reload session at provider-restored recovery admission: %w", err)
	}
	if currentSession == nil || currentSession.TaskID != taskID {
		return nil, options, fmt.Errorf("session not found at provider-restored recovery admission")
	}
	if err := s.validateProviderRestoredRecoveryEligibility(ctx, taskID, currentSession); err != nil {
		return nil, options, err
	}
	if !s.resumeAttemptStore().setSettingsPolicy(attempt, options.SettingsPolicy) {
		return nil, options, ErrResumeAttemptCancelled
	}
	options.SettingsPolicy = s.resumeAttemptStore().settingsPolicy(attempt)
	return currentSession, options, nil
}

type resumeSessionAdmission struct {
	session           *models.TaskSession
	options           executor.ResumeOptions
	attempt           *resumeAttempt
	existingExecution *executor.TaskExecution
}

type resumeSessionCandidate struct {
	session *models.TaskSession
	options executor.ResumeOptions
	running *models.ExecutorRunning
}

func (s *Service) prepareResumeSessionAdmission(
	ctx context.Context,
	taskID, sessionID string,
	options executor.ResumeOptions,
	hasContinuation bool,
	entryBinding *models.CeilingWorkflowEntryBinding,
) (*resumeSessionAdmission, error) {
	candidate, err := s.loadResumeSessionCandidate(ctx, taskID, sessionID, options, entryBinding)
	if err != nil {
		return nil, err
	}
	shortcut, err := s.resumeSessionProvenanceShortcut(ctx, taskID, sessionID, candidate)
	if err != nil {
		return nil, err
	}
	if shortcut != nil {
		return &resumeSessionAdmission{existingExecution: shortcut}, nil
	}
	attempt, owner, err := s.beginResumeAttempt(ctx, taskID, sessionID)
	if err != nil {
		return nil, err
	}
	if !owner {
		return s.joinResumeSessionAdmission(ctx, sessionID, candidate.options, hasContinuation, attempt)
	}
	if s.retireStartingConfigCaptureBeforeResume(ctx, candidate.session) {
		if latest, reloadErr := s.repo.GetTaskSession(ctx, sessionID); reloadErr == nil && latest != nil {
			candidate.session = latest
		}
	}
	return &resumeSessionAdmission{session: candidate.session, options: candidate.options, attempt: attempt}, nil
}

func (s *Service) resumeSessionProvenanceShortcut(
	ctx context.Context,
	taskID, sessionID string,
	candidate *resumeSessionCandidate,
) (*executor.TaskExecution, error) {
	if candidate.options.FocusedSpriteExecutionID != "" {
		if err := s.validateSpriteFocus(ctx, candidate); err != nil {
			return nil, err
		}
		existing, _ := s.executor.GetExecutionBySession(sessionID)
		return existing, nil
	}
	if !candidate.options.RequireIdleSuspensionProvenance {
		return nil, nil
	}
	shortcut, err := s.idleSuspensionResumeShortcut(ctx, taskID, sessionID, candidate.session, candidate.running)
	if err != nil || shortcut != nil {
		return shortcut, err
	}
	candidate.options.AllowCompletedSessionResume = candidate.session.State == models.TaskSessionStateCompleted
	return nil, nil
}

func (s *Service) loadResumeSessionCandidate(
	ctx context.Context,
	taskID, sessionID string,
	options executor.ResumeOptions,
	entryBinding *models.CeilingWorkflowEntryBinding,
) (*resumeSessionCandidate, error) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if session.TaskID != taskID {
		return nil, fmt.Errorf("task session does not belong to task")
	}
	// A claim still "starting" behind a live, prompt-ready runtime is an
	// unfinished activation write, so this admission attempt retries the durable
	// completion for the current generation before the pending-route guard can
	// reject it.
	if session.RouteState != "" && session.RouteState != dynamicRouteStatusActive &&
		!s.explicitRecoveryOwnsStrandedStartingRoute(ctx, session, options) &&
		!s.completeReadyStrandedStartingRoute(ctx, session) {
		return nil, &sessionOpenRecoveryBlockedError{reason: autoResumeBlockedDynamicRoute}
	}
	if err := s.validateClaimedCeilingBinding(ctx, taskID, entryBinding); err != nil {
		return nil, err
	}
	allowCompletedResume := options.AllowCompletedSessionResume &&
		session.State == models.TaskSessionStateCompleted
	// The completed-session permission is valid only for the exact completed
	// row admitted by the caller. Do not let an option intended for that state
	// alter the ordinary FAILED/CANCELLED recovery paths.
	options.AllowCompletedSessionResume = allowCompletedResume
	// Check terminal state before executor lookup because cleanup commonly
	// removes the row and callers should receive the terminal-state rejection.
	if session.State == models.TaskSessionStateCompleted && !allowCompletedResume {
		return nil, fmt.Errorf("session is completed and cannot be resumed; create a new session instead")
	}
	running, err := s.repo.GetExecutorRunningBySessionID(ctx, sessionID)
	if err != nil && !errors.Is(err, models.ErrExecutorRunningNotFound) {
		return nil, fmt.Errorf("load runtime inventory for session: %w", err)
	}
	if resumeRequiresExecutorRecord(session, running, err, options, allowCompletedResume) {
		// Passive resume requires retained inventory. Explicit recovery can
		// reconstruct it through the executor's workspace admission path.
		return nil, fmt.Errorf("session is not resumable: no executor record")
	}
	return &resumeSessionCandidate{session: session, options: options, running: running}, nil
}

func resumeRequiresExecutorRecord(
	session *models.TaskSession,
	running *models.ExecutorRunning,
	lookupErr error,
	options executor.ResumeOptions,
	allowCompletedResume bool,
) bool {
	return (lookupErr != nil || running == nil) &&
		session.State != models.TaskSessionStateCancelled &&
		session.State != models.TaskSessionStateFailed &&
		!models.HasInterruptedRecoveryPending(session.Metadata) &&
		options.RequiredNativeConversationID == "" &&
		options.RecoveryAction == "" &&
		!allowCompletedResume
}

func (s *Service) joinResumeSessionAdmission(
	ctx context.Context,
	sessionID string,
	options executor.ResumeOptions,
	hasContinuation bool,
	attempt *resumeAttempt,
) (*resumeSessionAdmission, error) {
	if options.SettingsPolicy == executor.ResumeSettingsPolicyProviderRestored {
		return nil, fmt.Errorf("provider-restored recovery is already owned by another resume attempt")
	}
	if hasContinuation {
		// A compound retry cannot safely hand its prompt to an attempt owned by
		// another caller. The owner may finish before provider admission.
		return nil, fmt.Errorf("%w: recovery is already owned by another caller", ErrResumeAttemptCancelled)
	}
	// Share a completed result when another recovery path owns the attempt.
	waitCtx, cancelWait := context.WithTimeout(context.WithoutCancel(ctx), cancellationOperationTTL)
	waitErr := attempt.wait(waitCtx)
	cancelWait()
	if waitErr != nil {
		return nil, waitErr
	}
	if attempt.context().Err() != nil {
		return nil, ErrResumeAttemptCancelled
	}
	if execution, ok := s.executor.GetExecutionBySession(sessionID); ok && execution != nil {
		return &resumeSessionAdmission{existingExecution: execution}, nil
	}
	return nil, ErrResumeAttemptCancelled
}

func (s *Service) idleSuspensionResumeShortcut(
	ctx context.Context,
	taskID, sessionID string,
	session *models.TaskSession,
	running *models.ExecutorRunning,
) (*executor.TaskExecution, error) {
	if session == nil {
		return nil, ErrIdleSuspensionProvenanceRequired
	}
	if _, parked := models.LoadWorkflowParking(session.Metadata); parked {
		return nil, ErrIdleSuspensionProvenanceRequired
	}
	if running != nil && running.IdleSuspensionState == models.ExecutorIdleSuspensionNone && idleTaskSessionState(session.State) {
		if execution, exists := s.executor.GetExecutionBySession(sessionID); exists && execution != nil {
			return execution, nil
		}
	}
	if running == nil || running.IdleSuspensionState != models.ExecutorIdleSuspensionSuspended ||
		!idleTaskSessionState(session.State) || !running.Resumable || strings.TrimSpace(running.ResumeToken) == "" {
		return nil, ErrIdleSuspensionProvenanceRequired
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil || task.ArchivedAt != nil {
		return nil, ErrIdleSuspensionProvenanceRequired
	}
	// The session's own queued launch does not block the replay that owns it.
	allowed, reason := s.autoResumeEligibility(ctx, task, session)
	if !allowed {
		return nil, s.admitClaimedIdleFocusResume(ctx, taskID, sessionID, reason)
	}
	return nil, nil
}

func (s *Service) captureBranchRecoveryBeforeResume(
	ctx context.Context,
	taskID, sessionID string,
	options executor.ResumeOptions,
) *branchRecoverySnapshot {
	if !options.AllowBranchReplacement {
		return nil
	}
	snapshot, err := s.captureBranchRecoverySnapshot(ctx, taskID, sessionID)
	if err != nil {
		s.logger.Warn("failed to capture branch recovery state before resume",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
		return nil
	}
	return snapshot
}

func (s *Service) waitForResumedSessionReady(ctx context.Context, sessionID string) (*models.TaskSession, error) {
	return s.waitForSessionAndAgentReady(ctx, sessionID, "after resume")
}

func (s *Service) recoverAlreadyRunningResume(
	resumeCtx context.Context,
	taskID string,
	sessionID string,
	options executor.ResumeOptions,
	waitForResume func(context.Context, string) (*models.TaskSession, error),
) (*executor.TaskExecution, *models.TaskSession, error) {
	existing, ok := s.executor.GetExecutionBySession(sessionID)
	nativeID := options.RequiredNativeConversationID
	if !ok || existing == nil || (nativeID != "" && s.currentACPSessionID(sessionID) != nativeID) {
		return nil, nil, executor.ErrExecutionAlreadyRunning
	}
	if nativeID == "" {
		if err := s.bindExistingResumeAttempt(resumeCtx, sessionID); err != nil {
			return nil, nil, err
		}
	}

	readySession, waitErr := waitForResume(resumeCtx, sessionID)
	// A round may join the pinned conversation, but cannot reap a runtime it did not launch.
	if waitErr == nil {
		if nativeID != "" && s.currentACPSessionID(sessionID) != nativeID {
			return nil, nil, executor.ErrExecutionAlreadyRunning
		}
		existing.SessionState = v1.TaskSessionState(readySession.State)
		return existing, readySession, nil
	}
	if nativeID != "" || !errors.Is(waitErr, ErrAgentNotReadyForPrompt) {
		return nil, nil, waitErr
	}

	if err := s.reapPromptUnreadyExecution(resumeCtx, sessionID, waitErr); err != nil {
		return nil, nil, fmt.Errorf("%w: failed to stop prompt-unready execution: %w", ErrAgentNotReadyForPrompt, err)
	}

	session, err := s.repo.GetTaskSession(resumeCtx, sessionID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to reload session after prompt-readiness recovery: %w", err)
	}
	if session.TaskID != taskID {
		return nil, nil, fmt.Errorf("task session does not belong to task")
	}

	dispatchCtx, releaseCeilingDispatch, err := s.commitCeilingEntryDispatch(
		resumeCtx, taskID, ceilingEntryBindingFromContext(resumeCtx),
	)
	if err != nil {
		return nil, nil, err
	}
	execution, err := s.resumeSessionWithDynamicRoute(dispatchCtx, session, true, options)
	releaseCeilingDispatch()
	if err != nil {
		return nil, nil, err
	}
	readySession, err = waitForResume(resumeCtx, sessionID)
	if err != nil {
		return nil, nil, err
	}
	execution.SessionState = v1.TaskSessionState(readySession.State)
	return execution, readySession, nil
}

func (s *Service) waitForSessionAndAgentReady(ctx context.Context, sessionID, waitContext string) (*models.TaskSession, error) {
	if err := s.waitForSessionReady(ctx, sessionID); err != nil {
		return nil, fmt.Errorf("session not ready %s: %w", waitContext, err)
	}
	if err := s.waitForAgentPromptReady(ctx, sessionID); err != nil {
		return nil, fmt.Errorf("agent not ready %s: %w", waitContext, err)
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to reload session %s: %w", waitContext, err)
	}
	return session, nil
}

func (s *Service) waitForSessionPromptable(ctx context.Context, taskID, sessionID string) (*models.TaskSession, error) {
	s.logger.Debug("waiting for session to become promptable",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID))
	session, err := s.waitForSessionAndAgentReady(ctx, sessionID, "for prompt")
	if err != nil {
		return nil, err
	}
	if err := s.checkSessionPromptable(taskID, sessionID, session.State); err != nil {
		return nil, err
	}
	return session, nil
}

// WaitForSessionPromptable waits until a task session and its agent can accept
// a prompt. It also covers launches deferred while session capacity is full.
func (s *Service) WaitForSessionPromptable(ctx context.Context, taskID, sessionID string) error {
	_, err := s.waitForSessionPromptable(ctx, taskID, sessionID)
	return err
}

// StartSessionForWorkflowStep starts an existing session with a workflow step's prompt configuration.
// If the session is not running, it will be resumed first. Then a prompt is sent using the
// step's prompt_prefix, prompt_suffix, and plan_mode settings combined with the task description.
func (s *Service) StartSessionForWorkflowStep(ctx context.Context, taskID, sessionID, workflowStepID string) error {
	ctx = withWorkflowMetaCache(ctx)
	entryBinding := ceilingEntryBindingFromContext(ctx)
	s.logger.Debug("starting session for workflow step",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID),
		zap.String("workflow_step_id", workflowStepID))

	if workflowStepID == "" {
		return fmt.Errorf("workflow_step_id is required")
	}
	if s.workflowStepGetter == nil {
		return fmt.Errorf("workflow step getter not configured")
	}

	step, err := s.workflowStepGetter.GetStep(ctx, workflowStepID)
	if err != nil {
		return fmt.Errorf("failed to get workflow step: %w", err)
	}

	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("failed to get session: %w", err)
	}
	if err := s.validateWorkflowAutoStartAdmission(ctx, session); err != nil {
		return err
	}
	if err := s.validateWorkflowStepPromptSession(ctx, taskID, session, step); err != nil {
		return err
	}

	dbTask, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return fmt.Errorf("failed to get task: %w", err)
	}
	derivedEntryBinding := false
	replayWorkflowStepBinding := entryBinding != nil &&
		ceilingEntryKindFromContext(ctx) == models.CeilingLaunchWorkflowStepEnsure
	if entryBinding == nil {
		if derivedBinding, derived := s.workflowEntryBindingForStep(ctx, taskID, step, sessionID); derived {
			entryBinding = derivedBinding
			ctx = withCeilingEntryBinding(ctx, entryBinding)
			derivedEntryBinding = true
		}
	}

	preConsultRes, refused, err := s.admitOrDeferWorkflowStepEnsureWithBinding(ctx, taskID, sessionID, workflowStepID, entryBinding)
	if err != nil {
		return err
	}
	if refused {
		return errSeam3WorkflowStepEnsureDeferred
	}
	defer preConsultRes.releaseIfNotConsumed()
	s.recordManualOverrideIfAdmitted(ctx, taskID, sessionID, preConsultRes.manualOverride, preConsultRes.population, preConsultRes.populationKnown, preConsultRes.ceiling)
	if replayWorkflowStepBinding {
		if err := s.validateClaimedCeilingBinding(ctx, taskID, entryBinding); err != nil {
			return err
		}
	}

	s.advanceTaskWorkflowStep(ctx, dbTask, workflowStepID, session)
	if derivedEntryBinding || replayWorkflowStepBinding {
		// The pre-consultation binding identifies the requested destination while
		// the task still points at its source step. Once admission succeeds, the
		// step transition allocates the committed entry identity. Carry that new
		// identity into the prompt and dispatch guards; otherwise a legitimate
		// transition would look like a successor replacing the very entry it just
		// committed.
		if latestTask, reloadErr := s.repo.GetTask(ctx, taskID); reloadErr == nil && latestTask != nil {
			if latestBinding, bound := s.workflowEntryBindingForStep(ctx, taskID, step, sessionID); bound {
				entryBinding = latestBinding
				ctx = withCeilingEntryBinding(ctx, entryBinding)
			} else {
				entryBinding = nil
			}
		}
	}

	var effectivePrompt, promptReferenceContext string
	if err := s.withWorkflowAutoStartInputAdmission(ctx, session, step, false, func() error {
		var buildErr error
		effectivePrompt, promptReferenceContext, buildErr = s.buildWorkflowEntryPrompt(
			ctx, dbTask.Description, step, taskID, sessionID, session.QueueIncarnationID, session.IsPassthrough,
		)
		return buildErr
	}); err != nil {
		return fmt.Errorf("failed to build workflow prompt: %w", err)
	}

	if err := s.ensureSessionRunningWithBinding(ctx, sessionID, session, launchOriginAutomatic, entryBinding); err != nil {
		return err
	}
	preConsultRes.consume()

	// Apply conditional session settings after a manual resume and before the
	// step prompt. The helper reloads the session so a resume-created runtime
	// state cannot be overwritten by the stale request snapshot.
	s.applyWorkflowSessionConfigOnEnter(ctx, taskID, session, step)
	stepPlanMode := step.HasOnEnterAction(wfmodels.OnEnterEnablePlanMode)
	// The plan/config transforms can make an otherwise empty workflow prompt
	// actionable. Decide whether to dispatch only after applying those same
	// transforms that PromptTask applies downstream.
	session = s.latestSession(ctx, session)
	promptForEmptinessCheck := s.effectivePromptForSession(sessionID, effectivePrompt, stepPlanMode, session)
	if strings.TrimSpace(promptForEmptinessCheck) == "" {
		s.logger.Info("workflow step has no prompt after entry fallback",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("workflow_step_id", workflowStepID))
		return nil
	}

	// Claimed after the actionability decision above, over content that
	// excludes the handoff text, then appended last. Queue promotion and
	// manual auto-start dispatch once with no replacement launch, so no
	// shared stepHandoffOnce is needed here.
	var handoffText string
	if err := s.withWorkflowAutoStartInputAdmission(ctx, session, step, true, func() error {
		handoffText = s.claimStepHandoffTextForLaunch(ctx, taskID, workflowStepID)
		return nil
	}); err != nil {
		return err
	}
	effectivePrompt = appendStepHandoffToPrompt(effectivePrompt, handoffText)
	composedLaunchPrompt := appendStepHandoffToPrompt(promptForEmptinessCheck, handoffText)

	// effectivePrompt is already fully composed for this step entry (handoff
	// included): if promptTask's own internal ErrExecutionNotFound recovery
	// fires, it must reuse this composed prompt rather than recomposing from
	// the destination step's own template and discarding the handoff.
	var cancellationFence *promptCancellationFence
	var expectedIdentity *messagequeue.QueueSessionIdentity
	if admission := workflowAutoStartAdmissionFromContext(ctx, taskID, sessionID); admission != nil {
		cancellationFence, expectedIdentity = &admission.cancellationFence, &admission.identity
	}
	// When invoked from the single ceiling sweep goroutine, dispatch without
	// waiting for the agent turn so other deferred work is not stalled.
	dispatchOnly := ceilingEntryKindFromContext(ctx) == models.CeilingLaunchWorkflowStepEnsure
	_, err = s.promptTask(ctx, taskID, sessionID, effectivePrompt, "", stepPlanMode, nil, dispatchOnly, launchOriginAutomatic, promptTaskOptions{
		cancellationFence:       cancellationFence,
		expectedSessionIdentity: expectedIdentity,
		promptAlreadyComposed:   true,
		fallbackLaunchPrompt:    composedLaunchPrompt,
		fallbackRetryPrompt:     effectivePrompt,
		promptReferenceContext:  promptReferenceContext,
		ceilingEntryBinding:     entryBinding,
	})
	if err != nil {
		return fmt.Errorf("failed to prompt session: %w", err)
	}

	s.logger.Info("session started for workflow step",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID),
		zap.String("workflow_step_id", workflowStepID),
		zap.String("step_name", step.Name),
		zap.Bool("plan_mode", stepPlanMode))

	return nil
}

// advanceTaskWorkflowStep updates the task's workflow step and clears session review status if the step changed.
func (s *Service) advanceTaskWorkflowStep(ctx context.Context, task *models.Task, workflowStepID string, session *models.TaskSession) {
	if task.WorkflowStepID == workflowStepID {
		return
	}
	previousStepID := task.WorkflowStepID
	task.WorkflowStepID = workflowStepID
	task.UpdatedAt = time.Now().UTC()
	if err := s.repo.UpdateTaskPreservingDeferredLaunch(ctx, task); err != nil {
		s.logger.Warn("failed to update task workflow step",
			zap.String("task_id", task.ID),
			zap.String("workflow_step_id", workflowStepID),
			zap.Error(err))
	} else {
		s.clearLowDiskResumeForTaskStep(ctx, task.ID, previousStepID)
	}
	if session.ReviewStatus != models.ReviewStatusNone {
		if err := s.repo.UpdateSessionReviewStatus(ctx, session.ID, ""); err != nil {
			s.logger.Warn("failed to clear session review status",
				zap.String("session_id", session.ID),
				zap.Error(err))
		}
	}
}

// ensureSessionRunning resumes the session if the agent is not actually running.
// After lazy recovery, a session may be in WAITING_FOR_INPUT with no agent process;
// this function detects that case and triggers a resume.
func (s *Service) ensureSessionRunning(ctx context.Context, sessionID string, session *models.TaskSession, origin launchOrigin) error {
	attempt, err := s.ensureSessionRunningWithAttempt(ctx, sessionID, session, origin)
	if attempt != nil {
		attempt.finish(s.resumeAttemptStore())
	}
	return err
}

// ensureSessionRunningWithAttempt is the prompt-owned lazy resume path. A
// caller that will dispatch immediately keeps the returned attempt alive until
// provider acceptance, which closes the cancellation gap between readiness and
// prompt admission.
func (s *Service) ensureSessionRunningWithAttempt(
	ctx context.Context,
	sessionID string,
	session *models.TaskSession,
	origin launchOrigin,
) (*resumeAttempt, error) {
	return s.ensureSessionRunningWithAttemptAndBinding(
		ctx, sessionID, session, origin, ceilingEntryBindingFromContext(ctx),
	)
}

func (s *Service) ensureSessionRunningWithBinding(
	ctx context.Context,
	sessionID string,
	session *models.TaskSession,
	origin launchOrigin,
	binding *models.CeilingWorkflowEntryBinding,
) error {
	attempt, err := s.ensureSessionRunningWithAttemptAndBinding(ctx, sessionID, session, origin, binding)
	if attempt != nil {
		attempt.finish(s.resumeAttemptStore())
	}
	return err
}

func (s *Service) ensureSessionRunningWithAttemptAndBinding(
	ctx context.Context,
	sessionID string,
	session *models.TaskSession,
	origin launchOrigin,
	binding *models.CeilingWorkflowEntryBinding,
) (*resumeAttempt, error) {
	if binding != nil {
		ctx = withCeilingEntryBinding(ctx, binding)
		if err := s.validateClaimedCeilingBinding(ctx, session.TaskID, binding); err != nil {
			return nil, err
		}
	}
	if admittedCtx, releaseAdmission, admitErr := s.acquireSessionLaunchAdmission(ctx, sessionID); admitErr != nil {
		return nil, admitErr
	} else {
		defer releaseAdmission()
		ctx = admittedCtx
	}
	releaseLifecycleLock := s.acquireSessionLifecycleLock(sessionID)
	defer releaseLifecycleLock()

	if resumer, ok := s.agentManager.(interface {
		EnsureAgentStartedTurnResumed(context.Context, string) error
	}); ok {
		if err := resumer.EnsureAgentStartedTurnResumed(ctx, sessionID); err != nil {
			return nil, err
		}
	}

	isOfficeTask, err := s.lookupOfficeTask(ctx, session.TaskID)
	if err != nil {
		return nil, fmt.Errorf("failed to determine office task status: %w", err)
	}

	if s.sessionAlreadyPromptReady(ctx, sessionID) {
		return nil, nil
	}

	if retryLaunchInContext(ctx) != nil {
		return nil, automation.ErrRetryLaunchUncertain
	}

	// Register before checking readiness so explicit cancellation can interrupt
	// an existing execution that is still booting. A ready execution completes
	// the attempt below and the prompt owner keeps it through provider admission.
	startupAttempt, owner, err := s.beginResumeAttempt(ctx, session.TaskID, sessionID)
	if err != nil {
		return nil, err
	}
	if !owner {
		return s.waitForSharedResumeAttempt(ctx, sessionID, startupAttempt)
	}
	return s.runResumeAttempt(ctx, sessionID, session, isOfficeTask, startupAttempt, origin)
}

func (s *Service) sessionAlreadyPromptReady(ctx context.Context, sessionID string) bool {
	// A prompt against an execution that was already prompt-ready does not
	// need a recovery attempt. Avoid registering one so the normal prompt path
	// keeps its existing cancellation behavior. If another resume is already
	// registered, join it instead of bypassing its ownership boundary.
	if _, active := s.resumeAttemptStore().current(sessionID); active {
		return false
	}
	probeCtx := context.WithoutCancel(ctx)
	existing, ok := s.executor.GetExecutionBySession(sessionID)
	return ok && existing != nil &&
		s.resumeAttemptStore().canPromptWithoutResume(sessionID, existing.AgentExecutionID) &&
		(s.agentManager == nil || s.agentManager.IsAgentReadyForPrompt(probeCtx, sessionID))
}

func (s *Service) waitForSharedResumeAttempt(
	ctx context.Context,
	sessionID string,
	startupAttempt *resumeAttempt,
) (*resumeAttempt, error) {
	waitCtx, cancelWait := context.WithTimeout(context.WithoutCancel(ctx), cancellationOperationTTL)
	waitErr := markSessionRuntimeWaitExpiry(waitCtx, startupAttempt.wait(waitCtx))
	cancelWait()
	if waitErr != nil {
		return nil, waitErr
	}
	if startupAttempt.context().Err() != nil {
		return nil, ErrResumeAttemptCancelled
	}
	if execution, ok := s.executor.GetExecutionBySession(sessionID); ok && execution != nil {
		return nil, nil
	}
	return nil, ErrResumeAttemptCancelled
}

func (s *Service) runResumeAttempt(
	ctx context.Context,
	sessionID string,
	session *models.TaskSession,
	isOfficeTask bool,
	startupAttempt *resumeAttempt,
	origin launchOrigin,
) (*resumeAttempt, error) {
	resumeCtx := cancellableResumeContext(startupAttempt)
	preparedSession, ready, err := s.prepareExistingSessionForResume(
		resumeCtx, sessionID, session, isOfficeTask,
	)
	if err != nil {
		return s.finishResumeAttemptWithError(startupAttempt, err)
	}
	if ready {
		return startupAttempt, nil
	}
	session = preparedSession

	s.logger.Debug("agent not running for session, attempting resume",
		zap.String("session_id", sessionID),
		zap.String("session_state", string(session.State)))
	if err := s.validateContextCeilingEntry(resumeCtx, session.TaskID); err != nil {
		return s.finishResumeAttemptWithError(startupAttempt, err)
	}
	return s.coldResumeSession(resumeCtx, sessionID, session, isOfficeTask, startupAttempt, origin)
}

func (s *Service) finishResumeAttemptWithError(
	startupAttempt *resumeAttempt,
	err error,
) (*resumeAttempt, error) {
	if attemptErr := s.validateResumeAttempt(startupAttempt); attemptErr != nil {
		s.cleanupCancelledResumeAttempt(startupAttempt)
		return startupAttempt, attemptErr
	}
	return startupAttempt, err
}

func (s *Service) prepareExistingSessionForResume(
	ctx context.Context,
	sessionID string,
	session *models.TaskSession,
	isOfficeTask bool,
) (*models.TaskSession, bool, error) {
	// Check if agent is genuinely running (in-memory execution store, not just DB state).
	if exec, ok := s.executor.GetExecutionBySession(sessionID); !ok || exec == nil {
		return session, false, nil
	}
	if err := s.bindExistingResumeAttempt(ctx, sessionID); err != nil {
		return nil, false, err
	}
	s.recoverAgentPromptStreamIfNeeded(ctx, sessionID)
	readinessErr := s.waitForAgentPromptReady(ctx, sessionID)
	if readinessErr == nil {
		return session, true, nil
	}
	if !errors.Is(readinessErr, ErrAgentNotReadyForPrompt) {
		return nil, false, readinessErr
	}
	if isOfficeTask {
		return nil, false, errOfficeTaskResumeRequiresScheduler
	}
	refreshed, reapErr := s.reapAndReloadSession(ctx, sessionID, readinessErr)
	if reapErr != nil {
		return nil, false, reapErr
	}
	return refreshed, false, nil
}

func (s *Service) bindExistingResumeAttempt(ctx context.Context, sessionID string) error {
	attemptID := executor.ResumeAttemptIDFromContext(ctx)
	if attemptID == "" {
		return nil
	}
	binder, ok := s.agentManager.(resumeAttemptBinder)
	if !ok {
		return fmt.Errorf("agent manager cannot bind resume attempt to existing execution")
	}
	if err := binder.BindResumeAttempt(ctx, sessionID, attemptID); err != nil {
		return fmt.Errorf("failed to bind resume attempt to existing execution: %w", err)
	}
	return nil
}

func (s *Service) coldResumeSession(
	ctx context.Context,
	sessionID string,
	session *models.TaskSession,
	isOfficeTask bool,
	startupAttempt *resumeAttempt,
	origin launchOrigin,
) (*resumeAttempt, error) {
	if err := s.validateContextCeilingEntry(ctx, session.TaskID); err != nil {
		return s.finishResumeAttemptWithError(startupAttempt, err)
	}
	seam3Res, refusal := s.admitSeam3(ctx, session.TaskID, sessionID, origin)
	if refusal != nil {
		return startupAttempt, refusal
	}
	defer seam3Res.releaseIfNotConsumed()
	s.recordManualOverrideIfAdmitted(ctx, session.TaskID, sessionID, seam3Res.manualOverride, seam3Res.population, seam3Res.populationKnown, seam3Res.ceiling)

	// Bounded to two attempts: a fresh cold resume, and — if the launched
	// agent never reports prompt-ready — one reap-and-retry, mirroring the
	// already-tracked-execution branch above. Without this, a wedged launch
	// right after a backend restart (the common "kandev restart" cold-resume
	// shape: in-memory execution store empty, executors_running row intact)
	// surfaced a bare "agent not ready after resume: ... context deadline
	// exceeded" with no self-heal, unlike every other resume path in this
	// file.
	//
	// The gate above runs once, before the first attempt: a retry here is
	// recovering an already-admitted launch, not requesting a new one.
	for attemptNumber := 1; ; attemptNumber++ {
		retryable, err := s.attemptColdResume(ctx, sessionID, session, isOfficeTask, startupAttempt)
		if err == nil {
			seam3Res.consume()
			if validationErr := s.validateResumeAttempt(startupAttempt); validationErr != nil {
				s.cleanupCancelledResumeAttempt(startupAttempt)
				return startupAttempt, validationErr
			}
			return startupAttempt, nil
		}
		if attemptNumber >= 2 || !retryable {
			return s.finishResumeAttemptWithError(startupAttempt, err)
		}
		refreshed, reapErr := s.reapAndReloadSession(ctx, sessionID, err)
		if reapErr != nil {
			return s.finishResumeAttemptWithError(startupAttempt, reapErr)
		}
		session = refreshed
	}
}

// reapAndReloadSession stops a prompt-unready execution and reloads the
// session row afterward. Shared by ensureSessionRunning's already-tracked-
// execution branch and its cold-resume retry loop so both recovery paths
// stay in lockstep.
func (s *Service) reapAndReloadSession(ctx context.Context, sessionID string, cause error) (*models.TaskSession, error) {
	recoveryCtx := context.WithoutCancel(ctx)
	if executor.IsCancellableResumeContext(ctx) {
		recoveryCtx = ctx
	}
	if stopErr := s.reapPromptUnreadyExecution(recoveryCtx, sessionID, cause); stopErr != nil {
		return nil, fmt.Errorf("failed to stop prompt-unready execution: %w", stopErr)
	}
	refreshed, refreshErr := s.repo.GetTaskSession(recoveryCtx, sessionID)
	if refreshErr != nil {
		return nil, fmt.Errorf("failed to reload session after prompt-readiness recovery: %w", refreshErr)
	}
	return refreshed, nil
}

// attemptColdResume performs one resume attempt for ensureSessionRunning's
// cold-resume loop (no execution currently tracked in memory). retryable is
// true only when the caller should reap the stuck execution and retry —
// specifically the main-path prompt-readiness timeout below, which is the
// exact "kandev restart" wedged-launch shape this loop exists to self-heal.
// The concurrent-resume-race branch (ErrExecutionAlreadyRunning) never asks
// this loop to reap: the execution belongs to another attempt. Its readiness
// timeout surfaces as a retryable runtime-unavailable error for the caller.
func (s *Service) attemptColdResume(
	ctx context.Context,
	sessionID string,
	session *models.TaskSession,
	isOfficeTask bool,
	resumeAttempt *resumeAttempt,
) (retryable bool, err error) {
	if s.repo != nil {
		task, taskErr := s.repo.GetTask(ctx, session.TaskID)
		if taskErr != nil {
			return false, taskErr
		}
		if _, _, _, launchErr := s.resolveAgentProjectLaunch(
			ctx, task, session, session.AgentProfileID, session.ExecutorID, session.ExecutorProfileID,
		); launchErr != nil {
			return false, launchErr
		}
	}
	// If the session is in CREATED state with an existing workspace (executors_running
	// row exists), the workspace was prepared but the agent was never started. Use
	// LaunchPreparedSession which routes to startAgentOnExistingWorkspace to reuse
	// the workspace rather than ResumeSession which tries a full LaunchAgent and
	// conflicts with the existing execution.
	if session.State == models.TaskSessionStateCreated {
		hasRunning, _ := s.repo.HasExecutorRunningRow(ctx, sessionID)
		if hasRunning {
			if err := s.validateContextCeilingEntry(ctx, session.TaskID); err != nil {
				return false, err
			}
			return false, s.startAgentOnPreparedWorkspace(ctx, sessionID, session, resumeAttempt)
		}
	}
	if isOfficeTask {
		return false, errOfficeTaskResumeRequiresScheduler
	}

	running, lookupErr := s.repo.GetExecutorRunningBySessionID(ctx, sessionID)
	if lookupErr != nil && !errors.Is(lookupErr, models.ErrExecutorRunningNotFound) {
		return false, fmt.Errorf("get executor running row: %w", lookupErr)
	}
	if running == nil {
		return false, fmt.Errorf("%w (state: %s)", errSessionAwaitingRuntimeLaunch, session.State)
	}

	s.noteMissingWorktreesBeforeResume(sessionID, session)

	// Use a detached context for ordinary resumes to prevent WebSocket request
	// timeout from canceling the resume. Cancellable resume attempts retain
	// their owner context so explicit cancellation can interrupt startup.
	// The lifecycle layer publishes events.AgentBootReady (handled by handleAgentBootReady)
	// when the agent's ACP session initializes — that's what unblocks waitForSessionReady,
	// no flag-tracking needed.
	resumeCtx := context.WithoutCancel(ctx)
	if executor.IsCancellableResumeContext(ctx) {
		resumeCtx = ctx
	}
	if err := s.admitCeilingDispatch(resumeCtx, session.TaskID); err != nil {
		return false, err
	}
	dispatchCtx, releaseCeilingDispatch, err := s.commitCeilingEntryDispatch(
		resumeCtx, session.TaskID, ceilingEntryBindingFromContext(resumeCtx),
	)
	if err != nil {
		return false, err
	}
	execution, launchErr := s.resumeSessionWithDynamicRoute(
		dispatchCtx, session, true, executor.ResumeOptions{RequireExecutorActor: true},
	)
	releaseCeilingDispatch()
	if execution != nil && resumeAttempt != nil {
		resumeAttempt.setExecutionID(execution.AgentExecutionID)
	}
	if attemptErr := s.validateResumeAttempt(resumeAttempt); attemptErr != nil {
		s.cleanupCancelledResumeAttempt(resumeAttempt)
		return false, attemptErr
	}
	if launchErr != nil {
		if isRetryableSessionRecoveryGuardError(launchErr) {
			return false, launchErr
		}
		if errors.Is(launchErr, executor.ErrExecutionAlreadyRunning) {
			return false, s.awaitRacedResume(resumeCtx, sessionID)
		}
		return false, s.handleSessionLaunchFailure(
			resumeCtx,
			session.TaskID,
			sessionID,
			fmt.Errorf("failed to resume session: %w", launchErr),
			session,
		)
	}

	// ResumeSession launches the agent asynchronously. Wait for it to finish
	// initializing before returning, so the caller can send a prompt immediately.
	//
	// Use resumeCtx (context.WithoutCancel) here too, not the original ctx: the
	// resume itself is already shielded from the caller's request deadline (see
	// comment above), but a short-lived caller context (WebSocket request,
	// MCP tool-call timeout, etc.) would otherwise still abort these polling
	// waits early with a misleading "context deadline exceeded" even though the
	// resume is progressing fine in the background and would succeed within its
	// own bounded timeouts (waitForSessionReady's AgentLaunchTimeout launch
	// budget, and waitForAgentPromptReady's 30s below).
	if err := s.waitForSessionReady(resumeCtx, sessionID); err != nil {
		return false, fmt.Errorf("session not ready after resume: %w", err)
	}
	readyErr := s.waitForAgentPromptReady(resumeCtx, sessionID)
	if readyErr == nil {
		s.logger.Debug("session resumed and ready for prompt")
		return false, nil
	}
	return errors.Is(readyErr, ErrAgentNotReadyForPrompt), fmt.Errorf("agent not ready after resume: %w", readyErr)
}

// awaitRacedResume waits for an execution that a concurrent resume launched.
// This attempt does not own that execution, so it never reaps it: a
// prompt-readiness timeout is reported as ErrSessionRuntimeUnavailable (the
// caller may retry or queue once the other launch settles), while any other
// readiness failure stays terminal.
func (s *Service) awaitRacedResume(ctx context.Context, sessionID string) error {
	// Startup reconciliation can restore an execution after the initial lookup.
	// Bind its callbacks to the prompt owner before accepting readiness.
	if err := s.bindExistingResumeAttempt(ctx, sessionID); err != nil {
		return err
	}
	s.recoverAgentPromptStreamIfNeeded(ctx, sessionID)
	readyErr := s.waitForAgentPromptReady(ctx, sessionID)
	if readyErr == nil {
		return nil
	}
	if errors.Is(readyErr, ErrAgentNotReadyForPrompt) {
		s.logger.Warn("concurrent resume not prompt-ready yet; reporting retryable",
			zap.String("session_id", sessionID), zap.Error(readyErr))
		return fmt.Errorf("%w: agent not ready after resume race: %w", ErrSessionRuntimeUnavailable, readyErr)
	}
	return fmt.Errorf("agent not ready after resume race: %w", readyErr)
}

func (s *Service) recoverAgentPromptStreamIfNeeded(ctx context.Context, sessionID string) {
	if s.agentManager == nil || s.agentManager.IsAgentReadyForPrompt(ctx, sessionID) {
		return
	}
	recoverer, ok := s.agentManager.(agentPromptStreamRecoverer)
	if !ok {
		return
	}
	if err := recoverer.RecoverAgentPromptStream(ctx, sessionID); err != nil {
		s.logger.Warn("agent prompt stream recovery did not make session ready",
			zap.String("session_id", sessionID),
			zap.Error(err))
	}
}

func (s *Service) reapPromptUnreadyExecution(ctx context.Context, sessionID string, cause error) error {
	if s.agentManager == nil {
		return fmt.Errorf("agent manager is not configured")
	}
	executionID, err := s.agentManager.GetExecutionIDForSession(ctx, sessionID)
	if err != nil || executionID == "" {
		if running, runErr := s.repo.GetExecutorRunningBySessionID(ctx, sessionID); runErr == nil && running != nil {
			executionID = running.AgentExecutionID
		}
	}
	if executionID == "" {
		if err != nil {
			return fmt.Errorf("execution id for session %s: %w", sessionID, err)
		}
		return fmt.Errorf("execution id for session %s not found", sessionID)
	}
	claim, claimed := s.claimForcedExecutionCleanupWithToken(sessionID, executionID)
	if claimed {
		if err := s.stopPromptUnreadyExecution(ctx, sessionID, executionID, cause); err != nil {
			s.executionTeardownClaims.CompareAndDelete(terminalExecutionKey(sessionID, executionID), claim)
			return err
		}
		s.completeExecutionTeardownClaim(sessionID, executionID, claim)
	} else if claim, ok := s.executionTeardownClaimFor(sessionID, executionID); !ok || !claim.cleanupCompleted {
		// Another lifecycle path owns this execution's teardown and has not
		// finished it. A completed exact claim means it is already stopped.
		return fmt.Errorf(
			"execution %s teardown is already owned for session %s",
			executionID,
			sessionID,
		)
	}
	// Both production callers hold sessionID's lifecycle lock
	// (ensureSessionRunningWithAttemptAndBinding and the resume pipeline). The
	// stopped event the teardown publishes therefore cannot settle inside the
	// handler; this owner settles in place before the caller relaunches.
	s.settleBackgroundWorkLocked(ctx, sessionID, executionID)
	refreshed, err := s.repo.GetTaskSession(ctx, sessionID)
	taskID := ""
	if refreshed != nil {
		taskID = refreshed.TaskID
	}
	s.retireExecutionActivityAndPublish(
		context.WithoutCancel(ctx),
		taskID,
		sessionID,
		executionID,
	)
	if err != nil {
		return fmt.Errorf("reload session after prompt-readiness teardown: %w", err)
	}
	if refreshed == nil {
		return fmt.Errorf("reload session after prompt-readiness teardown: session %s not found", sessionID)
	}
	if isTerminalSessionState(refreshed.State) {
		return &executor.SessionStateSupersededError{
			SessionID: refreshed.ID,
			State:     refreshed.State,
		}
	}
	return nil
}

func (s *Service) stopPromptUnreadyExecution(ctx context.Context, sessionID, executionID string, cause error) error {
	s.logger.Warn("stopping prompt-unready agent execution before resume",
		zap.String("session_id", sessionID),
		zap.String("agent_execution_id", executionID),
		zap.Error(cause))
	cleanupCtx, cancelCleanup := context.WithTimeout(context.WithoutCancel(ctx), cancellationOperationTTL)
	defer cancelCleanup()
	if s.lspLeases != nil {
		s.lspLeases.StopLSPLeasesForExecution(executionID)
	}
	if err := s.executor.StopExecution(cleanupCtx, executionID, promptReadinessRecoveryStopReason, true); err != nil {
		return err
	}
	s.markExecutionFailed(sessionID, executionID)
	return nil
}

func (s *Service) waitForAgentPromptReady(ctx context.Context, sessionID string) (waitErr error) {
	if s.agentManager == nil {
		return nil
	}

	readyCtx, cancel := context.WithTimeout(ctx, agentPromptReadyTimeout)
	defer cancel()
	defer func() { waitErr = markSessionRuntimeWaitExpiry(readyCtx, waitErr) }()

	ticker := time.NewTicker(agentPromptReadyInterval)
	defer ticker.Stop()

	for {
		if s.agentManager.IsAgentReadyForPrompt(readyCtx, sessionID) {
			return nil
		}

		select {
		case <-readyCtx.Done():
			if err := ctx.Err(); err != nil {
				return err
			}
			return fmt.Errorf("%w: %w", ErrAgentNotReadyForPrompt, readyCtx.Err())
		case <-ticker.C:
		}
	}
}

// startAgentOnPreparedWorkspace starts the agent subprocess on a session whose workspace
// was prepared (agentctl running) but whose agent process was never started. This avoids
// the "session already has an agent running" error from ResumeSession which tries a full
// LaunchAgent and conflicts with the existing execution in the lifecycle manager's store.
func (s *Service) startAgentOnPreparedWorkspace(
	ctx context.Context,
	sessionID string,
	session *models.TaskSession,
	resumeAttempt *resumeAttempt,
) error {
	s.logger.Debug("session has prepared workspace but no agent, starting agent on existing workspace",
		zap.String("session_id", sessionID))

	// Boot ready is published as events.AgentBootReady by the lifecycle layer
	// and routed to handleAgentBootReady, which flips the session to
	// WAITING_FOR_INPUT — that's what waitForSessionReady polls for. No flag
	// tracking required here.
	launchCtx := context.WithoutCancel(ctx)
	if executor.IsCancellableResumeContext(ctx) {
		launchCtx = ctx
	}
	isOfficeTask, err := s.lookupOfficeTask(launchCtx, session.TaskID)
	if err != nil {
		return fmt.Errorf("failed to determine office task status: %w", err)
	}
	if isOfficeTask {
		return errOfficePreparedResumeRequiresScheduler
	}
	task, err := s.scheduler.GetTask(launchCtx, session.TaskID)
	if err != nil {
		return fmt.Errorf("failed to get task for prepared session: %w", err)
	}
	if err := s.validateContextCeilingEntry(launchCtx, session.TaskID); err != nil {
		return err
	}
	if _, err := s.ClaimTaskTitleSession(launchCtx, session.TaskID, sessionID); err != nil {
		return fmt.Errorf("failed to claim first-turn task title: %w", err)
	}
	if err := s.validateContextCeilingEntry(launchCtx, session.TaskID); err != nil {
		return err
	}
	if err := s.pinPreparedSessionProfile(launchCtx, session); err != nil {
		return err
	}
	var execution *executor.TaskExecution
	if execution, err = s.launchPreparedSessionWithDynamicFallback(launchCtx, task, sessionID, executor.LaunchOptions{
		AgentProfileID: session.AgentProfileID,
		ExecutorID:     session.ExecutorID,
		StartAgent:     true,
	}); err != nil {
		if execution != nil && resumeAttempt != nil {
			resumeAttempt.setExecutionID(execution.AgentExecutionID)
		}
		if attemptErr := s.validateResumeAttempt(resumeAttempt); attemptErr != nil {
			s.cleanupCancelledResumeAttempt(resumeAttempt)
			return attemptErr
		}
		launchErr := fmt.Errorf("failed to start agent on prepared workspace: %w", err)
		return s.handleSessionLaunchFailure(launchCtx, session.TaskID, sessionID, launchErr)
	}
	if execution != nil && resumeAttempt != nil {
		resumeAttempt.setExecutionID(execution.AgentExecutionID)
	}
	if attemptErr := s.validateResumeAttempt(resumeAttempt); attemptErr != nil {
		s.cleanupCancelledResumeAttempt(resumeAttempt)
		return attemptErr
	}

	// Same reasoning as ensureSessionRunning's resume path: use launchCtx
	// (already WithoutCancel'd for the launch call above) so a short-lived
	// caller context doesn't abort these polling waits early.
	if err := s.waitForSessionReady(launchCtx, sessionID); err != nil {
		return fmt.Errorf("session not ready after starting agent: %w", err)
	}
	if err := s.waitForAgentPromptReady(launchCtx, sessionID); err != nil {
		return fmt.Errorf("agent not ready after starting agent: %w", err)
	}
	s.logger.Debug("agent started on prepared workspace and ready for prompt")
	return nil
}

// waitForSessionReady polls the session state until the agent is ready for prompts.
func (s *Service) waitForSessionReady(ctx context.Context, sessionID string) (waitErr error) {
	maxWait := constants.AgentLaunchTimeout
	// Derive a bounded context so the overall wait AND each GetTaskSession query
	// inside the loop honor maxWait. Callers pass context.WithoutCancel(ctx) so
	// the wait survives the caller's request timeout during resume/launch — but
	// that context carries no deadline of its own, so without this a single
	// blocking query could hang well past maxWait (the loop only checks the
	// wall clock between iterations). Mirrors waitForAgentPromptReady.
	readyCtx, cancel := context.WithTimeout(ctx, maxWait)
	defer cancel()
	defer func() { waitErr = markSessionRuntimeWaitExpiry(readyCtx, waitErr) }()
	// Ticker rather than time.After(pollInterval) in the loop: time.After
	// allocates a fresh timer each iteration that lives until it fires, so a
	// long wait would pile up ~maxWait/pollInterval live timers. Mirrors
	// waitForAgentPromptReady.
	ticker := time.NewTicker(sessionReadyPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-readyCtx.Done():
			return fmt.Errorf("timeout waiting for agent to become ready: %w", readyCtx.Err())
		case <-ticker.C:
		}
		sess, err := s.repo.GetTaskSession(readyCtx, sessionID)
		if err != nil {
			return fmt.Errorf("failed to check session state: %w", err)
		}
		if ready, err := s.sessionReadyState(readyCtx, sess); ready || err != nil {
			return err
		}
	}
}

func (s *Service) sessionReadyState(ctx context.Context, sess *models.TaskSession) (bool, error) {
	switch sess.State {
	case models.TaskSessionStateWaitingForInput:
		return true, nil
	case models.TaskSessionStateStarting:
		return s.reconcilePassthroughResumeReady(ctx, sess.ID)
	case models.TaskSessionStateFailed:
		errMsg := sess.ErrorMessage
		if errMsg == "" {
			errMsg = "session failed during startup"
		}
		return false, fmt.Errorf("session failed: %s", errMsg)
	case models.TaskSessionStateCancelled, models.TaskSessionStateCompleted:
		return false, fmt.Errorf("session in unexpected state: %s", sess.State)
	}
	return false, nil
}

// sessionNotFoundStatus is the status-response error used for both a missing
// session and one the caller does not own, so the response cannot be used to
// tell the two apart.
const sessionNotFoundStatus = "session not found"

func (s *Service) ensureTaskNotArchived(ctx context.Context, taskID string) error {
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return fmt.Errorf("failed to load task: %w", err)
	}
	if task == nil {
		return fmt.Errorf("failed to load task: task %s is nil", taskID)
	}
	if task.ArchivedAt != nil {
		return executor.ErrTaskArchived
	}
	return nil
}

func (s *Service) hasActiveResumeAttempt(sessionID string) bool {
	attempt, active := s.resumeAttemptStore().current(sessionID)
	return active && attempt != nil && attempt.context().Err() == nil
}

// GetTaskSessionStatus returns the status of a task session including whether it's resumable
func (s *Service) GetTaskSessionStatus(ctx context.Context, taskID, sessionID string) (dto.TaskSessionStatusResponse, error) {
	s.logger.Debug("checking task session status",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID))

	resp := dto.TaskSessionStatusResponse{
		SessionID: sessionID,
		TaskID:    taskID,
	}

	// Per-user scoping: a foreign session is indistinguishable from a missing
	// one, so reuse the same response shape rather than a distinct error.
	if err := s.authorizeSession(ctx, sessionID); err != nil {
		resp.Error = sessionNotFoundStatus
		return resp, nil
	}

	// 1. Load session from database
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		resp.Error = sessionNotFoundStatus
		return resp, nil
	}

	if session.TaskID != taskID {
		resp.Error = "session does not belong to task"
		return resp, nil
	}

	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return resp, fmt.Errorf("failed to load task: %w", err)
	}
	if task == nil {
		return resp, fmt.Errorf("failed to load task: task %s is nil", taskID)
	}

	resp.State = string(session.State)
	resp.UpdatedAt = session.UpdatedAt.UTC().Format(time.RFC3339Nano)
	resp.AgentProfileID = session.AgentProfileID
	resp.ShutdownPending = s.sessionAdmissions.isShutdownPending(sessionID)
	resp.AutoResumeAllowed, resp.AutoResumeBlockedReason = s.autoResumeEligibility(ctx, task, session)
	resp.StartupRecoveryActive = s.startupRecoveryStatus(ctx, session)
	if task.ArchivedAt != nil {
		resp.AutoResumeAllowed = false
		resp.AutoResumeBlockedReason = resumeReasonTaskArchived
		resp.ResumeReason = resumeReasonTaskArchived
		return resp, nil
	}
	running, runErr := s.repo.GetExecutorRunningBySessionID(ctx, sessionID)
	session, err = s.reconcileAcceptedLaunchAfterRestart(ctx, taskID, session, running, runErr)
	if err != nil {
		return resp, err
	}
	resp.State = string(session.State)
	if !session.UpdatedAt.IsZero() {
		resp.UpdatedAt = session.UpdatedAt.UTC().Format(time.RFC3339Nano)
	}
	resp.ShutdownConfirmed = s.sessionShutdownConfirmed(ctx, sessionID, running, runErr)
	s.populateExecutorStatusInfo(ctx, session, running, &resp)
	resumeToken := ""
	if runErr == nil && running != nil {
		resumeToken = running.ResumeToken
		resp.ACPSessionID = running.ResumeToken
		resp.Runtime = running.Runtime
		if running.Resumable {
			resp.IsResumable = true
		}
		s.applyRemoteRuntimeStatus(ctx, sessionID, &resp)
	}

	acceptedLaunchPending, _ := session.Metadata[models.SessionMetaKeyAcceptedLaunchPending].(bool)
	launchInProgress := s.hasActiveResumeAttempt(sessionID) || s.IsAcceptedLaunchPending(sessionID) ||
		(acceptedLaunchPending && (session.State == models.TaskSessionStateCreated ||
			session.State == models.TaskSessionStateStarting))
	if !launchInProgress && shouldHealStuckStartingSession(session, running) {
		s.logger.Info("healing stale STARTING session state from ready runtime status",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("agent_execution_id", running.AgentExecutionID))
		s.setSessionWaitingForInput(ctx, taskID, sessionID)
		refreshedSession, refreshErr := s.repo.GetTaskSession(ctx, sessionID)
		if refreshErr == nil && refreshedSession != nil {
			session = refreshedSession
			resp.State = string(session.State)
			if !session.UpdatedAt.IsZero() {
				resp.UpdatedAt = session.UpdatedAt.UTC().Format(time.RFC3339Nano)
			}
		}
	}

	// Extract worktree info
	populateWorktreeInfo(session, &resp)
	s.populateEnvironmentWorkspaceInfo(ctx, session, &resp)

	// Inspecting a sleeping Sprite through its private proxy can wake it.
	skipAgentProbe := running != nil && running.Runtime == "sprites" &&
		(resp.RemoteState != spriteProviderRunning || resp.RemoteStatusErr != "")
	if !skipAgentProbe && s.reportLiveTaskSession(sessionID, &resp) {
		return resp, nil
	}
	if launchInProgress {
		resp.IsIdleSuspended = false
		resp.NeedsResume = false
		resp.ResumeReason = resumeReasonLaunchInProgress
		return resp, nil
	}
	if session.State == models.TaskSessionStateStarting && running != nil &&
		running.Status == models.ExecutorRunningStatusPrepared &&
		time.Since(session.UpdatedAt) < executor.AgentStartupGracePeriod {
		// A prepared runtime is normally workspace-only. STARTING records that
		// agent launch has claimed it, so passive recovery must wait for startup.
		resp.NeedsResume = false
		return resp, nil
	}
	if running != nil && running.IdleSuspensionState == models.ExecutorIdleSuspensionSuspended &&
		idleTaskSessionState(session.State) {
		resp.IsIdleSuspended = true
		resp.IsResumable = running.Resumable && strings.TrimSpace(running.ResumeToken) != ""
		resp.NeedsResume = resp.IsResumable
		resp.ResumeReason = "idle_suspension"
		return resp, nil
	}

	if skipAgentProbe && eligibleFocusedSession(session, taskID) &&
		(session.State == models.TaskSessionStateWaitingForInput || session.State == models.TaskSessionStateIdle) {
		resp.NeedsResume = eligibleSpriteFocus(session, running)
		return resp, nil
	}

	// 3. Session can be resumed if it has a resume token
	if resumeToken != "" {
		// Auto-resume FAILED sessions when the runtime is resumable: PR #670 made
		// terminal-state resume safe (cleanup + retry), so recover transparently
		// before surfacing the error. Frontend falls back to restore_workspace if
		// the resume itself fails.
		if session.State == models.TaskSessionStateFailed && running != nil && running.Resumable {
			out := s.validateResumeEligibility(session, resp)
			if out.NeedsResume {
				out.ResumeReason = resumeReasonFailedSessionResumable
			}
			return out, nil
		}
		// A session cancelled by archiving is a system side effect (Service.
		// ArchiveTask / HandoffService cascade), not an explicit user stop —
		// it must recover like a FAILED session once the task is unarchived
		// instead of falling into the terminal-session block below. See
		// models.IsArchiveCancelReason.
		if isArchiveCancelledSession(session) {
			if running != nil && running.Resumable {
				out := s.validateResumeEligibility(session, resp)
				if out.NeedsResume {
					out.ResumeReason = resumeReasonArchiveCancelledResumable
				}
				return out, nil
			}
			// The persisted token's runtime reports Resumable=false — it isn't
			// safe to resume with. Route through the same fresh-start result
			// used when there's no token/running row at all instead of
			// validateResumeEligibility, which never sets IsResumable and
			// would return NeedsResume=true with IsResumable=false, a
			// combination the frontend's auto-resume gate
			// (needs_resume && is_resumable) can never satisfy.
			return evaluateFreshStartResume(session, running, runErr, resp), nil
		}
		// The active-session reconciliation sweep used the exact orphan reason
		// when it cancelled execution-less sessions. Treat those legacy rows like
		// archive cancellations so opening the task restores the same conversation
		// without replaying its prior task prompt. Other CANCELLED rows remain
		// explicit user/coordinator stops and stay on workspace restore.
		if isOrphanCancelledSession(session) {
			if running != nil && running.Resumable {
				out := s.validateResumeEligibility(session, resp)
				if out.NeedsResume {
					out.ResumeReason = resumeReasonOrphanCancelledResumable
				}
				return out, nil
			}
			return evaluateFreshStartResume(session, running, runErr, resp), nil
		}
		// Don't auto-resume other terminal sessions (CANCELLED stays stopped, COMPLETED is done).
		if !isActiveSessionState(session.State) {
			resp.IsAgentRunning = false
			resp.IsResumable = false
			resp.NeedsResume = false
			resp.NeedsWorkspaceRestore = canRestoreWorkspace(&resp)
			return resp, nil
		}
		return s.validateResumeEligibility(session, resp), nil
	}

	// 4. No resume token — check if session can be started fresh.
	return evaluateFreshStartResume(session, running, runErr, resp), nil
}

const (
	autoResumeBlockedLaunchQueued         = "launch_queued"
	autoResumeBlockedOwnershipUnavailable = "ownership_unavailable"
	autoResumeBlockedDynamicRoute         = "dynamic_route_pending"
	// autoResumeBlockedCoordinatorMessageOnly blocks passive/startup/reconnect
	// resume of a coordinator conversation task
	// (docs/specs/coordinator/system-design/copilot.md#attended-only): the
	// session may only be resumed by a manager's message.add turn start.
	autoResumeBlockedCoordinatorMessageOnly = "coordinator_message_only"
)

func (s *Service) sessionOpenRecoveryBlockReason(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
) string {
	if s == nil || s.repo == nil || session == nil {
		return autoResumeBlockedOwnershipUnavailable
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil {
		return autoResumeBlockedOwnershipUnavailable
	}
	allowed, reason := s.autoResumeEligibility(ctx, task, session)
	if allowed {
		return ""
	}
	return reason
}

// autoResumeEligibility is intentionally conservative about deferred launches.
// Passive inspection may resume a session unless a valid durable launch belongs
// to that exact session. A malformed deferred record blocks recovery instead of
// falling back to a fresh launch.
//
//nolint:cyclop // Passive recovery checks each ownership source independently.
func (s *Service) autoResumeEligibility(
	ctx context.Context, task *models.Task, session *models.TaskSession,
) (bool, string) {
	if session == nil || task == nil {
		return false, autoResumeBlockedOwnershipUnavailable
	}
	if s.stoppedSandboxRequiresActivation(ctx, session) {
		return false, autoResumeBlockedStoppedSandbox
	}
	if task.Origin == models.TaskOriginCoordinator {
		return false, autoResumeBlockedCoordinatorMessageOnly
	}
	if session.RouteState != "" && session.RouteState != dynamicRouteStatusActive {
		return false, autoResumeBlockedDynamicRoute
	}
	raw, present := task.Metadata[models.MetaKeyDeferredLaunch]
	if !present || raw == nil {
		return true, ""
	}
	record, ok := raw.(map[string]interface{})
	if !ok {
		return false, autoResumeBlockedOwnershipUnavailable
	}
	if len(record) == 0 {
		return true, ""
	}
	deferral, err := models.ReadCeilingDeferral(record)
	if err != nil {
		return false, autoResumeBlockedOwnershipUnavailable
	}
	if deferral.Kind == models.CeilingLaunchStart {
		// Seam 1 can defer before a destination session exists. Once a route is
		// committed, the route destination is the only session that may own this
		// record. Do not let passive recovery wake an existing predecessor while
		// the sessionless workflow start is waiting, and fail closed when the
		// route/binding cannot identify that destination.
		destinationID := models.CeilingDeferralSessionID(task, deferral)
		if destinationID == "" || !models.CeilingDeferralTargetsSession(task, deferral, destinationID) {
			return false, autoResumeBlockedOwnershipUnavailable
		}
		if destinationID == session.ID {
			return false, autoResumeBlockedLaunchQueued
		}
		return true, ""
	}
	destinationID := models.CeilingDeferralSessionID(task, deferral)
	if destinationID == "" || !models.CeilingDeferralTargetsSession(task, deferral, destinationID) {
		return false, autoResumeBlockedOwnershipUnavailable
	}
	if destinationID == session.ID {
		return false, autoResumeBlockedLaunchQueued
	}
	// A valid deferral owned by another session does not block passive recovery
	// of this session. The queue projection is task-scoped and names its exact
	// destination separately.
	return true, ""
}

// evaluateFreshStartResume checks whether a session without a resume token can be
// started fresh. Sessions in error-recovery state (non-empty ErrorMessage) are marked
// resumable but not auto-resumed, so the user sees the error and can choose via action buttons.
func evaluateFreshStartResume(session *models.TaskSession, running *models.ExecutorRunning, runErr error, resp dto.TaskSessionStatusResponse) dto.TaskSessionStatusResponse {
	if runErr == nil && running != nil && isActiveSessionState(session.State) {
		if isErrorRecoveryState(session) {
			resp.IsAgentRunning = false
			resp.IsResumable = true
			resp.NeedsResume = false
			resp.ResumeReason = resumeReasonErrorRecovery
			return resp
		}
		resp.IsAgentRunning = false
		resp.IsResumable = true
		resp.NeedsResume = true
		resp.ResumeReason = "agent_not_running_fresh_start"
		return resp
	}
	if running == nil &&
		(session.State == models.TaskSessionStateWaitingForInput || session.State == models.TaskSessionStateStarting || session.State == models.TaskSessionStateRunning) &&
		(runErr == nil || errors.Is(runErr, models.ErrExecutorRunningNotFound)) &&
		models.HasInterruptedRecoveryPending(session.Metadata) {
		resp.IsAgentRunning = false
		resp.IsResumable = true
		resp.NeedsResume = true
		resp.ResumeReason = resumeReasonInterruptedSessionResumable
		return resp
	}
	// The archive cleanup (Service.ArchiveTask / HandoffService cascade) tears
	// down the ExecutorRunning row entirely, so an archive-cancelled session
	// reaches this function with running == nil — exactly the shape an
	// unarchive-then-open observes. Treat it as fresh-start resumable rather
	// than falling through to read-only workspace restore.
	if isArchiveCancelledSession(session) {
		resp.IsAgentRunning = false
		resp.IsResumable = true
		resp.NeedsResume = true
		resp.ResumeReason = resumeReasonArchiveCancelledResumable
		return resp
	}
	if isOrphanCancelledSession(session) {
		resp.IsAgentRunning = false
		resp.IsResumable = true
		resp.NeedsResume = true
		resp.ResumeReason = resumeReasonOrphanCancelledResumable
		return resp
	}
	resp.IsAgentRunning = false
	resp.IsResumable = false
	resp.NeedsResume = false
	resp.NeedsWorkspaceRestore = canRestoreWorkspace(&resp)
	return resp
}

func (s *Service) populateExecutorStatusInfo(ctx context.Context, session *models.TaskSession, running *models.ExecutorRunning, resp *dto.TaskSessionStatusResponse) {
	if session == nil || resp == nil {
		return
	}
	resp.ExecutorID = session.ExecutorID
	if session.ExecutorID == "" {
		return
	}
	execModel, err := s.repo.GetExecutor(ctx, session.ExecutorID)
	if err != nil || execModel == nil {
		return
	}
	resp.ExecutorType = string(execModel.Type)
	resp.ExecutorName = execModel.Name
	resp.IsRemoteExecutor = models.IsRemoteExecutorType(execModel.Type)
	resp.Capabilities.EmbeddedVscode = capabilities.SupportsEmbeddedVscodeForSession(execModel.Type, runtime.GOOS, running)
}

func (s *Service) applyRemoteRuntimeStatus(ctx context.Context, sessionID string, resp *dto.TaskSessionStatusResponse) {
	if s.agentManager == nil || resp == nil || !resp.IsRemoteExecutor {
		return
	}
	status, err := s.agentManager.GetRemoteRuntimeStatusBySession(ctx, sessionID)
	if err != nil || status == nil {
		return
	}
	if status.RuntimeName != "" {
		resp.Runtime = status.RuntimeName
	}
	resp.RemoteState = status.State
	resp.RemoteName = status.RemoteName
	resp.RemoteStatusErr = publicRemoteStatusError(status.ErrorMessage)
	if status.CreatedAt != nil && !status.CreatedAt.IsZero() {
		resp.RemoteCreatedAt = status.CreatedAt.UTC().Format(time.RFC3339)
	}
	if !status.LastCheckedAt.IsZero() {
		resp.RemoteCheckedAt = status.LastCheckedAt.UTC().Format(time.RFC3339)
	}
}

const remoteStatusUnavailable = "remote executor status is unavailable"

func publicRemoteStatusError(errorMessage string) string {
	if errorMessage == "" {
		return ""
	}
	return remoteStatusUnavailable
}

// populateWorktreeInfo copies worktree path and branch into the response if present.
func (s *Service) reportLiveTaskSession(sessionID string, resp *dto.TaskSessionStatusResponse) bool {
	exec, ok := s.executor.GetExecutionBySession(sessionID)
	if !ok || exec == nil {
		return false
	}
	resp.IsAgentRunning = true
	resp.IsIdleSuspended = false
	resp.NeedsResume = false
	return true
}

func canRestoreWorkspace(resp *dto.TaskSessionStatusResponse) bool {
	return resp != nil && resp.WorktreePath != nil && *resp.WorktreePath != ""
}

func populateWorktreeInfo(session *models.TaskSession, resp *dto.TaskSessionStatusResponse) {
	if len(session.Worktrees) == 0 {
		return
	}
	wt := session.Worktrees[0]
	if wt.WorktreePath != "" {
		resp.WorktreePath = &wt.WorktreePath
	}
	if wt.WorktreeBranch != "" {
		resp.WorktreeBranch = &wt.WorktreeBranch
	}
}

func (s *Service) populateEnvironmentWorkspaceInfo(ctx context.Context, session *models.TaskSession, resp *dto.TaskSessionStatusResponse) {
	if hasWorktreeStatus(resp) {
		return
	}
	env, err := s.repo.GetTaskEnvironmentByTaskID(ctx, session.TaskID)
	if err != nil || env == nil {
		return
	}
	if session.TaskEnvironmentID != "" && env.ID != session.TaskEnvironmentID {
		return
	}
	// WorkspacePath is the canonical task-root identity. A repository-less
	// environment is still restorable, so do not require a repo row here.
	if resp.WorktreePath == nil && env.WorkspacePath != "" {
		resp.WorktreePath = &env.WorkspacePath
	}
	if len(env.Repos) == 0 {
		return
	}
	if resp.WorktreePath == nil && env.Repos[0].WorktreePath != "" {
		resp.WorktreePath = &env.Repos[0].WorktreePath
	}
	if resp.WorktreeBranch == nil && env.Repos[0].WorktreeBranch != "" {
		resp.WorktreeBranch = &env.Repos[0].WorktreeBranch
	}
}

func hasWorktreeStatus(resp *dto.TaskSessionStatusResponse) bool {
	return resp != nil &&
		resp.WorktreePath != nil && *resp.WorktreePath != "" &&
		resp.WorktreeBranch != nil && *resp.WorktreeBranch != ""
}

// isActiveSessionState returns true for session states where lazy resume makes sense.
func isActiveSessionState(state models.TaskSessionState) bool {
	switch state {
	case models.TaskSessionStateWaitingForInput,
		models.TaskSessionStateStarting,
		models.TaskSessionStateRunning:
		return true
	}
	return false
}

// isErrorRecoveryState returns true when a session is in WAITING_FOR_INPUT with
// a non-empty ErrorMessage, indicating it was set by handleRecoverableFailure.
func isErrorRecoveryState(session *models.TaskSession) bool {
	return session != nil &&
		session.State == models.TaskSessionStateWaitingForInput &&
		session.ErrorMessage != ""
}

// isArchiveCancelledSession reports whether session was cancelled by an
// archive (Service.ArchiveTask's single-task path or HandoffService's
// cascade archive) rather than an explicit user/coordinator stop. Such
// sessions must resume like a FAILED session once the owning task is
// unarchived — see models.IsArchiveCancelReason and its two constants.
func isArchiveCancelledSession(session *models.TaskSession) bool {
	return session != nil &&
		session.State == models.TaskSessionStateCancelled &&
		models.IsArchiveCancelReason(session.ErrorMessage)
}

// isOrphanCancelledSession reports the exact legacy cancellation marker used
// by session reconciliation. Matching the reason exactly keeps explicit user
// stops and unrelated terminal states out of automatic recovery.
func isOrphanCancelledSession(session *models.TaskSession) bool {
	return session != nil &&
		session.State == models.TaskSessionStateCancelled &&
		models.IsOrphanCancelReason(session.ErrorMessage)
}

func shouldHealStuckStartingSession(session *models.TaskSession, running *models.ExecutorRunning) bool {
	if session == nil || running == nil {
		return false
	}
	if session.State != models.TaskSessionStateStarting {
		return false
	}
	if running.Status != "ready" {
		return false
	}
	// Pre-refactor this also checked session.AgentExecutionID vs running.AgentExecutionID
	// to skip healing on a divergent row. With the executors_running table now the
	// single source of truth, that comparison is structurally always equal — drop it.
	return true
}

// validateResumeEligibility performs final checks before marking a session as resumable.
func (s *Service) validateResumeEligibility(session *models.TaskSession, resp dto.TaskSessionStatusResponse) dto.TaskSessionStatusResponse {
	if session.AgentProfileID == "" {
		resp.Error = "session missing agent profile"
		resp.IsResumable = false
		return resp
	}

	// A missing worktree directory does not make the session unresumable.
	// Archive cleanup deletes the directory and keeps the branch, so reporting
	// IsResumable=false here would hide the resume affordance for every
	// unarchived task — see noteMissingWorktreesBeforeResume. The resume
	// itself recreates the directory through the worktree manager.

	// Don't auto-resume sessions in error-recovery state.
	if isErrorRecoveryState(session) {
		resp.IsAgentRunning = false
		resp.IsResumable = true
		resp.NeedsResume = false
		resp.ResumeReason = resumeReasonErrorRecovery
		return resp
	}

	resp.IsAgentRunning = false
	resp.NeedsResume = true
	resp.ResumeReason = "agent_not_running"
	return resp
}

// StopTask stops agent execution for a task (stops all active sessions for the task)
func (s *Service) StopTask(ctx context.Context, taskID string, reason string, force bool) error {
	s.logger.Info("stopping task execution",
		zap.String("task_id", taskID),
		zap.String("reason", reason),
		zap.Bool("force", force))

	// Stop all agents for this task
	if s.lspLeases != nil {
		s.lspLeases.StopLSPLeasesForTask(taskID)
	}
	var stoppedSessions []*models.TaskSession
	if s.repo != nil {
		stoppedSessions, _ = s.repo.ListActiveTaskSessionsByTaskID(ctx, taskID)
	}
	if err := s.executor.StopByTaskID(ctx, taskID, reason, force); err != nil {
		if !errors.Is(err, executor.ErrOrphanRecoveryIncomplete) {
			return err
		}
		// Every session that could be reached did stop; only a registry-only
		// orphan's row failed to load. Log it and still transition to REVIEW
		// rather than surfacing a false "failed to stop task" to the user.
		s.logger.Warn("task stop reached REVIEW with an orphan recovery load failure",
			zap.String("task_id", taskID),
			zap.Error(err))
	}
	for _, session := range stoppedSessions {
		if session != nil {
			s.clearLowDiskResumeAfterUserAction(ctx, session.ID)
			s.clearDynamicUnclassifiedStreakForStop(ctx, session.ID)
		}
	}
	// Move task to REVIEW state for user review
	if err := s.taskRepo.UpdateTaskState(ctx, taskID, v1.TaskStateReview); err != nil {
		s.logger.Error("failed to update task state to REVIEW after stop",
			zap.String("task_id", taskID),
			zap.Error(err))
		// Don't return error - the stop was successful
	} else {
		s.logger.Info("task moved to REVIEW state after stop",
			zap.String("task_id", taskID))
	}

	return nil
}

// StopManagedInputExecution stops only the execution generation named by a
// durable managed-input receipt. It never resolves a replacement execution as
// the stop target.
func (s *Service) StopManagedInputExecution(ctx context.Context, taskID, sessionID, expectedExecutionID string) (bool, error) {
	if taskID == "" || sessionID == "" || expectedExecutionID == "" {
		return false, errors.New("managed input stop: task, session, and execution IDs are required")
	}
	if s.executor == nil || s.agentManager == nil {
		return false, errors.New("managed input stop: executor is not configured")
	}

	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return false, fmt.Errorf("managed input stop: load session %q: %w", sessionID, err)
	}
	if session.TaskID != taskID {
		return false, fmt.Errorf("managed input stop: session %q does not belong to task %q", sessionID, taskID)
	}

	currentExecutionID, err := s.agentManager.GetExecutionIDForSession(ctx, sessionID)
	if errors.Is(err, lifecycle.ErrNoExecutionForSession) || (err == nil && currentExecutionID == "") {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("managed input stop: resolve current execution for session %q: %w", sessionID, err)
	}
	if currentExecutionID != expectedExecutionID {
		return false, fmt.Errorf("managed input stop: execution changed for session %q: expected %q, found %q", sessionID, expectedExecutionID, currentExecutionID)
	}

	if err := s.StopExecution(ctx, expectedExecutionID, coordinatorMCPStopReason, false); err != nil {
		return false, err
	}
	return true, nil
}

// StopTaskForCoordinator gracefully halts every currently-observed live
// execution for taskID without accepting caller-controlled lifecycle options.
// The operation is idempotent: no accepted cancellation is not_running.
// ClearTaskSessionResumeTokens removes persisted provider resume tokens for
// every session of a task. Project delegation mode changes call it after
// stopping the coordinator so the next input starts a fresh provider session.
func (s *Service) ClearTaskSessionResumeTokens(ctx context.Context, taskID string) error {
	if s.repo == nil {
		return errors.New("task repository is unavailable")
	}
	sessions, err := s.repo.ListTaskSessions(ctx, taskID)
	if err != nil {
		return fmt.Errorf("list sessions for resume token clear: %w", err)
	}
	for _, session := range sessions {
		if session == nil || session.ID == "" {
			continue
		}
		if err := s.repo.DeleteExecutorRunningBySessionID(ctx, session.ID); err != nil &&
			!errors.Is(err, models.ErrExecutorRunningNotFound) {
			return fmt.Errorf("clear resume token for session %s: %w", session.ID, err)
		}
	}
	return nil
}

func (s *Service) StopTaskForCoordinator(ctx context.Context, taskID string) (CoordinatorTaskStopResult, error) {
	if s.executor == nil {
		return CoordinatorTaskStopResult{}, errors.New("coordinator stop: executor is not configured")
	}
	sessions, err := s.repo.ListActiveTaskSessionsByTaskID(ctx, taskID)
	if err != nil {
		return CoordinatorTaskStopResult{}, fmt.Errorf("coordinator stop: list active sessions for task %q: %w", taskID, err)
	}

	// Repository ordering is launch-oriented. Coordinator control uses stable
	// identity ordering so partial failures and retries are deterministic.
	sort.SliceStable(sessions, func(i, j int) bool {
		return coordinatorStopSessionID(sessions[i]) < coordinatorStopSessionID(sessions[j])
	})

	accepted := 0
	failures := make([]error, 0)
	for _, candidate := range sessions {
		if candidate == nil || candidate.ID == "" {
			failures = append(failures, errors.New("coordinator stop: active session candidate is nil or has an empty ID"))
			continue
		}
		changed, stopErr := s.stopTaskSessionForCoordinator(ctx, taskID, candidate.ID)
		if stopErr != nil {
			failures = append(failures, stopErr)
			continue
		}
		if changed {
			accepted++
		}
	}
	if accepted > 0 {
		// This helper owns Office/archive/active-state guards and publishes
		// through the task-service adapter. Remaining working sessions still
		// block REVIEW on a partial stop.
		s.writeTaskReviewState(ctx, taskID, "")
	}
	if len(failures) > 0 {
		s.logger.Warn("coordinator stop partially failed",
			zap.String("task_id", taskID),
			zap.Int("accepted", accepted),
			zap.Int("failed", len(failures)))
		return CoordinatorTaskStopResult{}, errors.Join(failures...)
	}
	if accepted == 0 {
		return CoordinatorTaskStopResult{Status: CoordinatorTaskStopStatusNotRunning}, nil
	}
	return CoordinatorTaskStopResult{Status: CoordinatorTaskStopStatusStopped}, nil
}

func coordinatorStopSessionID(session *models.TaskSession) string {
	if session == nil {
		return ""
	}
	return session.ID
}

func (s *Service) stopTaskSessionForCoordinator(ctx context.Context, taskID, sessionID string) (bool, error) {
	endCancel := s.beginCancelInFlight(sessionID)
	defer endCancel()

	lock, release := s.acquireCancelInFlightGuard(sessionID)
	lock.Lock()

	result, teardownClaimed, err := s.stopTaskSessionForCoordinatorLocked(ctx, taskID, sessionID)
	lock.Unlock()
	release()
	// The detached teardown callback is allowed to observe coordinator state;
	// clear the cancellation ownership marker before handing it off. The defer
	// above remains as an idempotent safety net for error returns.
	endCancel()
	if err != nil {
		return false, err
	}
	if result.Changed && s.lspLeases != nil {
		s.lspLeases.StopLSPLeasesForSession(sessionID)
	}
	if result.Changed {
		s.clearLowDiskResumeAfterUserAction(ctx, sessionID)
		s.clearDynamicUnclassifiedStreakForStop(ctx, sessionID)
	}
	// Detached teardown must not observe this operation as an in-flight
	// cancellation. ScheduleTeardown starts a goroutine, so relying on the
	// deferred release above makes the ordering scheduler-dependent.
	endCancel()
	if result.Changed && teardownClaimed {
		result.ScheduleTeardown()
	}
	return result.Changed, nil
}

// stopTaskSessionForCoordinatorLocked commits cancellation and claims teardown
// ownership while sessionID's cancelInFlight guard is held. The caller must
// release that guard before scheduling the returned teardown.
func (s *Service) stopTaskSessionForCoordinatorLocked(
	ctx context.Context,
	taskID, sessionID string,
) (executor.SessionStopResult, bool, error) {

	// Re-read after acquiring the shared cancel/ready/queue guard. A candidate
	// may have become terminal while this call waited for another decision.
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return executor.SessionStopResult{}, false, fmt.Errorf("coordinator stop: reload session %q: %w", sessionID, err)
	}
	if session == nil {
		return executor.SessionStopResult{}, false, fmt.Errorf("coordinator stop: reload session %q returned nil", sessionID)
	}
	if session.TaskID != taskID {
		return executor.SessionStopResult{}, false, fmt.Errorf("coordinator stop: session %q belongs to task %q, not %q", sessionID, session.TaskID, taskID)
	}
	if !isCoordinatorStoppableSessionState(session.State) {
		return executor.SessionStopResult{FinalState: session.State}, false, nil
	}

	s.taskRuntimeStateMu.Lock()
	// Halt-only intent also disarms any provider-backoff retry. This must run
	// even when the failed execution has already disappeared and the result is
	// therefore not_running; otherwise its timer can launch replacement work.
	s.retireAndClearTransientRetryState(sessionID)
	result, stopErr := s.executor.StopSessionDetailed(ctx, session, coordinatorMCPStopReason, false)
	if stopErr == nil && result.Changed {
		// Cancellation takes effect before detached runtime teardown. Tombstone
		// the execution immediately so buffered agent frames cannot recreate
		// session output after the coordinator has acknowledged the stop.
		s.markExecutionFailed(sessionID, result.ExecutionID)
	}
	teardownClaimed := stopErr == nil && result.Changed && s.claimExecutionTeardown(
		sessionID,
		result.ExecutionID,
		executionTeardownIntentGraceful,
	)
	s.taskRuntimeStateMu.Unlock()
	s.resolveTransientRetryMessages(context.WithoutCancel(ctx), sessionID)
	if stopErr != nil {
		return result, false, fmt.Errorf("coordinator stop: session %q: %w", sessionID, stopErr)
	}
	return result, teardownClaimed, nil
}

func isCoordinatorStoppableSessionState(state models.TaskSessionState) bool {
	switch state {
	case models.TaskSessionStateCreated,
		models.TaskSessionStateStarting,
		models.TaskSessionStateRunning,
		models.TaskSessionStateWaitingForInput:
		return true
	default:
		return false
	}
}

// CancelTaskExecution stops active sessions for a task without mutating task state.
// It is used by office tree controls where pause/cancel state transitions are
// handled by the office service itself.
func (s *Service) CancelTaskExecution(ctx context.Context, taskID string, reason string, force bool) error {
	s.logger.Info("cancelling task execution",
		zap.String("task_id", taskID),
		zap.String("reason", reason),
		zap.Bool("force", force))
	if s.lspLeases != nil {
		s.lspLeases.StopLSPLeasesForTask(taskID)
	}
	var stoppedSessions []*models.TaskSession
	if s.repo != nil {
		stoppedSessions, _ = s.repo.ListActiveTaskSessionsByTaskID(ctx, taskID)
	}
	err := s.executor.StopByTaskID(ctx, taskID, reason, force)
	if err != nil && errors.Is(err, executor.ErrOrphanRecoveryIncomplete) {
		// Every session that could be reached did stop; only a registry-only
		// orphan's row failed to load. Log it rather than reporting a false
		// cancellation failure to office tree controls.
		s.logger.Warn("task execution cancelled with an orphan recovery load failure",
			zap.String("task_id", taskID),
			zap.Error(err))
		err = nil
	}
	if err == nil {
		for _, session := range stoppedSessions {
			if session != nil {
				s.clearLowDiskResumeAfterUserAction(ctx, session.ID)
				s.clearDynamicUnclassifiedStreakForStop(ctx, session.ID)
			}
		}
	}
	return err
}

// CancelTaskExecutionSynchronously stops every session that still has a
// runtime for a task and waits for each process to exit. It includes terminal
// rows because a previous stop can persist CANCELLED before runtime teardown
// fails. Archive and delete cascades use this boundary so cleanup cannot race
// a late asynchronous stop callback.
func (s *Service) CancelTaskExecutionSynchronously(ctx context.Context, taskID, reason string, force bool) error {
	sessions, err := s.repo.ListTaskSessions(ctx, taskID)
	if err != nil {
		return err
	}
	var lastErr error
	for _, session := range sessions {
		if session == nil {
			continue
		}
		if err := s.StopSessionSynchronously(ctx, session.ID, reason, force); err != nil {
			lastErr = err
		}
	}
	return lastErr
}

// StopSession stops agent execution for a specific session
func (s *Service) StopSession(ctx context.Context, sessionID string, reason string, force bool) error {
	if err := s.authorizeSession(ctx, sessionID); err != nil {
		return err
	}

	s.cancelStartupRound(sessionID, "")

	// A direct session stop is a true retry-ending transition. Retire the
	// in-memory loop and its durable notice before stopping the execution.
	s.resetTransientRetryWithContext(ctx, sessionID, true)

	s.logger.Info("stopping session execution",
		zap.String("session_id", sessionID),
		zap.String("reason", reason),
		zap.Bool("force", force))
	if s.lspLeases != nil {
		s.lspLeases.StopLSPLeasesForSession(sessionID)
	}
	var stopErr error
	if s.profileExecutionResolver != nil {
		session, sessionErr := s.repo.GetTaskSession(ctx, sessionID)
		switch {
		case sessionErr == nil && s.isDynamicPromptSession(session):
			conductor := s.dynamicConductorRuntime()
			if conductor == nil {
				return errors.New("dynamic conductor is not configured")
			}
			stopErr = conductor.Stop(ctx, dynamicruntime.ConductorStop{
				SessionID: sessionID, ExecutionID: session.AgentExecutionID,
				ExecutionProfileID: session.ExecutionProfileID,
				ExpectedGeneration: session.RouteGeneration,
				Reason:             reason, Force: force,
			})
		case sessionErr == nil && session != nil:
			stopErr = s.executor.StopLoaded(ctx, session, reason, force)
		default:
			stopErr = s.executor.Stop(ctx, sessionID, reason, force)
		}
	} else {
		stopErr = s.executor.Stop(ctx, sessionID, reason, force)
	}
	if stopErr != nil {
		return s.resolveStopSessionError(ctx, sessionID, stopErr)
	}
	s.refreshCommands(ctx, sessionID, "retire")
	s.clearLowDiskResumeAfterUserAction(ctx, sessionID)
	s.clearDynamicUnclassifiedStreakForStop(ctx, sessionID)
	s.settleOpenBackgroundWork(ctx, sessionID)
	return nil
}

func (s *Service) resolveStopSessionError(ctx context.Context, sessionID string, stopErr error) error {
	if !errors.Is(stopErr, lifecycle.ErrNoExecutionForSession) {
		return stopErr
	}
	settled, settleErr := s.settleExecutionLessSessionStop(ctx, sessionID)
	if !settled && settleErr == nil {
		return stopErr
	}
	if settled && settleErr == nil {
		s.refreshCommands(ctx, sessionID, "retire")
		s.clearLowDiskResumeAfterUserAction(ctx, sessionID)
	}
	return settleErr
}

// StopSessionSynchronously is the internal cleanup variant of StopSession. It
// skips user authorization because task cleanup may run after the task/session
// rows have been removed, and it waits for the executor process to exit before
// returning to the destructive worktree cleanup path.
func (s *Service) StopSessionSynchronously(ctx context.Context, sessionID string, reason string, force bool) error {
	if s.lspLeases != nil {
		s.lspLeases.StopLSPLeasesForSession(sessionID)
	}
	s.cancelStartupRound(sessionID, "")
	stoppedExecutionID := ""
	if s.agentManager != nil {
		executionID, err := s.agentManager.GetExecutionIDForSession(ctx, sessionID)
		if err == nil {
			stoppedExecutionID = executionID
		}
	}
	if err := s.executor.StopSessionSynchronously(ctx, sessionID, reason, force); err != nil {
		return err
	}
	s.clearLowDiskResumeAfterUserAction(ctx, sessionID)
	s.clearDynamicUnclassifiedStreakForStop(ctx, sessionID)
	s.settleBackgroundWork(ctx, sessionID, stoppedExecutionID)
	return nil
}

// CompleteSessionSynchronously stops a finished session's runtime and records
// COMPLETED with no error text, so a normal completion renders as completed.
func (s *Service) CompleteSessionSynchronously(ctx context.Context, sessionID string, reason string, force bool) error {
	if s.lspLeases != nil {
		s.lspLeases.StopLSPLeasesForSession(sessionID)
	}
	stoppedExecutionID := ""
	if s.agentManager != nil {
		executionID, err := s.agentManager.GetExecutionIDForSession(ctx, sessionID)
		if err == nil {
			stoppedExecutionID = executionID
		}
	}
	if err := s.executor.CompleteSessionSynchronously(ctx, sessionID, reason, force); err != nil {
		return err
	}
	s.clearDynamicUnclassifiedStreakForStop(ctx, sessionID)
	s.settleBackgroundWork(ctx, sessionID, stoppedExecutionID)
	return nil
}

// deleteSessionAndPublishRemoval commits a session deletion before publishing
// the terminal event consumed by ordered conversation subscribers.
func (s *Service) deleteSessionAndPublishRemoval(ctx context.Context, taskID, sessionID string) error {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return err
	}
	previousTask, _ := s.repo.GetTask(ctx, taskID)
	if err := s.deleteSessionAndCleanAttachments(ctx, session); err != nil {
		return err
	}
	if previousTask != nil {
		updatedTask, taskErr := s.repo.GetTask(ctx, taskID)
		if taskErr == nil && updatedTask != nil && models.TaskInterruptionStamp(taskID, previousTask.Metadata) != models.TaskInterruptionStamp(taskID, updatedTask.Metadata) {
			s.publishTaskUpdated(ctx, updatedTask)
		}
	}
	if s.eventBus != nil {
		if err := s.eventBus.Publish(ctx, events.SessionRemoved, bus.NewEvent(
			events.SessionRemoved,
			"orchestrator",
			map[string]interface{}{metaKeySessionID: sessionID, metaKeyTaskID: taskID},
		)); err != nil {
			s.logger.Warn("session deleted but removal event publish failed",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.Error(err))
		}
	}
	return nil

}

// DeleteSession deletes a session in any state, stopping its agent first.
func (s *Service) DeleteSession(ctx context.Context, sessionID string) error {
	return s.DeleteSessionWithIdentity(ctx, sessionID, nil)
}

// DeleteSessionWithIdentity rejects a delete request whose captured queue
// incarnation was replaced. Deletion targets the session, so a newer execution
// of the same incarnation is stopped rather than treated as a conflict.
func (s *Service) DeleteSessionWithIdentity(
	ctx context.Context,
	sessionID string,
	expected *SessionShutdownIdentity,
) error {
	if err := s.authorizeSession(ctx, sessionID); err != nil {
		return err
	}
	releaseDeletion, deletionToken, err := s.sessionAdmissions.claimDeletion(sessionID)
	if err != nil {
		return err
	}
	defer releaseDeletion()
	if err := s.waitForResetBeforeDeletion(sessionID); err != nil {
		return err
	}
	if _, err := s.loadSessionForDeletion(ctx, sessionID, expected); err != nil {
		return err
	}
	// Resume admission needs the guard below, so active work must end first.
	if err := s.stopActiveSessionForDeletion(ctx, sessionID); err != nil {
		return err
	}
	lock, release := s.acquireCancelInFlightGuard(sessionID)
	defer release()
	lock.Lock()
	defer lock.Unlock()
	if s.isSessionResetInProgress(sessionID) {
		return ErrSessionResetInProgress
	}
	session, err := s.loadSessionForDeletion(ctx, sessionID, expected)
	if err != nil {
		return err
	}
	running, err := s.loadDeletionRuntimeInventory(ctx, sessionID)
	if err != nil {
		return err
	}
	taskID := session.TaskID
	wasPrimary := session.IsPrimary
	// A settled DB state can still own a workspace execution or detached
	// background work. Quiesce that runtime boundary before removing the row.
	if err := s.quiesceSessionExecutionBeforeDeletion(
		ctx, taskID, session, running, deletionToken,
	); err != nil {
		s.logSessionShutdownFailure("session.delete", sessionID, "", time.Now(), "quiesce_failed", err)
		return err
	}
	// Deletion ends the session incarnation even when no execution remains.
	// Retire the retry loop before removing the row so a buffered provider
	// failure cannot recreate notice state for a deleted session ID.
	s.resetTransientRetryWithContext(ctx, sessionID, true)
	if err := s.verifySessionDeletionOwnership(ctx, session, deletionToken); err != nil {
		return err
	}
	s.clearLowDiskResumeAfterUserAction(ctx, sessionID)
	s.logger.Info("deleting session",
		zap.String("session_id", sessionID),
		zap.String("task_id", taskID),
		zap.String("state", string(session.State)),
		zap.Bool("was_primary", wasPrimary))
	if err := s.deleteSessionAndPublishError(ctx, session); err != nil {
		return fmt.Errorf("failed to delete session: %w", err)
	}
	s.removeDeletedSessionDurableState(ctx, session, running)
	if err := s.cleanupDeletedSessionState(ctx, taskID, sessionID, session); err != nil {
		return err
	}
	if wasPrimary {
		s.promoteNextPrimaryAfterRemoval(ctx, taskID, sessionID)
	}
	return nil
}

func (s *Service) loadSessionForDeletion(
	ctx context.Context,
	sessionID string,
	expected *SessionShutdownIdentity,
) (*models.TaskSession, error) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("session not found: %w", err)
	}
	if expected != nil {
		incarnation := &SessionShutdownIdentity{QueueIncarnationID: expected.QueueIncarnationID}
		if err := executor.ValidateSessionShutdownIdentity(session, incarnation); err != nil {
			return nil, fmt.Errorf("%w: %s", ErrSessionTargetChanged, sessionID)
		}
	}
	return session, nil
}

func (s *Service) loadDeletionRuntimeInventory(
	ctx context.Context,
	sessionID string,
) (*models.ExecutorRunning, error) {
	running, runningErr := s.repo.GetExecutorRunningBySessionID(ctx, sessionID)
	if runningErr != nil && !errors.Is(runningErr, models.ErrExecutorRunningNotFound) {
		return nil, fmt.Errorf("%w: load runtime inventory for session deletion: %w",
			ErrSessionShutdownUnconfirmed, runningErr)
	}
	if errors.Is(runningErr, models.ErrExecutorRunningNotFound) {
		return nil, nil
	}
	return running, nil
}

func (s *Service) cleanupDeletedSessionState(
	ctx context.Context,
	taskID string,
	sessionID string,
	session *models.TaskSession,
) error {
	// Remove ephemeral state only when it is still bound to the deleted
	// incarnation. This purge includes reserved rows and cannot erase a
	// replacement session that reuses the textual session ID.
	if s.messageQueue != nil {
		identity := messagequeue.QueueSessionIdentity{
			TaskID:               taskID,
			SessionID:            sessionID,
			SessionIncarnationID: session.QueueIncarnationID,
		}
		if err := s.messageQueue.PurgeDeletedSession(ctx, identity); err != nil {
			return fmt.Errorf("failed to purge deleted session queue: %w", err)
		}
	}
	// The row is gone, so retire the detached-launch attestation and parked
	// projection before any later session event can reuse this ID.
	s.clearParkedProjectionOnSessionDeleted(ctx, taskID, sessionID)

	// Drop the in-memory git snapshot throttle entries for an environment only
	// after its session has been removed. The cache is environment-scoped, so a
	// session ID cannot identify the entries and must not be used as the key.
	if s.gitSnapshotCache != nil && session.TaskEnvironmentID != "" {
		s.gitSnapshotCache.forget(session.TaskEnvironmentID)
	}
	// Same reasoning for the push-detection tracker. Multi-repo sessions
	// accumulate one entry per repo; pushTrackerForget walks them all.
	s.pushTrackerForget(sessionID)
	// And the foreground/background turn-activity signal. Execution teardown
	// normally retires it after the final owner exits; deletion forcibly
	// invalidates any trailing token so the removed session cannot be recreated
	// through a stale activity pointer.
	s.clearTurnActivity(sessionID)
	s.clearPendingResetReconciliation(sessionID)

	// Queue rows and per-session policy are removed atomically with the task
	// session row. The repository callback publishes a session-scoped event
	// when it owns the purge; focused compositions use the task-scoped fallback.
	if !s.sessionQueuePurgeNotifierRegistered {
		s.publishTaskQueueStatusEvent(ctx, taskID, "")
	}
	return nil
}

// removeDeletedSessionDurableState removes one exact session hash only after
// the database deletion committed. A replacement incarnation or a missing
// reachable control path leaves removal to the next authenticated sweep.
func (s *Service) removeDeletedSessionDurableState(
	ctx context.Context,
	session *models.TaskSession,
	running *models.ExecutorRunning,
) {
	if session == nil || session.StateLayout != models.TaskSessionStateLayoutDurableStateV1 {
		return
	}
	removalCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if _, err := s.repo.GetTaskSession(removalCtx, session.ID); err == nil {
		return
	} else if !errors.Is(err, models.ErrTaskSessionNotFound) {
		s.logger.Warn("skipping durable state removal after an unreadable session fence",
			zap.String("session_id", session.ID), zap.Error(err))
		return
	}
	remover, ok := s.agentManager.(interface {
		RemoveSessionDurableState(context.Context, *lifecycle.SessionDurableStateRemoval) error
	})
	if !ok || running == nil || running.Metadata == nil {
		return
	}
	executorType := metadataStringValue(running.Metadata, lifecycle.MetadataKeyExecutorType)
	if executorType == "" {
		return
	}
	if err := remover.RemoveSessionDurableState(removalCtx, &lifecycle.SessionDurableStateRemoval{
		SessionID:         session.ID,
		TaskID:            session.TaskID,
		TaskEnvironmentID: session.TaskEnvironmentID,
		ExecutorType:      executorType,
		Layout:            session.StateLayout,
		RuntimeMetadata:   running.Metadata,
	}); err != nil && !errors.Is(err, lifecycle.ErrDurableStateRemovalUnsupported) {
		s.logger.Warn("failed to remove durable session state after delete",
			zap.String("session_id", session.ID), zap.Error(err))
	}
}

func metadataStringValue(metadata map[string]interface{}, key string) string {
	value, _ := metadata[key].(string)
	return strings.TrimSpace(value)
}

func (s *Service) deleteSessionAndCleanAttachments(ctx context.Context, session *models.TaskSession) error {
	var deletedAttachments []*models.TaskMessageAttachment
	var err error
	if deleter, ok := s.repo.(sessionAttachmentDeleter); ok {
		deletedAttachments, err = deleter.DeleteTaskSessionWithAttachments(ctx, session)
	} else {
		err = s.repo.DeleteTaskSession(ctx, session)
	}
	if err != nil {
		return err
	}
	s.resetMidTurnFailoverChain(session.ID)
	s.clearKeywordFailureHistory(session.ID)
	if remover, ok := s.attachmentReader.(attachmentBytesRemover); ok {
		remover.RemoveBytes(deletedAttachments)
	}
	s.deletePendingDynamicStreakReset(session.ID)
	return nil
}

func (s *Service) deleteSessionAndPublishError(ctx context.Context, session *models.TaskSession) error {
	lock, release := s.acquireTaskSessionErrorGuard(session.TaskID)
	defer release()
	lock.Lock()
	defer lock.Unlock()

	if err := s.deleteSessionAndPublishRemoval(ctx, session.TaskID, session.ID); err != nil {
		return err
	}
	s.publishDeletedSessionError(ctx, session.TaskID, session.ID)
	return nil
}

func (s *Service) publishDeletedSessionError(ctx context.Context, taskID, sessionID string) {
	if s.eventBus == nil {
		return
	}
	eventCtx := context.WithoutCancel(ctx)
	if err := s.publishTaskSessionErrorEvent(eventCtx, taskID, sessionID, false, nil); err != nil {
		s.logger.Warn("failed to publish deleted task session error event",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
	}

	retainedSessionID, lastError, err := s.newestRetainedSessionError(eventCtx, taskID)
	if err != nil {
		s.logger.Warn("failed to reload retained task session error after delete",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
		return
	}
	if lastError == nil {
		return
	}
	if err := s.publishTaskSessionErrorEvent(eventCtx, taskID, retainedSessionID, true, lastError); err != nil {
		s.logger.Warn("failed to republish retained task session error after delete",
			zap.String("task_id", taskID),
			zap.String("session_id", retainedSessionID),
			zap.Error(err))
	}
}
func (s *Service) newestRetainedSessionError(
	ctx context.Context,
	taskID string,
) (string, *models.LastAgentError, error) {
	sessions, err := s.repo.ListTaskSessions(ctx, taskID)
	if err != nil {
		return "", nil, err
	}
	var newestSessionID string
	var newest models.LastAgentError
	found := false
	for _, session := range sessions {
		if session == nil {
			continue
		}
		lastError, ok := models.LoadLastAgentError(session.Metadata)
		if !ok || lastError.IsDismissed() {
			continue
		}
		if found && !lastError.OccurredAt.After(newest.OccurredAt) {
			continue
		}
		newestSessionID = session.ID
		newest = lastError
		found = true
	}
	if !found {
		return "", nil, nil
	}
	return newestSessionID, &newest, nil
}

func (s *Service) publishTaskSessionErrorEvent(
	ctx context.Context,
	taskID, sessionID string,
	active bool,
	lastError *models.LastAgentError,
) error {
	eventData := map[string]interface{}{
		"task_id":    taskID,
		"session_id": sessionID,
		"active":     active,
	}
	if active && lastError != nil {
		eventData["message"] = lastError.Message
		eventData["occurred_at"] = lastError.OccurredAt.Format(time.RFC3339Nano)
		eventData["stamp"] = lastError.Stamp()
		eventData["agent_execution_id"] = lastError.AgentExecutionID
		eventData["execution_id"] = lastError.ExecutionID
		if lastError.Phase != "" {
			eventData["phase"] = lastError.Phase
		}
		if lastError.AttemptID != "" {
			eventData["attempt_id"] = lastError.AttemptID
		}
		if len(lastError.Causes) > 0 {
			eventData["causes"] = models.NormalizeAgentErrorCauses(lastError.Causes)
		}
		if lastError.Details != "" {
			eventData["details"] = lastError.Details
		}
		if lastError.TaskRepositoryID != "" {
			eventData["task_repository_id"] = lastError.TaskRepositoryID
		}
		if lastError.Code != "" {
			eventData["category"] = lastError.Code
		}
		if len(lastError.RecoveryActions) > 0 {
			eventData["recovery_actions"] = append([]string(nil), lastError.RecoveryActions...)
		}
		if lastError.RemediationURL != "" {
			eventData["remediation_url"] = lastError.RemediationURL
		}
	}
	return s.eventBus.Publish(ctx, events.TaskSessionErrorChanged, bus.NewEvent(
		events.TaskSessionErrorChanged,
		"orchestrator",
		eventData,
	))
}

// purgeDeletedSessionQueue invalidates in-process edit state and publishes the
// queue update after the task repository commits the durable session purge.
// Request cancellation must not prevent this post-commit notification.
func (s *Service) purgeDeletedSessionQueue(ctx context.Context, taskID, sessionID string) {
	cleanupCtx := context.WithoutCancel(ctx)
	if s.messageQueue == nil {
		return
	}
	s.messageQueue.InvalidateEditLeasesForSession(sessionID)
	s.publishTaskQueueStatusEvent(cleanupCtx, taskID, sessionID)
}

// cancelDeletedSessionQueue removes file-backed prompt attachments left on a
// deleted session. Queue rows and their status notification are owned by the
// repository's post-commit callback when that callback is registered. Focused
// compositions without the callback retain the direct queue purge fallback.
func (s *Service) cancelDeletedSessionQueue(ctx context.Context, taskID, sessionID string) {
	cleanupCtx := context.WithoutCancel(ctx)
	if s.messageQueue == nil {
		if s.sessionAttachmentCleaner != nil {
			if err := s.sessionAttachmentCleaner.DeleteSessionMessageAttachments(cleanupCtx, taskID, sessionID); err != nil {
				s.logger.Warn("failed to remove session attachment bytes after session delete",
					zap.String("session_id", sessionID),
					zap.String("task_id", taskID),
					zap.Error(err))
			}
		}
		return
	}
	_ = s.messageQueue.WithSessionAdmission(cleanupCtx, sessionID, func(admittedCtx context.Context) error {
		if s.sessionAttachmentCleaner != nil {
			if err := s.sessionAttachmentCleaner.DeleteSessionMessageAttachments(admittedCtx, taskID, sessionID); err != nil {
				s.logger.Warn("failed to remove session attachment bytes after session delete",
					zap.String("session_id", sessionID),
					zap.String("task_id", taskID),
					zap.Error(err))
			}
		}
		if s.sessionQueuePurgeNotifierRegistered {
			return nil
		}
		if _, err := s.messageQueue.PurgeSession(admittedCtx, sessionID); err != nil {
			s.logger.Warn("failed to purge queued prompts after session delete",
				zap.String("session_id", sessionID),
				zap.String("task_id", taskID),
				zap.Error(err))
		}
		return nil
	})
	if !s.sessionQueuePurgeNotifierRegistered {
		s.publishTaskQueueStatusEvent(cleanupCtx, taskID, sessionID)
	}
}

// promoteNextPrimaryAfterRemoval picks the best remaining session as primary
// after a session is deleted. Any nonterminal session is eligible; the shared
// selector prefers the current step's profile, then a parked session, and
// retains a nonterminal session awaiting recovery as the final fallback.
func (s *Service) promoteNextPrimaryAfterRemoval(ctx context.Context, taskID, deletedSessionID string) {
	_, err := s.promotePrimaryFromRemainingSessions(ctx, taskID, deletedSessionID, false, false)
	if err != nil {
		s.logger.Warn("failed to auto-promote primary after delete",
			zap.String("task_id", taskID), zap.Error(err))
	}
}

// SetPrimarySession marks a session as the primary session for its task
// and broadcasts a task.updated event so the frontend reflects the change.
func (s *Service) SetPrimarySession(ctx context.Context, sessionID string) error {
	if err := s.authorizeSession(ctx, sessionID); err != nil {
		return err
	}

	if err := s.repo.SetSessionPrimary(ctx, sessionID); err != nil {
		return fmt.Errorf("failed to set session as primary: %w", err)
	}
	s.publishPrimarySessionUpdate(ctx, "", sessionID)
	return nil
}

func (s *Service) publishPrimarySessionUpdate(ctx context.Context, taskID, sessionID string) {
	// Broadcast task.updated so frontend updates the primary star indicator.
	// The task service's publisher loads primary-session info from the DB,
	// which already reflects the SetSessionPrimary write above.
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		s.logger.Warn("failed to fetch session after setting primary", zap.Error(err))
		return
	}
	if taskID == "" {
		taskID = session.TaskID
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		s.logger.Warn("failed to fetch task after setting primary", zap.Error(err))
		return
	}
	s.publishTaskUpdated(ctx, task)
}

// maxSessionNameLength caps user-supplied session names to keep tab labels sane.
const maxSessionNameLength = 120

// RenameSession sets the user-supplied name for a session and broadcasts a
// session.state_changed event (same state) so all clients update the tab label.
// An empty name clears the custom label, falling back to the derived title.
func (s *Service) RenameSession(ctx context.Context, sessionID, name string) error {
	if err := s.authorizeSession(ctx, sessionID); err != nil {
		return err
	}

	name = strings.TrimSpace(name)
	// Truncate by runes, not bytes — a byte slice could split a multi-byte
	// UTF-8 sequence and persist an invalid string.
	if runes := []rune(name); len(runes) > maxSessionNameLength {
		name = string(runes[:maxSessionNameLength])
	}
	// Fetch BEFORE the write so a post-write lookup failure can never leave a
	// durably renamed row without its broadcast (clients would render stale
	// labels until the next full hydration).
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("failed to load session for rename: %w", err)
	}
	if err := s.repo.RenameTaskSession(ctx, sessionID, name); err != nil {
		return fmt.Errorf("failed to rename session: %w", err)
	}
	session.Name = name
	updatedAt := time.Now().UTC()
	s.publishTaskSessionStateChanged(ctx, session.TaskID, sessionID,
		session.State, session.State, session.ErrorMessage, &updatedAt, session)
	s.forwardSessionTitle(ctx, sessionID, name)
	return nil
}

// StopExecution stops agent execution for a specific execution ID.
func (s *Service) StopExecution(ctx context.Context, executionID string, reason string, force bool) error {
	s.logger.Info("stopping execution",
		zap.String("execution_id", executionID),
		zap.String("reason", reason),
		zap.Bool("force", force))
	if s.lspLeases != nil {
		s.lspLeases.StopLSPLeasesForExecution(executionID)
	}
	return s.executor.StopExecution(ctx, executionID, reason, force)
}

// CaptureArchiveSnapshot captures git state (commits, cumulative diff) for a session before archiving.
// This preserves the final git state for historical purposes.
func (s *Service) CaptureArchiveSnapshot(ctx context.Context, sessionID string) error {
	s.logger.Info("capturing archive snapshot", zap.String("session_id", sessionID))

	baseCommit, baseBranch, err := s.resolveArchiveBaseCommitAndBranch(ctx, sessionID)
	if err != nil {
		return err
	}

	// Skip only if we have neither baseCommit nor baseBranch for merge-base calculation
	if baseCommit == "" && baseBranch == "" {
		s.logger.Debug("no base_commit or base_branch available, skipping archive snapshot capture",
			zap.String("session_id", sessionID))
		return nil
	}

	// Capture commits - baseBranch can be used for merge-base even if baseCommit is empty
	if !s.captureCommitsForTrigger(ctx, sessionID, baseCommit, baseBranch, commitCaptureTriggerArchive) {
		// Agent not running, skip diff capture as well
		return nil
	}

	// Diff capture requires baseCommit
	if baseCommit == "" {
		s.logger.Debug("no base_commit available, skipping archive diff capture",
			zap.String("session_id", sessionID))
		return nil
	}

	s.captureArchiveDiff(ctx, sessionID, baseCommit)
	return nil
}

// resolveArchiveBaseCommitAndBranch retrieves the base commit and branch for archive snapshot capture.
// It first checks the session's stored values, falling back to git status if empty.
func (s *Service) resolveArchiveBaseCommitAndBranch(ctx context.Context, sessionID string) (string, string, error) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return "", "", fmt.Errorf("failed to get session: %w", err)
	}

	baseCommit := session.BaseCommitSHA
	baseBranch := session.BaseBranch

	if baseCommit != "" {
		return baseCommit, baseBranch, nil
	}

	// Fallback: try to get base commit from git status for legacy sessions
	status, err := s.getGitStatusWithDetails(ctx, sessionID, true)
	if err != nil {
		s.logger.Debug("failed to get git status for base commit fallback",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return "", baseBranch, nil
	}
	if status != nil && status.BaseCommit != "" {
		s.logger.Debug("using git status base commit as fallback for archive",
			zap.String("session_id", sessionID),
			zap.String("base_commit", status.BaseCommit))
		return status.BaseCommit, baseBranch, nil
	}
	return "", baseBranch, nil
}

// captureCommitsForTrigger fetches commits from baseCommit to HEAD and
// persists them tagged with trigger (see persistSessionCommit). If
// targetBranch is provided, uses dynamic merge-base for accurate filtering.
// Returns false if the agent is not running (caller should skip remaining
// capture that also needs it, e.g. archive's diff capture).
func (s *Service) captureCommitsForTrigger(ctx context.Context, sessionID, baseCommit, targetBranch string, trigger commitCaptureTrigger) bool {
	logResult, err := s.agentManager.GetGitLog(ctx, sessionID, baseCommit, 0, targetBranch) // 0 = no limit
	if err != nil {
		s.logger.Warn("failed to capture git log",
			zap.String("session_id", sessionID),
			zap.String("trigger", string(trigger)),
			zap.Error(err))
		return true // Continue with diff capture even if log fails
	}
	if logResult == nil {
		s.logger.Debug("agent not running, skipping commit capture",
			zap.String("session_id", sessionID),
			zap.String("trigger", string(trigger)))
		return false
	}
	s.recordCommitCaptureFetchFailures(sessionID, trigger, logResult)
	if logResult.Success && len(logResult.Commits) > 0 {
		s.persistCommits(ctx, sessionID, trigger, logResult.Commits)
	}
	return true
}

// recordCommitCaptureFetchFailures makes a GetGitLog-level failure
// observable instead of silently dropping it. logResult can fail two ways
// that are otherwise indistinguishable from "nothing to capture this time":
// a total result-level failure (logResult.Success == false, single-repo git
// command failure or every repo failed in a multi-repo fan-out), or a
// partial multi-repo failure (Success == true because at least one repo
// succeeded, but PerRepoErrors names the ones that didn't). A multi-repo
// total failure sets BOTH Success == false AND populates PerRepoErrors for
// every repo (see agentctl/server/api/git.go's mergeGitLogResults), so this
// records one failure per PerRepoErrors entry when present, and only falls
// back to counting the top-level Success == false once when PerRepoErrors is
// empty (the single-repo case) - never both, to avoid double-counting.
func (s *Service) recordCommitCaptureFetchFailures(sessionID string, trigger commitCaptureTrigger, logResult *client.GitLogResult) {
	if len(logResult.PerRepoErrors) > 0 {
		for _, repoErr := range logResult.PerRepoErrors {
			recordCommitCaptureFetchFailed(trigger)
			s.logger.Warn("git log capture failed for repository",
				zap.String("session_id", sessionID),
				zap.String("trigger", string(trigger)),
				zap.String("repository_name", repoErr.RepositoryName),
				zap.String("error", repoErr.Error))
		}
		return
	}
	if !logResult.Success {
		recordCommitCaptureFetchFailed(trigger)
		s.logger.Warn("git log capture reported failure",
			zap.String("session_id", sessionID),
			zap.String("trigger", string(trigger)),
			zap.String("error", logResult.Error))
	}
}

// captureSessionCommitsSweep reconciles task_session_commits against
// agentctl while the agent process is still alive. The live event-driven
// path (handleGitCommitCreated) can miss a commit that was pushed just
// before agentctl's next poll tick (see filterLocalCommits' upstream-commit
// filter), and this sweep is the only trigger guaranteed to run with the
// agent still running - unlike archive capture, whose GetGitLog call
// usually finds the agent process already gone. Cost is one
// `git log --shortstat base..HEAD`, the same command agentctl's own poller
// already runs on every tick. Best-effort: errors are logged and swallowed,
// matching captureGitStatusSnapshot alongside which this is called.
//
// Called from handleAgentCompletedLocked while it holds the per-session
// cancel-in-flight mutex (acquireCancelInFlightGuard) - the same mutex
// stopTaskSessionForCoordinator and DeleteSession need to serve a user's
// Stop/Cancel/Delete for this session. GetGitLog is a real git shellout
// through agentctl with no bound of its own beyond the agentctl HTTP
// client's 60s default timeout, so an undecorated ctx here could hold that
// mutex - and therefore Stop/Cancel/Delete - for up to a minute on every
// single turn completion. Bound it the same way the pre-existing archive
// capture call site already does (service_tasks.go's CaptureArchiveSnapshot:
// "Use a bounded timeout to prevent blocking the archive operation if
// agentctl is stuck"). A timeout here falls through the existing
// warn-and-continue path in captureCommitsForTrigger; archive capture
// remains the reconciliation pass, so nothing is permanently lost.
func (s *Service) captureSessionCommitsSweep(ctx context.Context, sessionID string) {
	sweepCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	baseCommit, baseBranch, err := s.resolveArchiveBaseCommitAndBranch(sweepCtx, sessionID)
	if err != nil {
		s.logger.Debug("failed to resolve base commit for commit sweep",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return
	}
	if baseCommit == "" && baseBranch == "" {
		return
	}
	s.captureCommitsForTrigger(sweepCtx, sessionID, baseCommit, baseBranch, commitCaptureTriggerSweep)
}

// captureGitStatusSnapshot fetches the current (cached) git status from agentctl
// and saves it as a DB snapshot. Called when a session's execution completes so
// the status is available when clients subscribe later.
func (s *Service) captureGitStatusSnapshot(ctx context.Context, sessionID string) {
	_, _ = s.saveGitStatusSnapshot(ctx, sessionID, false)
}

// captureGitStatusSnapshotWithRetry attempts a fresh capture with up to 3
// retries at 1-second intervals if the first attempt returns stale 0/0 data
// (caused by git lock contention between concurrent worktrees). Returns
// immediately without retrying when the environment or execution is missing,
// or when the agent genuinely has no file changes.
func (s *Service) captureGitStatusSnapshotWithRetry(ctx context.Context, sessionID string) {
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Second)
		}
		wrote, noExec := s.saveGitStatusSnapshot(ctx, sessionID, true)
		if noExec {
			return // No execution exists — retrying won't help
		}
		if wrote {
			return // Successfully wrote a snapshot (may be 0/0 for no-change turns, that's fine)
		}
		// saveGitStatusSnapshot returned false without noExec — means fresh
		// returned 0/0 and was skipped due to possible lock contention. Retry.
	}
}

// saveGitStatusSnapshot is the shared implementation for snapshot capture.
// When fresh is true, it bypasses the workspace tracker's poll cache.
// Returns (wrote, noExecution): wrote=true if a snapshot was persisted,
// noExecution=true if the environment or active execution is unavailable.
func (s *Service) saveGitStatusSnapshot(ctx context.Context, sessionID string, fresh bool) (wrote, noExecution bool) {
	taskEnvironmentID, ok := s.resolveGitSnapshotEnvironmentID(ctx, sessionID)
	if !ok {
		// A snapshot cannot be captured without an environment. Stop the
		// retry loop because another attempt cannot resolve this identity.
		return false, true
	}
	status, err := s.getGitStatusWithDetails(ctx, sessionID, fresh)
	if err != nil {
		s.logger.Debug("failed to capture git status snapshot",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return false, false
	}
	if status == nil {
		return false, true // No execution — caller should not retry
	}
	if !status.Success {
		return false, false
	}
	if !gitStatusDetailsReady(status) {
		return false, false
	}

	// When a fresh query returns zero additions AND zero deletions, the result
	// may be stale due to git lock contention between concurrent worktrees
	// (merge-base computation fails transiently). Don't overwrite a potentially
	// better live_monitor snapshot that already has the correct non-zero values.
	if fresh && status.BranchAdditions == 0 && status.BranchDeletions == 0 {
		return false, false
	}

	metadata := map[string]interface{}{
		"repository_name":       status.RepositoryName,
		"timestamp":             status.Timestamp,
		"modified":              status.Modified,
		"added":                 status.Added,
		"deleted":               status.Deleted,
		"untracked":             status.Untracked,
		"renamed":               status.Renamed,
		"branch_additions":      status.BranchAdditions,
		"branch_deletions":      status.BranchDeletions,
		"comparison_target":     status.ComparisonTarget,
		"comparison_status":     status.ComparisonStatus,
		"comparison_error_code": status.ComparisonErrorCode,
		"status_state":          "ready",
		"files_complete":        true,
		"detail_state":          "ready",
	}

	if err := s.repo.CreateGitSnapshot(ctx, &models.GitSnapshot{
		TaskEnvironmentID: taskEnvironmentID,
		SessionID:         sessionID,
		SnapshotType:      models.SnapshotTypeStatusUpdate,
		Branch:            status.Branch,
		RemoteBranch:      status.RemoteBranch,
		HeadCommit:        status.HeadCommit,
		BaseCommit:        status.BaseCommit,
		Ahead:             status.Ahead,
		Behind:            status.Behind,
		Files:             status.Files,
		TriggeredBy:       gitSnapshotTriggeredByAgentCompleted,
		Metadata:          metadata,
	}); err != nil {
		s.logger.Warn("failed to save git status snapshot",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return false, false
	}

	s.logger.Debug("saved git status snapshot",
		zap.String("task_environment_id", taskEnvironmentID),
		zap.String("session_id", sessionID),
		zap.String("branch", status.Branch),
		zap.Bool("fresh", fresh))
	return true, false
}

// ArchiveGitObservation is a pair of Git reads pinned to one runtime execution
// and agentctl client. Both methods must observe the same checkout; an
// implementation must not re-resolve the execution between calls.
type ArchiveGitObservation interface {
	GetCumulativeDiff(ctx context.Context, baseCommit string) (*client.CumulativeDiffResult, error)
	GetGitStatusWithDetails(ctx context.Context) (*client.GitStatusResult, error)
}

// archiveGitObservationPinner is an optional runtime capability. It returns an
// observation pinned to the execution that owns taskEnvironmentID, or false
// when that identity cannot be verified. Callers must not mix Git evidence
// across an unverified replacement.
type archiveGitObservationPinner interface {
	PinArchiveGitObservation(sessionID, taskEnvironmentID string) (ArchiveGitObservation, func(), bool)
}

// captureArchiveDiff fetches and saves the cumulative diff from baseCommit to the working tree
// (including uncommitted/unstaged changes).
func (s *Service) captureArchiveDiff(ctx context.Context, sessionID, baseCommit string) {
	if baseCommit == "" {
		return
	}
	taskEnvironmentID, ok := s.resolveGitSnapshotEnvironmentID(ctx, sessionID)
	if !ok {
		return
	}
	pinner, ok := s.agentManager.(archiveGitObservationPinner)
	if !ok {
		s.captureArchiveDiffOnly(ctx, taskEnvironmentID, sessionID, baseCommit)
		return
	}
	observation, release, ok := pinner.PinArchiveGitObservation(sessionID, taskEnvironmentID)
	if !ok || observation == nil {
		if release != nil {
			release()
		}
		// A new session lookup could read a replacement checkout under the old environment ID.
		return
	}
	if release != nil {
		defer release()
	}
	s.captureArchiveDiffPinned(ctx, taskEnvironmentID, sessionID, baseCommit, observation)
}

// captureArchiveDiffOnly preserves diff capture for legacy managers without
// pinning support. A second lookup for status could mix two checkouts.
func (s *Service) captureArchiveDiffOnly(ctx context.Context, taskEnvironmentID, sessionID, baseCommit string) {
	diffResult, err := s.agentManager.GetCumulativeDiff(ctx, sessionID, baseCommit)
	if err != nil {
		s.logger.Warn("failed to capture cumulative diff for archive",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return
	}
	if diffResult == nil || !diffResult.Success {
		return
	}
	s.persistArchiveDiffSnapshot(ctx, taskEnvironmentID, sessionID, diffResult, nil, nil)
}

func (s *Service) captureArchiveDiffPinned(
	ctx context.Context,
	taskEnvironmentID, sessionID, baseCommit string,
	observation ArchiveGitObservation,
) {
	type statusObservation struct {
		status *client.GitStatusResult
		err    error
	}
	statusCtx, cancelStatus := context.WithCancel(ctx)
	statusDone := make(chan statusObservation, 1)
	go func() {
		status, err := observation.GetGitStatusWithDetails(statusCtx)
		statusDone <- statusObservation{status: status, err: err}
	}()
	diffResult, err := observation.GetCumulativeDiff(ctx, baseCommit)
	if err != nil || diffResult == nil || !diffResult.Success {
		cancelStatus()
		<-statusDone
		if err != nil {
			s.logger.Warn("failed to capture cumulative diff for archive",
				zap.String("session_id", sessionID),
				zap.Error(err))
		}
		return
	}
	status := <-statusDone
	cancelStatus()
	s.persistArchiveDiffSnapshot(ctx, taskEnvironmentID, sessionID, diffResult, status.status, status.err)
}

func (s *Service) persistArchiveDiffSnapshot(
	ctx context.Context,
	taskEnvironmentID, sessionID string,
	diffResult *client.CumulativeDiffResult,
	status *client.GitStatusResult,
	statusErr error,
) {
	snapshot := &models.GitSnapshot{
		TaskEnvironmentID: taskEnvironmentID,
		SessionID:         sessionID,
		SnapshotType:      models.SnapshotTypeArchive,
		HeadCommit:        diffResult.HeadCommit,
		BaseCommit:        diffResult.BaseCommit,
		Files:             diffResult.Files,
	}
	if statusErr != nil {
		s.logger.Warn("failed to capture git status metadata for archive",
			zap.String("session_id", sessionID),
			zap.Error(statusErr))
	} else if status == nil || !status.Success || !gitStatusDetailsReady(status) {
		s.logger.Warn("git status metadata is unavailable for archive",
			zap.String("session_id", sessionID))
	} else if !archiveStatusCompatibleWithDiff(diffResult, status) {
		s.logger.Warn("git status metadata is incompatible with archive diff",
			zap.String("session_id", sessionID))
	} else {
		snapshot.Branch = status.Branch
		snapshot.RemoteBranch = status.RemoteBranch
		snapshot.Ahead = status.Ahead
		snapshot.Behind = status.Behind
		snapshot.Metadata = archiveGitStatusMetadata(status, diffResult.Files)
	}

	if err := s.repo.CreateGitSnapshot(ctx, snapshot); err != nil {
		s.logger.Warn("failed to save archive snapshot",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return
	}

	s.logger.Debug("saved archive snapshot",
		zap.String("task_environment_id", taskEnvironmentID),
		zap.String("session_id", sessionID),
		zap.String("head_commit", diffResult.HeadCommit),
		zap.Int("total_commits", diffResult.TotalCommits))
}

func archiveStatusCompatibleWithDiff(
	diff *client.CumulativeDiffResult,
	status *client.GitStatusResult,
) bool {
	if diff == nil || status == nil {
		return false
	}
	// The pinned observation guarantees one checkout, but the diff anchors to
	// the stored BaseCommitSHA while status reports a live merge base. A rebase
	// or base-branch merge can legitimately change the latter without changing
	// the checkout, so only head and repository evidence identify the snapshot.
	if !archiveCommitEvidenceCompatible(diff.HeadCommit, status.HeadCommit) {
		return false
	}
	names := archiveDiffRepositoryNames(diff.Files)
	if len(names) == 0 || status.RepositoryName == "" {
		return true
	}
	_, ok := names[status.RepositoryName]
	return ok
}

func archiveCommitEvidenceCompatible(diffValue, statusValue string) bool {
	return diffValue == "" || statusValue == "" || diffValue == statusValue
}

func archiveDiffRepositoryNames(files map[string]interface{}) map[string]struct{} {
	names := make(map[string]struct{})
	for _, value := range files {
		file, ok := value.(map[string]interface{})
		if !ok {
			continue
		}
		name, _ := file["repository_name"].(string)
		if name != "" {
			names[name] = struct{}{}
		}
	}
	return names
}

func archiveGitStatusMetadata(status *client.GitStatusResult, files map[string]interface{}) map[string]interface{} {
	if status == nil {
		return nil
	}
	return map[string]interface{}{
		"timestamp": status.Timestamp,
		// The archive's files map is a cumulative diff, while these status
		// lists describe the working tree at capture time. Keep an explicit
		// count for summary consumers so they do not add two different views.
		"changed_files":      len(files),
		"modified":           status.Modified,
		"added":              status.Added,
		"deleted":            status.Deleted,
		"untracked":          status.Untracked,
		"renamed":            status.Renamed,
		"remote_ahead":       status.RemoteAhead,
		"remote_behind":      status.RemoteBehind,
		"remote_head_commit": status.RemoteHeadCommit,
		"branch_additions":   status.BranchAdditions,
		"branch_deletions":   status.BranchDeletions,
		"status_state":       "ready",
		"files_complete":     true,
		"detail_state":       "ready",
	}
}

type detailedGitStatusReader interface {
	GetGitStatusWithDetails(context.Context, string) (*client.GitStatusResult, error)
}

func (s *Service) getGitStatusWithDetails(ctx context.Context, sessionID string, fresh bool) (*client.GitStatusResult, error) {
	if reader, ok := s.agentManager.(detailedGitStatusReader); ok {
		return reader.GetGitStatusWithDetails(ctx, sessionID)
	}
	if fresh {
		return s.agentManager.GetGitStatusFresh(ctx, sessionID)
	}
	return s.agentManager.GetGitStatus(ctx, sessionID)
}

func gitStatusDetailsReady(status *client.GitStatusResult) bool {
	if status == nil {
		return false
	}
	if status.StatusState == "" && status.DetailState == "" && !status.FilesComplete {
		return true
	}
	return status.StatusState == "ready" && status.FilesComplete && (status.DetailState == "ready" || status.DetailState == "")
}

// parseCommitTime parses a commit timestamp from git log output.
// Returns UTC time to ensure consistent timestamps across environments.
func parseCommitTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Now().UTC()
	}
	return t.UTC()
}

// persistCommits persists a batch of commits fetched via GetGitLog, tagged
// with trigger. Shared by archive capture and the per-turn reconcile sweep
// (captureSessionCommitsSweep) - see persistSessionCommit for the
// idempotent single-commit write and writer-health counters.
func (s *Service) persistCommits(ctx context.Context, sessionID string, trigger commitCaptureTrigger, commits []*client.GitCommitInfo) {
	for _, commit := range commits {
		s.persistSessionCommit(ctx, sessionID, trigger, &models.SessionCommit{
			CommitSHA:     commit.CommitSHA,
			ParentSHA:     commit.ParentSHA,
			AuthorName:    commit.AuthorName,
			AuthorEmail:   commit.AuthorEmail,
			CommitMessage: commit.CommitMessage,
			CommittedAt:   parseCommitTime(commit.CommittedAt),
			FilesChanged:  commit.FilesChanged,
			Insertions:    commit.Insertions,
			Deletions:     commit.Deletions,
		})
	}
	s.logger.Debug("persisted commits",
		zap.String("session_id", sessionID),
		zap.String("trigger", string(trigger)),
		zap.Int("count", len(commits)))
}

// persistSessionCommit is the single write path shared by the live commit
// event (handleGitCommitCreated), the per-turn reconcile sweep
// (captureSessionCommitsSweep), and archive capture (saveArchiveCommits). It
// records writer-health counters (commit_capture_*, see
// commit_capture_metrics.go) so a trigger that silently stops firing is
// observable, and treats CreateSessionCommit reporting a duplicate
// (session_id, commit_sha) as a normal outcome, not a failure - the same
// underlying git commit is expected to be observed by more than one trigger.
func (s *Service) persistSessionCommit(ctx context.Context, sessionID string, trigger commitCaptureTrigger, commit *models.SessionCommit) {
	if s.repo == nil {
		return
	}
	recordCommitCaptureObserved(trigger)
	commit.SessionID = sessionID
	inserted, err := s.repo.CreateSessionCommit(ctx, commit)
	if err != nil {
		recordCommitCaptureFailed(trigger)
		s.logger.Warn("failed to persist session commit",
			zap.String("session_id", sessionID),
			zap.String("commit_sha", commit.CommitSHA),
			zap.String("trigger", string(trigger)),
			zap.Error(err))
		return
	}
	if inserted {
		recordCommitCaptureInserted(trigger)
	} else {
		recordCommitCaptureDuplicate(trigger)
	}
}

// PromptTask sends a follow-up prompt to a running agent for a task session.
// If planMode is true, a plan mode prefix is prepended to the prompt.
// Attachments (images) are passed through to the agent if provided.
func (s *Service) PromptTask(ctx context.Context, taskID, sessionID string, prompt string, model string, planMode bool, attachments []v1.MessageAttachment, dispatchOnly bool) (*PromptResult, error) {
	return s.promptTask(ctx, taskID, sessionID, prompt, model, planMode, attachments, dispatchOnly, launchOriginManual, promptTaskOptions{
		userInitiatedPrompt: true,
	})
}

// PromptTaskWithPromptContext delivers an accepted direct message together
// with the server-owned saved-prompt snapshot and validated entity references
// used to compose it. Recovery must not infer either value from prompt text or
// re-resolve saved-prompt definitions after admission.
func (s *Service) PromptTaskWithPromptContext(
	ctx context.Context,
	taskID, sessionID, prompt, model string,
	planMode bool,
	attachments []v1.MessageAttachment,
	promptReferenceContext string,
	promptReferencesPrepared bool,
	references []v1.EntityReference,
	dispatchOnly bool,
) (*PromptResult, error) {
	return s.promptTaskWithPromptContext(
		ctx, taskID, sessionID, prompt, model, planMode, attachments,
		promptReferenceContext, promptReferencesPrepared, references, dispatchOnly, false,
	)
}

// PromptTaskWithPromptContextAndDispatchOwnership delivers an accepted direct
// message and identifies the selected initial brief as its dispatch owner.
func (s *Service) PromptTaskWithPromptContextAndDispatchOwnership(
	ctx context.Context,
	taskID, sessionID, prompt, model string,
	planMode bool,
	attachments []v1.MessageAttachment,
	promptReferenceContext string,
	promptReferencesPrepared bool,
	references []v1.EntityReference,
	dispatchOnly bool,
	initialTaskBriefDispatchOwner bool,
) (*PromptResult, error) {
	return s.promptTaskWithPromptContext(
		ctx, taskID, sessionID, prompt, model, planMode, attachments,
		promptReferenceContext, promptReferencesPrepared, references, dispatchOnly, initialTaskBriefDispatchOwner,
	)
}

func (s *Service) promptTaskWithPromptContext(
	ctx context.Context,
	taskID, sessionID, prompt, model string,
	planMode bool,
	attachments []v1.MessageAttachment,
	promptReferenceContext string,
	promptReferencesPrepared bool,
	references []v1.EntityReference,
	dispatchOnly bool,
	initialTaskBriefDispatchOwner bool,
) (*PromptResult, error) {
	return s.promptTask(
		ctx, taskID, sessionID, prompt, model, planMode, attachments, dispatchOnly, launchOriginManual,
		promptTaskOptions{
			userInitiatedPrompt:           true,
			promptAlreadyComposed:         true,
			fallbackUsesEffectivePrompt:   true,
			promptReferenceContext:        promptReferenceContext,
			promptReferencesPrepared:      promptReferencesPrepared,
			entityReferences:              append([]v1.EntityReference(nil), references...),
			initialTaskBriefDispatchOwner: initialTaskBriefDispatchOwner,
		},
	)
}

type promptTaskOptions struct {
	internalContinuation bool
	// automaticReplay marks the transient retry owner resending its cached prompt.
	automaticReplay     bool
	userInitiatedPrompt bool
	// recoveryAction is populated only by the explicit context-continuation
	// path. It allows the already-authorized prompt to cross the recovery block
	// without reopening the ordinary launch gate.
	recoveryAction  string
	claimEntryID    string
	lifecyclePrompt bool
	afterClaim      func() error
	afterDispatch   func() error
	// beforeDispatch runs once before the final dispatch admission boundary.
	beforeDispatch func() error
	// beforeProviderAdmission revalidates policy ownership after runtime
	// preparation and immediately before the executor admits the prompt.
	beforeProviderAdmission func() error
	// afterDispatchAdmission runs once after final dispatch admission succeeds
	// and before the first provider or model-switch I/O that can carry the
	// prompt. Queue receipts use this boundary because admission can reject a
	// stale claim.
	afterDispatchAdmission func() error
	disableDispatchRetry   bool
	preservePromptContext  bool
	// reserveTurnUntilDispatch persists detached-resume ownership before agentctl
	// dispatch, while delaying the visible turn.started event until acceptance.
	reserveTurnUntilDispatch bool
	// liveExecutionFence disables lazy resume and binds dispatch to the current
	// execution and native conversation. Capacity continuation uses it because
	// completed effects cannot authorize a runtime restore.
	liveExecutionFence *promptTaskLiveExecutionFence
	// requiredLiveExecutionID pins idle-sweep queue delivery to the ready
	// execution it observed. A missing execution must leave the prompt queued.
	requiredLiveExecutionID string
	// capacityIntent selects bounded message-turn admission or an explicit
	// execution override. The zero value is bounded for ordinary message turns.
	capacityIntent            turnCapacityIntent
	promptDispatchRecovery    *models.PromptDispatchRecovery
	expectedCurrentTurnID     string
	resumeStopID              string
	requireNonterminalSession bool
	// allowRouteActionPrompt permits the prompt owned by a route action while
	// ordinary prompts remain blocked until that action releases its lock.
	allowRouteActionPrompt bool
	// continuesConversation is granted only to an explicit manual route action
	// and survives a missing-execution fallback to a fresh session start.
	continuesConversation bool
	// onAccepted runs at the agentctl acceptance boundary, before PromptTask
	// waits for the turn to finish. Automation callers use it to bind durable
	// attempt identity to the exact turn.
	onAccepted func(turnID string)
	// promptAccepted is owned by promptTask and keeps the replay cache alive
	// only when this prompt reaches provider acceptance. It is process-local
	// plumbing and is never passed to a caller.
	promptAccepted          *atomic.Bool
	expectedSessionIdentity *messagequeue.QueueSessionIdentity
	cancellationFence       *promptCancellationFence
	// configModeOverride preserves the launch-time mode for a deferred
	// workflow prompt whose raw queue content is intentionally empty.
	configModeOverride         *bool
	workflowEndpointHold       func(context.Context, string) error
	workflowEndpointHoldTurnID string
	// expectedDeliveryGeneration fences an explicitly prepared continuation to
	// the generation whose native candidate passed admission. A successor that
	// rotates the session before the durable submission is created must force
	// recovery instead of sending the snapshot to the wrong harness.
	expectedDeliveryGeneration int64
	// firstLaunchPromptContext rebuilds the trusted first-conversation Kandev
	// instructions around the effective prompt after session config/plan rules.
	firstLaunchPromptContext bool
	// preserveInitialSubmissionReplay identifies the owner dispatch that is
	// allowed to advance the pending receipt instead of retiring it as later work.
	preserveInitialSubmissionReplay bool
	retireInitialSubmissionReplay   bool
	// promptAlreadyComposed and fallbackRetryPrompt mirror the composed-prompt
	// seam autoStartStepPrompt's own ErrExecutionNotFound branch uses (see
	// fallbackFreshLaunchOnMissingExecution). When promptAlreadyComposed is
	// true, handlePromptDispatchFailure's own internal ErrExecutionNotFound
	// recovery relaunches via startCreatedSessionWithComposedPrompt
	// (fallbackRetryPrompt as its dispatch value) instead of the public
	// StartCreatedSession, so a caller that already composed the prompt itself
	// (e.g. appending a claimed step handoff) is not silently recomposed from
	// the destination step's own template.
	promptAlreadyComposed bool
	// retryPrompt overrides the prompt cached for dynamic fallback retries.
	// A fresh-start receipt uses the raw submission so a later fallback
	// composes workflow instructions exactly once.
	retryPrompt *string
	// fallbackUsesEffectivePrompt upgrades an already-composed recovery prompt
	// with the session's effective plan/config transforms before fresh launch.
	fallbackUsesEffectivePrompt bool
	// initialCreatePromptPassthrough keeps a creation-admission marker alive
	// while a transient retry creates the next turn, then rebinds it to the
	// execution admitted for that retry before provider dispatch.
	initialCreatePromptPassthrough bool
	// fallbackLaunchPrompt is the fully composed prompt for fresh-launch
	// recovery. The normal dispatch still receives the raw prompt so it can
	// apply session transforms exactly once.
	fallbackLaunchPrompt string
	fallbackRetryPrompt  string
	// promptReferenceContext is the exact expansion returned while composing
	// this workflow entry. Recovery uses it to preserve the trusted block.
	promptReferenceContext        string
	promptReferencesPrepared      bool
	entityReferences              []v1.EntityReference
	initialTaskBriefDispatchOwner bool
	// resumeAttempt keeps a compound resume-and-prompt operation under one
	// ownership record. The outer resume operation finishes it after provider
	// acceptance or the retry's terminal result.
	resumeAttempt *resumeAttempt
	// ceilingEntryBinding pins replayed workflow work to the committed route
	// and destination that admitted it.
	ceilingEntryBinding *models.CeilingWorkflowEntryBinding
	// Durable queue claims negotiate their delivery protocol immediately before
	// harness dispatch. The updater persists that choice on the exact claim so
	// a restart can reconcile the same immutable submission.
	deliveryProtocol     string
	deliverySubmissionID string
	deliveryMessageID    string
	deliveryPayloadHash  string
	deliveryClaimUpdater deliveryClaimUpdater
}

type allowRouteActionPromptClaim struct{}

type promptCancellationFence struct {
	// A completed cancellation changes the projection revision, so an unlocked
	// model switch cannot admit a prompt captured before that cancellation.
	revision uint64
}

type promptTaskLiveExecutionFence struct {
	executionID    string
	nativeID       string
	identity       [32]byte
	workflowStepID string
}

type promptDispatchOutcome struct {
	mu             sync.Mutex
	accepted       bool
	publicationErr error
	turnID         string
	onAccepted     func(executionID, turnID string)
}

func (o *promptDispatchOutcome) recordAccepted(publicationErr error) {
	if o == nil {
		return
	}
	o.mu.Lock()
	o.accepted = true
	o.publicationErr = publicationErr
	o.mu.Unlock()
}

func (o *promptDispatchOutcome) snapshot() (bool, error) {
	if o == nil {
		return false, nil
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.accepted, o.publicationErr
}

// acceptedPromptDispatchError means agentctl accepted the prompt, but durable
// publication or later transport handling failed. Detached clarification
// callers must not reopen the already-delivered answer on this error.
type acceptedPromptDispatchError struct {
	err error
}

func (e *acceptedPromptDispatchError) Error() string {
	return fmt.Sprintf("prompt accepted but post-dispatch handling failed: %v", e.err)
}

func (e *acceptedPromptDispatchError) Unwrap() error { return e.err }

func (*acceptedPromptDispatchError) DetachedResumeAccepted() bool { return true }

func wrapAcceptedPromptDispatchFailure(
	dispatchAccepted bool,
	failureErr, publicationErr error,
) error {
	if !dispatchAccepted {
		return failureErr
	}
	combined := errors.Join(failureErr, publicationErr)
	if combined == nil {
		return nil
	}
	return &acceptedPromptDispatchError{err: combined}
}

func (options promptTaskOptions) executorContext(ctx context.Context) context.Context {
	if options.preservePromptContext {
		return ctx
	}
	return context.WithoutCancel(ctx)
}

func (promptTaskOptions) failureContext(ctx context.Context) (context.Context, context.CancelFunc) {
	// Preserve a small bounded window for state rollback after either the
	// dispatch deadline or an ordinary transport request expires; otherwise a
	// cancelled caller context can leave RUNNING state behind.
	return context.WithTimeout(context.WithoutCancel(ctx), promptFailureCleanupTimeout)
}

func (s *Service) clearLowDiskResumeAfterPromptAcceptance(
	ctx context.Context,
	sessionID string,
	userInitiated bool,
) {
	if userInitiated {
		s.clearLowDiskResumeAfterUserAction(ctx, sessionID)
	}
}

// promptTask is PromptTask's implementation. Its options carry queued-dispatch
// ownership and the bounded-context exception. When options.claimEntryID is
// non-empty, this acquires sessionID's cancelInFlight guard around a second
// ownership check and the "mark the session RUNNING" step immediately before
// startTurnForSession and the (potentially long-blocking) executor.Prompt call
// below it. The worker claims the handoff before visible side effects; this
// check keeps the final session transition tied to that same ownership record.
//
// A bare (unguarded) "check the token, then separately call
// setSessionRunning" would still let two settling dispatches for the same
// session both pass their own check before either actually marks the
// session RUNNING — the exact double-dispatch this mechanism exists to
// prevent, just narrowed rather than closed. Serializing the check
// *and* the mark through the same per-session guard used for every other
// cancel/take-and-dispatch decision (see the Service.cancelInFlight field
// doc comment) makes "exactly one dispatch wins" a property of mutual
// exclusion instead of a racy read. Direct prompts release the guard after
// this fast, DB-only step. Queued prompts transfer the guard to promptTask and
// release it at provider acceptance, while lifecycle prompts hold the same
// guard until agentctl accepts the prompt. Neither path lets cancellation
// supersede a claimed queued turn in the gap before provider dispatch.
//
// Every return path *before* this step (invalid session, not promptable,
// ensureSessionRunning failure, a model switch) is covered by
// executeQueuedMessage's own deferred cleanup instead
// (clearQueuedDispatchInFlightIfCurrent), which is safe since none of them
// block on an agent turn.
func (s *Service) promptTask(ctx context.Context, taskID, sessionID string, prompt string, model string, planMode bool, attachments []v1.MessageAttachment, dispatchOnly bool, origin launchOrigin, options promptTaskOptions) (*PromptResult, error) {
	if err := s.checkStartupRoundOwnership(ctx, sessionID); err != nil {
		return nil, err
	}
	if err := s.checkSessionNotDeleting(sessionID); err != nil {
		return nil, err
	}
	if retryLaunchInContext(ctx) == nil && s.automationOwnsRetrySession(ctx, taskID, sessionID) {
		return nil, automation.ErrRetryLaunchUncertain
	}
	manualTaskID := ""
	if origin == launchOriginManual && retryLaunchInContext(ctx) == nil {
		manualTaskID = taskID
	}
	ctx = models.WithExplicitManualCreation(ctx, manualTaskID)

	// Direct prompts must own the boundary; already-reserved queue work keeps its claim.
	if s.isInitialTaskBriefDispatchPending(sessionID) &&
		!options.initialTaskBriefDispatchOwner && options.claimEntryID == "" {
		return nil, ErrInitialTaskBriefDispatchPending
	}
	if options.cancellationFence == nil {
		_, revision := s.CancellationPendingSnapshot(sessionID)
		options.cancellationFence = &promptCancellationFence{revision: revision}
	}
	s.logPromptTaskCall(taskID, sessionID, prompt, model, planMode, attachments, dispatchOnly)
	if options.ceilingEntryBinding == nil {
		options.ceilingEntryBinding = ceilingEntryBindingFromContext(ctx)
	}
	if options.ceilingEntryBinding != nil {
		ctx = withCeilingEntryBinding(ctx, options.ceilingEntryBinding)
	}
	if bindingErr := s.validateContextCeilingEntry(ctx, taskID); bindingErr != nil {
		return nil, bindingErr
	}
	// Check resume-attempt ownership before any repository read can observe a
	// compound resume's cancellation as a generic context error.
	if err := s.validatePromptTaskPreconditions(sessionID, options.resumeAttempt); err != nil {
		return nil, err
	}
	if options.recoveryAction == "" {
		if err := s.checkSessionRecoveryBlock(ctx, sessionID); err != nil {
			return nil, err
		}
	}

	session, foregroundClaim, err := s.prepareSessionAndForegroundClaimForPrompt(ctx, taskID, sessionID, options)
	if err != nil {
		return nil, err
	}

	// A fixed profile whose resource circuit is open must not receive a new
	// provider request, even into an execution that is still alive. Dynamic
	// sessions are gated by their own selection.
	var fixedAttempt *fixedAttemptClaim
	if !s.isDynamicPromptSession(session) {
		if fixedAttempt, err = s.admitFixedSessionPrompt(ctx, session); err != nil {
			s.releaseForegroundClaimOnFailure(ctx, taskID, sessionID, foregroundClaim)
			return nil, err
		}
	}
	defer fixedAttempt.finish()

	// A new message turn needs capacity even when the runtime is already warm.
	// This runs before sessionAlreadyPromptReady's early return and before cold
	// resume, so both share one admission boundary.
	turnReservation, err := s.admitPromptTaskMessageTurn(ctx, taskID, sessionID, session, options)
	if err != nil {
		if refusal, refused := messageTurnCapacityRefusalOf(err); refused {
			if deferredErr := s.disposeMessageTurnCapacityRefusal(
				ctx, taskID, sessionID, prompt, model, planMode, attachments, dispatchOnly, origin, options, refusal,
			); deferredErr != nil {
				err = deferredErr
			}
		}
		s.releaseForegroundClaimOnFailure(ctx, taskID, sessionID, foregroundClaim)
		return nil, err
	}
	if turnReservation != nil {
		defer func() {
			turnReservation.release()
			s.signalCeilingSweep()
		}()
	}

	// After a lazy backend restart the session may be WAITING_FOR_INPUT with no agent process yet.
	_, hadExecutionBeforeEnsure := s.executor.GetExecutionBySession(sessionID)
	resumedForPrompt := options.resumeAttempt != nil || !hadExecutionBeforeEnsure
	if resumer, ok := s.agentManager.(interface {
		EnsureAgentStartedTurnResumed(context.Context, string) error
	}); ok {
		if err := resumer.EnsureAgentStartedTurnResumed(ctx, sessionID); err != nil {
			s.releaseForegroundClaimOnFailure(ctx, taskID, sessionID, foregroundClaim)
			return nil, err
		}
	}
	var resumeAttempt *resumeAttempt
	var finishResumeAttempt func()
	resumePromptCtx := ctx
	switch {
	case options.requiredLiveExecutionID != "":
		if err := s.validateRequiredQueueDispatchExecution(ctx, sessionID, options.requiredLiveExecutionID); err != nil {
			s.releaseForegroundClaimOnFailure(ctx, taskID, sessionID, foregroundClaim)
			return nil, err
		}
	case options.liveExecutionFence != nil:
		if err := s.validatePromptLiveExecutionFence(ctx, taskID, sessionID, options.liveExecutionFence); err != nil {
			s.releaseForegroundClaimOnFailure(ctx, taskID, sessionID, foregroundClaim)
			return nil, err
		}
	default:
		resumeAttempt, finishResumeAttempt, resumePromptCtx, err = s.resolveAndAdmitResumeAttempt(
			ctx, taskID, sessionID, prompt, model, planMode, attachments, dispatchOnly, origin, options, session, foregroundClaim,
		)
	}
	if finishResumeAttempt != nil {
		defer finishResumeAttempt()
	}
	if err != nil {
		return nil, err
	}

	// Reload the session so executor.Prompt uses the freshly-persisted
	// AgentExecutionID, then begin the foreground dispatch on it.
	session, effectivePrompt, foregroundDispatch, err := s.beginForegroundDispatchForPrompt(
		resumePromptCtx, taskID, sessionID, prompt, planMode, session, foregroundClaim,
		options.configModeOverride,
	)
	if err != nil {
		return nil, err
	}
	if options.internalContinuation {
		effectivePrompt = prompt
	}
	if !options.preserveInitialSubmissionReplay {
		submission, found, loadErr := models.LoadInitialPromptSubmission(session.Metadata)
		if loadErr != nil {
			s.rollbackForegroundDispatchOnFailure(resumePromptCtx, taskID, sessionID, foregroundDispatch)
			return nil, fmt.Errorf("load initial submission provenance before prompt dispatch: %w", loadErr)
		}
		options.retireInitialSubmissionReplay = found &&
			submission.State == models.InitialPromptSubmissionPending
	}
	if options.firstLaunchPromptContext {
		effectivePrompt, err = s.wrapInitialSubmissionReplayPrompt(
			resumePromptCtx, taskID, sessionID, effectivePrompt, attachments, session,
			options.promptReferenceContext,
		)
		if err != nil {
			s.rollbackForegroundDispatchOnFailure(resumePromptCtx, taskID, sessionID, foregroundDispatch)
			return nil, err
		}
	}
	if options.fallbackUsesEffectivePrompt {
		options.fallbackLaunchPrompt = effectivePrompt
		options.fallbackRetryPrompt = effectivePrompt
	}
	// A queued prompt may switch or restart its provider before the normal claim
	// helper runs. The queued reservation preserves logical ownership while the
	// physical guard is released; fallback startup reacquires it at the lifecycle
	// admission callback, and an in-place switch reacquires it before the claim.
	var queuedDispatchGuard *lockedCancelInFlightGuard
	if options.claimEntryID != "" && !options.lifecyclePrompt && options.resumeAttempt == nil {
		queuedDispatchGuard = s.lockCancelInFlightGuard(sessionID)
		defer func() {
			if queuedDispatchGuard != nil {
				queuedDispatchGuard.release()
			}
		}()
		if err := s.waitForCancellationWithGuard(
			resumePromptCtx, sessionID, queuedDispatchGuard.unlock, queuedDispatchGuard.relock,
		); err != nil {
			s.rollbackForegroundDispatchOnFailure(resumePromptCtx, taskID, sessionID, foregroundDispatch)
			return nil, err
		}
	}
	runBeforeDispatch := runBeforeDispatchOnce(options.beforeDispatch)
	hasAfterClaim := options.afterClaim != nil
	runAfterClaim := runBeforeDispatchOnce(options.afterClaim)
	runAfterDispatchAdmission := runBeforeDispatchOnce(options.afterDispatchAdmission)
	runModelSwitchAfterDispatchAdmission := runBeforeDispatchOnce(func() error {
		if options.claimEntryID != "" && hasAfterClaim {
			guard := s.lockCancelInFlightGuard(sessionID)
			defer guard.release()
			if err := s.waitForCancellationWithGuard(
				resumePromptCtx, sessionID, guard.unlock, guard.relock,
			); err != nil {
				return err
			}
		}
		if err := runAfterClaim(); err != nil {
			return err
		}
		return runAfterDispatchAdmission()
	})

	// Keep the replay payload only after this provider attempt is accepted.
	// Admission and dispatch failures must not retain prompt attachments until
	// a later session event happens to replace or consume the cache.
	var promptAccepted atomic.Bool
	options.promptAccepted = &promptAccepted
	fixedAttempt.watch(&promptAccepted)
	defer func() {
		if !promptAccepted.Load() {
			s.lastTurnPrompt.Delete(sessionID)
		}
	}()

	// Cache the replay identity and acquire the model-switch guard before switching.
	modelSwitchGuard, err := s.prepareModelSwitchGuard(
		resumePromptCtx, taskID, sessionID, prompt, model, planMode, attachments, options, session,
		foregroundDispatch, resumeAttempt,
	)
	if err != nil {
		return nil, err
	}
	if modelSwitchGuard != nil {
		defer func() {
			if modelSwitchGuard != nil {
				modelSwitchGuard.release()
			}
		}()
	}
	modelSwitchAdmissionNeeded := modelSwitchRequired(session, model)
	var modelSwitchQueuedReservation *queuedDispatchReservation
	if modelSwitchAdmissionNeeded && options.claimEntryID != "" {
		reservationGuard := queuedDispatchGuard
		if reservationGuard == nil || !reservationGuard.locked {
			reservationGuard = modelSwitchGuard
		}
		var temporaryGuard *lockedCancelInFlightGuard
		if reservationGuard == nil || !reservationGuard.locked {
			temporaryGuard = s.lockCancelInFlightGuard(sessionID)
			reservationGuard = temporaryGuard
		}
		modelSwitchQueuedReservation = s.retainQueuedDispatchForInitialAdmissionLocked(
			sessionID, options.claimEntryID,
		)
		if temporaryGuard != nil {
			temporaryGuard.release()
		}
		if modelSwitchQueuedReservation == nil {
			s.rollbackForegroundDispatchOnFailure(resumePromptCtx, taskID, sessionID, foregroundDispatch)
			return nil, errQueuedDispatchSuperseded
		}
	}
	modelSwitchAdmission, acceptModelSwitchAdmission, releaseModelSwitchAdmission, releaseModelSwitchAttemptGuard := s.newModelSwitchAdmissionGate(
		options.executorContext(resumePromptCtx), taskID, sessionID, session, options, resumeAttempt,
		modelSwitchQueuedReservation,
	)
	if modelSwitchAdmissionNeeded {
		if queuedDispatchGuard != nil {
			queuedDispatchGuard.unlock()
		}
		if modelSwitchGuard != nil {
			modelSwitchGuard.unlock()
		}
	}

	switchResult, switchHandled, modelSwitchGuard, switchErr := s.resolveModelSwitchAttempt(
		resumePromptCtx, taskID, sessionID, model, effectivePrompt, attachments, session, foregroundDispatch, runBeforeDispatch,
		runModelSwitchAfterDispatchAdmission, modelSwitchAdmission, acceptModelSwitchAdmission, releaseModelSwitchAdmission,
		resumeAttempt, modelSwitchGuard, releaseModelSwitchAttemptGuard,
	)
	if switchHandled {
		if switchErr == nil {
			promptAccepted.Store(true)
		}
		return switchResult, switchErr
	}
	if modelSwitchAdmissionNeeded && queuedDispatchGuard != nil {
		if err := queuedDispatchGuard.relockWithContext(resumePromptCtx); err != nil {
			releaseModelSwitchAdmission()
			s.rollbackForegroundDispatchOnFailure(resumePromptCtx, taskID, sessionID, foregroundDispatch)
			return nil, err
		}
	}

	claimOptions := options
	claimOptions.afterClaim = runAfterClaim
	session, rollback, releaseDispatchGuard, err := s.claimAndGuardDispatch(
		resumePromptCtx, taskID, sessionID, foregroundClaim, claimOptions, foregroundDispatch, resumeAttempt,
		queuedDispatchGuard,
	)
	if err != nil {
		releaseModelSwitchAdmission()
		return nil, err
	}
	if rollback.dispatchGuard != nil {
		defer rollback.dispatchGuard.release()
	}
	// An in-place model switch may already have run afterClaim before it falls
	// through to the normal guarded claim. The one-shot wrapper preserves that
	// boundary, while restart fallback returns earlier with the reservation held.
	releaseModelSwitchAdmission()
	if releaseDispatchGuard != nil {
		// The agentctl dispatch callback is the acceptance boundary; releasing here keeps
		// terminalization exclusive with admission without holding the guard for the whole turn.
		defer releaseDispatchGuard()
	}

	return s.runPromptTurn(
		resumePromptCtx, taskID, sessionID, prompt, planMode, resumedForPrompt, attachments, dispatchOnly,
		effectivePrompt, session, rollback, options, foregroundDispatch, runBeforeDispatch,
		runAfterDispatchAdmission,
		releaseDispatchGuard, resumeAttempt,
	)
}

// runPromptTurn is promptTask's dispatch tail: it validates and runs the
// dispatch boundary, prepares the dispatch callback, invokes the executor,
// and folds the outcome into promptTask's single PromptResult/error return.
func (s *Service) runPromptTurn(
	ctx context.Context,
	taskID, sessionID, prompt string,
	planMode, resumedForPrompt bool,
	attachments []v1.MessageAttachment,
	dispatchOnly bool,
	effectivePrompt string,
	session *models.TaskSession,
	rollback promptClaimRollback,
	options promptTaskOptions,
	foregroundDispatch *foregroundDispatch,
	runBeforeDispatch func() error,
	runAfterDispatchAdmission func() error,
	releaseDispatchGuard func(),
	resumeAttempt *resumeAttempt,
) (*PromptResult, error) {
	promptCtx, session, earlyResult, err := s.validateAndRunDispatchBoundary(
		ctx, taskID, sessionID, prompt, planMode, resumedForPrompt, attachments,
		session, rollback, options, foregroundDispatch, runBeforeDispatch, runAfterDispatchAdmission, releaseDispatchGuard,
	)
	if err != nil || earlyResult != nil {
		return earlyResult, err
	}
	dispatchCtx, releaseCeilingDispatch, err := s.commitCeilingEntryDispatch(
		promptCtx, taskID, ceilingEntryBindingFromContext(promptCtx),
	)
	if err != nil {
		if releaseDispatchGuard != nil {
			releaseDispatchGuard()
		}
		return nil, s.failPromptDispatch(
			ctx, taskID, sessionID, foregroundDispatch, rollback, options, resumeAttempt, err,
		)
	}
	defer releaseCeilingDispatch()
	promptCtx = dispatchCtx
	validateAdmission := s.preparePromptAdmissionCallback(
		promptCtx, taskID, sessionID, session, rollback, options, resumeAttempt,
	)
	onDispatched, dispatchOutcome, bindErr := s.preparePromptDispatchCallback(
		promptCtx, taskID, sessionID, session, rollback, options, foregroundDispatch, releaseDispatchGuard,
		resumeAttempt,
	)
	if bindErr != nil {
		rollback, bindErr = s.holdPromptForUnattachedEndpoint(promptCtx, sessionID, rollback, options, bindErr)
		return nil, s.failPromptDispatch(ctx, taskID, sessionID, foregroundDispatch, rollback, options, resumeAttempt, bindErr)
	}
	activityExecutionID, _ := s.agentManager.GetExecutionIDForSession(promptCtx, sessionID)
	var (
		protocol    string
		deliveryErr error
	)
	if options.requiredLiveExecutionID != "" && activityExecutionID != options.requiredLiveExecutionID {
		deliveryErr = ErrResumeAttemptCancelled
	} else {
		protocol, deliveryErr = s.resolveDeliveryProtocol(
			promptCtx, sessionID, activityExecutionID, options.deliveryProtocol,
		)
	}
	if deliveryErr != nil {
		if releaseDispatchGuard != nil {
			releaseDispatchGuard()
		}
		s.rollbackForegroundDispatchOnFailure(ctx, taskID, sessionID, foregroundDispatch)
		s.rollbackPromptClaimAfterAdmissionFailure(ctx, taskID, sessionID, rollback)
		return nil, deliveryErr
	}
	options.deliveryProtocol = protocol
	var submissionID string
	if protocol == messagequeue.DeliveryProtocolV1 {
		if options.deliverySubmissionID == "" {
			options.deliverySubmissionID = "internal:" + uuid.NewString()
		}
		submissionID = normalizeDeliverySubmissionID(options.deliverySubmissionID)
	}
	result, delivery, execErr := s.dispatchPreparedPrompt(
		promptCtx, taskID, session, activityExecutionID, effectivePrompt, attachments,
		dispatchOnly, options, submissionID, validateAdmission, onDispatched,
		rollback.dispatchGuard,
	)
	return s.finishPromptExecutorDispatch(
		ctx, taskID, sessionID, prompt, planMode, resumedForPrompt, attachments,
		rollback, options, foregroundDispatch, releaseDispatchGuard, result, execErr, dispatchOutcome, resumeAttempt, delivery,
	)
}

func (s *Service) preparePromptAdmissionCallback(
	ctx context.Context,
	taskID, sessionID string,
	session *models.TaskSession,
	rollback promptClaimRollback,
	options promptTaskOptions,
	resumeAttempt *resumeAttempt,
) func() error {
	guard := rollback.dispatchGuard
	if guard == nil && options.liveExecutionFence == nil && options.requiredLiveExecutionID == "" &&
		options.beforeProviderAdmission == nil &&
		!options.retireInitialSubmissionReplay {
		return nil
	}
	// Prompt preparation may synchronously publish stream events, so it runs
	// without the session guard. The returned callback reacquires that guard
	// immediately before provider admission and revalidates ownership.
	if guard != nil {
		guard.unlock()
	}
	return func() error {
		if guard != nil {
			if err := guard.relockWithContext(ctx); err != nil {
				return markPromptAdmissionRejected(err)
			}
		}
		if guard != nil {
			if err := s.validatePromptDispatchOwnership(
				ctx, taskID, sessionID, session, rollback, options, resumeAttempt,
			); err != nil {
				guard.unlock()
				return markPromptAdmissionRejected(err)
			}
		}
		if options.liveExecutionFence != nil {
			if err := s.validatePromptLiveExecutionFence(ctx, taskID, sessionID, options.liveExecutionFence); err != nil {
				if guard != nil {
					guard.unlock()
				}
				return markPromptAdmissionRejected(err)
			}
		}
		if options.requiredLiveExecutionID != "" {
			if err := s.validateRequiredQueueDispatchExecution(ctx, sessionID, options.requiredLiveExecutionID); err != nil {
				if guard != nil {
					guard.unlock()
				}
				return markPromptAdmissionRejected(err)
			}
		}
		if options.retireInitialSubmissionReplay {
			executionID := session.AgentExecutionID
			if resumeAttempt != nil && resumeAttempt.execution() != "" {
				executionID = resumeAttempt.execution()
			}
			if err := s.beginInitialSubmissionReplayRetirement(
				ctx, sessionID, executionID, rollback.turnID,
			); err != nil {
				if guard != nil {
					guard.unlock()
				}
				return markPromptAdmissionRejected(err)
			}
		}
		if options.beforeProviderAdmission != nil {
			if err := options.beforeProviderAdmission(); err != nil {
				if guard != nil {
					guard.unlock()
				}
				return markPromptAdmissionRejected(err)
			}
		}
		return nil
	}
}

// resolveResumeAttempt returns the requested resume attempt unchanged when
// the caller already holds one (options.resumeAttempt, a compound resume's
// own cancellable attempt), or acquires a fresh one via
// ensureSessionRunningWithAttempt otherwise. owns reports whether promptTask
// itself is responsible for finishing the returned attempt.
func (s *Service) resolveResumeAttempt(
	ctx context.Context,
	sessionID string,
	session *models.TaskSession,
	origin launchOrigin,
	requested *resumeAttempt,
) (attempt *resumeAttempt, owns bool, err error) {
	if requested != nil {
		return requested, false, nil
	}
	attempt, err = s.ensureSessionRunningWithAttempt(ctx, sessionID, session, origin)
	return attempt, attempt != nil, err
}

// resolveAndAdmitResumeAttempt resolves promptTask's resume attempt and admits
// it in one step, returning a finish func for the caller to defer (nil when
// promptTask does not own the attempt) instead of deferring it here, since a
// defer inside this helper would fire when this helper returns rather than
// when promptTask itself does.
func (s *Service) resolveAndAdmitResumeAttempt(
	ctx context.Context,
	taskID, sessionID, prompt, model string,
	planMode bool,
	attachments []v1.MessageAttachment,
	dispatchOnly bool,
	origin launchOrigin,
	options promptTaskOptions,
	session *models.TaskSession,
	foregroundClaim *foregroundClaim,
) (resumeAttempt *resumeAttempt, finish func(), resumePromptCtx context.Context, err error) {
	resumeAttempt, owns, err := s.resolveResumeAttempt(ctx, sessionID, session, origin, options.resumeAttempt)
	if resumeAttempt != nil && owns {
		finish = func() { resumeAttempt.finish(s.resumeAttemptStore()) }
	}
	resumePromptCtx, err = s.admitResumeAttemptForPrompt(
		ctx, taskID, sessionID, prompt, model, planMode, attachments, dispatchOnly, options,
		foregroundClaim, resumeAttempt, err,
	)
	return resumeAttempt, finish, resumePromptCtx, err
}

// runBeforeDispatchOnce wraps a caller-supplied pre-dispatch hook so it runs
// at most once: nil beforeDispatch is a no-op, and a successful call clears
// the hook so a later retry within the same promptTask attempt does not run
// it again.
func runBeforeDispatchOnce(beforeDispatch func() error) func() error {
	return func() error {
		if beforeDispatch == nil {
			return nil
		}
		if err := beforeDispatch(); err != nil {
			return err
		}
		beforeDispatch = nil
		return nil
	}
}

// resolveModelSwitchAttempt runs attemptModelSwitchForPrompt and folds its
// three-way outcome (not handled / handled-but-resume-attempt-lost /
// handled) together with modelSwitchGuard's release into promptTask's single
// remaining decision: whether to return switchResult/switchErr immediately.
// The returned modelSwitchGuard reflects the same release-then-nil update
// promptTask's own deferred cleanup closure observes, since Go closures
// capture the reassigned variable, not a snapshot of it.
func (s *Service) resolveModelSwitchAttempt(
	ctx context.Context,
	taskID, sessionID, model, effectivePrompt string, attachments []v1.MessageAttachment,
	session *models.TaskSession,
	foregroundDispatch *foregroundDispatch,
	runBeforeDispatch func() error,
	runAfterDispatchAdmission func() error,
	modelSwitchBeforeAdmission func(string) error,
	acceptModelSwitchAdmission func(),
	releaseModelSwitchAdmission func(),
	resumeAttempt *resumeAttempt,
	modelSwitchGuard *lockedCancelInFlightGuard,
	releaseModelSwitchAttemptGuard func(),
) (switchResult *PromptResult, handled bool, remainingGuard *lockedCancelInFlightGuard, switchErr error) {
	result, handledSwitch, attemptErr := s.attemptModelSwitchForPromptWithAdmission(
		ctx, taskID, sessionID, model, effectivePrompt, attachments, session, foregroundDispatch, runBeforeDispatch,
		runAfterDispatchAdmission, modelSwitchBeforeAdmission, acceptModelSwitchAdmission,
		releaseModelSwitchAdmission, resumeAttempt, releaseModelSwitchAttemptGuard,
	)
	if !handledSwitch {
		if modelSwitchGuard != nil {
			modelSwitchGuard.release()
			modelSwitchGuard = nil
		}
		return nil, false, modelSwitchGuard, nil
	}
	if resumeErr := s.validateResumeAttempt(resumeAttempt); resumeErr != nil {
		s.cleanupCancelledResumeAttempt(resumeAttempt)
		if releaseModelSwitchAdmission != nil {
			releaseModelSwitchAdmission()
		}
		return nil, true, modelSwitchGuard, resumeErr
	}
	if modelSwitchGuard != nil {
		modelSwitchGuard.release()
		modelSwitchGuard = nil
	}
	return result, true, modelSwitchGuard, attemptErr
}

// acquireModelSwitchGuard locks the resume attempt's admission guard for a
// prompt that both resumes a session and switches its model, when both
// conditions apply. It returns (nil, nil) when no guard is needed.
func (s *Service) acquireModelSwitchGuard(
	ctx context.Context,
	taskID, sessionID string,
	foregroundDispatch *foregroundDispatch,
	requiresModelSwitch bool,
	resumeAttempt *resumeAttempt,
) (*lockedCancelInFlightGuard, error) {
	if !requiresModelSwitch || resumeAttempt == nil {
		return nil, nil
	}
	guard, err := s.lockResumeAttemptAdmission(ctx, sessionID, resumeAttempt)
	if err != nil {
		s.cleanupCancelledResumeAttempt(resumeAttempt)
		s.rollbackForegroundDispatchOnFailure(ctx, taskID, sessionID, foregroundDispatch)
		return nil, err
	}
	return guard, nil
}

// prepareModelSwitchGuard caches and reserves the replay identity for the turn,
// then acquires the model-switch admission guard, if one is needed, in one
// step. Both must happen before any model-switch attempt.
func (s *Service) prepareModelSwitchGuard(
	ctx context.Context,
	taskID, sessionID, prompt, model string,
	planMode bool,
	attachments []v1.MessageAttachment,
	options promptTaskOptions,
	session *models.TaskSession,
	foregroundDispatch *foregroundDispatch,
	resumeAttempt *resumeAttempt,
) (*lockedCancelInFlightGuard, error) {
	if !options.internalContinuation {
		retryPrompt := prompt
		if options.retryPrompt != nil {
			retryPrompt = *options.retryPrompt
		}
		s.rememberTurnPromptWithAccepted(
			sessionID, retryPrompt, model, planMode, attachments,
			options.deliveryMessageID, options.onAccepted, session.IsAdHoc(),
		)
	}
	requiresModelSwitch := modelSwitchRequired(session, model)
	return s.acquireModelSwitchGuard(ctx, taskID, sessionID, foregroundDispatch, requiresModelSwitch, resumeAttempt)
}

// admitResumeAttemptForPrompt resolves promptTask's resume-scoped context and
// validates the resume attempt both before and after handling ensureErr (the
// error from ensureSessionRunningWithAttempt), so a cancellation landing in
// either window is caught rather than only the one checked first. ensureErr,
// when non-nil, is classified via classifyEnsureSessionRunningFailureForPrompt.
func (s *Service) admitResumeAttemptForPrompt(
	ctx context.Context,
	taskID, sessionID string,
	prompt, model string,
	planMode bool,
	attachments []v1.MessageAttachment,
	dispatchOnly bool,
	options promptTaskOptions,
	foregroundClaim *foregroundClaim,
	resumeAttempt *resumeAttempt,
	ensureErr error,
) (context.Context, error) {
	resumePromptCtx := ctx
	if resumeAttempt != nil {
		resumePromptCtx = cancellableResumeContext(resumeAttempt)
		if err := s.failPromptOnResumeAttempt(resumePromptCtx, taskID, sessionID, foregroundClaim, resumeAttempt); err != nil {
			return resumePromptCtx, err
		}
	}
	if ensureErr != nil {
		s.releaseForegroundClaimOnFailure(resumePromptCtx, taskID, sessionID, foregroundClaim)
		return resumePromptCtx, s.classifyEnsureSessionRunningFailureForPrompt(
			ctx, taskID, sessionID, prompt, model, planMode, attachments, dispatchOnly, options, ensureErr,
		)
	}
	if err := s.failPromptOnResumeAttempt(resumePromptCtx, taskID, sessionID, foregroundClaim, resumeAttempt); err != nil {
		return resumePromptCtx, err
	}
	return resumePromptCtx, nil
}

// acquireResumeAttemptDispatchGuard is promptTask's post-claim resume-attempt
// guard step. When existingReleaseDispatchGuard is nil (claimDispatchAndAcquireGuard
// did not already acquire one), it locks the resume attempt's admission guard
// and returns the new release func for the caller to defer; a non-nil
// existingReleaseDispatchGuard is already deferred by the caller, so this only
// re-validates the attempt and returns (nil, nil) on either success or a nil
// resumeAttempt.
func (s *Service) acquireResumeAttemptDispatchGuard(
	ctx context.Context,
	taskID, sessionID string,
	foregroundDispatch *foregroundDispatch,
	rollback promptClaimRollback,
	options promptTaskOptions,
	resumeAttempt *resumeAttempt,
	existingReleaseDispatchGuard func(),
) (*lockedCancelInFlightGuard, error) {
	if resumeAttempt == nil {
		return nil, nil
	}
	if existingReleaseDispatchGuard != nil {
		if err := s.validateResumeAttempt(resumeAttempt); err != nil {
			return nil, s.failPromptDispatch(ctx, taskID, sessionID, foregroundDispatch, rollback, options, resumeAttempt, err)
		}
		return nil, nil
	}
	guard, err := s.lockResumeAttemptAdmission(ctx, sessionID, resumeAttempt)
	if err != nil {
		return nil, s.failPromptDispatch(ctx, taskID, sessionID, foregroundDispatch, rollback, options, resumeAttempt, err)
	}
	return guard, nil
}

// failPromptOnResumeAttempt returns the resume attempt's validation error, if
// any, after releasing the foreground claim and cleaning up the cancelled
// attempt. promptTask's early admission checks all share this cleanup.
func (s *Service) failPromptOnResumeAttempt(
	ctx context.Context,
	taskID, sessionID string,
	foregroundClaim *foregroundClaim,
	resumeAttempt *resumeAttempt,
) error {
	if err := s.validateResumeAttempt(resumeAttempt); err != nil {
		s.cleanupCancelledResumeAttempt(resumeAttempt)
		s.releaseForegroundClaimOnFailure(ctx, taskID, sessionID, foregroundClaim)
		return err
	}
	return nil
}

// failPromptDispatch cleans up a resume attempt that failed after dispatch
// admission began, rolling back both the foreground dispatch claim and the
// prompt claim under a bounded failure context, and returns err unchanged so
// callers can return it directly.
func (s *Service) failPromptDispatch(
	ctx context.Context,
	taskID, sessionID string,
	foregroundDispatch *foregroundDispatch,
	rollback promptClaimRollback,
	options promptTaskOptions,
	resumeAttempt *resumeAttempt,
	err error,
) error {
	s.cleanupCancelledResumeAttempt(resumeAttempt)
	failureCtx, cancel := options.failureContext(ctx)
	defer cancel()
	s.rollbackForegroundDispatchOnFailure(failureCtx, taskID, sessionID, foregroundDispatch)
	s.rollbackPromptClaim(failureCtx, taskID, sessionID, rollback)
	return err
}

// finishPromptExecutorDispatch is promptTask's tail: it turns
// executor.PromptWithDispatchCallback's outcome, plus whatever onDispatched
// recorded via dispatchOutcome, into the one PromptResult/error pair promptTask
// returns.
func (s *Service) finishPromptExecutorDispatch(
	ctx context.Context, taskID, sessionID, prompt string, planMode, resumedForPrompt bool,
	attachments []v1.MessageAttachment, rollback promptClaimRollback, options promptTaskOptions,
	foregroundDispatch *foregroundDispatch, releaseDispatchGuard func(),
	result *executor.PromptResult, execErr error, dispatchOutcome *promptDispatchOutcome,
	resumeAttempt *resumeAttempt, delivery *agentDeliverySubmissionRuntime,
) (*PromptResult, error) {
	dispatchAccepted, publicationErr := dispatchOutcome.snapshot()
	rollback.dispatchAccepted = dispatchAccepted
	if options.retireInitialSubmissionReplay && !dispatchAccepted {
		restoreCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), promptFailureCleanupTimeout)
		if err := s.restoreInitialSubmissionReplayAfterRejectedPrompt(
			restoreCtx, sessionID, rollback.turnID,
		); err != nil {
			s.logger.Warn("failed to restore original task submission after rejected prompt",
				zap.String("session_id", sessionID), zap.Error(err))
		}
		cancel()
	}
	if dispatchAccepted && options.promptAccepted != nil {
		options.promptAccepted.Store(true)
	}
	if execErr != nil {
		execErr = s.persistRuntimeReplacementRecoveryBlock(ctx, sessionID, delivery, execErr)
		execErr = s.settlePromptDispatchError(context.WithoutCancel(ctx), sessionID, delivery, dispatchAccepted, execErr)
		// Missing-execution recovery reacquires the cancel guard while it resets
		// the session. Release dispatch admission before entering that path.
		if releaseDispatchGuard != nil {
			releaseDispatchGuard()
		}
		if resumeErr := s.validateResumeAttempt(resumeAttempt); resumeErr != nil {
			s.cleanupCancelledResumeAttempt(resumeAttempt)
			failureCtx, cancel := options.failureContext(ctx)
			defer cancel()
			s.rollbackForegroundDispatchOnFailure(failureCtx, taskID, sessionID, foregroundDispatch)
			s.rollbackPromptClaim(failureCtx, taskID, sessionID, rollback)
			return nil, resumeErr
		}
		return s.finishPromptDispatchFailure(
			ctx, taskID, sessionID, prompt, planMode, resumedForPrompt, attachments,
			rollback, options, execErr, foregroundDispatch, dispatchAccepted, publicationErr,
		)
	}
	if resumeErr := s.validateResumeAttempt(resumeAttempt); resumeErr != nil {
		s.cleanupCancelledResumeAttempt(resumeAttempt)
		failureCtx, cancel := options.failureContext(ctx)
		defer cancel()
		s.rollbackForegroundDispatchOnFailure(failureCtx, taskID, sessionID, foregroundDispatch)
		s.rollbackPromptClaim(failureCtx, taskID, sessionID, rollback)
		return nil, resumeErr
	}
	if publicationErr != nil {
		if delivery != nil {
			unknownErr := delivery.markInterrupted(
				context.WithoutCancel(ctx), "prompt_publication_failed",
			)
			recoveryErr := s.deliveryRecoveryError(
				context.WithoutCancel(ctx), sessionID, "unknown_prompt_outcome", delivery,
			)
			return nil, &acceptedPromptDispatchError{
				err: errors.Join(publicationErr, unknownErr, recoveryErr),
			}
		}
		return nil, &acceptedPromptDispatchError{err: publicationErr}
	}
	if delivery != nil {
		// A foreground handoff releases the prompt without a terminal delivery
		// event. Keep the submission dispatching so the real terminal event
		// settles its exact submission. A terminal that already projected
		// before this return keeps its authoritative outcome.
		if result.StopReason != streams.EventTypeForegroundIdle {
			if completionErr := delivery.markCompleted(context.WithoutCancel(ctx)); completionErr != nil {
				recoveryErr := s.deliveryRecoveryError(
					context.WithoutCancel(ctx), sessionID, "backend_delivery_completion_failed", delivery,
				)
				return &PromptResult{
						StopReason: result.StopReason, AgentMessage: result.AgentMessage, TurnID: rollback.turnID,
					}, &acceptedPromptDispatchError{
						err: errors.Join(completionErr, recoveryErr),
					}
			}
		}
	}
	return &PromptResult{StopReason: result.StopReason, AgentMessage: result.AgentMessage, TurnID: rollback.turnID}, nil
}

func (s *Service) persistRuntimeReplacementRecoveryBlock(
	ctx context.Context,
	sessionID string,
	delivery *agentDeliverySubmissionRuntime,
	err error,
) error {
	if err == nil || delivery != nil {
		return err
	}
	var restoreRequired *lifecycle.RestoreRequiredError
	if !errors.As(err, &restoreRequired) {
		return err
	}
	recoveryErr := s.deliveryRecoveryError(
		context.WithoutCancel(ctx), sessionID, restoreRequired.RecoveryReason(),
	)
	return errors.Join(err, recoveryErr)
}

// validateAndRunDispatchBoundary resolves promptTask's queued-dispatch
// identity check, pre-admission hook, and post-admission hook — the checks
// that must all pass immediately before the executor call — rolling back the
// foreground dispatch and prompt claim on either failure. Only bounded-ack
// callers preserve request context past this point; ordinary prompts can take
// minutes, so the executor context is resolved here and threaded back out.
func (s *Service) validateAndRunDispatchBoundary(
	ctx context.Context, taskID, sessionID, prompt string, planMode, resumedForPrompt bool,
	attachments []v1.MessageAttachment, session *models.TaskSession, rollback promptClaimRollback,
	options promptTaskOptions, foregroundDispatch *foregroundDispatch, runBeforeDispatch func() error,
	runAfterDispatchAdmission func() error,
	releaseDispatchGuard func(),
) (promptCtx context.Context, resolvedSession *models.TaskSession, earlyResult *PromptResult, err error) {
	promptCtx = options.executorContext(ctx)
	session, identityValidationErr := s.validateQueuedPromptDispatch(
		promptCtx, rollback.sessionIdentity, taskID, sessionID, session,
	)
	if identityValidationErr != nil {
		// Missing-execution recovery reacquires the session cancellation guard.
		// Release the transferred queued-dispatch guard before entering that
		// recovery path, while retaining it through successful provider admission.
		if releaseDispatchGuard != nil {
			releaseDispatchGuard()
		}
		result, err := s.finishPromptDispatchFailure(
			ctx, taskID, sessionID, prompt, planMode, resumedForPrompt, attachments,
			rollback, options, identityValidationErr, foregroundDispatch, false, nil,
		)
		return promptCtx, nil, result, err
	}
	if bindingErr := s.validateContextCeilingEntry(promptCtx, taskID); bindingErr != nil {
		if releaseDispatchGuard != nil {
			releaseDispatchGuard()
		}
		failureCtx, cancel := options.failureContext(ctx)
		defer cancel()
		s.rollbackForegroundDispatchOnFailure(failureCtx, taskID, sessionID, foregroundDispatch)
		s.rollbackPromptClaim(failureCtx, taskID, sessionID, rollback)
		return promptCtx, nil, nil, bindingErr
	}
	boundaryErr := runBeforeDispatch()
	if boundaryErr == nil {
		// Failures after the delivery boundary but before the executor call
		// provably sent nothing.
		boundaryErr = lifecycle.MarkPromptNotDispatched(s.admitCeilingDispatch(promptCtx, taskID))
	}
	if boundaryErr == nil {
		boundaryErr = lifecycle.MarkPromptNotDispatched(runAfterDispatchAdmission())
	}
	if boundaryErr != nil {
		if releaseDispatchGuard != nil {
			releaseDispatchGuard()
		}
		failureCtx, cancel := options.failureContext(ctx)
		defer cancel()
		s.rollbackForegroundDispatchOnFailure(failureCtx, taskID, sessionID, foregroundDispatch)
		s.rollbackPromptClaim(failureCtx, taskID, sessionID, rollback)
		return promptCtx, nil, nil, boundaryErr
	}
	return promptCtx, session, nil, nil
}

// preparePromptDispatchCallback binds the turn, arms the interactive-prompt
// attempt evidence, and builds the onDispatched callback executor.
// PromptWithDispatchCallback invokes once agentctl accepts the prompt. For a
// resumed turn, ownership transfer wraps the durable afterDispatch hook and
// identity publication; the nonterminal dispatch guard releases last.
func (s *Service) preparePromptDispatchCallback(
	promptCtx context.Context, taskID, sessionID string, session *models.TaskSession,
	rollback promptClaimRollback, options promptTaskOptions, foregroundDispatch *foregroundDispatch,
	releaseDispatchGuard func(),
	resumeAttempt *resumeAttempt,
) (onDispatched func(), dispatchOutcome *promptDispatchOutcome, err error) {
	if !options.internalContinuation && !options.automaticReplay {
		s.retireContinuationForHumanDispatch(sessionID, true)
	}
	if err := s.bindPromptTurnID(promptCtx, session, rollback.turnID); err != nil {
		var unattached *lifecycle.WorkflowEndpointUnattachedError
		if !errors.As(err, &unattached) || options.workflowEndpointHold != nil {
			return nil, nil, err
		}
		if err := s.recordUnattachedWorkflowEndpoint(promptCtx, sessionID, rollback.turnID, unattached.Reason); err != nil {
			return nil, nil, err
		}
	}
	s.bindFixedProfileAttempt(sessionID, rollback.turnID)
	s.beginInteractivePromptAttempt(
		promptCtx,
		sessionID,
		session.AgentExecutionID,
		s.isDynamicPromptSession(session),
	)
	var acceptedExecutionID string
	dispatchOutcome, acceptedExecutionID = s.preparePromptDispatchAcceptance(
		promptCtx, taskID, sessionID, session, rollback, options, resumeAttempt,
	)
	onDispatched = s.promptDispatchCallbackForIdentity(
		promptCtx, taskID, sessionID, rollback.sessionIdentity,
		acceptedExecutionID, rollback.reservedTurn, foregroundDispatch, dispatchOutcome,
	)
	if options.afterDispatch != nil {
		originalOnDispatched := onDispatched
		onDispatched = func() {
			durableOutcomeErr := options.afterDispatch()
			originalOnDispatched()
			_, publicationErr := dispatchOutcome.snapshot()
			dispatchOutcome.recordAccepted(errors.Join(durableOutcomeErr, publicationErr))
		}
	}
	if resumeAttempt != nil {
		originalOnDispatched := onDispatched
		onDispatched = func() {
			// Transfer startup ownership before any durable post-acceptance hook
			// or identity publication can fail and before the dispatch guard releases.
			s.acceptResumeAttemptAtPromptAcceptance(acceptedExecutionID, resumeAttempt)
			originalOnDispatched()
		}
	}
	if releaseDispatchGuard != nil {
		originalOnDispatched := onDispatched
		onDispatched = func() {
			originalOnDispatched()
			// Keep the cancellation guard through the complete acceptance
			// callback. The callback binds the accepted turn and publishes its
			// durable ownership; releasing first would let CancelAgent settle
			// the session between provider acceptance and those mutations.
			releaseDispatchGuard()
		}
	}
	return onDispatched, dispatchOutcome, nil
}

func (s *Service) preparePromptDispatchAcceptance(
	ctx context.Context,
	taskID, sessionID string,
	session *models.TaskSession,
	rollback promptClaimRollback,
	options promptTaskOptions,
	resumeAttempt *resumeAttempt,
) (*promptDispatchOutcome, string) {
	outcome := &promptDispatchOutcome{turnID: rollback.turnID}
	heldRevision := wakeupHoldRevision(session)
	acceptedExecutionID := session.AgentExecutionID
	if resumeAttempt != nil && resumeAttempt.execution() != "" {
		acceptedExecutionID = resumeAttempt.execution()
	}
	acceptedAttemptID := rollback.turnID
	if resumeAttempt != nil {
		acceptedAttemptID = resumeAttempt.identity()
	}
	interruptionSnapshot := s.captureInterruptedTaskWarning(
		ctx, taskID, session, acceptedExecutionID, acceptedAttemptID, rollback.turnID,
	)
	if !options.userInitiatedPrompt && options.onAccepted == nil && !interruptionSnapshot.captured &&
		!options.retireInitialSubmissionReplay && options.promptAccepted == nil && heldRevision == "" &&
		options.resumeStopID == "" {
		return outcome, acceptedExecutionID
	}
	outcome.onAccepted = func(executionID, turnID string) {
		if options.userInitiatedPrompt {
			s.refreshCommands(context.WithoutCancel(ctx), sessionID, "manual")
		}
		s.clearLowDiskResumeAfterPromptAcceptance(
			context.WithoutCancel(ctx), sessionID, options.userInitiatedPrompt,
		)
		if options.resumeStopID != "" {
			s.resumeAutoRunAfterStopOnAccept(context.WithoutCancel(ctx), sessionID, options.resumeStopID)
		}
		if heldRevision != "" {
			releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), promptFailureCleanupTimeout)
			s.releaseWakeupHoldAfterPromptAccepted(releaseCtx, sessionID, heldRevision)
			cancel()
		}
		if options.onAccepted != nil {
			options.onAccepted(turnID)
		}
		if interruptionSnapshot.captured {
			s.resolveInterruptedTaskWarningAfterPromptAcceptance(
				ctx, interruptionSnapshot, executionID, acceptedAttemptID, turnID,
			)
		}
		if options.retireInitialSubmissionReplay {
			retireCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			if err := s.blockInitialSubmissionReplayForOtherPrompt(
				retireCtx, sessionID, executionID, turnID,
			); err != nil {
				s.logger.Warn("failed to retire original task submission after later prompt acceptance",
					zap.String("session_id", sessionID), zap.Error(err))
			}
		}
		if options.promptAccepted != nil {
			options.promptAccepted.Store(true)
		}
	}
	return outcome, acceptedExecutionID
}

func (s *Service) acceptResumeAttemptAtPromptAcceptance(
	expectedExecutionID string,
	attempt *resumeAttempt,
) bool {
	if attempt == nil {
		return false
	}
	if expectedExecutionID == "" {
		expectedExecutionID = attempt.execution()
	}
	if expectedExecutionID == "" {
		return false
	}
	// Provider acceptance is the irreversible boundary for startup teardown.
	// Use the execution admitted before the provider call; stale-incarnation
	// publication remains separately fenced by promptDispatchCallbackForIdentity.
	return s.resumeAttemptStore().accept(attempt, expectedExecutionID)
}

func (s *Service) finishPromptDispatchFailure(
	ctx context.Context,
	taskID, sessionID, prompt string,
	planMode, resumedForPrompt bool,
	attachments []v1.MessageAttachment,
	rollback promptClaimRollback,
	options promptTaskOptions,
	promptErr error,
	foregroundDispatch *foregroundDispatch,
	dispatchAccepted bool,
	publicationErr error,
) (*PromptResult, error) {
	failureCtx, cancel := options.failureContext(ctx)
	defer cancel()
	s.rollbackForegroundDispatchOnFailure(failureCtx, taskID, sessionID, foregroundDispatch)
	if dispatchAccepted && rollback.reservedTurn != nil {
		// Agentctl acceptance made the turn authoritative. A later completion
		// error may reconcile session state, but must not delete this turn.
		rollback.reservedTurnAccepted = true
	}
	failureResult, failureErr := s.handlePromptDispatchFailure(
		failureCtx, taskID, sessionID, prompt, planMode, resumedForPrompt && !options.disableDispatchRetry,
		attachments, rollback, options.lifecyclePrompt || options.internalContinuation, dispatchAccepted, promptErr,
		options.promptAlreadyComposed, options.fallbackLaunchPrompt, options.fallbackRetryPrompt,
		options.promptReferenceContext, options.promptReferencesPrepared, options.entityReferences,
		options.resumeAttempt != nil, options.continuesConversation,
	)
	return failureResult, wrapAcceptedPromptDispatchFailure(
		dispatchAccepted,
		failureErr,
		publicationErr,
	)
}

func (s *Service) reloadPromptSession(
	ctx context.Context,
	sessionID string,
	fallback *models.TaskSession,
) *models.TaskSession {
	reloaded, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || reloaded == nil {
		return fallback
	}
	return reloaded
}

// beginForegroundDispatchForPrompt reloads the session after ensureSessionRunning
// (so executor.Prompt uses the freshly-persisted AgentExecutionID rather than a
// pointer staled by a concurrent write), re-applies config/plan-mode prompt
// transforms against the reloaded session, and begins the foreground dispatch.
// It releases the foreground claim itself on the "already in flight" failure,
// mirroring what promptTask's own failure paths do elsewhere.
func (s *Service) beginForegroundDispatchForPrompt(
	ctx context.Context,
	taskID, sessionID, prompt string,
	planMode bool,
	session *models.TaskSession,
	foregroundClaim *foregroundClaim,
	configModeOverride *bool,
) (*models.TaskSession, string, *foregroundDispatch, error) {
	session = s.reloadPromptSession(ctx, sessionID, session)
	effectivePrompt := s.effectivePromptForSessionWithConfigMode(
		sessionID, prompt, planMode, session, configModeOverride,
	)
	activityExecutionID, _ := s.agentManager.GetExecutionIDForSession(ctx, sessionID)
	foregroundDispatch := s.beginForegroundDispatch(sessionID, foregroundClaim, activityExecutionID)
	if foregroundDispatch == nil {
		s.releaseForegroundClaimOnFailure(ctx, taskID, sessionID, foregroundClaim)
		return nil, "", nil, fmt.Errorf("%w, please wait for completion", ErrAgentPromptInProgress)
	}
	return session, effectivePrompt, foregroundDispatch, nil
}

func (s *Service) bindPromptTurnID(ctx context.Context, session *models.TaskSession, turnID string) error {
	setter, ok := s.agentManager.(executor.PromptTurnIDSetter)
	if turnID == "" || session == nil || !ok {
		return nil
	}
	if err := setter.SetPromptTurnID(ctx, session.AgentExecutionID, turnID); err != nil {
		return fmt.Errorf("bind prompt turn before dispatch: %w", err)
	}
	if s.turnService == nil {
		return nil
	}
	turn, err := s.turnService.GetTurn(ctx, turnID)
	if err != nil {
		return fmt.Errorf("load prompt turn before dispatch: %w", err)
	}
	if err := s.bindWorkflowInvocationCommittingIdentity(ctx, session, turn); err != nil {
		return fmt.Errorf("bind workflow invocation endpoint: %w", err)
	}
	return nil
}

func (s *Service) validatePromptTaskStart(sessionID string) error {
	if sessionID == "" {
		return fmt.Errorf("session_id is required")
	}
	if s.isSessionResetInProgress(sessionID) {
		return ErrSessionResetInProgress
	}
	return nil
}

// validatePromptTaskPreconditions checks session/reset state, resume ownership,
// and runtime availability before admission. A lost resume race keeps its typed
// error even when the attempt context is already cancelled.
func (s *Service) validatePromptTaskPreconditions(sessionID string, resumeAttempt *resumeAttempt) error {
	if err := s.validatePromptTaskStart(sessionID); err != nil {
		return err
	}
	if err := s.validateResumeAttempt(resumeAttempt); err != nil {
		return err
	}
	if s.executor == nil {
		return errors.New("prompt: executor is not configured")
	}
	return nil
}

func (s *Service) logPromptTaskCall(
	taskID, sessionID, prompt, model string,
	planMode bool,
	attachments []v1.MessageAttachment,
	dispatchOnly bool,
) {
	s.logger.Debug("PromptTask called",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID),
		zap.Int("prompt_length", len(prompt)),
		zap.String("requested_model", model),
		zap.Bool("plan_mode", planMode),
		zap.Int("attachments_count", len(attachments)),
		zap.Bool("dispatch_only", dispatchOnly))
}

func (s *Service) loadPromptableSession(ctx context.Context, taskID, sessionID string) (*models.TaskSession, error) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get session: %w", err)
	}
	if promptErr := s.checkSessionPromptable(taskID, sessionID, session.State); promptErr != nil {
		if !errors.Is(promptErr, ErrSessionNotPromptable) || session.State != models.TaskSessionStateStarting {
			return nil, promptErr
		}
		return s.waitForSessionPromptable(ctx, taskID, sessionID)
	}
	return session, nil
}

// prepareSessionAndForegroundClaimForPrompt resolves promptTask's session (the
// nonterminal-reload variant when options.requireNonterminalSession) and takes
// its foreground claim, as one step so promptTask itself only has one error to
// check.
func (s *Service) prepareSessionAndForegroundClaimForPrompt(
	ctx context.Context, taskID, sessionID string, options promptTaskOptions,
) (*models.TaskSession, *foregroundClaim, error) {
	session, err := s.loadPromptableSession(ctx, taskID, sessionID)
	if err != nil {
		return nil, nil, err
	}
	if options.requireNonterminalSession {
		session, err = s.loadNonterminalWorkflowAutoStartSession(ctx, sessionID)
		if err != nil {
			return nil, nil, err
		}
	}
	foregroundClaim, err := s.claimForegroundForPrompt(taskID, sessionID, session)
	if err != nil {
		return nil, nil, err
	}
	return session, foregroundClaim, nil
}

// claimAndGuardDispatch combines claimDispatchAndAcquireGuard with the
// resume-attempt dispatch guard step that follows it, so promptTask sees one
// error check and one guard-release defer instead of two of each. On failure
// it releases whatever guard claimDispatchAndAcquireGuard had already
// acquired before returning, mirroring the release the caller's own deferred
// call would otherwise have performed.
func (s *Service) claimAndGuardDispatch(
	ctx context.Context,
	taskID, sessionID string,
	foregroundClaim *foregroundClaim,
	options promptTaskOptions,
	foregroundDispatch *foregroundDispatch,
	resumeAttempt *resumeAttempt,
	admissionGuard *lockedCancelInFlightGuard,
) (session *models.TaskSession, rollback promptClaimRollback, releaseDispatchGuard func(), err error) {
	session, rollback, releaseDispatchGuard, err = s.claimDispatchAndAcquireGuard(
		ctx, taskID, sessionID, foregroundClaim, options, foregroundDispatch, resumeAttempt, admissionGuard,
	)
	if err != nil {
		return nil, promptClaimRollback{}, nil, err
	}
	newDispatchGuard, err := s.acquireResumeAttemptDispatchGuard(
		ctx, taskID, sessionID, foregroundDispatch, rollback, options, resumeAttempt, releaseDispatchGuard,
	)
	if err != nil {
		if releaseDispatchGuard != nil {
			releaseDispatchGuard()
		}
		return nil, promptClaimRollback{}, nil, err
	}
	if newDispatchGuard != nil {
		rollback.dispatchGuard = newDispatchGuard
		releaseDispatchGuard = newDispatchGuard.release
	}
	if options.initialCreatePromptPassthrough && session != nil && session.IsPassthrough {
		s.armInitialCreatePromptPassthrough(ctx, session, rollback.turnID)
		if session.AgentExecutionID != "" {
			s.bindInitialCreatePromptPassthroughExecution(ctx, session.ID, rollback.turnID, session.AgentExecutionID)
		}
	}
	return session, rollback, releaseDispatchGuard, nil
}

// claimDispatchAndAcquireGuard performs promptTask's admission claim
// (claimPromptDispatch), publishes the foreground-activity flip a claimed
// RUNNING prompt or the earlier beginForegroundDispatch may have caused, and
// resolves the nonterminal dispatch guard — the three steps that happen
// together between "foreground dispatch begun" and "ready to call the
// executor".
func (s *Service) claimDispatchAndAcquireGuard(
	ctx context.Context, taskID, sessionID string, foregroundClaim *foregroundClaim,
	options promptTaskOptions, foregroundDispatch *foregroundDispatch, resumeAttempt *resumeAttempt,
	admissionGuard *lockedCancelInFlightGuard,
) (*models.TaskSession, promptClaimRollback, func(), error) {
	session, rollback, err := s.claimPromptDispatchWithResumeAttempt(
		ctx, taskID, sessionID, options.claimEntryID, options.lifecyclePrompt,
		options.reserveTurnUntilDispatch, options.promptDispatchRecovery,
		options.afterClaim, foregroundClaim, options.expectedCurrentTurnID,
		options.requireNonterminalSession, resumeAttempt, admissionGuard,
		options.cancellationFence, options.allowRouteActionPrompt,
		options.recoveryAction != "", options.expectedSessionIdentity,
	)
	if err != nil {
		if errors.Is(err, ErrResumeAttemptCancelled) {
			s.cleanupCancelledResumeAttempt(resumeAttempt)
			s.releaseForegroundClaimOnFailure(ctx, taskID, sessionID, foregroundClaim)
			return nil, promptClaimRollback{}, nil, err
		}
		s.rollbackForegroundDispatchOnFailure(ctx, taskID, sessionID, foregroundDispatch)
		return nil, promptClaimRollback{}, nil, err
	}
	if foregroundDispatch.yieldedBeforeBegin || foregroundClaim != nil {
		s.publishForegroundActivityChanged(ctx, taskID, sessionID)
	}
	releaseDispatchGuard, nonterminalGuard, err := s.acquireNonterminalDispatchGuardForPrompt(
		ctx, taskID, sessionID, options, foregroundDispatch, rollback, rollback.dispatchGuardRelease,
	)
	if err != nil {
		return nil, promptClaimRollback{}, nil, err
	}
	if nonterminalGuard != nil {
		rollback.dispatchGuard = nonterminalGuard
	}
	return session, rollback, releaseDispatchGuard, nil
}

// acquireNonterminalDispatchGuardForPrompt takes the cancel-in-flight guard for
// a requireNonterminalSession prompt that did not already claim one via
// rollback.dispatchGuardRelease (existingRelease non-nil short-circuits, since
// one turn only ever needs one guard), and reloads the session under it to
// catch a concurrent terminalization race between claimPromptDispatch and
// here. Returns existingRelease unchanged when no new guard was needed.
func (s *Service) acquireNonterminalDispatchGuardForPrompt(
	ctx context.Context, taskID, sessionID string, options promptTaskOptions,
	foregroundDispatch *foregroundDispatch, rollback promptClaimRollback, existingRelease func(),
) (func(), *lockedCancelInFlightGuard, error) {
	if !options.requireNonterminalSession || existingRelease != nil {
		return existingRelease, rollback.dispatchGuard, nil
	}
	mutex, release := s.acquireCancelInFlightGuard(sessionID)
	mutex.Lock()
	guard := &lockedCancelInFlightGuard{mutex: mutex, releaseRef: release, locked: true}
	fresh, reloadErr := s.repo.GetTaskSession(ctx, sessionID)
	if reloadErr != nil {
		guard.release()
		s.rollbackPromptDispatchOnGuardFailure(ctx, taskID, sessionID, options, foregroundDispatch, rollback)
		return nil, nil, reloadErr
	}
	if fresh == nil || isTerminalSessionState(fresh.State) {
		guard.release()
		s.rollbackPromptDispatchOnGuardFailure(ctx, taskID, sessionID, options, foregroundDispatch, rollback)
		return nil, nil, newWorkflowAutoStartSessionTerminalizedError(fresh)
	}
	return guard.unlock, guard, nil
}

// rollbackPromptDispatchOnGuardFailure unwinds the foreground dispatch and
// prompt claim taken earlier in promptTask when the nonterminal dispatch guard
// itself fails to admit the turn.
func (s *Service) rollbackPromptDispatchOnGuardFailure(
	ctx context.Context, taskID, sessionID string, options promptTaskOptions,
	foregroundDispatch *foregroundDispatch, rollback promptClaimRollback,
) {
	failureCtx, cancel := options.failureContext(ctx)
	defer cancel()
	s.rollbackForegroundDispatchOnFailure(failureCtx, taskID, sessionID, foregroundDispatch)
	s.rollbackPromptClaim(failureCtx, taskID, sessionID, rollback, false)
}

// loadNonterminalWorkflowAutoStartSession reloads a session under the shared
// cancellation guard before auto-start can trigger a lazy ACP resume. Manual
// prompts intentionally do not use this path and can still resume terminal
// history when explicitly requested.
func (s *Service) loadNonterminalWorkflowAutoStartSession(
	ctx context.Context,
	sessionID string,
) (*models.TaskSession, error) {
	lock, release := s.acquireCancelInFlightGuard(sessionID)
	defer release()
	lock.Lock()
	defer lock.Unlock()

	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("reload workflow auto-start session: %w", err)
	}
	if session == nil || isTerminalSessionState(session.State) {
		return nil, newWorkflowAutoStartSessionTerminalizedError(session)
	}
	return session, nil
}

// claimForegroundForPrompt serializes two callers racing to take the
// background-idle foreground turn. For non-experiment RUNNING sessions,
// checkSessionPromptable already rejects the prompt before this helper is reached.
func (s *Service) claimForegroundForPrompt(taskID, sessionID string, session *models.TaskSession) (*foregroundClaim, error) {
	if session.State != models.TaskSessionStateRunning {
		return nil, nil
	}
	claim := s.claimForegroundTurn(sessionID)
	if claim != nil {
		return claim, nil
	}
	s.logger.Warn("rejected prompt: another prompt claimed the background-idle foreground turn first",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID))
	return nil, fmt.Errorf("%w, please wait for completion", ErrAgentPromptInProgress)
}

func (s *Service) releaseForegroundClaimOnFailure(ctx context.Context, taskID, sessionID string, claim *foregroundClaim) {
	if s.releaseForegroundClaim(claim) {
		s.publishForegroundActivityChanged(ctx, taskID, sessionID)
	}
}

func (s *Service) rollbackForegroundDispatchOnFailure(
	ctx context.Context,
	taskID, sessionID string,
	dispatch *foregroundDispatch,
) {
	if s.rollbackForegroundDispatch(dispatch) {
		s.publishForegroundActivityChanged(ctx, taskID, sessionID)
	}
}

func (s *Service) promptDispatchCallback(
	ctx context.Context,
	taskID, sessionID string,
	reservedTurn *models.Turn,
	dispatch *foregroundDispatch,
	outcome *promptDispatchOutcome,
) func() {
	return s.promptDispatchCallbackForIdentity(
		ctx, taskID, sessionID, messagequeue.QueueSessionIdentity{}, "",
		reservedTurn, dispatch, outcome,
	)
}

func (s *Service) promptDispatchIdentityIsCurrent(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	expectedExecutionID, executionID string,
) bool {
	if identity.SessionIncarnationID == "" {
		return true
	}
	current, err := s.messageQueue.ResolveSessionIdentity(ctx, identity.TaskID, identity.SessionID)
	return err == nil && current == identity && executionID == expectedExecutionID
}

func (s *Service) promptDispatchCallbackForIdentity(
	ctx context.Context,
	taskID, sessionID string,
	identity messagequeue.QueueSessionIdentity,
	expectedExecutionID string,
	reservedTurn *models.Turn,
	dispatch *foregroundDispatch,
	outcome *promptDispatchOutcome,
) func() {
	return func() {
		executionID, _ := s.agentManager.GetExecutionIDForSession(ctx, sessionID)
		if !s.promptDispatchIdentityIsCurrent(ctx, identity, expectedExecutionID, executionID) {
			outcome.recordAccepted(nil)
			return
		}
		s.bindPromptAttemptToExecution(ctx, sessionID, executionID)
		var publicationErr error
		if reservedTurn != nil && s.turnService != nil {
			// Agentctl has already accepted the prompt. Publication must not inherit
			// an expiring HTTP context or the caller could receive success while the
			// durable turn still looks unpublished at restart.
			publishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), promptFailureCleanupTimeout)
			publicationErr = s.turnService.PublishReservedTurn(publishCtx, reservedTurn)
			cancel()
			if publicationErr != nil {
				s.logger.Error("failed to persist or publish accepted prompt turn",
					zap.String("session_id", sessionID),
					zap.String("turn_id", reservedTurn.ID),
					zap.Error(publicationErr))
			}
			// The pre-dispatch attempt marker makes restart recovery and rollback
			// fail closed even if this post-acceptance publication fails. Do not
			// restore an active-turn cache entry when cancellation already made the
			// reservation terminal or publication could not find it.
			if reservedTurn.CompletedAt == nil && !errors.Is(publicationErr, sql.ErrNoRows) {
				s.activeTurns.Store(sessionID, reservedTurn.ID)
				s.bindAcceptedDispatchTurn(sessionID, reservedTurn.ID)
			}
			s.resolveReservedPromptTurn(sessionID, reservedTurn.ID, true)
		}
		if outcome != nil && outcome.onAccepted != nil {
			acceptedTurnID := outcome.turnID
			if reservedTurn != nil && reservedTurn.ID != "" {
				acceptedTurnID = reservedTurn.ID
			}
			if acceptedTurnID != "" {
				outcome.onAccepted(executionID, acceptedTurnID)
			}
		}
		outcome.recordAccepted(publicationErr)
		if s.acceptForegroundDispatch(dispatch) {
			s.publishForegroundActivityChanged(ctx, taskID, sessionID)
		}
	}
}

// attemptModelSwitchForPrompt runs promptTask's pre-dispatch model-switch
// handling: arming the initial-prompt-attempt evidence, running the caller's
// pre-admission hook, admitting the dispatch, and running the caller's
// post-admission hook when a switch is required, then delegating to
// trySwitchModelForPrompt. handled reports whether the caller already has its
// full response — a dispatched switch, a switch failure, or a beforeDispatch
// failure — in which case promptTask returns (result, err) directly without
// proceeding to ordinary claim/dispatch.
func (s *Service) attemptModelSwitchForPrompt(
	ctx context.Context, taskID, sessionID, model, effectivePrompt string, session *models.TaskSession,
	foregroundDispatch *foregroundDispatch, runBeforeDispatch func() error,
	runAfterDispatchAdmission func() error, resumeAttempts ...*resumeAttempt,
) (result *PromptResult, handled bool, err error) {
	var resumeAttempt *resumeAttempt
	if len(resumeAttempts) > 0 {
		resumeAttempt = resumeAttempts[0]
	}
	return s.attemptModelSwitchForPromptWithAdmission(
		ctx, taskID, sessionID, model, effectivePrompt, nil, session, foregroundDispatch,
		runBeforeDispatch, runAfterDispatchAdmission, nil, nil, nil, resumeAttempt, nil,
	)
}

func (s *Service) attemptModelSwitchForPromptWithAdmission(
	ctx context.Context, taskID, sessionID, model, effectivePrompt string, attachments []v1.MessageAttachment, session *models.TaskSession,
	foregroundDispatch *foregroundDispatch,
	runBeforeDispatch func() error,
	runAfterDispatchAdmission func() error,
	beforeAdmission func(executionID string) error,
	acceptAdmission func(),
	releaseAdmission func(),
	resumeAttempt *resumeAttempt,
	releaseModelSwitchAttemptGuard func(),
) (result *PromptResult, handled bool, err error) {
	if modelSwitchRequired(session, model) {
		s.beginInitialPromptAttempt(ctx, sessionID, s.isDynamicPromptSession(session))
		admissionErr := runBeforeDispatch()
		if admissionErr == nil {
			admissionErr = lifecycle.MarkPromptNotDispatched(s.admitCeilingDispatch(ctx, taskID))
		}
		if admissionErr == nil {
			admissionErr = lifecycle.MarkPromptNotDispatched(runAfterDispatchAdmission())
		}
		if admissionErr != nil {
			s.rollbackForegroundDispatchOnFailure(ctx, taskID, sessionID, foregroundDispatch)
			s.clearPromptAttemptEvidence(sessionID, "", 0)
			if releaseAdmission != nil {
				releaseAdmission()
			}
			return nil, true, admissionErr
		}
	}
	result, handled, switchErr := s.trySwitchModelForPromptWithAdmission(
		ctx, taskID, sessionID, model, effectivePrompt, attachments, session, foregroundDispatch,
		beforeAdmission, acceptAdmission, releaseAdmission, resumeAttempt, releaseModelSwitchAttemptGuard,
	)
	if handled && switchErr != nil {
		s.clearPromptAttemptEvidence(sessionID, "", 0)
	}
	return result, handled, switchErr
}

// trySwitchModelForPrompt keeps foreground admission consistent when a model
// switch either dispatches the prompt itself or fails before reaching the agent.
func (s *Service) trySwitchModelForPrompt(
	ctx context.Context,
	taskID, sessionID, model, prompt string,
	session *models.TaskSession,
	dispatch *foregroundDispatch,
	resumeAttempt *resumeAttempt,
) (*PromptResult, bool, error) {
	return s.trySwitchModelForPromptWithAdmission(
		ctx, taskID, sessionID, model, prompt, nil, session, dispatch, nil, nil, nil, resumeAttempt, nil,
	)
}

func (s *Service) trySwitchModelForPromptWithAdmission(
	ctx context.Context,
	taskID, sessionID, model, prompt string, attachments []v1.MessageAttachment,
	session *models.TaskSession,
	dispatch *foregroundDispatch,
	beforeAdmission func(executionID string) error,
	acceptAdmission func(),
	releaseAdmission func(),
	resumeAttempt *resumeAttempt,
	releaseModelSwitchAttemptGuard func(),
) (*PromptResult, bool, error) {
	releaseHold, onDispatched, onFailure, holdErr := s.modelSwitchResumeCallbacks(ctx, session, model, resumeAttempt)
	if holdErr != nil {
		releaseModelSwitchAdmission(releaseAdmission)
		return nil, true, holdErr
	}
	onDispatched, onFailure = wrapModelSwitchAdmissionCallbacks(
		onDispatched, onFailure, acceptAdmission, releaseAdmission,
	)
	result, switched, err := s.trySwitchModelWithAdmissionCallbacks(
		ctx, taskID, sessionID, model, prompt, attachments, session, beforeAdmission, onDispatched, onFailure,
		releaseModelSwitchAttemptGuard,
	)
	return s.finishModelSwitchPrompt(
		ctx, taskID, sessionID, session, dispatch, resumeAttempt,
		result, switched, err, releaseHold, releaseAdmission,
	)
}

func wrapModelSwitchAdmissionCallbacks(
	onDispatched func(executionID string),
	onFailure func(),
	acceptAdmission func(),
	releaseAdmission func(),
) (func(executionID string), func()) {
	if releaseAdmission == nil {
		return onDispatched, onFailure
	}
	accepted := onDispatched
	onDispatched = func(executionID string) {
		if accepted != nil {
			accepted(executionID)
		}
		if acceptAdmission != nil {
			acceptAdmission()
		}
		releaseAdmission()
	}
	failed := onFailure
	onFailure = func() {
		if failed != nil {
			failed()
		}
		releaseAdmission()
	}
	return onDispatched, onFailure
}

func releaseModelSwitchAdmission(releaseAdmission func()) {
	if releaseAdmission != nil {
		releaseAdmission()
	}
}

func (s *Service) finishModelSwitchPrompt(
	ctx context.Context,
	taskID, sessionID string,
	session *models.TaskSession,
	dispatch *foregroundDispatch,
	resumeAttempt *resumeAttempt,
	result *PromptResult,
	switched bool,
	err error,
	releaseHold, releaseAdmission func(),
) (*PromptResult, bool, error) {
	if !switched && err == nil {
		releaseHold()
		return nil, false, nil
	}
	if err != nil {
		releaseHold()
		releaseModelSwitchAdmission(releaseAdmission)
		s.rollbackForegroundDispatchOnFailure(ctx, taskID, sessionID, dispatch)
		return result, true, err
	}
	if executionID, executionErr := s.agentManager.GetExecutionIDForSession(ctx, sessionID); executionErr == nil && executionID != "" {
		s.bindPromptAttemptToExecution(ctx, sessionID, executionID)
		if resumeAttempt != nil {
			// The replacement's initial prompt is dispatched asynchronously by
			// lifecycle. Bind its immutable execution identity now; startup
			// ownership transfers only from the callback installed for that prompt.
			resumeAttempt.setExecutionID(executionID)
		}
	}
	revealedBackground := s.acceptForegroundDispatch(dispatch)
	if revealedBackground || dispatch.yieldedBeforeBegin || s.acceptedForegroundDispatchClaim(dispatch) {
		s.publishForegroundActivityChanged(ctx, taskID, sessionID)
	}
	return result, true, nil
}

func (s *Service) modelSwitchResumeCallbacks(
	ctx context.Context,
	session *models.TaskSession,
	model string,
	resumeAttempt *resumeAttempt,
) (release func(), onDispatched func(executionID string), onFailure func(), err error) {
	release = func() {}
	if !modelSwitchRequired(session, model) {
		return release, nil, nil, nil
	}
	registry := s.resumeAttemptStore()
	if resumeAttempt != nil {
		if !registry.holdForInitialPrompt(resumeAttempt) {
			s.cleanupCancelledResumeAttempt(resumeAttempt)
			return nil, nil, nil, ErrResumeAttemptCancelled
		}
		release = func() { registry.releaseInitialPromptHold(resumeAttempt) }
	}
	taskID, attemptID := session.TaskID, ""
	if resumeAttempt != nil {
		taskID, attemptID = resumeAttempt.taskID, resumeAttempt.identity()
	}
	snapshot := s.captureInterruptedTaskWarning(ctx, taskID, session, "", attemptID, "")
	onDispatched = func(executionID string) {
		if resumeAttempt == nil {
			currentExecutionID, lookupErr := s.agentManager.GetExecutionIDForSession(
				context.WithoutCancel(ctx), session.ID,
			)
			if lookupErr != nil || currentExecutionID != executionID {
				return
			}
			s.resolveInterruptedTaskWarningAfterPromptAcceptance(ctx, snapshot, executionID, "", "")
			return
		}
		if s.acceptResumeAttemptAtPromptAcceptance(executionID, resumeAttempt) {
			s.resolveInterruptedTaskWarningAfterPromptAcceptance(ctx, snapshot, executionID, attemptID, "")
			registry.finishAfterInitialPromptAcceptance(resumeAttempt)
		}
	}
	if resumeAttempt != nil {
		onFailure = func() { registry.abortInitialPromptHold(resumeAttempt) }
	}
	return release, onDispatched, onFailure, nil
}

func (s *Service) newModelSwitchAdmissionGate(
	ctx context.Context,
	taskID, sessionID string,
	session *models.TaskSession,
	options promptTaskOptions,
	resumeAttempt *resumeAttempt,
	queuedReservation *queuedDispatchReservation,
) (func(string) error, func(), func(), func()) {
	var mu sync.Mutex
	var admissionGuard *lockedCancelInFlightGuard
	accepted := false
	releaseAdmission := func() {
		mu.Lock()
		guard := admissionGuard
		admissionGuard = nil
		wasAccepted := accepted
		mu.Unlock()
		if !wasAccepted {
			s.discardQueuedDispatchAwaitingAdmission(sessionID, queuedReservation)
		}
		if guard != nil {
			guard.release()
		}
	}
	releaseSwitchGuard := func() {
		mu.Lock()
		guard := admissionGuard
		admissionGuard = nil
		mu.Unlock()
		if guard != nil {
			guard.release()
		}
	}
	acceptAdmission := func() {
		mu.Lock()
		if admissionGuard != nil && admissionGuard.locked {
			accepted = true
			s.acceptRetainedQueuedDispatchLocked(sessionID, queuedReservation)
		}
		mu.Unlock()
	}
	beforeAdmission := func(executionID string) error {
		// The startup provider call may happen after the original prompt context
		// is cancelled. Keep this bounded wait alive so it can observe the
		// cancellation operation and then reject against the immutable fence.
		waitCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cancellationOperationTTL)
		defer cancel()
		guard, err := s.lockCancelInFlightGuardAfterCancellation(waitCtx, sessionID)
		if err != nil {
			return markPromptAdmissionRejected(err)
		}
		err = s.validateModelSwitchDispatchOwnership(
			waitCtx, taskID, sessionID, executionID, session, options, resumeAttempt,
		)
		if err != nil {
			guard.release()
			return markPromptAdmissionRejected(err)
		}
		mu.Lock()
		if admissionGuard != nil {
			mu.Unlock()
			guard.release()
			return markPromptAdmissionRejected(errors.New("model-switch prompt admission was already acquired"))
		}
		admissionGuard = guard
		mu.Unlock()
		return nil
	}
	return beforeAdmission, acceptAdmission, releaseAdmission, releaseSwitchGuard
}

func (s *Service) validateModelSwitchDispatchOwnership(
	ctx context.Context,
	taskID, sessionID, executionID string,
	session *models.TaskSession,
	options promptTaskOptions,
	resumeAttempt *resumeAttempt,
) error {
	if err := s.validatePromptAdmissionContext(
		ctx, taskID, sessionID, options.cancellationFence, "model-switch prompt admission",
	); err != nil {
		return err
	}
	if s.isSessionResetInProgress(sessionID) ||
		(s.isRouteActionInFlight(sessionID) && !options.allowRouteActionPrompt) {
		return ErrSessionResetInProgress
	}
	if err := s.validateModelSwitchLifecycleSelection(ctx, taskID, sessionID, options); err != nil {
		return err
	}
	if err := s.validateResumeAttempt(resumeAttempt); err != nil {
		return err
	}
	if err := s.validateModelSwitchQueueOwnership(ctx, taskID, sessionID, session, options); err != nil {
		return err
	}
	return s.validatePromptExecutionIdentity(ctx, sessionID, executionID)
}

func (s *Service) validatePromptAdmissionContext(
	ctx context.Context,
	taskID, sessionID string,
	fence *promptCancellationFence,
	operation string,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return fmt.Errorf("reload task before %s: %w", operation, err)
	}
	if task == nil || task.ArchivedAt != nil {
		return executor.ErrTaskArchived
	}
	if s.currentCancellation(sessionID) != nil {
		return fmt.Errorf("%w, cancellation is in progress", ErrAgentPromptInProgress)
	}
	return s.validatePromptCancellationFence(sessionID, fence)
}

func (s *Service) validateModelSwitchLifecycleSelection(
	ctx context.Context,
	taskID, sessionID string,
	options promptTaskOptions,
) error {
	if !options.lifecyclePrompt {
		return nil
	}
	return s.validateLifecyclePromptSelection(ctx, taskID, sessionID, options.claimEntryID)
}

func (s *Service) validateModelSwitchQueueOwnership(
	ctx context.Context,
	taskID, sessionID string,
	session *models.TaskSession,
	options promptTaskOptions,
) error {
	if options.claimEntryID == "" {
		return nil
	}
	reservation := s.queuedDispatchReservationForEntry(sessionID, options.claimEntryID)
	if reservation == nil || reservation.currentPhase() == queuedDispatchSupersededBySendNow ||
		reservation.currentPhase() == queuedDispatchSupersededByNewDispatch {
		return errQueuedDispatchSuperseded
	}
	identity := reservation.identity
	if options.expectedSessionIdentity != nil {
		identity = *options.expectedSessionIdentity
	}
	if identity.SessionIncarnationID == "" {
		return nil
	}
	_, err := s.validateQueuedPromptDispatch(ctx, identity, taskID, sessionID, session)
	return err
}

func (s *Service) validatePromptCancellationFence(
	sessionID string,
	fence *promptCancellationFence,
) error {
	if fence == nil {
		return nil
	}
	_, currentRevision := s.CancellationPendingSnapshot(sessionID)
	if currentRevision != fence.revision {
		return fmt.Errorf("%w, cancellation superseded prompt admission", ErrAgentPromptInProgress)
	}
	return nil
}

type promptClaimRollback struct {
	previousSessionState models.TaskSessionState
	previousTaskState    v1.TaskState
	taskStateClaimed     bool
	sessionIdentity      messagequeue.QueueSessionIdentity
	turnID               string
	createdTurn          bool
	reservedTurn         *models.Turn
	reservedTurnAccepted bool
	dispatchAccepted     bool
	evidence             promptClaimEvidence
	dispatchGuardRelease func()
	dispatchGuard        *lockedCancelInFlightGuard
}

func (s *Service) claimPromptDispatch(
	ctx context.Context,
	taskID, sessionID, claimEntryID string,
	lifecyclePrompt bool,
	reserveTurnUntilDispatch bool,
	promptDispatchRecovery *models.PromptDispatchRecovery,
	afterClaim func() error,
	foregroundClaim *foregroundClaim,
	expectedCurrentTurnID string,
	requireNonterminalSession bool,
	expectedIdentities ...*messagequeue.QueueSessionIdentity,
) (*models.TaskSession, promptClaimRollback, error) {
	return s.claimPromptDispatchWithResumeAttempt(
		ctx, taskID, sessionID, claimEntryID, lifecyclePrompt,
		reserveTurnUntilDispatch, promptDispatchRecovery, afterClaim, foregroundClaim,
		expectedCurrentTurnID, requireNonterminalSession, nil, nil, nil, false, false, expectedIdentities...,
	)
}

func (s *Service) claimPromptDispatchWithResumeAttempt(
	ctx context.Context,
	taskID, sessionID, claimEntryID string,
	lifecyclePrompt bool,
	reserveTurnUntilDispatch bool,
	promptDispatchRecovery *models.PromptDispatchRecovery,
	afterClaim func() error,
	foregroundClaim *foregroundClaim,
	expectedCurrentTurnID string,
	requireNonterminalSession bool,
	resumeAttempt *resumeAttempt,
	admissionGuard *lockedCancelInFlightGuard,
	cancellationFence *promptCancellationFence,
	allowRouteActionPrompt bool,
	bypassRecoveryBlock bool,
	expectedIdentities ...*messagequeue.QueueSessionIdentity,
) (*models.TaskSession, promptClaimRollback, error) {
	claimCtx := ctx
	if resumeAttempt != nil {
		claimCtx = context.WithoutCancel(ctx)
	}
	var expectedIdentity *messagequeue.QueueSessionIdentity
	if len(expectedIdentities) > 0 {
		expectedIdentity = expectedIdentities[0]
	}
	if lifecyclePrompt {
		return s.claimLifecyclePromptDispatchWithResumeAttempt(
			claimCtx, taskID, sessionID, claimEntryID, afterClaim, resumeAttempt, cancellationFence,
		)
	}
	if claimEntryID != "" && admissionGuard == nil {
		admissionGuard = s.lockCancelInFlightGuard(sessionID)
	}
	claimArgs := []interface{}{expectedIdentity, afterClaim}
	if cancellationFence != nil {
		claimArgs = append(claimArgs, cancellationFence)
	}
	if bypassRecoveryBlock {
		claimArgs = append(claimArgs, true)
	}
	if admissionGuard != nil {
		claimArgs = append(claimArgs, admissionGuard)
	}
	if resumeAttempt != nil {
		claimArgs = append(claimArgs, resumeAttempt)
	}
	if allowRouteActionPrompt {
		claimArgs = append(claimArgs, allowRouteActionPromptClaim{})
	}
	claimed, previousState, turnID, createdTurn, reservedTurn, dispatchGuardRelease, err := s.claimSessionRunningForPrompt(
		claimCtx, taskID, sessionID, claimEntryID, reserveTurnUntilDispatch,
		promptDispatchRecovery, foregroundClaim, expectedCurrentTurnID, requireNonterminalSession,
		claimArgs...,
	)
	if err != nil {
		return nil, promptClaimRollback{}, err
	}
	rollback := promptClaimRollback{
		previousSessionState: previousState,
		turnID:               turnID,
		createdTurn:          createdTurn,
		reservedTurn:         reservedTurn,
		evidence:             s.capturePromptClaimEvidence(ctx, claimed, turnID, createdTurn),
	}
	if reservation := s.queuedDispatchReservationForEntry(sessionID, claimEntryID); reservation != nil {
		rollback.sessionIdentity = reservation.identity
	}
	if expectedIdentity != nil {
		rollback.sessionIdentity = *expectedIdentity
	}
	rollback.dispatchGuardRelease = dispatchGuardRelease
	if claimEntryID != "" {
		rollback.dispatchGuard = admissionGuard
	}
	return claimed, rollback, nil
}

func (s *Service) claimLifecyclePromptDispatch(
	ctx context.Context,
	taskID, sessionID, claimEntryID string,
	afterClaim func() error,
) (*models.TaskSession, promptClaimRollback, error) {
	return s.claimLifecyclePromptDispatchWithResumeAttempt(
		ctx, taskID, sessionID, claimEntryID, afterClaim, nil, nil,
	)
}

func (s *Service) claimLifecyclePromptDispatchWithResumeAttempt(
	ctx context.Context,
	taskID, sessionID, claimEntryID string,
	afterClaim func() error,
	resumeAttempt *resumeAttempt,
	cancellationFence *promptCancellationFence,
) (*models.TaskSession, promptClaimRollback, error) {
	session, previousSessionState, turnID, createdTurn, err := s.claimLifecycleSessionRunningWithResumeAttempt(
		ctx, taskID, sessionID, claimEntryID,
		resumeAttempt, cancellationFence,
	)
	if err != nil {
		return nil, promptClaimRollback{}, err
	}
	rollback := promptClaimRollback{
		previousSessionState: previousSessionState,
		turnID:               turnID,
		createdTurn:          createdTurn,
		evidence:             s.capturePromptClaimEvidence(ctx, session, turnID, createdTurn),
	}
	if reservation := s.queuedDispatchReservationForEntry(sessionID, claimEntryID); reservation != nil {
		rollback.sessionIdentity = reservation.identity
	}
	rollback.previousTaskState, rollback.taskStateClaimed, err = s.reconcileLifecycleClaim(
		ctx, taskID, sessionID, previousSessionState, session,
	)
	if err != nil {
		s.rollbackPromptClaimAfterAdmissionFailure(ctx, taskID, sessionID, rollback)
		return nil, promptClaimRollback{}, err
	}
	dispatchGuard := s.lockCancelInFlightGuard(sessionID)
	releaseDispatchGuard := func() {
		dispatchGuard.unlock()
	}
	keepDispatchGuard := false
	defer func() {
		if !keepDispatchGuard {
			releaseDispatchGuard()
		}
	}()
	rollback.dispatchGuardRelease = releaseDispatchGuard
	rollback.dispatchGuard = dispatchGuard
	if err := s.validateResumeAttempt(resumeAttempt); err != nil {
		s.rollbackPromptClaimAfterAdmissionFailure(ctx, taskID, sessionID, rollback)
		return nil, promptClaimRollback{}, err
	}
	if err := s.validateLifecyclePromptTurn(ctx, sessionID, rollback.turnID); err != nil {
		s.rollbackPromptClaimAfterAdmissionFailure(ctx, taskID, sessionID, rollback)
		return nil, promptClaimRollback{}, err
	}
	if err := s.acknowledgePromptClaim(ctx, taskID, sessionID, afterClaim, rollback); err != nil {
		return nil, promptClaimRollback{}, err
	}
	if reservation := s.queuedDispatchReservationForEntry(sessionID, claimEntryID); reservation != nil {
		s.markAcceptedDispatchLiveLocked(sessionID, reservation)
	}
	keepDispatchGuard = true
	return session, rollback, nil
}

func (s *Service) acknowledgePromptClaim(
	ctx context.Context,
	taskID, sessionID string,
	afterClaim func() error,
	rollback promptClaimRollback,
) error {
	if afterClaim == nil {
		return nil
	}
	if err := afterClaim(); err != nil {
		var turnStartRestart *queuedTurnStartRestartError
		restart := errors.As(err, &turnStartRestart)
		// A same-session re-dispatch keeps the admitted turn running: restoring the
		// transient pre-claim state must not publish a client-visible settlement.
		sameSessionRedispatch := restart && turnStartRestart.redrainSessionID != "" &&
			turnStartRestart.redrainSessionID == turnStartRestart.sourceSessionID
		s.rollbackPromptClaim(ctx, taskID, sessionID, rollback, sameSessionRedispatch)
		if restart || errors.Is(err, errLifecyclePromptReservationSuperseded) ||
			errors.Is(err, errWorkflowStartPromptEntrySuperseded) ||
			errors.Is(err, errWorkflowStartPromptEntryUnavailable) ||
			errors.Is(err, errLowDiskResumeSuperseded) {
			return err
		}
		return fmt.Errorf("%w: %v", errLifecyclePromptMessagePersistence, err)
	}
	return nil
}

func (s *Service) rollbackPromptClaimAfterAdmissionFailure(
	ctx context.Context,
	taskID, sessionID string,
	rollback promptClaimRollback,
) {
	failureCtx, cancel := (promptTaskOptions{}).failureContext(ctx)
	defer cancel()
	s.rollbackPromptClaim(failureCtx, taskID, sessionID, rollback, false)
}

func (s *Service) rollbackPromptClaim(
	ctx context.Context,
	taskID, sessionID string,
	rollback promptClaimRollback,
	sameSessionRedispatch ...bool,
) {
	quietRestore := len(sameSessionRedispatch) > 0 && sameSessionRedispatch[0]
	guard := rollback.dispatchGuard
	if guard != nil {
		if err := guard.relockWithContext(ctx); err != nil {
			s.logger.Warn("skipping prompt claim rollback because the session guard could not be reacquired",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.Error(err))
			guard.release()
			return
		}
		defer guard.release()
	} else if rollback.dispatchGuardRelease != nil {
		rollback.dispatchGuardRelease()
	}
	if rollback.turnID != "" && s.turnService != nil {
		activeTurn, err := s.turnService.GetActiveTurn(ctx, sessionID)
		if err == nil && activeTurn == nil && guard != nil {
			s.restoreMissingTurnClaim(ctx, taskID, sessionID, rollback)
			return
		}
		if err != nil || activeTurn == nil || activeTurn.ID != rollback.turnID {
			s.logger.Debug("skipping stale prompt claim rollback",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.String("turn_id", rollback.turnID),
				zap.Error(err))
			return
		}
	}
	switch {
	case quietRestore:
		s.restoreLifecycleClaimForRedispatch(ctx, taskID, sessionID, rollback)
	case rollback.sessionIdentity.SessionIncarnationID != "":
		s.restoreLifecycleClaimForIdentity(ctx, rollback.sessionIdentity, rollback.previousSessionState)
	default:
		s.restoreLifecycleClaim(ctx, taskID, sessionID, rollback.previousSessionState)
	}
	if rollback.taskStateClaimed {
		s.restoreLifecycleTaskState(ctx, taskID, rollback.previousTaskState)
	}
	if rollback.createdTurn {
		if rollback.reservedTurn != nil {
			if !rollback.reservedTurnAccepted {
				s.rollbackReservedPromptTurn(ctx, sessionID, rollback.turnID)
			}
		} else {
			s.completeTurnIfCurrent(ctx, sessionID, rollback.turnID)
		}
	}
}

func (s *Service) rollbackReservedPromptTurn(ctx context.Context, sessionID, turnID string) {
	if s.turnService == nil || turnID == "" {
		return
	}
	// Publication removes the private reservation. A later transport/completion
	// error must not delete a turn that agentctl already accepted.
	if s.reservedPromptTurnID(sessionID) != turnID {
		return
	}
	rolledBack, err := s.turnService.RollbackReservedTurn(ctx, sessionID, turnID)
	if err != nil {
		// The database outcome can be ambiguous (for example, a commit error).
		// Keep the live reservation unresolved so ready handling waits and later
		// prompts remain blocked until restart recovery reconciles durable state.
		s.logger.Error("failed to roll back reserved prompt turn; session remains quarantined",
			zap.String("session_id", sessionID),
			zap.String("turn_id", turnID),
			zap.Error(err))
		return
	}
	s.resolveReservedPromptTurn(sessionID, turnID, false)
	if rolledBack {
		s.activeTurns.CompareAndDelete(sessionID, turnID)
		return
	}
	active, lookupErr := s.turnService.GetActiveTurn(ctx, sessionID)
	if lookupErr == nil && active != nil && active.ID == turnID {
		s.activeTurns.Store(sessionID, turnID)
	}
}

// reconcileLifecycleClaim makes the atomic SQLite RUNNING claim observable to
// the task runtime before a lifecycle prompt creates visible work or reaches
// the executor.
func (s *Service) reconcileLifecycleClaim(
	ctx context.Context,
	taskID, sessionID string,
	previousState models.TaskSessionState,
	session *models.TaskSession,
) (v1.TaskState, bool, error) {
	previousTaskState, taskStateClaimed, err := s.claimLifecycleTaskState(ctx, taskID, sessionID)
	if err != nil {
		s.restoreLifecycleClaim(ctx, taskID, sessionID, previousState)
		return "", false, fmt.Errorf("%w: reconcile lifecycle task state: %v", errLifecyclePromptClaim, err)
	}
	if session == nil || session.State != models.TaskSessionStateRunning {
		s.restoreLifecycleClaim(ctx, taskID, sessionID, previousState)
		if taskStateClaimed {
			s.restoreLifecycleTaskState(ctx, taskID, previousTaskState)
		}
		return "", false, fmt.Errorf("%w: lifecycle claim no longer owns running session", errLifecyclePromptClaim)
	}
	s.publishTaskSessionStateChanged(
		ctx, taskID, sessionID, previousState, models.TaskSessionStateRunning,
		"", &session.UpdatedAt, session,
	)
	return previousTaskState, taskStateClaimed, nil
}

func (s *Service) claimLifecycleTaskState(
	ctx context.Context,
	taskID, sessionID string,
) (v1.TaskState, bool, error) {
	s.taskRuntimeStateMu.Lock()
	defer s.taskRuntimeStateMu.Unlock()

	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return "", false, err
	}
	if task == nil || taskArchived(task) || task.AssigneeAgentProfileID != "" {
		return "", false, nil
	}
	taskState, err := s.taskRepo.GetTask(ctx, taskID)
	if err != nil {
		return "", false, err
	}
	previousTaskState := task.State
	if taskState != nil {
		previousTaskState = taskState.State
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return "", false, err
	}
	if !runtimeSessionOwnsTaskState(session, v1.TaskStateInProgress) {
		return previousTaskState, false, nil
	}
	updated, err := s.taskRepo.UpdateTaskStateIfSessionState(
		ctx, taskID, sessionID, session.State, v1.TaskStateInProgress,
	)
	if err != nil {
		return "", false, err
	}
	return previousTaskState, updated, nil
}

func (s *Service) restoreLifecycleTaskState(
	ctx context.Context,
	taskID string,
	previousState v1.TaskState,
) {
	if previousState == "" {
		return
	}
	updated, err := s.taskRepo.UpdateTaskStateIfCurrentIn(
		ctx, taskID, previousState, []v1.TaskState{v1.TaskStateInProgress},
	)
	if err != nil {
		s.logger.Error("failed to restore task state after lifecycle prompt rejection",
			zap.String("task_id", taskID),
			zap.String("previous_state", string(previousState)),
			zap.Error(err))
		return
	}
	if !updated {
		s.logger.Debug("skipped lifecycle task-state restore after concurrent transition",
			zap.String("task_id", taskID),
			zap.String("previous_state", string(previousState)))
	}
}

// handlePromptDispatchFailure handles a failed executor.Prompt call from
// promptTask. If the failure is the specific "missing execution" error a
// just-resumed session can hit (see promptTask's resumedForPrompt comment),
// it falls back to a fresh launch instead of surfacing the error to the
// caller. Otherwise — or if that fallback launch itself fails — it
// delegates to handlePromptError for the caller-facing result.
// promptAlreadyComposed/fallbackRetryPrompt are the caller's promptTaskOptions
// values, forwarded to fallbackFreshLaunchOnMissingExecution so a caller that
// already composed the dispatch prompt (e.g. autoStartStepPrompt, which
// appends a claimed step handoff) is not silently recomposed from the
// destination step's own template by this internal recovery.
func (s *Service) handlePromptDispatchFailure(
	ctx context.Context,
	taskID, sessionID, prompt string,
	planMode, resumedForPrompt bool,
	attachments []v1.MessageAttachment,
	rollback promptClaimRollback,
	lifecyclePrompt bool,
	dispatchAccepted bool,
	promptErr error,
	promptAlreadyComposed bool,
	fallbackLaunchPrompt string,
	fallbackRetryPrompt string,
	promptReferenceContext string,
	promptReferencesPrepared bool,
	references []v1.EntityReference,
	lifecycleLockHeld bool,
	continuesConversation bool,
) (*PromptResult, error) {
	if errors.Is(promptErr, errPromptAdmissionRejected) ||
		(!dispatchAccepted && errors.Is(promptErr, agentruntime.ErrProviderMCPApplicationPending) && !isSessionRecoveryRequiredError(promptErr)) {
		s.rollbackPromptClaim(ctx, taskID, sessionID, rollback)
		return nil, promptErr
	}
	if isPromptAdmissionDeferredError(promptErr) {
		s.logger.Info("prompt admission deferred; restoring prompt claim for later retry",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(promptErr))
		s.rollbackPromptClaim(ctx, taskID, sessionID, rollback)
		return nil, promptErr
	}
	if resumedForPrompt && !dispatchAccepted && !rollback.reservedTurnAccepted && rollback.reservedTurn == nil &&
		errors.Is(promptErr, executor.ErrExecutionNotFound) {
		s.logger.Warn("prompt after lazy resume hit missing execution; falling back to fresh launch",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID))
		fallbackPrompt := prompt
		if fallbackLaunchPrompt != "" {
			fallbackPrompt = fallbackLaunchPrompt
		}
		if freshErr := s.fallbackFreshLaunchOnMissingExecutionWithLifecycleOwnership(
			ctx, taskID, sessionID, fallbackPrompt, promptAlreadyComposed, fallbackRetryPrompt, planMode,
			promptReferenceContext, false, nil, attachments, references, promptReferencesPrepared,
			lifecycleLockHeld, continuesConversation,
		); freshErr == nil {
			return &PromptResult{}, nil
		} else {
			promptErr = freshErr
		}
	}
	if isCreatedAutoStartContinuationSuperseded(ctx, promptErr) {
		s.rollbackPromptClaim(ctx, taskID, sessionID, rollback)
		return nil, markPromptAdmissionRejected(promptErr)
	}
	if lifecyclePrompt {
		s.rollbackPromptClaim(ctx, taskID, sessionID, rollback)
		return nil, promptErr
	}
	if rollback.createdTurn && rollback.reservedTurn != nil && !rollback.reservedTurnAccepted {
		s.rollbackReservedPromptTurn(ctx, sessionID, rollback.turnID)
	}
	return nil, s.handlePromptError(ctx, taskID, sessionID, rollback.previousSessionState, promptErr)
}

// effectivePromptForSession applies promptTask's config-mode and plan-mode
// prompt transforms to the raw prompt, in that order, using session's
// *current* Metadata. Each call always starts from the raw prompt argument
// (never a previously-transformed result), so it is safe for promptTask to
// call this twice — once on session load and again after a reload that
// follows ensureSessionRunning, in case metadata changed in between —
// without double-prepending either transform's system-prompt wrapper.
func (s *Service) effectivePromptForSession(sessionID, prompt string, planMode bool, session *models.TaskSession) string {
	return s.effectivePromptForSessionWithConfigMode(sessionID, prompt, planMode, session, nil)
}

func (s *Service) effectivePromptForSessionWithConfigMode(
	sessionID, prompt string,
	planMode bool,
	session *models.TaskSession,
	configModeOverride *bool,
) string {
	effectivePrompt := prompt
	configMode := false
	if session != nil {
		configMode, _ = session.Metadata["config_mode"].(bool)
	}
	if configModeOverride != nil {
		configMode = *configModeOverride
	}
	if configMode {
		effectivePrompt = sysprompt.InjectConfigContext(sessionID, prompt)
	}
	if planMode {
		effectivePrompt = sysprompt.InjectPlanMode(effectivePrompt)
	}
	return effectivePrompt
}

var (
	errLifecyclePromptInactive              = errors.New("lifecycle prompt task or session is inactive")
	errLifecyclePromptClaim                 = errors.New("lifecycle prompt claim failed")
	errLifecyclePromptMessagePersistence    = errors.New("lifecycle prompt message persistence failed")
	errLifecyclePromptReservationSuperseded = errors.New("lifecycle prompt reservation was superseded")
)

type lifecyclePromptReselectedError struct {
	sessionID string
}

func (e *lifecyclePromptReselectedError) Error() string {
	return fmt.Sprintf("lifecycle prompt session reselected: %s", e.sessionID)
}

// claimSessionRunningForPrompt marks sessionID RUNNING immediately before
// promptTask dispatches to the agent, and returns the session to use for
// the rest of the call (possibly reloaded).
//
// Direct and queued prompts both claim RUNNING under the per-session
// cancelInFlight guard. This makes the final "still promptable, now owned by
// this turn" decision atomic with coordinator stop; the potentially blocking
// executor.Prompt call remains outside the guard.
//
// When claimEntryID is set, the final claim happens under the same per-session
// cancelInFlightGuard every other cancel/take-and-dispatch decision in this
// file serializes through. Re-verifying
// ownership *and* promptability inside this same critical section,
// immediately before writing RUNNING, closes a gap that checking the token
// alone would leave open: nothing would otherwise stop this call from
// blindly marking the session RUNNING over top of a state some other
// guard-synchronized decision-maker (a cancel, another claim) already
// changed since promptTask's much-earlier, unguarded checkSessionPromptable
// call near its top. Reloading the session and re-running
// checkSessionPromptable here makes "is it actually still safe to mark this
// session RUNNING right now" an atomic fact, not a stale read.
func (s *Service) claimSessionRunningForPrompt(
	ctx context.Context,
	taskID, sessionID, claimEntryID string,
	reserveTurnUntilDispatch bool,
	promptDispatchRecovery *models.PromptDispatchRecovery,
	foregroundClaim *foregroundClaim,
	expectedCurrentTurnID string,
	requireNonterminalSession bool,
	optionalClaimArgs ...interface{},
) (*models.TaskSession, models.TaskSessionState, string, bool, *models.Turn, func(), error) {
	var (
		afterClaim          func() error
		expectedIdentity    *messagequeue.QueueSessionIdentity
		startupAttempt      *resumeAttempt
		admissionGuard      *lockedCancelInFlightGuard
		cancellationFence   *promptCancellationFence
		allowRouteAction    bool
		bypassRecoveryBlock bool
	)
	for _, arg := range optionalClaimArgs {
		switch value := arg.(type) {
		case func() error:
			afterClaim = value
		case *messagequeue.QueueSessionIdentity:
			expectedIdentity = value
		case *resumeAttempt:
			startupAttempt = value
		case *lockedCancelInFlightGuard:
			admissionGuard = value
		case allowRouteActionPromptClaim:
			allowRouteAction = true
		case *promptCancellationFence:
			cancellationFence = value
		case bool:
			bypassRecoveryBlock = value
		}
	}
	if admissionGuard == nil {
		admissionGuard = s.lockCancelInFlightGuard(sessionID)
	}
	keepDispatchGuard := false
	defer func() {
		if !keepDispatchGuard {
			admissionGuard.release()
		}
	}()
	lock := admissionGuard.mutex
	// A reset-owned cancellation must not make prompt admission wait for the
	// reset that already forbids it. Keep the second check below for a reset
	// that starts while this prompt is waiting on an unrelated cancellation.
	if s.isSessionResetInProgress(sessionID) {
		return nil, "", "", false, nil, nil, ErrSessionResetInProgress
	}
	if err := s.waitForCancellationWithGuard(ctx, sessionID, lock.Unlock, lock.Lock); err != nil {
		return nil, "", "", false, nil, nil, err
	}
	if s.isSessionResetInProgress(sessionID) {
		return nil, "", "", false, nil, nil, ErrSessionResetInProgress
	}
	if err := s.validateResumeAttempt(startupAttempt); err != nil {
		return nil, "", "", false, nil, nil, err
	}
	if err := s.validatePromptCancellationFence(sessionID, cancellationFence); err != nil {
		return nil, "", "", false, nil, nil, err
	}
	// Only a route action's own prompt dispatch may cross its route lock;
	// unrelated prompts remain blocked until that action releases the lock.
	if s.isRouteActionInFlight(sessionID) && !allowRouteAction {
		return nil, "", "", false, nil, nil, fmt.Errorf("%w, route action is in progress", ErrAgentPromptInProgress)
	}
	if expectedCurrentTurnID != "" {
		if s.turnService == nil {
			return nil, "", "", false, nil, nil, errors.New("cannot verify expected prompt turn without turn service")
		}
		activeTurn, err := s.turnService.GetActiveTurn(ctx, sessionID)
		if err != nil {
			return nil, "", "", false, nil, nil, fmt.Errorf("verify expected prompt turn: %w", err)
		}
		if activeTurn == nil || activeTurn.ID != expectedCurrentTurnID {
			return nil, "", "", false, nil, nil, fmt.Errorf(
				"clarification turn %s is no longer current",
				expectedCurrentTurnID,
			)
		}
	}

	if claimEntryID != "" && !s.isCurrentQueuedDispatch(sessionID, claimEntryID) {
		return nil, "", "", false, nil, nil, errQueuedDispatchSuperseded
	}
	freshSession, sessErr := s.repo.GetTaskSession(ctx, sessionID)
	if sessErr != nil {
		return nil, "", "", false, nil, nil, fmt.Errorf("reload session before claiming queued dispatch: %w", sessErr)
	}
	if freshSession == nil {
		return nil, "", "", false, nil, nil, errQueuedDispatchSuperseded
	}
	reservation := s.queuedDispatchReservationForEntry(sessionID, claimEntryID)
	if !reservation.matchesSessionIdentity(
		freshSession.TaskID,
		freshSession.ID,
		freshSession.QueueIncarnationID,
	) {
		return nil, "", "", false, nil, nil, messagequeue.ErrSessionIdentityMismatch
	}
	if expectedIdentity != nil &&
		(freshSession.TaskID != expectedIdentity.TaskID ||
			freshSession.ID != expectedIdentity.SessionID ||
			freshSession.QueueIncarnationID != expectedIdentity.SessionIncarnationID) {
		return nil, "", "", false, nil, nil, messagequeue.ErrSessionIdentityMismatch
	}
	if requireNonterminalSession && isTerminalSessionState(freshSession.State) {
		return nil, "", "", false, nil, nil, newWorkflowAutoStartSessionTerminalizedError(freshSession)
	}
	if promptErr := s.recheckPromptableWithForegroundClaim(
		taskID, sessionID, freshSession.State, foregroundClaim,
	); promptErr != nil {
		return nil, "", "", false, nil, nil, promptErr
	}
	if !bypassRecoveryBlock {
		if err := s.checkSessionRecoveryBlock(ctx, sessionID); err != nil {
			return nil, "", "", false, nil, nil, err
		}
	}
	previousState := freshSession.State
	switch {
	case reservation != nil && reservation.identity.SessionIncarnationID != "":
		if err := s.setQueuedSessionRunningForIdentity(ctx, reservation.identity, freshSession); err != nil {
			return nil, "", "", false, nil, nil, err
		}
	case expectedIdentity != nil:
		if err := s.setQueuedSessionRunningForIdentity(ctx, *expectedIdentity, freshSession); err != nil {
			return nil, "", "", false, nil, nil, err
		}
	default:
		s.setSessionRunning(ctx, taskID, sessionID, freshSession)
	}
	// The guarded state transition refreshes freshSession in place, so a
	// competing terminal transition remains visible before turn creation.
	if requireNonterminalSession && isTerminalSessionState(freshSession.State) {
		return nil, "", "", false, nil, nil, newWorkflowAutoStartSessionTerminalizedError(freshSession)
	}
	if isTerminalSessionState(freshSession.State) && freshSession.State != models.TaskSessionStateCompleted {
		return nil, "", "", false, nil, nil, &executor.SessionStateSupersededError{
			SessionID: freshSession.ID,
			State:     freshSession.State,
		}
	}
	turnID, createdTurn, reservedTurn, err := s.startTurnForSessionWithOwnershipChecked(
		ctx, sessionID, reserveTurnUntilDispatch, promptDispatchRecovery,
	)
	if err != nil {
		rollback := promptClaimRollback{previousSessionState: previousState}
		if reservation != nil {
			rollback.sessionIdentity = reservation.identity
		}
		if expectedIdentity != nil {
			rollback.sessionIdentity = *expectedIdentity
		}
		s.rollbackPromptClaimAfterAdmissionFailure(ctx, taskID, sessionID, rollback)
		return nil, "", "", false, nil, nil, fmt.Errorf("persist prompt turn: %w", err)
	}
	if reservedTurn != nil && s.turnService != nil {
		if err := s.turnService.MarkReservedTurnDispatchAttempted(ctx, reservedTurn); err != nil {
			rollback := promptClaimRollback{
				previousSessionState: previousState,
				turnID:               turnID,
				createdTurn:          createdTurn,
				reservedTurn:         reservedTurn,
			}
			if reservation != nil {
				rollback.sessionIdentity = reservation.identity
			}
			if expectedIdentity != nil {
				rollback.sessionIdentity = *expectedIdentity
			}
			s.rollbackPromptClaimAfterAdmissionFailure(ctx, taskID, sessionID, rollback)
			return nil, "", "", false, nil, nil, fmt.Errorf("persist prompt dispatch attempt: %w", err)
		}
	}
	reservation = s.queuedDispatchReservationForEntry(sessionID, claimEntryID)
	rollback := promptClaimRollback{
		previousSessionState: previousState,
		turnID:               turnID,
		createdTurn:          createdTurn,
		reservedTurn:         reservedTurn,
	}
	if reservation != nil {
		rollback.sessionIdentity = reservation.identity
	}
	if expectedIdentity != nil {
		rollback.sessionIdentity = *expectedIdentity
	}
	if claimEntryID != "" {
		rollback.dispatchGuard = admissionGuard
	}
	if err := s.acknowledgePromptClaim(ctx, taskID, sessionID, afterClaim, rollback); err != nil {
		return nil, "", "", false, nil, nil, err
	}
	// A queued reservation becomes replaceable only after the guarded session
	// claim and its identity-bound visible side effects have succeeded.
	if reservation != nil {
		s.markAcceptedDispatchLiveLocked(sessionID, reservation)
	}
	// Remove only the pre-acceptance marker here. Transfer the guard to
	// promptTask for queued dispatches so cancellation cannot supersede this
	// reservation between live promotion and provider acceptance.
	var dispatchGuardRelease func()
	if claimEntryID != "" {
		dispatchGuardRelease = admissionGuard.unlock
		keepDispatchGuard = true
	}
	if claimEntryID != "" {
		s.releaseQueuedDispatchPendingIfCurrent(sessionID, reservation)
	}
	return freshSession, previousState, turnID, createdTurn, reservedTurn, dispatchGuardRelease, nil
}

func (s *Service) validateQueuedPromptDispatch(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	taskID, sessionID string,
	session *models.TaskSession,
) (*models.TaskSession, error) {
	if identity.SessionIncarnationID == "" {
		return session, nil
	}
	if s.messageQueue == nil {
		return nil, messagequeue.ErrSessionIdentityMismatch
	}
	expectedExecutionID, err := s.agentManager.GetExecutionIDForSession(ctx, sessionID)
	if err != nil || expectedExecutionID == "" {
		return nil, executor.ErrExecutionNotFound
	}
	fresh, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if fresh == nil ||
		fresh.TaskID != taskID ||
		fresh.ID != identity.SessionID ||
		fresh.QueueIncarnationID != identity.SessionIncarnationID {
		return nil, messagequeue.ErrSessionIdentityMismatch
	}
	currentExecutionID, err := s.agentManager.GetExecutionIDForSession(ctx, sessionID)
	if err != nil || currentExecutionID != expectedExecutionID {
		return nil, executor.ErrExecutionNotFound
	}
	fresh.AgentExecutionID = expectedExecutionID
	return fresh, nil
}

func (s *Service) validatePromptDispatchOwnership(
	ctx context.Context,
	taskID, sessionID string,
	session *models.TaskSession,
	rollback promptClaimRollback,
	options promptTaskOptions,
	resumeAttempt *resumeAttempt,
) error {
	if err := s.validatePromptAdmissionContext(
		ctx, taskID, sessionID, options.cancellationFence, "prompt admission",
	); err != nil {
		return err
	}
	if s.isSessionResetInProgress(sessionID) ||
		(s.isRouteActionInFlight(sessionID) && !options.allowRouteActionPrompt) {
		return ErrSessionResetInProgress
	}
	if options.lifecyclePrompt {
		if err := s.validateLifecyclePromptSelection(ctx, taskID, sessionID, options.claimEntryID); err != nil {
			return err
		}
	}
	if err := s.validateResumeAttempt(resumeAttempt); err != nil {
		return err
	}
	fresh, err := s.validateQueuedPromptDispatch(ctx, rollback.sessionIdentity, taskID, sessionID, session)
	if err != nil {
		return err
	}
	if fresh == nil || fresh.State != models.TaskSessionStateRunning {
		return ErrSessionResetInProgress
	}
	if options.claimEntryID != "" && !s.isCurrentQueuedDispatch(sessionID, options.claimEntryID) {
		return errQueuedDispatchSuperseded
	}
	var expectedExecutionID string
	if session != nil {
		expectedExecutionID = session.AgentExecutionID
	}
	if err := s.validatePromptExecutionIdentity(ctx, sessionID, expectedExecutionID); err != nil {
		return err
	}
	if err := s.validatePromptTurnOwnership(ctx, sessionID, rollback); err != nil {
		return err
	}
	return s.validateContextCeilingEntry(ctx, taskID)
}

func (s *Service) validatePromptExecutionIdentity(ctx context.Context, sessionID, expectedExecutionID string) error {
	currentExecutionID, err := s.agentManager.GetExecutionIDForSession(ctx, sessionID)
	if err != nil || currentExecutionID == "" ||
		(expectedExecutionID != "" && currentExecutionID != expectedExecutionID) {
		return executor.ErrExecutionNotFound
	}
	return nil
}

func (s *Service) validatePromptTurnOwnership(
	ctx context.Context,
	sessionID string,
	rollback promptClaimRollback,
) error {
	if rollback.turnID == "" || s.turnService == nil {
		return nil
	}
	if rollback.reservedTurn != nil && !rollback.reservedTurnAccepted {
		if s.reservedPromptTurnID(sessionID) == rollback.turnID {
			return nil
		}
		return ErrSessionResetInProgress
	}
	activeTurn, err := s.turnService.GetActiveTurn(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("verify prompt turn before dispatch: %w", err)
	}
	if activeTurn == nil || activeTurn.ID != rollback.turnID {
		return ErrSessionResetInProgress
	}
	return nil
}

func (s *Service) claimLifecycleSessionRunning(
	ctx context.Context,
	taskID, sessionID, claimEntryID string,
) (*models.TaskSession, models.TaskSessionState, string, bool, error) {
	return s.claimLifecycleSessionRunningWithResumeAttempt(ctx, taskID, sessionID, claimEntryID, nil, nil)
}

func (s *Service) claimLifecycleSessionRunningWithResumeAttempt(
	ctx context.Context,
	taskID, sessionID, claimEntryID string,
	resumeAttempt *resumeAttempt,
	cancellationFence *promptCancellationFence,
) (*models.TaskSession, models.TaskSessionState, string, bool, error) {
	lock, release := s.acquireCancelInFlightGuard(sessionID)
	defer release()
	lock.Lock()
	defer lock.Unlock()
	if err := s.validateLifecycleSessionAdmission(ctx, sessionID, resumeAttempt, lock, cancellationFence); err != nil {
		return nil, "", "", false, err
	}
	if err := s.checkSessionRecoveryBlock(ctx, sessionID); err != nil {
		return nil, "", "", false, err
	}
	reservation, claim, err := s.claimLifecyclePrompt(ctx, taskID, sessionID, claimEntryID)
	if err != nil {
		return nil, "", "", false, err
	}
	if err := s.validateClaimedLifecyclePrompt(ctx, sessionID, claimEntryID, resumeAttempt); err != nil {
		s.restoreLifecycleClaimForReservation(ctx, taskID, sessionID, reservation, claim.PreviousState)
		return nil, "", "", false, err
	}
	freshSession, err := s.loadClaimedLifecycleSession(ctx, sessionID, reservation)
	if err != nil {
		s.restoreLifecycleClaimForReservation(ctx, taskID, sessionID, reservation, claim.PreviousState)
		return nil, "", "", false, err
	}
	// Keep the lifecycle admission guard through durable turn creation. A reset
	// that follows this claim must observe this turn and quiesce it before it
	// replaces the provider context.
	turnID, createdTurn, _, err := s.startTurnForSessionWithOwnershipChecked(ctx, sessionID, false, nil)
	if err != nil {
		failureCtx, cancel := (promptTaskOptions{}).failureContext(ctx)
		defer cancel()
		s.restoreLifecycleClaimForReservation(
			failureCtx, taskID, sessionID, reservation, claim.PreviousState,
		)
		return nil, "", "", false, fmt.Errorf("persist lifecycle prompt turn: %w", err)
	}
	s.releaseQueuedDispatchPendingIfCurrent(sessionID, reservation)
	return freshSession, claim.PreviousState, turnID, createdTurn, nil
}

func (s *Service) validateLifecycleSessionAdmission(
	ctx context.Context,
	sessionID string,
	resumeAttempt *resumeAttempt,
	lock *cancelInFlightMutex,
	cancellationFence *promptCancellationFence,
) error {
	// Match ordinary prompt admission: a reset-owned cancellation must reject
	// lifecycle admission before its cancellation wait can observe ctx.Err().
	if s.isSessionResetInProgress(sessionID) {
		return ErrSessionResetInProgress
	}
	if err := s.waitForCancellationWithGuard(ctx, sessionID, lock.Unlock, lock.Lock); err != nil {
		return err
	}
	if s.isSessionResetInProgress(sessionID) {
		return ErrSessionResetInProgress
	}
	if err := s.validateResumeAttempt(resumeAttempt); err != nil {
		return err
	}
	if err := s.validatePromptCancellationFence(sessionID, cancellationFence); err != nil {
		return err
	}
	if s.isRouteActionInFlight(sessionID) {
		return fmt.Errorf("%w, route action is in progress", ErrAgentPromptInProgress)
	}
	return nil
}

func (s *Service) claimLifecyclePrompt(
	ctx context.Context,
	taskID, sessionID, claimEntryID string,
) (*queuedDispatchReservation, models.PromptableTaskSessionClaim, error) {
	if claimEntryID != "" && !s.isCurrentQueuedDispatch(sessionID, claimEntryID) {
		return nil, models.PromptableTaskSessionClaim{}, errQueuedDispatchSuperseded
	}
	if err := s.validateLifecyclePromptSelection(ctx, taskID, sessionID, claimEntryID); err != nil {
		return nil, models.PromptableTaskSessionClaim{}, err
	}
	reservation := s.queuedDispatchReservationForEntry(sessionID, claimEntryID)
	claim, err := s.claimPromptableSessionForIdentity(ctx, taskID, sessionID, reservation)
	if err != nil {
		return nil, models.PromptableTaskSessionClaim{}, fmt.Errorf("%w: %v", errLifecyclePromptClaim, err)
	}
	switch claim.Status {
	case models.PromptableTaskSessionInactive:
		return nil, models.PromptableTaskSessionClaim{}, errLifecyclePromptInactive
	case models.PromptableTaskSessionBusy:
		return nil, models.PromptableTaskSessionClaim{}, fmt.Errorf("%w: lifecycle prompt session is busy", ErrAgentPromptInProgress)
	}
	return reservation, claim, nil
}

func (s *Service) validateClaimedLifecyclePrompt(
	ctx context.Context,
	sessionID, claimEntryID string,
	resumeAttempt *resumeAttempt,
) error {
	if claimEntryID != "" && !s.isCurrentQueuedDispatch(sessionID, claimEntryID) {
		return errQueuedDispatchSuperseded
	}
	if err := s.validateResumeAttempt(resumeAttempt); err != nil {
		return err
	}
	if s.isSessionResetInProgress(sessionID) {
		return ErrSessionResetInProgress
	}
	return nil
}

func (s *Service) loadClaimedLifecycleSession(
	ctx context.Context,
	sessionID string,
	reservation *queuedDispatchReservation,
) (*models.TaskSession, error) {
	freshSession, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || freshSession == nil {
		return nil, errLifecyclePromptInactive
	}
	if !reservation.matchesSessionIdentity(
		freshSession.TaskID,
		freshSession.ID,
		freshSession.QueueIncarnationID,
	) {
		return nil, messagequeue.ErrSessionIdentityMismatch
	}
	return freshSession, nil
}

func (s *Service) claimPromptableSessionForIdentity(
	ctx context.Context,
	taskID, sessionID string,
	reservation *queuedDispatchReservation,
) (models.PromptableTaskSessionClaim, error) {
	if reservation == nil || reservation.identity.SessionIncarnationID == "" {
		return s.repo.ClaimPromptableTaskSessionIfActive(ctx, sessionID)
	}
	return s.repo.ClaimPromptableTaskSessionIfActiveForIdentity(
		ctx,
		reservation.identity.TaskID,
		reservation.identity.SessionID,
		reservation.identity.SessionIncarnationID,
	)
}

func (s *Service) restoreLifecycleClaimForReservation(
	ctx context.Context,
	taskID, sessionID string,
	reservation *queuedDispatchReservation,
	previousState models.TaskSessionState,
) {
	if reservation != nil && reservation.identity.SessionIncarnationID != "" {
		s.restoreLifecycleClaimForIdentity(ctx, reservation.identity, previousState)
		return
	}
	s.restoreLifecycleClaim(ctx, taskID, sessionID, previousState)
}

func (s *Service) restoreLifecycleClaimForIdentity(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	previousState models.TaskSessionState,
) {
	restored, updatedAt, err := s.repo.UpdateTaskSessionStateIfCurrentIdentity(
		ctx,
		identity.TaskID,
		identity.SessionID,
		identity.SessionIncarnationID,
		models.TaskSessionStateRunning,
		previousState,
		"",
	)
	if err != nil {
		s.logger.Error("failed to restore lifecycle prompt session state",
			zap.String("task_id", identity.TaskID),
			zap.String("session_id", identity.SessionID),
			zap.Error(err))
		return
	}
	if !restored {
		return
	}
	session, err := s.repo.GetTaskSession(ctx, identity.SessionID)
	if err != nil || session == nil ||
		session.TaskID != identity.TaskID ||
		session.QueueIncarnationID != identity.SessionIncarnationID {
		return
	}
	s.publishTaskSessionStateChanged(
		ctx,
		identity.TaskID,
		identity.SessionID,
		models.TaskSessionStateRunning,
		previousState,
		"",
		&updatedAt,
		session,
	)
	s.republishTaskActivityOnSettle(
		ctx, identity.TaskID, models.TaskSessionStateRunning, previousState,
	)
}

func (s *Service) validateLifecyclePromptSelection(
	ctx context.Context,
	taskID, sessionID, claimEntryID string,
) error {
	selectedSession, err := s.selectLifecyclePromptSession(ctx, taskID, sessionID, claimEntryID)
	if err != nil || selectedSession == nil {
		if errors.Is(err, errTaskPRNoPromptableSession) {
			reservation := s.queuedDispatchReservationForEntry(sessionID, claimEntryID)
			if reservation != nil && isAgentSubscriptionQueueMessage(reservation.source) {
				return errTaskPRNoPromptableSession
			}
		}
		task, taskErr := s.repo.GetTask(ctx, taskID)
		if taskErr != nil || task == nil || task.ArchivedAt != nil {
			return errLifecyclePromptInactive
		}
		return fmt.Errorf("%w: no promptable lifecycle session", ErrAgentPromptInProgress)
	}
	if selectedSession.ID != sessionID {
		return &lifecyclePromptReselectedError{sessionID: selectedSession.ID}
	}
	return nil
}

// selectLifecyclePromptSession keeps subscription wakes on their subscriber
// or an eligible unwatched replacement. Other lifecycle prompts follow the
// task's current agent session.
func (s *Service) selectLifecyclePromptSession(
	ctx context.Context,
	taskID, sessionID, claimEntryID string,
) (*models.TaskSession, error) {
	reservation := s.queuedDispatchReservationForEntry(sessionID, claimEntryID)
	if reservation != nil && isAgentSubscriptionQueueMessage(reservation.source) {
		return s.selectAgentSubscriptionWakeSession(ctx, sessionID, reservation.source)
	}
	return s.resolveTaskPRAgentSession(ctx, taskID)
}

func (s *Service) validateLifecyclePromptTurn(
	ctx context.Context,
	sessionID, turnID string,
) error {
	if s.isSessionResetInProgress(sessionID) {
		return ErrSessionResetInProgress
	}
	if s.turnService == nil || turnID == "" {
		return nil
	}
	activeTurn, err := s.turnService.GetActiveTurn(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("verify lifecycle prompt turn: %w", err)
	}
	if activeTurn == nil || activeTurn.ID != turnID {
		return ErrSessionResetInProgress
	}
	return nil
}

func (s *Service) restoreLifecycleClaim(
	ctx context.Context,
	taskID, sessionID string,
	previousState models.TaskSessionState,
) {
	s.updateTaskSessionState(ctx, taskID, sessionID, previousState, "", false)
}

// restoreLifecycleClaimForRedispatch restores the pre-claim session state for a
// claim whose queue entry is re-dispatched to the same session. The claim is
// not a client-visible settlement: publishing the transient pre-claim state
// would move a running task out of IN_PROGRESS and clear the activity aggregate
// before the re-dispatch re-claims it.
func (s *Service) restoreLifecycleClaimForRedispatch(
	ctx context.Context,
	taskID, sessionID string,
	rollback promptClaimRollback,
) {
	if identity := rollback.sessionIdentity; identity.SessionIncarnationID != "" {
		if _, _, err := s.repo.UpdateTaskSessionStateIfCurrentIdentity(
			ctx, identity.TaskID, identity.SessionID, identity.SessionIncarnationID,
			models.TaskSessionStateRunning, rollback.previousSessionState, "",
		); err != nil {
			s.logger.Error("failed to restore re-dispatched lifecycle prompt session state",
				zap.String("task_id", identity.TaskID),
				zap.String("session_id", identity.SessionID),
				zap.Error(err))
		}
		return
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		s.logger.Warn("failed to load session for re-dispatched claim restore",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
		return
	}
	s.persistTaskSessionState(ctx, sessionID, session, rollback.previousSessionState, "")
}

func (s *Service) recheckPromptableWithForegroundClaim(
	taskID, sessionID string,
	state models.TaskSessionState,
	claim *foregroundClaim,
) error {
	if claim == nil {
		return s.checkSessionPromptable(taskID, sessionID, state)
	}
	if state != models.TaskSessionStateRunning {
		// ensureSessionRunning may resume the agent after this prompt claimed a
		// background-idle RUNNING session. AgentBootReady advances the durable
		// state to WAITING_FOR_INPUT before dispatch; keep the valid claim across
		// that expected transition while still rejecting terminal or otherwise
		// non-promptable states.
		if err := s.checkSessionPromptable(taskID, sessionID, state); err != nil {
			return err
		}
	}
	if !s.isForegroundClaimCurrent(sessionID, claim) {
		return fmt.Errorf("%w, please wait for completion", ErrAgentPromptInProgress)
	}
	return nil
}

// checkSessionPromptable returns nil when the session's state accepts a new
// prompt. RUNNING is rejected with ErrAgentPromptInProgress; any other
// non-acceptable state (STARTING / CREATED / FAILED / CANCELLED) is rejected
// with ErrSessionNotPromptable so callers can distinguish "wait for the
// current turn" from "this session is not in a state where it can take a
// prompt". IDLE is acceptable: office sessions intentionally park in IDLE
// between turns (agent torn down, ACP session preserved) and the next prompt
// resumes them — see ensureSessionRunning.
func (s *Service) checkSessionPromptable(taskID, sessionID string, state models.TaskSessionState) error {
	switch state {
	case models.TaskSessionStateWaitingForInput,
		models.TaskSessionStateCompleted,
		models.TaskSessionStateIdle:
		return nil
	case models.TaskSessionStateRunning:
		// Every RUNNING turn is busy until it settles. Detached background jobs
		// remain inspectable without relaxing prompt admission.
		s.logger.Warn("rejected prompt while agent is already running",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("session_state", string(state)))
		return fmt.Errorf("%w, please wait for completion", ErrAgentPromptInProgress)
	default:
		s.logger.Warn("rejected prompt: session not ready for input",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("session_state", string(state)))
		return fmt.Errorf("%w: session is in %s state", ErrSessionNotPromptable, state)
	}
}

// handlePromptError reverts session state, logs the failure, transitions the
// task to REVIEW for non-transient errors, and completes the in-flight turn.
// Returns the (possibly remapped) error for the caller to surface.
func (s *Service) handlePromptError(ctx context.Context, taskID, sessionID string, previousSessionState models.TaskSessionState, err error) error {
	var retainedFailure *lifecycle.RetainedPromptFailureError
	if errors.As(err, &retainedFailure) {
		return err
	}
	if isTransientPromptError(err) && s.isSessionResetInProgress(sessionID) {
		s.logger.Warn("prompt deferred while session reset is in progress; retry expected",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
		err = ErrSessionResetInProgress
	} else if isPromptAdmissionDeferredError(err) {
		s.logger.Info("prompt admission deferred while an interaction is pending",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
	} else if errors.Is(err, lifecycle.ErrPromptCancelledBeforeDispatch) {
		s.logger.Info("prompt stopped before dispatch",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID))
	} else {
		s.logger.Error("prompt failed",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
	}
	// Revert session state so it doesn't stay stuck in RUNNING. Route through the
	// wrapper so WS subscribers are notified — the UI relies on the
	// session.state_changed broadcast to flip the composer/pause button out of
	// "Agent is running". The wrapper's terminal-state guard is also correct here:
	// if a concurrent agent-failure handler moved the session to FAILED we don't
	// want to overwrite that with previousSessionState. Do NOT pass the preloaded
	// `session` — the wrapper must re-read the row to see any such concurrent
	// terminal transition; the stale pre-RUNNING snapshot would defeat the guard.
	// allowWakeFromWaiting=false — this is a revert away from RUNNING, never a
	// wake transition; the flag only matters when going WAITING_FOR_INPUT → RUNNING.
	s.updateTaskSessionState(ctx, taskID, sessionID, previousSessionState, "", false)
	// ErrCancelEscalated means the user cancelled and the lifecycle manager had to
	// force-unblock a hung agent. ErrPromptCancelledBeforeDispatch means the
	// cancel arrived before the agent received the prompt. Service.CancelAgent owns the cancel reconcile
	// (session → WAITING_FOR_INPUT, task → REVIEW, cancel message, complete
	// turn); skip the REVIEW write here so we don't race that path with a
	// duplicate update.
	// A short transient provider error is owned by the async
	// retry-with-backoff path (handleTransientFailure), which keeps the task
	// in progress while it retries — so don't flap it to REVIEW here.
	if !isPromptAdmissionDeferredError(err) &&
		!errors.Is(err, lifecycle.ErrUncertainPromptDelivery) &&
		!isSessionRecoveryRequiredError(err) &&
		!isTransientPromptError(err) && !errors.Is(err, lifecycle.ErrCancelEscalated) &&
		!errors.Is(err, lifecycle.ErrPromptCancelledBeforeDispatch) &&
		!routingerr.IsTransientProviderError(err.Error()) {
		s.writeTaskReviewState(ctx, taskID, sessionID)
	}
	if !errors.Is(err, lifecycle.ErrUncertainPromptDelivery) {
		s.completeTurnForSession(ctx, sessionID)
	}
	return err
}

// trySwitchModel handles model switching for a prompt. Returns (result, true, nil) if a switch was
// performed, (nil, false, err) on error, or (nil, false, nil) if no switch was needed.
func modelSwitchRequired(session *models.TaskSession, model string) bool {
	if model == "" || session == nil {
		return false
	}
	var currentModel string
	if session.AgentProfileSnapshot != nil {
		if m, ok := session.AgentProfileSnapshot["model"].(string); ok {
			currentModel = m
		}
	}
	return currentModel != model
}

func (s *Service) trySwitchModel(ctx context.Context, taskID, sessionID, model, effectivePrompt string, session *models.TaskSession) (*PromptResult, bool, error) {
	return s.trySwitchModelWithDispatchCallbacks(ctx, taskID, sessionID, model, effectivePrompt, session, nil, nil)
}

func (s *Service) trySwitchModelWithDispatchCallbacks(
	ctx context.Context,
	taskID, sessionID, model, effectivePrompt string,
	session *models.TaskSession,
	onDispatched func(executionID string),
	onFailure func(),
) (*PromptResult, bool, error) {
	return s.trySwitchModelWithAdmissionCallbacks(
		ctx, taskID, sessionID, model, effectivePrompt, nil, session, nil, onDispatched, onFailure, nil,
	)
}

func (s *Service) trySwitchModelWithAdmissionCallbacks(
	ctx context.Context,
	taskID, sessionID, model, effectivePrompt string, attachments []v1.MessageAttachment,
	session *models.TaskSession,
	beforeAdmission func(executionID string) error,
	onDispatched func(executionID string),
	onFailure func(),
	releaseModelSwitchAttemptGuard func(),
) (*PromptResult, bool, error) {
	if !modelSwitchRequired(session, model) {
		return nil, false, nil
	}
	var currentModel string
	if session.AgentProfileSnapshot != nil {
		if m, ok := session.AgentProfileSnapshot["model"].(string); ok {
			currentModel = m
		}
	}
	s.logger.Info("switching model",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID),
		zap.String("from", currentModel),
		zap.String("to", model))
	switchCtx := context.WithoutCancel(ctx)
	switchResult, err := s.executor.SwitchModelWithAdmissionCallbacks(
		switchCtx, taskID, sessionID, model, effectivePrompt, attachments, beforeAdmission, onDispatched, onFailure,
		releaseModelSwitchAttemptGuard,
	)
	if err != nil {
		return nil, true, fmt.Errorf("model switch failed: %w", err)
	}
	s.runtimeModelBySession.Store(sessionID, model)
	if switchResult.StopReason == "model_switched_in_place" {
		// Agent is still running with the new model — let PromptTask send the prompt normally.
		// Invalidate the message creator's model cache so the next message picks up the new model.
		if s.messageCreator != nil {
			s.messageCreator.InvalidateModelCache(sessionID)
		}
		if releaseModelSwitchAttemptGuard != nil {
			releaseModelSwitchAttemptGuard()
		}
		return nil, false, nil
	}
	s.startTurnForSession(ctx, sessionID)
	s.setSessionRunning(ctx, taskID, sessionID, session)
	return &PromptResult{
		StopReason:   switchResult.StopReason,
		AgentMessage: switchResult.AgentMessage,
	}, true, nil
}

// RespondToPermission is the existing web/internal compatibility entry point.
// Option selections use the same strict audited service as external MCP;
// dismissal uses a separate generation-safe internal cancellation operation.
func (s *Service) RespondToPermission(ctx context.Context, taskID, sessionID, requestID, pendingID, optionID string, cancelled, rejected bool) error {
	_ = rejected // The immutable provider option kind determines rejection.
	request := ResolveAgentPermissionRequest{
		TaskID: taskID, SessionID: sessionID, RequestID: requestID,
		PendingID: pendingID, OptionID: optionID, Source: models.PermissionSourceWeb,
	}
	if cancelled {
		return s.cancelAgentPermission(ctx, request)
	}
	_, err := s.ResolveAgentPermission(ctx, request)
	return err
}

// CancelAgentPermission dismisses one live permission request on the same
// generation-safe path as RespondToPermission. Unlike that wrapper, the caller
// supplies Source and ActorKind, so the audit record names who dismissed it.
func (s *Service) CancelAgentPermission(ctx context.Context, request ResolveAgentPermissionRequest) error {
	return s.cancelAgentPermission(ctx, request)
}

// DrainQueuedMessage dispatches one queued message for a session that is ready
// for input. It is intentionally one-at-a-time: each successful prompt will
// complete its own turn and then drain the next entry through handleAgentReady.
func (s *Service) DrainQueuedMessage(ctx context.Context, sessionID string) (bool, error) {
	if sessionID == "" {
		return false, fmt.Errorf("session_id is required")
	}
	// Acquire the guard *before* checking promptability, not after: check-
	// then-lock would leave a gap where a concurrent
	// QueueAndInterruptForPeerMessage (or another drain) changes the
	// session's state between this call's check and its take, letting a
	// manual drain request race a parent interrupt for the same entry —
	// see the Service.cancelInFlight field doc comment. A blocking Lock
	// (not a TryLock skip) is deliberate: unlike handleAgentReady /
	// handleAgentBootReady (where a losing side can rely on the winning
	// side's own take-and-dispatch, or a future turn's own agent.ready, to
	// retry), a manual drain request has no other future trigger —
	// skipping here could strand an already-queued message instead of
	// just reporting an accurate "not promptable right now".
	lock, release := s.acquireCancelInFlightGuard(sessionID)
	defer release()
	lock.Lock()
	guardLocked := true
	defer func() {
		if guardLocked {
			lock.Unlock()
		}
	}()
	for s.isCancelInFlight(sessionID) {
		lock.Unlock()
		guardLocked = false
		if err := s.waitForCancelInFlight(ctx, sessionID); err != nil {
			return false, err
		}
		lock.Lock()
		guardLocked = true
	}

	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return false, fmt.Errorf("failed to get session: %w", err)
	}
	if err := s.checkSessionPromptable(session.TaskID, sessionID, session.State); err != nil {
		return false, err
	}
	if s.sessionHasPendingClarification(ctx, sessionID) ||
		s.sessionHasLivePendingPermission(ctx, sessionID) {
		return false, ErrSessionNotPromptable
	}
	if s.messageQueue == nil {
		return false, errors.New("message queue is not configured")
	}
	if err := s.messageQueue.SetAutoRun(ctx, sessionID, true); err != nil {
		return false, fmt.Errorf("resume queue Auto-run: %w", err)
	}
	return s.drainQueuedMessageForPromptableSessionLockedAsExplicitRequest(ctx, sessionID), nil
}

// SessionHasPendingUserInput reports whether an open user question or a live
// foreground permission currently blocks ordinary queued prompt delivery.
// It is read-only and shares the same barriers used before queue drains.
func (s *Service) SessionHasPendingUserInput(ctx context.Context, sessionID string) bool {
	return s.sessionHasPendingClarification(ctx, sessionID) || s.sessionHasLivePendingPermission(ctx, sessionID)
}

// DrainQueuedMessageIfAutoRun dispatches one queued message only when the
// persisted Auto-run policy is already enabled. Unlike DrainQueuedMessage, it
// never changes the policy as a side effect.
func (s *Service) DrainQueuedMessageIfAutoRun(ctx context.Context, sessionID string) (bool, error) {
	if sessionID == "" {
		return false, fmt.Errorf("session_id is required")
	}
	lock, release := s.acquireCancelInFlightGuard(sessionID)
	defer release()
	lock.Lock()
	defer lock.Unlock()
	return s.drainQueuedMessageIfAutoRunLocked(ctx, sessionID)
}

// drainQueuedMessageIfAutoRunLocked is DrainQueuedMessageIfAutoRun's body; the
// caller holds sessionID's cancel-in-flight guard.
func (s *Service) drainQueuedMessageIfAutoRunLocked(ctx context.Context, sessionID string) (bool, error) {
	return s.drainQueuedMessageIfAutoRunLockedWithRequiredExecution(ctx, sessionID, "")
}

func (s *Service) drainQueuedMessageIfAutoRunLockedWithRequiredExecution(
	ctx context.Context,
	sessionID, requiredExecutionID string,
) (bool, error) {
	if s.isCancelInFlight(sessionID) || s.isQueuedDispatchInFlight(sessionID) {
		return false, nil
	}
	if s.sessionHasPendingClarification(ctx, sessionID) ||
		s.sessionHasLivePendingPermission(ctx, sessionID) {
		return false, nil
	}
	if s.messageQueue == nil {
		return false, errors.New("message queue is not configured")
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return false, fmt.Errorf("failed to get session: %w", err)
	}
	if err := s.checkSessionPromptable(session.TaskID, sessionID, session.State); err != nil {
		return false, nil
	}
	outcome := s.drainQueuedMessageForPromptableSessionLockedWithRequiredExecution(
		ctx, sessionID, requiredExecutionID,
	)
	return outcome == queueDrainDispatched, nil
}

// DrainQueuedMessageForSession dispatches one message only for the exact session incarnation.
func (s *Service) DrainQueuedMessageForSession(ctx context.Context, identity messagequeue.QueueSessionIdentity) (bool, error) {
	if identity.TaskID == "" || identity.SessionID == "" || identity.SessionIncarnationID == "" {
		return false, messagequeue.ErrSessionIdentityMismatch
	}
	lock, release := s.acquireCancelInFlightGuard(identity.SessionID)
	defer release()
	lock.Lock()
	guardLocked := true
	defer func() {
		if guardLocked {
			lock.Unlock()
		}
	}()
	for s.isCancelInFlight(identity.SessionID) {
		lock.Unlock()
		guardLocked = false
		if err := s.waitForCancelInFlight(ctx, identity.SessionID); err != nil {
			return false, err
		}
		lock.Lock()
		guardLocked = true
	}
	session, err := s.repo.GetTaskSession(ctx, identity.SessionID)
	if err != nil {
		return false, fmt.Errorf("failed to get session: %w", err)
	}
	if session == nil || session.TaskID != identity.TaskID {
		return false, messagequeue.ErrSessionIdentityMismatch
	}
	if err := s.checkSessionPromptable(identity.TaskID, identity.SessionID, session.State); err != nil {
		return false, err
	}
	if s.sessionHasPendingClarification(ctx, identity.SessionID) ||
		s.sessionHasLivePendingPermission(ctx, identity.SessionID) {
		return false, ErrSessionNotPromptable
	}
	if s.messageQueue == nil {
		return false, errors.New("message queue is not configured")
	}
	if err := s.messageQueue.SetAutoRunForSession(ctx, identity, true); err != nil {
		return false, fmt.Errorf("resume queue Auto-run: %w", err)
	}
	return s.drainQueuedMessageForPromptableSessionLockedForIdentity(ctx, identity)
}

// SetQueueAutoRun persists the queue policy and, when enabling an eligible
// session, immediately attempts the FIFO head. It never cancels an active turn
// and treats busy, clarification, and lifecycle guards as a successful armed
// policy with no immediate dispatch.
func (s *Service) SetQueueAutoRun(ctx context.Context, sessionID string, enabled bool) (bool, bool, error) {
	if sessionID == "" {
		return false, false, errors.New("session_id is required")
	}
	if s.messageQueue == nil {
		return false, false, errors.New("message queue is not configured")
	}
	lock, release := s.acquireCancelInFlightGuard(sessionID)
	defer release()
	lock.Lock()
	defer lock.Unlock()

	if err := s.messageQueue.SetAutoRun(ctx, sessionID, enabled); err != nil {
		return false, false, fmt.Errorf("set queue Auto-run: %w", err)
	}
	if enabled {
		s.releaseWakeupHoldForQueueSwitch(ctx, sessionID)
		s.signalCeilingSweep()
	}
	if !enabled || s.isCancelInFlight(sessionID) || s.isQueuedDispatchInFlight(sessionID) {
		return s.messageQueue.GetStatus(ctx, sessionID).AutoRun, false, nil
	}
	if s.sessionHasPendingClarification(ctx, sessionID) ||
		s.sessionHasLivePendingPermission(ctx, sessionID) {
		return s.messageQueue.GetStatus(ctx, sessionID).AutoRun, false, nil
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return s.messageQueue.GetStatus(ctx, sessionID).AutoRun, false, fmt.Errorf("load session for queue Auto-run: %w", err)
	}
	if err := s.checkSessionPromptable(session.TaskID, sessionID, session.State); err != nil {
		if isSessionBusyError(err) {
			return s.messageQueue.GetStatus(ctx, sessionID).AutoRun, false, nil
		}
		return s.messageQueue.GetStatus(ctx, sessionID).AutoRun, false, err
	}
	dispatched := s.drainQueuedMessageForPromptableSessionLocked(ctx, sessionID)
	return s.messageQueue.GetStatus(ctx, sessionID).AutoRun, dispatched, nil
}

func (s *Service) queueAutoRunDrainBlocked(sessionID string) bool {
	return s.isCancelInFlight(sessionID) ||
		s.isQueuedDispatchInFlight(sessionID)
}

// SetQueueAutoRunForSession persists policy and dispatches only for the exact session incarnation.
func (s *Service) SetQueueAutoRunForSession(ctx context.Context, identity messagequeue.QueueSessionIdentity, enabled bool) (bool, bool, error) {
	if identity.TaskID == "" || identity.SessionID == "" || identity.SessionIncarnationID == "" {
		return false, false, messagequeue.ErrSessionIdentityMismatch
	}
	if s.messageQueue == nil {
		return false, false, errors.New("message queue is not configured")
	}
	lock, release := s.acquireCancelInFlightGuard(identity.SessionID)
	defer release()
	lock.Lock()
	defer lock.Unlock()

	if err := s.messageQueue.SetAutoRunForSession(ctx, identity, enabled); err != nil {
		return false, false, fmt.Errorf("set queue Auto-run: %w", err)
	}
	if enabled {
		s.releaseWakeupHoldForQueueSwitch(ctx, identity.SessionID)
		s.signalCeilingSweep()
	}
	if !enabled || s.queueAutoRunDrainBlocked(identity.SessionID) {
		return enabled, false, nil
	}
	if s.sessionHasPendingClarification(ctx, identity.SessionID) ||
		s.sessionHasLivePendingPermission(ctx, identity.SessionID) {
		return enabled, false, nil
	}
	session, err := s.repo.GetTaskSession(ctx, identity.SessionID)
	if err != nil {
		return enabled, false, fmt.Errorf("load session for queue Auto-run: %w", err)
	}
	if session == nil || session.TaskID != identity.TaskID {
		return enabled, false, messagequeue.ErrSessionIdentityMismatch
	}
	if err := s.checkSessionPromptable(identity.TaskID, identity.SessionID, session.State); err != nil {
		if isSessionBusyError(err) {
			return enabled, false, nil
		}
		return enabled, false, err
	}
	dispatched, err := s.drainQueuedMessageForPromptableSessionLockedForIdentity(ctx, identity)
	return enabled, dispatched, err
}

func (s *Service) resolveQueueIdentityForSession(
	ctx context.Context,
	session *models.TaskSession,
) (messagequeue.QueueSessionIdentity, error) {
	if s.messageQueue == nil || session == nil || session.ID == "" || session.TaskID == "" {
		return messagequeue.QueueSessionIdentity{}, messagequeue.ErrSessionIdentityMismatch
	}
	identity, err := s.messageQueue.ResolveSessionIdentity(ctx, session.TaskID, session.ID)
	if err != nil {
		return messagequeue.QueueSessionIdentity{}, err
	}
	if session.QueueIncarnationID != "" &&
		session.QueueIncarnationID != identity.SessionIncarnationID {
		return messagequeue.QueueSessionIdentity{}, messagequeue.ErrSessionIdentityMismatch
	}
	return identity, nil
}

func (s *Service) drainQueuedMessageForPromptableSessionForIdentity(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
) (bool, error) {
	lock, release := s.acquireCancelInFlightGuard(identity.SessionID)
	defer release()
	lock.Lock()
	defer lock.Unlock()
	if s.isCancelInFlight(identity.SessionID) {
		return false, nil
	}
	session, err := s.repo.GetTaskSession(ctx, identity.SessionID)
	if err != nil {
		return false, err
	}
	if session == nil ||
		session.TaskID != identity.TaskID ||
		session.QueueIncarnationID != identity.SessionIncarnationID {
		return false, messagequeue.ErrSessionIdentityMismatch
	}
	if err := s.checkSessionRecoveryBlock(ctx, identity.SessionID); err != nil {
		return false, err
	}
	if err := s.checkSessionPromptable(identity.TaskID, identity.SessionID, session.State); err != nil {
		if isSessionBusyError(err) {
			return false, nil
		}
		return false, err
	}
	if s.sessionHasPendingClarification(ctx, identity.SessionID) ||
		s.sessionHasLivePendingPermission(ctx, identity.SessionID) {
		return false, nil
	}
	return s.drainQueuedMessageForPromptableSessionLockedForIdentity(ctx, identity)
}

func (s *Service) drainQueuedMessageForPromptableSessionLockedForIdentity(ctx context.Context, identity messagequeue.QueueSessionIdentity) (bool, error) {
	if s.startupRound(identity.SessionID) != nil {
		return false, nil
	}
	if s.builtinApplicationBlocksQueue(ctx, identity.SessionID) {
		return false, nil
	}
	if s.isCancelInFlight(identity.SessionID) || s.isQueuedDispatchInFlight(identity.SessionID) {
		return false, nil
	}
	if s.sessionHasLivePendingPermission(ctx, identity.SessionID) {
		return false, nil
	}
	if err := s.checkSessionRecoveryBlock(ctx, identity.SessionID); err != nil {
		return false, err
	}
	if s.queueDrainBlockedByDynamicRoute(ctx, identity.SessionID) {
		return false, nil
	}
	if s.isInitialTaskBriefDispatchPending(identity.SessionID) {
		return false, nil
	}
	if s.resumeAttemptStore().holdsInitialPromptForSession(identity.SessionID) {
		return false, nil
	}
	if _, moving := s.deferredMoveDrains.Load(identity); moving {
		return false, nil
	}
	queuedMsg, ok, autoRun, err := s.messageQueue.ReserveQueuedWithAutoRunForSession(ctx, identity)
	if err != nil {
		return false, err
	}
	if !autoRun {
		return false, nil
	}
	return s.dispatchTakenQueuedMessageForSession(ctx, identity, queuedMsg, ok), nil
}

// cancelInFlightGuard is a per-session mutex serializing cancel/interrupt/
// queue-take decisions (see the Service.cancelInFlight field doc comment),
// paired with a reference count so the registry can safely reclaim the
// entry once every acquirer has released it — refs is guarded by
// Service.cancelInFlightMu, never by mu itself, since mu can be held for
// the caller's whole critical section while refs bookkeeping must stay
// brief and independent of that.
type cancelInFlightGuard struct {
	mu   *cancelInFlightMutex
	refs int
}

type taskSessionErrorGuard struct {
	mu   sync.Mutex
	refs int
}

func (s *Service) acquireTaskSessionErrorGuard(taskID string) (*sync.Mutex, func()) {
	s.taskSessionErrorLocksMu.Lock()
	if s.taskSessionErrorLocks == nil {
		s.taskSessionErrorLocks = make(map[string]*taskSessionErrorGuard)
	}
	guard, ok := s.taskSessionErrorLocks[taskID]
	if !ok {
		guard = &taskSessionErrorGuard{}
		s.taskSessionErrorLocks[taskID] = guard
	}
	guard.refs++
	s.taskSessionErrorLocksMu.Unlock()

	var released bool
	release := func() {
		if released {
			return
		}
		released = true
		s.taskSessionErrorLocksMu.Lock()
		guard.refs--
		if guard.refs == 0 {
			delete(s.taskSessionErrorLocks, taskID)
		}
		s.taskSessionErrorLocksMu.Unlock()
	}
	return &guard.mu, release
}

type cancellationKind string

const (
	cancellationKindExplicit     cancellationKind = "explicit"
	cancellationKindSilent       cancellationKind = "silent"
	cancellationKindPeer         cancellationKind = "peer"
	cancellationKindInternal     cancellationKind = "internal"
	cancellationKindQueueSendNow cancellationKind = "queue_send_now"
	cancellationOperationTTL                      = 30 * time.Second
)

type cancellationIdentity struct {
	executionID      string
	promptGeneration uint64
	activityEpoch    uint64
	turnID           string
}

type cancelOperation struct {
	done                       chan struct{}
	joined                     chan struct{}
	joinObserved               bool
	err                        error
	providerCancelErr          error
	providerCancelOutcomeReady bool
	projectionRelease          func()
	kind                       cancellationKind
	identity                   cancellationIdentity
	identityReady              bool
	expectedTurnID             string
	expectedTurnReady          bool
	completionEligible         bool
	completionEligibilityReady bool
	actions                    []*cancellationAction
	nextAction                 int
	explicitReconcileOnce      sync.Once
	explicitReconcileErr       error
}

// cancellationAction is source-specific work that must run after the shared
// lifecycle cancellation/reconciliation, but before the coordinator releases
// the operation to other state-mutating paths. The action runs while holding
// the session guard, so a manual drain or ready event cannot slip between the
// shared cancel and the source's own queue/visible-message decision.
type cancellationAction struct {
	done       chan struct{}
	run        func(context.Context, *cancelOperation) (bool, error)
	dispatched bool
	err        error
}

// acquireCancelInFlightGuard returns the shared per-session mutex guarding
// cancel/interrupt/queue-take decisions for sessionID, creating one if it
// doesn't exist yet and registering the caller's reference to it. Callers
// MUST call the returned release func exactly once when done with the
// mutex — whether or not they actually acquired it (e.g. a TryLock that
// returned false still needs release to drop its reference). Pairing every
// acquire with a release is what keeps cancelInFlight bounded by
// concurrently-active sessions: once refs drops to zero the entry is
// deleted from the map instead of accumulating one permanent entry per
// session ever created.
func (s *Service) acquireCancelInFlightGuard(sessionID string) (*cancelInFlightMutex, func()) {
	s.cancelInFlightMu.Lock()
	if s.cancelInFlight == nil {
		s.cancelInFlight = make(map[string]*cancelInFlightGuard)
	}
	guard, ok := s.cancelInFlight[sessionID]
	if !ok {
		guard = &cancelInFlightGuard{mu: newCancelInFlightMutex()}
		s.cancelInFlight[sessionID] = guard
	}
	guard.refs++
	s.cancelInFlightMu.Unlock()

	var released bool
	release := func() {
		if released {
			return
		}
		released = true
		s.cancelInFlightMu.Lock()
		guard.refs--
		if guard.refs == 0 {
			delete(s.cancelInFlight, sessionID)
		}
		s.cancelInFlightMu.Unlock()
	}
	return guard.mu, release
}

// lockedCancelInFlightGuard keeps the yield/reacquire protocol in one place
// for operations that must release the session guard around lifecycle I/O.
type lockedCancelInFlightGuard struct {
	mutex      *cancelInFlightMutex
	releaseRef func()
	locked     bool
}

type cancelInFlightGuardHeldContextKey struct{}
type cancelInFlightGuardSessionContextKey struct{}

// This marker preserves replacement-owner claim access when a resume attempt
// clears the broader session-guard marker from its lifecycle context.
type executionReplacementStopOwnerGuardSessionContextKey struct{}

func withCancelInFlightGuardHeld(ctx context.Context) context.Context {
	return context.WithValue(ctx, cancelInFlightGuardHeldContextKey{}, true)
}

func cancelInFlightGuardHeld(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	held, _ := ctx.Value(cancelInFlightGuardHeldContextKey{}).(bool)
	return held
}

// withCancelInFlightGuardHeldForSession scopes ownership to the guarded session.
func withCancelInFlightGuardHeldForSession(ctx context.Context, sessionID string) context.Context {
	return context.WithValue(withCancelInFlightGuardHeld(ctx), cancelInFlightGuardSessionContextKey{}, sessionID)
}

func cancelInFlightGuardHeldForSession(ctx context.Context, sessionID string) bool {
	if sessionID == "" || !cancelInFlightGuardHeld(ctx) {
		return false
	}
	owner, _ := ctx.Value(cancelInFlightGuardSessionContextKey{}).(string)
	return owner == sessionID
}

func withExecutionReplacementStopOwnerGuardHeldForSession(ctx context.Context, sessionID string) context.Context {
	return context.WithValue(ctx, executionReplacementStopOwnerGuardSessionContextKey{}, sessionID)
}

func executionReplacementStopOwnerGuardHeldForSession(ctx context.Context, sessionID string) bool {
	if ctx == nil || sessionID == "" {
		return false
	}
	owner, _ := ctx.Value(executionReplacementStopOwnerGuardSessionContextKey{}).(string)
	return owner == sessionID
}

func (s *Service) lockCancelInFlightGuard(sessionID string) *lockedCancelInFlightGuard {
	mutex, release := s.acquireCancelInFlightGuard(sessionID)
	mutex.Lock()
	return &lockedCancelInFlightGuard{mutex: mutex, releaseRef: release, locked: true}
}

func (g *lockedCancelInFlightGuard) unlock() {
	if g == nil || !g.locked {
		return
	}
	g.mutex.Unlock()
	g.locked = false
}

func (g *lockedCancelInFlightGuard) relock() {
	if g == nil || g.locked {
		return
	}
	g.mutex.Lock()
	g.locked = true
}

func (g *lockedCancelInFlightGuard) relockWithContext(ctx context.Context) error {
	if g == nil || g.locked {
		return nil
	}
	if err := lockMutexWithContext(ctx, g.mutex); err != nil {
		return err
	}
	g.locked = true
	return nil
}

func (g *lockedCancelInFlightGuard) release() {
	if g == nil || g.releaseRef == nil {
		return
	}
	g.unlock()
	g.releaseRef()
	g.releaseRef = nil
}

func (s *Service) lockCancelInFlightGuardWithContext(
	ctx context.Context,
	sessionID string,
) (*lockedCancelInFlightGuard, error) {
	mutex, release := s.acquireCancelInFlightGuard(sessionID)
	if err := lockMutexWithContext(ctx, mutex); err != nil {
		release()
		return nil, err
	}
	return &lockedCancelInFlightGuard{mutex: mutex, releaseRef: release, locked: true}, nil
}

func lockMutexWithContext(ctx context.Context, mutex *cancelInFlightMutex) error {
	return mutex.LockContext(ctx)
}

func (s *Service) lockCancelInFlightGuardAfterCancellation(
	ctx context.Context,
	sessionID string,
) (*lockedCancelInFlightGuard, error) {
	for {
		guard, err := s.lockCancelInFlightGuardWithContext(ctx, sessionID)
		if err != nil {
			return nil, err
		}
		operation := s.currentCancellation(sessionID)
		if operation == nil {
			return guard, nil
		}
		guard.release()
		if err := operation.wait(ctx); err != nil {
			return nil, err
		}
	}
}

// claimCancellation establishes the single owner for every cancellation source
// targeting one session. The operation stays registered until its owner has
// finished lifecycle cancellation and source-specific reconciliation.
func (s *Service) claimCancellation(sessionID string, kind cancellationKind) (*cancelOperation, bool) {
	operation, owner, _ := s.claimCancellationWithAction(sessionID, kind, nil)
	return operation, owner
}

func (s *Service) claimCancellationWithAction(
	sessionID string,
	kind cancellationKind,
	action func(context.Context, *cancelOperation) (bool, error),
) (*cancelOperation, bool, *cancellationAction) {
	s.cancellationOperationsMu.Lock()
	defer s.cancellationOperationsMu.Unlock()
	if s.cancellationOperations == nil {
		s.cancellationOperations = make(map[string]*cancelOperation)
	}
	if operation, ok := s.cancellationOperations[sessionID]; ok {
		operation.markJoinedLocked()
		if action == nil {
			return operation, false, nil
		}
		registered := &cancellationAction{done: make(chan struct{}), run: action}
		operation.actions = append(operation.actions, registered)
		return operation, false, registered
	}
	operation := &cancelOperation{done: make(chan struct{}), joined: make(chan struct{}), kind: kind}
	var registered *cancellationAction
	if action != nil {
		registered = &cancellationAction{done: make(chan struct{}), run: action}
		operation.actions = append(operation.actions, registered)
	}
	s.cancellationOperations[sessionID] = operation
	return operation, true, registered
}

// claimCancellationWithActionExclusive establishes a cancellation owner only
// when no source is already active for the session. Send Now uses this stricter
// variant because joining an explicit cancel (or another Send Now click) would
// otherwise let the shared cancellation finish with the wrong source
// semantics. The accepted result is false when a caller must fail closed.
func (s *Service) claimCancellationWithActionExclusive(
	sessionID string,
	kind cancellationKind,
	action func(context.Context, *cancelOperation) (bool, error),
) (*cancelOperation, bool, *cancellationAction, bool) {
	s.cancellationOperationsMu.Lock()
	defer s.cancellationOperationsMu.Unlock()
	if s.cancellationOperations == nil {
		s.cancellationOperations = make(map[string]*cancelOperation)
	}
	if operation, ok := s.cancellationOperations[sessionID]; ok {
		return operation, false, nil, false
	}
	operation := &cancelOperation{done: make(chan struct{}), joined: make(chan struct{}), kind: kind}
	var registered *cancellationAction
	if action != nil {
		registered = &cancellationAction{done: make(chan struct{}), run: action}
		operation.actions = append(operation.actions, registered)
	}
	s.cancellationOperations[sessionID] = operation
	return operation, true, registered, true
}

func (s *Service) claimExplicitCancellation(
	sessionID string,
	action func(context.Context, *cancelOperation) (bool, error),
) (*cancelOperation, bool, *cancellationAction) {
	s.cancellationOperationsMu.Lock()
	defer s.cancellationOperationsMu.Unlock()
	if s.cancellationOperations == nil {
		s.cancellationOperations = make(map[string]*cancelOperation)
	}
	if operation, ok := s.cancellationOperations[sessionID]; ok {
		if operation.kind == cancellationKindQueueSendNow {
			return operation, false, nil
		}
		operation.markJoinedLocked()
		if operation.kind == cancellationKindExplicit || action == nil {
			return operation, false, nil
		}
		registered := &cancellationAction{done: make(chan struct{}), run: action}
		operation.actions = append(operation.actions, registered)
		return operation, false, registered
	}
	operation := &cancelOperation{
		done:   make(chan struct{}),
		joined: make(chan struct{}),
		kind:   cancellationKindExplicit,
	}
	s.cancellationOperations[sessionID] = operation
	return operation, true, nil
}

// markJoinedLocked records that another accepted cancellation source has
// attached to this operation. cancellationOperationsMu must be held.
func (operation *cancelOperation) markJoinedLocked() {
	if operation == nil || operation.joinObserved {
		return
	}
	operation.joinObserved = true
	close(operation.joined)
}

func (s *Service) currentCancellation(sessionID string) *cancelOperation {
	s.cancellationOperationsMu.Lock()
	defer s.cancellationOperationsMu.Unlock()
	return s.cancellationOperations[sessionID]
}

func (s *Service) setCancellationIdentity(sessionID string, operation *cancelOperation, identity cancellationIdentity) {
	s.cancellationOperationsMu.Lock()
	defer s.cancellationOperationsMu.Unlock()
	if current := s.cancellationOperations[sessionID]; current == operation {
		operation.identity = identity
		operation.identityReady = true
	}
}

func (s *Service) setCancellationExpectedTurn(sessionID string, operation *cancelOperation, turnID string) {
	s.cancellationOperationsMu.Lock()
	defer s.cancellationOperationsMu.Unlock()
	if current := s.cancellationOperations[sessionID]; current == operation {
		operation.expectedTurnID = turnID
		operation.expectedTurnReady = true
	}
}

func (s *Service) cancellationExpectedTurnSnapshot(operation *cancelOperation) (string, bool) {
	s.cancellationOperationsMu.Lock()
	defer s.cancellationOperationsMu.Unlock()
	if operation == nil {
		return "", false
	}
	return operation.expectedTurnID, operation.expectedTurnReady
}

func (s *Service) setCancellationCompletionEligible(sessionID string, operation *cancelOperation, eligible bool) {
	s.cancellationOperationsMu.Lock()
	defer s.cancellationOperationsMu.Unlock()
	if current := s.cancellationOperations[sessionID]; current == operation {
		operation.completionEligible = eligible
		operation.completionEligibilityReady = true
	}
}

func (s *Service) cancellationIdentitySnapshot(operation *cancelOperation) (cancellationIdentity, bool) {
	s.cancellationOperationsMu.Lock()
	defer s.cancellationOperationsMu.Unlock()
	if operation == nil {
		return cancellationIdentity{}, false
	}
	return operation.identity, operation.identityReady
}

func (s *Service) cancellationPreparationSnapshot(operation *cancelOperation) (cancellationIdentity, bool, bool) {
	s.cancellationOperationsMu.Lock()
	defer s.cancellationOperationsMu.Unlock()
	if operation == nil {
		return cancellationIdentity{}, false, false
	}
	return operation.identity, operation.completionEligible, operation.completionEligibilityReady
}

func (s *Service) setCancellationProviderOutcome(sessionID string, operation *cancelOperation, err error) {
	s.cancellationOperationsMu.Lock()
	defer s.cancellationOperationsMu.Unlock()
	if current := s.cancellationOperations[sessionID]; current == operation {
		operation.providerCancelErr = err
		operation.providerCancelOutcomeReady = true
	}
}

func (s *Service) cancellationProviderOutcomeSnapshot(operation *cancelOperation) (error, bool) {
	s.cancellationOperationsMu.Lock()
	defer s.cancellationOperationsMu.Unlock()
	if operation == nil {
		return nil, false
	}
	return operation.providerCancelErr, operation.providerCancelOutcomeReady
}

func (s *Service) finishCancellation(sessionID string, operation *cancelOperation, err error) {
	s.finishCancellationWithActions(context.Background(), sessionID, operation, err)
}

// finishCancellationWithActions runs all source-specific actions that joined
// the operation before removing it from the coordinator. The global
// coordinator mutex is reacquired between actions; a joiner that claims the
// operation before the final removal is therefore included, while a caller
// arriving after removal starts a fresh operation and re-evaluates state.
func (s *Service) finishCancellationWithActions(
	ctx context.Context,
	sessionID string,
	operation *cancelOperation,
	err error,
) {
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		s.cancellationOperationsMu.Lock()
		if current := s.cancellationOperations[sessionID]; current != operation {
			s.cancellationOperationsMu.Unlock()
			return
		}
		if operation.nextAction >= len(operation.actions) {
			releaseProjection := operation.projectionRelease
			operation.projectionRelease = nil
			operation.err = err
			delete(s.cancellationOperations, sessionID)
			s.cancellationOperationsMu.Unlock()
			if releaseProjection != nil {
				releaseProjection()
			}
			close(operation.done)
			return
		}
		action := operation.actions[operation.nextAction]
		operation.nextAction++
		s.cancellationOperationsMu.Unlock()

		actionErr := err
		var dispatched bool
		if actionErr == nil && action.run != nil {
			guard, acquireErr := s.lockCancelInFlightGuardWithContext(ctx, sessionID)
			if acquireErr != nil {
				actionErr = acquireErr
			} else {
				if actionErr = ctx.Err(); actionErr == nil {
					dispatched, actionErr = action.run(ctx, operation)
				}
				guard.release()
			}
		}

		s.cancellationOperationsMu.Lock()
		action.dispatched = dispatched
		action.err = actionErr
		close(action.done)
		s.cancellationOperationsMu.Unlock()
	}
}

// beginCancelInFlight keeps the legacy marker seam used by coordinator-stop
// and focused tests, but its marker is now the same ownership record used by
// explicit, silent, and peer cancellation paths.
func (s *Service) beginCancelInFlight(sessionID string) func() {
	if sessionID == "" {
		return func() {}
	}
	endProjection := s.beginCancellationProjection(sessionID)
	operation, owner := s.claimCancellation(sessionID, cancellationKindInternal)
	if !owner {
		return endProjection
	}
	operation.projectionRelease = endProjection

	var once sync.Once
	return func() {
		once.Do(func() {
			s.finishCancellation(sessionID, operation, nil)
			endProjection()
		})
	}
}

// beginCancellationProjection records accepted cancellation work for the
// backend-owned progress projection. It is deliberately separate from the
// lifecycle ownership coordinator above: stream persistence can use the
// per-session guard without changing the user-visible cancellation state.
func (s *Service) beginCancellationProjection(sessionID string) func() {
	if sessionID == "" {
		return func() {}
	}
	s.cancelOperationsMu.Lock()
	if s.cancelOperations == nil {
		s.cancelOperations = make(map[string]*cancellationOperationState)
	}
	state := s.cancelOperations[sessionID]
	if state == nil {
		state = &cancellationOperationState{}
		s.cancelOperations[sessionID] = state
	}
	state.count++
	startDrain := false
	if state.count == 1 {
		state.revision++
		startDrain = s.enqueueCancellationPendingLocked(sessionID, state, true)
	}
	s.cancelOperationsMu.Unlock()
	if startDrain {
		s.drainCancellationPublicationQueue(sessionID, state)
	}

	var once sync.Once
	return func() {
		once.Do(func() {
			startDrain := false
			s.cancelOperationsMu.Lock()
			state := s.cancelOperations[sessionID]
			if state != nil && state.count > 0 {
				state.count--
				if state.count == 0 {
					state.revision++
					startDrain = s.enqueueCancellationPendingLocked(sessionID, state, false)
				}
			}
			s.cancelOperationsMu.Unlock()
			if startDrain {
				s.drainCancellationPublicationQueue(sessionID, state)
			}
		})
	}
}

// CancellationPending reports whether at least one accepted cancellation
// operation is active for sessionID. The projection is intentionally runtime
// scoped: a backend restart clears it because no cancellation work survives
// the process restart.
func (s *Service) CancellationPending(sessionID string) bool {
	pending, _ := s.CancellationPendingSnapshot(sessionID)
	return pending
}

// CancellationPendingSnapshot returns the pending projection and its
// process-local transition revision from one critical section. Keeping these
// values together prevents REST/boot hydration from observing a boolean from
// one generation with the revision from another.
func (s *Service) CancellationPendingSnapshot(sessionID string) (bool, uint64) {
	if sessionID == "" {
		return false, 0
	}
	s.cancelOperationsMu.Lock()
	defer s.cancelOperationsMu.Unlock()
	state := s.cancelOperations[sessionID]
	if state == nil {
		return false, 0
	}
	return state.count > 0, state.revision
}

func (s *Service) publishCancellationPending(sessionID string, pending bool, revision uint64) {
	if s.eventBus == nil || sessionID == "" {
		return
	}
	payload := map[string]interface{}{
		"session_id":            sessionID,
		"cancellation_pending":  pending,
		"cancellation_revision": revision,
	}
	if err := s.eventBus.Publish(context.Background(), events.TaskSessionCancellationChanged,
		bus.NewEvent(events.TaskSessionCancellationChanged, "orchestrator", payload)); err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to publish cancellation state",
				zap.String("session_id", sessionID),
				zap.Bool("cancellation_pending", pending),
				zap.Uint64("cancellation_revision", revision),
				zap.Error(err))
		}
	}
}

type cancellationOperationState struct {
	count        int
	revision     uint64
	publications cancellationPublicationQueue
}

type cancellationPublication struct {
	pending  bool
	revision uint64
}

type cancellationPublicationQueue struct {
	pending    []cancellationPublication
	publishing bool
}

// enqueueCancellationPendingLocked appends a transition while the count and
// revision are still protected by cancelOperationsMu. The caller must drain
// the queue after releasing that mutex when this returns true.
func (s *Service) enqueueCancellationPendingLocked(
	sessionID string,
	state *cancellationOperationState,
	pending bool,
) bool {
	if s.eventBus == nil || sessionID == "" {
		return false
	}
	queue := &state.publications
	queue.pending = append(queue.pending, cancellationPublication{pending: pending, revision: state.revision})
	if queue.publishing {
		return false
	}
	queue.publishing = true
	return true
}

func (s *Service) drainCancellationPublicationQueue(
	sessionID string,
	state *cancellationOperationState,
) {
	for {
		s.cancelOperationsMu.Lock()
		queue := &state.publications
		if len(queue.pending) == 0 {
			queue.publishing = false
			s.cancelOperationsMu.Unlock()
			return
		}
		publication := queue.pending[0]
		queue.pending = queue.pending[1:]
		s.cancelOperationsMu.Unlock()

		s.publishCancellationPending(sessionID, publication.pending, publication.revision)
	}
}

// isCancelInFlight reports whether an actual cancellation operation for
// sessionID is active or waiting on the shared guard. It deliberately does
// not inspect the guard mutex itself because stream/lifecycle handlers also
// use that mutex for non-cancelling side effects.
func (s *Service) isCancelInFlight(sessionID string) bool {
	if sessionID == "" {
		return false
	}
	return s.currentCancellation(sessionID) != nil
}

// waitForCancelInFlight blocks until all cancellation intents for sessionID
// have finished. Callers that hold the per-session guard must release it
// before waiting; the cancellation owner may need that mutex for terminal
// stream persistence and final reconciliation.
func (s *Service) waitForCancelInFlight(ctx context.Context, sessionID string) error {
	operation := s.currentCancellation(sessionID)
	if operation == nil {
		return nil
	}
	return operation.wait(ctx)
}

// waitForCancellationWithGuard releases a caller-held per-session mutex while
// a cancellation owner completes, then reacquires it before returning. The
// loop closes the small handoff window where a fresh cancellation can claim
// the session immediately after the first operation finishes.
func (s *Service) waitForCancellationWithGuard(
	ctx context.Context,
	sessionID string,
	unlock func(),
	relock func(),
) error {
	for {
		operation := s.currentCancellation(sessionID)
		if operation == nil {
			return nil
		}
		unlock()
		err := operation.wait(ctx)
		relock()
		if err != nil {
			return err
		}
	}
}

func (s *Service) cancellationOwnsStreamEvent(sessionID, executionID string, promptGeneration uint64) bool {
	operation := s.currentCancellation(sessionID)
	if operation == nil {
		return true
	}
	identity, ready := s.cancellationIdentitySnapshot(operation)
	if !ready {
		// The owner has claimed the operation but has not yet reached the
		// guarded identity snapshot. The stream event is ordered before the
		// yielded lifecycle wait and may proceed to let the owner capture it.
		return true
	}
	if identity.executionID != "" && executionID != "" && identity.executionID != executionID {
		return false
	}
	if identity.promptGeneration != 0 && promptGeneration != 0 && identity.promptGeneration != promptGeneration {
		return false
	}
	return true
}

func (operation *cancelOperation) wait(ctx context.Context) error {
	select {
	case <-operation.done:
		return operation.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (action *cancellationAction) wait(ctx context.Context) (bool, error) {
	if action == nil {
		return false, nil
	}
	select {
	case <-action.done:
		return action.dispatched, action.err
	case <-ctx.Done():
		return false, ctx.Err()
	}
}

// reconcileCancelledTurn durably settles the cancelled session and its turn.
// A user cancellation may trigger workflow completion only after both pieces
// of bookkeeping have been confirmed from their authoritative stores. The
// best-effort lifecycle helpers intentionally remain unchanged for other event
// paths; this path fails closed so a persistence or turn-service failure cannot
// advance the task while the cancelled turn is still running.
func (s *Service) reconcileCancelledTurn(
	ctx context.Context,
	taskID string,
	sessionID string,
	session *models.TaskSession,
	requireWaiting bool,
) (*models.TaskSession, error) {
	return s.reconcileCancelledTurnOwned(ctx, taskID, sessionID, session, requireWaiting, "")
}

// reconcileCancelledTurnOwned settles cancellation bookkeeping for the turn
// captured by the caller. An expected turn ID makes every authoritative check
// fail closed when a successor turn has appeared, rather than allowing the
// generic cleanup sweep to close unrelated work.
func (s *Service) reconcileCancelledTurnOwned(
	ctx context.Context,
	taskID string,
	sessionID string,
	session *models.TaskSession,
	requireWaiting bool,
	expectedTurnID string,
) (*models.TaskSession, error) {
	if err := s.verifyCapturedCancelledTurn(ctx, sessionID, expectedTurnID); err != nil {
		return nil, err
	}
	authoritativeSession, err := s.reconcileCancelledSessionState(ctx, taskID, session, requireWaiting)
	if err != nil {
		return nil, err
	}
	if err := s.verifyCapturedCancelledTurn(ctx, sessionID, expectedTurnID); err != nil {
		return nil, err
	}
	if err := s.completeTurnForTaskSessionCheckedOwned(ctx, taskID, sessionID, expectedTurnID); err != nil {
		return nil, fmt.Errorf("settle cancelled turn: %w", err)
	}

	if session == nil {
		return nil, nil
	}
	if err := validateCancelledSessionState(session.ID, authoritativeSession, requireWaiting); err != nil {
		return nil, err
	}
	if err := s.verifyCancelledTurnClosedOwned(ctx, sessionID, expectedTurnID); err != nil {
		return nil, err
	}

	return authoritativeSession, nil
}

func (s *Service) verifyCapturedCancelledTurn(ctx context.Context, sessionID, expectedTurnID string) error {
	if s.turnService == nil || expectedTurnID == "" {
		return nil
	}
	activeTurn, err := s.turnService.GetActiveTurn(ctx, sessionID)
	if err != nil {
		if isNoActiveTurnError(err) {
			return nil
		}
		return fmt.Errorf("inspect captured cancelled turn: %w", err)
	}
	if activeTurn != nil && activeTurn.ID != expectedTurnID {
		return fmt.Errorf("captured cancelled turn %s was superseded by active turn %s", expectedTurnID, activeTurn.ID)
	}
	return nil
}

func (s *Service) reconcileCancelledSessionState(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	requireWaiting bool,
) (*models.TaskSession, error) {
	if session == nil || !requireWaiting {
		return session, nil
	}
	current, err := s.repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		return nil, fmt.Errorf("reload cancelled session %s before reconciliation: %w", session.ID, err)
	}
	if current == nil {
		return nil, fmt.Errorf("reload cancelled session %s before reconciliation: session not found", session.ID)
	}
	if taskID == "" {
		taskID = current.TaskID
	}
	updated := s.updateTaskSessionState(
		ctx,
		taskID,
		current.ID,
		models.TaskSessionStateWaitingForInput,
		"",
		true,
		current,
	)
	if updated == nil {
		return nil, fmt.Errorf("persist cancelled session %s as WAITING_FOR_INPUT", current.ID)
	}
	if updated.State != models.TaskSessionStateWaitingForInput {
		return nil, fmt.Errorf(
			"cancelled session %s persisted as %s, want WAITING_FOR_INPUT",
			current.ID,
			updated.State,
		)
	}
	authoritative, err := s.repo.GetTaskSession(ctx, current.ID)
	if err != nil {
		return nil, fmt.Errorf("verify cancelled session %s state: %w", current.ID, err)
	}
	if authoritative == nil {
		return nil, fmt.Errorf(
			"cancelled session %s is missing before turn settlement, want WAITING_FOR_INPUT",
			current.ID,
		)
	}
	if authoritative.State != models.TaskSessionStateWaitingForInput {
		return nil, fmt.Errorf(
			"cancelled session %s is %s before turn settlement, want WAITING_FOR_INPUT",
			current.ID,
			authoritative.State,
		)
	}
	return authoritative, nil
}

func validateCancelledSessionState(
	sessionID string,
	authoritativeSession *models.TaskSession,
	requireWaiting bool,
) error {
	if authoritativeSession == nil {
		return fmt.Errorf("cancelled session %s has no authoritative state", sessionID)
	}
	if requireWaiting && authoritativeSession.State != models.TaskSessionStateWaitingForInput {
		return fmt.Errorf(
			"cancelled session %s settled as %s, want WAITING_FOR_INPUT",
			sessionID,
			authoritativeSession.State,
		)
	}
	return nil
}

func (s *Service) verifyCancelledTurnClosedOwned(ctx context.Context, sessionID, expectedTurnID string) error {
	if s.turnService == nil {
		return nil
	}
	activeTurn, err := s.turnService.GetActiveTurn(ctx, sessionID)
	if err != nil {
		if isNoActiveTurnError(err) {
			return nil
		}
		return fmt.Errorf("verify cancelled turn closure: %w", err)
	}
	if activeTurn != nil {
		if expectedTurnID != "" && activeTurn.ID != expectedTurnID {
			return fmt.Errorf("captured cancelled turn %s was superseded by active turn %s", expectedTurnID, activeTurn.ID)
		}
		return fmt.Errorf("cancelled turn %s remains open", activeTurn.ID)
	}
	return nil
}

// CancelAgent interrupts the current agent turn without terminating the process,
// allowing the user to send a new prompt.
//
// Idempotent w.r.t. missing executions: if the agent manager reports no live execution
// for the session (ErrNoExecutionForSession), the method still reconciles the session's
// DB state (transitions to WAITING_FOR_INPUT, records the cancel message, completes the
// turn) so the user can unstick a session whose agent subprocess crashed. Other errors
// still fail the cancel.
type cancelAgentPreparation struct {
	session            *models.TaskSession
	completionEligible bool
	capturedTurnID     string
	identity           cancellationIdentity
}

func (s *Service) CancelAgent(ctx context.Context, sessionID string) (err error) {
	if err := s.authorizeSessionControl(ctx, sessionID); err != nil {
		return err
	}
	if s.repo == nil {
		return errors.New("cancel agent: repository is not configured")
	}
	s.markQueuedDispatchStoppedByUser(sessionID)
	s.cancelStartupRound(sessionID, "")
	var operation *cancelOperation
	var owner bool
	var action *cancellationAction
	operation, owner, action = s.claimExplicitCancellation(sessionID, func(actionCtx context.Context, operation *cancelOperation) (bool, error) {
		return false, s.reconcileJoinedExplicitCancellationLocked(actionCtx, sessionID, operation)
	})
	if !owner {
		if err := operation.wait(ctx); err != nil {
			return err
		}
		if operation.kind == cancellationKindExplicit {
			return nil
		}
		if operation.kind == cancellationKindQueueSendNow {
			return ErrSendNowConflict
		}
		if action == nil {
			return s.reconcileJoinedExplicitCancellation(ctx, sessionID, operation)
		}
		_, err := action.wait(ctx)
		return err
	}
	go s.runExplicitCancellation(ctx, sessionID, operation)
	return operation.wait(ctx)
}

func (s *Service) runExplicitCancellation(requestCtx context.Context, sessionID string, operation *cancelOperation) {
	endProjection := s.beginCancellationProjection(sessionID)
	operation.projectionRelease = endProjection
	defer endProjection()
	operationCtx, cancel := context.WithTimeout(context.WithoutCancel(requestCtx), cancellationOperationTTL)
	defer cancel()
	err := s.runExplicitCancellationOwned(operationCtx, sessionID, operation)
	if err == nil {
		s.refreshCommands(operationCtx, sessionID, "retire")
	}
	finishCtx, cancelFinish := context.WithTimeout(context.WithoutCancel(operationCtx), cancellationOperationTTL)
	defer cancelFinish()
	s.finishCancellationWithActions(finishCtx, sessionID, operation, err)
}

func (s *Service) runExplicitCancellationOwned(ctx context.Context, sessionID string, operation *cancelOperation) (err error) {
	s.logger.Debug("cancelling agent turn", zap.String("session_id", sessionID))

	guard, stopped, err := s.lockGuardForExplicitCancellation(ctx, sessionID, operation)
	if err != nil {
		return err
	}
	defer guard.release()
	s.supersedeWorkflowWaitsForCancellation(ctx, sessionID)

	if stopped == nil {
		if err := s.verifyCancelTarget(ctx, sessionID); err != nil {
			return err
		}
	}

	// A plain composer cancel targets the confirmed continuation that still
	// owns the running turn. Attach its owner before the idle/identity checks
	// so this operation reuses the recovery cancellation and settlement.
	continuation, _ := ctx.Value(continuationCancelContextKey{}).(*transientRetryEntry)
	if continuation == nil {
		if entry, _, ok := s.ownedConfirmedContinuationCancelTarget(ctx, sessionID); ok {
			continuation = entry
			ctx = context.WithValue(ctx, continuationCancelContextKey{}, entry)
		}
	}

	// Cancellation can arrive just after the backend settled the turn, while
	// the control is still visible. A fully idle target has nothing to
	// interrupt, so succeed without creating a turn or a status message.
	// Background subagents can still be running, so the stop must reach them.
	if stopped == nil && s.explicitCancellationTargetIsIdle(ctx, sessionID) {
		s.logger.Debug("ignoring explicit cancel for idle session",
			zap.String("session_id", sessionID))
		executionID, promptGeneration := s.captureCancellationAgentIdentity(ctx, sessionID)
		s.blockBackgroundRequests(ctx, sessionID)
		s.clearLowDiskResumeAfterUserAction(ctx, sessionID)
		guard.unlock()
		s.acknowledgeRetainedPromptFailure(cancellationIdentity{
			executionID: executionID, promptGeneration: promptGeneration,
		})
		return nil
	}

	// Invalidate startup before probing or cancelling the runtime. A resume
	// continuation that is already waiting on ACP readiness will observe this
	// identity fence and cannot publish a late token, failure, or prompt.
	if expected, _ := ctx.Value(continuationCancelContextKey{}).(*transientRetryEntry); expected != nil &&
		!s.continuationCancellationOwnsTurn(ctx, sessionID, expected) {
		return ErrResumeAttemptCancelled
	}
	if expected, _ := ctx.Value(continuationCancelContextKey{}).(*transientRetryEntry); expected == nil {
		s.retireContinuationForHumanDispatch(sessionID, false)
	}
	cancelledResumeAttempt := s.invalidateResumeAttempt(sessionID)
	prepared, err := s.prepareExplicitCancellation(ctx, sessionID, stopped)
	if err != nil {
		return err
	}
	if expected, _ := ctx.Value(continuationCancelContextKey{}).(*transientRetryEntry); expected != nil {
		prepared.completionEligible = false
	}
	var wakeupHold *models.WakeupHold
	if operation.kind == cancellationKindExplicit &&
		(prepared.completionEligible || prepared.capturedTurnID != "") {
		wakeupHold, err = s.beginWakeupHold(
			ctx, prepared.session, prepared.capturedTurnID, prepared.identity.promptGeneration,
		)
		if err != nil {
			return fmt.Errorf("arm wakeup hold before Stop: %w", err)
		}
	}
	discardWakeupHold := func() {
		if wakeupHold == nil {
			return
		}
		if err := s.updateWakeupHoldWithFreshContext(ctx, sessionID, wakeupHold, nil); err != nil {
			s.logger.Warn("failed to remove wakeup hold after unsuccessful Stop",
				zap.String("session_id", sessionID),
				zap.String("revision", wakeupHold.Revision),
				zap.Error(err))
			return
		}
		s.publishWakeupHold(sessionID, nil)
	}
	s.setCancellationIdentity(sessionID, operation, prepared.identity)
	s.setCancellationCompletionEligible(sessionID, operation, prepared.completionEligible)
	if stopped == nil {
		if err := s.cancelProviderTurn(ctx, sessionID, operation, cancelledResumeAttempt, guard); err != nil {
			discardWakeupHold()
			return err
		}
	}
	if err := s.finishCancelledAgentTurnWithFreshContext(ctx, sessionID, prepared); err != nil {
		discardWakeupHold()
		return err
	}
	wakeupHold, err = s.finalizeWakeupHoldAfterStop(ctx, sessionID, wakeupHold)
	if err != nil {
		return err
	}
	if wakeupHold != nil {
		s.publishWakeupHold(sessionID, wakeupHold)
		taskID := ""
		if prepared.session != nil {
			taskID = prepared.session.TaskID
		}
		publishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		s.publishWakeupHoldSessionState(publishCtx, taskID, sessionID)
		cancel()
	}
	if continuation != nil {
		taskID := ""
		if prepared.session != nil {
			taskID = prepared.session.TaskID
		}
		s.settleCancelledContinuationLocked(ctx, taskID, sessionID, continuation, prepared.identity)
	}
	s.clearLowDiskResumeAfterUserAction(ctx, sessionID)
	s.clearDynamicUnclassifiedStreakForStop(ctx, sessionID)
	// Settlement can wait for ordered stream consumers that need this guard.
	guard.unlock()
	s.acknowledgeRetainedPromptFailure(prepared.identity)

	s.logger.Debug("agent turn cancelled", zap.String("session_id", sessionID))
	return nil
}

// explicitCancellationTargetIsIdle reports whether a user cancel reached a
// session that has no turn to interrupt. An internal continuation cancel is
// never a no-op because it owns the resume attempt it is trying to stop.
func (s *Service) explicitCancellationTargetIsIdle(ctx context.Context, sessionID string) bool {
	if ctx.Value(continuationCancelContextKey{}) != nil || s.repo == nil {
		return false
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return false
	}
	switch session.State {
	case models.TaskSessionStateWaitingForInput, models.TaskSessionStateIdle:
	default:
		return false
	}
	// A held or waiting prompt admission is an in-flight dispatch, not a
	// settled session: the cancel must reach it.
	if s.messageQueue != nil && s.messageQueue.SessionAdmissionActive(sessionID) {
		return false
	}
	return !s.sessionHasCancellableWork(ctx, sessionID)
}

// sessionHasCancellableWork reports any in-flight turn, dispatch, clarification,
// or resume attempt that a cancellation must reach.
func (s *Service) sessionHasCancellableWork(ctx context.Context, sessionID string) bool {
	turnID, err := s.peekActiveTurnID(ctx, sessionID)
	if err != nil || turnID != "" {
		return true
	}
	return s.sessionHasCancellableWorkBeyondTurn(ctx, sessionID)
}

func (s *Service) sessionHasCancellableWorkBeyondTurn(ctx context.Context, sessionID string) bool {
	if _, active := s.activeTurns.Load(sessionID); active || s.reservedPromptTurnID(sessionID) != "" {
		return true
	}
	if _, ok := s.resumeAttemptStore().current(sessionID); ok {
		return true
	}
	if s.sessionHasLiveClarification(ctx, sessionID) ||
		s.sessionHasAnyPendingPermission(ctx, sessionID) {
		return true
	}
	if settler := s.backgroundWorkSettler(); settler != nil {
		sessionIDs, err := settler.ListSessionIDsWithOpenBackgroundWork(ctx)
		if err != nil {
			return true
		}
		for _, candidate := range sessionIDs {
			if candidate == sessionID {
				return true
			}
		}
	}
	return s.pendingQueuedDispatch(sessionID) != nil || s.isQueuedDispatchAccepted(sessionID)
}

func (s *Service) acknowledgeRetainedPromptFailure(identity cancellationIdentity) {
	if identity.executionID == "" || identity.promptGeneration == 0 {
		return
	}
	acknowledger, ok := s.agentManager.(interface {
		AcknowledgeRetainedPromptFailure(string, uint64) bool
	})
	if !ok {
		return
	}
	if !acknowledger.AcknowledgeRetainedPromptFailure(identity.executionID, identity.promptGeneration) {
		s.logger.Debug("cancelled prompt no longer owns retained failure settlement",
			zap.String("execution_id", identity.executionID),
			zap.Uint64("prompt_generation", identity.promptGeneration))
	}
}

// stopCancelledResumeStartup terminates an exact unaccepted startup execution
// while the session guard is held. A native session restore can be blocked in
// the adapter, so sending a protocol cancel through that same adapter can wait
// until restore times out. Accepted turns keep the normal in-process cancel.
func (s *Service) stopCancelledResumeStartup(
	ctx context.Context,
	attempt *resumeAttempt,
	unlockGuard func(),
	relockGuard func(context.Context) error,
) (bool, error) {
	if s == nil || s.executor == nil || attempt == nil {
		return false, nil
	}
	executionID := attempt.execution()
	if executionID == "" || !s.resumeAttemptStore().canCleanup(attempt) ||
		!s.claimExecutionTeardown(attempt.sessionID, executionID, executionTeardownIntentForce) {
		return false, nil
	}

	unlockGuard()
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cancellationOperationTTL)
	err := s.executor.StopExecution(stopCtx, executionID, agentruntime.StopReasonCancelledResume, true)
	cancel()
	relockCtx, cancelRelock := context.WithTimeout(context.WithoutCancel(ctx), cancellationOperationTTL)
	defer cancelRelock()
	if relockErr := relockGuard(relockCtx); relockErr != nil {
		s.releaseExecutionTeardownClaim(attempt.sessionID, executionID)
		return false, fmt.Errorf("reacquire cancellation guard after stopping resume startup: %w", relockErr)
	}
	if err != nil {
		s.releaseExecutionTeardownClaim(attempt.sessionID, executionID)
		if s.logger != nil {
			s.logger.Debug("failed to stop cancelled resume startup; falling back to agent cancel",
				zap.String("task_id", attempt.taskID),
				zap.String("session_id", attempt.sessionID),
				zap.String("agent_execution_id", executionID),
				zap.Error(err))
		}
		return false, nil
	}
	return true, nil

}

// reconcileJoinedExplicitCancellation applies the user-facing part of an
// explicit cancel after joining a silent/internal operation. The joined caller
// never invokes lifecycle cancellation; it only re-evaluates the current
// session and performs the explicit source's reconciliation once.
func (s *Service) reconcileJoinedExplicitCancellation(
	requestCtx context.Context,
	sessionID string,
	operation *cancelOperation,
) error {
	operationCtx, cancel := context.WithTimeout(context.WithoutCancel(requestCtx), cancellationOperationTTL)
	defer cancel()
	guard, err := s.lockCancelInFlightGuardWithContext(operationCtx, sessionID)
	if err != nil {
		return err
	}
	defer guard.release()
	return s.reconcileJoinedExplicitCancellationLocked(operationCtx, sessionID, operation)
}

// reconcileJoinedExplicitCancellationLocked is the source-specific action for
// a user cancel that joined a silent/internal cancellation. The caller must
// already hold the session guard; the cancellation coordinator uses this form
// so the explicit reconciliation is completed before the shared operation is
// released to other state-mutating paths.
func (s *Service) reconcileJoinedExplicitCancellationLocked(
	operationCtx context.Context,
	sessionID string,
	operation *cancelOperation,
) error {
	if _, _, ready := s.cancellationPreparationSnapshot(operation); !ready {
		return errors.New("joined cancellation preparation is incomplete")
	}
	operation.explicitReconcileOnce.Do(func() {
		identity, completionEligible, ready := s.cancellationPreparationSnapshot(operation)
		if !ready {
			operation.explicitReconcileErr = errors.New("joined cancellation preparation became incomplete")
			return
		}
		session, err := s.repo.GetTaskSession(operationCtx, sessionID)
		if err != nil {
			operation.explicitReconcileErr = fmt.Errorf("load session after joined cancel: %w", err)
			return
		}
		if session == nil || isTerminalSessionState(session.State) {
			return
		}
		prepared := cancelAgentPreparation{
			session:            session,
			completionEligible: completionEligible,
			capturedTurnID:     identity.turnID,
			identity:           identity,
		}
		operation.explicitReconcileErr = s.finishCancelledAgentTurnWithFreshContext(operationCtx, sessionID, prepared)
	})
	return operation.explicitReconcileErr
}

func (s *Service) prepareCancelAgent(ctx context.Context, sessionID string) (cancelAgentPreparation, error) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		s.logger.Warn("failed to get session for cancel",
			zap.String("session_id", sessionID),
			zap.Error(err))
	}
	completionEligible, err := s.cancelTurnCompletionEligible(ctx, session, sessionID)
	if err != nil {
		return cancelAgentPreparation{}, err
	}

	identity, err := s.captureCancellationIdentity(ctx, sessionID)
	if err != nil {
		return cancelAgentPreparation{}, err
	}
	return cancelAgentPreparation{
		session:            session,
		completionEligible: completionEligible,
		capturedTurnID:     identity.turnID,
		identity:           identity,
	}, nil
}

func (s *Service) captureCancellationIdentity(ctx context.Context, sessionID string) (cancellationIdentity, error) {
	executionID, promptGeneration := s.captureCancellationAgentIdentity(ctx, sessionID)
	identity := cancellationIdentity{executionID: executionID, promptGeneration: promptGeneration}
	if s.turnService != nil {
		turnID, err := s.peekActiveTurnID(ctx, sessionID)
		if err != nil {
			return cancellationIdentity{}, fmt.Errorf("inspect active turn before cancel: %w", err)
		}
		identity.turnID = turnID
	}
	return identity, nil
}

func (s *Service) captureCancellationAgentIdentity(ctx context.Context, sessionID string) (string, uint64) {
	if s.agentManager == nil {
		return "", 0
	}
	executionID, err := s.agentManager.GetExecutionIDForSession(ctx, sessionID)
	if err != nil && !errors.Is(err, lifecycle.ErrNoExecutionForSession) {
		s.logger.Debug("could not capture execution identity before cancellation",
			zap.String("session_id", sessionID), zap.Error(err))
	}

	generationReader, ok := s.agentManager.(interface {
		GetPromptGenerationForSession(context.Context, string) (uint64, error)
	})
	if !ok {
		return executionID, 0
	}
	generation, generationErr := generationReader.GetPromptGenerationForSession(ctx, sessionID)
	if generationErr != nil && !errors.Is(generationErr, lifecycle.ErrNoExecutionForSession) {
		s.logger.Debug("could not capture prompt generation before cancellation",
			zap.String("session_id", sessionID), zap.Error(generationErr))
	}
	return executionID, generation
}

func (s *Service) cancelTurnCompletionEligible(ctx context.Context, session *models.TaskSession, sessionID string) (bool, error) {
	if session == nil {
		return false, nil
	}
	switch session.State {
	case models.TaskSessionStateRunning, models.TaskSessionStateStarting:
		return true, nil
	case models.TaskSessionStateWaitingForInput:
		activeTurnID, err := s.peekActiveTurnID(ctx, sessionID)
		if err != nil {
			return false, fmt.Errorf("inspect active turn before cancel retry: %w", err)
		}
		return activeTurnID != "", nil
	default:
		return false, nil
	}
}

func (s *Service) cancelAgentWhileUnlocked(
	ctx context.Context,
	sessionID string,
	operation *cancelOperation,
	unlockGuard func(),
	relockGuard func(context.Context) error,
) error {
	if s.agentManager == nil {
		return nil
	}
	// The lifecycle manager waits for the in-flight prompt to consume terminal
	// stream frames delivered through the same per-session guard. Keep the
	// operation marker and guard registry reference active, but release only the
	// mutex around that blocking wait.
	unlockGuard()
	cancelErr := s.agentManager.CancelAgent(ctx, sessionID)
	if err := relockGuard(ctx); err != nil {
		return fmt.Errorf("reacquire cancellation guard: %w", err)
	}
	s.setCancellationProviderOutcome(sessionID, operation, cancelErr)
	if cancelErr == nil {
		return nil
	}
	switch {
	case errors.Is(cancelErr, lifecycle.ErrNoExecutionForSession):
		// A crashed or unregistered process still needs DB reconciliation so the
		// session does not remain stuck.
		s.logger.Error("agent process appears to have crashed: no live execution for session on cancel",
			zap.String("session_id", sessionID),
			zap.Error(cancelErr))
	case errors.Is(cancelErr, lifecycle.ErrCancelEscalated):
		// The lifecycle manager already unblocked the prompt and marked the
		// execution ready; reconcile the session state below.
		s.logger.Warn("agent did not acknowledge cancel; reconciling session state",
			zap.String("session_id", sessionID),
			zap.Error(cancelErr))
	default:
		return fmt.Errorf("cancel agent: %w", cancelErr)
	}
	return nil
}

func (s *Service) finishCancelledAgentTurn(ctx context.Context, sessionID string, prepared cancelAgentPreparation) error {
	continuation, _ := ctx.Value(continuationCancelContextKey{}).(*transientRetryEntry)
	requireWaiting := prepared.completionEligible || continuation != nil
	session := prepared.session
	if session != nil {
		reconciled, err := s.reconcileCancelledTurnOwned(
			ctx,
			session.TaskID,
			sessionID,
			session,
			requireWaiting,
			prepared.capturedTurnID,
		)
		if err != nil {
			return fmt.Errorf("reconcile cancelled turn: %w", err)
		}
		if reconciled != nil {
			session = reconciled
		}
	} else if _, err := s.reconcileCancelledTurnOwned(ctx, "", sessionID, nil, false, prepared.capturedTurnID); err != nil {
		return fmt.Errorf("reconcile cancelled turn: %w", err)
	}
	if s.messageQueue != nil {
		var (
			paused bool
			err    error
		)
		requirePending := continuation != nil || !s.hasUnacceptedQueuedDispatch(sessionID)
		if session != nil {
			var identity messagequeue.QueueSessionIdentity
			identity, err = s.messageQueue.ResolveSessionIdentity(ctx, session.TaskID, sessionID)
			if err == nil {
				paused, err = s.messageQueue.PauseAutoRunForStopForSession(ctx, identity, requirePending)
			}
		} else {
			paused, err = s.messageQueue.PauseAutoRunForStop(ctx, sessionID, requirePending)
		}
		if err != nil {
			s.logger.Warn("failed to pause queued messages after cancel",
				zap.String("session_id", sessionID),
				zap.Error(err))
		} else if paused {
			s.publishQueueStatusEvent(ctx, sessionID)
		}
	}

	if expected, _ := ctx.Value(continuationCancelContextKey{}).(*transientRetryEntry); expected == nil {
		s.recordCancelledAgentMessage(ctx, session, sessionID, prepared.capturedTurnID)
	}
	s.reconcileCancelledAgentWorkflow(ctx, session, prepared.completionEligible)
	return nil
}

func (s *Service) resumeAutoRunAfterStopOnAccept(ctx context.Context, sessionID, stopID string) {
	if s.messageQueue == nil || stopID == "" {
		return
	}
	resumeCtx, cancel := context.WithTimeout(ctx, promptFailureCleanupTimeout)
	defer cancel()
	resumed, err := s.resumeAutoRunAfterStopWithRetry(resumeCtx, sessionID, stopID)
	if err != nil {
		s.logger.Warn("failed to resume auto-run after user prompt acceptance",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return
	}
	if resumed {
		s.publishQueueStatusEvent(resumeCtx, sessionID)
	}
}

// resumeAutoRunAfterStopWithRetry bounds retries of the resume write. The write
// compares the Stop ID, so repeating it cannot undo a newer Stop.
func (s *Service) resumeAutoRunAfterStopWithRetry(ctx context.Context, sessionID, stopID string) (bool, error) {
	for attempt := 1; ; attempt++ {
		resumed, err := s.messageQueue.ResumeAutoRunAfterStop(ctx, sessionID, stopID)
		if err == nil || attempt >= autoRunResumeAttempts {
			return resumed, err
		}
		select {
		case <-ctx.Done():
			return false, err
		case <-time.After(autoRunResumeRetryDelay):
		}
	}
}

func (s *Service) finishCancelledAgentTurnWithFreshContext(
	ctx context.Context,
	sessionID string,
	prepared cancelAgentPreparation,
) error {
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cancellationOperationTTL)
	defer cancel()
	return s.finishCancelledAgentTurn(finishCtx, sessionID, prepared)
}

func (s *Service) recordCancelledAgentMessage(ctx context.Context, session *models.TaskSession, sessionID, turnID string) {
	if s.messageCreator == nil || session == nil {
		return
	}
	const content = "Turn cancelled by user"
	messageType := string(v1.MessageTypeStatus)
	metadata := map[string]interface{}{
		"cancelled": true,
		"variant":   "warning",
	}
	var err error
	if turnID == "" {
		err = s.messageCreator.CreateLifecycleSessionMessage(ctx, session.TaskID, content, sessionID, messageType, metadata)
	} else {
		err = s.messageCreator.CreateSessionMessage(ctx, session.TaskID, content, sessionID, messageType, turnID, metadata, false)
	}
	if err != nil {
		s.logger.Warn("failed to create cancel message",
			zap.String("session_id", sessionID),
			zap.Error(err))
	}
}

func (s *Service) reconcileCancelledAgentWorkflow(ctx context.Context, session *models.TaskSession, completionEligible bool) {
	if session == nil {
		return
	}
	transitioned := false
	if completionEligible {
		transitioned = s.processOnTurnCompleteViaEngineWithCause(
			ctx, session.TaskID, session, turnCompletionCauseUserCancellation,
		)
	}
	s.reconcileCancelledTaskReview(ctx, session.TaskID, session.ID, transitioned)
}

func (s *Service) reconcileCancelledTaskReview(ctx context.Context, taskID, sessionID string, transitioned bool) {
	if transitioned {
		task, err := s.repo.GetTask(ctx, taskID)
		if err == nil && task != nil && task.WorkflowStepID != "" && s.workflowStepGetter != nil {
			step, stepErr := s.workflowStepGetter.GetStep(ctx, task.WorkflowStepID)
			if stepErr == nil && step != nil && s.workflowStepIsTerminal(ctx, step.ID) {
				return
			}
		}
	}
	s.writeTaskReviewState(ctx, taskID, sessionID)
}

// takeAndDispatchEntryLocked takes entryID from sessionID's queue and
// dispatches it, falling back to draining the FIFO head only if the
// targeted take doesn't find it (a benign not-found, e.g. already taken by
// a concurrent path). A genuine repository error on the targeted take is
// propagated instead of falling back — see cancelAndTakeForPeerMessage's
// doc comment for why. The caller must already hold sessionID's
// cancelInFlight lock; this neither acquires nor releases it.
//
// Deliberately does NOT check isQueuedDispatchInFlight itself: callers
// that reach here have either just performed a cancel
// (cancelAndTakeForPeerMessage) — which supersedes whatever another
// dispatch was in the middle of settling, so a stale in-flight marker from
// that dispatch must not block taking a *different* entry here — or have
// already confirmed the session is genuinely idle (takeIfPromptableLocked,
// which checks the marker itself before delegating here). See
// drainQueuedMessageForPromptableSessionLocked for the *non-cancelling*
// FIFO-head drain path, which does check the marker directly.
func (s *Service) takeAndDispatchEntryLocked(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	entryID string,
) (bool, error) {
	if s.messageQueue != nil {
		queuedMsg, ok, err := s.messageQueue.TakeQueuedEntryForSession(ctx, identity, entryID)
		if err != nil {
			return false, fmt.Errorf("take targeted queued message: %w", err)
		}
		if s.dispatchTakenQueuedMessageForSession(ctx, identity, queuedMsg, ok) {
			return true, nil
		}
	}
	return s.drainQueuedMessageForPromptableSessionLockedForIdentity(ctx, identity)
}

// takeIfPromptableLocked takes and dispatches entryID only if sessionID is
// currently promptable, without ever issuing a cancel — used by
// QueueAndInterruptForPeerMessage when cancelling would risk hitting a
// *different*, unrelated turn instead of the one the caller meant to
// interrupt (see its active-turn revalidation doc comment). Returns
// (false, nil), never an error, when the session turns out not to be
// promptable — or when a *different* dispatch is already settling for
// this session (isQueuedDispatchInFlight; see the Service.dispatchingQueued
// field doc comment) — mirroring cancelAndTakeForPeerMessage's own "cancel
// failed but already promptable" recovery except without ever attempting
// the cancel. Unlike cancelAndTakeForPeerMessage's path, this never
// cancels anything, so it has no way to supersede a settling dispatch the
// way a genuine cancel would — it must defer to it instead. The caller
// must already hold sessionID's cancelInFlight lock.
func (s *Service) takeIfPromptableLocked(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	entryID string,
) (bool, error) {
	if s.isQueuedDispatchInFlight(identity.SessionID) {
		return false, nil
	}
	session, err := s.repo.GetTaskSession(ctx, identity.SessionID)
	if err != nil || session == nil ||
		session.QueueIncarnationID != identity.SessionIncarnationID ||
		s.checkSessionPromptable(identity.TaskID, identity.SessionID, session.State) != nil {
		return false, nil
	}
	return s.takeAndDispatchEntryLocked(ctx, identity, entryID)
}

// cancelAndTakeForPeerMessage cancels sessionID's in-flight turn and takes
// and dispatches entryID — the specific message that triggered this
// interrupt — falling back to draining the FIFO head only if the targeted
// take doesn't find it (a benign not-found, e.g. already taken by a
// concurrent path). entryID must be non-empty: the only caller,
// QueueAndInterruptForPeerMessage, always passes the entry it just
// inserted. A genuine repository error on the targeted take is propagated
// instead of falling back: an error says nothing about which entry is
// actually at the FIFO head, and dispatching it anyway would risk
// delivering the wrong message while the caller still reports "sent" for
// the parent's.
//
// The caller must already hold sessionID's cancelInFlight lock; this
// neither acquires nor releases it — see QueueAndInterruptForPeerMessage.
//
// The returned bool reports whether this call actually dispatched a
// message; a false result means the caller's message is still only
// queued, to be delivered later by whichever drain gets to it.
//
// Deliberately mirrors cancelAgentSilent + dispatchTakenQueuedMessage rather
// than delegating to CancelAgent: the interrupt is an internal steering
// signal from the parent, not a user action, so unlike the cancel button it
// must not write a visible "Turn cancelled" message and must not move the
// task to REVIEW (writeTaskReviewStateOnCancel).
func (s *Service) cancelAndTakeForPeerMessage(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	entryID string,
	unlockGuard func(),
	relockGuard func(context.Context) error,
) (bool, error) {
	return s.cancelAgentSilentWithGuardActionKind(
		ctx,
		identity.TaskID,
		identity.SessionID,
		unlockGuard,
		relockGuard,
		func(actionCtx context.Context) (bool, error) {
			return s.takeAndDispatchEntryLocked(actionCtx, identity, entryID)
		},
		cancellationKindPeer,
	)
}

// QueueAndInterruptForPeerMessage accepts the caller-captured session identity,
// validates it after acquiring the session guard, atomically queues prompt, and
// then interrupts the child's in-flight turn to deliver it immediately,
// instead of waiting for the turn to end naturally. Capturing the identity
// before contending for the guard prevents a delete-and-recreate race from
// retargeting an old peer operation into a replacement session incarnation.
// It is used only by
// handleMessageTask (mcp/handlers) when the sender is the target task's
// parent: a long-running child otherwise leaves its parent's control/steer
// messages parked on the FIFO queue until the child's current turn finishes
// on its own, and with several such children running in parallel the
// per-session queue can fill up to messagequeue.DefaultMaxPerSession before
// any of them are delivered.
//
// This must be one atomic operation rather than "queue, then separately
// interrupt" (the original two-step split across the handlers/orchestrator
// boundary): between an insert becoming visible and a later, separate
// interrupt call acquiring the session's cancelInFlight lock, the child's
// turn can complete naturally and handleAgentReady's normal FIFO drain can
// grab the just-queued entry and start dispatching it as an ordinary turn —
// only for the later interrupt's cancel to land on and kill that very turn,
// orphaning the parent's message mid-delivery. Taking the lock before the
// queue insert closes that: handleAgentReady and handleAgentBootReady's
// take decisions claim the exact same lock before their own take, so neither
// can ever observe — and steal — an
// entry this call is still in the process of queueing-and-claiming.
//
// The lock is a genuine, blocking claim (Lock, mirroring
// executor.Executor.getSessionLock's precedent for per-session mutual
// exclusion in this codebase) — not a try-once peek with a fallback
// unguarded insert. Working around a busy lock with an unguarded insert
// would leave that insert visible to nobody in particular: the current
// holder may have already finished its own take-or-skip decision before
// the insert lands, and nothing then guarantees a future drain (the
// session can go idle with no further agent.ready to retry on). Every
// existing holder already bounds its own hold time through an independent
// mechanism (cancelAgentSilent's underlying agent-cancel escalation
// timeout, or a single fast DB round-trip in the natural-drain paths), so
// blocking here adds no new deadlock risk.
//
// Active-turn revalidation: after acquiring the lock and queueing the
// message, this re-checks whether the turn active for sessionID is still
// the one that was active when the caller decided to interrupt (snapshotted
// via peekActiveTurnID *before* contending for the lock). If a *different*
// turn is now active — e.g. a workflow on_turn_complete transition
// auto-started a successor for this same session while this call waited
// for the guard — cancelling now would kill that unrelated successor turn
// instead of the one the parent meant to interrupt. In that case this
// falls back to takeIfPromptableLocked (dispatch directly only if the
// session happens to already be idle *and* no other dispatch is
// concurrently settling for it, per isQueuedDispatchInFlight — see the
// Service.dispatchingQueued field doc comment; otherwise leave the
// message queued for whichever turn is actually running to drain
// naturally) instead of ever calling cancelAndTakeForPeerMessage. The
// turn-identity comparison only trusts a positively-confirmed match — both
// snapshots read without error, both non-empty, and equal — before it
// will risk a cancel; any error or mismatch (including "no turn observed
// at all") takes the safe fallback. The one exception is turnService
// being unset entirely: with no turn identity obtainable at all, this
// preserves the exact unconditional-interrupt behavior every existing
// (turn-unaware) caller and test exercises.
//
// Note this deliberately does *not* also gate on isQueuedDispatchInFlight
// when the turn *is* confirmed unchanged: a cancel (via
// cancelAndTakeForPeerMessage below) supersedes whatever another dispatch
// for this same session was in the middle of settling — e.g. a second
// parent message arriving right behind a first one whose own dispatch
// hasn't yet reached PromptTask — so it must still be allowed to cancel
// and take its own entry rather than being blocked by a marker the cancel
// itself is about to invalidate.
func (s *Service) QueueAndInterruptForPeerMessage(ctx context.Context, identity messagequeue.QueueSessionIdentity, prompt string, metadata map[string]interface{}) (*messagequeue.QueuedMessage, bool, error) {
	taskID := identity.TaskID
	sessionID := identity.SessionID
	if s.messageQueue == nil {
		return nil, false, errors.New("message queue not available")
	}

	turnBeforeWait, turnPeekErr := s.peekActiveTurnID(ctx, sessionID)
	if turnPeekErr != nil {
		s.logger.Warn("failed to snapshot active turn before peer-message interrupt; will fall back to a promptable-only dispatch instead of risking a cancel of unrelated work",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(turnPeekErr))
	}

	guard := s.lockCancelInFlightGuard(sessionID)
	defer guard.release()

	queued, err := s.messageQueue.QueueMessageWithMetadataForSession(
		ctx, identity, prompt, "", messagequeue.QueuedByAgent, false, nil, metadata,
	)
	if err != nil {
		return nil, false, err
	}
	s.supersedeWorkflowWaitsForInput(ctx, taskID, sessionID)
	s.publishQueueStatusEventForIdentity(ctx, identity)
	if operation := s.currentCancellation(sessionID); operation != nil && operation.kind != cancellationKindPeer {
		s.logger.Debug("leaving peer message queued while a different cancellation source is in progress",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("queue_id", queued.ID))
		guard.unlock()
		if waitErr := s.waitForCancelInFlight(ctx, sessionID); waitErr != nil {
			return queued, false, waitErr
		}
		return queued, false, nil
	}

	if s.turnService != nil {
		turnNow, turnNowErr := s.peekActiveTurnID(ctx, sessionID)
		confirmedUnchanged := turnPeekErr == nil && turnNowErr == nil && turnBeforeWait != "" && turnNow == turnBeforeWait
		if !confirmedUnchanged {
			s.logger.Warn("active turn could not be confirmed unchanged while waiting to interrupt; dispatching only if already idle instead of risking a cancel of unrelated work",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.String("turn_before_wait", turnBeforeWait),
				zap.Bool("turn_peek_error", turnPeekErr != nil || turnNowErr != nil))
			dispatched, fallbackErr := s.takeIfPromptableLocked(ctx, identity, queued.ID)
			return queued, dispatched, fallbackErr
		}
	}

	dispatched, err := s.cancelAndTakeForPeerMessage(ctx, identity, queued.ID, guard.unlock, guard.relockWithContext)
	return queued, dispatched, err
}

// CompleteTask explicitly completes a task and stops all its agents
func (s *Service) CompleteTask(ctx context.Context, taskID string) error {
	s.logger.Info("completing task",
		zap.String("task_id", taskID))
	if gateReader, ok := s.taskRepo.(interface {
		GetTaskCompletionGate(context.Context, string) (*models.TaskCompletionGateSnapshot, error)
	}); ok {
		gate, err := gateReader.GetTaskCompletionGate(ctx, taskID)
		if err != nil {
			return fmt.Errorf("failed to check task completion requirements: %w", err)
		}
		if gate != nil && gate.Blocked {
			return repoerrors.ErrTaskCompletionGateBlocked
		}
	}

	// Stop all agents for this task (which will trigger AgentCompleted events and update session states)
	if s.lspLeases != nil {
		s.lspLeases.StopLSPLeasesForTask(taskID)
	}
	if err := s.executor.StopByTaskID(ctx, taskID, "task completed by user", false); err != nil {
		// If agents are already stopped, just update the task state directly
		s.logger.Warn("failed to stop agents, updating task state directly",
			zap.String("task_id", taskID),
			zap.Error(err))
	}

	// Update task state to COMPLETED
	if err := s.taskRepo.UpdateTaskState(ctx, taskID, v1.TaskStateCompleted); err != nil {
		return fmt.Errorf("failed to update task state: %w", err)
	}
	s.processParentChildrenCompletedForTaskState(ctx, taskID, v1.TaskStateCompleted)

	s.logger.Info("task marked as COMPLETED",
		zap.String("task_id", taskID))
	return nil
}

// contextResetMessage is the synthetic status message the chat renders as a
// "Context reset" divider. Both the manual reset path and the workflow-driven
// on-enter reset emit this exact text so the two paths cannot drift.
const contextResetMessage = "Context reset — new conversation started"

// createContextResetMessage inserts the synthetic contextResetMessage status
// row for a session. Callers must only invoke it when an actual reset occurred
// (e.g. not for a never-started CREATED session, which has no prior
// conversation to clear).
func (s *Service) createContextResetMessage(ctx context.Context, taskID, sessionID string) {
	if s.messageCreator == nil {
		return
	}
	if err := s.messageCreator.CreateSessionMessage(
		ctx, taskID,
		contextResetMessage,
		sessionID, string(v1.MessageTypeStatus),
		s.getActiveTurnID(sessionID),
		nil, false,
	); err != nil {
		s.logger.Warn("failed to create context reset message",
			zap.String("session_id", sessionID), zap.Error(err))
	}
}

// ResetAgentContext resets the agent's conversation context for a session,
// clearing conversation history while preserving the workspace environment.
func (s *Service) ResetAgentContext(ctx context.Context, sessionID string) error {
	if err := s.authorizeSession(ctx, sessionID); err != nil {
		return err
	}

	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("session not found: %w", err)
	}
	if session.State != models.TaskSessionStateWaitingForInput {
		return fmt.Errorf("agent must be idle to reset context, current state: %s", session.State)
	}
	if hasRunning, hasErr := s.repo.HasExecutorRunningRow(ctx, sessionID); hasErr != nil || !hasRunning {
		return fmt.Errorf("no active agent execution for session %s", sessionID)
	}
	s.clearLowDiskResumeAfterUserAction(ctx, sessionID)

	// Set STARTING so frontend disables input and shows restarting state
	s.updateTaskSessionState(ctx, session.TaskID, sessionID, models.TaskSessionStateStarting, "", false, session)

	if ok := s.resetAgentContext(ctx, session.TaskID, session, "user_request"); !ok {
		// Restore WAITING_FOR_INPUT on failure
		s.setSessionWaitingForInput(ctx, session.TaskID, sessionID)
		return fmt.Errorf("failed to reset agent context for session %s", sessionID)
	}

	// Restore WAITING_FOR_INPUT — handleAgentReady ignores events during reset
	s.setSessionWaitingForInput(ctx, session.TaskID, sessionID)

	s.createContextResetMessage(ctx, session.TaskID, sessionID)
	return nil
}

// GetQueuedTasks returns tasks in the queue
func (s *Service) GetQueuedTasks() []*queue.QueuedTask {
	return s.queue.List()
}
