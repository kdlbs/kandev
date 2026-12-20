package github

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"testing/synctest"
	"time"
)

// @covers AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.9
func TestInboxEvidenceUpgradeReplay(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if _, err := store.db.Exec(`INSERT INTO workspaces (id) VALUES ('legacy-workspace'); INSERT INTO tasks (id,workspace_id) VALUES ('legacy-evidence-task','legacy-workspace')`); err != nil {
		t.Fatal(err)
	}
	row := &TaskPR{WorkspaceID: "legacy-workspace", TaskID: "legacy-evidence-task", Owner: "acme", Repo: "widget", PRNumber: 9, State: "open", HeadSHA: "h", CreatedAt: time.Now().UTC()}
	if err := store.CreateTaskPR(ctx, row); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`ALTER TABLE github_task_prs DROP COLUMN inbox_evidence`); err != nil {
		t.Fatal(err)
	}
	if err := store.initSchema(false); err != nil {
		t.Fatal(err)
	}
	got, err := store.GetTaskPRByID(ctx, row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.InboxEvidence != nil {
		t.Fatalf("legacy row fabricated observations: %#v", got.InboxEvidence)
	}
	at := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	got.InboxEvidence = &InboxEvidence{IdentityObservedAt: at, Reviews: &InboxEvidenceGroup{HeadSHA: "h", ObservedAt: at, RequestedReviewCount: intPtr(1)}}
	if err = store.UpdateTaskPR(ctx, got); err != nil {
		t.Fatal(err)
	}
	if err = store.initSchema(false); err != nil {
		t.Fatal(err)
	}
	got, err = store.GetTaskPRByID(ctx, row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.InboxEvidence == nil || got.InboxEvidence.Reviews == nil || !got.InboxEvidence.Reviews.ObservedAt.Equal(at) {
		t.Fatalf("replay lost original observation time: %#v", got.InboxEvidence)
	}
}

func TestInboxEvidenceProviderReviewDecision(t *testing.T) {
	for _, tc := range []struct {
		name, payload string
		policy, auto  bool
	}{
		{"missing", `{}`, false, false},
		{"null", `{"reviewDecision":null,"autoMergeRequest":null}`, true, true},
		{"approved", `{"reviewDecision":"APPROVED","autoMergeRequest":{"enabledAt":"2026-12-02T10:00:00Z"}}`, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var raw batchedPRResult
			if err := json.Unmarshal([]byte(tc.payload), &raw); err != nil {
				t.Fatal(err)
			}
			status := convertBatchedPRResult(&raw, "acme", "widget", 1)
			if status.PR.ReviewDecisionObserved != tc.policy || status.PR.AutoMergeObserved != tc.auto {
				t.Fatalf("observed policy/auto = %v/%v", status.PR.ReviewDecisionObserved, status.PR.AutoMergeObserved)
			}
		})
	}
}

func TestHydrateTaskPRInboxEvidenceProjectsCurrentReviewDecision(t *testing.T) {
	required, approved := true, false
	for _, test := range []struct {
		name     string
		decision string
		stale    bool
		want     *bool
	}{
		{name: "required", decision: "REVIEW_REQUIRED", want: &required},
		{name: "approved", decision: "APPROVED", want: &approved},
		{name: "stale", decision: "REVIEW_REQUIRED", stale: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			row := &TaskPR{
				HeadSHA: "head-a",
				InboxEvidenceJSON: fmt.Sprintf(
					`{"review_policy":{"head_sha":"head-a","observed_at":"2026-12-17T10:00:00Z","stale":%t,"review_decision":%q}}`,
					test.stale, test.decision,
				),
			}
			if err := hydrateTaskPRInboxEvidence(row); err != nil {
				t.Fatalf("hydrate evidence: %v", err)
			}
			if !boolPtrEqual(row.ReviewDecisionRequired, test.want) {
				t.Fatalf("review decision requirement = %v, want %v", row.ReviewDecisionRequired, test.want)
			}
		})
	}
}

func TestInboxEvidenceFailureAndRecovery(t *testing.T) {
	at := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	pr := &PR{HeadSHA: "h", BaseBranch: "main", BaseSHA: "b", ObservedAt: at, ReviewDecisionObserved: true, AutoMergeObserved: true}
	decision := "REVIEW_REQUIRED"
	pr.ReviewDecision = &decision
	pr.RequestedReviewCount = intPtr(1)
	status := &PRStatus{PR: pr, ObservedAt: at, ReviewCountsPopulated: true}
	row := &TaskPR{HeadSHA: "h", BaseBranch: "main"}
	row.InboxEvidence = resolveTaskPRInboxEvidence(context.Background(), row, status, "h")
	stale := cloneInboxEvidence(row.InboxEvidence)
	markInboxGroupsStale(stale, "h", "", "", at.Add(time.Minute))
	if !stale.Reviews.Stale || !stale.Reviews.ObservedAt.Equal(at) {
		t.Fatalf("stale facts lost source time: %#v", stale)
	}
	row.InboxEvidence = stale
	pr.RequestedReviewCount = intPtr(0)
	pr.ReviewDecision = nil
	pr.AutoMergeEnabled = false
	next := resolveTaskPRInboxEvidence(context.Background(), row, status, "h")
	if next.Reviews.Stale || next.Reviews.RequestedReviewCount == nil || *next.Reviews.RequestedReviewCount != 0 || next.ReviewPolicy.ReviewDecision != nil || next.AutoMerge.AutoMergeEnabled == nil || *next.AutoMerge.AutoMergeEnabled {
		t.Fatalf("fresh negative did not replace: %#v", next)
	}
	pr.HeadSHA = "new"
	pr.ObservedAt = time.Time{}
	status.ObservedAt = time.Time{}
	next = resolveTaskPRInboxEvidence(context.Background(), row, status, "new")
	if next.Reviews != nil || next.ReviewPolicy != nil || next.AutoMerge != nil {
		t.Fatalf("new head retained facts: %#v", next)
	}
}

// @covers AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.9
func TestInboxEvidenceBaseRetargetAndPartialSnapshot(t *testing.T) {
	at := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	row := &TaskPR{HeadSHA: "h", BaseBranch: "main", InboxEvidence: &InboxEvidence{BaseSHA: "b", IdentityObservedAt: at,
		Reviews:      &InboxEvidenceGroup{HeadSHA: "h", ObservedAt: at, RequestedReviewCount: intPtr(1)},
		ReviewPolicy: &InboxEvidenceGroup{HeadSHA: "h", BaseBranch: "main", BaseSHA: "b", ObservedAt: at},
		Mergeability: &InboxEvidenceGroup{HeadSHA: "h", BaseBranch: "main", BaseSHA: "b", ObservedAt: at, MergeableState: "clean"}}}
	partial := &PRStatus{PR: &PR{HeadSHA: "h", BaseBranch: "other", BaseSHA: "new-base", ObservedAt: at.Add(time.Minute)}}
	got := resolveTaskPRInboxEvidence(context.Background(), row, partial, "h")
	if got.ReviewPolicy != nil || got.Reviews == nil || !got.Reviews.ObservedAt.Equal(at) {
		t.Fatalf("retarget population = %#v", got)
	}
	if got.Mergeability == nil || got.Mergeability.MergeableState != "" {
		t.Fatalf("retarget carried old clean state: %#v", got.Mergeability)
	}
	row.InboxEvidence = got
	row.BaseBranch = "other"
	if !inboxEvidenceRejectsStatus(row, &PRStatus{PR: &PR{HeadSHA: "h", BaseBranch: "main", BaseSHA: "b", ObservedAt: at}}) {
		t.Fatal("old-base result was accepted")
	}
}

func TestInboxEvidenceHeadFence(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	at := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	row := &TaskPR{TaskID: "inbox-task", WorkspaceID: "inbox-workspace", Owner: "acme", Repo: "widget", PRNumber: 4, State: "open", HeadSHA: "h", BaseBranch: "main", CreatedAt: at,
		InboxEvidence: &InboxEvidence{BaseSHA: "b", IdentityObservedAt: at, Reviews: &InboxEvidenceGroup{HeadSHA: "h", ObservedAt: at, RequestedReviewCount: intPtr(1)}}}
	if err := store.CreateTaskPR(ctx, row); err != nil {
		t.Fatal(err)
	}
	old, err := store.GetTaskPRByID(ctx, row.ID)
	if err != nil {
		t.Fatal(err)
	}
	row.HeadSHA = "new"
	row.InboxEvidence = &InboxEvidence{BaseSHA: "b", IdentityObservedAt: at.Add(time.Minute)}
	if err = store.UpdateTaskPR(ctx, row); err != nil {
		t.Fatal(err)
	}
	if err = store.UpdateTaskPR(ctx, old); err != nil {
		t.Fatal(err)
	}
	got, err := store.GetTaskPRByID(ctx, row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.HeadSHA != "new" || got.InboxEvidence.Reviews != nil {
		t.Fatalf("delayed writer restored old head evidence: %#v", got)
	}
	if changed, ok, err := store.MarkTaskPRInboxEvidenceStale(ctx, row.ID, "h", "", "", at.Add(time.Hour)); err != nil || changed != nil || ok {
		t.Fatalf("old head failure write: %#v %v %v", changed, ok, err)
	}
}

func TestInboxEvidenceNativeAutoMerge(t *testing.T) {
	for _, tc := range []struct {
		name, payload     string
		observed, enabled bool
	}{
		{"armed", `{"auto_merge":{}}`, true, true},
		{"disarmed", `{"auto_merge":null}`, true, false},
		{"unknown", `{}`, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var raw patPR
			if err := json.Unmarshal([]byte(tc.payload), &raw); err != nil {
				t.Fatal(err)
			}
			pr := convertPatPR(&raw, "acme", "widget")
			if pr.AutoMergeObserved != tc.observed || pr.AutoMergeEnabled != tc.enabled {
				t.Fatalf("native current observation = %v/%v", pr.AutoMergeObserved, pr.AutoMergeEnabled)
			}
		})
	}
}

func TestInboxEvidenceWriterParity(t *testing.T) {
	for _, path := range []string{"sync", "replace", "restore", "lifecycle"} {
		t.Run(path, func(t *testing.T) {
			service, store, _ := setupSyncTest(t)
			ctx := context.Background()
			at := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
			row := &TaskPR{TaskID: "t1", Owner: "owner", Repo: "repo", PRNumber: 1, State: "open", HeadSHA: "h", BaseBranch: "main", CreatedAt: at}
			if err := store.CreateTaskPR(ctx, row); err != nil {
				t.Fatal(err)
			}
			status := newPRStatus(&PR{Number: 1, RepoOwner: "owner", RepoName: "repo", HeadSHA: "h", BaseBranch: "main", BaseSHA: "b", ObservedAt: at, AutoMergeObserved: true, State: "open"}, nil, nil)
			var err error
			switch path {
			case "sync":
				err = service.SyncTaskPR(ctx, "t1", status)
			case "replace":
				_, err = store.ReplaceTaskPR(ctx, row, status)
			case "restore":
				_, err = store.RestoreTaskPR(ctx, "t1", "", status)
			case "lifecycle":
				err = service.reconcileTaskPRLifecycle(ctx, row, status)
			}
			if err != nil {
				t.Fatal(err)
			}
			got, err := store.GetTaskPRByID(ctx, row.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.InboxEvidence == nil || got.InboxEvidence.AutoMerge == nil || got.InboxEvidence.AutoMerge.AutoMergeEnabled == nil || !got.InboxEvidence.AutoMerge.ObservedAt.Equal(at) {
				t.Fatalf("writer lost current facts/source time: %#v", got.InboxEvidence)
			}
		})
	}
}

func TestInboxEvidenceMergeabilityUnknownRetainsStale(t *testing.T) {
	at := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	row := &TaskPR{HeadSHA: "h", BaseBranch: "main", InboxEvidence: &InboxEvidence{BaseSHA: "b", IdentityObservedAt: at, Mergeability: &InboxEvidenceGroup{HeadSHA: "h", BaseBranch: "main", BaseSHA: "b", ObservedAt: at, MergeableState: "dirty"}}}
	status := &PRStatus{PR: &PR{HeadSHA: "h", BaseBranch: "main", BaseSHA: "b", ObservedAt: at.Add(time.Minute), MergeableState: "unknown"}}
	got := resolveTaskPRInboxEvidence(context.Background(), row, status, "h")
	if got.Mergeability == nil || !got.Mergeability.Stale || got.Mergeability.MergeableState != "dirty" || !got.Mergeability.ObservedAt.Equal(at) {
		t.Fatalf("unknown same-base lost prior observation: %#v", got.Mergeability)
	}
}

func TestInboxEvidenceProviderFieldPopulation(t *testing.T) {
	for _, tc := range []struct {
		name, payload    string
		requests, checks bool
	}{
		{"missing", `{"reviewRequests":{},"commits":{"nodes":[{"commit":{}}]}}`, false, false},
		{"null connection", `{"reviewRequests":null,"commits":{"nodes":[]}}`, false, false},
		{"explicit zero and no checks", `{"reviewRequests":{"totalCount":0},"commits":{"nodes":[{"commit":{"statusCheckRollup":null}}]}}`, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var raw batchedPRResult
			if err := json.Unmarshal([]byte(tc.payload), &raw); err != nil {
				t.Fatal(err)
			}
			status := convertBatchedPRResult(&raw, "acme", "widget", 1)
			if (status.PR.RequestedReviewCount != nil) != tc.requests || (status.ChecksObservedNone != nil) != tc.checks {
				t.Fatalf("provider missing fields became observed negative: request=%v checks=%v", status.PR.RequestedReviewCount, status.ChecksObservedNone)
			}
		})
	}
}

type inboxDelayedGraphQLExecutor struct{ response string }

func (e inboxDelayedGraphQLExecutor) ExecuteGraphQL(_ context.Context, _ string, _ map[string]any, out any) error {
	time.Sleep(time.Minute)
	return json.Unmarshal([]byte(e.response), out)
}
func TestInboxEvidenceTransportObservationTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started := time.Now().UTC()
		numbered, err := runBatchedPRQuery(context.Background(), inboxDelayedGraphQLExecutor{response: `{"data":{"repo0":{"pr0":{"state":"OPEN","headRefOid":"old","baseRefName":"main","baseRefOid":"base"}}}}`}, []graphQLPRRef{{Owner: "acme", Repo: "widget", Number: 1}})
		if err != nil {
			t.Fatal(err)
		}
		status := numbered[prStatusCacheKey("acme", "widget", 1)]
		if status == nil || !status.PR.ObservedAt.Equal(started) || !status.ObservedAt.Equal(started) {
			t.Fatalf("response latency changed observation identity: %#v", status)
		}
		started = time.Now().UTC()
		branches, err := runBatchedBranchQuery(context.Background(), inboxDelayedGraphQLExecutor{response: `{"data":{"b0":{"pullRequests":{"nodes":[{"number":1,"state":"OPEN","headRefOid":"old","baseRefName":"main","baseRefOid":"base"}]}}}}`}, []graphQLBranchRef{{Owner: "acme", Repo: "widget", Branch: "feature"}})
		if err != nil {
			t.Fatal(err)
		}
		status = branches.Statuses[graphqlBranchKey("acme", "widget", "feature")]
		if status == nil || !status.PR.ObservedAt.Equal(started) || !status.ObservedAt.Equal(started) {
			t.Fatalf("branch response latency changed observation identity: %#v", status)
		}
	})
}
