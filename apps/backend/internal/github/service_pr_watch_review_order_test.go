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

func TestTaskPRReviewHistoryAndRequestEvidenceMergeIndependently(t *testing.T) {
	for _, decision := range []string{
		computedReviewStateApproved,
		computedReviewStateChangesRequested,
		"",
	} {
		t.Run("prior_"+decision, func(t *testing.T) {
			service, store, _ := setupSyncTest(t)
			ctx := context.Background()
			at := time.Date(2026, time.December, 21, 12, 0, 0, 0, time.UTC)
			row := reviewEvidenceTaskPR("review-evidence-order")
			row.RequiredReviews = intPtr(0)
			if err := store.CreateTaskPR(ctx, row); err != nil {
				t.Fatal(err)
			}
			put := func(minute, requests, reviewCount int, history bool, state string) *TaskPR {
				t.Helper()
				status := reviewEvidenceStatus(
					at.Add(time.Duration(minute)*time.Minute), intPtr(requests), history, state, reviewCount, 0, true,
				)
				if err := service.SyncTaskPR(ctx, row.TaskID, status); err != nil {
					t.Fatal(err)
				}
				stored, err := store.GetTaskPR(ctx, row.TaskID)
				if err != nil {
					t.Fatal(err)
				}
				return stored
			}

			approvedCount := 0
			if decision == computedReviewStateApproved {
				approvedCount = 1
			}
			initial := put(0, 0, approvedCount, true, decision)
			if initial.ReviewState != decision {
				t.Fatalf("initial submitted decision = %q, want %q", initial.ReviewState, decision)
			}

			countOnly := put(2, 0, 0, false, "")
			if countOnly.ReviewState != decision || countOnly.PendingReviewCount != 0 {
				t.Fatalf("request-only zero changed submitted decision: review=%q requests=%d",
					countOnly.ReviewState, countOnly.PendingReviewCount)
			}

			lateHistory := put(1, 2, 0, true, computedReviewStatePending)
			if lateHistory.ReviewState != "" || lateHistory.PendingReviewCount != 0 || lateHistory.ReviewCount != 0 {
				t.Fatalf("accepted history and newer request count were not combined: review=%q requests=%d approvals=%d",
					lateHistory.ReviewState, lateHistory.PendingReviewCount, lateHistory.ReviewCount)
			}
			if lateHistory.InboxEvidence == nil || lateHistory.InboxEvidence.ReviewHistory == nil ||
				lateHistory.InboxEvidence.ReviewHistory.ObservedAt != at.Add(time.Minute) ||
				lateHistory.InboxEvidence.ReviewHistory.ReviewState != "" {
				t.Fatal("complete late history was not persisted without a submitted decision")
			}
			if lateHistory.InboxEvidence.Reviews == nil || lateHistory.InboxEvidence.Reviews.RequestedReviewCount == nil ||
				*lateHistory.InboxEvidence.Reviews.RequestedReviewCount != 0 ||
				lateHistory.InboxEvidence.Reviews.ObservedAt != at.Add(2*time.Minute) {
				t.Fatal("stale requests replaced newer request evidence")
			}
		})
	}
}

func TestDecodedLateHistoryDecisionUsesAcceptedRequestEvidence(t *testing.T) {
	cases := []struct {
		name             string
		initialHistory   string
		initialState     string
		initialRequests  int
		newerRequests    int
		lateRequests     int
		wantReviewState  string
		wantRequestCount int
	}{
		{
			name:             "dismissal clears prior approval after newer zero",
			initialHistory:   "APPROVED",
			initialState:     computedReviewStateApproved,
			initialRequests:  0,
			newerRequests:    0,
			lateRequests:     2,
			wantReviewState:  "",
			wantRequestCount: 0,
		},
		{
			name:             "dismissal clears prior changes requested after newer zero",
			initialHistory:   "CHANGES_REQUESTED",
			initialState:     computedReviewStateChangesRequested,
			initialRequests:  0,
			newerRequests:    0,
			lateRequests:     2,
			wantReviewState:  "",
			wantRequestCount: 0,
		},
		{
			name:             "stale zero preserves newer positive request count",
			initialHistory:   "DISMISSED",
			initialState:     computedReviewStatePending,
			initialRequests:  2,
			newerRequests:    2,
			lateRequests:     0,
			wantReviewState:  computedReviewStatePending,
			wantRequestCount: 2,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service, store, _ := setupSyncTest(t)
			ctx := context.Background()
			at := time.Date(2026, time.December, 21, 12, 0, 0, 0, time.UTC)
			row := reviewEvidenceTaskPR("decoded-review-evidence")
			row.RequiredReviews = intPtr(0)
			if err := store.CreateTaskPR(ctx, row); err != nil {
				t.Fatal(err)
			}

			put := func(minute int, requestedCount *int, reviewState string) *TaskPR {
				t.Helper()
				requests := "null"
				if requestedCount != nil {
					requests = fmt.Sprintf(`{"totalCount":%d}`, *requestedCount)
				}
				reviews := "null"
				if reviewState != "" {
					reviews = fmt.Sprintf(
						`{"totalCount":1,"nodes":[{"state":%q,"author":{"login":"carol"},"submittedAt":"2026-01-01T10:00:00Z"}],"pageInfo":{"hasPreviousPage":false}}`,
						reviewState,
					)
				}
				data := fmt.Sprintf(
					`{"state":"OPEN","headRefOid":"head","baseRefName":"main","baseRefOid":"base","mergeStateStatus":"BLOCKED","reviewRequests":%s,"reviews":%s,"reviewThreads":{"totalCount":0,"nodes":[],"pageInfo":{"hasNextPage":false}},"commits":{"nodes":[{"commit":{"oid":"head","statusCheckRollup":{"state":"SUCCESS"}}}]}}`,
					requests,
					reviews,
				)
				var raw batchedPRResult
				if err := json.Unmarshal([]byte(data), &raw); err != nil {
					t.Fatal(err)
				}
				raw.observedAt = at.Add(time.Duration(minute) * time.Minute)
				status := convertBatchedPRResult(&raw, "acme", "widget", 42)
				if status.ReviewCountsPopulated != (reviewState != "") {
					t.Fatalf("decoded review history populated = %v for state %q",
						status.ReviewCountsPopulated, reviewState)
				}
				if requestedCount == nil {
					if status.PR.RequestedReviewCount != nil {
						t.Fatalf("unknown request count decoded as %d", *status.PR.RequestedReviewCount)
					}
				} else if status.PR.RequestedReviewCount == nil || *status.PR.RequestedReviewCount != *requestedCount {
					t.Fatalf("decoded request count = %v, want %d", status.PR.RequestedReviewCount, *requestedCount)
				}
				wantApprovals := 0
				if reviewState == "APPROVED" {
					wantApprovals = 1
				}
				if status.ReviewCount != wantApprovals {
					t.Fatalf("decoded approval count = %d, want %d", status.ReviewCount, wantApprovals)
				}
				if err := service.SyncTaskPR(ctx, row.TaskID, status); err != nil {
					t.Fatal(err)
				}
				stored, err := store.GetTaskPR(ctx, row.TaskID)
				if err != nil {
					t.Fatal(err)
				}
				return stored
			}

			initialRequests := intPtr(tc.initialRequests)
			initial := put(0, initialRequests, tc.initialHistory)
			if initial.ReviewState != tc.initialState || initial.PendingReviewCount != tc.initialRequests {
				t.Fatalf("initial state=%q requests=%d, want %q/%d",
					initial.ReviewState, initial.PendingReviewCount, tc.initialState, tc.initialRequests)
			}

			newer := put(2, intPtr(tc.newerRequests), "")
			if newer.ReviewState != tc.initialState || newer.PendingReviewCount != tc.newerRequests {
				t.Fatalf("count-only update changed review state or request count: got %q/%d, want %q/%d",
					newer.ReviewState, newer.PendingReviewCount, tc.initialState, tc.newerRequests)
			}
			late := put(1, intPtr(tc.lateRequests), "DISMISSED")
			if late.ReviewState != tc.wantReviewState || late.PendingReviewCount != tc.wantRequestCount {
				t.Fatalf("accepted history and request evidence = %q/%d, want %q/%d",
					late.ReviewState, late.PendingReviewCount, tc.wantReviewState, tc.wantRequestCount)
			}
			if late.InboxEvidence == nil || late.InboxEvidence.ReviewHistory == nil ||
				late.InboxEvidence.ReviewHistory.ObservedAt != at.Add(time.Minute) ||
				late.InboxEvidence.ReviewHistory.ReviewState != "" {
				t.Fatal("complete late dismissed history was not persisted")
			}
			if late.InboxEvidence.Reviews == nil || late.InboxEvidence.Reviews.RequestedReviewCount == nil ||
				*late.InboxEvidence.Reviews.RequestedReviewCount != tc.wantRequestCount ||
				late.InboxEvidence.Reviews.ObservedAt != at.Add(2*time.Minute) {
				t.Fatal("stale request count replaced newer request evidence")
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
