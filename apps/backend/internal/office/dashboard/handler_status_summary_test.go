package dashboard_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/office/dashboard"
	"github.com/kdlbs/kandev/apps/backend/internal/task/statussummary"
)

type statusSummaryReaderStub struct {
	summaries map[string]*statussummary.TaskStatusSummary
	err       error
	ids       [][]string
}

func (s *statusSummaryReaderStub) LoadTaskStatusSummaries(
	_ context.Context,
	ids []string,
) (map[string]*statussummary.TaskStatusSummary, error) {
	s.ids = append(s.ids, append([]string(nil), ids...))
	if s.err != nil {
		return nil, s.err
	}
	loaded := make(map[string]*statussummary.TaskStatusSummary, len(ids))
	for _, id := range ids {
		if summary, ok := s.summaries[id]; ok {
			loaded[id] = summary
		}
	}
	return loaded, nil
}

func TestTaskListsAndSearchAttachStatusSummaries(t *testing.T) {
	type taskSummaryResult struct {
		ID            string                           `json:"id"`
		StatusSummary *statussummary.TaskStatusSummary `json:"statusSummary"`
	}

	deps := newTestDeps(t)
	insertTestTask(t, deps.db, "summary-1", "summary-ws", "Alpha", "in_progress", 3)
	insertTestTask(t, deps.db, "summary-2", "summary-ws", "Beta", "todo", 1)
	running := true
	reader := &statusSummaryReaderStub{summaries: map[string]*statussummary.TaskStatusSummary{
		"summary-1": {
			Revision:          4,
			UpdatedAt:         time.Date(2026, time.December, 1, 0, 0, 4, 0, time.UTC),
			HasRunningSession: &running,
		},
		"summary-2": {
			Revision:  5,
			UpdatedAt: time.Date(2026, time.December, 1, 0, 0, 5, 0, time.UTC),
		},
	}}
	deps.svc.SetTaskStatusSummaryReader(reader)

	for _, test := range []struct {
		name string
		path string
		want []string
	}{
		{name: "list", path: "/api/v1/office/workspaces/summary-ws/tasks", want: []string{"summary-1", "summary-2"}},
		{name: "filtered list", path: "/api/v1/office/workspaces/summary-ws/tasks?priority=high", want: []string{"summary-1"}},
		{name: "search", path: "/api/v1/office/workspaces/summary-ws/tasks/search?q=Alpha", want: []string{"summary-1"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, test.path, nil)
			response := httptest.NewRecorder()
			deps.router.ServeHTTP(response, req)
			if response.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d: %s", response.Code, response.Body.String())
			}

			var tasks []taskSummaryResult
			if test.name == "search" {
				var body dashboard.TaskSearchResponse
				if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
					t.Fatalf("decode search response: %v", err)
				}
				for _, task := range body.Tasks {
					tasks = append(tasks, taskSummaryResult{ID: task.ID, StatusSummary: task.StatusSummary})
				}
			} else {
				var body dashboard.TaskListResponse
				if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
					t.Fatalf("decode list response: %v", err)
				}
				for _, task := range body.Tasks {
					tasks = append(tasks, taskSummaryResult{ID: task.ID, StatusSummary: task.StatusSummary})
				}
			}

			if len(tasks) != len(test.want) {
				t.Fatalf("got %d tasks, want %d", len(tasks), len(test.want))
			}
			wantIDs := make(map[string]bool, len(test.want))
			for _, id := range test.want {
				wantIDs[id] = true
			}
			for _, task := range tasks {
				if !wantIDs[task.ID] {
					t.Errorf("unexpected task %s", task.ID)
				}
				if task.StatusSummary == nil {
					t.Errorf("task %s has no status summary", task.ID)
				}
			}
		})
	}

	if len(reader.ids) != 3 {
		t.Fatalf("summary reader calls = %d, want 3", len(reader.ids))
	}
}

func TestTaskStatusSummaryReadFailureAndEmptyListAreNonFatal(t *testing.T) {
	deps := newTestDeps(t)
	insertTestTask(t, deps.db, "summary-1", "summary-ws", "Alpha", "todo", 3)
	reader := &statusSummaryReaderStub{err: errors.New("summary store unavailable")}
	deps.svc.SetTaskStatusSummaryReader(reader)

	request := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		response := httptest.NewRecorder()
		deps.router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", response.Code, response.Body.String())
		}
		return response
	}

	var response dashboard.TaskListResponse
	if err := json.Unmarshal(request("/api/v1/office/workspaces/summary-ws/tasks").Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(response.Tasks) != 1 || response.Tasks[0].StatusSummary != nil {
		t.Fatalf("reader failure should return tasks without summaries: %+v", response.Tasks)
	}

	deps.svc.SetTaskStatusSummaryReader(nil)
	request("/api/v1/office/workspaces/summary-ws/tasks")

	reader.err = nil
	deps.svc.SetTaskStatusSummaryReader(reader)
	request("/api/v1/office/workspaces/empty/tasks")
	if len(reader.ids) != 1 || len(reader.ids[0]) != 1 {
		t.Fatalf("empty list should not call summary reader: %v", reader.ids)
	}
}
