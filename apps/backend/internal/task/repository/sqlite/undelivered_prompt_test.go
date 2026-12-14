package sqlite

import (
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

// @covers AC-PLATFORM-UNDELIVERED-PROMPT-001.1
func TestFailUnsentAgentDeliverySubmissionAcceptsSameReceiptOnly(t *testing.T) {
	for _, engine := range []string{"SQLite", "Postgres"} {
		t.Run(engine, func(t *testing.T) {
			repo := newRetentionTestRepo(t, engine)
			ctx := t.Context()
			require.NoError(t, repo.CreateTask(ctx, &models.Task{
				ID: "task", WorkspaceID: retentionTestWorkspaceID(t, repo), Title: "Unsent prompt",
			}))
			require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
				ID: "session", TaskID: "task", QueueIncarnationID: "incarnation",
			}))
			row := &models.AgentDeliverySubmission{
				ID: "prompt:unsent", SessionID: "session", IncarnationID: "incarnation",
				HarnessGeneration: 1, OwnerGeneration: 1, DispatchAttemptID: "attempt",
				PayloadHash: "hash", Payload: []byte("prompt"), State: models.DeliverySubmissionDispatching,
			}
			created, err := repo.PrepareAgentDeliverySubmission(ctx, row)
			require.NoError(t, err)
			require.True(t, created)

			settledAt := time.Now().UTC().Add(-time.Minute).Truncate(time.Millisecond)
			changed, err := repo.FailUnsentAgentDeliverySubmission(ctx, row, settledAt)
			require.NoError(t, err)
			require.True(t, changed)
			stored, err := repo.GetAgentDeliverySubmission(ctx, row.ID)
			require.NoError(t, err)
			require.Equal(t, models.DeliverySubmissionFailed, stored.State)
			require.Equal(t, "failed", stored.Outcome)
			require.NotNil(t, stored.FullySettledAt)

			changed, err = repo.FailUnsentAgentDeliverySubmission(ctx, row, settledAt.Add(time.Minute))
			require.NoError(t, err)
			require.True(t, changed, "the same non-delivery receipt is idempotent")
			repeated, err := repo.GetAgentDeliverySubmission(ctx, row.ID)
			require.NoError(t, err)
			require.Equal(t, stored.FullySettledAt, repeated.FullySettledAt,
				"repeat settlement cannot replace the first receipt timestamp")

			conflictingOwner := *row
			conflictingOwner.OwnerGeneration++
			changed, err = repo.FailUnsentAgentDeliverySubmission(ctx, &conflictingOwner, settledAt)
			require.NoError(t, err)
			require.False(t, changed, "a conflicting owner cannot settle the reservation")

			terminal := &models.AgentDeliverySubmission{
				ID: "prompt:terminal", SessionID: "session", IncarnationID: "incarnation",
				HarnessGeneration: 1, OwnerGeneration: 1, DispatchAttemptID: "terminal",
				PayloadHash: "terminal-hash", Payload: []byte("prompt"), State: models.DeliverySubmissionDispatching,
			}
			created, err = repo.PrepareAgentDeliverySubmission(ctx, terminal)
			require.NoError(t, err)
			require.True(t, created)
			transitioned, err := repo.TransitionAgentDeliverySubmission(
				ctx, terminal.ID, models.DeliverySubmissionDispatching,
				models.DeliverySubmissionCompleted, "completed", settledAt,
			)
			require.NoError(t, err)
			require.True(t, transitioned)
			changed, err = repo.FailUnsentAgentDeliverySubmission(ctx, terminal, settledAt)
			require.NoError(t, err)
			require.False(t, changed, "a terminal outcome cannot be replaced by non-delivery")
		})
	}
}
