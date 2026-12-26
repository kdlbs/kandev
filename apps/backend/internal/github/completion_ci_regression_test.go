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

	t.Run("status after promotion succeeds", func(t *testing.T) {
		pr := basePR()
		timeline := readyTimeline(readyEvent("ready-1", readyAt))
		evidence, result := run(t, []*PR{pr}, timeline, readyAt.Add(time.Minute))
		require.True(t, result.Satisfied, "result=%+v evidence=%+v", result, evidence)
		require.Len(t, evidence.Checks, 1)
	})

	t.Run("opened-ready creation accepts same-time status", func(t *testing.T) {
		pr := basePR()
		timeline := readyTimeline()
		evidence, result := run(t, []*PR{pr}, timeline, createdAt)
		require.True(t, result.Satisfied, "result=%+v evidence=%+v", result, evidence)
	})
}
