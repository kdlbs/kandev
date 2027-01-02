package executor

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/agent/planinjection"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/constants"
	"github.com/kandev/kandev/internal/common/subproc"
	"github.com/kandev/kandev/internal/gitconfigenv"
	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/kandev/kandev/internal/orchestrator/sessionstate"
	"github.com/kandev/kandev/internal/repoclone"
	"github.com/kandev/kandev/internal/sysprompt"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/worktree"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"go.uber.org/zap"
)

// isConfigModeSession returns true if the session has config_mode: true in its metadata.
// Config-mode sessions are dedicated settings-chat sessions that get config MCP tools.
func isConfigModeSession(session *models.TaskSession) bool {
	if session == nil || session.Metadata == nil {
		return false
	}
	cm, ok := session.Metadata["config_mode"].(bool)
	return ok && cm
}

// resolveCoordinatorSessionStart runs the fail-closed checks for a
// coordinator-origin task: the executor must have a CoordinatorLookup wired,
// the task must resolve to a live coordinator, and that coordinator's agent
// and executor profiles must both be ready
// (docs/specs/coordinator/system-design/copilot.md#fail-closed). Returns the
// coordinator id on success; any failure here stops the session start.
func (e *Executor) resolveCoordinatorSessionStart(ctx context.Context, taskID string) (string, error) {
	if e.coordinators == nil {
		return "", fmt.Errorf("coordinator task %s: coordinator lookup is not configured", taskID)
	}
	coordinatorID, ok, err := e.coordinators.CoordinatorForConversationTask(ctx, taskID)
	if err != nil {
		return "", fmt.Errorf("resolve coordinator for task %s: %w", taskID, err)
	}
	if !ok {
		return "", fmt.Errorf("task %s is not a live coordinator conversation task", taskID)
	}
	ready, err := e.coordinators.CoordinatorProfilesReady(ctx, coordinatorID)
	if err != nil {
		return "", fmt.Errorf("check coordinator %s profile readiness: %w", coordinatorID, err)
	}
	if !ready {
		return "", fmt.Errorf("coordinator %s agent or executor profile is not ready", coordinatorID)
	}
	return coordinatorID, nil
}

// coordinatorMatchesAbsentTask reports whether taskID (whose task row cannot
// be read — deleted or never existed) is nonetheless some coordinator's
// current conversation task. A match or a lookup error fails the caller's
// session start; only "no lookup wired" (feature off) or "no match" lets the
// caller fall through to the ordinary no-row behavior
// (docs/specs/coordinator/system-design/copilot.md#fail-closed).
func (e *Executor) coordinatorMatchesAbsentTask(ctx context.Context, taskID string) (bool, error) {
	if e.coordinators == nil {
		return false, nil
	}
	_, ok, err := e.coordinators.CoordinatorForConversationTask(ctx, taskID)
	if err != nil {
		return false, fmt.Errorf("resolve coordinator for task %s: %w", taskID, err)
	}
	return ok, nil
}

func (e *Executor) resolveTaskLaunchScope(ctx context.Context, taskID string) (lifecycle.TaskLaunchScope, error) {
	if taskID == "" {
		return lifecycle.TaskLaunchScopeUnknown, nil
	}
	task, err := e.repo.GetTask(ctx, taskID)
	if err != nil {
		return lifecycle.TaskLaunchScopeUnknown, fmt.Errorf("load task launch scope: %w", err)
	}
	if task == nil {
		return lifecycle.TaskLaunchScopeUnknown, nil
	}
	if models.IsAutomationTaskOrigin(task.Origin) {
		return lifecycle.TaskLaunchScopeAutomation, nil
	}
	if task.IsFromOffice {
		return lifecycle.TaskLaunchScopeOffice, nil
	}
	return lifecycle.TaskLaunchScopeTask, nil
}

// resolveTaskSessionMCPMode derives restricted MCP access from canonical task
// ownership and session purpose
// (docs/specs/coordinator/system-design/copilot.md#principal-and-mode). The
// task is loaded first so a read error fails every session, config-mode
// included; a coordinator-origin task then wins regardless of config_mode.
func (e *Executor) resolveTaskSessionMCPMode(ctx context.Context, taskID string, session *models.TaskSession, allowTitleTool bool) (string, error) {
	task, err := e.repo.GetTask(ctx, taskID)
	notFound := errors.Is(err, repoerrors.ErrTaskNotFound)
	if err != nil && !notFound {
		return "", fmt.Errorf("load task for MCP mode: %w", err)
	}
	noRow := task == nil

	if task != nil && task.Origin == models.TaskOriginCoordinator {
		if _, cErr := e.resolveCoordinatorSessionStart(ctx, taskID); cErr != nil {
			return "", cErr
		}
		return McpModeCoordinator, nil
	}
	if noRow {
		matched, cErr := e.coordinatorMatchesAbsentTask(ctx, taskID)
		if cErr != nil {
			return "", cErr
		}
		if matched {
			return "", fmt.Errorf("task %s resolves to a coordinator but has no task row", taskID)
		}
	}

	if task != nil {
		_, managed, policyErr := models.ManagedToolPolicyFromTask(task)
		if policyErr != nil {
			return "", fmt.Errorf("resolve managed conversation MCP policy: %w", policyErr)
		}
		if managed {
			return McpModeManagedConversation, nil
		}
	}

	if isConfigModeSession(session) {
		return McpModeConfig, nil
	}

	if noRow {
		if notFound {
			return "", fmt.Errorf("load task for MCP mode: %w", err)
		}
		return "", nil
	}
	if task.Origin == models.TaskOriginAutomationRun {
		return McpModeAutomation, nil
	}
	if task.AgentProjectID != "" {
		switch task.AgentProjectTier {
		case "coordinator":
			return McpModeProjectCoordinator, nil
		case "economy", "frontier":
			return McpModeProjectWorker, nil
		default:
			return "", fmt.Errorf("project task MCP tier is invalid")
		}
	}
	if task.IsFromOffice {
		return McpModeOffice, nil
	}
	if allowTitleTool && models.IsAgentTitleOwner(task.Metadata, session.ID) {
		return McpModeTaskTitlePending, nil
	}
	return "", nil
}

// resolveSessionMCPProfile adds agent-specific capabilities to the task
// session profile. Every profile sent to a session or used for its prompt
// comes from here.
func (e *Executor) resolveSessionMCPProfile(ctx context.Context, taskID string, session *models.TaskSession, allowTitleTool bool) (mcpprofile.Context, error) {
	profile, err := e.resolveTaskSessionMCPProfile(ctx, taskID, session, allowTitleTool)
	if err != nil {
		return profile, err
	}
	return reconcilePostMessageCapability(profile, session), nil
}

// claudeACPAgentID is the agent type whose model API path summarizes prose
// written between tool calls.
const claudeACPAgentID = "claude-acp"

const agentProcessStartupTimeout = 5 * time.Minute

// reconcilePostMessageCapability offers post_message_kandev exactly when the
// session's current agent is Claude ACP and the profile can ask operator
// questions. A profile prepared for a different agent is corrected here.
func reconcilePostMessageCapability(profile mcpprofile.Context, session *models.TaskSession) mcpprofile.Context {
	eligible := session != nil && profile.HasCapability(mcpprofile.CapabilityUserQuestion) &&
		models.StringFromAny(session.AgentProfileSnapshot["agent_name"]) == claudeACPAgentID
	if eligible {
		return profile.WithCapability(mcpprofile.CapabilityPostMessage)
	}
	return profile.WithoutCapability(mcpprofile.CapabilityPostMessage)
}

func (e *Executor) resolveTaskSessionMCPProfile(ctx context.Context, taskID string, session *models.TaskSession, allowTitleTool bool) (mcpprofile.Context, error) {
	task, err := e.repo.GetTask(ctx, taskID)
	notFound := errors.Is(err, repoerrors.ErrTaskNotFound)
	if err != nil && !notFound {
		return mcpprofile.Context{}, fmt.Errorf("load task for MCP profile: %w", err)
	}
	noRow := task == nil

	if task != nil && task.Origin == models.TaskOriginCoordinator {
		if _, cErr := e.resolveCoordinatorSessionStart(ctx, taskID); cErr != nil {
			return mcpprofile.Context{}, cErr
		}
		profile := mcpprofile.NewCoordinator()
		if err := bindCoordinatorToolPolicy(&profile, task, e.coordinators.Phase2Enabled()); err != nil {
			return mcpprofile.Context{}, err
		}
		return e.withTaskCapabilities(profile), nil
	}
	if noRow {
		matched, cErr := e.coordinatorMatchesAbsentTask(ctx, taskID)
		if cErr != nil {
			return mcpprofile.Context{}, cErr
		}
		if matched {
			return mcpprofile.Context{}, fmt.Errorf("task %s resolves to a coordinator but has no task row", taskID)
		}
	}
	if task != nil {
		policy, managed, policyErr := models.ManagedToolPolicyFromTask(task)
		if policyErr != nil {
			return mcpprofile.Context{}, fmt.Errorf("resolve managed conversation MCP policy: %w", policyErr)
		}
		if managed {
			return mcpprofile.New(mcpprofile.SurfaceManagedConversation, nil, nil).WithManagedToolPolicy(*policy), nil
		}
	}
	if isConfigModeSession(session) {
		capabilities := []mcpprofile.Capability{mcpprofile.CapabilityUserQuestion}
		if session.IsPassthrough {
			capabilities = nil
		}
		return e.withTaskCapabilities(mcpprofile.New(mcpprofile.SurfaceConfiguration, capabilities, nil)), nil
	}

	if noRow {
		if notFound {
			return mcpprofile.Context{}, fmt.Errorf("load task for MCP profile: %w", err)
		}
		// A few lifecycle paths can prepare a request from a session snapshot
		// before the task row is visible (and older executor fakes model that
		// state). Keep the legacy kanban profile in that narrow case; production
		// task launches resolve the persisted task above and therefore still get
		// the exact office/autopilot capability set.
		return e.withTaskCapabilities(mcpprofile.Legacy("", session != nil && session.IsPassthrough, nil)), nil
	}
	if task.Origin == models.TaskOriginAutomationRun {
		return e.withTaskCapabilities(mcpprofile.NewAutomation()), nil
	}
	if task.AgentProjectID != "" {
		switch task.AgentProjectTier {
		case "coordinator":
			return mcpprofile.New(mcpprofile.SurfaceProjectCoordinator, []mcpprofile.Capability{mcpprofile.CapabilityUserQuestion}, nil), nil
		case "economy", "frontier":
			capabilities := []mcpprofile.Capability{mcpprofile.CapabilityParentQuestion}
			if session == nil || session.IsPassthrough {
				capabilities = nil
			}
			return mcpprofile.New(mcpprofile.SurfaceProjectWorker, capabilities, nil), nil
		default:
			return mcpprofile.Context{}, fmt.Errorf("project task MCP tier is invalid")
		}
	}
	surface := mcpprofile.SurfaceKanbanTask
	if task.IsFromOffice {
		surface = mcpprofile.SurfaceOfficeTask
	}
	capabilities := make([]mcpprofile.Capability, 0, 2)
	if task.Autopilot {
		if task.ParentID != "" && !session.IsPassthrough {
			capabilities = append(capabilities, mcpprofile.CapabilityParentQuestion)
		}
	} else if !session.IsPassthrough {
		capabilities = append(capabilities, mcpprofile.CapabilityUserQuestion)
	}
	if allowTitleTool && surface == mcpprofile.SurfaceKanbanTask && models.IsAgentTitleOwner(task.Metadata, session.ID) {
		capabilities = append(capabilities, mcpprofile.CapabilityTaskTitle)
	}
	profile := mcpprofile.New(surface, capabilities, nil)
	setupCapabilityTask := task.Origin == models.TaskOriginEnvironmentSetup ||
		(surface == mcpprofile.SurfaceKanbanTask && !task.IsEphemeral && session != nil && !session.IsPassthrough)
	if setupCapabilityTask && session != nil && !session.IsPassthrough && e.environmentSetupReader != nil {
		authorized, authErr := e.environmentSetupReader.EnvironmentSetupSessionAuthorized(ctx, task.ID, session.ID)
		if authErr != nil {
			return mcpprofile.Context{}, authErr
		}
		if authorized {
			profile = profile.WithCapability(mcpprofile.CapabilityEnvironmentSetup)
		}
	}
	return e.withTaskCapabilities(profile), nil
}

// ResolveTaskSessionMCPProfile returns the backend-owned MCP profile that will
// be sent to a session launch. Prompt producers use this read-only view so
// optional guidance follows the same surface and capability resolver as the
// runtime MCP server.
func (e *Executor) ResolveTaskSessionMCPProfile(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	allowTitleTool bool,
) (mcpprofile.Context, error) {
	return e.resolveSessionMCPProfile(ctx, taskID, session, allowTitleTool)
}

func (e *Executor) withTaskCapabilities(profile mcpprofile.Context) mcpprofile.Context {
	if e == nil {
		return profile
	}
	if e.canvasesEnabled && profile.Surface == mcpprofile.SurfaceKanbanTask {
		profile = profile.WithCapability(mcpprofile.CapabilityCanvas)
	}
	if e.workspaceCollaborationEnabled &&
		(profile.Surface == mcpprofile.SurfaceKanbanTask || profile.Surface == mcpprofile.SurfaceAutomation) {
		profile = profile.WithCapability(mcpprofile.CapabilityWorkspaceCollaborationReport)
	}
	return profile
}

// isContainerizedExecutor returns true for executor types that run agents in
// containers or remote sandboxes (Docker variants, Sprites, and Kubernetes).
// These are the same executors that need explicitly configured remote
// credentials and the kandev-managed feature branch propagated through env
// metadata.
func isContainerizedExecutor(executorType string) bool {
	return models.IsContainerizedExecutorType(models.ExecutorType(executorType))
}

// executorNeedsResolvedCredentials reports whether an executor runs the agent
// off the control-plane host and therefore needs explicitly selected profile
// credentials resolved into req.Env. This is every containerized executor plus
// SSH, whose remote agentctl only receives the keys we forward in req.Env.
func executorNeedsResolvedCredentials(executorType string) bool {
	return isContainerizedExecutor(executorType) ||
		models.ExecutorType(executorType) == models.ExecutorTypeSSH
}

func claimAgentStartAttempt(session *models.TaskSession) string {
	if session.Metadata == nil {
		session.Metadata = make(map[string]interface{})
	}
	attemptID := uuid.NewString()
	session.Metadata[models.SessionMetaKeyAgentStartAttemptID] = attemptID
	return attemptID
}

// runAgentProcessAsync starts the agent subprocess in a background goroutine.
// On error it marks the session as FAILED. The task is also marked FAILED only
// when escalateTaskOnFailure is true; resume callers pass false so a transient
// background bootstrap error does not destructively overwrite the task's
// existing state (e.g. REVIEW). fromResume is forwarded to onAgentStartFailed
// so the orchestrator can suppress user-facing toasts on background recovery.
// On success it calls onSuccess with a context derived from ctx. Ordinary
// starts detach from request cancellation; resume starts marked by
// WithCancellableResumeContext retain cancellation so an explicit stop can
// interrupt a startup that is still waiting for ACP readiness.
func (e *Executor) runAgentProcessAsync(
	ctx context.Context,
	taskID, sessionID, agentExecutionID string,
	onSuccess func(context.Context),
	escalateTaskOnFailure, fromResume bool,
	expectedStartAttemptID ...string,
) {
	e.runAgentProcessAsyncWithObservation(
		ctx,
		taskID,
		sessionID,
		agentExecutionID,
		"",
		onSuccess,
		escalateTaskOnFailure,
		fromResume,
		expectedStartAttemptID...,
	)
}

// runAgentProcessAsyncWithObservation starts an agent process after the
// caller has persisted STARTING. The observation stays in this shared seam so
// full launches, existing-workspace starts, and resumes all inspect the same
// durable state immediately before process startup.
func (e *Executor) runAgentProcessAsyncWithObservation(
	ctx context.Context,
	taskID, sessionID, agentExecutionID, observationSite string,
	onSuccess func(context.Context),
	escalateTaskOnFailure, fromResume bool,
	expectedStartAttemptID ...string,
) <-chan error {
	result := make(chan error, 1)
	e.auditCeilingBypass(ctx, "runAgentProcessAsync", sessionID, true, zap.String("agent_execution_id", agentExecutionID))
	releaseAdmission, admissionRetained := retainLaunchAdmission(ctx)
	if !admissionRetained {
		result <- ErrSessionDeletionInProgress
		close(result)
		return result
	}
	var startAttemptID string
	if len(expectedStartAttemptID) > 0 {
		startAttemptID = expectedStartAttemptID[0]
	}
	go func() {
		var startupErr error
		defer func() {
			releaseAdmission()
			result <- startupErr
			close(result)
		}()
		startParent := context.WithoutCancel(ctx)
		updateCtx := startParent
		if isCancellableResumeContext(ctx) {
			startParent = ctx
			updateCtx = ctx
		}
		startCtx, cancel := context.WithTimeout(startParent, agentProcessStartupTimeout)
		defer cancel()

		if observationSite != "" {
			e.observeSessionCoresidency(startCtx, observationSite, taskID, sessionID)
		}

		if err := e.agentManager.StartAgentProcess(startCtx, agentExecutionID); err != nil {
			startupErr = err
			if errors.Is(err, lifecycle.ErrAgentReattachment) {
				cleanupCtx := context.WithoutCancel(updateCtx)
				owned, _, ownershipErr := e.bootstrapFailureOwnsSession(
					cleanupCtx, sessionID, agentExecutionID, startAttemptID,
				)
				if ownershipErr != nil {
					e.logger.Warn("failed to verify ownership after agent reattachment failure",
						zap.String("task_id", taskID),
						zap.String("session_id", sessionID),
						zap.String("agent_execution_id", agentExecutionID),
						zap.Error(ownershipErr))
					return
				}
				if !owned {
					return
				}
				e.logger.Warn("existing agent reattachment failed; preserving the live peer",
					zap.String("task_id", taskID),
					zap.String("session_id", sessionID),
					zap.String("agent_execution_id", agentExecutionID),
					zap.Error(err))
				e.notifyAgentProcessStartFailed(cleanupCtx, taskID, sessionID, agentExecutionID, err)
				return
			}
			if isNativeRestoreStartupContext(ctx) {
				// Native restore has a caller waiting for this result. That owner
				// classifies the actual error and tears down this exact execution.
				e.logger.Warn("native conversation restore failed", zap.String("agent_execution_id", agentExecutionID), zap.Error(routingerr.SanitizeError(err)))
				return
			}
			if isCancellableResumeContext(ctx) && ctx.Err() != nil {
				// A cancelled resume owns no failure projection. Use the exact
				// execution ID for bounded cleanup, then let the orchestrator
				// release any launch-side claim without publishing FAILED.
				cleanupCtx := context.WithoutCancel(ctx)
				attemptOwned := e.stopFailedStartExecutionIfCurrentAttempt(
					cleanupCtx, taskID, sessionID, agentExecutionID, startAttemptID, lifecycle.StopReasonCancelledResume,
				)
				if attemptOwned {
					e.notifyAgentProcessStartFailed(cleanupCtx, taskID, sessionID, agentExecutionID, err)
				}
				return
			}
			if errors.Is(err, lifecycle.ErrAgentStartupInterruptedByShutdown) {
				e.handleInterruptedStartup(updateCtx, taskID, sessionID, agentExecutionID, startAttemptID)
				return
			}
			attemptOwned := e.handleAgentProcessStartFailure(
				updateCtx, taskID, sessionID, agentExecutionID, err,
				escalateTaskOnFailure, fromResume, startAttemptID,
			)
			if attemptOwned {
				e.notifyAgentProcessStartFailed(updateCtx, taskID, sessionID, agentExecutionID, err)
			}
			return
		}
		if _, terminal := e.stopStartedExecutionIfSessionTerminal(
			updateCtx,
			sessionID,
			agentExecutionID,
			"terminal post-start race",
			startAttemptID,
		); terminal {
			startupErr = lifecycle.ErrSessionTerminal
			return
		}
		if isCancellableResumeContext(ctx) && ctx.Err() != nil {
			startupErr = ctx.Err()
			if e.isReattachedExistingStartup(agentExecutionID) {
				e.notifyAgentProcessStartFailed(context.WithoutCancel(ctx), taskID, sessionID, agentExecutionID, context.Canceled)
				return
			}
			if isNativeRestoreStartupContext(ctx) {
				return
			}
			// The provider ignored cancellation and reported success late. Do
			// not run the resume success callback or restore task/session state.
			// Teardown is exact-execution scoped so a retry cannot be stopped.
			attemptOwned := e.stopFailedStartExecutionIfCurrentAttempt(
				context.WithoutCancel(ctx), taskID, sessionID, agentExecutionID, startAttemptID, lifecycle.StopReasonCancelledResume,
			)
			if attemptOwned {
				e.notifyAgentProcessStartFailed(context.WithoutCancel(ctx), taskID, sessionID, agentExecutionID, context.Canceled)
			}
			return
		}

		onSuccess(updateCtx)
		e.notifyAgentProcessStarted(updateCtx, taskID, sessionID, agentExecutionID)
	}()
	return result
}

type startupDispositionProvider interface {
	StartupDisposition(string) lifecycle.AgentStartupDisposition
}

func (e *Executor) isReattachedExistingStartup(agentExecutionID string) bool {
	provider, ok := e.agentManager.(startupDispositionProvider)
	return ok && provider.StartupDisposition(agentExecutionID) == lifecycle.AgentStartupReattachedExisting
}

func (e *Executor) handleAgentProcessStartFailure(
	ctx context.Context,
	taskID, sessionID, agentExecutionID string,
	startErr error,
	escalateTaskOnFailure, fromResume bool,
	expectedStartAttemptID ...string,
) bool {
	var startAttemptID string
	if len(expectedStartAttemptID) > 0 {
		startAttemptID = expectedStartAttemptID[0]
	}
	// A cancelled context or a terminal-session error is a benign teardown race
	// (the session ended while StartAgentProcess was blocked), not a genuine
	// start fault, so it logs at WARN without a stacktrace. DeadlineExceeded
	// is NOT treated as teardown: runAgentProcessAsync owns a 5-minute startup
	// deadline, and a hung agent that hits it on a still-active session is a
	// real operational failure that must stay at ERROR.
	if errors.Is(startErr, context.Canceled) ||
		errors.Is(startErr, lifecycle.ErrSessionTerminal) {
		e.logger.Warn("agent process start aborted by session teardown",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("agent_execution_id", agentExecutionID),
			zap.Error(startErr))
	} else {
		e.logger.Error("failed to start agent process",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("agent_execution_id", agentExecutionID),
			zap.Error(startErr))
	}

	owned, cleanupSafe, ownershipErr := e.bootstrapFailureOwnsSession(
		ctx, sessionID, agentExecutionID, startAttemptID,
	)
	if ownershipErr != nil {
		e.logger.Warn("failed to verify execution before bootstrap failure projection",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("agent_execution_id", agentExecutionID),
			zap.Error(ownershipErr))
		if startAttemptID == "" {
			e.stopFailedStartExecution(ctx, agentExecutionID, "bootstrap ownership check")
		}
		return false
	}
	if !owned {
		e.logger.Info("ignoring bootstrap failure from superseded start attempt",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("agent_execution_id", agentExecutionID))
		if cleanupSafe {
			e.stopFailedStartExecution(ctx, agentExecutionID, "superseded bootstrap failure")
		}
		return false
	}

	// A terminal transition may have landed while StartAgentProcess was
	// blocked. Drop all failure/recovery side effects in that case. CANCELLED
	// owns teardown only when another path has claimed this exact execution.
	if terminalState, terminal := e.currentTerminalSessionState(ctx, sessionID); terminal {
		if terminalState != models.TaskSessionStateCancelled ||
			e.claimForcedExecutionCleanup(sessionID, agentExecutionID) {
			e.stopFailedStartExecution(ctx, agentExecutionID, "terminal start race")
		}
		return true
	}

	// Let the orchestrator route recoverable failures before committing FAILED.
	if e.onAgentStartFailed != nil && e.onAgentStartFailed(
		ctx, taskID, sessionID, agentExecutionID, startErr, fromResume,
	) {
		return true
	}

	errorValue := e.buildBootstrapLastAgentError(
		ctx, taskID, sessionID, agentExecutionID, startErr, fromResume,
	)
	changed, finalState, transitionErr := e.commitBootstrapFailure(
		ctx, taskID, sessionID, agentExecutionID, startAttemptID, errorValue, fromResume,
	)
	if transitionErr != nil {
		e.logger.Warn("failed to commit bootstrap failure projection",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("agent_execution_id", agentExecutionID),
			zap.Error(transitionErr))
		if changed && finalState == models.TaskSessionStateFailed && e.onBootstrapFailureMessageRepair != nil {
			if repairErr := e.onBootstrapFailureMessageRepair(
				ctx, taskID, sessionID, agentExecutionID, errorValue,
			); repairErr != nil {
				e.logger.Warn("failed to repair bootstrap failure history",
					zap.String("task_id", taskID),
					zap.String("session_id", sessionID),
					zap.String("agent_execution_id", agentExecutionID),
					zap.Error(repairErr))
			}
		}
	} else if !changed {
		// A compare-and-set miss leaves cleanup ownership unknown. Startup
		// retries may reuse the same execution ID, so only legacy callers
		// without attempt evidence can safely use the execution-wide cleanup.
		if startAttemptID == "" {
			e.stopFailedStartExecution(ctx, agentExecutionID, "superseded bootstrap failure")
		}
		return false
	}

	if changed && finalState == models.TaskSessionStateFailed && escalateTaskOnFailure {
		if updateErr := e.writeTaskFailedForRuntime(ctx, taskID, sessionID); updateErr != nil {
			e.logger.Warn("failed to mark task as failed after start error",
				zap.String("task_id", taskID),
				zap.Error(updateErr))
		}
	} else if changed && finalState == models.TaskSessionStateFailed {
		e.writeTaskReviewStateIfNoWorkingSessions(ctx, taskID, sessionID)
	}

	// The agent process never fully started. Skip forced cleanup only when a
	// concurrent path owns teardown for this exact cancelled execution.
	if finalState != models.TaskSessionStateCancelled ||
		e.claimForcedExecutionCleanup(sessionID, agentExecutionID) {
		e.stopFailedStartExecution(ctx, agentExecutionID, "start failure")
	}
	return true
}

func (e *Executor) claimForcedExecutionCleanup(sessionID, agentExecutionID string) bool {
	if e.onExecutionCleanupClaim == nil {
		return true
	}
	return e.onExecutionCleanupClaim(sessionID, agentExecutionID)
}

func (e *Executor) stopFailedStartExecution(ctx context.Context, agentExecutionID, phase string) {
	if stopErr := e.agentManager.StopAgentWithReason(
		ctx, agentExecutionID, lifecycle.StopReasonAgentBootstrapFailed, true,
	); stopErr != nil {
		e.logger.Warn("failed to clean up agent after "+phase,
			zap.String("agent_execution_id", agentExecutionID),
			zap.Error(stopErr))
	}
}

func (e *Executor) stopFailedStartExecutionIfCurrentAttempt(
	ctx context.Context,
	taskID, sessionID, agentExecutionID string,
	expectedStartAttemptID string,
	phase string,
) bool {
	if expectedStartAttemptID == "" {
		e.stopFailedStartExecution(ctx, agentExecutionID, phase)
		return true
	}
	owned, cleanupSafe, err := e.bootstrapFailureOwnsSession(ctx, sessionID, agentExecutionID, expectedStartAttemptID)
	if err != nil {
		e.logger.Warn("failed to verify execution before startup cleanup",
			zap.String("session_id", sessionID),
			zap.String("agent_execution_id", agentExecutionID),
			zap.Error(err))
		return false
	}
	if owned || cleanupSafe {
		if e.onCancelledResumeExecutionCleanup != nil {
			e.onCancelledResumeExecutionCleanup(ctx, taskID, sessionID, agentExecutionID, expectedStartAttemptID)
		} else {
			e.stopFailedStartExecution(ctx, agentExecutionID, phase)
		}
	}
	return owned
}

// handleInterruptedStartup cleans up a launch whose shared startup operation
// this manager's shutdown cancelled. The session stays resumable: no failure
// projection, escalation or callback runs, and cleanup is limited to the
// captured execution when ownership and the exact-execution claim both hold.
func (e *Executor) handleInterruptedStartup(
	ctx context.Context,
	taskID, sessionID, agentExecutionID, expectedStartAttemptID string,
) {
	cleanupCtx := context.WithoutCancel(ctx)
	e.logger.Warn("agent startup interrupted by lifecycle shutdown",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID),
		zap.String("agent_execution_id", agentExecutionID))
	owned, cleanupSafe, ownershipErr := e.bootstrapFailureOwnsSession(
		cleanupCtx, sessionID, agentExecutionID, expectedStartAttemptID,
	)
	if ownershipErr != nil {
		e.logger.Warn("failed to verify execution before interrupted startup cleanup",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.String("agent_execution_id", agentExecutionID),
			zap.Error(ownershipErr))
		return
	}
	if !owned && !cleanupSafe {
		return
	}
	if !e.claimForcedExecutionCleanup(sessionID, agentExecutionID) {
		return
	}
	e.stopInterruptedStartupExecution(cleanupCtx, agentExecutionID)
}

func (e *Executor) stopInterruptedStartupExecution(ctx context.Context, agentExecutionID string) {
	e.stopFailedStartExecution(
		lifecycle.WithInterruptedStartupCleanup(ctx), agentExecutionID, "interrupted startup",
	)
}

func (e *Executor) currentTerminalSessionState(
	ctx context.Context,
	sessionID string,
) (models.TaskSessionState, bool) {
	session, err := e.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || !isStopTerminalSessionState(session.State) {
		return "", false
	}
	return session.State, true
}

func (e *Executor) stopStartedExecutionIfSessionTerminal(
	ctx context.Context,
	sessionID, agentExecutionID, phase string,
	expectedStartAttemptID ...string,
) (models.TaskSessionState, bool) {
	terminalState, terminal := e.currentTerminalSessionState(ctx, sessionID)
	if !terminal {
		return "", false
	}
	var expected string
	if len(expectedStartAttemptID) > 0 {
		expected = expectedStartAttemptID[0]
	}
	if expected == "" {
		if e.claimForcedExecutionCleanup(sessionID, agentExecutionID) {
			e.stopFailedStartExecution(ctx, agentExecutionID, phase)
		}
		return terminalState, true
	}
	owned, cleanupSafe, ownershipErr := e.bootstrapFailureOwnsSession(ctx, sessionID, agentExecutionID, expected)
	if ownershipErr != nil {
		e.logger.Warn("failed to verify execution before terminal startup cleanup",
			zap.String("session_id", sessionID),
			zap.String("agent_execution_id", agentExecutionID),
			zap.Error(ownershipErr))
		return terminalState, true
	}
	if (owned || cleanupSafe) && e.claimForcedExecutionCleanup(sessionID, agentExecutionID) {
		e.stopFailedStartExecution(ctx, agentExecutionID, phase)
	}
	return terminalState, true
}

// startAgentProcessAsync starts the agent subprocess and transitions its session
// to RUNNING before reconciling the owning task to IN_PROGRESS on success.
func (e *Executor) startAgentProcessAsync(ctx context.Context, taskID, sessionID, agentExecutionID string, expectedStartAttemptID ...string) {
	e.runAgentProcessAsyncWithObservation(ctx, taskID, sessionID, agentExecutionID, sessionCoresidencySiteLaunch, func(updCtx context.Context) {
		if !e.markSessionRunningAfterProcessStart(updCtx, taskID, sessionID) {
			return
		}
		if updateErr := e.writeTaskInProgressForRuntime(updCtx, taskID, sessionID); updateErr != nil {
			e.logger.Warn("failed to update task state to IN_PROGRESS after agent start",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.Error(updateErr))
		}
	}, true, false, expectedStartAttemptID...)
}

// markSessionRunningAfterProcessStart records that a successfully started
// process is active. Agent stream events may settle a fast turn before this
// callback runs, so only a still-STARTING session may move to RUNNING.
func (e *Executor) markSessionRunningAfterProcessStart(ctx context.Context, taskID, sessionID string) bool {
	session, err := e.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		e.logger.Warn("failed to load session after agent start",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
		return false
	}
	if session == nil {
		e.logger.Warn("session missing after agent start",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID))
		return false
	}

	switch session.State {
	case models.TaskSessionStateRunning:
		return true
	case models.TaskSessionStateStarting:
		changed, finalState, transitionErr := e.transitionSessionStateWithHook(
			ctx, taskID, sessionID, &session.State, models.TaskSessionStateRunning, "", nil,
		)
		if transitionErr != nil {
			e.logger.Warn("failed to mark session running after agent start",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.Error(transitionErr))
			return false
		}
		return changed || finalState == models.TaskSessionStateRunning
	default:
		return false
	}
}

func (e *Executor) stopUnstartedExecution(ctx context.Context, sessionID, agentExecutionID string) {
	if agentExecutionID == "" {
		return
	}
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if stopErr := e.agentManager.StopAgentWithReason(
		stopCtx, agentExecutionID, lifecycle.StopReasonAgentBootstrapFailed, true,
	); stopErr != nil {
		e.logger.Warn("failed to stop unstarted agent execution",
			zap.String("session_id", sessionID),
			zap.String("agent_execution_id", agentExecutionID),
			zap.Error(stopErr))
	}
}

func (e *Executor) cleanupUnstartedExecutionAfterPersistError(
	ctx context.Context,
	sessionID, agentExecutionID string,
	persistErr error,
) {
	var superseded *SessionStateSupersededError
	if errors.As(persistErr, &superseded) &&
		superseded.State == models.TaskSessionStateCancelled &&
		!e.claimForcedExecutionCleanup(sessionID, agentExecutionID) {
		return
	}
	e.stopUnstartedExecution(ctx, sessionID, agentExecutionID)
}

func (e *Executor) markTaskEnvironmentMaterializationFailed(
	ctx context.Context,
	env *models.TaskEnvironment,
	sessionID string,
) {
	if env == nil || env.Status != models.TaskEnvironmentStatusCreating || env.MaterializationSessionID != sessionID {
		return
	}
	if releaser, ok := e.repo.(taskEnvironmentMaterializationReleaser); ok {
		released, err := releaser.FailTaskEnvironmentMaterialization(ctx, sessionID)
		if err != nil {
			e.logger.Warn("failed to mark workspace materialization failed",
				zap.String("task_environment_id", env.ID),
				zap.Error(err))
			return
		}
		if released {
			env.Status = models.TaskEnvironmentStatusFailed
			env.MaterializationSessionID = ""
		}
		return
	}
	env.Status = models.TaskEnvironmentStatusFailed
	env.MaterializationSessionID = ""
	if err := e.repo.UpdateTaskEnvironment(ctx, env); err != nil {
		e.logger.Warn("failed to mark workspace materialization failed",
			zap.String("task_environment_id", env.ID),
			zap.Error(err))
	}
}

// reelectFailedTaskEnvironmentForLaunch hands the task's own failed environment
// to the launching session when it never created anything physical. A launch
// that loses the re-election waits for the winner or adopts its published
// workspace. An inherited environment, or one with workspace resources, keeps
// failing closed.
func (e *Executor) reelectFailedTaskEnvironmentForLaunch(
	ctx context.Context,
	task *v1.Task,
	session *models.TaskSession,
	env *models.TaskEnvironment,
) (*models.TaskEnvironment, error) {
	notAttachable := fmt.Errorf("%w: existing task environment is not attachable", models.ErrWorkspaceReuseUnsafe)
	reelector, ok := e.repo.(failedTaskEnvironmentReelector)
	if !ok || env.TaskID != task.ID {
		return nil, notAttachable
	}
	if taskEnvironmentHasWorkspaceResources(env) {
		return nil, models.ErrTaskEnvironmentResetRequired
	}
	reelected, err := reelector.ReelectFailedTaskEnvironmentMaterialization(ctx, env.ID, session.ID)
	if err != nil {
		return nil, fmt.Errorf("re-elect failed task environment: %w", err)
	}
	fresh, err := e.repo.GetTaskEnvironment(ctx, env.ID)
	if err != nil || fresh == nil {
		return nil, notAttachable
	}
	if reelected {
		e.logger.Info("re-elected failed task environment for a fresh materialization",
			zap.String("task_id", task.ID),
			zap.String("task_environment_id", env.ID),
			zap.String("session_id", session.ID))
		return fresh, nil
	}
	switch fresh.Status {
	case models.TaskEnvironmentStatusCreating:
		if fresh.MaterializationSessionID == session.ID {
			return fresh, nil
		}
		return e.waitForTaskEnvironmentReady(ctx, fresh.ID)
	case models.TaskEnvironmentStatusReady, models.TaskEnvironmentStatusStopped:
		return fresh, nil
	case models.TaskEnvironmentStatusFailed:
		// The re-election was refused and the row is still failed without an
		// owner, so the store's guard found physical evidence the snapshot
		// cannot see: workspace fields or retained Kubernetes inventory
		// (metadata recorded, control credentials possibly missing). Guidance
		// stays fail-closed reset.
		return nil, models.ErrTaskEnvironmentResetRequired
	}
	return nil, notAttachable
}

// taskEnvironmentHasWorkspaceResources includes a recorded preparation root
// when checking physical workspace evidence on
// an environment: a workspace path, container, sandbox, or live repository row.
func taskEnvironmentHasWorkspaceResources(env *models.TaskEnvironment) bool {
	if env.WorktreePreparationRoot != "" || env.WorkspacePath != "" || env.ContainerID != "" || env.SandboxID != "" {
		return true
	}
	for _, repo := range env.Repos {
		if repo != nil && repo.DeletedAt == nil {
			return true
		}
	}
	return false
}

// ReleaseTaskEnvironmentMaterialization stores failed for the creating task
// environment that sessionID still owns, so a launch that gives up before the
// workspace is ready does not leave its claim behind. Environments owned by
// another session are left alone.
func (e *Executor) ReleaseTaskEnvironmentMaterialization(ctx context.Context, taskID, sessionID string) {
	if taskID == "" || sessionID == "" || e.repo == nil {
		return
	}
	if releaser, ok := e.repo.(taskEnvironmentMaterializationReleaser); ok {
		released, err := releaser.FailTaskEnvironmentMaterialization(ctx, sessionID)
		if err != nil {
			e.logger.Warn("failed to release task environment materialization claim",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.Error(err))
			return
		}
		if released {
			e.logger.Info("released task environment materialization claim after the launch gave up",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID))
		}
		return
	}
	env, err := e.repo.GetTaskEnvironmentByTaskID(ctx, taskID)
	if err != nil {
		e.logger.Warn("failed to load task environment to release its materialization claim",
			zap.String("task_id", taskID),
			zap.Error(err))
		return
	}
	e.markTaskEnvironmentMaterializationFailed(ctx, env, sessionID)
}

func (e *Executor) writeTaskReviewStateIfNoWorkingSessions(ctx context.Context, taskID, failedSessionID string) {
	if e.onTaskReviewStateReconcile != nil {
		e.onTaskReviewStateReconcile(ctx, taskID, failedSessionID)
		return
	}

	if e.shouldSkipFailedStartReviewForTask(ctx, taskID, failedSessionID) {
		return
	}
	if e.failedSessionStillWorkingOrUnknown(ctx, taskID, failedSessionID) {
		return
	}
	if e.hasOtherWorkingSessions(ctx, taskID, failedSessionID) {
		return
	}
	// When onTaskStateChange is configured, it owns event publishing for
	// this write (see its doc comment) — keep routing through it rather
	// than bypassing it. Only when NEITHER callback is set (no orchestrator
	// wiring at all — production always wires both, see service.go's
	// exec.SetOnTaskStateChange/SetOnTaskReviewStateReconcile) do we fall
	// back to the archive-aware UpdateTaskStateIfCurrentIn CAS directly on
	// the repository, so even that raw path can't race an archive that
	// commits between shouldSkipFailedStartReviewForTask's read and this write.
	if e.onTaskStateChange != nil {
		if updateErr := e.onTaskStateChange(ctx, taskID, v1.TaskStateReview); updateErr != nil {
			e.logger.Warn("failed to update task state to REVIEW after start error",
				zap.String("task_id", taskID),
				zap.Error(updateErr))
		}
		return
	}
	if _, _, updateErr := e.repo.UpdateTaskStateIfCurrentIn(ctx, taskID, v1.TaskStateReview, []v1.TaskState{v1.TaskStateInProgress, v1.TaskStateScheduling}); updateErr != nil {
		e.logger.Warn("failed to update task state to REVIEW after start error",
			zap.String("task_id", taskID),
			zap.Error(updateErr))
	}
}

func (e *Executor) shouldSkipFailedStartReviewForTask(ctx context.Context, taskID, failedSessionID string) bool {
	task, err := e.repo.GetTask(ctx, taskID)
	if err != nil {
		e.logger.Warn("failed to load task before failed-start REVIEW state reconcile",
			zap.String("task_id", taskID),
			zap.String("session_id", failedSessionID),
			zap.Error(err))
		return true
	}
	if task != nil && task.IsFromOffice {
		e.logger.Debug("skipping failed-start task REVIEW state for office task",
			zap.String("task_id", taskID),
			zap.String("session_id", failedSessionID))
		return true
	}
	if task != nil && task.ArchivedAt != nil {
		e.logger.Debug("skipping failed-start task REVIEW state for archived task",
			zap.String("task_id", taskID),
			zap.String("session_id", failedSessionID))
		return true
	}
	return false
}

func (e *Executor) failedSessionStillWorkingOrUnknown(ctx context.Context, taskID, failedSessionID string) bool {
	if failedSessionID == "" {
		return false
	}
	session, err := e.repo.GetTaskSession(ctx, failedSessionID)
	if err != nil {
		e.logger.Warn("failed to load failed session before failed-start REVIEW state reconcile",
			zap.String("task_id", taskID),
			zap.String("session_id", failedSessionID),
			zap.Error(err))
		return true
	}
	if session != nil && isRuntimeWorkingSessionState(session.State) {
		e.logger.Debug("skipping failed-start task REVIEW state because failed session is active again",
			zap.String("task_id", taskID),
			zap.String("session_id", failedSessionID),
			zap.String("session_state", string(session.State)))
		return true
	}
	return false
}

// workingSessionSiblings lists taskID's sessions currently in a working
// runtime state, excluding excludeSessionID. hasOtherWorkingSessions (fails
// open: a read failure is treated as "assume other work is happening") and
// observeSessionCoresidency (fails closed: a read failure is recorded as a
// skip, never as zero siblings) both build on this one read+filter so their
// notion of "working" cannot drift apart from sessionstate.IsWorking.
func (e *Executor) workingSessionSiblings(ctx context.Context, taskID, excludeSessionID string) ([]string, error) {
	sessions, err := e.repo.ListTaskSessions(ctx, taskID)
	if err != nil {
		return nil, err
	}
	siblingIDs := make([]string, 0, len(sessions))
	for _, session := range sessions {
		if session == nil || (excludeSessionID != "" && session.ID == excludeSessionID) {
			continue
		}
		if isRuntimeWorkingSessionState(session.State) {
			siblingIDs = append(siblingIDs, session.ID)
		}
	}
	return siblingIDs, nil
}

func (e *Executor) hasOtherWorkingSessions(ctx context.Context, taskID, failedSessionID string) bool {
	siblingIDs, err := e.workingSessionSiblings(ctx, taskID, failedSessionID)
	if err != nil {
		e.logger.Warn("failed to list task sessions before failed-start REVIEW state reconcile",
			zap.String("task_id", taskID),
			zap.String("session_id", failedSessionID),
			zap.Error(err))
		return true
	}
	if len(siblingIDs) > 0 {
		e.logger.Debug("skipping failed-start task REVIEW state while another session is working",
			zap.String("task_id", taskID),
			zap.String("failed_session_id", failedSessionID),
			zap.String("blocking_session_id", siblingIDs[0]))
		return true
	}
	return false
}

// observeSessionCoresidency records, without changing any admission outcome,
// that site is about to start an agent process for sessionID while another
// session of the same task is already in a working runtime state, sharing
// one task workspace. Kandev permits this by design
// (REQ-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-001); this only makes the
// permitted condition observable (REQ-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-004).
// A sibling-read failure is recorded as a skip, never as an absence of
// co-residency, and never blocks the caller either way.
func (e *Executor) observeSessionCoresidency(ctx context.Context, site, taskID, sessionID string) {
	siblingIDs, err := e.workingSessionSiblings(ctx, taskID, sessionID)
	if err != nil {
		sessionCoresidencyObservationSkipped(sessionCoresidencySkipReadFailed)
		e.logger.Warn("skipped session co-residency observation: sibling session read failed",
			zap.String("site", site),
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
		return
	}
	if len(siblingIDs) == 0 {
		return
	}
	sessionCoresidencyAdmitted(site)
	e.logger.Warn("starting an agent while another session of this task is already working in the shared worktree; Kandev permits concurrent sessions on one task",
		zap.String("site", site),
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID),
		zap.Strings("sibling_session_ids", siblingIDs))
}

func isRuntimeWorkingSessionState(state models.TaskSessionState) bool {
	return sessionstate.IsWorking(state)
}

// updateTaskState updates a task's state, using the callback if set for event publishing,
// or falling back to the archive-aware CAS (UpdateTaskStateIfNotArchived) directly. Every
// call site here is a runtime-driven write (IN_PROGRESS on start/resume, FAILED on launch
// error) that must never resurrect an archived task's state (PR #1706 review).
func (e *Executor) updateTaskState(ctx context.Context, taskID string, state v1.TaskState) error {
	if e.onTaskStateChange != nil {
		return e.onTaskStateChange(ctx, taskID, state)
	}
	_, _, err := e.repo.UpdateTaskStateIfNotArchived(ctx, taskID, state)
	return err
}

// updateSessionState updates a session's state, using the callback if set for event publishing,
// or falling back to the raw repository.
func (e *Executor) updateSessionState(ctx context.Context, taskID, sessionID string, state models.TaskSessionState, errorMessage string) error {
	if e.onSessionStateChange != nil {
		return e.onSessionStateChange(ctx, taskID, sessionID, state, errorMessage)
	}
	return e.repo.UpdateTaskSessionState(ctx, sessionID, state, errorMessage)
}

// transitionSessionState updates a session only when its freshly observed
// state is non-terminal and different from the requested state. It returns the
// authoritative final state so callers can tell an accepted write from an
// idempotent or naturally-terminal race.
func (e *Executor) transitionSessionState(
	ctx context.Context,
	taskID, sessionID string,
	state models.TaskSessionState,
	errorMessage string,
) (bool, models.TaskSessionState, error) {
	return e.transitionSessionStateWithHook(ctx, taskID, sessionID, nil, state, errorMessage, nil)
}

func (e *Executor) transitionSessionStateWithHook(
	ctx context.Context,
	taskID, sessionID string,
	expectedState *models.TaskSessionState,
	state models.TaskSessionState,
	errorMessage string,
	onChanged func(),
) (bool, models.TaskSessionState, error) {
	if e.onSessionStateTransition != nil {
		return e.onSessionStateTransition(
			ctx, taskID, sessionID, expectedState, state, errorMessage, onChanged,
		)
	}

	current, err := e.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return false, "", fmt.Errorf("get session before state transition: %w", err)
	}
	if current == nil {
		return false, "", fmt.Errorf("get session before state transition: session %q is nil", sessionID)
	}
	if expectedState != nil && current.State != *expectedState {
		return false, current.State, nil
	}
	if isStopTerminalSessionState(current.State) || current.State == state {
		return false, current.State, nil
	}
	if err := e.updateSessionState(ctx, taskID, sessionID, state, errorMessage); err != nil {
		return false, current.State, err
	}
	refreshed, err := e.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return false, "", fmt.Errorf("get session after state transition: %w", err)
	}
	if refreshed == nil {
		return false, "", fmt.Errorf("get session after state transition: session %q is nil", sessionID)
	}
	if refreshed.State != state {
		return false, refreshed.State, nil
	}
	if onChanged != nil {
		onChanged()
	}
	return true, refreshed.State, nil
}

func isStopTerminalSessionState(state models.TaskSessionState) bool {
	return state == models.TaskSessionStateCompleted ||
		state == models.TaskSessionStateFailed ||
		state == models.TaskSessionStateCancelled
}

func allowsSessionStartingRecovery(
	nextState, expectedState, currentState models.TaskSessionState,
	promoteTask bool,
) bool {
	return allowsSessionStartingRecoveryWithPermission(
		nextState, expectedState, currentState, promoteTask, false,
	)
}

func allowsSessionStartingRecoveryWithPermission(
	nextState, expectedState, currentState models.TaskSessionState,
	promoteTask, allowCompletedResume bool,
) bool {
	return !promoteTask &&
		nextState == models.TaskSessionStateStarting &&
		currentState == expectedState &&
		(expectedState == models.TaskSessionStateFailed ||
			expectedState == models.TaskSessionStateCancelled ||
			(allowCompletedResume && expectedState == models.TaskSessionStateCompleted))
}

// updateSessionStarting persists a full session-row STARTING transition, using
// the orchestrator callback when present so task/session runtime state stays
// serialized with guarded REVIEW reconciliation.
func (e *Executor) updateSessionStarting(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	expectedState models.TaskSessionState,
	promoteTask bool,
) error {
	return e.updateSessionStartingWithOptions(
		ctx, taskID, session, expectedState, promoteTask, false,
	)
}

func (e *Executor) updateSessionStartingWithOptions(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	expectedState models.TaskSessionState,
	promoteTask, allowCompletedResume bool,
) error {
	if e.onSessionStartingWithOptions != nil {
		return e.onSessionStartingWithOptions(
			ctx, taskID, session, expectedState, promoteTask, allowCompletedResume,
		)
	}
	if e.onSessionStarting != nil {
		return e.onSessionStarting(ctx, taskID, session, expectedState, promoteTask)
	}
	current, err := e.repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		return err
	}
	if current == nil {
		return fmt.Errorf("%w: agent session not found: %s", models.ErrTaskSessionNotFound, session.ID)
	}
	allowedTerminalRecovery := allowsSessionStartingRecovery(
		session.State, expectedState, current.State, promoteTask,
	)
	if allowCompletedResume {
		allowedTerminalRecovery = allowsSessionStartingRecoveryWithPermission(
			session.State, expectedState, current.State, promoteTask, true,
		)
	}
	if isStopTerminalSessionState(current.State) && !allowedTerminalRecovery {
		return &SessionStateSupersededError{SessionID: session.ID, State: current.State}
	}
	return e.persistSessionFullRowIfCurrentState(ctx, session, expectedState)
}

func (e *Executor) persistSessionFullRowIfCurrentState(
	ctx context.Context,
	session *models.TaskSession,
	expected models.TaskSessionState,
) error {
	updater, ok := e.repo.(interface {
		UpdateTaskSessionIfCurrentStateForLaunch(
			context.Context,
			*models.TaskSession,
			models.TaskSessionState,
			string,
		) (bool, error)
	})
	if !ok {
		return fmt.Errorf("session launch requires parking-aware repository writes")
	}
	attemptID := models.StringFromAny(session.Metadata[models.SessionMetaKeyAgentStartAttemptID])
	changed, err := updater.UpdateTaskSessionIfCurrentStateForLaunch(ctx, session, expected, attemptID)
	if err != nil {
		return err
	}
	if changed {
		return nil
	}
	return e.classifyFailedSessionLaunchWrite(ctx, session, expected)
}

func (e *Executor) persistAgentStartAttemptIfCurrentState(
	ctx context.Context,
	session *models.TaskSession,
	expected models.TaskSessionState,
	attemptID string,
) error {
	updater, ok := e.repo.(interface {
		UpdateTaskSessionAgentStartAttemptIfCurrentStateForLaunch(
			context.Context,
			*models.TaskSession,
			models.TaskSessionState,
			string,
		) (bool, error)
	})
	if !ok {
		return fmt.Errorf("session launch requires parking-aware start-attempt writes")
	}
	changed, err := updater.UpdateTaskSessionAgentStartAttemptIfCurrentStateForLaunch(
		ctx, session, expected, attemptID,
	)
	if err != nil {
		return err
	}
	if changed {
		return nil
	}
	return e.classifyFailedSessionLaunchWrite(ctx, session, expected)
}

func (e *Executor) classifyFailedSessionLaunchWrite(
	ctx context.Context,
	session *models.TaskSession,
	expected models.TaskSessionState,
) error {
	current, err := e.repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		return err
	}
	if current == nil {
		return fmt.Errorf("%w: agent session not found: %s", models.ErrTaskSessionNotFound, session.ID)
	}
	if isStopTerminalSessionState(current.State) {
		return &SessionStateSupersededError{SessionID: session.ID, State: current.State}
	}
	// The current parking stamp is the durable ownership fence. It also catches
	// a park that has not changed WAITING_FOR_INPUT yet.
	if models.WorkflowParkingSupersedesLaunch(session, current, expected) {
		return &SessionStateSwitchedError{SessionID: session.ID, State: current.State}
	}
	if current.State == models.TaskSessionStateStarting || current.State == models.TaskSessionStateRunning {
		if current.State == models.TaskSessionStateRunning {
			return fmt.Errorf(
				"%w: %w: session %s state changed from %s to %s before runtime persistence",
				ErrExecutionAlreadyRunning,
				errSessionAdvancedToRunning,
				session.ID,
				expected,
				current.State,
			)
		}
		return fmt.Errorf(
			"%w: session %s state changed from %s to %s before runtime persistence",
			ErrExecutionAlreadyRunning,
			session.ID,
			expected,
			current.State,
		)
	}
	return fmt.Errorf(
		"session %s state changed from %s to %s before runtime persistence: %w",
		session.ID,
		expected,
		current.State,
		ErrSessionStateChangedBeforeStart,
	)
}

// shouldUseWorktree returns true if the given executor type should use Git worktrees.
func shouldUseWorktree(executorType string) bool {
	return models.ExecutorType(executorType) == models.ExecutorTypeWorktree
}

// repositoryCloneURL builds a clone URL for the repository. It prefers the
// provider info when present (HTTPS GitHub/GitLab/Bitbucket URL); otherwise
// it inspects the local checkout's `origin` remote. The latter lets local-only
// repos with a real remote (or a file:// remote, used by Docker E2E tests)
// participate in remote executors that clone inside the container/sandbox.
func repositoryCloneURL(repo *models.Repository) string {
	if strings.TrimSpace(repo.RemoteURL) != "" {
		return strings.TrimSpace(repo.RemoteURL)
	}
	if repo.ProviderOwner != "" && repo.ProviderName != "" {
		return providerHTTPSCloneURL(repo)
	}
	if repo.LocalPath == "" {
		return ""
	}
	cmd := subproc.NewGitCommand(context.Background(), "-C", repo.LocalPath, "remote", "get-url", "origin")
	out, err := subproc.RunGitOutputClass(context.Background(), subproc.GitLifecycle, cmd)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// providerHTTPSCloneURL derives the HTTPS clone URL from the persisted provider
// identity. Its host is authoritative: it carries the provider's real HTTPS
// origin, including a non-default port, which a clone URL from another
// transport cannot supply.
func providerHTTPSCloneURL(repo *models.Repository) string {
	if repo.ProviderOwner == "" || repo.ProviderName == "" {
		return ""
	}
	if strings.EqualFold(repo.Provider, "gitlab") && strings.TrimSpace(repo.ProviderHost) == "" {
		return ""
	}
	cloneURL, err := repoclone.CloneURLWithHost(
		repo.Provider, repo.ProviderHost, repo.ProviderOwner, repo.ProviderName, repoclone.ProtocolHTTPS,
	)
	if err != nil {
		return ""
	}
	return cloneURL
}

// sessionMutex is a per-session mutex whose acquisition can honor a request
// context while preserving the Lock/Unlock surface used by existing callers.
type sessionMutex struct {
	token chan struct{}
}

func newSessionMutex() *sessionMutex {
	m := &sessionMutex{token: make(chan struct{}, 1)}
	m.token <- struct{}{}
	return m
}

func (m *sessionMutex) Lock() {
	<-m.token
}

func (m *sessionMutex) Unlock() {
	m.token <- struct{}{}
}

func (m *sessionMutex) LockContext(ctx context.Context) error {
	if ctx == nil {
		m.Lock()
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-m.token:
	}
	if err := ctx.Err(); err != nil {
		m.Unlock()
		return err
	}
	return nil
}

// getSessionLock returns a per-session mutex, creating one if it doesn't exist.
// This serializes concurrent resume/launch operations on the same session to prevent
// duplicate agent processes after backend restart.
func (e *Executor) getSessionLock(sessionID string) *sessionMutex {
	val, _ := e.sessionLocks.LoadOrStore(sessionID, newSessionMutex())
	return val.(*sessionMutex)
}

// WithSessionOwnership runs fn while holding the session's launch/stop lock.
// Launch, resume, and stop for the session take the same lock, so ownership
// decided inside fn cannot be invalidated by a concurrent relaunch before fn
// acts on the execution.
func (e *Executor) WithSessionOwnership(sessionID string, fn func()) {
	if fn == nil {
		return
	}
	if sessionID == "" {
		fn()
		return
	}
	lock := e.getSessionLock(sessionID)
	lock.Lock()
	defer lock.Unlock()
	fn()
}

func (e *Executor) applyPreferredShellEnv(ctx context.Context, executorType string, env map[string]string) map[string]string {
	result, _ := e.applyPreferredShellEnvWithStatus(ctx, executorType, env)
	return result
}

func (e *Executor) applyPreferredShellEnvWithStatus(ctx context.Context, executorType string, env map[string]string) (map[string]string, bool) {
	if e.capabilities == nil || !e.capabilities.ShouldApplyPreferredShell(executorType) {
		return env, false
	}
	if e.shellPrefs == nil {
		return env, false
	}
	preferred, err := e.shellPrefs.PreferredShell(ctx)
	if err != nil {
		return env, false
	}
	preferred = strings.TrimSpace(preferred)
	if preferred == "" {
		return env, false
	}
	if env == nil {
		env = make(map[string]string)
	}
	env["AGENTCTL_SHELL_COMMAND"] = preferred
	env["SHELL"] = preferred
	return env, true
}

// Execute starts agent execution for a task
func (e *Executor) Execute(ctx context.Context, task *v1.Task) (*TaskExecution, error) {
	return e.ExecuteWithFullProfile(ctx, task, "", "", "", task.Description, "")
}

// ExecuteWithProfile starts agent execution for a task using an explicit agent profile.
// The executorID parameter specifies which executor to use (determines runtime: local, worktree, local_docker, etc.).
// If executorID is empty, falls back to workspace's default executor.
// The prompt parameter is the initial prompt to send to the agent.
// The workflowStepID parameter associates the session with a workflow step for transitions.
func (e *Executor) ExecuteWithProfile(ctx context.Context, task *v1.Task, agentProfileID string, executorID string, prompt string, workflowStepID string) (*TaskExecution, error) {
	return e.ExecuteWithFullProfile(ctx, task, agentProfileID, executorID, "", prompt, workflowStepID)
}

// ExecuteWithFullProfile starts agent execution for a task using an explicit agent profile and executor profile.
func (e *Executor) ExecuteWithFullProfile(ctx context.Context, task *v1.Task, agentProfileID string, executorID string, executorProfileID string, prompt string, workflowStepID string) (*TaskExecution, error) {
	// Create session entry in database first
	sessionID, err := e.PrepareSession(ctx, task, agentProfileID, executorID, executorProfileID, workflowStepID)
	if err != nil {
		return nil, err
	}
	dbTask, err := e.repo.GetTask(ctx, task.ID)
	if err != nil {
		return nil, fmt.Errorf("load task before title claim: %w", err)
	}
	session, err := e.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("load session before title claim: %w", err)
	}
	if (dbTask == nil || !dbTask.IsFromOffice) && !isConfigModeSession(session) {
		if claimer, ok := e.repo.(interface {
			ClaimTaskTitleSession(context.Context, string, string) (bool, bool, error)
		}); ok {
			if _, _, err := claimer.ClaimTaskTitleSession(ctx, task.ID, sessionID); err != nil {
				return nil, fmt.Errorf("claim first-turn task title: %w", err)
			}
		}
	}

	// Launch the agent for the prepared session.
	execution, err := e.LaunchPreparedSession(ctx, task, sessionID, LaunchOptions{
		AgentProfileID: agentProfileID,
		ExecutorID:     executorID,
		Prompt:         prompt,
		WorkflowStepID: workflowStepID,
		StartAgent:     true,
	})
	if err != nil {
		// LaunchAgent errors are already persisted by LaunchPreparedSession.
		// Calling the session-aware recorder again is a no-op for those errors
		// and covers failures from earlier environment preparation without
		// letting a superseded session fail the task.
		return nil, e.handleEarlyLaunchFailure(ctx, task.ID, sessionID, "", err)
	}
	return execution, nil
}

// PrepareSession creates a session entry in the database without launching the agent.
// This allows the caller to get the session ID immediately and launch the agent later.
// Returns the session ID.
func (e *Executor) PrepareSession(ctx context.Context, task *v1.Task, agentProfileID string, executorID string, executorProfileID string, workflowStepID string) (string, error) {
	return e.prepareSession(ctx, task, agentProfileID, executorID, executorProfileID, workflowStepID, true, "", nil, nil)
}

// PrepareSessionWithSeed creates a session and commits its initial prompt
// state in the same insert transaction. A reused session ignores the seed.
func (e *Executor) PrepareSessionWithSeed(
	ctx context.Context,
	task *v1.Task,
	agentProfileID, executorID, executorProfileID, workflowStepID string,
	seed *models.PreparedSessionSeed,
) (string, error) {
	return e.prepareSession(ctx, task, agentProfileID, executorID, executorProfileID, workflowStepID, true, "", nil, seed)
}

// PrepareSessionWithWorkflowRoute creates a fresh session and records the
// prepared explicit-workflow destination in the same persistence transaction.
func (e *Executor) PrepareSessionWithWorkflowRoute(
	ctx context.Context,
	task *v1.Task,
	agentProfileID, executorID, executorProfileID, workflowStepID string,
	route *models.WorkflowSessionRoute,
) (string, error) {
	return e.prepareSession(ctx, task, agentProfileID, executorID, executorProfileID, workflowStepID, true, "", route, nil)
}

// PrepareSessionWithWorkflowRouteAndSeed is the seed-bearing variant used by
// task creation with an explicit workflow start.
func (e *Executor) PrepareSessionWithWorkflowRouteAndSeed(
	ctx context.Context,
	task *v1.Task,
	agentProfileID, executorID, executorProfileID, workflowStepID string,
	route *models.WorkflowSessionRoute,
	seed *models.PreparedSessionSeed,
) (string, error) {
	return e.prepareSession(ctx, task, agentProfileID, executorID, executorProfileID, workflowStepID, true, "", route, seed)
}

// PrepareSessionForExistingEnvironment creates a workflow replacement session
// that will be bound by its caller to an already selected canonical
// environment. It must not claim a temporary task-local materialization.
func (e *Executor) PrepareSessionForExistingEnvironment(ctx context.Context, task *v1.Task, agentProfileID string, executorID string, executorProfileID string, workflowStepID string, taskEnvironmentID string) (string, error) {
	if taskEnvironmentID == "" {
		return "", fmt.Errorf("%w: workflow replacement requires a canonical workspace", models.ErrWorkspaceReuseUnsafe)
	}
	if err := e.preflightWorkflowWorkspaceReuse(ctx, task, taskEnvironmentID); err != nil {
		return "", err
	}
	return e.prepareSession(ctx, task, agentProfileID, executorID, executorProfileID, workflowStepID, false, taskEnvironmentID, nil, &models.PreparedSessionSeed{WorkflowReplacement: true})
}

// PrepareSessionForExistingEnvironmentWithWorkflowRoute is the route-aware
// replacement-session path. The existing canonical environment is checked
// before the atomic session-plus-route insert.
func (e *Executor) PrepareSessionForExistingEnvironmentWithWorkflowRoute(
	ctx context.Context,
	task *v1.Task,
	agentProfileID, executorID, executorProfileID, workflowStepID, taskEnvironmentID string,
	route *models.WorkflowSessionRoute,
) (string, error) {
	if taskEnvironmentID == "" {
		return "", fmt.Errorf("%w: workflow replacement requires a canonical workspace", models.ErrWorkspaceReuseUnsafe)
	}
	if err := e.preflightWorkflowWorkspaceReuse(ctx, task, taskEnvironmentID); err != nil {
		return "", err
	}
	return e.prepareSession(ctx, task, agentProfileID, executorID, executorProfileID, workflowStepID, false, taskEnvironmentID, route, &models.PreparedSessionSeed{WorkflowReplacement: true})
}

// preflightWorkflowWorkspaceReuse rejects an invalid retained environment
// before a workflow replacement can promote its session and stop the current
// one. Lifecycle still validates the physical executor resource immediately
// before attach; this preflight covers durable readiness and inventory while
// the old session remains usable.
func (e *Executor) preflightWorkflowWorkspaceReuse(ctx context.Context, task *v1.Task, environmentID string) error {
	environment, err := e.repo.GetTaskEnvironment(ctx, environmentID)
	if err != nil || environment == nil {
		return fmt.Errorf("%w: workflow workspace is unavailable", models.ErrWorkspaceReuseUnsafe)
	}
	switch environment.Status {
	case models.TaskEnvironmentStatusCreating:
		return fmt.Errorf("%w: retry after the workspace launch completes", models.ErrWorkspacePreparing)
	case models.TaskEnvironmentStatusReady, models.TaskEnvironmentStatusStopped:
	default:
		return fmt.Errorf("%w: workflow workspace is not attachable", models.ErrWorkspaceReuseUnsafe)
	}
	if task == nil {
		return fmt.Errorf("%w: workflow task is unavailable", models.ErrWorkspaceReuseUnsafe)
	}
	taskRepos, err := e.repo.ListTaskRepositories(ctx, task.ID)
	if err != nil {
		return fmt.Errorf("%w: load workflow repositories", models.ErrWorkspaceReuseUnsafe)
	}
	if len(taskRepos) == 0 {
		return nil
	}
	rows, err := e.repo.ListTaskEnvironmentRepos(ctx, environment.ID)
	if err != nil {
		return fmt.Errorf("%w: load workflow workspace inventory", models.ErrWorkspaceReuseUnsafe)
	}
	for _, taskRepo := range taskRepos {
		if !workflowEnvironmentHasRepository(rows, taskRepo.RepositoryID) {
			return fmt.Errorf("%w: workflow workspace repository inventory is incomplete", models.ErrWorkspaceReuseUnsafe)
		}
	}
	return nil
}

func workflowEnvironmentHasRepository(rows []*models.TaskEnvironmentRepo, repositoryID string) bool {
	for _, row := range rows {
		if row != nil && row.RepositoryID == repositoryID && row.DeletedAt == nil && row.Status != taskEnvironmentRepoStatusFailed && row.Status != taskEnvironmentRepoStatusDeleted {
			return true
		}
	}
	return false
}

// prepareSession retries a task-derived runner selection when the persistence
// transaction observes that a concurrent runner switch committed after the
// caller loaded the task. Explicit runner selections keep their existing
// caller-owned semantics and are not replaced by the task metadata.
func (e *Executor) prepareSession(ctx context.Context, task *v1.Task, agentProfileID string, executorID string, executorProfileID string, workflowStepID string, bindWorkspace bool, taskEnvironmentID string, workflowRoute *models.WorkflowSessionRoute, seed *models.PreparedSessionSeed) (string, error) {
	runnerProfileExplicit := taskRunnerProfileExplicit(ctx, strings.TrimSpace(executorProfileID) != "")
	currentTask := task
	currentExecutorProfileID := executorProfileID
	for attempt := 0; attempt < 2; attempt++ {
		sessionID, err := e.prepareSessionAttempt(
			ctx,
			currentTask,
			agentProfileID,
			executorID,
			currentExecutorProfileID,
			workflowStepID,
			bindWorkspace,
			taskEnvironmentID,
			workflowRoute,
			seed,
		)
		if err == nil || !errors.Is(err, models.ErrTaskRunnerChanged) || runnerProfileExplicit || attempt == 1 {
			return sessionID, err
		}

		refreshed, refreshedExecutorProfileID, refreshErr := e.reloadTaskForRunnerRetry(ctx, task.ID)
		if refreshErr != nil {
			return "", fmt.Errorf("reload task after runner change: %w", refreshErr)
		}
		if refreshed == nil {
			return "", fmt.Errorf("reload task after runner change: task %s not found", task.ID)
		}
		currentTask = refreshed
		currentExecutorProfileID = refreshedExecutorProfileID
	}
	return "", models.ErrTaskRunnerChanged
}

// workspaceOnlySetupTask reports whether the task is a server-owned setup or
// check task whose workspace can be prepared without an agent profile.
func (e *Executor) workspaceOnlySetupTask(ctx context.Context, taskID string) (bool, error) {
	stored, err := e.repo.GetTask(ctx, taskID)
	if err != nil {
		if errors.Is(err, repoerrors.ErrTaskNotFound) {
			return false, nil
		}
		return false, err
	}
	return stored != nil && models.IsEnvironmentSetupOrigin(stored.Origin), nil
}

//nolint:cyclop,funlen,gocognit // Session construction keeps its existing validation sequence in one transaction boundary.
func (e *Executor) prepareSessionAttempt(ctx context.Context, task *v1.Task, agentProfileID string, executorID string, executorProfileID string, workflowStepID string, bindWorkspace bool, taskEnvironmentID string, workflowRoute *models.WorkflowSessionRoute, seed *models.PreparedSessionSeed) (string, error) {
	if err := e.admitWorktreeRecovery(ctx, task.ID); err != nil {
		return "", err
	}
	if agentProfileID == "" {
		workspaceOnly, originErr := e.workspaceOnlySetupTask(ctx, task.ID)
		if originErr != nil {
			return "", originErr
		}
		if !workspaceOnly {
			e.logger.Error("task has no agent_profile_id configured", zap.String("task_id", task.ID))
			return "", ErrNoAgentProfileID
		}
	}
	if err := seed.Validate(); err != nil {
		return "", fmt.Errorf("validate prepared session seed: %w", err)
	}

	metadata := cloneMetadata(task.Metadata)
	delete(metadata, models.SessionMetaKeyWorkflowReplacement)
	delete(metadata, models.SessionMetaKeyAdHoc)
	metadata = seed.ApplyToMetadata(metadata)
	if workflowStepID != "" {
		if metadata == nil {
			metadata = make(map[string]interface{})
		}
		metadata[models.SessionMetaKeyStartingConfigCaptureStepID] = workflowStepID
	}
	runnerResolvedFromTask, taskRunnerProfileID := taskRunnerResolution(
		task, executorProfileID, taskRunnerProfileExplicit(ctx, strings.TrimSpace(executorProfileID) != ""),
	)
	initialRuntimeConfig, hasInitialRuntimeConfig := models.LoadInitialSessionRuntimeConfig(task.Metadata)
	delete(metadata, models.MetaKeyInitialSessionRuntimeConfig)
	delete(metadata, models.MetaKeyInitialSessionRuntimeConfigProfileID)
	initialRuntimeConfigProfileID := models.LoadInitialSessionRuntimeConfigProfileID(task.Metadata)
	_, hasAtomicInitialRuntimeSeed := e.repo.(initialRuntimeSeedTaskSessionCreator)
	var repositoryID string
	var baseBranch string

	// Get the primary repository for this task
	primaryTaskRepo, err := e.repo.GetPrimaryTaskRepository(ctx, task.ID)
	if err != nil {
		e.logger.Error("failed to get primary task repository",
			zap.String("task_id", task.ID),
			zap.Error(err))
		return "", err
	}

	if primaryTaskRepo != nil {
		repositoryID = primaryTaskRepo.RepositoryID
		baseBranch = primaryTaskRepo.BaseBranch
	}

	// Resolve agent profile to get model and other settings for snapshot
	agentProfileSnapshot, isPassthrough := e.resolveAgentProfileSnapshot(ctx, agentProfileID)

	// Determine whether this is the task's first session and whether it should
	// become primary. The immutable origin marker follows creation order, not
	// primary-session ownership, because a later user-selected primary must not
	// change which conversation workflow rules treat as the original.
	existingSessions, err := e.repo.ListTaskSessions(ctx, task.ID)
	if err != nil {
		e.logger.Error("failed to list task sessions before creating initial session",
			zap.String("task_id", task.ID), zap.Error(err))
		return "", fmt.Errorf("list task sessions: %w", err)
	}
	isTaskInitialSession := (seed == nil || !seed.AdHoc) && !models.HasWorkflowSession(existingSessions)
	hasPrimary := false
	for _, s := range existingSessions {
		if s.IsPrimary {
			hasPrimary = true
			break
		}
	}
	isPrimarySession := !hasPrimary
	appliedInitialRuntimeConfig := false
	if isTaskInitialSession {
		if metadata == nil {
			metadata = make(map[string]interface{})
		}
		metadata[models.SessionMetaKeyOrigin] = models.SessionOriginTaskInitial
		if hasInitialRuntimeConfig && initialRuntimeConfigProfileID == agentProfileID && !hasAtomicInitialRuntimeSeed {
			metadata[models.SessionMetaKeyRuntimeConfigOverrides] = initialRuntimeConfig
			metadata[models.SessionMetaKeyStartingConfigSeed] = initialRuntimeConfig
			appliedInitialRuntimeConfig = true
		}
	}

	// Create agent session in database. WorkspacePath is propagated from task
	// metadata for repo-less tasks where the user picked a starting folder.
	workspacePath, _ := task.Metadata[models.MetaKeyWorkspacePath].(string)
	sessionID := uuid.New().String()
	if identity, reserved := models.ReservedLaunchIdentityFromContext(ctx); reserved {
		if identity.TaskID != task.ID {
			return "", errors.New("reserved launch belongs to another task")
		}
		sessionID = identity.SessionID
	}
	now := time.Now().UTC()
	session := &models.TaskSession{
		ID:                            sessionID,
		TaskID:                        task.ID,
		AgentProfileID:                agentProfileID,
		RepositoryID:                  repositoryID,
		BaseBranch:                    baseBranch,
		WorkspacePath:                 workspacePath,
		State:                         models.TaskSessionStateCreated,
		StartedAt:                     now,
		UpdatedAt:                     now,
		AgentProfileSnapshot:          agentProfileSnapshot,
		IsPrimary:                     isPrimarySession,
		IsPassthrough:                 isPassthrough,
		Metadata:                      metadata,
		TaskRunnerResolvedFromTask:    runnerResolvedFromTask,
		TaskRunnerProfileAtResolution: taskRunnerProfileID,
	}
	if taskEnvironmentID != "" {
		session.TaskEnvironmentID = taskEnvironmentID
	}
	// workflow_step_id is a task-level field; no longer stored on sessions.

	// Store executor profile ID on session
	if executorProfileID != "" {
		session.ExecutorProfileID = executorProfileID
		if metadata == nil {
			metadata = make(map[string]interface{})
		}
		metadata["executor_profile_id"] = executorProfileID
	}

	// Resolve executor configuration
	execConfig := e.resolveExecutorConfig(ctx, executorID, task.WorkspaceID, metadata)
	ctx, err = e.prepareExecutorAdmission(ctx, task, session, execConfig)
	if err != nil {
		return "", err
	}
	// Required-runtime admission runs after the actor authorization above and
	// before any credential resolution, session persistence, script, or
	// workspace work.
	if err := e.admitConcreteExecutorRuntime(execConfig); err != nil {
		return "", err
	}

	if execConfig.ExecutorID != "" {
		session.ExecutorID = execConfig.ExecutorID
	}
	// Validate every managed-credential repository binding before persisting
	// the session row. Doing this after the row exists would leave a
	// zero-message session behind once launch fails at credential issuance.
	if err := e.preflightManagedGitCredentials(ctx, task.WorkspaceID, task.ID, execConfig); err != nil {
		e.logger.Error("managed Git credential preflight failed",
			zap.String("task_id", task.ID),
			zap.Error(err))
		return "", err
	}

	var recoveryAdmission *worktree.RecoveryAdmission
	if e.selectedWorktreeRecoveryAdmission != nil {
		selectedEnv, envErr := e.resolveEnvironmentForAdmission(ctx, task.ID, taskEnvironmentID)
		if envErr != nil {
			return "", envErr
		}
		if bindWorkspace && selectedEnv != nil && selectedEnv.ID != "" && session.TaskEnvironmentID == "" {
			session.TaskEnvironmentID = selectedEnv.ID
		}
		// A failed owner is replaced by the binding transaction without touching
		// its retained checkout. Recovery inspection must not claim that old
		// owner before the transaction can establish consumer-free retirement.
		replaceFailed := bindWorkspace && selectedEnv != nil && selectedEnv.TaskID == task.ID &&
			selectedEnv.Status == models.TaskEnvironmentStatusFailed && !taskUsesInheritedWorkspace(task)
		if !replaceFailed {
			recoveryAdmission, envErr = e.admitSelectedWorktreeRecovery(ctx, task.ID, session, selectedEnv, execConfig.ExecutorType, false, 0, false)
		}
		if envErr != nil {
			return "", envErr
		}
	}

	createCtx := ctx
	if recoveryAdmission != nil {
		createCtx = worktree.WithRecoveryAdmission(ctx, recoveryAdmission)
	}
	createErr := e.createPreparedSession(createCtx, session, task.Metadata, bindWorkspace, execConfig, workflowRoute)
	if errors.Is(createErr, models.ErrWorkspacePreparing) {
		createErr = e.retryPreparedSessionAfterWorkspaceReady(createCtx, session.ID, createErr, func() error {
			primary, err := e.refreshRetriedSessionOrder(createCtx, session, isPrimarySession, appliedInitialRuntimeConfig)
			if err != nil {
				return err
			}
			isPrimarySession = primary
			return e.createPreparedSession(createCtx, session, task.Metadata, bindWorkspace, execConfig, workflowRoute)
		})
	}
	if releaseErr := releaseSelectedWorktreeRecovery(ctx, &recoveryAdmission); releaseErr != nil {
		if createErr == nil {
			createErr = fmt.Errorf("release worktree recovery admission: %w", releaseErr)
		} else {
			createErr = errors.Join(createErr, fmt.Errorf("release worktree recovery admission: %w", releaseErr))
		}
	}
	if createErr != nil {
		e.logger.Error("failed to persist agent session",
			zap.String("task_id", task.ID),
			zap.Error(createErr))
		return "", createErr
	}

	// Session creation elected primary under the owning task lock and
	// recorded the committed ownership on session. Legacy stores without that
	// atomic contract retain the explicit promotion fallback.
	if session.IsPrimary {
		if !repositoryElectsPrimaryOnCreate(e.repo) {
			if err := e.repo.SetSessionPrimary(ctx, sessionID); err != nil {
				e.logger.Warn("failed to update primary session flag",
					zap.String("task_id", task.ID),
					zap.String("session_id", sessionID),
					zap.Error(err))
			}
		}
		if e.onPrimarySessionSet != nil {
			e.onPrimarySessionSet(ctx, task.ID, sessionID)
		}
	}

	e.logger.Info("session entry created",
		zap.String("task_id", task.ID),
		zap.String("session_id", sessionID))

	return sessionID, nil
}
func (e *Executor) createPreparedSession(
	ctx context.Context,
	session *models.TaskSession,
	metadata map[string]interface{},
	bindWorkspace bool,
	execConfig executorConfig,
	workflowRoute *models.WorkflowSessionRoute,
) error {
	candidate := &models.TaskEnvironment{
		TaskID:            session.TaskID,
		ExecutorType:      execConfig.ExecutorType,
		ExecutorID:        execConfig.ExecutorID,
		ExecutorProfileID: session.ExecutorProfileID,
		Status:            models.TaskEnvironmentStatusCreating,
	}
	if groupID := sharedWorkspaceGroupID(metadata); bindWorkspace && groupID != "" {
		if workflowRoute != nil {
			if creator, ok := e.repo.(sharedGroupWorkspaceBindingWorkflowRouteTaskSessionCreator); ok {
				workflowRoute.DestinationID = session.ID
				return creator.CreateTaskSessionWithSharedGroupWorkspaceBindingAndWorkflowRoute(ctx, session, candidate, groupID, workflowRoute)
			}
		}
		binder, ok := e.repo.(sharedGroupWorkspaceBindingTaskSessionCreator)
		if !ok {
			return fmt.Errorf("%w: shared workspace binding is unavailable", models.ErrWorkspaceReuseUnsafe)
		}
		return binder.CreateTaskSessionWithSharedGroupWorkspaceBinding(ctx, session, candidate, groupID)
	}
	if binder, ok := e.repo.(workspaceBindingTaskSessionCreator); ok && bindWorkspace && !taskUsesDeferredEnvironmentInheritance(metadata) {
		if workflowRoute != nil {
			if creator, routeOK := e.repo.(workspaceBindingWorkflowRouteTaskSessionCreator); routeOK {
				workflowRoute.DestinationID = session.ID
				return creator.CreateTaskSessionWithWorkspaceBindingAndWorkflowRoute(ctx, session, candidate, workflowRoute)
			}
		}
		return binder.CreateTaskSessionWithWorkspaceBinding(ctx, session, candidate)
	}
	if atomicCreator, ok := e.repo.(initialRuntimeSeedTaskSessionCreator); ok {
		if workflowRoute != nil {
			if creator, routeOK := e.repo.(initialRuntimeSeedWorkflowRouteTaskSessionCreator); routeOK {
				workflowRoute.DestinationID = session.ID
				return creator.CreateTaskSessionWithInitialRuntimeSeedAndWorkflowRoute(ctx, session, workflowRoute)
			}
		}
		return atomicCreator.CreateTaskSessionWithInitialRuntimeSeed(ctx, session)
	}
	if workflowRoute != nil {
		if creator, ok := e.repo.(workflowSessionRouteTaskSessionCreator); ok {
			workflowRoute.DestinationID = session.ID
			return creator.CreateTaskSessionWithWorkflowSessionRoute(ctx, session, workflowRoute)
		}
	}
	return e.repo.CreateTaskSession(ctx, session)
}

// taskUsesDeferredEnvironmentInheritance keeps the handoff resolver
// authoritative for inherited tasks. Shared groups use the transactional
// shared-group binder above, which elects the first materializer before any
// member can enter lifecycle preparation.
func taskUsesDeferredEnvironmentInheritance(metadata map[string]interface{}) bool {
	workspace, ok := metadata["workspace"].(map[string]interface{})
	if !ok {
		return false
	}
	mode, _ := workspace["mode"].(string)
	return mode == "inherit_parent"
}

func taskUsesInheritedWorkspace(task *v1.Task) bool {
	if task == nil {
		return false
	}
	workspace, ok := task.Metadata["workspace"].(map[string]interface{})
	if !ok {
		return false
	}
	mode, _ := workspace["mode"].(string)
	return mode == "inherit_parent" || mode == "shared_group"
}

// rejectInheritedEnvironmentExecutorMismatch guards cross-task environment
// reuse. Kubernetes environments are task-owned, so a different task can never
// attach to one; that refusal keeps its own error category.
//
// A non-Kubernetes executor mismatch on an inherited workspace is a supported
// transition when the caller can detach and re-materialize (launch, handoff
// admission, propagation): the launch elects a fresh environment on the
// selected executor and leaves the inherited one untouched. A caller that
// cannot detach (resume of an already-bound session) passes
// allowExecutorTransition=false and keeps the strict refusal.
func rejectInheritedEnvironmentExecutorMismatch(
	task *v1.Task,
	env *models.TaskEnvironment,
	requestedExecutorType string,
	allowExecutorTransition bool,
) error {
	if task == nil || env == nil {
		return nil
	}
	if env.TaskID == "" && requestedExecutorType == string(models.ExecutorTypeKubernetes) {
		return fmt.Errorf("%w: Kubernetes environment owner could not be verified", models.ErrWorkspaceReuseUnsafe)
	}
	if taskUsesInheritedWorkspace(task) && env.TaskID == "" {
		return fmt.Errorf("%w: inherited environment owner could not be verified", models.ErrWorkspaceReuseUnsafe)
	}
	if taskUsesInheritedWorkspace(task) && env.TaskID == task.ID {
		environmentType, known := env.EffectiveExecutorType()
		if !known {
			return fmt.Errorf("%w: canonical task environment executor could not be verified", models.ErrWorkspaceReuseUnsafe)
		}
		if !allowExecutorTransition && string(environmentType) != requestedExecutorType {
			return fmt.Errorf("%w: canonical task environment uses executor %q; selected executor is %q",
				models.ErrWorkspaceExecutorMismatch, environmentType, requestedExecutorType)
		}
	}
	if env.TaskID == "" || env.TaskID == task.ID {
		return nil
	}
	kubernetes := requestedExecutorType == string(models.ExecutorTypeKubernetes)
	environmentType, known := env.EffectiveExecutorType()
	if taskUsesInheritedWorkspace(task) && !known {
		return fmt.Errorf("%w: inherited environment executor could not be verified", models.ErrWorkspaceReuseUnsafe)
	}
	if taskUsesInheritedWorkspace(task) && kubernetes && env.ExecutorType == "" {
		return fmt.Errorf("%w: Kubernetes environments are task-owned; create a task with workspace_mode=\"new_workspace\"", models.ErrWorkspaceReuseUnsupported)
	}
	if taskUsesInheritedWorkspace(task) && string(environmentType) != requestedExecutorType &&
		(!allowExecutorTransition || kubernetes) {
		return fmt.Errorf("%w: inherited task environment belongs to executor %q, launch selected %q",
			models.ErrWorkspaceReuseUnsafe, environmentType, requestedExecutorType)
	}
	// Foreign Kubernetes ownership is invalid even for legacy tasks without an inherited-workspace policy.
	if kubernetes && (!known || string(environmentType) == requestedExecutorType) {
		return fmt.Errorf("%w: Kubernetes environments are task-owned; create a task with workspace_mode=\"new_workspace\"", models.ErrWorkspaceReuseUnsupported)
	}
	return nil
}

func (e *Executor) resolveLaunchTaskEnvironment(
	ctx context.Context,
	task *v1.Task,
	session *models.TaskSession,
) (*models.TaskEnvironment, error) {
	existingEnv, err := e.repo.GetTaskEnvironmentByTaskID(ctx, task.ID)
	if err != nil {
		return nil, fmt.Errorf("lookup existing task environment: %w", err)
	}
	if existingEnv != nil || session == nil || session.TaskEnvironmentID == "" {
		return existingEnv, nil
	}

	// Child tasks created by office task-handoffs may have had
	// session.TaskEnvironmentID rewritten to point at the parent's or shared
	// group's environment. The by-task-id lookup misses that row because it
	// indexes by the child task id, so validate the inherited row's owner before
	// allowing any launch path to reuse it.
	inherited, envErr := e.repo.GetTaskEnvironment(ctx, session.TaskEnvironmentID)
	if envErr != nil || inherited == nil {
		return nil, fmt.Errorf("%w: %s", models.ErrWorkspaceReuseUnsafe, e.describeInheritedEnvironmentUnavailable(ctx, task))
	}
	if err := e.validateInheritedEnvironmentOwner(ctx, task, inherited); err != nil {
		return nil, err
	}
	return inherited, nil
}

func (e *Executor) validateInheritedEnvironmentOwner(
	ctx context.Context,
	task *v1.Task,
	env *models.TaskEnvironment,
) error {
	if env.IsRetired() {
		return fmt.Errorf("%w: task environment is retained as inactive history", models.ErrWorkspaceReuseUnsafe)
	}
	if env == nil || env.TaskID == "" || (task != nil && env.TaskID == task.ID) {
		return nil
	}
	owner, err := e.repo.GetTask(ctx, env.TaskID)
	if err != nil || owner == nil {
		return fmt.Errorf("%w: inherited task environment owner %s could not be verified", models.ErrWorkspaceReuseUnsafe, env.TaskID)
	}
	if owner.ArchivedAt != nil {
		return fmt.Errorf("%w: %s", models.ErrWorkspaceReuseUnsafe,
			models.DescribeInheritedEnvironmentUnavailable(env.TaskID, owner))
	}
	return nil
}

func sharedWorkspaceGroupID(metadata map[string]interface{}) string {
	workspace, ok := metadata["workspace"].(map[string]interface{})
	if !ok {
		return ""
	}
	mode, _ := workspace["mode"].(string)
	if mode != "shared_group" {
		return ""
	}
	groupID, _ := workspace["group_id"].(string)
	return groupID
}

// admitWorktreeRecovery preserves the legacy task-scoped callback for adapters
// that have not adopted selected-environment admission. Production wiring
// uses admitSelectedWorktreeRecovery after executor selection.
func (e *Executor) admitWorktreeRecovery(ctx context.Context, taskID string) error {
	if e.selectedWorktreeRecoveryAdmission != nil || e.worktreeRecoveryAdmission == nil {
		return nil
	}
	return e.worktreeRecoveryAdmission(ctx, taskID)
}

// resolveAgentProfileSnapshot resolves an agent profile ID to a snapshot map and passthrough flag.
func (e *Executor) resolveAgentProfileSnapshot(ctx context.Context, agentProfileID string) (map[string]interface{}, bool) {
	profileInfo, err := e.agentManager.ResolveAgentProfile(ctx, agentProfileID)
	if err != nil || profileInfo == nil {
		return map[string]interface{}{
			"id":    agentProfileID,
			"model": "",
		}, false
	}
	return map[string]interface{}{
		"id":                           profileInfo.ProfileID,
		"execution_grade":              profileInfo.ExecutionGrade,
		"name":                         profileInfo.ProfileName,
		"agent_id":                     profileInfo.AgentID,
		"agent_name":                   profileInfo.AgentName,
		"model":                        profileInfo.Model,
		"mode":                         profileInfo.Mode,
		"config_options":               maps.Clone(profileInfo.ConfigOptions),
		"fallback_model":               profileInfo.FallbackModel,
		"auto_fallback":                profileInfo.AutoFallback,
		"require_exact_model":          profileInfo.RequireExactModel,
		"auto_approve":                 profileInfo.AutoApprove,
		"dangerously_skip_permissions": profileInfo.DangerouslySkipPermissions,
		"cli_passthrough":              profileInfo.CLIPassthrough,
	}, profileInfo.CLIPassthrough
}

// LaunchPreparedSession launches the workspace (and optionally the agent) for a pre-created session.
// The session must have been created using PrepareSession.
// When opts.StartAgent is false, only the workspace infrastructure (agentctl) is launched; the agent
// subprocess is not started and the session state remains CREATED.
// When opts.StartAgent is true and the workspace was already launched (AgentExecutionID set), only the
// agent subprocess is started.
// An error releases the session's own creating task environment, except when
// another launch of the session is already running or a superseding resume
// cancelled this one. The release happens while the session lock is still
// held: two launches can race for the same session, and a loser that
// releases after the winner elected a fresh claim would fail that claim.
func (e *Executor) LaunchPreparedSession(ctx context.Context, task *v1.Task, sessionID string, opts LaunchOptions) (*TaskExecution, error) {
	return e.launchPreparedSession(ctx, task, sessionID, opts)
}

func (e *Executor) beginRepositoryPreparation(ctx context.Context, taskID, sessionID string) (context.Context, func(error)) {
	if manager, ok := e.agentManager.(interface {
		BeginRepositoryPreparation(context.Context, string, string) (context.Context, func(error))
	}); ok {
		return manager.BeginRepositoryPreparation(ctx, taskID, sessionID)
	}
	return ctx, func(error) {}
}

//nolint:cyclop,funlen,gocognit,maintidx // Session launch keeps its validation sequence in one function.
func (e *Executor) launchPreparedSession(ctx context.Context, task *v1.Task, sessionID string, opts LaunchOptions) (*TaskExecution, error) {
	agentProfileID := opts.AgentProfileID
	executorID := opts.ExecutorID
	prompt := opts.Prompt
	startAgent := opts.StartAgent
	if startAgent {
		// AC-4c: StartAgent false prepares a workspace and starts no process,
		// so it is out of AC-4b's scope and must not be instrumented.
		e.auditCeilingBypass(ctx, "LaunchPreparedSession", sessionID, false)
	}
	// Serialise concurrent launches for the same session. Two callers reach
	// this path on every task: PrepareTaskSession spawns a background launch
	// (workspace only) the moment a session is created, and StartCreatedSession
	// is called when the agent is actually started (auto-start, user click).
	// Without this lock both run env-prep + executionStore.Add in parallel and
	// the second one fails at register with "already has an agent running
	// (race resolved during register)" — visible in the UI as
	// "Environment setup failed". Multi-repo amplifies this because the
	// per-repo prep runs sequentially, widening the race window.
	sessionLock := e.getSessionLock(sessionID)
	sessionLock.Lock()
	defer sessionLock.Unlock()

	sessionOwned := false
	execution, err := func() (_ *TaskExecution, launchErr error) {
		// Re-fetch the session under the lock so the fast-path check below sees
		// any AgentExecutionID the previous holder just persisted. Without the
		// re-fetch we'd hold a stale snapshot and run a second full launch.
		session, err := e.repo.GetTaskSession(ctx, sessionID)
		if err != nil {
			e.logger.Error("failed to get session for launch",
				zap.String("session_id", sessionID),
				zap.Error(err))
			return nil, err
		}

		if session.TaskID != task.ID {
			return nil, fmt.Errorf("session does not belong to task")
		}
		expectedStartState := session.State
		if startAgent && opts.RequiredSessionState != nil {
			expectedStartState = *opts.RequiredSessionState
			if session.State != expectedStartState {
				return nil, fmt.Errorf(
					"%w: session %s changed from required %s to %s before executor admission",
					ErrSessionStateChangedBeforeStart, session.ID, expectedStartState, session.State,
				)
			}
		}
		if e.executorAdmission != nil {
			ctx, err = e.executorAdmission(ctx, session.ID, executorID, session.ExecutorProfileID)
			if err != nil {
				return nil, err
			}
		}
		sessionOwned = true
		if startAgent && opts.RequireExecutorActor {
			identity, ok := authn.IdentityFromContext(ctx)
			if !ok || (!identity.Synthetic && strings.TrimSpace(identity.UserID) == "") {
				return nil, ErrExecutorActorUnavailable
			}
		}
		if strings.TrimSpace(agentProfileID) == "" {
			agentProfileID = strings.TrimSpace(session.ExecutionProfileID)
			if agentProfileID == "" {
				agentProfileID = strings.TrimSpace(session.AgentProfileID)
			}
		}
		if err := e.admitWorktreeRecovery(ctx, task.ID); err != nil {
			return nil, err
		}
		if strings.TrimSpace(executorID) == "" {
			// PrepareSession already persisted the selected executor. Launch calls
			// that omit the option must retain that selection so the authoritative
			// connection config reaches lifecycle instead of falling back to the
			// workspace default (or an empty config).
			executorID = strings.TrimSpace(session.ExecutorID)
		}
		// Request-scoped retained-runtime admission must precede profile
		// replacement cleanup, environment recovery, credential resolution, the
		// existing-workspace success path, and agent/MCP/env updates.
		if err := e.admitPreparedLaunchRuntime(ctx, task, session, executorID); err != nil {
			return nil, err
		}
		running, runningErr := e.repo.GetExecutorRunningBySessionID(ctx, sessionID)
		if runningErr != nil && !errors.Is(runningErr, models.ErrExecutorRunningNotFound) {
			return nil, fmt.Errorf("load runtime inventory for session %q: %w", sessionID, runningErr)
		}
		if startAgent && (session.State == models.TaskSessionStateStarting || session.State == models.TaskSessionStateRunning) &&
			((running != nil && executorRunningStatusMayOwnAgent(running.Status)) || e.agentManager.IsAgentRunningForSession(ctx, sessionID)) {
			return nil, ErrExecutionAlreadyRunning
		}
		if startAgent && opts.RefuseIfAgentRunning && e.executorHasActiveAgent(ctx, session, running) {
			return nil, ErrExecutionAlreadyRunning
		}
		claimedTransition, err := e.claimInheritedEnvironmentTransition(ctx, task, session, executorID, running)
		if err != nil {
			return nil, err
		}
		if claimedTransition {
			ctx = withInheritedTransitionClaimed(ctx)
		}
		if opts.McpMode == "" {
			opts.McpMode, err = e.resolveTaskSessionMCPMode(ctx, task.ID, session, opts.StartAgent)
			if err != nil {
				return nil, err
			}
		}
		if opts.McpProfile == nil {
			profileContext, profileErr := e.launchMCPProfile(ctx, task.ID, session, opts.StartAgent)
			if profileErr != nil {
				return nil, profileErr
			}
			opts.McpProfile = &profileContext
		}
		reconciledProfile := reconcilePostMessageCapability(*opts.McpProfile, session)
		opts.McpProfile = &reconciledProfile

		if running != nil && running.ExecutionProfileID != "" &&
			running.ExecutionProfileID != agentProfileID {
			if running.AgentExecutionID != "" {
				// Do not stop the old runtime unless the replacement owns the
				// exact teardown and can preserve the incoming turn.
				if !e.registerReplacementStopOwner(ctx, sessionID, running.AgentExecutionID) {
					return nil, fmt.Errorf("%w: replacement stop ownership is unavailable", ErrExecutionAlreadyRunning)
				}
				if err := e.agentManager.StopAgentWithReason(
					ctx, running.AgentExecutionID, "execution profile changed", true,
				); err != nil && !errors.Is(err, lifecycle.ErrExecutionNotFound) {
					return nil, fmt.Errorf("stop previous execution profile: %w", err)
				}
			}
			// Stopping the agent can already have removed the row; the profile
			// binding is cleared either way.
			if err := e.repo.DeleteExecutorRunningBySessionID(ctx, sessionID); err != nil &&
				!errors.Is(err, models.ErrExecutorRunningNotFound) {
				return nil, fmt.Errorf("clear previous execution profile: %w", err)
			}
			running = nil
		}

		// Inject session handover context if there are previous sessions for this task.
		prompt = e.injectHandoverIfNeeded(ctx, task.ID, sessionID, prompt)

		var finishPreparation func(error)
		ctx, finishPreparation = e.beginRepositoryPreparation(ctx, task.ID, sessionID)
		defer func() { finishPreparation(launchErr) }()
		allRepos, err := e.resolveAllRepoInfoForSession(ctx, task.ID, sessionID)
		if err != nil {
			return nil, err
		}

		// Resolve and validate the environment before the existing-runtime fast
		// path. A persisted executor row can outlive the parent task that owns an
		// inherited environment, so returning through that path without this check
		// would restart an agent in a workspace that is no longer valid.
		existingEnv, err := e.resolveLaunchTaskEnvironment(ctx, task, session)
		if err != nil {
			return nil, err
		}
		persistedEnvironmentID := session.TaskEnvironmentID
		assignLaunchTaskEnvironmentID(session, existingEnv)

		// A sibling can be prepared while the elected materializer is still
		// creating the environment (for example, an inherit_parent autopilot child
		// starts immediately after its parent). Wait for that durable owner to
		// publish READY before either the prepared-workspace fast path or a full
		// launch can attach.
		if existingEnv != nil && existingEnv.Status == models.TaskEnvironmentStatusCreating && existingEnv.MaterializationSessionID != session.ID {
			readyEnv, waitErr := e.waitForTaskEnvironmentReady(ctx, existingEnv.ID)
			if waitErr != nil {
				return nil, waitErr
			}
			existingEnv = readyEnv
		}
		if existingEnv != nil && existingEnv.Status == models.TaskEnvironmentStatusFailed {
			existingEnv, err = e.reelectFailedTaskEnvironmentForLaunch(ctx, task, session, existingEnv)
			if err != nil {
				return nil, err
			}
		}

		// Primary = first by Position. For repo-less tasks (e.g. quick chat), allRepos
		// is empty and primary is a zero-value placeholder; downstream code already
		// handles the missing-repo path.
		var primaryRepo *repoInfo
		if len(allRepos) > 0 {
			primaryRepo = allRepos[0]
		} else {
			primaryRepo = &repoInfo{}
		}

		workspaceReuseRequired := existingEnv != nil && existingEnv.MaterializationSessionID != session.ID
		req, execCfg, err := e.buildLaunchAgentRequest(ctx, task, session, agentProfileID, executorID, prompt, primaryRepo, allRepos, workspaceReuseRequired, existingEnv)
		if err != nil {
			return nil, err
		}
		if startAgent && opts.CausingRunID != "" && opts.TurnID == "" {
			return nil, errors.New("office wake requires a bound turn")
		}
		req.CausingRunID = opts.CausingRunID
		req.TaskScope, err = e.resolveTaskLaunchScope(ctx, task.ID)
		if err != nil {
			return nil, err
		}
		// An inherited policy keeps the child bound to its canonical environment and
		// group membership. A non-Kubernetes executor mismatch is a supported
		// transition: the detach below elects a fresh environment on the selected
		// executor. Kubernetes keeps its unsupported-reuse refusal.
		if err := rejectInheritedEnvironmentExecutorMismatch(task, existingEnv, req.ExecutorType, true); err != nil {
			return nil, err
		}
		if err := e.retireInheritedRuntimeForTransition(ctx, task, session, existingEnv, req.ExecutorType, running); err != nil {
			return nil, err
		}
		// A non-policy session can still carry a foreign environment reference from
		// an older launch. Detach it after prepareExecutorTransition cleared the
		// stale workspace path and reuse flag; persistTaskEnvironment then creates a
		// fresh environment owned by the child and leaves the foreign row untouched.
		if existingEnv != nil && existingEnv.TaskID != task.ID && existingEnv.ExecutorType != "" && existingEnv.ExecutorType != req.ExecutorType {
			inheritedExecutorType := existingEnv.ExecutorType
			existingEnv = nil
			session.TaskEnvironmentID = ""
			session.WorkspacePath = ""
			assignLaunchTaskEnvironmentID(session, nil)
			req.TaskEnvironmentID = session.TaskEnvironmentID
			e.logger.Info("detaching inherited task environment for executor mismatch",
				zap.String("task_id", task.ID),
				zap.String("session_id", session.ID),
				zap.String("inherited_executor_type", inheritedExecutorType),
				zap.String("elected_executor_type", req.ExecutorType))
		}
		if execCfg.ExecutorID != "" {
			session.ExecutorID = execCfg.ExecutorID
		}
		req.scratchCLIExecutorID = session.ExecutorID
		req.OfficeAgentProfileID = opts.OfficeAgentProfileID
		req.TurnID = opts.TurnID
		req.InitialDeliverySubmissionID = opts.DeliverySubmissionID
		req.BeforeAgentStart = opts.BeforeAgentStart
		if req.OfficeAgentProfileID == "" && session.AgentProfileID != "" {
			req.OfficeAgentProfileID = session.AgentProfileID
		}
		req.StartAgent = startAgent
		mergeEnv(req, opts.Env)
		req.AdditionalSkillSlugs = append([]string(nil), opts.AdditionalSkillSlugs...)
		profileEnvVars, profileResolved := e.resolveHostGitHubBridgeProfileEnv(ctx, agentProfileID, execCfg.ProfileEnvVars)
		if err := e.configureGitCredentialBrokerForRepositoriesWithProfileEnvAndBridge(
			ctx, req, allRepos, profileEnvVars, profileResolved,
		); err != nil {
			return nil, err
		}
		if err := e.applyGitCredentialSnapshot(ctx, req, session); err != nil {
			return nil, err
		}

		// Apply McpMode from options (takes precedence over session metadata check in buildLaunchAgentRequest)
		if opts.McpMode != "" {
			req.McpMode = opts.McpMode
		}
		if opts.McpProfile != nil {
			profileContext := mcpprofile.Normalize(*opts.McpProfile)
			profileContext.Providers = deriveMCPProviders(allRepos)
			req.McpProfile = &profileContext
		}
		if err := e.applyAgentProjectDelegationPolicy(ctx, task, session, req); err != nil {
			return nil, err
		}
		if err := e.claimSharedTaskEnvironmentTaskDirName(ctx, existingEnv, req); err != nil {
			return nil, err
		}

		// Carry the prior ACP session id forward so the agent CLI resumes the
		// existing conversation (session/load) instead of opening a fresh one.
		// Reading from executors_running covers both:
		//   - office wakeups where startAgentOnExistingWorkspace returned
		//     ErrStaleExecution (in-memory exec gone after IDLE), and
		//   - kanban / quick-chat re-launches that hit the full path.
		// Unlike ResumeSession we do NOT clear req.TaskDescription — wakeups
		// deliver the new comment / event as the prompt.
		if startAgent && opts.PriorACPSession != "" {
			req.ACPSessionID = opts.PriorACPSession
			e.logger.Info("resuming ACP session via dynamic route state",
				zap.String("task_id", task.ID),
				zap.String("session_id", sessionID),
				zap.String("acp_session_id", opts.PriorACPSession))
		} else if startAgent {
			if token := resumeTokenForExecutionProfile(running, agentProfileID); token != "" {
				req.ACPSessionID = token
				e.logger.Info("resuming ACP session via stored resume token",
					zap.String("task_id", task.ID),
					zap.String("session_id", sessionID),
					zap.String("acp_session_id", token))
			}
		}
		if err := e.admitLaunchWorkspaceInventory(ctx, task, session, req, existingEnv, allRepos); err != nil {
			return nil, err
		}

		// Pass attachments for the initial prompt
		if len(opts.Attachments) > 0 {
			req.Attachments = opts.Attachments
		}

		// Compare the stored binding when a new Office session selects its task's
		// existing workspace before the launch persists that binding.
		admissionSession := *session
		if persistedEnvironmentID == "" && existingEnv != nil && existingEnv.TaskID == task.ID {
			admissionSession.TaskEnvironmentID = ""
		}
		var recoveryAdmission *worktree.RecoveryAdmission
		recoveryAdmission, err = e.admitSelectedWorktreeRecovery(ctx, task.ID, &admissionSession, existingEnv, req.ExecutorType, false, 0, true)
		if err != nil {
			return nil, err
		}
		launchCtx := ctx
		if recoveryAdmission != nil {
			launchCtx = worktree.WithRecoveryAdmission(ctx, recoveryAdmission)
		}
		defer func() { _ = releaseSelectedWorktreeRecovery(ctx, &recoveryAdmission) }()
		if startAgent {
			if err := e.refreshFirstStartWorktrees(launchCtx, task, session, opts.FirstStartTurnID, existingEnv, allRepos); err != nil {
				return nil, err
			}
		}

		// Check for an existing task environment to reuse worktree, container, or sandbox.
		e.reuseExistingEnvironment(launchCtx, req, existingEnv)
		req.TaskEnvironmentProvisioned = existingEnv == nil

		e.logger.Info("launching agent for prepared session",
			zap.String("task_id", task.ID),
			zap.String("session_id", sessionID),
			zap.String("agent_profile_id", agentProfileID),
			zap.String("executor_type", req.ExecutorType),
			zap.Bool("use_worktree", req.UseWorktree))

		if err := e.resolveLaunchEnvironment(launchCtx, req, execCfg.ProfileEnvVars, allRepos); err != nil {
			return nil, err
		}

		// Fast path: workspace already launched (executors_running row exists).
		// The selected-environment recovery gate above must run first, including
		// when this path only starts an agent process on an existing workspace.
		hasRunning, hasRunningErr := e.repo.HasExecutorRunningRow(launchCtx, sessionID)
		if hasRunningErr != nil {
			return nil, fmt.Errorf("check runtime inventory for session %q: %w", sessionID, hasRunningErr)
		}
		if hasRunning {
			result, existingErr := e.startAgentOnExistingWorkspaceWithRequest(
				launchCtx, task, session, prompt, startAgent, opts.McpMode, req,
				opts.OnExecutionAdmitted, opts.OnStartAttemptClaimed, opts.BeforeInitialPromptDispatch,
				opts.OnInitialPromptAccepted, opts.OnInitialPromptCompleted, opts.OnInitialPromptFailed,
				opts.RefuseIfAgentRunning, expectedStartState, opts.TurnID,
			)
			switch {
			case errors.Is(existingErr, ErrStaleExecution) || errors.Is(existingErr, ErrAgentCommandMissing):
				e.logger.Info("falling through to full LaunchAgent for existing workspace",
					zap.String("task_id", task.ID),
					zap.String("session_id", sessionID),
					zap.Error(existingErr))
			default:
				if releaseErr := releaseSelectedWorktreeRecovery(ctx, &recoveryAdmission); releaseErr != nil {
					return nil, errors.Join(existingErr, fmt.Errorf("release worktree recovery admission: %w", releaseErr))
				}
				if result != nil {
					result.WorkspaceInventoryRecoveryReceipt = req.WorkspaceInventoryRecoveryReceipt
				}
				return result, existingErr
			}
		}
		var startAttemptID string
		if startAgent {
			// Claim the attempt before LaunchAgent. Workspace materialization can
			// fail before persistLaunchState runs, and the failure transition must
			// still be fenced against a replacement start attempt.
			expectedState := session.State
			startAttemptID = claimAgentStartAttempt(session)
			session.UpdatedAt = time.Now().UTC()
			if err := e.persistAgentStartAttemptIfCurrentState(launchCtx, session, expectedState, startAttemptID); err != nil {
				return nil, err
			}
			if opts.OnStartAttemptClaimed != nil {
				opts.OnStartAttemptClaimed(startAttemptID)
			}
		}

		// Call the AgentManager to launch the container
		resp, err := e.launchAgentWithWorktreePreparation(launchCtx, task, existingEnv, req)
		if err != nil || resp == nil {
			if err == nil {
				err = errors.New("agent launch returned no response")
			}
			if switchedErr := e.workflowParkingSuperseded(launchCtx, session, session.State); switchedErr != nil {
				return nil, switchedErr
			}
			repositoryID, taskRepositoryID := failingLaunchRepositoryIdentity(req, err)
			failureCtx := WithWorkflowLaunchFailureOwnership(launchCtx, session)
			failureErr := e.handleLaunchFailure(failureCtx, task.ID, sessionID, repositoryID, taskRepositoryID, startAgent, err)
			if !IsSessionStateSwitched(failureErr) {
				e.markTaskEnvironmentMaterializationFailed(launchCtx, existingEnv, session.ID)
			}
			return nil, failureErr
		}

		// Create or update the task environment with launch results
		if err := e.persistTaskEnvironment(launchCtx, task.ID, session, existingEnv, req, resp, execCfg); err != nil {
			e.cleanupUnstartedExecutionAfterPersistError(launchCtx, sessionID, resp.AgentExecutionID, err)
			e.markTaskEnvironmentMaterializationFailed(launchCtx, existingEnv, session.ID)
			repositoryID, taskRepositoryID := failingLaunchRepositoryIdentity(req, err)
			failureCtx := WithWorkflowLaunchFailureOwnership(launchCtx, session)
			return nil, e.handleLaunchFailure(failureCtx, task.ID, sessionID, repositoryID, taskRepositoryID, startAgent, err)
		}
		if startAgent && req.BeforeAgentStart != nil {
			if err := req.BeforeAgentStart(launchCtx, resp.AgentExecutionID, req.TaskDescription); err != nil {
				e.cleanupUnstartedExecutionAfterPersistError(launchCtx, sessionID, resp.AgentExecutionID, err)
				return nil, fmt.Errorf("admit initial prompt delivery: %w", err)
			}
		}
		if startAgent && (prompt != "" || len(opts.Attachments) > 0) {
			if err := e.registerInitialPromptCallbacks(
				resp.AgentExecutionID, opts.BeforeInitialPromptDispatch,
				opts.OnInitialPromptAccepted, opts.OnInitialPromptCompleted, opts.OnInitialPromptFailed,
			); err != nil {
				e.cleanupUnstartedExecutionAfterPersistError(launchCtx, sessionID, resp.AgentExecutionID, err)
				return nil, fmt.Errorf("register initial prompt dispatch callbacks: %w", err)
			}
		}
		if startAgent && opts.OnExecutionAdmitted != nil {
			opts.OnExecutionAdmitted(resp.AgentExecutionID)
		}

		// Capture the current HEAD commit as the base commit for this session asynchronously.
		// This allows us to filter git log to only show commits made during the session.
		// We do this async to avoid delaying session launch while waiting for agentctl to be ready.
		// Use a bounded timeout context to prevent blocking indefinitely if agentctl never becomes ready.
		var cloneEnvID string
		if req.ExecutorType == string(models.ExecutorTypeSSH) && len(req.Repositories) <= 1 && resp.WorktreeID == "" && len(resp.Worktrees) == 0 {
			cloneEnvID = session.TaskEnvironmentID
		}
		go func(sid, executionID, envID string) {
			captureCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			e.captureBaseCommit(captureCtx, sid, executionID, envID)
		}(sessionID, resp.AgentExecutionID, cloneEnvID)

		execution, finalizeErr := e.finalizeLaunch(launchCtx, task, session, agentProfileID, sessionID, primaryRepo, resp, startAgent, expectedStartState, execCfg, req.WorkspaceInventoryRecoveryReceipt)
		if releaseErr := releaseSelectedWorktreeRecovery(ctx, &recoveryAdmission); releaseErr != nil {
			if finalizeErr == nil {
				finalizeErr = fmt.Errorf("release worktree recovery admission: %w", releaseErr)
			} else {
				finalizeErr = errors.Join(finalizeErr, fmt.Errorf("release worktree recovery admission: %w", releaseErr))
			}
		}
		return execution, finalizeErr
	}()
	if err != nil && sessionOwned && task != nil && !errors.Is(err, ErrExecutionAlreadyRunning) &&
		!IsSessionStateSwitched(err) &&
		(!isCancellableResumeContext(ctx) || ctx.Err() == nil) {
		// Release while the session lock is still held so a losing launch
		// cannot fail a claim a later same-session launch already elected.
		e.ReleaseTaskEnvironmentMaterialization(context.WithoutCancel(ctx), task.ID, sessionID)
	}
	return execution, err
}

// refreshRetriedSessionOrder re-derives creation order and primary ownership
// before a binding retry. The election winner may have created the task's first
// session while this start waited, so the retry must neither claim the
// first-session origin nor take the primary flag from the winner.

// repositoryElectsPrimaryOnCreate reports whether the store commits initial
// primary selection with the session insert. Stores that predate that contract
// keep the executor's explicit promotion fallback.
func repositoryElectsPrimaryOnCreate(repo executorStore) bool {
	elector, ok := repo.(interface{ ElectsPrimaryOnCreate() bool })
	return ok && elector.ElectsPrimaryOnCreate()
}

func (e *Executor) refreshRetriedSessionOrder(
	ctx context.Context,
	session *models.TaskSession,
	wasPrimary bool,
	appliedInitialRuntimeConfig bool,
) (bool, error) {
	sessions, err := e.repo.ListTaskSessions(ctx, session.TaskID)
	if err != nil {
		return wasPrimary, fmt.Errorf("list task sessions before workspace retry: %w", err)
	}
	if session.IsAdHoc() || models.HasWorkflowSession(sessions) {
		delete(session.Metadata, models.SessionMetaKeyOrigin)
		delete(session.Metadata, models.SessionMetaKeyStartingConfigSeed)
		if appliedInitialRuntimeConfig {
			delete(session.Metadata, models.SessionMetaKeyRuntimeConfigOverrides)
		}
	}
	primary := wasPrimary
	for _, existing := range sessions {
		if existing.IsPrimary {
			primary = false
			break
		}
	}
	session.IsPrimary = primary
	return primary, nil
}

// retryPreparedSessionAfterWorkspaceReady waits for the environment another
// session is materializing, then retries the session binding once. Two starts
// for the same task's first session, or for members of one shared workspace
// group, race the workspace election; the loser is refused with
// ErrWorkspacePreparing while the winner materializes. Failing it immediately
// fails a run whose workspace is about to become ready. The refusal names the
// elected environment, which for a shared group belongs to another member task.
// An environment this session owns, or one that fails or never becomes ready,
// keeps the original refusal.
func (e *Executor) retryPreparedSessionAfterWorkspaceReady(
	ctx context.Context,
	sessionID string,
	preparingErr error,
	create func() error,
) error {
	var preparing *models.WorkspacePreparingError
	if !errors.As(preparingErr, &preparing) || preparing.EnvironmentID == "" {
		return preparingErr
	}
	if ctx.Err() != nil {
		return preparingErr
	}
	env, err := e.repo.GetTaskEnvironment(ctx, preparing.EnvironmentID)
	if err != nil || env == nil || env.MaterializationSessionID == sessionID {
		return preparingErr
	}
	if _, err := e.waitForTaskEnvironmentReady(ctx, env.ID); err != nil {
		e.logger.Warn("workspace was not ready after the binding election; keeping the preparing refusal",
			zap.String("session_id", sessionID),
			zap.String("task_environment_id", env.ID),
			zap.Error(err))
		return preparingErr
	}
	if ctx.Err() != nil {
		return preparingErr
	}
	return create()
}

func (e *Executor) waitForTaskEnvironmentReady(ctx context.Context, environmentID string) (*models.TaskEnvironment, error) {
	if environmentID == "" || e.repo == nil {
		return nil, fmt.Errorf("%w: task environment is unavailable", models.ErrWorkspaceReuseUnsafe)
	}
	waitCtx, cancel := context.WithTimeout(ctx, constants.AgentLaunchTimeout)
	defer cancel()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		env, err := e.repo.GetTaskEnvironment(waitCtx, environmentID)
		if err != nil {
			return nil, fmt.Errorf("%w: load task environment while waiting: %v", models.ErrWorkspaceReuseUnsafe, err)
		}
		if env == nil {
			return nil, fmt.Errorf("%w: task environment disappeared while waiting", models.ErrWorkspaceReuseUnsafe)
		}
		switch env.Status {
		case models.TaskEnvironmentStatusReady, models.TaskEnvironmentStatusStopped:
			return env, nil
		case models.TaskEnvironmentStatusFailed:
			return nil, fmt.Errorf("%w: existing task environment is not attachable", models.ErrWorkspaceReuseUnsafe)
		}

		select {
		case <-waitCtx.Done():
			return nil, fmt.Errorf("%w: timed out waiting for task environment %s", models.ErrWorkspacePreparing, environmentID)
		case <-ticker.C:
		}
	}
}

// failingLaunchRepositoryID identifies the repository that caused a
// multi-repository branch-fetch failure. A lifecycle launch error only carries
// the failed branch name, so correlate it with the unique per-repository
// checkout branch in the request. Ambiguous or unrecognized branches fail
// closed: no repository-scoped destructive guidance can be offered.
func failingLaunchRepositoryID(req *LaunchAgentRequest, launchErr error) string {
	repositoryID, _ := failingLaunchRepositoryIdentity(req, launchErr)
	return repositoryID
}

func failingLaunchRepositoryIdentity(
	req *LaunchAgentRequest,
	launchErr error,
) (repositoryID, taskRepositoryID string) {
	if req == nil {
		return "", ""
	}
	if len(req.Repositories) == 0 {
		return req.RepositoryID, req.TaskRepositoryID
	}
	var preparationErr *lifecycle.RepositoryPreparationError
	if errors.As(launchErr, &preparationErr) && preparationErr != nil {
		return preparationErr.RepositoryID, preparationErr.TaskRepositoryID
	}

	branch := extractLaunchFailureBranch(launchErr)
	if len(req.Repositories) == 1 && branch == "" {
		return req.Repositories[0].RepositoryID, req.Repositories[0].TaskRepositoryID
	}
	if branch == "" {
		return "", ""
	}
	var matched RepoSpec
	found := false
	for _, spec := range req.Repositories {
		if strings.TrimSpace(spec.CheckoutBranch) != branch &&
			strings.TrimSpace(spec.BaseBranch) != branch {
			continue
		}
		if found {
			return "", ""
		}
		matched = spec
		found = true
	}
	if !found {
		return "", ""
	}
	return matched.RepositoryID, matched.TaskRepositoryID
}

var (
	launchQuotedBranchPattern   = regexp.MustCompile(`branch "([^"]+)"`)
	launchRemoteRefPattern      = regexp.MustCompile(`remote ref ([^\s]+)`)
	launchPathspecBranchPattern = regexp.MustCompile(`pathspec '([^']+)'`)
)

func extractLaunchFailureBranch(err error) string {
	if err == nil {
		return ""
	}
	message := err.Error()
	for _, pattern := range []*regexp.Regexp{
		launchQuotedBranchPattern,
		launchRemoteRefPattern,
		launchPathspecBranchPattern,
	} {
		if match := pattern.FindStringSubmatch(message); len(match) == 2 {
			return strings.TrimSpace(match[1])
		}
	}
	return ""
}

func resumeTokenForExecutionProfile(running *models.ExecutorRunning, profileID string) string {
	if running == nil || profileID == "" ||
		(running.ExecutionProfileID != "" && running.ExecutionProfileID != profileID) {
		return ""
	}
	return running.ResumeToken
}

// handleLaunchFailure marks the session and task as FAILED and returns a
// sanitized error that preserves the original cause for errors.Is/errors.As.
func (e *Executor) handleLaunchFailure(
	ctx context.Context,
	taskID, sessionID, repositoryID, taskRepositoryID string,
	startAgent bool,
	launchErr error,
) error {
	// Detach from caller context so failure bookkeeping completes even if the
	// original request context was cancelled.
	failCtx := context.WithoutCancel(ctx)
	changed, failureStamp, safeErr := e.transitionLaunchFailure(
		failCtx, taskID, sessionID, repositoryID, taskRepositoryID, launchErr, nil,
	)
	if !changed {
		return safeErr
	}
	if updateErr := e.reconcileTaskStateAfterLaunchFailure(failCtx, taskID, sessionID); updateErr != nil {
		e.logger.Warn("failed to mark task as failed after launch error",
			zap.String("task_id", taskID),
			zap.Error(updateErr))
	} else if startAgent && e.onLaunchFailureRecorded != nil && !inStartupRecoveryRound(ctx) {
		// A task that was already FAILED still passes its recorded failure to
		// the retry scheduler, which applies the existing retry budget.
		e.onLaunchFailureRecorded(failCtx, taskID, sessionID, safeErr, failureStamp)
	}
	return safeErr
}

// reconcileTaskStateAfterLaunchFailure records FAILED only while the failed
// session still owns the primary role. The orchestrator callback publishes the
// state change; the repository CAS is the fallback for adapters without it.
func (e *Executor) reconcileTaskStateAfterLaunchFailure(ctx context.Context, taskID, sessionID string) error {
	if e.onEarlyLaunchTaskStateReconcile != nil {
		return e.onEarlyLaunchTaskStateReconcile(ctx, taskID, sessionID, v1.TaskStateFailed)
	}
	updater, ok := e.repo.(primarySessionTaskStateStore)
	if !ok {
		// Older repository adapters may not expose the primary-aware extension.
		// Preserve terminal failure behavior while those adapters migrate; the
		// production adapter takes the guarded path above.
		_, _, err := e.repo.UpdateTaskStateIfNotArchived(ctx, taskID, v1.TaskStateFailed)
		return err
	}
	_, _, err := updater.UpdateTaskStateIfPrimarySessionState(
		ctx, taskID, sessionID, models.TaskSessionStateFailed, v1.TaskStateFailed,
	)
	return err
}

func (e *Executor) workflowParkingSuperseded(
	ctx context.Context,
	launchSession *models.TaskSession,
	expectedState models.TaskSessionState,
) *SessionStateSwitchedError {
	if launchSession == nil || launchSession.ID == "" {
		return nil
	}
	lookupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	current, err := e.repo.GetTaskSession(lookupCtx, launchSession.ID)
	if err != nil {
		e.logger.Warn("failed to inspect session ownership after agent launch failure",
			zap.String("session_id", launchSession.ID),
			zap.Error(err))
		return nil
	}
	if !models.WorkflowParkingSupersedesLaunch(launchSession, current, expectedState) {
		return nil
	}
	e.logger.Info("agent launch failure was superseded by a workflow session switch",
		zap.String("task_id", launchSession.TaskID),
		zap.String("session_id", launchSession.ID))
	return &SessionStateSwitchedError{SessionID: launchSession.ID, State: current.State}
}

func (e *Executor) handleEarlyLaunchFailure(
	ctx context.Context,
	taskID, sessionID, repositoryID string,
	launchErr error,
) error {
	if IsSessionStateSwitched(launchErr) {
		e.logger.Info("launch superseded by a concurrent workflow session switch",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID))
		return routingerr.SanitizeError(launchErr)
	}
	failCtx := context.WithoutCancel(ctx)
	session, loadErr := e.repo.GetTaskSession(failCtx, sessionID)
	if loadErr != nil || session == nil || session.TaskID != taskID {
		if loadErr != nil {
			e.logger.Warn("failed to load session before recording early launch failure",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID),
				zap.Error(loadErr))
		}
		return routingerr.SanitizeError(launchErr)
	}
	switch session.State {
	case models.TaskSessionStateCreated, models.TaskSessionStateStarting, models.TaskSessionStateWaitingForInput:
	default:
		return routingerr.SanitizeError(launchErr)
	}
	expectedState := session.State
	changed, _, safeErr := e.transitionLaunchFailure(
		failCtx, taskID, sessionID, repositoryID, "", launchErr, &expectedState,
	)
	if !changed {
		return safeErr
	}
	if err := e.reconcileTaskStateAfterLaunchFailure(failCtx, taskID, sessionID); err != nil {
		e.logger.Warn("failed to mark task as failed after early launch error",
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID),
			zap.Error(err))
	}
	return safeErr
}

func (e *Executor) transitionLaunchFailure(
	failCtx context.Context,
	taskID, sessionID, repositoryID, taskRepositoryID string,
	launchErr error,
	expectedState *models.TaskSessionState,
) (bool, string, error) {
	// A retryable recovery-guard refusal defers the launch; it is not a
	// terminal failure of the session or task. The guard releases on its own
	// once reconciliation resolves, so leave all retained state intact.
	if agentruntime.IsRetryableSessionRecoveryGuardError(launchErr) || RetriesDamagedJournal(failCtx, launchErr) {
		return false, "", routingerr.SanitizeError(launchErr)
	}
	if launchSession, ok := WorkflowLaunchFailureOwnershipFromContext(failCtx); ok && launchSession.ID == sessionID {
		expected := launchSession.State
		expectedState = &expected
	}
	safeErr := routingerr.SanitizeError(launchErr)
	var failureStamp string
	var onChanged func()
	onChanged = func() {
		lastError := e.buildLastAgentError(failCtx, taskID, taskRepositoryID, launchErr)
		failureStamp = lastError.Stamp()
		e.persistLastAgentError(
			failCtx,
			sessionID,
			lastError,
		)
		if e.onLaunchFailed != nil {
			e.onLaunchFailed(failCtx, taskID, sessionID, repositoryID, safeErr)
		}
	}
	changed, _, updateErr := e.transitionSessionStateWithHook(
		failCtx, taskID, sessionID, expectedState, models.TaskSessionStateFailed, safeErr.Error(), onChanged,
	)
	if updateErr != nil {
		var switchedErr *SessionStateSwitchedError
		if errors.As(updateErr, &switchedErr) {
			e.logger.Info("launch failure was superseded by a workflow session switch",
				zap.String("task_id", taskID),
				zap.String("session_id", sessionID))
			return false, "", switchedErr
		}
	}
	e.logger.Error("failed to launch agent",
		zap.String("task_id", taskID),
		zap.Error(safeErr))
	if updateErr != nil {
		e.logger.Warn("failed to mark session as failed after launch error",
			zap.String("session_id", sessionID),
			zap.Error(updateErr))
	}
	return changed, failureStamp, safeErr
}

// finalizeLaunch persists launch state and returns the resulting TaskExecution.
func (e *Executor) finalizeLaunch(ctx context.Context, task *v1.Task, session *models.TaskSession, agentProfileID, sessionID string, repoInfo *repoInfo, resp *LaunchAgentResponse, startAgent bool, expectedStartState models.TaskSessionState, execCfg executorConfig, workspaceInventoryRecoveryReceipt *models.WorkspaceInventoryRecoveryReceipt) (*TaskExecution, error) {
	now := time.Now().UTC()
	if err := e.persistLaunchState(ctx, task.ID, sessionID, session, resp, startAgent, expectedStartState, now); err != nil {
		e.cleanupUnstartedExecutionAfterPersistError(ctx, sessionID, resp.AgentExecutionID, err)
		return nil, err
	}

	sessionState := v1.TaskSessionStateCreated
	if startAgent {
		sessionState = v1.TaskSessionStateStarting
	}
	execution := &TaskExecution{
		TaskID:                            task.ID,
		AgentExecutionID:                  resp.AgentExecutionID,
		AgentProfileID:                    agentProfileID,
		StartedAt:                         session.StartedAt,
		SessionState:                      sessionState,
		LastUpdate:                        now,
		SessionID:                         sessionID,
		WorktreePath:                      resp.WorktreePath,
		WorktreeBranch:                    resp.WorktreeBranch,
		PrepareResult:                     resp.PrepareResult,
		WorkspaceInventoryRecoveryReceipt: workspaceInventoryRecoveryReceipt,
	}

	if startAgent {
		e.startAgentProcessAsync(
			worktree.WithoutRecoveryClaim(ctx), task.ID, sessionID, resp.AgentExecutionID,
			models.StringFromAny(session.Metadata[models.SessionMetaKeyAgentStartAttemptID]),
		)
	} else {
		// Prepare-only launch: the workspace + agentctl are up but the agent
		// process is intentionally not being started. The lifecycle manager
		// writes an active runtime status on row creation; flip it to
		// 'prepared' so the row doesn't look like an agent process is running.
		// When the user later starts the agent (StartCreatedSession), Launch
		// re-runs and rewrites the row with the active runtime status via the
		// usual path.
		//
		// Detach from the caller context so a client disconnect / WS timeout
		// right after launch returns can't drop this write — that would leave
		// the row stuck on "starting", which is the exact UX this fix closes.
		statusCtx := context.WithoutCancel(ctx)
		if err := e.repo.UpdateExecutorRunningStatus(statusCtx, sessionID, models.ExecutorRunningStatusPrepared); err != nil {
			e.logger.Warn("failed to mark executors_running as prepared",
				zap.String("session_id", sessionID),
				zap.Error(err))
		}
	}

	e.logger.Info("agent launched for prepared session",
		zap.String("task_id", task.ID),
		zap.String("session_id", sessionID),
		zap.String("agent_execution_id", resp.AgentExecutionID))

	return execution, nil
}

// sessionExecutorMetadata makes the prepared session's executor profile
// authoritative. An empty session binding must not inherit a stale task
// profile that belongs to another executor.
func sessionExecutorMetadata(task *v1.Task, session *models.TaskSession) map[string]interface{} {
	var metadata map[string]interface{}
	if task != nil {
		metadata = cloneMetadata(task.Metadata)
	}
	if session != nil && session.ExecutorProfileID != "" {
		if metadata == nil {
			metadata = make(map[string]interface{})
		}
		metadata[models.MetaKeyExecutorProfileID] = session.ExecutorProfileID
		return metadata
	}
	delete(metadata, models.MetaKeyExecutorProfileID)
	return metadata
}

func (e *Executor) preparedWorkspaceInventoryRequest(
	ctx context.Context,
	task *v1.Task,
	session *models.TaskSession,
	executorID string,
	repositories []*repoInfo,
	env *models.TaskEnvironment,
) *LaunchAgentRequest {
	metadata := sessionExecutorMetadata(task, session)
	execConfig := e.resolveExecutorConfig(ctx, executorID, task.WorkspaceID, metadata)
	// This request is constructed only after finding an existing runtime row.
	// That row may outlive a failed materialization by this same session, so it
	// must never bypass preserved-workspace inventory admission.
	reuseRequired := env != nil
	reuseRequired = workspaceReuseAllowed(env, execConfig.ExecutorType, reuseRequired, e.taskIsRepoBacked(ctx, task.ID))
	return &LaunchAgentRequest{
		TaskID: task.ID, OwnerUserID: e.managedRuntimeOwnerUserID(ctx, task.WorkspaceID),
		WorkspaceID: task.WorkspaceID, SessionID: session.ID,
		TaskEnvironmentID: session.TaskEnvironmentID, ExecutorType: execConfig.ExecutorType,
		UseWorktree: shouldUseWorktree(execConfig.ExecutorType), WorkspaceReuseRequired: reuseRequired,
		Repositories: buildRepoSpecs(repositories),
	}
}

func bindSessionToTaskEnvironment(session *models.TaskSession, env *models.TaskEnvironment) {
	if session == nil || env == nil {
		return
	}
	session.TaskEnvironmentID = env.ID
	session.WorkspacePath = env.WorkspacePath
}

// describeInheritedEnvironmentUnavailable builds a diagnostic reason for a
// missing inherited task_environments row (session.TaskEnvironmentID no
// longer resolves). For an inherit_parent task it names the parent and, when
// the parent was archived, calls that out explicitly — archive tears down
// the parent's runtime resources (worktree, container/sandbox) but
// preserves its own task_environments row, and leaves the parent's
// session.TaskEnvironmentID pointer in place either way, so a child that
// inherited it only finds out here. shared_group members have no single
// parent to name, so they get a generic message instead.
func (e *Executor) describeInheritedEnvironmentUnavailable(ctx context.Context, task *v1.Task) string {
	if task == nil || task.ParentID == "" {
		return "inherited task environment is unavailable: shared workspace group environment could not be resolved"
	}
	parent, _ := e.repo.GetTask(ctx, task.ParentID)
	return models.DescribeInheritedEnvironmentUnavailable(task.ParentID, parent)
}

func assignLaunchTaskEnvironmentID(session *models.TaskSession, existingEnv *models.TaskEnvironment) {
	if existingEnv != nil && existingEnv.ID != "" {
		session.TaskEnvironmentID = existingEnv.ID
		return
	}
	if session.TaskEnvironmentID == "" {
		session.TaskEnvironmentID = uuid.New().String()
	}
}

// persistStateLayoutForSession records the resolved layout before a launch may
// create native state. The closure reads the start-attempt identity from the
// live session because the launch claims it after this request is built.
func (e *Executor) persistStateLayoutForSession(session *models.TaskSession) func(context.Context, string) error {
	if session == nil {
		return nil
	}
	return func(ctx context.Context, layout string) error {
		// Re-read immediately before the write so the fence uses the current
		// start attempt and environment binding rather than a snapshot the
		// launch may have advanced while credentials or the workspace resolved.
		current, err := e.repo.GetTaskSession(ctx, session.ID)
		if err != nil {
			return err
		}
		attemptID, _ := session.Metadata[models.SessionMetaKeyAgentStartAttemptID].(string)
		if attemptID == "" {
			attemptID, _ = current.Metadata[models.SessionMetaKeyAgentStartAttemptID].(string)
		}
		pin := models.TaskSessionStateLayoutPin{
			SessionID:      current.ID,
			Layout:         models.TaskSessionStateLayout(layout),
			ExpectedState:  current.State,
			StartAttemptID: attemptID,
			EnvironmentID:  current.TaskEnvironmentID,
			IncarnationID:  current.QueueIncarnationID,
		}
		if pinner, ok := e.repo.(interface {
			PinTaskSessionStateLayoutIfCurrentAttempt(context.Context, models.TaskSessionStateLayoutPin) (bool, error)
		}); ok {
			pinned, err := pinner.PinTaskSessionStateLayoutIfCurrentAttempt(ctx, pin)
			if err != nil {
				return err
			}
			if !pinned {
				return fmt.Errorf("%w: session %s state layout was not recorded", models.ErrTaskSessionStateLayoutStale, session.ID)
			}
		} else {
			// Legacy test stores predate the conditional pin. Preserve the
			// in-memory field so launch tests can still exercise selection.
			session.StateLayout = models.TaskSessionStateLayout(layout)
			session.StateLayoutKnown = true
		}
		session.StateLayout = models.TaskSessionStateLayout(layout)
		session.StateLayoutKnown = true
		return nil
	}
}

// durableStateKeepHashes returns every non-deleted session that shares the
// physical state root. A read failure returns nil so the executor skips the
// sweep instead of treating an incomplete set as authoritative.
func (e *Executor) durableStateKeepHashes(ctx context.Context, session *models.TaskSession) []string {
	if session == nil {
		return nil
	}
	sessions, err := e.repo.ListTaskSessions(ctx, session.TaskID)
	if err != nil || sessions == nil {
		return nil
	}
	seen := make(map[string]struct{}, len(sessions))
	hashes := make([]string, 0, len(sessions))
	add := func(candidates []*models.TaskSession) {
		for _, candidate := range candidates {
			if candidate == nil || candidate.ID == "" {
				continue
			}
			if _, ok := seen[candidate.ID]; ok {
				continue
			}
			seen[candidate.ID] = struct{}{}
			sum := sha256.Sum256([]byte(candidate.ID))
			hashes = append(hashes, hex.EncodeToString(sum[:16]))
		}
	}
	add(sessions)
	if session.TaskEnvironmentID != "" {
		if lister, ok := e.repo.(interface {
			ListTaskSessionsByTaskEnvironment(context.Context, string) ([]*models.TaskSession, error)
		}); ok {
			if envSessions, err := lister.ListTaskSessionsByTaskEnvironment(ctx, session.TaskEnvironmentID); err == nil {
				add(envSessions)
			} else {
				return nil
			}
		}
	}
	return hashes
}

// buildLaunchAgentRequest constructs a LaunchAgentRequest for a new session launch,
// applying executor config, repository/worktree settings, and remote docker URL as needed.
// allRepos carries every repository for the task in Position order; for single-repo
// or repo-less tasks it has length <=1 and the legacy single-repo path runs unchanged.
func (e *Executor) buildLaunchAgentRequest(ctx context.Context, task *v1.Task, session *models.TaskSession, agentProfileID, executorID, prompt string, repoInfo *repoInfo, allRepos []*repoInfo, workspaceReuseRequired bool, existingEnv *models.TaskEnvironment) (*LaunchAgentRequest, executorConfig, error) {
	metadata := sessionExecutorMetadata(task, session)
	for key := range metadata {
		if lifecycle.IsRuntimeSecretMetadataKey(key) {
			delete(metadata, key)
		}
	}
	sessionID := session.ID
	req := &LaunchAgentRequest{
		TaskID:                 task.ID,
		OwnerUserID:            e.managedRuntimeOwnerUserID(ctx, task.WorkspaceID),
		WorkspaceID:            task.WorkspaceID,
		TaskTitle:              task.Title,
		AgentProfileID:         agentProfileID,
		TaskDescription:        prompt,
		Priority:               task.Priority,
		SessionID:              sessionID,
		TaskEnvironmentID:      session.TaskEnvironmentID,
		IsEphemeral:            task.IsEphemeral,
		IsPassthrough:          session.IsPassthrough,
		WorkspacePath:          session.WorkspacePath,
		WorkspaceLayout:        task.InitialWorkspaceLayout,
		WorkspaceReuseRequired: workspaceReuseRequired,
		McpProviders:           deriveMCPProviders(allRepos),
		StateLayout:            string(session.StateLayout),
		StateLayoutKnown:       session.StateLayoutKnown,
	}
	if session.StateLayoutKnown && session.StateLayout != "" && !session.StateLayout.Valid() {
		return nil, executorConfig{}, fmt.Errorf("session %s has invalid state layout %q", session.ID, session.StateLayout)
	}
	req.PersistStateLayout = e.persistStateLayoutForSession(session)
	req.DurableStateKeepHashesFn = func(keepCtx context.Context) ([]string, error) {
		return e.durableStateKeepHashes(keepCtx, session), nil
	}
	if err := e.applyDeliveryIdentity(ctx, req, session); err != nil {
		return nil, executorConfig{}, err
	}
	if existingEnv != nil && existingEnv.WorkspaceLayout != "" {
		req.WorkspaceLayout = existingEnv.WorkspaceLayout
	}

	execConfig := e.resolveExecutorConfig(ctx, executorID, task.WorkspaceID, metadata)
	if taskUsesInheritedWorkspace(task) {
		var resolveErr error
		execConfig, resolveErr = e.resolveImplicitExecutorForEnvironment(ctx, existingEnv, execConfig)
		if resolveErr != nil {
			return nil, executorConfig{}, resolveErr
		}
	}
	// Required-runtime admission precedes credential resolution, remote secret
	// resolution, environment transitions, and workspace mutation. The
	// retained check repeats at this boundary for callers that did not use
	// launchPreparedSession.
	if err := e.admitConcreteExecutorRuntime(execConfig); err != nil {
		return nil, executorConfig{}, err
	}
	retainedType := strings.TrimSpace(execConfig.ExecutorType)
	if retainedType == "" && existingEnv != nil {
		retainedType = strings.TrimSpace(existingEnv.ExecutorType)
	}
	if err := e.admitRetainedPreparedSelection(ctx, task, session, retainedType); err != nil {
		return nil, executorConfig{}, err
	}
	req.ExecutorType = execConfig.ExecutorType
	req.ExecutorProfileConfig = execConfig.ProfileConfig
	req.ExecutorProfileResolved = execConfig.ProfileResolved
	req.ExecutorProfileEnvVars = append([]models.ProfileEnvVar(nil), execConfig.ProfileEnvVars...)
	req.AgentAuthMode = execConfig.AgentAuthMode
	req.AgentAuthModeExplicit = execConfig.AgentAuthModeExplicit
	if execConfig.ExecutorID != "" {
		metadata = execConfig.Metadata
		req.ExecutorConfig = execConfig.ExecutorCfg
		req.SetupScript = execConfig.SetupScript
	}
	if models.IsRemoteExecutorType(models.ExecutorType(req.ExecutorType)) && execConfig.ProfileID != "" {
		environmentSetup, setupErr := e.resolveEnvironmentSetupForLaunch(
			ctx, task.ID, "", execConfig.ProfileID, req.ExecutorType,
		)
		if setupErr != nil {
			return nil, execConfig, setupErr
		}
		if bindErr := e.applyEnvironmentSetupSecretBindings(ctx, task.WorkspaceID, req, environmentSetup); bindErr != nil {
			return nil, execConfig, bindErr
		}
		req.EnvironmentSetup = environmentSetup
	}
	prepareExecutorTransition(req, existingEnv)
	// A task environment is reusable only by the executor type that owns it.
	// If the caller selected a different profile, this launch must provision
	// the new backend instead of attaching to the old environment. Resolve this
	// before repository configuration so clone URL requirements are applied to
	// the fresh launch as well.
	repoBacked := e.taskIsRepoBacked(ctx, task.ID)
	workspaceReuseRequired = workspaceReuseAllowed(existingEnv, req.ExecutorType, workspaceReuseRequired, repoBacked)
	req.WorkspaceReuseRequired = workspaceReuseRequired
	if !workspaceReuseRequired {
		prepareFreshInheritedCheckoutMaterialization(allRepos)
	}

	// For remote executors (containerized *and* SSH), resolve only explicitly
	// selected profile auth secrets. Workspace GitHub automation is configured
	// below through a scoped renewable broker lease.
	// SSH is included so env-authenticated agents (e.g. claude-acp reading
	// CLAUDE_CODE_OAUTH_TOKEN) and remote git get their credentials from the
	// configured profile/secret store rather than from a blanket forward of the
	// control-plane process env — the SSH executor only forwards req.Env keys.
	if executorNeedsResolvedCredentials(execConfig.ExecutorType) {
		if err := e.applyContainerCredentials(ctx, req, metadata); err != nil {
			return nil, execConfig, err
		}
	}
	e.injectGitLabWorkspaceCredentials(ctx, req)
	req.WorktreeBranchTicket = worktree.TicketForBranchName(task.Identifier, metadata)

	metadata, err := e.applyRepositoryConfig(req, task, repoInfo, execConfig, metadata)
	if err != nil {
		return nil, execConfig, err
	}
	if req.UseWorktree && !req.WorkspaceReuseRequired {
		applyFreshInheritedCheckoutIdentity(req, repoInfo.RepositoryID, allRepos)
	}
	// Multi-repo: when more than one repository is associated with the task,
	// populate req.Repositories so the lifecycle preparer creates one worktree
	// per repo. The legacy single-repo top-level fields above stay populated
	// (mirroring the primary) for downstream code that has not been migrated.
	if len(allRepos) > 1 {
		req.Repositories = buildRepoSpecs(allRepos)
		for i := range req.Repositories {
			req.Repositories[i].WorktreeBranchTicket = req.WorktreeBranchTicket
		}
	}
	if folders, folderErr := e.repo.ListTaskWorkspaceFolders(ctx, task.ID); folderErr != nil {
		return nil, execConfig, folderErr
	} else {
		for _, f := range folders {
			if f != nil {
				req.WorkspaceFolders = append(req.WorkspaceFolders, WorkspaceFolderSpec{
					Name:                  f.DisplayName,
					LocalPath:             f.LocalPath,
					WorkspaceRelativePath: f.WorkspaceRelativePath,
				})
			}
		}
	}
	if err := validateWorkspaceFoldersForExecutor(req.ExecutorType, req.WorkspaceFolders); err != nil {
		return nil, execConfig, err
	}
	if task.AgentProjectID != "" {
		contextPath, pathErr := e.resolveAgentProjectContextPath(ctx, task.AgentProjectID)
		if pathErr != nil {
			return nil, execConfig, pathErr
		}
		if contextPath == "" {
			return nil, execConfig, fmt.Errorf("agent project context path is unavailable")
		}
		req.ProjectWorkspace = &ProjectWorkspaceAccess{ContextPath: contextPath, Tier: task.AgentProjectTier}
	}

	// Activate config-mode MCP tools when config_mode is set in session metadata.
	if isConfigModeSession(session) {
		req.McpMode = McpModeConfig
	}

	if len(metadata) > 0 {
		req.Metadata = metadata
	}

	if req.UseWorktree && existingEnv != nil && existingEnv.TaskDirName != "" {
		req.TaskDirName = existingEnv.TaskDirName
	}
	return req, execConfig, nil
}

func (e *Executor) applyEnvironmentSetupSecretBindings(
	ctx context.Context,
	workspaceID string,
	req *LaunchAgentRequest,
	environmentSetup *lifecycle.EnvironmentSetupLaunch,
) error {
	if environmentSetup == nil || len(environmentSetup.SecretBindings) == 0 {
		return nil
	}
	if req.Env == nil {
		req.Env = make(map[string]string)
	}
	for _, binding := range environmentSetup.SecretBindings {
		if strings.TrimSpace(binding.Key) == "" || strings.TrimSpace(binding.SecretID) == "" {
			continue
		}
		value, err := e.revealRemoteAuthSecret(ctx, binding.SecretID, workspaceID)
		if err != nil {
			return fmt.Errorf("resolve environment setup secret %q: %w", binding.Key, err)
		}
		req.Env[binding.Key] = value
	}
	return nil
}

func validateWorkspaceFoldersForExecutor(executorType string, folders []WorkspaceFolderSpec) error {
	if len(folders) == 0 || executorType == string(models.ExecutorTypeLocal) || executorType == "local_pc" || executorType == string(models.ExecutorTypeWorktree) {
		return nil
	}
	return fmt.Errorf(
		"workspace folders are not supported by executor %q; choose the worktree or local executor, or remove workspace folders",
		executorType,
	)
}

func workspaceReuseAllowed(existingEnv *models.TaskEnvironment, requestedExecutorType string, required, repoBacked bool) bool {
	if !required || existingEnv == nil {
		return required
	}
	if existingEnv.ExecutorType != "" && existingEnv.ExecutorType != requestedExecutorType {
		return false
	}
	if repoBacked && len(existingEnv.Repos) == 0 {
		if existingEnv.Status != models.TaskEnvironmentStatusReady && existingEnv.Status != models.TaskEnvironmentStatusStopped {
			return false
		}
		// A Worktree environment can recover a missing canonical row from its
		// reciprocal worktree/runtime records. Keep it on the attach-only path so
		// the inventory validator either proves that repair or fails closed; false
		// here would authorize a fresh materialization over preserved state.
		return requestedExecutorType == string(models.ExecutorTypeWorktree)
	}
	if requestedExecutorType == string(models.ExecutorTypeWorktree) {
		return hasLiveWorktreeRepo(existingEnv)
	}
	return true
}

func hasLiveWorktreeRepo(env *models.TaskEnvironment) bool {
	for _, repo := range env.Repos {
		if repo == nil || repo.WorktreeID == "" || repo.DeletedAt != nil || repo.Status == taskEnvironmentRepoStatusFailed || repo.Status == taskEnvironmentRepoStatusDeleted {
			continue
		}
		return true
	}
	return false
}

func mergeEnv(req *LaunchAgentRequest, env map[string]string) {
	if len(env) == 0 {
		return
	}
	if req.Env == nil {
		req.Env = make(map[string]string, len(env))
	}
	for k, v := range env {
		req.Env[k] = v
	}
}

// applyContainerCredentials resolves explicit profile credentials for remote executors.
func (e *Executor) applyContainerCredentials(ctx context.Context, req *LaunchAgentRequest, metadata map[string]interface{}) error {
	return e.resolveRemoteCredentials(ctx, req, metadata)
}

// buildRepoSpecs converts resolved repoInfos into per-repo launch specs for
// the lifecycle layer. Used only when the task has more than one repository.
// When the same RepositoryID appears more than once, each row gets a stable
// BranchIdentitySlug for reuse while the lowest-position branch keeps the flat
// layout (<task>/<repo>/). Other branches use sibling directories like
// <task>/<repo>-<branch-slug>/.
// This preserves the legacy single-branch path when a task later gains another
// branch of the same repository.
func buildRepoSpecs(allRepos []*repoInfo) []RepoSpec {
	branchPlans := buildRepoBranchPlans(allRepos)
	out := make([]RepoSpec, 0, len(allRepos))
	for _, info := range allRepos {
		spec := RepoSpec{
			TaskRepositoryID:           info.TaskRepositoryID,
			RepositoryID:               info.RepositoryID,
			RepositoryPath:             info.RepositoryPath,
			BaseBranch:                 info.BaseBranch,
			BaseBranchFallbackPolicy:   info.BaseBranchFallbackPolicy,
			IntegrationRef:             info.IntegrationRef,
			CheckoutBranch:             info.CheckoutBranch,
			PRNumber:                   info.PRNumber,
			RemoteContribution:         info.RemoteContribution,
			CheckoutOptions:            info.CheckoutOptions,
			ContributionDestination:    info.ContributionDestination,
			ComparisonTarget:           info.ComparisonTarget,
			QualifiedPRBase:            info.QualifiedPRBase,
			WorktreeBranchPrefix:       info.WorktreeBranchPrefix,
			WorktreeBranchTemplate:     info.WorktreeBranchTemplate,
			PullBeforeWorktree:         info.PullBeforeWorktree,
			RemoteSyncHandled:          info.RemoteSyncHandled,
			RefreshRepository:          info.RefreshRepository,
			RefreshRepositoryWithState: info.RefreshRepositoryWithState,
			RemoteRefState:             info.RemoteRefState,
		}
		if info.Repository != nil {
			spec.RepoName = info.Repository.Name
			spec.RepoSetupScript = info.Repository.SetupScript
			spec.RepoCleanupScript = info.Repository.CleanupScript
			spec.DefaultBranch = info.Repository.DefaultBranch
			spec.CopyFiles = info.Repository.CopyFiles
		}
		// Containerized executors need a clone URL; reuse the same helper as
		// the single-repo path (best-effort — skipped if Repository is nil).
		if info.Repository != nil {
			if u := repositoryCloneURL(info.Repository); u != "" {
				spec.RepositoryURL = u
			}
		}
		if plan, ok := branchPlans[info]; ok {
			spec.BranchIdentitySlug = plan.identitySlug
			spec.BranchSlug = plan.pathSlug
		}
		spec.WorkspaceRelativePath = info.WorkspaceRelativePath
		out = append(out, spec)
	}
	return out
}

type repoBranchPlan struct {
	identitySlug string
	pathSlug     string
}

func buildRepoBranchPlans(allRepos []*repoInfo) map[*repoInfo]repoBranchPlan {
	plans := make(map[*repoInfo]repoBranchPlan, len(allRepos))
	inputs := make([]worktree.BranchIdentityInput, 0, len(allRepos))
	infos := make([]*repoInfo, 0, len(allRepos))
	for _, info := range allRepos {
		if info == nil || info.RepositoryID == "" {
			continue
		}
		if info.MaterializationBranchPlanReady {
			plans[info] = repoBranchPlan{
				identitySlug: info.MaterializationBranchIdentitySlug,
				pathSlug:     info.MaterializationBranchPathSlug,
			}
			continue
		}
		defaultBranch := ""
		if info.Repository != nil {
			defaultBranch = info.Repository.DefaultBranch
		}
		inputs = append(inputs, worktree.BranchIdentityInput{
			RepositoryID: info.RepositoryID, BaseBranch: info.BaseBranch, CheckoutBranch: info.CheckoutBranch,
			DefaultBranch: defaultBranch, PRNumber: info.PRNumber, Position: info.Position,
		})
		infos = append(infos, info)
	}
	for index, plan := range worktree.BuildBranchIdentityPlans(inputs) {
		plans[infos[index]] = repoBranchPlan{identitySlug: plan.IdentitySlug, pathSlug: plan.PathSlug}
	}
	return plans
}

func prepareFreshInheritedCheckoutMaterialization(allRepos []*repoInfo) {
	plans := buildRepoBranchPlans(allRepos)
	for _, info := range allRepos {
		if info == nil {
			continue
		}
		plan, ok := plans[info]
		if !ok {
			continue
		}
		info.MaterializationBranchPlanReady = true
		info.MaterializationBranchIdentitySlug = plan.identitySlug
		info.MaterializationBranchPathSlug = plan.pathSlug
		if info.InheritedCheckoutReuseOnly {
			info.CheckoutBranch = ""
			info.PRNumber = 0
		}
	}
}

// applyRepositoryConfig sets repository-related fields on the request and resolves clone URLs.
func (e *Executor) applyRepositoryConfig(req *LaunchAgentRequest, task *v1.Task, repoInfo *repoInfo, execConfig executorConfig, metadata map[string]interface{}) (map[string]interface{}, error) {
	if repoInfo.RepositoryPath != "" {
		req.UseWorktree = shouldUseWorktree(execConfig.ExecutorType)
		req.RepositoryID = repoInfo.RepositoryID
		req.TaskRepositoryID = repoInfo.TaskRepositoryID
		req.RepositoryPath = repoInfo.RepositoryPath
		req.WorkspaceRelativePath = repoInfo.WorkspaceRelativePath
		req.BaseBranch = repoInfo.BaseBranch
		req.BaseBranchFallbackPolicy = repoInfo.BaseBranchFallbackPolicy
		req.IntegrationRef = repoInfo.IntegrationRef
		req.CheckoutBranch = repoInfo.CheckoutBranch
		req.PRNumber = repoInfo.PRNumber
		req.RemoteContribution = repoInfo.RemoteContribution
		req.CheckoutOptions = repoInfo.CheckoutOptions
		req.ContributionDestination = repoInfo.ContributionDestination
		req.ComparisonTarget = repoInfo.ComparisonTarget
		req.QualifiedPRBase = repoInfo.QualifiedPRBase
		req.WorktreeBranchPrefix = repoInfo.WorktreeBranchPrefix
		req.WorktreeBranchTemplate = repoInfo.WorktreeBranchTemplate
		req.PullBeforeWorktree = repoInfo.PullBeforeWorktree
		req.RemoteSyncHandled = repoInfo.RemoteSyncHandled
		req.RefreshRepository = repoInfo.RefreshRepository
		req.RefreshRepositoryWithState = repoInfo.RefreshRepositoryWithState
		req.RemoteRefState = repoInfo.RemoteRefState
		if repoInfo.Repository != nil {
			req.DefaultBranch = repoInfo.Repository.DefaultBranch
			if req.UseWorktree {
				req.RepoName = repoInfo.Repository.Name
			} else {
				req.RepoName = worktree.SanitizeRepoDirName(repoInfo.Repository.Name)
				if req.RepoName == "" {
					req.RepoName = worktree.SanitizeRepoDirName(repoInfo.RepositoryID)
				}
			}
		}
		// Creation and environment persistence must use the same inventory key,
		// even when the primary worktree keeps an unsuffixed directory path.
		if req.UseWorktree {
			req.BranchIdentitySlug = topLevelBranchIdentitySlug(req)
		}
		// Task directory mode: place worktree inside per-task directory
		if req.UseWorktree && repoInfo.Repository != nil && repoInfo.Repository.Name != "" {
			req.TaskDirName = worktree.SemanticWorktreeName(task.Title, worktree.TaskDirSuffix(task.ID))
		}
		if repoInfo.Repository != nil && repoInfo.Repository.SetupScript != "" {
			if metadata == nil {
				metadata = make(map[string]interface{})
			}
			metadata[lifecycle.MetadataKeyRepoSetupScript] = repoInfo.Repository.SetupScript
		}
		if repoInfo.Repository != nil {
			req.CopyFiles = repoInfo.Repository.CopyFiles
		}
	}

	// Remote executors need a clone URL since the remote host has no access to the local filesystem.
	if !req.WorkspaceReuseRequired && e.capabilities != nil && e.capabilities.RequiresCloneURL(execConfig.ExecutorType) && repoInfo.Repository != nil {
		cloneURL := repositoryCloneURL(repoInfo.Repository)
		// Local Docker can bind-mount a task's checked-out source directory and
		// clone it there. RepositoryPath is authoritative for that launch even
		// when the persisted generic repository has no provider identity or
		// origin URL (as in workspace-source and E2E fixtures).
		if cloneURL == "" && execConfig.ExecutorType == string(models.ExecutorTypeLocalDocker) {
			cloneURL = dockerLocalCloneSource(repoInfo.RepositoryPath)
		}
		if cloneURL == "" {
			return metadata, ErrNoCloneURL
		}
		req.RepositoryURL = cloneURL
		// Surface the clone URL to the script engine so {{repository.clone_url}}
		// resolves in prepare scripts even when no host repo path is mounted.
		if metadata == nil {
			metadata = make(map[string]interface{})
		}
		metadata["repository_clone_url"] = cloneURL
	}

	return metadata, nil
}

// dockerLocalCloneSource returns a host directory suitable for Docker's
// read-only bind mount. A repository path can also be a remote URL while a
// workspace-source attachment is in progress; treating a missing or non-local
// path as a local source delegates an opaque failure to Docker instead of
// returning the recoverable clone-source error.
func dockerLocalCloneSource(repositoryPath string) string {
	source := strings.TrimSpace(repositoryPath)
	if source == "" {
		return ""
	}
	info, err := os.Stat(source)
	if err != nil || !info.IsDir() {
		return ""
	}
	return source
}

// startAgentOnExistingWorkspace handles the case where LaunchPreparedSession is called on a session
// whose workspace (agentctl) was already launched. It optionally starts just the agent subprocess.
//
// The in-memory ExecutionStore is the single source of truth here: if no execution
// exists for this session in the store, the workspace is gone (or was never
// created in this process — e.g. after restart) and the caller must take the full
// re-launch path. Pre-refactor this also consulted session.AgentExecutionID and
// reconciled DB drift; that's now structurally impossible because executors_running
// is owned by the lifecycle manager and writes are atomic with executionStore.Add.
func (e *Executor) startAgentOnExistingWorkspace(ctx context.Context, task *v1.Task, session *models.TaskSession, prompt string, startAgent bool, mcpMode string, env map[string]string, turnIDs ...string) (*TaskExecution, error) {
	request := &LaunchAgentRequest{
		TaskID:      task.ID,
		OwnerUserID: e.managedRuntimeOwnerUserID(ctx, task.WorkspaceID),
		WorkspaceID: task.WorkspaceID,
		SessionID:   session.ID,
		Env:         cloneStringMap(env),
	}
	return e.startAgentOnExistingWorkspaceWithRequest(
		ctx, task, session, prompt, startAgent, mcpMode, request, nil, nil, nil, nil, nil, nil, false, session.State, turnIDs...,
	)
}

func (e *Executor) startAgentOnExistingWorkspaceWithRequest(
	ctx context.Context,
	task *v1.Task,
	session *models.TaskSession,
	prompt string,
	startAgent bool,
	mcpMode string,
	request *LaunchAgentRequest,
	onExecutionAdmitted func(string),
	onStartAttemptClaimed func(string),
	beforeInitialPromptDispatch func(context.Context, string, string, []v1.MessageAttachment) error,
	onInitialPromptAccepted func(string),
	onInitialPromptCompleted func(string),
	onInitialPromptFailed func(),
	refuseIfAgentRunning bool,
	expectedStartState models.TaskSessionState,
	turnIDs ...string,
) (*TaskExecution, error) {
	executionID, err := e.agentManager.GetExecutionIDForSession(ctx, session.ID)
	if err != nil || executionID == "" {
		// No execution exists in memory (e.g. backend restarted since workspace was prepared).
		// Return ErrStaleExecution so the caller falls through to the full LaunchAgent path,
		// which creates a complete execution with agent commands, worktree, and all required
		// configuration. The lifecycle manager will overwrite any pre-existing executors_running
		// row when it runs persistExecutorRunning, so we don't pre-clean here.
		e.logger.Info("no in-memory execution for session, falling through to full re-launch",
			zap.String("session_id", session.ID))
		return nil, ErrStaleExecution
	}

	if !startAgent {
		// Workspace already launched, nothing else to do
		now := time.Now().UTC()
		return &TaskExecution{
			TaskID:           task.ID,
			AgentExecutionID: executionID,
			AgentProfileID:   session.AgentProfileID,
			StartedAt:        session.StartedAt,
			SessionState:     v1.TaskSessionState(session.State),
			LastUpdate:       now,
			SessionID:        session.ID,
		}, nil
	}
	running, runningErr := e.repo.GetExecutorRunningBySessionID(ctx, session.ID)
	if runningErr != nil && !errors.Is(runningErr, models.ErrExecutorRunningNotFound) {
		return nil, fmt.Errorf("check existing workspace runtime: %w", runningErr)
	}
	if (session.State == models.TaskSessionStateStarting || session.State == models.TaskSessionStateRunning) &&
		((running != nil && executorRunningStatusMayOwnAgent(running.Status)) || e.agentManager.IsAgentRunningForSession(ctx, session.ID)) {
		return nil, ErrExecutionAlreadyRunning
	}
	if refuseIfAgentRunning && e.executorHasActiveAgent(ctx, session, running) {
		return nil, ErrExecutionAlreadyRunning
	}
	if request.CausingRunID == "" {
		if err := e.prepareWorkspacePrompt(ctx, session, executionID, prompt, request, turnIDs); err != nil {
			return nil, err
		}
	}

	// Workspace-only helpers need full launch promotion before profile
	// credentials are resolved or staged on the existing execution.
	if !e.agentManager.IsAgentCommandConfigured(executionID) {
		return nil, ErrAgentCommandMissing
	}
	if err := e.configureExistingWorkspace(ctx, task, session, executionID, mcpMode, request); err != nil {
		return nil, err
	}

	if request.CausingRunID == "" {
		if err := admitPreparedWorkspacePrompt(ctx, executionID, prompt, request); err != nil {
			return nil, err
		}
	}
	if request.CausingRunID == "" && len(request.Attachments) > 0 {
		binder, ok := e.agentManager.(interface {
			BindInitialPromptInput(context.Context, string, string, []v1.MessageAttachment) error
		})
		if !ok {
			return nil, errors.New("agent manager cannot bind initial prompt attachments")
		}
		if err := binder.BindInitialPromptInput(ctx, executionID, prompt, request.Attachments); err != nil {
			return nil, fmt.Errorf("bind initial prompt attachments: %w", err)
		}
	}
	// Transition session to STARTING
	expectedState := expectedStartState
	now := time.Now().UTC()
	session.State = models.TaskSessionStateStarting
	session.ErrorMessage = ""
	session.UpdatedAt = now
	startAttemptID := claimAgentStartAttempt(session)
	if err := e.updateSessionStarting(ctx, task.ID, session, expectedState, true); err != nil {
		if errors.Is(err, errSessionAdvancedToRunning) {
			return nil, fmt.Errorf("%w: %w", ErrExecutionAlreadyRunning, err)
		}
		e.logger.Error("failed to update session state for agent start",
			zap.String("session_id", session.ID),
			zap.Error(err))
		return nil, err
	}
	if onStartAttemptClaimed != nil {
		onStartAttemptClaimed(startAttemptID)
	}
	if request.CausingRunID != "" {
		if err := e.prepareWorkspacePrompt(ctx, session, executionID, prompt, request, turnIDs); err != nil {
			return nil, err
		}
		if err := admitPreparedWorkspacePrompt(ctx, executionID, prompt, request); err != nil {
			return nil, err
		}
	}
	if prompt != "" || len(request.Attachments) > 0 {
		if err := e.registerInitialPromptCallbacks(
			executionID, beforeInitialPromptDispatch,
			onInitialPromptAccepted, onInitialPromptCompleted, onInitialPromptFailed,
		); err != nil {
			return nil, fmt.Errorf("register initial prompt dispatch callbacks: %w", err)
		}
	}

	execution := &TaskExecution{
		TaskID:           task.ID,
		AgentExecutionID: executionID,
		AgentProfileID:   session.AgentProfileID,
		StartedAt:        now,
		SessionState:     v1.TaskSessionStateStarting,
		LastUpdate:       now,
		SessionID:        session.ID,
	}
	if onExecutionAdmitted != nil {
		onExecutionAdmitted(executionID)
	}

	// Start the agent process asynchronously
	e.startAgentProcessAsync(ctx, task.ID, session.ID, executionID, startAttemptID)

	e.logger.Info("agent starting on existing workspace",
		zap.String("task_id", task.ID),
		zap.String("session_id", session.ID),
		zap.String("agent_execution_id", executionID))

	return execution, nil
}

func (e *Executor) prepareWorkspacePrompt(ctx context.Context, session *models.TaskSession, executionID, prompt string, request *LaunchAgentRequest, turnIDs []string) error {
	// Only the winning start can replace a retained execution's Office prompt.
	if request.CausingRunID != "" {
		binder, ok := e.agentManager.(OfficeWakeBinder)
		if !ok {
			return errors.New("agent manager cannot bind Office wake")
		}
		if err := binder.BindOfficeWake(ctx, executionID, request.CausingRunID, request.TurnID, prompt); err != nil {
			return fmt.Errorf("bind Office wake: %w", err)
		}
	} else {
		e.setWorkspacePromptDescription(ctx, session.ID, executionID, prompt)
		if err := e.bindPromptTurnID(ctx, session.ID, executionID, turnIDs); err != nil {
			return err
		}
	}
	if request.InitialDeliverySubmissionID != "" {
		setter, ok := e.agentManager.(InitialDeliverySubmissionIDSetter)
		if !ok {
			return errors.New("agent manager cannot bind the initial delivery submission")
		}
		if err := setter.SetInitialDeliverySubmissionID(
			ctx, executionID, request.InitialDeliverySubmissionID,
		); err != nil {
			return fmt.Errorf("bind initial delivery submission: %w", err)
		}
	}
	return nil
}

func (e *Executor) setWorkspacePromptDescription(ctx context.Context, sessionID, executionID, prompt string) {
	if prompt == "" {
		return
	}
	if err := e.agentManager.SetExecutionDescription(ctx, executionID, prompt); err != nil {
		e.logger.Warn("failed to set execution description for existing workspace",
			zap.String("session_id", sessionID),
			zap.String("agent_execution_id", executionID),
			zap.Error(err))
	}
}

func admitPreparedWorkspacePrompt(ctx context.Context, executionID, prompt string, request *LaunchAgentRequest) error {
	if request.BeforeAgentStart != nil {
		if err := request.BeforeAgentStart(ctx, executionID, prompt); err != nil {
			return fmt.Errorf("admit initial prompt delivery: %w", err)
		}
	}

	return nil
}

func executorRunningStatusMayOwnAgent(status string) bool {
	switch status {
	case models.ExecutorRunningStatusStarting,
		models.ExecutorRunningStatusRunning:
		return true
	case models.ExecutorRunningStatusFailed,
		models.ExecutorRunningStatusStopped,
		models.ExecutorRunningStatusComplete,
		models.ExecutorRunningStatusPrepared,
		models.ExecutorRunningStatusReady:
		return false
	default:
		return false
	}
}

func (e *Executor) executorHasActiveAgent(
	ctx context.Context,
	session *models.TaskSession,
	running *models.ExecutorRunning,
) bool {
	if e.agentManager.IsAgentRunningForSession(ctx, session.ID) {
		return true
	}
	if running == nil {
		return false
	}
	switch running.Status {
	case models.ExecutorRunningStatusRunning:
		return true
	case models.ExecutorRunningStatusStarting:
		return session.State == models.TaskSessionStateStarting || session.State == models.TaskSessionStateRunning
	case models.ExecutorRunningStatusFailed,
		models.ExecutorRunningStatusStopped,
		models.ExecutorRunningStatusComplete,
		models.ExecutorRunningStatusPrepared,
		models.ExecutorRunningStatusReady:
		return false
	default:
		return true
	}
}

func (e *Executor) configureExistingWorkspace(
	ctx context.Context,
	task *v1.Task,
	session *models.TaskSession,
	executionID, mcpMode string,
	request *LaunchAgentRequest,
) error {
	if request == nil {
		return errors.New("existing workspace launch request is required")
	}
	if err := e.prepareExistingWorkspaceBuiltin(ctx, executionID, request.McpProfile); err != nil {
		return err
	}
	credentialReq := &LaunchAgentRequest{
		TaskID:            task.ID,
		WorkspaceID:       task.WorkspaceID,
		SessionID:         session.ID,
		TaskEnvironmentID: request.TaskEnvironmentID,
		ExecutorType:      request.ExecutorType,
		Env:               cloneStringMap(request.Env),
	}
	e.injectGitLabWorkspaceCredentials(ctx, credentialReq)
	if provider, ok := e.agentManager.(executorProfileEnvironmentProvider); ok {
		profileEnv, err := provider.ExecutorProfileEnvForSession(ctx, session.ID, credentialReq.TaskEnvironmentID)
		if err != nil {
			return fmt.Errorf("resolve executor profile environment for existing workspace: %w", err)
		}
		credentialReq.Env, err = mergeExistingWorkspaceProfileEnv(profileEnv, credentialReq.Env)
		if err != nil {
			return fmt.Errorf("compose executor profile environment for existing workspace: %w", err)
		}
	}
	// A failed delivery leaves the running workspace on its previous credential
	// snapshot, so do not continue to agent start and report refreshed state.
	if err := e.agentManager.SetExecutionEnv(ctx, executionID, credentialReq.Env); err != nil {
		return fmt.Errorf("set execution env for existing workspace: %w", err)
	}

	// If config MCP mode is needed, reconfigure the MCP server before starting the agent.
	// The workspace may have been prepared before config_mode was set on the session.
	effectiveMcpMode := mcpMode
	if effectiveMcpMode == "" && isConfigModeSession(session) {
		effectiveMcpMode = McpModeConfig
	}
	if effectiveMcpMode == "" {
		return nil
	}
	if err := e.agentManager.SetMcpMode(ctx, executionID, effectiveMcpMode); err != nil {
		e.logger.Error("failed to set MCP mode for existing workspace",
			zap.String("session_id", session.ID),
			zap.String("agent_execution_id", executionID),
			zap.String("mcp_mode", effectiveMcpMode),
			zap.Error(err))
		return fmt.Errorf("set MCP mode %q: %w", effectiveMcpMode, err)
	}
	return nil
}

type executorProfileEnvironmentProvider interface {
	ExecutorProfileEnvForSession(context.Context, string, string) (map[string]string, error)
}

func mergeExistingWorkspaceProfileEnv(profileEnv, requestEnv map[string]string) (map[string]string, error) {
	if len(profileEnv) == 0 {
		return cloneStringMap(requestEnv), nil
	}
	merged, err := gitconfigenv.Merge(profileEnv, requestEnv)
	if err != nil {
		return nil, err
	}
	return merged, nil
}

func (e *Executor) bindPromptTurnID(ctx context.Context, sessionID, executionID string, turnIDs []string) error {
	if len(turnIDs) == 0 || turnIDs[0] == "" {
		return nil
	}
	setter, ok := e.agentManager.(PromptTurnIDSetter)
	if !ok {
		return nil
	}
	turnID := turnIDs[0]
	if err := setter.SetPromptTurnID(ctx, executionID, turnID); err != nil {
		return fmt.Errorf("bind prompt turn for existing workspace: %w", err)
	}
	turn, err := e.repo.GetTurn(ctx, turnID)
	if err != nil {
		return fmt.Errorf("load prompt turn for existing workspace: %w", err)
	}
	err = BindWorkflowInvocationForTurn(ctx, e.agentManager, executionID, turn)
	var unattached *lifecycle.WorkflowEndpointUnattachedError
	if errors.As(err, &unattached) {
		return nil
	}
	return err
}

// BindWorkflowInvocationForTurn binds a workflow-stamped protected turn to a
// dedicated MCP invocation endpoint. Legacy/unrouted turns (no committed owner
// epoch) stay on the legacy attachment path.
func BindWorkflowInvocationForTurn(
	ctx context.Context,
	agentManager any,
	executionID string,
	turn *models.Turn,
) error {
	if !models.WorkflowTurnRequiresInvocationBinding(turn) {
		return nil
	}
	binder, ok := agentManager.(WorkflowInvocationSetter)
	if !ok || binder == nil {
		return errors.New("agent manager cannot bind workflow invocation endpoints")
	}
	if err := binder.SetWorkflowInvocationID(ctx, executionID, turn.ID); err != nil {
		return fmt.Errorf("bind workflow invocation for existing workspace: %w", err)
	}
	return nil
}

// captureBaseCommit retrieves the merge-base commit from agentctl and stores it
// as the base commit for the session. This allows calculating cumulative diffs
// that show all changes on the branch relative to the target branch (e.g., main).
func (e *Executor) captureBaseCommit(ctx context.Context, sessionID, executionID, envID string) {
	// Wait for agentctl to be ready before trying to get git status.
	// LaunchAgent returns before agentctl is fully ready (waits in goroutine),
	// so we need to explicitly wait here.
	if err := e.agentManager.WaitForAgentctlReady(ctx, sessionID); err != nil {
		e.logger.Warn("agentctl not ready for base commit capture",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return
	}

	clone := e.launchSSHClone(ctx, sessionID, executionID, envID)
	status, err := e.readBaseCommitStatus(ctx, sessionID)
	if err != nil {
		e.logger.Warn("failed to get git status for base commit capture",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return
	}
	// GetGitStatus returns (nil, nil) when the execution or agentctl client
	// has been torn down (e.g. the task was deleted between LaunchAgent and
	// this async capture). Skip silently — there's nothing to record.
	if status == nil {
		return
	}
	e.seedSSHCloneBranch(ctx, clone, status)
	legacySuccessfulStatus := status.StatusState == "" && !status.FilesComplete && status.DetailState == ""
	completeStatus := status.StatusState == "ready" && status.FilesComplete && status.DetailState == "ready"
	if !status.Success || (!legacySuccessfulStatus && !completeStatus) {
		e.logger.Debug("incomplete Git status cannot establish a session base commit",
			zap.String("session_id", sessionID),
			zap.String("status_state", status.StatusState),
			zap.String("detail_state", status.DetailState))
		return
	}

	// Prefer BaseCommit (merge-base with target branch) over HeadCommit.
	// BaseCommit gives us the common ancestor with main/origin, which is correct
	// for showing all changes on the feature branch. HeadCommit would only show
	// changes made after the session started, missing commits already on the branch.
	baseCommit := status.BaseCommit
	if baseCommit == "" {
		// Fallback to HeadCommit if no merge-base is available (e.g., detached HEAD)
		baseCommit = status.HeadCommit
	}
	if baseCommit == "" {
		e.logger.Debug("no base commit available for capture",
			zap.String("session_id", sessionID))
		return
	}

	// Update the session's base commit in the database
	if err := e.repo.UpdateTaskSessionBaseCommit(ctx, sessionID, baseCommit); err != nil {
		e.logger.Warn("failed to update session base commit",
			zap.String("session_id", sessionID),
			zap.String("base_commit", baseCommit),
			zap.Error(err))
		return
	}

	e.logger.Info("captured base commit for session",
		zap.String("session_id", sessionID),
		zap.String("base_commit", baseCommit),
		zap.String("head_commit", status.HeadCommit))
}

// injectHandoverIfNeeded prepends session handover context to the prompt when the task
// already has previous sessions. The context includes the session count and the task plan
// (if one exists) so the new agent avoids repeating already-completed work.
func (e *Executor) injectHandoverIfNeeded(ctx context.Context, taskID, currentSessionID, prompt string) string {
	sessions, err := e.repo.ListTaskSessions(ctx, taskID)
	if err != nil {
		e.logger.Warn("failed to list sessions for handover context",
			zap.String("task_id", taskID),
			zap.Error(err))
		return prompt
	}

	// Count previous sessions (exclude the current one being launched).
	var previousCount int
	for _, s := range sessions {
		if s.ID != currentSessionID {
			previousCount++
		}
	}
	if previousCount == 0 {
		return prompt
	}

	// Build the plan section if a plan exists. The composed document is the
	// content verbatim (this site does not trim it); containment runs before
	// the reducer so the reducer's guarantees hold over the contained text.
	var planSection string
	logFields := []zap.Field{
		zap.String("task_id", taskID),
		zap.String("session_id", currentSessionID),
		zap.Int("previous_sessions", previousCount),
	}
	plan, err := e.repo.GetTaskPlan(ctx, taskID)
	if err == nil && plan != nil {
		composed := planinjection.ContainTags(plan.Content)
		reducedPlan, reduced, omitted := planinjection.Reduce(composed, planinjection.HandoverBudget)
		if reducedPlan != "" {
			planSection = fmt.Sprintf("\nThe task has an implementation plan:\n\n%s\n", reducedPlan)
		}
		if reduced {
			logFields = append(logFields,
				zap.String("site", "handover"),
				zap.Int("plan_input_bytes", len(composed)),
				zap.Int("plan_output_bytes", len(reducedPlan)),
				zap.Int("plan_sections_omitted", omitted),
			)
		}
	}

	e.logger.Info("injecting session handover context", logFields...)

	return sysprompt.InjectSessionHandover(previousCount, planSection, prompt)
}

// computeWorkspacePath derives the env's workspace_path from the launch
// request and response. The value must mirror the agent process cwd
// (cfg.WorkDir set from execution.WorkspacePath in utility.go) so that ACP
// session/load on cold start finds the jsonl saved under the same
// sanitized-cwd folder on hot start. Collapsing single-repo worktree paths
// to the task root via filepath.Dir would diverge hot vs cold cwd and break
// resume with -32002 Resource not found.
//
// resp.WorkspacePath is the lifecycle execution's actual working directory and
// is therefore authoritative. WorktreePath remains a compatibility fallback
// for lifecycle responses that only expose the preparer's legacy metadata.
func computeWorkspacePath(req *LaunchAgentRequest, resp *LaunchAgentResponse) string {
	if resp.WorkspacePath != "" {
		return resp.WorkspacePath
	}
	if resp.WorktreePath != "" {
		return resp.WorktreePath
	}
	return req.RepositoryPath
}

// persistTaskEnvironment creates or updates the task environment record after a successful launch.
// It also links the session to the environment via TaskEnvironmentID. For
// multi-repo launches it additionally writes one TaskEnvironmentRepo row per repo.
//
// Serialised per-task: concurrent launches for the same task previously raced
// here (each saw existingEnv == nil, each created a new row, both succeeded
// before the unique index existed). Hold the per-task lock and re-fetch the
// existing env inside the critical section so siblings reuse the row the
// first one persisted.
func (e *Executor) persistTaskEnvironment(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	existingEnv *models.TaskEnvironment,
	req *LaunchAgentRequest,
	resp *LaunchAgentResponse,
	execCfg executorConfig,
) error {
	mu := e.taskEnvLock(taskID)
	mu.Lock()
	defer mu.Unlock()

	// Re-fetch under the lock — a sibling launch for the same task may have
	// just created or rebound the env and released the lock. The launch-local
	// snapshot remains useful for detecting a stale writer, but never becomes
	// the source of truth for the update.
	launchEnvID, launchEnvExecutorType := "", ""
	launchHadEnvironment := existingEnv != nil
	launchOwnedMaterialization := existingEnv != nil &&
		existingEnv.Status == models.TaskEnvironmentStatusCreating && existingEnv.MaterializationSessionID == session.ID
	if existingEnv != nil {
		launchEnvID = existingEnv.ID
		launchEnvExecutorType = existingEnv.ExecutorType
	}
	fresh, err := e.repo.GetTaskEnvironmentByTaskID(ctx, taskID)
	if err != nil {
		return fmt.Errorf("load task environment before persistence: %w", err)
	}
	if fresh != nil {
		if launchHadEnvironment && (fresh.ID != launchEnvID || (launchEnvExecutorType != "" && fresh.ExecutorType != launchEnvExecutorType)) {
			return fmt.Errorf("%w: task environment changed while launch was in progress", models.ErrWorkspaceReuseUnsafe)
		}
		if !launchHadEnvironment && fresh.ExecutorType != "" && fresh.ExecutorType != req.ExecutorType {
			return fmt.Errorf("%w: task environment was claimed by executor %q before this launch completed", models.ErrWorkspaceReuseUnsafe, fresh.ExecutorType)
		}
		if launchOwnedMaterialization &&
			(fresh.Status != models.TaskEnvironmentStatusCreating || fresh.MaterializationSessionID != session.ID) {
			return fmt.Errorf("%w: task environment materialization passed to another session during this launch", models.ErrWorkspaceReuseUnsafe)
		}
		existingEnv = fresh
	}

	workspacePath := computeWorkspacePath(req, resp)

	if existingEnv != nil {
		materializationSessionID := existingEnv.MaterializationSessionID
		isInitialMaterializer := existingEnv.Status == models.TaskEnvironmentStatusCreating && materializationSessionID == session.ID
		// A session attaching to an environment owned by a *different* task is a
		// guest: office inherit_parent / shared_group bind every member session
		// to one canonical environment (see handoff_inheritance.go), and the
		// members share the owner's worktree rather than owning any
		// task_environment_repos rows of their own. The owner already
		// materialized (or will materialize) that inventory, so a guest must not
		// rewrite the owner's repo rows or re-evaluate its ready status. Doing so
		// on resume tripped "ready status requires repository inventory": the
		// guest's request carries no repo specs (repos empty) and, when the
		// owner's canonical inventory is empty, the repo-backed guard below failed
		// a resume the guest has no authority to fix. The one exception is a guest
		// session elected to materialize a still-CREATING canonical environment
		// (shared_group), which must run the normal finalize path below.
		if existingEnv.TaskID != "" && existingEnv.TaskID != taskID && !isInitialMaterializer {
			// A parent can start without a worktree and later admit an inherited
			// sessionless subtask that materializes the first worktree. Preserve the
			// request's stable task-root identity on the shared environment so
			// cleanup validates the physical root against its ownership marker.
			if existingEnv.TaskDirName == "" && req.UseWorktree && req.TaskDirName != "" {
				if _, ok := e.repo.(taskEnvironmentTaskDirNameStamper); ok {
					if err := e.claimSharedTaskEnvironmentTaskDirName(ctx, existingEnv, req); err != nil {
						return err
					}
				} else {
					existingEnv.TaskDirName = req.TaskDirName
					if err := e.repo.UpdateTaskEnvironment(ctx, existingEnv); err != nil {
						return fmt.Errorf("persist shared task directory name: %w", err)
					}
				}
			}
			bindSessionToTaskEnvironment(session, existingEnv)
			return nil
		}
		previousStatus := existingEnv.Status
		previousMaterializationSessionID := existingEnv.MaterializationSessionID
		repos := environmentReposForLaunch(req, resp)
		// agent_execution_id is no longer stored on task_environments — the column
		// is being dropped (executors_running is the single source of truth).
		// Status, workspace, and container fields are still env-row-owned; the
		// physical worktree lives on task_environment_repos. Status is decided
		// per branch below rather than forced here: the initial materializer
		// always transitions to ready (its inventory publishes atomically in
		// the same call), but a non-materializing sibling must not force ready
		// onto an environment whose canonical inventory turned out empty for a
		// repo-backed task — that permanently bricks reuse (see
		// validateReuseEnvironmentInventory).
		// Refresh workspace + container/sandbox fields. The original update
		// branch only touched AgentExecutionID/Status, so envs created with
		// empty paths (e.g. before the worktree resolved) stayed permanently
		// broken. Sandbox ID gets refreshed too in case a fallback created a
		// new sprite.
		executorTransition := existingEnv.ExecutorType != "" && existingEnv.ExecutorType != req.ExecutorType
		if executorTransition {
			// Rebind the one durable environment row only after the target
			// executor has launched successfully. Clear backend-specific handles
			// before applying response values so a local launch cannot later
			// project an old container, sprite, or worktree runtime as current.
			existingEnv.ExecutorType = req.ExecutorType
			existingEnv.ExecutorID = execCfg.ExecutorID
			existingEnv.ExecutorProfileID = session.ExecutorProfileID
			existingEnv.WorkspacePath = workspacePath
			existingEnv.ContainerID = ""
			existingEnv.ContainerBootstrapNonceSecretID = ""
			existingEnv.ContainerControlAuthTokenSecretID = ""
			existingEnv.SpritesTokenSecretID = ""
			existingEnv.SandboxID = ""
		} else if workspacePath != "" {
			existingEnv.WorkspacePath = workspacePath
		}
		if resp.ContainerID != "" {
			existingEnv.ContainerID = resp.ContainerID
		}
		if bootstrapSecretID := extractContainerBootstrapNonceSecretID(resp.Metadata); bootstrapSecretID != "" {
			existingEnv.ContainerBootstrapNonceSecretID = bootstrapSecretID
		}
		if controlSecretID := extractContainerControlAuthTokenSecretID(resp.Metadata); controlSecretID != "" {
			existingEnv.ContainerControlAuthTokenSecretID = controlSecretID
		}
		if sandboxID := extractSandboxID(resp.Metadata); sandboxID != "" {
			if existingEnv.SandboxID != sandboxID || existingEnv.SpritesTokenSecretID == "" {
				if req.ExecutorType == string(models.ExecutorTypeSprites) {
					existingEnv.SpritesTokenSecretID = extractSpritesTokenSecretID(resp.Metadata)
				} else {
					existingEnv.SpritesTokenSecretID = ""
				}
			}
			existingEnv.SandboxID = sandboxID
		}
		// Refresh TaskDirName when the request carries a new value — covers
		// resume-after-failure where the original env row was stamped with an
		// empty task_dir_name and the resume regenerates it.
		if req.TaskDirName != "" {
			existingEnv.TaskDirName = req.TaskDirName
		}
		if isInitialMaterializer {
			// The initial materializer must publish its full repository inventory
			// in the same transaction as the ready transition. Otherwise a sibling
			// can bind to a ready environment whose canonical rows are incomplete.
			if finalizer, ok := e.repo.(taskEnvironmentMaterializationFinalizer); ok {
				existingEnv.Status = models.TaskEnvironmentStatusReady
				existingEnv.MaterializationSessionID = ""
				if err := finalizer.FinalizeTaskEnvironmentMaterialization(ctx, existingEnv, repos, materializationSessionID); err != nil {
					existingEnv.Status = previousStatus
					existingEnv.MaterializationSessionID = previousMaterializationSessionID
					e.logger.Warn("failed to finalize task environment materialization",
						zap.String("task_id", taskID), zap.String("env_id", existingEnv.ID), zap.Error(err))
					return fmt.Errorf("finalize task environment materialization: %w", err)
				}
				bindSessionToTaskEnvironment(session, existingEnv)
				e.selfHealTaskRepositoryBaseBranches(ctx, taskID, req, resp)
				return nil
			}
		}
		// Persist per-repo rows for launches that didn't have them yet *before*
		// the environment can be marked ready below. The environment-repository
		// rows are the only physical-worktree record, so single-repo launches
		// write one row here too. Ordering matters: writing status=ready first
		// and these rows second leaves a window where a crash or a concurrent
		// reader observes a ready environment with an empty inventory for a
		// repo-backed task — exactly the state the guards elsewhere in this PR
		// exist to prevent (see validateReuseEnvironmentInventory).
		repoBacked := e.taskIsRepoBacked(ctx, taskID)
		// A sibling can finish while the initial materializer still owns a
		// CREATING environment. In that case the owner remains responsible for
		// publishing (or failing) the inventory, so leave the claim untouched
		// instead of turning the sibling's empty result into a launch error. Once
		// the claim is no longer CREATING, an empty repo-backed inventory is a
		// persistence failure and must fail the launch rather than publish an
		// unusable READY/STOPPED environment.
		if len(repos) == 0 && len(existingEnv.Repos) == 0 && repoBacked && previousStatus != models.TaskEnvironmentStatusCreating {
			existingEnv.Status = previousStatus
			existingEnv.MaterializationSessionID = previousMaterializationSessionID
			return fmt.Errorf("persist task environment: ready status requires repository inventory")
		}
		// A non-materializing sibling only advances the environment to ready
		// when inventory is present: already recorded before this launch,
		// about to be written by this launch, or not required because the
		// task has no configured repositories at all. A launch whose prepare
		// step failed produces an empty repos slice here — leaving the
		// environment's existing status untouched (it can only already be
		// ready or stopped by the time this branch runs) keeps that launch
		// from bricking future reuse instead of silently corrupting the row.
		if len(repos) > 0 || len(existingEnv.Repos) > 0 || !repoBacked {
			existingEnv.Status = models.TaskEnvironmentStatusReady
		}
		if req.WorkspaceLayout != "" {
			existingEnv.WorkspaceLayout = req.WorkspaceLayout
		}
		existingEnv.MaterializationSessionID = ""
		if persister, ok := e.repo.(taskEnvironmentTransitionPersister); ok {
			if err := persister.PersistTaskEnvironmentTransition(ctx, existingEnv, repos, executorTransition); err != nil {
				existingEnv.Status = previousStatus
				existingEnv.MaterializationSessionID = previousMaterializationSessionID
				return fmt.Errorf("persist task environment transition: %w", err)
			}
		} else {
			if err := e.persistTaskEnvironmentReposForTransition(ctx, existingEnv.ID, repos, executorTransition); err != nil {
				existingEnv.Status = previousStatus
				existingEnv.MaterializationSessionID = previousMaterializationSessionID
				return err
			}
			if err := e.repo.UpdateTaskEnvironment(ctx, existingEnv); err != nil {
				existingEnv.Status = previousStatus
				existingEnv.MaterializationSessionID = previousMaterializationSessionID
				e.logger.Warn("failed to update task environment",
					zap.String("task_id", taskID),
					zap.String("env_id", existingEnv.ID),
					zap.Error(err))
				return fmt.Errorf("update task environment: %w", err)
			}
		}
		bindSessionToTaskEnvironment(session, existingEnv)
		e.selfHealTaskRepositoryBaseBranches(ctx, taskID, req, resp)
		return nil
	}

	env := &models.TaskEnvironment{
		ID:                session.TaskEnvironmentID,
		TaskID:            taskID,
		ExecutorType:      req.ExecutorType,
		ExecutorID:        execCfg.ExecutorID,
		ExecutorProfileID: session.ExecutorProfileID,
		// AgentExecutionID is intentionally not set here — see executors_running
		// for the active execution per session.
		Status:                            models.TaskEnvironmentStatusReady,
		WorkspacePath:                     workspacePath,
		ContainerID:                       resp.ContainerID,
		ContainerBootstrapNonceSecretID:   extractContainerBootstrapNonceSecretID(resp.Metadata),
		ContainerControlAuthTokenSecretID: extractContainerControlAuthTokenSecretID(resp.Metadata),
		SpritesTokenSecretID:              extractSpritesTokenSecretID(resp.Metadata),
		TaskDirName:                       req.TaskDirName,
		WorkspaceLayout:                   req.WorkspaceLayout,
		SandboxID:                         extractSandboxID(resp.Metadata),
	}
	// Embed per-repo rows in the same create transaction. Single-repo
	// launches produce one row so the worktree identity is always recorded.
	env.Repos = environmentReposForLaunch(req, resp)
	if err := e.repo.CreateTaskEnvironment(ctx, env); err != nil {
		e.logger.Warn("failed to create task environment",
			zap.String("task_id", taskID),
			zap.Error(err))
		return fmt.Errorf("create task environment: %w", err)
	}
	bindSessionToTaskEnvironment(session, env)
	e.selfHealTaskRepositoryBaseBranches(ctx, taskID, req, resp)
	return nil
}

// taskIsRepoBacked reports whether a task has any configured repositories.
// Fails closed on a read error (treats the task as repo-backed) so a
// transient failure cannot mask the ready-with-empty-inventory bug the
// persistTaskEnvironment status guard exists to prevent.
func (e *Executor) taskIsRepoBacked(ctx context.Context, taskID string) bool {
	if e.repo == nil {
		return false
	}
	repos, err := e.repo.ListTaskRepositories(ctx, taskID)
	if err != nil {
		e.logger.Warn("failed to check task repositories for environment ready-status guard",
			zap.String("task_id", taskID), zap.Error(err))
		return true
	}
	return len(repos) > 0
}

func (e *Executor) selfHealTaskRepositoryBaseBranches(
	ctx context.Context,
	taskID string,
	req *LaunchAgentRequest,
	resp *LaunchAgentResponse,
) {
	if e.taskRepositoryBaseBranchUpdater == nil || req == nil || resp == nil {
		return
	}
	if len(resp.Worktrees) > 0 {
		for _, result := range resp.Worktrees {
			e.persistRecoveredBaseBranch(ctx, taskID, result.TaskRepositoryID, result.RequestedBaseBranch, result.BaseBranch, result.BaseBranchFallbackWarning)
		}
		return
	}
	e.persistRecoveredBaseBranch(ctx, taskID, req.TaskRepositoryID, resp.RequestedBaseBranch, resp.BaseBranch, resp.BaseBranchFallbackWarning)
}

func (e *Executor) persistRecoveredBaseBranch(
	ctx context.Context,
	taskID, taskRepositoryID, requestedBranch, resolvedBranch, warning string,
) {
	if strings.TrimSpace(warning) == "" || taskRepositoryID == "" || resolvedBranch == "" || resolvedBranch == requestedBranch {
		return
	}
	if err := e.taskRepositoryBaseBranchUpdater.UpdateTaskRepositoryBaseBranch(ctx, taskID, taskRepositoryID, resolvedBranch); err != nil {
		e.logger.Warn("failed to persist recovered task repository base branch",
			zap.String("task_id", taskID),
			zap.String("task_repository_id", taskRepositoryID),
			zap.String("base_branch", resolvedBranch),
			zap.Error(err))
	}
}

// environmentReposForLaunch returns the environment-repository rows for a
// launch: one per multi-repo worktree result, or a single repository inventory
// row. Rows without a WorktreeID describe a repository slot only; the worktree
// store excludes them from physical checkout operations.
func environmentReposForLaunch(req *LaunchAgentRequest, resp *LaunchAgentResponse) []*models.TaskEnvironmentRepo {
	if len(resp.Worktrees) > 0 {
		repos := buildTaskEnvironmentRepos(resp.Worktrees)
		for _, repo := range repos {
			for _, spec := range req.Repositories {
				if spec.RepositoryID == "" || spec.RepositoryID != repo.RepositoryID || launchRepoBranchIdentitySlug(spec) != repo.BranchSlug {
					continue
				}
				repo.WorkspaceRelativePath = spec.WorkspaceRelativePath
				break
			}
		}
		return repos
	}
	// Clone-based remote executors materialize all repositories inside one
	// task workspace, so they have no host worktree result to project here.
	// Still record every repository/branch slot before the environment becomes
	// reusable; otherwise the next attach-only launch correctly rejects the
	// partial inventory.
	if len(req.Repositories) > 0 {
		repos := make([]*models.TaskEnvironmentRepo, 0, len(req.Repositories))
		for position, spec := range req.Repositories {
			if spec.RepositoryID == "" {
				continue
			}
			repos = append(repos, &models.TaskEnvironmentRepo{
				RepositoryID:          spec.RepositoryID,
				BranchSlug:            launchRepoBranchIdentitySlug(spec),
				WorkspaceRelativePath: spec.WorkspaceRelativePath,
				// Remote clone launches only report an environment-level workspace
				// handle when they have no per-repository result. Do not invent a
				// path or branch for every repository from that shared handle: it
				// is not a canonical repository projection and could point a later
				// attach at the wrong checkout.
				Position: position,
			})
		}
		return repos
	}
	if req.RepositoryID == "" {
		return nil
	}
	branchSlug := req.BranchIdentitySlug
	if branchSlug == "" {
		branchSlug = req.BranchSlug
	}
	if branchSlug == "" {
		branchSlug = topLevelBranchIdentitySlug(req)
	}
	worktreeID, worktreePath, worktreeBranch := "", "", ""
	worktreeBranchOwner, worktreeIntegrationRef := "", ""
	worktreeSourceClonePath, worktreeSourceCommonDir := "", ""
	if resp.WorktreeID != "" {
		worktreeID = resp.WorktreeID
		worktreePath = resp.WorktreePath
		worktreeBranch = resp.WorktreeBranch
		worktreeBranchOwner = resp.WorktreeBranchOwner
		worktreeIntegrationRef = resp.WorktreeIntegrationRef
		if resp.PrepareResult != nil && resp.PrepareResult.MainRepoGitDir != "" {
			worktreeSourceCommonDir = resp.PrepareResult.MainRepoGitDir
			worktreeSourceClonePath = filepath.Dir(worktreeSourceCommonDir)
		}
	}
	return []*models.TaskEnvironmentRepo{{
		RepositoryID: req.RepositoryID,
		BranchSlug:   worktree.SanitizeBranchSlug(branchSlug),
		// A launch without a concrete worktree still needs an inventory row
		// for reuse validation. It is not a physical worktree, so do not copy
		// the environment-level workspace path (which may be the host's seed
		// checkout) into the physical-worktree fields.
		WorktreeID:              worktreeID,
		WorktreePath:            worktreePath,
		WorktreeBranch:          worktreeBranch,
		WorktreeBranchOwner:     worktreeBranchOwner,
		WorktreeIntegrationRef:  worktreeIntegrationRef,
		WorktreeSourceClonePath: worktreeSourceClonePath,
		WorktreeSourceCommonDir: worktreeSourceCommonDir,
		Position:                0,
		WorkspaceRelativePath:   req.WorkspaceRelativePath,
	}}
}

// buildTaskEnvironmentRepos converts per-repo worktree results into env-repo rows.
// TaskEnvironmentID is left blank — it is set by the env Create transaction.
func buildTaskEnvironmentRepos(worktrees []RepoWorktreeResult) []*models.TaskEnvironmentRepo {
	out := make([]*models.TaskEnvironmentRepo, 0, len(worktrees))
	for i, w := range worktrees {
		sourceClonePath := ""
		if w.MainRepoGitDir != "" {
			sourceClonePath = filepath.Dir(w.MainRepoGitDir)
		}
		out = append(out, &models.TaskEnvironmentRepo{
			RepositoryID:            w.RepositoryID,
			BranchSlug:              w.BranchSlug,
			WorktreeID:              w.WorktreeID,
			WorktreePath:            w.WorktreePath,
			WorktreeBranch:          w.WorktreeBranch,
			WorktreeBranchOwner:     w.WorktreeBranchOwner,
			WorktreeIntegrationRef:  w.WorktreeIntegrationRef,
			WorktreeSourceClonePath: sourceClonePath,
			WorktreeSourceCommonDir: w.MainRepoGitDir,
			Position:                i,
			ErrorMessage:            w.ErrorMessage,
			WorkspaceRelativePath:   w.WorkspaceRelativePath,
		})
	}
	return out
}

// persistTaskEnvironmentRepos upserts per-repo rows under an existing env id.
// Used when an existing environment is reused (resume / re-launch on the same
// task), including cases where stale or legacy rows need the successful launch
// result written back for the next handoff.
func (e *Executor) persistTaskEnvironmentRepos(ctx context.Context, envID string, repos []*models.TaskEnvironmentRepo) error {
	return e.persistTaskEnvironmentReposForTransition(ctx, envID, repos, false)
}

func (e *Executor) persistTaskEnvironmentReposForTransition(ctx context.Context, envID string, repos []*models.TaskEnvironmentRepo, replacePhysical bool) error {
	if envID == "" || (!replacePhysical && len(repos) == 0) {
		return nil
	}
	existing, err := e.repo.ListTaskEnvironmentRepos(ctx, envID)
	if err != nil {
		e.logger.Warn("failed to list existing task_environment_repos before insert",
			zap.String("env_id", envID),
			zap.Error(err))
		return fmt.Errorf("list task environment repositories: %w", err)
	}
	byKey, legacyFlatByRepo := indexTaskEnvironmentRepos(existing)
	matched := make(map[string]struct{}, len(repos))
	for position, w := range repos {
		if err := e.persistOneTaskEnvironmentRepoTransition(
			ctx, envID, w, position, replacePhysical, byKey, legacyFlatByRepo, matched,
		); err != nil {
			return err
		}
	}
	if !replacePhysical {
		return nil
	}
	return e.tombstoneOmittedTaskEnvironmentRepos(ctx, existing, matched)
}

func indexTaskEnvironmentRepos(rows []*models.TaskEnvironmentRepo) (map[string]*models.TaskEnvironmentRepo, map[string]*models.TaskEnvironmentRepo) {
	byKey := make(map[string]*models.TaskEnvironmentRepo, len(rows))
	legacyFlatByRepo := make(map[string]*models.TaskEnvironmentRepo)
	for _, row := range rows {
		if row == nil {
			continue
		}
		byKey[row.RepositoryID+"\x00"+row.BranchSlug] = row
		if row.RepositoryID != "" && row.BranchSlug == "" {
			legacyFlatByRepo[row.RepositoryID] = row
		}
	}
	return byKey, legacyFlatByRepo
}

func (e *Executor) persistOneTaskEnvironmentRepoTransition(
	ctx context.Context,
	envID string,
	w *models.TaskEnvironmentRepo,
	position int,
	replacePhysical bool,
	byKey map[string]*models.TaskEnvironmentRepo,
	legacyFlatByRepo map[string]*models.TaskEnvironmentRepo,
	matched map[string]struct{},
) error {
	if w == nil || w.RepositoryID == "" {
		return nil
	}
	key := w.RepositoryID + "\x00" + w.BranchSlug
	row := byKey[key]
	if row == nil && w.BranchSlug != "" {
		row = legacyFlatByRepo[w.RepositoryID]
		if row != nil {
			delete(legacyFlatByRepo, w.RepositoryID)
			byKey[key] = row
		}
	}
	if row != nil {
		matched[row.ID] = struct{}{}
		return e.refreshTaskEnvironmentRepo(ctx, row, w, position, replacePhysical)
	}
	row = &models.TaskEnvironmentRepo{
		TaskEnvironmentID:       envID,
		RepositoryID:            w.RepositoryID,
		BranchSlug:              w.BranchSlug,
		WorktreeID:              w.WorktreeID,
		WorktreePath:            w.WorktreePath,
		WorktreeBranch:          w.WorktreeBranch,
		WorktreeBranchOwner:     w.WorktreeBranchOwner,
		WorktreeIntegrationRef:  w.WorktreeIntegrationRef,
		WorktreeSourceClonePath: w.WorktreeSourceClonePath,
		WorktreeSourceCommonDir: w.WorktreeSourceCommonDir,
		Position:                position,
		ErrorMessage:            w.ErrorMessage,
		WorkspaceRelativePath:   w.WorkspaceRelativePath,
	}
	if createErr := e.repo.CreateTaskEnvironmentRepo(ctx, row); createErr != nil {
		e.logger.Warn("failed to persist task environment repo",
			zap.String("env_id", envID),
			zap.String("repository_id", w.RepositoryID),
			zap.Error(createErr))
		return fmt.Errorf("persist task environment repository %q: %w", w.RepositoryID, createErr)
	}
	return nil
}

func (e *Executor) tombstoneOmittedTaskEnvironmentRepos(
	ctx context.Context,
	existing []*models.TaskEnvironmentRepo,
	matched map[string]struct{},
) error {
	deletedAt := time.Now().UTC()
	for _, row := range existing {
		if row == nil || row.DeletedAt != nil || row.Status == taskEnvironmentRepoStatusDeleted {
			continue
		}
		if _, ok := matched[row.ID]; ok {
			continue
		}
		row.Status = taskEnvironmentRepoStatusDeleted
		row.DeletedAt = &deletedAt
		if err := e.repo.UpdateTaskEnvironmentRepo(ctx, row); err != nil {
			return fmt.Errorf("delete omitted task environment repository %q: %w", row.RepositoryID, err)
		}
	}
	return nil
}

func (e *Executor) refreshTaskEnvironmentRepo(ctx context.Context, row, w *models.TaskEnvironmentRepo, position int, replacePhysical bool) error {
	if !taskEnvironmentRepoNeedsRefresh(row, w, position, replacePhysical) &&
		(!replacePhysical || (row.Status == taskEnvironmentRepoStatusActive && row.DeletedAt == nil)) {
		return nil
	}
	row.BranchSlug = w.BranchSlug
	row.WorkspaceRelativePath = w.WorkspaceRelativePath
	// Concrete launch results populate the physical tuple together; inventory-only
	// rows have no WorktreeID and must not replace it.
	if replacePhysical || w.WorktreeID != "" {
		row.WorktreeID = w.WorktreeID
		row.WorktreePath = w.WorktreePath
		row.WorktreeBranch = w.WorktreeBranch
	}
	if w.WorktreeBranchOwner != "" || w.WorktreeID == "" {
		row.WorktreeBranchOwner = w.WorktreeBranchOwner
	}
	if w.WorktreeIntegrationRef != "" || w.WorktreeID == "" || replacePhysical {
		row.WorktreeIntegrationRef = w.WorktreeIntegrationRef
	}
	if w.WorktreeSourceClonePath != "" {
		row.WorktreeSourceClonePath = w.WorktreeSourceClonePath
		row.WorktreeSourceCommonDir = w.WorktreeSourceCommonDir
	}
	row.Position = position
	row.ErrorMessage = w.ErrorMessage
	if replacePhysical {
		// A later successful transition can recreate a slot that an earlier
		// replace-mode transition tombstoned. Reactivate the matching row so the
		// canonical inventory does not remain permanently excluded from reuse.
		row.Status = taskEnvironmentRepoStatusActive
		row.DeletedAt = nil
		row.WorktreeRecoveryHeadSHA = ""
		row.WorktreeBranchCompactedAt = nil
	}
	if err := e.repo.UpdateTaskEnvironmentRepo(ctx, row); err != nil {
		e.logger.Warn("failed to update task environment repo",
			zap.String("env_id", row.TaskEnvironmentID),
			zap.String("repository_id", row.RepositoryID),
			zap.String("branch_slug", row.BranchSlug),
			zap.Error(err))
		return fmt.Errorf("update task environment repository %q: %w", row.RepositoryID, err)
	}
	return nil
}

func taskEnvironmentRepoNeedsRefresh(row, w *models.TaskEnvironmentRepo, position int, replacePhysical bool) bool {
	return row.BranchSlug != w.BranchSlug ||
		row.WorkspaceRelativePath != w.WorkspaceRelativePath ||
		((replacePhysical || w.WorktreeID != "") &&
			(row.WorktreeID != w.WorktreeID ||
				row.WorktreePath != w.WorktreePath ||
				row.WorktreeBranch != w.WorktreeBranch)) ||
		(w.WorktreeBranchOwner != "" && row.WorktreeBranchOwner != w.WorktreeBranchOwner) ||
		((w.WorktreeIntegrationRef != "" || replacePhysical) && row.WorktreeIntegrationRef != w.WorktreeIntegrationRef) ||
		(w.WorktreeSourceClonePath != "" &&
			(row.WorktreeSourceClonePath != w.WorktreeSourceClonePath || row.WorktreeSourceCommonDir != w.WorktreeSourceCommonDir)) ||
		row.Position != position ||
		row.ErrorMessage != w.ErrorMessage
}

// extractSandboxID extracts the sandbox identifier from launch response metadata.
// For Sprites executors, this is the sprite_name.
func extractSandboxID(metadata map[string]interface{}) string {
	if metadata == nil {
		return ""
	}
	if name, ok := metadata["sprite_name"].(string); ok {
		return name
	}
	return ""
}
