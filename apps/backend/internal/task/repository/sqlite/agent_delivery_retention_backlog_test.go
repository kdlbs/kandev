package sqlite

import (
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

// seedBacklogStream projects one stream at projectedAt, so the count and
// cleanup see the same projection age.
func seedBacklogStream(t *testing.T, repo *Repository, name string, count int, projectedAt time.Time) {
	t.Helper()
	repo.clockNow = func() time.Time { return projectedAt }
	sessionID := "backlog-session-" + name
	incarnationID := "backlog-incarnation-" + name
	seedAgentDeliveryTestSession(t, repo, sessionID, incarnationID)
	seedRetentionStreamEvents(t, repo, sessionID, incarnationID, "backlog-"+name, count, projectedAt)
}

// @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.2
// @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.6
func TestCountExpiredAgentDeliveryPositions(t *testing.T) {
	for _, engine := range []string{"SQLite", "Postgres"} {
		t.Run(engine, func(t *testing.T) {
			repo := newRetentionTestRepo(t, engine)
			base := time.Date(2025, 4, 5, 6, 7, 8, 0, time.UTC)
			options := models.AgentDeliveryRetentionBatchOptions{
				ReplayAge: 24 * time.Hour, ReplayEvents: 3, PayloadGrace: time.Hour,
			}

			// Fully retired before the first count, so it contributes nothing.
			seedBacklogStream(t, repo, "retired", 2, base)
			repo.clockNow = func() time.Time { return base.Add(26 * time.Hour) }
			drainRetentionExpiry(t, repo, options)

			// Expired by age: projected more than 24 hours before the count.
			seedBacklogStream(t, repo, "by-age", 4, base)
			// Expired by newer events: positions 1-3 of 6 are older than the replay window.
			seedBacklogStream(t, repo, "by-events", 6, base.Add(20*time.Hour))
			// Recent only: nothing falls outside the replay window yet.
			seedBacklogStream(t, repo, "recent", 2, base.Add(20*time.Hour))
			// Blocked at the next position: cleanup cannot advance past an unprojected row.
			seedBacklogStream(t, repo, "blocked", 6, base.Add(20*time.Hour))
			_, err := repo.db.Exec(repo.db.Rebind(
				`UPDATE agent_delivery_inbox SET projected_at=NULL WHERE stream_id=? AND sequence=1`),
				"backlog-blocked")
			require.NoError(t, err)
			repo.clockNow = func() time.Time { return base.Add(26 * time.Hour) }

			before, err := repo.CountExpiredAgentDeliveryPositions(t.Context(), options)
			require.NoError(t, err)
			require.Equal(t, int64(4+3), before)

			query, args := agentDeliveryBacklogQuery(repo.nowUTC().Add(-options.ReplayAge), options.ReplayEvents)
			if engine == "SQLite" {
				plan := retentionSQLiteExplain(t, repo, query, args)
				require.NotContains(t, plan, "SCAN i")
				require.NotContains(t, plan, "SCAN agent_delivery_inbox")
			}

			total := drainRetentionExpiry(t, repo, options)
			require.Equal(t, before, int64(total.EventRowsRetired), "cleanup must process exactly the counted positions")
			require.Equal(t, int64(3), retentionCheckpoint(t, repo, "backlog-by-events"))

			after, err := repo.CountExpiredAgentDeliveryPositions(t.Context(), options)
			require.NoError(t, err)
			require.Zero(t, after)
		})
	}
}
