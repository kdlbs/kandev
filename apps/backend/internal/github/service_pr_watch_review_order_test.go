package github

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestTaskPRReviewRequestsZeroRejectsLatePending(t *testing.T) {
	for _, mode := range []string{"late response", "fallback sibling"} {
		t.Run(mode, func(t *testing.T) {
			service, store, _ := setupSyncTest(t)
			ctx := context.Background()
			at := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
			seed := func(taskID string) {
				if err := store.CreateTaskPR(ctx, reviewEvidenceTaskPR(taskID)); err != nil {
					t.Fatal(err)
				}
			}
			put := func(taskID string, status *PRStatus) *TaskPR {
				t.Helper()
				if err := service.SyncTaskPR(ctx, taskID, status); err != nil {
					t.Fatal(err)
				}
				stored, err := store.GetTaskPR(ctx, taskID)
				if err != nil {
					t.Fatal(err)
				}
				return stored
			}
			seed("source")
			if mode == "fallback sibling" {
				seed("sibling")
			}

			put("source", reviewEvidenceStatus(at, intPtr(2), true, computedReviewStatePending, 0, 1, true))
			cleared := put("source", reviewEvidenceStatus(
				at.Add(2*time.Minute), intPtr(0), false, "", 0, 1, true,
			))
			if cleared.ReviewState != "" || cleared.PendingReviewCount != 0 {
				t.Fatalf("newer zero did not clear pending state: review=%q pending=%d",
					cleared.ReviewState, cleared.PendingReviewCount)
			}

			var got *TaskPR
			switch mode {
			case "late response":
				got = put("source", reviewEvidenceStatus(
					at.Add(time.Minute), intPtr(2), true, computedReviewStatePending, 0, 1, true,
				))
			case "fallback sibling":
				got = put("sibling", prStatusFromTaskPRSnapshot(ctx, cleared))
			}
			if got.ReviewState != "" || got.PendingReviewCount != 0 {
				t.Errorf("stale pending state was restored: review=%q pending=%d",
					got.ReviewState, got.PendingReviewCount)
			}
		})
	}
}

func TestBatchedGraphQLIncompleteReviewEvidencePreservesBlockers(t *testing.T) {
	cases := []struct {
		name                  string
		reviews               string
		reviewThreads         string
		wantHistoryPopulated  bool
		wantThreadsPopulated  bool
		wantReviewCount       int
		wantUnresolvedThreads int
	}{
		{
			name:                  "null thread connection",
			reviews:               `{"totalCount":1,"nodes":[{"state":"CHANGES_REQUESTED","author":{"login":"carol"}}],"pageInfo":{"hasPreviousPage":false}}`,
			reviewThreads:         `null`,
			wantHistoryPopulated:  true,
			wantThreadsPopulated:  false,
			wantReviewCount:       0,
			wantUnresolvedThreads: 1,
		},
		{
			name:                  "null review node",
			reviews:               `{"totalCount":1,"nodes":[null],"pageInfo":{"hasPreviousPage":false}}`,
			reviewThreads:         `{"nodes":[],"pageInfo":{"hasNextPage":false,"endCursor":""}}`,
			wantHistoryPopulated:  false,
			wantThreadsPopulated:  true,
			wantReviewCount:       1,
			wantUnresolvedThreads: 0,
		},
		{
			name:                  "both connections incomplete",
			reviews:               `{"totalCount":1,"nodes":[null],"pageInfo":{"hasPreviousPage":false}}`,
			reviewThreads:         `null`,
			wantHistoryPopulated:  false,
			wantThreadsPopulated:  false,
			wantReviewCount:       1,
			wantUnresolvedThreads: 1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service, store, _ := setupSyncTest(t)
			ctx := context.Background()
			row := reviewEvidenceTaskPR("partial-" + tc.name)
			row.ReviewState = computedReviewStateChangesRequested
			row.ReviewCount = 1
			row.UnresolvedReviewThreads = 1
			if err := store.CreateTaskPR(ctx, row); err != nil {
				t.Fatal(err)
			}

			var raw batchedPRResult
			data := `{"state":"OPEN","headRefOid":"head","baseRefName":"main","baseRefOid":"base",` +
				`"reviewRequests":{"totalCount":0},"reviews":` + tc.reviews +
				`,"reviewThreads":` + tc.reviewThreads + `}`
			if err := json.Unmarshal([]byte(data), &raw); err != nil {
				t.Fatal(err)
			}
			status := convertBatchedPRResult(&raw, "acme", "widget", 42)
			if status.ReviewCountsPopulated != tc.wantHistoryPopulated {
				t.Errorf("review history populated = %v, want %v",
					status.ReviewCountsPopulated, tc.wantHistoryPopulated)
			}
			if status.UnresolvedReviewThreadsPopulated != tc.wantThreadsPopulated {
				t.Errorf("review threads populated = %v, want %v",
					status.UnresolvedReviewThreadsPopulated, tc.wantThreadsPopulated)
			}
			if err := service.SyncTaskPR(ctx, row.TaskID, status); err != nil {
				t.Fatal(err)
			}
			stored, err := store.GetTaskPR(ctx, row.TaskID)
			if err != nil {
				t.Fatal(err)
			}
			if stored.ReviewState != computedReviewStateChangesRequested || stored.ReviewCount != tc.wantReviewCount {
				t.Errorf("incomplete review history erased blocker: review=%q approvals=%d",
					stored.ReviewState, stored.ReviewCount)
			}
			if stored.UnresolvedReviewThreads != tc.wantUnresolvedThreads {
				t.Errorf("unresolved threads = %d, want %d",
					stored.UnresolvedReviewThreads, tc.wantUnresolvedThreads)
			}
			if stored.PendingReviewCount != 0 {
				t.Errorf("pending request count = %d, want explicit zero", stored.PendingReviewCount)
			}
		})
	}
}
