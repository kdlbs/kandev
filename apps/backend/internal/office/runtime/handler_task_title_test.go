package runtime

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
)

func TestRuntimeHandler_CreateTaskReportsTitleLengthValidation(t *testing.T) {
	for _, tc := range []struct {
		name     string
		parentID string
		letter   string
	}{
		{name: "root", letter: "a"},
		{name: "child with multibyte title", parentID: "parent-1", letter: "é"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newRuntimeHandlerHarness(t, Capabilities{
				CanCreateTasks: true, CanCreateSubtasks: true,
			}.WithTaskScope("parent-1"))
			limit := taskservice.TaskTitleMaxLength
			overlong := strings.Repeat(tc.letter, limit+1)
			h.tasks.createErr = taskservice.ValidateTaskTitle(overlong)
			resp := h.request(t, http.MethodPost, "/runtime/tasks", map[string]interface{}{
				"title": overlong, "parent_id": tc.parentID,
			})
			if resp.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d; body=%s", resp.Code, http.StatusBadRequest, resp.Body.String())
			}
			var body struct {
				Error string `json:"error"`
			}
			if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			want := fmt.Sprintf("task titles must be %d characters or fewer", limit)
			if !strings.Contains(body.Error, want) {
				t.Fatalf("error = %q, want it to contain %q", body.Error, want)
			}
			assertDeniedRunEvent(t, h.runEvents, "create_task", "task", tc.parentID)
			h.runEvents.events = nil

			atLimit := strings.Repeat(tc.letter, limit)
			h.tasks.createErr = taskservice.ValidateTaskTitle(atLimit)
			resp = h.request(t, http.MethodPost, "/runtime/tasks", map[string]interface{}{
				"title": atLimit, "parent_id": tc.parentID,
			})
			if resp.Code != http.StatusCreated {
				t.Fatalf("retry status = %d, want %d; body=%s", resp.Code, http.StatusCreated, resp.Body.String())
			}
			assertActionRunEvent(t, h.runEvents, "create_task", "task", "task-created")
		})
	}
}
