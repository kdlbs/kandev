package sqlite

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestCleanupEligibilityBudgetSupportsLargeTasks(t *testing.T) {
	d := payloadScanFixture(t)
	_, err := d.Exec(`ALTER TABLE tasks ADD COLUMN archived_at TIMESTAMP`)
	require.NoError(t, err)
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	tx, err := d.Begin()
	require.NoError(t, err)
	stmt, err := tx.Prepare(`INSERT INTO task_session_messages(id,task_session_id,created_at,updated_at,type,metadata,requests_input)
		VALUES(?,?,?,?, 'tool_execute','{}',0)`)
	require.NoError(t, err)
	for i := 0; i < 700_000; i++ {
		_, err := stmt.Exec(fmt.Sprintf("m-%d", i), "session", old, old)
		require.NoError(t, err)
	}
	require.NoError(t, tx.Commit())

	cutoff := old.AddDate(0, 0, 1)
	_, err = PayloadTaskEligible(context.Background(), d, "task", cutoff)
	require.ErrorIs(t, err, ErrPayloadEligibilityBudget)

	eligible, err := cleanupPreviewTaskEligible(context.Background(), d, "sqlite3", "finished_or_archived", "task", cutoff)
	require.NoError(t, err)
	require.True(t, eligible)
}
