package github

import (
	"context"
	"testing"
	"time"
)

func unassociatedReviewCommentRun(id int64, created time.Time, conclusion string) WorkflowRun {
	return WorkflowRun{
		ID: id, RunAttempt: 1, WorkflowID: 77, Name: "Claude Code",
		Event: workflowEventPullRequestReviewComment, Status: workflowStatusCompleted,
		Conclusion: conclusion, HeadSHA: "head-a", HeadBranch: "feature/approval",
		HeadRepoOwner: "acme", HeadRepoName: "widget",
		CreatedAt: created, UpdatedAt: created,
	}
}

func forkApprovalRun(id int64, created time.Time) WorkflowRun {
	return WorkflowRun{
		ID: id, RunAttempt: 1, WorkflowID: 88, Name: "Approval gate",
		Event: workflowEventPullRequest, Status: workflowStatusCompleted,
		Conclusion: workflowConclusionActionRequired, HeadSHA: "head-a", HeadBranch: "feature/approval",
		HeadRepoOwner: "contributor", HeadRepoName: "widget-fork",
		CreatedAt: created, UpdatedAt: created,
		PullRequests: []WorkflowRunPullRequest{{
			Number: 42, HeadSHA: "head-a", HeadBranch: "feature/approval",
			HeadRepoOwner: "contributor", HeadRepoName: "widget-fork",
		}},
	}
}

func openAttentionTestPR() *PR {
	return &PR{
		Number: 42, State: "open", HeadSHA: "head-a", HeadBranch: "feature/approval",
		RepoOwner: "acme", RepoName: "widget",
		HeadRepoOwner: "contributor", HeadRepoName: "widget-fork",
	}
}

func classifyAttentionForTest(t *testing.T, pr *PR, runs []WorkflowRun) *WorkflowAttention {
	t.Helper()
	return classifyWorkflowAttentionWithJobs(
		context.Background(), "acme", "widget", pr, runs,
		func(context.Context, int64, int) ([]WorkflowJob, error) { return nil, nil },
	)
}

func TestWorkflowAttention_UnassociatedReviewCommentIsGenericAttention(t *testing.T) {
	base := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name       string
		runs       func() []WorkflowRun
		want       WorkflowAttentionState
		wantRuns   int
		wantReason string
	}{
		{
			name: "base repository source is ambiguous",
			runs: func() []WorkflowRun {
				return []WorkflowRun{unassociatedReviewCommentRun(1, base, workflowConclusionActionRequired)}
			},
			want:       WorkflowAttentionActionRequired,
			wantRuns:   1,
			wantReason: workflowAttentionActionRequiredReason,
		},
		{
			name: "head repository source is ambiguous",
			runs: func() []WorkflowRun {
				run := unassociatedReviewCommentRun(2, base, workflowConclusionActionRequired)
				run.HeadRepoOwner, run.HeadRepoName = "contributor", "widget-fork"
				return []WorkflowRun{run}
			},
			want:       WorkflowAttentionActionRequired,
			wantRuns:   1,
			wantReason: workflowAttentionActionRequiredReason,
		},
		{
			name: "unrelated source is ignored",
			runs: func() []WorkflowRun {
				run := unassociatedReviewCommentRun(3, base, workflowConclusionActionRequired)
				run.HeadRepoOwner, run.HeadRepoName = "elsewhere", "project"
				return []WorkflowRun{run}
			},
			want: WorkflowAttentionNone,
		},
		{
			name: "branch mismatch is ignored",
			runs: func() []WorkflowRun {
				run := unassociatedReviewCommentRun(4, base, workflowConclusionActionRequired)
				run.HeadBranch = "feature/other"
				return []WorkflowRun{run}
			},
			want: WorkflowAttentionNone,
		},
		{
			name: "newer execution supersedes the candidate",
			runs: func() []WorkflowRun {
				return []WorkflowRun{
					unassociatedReviewCommentRun(5, base, workflowConclusionActionRequired),
					unassociatedReviewCommentRun(6, base.Add(time.Hour), "success"),
				}
			},
			want: WorkflowAttentionNone,
		},
		{
			name: "newer run associated with another PR cannot supersede",
			runs: func() []WorkflowRun {
				other := unassociatedReviewCommentRun(7, base.Add(time.Hour), "success")
				other.PullRequests = []WorkflowRunPullRequest{{
					Number: 99, HeadSHA: "head-a", HeadBranch: "feature/approval",
					HeadRepoOwner: "contributor", HeadRepoName: "widget-fork",
				}}
				return []WorkflowRun{
					unassociatedReviewCommentRun(5, base, workflowConclusionActionRequired),
					other,
				}
			},
			want:       WorkflowAttentionActionRequired,
			wantRuns:   1,
			wantReason: workflowAttentionActionRequiredReason,
		},
		{
			name: "mixed matched approval and ambiguous run keep both",
			runs: func() []WorkflowRun {
				return []WorkflowRun{
					forkApprovalRun(8, base),
					unassociatedReviewCommentRun(9, base, workflowConclusionActionRequired),
				}
			},
			want:     WorkflowAttentionActionRequired,
			wantRuns: 2,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			attention := classifyAttentionForTest(t, openAttentionTestPR(), test.runs())
			if attention.State != test.want {
				t.Fatalf("attention state = %q, want %q (runs=%#v)", attention.State, test.want, attention.Runs)
			}
			if len(attention.Runs) != test.wantRuns {
				t.Fatalf("attention runs = %d, want %d: %#v", len(attention.Runs), test.wantRuns, attention.Runs)
			}
			if test.wantReason != "" && attention.Runs[0].Reason != test.wantReason {
				t.Fatalf("run reason = %q, want %q", attention.Runs[0].Reason, test.wantReason)
			}
		})
	}
}

func TestWorkflowAttention_AssociatedReviewCommentIsApprovalHold(t *testing.T) {
	run := unassociatedReviewCommentRun(7, time.Now().UTC(), workflowConclusionActionRequired)
	run.HeadRepoOwner, run.HeadRepoName = "contributor", "widget-fork"
	run.PullRequests = []WorkflowRunPullRequest{{
		Number: 42, HeadSHA: "head-a", HeadBranch: "feature/approval",
		HeadRepoOwner: "contributor", HeadRepoName: "widget-fork",
	}}
	attention := classifyAttentionForTest(t, openAttentionTestPR(), []WorkflowRun{run})
	if attention.State != WorkflowAttentionApprovalRequired || len(attention.Runs) != 1 ||
		attention.Runs[0].Reason != workflowAttentionApprovalRequiredReason {
		t.Fatalf("attention = %#v, want a jobless review-event approval hold", attention)
	}
}

func TestResolveTaskPRWorkflowAttentionKeepsAmbiguousAndClearsOtherRun(t *testing.T) {
	previous := &TaskPR{
		HeadSHA: "head-a",
		WorkflowAttention: &WorkflowAttention{
			State: WorkflowAttentionApprovalRequired, HeadSHA: "head-a",
			Runs: []WorkflowAttentionRun{
				{RunID: 8, RunAttempt: 1, WorkflowID: 88, Name: "Approval gate", Reason: workflowAttentionApprovalRequiredReason},
				{RunID: 9, RunAttempt: 1, WorkflowID: 77, Name: "Claude Code", Reason: workflowAttentionApprovalRequiredReason},
			},
		},
	}
	approval := forkApprovalRun(8, time.Now().UTC())
	approval.Conclusion = "success"
	ambiguous := unassociatedReviewCommentRun(9, time.Now().UTC(), workflowConclusionActionRequired)
	incoming := classifyAttentionForTest(t, openAttentionTestPR(), []WorkflowRun{approval, ambiguous})
	resolved := resolveTaskPRWorkflowAttention(previous, &PRStatus{
		WorkflowAttention:          incoming,
		WorkflowAttentionPopulated: true,
	}, "head-a")
	if resolved == nil || resolved.State != WorkflowAttentionApprovalRequired {
		t.Fatalf("resolved attention = %#v, want preserved ambiguous approval", resolved)
	}
	if len(resolved.Runs) != 1 || resolved.Runs[0].RunID != 9 {
		t.Fatalf("resolved runs = %#v, want only the preserved ambiguous run", resolved.Runs)
	}
}

func TestTaskPRWorkflowAttentionAcrossRefresh(t *testing.T) {
	svc, store, _ := setupSyncTest(t)
	ctx := context.Background()
	base := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	taskPR := &TaskPR{
		TaskID: "task-workflow-refresh", Owner: "acme", Repo: "widget", PRNumber: 71,
		PRURL: "https://example.test/71", PRTitle: "workflow", State: "open",
		HeadSHA: "head-a", CreatedAt: base,
	}
	if err := store.CreateTaskPR(ctx, taskPR); err != nil {
		t.Fatalf("seed TaskPR: %v", err)
	}
	approval := &WorkflowAttention{
		State: WorkflowAttentionApprovalRequired, HeadSHA: "head-a", ObservedAt: base,
		Runs: []WorkflowAttentionRun{{
			RunID: 1, RunAttempt: 1, WorkflowID: 77, Name: "Claude Code",
			URL: "https://example.test/run/1", Reason: workflowAttentionApprovalRequiredReason,
		}},
	}
	syncAttention := func(head string, attention *WorkflowAttention) *TaskPR {
		t.Helper()
		status := &PRStatus{
			ObservedAt:                 base,
			PR:                         &PR{Number: 71, State: "open", HeadSHA: head, RepoOwner: "acme", RepoName: "widget"},
			WorkflowAttention:          attention,
			WorkflowAttentionPopulated: true,
		}
		if err := svc.SyncTaskPR(ctx, taskPR.TaskID, status); err != nil {
			t.Fatalf("SyncTaskPR: %v", err)
		}
		return mustGetTaskPR(t, store, ctx, taskPR.ID)
	}
	ambiguousFor := func(pr *PR, head string) *WorkflowAttention {
		run := unassociatedReviewCommentRun(1, time.Now().UTC(), workflowConclusionActionRequired)
		run.HeadSHA = head
		return classifyAttentionForTest(t, pr, []WorkflowRun{run})
	}

	verified := syncAttention("head-a", approval)
	if verified.WorkflowAttention == nil || verified.WorkflowAttention.State != WorkflowAttentionApprovalRequired {
		t.Fatalf("verified attention = %#v, want approval", verified.WorkflowAttention)
	}

	// The REST feedback path cannot associate the review-comment run. The
	// ambiguous run keeps the previously verified approval reason for the same
	// run while remaining visible as workflow attention.
	ambiguous := syncAttention("head-a", ambiguousFor(openAttentionTestPR(), "head-a"))
	if ambiguous.WorkflowAttention == nil ||
		ambiguous.WorkflowAttention.State != WorkflowAttentionApprovalRequired {
		t.Fatalf("ambiguous refresh attention = %#v, want preserved approval", ambiguous.WorkflowAttention)
	}
	if len(ambiguous.WorkflowAttention.Runs) != 1 || ambiguous.WorkflowAttention.Runs[0].RunID != 1 {
		t.Fatalf("ambiguous refresh runs = %#v, want preserved run", ambiguous.WorkflowAttention.Runs)
	}

	// A complete batched observation clears the reason.
	cleared := syncAttention("head-a", workflowAttentionNone("head-a"))
	if cleared.WorkflowAttention == nil || cleared.WorkflowAttention.State != WorkflowAttentionNone ||
		cleared.WorkflowAttention.Stale {
		t.Fatalf("cleared attention = %#v, want fresh none", cleared.WorkflowAttention)
	}

	// A new head immediately drops the old reason.
	syncAttention("head-a", approval)
	changedPR := openAttentionTestPR()
	changedPR.HeadSHA = "head-b"
	changed := syncAttention("head-b", ambiguousFor(changedPR, "head-b"))
	if changed.WorkflowAttention == nil || changed.WorkflowAttention.State != WorkflowAttentionActionRequired ||
		changed.WorkflowAttention.HeadSHA != "head-b" {
		t.Fatalf("head-change attention = %#v, want generic attention on head-b", changed.WorkflowAttention)
	}
}

func TestTaskPRWorkflowAttentionAmbiguousWithoutPriorEvidence(t *testing.T) {
	svc, store, _ := setupSyncTest(t)
	ctx := context.Background()
	taskPR := &TaskPR{
		TaskID: "task-workflow-fresh", Owner: "acme", Repo: "widget", PRNumber: 72,
		PRURL: "https://example.test/72", PRTitle: "fresh", State: "open",
		HeadSHA: "head-a", CreatedAt: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC),
	}
	if err := store.CreateTaskPR(ctx, taskPR); err != nil {
		t.Fatalf("seed TaskPR: %v", err)
	}
	attention := classifyAttentionForTest(t, openAttentionTestPR(), []WorkflowRun{
		unassociatedReviewCommentRun(3, time.Now().UTC(), workflowConclusionActionRequired),
	})
	status := &PRStatus{
		PR:                         &PR{Number: 72, State: "open", HeadSHA: "head-a", RepoOwner: "acme", RepoName: "widget"},
		WorkflowAttention:          attention,
		WorkflowAttentionPopulated: true,
	}
	if err := svc.SyncTaskPR(ctx, taskPR.TaskID, status); err != nil {
		t.Fatalf("SyncTaskPR: %v", err)
	}
	got := mustGetTaskPR(t, store, ctx, taskPR.ID)
	if got.WorkflowAttention == nil || got.WorkflowAttention.State != WorkflowAttentionActionRequired ||
		len(got.WorkflowAttention.Runs) != 1 {
		t.Fatalf("fresh ambiguous attention = %#v, want generic attention", got.WorkflowAttention)
	}
}

func TestTaskPRWorkflowAttentionMixedFeedbackPersists(t *testing.T) {
	_, svc, _, store := setupPollerTest(t)
	ctx := context.Background()
	const taskID = "task-workflow-feedback"
	seedTask(t, store, taskID, false)
	base := time.Now().UTC()
	if err := store.CreateTaskPR(ctx, &TaskPR{
		TaskID: taskID, WorkspaceID: testWorkspaceID, RepositoryID: "repo-1",
		GitHubHost: defaultGitHubHost, Owner: "acme", Repo: "widget", PRNumber: 73,
		PRURL: "https://github.com/acme/widget/pull/73", PRTitle: "feedback",
		HeadBranch: "feature/approval", BaseBranch: "main", State: "open", HeadSHA: "head-a",
		CreatedAt: base,
		WorkflowAttention: &WorkflowAttention{
			State: WorkflowAttentionApprovalRequired, HeadSHA: "head-a", ObservedAt: base,
			Runs: []WorkflowAttentionRun{
				{RunID: 8, RunAttempt: 1, WorkflowID: 88, Name: "Approval gate", Reason: workflowAttentionApprovalRequiredReason},
				{RunID: 9, RunAttempt: 1, WorkflowID: 77, Name: "Claude Code", Reason: workflowAttentionApprovalRequiredReason},
			},
		},
	}); err != nil {
		t.Fatalf("seed TaskPR: %v", err)
	}
	approval := forkApprovalRun(8, base)
	approval.Conclusion = "success"
	ambiguous := unassociatedReviewCommentRun(9, base, workflowConclusionActionRequired)
	incoming := classifyAttentionForTest(t, openAttentionTestPR(), []WorkflowRun{approval, ambiguous})
	pending := checkStatusPending
	feedback := &PRFeedback{
		PR: &PR{
			Number: 73, State: "open", HeadSHA: "head-a", HeadBranch: "feature/approval",
			RepoOwner: "acme", RepoName: "widget", HTMLURL: "https://github.com/acme/widget/pull/73",
			ObservedAt: base.Add(time.Second),
		},
		Reviews:           []PRReview{},
		Comments:          []PRComment{},
		Checks:            []CheckRun{},
		ChecksState:       &pending,
		WorkflowAttention: incoming,
	}
	svc.persistPRFeedbackState(ctx, testWorkspaceID, feedback)

	got, err := store.GetTaskPR(ctx, taskID)
	if err != nil || got == nil {
		t.Fatalf("get task PR: err=%v pr=%v", err, got)
	}
	if got.WorkflowAttention == nil || got.WorkflowAttention.State != WorkflowAttentionApprovalRequired {
		t.Fatalf("persisted attention = %#v, want preserved approval", got.WorkflowAttention)
	}
	if len(got.WorkflowAttention.Runs) != 1 || got.WorkflowAttention.Runs[0].RunID != 9 {
		t.Fatalf("persisted runs = %#v, want the ambiguous run only", got.WorkflowAttention.Runs)
	}
}

func TestResolveTaskPRWorkflowAttentionPreservesUnknownGraphQLAttempt(t *testing.T) {
	base := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	previous := &TaskPR{
		HeadSHA: "head-a",
		WorkflowAttention: &WorkflowAttention{
			State: WorkflowAttentionApprovalRequired, HeadSHA: "head-a", ObservedAt: base,
			Runs: []WorkflowAttentionRun{{
				RunID: 9, RunAttempt: 0, WorkflowID: 77, Name: "Claude Code",
				URL:    "https://example.test/run/9",
				Reason: workflowAttentionApprovalRequiredReason,
			}},
		},
	}
	run := unassociatedReviewCommentRun(9, base, workflowConclusionActionRequired)
	run.HTMLURL = "https://example.test/run/9-attempt1"
	incoming := classifyAttentionForTest(t, openAttentionTestPR(), []WorkflowRun{run})
	resolved := resolveTaskPRWorkflowAttention(previous, &PRStatus{
		WorkflowAttention:          incoming,
		WorkflowAttentionPopulated: true,
	}, "head-a")
	if resolved == nil || resolved.State != WorkflowAttentionApprovalRequired {
		t.Fatalf("resolved attention = %#v, want preserved approval", resolved)
	}
	if resolved.ObservedAt != incoming.ObservedAt {
		t.Fatalf("observed_at = %v, want incoming %v", resolved.ObservedAt, incoming.ObservedAt)
	}
	if len(resolved.Runs) != 1 {
		t.Fatalf("resolved runs = %#v, want one run", resolved.Runs)
	}
	got := resolved.Runs[0]
	if got.RunAttempt != 1 || got.Reason != workflowAttentionApprovalRequiredReason ||
		got.URL != "https://example.test/run/9-attempt1" {
		t.Fatalf("resolved run = %#v, want attempt-1 approval metadata", got)
	}
}

func TestResolveTaskPRWorkflowAttentionDoesNotPreserveUnknownAttemptForRerun(t *testing.T) {
	base := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	previous := &TaskPR{
		HeadSHA: "head-a",
		WorkflowAttention: &WorkflowAttention{
			State: WorkflowAttentionApprovalRequired, HeadSHA: "head-a", ObservedAt: base,
			Runs: []WorkflowAttentionRun{{
				RunID: 9, RunAttempt: 0, WorkflowID: 77, Name: "Claude Code",
				Reason: workflowAttentionApprovalRequiredReason,
			}},
		},
	}
	run := unassociatedReviewCommentRun(9, base, workflowConclusionActionRequired)
	run.RunAttempt = 2
	incoming := classifyAttentionForTest(t, openAttentionTestPR(), []WorkflowRun{run})
	resolved := resolveTaskPRWorkflowAttention(previous, &PRStatus{
		WorkflowAttention:          incoming,
		WorkflowAttentionPopulated: true,
	}, "head-a")
	if resolved == nil || resolved.State != WorkflowAttentionActionRequired {
		t.Fatalf("resolved attention = %#v, want current action_required", resolved)
	}
	if len(resolved.Runs) != 1 || resolved.Runs[0].RunAttempt != 2 ||
		resolved.Runs[0].Reason != workflowAttentionActionRequiredReason {
		t.Fatalf("resolved runs = %#v, want attempt-2 generic attention", resolved.Runs)
	}
}

func TestResolveTaskPRWorkflowAttentionUnknownAttemptRequiresSameHead(t *testing.T) {
	base := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	previous := &TaskPR{
		HeadSHA: "head-a",
		WorkflowAttention: &WorkflowAttention{
			State: WorkflowAttentionApprovalRequired, HeadSHA: "head-a", ObservedAt: base,
			Runs: []WorkflowAttentionRun{{
				RunID: 9, RunAttempt: 0, WorkflowID: 77, Name: "Claude Code",
				Reason: workflowAttentionApprovalRequiredReason,
			}},
		},
	}
	pr := openAttentionTestPR()
	pr.HeadSHA = "head-b"
	run := unassociatedReviewCommentRun(9, base, workflowConclusionActionRequired)
	run.HeadSHA = "head-b"
	incoming := classifyAttentionForTest(t, pr, []WorkflowRun{run})
	resolved := resolveTaskPRWorkflowAttention(previous, &PRStatus{
		WorkflowAttention:          incoming,
		WorkflowAttentionPopulated: true,
	}, "head-b")
	if resolved == nil || resolved.State != WorkflowAttentionActionRequired || resolved.HeadSHA != "head-b" {
		t.Fatalf("resolved attention = %#v, want generic attention on head-b", resolved)
	}
	if len(resolved.Runs) != 1 || resolved.Runs[0].RunAttempt != 1 ||
		resolved.Runs[0].Reason != workflowAttentionActionRequiredReason {
		t.Fatalf("resolved runs = %#v, want incoming attempt-1 metadata", resolved.Runs)
	}
}

func TestResolveTaskPRWorkflowAttentionSupersededAttemptKeepsIncoming(t *testing.T) {
	base := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	previous := &TaskPR{
		HeadSHA: "head-a",
		WorkflowAttention: &WorkflowAttention{
			State: WorkflowAttentionApprovalRequired, HeadSHA: "head-a",
			Runs: []WorkflowAttentionRun{{
				RunID: 9, RunAttempt: 1, WorkflowID: 77, Name: "Claude Code",
				URL: "https://example.test/run/9-attempt1", Reason: workflowAttentionApprovalRequiredReason,
			}},
		},
	}
	run := unassociatedReviewCommentRun(9, base, workflowConclusionActionRequired)
	run.RunAttempt = 2
	run.HTMLURL = "https://example.test/run/9-attempt2"
	incoming := classifyAttentionForTest(t, openAttentionTestPR(), []WorkflowRun{run})
	resolved := resolveTaskPRWorkflowAttention(previous, &PRStatus{
		WorkflowAttention:          incoming,
		WorkflowAttentionPopulated: true,
	}, "head-a")
	if resolved == nil || resolved.State != WorkflowAttentionActionRequired {
		t.Fatalf("resolved attention = %#v, want current action_required", resolved)
	}
	if len(resolved.Runs) != 1 {
		t.Fatalf("resolved runs = %#v, want one current run", resolved.Runs)
	}
	got := resolved.Runs[0]
	if got.RunAttempt != 2 || got.Reason != workflowAttentionActionRequiredReason ||
		got.URL != "https://example.test/run/9-attempt2" {
		t.Fatalf("resolved run = %#v, want incoming attempt-2 metadata", got)
	}
}
