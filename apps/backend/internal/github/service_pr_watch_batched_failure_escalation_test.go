package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"
)

type escalationBatchPR struct {
	Number             int
	Head               string
	Branch             string
	Title              string
	MergeQueueID       string
	MergeQueuePosition *int
	MergeQueueEstimate *int
}

// escalationBatchResponse builds one numbered-phase response whose rollup
// reports FAILURE with complete counters counting `failures` failing runs.
func escalationBatchResponse(t *testing.T, failures int, prs []escalationBatchPR) string {
	t.Helper()
	return escalationBatchResponseWithCounts(t, &failures, 0, prs)
}

// escalationBatchResponseWithoutCounts builds the provider shape with no
// bounded counters, as GitHub Enterprise returns for statusCheckRollup.
func escalationBatchResponseWithoutCounts(t *testing.T, prs []escalationBatchPR) string {
	t.Helper()
	return escalationBatchResponseWithCounts(t, nil, 0, prs)
}

func escalationBatchResponseWithCounts(t *testing.T, failures *int, active int, prs []escalationBatchPR) string {
	t.Helper()
	rollup := map[string]any{"state": "FAILURE"}
	if failures != nil {
		rollup["contexts"] = map[string]any{
			"totalCount":         *failures + 1 + active,
			"checkRunCount":      *failures + 1 + active,
			"statusContextCount": 0,
			"checkRunCountsByState": []any{
				map[string]any{"state": "FAILURE", "count": *failures},
				map[string]any{"state": "SUCCESS", "count": 1},
				map[string]any{"state": "IN_PROGRESS", "count": active},
			},
			"statusContextCountsByState": []any{},
		}
	}
	aliases := make(map[string]any, len(prs))
	for index, pr := range prs {
		node := map[string]any{
			"state": "OPEN", "title": pr.Title, "url": fmt.Sprintf("https://github.com/acme/widget/pull/%d", pr.Number),
			"headRefName": pr.Branch, "baseRefName": "main", "headRefOid": pr.Head,
			"author":         map[string]any{"login": "alice"},
			"createdAt":      "2026-12-08T18:10:00Z",
			"updatedAt":      "2026-12-08T18:10:00Z",
			"reviews":        map[string]any{"nodes": []any{}},
			"reviewRequests": map[string]any{"totalCount": 0},
			"commits": map[string]any{"nodes": []any{map[string]any{
				"commit": map[string]any{
					"oid":               pr.Head,
					"statusCheckRollup": rollup,
				},
			}}},
		}
		if pr.MergeQueueID != "" {
			node["mergeQueueEntry"] = map[string]any{
				"id": pr.MergeQueueID, "state": "QUEUED", "position": pr.MergeQueuePosition,
				"estimatedTimeToMerge": pr.MergeQueueEstimate,
				"headCommit":           map[string]any{"oid": pr.Head},
			}
		}
		aliases[fmt.Sprintf("pr%d", index)] = node
	}
	encoded, err := json.Marshal(map[string]any{
		"data": map[string]any{"repo0": aliases},
	})
	if err != nil {
		t.Fatalf("marshal batch response: %v", err)
	}
	return string(encoded)
}

func seedEscalationWatch(
	t *testing.T, store *Store, suffix string, number int, branch, head string,
	taskPR *TaskPR,
) *PRWatch {
	t.Helper()
	ctx := context.Background()
	taskID := "task-escalation-" + suffix
	seedTask(t, store, taskID, false)
	taskPR.TaskID = taskID
	taskPR.WorkspaceID = testWorkspaceID
	taskPR.RepositoryID = "repo-1"
	taskPR.GitHubHost = defaultGitHubHost
	taskPR.Owner = "acme"
	taskPR.Repo = "widget"
	taskPR.PRNumber = number
	taskPR.PRURL = fmt.Sprintf("https://github.com/acme/widget/pull/%d", number)
	taskPR.HeadBranch = branch
	taskPR.BaseBranch = "main"
	taskPR.State = prStateOpen
	taskPR.HeadSHA = head
	if taskPR.CreatedAt.IsZero() {
		taskPR.CreatedAt = time.Now().UTC()
	}
	if err := store.CreateTaskPR(ctx, taskPR); err != nil {
		t.Fatalf("create task PR %s: %v", suffix, err)
	}
	watch := withTestWorkspace(&PRWatch{
		SessionID: "session-escalation-" + suffix, TaskID: taskID, RepositoryID: "repo-1",
		Owner: "acme", Repo: "widget", PRNumber: number, Branch: branch,
	})
	if err := store.CreatePRWatch(ctx, watch); err != nil {
		t.Fatalf("create PR watch %s: %v", suffix, err)
	}
	return watch
}

func TestBatchedFailureEscalationSettlesIdenticalRollup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, service, client, store := setupBatchedPollerTest(t)
		ctx := context.Background()
		pr, checks, runs := supersededFailureFixture()
		client.AddPR(pr)
		client.ReplaceCheckRuns(pr.RepoOwner, pr.RepoName, pr.HeadSHA, checks)
		client.ReplaceWorkflowRuns(pr.RepoOwner, pr.RepoName, pr.HeadSHA, runs)
		storedAt := time.Now().UTC().Add(-time.Minute)
		watch := seedEscalationWatch(t, store, "settled", pr.Number, pr.HeadBranch, pr.HeadSHA, &TaskPR{
			PRTitle: "Escalation PR", ChecksState: checkConclusionFail,
			CheckSummary: &CheckSummary{
				HeadSHA: pr.HeadSHA, Observed: 3, Skipped: 0,
				Display: &CheckDisplayObservation{
					State: checkStatusSuccess, ObservedAt: storedAt,
					Source: checkDisplaySourceSelected, FailureRecords: 2,
				},
			},
		})
		entry := []escalationBatchPR{
			{Number: pr.Number, Head: pr.HeadSHA, Branch: pr.HeadBranch, Title: "Escalation PR"},
		}
		client.prResponses = []string{
			escalationBatchResponse(t, 2, entry),
			escalationBatchResponse(t, 2, entry),
		}

		// The first rollup failure for this head and count validates the
		// selection once, even though its count matches the stored sample.
		if _, err := service.SyncWorkspaceWatchesBatched(ctx, testWorkspaceID, []*PRWatch{watch}); err != nil {
			t.Fatalf("first sync: %v", err)
		}
		if client.statusCalls != 1 {
			t.Fatalf("GetPRStatus calls = %d, want the settling read", client.statusCalls)
		}
		time.Sleep(time.Minute)
		if _, err := service.SyncWorkspaceWatchesBatched(ctx, testWorkspaceID, []*PRWatch{watch}); err != nil {
			t.Fatalf("second sync: %v", err)
		}
		if client.statusCalls != 1 {
			t.Fatalf("GetPRStatus calls after identical rollup = %d, want the settled count reused", client.statusCalls)
		}
		got, err := store.GetTaskPR(ctx, watch.TaskID)
		if err != nil || got == nil {
			t.Fatalf("get task PR: err=%v pr=%v", err, got)
		}
		if got.CheckSummary == nil || got.CheckSummary.Display == nil ||
			got.CheckSummary.Display.State != checkStatusSuccess ||
			got.CheckSummary.Display.Source != checkDisplaySourceSelected ||
			got.CheckSummary.Display.FailureRecords != 2 {
			t.Fatalf("stored display = %#v, want the selected success retained", got.CheckSummary)
		}
	})
}

func TestBatchedFailureEscalationRevalidatesWhenActivityChanges(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, service, client, store := setupBatchedPollerTest(t)
		ctx := context.Background()
		watch := seedEscalationWatch(t, store, "activity", 42, "feat", "head-a", &TaskPR{})
		client.AddPR(&PR{
			Number: 42, State: prStateOpen, HeadSHA: "head-a", HeadBranch: "feat",
			BaseBranch: "main", RepoOwner: "acme", RepoName: "widget",
		})
		prs := []escalationBatchPR{{Number: 42, Head: "head-a", Branch: "feat"}}
		failures := 1
		for i, active := range []int{0, 1, 0, 1, 1} {
			checks := []CheckRun{{Name: "lint", Status: checkStatusCompleted, Conclusion: checkConclusionFail}}
			if active > 0 {
				checks = append(checks, CheckRun{Name: "test", Status: checkStatusInProgress})
			}
			wantState := checkConclusionFail
			if i == 4 {
				// The rerun superseded the failure while the raw counters still include it.
				checks = checks[1:]
				wantState = checkStatusPending
			}
			client.ReplaceCheckRuns("acme", "widget", "head-a", checks)
			client.prResponses = append(client.prResponses, escalationBatchResponseWithCounts(t, &failures, active, prs))
			if _, err := service.SyncWorkspaceWatchesBatched(ctx, testWorkspaceID, []*PRWatch{watch}); err != nil {
				t.Fatalf("sync %d: %v", i, err)
			}
			got, err := store.GetTaskPR(ctx, watch.TaskID)
			if err != nil || got == nil {
				t.Fatalf("get task PR: err=%v pr=%v", err, got)
			}
			if got.CheckSummary == nil || got.CheckSummary.Display == nil ||
				got.CheckSummary.Display.State != wantState ||
				got.CheckSummary.Display.IsFailureWithActiveChecks() != (active > 0 && wantState == checkConclusionFail) {
				t.Fatalf("active count %d at step %d: got display %+v", active, i, got.CheckSummary)
			}
			if got.ChecksState != checkConclusionFail {
				t.Fatalf("activity validation replaced provider checks_state at step %d: %s", i, got.ChecksState)
			}
			if client.statusCalls != i+1 {
				t.Fatalf("active count %d at step %d: %d detailed reads, want %d", active, i, client.statusCalls, i+1)
			}
			time.Sleep(time.Minute)
		}
	})
}

func TestBatchedFailureEscalationChecksSameCountNewFailure(t *testing.T) {
	_, service, client, store := setupBatchedPollerTest(t)
	ctx := context.Background()
	client.AddPR(&PR{
		Number: 42, State: prStateOpen, HeadSHA: "head-a", HeadBranch: "feat",
		BaseBranch: "main", RepoOwner: "acme", RepoName: "widget", Title: "Escalation PR",
	})
	client.ReplaceCheckRuns("acme", "widget", "head-a", []CheckRun{{
		Name: "new-failure", Source: checkSourceCheckRun,
		Status: checkStatusCompleted, Conclusion: checkConclusionFail,
	}})
	storedAt := time.Now().UTC().Add(-time.Minute)
	watch := seedEscalationWatch(t, store, "same-count", 42, "feat", "head-a", &TaskPR{
		PRTitle: "Escalation PR", ChecksState: checkConclusionFail,
		CheckSummary: &CheckSummary{
			HeadSHA: "head-a", Observed: 2, Skipped: 0,
			Display: &CheckDisplayObservation{
				State: checkStatusSuccess, ObservedAt: storedAt,
				Source: checkDisplaySourceSelected, FailureRecords: 1,
			},
		},
	})
	entry := []escalationBatchPR{
		{Number: 42, Head: "head-a", Branch: "feat", Title: "Escalation PR"},
	}
	client.prResponses = []string{
		escalationBatchResponse(t, 1, entry),
		escalationBatchResponse(t, 1, entry),
	}

	// A new failing check can replace a superseded one without changing the
	// rollup count. The first identical count must still be validated.
	if _, err := service.SyncWorkspaceWatchesBatched(ctx, testWorkspaceID, []*PRWatch{watch}); err != nil {
		t.Fatalf("first sync: %v", err)
	}
	if client.statusCalls != 1 {
		t.Fatalf("GetPRStatus calls = %d, want a read for the same-count failure", client.statusCalls)
	}
	got, err := store.GetTaskPR(ctx, watch.TaskID)
	if err != nil || got == nil {
		t.Fatalf("get task PR: err=%v pr=%v", err, got)
	}
	if got.CheckSummary == nil || got.CheckSummary.Display == nil ||
		got.CheckSummary.Display.State != checkConclusionFail ||
		got.CheckSummary.Display.Source != checkDisplaySourceSelected ||
		got.CheckSummary.Display.FailureRecords != 1 {
		t.Fatalf("stored display = %#v, want the selected failure persisted", got.CheckSummary)
	}
}

func TestBatchedFailureEscalationReadsUncoveredFailureOnce(t *testing.T) {
	_, service, client, store := setupBatchedPollerTest(t)
	ctx := context.Background()
	pr, checks, runs := supersededFailureFixture()
	client.AddPR(pr)
	client.ReplaceCheckRuns(pr.RepoOwner, pr.RepoName, pr.HeadSHA, checks)
	client.ReplaceWorkflowRuns(pr.RepoOwner, pr.RepoName, pr.HeadSHA, runs)

	watch := seedEscalationWatch(t, store, "uncovered", pr.Number, pr.HeadBranch, pr.HeadSHA, &TaskPR{
		PRTitle: "Escalation PR", ChecksState: checkConclusionFail,
	})
	batch := escalationBatchResponse(t, 2, []escalationBatchPR{
		{Number: pr.Number, Head: pr.HeadSHA, Branch: pr.HeadBranch, Title: "Escalation PR"},
	})
	client.prResponses = []string{batch, batch}

	if _, err := service.SyncWorkspaceWatchesBatched(ctx, testWorkspaceID, []*PRWatch{watch}); err != nil {
		t.Fatalf("first sync: %v", err)
	}
	if client.statusCalls != 1 {
		t.Fatalf("GetPRStatus calls = %d, want one escalation", client.statusCalls)
	}
	selected, err := store.GetTaskPR(ctx, watch.TaskID)
	if err != nil || selected == nil {
		t.Fatalf("get selected task PR: err=%v pr=%v", err, selected)
	}
	if selected.CheckSummary == nil || selected.CheckSummary.Display == nil ||
		selected.CheckSummary.Display.State != checkStatusSuccess ||
		selected.CheckSummary.Display.Source != checkDisplaySourceSelected ||
		selected.CheckSummary.Display.FailureRecords != 2 {
		t.Fatalf("selected display = %#v, want success with two superseded failures", selected.CheckSummary)
	}

	if _, err := service.SyncWorkspaceWatchesBatched(ctx, testWorkspaceID, []*PRWatch{watch}); err != nil {
		t.Fatalf("second sync: %v", err)
	}
	if client.statusCalls != 1 {
		t.Fatalf("GetPRStatus calls after the second cycle = %d, want the covered rollup skipped", client.statusCalls)
	}
}

type escalationStatusErrorClient struct {
	*graphQLMockClient
	err   error
	calls int
}

func (client *escalationStatusErrorClient) GetPRStatus(
	ctx context.Context, owner, repo string, number int,
) (*PRStatus, error) {
	client.calls++
	if client.err != nil {
		return nil, client.err
	}
	return client.graphQLMockClient.GetPRStatus(ctx, owner, repo, number)
}

func TestBatchedFailureEscalationReadErrorKeepsRollupFailure(t *testing.T) {
	_, service, base, store := setupBatchedPollerTest(t)
	ctx := context.Background()
	client := &escalationStatusErrorClient{graphQLMockClient: base, err: errors.New("full status read failed")}
	configureTestWorkspaceAuth(t, service, client, testWorkspaceID, "ws-1", "ws1")

	watch := seedEscalationWatch(t, store, "read-error", 42, "feat", "head-a", &TaskPR{
		PRTitle: "Escalation PR", ChecksState: checkConclusionFail,
	})
	base.prResponses = []string{escalationBatchResponse(t, 2, []escalationBatchPR{
		{Number: 42, Head: "head-a", Branch: "feat", Title: "Escalation PR"},
	})}

	if _, err := service.SyncWorkspaceWatchesBatched(ctx, testWorkspaceID, []*PRWatch{watch}); err != nil {
		t.Fatalf("sync with failing escalation: %v", err)
	}
	if client.calls != 1 {
		t.Fatalf("GetPRStatus calls = %d, want the escalation attempt", client.calls)
	}
	got, err := store.GetTaskPR(ctx, watch.TaskID)
	if err != nil || got == nil {
		t.Fatalf("get task PR: err=%v pr=%v", err, got)
	}
	if got.CheckSummary == nil || got.CheckSummary.Display == nil ||
		got.CheckSummary.Display.State != checkConclusionFail ||
		got.CheckSummary.Display.Source != checkDisplaySourceRollup ||
		got.CheckSummary.Display.FailureRecords != 2 {
		t.Fatalf("stored display = %#v, want the rollup failure persisted", got.CheckSummary)
	}
}

func TestBatchedFailureEscalationCapsFullReadsPerCycle(t *testing.T) {
	_, service, client, store := setupBatchedPollerTest(t)
	ctx := context.Background()
	prs := make([]escalationBatchPR, 0, 7)
	watches := make([]*PRWatch, 0, 7)
	for index := range 7 {
		number := 100 + index
		head := fmt.Sprintf("head-%d", index)
		client.AddPR(&PR{
			Number: number, State: prStateOpen, HeadSHA: head, HeadBranch: "feat",
			BaseBranch: "main", RepoOwner: "acme", RepoName: "widget",
			Title: "Escalation PR", HTMLURL: fmt.Sprintf("https://github.com/acme/widget/pull/%d", number),
		})
		watches = append(watches, seedEscalationWatch(
			t, store, fmt.Sprintf("cap-%d", index), number, "feat", head,
			&TaskPR{PRTitle: "Escalation PR", ChecksState: checkConclusionFail},
		))
		prs = append(prs, escalationBatchPR{Number: number, Head: head, Branch: "feat", Title: "Escalation PR"})
	}
	client.prResponses = []string{escalationBatchResponse(t, 2, prs)}

	if _, err := service.SyncWorkspaceWatchesBatched(ctx, testWorkspaceID, watches); err != nil {
		t.Fatalf("sync capped escalations: %v", err)
	}
	if client.statusCalls != maxBatchedFailureEscalations {
		t.Fatalf(
			"GetPRStatus calls = %d, want the per-cycle cap %d",
			client.statusCalls, maxBatchedFailureEscalations,
		)
	}
}

func TestBatchedFailureEscalationUnknownCountPersistsFailure(t *testing.T) {
	_, service, client, store := setupBatchedPollerTest(t)
	ctx := context.Background()
	watch := seedEscalationWatch(t, store, "ghe", 42, "feat", "head-a", &TaskPR{
		PRTitle: "Escalation PR", ChecksState: checkConclusionFail,
		CheckSummary: &CheckSummary{
			HeadSHA: "head-a", Observed: 1,
			Display: &CheckDisplayObservation{
				State: checkStatusSuccess, ObservedAt: time.Now().UTC().Add(-time.Minute),
				Source: checkDisplaySourceSelected,
			},
		},
	})
	client.prResponses = []string{escalationBatchResponseWithoutCounts(t, []escalationBatchPR{
		{Number: 42, Head: "head-a", Branch: "feat", Title: "Escalation PR"},
	})}

	if _, err := service.SyncWorkspaceWatchesBatched(ctx, testWorkspaceID, []*PRWatch{watch}); err != nil {
		t.Fatalf("sync unknown-count failure: %v", err)
	}
	if client.statusCalls != 0 {
		t.Fatalf("GetPRStatus calls = %d, want no escalation without counters", client.statusCalls)
	}
	got, err := store.GetTaskPR(ctx, watch.TaskID)
	if err != nil || got == nil {
		t.Fatalf("get task PR: err=%v pr=%v", err, got)
	}
	if got.CheckSummary == nil || got.CheckSummary.Display == nil ||
		got.CheckSummary.Display.State != checkConclusionFail ||
		got.CheckSummary.Display.Source != checkDisplaySourceRollup ||
		got.CheckSummary.Display.FailureRecords != 0 {
		t.Fatalf("stored display = %#v, want the unknown-count failure persisted", got.CheckSummary)
	}
}

func TestBatchedFailureEscalationThrottlesByFailureCount(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, service, client, store := setupBatchedPollerTest(t)
		ctx := context.Background()
		pr, checks, runs := supersededFailureFixture()
		client.AddPR(pr)
		client.ReplaceCheckRuns(pr.RepoOwner, pr.RepoName, pr.HeadSHA, checks)
		client.ReplaceWorkflowRuns(pr.RepoOwner, pr.RepoName, pr.HeadSHA, runs)
		watch := seedEscalationWatch(t, store, "throttle", pr.Number, pr.HeadBranch, pr.HeadSHA, &TaskPR{
			PRTitle: "Escalation PR", ChecksState: checkConclusionFail,
		})
		entry := []escalationBatchPR{
			{Number: pr.Number, Head: pr.HeadSHA, Branch: pr.HeadBranch, Title: "Escalation PR"},
		}
		client.prResponses = []string{
			escalationBatchResponse(t, 3, entry),
			escalationBatchResponse(t, 3, entry),
			escalationBatchResponse(t, 4, entry),
		}

		if _, err := service.SyncWorkspaceWatchesBatched(ctx, testWorkspaceID, []*PRWatch{watch}); err != nil {
			t.Fatalf("first sync: %v", err)
		}
		if client.statusCalls != 1 {
			t.Fatalf("GetPRStatus calls = %d, want one escalation", client.statusCalls)
		}
		// The same head and rollup count must stay settled past the freshness
		// window even though the selection counted fewer failures.
		time.Sleep(time.Minute)
		if _, err := service.SyncWorkspaceWatchesBatched(ctx, testWorkspaceID, []*PRWatch{watch}); err != nil {
			t.Fatalf("second sync: %v", err)
		}
		if client.statusCalls != 1 {
			t.Fatalf("GetPRStatus calls after same-count cycle = %d, want 1", client.statusCalls)
		}
		settled, readErr := store.GetTaskPR(ctx, watch.TaskID)
		if readErr != nil || settled == nil {
			t.Fatalf("get settled task PR: err=%v pr=%v", readErr, settled)
		}
		if settled.CheckSummary == nil || settled.CheckSummary.Display == nil ||
			settled.CheckSummary.Display.State != checkStatusSuccess ||
			settled.CheckSummary.Display.Source != checkDisplaySourceSelected {
			t.Fatalf("settled display = %#v, want the selected success preserved", settled.CheckSummary)
		}
		// A higher failure count is a new observation and escalates again.
		if _, err := service.SyncWorkspaceWatchesBatched(ctx, testWorkspaceID, []*PRWatch{watch}); err != nil {
			t.Fatalf("third sync: %v", err)
		}
		if client.statusCalls != 2 {
			t.Fatalf("GetPRStatus calls after new-count cycle = %d, want 2", client.statusCalls)
		}
	})
}

func TestBatchedFailureEscalationRetriesAfterFailedRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, service, base, store := setupBatchedPollerTest(t)
		ctx := context.Background()
		client := &escalationStatusErrorClient{
			graphQLMockClient: base, err: errors.New("full status read failed"),
		}
		configureTestWorkspaceAuth(t, service, client, testWorkspaceID, "ws-1", "ws1")
		base.AddPR(&PR{
			Number: 42, State: prStateOpen, HeadSHA: "head-a", HeadBranch: "feat",
			BaseBranch: "main", RepoOwner: "acme", RepoName: "widget", Title: "Escalation PR",
		})
		base.ReplaceCheckRuns("acme", "widget", "head-a", []CheckRun{{
			Name: "build", Source: checkSourceCheckRun,
			Status: checkStatusCompleted, Conclusion: checkConclusionSuccess,
		}})
		watch := seedEscalationWatch(t, store, "retry", 42, "feat", "head-a", &TaskPR{
			PRTitle: "Escalation PR", ChecksState: checkConclusionFail,
		})
		batch := escalationBatchResponse(t, 2, []escalationBatchPR{
			{Number: 42, Head: "head-a", Branch: "feat", Title: "Escalation PR"},
		})
		base.prResponses = []string{batch, batch}

		if _, err := service.SyncWorkspaceWatchesBatched(ctx, testWorkspaceID, []*PRWatch{watch}); err != nil {
			t.Fatalf("first sync: %v", err)
		}
		if client.calls != 1 {
			t.Fatalf("GetPRStatus calls = %d, want the failed attempt", client.calls)
		}
		time.Sleep(PRSyncFreshnessWindow + time.Second)
		client.err = nil
		if _, err := service.SyncWorkspaceWatchesBatched(ctx, testWorkspaceID, []*PRWatch{watch}); err != nil {
			t.Fatalf("retry sync: %v", err)
		}
		if client.calls != 2 {
			t.Fatalf("GetPRStatus calls after the freshness window = %d, want a retry", client.calls)
		}
		got, err := store.GetTaskPR(ctx, watch.TaskID)
		if err != nil || got == nil {
			t.Fatalf("get task PR: err=%v pr=%v", err, got)
		}
		if got.CheckSummary == nil || got.CheckSummary.Display == nil ||
			got.CheckSummary.Display.Source != checkDisplaySourceSelected {
			t.Fatalf("stored display = %#v, want the selected result after retry", got.CheckSummary)
		}
	})
}

func TestBatchedFailureEscalationPreservesSettledDisplayWithoutBudget(t *testing.T) {
	_, service, client, store := setupBatchedPollerTest(t)
	ctx := context.Background()
	watch := seedEscalationWatch(t, store, "settled-budget", 42, "feat", "head-a", &TaskPR{
		PRTitle: "Escalation PR", ChecksState: checkConclusionFail,
		CheckSummary: &CheckSummary{
			HeadSHA: "head-a", Observed: 2,
			Display: &CheckDisplayObservation{
				State: checkStatusSuccess, ObservedAt: time.Now().UTC().Add(-time.Minute),
				Source: checkDisplaySourceSelected, FailureRecords: 2,
			},
		},
	})
	now := time.Now().UTC()
	batch := &PRStatus{
		PR:          &PR{Number: 42, HeadSHA: "head-a", State: prStateOpen},
		ChecksState: checkConclusionFail,
		CheckDisplay: &CheckDisplayObservation{
			State: checkConclusionFail, ObservedAt: now,
			Source: checkDisplaySourceRollup, FailureRecords: 3,
		},
	}
	statuses := &batchedWatchStatuses{byKey: map[string]*PRStatus{
		prStatusCacheKey("acme", "widget", 42): batch,
	}}
	group := &prWatchBatchGroup{
		target:         prDiscoveryHealthTarget{Owner: "acme", Repo: "widget", PRNumber: 42},
		representative: watch,
	}
	key := batchedWatchFailureKey("legacy", watch)
	attempt, _ := service.claimBatchedFailureEscalation(
		batchedFailureRead{key: key, includeCounts: true},
		rollupFailureSignature(batch, batch.CheckDisplay), now, now, newBatchedFailureEscalationBudget(),
	)
	if attempt == nil || !service.finishBatchedFailureEscalation(key, attempt, true) {
		t.Fatal("seed settled claim")
	}

	service.escalateBatchedFailure(
		ctx, batchedPRWatchSync{ctx: ctx, client: client, cacheScope: "legacy"},
		group, statuses, now, &batchedFailureEscalationBudget{},
	)
	if client.statusCalls != 0 {
		t.Fatalf("GetPRStatus calls = %d, want no read without budget", client.statusCalls)
	}
	if batch.CheckDisplay == nil || batch.CheckDisplay.State != checkStatusSuccess ||
		batch.CheckDisplay.Source != checkDisplaySourceSelected ||
		batch.CheckDisplay.FailureRecords != 2 {
		t.Fatalf("batch display = %#v, want the settled selected display preserved", batch.CheckDisplay)
	}
}

func TestBatchedFailureEscalationPreservesBatchMergeQueue(t *testing.T) {
	_, service, client, store := setupBatchedPollerTest(t)
	ctx := context.Background()
	pr, checks, runs := supersededFailureFixture()
	client.AddPR(pr)
	client.ReplaceCheckRuns(pr.RepoOwner, pr.RepoName, pr.HeadSHA, checks)
	client.ReplaceWorkflowRuns(pr.RepoOwner, pr.RepoName, pr.HeadSHA, runs)
	watch := seedEscalationWatch(t, store, "merge-queue", pr.Number, pr.HeadBranch, pr.HeadSHA, &TaskPR{
		PRTitle: "Escalation PR", ChecksState: checkConclusionFail,
	})
	position := 2
	estimate := 300
	client.prResponses = []string{escalationBatchResponse(t, 3, []escalationBatchPR{{
		Number: pr.Number, Head: pr.HeadSHA, Branch: pr.HeadBranch, Title: "Escalation PR",
		MergeQueueID: "MQE_1", MergeQueuePosition: &position, MergeQueueEstimate: &estimate,
	}})}

	if _, err := service.SyncWorkspaceWatchesBatched(ctx, testWorkspaceID, []*PRWatch{watch}); err != nil {
		t.Fatalf("sync escalated merge-queue PR: %v", err)
	}
	if client.statusCalls != 1 {
		t.Fatalf("GetPRStatus calls = %d, want one escalation", client.statusCalls)
	}
	got, err := store.GetTaskPR(ctx, watch.TaskID)
	if err != nil || got == nil {
		t.Fatalf("get task PR: err=%v pr=%v", err, got)
	}
	if got.MergeQueueState != "queued" || got.MergeQueueEntryID != "MQE_1" ||
		got.MergeQueueEntryHeadSHA != pr.HeadSHA {
		t.Fatalf("merge queue identity = %#v, want the batch entry preserved", got)
	}
	if got.MergeQueuePosition == nil || *got.MergeQueuePosition != position {
		t.Fatalf("merge queue position = %v, want %d", got.MergeQueuePosition, position)
	}
	if got.MergeQueueEstimatedTimeToMergeSeconds == nil ||
		*got.MergeQueueEstimatedTimeToMergeSeconds != estimate {
		t.Fatalf(
			"merge queue estimate = %v, want %d",
			got.MergeQueueEstimatedTimeToMergeSeconds, estimate,
		)
	}
	if got.CheckSummary == nil || got.CheckSummary.Display == nil ||
		got.CheckSummary.Display.State != checkStatusSuccess ||
		got.CheckSummary.Display.Source != checkDisplaySourceSelected {
		t.Fatalf("stored display = %#v, want the selected success", got.CheckSummary)
	}
}
