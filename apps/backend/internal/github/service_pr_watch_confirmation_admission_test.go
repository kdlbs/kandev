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

// admittedStatusClient keeps real provider admission in front of every REST
// read of a full status, so pacing is the production signal.
type admittedStatusClient struct {
	*graphQLMockClient
	admission *RateAdmission
	// slowRuns holds the Actions read until its context ends.
	slowRuns bool
	// runsErr fails the Actions read immediately.
	runsErr error
	onRead  func()
	prReads []int
}

func (c *admittedStatusClient) admit(ctx context.Context) error {
	release, err := c.admission.acquire(ctx, ResourceCore)
	if err != nil {
		return err
	}
	release()
	return nil
}

func (c *admittedStatusClient) GetPR(ctx context.Context, owner, repo string, number int) (*PR, error) {
	if err := c.admit(ctx); err != nil {
		return nil, err
	}
	c.prReads = append(c.prReads, number)
	if c.onRead != nil {
		c.onRead()
	}
	return c.graphQLMockClient.GetPR(ctx, owner, repo, number)
}

func (c *admittedStatusClient) ListPRReviews(ctx context.Context, owner, repo string, number int) ([]PRReview, error) {
	if err := c.admit(ctx); err != nil {
		return nil, err
	}
	return c.graphQLMockClient.ListPRReviews(ctx, owner, repo, number)
}

func (c *admittedStatusClient) ListCheckRuns(ctx context.Context, owner, repo, ref string) ([]CheckRun, error) {
	if err := c.admit(ctx); err != nil {
		return nil, err
	}
	return c.graphQLMockClient.ListCheckRuns(ctx, owner, repo, ref)
}

func (c *admittedStatusClient) ListWorkflowRuns(ctx context.Context, owner, repo, headSHA string) ([]WorkflowRun, error) {
	if c.slowRuns {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if c.runsErr != nil {
		return nil, c.runsErr
	}
	if err := c.admit(ctx); err != nil {
		return nil, err
	}
	return c.graphQLMockClient.ListWorkflowRuns(ctx, owner, repo, headSHA)
}

func (c *admittedStatusClient) GetPRStatus(ctx context.Context, owner, repo string, number int) (*PRStatus, error) {
	return getPRStatus(ctx, c, owner, repo, number)
}

func newConfirmationAdmissionTest(t *testing.T) (*Service, *Store, *admittedStatusClient) {
	t.Helper()
	_, service, base, store := setupBatchedPollerTest(t)
	_, admission := NewRateCoordinator(nil, nil).coordinate(defaultGitHubHost, AuthPrincipal{
		Kind: AuthPrincipalHuman, Login: "confirmation-admission",
	}, nil)
	client := &admittedStatusClient{graphQLMockClient: base, admission: admission}
	configureTestWorkspaceAuth(t, service, client, testWorkspaceID, "ws-1", "ws1")
	return service, store, client
}

// addSupersededFailurePR registers a PR whose failed runs were replaced by a
// passing run, and returns its batch entry.
func addSupersededFailurePR(client *admittedStatusClient, number int, head string) escalationBatchPR {
	pr, checks, runs := supersededFailureFixture()
	pr.Number, pr.HeadSHA = number, head
	for i := range runs {
		runs[i].HeadSHA = head
	}
	client.AddPR(pr)
	client.ReplaceCheckRuns(pr.RepoOwner, pr.RepoName, head, checks)
	client.ReplaceWorkflowRuns(pr.RepoOwner, pr.RepoName, head, runs)
	return escalationBatchPR{Number: number, Head: head, Branch: pr.HeadBranch, Title: "Escalation PR"}
}

func storedDisplay(t *testing.T, store *Store, watch *PRWatch) *CheckDisplayObservation {
	t.Helper()
	got, err := store.GetTaskPR(context.Background(), watch.TaskID)
	if err != nil || got == nil {
		t.Fatalf("get task PR: err=%v pr=%v", err, got)
	}
	if got.CheckSummary == nil {
		return nil
	}
	return got.CheckSummary.Display
}

// @covers AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-001.1
// @covers AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-001.6
func TestPollerConfirmationReplacesSupersededFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service, store, client := newConfirmationAdmissionTest(t)
		entry := addSupersededFailurePR(client, 5786, "head-a")
		watch := seedEscalationWatch(t, store, "admission", entry.Number, entry.Branch, entry.Head,
			&TaskPR{ChecksState: checkConclusionFail})
		client.prResponses = []string{escalationBatchResponse(t, 2, []escalationBatchPR{entry})}

		if _, err := service.SyncWorkspaceWatchesBatched(
			pollerContext(context.Background()), testWorkspaceID, []*PRWatch{watch},
		); err != nil {
			t.Fatalf("sync: %v", err)
		}
		display := storedDisplay(t, store, watch)
		if display == nil || display.State != checkStatusSuccess || display.Source != checkDisplaySourceSelected {
			t.Fatalf("stored display = %+v, want the selected success", display)
		}
	})
}

// @covers AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-001.5
func TestConfirmationPastBudgetIsNotSettled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service, store, client := newConfirmationAdmissionTest(t)
		first := addSupersededFailurePR(client, 101, "head-a")
		second := addSupersededFailurePR(client, 102, "head-b")
		watches := []*PRWatch{
			seedEscalationWatch(t, store, "slow", first.Number, first.Branch, first.Head,
				&TaskPR{ChecksState: checkConclusionFail}),
			seedEscalationWatch(t, store, "queued", second.Number, second.Branch, second.Head,
				&TaskPR{ChecksState: checkConclusionFail}),
		}
		response := escalationBatchResponse(t, 2, []escalationBatchPR{first, second})
		client.prResponses = []string{response, response}
		ctx := pollerContext(context.Background())

		client.slowRuns = true
		started := time.Now()
		if _, err := service.SyncWorkspaceWatchesBatched(ctx, testWorkspaceID, watches); err != nil {
			t.Fatalf("slow sync: %v", err)
		}
		if elapsed := time.Since(started); elapsed > 30*time.Second {
			t.Fatalf("slow sync took %s, want the confirmation budget to bound it", elapsed)
		}
		if len(client.prReads) != 1 {
			t.Fatalf("PR reads = %v, want no read after the budget expired", client.prReads)
		}
		for _, watch := range watches {
			if display := storedDisplay(t, store, watch); display == nil || display.Source != checkDisplaySourceRollup {
				t.Fatalf("display for %s = %+v, want the unconfirmed rollup", watch.TaskID, display)
			}
		}

		client.slowRuns = false
		client.prReads = nil
		time.Sleep(time.Minute)
		if _, err := service.SyncWorkspaceWatchesBatched(ctx, testWorkspaceID, watches); err != nil {
			t.Fatalf("recovered sync: %v", err)
		}
		if len(client.prReads) != 2 || client.prReads[0] != second.Number {
			t.Fatalf("PR reads = %v, want the unstarted PR first", client.prReads)
		}
		for _, watch := range watches {
			if display := storedDisplay(t, store, watch); display == nil || display.State != checkStatusSuccess {
				t.Fatalf("display for %s = %+v, want the selected success", watch.TaskID, display)
			}
		}
	})
}

// @covers AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-001.6
func TestConfirmationDoesNotWithholdOtherPRs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service, store, client := newConfirmationAdmissionTest(t)
		failing := addSupersededFailurePR(client, 101, "head-a")
		plain := escalationBatchPR{Number: 102, Head: "head-b", Branch: "feat", Title: "Updated title"}
		failingWatch := seedEscalationWatch(t, store, "failing", failing.Number, failing.Branch, failing.Head,
			&TaskPR{ChecksState: checkConclusionFail})
		plainWatch := seedEscalationWatch(t, store, "plain", plain.Number, plain.Branch, plain.Head,
			&TaskPR{PRTitle: "Old title"})
		client.prResponses = []string{mergedBatchResponse(t,
			escalationBatchResponse(t, 2, []escalationBatchPR{failing}),
			escalationBatchResponseWithoutCounts(t, []escalationBatchPR{plain}),
		)}
		var titleDuringRead string
		client.onRead = func() {
			if got, err := store.GetTaskPR(context.Background(), plainWatch.TaskID); err == nil && got != nil {
				titleDuringRead = got.PRTitle
			}
		}

		if _, err := service.SyncWorkspaceWatchesBatched(
			pollerContext(context.Background()), testWorkspaceID, []*PRWatch{failingWatch, plainWatch},
		); err != nil {
			t.Fatalf("sync: %v", err)
		}
		if titleDuringRead != plain.Title {
			t.Fatalf("title during confirmation = %q, want the finished update applied first", titleDuringRead)
		}
	})
}

// A failed Actions read leaves the selection unable to filter superseded runs.
// The stored rollup failure must stay unsettled so a later poll retries it.
func TestConfirmationWithoutActionsEvidenceIsNotSettled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service, store, client := newConfirmationAdmissionTest(t)
		client.runsErr = errors.New("actions read failed")
		entry := addSupersededFailurePR(client, 5786, "head-a")
		watch := seedEscalationWatch(t, store, "no-evidence", entry.Number, entry.Branch, entry.Head,
			&TaskPR{ChecksState: checkConclusionFail})
		client.prResponses = []string{escalationBatchResponse(t, 2, []escalationBatchPR{entry})}

		if _, err := service.SyncWorkspaceWatchesBatched(
			pollerContext(context.Background()), testWorkspaceID, []*PRWatch{watch},
		); err != nil {
			t.Fatalf("sync: %v", err)
		}
		display := storedDisplay(t, store, watch)
		if display == nil || display.Source != checkDisplaySourceRollup {
			t.Fatalf("stored display = %+v, want the unsettled rollup display", display)
		}
	})
}

// @covers AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-002.8
func TestPollerInboxConfirmationWaitsForAdmission(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service, tasks := newInboxTestService(t)
		row := seedInboxRefreshPR(t, service, tasks, "url-superseded", 1)
		_, admission := NewRateCoordinator(nil, nil).coordinate(defaultGitHubHost, AuthPrincipal{
			Kind: AuthPrincipalHuman, Login: "inbox-confirmation",
		}, nil)
		client := &admittedStatusClient{
			graphQLMockClient: &graphQLMockClient{MockClient: NewMockClient()}, admission: admission,
		}
		configureTestWorkspaceAuth(t, service, client, "workspace")

		pr, checks, runs := supersededFailureFixture()
		pr.Number, pr.HeadSHA = row.PRNumber, row.HeadSHA
		pr.RepoOwner, pr.RepoName, pr.BaseBranch = row.Owner, row.Repo, row.BaseBranch
		pr.HeadRepoOwner, pr.HeadRepoName = row.Owner, row.Repo
		for i := range runs {
			runs[i].HeadSHA = row.HeadSHA
			runs[i].HeadRepoOwner, runs[i].HeadRepoName = row.Owner, row.Repo
		}
		client.AddPR(pr)
		client.ReplaceCheckRuns(row.Owner, row.Repo, row.HeadSHA,
			append(checks, CheckRun{Name: "test", Source: checkSourceCheckRun, Status: checkStatusInProgress}))
		client.ReplaceWorkflowRuns(row.Owner, row.Repo, row.HeadSHA, runs)
		failures := 2
		client.prResponses = []string{escalationBatchResponseWithCounts(t, &failures, 1, []escalationBatchPR{
			{Number: row.PRNumber, Head: row.HeadSHA, Branch: pr.HeadBranch, Title: row.PRTitle},
		})}

		if err := service.refreshInboxAssociations(
			pollerContext(t.Context()), "workspace", []*TaskPR{row},
		); err != nil {
			t.Fatalf("refresh: %v", err)
		}
		display := mustGetTaskPR(t, service.store, t.Context(), row.ID).CheckSummary.Display
		if display == nil || display.State != checkStatusPending || display.Source != checkDisplaySourceSelected {
			t.Fatalf("stored display = %+v, want the selected pending state", display)
		}
	})
}

// mergedBatchResponse combines single-PR responses into one batch.
func mergedBatchResponse(t *testing.T, responses ...string) string {
	t.Helper()
	merged := make(map[string]any, len(responses))
	for index, response := range responses {
		var decoded struct {
			Data map[string]map[string]any `json:"data"`
		}
		if err := json.Unmarshal([]byte(response), &decoded); err != nil {
			t.Fatalf("decode batch response: %v", err)
		}
		merged[fmt.Sprintf("pr%d", index)] = decoded.Data["repo0"]["pr0"]
	}
	encoded, err := json.Marshal(map[string]any{"data": map[string]any{"repo0": merged}})
	if err != nil {
		t.Fatalf("encode batch response: %v", err)
	}
	return string(encoded)
}
