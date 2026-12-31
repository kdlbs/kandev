package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/task/dto"
	"github.com/kandev/kandev/internal/task/models"
	taskrepository "github.com/kandev/kandev/internal/task/repository"
	"github.com/kandev/kandev/internal/task/repository/completion"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	taskrepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/task/service"
	usermodels "github.com/kandev/kandev/internal/user/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
)

// captureOrchestrator records every LaunchSession request so tests can assert
// on the fields the handler set. prepErr, when non-nil, is returned from
// LaunchSession to short-circuit the two-phase create flow before its async
// start goroutine spawns (keeping assertions race-free).
type captureOrchestrator struct {
	mu                   sync.Mutex
	requests             []*orchestrator.LaunchSessionRequest
	prepErr              error
	startCreatedErr      error
	startCreatedResponse *orchestrator.LaunchSessionResponse
	startCreatedCalled   chan struct{}
}

func (m *captureOrchestrator) LaunchSession(_ context.Context, req *orchestrator.LaunchSessionRequest) (*orchestrator.LaunchSessionResponse, error) {
	m.mu.Lock()
	m.requests = append(m.requests, req)
	m.mu.Unlock()
	if req.Intent == orchestrator.IntentStartCreated && m.startCreatedCalled != nil {
		select {
		case m.startCreatedCalled <- struct{}{}:
		default:
		}
	}
	if req.Intent == orchestrator.IntentStartCreated {
		if m.startCreatedErr != nil {
			return nil, m.startCreatedErr
		}
		if m.startCreatedResponse != nil {
			return m.startCreatedResponse, nil
		}
	}
	if m.prepErr != nil {
		return nil, m.prepErr
	}
	return &orchestrator.LaunchSessionResponse{SessionID: "sess-1"}, nil
}

type captureAgentProfileRecentUseRecorder struct {
	profileIDs chan string
}

func (r *captureAgentProfileRecentUseRecorder) RecordAgentProfileRecentUse(
	_ context.Context,
	_ usermodels.AgentProfileRecentUseContext,
	profileID string,
) (*usermodels.AgentProfileRecentUse, error) {
	r.profileIDs <- profileID
	return &usermodels.AgentProfileRecentUse{ProfileIDs: []string{profileID}}, nil
}

func (m *captureOrchestrator) EnsureSession(_ context.Context, _ string, _ ...orchestrator.EnsureSessionOptions) (*orchestrator.EnsureSessionResponse, error) {
	return nil, nil
}

func TestQuickChatRequestBuildRepositoriesAcceptsPluralInput(t *testing.T) {
	var body httpStartQuickChatRequest
	require.NoError(t, json.Unmarshal([]byte(`{
		"repositories": [
			{"repository_id":"repo-1","base_branch":"main"},
			{"repository_id":"repo-2","base_branch":"develop"}
		]
	}`), &body))

	repos := body.buildRepositories()

	require.Len(t, repos, 2)
	assert.Equal(t, service.TaskRepositoryInput{RepositoryID: "repo-1", BaseBranch: "main"}, repos[0])
	assert.Equal(t, service.TaskRepositoryInput{RepositoryID: "repo-2", BaseBranch: "develop"}, repos[1])
}

func TestWorkspaceSourceHTTPStatusUsesTypedErrors(t *testing.T) {
	tests := []struct {
		err  error
		want int
	}{
		{service.ErrInvalidWorkspaceSource, http.StatusBadRequest},
		{service.ErrWorkspaceFolderManagedTaskRoot, http.StatusBadRequest},
		{service.ErrWorkspaceSourceConflict, http.StatusConflict},
		{service.ErrWorkspaceSourceActive, http.StatusConflict},
		{service.ErrUnsupportedWorkspaceSource, http.StatusUnprocessableEntity},
		{service.ErrWorkspaceSourceMaterialize, http.StatusUnprocessableEntity},
		{service.ErrInvalidWorkspaceRepositoryPlacement, http.StatusBadRequest},
		{service.ErrWorkspaceSourcePreviewStale, http.StatusConflict},
		{service.ErrWorkspaceExpansionUnavailable, http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, workspaceSourceHTTPStatus(tt.err))
	}
}

func TestWorkspaceFolderManagedTaskRootErrorUsesStableCode(t *testing.T) {
	body := taskErrorBody(service.ErrWorkspaceFolderManagedTaskRoot)
	assert.Equal(t, service.WorkspaceFolderManagedTaskRootErrorCode, body[errorDetailKeyErrorCode])
}

func TestWorkspaceSourceHTTPStatusMapsRepositoryNotFound(t *testing.T) {
	assert.Equal(t, http.StatusNotFound, workspaceSourceHTTPStatus(fmt.Errorf("wrapped: %w", taskrepository.ErrRepositoryNotFound)))
}

func TestParseHTTPWorkspaceSourcesPreservesSnakeCaseFields(t *testing.T) {
	sources, err := parseHTTPWorkspaceSources([]json.RawMessage{json.RawMessage(`{"kind":"repository","repository_id":"repo-1","base_branch":"main","checkout_branch":"feature/x","provider_host":"https://provider.example.test","provider_scope":"account-1"}`)})
	require.NoError(t, err)
	require.Len(t, sources, 1)
	assert.Equal(t, "repo-1", sources[0].RepositoryID)
	assert.Equal(t, "main", sources[0].BaseBranch)
	assert.Equal(t, "feature/x", sources[0].CheckoutBranch)
	assert.Equal(t, "https://provider.example.test", sources[0].ProviderHost)
	assert.Equal(t, "account-1", sources[0].ProviderScope)
}

func TestQuickChatResolveParamsRetainsCandidateForRepositoryContext(t *testing.T) {
	defaultExecutor := models.ExecutorIDLocal
	body := httpStartQuickChatRequest{
		AgentProfileID: "profile-1",
		RepositoryID:   "repo-1",
		BaseBranch:     "main",
	}

	params := body.resolveParams(&models.Workspace{DefaultExecutorID: &defaultExecutor})

	assert.Equal(t, models.ExecutorIDLocal, params.executorID)
}

type quickChatHandlerRepo struct {
	mockRepository
	taskRepos           []*models.TaskRepository
	task                *models.Task
	primarySession      *models.TaskSession
	repositoryErr       error
	createTaskCalls     int
	settleExternalIDErr error
	deleteTaskOnSettle  bool
	defaultExecutorID   string
	noDefaultExecutor   bool
	executorLookupErr   error
	profilesByExecutor  map[string][]*models.ExecutorProfile
	listProfilesErr     error
	listProfilesCalls   []string
	mergedMetadata      []map[string]interface{}
	mergeMetadataErr    error
}

func (r *quickChatHandlerRepo) GetExecutor(ctx context.Context, id string) (*models.Executor, error) {
	if r.executorLookupErr != nil {
		return nil, r.executorLookupErr
	}
	return r.mockRepository.GetExecutor(ctx, id)
}

func (r *quickChatHandlerRepo) GetWorkspace(_ context.Context, id string) (*models.Workspace, error) {
	defaultAgent := "profile-1"
	workspace := &models.Workspace{
		ID:                    id,
		DefaultAgentProfileID: &defaultAgent,
	}
	if r.noDefaultExecutor {
		return workspace, nil
	}
	defaultExecutor := models.ExecutorIDLocal
	if r.defaultExecutorID != "" {
		defaultExecutor = r.defaultExecutorID
	}
	workspace.DefaultExecutorID = &defaultExecutor
	return workspace, nil
}

func (r *quickChatHandlerRepo) ListExecutorProfiles(_ context.Context, executorID string) ([]*models.ExecutorProfile, error) {
	r.listProfilesCalls = append(r.listProfilesCalls, executorID)
	if r.listProfilesErr != nil {
		return nil, r.listProfilesErr
	}
	return r.profilesByExecutor[executorID], nil
}

func (r *quickChatHandlerRepo) GetExecutorProfile(_ context.Context, id string) (*models.ExecutorProfile, error) {
	for _, profiles := range r.profilesByExecutor {
		for _, profile := range profiles {
			if profile != nil && profile.ID == id {
				return profile, nil
			}
		}
	}
	return nil, repoerrors.ErrExecutorProfileNotFound
}

func (r *quickChatHandlerRepo) MergeTaskMetadata(_ context.Context, taskID string, metadata map[string]interface{}) error {
	if r.mergeMetadataErr != nil {
		return r.mergeMetadataErr
	}
	r.mergedMetadata = append(r.mergedMetadata, metadata)
	if r.task == nil || r.task.ID != taskID {
		return taskrepo.ErrTaskNotFound
	}
	if r.task.Metadata == nil {
		r.task.Metadata = make(map[string]interface{})
	}
	for key, value := range metadata {
		r.task.Metadata[key] = value
	}
	return nil
}

func (r *quickChatHandlerRepo) GetRepository(_ context.Context, id string) (*models.Repository, error) {
	if r.repositoryErr != nil {
		return nil, r.repositoryErr
	}
	return &models.Repository{ID: id, WorkspaceID: "ws-1", Name: id, DefaultBranch: "main"}, nil
}

func (r *quickChatHandlerRepo) CreateTask(_ context.Context, task *models.Task) error {
	r.createTaskCalls++
	r.task = task
	return nil
}

func (r *quickChatHandlerRepo) GetTask(_ context.Context, id string) (*models.Task, error) {
	if r.task != nil && r.task.ID == id {
		return r.task, nil
	}
	return nil, taskrepo.ErrTaskNotFound
}

func (r *quickChatHandlerRepo) GetTaskByExternalID(_ context.Context, workspaceID, externalID string) (*models.Task, error) {
	if r.task != nil && r.task.WorkspaceID == workspaceID && r.task.ExternalID == externalID {
		return r.task, nil
	}
	return nil, taskrepo.ErrTaskNotFound
}

func (r *quickChatHandlerRepo) SettleTaskExternalID(_ context.Context, taskID, externalID string, settledAt time.Time) (bool, error) {
	if r.settleExternalIDErr != nil {
		return false, r.settleExternalIDErr
	}
	if r.deleteTaskOnSettle {
		r.task = nil
		return false, nil
	}
	if r.task == nil || r.task.ID != taskID || r.task.ExternalID != externalID || r.task.ExternalIDSettledAt != nil {
		return false, nil
	}
	r.task.ExternalIDSettledAt = &settledAt
	return true, nil
}

func (r *quickChatHandlerRepo) GetPrimarySessionByTaskID(_ context.Context, taskID string) (*models.TaskSession, error) {
	if r.primarySession != nil && r.primarySession.TaskID == taskID {
		return r.primarySession, nil
	}
	return nil, taskrepo.ErrNoPrimarySession
}

func (r *quickChatHandlerRepo) CreateTaskRepository(_ context.Context, taskRepo *models.TaskRepository) error {
	r.taskRepos = append(r.taskRepos, taskRepo)
	return nil
}

func (r *quickChatHandlerRepo) ListTaskRepositories(_ context.Context, _ string) ([]*models.TaskRepository, error) {
	return r.taskRepos, nil
}

func newQuickChatHandlerForTest(t *testing.T) (*TaskHandlers, *captureOrchestrator, *quickChatHandlerRepo) {
	t.Helper()
	log := newTestLogger(t)
	repo := &quickChatHandlerRepo{mockRepository: mockRepository{
		executors: map[string]*models.Executor{
			models.ExecutorIDLocal: {
				ID:       models.ExecutorIDLocal,
				Name:     "Local",
				Type:     models.ExecutorTypeLocal,
				Status:   models.ExecutorStatusActive,
				IsSystem: true,
			},
			models.ExecutorIDWorktree: {
				ID:       models.ExecutorIDWorktree,
				Name:     "Worktree",
				Type:     models.ExecutorTypeWorktree,
				Status:   models.ExecutorStatusActive,
				IsSystem: true,
			},
		},
	}}
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	orch := &captureOrchestrator{}
	return &TaskHandlers{service: svc, orchestrator: orch, logger: log}, orch, repo
}

func TestHTTPStartQuickChatRejectsInvalidRepositoryShapes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name string
		body string
	}{
		{
			name: "mixed legacy and plural repositories",
			body: `{"repository_id":"repo-legacy","repositories":[{"repository_id":"repo-1","base_branch":"main"}]}`,
		},
		{
			name: "same repository twice",
			body: `{"repositories":[{"repository_id":"repo-1","base_branch":"main"},{"repository_id":"repo-1","base_branch":"develop"}]}`,
		},
		{
			name: "empty repository id",
			body: `{"repositories":[{"repository_id":"","base_branch":"main"}]}`,
		},
		{
			name: "empty base branch",
			body: `{"repositories":[{"repository_id":"repo-1","base_branch":""}]}`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h, orch, _ := newQuickChatHandlerForTest(t)
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/workspaces/ws-1/quick-chat", strings.NewReader(tc.body))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Params = gin.Params{{Key: "id", Value: "ws-1"}}

			h.httpStartQuickChat(c)

			assert.Equal(t, http.StatusBadRequest, rec.Code, "body: %s", rec.Body.String())
			assert.Empty(t, orch.requests)
		})
	}
}

func TestHTTPStartQuickChatForwardsAutoTitleAndKeepsProvisionalTitle(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, orch, repo := newQuickChatHandlerForTest(t)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/workspaces/ws-1/quick-chat", strings.NewReader(`{
		"title":"Agent A - Chat 1",
		"agent_profile_id":"profile-1",
		"auto_title":true
	}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "id", Value: "ws-1"}}

	h.httpStartQuickChat(c)

	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	require.NotNil(t, repo.task)
	assert.Equal(t, "Agent A - Chat 1", repo.task.Title)
	assert.True(t, models.IsAgentTitlePending(repo.task.Metadata))
	assert.Equal(t, 1, quickChatIntentCount(orch, orchestrator.IntentPrepare))
}

func TestHTTPStartQuickChatWithoutAutoTitleDoesNotMarkPendingTitle(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, orch, repo := newQuickChatHandlerForTest(t)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/workspaces/ws-1/quick-chat", strings.NewReader(`{
		"title":"Ordinary quick chat",
		"agent_profile_id":"profile-1",
		"auto_title":false
	}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "id", Value: "ws-1"}}

	h.httpStartQuickChat(c)

	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	require.NotNil(t, repo.task)
	assert.False(t, models.IsAgentTitlePending(repo.task.Metadata))
	assert.Equal(t, 1, quickChatIntentCount(orch, orchestrator.IntentPrepare))
}

// TestStartAgentForNewTask_SetsDeferredStart pins the call-site half of the
// passthrough start_agent prompt-delivery fix: the synchronous prepare must
// carry DeferredStart=true so launchPrepare does not eagerly upgrade a
// passthrough profile into a promptless PTY launch and pre-empt the
// prompt-bearing IntentStartCreated that follows. A prepare error returns a
// nil dispatch, and dispatchTaskSession no-ops on a nil dispatch — the
// caller structurally cannot reach the async start goroutine without a
// successful prepare, so the assertion reads orch.requests without racing it.
func TestStartAgentForNewTask_SetsDeferredStart(t *testing.T) {
	orch := &captureOrchestrator{prepErr: errors.New("prepare failed")}
	h := &TaskHandlers{orchestrator: orch, logger: newTestLogger(t)}

	resp := &createTaskResponse{}
	body := httpCreateTaskRequest{StartAgent: true, AgentProfileID: "profile-1"}
	dispatch := h.prepareStartAgentSession(context.Background(), resp, "task-1", body, "step-1")
	require.Nil(t, dispatch, "a prepare failure must not produce a dispatch")
	h.dispatchTaskSession(context.Background(), "task-1", "do the thing", body, dispatch)

	orch.mu.Lock()
	defer orch.mu.Unlock()
	require.Len(t, orch.requests, 1, "prepare error must short-circuit before the async start goroutine")
	prep := orch.requests[0]
	assert.Equal(t, orchestrator.IntentPrepare, prep.Intent)
	assert.True(t, prep.DeferredStart,
		"sync prepare must defer the start so the passthrough PTY is launched with the prompt by the follow-up IntentStartCreated")
}

func TestDispatchTaskSessionMarksExplicitCreationPrompt(t *testing.T) {
	called := make(chan struct{}, 1)
	orch := &captureOrchestrator{
		startCreatedCalled:   called,
		startCreatedResponse: &orchestrator.LaunchSessionResponse{Success: true, SessionID: "session-1"},
	}
	h := &TaskHandlers{orchestrator: orch, logger: newTestLogger(t)}

	h.dispatchTaskSession(
		context.Background(),
		"task-1",
		"initial request",
		httpCreateTaskRequest{WorkflowStepID: "step-explicit", AgentProfileID: "profile-1"},
		&startAgentDispatch{sessionID: "session-1", initialCreatePrompt: true},
	)
	select {
	case <-called:
	case <-time.After(time.Second):
		t.Fatal("async IntentStartCreated launch did not complete")
	}

	orch.mu.Lock()
	defer orch.mu.Unlock()
	require.Len(t, orch.requests, 1)
	assert.True(t, orch.requests[0].InitialCreatePrompt)
}

func TestDispatchTaskSessionRecordsOnlyTheSuccessfulEffectiveProfile(t *testing.T) {
	t.Run("successful launch uses the resolved profile", func(t *testing.T) {
		recorder := &captureAgentProfileRecentUseRecorder{profileIDs: make(chan string, 1)}
		orch := &captureOrchestrator{startCreatedResponse: &orchestrator.LaunchSessionResponse{
			Success:        true,
			SessionID:      "session-1",
			AgentProfileID: "workflow-profile",
		}}
		h := &TaskHandlers{
			orchestrator:                  orch,
			agentProfileRecentUseRecorder: recorder,
			logger:                        newTestLogger(t),
		}

		h.dispatchTaskSession(
			context.Background(),
			"task-1",
			"do the thing",
			httpCreateTaskRequest{AgentProfileID: "requested-profile"},
			&startAgentDispatch{sessionID: "session-1"},
		)

		select {
		case profileID := <-recorder.profileIDs:
			assert.Equal(t, "workflow-profile", profileID)
		case <-time.After(time.Second):
			t.Fatal("successful launch did not record profile recency")
		}
	})

	t.Run("failed launch does not record recency", func(t *testing.T) {
		recorder := &captureAgentProfileRecentUseRecorder{profileIDs: make(chan string, 1)}
		orch := &captureOrchestrator{startCreatedErr: errors.New("launch failed")}
		h := &TaskHandlers{
			orchestrator:                  orch,
			agentProfileRecentUseRecorder: recorder,
			logger:                        newTestLogger(t),
		}

		h.dispatchTaskSession(
			context.Background(),
			"task-1",
			"do the thing",
			httpCreateTaskRequest{AgentProfileID: "requested-profile"},
			&startAgentDispatch{sessionID: "session-1"},
		)

		select {
		case profileID := <-recorder.profileIDs:
			t.Fatalf("failed launch recorded profile %q", profileID)
		case <-time.After(50 * time.Millisecond):
		}
	})
}

func TestEligibleInitialCreatePromptRequiresOriginalExplicitStepAndText(t *testing.T) {
	tests := []struct {
		name string
		body httpCreateTaskRequest
		want bool
	}{
		{name: "eligible", body: httpCreateTaskRequest{StartAgent: true, WorkflowStepID: "step-1", Description: "build"}, want: true},
		{name: "inferred step", body: httpCreateTaskRequest{StartAgent: true, Description: "build"}, want: false},
		{name: "empty text", body: httpCreateTaskRequest{StartAgent: true, WorkflowStepID: "step-1"}, want: false},
		{name: "prepare only", body: httpCreateTaskRequest{WorkflowStepID: "step-1", Description: "build"}, want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, eligibleInitialCreatePrompt(tc.body))
		})
	}
}

// configChatRepo returns a non-nil workspace so resolveConfigChatDefaults does
// not nil-deref; everything else inherits mockRepository's no-op stubs.
type configChatRepo struct {
	mockRepository
}

func (r *configChatRepo) GetWorkspace(_ context.Context, id string) (*models.Workspace, error) {
	return &models.Workspace{ID: id}, nil
}

// TestHttpStartConfigChat_SetsDeferredStart pins the second call site of the
// passthrough prompt-delivery fix. Unlike start_agent (always deferred), config
// chat defers the start only when a prompt is present — with no prompt there is
// no follow-up start, so the passthrough upgrade must stay on to give the
// terminal a PTY. Both branches are load-bearing, so both are pinned. The prepare
// LaunchSession is invoked synchronously before the async launchConfigChatAgent
// goroutine spawns, so requests[0] is the prepare and is read under the mock's
// mutex — race-free without asserting the (timing-dependent) total count.
func TestHttpStartConfigChat_SetsDeferredStart(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := newTestLogger(t)

	cases := []struct {
		name              string
		prompt            string
		wantDeferredStart bool
	}{
		{name: "prompt present defers the start", prompt: "configure my workflow", wantDeferredStart: true},
		{name: "no prompt keeps the eager PTY upgrade", prompt: "", wantDeferredStart: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &configChatRepo{}
			svc := service.NewService(service.Repos{
				Workspaces: repo, Tasks: repo, TaskRepos: repo,
				Workflows: repo, Messages: repo, Turns: repo,
				Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
				Executors: repo, Environments: repo, TaskEnvironments: repo,
				Reviews: repo,
			}, nil, log, service.RepositoryDiscoveryConfig{})
			orch := &captureOrchestrator{}
			h := &TaskHandlers{service: svc, orchestrator: orch, logger: log}

			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			body := `{"agent_profile_id":"cfg-profile","prompt":` + strconv.Quote(tc.prompt) + `}`
			c.Request = httptest.NewRequest(http.MethodPost, "/workspaces/ws-1/config-chat", strings.NewReader(body))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Params = gin.Params{{Key: "id", Value: "ws-1"}}

			h.httpStartConfigChat(c)

			orch.mu.Lock()
			defer orch.mu.Unlock()
			require.GreaterOrEqual(t, len(orch.requests), 1, "the synchronous prepare must have been issued")
			prep := orch.requests[0]
			assert.Equal(t, orchestrator.IntentPrepare, prep.Intent, "first call is the synchronous prepare")
			assert.Equal(t, tc.wantDeferredStart, prep.DeferredStart,
				"config-chat prepare must defer the start iff a prompt will be delivered by the follow-up IntentStartCreated")
		})
	}
}

type captureCreateTaskRepo struct {
	mockRepository
	captured         *models.Task
	taskRepositories []*models.TaskRepository
	updateStateErr   error
}

type missingWorkflowCreateTaskRepo struct {
	captureCreateTaskRepo
}

type wipCreateTaskRepo struct {
	captureCreateTaskRepo
}

func (*wipCreateTaskRepo) CreateTask(_ context.Context, _ *models.Task) error {
	return wfmodels.NewWIPLimitError("review", 2, 2)
}

func (*missingWorkflowCreateTaskRepo) GetWorkflow(_ context.Context, id string) (*models.Workflow, error) {
	return nil, fmt.Errorf("workflow not found: %s", id)
}

type captureTaskCreateLastUsedRecorder struct {
	calls int
	got   usermodels.TaskCreateLastUsed
}

type repositoryRecentUseCall struct {
	workspaceID   string
	repositoryIDs []string
}

type captureRepositoryRecentUseRecorder struct {
	calls chan repositoryRecentUseCall
	err   error
}

type blockingRepositoryRecentUseRecorder struct {
	started   chan struct{}
	release   chan struct{}
	completed chan struct{}
	call      repositoryRecentUseCall
}

func (r *captureRepositoryRecentUseRecorder) RecordRepositoryRecentUse(
	_ context.Context,
	workspaceID string,
	repositoryIDs []string,
) (*usermodels.RepositoryRecentUse, error) {
	r.calls <- repositoryRecentUseCall{workspaceID: workspaceID, repositoryIDs: append([]string(nil), repositoryIDs...)}
	return nil, r.err
}

func (r *blockingRepositoryRecentUseRecorder) RecordRepositoryRecentUse(
	_ context.Context,
	workspaceID string,
	repositoryIDs []string,
) (*usermodels.RepositoryRecentUse, error) {
	r.call = repositoryRecentUseCall{workspaceID: workspaceID, repositoryIDs: append([]string(nil), repositoryIDs...)}
	close(r.started)
	<-r.release
	close(r.completed)
	return nil, nil
}

func requireRepositoryRecentUseCall(t *testing.T, recorder *captureRepositoryRecentUseRecorder, workspaceID string, repositoryIDs []string) {
	t.Helper()
	select {
	case got := <-recorder.calls:
		assert.Equal(t, workspaceID, got.workspaceID)
		assert.Equal(t, repositoryIDs, got.repositoryIDs)
	case <-time.After(time.Second):
		t.Fatal("successful task mutation did not record repository recency")
	}
}

func (m *captureTaskCreateLastUsedRecorder) RecordTaskCreateLastUsed(_ context.Context, patch usermodels.TaskCreateLastUsed) error {
	m.calls++
	m.got = patch
	return nil
}

func (m *captureCreateTaskRepo) GetWorkspaceTaskPrefix(_ context.Context, _ string) (string, string, error) {
	return "KAN", "wf-office", nil
}

func (m *captureCreateTaskRepo) GetWorkflow(_ context.Context, id string) (*models.Workflow, error) {
	return &models.Workflow{ID: id, WorkspaceID: "ws-1"}, nil
}

func (m *captureCreateTaskRepo) GetStep(_ context.Context, id string) (*wfmodels.WorkflowStep, error) {
	return &wfmodels.WorkflowStep{ID: id, WorkflowID: "wf-1"}, nil
}

func (m *captureCreateTaskRepo) GetNextStepByPosition(
	context.Context,
	string,
	int,
) (*wfmodels.WorkflowStep, error) {
	return nil, nil
}

func (m *captureCreateTaskRepo) GetRepository(_ context.Context, id string) (*models.Repository, error) {
	if id == "repo-2" {
		return &models.Repository{ID: id, WorkspaceID: "ws-1", DefaultBranch: "main"}, nil
	}
	return nil, errors.New("repository not found")
}

func (m *captureCreateTaskRepo) CreateTask(_ context.Context, task *models.Task) error {
	m.captured = task
	return nil
}

func (m *captureCreateTaskRepo) ListTaskRepositories(context.Context, string) ([]*models.TaskRepository, error) {
	return m.taskRepositories, nil
}

func (m *captureCreateTaskRepo) GetTask(_ context.Context, id string) (*models.Task, error) {
	if m.captured == nil || m.captured.ID != id {
		return nil, errors.New("task not found")
	}
	return m.captured, nil
}

func (m *captureCreateTaskRepo) UpdateTaskState(_ context.Context, id string, state v1.TaskState) error {
	if m.captured == nil || m.captured.ID != id {
		return errors.New("task not found")
	}
	if m.updateStateErr != nil {
		return m.updateStateErr
	}
	m.captured.State = state
	return nil
}

// TestHTTPCreateTask_ProjectIDReachesOfficePath guards the wiring that broke
// the office "New Task" dialog: when the request body sets project_id (and
// omits workflow_id), the handler must forward it to the service so
// isOfficeRequest() returns true and the workflow is auto-resolved. Without
// this, requests fall through to the kanban validator with
// "workflow_id is required for non-ephemeral tasks".
func TestHTTPCreateTask_ProjectIDReachesOfficePath(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := newTestLogger(t)

	repo := &captureCreateTaskRepo{}
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	h := &TaskHandlers{service: svc, logger: log}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/tasks", strings.NewReader(`{
		"workspace_id": "ws-1",
		"title": "Analyse integrations",
		"project_id": "proj-1",
		"repositories": [],
		"priority": "medium"
	}`))
	c.Request.Header.Set("Content-Type", "application/json")

	h.httpCreateTask(c)

	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	require.NotNil(t, repo.captured, "service.CreateTask was not called")
	assert.Equal(t, "proj-1", repo.captured.ProjectID)
	assert.Equal(t, "wf-office", repo.captured.WorkflowID, "office workflow should be auto-resolved")
}

func TestHTTPCreateTaskAutoTitleUsesPromptWordsAndPendingMarker(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := newTestLogger(t)
	repo := &captureCreateTaskRepo{}
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	svc.SetWorkflowStepGetter(repo)
	h := &TaskHandlers{service: svc, logger: log}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/tasks", strings.NewReader(`{
		"workspace_id":"ws-1",
		"workflow_id":"wf-1",
		"workflow_step_id":"step-1",
		"auto_title":true,
		"description":"  Add\n a better   task title for this request  "
	}`))
	c.Request.Header.Set("Content-Type", "application/json")

	h.httpCreateTask(c)

	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	require.NotNil(t, repo.captured)
	assert.Equal(t, "Add a better task title for", repo.captured.Title)
	assert.True(t, models.IsAgentTitlePending(repo.captured.Metadata))
}

func TestHTTPCreateTaskAutoTitleRequiresPrompt(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := newTestLogger(t)
	repo := &captureCreateTaskRepo{}
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	h := &TaskHandlers{service: svc, logger: log}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/tasks", strings.NewReader(`{
		"workspace_id":"ws-1",
		"workflow_id":"wf-1",
		"auto_title":true,
		"description":"   "
	}`))
	c.Request.Header.Set("Content-Type", "application/json")

	h.httpCreateTask(c)

	assert.Equal(t, http.StatusBadRequest, rec.Code, "body: %s", rec.Body.String())
	assert.Nil(t, repo.captured)
}

func TestHTTPCreateTaskRejectsOverlongTitle(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := newTestLogger(t)
	repo := &captureCreateTaskRepo{}
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	repositoryRecorder := &captureRepositoryRecentUseRecorder{calls: make(chan repositoryRecentUseCall, 1), err: errors.New("storage unavailable")}
	h := &TaskHandlers{service: svc, repositoryRecentUseRecorder: repositoryRecorder, logger: log}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/tasks", strings.NewReader(`{
		"workspace_id": "ws-1",
		"workflow_id": "wf-1",
		"title": "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx",
		"repositories": [{"repository_id":"repo-2"}]
	}`))
	c.Request.Header.Set("Content-Type", "application/json")

	h.httpCreateTask(c)

	assert.Equal(t, http.StatusBadRequest, rec.Code, "body: %s", rec.Body.String())
	assert.Nil(t, repo.captured, "overlong title must not reach repository persistence")
	select {
	case call := <-repositoryRecorder.calls:
		t.Fatalf("rejected task creation recorded repository recency: %+v", call)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestHTTPCreateTaskRecordsFinalLastUsedSelections(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := newTestLogger(t)

	repo := &captureCreateTaskRepo{taskRepositories: []*models.TaskRepository{{RepositoryID: "repo-2"}}}
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	svc.SetWorkflowStepGetter(repo)
	recorder := &captureTaskCreateLastUsedRecorder{}
	repositoryRecorder := &blockingRepositoryRecentUseRecorder{
		started: make(chan struct{}), release: make(chan struct{}), completed: make(chan struct{}),
	}
	releaseRecorder := func() {
		select {
		case <-repositoryRecorder.release:
		default:
			close(repositoryRecorder.release)
		}
	}
	defer releaseRecorder()
	h := &TaskHandlers{service: svc, taskCreateLastUsedRecorder: recorder, repositoryRecentUseRecorder: repositoryRecorder, logger: log}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/tasks", strings.NewReader(`{
		"workspace_id": "ws-1",
		"workflow_id": "wf-1",
		"workflow_step_id": "step-1",
		"title": "Use current selections",
		"repositories": [{
			"repository_id": "repo-2",
			"base_branch": "main",
			"checkout_branch": "feature/current"
		}],
		"agent_profile_id": "agent-2",
		"executor_profile_id": "exec-profile-2"
	}`))
	c.Request.Header.Set("Content-Type", "application/json")

	httpDone := make(chan struct{})
	go func() {
		h.httpCreateTask(c)
		close(httpDone)
	}()
	select {
	case <-repositoryRecorder.started:
	case <-time.After(time.Second):
		t.Fatal("successful task creation did not start repository recency recording")
	}
	select {
	case <-httpDone:
	case <-time.After(time.Second):
		t.Fatal("HTTP task creation waited for repository recency persistence")
	}
	releaseRecorder()
	select {
	case <-repositoryRecorder.completed:
	case <-time.After(time.Second):
		t.Fatal("repository recency recorder did not finish after release")
	}

	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	require.Equal(t, 1, recorder.calls)
	assert.Equal(t, repositoryRecentUseCall{workspaceID: "ws-1", repositoryIDs: []string{"repo-2"}}, repositoryRecorder.call)
	assert.Equal(t, usermodels.TaskCreateLastUsed{
		RepositoryID:           "repo-2",
		Branch:                 "feature/current",
		AgentProfileID:         "agent-2",
		ExecutorProfileID:      "exec-profile-2",
		WorkflowIDsByWorkspace: map[string]string{"ws-1": "wf-1"},
	}, recorder.got)
}

func TestHTTPCreateTaskRecordsRepositoryWithoutProfileIDs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := newTestLogger(t)

	repo := &captureCreateTaskRepo{}
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	svc.SetWorkflowStepGetter(repo)
	recorder := &captureTaskCreateLastUsedRecorder{}
	h := &TaskHandlers{service: svc, taskCreateLastUsedRecorder: recorder, logger: log}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/tasks", strings.NewReader(`{
		"workspace_id": "ws-1",
		"workflow_id": "wf-1",
		"workflow_step_id": "step-1",
		"title": "Passive API task",
		"repositories": [{
			"repository_id": "repo-2",
			"base_branch": "main"
		}]
	}`))
	c.Request.Header.Set("Content-Type", "application/json")

	h.httpCreateTask(c)

	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	require.Equal(t, 1, recorder.calls)
	assert.Equal(t, usermodels.TaskCreateLastUsed{
		RepositoryID:           "repo-2",
		Branch:                 "main",
		WorkflowIDsByWorkspace: map[string]string{"ws-1": "wf-1"},
	}, recorder.got)
}

func TestConvertCreateTaskRepositoriesForwardsPRNumber(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)

	repos, ok := convertCreateTaskRepositories(c, []httpTaskRepositoryInput{{
		GitHubURL:      "https://github.com/kdlbs/kandev",
		BaseBranch:     "main",
		CheckoutBranch: "feature/fork-pr",
		PRNumber:       1567,
	}})

	require.True(t, ok)
	require.Len(t, repos, 1)
	assert.Equal(t, dto.TaskRepositoryInput{
		BaseBranch:     "main",
		CheckoutBranch: "feature/fork-pr",
		PRNumber:       1567,
		GitHubURL:      "https://github.com/kdlbs/kandev",
	}, repos[0])
}

func TestConvertCreateTaskRepositoriesPreservesMixedOrderAndProviderIdentity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)

	repos, ok := convertCreateTaskRepositories(c, []httpTaskRepositoryInput{
		{RepositoryID: "repo-local", BaseBranch: "develop", CheckoutBranch: "feature/local", CheckoutSource: "remote_origin", ExpectedOrigin: "https://github.com/acme/local.git"},
		{
			RemoteURL: "https://git.example.test/acme/remote.git", BaseBranch: "main",
			CheckoutBranch: "feature/remote", Provider: "fixture-source-control",
			ProviderHost: "https://git.example.test", ProviderScope: "workspace-a",
			ProviderRepoID: "remote-42", ProviderOwner: "acme", ProviderName: "remote", PRNumber: 42,
		},
	})

	require.True(t, ok)
	require.Len(t, repos, 2)
	assert.Equal(t, dto.TaskRepositoryInput{
		RepositoryID: "repo-local", BaseBranch: "develop", CheckoutBranch: "feature/local",
		CheckoutSource: "remote_origin", ExpectedOrigin: "https://github.com/acme/local.git",
	}, repos[0])
	assert.Equal(t, dto.TaskRepositoryInput{
		RemoteURL: "https://git.example.test/acme/remote.git", BaseBranch: "main",
		CheckoutBranch: "feature/remote", Provider: "fixture-source-control",
		ProviderHost: "https://git.example.test", ProviderScope: "workspace-a",
		ProviderRepoID: "remote-42", ProviderOwner: "acme", ProviderName: "remote", PRNumber: 42,
	}, repos[1])
}

func TestBuildTaskCreateLastUsedPatchRecordsFirstWorkspaceRepository(t *testing.T) {
	patch := buildTaskCreateLastUsedPatch(httpCreateTaskRequest{
		AgentProfileID:    "agent-2",
		ExecutorProfileID: "exec-profile-2",
	}, []dto.TaskRepositoryInput{
		{RepositoryID: "repo-without-branch"},
		{RepositoryID: "repo-with-branch", CheckoutBranch: "feature/current"},
	})

	assert.Equal(t, usermodels.TaskCreateLastUsed{
		RepositoryID:      "repo-without-branch",
		AgentProfileID:    "agent-2",
		ExecutorProfileID: "exec-profile-2",
	}, patch)
}

func TestBuildTaskCreateLastUsedPatchRecordsWorkspaceWorkflow(t *testing.T) {
	patch := buildTaskCreateLastUsedPatch(httpCreateTaskRequest{
		WorkspaceID:       "workspace-1",
		WorkflowID:        "workflow-1",
		AgentProfileID:    "agent-2",
		ExecutorProfileID: "exec-profile-2",
	}, nil)

	assert.Equal(t, usermodels.TaskCreateLastUsed{
		WorkflowIDsByWorkspace: map[string]string{"workspace-1": "workflow-1"},
		AgentProfileID:         "agent-2",
		ExecutorProfileID:      "exec-profile-2",
	}, patch)
}

func TestBuildTaskCreateLastUsedPatchPreservesOrderedWorkspaceSources(t *testing.T) {
	sources := []service.WorkspaceSourceInput{
		{Kind: service.WorkspaceSourceFolder, LocalPath: "/work/assets", DisplayName: "assets"},
		{
			Kind:           service.WorkspaceSourceRepository,
			RepositoryID:   "repo-local",
			BaseBranch:     "main",
			CheckoutBranch: "feature/local",
			BranchPolicyID: "policy-1",
		},
		{
			Kind:           service.WorkspaceSourceRepository,
			RemoteURL:      "https://git.example.test/acme/api.git",
			Provider:       "fixture",
			ProviderRepoID: "remote-1",
			ProviderOwner:  "acme",
			ProviderName:   "api",
			PRNumber:       42,
		},
	}

	patch := buildTaskCreateLastUsedPatch(httpCreateTaskRequest{
		WorkspaceID:       "workspace-1",
		AgentProfileID:    "agent-1",
		ExecutorProfileID: "executor-1",
	}, nil, &sources)

	require.Equal(t, []usermodels.TaskCreateLastUsedSource{
		{Kind: "folder", LocalPath: "/work/assets", DisplayName: "assets"},
		{
			Kind: "repository", RepositoryID: "repo-local", BaseBranch: "main",
			CheckoutBranch: "feature/local", BranchPolicyID: "policy-1",
		},
		{
			Kind: "repository", RemoteURL: "https://git.example.test/acme/api.git",
			Provider: "fixture", ProviderRepoID: "remote-1", ProviderOwner: "acme",
			ProviderName: "api", PRNumber: 42,
		},
	}, patch.WorkspaceSourcesByWorkspace["workspace-1"])
	assert.Equal(t, "agent-1", patch.AgentProfileID)
	assert.Equal(t, "executor-1", patch.ExecutorProfileID)
}

func TestBuildTaskCreateLastUsedPatchPreservesExplicitEmptyWorkspaceSources(t *testing.T) {
	sources := []service.WorkspaceSourceInput{}
	patch := buildTaskCreateLastUsedPatch(httpCreateTaskRequest{
		WorkspaceID: "workspace-empty",
	}, nil, &sources)

	require.Contains(t, patch.WorkspaceSourcesByWorkspace, "workspace-empty")
	require.NotNil(t, patch.WorkspaceSourcesByWorkspace["workspace-empty"])
	assert.Empty(t, patch.WorkspaceSourcesByWorkspace["workspace-empty"])
}

func TestBuildTaskCreateLastUsedPatchUsesFreshBranchRequestBase(t *testing.T) {
	patch := buildTaskCreateLastUsedPatch(httpCreateTaskRequest{
		Repositories: []httpTaskRepositoryInput{{
			RepositoryID:   "repo-2",
			BaseBranch:     "main",
			CheckoutBranch: "task/use-current-selections",
			FreshBranch:    true,
		}},
	}, []dto.TaskRepositoryInput{{
		RepositoryID: "repo-2",
		BaseBranch:   "task/use-current-selections",
	}})

	assert.Equal(t, usermodels.TaskCreateLastUsed{
		RepositoryID: "repo-2",
		Branch:       "main",
	}, patch)
}

func TestBuildTaskCreateLastUsedPatchRecordsRepositoryWithoutBranch(t *testing.T) {
	patch := buildTaskCreateLastUsedPatch(httpCreateTaskRequest{
		AgentProfileID: "agent-2",
	}, []dto.TaskRepositoryInput{
		{RepositoryID: "repo-without-branch"},
	})

	assert.Equal(t, usermodels.TaskCreateLastUsed{
		RepositoryID:   "repo-without-branch",
		AgentProfileID: "agent-2",
	}, patch)
}

func TestBuildTaskCreateLastUsedPatchSkipsBranchWithoutWorkspaceRepository(t *testing.T) {
	patch := buildTaskCreateLastUsedPatch(httpCreateTaskRequest{
		AgentProfileID: "agent-2",
	}, []dto.TaskRepositoryInput{
		{LocalPath: "/tmp/repo", CheckoutBranch: "feature/local"},
		{GitHubURL: "https://github.com/kdlbs/example", BaseBranch: "main"},
	})

	assert.Equal(t, usermodels.TaskCreateLastUsed{
		AgentProfileID: "agent-2",
	}, patch)
}

func TestWSCreateTaskRecordsFinalLastUsedSelections(t *testing.T) {
	log := newTestLogger(t)

	repo := &captureCreateTaskRepo{taskRepositories: []*models.TaskRepository{{RepositoryID: "repo-2"}}}
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	svc.SetWorkflowStepGetter(repo)
	recorder := &captureTaskCreateLastUsedRecorder{}
	repositoryRecorder := &captureRepositoryRecentUseRecorder{calls: make(chan repositoryRecentUseCall, 1), err: errors.New("storage unavailable")}
	h := &TaskHandlers{service: svc, taskCreateLastUsedRecorder: recorder, repositoryRecentUseRecorder: repositoryRecorder, logger: log}

	msg, err := ws.NewRequest("msg-1", ws.ActionTaskCreate, map[string]any{
		"workspace_id":        "ws-1",
		"workflow_id":         "wf-1",
		"workflow_step_id":    "step-1",
		"title":               "Use current selections",
		"agent_profile_id":    "agent-2",
		"executor_profile_id": "exec-profile-2",
		"repositories": []map[string]any{{
			"repository_id":   "repo-2",
			"checkout_branch": "feature/current",
		}},
	})
	require.NoError(t, err)

	resp, err := h.wsCreateTask(context.Background(), msg)

	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, resp.Type)
	require.Equal(t, 1, recorder.calls)
	requireRepositoryRecentUseCall(t, repositoryRecorder, "ws-1", []string{"repo-2"})
	assert.Equal(t, usermodels.TaskCreateLastUsed{
		RepositoryID:           "repo-2",
		Branch:                 "feature/current",
		AgentProfileID:         "agent-2",
		ExecutorProfileID:      "exec-profile-2",
		WorkflowIDsByWorkspace: map[string]string{"ws-1": "wf-1"},
	}, recorder.got)
}

func TestWSCreateTaskReturnsValidationErrorForOverlongTitle(t *testing.T) {
	log := newTestLogger(t)
	repo := &captureCreateTaskRepo{}
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	h := &TaskHandlers{service: svc, logger: log}

	msg, err := ws.NewRequest("msg-title", ws.ActionTaskCreate, map[string]any{
		"workspace_id": "ws-1",
		"workflow_id":  "wf-1",
		"title":        "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx",
	})
	require.NoError(t, err)

	resp, err := h.wsCreateTask(context.Background(), msg)

	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeError, resp.Type)
	var payload ws.ErrorPayload
	require.NoError(t, json.Unmarshal(resp.Payload, &payload))
	assert.Equal(t, ws.ErrorCodeValidation, payload.Code)
	assert.Contains(t, payload.Message, "60")
	assert.Nil(t, repo.captured, "overlong title must not reach repository persistence")
}

func TestWSCreateTaskRecordsFreshBranchRequestBase(t *testing.T) {
	log := newTestLogger(t)

	repo := &captureCreateTaskRepo{}
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	svc.SetWorkflowStepGetter(repo)
	recorder := &captureTaskCreateLastUsedRecorder{}
	h := &TaskHandlers{service: svc, taskCreateLastUsedRecorder: recorder, logger: log}

	msg, err := ws.NewRequest("msg-1", ws.ActionTaskCreate, map[string]any{
		"workspace_id":     "ws-1",
		"workflow_id":      "wf-1",
		"workflow_step_id": "step-1",
		"title":            "Use fresh branch",
		"repositories": []map[string]any{{
			"repository_id":   "repo-2",
			"base_branch":     "main",
			"checkout_branch": "task/use-current-selections",
			"fresh_branch":    true,
		}},
	})
	require.NoError(t, err)

	resp, err := h.wsCreateTask(context.Background(), msg)

	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, resp.Type)
	require.Equal(t, 1, recorder.calls)
	assert.Equal(t, usermodels.TaskCreateLastUsed{
		RepositoryID:           "repo-2",
		Branch:                 "main",
		WorkflowIDsByWorkspace: map[string]string{"ws-1": "wf-1"},
	}, recorder.got)
}

func TestWSCreateTaskReturnsValidationErrorForMissingWorkflow(t *testing.T) {
	log := newTestLogger(t)
	repo := &missingWorkflowCreateTaskRepo{}
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	svc.SetWorkflowStepGetter(repo)
	h := &TaskHandlers{service: svc, logger: log}

	msg, err := ws.NewRequest("msg-1", ws.ActionTaskCreate, map[string]any{
		"workspace_id": "ws-1",
		"workflow_id":  "missing-workflow",
		"title":        "Broken workflow",
	})
	require.NoError(t, err)

	resp, err := h.wsCreateTask(context.Background(), msg)

	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeError, resp.Type)
	var payload ws.ErrorPayload
	require.NoError(t, json.Unmarshal(resp.Payload, &payload))
	assert.Equal(t, ws.ErrorCodeValidation, payload.Code)
	assert.Contains(t, payload.Message, "workflow not found")
}

func TestWSCreateTaskReturnsConflictForWIPLimit(t *testing.T) {
	log := newTestLogger(t)
	repo := &wipCreateTaskRepo{}
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	h := &TaskHandlers{service: svc, logger: log}

	msg, err := ws.NewRequest("msg-1", ws.ActionTaskCreate, map[string]any{
		"workspace_id": "ws-1",
		"workflow_id":  "wf-1",
		"title":        "Full review step",
	})
	require.NoError(t, err)

	resp, err := h.wsCreateTask(context.Background(), msg)
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeError, resp.Type)
	var payload ws.ErrorPayload
	require.NoError(t, json.Unmarshal(resp.Payload, &payload))
	assert.Equal(t, ws.ErrorCodeConflict, payload.Code)
	assert.Contains(t, payload.Message, "WIP limit")
}

func TestWSCreateTaskReturnsValidationErrorForStepOutsideWorkflow(t *testing.T) {
	log := newTestLogger(t)
	repo := &captureCreateTaskRepo{}
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	svc.SetWorkflowStepGetter(repo)
	h := &TaskHandlers{service: svc, logger: log}

	msg, err := ws.NewRequest("msg-1", ws.ActionTaskCreate, map[string]any{
		"workspace_id":     "ws-1",
		"workflow_id":      "wf-2",
		"workflow_step_id": "step-1",
		"title":            "Broken step",
	})
	require.NoError(t, err)

	resp, err := h.wsCreateTask(context.Background(), msg)

	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeError, resp.Type)
	var payload ws.ErrorPayload
	require.NoError(t, json.Unmarshal(resp.Payload, &payload))
	assert.Equal(t, ws.ErrorCodeValidation, payload.Code)
	assert.Contains(t, payload.Message, "workflow step not found")
}

func TestHTTPCreateTask_StartAgentReturnsSchedulingTask(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := newTestLogger(t)

	repo := &captureCreateTaskRepo{}
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	svc.SetWorkflowStepGetter(repo)
	startCreatedCalled := make(chan struct{}, 1)
	orch := &captureOrchestrator{startCreatedCalled: startCreatedCalled}
	h := &TaskHandlers{service: svc, orchestrator: orch, logger: log}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/tasks", strings.NewReader(`{
		"workspace_id": "ws-1",
		"workflow_id": "wf-1",
		"workflow_step_id": "step-1",
		"title": "Boot an agent",
		"description": "Do the thing",
		"priority": "medium",
		"agent_profile_id": "profile-1",
		"start_agent": true
	}`))
	c.Request.Header.Set("Content-Type", "application/json")

	h.httpCreateTask(c)

	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	var response createTaskResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	assert.Equal(t, v1.TaskStateScheduling, repo.captured.State)
	assert.Equal(t, v1.TaskStateScheduling, response.State)
	assert.Equal(t, "sess-1", response.TaskSessionID)
	requireStartCreatedLaunch(t, startCreatedCalled)
}

func TestHTTPCreateTask_StartAgentKeepsCreatedStateWhenSchedulingUpdateFails(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := newTestLogger(t)

	repo := &captureCreateTaskRepo{updateStateErr: errors.New("database locked")}
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	svc.SetWorkflowStepGetter(repo)
	startCreatedCalled := make(chan struct{}, 1)
	orch := &captureOrchestrator{startCreatedCalled: startCreatedCalled}
	h := &TaskHandlers{service: svc, orchestrator: orch, logger: log}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/tasks", strings.NewReader(`{
		"workspace_id": "ws-1",
		"workflow_id": "wf-1",
		"workflow_step_id": "step-1",
		"title": "Boot an agent",
		"description": "Do the thing",
		"priority": "medium",
		"agent_profile_id": "profile-1",
		"start_agent": true
	}`))
	c.Request.Header.Set("Content-Type", "application/json")

	h.httpCreateTask(c)

	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	var response createTaskResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	assert.Equal(t, v1.TaskStateCreated, repo.captured.State)
	assert.Equal(t, v1.TaskStateCreated, response.State)
	assert.Equal(t, "sess-1", response.TaskSessionID)
	requireStartCreatedLaunch(t, startCreatedCalled)
}

// TestHTTPCreateTask_PlanModeStartAgentPreservesPlanMode pins the task.create
// contract: plan_mode describes the execution prompt and must survive both
// task persistence and the deferred launch intent, even when start_agent is
// true.
func TestHTTPCreateTask_PlanModeStartAgentPreservesPlanMode(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := newTestLogger(t)

	repo := &captureCreateTaskRepo{}
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	svc.SetWorkflowStepGetter(repo)
	h := &TaskHandlers{service: svc, orchestrator: &captureOrchestrator{}, logger: log}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/tasks", strings.NewReader(`{
		"workspace_id": "ws-1",
		"workflow_id": "wf-1",
		"workflow_step_id": "step-1",
		"title": "Plan then boot",
		"description": "Plan a refactor and start an agent",
		"priority": "medium",
		"agent_profile_id": "profile-1",
		"start_agent": true,
		"plan_mode": true
	}`))
	c.Request.Header.Set("Content-Type", "application/json")

	h.httpCreateTask(c)

	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	require.NotNil(t, repo.captured, "CreateTask must persist the task")
	require.NotNil(t, repo.captured.Metadata, "task metadata must hold the deferred intent")

	deferredRaw, ok := repo.captured.Metadata[models.MetaKeyDeferredLaunch]
	require.True(t, ok, "start_agent=true must persist a deferred_launch intent")
	deferred, ok := deferredRaw.(map[string]interface{})
	require.True(t, ok, "deferred_launch intent must be a map[string]interface{}")
	pmFlag, present := deferred["plan_mode"]
	require.True(t, present, "the deferred intent must carry the plan_mode key (to assert the !StartAgent guard)")
	assert.Equal(t, true, pmFlag,
		"plan_mode=true must remain true in the deferred launch intent")
}

// TestHTTPCreateTask_PlanModePrepareSessionKeepsPlanMode pins the
// non-conflicting half of the matrix: a plan-mode task whose deferred
// intent is prepare (not start_agent) keeps plan_mode=true on the
// intent. Prepare does not launch the agent, so plan mode is allowed
// to ride through to the eventual prompt-bearing start path.
func TestHTTPCreateTask_PlanModePrepareSessionKeepsPlanMode(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := newTestLogger(t)

	repo := &captureCreateTaskRepo{}
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	svc.SetWorkflowStepGetter(repo)
	h := &TaskHandlers{service: svc, orchestrator: &captureOrchestrator{}, logger: log}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/tasks", strings.NewReader(`{
		"workspace_id": "ws-1",
		"workflow_id": "wf-1",
		"workflow_step_id": "step-1",
		"title": "Prepare plan session",
		"description": "Prepare a session under plan mode",
		"priority": "medium",
		"agent_profile_id": "profile-1",
		"prepare_session": true,
		"plan_mode": true
	}`))
	c.Request.Header.Set("Content-Type", "application/json")

	h.httpCreateTask(c)

	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	require.NotNil(t, repo.captured)
	deferredRaw, ok := repo.captured.Metadata[models.MetaKeyDeferredLaunch]
	require.True(t, ok)
	deferred, ok := deferredRaw.(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, true, deferred["plan_mode"],
		"plan_mode=true + prepare_session=true must persist plan_mode=true (prepare does not start an agent)")
}

func requireStartCreatedLaunch(t *testing.T, started <-chan struct{}) {
	t.Helper()
	select {
	case <-started:
	case <-time.After(1 * time.Second):
		t.Fatal("async IntentStartCreated launch did not complete")
	}
}

func TestValidateAttachments_DeliveryMode(t *testing.T) {
	base := v1.MessageAttachment{
		Type:     "resource",
		MimeType: "text/plain",
		Data:     "dGVzdA==",
	}

	tests := []struct {
		name         string
		deliveryMode string
		wantErr      string
	}{
		{name: "empty uses default", deliveryMode: ""},
		{name: "prompt is valid", deliveryMode: "prompt"},
		{name: "path is valid", deliveryMode: "path"},
		{name: "inline is rejected", deliveryMode: "inline", wantErr: "delivery_mode must be prompt or path"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			attachment := base
			attachment.DeliveryMode = tt.deliveryMode

			err := validateAttachments([]v1.MessageAttachment{attachment})
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func newTestLogger(t *testing.T) *logger.Logger {
	t.Helper()
	log, err := logger.NewLogger(logger.LoggingConfig{
		Level:      "debug",
		Format:     "console",
		OutputPath: "stdout",
	})
	if err != nil {
		t.Fatalf("Failed to create logger: %v", err)
	}
	return log
}

// subtaskCountRepo lets the subtask-count handler test drive
// ListChildren to specific values / errors without standing up a real
// SQLite repo.
type subtaskCountRepo struct {
	mockRepository
	children []*models.Task
	err      error
}

func (r *subtaskCountRepo) ListChildren(_ context.Context, _ string) ([]*models.Task, error) {
	return r.children, r.err
}

func (r *subtaskCountRepo) CountToolCallMessagesBySession(
	_ context.Context, _ []string,
) (map[string]int, error) {
	return nil, nil
}

func TestHTTPTaskSubtaskCount(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := newTestLogger(t)

	t.Run("returns count for task with subtasks", func(t *testing.T) {
		repo := &subtaskCountRepo{children: []*models.Task{{ID: "c1"}, {ID: "c2"}, {ID: "c3"}}}
		h := &TaskHandlers{repo: repo, logger: log}
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodGet, "/tasks/root/subtask-count", nil)
		c.Params = gin.Params{{Key: "id", Value: "root"}}

		h.httpTaskSubtaskCount(c)

		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
		assert.JSONEq(t, `{"count":3}`, rec.Body.String())
	})

	t.Run("returns zero for task with no subtasks", func(t *testing.T) {
		repo := &subtaskCountRepo{children: nil}
		h := &TaskHandlers{repo: repo, logger: log}
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodGet, "/tasks/root/subtask-count", nil)
		c.Params = gin.Params{{Key: "id", Value: "root"}}

		h.httpTaskSubtaskCount(c)

		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
		assert.JSONEq(t, `{"count":0}`, rec.Body.String())
	})

	t.Run("returns 500 with a generic error on repo failure", func(t *testing.T) {
		repo := &subtaskCountRepo{err: errors.New("sql: connection refused: postgres://user@host/db")}
		h := &TaskHandlers{repo: repo, logger: log}
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodGet, "/tasks/root/subtask-count", nil)
		c.Params = gin.Params{{Key: "id", Value: "root"}}

		h.httpTaskSubtaskCount(c)

		require.Equal(t, http.StatusInternalServerError, rec.Code)
		// Must NOT leak the raw error (would expose DSN / driver details).
		assert.NotContains(t, rec.Body.String(), "postgres://")
		assert.Contains(t, rec.Body.String(), "failed to count subtasks")
	})
}

func TestHandleSelectedMoveError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := newTestLogger(t)

	tests := []struct {
		name             string
		err              error
		want             int
		wantCode         string
		wantBodyContains string
	}{
		{
			name: "not found",
			err:  errors.New("task not found: task-1"),
			want: http.StatusNotFound,
		},
		{
			name:     "move conflict",
			err:      fmt.Errorf("task task-1 cannot be moved: %w (running)", service.ErrTaskMoveActiveSession),
			want:     http.StatusConflict,
			wantCode: moveConflictCodeActiveSession,
		},
		{
			name: "bad request validation",
			err:  errors.New("invalid workflow id"),
			want: http.StatusBadRequest,
		},
		{
			name:             "internal",
			err:              errors.New("failed to count target workflow step tasks: database is locked"),
			want:             http.StatusInternalServerError,
			wantBodyContains: "task move failed",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)

			handleSelectedMoveError(c, log, tc.err)

			assert.Equal(t, tc.want, rec.Code)
			if tc.wantCode != "" {
				var body map[string]any
				require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
				assert.Equal(t, tc.wantCode, body["code"])
			}
			if tc.wantBodyContains != "" {
				assert.Contains(t, rec.Body.String(), tc.wantBodyContains)
			}
		})
	}
}

type moveTaskConflictRepo struct {
	mockRepository
	task       *models.Task
	tasks      map[string]*models.Task
	workspaces map[string]*models.Workspace
	sessions   []*models.TaskSession
	workflows  map[string]*models.Workflow
}

func (m *moveTaskConflictRepo) GetWorkspace(_ context.Context, id string) (*models.Workspace, error) {
	if m.workspaces != nil {
		return m.workspaces[id], nil
	}
	return nil, nil
}

func (m *moveTaskConflictRepo) GetTask(ctx context.Context, id string) (*models.Task, error) {
	if m.tasks != nil {
		if task, ok := m.tasks[id]; ok {
			return task, nil
		}
	}
	return m.task, nil
}

func (m *moveTaskConflictRepo) UpdateTask(ctx context.Context, task *models.Task) error {
	m.task = task
	return nil
}

func (m *moveTaskConflictRepo) UpdateTaskWithExplicitPosition(ctx context.Context, task *models.Task) error {
	return m.UpdateTask(ctx, task)
}

func (m *moveTaskConflictRepo) UpdateTaskIfWorkflowMatchesWithCompletionAdmission(
	ctx context.Context,
	task *models.Task,
	expectedWorkflowID string,
	_ *completion.Admission,
) error {
	if m.task.WorkflowID != expectedWorkflowID {
		return repoerrors.ErrWorkflowResolutionConflict
	}
	return m.UpdateTask(ctx, task)
}

func (m *moveTaskConflictRepo) UpdateTaskPreservingDeferredLaunchWithCompletionAdmission(
	ctx context.Context,
	task *models.Task,
	_ *completion.Admission,
) error {
	return m.UpdateTask(ctx, task)
}

func (m *moveTaskConflictRepo) GetWorkflow(ctx context.Context, id string) (*models.Workflow, error) {
	if m.workflows != nil {
		if workflow, ok := m.workflows[id]; ok {
			return workflow, nil
		}
	}
	return &models.Workflow{ID: id, WorkspaceID: m.task.WorkspaceID}, nil
}

func (m *moveTaskConflictRepo) ListTaskSessions(ctx context.Context, taskID string) ([]*models.TaskSession, error) {
	return m.sessions, nil
}

func (m *moveTaskConflictRepo) GetPrimarySessionByTaskID(ctx context.Context, taskID string) (*models.TaskSession, error) {
	for _, session := range m.sessions {
		if session.TaskID == taskID && session.IsPrimary {
			return session, nil
		}
	}
	return nil, nil
}

func TestHTTPMoveTaskMapsMoveConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := newTestLogger(t)
	archivedAt := time.Now().UTC()

	tests := []struct {
		name     string
		task     *models.Task
		sessions []*models.TaskSession
	}{
		{
			name: "archived task",
			task: &models.Task{
				ID:             "task-archived",
				WorkspaceID:    "workspace-1",
				WorkflowID:     "wf-source",
				WorkflowStepID: "step-source",
				ArchivedAt:     &archivedAt,
			},
		},
		{
			name: "active non-primary session",
			task: &models.Task{
				ID:             "task-running",
				WorkspaceID:    "workspace-1",
				WorkflowID:     "wf-source",
				WorkflowStepID: "step-source",
			},
			sessions: []*models.TaskSession{{
				ID:     "session-running",
				TaskID: "task-running",
				State:  models.TaskSessionStateRunning,
			}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &moveTaskConflictRepo{task: tc.task, sessions: tc.sessions}
			svc := service.NewService(service.Repos{
				Workspaces: repo, Tasks: repo, TaskRepos: repo,
				Workflows: repo, Messages: repo, Turns: repo,
				Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
				Executors: repo, Environments: repo, TaskEnvironments: repo,
				Reviews: repo,
			}, nil, log, service.RepositoryDiscoveryConfig{})
			h := &TaskHandlers{service: svc, logger: log}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Params = gin.Params{{Key: "id", Value: tc.task.ID}}
			c.Request = httptest.NewRequest(http.MethodPost, "/tasks/"+tc.task.ID+"/move", strings.NewReader(`{
				"workflow_id": "wf-target",
				"workflow_step_id": "step-target",
				"position": 0
			}`))
			c.Request.Header.Set("Content-Type", "application/json")

			h.httpMoveTask(c)

			assert.Equal(t, http.StatusConflict, rec.Code)
		})
	}
}

func TestHTTPMoveTaskAllowsRunningPrimarySession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := newTestLogger(t)
	task := &models.Task{
		ID:             "task-running-primary",
		WorkspaceID:    "workspace-1",
		WorkflowID:     "wf-source",
		WorkflowStepID: "step-source",
	}
	repo := &moveTaskConflictRepo{
		task: task,
		sessions: []*models.TaskSession{{
			ID:        "session-running-primary",
			TaskID:    task.ID,
			State:     models.TaskSessionStateRunning,
			IsPrimary: true,
		}},
	}
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	h := &TaskHandlers{service: svc, logger: log}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Params = gin.Params{{Key: "id", Value: task.ID}}
	c.Request = httptest.NewRequest(http.MethodPost, "/tasks/"+task.ID+"/move", strings.NewReader(`{
		"workflow_id": "wf-target",
		"workflow_step_id": "step-target",
		"position": 0
	}`))
	c.Request.Header.Set("Content-Type", "application/json")

	h.httpMoveTask(c)

	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	assert.Equal(t, "wf-target", repo.task.WorkflowID)
	assert.Equal(t, "step-target", repo.task.WorkflowStepID)
}

// markSessionReadRepo layers message storage and a mutable
// UpdateTaskSessionLastReadMessageID on top of mockRepository's session map,
// mirroring the real repository's narrow single-column write and
// not-found behavior closely enough to exercise httpMarkSessionRead's error
// classification (404 for a missing session, 400 for everything else).
type markSessionReadRepo struct {
	mockRepository
	messages map[string]*models.Message
	// getMessageErr, when set, simulates an unexpected repository/DB failure
	// from GetMessage (as opposed to the ordinary "message not found" case).
	getMessageErr error
}

func (m *markSessionReadRepo) GetMessage(_ context.Context, id string) (*models.Message, error) {
	if m.getMessageErr != nil {
		return nil, m.getMessageErr
	}
	msg, ok := m.messages[id]
	if !ok {
		return nil, sql.ErrNoRows
	}
	return msg, nil
}

func (m *markSessionReadRepo) UpdateTaskSessionLastReadMessageID(_ context.Context, id, messageID string) error {
	session, ok := m.sessions[id]
	if !ok {
		return fmt.Errorf("%w: agent session not found: %s", models.ErrTaskSessionNotFound, id)
	}
	session.LastReadMessageID = messageID
	return nil
}

func (m *markSessionReadRepo) CountToolCallMessagesBySession(context.Context, []string) (map[string]int, error) {
	return nil, nil
}

func newMarkSessionReadService(t *testing.T, repo *markSessionReadRepo, log *logger.Logger) *service.Service {
	t.Helper()
	return service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
}

func newMarkSessionReadRouter(t *testing.T, repo *markSessionReadRepo, log *logger.Logger) *gin.Engine {
	t.Helper()
	router := gin.New()
	NewTaskHandlers(newMarkSessionReadService(t, repo, log), nil, repo, nil, log).registerHTTP(router)
	return router
}

func TestHTTPMarkSessionReadAdvancesCursor(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := newTestLogger(t)
	repo := &markSessionReadRepo{
		mockRepository: mockRepository{
			sessions: map[string]*models.TaskSession{
				"session-1": {ID: "session-1", TaskID: "task-1"},
			},
		},
		messages: map[string]*models.Message{
			"msg-1": {ID: "msg-1", TaskSessionID: "session-1"},
		},
	}
	router := newMarkSessionReadRouter(t, repo, log)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/task-sessions/session-1/mark-read",
		strings.NewReader(`{"message_id":"msg-1"}`))
	req.Header.Set("Content-Type", "application/json")

	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	assert.Equal(t, "msg-1", repo.sessions["session-1"].LastReadMessageID)
	var body dto.MarkSessionReadResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "session-1", body.SessionID)
	assert.Equal(t, "msg-1", body.LastReadMessageID)
	assert.JSONEq(t, `{"session_id":"session-1","last_read_message_id":"msg-1"}`, rec.Body.String())
}

func TestHTTPMarkSessionReadMissingSessionReturns404(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := newTestLogger(t)
	repo := &markSessionReadRepo{
		mockRepository: mockRepository{sessions: map[string]*models.TaskSession{}},
		messages: map[string]*models.Message{
			"msg-1": {ID: "msg-1", TaskSessionID: "session-missing"},
		},
	}
	h := &TaskHandlers{service: newMarkSessionReadService(t, repo, log), logger: log}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Params = gin.Params{{Key: "id", Value: "session-missing"}}
	c.Request = httptest.NewRequest(http.MethodPost, "/task-sessions/session-missing/mark-read",
		strings.NewReader(`{"message_id":"msg-1"}`))
	c.Request.Header.Set("Content-Type", "application/json")

	h.httpMarkSessionRead(c)

	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestHTTPMarkSessionReadRejectsCrossSessionMessage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := newTestLogger(t)
	repo := &markSessionReadRepo{
		mockRepository: mockRepository{
			sessions: map[string]*models.TaskSession{
				"session-1": {ID: "session-1", TaskID: "task-1"},
			},
		},
		messages: map[string]*models.Message{
			"msg-other": {ID: "msg-other", TaskSessionID: "session-2"},
		},
	}
	h := &TaskHandlers{service: newMarkSessionReadService(t, repo, log), logger: log}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Params = gin.Params{{Key: "id", Value: "session-1"}}
	c.Request = httptest.NewRequest(http.MethodPost, "/task-sessions/session-1/mark-read",
		strings.NewReader(`{"message_id":"msg-other"}`))
	c.Request.Header.Set("Content-Type", "application/json")

	h.httpMarkSessionRead(c)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Empty(t, repo.sessions["session-1"].LastReadMessageID)
}

func TestHTTPMarkSessionReadRejectsUnknownMessage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := newTestLogger(t)
	repo := &markSessionReadRepo{
		mockRepository: mockRepository{
			sessions: map[string]*models.TaskSession{
				"session-1": {ID: "session-1", TaskID: "task-1"},
			},
		},
		messages: map[string]*models.Message{},
	}
	h := &TaskHandlers{service: newMarkSessionReadService(t, repo, log), logger: log}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Params = gin.Params{{Key: "id", Value: "session-1"}}
	c.Request = httptest.NewRequest(http.MethodPost, "/task-sessions/session-1/mark-read",
		strings.NewReader(`{"message_id":"does-not-exist"}`))
	c.Request.Header.Set("Content-Type", "application/json")

	h.httpMarkSessionRead(c)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Empty(t, repo.sessions["session-1"].LastReadMessageID)
}

// TestHTTPMarkSessionReadSanitizesUnexpectedRepositoryError verifies an
// unexpected repository/DB failure (as opposed to bad caller input) never
// leaks its raw error text to the client and is reported as a 500, not a
// 400 — the caller did nothing wrong here.
func TestHTTPMarkSessionReadSanitizesUnexpectedRepositoryError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := newTestLogger(t)
	repo := &markSessionReadRepo{
		mockRepository: mockRepository{
			sessions: map[string]*models.TaskSession{
				"session-1": {ID: "session-1", TaskID: "task-1"},
			},
		},
		messages:      map[string]*models.Message{},
		getMessageErr: errors.New("connection refused: dial tcp 127.0.0.1:5432"),
	}
	h := &TaskHandlers{service: newMarkSessionReadService(t, repo, log), logger: log}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Params = gin.Params{{Key: "id", Value: "session-1"}}
	c.Request = httptest.NewRequest(http.MethodPost, "/task-sessions/session-1/mark-read",
		strings.NewReader(`{"message_id":"msg-1"}`))
	c.Request.Header.Set("Content-Type", "application/json")

	h.httpMarkSessionRead(c)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.NotContains(t, rec.Body.String(), "connection refused")
	assert.NotContains(t, rec.Body.String(), "5432")
}

func TestHTTPMarkSessionReadRejectsInvalidJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := newTestLogger(t)
	h := &TaskHandlers{logger: log}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Params = gin.Params{{Key: "id", Value: "session-1"}}
	c.Request = httptest.NewRequest(http.MethodPost, "/task-sessions/session-1/mark-read",
		strings.NewReader(`not json`))
	c.Request.Header.Set("Content-Type", "application/json")

	h.httpMarkSessionRead(c)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestResolveFreshBranchName(t *testing.T) {
	tests := []struct {
		name      string
		raw       string
		taskTitle string
		assert    func(t *testing.T, got string)
	}{
		{
			name:      "uses raw name when provided",
			raw:       "feature/x",
			taskTitle: "ignored",
			assert: func(t *testing.T, got string) {
				if got != "feature/x" {
					t.Fatalf("expected feature/x, got %q", got)
				}
			},
		},
		{
			name:      "trims whitespace from raw name",
			raw:       "  feature/y  ",
			taskTitle: "ignored",
			assert: func(t *testing.T, got string) {
				if got != "feature/y" {
					t.Fatalf("expected feature/y, got %q", got)
				}
			},
		},
		{
			name:      "derives from title when raw is empty",
			raw:       "",
			taskTitle: "Fix login bug",
			assert: func(t *testing.T, got string) {
				if !strings.HasPrefix(got, "fix-login-bug_") {
					t.Fatalf("expected fix-login-bug_ prefix, got %q", got)
				}
			},
		},
		{
			name:      "title with only special chars falls back to suffix only",
			raw:       "",
			taskTitle: "!!!",
			assert: func(t *testing.T, got string) {
				// SemanticWorktreeName returns just the suffix (3 chars from
				// the alphabet) when the sanitized title is empty.
				if len(got) != 3 {
					t.Fatalf("expected 3-char suffix, got %q (len %d)", got, len(got))
				}
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.assert(t, resolveFreshBranchName(tc.raw, tc.taskTitle))
		})
	}
}

func TestResolveFreshBranchNameForTaskUsesPolicySnapshot(t *testing.T) {
	task := &models.Task{
		ID:         "task-123",
		Identifier: "KAN-7",
		Metadata:   map[string]interface{}{},
	}
	taskRepository := &models.TaskRepository{
		BranchPolicyBranchTemplate: "bugfix/{ticket}-{title}-{suffix}",
	}

	got := resolveFreshBranchNameForTask("", "Fix login", task, taskRepository)
	if !strings.HasPrefix(got, "bugfix/kan-7-fix-login-") {
		t.Fatalf("policy branch = %q, want bugfix/kan-7-fix-login-*", got)
	}
}

type freshBranchIdentityRepository struct {
	mockRepository
	task         *models.Task
	taskRepos    []*models.TaskRepository
	repositories map[string]*models.Repository
	listTaskErr  error
	deletedTask  bool
}

func (r *freshBranchIdentityRepository) ReplaceTaskRepositories(_ context.Context, _ string, build func(models.TaskRepositoryReplacementSnapshot) ([]*models.TaskRepository, error)) ([]*models.TaskRepository, error) {
	rows, err := build(models.TaskRepositoryReplacementSnapshot{WorkspaceID: r.task.WorkspaceID, Repositories: r.taskRepos})
	if err != nil {
		return nil, err
	}
	r.taskRepos = rows
	return rows, nil
}

func (r *freshBranchIdentityRepository) GetTask(_ context.Context, _ string) (*models.Task, error) {
	return r.task, nil
}

func (r *freshBranchIdentityRepository) DeleteTask(_ context.Context, _ string) error {
	r.deletedTask = true
	return nil
}

func (r *freshBranchIdentityRepository) ListTaskRepositories(_ context.Context, _ string) ([]*models.TaskRepository, error) {
	return r.taskRepos, r.listTaskErr
}

func (r *freshBranchIdentityRepository) GetRepository(_ context.Context, id string) (*models.Repository, error) {
	repo, ok := r.repositories[id]
	if !ok {
		return nil, errors.New("repository not found")
	}
	return repo, nil
}

func (r *freshBranchIdentityRepository) DeleteTaskRepositoriesByTask(_ context.Context, _ string) error {
	r.taskRepos = nil
	return nil
}

func (r *freshBranchIdentityRepository) CreateTaskRepository(_ context.Context, taskRepo *models.TaskRepository) error {
	r.taskRepos = append(r.taskRepos, taskRepo)
	return nil
}

func TestCommitFreshBranchUsesPersistedTaskRepositoryIdentity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	realRepoPath := initHandlerGitRepository(t, filepath.Join(canonicalTempDir(t), "real"))
	decoyRepoPath := initHandlerGitRepository(t, filepath.Join(canonicalTempDir(t), "decoy"))
	repo := &freshBranchIdentityRepository{
		task: &models.Task{ID: "task-1", WorkspaceID: "ws-1"},
		taskRepos: []*models.TaskRepository{{
			ID: "task-repo-1", TaskID: "task-1", RepositoryID: "real-repo", BaseBranch: "main", Position: 0,
		}},
		repositories: map[string]*models.Repository{
			"real-repo": {ID: "real-repo", WorkspaceID: "ws-1", Name: "real", SourceType: "local", LocalPath: realRepoPath},
		},
	}
	log := newTestLogger(t)
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo, Workflows: repo,
		Messages: repo, Turns: repo, Sessions: repo, GitSnapshots: repo,
		RepoEntities: repo, Executors: repo, Environments: repo,
		TaskEnvironments: repo, Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{Roots: []string{filepath.Dir(decoyRepoPath)}})
	handler := &TaskHandlers{service: svc, logger: log}
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/tasks", nil)
	inputs := []httpTaskRepositoryInput{{
		RepositoryID: "real-repo", LocalPath: decoyRepoPath, BaseBranch: "main",
		FreshBranch: true, NewBranchName: "feature/identity",
	}}
	repos := []dto.TaskRepositoryInput{{RepositoryID: "real-repo", BaseBranch: "main", LocalPath: decoyRepoPath}}

	if ok := handler.commitFreshBranch(c, "task-1", "Identity", "ws-1", inputs, repos); !ok {
		t.Fatalf("commitFreshBranch failed: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if branch := handlerGitCurrentBranch(t, realRepoPath); branch != "feature/identity" {
		t.Fatalf("persisted repository branch = %q, want feature/identity", branch)
	}
	if branch := handlerGitCurrentBranch(t, decoyRepoPath); branch != "main" {
		t.Fatalf("request path branch = %q, want unchanged main", branch)
	}
	if len(repo.taskRepos) != 1 || repo.taskRepos[0].BaseBranch != "feature/identity" {
		t.Fatalf("persisted task repositories = %+v, want rewritten feature/identity branch", repo.taskRepos)
	}
}

func TestCommitFreshBranchRollsBackTaskWhenPersistedRepositoriesCannotBeLoaded(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &freshBranchIdentityRepository{
		task:        &models.Task{ID: "task-1", WorkspaceID: "ws-1"},
		listTaskErr: errors.New("database unavailable"),
	}
	log := newTestLogger(t)
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo, Workflows: repo,
		Messages: repo, Turns: repo, Sessions: repo, GitSnapshots: repo,
		RepoEntities: repo, Executors: repo, Environments: repo,
		TaskEnvironments: repo, Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	handler := &TaskHandlers{service: svc, logger: log}
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/tasks", nil)
	inputs := []httpTaskRepositoryInput{{RepositoryID: "repo-1", FreshBranch: true}}
	repos := []dto.TaskRepositoryInput{{RepositoryID: "repo-1"}}

	if ok := handler.commitFreshBranch(c, "task-1", "Identity", "ws-1", inputs, repos); ok {
		t.Fatal("commitFreshBranch succeeded despite task repository load error")
	}
	if !repo.deletedTask {
		t.Fatal("created task was not rolled back")
	}
}

// reservingFreshBranchRepository ends the held context with its release, as the
// real reservation does.
type reservingFreshBranchRepository struct{ freshBranchIdentityRepository }

func (r *reservingFreshBranchRepository) ReserveTaskPlacement(ctx context.Context, _, _ string) (context.Context, func(context.Context) error, error) {
	held, cancel := context.WithCancel(ctx)
	return held, func(context.Context) error { cancel(); return nil }, nil
}

// Session preparation and settlement follow in the same request.
func TestCommitFreshBranchKeepsRequestUsable(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repoPath := initHandlerGitRepository(t, filepath.Join(canonicalTempDir(t), "real"))
	repo := &reservingFreshBranchRepository{freshBranchIdentityRepository{
		task:      &models.Task{ID: "task-1", WorkspaceID: "ws-1"},
		taskRepos: []*models.TaskRepository{{ID: "task-repo-1", TaskID: "task-1", RepositoryID: "repo-1", BaseBranch: "main"}},
		repositories: map[string]*models.Repository{
			"repo-1": {ID: "repo-1", WorkspaceID: "ws-1", Name: "real", SourceType: "local", LocalPath: repoPath},
		},
	}}
	log := newTestLogger(t)
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo, Workflows: repo, Messages: repo, Turns: repo, Sessions: repo,
		GitSnapshots: repo, RepoEntities: repo, Executors: repo, Environments: repo, TaskEnvironments: repo, Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{Roots: []string{filepath.Dir(repoPath)}})
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/tasks", nil)
	inputs := []httpTaskRepositoryInput{{RepositoryID: "repo-1", BaseBranch: "main", FreshBranch: true, NewBranchName: "feature/kept"}}
	if !(&TaskHandlers{service: svc, logger: log}).commitFreshBranch(c, "task-1", "Kept", "ws-1", inputs, []dto.TaskRepositoryInput{{RepositoryID: "repo-1"}}) {
		t.Fatalf("commitFreshBranch failed: %d %s", recorder.Code, recorder.Body.String())
	}
	if err := c.Request.Context().Err(); err != nil {
		t.Fatalf("request context after the fresh branch = %v, want it usable", err)
	}
}

type movedFreshBranchRepository struct{ freshBranchIdentityRepository }

func (r *movedFreshBranchRepository) ReserveTaskPlacement(context.Context, string, string) (context.Context, func(context.Context) error, error) {
	return nil, nil, repoerrors.ErrTaskRepositoryPlacementChanged
}

// A task can move as soon as it is created. Its branch is then not created in
// the source workspace, and the task is not deleted from the destination.
func TestCommitFreshBranchLeavesMovedTaskAlone(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repoPath := initHandlerGitRepository(t, filepath.Join(canonicalTempDir(t), "real"))
	repo := &movedFreshBranchRepository{freshBranchIdentityRepository{
		task:      &models.Task{ID: "task-1", WorkspaceID: "ws-moved"},
		taskRepos: []*models.TaskRepository{{ID: "task-repo-1", TaskID: "task-1", RepositoryID: "repo-1", BaseBranch: "main"}},
		repositories: map[string]*models.Repository{
			"repo-1": {ID: "repo-1", WorkspaceID: "ws-moved", Name: "real", SourceType: "local", LocalPath: repoPath},
		},
	}}
	log := newTestLogger(t)
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo, Workflows: repo, Messages: repo, Turns: repo, Sessions: repo,
		GitSnapshots: repo, RepoEntities: repo, Executors: repo, Environments: repo, TaskEnvironments: repo, Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{Roots: []string{filepath.Dir(repoPath)}})
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/tasks", nil)
	inputs := []httpTaskRepositoryInput{{RepositoryID: "repo-1", BaseBranch: "main", FreshBranch: true, NewBranchName: "feature/moved"}}

	if (&TaskHandlers{service: svc, logger: log}).commitFreshBranch(c, "task-1", "Moved", "ws-1", inputs, []dto.TaskRepositoryInput{{RepositoryID: "repo-1"}}) {
		t.Fatal("commitFreshBranch succeeded for a task that moved")
	}
	if recorder.Code != http.StatusConflict || repo.deletedTask {
		t.Fatalf("status = %d, deleted = %v; want 409 and the task kept", recorder.Code, repo.deletedTask)
	}
	if branch := handlerGitCurrentBranch(t, repoPath); branch != "main" {
		t.Fatalf("checked out branch = %q, want main", branch)
	}
}

// canonicalTempDir returns t.TempDir() with symlinks resolved, matching how production canonicalizes local paths.
func canonicalTempDir(t *testing.T) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("EvalSymlinks: %v", err)
	}
	return resolved
}

func initHandlerGitRepository(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	for _, args := range [][]string{
		{"init", "-b", "main"},
		{"config", "user.email", "test@example.com"},
		{"config", "user.name", "Test"},
		{"commit", "--allow-empty", "-m", "init"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = path
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, output)
		}
	}
	return path
}

func handlerGitCurrentBranch(t *testing.T, path string) string {
	t.Helper()
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = path
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("git current branch: %v", err)
	}
	return strings.TrimSpace(string(output))
}

func TestAssociatePRFromRepoInputs(t *testing.T) {
	log := newTestLogger(t)

	t.Run("calls callback when repo input contains PR URL", func(t *testing.T) {
		var mu sync.Mutex
		var called bool
		var gotTaskID, gotSessionID, gotPRURL, gotBranch string

		h := &TaskHandlers{logger: log}
		h.SetOnTaskCreatedWithPR(func(ctx context.Context, taskID, sessionID, prURL, branch string) {
			mu.Lock()
			defer mu.Unlock()
			called = true
			gotTaskID = taskID
			gotSessionID = sessionID
			gotPRURL = prURL
			gotBranch = branch
		})

		// The callback runs in a goroutine, so we need a channel to sync
		done := make(chan struct{})
		h.onTaskCreatedWithPR = func(ctx context.Context, taskID, sessionID, prURL, branch string) {
			defer close(done)
			mu.Lock()
			defer mu.Unlock()
			called = true
			gotTaskID = taskID
			gotSessionID = sessionID
			gotPRURL = prURL
			gotBranch = branch
		}

		h.associatePRFromRepoInputs("task-1", "session-1", []httpTaskRepositoryInput{
			{
				GitHubURL:      "https://github.com/owner/repo/pull/123",
				CheckoutBranch: "feature-branch",
			},
		})

		<-done

		mu.Lock()
		defer mu.Unlock()
		require.True(t, called)
		assert.Equal(t, "task-1", gotTaskID)
		assert.Equal(t, "session-1", gotSessionID)
		assert.Equal(t, "https://github.com/owner/repo/pull/123", gotPRURL)
		assert.Equal(t, "feature-branch", gotBranch)
	})

	t.Run("does not call callback for plain repo URLs", func(t *testing.T) {
		called := false
		h := &TaskHandlers{logger: log}
		h.SetOnTaskCreatedWithPR(func(ctx context.Context, taskID, sessionID, prURL, branch string) {
			called = true
		})

		h.associatePRFromRepoInputs("task-1", "", []httpTaskRepositoryInput{
			{
				GitHubURL:      "https://github.com/owner/repo",
				CheckoutBranch: "main",
			},
		})

		assert.False(t, called)
	})

	t.Run("does not call callback when no onTaskCreatedWithPR set", func(t *testing.T) {
		h := &TaskHandlers{logger: log}
		// Should not panic
		h.associatePRFromRepoInputs("task-1", "", []httpTaskRepositoryInput{
			{
				GitHubURL:      "https://github.com/owner/repo/pull/123",
				CheckoutBranch: "feature-branch",
			},
		})
	})

	t.Run("passes empty session ID when no session created", func(t *testing.T) {
		done := make(chan struct{})
		var gotSessionID string

		h := &TaskHandlers{logger: log}
		h.onTaskCreatedWithPR = func(ctx context.Context, taskID, sessionID, prURL, branch string) {
			defer close(done)
			gotSessionID = sessionID
		}

		h.associatePRFromRepoInputs("task-1", "", []httpTaskRepositoryInput{
			{
				GitHubURL:      "https://github.com/owner/repo/pull/456",
				CheckoutBranch: "fix-branch",
			},
		})

		<-done
		assert.Equal(t, "", gotSessionID)
	})

	t.Run("only processes first PR URL when multiple repos have PRs", func(t *testing.T) {
		var count int
		var mu sync.Mutex
		done := make(chan struct{})

		h := &TaskHandlers{logger: log}
		h.onTaskCreatedWithPR = func(ctx context.Context, taskID, sessionID, prURL, branch string) {
			defer close(done)
			mu.Lock()
			defer mu.Unlock()
			count++
		}

		h.associatePRFromRepoInputs("task-1", "", []httpTaskRepositoryInput{
			{
				GitHubURL:      "https://github.com/owner/repo/pull/1",
				CheckoutBranch: "branch-1",
			},
			{
				GitHubURL:      "https://github.com/owner/repo/pull/2",
				CheckoutBranch: "branch-2",
			},
		})

		<-done
		mu.Lock()
		defer mu.Unlock()
		assert.Equal(t, 1, count)
	})
}
