package github

import (
	"context"
	"encoding/json"
	"fmt"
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

func TestTaskPRPendingIsDerivedFromRequestEvidence(t *testing.T) {
	service, store, _ := setupSyncTest(t)
	ctx := context.Background()
	at := time.Date(2026, time.December, 21, 12, 0, 0, 0, time.UTC)
	for _, taskID := range []string{"late-source", "fallback-sibling"} {
		row := reviewEvidenceTaskPR(taskID)
		row.RequiredReviews = intPtr(0)
		if err := store.CreateTaskPR(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	if err := service.SyncTaskPR(ctx, "fallback-sibling", reviewEvidenceStatus(
		at.Add(-time.Minute), intPtr(0), true, computedReviewStateChangesRequested, 1, 0, true,
	)); err != nil {
		t.Fatalf("seed sibling submitted decision: %v", err)
	}
	read := func(minute, requested int, partialHistory bool) *PRStatus {
		t.Helper()
		totalReviews, hasPreviousPage := 0, false
		if partialHistory {
			totalReviews, hasPreviousPage = 1, true
		}
		data := fmt.Sprintf(
			`{"state":"OPEN","headRefOid":"head","baseRefName":"main","baseRefOid":"base","reviewRequests":{"totalCount":%d},"reviews":{"totalCount":%d,"nodes":[],"pageInfo":{"hasPreviousPage":%t,"startCursor":"cursor"}},"reviewThreads":{"totalCount":0,"nodes":[],"pageInfo":{"hasNextPage":false,"endCursor":""}}}`,
			requested, totalReviews, hasPreviousPage,
		)
		var raw batchedPRResult
		if err := json.Unmarshal([]byte(data), &raw); err != nil {
			t.Fatal(err)
		}
		raw.observedAt = at.Add(time.Duration(minute) * time.Minute)
		return convertBatchedPRResult(&raw, "acme", "widget", 42)
	}
	put := func(taskID string, status *PRStatus) *TaskPR {
		t.Helper()
		status.MergeableState = "blocked"
		status.RequiredReviews = intPtr(0)
		if err := service.SyncTaskPR(ctx, taskID, status); err != nil {
			t.Fatal(err)
		}
		stored, err := store.GetTaskPR(ctx, taskID)
		if err != nil {
			t.Fatal(err)
		}
		return stored
	}
	assertHistoryState := func(row *TaskPR, want string) {
		t.Helper()
		if row.InboxEvidence == nil || row.InboxEvidence.ReviewHistory == nil {
			t.Fatal("review-history evidence was not persisted")
		}
		if got := row.InboxEvidence.ReviewHistory.ReviewState; got != want {
			t.Fatalf("persisted review-history state = %q, want %q", got, want)
		}
	}

	initial := put("late-source", read(0, 2, false))
	if initial.ReviewState != computedReviewStatePending || initial.PendingReviewCount != 2 {
		t.Fatalf("requested-review state = %q/%d, want pending/2", initial.ReviewState, initial.PendingReviewCount)
	}
	assertHistoryState(initial, "")

	cleared := put("late-source", read(2, 0, true))
	if cleared.ReviewState != "" || cleared.PendingReviewCount != 0 {
		t.Fatalf("explicit zero did not clear pending: review=%q requests=%d", cleared.ReviewState, cleared.PendingReviewCount)
	}
	assertHistoryState(cleared, "")

	late := put("late-source", read(1, 2, false))
	if late.ReviewState != "" || late.PendingReviewCount != 0 {
		t.Fatalf("late requests restored pending: review=%q requests=%d", late.ReviewState, late.PendingReviewCount)
	}
	assertHistoryState(late, "")

	fallback := put("fallback-sibling", prStatusFromTaskPRSnapshot(ctx, cleared))
	if fallback.ReviewState != "" || fallback.PendingReviewCount != 0 || fallback.ReviewCount != 0 {
		t.Fatalf("fallback snapshot retained superseded decision: review=%q requests=%d approvals=%d",
			fallback.ReviewState, fallback.PendingReviewCount, fallback.ReviewCount)
	}
	assertHistoryState(fallback, "")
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
			reviewThreads:         `{"totalCount":0,"nodes":[],"pageInfo":{"hasNextPage":false,"endCursor":""}}`,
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
