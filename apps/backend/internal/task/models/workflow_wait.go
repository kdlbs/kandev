package models

import "time"

const (
	WorkflowWaitKindCI              = "ci"
	WorkflowWaitKindProcess         = "process"
	WorkflowWaitKindReviewerReply   = "reviewer_reply"
	WorkflowWaitStateRegistered     = "registered"
	WorkflowWaitStateWaiting        = "waiting"
	WorkflowWaitStateReady          = "ready"
	WorkflowWaitStateDispatching    = "dispatching"
	WorkflowWaitStateExpired        = "expired"
	WorkflowWaitStateCancelled      = "cancelled"
	WorkflowWaitStateSuperseded     = "superseded"
	WorkflowWaitStateDispatched     = "dispatched"
	WorkflowWaitStateAbandoned      = "abandoned"
	WorkflowWaitObservationInterval = 5 * time.Minute
	WorkflowWaitMaxEvaluations      = 578
)

// WorkflowWait is the durable, session-bound subscription used to resume a
// yielded turn. Source references are opaque handles issued by the task
// service; provider payloads and private identities are never stored here.
type WorkflowWait struct {
	WaitID                 string
	TaskID                 string
	WorkspaceID            string
	SessionID              string
	SessionIncarnationID   string
	WorkflowID             string
	StepID                 string
	EntryID                int64
	OwnerEpoch             int64
	CandidateRef           string
	Kind                   string
	SourceRef              string
	SourceLabel            string
	SourceGeneration       string
	SourceCursor           string
	OperationID            string
	PayloadDigest          string
	YieldTurnID            string
	State                  string
	ResultRef              string
	SettlementID           string
	QueueMessageID         string
	CancelOperationID      string
	CancelPayloadDigest    string
	Version                int64
	Evaluations            int
	RestartEvaluations     int
	LastEventAt            time.Time
	LastProbeAt            time.Time
	HintKey                string
	HintAttempts           int
	HintAt                 time.Time
	PendingTerminalRefresh bool
	Deadline               time.Time
	NextAttemptAt          time.Time
	LeaseExpiresAt         time.Time
	CreatedAt              time.Time
	UpdatedAt              time.Time
}

// WorkflowWaitSource is an opaque task and session bound handle discovered by
// an agent and revalidated when a wait is registered.
type WorkflowWaitSource struct {
	SourceRef            string
	TaskID               string
	WorkspaceID          string
	SessionID            string
	SessionIncarnationID string
	Kind                 string
	CandidateRef         string
	SourceGeneration     string
	Label                string
	Cursor               string
	ExpiresAt            time.Time
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

// EvaluationBudget bounds one explicit subscription to one registration read,
// one scheduled observation per interval, one coalesced event refresh per
// interval and bounded restart reconciliation reads. The global ceiling applies
// even when a caller requests 24 hours.
func (wait WorkflowWait) EvaluationBudget() int {
	duration := wait.Deadline.Sub(wait.CreatedAt)
	if duration <= 0 {
		return 1
	}
	intervals := int((duration + WorkflowWaitObservationInterval - 1) / WorkflowWaitObservationInterval)
	budget := 1 + 2*intervals
	if budget > WorkflowWaitMaxEvaluations {
		return WorkflowWaitMaxEvaluations
	}
	return budget
}
