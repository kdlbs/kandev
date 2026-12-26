package lifecycle

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

func checkOrderedHistory(t *testing.T) {
	for _, variant := range []string{"valid", "wrong stream", "overlap", "open", "extra resume"} {
		t.Run(variant, func(t *testing.T) {
			f := newSettledHistoricalFixture(t)
			now := time.Now().UTC()
			start := now.Add(-4 * time.Hour)
			insertSettledHistorySubmission(t, f, "old", models.DeliverySubmissionInterruptedUnknown, start)
			insertSettledHistorySubmission(t, f, "other", models.DeliverySubmissionInterruptedUnknown, start)
			resume := now.Add(-time.Hour)
			insertSettledHistoryResolution(t, f, "other-resume", "other", 2, f.incarnationID, "resume", "", &resume)
			reconnect := now.Add(-2 * time.Hour)
			created := resume.Add(-time.Minute)
			if variant == "overlap" {
				created = reconnect
			}
			stream := f.streamID
			if variant == "wrong stream" {
				stream = "different"
			}
			insertSettledHistoryResolution(t, f, "resume", "old", 2, f.incarnationID, "resume", "agent_delivery", &resume)
			insertSettledHistoryResolution(t, f, "connect", "old", 2, f.incarnationID, "durable_delivery_reconnected", "agent_delivery", &reconnect)
			_, err := f.repo.DB().Exec("UPDATE session_recovery_blocks SET created_at=?, delivery_stream_id=?, reason='unresolved_durable_work' WHERE id='resume'", created, stream)
			require.NoError(t, err)
			_, err = f.repo.DB().Exec("UPDATE session_recovery_blocks SET created_at=?, delivery_stream_id=? WHERE id='connect'", start, f.streamID)
			require.NoError(t, err)
			if variant == "open" {
				_, err = f.repo.DB().Exec("UPDATE session_recovery_blocks SET state='open', resolved_at=NULL WHERE id='resume'")
				require.NoError(t, err)
			}
			if variant == "extra resume" {
				insertSettledHistoryResolution(t, f, "extra", "old", 2, f.incarnationID, "resume", "agent_delivery", &resume)
			}
			ctx := context.Background()
			old, err := f.repo.GetAgentDeliverySubmission(ctx, "old")
			require.NoError(t, err)
			other, err := f.repo.GetAgentDeliverySubmission(ctx, "other")
			require.NoError(t, err)
			remaining, err := f.repo.FilterResolvedLiveHistoricalAgentDeliverySubmissions(ctx, f.sessionID, []*models.AgentDeliverySubmission{old, other})
			require.NoError(t, err)
			ordinary, err := f.repo.FilterResolvedHistoricalAgentDeliverySubmissions(ctx, f.sessionID, []*models.AgentDeliverySubmission{old, other})
			require.NoError(t, err)
			require.Equal(t, []*models.AgentDeliverySubmission{old}, ordinary)
			if variant == "valid" {
				require.Empty(t, remaining)
			} else {
				require.Equal(t, []*models.AgentDeliverySubmission{old}, remaining)
			}
			for range 2 {
				mgr := f.manager(t)
				require.Equal(t, variant == "valid", f.attempt(t, mgr))
				require.Zero(t, f.prompts.Load())
				if variant != "valid" {
					break
				}
				require.NoError(t, mgr.recoveryGuard.CheckLaunchAllowed(f.sessionID))
				cursor, err := f.repo.GetAgentDeliveryCursor(ctx, f.streamID)
				require.NoError(t, err)
				require.EqualValues(t, 1, cursor.ProjectedSequence)
				unchanged, err := f.repo.GetAgentDeliverySubmission(ctx, "old")
				require.NoError(t, err)
				require.Equal(t, old, unchanged)
			}
		})
	}
}
