package github

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestWorkflowProvider(t *testing.T) {
	t.Run("provider-service", func(t *testing.T) {
		t.Run("fresh workspace read uses current PR and review identity", func(t *testing.T) {
			client := NewMockClient()
			client.SetPRDetail("acme", "widget", 42, &PR{
				Number: 42, RepoOwner: "acme", RepoName: "widget", State: "open", Draft: false,
				IsDraftObserved: true, HeadSHA: "head-fresh", HeadBranch: "feature", HeadRepoID: 901,
				BaseSHA: "base-a", BaseBranch: "main", BaseRepoID: 902, BaseRepoOwner: "acme", BaseRepoName: "widget", AuthorLogin: "author", AuthorID: "U_1",
			}, nil)
			client.ReplaceReviews("acme", "widget", 42, []PRReview{{
				ID: 1, AuthorID: "U_2", Author: "reviewer", AuthorAssociation: "COLLABORATOR",
				State: "APPROVED", HeadSHA: "head-fresh", CreatedAt: time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC),
			}})
			service := workflowEvidenceService(client, map[GitHubAppCapability]bool{
				CapabilityPullRequestRead: true,
			})
			evidence, err := service.ReadWorkflowCompletionProviderEvidence(context.Background(), "workspace", &TaskPR{
				WorkspaceID: "workspace", RepositoryID: "repository", Owner: "acme", Repo: "widget", PRNumber: 42,
				PRURL: "https://github.com/acme/widget/pull/42", GitHubHost: "https://github.com", Source: TaskPRSourceObservation,
			}, CompletionPredicateInput{State: "open", HumanApproval: true})
			require.NoError(t, err)
			require.True(t, evidence.CandidateKnown)
			require.True(t, evidence.CandidateOpen)
			require.Equal(t, "head-fresh", evidence.CandidateHeadSHA)
			require.True(t, evidence.ReviewsComplete)
			require.True(t, evidence.HumanApproved)
		})

		t.Run("green run summary is not complete required check inventory", func(t *testing.T) {
			client := NewMockClient()
			client.SetPRDetail("acme", "widget", 42, &PR{
				Number: 42, RepoOwner: "acme", RepoName: "widget", State: "open", Draft: false,
				IsDraftObserved: true, HeadSHA: "head-fresh", HeadBranch: "feature", HeadRepoID: 901,
				BaseSHA: "base-a", BaseBranch: "main", BaseRepoID: 902, BaseRepoOwner: "acme", BaseRepoName: "widget",
			}, nil)
			service := workflowEvidenceService(client, map[GitHubAppCapability]bool{
				CapabilityPullRequestRead: true, CapabilityChecksRead: true,
				CapabilityActionsRead: true, CapabilityBranchProtectionRead: true,
			})
			evidence, err := service.ReadWorkflowCompletionProviderEvidence(context.Background(), "workspace", &TaskPR{
				WorkspaceID: "workspace", RepositoryID: "repository", Owner: "acme", Repo: "widget", PRNumber: 42,
				PRURL: "https://github.com/acme/widget/pull/42", GitHubHost: "https://github.com",
			}, CompletionPredicateInput{State: "open", RequiredCI: true})
			require.NoError(t, err)
			result := EvaluateCompletionEvidence(CompletionPredicateInput{State: "open", RequiredCI: true}, evidence)
			require.False(t, result.Satisfied)
			require.Equal(t, "checks_access_denied", result.Reason)
		})

		t.Run("approval without stable author identity remains unknown", func(t *testing.T) {
			client := NewMockClient()
			client.SetPRDetail("acme", "widget", 42, &PR{
				Number: 42, RepoOwner: "acme", RepoName: "widget", State: "open", Draft: false,
				IsDraftObserved: true, HeadSHA: "head-fresh", HeadBranch: "feature", HeadRepoID: 901,
				BaseSHA: "base-a", BaseBranch: "main", BaseRepoID: 902, BaseRepoOwner: "acme", BaseRepoName: "widget",
				AuthorLogin: "author", AuthorID: "U_1",
			}, nil)
			client.ReplaceReviews("acme", "widget", 42, []PRReview{{
				ID: 5, Author: "reviewer", State: "APPROVED", HeadSHA: "head-fresh",
				CreatedAt: time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC),
			}})
			service := workflowEvidenceService(client, map[GitHubAppCapability]bool{
				CapabilityPullRequestRead: true,
			})
			predicate := CompletionPredicateInput{State: "open", HumanApproval: true}
			evidence, err := service.ReadWorkflowCompletionProviderEvidence(context.Background(), "workspace", &TaskPR{
				WorkspaceID: "workspace", RepositoryID: "repository", Owner: "acme", Repo: "widget", PRNumber: 42,
				PRURL: "https://github.com/acme/widget/pull/42", GitHubHost: "https://github.com",
			}, predicate)
			require.NoError(t, err)
			result := EvaluateCompletionEvidence(predicate, evidence)
			require.False(t, evidence.ReviewsComplete)
			require.Equal(t, "approval_unknown", result.Reason)
		})

		t.Run("candidate head changing after approval keeps evidence unknown", func(t *testing.T) {
			initialPR := &PR{
				Number: 42, RepoOwner: "acme", RepoName: "widget", State: "open", Draft: false,
				IsDraftObserved: true, HeadSHA: "head-fresh", HeadBranch: "feature", HeadRepoID: 901,
				BaseSHA: "base-a", BaseBranch: "main", BaseRepoID: 902, BaseRepoOwner: "acme", BaseRepoName: "widget",
				AuthorLogin: "author", AuthorID: "U_1",
			}
			changedPR := *initialPR
			changedPR.HeadSHA = "head-replaced"
			client := &workflowCompletionCIClient{
				MockClient: NewMockClient(),
				prs:        []*PR{initialPR, &changedPR},
			}
			client.ReplaceReviews("acme", "widget", 42, []PRReview{{
				ID: 1, AuthorID: "U_2", Author: "reviewer", AuthorAssociation: "COLLABORATOR",
				State: "APPROVED", HeadSHA: "head-fresh", CreatedAt: time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC),
			}})
			service := workflowEvidenceService(client, map[GitHubAppCapability]bool{
				CapabilityPullRequestRead: true,
			})
			predicate := CompletionPredicateInput{State: "open", HumanApproval: true}
			evidence, err := service.ReadWorkflowCompletionProviderEvidence(context.Background(), "workspace", &TaskPR{
				WorkspaceID: "workspace", RepositoryID: "repository", Owner: "acme", Repo: "widget", PRNumber: 42,
				PRURL: "https://github.com/acme/widget/pull/42", GitHubHost: "https://github.com",
			}, predicate)
			require.NoError(t, err)
			result := EvaluateCompletionEvidence(predicate, evidence)
			require.False(t, result.Satisfied, "result=%+v evidence=%+v", result, evidence)
			require.Equal(t, "candidate_unknown", result.Reason)
			require.Equal(t, 2, client.prReads)
		})

		t.Run("current required workflow is registered after the latest promotion", func(t *testing.T) {
			const headSHA = "head-fresh"
			const workflowSHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
			createdAt := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
			readyAt := createdAt.Add(2 * time.Hour)
			client := &workflowCompletionCIClient{
				MockClient: NewMockClient(),
				inventory: WorkflowCompletionRuleInventory{
					RequiredChecks: []RequiredStatusCheck{{Context: "build", AppID: 15368}},
					RequiredWorkflows: []RequiredWorkflow{{
						RepositoryID: 902, Path: ".github/workflows/ci.yml", SHA: workflowSHA,
					}},
				},
				timeline: &completionTimelineExecutor{responses: []string{
					`{"data":{"repository":{"pullRequest":{"timelineItems":{"nodes":[{"__typename":"ReadyForReviewEvent","id":"ready-1","createdAt":"` + readyAt.Format(time.RFC3339) + `"}],"pageInfo":{"hasNextPage":false,"endCursor":"cursor-1"}}}}}}`,
					`{"data":{"repository":{"pullRequest":{"timelineItems":{"nodes":[{"__typename":"ReadyForReviewEvent","id":"ready-1","createdAt":"` + readyAt.Format(time.RFC3339) + `"}],"pageInfo":{"hasNextPage":false,"endCursor":"cursor-2"}}}}}}`,
				}},
			}
			client.SetPRDetail("acme", "widget", 42, &PR{
				Number: 42, RepoOwner: "acme", RepoName: "widget", State: "open", Draft: false,
				IsDraftObserved: true, HeadSHA: headSHA, HeadBranch: "feature", HeadRepoID: 901,
				BaseSHA: "base-a", BaseBranch: "main", BaseRepoID: 902, BaseRepoOwner: "acme", BaseRepoName: "widget",
				BaseDefaultBranch: "main", CreatedAt: createdAt,
			}, nil)
			client.AddCheckRuns("acme", "widget", headSHA, []CheckRun{{
				ID: 1, AppID: 15368, CheckSuiteID: 77, Name: "build", Status: "completed", Conclusion: "success", Source: checkSourceCheckRun,
			}})
			client.AddWorkflowRunJobs("acme", "widget", 88, 1, []WorkflowJob{{
				ID: 900, CheckRunID: 1, Name: "build", Status: "completed", Conclusion: "success",
			}})
			client.ReplaceWorkflowRuns("acme", "widget", headSHA, []WorkflowRun{{
				ID: 88, CheckSuiteID: 77, RunAttempt: 1, WorkflowID: 90,
				Path: ".github/workflows/ci.yml@refs/heads/main", Name: "CI", Event: "pull_request",
				Status: "completed", Conclusion: "success", HeadSHA: headSHA, HeadBranch: "feature",
				HeadRepoID: 901, HeadRepoOwner: "contributor", HeadRepoName: "widget-fork", CreatedAt: readyAt.Add(time.Minute),
				HTMLURL: "https://github.com/acme/widget/actions/runs/88?token=redacted",
				PullRequests: []WorkflowRunPullRequest{{
					Number: 42, HeadSHA: headSHA, HeadBranch: "feature", HeadRepoID: 901,
					HeadRepoOwner: "contributor", HeadRepoName: "widget-fork",
				}},
			}})
			client.SeedRepoFile("acme", "widget", workflowSHA, ".github/workflows/ci.yml", []byte("on:\n  pull_request:\n    types: [ready_for_review]\n    branches: [main]\n"))
			service := workflowEvidenceService(client, map[GitHubAppCapability]bool{
				CapabilityPullRequestRead: true, CapabilityRepositoryRead: true,
				CapabilityChecksRead: true, CapabilityStatusesRead: true,
				CapabilityActionsRead: true, CapabilityBranchProtectionRead: true,
			})
			predicate := CompletionPredicateInput{State: "ready", RequiredCI: true}
			evidence, err := service.ReadWorkflowCompletionProviderEvidence(context.Background(), "workspace", &TaskPR{
				WorkspaceID: "workspace", RepositoryID: "repository", Owner: "acme", Repo: "widget", PRNumber: 42,
				PRURL: "https://github.com/acme/widget/pull/42", GitHubHost: "https://github.com",
			}, predicate)
			require.NoError(t, err)
			result := EvaluateCompletionEvidence(predicate, evidence)
			require.True(t, result.Satisfied, "result=%+v evidence=%+v", result, evidence)
			require.True(t, evidence.CheckInventoryComplete)
			require.True(t, evidence.CheckRegistrationKnown)
			require.True(t, evidence.CheckRegistrationProven)
			require.Equal(t, 2, client.inventoryReads)
			require.Len(t, evidence.Checks, 2)
			for _, check := range evidence.Checks {
				require.Equal(t, "https://github.com/acme/widget/actions/runs/88", check.Link)
			}
		})

		t.Run("required policy changing after registration keeps evidence unknown", func(t *testing.T) {
			const headSHA = "head-fresh"
			startedAt := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
			completedAt := startedAt.Add(time.Minute)
			client := &workflowCompletionCIClient{
				MockClient: NewMockClient(),
				inventories: []WorkflowCompletionRuleInventory{
					{RequiredChecks: []RequiredStatusCheck{{Context: "external-build"}}},
					{RequiredChecks: []RequiredStatusCheck{{Context: "replacement-build"}}},
				},
				timeline: &completionTimelineExecutor{responses: []string{
					`{"data":{"repository":{"pullRequest":{"timelineItems":{"nodes":[],"pageInfo":{"hasNextPage":false,"endCursor":"cursor-1"}}}}}}`,
					`{"data":{"repository":{"pullRequest":{"timelineItems":{"nodes":[],"pageInfo":{"hasNextPage":false,"endCursor":"cursor-2"}}}}}}`,
				}},
			}
			client.SetPRDetail("acme", "widget", 42, &PR{
				Number: 42, RepoOwner: "acme", RepoName: "widget", State: "open", Draft: false,
				IsDraftObserved: true, HeadSHA: headSHA, HeadBranch: "feature", HeadRepoID: 901,
				BaseSHA: "base-a", BaseBranch: "main", BaseRepoID: 902, BaseRepoOwner: "acme", BaseRepoName: "widget", CreatedAt: startedAt,
			}, nil)
			client.AddCheckRuns("acme", "widget", headSHA, []CheckRun{{
				ID: 321, CommitRef: headSHA, Name: "external-build", Source: checkSourceStatusContext,
				Status: checkStatusCompleted, Conclusion: checkStatusSuccess,
				StartedAt: &startedAt, CompletedAt: &completedAt,
			}})
			service := workflowEvidenceService(client, map[GitHubAppCapability]bool{
				CapabilityPullRequestRead: true, CapabilityRepositoryRead: true,
				CapabilityChecksRead: true, CapabilityStatusesRead: true,
				CapabilityActionsRead: true, CapabilityBranchProtectionRead: true,
			})
			predicate := CompletionPredicateInput{State: "ready", RequiredCI: true}
			evidence, err := service.ReadWorkflowCompletionProviderEvidence(context.Background(), "workspace", &TaskPR{
				WorkspaceID: "workspace", RepositoryID: "repository", Owner: "acme", Repo: "widget", PRNumber: 42,
				PRURL: "https://github.com/acme/widget/pull/42", GitHubHost: "https://github.com",
			}, predicate)
			require.NoError(t, err)
			result := EvaluateCompletionEvidence(predicate, evidence)
			require.False(t, result.Satisfied, "result=%+v evidence=%+v", result, evidence)
			require.Equal(t, "check_registration_unknown", result.Reason)
			require.Equal(t, 2, client.inventoryReads)
		})

		t.Run("candidate head changing after registration keeps evidence unknown", func(t *testing.T) {
			const headSHA = "head-fresh"
			startedAt := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
			completedAt := startedAt.Add(time.Minute)
			initialPR := &PR{
				Number: 42, RepoOwner: "acme", RepoName: "widget", State: "open", Draft: false,
				IsDraftObserved: true, HeadSHA: headSHA, HeadBranch: "feature", HeadRepoID: 901,
				BaseSHA: "base-a", BaseBranch: "main", BaseRepoID: 902, BaseRepoOwner: "acme", BaseRepoName: "widget", CreatedAt: startedAt,
			}
			changedPR := *initialPR
			changedPR.HeadSHA = "head-replaced"
			client := &workflowCompletionCIClient{
				MockClient: NewMockClient(),
				inventory: WorkflowCompletionRuleInventory{
					RequiredChecks: []RequiredStatusCheck{{Context: "external-build"}},
				},
				prs: []*PR{initialPR, &changedPR},
				timeline: &completionTimelineExecutor{responses: []string{
					`{"data":{"repository":{"pullRequest":{"timelineItems":{"nodes":[],"pageInfo":{"hasNextPage":false,"endCursor":"cursor-1"}}}}}}`,
				}},
			}
			client.AddCheckRuns("acme", "widget", headSHA, []CheckRun{{
				ID: 321, CommitRef: headSHA, Name: "external-build", Source: checkSourceStatusContext,
				Status: checkStatusCompleted, Conclusion: checkStatusSuccess,
				StartedAt: &startedAt, CompletedAt: &completedAt,
			}})
			service := workflowEvidenceService(client, map[GitHubAppCapability]bool{
				CapabilityPullRequestRead: true, CapabilityRepositoryRead: true,
				CapabilityChecksRead: true, CapabilityStatusesRead: true,
				CapabilityActionsRead: true, CapabilityBranchProtectionRead: true,
			})
			predicate := CompletionPredicateInput{State: "ready", RequiredCI: true}
			evidence, err := service.ReadWorkflowCompletionProviderEvidence(context.Background(), "workspace", &TaskPR{
				WorkspaceID: "workspace", RepositoryID: "repository", Owner: "acme", Repo: "widget", PRNumber: 42,
				PRURL: "https://github.com/acme/widget/pull/42", GitHubHost: "https://github.com",
			}, predicate)
			require.NoError(t, err)
			result := EvaluateCompletionEvidence(predicate, evidence)
			require.False(t, result.Satisfied, "result=%+v evidence=%+v", result, evidence)
			require.Equal(t, "check_registration_unknown", result.Reason)
			require.Equal(t, 2, client.prReads)
		})

		t.Run("required commit status is scoped to the current head", func(t *testing.T) {
			const headSHA = "head-fresh"
			createdAt := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
			statusAt := createdAt.Add(time.Hour)
			client := &workflowCompletionCIClient{
				MockClient: NewMockClient(),
				inventory: WorkflowCompletionRuleInventory{
					RequiredChecks: []RequiredStatusCheck{{Context: "external-build"}},
				},
				timeline: &completionTimelineExecutor{responses: []string{
					`{"data":{"repository":{"pullRequest":{"timelineItems":{"nodes":[],"pageInfo":{"hasNextPage":false,"endCursor":"cursor-1"}}}}}}`,
					`{"data":{"repository":{"pullRequest":{"timelineItems":{"nodes":[],"pageInfo":{"hasNextPage":false,"endCursor":"cursor-2"}}}}}}`,
				}},
			}
			client.SetPRDetail("acme", "widget", 42, &PR{
				Number: 42, RepoOwner: "acme", RepoName: "widget", State: "open", Draft: false,
				IsDraftObserved: true, HeadSHA: headSHA, HeadBranch: "feature", HeadRepoID: 901,
				BaseSHA: "base-a", BaseBranch: "main", BaseRepoID: 902, BaseRepoOwner: "acme", BaseRepoName: "widget",
				BaseDefaultBranch: "main", CreatedAt: createdAt,
			}, nil)
			client.AddCheckRuns("acme", "widget", headSHA, []CheckRun{{
				ID: 321, CommitRef: headSHA, Name: "external-build", Source: checkSourceStatusContext,
				Status: checkStatusCompleted, Conclusion: checkStatusSuccess,
				StartedAt: &statusAt, CompletedAt: &statusAt,
				HTMLURL: "https://github.com/acme/widget/status/321?token=redacted",
			}})
			service := workflowEvidenceService(client, map[GitHubAppCapability]bool{
				CapabilityPullRequestRead: true, CapabilityRepositoryRead: true,
				CapabilityChecksRead: true, CapabilityStatusesRead: true,
				CapabilityActionsRead: true, CapabilityBranchProtectionRead: true,
			})
			predicate := CompletionPredicateInput{State: "ready", RequiredCI: true}
			evidence, err := service.ReadWorkflowCompletionProviderEvidence(context.Background(), "workspace", &TaskPR{
				WorkspaceID: "workspace", RepositoryID: "repository", Owner: "acme", Repo: "widget", PRNumber: 42,
				PRURL: "https://github.com/acme/widget/pull/42", GitHubHost: "https://github.com",
			}, predicate)
			require.NoError(t, err)
			result := EvaluateCompletionEvidence(predicate, evidence)
			require.True(t, result.Satisfied, "result=%+v evidence=%+v", result, evidence)
			require.True(t, evidence.CheckRegistrationProven)
			require.Equal(t, []CompletionCheckEvidence{{
				checkID: 321, Name: "external-build", Status: checkStatusCompleted, Conclusion: checkStatusSuccess, Required: true, Current: true,
				Link: "https://github.com/acme/widget/status/321",
			}}, evidence.Checks)
		})

		t.Run("commit status registration rejects incomplete or ambiguous identity", func(t *testing.T) {
			createdAt := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
			completedAt := createdAt.Add(time.Minute)
			valid := CheckRun{
				ID: 321, CommitRef: "head-fresh", Name: "external-build", Source: checkSourceStatusContext,
				Status: checkStatusCompleted, Conclusion: checkStatusSuccess,
				StartedAt: &createdAt, CompletedAt: &completedAt,
			}
			pr := &PR{HeadSHA: "head-fresh"}
			t.Run("missing status ID", func(t *testing.T) {
				check := valid
				check.ID = 0
				if _, _, found := findCurrentRequiredCheck(pr, []CheckRun{check}, nil, RequiredStatusCheck{Context: "external-build"}); found {
					t.Fatal("status without an ID was accepted")
				}
			})
			t.Run("configured app identity", func(t *testing.T) {
				if _, _, found := findCurrentRequiredCheck(pr, []CheckRun{valid}, nil, RequiredStatusCheck{Context: "external-build", AppID: 15368}); found {
					t.Fatal("commit status without a verifiable app ID was accepted")
				}
			})
			t.Run("duplicate status contexts", func(t *testing.T) {
				duplicate := valid
				duplicate.ID++
				if _, _, found := findCurrentRequiredCheck(pr, []CheckRun{valid, duplicate}, nil, RequiredStatusCheck{Context: "external-build"}); found {
					t.Fatal("ambiguous statuses for one required context were accepted")
				}
			})
			t.Run("missing status timestamps", func(t *testing.T) {
				check := valid
				check.StartedAt = nil
				if currentCommitStatusIsProven(pr, check, RequiredStatusCheck{Context: "external-build"}) {
					t.Fatal("status without a creation time was accepted")
				}
			})
			t.Run("status from another commit", func(t *testing.T) {
				check := valid
				check.CommitRef = "head-old"
				if currentCommitStatusIsProven(pr, check, RequiredStatusCheck{Context: "external-build"}) {
					t.Fatal("status for a different commit was accepted")
				}
			})
		})

		t.Run("linked request URL mismatch is rejected before provider read", func(t *testing.T) {
			client := NewMockClient()
			service := workflowEvidenceService(client, map[GitHubAppCapability]bool{CapabilityPullRequestRead: true})
			_, err := service.ReadWorkflowCompletionProviderEvidence(context.Background(), "workspace", &TaskPR{
				WorkspaceID: "workspace", RepositoryID: "repository", Owner: "acme", Repo: "widget", PRNumber: 42,
				PRURL: "https://github.com/acme/widget/pull/43", GitHubHost: "https://github.com",
			}, CompletionPredicateInput{State: "open"})
			require.ErrorIs(t, err, ErrRepoNotResolvable)
		})
	})

	t.Run("provider-1", func(t *testing.T) {
		t.Run("review pagination retains a later dismissal and bot identity", func(t *testing.T) {
			requests := 0
			client := NewPATClient("token")
			client.httpClient = &http.Client{Transport: workflowProviderRoundTripper(func(req *http.Request) (*http.Response, error) {
				requests++
				var body string
				header := make(http.Header)
				if requests == 1 {
					header.Set("Link", "<https://api.github.com/repos/acme/widget/pulls/42/reviews?page=2>; rel=\"next\"")
					body = `[{"id":8,"state":"APPROVED","commit_id":"head-current","submitted_at":"2026-12-20T12:00:00Z","author_association":"COLLABORATOR","user":{"node_id":"U_2","login":"reviewer","type":"User"}}]`
				} else {
					body = `[{"id":9,"state":"DISMISSED","commit_id":"head-current","submitted_at":"2026-12-20T13:00:00Z","author_association":"COLLABORATOR","user":{"node_id":"U_2","login":"reviewer","type":"User"}},` +
						`{"id":10,"state":"APPROVED","commit_id":"head-current","submitted_at":"2026-12-20T14:00:00Z","author_association":"NONE","user":{"node_id":"U_3","login":"reviewer[bot]","type":"Bot"}}]`
				}
				return &http.Response{StatusCode: http.StatusOK, Header: header, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
			})}
			reviews, err := client.ListPRReviews(context.Background(), "acme", "widget", 42)
			require.NoError(t, err)
			require.Equal(t, 2, requests)
			require.Len(t, reviews, 3)
			require.Equal(t, "U_2", reviews[0].AuthorID)
			require.Equal(t, "head-current", reviews[0].HeadSHA)
			require.Equal(t, "DISMISSED", reviews[1].State)
			require.True(t, reviews[2].AuthorIsBot)
			approved, complete := currentHumanApproval(reviews, &PR{HeadSHA: "head-current", AuthorLogin: "author", AuthorID: "U_1"})
			require.True(t, complete)
			require.False(t, approved, "dismissal on page two must revoke the earlier approval")
		})

		t.Run("human approval applies to the current head and latest review", func(t *testing.T) {
			pr := &PR{HeadSHA: "head-current", AuthorLogin: "author", AuthorID: "U_1"}
			reviews := []PRReview{{
				ID: 1, Author: "reviewer", AuthorID: "U_2", AuthorAssociation: "COLLABORATOR",
				State: "APPROVED", HeadSHA: "head-current", CreatedAt: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC),
			}}
			if !hasCurrentHumanApproval(reviews, pr) {
				t.Fatal("current non-author approval was not recognized")
			}
			reviews[0].HeadSHA = "head-old"
			if hasCurrentHumanApproval(reviews, pr) {
				t.Fatal("approval for an old head was accepted")
			}
			reviews = []PRReview{
				{ID: 1, AuthorID: "U_2", Author: "reviewer", AuthorAssociation: "COLLABORATOR", State: "APPROVED", HeadSHA: "head-current", CreatedAt: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)},
				{ID: 2, AuthorID: "U_2", Author: "reviewer", AuthorAssociation: "COLLABORATOR", State: "CHANGES_REQUESTED", HeadSHA: "head-current", CreatedAt: time.Date(2026, 12, 20, 11, 0, 0, 0, time.UTC)},
			}
			if hasCurrentHumanApproval(reviews, pr) {
				t.Fatal("superseded approval was accepted")
			}
			reviews = []PRReview{
				{ID: 3, AuthorID: "U_1", Author: "author", AuthorAssociation: "OWNER", State: "APPROVED", HeadSHA: "head-current", CreatedAt: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)},
				{ID: 4, AuthorID: "U_3", Author: "bot[bot]", AuthorAssociation: "NONE", State: "APPROVED", HeadSHA: "head-current", CreatedAt: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)},
				{ID: 5, AuthorID: "U_4", Author: "human", AuthorAssociation: "MEMBER", State: "APPROVED", HeadSHA: "head-current", CreatedAt: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC), AuthorIsBot: true},
			}
			if hasCurrentHumanApproval(reviews, pr) {
				t.Fatal("author or bot approval was accepted")
			}
			reviews = []PRReview{{
				ID: 6, Author: "public-reviewer", AuthorID: "U_5", AuthorAssociation: "CONTRIBUTOR",
				State: "APPROVED", HeadSHA: "head-current", CreatedAt: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC),
			}}
			approved, complete := currentHumanApproval(reviews, pr)
			if approved || !complete {
				t.Fatalf("ineligible contributor review = approved %v complete %v, want false and true", approved, complete)
			}
			reviews[0].AuthorID = ""
			approved, complete = currentHumanApproval(reviews, pr)
			if approved || complete {
				t.Fatalf("review with missing author ID = approved %v complete %v, want false and false", approved, complete)
			}
		})
		cases := []struct {
			name       string
			state      string
			predicate  CompletionPredicateInput
			evidence   CompletionProviderEvidence
			wantOK     bool
			wantReason string
		}{
			{
				name: "open request accepts draft or ready state", state: "open",
				evidence: CompletionProviderEvidence{CandidateKnown: true, CandidateOpen: true}, wantOK: true,
			},
			{
				name: "draft requires known draft state", state: "draft",
				evidence: CompletionProviderEvidence{CandidateKnown: true, CandidateOpen: true}, wantReason: "candidate_state_unknown",
			},
			{
				name: "ready rejects draft", state: "ready",
				evidence: CompletionProviderEvidence{CandidateKnown: true, CandidateOpen: true, DraftKnown: true, Draft: true}, wantReason: "candidate_state_mismatch",
			},
			{
				name: "resolved threads require complete pagination", state: "open",
				evidence:  CompletionProviderEvidence{CandidateKnown: true, CandidateOpen: true},
				predicate: CompletionPredicateInput{State: "open", ResolvedThreads: true}, wantReason: "threads_unknown",
			},
			{
				name: "unresolved thread keeps request open", state: "open",
				evidence:  CompletionProviderEvidence{CandidateKnown: true, CandidateOpen: true, ThreadsComplete: true, UnresolvedThreads: 1},
				predicate: CompletionPredicateInput{State: "open", ResolvedThreads: true}, wantReason: "threads_unresolved",
			},
			{
				name: "approval history must be complete", state: "open",
				evidence:  CompletionProviderEvidence{CandidateKnown: true, CandidateOpen: true},
				predicate: CompletionPredicateInput{State: "open", HumanApproval: true}, wantReason: "approval_unknown",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				predicate := tc.predicate
				if predicate.State == "" {
					predicate.State = tc.state
				}
				result := EvaluateCompletionEvidence(predicate, tc.evidence)
				if result.Satisfied != tc.wantOK || result.Reason != tc.wantReason {
					t.Fatalf("result = %+v, want satisfied=%v reason=%q", result, tc.wantOK, tc.wantReason)
				}
			})
		}
	})

	t.Run("provider-2", func(t *testing.T) {
		base := CompletionProviderEvidence{
			CandidateKnown: true, CandidateOpen: true,
			CheckInventoryComplete: true, CheckRegistrationKnown: true, CheckRegistrationProven: true,
			Checks: []CompletionCheckEvidence{{Name: "required", Status: "completed", Conclusion: "success", Required: true, Current: true}},
		}
		cases := []struct {
			name       string
			mutate     func(*CompletionProviderEvidence)
			wantOK     bool
			wantReason string
		}{
			{name: "current required success passes", wantOK: true},
			{
				name: "optional failure does not block", wantOK: true,
				mutate: func(evidence *CompletionProviderEvidence) {
					evidence.Checks = append(evidence.Checks, CompletionCheckEvidence{Name: "optional", Status: "completed", Conclusion: "failure", Current: true})
				},
			},
			{
				name: "incomplete required inventory blocks", wantReason: "checks_unknown",
				mutate: func(evidence *CompletionProviderEvidence) { evidence.CheckInventoryComplete = false },
			},
			{
				name: "unknown registration blocks", wantReason: "check_registration_unknown",
				mutate: func(evidence *CompletionProviderEvidence) { evidence.CheckRegistrationProven = false },
			},
			{
				name: "required check from older head blocks", wantReason: "required_check_not_current",
				mutate: func(evidence *CompletionProviderEvidence) { evidence.Checks[0].Current = false },
			},
			{
				name: "pending required check blocks", wantReason: "required_check_pending",
				mutate: func(evidence *CompletionProviderEvidence) { evidence.Checks[0].Status = "in_progress" },
			},
			{
				name: "failed required check blocks", wantReason: "required_check_failed",
				mutate: func(evidence *CompletionProviderEvidence) { evidence.Checks[0].Conclusion = "failure" },
			},
			{
				name: "missing required checks is unknown", wantReason: "required_checks_unknown",
				mutate: func(evidence *CompletionProviderEvidence) { evidence.Checks = nil },
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				evidence := base
				evidence.Checks = append([]CompletionCheckEvidence(nil), base.Checks...)
				if tc.mutate != nil {
					tc.mutate(&evidence)
				}
				result := EvaluateCompletionEvidence(CompletionPredicateInput{State: "open", RequiredCI: true}, evidence)
				if result.Satisfied != tc.wantOK || result.Reason != tc.wantReason {
					t.Fatalf("result = %+v, want satisfied=%v reason=%q", result, tc.wantOK, tc.wantReason)
				}
			})
		}
	})

	t.Run("provider-3", func(t *testing.T) {
		cases := []struct {
			name       string
			predicate  CompletionPredicateInput
			evidence   CompletionProviderEvidence
			wantReason string
			wantAction string
		}{
			{
				name:       "unknown candidate returns a safe selection action",
				predicate:  CompletionPredicateInput{State: "open"},
				wantReason: "candidate_unknown", wantAction: "select_change_request",
			},
			{
				name:       "unknown thread history returns refresh action",
				predicate:  CompletionPredicateInput{State: "open", ResolvedThreads: true},
				evidence:   CompletionProviderEvidence{CandidateKnown: true, CandidateOpen: true},
				wantReason: "threads_unknown", wantAction: "refresh_evidence",
			},
			{
				name:       "unknown approval history returns refresh action",
				predicate:  CompletionPredicateInput{State: "open", HumanApproval: true},
				evidence:   CompletionProviderEvidence{CandidateKnown: true, CandidateOpen: true},
				wantReason: "approval_unknown", wantAction: "refresh_evidence",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				result := EvaluateCompletionEvidence(tc.predicate, tc.evidence)
				if result.Satisfied || result.Reason != tc.wantReason || result.Action != tc.wantAction {
					t.Fatalf("result = %+v, want blocked reason=%q action=%q", result, tc.wantReason, tc.wantAction)
				}
			})
		}
	})
}

func TestWorkflowCompletionHeldRunClassification(t *testing.T) {
	for _, tc := range []struct {
		name       string
		checkState string
		checkEnd   string
		runState   string
		runEnd     string
		wantHeld   bool
	}{
		{name: "waiting run", runState: "waiting", wantHeld: true},
		{name: "action required conclusion", runEnd: "action_required", wantHeld: true},
		{name: "normal in progress run", checkState: "in_progress", runState: "in_progress"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := workflowCompletionRunIsHeld(tc.checkState, tc.checkEnd, tc.runState, tc.runEnd); got != tc.wantHeld {
				t.Fatalf("held = %v, want %v", got, tc.wantHeld)
			}
		})
	}
}

type workflowCompletionCIClient struct {
	*MockClient
	inventory      WorkflowCompletionRuleInventory
	inventories    []WorkflowCompletionRuleInventory
	inventoryReads int
	prs            []*PR
	prReads        int
	timeline       *completionTimelineExecutor
}

func (c *workflowCompletionCIClient) GetPR(
	ctx context.Context,
	owner, repo string,
	number int,
) (*PR, error) {
	c.prReads++
	if len(c.prs) == 0 {
		return c.MockClient.GetPR(ctx, owner, repo, number)
	}
	index := c.prReads - 1
	if index >= len(c.prs) {
		index = len(c.prs) - 1
	}
	return c.prs[index], nil
}

func (c *workflowCompletionCIClient) FetchWorkflowCompletionRuleInventory(
	context.Context,
	string, string, string, string,
) (WorkflowCompletionRuleInventory, error) {
	c.inventoryReads++
	if len(c.inventories) > 0 {
		index := c.inventoryReads - 1
		if index >= len(c.inventories) {
			index = len(c.inventories) - 1
		}
		return c.inventories[index], nil
	}
	return c.inventory, nil
}

func (c *workflowCompletionCIClient) ExecuteGraphQL(
	ctx context.Context,
	query string,
	variables map[string]any,
	out any,
) error {
	return c.timeline.ExecuteGraphQL(ctx, query, variables, out)
}

type workflowProviderRoundTripper func(*http.Request) (*http.Response, error)

func (roundTrip workflowProviderRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return roundTrip(req)
}

func workflowEvidenceService(client Client, capabilities map[GitHubAppCapability]bool) *Service {
	connection := &WorkspaceConnection{
		WorkspaceID: "workspace", GitHubHost: "github.com", Source: ConnectionSourceGitHubAppInstallation,
		Status: ConnectionStatusActive, CredentialGeneration: 1, AppRegistrationID: "registration",
	}
	resolver := NewCredentialResolver(&fakeConnectionReader{
		workspaces: map[string]*WorkspaceConnection{"workspace": connection},
	}, nil)
	resolver.SetInstallationProvider(workflowEvidenceInstallationProvider{client: client, capabilities: capabilities})
	return &Service{resolver: resolver}
}

type workflowEvidenceInstallationProvider struct {
	client       Client
	capabilities map[GitHubAppCapability]bool
}

func (p workflowEvidenceInstallationProvider) ResolveInstallation(
	_ context.Context,
	connection *WorkspaceConnection,
	_ ResolveCredentialRequest,
) (*ResolvedCredential, error) {
	return &ResolvedCredential{
		Client: p.client, GitHubHost: connection.GitHubHost,
		AppRegistrationID: connection.AppRegistrationID,
		Principal:         AuthPrincipal{Kind: AuthPrincipalApp, Source: ConnectionSourceGitHubAppInstallation},
		Capabilities:      p.capabilities,
	}, nil
}
