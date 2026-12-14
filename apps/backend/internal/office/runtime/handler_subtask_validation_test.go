package runtime

import (
	"net/http"
	"strings"
	"testing"

	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
)

func TestRuntimeHandler_CreateSubtaskReportsValidation(t *testing.T) {
	for _, tc := range []struct {
		name       string
		path       string
		action     string
		parentID   string
		scope      []string
		targetID   string
		title      string
		serviceErr error
		want       string
		wantCalls  int
	}{
		{
			name: "empty title", path: "/runtime/tasks/task-1/subtasks",
			action: "create_subtask", scope: []string{"task-1"}, targetID: "task-1",
			want: "task title is required",
		},
		{
			name: "whitespace title", path: "/runtime/tasks/task-1/subtasks",
			action: "create_subtask", scope: []string{"task-1"}, targetID: "task-1",
			title: " \t", want: "task title is required",
		},
		{
			name: "nesting limit via signed parent fallback", path: "/runtime/tasks/task-1/subtasks",
			action: "create_subtask", scope: []string{"task-1"}, targetID: "task-1",
			title: "Child", serviceErr: taskservice.ErrSubtaskDepthExceeded,
			want: "maximum nesting depth is 1 for kanban tasks", wantCalls: 1,
		},
		{
			name: "nesting limit via explicit parent", path: "/runtime/tasks/task-1/subtasks",
			action: "create_subtask", parentID: "parent-2",
			scope: []string{"task-1", "parent-2"}, targetID: "parent-2",
			title: "Child", serviceErr: taskservice.ErrSubtaskDepthExceeded,
			want: "maximum nesting depth is 1 for kanban tasks", wantCalls: 1,
		},
		{
			name: "nesting limit via task endpoint", path: "/runtime/tasks",
			action: "create_task", scope: []string{"task-1"}, targetID: "task-1",
			title: "Child", serviceErr: taskservice.ErrSubtaskDepthExceeded,
			want: "maximum nesting depth is 1 for kanban tasks", wantCalls: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newRuntimeHandlerHarness(t, Capabilities{CanCreateSubtasks: true}.WithTaskScope(tc.scope...))
			h.tasks.createErr = tc.serviceErr
			payload := map[string]interface{}{"title": tc.title}
			if tc.parentID != "" {
				payload["parent_task_id"] = tc.parentID
			}
			if tc.path == "/runtime/tasks" {
				payload["parent_id"] = "task-1"
			}
			resp := h.request(t, http.MethodPost, tc.path, payload)
			if resp.Code != http.StatusBadRequest || !strings.Contains(resp.Body.String(), tc.want) {
				t.Fatalf("status = %d, body = %s; want HTTP 400 with %q", resp.Code, resp.Body.String(), tc.want)
			}
			if h.tasks.calls != tc.wantCalls {
				t.Fatalf("task creator called %d times, want %d", h.tasks.calls, tc.wantCalls)
			}
			assertDeniedRunEvent(t, h.runEvents, tc.action, "task", tc.targetID)
		})
	}
}
