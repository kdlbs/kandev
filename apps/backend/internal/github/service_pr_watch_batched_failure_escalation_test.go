package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
)

type escalationBatchPR struct {
	Number int
	Head   string
	Branch string
	Title  string
}

// escalationBatchResponse builds one numbered-phase response whose rollup
// reports FAILURE with complete counters counting `failures` failing runs.
func escalationBatchResponse(t *testing.T, failures int, prs []escalationBatchPR) string {
	t.Helper()
	return escalationBatchResponseWithCounts(t, &failures, prs)
}

// escalationBatchResponseWithoutCounts builds the provider shape with no
// bounded counters, as GitHub Enterprise returns for statusCheckRollup.
func escalationBatchResponseWithoutCounts(t *testing.T, prs []escalationBatchPR) string {
	t.Helper()
	return escalationBatchResponseWithCounts(t, nil, prs)
}

func escalationBatchResponseWithCounts(t *testing.T, failures *int, prs []escalationBatchPR) string {
	t.Helper()
	rollup := map[string]any{"state": "FAILURE"}
	if failures != nil {
		rollup["contexts"] = map[string]any{
			"totalCount":                 *failures + 1,
			"checkRunCount":              *failures + 1,
			"statusContextCount":         0,
			"checkRunCountsByState":      []any{map[string]any{"state": "FAILURE", "count": *failures}, map[string]any{"state": "SUCCESS", "count": 1}},
			"statusContextCountsByState": []any{},
		}
	}
	aliases := make(map[string]any, len(prs))
	for index, pr := range prs {
		aliases[fmt.Sprintf("pr%d", index)] = map[string]any{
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

func subscribeTaskPRUpdates(t *testing.T, service *Service) <-chan *TaskPR {
	t.Helper()
	updates := make(chan *TaskPR, 16)
	subscription, err := service.eventBus.Subscribe(events.GitHubTaskPRUpdated, func(_ context.Context, event *bus.Event) error {
		if taskPR, ok := event.Data.(*TaskPR); ok {
			updates <- taskPR
		}
		return nil
	})
	if err != nil {
		t.Fatalf("subscribe to task PR updates: %v", err)
	}
	t.Cleanup(func() { _ = subscription.Unsubscribe() })
	return updates
}

func TestBatchedFailureEscalationCoveredRollupKeepsSelection(t *testing.T) {
	_, service, client, store := setupBatchedPollerTest(t)
	ctx := context.Background()
	storedAt := time.Now().UTC().Add(-time.Minute)
	watch := seedEscalationWatch(t, store, "covered", 42, "feat", "head-a", &TaskPR{
		PRTitle: "Escalation PR", ChecksState: checkConclusionFail,
		CheckSummary: &CheckSummary{
			HeadSHA: "head-a", Observed: 3, Skipped: 0,
			Display: &CheckDisplayObservation{
				State: checkStatusSuccess, ObservedAt: storedAt,
				Source: checkDisplaySourceSelected, FailureRecords: 2,
			},
		},
	})
	client.prResponses = []string{
		escalationBatchResponse(t, 2, []escalationBatchPR{
			{Number: 42, Head: "head-a", Branch: "feat", Title: "Escalation PR"},
		}),
		escalationBatchResponse(t, 2, []escalationBatchPR{
			{Number: 42, Head: "head-a", Branch: "feat", Title: "Escalation PR"},
		}),
	}
	if _, err := service.SyncWorkspaceWatchesBatched(ctx, testWorkspaceID, []*PRWatch{watch}); err != nil {
		t.Fatalf("baseline sync: %v", err)
	}
	if client.statusCalls != 0 {
		t.Fatalf("GetPRStatus calls = %d, want 0 for a covered rollup failure", client.statusCalls)
	}
	updates := subscribeTaskPRUpdates(t, service)

	if _, err := service.SyncWorkspaceWatchesBatched(ctx, testWorkspaceID, []*PRWatch{watch}); err != nil {
		t.Fatalf("sync covered rollup: %v", err)
	}
	if client.statusCalls != 0 {
		t.Fatalf("GetPRStatus calls = %d, want 0 for a covered rollup failure", client.statusCalls)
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
	select {
	case event := <-updates:
		t.Fatalf("covered rollup published a task PR update: %+v", event)
	default:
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
