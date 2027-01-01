package sqlite

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	dbutil "github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/stepusage"
	"github.com/kandev/kandev/internal/task/stepusage/stepusagetest"
	"github.com/kandev/kandev/internal/testutil"
)

const taskStepUsageBound = 300 * time.Millisecond

// BenchmarkTaskStepUsage reads 200 task breakdowns from the reference dataset
// and fails when their P95 exceeds the bound. PostgreSQL runs when
// KANDEV_TEST_POSTGRES_DSN is set.
func BenchmarkTaskStepUsage(b *testing.B) {
	b.Run("sqlite", func(b *testing.B) {
		conn, err := dbutil.OpenSQLite(filepath.Join(b.TempDir(), "bench.db"))
		if err != nil {
			b.Fatal(err)
		}
		db := sqlx.NewDb(conn, "sqlite3")
		b.Cleanup(func() { _ = db.Close() })
		benchmarkTaskStepUsage(b, db)
	})
	b.Run("postgres", func(b *testing.B) {
		benchmarkTaskStepUsage(b, testutil.OpenIsolatedPostgres(b, testutil.PostgresDSNFromEnv(b)))
	})
}

func benchmarkTaskStepUsage(b *testing.B, db *sqlx.DB) {
	repo, err := NewWithDB(db, db, nil)
	if err != nil {
		b.Fatal(err)
	}
	now := time.Now().UTC()
	stepusagetest.Seed(b, db, now)

	read := func(i int) int {
		evidence, err := repo.ReadTaskStepUsage(context.Background(), stepusagetest.TaskID(i), "", now)
		if err != nil {
			b.Fatal(err)
		}
		report := stepusage.Build(evidence.Input, stepusage.Options{})
		if err := evidence.Reconcile(report); err != nil {
			b.Fatal(err)
		}
		in := evidence.Input
		return len(in.Transitions) + len(in.Turns) + len(in.Events)
	}
	var durations []time.Duration
	var rows int
	for i := range 200 {
		started := time.Now()
		rows = read(i * (stepusagetest.Tasks / 200))
		durations = append(durations, time.Since(started))
	}
	slices.Sort(durations)
	p95 := durations[len(durations)*95/100-1]
	if p95 > taskStepUsageBound {
		b.Fatalf("P95 = %s, want at most %s", p95, taskStepUsageBound)
	}
	logStepUsagePlans(b, db)
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		read(i % stepusagetest.Tasks)
	}
	b.ReportMetric(float64(p95.Microseconds())/1000, "p95-ms")
	b.ReportMetric(float64(rows), "rows/task")
}

// logStepUsagePlans records how each per-task read is planned (-v shows it).
func logStepUsagePlans(b *testing.B, db *sqlx.DB) {
	b.Helper()
	explain := "EXPLAIN QUERY PLAN "
	if db.DriverName() == "pgx" {
		explain = "EXPLAIN "
	}
	for _, table := range []string{
		"task_step_transitions", "task_closure_events", "task_session_turns", "task_usage_events",
		"task_session_subagents", "task_turn_pauses", "task_deleted_session_intervals", "workflow_waits",
	} {
		rows, err := db.Queryx(db.Rebind(explain+"SELECT * FROM "+table+" WHERE task_id = ?"), stepusagetest.TaskID(0))
		if err != nil {
			b.Fatal(err)
		}
		for rows.Next() {
			values, err := rows.SliceScan()
			if err != nil {
				b.Fatal(err)
			}
			b.Logf("%s: %v", table, values[len(values)-1])
		}
		_ = rows.Close()
	}
}
