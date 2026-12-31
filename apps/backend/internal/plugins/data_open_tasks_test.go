package plugins

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	taskrepo "github.com/kandev/kandev/internal/task/repository/repoerrors"
	taskservice "github.com/kandev/kandev/internal/task/service"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func openTask(id, workspaceID, workflowID, stepID string, updated time.Time) *models.Task {
	return &models.Task{
		ID: id, WorkspaceID: workspaceID, WorkflowID: workflowID, WorkflowStepID: stepID,
		Title: "Task " + id, State: v1.TaskStateInProgress, UpdatedAt: updated,
	}
}

func openTestWorkspace(source *fakeDataViewSource, workspaceID string, workflowIDs ...string) {
	for i, id := range workflowIDs {
		source.addWorkflow(&models.Workflow{ID: id, WorkspaceID: workspaceID, SortOrder: i})
	}
}

func dataFetchOpenTasks(
	t *testing.T, router http.Handler, query string,
) (dataOpenTasks, *httptest.ResponseRecorder) {
	t.Helper()
	resp := dataGet(router, dataPath(dataResourceTasks, "workspace_id=ws-1&view=open&"+query))
	var body struct {
		Value dataOpenTasks `json:"value"`
	}
	if resp.Code == http.StatusOK {
		require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &body), resp.Body.String())
	}
	return body.Value, resp
}

func keysOf[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	return keys
}

func TestOpenTasksExactJSONKeys(t *testing.T) {
	svc, source := newDataTestService(t)
	addDataPlugin(svc, StatusActive, dataResourceTasks, dataResourceSessions)
	openTestWorkspace(source, "ws-1", "wf-1")
	source.steps["step-1"] = fakeWorkflowStep{name: "In progress", order: 2}
	source.workflowStepsByID["wf-1"] = []taskservice.WorkflowStepSummary{
		{Name: "Backlog", Order: 0},
		{Name: "In progress", Order: 2},
	}
	now := time.Date(2026, 12, 1, 12, 0, 0, 123, time.UTC)
	source.addTask(openTask("task-1", "ws-1", "wf-1", "step-1", now))
	source.addSession(&models.TaskSession{ID: "s-1", TaskID: "task-1", State: models.TaskSessionStateRunning})
	router := dataRouterAs(t, svc, dataUser("user-a"))

	resp := dataGet(router, dataPath(dataResourceTasks, "workspace_id=ws-1&view=open"))
	require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
	var raw struct {
		Value struct {
			Items []map[string]any `json:"items"`
			Total int              `json:"total"`
			Steps []map[string]any `json:"steps"`
		} `json:"value"`
	}
	var valueMap map[string]map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &valueMap))
	require.ElementsMatch(t, []string{"items", "total", "steps"}, keysOf(valueMap["value"]))
	require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &raw))
	require.Equal(t, 1, raw.Value.Total)
	require.Equal(t, []map[string]any{
		{"name": "Backlog", "order": float64(0)},
		{"name": "In progress", "order": float64(2)},
	}, raw.Value.Steps)
	for _, step := range raw.Value.Steps {
		require.ElementsMatch(t, []string{"name", "order"}, keysOf(step))
	}
	require.Len(t, raw.Value.Items, 1)
	keys := make([]string, 0, len(raw.Value.Items[0]))
	for key := range raw.Value.Items[0] {
		keys = append(keys, key)
	}
	require.ElementsMatch(t, []string{
		"id", "title", "workflowId", "stepId", "version",
		"state", "stepName", "stepOrder", "activity",
	}, keys)
	require.Equal(t, map[string]any{
		"id": "task-1", "title": "Task task-1", "workflowId": "wf-1", "stepId": "step-1",
		"version": now.Format(time.RFC3339Nano), "state": "IN_PROGRESS",
		"stepName": "In progress", "stepOrder": float64(2), "activity": "working",
	}, raw.Value.Items[0])
}

func TestOpenTasksExcludesClosedHiddenAndForeign(t *testing.T) {
	svc, source := newDataTestService(t)
	addDataPlugin(svc, StatusActive, dataResourceTasks, dataResourceSessions)
	openTestWorkspace(source, "ws-1", "wf-1")
	source.addWorkflow(&models.Workflow{ID: "wf-hidden", WorkspaceID: "ws-1", Hidden: true})
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	source.addTask(openTask("keep", "ws-1", "wf-1", "step-1", now))

	completed := openTask("completed", "ws-1", "wf-1", "step-1", now)
	completed.State = v1.TaskStateCompleted
	cancelled := openTask("cancelled", "ws-1", "wf-1", "step-1", now)
	cancelled.State = v1.TaskStateCancelled
	archived := openTask("archived", "ws-1", "wf-1", "step-1", now)
	archived.ArchivedAt = &now
	ephemeral := openTask("ephemeral", "ws-1", "wf-1", "step-1", now)
	ephemeral.IsEphemeral = true
	config := openTask("config", "ws-1", "wf-1", "step-1", now)
	config.Metadata = map[string]interface{}{"config_mode": true}
	hidden := openTask("hidden", "ws-1", "wf-hidden", "step-1", now)
	foreign := openTask("foreign", "ws-2", "wf-1", "step-1", now)
	for _, task := range []*models.Task{completed, cancelled, archived, ephemeral, config, hidden, foreign} {
		source.addTask(task)
	}
	router := dataRouterAs(t, svc, dataUser("user-a"))

	value, resp := dataFetchOpenTasks(t, router, "")
	require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
	require.Equal(t, 1, value.Total)
	require.Len(t, value.Items, 1)
	require.Equal(t, "keep", value.Items[0].ID)
	require.Equal(t, []bool{false}, source.includeHiddenAsked)
}

func TestOpenTasksOrderLimitAndTotal(t *testing.T) {
	svc, source := newDataTestService(t)
	addDataPlugin(svc, StatusActive, dataResourceTasks, dataResourceSessions)
	openTestWorkspace(source, "ws-1", "wf-1")
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for i := 0; i < 60; i++ {
		source.addTask(openTask(fmt.Sprintf("task-%02d", i), "ws-1", "wf-1", "step-1", base.Add(time.Duration(i%5)*time.Minute)))
	}
	router := dataRouterAs(t, svc, dataUser("user-a"))

	value, resp := dataFetchOpenTasks(t, router, "")
	require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
	require.Equal(t, 60, value.Total)
	require.Len(t, value.Items, 50)
	// Newest first, and equal timestamps break ties by ID ascending.
	for i := 1; i < len(value.Items); i++ {
		prev, cur := value.Items[i-1], value.Items[i]
		require.True(t, prev.Version >= cur.Version, "order at %d", i)
		if prev.Version == cur.Version {
			require.Less(t, prev.ID, cur.ID)
		}
	}
	require.Equal(t, "task-04", value.Items[0].ID)

	for name, tc := range map[string]struct {
		query string
		want  int
	}{
		"below minimum clamps": {"limit=10", 50},
		"negative clamps":      {"limit=-3", 50},
		"invalid defaults":     {"limit=abc", 50},
		"empty defaults":       {"limit=", 50},
		"exact minimum":        {"limit=50", 50},
		"above minimum":        {"limit=55", 55},
		"maximum":              {"limit=200", 60},
		"above maximum clamps": {"limit=500", 60},
	} {
		t.Run(name, func(t *testing.T) {
			got, resp := dataFetchOpenTasks(t, router, tc.query)
			require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
			require.Equal(t, 60, got.Total)
			require.Len(t, got.Items, tc.want)
		})
	}
}

func TestOpenTasksClampsLimitToTwoHundred(t *testing.T) {
	svc, source := newDataTestService(t)
	addDataPlugin(svc, StatusActive, dataResourceTasks, dataResourceSessions)
	openTestWorkspace(source, "ws-1", "wf-1")
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for i := 0; i < 230; i++ {
		source.addTask(openTask(fmt.Sprintf("task-%03d", i), "ws-1", "wf-1", "step-1", base.Add(time.Duration(i)*time.Second)))
	}
	router := dataRouterAs(t, svc, dataUser("user-a"))

	got, resp := dataFetchOpenTasks(t, router, "limit=500")
	require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
	require.Equal(t, 230, got.Total)
	require.Len(t, got.Items, 200)
}

func TestOpenTasksRequiresGrantsAndWorkspace(t *testing.T) {
	cases := []struct {
		name   string
		reads  []string
		status string
	}{
		{"tasks only", []string{dataResourceTasks}, StatusActive},
		{"sessions only", []string{dataResourceSessions}, StatusActive},
		{"no reads", nil, StatusActive},
		{"inactive", []string{dataResourceTasks, dataResourceSessions}, StatusDisabled},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, source := newDataTestService(t)
			addDataPlugin(svc, tc.status, tc.reads...)
			openTestWorkspace(source, "ws-1", "wf-1")
			router := dataRouterAs(t, svc, dataUser("user-a"))
			resp := dataGet(router, dataPath(dataResourceTasks, "workspace_id=ws-1&view=open"))
			requireDataCode(t, resp, http.StatusForbidden, dataCodeDenied)
		})
	}

	t.Run("denied workspace", func(t *testing.T) {
		svc, source := newDataTestService(t)
		addDataPlugin(svc, StatusActive, dataResourceTasks, dataResourceSessions)
		source.workspaceErrors["ws-1"] = taskservice.ErrForbidden
		router := dataRouterAs(t, svc, dataUser("user-a"))
		_, resp := dataFetchOpenTasks(t, router, "")
		requireDataCode(t, resp, http.StatusForbidden, dataCodeDenied)
	})

	t.Run("missing workspace", func(t *testing.T) {
		svc, source := newDataTestService(t)
		addDataPlugin(svc, StatusActive, dataResourceTasks, dataResourceSessions)
		source.workspaceErrors["ws-1"] = taskrepo.ErrWorkspaceNotFound
		router := dataRouterAs(t, svc, dataUser("user-a"))
		_, resp := dataFetchOpenTasks(t, router, "")
		requireDataCode(t, resp, http.StatusForbidden, dataCodeDenied)
	})
}

func TestOpenTasksStepsSessionsAndTitle(t *testing.T) {
	svc, source := newDataTestService(t)
	addDataPlugin(svc, StatusActive, dataResourceTasks, dataResourceSessions)
	openTestWorkspace(source, "ws-1", "wf-1")
	source.steps["step-1"] = fakeWorkflowStep{name: "Todo", order: 0}
	source.steps["step-3"] = fakeWorkflowStep{name: "Review", order: 2}
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	longTitle := strings.Repeat("é", 205)
	first := openTask("task-1", "ws-1", "wf-1", "step-1", now.Add(time.Hour))
	first.Title = longTitle
	second := openTask("task-2", "ws-1", "wf-1", "step-1", now)
	third := openTask("task-3", "ws-1", "wf-1", "step-3", now)
	missing := openTask("task-4", "ws-1", "wf-1", "step-missing", now)
	noStep := openTask("task-5", "ws-1", "wf-1", "", now)
	for _, task := range []*models.Task{first, second, third, missing, noStep} {
		source.addTask(task)
	}
	router := dataRouterAs(t, svc, dataUser("user-a"))

	value, resp := dataFetchOpenTasks(t, router, "")
	require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
	require.Len(t, value.Items, 5)
	byID := map[string]dataOpenTask{}
	for _, item := range value.Items {
		byID[item.ID] = item
	}
	require.Equal(t, string([]rune(longTitle)[:200]), byID["task-1"].Title)
	require.Len(t, []rune(byID["task-1"].Title), 200)
	require.Equal(t, "Todo", byID["task-1"].StepName)
	require.Equal(t, 0, byID["task-1"].StepOrder)
	require.Equal(t, "Review", byID["task-3"].StepName)
	require.Equal(t, 2, byID["task-3"].StepOrder)
	require.Equal(t, "", byID["task-4"].StepName)
	require.Equal(t, 0, byID["task-4"].StepOrder)
	require.Equal(t, "", byID["task-5"].StepName)
	require.Equal(t, 0, byID["task-5"].StepOrder)
	require.Equal(t, []string{"step-1", "step-3", "step-missing"}, source.stepLookups)
	require.Equal(t, 1, source.batchSessionsCalls)
}

func TestOpenTasksActivityRules(t *testing.T) {
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	cases := map[string]struct {
		sessions []*models.TaskSession
		activity map[string]v1.ForegroundActivity
		want     string
	}{
		"none": {want: ""},
		"idle only": {
			sessions: []*models.TaskSession{{ID: "s1", State: models.TaskSessionStateIdle}}, want: "",
		},
		"completed only": {
			sessions: []*models.TaskSession{{ID: "s1", State: models.TaskSessionStateCompleted}}, want: "",
		},
		"running": {
			sessions: []*models.TaskSession{{ID: "s1", State: models.TaskSessionStateRunning}}, want: "working",
		},
		"starting": {
			sessions: []*models.TaskSession{{ID: "s1", State: models.TaskSessionStateStarting}}, want: "working",
		},
		"waiting": {
			sessions: []*models.TaskSession{{ID: "s1", State: models.TaskSessionStateWaitingForInput}}, want: "waiting",
		},
		"running beats waiting": {
			sessions: []*models.TaskSession{
				{ID: "s1", State: models.TaskSessionStateWaitingForInput},
				{ID: "s2", State: models.TaskSessionStateRunning},
			},
			want: "working",
		},
		"background beats running": {
			sessions: []*models.TaskSession{
				{ID: "s1", State: models.TaskSessionStateWaitingForInput},
				{ID: "s2", State: models.TaskSessionStateRunning},
			},
			activity: map[string]v1.ForegroundActivity{"s1": v1.ForegroundActivityBackground},
			want:     "background",
		},
		"generating is working": {
			sessions: []*models.TaskSession{{ID: "s1", State: models.TaskSessionStateRunning}},
			activity: map[string]v1.ForegroundActivity{"s1": v1.ForegroundActivityGenerating},
			want:     "working",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			svc, source := newDataTestService(t)
			addDataPlugin(svc, StatusActive, dataResourceTasks, dataResourceSessions)
			openTestWorkspace(source, "ws-1", "wf-1")
			source.addTask(openTask("task-1", "ws-1", "wf-1", "step-1", base))
			for _, session := range tc.sessions {
				session.TaskID = "task-1"
				source.addSession(session)
				if tc.activity != nil {
					source.activityBySession[session.ID] = tc.activity[session.ID]
				}
			}
			router := dataRouterAs(t, svc, dataUser("user-a"))
			value, resp := dataFetchOpenTasks(t, router, "")
			require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
			require.Len(t, value.Items, 1)
			require.Equal(t, tc.want, value.Items[0].Activity)
		})
	}
}

func TestOpenTasksSourceErrorsAreUnavailable(t *testing.T) {
	cases := map[string]func(*fakeDataViewSource){
		"workflows": func(source *fakeDataViewSource) {
			source.listWorkflowsErr = errors.New("workflow store down")
		},
		"tasks": func(source *fakeDataViewSource) {
			source.listTasksErr = errors.New("task store down")
		},
		"sessions": func(source *fakeDataViewSource) {
			source.batchSessionsErr = errors.New("session store down")
		},
		"steps": func(source *fakeDataViewSource) {
			openTestWorkspace(source, "ws-1", "wf-1")
			source.addTask(openTask("task-1", "ws-1", "wf-1", "step-1", time.Now()))
			source.stepErr = errors.New("workflow store down")
		},
		"workflow step list": func(source *fakeDataViewSource) {
			openTestWorkspace(source, "ws-1", "wf-1")
			source.addTask(openTask("task-1", "ws-1", "wf-1", "step-1", time.Now()))
			source.listWorkflowStepsErr = errors.New("workflow store down")
		},
	}
	for name, breakSource := range cases {
		t.Run(name, func(t *testing.T) {
			svc, source := newDataTestService(t)
			addDataPlugin(svc, StatusActive, dataResourceTasks, dataResourceSessions)
			openTestWorkspace(source, "ws-1", "wf-1")
			breakSource(source)
			router := dataRouterAs(t, svc, dataUser("user-a"))
			_, resp := dataFetchOpenTasks(t, router, "")
			requireDataCode(t, resp, http.StatusServiceUnavailable, dataCodeUnavailable)
		})
	}
}

func TestOpenTasksStepsComeFromVisibleWorkflowsWithKeptTasks(t *testing.T) {
	svc, source := newDataTestService(t)
	addDataPlugin(svc, StatusActive, dataResourceTasks, dataResourceSessions)
	openTestWorkspace(source, "ws-1", "wf-1", "wf-empty")
	source.addWorkflow(&models.Workflow{ID: "wf-hidden", WorkspaceID: "ws-1", Hidden: true})
	source.workflowStepsByID["wf-1"] = []taskservice.WorkflowStepSummary{
		{Name: "Backlog", Order: 0}, {Name: "Review", Order: 1},
	}
	source.workflowStepsByID["wf-empty"] = []taskservice.WorkflowStepSummary{
		{Name: "Never", Order: 0},
	}
	source.workflowStepsByID["wf-hidden"] = []taskservice.WorkflowStepSummary{
		{Name: "Hidden", Order: 0},
	}
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	source.addTask(openTask("task-1", "ws-1", "wf-1", "step-1", now))
	closed := openTask("closed", "ws-1", "wf-empty", "step-2", now)
	closed.State = v1.TaskStateCompleted
	source.addTask(closed)
	hidden := openTask("hidden", "ws-1", "wf-hidden", "step-3", now)
	source.addTask(hidden)
	router := dataRouterAs(t, svc, dataUser("user-a"))

	value, resp := dataFetchOpenTasks(t, router, "")
	require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
	require.Equal(t, []dataOpenStep{
		{Name: "Backlog", Order: 0},
		{Name: "Review", Order: 1},
	}, value.Steps)
	require.Equal(t, []string{"wf-1"}, source.workflowStepListCalls)
	require.Equal(t, "", value.Items[0].StepName)
	require.Equal(t, 0, value.Items[0].StepOrder)
}

func TestOpenTasksStepsMissingGetterIsEmpty(t *testing.T) {
	svc, source := newDataTestService(t)
	addDataPlugin(svc, StatusActive, dataResourceTasks, dataResourceSessions)
	openTestWorkspace(source, "ws-1", "wf-1")
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	source.addTask(openTask("task-1", "ws-1", "wf-1", "step-1", now))
	router := dataRouterAs(t, svc, dataUser("user-a"))
	resp := dataGet(router, dataPath(dataResourceTasks, "workspace_id=ws-1&view=open"))
	require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
	require.JSONEq(t, `{"value":{"items":[{"id":"task-1","title":"Task task-1","workflowId":"wf-1","stepId":"step-1","version":"2026-12-01T12:00:00Z","state":"IN_PROGRESS","stepName":"","stepOrder":0,"activity":""}],"total":1,"steps":[]}}`, resp.Body.String())
}

func TestOpenTasksKeepsTaskInCompletingStep(t *testing.T) {
	svc, source := newDataTestService(t)
	addDataPlugin(svc, StatusActive, dataResourceTasks, dataResourceSessions)
	openTestWorkspace(source, "ws-1", "wf-1")
	source.steps["step-done"] = fakeWorkflowStep{name: "Done", order: 1}
	source.workflowStepsByID["wf-1"] = []taskservice.WorkflowStepSummary{{Name: "Backlog", Order: 0}}
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	source.addTask(openTask("task-open", "ws-1", "wf-1", "step-done", now))
	router := dataRouterAs(t, svc, dataUser("user-a"))

	value, resp := dataFetchOpenTasks(t, router, "")
	require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
	require.Equal(t, 1, value.Total)
	require.Len(t, value.Items, 1)
	require.Equal(t, "task-open", value.Items[0].ID)
	require.Equal(t, "Done", value.Items[0].StepName)
	require.Equal(t, 1, value.Items[0].StepOrder)
	require.Equal(t, []dataOpenStep{{Name: "Backlog", Order: 0}}, value.Steps)
}

func TestOpenTasksEmptyListIsNotNull(t *testing.T) {
	svc, source := newDataTestService(t)
	addDataPlugin(svc, StatusActive, dataResourceTasks, dataResourceSessions)
	openTestWorkspace(source, "ws-1", "wf-1")
	router := dataRouterAs(t, svc, dataUser("user-a"))
	resp := dataGet(router, dataPath(dataResourceTasks, "workspace_id=ws-1&view=open"))
	require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
	require.JSONEq(t, `{"value":{"items":[],"total":0,"steps":[]}}`, resp.Body.String())
	require.Equal(t, 1, source.batchSessionsCalls, "one session batch for the slice")
}

func TestOpenTasksViewAbsentKeepsPagedListing(t *testing.T) {
	svc, source := newDataTestService(t)
	addDataPlugin(svc, StatusActive, dataResourceTasks, dataResourceSessions)
	openTestWorkspace(source, "ws-1", "wf-1")
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	source.addTask(openTask("task-1", "ws-1", "wf-1", "step-1", now))
	router := dataRouterAs(t, svc, dataUser("user-a"))

	resp := dataGet(router, dataPath(dataResourceTasks, "workspace_id=ws-1&workflow_id=wf-1"))
	require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
	var body map[string]map[string]any
	require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &body))
	require.Contains(t, body["value"], "items")
	require.NotContains(t, body["value"], "total")
	other := dataGet(router, dataPath(dataResourceTasks, "workspace_id=ws-1&workflow_id=wf-1&view=other"))
	require.Equal(t, http.StatusOK, other.Code, other.Body.String())
	require.NotContains(t, other.Body.String(), `"total"`)
}
