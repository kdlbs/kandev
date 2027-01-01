package sqlite

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// @covers AC-PLATFORM-DELIVERY-RETENTION-005.1
// @covers AC-PLATFORM-DELIVERY-RETENTION-005.5
func TestReceiptDiscoveryStopsAtLimitWithStatistics(t *testing.T) {
	repo := newRetentionTestRepo(t, "SQLite")
	ageCutoff := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	seedReceiptDiscoveryRows(t, repo, ageCutoff)
	_, err := repo.db.Exec("ANALYZE")
	require.NoError(t, err)

	query, args := agentDeliveryReceiptFrontierQuery("stream-0002", agentDeliveryReceiptVisitPage, ageCutoff, agentDeliveryRetentionCompactEventLimit)
	plan := retentionSQLiteExplain(t, repo, query, args)
	require.Contains(t, plan, "(stream_id>?)", "discovery must seek past earlier checkpoints")
	require.Contains(t, plan, "(stream_id=? AND sequence=?)", "discovery must read one receipt per checkpoint")
	require.NotContains(t, plan, "USE TEMP B-TREE")
	query, args = agentDeliveryReceiptRangeQuery(agentDeliveryReceiptFrontier{
		StreamID: "stream-0003", ProjectedSequence: 20, RetiredSequence: 2,
	}, 200)
	plan = retentionSQLiteExplain(t, repo, query, args)
	require.Contains(t, plan, "(stream_id=? AND sequence>? AND sequence<?)")
	require.NotContains(t, plan, "USE TEMP B-TREE")

	const limit = 97
	tx, err := repo.db.BeginTxx(t.Context(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	next := make(map[string]int64)
	var progress agentDeliveryRetentionProgress
	for {
		page, visit, err := repo.selectAgentDeliveryReceiptCandidates(
			t.Context(), tx, progress, limit, ageCutoff, agentDeliveryRetentionCompactEventLimit,
		)
		require.NoError(t, err)
		require.LessOrEqual(t, len(page), limit)
		for _, candidate := range page {
			require.Greater(t, candidate.event.StreamID, progress.lastStreamID)
			if next[candidate.event.StreamID] == 0 {
				next[candidate.event.StreamID] = candidate.event.Sequence
				require.LessOrEqual(t, candidate.event.Sequence, int64(3), "a run must start after the checkpoint")
			}
			require.Equal(t, next[candidate.event.StreamID], candidate.event.Sequence)
			require.LessOrEqual(t, candidate.event.Sequence, int64(15), "a recent receipt must stay")
			next[candidate.event.StreamID]++
		}
		if visit.streamID == "" {
			break
		}
		progress.lastStreamID = visit.streamID
	}
	require.Len(t, next, 300, "one sweep must reach every stream")
}

// seedReceiptDiscoveryRows creates 300 streams of 20 compacted receipts. The
// first 15 have expired, and every third stream has already retired two.
func seedReceiptDiscoveryRows(t *testing.T, repo *Repository, ageCutoff time.Time) {
	t.Helper()
	expired, recent := ageCutoff.Add(-time.Hour), ageCutoff.Add(time.Hour)
	_, err := repo.db.Exec(`WITH RECURSIVE n(value) AS (
		SELECT 1 UNION ALL SELECT value + 1 FROM n WHERE value < 300
	) INSERT INTO agent_delivery_cursors
		(stream_id, session_id, incarnation_id, harness_generation, received_sequence, projected_sequence, retired_sequence, remote_high_water, updated_at)
	SELECT printf('stream-%04d', value), 'session', 'incarnation', 1, 20, 20,
		CASE WHEN value % 3 = 0 THEN 2 ELSE 0 END, 20, ? FROM n`, expired)
	require.NoError(t, err)
	_, err = repo.db.Exec(`WITH RECURSIVE n(value) AS (
		SELECT 1 UNION ALL SELECT value + 1 FROM n WHERE value < 20
	) INSERT INTO agent_delivery_inbox
		(stream_id, sequence, session_id, incarnation_id, harness_generation, submission_id, event_type, payload, terminal, received_at, projected_at, payload_pruned_at, payload_bytes, content_hash, hash_version)
	SELECT c.stream_id, n.value, c.session_id, c.incarnation_id, 1, '', 'message_chunk', X'', 0,
		?, CASE WHEN n.value <= 15 THEN ? ELSE ? END, ?, 1, 'hash', ?
	FROM agent_delivery_cursors c, n`, expired, expired, recent, recent, agentDeliveryPayloadHashVersion)
	require.NoError(t, err)
}
