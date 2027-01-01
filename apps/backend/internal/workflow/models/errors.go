package models

import (
	"errors"
	"fmt"
)

// ErrWIPLimitExceeded identifies a workflow-step capacity rejection.
var ErrWIPLimitExceeded = errors.New("workflow step WIP limit exceeded")

// ErrWorkflowStepNotFound reports that no workflow step row matched the supplied id.
var ErrWorkflowStepNotFound = errors.New("workflow step not found")

// ErrWorkflowStepIsSessionTarget reports that a step cannot be deleted while
// another step in its workflow names it as the session target.
var ErrWorkflowStepIsSessionTarget = errors.New("workflow step is a session target")

// ErrWorkflowTemplateNotFound reports that no workflow template row matched the supplied id.
var ErrWorkflowTemplateNotFound = errors.New("workflow template not found")

// ErrInvalidWorkflowStepOrder identifies an incomplete or duplicate step order.
var ErrInvalidWorkflowStepOrder = errors.New("invalid workflow step order")

// WIPLimitError carries workflow-step capacity details while preserving
// errors.Is(err, ErrWIPLimitExceeded) classification at service boundaries.
type WIPLimitError struct {
	StepID   string
	Limit    int
	Occupied int
}

func (e *WIPLimitError) Error() string {
	return fmt.Sprintf("WIP limit exceeded for workflow step %s: limit %d already occupied (%d)", e.StepID, e.Limit, e.Occupied)
}

func (e *WIPLimitError) Unwrap() error {
	return ErrWIPLimitExceeded
}

// NewWIPLimitError constructs a typed capacity conflict for a workflow step.
func NewWIPLimitError(stepID string, limit, occupied int) error {
	return &WIPLimitError{StepID: stepID, Limit: limit, Occupied: occupied}
}

// ErrWorkflowStepChanged reports that a step changed after the caller read it,
// so a version-guarded write applied nothing.
var ErrWorkflowStepChanged = errors.New("workflow step changed since it was read")
