package github

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestGHClientApproveForkWorkflowRun(t *testing.T) {
	calls := newFakeGH(t, ghResponse{
		Prefix: "api -X POST repos/acme/widget/actions/runs/100/approve",
		Stdout: "{}",
	})
	if err := NewGHClient().ApproveForkWorkflowRun(context.Background(), "acme", "widget", 100); err != nil {
		t.Fatalf("approve fork workflow run: %v", err)
	}
	assertGHArgv(t, calls(t), 0, []string{
		"api", "-X", "POST", "repos/acme/widget/actions/runs/100/approve",
	})
}

func TestGHClientApproveForkWorkflowRunClassifiesRejection(t *testing.T) {
	cases := []struct {
		name   string
		stderr string
		status int
	}{
		{"not found", "gh: Not Found (HTTP 404)\n", http.StatusNotFound},
		{"unprocessable", "gh: Validation Failed (HTTP 422)\n", http.StatusUnprocessableEntity},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			newFakeGH(t, ghResponse{
				Prefix: "api -X POST repos/acme/widget/actions/runs/100/approve",
				Stderr: tc.stderr,
				Exit:   1,
			})
			err := NewGHClient().ApproveForkWorkflowRun(context.Background(), "acme", "widget", 100)
			var apiErr *GitHubAPIError
			if !errors.As(err, &apiErr) || apiErr.StatusCode != tc.status {
				t.Fatalf("approve error = %v, want GitHubAPIError %d", err, tc.status)
			}
		})
	}
}

func TestGHClientApproveForkWorkflowRunDefersWhenGHIsMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	err := NewGHClient().ApproveForkWorkflowRun(context.Background(), "acme", "widget", 100)
	if !errors.Is(err, ErrForkCIApprovalDeferred) {
		t.Fatalf("approve error = %v, want ErrForkCIApprovalDeferred", err)
	}
}

func TestGHClientListPRsByHeadAllStatesFiltersForkAndBranch(t *testing.T) {
	calls := newFakeGH(t, ghResponse{
		Prefix: "api --paginate repos/acme/widget/pulls?state=all&head=contributor%3Afeature&per_page=100 --jq .[]",
		Stdout: `{"number":1,"state":"open","head":{"ref":"Feature","sha":"sha-1","repo":{"id":11,"name":"widget-fork","owner":{"login":"contributor"}}},"base":{"ref":"main","sha":"base"}}
{"number":2,"state":"open","head":{"ref":"feature","sha":"sha-1","repo":{"id":12,"name":"other-fork","owner":{"login":"contributor"}}},"base":{"ref":"main","sha":"base"}}
{"number":3,"state":"open","head":{"ref":"other","sha":"sha-1","repo":{"id":11,"name":"widget-fork","owner":{"login":"contributor"}}},"base":{"ref":"main","sha":"base"}}`,
	})
	prs, complete, err := NewGHClient().ListPRsByHeadAllStates(
		context.Background(), "acme", "widget", "contributor", "widget-fork", "feature",
	)
	if err != nil {
		t.Fatalf("list PRs by head: %v", err)
	}
	if !complete || len(prs) != 1 || prs[0].Number != 1 {
		t.Fatalf("PRs = %#v complete = %v, want only PR 1", prs, complete)
	}
	assertGHArgv(t, calls(t), 0, []string{
		"api", "--paginate",
		"repos/acme/widget/pulls?state=all&head=contributor%3Afeature&per_page=100",
		"--jq", ".[]",
	})
}

func TestGHClientGetWorkflowRun(t *testing.T) {
	calls := newFakeGH(t, ghResponse{
		Prefix: "api repos/acme/widget/actions/runs/100",
		Stdout: `{"id":100,"run_attempt":2,"workflow_id":9,"name":"CI","event":"pull_request",` +
			`"status":"completed","conclusion":"action_required","head_sha":"sha","head_branch":"feature",` +
			`"html_url":"https://github.com/acme/widget/actions/runs/100",` +
			`"head_repository":{"full_name":"contributor/widget-fork","name":"widget-fork","owner":{"login":"contributor"}}}`,
	})
	run, err := NewGHClient().GetWorkflowRun(context.Background(), "acme", "widget", 100)
	if err != nil {
		t.Fatalf("get workflow run: %v", err)
	}
	if run == nil || run.ID != 100 || run.RunAttempt != 2 ||
		run.HeadRepoOwner != "contributor" || run.HeadRepoName != "widget-fork" {
		t.Fatalf("workflow run = %#v, want run 100 attempt 2 with fork identity", run)
	}
	assertGHArgv(t, calls(t), 0, []string{"api", "repos/acme/widget/actions/runs/100"})
}

func TestGHClientGetWorkflowRunCarriesNotFoundStatus(t *testing.T) {
	newFakeGH(t, ghResponse{
		Prefix: "api repos/acme/widget/actions/runs/100",
		Stderr: "gh: Not Found (HTTP 404)\n",
		Exit:   1,
	})
	_, err := NewGHClient().GetWorkflowRun(context.Background(), "acme", "widget", 100)
	var apiErr *GitHubAPIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound {
		t.Fatalf("get workflow run error = %v, want GitHubAPIError 404", err)
	}
}

func TestPATClientGetWorkflowRun(t *testing.T) {
	var method, path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":100,"run_attempt":2,"workflow_id":9,"name":"CI",` +
			`"event":"pull_request","status":"completed","conclusion":"action_required",` +
			`"head_sha":"sha","head_branch":"feature",` +
			`"html_url":"https://github.com/acme/widget/actions/runs/100",` +
			`"head_repository":{"full_name":"contributor/widget-fork","name":"widget-fork","owner":{"login":"contributor"}},` +
			`"pull_requests":[]}`))
	}))
	t.Cleanup(server.Close)
	client := newPATClientPointingAt(t, server.URL)

	run, err := client.GetWorkflowRun(context.Background(), "acme", "widget", 100)
	if err != nil {
		t.Fatalf("get workflow run: %v", err)
	}
	if method != http.MethodGet || path != "/repos/acme/widget/actions/runs/100" {
		t.Fatalf("request = %s %s, want GET run endpoint", method, path)
	}
	if run == nil || run.ID != 100 || run.RunAttempt != 2 ||
		run.Conclusion != workflowConclusionActionRequired ||
		run.HeadRepoOwner != "contributor" || run.HeadRepoName != "widget-fork" {
		t.Fatalf("workflow run = %#v, want decoded run 100", run)
	}
}

func TestPATClientApproveForkWorkflowRun(t *testing.T) {
	var method, path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)
	client := newPATClientPointingAt(t, server.URL)

	if err := client.ApproveForkWorkflowRun(context.Background(), "acme", "widget", 100); err != nil {
		t.Fatalf("approve fork workflow run: %v", err)
	}
	if method != http.MethodPost || path != "/repos/acme/widget/actions/runs/100/approve" {
		t.Fatalf("request = %s %s, want POST approve endpoint", method, path)
	}
}

func TestPATClientApproveForkWorkflowRunCarriesRejectionStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"not approvable"}`, http.StatusUnprocessableEntity)
	}))
	t.Cleanup(server.Close)
	client := newPATClientPointingAt(t, server.URL)

	err := client.ApproveForkWorkflowRun(context.Background(), "acme", "widget", 100)
	var apiErr *GitHubAPIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("approve error = %v, want GitHubAPIError 422", err)
	}
}

func TestPATClientListPRsByHeadAllStatesPaginatesAndFilters(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("page") == "2" {
			_, _ = w.Write([]byte(`[
				{"number":2,"state":"open","head":{"ref":"feature","sha":"sha-2","repo":{"id":12,"name":"other-fork","owner":{"login":"contributor"}}},"base":{"ref":"main","sha":"base"}},
				{"number":3,"state":"open","head":{"ref":"Feature","sha":"sha-3","repo":{"id":11,"name":"widget-fork","owner":{"login":"contributor"}}},"base":{"ref":"main","sha":"base"}}
			]`))
			return
		}
		w.Header().Set("Link", `<https://api.github.com`+r.URL.Path+`?page=2>; rel="next"`)
		_, _ = w.Write([]byte(`[
			{"number":1,"state":"open","head":{"ref":"feature","sha":"sha-1","repo":{"id":11,"name":"widget-fork","owner":{"login":"contributor"}}},"base":{"ref":"main","sha":"base"}}
		]`))
	}))
	t.Cleanup(server.Close)
	client := newPATClientPointingAt(t, server.URL)

	prs, complete, err := client.ListPRsByHeadAllStates(
		context.Background(), "acme", "widget", "contributor", "widget-fork", "feature",
	)
	if err != nil {
		t.Fatalf("list PRs by head: %v", err)
	}
	if !complete || requests.Load() != 2 {
		t.Fatalf("complete = %v requests = %d, want complete after two pages", complete, requests.Load())
	}
	if len(prs) != 2 || prs[0].Number != 1 || prs[1].Number != 3 {
		t.Fatalf("PRs = %#v, want only the matching fork branch", prs)
	}
}

func TestPATClientListPRsByHeadAllStatesError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)
	client := newPATClientPointingAt(t, server.URL)

	prs, complete, err := client.ListPRsByHeadAllStates(
		context.Background(), "acme", "widget", "contributor", "widget-fork", "feature",
	)
	if err == nil || complete || len(prs) != 0 {
		t.Fatalf("prs = %#v complete = %v err = %v, want an error", prs, complete, err)
	}
}

func TestForkCIClientApprovalDefersOnStaleOperationFence(t *testing.T) {
	ctx := withGitHubOperationFence(context.Background(), &Service{}, "ws-1", &resolvedServiceClient{
		Principal: AuthPrincipal{GitHubHost: "github.enterprise.test"},
	})
	if err := NewGHClient().ApproveForkWorkflowRun(ctx, "acme", "widget", 100); !errors.Is(err, ErrForkCIApprovalDeferred) {
		t.Fatalf("gh approval error = %v, want ErrForkCIApprovalDeferred", err)
	}
	if err := NewPATClient("token").ApproveForkWorkflowRun(ctx, "acme", "widget", 100); !errors.Is(err, ErrForkCIApprovalDeferred) {
		t.Fatalf("pat approval error = %v, want ErrForkCIApprovalDeferred", err)
	}
}
