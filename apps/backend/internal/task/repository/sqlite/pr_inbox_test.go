package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestLoadPRInboxTaskStateIncludesAnyRunningSession(t *testing.T) {
	repo, _ := newTaskStatusSummaryTestRepo(t)
	verifyPRInboxTaskState(t, repo)
}

func TestLoadPRInboxTaskStatePostgres(t *testing.T) {
	verifyPRInboxTaskState(t, openPostgresRepo(t))
}

func verifyPRInboxTaskState(t *testing.T, repo *Repository) {
	t.Helper()
	exec := func(query string, args ...any) (any, error) { return repo.db.Exec(repo.db.Rebind(query), args...) }
	now := time.Now().UTC()
	for _, id := range []string{"running", "waiting", "empty", "archived", "ended"} {
		_, err := exec(`INSERT INTO tasks (id, workspace_id, title, created_at, updated_at) VALUES (?, 'ws', ?, ?, ?)`, id, id, now, now)
		require.NoError(t, err)
	}
	_, err := exec(`UPDATE tasks SET archived_at = ? WHERE id = 'archived'`, now)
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
		_, err = exec(`INSERT INTO task_sessions (id, task_id, state, is_primary, started_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`, session.id, session.taskID, session.state, isPrimary, now, now)
		require.NoError(t, err)
	}
	for _, turn := range []struct {
		id, session string
		completed   any
	}{
		{id: "turn-old", session: "waiting-primary", completed: now.Add(-time.Hour)},
		{id: "turn-latest", session: "waiting-primary", completed: now},
		{id: "turn-open", session: "waiting-primary"},
	} {
		_, err = exec(`INSERT INTO task_session_turns (id, task_session_id, task_id, started_at, completed_at, created_at, updated_at) VALUES (?, ?, 'waiting', ?, ?, ?, ?)`, turn.id, turn.session, now, turn.completed, now, now)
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
	require.Equal(t, "turn-latest", states["waiting"].FixSessionTurnID)
	require.Empty(t, states["running"].FixSessionTurnID)
}
