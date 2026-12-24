package github

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestSyncTaskPRReviewEvidenceUsesIndependentFreshness(t *testing.T) {
	service, store, _ := setupSyncTest(t)
	ctx := context.Background()
	row := reviewEvidenceTaskPR("stale-review-evidence")
	row.ReviewState = computedReviewStateChangesRequested
	row.ReviewCount = 1
	row.PendingReviewCount = 2
	row.UnresolvedReviewThreads = 1
	if err := store.CreateTaskPR(ctx, row); err != nil {
		t.Fatal(err)
	}

	at := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	if err := service.SyncTaskPR(ctx, row.TaskID, reviewEvidenceStatus(at, intPtr(2), true, computedReviewStateChangesRequested, 1, 1, true)); err != nil {
		t.Fatal(err)
	}
	stale := reviewEvidenceStatus(at.Add(-time.Minute), intPtr(0), false, "", 0, 0, true)
	if err := service.SyncTaskPR(ctx, row.TaskID, stale); err != nil {
		t.Fatal(err)
	}
	stored, err := store.GetTaskPR(ctx, row.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.UnresolvedReviewThreads != 1 || stored.PendingReviewCount != 2 || stored.ReviewState != computedReviewStateChangesRequested {
		t.Fatalf("older partial observation replaced newer evidence: threads=%d pending=%d review=%q",
			stored.UnresolvedReviewThreads, stored.PendingReviewCount, stored.ReviewState)
	}

	complete := reviewEvidenceStatus(at.Add(time.Minute), intPtr(0), true, "", 0, 0, true)
	if err := service.SyncTaskPR(ctx, row.TaskID, complete); err != nil {
		t.Fatal(err)
	}
	stored, err = store.GetTaskPR(ctx, row.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.UnresolvedReviewThreads != 0 || stored.PendingReviewCount != 0 || stored.ReviewState != "" || stored.ReviewCount != 0 {
		t.Fatalf("newer complete zero did not clear review evidence: threads=%d pending=%d review=%q approvals=%d",
			stored.UnresolvedReviewThreads, stored.PendingReviewCount, stored.ReviewState, stored.ReviewCount)
	}
}

func TestSyncTaskPRReviewEvidenceDoesNotCarryAcrossHead(t *testing.T) {
	service, store, _ := setupSyncTest(t)
	ctx := context.Background()
	row := reviewEvidenceTaskPR("review-evidence-new-head")
	row.HeadSHA = "old-head"
	row.ReviewState = computedReviewStateChangesRequested
	row.ReviewCount = 1
	row.PendingReviewCount = 2
	at := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	row.InboxEvidence = &InboxEvidence{
		IdentityObservedAt: at,
		Reviews: &InboxEvidenceGroup{
			HeadSHA: "old-head", ObservedAt: at, RequestedReviewCount: intPtr(2),
		},
		ReviewHistory: &InboxEvidenceGroup{
			HeadSHA: "old-head", ObservedAt: at, ReviewState: computedReviewStateChangesRequested, ReviewCount: intPtr(1),
		},
	}
	if err := store.CreateTaskPR(ctx, row); err != nil {
		t.Fatal(err)
	}

	status := &PRStatus{
		PR:          &PR{Number: 42, State: prStateOpen, RepoOwner: "acme", RepoName: "widget", HeadSHA: "new-head", BaseBranch: "main", ObservedAt: at.Add(time.Minute)},
		ChecksState: checkStatusSuccess, MergeableState: "clean",
	}
	if err := service.SyncTaskPR(ctx, row.TaskID, status); err != nil {
		t.Fatal(err)
	}
	stored, err := store.GetTaskPR(ctx, row.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.HeadSHA != "new-head" || stored.ReviewState != "" || stored.ReviewCount != 0 || stored.PendingReviewCount != 0 {
		t.Fatalf("old-head review facts survived new head: head=%q review=%q approvals=%d requests=%d",
			stored.HeadSHA, stored.ReviewState, stored.ReviewCount, stored.PendingReviewCount)
	}
	if stored.InboxEvidence == nil || stored.InboxEvidence.Reviews != nil || stored.InboxEvidence.ReviewHistory != nil {
		t.Fatalf("old-head evidence survived new head: %#v", stored.InboxEvidence)
	}
}

func TestSyncTaskPRRequestZeroDoesNotClearUnknownReviewHistory(t *testing.T) {
	service, store, _ := setupSyncTest(t)
	ctx := context.Background()
	row := reviewEvidenceTaskPR("unknown-review-history")
	row.ReviewState = computedReviewStateChangesRequested
	row.ReviewCount = 1
	row.PendingReviewCount = 2
	if err := store.CreateTaskPR(ctx, row); err != nil {
		t.Fatal(err)
	}

	at := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	partial := reviewEvidenceStatus(at, intPtr(0), false, "", 0, 0, false)
	if err := service.SyncTaskPR(ctx, row.TaskID, partial); err != nil {
		t.Fatal(err)
	}
	stored, err := store.GetTaskPR(ctx, row.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.PendingReviewCount != 0 || stored.ReviewState != computedReviewStateChangesRequested || stored.ReviewCount != 1 {
		t.Fatalf("request count replaced unknown review history: pending=%d review=%q approvals=%d",
			stored.PendingReviewCount, stored.ReviewState, stored.ReviewCount)
	}

	complete := reviewEvidenceStatus(at.Add(time.Minute), intPtr(0), true, "", 0, 0, false)
	if err := service.SyncTaskPR(ctx, row.TaskID, complete); err != nil {
		t.Fatal(err)
	}
	stored, err = store.GetTaskPR(ctx, row.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.PendingReviewCount != 0 || stored.ReviewState != "" || stored.ReviewCount != 0 {
		t.Fatalf("complete review removal did not clear review history: pending=%d review=%q approvals=%d",
			stored.PendingReviewCount, stored.ReviewState, stored.ReviewCount)
	}
}

func TestSyncTaskPRRequestZeroClearsOnlyDerivedPendingState(t *testing.T) {
	service, store, _ := setupSyncTest(t)
	ctx := context.Background()
	row := reviewEvidenceTaskPR("derived-pending-review")
	row.ReviewState = computedReviewStatePending
	row.PendingReviewCount = 2
	if err := store.CreateTaskPR(ctx, row); err != nil {
		t.Fatal(err)
	}

	status := reviewEvidenceStatus(time.Now().UTC(), intPtr(0), false, "", 0, 0, false)
	if err := service.SyncTaskPR(ctx, row.TaskID, status); err != nil {
		t.Fatal(err)
	}
	stored, err := store.GetTaskPR(ctx, row.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.PendingReviewCount != 0 || stored.ReviewState != "" {
		t.Fatalf("explicit request removal retained derived pending state: pending=%d review=%q",
			stored.PendingReviewCount, stored.ReviewState)
	}
}

func TestPRStatusFromTaskPRSnapshotPreservesUnobservedReviewFacts(t *testing.T) {
	service, store, _ := setupSyncTest(t)
	ctx := context.Background()
	row := reviewEvidenceTaskPR("sibling-review-facts")
	row.ReviewState = computedReviewStateChangesRequested
	row.ReviewCount = 1
	row.PendingReviewCount = 2
	row.UnresolvedReviewThreads = 1
	if err := store.CreateTaskPR(ctx, row); err != nil {
		t.Fatal(err)
	}

	snapshot := reviewEvidenceTaskPR("representative-without-evidence")
	status := prStatusFromTaskPRSnapshot(ctx, snapshot)
	if err := service.SyncTaskPR(ctx, row.TaskID, status); err != nil {
		t.Fatal(err)
	}
	stored, err := store.GetTaskPR(ctx, row.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.PendingReviewCount != 2 || stored.ReviewState != computedReviewStateChangesRequested || stored.ReviewCount != 1 || stored.UnresolvedReviewThreads != 1 {
		t.Fatalf("fallback fabricated review evidence: pending=%d review=%q approvals=%d threads=%d",
			stored.PendingReviewCount, stored.ReviewState, stored.ReviewCount, stored.UnresolvedReviewThreads)
	}
}

func TestPRStatusFromTaskPRSnapshotCarriesReviewEvidenceFreshness(t *testing.T) {
	service, store, _ := setupSyncTest(t)
	ctx := context.Background()
	row := reviewEvidenceTaskPR("sibling-review-freshness")
	row.ReviewState = computedReviewStateChangesRequested
	row.ReviewCount = 1
	row.PendingReviewCount = 2
	row.UnresolvedReviewThreads = 1
	if err := store.CreateTaskPR(ctx, row); err != nil {
		t.Fatal(err)
	}

	at := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	initial := reviewEvidenceStatus(at.Add(time.Minute), intPtr(2), true, computedReviewStateChangesRequested, 1, 1, true)
	if err := service.SyncTaskPR(ctx, row.TaskID, initial); err != nil {
		t.Fatal(err)
	}
	stale := reviewEvidenceSnapshotAt(at, 0, "", 0, 0)
	if err := service.SyncTaskPR(ctx, row.TaskID, prStatusFromTaskPRSnapshot(ctx, stale)); err != nil {
		t.Fatal(err)
	}
	stored, err := store.GetTaskPR(ctx, row.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.PendingReviewCount != 2 || stored.ReviewState != computedReviewStateChangesRequested || stored.ReviewCount != 1 || stored.UnresolvedReviewThreads != 1 {
		t.Fatalf("older fallback evidence replaced a newer sibling observation: pending=%d review=%q approvals=%d threads=%d",
			stored.PendingReviewCount, stored.ReviewState, stored.ReviewCount, stored.UnresolvedReviewThreads)
	}

	fresh := reviewEvidenceSnapshotAt(at.Add(2*time.Minute), 0, "", 0, 0)
	if err = service.SyncTaskPR(ctx, row.TaskID, prStatusFromTaskPRSnapshot(ctx, fresh)); err != nil {
		t.Fatal(err)
	}
	stored, err = store.GetTaskPR(ctx, row.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.PendingReviewCount != 0 || stored.ReviewState != "" || stored.ReviewCount != 0 || stored.UnresolvedReviewThreads != 0 {
		t.Fatalf("newer fallback zero did not clear known evidence: pending=%d review=%q approvals=%d threads=%d",
			stored.PendingReviewCount, stored.ReviewState, stored.ReviewCount, stored.UnresolvedReviewThreads)
	}
}

func TestReviewRequestReadersTreatNullAsUnknownAndEmptyAsZero(t *testing.T) {
	cases := []struct {
		name string
		read func() (*PR, error)
		want *int
	}{
		{
			name: "gh omitted",
			read: func() (*PR, error) {
				var raw ghPR
				if err := json.Unmarshal([]byte(`{"number":42,"state":"OPEN","headRefOid":"head"}`), &raw); err != nil {
					return nil, err
				}
				return convertGHPR(&raw, "acme", "widget"), nil
			},
		},
		{
			name: "gh null",
			read: func() (*PR, error) {
				var raw ghPR
				if err := json.Unmarshal([]byte(`{"number":42,"state":"OPEN","headRefOid":"head","reviewRequests":null}`), &raw); err != nil {
					return nil, err
				}
				return convertGHPR(&raw, "acme", "widget"), nil
			},
		},
		{
			name: "gh empty",
			read: func() (*PR, error) {
				var raw ghPR
				if err := json.Unmarshal([]byte(`{"number":42,"state":"OPEN","headRefOid":"head","reviewRequests":[]}`), &raw); err != nil {
					return nil, err
				}
				return convertGHPR(&raw, "acme", "widget"), nil
			},
			want: intPtr(0),
		},
		{
			name: "PAT omitted users",
			read: func() (*PR, error) {
				var raw patPR
				data := `{"number":42,"state":"open","head":{"sha":"head"},"requested_teams":[]}`
				if err := json.Unmarshal([]byte(data), &raw); err != nil {
					return nil, err
				}
				return convertPatPR(&raw, "acme", "widget"), nil
			},
		},
		{
			name: "PAT omitted teams",
			read: func() (*PR, error) {
				var raw patPR
				data := `{"number":42,"state":"open","head":{"sha":"head"},"requested_reviewers":[]}`
				if err := json.Unmarshal([]byte(data), &raw); err != nil {
					return nil, err
				}
				return convertPatPR(&raw, "acme", "widget"), nil
			},
		},
		{
			name: "PAT null users",
			read: func() (*PR, error) {
				var raw patPR
				data := `{"number":42,"state":"open","head":{"sha":"head"},"requested_reviewers":null,"requested_teams":[]}`
				if err := json.Unmarshal([]byte(data), &raw); err != nil {
					return nil, err
				}
				return convertPatPR(&raw, "acme", "widget"), nil
			},
		},
		{
			name: "PAT null teams",
			read: func() (*PR, error) {
				var raw patPR
				data := `{"number":42,"state":"open","head":{"sha":"head"},"requested_reviewers":[],"requested_teams":null}`
				if err := json.Unmarshal([]byte(data), &raw); err != nil {
					return nil, err
				}
				return convertPatPR(&raw, "acme", "widget"), nil
			},
		},
		{
			name: "PAT explicit empty",
			read: func() (*PR, error) {
				var raw patPR
				data := `{"number":42,"state":"open","head":{"sha":"head"},"requested_reviewers":[],"requested_teams":[]}`
				if err := json.Unmarshal([]byte(data), &raw); err != nil {
					return nil, err
				}
				return convertPatPR(&raw, "acme", "widget"), nil
			},
			want: intPtr(0),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pr, err := tc.read()
			if err != nil {
				t.Fatal(err)
			}
			if (pr.RequestedReviewCount == nil) != (tc.want == nil) {
				t.Fatalf("requested-review presence = %v, want %v", pr.RequestedReviewCount, tc.want)
			}
			if tc.want != nil && *pr.RequestedReviewCount != *tc.want {
				t.Fatalf("requested-review count = %d, want %d", *pr.RequestedReviewCount, *tc.want)
			}
			service, store, _ := setupSyncTest(t)
			ctx := context.Background()
			row := reviewEvidenceTaskPR("request-reader-" + strings.ReplaceAll(tc.name, " ", "-"))
			row.ReviewState = computedReviewStateChangesRequested
			row.ReviewCount = 1
			row.PendingReviewCount = 2
			if err := store.CreateTaskPR(ctx, row); err != nil {
				t.Fatal(err)
			}
			if err = service.SyncTaskPR(ctx, row.TaskID, &PRStatus{PR: pr}); err != nil {
				t.Fatal(err)
			}
			stored, err := store.GetTaskPR(ctx, row.TaskID)
			if err != nil {
				t.Fatal(err)
			}
			wantPending := 2
			if tc.want != nil {
				wantPending = *tc.want
			}
			if stored.PendingReviewCount != wantPending || stored.ReviewState != computedReviewStateChangesRequested || stored.ReviewCount != 1 {
				t.Fatalf("request sync changed independent evidence: pending=%d review=%q approvals=%d; want pending=%d",
					stored.PendingReviewCount, stored.ReviewState, stored.ReviewCount, wantPending)
			}
		})
	}
}

func TestBatchedGraphQLPartialReviewHistoryPreservesChangesRequested(t *testing.T) {
	service, store, _ := setupSyncTest(t)
	ctx := context.Background()
	row := reviewEvidenceTaskPR("partial-graphql-history")
	row.ReviewState = computedReviewStateChangesRequested
	row.ReviewCount = 1
	row.PendingReviewCount = 2
	if err := store.CreateTaskPR(ctx, row); err != nil {
		t.Fatal(err)
	}

	var partialRaw batchedPRResult
	partialJSON := `{"state":"OPEN","headRefOid":"head","baseRefName":"main","baseRefOid":"base","reviewDecision":"REVIEW_REQUIRED","reviewRequests":{"totalCount":0},"reviews":null}`
	if err := json.Unmarshal([]byte(partialJSON), &partialRaw); err != nil {
		t.Fatal(err)
	}
	partial := convertBatchedPRResult(&partialRaw, "acme", "widget", 42)
	if partial.ReviewCountsPopulated {
		t.Fatal("null GraphQL review history was marked populated")
	}
	if err := service.SyncTaskPR(ctx, row.TaskID, partial); err != nil {
		t.Fatal(err)
	}
	stored, err := store.GetTaskPR(ctx, row.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.ReviewState != computedReviewStateChangesRequested || stored.ReviewCount != 1 || stored.PendingReviewCount != 0 {
		t.Fatalf("partial GraphQL history erased independent state: review=%q approvals=%d pending=%d",
			stored.ReviewState, stored.ReviewCount, stored.PendingReviewCount)
	}
	if stored.InboxEvidence == nil || stored.InboxEvidence.ReviewPolicy == nil || stored.InboxEvidence.ReviewPolicy.ReviewDecision == nil || *stored.InboxEvidence.ReviewPolicy.ReviewDecision != inboxReviewRequired {
		t.Fatal("observed review decision was lost with partial review history")
	}

	partialRaw = batchedPRResult{}
	completeJSON := `{"state":"OPEN","headRefOid":"head","baseRefName":"main","baseRefOid":"base","reviewDecision":null,"reviewRequests":{"totalCount":0},"reviews":{"totalCount":0,"nodes":[],"pageInfo":{"hasPreviousPage":false,"startCursor":null}}}`
	if err = json.Unmarshal([]byte(completeJSON), &partialRaw); err != nil {
		t.Fatal(err)
	}
	partialRaw.observedAt = time.Now().UTC().Add(time.Minute)
	complete := convertBatchedPRResult(&partialRaw, "acme", "widget", 42)
	if !complete.ReviewCountsPopulated {
		t.Fatal("complete empty GraphQL review history was not marked populated")
	}
	if err = service.SyncTaskPR(ctx, row.TaskID, complete); err != nil {
		t.Fatal(err)
	}
	stored, err = store.GetTaskPR(ctx, row.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.ReviewState != "" || stored.ReviewCount != 0 || stored.PendingReviewCount != 0 {
		t.Fatalf("complete empty review history did not clear blocker: review=%q approvals=%d pending=%d",
			stored.ReviewState, stored.ReviewCount, stored.PendingReviewCount)
	}
}

func TestGraphQLReviewHistoryRequiresCompleteConnection(t *testing.T) {
	cases := []struct {
		name string
		json string
		want bool
	}{
		{name: "omitted", json: `{}`},
		{name: "null", json: `{"reviews":null}`},
		{name: "nodes omitted", json: `{"reviews":{"totalCount":0,"pageInfo":{"hasPreviousPage":false}}}`},
		{name: "nodes null", json: `{"reviews":{"totalCount":0,"nodes":null,"pageInfo":{"hasPreviousPage":false}}}`},
		{name: "missing count", json: `{"reviews":{"nodes":[],"pageInfo":{"hasPreviousPage":false}}}`},
		{name: "count mismatch", json: `{"reviews":{"totalCount":1,"nodes":[],"pageInfo":{"hasPreviousPage":false}}}`},
		{name: "truncated", json: `{"reviews":{"totalCount":1,"nodes":[],"pageInfo":{"hasPreviousPage":true}}}`},
		{name: "complete empty", json: `{"reviews":{"totalCount":0,"nodes":[],"pageInfo":{"hasPreviousPage":false}}}`, want: true},
		{name: "complete populated", json: `{"reviews":{"totalCount":1,"nodes":[{"state":"CHANGES_REQUESTED"}],"pageInfo":{"hasPreviousPage":false}}}`, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var raw batchedPRResult
			if err := json.Unmarshal([]byte(tc.json), &raw); err != nil {
				t.Fatal(err)
			}
			if raw.reviewHistoryPopulated != tc.want {
				t.Fatalf("review history populated = %v, want %v", raw.reviewHistoryPopulated, tc.want)
			}
		})
	}
}

// @covers AC-INTEGRATIONS-GITHUB-PR-REVIEW-CONSISTENCY-001.2
func TestTaskPRPartialPATRequestCountDoesNotReduceStoredTotal(t *testing.T) {
	cases := []struct {
		name             string
		baselineFields   string
		seedBaseline     bool
		partialFields    string
		wantInitial      int
		wantAfterPartial int
	}{
		{
			name:             "missing teams preserve stored total",
			baselineFields:   `"requested_reviewers":[{"login":"alice"}],"requested_teams":[{"slug":"dev"}]`,
			seedBaseline:     true,
			partialFields:    `"requested_reviewers":[{"login":"alice"}],"requested_teams":null`,
			wantInitial:      2,
			wantAfterPartial: 2,
		},
		{
			name:             "missing users preserve stored total",
			baselineFields:   `"requested_reviewers":[{"login":"alice"}],"requested_teams":[{"slug":"dev"}]`,
			seedBaseline:     true,
			partialFields:    `"requested_reviewers":null,"requested_teams":[{"slug":"dev"}]`,
			wantInitial:      2,
			wantAfterPartial: 2,
		},
		{
			name:             "partial positive raises missing count",
			partialFields:    `"requested_reviewers":[{"login":"alice"}],"requested_teams":null`,
			wantInitial:      0,
			wantAfterPartial: 1,
		},
		{
			name:             "partial positive raises explicit zero",
			baselineFields:   `"requested_reviewers":[],"requested_teams":[]`,
			seedBaseline:     true,
			partialFields:    `"requested_reviewers":null,"requested_teams":[{"slug":"dev"}]`,
			wantInitial:      0,
			wantAfterPartial: 1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service, store, _ := setupSyncTest(t)
			ctx := context.Background()
			row := reviewEvidenceTaskPR("partial-pat-" + strings.ReplaceAll(tc.name, " ", "-"))
			if err := store.CreateTaskPR(ctx, row); err != nil {
				t.Fatal(err)
			}

			decodeStatus := func(at time.Time, requestFields string) *PRStatus {
				payload := `{"number":42,"state":"open","head":{"ref":"feature","sha":"head"},"base":{"ref":"main","sha":"base"}`
				if requestFields != "" {
					payload += "," + requestFields
				}
				payload += "}"
				var raw patPR
				if err := json.Unmarshal([]byte(payload), &raw); err != nil {
					t.Fatal(err)
				}
				pr := convertPatPR(&raw, "acme", "widget")
				pr.ObservedAt = at
				return &PRStatus{PR: pr}
			}

			at := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
			if tc.seedBaseline {
				full := decodeStatus(at, tc.baselineFields)
				if !full.PR.countComplete {
					t.Fatalf("complete PAT baseline lost its request-count completeness: %#v", full.PR)
				}
				if err := service.SyncTaskPR(ctx, row.TaskID, full); err != nil {
					t.Fatal(err)
				}
				stored, err := store.GetTaskPR(ctx, row.TaskID)
				if err != nil {
					t.Fatal(err)
				}
				if stored.PendingReviewCount != tc.wantInitial {
					t.Fatalf("complete PAT baseline count = %d, want %d", stored.PendingReviewCount, tc.wantInitial)
				}
			}
			partial := decodeStatus(at.Add(time.Minute), tc.partialFields)
			if partial.PR.countComplete {
				t.Fatalf("partial PAT count lost its lower-bound marker: %#v", partial.PR)
			}
			if err := service.SyncTaskPR(ctx, row.TaskID, partial); err != nil {
				t.Fatal(err)
			}
			stored, err := store.GetTaskPR(ctx, row.TaskID)
			if err != nil {
				t.Fatal(err)
			}
			if stored.PendingReviewCount != tc.wantAfterPartial {
				t.Fatalf("partial PAT request count = %d, want %d", stored.PendingReviewCount, tc.wantAfterPartial)
			}
			if group := taskPRInboxReviews(stored); group == nil || group.RequestedReviewCount == nil ||
				*group.RequestedReviewCount != tc.wantAfterPartial || !group.RequestCountPartial {
				t.Fatalf("partial PAT count was not persisted as a lower bound: %#v", group)
			}
			fallback := prStatusFromTaskPRSnapshot(ctx, stored)
			if fallback.PR.RequestedReviewCount == nil || *fallback.PR.RequestedReviewCount != tc.wantAfterPartial ||
				fallback.PR.countComplete {
				t.Fatalf("partial PAT lower bound was lost in fallback: %#v", fallback.PR)
			}

			zero := decodeStatus(at.Add(2*time.Minute), `"requested_reviewers":[],"requested_teams":[]`)
			if err = service.SyncTaskPR(ctx, row.TaskID, zero); err != nil {
				t.Fatal(err)
			}
			stored, err = store.GetTaskPR(ctx, row.TaskID)
			if err != nil {
				t.Fatal(err)
			}
			if stored.PendingReviewCount != 0 {
				t.Fatalf("complete PAT zero left %d pending requests", stored.PendingReviewCount)
			}
			if group := taskPRInboxReviews(stored); group == nil || group.RequestedReviewCount == nil ||
				*group.RequestedReviewCount != 0 || group.RequestCountPartial {
				t.Fatalf("complete PAT zero did not replace the lower bound: %#v", group)
			}
		})
	}

	t.Run("unmarked positive count is retained as a lower bound", func(t *testing.T) {
		service, store, _ := setupSyncTest(t)
		ctx := context.Background()
		row := reviewEvidenceTaskPR("unmarked-partial-pat")
		if err := store.CreateTaskPR(ctx, row); err != nil {
			t.Fatal(err)
		}
		at := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
		for i, requested := range []int{2, 1, 0} {
			status := reviewEvidenceStatus(at.Add(time.Duration(i)*time.Minute), intPtr(requested), false, "", 0, 0, false)
			if err := service.SyncTaskPR(ctx, row.TaskID, status); err != nil {
				t.Fatal(err)
			}
			stored, err := store.GetTaskPR(ctx, row.TaskID)
			if err != nil {
				t.Fatal(err)
			}
			want := 2
			if requested == 0 {
				want = 0
			}
			if stored.PendingReviewCount != want {
				t.Fatalf("unmarked request count %d persisted as %d, want %d", requested, stored.PendingReviewCount, want)
			}
			if requested == 1 {
				group := taskPRInboxReviews(stored)
				if group == nil || !group.RequestCountPartial {
					t.Fatalf("unmarked positive count was not stored as a lower bound: %#v", group)
				}
			}
		}
	})
}

func reviewEvidenceTaskPR(taskID string) *TaskPR {
	return &TaskPR{
		TaskID: taskID, Owner: "acme", Repo: "widget", PRNumber: 42,
		PRURL: "https://github.com/acme/widget/pull/42", State: prStateOpen,
		HeadSHA: "head", BaseBranch: "main", ChecksState: checkStatusSuccess, MergeableState: "clean",
		RequiredReviews: intPtr(1),
	}
}

func reviewEvidenceStatus(at time.Time, requested *int, historyPopulated bool, reviewState string, reviewCount, threads int, threadsPopulated bool) *PRStatus {
	pending := 0
	if requested != nil {
		pending = *requested
	}
	return &PRStatus{
		PR: &PR{
			Number: 42, State: prStateOpen, RepoOwner: "acme", RepoName: "widget",
			HeadSHA: "head", BaseBranch: "main", RequestedReviewCount: requested, ObservedAt: at,
		},
		ObservedAt: at, ReviewState: reviewState, ReviewCount: reviewCount,
		ReviewCountsPopulated: historyPopulated, PendingReviewCount: pending,
		ChecksState: checkStatusSuccess, MergeableState: "clean",
		UnresolvedReviewThreads: threads, UnresolvedReviewThreadsPopulated: threadsPopulated,
	}
}

func reviewEvidenceSnapshotAt(at time.Time, requested int, reviewState string, reviewCount, threads int) *TaskPR {
	return &TaskPR{
		TaskID: "review-evidence-snapshot", Owner: "acme", Repo: "widget", PRNumber: 42,
		PRURL: "https://github.com/acme/widget/pull/42", State: prStateOpen,
		HeadSHA: "head", BaseBranch: "main", PendingReviewCount: requested,
		ReviewState: reviewState, ReviewCount: reviewCount, UnresolvedReviewThreads: threads,
		InboxEvidence: &InboxEvidence{
			IdentityObservedAt: at,
			Reviews: &InboxEvidenceGroup{
				HeadSHA: "head", ObservedAt: at, RequestedReviewCount: intPtr(requested),
			},
			ReviewHistory: &InboxEvidenceGroup{
				HeadSHA: "head", ObservedAt: at, ReviewState: reviewState, ReviewCount: intPtr(reviewCount),
			},
			Threads: &InboxEvidenceGroup{
				HeadSHA: "head", ObservedAt: at, UnresolvedReviewThreads: intPtr(threads),
			},
		},
	}
}
