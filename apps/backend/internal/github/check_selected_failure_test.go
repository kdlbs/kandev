package github

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func TestGetPRStatusRecordsSelectedMixedChecks(t *testing.T) {
	const head = "5810000000000000000000000000000000000000"
	ctx := context.Background()
	client := NewMockClient()
	client.AddPR(&PR{Number: 5810, State: prStateOpen, HeadSHA: head, RepoOwner: "fixture", RepoName: "checks"})
	client.ReplaceCheckRuns("fixture", "checks", head, []CheckRun{
		{ID: 1, Name: "unit", Source: checkSourceCheckRun, Status: checkStatusCompleted, Conclusion: checkConclusionFail},
		{ID: 2, Name: "build", Source: checkSourceCheckRun, Status: "queued"},
	})
	status, err := client.GetPRStatus(ctx, "fixture", "checks", 5810)
	if err != nil {
		t.Fatal(err)
	}
	feedback, err := client.GetPRFeedback(ctx, "fixture", "checks", 5810)
	if err != nil {
		t.Fatal(err)
	}
	if len(feedback.Checks) != 2 {
		t.Fatalf("feedback retained %d checks, want two independent checks", len(feedback.Checks))
	}
	summary := resolveTaskPRCheckSummary(nil, status, head)
	if summary == nil || summary.Display == nil || summary.Display.State != checkConclusionFail {
		t.Fatalf("want a selected same-head failure, got %+v", summary)
	}
	encoded, err := json.Marshal(summary.Display)
	if err != nil {
		t.Fatal(err)
	}
	var evidence struct {
		HasActiveChecks bool `json:"has_active_checks"`
	}
	if err := json.Unmarshal(encoded, &evidence); err != nil {
		t.Fatal(err)
	}
	if !evidence.HasActiveChecks {
		t.Fatalf("selected display lost queued activity beside failure: %s", encoded)
	}
}

// supersededFailureFixture reproduces PR #5786: one workflow produced three
// executions in separate suites, two failed and the newest passed. The older
// failures stay in the provider check list but are not part of the selection.
func supersededFailureFixture() (*PR, []CheckRun, []WorkflowRun) {
	base := time.Date(2026, 12, 8, 18, 10, 0, 0, time.UTC)
	pr := &PR{
		Number: 5786, State: prStateOpen, HeadSHA: "3e475cb2", HeadBranch: "fix/settings",
		RepoOwner: "acme", RepoName: "widget", HeadRepoOwner: "acme", HeadRepoName: "widget",
	}
	checks := make([]CheckRun, 0, 68)
	for index := range 65 {
		checks = append(checks, CheckRun{
			ID: int64(index + 1), Name: fmt.Sprintf("CI / job-%02d", index),
			Source: checkSourceCheckRun, CheckSuiteID: int64(1000 + index),
			Status: checkStatusCompleted, Conclusion: checkConclusionSuccess,
		})
	}
	workflowCheck := func(id int64, suiteID int64, conclusion string, at time.Time) CheckRun {
		return CheckRun{
			ID: id, AppID: githubActionsAppID, AppSlug: "github-actions",
			CheckSuiteID: suiteID, Name: "UI screenshots / compare",
			Source: checkSourceCheckRun, Status: checkStatusCompleted, Conclusion: conclusion,
			StartedAt: &at, CompletedAt: &at,
		}
	}
	checks = append(checks,
		workflowCheck(1001, 2001, checkConclusionFail, base),
		workflowCheck(1002, 2002, checkConclusionFail, base.Add(2*time.Minute)),
		workflowCheck(1003, 2003, checkConclusionSuccess, base.Add(5*time.Minute)),
	)
	run := func(id int64, suiteID int64, conclusion string, at time.Time) WorkflowRun {
		return WorkflowRun{
			ID: id, CheckSuiteID: suiteID, WorkflowID: 70, Name: "UI screenshots",
			Event: workflowEventPullRequest, Status: workflowStatusCompleted, Conclusion: conclusion,
			HeadSHA: pr.HeadSHA, HeadBranch: pr.HeadBranch,
			HeadRepoOwner: pr.HeadRepoOwner, HeadRepoName: pr.HeadRepoName,
			CreatedAt: at, UpdatedAt: at,
		}
	}
	runs := []WorkflowRun{
		run(1, 2001, checkConclusionFail, base),
		run(2, 2002, checkConclusionFail, base.Add(2*time.Minute)),
		run(3, 2003, checkConclusionSuccess, base.Add(5*time.Minute)),
	}
	return pr, checks, runs
}

func TestSelectCurrentPRChecksCountsSupersededFailures(t *testing.T) {
	pr, checks, runs := supersededFailureFixture()
	selection := selectCurrentPRChecks(pr, checks, runs)
	if len(selection.Checks) != 66 {
		t.Fatalf("selected checks = %d, want 66", len(selection.Checks))
	}
	if state := selectedPRChecksState(selection.Checks, selection.ActiveWorkflowRuns); state != checkStatusSuccess {
		t.Fatalf("selected state = %q, want success", state)
	}
	if selection.FailureRecords != 2 {
		t.Fatalf("failure records = %d, want the two superseded failures", selection.FailureRecords)
	}
}

func TestGetPRStatusRecordsSelectedFailureEvidence(t *testing.T) {
	pr, checks, runs := supersededFailureFixture()
	client := NewMockClient()
	client.AddPR(pr)
	client.ReplaceCheckRuns(pr.RepoOwner, pr.RepoName, pr.HeadSHA, checks)
	client.ReplaceWorkflowRuns(pr.RepoOwner, pr.RepoName, pr.HeadSHA, runs)

	status, err := client.GetPRStatus(context.Background(), pr.RepoOwner, pr.RepoName, pr.Number)
	if err != nil {
		t.Fatalf("GetPRStatus() error = %v", err)
	}
	if status.ChecksState != checkStatusSuccess {
		t.Fatalf("ChecksState = %q, want success", status.ChecksState)
	}
	if status.CheckDisplay == nil {
		t.Fatal("CheckDisplay is nil")
	}
	if status.CheckDisplay.State != checkStatusSuccess {
		t.Fatalf("display state = %q, want success", status.CheckDisplay.State)
	}
	if status.CheckDisplay.Source != checkDisplaySourceSelected {
		t.Fatalf("display source = %q, want selected", status.CheckDisplay.Source)
	}
	if status.CheckDisplay.FailureRecords != 2 {
		t.Fatalf("display failure records = %d, want 2", status.CheckDisplay.FailureRecords)
	}

	feedback, err := client.GetPRFeedback(context.Background(), pr.RepoOwner, pr.RepoName, pr.Number)
	if err != nil {
		t.Fatalf("GetPRFeedback() error = %v", err)
	}
	if feedback.checkFailureRecords != 2 {
		t.Fatalf("feedback failure records = %d, want 2", feedback.checkFailureRecords)
	}
}

func TestCheckRecordIsDisplayFailure(t *testing.T) {
	tests := []struct {
		name  string
		check CheckRun
		want  bool
	}{
		{name: "check run failure", check: CheckRun{Source: checkSourceCheckRun, Status: checkStatusCompleted, Conclusion: checkConclusionFail}, want: true},
		{name: "check run timed out", check: CheckRun{Source: checkSourceCheckRun, Status: checkStatusCompleted, Conclusion: checkConclusionTimedOut}, want: true},
		{name: "check run action required", check: CheckRun{Source: checkSourceCheckRun, Status: checkStatusCompleted, Conclusion: checkConclusionActionRequired}, want: true},
		{name: "check run success", check: CheckRun{Source: checkSourceCheckRun, Status: checkStatusCompleted, Conclusion: checkConclusionSuccess}},
		{name: "check run cancelled", check: CheckRun{Source: checkSourceCheckRun, Status: checkStatusCompleted, Conclusion: checkConclusionCancelled}},
		{name: "check run running", check: CheckRun{Source: checkSourceCheckRun, Status: checkStatusInProgress}},
		{name: "completed without conclusion", check: CheckRun{Source: checkSourceCheckRun, Status: checkStatusCompleted}},
		{name: "status context failure", check: CheckRun{Source: checkSourceStatusContext, Status: checkStatusCompleted, Conclusion: checkConclusionFail}, want: true},
		{name: "status context error", check: CheckRun{Source: checkSourceStatusContext, Status: checkStatusCompleted, Conclusion: commitStatusError}, want: true},
		{name: "status context success", check: CheckRun{Source: checkSourceStatusContext, Status: checkStatusCompleted, Conclusion: checkStatusSuccess}},
		{name: "status context pending", check: CheckRun{Source: checkSourceStatusContext, Status: checkStatusInProgress}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := checkRecordIsDisplayFailure(test.check); got != test.want {
				t.Fatalf("checkRecordIsDisplayFailure(%+v) = %v, want %v", test.check, got, test.want)
			}
		})
	}
}
