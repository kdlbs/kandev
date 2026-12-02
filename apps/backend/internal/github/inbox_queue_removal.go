package github

import "strings"

const inboxQueueUnknown = "unknown"

// QueueRemovalCause normalizes the provider reason shared by automation and Inbox.
func QueueRemovalCause(reason string, pr *TaskPR) string {
	switch NormalizeQueueRemovalReason(reason) {
	case inboxReasonChecksFailed, "check_failed", "checks_failure", "ci_checks_failed", "ci_check_failed", "checks_failed_on_merge_group", "checks_failed_on_merge_queue":
		return inboxReasonChecksFailed
	case inboxQueueTimedOut, "check_timed_out", "checks_timeout", "timeout", "timed_out", "checks_timed_out_on_merge_group":
		return inboxQueueTimedOut
	case "merge_conflict", "merge_conflicts", inboxReasonConflict, "unmergeable":
		return inboxReasonConflict
	case "manual", "removed_manually", "user_removed":
		return "manual"
	case "branch_protection", "branch_protection_failed", "required_branch_protection":
		return "branch_protection"
	}
	if QueueRemovalConflictEvidence(pr) {
		return inboxReasonConflict
	}
	return inboxQueueUnknown
}

func NormalizeQueueRemovalReason(reason string) string {
	var b strings.Builder
	lastUnderscore := false
	for _, r := range strings.ToLower(strings.TrimSpace(reason)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastUnderscore = false
			continue
		}
		if !lastUnderscore {
			b.WriteByte('_')
			lastUnderscore = true
		}
	}
	return strings.Trim(b.String(), "_")
}

func QueueRemovalConflictEvidence(pr *TaskPR) bool {
	if pr == nil {
		return false
	}
	mergeable := strings.ToLower(strings.TrimSpace(pr.MergeableState))
	queue := strings.ToLower(strings.TrimSpace(pr.MergeQueueState))
	return mergeable == inboxMergeDirty || strings.Contains(mergeable, inboxReasonConflict) || strings.Contains(queue, "unmergeable")
}

func QueueRemovalCauseActionable(cause string) bool {
	return cause == inboxReasonChecksFailed || cause == inboxQueueTimedOut || cause == inboxReasonConflict
}
