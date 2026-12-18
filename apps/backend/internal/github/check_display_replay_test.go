package github

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"
)

func replayBatchResponse(head, rollup string, runCounts map[string]int) string {
	counts := make([]map[string]any, 0, len(runCounts))
	for state, count := range runCounts {
		counts = append(counts, map[string]any{"state": state, "count": count})
	}
	payload := map[string]any{
		"data": map[string]any{
			"repo0": map[string]any{
				"pr0": map[string]any{
					"state": "OPEN", "title": "Replay PR", "url": "https://github.com/acme/widget/pull/42",
					"isDraft": false, "mergeable": "MERGEABLE", "mergeStateStatus": "CLEAN",
					"headRefName": "feat", "baseRefName": "main", "headRefOid": head,
					"author":         map[string]any{"login": "alice"},
					"createdAt":      "2026-12-04T12:00:00Z",
					"updatedAt":      "2026-12-04T12:00:00Z",
					"reviews":        map[string]any{"nodes": []any{}},
					"reviewRequests": map[string]any{"totalCount": 0},
					"commits": map[string]any{"nodes": []any{map[string]any{
						"commit": map[string]any{
							"oid": head,
							"statusCheckRollup": map[string]any{
								"state": rollup,
								"contexts": map[string]any{
									"totalCount":                 len(runCounts),
									"checkRunCount":              len(runCounts),
									"statusContextCount":         0,
									"checkRunCountsByState":      counts,
									"statusContextCountsByState": []any{},
								},
							},
						},
					}}},
				},
			},
		},
	}
	encoded, _ := json.Marshal(payload)
	return string(encoded)
}

func seedDisplayReplayWatch(t *testing.T, store *Store, gh *MockClient, head string) *PRWatch {
	t.Helper()
	ctx := context.Background()
	const taskID = "task-display-replay"
	seedTask(t, store, taskID, false)
	if err := store.CreateTaskPR(ctx, &TaskPR{
		TaskID: taskID, WorkspaceID: testWorkspaceID, RepositoryID: "repo-1",
		GitHubHost: defaultGitHubHost, Owner: "acme", Repo: "widget", PRNumber: 42,
		PRURL: "https://github.com/acme/widget/pull/42", PRTitle: "Replay PR",
		HeadBranch: "feat", BaseBranch: "main", State: "open", HeadSHA: head,
		CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("create task PR: %v", err)
	}
	gh.AddPR(&PR{
		Number: 42, State: "open", HeadSHA: head, HeadBranch: "feat", BaseBranch: "main",
		RepoOwner: "acme", RepoName: "widget", HTMLURL: "https://github.com/acme/widget/pull/42",
	})
	watch := &PRWatch{
		SessionID: "session-replay", TaskID: taskID, RepositoryID: "repo-1",
		Owner: "acme", Repo: "widget", PRNumber: 42, Branch: "feat",
	}
	if err := store.CreatePRWatch(ctx, withTestWorkspace(watch)); err != nil {
		t.Fatalf("create PR watch: %v", err)
	}
	return watch
}

func storedReplayTaskPR(t *testing.T, store *Store) *TaskPR {
	t.Helper()
	pr, err := store.GetTaskPR(context.Background(), "task-display-replay")
	if err != nil || pr == nil {
		t.Fatalf("get task PR: err=%v pr=%v", err, pr)
	}
	return pr
}

func TestTaskPRDisplayChecksOlderFeedbackCannotReplaceBatch(t *testing.T) {
	poller, svc, gh, store := setupBatchedPollerTest(t)
	ctx := context.Background()
	watch := seedDisplayReplayWatch(t, store, gh.MockClient, "head-a")
	// The first uncovered rollup failure escalates to a full status read, so
	// register a selected failure for that read to persist.
	gh.ReplaceCheckRuns("acme", "widget", "head-a", []CheckRun{
		{Name: "integration", Status: checkStatusCompleted, Conclusion: checkConclusionFail},
	})
	gh.prResponses = []string{replayBatchResponse("head-a", "FAILURE", map[string]int{
		"FAILURE": 1, "SUCCESS": 1,
	})}
	if !batchedPRWatchCompleted(poller.tryBatchedPRWatchCheck(ctx, []*PRWatch{watch})) {
		t.Fatal("batch replay did not complete")
	}
	batch := storedReplayTaskPR(t, store)
	if batch.CheckSummary == nil || batch.CheckSummary.Display == nil ||
		batch.CheckSummary.Display.State != checkConclusionFail {
		t.Fatalf("batch display = %#v, want failure", batch.CheckSummary)
	}

	gh.ReplaceCheckRuns("acme", "widget", "head-a", []CheckRun{
		{Name: "build", Status: checkStatusCompleted, Conclusion: checkConclusionSuccess},
		{Name: "integration", Status: checkStatusInProgress},
	})
	feedback, err := getPRFeedback(ctx, gh, "acme", "widget", 42)
	if err != nil {
		t.Fatalf("get feedback: %v", err)
	}
	// Simulate a delayed REST response that started before the batch.
	feedback.PR.ObservedAt = batch.CheckSummary.Display.ObservedAt.Add(-time.Minute)
	svc.persistPRFeedbackState(ctx, testWorkspaceID, feedback)

	updated := storedReplayTaskPR(t, store)
	if updated.CheckSummary == nil || updated.CheckSummary.Display == nil ||
		updated.CheckSummary.Display.State != checkConclusionFail {
		t.Fatalf("delayed feedback display = %#v, want failure retained", updated.CheckSummary)
	}
	if updated.CheckSummary.Observed != 2 {
		t.Fatalf("selected counts = %d, want the detailed refresh counts", updated.CheckSummary.Observed)
	}
}

type blockingBatchExecutor struct {
	response string
	started  chan struct{}
	release  chan struct{}
}

func (e *blockingBatchExecutor) ExecuteGraphQL(_ context.Context, _ string, _ map[string]any, out any) error {
	close(e.started)
	<-e.release
	return json.Unmarshal([]byte(e.response), out)
}

func TestTaskPRDisplayChecksDelayedBatchCannotReplaceFeedback(t *testing.T) {
	_, svc, gh, store := setupBatchedPollerTest(t)
	ctx := context.Background()
	watch := seedDisplayReplayWatch(t, store, gh.MockClient, "head-a")
	gh.ReplaceCheckRuns("acme", "widget", "head-a", []CheckRun{
		{Name: "build", Status: checkStatusCompleted, Conclusion: checkConclusionSuccess},
	})

	exec := &blockingBatchExecutor{
		response: replayBatchResponse("head-a", "FAILURE", map[string]int{"FAILURE": 1, "SUCCESS": 1}),
		started:  make(chan struct{}),
		release:  make(chan struct{}),
	}
	statusCh := make(chan map[string]*PRStatus, 1)
	errCh := make(chan error, 1)
	done := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(exec.release) }) }
	t.Cleanup(func() {
		release()
		<-done
	})
	go func() {
		defer close(done)
		statuses, runErr := runBatchedPRQuery(ctx, exec, []graphQLPRRef{{Owner: "acme", Repo: "widget", Number: 42}})
		if runErr != nil {
			errCh <- runErr
			return
		}
		statusCh <- statuses
	}()
	<-exec.started

	feedback, err := getPRFeedback(ctx, gh, "acme", "widget", 42)
	if err != nil {
		t.Fatalf("get feedback: %v", err)
	}
	feedback.PR.ObservedAt = time.Now().UTC()
	svc.persistPRFeedbackState(ctx, testWorkspaceID, feedback)
	fresh := storedReplayTaskPR(t, store)
	if fresh.CheckSummary == nil || fresh.CheckSummary.Display == nil ||
		fresh.CheckSummary.Display.State != checkStatusSuccess {
		t.Fatalf("feedback display = %#v, want success", fresh.CheckSummary)
	}

	release()
	var statuses map[string]*PRStatus
	select {
	case statuses = <-statusCh:
	case runErr := <-errCh:
		t.Fatalf("delayed batch: %v", runErr)
	}
	svc.applyBatchedNumberedWatch(ctx, "", watch, statuses, time.Now().UTC(), false)

	updated := storedReplayTaskPR(t, store)
	if updated.CheckSummary == nil || updated.CheckSummary.Display == nil ||
		updated.CheckSummary.Display.State != checkStatusSuccess {
		t.Fatalf("delayed batch display = %#v (display=%+v), want success retained", updated.CheckSummary, updated.CheckSummary.Display)
	}
	if updated.ChecksState != checkConclusionFail {
		t.Fatalf("provider state = %q, want the batch rollup failure", updated.ChecksState)
	}
}
