package github

import (
	"context"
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
	state := workflowWaitCheckState(strings.ToLower(strings.TrimSpace(pr.ChecksState)))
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
	}
	return workflowWaitObservation(pr, state, display.IsFailureWithActiveChecks())
}

func workflowWaitObservation(pr *TaskPR, state string, activeChecks bool) models.WorkflowWaitCIObservation {
	value, _ := json.Marshal([3]string{pr.ID, strings.TrimSpace(pr.HeadSHA), state})
	digest := sha256.Sum256(value)
	prefix := models.WorkflowWaitCICursorPrefix
	if state == "" {
		prefix = "unconfirmed:"
	}
	observation := models.WorkflowWaitCIObservation{Cursor: prefix + hex.EncodeToString(digest[:]), State: state}
	if state == checkConclusionFail && activeChecks {
		observation.SettledCursor = observation.Cursor
		observation.Cursor = prefix + "active:" + hex.EncodeToString(digest[:])
	}
	return observation
}

// WorkflowWaitFeedbackContext pins the automation client to the host that owns the wait.
func WorkflowWaitFeedbackContext(ctx context.Context, pr *TaskPR) context.Context {
	return withExpectedGitHubHost(ctx, defaultAuthFlowHost(pr.GitHubHost))
}

// WorkflowWaitFeedbackObservation accepts only a current selection for this PR.
func WorkflowWaitFeedbackObservation(pr *TaskPR, feedback *PRFeedback) models.WorkflowWaitCIObservation {
	if feedback == nil || feedback.PR == nil || feedback.ChecksState == nil {
		return models.WorkflowWaitCIObservation{}
	}
	current := feedback.PR
	if !workflowWaitHostMatches(current, defaultAuthFlowHost(pr.GitHubHost)) ||
		current.Number != pr.PRNumber || current.HeadSHA != pr.HeadSHA || current.State != prStateOpen ||
		!sameRepositoryIdentity(pr.Owner, pr.Repo, current.RepoOwner, current.RepoName) || current.ObservedAt.IsZero() ||
		(pr.LastSyncedAt != nil && current.ObservedAt.Before(*pr.LastSyncedAt)) {
		return models.WorkflowWaitCIObservation{}
	}
	state := workflowWaitCheckState(*feedback.ChecksState)
	if state == "" {
		return models.WorkflowWaitCIObservation{}
	}
	return workflowWaitObservation(pr, state, selectedChecksHaveActivity(feedback.Checks))
}

func workflowWaitHostMatches(current *PR, host string) bool {
	if current.GitHubHost != "" && current.GitHubHost != host {
		return false
	}
	if current.HTMLURL != "" || current.GitHubHost == "" {
		return historicalGitHubURLHost(current.HTMLURL) == host
	}
	return true
}

func workflowWaitCheckState(state string) string {
	switch state {
	case checkStatusPending, checkConclusionFail, checkStatusSuccess:
		return state
	default:
		return ""
	}
}
