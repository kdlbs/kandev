package sqlite

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type receiptDiscoveryKey struct {
	streamID string
	sequence int64
}

// @covers AC-PLATFORM-DELIVERY-RETENTION-005.1
// @covers AC-PLATFORM-DELIVERY-RETENTION-005.5
func TestReceiptDiscoveryStopsAtLimitWithStatistics(t *testing.T) {
	repo := newRetentionTestRepo(t, "SQLite")
	ageCutoff := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	seedReceiptDiscoveryRows(t, repo, ageCutoff)
	_, err := repo.db.Exec("ANALYZE")
	require.NoError(t, err)

	const limit = 97
	driver := repo.db.DriverName()
	for _, start := range []receiptDiscoveryKey{{}, {streamID: "stream-0002", sequence: 5}} {
		query, args := agentDeliveryReceiptCandidateQuery(
			driver, start.streamID, start.sequence, limit, ageCutoff, agentDeliveryRetentionCompactEventLimit,
		)
		plan := retentionSQLiteExplain(t, repo, query, args)
		require.Contains(t, plan, "idx_agent_delivery_inbox_retention_receipts")
		require.NotContains(t, plan, "USE TEMP B-TREE", "discovery from %+v must not sort", start)
		if start.streamID != "" {
			require.Contains(t, plan, "(stream_id>?)", "discovery must seek past earlier cursors")
		}
	}

	var last receiptDiscoveryKey
	total := 0
	for {
		page := readReceiptDiscoveryPage(t, repo, driver, last, limit, ageCutoff)
		// The portable PostgreSQL form also runs on SQLite, so it serves as the reference.
		require.Equal(t, readReceiptDiscoveryPage(t, repo, "pgx", last, limit, ageCutoff), page)
		if len(page) == 0 {
			break
		}
		total += len(page)
		last = page[len(page)-1]
	}
	// 300 streams with 15 expired receipts, minus 2 already retired in 100 streams.
	require.Equal(t, 4300, total)
}

func readReceiptDiscoveryPage(
	t *testing.T, repo *Repository, driver string, last receiptDiscoveryKey, limit int, ageCutoff time.Time,
) []receiptDiscoveryKey {
	t.Helper()
	query, args := agentDeliveryReceiptCandidateQuery(
		driver, last.streamID, last.sequence, limit, ageCutoff, agentDeliveryRetentionCompactEventLimit,
	)
	tx, err := repo.db.BeginTxx(t.Context(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	candidates, err := repo.scanAgentDeliveryDiscoveryCandidates(t.Context(), tx, query, args)
	require.NoError(t, err)
	keys := make([]receiptDiscoveryKey, 0, len(candidates))
	for _, candidate := range candidates {
		keys = append(keys, receiptDiscoveryKey{candidate.event.StreamID, candidate.event.Sequence})
	}
	return keys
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
