package plugins

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

func dataSummaryTask(id, workspaceID, workflowID string, position int) *models.Task {
	return &models.Task{
		ID: id, WorkspaceID: workspaceID, WorkflowID: workflowID, WorkflowStepID: "step-1",
		Title: "Task " + id, Position: position,
		UpdatedAt: time.Date(2026, 12, 1, 12, 0, 0, 123, time.UTC),
	}
}

func dataExpectedOrder(tasks []*models.Task) []dataTask {
	sorted := append([]*models.Task{}, tasks...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Position != sorted[j].Position {
			return sorted[i].Position < sorted[j].Position
		}
		return sorted[i].ID < sorted[j].ID
	})
	out := make([]dataTask, 0, len(sorted))
	for _, task := range sorted {
		out = append(out, dataTask{
			ID: task.ID, Title: task.Title, WorkflowID: task.WorkflowID, StepID: task.WorkflowStepID,
			Version: task.UpdatedAt.UTC().Format(time.RFC3339Nano),
		})
	}
	return out
}

// seedDataSummaryTasks inserts tasks in reverse ID order, with three tasks
// sharing each position, so the handler must sort by position then ID.
func seedDataSummaryTasks(source *fakeDataViewSource, workspaceID, workflowID string, count int) []*models.Task {
	tasks := make([]*models.Task, 0, count)
	for i := 0; i < count; i++ {
		tasks = append(tasks, dataSummaryTask(fmt.Sprintf("task-%02d", i), workspaceID, workflowID, i/3))
	}
	for i := len(tasks) - 1; i >= 0; i-- {
		source.addTask(tasks[i])
	}
	return tasks
}

func dataFetchTasks(t *testing.T, router http.Handler, query string) (dataPage[dataTask], *httptest.ResponseRecorder) {
	t.Helper()
	resp := dataGet(router, dataPath(dataResourceTasks, query))
	var body struct {
		Value dataPage[dataTask] `json:"value"`
	}
	if resp.Code == http.StatusOK {
		require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &body), resp.Body.String())
	}
	return body.Value, resp
}

func TestSummaryScopeTasksPaginateInStableOrder(t *testing.T) {
	svc, source := newDataTestService(t)
	addDataPlugin(svc, StatusActive, dataResourceTasks)
	tasks := seedDataSummaryTasks(source, "ws-1", "wf-1", 51)
	ephemeral := dataSummaryTask("task-eph", "ws-1", "wf-1", 0)
	ephemeral.IsEphemeral = true
	source.addTask(ephemeral)
	source.addTask(dataSummaryTask("task-other-wf", "ws-1", "wf-2", 0))
	source.addTask(dataSummaryTask("task-other-ws", "ws-2", "wf-1", 0))
	router := dataRouterAs(t, svc, dataUser("user-a"))
	expected := dataExpectedOrder(tasks)

	first, resp := dataFetchTasks(t, router, "workspace_id=ws-1&workflow_id=wf-1")
	require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
	require.Len(t, first.Items, 50)
	require.Equal(t, expected[:50], first.Items)
	require.NotEmpty(t, first.Next)

	second, resp := dataFetchTasks(t, router, "workspace_id=ws-1&workflow_id=wf-1&cursor="+url.QueryEscape(first.Next))
	require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
	require.Len(t, second.Items, 1)
	require.Equal(t, expected[50:], second.Items)
	require.Empty(t, second.Next)

	seen := map[string]bool{}
	for _, item := range append(first.Items, second.Items...) {
		require.False(t, seen[item.ID], "duplicate item %s", item.ID)
		seen[item.ID] = true
	}
	require.Len(t, seen, 51)
}

func TestSummaryScopeTasksCursorBoundToMembership(t *testing.T) {
	t.Run("new task invalidates cursor", func(t *testing.T) {
		svc, source := newDataTestService(t)
		addDataPlugin(svc, StatusActive, dataResourceTasks)
		seedDataSummaryTasks(source, "ws-1", "wf-1", 51)
		router := dataRouterAs(t, svc, dataUser("user-a"))
		first, resp := dataFetchTasks(t, router, "workspace_id=ws-1&workflow_id=wf-1")
		require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
		require.NotEmpty(t, first.Next)

		source.addTask(dataSummaryTask("task-new", "ws-1", "wf-1", 100))
		_, resp = dataFetchTasks(t, router, "workspace_id=ws-1&workflow_id=wf-1&cursor="+url.QueryEscape(first.Next))
		requireDataCode(t, resp, http.StatusBadRequest, dataCodeInvalidCursor)
	})

	t.Run("reordered task invalidates cursor", func(t *testing.T) {
		svc, source := newDataTestService(t)
		addDataPlugin(svc, StatusActive, dataResourceTasks)
		tasks := seedDataSummaryTasks(source, "ws-1", "wf-1", 51)
		router := dataRouterAs(t, svc, dataUser("user-a"))
		first, resp := dataFetchTasks(t, router, "workspace_id=ws-1&workflow_id=wf-1")
		require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
		require.NotEmpty(t, first.Next)

		tasks[50].Position = -1
		_, resp = dataFetchTasks(t, router, "workspace_id=ws-1&workflow_id=wf-1&cursor="+url.QueryEscape(first.Next))
		requireDataCode(t, resp, http.StatusBadRequest, dataCodeInvalidCursor)
	})
}

func TestSummaryScopeTasksCursorBoundToScope(t *testing.T) {
	svc, source := newDataTestService(t)
	addDataPlugin(svc, StatusActive, dataResourceTasks)
	tasks := seedDataSummaryTasks(source, "ws-1", "wf-1", 51)
	// Mirror the same IDs, positions and order into another workspace and
	// workflow so only the cursor scope differs between the requests.
	for _, task := range tasks {
		copyWS := *task
		copyWS.WorkspaceID = "ws-2"
		source.tasksByWorkspace["ws-2"] = append(source.tasksByWorkspace["ws-2"], &copyWS)
		copyWF := *task
		copyWF.WorkflowID = "wf-2"
		source.tasksByWorkspace["ws-1"] = append(source.tasksByWorkspace["ws-1"], &copyWF)
	}
	router := dataRouterAs(t, svc, dataUser("user-a"))
	first, resp := dataFetchTasks(t, router, "workspace_id=ws-1&workflow_id=wf-1")
	require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
	require.NotEmpty(t, first.Next)
	cursor := url.QueryEscape(first.Next)

	cases := map[string]struct {
		router http.Handler
		query  string
	}{
		"other workspace":  {router: router, query: "workspace_id=ws-2&workflow_id=wf-1&cursor=" + cursor},
		"other viewer":     {router: dataRouterAs(t, svc, dataUser("user-b")), query: "workspace_id=ws-1&workflow_id=wf-1&cursor=" + cursor},
		"other workflow":   {router: router, query: "workspace_id=ws-1&workflow_id=wf-2&cursor=" + cursor},
		"garbage cursor":   {router: router, query: "workspace_id=ws-1&workflow_id=wf-1&cursor=not-a-cursor"},
		"oversized cursor": {router: router, query: "workspace_id=ws-1&workflow_id=wf-1&cursor=" + strings.Repeat("a", 600)},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, resp := dataFetchTasks(t, tc.router, tc.query)
			requireDataCode(t, resp, http.StatusBadRequest, dataCodeInvalidCursor)
		})
	}
}

func TestSummaryScopeTasksForeignWorkflowIsEmpty(t *testing.T) {
	svc, source := newDataTestService(t)
	addDataPlugin(svc, StatusActive, dataResourceTasks)
	seedDataSummaryTasks(source, "ws-1", "wf-1", 3)
	router := dataRouterAs(t, svc, dataUser("user-a"))

	for name, query := range map[string]string{
		"foreign workflow": "workspace_id=ws-1&workflow_id=wf-foreign",
		"missing workflow": "workspace_id=ws-1",
	} {
		t.Run(name, func(t *testing.T) {
			_, resp := dataFetchTasks(t, router, query)
			require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
			require.JSONEq(t, `{"value":{"items":[]}}`, resp.Body.String())
		})
	}
}

func TestSummaryScopeSessionsNewestFirst(t *testing.T) {
	svc, source := newDataTestService(t)
	addDataPlugin(svc, StatusActive, dataResourceTasks, dataResourceSessions)
	source.addTask(dataSummaryTask("task-1", "ws-1", "wf-1", 0))
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	source.addSession(&models.TaskSession{
		ID: "session-old", TaskID: "task-1", StartedAt: base, State: models.TaskSessionStateRunning,
		AgentProfileSnapshot: map[string]interface{}{"name": "Old"},
	})
	source.addSession(&models.TaskSession{
		ID: "session-tie-b", TaskID: "task-1", StartedAt: base.Add(2 * time.Hour), State: models.TaskSessionStateFailed,
		AgentProfileSnapshot: map[string]interface{}{"agent_display_name": "Tie B"},
	})
	source.addSession(&models.TaskSession{
		ID: "session-tie-a", TaskID: "task-1", StartedAt: base.Add(2 * time.Hour), State: models.TaskSessionStateWaitingForInput,
	})
	source.addSession(&models.TaskSession{
		ID: "session-mid", TaskID: "task-1", StartedAt: base.Add(time.Hour), State: models.TaskSessionState("WEIRD_STATE"),
	})
	source.sessionsByTask["task-1"] = append(source.sessionsByTask["task-1"], &models.TaskSession{
		ID: "session-stray", TaskID: "task-other", StartedAt: base.Add(3 * time.Hour),
	})
	router := dataRouterAs(t, svc, dataUser("user-a"))

	resp := dataGet(router, dataPath(dataResourceSessions, "workspace_id=ws-1&task_id=task-1"))
	require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
	var body struct {
		Value dataPage[dataSession] `json:"value"`
	}
	require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &body))
	require.Equal(t, []dataSession{
		{ID: "session-tie-a", TaskID: "task-1", AgentLabel: "", State: "WAITING_FOR_INPUT"},
		{ID: "session-tie-b", TaskID: "task-1", AgentLabel: "Tie B", State: "FAILED"},
		{ID: "session-mid", TaskID: "task-1", AgentLabel: "", State: "UNKNOWN"},
		{ID: "session-old", TaskID: "task-1", AgentLabel: "Old", State: "RUNNING"},
	}, body.Value.Items)
	require.Empty(t, body.Value.Next)
}

func TestSummaryScopeSessionsForeignOrEphemeralTask(t *testing.T) {
	svc, source := newDataTestService(t)
	addDataPlugin(svc, StatusActive, dataResourceTasks, dataResourceSessions)
	source.addTask(dataSummaryTask("task-foreign", "ws-2", "wf-2", 0))
	ephemeral := dataSummaryTask("task-eph", "ws-1", "wf-1", 0)
	ephemeral.IsEphemeral = true
	source.addTask(ephemeral)
	source.addSession(&models.TaskSession{ID: "session-foreign", TaskID: "task-foreign", StartedAt: time.Now()})
	source.addSession(&models.TaskSession{ID: "session-eph", TaskID: "task-eph", StartedAt: time.Now()})
	router := dataRouterAs(t, svc, dataUser("user-a"))

	for name, taskID := range map[string]string{
		"foreign task":   "task-foreign",
		"ephemeral task": "task-eph",
		"unknown task":   "task-missing",
		"empty task":     "",
	} {
		t.Run(name, func(t *testing.T) {
			before := source.listSessionsCalls
			resp := dataGet(router, dataPath(dataResourceSessions, "workspace_id=ws-1&task_id="+taskID))
			require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
			require.JSONEq(t, `{"value":{"items":[]}}`, resp.Body.String())
			require.Equal(t, before, source.listSessionsCalls)
		})
	}
}

func TestSummaryScopeOpenTarget(t *testing.T) {
	svc, source := newDataTestService(t)
	addDataPlugin(svc, StatusActive, dataResourceTasks, dataResourceSessions)
	source.addTask(dataSummaryTask("task-1", "ws-1", "wf-1", 0))
	source.addTask(dataSummaryTask("task-2", "ws-1", "wf-1", 1))
	ephemeral := dataSummaryTask("task-eph", "ws-1", "wf-1", 2)
	ephemeral.IsEphemeral = true
	source.addTask(ephemeral)
	source.addTask(dataSummaryTask("task-foreign", "ws-2", "wf-1", 0))
	for _, session := range []*models.TaskSession{
		{ID: "session-1", TaskID: "task-1"},
		{ID: "session-2", TaskID: "task-2"},
		{ID: "session-eph", TaskID: "task-eph"},
		{ID: "session-foreign", TaskID: "task-foreign"},
	} {
		source.addSession(session)
	}
	router := dataRouterAs(t, svc, dataUser("user-a"))

	for name, tc := range map[string]struct{ query, want string }{
		"task only":          {"workspace_id=ws-1&task_id=task-1", "ok"},
		"matching session":   {"workspace_id=ws-1&task_id=task-1&session_id=session-1", "ok"},
		"session other task": {"workspace_id=ws-1&task_id=task-1&session_id=session-2", "unavailable"},
		"missing session":    {"workspace_id=ws-1&task_id=task-1&session_id=session-missing", "unavailable"},
		"foreign session":    {"workspace_id=ws-1&task_id=task-1&session_id=session-foreign", "unavailable"},
		"ephemeral task":     {"workspace_id=ws-1&task_id=task-eph", "unavailable"},
		"foreign task":       {"workspace_id=ws-1&task_id=task-foreign", "unavailable"},
		"unknown task":       {"workspace_id=ws-1&task_id=task-missing", "unavailable"},
		"empty task":         {"workspace_id=ws-1&task_id=", "unavailable"},
	} {
		t.Run(name, func(t *testing.T) {
			resp := dataGet(router, dataPath("open-target", tc.query))
			require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
			require.JSONEq(t, `{"value":"`+tc.want+`"}`, resp.Body.String())
		})
	}
}

func TestSummaryScopeRequiresReadGrants(t *testing.T) {
	cases := []struct {
		name    string
		status  string
		reads   []string
		path    string
		allowed bool
	}{
		{"tasks list without tasks read", StatusActive, []string{dataResourceSessions}, dataPath(dataResourceTasks, "workspace_id=ws-1&workflow_id=wf-1"), false},
		{"sessions without tasks read", StatusActive, []string{dataResourceSessions}, dataPath(dataResourceSessions, "workspace_id=ws-1&task_id=task-1"), false},
		{"open target without tasks read", StatusActive, []string{dataResourceSessions}, dataPath("open-target", "workspace_id=ws-1&task_id=task-1"), false},
		{"sessions without sessions read", StatusActive, []string{dataResourceTasks}, dataPath(dataResourceSessions, "workspace_id=ws-1&task_id=task-1"), false},
		{"open session without sessions read", StatusActive, []string{dataResourceTasks}, dataPath("open-target", "workspace_id=ws-1&task_id=task-1&session_id=session-1"), false},
		{"open task with tasks read", StatusActive, []string{dataResourceTasks}, dataPath("open-target", "workspace_id=ws-1&task_id=task-1"), true},
		{"inactive plugin", StatusDisabled, []string{dataResourceTasks, dataResourceSessions}, dataPath(dataResourceTasks, "workspace_id=ws-1&workflow_id=wf-1"), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, source := newDataTestService(t)
			addDataPlugin(svc, tc.status, tc.reads...)
			source.addTask(dataSummaryTask("task-1", "ws-1", "wf-1", 0))
			source.addSession(&models.TaskSession{ID: "session-1", TaskID: "task-1"})
			router := dataRouterAs(t, svc, dataUser("user-a"))

			resp := dataGet(router, tc.path)
			if tc.allowed {
				require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
				require.JSONEq(t, `{"value":"ok"}`, resp.Body.String())
				return
			}
			requireDataCode(t, resp, http.StatusForbidden, dataCodeDenied)
		})
	}
}

func TestSummaryScopeBackendErrorsAreUnavailable(t *testing.T) {
	t.Run("task listing", func(t *testing.T) {
		svc, source := newDataTestService(t)
		addDataPlugin(svc, StatusActive, dataResourceTasks)
		source.listTasksErr = errors.New("task store down")
		resp := dataGet(dataRouterAs(t, svc, dataUser("user-a")), dataPath(dataResourceTasks, "workspace_id=ws-1&workflow_id=wf-1"))
		requireDataCode(t, resp, http.StatusServiceUnavailable, dataCodeUnavailable)
	})
	t.Run("task lookup", func(t *testing.T) {
		svc, source := newDataTestService(t)
		addDataPlugin(svc, StatusActive, dataResourceTasks)
		source.getTaskErr = errors.New("task store down")
		resp := dataGet(dataRouterAs(t, svc, dataUser("user-a")), dataPath("open-target", "workspace_id=ws-1&task_id=task-1"))
		requireDataCode(t, resp, http.StatusServiceUnavailable, dataCodeUnavailable)
	})
	t.Run("session listing", func(t *testing.T) {
		svc, source := newDataTestService(t)
		addDataPlugin(svc, StatusActive, dataResourceTasks, dataResourceSessions)
		source.addTask(dataSummaryTask("task-1", "ws-1", "wf-1", 0))
		source.listSessionsErr = errors.New("session store down")
		resp := dataGet(dataRouterAs(t, svc, dataUser("user-a")), dataPath(dataResourceSessions, "workspace_id=ws-1&task_id=task-1"))
		requireDataCode(t, resp, http.StatusServiceUnavailable, dataCodeUnavailable)
	})
}
