// Package executor manages agent execution for tasks.
package executor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/runtime/agentctl"
	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/mcpmode"
	"github.com/kandev/kandev/internal/executors/authmode"
	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/kandev/kandev/internal/repoclone"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/worktree"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"go.uber.org/zap"
)

// executorStore is the minimal repository interface required by the Executor.
type executorStore interface {
	// Task
	GetTask(ctx context.Context, id string) (*models.Task, error)
	// UpdateTaskStateIfNotArchived atomically transitions state unless the
	// task is archived (archived_at IS NULL). Used instead of a plain
	// unconditional UpdateTaskState for every runtime-driven task-state write
	// (IN_PROGRESS on start/resume, FAILED on launch error) so a late write
	// can never race an archive that lands after an earlier (non-transactional)
	// archived-state check. Returns the pre-update state and whether a row
	// was modified.
	UpdateTaskStateIfNotArchived(ctx context.Context, id string, state v1.TaskState) (v1.TaskState, bool, error)
	// UpdateTaskStateIfCurrentIn atomically transitions state only when the
	// current state is in allowed AND the task is not archived (archived_at
	// IS NULL). Used instead of UpdateTaskState for guarded REVIEW writes so
	// a late write can never race an archive that lands after an earlier
	// (non-transactional) archived-state check. Returns the pre-update state
	// and whether a row was modified.
	UpdateTaskStateIfCurrentIn(ctx context.Context, id string, state v1.TaskState, allowed []v1.TaskState) (v1.TaskState, bool, error)
	// Task↔repo junction
	GetPrimaryTaskRepository(ctx context.Context, taskID string) (*models.TaskRepository, error)
	ListTaskRepositories(ctx context.Context, taskID string) ([]*models.TaskRepository, error)
	ListTaskWorkspaceFolders(ctx context.Context, taskID string) ([]*models.TaskWorkspaceFolder, error)
	// Session
	CreateTaskSession(ctx context.Context, session *models.TaskSession) error
	GetTaskSession(ctx context.Context, id string) (*models.TaskSession, error)
	GetTurn(ctx context.Context, id string) (*models.Turn, error)
	SetSessionMetadataKey(ctx context.Context, sessionID, key string, value interface{}) error
	UpdateTaskSession(ctx context.Context, session *models.TaskSession) error
	UpdateTaskSessionIfCurrentState(ctx context.Context, session *models.TaskSession, expected models.TaskSessionState) (bool, error)
	// UpdateTaskSessionStateIfCurrent transitions only the state-related
	// columns (state, error_message, completed_at, updated_at) guarded by a
	// CAS on the row's current state. Prefer this over
	// UpdateTaskSessionIfCurrentState for a pure state transition: the latter
	// writes the full row from the caller's (possibly stale) in-memory copy,
	// which can silently revert a concurrent update to unrelated fields
	// (profile snapshot, routing, execution identifiers) that landed between
	// the caller's read and its write.
	UpdateTaskSessionStateIfCurrent(ctx context.Context, id string, expected, status models.TaskSessionState, errorMessage string) (bool, time.Time, error)
	UpdateTaskSessionState(ctx context.Context, id string, state models.TaskSessionState, errorMessage string) error
	UpdateTaskSessionBaseCommit(ctx context.Context, id string, baseCommitSHA string) error
	GetTaskSessionByTaskAndAgent(ctx context.Context, taskID, agentInstanceID string) (*models.TaskSession, error)
	SetSessionPrimary(ctx context.Context, sessionID string) error
	ListActiveTaskSessions(ctx context.Context) ([]*models.TaskSession, error)
	ListActiveTaskSessionsByTaskID(ctx context.Context, taskID string) ([]*models.TaskSession, error)
	// Session worktree projections (owned by the task environment)
	ListTaskSessionWorktrees(ctx context.Context, sessionID string) ([]*models.TaskEnvironmentRepo, error)
	// Repository entity
	GetRepository(ctx context.Context, id string) (*models.Repository, error)
	// Executor
	GetExecutor(ctx context.Context, id string) (*models.Executor, error)
	GetExecutorProfile(ctx context.Context, id string) (*models.ExecutorProfile, error)
	GetExecutorRunningBySessionID(ctx context.Context, sessionID string) (*models.ExecutorRunning, error)
	ListExecutorsRunningByTaskID(ctx context.Context, taskID string) ([]*models.ExecutorRunning, error)
	UpsertExecutorRunning(ctx context.Context, running *models.ExecutorRunning) error
	HasExecutorRunningRow(ctx context.Context, sessionID string) (bool, error)
	DeleteExecutorRunningBySessionID(ctx context.Context, sessionID string) error
	UpdateExecutorRunningStatus(ctx context.Context, sessionID, status string) error
	// Workspace
	GetWorkspace(ctx context.Context, id string) (*models.Workspace, error)
	// Task environment
	GetTaskEnvironment(ctx context.Context, id string) (*models.TaskEnvironment, error)
	GetTaskEnvironmentByTaskID(ctx context.Context, taskID string) (*models.TaskEnvironment, error)
	CreateTaskEnvironment(ctx context.Context, env *models.TaskEnvironment) error
	UpdateTaskEnvironment(ctx context.Context, env *models.TaskEnvironment) error
	CreateTaskEnvironmentRepo(ctx context.Context, repo *models.TaskEnvironmentRepo) error
	ListTaskEnvironmentRepos(ctx context.Context, envID string) ([]*models.TaskEnvironmentRepo, error)
	UpdateTaskEnvironmentRepo(ctx context.Context, repo *models.TaskEnvironmentRepo) error
	// Session history + plan (for context handover)
	ListTaskSessions(ctx context.Context, taskID string) ([]*models.TaskSession, error)
	GetTaskPlan(ctx context.Context, taskID string) (*models.TaskPlan, error)
}

type AgentProjectContextPathResolver func(context.Context, string) (string, error)

// AgentProjectDelegationPolicyResolver returns the backend-owned enforced
// delegation policy for a project coordinator launch.
type AgentProjectDelegationPolicyResolver func(
	context.Context, string, string, string,
) (*mcpprofile.ProjectDelegationPolicy, error)

// sessionMetadataKeyStateSetter is an optional repository capability. Legacy
// test stores can keep their existing metadata API, while the SQL repository
// can guard recovery markers against a concurrent stop or archive.
type sessionMetadataKeyStateSetter interface {
	SetSessionMetadataKeyIfState(
		ctx context.Context,
		sessionID, key string,
		value interface{},
		expectedState models.TaskSessionState,
	) (bool, error)
}

// bootstrapFailureCommitter is the atomic repository boundary for an
// asynchronous process-start failure. The expected state and error stamp are
// captured immediately before the commit; the repository must also require
// the execution row to still carry agentExecutionID before changing either
// metadata or session state.
type bootstrapFailureCommitter interface {
	CommitBootstrapFailureIfCurrentExecution(
		ctx context.Context,
		taskID, sessionID, agentExecutionID string,
		expectedState models.TaskSessionState,
		expectedStamp string,
		errorValue models.LastAgentError,
	) (changed bool, updatedAt time.Time, err error)
}

type bootstrapFailureAttemptCommitter interface {
	CommitBootstrapFailureIfCurrentAttempt(
		ctx context.Context,
		taskID, sessionID, agentExecutionID string,
		expectedState models.TaskSessionState,
		expectedStamp string,
		expectedStartAttemptID string,
		errorValue models.LastAgentError,
	) (changed bool, updatedAt time.Time, err error)
}

// officeTaskSessionCreator lets repositories make Office-session origin
// selection part of the insert transaction. Test and legacy stores can omit
// it; the executor keeps a per-task fallback lock for those implementations.
type officeTaskSessionCreator interface {
	CreateOfficeTaskSession(context.Context, *models.TaskSession) error
}

// initialRuntimeSeedTaskSessionCreator lets repositories claim the launch-only
// runtime seed and create the session in one transaction. Test and legacy
// stores can omit it; the executor keeps its existing best-effort fallback.
type initialRuntimeSeedTaskSessionCreator interface {
	CreateTaskSessionWithInitialRuntimeSeed(context.Context, *models.TaskSession) error
}

// Workflow-route-aware creators keep a prepared destination record in the
// same transaction as session insertion. Repositories that do not expose the
// specialized workspace variants retain the legacy creation path for tests
// and older adapters.
type workflowSessionRouteTaskSessionCreator interface {
	CreateTaskSessionWithWorkflowSessionRoute(context.Context, *models.TaskSession, *models.WorkflowSessionRoute) error
}

type initialRuntimeSeedWorkflowRouteTaskSessionCreator interface {
	CreateTaskSessionWithInitialRuntimeSeedAndWorkflowRoute(context.Context, *models.TaskSession, *models.WorkflowSessionRoute) error
}

type workspaceBindingWorkflowRouteTaskSessionCreator interface {
	CreateTaskSessionWithWorkspaceBindingAndWorkflowRoute(context.Context, *models.TaskSession, *models.TaskEnvironment, *models.WorkflowSessionRoute) error
}

type sharedGroupWorkspaceBindingWorkflowRouteTaskSessionCreator interface {
	CreateTaskSessionWithSharedGroupWorkspaceBindingAndWorkflowRoute(context.Context, *models.TaskSession, *models.TaskEnvironment, string, *models.WorkflowSessionRoute) error
}

// taskEnvironmentMaterializationFinalizer publishes a successfully prepared
// canonical environment only after its complete repository inventory is saved.
// It is kept narrow so legacy test stores retain the existing fallback path.
type taskEnvironmentMaterializationFinalizer interface {
	FinalizeTaskEnvironmentMaterialization(context.Context, *models.TaskEnvironment, []*models.TaskEnvironmentRepo, string) error
}

// taskEnvironmentMaterializationReleaser stores failed for the creating
// environment that a session still owns. A claim that another session took
// over is left alone. Legacy test stores without it keep the full-row update.
type taskEnvironmentMaterializationReleaser interface {
	FailTaskEnvironmentMaterialization(context.Context, string) (bool, error)
}

// failedTaskEnvironmentReelector makes a session the owner of a failed task
// environment that never created anything physical. Legacy test stores without
// it keep refusing failed environments.
type failedTaskEnvironmentReelector interface {
	ReelectFailedTaskEnvironmentMaterialization(context.Context, string, string) (bool, error)
}

// taskEnvironmentTransitionPersister commits an existing environment rebind
// and its repository inventory as one durable operation. Legacy adapters may
// omit it and use the compatibility persistence path in executor_execute.go.
type taskEnvironmentTransitionPersister interface {
	PersistTaskEnvironmentTransition(context.Context, *models.TaskEnvironment, []*models.TaskEnvironmentRepo, bool) error
}

// taskEnvironmentTaskDirNameStamper claims the stable task-root identity on a
// shared environment without rewriting unrelated environment fields. It is
// optional so lightweight test and legacy stores can retain the compatibility
// path in executor_execute.go.
type taskEnvironmentTaskDirNameStamper interface {
	SetTaskEnvironmentTaskDirNameIfEmpty(context.Context, string, string) (bool, error)
}

// workspaceBindingTaskSessionCreator elects the single materializing session
// and inserts its creating environment in the same transaction as the session.
// It is optional for lightweight test/legacy stores; production repositories
// must implement it so a concurrent sibling cannot enter lifecycle setup
// without a durable canonical workspace binding.
type workspaceBindingTaskSessionCreator interface {
	CreateTaskSessionWithWorkspaceBinding(context.Context, *models.TaskSession, *models.TaskEnvironment) error
}

// sharedGroupWorkspaceBindingTaskSessionCreator elects the sole first
// materializer for a shared workspace group while inserting its session and
// creating environment. Later members observe the same durable claim instead
// of independently creating task-local workspaces.
type sharedGroupWorkspaceBindingTaskSessionCreator interface {
	CreateTaskSessionWithSharedGroupWorkspaceBinding(context.Context, *models.TaskSession, *models.TaskEnvironment, string) error
}

type inheritedTaskEnvironmentTransitionClaimer interface {
	ClaimInheritedTaskEnvironmentTransition(
		context.Context,
		string,
		string,
		string,
		string,
		string,
		string,
	) (*models.TaskEnvironment, bool, bool, error)
}

type primarySessionTaskStateStore interface {
	UpdateTaskStateIfPrimarySessionState(
		context.Context,
		string,
		string,
		models.TaskSessionState,
		v1.TaskState,
	) (v1.TaskState, bool, error)
}

// Common errors
const defaultBaseBranch = "main"

var (
	ErrNoAgentProfileID          = errors.New("task has no agent_profile_id configured")
	ErrExecutionNotFound         = errors.New("execution not found")
	ErrSessionDeletionInProgress = errors.New("session deletion in progress")
	ErrExecutionAlreadyRunning   = errors.New("execution already running")
	ErrNoCloneURL                = errors.New("repository has no clone URL: provider owner and name are required")
	ErrTaskArchived              = errors.New("task is archived")
	// ErrTaskCleanupActive is the lifecycle admission sentinel for a durable cleanup conflict.
	ErrTaskCleanupActive   = lifecycle.ErrTaskCleanupActive
	ErrStaleExecution      = errors.New("stale execution: no live execution in memory")
	ErrAgentCommandMissing = errors.New("existing execution has no agent command configured")
	// ErrExecutorActorUnavailable means executor admission could not establish
	// the user a resume must launch as, so the resume fails closed instead of
	// launching without an identity.
	ErrExecutorActorUnavailable = errors.New("resume requires an executor actor, but none is available")
	// ErrSessionAdvancedToRunning reports that another launch advanced the
	// session before this launch could persist its prepared runtime data.
	ErrSessionAdvancedToRunning = errors.New("session state advanced to RUNNING before runtime persistence")
	// ErrSessionStateSuperseded means a runtime registered successfully, but a
	// concurrent terminal session transition won the persistence race. Callers
	// must not start the process and must arbitrate exact-execution teardown
	// ownership before deciding whether to force-stop the registered runtime.
	ErrSessionStateSuperseded   = errors.New("session state superseded by terminal transition")
	errSessionAdvancedToRunning = ErrSessionAdvancedToRunning
	// ErrSessionStateChangedBeforeStart means another path moved the session
	// to a different non-terminal state that owns no agent (CREATED or
	// WAITING_FOR_INPUT) before this start persisted STARTING. The start did
	// not run an agent and is not a launch failure.
	ErrSessionStateChangedBeforeStart = errors.New("session state changed by another path before start persistence")
	// ErrOrphanRecoveryIncomplete means StopByTaskID stopped every session it
	// found but could not load at least one registry-only orphan's row, so the
	// task-scoped stop is not fully confirmed. Callers that already observed a
	// successful stop should log this rather than treat it as a hard failure;
	// it stays distinguishable from ErrExecutionNotFound so a retry keeps
	// happening instead of being reported as a false all-clear.
	ErrOrphanRecoveryIncomplete = errors.New("orphaned execution recovery incomplete")
)

// SessionStateSupersededError records the terminal state that rejected a
// stale runtime persistence write.
type SessionStateSupersededError struct {
	SessionID string
	State     models.TaskSessionState
}

func (e *SessionStateSupersededError) Error() string {
	return fmt.Sprintf("%s: session %s is %s", ErrSessionStateSuperseded, e.SessionID, e.State)
}

func (e *SessionStateSupersededError) Unwrap() error { return ErrSessionStateSuperseded }

// ErrSessionStateSwitched means a concurrent workflow session switch took
// ownership of the session before this launch could persist its runtime data.
// The session is still live under the new owner, so the losing launch exits
// without failing the task.
var ErrSessionStateSwitched = errors.New("session taken over by a concurrent workflow session switch")

// SessionStateSwitchedError records the state a workflow session switch left
// behind when it superseded a stale launch.
type SessionStateSwitchedError struct {
	SessionID string
	State     models.TaskSessionState
}

func (e *SessionStateSwitchedError) Error() string {
	return fmt.Sprintf("%s: session %s is %s", ErrSessionStateSwitched, e.SessionID, e.State)
}

func (e *SessionStateSwitchedError) Unwrap() error { return ErrSessionStateSwitched }

// IsSessionStateSwitched reports whether err is a launch that lost its session
// to a concurrent workflow session switch.
func IsSessionStateSwitched(err error) bool {
	return errors.Is(err, ErrSessionStateSwitched)
}

// PromptResult contains the result of a prompt operation
type PromptResult struct {
	StopReason   string // The reason the agent stopped (e.g., "end_turn")
	AgentMessage string // The agent's accumulated response message
}

// ProbeResult re-exports client.ProbeResult so callers above this package
// (e.g. internal/orchestrator) can reference it without a direct import of
// internal/agent/runtime/agentctl, which is restricted to this package and
// internal/agent/runtime/ (see ARCH-RUNTIME-IMPORT).
type ProbeResult = client.ProbeResult

const (
	ProbeResultLive    = client.ProbeResultLive
	ProbeResultSettled = client.ProbeResultSettled
	ProbeResultUnknown = client.ProbeResultUnknown
)

// ErrAgentctlClientUnavailable indicates that a session's execution is being
// replaced and its agentctl client is not currently available.
var ErrAgentctlClientUnavailable = errors.New("agentctl client not available")

// AgentManagerClient is an interface for the Agent Manager service
// This will be implemented via gRPC or HTTP client
type AgentManagerClient interface {
	// LaunchAgent creates a new agentctl instance for a task (agent not started yet)
	LaunchAgent(ctx context.Context, req *LaunchAgentRequest) (*LaunchAgentResponse, error)

	// StartAgentProcess starts the agent subprocess for an execution.
	// The command is built internally based on the execution's agent profile.
	StartAgentProcess(ctx context.Context, agentExecutionID string) error

	// IsAgentCommandConfigured reports whether an execution is ready for
	// StartAgentProcess or still needs workspace-only promotion via LaunchAgent.
	IsAgentCommandConfigured(agentExecutionID string) bool

	// StopAgent stops a running agent
	StopAgent(ctx context.Context, agentExecutionID string, force bool) error
	StopAgentWithReason(ctx context.Context, agentExecutionID string, reason string, force bool) error

	// PromptAgent sends a prompt to a running agent
	// Returns PromptResult indicating if the agent needs input
	// Attachments (images) are passed to the agent if provided
	// When dispatchOnly is true, returns once the prompt is accepted by agentctl
	// without waiting for the agent's turn to complete.
	PromptAgent(ctx context.Context, agentExecutionID string, prompt string, attachments []v1.MessageAttachment, dispatchOnly bool) (*PromptResult, error)

	// CancelAgent interrupts the current agent turn without terminating the process.
	CancelAgent(ctx context.Context, sessionID string) error

	// RespondToPermission sends a response to a permission request
	RespondToPermissionBySessionID(ctx context.Context, sessionID, pendingID, optionID string, cancelled bool) error
	ListPendingPermissionsBySessionID(ctx context.Context, sessionID string) ([]streams.PendingAgentPermission, error)
	ResolvePermissionBySessionID(ctx context.Context, sessionID, requestID, pendingID, optionID string) (*streams.PermissionResolveResponse, error)
	CancelPermissionBySessionID(ctx context.Context, sessionID, requestID, pendingID string) (*streams.PermissionCancelResponse, error)

	// ProbeBackgroundWorkloads samples a session's agent process for
	// background-workload liveness (spec docs/specs/disambiguate-waiting/spec.md).
	// No timeout is applied here — the caller wraps ctx with the probe budget.
	ProbeBackgroundWorkloads(ctx context.Context, sessionID string) (client.ProbeResult, error)

	// IsAgentRunningForSession checks if an agent is actually running for a session
	// This probes the actual agent (Docker container or standalone process) rather than relying on cached state
	IsAgentRunningForSession(ctx context.Context, sessionID string) bool

	// IsAgentReadyForPrompt checks if the session can accept an immediate prompt.
	// This is stricter than IsAgentRunningForSession because ACP sessions can be
	// running before session initialization and stream setup have completed.
	IsAgentReadyForPrompt(ctx context.Context, sessionID string) bool

	// ResolveAgentProfile resolves an agent profile ID to profile information
	ResolveAgentProfile(ctx context.Context, profileID string) (*AgentProfileInfo, error)

	// SetExecutionDescription updates the task description in an existing execution's metadata.
	// Used when starting an agent on a session whose workspace was already launched.
	SetExecutionDescription(ctx context.Context, agentExecutionID string, description string) error

	// SetExecutionEnv updates per-run env vars in an existing execution before subprocess start.
	SetExecutionEnv(ctx context.Context, agentExecutionID string, env map[string]string) error

	// SetMcpMode changes the MCP tool mode on an existing execution's agentctl instance.
	// Used when a session transitions to config mode after the workspace was prepared with default mode.
	SetMcpMode(ctx context.Context, executionID string, mode string) error

	// RestartAgentProcess stops the agent subprocess and starts a fresh one with a new ACP session,
	// clearing the agent's conversation context. The execution environment (container/agentctl) is preserved.
	RestartAgentProcess(ctx context.Context, agentExecutionID string) error

	// ResetAgentContext resets the agent's conversation context using the fastest available strategy.
	// For ACP agents, this creates a new session without restarting the process.
	// For other agents, this falls back to RestartAgentProcess.
	ResetAgentContext(ctx context.Context, agentExecutionID string) error

	// SetSessionModelBySessionID attempts an in-place model switch via ACP model selection.
	// Returns an error if the agent doesn't support in-place model switching.
	SetSessionModelBySessionID(ctx context.Context, sessionID, modelID string) error

	// SetSessionModeBySessionID applies a session permission mode (e.g. "default",
	// "acceptEdits") to the running agent via ACP session/set_mode. Returns an
	// error when no agent is running for the session. See issue #1183.
	SetSessionModeBySessionID(ctx context.Context, sessionID, modeID string) error

	// WasSessionInitialized reports whether the given execution completed session initialization.
	// Used to distinguish launch-phase failures from normal prompt failures.
	WasSessionInitialized(executionID string) bool

	// GetSessionAuthMethods returns cached auth methods for a session's execution.
	// Used to include auth method hints in error recovery messages.
	GetSessionAuthMethods(sessionID string) []streams.AuthMethodInfo

	// IsPassthroughSession checks if the given session is running in passthrough (PTY) mode.
	IsPassthroughSession(ctx context.Context, sessionID string) bool

	// WritePassthroughStdin writes data to the agent's PTY stdin for passthrough sessions.
	WritePassthroughStdin(ctx context.Context, sessionID string, data string) error

	// ResolvePassthroughConfig returns the resolved PassthroughConfig for a session's agent.
	// Used by the orchestrator to route chat-compose prompts and Stop button presses into
	// the agent's PTY stdin (with the correct submit sequence) instead of through ACP.
	ResolvePassthroughConfig(ctx context.Context, sessionID string) (agents.PassthroughConfig, error)

	// MarkPassthroughRunning marks a passthrough execution as running.
	MarkPassthroughRunning(sessionID string) error

	// GetRemoteRuntimeStatusBySession returns remote runtime status metadata for a session
	// (used by UI cloud indicators). Returns nil,nil when unavailable.
	GetRemoteRuntimeStatusBySession(ctx context.Context, sessionID string) (*RemoteRuntimeStatus, error)

	// PollRemoteStatusForRecords performs a one-time remote status poll for the given
	// executor records. Used during startup to populate remote status cache before any
	// sessions are lazily resumed.
	PollRemoteStatusForRecords(ctx context.Context, records []RemoteStatusPollRequest)

	// CleanupStaleExecutionBySessionID stops the runtime instance and removes a stale
	// execution from the in-memory tracking store. Used when the agent process has
	// exited but the execution entry was not cleaned up (e.g. prepared workspace
	// where agent was never started, or session resume after crash).
	CleanupStaleExecutionBySessionID(ctx context.Context, sessionID string) error

	// EnsureWorkspaceExecutionForSession ensures an agentctl execution exists for a
	// session so that workspace operations (file tree, terminals, git) are accessible.
	// Used for restoring workspace access on terminal-state sessions.
	EnsureWorkspaceExecutionForSession(ctx context.Context, taskID, sessionID string) error

	// GetExecutionIDForSession returns the execution ID for a session from the
	// in-memory execution store. Returns empty string and error if not found.
	// Used to detect stale AgentExecutionID values in the database after restart.
	GetExecutionIDForSession(ctx context.Context, sessionID string) (string, error)

	// ListExecutionsForTask returns a snapshot of the session and execution IDs
	// registered in-memory for taskID, independent of persisted session state.
	// StopByTaskID uses the paired IDs to recover a registered execution whose
	// session row is already terminal in the database (for example, FAILED
	// after a never-started stall whose teardown attempt failed).
	ListExecutionsForTask(taskID string) []lifecycle.ExecutionReference

	// GetGitLog retrieves the git log for a session from baseCommit to HEAD.
	// If targetBranch is provided, uses dynamic merge-base calculation for accurate filtering.
	// Used for archive snapshot capture. Returns nil, nil if no execution exists.
	GetGitLog(ctx context.Context, sessionID, baseCommit string, limit int, targetBranch string) (*client.GitLogResult, error)

	// GetCumulativeDiff retrieves the cumulative diff for a session from baseCommit to the
	// working tree (including uncommitted/unstaged changes). Used for archive snapshot capture.
	// Note: archive snapshots will capture uncommitted working-tree state.
	// Returns nil, nil if no execution exists.
	GetCumulativeDiff(ctx context.Context, sessionID, baseCommit string) (*client.CumulativeDiffResult, error)

	// GetGitStatus retrieves the current (cached) git status for a session.
	// Returns nil, nil if no execution exists.
	GetGitStatus(ctx context.Context, sessionID string) (*client.GitStatusResult, error)

	// GetGitStatusFresh retrieves a fresh (non-cached) git status for a session.
	// Bypasses the workspace tracker's poll cache. Use after the agent commits.
	// Returns nil, nil if no execution exists.
	GetGitStatusFresh(ctx context.Context, sessionID string) (*client.GitStatusResult, error)

	// WaitForAgentctlReady waits for the agentctl HTTP server to be ready for a session.
	// This must be called before other agentctl operations (git status, shell, etc.).
	WaitForAgentctlReady(ctx context.Context, sessionID string) error
}

type gitStatusDetailsReader interface {
	GetGitStatusWithDetails(context.Context, string) (*client.GitStatusResult, error)
}

func getGitStatusWithDetails(ctx context.Context, manager AgentManagerClient, sessionID string) (*client.GitStatusResult, error) {
	if reader, ok := manager.(gitStatusDetailsReader); ok {
		return reader.GetGitStatusWithDetails(ctx, sessionID)
	}
	return manager.GetGitStatusFresh(ctx, sessionID)
}

const (
	baseCommitStatusAttempts   = 3
	baseCommitStatusRetryDelay = 500 * time.Millisecond

	gitStatusDetailsUnavailableCode = "details_unavailable"
)

// readBaseCommitStatus reads the enriched status for the launch baseline. A
// workspace that changes during the read yields complete files without details,
// so only that result is read again, a bounded number of times.
func (e *Executor) readBaseCommitStatus(ctx context.Context, sessionID string) (*client.GitStatusResult, error) {
	for attempt := 1; ; attempt++ {
		status, err := getGitStatusWithDetails(ctx, e.agentManager, sessionID)
		if status == nil || status.ErrorCode != gitStatusDetailsUnavailableCode || attempt == baseCommitStatusAttempts {
			return status, err
		}
		e.logger.Debug("git status details unavailable for base commit capture, reading again",
			zap.String("session_id", sessionID),
			zap.Int("attempt", attempt))
		select {
		case <-ctx.Done():
			return status, ctx.Err()
		case <-time.After(baseCommitStatusRetryDelay):
		}
	}
}

// PromptTurnIDSetter is an optional lifecycle capability. Keeping it out of
// AgentManagerClient lets test and legacy adapters continue to work while the
// production lifecycle carries durable turn identity with completion events.
type PromptTurnIDSetter interface {
	SetPromptTurnID(ctx context.Context, agentExecutionID, turnID string) error
}

// WorkflowInvocationSetter binds a workflow-stamped turn to a dedicated MCP
// endpoint before its prompt is dispatched.
type WorkflowInvocationSetter interface {
	SetWorkflowInvocationID(ctx context.Context, agentExecutionID, turnID string) error
}

// OfficeWakeBinder transfers the winning scheduler launch to a retained workspace.
type OfficeWakeBinder interface {
	BindOfficeWake(ctx context.Context, executionID, runID, turnID, prompt string) error
}

// InitialDeliverySubmissionIDSetter binds a persisted first message to a
// prepared execution before the harness process can receive its initial prompt.
type InitialDeliverySubmissionIDSetter interface {
	SetInitialDeliverySubmissionID(ctx context.Context, agentExecutionID, submissionID string) error
}

// RemoteRuntimeStatus mirrors runtime status details needed by orchestrator/UI.
type RemoteRuntimeStatus struct {
	RuntimeName   agentruntime.Runtime
	RemoteName    string
	State         string
	CreatedAt     *time.Time
	LastCheckedAt time.Time
	ErrorMessage  string
}

// RemoteStatusPollRequest contains the fields from ExecutorRunning needed for remote status polling.
type RemoteStatusPollRequest struct {
	TaskID           string
	SessionID        string
	Runtime          agentruntime.Runtime
	AgentExecutionID string
	ContainerID      string
	Metadata         map[string]interface{}
}

// AgentProfileInfo contains resolved profile information
type AgentProfileInfo struct {
	ExecutionGrade             string
	ProfileID                  string
	ProfileName                string
	AgentID                    string
	AgentName                  string
	Model                      string
	Mode                       string
	FallbackModel              string
	AutoFallback               bool
	RequireExactModel          bool
	ConfigOptions              map[string]string
	AutoApprove                bool
	DangerouslySkipPermissions bool
	CLIPassthrough             bool
	NativeSessionResume        bool // Agent supports ACP session/load for resume
	SupportsMCP                bool
	// EnvVars carries profile definitions, including only opaque SecretID
	// references for secret-backed values. The executor uses credential-store
	// selection variables before probing the optional host bridge.
	EnvVars []models.ProfileEnvVar
}

// LaunchAgentRequest contains parameters for launching an agent
type LaunchAgentRequest struct {
	// ResumePassthrough selects conversation resume independently of runtime ownership.
	ResumePassthrough            bool
	RequiredNativeConversationID string
	RuntimeAdapterVersion        string
	InterruptedSubmissionID      string
	InterruptedStreamID          string
	InterruptedHarnessGeneration uint64
	// RestartSynthesizedRestore advances the current native generation for a
	// silent restart whose block never bound a delivery submission or stream.
	RestartSynthesizedRestore bool
	CandidateExecutionID      string
	OnExecutionAllocated      func(context.Context, string) error

	TaskID string
	// OwnerUserID is the authenticated application owner used for reusable
	// repair identity. It is resolved from the actor or workspace owner and is
	// never derived from child environment values.
	OwnerUserID           string
	TaskScope             lifecycle.TaskLaunchScope
	SessionSettingsPolicy ResumeSettingsPolicy
	WorkspaceID           string // Kandev workspace ID — used to build scratch dir for repo-less tasks
	SessionID             string
	scratchCLIExecutorID  string
	TaskEnvironmentID     string // Env owning this session (shared across sessions in the same task)
	// CausingRunID is the trusted Office run that initiated this task-owned
	// launch. It is lifecycle metadata, not runtime ownership identity.
	CausingRunID string
	// WorkspaceReuseRequired selects attach-only preparation of an already-ready
	// task environment. It must never be inferred from a sibling execution ID.
	WorkspaceReuseRequired bool
	// TaskEnvironmentProvisioned reports that the launch provisions the
	// session's task environment because none is persisted.
	TaskEnvironmentProvisioned bool
	// AllowBranchReplacement is granted only by the explicit new-branch recovery
	// action. It permits lifecycle to replace a confirmed missing worktree branch.
	AllowBranchReplacement bool
	// WorkspaceInventoryRecoveryReceipt is an output populated only after the
	// guarded, server-authorized preservation repair succeeds.
	WorkspaceInventoryRecoveryReceipt *models.WorkspaceInventoryRecoveryReceipt
	TaskTitle                         string // Human-readable task title for semantic worktree naming
	AgentProfileID                    string
	TurnID                            string // Durable Kandev turn for the initial prompt, when present
	// ForceContextContinuation bypasses native resume and starts a new native
	// conversation with the bounded prompt in TaskDescription. It is set only
	// by the explicit continue_from_history recovery action.
	ForceContextContinuation bool
	// ReplaceNativeConversation marks an explicit fresh start that replaces a
	// committed native conversation. The launch uses the next harness
	// generation and its own delivery stream.
	ReplaceNativeConversation bool
	// RecoveryAction carries a server-side explicit recovery settlement through
	// the launch boundary. It is never accepted from the client wire request.
	RecoveryAction string
	// OfficeAgentProfileID is the stable Office identity. AgentProfileID stays
	// the concrete execution profile inside the executor for compatibility.
	OfficeAgentProfileID string
	StartAgent           bool // Keep lifecycle activity through initial startup/prompt
	RepositoryURL        string
	Branch               string
	TaskDescription      string                 // Task description to send via ACP prompt
	Attachments          []v1.MessageAttachment // Attachments for the initial prompt (images/files)
	ModelSwitchInput     bool                   // Keep this prompt transient across replacement startup
	ModelSwitchAttemptID string
	Priority             string
	Metadata             map[string]interface{}
	Env                  map[string]string
	// AdditionalSkillSlugs are launch-scoped skills selected by Office.
	AdditionalSkillSlugs []string
	// ApprovedSecretEnvKeys contains repository binding keys that SSH may
	// forward in addition to its managed credential allowlist. Values are
	// still taken only from Env; the key list is the explicit repository grant.
	ApprovedSecretEnvKeys []string
	// EnvironmentDefinitions preserve source identity until lifecycle has added
	// every managed runtime value and can perform the final strict resolution.
	EnvironmentDefinitions        []runtimeenv.Definition
	EnvironmentResolutionRequired bool
	// StateLayout is the session's pinned native state location. Persist is
	// invoked before any lifecycle path may create native state.
	StateLayout        string
	StateLayoutKnown   bool
	PersistStateLayout func(context.Context, string) error
	// DurableStateKeepHashes is the complete authoritative session set for
	// the physical state root this launch may reconcile. An incomplete read
	// leaves it nil and skips the sweep.
	DurableStateKeepHashes   []string
	DurableStateKeepHashesFn func(context.Context) ([]string, error)
	ACPSessionID             string // ACP session ID to resume, if available
	// Durable delivery identity is persisted with the session continuity
	// record and propagated to agentctl for generation fencing.
	DeliveryStreamID            string
	DeliveryJournalSetAsideID   string
	DeliveryIncarnationID       string
	DeliveryHarnessGeneration   uint64
	InitialDeliverySubmissionID string
	// SuppressBootStatusMessage is set only for silent restart restore so
	// startup does not create a lifecycle-only transcript turn.
	SuppressBootStatusMessage bool
	// StartupRoundAttempt marks a launch whose failure an automatic startup
	// retry round reports itself.
	StartupRoundAttempt bool
	// BeforeAgentStart runs inside the executor before it starts the harness.
	// It receives the final prompt after handover context is composed.
	// The callback is never forwarded into the runtime request.
	BeforeAgentStart func(context.Context, string, string) error
	ModelOverride    string            // If set, use this model instead of the profile's model
	ExecutorType     string            // Executor type (e.g., "local", "worktree", "local_docker") - determines runtime
	ExecutorConfig   map[string]string // Executor config (docker_host, git_token, etc.)
	// ExecutorProfileConfig is the authorized executor profile config.
	ExecutorProfileConfig map[string]string
	// ExecutorProfileResolved reports that the config came from an authorized
	// profile. An empty config is then authoritative.
	ExecutorProfileResolved bool
	// ExecutorProfileEnvVars are the authorized executor profile environment
	// declarations used for managed-intent detection.
	ExecutorProfileEnvVars []models.ProfileEnvVar
	// AgentAuthMode is the provisional authentication mode resolved from the
	// executor type and stored profile config.
	AgentAuthMode authmode.Mode
	// AgentAuthModeExplicit distinguishes an explicit managed selection from
	// the legacy implicit default.
	AgentAuthModeExplicit bool
	PreviousExecutionID   string              // Previous execution ID for runtime reconnect
	McpMode               string              // MCP tool mode: "task" (default), "task-title-pending", "config", "office", or "automation"
	McpProviders          []string            // Normalized provider capabilities attached to the task
	McpProfile            *mcpprofile.Context // Backend-owned base surface and additive MCP capabilities
	IsEphemeral           bool                // Ephemeral task (quick chat) — enables fallback workspace creation
	WorkspacePath         string              // Optional host folder for repo-less tasks (overrides scratch fallback)
	OriginalWorkspacePath string              // First agent-visible path used for native restore policy
	WorkspaceLayout       string              // Persisted Worktree agent-root layout
	// NativeWorkspacePath is the recorded agent directory; empty keeps the stored layout.
	NativeWorkspacePath string
	// NativeWorkspaceLayout replaces WorkspaceLayout when NativeWorkspacePath is set.
	NativeWorkspaceLayout string

	// IsPassthrough is the session's mode snapshot (TaskSession.IsPassthrough)
	// at session-creation time. Forwarded to the lifecycle manager so
	// StartAgentProcess routes to the passthrough vs ACP path based on the
	// session's original mode, not on live profile state — preventing
	// existing sessions from getting stranded when a profile's
	// CLIPassthrough flag is toggled after the session was created.
	IsPassthrough bool

	// Setup script from executor profile (runs in execution environment before agent starts)
	SetupScript string
	// EnvironmentSetup carries resolved remote environment setup scripts for
	// this launch. Server-owned; never accepted from clients or persisted in
	// session metadata.
	EnvironmentSetup *lifecycle.EnvironmentSetupLaunch

	// CopyFiles is the per-repository copy_files spec resolved from
	// Repository.CopyFiles. Used by the worktree path (host-side copy via
	// worktree.Manager) and by remote-executor paths (Docker, Sprites)
	// which ship the bytes via agentctl.
	CopyFiles string

	// Worktree configuration for concurrent agent execution
	UseWorktree              bool   // Whether to use a Git worktree for isolation
	WorktreeID               string // Existing worktree ID to reuse (skip creation if set)
	RepositoryID             string // Repository ID for worktree tracking
	TaskRepositoryID         string // Exact task_repositories row for worktree recovery
	RepositoryPath           string // Path to the main repository (for worktree creation)
	BaseBranch               string // Base branch for the worktree (e.g., "main")
	BaseBranchFallbackPolicy models.BaseBranchFallbackPolicy
	IntegrationRef           string // Verified terminal integration target for managed branch compaction
	DefaultBranch            string // Repository's default_branch, used as a fallback when BaseBranch is missing
	CheckoutBranch           string // Branch to fetch and checkout after worktree creation (e.g., PR head branch)
	PRNumber                 int    // GitHub PR number when CheckoutBranch is a PR head; enables refs/pull/<N>/head fetch for fork PRs.
	RemoteContribution       *models.RemoteContribution
	CheckoutOptions          *models.RepositoryCheckoutOptions
	ContributionDestination  *models.ContributionDestination
	ComparisonTarget         *models.ComparisonTarget
	QualifiedPRBase          *models.PRBase
	WorktreeBranchPrefix     string // Branch prefix for worktree branches
	WorktreeBranchTemplate   string // Branch name template for worktree branches
	WorktreeBranchTicket     string // External ticket value for branch templates
	PullBeforeWorktree       bool   // Whether to pull from remote before creating the worktree
	RemoteSyncHandled        bool   // Provider-authenticated origin refresh already completed
	// RefreshRepository is an optional provider-authenticated refresh deferred
	// until worktree materialization. A valid reusable worktree bypasses it.
	RefreshRepository func(context.Context) error
	// RefreshRepositoryWithState is the typed refresh path used to distinguish
	// an authenticated empty remote from an unknown refresh result.
	RefreshRepositoryWithState func(context.Context) (repoclone.RemoteRefState, error)
	RemoteRefState             repoclone.RemoteRefState

	// Task directory mode: place worktree at ~/.kandev/tasks/{TaskDirName}/{RepoName}/
	TaskDirName string // Semantic task directory name (e.g. "fix-bug_ab12")
	RepoName    string // Repository name used as subdirectory inside the task directory
	// BranchSlug, when non-empty, suffixes the top-level single-repo path.
	BranchSlug string
	// BranchIdentitySlug is the stable branch key for top-level single-repo
	// reuse. It may be non-empty when BranchSlug is empty to preserve a flat path.
	BranchIdentitySlug    string
	WorkspaceRelativePath string

	// Repositories carries one entry per repository when the launch is multi-repo.
	// When non-empty it is the source of truth and the legacy single-repo
	// top-level fields above are populated from Repositories[0] for backwards
	// compatibility with code paths that have not yet been updated.
	Repositories     []RepoSpec
	WorkspaceFolders []WorkspaceFolderSpec
	ProjectWorkspace *ProjectWorkspaceAccess
}

type WorkspaceFolderSpec struct {
	Name                  string
	LocalPath             string
	WorkspaceRelativePath string
}

// ProjectWorkspaceAccess grants the project context and isolated task
// repository worktrees to the managed agent runtime.
type ProjectWorkspaceAccess struct {
	ContextPath             string
	Tier                    string
	RepositoryWorktreePaths []string
}

// RepoSpec describes one repository for a multi-repo task launch from the
// orchestrator. Mirrors lifecycle.RepoLaunchSpec; kept as a separate type so
// the orchestrator package does not need to import lifecycle types into its
// public API.
type RepoSpec struct {
	TaskRepositoryID         string
	RepositoryID             string
	RepositoryPath           string
	RepositoryURL            string
	RepoName                 string
	BaseBranch               string
	BaseBranchFallbackPolicy models.BaseBranchFallbackPolicy
	IntegrationRef           string
	DefaultBranch            string // Repository's default_branch, used as fallback when BaseBranch is missing
	CheckoutBranch           string
	PRNumber                 int // GitHub PR number when CheckoutBranch is a PR head; enables refs/pull/<N>/head fetch for fork PRs.
	RemoteContribution       *models.RemoteContribution
	CheckoutOptions          *models.RepositoryCheckoutOptions
	ContributionDestination  *models.ContributionDestination
	ComparisonTarget         *models.ComparisonTarget
	QualifiedPRBase          *models.PRBase
	WorktreeID               string
	// AllowBranchReplacement permits explicit branch replacement for this repo.
	AllowBranchReplacement bool
	WorktreeBranchPrefix   string
	WorktreeBranchTemplate string
	WorktreeBranchTicket   string
	PullBeforeWorktree     bool
	RemoteSyncHandled      bool
	// RefreshRepository is an optional provider-authenticated refresh deferred
	// until worktree materialization. A valid reusable worktree bypasses it.
	RefreshRepository          func(context.Context) error
	RefreshRepositoryWithState func(context.Context) (repoclone.RemoteRefState, error)
	RemoteRefState             repoclone.RemoteRefState
	RepoSetupScript            string
	RepoCleanupScript          string
	CopyFiles                  string
	// BranchSlug, when non-empty, suffixes the repo dir so the same repo can
	// host multiple branch worktrees as siblings within one task. Set by the
	// orchestrator when buildRepoSpecs detects multiple rows sharing a
	// RepositoryID; empty otherwise to preserve the single-branch layout.
	BranchSlug string

	// BranchIdentitySlug is the stable branch key used for worktree reuse and
	// persisted environment metadata. It may be non-empty even when BranchSlug
	// is empty so the primary branch can keep the legacy flat path.
	BranchIdentitySlug string
	// WorkspaceRelativePath is a server-owned destination relative to the task
	// root. It is empty for the legacy repository layout.
	WorkspaceRelativePath string
}

// McpModeConfig activates config-mode MCP tools (workflow steps, agents, MCP
// config, tasks). Used when plan_mode is enabled on a session.
const McpModeConfig = mcpmode.Config

// McpModeTaskTitlePending exposes the task-mode MCP surface plus the one-shot
// title tool while a prompt-first task still has its provisional title.
const McpModeTaskTitlePending = mcpmode.TaskTitlePending

// McpModeOffice restricts the MCP toolset for office (autonomous) agents to
// interaction + plan tools. Office agents manage tasks via the kandev CLI
// (exposed through agentctl + $KANDEV_CLI), not MCP — see
// docs/specs/office/system-design/agents-03.md.
const McpModeOffice = mcpmode.Office

// McpModeAutomation selects the fixed coordinator MCP surface for tasks
// created by a user-configured automation.
const McpModeAutomation = mcpmode.Automation

const McpModeProjectCoordinator = mcpmode.ProjectCoordinator

const McpModeProjectWorker = mcpmode.ProjectWorker

// McpModeCoordinator selects the fixed six-tool MCP surface for a workspace
// coordinator's conversation session
// (docs/specs/coordinator/system-design/copilot.md#principal-and-mode).
const McpModeCoordinator = mcpmode.Coordinator

// McpModeManagedConversation selects the isolated managed-conversation MCP surface.
const McpModeManagedConversation = "managed-conversation"

// LaunchOptions contains optional parameters for LaunchPreparedSession.
type LaunchOptions struct {
	AgentProfileID       string
	OfficeAgentProfileID string
	CausingRunID         string
	ExecutorID           string
	// RequiredSessionState fences a first agent start to the state observed by
	// its workflow dispatcher. Nil keeps the caller's existing start policy.
	RequiredSessionState *models.TaskSessionState
	TurnID               string
	// DeliverySubmissionID binds a persisted direct first message to the
	// initial agentctl prompt.
	DeliverySubmissionID string
	// BeforeAgentStart binds the first-prompt identity after the execution
	// exists. Final payload admission runs after runtime preparation.
	BeforeAgentStart func(context.Context, string, string) error
	// OnExecutionAdmitted runs after the launch path has identified and
	// persisted the execution that will receive this turn, but before its
	// process is started. Callers use this boundary to bind turn-scoped
	// evidence to the execution that actually won admission.
	OnExecutionAdmitted   func(executionID string)
	OnStartAttemptClaimed func(attemptID string)
	// OnInitialPromptAccepted transfers startup ownership after lifecycle reports
	// that the initial prompt was accepted by the provider. OnInitialPromptFailed
	// closes that ownership when delivery fails before acceptance.
	OnInitialPromptAccepted func(executionID string)
	// OnInitialPromptCompleted confirms a saved initial prompt after its first
	// attributable provider output or effect. A successful terminal completion
	// is the fallback when the prompt produced no output or effects.
	OnInitialPromptCompleted    func(executionID string)
	OnInitialPromptFailed       func()
	BeforeInitialPromptDispatch func(context.Context, string, string, []v1.MessageAttachment) error
	Prompt                      string
	PriorACPSession             string // ACP session ID to resume for the same concrete profile
	WorkflowStepID              string
	StartAgent                  bool
	// RefuseIfAgentRunning makes peer-message admission fail closed when the
	// selected session already has an active agent. Other internal launch paths
	// retain their existing workspace reuse behavior.
	RefuseIfAgentRunning bool
	McpMode              string // MCP tool mode: empty task default, McpModeTaskTitlePending, McpModeConfig, McpModeOffice, McpModeAutomation, McpModeCoordinator, or McpModeManagedConversation
	McpProfile           *mcpprofile.Context
	Attachments          []v1.MessageAttachment
	Env                  map[string]string
	// AdditionalSkillSlugs are materialized for this launch in addition to the
	// durable profile selection.
	AdditionalSkillSlugs []string
}

// LaunchContext is the orchestrator-side mirror of the Office launch
// context (prompt, executor selection, workflow step, attachments,
// plan-mode flag, env, profile). Routed launches use this so they
// preserve the Office-built prompt and configuration that the legacy
// path receives via StartTaskWithEnv.
type LaunchContext struct {
	ExecutorID        string
	ExecutorProfileID string
	Priority          string
	CausingRunID      string
	// SessionPrepared binds the Office run to the prepared task session before
	// the first prompt can be dispatched.
	SessionPrepared      func(context.Context, string) error
	Prompt               string
	WorkflowStepID       string
	PlanMode             bool
	Attachments          []v1.MessageAttachment
	Env                  map[string]string
	AdditionalSkillSlugs []string
	// TargetSessionID pins an Office wake to the exact admitted session.
	TargetSessionID string
	// ExcludedProviders are provider IDs excluded from this launch's shared routing decision.
	ExcludedProviders []string
}

// LaunchAgentResponse contains the result of launching an agent
type LaunchAgentResponse struct {
	AgentExecutionID          string
	ContainerID               string
	Status                    v1.AgentStatus
	WorktreeID                string
	WorktreePath              string
	WorktreeBranch            string
	WorktreeBranchOwner       string
	WorktreeIntegrationRef    string
	RequestedBaseBranch       string
	BaseBranch                string
	BaseBranchFallbackWarning string
	WorkspacePath             string // Effective workspace path (may differ from WorktreePath for quick-chat sessions)
	Metadata                  map[string]interface{}
	PrepareResult             *lifecycle.EnvPrepareResult `json:"-"` // Carried from lifecycle.Launch for synchronous persistence

	// Worktrees is the per-repository preparer result list when the launch is
	// multi-repo. Empty for single-repo launches; the legacy WorktreeID/Path/
	// Branch fields above mirror Worktrees[0] in that case.
	Worktrees []RepoWorktreeResult
}

// RepoWorktreeResult mirrors lifecycle.RepoWorktreeResult for the orchestrator
// API surface. One entry per repository prepared during a multi-repo launch.
type RepoWorktreeResult struct {
	TaskRepositoryID          string
	RepositoryID              string
	WorkspaceRelativePath     string
	BranchSlug                string
	WorktreeID                string
	WorktreeBranch            string
	WorktreeBranchOwner       string
	WorktreeIntegrationRef    string
	WorktreePath              string
	MainRepoGitDir            string
	RequestedBaseBranch       string
	BaseBranch                string
	BaseBranchFallbackWarning string
	ErrorMessage              string
}

// TaskExecution tracks an active task execution
type TaskExecution struct {
	TaskID           string
	AgentExecutionID string
	AgentProfileID   string
	TurnID           string
	StartedAt        time.Time
	SessionState     v1.TaskSessionState
	LastUpdate       time.Time
	// SessionID is the database ID of the agent session
	SessionID string
	// Worktree info for the agent
	WorktreePath   string
	WorktreeBranch string
	// PrepareResult carries the env preparation result for deferred persistence
	PrepareResult                     *lifecycle.EnvPrepareResult
	WorkspaceInventoryRecoveryReceipt *models.WorkspaceInventoryRecoveryReceipt
}

// FromTaskSession converts a models.TaskSession to TaskExecution
func FromTaskSession(s *models.TaskSession) *TaskExecution {
	execution := &TaskExecution{
		TaskID:           s.TaskID,
		AgentExecutionID: s.AgentExecutionID,
		AgentProfileID:   s.AgentProfileID,
		StartedAt:        s.StartedAt,
		SessionState:     agentSessionStateToV1(s.State),
		LastUpdate:       s.UpdatedAt,
		SessionID:        s.ID,
	}
	if len(s.Worktrees) > 0 {
		execution.WorktreePath = s.Worktrees[0].WorktreePath
		execution.WorktreeBranch = s.Worktrees[0].WorktreeBranch
	}
	return execution
}

// agentSessionStateToV1 converts models.TaskSessionState to v1.TaskSessionState
func agentSessionStateToV1(state models.TaskSessionState) v1.TaskSessionState {
	return v1.TaskSessionState(state)
}

// TaskStateChangeFunc is called when the executor needs to update a task's state.
// When set, it replaces direct repo.UpdateTaskState calls so the caller can
// publish events (e.g. WebSocket notifications) alongside the DB update.
type TaskStateChangeFunc func(ctx context.Context, taskID string, state v1.TaskState) error

// TaskRuntimeStateReconcileFunc updates task state only while the originating
// session still owns an eligible runtime state.
type TaskRuntimeStateReconcileFunc func(ctx context.Context, taskID, sessionID string, state v1.TaskState) error

// SessionStateChangeFunc is called when the executor needs to update a session's state.
// When set, it replaces direct repo.UpdateTaskSessionState calls so the caller can
// publish events (e.g. WebSocket notifications) alongside the DB update.
type SessionStateChangeFunc func(ctx context.Context, taskID, sessionID string, state models.TaskSessionState, errorMessage string) error

// SessionStateTransitionFunc performs a guarded session-state transition,
// invokes onChanged after persistence but before publication, and reports the
// final observed state.
type SessionStateTransitionFunc func(
	ctx context.Context,
	taskID, sessionID string,
	expectedState *models.TaskSessionState,
	state models.TaskSessionState,
	errorMessage string,
	onChanged func(),
) (changed bool, finalState models.TaskSessionState, err error)

// ResumeCredentialSnapshotRestore describes the prior non-secret Git
// credential-routing value. Present=false removes the key during rollback.
type ResumeCredentialSnapshotRestore struct {
	Value   interface{}
	Present bool
}

// ResumeFailureRollbackRequest contains the immutable attempt identity and
// state projection needed to roll back a failed resume atomically.
type ResumeFailureRollbackRequest struct {
	TaskID             string
	SessionID          string
	AttemptID          string
	ExpectedState      models.TaskSessionState
	NextState          models.TaskSessionState
	ErrorMessage       string
	CredentialSnapshot *ResumeCredentialSnapshotRestore
}

// ResumeFailureRollbackFunc commits an attempt-fenced resume rollback and
// publishes its accepted session transition.
type ResumeFailureRollbackFunc func(context.Context, ResumeFailureRollbackRequest) (bool, error)

// BootstrapFailureTransitionFunc atomically commits a bootstrap error and
// its FAILED session transition, then publishes the accepted transition.
// expectedState, expectedStamp, and expectedStartAttemptID come from the
// executor's final ownership read and are checked again by the repository commit.
type BootstrapFailureTransitionFunc func(
	ctx context.Context,
	taskID, sessionID, agentExecutionID string,
	expectedState models.TaskSessionState,
	expectedStamp string,
	expectedStartAttemptID string,
	errorValue models.LastAgentError,
) (changed bool, finalState models.TaskSessionState, err error)

// BootstrapFailureMessageRepairFunc retries the idempotent transcript write
// after the state admission has already succeeded. The repair is deliberately
// separate from the state commit so a transient message-store failure cannot
// make an accepted bootstrap failure disappear from session history.
type BootstrapFailureMessageRepairFunc func(
	ctx context.Context,
	taskID, sessionID, agentExecutionID string,
	errorValue models.LastAgentError,
) error

// SessionStartingFunc is called when the executor has prepared/resumed an
// execution and needs to mark the session STARTING while preserving other
// session-row updates such as metadata. expectedState is the state observed
// before runtime launch, so a prior CANCELLED state can resume without
// overwriting a cancellation that raced the launch. promoteTask controls
// whether the callback should also move the parent task to IN_PROGRESS.
type SessionStartingFunc func(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	expectedState models.TaskSessionState,
	promoteTask bool,
) error

// SessionStartingWithOptionsFunc is the extended STARTING callback used by
// explicit completed-conversation recovery. It keeps the legacy callback
// shape available to lightweight executors and tests while carrying the
// narrow permission needed for the guarded completed-state transition.
type SessionStartingWithOptionsFunc func(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	expectedState models.TaskSessionState,
	promoteTask bool,
	allowCompletedResume bool,
) error

// ExecutionCleanupClaimFunc atomically claims forced cleanup for one exact
// session execution. It returns true when the executor owns cleanup and false
// when another teardown path already owns that execution.
type ExecutionCleanupClaimFunc func(sessionID, agentExecutionID string) bool

// CancelledResumeExecutionCleanupFunc delegates exact startup teardown to the
// orchestrator so service cancellation and late process startup share ownership.
type CancelledResumeExecutionCleanupFunc func(
	ctx context.Context,
	taskID, sessionID, agentExecutionID, resumeAttemptID string,
)

// ExecutionStopOwnerRegistrationFunc records that an explicit teardown path
// owns one exact session execution. Registration is advisory: the explicit
// stop still runs, while orphan cleanup uses the record to avoid duplicating it.
type ExecutionStopOwnerRegistrationFunc func(sessionID, agentExecutionID string, force bool) func()

// ExecutionReplacementStopOwnerRegistrationFunc requires an exact-execution
// teardown claim before a profile replacement stops the old execution.
type ExecutionReplacementStopOwnerRegistrationFunc func(
	ctx context.Context,
	sessionID, agentExecutionID string,
) bool

// TaskReviewStateReconcileFunc is called when runtime work stopped and the
// parent task should move to REVIEW only if no session is still STARTING/RUNNING.
type TaskReviewStateReconcileFunc func(ctx context.Context, taskID, completedSessionID string)

// AgentStartFailedFunc is called when the agent process fails to start.
// It receives the task/session/execution IDs and the error. fromResume is true
// when the failure occurred during a background session resume (rather than a
// user-initiated start), letting the orchestrator suppress user-facing toasts
// for transient bootstrap errors. If the callback returns true, it has handled
// the failure (e.g., as a recoverable auth error) and the executor should skip
// its default FAILED state updates.
type AgentStartFailedFunc func(ctx context.Context, taskID, sessionID, agentExecutionID string, err error, fromResume bool) (handled bool)

// AgentProcessStartedFunc is called after the agent process starts
// successfully and the executor has run its normal success callback.
type AgentProcessStartedFunc func(ctx context.Context, taskID, sessionID, agentExecutionID string)

// AgentProcessStartFailedFunc is called after the executor has handled a
// failed process start. It lets an owning subsystem settle any durable claim
// that was made before the asynchronous start began.
type AgentProcessStartFailedFunc func(ctx context.Context, taskID, sessionID, agentExecutionID string, err error)

// LaunchFailedFunc is called when session launch fails before the agent starts.
// repositoryID identifies the repository whose launch failed. Useful for
// creating repository-scoped user-facing status messages tied to launch errors.
type LaunchFailedFunc func(ctx context.Context, taskID, sessionID, repositoryID string, err error)

// LaunchFailureRecordedFunc runs after a pre-agent launch failure and its task
// state have been persisted. The stamp identifies the exact session failure.
type LaunchFailureRecordedFunc func(ctx context.Context, taskID, sessionID string, err error, stamp string)

// CeilingReservationReleaseFunc releases the orchestrator's session-ceiling
// reservation for a session this package just moved out of the counted
// population through a write that bypasses onSessionStateChange /
// onSessionStateTransition (MarkCompletedBySession, the resume-failure
// rollback). Releasing a session that held no reservation is a defined
// no-op, so this can be called unconditionally on a successful write.
type CeilingReservationReleaseFunc func(sessionID string)

// LaunchFailureReviewEligibilityFunc reports whether a failed launch can offer
// the mark-review-done recovery action. The resolver owns workflow and PR
// lookups; an error omits the action without blocking failure persistence.
type LaunchFailureReviewEligibilityFunc func(ctx context.Context, taskID string) (bool, error)

// WorktreeRecoveryAdmissionFunc is the legacy task-scoped recovery seam. It is
// retained for lightweight adapters; production wiring uses the selected
// environment callback below.
type WorktreeRecoveryAdmissionFunc func(ctx context.Context, taskID string) error

// SelectedWorktreeRecoveryAdmissionFunc decides whether the already-selected
// task environment may launch. The returned admission remains held through the
// external workspace-start boundary and is released by the executor.
type SelectedWorktreeRecoveryAdmissionFunc func(context.Context, worktree.RecoveryAdmissionRequest) (*worktree.RecoveryAdmission, error)

// MovedWorktreeReconcilerFunc relocates adopted worktree rows whose checkout
// moved while no runtime observed the workspace.
type MovedWorktreeReconcilerFunc func(context.Context, string) error

// PrimarySessionSetFunc is called when the first session for a task is marked
// primary. This lets the orchestrator publish a task.updated event so the
// frontend receives the primary_session_id.
type PrimarySessionSetFunc func(ctx context.Context, taskID, sessionID string)

// ContextWindowResetFunc clears a session's persisted context-window reading
// and invalidates updates captured before the reset.
type ContextWindowResetFunc func(ctx context.Context, sessionID string) error

// AttachmentReader is the narrow attachment-store seam used to stream a
// claimed descriptor into a passthrough workspace.
type AttachmentReader interface {
	OpenClaimed(ctx context.Context, id, taskID, sessionID string) (io.ReadCloser, string, string, int64, error)
}

// GitLabCredentialResolver returns the configured origin and credential for
// exactly one workspace. Implementations must not fall back across workspaces.
type GitLabCredentialResolver interface {
	ResolveGitLabExecutionCredentials(ctx context.Context, workspaceID string) (host, token string, err error)
}

// CoordinatorLookup resolves a coordinator conversation task to its
// coordinator and reports whether that coordinator's agent and executor
// profiles are both usable, for the fail-closed coordinator-session-start
// check (docs/specs/coordinator/system-design/copilot.md#fail-closed).
// Implemented by *coordinator.Service.
type CoordinatorLookup interface {
	CoordinatorForConversationTask(ctx context.Context, taskID string) (coordinatorID string, ok bool, err error)
	CoordinatorProfilesReady(ctx context.Context, coordinatorID string) (bool, error)
	Phase2Enabled() bool
}

// Executor manages agent execution for tasks
type Executor struct {
	builtinPolicyReader                  BuiltinPolicyReader
	autonomousExecutorContext            func(context.Context, string, string) (context.Context, error)
	executorAdmission                    func(context.Context, string, string, string) (context.Context, error)
	agentManager                         AgentManagerClient
	attachmentReader                     AttachmentReader
	repo                                 executorStore
	secretStore                          secrets.SecretStore
	shellPrefs                           ShellPreferenceProvider
	managedRuntimeSingleUserOwner        func() (string, bool)
	spriteGitHubLogin                    func(context.Context, string) (string, error)
	capabilities                         ExecutorTypeCapabilities
	gitlabCredentials                    GitLabCredentialResolver
	logger                               *logger.Logger
	canvasesEnabled                      bool
	pluginAuthoring                      func(ctx context.Context, taskID, sessionID string) bool
	workspaceCollaborationEnabled        bool
	agentProjectContextPathResolver      AgentProjectContextPathResolver
	agentProjectDelegationPolicyResolver AgentProjectDelegationPolicyResolver

	// coordinators resolves a coordinator conversation task to its
	// coordinator and reports profile readiness, for the fail-closed
	// coordinator-session-start check in resolveTaskSessionMCPMode/Profile
	// (docs/specs/coordinator/system-design/copilot.md#fail-closed). nil
	// (unset) means the coordinator feature is off or this executor was
	// never wired with it — a coordinator-origin task then fails to start.
	coordinators CoordinatorLookup

	// environmentSetupReader resolves saved/candidate remote environment setup
	// scripts at launch and authorizes the setup task's MCP capability.
	environmentSetupReader EnvironmentSetupReader

	gitCredentialIssuer            GitCredentialLeaseIssuer
	gitCredentialBrokerURL         string
	githubCredentialPolicyResolver TaskGitCredentialPolicyResolver
	pluginInsecureHTTPPolicy       func(string) bool
	agentctlBinaryPath             string
	hostGitHubCredentialProbe      hostGitHubCredentialProbe

	// Configuration
	retryLimit int
	retryDelay time.Duration

	// Callback for task state changes that need event publishing.
	// Set by the orchestrator to route through the task service layer.
	onTaskStateChange TaskStateChangeFunc

	// Session-aware task state callback used after agent-process start settles.
	onTaskRuntimeStateReconcile TaskRuntimeStateReconcileFunc
	// Primary-session-aware task state callback used for failures before
	// AgentManager.LaunchAgent owns failure bookkeeping.
	onEarlyLaunchTaskStateReconcile TaskRuntimeStateReconcileFunc

	// Callback for session state changes that need event publishing.
	// Set by the orchestrator to route through updateTaskSessionState which
	// updates the DB and publishes WebSocket events.
	onSessionStateChange SessionStateChangeFunc

	// Strict session-state callback used by operations that need to distinguish
	// accepted writes from terminal/no-op races.
	onSessionStateTransition SessionStateTransitionFunc

	// Attempt-fenced resume rollback callback that publishes accepted transitions.
	onResumeFailureRollback ResumeFailureRollbackFunc

	// Atomic bootstrap-failure callback used by the orchestrator to commit the
	// typed error, FAILED state, and corresponding publication as one ownership
	// decision.
	onBootstrapFailureTransition BootstrapFailureTransitionFunc
	// Retry hook for the chronological transcript entry when the state commit
	// succeeds but the first idempotent message write fails.
	onBootstrapFailureMessageRepair BootstrapFailureMessageRepairFunc

	// Callback for STARTING writes that carry full session-row changes. Set by
	// the orchestrator so launch/resume/model-switch transitions serialize with
	// runtime task-state reconciliation.
	onSessionStarting SessionStartingFunc
	// Extended STARTING callback for explicit completed-session recovery. When
	// present, it takes precedence over the legacy callback above.
	onSessionStartingWithOptions SessionStartingWithOptionsFunc

	// Callback for exact-execution forced cleanup arbitration. Set by the
	// orchestrator so coordinator graceful stop and launch cleanup cannot both
	// tear down the same execution.
	onExecutionCleanupClaim ExecutionCleanupClaimFunc
	onStaleExecutionCleanup func(context.Context, string)
	// Callback for cancelled resume startup cleanup, which must share the
	// orchestrator's retryable exact-execution teardown claim.
	onCancelledResumeExecutionCleanup CancelledResumeExecutionCleanupFunc

	// Callback for registering explicit exact-execution teardown ownership before
	// a legacy stop persists CANCELLED. The requested stop always runs.
	onExecutionStopOwnerRegistration ExecutionStopOwnerRegistrationFunc
	// Profile replacements abort when the exact stop cannot be coordinated with cancellation.
	onExecutionReplacementStopOwnerRegistration ExecutionReplacementStopOwnerRegistrationFunc

	// Callback for REVIEW reconciliation after runtime start failures. Set by the
	// orchestrator so failed-start writes share the same serialized guard as
	// normal turn completion.
	onTaskReviewStateReconcile TaskReviewStateReconcileFunc

	// Callback for agent process start failures. When set, the executor
	// delegates failure handling to this callback, allowing the orchestrator
	// to detect auth errors and treat them as recoverable.
	onAgentStartFailed AgentStartFailedFunc
	// Callback after a process start succeeds or fails. These callbacks run
	// after the executor's normal lifecycle bookkeeping.
	onAgentProcessStarted     AgentProcessStartedFunc
	onAgentProcessStartFailed AgentProcessStartFailedFunc

	agentProcessLifecycleMu        sync.RWMutex
	agentProcessLifecycleSubs      map[uint64]func(context.Context, AgentProcessLifecycleEvent)
	nextAgentProcessLifecycleSubID uint64

	// Callback for session launch failures (pre-start). Allows orchestrator
	// to emit user-friendly guidance for known failure patterns.
	onLaunchFailed          LaunchFailedFunc
	onLaunchFailureRecorded LaunchFailureRecordedFunc

	// Callback releasing the session-ceiling reservation for writes this
	// package makes directly against the repository, bypassing
	// onSessionStateChange / onSessionStateTransition (AC-51a).
	onCeilingReservationRelease CeilingReservationReleaseFunc
	// Optional observation-only bypass detector for the three entry points
	// that start an agent process (AC-41/AC-41a).
	ceilingBackingChecker CeilingBackingChecker
	// Optional resolver for the mark-review-done recovery action.
	launchFailureReviewEligibility LaunchFailureReviewEligibilityFunc
	// Optional compatibility gate for legacy adapters.
	worktreeRecoveryAdmission WorktreeRecoveryAdmissionFunc
	// Selected environment gate used by production worktree recovery.
	selectedWorktreeRecoveryAdmission SelectedWorktreeRecoveryAdmissionFunc
	// Optional reconciler for adopted worktrees moved while unobserved.
	movedWorktreeReconciler MovedWorktreeReconcilerFunc

	// Callback when the first session for a task is marked primary.
	onPrimarySessionSet PrimarySessionSetFunc

	// Callback for model changes that invalidate the current context window.
	// The orchestrator owns the per-session generation guard used by this reset.
	onContextWindowReset ContextWindowResetFunc

	// Per-session locks to prevent concurrent resume/launch operations on the same session.
	// This prevents race conditions when the backend restarts and multiple resume requests
	// arrive simultaneously (e.g., from frontend auto-resume).
	sessionLocks sync.Map // map[string]*sessionMutex

	// Per-task locks for env persistence — concurrent launches for the same
	// task race in persistTaskEnvironment (each sees existingEnv == nil and
	// each calls CreateTaskEnvironment). The unique index on
	// task_environments(task_id) catches the second insert, but this lock
	// closes the window before the constraint trips so the first launch
	// succeeds and the second reuses its env.
	taskEnvLocks sync.Map // map[string]*sync.Mutex

	// Per-task locks serialize Office session creation so concurrent agents
	// cannot both observe an empty task and claim the immutable origin marker.
	officeSessionLocks sync.Map // map[string]*sync.Mutex

	// Optional cloner for provider-backed repos without a local path.
	repoCloner                      RepoCloner
	repoUpdater                     RepoUpdater
	taskRepositoryBaseBranchUpdater TaskRepositoryBaseBranchUpdater
	prBaseResolver                  PRBaseResolver
}

// taskEnvLock returns the per-task mutex for env persistence, creating one on
// demand. Mirrors the sessionLocks pattern.
func (e *Executor) taskEnvLock(taskID string) *sync.Mutex {
	mu, _ := e.taskEnvLocks.LoadOrStore(taskID, &sync.Mutex{})
	return mu.(*sync.Mutex)
}

func (e *Executor) officeSessionLock(taskID string) *sync.Mutex {
	mu, _ := e.officeSessionLocks.LoadOrStore(taskID, &sync.Mutex{})
	return mu.(*sync.Mutex)
}

// RepoCloner clones remote repositories to local disk.
type RepoCloner interface {
	EnsureWorkspaceClonedWithCredentialRequest(
		ctx context.Context, request repoclone.GitCredentialRequest,
		credentialHost, token string,
	) (string, error)
	RefreshWorkspaceRepositoryWithCredentialRequest(
		ctx context.Context, request repoclone.GitCredentialRequest,
		repositoryPath, credentialHost, token string,
	) error
	ShouldRecloneForWorkspace(workspaceID, path string) bool
	// SetOriginURL updates a Kandev-managed checkout remote without exposing credentials.
	SetOriginURL(ctx context.Context, repositoryPath, originURL string) error
	// BuildCloneURL constructs a protocol-aware clone URL for the given provider/owner/name.
	BuildCloneURLWithHost(ctx context.Context, provider, host, owner, name string) (string, error)
}

type remoteStateRepoCloner interface {
	EnsureWorkspaceClonedWithCredentialRequestAndState(
		ctx context.Context, request repoclone.GitCredentialRequest,
		credentialHost, token string,
	) (string, repoclone.RemoteRefState, error)
	RefreshWorkspaceRepositoryWithCredentialRequestAndState(
		ctx context.Context, request repoclone.GitCredentialRequest,
		repositoryPath, credentialHost, token string,
	) (repoclone.RemoteRefState, error)
}

type localRemoteStateRepoCloner interface {
	InspectLocalRepositoryRemoteRefState(
		ctx context.Context, repositoryPath string,
	) (repoclone.RemoteRefState, error)
}

func (e *Executor) ensureClonedWithWorkspaceAuth(
	ctx context.Context, repo *models.Repository, cloneURL string,
) (string, error) {
	path, _, err := e.ensureClonedWithWorkspaceAuthForSessionAndState(ctx, "", "", repo, cloneURL)
	return path, err
}

func (e *Executor) ensureClonedWithWorkspaceAuthForSession(
	ctx context.Context, taskID, sessionID string, repo *models.Repository, cloneURL string,
) (string, error) {
	path, _, err := e.ensureClonedWithWorkspaceAuthForSessionAndState(ctx, taskID, sessionID, repo, cloneURL)
	return path, err
}

func (e *Executor) ensureClonedWithWorkspaceAuthForSessionAndState(
	ctx context.Context, taskID, sessionID string, repo *models.Repository, cloneURL string,
) (string, repoclone.RemoteRefState, error) {
	credentialHost, token := "", ""
	if strings.EqualFold(repo.Provider, "gitlab") && e.gitlabCredentials != nil {
		credentialHost, token, _ = e.gitlabCredentials.ResolveGitLabExecutionCredentials(ctx, repo.WorkspaceID)
	}
	request := repositoryGitCredentialRequest(taskID, sessionID, repo, cloneURL)
	if stateCloner, ok := e.repoCloner.(remoteStateRepoCloner); ok {
		return stateCloner.EnsureWorkspaceClonedWithCredentialRequestAndState(
			ctx, request, credentialHost, token,
		)
	}
	path, err := e.repoCloner.EnsureWorkspaceClonedWithCredentialRequest(
		ctx, request, credentialHost, token,
	)
	return path, repoclone.RemoteRefStateHasRefs, err
}

func repositoryGitCredentialRequest(
	taskID, sessionID string, repo *models.Repository, cloneURL string,
) repoclone.GitCredentialRequest {
	return repoclone.GitCredentialRequest{
		WorkspaceID: repo.WorkspaceID, TaskID: taskID, SessionID: sessionID,
		RepositoryID: repo.ID, Provider: repo.Provider, ProviderHost: repo.ProviderHost,
		ProviderScope: repo.ProviderScope, ProviderRepositoryID: repo.ProviderRepoID,
		CloneURL: cloneURL, Owner: repo.ProviderOwner, Name: repo.ProviderName,
	}
}

// RepoUpdater updates repository records in the database.
type RepoUpdater interface {
	UpdateRepositoryLocalPath(ctx context.Context, repositoryID, localPath string) error
	// UpdateRepositoryDefaultBranch persists the integration branch detected
	// from the local clone. Called after a fresh provider-backed clone when
	// the repository row was created without an upstream-derived value
	// (e.g. via the MCP create_task path that takes a bare github URL).
	UpdateRepositoryDefaultBranch(ctx context.Context, repositoryID, defaultBranch string) error
}

// TaskRepositoryBaseBranchUpdater persists a recovered base branch on the
// exact task_repositories row. It is optional so lifecycle and executor unit
// tests remain independent of the task service.
type TaskRepositoryBaseBranchUpdater interface {
	UpdateTaskRepositoryBaseBranch(ctx context.Context, taskID, taskRepositoryID, baseBranch string) error
}

// PRBaseResolver returns the current repository-qualified base for one PR.
type PRBaseResolver interface {
	ResolvePRBase(ctx context.Context, workspaceID string, lookup PRBaseLookup) (models.PRBase, error)
}

// PRBaseResolutionError marks provider failures that make a legacy PR
// association unsafe to resolve by branch alone.
type PRBaseResolutionError struct {
	cause                error
	knownCrossRepository bool
	invalidAssociation   bool
}

func (e *PRBaseResolutionError) Error() string {
	if e == nil || e.cause == nil {
		return "pull request base resolution failed"
	}
	return e.cause.Error()
}

func (e *PRBaseResolutionError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

// KnownCrossRepository reports whether the resolver has identified a target
// repository that differs from the checked out repository.
func (e *PRBaseResolutionError) KnownCrossRepository() bool {
	return e != nil && e.knownCrossRepository
}

// InvalidAssociation reports that provider data did not match the exact task
// repository and checkout binding.
func (e *PRBaseResolutionError) InvalidAssociation() bool {
	return e != nil && e.invalidAssociation
}

// NewPRBaseResolutionError classifies a provider-side resolution failure for
// the launch boundary. Invalid or known cross-repository associations cannot
// continue with a bare task-repository branch.
func NewPRBaseResolutionError(cause error, knownCrossRepository, invalidAssociation bool) *PRBaseResolutionError {
	return &PRBaseResolutionError{
		cause: cause, knownCrossRepository: knownCrossRepository, invalidAssociation: invalidAssociation,
	}
}

// PRBaseLookup ties a provider lookup to one task-repository attachment.
type PRBaseLookup struct {
	TaskID             string
	TaskRepositoryID   string
	RepositoryID       string
	Number             int
	CheckoutBranch     string
	AttachedOwner      string
	AttachedRepository string
	Target             *models.ComparisonTarget
}

// ExecutorConfig holds configuration for the Executor
type ExecutorConfig struct {
	ShellPrefs  ShellPreferenceProvider
	SecretStore secrets.SecretStore
}

type ShellPreferenceProvider interface {
	PreferredShell(ctx context.Context) (string, error)
}

// NewExecutor creates a new executor
func NewExecutor(agentManager AgentManagerClient, repo executorStore, log *logger.Logger, cfg ExecutorConfig) *Executor {
	return &Executor{
		agentManager:              agentManager,
		repo:                      repo,
		secretStore:               cfg.SecretStore,
		shellPrefs:                cfg.ShellPrefs,
		logger:                    log.WithFields(zap.String("component", "executor")),
		retryLimit:                3,
		retryDelay:                5 * time.Second,
		hostGitHubCredentialProbe: runHostGitHubCredentialProbe,
	}
}

// SetAttachmentReader wires the backend attachment store used to stream
// claimed descriptors into passthrough workspaces.
func (e *Executor) SetAttachmentReader(reader AttachmentReader) {
	e.attachmentReader = reader
}

// SetCanvasesEnabled controls whether task MCP profiles receive the gated
// canvas-authoring capability. The flag is applied during backend startup
// before any new agent session is launched.
func (e *Executor) SetCanvasesEnabled(enabled bool) {
	e.canvasesEnabled = enabled
}

// SetPluginAuthoring installs the check that decides which chat sessions list
// the plugin draft tools. Applied before any new session launch.
func (e *Executor) SetPluginAuthoring(allowed func(ctx context.Context, taskID, sessionID string) bool) {
	e.pluginAuthoring = allowed
}

// HasPluginAuthoring reports whether plugin draft tool admission is wired.
func (e *Executor) HasPluginAuthoring() bool {
	return e.pluginAuthoring != nil
}

// SetWorkspaceCollaborationEnabled controls whether task MCP profiles expose
// the report-only delivery mode. Applied before any new session launch.
func (e *Executor) SetWorkspaceCollaborationEnabled(enabled bool) {
	e.workspaceCollaborationEnabled = enabled
}

func (e *Executor) SetAgentProjectContextPathResolver(resolver AgentProjectContextPathResolver) {
	e.agentProjectContextPathResolver = resolver
}

func (e *Executor) SetAgentProjectDelegationPolicyResolver(resolver AgentProjectDelegationPolicyResolver) {
	e.agentProjectDelegationPolicyResolver = resolver
}

func (e *Executor) resolveAgentProjectContextPath(ctx context.Context, projectID string) (string, error) {
	if projectID == "" || e.agentProjectContextPathResolver == nil {
		return "", fmt.Errorf("agent project context path resolver is unavailable")
	}
	path, err := e.agentProjectContextPathResolver(ctx, projectID)
	if err != nil {
		return "", fmt.Errorf("resolve agent project context: %w", err)
	}
	if path == "" {
		return "", fmt.Errorf("agent project context path is unavailable")
	}
	return path, nil
}

// SetOnTaskStateChange sets a callback for task state changes.
// This allows the orchestrator to route state changes through the task service layer
// which publishes WebSocket events. Without this, async goroutines would only update
// the database, leaving the frontend out of sync.
func (e *Executor) SetOnTaskStateChange(fn TaskStateChangeFunc) {
	e.onTaskStateChange = fn
}

// SetOnTaskRuntimeStateReconcile sets the session-aware runtime task-state callback.
func (e *Executor) SetOnTaskRuntimeStateReconcile(fn TaskRuntimeStateReconcileFunc) {
	e.onTaskRuntimeStateReconcile = fn
}

// SetOnEarlyLaunchTaskStateReconcile sets the primary-session-aware task-state
// callback for environment-preparation failures.
func (e *Executor) SetOnEarlyLaunchTaskStateReconcile(fn TaskRuntimeStateReconcileFunc) {
	e.onEarlyLaunchTaskStateReconcile = fn
}

// SetWorktreeRecoveryAdmission installs the task-scoped linked-worktree
// admission gate. Nil disables the optional integration for legacy callers.
func (e *Executor) SetWorktreeRecoveryAdmission(fn WorktreeRecoveryAdmissionFunc) {
	e.worktreeRecoveryAdmission = fn
}

// SetSelectedWorktreeRecoveryAdmission installs the environment-scoped
// recovery gate used after executor and workspace selection.
func (e *Executor) SetSelectedWorktreeRecoveryAdmission(fn SelectedWorktreeRecoveryAdmissionFunc) {
	e.selectedWorktreeRecoveryAdmission = fn
}

// SetMovedWorktreeReconciler installs the hook that relocates adopted roots
// whose checkout moved while no runtime observed the workspace.
func (e *Executor) SetMovedWorktreeReconciler(fn MovedWorktreeReconcilerFunc) {
	e.movedWorktreeReconciler = fn
}

// SetOnSessionStateChange sets a callback for session state changes.
// This allows the orchestrator to route state changes through updateTaskSessionState
// which updates the DB and publishes WebSocket events to the frontend.
func (e *Executor) SetOnSessionStateChange(fn SessionStateChangeFunc) {
	e.onSessionStateChange = fn
}

// SetOnSessionStateTransition sets the guarded session-state callback used by
// detailed lifecycle operations.
func (e *Executor) SetOnSessionStateTransition(fn SessionStateTransitionFunc) {
	e.onSessionStateTransition = fn
}

// SetOnResumeFailureRollback wires the attempt-fenced state transition and
// event publication used when an agent resume fails after entering STARTING.
func (e *Executor) SetOnResumeFailureRollback(fn ResumeFailureRollbackFunc) {
	e.onResumeFailureRollback = fn
}

// SetOnBootstrapFailureTransition wires the atomic bootstrap-failure commit
// used by asynchronous agent-process start failures.
func (e *Executor) SetOnBootstrapFailureTransition(fn BootstrapFailureTransitionFunc) {
	e.onBootstrapFailureTransition = fn
}

// SetOnBootstrapFailureMessageRepair wires the bounded repair hook for a
// bootstrap failure whose session admission already succeeded.
func (e *Executor) SetOnBootstrapFailureMessageRepair(fn BootstrapFailureMessageRepairFunc) {
	e.onBootstrapFailureMessageRepair = fn
}

// SetOnSessionStarting sets a callback for full session-row STARTING updates.
func (e *Executor) SetOnSessionStarting(fn SessionStartingFunc) {
	e.onSessionStarting = fn
}

// SetOnSessionStartingWithOptions sets the extended STARTING callback used by
// explicit completed-session recovery.
func (e *Executor) SetOnSessionStartingWithOptions(fn SessionStartingWithOptionsFunc) {
	e.onSessionStartingWithOptions = fn
}

// SetOnExecutionCleanupClaim sets the exact-execution forced cleanup arbiter.
func (e *Executor) SetOnExecutionCleanupClaim(fn ExecutionCleanupClaimFunc) {
	e.onExecutionCleanupClaim = fn
}

// SetOnCancelledResumeExecutionCleanup delegates cancelled startup teardown to
// the orchestrator's shared exact-execution cleanup owner.
func (e *Executor) SetOnCancelledResumeExecutionCleanup(fn CancelledResumeExecutionCleanupFunc) {
	e.onCancelledResumeExecutionCleanup = fn
}

// SetOnExecutionStopOwnerRegistration sets the explicit-stop ownership registrar.
func (e *Executor) SetOnExecutionStopOwnerRegistration(fn ExecutionStopOwnerRegistrationFunc) {
	e.onExecutionStopOwnerRegistration = fn
}

// SetOnExecutionReplacementStopOwnerRegistration sets the required replacement-stop claim.
func (e *Executor) SetOnExecutionReplacementStopOwnerRegistration(
	fn ExecutionReplacementStopOwnerRegistrationFunc,
) {
	e.onExecutionReplacementStopOwnerRegistration = fn
}

// SetOnTaskReviewStateReconcile sets the guarded task REVIEW reconciliation
// callback used after resume/start failures.
func (e *Executor) SetOnTaskReviewStateReconcile(fn TaskReviewStateReconcileFunc) {
	e.onTaskReviewStateReconcile = fn
}

// SetRepoCloner sets the cloner used to clone provider-backed repositories on launch.
func (e *Executor) SetRepoCloner(cloner RepoCloner, updater RepoUpdater) {
	e.repoCloner = cloner
	e.repoUpdater = updater
}

// SetTaskRepositoryBaseBranchUpdater wires the task-service seam used by
// successful worktree fallback self-healing.
func (e *Executor) SetTaskRepositoryBaseBranchUpdater(updater TaskRepositoryBaseBranchUpdater) {
	e.taskRepositoryBaseBranchUpdater = updater
}

// SetPRBaseResolver wires best-effort pull-request base resolution at launch.
func (e *Executor) SetPRBaseResolver(resolver PRBaseResolver) {
	e.prBaseResolver = resolver
}

// SetOnAgentStartFailed sets a callback for agent process start failures.
// This allows the orchestrator to intercept auth errors and treat them as
// recoverable instead of terminal failures.
func (e *Executor) SetOnAgentStartFailed(fn AgentStartFailedFunc) {
	e.onAgentStartFailed = fn
}

// SetOnAgentProcessStarted sets a callback invoked after asynchronous process
// startup succeeds and the session has been reconciled to RUNNING.
func (e *Executor) SetOnAgentProcessStarted(fn AgentProcessStartedFunc) {
	e.onAgentProcessStarted = fn
}

// SetOnAgentProcessStartFailed sets a callback invoked after asynchronous
// process startup fails and the normal failure handler has run.
func (e *Executor) SetOnAgentProcessStartFailed(fn AgentProcessStartFailedFunc) {
	e.onAgentProcessStartFailed = fn
}

// SetOnCeilingReservationRelease sets the callback used by writes this
// package makes directly against the repository, bypassing
// onSessionStateChange / onSessionStateTransition, to release the
// session-ceiling reservation for a session that just left the counted
// population (AC-51a).
func (e *Executor) SetOnCeilingReservationRelease(fn CeilingReservationReleaseFunc) {
	e.onCeilingReservationRelease = fn
}

// SetCeilingBackingChecker wires the AC-41 dependency-inverted bypass
// detector. Leaving it unset (every existing construction site) is AC-41a's
// contract: the three instrumented entry points behave exactly as they do
// without this card at all.
func (e *Executor) SetCeilingBackingChecker(checker CeilingBackingChecker) {
	e.ceilingBackingChecker = checker
}

// SetOnPrimarySessionSet sets a callback for when the first session for a task
// is marked primary. This publishes a task.updated event so the frontend
// receives primary_session_id.
func (e *Executor) SetOnPrimarySessionSet(fn PrimarySessionSetFunc) {
	e.onPrimarySessionSet = fn
}

// SetOnContextWindowReset wires the guarded context-window reset callback.
func (e *Executor) SetOnContextWindowReset(fn ContextWindowResetFunc) {
	e.onContextWindowReset = fn
}

// SetOnLaunchFailed sets a callback for launch failures that happen before
// the agent process has started.
func (e *Executor) SetOnLaunchFailed(fn LaunchFailedFunc) {
	e.onLaunchFailed = fn
}

// SetOnLaunchFailureRecorded sets a callback for a launch failure after both
// session and task failure bookkeeping has completed.
func (e *Executor) SetOnLaunchFailureRecorded(fn LaunchFailureRecordedFunc) {
	e.onLaunchFailureRecorded = fn
}

// SetLaunchFailureReviewEligibility wires the narrow review-completion
// eligibility check used when a launch fails before an agent starts.
func (e *Executor) SetLaunchFailureReviewEligibility(
	fn LaunchFailureReviewEligibilityFunc,
) {
	e.launchFailureReviewEligibility = fn
}

// SetCapabilities sets the executor type capabilities provider.
func (e *Executor) SetCapabilities(c ExecutorTypeCapabilities) {
	e.capabilities = c
}

// SetGitLabCredentialResolver wires workspace-scoped GitLab execution auth.
func (e *Executor) SetGitLabCredentialResolver(resolver GitLabCredentialResolver) {
	e.gitlabCredentials = resolver
}

// SetCoordinatorLookup wires the coordinator lookup used by the fail-closed
// coordinator-session-start check. Guarded by the caller on the coordinator
// feature flag; an Executor with no lookup set refuses every
// coordinator-origin task (docs/specs/coordinator/system-design/copilot.md#fail-closed).
func (e *Executor) SetCoordinatorLookup(lookup CoordinatorLookup) {
	e.coordinators = lookup
}

// ProbeBackgroundWorkloads samples a session's agent process for
// background-workload liveness (spec docs/specs/disambiguate-waiting/spec.md).
func (e *Executor) ProbeBackgroundWorkloads(ctx context.Context, sessionID string) (client.ProbeResult, error) {
	return e.agentManager.ProbeBackgroundWorkloads(ctx, sessionID)
}
