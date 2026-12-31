// Package lifecycle provides event payload types for agent lifecycle events.
package lifecycle

import (
	"encoding/json"
	"github.com/kandev/kandev/internal/common/processidentity"
	"time"

	"github.com/kandev/kandev/internal/agent/mcpconfig"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/repoclone"
	"github.com/kandev/kandev/internal/task/models"
)

// AgentEventPayload is the payload for agent lifecycle events (started, stopped, ready, completed, failed).
type AgentEventPayload struct {
	AgentExecutionID           string                              `json:"agent_execution_id"`
	AttemptID                  string                              `json:"attempt_id,omitempty"`
	OwnerKind                  ExecutionOwnerKind                  `json:"owner_kind,omitempty"`
	WorkspaceID                string                              `json:"workspace_id,omitempty"`
	RunID                      string                              `json:"run_id,omitempty"`
	RunSessionID               string                              `json:"run_session_id,omitempty"`
	RunAttempt                 int                                 `json:"run_attempt,omitempty"`
	TaskID                     string                              `json:"task_id"`
	SessionID                  string                              `json:"session_id,omitempty"`
	TaskEnvironmentID          string                              `json:"task_environment_id,omitempty"`
	TurnID                     string                              `json:"turn_id,omitempty"`
	ConfigurationCommandResult *streams.ConfigurationCommandResult `json:"configuration_result,omitempty"`
	DeliveryStreamID           string                              `json:"delivery_stream_id,omitempty"`
	DeliveryIncarnationID      string                              `json:"delivery_incarnation_id,omitempty"`
	DeliveryHarnessGeneration  uint64                              `json:"delivery_harness_generation,omitempty"`
	DeliverySequence           uint64                              `json:"delivery_sequence,omitempty"`
	DeliverySubmissionID       string                              `json:"delivery_submission_id,omitempty"`
	DeliveryOutcome            string                              `json:"delivery_outcome,omitempty"`
	// EventTime is the production time of a stream terminal, serialized for
	// the watcher round-trip and omitted when zero.
	EventTime                time.Time                        `json:"event_time,omitzero"`
	AgentID                  string                           `json:"agent_id,omitempty"`
	AgentProfileID           string                           `json:"agent_profile_id"`
	ExecutionProfileID       string                           `json:"execution_profile_id,omitempty"`
	ResourceCircuitKey       string                           `json:"resource_circuit_key,omitempty"`
	ContainerID              string                           `json:"container_id,omitempty"`
	Status                   string                           `json:"status"`
	StartedAt                time.Time                        `json:"started_at"`
	FinishedAt               *time.Time                       `json:"finished_at,omitempty"`
	ErrorMessage             string                           `json:"error_message,omitempty"`
	FailureCode              string                           `json:"failure_code,omitempty"`
	FailureDetails           string                           `json:"failure_details,omitempty"`
	StartupFailureReason     string                           `json:"startup_reason,omitempty"`
	StartupFailureAttempts   int                              `json:"startup_attempts,omitempty"`
	StartupFailureNPMCode    string                           `json:"startup_npm_code,omitempty"`
	ProviderError            *streams.ProviderError           `json:"provider_error,omitempty"`
	PromptFailureDisposition streams.PromptFailureDisposition `json:"prompt_failure_disposition,omitempty"`
	// ReplyDisposition is transport-normalized terminal evidence for the
	// completed prompt. It is set only on a successful ready event and is
	// bound to the same prompt generation as the turn identity.
	ReplyDisposition     streams.ReplyDisposition `json:"reply_disposition,omitempty"`
	CausingRunID         string                   `json:"causing_run_id,omitempty"`
	TerminalCausingRunID string                   `json:"terminal_causing_run_id,omitempty"`
	// SessionSettingsPolicy is a host-owned snapshot of the policy used by this
	// execution's startup. It lets delayed lifecycle callbacks retain their
	// startup provenance after the orchestrator releases the admission attempt.
	SessionSettingsPolicy     streams.SessionSettingsPolicy `json:"session_settings_policy,omitempty"`
	ExitCode                  *int                          `json:"exit_code,omitempty"`
	PromptGeneration          uint64                        `json:"prompt_generation,omitempty"`
	RecoveredAvailabilityOnly bool                          `json:"recovered_availability_only,omitempty"`
	// Prompt replay evidence is populated on terminal failure events. It is
	// captured by lifecycle before the terminal event is published so consumers
	// do not have to infer output or effects from independently subscribed
	// stream events.
	EvidenceKnown        bool                                  `json:"evidence_known,omitempty"`
	OutputObserved       bool                                  `json:"output_observed,omitempty"`
	EffectObserved       bool                                  `json:"effect_observed,omitempty"`
	ContinuationSafety   *streams.ContinuationSafetySnapshot   `json:"continuation_safety,omitempty"`
	CapacityContinuation *streams.CapacityContinuationSnapshot `json:"capacity_continuation,omitempty"`
	// ProviderDiagnosticCandidate carries the bounded text marker captured from
	// a marked diagnostic stream event. It lets a terminal failure consumer
	// correlate the diagnostic even when the stream subscription is delayed.
	ProviderDiagnosticCandidate bool   `json:"provider_diagnostic_candidate,omitempty"`
	ProviderDiagnosticText      string `json:"provider_diagnostic_text,omitempty"`

	// Terminal stamp from agentctl: set when the instance had no live backend
	// stream at commit, or when the offline budget cancelled the turn.
	DetachedAtCommit bool       `json:"detached_at_commit,omitempty"`
	CommittedAt      *time.Time `json:"committed_at,omitempty"`
	CancelCause      string     `json:"cancel_cause,omitempty"`
	CancelDecidedAt  *time.Time `json:"cancel_decided_at,omitempty"`
	// Storage is the immutable host-owned storage evidence captured at the
	// terminal failure boundary. It never contains provider prose.
	Storage *models.AgentErrorStorage `json:"storage,omitempty"`

	// NativeAsyncCompletion marks a live native idle terminal that closed an
	// asynchronous output turn rather than a dispatched prompt.
	NativeAsyncCompletion bool   `json:"native_async_completion,omitempty"`
	BackgroundActivity    string `json:"background_activity,omitempty"`
	// NativeAsyncFailure marks a live native error terminal that ended an
	// asynchronous output turn rather than a dispatched prompt. Turns that
	// contained only provider maintenance are not marked.
	NativeAsyncFailure bool `json:"native_async_failure,omitempty"`
	// MaintenanceOnlyCompletion marks a native idle terminal whose turn
	// contained only provider maintenance and must not evaluate workflow actions.
	MaintenanceOnlyCompletion bool `json:"maintenance_only_completion,omitempty"`
	// CancelledPromptEnd marks an agent that ended a prompt after its cancelled
	// outcome was settled. It closes a reopened turn without workflow evaluation.
	CancelledPromptEnd bool `json:"cancelled_prompt_end,omitempty"`
	// ScheduledTurnCompletion marks a native scheduled-run terminal that must
	// settle the conversation without evaluating workflow placement.
	ScheduledTurnCompletion bool   `json:"scheduled_turn_completion,omitempty"`
	ScheduledTurnID         string `json:"scheduled_turn_id,omitempty"`
	ScheduledTurnError      string `json:"scheduled_turn_error,omitempty"`
	ScheduledTurnReason     string `json:"scheduled_turn_reason,omitempty"`
	ScheduledTurnUncertain  bool   `json:"scheduled_turn_uncertain,omitempty"`
}

// PromptAttemptEvidence is the immutable lifecycle snapshot attached to a
// terminal failure event. Lifecycle conservatively treats any genuine turn
// content as both output and effect evidence, which fails replay closed.
type PromptAttemptEvidence struct {
	ContinuationSafety          *streams.ContinuationSafetySnapshot
	CapacityContinuation        *streams.CapacityContinuationSnapshot
	EvidenceKnown               bool
	OutputObserved              bool
	EffectObserved              bool
	ProviderDiagnosticCandidate bool
	ProviderDiagnosticText      string
}

// AgentStalledPayload describes a prompt that has stopped receiving agent events.
// The activity epoch lets the consumer reject a stale watchdog snapshot.
type AgentStalledPayload struct {
	AgentExecutionID string        `json:"agent_execution_id"`
	TaskID           string        `json:"task_id"`
	SessionID        string        `json:"session_id"`
	PromptGeneration uint64        `json:"prompt_generation"`
	ActivityEpoch    uint64        `json:"activity_epoch,omitempty"`
	LastActivityAt   time.Time     `json:"last_activity_at"`
	StalledFor       time.Duration `json:"stalled_for"`
	ToolCallID       string        `json:"tool_call_id,omitempty"`
	ToolName         string        `json:"tool_name,omitempty"`
	ToolTitle        string        `json:"tool_title,omitempty"`
	ToolStatus       string        `json:"tool_status,omitempty"`
	PromptAccepted   bool          `json:"prompt_accepted"`
	OutputObserved   bool          `json:"output_observed"`
	// NeverStarted is a compatibility alias for !OutputObserved. It does not
	// establish startup failure or authorize process teardown.
	NeverStarted bool `json:"never_started"`
}

// AgentctlEventPayload is the payload for agentctl lifecycle events (starting, ready, error).
type AgentctlEventPayload struct {
	OriginalRuntime           processidentity.Identity `json:"original_runtime,omitempty"`
	OwnerKind                 ExecutionOwnerKind       `json:"owner_kind,omitempty"`
	WorkspaceID               string                   `json:"workspace_id,omitempty"`
	RunID                     string                   `json:"run_id,omitempty"`
	RunSessionID              string                   `json:"run_session_id,omitempty"`
	RunAttempt                int                      `json:"run_attempt,omitempty"`
	TaskID                    string                   `json:"task_id"`
	SessionID                 string                   `json:"session_id"`
	TaskEnvironmentID         string                   `json:"task_environment_id,omitempty"`
	AgentExecutionID          string                   `json:"agent_execution_id"`
	AttemptID                 string                   `json:"attempt_id,omitempty"`
	ErrorMessage              string                   `json:"error_message,omitempty"`
	FailureCode               string                   `json:"failure_code,omitempty"`
	FailureDetails            string                   `json:"failure_details,omitempty"`
	StartupFailureReason      string                   `json:"startup_reason,omitempty"`
	StartupFailureAttempts    int                      `json:"startup_attempts,omitempty"`
	StartupFailureNPMCode     string                   `json:"startup_npm_code,omitempty"`
	DeliveryRecoveryPhase     string                   `json:"delivery_recovery_phase,omitempty"`
	DeliverySubmissionID      string                   `json:"delivery_submission_id,omitempty"`
	DeliveryStreamID          string                   `json:"delivery_stream_id,omitempty"`
	DeliveryIncarnationID     string                   `json:"delivery_incarnation_id,omitempty"`
	DeliveryHarnessGeneration uint64                   `json:"delivery_harness_generation,omitempty"`
	PromptGeneration          uint64                   `json:"prompt_generation,omitempty"`
	WorktreeID                string                   `json:"worktree_id,omitempty"`
	WorktreeRepositoryID      string                   `json:"worktree_repository_id,omitempty"`
	WorktreePath              string                   `json:"worktree_path,omitempty"`
	WorktreeBranch            string                   `json:"worktree_branch,omitempty"`
	// TaskWorkspacePath is the task root that contains every per-repo
	// worktree as a sibling subdir, populated when the event signals a
	// sibling worktree being added (multi-branch add_branch flow) rather
	// than the initial session ready. The frontend uses this to repoint the
	// file browser at the task root once the task becomes multi-branch.
	TaskWorkspacePath string `json:"task_workspace_path,omitempty"`
	// AgentWorkspacePath is the launched execution's confirmed working
	// directory. It stays stable when attachment promotes the task workspace
	// root, so the frontend can keep resolving repository-relative chat links
	// against the checkout the agent still runs in.
	AgentWorkspacePath string `json:"agent_workspace_path,omitempty"`
}

// ACPSessionCreatedPayload is the payload when an ACP session is created.
//
// AgentProfileID is the lifecycle execution ID, kept under its historical key
// for backward compatibility. AgentExecutionID is the same value under the
// canonical key the watcher / orchestrator uses, added so downstream code
// (resume-token CAS) can rely on a single field name across event types.
type ACPSessionCreatedPayload struct {
	TaskID                    string `json:"task_id"`
	SessionID                 string `json:"session_id"`
	AgentProfileID            string `json:"agent_profile_id"`
	AgentExecutionID          string `json:"agent_execution_id"`
	AttemptID                 string `json:"attempt_id,omitempty"`
	ACPSessionID              string `json:"acp_session_id"`
	DeliveryStreamID          string `json:"delivery_stream_id,omitempty"`
	DeliveryIncarnationID     string `json:"delivery_incarnation_id,omitempty"`
	DeliveryHarnessGeneration uint64 `json:"delivery_harness_generation,omitempty"`
	AdapterVersion            string `json:"adapter_version,omitempty"`
	// DeliveryReplacesNativeConversation marks a fresh-start conversation that
	// succeeds the committed harness generation.
	DeliveryReplacesNativeConversation bool `json:"delivery_replaces_native_conversation,omitempty"`
}

// PrepareProgressEventPayload is the payload for environment preparation progress events.
type PrepareProgressEventPayload struct {
	Transfer                     *repoclone.Transfer            `json:"transfer,omitempty"`
	Sequence                     uint64                         `json:"sequence,omitempty"`
	TaskID                       string                         `json:"task_id"`
	SessionID                    string                         `json:"session_id"`
	ExecutionID                  string                         `json:"execution_id"`
	PreparationID                string                         `json:"preparation_id,omitempty"`
	PreparationStartedAt         string                         `json:"preparation_started_at,omitempty"`
	StepName                     string                         `json:"step_name"`
	StepKind                     string                         `json:"step_kind,omitempty"`
	MCPProvider                  string                         `json:"mcp_provider,omitempty"`
	MCPServerID                  string                         `json:"mcp_server_id,omitempty"`
	Diagnostic                   *mcpconfig.NativeMCPDiagnostic `json:"mcp_diagnostic,omitempty"`
	RemotePlatform               string                         `json:"remote_platform,omitempty"`
	FailureCode                  string                         `json:"failure_code,omitempty"`
	StepCommand                  string                         `json:"step_command,omitempty"`
	EnvironmentSetupKind         string                         `json:"environment_setup_kind,omitempty"`
	EnvironmentSetupRepositoryID string                         `json:"environment_setup_repository_id,omitempty"`
	StepIndex                    int                            `json:"step_index"`
	TotalSteps                   int                            `json:"total_steps"`
	Status                       string                         `json:"status"`
	Output                       string                         `json:"output,omitempty"`
	Error                        string                         `json:"error,omitempty"`
	Warning                      string                         `json:"warning,omitempty"`
	WarningDetail                string                         `json:"warning_detail,omitempty"`
	StartedAt                    *time.Time                     `json:"started_at,omitempty"`
	EndedAt                      *time.Time                     `json:"ended_at,omitempty"`
	Timestamp                    string                         `json:"timestamp"`
}

// GetSessionID returns the session ID for this event (used by event routing).
func (p PrepareProgressEventPayload) GetSessionID() string {
	return p.SessionID
}

// PrepareCompletedEventPayload is the payload when environment preparation finishes.
type PrepareCompletedEventPayload struct {
	TaskID               string        `json:"task_id"`
	SessionID            string        `json:"session_id"`
	ExecutionID          string        `json:"execution_id"`
	PreparationID        string        `json:"preparation_id,omitempty"`
	PreparationStartedAt string        `json:"preparation_started_at,omitempty"`
	Success              bool          `json:"success"`
	ErrorMessage         string        `json:"error_message,omitempty"`
	DurationMs           int64         `json:"duration_ms"`
	WorkspacePath        string        `json:"workspace_path,omitempty"`
	Steps                []PrepareStep `json:"steps,omitempty"`
	Timestamp            string        `json:"timestamp"`
}

// GetSessionID returns the session ID for this event (used by event routing).
func (p PrepareCompletedEventPayload) GetSessionID() string {
	return p.SessionID
}

// AgentStreamEventData contains the nested event data within AgentStreamEventPayload.
type AgentStreamEventData struct {
	Type         string `json:"type"`
	ACPSessionID string `json:"acp_session_id,omitempty"`
	// EventTime is the production time derived from the durable replay age.
	// It is serialized only for the internal watcher round-trip, omitted when
	// zero, and never part of a durable delivery payload.
	EventTime time.Time `json:"event_time,omitzero"`
	// OperationID carries a provider operation identity when the protocol
	// emits one. Native Codex turn IDs use it at turn boundaries.
	OperationID                 string                           `json:"operation_id,omitempty"`
	ProtocolMessageID           string                           `json:"protocol_message_id,omitempty"`
	Text                        string                           `json:"text,omitempty"`
	ProviderDiagnosticCandidate bool                             `json:"provider_diagnostic_candidate,omitempty"`
	ToolCallID                  string                           `json:"tool_call_id,omitempty"`
	ToolName                    string                           `json:"tool_name,omitempty"`
	ToolTitle                   string                           `json:"tool_title,omitempty"`
	ToolStatus                  string                           `json:"tool_status,omitempty"`
	Error                       string                           `json:"error,omitempty"`
	PromptFailureDisposition    streams.PromptFailureDisposition `json:"prompt_failure_disposition,omitempty"`
	ReplyDisposition            streams.ReplyDisposition         `json:"reply_disposition,omitempty"`
	ProviderError               *streams.ProviderError           `json:"provider_error,omitempty"`
	SessionStatus               string                           `json:"session_status,omitempty"` // "resumed" or "new" for session_status events
	SessionSettingsPolicy       streams.SessionSettingsPolicy    `json:"session_settings_policy,omitempty"`
	SessionSettingsGeneration   uint64                           `json:"session_settings_generation,omitempty"`
	PromptGeneration            uint64                           `json:"prompt_generation,omitempty"`
	// DeliveryStreamID, DeliveryIncarnationID, DeliveryHarnessGeneration,
	// DeliverySequence, and DeliverySubmissionID carry the same durable terminal
	// identity as the companion agent.ready payload.
	DeliveryStreamID           string                              `json:"delivery_stream_id,omitempty"`
	DeliveryIncarnationID      string                              `json:"delivery_incarnation_id,omitempty"`
	DeliveryHarnessGeneration  uint64                              `json:"delivery_harness_generation,omitempty"`
	DeliverySequence           uint64                              `json:"delivery_sequence,omitempty"`
	DeliverySubmissionID       string                              `json:"delivery_submission_id,omitempty"`
	TurnID                     string                              `json:"turn_id,omitempty"`
	ConfigurationCommandResult *streams.ConfigurationCommandResult `json:"configuration_result,omitempty"`
	Data                       interface{}                         `json:"data,omitempty"`
	CanonicalProjection        bool                                `json:"canonical_projection,omitempty"`
	ShellOutputHasContent      bool                                `json:"shell_output_has_content,omitempty"`
	SettledToolUpdate          bool                                `json:"-"`
	ToolOriginResolved         bool                                `json:"-"`

	// ConversationReceipt covers only committed host source mutations.
	ConversationReceipt *models.ConversationMutationReceipt `json:"conversation_receipt,omitempty"`

	// ParentToolCallID identifies the parent Task tool call when this event
	// comes from a subagent. Used for visual nesting in the UI.
	ParentToolCallID string `json:"parent_tool_call_id,omitempty"`

	// RequestedModeID is set on a session_mode event when the session is not in
	// the mode Kandev asked for.
	RequestedModeID string `json:"requested_mode_id,omitempty"`

	// PendingID identifies a permission request (for "permission_cancelled" events).
	PendingID string `json:"pending_id,omitempty"`

	// RequestID is the Kandev-generated identity for the exact permission
	// request this event concerns (for "permission_cancelled" events). A
	// provider may reuse PendingID for a later, unrelated request, so a
	// delayed cancellation must be matched against RequestID too before it
	// is allowed to expire a permission message.
	RequestID string `json:"request_id,omitempty"`

	// Normalized contains the typed tool payload data.
	// This is used to populate message metadata with structured tool information.
	Normalized *streams.NormalizedPayload `json:"normalized,omitempty"`

	// Streaming message fields (for "message_streaming" and "thinking_streaming" types)
	// MessageID is the ID of the message being streamed (empty for first chunk, set for appends)
	MessageID string `json:"message_id,omitempty"`
	// IsAppend indicates whether this is an append to an existing message (true) or a new message (false)
	IsAppend bool `json:"is_append,omitempty"`
	// MessageType distinguishes between "message" and "thinking" content types
	MessageType string `json:"message_type,omitempty"`
	// RetractedMessageIDs lists abandoned assistant and thinking records in
	// allocation order for a response-attempt reset.
	RetractedMessageIDs []string `json:"retracted_message_ids,omitempty"`

	// AvailableCommands contains the slash commands available from the agent.
	// Populated when Type is "available_commands".
	AvailableCommands []streams.AvailableCommand `json:"available_commands,omitempty"`

	// ToolCallContents contains rich content produced by a tool call (diffs, text, terminals).
	// Populated when Type is "tool_call" or "tool_update".
	ToolCallContents []streams.ToolCallContentItem `json:"tool_call_contents,omitempty"`

	// ContentBlocks contains multimodal content blocks (images, audio, resource links).
	// Populated when Type is "message_chunk" with non-text content.
	ContentBlocks []streams.ContentBlock `json:"content_blocks,omitempty"`

	// Role distinguishes user vs assistant messages (e.g., during session/load replay).
	// Populated when Type is "message_chunk" with role "user".
	Role string `json:"role,omitempty"`

	// CurrentModeID is the active session mode identifier.
	// Populated when Type is "session_mode".
	CurrentModeID string `json:"current_mode_id,omitempty"`

	// AvailableModes lists modes the agent supports.
	// Populated when Type is "session_mode".
	AvailableModes []streams.SessionModeInfo `json:"available_modes,omitempty"`

	// Agent capabilities (from "agent_capabilities" event)
	SupportsImage             bool `json:"supports_image"`
	SupportsAudio             bool `json:"supports_audio"`
	SupportsEmbeddedContext   bool `json:"supports_embedded_context"`
	SupportsPromptQueueing    bool `json:"supports_prompt_queueing"`
	SupportsPromptSuggestions bool `json:"supports_prompt_suggestions,omitempty"`
	// NativePromptSuggestionsSupported is provider support only, independent of
	// the user preference. Nil means an older producer or another transport did
	// not report it; it must never be treated as effective enablement.
	NativePromptSuggestionsSupported *bool                    `json:"native_prompt_suggestions_supported,omitempty"`
	AuthMethods                      []streams.AuthMethodInfo `json:"auth_methods,omitempty"`

	// Session models (from "session_models" event)
	CurrentModelID          string                     `json:"current_model_id,omitempty"`
	SessionModels           []streams.SessionModelInfo `json:"session_models,omitempty"`
	ConfigOptions           []streams.ConfigOption     `json:"config_options,omitempty"`
	VerifiedConfigOptionIDs []string                   `json:"verified_config_option_ids,omitempty"`
	// ConfigBaselineCandidate is an authoritative startup response snapshot.
	// ConfigOptions remains the latest live provider state.
	ConfigBaselineCandidate []streams.ConfigOption `json:"config_baseline_candidate,omitempty"`
	// OriginalConfigCandidate is the profile-settled state captured before
	// runtime/workflow overrides are applied.
	OriginalConfigCandidate []streams.ConfigOption `json:"original_config_candidate,omitempty"`

	// Session model fallback (from "session_model_fallback" event): the
	// fallback model the session started on because the configured start
	// model was unavailable.
	FallbackModel string `json:"fallback_model,omitempty"`

	// ModelSelectionWarning explains an executor-authoritative default or
	// explicit fallback decision.
	ModelSelectionWarning *streams.ModelSelectionWarning `json:"model_selection_warning,omitempty"`

	// Session info (from "session_info" event)
	SessionTitle       string         `json:"session_title,omitempty"`
	TaskTitleCandidate bool           `json:"task_title_candidate,omitempty"`
	SessionUpdatedAt   string         `json:"session_updated_at,omitempty"`
	SessionMeta        map[string]any `json:"session_meta,omitempty"`

	// Usage (attached to "complete" event)
	Usage            *streams.PromptUsage            `json:"usage,omitempty"`
	UsageObservation *streams.NativeUsageObservation `json:"usage_observation,omitempty"`

	// Plan entries (from "plan" event — ACP/Codex agent todos)
	PlanEntries []streams.PlanEntry `json:"plan_entries,omitempty"`

	// PlanContent contains rich markdown plan content (from "agent_plan" event).
	PlanContent string `json:"plan_content,omitempty"`

	// MCPAttachment is one safe MCP delivery or observation fact.
	MCPAttachment *streams.MCPAttachmentEvidence `json:"mcp_attachment,omitempty"`

	// ContextCompaction carries validated native compaction evidence for a
	// context_compaction_observation event.
	ContextCompaction *streams.ContextCompactionObservation `json:"context_compaction,omitempty"`

	// MCPAttachmentAttempt starts a new backend-owned MCP evidence timeline.
	MCPAttachmentAttempt *streams.MCPAttachmentAttempt `json:"mcp_attachment_attempt,omitempty"`

	// BackgroundWork contains background workload observation data.
	BackgroundWork *streams.WorkloadRunObservation `json:"background_work,omitempty"`

	// ReplayShellExits carries confirmed outcomes for previously recorded shells.
	ReplayShellExits map[string]streams.ReplayShellExit `json:"replay_shell_exits,omitempty"`

	// BackgroundWorkOutput contains background workload output chunk data.
	BackgroundWorkOutput *streams.WorkloadOutputChunk `json:"background_work_output,omitempty"`

	// RecoveredActivityAt is when an event replayed during recovery was first
	// recorded. Live events omit it. It is serialized because consumers decode
	// this payload from JSON.
	RecoveredActivityAt *time.Time `json:"recovered_activity_at,omitempty"`
}

// AgentStreamEventPayload is the payload for agent stream events (WebSocket streaming).
//
// AgentID historically was populated with execution.ID, not the agent-type slug.
// ExecutionID is the explicit, unambiguous version added so consumers can use it
// for execution-scoped logic (e.g., resume-token CAS that must reject writes from
// a defunct execution).
type AgentStreamEventPayload struct {
	Type                            string                `json:"type"` // Always "agent/event"
	Timestamp                       string                `json:"timestamp"`
	AgentID                         string                `json:"agent_id"`             // Historical: execution.ID. Prefer ExecutionID.
	ExecutionID                     string                `json:"execution_id"`         // Lifecycle execution ID; stable across the payload's lifetime.
	AttemptID                       string                `json:"attempt_id,omitempty"` // Immutable recovery attempt that owns this callback.
	SessionSettingsSourceGeneration uint64                `json:"session_settings_source_generation,omitempty"`
	OwnerKind                       ExecutionOwnerKind    `json:"owner_kind,omitempty"`
	WorkspaceID                     string                `json:"workspace_id,omitempty"`
	RunID                           string                `json:"run_id,omitempty"`
	RunSessionID                    string                `json:"run_session_id,omitempty"`
	RunAttempt                      int                   `json:"run_attempt,omitempty"`
	AgentProfileID                  string                `json:"agent_profile_id,omitempty"`     // Stable Office identity (execution.officeProfileID()); the agent that is actually running, not the task's assignee.
	ExecutionProfileID              string                `json:"execution_profile_id,omitempty"` // Concrete profile captured from the execution that produced this event.
	ResourceCircuitKey              string                `json:"resource_circuit_key,omitempty"`
	AgentType                       string                `json:"agent_type,omitempty"`
	TaskID                          string                `json:"task_id"`
	SessionID                       string                `json:"session_id"` // Task session ID
	Data                            *AgentStreamEventData `json:"data"`
}

// GitEventType discriminates the type of git event
type GitEventType string

const (
	GitEventTypeStatusUpdate    GitEventType = "status_update"
	GitEventTypeCommitCreated   GitEventType = "commit_created"
	GitEventTypeCommitsReset    GitEventType = "commits_reset"
	GitEventTypeBranchSwitched  GitEventType = "branch_switched"
	GitEventTypeSnapshotCreated GitEventType = "snapshot_created"
)

// GitEventPayload is a unified payload for all git-related WebSocket events.
// Uses discriminated union pattern with Type field.
type GitEventPayload struct {
	Type              GitEventType `json:"type"`
	TaskID            string       `json:"task_id,omitempty"`
	SessionID         string       `json:"session_id"`
	TaskEnvironmentID string       `json:"task_environment_id,omitempty"`
	AgentID           string       `json:"agent_id,omitempty"`
	Timestamp         string       `json:"timestamp"`

	// For status_update
	Status *GitStatusData `json:"status,omitempty"`

	// For commit_created
	Commit *GitCommitData `json:"commit,omitempty"`

	// For commits_reset
	Reset *GitResetData `json:"reset,omitempty"`

	// For branch_switched
	BranchSwitch *GitBranchSwitchData `json:"branch_switch,omitempty"`

	// For snapshot_created
	Snapshot *GitSnapshotData `json:"snapshot,omitempty"`
}

// GetSessionID returns the session ID for this event (used by event routing).
func (p GitEventPayload) GetSessionID() string {
	return p.SessionID
}

// WorktreeInventoryData aliases the neutral event payload so lifecycle
// subscribers and producers share one wire shape.
type WorktreeInventoryData = events.WorktreeInventoryData

// WorktreeInventoryEntryData aliases the neutral event payload entry.
type WorktreeInventoryEntryData = events.WorktreeInventoryEntryData

type GitStatusData struct {
	StatusState         string   `json:"status_state,omitempty"`
	FilesComplete       bool     `json:"files_complete"`
	DetailState         string   `json:"detail_state,omitempty"`
	ErrorCode           string   `json:"error_code,omitempty"`
	TrackerID           string   `json:"tracker_id,omitempty"`
	TrackerEpoch        uint64   `json:"tracker_epoch,omitempty"`
	SnapshotRevision    uint64   `json:"snapshot_revision,omitempty"`
	Branch              string   `json:"branch"`
	RemoteBranch        string   `json:"remote_branch,omitempty"`
	HeadCommit          string   `json:"head_commit,omitempty"`
	BaseCommit          string   `json:"base_commit,omitempty"`
	ComparisonTarget    string   `json:"comparison_target,omitempty"`
	ComparisonStatus    string   `json:"comparison_status,omitempty"`
	ComparisonErrorCode string   `json:"comparison_error_code,omitempty"`
	Modified            []string `json:"modified"`
	Added               []string `json:"added"`
	Deleted             []string `json:"deleted"`
	Untracked           []string `json:"untracked"`
	Renamed             []string `json:"renamed"`
	Ahead               int      `json:"ahead"`
	Behind              int      `json:"behind"`
	// RemoteAhead/RemoteBehind compare against this branch's own upstream
	// (@{upstream}), unlike Ahead/Behind which are relative to the base
	// branch and never reach zero just because the branch was pushed. Push
	// detection (event_handlers_git.go) reads RemoteAhead, not Ahead.
	RemoteAhead      int         `json:"remote_ahead"`
	RemoteBehind     int         `json:"remote_behind"`
	RemoteHeadCommit string      `json:"remote_head_commit,omitempty"`
	Files            interface{} `json:"files,omitempty"`
	BranchAdditions  int         `json:"branch_additions,omitempty"`
	BranchDeletions  int         `json:"branch_deletions,omitempty"`
	// RepositoryName identifies which repository this status belongs to in
	// multi-repo task workspaces. Empty for single-repo. Carried through to
	// the frontend so the Changes panel can render per-repo group headers.
	RepositoryName string `json:"repository_name,omitempty"`
	// IsSubmodule identifies an initialized Git submodule repository so the
	// frontend can render its scope boundary without guessing from its name.
	IsSubmodule bool `json:"is_submodule,omitempty"`
}

type GitCommitData struct {
	ID           string `json:"id,omitempty"`
	CommitSHA    string `json:"commit_sha"`
	ParentSHA    string `json:"parent_sha"`
	Message      string `json:"commit_message"`
	AuthorName   string `json:"author_name"`
	AuthorEmail  string `json:"author_email"`
	FilesChanged int    `json:"files_changed"`
	Insertions   int    `json:"insertions"`
	Deletions    int    `json:"deletions"`
	CommittedAt  string `json:"committed_at"`
	CreatedAt    string `json:"created_at,omitempty"`
	// RepositoryName identifies which repo this commit belongs to in multi-repo
	// task workspaces. Empty for single-repo. Carried to the frontend so the
	// Commits panel can render per-repo group headers.
	RepositoryName string `json:"repository_name,omitempty"`
}

type GitResetData struct {
	PreviousHead string `json:"previous_head"`
	CurrentHead  string `json:"current_head"`
	DeletedCount int    `json:"deleted_count"`
	// RepositoryName identifies which repo this reset belongs to in multi-repo
	// task workspaces. Empty for single-repo. Carried to the frontend so the
	// Changes panel can scope its per-repo group state.
	RepositoryName string `json:"repository_name,omitempty"`
}

type GitBranchSwitchData struct {
	PreviousBranch string `json:"previous_branch"`
	CurrentBranch  string `json:"current_branch"`
	CurrentHead    string `json:"current_head"`
	BaseCommit     string `json:"base_commit"`
	// RepositoryName identifies which repo this branch switch belongs to in
	// multi-repo task workspaces. Empty for single-repo. Carried to the
	// frontend so the Changes panel can update the matching per-repo group.
	RepositoryName string `json:"repository_name,omitempty"`
}

type GitSnapshotData struct {
	ID           string      `json:"id"`
	SessionID    string      `json:"session_id"`
	SnapshotType string      `json:"snapshot_type"`
	Branch       string      `json:"branch"`
	RemoteBranch string      `json:"remote_branch"`
	HeadCommit   string      `json:"head_commit"`
	BaseCommit   string      `json:"base_commit"`
	Ahead        int         `json:"ahead"`
	Behind       int         `json:"behind"`
	Files        interface{} `json:"files,omitempty"`
	TriggeredBy  string      `json:"triggered_by"`
	CreatedAt    string      `json:"created_at"`
}

// FileChangeEventPayload is the payload for file change notifications.
type FileChangeEventPayload struct {
	TaskID    string `json:"task_id"`
	SessionID string `json:"session_id"`
	AgentID   string `json:"agent_id"`
	Path      string `json:"path"`
	Operation string `json:"operation"`
	Timestamp string `json:"timestamp"`
	// RepositoryName identifies which repo emitted this file change in
	// multi-repo task workspaces. Empty for single-repo. Carried through to
	// the frontend so per-repo views can scope refresh signals correctly.
	RepositoryName string `json:"repository_name,omitempty"`
}

// GetSessionID returns the session ID for this event (used by event routing).
func (p FileChangeEventPayload) GetSessionID() string {
	return p.SessionID
}

// PermissionOption represents a single permission option in a permission request.
type PermissionOption struct {
	OptionID string `json:"option_id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
}

// PermissionRequestEventPayload is the payload when an agent requests permission.
type PermissionRequestEventPayload struct {
	Type      string `json:"type"` // Always "permission_request"
	Timestamp string `json:"timestamp"`
	AgentID   string `json:"agent_id"`
	TaskID    string `json:"task_id"`
	SessionID string `json:"session_id"`
	// Owner identity routes and admits a run-owned request, which has no
	// task session.
	AgentExecutionID string             `json:"agent_execution_id"`
	OwnerKind        ExecutionOwnerKind `json:"owner_kind,omitempty"`
	WorkspaceID      string             `json:"workspace_id,omitempty"`
	RunID            string             `json:"run_id,omitempty"`
	RunSessionID     string             `json:"run_session_id,omitempty"`
	RunAttempt       int                `json:"run_attempt,omitempty"`
	AgentProfileID   string             `json:"agent_profile_id,omitempty"`
	DeliveryStreamID string             `json:"delivery_stream_id,omitempty"`
	DeliverySequence uint64             `json:"delivery_sequence,omitempty"`
	EventTime        time.Time          `json:"event_time"`
	RequestID        string             `json:"request_id"`
	PendingID        string             `json:"pending_id"`
	ToolCallID       string             `json:"tool_call_id"`
	// ParentToolCallID is the launch call of the subagent that asks.
	ParentToolCallID string             `json:"parent_tool_call_id,omitempty"`
	Title            string             `json:"title"`
	Options          []PermissionOption `json:"options"`
	// HumanInput marks a provider-native question only a person can answer.
	// Automatic consumers must leave it pending.
	HumanInput bool `json:"human_input,omitempty"`
	// Background marks a request from a background subagent, which must not
	// open a turn.
	Background bool   `json:"background,omitempty"`
	ActionType string `json:"action_type"`
	// AutoApprovedOptionID names the option agentctl already selected. A
	// nonempty value makes this payload an audit record of an answered
	// request rather than a prompt awaiting a person.
	AutoApprovedOptionID   string                 `json:"auto_approved_option_id,omitempty"`
	AutoApprovalPending    bool                   `json:"auto_approval_pending,omitempty"`
	AutoApprovedOptionKind string                 `json:"auto_approved_option_kind,omitempty"`
	AutoApprovalSource     string                 `json:"auto_approval_source,omitempty"`
	ActionDetails          map[string]interface{} `json:"action_details,omitempty"`
}

// ShellOutputEventPayload is the payload for shell output events.
type ShellOutputEventPayload struct {
	TaskID    string `json:"task_id"`
	SessionID string `json:"session_id"`
	AgentID   string `json:"agent_id"`
	Type      string `json:"type"` // Always "output" for shell output events
	Data      string `json:"data"`
	Timestamp string `json:"timestamp"`
}

// GetSessionID returns the session ID for this event (used by event routing).
func (p ShellOutputEventPayload) GetSessionID() string {
	return p.SessionID
}

// ShellExitEventPayload is the payload for shell exit events.
type ShellExitEventPayload struct {
	TaskID    string `json:"task_id"`
	SessionID string `json:"session_id"`
	AgentID   string `json:"agent_id"`
	Type      string `json:"type"` // Always "exit" for shell exit events
	Code      int    `json:"code"` // Exit code
	Timestamp string `json:"timestamp"`
}

// GetSessionID returns the session ID for this event (used by event routing).
func (p ShellExitEventPayload) GetSessionID() string {
	return p.SessionID
}

// ProcessOutputEventPayload is the payload for process output events.
type ProcessOutputEventPayload struct {
	TaskID    string `json:"task_id"`
	SessionID string `json:"session_id"`
	ProcessID string `json:"process_id"`
	Kind      string `json:"kind"`
	Stream    string `json:"stream"` // stdout|stderr
	Data      string `json:"data"`
	Timestamp string `json:"timestamp"`
}

// GetSessionID returns the session ID for this event (used by event routing).
func (p ProcessOutputEventPayload) GetSessionID() string {
	return p.SessionID
}

// ProcessStatusEventPayload is the payload for process status events.
type ProcessStatusEventPayload struct {
	SessionID  string `json:"session_id"`
	ProcessID  string `json:"process_id"`
	InstanceID string `json:"instance_id,omitempty"`
	Kind       string `json:"kind"`
	ScriptName string `json:"script_name,omitempty"`
	Status     string `json:"status"`
	Command    string `json:"command,omitempty"`
	WorkingDir string `json:"working_dir,omitempty"`
	ExitCode   *int   `json:"exit_code,omitempty"`
	Timestamp  string `json:"timestamp"`
}

// GetSessionID returns the session ID for this event (used by event routing).
func (p ProcessStatusEventPayload) GetSessionID() string {
	return p.SessionID
}

// ContextWindowEventPayload is the payload for context window update events.
type ContextWindowEventPayload struct {
	TaskID                 string  `json:"task_id"`
	SessionID              string  `json:"session_id"`
	AgentID                string  `json:"agent_id"`
	ContextWindowSize      int64   `json:"context_window_size"`
	ContextWindowUsed      int64   `json:"context_window_used"`
	ContextWindowRemaining int64   `json:"context_window_remaining"`
	ContextEfficiency      float64 `json:"context_efficiency"`
	ContextWindowState     string  `json:"context_window_state,omitempty"`
	// CompactionInferenceDisabled excludes this sample from usage-drop
	// compaction inference. It is derived from the trusted provider type, not
	// from the payload's agent_id execution identifier, and is omitted for
	// eligible providers.
	CompactionInferenceDisabled bool `json:"compaction_inference_disabled,omitempty"`
	// CopilotNativeSessionEvents reports whether this launch negotiated the
	// Copilot native event stream. False on Copilot means native counting is
	// unavailable, not that zero compactions occurred.
	CopilotNativeSessionEvents bool `json:"copilot_native_session_events,omitempty"`
	// PluginObservation marks a measurement supplied by the OpenCode
	// integration plugin. It cannot change inferred compaction counts.
	PluginObservation bool   `json:"plugin_observation,omitempty"`
	Timestamp         string `json:"timestamp"`
}

// GetSessionID returns the session ID for this event (used by event routing).
func (p ContextWindowEventPayload) GetSessionID() string {
	return p.SessionID
}

// AvailableCommandsEventPayload is the payload for available commands update events.
type AvailableCommandsEventPayload struct {
	TaskID            string                     `json:"task_id"`
	SessionID         string                     `json:"session_id"`
	AgentID           string                     `json:"agent_id"`
	AvailableCommands []streams.AvailableCommand `json:"available_commands"`
	Timestamp         string                     `json:"timestamp"`
}

// GetSessionID returns the session ID for this event (used by event routing).
func (p AvailableCommandsEventPayload) GetSessionID() string {
	return p.SessionID
}

// SessionModeEventPayload is the payload for session mode change events.
type SessionModeEventPayload struct {
	TaskID                string                        `json:"task_id"`
	SessionID             string                        `json:"session_id"`
	AgentID               string                        `json:"agent_id"`
	CurrentModeID         string                        `json:"current_mode_id"`
	SessionSettingsPolicy streams.SessionSettingsPolicy `json:"session_settings_policy,omitempty"`
	AvailableModes        []streams.SessionModeInfo     `json:"available_modes,omitempty"`
	// RequestedModeID is set only when the session is not in the mode Kandev
	// asked for. It lets the UI say which mode was requested instead of
	// silently showing a different one.
	RequestedModeID string `json:"requested_mode_id,omitempty"`
	Timestamp       string `json:"timestamp"`
}

// GetSessionID returns the session ID for this event (used by event routing).
func (p SessionModeEventPayload) GetSessionID() string {
	return p.SessionID
}

// AgentCapabilitiesEventPayload is the payload for agent capabilities events.
type AgentCapabilitiesEventPayload struct {
	TaskID                    string `json:"task_id"`
	SessionID                 string `json:"session_id"`
	AgentID                   string `json:"agent_id"`
	SupportsImage             bool   `json:"supports_image"`
	SupportsAudio             bool   `json:"supports_audio"`
	SupportsEmbeddedContext   bool   `json:"supports_embedded_context"`
	SupportsPromptQueueing    bool   `json:"supports_prompt_queueing"`
	SupportsPromptSuggestions bool   `json:"supports_prompt_suggestions,omitempty"`
	// NativePromptSuggestionsSupported carries provider support only. It is
	// forwarded unchanged so consumers can distinguish it from effective
	// enablement; nil means the producer did not report it.
	NativePromptSuggestionsSupported *bool                    `json:"native_prompt_suggestions_supported,omitempty"`
	AuthMethods                      []streams.AuthMethodInfo `json:"auth_methods"`
	Timestamp                        string                   `json:"timestamp"`
}

// GetSessionID returns the session ID for this event (used by event routing).
func (p AgentCapabilitiesEventPayload) GetSessionID() string {
	return p.SessionID
}

// SessionModelsEventPayload is the payload for session models events.
type SessionModelsEventPayload struct {
	TaskID                string                        `json:"task_id"`
	SessionID             string                        `json:"session_id"`
	AgentID               string                        `json:"agent_id"`
	AgentExecutionID      string                        `json:"agent_execution_id,omitempty"`
	CurrentModelID        string                        `json:"current_model_id"`
	SessionSettingsPolicy streams.SessionSettingsPolicy `json:"session_settings_policy,omitempty"`
	Models                []streams.SessionModelInfo    `json:"models"`
	ConfigOptions         []streams.ConfigOption        `json:"config_options,omitempty"`
	ConfigOptionsSource   string                        `json:"config_options_source,omitempty"`
	// ConfigOptionsSettled distinguishes a complete empty provider snapshot
	// from the transient empty state sent before startup settles.
	ConfigOptionsSettled bool `json:"config_options_settled,omitempty"`
	// ConfigBaseline is the persisted ID/value projection used by clients to
	// compare the current ConfigOptions without duplicating provider metadata.
	ConfigBaseline map[string]string `json:"config_baseline,omitempty"`
	Timestamp      string            `json:"timestamp"`
}

// SessionModelFallbackEventPayload is the payload for session fallback-model
// events: the session started on the profile's fallback model because the
// configured start model was unavailable.
type SessionModelFallbackEventPayload struct {
	TaskID        string `json:"task_id"`
	SessionID     string `json:"session_id"`
	AgentID       string `json:"agent_id"`
	FallbackModel string `json:"fallback_model"`
	Timestamp     string `json:"timestamp"`
}

// GetSessionID returns the session ID for this event (used by event routing).
// Without it the gateway's extractSessionID cannot route the notification to
// the session's subscribers.
func (p SessionModelFallbackEventPayload) GetSessionID() string {
	return p.SessionID
}

// SessionModelSelectionWarningEventPayload is the provider-neutral live
// payload for an executor-authoritative model decision.
type SessionModelSelectionWarningEventPayload struct {
	TaskID    string                        `json:"task_id"`
	SessionID string                        `json:"session_id"`
	AgentID   string                        `json:"agent_id"`
	Warning   streams.ModelSelectionWarning `json:"warning"`
	Timestamp string                        `json:"timestamp"`
}

// GetSessionID returns the task-session ID used by the gateway for routing.
func (p SessionModelSelectionWarningEventPayload) GetSessionID() string {
	return p.SessionID
}

// SessionModelsSnapshot is the persisted provider-derived state needed to
// hydrate the task model selector before live session events reconnect.
type SessionModelsSnapshot struct {
	CurrentModelID            string                        `json:"current_model_id"`
	CurrentModeID             string                        `json:"current_mode_id,omitempty"`
	SettingsAttemptID         string                        `json:"settings_attempt_id,omitempty"`
	SettingsPolicy            streams.SessionSettingsPolicy `json:"settings_policy,omitempty"`
	SettingsSourceExecutionID string                        `json:"settings_source_execution_id,omitempty"`
	SettingsSourceGeneration  uint64                        `json:"settings_source_generation,omitempty"`
	CurrentModelGeneration    uint64                        `json:"current_model_generation,omitempty"`
	CurrentModeGeneration     uint64                        `json:"current_mode_generation,omitempty"`
	Models                    []streams.SessionModelInfo    `json:"models"`
	ConfigOptions             []streams.ConfigOption        `json:"config_options,omitempty"`
	ConfigOptionsSettled      bool                          `json:"config_options_settled,omitempty"`
}

// LoadSessionModelsSnapshot decodes typed and JSON-rehydrated metadata values.
func LoadSessionModelsSnapshot(raw any) (SessionModelsSnapshot, bool) {
	if raw == nil {
		return SessionModelsSnapshot{}, false
	}
	if snapshot, ok := raw.(SessionModelsSnapshot); ok {
		return snapshot, sessionModelsSnapshotPresent(snapshot)
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return SessionModelsSnapshot{}, false
	}
	var snapshot SessionModelsSnapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return SessionModelsSnapshot{}, false
	}
	return snapshot, sessionModelsSnapshotPresent(snapshot)
}

func sessionModelsSnapshotPresent(snapshot SessionModelsSnapshot) bool {
	return snapshot.CurrentModelID != "" || snapshot.CurrentModeID != "" ||
		snapshot.SettingsAttemptID != "" || snapshot.SettingsPolicy != "" ||
		snapshot.SettingsSourceExecutionID != "" || snapshot.SettingsSourceGeneration != 0 || len(snapshot.Models) > 0 ||
		len(snapshot.ConfigOptions) > 0 || snapshot.ConfigOptionsSettled
}

// LoadMCPAttachmentHistory decodes typed and JSON-rehydrated MCP attachment
// metadata. It accepts only the current schema and a current attempt so a
// partial or malformed value cannot look like a healthy report after reload.
func LoadMCPAttachmentHistory(raw any) (streams.MCPAttachmentHistory, bool) {
	if raw == nil {
		return streams.MCPAttachmentHistory{}, false
	}
	if history, ok := raw.(streams.MCPAttachmentHistory); ok {
		return history, history.Valid()
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return streams.MCPAttachmentHistory{}, false
	}
	var history streams.MCPAttachmentHistory
	if err := json.Unmarshal(data, &history); err != nil {
		return streams.MCPAttachmentHistory{}, false
	}
	return history, history.Valid()
}

// GetSessionID returns the session ID for this event (used by event routing).
func (p SessionModelsEventPayload) GetSessionID() string {
	return p.SessionID
}

// SessionMCPStatusEventPayload is the persisted, safe MCP status history for
// one task session. It is deliberately session-scoped so parallel agents never
// overwrite each other's diagnostics.
type SessionMCPStatusEventPayload struct {
	TaskID    string                       `json:"task_id"`
	SessionID string                       `json:"session_id"`
	History   streams.MCPAttachmentHistory `json:"history"`
	Timestamp string                       `json:"timestamp"`
}

// GetSessionID returns the task-session routing key.
func (p SessionMCPStatusEventPayload) GetSessionID() string { return p.SessionID }

// SessionInfoEventPayload is the payload for ACP session info updates.
type SessionInfoEventPayload struct {
	TaskID           string         `json:"task_id"`
	SessionID        string         `json:"session_id"`
	AgentID          string         `json:"agent_id"`
	ACPSessionID     string         `json:"acp_session_id,omitempty"`
	SessionTitle     string         `json:"session_title,omitempty"`
	SessionUpdatedAt string         `json:"session_updated_at,omitempty"`
	SessionMeta      map[string]any `json:"session_meta,omitempty"`
	Timestamp        string         `json:"timestamp"`
}

// GetSessionID returns the session ID for this event (used by event routing).
func (p SessionInfoEventPayload) GetSessionID() string {
	return p.SessionID
}

// SessionTodosEventPayload is the payload for session todos (ACP plan entries) events.
type SessionTodosEventPayload struct {
	TaskID    string              `json:"task_id"`
	SessionID string              `json:"session_id"`
	AgentID   string              `json:"agent_id"`
	Entries   []streams.PlanEntry `json:"entries"`
	Timestamp string              `json:"timestamp"`
}

// GetSessionID returns the session ID for this event (used by event routing).
func (p SessionTodosEventPayload) GetSessionID() string {
	return p.SessionID
}

// SessionPromptUsageEventPayload is the payload for prompt usage events.
// AgentID is the lifecycle execution.ID (UUID); AgentType is the CLI engine
// slug (claude-acp, codex-acp, ...). The office cost subscriber derives the
// provider name from AgentType — AgentID is kept for legacy consumers.
// AgentProfileID is the stable profile recorded on the task session. It is
// copied at publish time so asynchronous cost consumers do not use a mutable
// workflow runner projection for attribution.
//
// TurnID is captured on the lifecycle completion frame before AgentReady can
// admit a successor prompt and is forwarded by the orchestrator. The
// orchestrator mints UsageEventID once at publish time — rather than per
// consumer — so it remains a stable idempotency key across event redelivery.
// Both are empty when unavailable (e.g. no active turn), never a synthesized
// placeholder.
type SessionPromptUsageEventPayload struct {
	TaskID           string                          `json:"task_id"`
	SessionID        string                          `json:"session_id"`
	AgentID          string                          `json:"agent_id"`
	AgentProfileID   string                          `json:"agent_profile_id,omitempty"`
	AgentType        string                          `json:"agent_type,omitempty"`
	Model            string                          `json:"model,omitempty"`
	Usage            *streams.PromptUsage            `json:"usage"`
	UsageObservation *streams.NativeUsageObservation `json:"usage_observation,omitempty"`
	Timestamp        string                          `json:"timestamp"`
	TurnID           string                          `json:"turn_id,omitempty"`
	UsageBindingID   string                          `json:"usage_binding_id,omitempty"`
	UsageEventID     string                          `json:"usage_event_id,omitempty"`
}

// GetSessionID returns the session ID for this event (used by event routing).
func (p SessionPromptUsageEventPayload) GetSessionID() string {
	return p.SessionID
}
