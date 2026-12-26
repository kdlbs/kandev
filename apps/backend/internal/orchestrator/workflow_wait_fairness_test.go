package orchestrator

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

func testWorkflowWaitRecoveryFairness(t *testing.T) {
	t.Run("mixed waits", func(t *testing.T) {
		ctx := context.Background()
		fixture, wait, service, update := workflowWaitEventFixture(t)
		task, err := fixture.repo.GetTask(ctx, wait.TaskID)
		require.NoError(t, err)
		session, err := fixture.repo.GetTaskSession(ctx, wait.SessionID)
		require.NoError(t, err)
		now := time.Now().UTC().Truncate(time.Microsecond)
		observer := &fakeWorkflowProcessObserver{}
		for i := 0; i < 129; i++ {
			processID := "proc-fair-" + strconv.Itoa(i)
			observation := runningProcessObservation()
			observation.ProcessID = processID
			observation.SessionID = session.ID
			observation.InstanceID = "instance-" + strconv.Itoa(i)
			observation.Cursor = "running"
			observation.LogRef = "process:" + processID
			observer.set(observation)
			insertOrchestratorProcessWait(t, fixture, task, session, processID, "instance-"+strconv.Itoa(i),
				now.Add(-time.Hour).Add(time.Duration(i)*time.Millisecond), now.Add(2*time.Hour))
		}
		service.SetWorkflowProcessObserver(observer)
		_, err = fixture.repo.DB().ExecContext(ctx, fixture.repo.DBX().Rebind(`
			UPDATE workflow_waits SET next_attempt_at = ? WHERE wait_id = ?`),
			now.Add(-time.Second), wait.WaitID)
		require.NoError(t, err)

		service.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, service))
		stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
		require.Equal(t, "ci:updated:success", stored.ResultRef)
		entries, err := fixture.svc.messageQueue.ListEntries(ctx, wait.SessionID)
		require.NoError(t, err)
		require.Len(t, entries, 1)
		require.Contains(t, entries[0].Content, "CI for pull request #42")
		require.Equal(t, 1, stored.Evaluations)

		for i := 0; i < 129; i++ {
			processID := "proc-fair-" + strconv.Itoa(i)
			row, getErr := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, "wait-"+processID)
			require.NoError(t, getErr)
			require.Equal(t, models.WorkflowWaitStateWaiting, row.State)
			if i < 128 {
				require.Equal(t, 1, row.Evaluations)
				require.True(t, row.NextAttemptAt.After(now), "each fair-page process row must advance its fallback")
			} else {
				require.Zero(t, row.Evaluations, "the bounded first page leaves the next row for the next tick")
			}
		}

		service.handleWorkflowWaitPRUpdate(ctx, update)
		service.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, service))
		entries, err = fixture.svc.messageQueue.ListEntries(ctx, wait.SessionID)
		require.NoError(t, err)
		require.Len(t, entries, 1, "duplicate hints and recovery must not duplicate the wake")
		lastProcess, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, "wait-proc-fair-128")
		require.NoError(t, err)
		require.Equal(t, 1, lastProcess.Evaluations)
	})
}

func insertOrchestratorProcessWait(
	t *testing.T,
	fixture *profileSwitchFixture,
	task *models.Task,
	session *models.TaskSession,
	processID, instanceID string,
	createdAt, deadline time.Time,
) {
	t.Helper()
	waitID := "wait-" + processID
	_, err := fixture.repo.DB().ExecContext(context.Background(), fixture.repo.DBX().Rebind(`INSERT INTO workflow_waits (
		wait_id, task_id, workspace_id, session_id, session_incarnation_id, workflow_id, step_id, entry_id,
		owner_epoch, candidate_ref, kind, source_ref, source_label, source_generation, source_cursor,
		operation_id, payload_digest, yield_turn_id, state, deadline, next_attempt_at, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		waitID, task.ID, task.WorkspaceID, session.ID, session.QueueIncarnationID,
		task.WorkflowID, task.WorkflowStepID, 1, 1, processID, models.WorkflowWaitKindProcess,
		"src-"+waitID, "Managed process "+processID, instanceID,
		"running", "op-"+waitID, "digest-"+waitID, "turn-wait-budget",
		models.WorkflowWaitStateWaiting, deadline.UTC(), createdAt.UTC(), createdAt.UTC(), createdAt.UTC())
	require.NoError(t, err)
}
