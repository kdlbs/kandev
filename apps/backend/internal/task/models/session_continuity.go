package models

import (
	"encoding/json"
	"time"

	"github.com/kandev/kandev/internal/common/processidentity"
)

const (
	SessionMetaKeyAgentDeliveryRecovery     = "agent_delivery_recovery"
	SessionMetaKeyRecoveryNoticePending     = "session_recovery_notice_pending"
	SessionMetaKeyDeliveryPromptTurnBinding = "delivery_prompt_turn_binding"
	// SessionMetaKeyDeliveryJournalDamage names the delivery stream whose
	// journal was found damaged, until an explicit Resume has replaced it.
	SessionMetaKeyDeliveryJournalDamage = "delivery_journal_damage"
	// SessionMetaKeyRemoteResourceAbsent records the agent execution whose
	// remote resource absence was positively confirmed by recovery. The value
	// is the execution ID; a successor execution never inherits the marker.
	SessionMetaKeyRemoteResourceAbsent = "remote_resource_absent"
	// SessionMetaKeyOfflineBudgetPause records the durable terminal outcome
	// written when the offline budget cancels a turn. A later normal terminal
	// clears it.
	SessionMetaKeyOfflineBudgetPause = "offline_budget_pause"
)

// OfflineBudgetPause identifies the stamped offline-budget terminal for one
// session. It is persisted only after the matching paused status record exists.
type OfflineBudgetPause struct {
	Episode   string    `json:"episode"`
	DecidedAt time.Time `json:"decided_at"`
}

// LoadOfflineBudgetPause decodes the persisted pause marker, tolerating the
// generic map shapes produced by metadata JSON hydration.
func LoadOfflineBudgetPause(metadata map[string]interface{}) (OfflineBudgetPause, bool) {
	if metadata == nil {
		return OfflineBudgetPause{}, false
	}
	raw, ok := metadata[SessionMetaKeyOfflineBudgetPause]
	if !ok || raw == nil {
		return OfflineBudgetPause{}, false
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return OfflineBudgetPause{}, false
	}
	var pause OfflineBudgetPause
	if err := json.Unmarshal(encoded, &pause); err != nil || pause.Episode == "" || pause.DecidedAt.IsZero() {
		return OfflineBudgetPause{}, false
	}
	return pause, true
}

const (
	AgentDeliveryRecoveryReconnecting = "reconnecting"
	AgentDeliveryRecoveryUncertain    = "uncertain"
	AgentDeliveryRecoveryRecovered    = "recovered"
	AgentDeliveryRecoverySettled      = "settled"
	AgentDeliveryRecoveryContinued    = "continued"
	AgentDeliveryRecoveryRestored     = "restored"
)

const (
	SilentRestoreStagePrepared           = "prepared"
	SilentRestoreStageCandidateAllocated = "candidate_allocated"
	SilentRestoreStageCandidateLaunching = "candidate_launching"
	SilentRestoreStageCandidateDead      = "candidate_dead"
	SilentRestoreStageTerminal           = "terminal"

	SilentRestoreAction          = "silent_restart_restore"
	SilentRestoreOutcomePending  = "pending"
	SilentRestoreOutcomeRestored = "restored"
	SilentRestoreOutcomeBlocked  = "blocked"
)

// AgentDeliveryRecovery is the persisted UI and admission snapshot for one
// immutable prompt whose transport is being reconciled or whose outcome is
// uncertain. Revision is assigned by the repository's compare-and-set write.
type AgentDeliveryRecovery struct {
	OriginalRuntime   processidentity.Identity               `json:"original_runtime,omitempty"`
	Phase             string                                 `json:"phase"`
	Revision          int64                                  `json:"revision"`
	SessionID         string                                 `json:"session_id"`
	AgentExecutionID  string                                 `json:"agent_execution_id"`
	SubmissionID      string                                 `json:"submission_id"`
	StreamID          string                                 `json:"stream_id"`
	IncarnationID     string                                 `json:"incarnation_id"`
	HarnessGeneration int64                                  `json:"harness_generation"`
	PromptGeneration  uint64                                 `json:"prompt_generation"`
	Message           string                                 `json:"message,omitempty"`
	Reconstruction    *AgentDeliveryReconstructionProvenance `json:"reconstruction,omitempty"`
	HistoryGap        *AgentDeliveryHistoryGap               `json:"history_gap,omitempty"`
	UpdatedAt         time.Time                              `json:"updated_at"`
}

// AgentDeliveryPromptTurnBinding pins one durable prompt to its original
// process and transcript turn while an executor session is restored.
type AgentDeliveryPromptTurnBinding struct {
	OriginalRuntime   processidentity.Identity `json:"original_runtime"`
	PromptGeneration  uint64                   `json:"prompt_generation"`
	TaskID            string                   `json:"task_id"`
	SessionID         string                   `json:"session_id"`
	ExecutionID       string                   `json:"execution_id"`
	IncarnationID     string                   `json:"incarnation_id"`
	HarnessGeneration uint64                   `json:"harness_generation"`
	StreamID          string                   `json:"stream_id"`
	SubmissionID      string                   `json:"submission_id"`
	TurnID            string                   `json:"turn_id"`
}

// RecoveryNoticeSourceIdentity returns the stable JSON tuple for an
// interruption notice. It deliberately excludes mutable recovery state.
func RecoveryNoticeSourceIdentity(recovery AgentDeliveryRecovery) string {
	identity, _ := json.Marshal(struct {
		SessionID         string `json:"session_id"`
		IncarnationID     string `json:"incarnation_id"`
		HarnessGeneration int64  `json:"harness_generation"`
		SubmissionID      string `json:"submission_id"`
	}{
		SessionID: recovery.SessionID, IncarnationID: recovery.IncarnationID,
		HarnessGeneration: recovery.HarnessGeneration, SubmissionID: recovery.SubmissionID,
	})
	return string(identity)
}

// ParseRecoveryNoticeSourceIdentity decodes a persisted interruption notice
// identity and rejects non-canonical encodings.
func ParseRecoveryNoticeSourceIdentity(identity string) (AgentDeliveryRecovery, bool) {
	var source AgentDeliveryRecovery
	if err := json.Unmarshal([]byte(identity), &source); err != nil || RecoveryNoticeSourceIdentity(source) != identity {
		return AgentDeliveryRecovery{}, false
	}
	return source, true
}

// AgentDeliveryReconstructionProvenance records the retained journal evidence
// that justified restoring a missing canonical submission association.
type AgentDeliveryReconstructionProvenance struct {
	SourceSessionID           string    `json:"source_session_id"`
	SourceIncarnationID       string    `json:"source_incarnation_id"`
	SourceHarnessGeneration   int64     `json:"source_harness_generation"`
	SourceStreamID            string    `json:"source_stream_id"`
	PayloadHash               string    `json:"payload_hash"`
	ObservedState             string    `json:"observed_state"`
	SourceStreamHighWater     int64     `json:"source_stream_high_water"`
	SourceStreamAcknowledged  int64     `json:"source_stream_acknowledged"`
	SourceStreamFirstRetained int64     `json:"source_stream_first_retained"`
	ProcessIdentityKnown      bool      `json:"process_identity_known"`
	ProcessTerminated         *bool     `json:"process_terminated,omitempty"`
	ReconstructedAt           time.Time `json:"reconstructed_at"`
}

// AgentDeliveryReconstructionRequest is the validated owner snapshot passed
// to the transaction that restores one retained prompt's canonical association.
type AgentDeliveryReconstructionRequest struct {
	// Retirement evidence is verified through the authenticated runtime before
	// these immutable canonical snapshots are checked under the SQL write lock.
	VerifiedRetiredSubmissions []AgentDeliverySubmission
	// ExistingSubmissionOnly repairs presentation from a canonical SQL row and
	// cannot insert a missing submission or infer a user-message association.
	ExistingSubmissionOnly    bool
	TaskID                    string
	SessionID                 string
	IncarnationID             string
	HarnessGeneration         int64
	ExpectedExecutionID       string
	ExpectedSessionState      TaskSessionState
	ExpectedWorkspacePath     string
	NativeSessionID           string
	MessageID                 string
	PromptTurnBinding         *AgentDeliveryPromptTurnBinding
	ExpectedBlock             SessionRecoveryBlock
	SourceStreamHighWater     int64
	SourceStreamAcknowledged  int64
	SourceStreamFirstRetained int64
	ExpectedCursor            *AgentDeliveryCursor
	Submission                AgentDeliverySubmission
	Recovery                  AgentDeliveryRecovery
}

// AgentDeliveryReconstructionResult reports the committed recovery identity.
// It intentionally contains no prompt payload.
type AgentDeliveryReconstructionResult struct {
	Inserted bool
	Recovery AgentDeliveryRecovery
	Block    SessionRecoveryBlock
}

// LoadAgentDeliveryRecovery decodes the typed recovery view from session
// metadata while tolerating the map shapes produced by JSON hydration.
func LoadAgentDeliveryRecovery(metadata map[string]interface{}) (AgentDeliveryRecovery, bool) {
	if metadata == nil {
		return AgentDeliveryRecovery{}, false
	}
	raw, ok := metadata[SessionMetaKeyAgentDeliveryRecovery]
	if !ok || raw == nil {
		return AgentDeliveryRecovery{}, false
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return AgentDeliveryRecovery{}, false
	}
	var recovery AgentDeliveryRecovery
	if err := json.Unmarshal(encoded, &recovery); err != nil || recovery.SubmissionID == "" ||
		recovery.Phase == "" || recovery.Revision < 1 {
		return AgentDeliveryRecovery{}, false
	}
	return recovery, true
}

// LoadAgentDeliveryPromptTurnBinding decodes the persisted prompt owner from
// executor metadata.
func LoadAgentDeliveryPromptTurnBinding(metadata map[string]interface{}) (AgentDeliveryPromptTurnBinding, bool) {
	if metadata == nil {
		return AgentDeliveryPromptTurnBinding{}, false
	}
	raw, ok := metadata[SessionMetaKeyDeliveryPromptTurnBinding]
	if !ok || raw == nil {
		return AgentDeliveryPromptTurnBinding{}, false
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return AgentDeliveryPromptTurnBinding{}, false
	}
	var binding AgentDeliveryPromptTurnBinding
	if err := json.Unmarshal(encoded, &binding); err != nil {
		return AgentDeliveryPromptTurnBinding{}, false
	}
	return binding, true
}

// HarnessSessionGeneration identifies one native conversation within a
// durable Kandev session incarnation.
type HarnessSessionGeneration struct {
	SessionID                     string    `json:"session_id"`
	IncarnationID                 string    `json:"incarnation_id"`
	Generation                    int64     `json:"generation"`
	PredecessorGeneration         int64     `json:"predecessor_generation,omitempty"`
	NativeSessionID               string    `json:"native_session_id"`
	AgentType                     string    `json:"agent_type"`
	AdapterVersion                string    `json:"adapter_version,omitempty"`
	OriginalWorkspace             string    `json:"original_workspace,omitempty"`
	CurrentWorkspace              string    `json:"current_workspace,omitempty"`
	NativeStateReference          string    `json:"native_state_reference,omitempty"`
	HistoryContinuationSnapshotID string    `json:"history_continuation_snapshot_id,omitempty"`
	CreationReason                string    `json:"creation_reason"`
	CreatedAt                     time.Time `json:"created_at"`
	CommittedAt                   time.Time `json:"committed_at"`
}

// HarnessNativeRebind moves the current generation and its resume token from
// one native conversation to the next after an in-place context reset.
// ExpectedResumeToken is the independently verified executor token from before
// the reset. It defaults to PreviousNativeSessionID when a caller only has the
// committed generation identity.
type HarnessNativeRebind struct {
	SessionID               string
	IncarnationID           string
	Generation              int64
	TaskID                  string
	ExecutionID             string
	PreviousNativeSessionID string
	ExpectedResumeToken     string
	NativeSessionID         string
}

// RestoreAttempt records the decision and result of one native restore or
// explicitly authorized continuation action.
type RestoreAttempt struct {
	ID                 string                   `json:"id"`
	SessionID          string                   `json:"session_id"`
	IncarnationID      string                   `json:"incarnation_id"`
	ExpectedGeneration int64                    `json:"expected_generation"`
	Action             string                   `json:"action"`
	Outcome            string                   `json:"outcome"`
	Reason             string                   `json:"reason"`
	TargetWorkspace    string                   `json:"target_workspace,omitempty"`
	Authorized         bool                     `json:"authorized"`
	CreatedAt          time.Time                `json:"created_at"`
	CompletedAt        *time.Time               `json:"completed_at,omitempty"`
	Checkpoint         *SilentRestoreCheckpoint `json:"checkpoint,omitempty"`
}

// SilentRestoreCheckpoint pins every durable identity that a restart restore
// must revalidate after native loading and across process crashes.
type SilentRestoreCheckpoint struct {
	Version              int                      `json:"version"`
	Stage                string                   `json:"stage"`
	SourceRecovery       AgentDeliveryRecovery    `json:"source_recovery"`
	SourceGeneration     HarnessSessionGeneration `json:"source_generation"`
	SourceBlock          SessionRecoveryBlock     `json:"source_block"`
	TaskID               string                   `json:"task_id"`
	WorkspaceID          string                   `json:"workspace_id"`
	WorkspaceOwnerID     string                   `json:"workspace_owner_id"`
	WorkspaceOrgID       string                   `json:"workspace_org_id"`
	CandidateExecutionID string                   `json:"candidate_execution_id,omitempty"`
}

// SilentRestoreCandidate is a bounded startup inventory row. The caller must
// validate its metadata and load exact generation and block evidence.
type SilentRestoreCandidate struct {
	TaskID      string
	SessionID   string
	WorkspaceID string
	State       TaskSessionState
	Metadata    map[string]interface{}
}

// SilentRestoreCommit binds a candidate execution to its pinned checkpoint
// and native generation in one transaction.
type SilentRestoreCommit struct {
	AttemptID   string
	Checkpoint  SilentRestoreCheckpoint
	Generation  HarnessSessionGeneration
	CompletedAt time.Time
}

// ContinuationSnapshot is bounded, untrusted context composed from canonical
// Kandev task data. It is not a native harness checkpoint.
type ContinuationSnapshot struct {
	ID               string     `json:"id"`
	AttemptID        string     `json:"attempt_id"`
	SessionID        string     `json:"session_id"`
	TargetGeneration int64      `json:"target_generation"`
	SubmissionID     string     `json:"submission_id,omitempty"`
	SourceMessageID  string     `json:"source_message_id,omitempty"`
	Content          string     `json:"content"`
	ByteCount        int        `json:"byte_count"`
	OmittedMessages  int        `json:"omitted_messages"`
	Truncated        bool       `json:"truncated"`
	ContentHash      string     `json:"content_hash"`
	Status           string     `json:"status"`
	CreatedAt        time.Time  `json:"created_at"`
	ResolvedAt       *time.Time `json:"resolved_at,omitempty"`
	// Nil denotes a snapshot created before block authorization was recorded.
	AuthorizedBlocks []*SessionRecoveryBlock `json:"authorized_blocks,omitempty"`
}

// SessionRecoveryBlock prevents automatic work admission while a session
// needs operator settlement.
type SessionRecoveryBlock struct {
	ID                   string     `json:"id"`
	SessionID            string     `json:"session_id"`
	IncarnationID        string     `json:"incarnation_id"`
	ExpectedGeneration   int64      `json:"expected_generation"`
	Reason               string     `json:"reason"`
	State                string     `json:"state"`
	ConsumerReference    string     `json:"consumer_reference,omitempty"`
	DeliverySubmissionID string     `json:"delivery_submission_id,omitempty"`
	DeliveryStreamID     string     `json:"delivery_stream_id,omitempty"`
	DeliverySequence     int64      `json:"delivery_sequence,omitempty"`
	DeliveryTurnID       string     `json:"delivery_turn_id,omitempty"`
	DeliveryOutcome      string     `json:"delivery_outcome,omitempty"`
	AuthorizedAction     string     `json:"authorized_action,omitempty"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
	ResolvedAt           *time.Time `json:"resolved_at,omitempty"`
}

const (
	ContinuitySnapshotPrepared  = "prepared"
	ContinuitySnapshotConsumed  = "consumed"
	ContinuitySnapshotUncertain = "uncertain"
	ContinuitySnapshotResolved  = "resolved"

	RecoveryBlockOpen     = "open"
	RecoveryBlockResolved = "resolved"

	// RecoveryBlockActionTaskArchived marks a bookkeeping closure of an
	// archived task's recovery fence. It is not a delivery outcome or a
	// recovery authorization.
	RecoveryBlockActionTaskArchived = "task_archived"
)

// RemoteSettledOwnerRequest pins the exact historical owner whose completed
// submission may be omitted from the remote submission list. The repository
// verifies it read-only under the existing session and delivery serialization.
type RemoteSettledOwnerRequest struct {
	TaskID            string
	SessionID         string
	ExecutionID       string
	IncarnationID     string
	HarnessGeneration int64
	SubmissionID      string
	StreamID          string
	RecoveryRevision  int64
	StreamHighWater   int64
}

// InterruptedContinuationCommit binds a verified native restore to its admitted instruction.
type InterruptedContinuationCommit struct {
	Recovery             AgentDeliveryRecovery
	Generation           HarnessSessionGeneration
	CandidateExecutionID string
	BlockID              string
	SnapshotID           string
	ContentHash          string
}

// WorkspaceRecoveryBlockSummary is one open session recovery block that is
// waiting on an operator decision, as listed read-only across a workspace.
// Only blocks of the session's current incarnation and generation are
// listed, matching what the task chat card projects.
type WorkspaceRecoveryBlockSummary struct {
	BlockID           string
	SessionID         string
	SessionState      string
	TaskID            string
	TaskTitle         string
	Reason            string
	ConsumerReference string
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// ListWorkspaceRecoveryBlocksOptions bounds and paginates one workspace read.
type ListWorkspaceRecoveryBlocksOptions struct {
	WorkspaceID          string
	ExcludeArchivedTasks bool
	BlockIDs             []string
	// CursorCreatedAt and CursorBlockID identify the last row from the prior
	// page. An empty CursorBlockID means the first page.
	CursorCreatedAt time.Time
	CursorBlockID   string
	// Limit is the page size resolved by the caller. It must be at least one.
	Limit int
}
