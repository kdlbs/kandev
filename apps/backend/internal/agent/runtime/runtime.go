// Package runtime is the single seam between higher-level coordinators
// (the workflow engine, cron-driven trigger handlers, the orchestrator
// for user-initiated kanban launches) and the agent execution layer
// (lifecycle manager, executor backends, agentctl client).
//
// The runtime knows nothing about tasks, workflows, or office stages.
// It launches agents, resumes them with prompts, stops them, and exposes
// execution state. Anything task-shaped lives a layer above.
//
// Phase 1 of task-model-unification (ADR 0004) introduces this package.
// Sub-packages — `lifecycle` and `agentctl` — are the moved implementations.
// The `Runtime` interface here is the only surface external callers should
// reach for once migration completes; existing callers continue to use the
// sub-packages directly until later phases route them through this seam.
package runtime

import (
	"context"
	"errors"
	"time"

	client "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/llmproxy"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// These aliases keep higher-level callers on the runtime seam while the
// lifecycle package remains the implementation owner of the wire contracts.
type ExecutionOwnerKind = lifecycle.ExecutionOwnerKind
type ExecutionOwner = lifecycle.ExecutionOwner
type OwnerAdmission = lifecycle.OwnerAdmission
type LaunchRequest = lifecycle.LaunchRequest
type AgentStreamEventPayload = lifecycle.AgentStreamEventPayload
type AgentStreamEventData = lifecycle.AgentStreamEventData

// CapturedResourceCircuitKey reads the immutable resource of an execution;
// it never reconstructs identity from current profile settings.
func CapturedResourceCircuitKey(metadata map[string]interface{}, executionID, profileID string) string {
	return lifecycle.CapturedResourceCircuitKey(metadata, executionID, profileID)
}

type AgentExecution = lifecycle.AgentExecution
type CachedModeState = lifecycle.CachedModeState
type CachedModelState = lifecycle.CachedModelState
type SessionConfigurationResult = lifecycle.SessionConfigurationResult
type IdleSuspensionIdentity = lifecycle.IdleSuspensionIdentity
type DeliveryRecordEvidenceRequest = lifecycle.DeliveryRecordEvidenceRequest
type DeliveryRecordEvidence = lifecycle.DeliveryRecordEvidence
type DeliveryRecordSubmissionRequest = lifecycle.DeliveryRecordSubmissionRequest
type DeliveryRecordSubmission = lifecycle.DeliveryRecordSubmission
type RetainedPromptFailureError = lifecycle.RetainedPromptFailureError
type RequestNotSentError = client.RequestNotSentError
type RemoteRecoverySnapshot = lifecycle.RemoteRecoverySnapshot
type RemoteRecoveryProgress = lifecycle.RemoteRecoveryProgress
type RemoteRecoveryForegroundResult = lifecycle.RemoteRecoveryForegroundResult
type WorkspaceRecoveryProjectionError = lifecycle.WorkspaceRecoveryProjectionError
type WorkspaceInfo = lifecycle.WorkspaceInfo
type BackgroundWorkloadProbeResult = client.ProbeResult
type TurnChangeCheckout = lifecycle.TurnChangeCheckout
type TurnChangeAdmission = lifecycle.TurnChangeAdmission
type TurnChangeTerminal = lifecycle.TurnChangeTerminal
type TurnChangeCheckpointClient = lifecycle.TurnChangeCheckpointClient
type TurnChangeCaptureHandler = lifecycle.TurnChangeCaptureHandler
type TurnChangeSummaryProcessor = lifecycle.TurnChangeSummaryProcessor
type TurnChangeSummaryPublisher = lifecycle.TurnChangeSummaryPublisher
type RuntimeStorageObservation = lifecycle.RuntimeStorageObservation

// Environment setup contracts cross the runtime boundary through these aliases.
type AgentProfileCheckResult = lifecycle.AgentProfileCheckResult
type PrepareStep = lifecycle.PrepareStep
type PrepareStepStatus = lifecycle.PrepareStepStatus
type PrepareProgressEventPayload = lifecycle.PrepareProgressEventPayload
type PrepareCompletedEventPayload = lifecycle.PrepareCompletedEventPayload
type EnvironmentSetupLaunch = lifecycle.EnvironmentSetupLaunch
type EnvironmentSetupRepositoryLaunch = lifecycle.EnvironmentSetupRepositoryLaunch
type EnvironmentSetupSecretBindingLaunch = lifecycle.EnvironmentSetupSecretBindingLaunch

// AgentProfileChecker exposes the runtime check used by executor settings.
type AgentProfileChecker interface {
	CheckAgentProfile(ctx context.Context, sessionID, profileID string) (*AgentProfileCheckResult, error)
}

const (
	PrepareStepPending   = lifecycle.PrepareStepPending
	PrepareStepRunning   = lifecycle.PrepareStepRunning
	PrepareStepCompleted = lifecycle.PrepareStepCompleted
	PrepareStepFailed    = lifecycle.PrepareStepFailed
	PrepareStepSkipped   = lifecycle.PrepareStepSkipped

	PrepareStepKindRemoteHelperDownload = lifecycle.PrepareStepKindRemoteHelperDownload
	PrepareStepKindWorktreeBaseRefresh  = lifecycle.PrepareStepKindWorktreeBaseRefresh

	EnvironmentSetupStepKindShared          = lifecycle.EnvironmentSetupStepKindShared
	EnvironmentSetupStepKindRepository      = lifecycle.EnvironmentSetupStepKindRepository
	EnvironmentSetupStepKindRepositoryCheck = lifecycle.EnvironmentSetupStepKindRepositoryCheck

	MetadataKeySpriteName                          = lifecycle.MetadataKeySpriteName
	MetadataKeySpritesTokenSecret                  = lifecycle.MetadataKeySpritesTokenSecret
	MetadataKeySpritesAPIToken                     = lifecycle.MetadataKeySpritesAPIToken
	MetadataKeySpritesTokenProfileFallback         = lifecycle.MetadataKeySpritesTokenProfileFallback
	MetadataKeySpritesTokenProfileFallbackSecret   = lifecycle.MetadataKeySpritesTokenProfileFallbackSecret
	MetadataKeySpritesTokenProfileFallbackAPIToken = lifecycle.MetadataKeySpritesTokenProfileFallbackAPIToken
)

const (
	RuntimeStorageStateNormal  = lifecycle.RuntimeStorageStateNormal
	RuntimeStorageStateWarning = lifecycle.RuntimeStorageStateWarning
)

const (
	BackgroundWorkloadProbeResultLive    = client.ProbeResultLive
	BackgroundWorkloadProbeResultSettled = client.ProbeResultSettled
	BackgroundWorkloadProbeResultUnknown = client.ProbeResultUnknown
)

// MetadataKeyTaskEnvironmentID identifies the environment bound to an executor runtime.
const MetadataKeyTaskEnvironmentID = lifecycle.MetadataKeyTaskEnvironmentID

// Durable retention metadata keys are exposed through this seam so higher
// layers can project the saved owner without importing the lifecycle package.
const (
	MetadataKeyDurableJournalPath             = lifecycle.MetadataKeyDurableJournalPath
	MetadataKeyDurableJournalOwnerID          = lifecycle.MetadataKeyDurableJournalOwnerID
	MetadataKeyDeliveryStreamID               = lifecycle.MetadataKeyDeliveryStreamID
	MetadataKeyDeliveryIncarnationID          = lifecycle.MetadataKeyDeliveryIncarnationID
	MetadataKeyDeliveryHarnessGeneration      = lifecycle.MetadataKeyDeliveryHarnessGeneration
	MetadataKeyDeliveryRetention              = lifecycle.MetadataKeyDeliveryRetention
	MetadataKeyOfflineBudgetMinutes           = lifecycle.MetadataKeyOfflineBudgetMinutes
	MetadataKeyKubernetesWorkspaceMode        = lifecycle.MetadataKeyKubernetesWorkspaceMode
	MetadataKeyKubernetesRuntimeWorkspaceMode = lifecycle.MetadataKeyKubernetesRuntimeWorkspaceMode
	MetadataKeyPluginExecutor                 = lifecycle.MetadataKeyPluginExecutor

	DeliveryRetentionJournaled = lifecycle.DeliveryRetentionJournaled
	DeliveryRetentionLimited   = lifecycle.DeliveryRetentionLimited
	DeliveryRetentionUnknown   = lifecycle.DeliveryRetentionUnknown
)

// OfflineCancellationSupported reports whether the recorded owner has durable
// dispatch tracking that permits automatic turn cancellation.
func OfflineCancellationSupported(metadata map[string]interface{}) bool {
	return lifecycle.OfflineCancellationSupported(metadata)
}

type CursorMCPAuthenticationSpec = lifecycle.CursorMCPAuthenticationSpec
type CursorMCPRetryResult = lifecycle.CursorMCPRetryResult

// ErrNoExecutionForSession reports that a session has no live execution.
var (
	ErrNoExecutionForSession              = lifecycle.ErrNoExecutionForSession
	ErrCursorMCPAuthenticationUnsupported = lifecycle.ErrCursorMCPAuthenticationUnsupported
	ErrCursorMCPRecoverySessionBusy       = lifecycle.ErrCursorMCPRecoverySessionBusy
	ErrCursorMCPRecoveryUnavailable       = lifecycle.ErrCursorMCPRecoveryUnavailable
	ErrDeliveryRecordEvidenceTruncated    = lifecycle.ErrDeliveryRecordEvidenceTruncated
	ErrDeliveryRecordEvidenceAmbiguous    = lifecycle.ErrDeliveryRecordEvidenceAmbiguous
	ErrDeliveryRecordEvidenceStale        = lifecycle.ErrDeliveryRecordEvidenceStale
	ErrDeliveryRecordEvidenceConflict     = lifecycle.ErrDeliveryRecordEvidenceConflict
	ErrDeliveryRecordEvidenceUnsupported  = lifecycle.ErrDeliveryRecordEvidenceUnsupported
)

// SessionExecutionControl is the runtime seam for looking up an execution by
// session and applying a provider-supported session mode.
type SessionExecutionControl interface {
	GetExecutionBySessionID(sessionID string) (*AgentExecution, bool)
	GetModeStateForSession(sessionID string) *CachedModeState
	SetSessionMode(ctx context.Context, executionID, acpSessionID, modeID string) error
}

const (
	ExecutionOwnerTask = lifecycle.ExecutionOwnerTask
	ExecutionOwnerRun  = lifecycle.ExecutionOwnerRun
)

// Runtime is the public surface for launching, resuming, stopping, and
// observing agent executions.
//
// Implementations must be safe for concurrent use.
type Runtime interface {
	// Launch starts a new agent execution against the supplied spec and
	// returns a reference to the execution.
	Launch(ctx context.Context, spec LaunchSpec) (ExecutionRef, error)

	// Start prepares the process for a newly launched execution and delivers
	// the initial prompt exactly once through the lifecycle startup seam.
	Start(ctx context.Context, spec LaunchSpec) (ExecutionRef, error)

	// StartExecution starts a previously registered execution. Callers that
	// need to persist the execution identity before process startup use this
	// split launch/start boundary.
	StartExecution(ctx context.Context, executionID string) error

	// Resume sends a follow-up prompt to an existing execution.
	Resume(ctx context.Context, executionID string, prompt string) error

	// InspectDeliveryRecordEvidence returns bounded retained delivery metadata
	// for one SQL-owned session generation without prompting or mutating it.
	InspectDeliveryRecordEvidence(ctx context.Context, request DeliveryRecordEvidenceRequest) (*DeliveryRecordEvidence, error)

	// ReadDeliveryRecordSubmission fetches one uniquely selected immutable
	// payload through the backend-only runtime boundary.
	ReadDeliveryRecordSubmission(ctx context.Context, request DeliveryRecordSubmissionRequest) (*DeliveryRecordSubmission, error)

	// Stop terminates an execution and records the supplied reason.
	Stop(ctx context.Context, executionID string, reason string) error

	// SuspendIdle stops one settled task execution while preserving its
	// durable conversation identity for the policy-driven resume path.
	SuspendIdle(ctx context.Context, identity IdleSuspensionIdentity) error

	// GetExecution returns a snapshot view of an execution by ID.
	GetExecution(ctx context.Context, executionID string) (*Execution, error)

	// SubscribeEvents returns a channel of stream events for an
	// execution. The channel closes when the supplied context is cancelled
	// or the execution finishes.
	SubscribeEvents(ctx context.Context, executionID string) (<-chan Event, error)

	// SetMcpMode swaps the MCP tool mode for a running execution.
	SetMcpMode(ctx context.Context, executionID string, mode string) error

	// ExecuteBackgroundWorkAction executes an action on a background workload in the running execution.
	ExecuteBackgroundWorkAction(ctx context.Context, executionID string, req streams.BackgroundWorkActionRequest) (streams.BackgroundWorkActionResponse, error)

	// ResolveRunPermission selects one offered option on a pending permission
	// request of a run-owned execution.
	ResolveRunPermission(ctx context.Context, executionID, requestID, pendingID, optionID string) error

	// CancelRunPermission cancels a pending permission request of a run-owned
	// execution.
	CancelRunPermission(ctx context.Context, executionID, requestID, pendingID string) error
}

// LaunchSpec carries everything the runtime needs to start an agent.
//
// The minimum useful surface: profile, executor, workspace, prompt, prior
// ACP session id (for resume), MCP mode, plus a freeform metadata map.
// Richer launch parameters (worktree configuration, multi-repo specs,
// attachments, executor config) flow through `Metadata["launch_request"]`
// as a `*lifecycle.LaunchRequest` until later phases canonicalise them
// onto LaunchSpec directly.
type LaunchSpec struct {
	// Owner and OwnerAdmission are optional for legacy task launches. Run-owned
	// Office launches must provide both so admission remains strict.
	Owner          lifecycle.ExecutionOwner
	OwnerAdmission OwnerAdmission

	// AgentProfileID identifies the agent profile to run (e.g. "claude-acp-default").
	AgentProfileID string

	// ExecutorID identifies the executor backend to dispatch on
	// (e.g. "local_pc", "local_docker", "sprites").
	ExecutorID string

	// Workspace describes the workspace the agent operates in.
	Workspace WorkspaceRef

	// Prompt is the initial prompt sent on session start.
	Prompt string

	// PriorACPSession is the ACP session id to resume, if any.
	PriorACPSession string

	// McpMode selects the MCP tool surface ("task", "config", or "office").
	McpMode string

	// LLMProxy is a trusted, opt-in Mechanism A intent. Nil keeps the
	// existing credential delivery policy.
	LLMProxy *llmproxy.Intent

	// Metadata carries integration-specific fields. Phase 1 supports
	// the key "launch_request" with value `*lifecycle.LaunchRequest` to
	// pass through fields not yet on LaunchSpec.
	Metadata map[string]any
}

// WorkspaceRef identifies the workspace and (optionally) the worktree
// the agent should operate in.
type WorkspaceRef struct {
	// Path is the host path to the workspace (or worktree root).
	Path string
	// RepositoryID, when non-empty, identifies the repository this workspace belongs to.
	RepositoryID string
	// IsEphemeral marks workspaces that may receive a fallback directory
	// when no repository is configured.
	IsEphemeral bool
}

// ExecutionRef is a lightweight handle to a launched execution.
type ExecutionRef struct {
	// ID is the runtime-assigned execution id.
	ID string
	// SessionID is the task session this execution belongs to (if any).
	SessionID string
	// AgentctlURL is the host:port the agentctl HTTP server is reachable on.
	AgentctlURL string
	// StartedAt is when the runtime registered the execution.
	StartedAt time.Time
}

// Execution is a snapshot view of a running execution.
type Execution struct {
	ID             string
	SessionID      string
	TaskID         string
	AgentProfileID string
	WorkspacePath  string
	AgentctlURL    string // base URL of the agentctl HTTP server (empty when not yet wired)
	Status         v1.AgentStatus
	StartedAt      time.Time
	FinishedAt     *time.Time
	ExitCode       *int
	ErrorMessage   string
	ACPSessionID   string
	Owner          lifecycle.ExecutionOwner
	Metadata       map[string]interface{}
}

// Event is the protocol-agnostic event shape produced by an agent
// process. Re-exported from the agentctl streams types for ergonomics:
// callers don't need to import a sibling package for a tiny struct.
type Event = streams.AgentEvent

// ErrNotFound reports that an execution lookup or stop found no live runtime.
var ErrNotFound = errors.New("runtime: execution not found")

// ErrUnsupported is returned by methods that have not yet been wired up
// in the current implementation. Phase 1 leaves SubscribeEvents
// best-effort because the lifecycle manager publishes events via the
// global event bus rather than per-execution channels; callers that
// want raw streams should still use the agentctl client today.
var ErrUnsupported = errors.New("runtime: operation not supported")

// Backend is the lower-level dependency the default Runtime delegates to.
// Defining it as an interface lets tests substitute a fake without
// constructing a full lifecycle Manager.
type Backend interface {
	Launch(ctx context.Context, req *lifecycle.LaunchRequest) (*lifecycle.AgentExecution, error)
	StartAgentProcess(ctx context.Context, executionID string) error
	PromptAgent(ctx context.Context, executionID string, prompt string, attachments []v1.MessageAttachment, dispatchOnly bool) (*lifecycle.PromptResult, error)
	StopAgentWithReason(ctx context.Context, executionID string, reason string, force bool) error
	GetExecution(executionID string) (*lifecycle.AgentExecution, bool)
	SetMcpMode(ctx context.Context, executionID string, mode string) error
	ExecuteBackgroundWorkAction(ctx context.Context, executionID string, req streams.BackgroundWorkActionRequest) (streams.BackgroundWorkActionResponse, error)
}

// Compile-time check: the lifecycle Manager satisfies Backend.
var _ Backend = (*lifecycle.Manager)(nil)

// RunOwnerRecovery reconciles durable run inventory before Office retries work.
// Implemented by the shared lifecycle backend; uncertain liveness is an error.
type RunOwnerRecovery interface {
	StopRunOwnerForRecovery(context.Context, ExecutionOwner) error
}

// TurnChangeCaptureHandlerBinder installs the task-owned turn-change adapter
// without exposing lifecycle implementation types to higher-level packages.
type TurnChangeCaptureHandlerBinder interface {
	SetTurnChangeCaptureHandler(TurnChangeCaptureHandler)
}

// InstallTurnChangeCaptureHandler binds turn-change capture through the public
// runtime seam.
func InstallTurnChangeCaptureHandler(binder TurnChangeCaptureHandlerBinder, handler TurnChangeCaptureHandler) {
	binder.SetTurnChangeCaptureHandler(handler)
}

// ErrDeliveryJournalDamaged marks a launch refused because the session's
// delivery journal content is damaged.
var ErrDeliveryJournalDamaged = client.ErrDeliveryJournalDamaged
