package streams

import (
	"encoding/json"
	"time"
)

// WorkloadOutputNone declares that a provider exposes no workload output.
const WorkloadOutputNone = "none"

// WorkloadKind identifies the normalized category of a background workload.
type WorkloadKind string

const (
	WorkloadKindShell    WorkloadKind = "shell"
	WorkloadKindSubagent WorkloadKind = "subagent"
	WorkloadKindMonitor  WorkloadKind = "monitor"
	WorkloadKindCustom   WorkloadKind = "custom"
	WorkloadKindUnknown  WorkloadKind = "unknown"
)

// NormalizeWorkloadKind maps arbitrary provider strings to a known WorkloadKind.
func NormalizeWorkloadKind(k string) WorkloadKind {
	switch WorkloadKind(k) {
	case WorkloadKindShell, WorkloadKindSubagent, WorkloadKindMonitor, WorkloadKindCustom:
		return WorkloadKind(k)
	default:
		return WorkloadKindUnknown
	}
}

// RunState represents the lifecycle status of a background workload execution.
type RunState string

const (
	RunStateRunning     RunState = "running"
	RunStateWaiting     RunState = "waiting"
	RunStateCompleted   RunState = "completed"
	RunStateFailed      RunState = "failed"
	RunStateInterrupted RunState = "interrupted"
	RunStateEnded       RunState = "ended"
	RunStateUnknown     RunState = "unknown"
)

// TerminalRunStates lists every final RunState.
var TerminalRunStates = []RunState{RunStateCompleted, RunStateFailed, RunStateInterrupted, RunStateEnded}

// IsTerminal reports whether the RunState is final.
func (s RunState) IsTerminal() bool {
	for _, terminal := range TerminalRunStates {
		if s == terminal {
			return true
		}
	}
	return false
}

// WorkloadActionKind identifies an action that can be executed on a workload.
type WorkloadActionKind string

const SessionActionWakeups WorkloadActionKind = "wakeups"

// Wakeup control commands and states are shared by the task API and agentctl.
const (
	WakeupInspect   = "inspect"
	WakeupEnabled   = "enabled"
	WakeupPaused    = "paused"
	WakeupAvailable = "available"
	WakeupNone      = "none"
	WakeupAllow     = "allow"
	WakeupResume    = "resume"
)

const (
	WorkloadActionStop       WorkloadActionKind = "stop"
	WorkloadActionInterrupt  WorkloadActionKind = "interrupt"
	WorkloadActionWriteInput WorkloadActionKind = "write_input"
	WorkloadActionCloseInput WorkloadActionKind = "close_input"
)

// ActionAvailabilityReason explains why an action cannot currently be executed.
type ActionAvailabilityReason string

const (
	ActionReasonUnsupported      ActionAvailabilityReason = "unsupported"
	ActionReasonDisconnected     ActionAvailabilityReason = "disconnected"
	ActionReasonNotRunning       ActionAvailabilityReason = "not_running"
	ActionReasonOwnershipUnknown ActionAvailabilityReason = "ownership_unknown"
	ActionReasonOperationPending ActionAvailabilityReason = "operation_pending"
)

// ActionCapability expresses whether an action is supported and available.
type ActionCapability struct {
	Supported bool   `json:"supported"`
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

// WorkloadCapabilities defines the observable data and action operations supported by a provider.
type WorkloadCapabilities struct {
	Discovery         string                                  `json:"discovery"` // "snapshot" | "events_only"
	Output            string                                  `json:"output"`    // "stream" | "snapshot" | "none"
	Transcript        bool                                    `json:"transcript"`
	Parentage         bool                                    `json:"parentage"`
	ReasoningSummary  bool                                    `json:"reasoning_summary"`
	AttributableUsage bool                                    `json:"attributable_usage"`
	Actions           map[WorkloadActionKind]ActionCapability `json:"actions,omitempty"`
}

// Command wait states shared by the provider, journal and task projection.
const (
	CommandWaitLive      = "live"
	CommandWaitLost      = "lost"
	CommandWaitCancelled = "cancelled"
	CommandWaitConsumed  = "consumed"
	CommandWaitExited    = "exited"
	CommandWaitConfirmed = "confirmed"
	CommandWaitRetired   = "retired"
	CommandWaitManual    = "manual"
)

// WorkloadRunObservation captures a normalized observation of a background workload and run.
type WorkloadRunObservation struct {
	CommandConfirmed  int64                `json:"command_confirmed,omitempty"`
	CommandWait       string               `json:"command_wait,omitempty"`
	CommandGeneration uint64               `json:"command_generation,omitempty"`
	SessionID         string               `json:"session_id,omitempty"`
	WorkID            string               `json:"work_id"`
	RunID             string               `json:"run_id,omitempty"`
	Kind              WorkloadKind         `json:"kind"`
	Title             string               `json:"title"`
	Command           string               `json:"command,omitempty"`
	State             RunState             `json:"state"`
	ParentWorkID      string               `json:"parent_work_id,omitempty"`
	OriginTurnID      string               `json:"origin_turn_id,omitempty"`
	SourceMessageID   string               `json:"source_message_id,omitempty"`
	SourceCallID      string               `json:"source_call_id,omitempty"`
	ExitCode          *int                 `json:"exit_code,omitempty"`
	Capabilities      WorkloadCapabilities `json:"capabilities"`
	Output            string               `json:"output,omitempty"`
	OutputTruncated   bool                 `json:"output_truncated,omitempty"`
	OutputOffset      int64                `json:"output_offset,omitempty"`
	StartedAt         *time.Time           `json:"started_at,omitempty"`
	FinishedAt        *time.Time           `json:"finished_at,omitempty"`
	Revision          int64                `json:"revision"`
	// ReplacedWorkIDs lists retired workload identities consolidated into this
	// projection. It travels only with live publications and is never stored.
	ReplacedWorkIDs []string `json:"replaced_work_ids,omitempty"`
	// LaunchOnly marks an identified launch whose liveness the provider could
	// not verify. It is in-process evidence for the writer's precedence rule;
	// the durable row records the resulting Unknown state and the adapter's
	// Unverified marker in its source transcript.
	LaunchOnly bool `json:"-"`
	// SourceAgentID, SourceNativeSessionID, and SourceVerified carry the
	// enclosing stream event's provider evidence to the in-process persistence
	// boundary. They are never serialized or persisted.
	SourceAgentID         string `json:"-"`
	SourceNativeSessionID string `json:"-"`
	SourceVerified        bool   `json:"-"`
}

func (o WorkloadRunObservation) GetSessionID() string {
	return o.SessionID
}

// HasWorkloadCapabilityDeclaration reports whether an adapter supplied a
// verified capability declaration instead of the contract's zero value.
func (c WorkloadCapabilities) HasDeclaration() bool {
	return c.Discovery != ""
}

// WorkloadActionableState reports whether a workload in state may accept a
// control now. Unknown, disconnected, and terminal states are not actionable.
func WorkloadActionableState(state RunState) bool {
	return state == RunStateRunning || state == RunStateWaiting
}

// ApplyWorkloadActionAvailability keeps static support but clears dynamic
// availability for a state that cannot accept a control.
func ApplyWorkloadActionAvailability(c WorkloadCapabilities, state RunState) WorkloadCapabilities {
	if WorkloadActionableState(state) || len(c.Actions) == 0 {
		return c
	}
	actions := make(map[WorkloadActionKind]ActionCapability, len(c.Actions))
	for kind, capability := range c.Actions {
		capability.Available = false
		actions[kind] = capability
	}
	c.Actions = actions
	return c
}

// EncodeWorkloadCapabilities serializes an adapter declaration for durable
// storage. An empty declaration encodes as an empty string.
func EncodeWorkloadCapabilities(c WorkloadCapabilities) string {
	if !c.HasDeclaration() {
		return ""
	}
	encoded, err := json.Marshal(c)
	if err != nil {
		return ""
	}
	return string(encoded)
}

// DecodeWorkloadCapabilities parses a stored declaration. It reports false for
// absent or malformed evidence so readers fall back to unavailable.
func DecodeWorkloadCapabilities(raw string) (WorkloadCapabilities, bool) {
	if raw == "" {
		return WorkloadCapabilities{}, false
	}
	var c WorkloadCapabilities
	if err := json.Unmarshal([]byte(raw), &c); err != nil || !c.HasDeclaration() {
		return WorkloadCapabilities{}, false
	}
	return c, true
}

// BackgroundWorkSnapshot captures the full collection of workloads for a session at a moment in time.
type BackgroundWorkSnapshot struct {
	Workloads  []WorkloadRunObservation `json:"workloads"`
	CapturedAt time.Time                `json:"captured_at"`
}

// BackgroundWorkActionRequest is a request to perform an action on a workload.
type BackgroundWorkActionRequest struct {
	WorkID      string             `json:"work_id"`
	RunID       string             `json:"run_id,omitempty"`
	Action      WorkloadActionKind `json:"action"`
	Data        string             `json:"data,omitempty"`
	OperationID string             `json:"operation_id,omitempty"`
}

// BackgroundWorkActionResponse is the result of performing an action on a workload.
type BackgroundWorkActionResponse struct {
	Wakeups   string             `json:"wakeups,omitempty"`
	Success   bool               `json:"success"`
	WorkID    string             `json:"work_id"`
	RunID     string             `json:"run_id,omitempty"`
	Action    WorkloadActionKind `json:"action"`
	Error     string             `json:"error,omitempty"`
	Uncertain bool               `json:"uncertain,omitempty"`
}

// WorkloadOutputChunk carries an incremental log or output stream chunk for a workload.
type WorkloadOutputChunk struct {
	SessionID string `json:"session_id,omitempty"`
	WorkID    string `json:"work_id"`
	RunID     string `json:"run_id,omitempty"`
	Chunk     string `json:"chunk"`
	Offset    int64  `json:"offset"`
	Truncated bool   `json:"truncated,omitempty"`
	Stream    string `json:"stream,omitempty"` // "stdout" | "stderr"
}

func (c WorkloadOutputChunk) GetSessionID() string {
	return c.SessionID
}

// ReplayShellExit can settle an existing shell but cannot establish background membership.
type ReplayShellExit struct {
	State    RunState `json:"state"`
	ExitCode *int     `json:"exit_code,omitempty"`
}
