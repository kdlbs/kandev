package models

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
)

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
	WorkflowWaitStateDelivered      = "delivered"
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

const WorkflowWaitCICursorPrefix = "ci2:"

type WorkflowWaitCIObservation struct {
	Cursor string
	State  string
	// SettledCursor is set while a failure still has checks running. It is the
	// cursor of the same failure once they finish.
	SettledCursor string
}

// Compare leaves an unknown observation alone. Legacy baselines and confirmed
// restarted checks advance silently so only a new terminal outcome, including
// that of a rerun, wakes the agent. A failure with checks still running reports
// again when they finish.
func (o WorkflowWaitCIObservation) Compare(previous string) (result string, rebase bool) {
	if o.Cursor == previous || !strings.HasPrefix(o.Cursor, WorkflowWaitCICursorPrefix) {
		return "", false
	}
	switch o.State {
	case "pending":
		return "", true
	case "success", "failure":
		// Checks that restart under a finished failure are a rerun.
		rerun := o.SettledCursor != "" && previous == o.SettledCursor
		if rerun || !strings.HasPrefix(previous, WorkflowWaitCICursorPrefix) {
			return "", true
		}
		return "ci:updated:" + o.State, false
	default:
		return "", false
	}
}

type workflowWaitDeliveryKey struct{}

// WithWorkflowWaitDelivery binds a server admission or transcript write to its queue entry.
func WithWorkflowWaitDelivery(ctx context.Context, queueID string) context.Context {
	return context.WithValue(ctx, workflowWaitDeliveryKey{}, queueID)
}

func WorkflowWaitDeliveryID(ctx context.Context) string {
	id, _ := ctx.Value(workflowWaitDeliveryKey{}).(string)
	return id
}

func QueuedTranscriptMessageID(taskID, sessionID string, sourceIDs []string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("kandev:queued-transcript:"+taskID+":"+sessionID+":"+strings.Join(sourceIDs, ","))).String()
}
