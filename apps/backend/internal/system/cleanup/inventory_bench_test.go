package cleanup

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
)

// BenchmarkCleanupInventory creates a synthetic database sized by
// KANDEV_CLEANUP_BENCH_GIB and runs the bounded inventory only when that
// explicit environment variable is set. Normal tests never create the file.
func BenchmarkCleanupInventory(b *testing.B) {
	gibText := os.Getenv("KANDEV_CLEANUP_BENCH_GIB")
	if gibText == "" {
		b.Skip("set KANDEV_CLEANUP_BENCH_GIB to run the disposable inventory benchmark")
	}
	gib, err := strconv.Atoi(gibText)
	require.NoError(b, err)
	require.Greater(b, gib, 0)
	f := newCleanupFixture(b)
	payloadBytes := seedBenchmarkInventory(b, f, int64(gib)<<30)
	svc := New(f.pool, Options{
		Candidates:   repoPreviewAdapter{repo: f.tasks},
		DatabasePath: f.path,
		HomeDir:      filepath.Dir(f.path),
		PageRows:     200,
	})
	svc.Start(context.Background())
	defer svc.Stop()
	b.ResetTimer()
	for iteration := 0; iteration < b.N; iteration++ {
		start := time.Now()
		id, analyzeErr := svc.Analyze(context.Background(), Selection{
			Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
			Categories: []CategorySelection{
				{ID: CategoryToolPayloads, Enabled: true},
				{ID: CategoryHistoricalDiffs, Enabled: true},
				{ID: CategoryCleanupJobs, Enabled: true},
			},
		})
		require.NoError(b, analyzeErr)
		status := waitBenchmarkAnalysis(b, svc, id)
		b.ReportMetric(float64(status.Last.Checked), "checked_rows")
		b.ReportMetric(float64(payloadBytes), "logical_bytes")
		b.ReportMetric(time.Since(start).Seconds(), "analysis_seconds")
		b.ReportMetric(float64(databaseFileBytes(f.path)), "db_bytes")
		b.ReportMetric(float64(walFileBytes(f.path)), "wal_bytes")
	}
}

func waitBenchmarkAnalysis(b *testing.B, svc *Service, id string) Status {
	b.Helper()
	deadline := time.Now().Add(30 * time.Minute)
	for time.Now().Before(deadline) {
		status, err := svc.Get(context.Background(), true)
		require.NoError(b, err)
		if status.Last != nil && status.Last.ID == id && status.Last.State != "running" {
			require.Equal(b, "succeeded", status.Last.State)
			require.True(b, status.Last.Coverage.Complete, "benchmark must finish complete coverage")
			require.False(b, status.Last.Coverage.Partial)
			return status
		}
		time.Sleep(time.Millisecond)
	}
	b.Fatalf("analysis %s did not finish", id)
	return Status{}
}

func seedBenchmarkInventory(b *testing.B, f *cleanupFixture, targetBytes int64) int64 {
	b.Helper()
	ctx := context.Background()
	sessionID := f.seedTask("task-benchmark", "COMPLETED", false)
	payloadChunk := strings.Repeat("x", 60*1024)
	rows := int(targetBytes / int64(len(payloadChunk)))
	tx, err := f.pool.Writer().BeginTxx(ctx, nil)
	require.NoError(b, err)
	registerBenchRollback := func(tx *sqlx.Tx) {
		b.Cleanup(func() { _ = tx.Rollback() })
	}
	registerBenchRollback(tx)
	statement, err := tx.PrepareContext(ctx, f.pool.Writer().Rebind(`
		INSERT INTO task_session_messages
		(id, task_session_id, task_id, turn_id, author_type, content, type, metadata, requests_input, created_at, updated_at)
		VALUES (?, ?, ?, ?, 'agent', '', 'tool_execute', ?, 0, ?, ?)`))
	require.NoError(b, err)
	b.Cleanup(func() { _ = statement.Close() })
	old := time.Date(2020, 1, 2, 0, 0, 0, 0, time.UTC)
	var logical int64
	for index := 0; index < rows; index++ {
		output := fmt.Sprintf("%s-%d", payloadChunk, index)
		metadata, marshalErr := json.Marshal(map[string]any{
			"tool_call_id": fmt.Sprintf("bench-%d", index),
			"normalized": map[string]any{
				"kind": "shell_exec",
				"shell_exec": map[string]any{
					"command": "echo benchmark",
					"output":  map[string]any{"stdout": output, "exit_code": 0},
				},
			},
		})
		require.NoError(b, marshalErr)
		_, err = statement.ExecContext(ctx, fmt.Sprintf("bench-msg-%d", index), sessionID, "task-benchmark",
			"turn-task-benchmark", string(metadata), old, old)
		require.NoError(b, err)
		logical += int64(len(output))
		if index > 0 && index%200 == 0 {
			_ = statement.Close()
			require.NoError(b, tx.Commit())
			tx, err = f.pool.Writer().BeginTxx(ctx, nil)
			require.NoError(b, err)
			registerBenchRollback(tx)
			statement, err = tx.PrepareContext(ctx, f.pool.Writer().Rebind(`
				INSERT INTO task_session_messages
				(id, task_session_id, task_id, turn_id, author_type, content, type, metadata, requests_input, created_at, updated_at)
				VALUES (?, ?, ?, ?, 'agent', '', 'tool_execute', ?, 0, ?, ?)`))
			require.NoError(b, err)
			b.Cleanup(func() { _ = statement.Close() })
		}
	}
	require.NoError(b, tx.Commit())
	f.setTaskTimes("task-benchmark", sessionID, "turn-task-benchmark", old)
	return logical
}

func databaseFileBytes(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

func walFileBytes(path string) int64 {
	info, err := os.Stat(path + "-wal")
	if err != nil {
		return 0
	}
	return info.Size()
}
