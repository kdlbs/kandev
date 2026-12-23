package sqlite

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

func TestWorkflowWaitFairness(t *testing.T) {
	t.Run("mix over one hundred waits exposes expiry, due fallback, and fair ordering", func(t *testing.T) {
		repo, task := seedTaskTransferFixture(t)
		ctx := t.Context()
		session, err := repo.GetTaskSession(ctx, "session-running")
		require.NoError(t, err)
		now := time.Now().UTC().Truncate(time.Microsecond)
		for i := 0; i < 130; i++ {
			kind := models.WorkflowWaitKindVerification
			if i == 129 {
				kind = models.WorkflowWaitKindCI
			}
			deadline := now.Add(24 * time.Hour)
			if i >= 128 {
				deadline = now.Add(5 * time.Minute)
			}
			insertWorkflowWaitRow(t, repo, task, session, "wait-fair-"+strconv.Itoa(i), kind,
				deadline, now.Add(-2*time.Minute), now.Add(time.Duration(i)*time.Millisecond))
		}

		expired, err := repo.ListExpiredWorkflowWaits(ctx, now.Add(5*time.Minute+time.Second), 128)
		require.NoError(t, err)
		require.Len(t, expired, 2)
		require.Equal(t, "wait-fair-128", expired[0].WaitID)

		due, err := repo.ListDueWorkflowWaits(ctx, now.Add(5*time.Minute+time.Second), 128)
		require.NoError(t, err)
		require.Len(t, due, 1, "process and verification rows must not fill the generic due page")
		require.Equal(t, "wait-fair-129", due[0].WaitID)

		active, err := repo.ListActiveWorkflowWaitsByKind(ctx, models.WorkflowWaitKindVerification, 128)
		require.NoError(t, err)
		require.Len(t, active, 128)
		require.Equal(t, "wait-fair-128", active[0].WaitID, "the earliest deadline must be on the first fair page")

		dueVerification, err := repo.ListDueWorkflowWaitsByKind(ctx,
			models.WorkflowWaitKindVerification, now.Add(6*time.Minute), 128)
		require.NoError(t, err)
		require.Len(t, dueVerification, 128)
		require.NotEqual(t, "wait-fair-128", dueVerification[0].WaitID)

		eventAt := now.Add(time.Minute)
		claimed, acquired, exhausted, err := repo.ClaimWorkflowWaitEvaluation(ctx,
			"wait-fair-0", eventAt, true)
		require.NoError(t, err)
		require.True(t, acquired)
		require.False(t, exhausted)
		require.Equal(t, eventAt, claimed.LastEventAt)
		require.True(t, claimed.NextAttemptAt.After(eventAt.Add(models.WorkflowWaitObservationInterval)),
			"event evaluations must advance next_attempt_at")
	})

	t.Run("due kind pages rotate across ticks", func(t *testing.T) {
		repo, task := seedTaskTransferFixture(t)
		ctx := t.Context()
		session, err := repo.GetTaskSession(ctx, "session-running")
		require.NoError(t, err)
		now := time.Now().UTC().Truncate(time.Microsecond)
		want := map[string]bool{}
		for i := 0; i < 130; i++ {
			waitID := "wait-page-" + strconv.Itoa(i)
			want[waitID] = true
			insertWorkflowWaitRow(t, repo, task, session, waitID,
				models.WorkflowWaitKindVerification, now.Add(time.Hour), now.Add(-time.Minute), now)
		}
		seen := map[string]bool{}
		for page := 0; page < 2; page++ {
			due, listErr := repo.ListDueWorkflowWaitsByKind(ctx,
				models.WorkflowWaitKindVerification, now, 128)
			require.NoError(t, listErr)
			require.Len(t, due, 128-page*126)
			for _, wait := range due {
				claimed, acquired, _, claimErr := repo.ClaimWorkflowWaitEvaluation(ctx, wait.WaitID, now, false)
				require.NoError(t, claimErr)
				require.True(t, acquired)
				require.NoError(t, repo.ReleaseWorkflowWaitEvaluation(ctx, claimed.WaitID, claimed.Version))
				seen[wait.WaitID] = true
			}
		}
		require.Equal(t, want, seen)
	})

	t.Run("event lookup scopes task before limit", func(t *testing.T) {
		repo, task := seedTaskTransferFixture(t)
		ctx := t.Context()
		session, err := repo.GetTaskSession(ctx, "session-running")
		require.NoError(t, err)
		other := &models.Task{
			ID: "task-wait-other", WorkspaceID: task.WorkspaceID, WorkflowID: task.WorkflowID,
			WorkflowStepID: task.WorkflowStepID, Title: "Other task",
		}
		require.NoError(t, repo.CreateTask(ctx, other))
		other, err = repo.GetTask(ctx, other.ID)
		require.NoError(t, err)
		now := time.Now().UTC().Truncate(time.Microsecond)
		for i := 0; i < 128; i++ {
			insertWorkflowWaitRow(t, repo, other, session, "wait-other-"+strconv.Itoa(i),
				models.WorkflowWaitKindVerification, now.Add(time.Hour), now.Add(-time.Minute), now.Add(time.Duration(i)*time.Millisecond))
		}
		targetCreated := now.Add(time.Hour)
		insertWorkflowWaitRow(t, repo, task, session, "wait-target",
			models.WorkflowWaitKindVerification, now.Add(time.Hour), now.Add(-time.Minute), targetCreated)

		waits, err := repo.ListActiveWorkflowWaitsForTaskByKind(ctx,
			task.ID, models.WorkflowWaitKindVerification, 128)
		require.NoError(t, err)
		require.Len(t, waits, 1)
		require.Equal(t, "wait-target", waits[0].WaitID)
	})

	t.Run("registration and repeated restarts retain terminal event capacity", func(t *testing.T) {
		for _, kind := range []string{models.WorkflowWaitKindVerification, models.WorkflowWaitKindProcess} {
			repo, task := seedTaskTransferFixture(t)
			ctx := t.Context()
			session, err := repo.GetTaskSession(ctx, "session-running")
			require.NoError(t, err)
			now := time.Now().UTC().Truncate(time.Microsecond)
			waitID := "wait-restart-capacity-" + kind
			insertWorkflowWaitRow(t, repo, task, session, waitID, kind,
				now.Add(2*time.Minute), now.Add(time.Minute), now)

			registration, acquired, exhausted, err := repo.ClaimWorkflowWaitRegistrationEvaluation(ctx, waitID, now)
			require.NoError(t, err)
			require.True(t, acquired)
			require.False(t, exhausted)
			require.NoError(t, repo.ReleaseWorkflowWaitEvaluation(ctx, registration.WaitID, registration.Version))

			firstRestart, acquired, exhausted, err := repo.ClaimWorkflowWaitRestartEvaluation(ctx, waitID, now.Add(time.Second))
			require.NoError(t, err)
			require.True(t, acquired)
			require.False(t, exhausted)
			require.Equal(t, 1, firstRestart.RestartEvaluations)
			require.NoError(t, repo.ReleaseWorkflowWaitEvaluation(ctx, firstRestart.WaitID, firstRestart.Version))

			_, acquired, exhausted, err = repo.ClaimWorkflowWaitRestartEvaluation(ctx, waitID, now.Add(2*time.Second))
			require.NoError(t, err)
			require.False(t, acquired, "repeated startup read must coalesce")
			require.False(t, exhausted, "coalescing must not settle the wait")

			terminal, acquired, exhausted, err := repo.ClaimWorkflowWaitEvaluation(ctx, waitID, now.Add(4*time.Second), true)
			require.NoError(t, err)
			require.True(t, acquired, "terminal event must retain capacity")
			require.False(t, exhausted)
			require.Equal(t, 1, terminal.RestartEvaluations)
			require.Equal(t, 2, terminal.Evaluations)
			require.NoError(t, repo.ReleaseWorkflowWaitEvaluation(ctx, terminal.WaitID, terminal.Version))
		}
	})

	t.Run("terminal pending hint lowers next attempt after lease release", func(t *testing.T) {
		repo, task := seedTaskTransferFixture(t)
		ctx := t.Context()
		session, err := repo.GetTaskSession(ctx, "session-running")
		require.NoError(t, err)
		now := time.Now().UTC().Truncate(time.Microsecond)
		waitID := "wait-pending-after-release"
		insertWorkflowWaitRow(t, repo, task, session, waitID,
			models.WorkflowWaitKindProcess, now.Add(2*time.Minute), now.Add(time.Minute), now)

		marked, err := repo.MarkWorkflowWaitEventPending(ctx, waitID, now)
		require.NoError(t, err)
		require.True(t, marked, "a terminal hint must not be dropped when the competing lease already released")
		stored, err := repo.GetWorkflowWait(ctx, task.ID, waitID)
		require.NoError(t, err)
		require.False(t, stored.NextAttemptAt.After(now))
	})
}

func insertWorkflowWaitRow(
	t *testing.T,
	repo *Repository,
	task *models.Task,
	session *models.TaskSession,
	waitID, kind string,
	deadline, nextAttempt, createdAt time.Time,
) {
	t.Helper()
	_, err := repo.DB().ExecContext(context.Background(), repo.DBX().Rebind(`INSERT INTO workflow_waits (
		wait_id, task_id, workspace_id, session_id, session_incarnation_id, workflow_id, step_id, entry_id,
		owner_epoch, candidate_ref, kind, source_ref, source_label, source_generation, source_cursor,
		operation_id, payload_digest, yield_turn_id, state, deadline, next_attempt_at, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		waitID, task.ID, task.WorkspaceID, session.ID, session.QueueIncarnationID,
		task.WorkflowID, task.WorkflowStepID, 1, 1, waitID, kind, "src-"+waitID, "Wait "+waitID,
		"generation-"+waitID, "cursor", "op-"+waitID, "digest-"+waitID, "turn-active",
		models.WorkflowWaitStateWaiting, deadline.UTC(), nextAttempt.UTC(), createdAt.UTC(), createdAt.UTC())
	require.NoError(t, err)
}
