package github

import (
	"strings"
	"time"
)

// inboxEvidenceFreshnessWindow spans several one-minute polls, so an ordinary
// gap between refreshes never makes the Inbox incomplete.
const inboxEvidenceFreshnessWindow = 3 * time.Minute

type inboxPRClassification struct {
	reasons  []InboxAttentionReason
	complete bool
}

// inboxStatusObservedAt returns the latest status refresh, or zero without one.
// Workflow evidence has its own cache and cannot show that status refreshes work.
func inboxStatusObservedAt(e *InboxEvidence) time.Time {
	var latest time.Time
	if e == nil {
		return latest
	}
	for _, group := range []*InboxEvidenceGroup{e.Reviews, e.ReviewHistory, e.ReviewPolicy, e.Threads, e.Checks, e.Mergeability, e.Queue, e.AutoMerge} {
		if group != nil && group.ObservedAt.After(latest) {
			latest = group.ObservedAt
		}
	}
	return latest
}

func classifyCurrentInboxPR(pr *TaskPR, autoMerge bool, fingerprint string, now time.Time) inboxPRClassification {
	out := inboxPRClassification{complete: true}
	if pr == nil || pr.DetachedAt != nil || pr.State != prStateOpen {
		return out
	}
	if pr.IsDraft == nil {
		out.complete = false
		return out
	}
	if *pr.IsDraft {
		return out
	}
	e := pr.InboxEvidence
	if e == nil {
		out.complete = false
		return out
	}
	known := func(g *InboxEvidenceGroup) bool {
		return inboxGroupApplicable(g, pr, fingerprint) && !g.ObservedAt.After(now.Add(time.Minute))
	}
	add := func(kind string, g *InboxEvidenceGroup) {
		at := g.ObservedAt
		out.reasons = append(out.reasons, InboxAttentionReason{Kind: kind, Stale: g.Stale || now.Sub(at) > inboxEvidenceFreshnessWindow, ObservedAt: &at})
	}
	groups := []*InboxEvidenceGroup{e.Reviews, e.ReviewHistory, e.ReviewPolicy, e.Threads, e.Checks, e.Mergeability, e.Queue, e.AutoMerge, e.Workflow}
	for _, group := range groups {
		if !known(group) {
			out.complete = false
		}
	}
	if inboxMergeFactsUnknown(e, known) {
		out.complete = false
	}
	collectInboxReviewReasons(&out, e, known, add)
	collectInboxThreadReasons(&out, e, known, add)
	collectInboxCheckReasons(&out, e, known, add)
	if known(e.Mergeability) && e.Mergeability.HasMergeConflicts != nil && *e.Mergeability.HasMergeConflicts {
		add("merge_conflict", e.Mergeability)
	}
	out.addWorkflowReason(pr, known, add)
	collectInboxQueueReasons(&out, pr, known, add)
	finishInboxClassification(&out, pr, autoMerge, groups, add, now)
	return out
}

func collectInboxQueueReasons(out *inboxPRClassification, pr *TaskPR, known func(*InboxEvidenceGroup) bool, add func(string, *InboxEvidenceGroup)) {
	e := pr.InboxEvidence
	if !known(e.Queue) || inboxQueueActive(e.Queue.MergeQueueState) || e.Queue.MergeQueueLastRemovalBeforeSHA != pr.HeadSHA {
		return
	}
	if QueueRemovalCauseActionable(QueueRemovalCause(e.Queue.MergeQueueLastRemovalReason, nil)) {
		add("merge_queue_action", e.Queue)
	}

}

func finishInboxClassification(out *inboxPRClassification, pr *TaskPR, autoMerge bool, groups []*InboxEvidenceGroup, add func(string, *InboxEvidenceGroup), now time.Time) {
	if len(out.reasons) == 0 && out.complete && inboxManualMergeReady(pr, autoMerge) {
		add(inboxReasonManualMerge, oldestInboxGroup(groups))
		for _, group := range groups {
			if group.Stale {
				out.reasons[0].Stale = true
			}
		}
	}
	if inboxWorkflowStale(pr, now) {
		out.complete = false
		for i := range out.reasons {
			if out.reasons[i].Kind == inboxReasonManualMerge {
				out.reasons[i].Stale = true
			}
		}
	}
	for _, group := range groups {
		if group != nil && (group.Stale || now.Sub(group.ObservedAt) > inboxEvidenceFreshnessWindow) {
			out.complete = false
		}
	}
	for _, reason := range out.reasons {
		if reason.Stale {
			out.complete = false
		}
	}

}

func inboxWorkflowStale(pr *TaskPR, now time.Time) bool {
	w := pr.WorkflowAttention
	return w != nil && (w.Stale || now.Sub(w.ObservedAt) > inboxEvidenceFreshnessWindow)
}

func collectInboxReviewReasons(out *inboxPRClassification, e *InboxEvidence, known func(*InboxEvidenceGroup) bool, add func(string, *InboxEvidenceGroup)) {
	if known(e.Reviews) && e.Reviews.RequestedReviewCount != nil && *e.Reviews.RequestedReviewCount > 0 {
		add(inboxReasonReviewRequested, e.Reviews)
	}
	if known(e.ReviewPolicy) && e.ReviewPolicy.ReviewDecision != nil {
		switch strings.ToUpper(*e.ReviewPolicy.ReviewDecision) {
		case inboxReviewRequired:
			add("review_required", e.ReviewPolicy)
		case reviewStateChangesRequested:
			add(inboxReasonChangesRequested, e.ReviewPolicy)
		case reviewStateApproved:
		default:
			out.complete = false
		}
	}

}

func collectInboxThreadReasons(out *inboxPRClassification, e *InboxEvidence, known func(*InboxEvidenceGroup) bool, add func(string, *InboxEvidenceGroup)) {
	if known(e.Threads) && e.Threads.UnresolvedReviewThreads != nil && *e.Threads.UnresolvedReviewThreads > 0 {
		add("unresolved_threads", e.Threads)
	}

	if known(e.Reviews) && e.Reviews.RequestedReviewCount == nil {
		out.complete = false
	}
	if known(e.Threads) && e.Threads.UnresolvedReviewThreads == nil {
		out.complete = false
	}
}

func collectInboxCheckReasons(out *inboxPRClassification, e *InboxEvidence, known func(*InboxEvidenceGroup) bool, add func(string, *InboxEvidenceGroup)) {
	if known(e.Checks) {
		switch strings.ToLower(e.Checks.ChecksState) {
		case checkConclusionFail, "error", string(WebhookDeliveryStatusFailed):
			add(inboxReasonChecksFailed, e.Checks)
		case checkStatusSuccess, checkStatusPending:
		case "":
			if e.Checks.ChecksObservedNone == nil || !*e.Checks.ChecksObservedNone {
				out.complete = false
			}
		default:
			out.complete = false
		}
	}

	if known(e.AutoMerge) && e.AutoMerge.AutoMergeEnabled == nil {
		out.complete = false
	}
	if known(e.Mergeability) && strings.EqualFold(e.Mergeability.MergeableState, string(WorkflowAttentionUnknown)) {
		out.complete = false
	}
}

func (c *inboxPRClassification) addWorkflowReason(pr *TaskPR, known func(*InboxEvidenceGroup) bool, add func(string, *InboxEvidenceGroup)) {
	w := pr.WorkflowAttention
	if w == nil || w.HeadSHA != pr.HeadSHA || w.State == WorkflowAttentionUnknown || !known(pr.InboxEvidence.Workflow) {
		c.complete = false
		return
	}
	switch w.State {
	case WorkflowAttentionApprovalRequired:
		add("workflow_approval", pr.InboxEvidence.Workflow)
	case WorkflowAttentionActionRequired:
		add("workflow_action", pr.InboxEvidence.Workflow)
	}
}

func inboxManualMergeReady(pr *TaskPR, autoMerge bool) bool {
	e := pr.InboxEvidence
	if autoMerge || e.AutoMerge.AutoMergeEnabled == nil || *e.AutoMerge.AutoMergeEnabled || strings.TrimSpace(e.Queue.MergeQueueState) != "" {
		return false
	}
	if e.Reviews.RequestedReviewCount == nil || *e.Reviews.RequestedReviewCount != 0 || e.Threads.UnresolvedReviewThreads == nil || *e.Threads.UnresolvedReviewThreads != 0 {
		return false
	}
	if e.ReviewPolicy.ReviewDecision != nil && strings.ToUpper(*e.ReviewPolicy.ReviewDecision) != reviewStateApproved {
		return false
	}
	if !inboxMergeabilityReady(e.Mergeability) {
		return false
	}
	return strings.ToLower(e.Checks.ChecksState) == checkStatusSuccess || (e.Checks.ChecksObservedNone != nil && *e.Checks.ChecksObservedNone)
}

func inboxMergeabilityReady(group *InboxEvidenceGroup) bool {
	return strings.ToLower(group.MergeableState) == inboxMergeClean && group.HasMergeConflicts != nil && !*group.HasMergeConflicts
}

func oldestInboxGroup(groups []*InboxEvidenceGroup) *InboxEvidenceGroup {
	oldest := groups[0]
	for _, g := range groups[1:] {
		if g.ObservedAt.Before(oldest.ObservedAt) {
			oldest = g
		}
	}
	return oldest
}

func inboxQueueActive(state string) bool {
	switch strings.ToUpper(strings.TrimSpace(state)) {
	case "", "NONE", "REMOVED", "UNKNOWN":
		return false
	default:
		return true
	}
}

func inboxMergeFactsUnknown(e *InboxEvidence, known func(*InboxEvidenceGroup) bool) bool {
	return (known(e.Mergeability) && e.Mergeability.HasMergeConflicts == nil) ||
		(known(e.AutoMerge) && e.AutoMerge.AutoMergeEnabled == nil) ||
		(known(e.Queue) && strings.EqualFold(e.Queue.MergeQueueState, inboxQueueUnknown))
}

func inboxGroupApplicable(group *InboxEvidenceGroup, pr *TaskPR, fingerprint string) bool {
	return group.Applicable(pr, "") && group.ConnectionFingerprint == fingerprint
}
