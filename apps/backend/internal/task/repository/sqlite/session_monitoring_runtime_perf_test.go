//go:build runtimeperf

package sqlite

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/models"
)

func BenchmarkMonitoringActiveTurns(b *testing.B) {
	conn, err := db.OpenSQLite(filepath.Join(b.TempDir(), "benchmark.db"))
	if err != nil {
		b.Fatal(err)
	}
	database := sqlx.NewDb(conn, "sqlite3")
	b.Cleanup(func() { _ = database.Close() })
	repo, err := NewWithDB(database, database, nil)
	if err != nil {
		b.Fatal(err)
	}
	ctx := context.Background()
	if err := repo.CreateTask(ctx, &models.Task{ID: "task", Title: "task"}); err != nil {
		b.Fatal(err)
	}
	ids := make([]string, 100)
	for i := range ids {
		ids[i] = fmt.Sprintf("session-%d", i)
		if err := repo.CreateTaskSession(ctx, &models.TaskSession{ID: ids[i], TaskID: "task", State: models.TaskSessionStateWaitingForInput}); err != nil {
			b.Fatal(err)
		}
		if err := repo.CreateTurn(ctx, &models.Turn{ID: fmt.Sprintf("turn-%d", i), TaskID: "task", TaskSessionID: ids[i]}); err != nil {
			b.Fatal(err)
		}
	}
	for _, count := range []int{1, 2, 3, 5, 10, 100} {
		selected := ids[:count]
		b.Run(fmt.Sprintf("%d/baseline", count), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				for _, id := range selected {
					if _, err := repo.GetActiveTurnBySessionID(ctx, id); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
		b.Run(fmt.Sprintf("%d/batch", count), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if _, err := repo.ActiveTurnSessionIDs(ctx, selected); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkMonitoringSessionReads(b *testing.B) {
	conn, err := db.OpenSQLite(filepath.Join(b.TempDir(), "sessions.db"))
	if err != nil {
		b.Fatal(err)
	}
	database := sqlx.NewDb(conn, "sqlite3")
	b.Cleanup(func() { _ = database.Close() })
	repo, err := NewWithDB(database, database, nil)
	if err != nil {
		b.Fatal(err)
	}
	ctx := context.Background()
	if err := repo.CreateTask(ctx, &models.Task{ID: "task", Title: "task"}); err != nil {
		b.Fatal(err)
	}
	for i := 0; i < 100; i++ {
		session := &models.TaskSession{
			ID: fmt.Sprintf("session-%d", i), TaskID: "task", State: models.TaskSessionStateRunning,
			AgentProfileSnapshot: map[string]interface{}{"payload": strings.Repeat("snapshot", 1024)},
		}
		if err := repo.CreateTaskSession(ctx, session); err != nil {
			b.Fatal(err)
		}
	}
	b.Run("baseline", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := repo.ListActiveTaskSessionsByTaskID(ctx, "task"); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("projection", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := repo.ListActiveSessionMonitoring(ctx, "task"); err != nil {
				b.Fatal(err)
			}
		}
	})
}
