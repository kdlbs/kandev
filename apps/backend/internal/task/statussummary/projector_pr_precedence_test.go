package statussummary

import "testing"

// @covers AC-PLATFORM-BOUNDED-TASK-STATUS-DELIVERY-001.1
// @covers AC-UI-PR-TASK-STATUS-SUMMARY-001.5
func TestPullRequestAggregateStatePrecedence(t *testing.T) {
	conflicts := true
	tests := []struct {
		name string
		pr   PullRequestInput
		want string
	}{
		{
			name: "pending CI outranks blocked mergeability",
			pr: PullRequestInput{
				State:          prStateOpen,
				ChecksState:    prStatePending,
				MergeableState: prStateBlocked,
			},
			want: prStatePending,
		},
		{
			name: "failed CI outranks blocked mergeability",
			pr: PullRequestInput{
				State:          prStateOpen,
				ChecksState:    prStateFailure,
				MergeableState: prStateBlocked,
			},
			want: prStateFailure,
		},
		{
			name: "pending review outranks blocked mergeability",
			pr: PullRequestInput{
				State:              prStateOpen,
				ReviewState:        prStatePending,
				ChecksState:        prStateSuccess,
				MergeableState:     prStateBlocked,
				RequiredReviews:    2,
				PendingReviewCount: 1,
			},
			want: prStateAwaiting,
		},
		{
			name: "blocked mergeability remains visible after CI passes",
			pr: PullRequestInput{
				State:          prStateOpen,
				ChecksState:    prStateSuccess,
				MergeableState: prStateBlocked,
			},
			want: prStateBlocked,
		},
		{
			name: "pending review without CI signal remains yellow",
			pr: PullRequestInput{
				State:          prStateOpen,
				ReviewState:    prStatePending,
				MergeableState: prStateBlocked,
			},
			want: prStatePending,
		},
		{
			name: "dirty mergeability outranks pending CI",
			pr: PullRequestInput{
				State:          prStateOpen,
				ChecksState:    prStatePending,
				MergeableState: prStateDirty,
			},
			want: prStateFailure,
		},
		{
			name: "independent conflict flag outranks pending checks",
			pr: PullRequestInput{
				State:             prStateOpen,
				HasMergeConflicts: &conflicts,
				ChecksState:       prStatePending,
				MergeableState:    "clean",
			},
			want: prStateFailure,
		},
		{
			name: "approval with passed checks and review requested is pending",
			pr: PullRequestInput{
				State:                    prStateOpen,
				ChecksState:              prStateSuccess,
				ReviewState:              prStatePending,
				RequiredReviews:          1,
				PendingReviewCount:       1,
				WorkflowAttentionState:   "approval_required",
				WorkflowAttentionHeadSHA: "head-a",
				HeadSHA:                  "head-a",
			},
			want: prStatePending,
		},
		{
			name: "generic workflow attention is pending",
			pr: PullRequestInput{
				State:                    prStateOpen,
				ChecksState:              prStateSuccess,
				WorkflowAttentionState:   "action_required",
				WorkflowAttentionHeadSHA: "head-a",
				HeadSHA:                  "head-a",
			},
			want: prStatePending,
		},
		{
			name: "conflict outranks workflow approval",
			pr: PullRequestInput{
				State:                    prStateOpen,
				HasMergeConflicts:        &conflicts,
				WorkflowAttentionState:   "approval_required",
				WorkflowAttentionHeadSHA: "head-a",
				HeadSHA:                  "head-a",
			},
			want: prStateFailure,
		},
		{
			name: "draft outranks workflow approval",
			pr: PullRequestInput{
				State:                    prStateOpen,
				MergeableState:           prStateDraft,
				WorkflowAttentionState:   "approval_required",
				WorkflowAttentionHeadSHA: "head-a",
				HeadSHA:                  "head-a",
			},
			want: prStateDraft,
		},
		{
			name: "queue outranks workflow approval",
			pr: PullRequestInput{
				State:                    prStateOpen,
				MergeQueueState:          "queued",
				WorkflowAttentionState:   "approval_required",
				WorkflowAttentionHeadSHA: "head-a",
				HeadSHA:                  "head-a",
			},
			want: prStateQueued,
		},
		{
			name: "failure outranks workflow approval",
			pr: PullRequestInput{
				State:                    prStateOpen,
				ChecksState:              prStateFailure,
				WorkflowAttentionState:   "approval_required",
				WorkflowAttentionHeadSHA: "head-a",
				HeadSHA:                  "head-a",
			},
			want: prStateFailure,
		},
		{
			name: "wrong-head approval does not turn pending review pending",
			pr: PullRequestInput{
				State:                    prStateOpen,
				ChecksState:              prStateSuccess,
				ReviewState:              prStatePending,
				PendingReviewCount:       1,
				WorkflowAttentionState:   "approval_required",
				WorkflowAttentionHeadSHA: "head-b",
				HeadSHA:                  "head-a",
			},
			want: prStateAwaiting,
		},
		{
			name: "definitive clear restores awaiting review",
			pr: PullRequestInput{
				State:                    prStateOpen,
				ChecksState:              prStateSuccess,
				ReviewState:              prStatePending,
				PendingReviewCount:       1,
				WorkflowAttentionState:   "none",
				WorkflowAttentionHeadSHA: "head-a",
				HeadSHA:                  "head-a",
			},
			want: prStateAwaiting,
		},
		{
			name: "display progress outranks stale provider failure",
			pr: PullRequestInput{
				State:                prStateOpen,
				ChecksState:          prStateFailure,
				CheckDisplayState:    prStatePending,
				CheckDisplayHeadSHA:  "head-a",
				CheckDisplayObserved: true,
				HeadSHA:              "head-a",
			},
			want: prStatePending,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := BuildFromAuthoritative(RebuildInput{
				PRObserved:   true,
				PullRequests: []PullRequestInput{test.pr},
			})
			if got.PullRequest == nil {
				t.Fatal("pull request summary is nil")
			}
			if got.PullRequest.AggregateState != test.want {
				t.Fatalf("aggregate state = %q, want %q", got.PullRequest.AggregateState, test.want)
			}
		})
	}
}

// @covers AC-UI-PR-TASK-STATUS-SUMMARY-001.5
// @covers AC-UI-PR-TASK-STATUS-SUMMARY-001.8
func TestPullRequestAggregateStateAcrossPullRequests(t *testing.T) {
	tests := []struct {
		name string
		prs  []PullRequestInput
		want string
	}{
		{
			name: "pending outranks blocked",
			prs: []PullRequestInput{
				{Key: "pending", State: prStateOpen, ChecksState: prStatePending},
				{Key: "blocked", State: prStateOpen, ChecksState: prStateSuccess, MergeableState: prStateBlocked},
			},
			want: prStatePending,
		},
		{
			name: "awaiting review outranks blocked",
			prs: []PullRequestInput{
				{
					Key:                "awaiting",
					State:              prStateOpen,
					ReviewState:        prStatePending,
					ChecksState:        prStateSuccess,
					PendingReviewCount: 1,
				},
				{Key: "blocked", State: prStateOpen, ChecksState: prStateSuccess, MergeableState: prStateBlocked},
			},
			want: prStateAwaiting,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := BuildFromAuthoritative(RebuildInput{
				PRObserved:   true,
				PullRequests: test.prs,
			})
			if got.PullRequest == nil {
				t.Fatal("pull request summary is nil")
			}
			if got.PullRequest.AggregateState != test.want {
				t.Fatalf("aggregate state = %q, want %q", got.PullRequest.AggregateState, test.want)
			}
		})
	}
}

func TestPullRequestSummaryPreservesConflictAlongsideDraftAndFailingChecks(t *testing.T) {
	conflicts := true
	got := BuildFromAuthoritative(RebuildInput{
		PRObserved: true,
		PullRequests: []PullRequestInput{
			{Key: "draft", State: prStateOpen, MergeableState: prStateDraft, HasMergeConflicts: &conflicts},
			{Key: "failing", State: prStateOpen, ChecksState: prStateFailure},
		},
	})
	if got.PullRequest == nil || !got.PullRequest.HasMergeConflicts {
		t.Fatalf("conflict lost in aggregate: %+v", got.PullRequest)
	}
}
