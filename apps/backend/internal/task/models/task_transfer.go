package models

import "time"

const TaskTransferPreservationPolicyV1 = "preserve-task-identity-v1"

// Audit results for an attempt that commits no transfer. Denied and failed rows
// are terminal barriers to a durable Web retry of the same request; conflict rows
// never are.
const (
	TaskTransferAuditDenied   = "denied"
	TaskTransferAuditConflict = "conflict"
	TaskTransferAuditFailed   = "failed"
)

type TaskTransferActorKind string

const (
	TaskTransferActorHuman       TaskTransferActorKind = "human"
	TaskTransferActorCoordinator TaskTransferActorKind = "coordinator"
	TaskTransferActorRejected    TaskTransferActorKind = "rejected"
)

// TaskTransferActor is server-attested caller identity. MCP request payloads
// never populate this structure.
type TaskTransferActor struct {
	Kind         TaskTransferActorKind `json:"kind"`
	ID           string                `json:"id"`
	SessionID    string                `json:"session_id,omitempty"`
	CallerTaskID string                `json:"-"`
}

// TaskTransferCommand binds every mutable placement predicate plus the exact
// destination and idempotency identity for one cross-workspace transfer.
type TaskTransferCommand struct {
	TaskID                    string            `json:"task_id"`
	ExpectedSourceWorkspaceID string            `json:"expected_source_workspace_id"`
	ExpectedSourceWorkflowID  string            `json:"expected_source_workflow_id"`
	ExpectedSourceStepID      string            `json:"expected_source_workflow_step_id"`
	ExpectedTaskUpdatedAt     time.Time         `json:"expected_task_updated_at"`
	DestinationWorkspaceID    string            `json:"destination_workspace_id"`
	DestinationWorkflowID     string            `json:"destination_workflow_id"`
	DestinationStepID         string            `json:"destination_workflow_step_id,omitempty"`
	DestinationStepName       string            `json:"destination_workflow_step_name,omitempty"`
	IdempotencyKey            string            `json:"idempotency_key"`
	PreservationPolicy        string            `json:"preservation_policy"`
	AuditAttemptID            string            `json:"-"`
	Actor                     TaskTransferActor `json:"-"`
	AuthorizedOwnerID         string            `json:"-"`
	OwnerPredicateSet         bool              `json:"-"`
	// DurableRejection is set only by the human Web adapter. A domain-guard
	// rejection then commits one caller/request-bound failed audit row under
	// transfer serialization, and an exact retry settles as operation_rejected.
	// It is never decoded from a request and is excluded from request identity.
	DurableRejection bool `json:"-"`
	// RepositoryProof is the repository mapping prepared outside the transfer
	// transaction. It is excluded from request identity: an exact retry may
	// carry a fresh proof for the same request.
	RepositoryProof *TaskTransferRepositoryProof `json:"-"`
}

// TaskTransferRepositoryProof binds a destination mapping to the repository
// snapshot it was resolved from. The transaction rereads the snapshot under
// its reservation and rejects any difference instead of using the mapping.
type TaskTransferRepositoryProof struct {
	Snapshot TaskTransferRepositorySnapshot
	// Mapping binds each referenced source registration ID to its unique
	// destination registration ID. A missing entry means the destination has
	// no unique equivalent registration.
	Mapping map[string]string
	// Storage is the preflight verdict on the retained checkouts and branches
	// in the snapshot. Runtime quiescence is not part of the proof: the
	// transaction reads the persisted admissions under its reservation.
	Storage TaskTransferStorageVerdict
}

// TaskTransferStorageVerdict reports whether retained repository storage stays
// valid, unchanged, once the task belongs to the destination workspace.
type TaskTransferStorageVerdict string

const (
	// TaskTransferStorageUnproved is the zero value: a probe failed or was not
	// run. The transfer stays retryable.
	TaskTransferStorageUnproved TaskTransferStorageVerdict = ""
	// TaskTransferStorageReusable means every retained root and slot is backed
	// by the destination registration's own Git storage.
	TaskTransferStorageReusable TaskTransferStorageVerdict = "reusable"
	// TaskTransferStorageUnsupported means some storage is proved to depend on
	// the source workspace.
	TaskTransferStorageUnsupported TaskTransferStorageVerdict = "unsupported"
)

// TaskTransferRepositorySnapshot is the operational repository reference
// inventory of one task plus every registration a mapping depends on.
type TaskTransferRepositorySnapshot struct {
	References   []TaskTransferRepositoryReference
	Environments []TaskTransferRepositoryEnvironment
	Slots        []TaskTransferRepositorySlot
	Attachments  []TaskTransferRepositoryAttachment
	// FolderNames are the workspace entries that folders of the task occupy next
	// to its checkouts.
	FolderNames   []string
	Registrations []TaskTransferRepositoryRegistration
	Candidates    []TaskTransferRepositoryRegistration
	// UnboundObservations are active provider records of the task that name no
	// repository, such as a linked pull request of an unattached one.
	UnboundObservations []TaskTransferRepositoryReference
	// Connections are the provider connections of the destination workspace.
	Connections []TaskTransferProviderConnection
	// ExecutorGitCredentials is true while sessions of the destination workspace
	// use the Git credentials of their executor instead of managed ones.
	ExecutorGitCredentials bool
}

// TaskTransferProviderConnection is the provider host a workspace is connected
// to. It never carries a credential.
type TaskTransferProviderConnection struct {
	Provider string
	Host     string
	// Usable is false while the connection cannot issue credentials, such as a
	// suspended GitHub App installation.
	Usable bool
}

// TaskTransferRepositoryReference is one live row naming a repository.
type TaskTransferRepositoryReference struct {
	Relation     string
	RowID        string
	RepositoryID string
	// ProviderHost and ProviderPath name the provider repository an observation
	// row was read from. Other rows leave them empty.
	ProviderHost string
	ProviderPath string
}

// TaskTransferRepositoryAttachment holds the fields of one task repository that
// name its checkout.
type TaskTransferRepositoryAttachment struct {
	ID             string
	RepositoryID   string
	BaseBranch     string
	CheckoutBranch string
	Position       int
	Metadata       string
}

// TaskTransferRepositoryEnvironment is one environment reachable from the task
// through ownership or a session binding.
type TaskTransferRepositoryEnvironment struct {
	ID                  string
	OwnerTaskID         string
	OwnershipGeneration int64
	ExecutorType        string
	Status              string
	WorkspacePath       string
	TaskDirName         string
	ContainerID         string
	SandboxID           string
}

// TaskTransferRepositorySlot is the retained storage of one environment
// repository row, whatever its status.
type TaskTransferRepositorySlot struct {
	ID              string
	EnvironmentID   string
	RepositoryID    string
	BranchSlug      string
	Active          bool
	WorktreeID      string
	WorktreePath    string
	WorktreeBranch  string
	RecoveryHeadSHA string
	SourceClonePath string
	SourceCommonDir string
}

// HasStorage reports whether the slot still names a checkout, a branch, a
// recovery head, or the Git storage they came from.
func (s TaskTransferRepositorySlot) HasStorage() bool {
	return s.WorktreePath != "" || s.WorktreeBranch != "" || s.RecoveryHeadSHA != "" ||
		s.SourceClonePath != "" || s.SourceCommonDir != ""
}

// TaskTransferRepositoryRegistration is the identity and revision of one
// repository registration.
type TaskTransferRepositoryRegistration struct {
	Name           string
	ID             string
	WorkspaceID    string
	SourceType     string
	LocalPath      string
	Provider       string
	ProviderHost   string
	ProviderScope  string
	ProviderRepoID string
	ProviderOwner  string
	ProviderName   string
	RemoteURL      string
	DefaultBranch  string
	Deleted        bool
	UpdatedAt      time.Time
}

type TaskTransferSessionReceipt struct {
	ID                string           `json:"id"`
	State             TaskSessionState `json:"state"`
	IsPrimary         bool             `json:"is_primary"`
	TaskEnvironmentID string           `json:"task_environment_id,omitempty"`
	TurnID            string           `json:"turn_id,omitempty"`
}

type TaskTransferAgentSubscriptionPendingReceipt struct {
	Event              string `json:"event"`
	OccurrenceID       string `json:"occurrence_id"`
	RecipientSessionID string `json:"recipient_session_id"`
	EntryID            string `json:"entry_id"`
}

type TaskTransferAgentSubscriptionReceipt struct {
	ID                  string                                        `json:"id"`
	WorkspaceID         string                                        `json:"workspace_id"`
	SubscriberTaskID    string                                        `json:"subscriber_task_id"`
	SubscriberSessionID string                                        `json:"subscriber_session_id"`
	TargetTaskID        string                                        `json:"target_task_id"`
	TargetKind          AgentSubscriptionTargetKind                   `json:"target_kind"`
	Status              AgentSubscriptionStatus                       `json:"status"`
	EndReason           AgentSubscriptionEndReason                    `json:"end_reason"`
	Revision            int64                                         `json:"revision"`
	Pending             []TaskTransferAgentSubscriptionPendingReceipt `json:"pending,omitempty"`
}

// TaskTransferReceipt is the immutable idempotent result persisted with the
// operation. It intentionally contains identifiers and counts, never message
// bodies, secrets, or other transcript content.
type TaskTransferReceipt struct {
	OperationID            string                                 `json:"operation_id"`
	TaskID                 string                                 `json:"task_id"`
	SourceWorkspaceID      string                                 `json:"source_workspace_id"`
	SourceWorkflowID       string                                 `json:"source_workflow_id"`
	SourceStepID           string                                 `json:"source_workflow_step_id"`
	DestinationWorkspaceID string                                 `json:"destination_workspace_id"`
	DestinationWorkflowID  string                                 `json:"destination_workflow_id"`
	DestinationStepID      string                                 `json:"destination_workflow_step_id"`
	DestinationStepName    string                                 `json:"destination_workflow_step_name"`
	TaskGeneration         time.Time                              `json:"task_generation"`
	StepTransitionID       int64                                  `json:"step_transition_id"`
	Sessions               []TaskTransferSessionReceipt           `json:"sessions"`
	AgentSubscriptions     []TaskTransferAgentSubscriptionReceipt `json:"agent_subscriptions,omitempty"`
	PreservationCounts     map[string]int                         `json:"preservation_counts"`
	PreservationDigest     string                                 `json:"preservation_digest"`
	IdempotencyKey         string                                 `json:"idempotency_key"`
	PreservationPolicy     string                                 `json:"preservation_policy"`
	TransferredAt          time.Time                              `json:"transferred_at"`
	IdempotentReplay       bool                                   `json:"-"`
}
