package github

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const replayHead = "86eb81106907b8d317fc32ac0ae5baf21beb36b1"

func completionReplayResponses(t *testing.T, secondPage bool) map[string]string {
	t.Helper()
	const source = "repos/acme/widget/"
	repo := `{"id":901,"name":"widget","full_name":"acme/widget","owner":{"login":"acme"},"default_branch":"main"}`
	head := `{"ref":"feature","sha":"` + replayHead + `","repo":` + repo + `}`
	const at = "2026-12-28T15:22:37Z"
	replies := map[string]string{
		source + "pulls/42":                 `{"number":42,"state":"open","draft":false,"created_at":"` + at + `","head":` + head + `,"base":{"ref":"main","sha":"base-a","repo":` + repo + `},"user":{"node_id":"owner","login":"owner"}}`,
		source + "branches/main/protection": "{}",
		source + "rulesets":                 `[{"id":7,"enforcement":"active"}]`,
		"apps/github-actions":               `{"id":15368,"slug":"github-actions"}`,
		"users/github-actions%5Bbot%5D":     `{"id":41898282,"type":"Bot","login":"github-actions[bot]"}`,
	}
	status := source + "commits/" + replayHead + "/statuses"
	gate := `[{"id":321,"context":"Full CI Gate","state":"success","created_at":"` + at + `","updated_at":"` + at + `","creator":` + replies["users/github-actions%5Bbot%5D"] + ` }]`
	replies[status] = gate
	if secondPage {
		replies[status] = "[" + strings.Repeat(`{"context":"optional"},`, 99) + `{"context":"optional"}]`
		replies[status+"?page=2"] = gate
	}
	var runs, nodes, checks, files []string
	rules := []string{`{"context":"Full CI Gate","integration_id":15368}`}
	for i := 1; i <= 4; i++ {
		path := fmt.Sprintf(".github/workflows/test%d.yml", i)
		runs = append(runs, fmt.Sprintf(`{"id":%d,"node_id":"run%d","workflow_id":%d,"path":%q,"event":"pull_request","run_attempt":1,"check_suite_id":%d,"status":"completed","conclusion":"success","head_branch":"feature","head_sha":%q,"created_at":%q,"head_repository":%s,"pull_requests":[{"number":42,"head":%s}]}`, i, i, i, path, i, replayHead, at, repo, head))
		nodes = append(nodes, fmt.Sprintf(`{"id":"run%d","runAttempt":1,"file":{"repositoryName":"acme/widget","path":%q,"repositoryFileUrl":"https://github.com/acme/widget/blob/%s/%s"}}`, i, path, replayHead, path))
		files = append(files, fmt.Sprintf(`"f%d":{"object":{"isTruncated":false,"text":"on:\n  pull_request:\n    branches: [main]\n    types: [labeled, synchronize, reopened]\n"}}`, i-1))
		var jobs []string
		n := 1
		if i == 1 {
			n = 3
		}
		for j := 0; j < n; j++ {
			id := 10*i + j
			checks = append(checks, fmt.Sprintf(`{"id":%d,"name":"job%d","app":{"id":15368},"check_suite":{"id":%d},"status":"completed","conclusion":"success"}`, id, id, i))
			rules = append(rules, fmt.Sprintf(`{"context":"job%d"}`, id))
			jobs = append(jobs, fmt.Sprintf(`{"id":%d,"check_run_url":"https://api.github.com/repos/acme/widget/check-runs/%d","name":"job%d","status":"completed","conclusion":"success"}`, id, id, id))
		}
		replies[fmt.Sprintf("%sactions/runs/%d/attempts/1/jobs", source, i)] = `{"jobs":[` + strings.Join(jobs, ",") + `]}`
	}
	replies[source+"rulesets/7"] = `{"id":7,"target":"branch","enforcement":"active","conditions":{"ref_name":{"include":["refs/heads/main"]}},"rules":[{"type":"required_status_checks","parameters":{"required_status_checks":[` + strings.Join(rules, ",") + `]}}]}`
	replies[source+"commits/"+replayHead+"/check-runs"] = `{"check_runs":[` + strings.Join(checks, ",") + `]}`
	replies[source+"actions/runs"] = `{"workflow_runs":[` + strings.Join(runs, ",") + `]}`
	replies["graphql -f query=query ReadPullRequestReadinessEpoch"] = `{"data":{"nodes":[` + strings.Join(nodes, ",") + `],"repository":{"pullRequest":{"reviewThreads":{"nodes":[],"totalCount":0},"timelineItems":{"nodes":[],"pageInfo":{"hasNextPage":false}}}}}}`
	replies["graphql -f query=query CompletionDefinitions"] = `{"data":{` + strings.Join(files, ",") + `}}`
	return replies
}

func replayClient(t *testing.T, cli bool, replies map[string]string) (Client, func() int) {
	t.Helper()
	if cli {
		var responses []ghResponse
		for prefix, body := range replies {

			if strings.HasSuffix(prefix, "/statuses") {
				prefix += "?page=1"
			}
			if strings.HasSuffix(prefix, "/rulesets") || strings.HasSuffix(prefix, "/actions/runs") {
				prefix += "?"
			}
			responses = append(responses, ghResponse{Prefix: "api " + prefix, Stdout: body})
		}
		slices.SortFunc(responses, func(a, b ghResponse) int { return len(b.Prefix) - len(a.Prefix) })
		calls := newFakeGH(t, responses...)
		return NewGHClient(), func() int { return len(calls(t)) }
	}
	count := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count++
		key := strings.TrimPrefix(r.URL.EscapedPath(), "/")
		if key == "graphql" {
			var payload struct{ Query string }
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Error(err)
			}
			key += " -f query=query " + strings.FieldsFunc(payload.Query, func(r rune) bool { return r == ' ' || r == '(' })[1]
		} else if r.Method != "GET" {
			t.Errorf("unexpected mutation %s", r.Method)
		}
		if r.URL.Query().Get("page") == "2" {
			key += "?page=2"
		}
		body, ok := replies[key]
		if !ok {
			t.Errorf("unexpected read %s", key)
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	return newPATClientPointingAt(t, server.URL), func() int { return count }
}

func TestWorkflowCompletionProviderReplayClients(t *testing.T) {
	for _, cli := range []bool{false, true} {
		for _, tc := range []struct {
			paged, review bool
			want          int
		}{{false, false, 29}, {true, false, 31}, {false, true, 31}, {true, true, 32}} {
			paged := tc.paged
			t.Run(fmt.Sprintf("gh=%t/paged=%t/review=%t", cli, paged, tc.review), func(t *testing.T) {
				replies := completionReplayResponses(t, paged)
				replies["repos/acme/widget/pulls/42/reviews"] = `[{"id":8,"state":"APPROVED","commit_id":"` + replayHead + `","submitted_at":"2026-12-28T15:40:00Z","author_association":"COLLABORATOR","user":{"node_id":"U_2","login":"reviewer","type":"User"}}]`
				client, count := replayClient(t, cli, replies)
				predicate := CompletionPredicateInput{State: "ready", RequiredCI: true, HumanApproval: tc.review, ResolvedThreads: tc.review}
				evidence, err := readReplay(client, predicate)
				if tc.want == 32 {
					require.ErrorIs(t, err, ErrWorkflowCompletionReadBudgetExceeded)
					require.Equal(t, 32, count())
					return
				}
				require.NoError(t, err)
				result := EvaluateCompletionEvidence(predicate, evidence)
				require.True(t, result.Satisfied, "calls=%d result=%+v checks=%d", count(), result, len(evidence.Checks))
				require.Len(t, evidence.Checks, 7)
				require.Equal(t, tc.want, count())
			})
		}
	}
}

func TestWorkflowCompletionDeploymentReview(t *testing.T) {
	const key = "repos/acme/widget/actions/runs/99/pending_deployments"
	const pending = `[{"environment":{"id":1,"name":"prod"},"wait_timer":0,"reviewers":[{"type":"Team","reviewer":{"id":2}}]}]`
	candidate := &TaskPR{Owner: "acme", Repo: "widget", GitHubHost: "github.com"}
	run := WorkflowRun{ID: 99, RunAttempt: 1, Status: "waiting", HTMLURL: "https://github.com/acme/widget/actions/runs/99?private=1"}
	for _, tc := range []struct {
		name, reply string
		check       *CheckRun
		reason      string
		reads       int
	}{
		{"workflow", pending, nil, "deployment_approval_required", 1},
		{"timer", strings.Replace(pending, "timer\":0", "timer\":60", 1), nil, "required_check_held", 1},
		{"optional", pending, &CheckRun{Status: "completed", Conclusion: "success"}, "", 0},
		{"job", pending, &CheckRun{Status: "waiting", deploymentEnv: "prod"}, "deployment_approval_required", 1},
		{"unrelated", pending, &CheckRun{Status: "waiting", deploymentEnv: "dev"}, "required_check_held", 1},
		{"ambiguous", pending, &CheckRun{Status: "waiting"}, "required_check_held", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, count := replayClient(t, false, map[string]string{key: tc.reply})
			check := newCompletionProof().runEvidence(context.Background(), client, candidate, run, "test", tc.check)
			result := evaluateRequiredChecks(CompletionProviderEvidence{CheckInventoryComplete: true, CheckRegistrationKnown: true, CheckRegistrationProven: true, Checks: []CompletionCheckEvidence{check}})
			require.Equal(t, tc.reason, result.Reason)
			require.Equal(t, tc.reason == "", result.Satisfied)
			require.Equal(t, tc.reads, count())
			require.Equal(t, "https://github.com/acme/widget/actions/runs/99", check.Link)
		})
	}
}

func TestWorkflowCompletionUntrustedEvidence(t *testing.T) {
	for _, tc := range []struct{ name, endpoint, old, new string }{
		{"other bot", "users/github-actions%5Bbot%5D", "41898282", "1234"},
		{"different app", "apps/github-actions", "15368", "1234"},
		{"wrong file origin", "graphql -f query=query ReadPullRequestReadinessEpoch", "github.com", "other.example"},
		{"different attempt", "graphql -f query=query ReadPullRequestReadinessEpoch", "runAttempt\":1", "runAttempt\":2"},
		{"incomplete blob", "graphql -f query=query CompletionDefinitions", "isTruncated\":false", "isTruncated\":true"},
		{"wrong job", "repos/acme/widget/actions/runs/1/attempts/1/jobs", "check-runs/10", "check-runs/19"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			replies := completionReplayResponses(t, false)
			replies[tc.endpoint] = strings.Replace(replies[tc.endpoint], tc.old, tc.new, 1)
			client, _ := replayClient(t, false, replies)
			evidence, err := readReplay(client, CompletionPredicateInput{State: "ready", RequiredCI: true})
			require.NoError(t, err)
			require.Equal(t, "check_registration_unknown", evaluateRequiredChecks(evidence).Reason)
		})
	}
}

func readReplay(client Client, predicate CompletionPredicateInput) (CompletionProviderEvidence, error) {
	service := workflowEvidenceService(client, map[GitHubAppCapability]bool{CapabilityPullRequestRead: true, CapabilityRepositoryRead: true, CapabilityChecksRead: true, CapabilityStatusesRead: true, CapabilityActionsRead: true, CapabilityBranchProtectionRead: true})
	return service.ReadWorkflowCompletionProviderEvidence(context.Background(), "workspace", &TaskPR{WorkspaceID: "workspace", RepositoryID: "repo", Owner: "acme", Repo: "widget", PRNumber: 42, PRURL: "https://github.com/acme/widget/pull/42", GitHubHost: "github.com"}, predicate)
}
