package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

const (
	retentionContentionStreams           = 6
	retentionContentionReceiptsPerStream = 1500
	retentionContentionLaterEvents       = 3
	retentionContentionForegroundWrites  = 2500
	retentionContentionBatches           = 70
	retentionContentionCandidatePage     = 200
	retentionContentionLaterStreamID     = "zz-retention-contention-later"
	retentionContentionForegroundStream  = "retention-contention-foreground"
	retentionContentionPace              = time.Millisecond
)

// BenchmarkTaskRetentionContention measures the sweep against the plan's fixed
// 9,000-protected-row workload with a later eligible page and 2,500 paced
// foreground cursor advances, task moves and read-cursor writes. Foreground
// connection acquisition and SQL execution are timed separately from the sweep.
// Both modes run in one process so the ordinary locked proof path is a paired
// baseline for the protected-page progress-only path.
func BenchmarkTaskRetentionContention(b *testing.B) {
	for _, mode := range []struct {
		name string
		full bool
	}{
		{name: "progress_only"},
		{name: "full_path", full: true},
	} {
		b.Run(mode.name, func(b *testing.B) {
			runRetentionContentionBenchmark(b, mode.full)
		})
	}
}

func runRetentionContentionBenchmark(b *testing.B, forceFullPath bool) {
	repo := newRetentionBenchmarkRepo(b, "SQLite")
	repo.agentDeliveryRetentionForceFullPath = forceFullPath
	session := createRetentionBenchmarkSession(b, repo)
	base := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	repo.clockNow = func() time.Time { return base }
	seedRetentionContentionProtected(b, repo, session, base)
	seedRetentionContentionLater(b, repo, session, base)
	seedRetentionContentionForeground(b, repo, session, base)
	repo.clockNow = func() time.Time { return base.Add(26 * time.Hour) }

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	var sweepTotal, acquireTotal, execTotal time.Duration
	var writes int64
	b.ResetTimer()
	for run := 0; run < b.N; run++ {
		b.StopTimer()
		resetRetentionContentionState(b, repo, base)
		repo.clockNow = func() time.Time { return base }
		seedRetentionContentionLater(b, repo, session, base)
		repo.clockNow = func() time.Time { return base.Add(26 * time.Hour) }
		b.StartTimer()

		metrics, err := runRetentionContentionTrial(ctx, repo, session)
		if err != nil {
			b.Fatal(err)
		}
		b.StopTimer()
		sweepTotal += metrics.sweep
		acquireTotal += metrics.acquire
		execTotal += metrics.exec
		writes += int64(metrics.writes)
		assertRetentionContentionCoverage(b, repo)
		b.StartTimer()
	}
	b.StopTimer()
	perRun := float64(b.N)
	b.ReportMetric(float64(sweepTotal.Microseconds())/perRun/1000, "sweep-ms/op")
	b.ReportMetric(float64(acquireTotal.Microseconds())/perRun/1000, "foreground-acquire-ms/op")
	b.ReportMetric(float64(execTotal.Microseconds())/perRun/1000, "foreground-exec-ms/op")
	b.ReportMetric(
		float64((acquireTotal+execTotal).Microseconds())/perRun/1000,
		"foreground-total-ms/op",
	)
	b.ReportMetric(retentionContentionBatches, "batches/op")
	b.ReportMetric(float64(writes)/perRun, "foreground-writes/op")
	b.ReportMetric(retentionContentionStreams*retentionContentionReceiptsPerStream, "protected-rows")
	b.ReportMetric(retentionContentionLaterEvents, "later-eligible-rows")
}

type retentionContentionMetrics struct {
	sweep   time.Duration
	acquire time.Duration
	exec    time.Duration
	writes  int
}

func runRetentionContentionTrial(
	ctx context.Context,
	repo *Repository,
	session *models.TaskSession,
) (retentionContentionMetrics, error) {
	start := make(chan struct{})
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	var metrics retentionContentionMetrics
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		ticker := time.NewTicker(retentionContentionPace)
		defer ticker.Stop()
		for index := 0; index < retentionContentionForegroundWrites; index++ {
			select {
			case <-ticker.C:
			case <-ctx.Done():
				errs <- ctx.Err()
				return
			}
			acquireStarted := time.Now()
			conn, err := repo.db.Conn(ctx)
			metrics.acquire += time.Since(acquireStarted)
			if err != nil {
				errs <- fmt.Errorf("foreground acquire %d: %w", index, err)
				return
			}
			execStarted := time.Now()
			err = runRetentionContentionForegroundWrite(ctx, conn, index, session)
			metrics.exec += time.Since(execStarted)
			_ = conn.Close()
			if err != nil {
				errs <- fmt.Errorf("foreground write %d: %w", index, err)
				return
			}
			metrics.writes++
		}
	}()
	go func() {
		defer wg.Done()
		<-start
		sweepStarted := time.Now()
		for batch := 0; batch < retentionContentionBatches; batch++ {
			if _, err := repo.RunAgentDeliveryRetentionBatch(ctx, models.AgentDeliveryRetentionBatchOptions{
				MaxCandidates: retentionContentionCandidatePage,
			}); err != nil {
				errs <- fmt.Errorf("retention batch %d: %w", batch, err)
				return
			}
		}
		metrics.sweep = time.Since(sweepStarted)
	}()
	close(start)
	wg.Wait()
	select {
	case err := <-errs:
		return retentionContentionMetrics{}, err
	default:
	}
	return metrics, nil
}

func runRetentionContentionForegroundWrite(
	ctx context.Context,
	conn *sql.Conn,
	index int,
	session *models.TaskSession,
) error {
	var query string
	var args []any
	switch index % 3 {
	case 0:
		query = `UPDATE agent_delivery_cursors
			SET received_sequence = received_sequence + 1
			WHERE stream_id = ?`
		args = []any{retentionContentionForegroundStream}
	case 1:
		step := "retention-contention-step-a"
		position := 0
		if index%2 == 1 {
			step = "retention-contention-step-b"
			position = 1
		}
		query = `UPDATE tasks SET workflow_step_id = ?, position = ? WHERE id = ?`
		args = []any{step, position, session.TaskID}
	default:
		readID := "retention-contention-read-a"
		if index%2 == 1 {
			readID = "retention-contention-read-b"
		}
		query = `UPDATE task_sessions SET last_read_message_id = ? WHERE id = ?`
		args = []any{readID, session.ID}
	}
	_, err := conn.ExecContext(ctx, query, args...)
	return err
}

func seedRetentionContentionProtected(
	b *testing.B,
	repo *Repository,
	session *models.TaskSession,
	base time.Time,
) {
	b.Helper()
	tx, err := repo.db.Beginx()
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	for stream := 0; stream < retentionContentionStreams; stream++ {
		streamID := fmt.Sprintf("retention-contention-protected-%02d", stream)
		if _, err := tx.Exec(repo.db.Rebind(`INSERT INTO agent_delivery_cursors
			(stream_id, session_id, incarnation_id, harness_generation, received_sequence,
			 projected_sequence, retired_sequence, remote_high_water, updated_at)
			VALUES (?, ?, ?, 1, ?, ?, 0, ?, ?)`),
			streamID, session.ID, session.QueueIncarnationID,
			retentionContentionReceiptsPerStream, retentionContentionReceiptsPerStream,
			retentionContentionReceiptsPerStream, base); err != nil {
			b.Fatal(err)
		}
		if _, err := tx.Exec(repo.db.Rebind(`WITH RECURSIVE sequences(n) AS (
			SELECT 1 UNION ALL SELECT n+1 FROM sequences WHERE n < ?
		) INSERT INTO agent_delivery_inbox
			(stream_id, sequence, session_id, incarnation_id, harness_generation, submission_id,
			 event_type, payload, terminal, received_at, projected_at, payload_pruned_at,
			 content_hash, hash_version, payload_bytes)
			SELECT ?, n, ?, ?, 1, '', 'message_chunk', ?, 0, ?, ?, ?, '', 0, 0 FROM sequences`),
			retentionContentionReceiptsPerStream, streamID, session.ID, session.QueueIncarnationID,
			[]byte{}, base, base, base); err != nil {
			b.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		b.Fatal(err)
	}
}

func seedRetentionContentionLater(
	b *testing.B,
	repo *Repository,
	session *models.TaskSession,
	base time.Time,
) {
	b.Helper()
	for _, statement := range []struct {
		query string
		args  []any
	}{
		{`DELETE FROM agent_delivery_inbox WHERE stream_id = ?`, []any{retentionContentionLaterStreamID}},
		{`DELETE FROM agent_delivery_effects WHERE stream_id = ?`, []any{retentionContentionLaterStreamID}},
		{`DELETE FROM agent_delivery_cursors WHERE stream_id = ?`, []any{retentionContentionLaterStreamID}},
	} {
		if _, err := repo.db.Exec(repo.db.Rebind(statement.query), statement.args...); err != nil {
			b.Fatal(err)
		}
	}
	seedRetentionStreamEventsWithTerminal(
		b, repo, session.ID, session.QueueIncarnationID,
		retentionContentionLaterStreamID, retentionContentionLaterEvents, 0, base,
	)
}

func seedRetentionContentionForeground(
	b *testing.B,
	repo *Repository,
	session *models.TaskSession,
	base time.Time,
) {
	b.Helper()
	tx, err := repo.db.Beginx()
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(repo.db.Rebind(`INSERT INTO agent_delivery_cursors
		(stream_id, session_id, incarnation_id, harness_generation, received_sequence,
		 projected_sequence, retired_sequence, remote_high_water, updated_at)
		VALUES (?, ?, ?, 1, 0, 0, 0, 0, ?)`),
		retentionContentionForegroundStream, session.ID, session.QueueIncarnationID, base); err != nil {
		b.Fatal(err)
	}
	if _, err := tx.Exec(repo.db.Rebind(`INSERT INTO task_session_turns
		(id, task_session_id, task_id, started_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`),
		"retention-contention-turn", session.ID, session.TaskID, base, base, base); err != nil {
		b.Fatal(err)
	}
	for _, id := range []string{"retention-contention-read-a", "retention-contention-read-b"} {
		if _, err := tx.Exec(repo.db.Rebind(`INSERT INTO task_session_messages
			(id, task_session_id, task_id, turn_id, author_type, author_id, content,
			 requests_input, type, metadata, created_at)
			VALUES (?, ?, ?, ?, 'agent', '', 'reply', 0, 'message', '{}', ?)`),
			id, session.ID, session.TaskID, "retention-contention-turn", base); err != nil {
			b.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		b.Fatal(err)
	}
}

func resetRetentionContentionState(b *testing.B, repo *Repository, base time.Time) {
	b.Helper()
	if _, err := repo.db.Exec(repo.db.Rebind(`UPDATE agent_delivery_retention_state
		SET pruning_started_at = NULL, sweep_phase = '', last_session_id = '', last_stream_id = '',
		    last_sequence = 0, last_submission_id = '', event_sweep_phase = '',
		    last_compaction_at = NULL, last_compaction_stream_id = '', last_compaction_sequence = 0,
		    updated_at = ? WHERE id = 1`), base); err != nil {
		b.Fatal(err)
	}
	if _, err := repo.db.Exec(repo.db.Rebind(`UPDATE agent_delivery_cursors
		SET retired_sequence = 0 WHERE stream_id LIKE 'retention-contention-protected-%'`)); err != nil {
		b.Fatal(err)
	}
	if _, err := repo.db.Exec(repo.db.Rebind(`UPDATE agent_delivery_cursors
		SET received_sequence = 0 WHERE stream_id = ?`), retentionContentionForegroundStream); err != nil {
		b.Fatal(err)
	}
	if _, err := repo.db.Exec(repo.db.Rebind(`UPDATE tasks
		SET workflow_step_id = 'retention-contention-step-a', position = 0 WHERE id = ?`),
		"retention-benchmark-task"); err != nil {
		b.Fatal(err)
	}
	if _, err := repo.db.Exec(repo.db.Rebind(`UPDATE task_sessions
		SET last_read_message_id = NULL WHERE id = ?`), "retention-benchmark-session"); err != nil {
		b.Fatal(err)
	}
}

func assertRetentionContentionCoverage(b *testing.B, repo *Repository) {
	b.Helper()
	var remaining int
	if err := repo.db.QueryRow(repo.db.Rebind(
		`SELECT COUNT(*) FROM agent_delivery_inbox WHERE stream_id = ?`),
		retentionContentionLaterStreamID).Scan(&remaining); err != nil {
		b.Fatal(err)
	}
	if remaining != 0 {
		b.Fatalf("later eligible page hidden behind protected work: %d rows remain", remaining)
	}
	var protected int
	if err := repo.db.QueryRow(repo.db.Rebind(
		`SELECT COUNT(*) FROM agent_delivery_inbox
		 WHERE stream_id LIKE 'retention-contention-protected-%'`)).Scan(&protected); err != nil {
		b.Fatal(err)
	}
	if want := retentionContentionStreams * retentionContentionReceiptsPerStream; protected != want {
		b.Fatalf("protected coverage = %d rows, want %d", protected, want)
	}
	var retired int
	if err := repo.db.QueryRow(repo.db.Rebind(
		`SELECT COUNT(*) FROM agent_delivery_cursors
		 WHERE stream_id LIKE 'retention-contention-protected-%' AND retired_sequence <> 0`)).Scan(&retired); err != nil {
		b.Fatal(err)
	}
	if retired != 0 {
		b.Fatalf("%d protected cursors retired evidence", retired)
	}
}
