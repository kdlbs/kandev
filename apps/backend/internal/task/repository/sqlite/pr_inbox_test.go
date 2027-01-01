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
	for _, id := range []string{"running", "waiting", "empty", "archived", "ended"} {
		_, err := db.Exec(`INSERT INTO tasks (id, workspace_id, title, created_at, updated_at) VALUES (?, 'ws', ?, ?, ?)`, id, id, now, now)
		require.NoError(t, err)
	}
	_, err := db.Exec(`UPDATE tasks SET archived_at = ? WHERE id = 'archived'`, now)
	require.NoError(t, err)
	for _, session := range []struct {
		id      string
		taskID  string
		state   string
		primary bool
	}{
		{id: "running-old", taskID: "running", state: "COMPLETED"},
		{id: "running-primary", taskID: "running", state: "STARTING", primary: true},
		{id: "waiting-primary", taskID: "waiting", state: "WAITING_FOR_INPUT", primary: true},
		{id: "archived-primary", taskID: "archived", state: "IDLE", primary: true},
		{id: "ended-primary", taskID: "ended", state: "COMPLETED", primary: true},
	} {
		isPrimary := 0
		if session.primary {
			isPrimary = 1
		}
		_, err = db.Exec(`INSERT INTO task_sessions (id, task_id, state, is_primary, started_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`, session.id, session.taskID, session.state, isPrimary, now, now)
		require.NoError(t, err)
	}
	states, err := repo.LoadPRInboxTaskState(context.Background(), []string{"running", "waiting", "empty", "archived", "ended", "missing"})
	require.NoError(t, err)
	require.Len(t, states, 5)
	require.True(t, states["running"].Running)
	require.False(t, states["waiting"].Running)
	require.False(t, states["empty"].Running)
	require.True(t, states["archived"].Archived)

	require.Equal(t, "running-primary", states["running"].FixSessionID)
	require.Equal(t, "waiting-primary", states["waiting"].FixSessionID)
	require.Empty(t, states["empty"].FixSessionID)
	require.Empty(t, states["ended"].FixSessionID)
}
