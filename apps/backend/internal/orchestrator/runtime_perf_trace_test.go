//go:build runtimeperf && sqlite_trace && (darwin || linux)

package orchestrator

import (
	"context"
	"database/sql"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/mattn/go-sqlite3"
)

// TestRuntimeWatchSQLCounts traces unexpanded statements outside timing windows.
func TestRuntimeWatchSQLCounts(t *testing.T) {
	ctx := t.Context()
	svc, ids, legacy, candidate, want := watchPerfFixture(t, ctx, 1)
	database := svc.repo.(*sqlite.Repository).DB()
	database.SetMaxOpenConns(1)
	for _, target := range []repoStore{&watchPerfLegacy{legacy}, candidate} {
		svc.repo = target
		if got := svc.resolveSessionWatchTargets(ctx, "t1", ids[0], ""); len(got) != len(want) {
			t.Fatalf("unexpected watch target count: %d", len(got))
		}
	}
	var reads atomic.Int64
	setWatchTrace(t, ctx, database, &sqlite3.TraceConfig{
		EventMask: sqlite3.TraceStmt,
		Callback: func(info sqlite3.TraceInfo) int {
			if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(info.StmtOrTrigger)), "SELECT") {
				reads.Add(1)
			}
			return 0
		},
	})
	t.Cleanup(func() { setWatchTrace(t, context.Background(), database, nil) })
	counts := [2]int64{}
	for index, target := range []repoStore{&watchPerfLegacy{legacy}, candidate} {
		svc.repo = target
		reads.Store(0)
		if got := svc.resolveSessionWatchTargets(ctx, "t1", ids[0], ""); len(got) != len(want) {
			t.Fatalf("unexpected watch target count: %d", len(got))
		}
		counts[index] = reads.Load()
	}
	if counts[0] == 0 || counts[1] == 0 || counts[1] >= counts[0] {
		t.Fatalf("unexpected SQL read counts: modeled legacy=%d candidate=%d", counts[0], counts[1])
	}
	t.Logf("SQL SELECT statements per watch resolution: modeled legacy=%d candidate=%d", counts[0], counts[1])
}

func setWatchTrace(t *testing.T, ctx context.Context, database *sql.DB, config *sqlite3.TraceConfig) {
	t.Helper()
	conn, err := database.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if err := conn.Raw(func(driverConn interface{}) error {
		return driverConn.(*sqlite3.SQLiteConn).SetTrace(config)
	}); err != nil {
		t.Fatal(err)
	}
}
