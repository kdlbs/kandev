package gitlab

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

// The username was read from the connection of the workspace the task has left.
func TestStore_RebindTaskMRReviewer_RefusesAnotherWorkspace(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	seedTask(t, store, "task-1", "ws-destination")
	alice := "alice"
	if _, err := store.UpdateTaskMRAutomationOptions(ctx, "task-1", TaskMRAutomationPatch{PromptOnReviewRequested: boolPtr(true)}, &alice); err != nil {
		t.Fatal(err)
	}
	if _, err := store.RebindTaskMRReviewer(ctx, "task-1", "ws-source", "bob"); !errors.Is(err, repoerrors.ErrTaskRepositoryPlacementChanged) {
		t.Fatalf("RebindTaskMRReviewer = %v, want ErrTaskRepositoryPlacementChanged", err)
	}
	if opts, err := store.GetTaskMRAutomationOptions(ctx, "task-1"); err != nil || opts.ReviewReviewerUsername != "alice" {
		t.Fatalf("reviewer = %+v, %v; want alice", opts, err)
	}
}
