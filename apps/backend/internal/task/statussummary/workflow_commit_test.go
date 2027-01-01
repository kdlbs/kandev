package statussummary

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
)

func TestWorkflowCommit(t *testing.T) {
	ctx := context.Background()
	store := newProjectorTestStore()
	eventBus := bus.NewMemoryEventBus(logger.Default())
	t.Cleanup(eventBus.Close)
	current := WorkflowCompletionSummaryFromEvaluation(&models.WorkflowCompletionEvaluation{
		Version: 4, State: models.WorkflowCompletionStateBlocked,
		Reason: "candidate_ambiguous", Expected: "one linked change request",
		Observed: "two open linked change requests", Action: "select_change_request",
		SafeURL: "https://github.com/kandev/backend/pull/41", CandidateID: "private-candidate-id",
		OwnerSessionID: "private-session-id",
	})
	projector := NewProjector(ProjectorConfig{
		Store: store, EventBus: eventBus,
		ResolveWorkspace: func(context.Context, string) (string, error) { return "workspace-1", nil },
		LoadWorkflowCompletion: func(context.Context, string) (*WorkflowCompletionSummary, error) {
			return cloneWorkflowCompletion(current), nil
		},
	})
	refresh := func() {
		t.Helper()
		event := bus.NewEvent(events.WorkflowCompletionUpdated, "test", map[string]string{"task_id": "task-commit"})
		require.NoError(t, projector.HandleEvent(ctx, event))
	}

	refresh()
	blocked := store.summary("task-commit")
	require.NotNil(t, blocked.WorkflowCompletion)
	require.Equal(t, models.WorkflowCompletionStateBlocked, blocked.WorkflowCompletion.State)
	require.Equal(t, "select_change_request", blocked.WorkflowCompletion.Action)
	require.Equal(t, "https://github.com/kandev/backend/pull/41", blocked.WorkflowCompletion.URL)
	encoded, err := json.Marshal(blocked)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "private-candidate-id")
	require.NotContains(t, string(encoded), "private-session-id")

	current = &WorkflowCompletionSummary{Kind: "condition", State: models.WorkflowCompletionStateReady, Version: "v5"}
	refresh()
	ready := store.summary("task-commit")
	require.NotNil(t, ready.WorkflowCompletion)
	require.Equal(t, models.WorkflowCompletionStateReady, ready.WorkflowCompletion.State)
	require.Equal(t, "v5", ready.WorkflowCompletion.Version)
}
