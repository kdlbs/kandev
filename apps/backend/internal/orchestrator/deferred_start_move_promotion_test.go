package orchestrator

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
)

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.6: an idle move whose WIP-queued
// entry resumes through queue promotion when the dependency resolves cancels
// the deferred start, as the direct unblock does.
func TestDeferredStart_QueuePromotionHonorsIdleMove(t *testing.T) {
	for name, options := range map[string]*workflowmove.EntryOptions{
		"start agent off":           {AutoStart: boolPtrForTest(false)},
		"skip without instructions": {SkipStepPrompt: true},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			svc, repo, launches := newDeferredMoveOptionsFixture(t, options, nil)
			steps, ok := svc.workflowStepGetter.(*mockStepGetter)
			require.True(t, ok)
			steps.steps[deferredStartHoldStep] = &wfmodels.WorkflowStep{ID: deferredStartHoldStep, WorkflowID: "wf1", Name: "Hold"}
			task, err := repo.GetTask(ctx, deferredChainTaskID)
			require.NoError(t, err)
			task.WIPAdmitted = true
			task.Metadata[models.MetaKeyQueuePromotionPending] = map[string]interface{}{"from_step_id": deferredStartHoldStep}
			require.NoError(t, repo.UpdateTask(ctx, task))

			svc.autoStartTaskForStep(ctx, deferredChainTaskID, deferredStartAgentStep, events.TaskDependenciesResolved, 0, false)
			requireNoDeferredMoveLaunch(t, svc, repo, launches, false)

			svc.SetTaskDependencyReader(&pendingSweepReader{
				resolvedDependencyReader: resolvedDependencyReader{dependents: []string{deferredChainTaskID}}, repo: repo,
			})
			svc.reconcileDependencyLaunchesOnStartup(ctx)
			requireNoDeferredMoveLaunch(t, svc, repo, launches, false)
		})
	}
}
