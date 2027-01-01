package sqlite

import (
	"context"
	"fmt"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

// agentDeliveryBacklogBudget bounds the progress count. The count runs beside
// cleanup passes, so it must stay far shorter than a pass budget.
const agentDeliveryBacklogBudget = 250 * time.Millisecond

// CountExpiredAgentDeliveryPositions returns how many expired positions
// delivery retention still has to process. It uses the same due rule as the
// receipt frontier and the same expiry rule as cleanup, so a count that falls
// to zero means cleanup has nothing left in the replay window. It reads the
// cursors and the inbox primary key and never scans the inbox.
func (r *Repository) CountExpiredAgentDeliveryPositions(ctx context.Context, options models.AgentDeliveryRetentionBatchOptions) (int64, error) {
	options = normalizeAgentDeliveryRetentionOptions(options)
	ctx, cancel := context.WithTimeout(ctx, agentDeliveryBacklogBudget)
	defer cancel()
	query, args := agentDeliveryBacklogQuery(r.nowUTC().Add(-options.ReplayAge), options.ReplayEvents)
	var count int64
	if err := r.ro.GetContext(ctx, &count, r.ro.Rebind(query), args...); err != nil {
		return 0, fmt.Errorf("count expired agent delivery positions: %w", err)
	}
	return count, nil
}

// agentDeliveryBacklogQuery sums, for each stream whose next position is due,
// the distance from its checkpoint to the last expired position. The last
// expired position is the newest row in the replay window that is older than
// the age cutoff, or the window floor when there is none. The newest-row
// subquery walks the inbox from the top of the window and stops at the first
// match. The expression uses COALESCE, not MAX, because PostgreSQL has no
// scalar MAX.
func agentDeliveryBacklogQuery(ageCutoff time.Time, replayEvents int) (string, []any) {
	return `SELECT CAST(COALESCE(SUM(s.last_expired - s.retired_sequence), 0) AS BIGINT)
	 FROM (
	  SELECT c.retired_sequence,
	   COALESCE((SELECT i.sequence FROM agent_delivery_inbox i
	     WHERE i.stream_id = c.stream_id AND i.sequence > c.projected_sequence - ?
	      AND i.sequence <= c.projected_sequence AND i.projected_at <= ?
	     ORDER BY i.sequence DESC LIMIT 1), c.projected_sequence - ?) AS last_expired
	  FROM agent_delivery_cursors c
	  WHERE c.projected_sequence > c.retired_sequence
	   AND EXISTS (SELECT 1 FROM agent_delivery_inbox i
	     WHERE i.stream_id = c.stream_id AND i.sequence = c.retired_sequence + 1
	      AND i.projected_at IS NOT NULL AND i.session_id = c.session_id
	      AND i.incarnation_id = c.incarnation_id AND i.harness_generation = c.harness_generation
	      AND (i.projected_at <= ? OR i.sequence <= c.projected_sequence - ?))
	 ) s`, []any{replayEvents, ageCutoff, replayEvents, ageCutoff, replayEvents}
}
