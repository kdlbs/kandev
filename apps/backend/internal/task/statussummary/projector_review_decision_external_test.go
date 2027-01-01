package statussummary_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/task/statussummary"
)

type reviewDecisionSummaryStore struct {
	rows map[string]*statussummary.TaskStatusSummary
}

func (s *reviewDecisionSummaryStore) LoadTaskStatusSummaries(
	_ context.Context,
	taskIDs []string,
) (map[string]*statussummary.TaskStatusSummary, error) {
	rows := make(map[string]*statussummary.TaskStatusSummary, len(taskIDs))
	for _, taskID := range taskIDs {
		if summary := s.rows[taskID]; summary != nil {
			copy := *summary
			rows[taskID] = &copy
		}
	}
	return rows, nil
}

func (s *reviewDecisionSummaryStore) CompareAndUpdateTaskStatusSummary(
	_ context.Context,
	stored *statussummary.StoredTaskStatusSummary,
) (bool, error) {
	copy := stored.Summary
	s.rows[stored.TaskID] = &copy
	return true, nil
}

func TestPREventProjectsReviewDecisionRequiredFromTaskPRWireField(t *testing.T) {
	required := true
	openPR := github.TaskPR{
		WorkspaceID: "workspace-1", TaskID: "task-1", RepositoryID: "repo-1",
		Owner: "acme", Repo: "widget", PRNumber: 42, State: "open",
		ChecksState: "success", MergeableState: "clean",
		ReviewDecisionRequired: &required,
	}
	terminalPR := github.TaskPR{
		WorkspaceID: "workspace-1", TaskID: "task-1", RepositoryID: "repo-1",
		Owner: "acme", Repo: "widget", PRNumber: 43, State: "closed",
	}

	store := &reviewDecisionSummaryStore{rows: make(map[string]*statussummary.TaskStatusSummary)}
	projector := statussummary.NewProjector(statussummary.ProjectorConfig{Store: store})
	defer projector.Close()
	for _, pr := range []github.TaskPR{openPR, terminalPR} {
		payload, err := json.Marshal(pr)
		if err != nil {
			t.Fatalf("marshal TaskPR event: %v", err)
		}
		var data map[string]interface{}
		if err := json.Unmarshal(payload, &data); err != nil {
			t.Fatalf("decode TaskPR event: %v", err)
		}
		if err := projector.HandleEvent(context.Background(), bus.NewEvent(events.GitHubTaskPRUpdated, "test", data)); err != nil {
			t.Fatalf("project TaskPR event: %v", err)
		}
	}

	got := store.rows["task-1"]
	if got == nil || got.PullRequest == nil || got.PullRequest.AggregateState != "awaiting_review" {
		t.Fatalf("live PR aggregate = %+v, want awaiting_review from serialized review decision", got)
	}
}
