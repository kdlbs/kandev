package github

import "context"

func preservePartialReviewRequestCount(ctx context.Context, current, next *TaskPR, candidate *InboxEvidenceGroup) {
	if !partialReviewRequestCandidateApplies(ctx, current, next, candidate) {
		return
	}
	group := matchingPartialReviewRequestGroup(next.InboxEvidence.Reviews, candidate)
	if group == nil {
		return
	}
	count := maxReviewRequestCount(*candidate.RequestedReviewCount, taskPRPreviousReviewRequestCount(ctx, current))
	if group.RequestedReviewCount != nil {
		count = maxReviewRequestCount(count, *group.RequestedReviewCount)
	}
	group.RequestedReviewCount = &count
	next.PendingReviewCount = count
}

func syncPendingReviewCountWithInboxEvidence(ctx context.Context, current, next *TaskPR) {
	if next == nil || next.InboxEvidence == nil {
		return
	}
	group := next.InboxEvidence.Reviews
	if group == nil || group.RequestedReviewCount == nil || !group.Applicable(next, inboxEvidenceScope(ctx)) {
		return
	}
	fingerprint := inboxEvidenceFingerprint(ctx)
	if fingerprint != "" && group.ConnectionFingerprint != fingerprint {
		return
	}
	if group.RequestCountPartial {
		preservePartialReviewRequestCount(ctx, current, next, group)
	}
	next.PendingReviewCount = *group.RequestedReviewCount
}

func partialReviewRequestCandidateApplies(ctx context.Context, current, next *TaskPR, candidate *InboxEvidenceGroup) bool {
	if current == nil || next == nil || candidate == nil || !candidate.RequestCountPartial || candidate.RequestedReviewCount == nil {
		return false
	}
	if current.HeadSHA == "" || current.HeadSHA != next.HeadSHA || current.HeadSHA != candidate.HeadSHA {
		return false
	}
	if !candidate.Applicable(next, inboxEvidenceScope(ctx)) {
		return false
	}
	fingerprint := inboxEvidenceFingerprint(ctx)
	return fingerprint == "" || candidate.ConnectionFingerprint == fingerprint
}

func matchingPartialReviewRequestGroup(group, candidate *InboxEvidenceGroup) *InboxEvidenceGroup {
	if group == nil || !group.RequestCountPartial || group.HeadSHA != candidate.HeadSHA ||
		group.Scope != candidate.Scope || group.ConnectionFingerprint != candidate.ConnectionFingerprint {
		return nil
	}
	return group
}

func maxReviewRequestCount(counts ...int) int {
	maximum := 0
	for _, count := range counts {
		if count > maximum {
			maximum = count
		}
	}
	return maximum
}
