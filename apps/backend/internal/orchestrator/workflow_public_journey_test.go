package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

func TestWorkflowPublicJourney(t *testing.T) {
	t.Run("journey-1/reference_ci_wait_restart_burst_and_managed_process_exit", func(t *testing.T) {
		ctx := context.Background()
		fixture, wait, service, update := workflowWaitEventFixture(t)
		wait.CreatedAt = time.Date(2026, 12, 19, 20, 0, 0, 0, time.UTC)
		wait.Deadline = wait.CreatedAt.Add(2 * time.Hour)
		require.Equal(t, 49, wait.EvaluationBudget())
		require.LessOrEqual(t, 1+15+15, 32)
		service.installWorkflowWaitInputObserver(service.messageQueue)

		// A burst of duplicate provider events yields one accepted wake.
		for i := 0; i < 4; i++ {
			service.handleWorkflowWaitPRUpdate(ctx, update)
		}
		service.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, service))
		entries, err := service.messageQueue.ListEntries(ctx, wait.SessionID)
		require.NoError(t, err)
		require.Len(t, entries, 1)
		stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)

		// Managed process exit is recovered once after restart and duplicate
		// callbacks cannot wake again.
		observer := &fakeWorkflowProcessObserver{}
		observer.set(runningProcessObservation())
		processFixture, processWait, processService := seedWorkflowProcessWait(t, observer)
		observer.set(exitedProcessObservation("instance-a", 0))
		processService.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, processService))
		processService.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, processService))
		processEntries, err := processFixture.svc.messageQueue.ListEntries(ctx, processWait.SessionID)
		require.NoError(t, err)
		require.Len(t, processEntries, 1)
		processStored, err := processFixture.repo.GetWorkflowWait(ctx, processWait.TaskID, processWait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateDispatched, processStored.State)
	})
}
