package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/analytics/models"

	"github.com/kandev/kandev/internal/testutil"
)

// Skips unless KANDEV_TEST_POSTGRES_DSN is set; CI runs it in postgres-boot.
func TestPostgresWorkflowUsageRangeSelection(t *testing.T) {
	testWorkflowUsageRangeSelection(t, testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t)))
}

// A blocked PostgreSQL statistics read ends when its request is cancelled.
func TestPostgresWorkflowUsageCancelsBlockedRead(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	f := newWorkflowUsageFixture(t, db)
	lock, err := db.Beginx()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lock.Rollback() }()
	if _, err := lock.Exec(`LOCK TABLE task_usage_corrections IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := f.repo.GetWorkflowUsage(ctx, models.WorkflowUsageQuery{WorkspaceID: "ws", Now: f.now})
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("blocked read returned no error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("blocked read ignored cancellation")
	}
}
