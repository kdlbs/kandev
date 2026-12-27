package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/task/models"
)

func TestWorkflowPublicJourney(t *testing.T) {
	t.Run("journey-1/75_minute_explicit_wait_restart_burst_and_observed_bounds", func(t *testing.T) {
		ctx := context.Background()
		fixture, wait, service, update := workflowWaitEventFixture(t)
		service.installWorkflowWaitInputObserver(service.messageQueue)
		now := time.Now().UTC()
		wait.CreatedAt = now.Add(-75 * time.Minute)
		wait.Deadline = now.Add(45 * time.Minute)
		require.Equal(t, 49, wait.EvaluationBudget())
		_, err := fixture.repo.DB().ExecContext(ctx, fixture.repo.DBX().Rebind(`
			UPDATE workflow_waits SET created_at = ?, deadline = ?, next_attempt_at = ? WHERE wait_id = ?
		`), wait.CreatedAt, wait.Deadline, now.Add(-time.Second), wait.WaitID)
		require.NoError(t, err)

		baseline := *update
		baseline.ChecksState = "pending"
		baseline.ChecksPassing = 1
		baseline.UpdatedAt = now.Add(-2 * time.Hour)
		githubService := fixture.svc.githubService.(*mockGitHubService)
		var providerReads int
		githubService.taskPRs = []*github.TaskPR{&baseline}
		githubService.taskPRListFunc = func(_ context.Context, _ []string) (map[string][]*github.TaskPR, error) {
			providerReads++
			return map[string][]*github.TaskPR{wait.TaskID: {&baseline}}, nil
		}

		var evaluationCheckpoints []int
		for interval := 1; interval <= 15; interval++ {
			baseline.ChecksPassing = interval
			baseline.ChecksTotal = interval + 1
			baseline.ChecksState = "pending"
			baseline.CheckSummary = nil
			if interval%2 == 0 {
				baseline.ChecksState = "failure"
				baseline.CheckSummary = &github.CheckSummary{HeadSHA: baseline.HeadSHA, Display: &github.CheckDisplayObservation{
					State: "pending", Source: "rollup", ObservedAt: now,
				}}
			}
			_, err = fixture.repo.DB().ExecContext(ctx, fixture.repo.DBX().Rebind(`
				UPDATE workflow_waits SET next_attempt_at = ? WHERE wait_id = ?
			`), time.Now().UTC().Add(-time.Second), wait.WaitID)
			require.NoError(t, err)
			worker := service
			if interval == 8 {
				// A backend restart reloads the same durable counters and cursor.
				worker = &Service{
					repo: fixture.repo, messageQueue: service.messageQueue,
					githubService: githubService, logger: testLogger(),
				}
			}
			worker.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, worker))
			stored, readErr := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
			require.NoError(t, readErr)
			require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)
			require.Equal(t, interval, stored.Evaluations)
			require.LessOrEqual(t, stored.Evaluations, 32)
			evaluationCheckpoints = append(evaluationCheckpoints, stored.Evaluations)
			entries, listErr := service.messageQueue.ListEntries(ctx, wait.SessionID)
			require.NoError(t, listErr)
			require.Empty(t, entries, "a healthy pending CI run must produce no interim wake")
		}
		require.LessOrEqual(t, providerReads, 32*32)
		require.Equal(t, 15, evaluationCheckpoints[len(evaluationCheckpoints)-1])

		// Success at minute 75 produces exactly one wake within the remaining
		// evaluation budget, and a burst of duplicate hints cannot wake twice.
		success := baseline
		success.ChecksState = "success"
		success.ChecksPassing = 2
		success.UpdatedAt = now.Add(time.Minute)
		githubService.taskPRs = []*github.TaskPR{&success}
		githubService.taskPRListFunc = func(_ context.Context, _ []string) (map[string][]*github.TaskPR, error) {
			providerReads++
			return map[string][]*github.TaskPR{wait.TaskID: {&success}}, nil
		}
		_, err = fixture.repo.DB().ExecContext(ctx, fixture.repo.DBX().Rebind(`
			UPDATE workflow_waits SET next_attempt_at = ? WHERE wait_id = ?
		`), time.Now().UTC().Add(-time.Second), wait.WaitID)
		require.NoError(t, err)
		service.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, service))
		stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
		require.LessOrEqual(t, stored.Evaluations, 32)
		for i := 0; i < 4; i++ {
			service.handleWorkflowWaitPRUpdate(ctx, &success)
		}
		service.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, service))
		entries, err := service.messageQueue.ListEntries(ctx, wait.SessionID)
		require.NoError(t, err)
		require.Len(t, entries, 1, "duplicate provider hints must coalesce to one accepted wake")
		require.LessOrEqual(t, providerReads, 32*32)
		t.Logf("observed explicit wait bounds: evaluations=%d provider_reads=%d wakes=%d",
			stored.Evaluations, providerReads, len(entries))
	})

	t.Run("journey-1/managed_process_exit_restart_and_correction_coalesce", func(t *testing.T) {
		ctx := context.Background()
		observer := &fakeWorkflowProcessObserver{}
		observer.set(runningProcessObservation())
		processFixture, processWait, processService := seedWorkflowProcessWait(t, observer)
		observer.set(exitedProcessObservation("instance-a", 0))
		processService.runWorkflowWaitStartupRecovery(ctx, mustWorkflowWaitStore(t, processService))
		processService.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, processService))
		processEntries, err := processFixture.svc.messageQueue.ListEntries(ctx, processWait.SessionID)
		require.NoError(t, err)
		require.Len(t, processEntries, 1)
		processStored, err := processFixture.repo.GetWorkflowWait(ctx, processWait.TaskID, processWait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateDispatched, processStored.State)

		// The gated transition/recovery journey uses the integrated engine and
		// automatic provider path rather than injected status rows.
		fixture := prepareAutomaticCompletionFixture(t, "journey-gate-task", "journey-gate-session", "journey-gate-source", "journey-gate-target")
		require.False(t, fixture.service.processOnTurnCompleteViaEngine(ctx, fixture.task.ID, fixture.session))
		blocked, err := fixture.repo.GetWorkflowCompletionEvaluation(ctx, fixture.task.ID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowCompletionStateBlocked, blocked.State)
		_, err = fixture.repo.DB().ExecContext(ctx,
			`UPDATE task_workflow_completions SET retry_at = ? WHERE task_id = ?`,
			time.Now().UTC().Add(-time.Second), fixture.task.ID)
		require.NoError(t, err)
		fixture.verifier.Store(true)
		fixture.service.runWorkflowCompletionRecovery(ctx)
		current, err := fixture.service.repo.GetTask(ctx, fixture.task.ID)
		require.NoError(t, err)
		require.Equal(t, "journey-gate-target", current.WorkflowStepID)
	})
}
