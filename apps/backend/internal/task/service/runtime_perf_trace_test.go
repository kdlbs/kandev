//go:build runtimeperf && sqlite_trace && (darwin || linux)

package service

import (
	"context"
	"database/sql"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mattn/go-sqlite3"
)

// TestRuntimeSweepSQLCounts traces unexpanded statements outside timing windows.
func TestRuntimeSweepSQLCounts(t *testing.T) {
	ctx := t.Context()
	fixture, baseline, candidate := sweepPerfFixture(t, ctx, 1000)
	database := fixture.rawRepo.DB()
	database.SetMaxOpenConns(1)
	for _, variant := range []sweepPerfVariant{baseline, candidate} {
		fixture.svc.sessions, fixture.svc.turns = variant.sessions, variant.turns
		fixture.svc.runActiveSessionSweep(ctx, fixture.now)
		if variant.counts.err != nil {
			t.Fatal(variant.counts.err)
		}
	}
	var reads atomic.Int64
	setSweepTrace(t, ctx, database, &sqlite3.TraceConfig{
		EventMask: sqlite3.TraceStmt,
		Callback: func(info sqlite3.TraceInfo) int {
			if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(info.StmtOrTrigger)), "SELECT") {
				reads.Add(1)
			}
			return 0
		},
	})
	t.Cleanup(func() { setSweepTrace(t, context.Background(), database, nil) })
	counts := [2]int64{}
	for index, variant := range []sweepPerfVariant{baseline, candidate} {
		*variant.counts = sweepPerfCounts{}
		fixture.svc.sessions, fixture.svc.turns = variant.sessions, variant.turns
		reads.Store(0)
		fixture.svc.runActiveSessionSweep(ctx, fixture.now)
		if variant.counts.err != nil {
			t.Fatal(variant.counts.err)
		}
		counts[index] = reads.Load()
	}
	if counts[0] < 1000 || counts[1] == 0 || counts[1] >= counts[0] {
		t.Fatalf("unexpected SQL read counts: baseline=%d candidate=%d", counts[0], counts[1])
	}
	t.Logf("SQL SELECT statements per 1000-session sweep: baseline=%d candidate=%d", counts[0], counts[1])
}

func setSweepTrace(t *testing.T, ctx context.Context, database *sql.DB, config *sqlite3.TraceConfig) {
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
