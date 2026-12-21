package github

import (
	"context"
	"encoding/json"
	"fmt"
	"sync/atomic"
	"testing"
	"time"
)

type countingStatusClient struct {
	*MockClient
	calls atomic.Int32
}

func (c *countingStatusClient) GetPRStatus(_ context.Context, owner, repo string, number int) (*PRStatus, error) {
	c.calls.Add(1)
	return &PRStatus{PR: &PR{RepoOwner: owner, RepoName: repo, Number: number}}, nil
}

func TestService_GetPRStatus_UsesCache(t *testing.T) {
	client := &countingStatusClient{MockClient: NewMockClient()}
	svc := newTestService(client)
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		if _, err := svc.GetPRStatus(ctx, "o", "r", 1); err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
	}
	if got := client.calls.Load(); got != 1 {
		t.Fatalf("expected 1 upstream call, got %d", got)
	}

	if _, err := svc.GetPRStatus(ctx, "o", "r", 2); err != nil {
		t.Fatal(err)
	}
	if got := client.calls.Load(); got != 2 {
		t.Fatalf("expected new fetch for different number, got %d", got)
	}
}

func TestService_GetPRStatusesBatch_FetchesAndCaches(t *testing.T) {
	client := &countingStatusClient{MockClient: NewMockClient()}
	svc := newTestService(client)
	ctx := context.Background()

	refs := []PRRef{
		{Owner: "o", Repo: "r", Number: 1},
		{Owner: "o", Repo: "r", Number: 2},
		{Owner: "o", Repo: "r", Number: 3},
	}
	statuses, err := svc.GetPRStatusesBatch(ctx, refs)
	if err != nil {
		t.Fatal(err)
	}
	if len(statuses) != 3 {
		t.Fatalf("expected 3 statuses, got %d", len(statuses))
	}
	if got := client.calls.Load(); got != 3 {
		t.Fatalf("expected 3 upstream calls, got %d", got)
	}

	// Second batch hits the per-PR cache — no new upstream calls.
	if _, err := svc.GetPRStatusesBatch(ctx, refs); err != nil {
		t.Fatal(err)
	}
	if got := client.calls.Load(); got != 3 {
		t.Fatalf("expected no new upstream calls on 2nd batch, got %d", got)
	}
}

func TestService_GetPRStatusesBatch_SkipsInvalidRefs(t *testing.T) {
	client := &countingStatusClient{MockClient: NewMockClient()}
	svc := newTestService(client)
	refs := []PRRef{
		{Owner: "", Repo: "r", Number: 1},
		{Owner: "o", Repo: "", Number: 2},
		{Owner: "o", Repo: "r", Number: 0},
		{Owner: "o", Repo: "r", Number: 7},
	}
	statuses, err := svc.GetPRStatusesBatch(context.Background(), refs)
	if err != nil {
		t.Fatal(err)
	}
	if len(statuses) != 1 {
		t.Fatalf("expected 1 valid status, got %d", len(statuses))
	}
	if _, ok := statuses["o/r#7"]; !ok {
		t.Fatalf("expected status for valid ref, got keys %v", keys(statuses))
	}
}

type failingStatusClient struct {
	*MockClient
}

func (failingStatusClient) GetPRStatus(context.Context, string, string, int) (*PRStatus, error) {
	return nil, fmt.Errorf("upstream boom")
}

func TestService_GetPRStatusesBatch_OmitsFailedRefs(t *testing.T) {
	svc := newTestService(failingStatusClient{MockClient: NewMockClient()})
	refs := []PRRef{
		{Owner: "o", Repo: "r", Number: 1},
		{Owner: "o", Repo: "r", Number: 2},
	}
	statuses, err := svc.GetPRStatusesBatch(context.Background(), refs)
	if err != nil {
		t.Fatalf("unexpected batch error: %v", err)
	}
	if len(statuses) != 0 {
		t.Fatalf("expected empty map when all refs fail, got %d", len(statuses))
	}
}

func keys[K comparable, V any](m map[K]V) []K {
	out := make([]K, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// @covers AC-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001.1, AC-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001.2
func TestPRReviewConsistency(t *testing.T) {
	t.Run("GitHub readers agree on comments, requests, and decisions", func(t *testing.T) {
		at := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
		cases := []struct {
			name          string
			requests      int
			reviews       []PRReview
			wantState     string
			wantCount     int
			wantApprovals int
		}{
			{
				name:    "comments without requests",
				reviews: []PRReview{{Author: "alice", State: reviewStateCommented, CreatedAt: at}},
			},
			{
				name:      "requested reviews with comments",
				requests:  2,
				reviews:   []PRReview{{Author: "alice", State: reviewStateCommented, CreatedAt: at}},
				wantState: computedReviewStatePending,
				wantCount: 2,
			},
			{
				name:     "mixed decisions use latest review per author",
				requests: 2,
				reviews: []PRReview{
					{Author: "alice", State: reviewStateChangesRequested, CreatedAt: at},
					{Author: "alice", State: reviewStateApproved, CreatedAt: at.Add(time.Minute)},
					{Author: "bob", State: reviewStateChangesRequested, CreatedAt: at},
				},
				wantState:     computedReviewStateChangesRequested,
				wantCount:     2,
				wantApprovals: 1,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				readers := testPRReviewReaderStatuses(t, tc.requests, tc.reviews)
				if !readers["GraphQL"].ReviewCountsPopulated {
					t.Fatal("GraphQL reader did not populate review history from its complete fixture")
				}
				for name, status := range readers {
					if status.ReviewState != tc.wantState || status.PendingReviewCount != tc.wantCount || status.ReviewCount != tc.wantApprovals {
						t.Errorf("%s review = (%q, %d, %d), want (%q, %d, %d)",
							name, status.ReviewState, status.PendingReviewCount, status.ReviewCount,
							tc.wantState, tc.wantCount, tc.wantApprovals)
					}
				}

				for orderIndex, order := range [][]string{
					{"PAT", "GraphQL", "gh", "feedback"},
					{"feedback", "gh", "GraphQL", "PAT"},
				} {
					service, store, _ := setupSyncTest(t)
					taskID := fmt.Sprintf("t%d", orderIndex)
					if err := store.CreateTaskPR(context.Background(), &TaskPR{
						TaskID: taskID, Owner: "acme", Repo: "widget", PRNumber: 42,
						PRURL: "https://github.com/acme/widget/pull/42", State: prStateOpen,
						HeadSHA: "head", ChecksState: checkConclusionSuccess, MergeableState: "clean",
						RequiredReviews: intPtr(3),
					}); err != nil {
						t.Fatalf("create task PR: %v", err)
					}
					for _, reader := range order {
						if err := service.SyncTaskPR(context.Background(), taskID, readers[reader]); err != nil {
							t.Fatalf("sync %s observation: %v", reader, err)
						}
						stored, err := store.GetTaskPR(context.Background(), taskID)
						if err != nil {
							t.Fatal(err)
						}
						if stored.ReviewState != tc.wantState || stored.PendingReviewCount != tc.wantCount || stored.ReviewCount != tc.wantApprovals {
							t.Fatalf("after %s write review = (%q, %d, %d), want (%q, %d, %d)",
								reader, stored.ReviewState, stored.PendingReviewCount, stored.ReviewCount,
								tc.wantState, tc.wantCount, tc.wantApprovals)
						}
						if stored.RequiredReviews == nil || *stored.RequiredReviews != 3 {
							t.Fatalf("required-review safeguard changed after %s write: required=%v",
								reader, stored.RequiredReviews)
						}
						t.Logf("after %s write: review_state=%q requested=%d approvals=%d required_reviews=%d",
							reader, stored.ReviewState, stored.PendingReviewCount, stored.ReviewCount, *stored.RequiredReviews)
					}
				}
			})
		}
	})

	t.Run("omitted gh requests remain unknown", func(t *testing.T) {
		var raw ghPR
		if err := json.Unmarshal([]byte(`{"number":42,"state":"OPEN"}`), &raw); err != nil {
			t.Fatalf("decode partial gh PR: %v", err)
		}
		pr := convertGHPR(&raw, "acme", "widget")
		if pr.RequestedReviewCount != nil {
			t.Fatalf("omitted gh reviewRequests became a count: %d", *pr.RequestedReviewCount)
		}
		t.Log("omitted gh reviewRequests remains unknown")
	})

	t.Run("missing requests preserve stored state until explicit zero", func(t *testing.T) {
		service, store, _ := setupSyncTest(t)
		ctx := context.Background()
		if err := store.CreateTaskPR(ctx, &TaskPR{
			TaskID: "t1", Owner: "acme", Repo: "widget", PRNumber: 42,
			PRURL: "https://github.com/acme/widget/pull/42", State: prStateOpen,
			HeadSHA: "head", ReviewState: computedReviewStatePending,
			ReviewCount: 1, PendingReviewCount: 2, UnresolvedReviewThreads: 3,
		}); err != nil {
			t.Fatalf("create task PR: %v", err)
		}
		status := &PRStatus{
			PR:          &PR{Number: 42, State: prStateOpen, RepoOwner: "acme", RepoName: "widget", HeadSHA: "head"},
			ReviewCount: 2, ReviewCountsPopulated: true,
		}
		if err := service.SyncTaskPR(ctx, "t1", status); err != nil {
			t.Fatalf("sync missing request count: %v", err)
		}
		stored, err := store.GetTaskPR(ctx, "t1")
		if err != nil {
			t.Fatal(err)
		}
		if stored.ReviewState != computedReviewStatePending || stored.PendingReviewCount != 2 {
			t.Fatalf("missing request count cleared prior state: review=%q pending=%d",
				stored.ReviewState, stored.PendingReviewCount)
		}
		if stored.ReviewCount != 2 || stored.UnresolvedReviewThreads != 3 {
			t.Fatalf("independent review evidence changed: approved=%d unresolved=%d",
				stored.ReviewCount, stored.UnresolvedReviewThreads)
		}
		t.Logf("missing requests preserved review_state=%q requested=%d approvals=%d unresolved_threads=%d",
			stored.ReviewState, stored.PendingReviewCount, stored.ReviewCount, stored.UnresolvedReviewThreads)

		zero := 0
		observedAt := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
		status.PR.RequestedReviewCount = &zero
		status.PR.ObservedAt = observedAt
		if err := service.SyncTaskPR(ctx, "t1", status); err != nil {
			t.Fatalf("sync explicit zero: %v", err)
		}
		stored, err = store.GetTaskPR(ctx, "t1")
		if err != nil {
			t.Fatal(err)
		}
		if stored.ReviewState != "" || stored.PendingReviewCount != 0 {
			t.Fatalf("explicit zero did not clear pending state: review=%q pending=%d",
				stored.ReviewState, stored.PendingReviewCount)
		}
		if stored.ReviewCount != 2 || stored.UnresolvedReviewThreads != 3 {
			t.Fatalf("clearing requests changed independent evidence: approved=%d unresolved=%d",
				stored.ReviewCount, stored.UnresolvedReviewThreads)
		}
		t.Logf("explicit zero cleared review_state=%q requested=%d approvals=%d unresolved_threads=%d",
			stored.ReviewState, stored.PendingReviewCount, stored.ReviewCount, stored.UnresolvedReviewThreads)

		staleCount := 2
		stale := &PRStatus{
			PR: &PR{
				Number: 42, State: prStateOpen, RepoOwner: "acme", RepoName: "widget", HeadSHA: "head",
				ObservedAt: observedAt.Add(-time.Minute), RequestedReviewCount: &staleCount,
			},
			ReviewState: computedReviewStatePending, ReviewCount: 1, ReviewCountsPopulated: true,
		}
		if err := service.SyncTaskPR(ctx, "t1", stale); err != nil {
			t.Fatalf("sync stale request count: %v", err)
		}
		stored, err = store.GetTaskPR(ctx, "t1")
		if err != nil {
			t.Fatal(err)
		}
		if stored.ReviewState != "" || stored.PendingReviewCount != 0 || stored.ReviewCount != 2 {
			t.Fatalf("stale review response rolled back newer facts: state=%q pending=%d approved=%d",
				stored.ReviewState, stored.PendingReviewCount, stored.ReviewCount)
		}
		t.Logf("stale response kept review_state=%q requested=%d approvals=%d",
			stored.ReviewState, stored.PendingReviewCount, stored.ReviewCount)
	})
}

func testPRReviewReaderStatuses(t *testing.T, requestCount int, reviews []PRReview) map[string]*PRStatus {
	t.Helper()
	users, teams, ghRequests := []map[string]string{}, []map[string]string{}, []map[string]string{}
	if requestCount > 0 {
		users = append(users, map[string]string{"login": "alice"})
		ghRequests = append(ghRequests, map[string]string{"__typename": "User", "login": "alice"})
	}
	if requestCount > 1 {
		teams = append(teams, map[string]string{"slug": "core-team", "name": "Core Team"})
		ghRequests = append(ghRequests, map[string]string{"__typename": "Team", "slug": "core-team", "name": "Core Team"})
	}
	usersJSON, err := json.Marshal(users)
	if err != nil {
		t.Fatal(err)
	}
	teamsJSON, err := json.Marshal(teams)
	if err != nil {
		t.Fatal(err)
	}
	patJSON := fmt.Sprintf(`{"number":42,"state":"open","html_url":"https://github.com/acme/widget/pull/42","head":{"ref":"feature","sha":"head"},"base":{"ref":"main","sha":"base"},"requested_reviewers":%s,"requested_teams":%s}`, usersJSON, teamsJSON)
	var patRaw patPR
	if err := json.Unmarshal([]byte(patJSON), &patRaw); err != nil {
		t.Fatalf("decode PAT PR: %v", err)
	}
	patPR := convertPatPR(&patRaw, "acme", "widget")
	patStatus := newPRStatus(patPR, reviews, nil)

	ghJSON, err := json.Marshal(struct {
		Number         int                 `json:"number"`
		State          string              `json:"state"`
		URL            string              `json:"url"`
		HeadRefName    string              `json:"headRefName"`
		HeadRefOid     string              `json:"headRefOid"`
		BaseRefName    string              `json:"baseRefName"`
		ReviewRequests []map[string]string `json:"reviewRequests"`
	}{
		Number: 42, State: "OPEN", URL: "https://github.com/acme/widget/pull/42",
		HeadRefName: "feature", HeadRefOid: "head", BaseRefName: "main", ReviewRequests: ghRequests,
	})
	if err != nil {
		t.Fatal(err)
	}
	var ghRaw ghPR
	if err := json.Unmarshal(ghJSON, &ghRaw); err != nil {
		t.Fatalf("decode gh PR: %v", err)
	}
	ghStatus := newPRStatus(convertGHPR(&ghRaw, "acme", "widget"), reviews, nil)

	nodes := make([]reviewNode, 0, len(reviews))
	for _, review := range reviews {
		node := reviewNode{State: review.State, SubmittedAt: review.CreatedAt}
		node.Author.Login = review.Author
		nodes = append(nodes, node)
	}
	nodesJSON, err := json.Marshal(nodes)
	if err != nil {
		t.Fatal(err)
	}
	graphqlJSON := fmt.Sprintf(`{"state":"OPEN","url":"https://github.com/acme/widget/pull/42","headRefName":"feature","headRefOid":"head","baseRefName":"main","reviewRequests":{"totalCount":%d},"reviews":{"totalCount":%d,"nodes":%s,"pageInfo":{"hasPreviousPage":false}}}`, requestCount, len(nodes), nodesJSON)
	var graphqlRaw batchedPRResult
	if err := json.Unmarshal([]byte(graphqlJSON), &graphqlRaw); err != nil {
		t.Fatalf("decode GraphQL PR: %v", err)
	}
	graphqlStatus := convertBatchedPRResult(&graphqlRaw, "acme", "widget", 42)

	feedbackStatus := newPRStatus(patPR, reviews, nil)
	feedbackStatus.feedbackOnly = true
	statuses := map[string]*PRStatus{
		"PAT": patStatus, "GraphQL": graphqlStatus, "gh": ghStatus, "feedback": feedbackStatus,
	}
	for _, status := range statuses {
		status.ChecksState = checkConclusionSuccess
		status.ChecksPopulated = true
		status.MergeableState = "clean"
		status.PR.MergeableState = "clean"
	}
	return statuses
}
