package backendapp

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/task/statussummary"
)

func newStatusSummaryTestStore(t *testing.T) *github.Store {
	t.Helper()
	dbConn, err := db.OpenSQLite(filepath.Join(t.TempDir(), "github.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	sqlxDB := sqlx.NewDb(dbConn, "sqlite3")
	t.Cleanup(func() { _ = sqlxDB.Close() })
	if _, err := sqlxDB.Exec(`CREATE TABLE tasks (id TEXT PRIMARY KEY, workspace_id TEXT, archived_at DATETIME);
		CREATE TABLE repositories (id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL);
		CREATE TABLE task_repositories (task_id TEXT NOT NULL, repository_id TEXT NOT NULL, position INTEGER NOT NULL DEFAULT 0)`); err != nil {
		t.Fatalf("create tasks table: %v", err)
	}
	if _, err := sqlxDB.Exec(`CREATE TABLE workspaces (id TEXT PRIMARY KEY)`); err != nil {
		t.Fatalf("create workspaces table: %v", err)
	}
	store, err := github.NewStore(sqlxDB, sqlxDB)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	return store
}

func TestTaskStatusSummaryPRKeyMatchesLiveEventIdentity(t *testing.T) {
	tests := []struct {
		name string
		pr   *github.TaskPR
		want string
	}{
		{
			name: "repository and number",
			pr:   &github.TaskPR{ID: "association-1", RepositoryID: "repo-a", PRNumber: 42, PRURL: "https://example.test/42"},
			want: "repo-a#42",
		},
		{
			name: "legacy URL",
			pr:   &github.TaskPR{ID: "association-2", PRNumber: 42, PRURL: "https://example.test/42"},
			want: "https://example.test/42",
		},
		{
			name: "repository only",
			pr:   &github.TaskPR{ID: "association-3", RepositoryID: "repo-a"},
			want: "repo-a",
		},
		{
			name: "number only",
			pr:   &github.TaskPR{ID: "association-4", PRNumber: 42},
			want: "#42",
		},
		{
			name: "association without source identity",
			pr:   &github.TaskPR{ID: "association-5"},
			want: "",
		},
		{
			name: "nil pull request",
			want: "",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := taskStatusSummaryPRKey(test.pr); got != test.want {
				t.Fatalf("taskStatusSummaryPRKey() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestTaskStatusRuntimeProvidersTreatNilOrchestratorAsAbsent(t *testing.T) {
	activityProvider, countQueuedPrompts := taskStatusRuntimeProviders(nil)
	if activityProvider != nil {
		t.Fatalf("activity provider = %#v, want nil", activityProvider)
	}
	if countQueuedPrompts != nil {
		t.Fatal("queued prompt counter should be nil without an orchestrator")
	}
}

func TestGitHubTaskStatusSummaryPRReaderIncludesCheckDisplay(t *testing.T) {
	ctx := context.Background()
	store := newStatusSummaryTestStore(t)
	displayPR := &github.TaskPR{
		TaskID: "task-display-summary", RepositoryID: "repo-display-summary", PRNumber: 42,
		PRURL: "https://example.test/42", State: "open", HeadSHA: "head-a", CreatedAt: time.Now().UTC(),
		ChecksState: "failure",
		CheckSummary: &github.CheckSummary{
			HeadSHA: "head-a", Observed: 2, Skipped: 0,
			Display: &github.CheckDisplayObservation{State: "pending", ObservedAt: time.Now().UTC()},
		},
	}
	if err := store.CreateTaskPR(ctx, displayPR); err != nil {
		t.Fatalf("CreateTaskPR: %v", err)
	}
	reader := &githubTaskStatusSummaryPRReader{
		gh: github.NewService(nil, "", nil, store, nil, nil),
	}
	result, err := reader.ListTaskStatusSummaryPullRequests(ctx, []string{displayPR.TaskID})
	if err != nil {
		t.Fatalf("ListTaskStatusSummaryPullRequests: %v", err)
	}
	inputs := result[displayPR.TaskID]
	if len(inputs) != 1 {
		t.Fatalf("summary inputs = %+v, want one input", inputs)
	}
	input := inputs[0]
	if !input.CheckDisplayObserved || input.CheckDisplayState != "pending" || input.CheckDisplayHeadSHA != "head-a" {
		t.Fatalf("display input = %+v, want observed pending head-a", input)
	}
	if input.ChecksState != "failure" {
		t.Fatalf("ChecksState = %q, want provider failure", input.ChecksState)
	}
	displayPR.CheckSummary.Display = &github.CheckDisplayObservation{
		State: "failure", Source: "selected", ObservedAt: time.Now().UTC(), HasActiveChecks: true,
	}
	if err := store.UpdateTaskPR(ctx, displayPR); err != nil {
		t.Fatalf("UpdateTaskPR: %v", err)
	}
	result, err = reader.ListTaskStatusSummaryPullRequests(ctx, []string{displayPR.TaskID})
	if err != nil || len(result[displayPR.TaskID]) != 1 {
		t.Fatalf("mixed summary inputs = %+v, err = %v", result, err)
	}
	if !result[displayPR.TaskID][0].CheckDisplayActive {
		t.Fatal("adapter lost selected activity")
	}
}

func TestGitHubTaskStatusSummaryPRReaderPreservesMergeQueueState(t *testing.T) {
	ctx := context.Background()
	store := newStatusSummaryTestStore(t)
	queuePR := &github.TaskPR{
		TaskID: "task-queue-summary", RepositoryID: "repo-queue-summary", PRNumber: 42,
		PRURL: "https://example.test/42", State: "open", CreatedAt: time.Now().UTC(),
		MergeQueueState: "queued",
	}
	if err := store.CreateTaskPR(ctx, queuePR); err != nil {
		t.Fatalf("CreateTaskPR: %v", err)
	}

	reader := &githubTaskStatusSummaryPRReader{
		gh: github.NewService(nil, "", nil, store, nil, nil),
	}
	result, err := reader.ListTaskStatusSummaryPullRequests(ctx, []string{queuePR.TaskID})
	if err != nil {
		t.Fatalf("ListTaskStatusSummaryPullRequests: %v", err)
	}
	inputs := result[queuePR.TaskID]
	if len(inputs) != 1 {
		t.Fatalf("summary inputs = %+v, want one input", inputs)
	}
	if inputs[0].MergeQueueState != queuePR.MergeQueueState {
		t.Fatalf("MergeQueueState = %q, want %q", inputs[0].MergeQueueState, queuePR.MergeQueueState)
	}
}

// @covers AC-INTEGRATIONS-GITHUB-WORKFLOW-ATTENTION-003.7
func TestGitHubTaskStatusSummaryPRReaderIncludesWorkflowApprovalIdentity(t *testing.T) {
	ctx := context.Background()
	store := newStatusSummaryTestStore(t)
	isDraft := false
	requiredReviews := 2
	reviewDecision := "REVIEW_REQUIRED"
	approvalPR := &github.TaskPR{
		TaskID: "task-workflow-approval-summary", RepositoryID: "repo-workflow-approval-summary", PRNumber: 42,
		Owner: "contributor", Repo: "fork", PRURL: "https://example.test/42", State: "open", HeadSHA: "head-a", CreatedAt: time.Now().UTC(),
		IsDraft: &isDraft, RequiredReviews: &requiredReviews, ReviewCount: 0,
		InboxEvidence: &github.InboxEvidence{
			ReviewPolicy: &github.InboxEvidenceGroup{
				HeadSHA: "head-a", ObservedAt: time.Now().UTC(), Scope: "current", ReviewDecision: &reviewDecision,
			},
		},
		WorkflowAttention: &github.WorkflowAttention{
			State:      github.WorkflowAttentionApprovalRequired,
			HeadSHA:    "head-a",
			ObservedAt: time.Now().UTC(),
			Stale:      true,
		},
	}
	if err := store.CreateTaskPR(ctx, approvalPR); err != nil {
		t.Fatalf("CreateTaskPR: %v", err)
	}

	reader := &githubTaskStatusSummaryPRReader{
		gh: github.NewService(nil, "", nil, store, nil, nil),
	}
	result, err := reader.ListTaskStatusSummaryPullRequests(ctx, []string{approvalPR.TaskID})
	if err != nil {
		t.Fatalf("ListTaskStatusSummaryPullRequests: %v", err)
	}
	inputs := result[approvalPR.TaskID]
	if len(inputs) != 1 {
		t.Fatalf("summary inputs = %+v, want one input", inputs)
	}
	if inputs[0].HeadSHA != "head-a" || inputs[0].WorkflowAttentionState != "approval_required" ||
		inputs[0].WorkflowAttentionHeadSHA != "head-a" || !inputs[0].WorkflowAttentionStale ||
		inputs[0].Owner != "contributor" || inputs[0].Repo != "fork" {
		t.Fatalf("workflow approval input = %+v", inputs[0])
	}
	if inputs[0].IsDraft == nil || *inputs[0].IsDraft || inputs[0].RequiredReviewsUnmet == nil || !*inputs[0].RequiredReviewsUnmet {
		t.Fatalf("stored draft/review decision input = %+v, want explicit non-draft and review shortfall", inputs[0])
	}
	summary := statussummary.BuildFromAuthoritative(statussummary.RebuildInput{
		PRObserved:   true,
		PullRequests: inputs,
		Now:          time.Now().UTC(),
	})
	encoded, err := json.Marshal(summary.PullRequest)
	if err != nil {
		t.Fatalf("marshal task pull request summary: %v", err)
	}
	var fields map[string]interface{}
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatalf("unmarshal task pull request summary: %v", err)
	}
	if fields["workflow_approval_required"] != true || fields["workflow_approval_stale"] != true ||
		fields["workflow_approval_pr_number"] != float64(42) ||
		fields["workflow_approval_repository"] != "contributor/fork" {
		t.Fatalf("serialized workflow approval projection = %s", encoded)
	}
}

// @covers AC-INTEGRATIONS-GITHUB-PR-MERGE-QUEUE-002.10
func TestGitHubTaskStatusSummaryPRReaderIncludesPerPRAutomationFlags(t *testing.T) {
	ctx := context.Background()
	store := newStatusSummaryTestStore(t)
	queuePR := &github.TaskPR{
		TaskID: "task-automation-summary", RepositoryID: "repo-automation-summary", PRNumber: 42,
		PRURL: "https://example.test/42", State: "open", CreatedAt: time.Now().UTC(),
	}
	if err := store.CreateTaskPR(ctx, queuePR); err != nil {
		t.Fatalf("CreateTaskPR: %v", err)
	}
	autoFix := true
	autoMerge := true
	if _, err := store.UpdateTaskPRAutomationOptions(ctx, queuePR.TaskID, queuePR.RepositoryID, queuePR.PRNumber,
		github.TaskPRAutomationOptionsPatch{AutoFixEnabled: &autoFix, AutoMergeEnabled: &autoMerge}, false,
	); err != nil {
		t.Fatalf("UpdateTaskPRAutomationOptions: %v", err)
	}

	reader := &githubTaskStatusSummaryPRReader{
		gh: github.NewService(nil, "", nil, store, nil, nil),
	}
	result, err := reader.ListTaskStatusSummaryPullRequests(ctx, []string{queuePR.TaskID})
	if err != nil {
		t.Fatalf("ListTaskStatusSummaryPullRequests: %v", err)
	}
	inputs := result[queuePR.TaskID]
	if len(inputs) != 1 {
		t.Fatalf("summary inputs = %+v, want one input", inputs)
	}
	if !inputs[0].AutoFixEnabled || !inputs[0].AutoMergeEnabled {
		t.Fatalf("automation flags = %+v, want both enabled", inputs[0])
	}
}

// @covers AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.2, AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.7
func TestGitHubTaskStatusSummaryPRReaderProjectsCIState(t *testing.T) {
	ctx := context.Background()
	store := newStatusSummaryTestStore(t)
	failingPR := &github.TaskPR{
		TaskID: "task-ci-summary", RepositoryID: "repo-ci-summary", PRNumber: 42,
		Owner: "acme", Repo: "widget", PRURL: "https://example.test/42",
		State: "open", ChecksState: "failure", CreatedAt: time.Now().UTC(),
	}
	terminalPR := &github.TaskPR{
		TaskID: "task-ci-summary-terminal", RepositoryID: "repo-ci-terminal", PRNumber: 43,
		Owner: "acme", Repo: "widget", PRURL: "https://example.test/43",
		State: "merged", ChecksState: "failure", CreatedAt: time.Now().UTC(),
	}
	for _, pr := range []*github.TaskPR{failingPR, terminalPR} {
		if err := store.CreateTaskPR(ctx, pr); err != nil {
			t.Fatalf("CreateTaskPR: %v", err)
		}
	}
	reader := &githubTaskStatusSummaryPRReader{
		gh: github.NewService(nil, "", nil, store, nil, nil),
	}
	result, err := reader.ListTaskStatusSummaryPullRequests(ctx, []string{failingPR.TaskID, terminalPR.TaskID})
	if err != nil {
		t.Fatalf("ListTaskStatusSummaryPullRequests: %v", err)
	}
	failingSummary := statussummary.BuildFromAuthoritative(statussummary.RebuildInput{
		PRObserved: true, PullRequests: result[failingPR.TaskID], Now: time.Now().UTC(),
	}).PullRequest
	if failingSummary == nil || failingSummary.CIState != "failed" ||
		failingSummary.CIPRNumber != 42 || failingSummary.CIRepository != "acme/widget" {
		t.Fatalf("failing CI projection = %+v", failingSummary)
	}
	terminalSummary := statussummary.BuildFromAuthoritative(statussummary.RebuildInput{
		PRObserved: true, PullRequests: result[terminalPR.TaskID], Now: time.Now().UTC(),
	}).PullRequest
	if terminalSummary == nil || terminalSummary.CIState != "none" || terminalSummary.CIPRNumber != 0 {
		t.Fatalf("terminal CI projection = %+v, want explicit none", terminalSummary)
	}
}
