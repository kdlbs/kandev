package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"golang.org/x/sync/singleflight"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/managedruntime"
	"github.com/kandev/kandev/internal/agent/remoteauth"
	"github.com/kandev/kandev/internal/agent/runtime/activity"
	"github.com/kandev/kandev/internal/agentctl/tracing"
	"github.com/kandev/kandev/internal/agentctl/types/llmproxy"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/appctx"
	"github.com/kandev/kandev/internal/common/launchwrapper"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/executors/authmode"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/worktree"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// ErrSessionWorkspaceNotReady indicates the task session exists but does not yet
// have a resolved workspace path (typically while worktree preparation is in progress).
var ErrSessionWorkspaceNotReady = errors.New("session workspace not ready")

var errWorkspaceEnvironmentCreating = errors.New("task environment is not attachable")

// ErrSessionTerminal indicates that an agent-start operation reached a terminal
// session state. Workspace-only admission deliberately does not return this
// error because retained workspace infrastructure can remain usable after the
// agent conversation ends.
var ErrSessionTerminal = errors.New("session is terminal")

type executionAdmissionPurpose uint8

const (
	executionAdmissionAgent executionAdmissionPurpose = iota
	executionAdmissionWorkspaceOnly
)

// ResolveSessionRuntime returns the runtime selected for a session without
// creating or resuming its execution. Session-scoped handlers can use this to
// reject unsupported runtimes before GetOrEnsureExecution starts resources.
func (m *Manager) ResolveSessionRuntime(ctx context.Context, sessionID string) (agentruntime.Runtime, error) {
	if sessionID == "" {
		return "", fmt.Errorf("session_id is required")
	}
	// Execution surfaces require session.exec, not mere reach. This is the
	// chokepoint every workspace-oriented handler (shell, files, ports, VS
	// Code, LSP) goes through, so gating it here covers them all rather than
	// relying on each handler to remember.
	if check := m.execAccessCheck(); check != nil {
		if err := check(ctx, sessionID); err != nil {
			return "", err
		}
	}
	if execution, exists := m.executionStore.GetBySessionID(sessionID); exists {
		return execution.RuntimeName, nil
	}
	if m.workspaceInfoProvider == nil {
		return "", fmt.Errorf("workspace info provider not configured")
	}
	info, err := m.workspaceInfoProvider.GetWorkspaceInfoForSession(ctx, "", sessionID)
	if err != nil {
		return "", fmt.Errorf("failed to resolve runtime for session %s: %w", sessionID, err)
	}
	if info == nil {
		return "", fmt.Errorf("session %s not found", sessionID)
	}
	if info.ExecutorType != "" {
		return models.ExecutorType(info.ExecutorType).Runtime(), nil
	}
	if info.RuntimeName != "" {
		return info.RuntimeName, nil
	}
	return agentruntime.RuntimeStandalone, nil
}

// GetOrEnsureExecution returns an existing execution or creates one on-demand.
// Use this for workspace-oriented operations (files, shell, inference, ports, vscode, LSP)
// that should survive backend restarts. For operations requiring a running agent
// process (prompt, cancel, mode), use GetExecutionBySessionID instead.
//
// Concurrent calls for the same sessionID are deduplicated via singleflight.
func (m *Manager) GetOrEnsureExecution(ctx context.Context, sessionID string) (*AgentExecution, error) {
	if sessionID == "" {
		return nil, fmt.Errorf("session_id is required")
	}
	// Per-user workspace scoping (opt-in auth): user-facing session surfaces
	// funnel through here; internal callers pass a ctx without an identity
	// and are unaffected.
	// Execution surfaces require session.exec, not mere reach. This is the
	// chokepoint every workspace-oriented handler (shell, files, ports, VS
	// Code, LSP) goes through, so gating it here covers them all rather than
	// relying on each handler to remember.
	if check := m.execAccessCheck(); check != nil {
		if err := check(ctx, sessionID); err != nil {
			return nil, err
		}
	}

	// Join the session operation before reading cached state so cleanup can retire it.
	// Use ensureWorkspaceExecutionLocked (not EnsureWorkspaceExecutionForSession)
	// to avoid recursing into the same singleflight slot we already hold.
	// Generic workspace access can recover running compute. Activation has its own entry points.
	ctx = agentruntime.WithPassiveSandboxAccess(ctx)
	value, err := m.doCoalescedExecution(ctx, sessionID, func(sharedCtx context.Context) (interface{}, error) {
		// Workspace access can reuse retained terminal infrastructure after admission.
		if execution, err := m.cachedWorkspaceExecution(sharedCtx, sessionID, ""); execution != nil || err != nil {
			return execution, err
		}
		return m.ensureWorkspaceExecutionLocked(sharedCtx, "", sessionID, "")
	})
	if err != nil {
		return nil, err
	}
	return value.(*AgentExecution), nil
}

// GetOrEnsureExecutionForEnvironment returns an execution for a task environment,
// creating one on-demand from the workspace info provider when needed.
//
// Important: this MUST share the session-keyed singleflight bucket with
// GetOrEnsureExecution(sessionID) and EnsureWorkspaceExecutionForSession.
// A previous version keyed by `"env:" + envID`, which let a concurrent
// session-keyed call race past it (each path observed "no execution" for its
// own key, both called createExecution, both ExecutionStore.Add, the second
// silently overwrote the bySession index, and the first execution's
// agent subprocess was orphaned). See `ErrExecutionAlreadyExistsForSession`.
func (m *Manager) GetOrEnsureExecutionForEnvironment(ctx context.Context, taskEnvironmentID string) (*AgentExecution, error) {
	if taskEnvironmentID == "" {
		return nil, fmt.Errorf("task_environment_id is required")
	}
	// Per-user scoping (opt-in auth) — before the cache short-circuit so a
	// cached execution cannot be reached by a non-owner. An environment route
	// hands the caller a shell, so it requires session.exec when that scoped
	// checker is available.
	check := m.environmentExecCheck
	if check == nil {
		check = m.environmentAccessCheck
	}
	if check != nil {
		if err := check(ctx, taskEnvironmentID); err != nil {
			return nil, err
		}
	}

	if execution, err := m.cachedWorkspaceExecutionForEnvironment(ctx, taskEnvironmentID); execution != nil || err != nil {
		return execution, err
	}

	if m.workspaceInfoProvider == nil {
		return nil, fmt.Errorf("workspace info provider not configured")
	}
	info, err := m.workspaceInfoProvider.GetWorkspaceInfoForEnvironment(ctx, taskEnvironmentID)
	if err != nil {
		return nil, fmt.Errorf("failed to get workspace info for environment %s: %w", taskEnvironmentID, err)
	}
	if info == nil {
		return nil, fmt.Errorf("task environment %s not found", taskEnvironmentID)
	}
	if info.TaskEnvironmentID == "" {
		return nil, fmt.Errorf("task environment %s has no task_environment_id", taskEnvironmentID)
	}
	if info.TaskEnvironmentID != taskEnvironmentID {
		return nil, fmt.Errorf("workspace info resolved environment %s, want %s", info.TaskEnvironmentID, taskEnvironmentID)
	}
	if err := validateWorkspaceFolderExecutor(info.ExecutorType, info.WorkspaceFolders); err != nil {
		return nil, err
	}
	m.resolveWorkspaceInfoPath(ctx, info)
	if info.WorkspacePath == "" {
		return nil, fmt.Errorf("%w: task environment %s has no workspace path yet", ErrSessionWorkspaceNotReady, taskEnvironmentID)
	}
	if err := m.validateWorkspacePreflight(ctx, info); err != nil {
		return nil, err
	}
	if info.SessionID == "" {
		return nil, fmt.Errorf("task environment %s has no task session", taskEnvironmentID)
	}
	if err := m.ensureWorkspaceSessionAdmitted(ctx, info.TaskID, info); err != nil {
		return nil, err
	}

	if info.ExecutorType == string(agentruntime.RuntimeSprites) {
		ctx = agentruntime.WithPassiveSandboxAccess(ctx)
	}

	// Share the sessionID-keyed bucket so we deduplicate against any concurrent
	// GetOrEnsureExecution(sessionID) / EnsureWorkspaceExecutionForSession for
	// the same session.
	value, err := m.doCoalescedExecution(ctx, info.SessionID, func(sharedCtx context.Context) (interface{}, error) {
		if execution, err := m.cachedWorkspaceExecution(sharedCtx, info.SessionID, taskEnvironmentID); execution != nil || err != nil {
			if err != nil {
				return nil, err
			}
			if err := m.ensureWorkspaceSessionAdmitted(sharedCtx, info.TaskID, info); err != nil {
				return nil, err
			}
			if err := m.ensureRetainedExecutionSelection(sharedCtx, execution, info); err != nil {
				return nil, err
			}
			return execution, nil
		}
		// This slot is keyed by info.SessionID, so session-keyed peers receive
		// its result. A sibling's execution that appeared after the fast path
		// must not be shared under this session's key.
		// createExecution publishes AgentctlStarting before spawning the
		// waitForAgentctlReady goroutine, so frontend gates flip out of
		// `undefined` even on this lazy-create path.
		if _, err := m.createExecution(sharedCtx, info.TaskID, info); err != nil {
			return nil, err
		}
		execution, err := m.cachedWorkspaceExecution(sharedCtx, info.SessionID, taskEnvironmentID)
		if err != nil {
			return nil, err
		}
		if execution == nil {
			return nil, fmt.Errorf("%w: workspace execution retired during creation", ErrSessionWorkspaceNotReady)
		}
		return execution, nil
	})
	if err != nil {
		return nil, err
	}
	execution := value.(*AgentExecution)
	if err := m.validateWorkspaceExecutionEnvironment(execution, taskEnvironmentID); err != nil {
		return nil, err
	}
	return execution, nil
}

// EnsureWorkspaceExecutionForSession ensures an agentctl execution exists for a specific task session.
// This is used when the frontend provides a session ID (e.g., from URL path /task/[id]/[sessionId]).
// If an execution already exists for the session, it returns it. Otherwise, it creates a new execution
// using the session's workspace configuration from the database.
//
// Concurrent calls share the sessionID-keyed singleflight bucket with workspace
// access. Restoration runs its own admission and replacement checks so it cannot
// inherit a terminal execution from a concurrent cache read.
func (m *Manager) EnsureWorkspaceExecutionForSession(ctx context.Context, taskID, sessionID string) (*AgentExecution, error) {
	return m.ensureWorkspaceExecutionForTaskEnvironmentSession(ctx, taskID, sessionID, "")
}

func (m *Manager) ensureWorkspaceExecutionForTaskEnvironmentSession(
	ctx context.Context,
	taskID, sessionID, expectedTaskEnvironmentID string,
) (*AgentExecution, error) {
	if sessionID == "" {
		return nil, fmt.Errorf("session_id is required")
	}
	if check := m.execAccessCheck(); check != nil {
		if err := check(ctx, sessionID); err != nil {
			return nil, err
		}
	}

	value, err := m.doSerializedExecution(ctx, sessionID, func(sharedCtx context.Context) (interface{}, error) {
		return m.ensureWorkspaceExecutionLocked(sharedCtx, taskID, sessionID, expectedTaskEnvironmentID)
	})
	if err != nil {
		return nil, err
	}
	return value.(*AgentExecution), nil
}

func (m *Manager) doCoalescedExecution(
	ctx context.Context,
	key string,
	operation func(context.Context) (interface{}, error),
) (interface{}, error) {
	for {
		value, err := m.submitExecutionOperation(ctx, key, operation)
		// An explicit activation may have joined a passive workspace lookup.
		if errors.Is(err, ErrSandboxPaused) && !agentruntime.IsPassiveSandboxAccess(ctx) && ctx.Err() == nil {
			continue
		}
		if _, serialized := value.(*serializedExecutionResult); !serialized || err != nil {
			return value, err
		}
	}
}

func (m *Manager) submitExecutionOperation(
	ctx context.Context,
	key string,
	operation func(context.Context) (interface{}, error),
) (interface{}, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		led := false
		result := m.ensureExecutionGroup.DoChan(coalescedExecutionKey(ctx, key), func() (interface{}, error) {
			led = true
			sharedCtx, cancel := m.coalescedExecutionContext(ctx)
			defer cancel()
			return operation(sharedCtx)
		})
		value, err := awaitCoalescedResult(ctx, result)
		var denied *callerAccessError
		if errors.As(err, &denied) && !led {
			continue
		}
		return value, err
	}
}

// callerAccessError refuses the caller whose identity an operation ran with. It
// says nothing about the callers that joined it.
type callerAccessError struct{ error }

func (e *callerAccessError) Unwrap() error { return e.error }

// coalescedExecutionKey scopes the session-keyed singleflight bucket by the
// held recovery claim's operation identity. A launch carrying a held recovery
// admission must not join a workspace-only ensure peer's slot: the peer owns
// no recovery authority and its inspection-busy failure would be inherited by
// the authorized launch through the shared result. Callers without a claim
// keep the plain session key, preserving the duplicate-execution protection
// that motivated the shared bucket.
func coalescedExecutionKey(ctx context.Context, key string) string {
	claim := worktree.RecoveryClaimFromContext(ctx)
	if claim == nil || claim.OperationID == "" {
		return key
	}
	return key + "\x00recovery-claim:" + claim.OperationID
}

func (m *Manager) coalescedExecutionContext(ctx context.Context) (context.Context, context.CancelFunc) {
	// The shared context owns caller-independent cancellation only. Runtime
	// launch phases start their own deadlines after environment resolution, and
	// setup scripts derive a separate preparation budget inside those phases.
	sharedCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	if m.stopCh == nil {
		return sharedCtx, cancel
	}
	go func() {
		select {
		case <-m.stopCh:
			cancel()
		case <-sharedCtx.Done():
		}
	}()
	return sharedCtx, cancel
}

func awaitCoalescedResult(
	ctx context.Context,
	result <-chan singleflight.Result,
) (interface{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case completed := <-result:
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if completed.Err != nil {
			return nil, completed.Err
		}
		return completed.Val, nil
	}
}

// cachedWorkspaceExecutionForEnvironment serializes cache access with session cleanup.
func (m *Manager) cachedWorkspaceExecutionForEnvironment(ctx context.Context, taskEnvironmentID string) (*AgentExecution, error) {
	candidate, exists := m.executionStore.GetByTaskEnvironmentID(taskEnvironmentID)
	if !exists {
		return nil, nil
	}
	var sessionID string
	if err := m.executionStore.WithRLock(candidate.ID, func(current *AgentExecution) {
		if current == candidate {
			sessionID = current.SessionID
		}
	}); err != nil || sessionID == "" {
		return nil, nil
	}
	if candidate.RuntimeName == agentruntime.RuntimeSprites {
		ctx = agentruntime.WithPassiveSandboxAccess(ctx)
	}
	value, err := m.doSerializedExecution(ctx, sessionID, func(sharedCtx context.Context) (interface{}, error) {
		return m.cachedWorkspaceExecution(sharedCtx, sessionID, taskEnvironmentID)
	})
	if err != nil {
		return nil, err
	}
	return value.(*AgentExecution), nil
}

// cachedWorkspaceExecution waits for retirement and validates the cached owner.
// An empty environment ID checks only the session registration and admission.
func (m *Manager) cachedWorkspaceExecution(ctx context.Context, sessionID, taskEnvironmentID string) (*AgentExecution, error) {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return nil, nil
	}
	if err := execution.remoteInstanceLifecycleMu.LockContext(ctx); err != nil {
		return nil, err
	}
	defer execution.remoteInstanceLifecycleMu.Unlock()
	if current, present := m.executionStore.GetBySessionID(sessionID); !present || current != execution {
		return nil, nil
	}
	if taskEnvironmentID != "" {
		if err := m.validateWorkspaceExecutionEnvironment(execution, taskEnvironmentID); err != nil {
			return nil, err
		}
	}
	if err := m.CheckExecutionPolicy(executionPolicyType(execution)); err != nil {
		return nil, err
	}
	if err := m.ensureCachedWorkspaceExecutionAdmitted(ctx, execution); err != nil {
		return nil, err
	}
	if err := m.checkPassiveSpriteExecution(ctx, execution); err != nil {
		return nil, err
	}
	return execution, nil
}

func (m *Manager) checkPassiveSpriteExecution(ctx context.Context, execution *AgentExecution) error {
	if execution.RuntimeName != agentruntime.RuntimeSprites || !agentruntime.IsPassiveSandboxAccess(ctx) {
		return nil
	}
	status, ok := m.readCurrentSpriteStatus(ctx, m.remoteStatusInstance(ctx, execution))
	if !ok || status.State != spriteStateRunning || status.ErrorMessage != "" {
		return ErrSandboxPaused
	}
	return nil
}

// validateWorkspaceExecutionEnvironment rejects missing or mismatched registered runtimes.
func (m *Manager) validateWorkspaceExecutionEnvironment(execution *AgentExecution, taskEnvironmentID string) error {
	if execution == nil {
		return fmt.Errorf("%w: workspace execution is unavailable", ErrSessionWorkspaceNotReady)
	}
	matches := false
	if err := m.executionStore.WithRLock(execution.ID, func(current *AgentExecution) {
		matches = current == execution && current.TaskEnvironmentID == taskEnvironmentID
	}); err != nil || !matches {
		return fmt.Errorf("%w: execution does not match the requested task environment", ErrSessionWorkspaceNotReady)
	}
	return nil
}

// workspaceExecutionStatusReusable reports whether a cached execution can host
// workspace-only work. Terminal executions must be replaced, not reused: their
// agentctl may already be stopped even though the execution remains in memory.
func (m *Manager) workspaceExecutionStatusReusable(execution *AgentExecution) bool {
	if execution == nil {
		return false
	}
	reusable := false
	if err := m.executionStore.WithRLock(execution.ID, func(current *AgentExecution) {
		switch current.Status {
		case v1.AgentStatusPending, v1.AgentStatusStarting, v1.AgentStatusRunning, v1.AgentStatusReady:
			reusable = true
		}
	}); err != nil {
		return false
	}
	return reusable
}

// ensureWorkspaceExecutionLocked runs inside the sessionID-keyed singleflight
// bucket. Callers other than EnsureWorkspaceExecutionForSession must already
// hold the singleflight slot.
func (m *Manager) ensureWorkspaceExecutionLocked(
	ctx context.Context,
	taskID, sessionID, expectedTaskEnvironmentID string,
) (*AgentExecution, error) {
	info, err := m.expectedWorkspaceInfoForSession(ctx, taskID, sessionID, expectedTaskEnvironmentID)
	if err != nil {
		return nil, err
	}
	if execution, handled, err := m.reuseWorkspaceExecution(ctx, sessionID, expectedTaskEnvironmentID); err != nil || handled {
		return execution, err
	}
	resolvedTaskID, info, err := m.workspaceInfoForExecution(ctx, taskID, sessionID, info)
	if err != nil {
		return nil, err
	}
	return m.startWorkspaceExecution(ctx, resolvedTaskID, info)
}

func (m *Manager) workspaceInfoForExecution(
	ctx context.Context,
	taskID, sessionID string,
	info *WorkspaceInfo,
) (string, *WorkspaceInfo, error) {
	if m.workspaceInfoProvider == nil {
		return "", nil, fmt.Errorf("workspace info provider not configured")
	}

	if info == nil {
		var err error
		info, err = m.workspaceInfoProvider.GetWorkspaceInfoForSession(ctx, taskID, sessionID)
		if err != nil {
			return "", nil, fmt.Errorf("failed to get workspace info for session %s: %w", sessionID, err)
		}
		if info == nil {
			return "", nil, fmt.Errorf("session %s not found", sessionID)
		}
	}
	if info.SessionID != sessionID {
		return "", nil, fmt.Errorf("workspace info does not match the requested session")
	}

	// Resolve taskID from provider when caller doesn't have it (e.g., GetOrEnsureExecution)
	if taskID == "" {
		taskID = info.TaskID
	} else if info.TaskID == "" || info.TaskID != taskID {
		return "", nil, fmt.Errorf("session %s is not owned by task %s", sessionID, taskID)
	}
	if err := validateWorkspaceFolderExecutor(info.ExecutorType, info.WorkspaceFolders); err != nil {
		return "", nil, err
	}
	m.resolveWorkspaceInfoPath(ctx, info)
	if err := m.ensureWorkspaceSessionAdmitted(ctx, taskID, info); err != nil {
		return "", nil, err
	}
	return taskID, info, nil
}

func (m *Manager) startWorkspaceExecution(ctx context.Context, taskID string, info *WorkspaceInfo) (*AgentExecution, error) {
	// Session-scoped access needs a controller owned by this exact session.
	// Another session may share the environment, but its conversation and
	// teardown ownership must not be borrowed through the workspace route.

	if info.WorkspacePath == "" {
		return nil, fmt.Errorf("%w: session %s has no workspace path yet", ErrSessionWorkspaceNotReady, info.SessionID)
	}
	if err := m.validateWorkspacePreflight(ctx, info); err != nil {
		return nil, err
	}

	m.logger.Info("creating execution for task session",
		zap.String("task_id", taskID),
		zap.String("session_id", info.SessionID),
		zap.String("workspace_path", info.WorkspacePath),
		zap.String("acp_session_id", info.ACPSessionID))

	// createExecution publishes AgentctlStarting before spawning the
	// waitForAgentctlReady goroutine, so workspace-only executions also
	// notify the frontend without racing the readiness event.
	execution, err := m.createExecution(ctx, taskID, info)
	if err != nil {
		return nil, err
	}
	m.carryLaunchEnvironmentRecordToWorkspace(ctx, execution, info.AgentExecutionID)

	// For workspace-only executions (no agent), wait for agentctl to be ready
	// then connect the workspace stream so process output can be received.
	// Note: AgentctlReady/Error events are already handled by waitForAgentctlReady
	// (started by createExecution), so this goroutine only connects the stream.
	go func() {
		// Use detached context that respects stopCh for graceful shutdown
		waitCtx, cancel := appctx.Detached(ctx, m.stopCh, 60*time.Second)
		defer cancel()

		err := execution.waitForAgentctlReady(waitCtx)
		if errors.Is(err, errReadinessClientDetached) {
			return
		}
		if err != nil {
			m.logger.Error("agentctl not ready for workspace stream connection",
				zap.String("execution_id", execution.ID),
				zap.Error(err))
			return
		}

		// Connect workspace stream for process output (agent stream not needed for workspace-only)
		if m.streamManager != nil {
			m.logger.Info("connecting workspace stream for workspace-only execution",
				zap.String("execution_id", execution.ID))
			m.streamManager.ConnectWorkspaceStream(execution, nil)
		}
	}()

	return execution, nil
}

func (m *Manager) expectedWorkspaceInfoForSession(
	ctx context.Context,
	taskID, sessionID, expectedTaskEnvironmentID string,
) (*WorkspaceInfo, error) {
	if expectedTaskEnvironmentID == "" {
		return nil, nil
	}
	if m.workspaceInfoProvider == nil {
		return nil, fmt.Errorf("workspace info provider not configured")
	}
	info, err := m.workspaceInfoProvider.GetWorkspaceInfoForSession(ctx, taskID, sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get workspace info for session %s: %w", sessionID, err)
	}
	if info == nil || info.TaskID != taskID || info.SessionID != sessionID || info.TaskEnvironmentID != expectedTaskEnvironmentID {
		return nil, fmt.Errorf("%w: terminal task environment binding changed", ErrSessionWorkspaceNotReady)
	}
	if err := m.ensureWorkspaceSessionAdmitted(ctx, taskID, info); err != nil {
		return nil, err
	}
	return info, nil
}

func (m *Manager) reuseWorkspaceExecution(
	ctx context.Context,
	sessionID, expectedTaskEnvironmentID string,
) (*AgentExecution, bool, error) {
	execution, err := m.cachedWorkspaceExecution(ctx, sessionID, "")
	if err != nil || execution == nil {
		return nil, false, err
	}
	if expectedTaskEnvironmentID != "" && execution.TaskEnvironmentID != expectedTaskEnvironmentID {
		return nil, false, fmt.Errorf("%w: terminal task environment binding changed", ErrSessionWorkspaceNotReady)
	}
	if m.workspaceExecutionStatusReusable(execution) {
		return execution, true, nil
	}
	if err := m.cleanupStaleExecution(ctx, execution); err != nil {
		return nil, false, fmt.Errorf("replace stale workspace execution: %w", err)
	}
	return nil, false, nil
}

// validateWorkspaceInfoForExecution is the cold-start defense behind the
// orchestrator's launch admission. A persisted non-empty path is not enough to
// create agentctl for a repo-backed host execution: it must still resolve to
// the selected Git checkout. Remote executors validate inside their backend
// and are intentionally excluded from host filesystem inspection.
func validateWorkspaceInfoForExecution(ctx context.Context, info *WorkspaceInfo) error {
	return (&Manager{}).validateWorkspaceInfo(ctx, info, false)
}

// validateWorkspaceInfoForRecoveryPreflight defers only a possible managed
// clone mismatch until the selected worktree recovery admission runs. The
// execution boundary always calls validateWorkspaceInfoForExecution after
// admission and remains fail-closed when recovery is unavailable or skipped.
func validateWorkspaceInfoForRecoveryPreflight(ctx context.Context, info *WorkspaceInfo) error {
	return (&Manager{}).validateWorkspaceInfo(ctx, info, true)
}

func (m *Manager) validateWorkspacePreflight(ctx context.Context, info *WorkspaceInfo) error {
	err := m.validateWorkspaceInfo(ctx, info, true)
	if err == nil {
		return nil
	}
	if missing, ok := err.(*prepareResultError); ok && errors.Is(missing, os.ErrNotExist) && workspaceRepositoryLinksSupported(info.ExecutorType) {
		return fmt.Errorf("%w: %w", ErrSessionWorkspaceNotReady, missing)
	}
	return fmt.Errorf("%w: repository workspace failed validation", ErrSessionWorkspaceNotReady)
}

func (m *Manager) validateWorkspaceInfo(ctx context.Context, info *WorkspaceInfo, deferManagedCloneMismatch bool) error {
	if info == nil {
		return nil
	}
	if err := validateWorkspaceFolderExecutor(info.ExecutorType, info.WorkspaceFolders); err != nil {
		return err
	}
	if models.IsRemoteExecutorType(models.ExecutorType(info.ExecutorType)) {
		return nil
	}
	if err := validateWorkspaceFolderTargets(info.WorkspacePath, info.WorkspaceFolders); err != nil {
		return err
	}
	if len(info.WorkspaceRepositories) == 0 {
		return nil
	}
	// The default local executor is persisted with an empty type, so ownership
	// requires an exact type match while allowing that legacy default value.
	if info.TaskEnvironmentID != "" &&
		(info.ValidatedTaskEnvironmentID == "" || info.ValidatedTaskEnvironmentID != info.TaskEnvironmentID ||
			info.ValidatedExecutorType != info.ExecutorType) {
		return fmt.Errorf("%w: workspace environment ownership was not validated for this launch", models.ErrWorkspaceReuseUnsafe)
	}
	if info.WorkspacePath == "" {
		return ErrSessionWorkspaceNotReady
	}
	for index, repository := range info.WorkspaceRepositories {
		if err := m.validateWorkspaceRepositoryInfo(ctx, info, index, repository, deferManagedCloneMismatch); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) validateWorkspaceRepositoryInfo(
	ctx context.Context,
	info *WorkspaceInfo,
	index int,
	repository WorkspaceRepositorySpec,
	deferManagedCloneMismatch bool,
) error {
	candidate := executionWorkspaceRepositoryCandidate(ctx, info, index, repository)
	if m.worktreeMgr != nil && info.ExecutorType == string(models.ExecutorTypeWorktree) {
		adopted, err := m.worktreeMgr.ValidateWorkspaceAdoptionForReuse(ctx, worktree.CreateRequest{
			TaskEnvironmentID: info.TaskEnvironmentID, RepositoryID: repository.RepositoryID,
			WorktreeID: repository.WorktreeID, BranchSlug: repository.BranchSlug,
			BranchIdentitySlug: repository.BranchIdentitySlug,
		}, candidate)
		if err != nil || adopted {
			return err
		}
	}
	expected := localWorkspaceExpectedRepository(info, repository)
	validateSource, err := m.shouldValidateRegisteredSource(info, repository)
	if err != nil {
		return err
	}
	if validateSource {
		// Reconciliation verifies or recreates owned entries before agentctl starts.
		candidate = expected
	}
	if info.AgentProjectID == "" && localSecondaryRepository(info.ExecutorType, info.WorkspacePath, info.WorkspaceRepositories, index) {
		err := validateLocalSecondaryCheckout(ctx, candidate, repository)
		return describeMissingRepositoryPath(repository, err)
	}
	err = validateLocalRepositoryWorkspace(ctx, candidate, expected)
	if err == nil || managedCloneMismatchCanDefer(ctx, info, repository, candidate, deferManagedCloneMismatch) {
		return nil
	}
	return describeMissingRepositoryPath(repository, err)
}

func (m *Manager) shouldValidateRegisteredSource(info *WorkspaceInfo, repository WorkspaceRepositorySpec) (bool, error) {
	if !workspaceRepositoryLinksSupported(info.ExecutorType) || len(info.WorkspaceFolders) == 0 || repository.WorkspaceRelativePath != "" {
		return false, nil
	}
	if info.AgentProjectID != "" {
		return false, nil
	}
	layout := workspaceSourceLinkLayout(info.WorkspaceLayout, len(info.WorkspaceRepositories), info.WorkspaceFolders)
	if layout == workspaceLayoutTaskRoot {
		return true, nil
	}
	owner := workspaceLinkOwner(info.TaskID, info.TaskDirName)
	scratchID := m.scratchRepositoryWorkspaceID(
		info.WorkspacePath, layout, info.WorkspaceID, info.WorkspaceFolders, info.WorkspaceRepositories, owner,
	)
	return managedRepositoryLinkRoot(info.WorkspacePath, layout, scratchID, owner)
}

func executionWorkspaceRepositoryCandidate(
	ctx context.Context,
	info *WorkspaceInfo,
	index int,
	repository WorkspaceRepositorySpec,
) string {
	switch {
	case info.AgentProjectID != "":
		if repository.WorktreePath != "" {
			return repository.WorktreePath
		}
		if index == 0 {
			return info.WorkspacePath
		}
		return filepath.Join(filepath.Dir(info.WorkspacePath), repository.RepoName)
	case info.ExecutorType == string(models.ExecutorTypeWorktree) && repository.WorktreePath != "":
		return repository.WorktreePath
	case repository.WorkspaceRelativePath != "" || info.WorkspaceLayout == workspaceLayoutTaskRoot || info.WorkspaceLayout == workspaceLayoutKandevDirectory:
		return workspaceRepositoryCandidate(info.WorkspacePath, info.WorkspaceLayout, repository.RepoName, repository.WorkspaceRelativePath)
	case index > 0:
		if workspaceRepositoryLinksSupported(info.ExecutorType) {
			return filepath.Join(info.WorkspacePath, workspaceRepositoryEntryName(repository.RepoName))
		}
		if info.ExecutorType != string(models.ExecutorTypeWorktree) {
			if _, err := localGitTopLevel(ctx, info.WorkspacePath); err == nil {
				// Local multi-repository sessions keep the primary checkout as
				// WorkspacePath and attach secondary repositories independently.
				return repository.RepositoryPath
			}
		}
		return filepath.Join(info.WorkspacePath, repository.RepoName)
	case len(info.WorkspaceRepositories) > 1 || info.WorkspaceLayout == workspaceLayoutCurrentRoot:
		// Multi-repository worktree layouts use a task root. Local layouts
		// may use the primary repository as the root, so try its child only
		// when the root does not validate.
		if validateLocalRepositoryWorkspace(ctx, info.WorkspacePath, localWorkspaceExpectedRepository(info, repository)) == nil {
			return info.WorkspacePath
		}
		return filepath.Join(info.WorkspacePath, repository.RepoName)
	default:
		return info.WorkspacePath
	}
}

func managedCloneMismatchCanDefer(
	ctx context.Context,
	info *WorkspaceInfo,
	repository WorkspaceRepositorySpec,
	candidate string,
	deferManagedCloneMismatch bool,
) bool {
	if !deferManagedCloneMismatch || info.ExecutorType != string(models.ExecutorTypeWorktree) ||
		repository.WorktreeID == "" || repository.CloneRelocation == nil {
		return false
	}
	_, err := localGitTopLevel(ctx, candidate)
	return err == nil
}

func localWorkspaceExpectedRepository(info *WorkspaceInfo, repository WorkspaceRepositorySpec) string {
	if info == nil {
		return ""
	}
	switch info.ExecutorType {
	// An empty type is the persisted default-local executor for pre-profile tasks.
	case "", string(models.ExecutorTypeLocal), legacyExecutorTypeLocalPC, string(models.ExecutorTypeWorktree):
		return repository.RepositoryPath
	default:
		return ""
	}
}

// GetExecutionIDForSession returns the execution ID for a session from the in-memory
// execution store. Returns empty string and error if no execution is found.
func (m *Manager) GetExecutionIDForSession(_ context.Context, sessionID string) (string, error) {
	if execution, exists := m.executionStore.GetBySessionID(sessionID); exists {
		return execution.ID, nil
	}
	return "", fmt.Errorf("%w: %s", ErrNoExecutionForSession, sessionID)
}

// ListExecutionsForTask returns a snapshot of the session and execution IDs
// registered in-memory for taskID, independent of persisted session state.
// Executor.StopByTaskID uses the paired IDs to recover an execution left
// orphaned by a terminal session row without resolving a replacement later.
func (m *Manager) ListExecutionsForTask(taskID string) []ExecutionReference {
	return m.executionStore.ListExecutionsForTask(taskID)
}

// GetACPSessionIDForSession returns the ACP conversation currently owned by a
// live execution. The orchestrator uses this optional accessor after a context
// reset to persist the new conversation immediately, instead of depending on
// an asynchronous session-created event arriving before a backend restart.
func (m *Manager) GetACPSessionIDForSession(sessionID string) (string, bool) {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists || execution == nil {
		return "", false
	}
	var acpSessionID string
	if err := m.executionStore.WithRLock(execution.ID, func(exec *AgentExecution) {
		acpSessionID = exec.ACPSessionID()
	}); err != nil || acpSessionID == "" {
		return "", false
	}
	return acpSessionID, true
}

// IsAgentCommandConfigured reports whether an execution has been promoted from
// workspace-only infrastructure to an agent execution ready to start.
func (m *Manager) IsAgentCommandConfigured(executionID string) bool {
	configured := false
	_ = m.executionStore.WithRLock(executionID, func(execution *AgentExecution) {
		configured = execution.AgentCommand != ""
	})
	return configured
}

// HasLiveAgentExecution reports whether a session owns an agent execution that
// can still protect its durable lifecycle row from orphan reconciliation.
// Workspace-only executions have no agent command and do not count. Terminal
// executions do not count even when they remain in the store briefly. A live
// passthrough process protects its session through the interactive runner.
func (m *Manager) HasLiveAgentExecution(sessionID string) bool {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists || execution == nil {
		return false
	}

	var agentCommand, passthroughProcessID string
	var status v1.AgentStatus
	if err := m.executionStore.WithRLock(execution.ID, func(current *AgentExecution) {
		agentCommand = current.AgentCommand
		passthroughProcessID = current.PassthroughProcessID
		status = current.Status
	}); err != nil {
		return false
	}
	if isTerminalStatus(status) {
		return false
	}
	if agentCommand != "" {
		return true
	}
	if passthroughProcessID == "" {
		return false
	}
	runner := m.passthroughRunnerForExecution(execution)
	if runner == nil {
		// The process handle is evidence of agent ownership, but an unavailable
		// runner cannot prove that the process is gone. Keep the session safe
		// from destructive orphan cleanup until the runtime can answer.
		return true
	}
	return runner.IsProcessReadyOrPending(passthroughProcessID)
}

// EnsurePassthroughExecution ensures an execution exists for a passthrough session
// and starts the passthrough process if needed. This is called when the terminal
// handler receives a connection for a session that might need recovery after backend restart.
//
// The sessionID is required. If taskID is empty, it will be looked up from:
// 1. The existing execution (if any)
// 2. The workspace info provider
//
// Returns the execution with a running passthrough process, or an error.
func (m *Manager) EnsurePassthroughExecution(ctx context.Context, sessionID string) (*AgentExecution, error) {
	// Per-user scoping (opt-in auth) — before the cache short-circuit so a
	// cached execution cannot be reached by a non-owner.
	// Execution surfaces require session.exec, not mere reach. This is the
	// chokepoint every workspace-oriented handler (shell, files, ports, VS
	// Code, LSP) goes through, so gating it here covers them all rather than
	// relying on each handler to remember.
	if check := m.execAccessCheck(); check != nil {
		if err := check(ctx, sessionID); err != nil {
			return nil, err
		}
	}
	if err := m.ensureLaunchSessionStillActive(ctx, sessionID, executionAdmissionAgent); err != nil {
		return nil, err
	}
	// Check if execution already exists with a running passthrough process.
	// PassthroughProcessID is not cleared on exit, so a stale ID can point at
	// a dead process; verify the runner still has it before short-circuiting,
	// otherwise a fast-failed resume launch would keep returning the dead ID
	// and the WS handler's IsProcessReadyOrPending check would 503 forever.
	if execution, exists := m.executionStore.GetBySessionID(sessionID); exists {
		if err := m.requireExecutionSelectionCompatibility(ctx, execution); err != nil {
			return nil, err
		}
		if execution.PassthroughProcessID != "" {
			if runner := m.passthroughRunnerForExecution(execution); runner != nil && runner.IsProcessReadyOrPending(execution.PassthroughProcessID) {
				return execution, nil
			}
			m.logger.Info("execution has stale passthrough process ID, relaunching",
				zap.String("session_id", sessionID),
				zap.String("execution_id", execution.ID),
				zap.String("stale_process_id", execution.PassthroughProcessID))
		}
		if err := m.requireNoPendingLaunch(sessionID); err != nil {
			return nil, err
		}
		return m.resumeExistingExecution(ctx, sessionID, execution)
	}
	if err := m.requireNoPendingLaunch(sessionID); err != nil {
		return nil, err
	}

	// No execution exists - need to create one from session info
	return m.createExecutionFromSessionInfo(ctx, sessionID)
}

// requireNoPendingLaunch keeps terminal recovery from starting a process that an
// accepted launch still owns. The launch carries the submitted prompt.
func (m *Manager) requireNoPendingLaunch(sessionID string) error {
	if m.launchPendingCheck != nil && m.launchPendingCheck(sessionID) {
		return fmt.Errorf("%w: session %s launch is in progress", ErrSessionWorkspaceNotReady, sessionID)
	}
	return nil
}

// resumeExistingExecution starts the passthrough process for an existing execution
// that has no running process (e.g., after backend restart).
func (m *Manager) resumeExistingExecution(ctx context.Context, sessionID string, execution *AgentExecution) (*AgentExecution, error) {
	// A task moves only without a live execution, so one that exists now keeps it
	// in place. It can have been created after a move that followed the first check.
	if check := m.execAccessCheck(); check != nil {
		if err := check(ctx, sessionID); err != nil {
			return nil, err
		}
	}
	m.logger.Info("execution exists but passthrough process not running, starting",
		zap.String("session_id", sessionID),
		zap.String("execution_id", execution.ID))

	var err error
	if isSSHPassthrough(execution) && execution.PassthroughProcessID == "" {
		// Terminal attachment shares the first launch's admission and prompt.
		err = m.StartAgentProcess(ctx, execution.ID)
	} else {
		err = m.resumePassthroughExecution(ctx, execution, "")
	}
	if err != nil {
		return nil, fmt.Errorf("resume passthrough session %s: %w", sessionID, err)
	}

	// Get updated execution with process ID
	current, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return nil, fmt.Errorf("execution disappeared after resuming passthrough session %s", sessionID)
	}
	if current.ID != execution.ID {
		return nil, fmt.Errorf("%w: passthrough session %s", models.ErrExecutionRotated, sessionID)
	}
	return current, nil
}

// createExecutionFromSessionInfo creates a new execution for a passthrough session
// when no execution exists — either because the session has never run (a task
// created with start_agent:false, started later) or because a backend restart
// cleared the execution store. The two are distinguished by applyResumeIntent,
// which decides fresh launch vs resume.
//
// Terminal sessions are rejected by the agent-launch admission below, so this
// recovery path never spawns a passthrough agent for a session that ended
// before the restart.
func (m *Manager) createExecutionFromSessionInfo(ctx context.Context, sessionID string) (*AgentExecution, error) {
	if m.workspaceInfoProvider == nil {
		return nil, fmt.Errorf("cannot restore session %s: workspace info provider not configured", sessionID)
	}

	// Get workspace info from the provider (looks up session to get taskID, workspace path, etc.)
	info, err := m.workspaceInfoProvider.GetWorkspaceInfoForSession(ctx, "", sessionID)
	if err != nil {
		return nil, fmt.Errorf("get workspace info for session %s: %w", sessionID, err)
	}

	if err := validateWorkspaceFolderExecutor(info.ExecutorType, info.WorkspaceFolders); err != nil {
		return nil, err
	}
	m.resolveWorkspaceInfoPath(ctx, info)
	if info.WorkspacePath == "" {
		return nil, fmt.Errorf("%w: session %s has no workspace path configured", ErrSessionWorkspaceNotReady, sessionID)
	}

	if info.TaskID == "" {
		return nil, fmt.Errorf("session %s has no associated task ID", sessionID)
	}
	if info.ExecutorType == executorTypeSSH || info.RuntimeName == agentruntime.RuntimeSSH {
		return nil, fmt.Errorf("%w: SSH passthrough awaits lifecycle launch", ErrSessionWorkspaceNotReady)
	}
	if err := m.ensureLaunchSessionStillActive(ctx, sessionID, executionAdmissionAgent); err != nil {
		return nil, err
	}

	// Verify this session should use passthrough mode
	profileInfo, err := m.verifyPassthroughEnabled(ctx, sessionID, workspaceExecutionProfileID(info))
	if err != nil {
		return nil, err
	}

	// If agent ID not in workspace info (snapshot missing/empty), resolve from profile
	executionProfileID := workspaceExecutionProfileID(info)
	if info.AgentID == "" && executionProfileID != "" && m.profileResolver != nil {
		// Resolve only to backfill info.AgentID — keep the name distinct from the
		// outer profileInfo so it's clear this one is not what reaches
		// startPassthroughExecution below. Both resolve from the same profile ID,
		// so the content is identical, but avoiding the shadow keeps ownership
		// unambiguous for future readers.
		agentProfile, err := m.profileResolver.ResolveProfile(ctx, executionProfileID)
		if err != nil {
			return nil, fmt.Errorf("resolve agent for session %s: %w", sessionID, err)
		}
		info.AgentID = agentProfile.AgentName
	}

	// Create the execution
	m.logger.Info("creating execution for passthrough session",
		zap.String("task_id", info.TaskID),
		zap.String("session_id", sessionID),
		zap.String("workspace_path", info.WorkspacePath))

	execution, err := m.createAgentExecution(ctx, info.TaskID, info)
	if err != nil {
		return nil, fmt.Errorf("create execution for session %s: %w", sessionID, err)
	}

	// createExecution derived the resume intent (applyResumeIntent): a session
	// with no prior agent execution has never run, so there is nothing for the
	// CLI's resume flag to attach to and it launches fresh (issue #2330).
	m.logger.Info("starting passthrough process for session",
		zap.String("session_id", sessionID),
		zap.String("execution_id", execution.ID),
		zap.Bool("resumed_session", execution.isResumedSession))

	if err := m.startPassthroughExecution(ctx, execution, profileInfo); err != nil {
		return nil, fmt.Errorf("start passthrough process for session %s: %w", sessionID, err)
	}

	// Get updated execution with process ID
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return nil, fmt.Errorf("execution disappeared after starting passthrough session %s", sessionID)
	}

	return execution, nil
}

// applyResumeIntent marks whether a freshly built execution should launch as a
// resume, from the same PreviousExecutionID buildExecutionFromInstance uses on
// the ACP launch path (populated here from info.AgentExecutionID).
//
// An empty PreviousExecutionID means no agent execution has ever been recorded
// for this session — the state a task created with start_agent:false is in.
// startPassthroughExecution reads the flag: such a session has no CLI-side
// conversation for `-c` / `--resume` to attach to, and its stored prompt has
// never been delivered, so it must take the fresh-launch path. Only a session
// that previously ran — one whose execution was lost from the in-memory store
// by a backend restart — is a genuine recovery.
func applyResumeIntent(execution *AgentExecution, req *ExecutorCreateRequest) {
	execution.isResumedSession = req.PreviousExecutionID != ""
}

// verifyPassthroughEnabled checks if the session's profile has CLI passthrough
// enabled, returning the resolved profile so callers can reuse it for command
// building instead of resolving twice.
func (m *Manager) verifyPassthroughEnabled(ctx context.Context, sessionID, profileID string) (*AgentProfileInfo, error) {
	if m.profileResolver == nil || profileID == "" {
		return nil, fmt.Errorf("session %s has no profile configured for passthrough mode", sessionID)
	}

	profileInfo, err := m.profileResolver.ResolveProfile(ctx, profileID)
	if err != nil {
		m.logger.Warn("failed to resolve profile for passthrough check",
			zap.String("session_id", sessionID),
			zap.String("profile_id", profileID),
			zap.Error(err))
		return nil, fmt.Errorf("session %s: failed to resolve profile %s: %w", sessionID, profileID, err)
	}

	if profileInfo == nil || !profileInfo.CLIPassthrough {
		return nil, fmt.Errorf("session %s is not configured for CLI passthrough mode", sessionID)
	}

	return profileInfo, nil
}

// createExecution creates workspace-only agentctl infrastructure.
// The agent subprocess is NOT started - call ConfigureAgent + Start explicitly.
func (m *Manager) createExecution(ctx context.Context, taskID string, info *WorkspaceInfo) (*AgentExecution, error) {
	return m.createExecutionWithMode(ctx, taskID, info, false)
}

// createAgentExecution creates infrastructure for a path that will start an
// agent, retaining the stricter terminal-session admission at every boundary.
func (m *Manager) createAgentExecution(ctx context.Context, taskID string, info *WorkspaceInfo) (*AgentExecution, error) {
	return m.createExecutionWithMode(ctx, taskID, info, true)
}

type executionCreationInputs struct {
	runtime     ExecutorBackend
	executionID string
	preparation *executionCreatePreparation
}

func (m *Manager) prepareExecutionCreation(
	ctx context.Context,
	taskID string,
	info *WorkspaceInfo,
	agentLaunch bool,
) (*executionCreationInputs, error) {
	if info == nil {
		return nil, fmt.Errorf("workspace info is required")
	}
	if err := m.ensureExecutionAdmission(ctx, taskID, info, agentLaunch, ""); err != nil {
		return nil, err
	}
	// A cold ensure (no in-memory execution) still has to satisfy any durable
	// retained record before workspace reconciliation, preparation secrets, or
	// backend allocation. A genuinely fresh session has no row and passes.
	effectiveExecutorType := firstNonEmpty(info.ExecutorType, info.ValidatedExecutorType)
	retainedEvidence := info.AgentExecutionID != "" || info.RuntimeName != ""
	if err := m.ensureDurableExecutionSelectionCompatible(
		ctx, info.SessionID, info.TaskEnvironmentID, effectiveExecutorType, retainedEvidence,
	); err != nil {
		return nil, err
	}
	rt, err := m.getExecutorBackend(info.ExecutorType)
	if err != nil {
		return nil, fmt.Errorf("no runtime configured: %w", err)
	}
	if err := m.reconcileExecutionWorkspace(ctx, taskID, info); err != nil {
		return nil, err
	}
	executionID := uuid.New().String()
	preparation, err := m.prepareExecutionCreateRequestForPurpose(ctx, taskID, info, executionID, agentLaunch)
	if err != nil {
		return nil, err
	}
	return &executionCreationInputs{
		runtime:     rt,
		executionID: executionID,
		preparation: preparation,
	}, nil
}

func (m *Manager) createExecutionWithMode(
	ctx context.Context,
	taskID string,
	info *WorkspaceInfo,
	agentLaunch bool,
) (*AgentExecution, error) {
	if info == nil {
		return nil, fmt.Errorf("workspace info is required")
	}
	release, err := m.admitExecutorCreation(ctx, firstNonEmpty(info.ExecutorType, info.ValidatedExecutorType), firstNonEmpty(info.ExecutorProfileID, getMetadataString(info.Metadata, MetadataKeyExecutorProfileID)))
	if err != nil {
		return nil, err
	}
	defer release()
	ctx, releaseCreation, err := m.admitRuntimeCreation(ctx, taskID, info.SessionID, info.WorkspaceID)
	if err != nil {
		return nil, err
	}
	defer releaseCreation()
	if check := m.execAccessCheck(); check != nil {
		// The task can have moved between the check of the caller and the admission.
		if err := check(ctx, info.SessionID); err != nil {
			return nil, &callerAccessError{err}
		}
	}
	if agentLaunch {
		if err := m.ensureLaunchSessionStillActive(ctx, info.SessionID, executionAdmissionAgent); err != nil {
			return nil, err
		}
	}
	recoveryAdmission, err := m.admitWorkspaceRecovery(ctx, info)
	if err != nil {
		return nil, err
	}
	operationCtx := ctx
	if recoveryAdmission != nil {
		operationCtx = worktree.WithRecoveryClaim(ctx, recoveryAdmission.Claim())
		defer func() {
			if releaseErr := recoveryAdmission.Release(ctx); releaseErr != nil {
				m.logger.Warn("failed to release worktree recovery admission",
					zap.String("task_id", taskID),
					zap.String("session_id", info.SessionID),
					zap.Error(releaseErr))
			}
		}()
	}
	operationCtx = m.launchSecretContext(operationCtx, &LaunchRequest{WorkspaceID: info.WorkspaceID, TaskID: taskID, SessionID: info.SessionID, Metadata: info.Metadata})
	if err := m.validateWorkspaceInfo(ctx, info, false); err != nil {
		return nil, fmt.Errorf("%w: repository workspace failed post-recovery validation", models.ErrWorkspaceReuseUnsafe)
	}
	inputs, err := m.prepareExecutionCreation(operationCtx, taskID, info, agentLaunch)
	if err != nil {
		return nil, err
	}
	copilotAgentType := ""
	if inputs.preparation.request.AgentConfig != nil {
		copilotAgentType = inputs.preparation.request.AgentConfig.ID()
	}
	inputs.preparation.request.CopilotNativeSessionEvents = m.copilotNativeLaunchAllowed(
		inputs.runtime, copilotAgentType, inputs.preparation.request.DeliveryStreamID,
	)
	inputs.preparation.request.SessionNotices = m.sessionNoticeLaunchAllowed(inputs.preparation.request.DeliveryStreamID)
	activityLease, err := m.acquireActivity(operationCtx, activity.KindExecutionStarting)
	if err != nil {
		return nil, err
	}
	defer activityLease.Release()
	activityLease.SetKind(activity.KindExecutionPreparing)

	launchCtx, launchCancel := withLaunchPhaseTimeout(operationCtx)
	defer launchCancel()
	// The orphan sweep holds this task's exclusive fence from its final state
	// read through the remote stop. Keep resume, controller creation, and row
	// persistence inside the matching shared fence so an inventoried PID
	// cannot be reused between that read and its stop signal.
	releaseRuntimeFence := m.taskRuntimeFences.acquireCreation(taskID)
	defer releaseRuntimeFence()

	if err := resumeRemoteInstancePreflight(launchCtx, inputs.runtime, inputs.preparation.request); err != nil {
		return nil, err
	}

	runtimeInstance, err := inputs.runtime.CreateInstance(launchCtx, inputs.preparation.request)
	if err != nil {
		return nil, fmt.Errorf("failed to create execution: %w", err)
	}
	if err := validateCreatedExecutionIdentity(
		inputs.preparation.request.ExecutorType, inputs.runtime, runtimeInstance,
	); err != nil {
		// This attempt created the instance, so an exact rollback is owned.
		rollbackErr := m.stopLaunchRuntimeOnRollback(operationCtx, inputs.runtime, runtimeInstance, nil)
		return nil, errors.Join(err, rollbackErr)
	}

	execution := m.initializeCreatedExecution(
		operationCtx,
		taskID,
		info,
		inputs.runtime,
		runtimeInstance,
		inputs.preparation,
	)

	if err := m.ensureExecutionAdmission(operationCtx, taskID, info, agentLaunch, execution.ID); err != nil {
		m.rollbackLaunchExecution(operationCtx, inputs.runtime, runtimeInstance, execution, "session ended during runtime creation")
		return nil, err
	}

	return m.registerAndPublishCreatedExecution(
		operationCtx,
		taskID,
		info,
		agentLaunch,
		inputs,
		runtimeInstance,
		execution,
	)
}

func (m *Manager) registerAndPublishCreatedExecution(
	ctx context.Context,
	taskID string,
	info *WorkspaceInfo,
	agentLaunch bool,
	inputs *executionCreationInputs,
	runtimeInstance *ExecutorInstance,
	execution *AgentExecution,
) (*AgentExecution, error) {
	defer execution.settleRegistration()

	// Cleanup can stop and remove an execution as soon as it is registered.
	// Keep the final admission, registration, persistence, and publication as
	// one lifecycle transition so cleanup cannot observe a half-created
	// workspace execution and tear it down underneath its first subscriber.
	execution.remoteInstanceLifecycleMu.Lock()
	if err := m.executionStore.Add(execution); err != nil {
		execution.remoteInstanceLifecycleMu.Unlock()
		// Lost a race: another path created an execution for this session
		// between our check and our Add. Roll back the runtime instance we
		// just spawned (otherwise its subprocess is orphaned) and return the
		// winner so the caller observes a single execution per session.
		if errors.Is(err, ErrExecutionAlreadyExistsForSession) {
			m.rollbackRacedExecution(ctx, inputs.runtime, runtimeInstance, execution)
			if existing, ok := m.executionStore.GetBySessionID(info.SessionID); ok {
				return existing, nil
			}
		}
		return nil, fmt.Errorf("failed to register execution: %w", err)
	}
	m.ensureWakeupHoldLoaded(execution)
	createdRuntimeSecrets, err := m.persistLaunchedRuntimeSecrets(ctx, runtimeInstance, execution)
	if err != nil {
		execution.remoteInstanceLifecycleMu.Unlock()
		m.rollbackRegisteredLaunch(inputs.runtime, runtimeInstance, execution, "runtime secret persistence failed")
		return nil, err
	}
	// Persist before the final session read so concurrent deletion cleanup can
	// inventory this execution even if it started between Add and validation.
	if err := m.persistExecutorRunningResult(ctx, execution); err != nil {
		secretCleanupErr := m.deleteCreatedRuntimeSecrets(ctx, execution, createdRuntimeSecrets)
		execution.remoteInstanceLifecycleMu.Unlock()
		m.rollbackRegisteredLaunchAfterPersistFailure(inputs.runtime, runtimeInstance, execution)
		return nil, errors.Join(fmt.Errorf("persist execution registration: %w", err), secretCleanupErr)
	}
	if err := m.ensureExecutionAdmission(ctx, taskID, info, agentLaunch, execution.ID); err != nil {
		execution.remoteInstanceLifecycleMu.Unlock()
		if errors.Is(err, errTaskCleanupActive) {
			m.rollbackRegisteredLaunchForTaskCleanup(inputs.runtime, runtimeInstance, execution)
		} else {
			m.rollbackRegisteredLaunch(inputs.runtime, runtimeInstance, execution, "session ended during execution registration")
		}
		return nil, err
	}
	m.publishCreatedExecution(ctx, execution, taskID)
	execution.remoteInstanceLifecycleMu.Unlock()

	return execution, nil
}

func (m *Manager) ensureExecutionAdmission(
	ctx context.Context,
	taskID string,
	info *WorkspaceInfo,
	agentLaunch bool,
	expectedExecutionID string,
) error {
	if agentLaunch {
		return m.ensureLaunchSessionStillActive(ctx, info.SessionID, executionAdmissionAgent)
	}
	if err := m.ensureWorkspaceSessionAdmitted(ctx, taskID, info); err != nil {
		return err
	}
	return m.ensureWorkspaceRecoveryResolved(ctx, info.SessionID, expectedExecutionID)
}

type executionCreatePreparation struct {
	request     *ExecutorCreateRequest
	profileInfo *AgentProfileInfo
}

type executionEnvironmentPreparation struct {
	hasWorkspaceSlots                bool
	workspaceSlotKeys                string
	env                              map[string]string
	approvedSecretEnvKeys            []string
	managedGoCachePath               string
	managedRuntimeInstallerEnvDigest string
	managedRuntimeOwnerUserID        string
	agentAuthMode                    authmode.Mode
	agentAuthModeExplicit            bool
	executorProfileConfig            map[string]string
	executorProfileResolved          bool
	llmProxy                         *llmproxy.Intent
}

func (m *Manager) reconcileExecutionWorkspace(ctx context.Context, taskID string, info *WorkspaceInfo) error {
	if err := validateWorkspaceFolderExecutor(info.ExecutorType, info.WorkspaceFolders); err != nil {
		return err
	}
	m.resolveWorkspaceInfoPath(ctx, info)
	if info.AgentProjectID != "" {
		if info.ProjectWorkspace == nil || info.ProjectWorkspace.ContextPath == "" {
			return fmt.Errorf("agent project context access is unavailable")
		}
	}
	owner := workspaceLinkOwner(taskID, info.TaskDirName)
	if workspaceRepositoryLinksSupported(info.ExecutorType) && info.AgentProjectID == "" {
		layout := workspaceSourceLinkLayout(info.WorkspaceLayout, len(info.WorkspaceRepositories), info.WorkspaceFolders)
		if err := validateWorkspaceSourceLinkAliases(
			info.WorkspacePath, layout, info.WorkspaceFolders, info.WorkspaceRepositories,
		); err != nil {
			return err
		}
	}
	if err := reconcileWorkspaceSourcesAtLayout(ctx, info.WorkspacePath, info.WorkspaceLayout, info.WorkspaceFolders, owner); err != nil {
		return err
	}
	if workspaceRepositoryLinksSupported(info.ExecutorType) && info.AgentProjectID == "" {
		layout := workspaceSourceLinkLayout(info.WorkspaceLayout, len(info.WorkspaceRepositories), info.WorkspaceFolders)
		if err := validateWorkspaceSourceLinkAliases(
			info.WorkspacePath, layout, info.WorkspaceFolders, info.WorkspaceRepositories,
		); err != nil {
			return err
		}
		if err := m.reconcileLocalWorkspaceRepositories(
			info.WorkspacePath, info.WorkspaceLayout, info.WorkspaceID, info.WorkspaceFolders, info.WorkspaceRepositories, owner,
		); err != nil {
			return err
		}
	}
	if info.ExecutorType == string(models.ExecutorTypeWorktree) || info.AgentProjectID != "" {
		if err := m.reconcileWorkspaceWorktrees(ctx, taskID, info); err != nil {
			return err
		}
	}
	if info.AgentProjectID != "" {
		if _, err := reconcileProjectWorkspace(
			info.WorkspacePath, info.ProjectWorkspace.ContextPath, taskID, info.WorkspaceID, info.TaskDirName,
		); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) prepareExecutionCreateRequest(
	ctx context.Context,
	taskID string,
	info *WorkspaceInfo,
	executionID string,
) (*executionCreatePreparation, error) {
	return m.prepareExecutionCreateRequestForPurpose(ctx, taskID, info, executionID, true)
}

func (m *Manager) prepareExecutionCreateRequestForPurpose(
	ctx context.Context,
	taskID string,
	info *WorkspaceInfo,
	executionID string,
	agentLaunch bool,
) (*executionCreatePreparation, error) {
	projectRoots, err := projectWritableRoots(info.ProjectWorkspace)
	if err != nil {
		return nil, fmt.Errorf("resolve agent project write roots: %w", err)
	}
	provider, err := m.prepareExecutionProvider(ctx, info, agentLaunch)
	if err != nil {
		return nil, err
	}
	agentConfig, profileInfo := provider.agentConfig, provider.profileInfo
	managedRuntimeOptions := provider.commandOptions
	executionProfileID := workspaceExecutionProfileID(info)
	envPreparation, err := m.prepareExecutionEnvironment(
		ctx, taskID, info, executionID, executionProfileID, agentConfig, profileInfo,
	)
	if err != nil {
		return nil, err
	}

	workspace, err := m.prepareExecutionWorkspace(ctx, info, executionCreateWorkspaceInputs{
		taskID: taskID, executionID: executionID, profileInfo: profileInfo,
		managedGoCachePath: envPreparation.managedGoCachePath,
	})
	if err != nil {
		return nil, err
	}
	openCodePluginRuntime, pluginSkipReason := openCodePluginRuntimeFor(
		agentConfig, managedRuntimeOptions,
	)
	logOpenCodePluginEligibility(m.logger, pluginSkipReason, managedRuntimeOptions)
	launchWrapper := launchwrapper.Spec{}
	if agentConfig != nil {
		launchWrapper = m.profileLaunchWrapper(profileInfo, agentConfig.ID())
	}
	if workspace.Metadata == nil {
		workspace.Metadata = make(map[string]interface{})
	}
	if envPreparation.workspaceSlotKeys != "" {
		workspace.Metadata[metadataWorkspaceSlotKeys] = envPreparation.workspaceSlotKeys
	}
	delete(workspace.Metadata, metadataPreparedWorkspaceHasSlots)
	if envPreparation.hasWorkspaceSlots {
		workspace.Metadata[metadataPreparedWorkspaceHasSlots] = true
	}
	delete(workspace.Metadata, MetadataKeyAgentAuthMode)
	delete(workspace.Metadata, MetadataKeyAgentAuthModeExplicit)
	if envPreparation.agentAuthMode != "" {
		workspace.Metadata[MetadataKeyAgentAuthMode] = string(envPreparation.agentAuthMode)
		if envPreparation.agentAuthModeExplicit {
			workspace.Metadata[MetadataKeyAgentAuthModeExplicit] = true
		}
	}

	taskWorkspaceRoot := taskWorkspaceRootFor(
		info.ExecutorType, info.WorkspacePath, info.WorkspaceLayout, info.TaskDirName,
		len(info.WorkspaceRepositories),
	)
	preparation := &executionCreatePreparation{
		request: &ExecutorCreateRequest{
			InstanceID:                       executionID,
			ExecutorType:                     info.ExecutorType,
			AgentAuthMode:                    envPreparation.agentAuthMode,
			AgentAuthModeExplicit:            envPreparation.agentAuthModeExplicit,
			ExecutorProfileConfig:            envPreparation.executorProfileConfig,
			ExecutorProfileResolved:          envPreparation.executorProfileResolved,
			AgentProviderEnvKeys:             agentProviderEnvKeysForPolicy(agentConfig, envPreparation.agentAuthMode, envPreparation.llmProxy, remoteauth.ProviderEnvKeys(agentConfig)),
			AgentProviderEnvKeyPrefixes:      providerEnvKeyPrefixesForMode(agentConfig, envPreparation.agentAuthMode, envPreparation.llmProxy),
			LLMProxy:                         envPreparation.llmProxy,
			TaskID:                           taskID,
			SessionID:                        info.SessionID,
			TaskEnvironmentID:                info.TaskEnvironmentID,
			WorkspaceID:                      info.WorkspaceID,
			RepositoryIDs:                    repositoryIDsFromWorkspace(info.WorkspaceRepositories),
			DurableJournalHostRoot:           m.dataDir,
			DurableJournalOwnerID:            workspaceJournalOwnerID(info),
			DeliveryIncarnationID:            info.DeliveryIncarnationID,
			DeliveryHarnessGeneration:        info.DeliveryHarnessGeneration,
			DeliveryStreamID:                 info.DeliveryStreamID,
			WorkspaceReuseRequired:           info.TaskEnvironmentID != "",
			AgentProfileID:                   executionProfileID,
			OfficeAgentProfileID:             workspaceOfficeAgentProfileID(info),
			WorkspacePath:                    info.WorkspacePath,
			WorkspaceSourceRoots:             workspaceSourceRoots(info.WorkspaceFolders, info.WorkspaceRepositories, info.ProjectWorkspace),
			ProjectWritableRoots:             projectRoots,
			WorkspaceExcludedRoots:           append([]string(nil), info.DetachedWorkspaceRoots...),
			TaskWorkspaceRoot:                taskWorkspaceRoot,
			Protocol:                         protocolForAgent(agentConfig),
			CodexAppServerEnabled:            codexAppServerEnabledForAgent(agentConfig),
			Env:                              envPreparation.env,
			ManagedRuntimeInstallerEnvDigest: envPreparation.managedRuntimeInstallerEnvDigest,
			ManagedRuntimeOwnerUserID:        envPreparation.managedRuntimeOwnerUserID,
			AutoApprovePermissions:           workspace.AutoApprovePermissions,
			AutoApprovePermissionsOverride:   workspace.AutoApprovePermissionsOverride,
			McpMode:                          info.McpMode,
			PromptSuggestions:                m.promptSuggestionsForLaunch(ctx, info.McpMode),
			AgentConfig:                      agentConfig,
			LaunchWrapper:                    launchWrapper,
			Metadata:                         workspace.Metadata,
			ApprovedSecretEnvKeys:            append([]string(nil), envPreparation.approvedSecretEnvKeys...),
			PreviousExecutionID:              info.AgentExecutionID,
			AuthToken:                        workspace.AuthToken,
			BootstrapNonce:                   workspace.BootstrapNonce,
			AgentctlStartupConfig:            agentctlStartupConfigForExecutor(m.agentctlStartupConfig, info.ExecutorType),
			RemoteContributions:              workspace.RemoteContributions,
			ContributionDestinations:         workspace.ContributionDestinations,
			ManagedRuntimeVersion:            managedRuntimeOptions.ManagedRuntimeVersion,
			ManagedRuntimeFamily:             managedRuntimeOptions.ManagedRuntimeFamily,
			ManagedRuntimeSource:             managedRuntimeOptions.ManagedRuntimeSource,
			NativeRuntimeVersion:             managedRuntimeOptions.NativeRuntimeVersion,
			NativeRuntimeVersionEvidence:     managedRuntimeOptions.NativeRuntimeVersionEvidence,
			OpenCodePluginRuntime:            openCodePluginRuntime,
			ComparisonTargets:                workspace.ComparisonTargets,
			RetainedBuiltinBinding:           workspace.RetainedBuiltinBinding,
			RetainedResourceCircuitIdentity:  workspace.RetainedResourceCircuitIdentity,
		},
		profileInfo: profileInfo,
	}
	if err := m.resolveRecoveredSpriteLogin(ctx, info, preparation.request); err != nil {
		return nil, err
	}
	if err := resolveLLMProxyExecutionIntent(preparation.request, executionID); err != nil {
		return nil, err
	}
	if agentLaunch {
		if err := validateLLMProxyAdapterRuntime(
			preparation.request.LLMProxy,
			agentConfig,
			proxyRuntimeEvidence(agentConfig, managedRuntimeOptions, models.ExecutorType(info.ExecutorType).Runtime()),
		); err != nil {
			return nil, err
		}
	}
	m.wireKubernetesInventoryPersistence(preparation.request, info.ExecutorType)
	m.wirePluginExecutorInventoryPersistence(preparation.request, info.ExecutorType)
	return preparation, nil
}

func (m *Manager) managedRuntimeWorkspaceOwnerUserID(ctx context.Context, info *WorkspaceInfo) string {
	input := managedruntime.RepairOwnerInput{}
	if identity, ok := authn.IdentityFromContext(ctx); ok {
		input.ActorUserID = identity.UserID
		input.ActorSynthetic = identity.Synthetic
	}
	if info != nil {
		input.WorkspaceOwnerUserID = info.OwnerUserID
	}
	if m.managedRuntimeSingleUserOwner != nil {
		input.SingleUserFallbackUserID, input.SingleUserFallbackAllowed = m.managedRuntimeSingleUserOwner()
	}
	return managedruntime.ResolveRepairOwner(input)
}

func (m *Manager) resolveWorkspaceExecutionProfile(ctx context.Context, profileID string) *AgentProfileInfo {
	if profileID == "" || m.profileResolver == nil {
		return nil
	}
	profileInfo, err := m.profileResolver.ResolveProfile(ctx, profileID)
	if err != nil {
		m.logger.Warn("failed to resolve profile for workspace execution",
			zap.String("execution_profile_id", profileID),
			zap.Error(err))
		return nil
	}
	return profileInfo
}

func (m *Manager) prepareExecutionEnvironment(
	ctx context.Context,
	taskID string,
	info *WorkspaceInfo,
	executionID string,
	executionProfileID string,
	agentConfig agents.Agent,
	profileInfo *AgentProfileInfo,
) (*executionEnvironmentPreparation, error) {
	officeAgentProfileID := workspaceOfficeAgentProfileID(info)
	launchActor, launchSynthetic := launchActorIdentity(ctx)
	managedReq := &LaunchRequest{
		TaskID:                    taskID,
		LaunchActorUserID:         launchActor,
		LaunchActorSynthetic:      launchSynthetic,
		WorkspaceID:               info.WorkspaceID,
		ManagedRuntimeOwnerUserID: m.managedRuntimeWorkspaceOwnerUserID(ctx, info),
		SessionID:                 info.SessionID,
		AgentProfileID:            officeAgentProfileID,
		ExecutionProfileID:        executionProfileID,
		ExecutorType:              info.ExecutorType,
		DeliveryHarnessGeneration: info.DeliveryHarnessGeneration,
		Metadata:                  cloneLaunchMetadata(info.Metadata),
		Env:                       make(map[string]string),
	}
	var executorProfile *models.ExecutorProfile
	if executorProfileID := workspaceExecutorProfileID(info); executorProfileID != "" && m.executorProfileReader != nil {
		profile, err := m.executorProfileReader.GetExecutorProfile(ctx, executorProfileID)
		if err != nil {
			return nil, fmt.Errorf("load prepared workspace executor profile: %w", err)
		}
		executorProfile = profile
		if profile != nil {
			managedReq.ExecutorProfileConfig = cloneStringMap(profile.Config)
			managedReq.ExecutorProfileResolved = true
			managedReq.ExecutorProfileEnvVars = append([]models.ProfileEnvVar(nil), profile.EnvVars...)
		}
	}
	if err := m.resolveAgentAuthMode(managedReq, agentConfig, profileInfo); err != nil {
		return nil, err
	}
	if err := m.resolveConfiguredLLMProxyIntent(managedReq, agentConfig); err != nil {
		return nil, err
	}
	if err := m.restoreAcceptedLLMProxyForSession(ctx, managedReq, executionID); err != nil {
		return nil, err
	}
	if err := m.prepareManagedGoCacheEnvironment(ctx, managedReq); err != nil {
		return nil, err
	}
	definitions, err := m.repositoryEnvironmentDefinitions(ctx, taskID, info.WorkspaceID)
	if err != nil {
		return nil, err
	}
	managedReq.EnvironmentDefinitions = append(managedReq.EnvironmentDefinitions, definitions...)
	managedReq.EnvironmentDefinitions = append(managedReq.EnvironmentDefinitions,
		executorProfileEnvironmentDefinitionsFromProfile(executorProfile)...)
	managedReq.ApprovedSecretEnvKeys = approvedSecretEnvironmentKeys(managedReq.EnvironmentDefinitions)
	managedReq.EnvironmentResolutionRequired = true
	env, err := m.buildEnvForExecution(ctx, executionID, managedReq, agentConfig, profileInfo)
	if err != nil {
		return nil, fmt.Errorf("build recovered environment: %w", err)
	}
	if len(env) == 0 {
		env = nil
	}
	return &executionEnvironmentPreparation{
		hasWorkspaceSlots:                managedReq.resolvedWorkspaceSlots,
		workspaceSlotKeys:                getMetadataString(managedReq.Metadata, metadataWorkspaceSlotKeys),
		env:                              env,
		approvedSecretEnvKeys:            managedReq.ApprovedSecretEnvKeys,
		managedGoCachePath:               managedReq.managedGoCachePath,
		managedRuntimeInstallerEnvDigest: managedReq.ManagedRuntimeInstallerEnvDigest,
		managedRuntimeOwnerUserID:        m.managedRuntimeWorkspaceOwnerUserID(ctx, info),
		agentAuthMode:                    managedReq.AgentAuthMode,
		agentAuthModeExplicit:            managedReq.AgentAuthModeExplicit,
		executorProfileConfig:            managedReq.ExecutorProfileConfig,
		executorProfileResolved:          managedReq.ExecutorProfileResolved,
		llmProxy:                         managedReq.LLMProxy,
	}, nil
}

func (m *Manager) initializeCreatedExecution(
	ctx context.Context,
	taskID string,
	info *WorkspaceInfo,
	rt ExecutorBackend,
	runtimeInstance *ExecutorInstance,
	preparation *executionCreatePreparation,
) *AgentExecution {
	execution := runtimeInstance.ToAgentExecution(preparation.request)
	execution.registrationSettled = make(chan struct{})
	execution.RuntimeName = rt.Name()
	m.applyCopilotNativeLaunchCapability(execution, rt, preparation.request.DeliveryStreamID)
	// Set before executionStore.Add: once the execution is registered, a
	// concurrent EnsurePassthroughExecution can reach it, and it must never
	// observe a half-initialised resume intent.
	applyResumeIntent(execution, preparation.request)

	if info.ACPSessionID != "" {
		execution.setACPSessionID(info.ACPSessionID)
	}
	executorType := info.ExecutorType
	if executorType == "" {
		executorType = execution.ExecutorType
	}
	execution.TurnChangeCheckouts = turnChangeCheckoutsFromWorkspaceRepositories(info.WorkspaceRepositories, executorType)
	_, sessionSpan := tracing.TraceSessionStart(context.Background(), taskID, info.SessionID, execution.ID)
	execution.SetSessionSpan(sessionSpan)
	if client, releaseClient := execution.AcquireAgentCtlClient(); client != nil {
		client.SetTraceContext(execution.SessionTraceContext())
		releaseClient()
	}
	return execution
}

func (m *Manager) publishCreatedExecution(
	ctx context.Context,
	execution *AgentExecution,
	taskID string,
) {
	m.setRuntimeInterest(execution.SessionID, true)

	go m.pollOneRemoteStatus(context.Background(), execution)

	// Publish Starting BEFORE spawning waitForAgentctlReady so subscribers
	// always observe Starting → Ready/Error in order. Doing it after the go
	// call would race: if Health succeeds before this line runs, Ready could
	// be published first and the frontend gate would briefly flicker.
	m.eventPublisher.PublishAgentctlEvent(ctx, events.AgentctlStarting, execution, "")
	go m.waitForAgentctlReady(execution)

	m.logger.Info("execution created",
		zap.String("execution_id", execution.ID),
		zap.String("task_id", taskID),
		zap.String("workspace_path", execution.WorkspacePath),
		zap.Stringer("runtime", execution.RuntimeName))
}

func (m *Manager) reconcileWorkspaceWorktrees(ctx context.Context, taskID string, info *WorkspaceInfo) error {
	if len(info.WorkspaceRepositories) == 0 {
		return nil
	}
	if m.worktreeMgr == nil {
		if info.AgentProjectID != "" {
			return fmt.Errorf("project worktree manager is unavailable")
		}
		return nil
	}
	if info.SessionID == "" || info.TaskDirName == "" {
		return fmt.Errorf("worktree workspace is missing durable session or task directory")
	}
	if info.ProjectWorkspace != nil {
		info.ProjectWorkspace.RepositoryWorktreePaths = nil
		if info.NativeWorkspaceSelected {
			// The primary checkout must not replace the recorded native directory.
			defer func(recorded string) { info.WorkspacePath = recorded }(info.WorkspacePath)
		}
		info.WorkspacePath = ""
	}
	for index := range info.WorkspaceRepositories {
		repository := &info.WorkspaceRepositories[index]
		if repository.RepositoryPath == "" {
			return fmt.Errorf("workspace repository %q source path is missing", repository.RepoName)
		}
		created, err := m.worktreeMgr.Create(ctx, worktree.CreateRequest{
			TaskID: taskID, SessionID: info.SessionID, RepositoryID: repository.RepositoryID,
			TaskEnvironmentID: info.TaskEnvironmentID, ReuseRequired: info.TaskEnvironmentID != "",
			RepositoryPath: repository.RepositoryPath, BaseBranch: repository.BaseBranch,
			BaseBranchFallbackPolicy: repository.BaseBranchFallbackPolicy,
			IntegrationRef:           repository.IntegrationRef,
			FallbackBaseBranch:       repository.DefaultBranch, CheckoutBranch: repository.CheckoutBranch,
			PRNumber: repository.PRNumber, QualifiedPRBase: repository.QualifiedPRBase,
			WorktreeID: repository.WorktreeID, TaskDirName: info.TaskDirName, WorkspaceID: info.WorkspaceID,
			RepoName: repository.RepoName, WorktreeBranchPrefix: repository.WorktreeBranchPrefix,
			WorktreeBranchTemplate: repository.WorktreeBranchTemplate, PullBeforeWorktree: repository.PullBeforeWorktree,
			RemoteSyncHandled: repository.RemoteSyncHandled,
			BranchSlug:        repository.BranchSlug, BranchIdentitySlug: repository.BranchIdentitySlug,
			WorkspaceRelativePath: repository.WorkspaceRelativePath,
		})
		if err != nil {
			return fmt.Errorf("recreate workspace worktree %q: %w", repository.RepoName, err)
		}
		repository.WorktreePath = created.Path
		if info.ProjectWorkspace != nil {
			recordRecoveredProjectWorkspaceRepository(info, repository.RepositoryID, created.Path, index)
		}
	}
	if info.ProjectWorkspace != nil && info.ProjectWorkspace.PrimaryRepositoryID != "" && info.WorkspacePath == "" {
		return fmt.Errorf("primary project repository %q has no recovered worktree", info.ProjectWorkspace.PrimaryRepositoryID)
	}
	return nil
}

func recordRecoveredProjectWorkspaceRepository(info *WorkspaceInfo, repositoryID, path string, index int) {
	if info == nil || info.ProjectWorkspace == nil || path == "" {
		return
	}
	info.ProjectWorkspace.RepositoryWorktreePaths = append(info.ProjectWorkspace.RepositoryWorktreePaths, path)
	if info.ProjectWorkspace.PrimaryRepositoryID == repositoryID ||
		info.ProjectWorkspace.PrimaryRepositoryID == "" && index == 0 {
		info.WorkspacePath = path
	}
}

// admitWorkspaceRecovery gates lifecycle workspace reconciliation with the
// selected environment's canonical repository inventory. Non-worktree and
// repo-free workspaces return before the worktree manager can inspect disk.
//
//nolint:cyclop // The lifecycle boundary validates and reapplies each selected slot.
func (m *Manager) admitWorkspaceRecovery(ctx context.Context, info *WorkspaceInfo) (*worktree.RecoveryAdmission, error) {
	if m == nil || m.worktreeMgr == nil || info == nil ||
		info.ExecutorType != string(models.ExecutorTypeWorktree) ||
		info.TaskEnvironmentID == "" || (len(info.WorkspaceRepositories) == 0 &&
		(info.RecoveryErrorObservation == nil || len(info.RecoveryErrorObservation.SelectionSnapshot.Slots) == 0)) {
		return nil, nil
	}
	ownerTaskID := info.EnvironmentOwnerTaskID
	if ownerTaskID == "" {
		ownerTaskID = info.TaskID
	}
	if ownerTaskID == "" || info.SessionID == "" || info.OwnershipGeneration <= 0 {
		return nil, fmt.Errorf("worktree recovery admission: workspace environment identity is incomplete")
	}
	cloneRelocationByRepository := make(map[string]*worktree.ManagedCloneRelocationProof, len(info.WorkspaceRepositories))
	for _, repository := range info.WorkspaceRepositories {
		cloneRelocationByRepository[repository.RepositoryID] = repository.CloneRelocation
	}
	var selectionSnapshot models.WorkspaceRecoverySelectionSnapshot
	if info.RecoveryErrorObservation != nil {
		selectionSnapshot = info.RecoveryErrorObservation.SelectionSnapshot
	}
	if !selectionSnapshot.Complete() {
		return nil, fmt.Errorf("worktree recovery admission: selected repository inventory is unavailable")
	}
	slots := make([]worktree.RecoverySlot, 0, len(info.WorkspaceRepositories))
	for _, selected := range selectionSnapshot.Canonical().Slots {
		if selected.WorktreeID == "" {
			continue
		}
		if !selected.RepositoryPresent || selected.RepositoryID == "" || selected.RepositoryLocalPath == "" {
			return nil, fmt.Errorf("selected worktree recovery inventory is incomplete")
		}
		slots = append(slots, worktree.RecoverySlot{
			WorktreeID: selected.WorktreeID, RepositoryID: selected.RepositoryID,
			BranchSlug: selected.BranchSlug, RepositoryPath: selected.RepositoryLocalPath,
			CloneRelocation: cloneRelocationByRepository[selected.RepositoryID],
		})
	}
	if len(slots) == 0 {
		return nil, nil
	}
	request := worktree.RecoveryAdmissionRequest{
		TaskID:              info.TaskID,
		SessionID:           info.SessionID,
		TaskEnvironmentID:   info.TaskEnvironmentID,
		OwnerTaskID:         ownerTaskID,
		OwnershipGeneration: info.OwnershipGeneration,
		ExecutorType:        info.ExecutorType,
		SelectionSnapshot:   selectionSnapshot,
		Slots:               slots,
	}
	admission, err := m.worktreeMgr.AdmitRecovery(ctx, request)
	if err != nil {
		var relocationRequired *worktree.ManagedCloneRelocationRequiredError
		if errors.As(err, &relocationRequired) && m.workspaceRecoveryErrorReporter != nil {
			if info.RecoveryErrorObservation == nil {
				return nil, &WorkspaceRecoveryProjectionError{PersistFailed: true}
			}
			stamp, reportErr := m.workspaceRecoveryErrorReporter.ReportManagedCloneRelocationRequired(ctx, *info.RecoveryErrorObservation)
			if reportErr != nil {
				m.logger.Warn("failed to project workspace recovery refusal",
					zap.String("task_id", info.TaskID),
					zap.String("session_id", info.SessionID),
					zap.Error(reportErr))
				return nil, &WorkspaceRecoveryProjectionError{PersistFailed: true}
			}
			if stamp == "" {
				return nil, &WorkspaceRecoveryProjectionError{Stale: true}
			}
			return nil, &WorkspaceRecoveryProjectionError{Stamp: stamp}
		}
		return nil, err
	}
	info.WorktreeRecoveryAdmitted = true
	for _, slot := range request.Slots {
		if slot.Worktree == nil {
			continue
		}
		for index := range info.WorkspaceRepositories {
			repository := &info.WorkspaceRepositories[index]
			if repository.RepositoryID == slot.Worktree.RepositoryID && repository.BranchSlug == slot.Worktree.BranchSlug {
				// A recorded task root stays selected; a recorded checkout follows its recovered path.
				followsCheckout := !info.NativeWorkspaceSelected || info.WorkspacePath == repository.WorktreePath
				repository.WorktreeID = slot.Worktree.ID
				repository.WorktreePath = slot.Worktree.Path
				repository.WorktreeBranch = slot.Worktree.Branch
				repository.WorktreeSourceClonePath = slot.Worktree.SourceClonePath
				repository.WorktreeSourceCommonDir = slot.Worktree.SourceCommonDir
				if repository.RepositoryPath == "" {
					repository.RepositoryPath = slot.Worktree.RepositoryPath
				}
				if len(info.WorkspaceRepositories) == 1 && followsCheckout {
					info.WorkspacePath = slot.Worktree.Path
				}
				break
			}
		}
	}
	return admission, nil
}

func workspaceExecutionProfileID(info *WorkspaceInfo) string {
	if info == nil {
		return ""
	}
	if info.ExecutionProfileID != "" {
		return info.ExecutionProfileID
	}
	return info.AgentProfileID
}

func workspaceOfficeAgentProfileID(info *WorkspaceInfo) string {
	if info == nil {
		return ""
	}
	if value, ok := info.Metadata[MetadataKeyOfficeAgentProfileID].(string); ok {
		if profileID := strings.TrimSpace(value); profileID != "" {
			return profileID
		}
	}
	return info.AgentProfileID
}

func workspaceExecutorProfileID(info *WorkspaceInfo) string {
	if info == nil {
		return ""
	}
	return info.ExecutorProfileID
}

// rollbackRacedExecution tears down an execution that lost a session-conflict
// race in the store. Without this the runtime instance (agentctl + agent
// subprocess if any) keeps running with no tracking entry, and no cleanup path
// will ever find it.
func (m *Manager) rollbackRacedExecution(ctx context.Context, rt ExecutorBackend, runtimeInstance *ExecutorInstance, execution *AgentExecution) {
	m.logger.Warn("rolling back duplicate execution after session-conflict race",
		zap.String("execution_id", execution.ID),
		zap.String("session_id", execution.SessionID))
	client, releaseClient := execution.AcquireAgentCtlClient()
	if !adoptionPreservesPeer(runtimeInstance, execution) {
		if err := m.cleanupProjectMCPFiles(ctx, execution, client); err != nil {
			m.logger.Warn("failed to release project MCP files during raced launch rollback",
				zap.String("execution_id", execution.ID), zap.Error(err))
		}
	}
	releaseClient()
	if rt != nil && runtimeInstance != nil {
		if stopErr := m.stopLaunchRuntimeOnRollback(ctx, rt, runtimeInstance, execution); stopErr != nil {
			m.logger.Warn("failed to stop raced runtime instance during rollback",
				zap.String("execution_id", execution.ID),
				zap.Error(stopErr))
		}
	}
	execution.agentctlLifecycleMu.Lock()
	defer execution.agentctlLifecycleMu.Unlock()
	if client := execution.currentAgentCtlClient(); client != nil { // protected by agentctlLifecycleMu
		client.Close()
	}
	execution.EndSessionSpan()
	m.cleanupPassthroughMCPConfig(execution)
}

const (
	// MetadataKeyAuthTokenSecret is the metadata key for the encrypted agentctl auth token secret ID.
	MetadataKeyAuthTokenSecret = "env_secret_id_AGENTCTL_AUTH_TOKEN"
	// MetadataKeyBootstrapNonceSecret stores the encrypted Docker bootstrap nonce.
	// It lets the backend re-handshake after a container restart starts a new
	// agentctl process with a fresh auth token.
	MetadataKeyBootstrapNonceSecret = "env_secret_id_AGENTCTL_BOOTSTRAP_NONCE"
	// MetadataKeyContainerControlAuthSecret stores the encrypted agentctl
	// control token owned by a Docker task environment, not an agent session.
	MetadataKeyContainerControlAuthSecret = "env_secret_id_CONTAINER_AGENTCTL_CONTROL_TOKEN"
)

func (m *Manager) persistLaunchedRuntimeSecrets(
	ctx context.Context,
	instance *ExecutorInstance,
	execution *AgentExecution,
) (map[string]runtimeSecretRef, error) {
	if execution.RuntimeName == agentruntime.RuntimeKubernetes {
		return m.persistRequiredKubernetesRuntimeSecrets(ctx, instance, execution)
	}
	return m.persistRuntimeSecrets(ctx, instance, execution)
}

func (m *Manager) persistRuntimeSecrets(
	ctx context.Context,
	instance *ExecutorInstance,
	execution *AgentExecution,
) (map[string]runtimeSecretRef, error) {
	if instance == nil || execution == nil {
		return nil, errors.New("persist runtime secrets: runtime identity is unavailable")
	}
	values := []struct{ key, value string }{
		{MetadataKeyAuthTokenSecret, instance.AuthToken},
		{MetadataKeyBootstrapNonceSecret, instance.BootstrapNonce},
	}
	docker := instance.ContainerID != "" && isDockerRuntime(execution.RuntimeName)
	if docker {
		values = append(values, struct{ key, value string }{MetadataKeyContainerControlAuthSecret, instance.AuthToken})
	}
	created := make(map[string]runtimeSecretRef, len(values))
	for _, entry := range values {
		if entry.value == "" {
			continue
		}
		ref, err := m.persistRuntimeSecretResult(ctx, instance, execution, entry.key, entry.value)
		if !instance.ReusedWorkspace || !docker || entry.key == MetadataKeyAuthTokenSecret {
			created[entry.key] = ref
		}
		if err != nil {
			return nil, errors.Join(fmt.Errorf("persist runtime secret %s: %w", entry.key, err), m.deleteCreatedRuntimeSecrets(ctx, execution, created))
		}
	}
	return created, nil
}

func (m *Manager) persistRequiredKubernetesRuntimeSecrets(
	ctx context.Context,
	instance *ExecutorInstance,
	execution *AgentExecution,
) (map[string]runtimeSecretRef, error) {
	if m.secretStore == nil {
		return nil, errors.New("persist Kubernetes runtime secrets: secret store is unavailable")
	}
	if instance == nil || strings.TrimSpace(instance.AuthToken) == "" || strings.TrimSpace(instance.BootstrapNonce) == "" {
		return nil, errors.New("persist Kubernetes runtime secrets: auth token and bootstrap nonce are required")
	}
	if getMetadataBool(instance.Metadata, metadataKubernetesTaskOwned) {
		return nil, m.copyKubernetesEnvironmentSecrets(ctx, instance, execution)
	}
	auth, err := m.persistRuntimeSecretResult(ctx, instance, execution, MetadataKeyAuthTokenSecret, instance.AuthToken)
	if err != nil {
		return nil, fmt.Errorf("persist Kubernetes agentctl auth token: %w", err)
	}
	nonce, err := m.persistRuntimeSecretResult(ctx, instance, execution, MetadataKeyBootstrapNonceSecret, instance.BootstrapNonce)
	created := map[string]runtimeSecretRef{MetadataKeyAuthTokenSecret: auth, MetadataKeyBootstrapNonceSecret: nonce}
	if err != nil {
		return nil, errors.Join(fmt.Errorf("persist Kubernetes bootstrap nonce: %w", err), m.deleteCreatedRuntimeSecrets(ctx, execution, created))
	}
	return created, nil
}

func (m *Manager) copyKubernetesEnvironmentSecrets(ctx context.Context, instance *ExecutorInstance, execution *AgentExecution) error {
	record := &models.ExecutorRunning{TaskID: instance.TaskID, Runtime: agentruntime.RuntimeKubernetes, Metadata: instance.Metadata}
	environment, err := m.kubernetesRuntimeEnvironment(ctx, record)
	if err != nil {
		return err
	}
	if environment == nil {
		return errRuntimeSecretOwner
	}
	for _, key := range []string{MetadataKeyAuthTokenSecret, MetadataKeyBootstrapNonceSecret} {
		ref, err := kubernetesEnvironmentSecret(environment, key)
		if err != nil {
			return err
		}
		if ref.id == "" || ref.id != getMetadataString(instance.Metadata, key) {
			return errRuntimeSecretOwner
		}
		if _, err := ref.reveal(ctx, m.secretStore); err != nil {
			return err
		}
		execution.setMetadataValue(key, ref.id)
	}
	return nil
}

func (m *Manager) persistRuntimeSecretResult(
	ctx context.Context,
	instance *ExecutorInstance,
	execution *AgentExecution,
	key, value string,
) (runtimeSecretRef, error) {
	if instance == nil || execution == nil || m.secretStore == nil {
		return runtimeSecretRef{}, errors.New("runtime secret persistence is unavailable")
	}
	kind := runtimeSecretKind(key)
	owner := sessionRuntimeSecretOwner(execution.RuntimeName, instance.InstanceID, instance.Metadata)
	if isDockerRuntime(execution.RuntimeName) && instance.ContainerID != "" && (key == MetadataKeyContainerControlAuthSecret || key == MetadataKeyBootstrapNonceSecret) {
		owner = instance.ContainerID
	}
	ref, err := ownedRuntimeSecret(kubernetesRuntimeSecretID(owner, kind), owner, kind)
	if err != nil {
		return runtimeSecretRef{}, err
	}
	name := fmt.Sprintf("%s-%s", kind, truncateID(owner, 12))
	created, err := storeRuntimeSecret(ctx, m.secretStore, ref, name, value, true)
	if err != nil {
		return runtimeSecretRef{}, err
	}
	execution.setMetadataValue(key, ref.id)
	if created {
		return ref, nil
	}
	return runtimeSecretRef{}, nil
}

func (m *Manager) deleteCreatedRuntimeSecrets(
	ctx context.Context,
	execution *AgentExecution,
	created map[string]runtimeSecretRef,
) error {
	var deleteErrs []error
	for key, ref := range created {
		if ref.id == "" {
			continue
		}
		if err := ref.erase(ctx, m.secretStore); err != nil {
			deleteErrs = append(deleteErrs, fmt.Errorf("delete %s: %w", key, err))
			continue
		}
		if execution.metadataString(key) == ref.id {
			execution.deleteMetadataValues(key)
		}
	}
	return errors.Join(deleteErrs...)
}

func kubernetesRuntimeSecretID(resourceInstanceID, kind string) string {
	return runtimeSecretIDPrefix + strings.TrimSpace(resourceInstanceID) + ":" + kind
}

func isProvisionalKubernetesInventory(metadata map[string]interface{}) bool {
	switch getMetadataString(metadata, MetadataKeyKubernetesInventoryState) {
	case KubernetesInventoryStatePVCCreated,
		KubernetesInventoryStatePVCAdmitted,
		KubernetesInventoryStatePodCreated,
		KubernetesInventoryStatePodAdmitted:
		return true
	default:
		return false
	}
}

// truncateID safely truncates an ID string to maxLen characters.
func truncateID(id string, maxLen int) string {
	if len(id) <= maxLen {
		return id
	}
	return id[:maxLen]
}
