package sqlite_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jmoiron/sqlx"
	settingsstore "github.com/kandev/kandev/internal/agent/settings/store"
	"github.com/kandev/kandev/internal/office/repository/sqlite"
	sqlite3 "github.com/mattn/go-sqlite3"
)

// taskQueryCounter observes reads of the tasks table at the driver boundary.
type taskQueryCounter struct {
	count       int32
	lastText    string
	beforeQuery func(context.Context, driver.ExecerContext, int32) error
}

func (c *taskQueryCounter) inc(query string) int32 {
	c.lastText = query
	return atomic.AddInt32(&c.count, 1)
}
func (c *taskQueryCounter) load() int32 { return atomic.LoadInt32(&c.count) }

func isTaskQuery(query string) bool {
	return strings.Contains(strings.ToUpper(query), "FROM TASKS")
}

var taskQueryCounterGlobal struct {
	mu      sync.Mutex
	counter *taskQueryCounter
}

func init() {
	sql.Register("sqlite3_task_query_count_test", taskQueryCountDriver{})
}

type taskQueryCountDriver struct{}

func (taskQueryCountDriver) Open(name string) (driver.Conn, error) {
	conn, err := (&sqlite3.SQLiteDriver{}).Open(name)
	if err != nil {
		return nil, err
	}
	taskQueryCounterGlobal.mu.Lock()
	counter := taskQueryCounterGlobal.counter
	taskQueryCounterGlobal.mu.Unlock()
	return &taskQueryCountConn{Conn: conn, counter: counter}, nil
}

type taskQueryCountConn struct {
	driver.Conn
	counter *taskQueryCounter
}

func (c *taskQueryCountConn) QueryContext(
	ctx context.Context, query string, args []driver.NamedValue,
) (driver.Rows, error) {
	queryer, ok := c.Conn.(driver.QueryerContext)
	if !ok {
		return nil, driver.ErrSkip
	}
	if c.counter != nil && isTaskQuery(query) {
		readNumber := c.counter.inc(query)
		if beforeQuery := c.counter.beforeQuery; beforeQuery != nil {
			if err := beforeQuery(ctx, c, readNumber); err != nil {
				return nil, err
			}
		}
	}
	return queryer.QueryContext(ctx, query, args)
}

func (c *taskQueryCountConn) ExecContext(
	ctx context.Context, query string, args []driver.NamedValue,
) (driver.Result, error) {
	execer, ok := c.Conn.(driver.ExecerContext)
	if !ok {
		return nil, driver.ErrSkip
	}
	return execer.ExecContext(ctx, query, args)
}

func newCountingTaskReadRepo(t *testing.T, counter *taskQueryCounter) *sqlite.Repository {
	t.Helper()
	taskQueryCounterGlobal.mu.Lock()
	taskQueryCounterGlobal.counter = counter
	taskQueryCounterGlobal.mu.Unlock()
	t.Cleanup(func() {
		taskQueryCounterGlobal.mu.Lock()
		taskQueryCounterGlobal.counter = nil
		taskQueryCounterGlobal.mu.Unlock()
	})

	db, err := sqlx.Open("sqlite3_task_query_count_test", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })

	if _, _, err := settingsstore.Provide(db, db, nil); err != nil {
		t.Fatalf("settings store init: %v", err)
	}
	repo, err := sqlite.NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("new repo: %v", err)
	}
	return repo
}

// TestListRunnerSetTaskIDs_IssuesExactlyOneQuery is the Review round 3
// regression test (R3REV-04). The round-2 atomicity fix replaced a
// count-then-list pair with a single `COUNT(*) OVER()` query so the runner
// set can't change between the two reads; nothing pinned that shape, so a
// regression back to two queries would ship silently.
func TestListRunnerSetTaskIDs_IssuesExactlyOneQuery(t *testing.T) {
	counter := &taskQueryCounter{}
	repo := newCountingTaskReadRepo(t, counter)
	createSearchTestSchema(t, repo)
	ctx := context.Background()

	insertRunnerSetTask(t, repo, ctx, "task-a", "ws-1", "agent-1", "TODO", "2025-01-01 00:00:00")
	insertRunnerSetTask(t, repo, ctx, "task-b", "ws-1", "agent-1", "TODO", "2025-01-02 00:00:00")

	ids, total, err := repo.ListRunnerSetTaskIDs(ctx, "agent-1", "ws-1", 500)
	if err != nil {
		t.Fatalf("ListRunnerSetTaskIDs: %v", err)
	}
	if total != 2 || len(ids) != 2 {
		t.Fatalf("ids/total = %v/%d, want 2 ids/2", ids, total)
	}
	if got := counter.load(); got != 1 {
		t.Fatalf("query count = %d, want 1 — ListRunnerSetTaskIDs must issue a single "+
			"query against tasks, not a count-then-list pair", got)
	}
	if !strings.Contains(strings.ToUpper(counter.lastText), "COUNT(*) OVER()") {
		t.Fatalf("surviving query = %q, want it to contain COUNT(*) OVER() — the single "+
			"query permitted must still be the atomic window-function shape", counter.lastText)
	}
}
