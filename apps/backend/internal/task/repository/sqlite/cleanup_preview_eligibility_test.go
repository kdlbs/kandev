package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestCleanupEligibilityBudgetSupportsLargeTasks(t *testing.T) {
	d := payloadScanFixture(t)
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	cutoff := old.AddDate(0, 0, 1)
	_, err := d.Exec(`ALTER TABLE tasks ADD COLUMN archived_at TIMESTAMP`)
	require.NoError(t, err)

	_, err = payloadTaskEligibleWithin(context.Background(), d, "task", cutoff, 0)
	require.ErrorIs(t, err, ErrPayloadEligibilityBudget)

	eligible, err := cleanupPreviewTaskEligible(context.Background(), d, "sqlite3", "finished_or_archived", "task", cutoff)
	require.NoError(t, err)
	require.True(t, eligible)

	_, err = d.Exec(`UPDATE tasks SET state='TODO', archived_at=? WHERE id='task'`, old.Format(time.RFC3339Nano))
	require.NoError(t, err)
	archived, err := cleanupPreviewTaskEligible(context.Background(), d, "sqlite3", "finished_or_archived", "task", cutoff)
	require.NoError(t, err)
	require.True(t, archived, "archived tasks exercise the extended eligibility path")
}
