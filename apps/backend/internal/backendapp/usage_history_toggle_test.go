package backendapp

import (
	"context"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/db"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/stretchr/testify/require"
)

// @covers AC-COSTS-USAGE-HISTORY-007.8 AC-COSTS-USAGE-HISTORY-007.9 AC-COSTS-USAGE-HISTORY-007.10
func TestUsageHistoryToggleOffStopsWritesAndKeepsErasure(t *testing.T) {
	ctx := context.Background()
	cfg := &config.Config{HomeDir: t.TempDir(), Database: config.DatabaseConfig{Driver: "sqlite"}}
	cfg.Features.UsageHistory = true
	firstPool, firstRepos, closeFirst := bootUsageRepositories(t, ctx, cfg)
	at := time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)
	createToggleUsageFixture(t, ctx, firstRepos.Task, "ws-before", "task-before", "session-before", at)
	if usageBindings(t, firstPool, "task-before") == 0 {
		t.Fatal("usage history on must capture a retained binding")
	}
	if firstRepos.usageHistoryControl == nil {
		t.Fatal("usage history on must start the projection worker")
	}
	closeFirst()
	time.Sleep(1100 * time.Millisecond)

	cfg.Features.UsageHistory = false
	secondPool, secondRepos, closeSecond := bootUsageRepositories(t, ctx, cfg)
	if secondRepos.usageHistoryControl != nil {
		t.Fatal("usage history off must not start the projection worker")
	}
	createToggleUsageFixture(t, ctx, secondRepos.Task, "ws-during", "task-during", "session-during", at.Add(time.Hour))
	if usageBindings(t, secondPool, "task-during") != 0 {
		t.Fatal("usage history off must not admit retained rows")
	}
	if usageBindings(t, secondPool, "task-before") == 0 {
		t.Fatal("turning usage history off must keep previously retained rows")
	}
	if err := secondRepos.Task.DeleteTask(ctx, "task-during"); err != nil {
		t.Fatalf("task deletion with usage history off: %v", err)
	}
	if err := secondRepos.Task.DeleteTask(ctx, "task-before"); err != nil {
		t.Fatalf("retained task deletion with usage history off: %v", err)
	}
	if usageBindings(t, secondPool, "task-before") == 0 {
		t.Fatal("task completion must not erase retained history")
	}
	if err := secondRepos.Task.DeleteWorkspace(ctx, "ws-before"); err != nil {
		t.Fatalf("workspace deletion with usage history off: %v", err)
	}
	if usageBindings(t, secondPool, "task-before") != 0 {
		t.Fatal("workspace erasure must remove retained rows while usage history is off")
	}

	closeSecond()
	time.Sleep(1100 * time.Millisecond)
	cfg.Features.UsageHistory = true
	thirdPool, thirdRepos, closeThird := bootUsageRepositories(t, ctx, cfg)
	defer closeThird()
	createToggleUsageFixture(t, ctx, thirdRepos.Task, "ws-after", "task-after", "session-after", at.Add(2*time.Hour))
	if usageBindings(t, thirdPool, "task-after") == 0 {
		t.Fatal("usage history back on must resume retained admission")
	}
}

func TestUsageHistoryDisabledStartupReopensCompletedCursors(t *testing.T) {
	ctx := context.Background()
	cfg := &config.Config{HomeDir: t.TempDir(), Database: config.DatabaseConfig{Driver: "sqlite"}}
	firstPool, firstRepos, closeFirst := bootUsageRepositories(t, ctx, cfg)
	at := time.Date(2026, 3, 4, 5, 6, 0, 0, time.UTC)
	createToggleUsageFixture(t, ctx, firstRepos.Task, "ws-disabled-startup", "task-disabled-startup", "session-disabled-startup", at)
	oldTimestamp := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, key := range []string{"source-adoption", "native", "usage-history-disabled"} {
		if _, err := firstPool.Writer().ExecContext(ctx, firstPool.Writer().Rebind(`UPDATE usage_history_migration_state
			SET high_water = ?, last_key = ?, complete = 1, updated_at = ? WHERE source_key = ?`),
			"stale", "completed-session", oldTimestamp, key); err != nil {
			t.Fatalf("seed completed %s cursor: %v", key, err)
		}
	}
	var expectedNativeHighWater int64
	if err := firstPool.Writer().GetContext(ctx, &expectedNativeHighWater, `SELECT COALESCE(MAX(id), 0) FROM task_usage_events`); err != nil {
		t.Fatalf("read native usage high-water: %v", err)
	}
	closeFirst()

	pool, repos, closeRepositories := bootUsageRepositories(t, ctx, cfg)
	defer closeRepositories()
	if repos.usageHistoryControl != nil {
		t.Fatal("usage history off must not start a projection worker")
	}
	for _, key := range []string{"source-adoption", "native"} {
		var cursor struct {
			HighWater string    `db:"high_water"`
			LastKey   string    `db:"last_key"`
			Complete  int       `db:"complete"`
			UpdatedAt time.Time `db:"updated_at"`
		}
		if err := pool.Writer().GetContext(ctx, &cursor,
			pool.Writer().Rebind(`SELECT high_water, last_key, complete, updated_at
			FROM usage_history_migration_state WHERE source_key = ?`), key); err != nil {
			t.Fatalf("read reopened %s cursor: %v", key, err)
		}
		expectedLastKey := "completed-session"
		if key == "source-adoption" {
			expectedLastKey = ""
		}
		if cursor.LastKey != expectedLastKey || cursor.Complete != 0 || !cursor.UpdatedAt.After(oldTimestamp) {
			t.Fatalf("reopened %s cursor = %+v, want incomplete cursor at %q with refreshed timestamp", key, cursor, expectedLastKey)
		}
		if key == "native" && cursor.HighWater != strconv.FormatInt(expectedNativeHighWater, 10) {
			t.Fatalf("native cursor high-water = %q, want current max id %d", cursor.HighWater, expectedNativeHighWater)
		}
	}
	var marker struct {
		Complete  int       `db:"complete"`
		UpdatedAt time.Time `db:"updated_at"`
	}
	if err := pool.Writer().GetContext(ctx, &marker,
		`SELECT complete, updated_at FROM usage_history_migration_state WHERE source_key = 'usage-history-disabled'`); err != nil {
		t.Fatalf("read disabled-period marker: %v", err)
	}
	if marker.Complete != 1 || !marker.UpdatedAt.After(oldTimestamp) {
		t.Fatalf("disabled-period marker = %+v, want complete marker with refreshed timestamp", marker)
	}
}

type repositoryCleanups struct {
	mu    sync.Mutex
	ran   []bool
	funcs []func() error
}

func (c *repositoryCleanups) run(index int) error {
	c.mu.Lock()
	if index < 0 || index >= len(c.funcs) || c.ran[index] {
		c.mu.Unlock()
		return nil
	}
	c.ran[index] = true
	fn := c.funcs[index]
	c.mu.Unlock()
	if fn == nil {
		return nil
	}
	return fn()
}

func (c *repositoryCleanups) close() error {
	var firstErr error
	for i := len(c.funcs) - 1; i >= 0; i-- {
		if err := c.run(i); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func registerRepositoryCleanups(t *testing.T, cleanups []func() error) *repositoryCleanups {
	t.Helper()
	registered := &repositoryCleanups{ran: make([]bool, len(cleanups)), funcs: cleanups}
	t.Cleanup(func() { _ = registered.close() })
	return registered
}

func bootUsageRepositories(t *testing.T, ctx context.Context, cfg *config.Config) (*db.Pool, *Repositories, func()) {
	t.Helper()
	pool, repos, cleanups, err := provideRepositories(ctx, cfg, nil, "usage-toggle")
	if err != nil {
		t.Fatalf("provideRepositories: %v", err)
	}
	registered := registerRepositoryCleanups(t, cleanups)
	closeFn := func() {
		_ = registered.close()
	}
	return pool, repos, closeFn
}

func createToggleUsageFixture(t *testing.T, ctx context.Context, tasks *sqliterepo.Repository, workspaceID, taskID, sessionID string, at time.Time) {
	t.Helper()
	if err := tasks.CreateWorkspace(ctx, &taskmodels.Workspace{ID: workspaceID, Name: workspaceID}); err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	if err := tasks.CreateTask(ctx, &taskmodels.Task{ID: taskID, WorkspaceID: workspaceID, Title: taskID, CreatedAt: at, UpdatedAt: at}); err != nil {
		t.Fatalf("create task: %v", err)
	}
	if err := tasks.CreateTaskSession(ctx, &taskmodels.TaskSession{
		ID: sessionID, TaskID: taskID, StartedAt: at,
		Metadata: map[string]any{"acp": map[string]any{"session_id": taskID + "-transcript"}},
	}); err != nil {
		t.Fatalf("create session: %v", err)
	}
	event := &taskmodels.TaskUsageEvent{
		UsageEventID: taskID + "-event", TaskID: taskID, SessionID: sessionID,
		AgentType: "claude", Model: "model", Provider: "provider",
		TokensIn: 10, TokensTotal: 10, CostSubcents: 3,
		CostSource: "models_dev_list", OccurredAt: at, CreatedAt: at,
	}
	if err := tasks.CreateTaskUsageEvent(ctx, event); err != nil {
		t.Fatalf("create usage event: %v", err)
	}
}

func usageBindings(t *testing.T, pool *db.Pool, taskID string) int {
	t.Helper()
	var count int
	if err := pool.Writer().GetContext(context.Background(), &count,
		`SELECT COUNT(*) FROM usage_collection_bindings WHERE task_id = ?`, taskID); err != nil {
		t.Fatalf("count retained bindings: %v", err)
	}
	return count
}

// @covers AC-COSTS-USAGE-HISTORY-007.10
func TestUsageHistoryToggleReenableCatchesUpOffPeriodWork(t *testing.T) {
	ctx := context.Background()
	cfg := &config.Config{HomeDir: t.TempDir(), Database: config.DatabaseConfig{Driver: "sqlite"}}
	cfg.Features.UsageHistory = false
	offPool, offRepos, closeOff := bootUsageRepositories(t, ctx, cfg)
	at := time.Date(2026, 2, 2, 3, 4, 0, 0, time.UTC)
	createToggleUsageFixture(t, ctx, offRepos.Task, "ws-off-period", "task-off-period", "session-off-period", at)
	if usageBindings(t, offPool, "task-off-period") != 0 {
		t.Fatal("usage history off must not capture a binding")
	}
	closeOff()
	time.Sleep(1100 * time.Millisecond)

	cfg.Features.UsageHistory = true
	pool, repos, closeOn := bootUsageRepositories(t, ctx, cfg)
	defer closeOn()
	require.Eventually(t, func() bool {
		var count int
		if err := pool.Writer().GetContext(ctx, &count, `SELECT COUNT(*) FROM usage_collection_bindings WHERE task_id = 'task-off-period' AND source_scope_status = 'eligible'`); err != nil {
			return false
		}
		return count > 0
	}, 30*time.Second, 200*time.Millisecond, "re-enabled worker must adopt the off-period session")
	require.Eventually(t, func() bool {
		var count int
		if err := pool.Writer().GetContext(ctx, &count, `SELECT COUNT(*) FROM session_usage_buckets WHERE source = 'native' AND source_record_id = 'task-off-period-event'`); err != nil {
			return false
		}
		return count > 0
	}, 30*time.Second, 200*time.Millisecond, "re-enabled worker must retain the off-period native event")
	if err := repos.Task.DeleteTask(ctx, "task-off-period"); err != nil {
		t.Fatalf("off-period task deletion after catch-up: %v", err)
	}
}
