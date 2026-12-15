package service

import (
	"context"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	"github.com/kandev/kandev/internal/common/logger"
	officesqlite "github.com/kandev/kandev/internal/office/repository/sqlite"
)

func TestPendingDeferredMarkerAfterSupersededIsNotWritten(t *testing.T) {
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	repo, err := officesqlite.NewWithDB(db, db, logger.Default())
	if err != nil {
		t.Fatalf("new repo: %v", err)
	}
	svc := NewService(ServiceOptions{Repo: repo, Logger: logger.Default()})
	ctx := context.Background()
	pending := &pendingAgentFailure{
		runID: "run-order",
		data:  AgentLifecycleData{RunID: "run-order", SessionID: "session-order"},
	}
	svc.agentErrorVerdict.pending.Store("session-order", pending)

	// Simulate a successor handler taking the entry and recording superseded
	// before the defer path reaches its marker write.
	if !svc.agentErrorVerdict.pending.CompareAndDelete("session-order", pending) {
		t.Fatal("pending entry could not be consumed")
	}
	svc.appendSupersededMarker(ctx, "run-order", "session-order")
	if err := svc.writePendingDeferredMarker(ctx, "session-order", pending); err != nil {
		t.Fatalf("write deferred marker after consumption: %v", err)
	}

	events, err := svc.ListRunEventsForTest(ctx, "run-order")
	if err != nil {
		t.Fatalf("list run events: %v", err)
	}
	if len(events) != 1 || string(events[0].EventType) != runEventAgentErrorSuperseded {
		t.Fatalf("markers after consumed race = %+v, want only superseded", events)
	}
}
