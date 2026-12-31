package streams

import (
	"encoding/json"
	"time"

	"github.com/kandev/kandev/internal/common/modelcatalog"
)

// AgentEvent type constants define the types of events streamed from the agent.
const (
	// EventTypeMessageChunk indicates streaming text content from the agent.
	EventTypeMessageChunk = "message_chunk"

	// EventTypeReasoning indicates chain-of-thought or thinking content.
	EventTypeReasoning = "reasoning"

	// EventTypeToolCall indicates a tool invocation has started.
	EventTypeToolCall = "tool_call"

	// EventTypeToolUpdate indicates a tool status update (running, completed, etc.).
	EventTypeToolUpdate = "tool_update"

	// EventTypeShellOutputUpdate carries a versioned bounded shell output patch.
	EventTypeShellOutputUpdate = "shell_output_update"

	// EventTypePlan indicates agent plan/task list updates.
	EventTypePlan = "plan"

	// EventTypeAgentPlan indicates rich plan content (markdown) from the agent.
	EventTypeAgentPlan = "agent_plan"

	// EventTypeComplete indicates the turn or session has completed.
	EventTypeComplete = "complete"

	// EventTypeError indicates an error occurred.
	EventTypeError = "error"

	// EventTypePermissionRequest indicates the agent is requesting permission.
	EventTypePermissionRequest = "permission_request"

	// EventTypePermissionCancelled indicates a permission request was cancelled.
	// This happens when the agent completes or the context is cancelled before
	// the user responds to the permission request.
	EventTypePermissionCancelled = "permission_cancelled"

	// EventTypeSessionStatus indicates a session status update (resumed or new).
	EventTypeSessionStatus = "session_status"

	// EventTypeContextWindow indicates a context window update.
	EventTypeContextWindow = "context_window"

	ContextWindowStateKnown       = "known"
	ContextWindowStateUsedUnknown = "used_unknown"
	ContextWindowStateSizeUnknown = "size_unknown"

	// EventTypeForegroundIdle indicates the provider finished its foreground
	// model cycle even when the prompt RPC remains open for background work.
	EventTypeForegroundIdle = "foreground_idle"

	// EventTypeBackgroundComplete indicates one provider-reported background
	// workload completed. ToolCallID carries a stable provider work identity when
	// available. Some providers expose no identity on the terminal frame; consumers
	// must fail closed rather than guessing among multiple registrations.
	EventTypeBackgroundComplete = "background_complete"

	// EventTypeAvailableCommands indicates available slash commands from the agent.
	EventTypeAvailableCommands = "available_commands"

	// EventTypeSessionMode indicates the agent's session mode has changed.
	EventTypeSessionMode = "session_mode"

	// EventTypeRateLimit indicates the agent is being rate-limited by the API.
	EventTypeRateLimit = "rate_limit"

	// EventTypeAgentCapabilities indicates agent capabilities from ACP initialize.
	EventTypeAgentCapabilities = "agent_capabilities"

	// EventTypeSessionModels indicates available models from ACP session/new.
	EventTypeSessionModels = "session_models"

	// EventTypeSessionModelFallback indicates the session started on the
	// profile's fallback model because the configured start model was
	// unavailable. Data carries {"fallback_model": <model id>}.
	EventTypeSessionModelFallback = "session_model_fallback"

	// EventTypeSessionModelSelectionWarning explains an executor-authoritative
	// default or explicit fallback decision.
	EventTypeSessionModelSelectionWarning = "session_model_selection_warning"

	// EventTypeSessionInfo indicates ACP session metadata such as title changed.
	EventTypeSessionInfo = "session_info"

	// EventTypePromptSuggestion carries the agent's native prediction of the
	// user's next prompt, emitted after a turn completes. Text holds it.
	EventTypePromptSuggestion = "prompt_suggestion"

	// EventTypeResponseAttemptReset indicates that the provider abandoned its
	// current response attempt and will continue the active prompt with a new one.
	EventTypeResponseAttemptReset = "response_attempt_reset"

	// EventTypeAuthRequired indicates the agent rejected session/new with an
	// authentication-required error. The event carries the available auth
	// methods (from ACP initialize); the client picks one and replays the
	// authenticate → session/new round-trip.
	EventTypeAuthRequired = "auth_required"

	// EventTypeMCPAttachment carries safe, session-scoped evidence about MCP
	// configuration delivery and observed use. It deliberately excludes raw
	// protocol frames, tool payloads, credentials, and full endpoints.
	EventTypeMCPAttachment = "mcp_attachment"

	// EventTypeMCPStartupWarning carries a Codex ACP MCP startup failure as
	// session metadata rather than a work-turn tool call.
	EventTypeMCPStartupWarning = "mcp_startup_warning"

	// EventTypeCopilotManagedPluginsWarning carries the non-blocking Copilot
	// managed-plugin refresh warning as session metadata rather than assistant
	// text. It never creates a turn or unread activity.
	EventTypeCopilotManagedPluginsWarning = "copilot_managed_plugins_warning"

	// EventTypeTurnStarted marks the single turn boundary this feature relies
	// on: agentctl's own session/prompt dispatch, emitted on both a human
	// prompt and a synthetic ScheduleWakeup self-resume. It carries only the
	// session ID — the turn start itself stays in agentctl's memory and clock,
	// never crossing the process boundary. The backend consumes it to clear
	// the background-launch attestation for the turn that is starting.
	EventTypeTurnStarted = "turn_started"

	// EventTypeUsageObservation carries one provider-scoped native usage
	// measurement. It is separate from turn completion because one turn can
	// contain multiple model responses.
	EventTypeUsageObservation = "usage_observation"

	// EventTypePromptUsage carries usage observed at a prompt terminal boundary,
	// including provider-reported cost from an incomplete prompt.
	EventTypePromptUsage = "prompt_usage"

	// EventTypeContextCompactionObservation carries provider-attributed native
	// compaction evidence. The authoritative count is committed only by durable
	// canonical projection.
	EventTypeContextCompactionObservation = "context_compaction_observation"

	// EventTypeBackgroundWorkUpdated carries a workload update or a change in session background activity evidence.
	EventTypeBackgroundWorkUpdated = "background_work_updated"

	// EventTypeBackgroundWorkOutput carries a chunk of stdout/stderr from an active background workload.
	EventTypeBackgroundWorkOutput = "background_work_output"

	// EventTypeScheduledTurnUncertain reports that an owned automatic run lost
	// ordered evidence and its remaining activity is uncertain.
	EventTypeScheduledTurnUncertain = "scheduled_turn_uncertain"

	// EventTypeWakeupHoldBlocked reports that a native scheduler wakeup was
	// withheld before it could dispatch a model prompt.
	EventTypeWakeupHoldBlocked = "wakeup_hold_blocked"

	// EventTypeWakeupHoldBlockFailed reports that Kandev could not confirm
	// stopping a wakeup, so the session resumed and its output is replayed.
	EventTypeWakeupHoldBlockFailed = "wakeup_hold_block_failed"
)

const (
	AgentEventDataSynthetic                    = "synthetic"
	AgentEventDataSyntheticReason              = "synthetic_reason"
	SyntheticReasonAsyncTurnIdle               = "async_turn_idle"
	SyntheticReasonScheduleWakeup              = "schedule_wakeup"
	SyntheticReasonOpencodeScheduledTurn       = "opencode_scheduled_turn"
	SyntheticReasonCancelledPromptEnd          = "cancelled_prompt_end"
	AgentEventDataMaintenanceOnly              = "maintenance_only"
	AgentEventDataScheduledTurn                = "scheduled_turn"
	AgentEventDataScheduledTurnUncertain       = "scheduled_turn_uncertain"
	AgentEventDataScheduledTurnReason          = "scheduled_turn_reason"
	AgentEventDataScheduledTurnUncertainReason = "uncertain_reason"
	AgentEventDataCopilotInterruptionNotice    = "copilot_interruption_notice"
	CopilotInterruptionClarification           = "clarification"
	CopilotInterruptionTool                    = "tool"
	EventTypeCopilotInterruptionNotice         = "copilot_interruption_notice"

	// AgentEventDataCopilotManagedPluginsWarning carries the verified warning
	// kind. AgentEventDataCopilotManagedPluginsWarningFirst marks the delivery
	// whose durable projection committed the session timestamp.
	AgentEventDataCopilotManagedPluginsWarning        = "copilot_managed_plugins_warning"
	AgentEventDataCopilotManagedPluginsWarningFirst   = "copilot_managed_plugins_warning_first"
	AgentEventDataCopilotManagedPluginsWarningFirstAt = "copilot_managed_plugins_warning_first_at"
	CopilotManagedPluginsWarningType                  = "managed_plugins"
)

// IsSyntheticAsyncTurnIdle reports whether event data marks a native idle
// terminal emitted when an asynchronous output turn ended.
func IsSyntheticAsyncTurnIdle(data any) bool {
	values, ok := data.(map[string]any)
	if !ok {
		return false
	}
	synthetic, _ := values[AgentEventDataSynthetic].(bool)
	reason, _ := values[AgentEventDataSyntheticReason].(string)
	return synthetic && reason == SyntheticReasonAsyncTurnIdle
}

// IsCancelledPromptEnd reports whether event data marks the turn end of a prompt
// whose cancelled outcome was already stored.
func IsCancelledPromptEnd(data any) bool {
	values, ok := data.(map[string]any)
	if !ok {
		return false
	}
	return values[AgentEventDataSyntheticReason] == SyntheticReasonCancelledPromptEnd
}

// IsMaintenanceOnlyCompletion reports whether event data marks a synthetic
// completion for a turn that contained only provider maintenance.
func IsMaintenanceOnlyCompletion(data any) bool {
	values, ok := data.(map[string]any)
	if !ok {
		return false
	}
	maintenance, _ := values[AgentEventDataMaintenanceOnly].(bool)
	return maintenance
}

// IsOpencodeScheduledTurnData reports whether event data belongs to an
// attributed OpenCode scheduled-run observation rather than a dispatched
// foreground prompt or ordinary client run.
func IsOpencodeScheduledTurnData(data any) bool {
	values, ok := data.(map[string]any)
	if !ok {
		return false
	}
	if scheduled, _ := values[AgentEventDataScheduledTurn].(bool); scheduled {
		return true
	}
	reason, _ := values[AgentEventDataSyntheticReason].(string)
	return reason == SyntheticReasonOpencodeScheduledTurn
}

// CopilotInterruptionNoticeType returns the supported classification carried by
// an assistant event, or an empty string when the marker is absent or invalid.
func CopilotInterruptionNoticeType(raw any) string {
	data, ok := raw.(map[string]any)
	if !ok {
		return ""
	}
	switch data[AgentEventDataCopilotInterruptionNotice] {
	case CopilotInterruptionClarification:
		return CopilotInterruptionClarification
	case CopilotInterruptionTool:
		return CopilotInterruptionTool
	default:
		return ""
	}
}

// PromptFailureDisposition identifies a host-validated outcome for a failed
// prompt. Unknown values are invalid and must retain conservative terminal
// failure behavior.
type PromptFailureDisposition string

const (
	// PromptFailureDispositionRetainRuntime means the prompt failed after a
	// tested provider error while the initialized ACP runtime remained usable.
	PromptFailureDispositionRetainRuntime PromptFailureDisposition = "retain_runtime"
)

// Valid reports whether the optional disposition is omitted or recognized.
func (d PromptFailureDisposition) Valid() bool {
	switch d {
	case "", PromptFailureDispositionRetainRuntime:
		return true
	default:
		return false
	}
}

// ReplyDisposition identifies a transport-normalized terminal reply outcome.
// It is presentation evidence only: it tells task chat whether a successful
// turn produced an ordinary reply, was explicitly blocked by a content filter,
// or cannot supply either conclusion. Provider payloads never set it directly.
type ReplyDisposition string

const (
	// ReplyDispositionCompleted marks an ordinary successful end of turn.
	ReplyDispositionCompleted ReplyDisposition = "completed"
	// ReplyDispositionContentFiltered marks explicit structured filter evidence
	// from a verified provider extension.
	ReplyDispositionContentFiltered ReplyDisposition = "content_filtered"
	// ReplyDispositionExcluded marks a terminal that cannot establish an
	// ordinary reply, such as cancellation, refusal, limits, failure, or an
	// unknown status.
	ReplyDispositionExcluded ReplyDisposition = "excluded"
)

// Valid reports whether the optional disposition is omitted or recognized.
func (d ReplyDisposition) Valid() bool {
	switch d {
	case "", ReplyDispositionCompleted, ReplyDispositionContentFiltered, ReplyDispositionExcluded:
		return true
	default:
		return false
	}
}

// AgentEventDataPromptHandoff marks a generation-bearing foreground-idle event
// whose provider and transport have attested that the next human prompt may
// take ownership before the held session/prompt RPC returns.
const AgentEventDataPromptHandoff = "prompt_handoff"

// AgentEventDataConfigurationCommandResult carries a transient result for a
// configuration command completed by this prompt generation.
const AgentEventDataConfigurationCommandResult = "configuration_result"

// Session status constants for EventTypeSessionStatus events.
const (
	SessionStatusResumed = "resumed"
	SessionStatusNew     = "new"
)

// AgentEvent is the message type streamed from the agent process.
// This represents agent-agnostic events. ACP session updates are normalized
// into this shape; agentctl also synthesizes lifecycle and diagnostic events
// (process exit, MCP attachment, permission cancellation) that never came from
// the agent.
//
// Stream endpoint: ws://.../api/v1/agent/events
type AgentEvent struct {
	RichOutput           *RichOutput                   `json:"rich_output_publication,omitempty"`
	ContinuationSafety   *ContinuationSafetySnapshot   `json:"continuation_safety,omitempty"`
	CapacityContinuation *CapacityContinuationSnapshot `json:"capacity_continuation,omitempty"`
	SessionNotice        *SessionNotice                `json:"session_notice,omitempty"`

	// Type identifies the event type. Use the EventType* constants for supported
	// values.
	Type string `json:"type"`
	// ProviderTurnEndEvidence marks an explicit provider terminal boundary.
	// Synthetic completion inferred from idle silence must leave it false.
	ProviderTurnEndEvidence bool `json:"provider_turn_end_evidence,omitempty"`

	// AttemptID identifies the recovery attempt that owns this callback. It is
	// assigned by lifecycle at the startup stream boundary and is immutable for
	// the lifetime of the callback.
	AttemptID string `json:"attempt_id,omitempty"`

	// SessionSettingsPolicy is host provenance for initial model/mode reports
	// emitted as part of session/load. Later explicit selector reports omit it.
	SessionSettingsPolicy     SessionSettingsPolicy `json:"session_settings_policy,omitempty"`
	SessionSettingsGeneration uint64                `json:"session_settings_generation,omitempty"`
	// SessionSettingsSourceGeneration is lifecycle-owned ordering for the
	// process startup that produced this event. It is never accepted from the
	// provider wire payload.
	SessionSettingsSourceGeneration uint64 `json:"-"`
	// ReplayPromptGeneration is set by lifecycle when it replays a held idle
	// report: the report only applies while that generation is current.
	ReplayPromptGeneration uint64 `json:"-"`

	// SessionID is the current session identifier.
	SessionID string `json:"session_id,omitempty"`

	// DeliveryStreamID identifies the durable agentctl event stream. It is
	// present only when the event crossed the retained delivery journal.
	DeliveryStreamID string `json:"delivery_stream_id,omitempty"`

	// DeliveryIncarnationID identifies the Kandev session incarnation that owns
	// the durable stream. It fences events from a replaced session owner.
	DeliveryIncarnationID string `json:"delivery_incarnation_id,omitempty"`

	// DeliveryHarnessGeneration identifies the native harness conversation that
	// produced the durable event. It fences late events after continuation.
	DeliveryHarnessGeneration uint64 `json:"delivery_harness_generation,omitempty"`

	// DeliverySequence is the committed sequence within DeliveryStreamID.
	// Consumers use it as a reconnect cursor, never as a product message ID.
	DeliverySequence uint64 `json:"delivery_sequence,omitempty"`

	// DeliveryAgeMS is the replay age stamped by agentctl from the journal
	// commit time. It is transport data and never part of the durable payload.
	DeliveryAgeMS int64 `json:"delivery_age_ms,omitempty"`

	// EventTime is the backend receipt-derived production time. It is backend
	// context and never serialized back onto the wire.
	EventTime time.Time `json:"-"`

	// DeliverySubmissionID links an event to the immutable prompt submission
	// when agentctl can establish that association.
	DeliverySubmissionID string `json:"delivery_submission_id,omitempty"`

	// DeliveryFence is a process-local synchronization callback carried on the
	// adapter update queue. The forwarding consumer calls it with nil once all
	// earlier events are committed, or with an error when it cannot certify
	// that position (for example after a failed write). It is never serialized.
	DeliveryFence func(certifyErr error) `json:"-"`

	// DetachedAtCommit is stamped on a terminal event when the instance had no
	// live backend stream at the moment agentctl committed it, and CommittedAt
	// is the agentctl clock at that moment.
	DetachedAtCommit bool       `json:"detached_at_commit,omitempty"`
	CommittedAt      *time.Time `json:"committed_at,omitempty"`

	// CancelCause is "offline_budget" when the offline budget cancelled the
	// turn; CancelDecidedAt is the time of that expiry decision.
	CancelCause     string     `json:"cancel_cause,omitempty"`
	CancelDecidedAt *time.Time `json:"cancel_decided_at,omitempty"`
	// DeliveryEventID is a stable producer identity for an observation that
	// can be retried after a lost acknowledgement. The journal stores it
	// beside the committed event so a retry cannot project twice.
	DeliveryEventID string `json:"delivery_event_id,omitempty"`

	// OperationID identifies an operation when the agent exposes an operation ID.
	// It may be empty when no operation ID is available.
	OperationID string `json:"operation_id,omitempty"`

	// PromptGeneration is the lifecycle-owned identity assigned when this
	// prompt was accepted. Terminal events and ownership-sensitive lifecycle
	// boundaries such as foreground-idle echo it so delayed events cannot be
	// attributed to a newer prompt on the same execution.
	PromptGeneration uint64 `json:"prompt_generation,omitempty"`

	// TurnID is the durable Kandev turn identity captured for terminal events.
	// It travels with the completion frame so consumers do not have to infer
	// ownership from cross-subject event ordering.
	TurnID string `json:"turn_id,omitempty"`

	// ReplyDisposition is host-generated presentation evidence for a terminal
	// prompt event. It is bound to the matching prompt generation by the
	// transport that observed the provider's terminal status.
	ReplyDisposition ReplyDisposition `json:"reply_disposition,omitempty"`

	// ConfigurationCommandResult is set only for the live prompt completion
	// that observed the result of this configuration command.
	ConfigurationCommandResult *ConfigurationCommandResult `json:"configuration_result,omitempty"`

	// ControlTurnID is the control-server-assigned turn identifier
	// (AC-EXECUTORS-SURVIVAL-004.1), stamped onto a terminal event at the
	// same point the control server retains it as that instance's turn
	// outcome (internal/agentctl/server/process.recordTerminalOutcome). Zero
	// means "not retained" -- the sequence that assigns it starts at 1
	// (instance.Manager.turnIDSeq). AC-EXECUTORS-SURVIVAL-004.4 requires the
	// dedup decision between a retrieved outcome and a live-delivered event
	// for the same turn to be made on this identifier, since it -- unlike
	// PromptGeneration -- travels on both observations and survives a
	// restart that resets the backend's own in-memory generation counter.
	ControlTurnID int64 `json:"control_turn_id,omitempty"`

	// Recovered marks an event re-applied from a retained outcome or durable
	// journal. It is backend context and never part of the wire payload.
	Recovered bool `json:"-"`
	// WakeupHoldReplay bypasses the held-wakeup guard while replaying events
	// after Kandev could not confirm that the agent process stopped.
	WakeupHoldReplay bool `json:"-"`
	// WakeupHoldGuarded records a lifecycle decision made before canonical
	// delivery projection.
	WakeupHoldGuarded bool `json:"-"`
	// WakeupHoldBlocked and WakeupHoldHistoryOnly preserve the guard outcome
	// until the event reaches its normal lifecycle callback.
	WakeupHoldBlocked     bool `json:"-"`
	WakeupHoldHistoryOnly bool `json:"-"`

	// ActivityAt is the observation time retained with a terminal outcome.
	// Recovery uses it instead of treating replay as newly observed activity.
	ActivityAt *time.Time `json:"activity_at,omitempty"`
	// RecoveredActivityAt is replay context, excluded from durable payload identity.
	RecoveredActivityAt *time.Time `json:"-"`

	// TrailingEvents carries adapter-internal follow-up events emitted by one
	// provider frame. It is never serialized or persisted directly.
	TrailingEvents []AgentEvent `json:"-"`

	// CanonicalMessageBaseID is the stable identity before segment-boundary
	// resolution. Retries always derive from this value, never a resolved ID.
	CanonicalMessageBaseID string `json:"canonical_message_base_id,omitempty"`

	// CanonicalMessageID is assigned by the backend inbox projector for output
	// events. It is stable across reconnects and is not a transport cursor.
	CanonicalMessageID string `json:"canonical_message_id,omitempty"`

	// CanonicalProjection marks an event whose canonical task message and inbox
	// cursor were committed before the event was published to consumers.
	CanonicalProjection bool `json:"canonical_projection,omitempty"`

	// CanonicalConversationReceipt is attached by the host after SQL commit.
	// It is never accepted from agent transport or persisted in the journal.
	CanonicalConversationReceipt json.RawMessage `json:"-"`

	// CanonicalMessageAppend tells lifecycle/UI consumers whether the stable
	// canonical message already existed when this event was projected.
	CanonicalMessageAppend bool `json:"canonical_message_append,omitempty"`

	// SettledToolUpdate marks a tool update positively attributed to a
	// completed turn. Consumers may persist its output, but it must not wake an
	// idle execution, refresh or complete a successor, or clean up active
	// successor work. It is local lifecycle provenance and never serialized.
	SettledToolUpdate bool `json:"-"`

	// ToolOriginResolved records that lifecycle or adapter ownership checks
	// already classified this event's turn origin. It is local provenance.
	ToolOriginResolved bool `json:"-"`

	// --- Message fields (for "message_chunk" type) ---

	// Text contains streaming text content from the agent.
	Text string `json:"text,omitempty"`
	// ProviderDiagnosticCandidate marks a high-confidence ACP provider
	// diagnostic that remains visible but is not ordinary model progress until
	// the terminal prompt error is correlated.
	ProviderDiagnosticCandidate bool `json:"provider_diagnostic_candidate,omitempty"`

	// ProtocolMessageID identifies the source-protocol message this chunk belongs to.
	// It is distinct from the Kandev message record ID used by downstream streaming.
	ProtocolMessageID string `json:"protocol_message_id,omitempty"`

	// ReplaceMessageContent applies this snapshot to the same protocol message.
	ReplaceMessageContent bool `json:"replace_message_content,omitempty"`

	// RetractedMessageIDs identifies Kandev transcript records owned by an
	// abandoned response attempt. It is populated only on response-attempt resets.
	RetractedMessageIDs []string `json:"retracted_message_ids,omitempty"`

	// --- Reasoning fields (for "reasoning" type) ---

	// ReasoningText contains full reasoning/chain-of-thought content.
	ReasoningText string `json:"reasoning_text,omitempty"`

	// ReasoningSummary contains a summarized version of reasoning (if available).
	ReasoningSummary string `json:"reasoning_summary,omitempty"`

	// --- Tool call fields (for "tool_call" and "tool_update" types) ---

	// ToolCallID uniquely identifies the tool invocation.
	ToolCallID string `json:"tool_call_id,omitempty"`

	// ParentToolCallID identifies the parent Task tool call when this event
	// comes from a subagent. Used for visual nesting in the UI.
	ParentToolCallID string `json:"parent_tool_call_id,omitempty"`

	// ToolName is the name of the tool being invoked.
	ToolName string `json:"tool_name,omitempty"`

	// ToolTitle is a human-readable title for the tool call.
	ToolTitle string `json:"tool_title,omitempty"`

	// ToolStatus indicates the current status: "started", "running", "completed", "error".
	ToolStatus string `json:"tool_status,omitempty"`
	// ToolStatusMissing retains ACP wire provenance. It crosses the agentctl
	// stream so the backend lifecycle boundary can use the same evidence as the
	// local turn finalizer when deciding whether an update starts a turn.
	ToolStatusMissing bool `json:"tool_status_missing,omitempty"`

	// ToolOutputBytes preserves legacy v1 receipt serialization, including explicit zero.
	// New producers leave this read-compatibility field unset.
	ToolOutputBytes *uint64 `json:"tool_output_bytes,omitempty"`

	// NormalizedPayload contains the normalized tool data as a typed discriminated union.
	// Provides typed access to tool parameters based on the Kind field.
	NormalizedPayload *NormalizedPayload `json:"normalized,omitempty"`

	// ShellOutput carries compact output only on a negotiated delivery stream.
	ShellOutput *ShellOutputPatch `json:"shell_output,omitempty"`

	// ShellOutputEligible is adapter-owned provenance for known output-only carriers.
	ShellOutputEligible bool `json:"-"`
	// ShellOutputHasContent preserves substantive output after duplicate carriers are removed.
	ShellOutputHasContent bool `json:"shell_output_has_content,omitempty"`

	// Diff contains unified diff content for file changes.
	// Populated when tools modify files, providing the aggregated diff.
	Diff string `json:"diff,omitempty"`

	// --- Plan fields (for "plan" and "agent_plan" types) ---

	// PlanEntries contains the agent's execution plan/task list.
	PlanEntries []PlanEntry `json:"plan_entries,omitempty"`

	// PlanContent contains rich markdown plan content (for "agent_plan" type).
	PlanContent string `json:"plan_content,omitempty"`

	// --- Error fields (for "error" type) ---

	// PromptFailureDisposition is host-generated evidence that distinguishes a
	// failed turn from a terminal execution failure. Provider payloads cannot
	// set this field directly.
	PromptFailureDisposition PromptFailureDisposition `json:"prompt_failure_disposition,omitempty"`

	// Error contains error message when Type is "error".
	Error string `json:"error,omitempty"`

	// Storage carries host-owned storage evidence for this error. It is never
	// populated from provider prose or tool output.
	Storage *DeliveryStorageDiagnostic `json:"storage,omitempty"`

	// ProviderError contains a validated, sanitized provider diagnostic for a
	// terminal error. Raw stderr never crosses this boundary.
	ProviderError *ProviderError `json:"provider_error,omitempty"`

	// MCPAttachment contains one safe observation from the MCP attachment
	// lifecycle when Type is EventTypeMCPAttachment.
	MCPAttachment *MCPAttachmentEvidence `json:"mcp_attachment,omitempty"`

	// MCPAttachmentAttempt starts a new backend-owned evidence timeline. It is
	// present only on the first EventTypeMCPAttachment event for an attempt.
	MCPAttachmentAttempt *MCPAttachmentAttempt `json:"mcp_attachment_attempt,omitempty"`

	// ContextCompaction carries validated native compaction evidence when Type
	// is EventTypeContextCompactionObservation.
	ContextCompaction *ContextCompactionObservation `json:"context_compaction,omitempty"`

	// --- Permission request fields (for "permission_request" type) ---
	// RequestID is the Kandev-generated identity for this exact request
	// generation. It is distinct from the provider-controlled PendingID.
	RequestID string `json:"request_id,omitempty"`

	// PendingID uniquely identifies this pending permission request.
	PendingID string `json:"pending_id,omitempty"`

	// PermissionTitle is a human-readable description of the action requiring permission.
	PermissionTitle string `json:"permission_title,omitempty"`

	// PermissionOptions contains the available permission choices.
	PermissionOptions []PermissionOption `json:"permission_options,omitempty"`

	// PermissionHumanInput marks a provider-native question that only a person
	// can answer. It is set by the host classification, never by the provider
	// wire payload, and automatic consumers must leave it pending.
	PermissionHumanInput bool `json:"permission_human_input,omitempty"`

	// PermissionBackground marks a request from a background subagent. It can
	// arrive with no foreground turn and must not open one.
	PermissionBackground bool `json:"permission_background,omitempty"`
	// PermissionParentToolCallID names the subagent call that owns the permission.
	// It does not affect routing or wakeup holds.
	PermissionParentToolCallID string `json:"permission_parent_tool_call_id,omitempty"`

	// RequestedModeID is set on a session_mode event only when Kandev asked for
	// a mode the agent did not end up in, or could not confirm. It is what makes
	// a clamped mode distinguishable from an applied one; empty means the
	// reported mode is exactly what was asked for.
	RequestedModeID string `json:"requested_mode_id,omitempty"`

	// AutoApprovedOptionID names the option Kandev already selected on the
	// user's behalf. When set, the request is a record rather than a prompt:
	// nobody needs to answer it, and the consumer must not treat the session
	// as waiting for input. Empty for a request that still needs an answer.
	AutoApprovedOptionID string `json:"auto_approved_option_id,omitempty"`
	// AutoApprovalPending means the selected option is only a proposal. The
	// backend must persist it before resolving the live request.
	AutoApprovalPending bool `json:"auto_approval_pending,omitempty"`

	// AutoApprovedOptionKind preserves the provider's selected allow semantics
	// alongside the option ID for durable permission history.
	AutoApprovedOptionKind string `json:"auto_approved_option_kind,omitempty"`

	// AutoApprovalSource identifies the Kandev policy that selected the option.
	AutoApprovalSource string `json:"auto_approval_source,omitempty"`

	// ActionType categorizes the action requiring approval.
	// Use ActionType* constants: "command", "file_write", "file_read", "network", "mcp_tool", "other".
	ActionType string `json:"action_type,omitempty"`

	// ActionDetails contains structured details about the action.
	ActionDetails map[string]any `json:"action_details,omitempty"`

	// --- Session status fields (for "session_status" type) ---

	// SessionStatus indicates whether the session was resumed or new.
	// Use SessionStatus* constants: "resumed", "new".
	SessionStatus string `json:"session_status,omitempty"`

	// --- Extension fields ---

	// Data contains raw protocol-specific extensions.
	Data map[string]any `json:"data,omitempty"`

	// --- Context window fields ---

	// ContextWindowSize is the total available tokens in the context window.
	ContextWindowSize int64 `json:"context_window_size,omitempty"`

	// ContextWindowUsed is the number of tokens currently consumed.
	ContextWindowUsed int64 `json:"context_window_used,omitempty"`

	// ContextWindowRemaining is the number of available tokens left.
	ContextWindowRemaining int64 `json:"context_window_remaining,omitempty"`

	// ContextEfficiency is the percentage utilization (0-100).
	ContextEfficiency float64 `json:"context_efficiency,omitempty"`

	// ContextWindowState carries explicit measurement presence for ACP samples:
	// known, used_unknown (known capacity, unknown use) or size_unknown
	// (missing capacity). It is absent for legacy producers.
	ContextWindowState string `json:"context_window_state,omitempty"`

	// ContextWindowPlugin marks a context reading observed by the OpenCode
	// integration plugin rather than a native ACP usage report.
	ContextWindowPlugin bool `json:"context_window_plugin,omitempty"`

	// --- Available commands fields (for "available_commands" type) ---

	// AvailableCommands contains the slash commands available from the agent.
	AvailableCommands []AvailableCommand `json:"available_commands,omitempty"`

	// --- Multimodal content fields ---

	// ContentBlocks contains multimodal content (images, audio, resource links, etc.).
	// Text-only messages still use the Text field for backward compatibility.
	ContentBlocks []ContentBlock `json:"content_blocks,omitempty"`

	// Role distinguishes user vs assistant messages (e.g., during session/load replay).
	// Values: "user", "assistant". Empty defaults to "assistant".
	Role string `json:"role,omitempty"`

	// --- Tool call content fields (for "tool_call" and "tool_update" types) ---

	// ToolCallContents contains rich content produced by a tool call (diffs, text, terminals).
	ToolCallContents []ToolCallContentItem `json:"tool_call_contents,omitempty"`

	// --- Rate limit fields (for "rate_limit" type) ---

	// RateLimitMessage contains a human-readable rate limit message from the API.
	RateLimitMessage string `json:"rate_limit_message,omitempty"`

	// LastMessageUUID is the UUID of the last committed message, used for --resume-session-at.
	LastMessageUUID string `json:"last_message_uuid,omitempty"`

	// --- Session mode fields (for "session_mode" type) ---

	// CurrentModeID is the active session mode identifier (e.g., "code", "ask", "architect").
	CurrentModeID string `json:"current_mode_id,omitempty"`

	// AvailableModes lists the modes the agent supports.
	AvailableModes []SessionModeInfo `json:"available_modes,omitempty"`

	// --- Agent capabilities fields (for "agent_capabilities" type) ---

	// SupportsImage indicates the agent natively supports image content blocks.
	SupportsImage bool `json:"supports_image"`

	// SupportsAudio indicates the agent natively supports audio content blocks.
	SupportsAudio bool `json:"supports_audio"`

	// SupportsEmbeddedContext indicates the agent supports embedded context.
	SupportsEmbeddedContext bool `json:"supports_embedded_context"`

	// SupportsPromptQueueing indicates the agent advertised that it accepts a
	// prompt while another prompt for the same session is still in flight. It is
	// the negotiated precondition for prompt handoff and mid-turn steering, and
	// does not by itself promise the agent will fold that prompt into the running
	// turn. See docs/specs/platform/requirements/mid-turn-steering.md.
	SupportsPromptQueueing bool `json:"supports_prompt_queueing"`

	// SupportsPromptSuggestions indicates this session asked an agent with
	// established native support for next-prompt suggestions. It is the
	// effective enablement value: support alone is not enough. Only such
	// sessions show suggestions.
	SupportsPromptSuggestions bool `json:"supports_prompt_suggestions,omitempty"`

	// NativePromptSuggestionsSupported reports provider support independently
	// of user preference and session scope. A new ACP producer emits an explicit
	// true or false; nil/absence means unknown from an older producer or another
	// transport. Consumers must not treat it as effective enablement.
	NativePromptSuggestionsSupported *bool `json:"native_prompt_suggestions_supported,omitempty"`

	// AuthMethods lists authentication methods from ACP initialize.
	AuthMethods []AuthMethodInfo `json:"auth_methods,omitempty"`

	// --- Session models fields (for "session_models" type) ---

	// CurrentModelID is the active model identifier.
	CurrentModelID string `json:"current_model_id,omitempty"`

	// FallbackModel carries the fallback model a session started on when
	// the configured start model was unavailable (session_model_fallback
	// events).
	FallbackModel string `json:"fallback_model,omitempty"`

	// ModelSelectionWarning carries the provider-neutral model decision made
	// before the session's first prompt.
	ModelSelectionWarning *ModelSelectionWarning `json:"model_selection_warning,omitempty"`

	// SessionModels lists models available in the ACP session.
	SessionModels []SessionModelInfo `json:"session_models,omitempty"`

	// ConfigOptions lists session configuration options from ACP _meta.
	ConfigOptions []ConfigOption `json:"config_options,omitempty"`

	// VerifiedConfigOptionIDs identifies options reported for CurrentModelID
	// when only part of the displayed catalog is verified.
	VerifiedConfigOptionIDs []string `json:"verified_config_option_ids,omitempty"`

	// ConfigBaselineCandidate carries an authoritative response snapshot for
	// lifecycle settlement without replacing the event's newer live options.
	ConfigBaselineCandidate []ConfigOption `json:"config_baseline_candidate,omitempty"`

	// OriginalConfigCandidate is the profile-settled model-adjacent state used
	// once to capture a task session's immutable original configuration. It is
	// emitted before runtime/workflow overrides are applied.
	OriginalConfigCandidate []ConfigOption `json:"original_config_candidate,omitempty"`

	// --- Session info fields ---

	// SessionTitle is the agent-provided human-readable ACP session title.
	SessionTitle string `json:"session_title,omitempty"`

	// TaskTitleCandidate marks a live SessionTitle from an agent whose titles are
	// qualified to name the task. It never marks an echo of a local rename.
	TaskTitleCandidate bool `json:"task_title_candidate,omitempty"`

	// SessionUpdatedAt is the provider-reported ISO 8601 last activity timestamp.
	SessionUpdatedAt string `json:"session_updated_at,omitempty"`

	// SessionMeta contains opaque ACP _meta from session_info_update.
	SessionMeta map[string]any `json:"session_meta,omitempty"`

	// --- Usage fields (attached to "complete" event) ---

	// Usage contains token usage stats from the prompt response.
	Usage *PromptUsage `json:"usage,omitempty"`

	// UsageObservation is one immutable native response measurement or a
	// documented estimated turn fallback.
	UsageObservation *NativeUsageObservation `json:"usage_observation,omitempty"`

	// --- Background work fields (for "background_work_updated" and "background_work_output") ---

	// BackgroundWork contains a normalized workload observation.
	BackgroundWork *WorkloadRunObservation `json:"background_work,omitempty"`

	// ReplayShellExits carries confirmed outcomes for previously recorded shells.
	ReplayShellExits map[string]ReplayShellExit `json:"replay_shell_exits,omitempty"`

	// BackgroundWorkOutput contains an incremental output stream chunk.
	BackgroundWorkOutput *WorkloadOutputChunk `json:"background_work_output,omitempty"`
}

// NativeUsageObservation identifies the native protocol scope for one usage
// row. Provider identifiers never replace Kandev task, session, or turn IDs.
type NativeUsageObservation struct {
	SchemaVersion            int    `json:"schema_version"`
	Source                   string `json:"source"`
	ProviderAccountID        string `json:"provider_account_id,omitempty"`
	ProviderEpoch            string `json:"provider_epoch,omitempty"`
	ProviderThreadID         string `json:"provider_thread_id"`
	ProviderTurnID           string `json:"provider_turn_id"`
	ProviderResponseID       string `json:"provider_response_id,omitempty"`
	Scope                    string `json:"scope"`
	Completeness             string `json:"completeness"`
	Model                    string `json:"model,omitempty"`
	ReasoningOutputTokens    *int64 `json:"reasoning_output_tokens,omitempty"`
	ReportedCacheWriteTokens *int64 `json:"reported_cache_write_tokens,omitempty"`
	ReportedTotalTokens      *int64 `json:"reported_total_tokens,omitempty"`
	PriceSuppressed          bool   `json:"price_suppressed,omitempty"`
}

// ModelSelectionWarning is the structured, provider-neutral explanation for
// continuing with an executor model other than the saved profile request.
type ModelSelectionWarning struct {
	Kind              string `json:"kind"`
	DecisionID        string `json:"decision_id,omitempty"`
	Reason            string `json:"reason"`
	RequestedModel    string `json:"requested_model,omitempty"`
	EffectiveModel    string `json:"effective_model,omitempty"`
	FallbackModel     string `json:"fallback_model,omitempty"`
	AgentID           string `json:"agent_id,omitempty"`
	ExecutorType      string `json:"executor_type,omitempty"`
	ExecutorProfileID string `json:"executor_profile_id,omitempty"`
}

// PlanEntry represents an entry in the agent's execution plan.
type PlanEntry struct {
	// Description is the content/description of the task.
	Description string `json:"description,omitempty"`

	// Status indicates task status: "pending", "in_progress", "completed", "failed", "cancelled".
	Status string `json:"status,omitempty"`

	// Priority indicates relative importance.
	Priority string `json:"priority,omitempty"`
}

// AvailableCommand represents a slash command available from the agent.
type AvailableCommand struct {
	// Name is the command name (e.g., "draftpr", "commit").
	Name string `json:"name"`

	// Kind identifies a command only when the provider contract supplies a known classification.
	Kind string `json:"kind,omitempty"`

	// Action carries a recognized provider action without exposing raw provider metadata.
	Action *AvailableCommandAction `json:"action,omitempty"`

	// Description is a human-readable description of the command.
	Description string `json:"description,omitempty"`

	// InputHint is a hint displayed when the command expects additional input.
	InputHint string `json:"input_hint,omitempty"`
}

// AvailableCommandAction is a validated, provider-neutral action supported by the composer.
type AvailableCommandAction struct {
	Kind       string `json:"kind"`
	ConfigID   string `json:"config_id"`
	Value      string `json:"value"`
	ResetValue string `json:"reset_value"`
}

// ContentBlock represents a multimodal content block from the agent.
// Supports text, image, audio, resource_link, and resource types.
type ContentBlock struct {
	// Type identifies the content block type: "text", "image", "audio", "resource_link", "resource".
	Type string `json:"type"`

	// Text contains text content (for "text" type).
	Text string `json:"text,omitempty"`

	// Data contains base64-encoded binary data (for "image" and "audio" types).
	Data string `json:"data,omitempty"`

	// MimeType identifies the media type (for "image", "audio", "resource_link" types).
	MimeType string `json:"mime_type,omitempty"`

	// URI is the resource location (for "image", "resource_link" types).
	URI string `json:"uri,omitempty"`

	// Name identifies the resource (for "resource_link" type).
	Name string `json:"name,omitempty"`

	// Title is a human-readable title (for "resource_link" type).
	Title string `json:"title,omitempty"`

	// Description provides additional context (for "resource_link" type).
	Description string `json:"description,omitempty"`

	// Size is the resource size in bytes (for "resource_link" type).
	Size *int `json:"size,omitempty"`
}

// SessionModeInfo represents an available session mode from ACP.
type SessionModeInfo struct {
	// ID is the mode identifier (e.g., "code", "ask", "architect").
	ID string `json:"id"`

	// Name is a human-readable name for the mode.
	Name string `json:"name"`

	// Description provides additional context about the mode.
	Description string `json:"description,omitempty"`
}

// SessionModelInfo represents a model available in an ACP session.
type SessionModelInfo struct {
	// ModelID is the model identifier.
	ModelID string `json:"model_id"`

	// Name is a human-readable model name.
	Name string `json:"name"`

	// Description provides additional context about the model.
	Description string `json:"description,omitempty"`

	// UsageMultiplier is the normalized pricing multiplier (e.g., "1x", "3x").
	UsageMultiplier string `json:"usage_multiplier,omitempty"`

	// Meta contains raw _meta from the agent for agent-specific rendering.
	Meta map[string]any `json:"meta,omitempty"`
}

// SessionModelState is the synchronous model snapshot returned with a newly
// created or loaded session. It lets lifecycle callers apply a saved model
// before the asynchronous session_models stream event is dispatched.
type SessionModelState struct {
	SessionID                 string             `json:"session_id,omitempty"`
	CurrentModelID            string             `json:"current_model_id,omitempty"`
	Models                    []SessionModelInfo `json:"models,omitempty"`
	ConfigOptions             []ConfigOption     `json:"config_options,omitempty"`
	SessionSettingsGeneration uint64             `json:"session_settings_generation,omitempty"`
	// ConfigOptionsComplete means the report accounts for every option for CurrentModelID.
	ConfigOptionsComplete   bool     `json:"config_options_complete,omitempty"`
	VerifiedConfigOptionIDs []string `json:"verified_config_option_ids,omitempty"`
	// ConfigOptionsSettled distinguishes a complete empty provider snapshot
	// from the transient empty state sent before startup settles.
	ConfigOptionsSettled     bool `json:"config_options_settled,omitempty"`
	ConfigOptionsDisplayOnly bool `json:"config_options_display_only,omitempty"`
}

// AuthMethodInfo represents an authentication method from ACP initialize.
type AuthMethodInfo struct {
	// ID is the auth method identifier.
	ID string `json:"id"`

	// Name is a human-readable name for the auth method.
	Name string `json:"name"`

	// Description provides additional context.
	Description string `json:"description,omitempty"`

	// TerminalAuth contains normalized terminal-based auth info from _meta.
	TerminalAuth *TerminalAuth `json:"terminal_auth,omitempty"`

	// Meta contains raw _meta from the agent.
	Meta map[string]any `json:"meta,omitempty"`
}

// TerminalAuth contains normalized terminal-based authentication info.
type TerminalAuth struct {
	// Command is the CLI command to run (e.g., "copilot").
	Command string `json:"command"`

	// Args are the command arguments (e.g., ["auth", "login"]).
	Args []string `json:"args,omitempty"`

	// Label is a human-readable description of the auth action.
	Label string `json:"label,omitempty"`
}

// ConfigOption represents a session configuration option from ACP _meta.
type ConfigOption struct {
	// Type is the option type: "select", "toggle", etc.
	Type string `json:"type"`

	// ID is the option identifier (e.g., "mode", "model", "reasoning_effort").
	ID string `json:"id"`

	// Name is a human-readable name.
	Name string `json:"name"`

	// Description is optional provider-supplied guidance for the option.
	Description string `json:"description,omitempty"`

	// CurrentValue is the currently selected value.
	CurrentValue string `json:"current_value"`

	// Category groups related options.
	Category string `json:"category,omitempty"`

	// Options lists the selectable values.
	Options []ConfigOptionValue `json:"options,omitempty"`

	// Catalog carries the provider's bounded group structure and verified
	// composition bindings. Options stays the flat compatibility projection.
	Catalog *modelcatalog.Catalog `json:"catalog,omitempty"`

	// Advertised marks an option the agent sent as an ACP config option, as
	// opposed to one synthesized from metadata. It stays inside agentctl.
	Advertised bool `json:"-"`
}

// ConfigOptionValue represents a selectable value for a ConfigOption.
type ConfigOptionValue struct {
	// Value is the option value.
	Value string `json:"value"`

	// Name is a human-readable label.
	Name string `json:"name"`

	// Description is optional provider-supplied guidance for the value.
	Description string `json:"description,omitempty"`
}

// PromptUsage contains token usage info from an ACP prompt response.
//
// ThoughtTokens is emitted by opencode-acp (reasoning models). It is
// captured for forward use but does not feed the pricing math today.
//
// ProviderReportedCostSubcents is the CLI's own USD cost for the turn
// (claude-acp emits this on usage_update.cost.amount; opencode-acp
// sometimes emits 0 on BYOK). The amount is stored as int64 hundredths
// of a cent (amount_usd * 10000). When > 0 the office subscriber records
// it verbatim and skips the models.dev pricing lookup.
//
// Estimated is true when the token counts do not represent an
// authoritative per-turn measurement: either the adapter synthesised them
// (e.g. codex-acp's cumulative-delta inference when no typed usage frame
// is present at all — fallbackUsageForNilTypedUsage in
// server/adapter/transport/acp/adapter_prompt.go), or the typed frame
// itself is scoped to less than the whole turn (codex-acp's usage field is
// hardcoded to the LAST model request of a multi-request turn, not a
// per-turn total — see normalizeCodexPromptUsage in
// server/adapter/transport/acp/dialect_codex.go). Rows flagged estimated
// still count toward budget totals at face value per
// docs/specs/office/requirements/costs.md.
type PromptUsage struct {
	InputTokens  int64 `json:"input_tokens"`
	OutputTokens int64 `json:"output_tokens"`

	// OutputTokensPresent distinguishes an observed zero from a missing
	// output-token sample. Adapters set it false when they cannot observe output
	// tokens, such as the context-occupancy fallback. It is always serialized so
	// downstream consumers can distinguish false from a legacy missing field.
	OutputTokensPresent bool `json:"output_tokens_present"`

	CachedReadTokens  int64 `json:"cached_read_tokens,omitempty"`
	CachedWriteTokens int64 `json:"cached_write_tokens,omitempty"`
	ThoughtTokens     int64 `json:"thought_tokens,omitempty"`
	// ReasoningOutputTokens is a non-additive detail for providers that include
	// reasoning inside OutputTokens. It never adds to totals or prices.
	ReasoningOutputTokens        *int64 `json:"reasoning_output_tokens,omitempty"`
	TotalTokens                  int64  `json:"total_tokens"`
	ProviderReportedCostSubcents int64  `json:"provider_reported_cost_subcents,omitempty"`
	// ProviderReportedCostPresent distinguishes an explicit provider-reported
	// zero from a missing cost sample. Providers can legitimately report zero
	// for BYOK/free turns, and that value must still suppress list-price
	// estimation downstream.
	ProviderReportedCostPresent bool `json:"provider_reported_cost_present,omitempty"`
	Estimated                   bool `json:"estimated,omitempty"`
	// PriceSuppressed marks a native measurement whose input categories do
	// not map to the ledger's reviewed pricing components.
	PriceSuppressed bool `json:"price_suppressed,omitempty"`

	// ProviderReportedCostCumulativeSubcents carries an absolute cumulative
	// provider cost reading for a verified counter. It is only authoritative
	// when ProviderReportedCostCumulativePresent is true; zero is a valid
	// reading. The accepted ledger derives spend by subtracting the durable
	// high-water checkpoint, never the adapter-local baseline.
	ProviderReportedCostCumulativeSubcents int64  `json:"provider_reported_cost_cumulative_subcents,omitempty"`
	ProviderReportedCostCumulativePresent  bool   `json:"provider_reported_cost_cumulative_present,omitempty"`
	CostCurrency                           string `json:"cost_currency,omitempty"`
	CounterKey                             string `json:"counter_key,omitempty"`
	CounterMode                            string `json:"counter_mode,omitempty"`
	CounterEpoch                           string `json:"counter_epoch,omitempty"`
	CounterStartMode                       string `json:"counter_start_mode,omitempty"`
	CounterBaselinePresent                 bool   `json:"counter_baseline_present,omitempty"`
	CounterBaselineSubcents                int64  `json:"counter_baseline_subcents,omitempty"`
	CounterGapReason                       string `json:"counter_gap_reason,omitempty"`
	UsageTransport                         string `json:"usage_transport,omitempty"`
	UsageLifecycle                         string `json:"usage_lifecycle,omitempty"`
	CorrelationID                          string `json:"correlation_id,omitempty"`
}

// ToolCallContentItem represents a content item produced by a tool call.
// This is a discriminated union: exactly one of Content, Diff, or Terminal fields will be set.
type ToolCallContentItem struct {
	// Type identifies the variant: "content", "diff", or "terminal".
	Type string `json:"type"`

	// Content is a standard content block (text, image, resource). Set when Type is "content".
	Content *ContentBlock `json:"content,omitempty"`

	// Diff fields are set when Type is "diff".
	Path    string  `json:"path,omitempty"`
	OldText *string `json:"old_text,omitempty"` // nil for new files
	NewText string  `json:"new_text,omitempty"`

	// TerminalID is set when Type is "terminal".
	TerminalID string `json:"terminal_id,omitempty"`
}
