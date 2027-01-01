package models

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

var ErrWorkflowCompletionRateLimited = errors.New("workflow completion evaluation budget exhausted")

const (
	WorkflowCompletionStateChecking  = "checking"
	WorkflowCompletionStateBlocked   = "blocked"
	WorkflowCompletionStateReady     = "ready"
	WorkflowCompletionStateReserved  = "reserved"
	WorkflowCompletionStateComplete  = "complete"
	WorkflowCompletionStateStale     = "stale"
	WorkflowCompletionStateExhausted = "exhausted"

	WorkflowCompletionEvaluationLimit  = 12
	WorkflowCompletionEvaluationWindow = 30 * time.Minute
	// WorkflowCompletionLeaseDuration bounds how long a persisted checking or
	// ready verification may remain without confirming commit before recovery
	// may take over its intent.
	WorkflowCompletionLeaseDuration = 2 * time.Minute
)

// WorkflowCompletionLeaseExpired reports whether a persisted checking or ready
// verification lease has expired and can be recovered by another worker.
func WorkflowCompletionLeaseExpired(value *WorkflowCompletionEvaluation, now time.Time) bool {
	if value == nil {
		return true
	}
	if value.State != WorkflowCompletionStateChecking && value.State != WorkflowCompletionStateReady {
		return false
	}
	return value.Deadline.IsZero() || !value.Deadline.After(now.UTC())
}

// WorkflowCompletionEvaluation is the task-owned, restart-safe state of one
// configured automatic completion check. Provider payloads are never stored.
type WorkflowCompletionEvaluation struct {
	TaskID              string    `json:"task_id"`
	WorkspaceID         string    `json:"workspace_id"`
	WorkflowID          string    `json:"workflow_id"`
	StepID              string    `json:"step_id"`
	Version             int64     `json:"version"`
	State               string    `json:"state"`
	Reason              string    `json:"reason,omitempty"`
	Expected            string    `json:"expected,omitempty"`
	Observed            string    `json:"observed,omitempty"`
	Action              string    `json:"action,omitempty"`
	SafeURL             string    `json:"safe_url,omitempty"`
	EntryID             int64     `json:"entry_id"`
	OwnerEpoch          int64     `json:"owner_epoch"`
	OwnerSessionID      string    `json:"owner_session_id,omitempty"`
	OwnerTurnID         string    `json:"owner_turn_id,omitempty"`
	Cause               string    `json:"cause,omitempty"`
	SelectedCandidateID string    `json:"selected_candidate_id,omitempty"`
	CandidateID         string    `json:"candidate_id,omitempty"`
	CandidateUpdatedAt  time.Time `json:"candidate_updated_at,omitempty"`
	CandidateHeadSHA    string    `json:"candidate_head_sha,omitempty"`
	CandidateBaseSHA    string    `json:"candidate_base_sha,omitempty"`
	CandidateGeneration int64     `json:"candidate_generation"`
	PolicyUpdatedAt     time.Time `json:"policy_updated_at"`
	PolicyGeneration    int64     `json:"policy_generation"`
	CorrectionSequence  int64     `json:"correction_sequence"`
	ProofID             string    `json:"proof_id,omitempty"`
	TransitionID        int64     `json:"transition_id,omitempty"`
	Evaluations         int       `json:"evaluations"`
	StartedAt           time.Time `json:"started_at"`
	RetryAt             time.Time `json:"retry_at,omitempty"`
	Deadline            time.Time `json:"deadline,omitempty"`
	UpdatedAt           time.Time `json:"updated_at"`
}

// WorkflowCompletionProof is the immutable provider snapshot attached to one
// automatic transition. The repository rechecks it under the task lock.
type WorkflowCompletionProof struct {
	TaskID             string
	WorkspaceID        string
	WorkflowID         string
	SourceStepID       string
	EntryID            int64
	OwnerEpoch         int64
	OwnerSessionID     string
	OwnerTurnID        string
	PolicyUpdatedAt    time.Time
	CandidateID        string
	CandidateUpdatedAt time.Time
	CandidateHeadSHA   string
	CandidateBaseSHA   string
	CorrectionSequence int64
	StateVersion       int64
	ProofID            string
}

type WorkflowCompletionLinkChoice struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type WorkflowCompletionRequest struct {
	TaskID              string
	WorkspaceID         string
	ExpectedVersion     int64
	OperationID         string
	PayloadDigest       string
	SelectedCandidateID string
}

type WorkflowCompletionRequestResult struct {
	Evaluation     *WorkflowCompletionEvaluation
	AlreadyApplied bool
}

func NewWorkflowCompletionProofID() string {
	return uuid.NewString()
}

type workflowCompletionProofKey struct{}

type workflowCompletionCauseKey struct{}

type workflowCompletionCauseContext struct {
	taskID string
	cause  string
}

func WithWorkflowCompletionCause(ctx context.Context, taskID, cause string) context.Context {
	return context.WithValue(ctx, workflowCompletionCauseKey{}, workflowCompletionCauseContext{taskID: taskID, cause: cause})
}

func WorkflowCompletionCauseFromContext(ctx context.Context, taskID string) string {
	value, ok := ctx.Value(workflowCompletionCauseKey{}).(workflowCompletionCauseContext)
	if !ok || value.taskID != taskID {
		return ""
	}
	return value.cause
}

type workflowCompletionProofContext struct {
	taskID string
	stepID string
	proof  WorkflowCompletionProof
}

func WithWorkflowCompletionProof(ctx context.Context, proof WorkflowCompletionProof) context.Context {
	return context.WithValue(ctx, workflowCompletionProofKey{}, workflowCompletionProofContext{
		taskID: proof.TaskID, stepID: proof.SourceStepID, proof: proof,
	})
}

func WorkflowCompletionProofFromContext(ctx context.Context, taskID, stepID string) (WorkflowCompletionProof, bool) {
	value, ok := ctx.Value(workflowCompletionProofKey{}).(workflowCompletionProofContext)
	if !ok || value.taskID != taskID || value.stepID != stepID || value.proof.ProofID == "" {
		return WorkflowCompletionProof{}, false
	}
	return value.proof, true
}
