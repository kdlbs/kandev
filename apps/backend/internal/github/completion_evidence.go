package github

import (
	"fmt"
	"strings"
)

// CompletionPredicateInput is the in-memory view of one saved PR predicate.
// It deliberately has no dependency on workflow storage or wire models.
type CompletionPredicateInput struct {
	State           string
	RequiredCI      bool
	ResolvedThreads bool
	HumanApproval   bool
}

// CompletionCheckEvidence is one provider-required check at the candidate head.
type CompletionCheckEvidence struct {
	checkID, appID, creatorID, runID int64
	attempt                          int
	file                             workflowFileKey
	holdReason                       string
	Name                             string
	Status                           string
	Conclusion                       string
	Required                         bool
	Current                          bool
	Held                             bool
	Link                             string
}

// CompletionProviderEvidence contains facts from one fresh, complete provider
// read. Completeness flags distinguish a negative observation from a missing
// or partial response.
type CompletionProviderEvidence struct {
	CandidateHeadSHA        string
	CandidateBaseSHA        string
	CandidateKnown          bool
	CandidateOpen           bool
	DraftKnown              bool
	Draft                   bool
	CheckAccessDenied       bool
	CheckInventoryComplete  bool
	CheckRegistrationKnown  bool
	CheckRegistrationProven bool
	Checks                  []CompletionCheckEvidence
	ThreadsComplete         bool
	UnresolvedThreads       int
	ReviewsComplete         bool
	HumanApproved           bool
}

// CompletionEvidenceResult is a safe, deterministic explanation of one
// read-only predicate evaluation.
type CompletionEvidenceResult struct {
	Satisfied bool
	Reason    string
	Expected  string
	Observed  string
	Action    string
	Link      string
}

// EvaluateCompletionEvidence applies only selected predicates. Unselected
// evidence is never required to be available or successful.
func EvaluateCompletionEvidence(
	predicate CompletionPredicateInput,
	evidence CompletionProviderEvidence,
) CompletionEvidenceResult {
	if result := evaluateCompletionRequestState(predicate.State, evidence); !result.Satisfied {
		return result
	}
	if predicate.RequiredCI {
		if result := evaluateRequiredChecks(evidence); !result.Satisfied {
			return result
		}
	}
	if predicate.ResolvedThreads {
		if !evidence.ThreadsComplete {
			return CompletionEvidenceResult{
				Reason: "threads_unknown", Expected: "all review threads resolved",
				Observed: "thread history unavailable or incomplete", Action: "refresh_evidence",
			}
		}
		if evidence.UnresolvedThreads < 0 {
			return CompletionEvidenceResult{
				Reason: "threads_unknown", Expected: "all review threads resolved",
				Observed: "invalid thread count", Action: "refresh_evidence",
			}
		}
		if evidence.UnresolvedThreads > 0 {
			return CompletionEvidenceResult{
				Reason: "threads_unresolved", Expected: "0 unresolved review threads",
				Observed: fmt.Sprintf("%d unresolved review threads", evidence.UnresolvedThreads),
				Action:   "resolve_threads",
			}
		}
	}
	if predicate.HumanApproval {
		if !evidence.ReviewsComplete {
			return CompletionEvidenceResult{
				Reason: "approval_unknown", Expected: "current eligible human approval",
				Observed: "review history unavailable or incomplete", Action: "refresh_evidence",
			}
		}
		if !evidence.HumanApproved {
			return CompletionEvidenceResult{
				Reason: "approval_missing", Expected: "current eligible human approval",
				Observed: "no current eligible human approval", Action: "request_review",
			}
		}
	}
	return CompletionEvidenceResult{Satisfied: true}
}

func evaluateCompletionRequestState(state string, evidence CompletionProviderEvidence) CompletionEvidenceResult {
	if !evidence.CandidateKnown {
		return CompletionEvidenceResult{
			Reason: "candidate_unknown", Expected: state, Observed: "candidate identity unavailable", Action: "select_change_request",
		}
	}
	if !evidence.CandidateOpen {
		return CompletionEvidenceResult{
			Reason: "candidate_not_open", Expected: "open pull request", Observed: "pull request is closed or merged", Action: "open_pull_request",
		}
	}
	switch state {
	case prStateOpen:
		return CompletionEvidenceResult{Satisfied: true}
	case prStateDraft, prStateReady:
		if !evidence.DraftKnown {
			return CompletionEvidenceResult{
				Reason: "candidate_state_unknown", Expected: state, Observed: "draft state unavailable", Action: "refresh_evidence",
			}
		}
		wantDraft := state == prStateDraft
		if evidence.Draft != wantDraft {
			observed := "ready for review"
			if evidence.Draft {
				observed = prStateDraft
			}
			return CompletionEvidenceResult{
				Reason: "candidate_state_mismatch", Expected: state, Observed: observed, Action: "update_pull_request_state",
			}
		}
		return CompletionEvidenceResult{Satisfied: true}
	default:
		return CompletionEvidenceResult{
			Reason: "policy_invalid", Expected: "open, draft, or ready", Observed: "unsupported request state", Action: "repair_workflow_policy",
		}
	}
}

func evaluateRequiredChecks(evidence CompletionProviderEvidence) CompletionEvidenceResult {
	if evidence.CheckAccessDenied {
		return CompletionEvidenceResult{Reason: "checks_access_denied", Expected: "access to required check evidence", Observed: "the GitHub installation lacks a required read permission", Action: "refresh_evidence"}
	}
	if !evidence.CheckInventoryComplete {
		return CompletionEvidenceResult{
			Reason: "checks_unknown", Expected: "all required checks successful", Observed: "required check inventory unavailable or incomplete", Action: "refresh_evidence",
		}
	}
	if !evidence.CheckRegistrationKnown || !evidence.CheckRegistrationProven {
		return CompletionEvidenceResult{
			Reason: "check_registration_unknown", Expected: "required check runs registered for the current review state",
			Observed: "required check registration is not proven", Action: "inspect_required_checks",
		}
	}
	if hold, ok := requiredApprovalHold(evidence.Checks); ok {
		return hold
	}
	required := 0
	for _, check := range evidence.Checks {
		if !check.Required {
			continue
		}
		required++
		if result := evaluateCurrentCheck(check); !result.Satisfied {
			return result
		}
	}
	if required == 0 {
		return CompletionEvidenceResult{
			Reason: "required_checks_unknown", Expected: "at least one visible required check",
			Observed: "no required checks were returned", Action: "inspect_branch_rules",
		}
	}
	return CompletionEvidenceResult{Satisfied: true}
}

func requiredApprovalHold(checks []CompletionCheckEvidence) (CompletionEvidenceResult, bool) {
	var selected *CompletionCheckEvidence
	for i := range checks {
		c := &checks[i]
		if !c.Required || !c.Current || !c.Held || c.holdReason == "" {
			continue
		}
		if selected == nil || c.Name < selected.Name || (c.Name == selected.Name && c.runID < selected.runID) {
			selected = c
		}
	}
	if selected == nil {
		return CompletionEvidenceResult{}, false
	}
	observed := "a required workflow needs approval"
	if selected.holdReason == "deployment_approval_required" {
		observed = "a required deployment needs review"
	}
	return CompletionEvidenceResult{Reason: selected.holdReason, Expected: "required workflow completed successfully", Observed: observed, Action: "inspect_required_checks", Link: selected.Link}, true
}

func evaluateCurrentCheck(check CompletionCheckEvidence) CompletionEvidenceResult {
	if check.Held {
		return CompletionEvidenceResult{
			Reason: "required_check_held", Expected: "required check completed successfully",
			Observed: "a required check is waiting for action",
			Action:   "inspect_required_checks", Link: check.Link,
		}
	}
	if !check.Current {
		return CompletionEvidenceResult{
			Reason: "required_check_not_current", Expected: "current successful required checks",
			Observed: "a required check belongs to an older candidate", Action: "rerun_checks", Link: check.Link,
		}
	}
	if check.Status == checkStatusInProgress && check.Conclusion == "" {
		return CompletionEvidenceResult{Reason: "required_check_running", Expected: "all required checks completed successfully", Observed: "a required check is running", Action: "wait_for_checks", Link: check.Link}
	}
	if !strings.EqualFold(strings.TrimSpace(check.Status), "completed") {
		return CompletionEvidenceResult{
			Reason: "required_check_pending", Expected: "all required checks completed successfully",
			Observed: "a required check is pending", Action: "wait_for_checks", Link: check.Link,
		}
	}
	if !strings.EqualFold(strings.TrimSpace(check.Conclusion), "success") {
		return CompletionEvidenceResult{
			Reason: "required_check_failed", Expected: "all required checks completed successfully",
			Observed: "a required check did not succeed", Action: "repair_checks", Link: check.Link,
		}
	}
	return CompletionEvidenceResult{Satisfied: true}
}
