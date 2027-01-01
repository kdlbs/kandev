package service

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/statussummary"
)

type fixedStatusSummaryPRReader struct {
	pullRequests []statussummary.PullRequestInput
	calls        int
}

func (r *fixedStatusSummaryPRReader) ListTaskStatusSummaryPullRequests(
	context.Context,
	[]string,
) (map[string][]statussummary.PullRequestInput, error) {
	r.calls++
	return map[string][]statussummary.PullRequestInput{"task-1": r.pullRequests}, nil
}

func TestReconcileLegacyPRProjectionPersistsVersionOnceForEmptyAndUnchangedData(t *testing.T) {
	unchangedPR := statussummary.PullRequestInput{
		Key: "repo-pr-1", State: "open", Number: 42,
		ReviewState: "approved", ChecksState: "success",
	}
	for _, test := range []struct {
		name         string
		pullRequests []statussummary.PullRequestInput
	}{
		{name: "zero pull requests"},
		{name: "unchanged single pull request", pullRequests: []statussummary.PullRequestInput{unchangedPR}},
	} {
		t.Run(test.name, func(t *testing.T) {
			svc, _, repo := createTestService(t)
			ctx := context.Background()
			createTaskWithoutRepositories(t, ctx, repo)
			svc.statusSummaries = repo
			reader := &fixedStatusSummaryPRReader{pullRequests: test.pullRequests}
			svc.SetTaskStatusSummaryPRReader(reader)
			task := &models.Task{ID: "task-1", WorkspaceID: "ws-1"}
			legacy := statussummary.TaskStatusSummary{
				Revision: 7,
				PullRequest: statussummary.BuildFromAuthoritative(statussummary.RebuildInput{
					PRObserved: true, PullRequests: test.pullRequests,
				}).PullRequest,
			}
			if _, err := repo.CompareAndUpdateTaskStatusSummary(ctx, &statussummary.StoredTaskStatusSummary{
				TaskID: task.ID, WorkspaceID: task.WorkspaceID, Summary: legacy,
			}); err != nil {
				t.Fatalf("seed legacy summary: %v", err)
			}
			summaries := map[string]*statussummary.TaskStatusSummary{task.ID: &legacy}

			svc.reconcileLegacyPRProjections(ctx, []*models.Task{task}, summaries)
			persisted, err := repo.LoadTaskStatusSummaries(ctx, []string{task.ID})
			if err != nil {
				t.Fatalf("reload reconciled summary: %v", err)
			}
			got := persisted[task.ID]
			if got == nil || got.PRProjectionVersion != statussummary.CurrentPRProjectionVersion || got.Revision != 8 {
				t.Fatalf("persisted summary = %+v, want version %d and revision 8", got, statussummary.CurrentPRProjectionVersion)
			}

			svc.reconcileLegacyPRProjections(ctx, []*models.Task{task}, persisted)
			if reader.calls != 1 || persisted[task.ID].Revision != 8 {
				t.Fatalf("projection repeated: reader calls=%d revision=%d", reader.calls, persisted[task.ID].Revision)
			}
		})
	}
}
