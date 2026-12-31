package plugins

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/plugins/manifest"
	"github.com/kandev/kandev/internal/plugins/store"
	"github.com/kandev/kandev/internal/task/models"
	taskrepo "github.com/kandev/kandev/internal/task/repository/repoerrors"
	taskservice "github.com/kandev/kandev/internal/task/service"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type fakeWorkflowStep struct {
	name  string
	order int
}

const dataTestPluginID = "kandev-plugin-chat"

const dataTestChatUUID = "c30965fd-95ee-4322-8fbb-780eb3151bc1"

type fakeDataViewSource struct {
	tasks                 map[string]*models.Task
	sessions              map[string]*models.TaskSession
	tasksByWorkspace      map[string][]*models.Task
	sessionsByTask        map[string][]*models.TaskSession
	workflowsByWorkspace  map[string][]*models.Workflow
	workflowStepsByID     map[string][]taskservice.WorkflowStepSummary
	steps                 map[string]fakeWorkflowStep
	activityBySession     map[string]v1.ForegroundActivity
	workspaceErrors       map[string]error
	getTaskErr            error
	listTasksErr          error
	listSessionsErr       error
	listWorkflowsErr      error
	listWorkflowStepsErr  error
	batchSessionsErr      error
	stepErr               error
	listSessionsCalls     int
	batchSessionsCalls    int
	stepLookups           []string
	workflowStepListCalls []string
	includeHiddenAsked    []bool
}

func newFakeDataViewSource() *fakeDataViewSource {
	return &fakeDataViewSource{
		tasks:                map[string]*models.Task{},
		sessions:             map[string]*models.TaskSession{},
		tasksByWorkspace:     map[string][]*models.Task{},
		sessionsByTask:       map[string][]*models.TaskSession{},
		workflowsByWorkspace: map[string][]*models.Workflow{},
		workflowStepsByID:    map[string][]taskservice.WorkflowStepSummary{},
		steps:                map[string]fakeWorkflowStep{},
		activityBySession:    map[string]v1.ForegroundActivity{},
		workspaceErrors:      map[string]error{},
	}
}

func (f *fakeDataViewSource) ListWorkflowStepSummaries(
	_ context.Context, workflowID string,
) ([]taskservice.WorkflowStepSummary, error) {
	f.workflowStepListCalls = append(f.workflowStepListCalls, workflowID)
	if f.listWorkflowStepsErr != nil {
		return nil, f.listWorkflowStepsErr
	}
	return f.workflowStepsByID[workflowID], nil
}

func (f *fakeDataViewSource) addWorkflow(workflow *models.Workflow) {
	f.workflowsByWorkspace[workflow.WorkspaceID] = append(
		f.workflowsByWorkspace[workflow.WorkspaceID], workflow,
	)
}

func (f *fakeDataViewSource) ListWorkflows(
	_ context.Context, workspaceID string, includeHidden bool,
) ([]*models.Workflow, error) {
	f.includeHiddenAsked = append(f.includeHiddenAsked, includeHidden)
	if f.listWorkflowsErr != nil {
		return nil, f.listWorkflowsErr
	}
	var visible []*models.Workflow
	for _, workflow := range f.workflowsByWorkspace[workspaceID] {
		if workflow.Hidden && !includeHidden {
			continue
		}
		visible = append(visible, workflow)
	}
	return visible, nil
}

func (f *fakeDataViewSource) BatchGetSessionsForTasks(
	_ context.Context, taskIDs []string,
) (map[string][]*models.TaskSession, error) {
	f.batchSessionsCalls++
	if f.batchSessionsErr != nil {
		return nil, f.batchSessionsErr
	}
	result := make(map[string][]*models.TaskSession, len(taskIDs))
	for _, taskID := range taskIDs {
		result[taskID] = f.sessionsByTask[taskID]
	}
	return result, nil
}

func (f *fakeDataViewSource) GetWorkflowStepSummary(
	_ context.Context, stepID string,
) (string, int, error) {
	f.stepLookups = append(f.stepLookups, stepID)
	if f.stepErr != nil {
		return "", 0, f.stepErr
	}
	step, ok := f.steps[stepID]
	if !ok {
		return "", 0, nil
	}
	return step.name, step.order, nil
}

func (f *fakeDataViewSource) TaskForegroundActivityForSessions(
	sessions []*models.TaskSession,
) v1.ForegroundActivity {
	activities := make([]v1.ForegroundActivity, 0, len(sessions))
	for _, session := range sessions {
		if session == nil {
			continue
		}
		activity := f.activityBySession[session.ID]
		if session.State == models.TaskSessionStateRunning || activity == v1.ForegroundActivityBackground {
			activities = append(activities, activity)
		}
	}
	return v1.AggregateForegroundActivity(activities)
}

func (f *fakeDataViewSource) addTask(task *models.Task) {
	f.tasks[task.ID] = task
	f.tasksByWorkspace[task.WorkspaceID] = append(f.tasksByWorkspace[task.WorkspaceID], task)
}

func (f *fakeDataViewSource) addSession(session *models.TaskSession) {
	f.sessions[session.ID] = session
	f.sessionsByTask[session.TaskID] = append(f.sessionsByTask[session.TaskID], session)
}

func (f *fakeDataViewSource) AuthorizeWorkspaceAccess(_ context.Context, workspaceID string) error {
	return f.workspaceErrors[workspaceID]
}

func (f *fakeDataViewSource) GetTask(_ context.Context, id string) (*models.Task, error) {
	if f.getTaskErr != nil {
		return nil, f.getTaskErr
	}
	task, ok := f.tasks[id]
	if !ok {
		return nil, taskrepo.ErrTaskNotFound
	}
	return task, nil
}

func (f *fakeDataViewSource) GetTaskSession(_ context.Context, sessionID string) (*models.TaskSession, error) {
	session, ok := f.sessions[sessionID]
	if !ok {
		return nil, models.ErrTaskSessionNotFound
	}
	return session, nil
}

func (f *fakeDataViewSource) ListTaskSessions(_ context.Context, taskID string) ([]*models.TaskSession, error) {
	f.listSessionsCalls++
	if f.listSessionsErr != nil {
		return nil, f.listSessionsErr
	}
	return f.sessionsByTask[taskID], nil
}

func (f *fakeDataViewSource) ListTasksByWorkspace(
	_ context.Context, workspaceID, workflowID, _, _ string, page, pageSize int, _ string, _, _, _, _ bool,
) ([]*models.Task, int, error) {
	if f.listTasksErr != nil {
		return nil, 0, f.listTasksErr
	}
	var matched []*models.Task
	for _, task := range f.tasksByWorkspace[workspaceID] {
		if workflowID != "" && task.WorkflowID != workflowID {
			continue
		}
		matched = append(matched, task)
	}
	total := len(matched)
	if page < 1 || pageSize < 1 {
		return nil, total, nil
	}
	start := (page - 1) * pageSize
	if start >= total {
		return nil, total, nil
	}
	end := min(start+pageSize, total)
	return matched[start:end], total, nil
}

func newDataTestService(t *testing.T) (*Service, *fakeDataViewSource) {
	t.Helper()
	svc, _, _ := newTestService(t)
	source := newFakeDataViewSource()
	svc.SetDataViewSource(source)
	return svc, source
}

func dataPluginRecord(id, status string, reads ...string) *store.Record {
	return &store.Record{
		Manifest: manifest.Manifest{
			ID:           id,
			Capabilities: manifest.Capabilities{APIRead: reads},
		},
		Status:      status,
		InstalledAt: time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC),
	}
}

func addDataPlugin(svc *Service, status string, reads ...string) {
	svc.registry.Add(dataPluginRecord(dataTestPluginID, status, reads...))
}

func dataUser(userID string) authn.Identity {
	return authn.Identity{UserID: userID, Role: authn.RoleMember, SessionID: "browser-" + userID}
}

func dataSyntheticUser() authn.Identity {
	return authn.Identity{UserID: "local-admin", Role: authn.RoleAdmin, Synthetic: true}
}

func dataRouterAs(t *testing.T, svc *Service, identity authn.Identity) *gin.Engine {
	t.Helper()
	return registerPluginRoutesWithIdentity(t, svc, identity)
}

func dataRouterOpen(t *testing.T, svc *Service) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterRoutes(router, svc, nil, testLogger(t))
	return router
}

func dataPath(resource, query string) string {
	path := "/api/plugins/" + dataTestPluginID + "/data/v1/" + resource
	if query != "" {
		path += "?" + query
	}
	return path
}

func dataGet(router http.Handler, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func dataOwnedChat(id, workspaceID, principal string) *models.Task {
	externalID, err := taskservice.NewQuickChatCreationExternalID(principal, dataTestChatUUID)
	if err != nil {
		panic(err)
	}
	return &models.Task{
		ID: id, WorkspaceID: workspaceID, Title: "Chat", IsEphemeral: true, ExternalID: externalID,
	}
}

func dataChatSession(id, taskID string, state models.TaskSessionState, label string) *models.TaskSession {
	session := &models.TaskSession{ID: id, TaskID: taskID, State: state}
	if label != "" {
		session.AgentProfileSnapshot = map[string]interface{}{"name": label}
	}
	return session
}

func requireDataCode(t *testing.T, resp *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	require.Equal(t, status, resp.Code, resp.Body.String())
	require.JSONEq(t, `{"code":"`+code+`"}`, resp.Body.String())
}

func TestStatusScopeReturnsOwnChatStatus(t *testing.T) {
	svc, source := newDataTestService(t)
	addDataPlugin(svc, StatusActive, dataResourceSessions)
	source.addTask(dataOwnedChat("chat-1", "ws-1", "user-a"))
	source.addSession(dataChatSession("session-1", "chat-1", models.TaskSessionStateRunning, "Claude"))
	router := dataRouterAs(t, svc, dataUser("user-a"))

	resp := dataGet(router, dataPath("selected-agent", "workspace_id=ws-1&session_id=session-1"))

	require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
	require.JSONEq(t, `{"value":{"agentLabel":"Claude","state":"RUNNING"}}`, resp.Body.String())
	require.Equal(t, "private, no-store", resp.Header().Get("Cache-Control"))
}

func TestStatusScopeUnknownStateBecomesUnknown(t *testing.T) {
	svc, source := newDataTestService(t)
	addDataPlugin(svc, StatusActive, dataResourceSessions)
	source.addTask(dataOwnedChat("chat-1", "ws-1", "user-a"))
	source.addSession(dataChatSession("session-1", "chat-1", models.TaskSessionState("FUTURE_STATE"), ""))
	router := dataRouterAs(t, svc, dataUser("user-a"))

	resp := dataGet(router, dataPath("selected-agent", "workspace_id=ws-1&session_id=session-1"))

	require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
	require.JSONEq(t, `{"value":{"agentLabel":"","state":"UNKNOWN"}}`, resp.Body.String())
}

func TestStatusScopeHidesOtherUsersChat(t *testing.T) {
	svc, source := newDataTestService(t)
	addDataPlugin(svc, StatusActive, dataResourceSessions)
	source.addTask(dataOwnedChat("chat-b", "ws-1", "user-b"))
	source.addSession(dataChatSession("session-b", "chat-b", models.TaskSessionStateIdle, "Other"))

	for name, identity := range map[string]authn.Identity{
		"real viewer":      dataUser("user-a"),
		"synthetic viewer": dataSyntheticUser(),
	} {
		t.Run(name, func(t *testing.T) {
			router := dataRouterAs(t, svc, identity)
			resp := dataGet(router, dataPath("selected-agent", "workspace_id=ws-1&session_id=session-b"))
			require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
			require.JSONEq(t, `{"value":null}`, resp.Body.String())
		})
	}
}

func TestStatusScopeChatWithoutCreatorHash(t *testing.T) {
	for name, externalID := range map[string]string{
		"empty external id": "",
		"legacy external":   "legacy-chat-id",
	} {
		t.Run(name, func(t *testing.T) {
			svc, source := newDataTestService(t)
			addDataPlugin(svc, StatusActive, dataResourceSessions)
			source.addTask(&models.Task{ID: "chat-1", WorkspaceID: "ws-1", IsEphemeral: true, ExternalID: externalID})
			source.addSession(dataChatSession("session-1", "chat-1", models.TaskSessionStateWaitingForInput, "Agent"))

			realResp := dataGet(dataRouterAs(t, svc, dataUser("user-a")), dataPath("selected-agent", "workspace_id=ws-1&session_id=session-1"))
			require.Equal(t, http.StatusOK, realResp.Code, realResp.Body.String())
			require.JSONEq(t, `{"value":null}`, realResp.Body.String())

			syntheticResp := dataGet(dataRouterAs(t, svc, dataSyntheticUser()), dataPath("selected-agent", "workspace_id=ws-1&session_id=session-1"))
			require.Equal(t, http.StatusOK, syntheticResp.Code, syntheticResp.Body.String())
			require.JSONEq(t, `{"value":{"agentLabel":"Agent","state":"WAITING_FOR_INPUT"}}`, syntheticResp.Body.String())
		})
	}
}

func TestStatusScopeExcludesNonChatTasks(t *testing.T) {
	archivedAt := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	cases := map[string]func(*models.Task){
		"config chat": func(task *models.Task) {
			task.Metadata = map[string]interface{}{"config_mode": true}
		},
		"non ephemeral": func(task *models.Task) {
			task.IsEphemeral = false
		},
		"plugin managed": func(task *models.Task) {
			task.Metadata = map[string]interface{}{"kandev.plugin_id": "kandev-plugin-other"}
		},
		"other workspace": func(task *models.Task) {
			task.WorkspaceID = "ws-2"
		},
		"archived chat": func(task *models.Task) {
			task.ArchivedAt = &archivedAt
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			svc, source := newDataTestService(t)
			addDataPlugin(svc, StatusActive, dataResourceSessions)
			task := dataOwnedChat("chat-1", "ws-1", "user-a")
			mutate(task)
			source.addTask(task)
			source.addSession(dataChatSession("session-1", "chat-1", models.TaskSessionStateRunning, "Agent"))
			router := dataRouterAs(t, svc, dataUser("user-a"))

			resp := dataGet(router, dataPath("selected-agent", "workspace_id=ws-1&session_id=session-1"))

			require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
			require.JSONEq(t, `{"value":null}`, resp.Body.String())
		})
	}
}

func TestStatusScopeEmptyOrForeignSession(t *testing.T) {
	svc, source := newDataTestService(t)
	addDataPlugin(svc, StatusActive, dataResourceSessions)
	source.addTask(dataOwnedChat("chat-1", "ws-1", "user-a"))
	source.addSession(dataChatSession("session-1", "chat-1", models.TaskSessionStateRunning, "Agent"))
	source.addSession(dataChatSession("session-orphan", "chat-missing", models.TaskSessionStateRunning, "Agent"))
	router := dataRouterAs(t, svc, dataUser("user-a"))

	for name, query := range map[string]string{
		"missing parameter": "workspace_id=ws-1",
		"empty value":       "workspace_id=ws-1&session_id=",
		"unknown session":   "workspace_id=ws-1&session_id=session-unknown",
		"orphan session":    "workspace_id=ws-1&session_id=session-orphan",
	} {
		t.Run(name, func(t *testing.T) {
			resp := dataGet(router, dataPath("selected-agent", query))
			require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
			require.JSONEq(t, `{"value":null}`, resp.Body.String())
		})
	}
}

func TestStatusScopeRequiresActivePluginWithSessionsRead(t *testing.T) {
	cases := map[string]struct {
		status string
		reads  []string
	}{
		"inactive plugin":    {status: StatusDisabled, reads: []string{dataResourceSessions}},
		"registered plugin":  {status: StatusRegistered, reads: []string{dataResourceSessions}},
		"tasks read only":    {status: StatusActive, reads: []string{dataResourceTasks}},
		"no read grants":     {status: StatusActive},
		"messages read only": {status: StatusActive, reads: []string{"messages"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			svc, source := newDataTestService(t)
			addDataPlugin(svc, tc.status, tc.reads...)
			source.addTask(dataOwnedChat("chat-1", "ws-1", "user-a"))
			source.addSession(dataChatSession("session-1", "chat-1", models.TaskSessionStateRunning, "Agent"))

			resp := dataGet(dataRouterAs(t, svc, dataUser("user-a")), dataPath("selected-agent", "workspace_id=ws-1&session_id=session-1"))

			requireDataCode(t, resp, http.StatusForbidden, dataCodeDenied)
		})
	}

	t.Run("unknown plugin", func(t *testing.T) {
		svc, source := newDataTestService(t)
		source.addTask(dataOwnedChat("chat-1", "ws-1", "user-a"))
		source.addSession(dataChatSession("session-1", "chat-1", models.TaskSessionStateRunning, "Agent"))
		router := dataRouterAs(t, svc, dataUser("user-a"))

		resp := dataGet(router, "/api/plugins/kandev-plugin-missing/data/v1/selected-agent?workspace_id=ws-1&session_id=session-1")

		requireDataCode(t, resp, http.StatusForbidden, dataCodeDenied)
	})
}

func TestStatusScopeWorkspaceAuthorization(t *testing.T) {
	svc, source := newDataTestService(t)
	addDataPlugin(svc, StatusActive, dataResourceSessions)
	source.addTask(dataOwnedChat("chat-1", "ws-1", "user-a"))
	source.addSession(dataChatSession("session-1", "chat-1", models.TaskSessionStateRunning, "Agent"))
	source.workspaceErrors["ws-forbidden"] = taskservice.ErrForbidden
	source.workspaceErrors["ws-missing"] = taskrepo.ErrWorkspaceNotFound
	source.workspaceErrors["ws-broken"] = errors.New("workspace store down")
	router := dataRouterAs(t, svc, dataUser("user-a"))

	requireDataCode(t, dataGet(router, dataPath("selected-agent", "workspace_id=ws-forbidden&session_id=session-1")), http.StatusForbidden, dataCodeDenied)
	requireDataCode(t, dataGet(router, dataPath("selected-agent", "workspace_id=ws-missing&session_id=session-1")), http.StatusForbidden, dataCodeDenied)
	requireDataCode(t, dataGet(router, dataPath("selected-agent", "session_id=session-1")), http.StatusForbidden, dataCodeDenied)
	requireDataCode(t, dataGet(router, dataPath("selected-agent", "workspace_id=ws-broken&session_id=session-1")), http.StatusServiceUnavailable, dataCodeUnavailable)
}

func TestStatusScopeUnavailableWithoutSource(t *testing.T) {
	svc, _, _ := newTestService(t)
	addDataPlugin(svc, StatusActive, dataResourceSessions)
	router := dataRouterAs(t, svc, dataUser("user-a"))

	resp := dataGet(router, dataPath("selected-agent", "workspace_id=ws-1&session_id=session-1"))

	requireDataCode(t, resp, http.StatusServiceUnavailable, dataCodeUnavailable)
}

func TestStatusScopeNoIdentityReturns401(t *testing.T) {
	svc, source := newDataTestService(t)
	addDataPlugin(svc, StatusActive, dataResourceSessions)
	source.addTask(dataOwnedChat("chat-1", "ws-1", "user-a"))
	source.addSession(dataChatSession("session-1", "chat-1", models.TaskSessionStateRunning, "Agent"))

	t.Run("no identity", func(t *testing.T) {
		resp := dataGet(dataRouterOpen(t, svc), dataPath("selected-agent", "workspace_id=ws-1&session_id=session-1"))
		require.Equal(t, http.StatusUnauthorized, resp.Code, resp.Body.String())
	})

	t.Run("real identity without browser session", func(t *testing.T) {
		router := dataRouterAs(t, svc, authn.Identity{UserID: "user-a", Role: authn.RoleMember})
		resp := dataGet(router, dataPath("selected-agent", "workspace_id=ws-1&session_id=session-1"))
		require.Equal(t, http.StatusUnauthorized, resp.Code, resp.Body.String())
	})
}
