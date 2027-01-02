package github

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func inboxTestPR(now time.Time) *TaskPR {
	no, zero, approved := false, 0, "APPROVED"
	base := InboxEvidenceGroup{HeadSHA: "head", ObservedAt: now, ConnectionFingerprint: "fp"}
	reviews, history, policy, checks, threads, merge, queue, auto, workflow := base, base, base, base, base, base, base, base, base
	reviews.RequestedReviewCount = &zero
	history.ReviewCount = &zero
	policy.ReviewDecision = &approved
	checks.ChecksState = "success"
	threads.UnresolvedReviewThreads = &zero
	merge.MergeableState, merge.HasMergeConflicts = "clean", &no
	auto.AutoMergeEnabled = &no
	return &TaskPR{ID: "association", TaskID: "task", WorkspaceID: "workspace", Owner: "acme", Repo: "app", PRNumber: 1, State: "open", HeadSHA: "head", BaseBranch: "main", IsDraft: &no,
		WorkflowAttention: &WorkflowAttention{State: WorkflowAttentionNone, HeadSHA: "head", ObservedAt: now},
		InboxEvidence:     &InboxEvidence{BaseSHA: "base", Reviews: &reviews, ReviewHistory: &history, ReviewPolicy: &policy, Checks: &checks, Threads: &threads, Mergeability: &merge, Queue: &queue, AutoMerge: &auto, Workflow: &workflow}}
}

func TestInboxAttentionDecisionTable(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name     string
		change   func(*TaskPR)
		auto     bool
		want     []string
		complete bool
	}{
		{"manual merge", func(*TaskPR) {}, false, []string{"awaiting_manual_merge"}, true},
		{"required review", func(p *TaskPR) { v := "REVIEW_REQUIRED"; p.InboxEvidence.ReviewPolicy.ReviewDecision = &v }, false, []string{"review_required"}, true},
		{"requested review", func(p *TaskPR) { v := 1; p.InboxEvidence.Reviews.RequestedReviewCount = &v }, false, []string{"review_requested"}, true},
		{"unresolved review threads", func(p *TaskPR) { v := 1; p.InboxEvidence.Threads.UnresolvedReviewThreads = &v }, false, []string{"unresolved_threads"}, true},
		{"historical comment is not request", func(p *TaskPR) { p.PendingReviewCount = 12; p.ReviewState = "pending" }, false, []string{"awaiting_manual_merge"}, true},
		{"changes and check failure", func(p *TaskPR) {
			v := "CHANGES_REQUESTED"
			p.InboxEvidence.ReviewPolicy.ReviewDecision = &v
			p.InboxEvidence.Checks.ChecksState = "failure"
		}, false, []string{"changes_requested", "checks_failed"}, true},
		{"pending only", func(p *TaskPR) { p.InboxEvidence.Checks.ChecksState = "pending" }, false, nil, true},
		{"removed after checks recover", func(p *TaskPR) {
			p.InboxEvidence.Queue.MergeQueueLastRemovalBeforeSHA = "head"
			p.InboxEvidence.Queue.MergeQueueLastRemovalReason = "checks_failed"
		}, false, []string{"merge_queue_action"}, true},
		{"reentered queue supersedes removal", func(p *TaskPR) {
			p.InboxEvidence.Queue.MergeQueueLastRemovalBeforeSHA = "head"
			p.InboxEvidence.Queue.MergeQueueLastRemovalReason = "checks_failed"
			p.InboxEvidence.Queue.MergeQueueState = "QUEUED"
		}, false, nil, true},
		{"queue only", func(p *TaskPR) { p.InboxEvidence.Queue.MergeQueueState = "QUEUED" }, false, nil, true},
		{"queue with required review", func(p *TaskPR) {
			p.InboxEvidence.Queue.MergeQueueState = "QUEUED"
			v := "REVIEW_REQUIRED"
			p.InboxEvidence.ReviewPolicy.ReviewDecision = &v
		}, false, []string{"review_required"}, true},
		{"Kandev auto merge", func(*TaskPR) {}, true, nil, true},
		{"native auto merge", func(p *TaskPR) { yes := true; p.InboxEvidence.AutoMerge.AutoMergeEnabled = &yes }, false, nil, true},
		{"historical ever armed is not current", func(p *TaskPR) { p.AutoMergeObservedAt = &now }, false, []string{"awaiting_manual_merge"}, true},
		{"draft", func(p *TaskPR) { yes := true; p.IsDraft = &yes }, false, nil, true},
		{"closed", func(p *TaskPR) { p.State = "closed" }, false, nil, true},
		{"missing evidence", func(p *TaskPR) { p.InboxEvidence = nil }, false, nil, false},
		{"new head", func(p *TaskPR) { p.HeadSHA = "next-head" }, false, nil, false},
		{"credential change", func(p *TaskPR) { p.InboxEvidence.ReviewPolicy.ConnectionFingerprint = "old" }, false, nil, false},
		{"unsupported policy", func(p *TaskPR) { p.InboxEvidence.ReviewPolicy = nil }, false, nil, false},
		{"stale positive", func(p *TaskPR) { p.InboxEvidence.ReviewPolicy.Stale = true }, false, []string{"awaiting_manual_merge"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pr := inboxTestPR(now)
			tc.change(pr)
			result := classifyInboxPR(pr, tc.auto, "fp", now)
			var kinds []string
			for _, r := range result.reasons {
				kinds = append(kinds, r.Kind)
			}
			require.Equal(t, tc.want, kinds)
			require.Equal(t, tc.complete, result.complete)
		})
	}
}

func TestInboxAttentionUnknownChecksDoNotImplyNoChecks(t *testing.T) {
	now := time.Now().UTC()
	pr := inboxTestPR(now)
	pr.InboxEvidence.Checks.ChecksState = ""
	require.Empty(t, classifyInboxPR(pr, false, "fp", now).reasons)
	require.False(t, classifyInboxPR(pr, false, "fp", now).complete)
	yes := true
	pr.InboxEvidence.Checks.ChecksObservedNone = &yes
	require.Equal(t, "awaiting_manual_merge", classifyInboxPR(pr, false, "fp", now).reasons[0].Kind)
}

func TestInboxAttentionStaleWaitingEvidenceCannotClaimEmptyCoverage(t *testing.T) {
	now := time.Now().UTC()
	pr := inboxTestPR(now)
	pr.InboxEvidence.Checks.ChecksState = "pending"
	pr.InboxEvidence.Checks.Stale = true
	result := classifyInboxPR(pr, false, "fp", now)
	require.Empty(t, result.reasons)
	require.False(t, result.complete)
}

func TestInboxAttentionWorkflowBlockerDoesNotDependOnBaseMergeability(t *testing.T) {
	now := time.Now().UTC()
	pr := inboxTestPR(now)
	pr.InboxEvidence.Mergeability = nil
	pr.WorkflowAttention.State = WorkflowAttentionApprovalRequired
	result := classifyInboxPR(pr, false, "fp", now)
	require.Len(t, result.reasons, 1)
	require.Equal(t, "workflow_approval", result.reasons[0].Kind)
	require.False(t, result.complete)
}

func TestInboxAttentionStaleWorkflowNoneQualifiesManualMerge(t *testing.T) {
	now := time.Now().UTC()
	for _, aged := range []bool{false, true} {
		pr := inboxTestPR(now)
		if aged {
			pr.WorkflowAttention.ObservedAt = now.Add(-2 * inboxEvidenceFreshnessWindow)
		} else {
			pr.WorkflowAttention.Stale = true
		}
		result := classifyInboxPR(pr, false, "fp", now)
		require.Len(t, result.reasons, 1)
		require.Equal(t, "awaiting_manual_merge", result.reasons[0].Kind)
		require.True(t, result.reasons[0].Stale)
		require.False(t, result.complete)
	}
}
