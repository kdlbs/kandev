package sqlite

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

const retentionScanBenchmarkEnv = "KANDEV_RETENTION_SCAN_BENCHMARK"

func TestRetentionScanProgress(t *testing.T) {
	benchmark := os.Getenv(retentionScanBenchmarkEnv) == "1"
	protectedStreams, eligiblePerScan, batchLimit, samples := 24, 4, 8, 1
	if benchmark {
		protectedStreams, eligiblePerScan, batchLimit, samples = 4000, 16, 200, 10
	}

	var batchDurations []time.Duration
	var totalDurations []time.Duration
	var foregroundWriterDurations []time.Duration
	for sample := 0; sample < samples; sample++ {
		repo := newRetentionTestRepo(t, "SQLite")
		fixture := seedRetentionScanFixture(t, repo, protectedStreams, eligiblePerScan)
		if sample == 0 {
			captureRetentionScanPlans(t, repo, fixture, batchLimit)
		}

		before := readDiscoveryVector(t, repo)
		repo.agentDeliveryRetentionFailpoint = func(point string) error {
			if point == "after_progress" {
				time.Sleep(2 * agentDeliveryRetentionWorkTimeout)
			}
			return nil
		}
		_, err := repo.RunAgentDeliveryRetentionBatch(t.Context(), models.AgentDeliveryRetentionBatchOptions{
			MaxCandidates: batchLimit,
			WorkTimeout:   agentDeliveryRetentionWorkTimeout,
		})
		repo.agentDeliveryRetentionFailpoint = nil
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("interrupted retention batch error = %v, want deadline exceeded", err)
		}
		if after := readDiscoveryVector(t, repo); after != before {
			t.Fatalf("interrupted batch committed discovery progress: %+v -> %+v", before, after)
		}

		reopened := NewWithInitializedDB(repo.db, repo.ro, repo.log)
		reopened.clockNow = repo.clockNow
		t.Cleanup(func() {
			if err := reopened.Close(); err != nil {
				t.Error(err)
			}
		})
		if after := readDiscoveryVector(t, reopened); after != before {
			t.Fatalf("reopened database changed rolled-back progress: %+v -> %+v", before, after)
		}

		writerCtx, stopWriter := context.WithCancel(t.Context())
		writerDurations := make(chan time.Duration, 512)
		writerErrors := make(chan error, 1)
		writerDone := make(chan struct{})
		go retentionScanForegroundWriter(writerCtx, reopened, writerDurations, writerErrors, writerDone)
		start := time.Now()
		drainRetentionScanFixture(t, reopened, fixture, batchLimit, &batchDurations)
		totalDurations = append(totalDurations, time.Since(start))
		stopWriter()
		<-writerDone
		select {
		case err := <-writerErrors:
			t.Fatalf("foreground retention-state writer failed: %v", err)
		default:
		}
		close(writerDurations)
		for duration := range writerDurations {
			foregroundWriterDurations = append(foregroundWriterDurations, duration)
		}
		assertRetentionScanFixtureDrained(t, reopened, fixture)
	}

	if benchmark {
		t.Logf("retention scan matched runs=%d protected_streams_per_scan=%d eligible_rows_per_scan=%d batch_limit=%d total_p50=%s total_p95=%s batch_p50=%s batch_p95=%s foreground_writer_samples=%d foreground_writer_p50=%s foreground_writer_p95=%s",
			samples, protectedStreams, eligiblePerScan, batchLimit,
			retentionDurationPercentile(totalDurations, 50), retentionDurationPercentile(totalDurations, 95),
			retentionDurationPercentile(batchDurations, 50), retentionDurationPercentile(batchDurations, 95),
			len(foregroundWriterDurations), retentionDurationPercentile(foregroundWriterDurations, 50),
			retentionDurationPercentile(foregroundWriterDurations, 95))
	} else {
		t.Logf("retention scan fixture protected_streams_per_scan=%d eligible_rows_per_scan=%d batch_limit=%d total=%s batch_p50=%s batch_p95=%s foreground_writer_samples=%d foreground_writer_p95=%s",
			protectedStreams, eligiblePerScan, batchLimit, totalDurations[0],
			retentionDurationPercentile(batchDurations, 50), retentionDurationPercentile(batchDurations, 95),
			len(foregroundWriterDurations), retentionDurationPercentile(foregroundWriterDurations, 95))
	}
}

func captureRetentionScanPlans(t *testing.T, repo *Repository, fixture retentionScanFixture, limit int) {
	t.Helper()
	queries := map[string]struct {
		query string
		args  []any
	}{
		"compaction-discovery": func() struct {
			query string
			args  []any
		} {
			query, args := agentDeliveryCompactionCandidateQuery(
				agentDeliveryRetentionProgress{}, limit, fixture.now.Add(-agentDeliveryRetentionPayloadGrace),
			)
			return struct {
				query string
				args  []any
			}{query, args}
		}(),
		"receipt-discovery": func() struct {
			query string
			args  []any
		} {
			query, args := agentDeliveryReceiptFrontierQuery(
				"", limit, fixture.now.Add(-agentDeliveryRetentionCompactMaxAge), agentDeliveryRetentionCompactEventLimit,
			)
			return struct {
				query string
				args  []any
			}{query, args}
		}(),
		"selected-candidate-proof": func() struct {
			query string
			args  []any
		} {
			selected := make([]agentDeliveryRetentionCandidate, min(limit, fixture.protectedStreams))
			for index := range selected {
				selected[index].event = models.AgentDeliveryEvent{
					StreamID: retentionScanStreamID("a-protected-compaction-", index), Sequence: 1,
				}
			}
			query, args := agentDeliverySelectedCandidateQuery(selected, agentDeliveryRetentionPayloadByteLimit, fixture.now.Add(-agentDeliveryRetentionPayloadGrace))
			return struct {
				query string
				args  []any
			}{query, args}
		}(),
	}

	for name, input := range queries {
		plan := retentionSQLiteExplain(t, repo, input.query, input.args)
		t.Logf("%s EXPLAIN QUERY PLAN:\n%s", name, plan)
		_, visited, available := retentionSQLiteVisitedRows(t, repo, input.query, input.args)
		if available {
			t.Logf("%s SQLite scanstatus rows_visited=%d", name, visited)
		} else {
			t.Logf("%s SQLite scanstatus unavailable", name)
		}
		switch name {
		case "compaction-discovery":
			if !strings.Contains(plan, "idx_agent_delivery_inbox_retention_eligible") {
				t.Fatalf("compaction discovery did not use its ordered partial index: %s", plan)
			}
		case "receipt-discovery":
			if !strings.Contains(plan, "sqlite_autoindex_agent_delivery_cursors_1") || !strings.Contains(plan, "(stream_id=? AND sequence=?)") {
				t.Fatalf("receipt discovery did not page checkpoints with exact inbox lookups: %s", plan)
			}
		case "selected-candidate-proof":
			if !strings.Contains(plan, "sqlite_autoindex_agent_delivery_inbox_1") {
				t.Fatalf("selected-candidate proof did not use the bounded inbox primary-key lookup: %s", plan)
			}
		}
	}
}

func retentionScanForegroundWriter(ctx context.Context, repo *Repository, durations chan<- time.Duration, writerErrors chan<- error, done chan<- struct{}) {
	defer close(done)
	for {
		start := time.Now()
		_, err := repo.db.ExecContext(ctx, `UPDATE agent_delivery_retention_state SET updated_at = updated_at WHERE id = 1`)
		if err != nil {
			if ctx.Err() == nil {
				select {
				case writerErrors <- err:
				default:
				}
			}
			return
		}
		select {
		case durations <- time.Since(start):
		default:
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Millisecond):
		}
	}
}

func drainRetentionScanFixture(t *testing.T, repo *Repository, fixture retentionScanFixture, limit int, durations *[]time.Duration) {
	t.Helper()
	maxBatches := fixture.protectedStreams*4/limit + 48
	wrapBoundaries := 0
	for batch := 0; batch < maxBatches; batch++ {
		start := time.Now()
		result, err := repo.RunAgentDeliveryRetentionBatch(t.Context(), models.AgentDeliveryRetentionBatchOptions{MaxCandidates: limit})
		*durations = append(*durations, time.Since(start))
		if err != nil {
			t.Fatalf("retention batch %d after reopen: %v", batch, err)
		}
		if !result.DiscoveryAdvanced && result.EventPayloadsPruned == 0 && result.EventRowsRetired == 0 {
			wrapBoundaries++
		}
		if !retentionScanFixtureHasEligibleWork(t, repo) {
			t.Logf("retention scan drained after batches=%d wrap_boundaries=%d", batch+1, wrapBoundaries)
			return
		}
	}
	t.Fatalf("retention discovery did not reach eligible rows within %d batches", maxBatches)
}

func retentionScanFixtureHasEligibleWork(t *testing.T, repo *Repository) bool {
	t.Helper()
	var eligibleCompaction, eligibleReceipts int
	if err := repo.db.QueryRowxContext(t.Context(), `SELECT COUNT(*) FROM agent_delivery_inbox
		WHERE stream_id >= 'z-eligible-compaction-' AND stream_id < 'z-eligible-compaction-~'
		AND payload_pruned_at IS NULL`).Scan(&eligibleCompaction); err != nil {
		t.Fatal(err)
	}
	if err := repo.db.QueryRowxContext(t.Context(), `SELECT COUNT(*) FROM agent_delivery_inbox
		WHERE stream_id >= 'y-eligible-receipt-' AND stream_id < 'y-eligible-receipt-~'`).Scan(&eligibleReceipts); err != nil {
		t.Fatal(err)
	}
	return eligibleCompaction > 0 || eligibleReceipts > 0
}

func assertRetentionScanFixtureDrained(t *testing.T, repo *Repository, fixture retentionScanFixture) {
	t.Helper()
	var protectedPayloads, protectedPayloadBytes, eligibleUnpruned, eligibleReceipts int
	if err := repo.db.QueryRowxContext(t.Context(), `SELECT COUNT(*), COALESCE(SUM(LENGTH(payload)), 0) FROM agent_delivery_inbox
		WHERE stream_id LIKE 'a-protected-compaction-%' AND payload_pruned_at IS NULL AND LENGTH(payload) > 0`).Scan(&protectedPayloads, &protectedPayloadBytes); err != nil {
		t.Fatal(err)
	}
	if err := repo.db.QueryRowxContext(t.Context(), `SELECT COUNT(*) FROM agent_delivery_inbox
		WHERE stream_id LIKE 'z-eligible-compaction-%' AND payload_pruned_at IS NULL`).Scan(&eligibleUnpruned); err != nil {
		t.Fatal(err)
	}
	if err := repo.db.QueryRowxContext(t.Context(), `SELECT COUNT(*) FROM agent_delivery_inbox
		WHERE stream_id LIKE 'y-eligible-receipt-%'`).Scan(&eligibleReceipts); err != nil {
		t.Fatal(err)
	}
	var protectedReceipts int
	if err := repo.db.QueryRowxContext(t.Context(), `SELECT COUNT(*) FROM agent_delivery_inbox
		WHERE stream_id LIKE 'b-protected-receipt-%'`).Scan(&protectedReceipts); err != nil {
		t.Fatal(err)
	}
	wantProtectedBytes := fixture.protectedStreams * len(fixture.compactionPayload)
	if protectedPayloads != fixture.protectedStreams || protectedPayloadBytes != wantProtectedBytes ||
		eligibleUnpruned != 0 || eligibleReceipts != 0 || protectedReceipts != fixture.protectedStreams {
		t.Fatalf("retention drain lost eligibility or protected rows: protected_payloads=%d protected_bytes=%d eligible_unpruned=%d eligible_receipts=%d protected_receipts=%d want protected=%d bytes=%d eligible=%d",
			protectedPayloads, protectedPayloadBytes, eligibleUnpruned, eligibleReceipts, protectedReceipts,
			fixture.protectedStreams, wantProtectedBytes, fixture.eligiblePerScan)
	}
}

func retentionScanStreamID(prefix string, index int) string {
	return fmt.Sprintf("%s%05d", prefix, index)
}

func retentionDurationPercentile(durations []time.Duration, percentile int) time.Duration {
	if len(durations) == 0 {
		return 0
	}
	ordered := append([]time.Duration(nil), durations...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i] < ordered[j] })
	index := (percentile*len(ordered) + 99) / 100
	index = min(max(index, 1), len(ordered)) - 1
	return ordered[index]
}
