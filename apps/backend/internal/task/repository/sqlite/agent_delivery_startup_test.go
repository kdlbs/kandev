package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestDeliveryStartupCandidates(t *testing.T) {
	for _, engine := range []string{"SQLite", "Postgres"} {
		t.Run(engine, func(t *testing.T) {
			repo := newRetentionTestRepo(t, engine)
			ctx := context.Background()
			const suffix = "startup"
			const sub = "submission-startup"
			seedDeliverySettlement(t, repo, ctx, suffix, sub)
			event := terminalDeliveryEvent(suffix, sub, "stream-startup", 1, "complete")
			projectDeliveryEvent(t, repo, ctx, event)
			check := func(count int) {
				t.Helper()
				effects, err := repo.ListStartupAgentDeliverySettlements(ctx, nil)
				require.NoError(t, err)
				require.Len(t, effects, count)
			}
			check(1)
			settled, err := repo.SettleAgentDeliveryTerminal(ctx, event.StreamID, 1, models.DeliverySubmissionCompleted, time.Now())
			require.NoError(t, err)
			require.True(t, settled)
			check(0)
			scoped, err := repo.ListPendingAgentDeliverySettlements(ctx, event.SessionID)
			require.NoError(t, err)
			require.Len(t, scoped, 1)
			stale := event
			stale.HarnessGeneration++
			putRetentionWorkflowOutcome(t, repo, stale, "not_required", "turn-startup")
			check(0)

			recovery := models.AgentDeliveryRecovery{SessionID: event.SessionID, IncarnationID: event.IncarnationID,
				SubmissionID: sub, StreamID: event.StreamID, HarnessGeneration: 1, Phase: models.AgentDeliveryRecoveryUncertain, Revision: 1}
			require.NoError(t, repo.SetSessionMetadataKey(ctx, event.SessionID, models.SessionMetaKeyAgentDeliveryRecovery, recovery))
			check(1)
			changed, err := repo.ClearAgentDeliveryRecovery(ctx, event.SessionID, event.IncarnationID, sub, 1)
			require.NoError(t, err)
			require.True(t, changed)
			check(0)
			for _, state := range []string{models.RecoveryBlockOpen, models.RecoveryBlockResolved} {
				_, err = repo.db.ExecContext(ctx, repo.db.Rebind(`
					UPDATE session_recovery_blocks SET state = ?, authorized_action = ?
					WHERE delivery_submission_id = ?`), state, models.RecoveryBlockActionTaskArchived, sub)
				require.NoError(t, err)
				check(1)
				settled, err = repo.SettleAgentDeliveryTerminal(ctx, event.StreamID, 1, models.DeliverySubmissionCompleted, time.Now())
				require.NoError(t, err)
				require.True(t, settled)
				check(0)
			}
			later := terminalDeliveryEvent(suffix, sub, event.StreamID, 2, "complete")
			projectDeliveryEvent(t, repo, ctx, later)
			effects, err := repo.ListStartupAgentDeliverySettlements(ctx, nil)
			require.NoError(t, err)
			require.Len(t, effects, 2)
			require.Equal(t, int64(1), effects[0].Sequence)
			require.Equal(t, int64(2), effects[1].Sequence)
			// A superseded terminal can retire without consulting an old notice.
			require.NoError(t, repo.SetSessionMetadataKey(ctx, event.SessionID, models.SessionMetaKeyAgentDeliveryRecovery, "invalid legacy notice"))
			check(2)
			settled, err = repo.SettleAgentDeliveryTerminal(ctx, event.StreamID, 1, models.DeliverySubmissionCompleted, time.Now())
			require.NoError(t, err)
			require.False(t, settled)
			check(1)
		})
	}
}
