package sqlite

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestInterruptedUsageRecoveryPostgres(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	db.SetMaxOpenConns(3)
	repo, err := NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("initialize PostgreSQL schema: %v", err)
	}
	taskID, sessionID := "task-interrupted-recovery-pg", "session-interrupted-recovery-pg"
	seedPostgresTaskSession(t, repo, taskID, sessionID)
	base := time.Date(2026, 12, 22, 13, 0, 0, 0, time.UTC)
	seedInterruptedUsageTurn(t, repo, taskID, sessionID, base, "pg-turn-1", 0, "", "", true)
	seedInterruptedUsageTurn(t, repo, taskID, sessionID, base, "pg-turn-2", 2, "", "", true)
	seedInterruptedUsageTurn(t, repo, taskID, sessionID, base, "pg-turn-3", 4, "", "", true)
	seedInterruptedUsageEventForTask(t, repo, taskID, sessionID, "pg-turn-1", 1000, "epoch-1", false, 0, base.Add(2*time.Minute))
	current := interruptedUsageEvent("pg-event-current", "pg-turn-3", 6000, base.Add(6*time.Minute))
	current.TaskID, current.SessionID = taskID, sessionID
	current.CounterKey = interruptedUsageCounterKey(sessionID, current.CounterEpoch)
	current.CounterBaselinePresent, current.CounterBaselineSubcents = true, 5000

	hookReached := make(chan struct{})
	releaseHook := make(chan struct{})
	var hookOnce, releaseOnce sync.Once
	repo.usageEventPreRollupHook = func() {
		hookOnce.Do(func() {
			close(hookReached)
			<-releaseHook
		})
	}
	releaseFirst := func() { releaseOnce.Do(func() { close(releaseHook) }) }
	var wg sync.WaitGroup
	results := make([]*models.TaskUsageAcceptance, 2)
	errs := make([]error, 2)
	wg.Add(1)
	go func() {
		defer wg.Done()
		copyEvent := *current
		results[0], errs[0] = repo.AcceptTaskUsageEvent(context.Background(), &copyEvent)
	}()
	t.Cleanup(func() {
		releaseFirst()
		wg.Wait()
	})
	select {
	case <-hookReached:
	case <-time.After(5 * time.Second):
		t.Fatal("first recovery transaction did not reach its pre-rollup barrier")
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		copyEvent := *current
		results[1], errs[1] = repo.AcceptTaskUsageEvent(context.Background(), &copyEvent)
	}()
	var waitErr error
	require.Eventually(t, func() bool {
		var lockWaiters int
		waitErr = db.Get(&lockWaiters, `SELECT COUNT(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'
			  AND state = 'active' AND query ILIKE '%task_usage_counters%'`)
		return waitErr == nil && lockWaiters > 0
	}, 5*time.Second, 10*time.Millisecond, "second recovery must wait on the locked counter row")
	if waitErr != nil {
		t.Fatalf("observe concurrent counter lock wait: %v", waitErr)
	}
	releaseFirst()
	wg.Wait()
	for index := range errs {
		if errs[index] != nil {
			t.Fatalf("concurrent accept %d: %v", index, errs[index])
		}
	}
	if got := usageCostForTask(t, repo, taskID); got != 6000 {
		t.Fatalf("concurrent cost = %d, want 6000", got)
	}
	var recovered, currentRows int
	if err := repo.db.Get(&recovered, repo.db.Rebind(`SELECT COUNT(*) FROM task_usage_events WHERE turn_id = ? AND usage_completeness = ?`), "pg-turn-2", interruptedUsageCompleteness); err != nil {
		t.Fatalf("count recovered rows: %v", err)
	}
	if err := repo.db.Get(&currentRows, repo.db.Rebind(`SELECT COUNT(*) FROM task_usage_events WHERE usage_event_id = ?`), current.UsageEventID); err != nil {
		t.Fatalf("count current rows: %v", err)
	}
	if recovered != 1 || currentRows != 1 {
		t.Fatalf("rows after concurrent accepts = recovered %d, current %d; want 1 each", recovered, currentRows)
	}
}
