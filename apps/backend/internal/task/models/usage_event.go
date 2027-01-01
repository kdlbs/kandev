package models

import (
	"errors"
	"time"
)

// TaskUsageEvent is one immutable row of internal/task/repository/sqlite's
// task_usage_events ledger (docs/specs/task-cost-ledger/spec.md). A pointer
// token/rate field means the value is *not recorded*, distinct from a
// measured zero (AC-4, AC-30); SessionID, TurnID, and PricingCatalogVersion
// use "" for SQL NULL since they are always either absent or a non-empty
// identifier.
type TaskUsageEvent struct {
	ID                 int64
	UsageEventID       string
	TaskID             string
	SessionID          string
	TurnID             string
	UsageBindingID     string
	AgentProfileID     string
	AgentType          string
	Model              string
	Provider           string
	ProviderAccountID  string
	ProviderEpoch      string
	ProviderThreadID   string
	ProviderTurnID     string
	ProviderResponseID string
	NativeScope        string
	MeasurementSource  string
	UsageCompleteness  string
	UsageSchemaVersion int

	TokensIn                 int64
	TokensCachedRead         *int64
	TokensCachedWrite        *int64
	TokensOut                *int64
	TokensThought            *int64
	ReasoningOutputTokens    *int64
	ReportedCacheWriteTokens *int64
	ReportedTotalTokens      *int64
	TokensTotal              int64

	CostSubcents int64
	CostSource   string
	Estimated    bool

	RateInputPerMillion       *int64
	RateCachedReadPerMillion  *int64
	RateCachedWritePerMillion *int64
	RateOutputPerMillion      *int64
	PricingCatalogVersion     string

	ContractVersion int
	OccurredAt      time.Time
	CreatedAt       time.Time

	// Transport accounting metadata used by the durable acceptance boundary.
	// These fields are persisted on acceptance receipts and counter checkpoints,
	// not added to task_usage_events' immutable contract columns.
	CounterKey              string
	CounterMode             string
	CounterCurrency         string
	CounterEpoch            string
	CounterStartMode        string
	CounterGapReason        string
	CorrelationID           string
	DedupeKey               string
	Transport               string
	Lifecycle               string
	CumulativeCostCents     *int64
	CounterBaselinePresent  bool
	CounterBaselineSubcents int64
}

type TaskUsageTurnCursor struct {
	TurnID string
	Cursor int64
}

type TaskUsageTurnEvents struct {
	TurnID string
	Cursor int64
	Events []*TaskUsageEvent
}

// UsageSum is the priced cost of a set of ledger rows. HasUnpriced reports
// that at least one row in the set carries no price, so CostSubcents is a
// lower bound.
type UsageSum struct {
	CostSubcents int64
	HasUnpriced  bool
}

// TaskUsageAcceptance is the outcome of one durable ledger acceptance
// attempt. Status is accepted, duplicate, or gap.
type TaskUsageAcceptance struct {
	ReceiptID     string
	Status        string
	Reason        string
	Mode          string
	CounterKey    string
	AcceptedCost  int64
	HighWater     int64
	WasWritten    bool
	ObligationID  string
	CorrelationID string
}

const (
	UsageAcceptanceAccepted  = "accepted"
	UsageAcceptanceDuplicate = "duplicate"
	UsageAcceptanceGap       = "gap"
	UsageGapAdmissionFailed  = "usage_admission_failed"
)

// TaskUsageCounter is one durable cumulative provider counter checkpoint.
type TaskUsageCounter struct {
	CounterKey       string
	TaskID           string
	SessionID        string
	Provider         string
	ProviderThreadID string
	Currency         string
	Epoch            string
	HighWater        int64
	Observed         bool
	Revision         int64
	UpdatedAt        time.Time
}

// TaskUsageReceipt is the immutable record of an accepted contribution or an
// explicit accounting gap.
type TaskUsageReceipt struct {
	ReceiptID        string
	DedupeKey        string
	UsageEventID     string
	TaskID           string
	SessionID        string
	TurnID           string
	Mode             string
	Status           string
	Reason           string
	CounterKey       string
	CounterHighWater int64
	AcceptedCost     int64
	Transport        string
	CorrelationID    string
	OccurredAt       time.Time
	CreatedAt        time.Time
}

// TaskUsageObligation is the durable task-to-Office delivery obligation
// committed with an accepted ledger row.
type TaskUsageObligation struct {
	ObligationID      string
	ReceiptID         string
	UsageEventID      string
	TaskID            string
	SessionID         string
	TurnID            string
	WorkspaceID       string
	OccurredAt        time.Time
	Payload           string
	Status            string
	Attempts          int
	LastError         string
	DeliveryReceiptID string
	CreatedAt         time.Time
	DeliveredAt       *time.Time
}

// ErrTaskUsageWriteBackpressure reports that the durable writer staging area
// reached its bounded count or byte cap.
var ErrTaskUsageWriteBackpressure = errors.New("task usage write staging is at capacity")

// TaskUsagePendingWrite is one validated typed writer payload staged durably
// before it is acknowledged by the bus callback.
type TaskUsagePendingWrite struct {
	PendingID    string
	DedupeKey    string
	TaskID       string
	Payload      string
	PayloadBytes int64
	Attempts     int
	Reason       string
	CreatedAt    time.Time
	ExpiresAt    time.Time
}

// TaskUsagePendingObservation is one bounded persisted unresolved native
// observation. Payload is the allow-listed envelope, never a raw provider frame.
type TaskUsagePendingObservation struct {
	PendingID    string
	ScopeKey     string
	TaskID       string
	SessionID    string
	Payload      string
	PayloadBytes int64
	Attempts     int
	Reason       string
	CreatedAt    time.Time
	ExpiresAt    time.Time
}

// TaskUsageTurnBinding persists immutable attribution captured when a native
// provider turn was bound to a Kandev turn.
type TaskUsageTurnBinding struct {
	BindingID          string
	TaskID             string
	SessionID          string
	TurnID             string
	UsageBindingID     string
	Provider           string
	ProviderThreadID   string
	ProviderTurnID     string
	ProviderResponseID string
	Model              string
	PromptGeneration   uint64
	Scope              string
	ParentToolCallID   string
	WorkflowRunID      string
	WorkflowStepID     string
	AgentProfileID     string
	ExecutionID        string
	CreatedAt          time.Time
}
