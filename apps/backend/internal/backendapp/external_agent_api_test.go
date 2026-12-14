package backendapp

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	agentdto "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/dto"
	agentsettingsmodels "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	"github.com/kdlbs/kandev/apps/backend/internal/auth"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/httpmw"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/store"
	"github.com/kdlbs/kandev/apps/backend/internal/common/config"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/externalagent/apiv1"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator"
	taskhandlers "github.com/kdlbs/kandev/apps/backend/internal/task/handlers"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
	userstore "github.com/kdlbs/kandev/apps/backend/internal/user/store"
	workflowcontroller "github.com/kdlbs/kandev/apps/backend/internal/workflow/controller"
	wfmodels "github.com/kdlbs/kandev/apps/backend/internal/workflow/models"
)

func newExternalAgentAuthService(t *testing.T, cfg *config.Config, setupAdmin bool) (*auth.Service, *sqlx.DB) {
	t.Helper()
	conn, err := sqlx.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	users, cleanup, err := userstore.Provide(conn, conn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cleanup() })
	authStore, err := store.New(conn, conn)
	require.NoError(t, err)
	svc, err := auth.NewService(context.Background(), auth.Deps{Cfg: cfg, Store: authStore, Users: users})
	require.NoError(t, err)
	if setupAdmin {
		_, _, err = svc.Setup(context.Background(), "admin@x.dev", "adminpass123", "Admin", "", "")
		require.NoError(t, err)
	}
	return svc, conn
}

type externalLaunchRecorder struct {
	mu      sync.Mutex
	prepare int
	starts  int
}

func (r *externalLaunchRecorder) LaunchSession(_ context.Context, req *orchestrator.LaunchSessionRequest) (*orchestrator.LaunchSessionResponse, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if req.Intent == orchestrator.IntentPrepare {
		r.prepare++
		return &orchestrator.LaunchSessionResponse{Success: true, SessionID: "external-session"}, nil
	}
	r.starts++
	return &orchestrator.LaunchSessionResponse{Success: true, SessionID: req.SessionID}, nil
}

func (r *externalLaunchRecorder) EnsureSession(context.Context, string, ...orchestrator.EnsureSessionOptions) (*orchestrator.EnsureSessionResponse, error) {
	return &orchestrator.EnsureSessionResponse{Success: true}, nil
}

func (r *externalLaunchRecorder) counts() (int, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.prepare, r.starts
}

type externalProfileReader struct {
	profiles map[string]*agentsettingsmodels.AgentProfile
}

func (r externalProfileReader) GetAgentProfile(_ context.Context, id string) (*agentsettingsmodels.AgentProfile, error) {
	profile, ok := r.profiles[id]
	if !ok {
		return nil, sql.ErrNoRows
	}
	return profile, nil
}

type externalProfileValidator struct {
	mu        sync.Mutex
	calls     int
	workspace string
}

func (v *externalProfileValidator) ValidateAgentProfileForExecutor(ctx context.Context, _ *agentsettingsmodels.AgentProfile, _ *taskmodels.Executor, _ *taskmodels.ExecutorProfile) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.calls++
	v.workspace = taskmodels.ExecutorWorkspaceFromContext(ctx)
	return nil
}

func (v *externalProfileValidator) lastWorkspace() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.workspace
}

type failingAgentLister struct{}

func (failingAgentLister) ListAgents(context.Context) (*agentdto.ListAgentsResponse, error) {
	return nil, errors.New("catalog unavailable")
}

type externalProjectReader struct {
	workspaces map[string]string
}

func (r externalProjectReader) GetProjectWorkspaceID(_ context.Context, id string) (string, error) {
	return r.workspaces[id], nil
}

func (r externalProjectReader) ReadProjectRepositorySources(_ context.Context, id string) (taskservice.ProjectRepositorySources, error) {
	workspaceID, ok := r.workspaces[id]
	if !ok {
		return taskservice.ProjectRepositorySources{}, taskservice.ErrProjectNotFound
	}
	return taskservice.ProjectRepositorySources{WorkspaceID: workspaceID}, nil
}

type externalAgentFixture struct {
	harness              bootStateTestHarness
	auth                 *auth.Service
	authDB               *sqlx.DB
	router               *gin.Engine
	handler              *taskhandlers.TaskHandlers
	launch               *externalLaunchRecorder
	validator            *externalProfileValidator
	logs                 *observer.ObservedLogs
	profileID            string
	missingProfile       string
	workspace            string
	workflow             string
	other                string
	officeWorkspace      string
	officeWorkflow       string
	officeKanbanWorkflow string
	officeProject        string
	otherProject         string
	otherWorkflow        string
	otherRepository      string
	otherProfileID       string
}

func newExternalAgentFixture(t *testing.T) *externalAgentFixture {
	t.Helper()
	harness := newBootStateTestHarness(t)
	_, err := harness.db.Exec(`PRAGMA busy_timeout = 5000`)
	require.NoError(t, err)
	cfg := &config.Config{}
	cfg.Features.Auth = true
	authSvc, authDB := newExternalAgentAuthService(t, cfg, true)
	wireExternalAgentTokenAccess(authSvc, harness.taskSvc)
	ctx := context.Background()
	workspace, err := harness.taskSvc.CreateWorkspace(ctx, &taskservice.CreateWorkspaceRequest{Name: "Homelab"})
	require.NoError(t, err)
	workflow, err := harness.taskSvc.CreateWorkflow(ctx, &taskservice.CreateWorkflowRequest{
		WorkspaceID: workspace.ID, Name: "Board",
	})
	require.NoError(t, err)
	require.NoError(t, harness.workflowSvc.CreateStep(ctx, &wfmodels.WorkflowStep{
		WorkflowID: workflow.ID, Name: "Todo", Position: 0, IsStartStep: true,
	}))
	other, err := harness.taskSvc.CreateWorkspace(ctx, &taskservice.CreateWorkspaceRequest{Name: "Other"})
	require.NoError(t, err)

	profileID := "external-profile"
	otherProfileID := "other-workspace-profile"
	validator := &externalProfileValidator{}
	harness.taskSvc.SetAgentProfileValidation(externalProfileReader{profiles: map[string]*agentsettingsmodels.AgentProfile{
		profileID:      {ID: profileID, AgentID: "agent-1", Name: "External", Enabled: true},
		otherProfileID: {ID: otherProfileID, AgentID: "agent-1", Name: "Other workspace", Enabled: true, WorkspaceID: other.ID},
	}}, validator)
	require.NoError(t, harness.taskRepo.CreateExecutorProfile(ctx, &taskmodels.ExecutorProfile{
		ID: "external-executor-profile", ExecutorID: taskmodels.ExecutorIDLocal,
		Name: "External executor profile", Config: map[string]string{},
	}))
	require.NoError(t, harness.taskRepo.CreateExecutorProfile(ctx, &taskmodels.ExecutorProfile{
		ID: "external-executor-profile-2", ExecutorID: taskmodels.ExecutorIDLocal,
		Name: "Second executor profile", Config: map[string]string{},
	}))

	officeWorkspace := "ws-office-external"
	officeWorkflow := "wf-office-external"
	officeKanbanWorkflow := "wf-office-kanban-external"
	officeProject := "project-office-external"
	otherProject := "project-other-external"
	require.NoError(t, harness.taskRepo.CreateWorkspace(ctx, &taskmodels.Workspace{
		ID: officeWorkspace, Name: "Office", OfficeWorkflowID: officeWorkflow,
	}))
	require.NoError(t, harness.taskRepo.CreateWorkflow(ctx, &taskmodels.Workflow{
		ID: officeWorkflow, WorkspaceID: officeWorkspace, Name: "Office",
	}))
	require.NoError(t, harness.workflowSvc.CreateStep(ctx, &wfmodels.WorkflowStep{
		WorkflowID: officeWorkflow, Name: "Office work", Position: 0, IsStartStep: true,
	}))
	require.NoError(t, harness.taskRepo.CreateWorkflow(ctx, &taskmodels.Workflow{
		ID: officeKanbanWorkflow, WorkspaceID: officeWorkspace, Name: "Sibling Kanban",
	}))
	require.NoError(t, harness.workflowSvc.CreateStep(ctx, &wfmodels.WorkflowStep{
		WorkflowID: officeKanbanWorkflow, Name: "Sibling work", Position: 0, IsStartStep: true,
	}))
	// The task repository's insert-time project guard reads this table; the
	// focused harness does not construct the full Office schema.
	_, err = harness.db.Exec(`CREATE TABLE IF NOT EXISTS office_projects (
		id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL
	)`)
	require.NoError(t, err)
	_, err = harness.db.Exec(`INSERT INTO office_projects (id, workspace_id) VALUES (?, ?), (?, ?)`,
		officeProject, officeWorkspace, otherProject, other.ID)
	require.NoError(t, err)
	otherWorkflow, err := harness.taskSvc.CreateWorkflow(ctx, &taskservice.CreateWorkflowRequest{
		WorkspaceID: other.ID, Name: "Other board",
	})
	require.NoError(t, err)
	otherRepository := "other-workspace-repository"
	require.NoError(t, harness.taskRepo.CreateRepository(ctx, &taskmodels.Repository{
		ID: otherRepository, WorkspaceID: other.ID, Name: "Other repo",
		SourceType: "local", LocalPath: t.TempDir(), DefaultBranch: "main",
	}))
	projects := externalProjectReader{workspaces: map[string]string{
		officeProject: officeWorkspace,
		otherProject:  other.ID,
	}}
	harness.taskSvc.SetProjectWorkspaceReader(projects)
	harness.taskSvc.SetProjectRepositorySourceReader(projects)

	launch := &externalLaunchRecorder{}
	logCore, logs := observer.New(zap.InfoLevel)
	log, err := logger.NewFromZap(zap.New(logCore))
	require.NoError(t, err)
	handler := taskhandlers.NewTaskHandlers(harness.taskSvc, launch, harness.taskRepo, nil, log)
	handler.SetExternalManagementResources(taskhandlers.NewExternalManagementResources(
		harness.taskSvc, workflowcontroller.NewController(harness.workflowSvc),
	))
	router := gin.New()
	router.Use(httpmw.Middleware(authSvc))
	router.GET("/api/v1/probe", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	registerExternalAgentAPI(routeParams{router: router, authSvc: authSvc, log: log}, handler)
	return &externalAgentFixture{
		harness: harness, auth: authSvc, authDB: authDB, router: router, handler: handler, launch: launch,
		profileID: profileID, missingProfile: "missing-profile", validator: validator,
		logs:      logs,
		workspace: workspace.ID, workflow: workflow.ID, other: other.ID,
		officeWorkspace: officeWorkspace, officeWorkflow: officeWorkflow,
		officeKanbanWorkflow: officeKanbanWorkflow,
		officeProject:        officeProject, otherProject: otherProject,
		otherWorkflow: otherWorkflow.ID, otherRepository: otherRepository,
		otherProfileID: otherProfileID,
	}
}

func (f *externalAgentFixture) token(t *testing.T, access string) (string, *store.APIToken) {
	t.Helper()
	return f.tokenFor(t, f.workspace, access)
}

func (f *externalAgentFixture) tokenFor(t *testing.T, workspaceID, access string) (string, *store.APIToken) {
	t.Helper()
	record, token, err := f.auth.MintExternalAgentToken(
		context.Background(), "default-user", "Dot", workspaceID, access,
	)
	require.NoError(t, err)
	return token, record
}

func (f *externalAgentFixture) taskCount(t *testing.T, workspaceID string) int {
	t.Helper()
	_, total, err := f.harness.taskSvc.ListTasksByWorkspaceWithArchiveMode(
		context.Background(), workspaceID, "", "", "", 1, 100, "updated_desc",
		true, true, false, false, false,
	)
	require.NoError(t, err)
	return total
}

func requireTaskCount(t *testing.T, f *externalAgentFixture, workspaceID string, want int) {
	t.Helper()
	require.Eventually(t, func() bool { return f.taskCount(t, workspaceID) == want },
		time.Second, 10*time.Millisecond, "task count for %s", workspaceID)
}

func (f *externalAgentFixture) do(method, path, token, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	recorder := httptest.NewRecorder()
	f.router.ServeHTTP(recorder, request)
	return recorder
}

func TestExternalAgentAPIDiscovery(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	readToken, _ := f.token(t, store.ExternalAgentAccessRead)

	rec := f.do(http.MethodGet, "/api/v1/external/workspaces", readToken, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), f.workspace)
	require.NotContains(t, rec.Body.String(), f.other)

	// The generated client uses the declared server URL and reaches the same
	// mounted route over a real HTTP listener.
	server := httptest.NewServer(f.router)
	defer server.Close()
	client, err := apiv1.NewClient(server.URL+externalAgentBaseURL, apiv1.WithRequestEditorFn(
		func(_ context.Context, request *http.Request) error {
			request.Header.Set("Authorization", "Bearer "+readToken)
			return nil
		},
	))
	require.NoError(t, err)
	response, err := client.ListWorkspaces(context.Background(), nil)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	require.Equal(t, http.StatusOK, response.StatusCode)

	rec = f.do(http.MethodGet, "/api/v1/external/workspaces/"+f.other+"/task-options", readToken, "")
	require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())

	rec = f.do(http.MethodGet, "/api/v1/external/workspaces/"+f.workspace+"/task-options", readToken, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var options struct {
		Workflows    []map[string]any `json:"workflows"`
		Capabilities struct {
			CreateTask bool `json:"create_task"`
			StartAgent bool `json:"start_agent"`
		} `json:"capabilities"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &options))
	require.NotEmpty(t, options.Workflows)
	require.False(t, options.Capabilities.CreateTask)
	require.False(t, options.Capabilities.StartAgent)
	require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))

	// The external token never authenticates on an established route.
	rec = f.do(http.MethodGet, "/api/v1/probe", readToken, "")
	require.Equal(t, http.StatusUnauthorized, rec.Code)

	// And an unknown or revoked token gets the bearer challenge.
	rec = f.do(http.MethodGet, "/api/v1/external/workspaces", "kandev_agent_missing", "")
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Equal(t, "Bearer", rec.Header().Get("WWW-Authenticate"))
}

func TestExternalAgentAPICreateReplayAndRevoke(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	readToken, _ := f.token(t, store.ExternalAgentAccessRead)
	body := `{"external_id":"ext-1","title":"Ship it","workflow_id":"` + f.workflow + `"}`
	rec := f.do(http.MethodPost, "/api/v1/external/workspaces/"+f.workspace+"/tasks", readToken, body)
	require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())

	createToken, createRecord := f.token(t, store.ExternalAgentAccessCreate)
	rec = f.do(http.MethodPost, "/api/v1/external/workspaces/"+f.workspace+"/tasks", createToken, body)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var created struct {
		Task struct {
			ID         string `json:"id"`
			ExternalID string `json:"external_id"`
		} `json:"task"`
		ExternalID       string `json:"external_id"`
		Deduplicated     bool   `json:"deduplicated"`
		CreationComplete bool   `json:"creation_complete"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
	require.NotEmpty(t, created.Task.ID)
	require.Equal(t, "ext-1", created.ExternalID)
	require.False(t, created.Deduplicated)
	require.True(t, created.CreationComplete)

	// An ID-only retry with stale fields returns the original task.
	replay := `{"external_id":"ext-1","title":"Changed","workflow_id":"different"}`
	rec = f.do(http.MethodPost, "/api/v1/external/workspaces/"+f.workspace+"/tasks", createToken, replay)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var found struct {
		Task struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"task"`
		Deduplicated bool `json:"deduplicated"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &found))
	require.Equal(t, created.Task.ID, found.Task.ID)
	require.Equal(t, "Ship it", found.Task.Title)
	require.True(t, found.Deduplicated)

	rec = f.do(http.MethodGet, "/api/v1/external/workspaces/"+f.workspace+"/tasks/"+created.Task.ID, createToken, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	unknown := `{"external_id":"ext-2","title":"Nope","workflow_id":"` + f.workflow + `","bogus":true}`
	rec = f.do(http.MethodPost, "/api/v1/external/workspaces/"+f.workspace+"/tasks", createToken, unknown)
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())

	launch := `{"external_id":"ext-3","title":"Launch","workflow_id":"` + f.workflow + `","start_agent":true,"agent_profile_id":"p1"}`
	rec = f.do(http.MethodPost, "/api/v1/external/workspaces/"+f.workspace+"/tasks", createToken, launch)
	require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())

	require.NoError(t, f.auth.RevokeToken(context.Background(), createRecord.ID, "default-user"))
	rec = f.do(http.MethodPost, "/api/v1/external/workspaces/"+f.workspace+"/tasks", createToken, replay)
	require.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestExternalAgentAPILaunchAdmission(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	launchToken, _ := f.token(t, store.ExternalAgentAccessCreateAndStart)
	createToken, _ := f.token(t, store.ExternalAgentAccessCreate)

	body := func(externalID, profileID string, start bool) string {
		return `{"external_id":"` + externalID + `","title":"Launch","workflow_id":"` +
			f.workflow + `","description":"Do the work","start_agent":` + map[bool]string{true: "true", false: "false"}[start] +
			`,"agent_profile_id":"` + profileID + `"}`
	}

	rec := f.do(http.MethodPost, "/api/v1/external/workspaces/"+f.workspace+"/tasks",
		launchToken, body("launch-1", f.profileID, true))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var created struct {
		Task struct {
			ID               string `json:"id"`
			PrimarySessionID string `json:"primary_session_id"`
		} `json:"task"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
	require.NotEmpty(t, created.Task.PrimarySessionID)
	prepare, _ := f.launch.counts()
	require.Equal(t, 1, prepare)
	require.Eventually(t, func() bool {
		_, starts := f.launch.counts()
		return starts == 1
	}, time.Second, 10*time.Millisecond, "explicit launch must dispatch once")
	requireTaskCount(t, f, f.workspace, 1)
	require.Equal(t, f.workspace, f.validator.lastWorkspace(),
		"credential admission must receive the executor workspace")
	expectedExecutor, expectedProfile, admissionErr := f.harness.taskSvc.ResolveExternalLaunchAdmission(
		context.Background(), f.workspace, f.profileID,
	)
	require.NoError(t, admissionErr)
	storedTask, err := f.harness.taskRepo.GetTask(context.Background(), created.Task.ID)
	require.NoError(t, err)
	require.NotEmpty(t, expectedExecutor)
	require.Empty(t, expectedProfile)
	require.NotContains(t, storedTask.Metadata, taskmodels.MetaKeyExecutorProfileID,
		"external launch must not pick an executor profile by list order")

	// A missing profile is rejected before allocation and never prepares or
	// dispatches a session.
	rec = f.do(http.MethodPost, "/api/v1/external/workspaces/"+f.workspace+"/tasks",
		launchToken, body("launch-invalid-profile", f.missingProfile, true))
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	requireTaskCount(t, f, f.workspace, 1)
	prepare, starts := f.launch.counts()
	require.Equal(t, 1, prepare)
	require.Equal(t, 1, starts)

	// A Submit tasks grant cannot request an explicit launch.
	rec = f.do(http.MethodPost, "/api/v1/external/workspaces/"+f.workspace+"/tasks",
		createToken, body("launch-denied", f.profileID, true))
	require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	requireTaskCount(t, f, f.workspace, 1)

	// A profile without explicit launch is rejected, so submission access
	// cannot choose the fallback profile for later automation.
	rec = f.do(http.MethodPost, "/api/v1/external/workspaces/"+f.workspace+"/tasks",
		createToken, body("profile-without-launch", f.profileID, false))
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	requireTaskCount(t, f, f.workspace, 1)
}

func TestExternalAgentAPIErrorResponses(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	createToken, _ := f.token(t, store.ExternalAgentAccessCreate)

	rec := f.do(http.MethodGet, "/api/v1/external/workspaces", "", "")
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.JSONEq(t, `{"error":"authentication required"}`, rec.Body.String())

	rec = f.do(http.MethodGet, "/api/v1/external/workspaces/"+f.workspace+"/tasks?page_size=101", createToken, "")
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), `"error"`)

	// A page offset that would overflow the downstream (page-1)*pageSize
	// multiplication is rejected instead of wrapping to a small offset.
	rec = f.do(http.MethodGet,
		"/api/v1/external/workspaces/"+f.workspace+"/tasks?page=922337203685477582&page_size=20",
		createToken, "")
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), `"error"`)

	rec = f.do(http.MethodPost, "/api/v1/external/workspaces/"+f.workspace+"/tasks", createToken, "{")
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())

	f.handler.SetExternalAgentDependencies(failingAgentLister{}, nil)
	rec = f.do(http.MethodGet, "/api/v1/external/workspaces/"+f.workspace+"/task-options", createToken, "")
	require.Equal(t, http.StatusInternalServerError, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), `"error"`)
	f.handler.SetExternalAgentDependencies(nil, nil)
}

func TestExternalAgentAPIOfficeDestination(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	officeToken, _ := f.tokenFor(t, f.officeWorkspace, store.ExternalAgentAccessCreate)

	rec := f.do(http.MethodGet, "/api/v1/external/workspaces/"+f.officeWorkspace+"/task-options", officeToken, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var options struct {
		Capabilities struct {
			CreateTask bool `json:"create_task"`
			StartAgent bool `json:"start_agent"`
		} `json:"capabilities"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &options))
	require.True(t, options.Capabilities.CreateTask, rec.Body.String())
	require.False(t, options.Capabilities.StartAgent, rec.Body.String())

	rec = f.do(http.MethodPost, "/api/v1/external/workspaces/"+f.officeWorkspace+"/tasks",
		officeToken, `{"external_id":"office-project-1","title":"Project task","project_id":"`+f.officeProject+`"}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var projectTask struct {
		Task struct {
			ID         string `json:"id"`
			WorkflowID string `json:"workflow_id"`
		} `json:"task"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &projectTask))
	require.Equal(t, f.officeWorkflow, projectTask.Task.WorkflowID)
	requireTaskCount(t, f, f.officeWorkspace, 1)

	rec = f.do(http.MethodPost, "/api/v1/external/workspaces/"+f.officeWorkspace+"/tasks",
		officeToken, `{"external_id":"office-workflow-1","title":"Workflow task","workflow_id":"`+f.officeWorkflow+`"}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	requireTaskCount(t, f, f.officeWorkspace, 2)

	// The canonical Office workflow is not an explicit-launch destination.
	rec = f.do(http.MethodPost, "/api/v1/external/workspaces/"+f.officeWorkspace+"/tasks",
		officeToken, `{"external_id":"office-launch","title":"Launch","workflow_id":"`+f.officeWorkflow+
			`","description":"Do it","start_agent":true,"agent_profile_id":"`+f.profileID+`"}`)
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	requireTaskCount(t, f, f.officeWorkspace, 2)

	// A sibling Kanban workflow cannot be launched explicitly in an Office
	// workspace, matching the task-options start_agent capability.
	rec = f.do(http.MethodPost, "/api/v1/external/workspaces/"+f.officeWorkspace+"/tasks",
		officeToken, `{"external_id":"office-sibling-launch","title":"Launch","workflow_id":"`+
			f.officeKanbanWorkflow+`","description":"Do it","start_agent":true,"agent_profile_id":"`+
			f.profileID+`"}`)
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	requireTaskCount(t, f, f.officeWorkspace, 2)

	for _, projectID := range []string{f.otherProject, "missing-project"} {
		rec = f.do(http.MethodPost, "/api/v1/external/workspaces/"+f.officeWorkspace+"/tasks",
			officeToken, `{"external_id":"foreign-`+projectID+`","title":"Foreign","project_id":"`+projectID+`"}`)
		require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
		require.Contains(t, rec.Body.String(), "project not found")
	}
	requireTaskCount(t, f, f.officeWorkspace, 2)
	prepares, starts := f.launch.counts()
	require.Zero(t, prepares, "Office submissions must not take the Kanban prepare path")
	require.Zero(t, starts, "Office submissions must leave assignment to Office automation")
}

func TestExternalAgentAPIReplayIsConcurrentAndDoesNotLaunch(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	token, _ := f.token(t, store.ExternalAgentAccessCreate)
	body := `{"external_id":"concurrent-1","title":"Once","workflow_id":"` + f.workflow + `"}`
	// Warm the token's last-used throttle so concurrent requests only read the
	// credential row instead of racing a touch write on the test SQLite database.
	require.Equal(t, http.StatusOK,
		f.do(http.MethodGet, "/api/v1/external/workspaces", token, "").Code)
	var wg sync.WaitGroup
	responses := make([]*httptest.ResponseRecorder, 2)
	for index := range responses {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			responses[index] = f.do(http.MethodPost, "/api/v1/external/workspaces/"+f.workspace+"/tasks", token, body)
		}(index)
	}
	wg.Wait()
	ids := map[string]struct{}{}
	for _, rec := range responses {
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var response struct {
			Task struct {
				ID string `json:"id"`
			} `json:"task"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
		ids[response.Task.ID] = struct{}{}
	}
	require.Len(t, ids, 1)
	requireTaskCount(t, f, f.workspace, 1)
	prepares, starts := f.launch.counts()
	require.Zero(t, prepares)
	require.Zero(t, starts)
}

func TestExternalAgentAPIUnsettledReplay(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	token, _ := f.token(t, store.ExternalAgentAccessCreate)
	task := &taskmodels.Task{
		WorkspaceID: f.workspace, WorkflowID: f.workflow, Title: "Unsettled",
		ExternalID: "unsettled-1",
	}
	require.NoError(t, f.harness.taskRepo.CreateTask(context.Background(), task))
	rec := f.do(http.MethodPost, "/api/v1/external/workspaces/"+f.workspace+"/tasks", token,
		`{"external_id":"unsettled-1"}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var response struct {
		Task struct {
			ID string `json:"id"`
		} `json:"task"`
		Deduplicated     bool `json:"deduplicated"`
		CreationComplete bool `json:"creation_complete"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.Equal(t, task.ID, response.Task.ID)
	require.True(t, response.Deduplicated)
	require.False(t, response.CreationComplete)
	requireTaskCount(t, f, f.workspace, 1)
	prepares, starts := f.launch.counts()
	require.Zero(t, prepares)
	require.Zero(t, starts)
}

func TestExternalAgentAPIReplayHidesHiddenTasks(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	token, _ := f.token(t, store.ExternalAgentAccessCreate)
	ctx := context.Background()
	for _, task := range []*taskmodels.Task{
		{
			WorkspaceID: f.workspace, WorkflowID: f.workflow, Title: "Config",
			ExternalID: "hidden-config",
			Metadata:   map[string]interface{}{"config_mode": true},
		},
		{
			WorkspaceID: f.workspace, WorkflowID: f.workflow, Title: "Ephemeral",
			ExternalID: "hidden-ephemeral", IsEphemeral: true,
		},
	} {
		require.NoError(t, f.harness.taskRepo.CreateTask(ctx, task))
	}
	for _, externalID := range []string{"hidden-config", "hidden-ephemeral"} {
		rec := f.do(http.MethodPost, "/api/v1/external/workspaces/"+f.workspace+"/tasks", token,
			`{"external_id":"`+externalID+`"}`)
		require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
		require.Contains(t, rec.Body.String(), "task not found")
	}
	requireTaskCount(t, f, f.workspace, 2)
	prepares, starts := f.launch.counts()
	require.Zero(t, prepares)
	require.Zero(t, starts)
}

func TestExternalAgentAPICreateRejectsForeignReferences(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	launchToken, _ := f.token(t, store.ExternalAgentAccessCreateAndStart)
	cases := []struct {
		name       string
		body       string
		wantStatus int
		foreignID  string
	}{
		{
			name:       "workflow",
			body:       `{"external_id":"foreign-workflow","title":"Foreign","workflow_id":"` + f.otherWorkflow + `"}`,
			wantStatus: http.StatusNotFound,
			foreignID:  f.otherWorkflow,
		},
		{
			name: "repository",
			body: `{"external_id":"foreign-repository","title":"Foreign","workflow_id":"` +
				f.workflow + `","repository_ids":["` + f.otherRepository + `"]}`,
			wantStatus: http.StatusNotFound,
			foreignID:  f.otherRepository,
		},
		{
			name: "agent profile",
			body: `{"external_id":"foreign-profile","title":"Foreign","workflow_id":"` +
				f.workflow + `","description":"Do work","start_agent":true,"agent_profile_id":"` +
				f.otherProfileID + `"}`,
			wantStatus: http.StatusBadRequest,
			foreignID:  f.otherProfileID,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := f.do(http.MethodPost, "/api/v1/external/workspaces/"+f.workspace+"/tasks",
				launchToken, tc.body)
			require.Equal(t, tc.wantStatus, rec.Code, rec.Body.String())
			require.Contains(t, rec.Body.String(), `"error"`)
			require.NotContains(t, rec.Body.String(), "creation_rejected")
			if tc.name == "workflow" || tc.name == "repository" {
				require.NotContains(t, rec.Body.String(), tc.foreignID)
			}
		})
	}
	requireTaskCount(t, f, f.workspace, 0)
}

func TestExternalAgentAPICurrentWorkspaceScope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	workspace, err := f.harness.taskSvc.CreateWorkspace(context.Background(), &taskservice.CreateWorkspaceRequest{Name: "Scoped"})
	require.NoError(t, err)
	token, _ := f.tokenFor(t, workspace.ID, store.ExternalAgentAccessRead)
	_, err = f.harness.db.Exec(
		f.harness.db.Rebind(`UPDATE workspaces SET owner_id = ? WHERE id = ?`),
		"another-user", workspace.ID,
	)
	require.NoError(t, err)

	rec := f.do(http.MethodGet, "/api/v1/external/workspaces", token, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), `"workspaces":[]`)
	rec = f.do(http.MethodGet, "/api/v1/external/workspaces/"+workspace.ID+"/task-options", token, "")
	require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
}

func TestExternalAgentAPITokenLookupFailure(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	token, _ := f.token(t, store.ExternalAgentAccessRead)
	require.NoError(t, f.authDB.Close())
	rec := f.do(http.MethodGet, "/api/v1/external/workspaces", token, "")
	require.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), "persistence_unavailable")
}

func TestExternalAgentAPISetupModeReturnsNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	harness := newBootStateTestHarness(t)
	cfg := &config.Config{}
	cfg.Features.Auth = true
	authSvc, _ := newExternalAgentAuthService(t, cfg, false)
	require.Equal(t, auth.ModeSetup, authSvc.Mode())
	log := newTestLogger()
	handler := taskhandlers.NewTaskHandlers(harness.taskSvc, nil, harness.taskRepo, nil, log)
	router := gin.New()
	router.Use(httpmw.Middleware(authSvc))
	registerExternalAgentAPI(routeParams{router: router, authSvc: authSvc, log: log}, handler)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/external/workspaces", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusNotFound, recorder.Code, recorder.Body.String())
}

func TestExternalAgentAPIDisabledModeReturnsNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	harness := newBootStateTestHarness(t)
	authSvc := newDisabledAuthService(t)
	log := newTestLogger()
	handler := taskhandlers.NewTaskHandlers(harness.taskSvc, nil, harness.taskRepo, nil, log)
	router := gin.New()
	router.Use(httpmw.Middleware(authSvc))
	registerExternalAgentAPI(routeParams{router: router, authSvc: authSvc, log: log}, handler)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/external/workspaces", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusNotFound, recorder.Code, recorder.Body.String())
}
