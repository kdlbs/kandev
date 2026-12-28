package statussummary

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kandev/kandev/internal/task/models"
)

const maxWorkflowCompletionSummaryBytes = 2048

func validateWorkflowCompletion(value *WorkflowCompletionSummary) error {
	if value == nil {
		return nil
	}
	if err := validateWorkflowCompletionKindAndState(value); err != nil {
		return err
	}
	if err := validateWorkflowCompletionReason(value.Reason); err != nil {
		return err
	}
	if err := validateWorkflowCompletionTextAndVersion(value); err != nil {
		return err
	}
	if err := validateWorkflowCompletionScheduleAndURL(value); err != nil {
		return err
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if len(encoded) > maxWorkflowCompletionSummaryBytes {
		return fmt.Errorf("workflow completion exceeds %d bytes", maxWorkflowCompletionSummaryBytes)
	}
	return nil
}

func validateWorkflowCompletionKindAndState(value *WorkflowCompletionSummary) error {
	if err := validateUTF8Bytes("workflow completion kind", value.Kind, 24); err != nil {
		return err
	}
	if value.Kind != "condition" && value.Kind != "wait" {
		return fmt.Errorf("workflow completion has unknown kind")
	}
	if err := validateUTF8Bytes("workflow completion state", value.State, 24); err != nil {
		return err
	}
	if !workflowCompletionStates[value.State] {
		return fmt.Errorf("workflow completion has unknown state")
	}
	return nil
}

func validateWorkflowCompletionReason(reason string) error {
	if err := validateUTF8Bytes("workflow completion reason", reason, 64); err != nil {
		return err
	}
	if reason != "" && !workflowCompletionReasons[reason] {
		return fmt.Errorf("workflow completion has unknown reason")
	}
	return nil
}

func validateWorkflowCompletionTextAndVersion(value *WorkflowCompletionSummary) error {
	if err := validateUTF8Bytes("workflow completion expected", value.Expected, 192); err != nil {
		return err
	}
	if err := validateUTF8Bytes("workflow completion observed", value.Observed, 192); err != nil {
		return err
	}
	if err := validateUTF8Bytes("workflow completion action", value.Action, 32); err != nil {
		return err
	}
	if value.Action != "" && !workflowCompletionActions[value.Action] {
		return fmt.Errorf("workflow completion has unknown action")
	}
	if err := validateUTF8Bytes("workflow completion version", value.Version, 96); err != nil {
		return err
	}
	if value.Version == "" {
		return fmt.Errorf("workflow completion version is required")
	}
	return nil
}

func validateWorkflowCompletionScheduleAndURL(value *WorkflowCompletionSummary) error {
	if err := validateWorkflowCompletionTime("deadline", value.Deadline); err != nil {
		return err
	}
	if err := validateWorkflowCompletionTime("retry_at", value.RetryAt); err != nil {
		return err
	}
	if err := validateWorkflowCompletionURL(value.URL); err != nil {
		return err
	}
	return nil
}

func validateWorkflowCompletionTime(field string, value *time.Time) error {
	if value == nil {
		return nil
	}
	if value.IsZero() || value.Location() != time.UTC {
		return fmt.Errorf("workflow completion %s must be a non-zero UTC time", field)
	}
	if err := validateUTF8Bytes("workflow completion "+field, value.UTC().Format(time.RFC3339Nano), 40); err != nil {
		return err
	}
	return nil
}

func validateWorkflowCompletionURL(raw string) error {
	if raw == "" {
		return nil
	}
	if err := validateUTF8Bytes("workflow completion URL", raw, 768); err != nil {
		return err
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed == nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil || parsed.Opaque != "" {
		return fmt.Errorf("workflow completion URL must be a safe HTTPS URL")
	}
	return nil
}

var workflowCompletionStates = map[string]bool{
	models.WorkflowCompletionStateChecking:  true,
	models.WorkflowCompletionStateBlocked:   true,
	models.WorkflowCompletionStateReady:     true,
	models.WorkflowCompletionStateReserved:  true,
	models.WorkflowCompletionStateComplete:  true,
	models.WorkflowCompletionStateStale:     true,
	models.WorkflowCompletionStateExhausted: true,
	"registered":                            true,
	"waiting":                               true,
	"satisfied":                             true,
	"expired":                               true,
	"cancelled":                             true,
}

var workflowCompletionReasons = map[string]bool{
	"workflow_approval_required": true, "deployment_approval_required": true,
	"required_check_running": true, "checks_access_denied": true,
	"approval_missing": true, "approval_unknown": true, "candidate_ambiguous": true,
	"candidate_not_open": true, "candidate_state_mismatch": true, "candidate_state_unknown": true,
	"candidate_unknown": true, "check_registration_unknown": true, "checks_unknown": true,
	"new_input": true, "policy_invalid": true, "provider_read_failed": true, "provider_unsupported": true,
	"required_check_failed": true, "required_check_held": true, "required_check_not_current": true,
	"required_check_pending": true, "required_checks_unknown": true, "threads_unknown": true,
	"threads_unresolved": true, "state_not_satisfied": true, "deadline_expired": true,
	"source_changed": true, "budget_exhausted": true, "unsupported": true,
	"waiting_for_event": true,
}

var workflowCompletionActions = map[string]bool{
	"inspect_branch_rules": true, "inspect_change_request": true, "inspect_required_checks": true,
	"link_change_request": true, "open_pull_request": true, "refresh_evidence": true,
	"repair_checks": true, "repair_workflow_policy": true, "request_review": true,
	"resolve_threads": true, "rerun_checks": true, "select_change_request": true,
	"update_pull_request_state": true, "wait_for_checks": true, "retry": true,
	"rediscover": true, "cancel": true,
	"review_input": true,
}

// WorkflowCompletionSummaryFromEvaluation projects the durable state without
// exposing link IDs, provider facts or owner identity.
func WorkflowCompletionSummaryFromEvaluation(value *models.WorkflowCompletionEvaluation) *WorkflowCompletionSummary {
	if value == nil || value.State == "" || value.State == models.WorkflowCompletionStateComplete {
		return nil
	}
	summary := &WorkflowCompletionSummary{
		Kind: "condition", State: value.State, Reason: boundedWorkflowCode(value.Reason, workflowCompletionReasons, "provider_read_failed"),
		Expected: truncateWorkflowText(value.Expected, 192), Observed: truncateWorkflowText(value.Observed, 192),
		Action:  boundedWorkflowCode(value.Action, workflowCompletionActions, "refresh_evidence"),
		Version: fmt.Sprintf("v%d", value.Version),
	}
	if !value.Deadline.IsZero() {
		deadline := value.Deadline.UTC()
		summary.Deadline = &deadline
	}
	if !value.RetryAt.IsZero() {
		retryAt := value.RetryAt.UTC()
		summary.RetryAt = &retryAt
	}
	if safeWorkflowCompletionURL(value.SafeURL) {
		summary.URL = value.SafeURL
	}
	if encoded, err := json.Marshal(summary); err == nil && len(encoded) <= maxWorkflowCompletionSummaryBytes && validateWorkflowCompletion(summary) == nil {
		return summary
	}
	return &WorkflowCompletionSummary{
		Kind: "condition", State: summary.State, Reason: summary.Reason,
		Action: summary.Action, Version: summary.Version,
	}
}

func boundedWorkflowCode(value string, allowed map[string]bool, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if allowed[value] {
		return value
	}
	return fallback
}

func truncateWorkflowText(value string, limit int) string {
	if !utf8.ValidString(value) {
		return ""
	}
	if len(value) <= limit {
		return value
	}
	var result strings.Builder
	result.Grow(limit)
	for _, r := range value {
		if result.Len()+utf8.RuneLen(r) > limit {
			break
		}
		result.WriteRune(r)
	}
	return result.String()
}

func safeWorkflowCompletionURL(raw string) bool {
	return len(raw) <= 768 && validateWorkflowCompletionURL(raw) == nil
}

// WorkflowCompletionSummaryFromWait projects one active durable wait for the
// current task recipient without exposing source handles or private identities.
func WorkflowCompletionSummaryFromWait(wait *models.WorkflowWait) *WorkflowCompletionSummary {
	if wait == nil || (wait.State != models.WorkflowWaitStateRegistered && wait.State != models.WorkflowWaitStateWaiting) {
		return nil
	}
	observed := truncateWorkflowText(strings.TrimSpace(wait.SourceLabel), 192)
	if observed == "" {
		observed = truncateWorkflowText(wait.Kind, 192)
	}
	summary := &WorkflowCompletionSummary{
		Kind: "wait", State: wait.State, Reason: "waiting_for_event",
		Expected: "subscribed source change or deadline", Observed: observed,
		Action: "rediscover", Version: "wait:" + truncateWorkflowText(wait.WaitID, 80),
	}
	if !wait.Deadline.IsZero() {
		deadline := wait.Deadline.UTC()
		summary.Deadline = &deadline
	}
	if encoded, err := json.Marshal(summary); err == nil && len(encoded) <= maxWorkflowCompletionSummaryBytes && validateWorkflowCompletion(summary) == nil {
		return summary
	}
	return &WorkflowCompletionSummary{
		Kind: "wait", State: wait.State, Reason: summary.Reason,
		Action: summary.Action, Version: summary.Version,
	}
}
