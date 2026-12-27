package statussummary

import (
	"fmt"
	"testing"
)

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
			name: "requested reviews outrank unresolved comments and blocked mergeability",
			pr: PullRequestInput{
				State:                 prStateOpen,
				ReviewState:           prStatePending,
				ChecksState:           prStateSuccess,
				MergeableState:        prStateBlocked,
				PendingReviewCount:    2,
				UnresolvedReviewCount: 1,
			},
			want: prStateAwaiting,
		},
		{
			name: "unresolved comments preserve blocked status without review evidence",
			pr: PullRequestInput{
				State:                 prStateOpen,
				ChecksState:           prStateSuccess,
				MergeableState:        prStateBlocked,
				UnresolvedReviewCount: 1,
			},
			want: prStateBlocked,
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

func TestPullRequestSummaryDoesNotBorrowDraftConflictForActivePR(t *testing.T) {
	conflicts := true
	got := BuildFromAuthoritative(RebuildInput{
		PRObserved: true,
		PullRequests: []PullRequestInput{
			{Key: "draft", State: prStateOpen, Number: 1, MergeableState: prStateDraft, HasMergeConflicts: &conflicts},
			{Key: "failing", State: prStateOpen, Number: 2, ChecksState: prStateFailure},
		},
	})
	if got.PullRequest == nil {
		t.Fatal("pull request summary is nil")
	}
	if got.PullRequest.Number != 2 || got.PullRequest.HasMergeConflicts {
		t.Fatalf("draft conflict leaked into active winner: %+v", got.PullRequest)
	}
	if got.PullRequest.AggregateState != prStateFailure {
		t.Fatalf("active PR state = %q, want failure", got.PullRequest.AggregateState)
	}
}

func TestPullRequestSummaryMultiPRAggregateStateMatchesHydratedColor(t *testing.T) {
	tests := []struct {
		name string
		pr   PullRequestInput
		want string
	}{
		{
			name: "neutral open PR remains muted",
			pr:   PullRequestInput{State: prStateOpen, Number: 1},
			want: prStateNeutral,
		},
		{
			name: "behind PR is pending",
			pr:   PullRequestInput{State: prStateOpen, Number: 1, MergeableState: "behind"},
			want: prStatePending,
		},
		{
			name: "approved successful PR without clean mergeability is passing",
			pr: PullRequestInput{
				State:          prStateOpen,
				Number:         1,
				ReviewState:    prStateApproved,
				ChecksState:    prStateSuccess,
				MergeableState: "unknown",
			},
			want: prStatePassing,
		},
		{
			name: "ready PR requires a clean branch",
			pr: PullRequestInput{
				State:          prStateOpen,
				Number:         1,
				ChecksState:    prStateSuccess,
				ReviewState:    prStateApproved,
				MergeableState: "clean",
			},
			want: prStateReady,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			second := test.pr
			second.Key = "winner"
			second.Number = 2
			got := BuildFromAuthoritative(RebuildInput{
				PRObserved: true,
				PullRequests: []PullRequestInput{
					{Key: "sibling", State: prStateClosed, Number: 3},
					second,
				},
			})
			if got.PullRequest == nil {
				t.Fatal("pull request summary is nil")
			}
			if got.PullRequest.Number != 2 || got.PullRequest.AggregateState != test.want {
				t.Fatalf("winner summary = (#%d, %q), want (#2, %q)", got.PullRequest.Number, got.PullRequest.AggregateState, test.want)
			}
		})
	}
}

func TestPullRequestSummaryMultiPRStatusMatchesHydratedPrecedence(t *testing.T) {
	conflictFalse := false
	reviewDecisionRequired := true
	reviewDecisionNotRequired := false
	tests := []struct {
		name string
		pr   PullRequestInput
		want string
	}{
		{
			name: "pending review without review counts is awaiting review",
			pr: PullRequestInput{
				State:       prStateOpen,
				Number:      2,
				ChecksState: prStateSuccess,
				ReviewState: prStatePending,
			},
			want: prStateAwaiting,
		},
		{
			name: "pending review without passed checks remains pending before branch protection",
			pr: PullRequestInput{
				State:          prStateOpen,
				Number:         2,
				ReviewState:    prStatePending,
				MergeableState: prStateBlocked,
			},
			want: prStatePending,
		},
		{
			name: "explicitly clear dirty mergeability can still pass checks",
			pr: PullRequestInput{
				State:             prStateOpen,
				Number:            2,
				ChecksState:       prStateSuccess,
				ReviewState:       prStateApproved,
				MergeableState:    prStateDirty,
				HasMergeConflicts: &conflictFalse,
			},
			want: prStatePassing,
		},
		{
			name: "provider success keeps ready color over pending display checks",
			pr: PullRequestInput{
				State:                prStateOpen,
				Number:               2,
				ChecksState:          prStateSuccess,
				CheckDisplayState:    prStatePending,
				CheckDisplayHeadSHA:  "head-2",
				CheckDisplayObserved: true,
				HeadSHA:              "head-2",
				ReviewState:          prStateApproved,
				MergeableState:       "clean",
			},
			want: prStateReady,
		},
		{
			name: "explicit review requirement applies when required count is zero",
			pr: PullRequestInput{
				State: prStateOpen, Number: 2, ChecksState: prStateSuccess,
				MergeableState: "clean", RequiredReviewsUnmet: &reviewDecisionRequired,
			},
			want: prStateAwaiting,
		},
		{
			name: "explicitly satisfied review decision allows blank review state",
			pr: PullRequestInput{
				State: prStateOpen, Number: 2, ChecksState: prStateSuccess,
				MergeableState: "clean", RequiredReviews: 2, ReviewCount: 1,
				RequiredReviewsUnmet: &reviewDecisionNotRequired,
			},
			want: prStateReady,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pr := test.pr
			pr.Key = "active"
			got := BuildFromAuthoritative(RebuildInput{
				PRObserved: true,
				PullRequests: []PullRequestInput{
					{Key: "terminal", State: prStateClosed, Number: 3},
					pr,
				},
			})
			if got.PullRequest == nil {
				t.Fatal("pull request summary is nil")
			}
			if got.PullRequest.AggregateState != test.want {
				t.Fatalf("multi-PR aggregate state = %q, want %q", got.PullRequest.AggregateState, test.want)
			}
		})
	}
}

func TestPullRequestSummarySinglePRAggregateStateRemainsUnchanged(t *testing.T) {
	got := BuildFromAuthoritative(RebuildInput{
		PRObserved: true,
		PullRequests: []PullRequestInput{
			{State: prStateOpen, Number: 1},
		},
	})
	if got.PullRequest == nil || got.PullRequest.AggregateState != prStateReady {
		t.Fatalf("single-PR aggregate state = %+v, want ready", got.PullRequest)
	}
}

// @covers AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.1
// @covers AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.2
// @covers AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.3
func TestPullRequestSummaryUsesOneWinnerAcrossOpenDraftAndActivePRs(t *testing.T) {
	conflicts := true
	got := BuildFromAuthoritative(RebuildInput{
		PRObserved: true,
		PullRequests: []PullRequestInput{
			{
				Key:                      "draft",
				State:                    prStateOpen,
				Number:                   3920,
				URL:                      "https://github.com/acme/widget/pull/3920",
				MergeableState:           prStateDraft,
				HasMergeConflicts:        &conflicts,
				AutoFixEnabled:           true,
				HeadSHA:                  "draft-head",
				WorkflowAttentionState:   "approval_required",
				WorkflowAttentionHeadSHA: "draft-head",
			},
			{
				Key:                  "active",
				Owner:                "acme",
				Repo:                 "widget",
				State:                prStateOpen,
				Number:               5953,
				URL:                  "https://github.com/acme/widget/pull/5953",
				ChecksState:          prStatePending,
				CheckDisplayState:    prStatePending,
				CheckDisplayHeadSHA:  "active-head",
				CheckDisplayObserved: true,
				HeadSHA:              "active-head",
				AutoMergeEnabled:     true,
			},
		},
	})
	if got.PullRequest == nil {
		t.Fatal("pull request summary is nil")
	}
	summary := got.PullRequest
	if summary.Count != 2 || summary.OpenCount != 2 {
		t.Fatalf("counts = (%d, %d), want (2, 2)", summary.Count, summary.OpenCount)
	}
	if summary.Number != 5953 || summary.URL != "https://github.com/acme/widget/pull/5953" || summary.AggregateState != prStatePending {
		t.Fatalf("winner identity and state = (%d, %q, %q), want active #5953 pending", summary.Number, summary.URL, summary.AggregateState)
	}
	if summary.HasMergeConflicts || summary.MergeConflictPRNumber != 0 {
		t.Fatalf("collapsed conflict = (%v, #%d), want no conflict from the active winner", summary.HasMergeConflicts, summary.MergeConflictPRNumber)
	}
	if summary.CIState != prCIStateInProgress || summary.CIPRNumber != 5953 || summary.CornerHasProgress {
		t.Fatalf("collapsed CI and corner = (%q, #%d, %v), want running #5953 with no borrowed corner state", summary.CIState, summary.CIPRNumber, summary.CornerHasProgress)
	}
	if summary.WorkflowApprovalRequired || !summary.AutoFixEnabled || !summary.AutoMergeEnabled {
		t.Fatalf("winner approval and task automation = (%v, %v, %v), want false, true, true", summary.WorkflowApprovalRequired, summary.AutoFixEnabled, summary.AutoMergeEnabled)
	}
}

// @covers AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.1
// @covers AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.2
func TestPullRequestSummaryWinnerUsesUnifiedAttentionOrder(t *testing.T) {
	conflict := true
	openPR := func(number int, overrides PullRequestInput) PullRequestInput {
		pr := PullRequestInput{
			State:  prStateOpen,
			Number: number,
			URL:    fmt.Sprintf("https://github.com/acme/widget/pull/%d", number),
		}
		pr.Key = fmt.Sprintf("pr-%d", number)
		pr.ReviewState = overrides.ReviewState
		pr.ChecksState = overrides.ChecksState
		pr.CheckDisplayState = overrides.CheckDisplayState
		pr.CheckDisplayHeadSHA = overrides.CheckDisplayHeadSHA
		pr.CheckDisplayObserved = overrides.CheckDisplayObserved
		pr.CheckDisplayActive = overrides.CheckDisplayActive
		pr.HeadSHA = overrides.HeadSHA
		pr.MergeableState = overrides.MergeableState
		pr.HasMergeConflicts = overrides.HasMergeConflicts
		pr.MergeQueueState = overrides.MergeQueueState
		pr.ReviewCount = overrides.ReviewCount
		pr.PendingReviewCount = overrides.PendingReviewCount
		pr.RequiredReviews = overrides.RequiredReviews
		pr.WorkflowAttentionState = overrides.WorkflowAttentionState
		pr.WorkflowAttentionHeadSHA = overrides.WorkflowAttentionHeadSHA
		return pr
	}
	activeFailure := func() PullRequestInput {
		return PullRequestInput{
			ChecksState: prStateFailure, CheckDisplayState: prStateFailure,
			CheckDisplayHeadSHA: "head", CheckDisplayObserved: true,
			CheckDisplayActive: true, HeadSHA: "head",
		}
	}
	runningChecks := func() PullRequestInput {
		return PullRequestInput{
			ChecksState: prStatePending, CheckDisplayState: prStatePending,
			CheckDisplayHeadSHA: "head", CheckDisplayObserved: true, HeadSHA: "head",
		}
	}
	workflow := func(attention string) PullRequestInput {
		return PullRequestInput{
			HeadSHA: "head", WorkflowAttentionState: attention,
			WorkflowAttentionHeadSHA: "head",
		}
	}
	tests := []struct {
		name string
		high PullRequestInput
		low  PullRequestInput
	}{
		{name: "conflict with failing active checks over conflict with running checks", high: func() PullRequestInput { p := openPR(200, activeFailure()); p.HasMergeConflicts = &conflict; return p }(), low: func() PullRequestInput { p := openPR(1, runningChecks()); p.HasMergeConflicts = &conflict; return p }()},
		{name: "conflict with running checks over idle conflict", high: func() PullRequestInput { p := openPR(200, runningChecks()); p.HasMergeConflicts = &conflict; return p }(), low: func() PullRequestInput { p := openPR(1, PullRequestInput{}); p.HasMergeConflicts = &conflict; return p }()},
		{name: "idle conflict over active failure", high: func() PullRequestInput {
			p := openPR(200, PullRequestInput{})
			p.HasMergeConflicts = &conflict
			return p
		}(), low: openPR(1, activeFailure())},
		{name: "active failure over idle failure", high: openPR(200, activeFailure()), low: openPR(1, PullRequestInput{ChecksState: prStateFailure})},
		{name: "failure over workflow approval", high: openPR(200, PullRequestInput{ChecksState: prStateFailure}), low: openPR(1, workflow("approval_required"))},
		{name: "workflow approval over workflow attention", high: openPR(200, workflow("approval_required")), low: openPR(1, workflow(prStateActionRequired))},
		{name: "workflow attention over running checks", high: openPR(200, PullRequestInput{ChecksState: prStateUnstable}), low: openPR(1, runningChecks())},
		{name: "running checks over awaiting review", high: openPR(200, runningChecks()), low: openPR(1, PullRequestInput{ChecksState: prStateSuccess, ReviewState: prStatePending, PendingReviewCount: 1})},
		{name: "awaiting review over blocked", high: openPR(200, PullRequestInput{ChecksState: prStateSuccess, ReviewState: prStatePending, PendingReviewCount: 1}), low: openPR(1, PullRequestInput{ChecksState: prStateSuccess, MergeableState: prStateBlocked})},
		{name: "required approval shortfall over blocked", high: openPR(200, PullRequestInput{ChecksState: prStateSuccess, ReviewState: prStateApproved, MergeableState: "clean", ReviewCount: 1, RequiredReviews: 2}), low: openPR(1, PullRequestInput{ChecksState: prStateSuccess, MergeableState: prStateBlocked})},
		{name: "blocked over queued", high: openPR(200, PullRequestInput{ChecksState: prStateSuccess, MergeableState: prStateBlocked}), low: openPR(1, PullRequestInput{MergeQueueState: "queued"})},
		{name: "queued over ready", high: openPR(200, PullRequestInput{MergeQueueState: "queued"}), low: openPR(1, PullRequestInput{ChecksState: prStateSuccess, ReviewState: prStateApproved, MergeableState: "clean"})},
		{name: "ready over passing", high: openPR(200, PullRequestInput{ChecksState: prStateSuccess, ReviewState: prStateApproved, MergeableState: "clean"}), low: openPR(1, PullRequestInput{ChecksState: prStateSuccess})},
		{name: "passing over neutral", high: openPR(200, PullRequestInput{ChecksState: prStateSuccess}), low: openPR(1, PullRequestInput{})},
		{name: "closed over merged", high: PullRequestInput{Key: "closed", State: prStateClosed, Number: 200}, low: PullRequestInput{Key: "merged", State: prStateMerged, Number: 1}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := BuildFromAuthoritative(RebuildInput{
				PRObserved:   true,
				PullRequests: []PullRequestInput{test.low, test.high},
			})
			if got.PullRequest == nil || got.PullRequest.Number != test.high.Number {
				t.Fatalf("winner = %+v, want #%d", got.PullRequest, test.high.Number)
			}
		})
	}
}

// @covers AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.1
// @covers AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.2
func TestPullRequestSummaryDraftFallbackAndDeterministicTies(t *testing.T) {
	conflict := true
	tests := []struct {
		name string
		prs  []PullRequestInput
		want int
		url  string
	}{
		{
			name: "all drafts use the attention winner",
			prs: []PullRequestInput{
				{Key: "draft-neutral", State: prStateOpen, Number: 1, MergeableState: prStateDraft},
				{Key: "draft-conflict", State: prStateOpen, Number: 2, MergeableState: prStateDraft, HasMergeConflicts: &conflict},
			},
			want: 2,
		},
		{
			name: "lowest number breaks equal-rank tie",
			prs: []PullRequestInput{
				{Key: "higher-number", State: prStateOpen, Number: 43, ChecksState: prStateFailure},
				{Key: "lower-number", State: prStateOpen, Number: 42, ChecksState: prStateFailure},
			},
			want: 42,
		},
		{
			name: "lexicographic URL breaks equal-number tie",
			prs: []PullRequestInput{
				{Key: "a-observation", State: prStateOpen, Number: 42, URL: "https://github.com/z/repo/pull/42", ChecksState: prStateFailure},
				{Key: "z-observation", State: prStateOpen, Number: 42, URL: "https://github.com/a/repo/pull/42", ChecksState: prStateFailure},
			},
			want: 42,
			url:  "https://github.com/a/repo/pull/42",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := BuildFromAuthoritative(RebuildInput{PRObserved: true, PullRequests: test.prs})
			if got.PullRequest == nil || got.PullRequest.Number != test.want {
				t.Fatalf("winner = %+v, want #%d", got.PullRequest, test.want)
			}
			if test.url != "" && got.PullRequest.URL != test.url {
				t.Fatalf("winner URL = %q, want %q", got.PullRequest.URL, test.url)
			}
		})
	}
}

func TestMultiPRProjectionUsesStoredDraftAndAuthoritativeReviewDecision(t *testing.T) {
	draft, active, reviewShortfall := true, false, false
	conflict := true
	got := BuildFromAuthoritative(RebuildInput{
		PRObserved: true,
		PullRequests: []PullRequestInput{
			{
				Key: "draft", State: prStateOpen, Number: 20,
				IsDraft: &draft, ChecksState: prStateFailure,
				HasMergeConflicts: &conflict, MergeableState: "clean",
			},
			{
				Key: "active", State: prStateOpen, Number: 10,
				IsDraft: &active, ChecksState: prStateSuccess,
				ReviewState: prStateApproved, MergeableState: "clean",
				ReviewCount: 0, RequiredReviews: 2,
				RequiredReviewsUnmet: &reviewShortfall,
			},
		},
	})
	if got.PullRequest == nil || got.PullRequest.Number != 10 || got.PullRequest.AggregateState != prStateReady {
		t.Fatalf("summary = %+v, want the explicitly active #10 ready despite a truncated count and draft conflict", got.PullRequest)
	}
	if got.PullRequest.HasMergeConflicts || !got.PullRequest.HasAnyMergeConflicts {
		t.Fatalf("winner and sibling conflict flags = %v/%v, want false/true", got.PullRequest.HasMergeConflicts, got.PullRequest.HasAnyMergeConflicts)
	}
}

func TestSinglePRAggregateKeepsLegacyRequiredReviewBehavior(t *testing.T) {
	got := BuildFromAuthoritative(RebuildInput{
		PRObserved: true,
		PullRequests: []PullRequestInput{{
			Key: "single", State: prStateOpen, Number: 42,
			ChecksState: prStateSuccess, ReviewState: prStateApproved,
			MergeableState: "clean", ReviewCount: 1, RequiredReviews: 2,
		}},
	})
	if got.PullRequest == nil || got.PullRequest.AggregateState != prStateReady {
		t.Fatalf("single-PR aggregate = %+v, want legacy ready state", got.PullRequest)
	}
	got = BuildFromAuthoritative(RebuildInput{
		PRObserved: true,
		PullRequests: []PullRequestInput{{
			Key: "single-blocked", State: prStateOpen, Number: 43,
			ChecksState: prStateSuccess, MergeableState: prStateBlocked,
			ReviewCount: 0, RequiredReviews: 1,
		}},
	})
	if got.PullRequest == nil || got.PullRequest.AggregateState != prStateBlocked {
		t.Fatalf("single-PR aggregate with an approval shortfall = %+v, want legacy blocked state", got.PullRequest)
	}
}
