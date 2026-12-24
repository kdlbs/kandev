package github

import (
	"context"
	"testing"
	"time"
)

// @covers AC-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001.2
func TestTaskPRReviewRequestsAreAcceptedOnHeadTransition(t *testing.T) {
	cases := []struct {
		name             string
		requested        *int
		countComplete    bool
		wantPending      int
		wantReviewState  string
		wantEvidence     bool
		wantCountPartial bool
	}{
		{
			name:      "complete positive count",
			requested: intPtr(2), countComplete: true, wantPending: 2,
			wantReviewState: computedReviewStatePending, wantEvidence: true,
		},
		{
			name:      "complete zero count",
			requested: intPtr(0), countComplete: true, wantEvidence: true,
		},
		{
			name:      "partial positive count",
			requested: intPtr(1), wantPending: 1,
			wantReviewState: computedReviewStatePending, wantEvidence: true, wantCountPartial: true,
		},
		{name: "missing count"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service, store, _ := setupSyncTest(t)
			ctx := context.Background()
			at := time.Date(2026, time.December, 21, 12, 0, 0, 0, time.UTC)
			row := reviewEvidenceTaskPR("review-transition-" + tc.name)
			row.HeadSHA = "old-head"
			row.ReviewState = computedReviewStateChangesRequested
			row.ReviewCount = 1
			row.PendingReviewCount = 2
			row.InboxEvidence = &InboxEvidence{
				IdentityObservedAt: at,
				Reviews: &InboxEvidenceGroup{
					HeadSHA: "old-head", ObservedAt: at, RequestedReviewCount: intPtr(2),
				},
				ReviewHistory: &InboxEvidenceGroup{
					HeadSHA: "old-head", ObservedAt: at,
					ReviewState: computedReviewStateChangesRequested, ReviewCount: intPtr(1),
				},
			}
			if err := store.CreateTaskPR(ctx, row); err != nil {
				t.Fatal(err)
			}

			status := reviewEvidenceStatus(at.Add(time.Minute), tc.requested, false, "", 0, 0, false)
			status.PR.HeadSHA = "new-head"
			status.PR.countComplete = tc.countComplete
			if err := service.SyncTaskPR(ctx, row.TaskID, status); err != nil {
				t.Fatal(err)
			}
			stored, err := store.GetTaskPR(ctx, row.TaskID)
			if err != nil {
				t.Fatal(err)
			}
			if stored.HeadSHA != "new-head" || stored.PendingReviewCount != tc.wantPending || stored.ReviewState != tc.wantReviewState {
				t.Fatalf("new-head request state = head %q, pending %d, review %q; want new-head, %d, %q",
					stored.HeadSHA, stored.PendingReviewCount, stored.ReviewState, tc.wantPending, tc.wantReviewState)
			}
			group := taskPRInboxReviews(stored)
			if !tc.wantEvidence {
				if group != nil {
					t.Fatalf("missing request count created new-head evidence: %#v", group)
				}
				return
			}
			if group == nil || group.HeadSHA != "new-head" || group.RequestedReviewCount == nil ||
				*group.RequestedReviewCount != tc.wantPending || group.RequestCountPartial != tc.wantCountPartial {
				t.Fatalf("new-head request evidence = %#v; want count %d partial=%t",
					group, tc.wantPending, tc.wantCountPartial)
			}
		})
	}
}

// @covers AC-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001.2
func TestTaskPRLockedMergeFollowsWinningReviewRequestEvidence(t *testing.T) {
	t.Run("stale partial snapshot cannot restore a complete zero", func(t *testing.T) {
		service, store, _ := setupSyncTest(t)
		ctx := context.Background()
		at := time.Date(2026, time.December, 21, 12, 0, 0, 0, time.UTC)
		row := reviewEvidenceTaskPR("stale-partial-review-write")
		if err := store.CreateTaskPR(ctx, row); err != nil {
			t.Fatal(err)
		}

		partial := reviewEvidenceStatus(at, intPtr(2), false, "", 0, 0, false)
		if err := service.SyncTaskPR(ctx, row.TaskID, partial); err != nil {
			t.Fatal(err)
		}
		stale, err := store.GetTaskPR(ctx, row.TaskID)
		if err != nil {
			t.Fatal(err)
		}

		completeZero := reviewEvidenceStatus(at.Add(time.Minute), intPtr(0), false, "", 0, 0, false)
		completeZero.PR.countComplete = true
		if err = service.SyncTaskPR(ctx, row.TaskID, completeZero); err != nil {
			t.Fatal(err)
		}
		if err = store.UpdateTaskPR(ctx, stale); err != nil {
			t.Fatal(err)
		}

		stored, err := store.GetTaskPR(ctx, row.TaskID)
		if err != nil {
			t.Fatal(err)
		}
		assertTaskPRRequestEvidence(t, stored, 0, "", false)
	})

	t.Run("newer partial evidence can raise a complete zero", func(t *testing.T) {
		service, store, _ := setupSyncTest(t)
		ctx := context.Background()
		at := time.Date(2026, time.December, 21, 12, 0, 0, 0, time.UTC)
		row := reviewEvidenceTaskPR("newer-partial-review-write")
		if err := store.CreateTaskPR(ctx, row); err != nil {
			t.Fatal(err)
		}
		for i, requested := range []int{2, 0, 1} {
			status := reviewEvidenceStatus(at.Add(time.Duration(i)*time.Minute), intPtr(requested), false, "", 0, 0, false)
			if requested == 0 {
				status.PR.countComplete = true
			}
			if err := service.SyncTaskPR(ctx, row.TaskID, status); err != nil {
				t.Fatal(err)
			}
		}
		stored, err := store.GetTaskPR(ctx, row.TaskID)
		if err != nil {
			t.Fatal(err)
		}
		assertTaskPRRequestEvidence(t, stored, 1, computedReviewStatePending, true)
	})
}

func assertTaskPRRequestEvidence(t *testing.T, stored *TaskPR, wantCount int, wantState string, wantPartial bool) {
	t.Helper()
	group := taskPRInboxReviews(stored)
	if stored.PendingReviewCount != wantCount || stored.ReviewState != wantState {
		t.Fatalf("stored request state = pending %d, review %q; want %d, %q",
			stored.PendingReviewCount, stored.ReviewState, wantCount, wantState)
	}
	if group == nil || group.RequestedReviewCount == nil || *group.RequestedReviewCount != wantCount ||
		group.RequestCountPartial != wantPartial {
		t.Fatalf("stored request evidence = %#v; want count %d partial=%t", group, wantCount, wantPartial)
	}
}
