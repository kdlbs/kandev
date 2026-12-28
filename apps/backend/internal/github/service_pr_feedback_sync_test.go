package github

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	feedbackSyncOwner = "owner"
	feedbackSyncRepo  = "repo"
	feedbackSyncHead  = "sha-feedback"
)

// seedFeedbackTaskPR inserts a linked TaskPR row for the feedback-sync tests,
// applying `mutate` so each test can dirty the fields it cares about.
func seedFeedbackTaskPR(t *testing.T, store *Store, taskID string, number int, mutate func(*TaskPR)) {
	t.Helper()
	now := time.Now().UTC()
	staleSync := now.Add(-1 * time.Hour)
	tp := &TaskPR{
		TaskID:       taskID,
		WorkspaceID:  testWorkspaceID,
		RepositoryID: "repo-1",
		Owner:        feedbackSyncOwner,
		Repo:         feedbackSyncRepo,
		PRNumber:     number,
		PRURL:        "https://github.com/owner/repo/pull/2408",
		PRTitle:      "Collapse the dual writers",
		HeadBranch:   "feature/collapse",
		BaseBranch:   "main",
		State:        prStateOpen,
		CreatedAt:    now.Add(-3 * time.Hour),
		LastSyncedAt: &staleSync,
	}
	if mutate != nil {
		mutate(tp)
	}
	if err := store.CreateTaskPR(context.Background(), tp); err != nil {
		t.Fatalf("seed feedback task PR: %v", err)
	}
}

// addMergedFeedbackPR registers a merged PR the workspace's credentials can
// reach, so GetPRFeedbackForWorkspace resolves a client and returns live data.
func addMergedFeedbackPR(mockClient *MockClient, number int, mergedAt time.Time) {
	mockClient.AddRepos("test-user", []GitHubRepo{{
		Owner: feedbackSyncOwner, Name: feedbackSyncRepo,
		FullName: feedbackSyncOwner + "/" + feedbackSyncRepo,
	}})
	mockClient.AddPR(&PR{
		Number: number, Title: "Collapse the dual writers", State: prStateMerged,
		HTMLURL:    "https://github.com/owner/repo/pull/2408",
		HeadBranch: "feature/collapse", BaseBranch: "main", HeadSHA: feedbackSyncHead,
		RepoOwner: feedbackSyncOwner, RepoName: feedbackSyncRepo,
		CreatedAt: mergedAt.Add(-3 * time.Hour), UpdatedAt: mergedAt,
		MergedAt: &mergedAt, ClosedAt: &mergedAt,
	})
}

// addOpenFeedbackPR registers an open PR the workspace's credentials can
// reach so the feedback path can collect workflow evidence for it.
func addOpenFeedbackPR(mockClient *MockClient, number int) {
	mockClient.AddRepos("test-user", []GitHubRepo{{
		Owner: feedbackSyncOwner, Name: feedbackSyncRepo,
		FullName: feedbackSyncOwner + "/" + feedbackSyncRepo,
	}})
	mockClient.AddPR(&PR{
		Number: number, Title: "Collapse the dual writers", State: prStateOpen,
		HTMLURL:    "https://github.com/owner/repo/pull/2408",
		HeadBranch: "feature/collapse", BaseBranch: "main", HeadSHA: feedbackSyncHead,
		RepoOwner: feedbackSyncOwner, RepoName: feedbackSyncRepo,
		CreatedAt: time.Now().UTC().Add(-3 * time.Hour), UpdatedAt: time.Now().UTC(),
	})
}

func feedbackAmbiguousWorkflowRun(attempt int) WorkflowRun {
	created := time.Now().UTC()
	return WorkflowRun{
		ID: 501, RunAttempt: attempt, WorkflowID: 77, Name: "Claude Code",
		Event: workflowEventPullRequestReviewComment, Status: workflowStatusCompleted,
		Conclusion: workflowConclusionActionRequired,
		HeadSHA:    feedbackSyncHead, HeadBranch: "feature/collapse",
		HeadRepoOwner: feedbackSyncOwner, HeadRepoName: feedbackSyncRepo,
		HTMLURL:   "https://github.com/owner/repo/actions/runs/501",
		CreatedAt: created, UpdatedAt: created,
	}
}

func seedFeedbackWorkflowAttention(t *testing.T, tp *TaskPR, attempt int, reason string) {
	t.Helper()
	tp.HeadSHA = feedbackSyncHead
	tp.WorkflowAttention = &WorkflowAttention{
		State: WorkflowAttentionState(reason), HeadSHA: feedbackSyncHead,
		ObservedAt: time.Now().UTC().Add(-time.Minute),
		Runs: []WorkflowAttentionRun{{
			RunID: 501, RunAttempt: attempt, WorkflowID: 77, Name: "Claude Code",
			URL: "https://github.com/owner/repo/actions/runs/501", Reason: reason,
		}},
	}
}

// The bug this collapses: GetPRFeedbackForWorkspace already holds an
// authoritative live *PR server-side, but used to return it without persisting.
// The browser then patched only its in-memory Zustand copy, so opening a PR's
// detail panel turned that tab purple while github_task_prs still said
// state=open — every other surface disagreed, and a reload snapped it back.
// Confirmed on a live instance for kdlbs/kandev#2408.
//
// This covers the stale-row direction (stored open, live merged). The inverse
// — stored merged, live read stale at open — is covered one layer down by
// TestSyncTaskPR_DoesNotRegressAMergedRow, deliberately: persistPRFeedbackState
// has no state logic of its own, it hands every row to the real SyncTaskPR, so
// asserting the guard at its own seam is where a break would actually surface.
func TestGetPRFeedbackForWorkspace_PersistsMergedStateOverStaleRow(t *testing.T) {
	_, svc, mockClient, store := setupPollerTest(t)
	ctx := context.Background()
	seedTask(t, store, "task-1", false)
	seedFeedbackTaskPR(t, store, "task-1", 2408, nil)

	mergedAt := time.Now().UTC().Add(-10 * time.Minute)
	addMergedFeedbackPR(mockClient, 2408, mergedAt)

	// The published event is what converges every other surface, so subscribe
	// before the fetch and use it as the join.
	updated := subscribeTaskPRUpdated(t, svc)

	if _, err := svc.GetPRFeedbackForWorkspace(
		ctx, testWorkspaceID, "", feedbackSyncOwner, feedbackSyncRepo, 2408,
	); err != nil {
		t.Fatalf("GetPRFeedbackForWorkspace: %v", err)
	}

	event := awaitTaskPRUpdated(t, updated)
	if event == nil || event.State != prStateMerged {
		t.Fatalf("published event state = %+v, want %q", event, prStateMerged)
	}

	got, err := store.GetTaskPRByRepoAndNumber(ctx, "task-1", "repo-1", 2408)
	if err != nil {
		t.Fatalf("GetTaskPRByRepoAndNumber: %v", err)
	}
	if got == nil {
		t.Fatal("expected the task PR row to still exist")
	}
	if got.State != prStateMerged {
		t.Errorf("persisted state = %q, want %q", got.State, prStateMerged)
	}
	if got.MergedAt == nil {
		t.Error("persisted merged_at must be set once the feedback fetch observes the merge")
	}
}

// A feedback fetch computes checks and review counts (it makes the same
// GetPR + ListPRReviews + ListCheckRuns calls the REST status sync does) but
// never fetches review threads. SyncTaskPR's Populated flags must therefore
// carry unresolved_review_threads through untouched, while the two counts it
// did compute come from the real lists rather than being reset to zero.
func TestGetPRFeedbackForWorkspace_PartialSyncKeepsUncomputedAggregates(t *testing.T) {
	_, svc, mockClient, store := setupPollerTest(t)
	ctx := context.Background()
	seedTask(t, store, "task-1", false)
	seedFeedbackTaskPR(t, store, "task-1", 2408, func(tp *TaskPR) {
		tp.ReviewCount = 3
		tp.ChecksTotal = 27
		tp.ChecksPassing = 22
		// Only the GraphQL path can compute this one.
		tp.UnresolvedReviewThreads = 4
	})

	mergedAt := time.Now().UTC().Add(-10 * time.Minute)
	addMergedFeedbackPR(mockClient, 2408, mergedAt)
	mockClient.AddReviews(feedbackSyncOwner, feedbackSyncRepo, 2408, []PRReview{
		{ID: 1, Author: "octocat", State: reviewStateApproved, CreatedAt: mergedAt},
	})
	mockClient.AddCheckRuns(feedbackSyncOwner, feedbackSyncRepo, feedbackSyncHead, []CheckRun{
		{Name: "build", Status: checkStatusCompleted, Conclusion: checkConclusionSuccess},
		{Name: "lint", Status: checkStatusCompleted, Conclusion: checkConclusionSuccess},
	})

	updated := subscribeTaskPRUpdated(t, svc)
	if _, err := svc.GetPRFeedbackForWorkspace(
		ctx, testWorkspaceID, "", feedbackSyncOwner, feedbackSyncRepo, 2408,
	); err != nil {
		t.Fatalf("GetPRFeedbackForWorkspace: %v", err)
	}
	awaitTaskPRUpdated(t, updated)

	got, err := store.GetTaskPRByRepoAndNumber(ctx, "task-1", "repo-1", 2408)
	if err != nil || got == nil {
		t.Fatalf("GetTaskPRByRepoAndNumber: %v (row %+v)", err, got)
	}
	if got.UnresolvedReviewThreads != 4 {
		t.Errorf("unresolved_review_threads = %d, want the stored 4 preserved — "+
			"the feedback path never fetches review threads", got.UnresolvedReviewThreads)
	}
	// Counted from the real lists, so neither is allowed to land on zero.
	if got.ReviewCount != 1 {
		t.Errorf("review_count = %d, want 1 approving reviewer", got.ReviewCount)
	}
	if got.ChecksTotal != 2 || got.ChecksPassing != 2 {
		t.Errorf("checks = %d/%d, want 2/2", got.ChecksPassing, got.ChecksTotal)
	}
}

// The feedback path is TTL-cached and singleflight-coalesced; the persist must
// ride the upstream fetch, not the read. Otherwise every render of an open
// detail panel writes the row and republishes an event, and the WS handler
// applying that event re-renders the panel — a write amplifier on a read path.
func TestGetPRFeedbackForWorkspace_CachedResponseDoesNotRewriteRow(t *testing.T) {
	_, svc, mockClient, store := setupPollerTest(t)
	ctx := context.Background()
	seedTask(t, store, "task-1", false)
	seedFeedbackTaskPR(t, store, "task-1", 2408, func(pr *TaskPR) {
		pr.HeadSHA = feedbackSyncHead
	})

	mergedAt := time.Now().UTC().Add(-10 * time.Minute)
	addMergedFeedbackPR(mockClient, 2408, mergedAt)

	updated := subscribeTaskPRUpdated(t, svc)
	for i := range 3 {
		if _, err := svc.GetPRFeedbackForWorkspace(
			ctx, testWorkspaceID, "", feedbackSyncOwner, feedbackSyncRepo, 2408,
		); err != nil {
			t.Fatalf("GetPRFeedbackForWorkspace call %d: %v", i, err)
		}
	}
	awaitTaskPRUpdated(t, updated)

	first, err := store.GetTaskPRByRepoAndNumber(ctx, "task-1", "repo-1", 2408)
	if err != nil || first == nil {
		t.Fatalf("GetTaskPRByRepoAndNumber: %v (row %+v)", err, first)
	}
	writtenAt := first.LastSyncedAt
	if writtenAt == nil {
		t.Fatal("expected the prior status-sync timestamp to remain available")
	}

	// A cached response must not overwrite newer stored metadata.
	first.PRTitle = "newer stored title"
	if err := store.UpdateTaskPR(ctx, first); err != nil {
		t.Fatalf("update stored title: %v", err)
	}
	// Cache hits must not touch the row at all.
	if _, err := svc.GetPRFeedbackForWorkspace(
		ctx, testWorkspaceID, "", feedbackSyncOwner, feedbackSyncRepo, 2408,
	); err != nil {
		t.Fatalf("GetPRFeedbackForWorkspace (cached): %v", err)
	}
	after, err := store.GetTaskPRByRepoAndNumber(ctx, "task-1", "repo-1", 2408)
	if err != nil || after == nil {
		t.Fatalf("GetTaskPRByRepoAndNumber: %v (row %+v)", err, after)
	}
	if after.PRTitle != "newer stored title" {
		t.Fatalf("cached feedback overwrote newer stored title: %q", after.PRTitle)
	}
	if !timeEqual(after.LastSyncedAt, writtenAt) {
		t.Errorf("cached feedback rewrote the row: last_synced_at %v -> %v", writtenAt, after.LastSyncedAt)
	}
	// ...and must not republish either, or the WS handler applying the event
	// re-renders the panel that triggered it. MemoryEventBus delivers to
	// subscribers synchronously (see MemoryEventBus.Publish), so any event the
	// call above caused is already in the channel — a non-blocking read is
	// exact here, with no sleep to go flaky under load.
	//
	// The stored title above is the assertion that actually catches a persist
	// moved outside the fetch closure; this one is defence in depth. A
	// redundant sync writes the row but re-derives identical field values, so
	// SyncTaskPR's `changed` guard already suppresses the event — this pins
	// that no-WS-traffic-on-a-cache-hit property against a future change that
	// relaxes that guard.
	select {
	case extra := <-updated:
		t.Errorf("cached feedback republished github.task_pr.updated: %+v", extra)
	default:
	}
}

// Rows belonging to another workspace must stay untouched: the feedback read
// was authorized against one workspace's credentials only, so the persist
// cannot reach past that boundary just because a PR number matches.
func TestGetPRFeedbackForWorkspace_DoesNotWriteOtherWorkspacesRows(t *testing.T) {
	_, svc, mockClient, store := setupPollerTest(t)
	ctx := context.Background()
	seedTask(t, store, "task-1", false)
	if _, err := store.db.Exec(
		`INSERT INTO tasks (id, workspace_id, archived_at) VALUES (?, ?, NULL)`,
		"task-other", "ws-other"); err != nil {
		t.Fatalf("seed foreign task: %v", err)
	}
	seedFeedbackTaskPR(t, store, "task-1", 2408, nil)
	seedFeedbackTaskPR(t, store, "task-other", 2408, func(tp *TaskPR) {
		tp.WorkspaceID = "ws-other"
		tp.RepositoryID = "repo-other"
	})

	mergedAt := time.Now().UTC().Add(-10 * time.Minute)
	addMergedFeedbackPR(mockClient, 2408, mergedAt)

	updated := subscribeTaskPRUpdated(t, svc)
	if _, err := svc.GetPRFeedbackForWorkspace(
		ctx, testWorkspaceID, "", feedbackSyncOwner, feedbackSyncRepo, 2408,
	); err != nil {
		t.Fatalf("GetPRFeedbackForWorkspace: %v", err)
	}
	awaitTaskPRUpdated(t, updated)

	foreign, err := store.GetTaskPRByRepoAndNumber(ctx, "task-other", "repo-other", 2408)
	if err != nil || foreign == nil {
		t.Fatalf("GetTaskPRByRepoAndNumber: %v (row %+v)", err, foreign)
	}
	if foreign.State != prStateOpen {
		t.Errorf("foreign-workspace row state = %q, want it left at %q", foreign.State, prStateOpen)
	}
}

// A failing store must not turn a working PR detail panel into an error: this
// is a read endpoint that gained a write, so the write is best-effort.
func TestGetPRFeedbackForWorkspace_PersistFailureDoesNotFailTheRead(t *testing.T) {
	_, svc, mockClient, store := setupPollerTest(t)
	ctx := context.Background()
	seedTask(t, store, "task-1", false)
	seedFeedbackTaskPR(t, store, "task-1", 2408, nil)
	addMergedFeedbackPR(mockClient, 2408, time.Now().UTC().Add(-10*time.Minute))

	// Drop the table the persist path reads to force a store error underneath it.
	if _, err := store.db.Exec(`DROP TABLE tasks`); err != nil {
		t.Fatalf("drop tasks table: %v", err)
	}

	feedback, err := svc.GetPRFeedbackForWorkspace(
		ctx, testWorkspaceID, "", feedbackSyncOwner, feedbackSyncRepo, 2408,
	)
	if err != nil {
		t.Fatalf("persist failure must not fail the feedback read: %v", err)
	}
	if feedback == nil || feedback.PR == nil || feedback.PR.State != prStateMerged {
		t.Fatalf("expected the live feedback to still be returned, got %+v", feedback)
	}
}

// SyncTaskPR is now the only writer, so the one invariant the deleted
// client-side hook was protecting has to live here: GitHub cannot un-merge a
// PR, so a stale live read reporting "open" for a merged row must not regress
// it. Only "merged" is terminal — see the reopen case below.
func TestSyncTaskPR_DoesNotRegressAMergedRow(t *testing.T) {
	_, svc, _, store := setupPollerTest(t)
	ctx := context.Background()
	seedTask(t, store, "task-1", false)
	mergedAt := time.Now().UTC().Add(-1 * time.Hour)
	seedFeedbackTaskPR(t, store, "task-1", 2408, func(tp *TaskPR) {
		tp.State = prStateMerged
		tp.MergedAt = &mergedAt
		tp.ClosedAt = &mergedAt
	})

	// A stale read — an eventually-consistent REST reply, or a fetch that
	// started before another writer observed the merge.
	stale := &PRStatus{PR: &PR{
		Number: 2408, State: prStateOpen, Title: "Collapse the dual writers",
		RepoOwner: feedbackSyncOwner, RepoName: feedbackSyncRepo, BaseBranch: "main",
	}}
	if err := svc.SyncTaskPR(ctx, "task-1", stale); err != nil {
		t.Fatalf("SyncTaskPR: %v", err)
	}

	got, err := store.GetTaskPRByRepoAndNumber(ctx, "task-1", "repo-1", 2408)
	if err != nil || got == nil {
		t.Fatalf("GetTaskPRByRepoAndNumber: %v (row %+v)", err, got)
	}
	if got.State != prStateMerged {
		t.Errorf("state = %q, want the terminal %q preserved", got.State, prStateMerged)
	}
	if got.MergedAt == nil {
		t.Error("merged_at must survive a stale non-merged read")
	}
}

// The counterpart: closed -> open is a real GitHub transition (a PR can be
// reopened), so the guard must be merged-only. A blanket merged > closed > open
// rank — what the frontend hook applied — would pin every reopened PR closed.
func TestSyncTaskPR_AllowsReopeningAClosedRow(t *testing.T) {
	_, svc, _, store := setupPollerTest(t)
	ctx := context.Background()
	seedTask(t, store, "task-1", false)
	closedAt := time.Now().UTC().Add(-1 * time.Hour)
	seedFeedbackTaskPR(t, store, "task-1", 2408, func(tp *TaskPR) {
		tp.State = prStateClosed
		tp.ClosedAt = &closedAt
	})

	reopened := &PRStatus{PR: &PR{
		Number: 2408, State: prStateOpen, Title: "Collapse the dual writers",
		RepoOwner: feedbackSyncOwner, RepoName: feedbackSyncRepo, BaseBranch: "main",
	}}
	if err := svc.SyncTaskPR(ctx, "task-1", reopened); err != nil {
		t.Fatalf("SyncTaskPR: %v", err)
	}

	got, err := store.GetTaskPRByRepoAndNumber(ctx, "task-1", "repo-1", 2408)
	if err != nil || got == nil {
		t.Fatalf("GetTaskPRByRepoAndNumber: %v (row %+v)", err, got)
	}
	if got.State != prStateOpen {
		t.Errorf("state = %q, want %q — reopening must not be treated as a regression", got.State, prStateOpen)
	}
	if got.ClosedAt != nil {
		t.Error("closed_at must clear when the PR reopens")
	}
}

func TestGetPRFeedbackForWorkspace_ResolvesUnknownAttemptAgainstStoredEvidence(t *testing.T) {
	_, svc, mockClient, store := setupPollerTest(t)
	ctx := context.Background()
	seedTask(t, store, "task-1", false)
	seedFeedbackTaskPR(t, store, "task-1", 2408, func(tp *TaskPR) {
		seedFeedbackWorkflowAttention(t, tp, 0, workflowAttentionApprovalRequiredReason)
	})
	addOpenFeedbackPR(mockClient, 2408)
	mockClient.ReplaceWorkflowRuns(feedbackSyncOwner, feedbackSyncRepo, feedbackSyncHead,
		[]WorkflowRun{feedbackAmbiguousWorkflowRun(1)})

	feedback, err := svc.GetPRFeedbackForWorkspace(
		ctx, testWorkspaceID, "", feedbackSyncOwner, feedbackSyncRepo, 2408,
	)
	if err != nil {
		t.Fatalf("GetPRFeedbackForWorkspace: %v", err)
	}
	attention := feedback.WorkflowAttention
	if attention == nil || attention.State != WorkflowAttentionApprovalRequired {
		t.Fatalf("feedback attention = %#v, want preserved approval", attention)
	}
	if len(attention.Runs) != 1 || attention.Runs[0].RunAttempt != 1 ||
		attention.Runs[0].Reason != workflowAttentionApprovalRequiredReason {
		t.Fatalf("feedback runs = %#v, want attempt-1 approval", attention.Runs)
	}

	got, err := store.GetTaskPRByRepoAndNumber(ctx, "task-1", "repo-1", 2408)
	if err != nil || got == nil {
		t.Fatalf("GetTaskPRByRepoAndNumber: %v (row %+v)", err, got)
	}
	if got.WorkflowAttention == nil || got.WorkflowAttention.State != WorkflowAttentionApprovalRequired {
		t.Fatalf("stored attention = %#v, want preserved approval", got.WorkflowAttention)
	}
	if len(got.WorkflowAttention.Runs) != 1 || got.WorkflowAttention.Runs[0].RunAttempt != 1 ||
		got.WorkflowAttention.Runs[0].Reason != workflowAttentionApprovalRequiredReason {
		t.Fatalf("stored runs = %#v, want attempt-1 approval", got.WorkflowAttention.Runs)
	}
}

func TestGetPRFeedbackForWorkspace_CachedFeedbackKeepsResolvedReason(t *testing.T) {
	_, svc, mockClient, store := setupPollerTest(t)
	ctx := context.Background()
	seedTask(t, store, "task-1", false)
	seedFeedbackTaskPR(t, store, "task-1", 2408, func(tp *TaskPR) {
		seedFeedbackWorkflowAttention(t, tp, 0, workflowAttentionApprovalRequiredReason)
	})
	addOpenFeedbackPR(mockClient, 2408)
	mockClient.ReplaceWorkflowRuns(feedbackSyncOwner, feedbackSyncRepo, feedbackSyncHead,
		[]WorkflowRun{feedbackAmbiguousWorkflowRun(1)})

	first, err := svc.GetPRFeedbackForWorkspace(
		ctx, testWorkspaceID, "", feedbackSyncOwner, feedbackSyncRepo, 2408,
	)
	if err != nil || first.WorkflowAttention == nil ||
		first.WorkflowAttention.State != WorkflowAttentionApprovalRequired {
		t.Fatalf("first feedback = %+v, err = %v; want resolved approval", first, err)
	}
	row, err := store.GetTaskPRByRepoAndNumber(ctx, "task-1", "repo-1", 2408)
	if err != nil || row == nil {
		t.Fatalf("GetTaskPRByRepoAndNumber: %v (row %+v)", err, row)
	}
	writtenAt := row.LastSyncedAt
	row.PRTitle = "newer stored title"
	if err := store.UpdateTaskPR(ctx, row); err != nil {
		t.Fatalf("update stored title: %v", err)
	}

	cached, err := svc.GetPRFeedbackForWorkspace(
		ctx, testWorkspaceID, "", feedbackSyncOwner, feedbackSyncRepo, 2408,
	)
	if err != nil || cached.WorkflowAttention == nil ||
		cached.WorkflowAttention.State != WorkflowAttentionApprovalRequired {
		t.Fatalf("cached feedback = %+v, err = %v; want resolved approval", cached, err)
	}
	after, err := store.GetTaskPRByRepoAndNumber(ctx, "task-1", "repo-1", 2408)
	if err != nil || after == nil {
		t.Fatalf("GetTaskPRByRepoAndNumber: %v (row %+v)", err, after)
	}
	if after.PRTitle != "newer stored title" {
		t.Fatalf("cached feedback rewrote the row title: %q", after.PRTitle)
	}
	if !timeEqual(after.LastSyncedAt, writtenAt) {
		t.Errorf("cached feedback rewrote the row: last_synced_at %v -> %v", writtenAt, after.LastSyncedAt)
	}
}

func TestGetPRFeedbackForWorkspace_DisagreeingStoredReasonsKeepGenericAttention(t *testing.T) {
	_, svc, mockClient, store := setupPollerTest(t)
	ctx := context.Background()
	seedTask(t, store, "task-1", false)
	seedTask(t, store, "task-2", false)
	seedFeedbackTaskPR(t, store, "task-1", 2408, func(tp *TaskPR) {
		seedFeedbackWorkflowAttention(t, tp, 0, workflowAttentionApprovalRequiredReason)
	})
	seedFeedbackTaskPR(t, store, "task-2", 2408, func(tp *TaskPR) {
		seedFeedbackWorkflowAttention(t, tp, 0, workflowAttentionActionRequiredReason)
	})
	addOpenFeedbackPR(mockClient, 2408)
	mockClient.ReplaceWorkflowRuns(feedbackSyncOwner, feedbackSyncRepo, feedbackSyncHead,
		[]WorkflowRun{feedbackAmbiguousWorkflowRun(1)})

	feedback, err := svc.GetPRFeedbackForWorkspace(
		ctx, testWorkspaceID, "", feedbackSyncOwner, feedbackSyncRepo, 2408,
	)
	if err != nil {
		t.Fatalf("GetPRFeedbackForWorkspace: %v", err)
	}
	attention := feedback.WorkflowAttention
	if attention == nil || attention.State != WorkflowAttentionActionRequired {
		t.Fatalf("feedback attention = %#v, want generic attention", attention)
	}
	if len(attention.Runs) != 1 || attention.Runs[0].Reason != workflowAttentionActionRequiredReason {
		t.Fatalf("feedback runs = %#v, want incoming generic reason", attention.Runs)
	}
}

func TestGetPRFeedbackForWorkspace_DoesNotWritePromotedReasonToOtherRows(t *testing.T) {
	tests := []struct {
		name        string
		seedOther   func(*TaskPR)
		wantDisplay WorkflowAttentionState
	}{
		{
			name:        "other row has no matching evidence",
			wantDisplay: WorkflowAttentionApprovalRequired,
		},
		{
			name: "other row has an explicit same-head clear",
			seedOther: func(tp *TaskPR) {
				tp.HeadSHA = feedbackSyncHead
				tp.WorkflowAttention = workflowAttentionNone(feedbackSyncHead)
			},
			wantDisplay: WorkflowAttentionActionRequired,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, svc, mockClient, store := setupPollerTest(t)
			ctx := context.Background()
			seedTask(t, store, "task-1", false)
			seedTask(t, store, "task-2", false)
			seedFeedbackTaskPR(t, store, "task-1", 2408, func(tp *TaskPR) {
				seedFeedbackWorkflowAttention(t, tp, 0, workflowAttentionApprovalRequiredReason)
			})
			seedFeedbackTaskPR(t, store, "task-2", 2408, func(tp *TaskPR) {
				if test.seedOther != nil {
					test.seedOther(tp)
				}
			})
			addOpenFeedbackPR(mockClient, 2408)
			mockClient.ReplaceWorkflowRuns(feedbackSyncOwner, feedbackSyncRepo, feedbackSyncHead,
				[]WorkflowRun{feedbackAmbiguousWorkflowRun(1)})

			feedback, err := svc.GetPRFeedbackForWorkspace(
				ctx, testWorkspaceID, "", feedbackSyncOwner, feedbackSyncRepo, 2408,
			)
			if err != nil {
				t.Fatalf("GetPRFeedbackForWorkspace: %v", err)
			}
			if feedback.WorkflowAttention == nil || feedback.WorkflowAttention.State != test.wantDisplay {
				t.Fatalf("feedback attention = %#v, want %q", feedback.WorkflowAttention, test.wantDisplay)
			}

			approved, err := store.GetTaskPRByRepoAndNumber(ctx, "task-1", "repo-1", 2408)
			if err != nil || approved == nil {
				t.Fatalf("approved row: %v (row %+v)", err, approved)
			}
			if approved.WorkflowAttention == nil ||
				approved.WorkflowAttention.State != WorkflowAttentionApprovalRequired ||
				len(approved.WorkflowAttention.Runs) != 1 ||
				approved.WorkflowAttention.Runs[0].RunAttempt != 1 {
				t.Fatalf("approved row attention = %#v, want attempt-1 approval", approved.WorkflowAttention)
			}

			other, err := store.GetTaskPRByRepoAndNumber(ctx, "task-2", "repo-1", 2408)
			if err != nil || other == nil {
				t.Fatalf("other row: %v (row %+v)", err, other)
			}
			if other.WorkflowAttention == nil ||
				other.WorkflowAttention.State != WorkflowAttentionActionRequired {
				t.Fatalf("other row attention = %#v, want independent generic attention", other.WorkflowAttention)
			}
		})
	}
}

// gatedFeedbackClient counts provider feedback reads and can hold them in flight.
type gatedFeedbackClient struct {
	*MockClient
	calls   atomic.Int32
	entered chan struct{}
	gate    chan struct{}
}

func (c *gatedFeedbackClient) GetPRFeedback(ctx context.Context, owner, repo string, number int) (*PRFeedback, error) {
	if c.calls.Add(1) == 1 && c.gate != nil {
		close(c.entered)
		<-c.gate
	}
	return c.MockClient.GetPRFeedback(ctx, owner, repo, number)
}

func newFeedbackLockService(
	t *testing.T, source ConnectionSource,
) (*Service, *gatedFeedbackClient, *Store) {
	t.Helper()
	_, base, mock, store := setupPollerTest(t)
	client := &gatedFeedbackClient{MockClient: mock}
	svc := newWorkspaceLockService(t, source, client, base, store)
	seedTask(t, store, "task-1", false)
	seedFeedbackTaskPR(t, store, "task-1", 2408, nil)
	addOpenFeedbackPR(mock, 2408)
	return svc, client, store
}

// holdProviderRead gates the first provider read and returns the release func.
func holdProviderRead(t *testing.T, client *gatedFeedbackClient) func() {
	t.Helper()
	client.entered, client.gate = make(chan struct{}), make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(client.gate) }) }
	t.Cleanup(release)
	return release
}

func readFeedback(ctx context.Context, svc *Service) (*PRFeedback, error) {
	return svc.GetPRFeedbackForWorkspace(ctx, testWorkspaceID, "", feedbackSyncOwner, feedbackSyncRepo, 2408)
}

var feedbackLockSources = map[string]ConnectionSource{
	"PAT": ConnectionSourcePAT,
	"CLI": ConnectionSourceGHCLI,
}

// @covers AC-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001.4
func TestPRFeedbackReadDoesNotJoinItself(t *testing.T) {
	for name, source := range feedbackLockSources {
		t.Run(name, func(t *testing.T) {
			svc, client, store := newFeedbackLockService(t, source)
			var nested atomic.Int32
			_, err := svc.eventBus.Subscribe(events.GitHubTaskPRUpdated, func(ctx context.Context, _ *bus.Event) error {
				if _, readErr := readFeedback(ctx, svc); readErr != nil {
					return readErr
				}
				nested.Add(1)
				return nil
			})
			require.NoError(t, err)

			awaitBounded(t, "feedback read", runBounded(t, func() {
				_, readErr := readFeedback(context.Background(), svc)
				assert.NoError(t, readErr)
			}))

			require.Positive(t, nested.Load(), "subscriber did not read the feedback")
			require.EqualValues(t, 1, client.calls.Load())
			row, err := store.GetTaskPRByRepoAndNumber(context.Background(), "task-1", "repo-1", 2408)
			require.NoError(t, err)
			require.Equal(t, feedbackSyncHead, row.HeadSHA)
		})
	}
}

// @covers AC-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001.4
func TestPRFeedbackReadDoesNotBlockWorkspaceHolder(t *testing.T) {
	for name, source := range feedbackLockSources {
		t.Run(name, func(t *testing.T) {
			svc, client, store := newFeedbackLockService(t, source)
			release := holdProviderRead(t, client)
			reader := runBounded(t, func() {
				_, readErr := readFeedback(context.Background(), svc)
				assert.NoError(t, readErr)
			})
			awaitBounded(t, "provider read", client.entered)

			holder := runBounded(t, func() {
				ctx, unlock, lockErr := svc.lockResourceMutation(context.Background(), testWorkspaceID)
				assert.NoError(t, lockErr)
				defer unlock()
				release()
				_, readErr := readFeedback(ctx, svc)
				assert.NoError(t, readErr)
			})

			awaitBounded(t, "lock holder", holder)
			awaitBounded(t, "fetching reader", reader)
			row, err := store.GetTaskPRByRepoAndNumber(context.Background(), "task-1", "repo-1", 2408)
			require.NoError(t, err)
			require.Equal(t, feedbackSyncHead, row.HeadSHA)
		})
	}
}

// @covers AC-INTEGRATIONS-GITHUB-CONNECTION-AVAILABILITY-001.4
func TestPRFeedbackJoinedReadersPersistOnce(t *testing.T) {
	svc, client, store := newFeedbackLockService(t, ConnectionSourcePAT)
	ctx := context.Background()
	seedTask(t, store, "task-2", false)
	seedFeedbackTaskPR(t, store, "task-2", 2408, nil)
	evidence, err := store.GetTaskPRByRepoAndNumber(ctx, "task-1", "repo-1", 2408)
	require.NoError(t, err)
	seedFeedbackWorkflowAttention(t, evidence, 0, workflowAttentionApprovalRequiredReason)
	require.NoError(t, store.UpdateTaskPR(ctx, evidence))
	client.ReplaceWorkflowRuns(feedbackSyncOwner, feedbackSyncRepo, feedbackSyncHead,
		[]WorkflowRun{feedbackAmbiguousWorkflowRun(1)})
	for _, stmt := range []string{
		`CREATE TABLE task_pr_writes (task_id TEXT)`,
		`CREATE TRIGGER count_task_pr_writes AFTER UPDATE ON github_task_prs
			BEGIN INSERT INTO task_pr_writes VALUES (NEW.task_id); END`,
	} {
		_, execErr := store.db.Exec(stmt)
		require.NoError(t, execErr)
	}

	release := holdProviderRead(t, client)
	results := make(chan *PRFeedback, 5)
	read := func() {
		feedback, readErr := readFeedback(ctx, svc)
		assert.NoError(t, readErr)
		results <- feedback
	}
	readers := []<-chan struct{}{runBounded(t, read)}
	awaitBounded(t, "provider read", client.entered)
	for range 3 {
		readers = append(readers, runBounded(t, read))
	}
	// Only affects detection: lets the other readers join the in-flight read.
	time.Sleep(200 * time.Millisecond)
	release()
	for _, done := range readers {
		awaitBounded(t, "reader", done)
	}
	read()

	require.EqualValues(t, 1, client.calls.Load())
	for range 5 {
		feedback := <-results
		require.NotNil(t, feedback.WorkflowAttention)
		require.Equal(t, workflowAttentionApprovalRequiredReason, feedback.WorkflowAttention.Runs[0].Reason)
	}
	var writes int
	require.NoError(t, store.db.Get(&writes, `SELECT COUNT(*) FROM task_pr_writes`))
	require.Equal(t, 2, writes, "want one write for each linked row")
	other, err := store.GetTaskPRByRepoAndNumber(ctx, "task-2", "repo-1", 2408)
	require.NoError(t, err)
	require.NotNil(t, other.WorkflowAttention)
	require.Equal(t, workflowAttentionActionRequiredReason, other.WorkflowAttention.Runs[0].Reason)
}
