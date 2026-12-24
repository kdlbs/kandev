package sqlite

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/testutil"
)

func TestPostgresUsageStagingCapacityAndDeletedOwner(t *testing.T) {
	ctx := t.Context()
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo, err := NewWithDB(db, db, nil)
	require.NoError(t, err)
	const owner = "usage-staging-capacity"
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-" + owner, Name: owner}))
	seedPostgresTask(t, repo, owner)
	expires := time.Now().UTC().Add(time.Hour)
	_, err = db.ExecContext(ctx, `
		INSERT INTO task_usage_pending_writes
			(pending_id, dedupe_key, task_id, payload, payload_bytes, attempts, reason, created_at, expires_at)
		VALUES ('seed', 'seed', $1, '{}', $2, 0, 'staged', NOW(), $3)
	`, owner, maxStagedUsageWriteBytes-2, expires)
	require.NoError(t, err)
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, id := range []string{"concurrent-a", "concurrent-b"} {
		go func() {
			<-start
			results <- repo.StageTaskUsageWrite(ctx, id, id, owner, []byte(`{}`), expires)
		}()
	}
	close(start)
	succeeded, capped := 0, 0
	for range 2 {
		err := <-results
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, models.ErrTaskUsageWriteBackpressure):
			capped++
		default:
			t.Errorf("unexpected staging result: %v", err)
		}
	}
	require.Equal(t, 1, succeeded)
	require.Equal(t, 1, capped)
	require.NoError(t, repo.DeleteTask(ctx, owner))
	pending, err := repo.ListTaskUsagePendingWrites(ctx, 10)
	require.NoError(t, err)
	require.Empty(t, pending)
	require.ErrorIs(t, repo.StageTaskUsageWrite(ctx, "late", "late", owner, []byte(`{}`), expires), ErrTaskNotFound)
}
