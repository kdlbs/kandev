package github

import "strings"

// Queue removal causes classify provider events for both Inbox and CI automation.
const (
	QueueRemovalCauseChecksFailed     = "checks_failed"
	QueueRemovalCauseChecksTimedOut   = "checks_timed_out"
	QueueRemovalCauseConflict         = "conflict"
	QueueRemovalCauseManual           = "manual"
	QueueRemovalCauseBranchProtection = "branch_protection"
	QueueRemovalCauseUnknown          = "unknown"
)

// QueueRemovalCause normalizes the provider reason shared by automation and Inbox.
func QueueRemovalCause(reason string, pr *TaskPR) string {
	switch NormalizeQueueRemovalReason(reason) {
	case QueueRemovalCauseChecksFailed, "check_failed", "checks_failure", "ci_checks_failed", "ci_check_failed", "checks_failed_on_merge_group", "checks_failed_on_merge_queue":
		return QueueRemovalCauseChecksFailed
	case QueueRemovalCauseChecksTimedOut, "check_timed_out", "checks_timeout", "timeout", "timed_out", "checks_timed_out_on_merge_group":
		return QueueRemovalCauseChecksTimedOut
	case "merge_conflict", "merge_conflicts", QueueRemovalCauseConflict, "unmergeable":
		return QueueRemovalCauseConflict
	case QueueRemovalCauseManual, "removed_manually", "user_removed":
		return QueueRemovalCauseManual
	case QueueRemovalCauseBranchProtection, "branch_protection_failed", "required_branch_protection":
		return QueueRemovalCauseBranchProtection
	}
	if QueueRemovalConflictEvidence(pr) {
		return QueueRemovalCauseConflict
	}
	return QueueRemovalCauseUnknown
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
	return mergeable == inboxMergeDirty || strings.Contains(mergeable, QueueRemovalCauseConflict) || strings.Contains(queue, "unmergeable")
}

func QueueRemovalCauseActionable(cause string) bool {
	return cause == QueueRemovalCauseChecksFailed || cause == QueueRemovalCauseChecksTimedOut || cause == QueueRemovalCauseConflict
}
