package automation

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/testutil"
)

func newTaskRunSubscriber(t *testing.T, svc *Service) *TaskRunSubscriber {
	t.Helper()
	sub := NewTaskRunSubscriber(svc, svc.eventBus, svc.logger)
	sub.Start(context.Background())
	t.Cleanup(sub.Stop)
	return sub
}

func publishTaskRunEvent(t *testing.T, svc *Service, eventType string, data any) {
	t.Helper()
	require.NoError(t, svc.eventBus.Publish(
		context.Background(),
		eventType,
		bus.NewEvent(eventType, "task-run-test", data),
	))
}

func execTaskRunSQL(t *testing.T, store *Store, query string, args ...any) {
	t.Helper()
	_, err := store.db.Exec(query, args...)
	require.NoError(t, err)
}

// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-003.5
func TestTaskRunSubscriberFollowsTaskOpenState(t *testing.T) {
	svc := newTestService(t)
	t.Cleanup(svc.eventBus.Close)
	store := svc.store
	createTasksTable(t, store)
	ctx := context.Background()
	automation := &Automation{
		WorkspaceID: "ws-follow", Name: "Follow task", Enabled: true, MaxConcurrentRuns: 1,
	}
	require.NoError(t, store.CreateAutomation(ctx, automation))
	require.NoError(t, store.CreateRun(ctx, &AutomationRun{
		ID: "run-follow", AutomationID: automation.ID, TriggerType: TriggerTypeManual,
		Status: RunStatusTaskCreated, TaskID: "task-1", SessionID: "session-1", TurnID: "turn-1",
	}))
	insertTask(t, store, "task-1", false)
	insertTask(t, store, "task-2", false)
	execTaskRunSQL(t, store,
		`INSERT INTO task_sessions (id, task_id, is_primary, state) VALUES ('session-1', 'task-1', 1, 'CANCELLED')`)
	newTaskRunSubscriber(t, svc)
	changed := subscribeAutomationChanged(t, svc.eventBus)

	// Restart reopens the run; payloads omit is_primary and old/new optional values.
	execTaskRunSQL(t, store, `UPDATE task_sessions SET state = 'RUNNING' WHERE id = 'session-1'`)
	publishTaskRunEvent(t, svc, events.TaskSessionStateChanged, map[string]any{
		"task_id": "task-1", "session_id": "session-1",
		"old_state": "CANCELLED", "new_state": "RUNNING",
	})
	requireAutomationChanged(t, changed, "ws-follow", automation.ID)
	requireNoAutomationChanged(t, changed)

	// Unrelated task updates and tasks without an automation run publish nothing.
	publishTaskRunEvent(t, svc, events.TaskUpdated, map[string]string{"task_id": "task-1"})
	publishTaskRunEvent(t, svc, events.TaskUpdated, map[string]any{"task_id": "task-2"})
	publishTaskRunEvent(t, svc, events.TaskDeleted, map[string]string{"task_id": "task-2"})
	publishTaskRunEvent(t, svc, events.TaskSessionStateChanged, map[string]any{
		"task_id": "task-2", "session_id": "session-2",
		"old_state": "RUNNING", "new_state": "CANCELLED",
	})
	requireNoAutomationChanged(t, changed)

	// Cancelling the primary session closes the run; this payload omits old_state and is_primary.
	execTaskRunSQL(t, store, `UPDATE task_sessions SET state = 'CANCELLED' WHERE id = 'session-1'`)
	publishTaskRunEvent(t, svc, events.TaskSessionStateChanged, map[string]any{
		"task_id": "task-1", "session_id": "session-1", "new_state": "CANCELLED",
	})
	requireAutomationChanged(t, changed, "ws-follow", automation.ID)
	requireNoAutomationChanged(t, changed)

	// Archiving and restoring while the run is already closed does not publish again.
	execTaskRunSQL(t, store, `UPDATE tasks SET archived_at = ? WHERE id = 'task-1'`, time.Now().UTC())
	publishTaskRunEvent(t, svc, events.TaskUpdated, map[string]string{"task_id": "task-1"})
	execTaskRunSQL(t, store, `UPDATE tasks SET archived_at = NULL WHERE id = 'task-1'`)
	publishTaskRunEvent(t, svc, events.TaskUpdated, map[string]string{"task_id": "task-1"})
	requireNoAutomationChanged(t, changed)

	// Replacing the primary session with a running one reopens the run.
	execTaskRunSQL(t, store, `UPDATE task_sessions SET is_primary = 0 WHERE task_id = 'task-1'`)
	execTaskRunSQL(t, store,
		`INSERT INTO task_sessions (id, task_id, is_primary, state) VALUES ('session-2', 'task-1', 1, 'RUNNING')`)
	publishTaskRunEvent(t, svc, events.TaskUpdated, map[string]string{"task_id": "task-1"})
	requireAutomationChanged(t, changed, "ws-follow", automation.ID)
	requireNoAutomationChanged(t, changed)

	// Archiving and restoring while the run is open each change its open state.
	execTaskRunSQL(t, store, `UPDATE tasks SET archived_at = ? WHERE id = 'task-1'`, time.Now().UTC())
	publishTaskRunEvent(t, svc, events.TaskUpdated, map[string]string{"task_id": "task-1"})
	requireAutomationChanged(t, changed, "ws-follow", automation.ID)
	execTaskRunSQL(t, store, `UPDATE tasks SET archived_at = NULL WHERE id = 'task-1'`)
	publishTaskRunEvent(t, svc, events.TaskUpdated, map[string]string{"task_id": "task-1"})
	requireAutomationChanged(t, changed, "ws-follow", automation.ID)
	requireNoAutomationChanged(t, changed)

	// Metadata-only session updates and unrelated task updates do not republish.
	publishTaskRunEvent(t, svc, events.TaskSessionStateChanged, map[string]any{
		"task_id": "task-1", "session_id": "session-1", "metadata": map[string]any{"compaction": true},
	})
	publishTaskRunEvent(t, svc, events.TaskUpdated, map[string]any{
		"task_id": "task-1", "title": "Renamed without changing open state",
	})
	requireNoAutomationChanged(t, changed)

	// Deleting the task closes the run; repeated deletion is a known unchanged state.
	execTaskRunSQL(t, store, `DELETE FROM tasks WHERE id = 'task-1'`)
	publishTaskRunEvent(t, svc, events.TaskDeleted, map[string]string{"task_id": "task-1"})
	requireAutomationChanged(t, changed, "ws-follow", automation.ID)
	requireNoAutomationChanged(t, changed)
	publishTaskRunEvent(t, svc, events.TaskDeleted, map[string]string{"task_id": "task-1"})
	requireNoAutomationChanged(t, changed)

	// The subscriber never writes or starts runs.
	var stored struct {
		Status string `db:"status"`
		TaskID string `db:"task_id"`
	}
	require.NoError(t, store.ro.GetContext(ctx, &stored,
		`SELECT status, task_id FROM automation_runs WHERE id = 'run-follow'`))
	require.Equal(t, string(RunStatusTaskCreated), stored.Status)
	require.Equal(t, "task-1", stored.TaskID)
	var runCount int
	require.NoError(t, store.ro.GetContext(ctx, &runCount, `SELECT COUNT(*) FROM automation_runs`))
	require.Equal(t, 1, runCount)
}

func TestTaskRunOpenStatesPostgresParity(t *testing.T) {
	database := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	_, err := database.Exec(`
		CREATE TABLE tasks (id TEXT PRIMARY KEY, archived_at TIMESTAMPTZ);
		CREATE TABLE task_sessions (
			id TEXT PRIMARY KEY,
			task_id TEXT NOT NULL,
			is_primary INTEGER NOT NULL DEFAULT 0,
			state TEXT NOT NULL
		);
		CREATE TABLE task_session_messages (
			id TEXT PRIMARY KEY, task_id TEXT NOT NULL DEFAULT '', turn_id TEXT NOT NULL DEFAULT '',
			author_type TEXT NOT NULL DEFAULT 'user', content TEXT NOT NULL DEFAULT '',
			type TEXT NOT NULL DEFAULT 'message', created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE task_environments (id TEXT PRIMARY KEY, task_id TEXT NOT NULL);
		CREATE TABLE task_environment_repos (
			id TEXT PRIMARY KEY, task_environment_id TEXT NOT NULL, repository_id TEXT NOT NULL DEFAULT '',
			worktree_id TEXT NOT NULL DEFAULT '', worktree_path TEXT DEFAULT '',
			status TEXT NOT NULL DEFAULT 'active', deleted_at TIMESTAMPTZ
		)`)
	require.NoError(t, err)
	store, err := NewStore(database, database)
	require.NoError(t, err)
	ctx := context.Background()
	automation := &Automation{ID: "pg-follow-auto", WorkspaceID: "pg-ws", Name: "pg", Enabled: true}
	require.NoError(t, store.CreateAutomation(ctx, automation))
	require.NoError(t, store.CreateRun(ctx, &AutomationRun{
		ID: "pg-follow-run", AutomationID: automation.ID, TriggerType: TriggerTypeManual,
		Status: RunStatusTaskCreated, TaskID: "pg-task", SessionID: "pg-session-1", TurnID: "pg-turn",
	}))
	_, err = database.Exec(`
		INSERT INTO tasks (id, archived_at) VALUES ('pg-task', NULL);
		INSERT INTO task_sessions (id, task_id, is_primary, state)
		VALUES ('pg-session-1', 'pg-task', 1, 'CANCELLED')`)
	require.NoError(t, err)

	states, err := store.ListTaskCreatedRunOpenStates(ctx, "pg-task")
	require.NoError(t, err)
	require.Len(t, states, 1)
	require.Equal(t, 0, states[0].IsOpen)

	_, err = database.Exec(`UPDATE task_sessions SET state = 'RUNNING' WHERE id = 'pg-session-1'`)
	require.NoError(t, err)
	states, err = store.ListTaskCreatedRunOpenStates(ctx, "pg-task")
	require.NoError(t, err)
	require.Len(t, states, 1)
	require.Equal(t, 1, states[0].IsOpen)

	_, err = database.Exec(`UPDATE tasks SET archived_at = CURRENT_TIMESTAMP WHERE id = 'pg-task'`)
	require.NoError(t, err)
	states, err = store.ListTaskCreatedRunOpenStates(ctx, "pg-task")
	require.NoError(t, err)
	require.Len(t, states, 1)
	require.Equal(t, 0, states[0].IsOpen)

	_, err = database.Exec(`UPDATE tasks SET archived_at = NULL WHERE id = 'pg-task'`)
	require.NoError(t, err)
	_, err = database.Exec(`DELETE FROM tasks WHERE id = 'pg-task'`)
	require.NoError(t, err)
	states, err = store.ListTaskCreatedRunOpenStates(ctx, "pg-task")
	require.NoError(t, err)
	require.Len(t, states, 1)
	require.Equal(t, 0, states[0].IsOpen)
}
