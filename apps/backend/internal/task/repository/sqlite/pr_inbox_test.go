package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestLoadPRInboxTaskStateIncludesAnyRunningSession(t *testing.T) {
	repo, db := newTaskStatusSummaryTestRepo(t)
	now := time.Now().UTC()
	for _, id := range []string{"running", "waiting", "empty", "archived"} {
		_, err := db.Exec(`INSERT INTO tasks (id, workspace_id, title, created_at, updated_at) VALUES (?, 'ws', ?, ?, ?)`, id, id, now, now)
		require.NoError(t, err)
	}
	_, err := db.Exec(`UPDATE tasks SET archived_at = ? WHERE id = 'archived'`, now)
	require.NoError(t, err)
	for _, pair := range [][3]string{{"a", "running", "COMPLETED"}, {"b", "running", "STARTING"}, {"c", "waiting", "WAITING_FOR_INPUT"}} {
		_, err = db.Exec(`INSERT INTO task_sessions (id, task_id, state, started_at, updated_at) VALUES (?, ?, ?, ?, ?)`, pair[0], pair[1], pair[2], now, now)
		require.NoError(t, err)
	}
	states, err := repo.LoadPRInboxTaskState(context.Background(), []string{"running", "waiting", "empty", "archived", "missing"})
	require.NoError(t, err)
	require.Len(t, states, 4)
	require.True(t, states["running"].Running)
	require.False(t, states["waiting"].Running)
	require.False(t, states["empty"].Running)
	require.True(t, states["archived"].Archived)
}
