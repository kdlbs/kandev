package service

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
)

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.6: while a task waits for its
// start-when-unblocked launch, a later optioned move replaces the earlier
// move's options instead of conflicting with them.
func TestService_MoveTaskWithOptionsReplacesMarkerWhileStartWaits(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	seedMoveWorkflows(t, ctx, repo)
	seedMoveSteps(svc)
	createMoveTask(t, ctx, repo, "task-waiting", "wf-source", "step-source", nil)
	seedStrandedMarker(t, ctx, repo, "task-waiting", "step-source")
	task, err := repo.GetTask(ctx, "task-waiting")
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	task.Metadata[models.MetaKeyDeferredLaunch] = map[string]interface{}{
		"intent": "start", "agent_profile_id": "profile-1",
		models.DeferredLaunchStartWhenUnblockedKey: true,
	}
	if err := repo.UpdateTask(ctx, task); err != nil {
		t.Fatalf("UpdateTask: %v", err)
	}

	_, err = svc.MoveTaskWithOptions(ctx, "task-waiting", "wf-source", "step-review-target", 0, MoveTaskOptions{
		EntryOptions: &workflowmove.EntryOptions{Instructions: "newest wins"},
	})
	if err != nil {
		t.Fatalf("optioned move while the start waits: %v", err)
	}
	stored, err := repo.GetTask(ctx, "task-waiting")
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	marker, _ := stored.Metadata[models.MetaKeyWorkflowMovePending].(map[string]interface{})
	options, err := workflowmove.DecodeEntryOptionsJSON([]byte(marker["options"].(string)))
	if err != nil || options == nil || options.Instructions != "newest wins" {
		t.Fatalf("marker options = %+v (err %v), want the newest move's options", options, err)
	}
	if !models.HasStartWhenUnblockedIntent(stored) {
		t.Fatal("the move dropped the start-when-unblocked request")
	}
}
