package github

import (
	"context"
	"strings"
	"time"
)

// InboxPreviousHead keeps one provider snapshot, never a rendered row or membership latch.
type InboxPreviousHead struct {
	HeadSHA    string             `json:"head_sha"`
	BaseBranch string             `json:"base_branch"`
	IsDraft    *bool              `json:"is_draft,omitempty"`
	Evidence   *InboxEvidence     `json:"evidence"`
	Workflow   *WorkflowAttention `json:"workflow,omitempty"`
}

func inboxEvidenceMaxObservedAt(e *InboxEvidence) time.Time {
	if e == nil {
		return time.Time{}
	}
	at := e.IdentityObservedAt
	for _, group := range []*InboxEvidenceGroup{e.Reviews, e.ReviewHistory, e.ReviewPolicy, e.Checks, e.Threads, e.Mergeability, e.Queue, e.AutoMerge, e.Workflow} {
		if group != nil && group.ObservedAt.After(at) {
			at = group.ObservedAt
		}
	}
	return at
}

func clearResolvedPreviousInboxHead(ctx context.Context, tp *TaskPR, status *PRStatus, next *InboxEvidence, head string) {
	if next == nil || next.PreviousHead == nil || tp == nil {
		return
	}
	probe := resolvedPreviousHeadProbe(tp, status, next, head)
	at := inboxEvidenceMaxObservedAt(next)
	if at.IsZero() && probe.WorkflowAttention != nil {
		at = probe.WorkflowAttention.ObservedAt
	}
	if classifyCurrentInboxPR(probe, false, inboxEvidenceFingerprint(ctx), at).complete {
		next.PreviousHead = nil
	}
}

func resolvedPreviousHeadProbe(tp *TaskPR, status *PRStatus, next *InboxEvidence, head string) *TaskPR {
	state, baseBranch := tp.State, tp.BaseBranch
	isDraft, workflow := tp.IsDraft, tp.WorkflowAttention
	if status != nil && status.PR != nil {
		if status.PR.State != "" {
			state = status.PR.State
		}
		if status.PR.BaseBranch != "" {
			baseBranch = status.PR.BaseBranch
		}
	}
	if status != nil {
		isDraft, _, _, _, _ = resolveTaskPROutcomeFields(tp, status)
		workflow = resolveTaskPRWorkflowAttention(tp, status, head)
	}
	if state == "" {
		state = prStateOpen
	}
	return &TaskPR{
		DetachedAt: tp.DetachedAt, State: state, BaseBranch: baseBranch, HeadSHA: head,
		IsDraft: isDraft, InboxEvidence: next, WorkflowAttention: workflow,
	}
}

func retainPreviousInboxHead(ctx context.Context, row *TaskPR, next *InboxEvidence, head string) {
	if row.HeadSHA == "" || head == row.HeadSHA || row.InboxEvidence == nil {
		return
	}
	fingerprint := inboxEvidenceFingerprint(ctx)
	at := inboxEvidenceMaxObservedAt(row.InboxEvidence)
	current := classifyCurrentInboxPR(row, false, fingerprint, at)
	previous := classifyPreviousInboxHead(row, false, fingerprint, at)
	if len(current.reasons) == 0 {
		if len(previous.reasons) == 0 {
			next.PreviousHead = nil
		}
		return
	}
	evidence := cloneInboxEvidence(row.InboxEvidence)
	evidence.PreviousHead = nil
	next.PreviousHead = &InboxPreviousHead{HeadSHA: row.HeadSHA, BaseBranch: row.BaseBranch, IsDraft: clonePointer(row.IsDraft), Evidence: evidence, Workflow: cloneWorkflowAttention(row.WorkflowAttention)}
}

func classifyInboxPR(pr *TaskPR, autoMerge bool, fingerprint string, now time.Time) inboxPRClassification {
	current := classifyCurrentInboxPR(pr, autoMerge, fingerprint, now)
	if len(current.reasons) > 0 || current.complete {
		return current
	}
	previous := classifyPreviousInboxHead(pr, autoMerge, fingerprint, now)
	current.reasons = previous.reasons
	return current
}

func classifyPreviousInboxHead(pr *TaskPR, autoMerge bool, fingerprint string, now time.Time) inboxPRClassification {
	out := inboxPRClassification{}
	if pr == nil || pr.DetachedAt != nil || pr.State != prStateOpen || (pr.IsDraft != nil && *pr.IsDraft) || pr.InboxEvidence == nil || pr.InboxEvidence.PreviousHead == nil {
		return out
	}
	previous := pr.InboxEvidence.PreviousHead
	old := &TaskPR{HeadSHA: previous.HeadSHA, BaseBranch: previous.BaseBranch, State: prStateOpen, IsDraft: previous.IsDraft, InboxEvidence: previous.Evidence, WorkflowAttention: previous.Workflow}
	historical := classifyCurrentInboxPR(old, autoMerge, fingerprint, now)
	for _, reason := range historical.reasons {
		if inboxPreviousReasonResolved(pr, reason.Kind, autoMerge, fingerprint) {
			continue
		}
		reason.Stale = true
		reason.PreviousHeadSHA = previous.HeadSHA
		out.reasons = append(out.reasons, reason)
	}
	return out
}

func inboxPreviousReasonResolved(pr *TaskPR, kind string, autoMerge bool, fingerprint string) bool {
	e := pr.InboxEvidence
	known := func(g *InboxEvidenceGroup) bool {
		return inboxGroupApplicable(g, pr, fingerprint)
	}
	switch kind {
	case inboxReasonReviewRequested:
		return known(e.Reviews) && e.Reviews.RequestedReviewCount != nil
	case "review_required", inboxReasonChangesRequested:
		return known(e.ReviewPolicy) && inboxPreviousPolicyResolved(e.ReviewPolicy)
	case "unresolved_threads":
		return known(e.Threads) && e.Threads.UnresolvedReviewThreads != nil
	case inboxReasonChecksFailed:
		return known(e.Checks) && inboxPreviousChecksResolved(e.Checks)
	case "merge_conflict":
		return known(e.Mergeability) && e.Mergeability.HasMergeConflicts != nil
	case "workflow_approval", "workflow_action":
		return known(e.Workflow)
	case "merge_queue_action":
		return known(e.Queue)
	case inboxReasonManualMerge:
		return autoMerge || inboxPreviousManualMergeResolved(e, known)
	}
	return false
}

func inboxPreviousPolicyResolved(group *InboxEvidenceGroup) bool {
	return group.ReviewDecision == nil || strings.EqualFold(*group.ReviewDecision, reviewStateApproved)
}

func inboxPreviousChecksResolved(group *InboxEvidenceGroup) bool {
	return group.ChecksState == checkStatusSuccess || group.ChecksState == checkStatusPending || (group.ChecksObservedNone != nil && *group.ChecksObservedNone)
}

func inboxPreviousManualMergeResolved(e *InboxEvidence, known func(*InboxEvidenceGroup) bool) bool {
	if known(e.AutoMerge) && e.AutoMerge.AutoMergeEnabled != nil && *e.AutoMerge.AutoMergeEnabled {
		return true
	}
	if known(e.Checks) && e.Checks.ChecksState == checkStatusPending {
		return true
	}
	if known(e.Queue) && inboxQueueActive(e.Queue.MergeQueueState) {
		return true
	}
	if known(e.Mergeability) && inboxPreviousMergeabilityBlocked(e.Mergeability) {
		return true
	}
	return known(e.ReviewPolicy) && e.ReviewPolicy.ReviewDecision != nil && !strings.EqualFold(*e.ReviewPolicy.ReviewDecision, reviewStateApproved)
}

func inboxPreviousMergeabilityBlocked(group *InboxEvidenceGroup) bool {
	if group.HasMergeConflicts != nil && *group.HasMergeConflicts {
		return true
	}
	state := strings.TrimSpace(group.MergeableState)
	if state == "" || strings.EqualFold(state, string(WorkflowAttentionUnknown)) {
		return false
	}
	return !strings.EqualFold(state, inboxMergeClean)
}
