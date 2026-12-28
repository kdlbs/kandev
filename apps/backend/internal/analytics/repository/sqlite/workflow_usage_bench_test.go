package sqlite

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/analytics/models"
	dbutil "github.com/kandev/kandev/internal/db"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/task/stepusage"
	"github.com/kandev/kandev/internal/task/stepusage/stepusagetest"
	"github.com/kandev/kandev/internal/testutil"
)

const workflowUsageBound = 2 * time.Second

// BenchmarkWorkflowUsage runs 30-day reports on the reference dataset and fails
// when their P95 exceeds the bound. PostgreSQL runs when
// KANDEV_TEST_POSTGRES_DSN is set.
func BenchmarkWorkflowUsage(b *testing.B) {
	b.Run("sqlite", func(b *testing.B) {
		conn, err := dbutil.OpenSQLite(filepath.Join(b.TempDir(), "bench.db"))
		if err != nil {
			b.Fatal(err)
		}
		db := sqlx.NewDb(conn, "sqlite3")
		b.Cleanup(func() { _ = db.Close() })
		benchmarkWorkflowUsage(b, db)
	})
	b.Run("postgres", func(b *testing.B) {
		benchmarkWorkflowUsage(b, testutil.OpenIsolatedPostgres(b, testutil.PostgresDSNFromEnv(b)))
	})
}

func benchmarkWorkflowUsage(b *testing.B, db *sqlx.DB) {
	if _, err := tasksqlite.NewWithDB(db, db, nil); err != nil {
		b.Fatal(err)
	}
	repo, err := NewWithDB(db, db)
	if err != nil {
		b.Fatal(err)
	}
	repo.SetStepUsageSource(tasksqlite.OpenStepUsageSnapshot)
	now := time.Now().UTC()
	stepusagetest.Seed(b, db, now)
	logWorkflowUsageInputs(b, db, now)

	for _, variant := range []struct {
		name    string
		options stepusage.Options
	}{
		{name: "unfiltered"},
		{name: "model", options: stepusage.Options{Model: "model-a"}},
	} {
		query := models.WorkflowUsageQuery{
			WorkspaceID: stepusagetest.WorkspaceID, Now: now,
			Scope: stepusage.Scope{Options: variant.options},
		}
		query.Scope.Window = stepusage.Window{From: now.AddDate(0, 0, -30), To: now}
		var tasks int
		read := func() {
			report, err := repo.GetWorkflowUsage(context.Background(), query)
			if err != nil {
				b.Fatal(err)
			}
			tasks = report.Aggregate.Tasks
		}
		b.Run(variant.name, func(b *testing.B) {
			var durations []time.Duration
			for range 20 {
				started := time.Now()
				read()
				durations = append(durations, time.Since(started))
			}
			slices.Sort(durations)
			p95 := durations[len(durations)*95/100-1]
			if p95 > workflowUsageBound {
				b.Fatalf("P95 = %s for %d tasks, want at most %s", p95, tasks, workflowUsageBound)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				read()
			}
			b.ReportMetric(float64(p95.Milliseconds()), "p95-ms")
			b.ReportMetric(float64(tasks), "tasks")
		})
	}
}

// logWorkflowUsageInputs records the dataset's rows and storage and the plans of
// the selection and batched evidence reads.
func logWorkflowUsageInputs(b *testing.B, db *sqlx.DB, now time.Time) {
	b.Helper()
	explain, size := "EXPLAIN QUERY PLAN ", "SELECT page_count * page_size FROM pragma_page_count(), pragma_page_size()"
	if db.DriverName() == "pgx" {
		explain, size = "EXPLAIN ", "SELECT pg_database_size(current_database())"
	}
	var bytes int64
	if err := db.Get(&bytes, size); err != nil {
		b.Fatal(err)
	}
	b.Logf("storage bytes: %d", bytes)

	logPlan := func(label, statement string, args ...any) {
		rows, err := db.Queryx(db.Rebind(explain+statement), args...)
		if err != nil {
			b.Fatal(err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			values, err := rows.SliceScan()
			if err != nil {
				b.Fatal(err)
			}
			b.Logf("%s plan: %s", label, values[len(values)-1])
		}
	}
	for _, table := range []string{
		"tasks", "task_step_transitions", "task_closure_events", "task_session_turns", "task_usage_events",
		"task_session_subagents", "task_turn_pauses", "task_deleted_session_intervals", "workflow_waits",
	} {
		var rows int
		if err := db.Get(&rows, "SELECT COUNT(*) FROM "+table); err != nil {
			b.Fatal(err)
		}
		b.Logf("%s rows: %d", table, rows)
		if table != "tasks" {
			logPlan(table, "SELECT * FROM "+table+" WHERE task_id IN (?, ?)",
				stepusagetest.TaskID(0), stepusagetest.TaskID(1))
		}
	}
	statement, args, err := workflowUsageSelection(db.DriverName(), models.WorkflowUsageQuery{
		WorkspaceID: stepusagetest.WorkspaceID,
		Scope:       stepusage.Scope{Options: stepusage.Options{Window: stepusage.Window{From: now.AddDate(0, 0, -30)}}},
	}, nil)
	if err != nil {
		b.Fatal(err)
	}
	logPlan("selection", statement, args...)
}
