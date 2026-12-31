package automation

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/events"
)

// Deleting the cancelled primary session that closed a run leaves the task
// without a blocking primary, so the run reopens. The subscriber must observe
// the removal, which carries no task update.
func TestTaskRunSubscriberReopensRunWhenBlockingSessionRemoved(t *testing.T) {
	svc := newTestService(t)
	t.Cleanup(svc.eventBus.Close)
	store := svc.store
	createTasksTable(t, store)
	ctx := context.Background()
	automation := &Automation{
		WorkspaceID: "ws-removal", Name: "Removal", Enabled: true, MaxConcurrentRuns: 1,
	}
	require.NoError(t, store.CreateAutomation(ctx, automation))
	require.NoError(t, store.CreateRun(ctx, &AutomationRun{
		ID: "run-removal", AutomationID: automation.ID, TriggerType: TriggerTypeManual,
		Status: RunStatusTaskCreated, TaskID: "task-removal", SessionID: "session-removal", TurnID: "turn-removal",
	}))
	insertTask(t, store, "task-removal", false)
	execTaskRunSQL(t, store,
		`INSERT INTO task_sessions (id, task_id, is_primary, state) VALUES ('session-removal', 'task-removal', 1, 'RUNNING')`)
	newTaskRunSubscriber(t, svc)
	changed := subscribeAutomationChanged(t, svc.eventBus)

	execTaskRunSQL(t, store, `UPDATE task_sessions SET state = 'CANCELLED' WHERE id = 'session-removal'`)
	publishTaskRunEvent(t, svc, events.TaskSessionStateChanged, map[string]any{
		"task_id": "task-removal", "session_id": "session-removal", "new_state": "CANCELLED",
	})
	requireAutomationChanged(t, changed, "ws-removal", automation.ID)

	execTaskRunSQL(t, store, `DELETE FROM task_sessions WHERE id = 'session-removal'`)
	publishTaskRunEvent(t, svc, events.SessionRemoved, map[string]any{
		"task_id": "task-removal", "session_id": "session-removal",
	})
	requireAutomationChanged(t, changed, "ws-removal", automation.ID)
	requireNoAutomationChanged(t, changed)
}
