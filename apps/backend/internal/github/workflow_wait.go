package github

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"

	"github.com/kandev/kandev/internal/task/models"
)

// TaskPRWorkflowWaitCursor excludes counters and sync timestamps. Both can
// change while the current run is still pending.
func TaskPRWorkflowWaitCursor(pr *TaskPR) string {
	return TaskPRWorkflowWaitObservation(pr).Cursor
}

func TaskPRWorkflowWaitObservation(pr *TaskPR) models.WorkflowWaitCIObservation {
	if pr == nil {
		return models.WorkflowWaitCIObservation{}
	}
	state := strings.ToLower(strings.TrimSpace(pr.ChecksState))
	display := storedCheckDisplay(pr.CheckSummary, pr.HeadSHA)
	// A rollup may include superseded jobs. Only a selected failure is
	// definitive. Complete counters can still establish pending work.
	switch {
	case pr.CheckSummary != nil && display == nil:
		state = ""
	case state == checkStatusPending && display.IsFailureWithActiveChecks():
		state = checkConclusionFail
	case display != nil && display.State == checkStatusPending:
		state = checkStatusPending
	case state == checkConclusionFail && (display == nil || display.Source != checkDisplaySourceSelected):
		state = ""
	case display != nil && display.State != state:
		state = ""
	case state != checkStatusPending && state != checkConclusionFail && state != checkStatusSuccess:
		state = ""
	}
	return workflowWaitObservation(pr, state)
}

func workflowWaitObservation(pr *TaskPR, state string) models.WorkflowWaitCIObservation {
	value, _ := json.Marshal([3]string{pr.ID, strings.TrimSpace(pr.HeadSHA), state})
	digest := sha256.Sum256(value)
	prefix := models.WorkflowWaitCICursorPrefix
	if state == "" {
		prefix = "unconfirmed:"
	}
	return models.WorkflowWaitCIObservation{Cursor: prefix + hex.EncodeToString(digest[:]), State: state}
}

// WorkflowWaitFeedbackObservation accepts only a current selection for this PR.
func WorkflowWaitFeedbackObservation(pr *TaskPR, feedback *PRFeedback) models.WorkflowWaitCIObservation {
	if feedback == nil || feedback.PR == nil || feedback.ChecksState == nil {
		return models.WorkflowWaitCIObservation{}
	}
	current := feedback.PR
	if current.Number != pr.PRNumber || current.HeadSHA != pr.HeadSHA || current.State != prStateOpen ||
		!sameRepositoryIdentity(pr.Owner, pr.Repo, current.RepoOwner, current.RepoName) || current.ObservedAt.IsZero() ||
		(pr.LastSyncedAt != nil && current.ObservedAt.Before(*pr.LastSyncedAt)) {
		return models.WorkflowWaitCIObservation{}
	}
	switch *feedback.ChecksState {
	case checkStatusPending, checkConclusionFail, checkStatusSuccess:
		return workflowWaitObservation(pr, *feedback.ChecksState)
	default:
		return models.WorkflowWaitCIObservation{}
	}
}
