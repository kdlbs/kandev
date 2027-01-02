// Package orchestrator provides the main orchestrator service that coordinates
// task execution across agents. It manages:
//
//   - Task queuing and scheduling via the Scheduler
//   - Agent lifecycle through the AgentManager
//   - Event handling and propagation
//   - Session management and resume
//
// The orchestrator acts as the central coordinator between the task service,
// agent lifecycle manager, and the event bus.
package orchestrator

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/mcpconfig"
	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	runtimekind "github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/orchestrator/queue"
	"github.com/kandev/kandev/internal/orchestrator/scheduler"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/startup"
	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
	"github.com/kandev/kandev/internal/workflow/engine"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	"github.com/kandev/kandev/internal/workflow/stepentry"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func isNoActiveTurnError(err error) bool {
	return errors.Is(err, sql.ErrNoRows)
}

// Common errors
var (
	ErrServiceAlreadyRunning             = errors.New("service is already running")
	ErrServiceNotRunning                 = errors.New("service is not running")
	ErrRouteActionActiveTurn             = errors.New("route actions require a settled turn")
	ErrRouteActionRequiresDynamicProfile = errors.New("route actions are only available for sessions using a dynamic profile")
	ErrIdleSuspensionProvenanceRequired  = errors.New("session is not suspended by the workspace idle policy")
)

const maxStartupTransferReconcileAttempts = 30

// ServiceConfig holds orchestrator service configuration
type ServiceConfig struct {
	RetryClock RetryClock
	Scheduler  scheduler.SchedulerConfig
	QueueSize  int
	QueueGroup string
	// CodexAppServerEnabled controls native-only lifecycle actions such as
	// conversation forks. It is restart-required, matching agentctl transport
	// composition and the feature's runtime flag.
	CodexAppServerEnabled bool
	// SessionCapacity is the effective instance-wide limit for automatic
	// session launches. Zero disables the ceiling.
	SessionCapacity int
}

// AttachmentReader is the narrow attachment-store seam needed when the
// orchestrator delivers claimed descriptors to a passthrough agent.
// Keeping this interface local avoids coupling the coordinator to lifecycle's
// concrete package while preserving the same structural contract.
type AttachmentReader interface {
	OpenClaimed(ctx context.Context, id, taskID, sessionID string) (io.ReadCloser, string, string, int64, error)
}

type sessionAttachmentDeleter interface {
	DeleteTaskSessionWithAttachments(context.Context, *models.TaskSession) ([]*models.TaskMessageAttachment, error)
}

type attachmentBytesRemover interface {
	RemoveBytes([]*models.TaskMessageAttachment)
}

// LaunchAttachmentClaimer is the narrow task-service seam used to bind staged
// attachment descriptors to an authorized task/session before launch dispatch.
type LaunchAttachmentClaimer interface {
	ClaimMessageAttachments(ctx context.Context, taskID, sessionID string, attachments []v1.MessageAttachment) error
}

// DefaultServiceConfig returns default configuration
func DefaultServiceConfig() ServiceConfig {
	return ServiceConfig{
		Scheduler:       scheduler.DefaultSchedulerConfig(),
		QueueSize:       1000,
		QueueGroup:      "orchestrator",
		SessionCapacity: unlimitedSessionCeiling,
	}
}

// MessageCreator is an interface for creating messages on tasks
// SessionMessageTimestampReader returns the immutable creation time of a
// persisted session message. A message creator that can resolve its own rows
// implements it so durable attention ordering uses message time, not the time
// settlement happened to record it.
type SessionMessageTimestampReader interface {
	SessionMessageCreatedAt(ctx context.Context, messageID string) (time.Time, bool)
}

type MessageCreator interface {
	CreateAgentMessage(ctx context.Context, taskID, content, agentSessionID, turnID, parentToolCallID string) error
	CreateUserMessage(ctx context.Context, taskID, content, agentSessionID, turnID string, metadata map[string]interface{}) error
	CreateUserMessageIdempotent(ctx context.Context, messageID, taskID, content, agentSessionID, turnID string, metadata map[string]interface{}) error
	// SetUserMessageDeliveryStatus sets the delivery status on an exact
	// session-owned user message. It reports whether the message exists.
	SetUserMessageDeliveryStatus(ctx context.Context, messageID, agentSessionID, status string) (bool, error)
	// CreateCompletedUserMessageIdempotent records a user message in an
	// already-completed lifecycle-only turn. It never starts or adopts an
	// active conversation turn.
	CreateCompletedUserMessageIdempotent(ctx context.Context, messageID, taskID, content, agentSessionID string, metadata map[string]interface{}) error
	// CreateToolCallMessage creates a message for a tool call.
	// normalized contains the typed tool payload data.
	// parentToolCallID is the parent Task tool call ID for subagent nesting (empty for top-level).
	CreateToolCallMessage(ctx context.Context, taskID, toolCallID, parentToolCallID, title, status, agentSessionID, turnID string, normalized *streams.NormalizedPayload) error
	// UpdateToolCallMessage updates a tool call message's status and optionally its normalized data.
	// If the message doesn't exist, it creates it using taskID, turnID, and msgType.
	// normalized contains the typed tool payload data.
	// parentToolCallID is the parent Task tool call ID for subagent nesting (empty for top-level).
	UpdateToolCallMessage(ctx context.Context, taskID, toolCallID, parentToolCallID, status, result, agentSessionID, title, turnID, msgType string, normalized *streams.NormalizedPayload) error
	UpsertAgentPlanMessage(ctx context.Context, taskID, sourceToolCallID, agentSessionID, content, turnID string) error
	CreateSessionMessage(ctx context.Context, taskID, content, agentSessionID, messageType, turnID string, metadata map[string]interface{}, requestsInput bool) error
	CreateSessionMessageIdempotent(ctx context.Context, messageID, taskID, content, agentSessionID, messageType, turnID string, metadata map[string]interface{}, requestsInput bool) error
	// CreateLifecycleSessionMessage persists a session message inside a new,
	// already-completed lifecycle-only turn. The turn is never active, so a
	// later prompt cannot adopt it.
	CreateLifecycleSessionMessage(ctx context.Context, taskID, content, agentSessionID, messageType string, metadata map[string]interface{}) error
	CreatePermissionRequestMessage(ctx context.Context, taskID, sessionID, requestID, pendingID, toolCallID, title, turnID string, options []map[string]interface{}, actionType string, actionDetails map[string]interface{}, messageOptions models.PermissionRequestMessageOptions) (string, error)
	UpdatePermissionMessage(ctx context.Context, taskID, sessionID, requestID, pendingID string, status models.PermissionStatus) error
	UpdatePermissionPresentation(ctx context.Context, request models.PermissionPresentationUpdate) (*models.Message, bool, error)
	ClaimPermissionResolution(ctx context.Context, request models.PermissionResolutionClaimRequest) (*models.PermissionResolutionClaimResult, error)
	FinalizePermissionResolution(ctx context.Context, request models.PermissionResolutionFinalizeRequest) (*models.PermissionResolutionFinalizeResult, error)
	GetPermissionResolutionAudit(ctx context.Context, taskID, sessionID, requestID, pendingID string) (*models.PermissionResolutionAudit, error)
	// CreateAgentMessageStreaming creates a new agent message with a pre-generated ID for streaming updates
	CreateAgentMessageStreaming(ctx context.Context, messageID, taskID, content, agentSessionID, turnID, parentToolCallID string) error
	// AppendAgentMessage appends additional content to an existing streaming message
	AppendAgentMessage(ctx context.Context, messageID, additionalContent string) error
	// CreateThinkingMessageStreaming creates a new thinking message with a pre-generated ID for streaming updates
	CreateThinkingMessageStreaming(ctx context.Context, messageID, taskID, content, agentSessionID, turnID, parentToolCallID string) error
	// AppendThinkingMessage appends additional content to an existing streaming thinking message
	AppendThinkingMessage(ctx context.Context, messageID, additionalContent string) error
	// InvalidateModelCache clears any cached model for a session, forcing the next
	// message to re-read the model from the DB. Called after model switches.
	InvalidateModelCache(sessionID string)
}

// TransientRetryMessageService is the narrow task-service seam used to write
// and retire persisted retry status messages. The task service owns
// authorization and event-bus publication for all operations.
type TransientRetryMessageService interface {
	ListMessages(ctx context.Context, sessionID string) ([]*models.Message, error)
	UpdateMessage(ctx context.Context, message *models.Message) error
	DeleteMessage(ctx context.Context, id string) error
}

// StreamingMessageRetractionService removes transcript records abandoned by a
// provider response retry. The task service owns durable deletion and client
// notification publication.
type StreamingMessageRetractionService interface {
	DeleteMessage(ctx context.Context, id string) error
}

// transientRetryNoticeState serializes retry-notice storage with the in-memory
// retry lifecycle for one session. refs and fenceTimer are owned by
// Service.transientRetryNoticeStatesMu. The bounded retirement fence keeps a
// stale provider event from creating a new retry while terminal cleanup is in
// flight, then allows the session entry to be reclaimed.
type transientRetryNoticeState struct {
	mu sync.Mutex
	// retirementGeneration is protected by mu and distinguishes a fence
	// already present when an attempt began from a later cancellation.
	retirementGeneration uint64
	retired              atomic.Bool
	owned                atomic.Bool
	retiredUntil         atomic.Int64
	refs                 int
	fenceTimer           *time.Timer
}

// SessionAttachmentCleaner removes file-backed prompt attachments after a
// task session has been deleted. The task service owns storage and authorization
// details; the orchestrator only coordinates the post-commit lifecycle hook.
type SessionAttachmentCleaner interface {
	DeleteSessionMessageAttachments(ctx context.Context, taskID, sessionID string) error
}

// SessionAttachmentTransferer keeps the exact claimed prompt attachments
// represented by a queue transfer bound to the queue's owning session.
type SessionAttachmentTransferer interface {
	TransferSessionMessageAttachments(
		ctx context.Context,
		taskID, oldSessionID, newSessionID string,
		attachmentIDs []string,
	) error
}

// SubagentContextRecorder persists a durable relational record of a subagent
// (Task tool) invocation observed on a tool-call frame. It returns nothing —
// a repository failure never fails the enclosing message write, turn, or
// agent stream (AC-27 in
// docs/specs/agents/requirements/subagent-context-persistence.md). Implemented by
// taskservice.Service via an adapter; optional, so an installation that
// never wires it behaves exactly as before.
type SubagentContextRecorder interface {
	RecordSubagentContext(ctx context.Context, req taskservice.RecordSubagentContextRequest)
}

// TurnService is an interface for managing session turns
type TurnService interface {
	StartTurn(ctx context.Context, sessionID string) (*models.Turn, error)
	ReserveTurn(
		ctx context.Context,
		sessionID string,
		recovery *models.PromptDispatchRecovery,
	) (*models.Turn, error)
	MarkReservedTurnDispatchAttempted(ctx context.Context, turn *models.Turn) error
	PublishReservedTurn(ctx context.Context, turn *models.Turn) error
	RollbackReservedTurn(ctx context.Context, sessionID, turnID string) (bool, error)
	ReconcileUnpublishedPromptTurns(ctx context.Context) (int, error)
	CompleteTurn(ctx context.Context, turnID string) error
	GetTurn(ctx context.Context, turnID string) (*models.Turn, error)
	GetActiveTurn(ctx context.Context, sessionID string) (*models.Turn, error)
	UpdateTurn(ctx context.Context, turn *models.Turn) error
	PatchTurnMetadata(ctx context.Context, sessionID, turnID string, updates map[string]interface{}) error
	// AbandonOpenTurns buries any open turns for a session by setting
	// completed_at = started_at (zero duration), so a subsequent prompt starts
	// a fresh turn instead of adopting one that was orphaned by a crash or
	// restart. Used on session resume.
	AbandonOpenTurns(ctx context.Context, sessionID string) error
}

// TaskEventPublisher is the orchestrator's collaborator for publishing
// task.updated events. Implemented by the task service (which owns the rich
// payload build — session counts, primary session info, repositories,
// metadata, parent_id). The orchestrator does not construct task.updated
// payloads itself.
type TaskEventPublisher interface {
	PublishTaskUpdated(ctx context.Context, task *models.Task, oldWorkflowIDs ...string)
	PublishTaskStateChanged(ctx context.Context, task *models.Task, oldState v1.TaskState)
	// PublishTaskActivityIfChanged recomputes the task-level MOST-ACTIVE-WINS
	// activity aggregate and emits task.updated only when its three-state value
	// changed — including a generating↔background flip that leaves the coarse
	// state unchanged.
	PublishTaskActivityIfChanged(ctx context.Context, taskID string)
}

// BackgroundWorkObserver records background workload observations and output stream chunks.
type BackgroundWorkObserver interface {
	RecordBackgroundWorkloadObservation(ctx context.Context, obs streams.WorkloadRunObservation, taskID, sessionID string) error
	AppendBackgroundWorkloadOutput(ctx context.Context, chunk streams.WorkloadOutputChunk, sessionID string) error
}

type backgroundWorkOutputGapRecorder interface {
	MarkBackgroundWorkloadOutputTruncated(ctx context.Context, sessionID, workID string) error
}

// FeederPullReconciler wakes task-service feeder pulls after a manual move's
// lifecycle has completed. The task service remains the owner of candidate
// selection and promotion rules.
type FeederPullReconciler interface {
	ReconcileFeederPulls(ctx context.Context, workflowID, feederStepID string) error
	// AdmitUnblockedTask pulls for a task whose dependencies have resolved. It
	// reports whether the caller must still launch the task's recorded start;
	// false means that admission into its destination step starts it.
	AdmitUnblockedTask(ctx context.Context, taskID string) (startInPlace bool, err error)
}

type taskQueuePromotionPublisher interface {
	PublishTaskQueuePromoted(ctx context.Context, task *models.Task)
}

// WorkflowMeta is the subset of workflow fields needed at step entry
// (agent profile default + optional workflow-level prompt).
type WorkflowMeta struct {
	AgentProfileID string
	Prompt         string
}

// WorkflowStepGetter retrieves workflow step information for prompt building.
type WorkflowStepGetter interface {
	GetStep(ctx context.Context, stepID string) (*wfmodels.WorkflowStep, error)
	GetNextStepByPosition(ctx context.Context, workflowID string, currentPosition int) (*wfmodels.WorkflowStep, error)
	GetPreviousStepByPosition(ctx context.Context, workflowID string, currentPosition int) (*wfmodels.WorkflowStep, error)
	// GetWorkflowMeta returns agent profile id and prompt for a workflow in one
	// read. Step-entry paths that need both fields should call this once.
	GetWorkflowMeta(ctx context.Context, workflowID string) (WorkflowMeta, error)
}

// StepHistoryRecorder persists an ADR 0015 session-step transition audit
// row. Optional — when unset, the auto-advance and deferred move_task_kandev
// transition paths record nothing. Errors are logged and swallowed by the
// caller: the audit trail must never fail the transition it is recording.
type StepHistoryRecorder interface {
	CreateStepTransition(ctx context.Context, sessionID, fromStepID, toStepID string, trigger wfmodels.StepTransitionTrigger, actorID *string, metadata map[string]interface{}) error
}

type asyncStepHistoryRecorder interface {
	// EnqueueStepTransition returns false when the bounded worker cannot accept
	// the row. Signal-bearing callers can then use their bounded synchronous
	// fallback instead of silently losing the audit payload.
	EnqueueStepTransition(sessionID, fromStepID, toStepID string, trigger wfmodels.StepTransitionTrigger, actorID *string, metadata map[string]interface{}) bool
}

// AgentFamilyResolver maps a hand-written agent family reference onto the
// canonical IDs of every agent that answers to it. Exactly one candidate
// resolves the reference; none means it names no known agent; more than one
// means it is ambiguous and must not be guessed. The candidates themselves —
// not just how many there are — decide whether an ambiguous reference concerns
// a particular session at all. Implemented by registry.Registry.
type AgentFamilyResolver interface {
	ResolveFamilyIDs(name string) []string
}

// PromptReferenceExpander resolves "@name" saved-prompt references embedded in
// an effective prompt and returns both the expanded prompt and the exact
// server-generated block content. It can also extend an accepted context with
// references from newly composed text without re-resolving accepted content.
// Implemented by promptservice.Service.
type PromptReferenceExpander interface {
	AppendReferenceExpansionsWithContext(
		ctx context.Context,
		prompt string,
		log *zap.Logger,
	) (expandedPrompt, trustedContext string)
	AppendReferenceExpansionsToTrustedContext(
		ctx context.Context,
		prompt string,
		trustedContext string,
		log *zap.Logger,
	) string
}

// DirectPromptPreparer canonicalizes a user-submitted structured prompt before
// the task service persists it. The returned trusted context is the exact
// server-generated content that may be preserved by system-context
// canonicalization.
type DirectPromptPreparer interface {
	PrepareDirectPrompt(ctx context.Context, prompt string, isPassthrough bool) (string, string)
}

// DeliverySubmissionPromptStarter binds a saved direct-message prompt to its
// durable delivery record before the agent runtime receives it.
type DeliverySubmissionPromptStarter interface {
	PromptTaskWithDeliverySubmissionID(
		context.Context,
		string, string, string, string,
		bool,
		[]v1.MessageAttachment,
		bool,
		string,
		...DirectPromptStartOptions,
	) (*PromptResult, error)
}

// DirectPromptStarter starts a prepared direct-message session while retaining
// the trusted saved-prompt context prepared before message persistence.
type DirectPromptStarter interface {
	StartCreatedSessionWithPromptContext(
		ctx context.Context,
		taskID, sessionID, agentProfileID, prompt string,
		skipMessageRecord, planMode, autoStart bool,
		attachments []v1.MessageAttachment,
		references []v1.EntityReference,
		promptReferenceContext string,
		promptReferencesPrepared bool,
	) (*executor.TaskExecution, error)
}

// DirectPromptStarterWithCanvasGuidance starts a prepared direct-message
// session with the server-resolved canvas projection that was used before the
// message was persisted. The projection is deliberately separate from the
// prompt text so a second canonicalization cannot independently re-resolve a
// different capability state.
type DirectPromptStarterWithCanvasGuidance interface {
	StartCreatedSessionWithPromptContextAndCanvasGuidance(
		ctx context.Context,
		taskID, sessionID, agentProfileID, prompt string,
		skipMessageRecord, planMode, autoStart bool,
		attachments []v1.MessageAttachment,
		references []v1.EntityReference,
		promptReferenceContext string,
		promptReferencesPrepared bool,
		canvasGuidanceResolved, includeCanvasGuidance bool,
	) (*executor.TaskExecution, error)
}

// DirectPromptStarterWithCanvasGuidanceAndPreservedPrompt starts a prepared
// direct-message session without reapplying workflow replacement semantics to
// a prompt that already contains the task brief and user instruction.
type DirectPromptStarterWithCanvasGuidanceAndPreservedPrompt interface {
	StartCreatedSessionWithPromptContextAndCanvasGuidancePreservingDirectPrompt(
		ctx context.Context,
		taskID, sessionID, agentProfileID, prompt string,
		skipMessageRecord, planMode, autoStart bool,
		attachments []v1.MessageAttachment,
		references []v1.EntityReference,
		promptReferenceContext string,
		promptReferencesPrepared bool,
		canvasGuidanceResolved, includeCanvasGuidance bool,
	) (*executor.TaskExecution, error)
}

// DirectPromptStartOptions carries accepted direct-message identity and
// server-owned composition through session start or prompt dispatch.
type DirectPromptStartOptions struct {
	SkipMessageRecord             bool
	PlanMode                      bool
	AutoStart                     bool
	Attachments                   []v1.MessageAttachment
	References                    []v1.EntityReference
	PromptReferenceContext        string
	PromptReferencesPrepared      bool
	CanvasGuidanceResolved        bool
	IncludeCanvasGuidance         bool
	PreserveDirectPrompt          bool
	ResumeStopID                  string
	DeliverySubmissionID          string
	InitialTaskBriefDispatchOwner bool
}

// DirectPromptStarterWithDeliverySubmission preserves the accepted message
// identity when a direct first message starts a prepared session.
type DirectPromptStarterWithDeliverySubmission interface {
	StartCreatedSessionWithDeliverySubmission(
		context.Context,
		string, string, string, string,
		DirectPromptStartOptions,
	) (*executor.TaskExecution, error)
}

// repoStore is the repository interface accepted by NewService.
// It covers both the orchestrator's own needs (sessionExecutorStore) and
// the executor package's needs (executor.executorStore).
type repoStore interface {
	sessionExecutorStore
	// Additional methods needed by executor
	UpdateTaskState(ctx context.Context, id string, state v1.TaskState) error
	// UpdateTaskStateIfCurrentIn — see executor.executorStore's doc comment;
	// required here because repo (this interface) is what NewService passes
	// to executor.NewExecutor.
	UpdateTaskStateIfCurrentIn(ctx context.Context, id string, state v1.TaskState, allowed []v1.TaskState) (v1.TaskState, bool, error)
	// UpdateTaskStateIfNotArchived — see executor.executorStore's doc comment;
	// required here for the same reason as UpdateTaskStateIfCurrentIn above.
	UpdateTaskStateIfNotArchived(ctx context.Context, id string, state v1.TaskState) (v1.TaskState, bool, error)
	GetPrimaryTaskRepository(ctx context.Context, taskID string) (*models.TaskRepository, error)
	ListTaskRepositories(ctx context.Context, taskID string) ([]*models.TaskRepository, error)
	ListTaskWorkspaceFolders(ctx context.Context, taskID string) ([]*models.TaskWorkspaceFolder, error)
	CreateTaskSession(ctx context.Context, session *models.TaskSession) error
	GetTurn(ctx context.Context, turnID string) (*models.Turn, error)
	UpdateTaskSession(ctx context.Context, session *models.TaskSession) error
	ListActiveTaskSessionsByTaskID(ctx context.Context, taskID string) ([]*models.TaskSession, error)
	ListTaskSessionWorktrees(ctx context.Context, sessionID string) ([]*models.TaskEnvironmentRepo, error)
	ListSessionWatchWorktrees(ctx context.Context, sessionID string) ([]models.SessionWatchWorktree, error)
	ListSessionsWithBranches(ctx context.Context) ([]models.SessionBranchInfo, error)
	GetRepository(ctx context.Context, id string) (*models.Repository, error)
	UpdateRepository(ctx context.Context, repository *models.Repository) error
	ListRepositories(ctx context.Context, workspaceID string) ([]*models.Repository, error)
	GetExecutorProfile(ctx context.Context, id string) (*models.ExecutorProfile, error)
	// Multi-repo task environment children
	CreateTaskEnvironmentRepo(ctx context.Context, repo *models.TaskEnvironmentRepo) error
	ListTaskEnvironmentRepos(ctx context.Context, envID string) ([]*models.TaskEnvironmentRepo, error)
	UpdateTaskEnvironmentRepo(ctx context.Context, repo *models.TaskEnvironmentRepo) error
	// Session history + plan (for context handover)
	GetTaskPlan(ctx context.Context, taskID string) (*models.TaskPlan, error)
	// GetWorkspaceGroupOwnerTaskID resolves push-detected PR/MR associations
	// to the workspace-group owner task; see resolveEffectivePushTaskID.
	GetWorkspaceGroupOwnerTaskID(ctx context.Context, taskID string) (string, error)
}

// sessionExecutorStore is the minimal repository interface needed by the orchestrator service.
type sessionExecutorStore interface {
	// CaptureWorkflowProfileSnapshot pins the task's workflow profiles at its
	// first agent start. captured reports whether this call wrote the record.
	CaptureWorkflowProfileSnapshot(ctx context.Context, taskID string, adHoc bool) (snapshot *models.WorkflowProfileSnapshot, captured bool, err error)
	ListActiveTaskSessions(ctx context.Context) ([]*models.TaskSession, error)
	// Session
	GetTaskSession(ctx context.Context, id string) (*models.TaskSession, error)
	// HasUserPromptHistory reads the durable prompt sequence without scanning
	// the session transcript. Empty workflow steps use it to decide whether the
	// task description is still eligible as the initial prompt.
	HasUserPromptHistory(ctx context.Context, sessionID string) (bool, error)
	// ClaimInitialPromptFallback atomically reserves the first prompt slot for
	// an empty workflow-step task-description fallback in the expected incarnation.
	ClaimInitialPromptFallback(ctx context.Context, sessionID, incarnationID string) (bool, error)
	GetActiveTaskSessionByTaskID(ctx context.Context, taskID string) (*models.TaskSession, error)
	ListActiveTaskSessionsByTaskID(ctx context.Context, taskID string) ([]*models.TaskSession, error)
	SetSessionPrimary(ctx context.Context, sessionID string) error
	SetSessionPrimaryIfNonterminal(ctx context.Context, sessionID string) (bool, error)
	PromoteNewerLiveSession(ctx context.Context, taskID, expectedPrimary, candidate string) (bool, error)
	SetSessionPrimaryIfAutomaticCandidate(
		ctx context.Context, taskID, sessionID string,
		activeOnly, allowRecoveryFallback, awaitingRecoveryAction bool,
	) (bool, error)
	RenameTaskSession(ctx context.Context, id, name string) error
	UpdateTaskSession(ctx context.Context, session *models.TaskSession) error
	UpdateTaskSessionIfCurrentState(ctx context.Context, session *models.TaskSession, expected models.TaskSessionState) (bool, error)
	UpdateTaskSessionStateIfCurrent(ctx context.Context, id string, expected, status models.TaskSessionState, errorMessage string) (bool, time.Time, error)
	UpdateTaskSessionState(ctx context.Context, id string, state models.TaskSessionState, errorMessage string) error
	ClaimPromptableTaskSessionIfActive(ctx context.Context, id string) (models.PromptableTaskSessionClaim, error)
	ClaimPromptableTaskSessionIfActiveForIdentity(
		ctx context.Context,
		taskID, id, incarnationID string,
	) (models.PromptableTaskSessionClaim, error)
	UpdateTaskSessionStateIfCurrentIdentity(
		ctx context.Context,
		taskID, id, incarnationID string,
		expected, status models.TaskSessionState,
		errorMessage string,
	) (bool, time.Time, error)
	UpdateTaskSessionBaseCommit(ctx context.Context, id string, baseCommitSHA string) error
	GetTaskSessionByTaskAndAgent(ctx context.Context, taskID, agentInstanceID string) (*models.TaskSession, error)
	UpdateTaskSessionWorktreeBranch(ctx context.Context, sessionID, branch string) error
	UpdateSessionReviewStatus(ctx context.Context, sessionID string, status string) error
	UpdateSessionMetadata(ctx context.Context, sessionID string, metadata map[string]interface{}) error
	SetSessionMetadataKey(ctx context.Context, sessionID, key string, value interface{}) error
	SetSessionMetadataKeyIfAbsent(ctx context.Context, sessionID, key string, value interface{}) (bool, error)
	UpdateSessionContextWindow(ctx context.Context, sessionID string, contextWindow map[string]interface{}) (int64, error)
	RecordTaskSessionCopilotManagedPluginsWarning(ctx context.Context, sessionID string, at time.Time) (time.Time, bool, error)
	SetSessionACPSessionID(ctx context.Context, sessionID, acpSessionID string) (bool, error)
	// Executor running state
	ListExecutorsRunning(ctx context.Context) ([]*models.ExecutorRunning, error)
	UpsertExecutorRunning(ctx context.Context, running *models.ExecutorRunning) error
	GetExecutorRunningBySessionID(ctx context.Context, sessionID string) (*models.ExecutorRunning, error)
	ListExecutorsRunningByTaskID(ctx context.Context, taskID string) ([]*models.ExecutorRunning, error)
	DeleteExecutorRunningBySessionID(ctx context.Context, sessionID string) error
	HasExecutorRunningRow(ctx context.Context, sessionID string) (bool, error)
	UpdateResumeToken(ctx context.Context, sessionID, expectedExecID, resumeToken, lastMessageUUID string) error
	UpdateExecutorRunningStatus(ctx context.Context, sessionID, status string) error
	// RepairExecutorRunningDead repairs a row in place (status=stopped, local_pid
	// cleared, last_seen re-stamped) while preserving resume_token/worktree — used
	// by reconciliation to honor the resume-safety invariant instead of deleting a
	// resumable row.
	RepairExecutorRunningDead(ctx context.Context, sessionID string) error
	// Executor
	GetExecutor(ctx context.Context, id string) (*models.Executor, error)
	// Task
	GetTask(ctx context.Context, id string) (*models.Task, error)
	// ClaimTaskTitleSession atomically assigns the first eligible session to a
	// pending task title. The second return value reports a new claim rather
	// than an idempotent same-owner observation.
	ClaimTaskTitleSession(ctx context.Context, taskID, sessionID string) (owned bool, newlyClaimed bool, err error)
	UpdateTask(ctx context.Context, task *models.Task) error
	// UpdateTaskPreservingDeferredLaunch is UpdateTask for a caller holding a
	// task snapshot old enough to have missed a concurrent write to
	// deferred_launch (any read-modify-write over a task fetched earlier in the
	// same handler). It performs the same write as UpdateTask, except
	// deferred_launch in the payload is replaced by the row's own current
	// value at write time, so the stale snapshot can never resurrect or
	// clobber a concurrent ceiling CAS write.
	UpdateTaskPreservingDeferredLaunch(ctx context.Context, task *models.Task) error
	// SetTaskMetadataKey / RemoveTaskMetadataKey are concurrent-key-safe JSON
	// patch helpers on tasks.metadata (implemented by the sqlite/Postgres
	// repository). Used by startup reconciliation to mark interrupted tasks
	// and by the session-start funnel to clear the marker.
	SetTaskMetadataKey(ctx context.Context, taskID, key string, value interface{}) error
	// SetTaskMetadataKeyIfNotArchived writes one metadata key only when the
	// task row still has archived_at IS NULL (single statement — the archive
	// check and the write cannot be separated by a concurrent archive).
	SetTaskMetadataKeyIfNotArchived(ctx context.Context, taskID, key string, value interface{}) (bool, error)
	RemoveTaskMetadataKey(ctx context.Context, taskID, key string) (bool, error)
	// TakeTaskDeferredLaunchWIPKeys / RestoreTaskDeferredLaunchWIPKeys claim and
	// release the launch-intent half of the shared deferred_launch record
	// without touching the keys another writer owns.
	TakeTaskDeferredLaunchWIPKeys(ctx context.Context, taskID string) (map[string]interface{}, bool, error)
	RestoreTaskDeferredLaunchWIPKeys(ctx context.Context, taskID string, wip map[string]interface{}) error
	// GetTaskDeferredLaunch / SetTaskDeferredLaunchIfUnchanged provide the
	// row-locked compare-and-set the session ceiling uses to write a
	// ceiling_deferred record without losing a concurrent refusal's payload.
	// The prior-state token is threaded as interface{}, opaque to this package,
	// because it is produced by the repository from the stored row's own bytes.
	GetTaskDeferredLaunch(ctx context.Context, taskID string) (map[string]interface{}, interface{}, error)
	SetTaskDeferredLaunchIfUnchanged(ctx context.Context, taskID string, prior interface{}, value map[string]interface{}) (stored bool, lostCompare bool, err error)
	ListChildCompletionRows(ctx context.Context, parentID string) ([]models.ChildCompletionRow, error)
	// CountStepEntries returns the number of committed task_step_transitions
	// rows for (taskID, workflowStepID) — the recorded entry count that backs
	// the {step_entry_number} prompt placeholder (REQ-TWS-001).
	CountStepEntries(ctx context.Context, taskID, workflowStepID string) (int, error)
	// Git snapshots and commits
	GetLatestGitSnapshot(ctx context.Context, sessionID string) (*models.GitSnapshot, error)
	CreateGitSnapshot(ctx context.Context, snapshot *models.GitSnapshot) error
	DeleteLiveMonitorSnapshots(ctx context.Context, sessionID string) error
	UpsertLatestLiveGitSnapshot(ctx context.Context, snapshot *models.GitSnapshot) error
	CreateSessionCommit(ctx context.Context, commit *models.SessionCommit) (bool, error)
	GetSessionCommits(ctx context.Context, sessionID string) ([]*models.SessionCommit, error)
	DeleteSessionCommit(ctx context.Context, id string) error
	// Session listing + delete
	ListTaskSessions(ctx context.Context, taskID string) ([]*models.TaskSession, error)
	ListNonTerminalSessionsByAgentInstance(ctx context.Context, agentInstanceID string) ([]*models.TaskSession, error)
	DeleteTaskSession(ctx context.Context, session *models.TaskSession) error
	// Messages — used by resume to backfill the initial user prompt when a
	// prior launch failed before recordInitialMessage ran.
	ListMessages(ctx context.Context, sessionID string) ([]*models.Message, error)
	// Session history + plan used to build a provider-neutral continuation.
	GetTaskPlan(ctx context.Context, taskID string) (*models.TaskPlan, error)
	// Pending clarification rows — durable guard for on_turn_complete while the user is answering.
	FindActiveClarificationMessagesBySessionID(ctx context.Context, sessionID string) ([]*models.Message, error)
	// Workspace
	GetWorkspace(ctx context.Context, id string) (*models.Workspace, error)
	// Task environment
	GetTaskEnvironment(ctx context.Context, id string) (*models.TaskEnvironment, error)
	GetTaskEnvironmentByTaskID(ctx context.Context, taskID string) (*models.TaskEnvironment, error)
	CreateTaskEnvironment(ctx context.Context, env *models.TaskEnvironment) error
	UpdateTaskEnvironment(ctx context.Context, env *models.TaskEnvironment) error
	// Step-entry CAS markers (see internal/workflow/stepentry) — claim/complete
	// an engine-owned on_enter action at most once per step-entry.
	ClaimStepEntryMarker(ctx context.Context, entryID int64, position int, kind, operationID string, claimedAt time.Time) (bool, error)
	CompleteStepEntryMarker(ctx context.Context, entryID int64, position int, state stepentry.MarkerState, cause string, completedAt time.Time) error
	// GetStepEntryMarkerState reads back a marker's terminal (or in-progress)
	// state after a lost CAS claim, so the caller can tell "already failed"
	// apart from "already done" or "still in progress elsewhere."
	GetStepEntryMarkerState(ctx context.Context, entryID int64, position int) (state stepentry.MarkerState, cause string, found bool, err error)
	// ClearStepDecisionsAndCompleteMarker satisfies AC-B6: clears every
	// decision for (taskID, stepID) and completes the clear_decisions
	// marker in one database transaction, so a crash between the two can
	// never leave the marker showing in_progress after the delete already
	// committed. Only usable when the DecisionStore backing clear_decisions
	// shares this repository's writer DB — see the capability check at
	// dispatchClearDecisionsAtomic's call site.
	ClearStepDecisionsAndCompleteMarker(ctx context.Context, taskID, stepID string, entryID int64, position int, now time.Time) (int64, error)
}

// ClaimTaskTitleSession claims the first-turn generated-title handoff for a
// task. The repository owns the compare-and-set; the orchestrator publishes a
// task update only when this call creates a new owner.
func (s *Service) ClaimTaskTitleSession(ctx context.Context, taskID, sessionID string) (bool, error) {
	if taskID == "" || sessionID == "" {
		return false, nil
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return false, err
	}
	if !models.IsAgentTitlePending(task.Metadata) {
		return false, nil
	}
	owned, newlyClaimed, err := s.repo.ClaimTaskTitleSession(ctx, taskID, sessionID)
	if err != nil {
		return false, err
	}
	if newlyClaimed {
		claimedTask, reloadErr := s.repo.GetTask(ctx, taskID)
		if reloadErr != nil {
			return false, reloadErr
		}
		s.publishTaskUpdated(ctx, claimedTask)
	}
	return owned, nil
}

type reservedPromptTurn struct {
	id           string
	done         chan struct{}
	mu           sync.Mutex
	resolved     bool
	accepted     bool
	afterResolve []reservedPromptCallback
}

type reservedPromptCallback struct {
	owner *reservedPromptCallbackOwner
	run   func(context.Context)
}

func newReservedPromptTurn(id string) *reservedPromptTurn {
	return &reservedPromptTurn{id: id, done: make(chan struct{})}
}

func (r *reservedPromptTurn) resolve(accepted bool) []reservedPromptCallback {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.resolved {
		return nil
	}
	r.resolved = true
	r.accepted = accepted
	close(r.done)
	callbacks := r.afterResolve
	r.afterResolve = nil
	return callbacks
}

func (r *reservedPromptTurn) wait(ctx context.Context) (bool, error) {
	select {
	case <-r.done:
		r.mu.Lock()
		accepted := r.accepted
		r.mu.Unlock()
		return accepted, nil
	case <-ctx.Done():
		return false, ctx.Err()
	}
}

func (r *reservedPromptTurn) deferUntilResolved(callback reservedPromptCallback) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.resolved {
		return false
	}
	r.afterResolve = append(r.afterResolve, callback)
	return true
}

// reservedPromptCallbackOwner gives deferred reservation reconciliation one
// lifecycle owner. Stop prevents new launches, cancels the shared context, and
// waits until every callback has observed cancellation and returned.
type reservedPromptCallbackOwner struct {
	mu      sync.Mutex
	ctx     context.Context
	cancel  context.CancelFunc
	stopped bool
	workers sync.WaitGroup
}

func newReservedPromptCallbackOwner() *reservedPromptCallbackOwner {
	ctx, cancel := context.WithCancel(context.Background())
	return &reservedPromptCallbackOwner{ctx: ctx, cancel: cancel}
}

func (o *reservedPromptCallbackOwner) launch(callback func(context.Context)) bool {
	if o == nil || callback == nil {
		return false
	}
	o.mu.Lock()
	if o.stopped {
		o.mu.Unlock()
		return false
	}
	ctx := o.ctx
	o.workers.Add(1)
	o.mu.Unlock()
	go func() {
		defer o.workers.Done()
		callback(ctx)
	}()
	return true
}

func (o *reservedPromptCallbackOwner) stop() {
	if o == nil {
		return
	}
	o.mu.Lock()
	if !o.stopped {
		o.stopped = true
		o.cancel()
	}
	o.mu.Unlock()
	o.workers.Wait()
}

type passthroughDispatchToken struct {
	cancel context.CancelFunc
}

// dynamicRecoveryTimer is the single per-session dynamic recovery timer and
// the route generation it was armed for. A timer armed for a stale generation
// never replaces a newer one.
type dynamicRecoveryTimer struct {
	timer      *time.Timer
	generation int64
}

// Service is the main orchestrator service
type Service struct {
	autonomousExecutorContext func(context.Context, string, string) (context.Context, error)
	config                    ServiceConfig
	logger                    *logger.Logger
	eventBus                  bus.EventBus
	taskRepo                  scheduler.TaskRepository
	repo                      sessionExecutorStore
	promptTargets             taskPullRequestTargetStore
	agentManager              executor.AgentManagerClient
	// deliverySessionStateTestHook pauses the correction between its pre-guard
	// proof and guarded recheck in deterministic race tests.
	deliverySessionStateTestHook func()
	workflowCompletionVerifier   WorkflowCompletionVerifier
	workflowCompletionStateStore WorkflowCompletionStateStore
	workflowProcessObserver      WorkflowProcessObserver
	// ACP mode and model reports mutate one selector snapshot per session.
	sessionSettingsSnapshotLocks [64]sync.Mutex
	// remoteContinuity owns the revisioned recovery projection per session.
	remoteContinuity remoteContinuityProjectionState

	// lowDiskResumeTimers owns the bounded healthy-storage windows for durable
	// low-disk continuations. The worker set is joined before service teardown.
	lowDiskResumeMu           sync.Mutex
	lowDiskResumeTimers       map[string]*lowDiskResumeTimer
	lowDiskResumeWorkers      sync.WaitGroup
	lowDiskResumeStopped      bool
	lowDiskResumeHealthyFor   time.Duration
	lowDiskResumeWait         func(context.Context, time.Duration) error
	lowDiskResumeAdmissionMux [64]sync.Mutex

	// Components
	queue     *queue.TaskQueue
	executor  *executor.Executor
	scheduler *scheduler.Scheduler
	watcher   *watcher.Watcher

	// Message queue service for queueing messages while agent is running
	messageQueue                   *messagequeue.Service
	managedInputStorage            messagequeue.ManagedInputStorage
	passthroughDispatchMu          sync.Mutex
	passthroughDispatches          map[string]map[*passthroughDispatchToken]struct{}
	initialCreatePromptMu          sync.Mutex
	initialCreatePromptPassthrough map[string]initialCreatePromptPassthroughEvidence

	// autoStartOnCreateMu serializes the local ownership hand-off for the
	// durable auto-start-on-create marker. The database marker survives a
	// process restart; this map prevents recovery and event delivery from
	// reclaiming the same marker while its detached launch is still running.
	autoStartOnCreateMu       sync.Mutex
	autoStartOnCreateInFlight map[string]struct{}

	// prepareResultMu orders progress markers and completion snapshots for the
	// same session before they update durable preparation metadata.
	prepareResultMu sync.Mutex

	// ceilingEntryAdmissionLocks serialize the durable workflow-entry binding,
	// ceiling queue, and task-state reconciliation for one task. The lock is
	// deliberately task-scoped so unrelated queued launches can progress in
	// parallel while an old entry cannot race a successor route.
	ceilingEntryAdmissionLocksMu sync.Mutex
	ceilingEntryAdmissionLocks   map[string]*ceilingEntryAdmissionLock
	// ceilingEntryDispatchCommits retain immutable workflow-entry ownership
	// after the admission lock is released and while provider I/O is in flight.
	// Route writers consult this map so a successor cannot replace the route in
	// the validation-to-dispatch window.
	ceilingEntryDispatchCommitsMu sync.Mutex
	ceilingEntryDispatchCommits   map[string]*ceilingEntryDispatchCommit

	// Message creator for saving agent responses
	messageCreator MessageCreator
	// turnErrorRecorder persists durable task attention for a manual retained
	// failure. Nil leaves the historical settlement behavior unchanged.
	turnErrorRecorder TaskTurnErrorRecorder

	// transientRetryMessages owns durable cleanup of persisted retry notices.
	// It is optional for focused tests and pre-composition callers.
	transientRetryMessages TransientRetryMessageService
	streamingRetractions   StreamingMessageRetractionService
	// transientRetryNoticeStates serializes notice writes and cleanup by
	// session. Entries are reference counted while callers use the mutex,
	// retained while a prompt/retry is active, and retained for a bounded fence
	// interval after retirement.
	transientRetryNoticeStatesMu sync.Mutex
	transientRetryNoticeStates   map[string]*transientRetryNoticeState
	transientRetryNoticeFenceTTL time.Duration
	// sessionQueuePurgeNotifierRegistered means the task repository owns
	// queue cleanup and status publication after DeleteTaskSession commits.
	// DeleteSession keeps its fallback cleanup for focused compositions that
	// cannot register the repository callback, but must not publish twice when
	// the callback is active.
	sessionQueuePurgeNotifierRegistered bool

	sessionAttachmentCleaner    SessionAttachmentCleaner
	sessionAttachmentTransferer SessionAttachmentTransferer
	// subagentContexts optionally persists a relational record of subagent
	// (Task tool) invocations recognized on the tool-call frame paths. Nil is
	// safe: both call sites guard on it. See SetSubagentContextRecorder.
	subagentContexts           SubagentContextRecorder
	projectTaskAdmissions      sync.Map
	agentProjectsEnabled       bool
	agentProjectLaunchResolver func(context.Context, *models.Task, *models.TaskSession, string, string, string) (string, string, string, error)

	// agentProfileRecentUseRecorder optionally persists the task_create profile
	// selected by a deferred launch after its agent starts successfully.
	agentProfileRecentUseRecorder AgentProfileRecentUseRecorder

	// Turn service for managing session turns
	turnService TurnService

	// Native usage binding recovery: unresolved observations are bounded in
	// memory and persisted through the task repository when available.
	nativeUsagePendingMu sync.Mutex
	nativeUsageDrainMu   sync.Mutex
	nativeUsagePending   map[string]*pendingNativeUsageObservation
	nativeUsageRetryWG   sync.WaitGroup
	usageAdmission       func(context.Context, *bus.Event) error

	// Task event publisher for emitting task.updated events.
	// Task service owns the rich payload; orchestrator delegates.
	taskEvents                   TaskEventPublisher
	feederPulls                  FeederPullReconciler
	backgroundWorkObserver       BackgroundWorkObserver
	deferredBackgroundWorkRepair sync.Map
	idleSettlementRetries        sync.Map
	backgroundWorkSettleMu       sync.Mutex
	backgroundWorkSettleCtx      context.Context
	backgroundWorkSettleCancel   context.CancelFunc
	backgroundWorkSettleStopped  bool
	backgroundWorkSettleWorkers  *sync.WaitGroup
	backgroundWorkSettleDrain    chan struct{}

	// launchAttachmentClaimer binds staged descriptors before any launch intent
	// can dispatch them to the runtime. Inline attachments need no claim.
	launchAttachmentClaimer LaunchAttachmentClaimer
	attachmentReader        AttachmentReader

	// sessionAccessCheck enforces per-user workspace scoping on the
	// session-keyed WS actions. Nil = unscoped. See SetSessionAccessChecker.
	sessionAccessCheck  func(ctx context.Context, sessionID string) error
	sessionControlCheck func(ctx context.Context, sessionID string) error
	sessionPromptCheck  func(ctx context.Context, sessionID string) error
	taskPromptCheck     func(ctx context.Context, taskID, sessionID string) error

	// coordinatorStandingInstructions builds the Standing Instructions
	// system-prompt content for a coordinator conversation's first turn
	// (docs/specs/coordinator/system-design/copilot.md#standing-instructions).
	// Nil = no block is attached. See SetCoordinatorStandingInstructionsReader.
	coordinatorStandingInstructions func(ctx context.Context, coordinatorID, workspaceName, workspaceID string) (string, error)

	// unattendedPermissionHandler denies a permission request of a coordinator's
	// unattended turn; nil = requests wait for a person. Set once at wiring.
	unattendedPermissionHandler UnattendedPermissionHandler

	// backgroundProbeConfig holds the validated KANDEV_PARKED_PROBE_BUDGET /
	// KANDEV_PARKED_PROBE_INTERVAL tuning knobs for the background-workload
	// liveness probe (spec docs/specs/disambiguate-waiting/spec.md). Loaded
	// once at construction; see LoadBackgroundProbeConfig.
	backgroundProbeConfig BackgroundProbeConfig

	// backgroundProbe is the parked-projection's BackgroundProbe port
	// (task-05). Defaults to an adapter over ProbeBackgroundWorkloads;
	// overridable via SetBackgroundProbe for tests.
	backgroundProbe BackgroundProbe

	// parkedMu guards parkedStates, the per-session parked-projection state
	// (spec: Data model -> Parked projection). One critical section covers
	// the boolean, its revision, and the last probe sample together (D1),
	// mirroring CancellationPendingSnapshot (task_operations.go).
	commandSessions sync.Map
	parkedMu        sync.Mutex
	parkedStates    map[string]*parkedSessionState

	// taskParkedStates is the task-level parked_on_background_work OR-aggregate
	// (spec: Data model -> Task-level projection), keyed by task ID. Guarded by
	// parkedMu — the same critical section as parkedStates — because computing
	// the OR reads every session currently tracked for a task. Never derived by
	// max()-ing member sessions' revisions; it carries its own monotonic
	// counter that increments only when the aggregated boolean itself flips.
	taskParkedStates map[string]*taskParkedState

	// parkedEpoch is this process's start time in Unix nanoseconds, fixed for
	// the process's life and identical on every parked carrier (spec: Data
	// model -> Revision epoch). It is what lets a client tell "the backend
	// restarted" apart from "a stale frame arrived late".
	parkedEpoch uint64

	// parkedLoopMu guards the sampling-loop worker lifecycle, mirroring
	// sendNowCtx/sendNowCancel/sendNowWorkers: lazily created, cancelled and
	// drained on Stop (AC-53's backend-shutdown exit).
	parkedLoopMu      sync.Mutex
	parkedLoopCtx     context.Context
	parkedLoopCancel  context.CancelFunc
	parkedLoopStopped bool
	parkedLoopWorkers sync.WaitGroup

	// silentRestore workers are bounded to the startup inventory and joined
	// during shutdown before the repositories and runtime are torn down.
	silentRestoreMu           sync.Mutex
	silentRestoreCancel       context.CancelFunc
	silentRestoreWake         chan struct{}
	silentRestoreWorkers      sync.WaitGroup
	silentRestoreStopped      bool
	silentRestoreQueue        *restartRestoreQueue
	silentRestoreOwnerContext silentRestoreOwnerContextResolver

	// taskAccessCheck is the task-keyed sibling of sessionAccessCheck, for
	// entry points that name a task rather than a session (session.launch,
	// session.ensure). Nil = unscoped.
	taskAccessCheck func(ctx context.Context, taskID string) error

	// taskLifecycleDeleter owns cleanup of automation tasks abandoned before
	// their run was durably recorded.
	taskLifecycleDeleter taskLifecycleDeleter
	// prTaskLifecycle moves, archives, and deletes reuse_per_pr tasks.
	prTaskLifecycle automationPRTaskLifecycle
	// retrackedSessionCheck reports successful adoption only. A false result
	// does not prove a remote owner is dead; startup reconciliation consults
	// pendingRemoteRecoveryCheck first. See SetRetrackedSessionChecker.
	retrackedSessionCheck func(sessionID string) bool
	// pendingRemoteRecoveryCheck reports the exact remote execution whose
	// retryable recovery guard is still held. Pending ownership preserves its
	// session projection without claiming that the execution was successfully
	// re-tracked.
	pendingRemoteRecoveryCheck func(sessionID, executionID string) bool

	// routeActionHandler is owned by the dynamic conductor composition. The
	// orchestrator only validates/authorizes the request and returns the
	// authoritative route snapshot; concrete and dynamic callers share this
	// seam.
	routeActionHandler func(context.Context, RouteActionRequest) (*RouteActionResult, error)

	// routeActionLocks serializes manual route actions for one session from the
	// active-turn check through handler completion. It is separate from
	// cancelInFlight because route handlers can reach the lifecycle lock.
	routeActionLocksMu sync.Mutex
	routeActionLocks   map[string]*routeActionOperationLock

	// midTurnFailovers tracks the opt-in automatic Try next handoffs per
	// session so each failed generation hands off at most once.
	midTurnFailovers midTurnFailoverState

	// profileExecutionResolver is the shared logical-to-concrete profile
	// boundary used by task and workflow launch paths.
	profileExecutionResolver *agentruntime.ProfileExecutionResolver
	// dynamicConductor is the long-lived lifecycle owner for dynamic sessions.
	// It is rebuilt when the resolver changes so tests replacing the resolver
	// cannot retain a conductor bound to the old engine.
	dynamicConductorMu       sync.Mutex
	dynamicConductor         *dynamicruntime.Conductor
	dynamicConductorResolver *agentruntime.ProfileExecutionResolver
	// fixedAttempts holds the one-turn permissions of waiting fixed sessions.
	fixedAttempts fixedProfileAttempts
	// candidateAgents reports which agent a concrete candidate profile runs.
	candidateAgents candidateAgentResolver

	// mcpSelectionWriter persists task-session MCP selections at the launch
	// boundary. It is optional so focused orchestrator tests and older callers
	// retain the legacy runtime path.
	mcpSelectionWriter MCPSelectionWriter

	// dynamicRecovery owns durable reset/retry deadlines. Only pending states
	// are scheduled after restart; a retrying state means dispatch may have
	// crossed the process boundary and remains manual until reconciled.
	dynamicRecoveryMu                 sync.Mutex
	dynamicRecoveryCtx                context.Context
	dynamicRecoveryCancel             context.CancelFunc
	dynamicRecoveryTimers             map[string]*dynamicRecoveryTimer
	workflowWaitRecoveryMu            sync.Mutex
	workflowWaitRecoveryCancel        context.CancelFunc
	workflowWaitRecoveryWorkers       sync.WaitGroup
	workflowCompletionRecoveryMu      sync.Mutex
	workflowCompletionRecoveryCancel  context.CancelFunc
	workflowCompletionRecoveryWorkers sync.WaitGroup
	// failedRouteRetryDeferrals records the generation whose automatic retry
	// deferral was already logged at Info, so a turn that keeps the retry
	// waiting does not repeat that line every minute.
	failedRouteRetryDeferrals map[string]int64

	// titleBranchRuntime performs the lifecycle-owned Git branch rename after
	// an agent resolves a prompt-first task title. It is optional for tests and
	// installations that do not configure an agent runtime.
	titleBranchRuntime titleBranchRuntime

	// pendingTaskTitles adopts qualified provider titles as task titles.
	pendingTaskTitles  pendingTaskTitleSetter
	titleBranchWorkers titleBranchWorkers

	// Workflow step getter for prompt building
	workflowStepGetter WorkflowStepGetter

	// officeLaunchProfilePreview returns the execution profile Office would
	// launch an agent with, without recording any routing decision.
	officeLaunchProfilePreview OfficeLaunchProfilePreviewFunc

	// stepHistoryRecorder persists the ADR 0015 audit row for orchestrator
	// step transitions: auto-advance (StepTransitionTriggerAutoComplete) and
	// the deferred move_task_kandev path (StepTransitionTriggerManual).
	// Optional.
	stepHistoryRecorder StepHistoryRecorder

	// Reads task dependency state for the auto-start gate and the
	// dependency-resolution reaction. Nil-safe: when unset, no task has
	// dependencies so nothing is gated.
	dependencyReader TaskDependencyReader

	// Routes an Office task's terminal-step completion through Office's own
	// status pipeline (approval gate included) instead of the orchestrator's
	// raw state write. Nil-safe: when unset, terminal completion for an
	// Office task is skipped rather than falling back to the raw write,
	// which would bypass the gate.
	officeTaskStatusUpdater        OfficeTaskStatusUpdater
	workspaceRecoveryErrorReporter workspaceRecoveryErrorReporter
	workspaceRecoveryStatusReader  workspaceRecoveryStatusReader

	// Resolves the agent family names written in configure_session rules onto
	// canonical agent IDs. Nil-safe: when unset, rule matching falls back to an
	// exact string comparison.
	agentFamilyResolver  AgentFamilyResolver
	workflowRuleProfiles workflowRuleProfileReader

	// Prompt reference expander for resolving "@name" saved-prompt
	// references in the effective workflow-step prompt. Nil-safe: when
	// unset, buildWorkflowPrompt leaves the prompt unchanged.
	promptExpander PromptReferenceExpander

	// Workflow engine for typed state-machine evaluation of step transitions
	workflowEngine *engine.Engine
	workflowStore  *workflowStore
	// operationLedger is the OperationID idempotency ledger every
	// workflowStore initWorkflowEngine builds shares, so rebuilding the
	// engine (any Set* call) never discards a marked operation. Its zero
	// value is usable and it is never reassigned — see
	// docs/specs/workflow-engine-operation-ledger-lifetime/spec.md.
	operationLedger operationLedger
	// agentErrorDeps bundles the engine, callback registry and store the
	// on_agent_error dispatch reads, published as one atomic value by
	// initWorkflowEngine so a dispatch racing a Set* reinit never pairs a new
	// engine with a stale registry or store (see agentErrorDispatchDeps' own
	// doc comment).
	agentErrorDeps atomic.Pointer[agentErrorDispatchDeps]
	// childCompletionLocks serializes duplicate on_children_completed deliveries.
	childCompletionLocksMu               sync.Mutex
	childCompletionLocks                 map[string]*childCompletionOperationLock
	parentChildrenCompletionWakeRecorder func(context.Context, string, string, string, string) error
	// officeTerminalCompletionLocks serializes concurrent
	// markOfficeTaskCompletedForTerminalStep deliveries for the same task, so
	// two deliveries racing past the taskRuntimeStateMu check above cannot
	// both call the Office status seam and both fire completion side
	// effects. Keyed per task rather than using taskRuntimeStateMu itself,
	// because the seam runs Office's reactivity pipeline and publishes
	// events — holding the global lock across that call risks lock
	// inversion.
	officeTerminalCompletionLocksMu sync.Mutex
	officeTerminalCompletionLocks   map[string]*childCompletionOperationLock

	// agentErrorOperationLocks serializes concurrent on_agent_error dispatches
	// that carry the same operation id — the load -> evaluate -> commit ->
	// mark window, held from before the task/session/MachineState load so a
	// blocked racer always reloads state rather than evaluating a
	// PreloadedState built before another racer's commit. Deliberately a
	// separate map from childCompletionLocks: coupling two unrelated
	// triggers' contention through one map would let a change to either
	// lock's lifetime silently affect the other.
	agentErrorOperationLocksMu sync.Mutex
	agentErrorOperationLocks   map[string]*agentErrorOperationLock
	// onProcessOnEnterComplete is a package-test hook for synchronizing with
	// applyEngineTransition's asynchronous processOnEnter goroutine.
	onProcessOnEnterComplete func()
	// beforeProcessOnEnter is a package-test seam for the window between a
	// committed move and its on_enter work.
	beforeProcessOnEnter func()
	// beforeNativeAsyncStepCompletionEvaluation is a package-test hook that
	// runs after asynchronous completion qualification and before the engine
	// reloads the task.
	beforeNativeAsyncStepCompletionEvaluation func()
	// queuedMoveExitStart and queuedMoveExitComplete are package-test hooks
	// for the durable source-exit barrier.
	onQueuedMoveExitStart             func()
	onQueuedMoveExitComplete          func()
	onTaskQueuePromotionEntryComplete func()
	// onManualMoveLifecycleStart blocks the admitted manual-move lifecycle in
	// package tests so feeder promotion ordering can be asserted.
	onManualMoveLifecycleStart func()
	// onQueuedMessageExecutionComplete is a package-test hook that fires after
	// an asynchronous queued-message worker has released its dispatch
	// reservation. It lets tests wait for the full worker lifecycle instead of
	// observing only the prompt call.
	onQueuedMessageExecutionComplete func()
	projectQueueConsumedRecorder     func(context.Context, string, string)
	// queuedMoveLifecycleLocks serializes source-exit work per task. The
	// completion marker remains durable so a restart can safely resume work.
	queuedMoveLifecycleLocks sync.Map
	// deferredMoveDrains protects the source queue until asynchronous step entry
	// has selected its recipient. Each worker releases only its own move.
	deferredMoveDrains sync.Map // messagequeue.QueueSessionIdentity -> *messagequeue.PendingMove
	// officeStalledSignals dedupes the Office stranded-signal surfacing so a
	// still-stranded signal is reported once, not on every 30-second reaper
	// tick. Keyed by session ID, step ID and the signal's SignaledAt, so a
	// genuinely new signal on the same session reports again. Deliberately
	// in-memory: the surfaced state is derived and cheap to recompute, and a
	// backend restart re-reporting each stranded signal once is preferable to
	// a schema migration. Pruned against the live session set at the end of
	// every complete scan, so it cannot outgrow the active-session list.
	officeStalledSignals sync.Map
	// officeDecisionWaiting dedupes the Office decision-waiting surfacing on
	// the same terms as officeStalledSignals above. Keyed by task ID and step
	// ID, so a task that moves on and later returns to a decision step (a
	// rejection round) is reported again while a task sitting still is
	// reported once. Pruned against the live candidate set at the end of
	// every complete scan.
	officeDecisionWaiting sync.Map
	// officeStallDependenciesMu protects detector dependencies that are wired
	// after Service.Start while the idle reaper can already read them.
	officeStallDependenciesMu sync.RWMutex
	// officeRunInFlight answers whether a task still has a queued or claimed
	// run, the decision-waiting detector's false-positive guard. Nil until
	// wired (SetOfficeRunInFlightReader); the detector reports nothing and
	// counts a skip while it is.
	officeRunInFlight officeRunInFlightReader
	// engineOptions are applied each time initWorkflowEngine runs. Wired
	// from cmd/kandev (Phase 3.2) to plug Phase 2 ADR-0004 dependencies
	// — RunQueueAdapter, ParticipantStore, DecisionStore, and the CEO /
	// Primary agent resolvers — without coupling the orchestrator to
	// the office or runs packages.
	engineOptions []engine.Option

	// Phase 2 (ADR-0004) callback dependencies, set via dedicated
	// setters from cmd/kandev. When set, buildWorkflowCallbacks
	// registers the queue_run / clear_decisions /
	// queue_run_for_each_participant callbacks with these
	// dependencies. Nil-safe: missing deps simply skip registration.
	engineRunQueue     engine.RunQueueAdapter
	engineParticipants engine.ParticipantStore
	engineDecisions    engine.DecisionStore
	enginePrimary      engine.PrimaryAgentResolver
	engineCEOResolver  engine.CEOAgentResolver
	// Phase 8 dependencies — also nil-safe.
	engineTaskCreator      engine.TaskCreator
	engineWorkflowSwitcher engine.WorkflowSwitcher

	// Review participant seats (REQ-OFFICE-REVIEW-SEATS-001) dependencies —
	// also nil-safe. buildWorkflowCallbacks registers ensure_participant_seat
	// once engineParticipantSeatWriter is set; engineParticipantSeatCaster
	// may still be nil at that point (wired separately once the Office seat
	// caster exists), in which case EnsureParticipantSeatCallback itself
	// reports ErrActionNotYetWired only for entries that actually need to
	// cast a new seat.
	engineParticipantSeatWriter engine.ParticipantSeatWriter
	engineParticipantSeatCaster engine.ParticipantSeatCaster

	// engineAgentProfiles wires the quorum guard's AgentProfileResolver
	// (REQ-OFFICE-REVIEW-SEATS-004.3): dropping a required seat whose agent
	// profile was deleted after the seat was cast. Also nil-safe — an
	// unwired resolver leaves every seat counted, matching prior behavior.
	engineAgentProfiles engine.AgentProfileResolver

	// Native code review. When set, buildWorkflowCallbacks registers the
	// run_code_review on_enter action. Nil-safe: without it the action kind
	// simply has no callback and the engine treats it as a no-op.
	reviewRunner ReviewRunner

	// GitHub service for PR auto-detection on push
	githubService GitHubService
	// prDiscoveryWait is nil in production and overridable by package tests so
	// retry diagnostics can be exercised without real-time delays.
	prDiscoveryWait func(context.Context, time.Duration) bool
	// ciAutomationInFlight serializes each PR's evaluation and coalesces one
	// follow-up request instead of dropping an event that arrives mid-run.
	ciAutomationInFlight ciAutomationCoordinator

	// GitLab MR lifecycle notification automation. Nil-safe: without it,
	// gitlab.task_mr.updated events are observed but no lifecycle prompt is
	// ever evaluated.
	gitlabMRAutomation taskMRAgentAutomationService
	// mrAutomationInFlight prevents overlapping poll ticks from running the
	// lifecycle evaluation pass twice for the same (task, repository, iid).
	mrAutomationInFlight sync.Map

	// Office task-handoffs materializer (phase 6 wiring) — invoked from
	// PrepareTaskSession to flip workspace groups to materialized once
	// their owner task has a session with worktree details. Optional;
	// nil-safe.
	workspaceMaterializer WorkspaceMaterializer

	// Review task creator for auto-creating tasks from review watch PRs
	reviewTaskCreator ReviewTaskCreator

	// Issue task creator for auto-creating tasks from issue watch events
	issueTaskCreator IssueTaskCreator

	// Watcher dispatch coordinator: single seam for the watcher→task pipeline.
	// Constructed lazily once issueTaskCreator is wired (see SetIssueTaskCreator).
	watcherCoordinator *WatcherDispatchCoordinator

	// Watcher throttle state. watcherTaskCount counts committed open watcher-
	// created tasks (DB-backed source of truth across restarts). pendingByWatch
	// tracks in-process events whose dedup row has not yet been written —
	// without it, a burst of events read the same stale COUNT(*) before any
	// goroutine commits, and the cap is silently overshot. Both reads and the
	// pending increment happen under watcherMu to prevent the burst race.
	watcherTaskCount WatcherTaskCounter
	watcherMu        sync.Mutex
	pendingByWatch   map[string]int
	// watcherSaturated tracks per-watch whether the last gate result was
	// "deferred", so we log the state-transition Warn ("cap reached" /
	// "cap cleared") only once per transition instead of every event.
	watcherSaturated map[string]bool

	// profileLookup answers "is this agent profile still live?" for the
	// dispatch pre-flight. Set via SetProfileLookup from main; nil-safe so
	// the legacy code path (and tests without profile wiring) keep working.
	profileLookup ProfileLookup
	// repoChecker answers "does this bound repository still exist?" for the
	// dispatch pre-flight. Set via SetRepositoryChecker from main; nil-safe.
	repoChecker RepositoryChecker
	// modelInfoLookup resolves optional model metadata from models.dev. Nil-safe;
	// ACP context-window events remain authoritative when they include a size.
	modelInfoMu           sync.RWMutex
	modelInfoLookup       ModelInfoLookup
	runtimeModelBySession sync.Map

	// Jira service for issue watch dedup operations
	jiraService JiraService
	// jiraSource adapts jiraService onto WatcherSource. Built once in
	// SetJiraService so handlers don't allocate per bus event.
	jiraSource *JiraWatcherSource

	// Linear service for issue watch dedup operations
	linearService LinearService
	// linearSource adapts linearService onto WatcherSource. Built once in
	// SetLinearService so handlers don't allocate per bus event.
	linearSource *LinearWatcherSource

	// Sentry service for issue watch dedup operations
	sentryService SentryService
	// sentrySource adapts sentryService onto WatcherSource. Built once in
	// SetSentryService so handlers don't allocate per bus event.
	sentrySource *SentryWatcherSource
	// GitLab service + task creators for auto-creating tasks from review /
	// issue watch events. When the task creators are nil the events are
	// logged but no tasks are created — matches the GitHub flow when a
	// workspace has no task creator wired.
	gitlabService      GitLabWatchService
	gitlabReviewSource *GitLabReviewWatcherSource
	gitlabIssueSource  *GitLabIssueWatcherSource
	// gitlabMRLinkService auto-links merge requests opened outside Kandev's
	// Create-PR action, mirroring what githubService does for PRs. Separate
	// from gitlabService (the review/issue watch surface) — see
	// GitLabMRLinkService's doc comment.
	gitlabMRLinkService GitLabMRLinkService

	// Repository resolver for cloning + finding/creating repos for review tasks
	repositoryResolver RepositoryResolver

	// Automation service for handling automation triggers
	automationService AutomationService

	// Worktree reaper — reclaims the workspaces of automation runs that have
	// aged out of the per-automation retention window. Nil-safe: most tests
	// construct the service without one, and an install with no worktree
	// manager simply keeps every run's checkout. Set via SetWorktreeManager.
	worktreeReaper automationWorktreeReaper

	// taskLaunchRecoveryWorktree resolves live remote defaults for the explicit
	// task.launch.recover action. It is nil in isolated orchestrator tests.
	taskLaunchRecoveryWorktree taskLaunchRecoveryWorktree
	// taskLaunchRecoveryTasks is the task-service seam used by the same action
	// for exact base-branch writes, remote-branch validation, and terminal moves.
	taskLaunchRecoveryTasks taskLaunchRecoveryTaskService
	// taskLaunchRecoveryRepo carries the repository reads and repository-default
	// writes that are outside sessionExecutorStore's common contract.
	taskLaunchRecoveryRepo taskLaunchRecoveryRepository

	// idleReaper is the periodic background loop that calls
	// reclaimIdleSession on rows older than idleReaperMinIdle. Nil-safe:
	// callers that don't need the reaper (most tests, ephemeral
	// orchestrator instances) leave it nil and startIdleSessionReaper
	// / stopIdleSessionReaper no-op. See idle_session_reaper.go.
	idleReaper *idleSessionReaper

	idleParkingMu         sync.Mutex
	idleParkingCandidates map[idleParkingCandidateKey]time.Time
	idleParkingFocusAt    map[string]time.Time
	idleParkingInFlight   map[idleParkingCandidateKey]struct{}

	// lspLeases pins an execution while a browser-independent language-server
	// lease owns its task-host stream. The gateway is wired through this narrow
	// interface to avoid importing its WebSocket package here.
	lspLeases LSPLeaseLifecycle

	// sessionCeiling is the instance-wide admission controller for agent
	// session launches. Its initial effective capacity is resolved by the
	// composition root and can be changed by the install Settings service.
	sessionCeiling *sessionCeilingController
	// messageCapacityWaits tracks process-local queue heads blocked only by
	// the session ceiling. It starts empty after restart by design.
	messageCapacityWaits     *messageCapacityWaitRegistry
	messageCapacityWaitsOnce sync.Once

	// ceilingSweeper is the single background goroutine that expires stale
	// reservations (AC-7) and retries deferred launches (AC-15, AC-17a).
	// Nil-safe like idleReaper: callers that don't need it leave it nil and
	// startCeilingSweeper / stopCeilingSweeper no-op. See ceiling_sweep.go.
	ceilingSweeper          *ceilingSweeper
	dependencyLaunchSweeper *dependencyLaunchSweeper
	idleQueueDrain          idleQueueDrainBackoff

	// launchCredentialReminter re-mints short-lived Office runtime
	// credentials immediately before a launch that carries Office run
	// identity, so the token names the session the launch actually uses.
	// Nil is the common case; see LaunchCredentialReminter.
	launchCredentialReminter LaunchCredentialReminter

	// ceilingDeferredLaunchSettler lets the component that queued a
	// ceiling-deferred launch settle its own durable record once the ceiling
	// replay admits or terminally drops that launch. Nil is the common case;
	// see CeilingDeferredLaunchSettler.
	ceilingDeferredLaunchSettler CeilingDeferredLaunchSettler

	// lifecycleSweepCancel / lifecycleSweepWorkers own the one-shot
	// background goroutine that runs reconcileTaskLifecycleTokens and
	// reconcilePendingDependencyLaunches after the watcher and scheduler
	// have started. See startLifecycleSweepAsync / stopLifecycleSweepAsync.
	// lifecycleSweepMu guards lifecycleSweepCancel and lifecycleSweepStopped:
	// Start sets running=true well before it reaches startLifecycleSweepAsync,
	// so a concurrent Stop can otherwise read lifecycleSweepCancel while it is
	// still nil and return before Start launches an uncancellable sweep.
	lifecycleSweepMu      sync.Mutex
	lifecycleSweepCancel  context.CancelFunc
	lifecycleSweepStopped bool
	lifecycleSweepWorkers sync.WaitGroup

	// orphanReentryWorkers tracks detached re-entry goroutines from
	// reenterSchedulingOrphanStep so that Stop can join them without blocking
	// the startup sweep. See stopOrphanReentryWorkers.
	orphanReentryWorkers sync.WaitGroup

	// unreclaimedWorkspaces holds the automation runs whose workspace removal
	// was attempted and did not actually free the directory. Retention selects
	// candidates by "still has a live worktree row", and a failed removal can
	// leave a run with no live row and a full checkout, invisible to every
	// later sweep — this is how it gets retried instead of written off. See
	// queueAutomationWorkspaceReclaim.
	unreclaimedWorkspaces   map[string]struct{}
	unreclaimedWorkspacesMu sync.Mutex

	// Clarification canceller — cancels pending clarifications when agent's turn completes
	clarificationCanceller ClarificationCanceller

	// Push tracker: "<sessionID>|<repository_name>" -> last known ahead count.
	// The repository_name segment is required for multi-repo: each repo emits
	// its own git status events, and keying by sessionID alone made events
	// from different repos overwrite each other's ahead counts (so only one
	// push got detected per session). Single-repo / repo-less sessions key
	// against an empty repository_name.
	pushTracker sync.Map

	// gitSnapshotCache throttles per-session writes of the live git status
	// snapshot (used by handleGitStatusUpdate -> persistGitStatusSnapshot).
	gitSnapshotCache *gitSnapshotCache

	// Active turns map: sessionID -> turnID
	activeTurns sync.Map

	// carriedTurns maps a session to the turn that was running when a move kept
	// it open. That turn belongs to the source step, so its end must not run
	// the destination's on_turn_complete.
	carriedTurns sync.Map
	// scheduledTurnOrder serializes scheduled completion against late start
	// frames across independent stream and agent-ready subscriptions.
	scheduledTurnOrderMu sync.Mutex
	scheduledTurnOrder   map[string]*scheduledTurnOrderState
	// reservedPromptTurns keeps durably created turns private until agentctl
	// accepts their prompt. Each reservation broadcasts its accepted-or-rolled-
	// back result so a concurrent ready event can wait, then revalidate prompt
	// generation before touching turn or workflow state.
	reservedPromptTurns sync.Map
	// reservedPromptCallbacks owns the reconciliation callbacks released when
	// a prompt reservation settles. The owner is replaced on Start and drained
	// before scheduler/watcher teardown on Stop.
	reservedPromptCallbacksMu sync.Mutex
	reservedPromptCallbacks   *reservedPromptCallbackOwner

	// dispatchingQueued tracks the pre-acceptance reservation for the exact
	// queued message handed to an async worker. acceptedQueuedDispatch keeps
	// the same ownership visible after the worker claims RUNNING until its turn
	// settles, so late predecessor events cannot cancel or duplicate the FIFO
	// successor. The live phase still allows Send Now to replace that successor
	// after provider acceptance. The two maps are managed by
	// queued_dispatch.go and are arbitrated through cancelInFlight.
	dispatchingQueued      sync.Map
	acceptedQueuedDispatch sync.Map
	// queuedDispatchDrainPending records a boot-ready event that arrived while
	// another queued dispatch still owned the session. The worker consumes the
	// marker after it clears that reservation and starts one deferred drain.
	queuedDispatchDrainPending sync.Map // map[sessionID]struct{}

	// afterReadyLifecycleReservation is a deterministic test seam for the
	// narrow interval after handleAgentReady releases its per-session guard
	// and before it starts a deferred durable-lifecycle dispatch.
	afterReadyLifecycleReservation func()
	// afterBusyAutoStartSessionRead is a deterministic test seam for the
	// interval after a workflow auto-start (callback or on_enter) reads a
	// mid-turn session and before it queues the step prompt.
	afterBusyAutoStartSessionRead func()
	// agentReadyReservationWaitTimeout is a deterministic test seam. Zero uses
	// the production timeout derived from the prompt dispatch budgets.
	agentReadyReservationWaitTimeout time.Duration

	// foregroundActivity tracks, per session, whether the open turn is actively
	// generating in the foreground or only waiting on a spawned background task
	// (subagent / run-in-background shell). Keyed sessionID -> *turnActivity;
	// see turn_activity.go. This is best-effort accounting state and does not
	// relax the coarse RUNNING admission policy.
	// foregroundActivityMu protects record identity: lookups lock the selected
	// record before releasing it, and execution teardown uses the same order
	// before detaching an unused record.
	foregroundActivityMu sync.Mutex
	foregroundActivity   map[string]*turnActivity
	// activityPublicationGuards serialize validation and event delivery by
	// session across turnActivity record generations. Entries are reference
	// counted and reclaimed when the last publisher/retirer releases them.
	activityPublicationGuardsMu sync.Mutex
	activityPublicationGuards   map[string]*activityPublicationGuard

	// taskRuntimeStateMu serializes task-state flips derived from session
	// runtime state. Without it, a completion/cancel path can check for active
	// sibling sessions just before another handler marks one RUNNING, then
	// clobber the task back to REVIEW while work is active.
	taskRuntimeStateMu   sync.Mutex
	taskSchedulingClaims map[string]*taskSchedulingClaim

	// taskSessionErrorLocks serialize session deletion with retained-error
	// selection and publication for each task. Entries are reference-counted
	// and reclaimed after the last concurrent operation releases them.
	taskSessionErrorLocksMu sync.Mutex
	taskSessionErrorLocks   map[string]*taskSessionErrorGuard

	// completedExecutions records execution IDs that have reached a terminal
	// agent lifecycle event. Buffered stream/tool events for these executions
	// must not wake their session back to RUNNING after the terminal path makes
	// it promptable again. Entries expire after a short grace window so the
	// guard does not grow without bound in long-running backend processes.
	completedExecutions sync.Map

	// readyTurnMarks records, per (session, execution, prompt generation),
	// the turn ID handleAgentReady confirmed and is about to close via
	// completeTurnForSession. handleCompleteStreamEvent reads this snapshot
	// (on both the terminal and non-terminal path) instead of trusting live
	// active-turn state or the terminal-execution marker: agent.ready is
	// published before the complete-stream frame for the same completion
	// (see markReadyTurn's doc comment for the ordering guarantee and its
	// NATS-deployment caveat), so both of those alternatives can already
	// find the turn gone or stale by the time this runs. Entries are
	// consumed on read and expire after the same grace window as
	// completedExecutions so an unread entry cannot grow the map unbounded.
	// This map is per-process — see markReadyTurn's doc comment for why a
	// horizontally-scaled NATS deployment can miss cross-instance.
	readyTurnMarks sync.Map

	// readyTurnMarksZeroGen is readyTurnMarks' sibling for promptGeneration==0
	// completions (transports with no generation tracking at all), which share
	// one key per (session, execution) with no generation to disambiguate
	// them — so entries queue FIFO here instead of occupying a single slot in
	// readyTurnMarks. Guarded by readyTurnMarksZeroGenMu since sync.Map has no
	// atomic append. See markReadyTurn's doc comment.
	readyTurnMarksZeroGenMu sync.Mutex
	readyTurnMarksZeroGen   map[string][]readyTurnMark

	// executionTeardownClaims arbitrates detached runtime teardown by
	// "<session_id>::<execution_id>". Coordinator stop requests graceful
	// teardown while terminal-event cleanup requests force teardown; the first
	// intent accepted under the session's cancelInFlight guard owns that
	// execution. Claims expire with the same bounded grace period used for
	// completed-execution stream markers.
	executionTeardownClaims sync.Map
	// cancelledResumeTeardowns fences a new startup attempt until the exact
	// cancelled startup cleanup that claimed its execution has returned.
	cancelledResumeTeardowns sync.Map
	// parkedProfileSwitchStops remembers exact executions whose deliberate
	// parked-switch lifecycle event was already consumed. It is a short-lived
	// duplicate-delivery optimization; the durable consumed tombstone lives in
	// session metadata.
	parkedProfileSwitchStops sync.Map
	// transientLaunchRetries records the timestamp of the last automatic retry
	// per session. Entries live for transientLaunchRetryTTL, so a retried
	// launch is never retried twice, and expired entries are swept, so the map
	// neither grows without bound nor blocks self-healing forever.
	transientLaunchRetries sync.Map
	// launchRetryMu guards the automatic retry workers' lifecycle:
	// launchRetryCtx is cancelled by Stop, after which no retry is scheduled,
	// and launchRetries tracks the workers so Stop and tests can wait for
	// them. launchRetryDelay and launchRetry are test seams; production leaves
	// both zero-valued.
	startupRecoveryMu     sync.Mutex
	startupRecoveryRounds map[string]*startupRecoveryRound
	launchRetryMu         sync.Mutex
	launchRetryCtx        context.Context
	launchRetryCancel     context.CancelFunc
	launchRetryStopped    bool
	launchRetries         *sync.WaitGroup
	launchRetryDelay      time.Duration
	launchRetry           func(context.Context, string, string) error

	// initialTaskBriefDispatches tracks selected first prompts while their
	// direct dispatch owns the first-turn boundary.
	initialTaskBriefDispatches sync.Map
	// Session reset flags: sessionID -> true while resetAgentContext is restarting process.
	// Used to suppress stale ready events and avoid draining queued prompts mid-reset.
	resetInProgressSessions sync.Map
	// pendingResetReconciliations holds a provider-replaced native identity whose
	// durable rebind failed after the provider call succeeded. The next explicit
	// reset retries only that verified commit before replacing the provider
	// conversation again.
	pendingResetReconciliations sync.Map

	builtinApplicationAuthorize mcpconfig.BuiltinPolicyAuthorizer
	builtinApplicationWake      chan struct{}
	builtinApplicationWorkers   sync.WaitGroup

	// sessionLifecycleLocks serializes context resets with every path that can
	// resume a session from executors_running. The lock is intentionally shared
	// by resetAgentContext and ensureSessionRunning so a lazy resume cannot read
	// the old token while a workflow reset is clearing it.
	// Entries are not deleted: deleting a lock can let a new caller create a
	// second mutex while an existing waiter still owns the old one.
	sessionLifecycleLocks sync.Map // map[sessionID]*sync.Mutex

	// This local guard spans launch and dispatch. The generation CAS and
	// durable delivery records arbitrate ownership across processes.
	historyContinuationInFlight sync.Map
	// turnCompletionLocks serializes processOnTurnCompleteViaEngineWithCause
	// per session. Several independent event sources (normal agent turn
	// completion, agent-exit, step_complete_kandev's out-of-band signal,
	// user cancellation) can each call it for the same session; without
	// serialization, two concurrent calls can both read the same
	// pre-transition engine state and each call applyEngineTransition,
	// allocating two independent workflow_step_entries rows for what should
	// be a single logical transition and double-dispatching that entry's
	// on_enter actions (clear_decisions, queue_run_for_each_participant).
	// Entries are not deleted — see sessionLifecycleLocks above for why.
	turnCompletionLocks sync.Map // map[sessionID]*sync.Mutex
	// turnCompletionConsumedGeneration records, per session, the
	// TaskSession.UpdatedAt of the most recent session snapshot that was
	// already let past acquireTurnCompletionCriticalSection. It closes the
	// gap turnCompletionLocks' contention signal cannot: two calls whose
	// entire lifetimes are fully sequential (the second's own pre-lock
	// GetTask already reflects the first's commit, so the WorkflowStepID
	// comparison passes trivially) never contend on the mutex at all. A
	// caller's session argument only carries a newer UpdatedAt than the
	// stored generation when something legitimately touched the session
	// (a new turn starting, cancellation reconciliation, ...) after the
	// last transition was consumed; a stale or identical snapshot — the
	// hallmark of a duplicate delivery for the same physical turn — is
	// rejected instead of being re-evaluated against the step the winner
	// already moved to. See acquireTurnCompletionCriticalSection.
	// Entries are not deleted — see sessionLifecycleLocks above for why.
	turnCompletionConsumedGeneration sync.Map // map[sessionID]time.Time
	// contextWindowGuards serializes live context usage writes and gives each
	// session a generation boundary that reset_agent_context can invalidate.
	contextWindowGuards sync.Map

	// clarificationWatchdogs tracks active clarification primary-path resume watchdogs.
	// key: "<session_id>::<pending_id>", value: *clarificationWatchdogEntry
	clarificationWatchdogs sync.Map

	// clarificationWatchdogTimeout controls how long to wait for post-clarification
	// activity before triggering fallback resume.
	clarificationWatchdogTimeout time.Duration

	// cancelInFlightMu guards cancelInFlight's map structure (insert/
	// lookup/remove of *cancelInFlightGuard entries) — held only briefly
	// for that bookkeeping, never across a caller's actual per-session
	// critical section (which is guarded by the entry's own mutex, handed
	// to callers by acquireCancelInFlightGuard).
	sessionAdmissions sessionAdmissionRegistry

	cancelInFlightMu sync.Mutex
	// cancelInFlight holds one *cancelInFlightGuard per session with an
	// active reference — an in-progress or waiting claim from CancelAgent
	// (the user cancel button, with duplicate and cross-source calls joined by
	// the unified cancellation operation registry), the natural turn-completion/boot-ready drain
	// decision in handleAgentReady / handleAgentBootReady (blocking while an
	// active cancellation marker yields),
	// or QueueAndInterruptForPeerMessage (blocking Lock — must wait rather
	// than work around a busy lock with an unguarded insert; see its doc
	// comment), or an agent stream handler persisting output (blocking Lock so
	// cancellation cannot commit while a stream side effect is in flight).
	// All of these must go through the same per-session guard — a second,
	// independent lock for any of them would defeat the mutual exclusion the
	// others rely on to avoid racing each other's take-and-dispatch decision
	// for the same session.
	//
	// Entries are reference-counted (acquireCancelInFlightGuard /
	// releaseCancelInFlightGuard) and pruned once nobody holds a reference,
	// so this stays bounded by concurrently-active sessions rather than
	// growing by one permanent entry per session ever created over a
	// long-lived backend's lifetime.
	cancelInFlight map[string]*cancelInFlightGuard

	// cancellationOperations is the single per-session ownership boundary for
	// every lifecycle cancellation source: explicit user cancel, silent
	// clarification recovery, and peer-message interrupts. The owner keeps the
	// operation in this map across the lifecycle wait and source-specific
	// reconciliation so all other state claimants either join it or defer.
	cancellationOperationsMu sync.Mutex
	cancellationOperations   map[string]*cancelOperation

	// cancelOperations tracks cancellation intent separately from the shared
	// cancelInFlight mutex. Stream and lifecycle handlers use that mutex to
	// serialize their side effects, but they are not themselves cancellations;
	// treating every mutex holder as a cancellation would make agent.boot_ready
	// discard a legitimate boot signal while a stream frame is being persisted.
	// Values hold the reference count, process-local transition revision, and
	// publication queue for each session. Entries remain after the count reaches
	// zero so a later operation cannot reuse an older revision. The single mutex
	// makes each count transition and its queued publication one atomic state change; event-bus
	// sends happen after releasing it so one slow bus cannot delay other sessions.
	cancelOperationsMu sync.Mutex
	cancelOperations   map[string]*cancellationOperationState

	// observedDetachedMu / observedDetached track, per session, whether a
	// registered launch recogniser attested a Detached=true background-shell
	// launch during the turn that is currently settling (D3). Set by
	// trackBackgroundToolUpdate's terminal-detached-shell branch; cleared on
	// EventTypeTurnStarted, which agentctl emits on every session/prompt
	// dispatch (human or synthetic self-resume) — the single turn boundary
	// this feature uses for both processes. Runtime-only, never persisted.
	observedDetachedMu sync.Mutex
	observedDetached   map[string]bool

	// transientRetries tracks in-progress transient-provider-error (529
	// Overloaded) retry loops. key: sessionID, value: *transientRetryEntry.
	// A backoff timer per session re-drives the failed prompt; cancelled on
	// success, user-cancel, or service shutdown.
	transientRetries sync.Map

	// lastTurnPrompt caches the most recent outbound prompt per session so a
	// transient-failure retry can re-drive the same turn without the caller's
	// context. key: sessionID, value: capturedPrompt. Replaced every turn.
	lastTurnPrompt sync.Map

	// dynamicAttemptEvidence is keyed by logical session and stores the current
	// concrete or dynamic prompt attempt. It is replaced for every attempt, and
	// its execution ID and prompt generation fence late stream/lifecycle events
	// from a predecessor. Automatic recovery requires an explicit no-output,
	// no-effect result from this map.
	dynamicAttemptEvidence sync.Map
	// keywordFailureHistory survives prompt-evidence retirement so a routed
	// successor can use bounded failure context without reusing stale auth data.
	keywordFailureHistoryMu sync.Mutex
	keywordFailureHistory   map[string][]keywordObservation
	// pendingDynamicStreakResets coalesces ordinary output/effect observations
	// until a semantic boundary can persist the reset outside the raw stream
	// callback. Each entry retains the prompt and route identity that authorized
	// the reset across prompt-evidence replacement.
	pendingDynamicStreakResets sync.Map
	// countedEmptyTurns records, per session, the execution and prompt
	// generation whose empty end_turn was counted as an unclassified failure.
	countedEmptyTurns sync.Map

	// resumeAttempts owns process-local startup identity. It is separate from
	// dynamicAttemptEvidence because a provider execution may be reused by
	// several prompt attempts, while a cancelled startup must fence every late
	// continuation from that startup.
	resumeAttemptsMu sync.Mutex
	resumeAttempts   *resumeAttemptRegistry
	// wakeupResumeInFlight prevents a concurrent status check from clearing a
	// claim between prompt admission and persistence of its deterministic row.
	wakeupResumeInFlight sync.Map

	// Service state
	mu                      sync.RWMutex
	startupPreparationMu    sync.Mutex
	startupPrepared         bool
	running                 bool
	startedAt               time.Time
	recoveryLifecycleCtx    context.Context
	recoveryLifecycleCancel context.CancelFunc
	stopRecoveryParent      func() bool

	agentSubscriptionRetryDone    chan struct{}
	agentSubscriptionRetryClock   func() time.Time
	agentSubscriptionReleases     sync.Map
	agentSubscriptionDeliveriesMu sync.Mutex
	agentSubscriptionDeliveries   map[[2]string]*agentSubscriptionDeliveryGate

	// sendNowWorkers owns one generation of asynchronous replacement handoffs.
	// Stop cancels the generation and waits only for a bounded interval; a late
	// generation keeps its own wait group while the next Start creates another.
	sendNowMu      sync.Mutex
	sendNowCtx     context.Context
	sendNowCancel  context.CancelFunc
	sendNowStopped bool
	sendNowWorkers *sync.WaitGroup
	sendNowDrain   chan struct{}

	// workflowEarlyStopDrainWorkers owns detached lifecycle queue drains. Turn
	// completion can publish a synchronous state event while it holds the same
	// session guard these drains need, so they must run outside that call stack.
	workflowEarlyStopDrainMu      sync.Mutex
	workflowEarlyStopDrainCtx     context.Context
	workflowEarlyStopDrainCancel  context.CancelFunc
	workflowEarlyStopDrainStopped bool
	workflowEarlyStopDrainWorkers *sync.WaitGroup
	workflowEarlyStopDrainDone    chan struct{}

	// ciAutomationWorkers owns the asynchronous per-PR automation loops. The
	// service-owned context lets Stop cancel in-flight evaluations and prevents
	// workers from outliving the orchestrator across a restart.
	ciAutomationMu  sync.Mutex
	ciAutomationCtx context.Context
	// taskPRWorkflowRetryDelays overrides defaultTaskPRWorkflowRetryDelays in tests.
	taskPRWorkflowRetryDelays []time.Duration
	ciAutomationCancel        context.CancelFunc
	ciAutomationStopped       bool
	ciAutomationWorkers       sync.WaitGroup

	// dynamicSuccessorWorkers owns detached dynamic launches and failure recovery. The
	// launch has to leave the agent.failed dispatch to avoid the prompt
	// lifecycle deadlock, but a detached goroutine must still stop mutating
	// session state once Stop begins, so it runs under a service-owned context
	// instead of an unbounded context.WithoutCancel.
	dynamicSuccessorMu      sync.Mutex
	dynamicSuccessorCtx     context.Context
	dynamicSuccessorCancel  context.CancelFunc
	dynamicSuccessorStopped bool
	dynamicSuccessorWorkers sync.WaitGroup

	acceptedLaunches acceptedLaunchWorkers
}

func (s *Service) officeStallDependencies() (
	engine.ParticipantStore,
	engine.DecisionStore,
	officeRunInFlightReader,
) {
	s.officeStallDependenciesMu.RLock()
	defer s.officeStallDependenciesMu.RUnlock()
	return s.engineParticipants, s.engineDecisions, s.officeRunInFlight
}

type RouteAction string

const (
	RouteActionRetry      RouteAction = "retry"
	RouteActionTryNext    RouteAction = "try_next"
	RouteActionSkip       RouteAction = "skip"
	RouteActionCancelWait RouteAction = "cancel_wait"
	RouteActionStop       RouteAction = "stop"

	// RouteActionLaunchFailedReason marks a task-session projection whose
	// successor launch failed before durable recovery could be confirmed.
	RouteActionLaunchFailedReason = "route_action_launch_failed"
)

type RouteActionRequest struct {
	SessionID          string
	Action             RouteAction
	ExpectedGeneration int64
	// Automatic marks an unattended action the orchestrator submits itself.
	// Client requests never set it.
	Automatic bool
}

type RouteActionResult struct {
	SessionID          string     `json:"session_id"`
	LogicalProfileID   string     `json:"logical_profile_id"`
	ExecutionProfileID string     `json:"execution_profile_id,omitempty"`
	RouteGeneration    int64      `json:"route_generation"`
	ProfileVersion     int64      `json:"profile_version"`
	State              string     `json:"state"`
	Reason             string     `json:"reason,omitempty"`
	ErrorCode          string     `json:"error_code,omitempty"`
	ErrorClass         string     `json:"error_class,omitempty"`
	CatalogueVersion   string     `json:"catalogue_version,omitempty"`
	RetryOrdinal       int64      `json:"retry_ordinal,omitempty"`
	Deadline           *time.Time `json:"deadline,omitempty"`
	PendingOutcome     string     `json:"pending_outcome,omitempty"`
}

// RouteActionConflictError carries the authoritative route snapshot when a
// client submits an old generation. Callers can render the returned snapshot
// and retry with its generation without issuing a second read request.
type RouteActionConflictError struct {
	Result *RouteActionResult
	Err    error
}

func (e *RouteActionConflictError) Error() string {
	if e == nil || e.Err == nil {
		return "route action conflict"
	}
	return e.Err.Error()
}

func (e *RouteActionConflictError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func (s *Service) SetRouteActionHandler(handler func(context.Context, RouteActionRequest) (*RouteActionResult, error)) {
	s.routeActionHandler = handler
}

// SetProfileExecutionResolver wires the shared profile-kind boundary into
// task and workflow launches.
func (s *Service) SetProfileExecutionResolver(resolver *agentruntime.ProfileExecutionResolver) {
	s.profileExecutionResolver = resolver
	s.wireAdmissionGrade(resolver)
	s.candidateAgents = nil
	if resolver != nil {
		s.candidateAgents = resolver
	}
}

func (s *Service) ApplyRouteAction(ctx context.Context, request RouteActionRequest) (*RouteActionResult, error) {
	if request.SessionID == "" {
		return nil, errors.New("session_id is required")
	}
	if request.Action != RouteActionRetry && request.Action != RouteActionTryNext &&
		request.Action != RouteActionSkip && request.Action != RouteActionCancelWait &&
		request.Action != RouteActionStop {
		return nil, fmt.Errorf("unsupported route action %q", request.Action)
	}
	if request.Action == RouteActionRetry {
		if result, handled, err := s.retryFixedProfileRoute(ctx, request.SessionID); handled {
			return result, err
		}
	}
	if s.routeActionHandler == nil {
		return nil, errors.New("dynamic route actions are not configured")
	}
	if err := s.authorizeSession(ctx, request.SessionID); err != nil {
		return nil, err
	}
	releaseRouteAction := s.acquireRouteActionOperationLock(request.SessionID)
	defer releaseRouteAction()
	if err := s.rejectRouteActionDuringActiveTurn(ctx, request.SessionID); err != nil {
		return nil, err
	}
	if err := s.prepareFailedDynamicRouteRetry(ctx, request); err != nil {
		return nil, err
	}
	result, err := s.routeActionHandler(ctx, request)
	if err == nil && (request.Action == RouteActionStop || request.Action == RouteActionCancelWait) {
		s.cancelDynamicRecoveryTimer(request.SessionID, request.ExpectedGeneration)
	}
	return result, err
}

// rejectRouteActionDuringActiveTurn holds the cancel-in-flight guard only for
// the active-turn read, making it atomic against a concurrent cancel
// decision. The guard is released before ApplyRouteAction calls
// routeActionHandler: that handler can reach acquireSessionLifecycleLock
// (dynamic route launches relaunch through startCreatedSession), and holding
// the guard across it would invert the global lock order documented on
// acquireSessionLifecycleLock.
//
// route-action-vs-route-action is serialized locally by the per-session
// operation lock held by ApplyRouteAction. ResolveRouteAction's generation CAS
// remains the cross-process fence (for example, ErrStaleGeneration).
// route-action-vs-cancellation is protected for projection writes: every
// full-session-row write in dynamic_routing.go is conditioned via
// UpdateTaskSessionIfCurrentState on a state confirmed no earlier than the
// write itself, and relaunchDynamicTaskAfterFailure's CREATED reset reloads
// the session immediately before writing, refuses a reloaded terminal state,
// and CASes on that reload. Launch admission after that reset still needs the
// lifecycle cancellation fence described in the dynamic launch follow-up.
// route-action-vs-turn-admission is protected at the final RUNNING/turn claim:
// both direct and lifecycle prompt admission check the operation marker while
// holding cancelInFlight, so a new turn cannot be admitted after a route action
// claims the session. Pre-admission process resume can still race that handler
// and remains a separate lifecycle handoff concern.
func (s *Service) rejectRouteActionDuringActiveTurn(ctx context.Context, sessionID string) error {
	if s.turnService == nil {
		return nil
	}
	lock, release := s.acquireCancelInFlightGuard(sessionID)
	lock.Lock()
	defer func() {
		lock.Unlock()
		release()
	}()
	activeTurn, err := s.turnService.GetActiveTurn(ctx, sessionID)
	if err != nil && !isNoActiveTurnError(err) {
		return fmt.Errorf("check active turn for route action: %w", err)
	}
	if activeTurn != nil {
		return ErrRouteActionActiveTurn
	}
	return nil
}

// Status contains orchestrator status information
type Status struct {
	Running        bool      `json:"running"`
	ActiveAgents   int       `json:"active_agents"`
	QueuedTasks    int       `json:"queued_tasks"`
	TotalProcessed int64     `json:"total_processed"`
	TotalFailed    int64     `json:"total_failed"`
	UptimeSeconds  int64     `json:"uptime_seconds"`
	LastHeartbeat  time.Time `json:"last_heartbeat"`
}

// NewService creates a new orchestrator service. msgQueue is the persistent
// message queue service (constructed externally so cmd/kandev can wire it to
// the shared SQLite pool); pass nil to default to an in-memory queue, which
// suits tests but loses entries on restart.
func NewService(
	cfg ServiceConfig,
	eventBus bus.EventBus,
	agentManager executor.AgentManagerClient,
	taskRepo scheduler.TaskRepository,
	repo repoStore,
	shellPrefs executor.ShellPreferenceProvider,
	secretStore secrets.SecretStore,
	msgQueue *messagequeue.Service,
	log *logger.Logger,
) *Service {
	svcLogger := log.WithFields(zap.String("component", "orchestrator"))

	// Create the task queue with configured size
	taskQueue := queue.NewTaskQueue(cfg.QueueSize)

	// Create the executor with the agent manager client and repository for persistent sessions
	execCfg := executor.ExecutorConfig{
		ShellPrefs:  shellPrefs,
		SecretStore: secretStore,
	}
	exec := executor.NewExecutor(agentManager, repo, log, execCfg)

	// Create the scheduler with queue, executor, and task repository
	sched := scheduler.NewScheduler(taskQueue, exec, taskRepo, log, cfg.Scheduler)

	usesDefaultEphemeralQueue := msgQueue == nil
	if usesDefaultEphemeralQueue {
		msgQueue = messagequeue.NewServiceMemory(log)
	}
	// Task-repository mutations purge the shared SQLite lifecycle queue in the
	// same transaction. Only the fallback in-memory queue needs the post-commit
	// callback; registering a supplied production queue here would purge the
	// next generation accepted after an archive/unarchive race.
	if usesDefaultEphemeralQueue {
		registrar, ok := repo.(interface {
			SetTaskQueuePurger(func(context.Context, string))
		})
		if ok {
			registrar.SetTaskQueuePurger(func(ctx context.Context, taskID string) {
				if _, err := msgQueue.PurgeTask(ctx, taskID); err != nil {
					svcLogger.Warn("failed to purge ephemeral task queue after task lifecycle mutation",
						zap.String("task_id", taskID), zap.Error(err))
				}
			})
		}
	}
	var taskLaunchRecoveryRepo taskLaunchRecoveryRepository
	if recoveryRepo, ok := repo.(taskLaunchRecoveryRepository); ok {
		taskLaunchRecoveryRepo = recoveryRepo
	}

	// Create the service (watcher will be created after we have handlers)
	sendNowCtx, sendNowCancel := context.WithCancel(context.Background())
	ciAutomationCtx, ciAutomationCancel := context.WithCancel(context.Background())
	dynamicSuccessorCtx, dynamicSuccessorCancel := context.WithCancel(context.Background())
	parkedLoopCtx, parkedLoopCancel := context.WithCancel(context.Background())
	backgroundWorkSettleCtx, backgroundWorkSettleCancel := context.WithCancel(context.Background())
	s := &Service{
		config:                       cfg,
		logger:                       svcLogger,
		eventBus:                     eventBus,
		taskRepo:                     taskRepo,
		repo:                         repo,
		promptTargets:                repo,
		agentManager:                 agentManager,
		queue:                        taskQueue,
		executor:                     exec,
		scheduler:                    sched,
		messageQueue:                 msgQueue,
		autoStartOnCreateInFlight:    make(map[string]struct{}),
		taskLaunchRecoveryRepo:       taskLaunchRecoveryRepo,
		clarificationWatchdogTimeout: 15 * time.Second,
		gitSnapshotCache:             newGitSnapshotCache(),
		dynamicRecoveryTimers:        make(map[string]*dynamicRecoveryTimer),
		reservedPromptCallbacks:      newReservedPromptCallbackOwner(),
		sendNowCtx:                   sendNowCtx,
		sendNowCancel:                sendNowCancel,
		sendNowWorkers:               &sync.WaitGroup{},
		ciAutomationCtx:              ciAutomationCtx,
		ciAutomationCancel:           ciAutomationCancel,
		dynamicSuccessorCtx:          dynamicSuccessorCtx,
		dynamicSuccessorCancel:       dynamicSuccessorCancel,
		idleReaper:                   newIdleSessionReaper(),
		ceilingSweeper:               newCeilingSweeper(),
		dependencyLaunchSweeper:      newDependencyLaunchSweeper(),
		sessionCeiling:               newSessionCeilingForRepo(repo, cfg.SessionCapacity, svcLogger.Zap()),
		messageCapacityWaits:         newMessageCapacityWaitRegistry(),
		backgroundProbeConfig:        LoadBackgroundProbeConfig(svcLogger),
		parkedStates:                 make(map[string]*parkedSessionState),
		taskParkedStates:             make(map[string]*taskParkedState),
		parkedEpoch:                  uint64(time.Now().UnixNano()),
		parkedLoopCtx:                parkedLoopCtx,
		parkedLoopCancel:             parkedLoopCancel,
		backgroundWorkSettleCtx:      backgroundWorkSettleCtx,
		backgroundWorkSettleCancel:   backgroundWorkSettleCancel,
		backgroundWorkSettleWorkers:  &sync.WaitGroup{},
	}
	if registrar, ok := repo.(interface {
		SetTaskQueuePurgePreparer(func(context.Context, string))
	}); ok {
		registrar.SetTaskQueuePurgePreparer(func(_ context.Context, taskID string) {
			s.cancelPassthroughDispatches(taskID)
		})
	}
	// Always publish queue-status after a task-scoped queue purge so the
	// status-summary projector zeros queued_prompt_count. Unlike the
	// ephemeral purger above, this must never call PurgeTask on the SQLite
	// queue — the rows are already gone in-transaction.
	if registrar, ok := repo.(interface {
		SetTaskQueuePurgeNotifier(func(context.Context, string))
	}); ok {
		registrar.SetTaskQueuePurgeNotifier(func(ctx context.Context, taskID string) {
			// SQLite task lifecycle purges the durable queue in its own
			// transaction, so invalidate only the process-local edit leases
			// here. Calling PurgeTask would race with the next queue generation.
			msgQueue.InvalidateEditLeasesForTask(taskID)
			s.publishTaskQueueStatusEvent(ctx, taskID, "")
		})
	}
	if registrar, ok := repo.(interface {
		SetTaskSessionQueuePurgeNotifier(func(context.Context, string, string))
	}); ok {
		s.sessionQueuePurgeNotifierRegistered = true
		registrar.SetTaskSessionQueuePurgeNotifier(func(ctx context.Context, taskID, sessionID string) {
			s.purgeDeletedSessionQueue(ctx, taskID, sessionID)
		})
	}
	s.backgroundProbe = serviceBackgroundProbeAdapter{s: s}
	exec.SetOnContextWindowReset(s.clearContextWindowForReset)

	// Wire executor state changes through the orchestrator so events are published
	// (e.g. WebSocket notifications to the frontend). Must be set after service
	// construction so the session callback can reference s.updateTaskSessionState.
	// UpdateTaskStateIfNotArchived (not the unconditional UpdateTaskState) so
	// every runtime-driven task-state write the executor makes through this
	// single callback — IN_PROGRESS on agent start/resume, FAILED on launch
	// error — is atomic against archived_at. Each caller's own archived
	// guard (e.g. writeTaskInProgressForRuntime) reads the task before this
	// fires; ArchiveTask can commit in that window without an intervening
	// state write to invalidate the guard, so only this conditional write
	// closes the race (PR #1706 review).
	exec.SetOnTaskStateChange(func(ctx context.Context, taskID string, state v1.TaskState) error {
		updated, err := taskRepo.UpdateTaskStateIfNotArchived(ctx, taskID, state)
		if err != nil {
			return err
		}
		if !updated {
			s.logger.Debug("skipping runtime task state write for archived task",
				zap.String("task_id", taskID),
				zap.String("state", string(state)))
			return nil
		}
		s.processParentChildrenCompletedForTaskState(ctx, taskID, state)
		return nil
	})
	exec.SetOnTaskRuntimeStateReconcile(s.reconcileTaskStateForRuntime)
	exec.SetOnEarlyLaunchTaskStateReconcile(s.reconcileTaskStateForEarlyLaunchFailure)
	exec.SetOnSessionStateChange(func(ctx context.Context, taskID, sessionID string, state models.TaskSessionState, errorMessage string) error {
		s.updateTaskSessionState(ctx, taskID, sessionID, state, errorMessage, true)
		return nil
	})
	exec.SetOnSessionStateTransition(s.transitionTaskSessionState)
	exec.SetOnResumeFailureRollback(s.rollbackResumeFailureIfCurrentAttempt)
	exec.SetOnBootstrapFailureTransition(s.transitionBootstrapFailure)
	exec.SetOnBootstrapFailureMessageRepair(s.persistBootstrapFailureMessage)
	exec.SetOnSessionStarting(func(
		ctx context.Context,
		taskID string,
		session *models.TaskSession,
		expectedState models.TaskSessionState,
		promoteTask bool,
	) error {
		return s.setSessionStarting(ctx, taskID, session, expectedState, promoteTask)
	})
	exec.SetOnSessionStartingWithOptions(func(
		ctx context.Context,
		taskID string,
		session *models.TaskSession,
		expectedState models.TaskSessionState,
		promoteTask bool,
		allowCompletedResume bool,
	) error {
		return s.setSessionStartingWithOptions(
			ctx, taskID, session, expectedState, promoteTask, allowCompletedResume,
		)
	})
	exec.SetOnLaunchFailed(s.handleLaunchFailed)
	exec.SetOnLaunchFailureRecorded(s.handleRecordedLaunchFailure)
	exec.SetOnExecutionCleanupClaim(s.claimForcedExecutionCleanup)
	exec.SetOnStaleExecutionCleanup(func(ctx context.Context, sessionID string) {
		s.settleBackgroundWorkLocked(ctx, sessionID, "")
	})
	exec.SetOnCancelledResumeExecutionCleanup(s.cleanupCancelledResumeExecution)
	exec.SetOnExecutionStopOwnerRegistration(s.registerExecutionStopOwnerWithRollback)
	exec.SetOnExecutionReplacementStopOwnerRegistration(s.RegisterExecutionReplacementStopOwner)
	exec.SetOnTaskReviewStateReconcile(func(ctx context.Context, taskID, completedSessionID string) {
		s.writeTaskReviewState(ctx, taskID, completedSessionID)
	})
	exec.SetLaunchFailureReviewEligibility(s.resolveLaunchFailureReviewEligibility)
	exec.SetOnAgentStartFailed(s.handleAgentStartFailed)
	exec.SetOnAgentProcessStarted(s.handleAgentProcessStarted)
	exec.SetOnAgentProcessStartFailed(s.handleAgentProcessStartFailed)
	exec.SetOnCeilingReservationRelease(s.releaseCeilingReservation)
	exec.SetCeilingBackingChecker(s)
	if caps, ok := agentManager.(executor.ExecutorTypeCapabilities); ok {
		exec.SetCapabilities(caps)
	}

	// Create the watcher with event handlers that wire everything together
	handlers := watcher.EventHandlers{
		OnTaskDeleted:      s.handleTaskDeleted,
		OnTaskStateChanged: s.handleTaskStateChanged,
		OnAgentRunning:     s.handleAgentRunning,
		OnAgentBootReady:   s.handleAgentBootReady,
		OnAgentReady:       s.handleAgentReady,
		OnAgentCompleted:   s.handleAgentCompleted,
		OnAgentFailed: func(ctx context.Context, data watcher.AgentEventData) {
			s.handleAgentFailed(ctx, data)
		},
		OnAgentTurnFailed:      s.handleAgentTurnFailed,
		OnAgentStalled:         s.handleAgentStalled,
		OnAgentStopped:         s.handleAgentStopped,
		OnAgentctlError:        s.handleAgentctlDeliveryRecovery,
		OnAgentStreamEvent:     s.handleAgentStreamEvent,
		OnACPSessionCreated:    s.handleACPSessionCreated,
		OnPermissionRequest:    s.handlePermissionRequest,
		OnGitEvent:             s.handleGitEvent,
		OnContextWindowUpdated: s.handleContextWindowUpdated,
		OnTaskMoved:            s.handleTaskMoved,
		OnTaskQueuePromoted:    s.handleTaskQueuePromoted,
		OnTaskCreated:          s.handleTaskCreated,
	}
	s.watcher = watcher.NewWatcher(eventBus, handlers, cfg.QueueGroup, log)
	s.installWorkflowWaitInputObserver(msgQueue)

	return s
}

func (s *Service) beginPassthroughDispatch(
	parent context.Context,
	taskID string,
) (context.Context, func()) {
	dispatchCtx, cancel := context.WithCancel(parent)
	token := &passthroughDispatchToken{cancel: cancel}
	s.passthroughDispatchMu.Lock()
	if s.passthroughDispatches == nil {
		s.passthroughDispatches = make(map[string]map[*passthroughDispatchToken]struct{})
	}
	tokens := s.passthroughDispatches[taskID]
	if tokens == nil {
		tokens = make(map[*passthroughDispatchToken]struct{})
		s.passthroughDispatches[taskID] = tokens
	}
	tokens[token] = struct{}{}
	s.passthroughDispatchMu.Unlock()
	return dispatchCtx, func() {
		s.passthroughDispatchMu.Lock()
		if tokens := s.passthroughDispatches[taskID]; tokens != nil {
			delete(tokens, token)
			if len(tokens) == 0 {
				delete(s.passthroughDispatches, taskID)
			}
		}
		s.passthroughDispatchMu.Unlock()
		cancel()
	}
}

func (s *Service) cancelPassthroughDispatches(taskID string) {
	s.passthroughDispatchMu.Lock()
	tokens := s.passthroughDispatches[taskID]
	delete(s.passthroughDispatches, taskID)
	s.passthroughDispatchMu.Unlock()
	for token := range tokens {
		token.cancel()
	}
}

// SetMessageCreator sets the message creator for saving agent responses to the database.
//
// This must be called before starting the orchestrator if you want agent messages, tool calls,
// and streaming content to be persisted to the database. The MessageCreator interface provides
// methods for creating and updating messages associated with task sessions.
//
// The MessageCreator is typically the task service, which owns the message persistence logic.
// Event handlers in the orchestrator call these methods when agent events occur:
//   - AgentStreamEvent → CreateAgentMessage, AppendAgentMessage
//   - Tool calls → CreateToolCallMessage, UpdateToolCallMessage
//   - Permission requests → CreatePermissionRequestMessage
//
// When to call: During orchestrator initialization, after creating the task service.
//
// If not set: Agent messages won't be saved to the database (events will still be published).
func (s *Service) SetMessageCreator(mc MessageCreator) {
	s.messageCreator = mc
}

// SetTaskTurnErrorRecorder wires the task-owned failed-turn attention store.
func (s *Service) SetTaskTurnErrorRecorder(recorder TaskTurnErrorRecorder) {
	s.turnErrorRecorder = recorder
}

// SetWorkflowCompletionVerifier wires the fresh provider reader used by
// automatic exits whose source step has completion conditions.
func (s *Service) SetWorkflowCompletionVerifier(verifier WorkflowCompletionVerifier) {
	s.workflowCompletionVerifier = verifier
}

// SetWorkflowCompletionStateStore wires durable task-owned completion status.
func (s *Service) SetWorkflowCompletionStateStore(store WorkflowCompletionStateStore) {
	s.workflowCompletionStateStore = store
}

// SetTransientRetryMessageService wires the task service used to write and
// retire persisted transient-retry status messages.
func (s *Service) SetTransientRetryMessageService(service TransientRetryMessageService) {
	s.transientRetryMessages = service
}

// SetStreamingMessageRetractionService wires durable cleanup for provider
// response attempts that were abandoned before the prompt completed.
func (s *Service) SetStreamingMessageRetractionService(service StreamingMessageRetractionService) {
	s.streamingRetractions = service
}

// SetSubagentContextRecorder wires the optional subagent-context writer.
// If not set, subagent tool-call frames are recognized and rendered exactly
// as before; only the durable relational record is skipped.
func (s *Service) SetSubagentContextRecorder(r SubagentContextRecorder) {
	s.subagentContexts = r
}

// SetAttachmentReader wires the backend attachment store into passthrough
// prompt delivery so claimed descriptors can be streamed into the workspace.
func (s *Service) SetAttachmentReader(reader AttachmentReader) {
	s.attachmentReader = reader
	s.executor.SetAttachmentReader(reader)
}

// SetPluginAuthoring wires the plugin draft tool admission check.
func (s *Service) SetPluginAuthoring(allowed func(ctx context.Context, taskID, sessionID string) bool) {
	if s.executor != nil {
		s.executor.SetPluginAuthoring(allowed)
	}
}

// SetCanvasesEnabled applies the release gate to task MCP profiles before
// agentctl receives them. Disabled profiles do not register canvas tools.
func (s *Service) SetCanvasesEnabled(enabled bool) {
	if s.executor != nil {
		s.executor.SetCanvasesEnabled(enabled)
	}
}

// SetManagedRuntimeSingleUserOwner wires the live single-user repair-owner
// fallback. The callback must report allowed only for disabled authentication.
func (s *Service) SetManagedRuntimeSingleUserOwner(owner func() (string, bool)) {
	if s.executor != nil {
		s.executor.SetManagedRuntimeSingleUserOwner(owner)
	}
}

// SetWorkspaceCollaborationEnabled applies the collaboration release gate to
// task MCP profiles before agentctl receives them.
func (s *Service) SetWorkspaceCollaborationEnabled(enabled bool) {
	if s.executor != nil {
		s.executor.SetWorkspaceCollaborationEnabled(enabled)
	}
}

// SetCoordinatorLookup forwards the coordinator lookup to the executor's
// fail-closed coordinator-session-start check. Guarded by the caller on the
// coordinator feature flag (docs/specs/coordinator/system-design/copilot.md#fail-closed).
func (s *Service) SetCoordinatorLookup(lookup executor.CoordinatorLookup) {
	if s.executor != nil {
		s.executor.SetCoordinatorLookup(lookup)
	}
}

// SetAgentProjectsEnabled gates every task launch carrying project identity.
func (s *Service) SetAgentProjectsEnabled(enabled bool) {
	s.agentProjectsEnabled = enabled
}

// SetAgentProjectLaunchResolver supplies the stored project profile and
// executor after validating the task's project membership and caller choices.
// existingSession is non-nil only when admission loaded a persisted session.
func (s *Service) SetAgentProjectLaunchResolver(resolver func(context.Context, *models.Task, *models.TaskSession, string, string, string) (string, string, string, error)) {
	s.agentProjectLaunchResolver = resolver
}

func (s *Service) SetAgentProjectContextPathResolver(resolver executor.AgentProjectContextPathResolver) {
	if s.executor != nil {
		s.executor.SetAgentProjectContextPathResolver(resolver)
	}
}

// SetAgentProjectDelegationPolicyResolver supplies the enforced delegation
// policy check for project coordinator launches and resumes.
func (s *Service) SetAgentProjectDelegationPolicyResolver(resolver executor.AgentProjectDelegationPolicyResolver) {
	if s.executor != nil {
		s.executor.SetAgentProjectDelegationPolicyResolver(resolver)
	}
}

// TaskSessionCanvasGuidanceEnabled reports whether the resolved MCP profile for
// a session includes canvas authoring. It is the narrow read-only seam used by
// message handlers before they persist the first prompt.
func (s *Service) TaskSessionCanvasGuidanceEnabled(ctx context.Context, taskID, sessionID string) (bool, error) {
	if err := s.authorizeTaskSessionPair(ctx, taskID, sessionID); err != nil {
		return false, err
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return false, err
	}
	return s.taskSessionCanvasGuidanceEnabled(ctx, taskID, session, true)
}

// ErrTaskSessionPairMismatch reports that a task/session API request named
// two rows that do not belong together.
var ErrTaskSessionPairMismatch = errors.New("task session pair mismatch")

// TaskSessionHomeCardGuidanceEnabled reports whether the resolved MCP profile
// for a session offers the Home card tools. It mirrors the canvas authoring
// read-only seam so message handlers include card guidance only when the
// runtime registers those tools.
func (s *Service) TaskSessionHomeCardGuidanceEnabled(ctx context.Context, taskID, sessionID string) (bool, error) {
	if s.executor == nil || !s.executor.HasPluginAuthoring() {
		return false, nil
	}
	if err := s.authorizeTaskSessionPair(ctx, taskID, sessionID); err != nil {
		return false, err
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return false, err
	}
	return s.taskSessionHomeCardGuidanceEnabled(ctx, taskID, session, true)
}

// TaskSessionPromptGuidanceEnabled resolves both Canvas and Home card guidance
// capabilities with a single task/session authorization check, session read,
// and MCP profile resolution.
func (s *Service) TaskSessionPromptGuidanceEnabled(ctx context.Context, taskID, sessionID string) (bool, bool, error) {
	if err := s.authorizeTaskSessionPair(ctx, taskID, sessionID); err != nil {
		return false, false, err
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return false, false, err
	}
	return s.taskSessionPromptGuidance(ctx, taskID, session, true)
}

func (s *Service) taskSessionPromptGuidance(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	allowTitleTool bool,
) (bool, bool, error) {
	if s.executor == nil || session == nil {
		return false, false, nil
	}
	profile, err := s.executor.ResolveTaskSessionMCPProfile(ctx, taskID, session, allowTitleTool)
	if err != nil {
		return false, false, err
	}
	return profile.HasCapability(mcpprofile.CapabilityCanvas),
		profile.HasCapability(mcpprofile.CapabilityPluginAuthoring),
		nil
}

func (s *Service) taskSessionCanvasGuidanceEnabled(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	allowTitleTool bool,
) (bool, error) {
	return s.taskSessionCapabilityEnabled(ctx, taskID, session, allowTitleTool, mcpprofile.CapabilityCanvas)
}

func (s *Service) taskSessionHomeCardGuidanceEnabled(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	allowTitleTool bool,
) (bool, error) {
	if s.executor == nil || !s.executor.HasPluginAuthoring() || session == nil {
		return false, nil
	}
	return s.taskSessionCapabilityEnabled(ctx, taskID, session, allowTitleTool, mcpprofile.CapabilityPluginAuthoring)
}

func (s *Service) taskSessionCapabilityEnabled(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	allowTitleTool bool,
	capability mcpprofile.Capability,
) (bool, error) {
	if s.executor == nil || session == nil {
		return false, nil
	}
	profile, err := s.executor.ResolveTaskSessionMCPProfile(ctx, taskID, session, allowTitleTool)
	if err != nil {
		return false, err
	}
	return profile.HasCapability(capability), nil
}

// SetLaunchAttachmentClaimer wires staged-descriptor admission into the
// unified session launch boundary.
func (s *Service) SetLaunchAttachmentClaimer(claimer LaunchAttachmentClaimer) {
	s.launchAttachmentClaimer = claimer
}

// SetSessionAttachmentCleaner wires post-delete cleanup for claimed prompt
// attachments belonging to a task session.
func (s *Service) SetSessionAttachmentCleaner(cleaner SessionAttachmentCleaner) {
	s.sessionAttachmentCleaner = cleaner
}

// SetSessionAttachmentTransferer wires the attachment registry update required
// when queued work moves between task sessions.
func (s *Service) SetSessionAttachmentTransferer(transfer SessionAttachmentTransferer) {
	s.sessionAttachmentTransferer = transfer
}

// SetOnPrimarySessionSet sets a callback on the executor for when the first session
// of a task is marked primary. Used to publish a task.updated event so the frontend
// receives the primary_session_id.
func (s *Service) SetOnPrimarySessionSet(fn executor.PrimarySessionSetFunc) {
	s.executor.SetOnPrimarySessionSet(fn)
}

// SetRepoCloner sets the repository cloner and updater on the executor, enabling automatic
// cloning of provider-backed repositories (e.g. from a GitHub URL) when they are launched
// for local/worktree execution and have no local path yet.
func (s *Service) SetRepoCloner(cloner executor.RepoCloner, updater executor.RepoUpdater) {
	s.executor.SetRepoCloner(cloner, updater)
}

// SetTaskRepositoryBaseBranchUpdater wires exact task-repository fallback
// self-healing into the executor.
func (s *Service) SetTaskRepositoryBaseBranchUpdater(updater executor.TaskRepositoryBaseBranchUpdater) {
	s.executor.SetTaskRepositoryBaseBranchUpdater(updater)
}

// SetPRBaseResolver wires best-effort pull-request base resolution at launch.
func (s *Service) SetPRBaseResolver(resolver executor.PRBaseResolver) {
	s.executor.SetPRBaseResolver(resolver)
}

// RepositoryHostCloner is the narrow host-materialization contract. It returns
// only the persisted local path; clone credentials remain private to the
// orchestrator executor pipeline.
type RepositoryHostCloner interface {
	EnsureRepositoryClonedForSession(
		context.Context, string, string, *models.Repository,
	) (string, error)
}

// EnsureRepositoryCloned delegates host cloning through the executor's
// authenticated clone pipeline.
func (s *Service) EnsureRepositoryCloned(ctx context.Context, repository *models.Repository) (string, error) {
	return s.executor.EnsureRepositoryCloned(ctx, repository)
}

// EnsureRepositoryClonedForSession delegates host cloning with exact task and
// session scope for plugin repository credentials.
func (s *Service) EnsureRepositoryClonedForSession(
	ctx context.Context, taskID, sessionID string, repository *models.Repository,
) (string, error) {
	return s.executor.EnsureRepositoryClonedForSession(ctx, taskID, sessionID, repository)
}

// SetGitHubCredentialBroker configures renewable workspace GitHub credentials
// for executor git and gh operations.
func (s *Service) SetGitHubCredentialBroker(issuer executor.GitHubCredentialLeaseIssuer, endpoint string) {
	s.executor.SetGitHubCredentialBroker(issuer, endpoint)
}

// SetAgentctlBinaryPath configures the host agentctl executable used by
// managed Git during Local and Worktree preparation.
func (s *Service) SetAgentctlBinaryPath(path string) {
	s.executor.SetAgentctlBinaryPath(path)
}

// SetTaskGitCredentialPolicyResolver configures non-secret workspace policy lookup.
func (s *Service) SetTaskGitCredentialPolicyResolver(resolver executor.TaskGitCredentialPolicyResolver) {
	s.executor.SetTaskGitCredentialPolicyResolver(resolver)
}

// SetPluginInsecureHTTPPolicy forwards the live plugin transport policy to the
// executor so helper injection and identity resolution observe one authority.
func (s *Service) SetPluginInsecureHTTPPolicy(policy func(string) bool) {
	s.executor.SetPluginInsecureHTTPPolicy(policy)
}

// SetTurnService sets the turn service for tracking conversation turns.
//
// A "turn" represents a single conversation round-trip: user prompt → agent response.
// The TurnService tracks turn timing and duration for analytics and UI display (e.g., showing
// how long each agent response took).
//
// The TurnService is typically the task service, which owns turn persistence logic.
// The orchestrator calls these methods:
//   - StartTurn: When agent begins processing a prompt
//   - CompleteTurn: When agent finishes and returns to ready state
//   - GetActiveTurn: To associate messages with current turn
//
// When to call: During orchestrator initialization, after creating the task service.
//
// This dependency must be set before Start. Startup reconciliation fails closed
// without durable turn access because it cannot safely classify unpublished
// prompt reservations.
func (s *Service) SetTurnService(turnService TurnService) {
	s.turnService = turnService
}

// SetManagedInputStorage wires the durable receipt store that shares the
// message queue's FIFO repository.
func (s *Service) SetManagedInputStorage(storage messagequeue.ManagedInputStorage) {
	s.managedInputStorage = storage
}

// SetTaskEventPublisher wires the publisher used for task.updated events.
//
// The task service is the canonical publisher: it loads session counts,
// primary session info, repositories, metadata, and parent_id, and emits a
// single rich payload. Orchestrator code paths that mutate a task (workflow
// transitions, primary session assignment, workflow-step moves) delegate to
// this publisher instead of constructing their own partial payloads.
//
// If not set: orchestrator task.updated publishers no-op (nothing is emitted
// on those paths). Task service's own publishTaskEvent calls are unaffected.
func (s *Service) SetTaskEventPublisher(publisher TaskEventPublisher) {
	s.taskEvents = publisher
}

// SetFeederPullReconciler wires the task-service reconciliation callback used
// after an admitted manual move lifecycle has completed.
func (s *Service) SetFeederPullReconciler(reconciler FeederPullReconciler) {
	s.feederPulls = reconciler
}

// SetBackgroundWorkObserver wires the task-service observer used to record
// background workload and stream output observations.
func (s *Service) SetBackgroundWorkObserver(observer BackgroundWorkObserver) {
	s.backgroundWorkObserver = observer
}

// SetSessionAccessChecker installs the per-user workspace scoping check used by
// the session-keyed WS actions (task session status, session PR check). Those
// resolve sessions through the orchestrator's own repo handle rather than the
// task service, so they do not inherit its authorize* checks and must ask here.
//
// The checker must return nil for contexts without a request identity, so
// internal callers (event bus, schedulers) stay unscoped. Nil leaves every
// session-keyed action unscoped, which is the pre-auth behavior.
func (s *Service) SetSessionAccessChecker(check func(ctx context.Context, sessionID string) error) {
	s.sessionAccessCheck = check
}

// SetTaskAccessChecker installs the task-keyed sibling of
// SetSessionAccessChecker, used by the entry points that name a task rather
// than a session. Same contract: nil for identity-less internal callers.
func (s *Service) SetTaskAccessChecker(check func(ctx context.Context, taskID string) error) {
	s.taskAccessCheck = check
}

// SetTaskLifecycleDeleter wires durable task cleanup for automation rollback.
// SetEnvironmentSetupReader wires remote environment setup resolution into
// the executor and MCP capability projection.
func (s *Service) SetEnvironmentSetupReader(reader executor.EnvironmentSetupReader) {
	if s == nil || s.executor == nil {
		return
	}
	s.executor.SetEnvironmentSetupReader(reader)
}

func (s *Service) SetTaskLifecycleDeleter(deleter taskLifecycleDeleter) {
	s.taskLifecycleDeleter = deleter
}

// SetRetrackedSessionChecker installs the lifecycle manager's query for
// whether a session was successfully re-tracked. Remote retry attempts may
// complete after lifecycle Start returns, so this status is read separately
// from the exact pending-owner query.
func (s *Service) SetRetrackedSessionChecker(check func(sessionID string) bool) {
	s.retrackedSessionCheck = check
}

// SetPendingRemoteRecoveryChecker installs the lifecycle manager's exact
// session/execution query for a remote owner whose retryable recovery is still
// pending. It is intentionally separate from SetRetrackedSessionChecker:
// unknown ownership must be preserved without claiming successful adoption.
func (s *Service) SetPendingRemoteRecoveryChecker(check func(sessionID, executionID string) bool) {
	s.pendingRemoteRecoveryCheck = check
}

// SetStartupRecoveryOwnerContextResolver binds startup restore work to the
// workspace's current persisted owner. Authentication-disabled deployments
// may return the supplied context unchanged.
func (s *Service) SetStartupRecoveryOwnerContextResolver(
	resolver func(context.Context, string, string) (context.Context, error),
) {
	s.silentRestoreOwnerContext = resolver
}

// wasSessionRetracked applies the configured successful-adoption query. A
// false result is not a liveness conclusion; callers that reconcile startup
// state must check for the exact guarded pending remote owner first.
func (s *Service) wasSessionRetracked(sessionID string) bool {
	if s.retrackedSessionCheck == nil || sessionID == "" {
		return false
	}
	return s.retrackedSessionCheck(sessionID)
}

func (s *Service) hasPendingRemoteRecovery(sessionID, executionID string) bool {
	if s.pendingRemoteRecoveryCheck == nil || sessionID == "" || executionID == "" {
		return false
	}
	return s.pendingRemoteRecoveryCheck(sessionID, executionID)
}

// authorizeSession applies the configured per-user session check. No-op when
// unwired.
func (s *Service) authorizeSession(ctx context.Context, sessionID string) error {
	if s.sessionAccessCheck == nil || sessionID == "" {
		return nil
	}
	return s.sessionAccessCheck(ctx, sessionID)
}

// SetSessionControlChecker installs the session.control boundary.
func (s *Service) SetSessionControlChecker(check func(ctx context.Context, sessionID string) error) {
	s.sessionControlCheck = check
}

// SessionTaskID returns the task that owns a session, or "" when the session
// is unknown. Used to enrich message.queue.status_changed events with the
// task_id so task-scoped consumers (e.g. the status summary projector) can
// refresh per-task queued-prompt counts.
func (s *Service) SessionTaskID(ctx context.Context, sessionID string) (string, error) {
	if sessionID == "" || s.repo == nil {
		return "", nil
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return "", err
	}
	if session == nil {
		return "", nil
	}
	return session.TaskID, nil
}

// authorizeTask applies the configured per-user task check. No-op when unwired.
func (s *Service) authorizeTask(ctx context.Context, taskID string) error {
	if s.taskAccessCheck == nil || taskID == "" {
		return nil
	}
	return s.taskAccessCheck(ctx, taskID)
}

// authorizeTaskSessionPair guards an entry point that accepts BOTH a task and a
// session ID.
//
// Checking only the session is not enough: the caller can pass one of their own
// sessions to satisfy that check while pointing taskID at another user's task,
// which the method then uses for its task-scoped work (GetTaskPR, repository
// resolution, PR-watch creation, recoverable-failure handling). Both IDs are
// authorized, and the pair is required to be consistent so the two arguments
// cannot describe different tasks.
//
// The pair check is skipped when the session cannot be loaded: by then both IDs
// are already authorized, so a mismatch is a caller bug rather than a
// cross-user leak, and failing here would change behavior for identity-less
// internal callers.
func (s *Service) authorizeTaskSessionPair(ctx context.Context, taskID, sessionID string) error {
	if err := s.authorizeSession(ctx, sessionID); err != nil {
		return err
	}
	if err := s.authorizeTask(ctx, taskID); err != nil {
		return err
	}
	if taskID == "" || sessionID == "" || s.repo == nil {
		return nil
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return nil //nolint:nilerr // both IDs authorized; consistency is best-effort
	}
	if session.TaskID != taskID {
		return fmt.Errorf("%w: session %s does not belong to task %s", ErrTaskSessionPairMismatch, sessionID, taskID)
	}
	return nil
}

// publishTaskUpdated forwards to the configured TaskEventPublisher.
// No-op when the publisher isn't wired (tests, or before SetTaskEventPublisher
// has been called during startup). Pass the pre-move workflow ID when the
// task's workflow changed (e.g. a cross-workflow transition) so the event
// carries old_workflow_id.
func (s *Service) publishTaskUpdated(ctx context.Context, task *models.Task, oldWorkflowIDs ...string) {
	if s.taskEvents == nil || task == nil {
		return
	}
	s.taskEvents.PublishTaskUpdated(ctx, task, oldWorkflowIDs...)
}

func (s *Service) publishTaskQueuePromoted(ctx context.Context, task *models.Task) {
	if s.taskEvents == nil || task == nil {
		return
	}
	if publisher, ok := s.taskEvents.(taskQueuePromotionPublisher); ok {
		publisher.PublishTaskQueuePromoted(ctx, task)
	}
}

func (s *Service) publishTaskStateChanged(ctx context.Context, task *models.Task, oldState v1.TaskState) {
	if s.taskEvents == nil || task == nil {
		return
	}
	s.taskEvents.PublishTaskStateChanged(ctx, task, oldState)
}

// publishTaskActivityIfChanged forwards a per-session activity flip to the task
// service, which recomputes the task-level aggregate and emits task.updated only
// when the aggregated value actually changes. No-op when the publisher isn't wired.
func (s *Service) publishTaskActivityIfChanged(ctx context.Context, taskID string) {
	if s.taskEvents == nil || taskID == "" {
		return
	}
	s.taskEvents.PublishTaskActivityIfChanged(ctx, taskID)
}

func (s *Service) publishTaskMoved(ctx context.Context, task *models.Task, fromWorkflowID, fromStepID, toStepID, sessionID string) {
	if s.eventBus == nil || task == nil {
		return
	}
	queuePromotion := false
	if task.Metadata != nil {
		_, queuePromotion = task.Metadata[models.MetaKeyQueuePromotionPending]
	}
	data := map[string]interface{}{
		"task_id":                   task.ID,
		"from_workflow_id":          fromWorkflowID,
		"to_workflow_id":            task.WorkflowID,
		"from_step_id":              fromStepID,
		"to_step_id":                toStepID,
		"session_id":                sessionID,
		"workflow_id":               task.WorkflowID,
		"task_description":          task.Description,
		"parent_id":                 task.ParentID,
		"assignee_agent_profile_id": task.AssigneeAgentProfileID,
		"wip_admitted":              task.WIPAdmitted,
		"queued_for_step_id":        task.QueuedForStepID,
		"queue_promotion":           queuePromotion,
		"step_transition_id":        task.WorkflowStepTransitionID,
	}
	if task.QueuedAt != nil {
		data["queued_at"] = task.QueuedAt.Format(time.RFC3339)
	} else {
		data["queued_at"] = nil
	}
	event := bus.NewEvent(events.TaskMoved, "orchestrator", data)
	if err := s.eventBus.Publish(ctx, events.TaskMoved, event); err != nil {
		s.logger.Error("failed to publish pulled task.moved event",
			zap.String("task_id", task.ID), zap.Error(err))
	}
}

// StepRequiresCompletionSignal reports whether the workflow step bound to taskID
// has `auto_advance_requires_signal = true` (ADR 0015). Used by sysprompt
// injection sites to decide whether to expose the `step_complete_kandev` MCP
// tool to the agent. Returns false (without error) when the getter is unset,
// the task has no workflow step, or the step lookup fails — the caller treats
// "unknown" the same as "no signal required" so a flaky workflow lookup never
// silently enables the tool.
//
// Call sites that already have the task or step ID in scope should prefer
// [WorkflowStepRequiresCompletionSignal] to skip the extra GetTask round-trip.
func (s *Service) StepRequiresCompletionSignal(ctx context.Context, taskID string) bool {
	if s.workflowStepGetter == nil {
		return false
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil {
		return false
	}
	return s.WorkflowStepRequiresCompletionSignal(ctx, task.WorkflowStepID)
}

// WorkflowStepRequiresCompletionSignal reports whether the given workflow step
// has `auto_advance_requires_signal = true` (ADR 0015). Cheaper alternative to
// [StepRequiresCompletionSignal] for callers that already loaded the task and
// can pass `task.WorkflowStepID` directly — avoids a redundant GetTask round-trip
// at hot first-turn launch sites. Same "unknown ⇒ false" contract.
func (s *Service) WorkflowStepRequiresCompletionSignal(ctx context.Context, stepID string) bool {
	if s.workflowStepGetter == nil || stepID == "" {
		return false
	}
	step, err := s.workflowStepGetter.GetStep(ctx, stepID)
	if err != nil || step == nil {
		return false
	}
	if !step.AutoAdvanceRequiresSignal {
		return false
	}
	target, _, err := step.CompletionTarget(ctx, s.workflowStepGetter)
	return err == nil && target != nil
}

// SetWorkflowStepGetter sets the workflow step getter for prompt building.
//
// When workflow_step_id is provided to StartTask, the orchestrator uses this getter
// to retrieve the step's prompt_prefix, prompt_suffix, and plan_mode settings to
// build the effective prompt.
//
// If not set: workflow_step_id in StartTask is ignored and the prompt is used as-is.
func (s *Service) SetWorkflowStepGetter(getter WorkflowStepGetter) {
	s.workflowStepGetter = getter
	s.initWorkflowEngine()
}

// SetStepHistoryRecorder wires the ADR 0015 audit-trail writer for
// auto-advance step transitions (engine and legacy on_turn_complete paths)
// and the deferred move_task_kandev path (applyPendingMove). Optional.
func (s *Service) SetStepHistoryRecorder(recorder StepHistoryRecorder) {
	s.stepHistoryRecorder = recorder
	// The transition store is created when the workflow step getter is wired.
	// Rebuild it so queue-promotion paths receive the same recorder.
	s.initWorkflowEngine()
}

// SetAgentFamilyResolver sets the collaborator that maps the agent family names
// written in configure_session rules onto canonical agent IDs.
//
// If not set: a rule matches only when its agent_name is byte-identical to the
// session's stored agent family, and no rule can be reported as a typo or as
// ambiguous because nothing is knowable about an agent family without it.
func (s *Service) SetAgentFamilyResolver(resolver AgentFamilyResolver) {
	s.agentFamilyResolver = resolver
}

// SetPromptReferenceExpander sets the collaborator used to resolve "@name"
// saved-prompt references embedded in workflow-step prompts.
//
// If not set: buildWorkflowPrompt leaves any "@name" references in the
// effective prompt unexpanded.
func (s *Service) SetPromptReferenceExpander(e PromptReferenceExpander) {
	s.promptExpander = e
}

// ClarificationCanceller updates pending clarification ownership when an agent
// turn detaches or its session becomes terminal.
type ClarificationCanceller interface {
	DetachSessionAndNotify(ctx context.Context, sessionID string) (int, error)
	ExpireSessionAndNotify(ctx context.Context, sessionID string) (int, error)
}

// SetClarificationCanceller sets the canceller for turn and terminal-session cleanup.
func (s *Service) SetClarificationCanceller(c ClarificationCanceller) {
	s.clarificationCanceller = c
}

// initWorkflowEngine creates the workflow engine with store and callbacks.
// Called after the workflow step getter is set. Safe to call multiple times —
// previously-applied engine options are re-applied on reinit.
func (s *Service) initWorkflowEngine() {
	if s.workflowStepGetter == nil {
		return
	}
	store := newWorkflowStore(s.repo, s.workflowStepGetter, s.agentManager, s.publishTaskUpdated, s.logger, &s.operationLedger, s.publishTaskMoved, s.publishTaskQueuePromoted, s.publishTaskStateChanged, s.stepHistoryRecorder)
	store.setGuardedTransitionLifecycle(s.applyGuardedTransitionLifecycle)
	store.blockedPullCandidates = s.blockedPullCandidates
	callbacks := buildWorkflowCallbacks(s)
	s.workflowStore = store
	// AC-24/24a: the engine's own structured "guard did not fire" log needs
	// the service's logger. Passed here (rather than folded into
	// s.engineOptions via a Set* method) because s.logger is a stable
	// constructor-time field already in scope, unlike the optional
	// dependencies those methods wire in after Service creation.
	//
	// WithMarkerBearingStepEntryExecutor(s) is wired unconditionally for the
	// same reason: *Service satisfies the interface directly
	// (ExecuteMarkerBearingStepEntryAction in event_handlers_workflow.go),
	// so there is no separate adapter or Set* call whose absence would need
	// guarding — a kanban-only deployment simply never dispatches a
	// marker-bearing kind, so the hook never fires.
	options := append(
		[]engine.Option{engine.WithLogger(s.logger), engine.WithMarkerBearingStepEntryExecutor(s)},
		s.engineOptions...,
	)
	s.workflowEngine = engine.New(store, callbacks, options...)
	s.agentErrorDeps.Store(&agentErrorDispatchDeps{
		engine:   s.workflowEngine,
		registry: callbacks,
		store:    store,
	})
}

// SetEngineRunQueue wires the engine's RunQueueAdapter dependency. Used
// both as an engine option (so the engine can resolve queue_run targets)
// and as a callback dependency (so QueueRunCallback can enqueue runs).
func (s *Service) SetEngineRunQueue(adapter engine.RunQueueAdapter) {
	s.engineRunQueue = adapter
	s.engineOptions = append(s.engineOptions, engine.WithRunQueue(adapter))
	s.reinitWorkflowEngine()
}

// SetEngineParticipantStore wires the engine's ParticipantStore.
func (s *Service) SetEngineParticipantStore(store engine.ParticipantStore) {
	s.officeStallDependenciesMu.Lock()
	s.engineParticipants = store
	s.officeStallDependenciesMu.Unlock()
	s.engineOptions = append(s.engineOptions, engine.WithParticipantStore(store))
	s.reinitWorkflowEngine()
}

// SetEngineDecisionStore wires the engine's DecisionStore.
func (s *Service) SetEngineDecisionStore(store engine.DecisionStore) {
	s.officeStallDependenciesMu.Lock()
	s.engineDecisions = store
	s.officeStallDependenciesMu.Unlock()
	s.engineOptions = append(s.engineOptions, engine.WithDecisionStore(store))
	s.reinitWorkflowEngine()
}

// SetReviewRunner wires the native code-review runner, enabling the
// run_code_review workflow step action.
func (s *Service) SetReviewRunner(runner ReviewRunner) {
	s.reviewRunner = runner
	s.reinitWorkflowEngine()
}

// SetEngineCEOResolver wires the engine's CEOAgentResolver.
func (s *Service) SetEngineCEOResolver(resolver engine.CEOAgentResolver) {
	s.engineCEOResolver = resolver
	s.engineOptions = append(s.engineOptions, engine.WithCEOAgentResolver(resolver))
	s.reinitWorkflowEngine()
}

// SetPrimaryAgentResolver wires the engine's PrimaryAgentResolver. The
// engine has no constructor option for this — the resolver is consumed
// by QueueRunCallback at registration time, so the orchestrator
// re-runs initWorkflowEngine to pick it up.
func (s *Service) SetPrimaryAgentResolver(resolver engine.PrimaryAgentResolver) {
	s.enginePrimary = resolver
	s.reinitWorkflowEngine()
}

// SetEngineTaskCreator wires the engine's TaskCreator dependency for
// the create_child_task action. The orchestrator captures it both as an
// engine option and as a callback dependency.
func (s *Service) SetEngineTaskCreator(creator engine.TaskCreator) {
	s.engineTaskCreator = creator
	s.engineOptions = append(s.engineOptions, engine.WithTaskCreator(creator))
	s.reinitWorkflowEngine()
}

// SetEngineWorkflowSwitcher wires the engine's WorkflowSwitcher for the
// switch_workflow action.
func (s *Service) SetEngineWorkflowSwitcher(switcher engine.WorkflowSwitcher) {
	s.engineWorkflowSwitcher = switcher
	s.engineOptions = append(s.engineOptions, engine.WithWorkflowSwitcher(switcher))
	s.reinitWorkflowEngine()
}

// SetEngineParticipantSeatWriter wires the engine's ParticipantSeatWriter
// for the ensure_participant_seat action. Unlike ParticipantStore/
// DecisionStore, this is a pure callback-construction dependency — nothing
// else in the engine reads it — so it is not also appended as an
// engine.Option.
func (s *Service) SetEngineParticipantSeatWriter(writer engine.ParticipantSeatWriter) {
	s.engineParticipantSeatWriter = writer
	s.reinitWorkflowEngine()
}

// SetEngineParticipantSeatCaster wires the engine's ParticipantSeatCaster
// for the ensure_participant_seat action (REQ-002's casting resolution).
func (s *Service) SetEngineParticipantSeatCaster(caster engine.ParticipantSeatCaster) {
	s.engineParticipantSeatCaster = caster
	s.reinitWorkflowEngine()
}

// SetEngineAgentProfileResolver wires the engine's AgentProfileResolver for
// the quorum guard's REQ-OFFICE-REVIEW-SEATS-004.3 skip.
func (s *Service) SetEngineAgentProfileResolver(resolver engine.AgentProfileResolver) {
	s.engineAgentProfiles = resolver
	s.engineOptions = append(s.engineOptions, engine.WithAgentProfileResolver(resolver))
	s.reinitWorkflowEngine()
}

func (s *Service) reinitWorkflowEngine() {
	if s.workflowStepGetter != nil {
		s.initWorkflowEngine()
	}
}

// WorkflowEngine returns the workflow engine, or nil if it has not been
// initialised yet (the workflow step getter must be set first).
//
// Exposed for cross-package wiring (e.g. office service plumbing the
// engine into its dispatcher). The engine itself is safe for concurrent
// HandleTrigger calls.
func (s *Service) WorkflowEngine() *engine.Engine {
	return s.workflowEngine
}

// startTurnForSession ensures the session has an active turn and returns its ID.
//
// Idempotent: if an open turn already exists (either tracked in activeTurns or
// only present in the DB — the latter happens when service.CreateMessage lazily
// started a turn for an inbound user message before the orchestrator's prompt
// cycle began, or when the backend restarted with open turns in the DB), it is
// adopted rather than duplicated. A new turn is created only when none exists.
//
// This avoids the classic dual-creation leak: user message → service.CreateMessage
// starts turn X (DB only) → PromptTask → startTurnForSession → would create turn Y
// (DB + activeTurns), leaving X open forever because nothing tracks it.
func (s *Service) startTurnForSession(ctx context.Context, sessionID string) string {
	turnID, _ := s.startTurnForSessionWithOwnership(ctx, sessionID)
	return turnID
}

// startTurnForSessionWithOwnership returns whether this dispatch created the
// active turn. Callers that must compensate a failed dispatch may only close a
// turn they created; an adopted turn belongs to an earlier dispatch.
func (s *Service) startTurnForSessionWithOwnership(ctx context.Context, sessionID string) (string, bool) {
	turnID, created, _, err := s.startTurnForSessionWithOwnershipChecked(ctx, sessionID, false, nil)
	if err != nil {
		s.logger.Warn("failed to start turn",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return "", false
	}
	return turnID, created
}

// startTurnForSessionWithOwnershipChecked makes persistence failure part of
// prompt admission. A caller may reserve a newly created turn so turn.started
// is published only after the external dispatch is acknowledged.
func (s *Service) startTurnForSessionWithOwnershipChecked(
	ctx context.Context,
	sessionID string,
	reserve bool,
	recovery *models.PromptDispatchRecovery,
) (string, bool, *models.Turn, error) {
	if s.turnService == nil {
		return "", false, nil, nil
	}
	if reservedID := s.reservedPromptTurnID(sessionID); reservedID != "" {
		return "", false, nil, fmt.Errorf(
			"%w: session %s has unpublished reserved turn %s",
			ErrAgentPromptInProgress,
			sessionID,
			reservedID,
		)
	}

	if turnIDVal, ok := s.activeTurns.Load(sessionID); ok {
		if turnID, ok := turnIDVal.(string); ok && turnID != "" {
			s.clearInitialCreatePromptPassthroughForNewTurnInMemory(sessionID, turnID)
			s.bindAcceptedDispatchTurn(sessionID, turnID)
			return turnID, false, nil, nil
		}
	}

	turn, err := s.turnService.GetActiveTurn(ctx, sessionID)
	if err != nil {
		return "", false, nil, fmt.Errorf("look up active turn: %w", err)
	}
	if turn != nil {
		s.activeTurns.Store(sessionID, turn.ID)
		s.clearInitialCreatePromptPassthroughForNewTurnInMemory(sessionID, turn.ID)
		s.bindAcceptedDispatchTurn(sessionID, turn.ID)
		return turn.ID, false, nil, nil
	}

	if reserve {
		turn, err = s.turnService.ReserveTurn(ctx, sessionID, recovery)
	} else {
		turn, err = s.turnService.StartTurn(ctx, sessionID)
	}
	if err != nil {
		return "", false, nil, fmt.Errorf("persist turn: %w", err)
	}

	if reserve {
		s.reservedPromptTurns.Store(sessionID, newReservedPromptTurn(turn.ID))
		s.clearInitialCreatePromptPassthroughForNewTurnInMemory(sessionID, turn.ID)
		return turn.ID, true, turn, nil
	}
	s.activeTurns.Store(sessionID, turn.ID)
	s.clearInitialCreatePromptPassthroughForNewTurnInMemory(sessionID, turn.ID)
	s.bindAcceptedDispatchTurn(sessionID, turn.ID)
	return turn.ID, true, nil, nil
}

func (s *Service) reservedPromptTurnID(sessionID string) string {
	reservation := s.reservedPromptTurn(sessionID)
	if reservation == nil {
		return ""
	}
	return reservation.id
}

func (s *Service) reservedPromptTurn(sessionID string) *reservedPromptTurn {
	value, ok := s.reservedPromptTurns.Load(sessionID)
	if !ok {
		return nil
	}
	reservation, _ := value.(*reservedPromptTurn)
	return reservation
}

func (s *Service) resolveReservedPromptTurn(sessionID, turnID string, accepted bool) bool {
	reservation := s.reservedPromptTurn(sessionID)
	if reservation == nil || reservation.id != turnID {
		return false
	}
	s.reservedPromptTurns.CompareAndDelete(sessionID, reservation)
	callbacks := reservation.resolve(accepted)
	for _, callback := range callbacks {
		if callback.owner != nil {
			callback.owner.launch(callback.run)
		}
	}
	return true
}

func (s *Service) deferReservedPromptCallback(
	reservation *reservedPromptTurn,
	callback func(context.Context),
) bool {
	if reservation == nil || callback == nil {
		return false
	}
	s.reservedPromptCallbacksMu.Lock()
	owner := s.reservedPromptCallbacks
	if owner == nil {
		owner = newReservedPromptCallbackOwner()
		s.reservedPromptCallbacks = owner
	}
	s.reservedPromptCallbacksMu.Unlock()
	return reservation.deferUntilResolved(reservedPromptCallback{owner: owner, run: callback})
}

func (s *Service) resetReservedPromptCallbacks() {
	next := newReservedPromptCallbackOwner()
	s.reservedPromptCallbacksMu.Lock()
	previous := s.reservedPromptCallbacks
	s.reservedPromptCallbacks = next
	s.reservedPromptCallbacksMu.Unlock()
	previous.stop()
}

func (s *Service) stopReservedPromptCallbacks() {
	s.reservedPromptCallbacksMu.Lock()
	owner := s.reservedPromptCallbacks
	s.reservedPromptCallbacksMu.Unlock()
	owner.stop()
}

// completeTurnForSession closes any open turn for the session.
//
// The DB is the source of truth — activeTurns is just an in-memory cache that
// can drift (see startTurnForSession) or be wiped by a backend restart. We
// query the DB for any open turn and close it. Loops to mop up multiple
// zombies (e.g. left over from before this fix) with a small sanity bound.
func (s *Service) completeTurnForSession(ctx context.Context, sessionID string) {
	s.clearAcceptedQueuedDispatch(sessionID)
	s.completeTurnForTaskSession(ctx, "", sessionID)
}

func (s *Service) completeTurnForTaskSession(ctx context.Context, taskID, sessionID string) {
	s.completeTurnForTaskSessionWithSuccessorPolicy(ctx, taskID, sessionID, true)
}

// completeTurnForTaskSessionWithSuccessorPolicy reconciles active turns while
// optionally preserving an accepted replacement. Only a stream event that has
// been proven to belong to a superseded prompt may preserve that replacement;
// the current successor's own terminal event must settle it normally.
func (s *Service) completeTurnForTaskSessionWithSuccessorPolicy(
	ctx context.Context,
	taskID, sessionID string,
	preserveAcceptedSuccessor bool,
) {
	// Stream-only completion of a cancelled predecessor must not wipe a
	// Send Now / FIFO successor that has already claimed prompt ownership.
	// The ready-path wrapper (completeTurnForSession) still clears the
	// marker when the successor turn itself settles, so the next queue
	// action is not blocked forever.
	if preserveAcceptedSuccessor && s.acceptedDispatchInFlight(sessionID) {
		if successor := s.acceptedDispatchSuccessorTurn(sessionID); successor != "" {
			if err := s.completeTurnsExcept(ctx, sessionID, successor); err != nil {
				s.logger.Warn("failed to reconcile predecessor turn while successor dispatch is accepted",
					zap.String("session_id", sessionID),
					zap.String("successor_turn_id", successor),
					zap.Error(err))
			}
		}
		return
	}
	s.clearAcceptedQueuedDispatch(sessionID)
	if err := s.completeTurnForTaskSessionChecked(ctx, taskID, sessionID); err != nil {
		s.logger.Warn("failed to reconcile active turn",
			zap.String("session_id", sessionID),
			zap.Error(err))
	}
}

// completeTurnForTaskSessionChecked closes every open turn for a session and
// returns an error unless the turn service confirms that none remain. The
// regular lifecycle paths use completeTurnForTaskSession, which preserves
// their best-effort behavior; cancellation uses this checked variant because
// workflow completion must not run while the cancelled turn is still open.
func (s *Service) completeTurnForTaskSessionChecked(ctx context.Context, taskID, sessionID string) error {
	return s.completeTurnForTaskSessionCheckedOwned(ctx, taskID, sessionID, "")
}

// completeTurnForTaskSessionCheckedOwned is the cancellation-specific form of
// turn settlement. When expectedTurnID is non-empty, it closes only that turn
// and fails closed if a different turn is active. This prevents a late cancel
// response from sweeping a successor turn that started after the cancelled
// turn's terminal frames were delivered.
func (s *Service) completeTurnForTaskSessionCheckedOwned(ctx context.Context, taskID, sessionID, expectedTurnID string) error {
	if err := s.verifyExpectedTurnOwnership(ctx, sessionID, expectedTurnID); err != nil {
		return err
	}

	// Foreground ownership ends with the turn, but detached background work can
	// outlive it. Preserve those registrations for accounting; full cleanup
	// belongs to execution/session teardown paths.
	s.yieldForegroundAndPublish(ctx, taskID, sessionID, foregroundYieldTurnCompletion)

	if s.turnService == nil {
		return nil
	}

	if expectedTurnID != "" {
		return s.completeExpectedTurn(ctx, sessionID, expectedTurnID)
	}

	return s.completeAllTurns(ctx, sessionID)
}

func (s *Service) verifyExpectedTurnOwnership(ctx context.Context, sessionID, expectedTurnID string) error {
	if s.turnService == nil || expectedTurnID == "" {
		return nil
	}
	turn, err := s.turnService.GetActiveTurn(ctx, sessionID)
	if err != nil {
		if isNoActiveTurnError(err) {
			return nil
		}
		return fmt.Errorf("look up captured active turn: %w", err)
	}
	if turn != nil && turn.ID != expectedTurnID {
		return fmt.Errorf("captured cancelled turn %s was superseded by active turn %s", expectedTurnID, turn.ID)
	}
	return nil
}

func (s *Service) completeExpectedTurn(ctx context.Context, sessionID, expectedTurnID string) error {
	turn, err := s.turnService.GetActiveTurn(ctx, sessionID)
	if err != nil {
		if isNoActiveTurnError(err) {
			return nil
		}
		return fmt.Errorf("look up captured active turn: %w", err)
	}
	if turn == nil {
		return nil
	}
	if turn.ID != expectedTurnID {
		return fmt.Errorf("captured cancelled turn %s was superseded by active turn %s", expectedTurnID, turn.ID)
	}
	result := configurationCommandResultFromContext(ctx)
	disposition := replyDispositionFromContext(ctx)
	completeErr := s.completeExpectedTurnOutcome(ctx, expectedTurnID, result, disposition)
	if err := completeErr; err != nil {
		return fmt.Errorf("complete captured turn %s: %w", expectedTurnID, err)
	}
	s.activeTurns.CompareAndDelete(sessionID, expectedTurnID)
	active, err := s.turnService.GetActiveTurn(ctx, sessionID)
	if err != nil {
		if isNoActiveTurnError(err) {
			s.activeTurns.CompareAndDelete(sessionID, expectedTurnID)
			return nil
		}
		return fmt.Errorf("verify captured turn closure: %w", err)
	}
	if active == nil {
		s.activeTurns.CompareAndDelete(sessionID, expectedTurnID)
		return nil
	}
	if active.ID != expectedTurnID {
		return fmt.Errorf("captured cancelled turn %s was superseded by active turn %s", expectedTurnID, active.ID)
	}
	return fmt.Errorf("captured cancelled turn %s remains open", expectedTurnID)
}

func (s *Service) completeExpectedTurnOutcome(
	ctx context.Context,
	turnID string,
	result *streams.ConfigurationCommandResult,
	disposition streams.ReplyDisposition,
) error {
	switch {
	case disposition != "":
		if completer, ok := s.turnService.(turnOutcomeCompleter); ok {
			return completer.CompleteTurnWithOutcome(ctx, turnID, result, disposition)
		}
		if result == nil {
			return s.turnService.CompleteTurn(ctx, turnID)
		}
		completer, ok := s.turnService.(configurationCommandTurnCompleter)
		if !ok {
			return fmt.Errorf("turn service cannot publish configuration command result")
		}
		return completer.CompleteTurnWithConfigurationResult(ctx, turnID, result)
	case result != nil:
		completer, ok := s.turnService.(configurationCommandTurnCompleter)
		if !ok {
			return fmt.Errorf("turn service cannot publish configuration command result")
		}
		return completer.CompleteTurnWithConfigurationResult(ctx, turnID, result)
	default:
		return s.turnService.CompleteTurn(ctx, turnID)
	}
}

func (s *Service) completeTurnsExcept(ctx context.Context, sessionID, keepTurnID string) error {
	if s.turnService == nil || keepTurnID == "" {
		return nil
	}

	const maxIterations = 16
	closed := 0
	for closed < maxIterations {
		turn, err := s.turnService.GetActiveTurn(ctx, sessionID)
		if err != nil {
			if isNoActiveTurnError(err) {
				return nil
			}
			return fmt.Errorf("look up active turn: %w", err)
		}
		if turn == nil || turn.ID == keepTurnID {
			s.activeTurns.Store(sessionID, keepTurnID)
			return nil
		}
		if err := s.turnService.CompleteTurn(ctx, turn.ID); err != nil {
			return fmt.Errorf("complete predecessor turn %s: %w", turn.ID, err)
		}
		closed++
	}
	active, err := s.turnService.GetActiveTurn(ctx, sessionID)
	if err != nil {
		if isNoActiveTurnError(err) {
			return fmt.Errorf("closed %d predecessor turns but successor %s was not found", closed, keepTurnID)
		}
		return fmt.Errorf("verify successor turn %s after closing %d predecessors: %w", keepTurnID, closed, err)
	}
	if active == nil {
		return fmt.Errorf("closed %d predecessor turns but successor %s was not found", closed, keepTurnID)
	}
	if active.ID != keepTurnID {
		return fmt.Errorf("closed %d predecessor turns but active turn is %s, want successor %s", closed, active.ID, keepTurnID)
	}
	s.activeTurns.Store(sessionID, keepTurnID)
	return nil
}

func (s *Service) completeAllTurns(ctx context.Context, sessionID string) error {
	s.activeTurns.Delete(sessionID)

	const maxIterations = 16
	closed := 0
	for closed < maxIterations {
		turn, err := s.turnService.GetActiveTurn(ctx, sessionID)
		if err != nil {
			if isNoActiveTurnError(err) {
				return nil
			}
			return fmt.Errorf("look up active turn: %w", err)
		}
		if turn == nil {
			return nil
		}
		if err := s.turnService.CompleteTurn(ctx, turn.ID); err != nil {
			// GetActiveTurn returns the latest open turn — retrying here
			// would just hit the same row and loop. Bail; the next
			// completeTurnForSession call will pick it up.
			return fmt.Errorf("complete turn %s: %w", turn.ID, err)
		}
		closed++
	}
	// Verify after the cap. Closing exactly maxIterations turns and then
	// finding the session clean is a successful reconciliation, not a runaway.
	turn, err := s.turnService.GetActiveTurn(ctx, sessionID)
	if err != nil {
		if isNoActiveTurnError(err) {
			return nil
		}
		return fmt.Errorf("verify active turn closure: %w", err)
	}
	if turn != nil {
		return fmt.Errorf("active turn %s remains after %d closure attempts", turn.ID, maxIterations)
	}
	return nil
}

// completeTurnIfCurrent closes turnID only when it is still sessionID's active
// turn. Lifecycle delivery uses this after a visible-message persistence
// failure so it cannot complete a turn that existed before this dispatch or a
// successor created concurrently.
func (s *Service) completeTurnIfCurrent(ctx context.Context, sessionID, turnID string) {
	if s.turnService == nil || turnID == "" {
		return
	}
	turn, err := s.turnService.GetActiveTurn(ctx, sessionID)
	if err != nil {
		s.logger.Warn("failed to look up active turn after lifecycle message persistence failure",
			zap.String("session_id", sessionID), zap.Error(err))
		return
	}
	if turn == nil || turn.ID != turnID {
		return
	}
	if err := s.completeExpectedTurnOutcome(ctx, turnID, nil, streams.ReplyDispositionExcluded); err != nil {
		s.logger.Warn("failed to complete lifecycle turn after message persistence failure",
			zap.String("session_id", sessionID), zap.String("turn_id", turnID), zap.Error(err))
		return
	}
	s.activeTurns.CompareAndDelete(sessionID, turnID)
}

func (s *Service) completeFailedLaunchTurnIfCurrent(ctx context.Context, sessionID, turnID string) {
	if s.turnService == nil || turnID == "" {
		return
	}
	turn, err := s.turnService.GetActiveTurn(ctx, sessionID)
	if err != nil {
		s.logger.Warn("failed to look up active turn after launch failure",
			zap.String("session_id", sessionID), zap.Error(err))
		return
	}
	if turn == nil || turn.ID != turnID {
		return
	}
	if err := s.turnService.PatchTurnMetadata(ctx, sessionID, turnID, map[string]interface{}{
		models.TurnMetaKeyErrorTerminated: true,
	}); err != nil {
		s.logger.Warn("failed to mark launch-failed turn error-terminated",
			zap.String("session_id", sessionID), zap.String("turn_id", turnID), zap.Error(err))
		return
	}
	if err := s.completeExpectedTurnOutcome(
		ctx, turnID, nil, streams.ReplyDispositionExcluded,
	); err != nil {
		s.logger.Warn("failed to complete launch-failed turn",
			zap.String("session_id", sessionID), zap.String("turn_id", turnID), zap.Error(err))
		return
	}
	s.activeTurns.CompareAndDelete(sessionID, turnID)
}

// getActiveTurnID returns the active turn ID for a session.
// If no active turn exists and the session ID is provided, it will start a new turn.
// This ensures messages always have a valid turn ID even in edge cases like resumed sessions.
func (s *Service) getActiveTurnID(sessionID string) string {
	turnID, _ := s.getActiveTurnIDForOrigin(context.Background(), sessionID, "", 0, time.Time{})
	return turnID
}

// getActiveTurnIDForOrigin lazily starts a turn and records the delivery stream
// position that caused its creation. Request-only turns need that origin so a
// later synthetic idle terminal can settle the exact turn it created. A newly
// created turn whose origin cannot be persisted is closed before the error is
// returned; adopted turns keep their existing provenance.
func (s *Service) getActiveTurnIDForOrigin(ctx context.Context, sessionID, streamID string, sequence uint64, eventTime time.Time) (string, error) {
	if sessionID == "" {
		return "", nil
	}
	turnIDVal, ok := s.activeTurns.Load(sessionID)
	if ok {
		turnID, _ := turnIDVal.(string)
		if turnID != "" {
			return turnID, nil
		}
	}
	if turnID := s.reservedPromptTurnID(sessionID); turnID != "" {
		return turnID, nil
	}
	// No active turn exists - start one lazily
	// This handles edge cases like resumed sessions or race conditions
	startCtx := models.WithTurnDeliveryOrigin(ctx, models.TurnDeliveryOrigin{
		StreamID: streamID, Sequence: sequence, EventTime: eventTime,
	})
	turnID, created, _, err := s.startTurnForSessionWithOwnershipChecked(startCtx, sessionID, false, nil)
	if err != nil {
		s.logger.Warn("failed to start turn",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return "", fmt.Errorf("start turn: %w", err)
	}
	if created {
		var stampErr error
		for attempt := 1; attempt <= 2; attempt++ {
			stampErr = s.stampTurnDeliveryOriginValues(ctx, sessionID, streamID, sequence, turnID)
			if stampErr == nil {
				return turnID, nil
			}
			if ctx.Err() != nil {
				break
			}
		}
		s.compensateUnstampedRequestTurn(ctx, sessionID, turnID)
		return "", fmt.Errorf("stamp turn delivery origin: %w", stampErr)
	}
	return turnID, nil
}

// compensateUnstampedRequestTurn closes a newly created turn whose delivery
// origin could not be persisted so a later request cannot adopt it as though
// its idle settlement were provable.
func (s *Service) compensateUnstampedRequestTurn(ctx context.Context, sessionID, turnID string) {
	if s.turnService == nil || turnID == "" {
		return
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), automaticPermissionCleanupTimeout)
	defer cancel()
	s.completeTurnIfCurrent(cleanupCtx, sessionID, turnID)
	s.activeTurns.CompareAndDelete(sessionID, turnID)
}

// peekActiveTurnID returns sessionID's currently active turn ID, or "" if
// none, WITHOUT creating one when none exists — unlike getActiveTurnID,
// this never calls startTurnForSession. Used by QueueAndInterruptForPeerMessage
// and handleAgentReady to snapshot "which turn is this?" before contending
// for the per-session cancelInFlight guard, then re-check it once the guard
// is held to detect whether a *different* turn has started in the
// meantime (e.g. a workflow transition auto-started a successor while the
// caller waited) — see their doc comments for the races this closes.
//
// Deliberately reads through to turnService.GetActiveTurn (the DB) rather
// than only the activeTurns in-memory cache: completeTurnForSession's own
// doc comment notes the cache can drift or miss turns that exist only in
// the DB (e.g. a lazily-started turn from service.CreateMessage), and
// missing a genuinely-active successor here would defeat the safety check
// callers rely on this for. Returns ("", nil) when turnService is not
// wired — callers must treat that as "no turn identity can be
// established" and fall back to their pre-existing (turn-unaware)
// behavior, not as a confirmed empty turn.
func (s *Service) peekActiveTurnID(ctx context.Context, sessionID string) (string, error) {
	if sessionID == "" || s.turnService == nil {
		return "", nil
	}
	turn, err := s.turnService.GetActiveTurn(ctx, sessionID)
	if err != nil {
		if isNoActiveTurnError(err) {
			return "", nil
		}
		return "", err
	}
	if turn == nil {
		return "", nil
	}
	return turn.ID, nil
}

func (s *Service) setSessionResetInProgress(sessionID string, inProgress bool) {
	if sessionID == "" {
		return
	}
	if inProgress {
		s.resetInProgressSessions.Store(sessionID, true)
		return
	}
	s.resetInProgressSessions.Delete(sessionID)
}

// acquireSessionLifecycleLock serializes operations that change or consume a
// session's persisted conversation identity. Keep the critical section around
// the complete reset/resume operation, including the bounded runtime wait, so
// no caller can launch with a token that a concurrent reset is invalidating.
//
// Global lock order: this lock is OUTER to acquireCancelInFlightGuard. A
// caller that holds the cancel-in-flight guard for sessionID must release it
// (lockedCancelInFlightGuard's unlock/relock protocol) before acquiring this
// lock, or it can deadlock against every caller that already takes lifecycle
// first — resetAgentContext, ResumeTaskSessionWithOptions,
// ensureSessionRunning, reclaimIdleSession. handleAgentCompletedLocked and
// ApplyRouteAction's route-action dispatch follow this order.
//
// Known remaining inversions, both guard-then-lifecycle chains that reach
// this lock while still holding the cancel-in-flight guard, by design, to
// keep terminalization/failure-routing from racing launch admission. Closing
// them needs a redesign of that admission invariant, tracked separately
// rather than in this lock-order fix:
//   - autoStartStepPrompt (event_handlers_workflow.go) holds the guard across
//     the whole StartCreatedSession launch for a session in CREATED state.
//   - runDetachedDynamicSuccessorLaunch (dynamic_launch.go) acquires its own
//     guard and reaches this lock via relaunchDynamicTaskAfterFailure ->
//     StartCreatedSession. Both handleAgentFailedLocked and
//     handleAgentErrorEvent schedule it (via routeDynamicAgentFailure ->
//     launchDynamicSuccessorAfterFailure -> launchDynamicSuccessorDetached)
//     as a detached goroutine rather than reaching it while holding their own
//     dispatch-level guard, so this is one call site, not two.
func (s *Service) acquireSessionLifecycleLock(sessionID string) func() {
	if sessionID == "" {
		return func() {}
	}
	value, _ := s.sessionLifecycleLocks.LoadOrStore(sessionID, &sync.Mutex{})
	lock := value.(*sync.Mutex)
	lock.Lock()
	return lock.Unlock
}

func (s *Service) sessionSettingsSnapshotLock(sessionID string) *sync.Mutex {
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(sessionID))
	return &s.sessionSettingsSnapshotLocks[hash.Sum32()%uint32(len(s.sessionSettingsSnapshotLocks))]
}

// tryAcquireSessionLifecycleLock acquires the session lifecycle lock only when
// it is free. Lock order is lifecycle before queue admission, so a caller that
// holds queue admission must use this instead of acquireSessionLifecycleLock:
// resume and recovery can hold the lifecycle lock until their prompt is admitted.
func (s *Service) tryAcquireSessionLifecycleLock(sessionID string) (func(), bool) {
	if sessionID == "" {
		return nil, false
	}
	value, _ := s.sessionLifecycleLocks.LoadOrStore(sessionID, &sync.Mutex{})
	lock := value.(*sync.Mutex)
	if !lock.TryLock() {
		return nil, false
	}
	return lock.Unlock, true
}

// acquireTurnCompletionLock serializes on_turn_complete processing for a
// single session — see turnCompletionLocks' field comment for the race it
// closes. A caller with no session ID (defensive callers pass "" rather than
// skip the lock call) gets a no-op unlock and contended=false.
//
// contended reports whether another caller already held this session's lock
// at the moment this call tried to acquire it — i.e. another
// processOnTurnCompleteViaEngineWithCause call for the same session is (or
// very recently was) actively executing right now. That is a direct,
// timing-independent duplicate signal: unlike comparing two DB reads taken
// at different times (which a sufficiently late duplicate can pass
// trivially — see acquireTurnCompletionCriticalSection), lock contention can
// only be true when two calls for the same session genuinely overlapped.
func (s *Service) acquireTurnCompletionLock(sessionID string) (unlock func(), contended bool) {
	if sessionID == "" {
		return func() {}, false
	}
	value, _ := s.turnCompletionLocks.LoadOrStore(sessionID, &sync.Mutex{})
	lock := value.(*sync.Mutex)
	if lock.TryLock() {
		return lock.Unlock, false
	}
	lock.Lock()
	return lock.Unlock, true
}

func (s *Service) isSessionResetInProgress(sessionID string) bool {
	if sessionID == "" {
		return false
	}
	v, ok := s.resetInProgressSessions.Load(sessionID)
	if !ok {
		return false
	}
	inProgress, _ := v.(bool)
	return inProgress
}

func (s *Service) reconcileDurableQueueStateOnStartup(ctx context.Context) error {
	for attempt := 1; ; attempt++ {
		err := s.reconcileSessionTransferCompensationsOnStartup(ctx)
		if !errors.Is(err, messagequeue.ErrSessionTransferInProgress) {
			if err != nil {
				return fmt.Errorf("reconcile session transfer compensations: %w", err)
			}
			break
		}
		if attempt == maxStartupTransferReconcileAttempts {
			return fmt.Errorf(
				"reconcile session transfer compensations still blocked after %d attempts: %w",
				attempt,
				err,
			)
		}
		timer := time.NewTimer(time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	if err := s.reconcileAgentDeliverySettlements(ctx, ""); err != nil {
		return fmt.Errorf("reconcile durable delivery terminal settlements: %w", err)
	}
	if err := s.reconcilePendingQueueDispatchesOnStartup(ctx); err != nil {
		return fmt.Errorf("reconcile pending queue dispatches: %w", err)
	}
	if err := s.reconcilePendingSendNowClaimsOnStartup(ctx); err != nil {
		return fmt.Errorf("reconcile pending Send Now claims: %w", err)
	}
	return nil
}

// Start starts all orchestrator components
func (s *Service) recoveryLifecycleContext() context.Context {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.recoveryLifecycleCtx
}

func (s *Service) Start(ctx context.Context) (startErr error) {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return ErrServiceAlreadyRunning
	}
	// Publish the next-run state before advertising the service as running. A
	// concurrent Stop can then never clear lifecycleSweepStopped and have a
	// racing Start reset it after Stop has already returned. Keep this after
	// the already-running check so a rejected duplicate Start cannot reopen a
	// sweep while the service is active.
	s.resetLifecycleSweepWorkers()
	s.resetLowDiskResumeWorkers()
	s.resetSilentRestoreRecovery()
	s.resetTransientLaunchRetries()
	s.acceptedLaunches.reset()
	s.running = true
	s.startedAt = time.Now()
	recoveryLifecycleCtx, recoveryLifecycleCancel := context.WithCancel(context.WithoutCancel(ctx))
	stopRecoveryParent := context.AfterFunc(ctx, recoveryLifecycleCancel)
	s.recoveryLifecycleCtx = recoveryLifecycleCtx
	s.recoveryLifecycleCancel = recoveryLifecycleCancel
	s.stopRecoveryParent = stopRecoveryParent
	s.mu.Unlock()
	defer func() {
		if startErr == nil {
			return
		}
		stopRecoveryParent()
		recoveryLifecycleCancel()
		s.stopLowDiskResumeWorkers()
		s.mu.Lock()
		if s.recoveryLifecycleCtx == recoveryLifecycleCtx {
			s.recoveryLifecycleCtx = nil
			s.recoveryLifecycleCancel = nil
			s.stopRecoveryParent = nil
		}
		s.mu.Unlock()
	}()

	s.logger.Info("starting orchestrator service")
	if err := s.PrepareStartup(ctx); err != nil {
		s.setNotRunning()
		return err
	}
	s.reconcileExecutorSessionsOnStartup(ctx)
	s.settleOrphanedBackgroundWorkOnStartup(ctx)
	s.reconcileCIAutoFixAttemptsOnStartup(ctx)
	if err := s.startWatcherAndScheduler(ctx); err != nil {
		s.setNotRunning()
		return err
	}
	s.restoreCommandWaits(ctx)
	s.subscribeStartupEvents()
	startup.AfterReady(ctx, func() {
		s.startBackgroundRecovery(ctx)
		s.startAgentSubscriptionRetries(recoveryLifecycleCtx)
	})
	s.logger.Info("orchestrator service started successfully")
	return nil
}

func (s *Service) reconcileStartupState(ctx context.Context) error {
	s.resetReservedPromptCallbacks()
	if err := s.resetBackgroundWorkSettleWorkers(); err != nil {
		return err
	}
	if err := s.resetSendNowWorkers(); err != nil {
		return err
	}
	if err := s.resetWorkflowEarlyStopDrainWorkers(); err != nil {
		return err
	}
	s.resetCIAutomationWorkers()
	s.resetDynamicSuccessorWorkers()
	if err := s.housekeepingStep(ctx, startup.StepQueueReconciliation, func() error {
		return s.reconcileDurableQueueStateOnStartup(ctx)
	}); err != nil {
		s.logger.Error("failed to reconcile durable queue state on startup", zap.Error(err))
		return err
	}
	s.resetParkedSamplingWorkers()
	// Reconcile coarse session state from persisted runtime state before the
	// background startup recovery workers begin. This phase does not launch
	// agent processes; eligible sessions may be reattached or restored afterward.
	if s.turnService == nil {
		err := errors.New("reconcile unpublished prompt turns on startup: turn service is unavailable")
		s.logger.Error("failed to reconcile unpublished prompt turns on startup", zap.Error(err))
		return err
	}
	if err := s.housekeepingStep(ctx, startup.StepTurnReconciliation, func() error {
		return s.reconcileUnpublishedPromptTurnsOnStartup(ctx)
	}); err != nil {
		s.logger.Error("failed to reconcile unpublished prompt turns on startup", zap.Error(err))
		return err
	}
	// Recover routes orphaned at "starting" by a launch failure that never
	// reached a terminal route status. Must run before
	// reconcileExecutorSessionsOnStartup and scheduler.Start: the former
	// normalizes every STARTING/RUNNING session to WAITING_FOR_INPUT, which
	// would make every orphaned route look like a terminal, already-explained
	// session and hide it from this sweep; the latter can begin dispatching
	// new launches, which would let a genuinely in-flight claim race this
	// snapshot of "starting" routes.
	if err := s.housekeepingStep(ctx, startup.StepRouteReconciliation, func() error {
		s.reconcileOrphanedDynamicStartingRoutes(ctx)
		return ctx.Err()
	}); err != nil {
		return err
	}
	if err := s.housekeepingStep(ctx, startup.StepRuntimeInventory, func() error {
		return s.classifyStartupRuntimeInventory(ctx)
	}); err != nil {
		return err
	}
	return s.housekeepingStep(ctx, startup.StepTaskReconciliation, func() error {
		s.reconcileCIAutoFixAttemptsOnStartup(ctx)
		s.releaseAbandonedAutomationStartOwnership(ctx)
		return ctx.Err()
	})
}

func (s *Service) startWatcherAndScheduler(ctx context.Context) error {
	// Start the watcher first to begin receiving events
	if err := s.watcher.Start(ctx); err != nil {
		return err
	}

	return startup.AfterReadyError(ctx, func() error {
		if err := s.scheduler.Start(ctx); err != nil {
			if stopErr := s.watcher.Stop(); stopErr != nil {
				s.logger.Warn("failed to stop watcher after scheduler start failure", zap.Error(stopErr))
			}
			return err
		}
		if s.workflowStore != nil {
			s.workflowStore.ReconcileQueuedTasks(ctx)
		}
		s.reconcileDurablePlanCommentDeliveriesOnStartup(ctx)

		// Run the startup lifecycle sweep (reconcileSchedulingOrphansOnStartup,
		// reconcileTaskLifecycleTokens, then
		// reconcilePendingDependencyLaunches — sequenced so an
		// admitted-by-promotion task is already eligible for the dependency sweep
		// when reconcileTaskLifecycleTokens returns normally) in the background,
		// now that the watcher is subscribed. That sequencing only holds when
		// reconcileTaskLifecycleTokens's own worker pool drains before it
		// returns: on its deadline/cancel paths it returns with workers still
		// in flight, so reconcilePendingDependencyLaunches can run concurrently
		// with lifecycle recovery for the tasks that had not finished yet.
		// Recovery it drives (recoverManualMoveLifecycle -> ... ->
		// waitForSessionReady) polls the DB for a session state that only
		// handleAgentBootReady sets, and that handler is wired by
		// watcher.Start. Running the sweep before the watcher meant its own
		// completion event was dropped on the floor, so every recovered task
		// burned its full interactive timeout regardless of whether the
		// underlying agent was actually healthy — see
		// docs/specs/startup-listener-before-recovery/spec.md. Service.Stop
		// joins this goroutine (bounded) via stopLifecycleSweepAsync.
		s.startLifecycleSweepAsync(ctx)
		s.startBuiltinMCPApplications(s.recoveryLifecycleContext())
		return nil
	})
}

func (s *Service) subscribeStartupEvents() {
	// Subscribe to GitHub integration events
	s.subscribeGitHubEvents()

	// Subscribe to GitLab integration events
	s.subscribeGitLabEvents()

	// Subscribe to JIRA integration events
	s.subscribeJiraEvents()

	// Subscribe to Linear integration events
	s.subscribeLinearEvents()

	// Subscribe to Sentry integration events
	s.subscribeSentryEvents()

	// Subscribe to automation events
	s.subscribeAutomationEvents()

	// Subscribe to clarification events (cancel-and-resume flow)
	s.subscribeClarificationEvents()

	// Subscribe to prepare events (persist result in session metadata)
	s.subscribePrepareEvents()

	// Subscribe to ADR-0015 step-completion signals (out-of-band path:
	// signal arrives after turn-end).
	s.subscribeStepCompletionEvents()

	// Reconcile queued tasks when WIP limits or feeder settings change.
	s.subscribeWorkflowQueueEvents()

	// Invalidate the compiled-step cache when workflow steps change.
	s.subscribeWorkflowStepCacheEvents()
	s.subscribeWorkflowCompletionEvents()
	s.subscribeWorkflowProcessEvents()
	s.subscribeRuntimeRecoveryEvents()
	s.subscribeAgentSubscriptionEvents()
}

func (s *Service) startBackgroundRecovery(ctx context.Context) {
	s.recoverPendingNativeUsageObservations(ctx)
	s.recoverWorkflowEarlyStops(ctx)
	if err := s.reconcileAgentSubscriptions(ctx); err != nil {
		s.logger.Warn("agent subscription startup reconciliation failed", zap.Error(err))
	}
	if lifecycleCtx := s.recoveryLifecycleContext(); lifecycleCtx != nil {
		s.startWorkflowWaitRecovery(lifecycleCtx)
		s.startWorkflowCompletionRecovery(lifecycleCtx)
		if s.usageAdmission != nil {
			s.nativeUsageRetryWG.Add(1)
			go s.runNativeUsageRecovery(lifecycleCtx)
		}
	}
	// Restore durable dynamic policy waits after the route and lifecycle
	// services are ready. Only un-dispatched pending states are scheduled.
	s.startDynamicPolicyRecovery(ctx)

	// Start the idle-session reaper last. It depends on s.repo
	// (already wired), s.agentManager (already wired), and the
	// turnService-cleared reconciler so a turnService == nil error
	// would already have aborted Start above. After this returns the
	// background goroutine owns the reclaim tick; Service.Stop joins it
	// before tearing down repo / agentManager.
	s.startIdleSessionReaper(ctx)
	s.startCeilingSweeper(ctx)
	if lifecycleCtx := s.recoveryLifecycleContext(); lifecycleCtx != nil {
		s.startDependencyLaunchSweeper(lifecycleCtx)
		s.startLowDiskResumeRecovery(lifecycleCtx)
		s.startSilentRestoreRecovery(lifecycleCtx)
	}
}

func (s *Service) setNotRunning() {
	s.mu.Lock()
	s.running = false
	s.mu.Unlock()
}

// StartEventWatcher subscribes the orchestrator before lifecycle recovery.
// Recovery can publish an agent event before Service.Start completes its
// startup reconciliation, so those subscriptions must exist first.
// Watcher.Start is idempotent; Service.Start can call it again at its normal
// startup point without replacing these subscriptions.
func (s *Service) StartEventWatcher(ctx context.Context) error {
	if s.watcher == nil {
		return errors.New("orchestrator event watcher is not configured")
	}
	return s.watcher.Start(ctx)
}

// StopEventWatcher removes subscriptions created by StartEventWatcher when a
// later startup phase fails before Service.Start owns the watcher lifecycle.
func (s *Service) StopEventWatcher() error {
	if s.watcher == nil {
		return nil
	}
	return s.watcher.Stop()
}

// Stop stops all orchestrator components
func (s *Service) Stop() error {
	defer func() {
		s.startupPreparationMu.Lock()
		s.startupPrepared = false
		s.startupPreparationMu.Unlock()
	}()
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return ErrServiceNotRunning
	}
	s.running = false
	subscriptionRetryDone := s.agentSubscriptionRetryDone
	s.agentSubscriptionRetryDone = nil
	cancelLaunchRetries, launchRetryWorkers := s.closeTransientLaunchRetries()
	recoveryLifecycleCancel := s.recoveryLifecycleCancel
	stopRecoveryParent := s.stopRecoveryParent
	s.recoveryLifecycleCtx = nil
	s.recoveryLifecycleCancel = nil
	s.stopRecoveryParent = nil
	s.mu.Unlock()
	if stopRecoveryParent != nil {
		stopRecoveryParent()
	}
	if recoveryLifecycleCancel != nil {
		recoveryLifecycleCancel()
	}
	if subscriptionRetryDone != nil {
		<-subscriptionRetryDone
	}
	s.stopLowDiskResumeWorkers()

	s.builtinApplicationWorkers.Wait()
	s.logger.Info("stopping orchestrator service")
	s.nativeUsageRetryWG.Wait()
	s.awaitTransientLaunchRetries(cancelLaunchRetries, launchRetryWorkers)
	// Stop owns every in-flight resume attempt. Its detached request context
	// must not let startup callbacks outlive the service generation.
	s.cancelResumeAttempts()
	s.stopSilentRestoreRecovery()
	// Stop detached dynamic successors before the scheduler and watcher. Their
	// workers can otherwise observe the shutdown only after those components
	// have already stopped, and may launch or recover a session during teardown.
	s.stopDynamicSuccessorWorkers()
	s.stopAcceptedLaunches()
	s.stopBackgroundWorkSettleWorkers()
	s.stopWorkflowWaitRecovery()
	s.stopWorkflowCompletionRecovery()
	s.stopDynamicPolicyRecovery()
	s.stopDependencyLaunchSweeper()
	s.stopLifecycleSweepAsync()
	s.stopOrphanReentryWorkers()

	// Stop components in reverse order
	var errs []error
	s.stopIdleSessionReaper()
	s.stopCeilingSweeper()
	s.stopReservedPromptCallbacks()

	if err := s.scheduler.Stop(); err != nil {
		s.logger.Error("failed to stop scheduler", zap.Error(err))
		errs = append(errs, err)
	}

	if err := s.watcher.Stop(); err != nil {
		s.logger.Error("failed to stop watcher", zap.Error(err))
		errs = append(errs, err)
	}

	// The watcher is stopped, so no new title can start a rename.
	s.titleBranchWorkers.shutdown()
	s.cancelAllClarificationWatchdogs()
	s.cancelAllTransientRetries()
	s.stopSendNowWorkers()
	s.stopWorkflowEarlyStopDrainWorkers()
	s.stopCIAutomationWorkers()
	s.stopParkedSamplingLoops()

	if len(errs) > 0 {
		return errs[0]
	}

	s.logger.Info("orchestrator service stopped successfully")
	return nil
}

// resetLifecycleSweepWorkers clears a stop recorded by a previous Stop, so a
// restarted service can launch the sweep again. Call at the top of Start,
// before any path that can call Stop concurrently.
func (s *Service) resetLifecycleSweepWorkers() {
	s.lifecycleSweepMu.Lock()
	defer s.lifecycleSweepMu.Unlock()
	s.lifecycleSweepStopped = false
}

// startLifecycleSweepAsync launches the startup lifecycle sweep
// (reconcileTaskLifecycleTokens, then reconcilePendingDependencyLaunches —
// sequenced so an admitted-by-promotion task is already eligible for the
// dependency sweep when reconcileTaskLifecycleTokens's worker pool drains
// before it returns; on its deadline/cancel paths the two can run
// concurrently instead) in a background goroutine derived from ctx. Returns
// false if the sweep was skipped because the service is stopping.
// stopLifecycleSweepAsync cancels this context so the sweep abandons its own
// bounded wait promptly on shutdown instead of running out its full deadline.
// Start sets s.running before reaching this call, so a Stop racing in
// between must not be answered by a nil lifecycleSweepCancel: check the
// stopped flag under the same lock stopLifecycleSweepAsync uses, mirroring
// stopDynamicSuccessorWorkers / resetDynamicSuccessorWorkers.
func (s *Service) startLifecycleSweepAsync(ctx context.Context) bool {
	sweepCtx, cancel := context.WithCancel(ctx)
	s.lifecycleSweepMu.Lock()
	if s.lifecycleSweepStopped {
		s.lifecycleSweepMu.Unlock()
		cancel()
		s.logger.Warn("startup lifecycle sweep skipped; service is stopping")
		return false
	}
	s.lifecycleSweepCancel = cancel
	s.lifecycleSweepWorkers.Add(1)
	s.lifecycleSweepMu.Unlock()
	go func() {
		defer s.lifecycleSweepWorkers.Done()
		// Restart interrupted automatic starts before the durable-token sweep:
		// a task a token still owns is skipped here, while a token the sweep
		// clears would otherwise leave the task looking orphaned until its
		// detached launch created a session.
		s.reconcileSchedulingOrphansOnStartup(sweepCtx)
		s.reconcileTaskLifecycleTokens(sweepCtx)
		s.reconcilePendingDependencyLaunches(sweepCtx)
	}()
	return true
}

// stopLifecycleSweepAsync cancels the sweep's context and joins its
// goroutine, bounded so shutdown cannot hang on a sweep still waiting out a
// per-task resume: the resume path runs under context.WithoutCancel
// (task_operations.go), so cancellation here bounds the sweep's own
// dispatch loop but not an already in-flight resume, which is left to
// finish in the background past Stop's return — the same shutdown contract
// as the send-now workers (queue_send_now.go).
func (s *Service) stopLifecycleSweepAsync() {
	s.lifecycleSweepMu.Lock()
	s.lifecycleSweepStopped = true
	cancel := s.lifecycleSweepCancel
	s.lifecycleSweepCancel = nil
	s.lifecycleSweepMu.Unlock()
	if cancel != nil {
		cancel()
	}
	done := make(chan struct{})
	go func() {
		s.lifecycleSweepWorkers.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(sendNowClaimRecoveryTimeout):
		s.logger.Warn("timed out waiting for startup lifecycle sweep during shutdown")
	}
}

// stopOrphanReentryWorkers waits for detached orphan re-entry goroutines
// to complete, with a timeout. These goroutines are tracked in
// orphanReentryWorkers and represent the re-entry of SCHEDULING tasks
// onto their existing sessions during startup recovery.
func (s *Service) stopOrphanReentryWorkers() {
	done := make(chan struct{})
	go func() {
		s.orphanReentryWorkers.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(sendNowClaimRecoveryTimeout):
		s.logger.Warn("timed out waiting for orphan re-entry workers during shutdown")
	}
}

// reconcileSessionsOnStartup adjusts database state for sessions that were active before restart.
// It does NOT launch any agent processes — sessions are recovered lazily when the user opens them
// (via task.session.status → task.session.resume or by sending a prompt).
//
// Strategy:
//
//  1. Terminal states (Completed/Cancelled/Failed) → stop any persisted runtime handle,
//     then clean up executor record only after a confirmed stop
//  2. Never-started (Created) → clean up executor record
//  3. Active states (Starting/Running/WaitingForInput) → set session to WAITING_FOR_INPUT,
//     clear stale execution IDs, fix task state, preserve ExecutorRunning record
//  4. Pre-poll remote executor status for remote runtimes (sprites, remote_docker)
//
// Tests and explicit reconciliation callers use this combined entrypoint;
// Start calls both phases directly so prompt/clarification recovery errors are fatal.
func (s *Service) reconcileSessionsOnStartup(ctx context.Context) {
	if err := s.reconcileUnpublishedPromptTurnsOnStartup(ctx); err != nil {
		s.logger.Error("failed to reconcile unpublished prompt turns on startup", zap.Error(err))
		return
	}
	s.reconcileExecutorSessionsOnStartup(ctx)
}

func (s *Service) reconcileUnpublishedPromptTurnsOnStartup(ctx context.Context) error {
	if s.turnService != nil {
		reconciled, reconcileErr := s.turnService.ReconcileUnpublishedPromptTurns(ctx)
		if reconcileErr != nil {
			return fmt.Errorf("reconcile unpublished prompt turns on startup: %w", reconcileErr)
		} else if reconciled > 0 {
			s.logger.Info("reconciled unpublished prompt turns on startup", zap.Int("count", reconciled))
		}
	}
	return nil
}

// reconcileDurablePlanCommentDeliveriesOnStartup resumes receipts that were
// committed before a process crash. Attempted receipts are terminal under the
// at-most-once contract; pre-attempt leases become eligible at their expiry.
func (s *Service) reconcileDurablePlanCommentDeliveriesOnStartup(ctx context.Context) {
	if s.messageQueue == nil {
		return
	}
	entries, err := s.messageQueue.ListDurableDeliveryEntries(ctx)
	if err != nil {
		s.logger.Warn("failed to list durable plan-comment deliveries on startup", zap.Error(err))
		return
	}
	for index := range entries {
		entry := entries[index]
		if !entry.IsDurablePlanComment() {
			continue
		}
		if entry.IsDeliveryAttempted() {
			if err := s.messageQueue.AcknowledgeQueued(ctx, &entry); err != nil &&
				!errors.Is(err, messagequeue.ErrEntryNotFound) {
				s.logger.Warn("failed to clear attempted plan-comment receipt on startup",
					zap.String("task_id", entry.TaskID), zap.String("session_id", entry.SessionID),
					zap.String("queue_id", entry.ID), zap.Error(err))
			}
			continue
		}
		delay := time.Until(entry.DeliveryReservationExpiresAt())
		if !entry.IsReservedInFlight() || delay <= 0 {
			s.NotifyQueuedUserPrompt(ctx, entry.TaskID, entry.SessionID)
			continue
		}
		go func(entry messagequeue.QueuedMessage, delay time.Duration) {
			timer := time.NewTimer(delay)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				s.NotifyQueuedUserPrompt(context.WithoutCancel(ctx), entry.TaskID, entry.SessionID)
			}
		}(entry, delay)
	}
}

func (s *Service) reconcileExecutorSessionsOnStartup(ctx context.Context) {
	s.retireInterruptedNoticesOnStartup(ctx)
	runningExecutors, err := s.startupRuntimeInventory(ctx)
	if err != nil {
		s.logger.Warn("failed to list executors running on startup", zap.Error(err))
		return
	}
	if len(runningExecutors) == 0 {
		s.logger.Info("no executors to reconcile on startup")
		return
	}

	s.logger.Info("reconciling sessions on startup (lazy recovery)", zap.Int("count", len(runningExecutors)))

	report := newStartupCleanupReport()
	// One adopted-server enumeration, reused for every row of this pass
	// (design 02 "Persistence": "it has two kinds of caller, and only one of
	// them is a pass") -- taken once here rather than per-row.
	scope := s.newStandaloneLivenessScope(ctx)
	for _, running := range runningExecutors {
		s.reconcileOneSessionOnStartup(ctx, running, report, scope)
	}
	report.flush(s.logger)

	// The lifecycle status worker attaches pending remote owners after readiness.
	// Startup reconciliation must not synchronously probe remote availability.
}

// reconcileOneSessionOnStartup adjusts DB state for a single session without launching agents.
func (s *Service) reconcileOneSessionOnStartup(ctx context.Context, running *models.ExecutorRunning, report *startupCleanupReport, scope interface{}) {
	sessionID := running.SessionID
	if sessionID == "" {
		return
	}

	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		if isTaskSessionNotFound(err) {
			if s.preserveRemoteWorkspaceOnStartup(running, "missing") {
				return
			}
			s.handleMissingSessionOnStartup(ctx, running, report, scope)
			return
		}
		s.logger.Warn("failed to load session for reconciliation; preserving executor record",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return
	}

	previousState := session.State
	if startupCleanupState(previousState) && s.preserveRemoteWorkspaceOnStartup(running, string(previousState)) {
		if previousState == models.TaskSessionStateFailed {
			s.ensureFailedTaskReviewOnStartup(ctx, session)
		}
		return
	}

	// Handle terminal and never-started states (reuse existing cleanup logic)
	if skip := s.handleTerminalSessionOnStartup(ctx, session, running, previousState, report, scope); skip {
		return
	}
	if previousState == models.TaskSessionStateCreated {
		s.logger.Info("session was never started; cleaning up",
			zap.String("session_id", sessionID))
		// A never-started session has no conversation to lose, so its row is
		// prunable — but route through the invariant so the rare case of a
		// Created row that still carries a resume_token is repaired, not deleted.
		s.pruneOrRepairExecutorRow(ctx, running, previousState)
		return
	}

	// IDLE is the office "between turns" resting state — agent process
	// and executor are already torn down, conversation is preserved
	// in the existing executors_running row for the next run. There
	// is nothing to recover; flipping to WAITING_FOR_INPUT here would
	// (a) lie about the session having pending user input and (b) make
	// the chat UI render as "working" because the office session shape
	// uses IDLE specifically to avoid that.
	if previousState == models.TaskSessionStateIdle {
		// Keep the IDLE session state (no flip to WAITING_FOR_INPUT), but still
		// make the ROW true: an office turn writes IDLE and then tears down, so a
		// crash/restart in that window leaves a row claiming status=running with a
		// dead local_pid. If the local process is confirmed dead, repair the row
		// in place — resume_token/worktree are preserved (RowMustBePreserved
		// treats IDLE as resumable). Remote rows report Unknown and are untouched.
		if s.rowLivenessScoped(running, scope) == models.ProcessLivenessDead {
			s.repairDeadRowLiveness(ctx, running)
		}
		s.logger.Info("session reconciled for lazy recovery (idle, no state change)",
			zap.String("session_id", sessionID),
			zap.String("task_id", running.TaskID),
			zap.Bool("has_resume_token", running.ResumeToken != ""),
			zap.Bool("has_worktree", running.WorktreePath != ""))
		return
	}

	s.reconcileActiveSessionOnStartup(ctx, running, sessionID, previousState, session, scope)
}

func (s *Service) reconcileActiveSessionOnStartup(
	ctx context.Context,
	running *models.ExecutorRunning,
	sessionID string,
	previousState models.TaskSessionState,
	session *models.TaskSession,
	scope interface{},
) {
	// Read the pending generation before the completed-adoption marker. If
	// adoption completes between these snapshots, the pending read preserves
	// the live episode and the following retracked read observes its success.
	pendingRemote := s.hasPendingRemoteRecovery(sessionID, running.AgentExecutionID)
	// A successful re-tracked marker means the agent survived the restart.
	// Remote retry attempts can still be in flight after lifecycle Start, so
	// the exact pending owner is checked first and remains distinct from this
	// successful-adoption marker.
	retracked := s.wasSessionRetracked(sessionID)
	if pendingRemote {
		s.logger.Debug("preserving session while its remote owner recovery remains pending",
			zap.String("session_id", sessionID),
			zap.String("execution_id", running.AgentExecutionID))
		return
	}

	// Active states: STARTING, RUNNING, WAITING_FOR_INPUT
	// Set session to WAITING_FOR_INPUT (idle, ready for lazy resume when user
	// opens it) -- unless the session was re-tracked, in which case it is
	// still genuinely running and AC-EXECUTORS-SURVIVAL-003.3 requires
	// leaving it in that state.
	if !retracked && previousState != models.TaskSessionStateWaitingForInput {
		s.updateTaskSessionStateWithHook(
			ctx,
			running.TaskID,
			sessionID,
			models.TaskSessionStateWaitingForInput,
			"",
			false,
			nil,
			session,
		)
	}
	// AC-EXECUTORS-SURVIVAL-003.4: a re-tracked session's open turn is still
	// live, not abandoned.
	if !retracked {
		s.abandonOpenTurnsOnStartup(ctx, sessionID, "active session reconciled to waiting")
	}

	// PRESERVE executors_running.agent_execution_id post-restart. The in-memory
	// process is gone, but the stored ID still serves as a "this session was
	// previously launched" marker that drives resume detection in
	// applyRunningRecordToResumeRequest → isResumedSession → ResumePassthroughSession
	// (which adds the --resume flag). Clearing it here makes the next launch take
	// the fresh-start path and skip the resume CLI flag, so passthrough TUIs lose
	// their conversation context after every backend restart. The stale ID is
	// harmless: persistExecutorRunning UPSERTs it atomically alongside the
	// in-memory Add on the next launch, closing the divergence window we set out
	// to fix in this refactor.

	// Ensure task is in REVIEW state (not stuck IN_PROGRESS) -- skipped for a
	// re-tracked session's task, per AC-EXECUTORS-SURVIVAL-003.5.
	if !retracked && running.TaskID != "" {
		task, taskErr := s.repo.GetTask(ctx, running.TaskID)
		if taskErr == nil && task != nil && task.State == v1.TaskStateInProgress && !taskArchived(task) {
			// UpdateTaskStateIfCurrentIn (not the unconditional UpdateTaskState)
			// so the write is atomic against archived_at: the taskArchived guard
			// above reads the row before this call, and ArchiveTask can commit in
			// that window without changing task.State, so only an archive-aware
			// conditional write closes the race.
			if _, updateErr := s.taskRepo.UpdateTaskStateIfCurrentIn(ctx, running.TaskID, v1.TaskStateReview, []v1.TaskState{v1.TaskStateInProgress}); updateErr != nil {
				s.logger.Warn("failed to update task to REVIEW on startup",
					zap.String("task_id", running.TaskID),
					zap.Error(updateErr))
			}
		}
	}

	// Mark the task interrupted when its session was mid-turn when the backend
	// died (STARTING/RUNNING) so task-list surfaces can show the warning
	// indicator. WAITING_FOR_INPUT sessions were idle, not interrupted.
	// A re-tracked session's task was never actually interrupted -- its agent
	// kept running across the restart -- so this is skipped for it per
	// AC-EXECUTORS-SURVIVAL-003.2.
	// The write is archive-atomic and scoped to this session incarnation. The
	// warning remains until this session accepts a new prompt.
	if !retracked && running.TaskID != "" && (previousState == models.TaskSessionStateStarting || previousState == models.TaskSessionStateRunning) {
		s.markTaskInterruptedAfterRestart(ctx, running.TaskID, session)
	}

	// An adopted runtime can still belong to a turn whose terminal settled
	// before a coarse state write failed. Correct only that exact evidence; a
	// genuine in-flight turn is rejected by the idle runtime proof.
	if retracked {
		if err := s.convergeSettledDeliverySessionState(ctx, sessionID, nil); err != nil {
			s.logger.Warn("failed to converge settled delivery session state on adoption",
				zap.String("session_id", sessionID), zap.Error(err))
		}
	}

	// PRESERVE the ExecutorRunning record — it holds the resume token and worktree info
	// needed for lazy recovery when the user opens the session. But make the row
	// TRUE: after a restart the spawned process is normally gone, so if the local
	// liveness handle is confirmed dead, repair the row (status=stopped, local_pid
	// cleared) so it never keeps claiming a live process (#1597 expected behavior).
	// resume_token/worktree are preserved by the repair. Remote rows report Unknown
	// and are left to their own runtime's status poll.
	if s.rowLivenessScoped(running, scope) == models.ProcessLivenessDead {
		s.repairDeadRowLiveness(ctx, running)
	}

	s.logger.Info("session reconciled for lazy recovery",
		zap.String("session_id", sessionID),
		zap.String("task_id", running.TaskID),
		zap.String("previous_state", string(previousState)),
		zap.Bool("retracked", retracked),
		zap.Bool("has_resume_token", running.ResumeToken != ""),
		zap.Bool("has_worktree", running.WorktreePath != ""))
}

func (s *Service) handleMissingSessionOnStartup(ctx context.Context, running *models.ExecutorRunning, report *startupCleanupReport, scope interface{}) {
	sessionID := running.SessionID
	executionID := strings.TrimSpace(running.AgentExecutionID)
	if executionID == "" || s.agentManager == nil {
		decision := startupCleanupDecision{
			disposition:    startupCleanupDispositionPreserved,
			liveness:       processLivenessClass(s.rowLivenessScoped(running, scope)),
			stopErrorClass: "missing_stop_handle",
			expected:       true,
		}
		report.recordExpected(running, decision)
		s.logger.Debug("executor record has no stoppable runtime handle; preserving record",
			startupCleanupFields(running, decision)...)
		return
	}
	if err := s.agentManager.StopAgentWithReason(ctx, executionID, "startup missing session cleanup", true); err != nil {
		// A not-found stop for a runtime whose row is a confirmed-dead LOCAL
		// process means the runtime is already gone — treat it as an idempotent
		// successful stop and prune/repair the row under the resume-safety
		// invariant, so the orphan row does not survive restarts forever. Any
		// other error (alive/unknown/remote row, or a non-not-found failure) is
		// preserved and left for a later attempt.
		decision := classifyStartupCleanup(err, s.rowLivenessScoped(running, scope))
		if !decision.proceed {
			if decision.expected {
				report.recordExpected(running, decision)
				s.logger.Debug("failed to stop missing-session runtime; preserving executor record",
					startupCleanupFields(running, decision)...)
			} else {
				s.logger.Warn("failed to stop missing-session runtime; preserving executor record",
					startupCleanupFields(running, decision)...)
			}
			return
		}
		s.logger.Info("missing-session runtime already gone (confirmed dead); pruning executor record",
			startupCleanupFields(running, decision)...)
		s.pruneOrRepairExecutorRow(ctx, running, models.TaskSessionStateCancelled)
		return
	}
	if err := s.repo.DeleteExecutorRunningBySessionID(ctx, sessionID); err != nil {
		s.logger.Warn("failed to remove executor record for missing session",
			zap.String("session_id", sessionID),
			zap.String("task_id", running.TaskID),
			zap.Error(err))
	}
}

func (s *Service) abandonOpenTurnsOnStartup(ctx context.Context, sessionID, reason string) {
	if s.turnService == nil {
		return
	}
	s.activeTurns.Delete(sessionID)
	if err := s.turnService.AbandonOpenTurns(ctx, sessionID); err != nil {
		s.logger.Warn("failed to abandon open turns during startup reconciliation",
			zap.String("session_id", sessionID),
			zap.String("reason", reason),
			zap.Error(err))
	}
}

func isTaskSessionNotFound(err error) bool {
	return errors.Is(err, models.ErrTaskSessionNotFound)
}

// handleTerminalSessionOnStartup processes sessions in terminal states during startup.
// Returns true if the session should be skipped (no further processing needed).
func (s *Service) handleTerminalSessionOnStartup(ctx context.Context, session *models.TaskSession, running *models.ExecutorRunning, previousState models.TaskSessionState, report *startupCleanupReport, scope interface{}) bool {
	sessionID := session.ID
	if running.Runtime == runtimekind.RuntimeStandalone && previousState == models.TaskSessionStateCancelled {
		// Keep the inventory visible to startup correlation and its recovery
		// guards. The reaper will check this owner, pending work and recovery
		// evidence before stopping it after startup.
		s.reconcileAbsentTerminalRuntime(ctx, running, scope)
		return true
	}
	switch previousState {
	case models.TaskSessionStateCompleted, models.TaskSessionStateCancelled:
		s.logger.Info("session in terminal state; stopping runtime before cleaning up executor record",
			zap.String("session_id", sessionID),
			zap.String("task_id", session.TaskID),
			zap.String("state", string(previousState)))
		s.abandonOpenTurnsOnStartup(ctx, sessionID, "terminal session cleanup")
		if !s.stopRuntimeForStartupCleanup(ctx, running, "startup terminal session cleanup", report, scope) {
			return true
		}
		// Resume-safety invariant: prune the row only if it is not still resumable
		// (no resume_token). A terminal session that kept a resume_token — e.g. an
		// office run that COMPLETED a turn but stays resumable — is repaired in
		// place instead of deleted.
		s.pruneOrRepairExecutorRow(ctx, running, previousState)
		return true
	case models.TaskSessionStateFailed:
		s.handleFailedSessionOnStartup(ctx, session, running, report, scope)
		return true
	}
	return false
}

func startupCleanupState(state models.TaskSessionState) bool {
	switch state {
	case models.TaskSessionStateCompleted, models.TaskSessionStateCancelled,
		models.TaskSessionStateFailed, models.TaskSessionStateCreated:
		return true
	default:
		return false
	}
}

func (s *Service) preserveRemoteWorkspaceOnStartup(running *models.ExecutorRunning, state string) bool {
	if running == nil || running.Runtime != runtimekind.RuntimeRemoteDocker &&
		running.Runtime != runtimekind.RuntimePluginRemote {
		return false
	}
	s.logger.Info("preserving remote workspace ownership during startup reconciliation",
		zap.String("session_id", running.SessionID),
		zap.String("runtime", string(running.Runtime)),
		zap.String("state", state))
	return true
}

// handleFailedSessionOnStartup handles a failed session during startup recovery.
func (s *Service) handleFailedSessionOnStartup(ctx context.Context, session *models.TaskSession, running *models.ExecutorRunning, report *startupCleanupReport, scope interface{}) {
	sessionID := session.ID
	if running.Runtime != runtimekind.RuntimeStandalone {
		s.abandonOpenTurnsOnStartup(ctx, sessionID, "failed session cleanup")
	}
	s.ensureFailedTaskReviewOnStartup(ctx, session)
	if running.Runtime == runtimekind.RuntimeStandalone {
		s.reconcileAbsentTerminalRuntime(ctx, running, scope)
		return
	}
	if canResumeRunning(running) {
		s.logger.Info("preserving executor record for resumable failed session",
			zap.String("session_id", sessionID),
			zap.String("task_id", session.TaskID))
	} else {
		s.logger.Info("stopping failed session runtime before cleaning up executor record",
			zap.String("session_id", sessionID),
			zap.String("task_id", session.TaskID))
		if !s.stopRuntimeForStartupCleanup(ctx, running, "startup failed session cleanup", report, scope) {
			return
		}
		// Prune only subject to the resume-safety invariant (a lingering
		// resume_token is repaired in place rather than deleted).
		s.pruneOrRepairExecutorRow(ctx, running, models.TaskSessionStateFailed)
	}
}

func (s *Service) ensureFailedTaskReviewOnStartup(ctx context.Context, session *models.TaskSession) {
	if session == nil || session.TaskID == "" {
		return
	}
	// If session failed, ensure task is in REVIEW state (not stuck IN_PROGRESS).
	task, taskErr := s.repo.GetTask(ctx, session.TaskID)
	if taskErr != nil || task == nil || task.State != v1.TaskStateInProgress || taskArchived(task) {
		return
	}
	s.logger.Info("fixing task state: session failed but task still IN_PROGRESS",
		zap.String("task_id", session.TaskID), zap.String("session_id", session.ID))
	// UpdateTaskStateIfCurrentIn (not the unconditional UpdateTaskState) so the
	// write is atomic against archived_at; see the matching comment above.
	if _, updateErr := s.taskRepo.UpdateTaskStateIfCurrentIn(ctx, session.TaskID, v1.TaskStateReview, []v1.TaskState{v1.TaskStateInProgress}); updateErr != nil {
		s.logger.Warn("failed to update task state to REVIEW",
			zap.String("task_id", session.TaskID), zap.Error(updateErr))
	}
}

// stopRuntimeForStartupCleanup stops a session's still-registered runtime handle
// during startup reconciliation and reports whether the caller may proceed to
// prune/repair the executor row. It mirrors handleMissingSessionOnStartup's
// classification so terminal and non-resumable-failed reconciliation stop
// leaking stale rows: a not-found stop for a confirmed-dead LOCAL runtime means
// the runtime is already gone and cleanup proceeds; any other error
// (alive/unknown/remote row, or a non-not-found failure) preserves the row for a
// later attempt. A row with no stoppable handle proceeds only when its local
// process liveness is confirmed dead; alive and Unknown rows remain durable.
func (s *Service) stopRuntimeForStartupCleanup(ctx context.Context, running *models.ExecutorRunning, reason string, report *startupCleanupReport, scope interface{}) bool {
	executionID := strings.TrimSpace(running.AgentExecutionID)
	if executionID == "" || s.agentManager == nil {
		liveness := s.rowLivenessScoped(running, scope)
		decision := startupCleanupDecision{
			disposition:    startupCleanupDispositionPreserved,
			liveness:       processLivenessClass(liveness),
			stopErrorClass: "missing_stop_handle",
			expected:       true,
		}
		if liveness == models.ProcessLivenessDead {
			decision.disposition = startupCleanupDispositionAlreadyAbsent
			decision.proceed = true
			decision.expected = false
		}
		if !decision.proceed {
			report.recordExpected(running, decision)
			s.logger.Debug("session runtime has no stoppable handle; preserving executor record",
				append(startupCleanupFields(running, decision), zap.String("reason", reason))...)
			return false
		}
		s.logger.Info("session runtime is confirmed dead without a stop handle; proceeding to prune/repair",
			append(startupCleanupFields(running, decision), zap.String("reason", reason))...)
		return true
	}
	err := s.agentManager.StopAgentWithReason(ctx, executionID, reason, true)
	if err == nil {
		return true
	}
	decision := classifyStartupCleanup(err, s.rowLivenessScoped(running, scope))
	if !decision.proceed {
		fields := append(startupCleanupFields(running, decision), zap.String("reason", reason))
		if decision.expected {
			report.recordExpected(running, decision)
			s.logger.Debug("failed to stop session runtime during startup cleanup; preserving executor record", fields...)
		} else {
			s.logger.Warn("failed to stop session runtime during startup cleanup; preserving executor record", fields...)
		}
		return false
	}
	s.logger.Info("session runtime already gone (confirmed dead) during startup cleanup; proceeding to prune/repair",
		append(startupCleanupFields(running, decision), zap.String("reason", reason))...)
	return true
}

func canResumeRunning(running *models.ExecutorRunning) bool {
	if running == nil || running.ResumeToken == "" {
		return false
	}
	if running.Resumable {
		return true
	}
	return models.IsAlwaysResumableRuntime(running.Runtime)
}

const launchFailurePRLookupTimeout = time.Second

type failedSessionMetadataClaimer interface {
	SetSessionMetadataKeyIfAbsentIfState(
		ctx context.Context,
		sessionID, key string,
		value interface{},
		expectedState models.TaskSessionState,
	) (bool, error)
}

type failedSessionMetadataClaimReleaser interface {
	RemoveSessionMetadataKeyIfState(
		ctx context.Context,
		sessionID, key string,
		expectedState models.TaskSessionState,
	) (bool, error)
}

func taskRepositoryPRNumber(metadata map[string]interface{}) int {
	if metadata == nil {
		return 0
	}
	switch value := metadata["pr_number"].(type) {
	case int:
		return value
	case int64:
		return int(value)
	case float64:
		if value > 0 && value == float64(int(value)) {
			return int(value)
		}
	}
	return 0
}

// IsRunning returns true if the service is running
func (s *Service) IsRunning() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.running
}

// GetStatus returns the orchestrator status
func (s *Service) GetStatus() *Status {
	s.mu.RLock()
	running := s.running
	startedAt := s.startedAt
	s.mu.RUnlock()

	queueStatus := s.scheduler.GetQueueStatus()

	var uptimeSeconds int64
	if running {
		uptimeSeconds = int64(time.Since(startedAt).Seconds())
	}

	return &Status{
		Running:        running,
		ActiveAgents:   queueStatus.ActiveExecutions,
		QueuedTasks:    queueStatus.QueuedTasks,
		TotalProcessed: queueStatus.TotalProcessed,
		TotalFailed:    queueStatus.TotalFailed,
		UptimeSeconds:  uptimeSeconds,
		LastHeartbeat:  time.Now(),
	}
}

// GetMessageQueue returns the message queue service
// SetProjectQueueConsumedRecorder records persisted consumption of queued
// project reports and questions for durable delivery reconciliation.
func (s *Service) SetProjectQueueConsumedRecorder(recorder func(context.Context, string, string)) {
	s.projectQueueConsumedRecorder = recorder
}

func (s *Service) GetMessageQueue() *messagequeue.Service {
	return s.messageQueue
}

type sessionPromptAdmissionContextKey struct{}

func (s *Service) withSessionPromptAdmission(
	ctx context.Context,
	sessionID string,
	fn func(context.Context) error,
) error {
	if fn == nil {
		return errors.New("session prompt admission callback is nil")
	}
	if sessionID != "" {
		if heldSessionID, _ := ctx.Value(sessionPromptAdmissionContextKey{}).(string); heldSessionID == sessionID {
			return fn(ctx)
		}
	}
	if s.messageQueue == nil {
		return fn(ctx)
	}
	return s.messageQueue.WithPromptAdmission(ctx, sessionID, func(admittedCtx context.Context) error {
		return fn(context.WithValue(admittedCtx, sessionPromptAdmissionContextKey{}, sessionID))
	})
}

// WithInitialTaskBriefAdmission serializes the first-candidate commit with a
// losing contender's queue admission. The callback must commit synchronously;
// its caller marks the selected first prompt before this admission lock is
// released.
func (s *Service) WithInitialTaskBriefAdmission(
	ctx context.Context,
	sessionID string,
	fn func(context.Context) error,
) error {
	return s.withSessionPromptAdmission(ctx, sessionID, fn)
}

// MarkInitialTaskBriefDispatchPending records the selected first prompt while
// its dispatch is in flight. Call it inside WithInitialTaskBriefAdmission so a
// queued contender cannot observe a committed winner without its owner marker.
func (s *Service) MarkInitialTaskBriefDispatchPending(sessionID string) {
	if sessionID != "" {
		s.initialTaskBriefDispatches.Store(sessionID, struct{}{})
	}
}

// CompleteInitialTaskBriefDispatch releases first-boundary ownership and
// retries the queue drain. Queue admission shares the lock so either a
// contender observes this owner or this completion sees its queued entry.
func (s *Service) CompleteInitialTaskBriefDispatch(ctx context.Context, taskID, sessionID string) {
	if sessionID == "" {
		return
	}
	completionCtx := context.WithoutCancel(ctx)
	if err := s.withSessionPromptAdmission(completionCtx, sessionID, func(context.Context) error {
		s.initialTaskBriefDispatches.Delete(sessionID)
		return nil
	}); err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to release initial task brief dispatch ownership",
				zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(err))
		}
		return
	}
	s.tryFastPathDrainAfterEnqueue(completionCtx, taskID, sessionID)
}

func (s *Service) isInitialTaskBriefDispatchPending(sessionID string) bool {
	if sessionID == "" {
		return false
	}
	_, pending := s.initialTaskBriefDispatches.Load(sessionID)
	return pending
}

// InitialTaskBriefDispatchPending reports whether the accepted first prompt
// still owns the session's first dispatch boundary. Queued dispatch ownership
// is tracked separately so it does not block prompts after that first boundary.
func (s *Service) InitialTaskBriefDispatchPending(sessionID string) bool {
	return s.isInitialTaskBriefDispatchPending(sessionID)
}

// QueueUserPrompt persists a prompt that must wait for workflow WIP admission.
// The user message row is already written by the WebSocket handler, so the
// queue marker prevents the drain path from creating a duplicate row.
func (s *Service) QueueUserPrompt(
	ctx context.Context,
	taskID, sessionID, prompt, model string,
	planMode bool,
	attachments []v1.MessageAttachment,
	metadata map[string]interface{},
	userMessageRecorded bool,
) error {
	_, err := s.QueueUserPromptWithReceipt(ctx, taskID, sessionID, prompt, model, planMode, attachments, metadata, userMessageRecorded)
	return err
}

// QueueComposerPrompt persists a composer user prompt that must wait in the
// queue and ends the Stop effects observed when the request arrived.
func (s *Service) QueueComposerPrompt(
	ctx context.Context,
	taskID, sessionID, prompt, model string,
	planMode bool,
	attachments []v1.MessageAttachment,
	metadata map[string]interface{},
	userMessageRecorded bool,
	resume UserQueueResume,
) error {
	_, err := s.queueUserPromptWithReceipt(
		ctx, taskID, sessionID, prompt, model, planMode, attachments, metadata, userMessageRecorded, resume,
	)
	return err
}

// QueueUserPromptWithReceipt retains the accepted queue identity under the
// existing workflow admission and fast-path dispatch rules.
func (s *Service) QueueUserPromptWithReceipt(
	ctx context.Context,
	taskID, sessionID, prompt, model string,
	planMode bool,
	attachments []v1.MessageAttachment,
	metadata map[string]interface{},
	userMessageRecorded bool,
) (string, error) {
	return s.queueUserPromptWithReceipt(
		ctx, taskID, sessionID, prompt, model, planMode, attachments, metadata, userMessageRecorded, UserQueueResume{},
	)
}

func (s *Service) queueUserPromptWithReceipt(
	ctx context.Context,
	taskID, sessionID, prompt, model string,
	planMode bool,
	attachments []v1.MessageAttachment,
	metadata map[string]interface{},
	userMessageRecorded bool,
	resume UserQueueResume,
) (string, error) {
	if s.messageQueue == nil {
		return "", errors.New("message queue is not configured")
	}
	queueMetadata := make(map[string]interface{}, len(metadata)+1)
	for key, value := range metadata {
		queueMetadata[key] = value
	}
	if err := retainBuiltinIntent(ctx, taskID, sessionID, queueMetadata); err != nil {
		return "", err
	}
	if userMessageRecorded {
		queueMetadata[metaKeyUserMessageRecorded] = true
	}
	deferInitialBriefDrain := false
	queuedEntryID := ""
	releaseLowDiskAdmission := s.acquireLowDiskResumeAdmissionLock(sessionID)
	if err := s.withSessionPromptAdmission(ctx, sessionID, func(admittedCtx context.Context) error {
		session, err := s.repo.GetTaskSession(admittedCtx, sessionID)
		if err != nil {
			return fmt.Errorf("load session before queueing user prompt: %w", err)
		}
		if session == nil || isTerminalSessionState(session.State) {
			return ErrSessionNotPromptable
		}
		queued, err := s.messageQueue.QueueMessageWithMetadata(
			messagequeue.WithResumeStopID(admittedCtx, resume.StopID),
			sessionID,
			taskID,
			prompt,
			model,
			messagequeue.QueuedByUser,
			planMode,
			toQueuedAttachments(attachments),
			queueMetadata,
		)
		if err != nil {
			return fmt.Errorf("queue user prompt: %w", err)
		}
		queuedEntryID = queued.ID
		deferInitialBriefDrain = s.isInitialTaskBriefDispatchPending(sessionID)
		return nil
	}); err != nil {
		releaseLowDiskAdmission()
		return "", err
	}
	s.clearLowDiskResumeRecord(ctx, sessionID)
	releaseLowDiskAdmission()
	s.FinishUserQueueAdmission(ctx, sessionID, resume)
	s.publishQueueStatusEvent(ctx, sessionID)
	if deferInitialBriefDrain {
		// A later first-message contender is already durably queued. Let the
		// admitted candidate finish its first dispatch. Its turn-tail drain or
		// CompleteInitialTaskBriefDispatch will deliver this entry in FIFO order.
		return queuedEntryID, nil
	}

	// T2: enqueue-side fast-path drain. The user's WIP wait is a
	// first-class contract (the dispatcher gates on
	// ProcessOnTurnStart's Queued=true return value). Promoting a queued
	// prompt to dispatch while the task is still in WIP-wait would
	// bypass the admission path; the existing 4 drain triggers
	// (agent.ready / agent.boot_ready / processOnEnter / promptTask
	// tail) lack this guard too — T2 is defense-in-depth, matching the
	// queueFull-bound pattern rather than introducing a new escape.
	// Three SQL reads per enqueue (clarification guard, session, and task)
	// is small and acceptable for the user-message volume; the load-path hot
	// loop is already gated by the guarded clarification check and
	// isCancelInFlight / isQueuedDispatchInFlight
	// in-flight checks (cheaper than the DB read).
	s.tryFastPathDrainAfterEnqueue(ctx, taskID, sessionID)
	return queuedEntryID, nil
}

// MaxQueuedPromptsPerSession exposes the active queue capacity to transaction
// owners that persist a user message and its deferred delivery atomically.
func (s *Service) MaxQueuedPromptsPerSession() int {
	if s.messageQueue == nil {
		return 0
	}
	return s.messageQueue.MaxPerSession()
}

// NotifyQueuedUserPrompt publishes and opportunistically drains a queue row
// that another repository committed atomically with its user-message record.
func (s *Service) NotifyQueuedUserPrompt(ctx context.Context, taskID, sessionID string) {
	releaseLowDiskAdmission := s.acquireLowDiskResumeAdmissionLock(sessionID)
	s.clearLowDiskResumeRecord(ctx, sessionID)
	releaseLowDiskAdmission()
	s.publishQueueStatusEvent(ctx, sessionID)
	if s.isInitialTaskBriefDispatchPending(sessionID) || s.isQueuedDispatchInFlight(sessionID) {
		return
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err == nil && session != nil && session.State == models.TaskSessionStateCreated {
		// Starting a CREATED session consumes a new slot. Register the accepted
		// head for bounded startup instead of observing capacity and racing
		// another start; the sweep acquires the actual ticket. The exported
		// registration keeps a fallback wait when identity resolution is
		// transiently unavailable.
		s.RegisterMessageCapacityWait(ctx, taskID, sessionID, "")
		s.signalCeilingSweep()
		return
	}
	s.tryFastPathDrainAfterEnqueue(ctx, taskID, sessionID)
}

// tryFastPathDrainAfterEnqueue is the T2 fast-path drain. After QueueUserPrompt
// has admitted a user message into the session's queue, this method
// decides whether the message is safe to dispatch right now. The
// decision is gated by a sequence of cheap-to-expensive checks in
// increasing cost order:
//
//  1. messageQueue is non-nil (cheap pointer check).
//  2. isCancelInFlight / isQueuedDispatchInFlight
//     are false (in-memory atomic loads). These guard the next drain
//     from racing an in-flight sibling. False negatives are safe: the
//     next turn-end re-evaluates.
//  3. drainQueuedMessageForPromptableSessionWithTaskAdmission reloads the
//     task after acquiring the guard and immediately before reservation. A
//     task waiting in the WIP admission queue (QueuedForStepID != "" &&
//     !WIPAdmitted) remains parked.
//
// The first failure aborts the fast-path
// drain silently. Failures leave the queued message in place for the
// next turn-end drain — they never block user input.
//
// The guarded helper rechecks clarification ownership, session promptability,
// and task admission immediately before reservation. The four pre-existing
// drain triggers (agent.ready, agent.boot_ready, processOnEnter, promptTask
// tail) also lack a WIP check — T2 is defense-in-depth that matches the
// existing admission pattern at the queue boundary, rather than introducing a
// different escape path inside the dispatch lifecycle.
func (s *Service) tryFastPathDrainAfterEnqueue(ctx context.Context, taskID, sessionID string) {
	s.tryQueueAdmissionReadiness(ctx, taskID, sessionID, nil)
}

// CheckQueueAdmissionReadiness rechecks automatic dispatch after a WebSocket
// queue entry is admitted. It keeps the captured session incarnation so a
// readiness event for a replaced session cannot dispatch the entry elsewhere.
// A failed or deferred check leaves the durable entry for the existing lifecycle
// triggers; queue admission itself has already succeeded.
func (s *Service) CheckQueueAdmissionReadiness(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
) {
	if identity.TaskID == "" || identity.SessionID == "" || identity.SessionIncarnationID == "" {
		return
	}
	s.tryQueueAdmissionReadiness(ctx, identity.TaskID, identity.SessionID, &identity)
}

func (s *Service) tryQueueAdmissionReadiness(
	ctx context.Context,
	taskID, sessionID string,
	identity *messagequeue.QueueSessionIdentity,
) {
	if s.messageQueue == nil {
		return
	}
	if s.isInitialTaskBriefDispatchPending(sessionID) {
		return
	}
	if s.isCancelInFlight(sessionID) || s.isQueuedDispatchInFlight(sessionID) {
		return
	}
	const maxTaskAdmissionReadAttempts = 2
	for attempt := 0; attempt < maxTaskAdmissionReadAttempts; attempt++ {
		outcome := s.drainQueuedMessageForPromptableSessionWithTaskAdmissionAndIdentity(
			ctx, taskID, sessionID, identity,
		)
		if outcome != queueDrainTaskAdmissionReadFailed {
			return
		}
		if attempt+1 == maxTaskAdmissionReadAttempts {
			s.logger.Warn("queue fast-path deferred after repeated task admission reads failed",
				zap.String("task_id", taskID), zap.String("session_id", sessionID))
			return
		}
	}
}

// GetEventBus returns the event bus
func (s *Service) GetEventBus() bus.EventBus {
	return s.eventBus
}
