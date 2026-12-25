package github

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestPATClient_FetchWorkflowCompletionRuleInventory(t *testing.T) {
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.RequestURI())
		if r.Method != http.MethodGet {
			t.Fatalf("method = %q, want GET", r.Method)
		}
		switch r.URL.Path {
		case "/repos/acme/widget/branches/main/protection":
			_, _ = w.Write([]byte(`{"required_status_checks":{"contexts":["legacy-ci"],"checks":[{"context":"build","app_id":15368},{"context":"any-source","app_id":-1}]}}`))
		case "/repos/acme/widget/rulesets":
			if r.URL.Query().Get("includes_parents") != "true" || r.URL.Query().Get("targets") != "branch" || r.URL.Query().Get("per_page") != "100" {
				t.Fatalf("ruleset query = %q, want inherited branch rulesets at page size 100", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`[{"id":7,"enforcement":"active"},{"id":8,"enforcement":"evaluate"}]`))
		case "/repos/acme/widget/rulesets/7":
			_, _ = w.Write([]byte(`{
				"id":7,"target":"branch","source_type":"Organization","enforcement":"active",
				"conditions":{"ref_name":{"include":["refs/heads/main"],"exclude":[]}},
				"rules":[
					{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"ruleset-ci","integration_id":41},{"context":"ruleset-any","integration_id":-1}]}},
					{"type":"workflows","parameters":{"workflows":[{"repository_id":123,"path":".github/workflows/required.yml","ref":"main","sha":"def456"}]}}
				]}`))
		default:
			t.Fatalf("unexpected provider path %q", r.URL.Path)
		}
	}))
	t.Cleanup(server.Close)
	client := newPATClientPointingAt(t, server.URL)

	inventory, err := client.FetchWorkflowCompletionRuleInventory(context.Background(), "acme", "widget", "main", "main")
	if err != nil {
		t.Fatalf("FetchWorkflowCompletionRuleInventory: %v", err)
	}
	wantChecks := []RequiredStatusCheck{
		{Context: "any-source"},
		{Context: "build", AppID: 15368},
		{Context: "legacy-ci"},
		{Context: "ruleset-any"},
		{Context: "ruleset-ci", AppID: 41},
	}
	if !reflect.DeepEqual(inventory.RequiredChecks, wantChecks) {
		t.Fatalf("required checks = %#v, want %#v", inventory.RequiredChecks, wantChecks)
	}
	wantWorkflows := []RequiredWorkflow{{
		RepositoryID: 123, Path: ".github/workflows/required.yml", Ref: "main", SHA: "def456",
	}}
	if !reflect.DeepEqual(inventory.RequiredWorkflows, wantWorkflows) {
		t.Fatalf("required workflows = %#v, want %#v", inventory.RequiredWorkflows, wantWorkflows)
	}
	if len(requests) != 3 {
		t.Fatalf("provider requests = %d, want protection, ruleset inventory, and one active ruleset detail", len(requests))
	}
}

func TestUnrestrictedRequiredStatusCheckMatchesBothSources(t *testing.T) {
	protection := branchProtectionFromResponse(rawBranchProtectionResponse{
		RequiredStatusChecks: &branchProtectionRequiredStatusChecks{
			Contexts: []string{"legacy-status"},
			Checks:   []RequiredStatusCheck{{Context: "unrestricted-check", AppID: -1}},
		},
	})
	checks := map[string]RequiredStatusCheck{}
	for _, check := range protection.RequiredStatusChecks {
		checks[check.Context] = check
	}
	if checks["unrestricted-check"].AppID != 0 {
		t.Fatalf("negative branch-protection app_id = %d, want unrestricted zero", checks["unrestricted-check"].AppID)
	}
	if checks["legacy-status"].AppID != 0 {
		t.Fatalf("legacy status context app_id = %d, want unrestricted zero", checks["legacy-status"].AppID)
	}

	startedAt := time.Date(2026, 12, 23, 9, 59, 0, 0, time.UTC)
	completedAt := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	checkRun := CheckRun{
		ID: 1, AppID: 42, CheckSuiteID: 2, WorkflowRunID: 3, Name: "unrestricted-check",
		Source: checkSourceCheckRun, Status: checkStatusCompleted, Conclusion: checkConclusionSuccess,
	}
	statusContext := CheckRun{
		ID: 4, Name: "legacy-status", Source: checkSourceStatusContext, CommitRef: "head-sha",
		Status: checkStatusCompleted, StartedAt: &startedAt, CompletedAt: &completedAt,
	}
	pr := &PR{HeadSHA: "head-sha"}
	if !workflowCompletionCheckMatchesRequired(checkRun, checks["unrestricted-check"]) {
		t.Fatal("ordinary check run did not satisfy an unrestricted required check")
	}
	if !workflowCompletionCheckMatchesRequired(statusContext, checks["legacy-status"]) {
		t.Fatal("status context did not satisfy an unrestricted required check")
	}
	if !currentCommitStatusIsProven(pr, statusContext, checks["legacy-status"]) {
		t.Fatal("proven status context did not satisfy an unrestricted required check")
	}
}

func TestReadPullRequestReadinessEpoch(t *testing.T) {
	createdAt := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	readyAt := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	convertedAt := readyAt.Add(time.Hour)
	latestReadyAt := convertedAt.Add(time.Hour)
	executor := &completionTimelineExecutor{responses: []string{
		`{"data":{"repository":{"pullRequest":{"timelineItems":{"nodes":[{"__typename":"ReadyForReviewEvent","id":"ready-first","createdAt":"` + readyAt.Format(time.RFC3339) + `"}],"pageInfo":{"hasNextPage":true,"endCursor":"cursor-1"}}}}}}`,
		`{"data":{"repository":{"pullRequest":{"timelineItems":{"nodes":[{"__typename":"ConvertToDraftEvent","id":"draft-again","createdAt":"` + convertedAt.Format(time.RFC3339) + `"},{"__typename":"ReadyForReviewEvent","id":"ready-latest","createdAt":"` + latestReadyAt.Format(time.RFC3339) + `"}],"pageInfo":{"hasNextPage":false,"endCursor":"cursor-2"}}}}}}`,
	}}

	epoch, err := readPullRequestReadinessEpoch(context.Background(), executor, "acme", "widget", 42, createdAt, false)
	if err != nil {
		t.Fatalf("readPullRequestReadinessEpoch: %v", err)
	}
	if !epoch.Known || epoch.EventID != "ready-latest" || !epoch.StartedAt.Equal(latestReadyAt) {
		t.Fatalf("readiness epoch = %+v, want latest promotion at %s", epoch, latestReadyAt)
	}
	if len(executor.queries) != 2 || !strings.Contains(executor.queries[0], "timelineItems(first: 100") ||
		!strings.Contains(executor.queries[0], "READY_FOR_REVIEW_EVENT") || !strings.Contains(executor.queries[0], "CONVERT_TO_DRAFT_EVENT") {
		t.Fatalf("timeline queries = %#v, want both readiness event types and two pages", executor.queries)
	}
	if executor.variables[0]["after"] != nil || executor.variables[1]["after"] != "cursor-1" {
		t.Fatalf("timeline cursors = %#v, want initial read and cursor-1", executor.variables)
	}
}

func TestReadPullRequestReadinessEpochRejectsPartialGraphQLErrors(t *testing.T) {
	createdAt := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	executor := &completionTimelineExecutor{responses: []string{
		`{"data":{"repository":{"pullRequest":{"timelineItems":{"nodes":[{"__typename":"ReadyForReviewEvent","id":"ready-1","createdAt":"2026-12-20T12:00:00Z"}],"pageInfo":{"hasNextPage":false}}}}},"errors":[{"message":"Resource not accessible"}]}`,
	}}

	epoch, err := readPullRequestReadinessEpoch(context.Background(), executor, "acme", "widget", 42, createdAt, false)
	if err == nil {
		t.Fatalf("readPullRequestReadinessEpoch returned epoch %+v without rejecting partial GraphQL data", epoch)
	}
	if epoch.Known {
		t.Fatalf("partial GraphQL data established readiness epoch %+v", epoch)
	}
}

func TestWorkflowCompletionEvidenceHelpers(t *testing.T) {
	t.Run("workflow run path", func(t *testing.T) {
		path, revision, ok := splitWorkflowRunPath(".github/workflows/ci.yml@refs/heads/main")
		if !ok || path != ".github/workflows/ci.yml" || revision != "refs/heads/main" {
			t.Fatalf("splitWorkflowRunPath = (%q, %q, %v)", path, revision, ok)
		}
		for _, invalid := range []string{
			".github/workflows/ci.yml",
			".github/workflows/../secrets.yml@main",
			"/etc/ci.yml@main",
			".github/workflows/ci.json@main",
			".github/workflows/ci.yml@",
		} {
			if _, _, ok := splitWorkflowRunPath(invalid); ok {
				t.Errorf("splitWorkflowRunPath(%q) succeeded, want rejection", invalid)
			}
		}
	})

	t.Run("latest workflow attempt", func(t *testing.T) {
		older := WorkflowRun{ID: 88, RunAttempt: 1}
		latest := WorkflowRun{ID: 88, RunAttempt: 2}
		runs := []WorkflowRun{older, latest}
		if !latestWorkflowRunAttempt(latest, runs) {
			t.Fatal("latest workflow attempt was rejected")
		}
		if latestWorkflowRunAttempt(older, runs) {
			t.Fatal("superseded workflow attempt was accepted")
		}
		ambiguous := slices.Concat(runs, []WorkflowRun{{ID: 88, RunAttempt: 2, HeadSHA: "different"}})
		if latestWorkflowRunAttempt(latest, ambiguous) {
			t.Fatal("ambiguous workflow attempt was accepted")
		}
	})
}

func TestWorkflowCompletionRulesetDefaultBranchRequiresAnAuthoritativeBranch(t *testing.T) {
	ruleset := completionRuleSet{
		ID: 7, Target: "branch", Enforcement: "active",
		Conditions: completionRuleConditions{RefName: &completionRefNameCondition{
			Include: []string{"~DEFAULT_BRANCH"},
		}},
	}
	if _, err := workflowCompletionRulesetApplies(ruleset, "main", ""); err == nil {
		t.Fatal("ruleset applicability succeeded without the repository default branch")
	}
}

type completionTimelineExecutor struct {
	responses []string
	queries   []string
	variables []map[string]any
}

func (e *completionTimelineExecutor) ExecuteGraphQL(
	_ context.Context,
	query string,
	variables map[string]any,
	out any,
) error {
	e.queries = append(e.queries, query)
	e.variables = append(e.variables, variables)
	response := e.responses[0]
	e.responses = e.responses[1:]
	return json.Unmarshal([]byte(response), out)
}
