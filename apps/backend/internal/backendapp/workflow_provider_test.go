package backendapp

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/github"
	mcphandlers "github.com/kandev/kandev/internal/mcp/handlers"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	"github.com/stretchr/testify/require"
)

func TestWorkflowProvider(t *testing.T) {
	t.Run("provider-1", func(t *testing.T) {
		t.Run("no linked change request blocks without provider reads", func(t *testing.T) {
			provider := &workflowCompletionProviderFixture{}
			reader := workflowCompletionEvidenceReader{tasks: newWorkflowCompletionTaskFixture(), provider: provider}
			got, err := reader.Read(context.Background(), "task", &wfmodels.CompletionConditions{
				Version: wfmodels.CompletionConditionsVersion, State: wfmodels.CompletionRequestStateOpen,
			}, "")
			require.NoError(t, err)
			require.Equal(t, "candidate_unknown", got.Result.Reason)
			require.Equal(t, "link_change_request", got.Result.Action)
			require.Equal(t, 0, provider.evidenceCalls)
		})

		t.Run("multiple active links require an explicit choice", func(t *testing.T) {
			first := workflowProviderLink("repo-1", "https://github.com/acme/widget/pull/42")
			second := workflowProviderLink("repo-1", "https://github.com/acme/widget/pull/43")
			second.PRNumber = 43
			provider := &workflowCompletionProviderFixture{links: []*github.TaskPR{first, second}}
			reader := workflowCompletionEvidenceReader{tasks: newWorkflowCompletionTaskFixture(), provider: provider}
			got, err := reader.Read(context.Background(), "task", &wfmodels.CompletionConditions{
				Version: wfmodels.CompletionConditionsVersion, State: wfmodels.CompletionRequestStateOpen,
			}, "")
			require.NoError(t, err)
			require.Equal(t, "candidate_ambiguous", got.Result.Reason)
			require.Equal(t, "select_change_request", got.Result.Action)
			require.Equal(t, 0, provider.evidenceCalls)
			require.Equal(t, []string{"task"}, provider.lastTaskIDs)
		})

		t.Run("explicit selection reads the chosen authorized link", func(t *testing.T) {
			first := workflowProviderLink("repo-1", "https://github.com/acme/widget/pull/42")
			first.ID = "linked-change-1"
			second := workflowProviderLink("repo-1", "https://github.com/acme/widget/pull/43")
			second.ID = "linked-change-2"
			second.PRNumber = 43
			second.State = "open"
			provider := &workflowCompletionProviderFixture{
				links:    []*github.TaskPR{first, second},
				evidence: github.CompletionProviderEvidence{CandidateHeadSHA: "head-selected", CandidateKnown: true, CandidateOpen: true},
			}
			reader := workflowCompletionEvidenceReader{
				tasks: newWorkflowCompletionTaskFixture(), provider: provider,
				candidates: workflowCompletionCandidateFixture{response: mcphandlers.TaskChangeRequestReadResponse{
					TaskID: "task", Complete: true,
					ChangeRequests: []mcphandlers.TaskChangeRequest{{
						Provider:     mcphandlers.TaskChangeRequestProviderGitHub,
						RepositoryID: workflowProviderStringPointer("repo-1"), Number: 43,
						URL: "https://github.com/acme/widget/pull/43", State: "open",
						IdentityStatus: mcphandlers.TaskChangeRequestIdentityResolved,
					}},
				}},
			}
			got, err := reader.Read(context.Background(), "task", &wfmodels.CompletionConditions{
				Version: wfmodels.CompletionConditionsVersion, State: wfmodels.CompletionRequestStateOpen,
			}, second.ID)
			require.NoError(t, err)
			require.True(t, got.Result.Satisfied)
			require.Equal(t, second.ID, got.CandidateID)
			require.Equal(t, second, provider.lastCandidate)
			require.Equal(t, "head-selected", got.CandidateHead)
			require.Equal(t, 1, provider.evidenceCalls)
		})

		t.Run("one authorized observation link is read without a write", func(t *testing.T) {
			provider := &workflowCompletionProviderFixture{
				links:    []*github.TaskPR{workflowProviderLink("repo-1", "https://github.com/acme/widget/pull/42")},
				evidence: github.CompletionProviderEvidence{CandidateHeadSHA: "head-fresh", CandidateKnown: true, CandidateOpen: true},
			}
			reader := workflowCompletionEvidenceReader{tasks: newWorkflowCompletionTaskFixture(), provider: provider}
			got, err := reader.Read(context.Background(), "task", &wfmodels.CompletionConditions{
				Version: wfmodels.CompletionConditionsVersion, State: wfmodels.CompletionRequestStateOpen,
			}, "")
			require.NoError(t, err)
			require.True(t, got.Result.Satisfied)
			require.Equal(t, "observation", provider.lastCandidate.Source)
			require.Equal(t, 1, provider.evidenceCalls)
			require.Equal(t, 0, provider.mutationCalls)
			require.Equal(t, "workspace", provider.lastWorkspace)
			require.Equal(t, "head-fresh", got.CandidateHead)
		})

		t.Run("detached and foreign workspace links do not select a candidate", func(t *testing.T) {
			detached := workflowProviderLink("repo-1", "https://github.com/acme/widget/pull/42")
			now := time.Now().UTC()
			detached.DetachedAt = &now
			foreign := workflowProviderLink("repo-1", "https://github.com/acme/widget/pull/43")
			foreign.WorkspaceID = "other-workspace"
			provider := &workflowCompletionProviderFixture{links: []*github.TaskPR{detached, foreign}}
			reader := workflowCompletionEvidenceReader{tasks: newWorkflowCompletionTaskFixture(), provider: provider}
			got, err := reader.Read(context.Background(), "task", &wfmodels.CompletionConditions{
				Version: wfmodels.CompletionConditionsVersion, State: wfmodels.CompletionRequestStateOpen,
			}, "")
			require.NoError(t, err)
			require.Equal(t, "candidate_unknown", got.Result.Reason)
			require.Equal(t, 0, provider.evidenceCalls)
		})
	})

	t.Run("provider-2", func(t *testing.T) {
		t.Run("green cached checks do not replace missing registration evidence", func(t *testing.T) {
			provider := &workflowCompletionProviderFixture{
				links: []*github.TaskPR{workflowProviderLink("repo-1", "https://github.com/acme/widget/pull/42")},
				evidence: github.CompletionProviderEvidence{
					CandidateKnown: true, CandidateOpen: true,
					CheckInventoryComplete: true, CheckRegistrationKnown: false, CheckRegistrationProven: false,
					Checks: []github.CompletionCheckEvidence{{Name: "required", Status: "completed", Conclusion: "success", Required: true, Current: true}},
				},
			}
			reader := workflowCompletionEvidenceReader{tasks: newWorkflowCompletionTaskFixture(), provider: provider}
			got, err := reader.Read(context.Background(), "task", &wfmodels.CompletionConditions{
				Version: wfmodels.CompletionConditionsVersion, State: wfmodels.CompletionRequestStateOpen, RequiredCI: true,
			}, "")
			require.NoError(t, err)
			require.False(t, got.Result.Satisfied)
			require.Equal(t, "check_registration_unknown", got.Result.Reason)
			require.Equal(t, "inspect_required_checks", got.Result.Action)
		})

		t.Run("only the selected predicates are passed to provider reads", func(t *testing.T) {
			provider := &workflowCompletionProviderFixture{
				links:    []*github.TaskPR{workflowProviderLink("repo-1", "https://github.com/acme/widget/pull/42")},
				evidence: github.CompletionProviderEvidence{CandidateKnown: true, CandidateOpen: true},
			}
			reader := workflowCompletionEvidenceReader{tasks: newWorkflowCompletionTaskFixture(), provider: provider}
			_, err := reader.Read(context.Background(), "task", &wfmodels.CompletionConditions{
				Version: wfmodels.CompletionConditionsVersion, State: wfmodels.CompletionRequestStateOpen,
			}, "")
			require.NoError(t, err)
			require.Equal(t, github.CompletionPredicateInput{State: "open"}, provider.lastPredicate)
		})
	})

	t.Run("provider-3", func(t *testing.T) {
		t.Run("provider errors are sanitized", func(t *testing.T) {
			for _, tc := range []struct {
				name string
				err  error
			}{
				{name: "generic provider failure", err: errors.New("secret token and upstream response body")},
				{name: "forbidden access", err: errors.New("HTTP 403 Forbidden: secret token")},
				{name: "rate limited access", err: errors.New("HTTP 429 Too Many Requests: secret token")},
				{name: "request timeout", err: context.DeadlineExceeded},
			} {
				t.Run(tc.name, func(t *testing.T) {
					provider := &workflowCompletionProviderFixture{
						links:   []*github.TaskPR{workflowProviderLink("repo-1", "https://github.com/acme/widget/pull/42")},
						readErr: tc.err,
					}
					reader := workflowCompletionEvidenceReader{tasks: newWorkflowCompletionTaskFixture(), provider: provider}
					got, err := reader.Read(context.Background(), "task", &wfmodels.CompletionConditions{
						Version: wfmodels.CompletionConditionsVersion, State: wfmodels.CompletionRequestStateOpen, HumanApproval: true,
					}, "")
					require.NoError(t, err)
					require.Equal(t, "provider_read_failed", got.Result.Reason)
					require.Equal(t, "refresh_evidence", got.Result.Action)
					require.Equal(t, "https://github.com/acme/widget/pull/42", got.Result.Link)
					require.NotContains(t, got.Result.Observed, "secret")
					require.NotContains(t, got.Result.Observed, "HTTP")
				})
			}
		})

		t.Run("GitLab candidate returns an explicit unsupported result", func(t *testing.T) {
			provider := &workflowCompletionProviderFixture{}
			reader := workflowCompletionEvidenceReader{
				tasks: newWorkflowCompletionTaskFixture(), provider: provider,
				candidates: workflowCompletionCandidateFixture{response: mcphandlers.TaskChangeRequestReadResponse{
					TaskID:   "task",
					Complete: true,
					ChangeRequests: []mcphandlers.TaskChangeRequest{{
						Provider:     mcphandlers.TaskChangeRequestProviderGitLab,
						RepositoryID: workflowProviderStringPointer("repo-1"), Number: 42,
						URL:   "https://gitlab.example/acme/widget/-/merge_requests/42",
						State: "open", IdentityStatus: mcphandlers.TaskChangeRequestIdentityResolved,
					}},
				}},
			}
			got, err := reader.Read(context.Background(), "task", &wfmodels.CompletionConditions{
				Version: wfmodels.CompletionConditionsVersion, State: wfmodels.CompletionRequestStateOpen,
			}, "")
			require.NoError(t, err)
			require.Equal(t, "provider_unsupported", got.Result.Reason)
			require.Equal(t, "inspect_change_request", got.Result.Action)
			require.Equal(t, "https://gitlab.example/acme/widget/-/merge_requests/42", got.Result.Link)
			require.Equal(t, 0, provider.listCalls)
			require.Equal(t, 0, provider.evidenceCalls)
		})

		t.Run("held required check returns a safe run link", func(t *testing.T) {
			provider := &workflowCompletionProviderFixture{
				links: []*github.TaskPR{workflowProviderLink("repo-1", "https://github.com/acme/widget/pull/42")},
				evidence: github.CompletionProviderEvidence{
					CandidateKnown: true, CandidateOpen: true,
					CheckInventoryComplete: true, CheckRegistrationKnown: true, CheckRegistrationProven: true,
					Checks: []github.CompletionCheckEvidence{{
						Name: "required", Status: "in_progress", Required: true, Current: true,
						Held: true, Link: "https://github.com/acme/widget/actions/runs/99",
					}},
				},
			}
			reader := workflowCompletionEvidenceReader{tasks: newWorkflowCompletionTaskFixture(), provider: provider}
			got, err := reader.Read(context.Background(), "task", &wfmodels.CompletionConditions{
				Version: wfmodels.CompletionConditionsVersion, State: wfmodels.CompletionRequestStateOpen, RequiredCI: true,
			}, "")
			require.NoError(t, err)
			require.False(t, got.Result.Satisfied)
			require.Equal(t, "required_check_held", got.Result.Reason)
			require.Equal(t, "inspect_required_checks", got.Result.Action)
			require.Equal(t, "https://github.com/acme/widget/actions/runs/99", got.Result.Link)
		})

		t.Run("disabled policy performs no provider request", func(t *testing.T) {
			provider := &workflowCompletionProviderFixture{
				links: []*github.TaskPR{workflowProviderLink("repo-1", "https://github.com/acme/widget/pull/42")},
			}
			reader := workflowCompletionEvidenceReader{tasks: newWorkflowCompletionTaskFixture(), provider: provider}
			got, err := reader.Read(context.Background(), "task", nil, "")
			require.NoError(t, err)
			require.True(t, got.Result.Satisfied)
			require.Equal(t, 0, provider.listCalls)
			require.Equal(t, 0, provider.evidenceCalls)
		})
	})
}

func newWorkflowCompletionTaskFixture() workflowCompletionTaskReader {
	return workflowCompletionTaskReaderFunc(func(context.Context, string) (*models.Task, error) {
		return &models.Task{ID: "task", WorkspaceID: "workspace"}, nil
	})
}

type workflowCompletionTaskReaderFunc func(context.Context, string) (*models.Task, error)

func (f workflowCompletionTaskReaderFunc) GetTask(ctx context.Context, taskID string) (*models.Task, error) {
	return f(ctx, taskID)
}

type workflowCompletionProviderFixture struct {
	links         []*github.TaskPR
	evidence      github.CompletionProviderEvidence
	readErr       error
	listCalls     int
	evidenceCalls int
	mutationCalls int
	lastCandidate *github.TaskPR
	lastPredicate github.CompletionPredicateInput
	lastTaskIDs   []string
	lastWorkspace string
}

type workflowCompletionCandidateFixture struct {
	response mcphandlers.TaskChangeRequestReadResponse
	err      error
}

func (f workflowCompletionCandidateFixture) GetTaskChangeRequests(
	context.Context,
	string,
) (mcphandlers.TaskChangeRequestReadResponse, error) {
	return f.response, f.err
}

func workflowProviderStringPointer(value string) *string {
	return &value
}

func (p *workflowCompletionProviderFixture) ListTaskPRs(_ context.Context, taskIDs []string) (map[string][]*github.TaskPR, error) {
	p.listCalls++
	p.lastTaskIDs = append([]string(nil), taskIDs...)
	return map[string][]*github.TaskPR{"task": p.links}, nil
}

func (p *workflowCompletionProviderFixture) ReadWorkflowCompletionProviderEvidence(
	_ context.Context,
	workspaceID string,
	candidate *github.TaskPR,
	predicate github.CompletionPredicateInput,
) (github.CompletionProviderEvidence, error) {
	p.evidenceCalls++
	p.lastCandidate = candidate
	p.lastPredicate = predicate
	p.lastWorkspace = workspaceID
	return p.evidence, p.readErr
}

func workflowProviderLink(repositoryID, url string) *github.TaskPR {
	return &github.TaskPR{
		WorkspaceID: "workspace", TaskID: "task", RepositoryID: repositoryID,
		Owner: "acme", Repo: "widget", PRNumber: 42, PRURL: url, GitHubHost: "https://github.com",
		Source: github.TaskPRSourceObservation, HeadSHA: "head-current",
	}
}
