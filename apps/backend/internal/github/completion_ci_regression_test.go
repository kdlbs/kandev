package github

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestWorkflowCompletionCIRequiresStableBaseAndPromotionEvidence(t *testing.T) {
	createdAt := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	readyAt := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	basePR := func() *PR {
		return &PR{
			Number: 42, RepoOwner: "acme", RepoName: "widget", State: "open", Draft: false,
			IsDraftObserved: true, HeadSHA: "head-fresh", HeadBranch: "feature", HeadRepoID: 901,
			BaseSHA: "base-a", BaseBranch: "main", BaseRepoID: 902, BaseRepoOwner: "acme",
			BaseRepoName: "widget", BaseDefaultBranch: "main", CreatedAt: createdAt,
		}
	}
	readyTimeline := func(events ...string) string {
		nodes := ""
		for i, event := range events {
			if i > 0 {
				nodes += ","
			}
			nodes += event
		}
		return `{"data":{"repository":{"pullRequest":{"timelineItems":{"nodes":[` + nodes +
			`],"pageInfo":{"hasNextPage":false,"endCursor":"cursor-1"}}}}}}`
	}
	readyEvent := func(id string, at time.Time) string {
		return `{"__typename":"ReadyForReviewEvent","id":"` + id + `","createdAt":"` + at.Format(time.RFC3339) + `"}`
	}
	run := func(t *testing.T, prs []*PR, timeline string, statusAt time.Time) (CompletionProviderEvidence, CompletionEvidenceResult) {
		t.Helper()
		client := &workflowCompletionCIClient{
			MockClient: NewMockClient(),
			inventory: WorkflowCompletionRuleInventory{
				RequiredChecks: []RequiredStatusCheck{{Context: "external-build"}},
			},
			prs:      prs,
			timeline: &completionTimelineExecutor{responses: []string{timeline, timeline}},
		}
		completedAt := statusAt.Add(time.Minute)
		client.AddCheckRuns("acme", "widget", "head-fresh", []CheckRun{{
			ID: 321, CommitRef: "head-fresh", Name: "external-build", Source: checkSourceStatusContext,
			Status: checkStatusCompleted, Conclusion: checkStatusSuccess,
			StartedAt: &statusAt, CompletedAt: &completedAt,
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
		return evidence, EvaluateCompletionEvidence(predicate, evidence)
	}

	t.Run("base change across reads blocks", func(t *testing.T) {
		initial := basePR()
		changed := *initial
		changed.BaseSHA = "base-b"
		timeline := readyTimeline()
		evidence, result := run(t, []*PR{initial, &changed}, timeline, createdAt.Add(time.Hour))
		require.False(t, result.Satisfied, "base change must not reuse earlier base evidence")
		require.Equal(t, "check_registration_unknown", result.Reason)
		require.Equal(t, "base-a", evidence.CandidateBaseSHA)
	})

	t.Run("missing base SHA blocks", func(t *testing.T) {
		initial := basePR()
		initial.BaseSHA = ""
		timeline := readyTimeline()
		_, result := run(t, []*PR{initial}, timeline, createdAt.Add(time.Hour))
		require.False(t, result.Satisfied)
		require.Equal(t, "check_registration_unknown", result.Reason)
	})

	t.Run("status created before latest readiness promotion blocks", func(t *testing.T) {
		pr := basePR()
		timeline := readyTimeline(readyEvent("ready-1", readyAt))
		_, result := run(t, []*PR{pr}, timeline, createdAt)
		require.False(t, result.Satisfied)
		require.Equal(t, "check_registration_unknown", result.Reason)
	})

	t.Run("status after first ready but before repeated readiness blocks", func(t *testing.T) {
		pr := basePR()
		timeline := readyTimeline(
			readyEvent("ready-1", createdAt),
			readyEvent("ready-2", readyAt),
		)
		_, result := run(t, []*PR{pr}, timeline, createdAt.Add(30*time.Minute))
		require.False(t, result.Satisfied)
		require.Equal(t, "check_registration_unknown", result.Reason)
	})

	t.Run("missing readiness epoch blocks", func(t *testing.T) {
		pr := basePR()
		_, result := run(t, []*PR{pr}, `{"errors":[{"message":"Resource not accessible"}]}`, createdAt.Add(time.Hour))
		require.False(t, result.Satisfied)
		require.Equal(t, "check_registration_unknown", result.Reason)
	})

	t.Run("status after promotion without event linkage stays unknown", func(t *testing.T) {
		pr := basePR()
		timeline := readyTimeline(readyEvent("ready-1", readyAt))
		evidence, result := run(t, []*PR{pr}, timeline, readyAt.Add(time.Minute))
		require.False(t, result.Satisfied, "result=%+v evidence=%+v", result, evidence)
		require.Equal(t, "check_registration_unknown", result.Reason)
		require.Empty(t, evidence.Checks)
	})

	t.Run("opened-ready creation accepts same-time status", func(t *testing.T) {
		pr := basePR()
		timeline := readyTimeline()
		evidence, result := run(t, []*PR{pr}, timeline, createdAt)
		require.True(t, result.Satisfied, "result=%+v evidence=%+v", result, evidence)
	})
}

func TestWorkflowCompletionEmptyInventoryKeepsStableSnapshot(t *testing.T) {
	createdAt := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	pr := &PR{
		Number: 42, RepoOwner: "acme", RepoName: "widget", State: "open", Draft: false,
		IsDraftObserved: true, HeadSHA: "head-fresh", HeadBranch: "feature", HeadRepoID: 901,
		BaseSHA: "base-a", BaseBranch: "main", BaseRepoID: 902, BaseRepoOwner: "acme",
		BaseRepoName: "widget", BaseDefaultBranch: "main", CreatedAt: createdAt,
	}
	timeline := `{"data":{"repository":{"pullRequest":{"timelineItems":{"nodes":[],"pageInfo":{"hasNextPage":false,"endCursor":""}}}}}}`
	client := &workflowCompletionCIClient{
		MockClient: NewMockClient(),
		prs:        []*PR{pr, pr},
		timeline:   &completionTimelineExecutor{responses: []string{timeline, timeline}},
	}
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
	require.Equal(t, "required_checks_unknown", result.Reason)
	require.True(t, evidence.CheckRegistrationProven)
}

func TestEvaluateRequiredChecksRequiresConfirmedRegistrationBeforeApprovalHold(t *testing.T) {
	result := evaluateRequiredChecks(CompletionProviderEvidence{
		CheckInventoryComplete:  true,
		CheckRegistrationKnown:  true,
		CheckRegistrationProven: false,
		Checks: []CompletionCheckEvidence{{
			Name: "workflow.yml", Required: true, Current: true, Held: true,
			holdReason: "workflow_approval_required", Link: "https://github.com/acme/widget/actions/runs/50",
		}},
	})
	require.Equal(t, "check_registration_unknown", result.Reason)
	require.Empty(t, result.Link)
}

func TestWorkflowCompletionAppBoundRegistration(t *testing.T) {
	now := time.Now()
	status := CheckRun{ID: 5, AppID: 15368, Name: "Gate", Source: checkSourceStatusContext, CommitRef: "head", StartedAt: &now, CompletedAt: &now, Status: "completed"}
	rule := RequiredStatusCheck{Context: "Gate", AppID: 15368}
	require.True(t, workflowCompletionCheckMatchesRequired(status, rule))
	require.True(t, currentCommitStatusIsProven(&PR{HeadSHA: "head"}, status, rule))
	status.AppID++
	require.False(t, workflowCompletionCheckMatchesRequired(status, rule))
}

func TestWorkflowCompletionProviderReplay(t *testing.T) {
	path, rev, ok := splitWorkflowRunPath(".github/workflows/full-ci.yml")
	require.True(t, ok)
	require.Equal(t, ".github/workflows/full-ci.yml", path)
	require.Empty(t, rev)
	def, err := ParseWorkflowTriggerDefinition([]byte("on:\n  pull_request:\n    types: [labeled, synchronize, reopened]\n"))
	require.NoError(t, err)
	input := workflowTriggerInput(def, "pull_request")
	input.ReadyEpochStartedAt = input.Run.CreatedAt.Add(time.Hour)
	require.True(t, EvaluateWorkflowTriggerEvidence(input).Registered)
}

func TestWorkflowCompletionJobOutcomes(t *testing.T) {
	for _, tc := range []struct{ status, conclusion, reason string }{{"in_progress", "", "required_check_running"}, {"queued", "", "required_check_pending"}, {"completed", "failure", "required_check_failed"}} {
		result := evaluateRequiredChecks(CompletionProviderEvidence{CheckInventoryComplete: true, CheckRegistrationKnown: true, CheckRegistrationProven: true, Checks: []CompletionCheckEvidence{{Required: true, Current: true, Status: tc.status, Conclusion: tc.conclusion}}})
		require.Equal(t, tc.reason, result.Reason)
	}
}

func TestWorkflowCompletionApprovalHolds(t *testing.T) {
	run := workflowTriggerInput(WorkflowTriggerDefinition{}, "pull_request").Run
	run.HeadRepoOwner = "fork"
	run.HeadRepoName = "widget"
	run.Conclusion = "action_required"
	run.Path = ".github/workflows/ci.yml@0123456789012345678901234567890123456789"
	run.HTMLURL = "https://github.com/acme/widget/actions/runs/501"
	pr := &PR{RepoOwner: "acme", RepoName: "widget", CreatedAt: run.CreatedAt.Add(-time.Hour), HeadSHA: run.HeadSHA, HeadRepoID: 22, HeadBranch: run.HeadBranch, BaseRepoID: 42, Number: 42}
	candidate := &TaskPR{Owner: "acme", Repo: "widget", GitHubHost: "github.com"}
	client := &workflowCompletionCIClient{MockClient: NewMockClient(), timeline: &completionTimelineExecutor{responses: []string{`{"data":{"repository":{"pullRequest":{"timelineItems":{"nodes":[],"pageInfo":{"hasNextPage":false}}}}}}`}}}
	client.AddWorkflowRunJobs("acme", "widget", 501, 1, []WorkflowJob{})
	rule := RequiredWorkflow{Path: ".github/workflows/ci.yml", RepositoryID: 42, SHA: "0123456789012345678901234567890123456789"}
	inputs := workflowCompletionCIInputs{inventory: WorkflowCompletionRuleInventory{RequiredWorkflows: []RequiredWorkflow{rule}}, workflowRuns: []WorkflowRun{run}}
	checks, _, err := readRequiredWorkflowCompletionChecks(context.Background(), client, candidate, pr, inputs)
	require.NoError(t, err)
	result := evaluateRequiredChecks(CompletionProviderEvidence{
		CheckInventoryComplete: true, CheckRegistrationKnown: true,
		CheckRegistrationProven: true, Checks: checks,
	})
	require.Equal(t, "workflow_approval_required", result.Reason)
	require.Equal(t, run.HTMLURL, result.Link)
	rule.SHA = replayHead
	require.False(t, pinnedForkHold(pr, run, rule, checks[0].file))
	run.PullRequests = nil
	require.False(t, pinnedForkHold(pr, run, inputs.inventory.RequiredWorkflows[0], checks[0].file))
}
