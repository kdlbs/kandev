package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/clarification"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
	mcpscope "github.com/kandev/kandev/internal/mcp/scope"
	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/dto"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/task/service"
	usermodels "github.com/kandev/kandev/internal/user/models"
	workflowcontroller "github.com/kandev/kandev/internal/workflow/controller"
	workflowmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowrepo "github.com/kandev/kandev/internal/workflow/repository"
	workflowservice "github.com/kandev/kandev/internal/workflow/service"
	"github.com/kandev/kandev/internal/worktree"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

// newTestTaskService creates a real task service with a temporary file-backed SQLite DB for integration tests.
// Returns the service and the raw repo (for seeding data).
type testWorkspacePolicyAttacher struct{}

func (testWorkspacePolicyAttacher) AttachWorkspacePolicy(context.Context, string, string, service.WorkspacePolicy) error {
	return nil
}

func newTestTaskService(t *testing.T) (*service.Service, *sqliterepo.Repository) {
	svc, repo, _ := newTestTaskServiceWithEventBus(t)
	return svc, repo
}

type staticWorkflowStepGetter struct {
	steps map[string]*workflowmodels.WorkflowStep
}

func (g *staticWorkflowStepGetter) GetStep(
	_ context.Context,
	stepID string,
) (*workflowmodels.WorkflowStep, error) {
	step := g.steps[stepID]
	if step == nil {
		return nil, fmt.Errorf("workflow step not found: %s", stepID)
	}
	return step, nil
}

func (*staticWorkflowStepGetter) GetNextStepByPosition(
	context.Context,
	string,
	int,
) (*workflowmodels.WorkflowStep, error) {
	return nil, nil
}

func newTestTaskServiceWithEventBus(t *testing.T) (*service.Service, *sqliterepo.Repository, *bus.MemoryEventBus) {
	t.Helper()
	dbConn, err := db.OpenSQLite(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	sqlxDB := sqlx.NewDb(dbConn, "sqlite3")
	repo, cleanup, err := repository.Provide(sqlxDB, sqlxDB, nil)
	require.NoError(t, err)
	_, err = worktree.NewSQLiteStore(sqlxDB, sqlxDB)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = sqlxDB.Close()
		_ = cleanup()
	})

	log, _ := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	eventBus := bus.NewMemoryEventBus(log)
	t.Cleanup(func() { eventBus.Close() })
	svc := service.NewService(service.Repos{
		Workspaces:       repo,
		Tasks:            repo,
		TaskRepos:        repo,
		WorkspaceFolders: repo,
		Workflows:        repo,
		Messages:         repo,
		Turns:            repo,
		Sessions:         repo,
		GitSnapshots:     repo,
		RepoEntities:     repo,
		Executors:        repo,
		Environments:     repo,
		TaskEnvironments: repo,
		Reviews:          repo,
	}, eventBus, log, service.RepositoryDiscoveryConfig{})
	svc.SetWorkspacePolicyAttacher(testWorkspacePolicyAttacher{})
	return svc, repo, eventBus
}

func newTestTaskServiceWithWorkflow(t *testing.T) (*service.Service, *sqliterepo.Repository, *workflowcontroller.Controller, *workflowrepo.Repository) {
	t.Helper()
	svc, repo, workflowCtrl, workflowRepo, _ := newTestTaskServiceWithWorkflowDB(t)
	return svc, repo, workflowCtrl, workflowRepo
}

// newTestTaskServiceWithWorkflowDB is newTestTaskServiceWithWorkflow plus the
// underlying shared *sqlx.DB, for tests that need to break one table
// (workflow_steps, say) directly to force a genuine repository-layer error
// without disturbing the rest of the fixture's tables.
func newTestTaskServiceWithWorkflowDB(t *testing.T) (
	*service.Service, *sqliterepo.Repository, *workflowcontroller.Controller, *workflowrepo.Repository, *sqlx.DB,
) {
	svc, repo, workflowCtrl, workflowRepo, sqlxDB, _ := newTestTaskServiceWithWorkflowDBAndEventBus(t)
	return svc, repo, workflowCtrl, workflowRepo, sqlxDB
}

func newTestTaskServiceWithWorkflowDBAndEventBus(t *testing.T) (
	*service.Service,
	*sqliterepo.Repository,
	*workflowcontroller.Controller,
	*workflowrepo.Repository,
	*sqlx.DB,
	*bus.MemoryEventBus,
) {
	t.Helper()
	dbConn, err := db.OpenSQLite(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	sqlxDB := sqlx.NewDb(dbConn, "sqlite3")
	t.Cleanup(func() {
		_ = sqlxDB.Close()
	})
	repo, cleanup, err := repository.Provide(sqlxDB, sqlxDB, nil)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = cleanup()
	})
	workflowRepo, err := workflowrepo.NewWithDB(sqlxDB, sqlxDB, testLogger(t))
	require.NoError(t, err)
	_, err = worktree.NewSQLiteStore(sqlxDB, sqlxDB)
	require.NoError(t, err)

	log, _ := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	eventBus := bus.NewMemoryEventBus(log)
	t.Cleanup(func() { eventBus.Close() })
	svc := service.NewService(service.Repos{
		Workspaces:       repo,
		Tasks:            repo,
		TaskRepos:        repo,
		WorkspaceFolders: repo,
		Workflows:        repo,
		Messages:         repo,
		Turns:            repo,
		Sessions:         repo,
		GitSnapshots:     repo,
		RepoEntities:     repo,
		Executors:        repo,
		Environments:     repo,
		Reviews:          repo,
	}, eventBus, log, service.RepositoryDiscoveryConfig{})
	svc.SetWorkspacePolicyAttacher(testWorkspacePolicyAttacher{})
	workflowSvc := workflowservice.NewService(workflowRepo, log)
	t.Cleanup(func() { _ = workflowSvc.Close() })
	return svc, repo, workflowcontroller.NewController(workflowSvc), workflowRepo, sqlxDB, eventBus
}

func TestHandleListWorkspacesAutomationIsScopedToPrincipalWorkspace(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	now := time.Now().UTC()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{
		ID:        "ws-state-event",
		Name:      "State Event",
		CreatedAt: now,
		UpdatedAt: now,
	}))
	foreignWorkspace := &models.Workspace{
		ID:        "ws-foreign",
		Name:      "Foreign",
		CreatedAt: now,
		UpdatedAt: now,
	}
	require.NoError(t, repo.CreateWorkspace(ctx, foreignWorkspace))

	h := NewHandlers(svc, nil, nil, nil, nil, repo, repo, nil, nil, nil, nil, nil, testLogger(t))
	ctx = mcpscope.WithPrincipal(ctx, mcpscope.Principal{
		AutomationID:    "automation-1",
		WorkspaceID:     "ws-state-event",
		CallerTaskID:    "automation-task",
		CallerSessionID: "automation-session",
		Surface:         mcpprofile.SurfaceAutomation,
	})
	response, err := h.handleListWorkspaces(ctx, &ws.Message{ID: "1", Action: ws.ActionMCPListWorkspaces})
	require.NoError(t, err)
	require.NotNil(t, response)

	var payload dto.ListWorkspacesResponse
	require.NoError(t, json.Unmarshal(response.Payload, &payload))
	require.Equal(t, 1, payload.Total)
	require.Equal(t, "ws-state-event", payload.Workspaces[0].ID)
}

func seedMCPHandlerSession(t *testing.T, repo *sqliterepo.Repository, taskID, sessionID string, state models.TaskSessionState) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{
		ID:        "ws-state-event",
		Name:      "State Event",
		CreatedAt: now,
		UpdatedAt: now,
	}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{
		ID:          taskID,
		WorkspaceID: "ws-state-event",
		Title:       "State Event Task",
		State:       v1.TaskStateInProgress,
		CreatedAt:   now,
		UpdatedAt:   now,
	}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID:        sessionID,
		TaskID:    taskID,
		State:     state,
		StartedAt: now,
		UpdatedAt: now,
	}))
}

type mcpRecordingEventBus struct {
	events []*bus.Event
}

func (b *mcpRecordingEventBus) Publish(_ context.Context, _ string, event *bus.Event) error {
	b.events = append(b.events, event)
	return nil
}

type mcpUserSettingsProvider struct {
	settings *usermodels.UserSettings
	err      error
	calls    int
}

func (p *mcpUserSettingsProvider) GetUserSettings(context.Context) (*usermodels.UserSettings, error) {
	p.calls++
	return p.settings, p.err
}

type recordingRemoteContributionService struct {
	resolution   *models.RemoteContributionResolution
	resolveErr   error
	associateErr error
	associateURL string
	taskID       string
	repositoryID string
}

func (s *recordingRemoteContributionService) Resolve(_ context.Context, _, _, rawURL string) (*models.RemoteContributionResolution, bool, error) {
	s.associateURL = rawURL
	if s.resolveErr != nil {
		return nil, true, s.resolveErr
	}
	return s.resolution, true, nil
}

func (s *recordingRemoteContributionService) Associate(_ context.Context, _, _, taskID, repositoryID string, _ *models.RemoteContributionResolution) error {
	s.taskID = taskID
	s.repositoryID = repositoryID
	return s.associateErr
}

func testRemoteContributionResolution() *models.RemoteContributionResolution {
	return &models.RemoteContributionResolution{
		Binding: models.RemoteContribution{
			Version:      models.RemoteContributionVersion,
			Provider:     models.RemoteContributionProviderGitHub,
			Kind:         models.RemoteContributionKindPullRequest,
			CanonicalURL: "https://github.com/acme/widget/pull/7",
			Number:       7,
			State:        models.RemoteContributionStateOpen,
			BaseBranch:   "main",
			HeadBranch:   "feature/remote",
			HeadSHA:      strings.Repeat("a", 40),
			SourceRepository: models.RemoteContributionRepository{
				Host: "github.com", Path: "contributor/widget", ProviderID: "R_kgDOFork123", RemoteURL: "https://github.com/contributor/widget.git",
			},
			CollaborationAllowed: true,
		},
		TargetProvider:      models.RemoteContributionProviderGitHub,
		TargetHost:          "https://github.com",
		TargetPath:          "acme/widget",
		TargetProviderID:    "99",
		TargetRemoteURL:     "https://github.com/acme/widget.git",
		TargetDefaultBranch: "main",
	}
}

func TestHandleCreateTask_AssociatesExistingRemoteContribution(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	workspaces, err := svc.ListWorkspaces(ctx)
	require.NoError(t, err)
	workflows, err := svc.ListWorkflows(ctx, workspaces[0].ID, false)
	require.NoError(t, err)
	remote := &recordingRemoteContributionService{resolution: testRemoteContributionResolution()}
	h := NewHandlers(svc, nil, nil, nil, nil, repo, repo, nil, nil, nil, nil, nil, testLogger(t))
	h.SetRemoteContributionService(remote)

	resp, err := h.handleCreateTask(mcpTestExternalContext(ctx), makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"workspace_id":     workspaces[0].ID,
		"workflow_id":      workflows[0].ID,
		"title":            "Remote contribution",
		"description":      "Work on the existing contribution",
		"agent_profile_id": "profile-remote",
		"start_agent":      false,
		"repositories": []map[string]interface{}{{
			"github_url":  "https://github.com/acme/widget/pull/7",
			"base_branch": "main",
		}},
	}))
	require.NoError(t, err)
	require.NotNil(t, resp)
	if resp.Type == ws.MessageTypeError {
		t.Fatalf("create task returned error: %s", string(resp.Payload))
	}
	if remote.associateURL != "https://github.com/acme/widget/pull/7" || remote.taskID == "" || remote.repositoryID == "" {
		t.Fatalf("remote association = URL %q, task %q, repository %q", remote.associateURL, remote.taskID, remote.repositoryID)
	}
	task, err := svc.GetTask(ctx, remote.taskID)
	require.NoError(t, err)
	require.NotNil(t, task)
	taskRepos, err := repo.ListTaskRepositories(ctx, task.ID)
	require.NoError(t, err)
	require.Len(t, taskRepos, 1)
	if remote.repositoryID != taskRepos[0].RepositoryID {
		t.Fatalf("Associate received repositoryID %q, want task_repositories.repository_id %q",
			remote.repositoryID, taskRepos[0].RepositoryID)
	}
	if remote.repositoryID == taskRepos[0].ID {
		t.Fatalf("Associate received task_repositories row id %q instead of repository_id",
			remote.repositoryID)
	}
	binding, found, err := models.LoadRemoteContribution(taskRepos[0].Metadata)
	require.NoError(t, err)
	if !found || binding.SourceRepository.Path != "contributor/widget" {
		t.Fatalf("persisted remote contribution = (%+v, found=%v)", binding, found)
	}
}

func TestResolveMCPRemoteContributionsPreservesExistingDefaultBranch(t *testing.T) {
	resolution := testRemoteContributionResolution()
	resolution.TargetDefaultBranch = ""
	remote := &recordingRemoteContributionService{resolution: resolution}
	h := &Handlers{remoteContributionSvc: remote, logger: testLogger(t)}
	repos := []service.TaskRepositoryInput{{
		RemoteURL:     "https://github.com/acme/widget/pull/7",
		DefaultBranch: "trunk",
	}}
	resolutions, err := h.resolveMCPRemoteContributions(context.Background(), "workspace-1", "user-1", repos)
	if err != nil {
		t.Fatalf("resolveMCPRemoteContributions() error = %v", err)
	}
	if len(resolutions) != 1 || resolutions[0] == nil {
		t.Fatalf("resolutions = %#v, want one resolution", resolutions)
	}
	if repos[0].DefaultBranch != "trunk" {
		t.Fatalf("default branch = %q, want existing branch trunk", repos[0].DefaultBranch)
	}
}

func TestHandleCreateTask_RollsBackWhenRemoteContributionAssociationFails(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	workspaces, err := svc.ListWorkspaces(ctx)
	require.NoError(t, err)
	workflows, err := svc.ListWorkflows(ctx, workspaces[0].ID, false)
	require.NoError(t, err)
	remote := &recordingRemoteContributionService{
		resolution:   testRemoteContributionResolution(),
		associateErr: errors.New("association failed"),
	}
	h := NewHandlers(svc, nil, nil, nil, nil, repo, repo, nil, nil, nil, nil, nil, testLogger(t))
	h.SetRemoteContributionService(remote)

	resp, err := h.handleCreateTask(mcpTestExternalContext(ctx), makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"workspace_id":     workspaces[0].ID,
		"workflow_id":      workflows[0].ID,
		"title":            "Rollback contribution",
		"description":      "This association will fail",
		"agent_profile_id": "profile-remote",
		"start_agent":      false,
		"repositories": []map[string]interface{}{{
			"github_url":  "https://github.com/acme/widget/pull/7",
			"base_branch": "main",
		}},
	}))
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeInternalError)
	if remote.taskID == "" || remote.repositoryID == "" {
		t.Fatalf("association was not attempted: task %q repository %q", remote.taskID, remote.repositoryID)
	}
	tasks, err := svc.ListTasks(ctx, workflows[0].ID)
	require.NoError(t, err)
	if len(tasks) != 0 {
		t.Fatalf("tasks after association rollback = %d, want 0", len(tasks))
	}
}

// TestClassifyAddBranchError_UnresolvedBaseBranchIsValidation pins the
// classifier's handling of the new "cannot resolve base_branch" sentinel
// emitted by AddBranchToTask when neither base_branch nor a probed
// default_branch is available. Surface as ErrorCodeValidation so MCP agents
// see a user-fixable input issue instead of an internal error.
func TestClassifyAddBranchError_UnresolvedBaseBranchIsValidation(t *testing.T) {
	err := errors.New(`cannot resolve base_branch for repository "acme/widgets": pass base_branch explicitly`)
	if got := classifyAddBranchError(err); got != ws.ErrorCodeValidation {
		t.Errorf("expected ErrorCodeValidation, got %q", got)
	}
}

func TestClassifyCreateTaskErrorMapsWIPLimitToConflict(t *testing.T) {
	err := fmt.Errorf("create task failed: %w", workflowmodels.NewWIPLimitError("review", 2, 2))
	if got := classifyCreateTaskError(err); got != ws.ErrorCodeConflict {
		t.Fatalf("expected ErrorCodeConflict, got %q", got)
	}
}

func TestClassifyCreateTaskErrorMapsOverlongTitleToValidation(t *testing.T) {
	if got := classifyCreateTaskError(service.ErrTaskTitleTooLong); got != ws.ErrorCodeValidation {
		t.Fatalf("expected ErrorCodeValidation, got %q", got)
	}
}

// TestClassifyCreateTaskErrorMapsInvalidExternalIDToValidation pins that a
// malformed external_id (control character, or over the byte limit) is
// classified as a validation error, not an internal error. Without this
// case, handleCreateTask's error path (code != ws.ErrorCodeInternalError
// gates whether the real message is shown) replaces the actual validation
// reason with a generic "Failed to create task" message.
func TestClassifyCreateTaskErrorMapsInvalidExternalIDToValidation(t *testing.T) {
	if got := classifyCreateTaskError(service.ErrExternalIDInvalid); got != ws.ErrorCodeValidation {
		t.Fatalf("expected ErrorCodeValidation, got %q", got)
	}
}

func TestHandleCreateTask_RejectsOverlongTitle(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	workspaces, err := svc.ListWorkspaces(ctx)
	require.NoError(t, err)
	require.Len(t, workspaces, 1)
	workflows, err := svc.ListWorkflows(ctx, workspaces[0].ID, false)
	require.NoError(t, err)
	require.Len(t, workflows, 1)

	sourceResult, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID: workspaces[0].ID,
		WorkflowID:  workflows[0].ID,
		Title:       "Source task",
	})
	source := sourceResult.Task
	require.NoError(t, err)
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID:                "source-title-session",
		TaskID:            source.ID,
		AgentProfileID:    "source-profile",
		ExecutorProfileID: "source-executor-profile",
		State:             models.TaskSessionStateWaitingForInput,
		IsPrimary:         true,
	}))

	h := &Handlers{taskSvc: svc, logger: testLogger(t).WithFields()}
	resp, err := h.handleCreateTask(mcpTestKanbanContext(ctx, workspaces[0].ID, source.ID, "source-title-session"), makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"source_task_id": source.ID,
		"workspace_id":   workspaces[0].ID,
		"workflow_id":    workflows[0].ID,
		"title":          strings.Repeat("x", service.TaskTitleMaxLength+1),
		"start_agent":    false,
	}))
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeValidation)

	tasks, err := svc.ListTasks(ctx, workflows[0].ID)
	require.NoError(t, err)
	assert.Len(t, tasks, 1, "validation failure must not persist a task")
}

// TestHandleAddBranchToTask_RejectsMultipleLocators pins the mutual-exclusion
// check at the WS handler tier: supplying two of repository_id /
// repository_url / local_path is an agent mistake that previously got
// silently resolved by the resolveRepoInput precedence chain. Now it
// surfaces as a validation error so the agent sees the contradiction.
func TestHandleAddBranchToTask_RejectsMultipleLocators(t *testing.T) {
	h := &Handlers{}
	msg := makeWSMessage(t, ws.ActionMCPAddBranchToTask, map[string]interface{}{
		"task_id":    "task-1",
		"local_path": "/tmp/x",
		"github_url": "https://github.com/acme/widgets",
	})

	resp, err := h.handleAddBranchToTask(context.Background(), msg)
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeValidation)
}

type pathBranchMaterializer struct{}

func (pathBranchMaterializer) MaterializeBranch(
	context.Context,
	string,
	string,
	service.BranchMaterializationTarget,
) (*service.BranchMaterializationResult, error) {
	return &service.BranchMaterializationResult{WorktreePath: "/task/kandev-feature-source", TaskWorkspacePath: "/task"}, nil
}

func TestHandleAddBranchToTask_ReturnsMaterializedPaths(t *testing.T) {
	ctx := context.Background()
	svc, repo := newTestTaskService(t)
	svc.SetWorkflowStepGetter(&staticWorkflowStepGetter{steps: map[string]*workflowmodels.WorkflowStep{
		"step": {ID: "step", WorkflowID: "wf-branch-path", Name: "Step"},
	}})
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-branch-path", Name: "Workspace"}))
	require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf-branch-path", WorkspaceID: "ws-branch-path", Name: "Workflow"}))
	require.NoError(t, repo.CreateRepository(ctx, &models.Repository{ID: "repo-branch-path", WorkspaceID: "ws-branch-path", Name: "app", DefaultBranch: "main"}))
	taskResult, err := svc.CreateTask(ctx, &service.CreateTaskRequest{WorkspaceID: "ws-branch-path", WorkflowID: "wf-branch-path", WorkflowStepID: "step", Title: "Task", Repositories: []service.TaskRepositoryInput{{RepositoryID: "repo-branch-path", BaseBranch: "main"}}})
	task := taskResult.Task
	require.NoError(t, err)
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: "session-branch-path", TaskID: task.ID}))
	_, err = svc.StartTurn(ctx, "session-branch-path")
	require.NoError(t, err)
	svc.SetBranchMaterializer(pathBranchMaterializer{})
	h := &Handlers{taskSvc: svc, logger: testLogger(t).WithFields()}

	resp, err := h.handleAddBranchToTask(ctx, makeWSMessage(t, ws.ActionMCPAddBranchToTask, map[string]interface{}{
		"task_id": task.ID, "repository_id": "repo-branch-path", "base_branch": "main", "checkout_branch": "feature/source",
	}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, resp.Type)
	var payload map[string]interface{}
	require.NoError(t, json.Unmarshal(resp.Payload, &payload))
	assert.Equal(t, "/task/kandev-feature-source", payload["worktree_path"])
	assert.Equal(t, "/task", payload["task_workspace_path"])
	assert.Equal(t, false, payload["agent_cwd_changed"])
}

func TestHandleAddWorkspaceSourcesRejectsUnknownKind(t *testing.T) {
	ctx := context.Background()
	svc, repo, parent, child := newWorkspaceSourceAuthorizationFixture(t)
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: "parent-session", TaskID: parent.ID}))
	h := &Handlers{taskSvc: svc, sessionRepo: repo, logger: testLogger(t).WithFields()}
	msg := makeWSMessage(t, ws.ActionMCPAddWorkspaceSources, map[string]interface{}{
		"task_id": child.ID, "caller_task_id": parent.ID, "caller_session_id": "parent-session",
		"sources": []interface{}{map[string]interface{}{"kind": "unknown"}},
	})

	resp, err := h.handleAddWorkspaceSources(ctx, msg)
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeValidation)
	folders, err := repo.ListTaskWorkspaceFolders(ctx, child.ID)
	require.NoError(t, err)
	require.Empty(t, folders)
	repositories, err := repo.ListTaskRepositories(ctx, child.ID)
	require.NoError(t, err)
	require.Len(t, repositories, 1)
}

func TestClassifyWorkspaceSourceErrorMapsRepositoryNotFound(t *testing.T) {
	assert.Equal(t, ws.ErrorCodeNotFound, classifyWorkspaceSourceError(fmt.Errorf("wrapped: %w", repository.ErrRepositoryNotFound)))
}

func TestHandleCreateTask_MissingTitle(t *testing.T) {
	h := &Handlers{}
	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"workspace_id": "ws-1",
		"workflow_id":  "wf-1",
	})

	resp, err := h.handleCreateTask(context.Background(), msg)
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeValidation)
}

func TestHandleCreateTask_RejectsAssigneeAgentProfileID(t *testing.T) {
	svc, _ := newTestTaskService(t)
	ctx := context.Background()
	workspaces, err := svc.ListWorkspaces(ctx)
	require.NoError(t, err)
	require.Len(t, workspaces, 1)
	workflows, err := svc.ListWorkflows(ctx, workspaces[0].ID, false)
	require.NoError(t, err)
	require.Len(t, workflows, 1)

	h := &Handlers{taskSvc: svc, logger: testLogger(t).WithFields()}
	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"workspace_id":              workspaces[0].ID,
		"workflow_id":               workflows[0].ID,
		"title":                     "Office child from kanban",
		"assignee_agent_profile_id": "agent-inst-42",
		"start_agent":               false,
	})

	resp, err := h.handleCreateTask(mcpTestExternalContext(ctx), msg)
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeValidation)
}

func TestSessionStateEventsIncludeUpdatedAt(t *testing.T) {
	tests := []struct {
		name      string
		initial   models.TaskSessionState
		run       func(*Handlers, context.Context, string, string)
		wantState models.TaskSessionState
	}{
		{
			name:      "running",
			initial:   models.TaskSessionStateWaitingForInput,
			run:       (*Handlers).setSessionRunning,
			wantState: models.TaskSessionStateRunning,
		},
		{
			name:      "waiting for input",
			initial:   models.TaskSessionStateRunning,
			run:       (*Handlers).setSessionWaitingForInput,
			wantState: models.TaskSessionStateWaitingForInput,
		},
		{
			name:      "fast clarification waits while starting",
			initial:   models.TaskSessionStateStarting,
			run:       (*Handlers).setSessionWaitingForInput,
			wantState: models.TaskSessionStateWaitingForInput,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, repo := newTestTaskService(t)
			seedMCPHandlerSession(t, repo, "task-state-event", "session-state-event", tt.initial)
			eventBus := &mcpRecordingEventBus{}
			h := &Handlers{
				sessionRepo: repo,
				taskRepo:    repo,
				eventBus:    eventBus,
				logger:      testLogger(t).WithFields(),
			}

			tt.run(h, context.Background(), "task-state-event", "session-state-event")

			require.Len(t, eventBus.events, 1)
			data, ok := eventBus.events[0].Data.(map[string]interface{})
			require.True(t, ok)
			assert.Equal(t, string(tt.wantState), data["new_state"])
			gotUpdatedAt, ok := data["updated_at"].(string)
			require.True(t, ok, "expected updated_at for state ordering")
			updatedSession, err := repo.GetTaskSession(context.Background(), "session-state-event")
			require.NoError(t, err)
			assert.Equal(t, updatedSession.UpdatedAt.UTC().Format(time.RFC3339Nano), gotUpdatedAt)
		})
	}
}

func TestSetSessionRunning_PublishesTaskStateBeforeSession(t *testing.T) {
	svc, repo, eventBus := newTestTaskServiceWithEventBus(t)
	const taskID = "task-clarification-order"
	const sessionID = "session-clarification-order"
	seedMCPHandlerSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	require.NoError(t, repo.UpdateTaskState(context.Background(), taskID, v1.TaskStateReview))

	var published []string
	sub, err := eventBus.Subscribe(">", func(_ context.Context, event *bus.Event) error {
		switch event.Type {
		case events.TaskStateChanged, events.TaskSessionStateChanged:
			published = append(published, event.Type)
		}
		return nil
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = sub.Unsubscribe() })

	h := &Handlers{
		taskSvc:     svc,
		sessionRepo: repo,
		taskRepo:    repo,
		eventBus:    eventBus,
		logger:      testLogger(t).WithFields(),
	}
	h.setSessionRunning(context.Background(), taskID, sessionID)

	require.Equal(t, []string{events.TaskStateChanged, events.TaskSessionStateChanged}, published)
	task, err := repo.GetTask(context.Background(), taskID)
	require.NoError(t, err)
	assert.Equal(t, v1.TaskStateInProgress, task.State)
}

func TestSetSessionWaitingForInput_PublishesPendingActionBeforeSession(t *testing.T) {
	svc, repo, eventBus := newTestTaskServiceWithEventBus(t)
	const taskID = "task-clarification-waiting-order"
	const sessionID = "session-clarification-waiting-order"
	seedMCPHandlerSession(t, repo, taskID, sessionID, models.TaskSessionStateRunning)

	_, err := svc.CreateMessage(context.Background(), &service.CreateMessageRequest{
		TaskSessionID: sessionID,
		TaskID:        taskID,
		Content:       "Need a parent decision",
		AuthorType:    "agent",
		Type:          string(models.MessageTypeClarificationRequest),
		Metadata:      map[string]interface{}{"status": "pending"},
		RequestsInput: true,
	})
	require.NoError(t, err)

	var published []*bus.Event
	sub, err := eventBus.Subscribe(">", func(_ context.Context, event *bus.Event) error {
		if event.Type == events.TaskStateChanged || event.Type == events.TaskSessionStateChanged {
			published = append(published, event)
		}
		return nil
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = sub.Unsubscribe() })

	h := &Handlers{
		taskSvc:     svc,
		sessionRepo: repo,
		taskRepo:    repo,
		eventBus:    eventBus,
		logger:      testLogger(t).WithFields(),
	}
	h.setSessionWaitingForInput(context.Background(), taskID, sessionID)

	require.Len(t, published, 2)
	assert.Equal(t, events.TaskStateChanged, published[0].Type)
	data, ok := published[0].Data.(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, string(models.TaskPendingActionClarification), data["task_pending_action"])
	assert.Equal(t, events.TaskSessionStateChanged, published[1].Type)
}

type failingClarificationTaskRepository struct {
	repository.TaskRepository
	err error
}

func (r failingClarificationTaskRepository) UpdateTaskStateIfSessionState(
	context.Context,
	string,
	string,
	models.TaskSessionState,
	v1.TaskState,
) (v1.TaskState, bool, error) {
	return v1.TaskStateReview, false, r.err
}

func newClarificationTaskService(
	t *testing.T,
	repo *sqliterepo.Repository,
	tasks repository.TaskRepository,
	eventBus *bus.MemoryEventBus,
) *service.Service {
	t.Helper()
	return service.NewService(service.Repos{
		Workspaces:   repo,
		Tasks:        tasks,
		TaskRepos:    repo,
		Workflows:    repo,
		Messages:     repo,
		Turns:        repo,
		Sessions:     repo,
		GitSnapshots: repo,
		RepoEntities: repo,
		Executors:    repo,
		Environments: repo,
		Reviews:      repo,
	}, eventBus, testLogger(t), service.RepositoryDiscoveryConfig{})
}

func TestSetSessionRunning_PreservesSessionEventOnTaskServiceError(t *testing.T) {
	_, repo, eventBus := newTestTaskServiceWithEventBus(t)
	const taskID = "task-clarification-service-error"
	const sessionID = "session-clarification-service-error"
	seedMCPHandlerSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	require.NoError(t, repo.UpdateTaskState(context.Background(), taskID, v1.TaskStateReview))

	failingSvc := newClarificationTaskService(t, repo, failingClarificationTaskRepository{
		TaskRepository: repo,
		err:            errors.New("task state write failed"),
	}, eventBus)
	var published []string
	sub, err := eventBus.Subscribe(">", func(_ context.Context, event *bus.Event) error {
		published = append(published, event.Type)
		return nil
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = sub.Unsubscribe() })

	h := &Handlers{
		taskSvc:     failingSvc,
		sessionRepo: repo,
		taskRepo:    repo,
		eventBus:    eventBus,
		logger:      testLogger(t).WithFields(),
	}
	h.setSessionRunning(context.Background(), taskID, sessionID)

	require.Equal(t, []string{events.TaskSessionStateChanged}, published)
	session, err := repo.GetTaskSession(context.Background(), sessionID)
	require.NoError(t, err)
	assert.Equal(t, models.TaskSessionStateRunning, session.State)
}

func TestSetSessionRunning_QueuesSessionAfterBusyTaskPublication(t *testing.T) {
	svc, repo, eventBus := newTestTaskServiceWithEventBus(t)
	const taskID = "task-clarification-busy-queue"
	const sessionID = "session-clarification-busy-queue"
	seedMCPHandlerSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	require.NoError(t, repo.UpdateTaskState(context.Background(), taskID, v1.TaskStateReview))

	entered := make(chan struct{})
	release := make(chan struct{})
	var mu sync.Mutex
	var published []string
	first := true
	sub, err := eventBus.Subscribe(">", func(_ context.Context, event *bus.Event) error {
		mu.Lock()
		published = append(published, event.Type)
		block := first
		first = false
		mu.Unlock()
		if block {
			close(entered)
			<-release
		}
		return nil
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = sub.Unsubscribe() })

	ordinaryDone := make(chan struct{})
	go func() {
		svc.PublishTaskUpdated(context.Background(), &models.Task{
			ID:             taskID,
			WorkspaceID:    "ws-state-event",
			Title:          "ordinary",
			WorkflowID:     "wf-state-event",
			WorkflowStepID: "step-state-event",
		})
		close(ordinaryDone)
	}()
	<-entered

	h := &Handlers{
		taskSvc:     svc,
		sessionRepo: repo,
		taskRepo:    repo,
		eventBus:    eventBus,
		logger:      testLogger(t).WithFields(),
	}
	resumeDone := make(chan struct{})
	go func() {
		h.setSessionRunning(context.Background(), taskID, sessionID)
		close(resumeDone)
	}()
	select {
	case <-resumeDone:
	case <-time.After(time.Second):
		t.Fatal("clarification resume waited for the busy task publication")
	}

	close(release)
	<-ordinaryDone

	mu.Lock()
	got := append([]string(nil), published...)
	mu.Unlock()
	require.Equal(t, []string{
		events.TaskUpdated,
		events.TaskStateChanged,
		events.TaskSessionStateChanged,
	}, got)
}

func TestHandleCreateTask_SubtaskMissingDescription(t *testing.T) {
	h := &Handlers{}
	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"title":     "Fix bug",
		"parent_id": "task-parent",
	})

	resp, err := h.handleCreateTask(context.Background(), msg)
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeValidation)
}

func TestHandleCreateTask_InvalidPayload(t *testing.T) {
	h := &Handlers{}
	msg := &ws.Message{
		ID:      "test-id",
		Type:    ws.MessageTypeRequest,
		Action:  ws.ActionMCPCreateTask,
		Payload: json.RawMessage(`{invalid`),
	}

	resp, err := h.handleCreateTask(context.Background(), msg)
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeBadRequest)
}

func TestHandleCreateTask_TopLevel_MissingWorkspaceID(t *testing.T) {
	h := &Handlers{}
	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"title":       "New task",
		"workflow_id": "wf-1",
	})

	resp, err := h.handleCreateTask(context.Background(), msg)
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeUnauthorized)
}

func TestHandleCreateTask_TopLevel_MissingWorkflowID(t *testing.T) {
	h := &Handlers{}
	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"title":        "New task",
		"workspace_id": "ws-1",
	})

	resp, err := h.handleCreateTask(context.Background(), msg)
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeUnauthorized)
}

func TestHandleCreateTask_StartAgentRequiresResolvableAgentProfile(t *testing.T) {
	svc, _ := newTestTaskService(t)
	ctx := context.Background()
	workspaces, err := svc.ListWorkspaces(ctx)
	require.NoError(t, err)
	require.Len(t, workspaces, 1)
	workflows, err := svc.ListWorkflows(ctx, workspaces[0].ID, false)
	require.NoError(t, err)
	require.Len(t, workflows, 1)

	h := &Handlers{
		taskSvc:         svc,
		sessionLauncher: newMockSessionLauncher(),
		logger:          testLogger(t).WithFields(),
	}
	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"workspace_id": workspaces[0].ID,
		"workflow_id":  workflows[0].ID,
		"title":        "Invalid auto-start task",
		"description":  "This should not be persisted without a profile.",
	})

	resp, err := h.handleCreateTask(mcpTestExternalContext(ctx), msg)
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeValidation)

	tasks, err := svc.ListTasks(ctx, workflows[0].ID)
	require.NoError(t, err)
	assert.Empty(t, tasks, "failed auto-start preflight must not leave a broken task behind")
}

func TestHandleCreateTask_StartAgentFalseRequiresResolvableAgentProfile(t *testing.T) {
	svc, _ := newTestTaskService(t)
	ctx := context.Background()
	workspaces, err := svc.ListWorkspaces(ctx)
	require.NoError(t, err)
	require.Len(t, workspaces, 1)
	workflows, err := svc.ListWorkflows(ctx, workspaces[0].ID, false)
	require.NoError(t, err)
	require.Len(t, workflows, 1)

	h := &Handlers{
		taskSvc: svc,
		logger:  testLogger(t).WithFields(),
	}
	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"workspace_id": workspaces[0].ID,
		"workflow_id":  workflows[0].ID,
		"title":        "Invalid deferred task",
		"description":  "This should not be persisted without a profile.",
		"start_agent":  false,
	})

	resp, err := h.handleCreateTask(mcpTestExternalContext(ctx), msg)
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeValidation)

	tasks, err := svc.ListTasks(ctx, workflows[0].ID)
	require.NoError(t, err)
	assert.Empty(t, tasks, "failed deferred preflight must not leave a broken task behind")
}

func TestHandleCreateTask_StartAgentFalsePersistsInheritedAgentProfile(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	workspaces, err := svc.ListWorkspaces(ctx)
	require.NoError(t, err)
	require.Len(t, workspaces, 1)
	workflows, err := svc.ListWorkflows(ctx, workspaces[0].ID, false)
	require.NoError(t, err)
	require.Len(t, workflows, 1)

	sourceResult, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID: workspaces[0].ID,
		WorkflowID:  workflows[0].ID,
		Title:       "Source task",
	})
	source := sourceResult.Task
	require.NoError(t, err)
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID:                "source-session",
		TaskID:            source.ID,
		AgentProfileID:    "source-profile",
		ExecutorProfileID: "source-executor-profile",
		State:             models.TaskSessionStateWaitingForInput,
		IsPrimary:         true,
	}))

	h := &Handlers{
		taskSvc: svc,
		logger:  testLogger(t).WithFields(),
	}
	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"source_task_id": source.ID,
		"workspace_id":   workspaces[0].ID,
		"workflow_id":    workflows[0].ID,
		"title":          "Deferred child of context",
		"description":    "This should open later with the inherited profile.",
		"start_agent":    false,
	})

	resp, err := h.handleCreateTask(mcpTestKanbanContext(ctx, workspaces[0].ID, source.ID, "source-session"), msg)
	require.NoError(t, err)
	require.Equalf(t, ws.MessageTypeResponse, resp.Type, "create_task should succeed; payload: %s", string(resp.Payload))

	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(resp.Payload, &created))
	require.NotEmpty(t, created.ID)

	task, err := svc.GetTask(ctx, created.ID)
	require.NoError(t, err)
	require.NotNil(t, task.Metadata)
	assert.Equal(t, "source-profile", task.Metadata[models.MetaKeyAgentProfileID])
	assert.Equal(t, "source-executor-profile", task.Metadata[models.MetaKeyExecutorProfileID])
}

func TestHandleCreateTask_StartAgentFalsePersistsInheritedExecutorID(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	workspaces, err := svc.ListWorkspaces(ctx)
	require.NoError(t, err)
	require.Len(t, workspaces, 1)
	workflows, err := svc.ListWorkflows(ctx, workspaces[0].ID, false)
	require.NoError(t, err)
	require.Len(t, workflows, 1)

	sourceResult, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID: workspaces[0].ID,
		WorkflowID:  workflows[0].ID,
		Title:       "Source task",
	})
	source := sourceResult.Task
	require.NoError(t, err)
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID:             "source-session",
		TaskID:         source.ID,
		AgentProfileID: "source-profile",
		ExecutorID:     "exec-special",
		State:          models.TaskSessionStateWaitingForInput,
		IsPrimary:      true,
	}))

	h := &Handlers{
		taskSvc: svc,
		logger:  testLogger(t).WithFields(),
	}
	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"source_task_id": source.ID,
		"workspace_id":   workspaces[0].ID,
		"workflow_id":    workflows[0].ID,
		"title":          "Deferred task with bare executor",
		"description":    "This should open later with the inherited executor.",
		"start_agent":    false,
	})

	resp, err := h.handleCreateTask(mcpTestKanbanContext(ctx, workspaces[0].ID, source.ID, "source-session"), msg)
	require.NoError(t, err)
	require.Equalf(t, ws.MessageTypeResponse, resp.Type, "create_task should succeed; payload: %s", string(resp.Payload))

	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(resp.Payload, &created))
	require.NotEmpty(t, created.ID)

	task, err := svc.GetTask(ctx, created.ID)
	require.NoError(t, err)
	require.NotNil(t, task.Metadata)
	assert.Equal(t, "source-profile", task.Metadata[models.MetaKeyAgentProfileID])
	assert.Equal(t, "exec-special", task.Metadata[models.MetaKeyExecutorID])
	assert.Empty(t, task.Metadata[models.MetaKeyExecutorProfileID])
}

func TestHandleCreateTask_InheritsDeferredSourceTaskMetadata(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	workspaces, err := svc.ListWorkspaces(ctx)
	require.NoError(t, err)
	require.Len(t, workspaces, 1)
	workflows, err := svc.ListWorkflows(ctx, workspaces[0].ID, false)
	require.NoError(t, err)
	require.Len(t, workflows, 1)

	sourceResult, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID: workspaces[0].ID,
		WorkflowID:  workflows[0].ID,
		Title:       "Deferred source",
		Metadata: map[string]interface{}{
			models.MetaKeyAgentProfileID: "metadata-profile",
			models.MetaKeyExecutorID:     "metadata-executor",
		},
	})
	source := sourceResult.Task
	require.NoError(t, err)
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "deferred-source-session", TaskID: source.ID,
		State: models.TaskSessionStateWaitingForInput, IsPrimary: true,
	}))

	h := &Handlers{
		taskSvc: svc,
		logger:  testLogger(t).WithFields(),
	}
	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"source_task_id": source.ID,
		"workspace_id":   workspaces[0].ID,
		"workflow_id":    workflows[0].ID,
		"title":          "Child from deferred source",
		"description":    "This should inherit metadata without a source session.",
		"start_agent":    false,
	})

	resp, err := h.handleCreateTask(mcpTestKanbanContext(ctx, workspaces[0].ID, source.ID, "deferred-source-session"), msg)
	require.NoError(t, err)
	require.Equalf(t, ws.MessageTypeResponse, resp.Type, "create_task should succeed; payload: %s", string(resp.Payload))

	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(resp.Payload, &created))
	require.NotEmpty(t, created.ID)

	task, err := svc.GetTask(ctx, created.ID)
	require.NoError(t, err)
	require.NotNil(t, task.Metadata)
	assert.Equal(t, "metadata-profile", task.Metadata[models.MetaKeyAgentProfileID])
	assert.Equal(t, "metadata-executor", task.Metadata[models.MetaKeyExecutorID])
}

func TestHandleCreateTask_VerifiedCreatorSessionProfileWinsOverSourceMetadataAndDefaults(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	workspaces, err := svc.ListWorkspaces(ctx)
	require.NoError(t, err)
	require.Len(t, workspaces, 1)
	workflows, err := svc.ListWorkflows(ctx, workspaces[0].ID, false)
	require.NoError(t, err)
	require.Len(t, workflows, 1)

	workspaceDefaultProfileID := "workspace-default-profile"
	_, err = svc.UpdateWorkspace(ctx, workspaces[0].ID, &service.UpdateWorkspaceRequest{
		DefaultAgentProfileID: &workspaceDefaultProfileID,
	})
	require.NoError(t, err)
	workflowProfileID := "workflow-default-profile"
	_, err = svc.UpdateWorkflow(ctx, workflows[0].ID, &service.UpdateWorkflowRequest{
		AgentProfileID: &workflowProfileID,
	})
	require.NoError(t, err)

	sourceResult, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID: workspaces[0].ID,
		WorkflowID:  workflows[0].ID,
		Title:       "Current task",
		Metadata: map[string]interface{}{
			models.MetaKeyAgentProfileID:    "source-metadata-profile",
			models.MetaKeyExecutorProfileID: "source-metadata-executor",
		},
	})
	source := sourceResult.Task
	require.NoError(t, err)
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID:                "source-primary-session",
		TaskID:            source.ID,
		AgentProfileID:    workspaceDefaultProfileID,
		ExecutorProfileID: "session-executor-profile",
		State:             models.TaskSessionStateWaitingForInput,
		IsPrimary:         true,
	}))

	h := &Handlers{
		taskSvc: svc,
		logger:  testLogger(t).WithFields(),
	}
	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"source_task_id": source.ID,
		"workspace_id":   workspaces[0].ID,
		"workflow_id":    workflows[0].ID,
		"title":          "Follow-up from current task",
		"description":    "This should inherit the current task's configured profile.",
		"start_agent":    false,
	})

	resp, err := h.handleCreateTask(mcpTestKanbanContext(ctx, workspaces[0].ID, source.ID, "source-primary-session"), msg)
	require.NoError(t, err)
	require.Equalf(t, ws.MessageTypeResponse, resp.Type, "create_task should succeed; payload: %s", string(resp.Payload))

	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(resp.Payload, &created))
	require.NotEmpty(t, created.ID)

	task, err := svc.GetTask(ctx, created.ID)
	require.NoError(t, err)
	require.NotNil(t, task.Metadata)
	assert.Equal(t, workspaceDefaultProfileID, task.Metadata[models.MetaKeyAgentProfileID])
	assert.Equal(t, "source-metadata-executor", task.Metadata[models.MetaKeyExecutorProfileID])
}

func TestHandleCreateTask_VerifiedCreatorSessionProfileAndExecutorWinOverSourceMetadata(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	workspaces, err := svc.ListWorkspaces(ctx)
	require.NoError(t, err)
	require.Len(t, workspaces, 1)
	workflows, err := svc.ListWorkflows(ctx, workspaces[0].ID, false)
	require.NoError(t, err)
	require.Len(t, workflows, 1)

	sourceResult, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID: workspaces[0].ID,
		WorkflowID:  workflows[0].ID,
		Title:       "Current task",
		Metadata: map[string]interface{}{
			models.MetaKeyAgentProfileID: "source-metadata-profile",
		},
	})
	source := sourceResult.Task
	require.NoError(t, err)
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID:                "source-session-executor",
		TaskID:            source.ID,
		AgentProfileID:    "session-profile",
		ExecutorProfileID: "session-executor-profile",
		State:             models.TaskSessionStateWaitingForInput,
		IsPrimary:         true,
	}))

	h := &Handlers{
		taskSvc: svc,
		logger:  testLogger(t).WithFields(),
	}
	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"source_task_id": source.ID,
		"workspace_id":   workspaces[0].ID,
		"workflow_id":    workflows[0].ID,
		"title":          "Follow-up from mixed launch config",
		"description":    "This should inherit profile from metadata and executor from session.",
		"start_agent":    false,
	})

	resp, err := h.handleCreateTask(mcpTestKanbanContext(ctx, workspaces[0].ID, source.ID, "source-session-executor"), msg)
	require.NoError(t, err)
	require.Equalf(t, ws.MessageTypeResponse, resp.Type, "create_task should succeed; payload: %s", string(resp.Payload))

	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(resp.Payload, &created))
	require.NotEmpty(t, created.ID)

	task, err := svc.GetTask(ctx, created.ID)
	require.NoError(t, err)
	require.NotNil(t, task.Metadata)
	assert.Equal(t, "session-profile", task.Metadata[models.MetaKeyAgentProfileID])
	assert.Equal(t, "session-executor-profile", task.Metadata[models.MetaKeyExecutorProfileID])
}

func TestHandleCreateTask_WorkflowSwitchedSessionProfileWinsOverStaleMetadata(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	workspaces, err := svc.ListWorkspaces(ctx)
	require.NoError(t, err)
	require.Len(t, workspaces, 1)
	workflows, err := svc.ListWorkflows(ctx, workspaces[0].ID, false)
	require.NoError(t, err)
	require.Len(t, workflows, 1)

	sourceResult, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID: workspaces[0].ID,
		WorkflowID:  workflows[0].ID,
		Title:       "Workflow-routed task",
		Metadata: map[string]interface{}{
			models.MetaKeyAgentProfileID:    "stale-task-profile",
			models.MetaKeyExecutorProfileID: "stale-executor-profile",
		},
	})
	source := sourceResult.Task
	require.NoError(t, err)
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID:                "workflow-switched-session",
		TaskID:            source.ID,
		AgentProfileID:    "effective-step-profile",
		ExecutorProfileID: "effective-executor-profile",
		State:             models.TaskSessionStateWaitingForInput,
		IsPrimary:         true,
		Metadata: map[string]interface{}{
			models.SessionMetaKeyCreatedBy: models.SessionCreatedByWorkflowSwitch,
		},
	}))

	h := &Handlers{
		taskSvc: svc,
		logger:  testLogger(t).WithFields(),
	}
	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"source_task_id": source.ID,
		"workspace_id":   workspaces[0].ID,
		"workflow_id":    workflows[0].ID,
		"title":          "Follow-up from workflow-routed task",
		"description":    "This should inherit the effective step profile.",
		"start_agent":    false,
	})

	resp, err := h.handleCreateTask(mcpTestKanbanContext(ctx, workspaces[0].ID, source.ID, "workflow-switched-session"), msg)
	require.NoError(t, err)
	require.Equalf(t, ws.MessageTypeResponse, resp.Type, "create_task should succeed; payload: %s", string(resp.Payload))

	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(resp.Payload, &created))
	require.NotEmpty(t, created.ID)

	task, err := svc.GetTask(ctx, created.ID)
	require.NoError(t, err)
	require.NotNil(t, task.Metadata)
	assert.Equal(t, "effective-step-profile", task.Metadata[models.MetaKeyAgentProfileID])
	assert.Equal(t, "effective-executor-profile", task.Metadata[models.MetaKeyExecutorProfileID])
}

func TestHandleCreateTask_ExplicitAgentStillInheritsRoutedSessionExecutor(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	workspaces, err := svc.ListWorkspaces(ctx)
	require.NoError(t, err)
	require.Len(t, workspaces, 1)
	workflows, err := svc.ListWorkflows(ctx, workspaces[0].ID, false)
	require.NoError(t, err)
	require.Len(t, workflows, 1)

	sourceResult, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID: workspaces[0].ID,
		WorkflowID:  workflows[0].ID,
		Title:       "Workflow-routed task",
		Metadata: map[string]interface{}{
			models.MetaKeyAgentProfileID:    "stale-task-profile",
			models.MetaKeyExecutorProfileID: "stale-executor-profile",
		},
	})
	source := sourceResult.Task
	require.NoError(t, err)
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID:                "workflow-switched-session-explicit-agent",
		TaskID:            source.ID,
		AgentProfileID:    "effective-step-profile",
		ExecutorProfileID: "effective-executor-profile",
		State:             models.TaskSessionStateWaitingForInput,
		IsPrimary:         true,
		Metadata: map[string]interface{}{
			models.SessionMetaKeyCreatedBy: models.SessionCreatedByWorkflowSwitch,
		},
	}))

	h := &Handlers{
		taskSvc: svc,
		logger:  testLogger(t).WithFields(),
	}
	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"source_task_id":   source.ID,
		"workspace_id":     workspaces[0].ID,
		"workflow_id":      workflows[0].ID,
		"agent_profile_id": "explicit-agent-profile",
		"title":            "Follow-up with explicit agent",
		"description":      "This should keep the explicit agent and inherit the routed executor.",
		"start_agent":      false,
	})

	resp, err := h.handleCreateTask(mcpTestKanbanContext(ctx, workspaces[0].ID, source.ID, "workflow-switched-session-explicit-agent"), msg)
	require.NoError(t, err)
	require.Equalf(t, ws.MessageTypeResponse, resp.Type, "create_task should succeed; payload: %s", string(resp.Payload))

	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(resp.Payload, &created))
	require.NotEmpty(t, created.ID)

	task, err := svc.GetTask(ctx, created.ID)
	require.NoError(t, err)
	require.NotNil(t, task.Metadata)
	assert.Equal(t, "explicit-agent-profile", task.Metadata[models.MetaKeyAgentProfileID])
	assert.Equal(t, "effective-executor-profile", task.Metadata[models.MetaKeyExecutorProfileID])
}

func TestResolveMCPAutoStartConfig_WorkspaceDefaultSkipsTaskProfilesButPreservesExecutorInheritance(t *testing.T) {
	tests := []struct {
		name            string
		useParent       bool
		workflowProfile string
		wantProfile     string
	}{
		{
			name:        "top-level source uses workspace default",
			wantProfile: "workspace-default-profile",
		},
		{
			name:        "subtask parent uses workspace default",
			useParent:   true,
			wantProfile: "workspace-default-profile",
		},
		{
			name:            "workflow default precedes workspace default",
			workflowProfile: "workflow-profile",
			wantProfile:     "workflow-profile",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := newTestTaskService(t)
			ctx := context.Background()
			workspaces, err := svc.ListWorkspaces(ctx)
			require.NoError(t, err)
			require.Len(t, workspaces, 1)
			workflows, err := svc.ListWorkflows(ctx, workspaces[0].ID, false)
			require.NoError(t, err)
			require.Len(t, workflows, 1)

			workspaceProfile := "workspace-default-profile"
			_, err = svc.UpdateWorkspace(ctx, workspaces[0].ID, &service.UpdateWorkspaceRequest{
				DefaultAgentProfileID: &workspaceProfile,
			})
			require.NoError(t, err)
			if tt.workflowProfile != "" {
				_, err = svc.UpdateWorkflow(ctx, workflows[0].ID, &service.UpdateWorkflowRequest{
					AgentProfileID: &tt.workflowProfile,
				})
				require.NoError(t, err)
			}

			sourceResult, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
				WorkspaceID: workspaces[0].ID,
				WorkflowID:  workflows[0].ID,
				Title:       "Source task",
				Metadata: map[string]interface{}{
					models.MetaKeyAgentProfileID:    "source-profile",
					models.MetaKeyExecutorProfileID: "source-executor-profile",
				},
			})
			source := sourceResult.Task
			require.NoError(t, err)

			task := &models.Task{
				WorkspaceID: workspaces[0].ID,
				WorkflowID:  workflows[0].ID,
			}
			sourceTaskID := source.ID
			if tt.useParent {
				task.ParentID = source.ID
				sourceTaskID = ""
			}
			provider := &mcpUserSettingsProvider{settings: &usermodels.UserSettings{
				MCPTaskAgentProfileDefault: usermodels.MCPTaskAgentProfileDefaultWorkspaceDefault,
			}}
			h := &Handlers{taskSvc: svc, userSettingsProvider: provider, logger: testLogger(t).WithFields()}

			config, err := h.resolveMCPAutoStartConfigWithError(ctx, task, "", "", sourceTaskID)
			require.NoError(t, err)
			assert.Equal(t, tt.wantProfile, config.AgentProfileID)
			assert.Equal(t, "source-executor-profile", config.ExecutorProfileID)
			assert.Equal(t, 1, provider.calls)
		})
	}
}

func TestResolveMCPAutoStartConfig_ExplicitProfileDoesNotReadUserSettings(t *testing.T) {
	provider := &mcpUserSettingsProvider{err: errors.New("settings unavailable")}
	h := &Handlers{userSettingsProvider: provider, logger: testLogger(t).WithFields()}

	config, err := h.resolveMCPAutoStartConfigWithError(context.Background(), &models.Task{}, "explicit-profile", "", "")
	require.NoError(t, err)
	assert.Equal(t, "explicit-profile", config.AgentProfileID)
	assert.Zero(t, provider.calls)
}

func TestResolveMCPAutoStartConfig_WorkspaceDefaultUsesTargetWorkspace(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	workspaces, err := svc.ListWorkspaces(ctx)
	require.NoError(t, err)
	workflows, err := svc.ListWorkflows(ctx, workspaces[0].ID, false)
	require.NoError(t, err)

	sourceResult, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID: workspaces[0].ID,
		WorkflowID:  workflows[0].ID,
		Title:       "Source task",
		Metadata: map[string]interface{}{
			models.MetaKeyAgentProfileID: "source-profile",
		},
	})
	source := sourceResult.Task
	require.NoError(t, err)
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "target-workspace", Name: "Target"}))
	require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{
		ID: "target-workflow", WorkspaceID: "target-workspace", Name: "Target workflow",
	}))
	targetProfile := "target-workspace-profile"
	_, err = svc.UpdateWorkspace(ctx, "target-workspace", &service.UpdateWorkspaceRequest{
		DefaultAgentProfileID: &targetProfile,
	})
	require.NoError(t, err)

	h := &Handlers{
		taskSvc: svc,
		userSettingsProvider: &mcpUserSettingsProvider{settings: &usermodels.UserSettings{
			MCPTaskAgentProfileDefault: usermodels.MCPTaskAgentProfileDefaultWorkspaceDefault,
		}},
		logger: testLogger(t).WithFields(),
	}
	config, err := h.resolveMCPAutoStartConfigWithError(ctx, &models.Task{
		WorkspaceID: "target-workspace",
		WorkflowID:  "target-workflow",
	}, "", "", source.ID)
	require.NoError(t, err)
	assert.Equal(t, targetProfile, config.AgentProfileID)
}

func TestHandleCreateTask_WorkspaceDefaultPersistsTargetProfileAndInheritedExecutor(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	workspaces, err := svc.ListWorkspaces(ctx)
	require.NoError(t, err)
	require.Len(t, workspaces, 1)
	workflows, err := svc.ListWorkflows(ctx, workspaces[0].ID, false)
	require.NoError(t, err)
	require.Len(t, workflows, 1)

	workspaceProfile := "workspace-default-profile"
	_, err = svc.UpdateWorkspace(ctx, workspaces[0].ID, &service.UpdateWorkspaceRequest{
		DefaultAgentProfileID: &workspaceProfile,
	})
	require.NoError(t, err)
	sourceResult, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID: workspaces[0].ID,
		WorkflowID:  workflows[0].ID,
		Title:       "Source task",
		Metadata: map[string]interface{}{
			models.MetaKeyAgentProfileID: "source-profile",
			models.MetaKeyExecutorID:     "source-executor",
		},
	})
	source := sourceResult.Task
	require.NoError(t, err)
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "workspace-default-session", TaskID: source.ID,
		State: models.TaskSessionStateWaitingForInput, IsPrimary: true,
	}))

	h := &Handlers{
		taskSvc: svc,
		userSettingsProvider: &mcpUserSettingsProvider{settings: &usermodels.UserSettings{
			MCPTaskAgentProfileDefault: usermodels.MCPTaskAgentProfileDefaultWorkspaceDefault,
		}},
		logger: testLogger(t).WithFields(),
	}
	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"source_task_id": source.ID,
		"workspace_id":   workspaces[0].ID,
		"workflow_id":    workflows[0].ID,
		"title":          "Deferred task",
		"start_agent":    false,
	})

	resp, err := h.handleCreateTask(mcpTestKanbanContext(ctx, workspaces[0].ID, source.ID, "workspace-default-session"), msg)
	require.NoError(t, err)
	require.Equalf(t, ws.MessageTypeResponse, resp.Type, "create_task should succeed; payload: %s", string(resp.Payload))
	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(resp.Payload, &created))
	task, err := svc.GetTask(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, workspaceProfile, task.Metadata[models.MetaKeyAgentProfileID])
	assert.Equal(t, "source-executor", task.Metadata[models.MetaKeyExecutorID])
}

func TestHandleCreateTask_OmittedProfileFailuresCreateNoTask(t *testing.T) {
	tests := []struct {
		name     string
		provider *mcpUserSettingsProvider
		wantCode string
	}{
		{
			name:     "settings read error",
			provider: &mcpUserSettingsProvider{err: errors.New("settings unavailable")},
			wantCode: ws.ErrorCodeInternalError,
		},
		{
			name: "workspace policy has no default",
			provider: &mcpUserSettingsProvider{settings: &usermodels.UserSettings{
				MCPTaskAgentProfileDefault: usermodels.MCPTaskAgentProfileDefaultWorkspaceDefault,
			}},
			wantCode: ws.ErrorCodeValidation,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := newTestTaskService(t)
			ctx := context.Background()
			workspaces, err := svc.ListWorkspaces(ctx)
			require.NoError(t, err)
			workflows, err := svc.ListWorkflows(ctx, workspaces[0].ID, false)
			require.NoError(t, err)
			h := &Handlers{taskSvc: svc, userSettingsProvider: tt.provider, logger: testLogger(t).WithFields()}
			msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
				"workspace_id": workspaces[0].ID,
				"workflow_id":  workflows[0].ID,
				"title":        "Task that must not persist",
				"start_agent":  false,
			})

			resp, err := h.handleCreateTask(mcpTestExternalContext(ctx), msg)
			require.NoError(t, err)
			assertWSError(t, resp, tt.wantCode)
			tasks, err := svc.ListTasks(ctx, workflows[0].ID)
			require.NoError(t, err)
			assert.Empty(t, tasks)
		})
	}
}

func TestInheritFromTask_PrimarySessionLookupErrorFailsClosed(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()

	h := &Handlers{
		taskSvc: svc,
		logger:  testLogger(t).WithFields(),
	}
	require.NoError(t, repo.DB().Close())

	agentProfileID := ""
	executorProfileID := ""
	_, err := h.inheritFromTask(ctx, "source-task", &agentProfileID, &executorProfileID)
	require.Error(t, err)
}

func TestHandleCreateTask_InheritsDeferredParentTaskMetadata(t *testing.T) {
	svc, _ := newTestTaskService(t)
	ctx := context.Background()
	workspaces, err := svc.ListWorkspaces(ctx)
	require.NoError(t, err)
	require.Len(t, workspaces, 1)
	workflows, err := svc.ListWorkflows(ctx, workspaces[0].ID, false)
	require.NoError(t, err)
	require.Len(t, workflows, 1)

	parentResult, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID: workspaces[0].ID,
		WorkflowID:  workflows[0].ID,
		Title:       "Deferred parent",
		Metadata: map[string]interface{}{
			models.MetaKeyAgentProfileID: "parent-profile",
			models.MetaKeyExecutorID:     "parent-executor",
		},
	})
	parent := parentResult.Task
	require.NoError(t, err)

	h := &Handlers{
		taskSvc: svc,
		logger:  testLogger(t).WithFields(),
	}
	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"parent_id":   parent.ID,
		"title":       "Child from deferred parent",
		"start_agent": false,
	})

	resp, err := h.handleCreateTask(mcpTestExternalContext(ctx), msg)
	require.NoError(t, err)
	require.Equalf(t, ws.MessageTypeResponse, resp.Type, "create_task should succeed; payload: %s", string(resp.Payload))

	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(resp.Payload, &created))
	require.NotEmpty(t, created.ID)

	task, err := svc.GetTask(ctx, created.ID)
	require.NoError(t, err)
	require.NotNil(t, task.Metadata)
	assert.Equal(t, "parent-profile", task.Metadata[models.MetaKeyAgentProfileID])
	assert.Equal(t, "parent-executor", task.Metadata[models.MetaKeyExecutorID])
}

func TestHandleCreateTask_MetadataExecutorProfileClearsSessionExecutorID(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	workspaces, err := svc.ListWorkspaces(ctx)
	require.NoError(t, err)
	require.Len(t, workspaces, 1)
	workflows, err := svc.ListWorkflows(ctx, workspaces[0].ID, false)
	require.NoError(t, err)
	require.Len(t, workflows, 1)

	sourceResult, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID: workspaces[0].ID,
		WorkflowID:  workflows[0].ID,
		Title:       "Source with mixed launch metadata",
		Metadata: map[string]interface{}{
			models.MetaKeyExecutorProfileID: "metadata-executor-profile",
		},
	})
	source := sourceResult.Task
	require.NoError(t, err)
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID:             "mixed-source-session",
		TaskID:         source.ID,
		AgentProfileID: "source-profile",
		ExecutorID:     "session-executor",
		State:          models.TaskSessionStateWaitingForInput,
		IsPrimary:      true,
	}))

	h := &Handlers{
		taskSvc: svc,
		logger:  testLogger(t).WithFields(),
	}
	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"source_task_id": source.ID,
		"workspace_id":   workspaces[0].ID,
		"workflow_id":    workflows[0].ID,
		"title":          "Child without mixed executor metadata",
		"start_agent":    false,
	})

	resp, err := h.handleCreateTask(mcpTestKanbanContext(ctx, workspaces[0].ID, source.ID, "mixed-source-session"), msg)
	require.NoError(t, err)
	require.Equalf(t, ws.MessageTypeResponse, resp.Type, "create_task should succeed; payload: %s", string(resp.Payload))

	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(resp.Payload, &created))
	require.NotEmpty(t, created.ID)

	task, err := svc.GetTask(ctx, created.ID)
	require.NoError(t, err)
	require.NotNil(t, task.Metadata)
	assert.Equal(t, "source-profile", task.Metadata[models.MetaKeyAgentProfileID])
	assert.Equal(t, "metadata-executor-profile", task.Metadata[models.MetaKeyExecutorProfileID])
	assert.Empty(t, task.Metadata[models.MetaKeyExecutorID])
}

func TestHandleCreateTask_InvalidWorkflowReturnsValidationError(t *testing.T) {
	svc, _ := newTestTaskService(t)
	ctx := context.Background()
	workspaces, err := svc.ListWorkspaces(ctx)
	require.NoError(t, err)
	require.Len(t, workspaces, 1)

	h := &Handlers{
		taskSvc: svc,
		logger:  testLogger(t).WithFields(),
	}
	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"workspace_id": workspaces[0].ID,
		"workflow_id":  "missing-workflow",
		"title":        "Task with broken workflow lookup",
		"start_agent":  false,
	})

	resp, err := h.handleCreateTask(mcpTestExternalContext(ctx), msg)
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeValidation)

	var ep ws.ErrorPayload
	require.NoError(t, json.Unmarshal(resp.Payload, &ep))
	assert.Contains(t, ep.Message, "workflow_id")
	assert.Contains(t, ep.Message, "was not found")
}

func TestHandleCreateTask_StepOutsideWorkflowReturnsValidationError(t *testing.T) {
	svc, _ := newTestTaskService(t)
	ctx := context.Background()
	workspaces, err := svc.ListWorkspaces(ctx)
	require.NoError(t, err)
	require.Len(t, workspaces, 1)
	workflows, err := svc.ListWorkflows(ctx, workspaces[0].ID, false)
	require.NoError(t, err)
	require.Len(t, workflows, 1)
	svc.SetWorkflowStepGetter(&staticWorkflowStepGetter{
		steps: map[string]*workflowmodels.WorkflowStep{
			"foreign-step": {ID: "foreign-step", WorkflowID: "foreign-workflow"},
		},
	})

	h := &Handlers{
		taskSvc: svc,
		logger:  testLogger(t).WithFields(),
	}
	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"workspace_id":     workspaces[0].ID,
		"workflow_id":      workflows[0].ID,
		"workflow_step_id": "foreign-step",
		"title":            "Task with mismatched step",
		"agent_profile_id": "profile-1",
		"start_agent":      false,
	})

	resp, err := h.handleCreateTask(mcpTestExternalContext(ctx), msg)

	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeValidation)
	var ep ws.ErrorPayload
	require.NoError(t, json.Unmarshal(resp.Payload, &ep))
	assert.Contains(t, ep.Message, "workflow step not found")
}

func TestHandleCreateTask_StartAgentUsesWorkspaceDefaultAgentProfile(t *testing.T) {
	svc, _ := newTestTaskService(t)
	ctx := context.Background()
	workspaces, err := svc.ListWorkspaces(ctx)
	require.NoError(t, err)
	require.Len(t, workspaces, 1)
	workflows, err := svc.ListWorkflows(ctx, workspaces[0].ID, false)
	require.NoError(t, err)
	require.Len(t, workflows, 1)

	defaultProfileID := "workspace-default-profile"
	_, err = svc.UpdateWorkspace(ctx, workspaces[0].ID, &service.UpdateWorkspaceRequest{
		DefaultAgentProfileID: &defaultProfileID,
	})
	require.NoError(t, err)

	launcher := newMockSessionLauncher()
	h := &Handlers{
		taskSvc:         svc,
		sessionLauncher: launcher,
		logger:          testLogger(t).WithFields(),
	}
	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"workspace_id": workspaces[0].ID,
		"workflow_id":  workflows[0].ID,
		"title":        "Valid auto-start task",
		"description":  "This should launch with the workspace default profile.",
	})

	resp, err := h.handleCreateTask(mcpTestExternalContext(ctx), msg)
	require.NoError(t, err)
	require.Equalf(t, ws.MessageTypeResponse, resp.Type, "create_task should succeed; payload: %s", string(resp.Payload))

	select {
	case <-launcher.called:
	case <-time.After(2 * time.Second):
		t.Fatal("LaunchSession was not called within timeout")
	}
	req := launcher.getRequest()
	assert.Equal(t, defaultProfileID, req.AgentProfileID)
}

func TestResolveMCPAutoStartConfig_UsesWorkflowStepAgentProfile(t *testing.T) {
	svc, _, workflowCtrl, workflowRepo := newTestTaskServiceWithWorkflow(t)
	ctx := context.Background()
	workspace, workflow := defaultWorkspaceAndWorkflow(t, ctx, svc)
	step := seedWorkflowStep(t, ctx, workflowRepo, &workflowmodels.WorkflowStep{
		WorkflowID:      workflow.ID,
		Name:            "Implement",
		Position:        1,
		AgentProfileID:  "step-profile",
		AllowManualMove: true,
	})
	h := &Handlers{taskSvc: svc, workflowCtrl: workflowCtrl, logger: testLogger(t).WithFields()}

	config := h.resolveMCPAutoStartConfig(ctx, &models.Task{
		WorkspaceID:    workspace.ID,
		WorkflowID:     workflow.ID,
		WorkflowStepID: step.ID,
	}, "", "", "")

	assert.Equal(t, "step-profile", config.AgentProfileID)
}

func TestResolveMCPAutoStartConfig_UsesLowestPositionStepAgentProfileWhenNoStartStep(t *testing.T) {
	svc, _, workflowCtrl, workflowRepo := newTestTaskServiceWithWorkflow(t)
	ctx := context.Background()
	workspace, workflow := defaultWorkspaceAndWorkflow(t, ctx, svc)
	seedWorkflowStep(t, ctx, workflowRepo, &workflowmodels.WorkflowStep{
		WorkflowID:      workflow.ID,
		Name:            "Later",
		Position:        10,
		AgentProfileID:  "later-profile",
		AllowManualMove: true,
	})
	seedWorkflowStep(t, ctx, workflowRepo, &workflowmodels.WorkflowStep{
		WorkflowID:      workflow.ID,
		Name:            "First",
		Position:        2,
		AgentProfileID:  "first-profile",
		AllowManualMove: true,
	})
	h := &Handlers{taskSvc: svc, workflowCtrl: workflowCtrl, logger: testLogger(t).WithFields()}

	config := h.resolveMCPAutoStartConfig(ctx, &models.Task{
		WorkspaceID: workspace.ID,
		WorkflowID:  workflow.ID,
	}, "", "", "")

	assert.Equal(t, "first-profile", config.AgentProfileID)
}

func TestStartStepAgentProfile_UsesLowestPositionWhenNoStartStep(t *testing.T) {
	profileID := startStepAgentProfile([]*workflowmodels.WorkflowStep{
		{Position: 10, AgentProfileID: "later-profile"},
		nil,
		{Position: 2, AgentProfileID: "first-profile"},
	})

	assert.Equal(t, "first-profile", profileID)
}

func TestResolveMCPAutoStartConfig_UsesMarkedStartStepAgentProfile(t *testing.T) {
	svc, _, workflowCtrl, workflowRepo := newTestTaskServiceWithWorkflow(t)
	ctx := context.Background()
	workspace, workflow := defaultWorkspaceAndWorkflow(t, ctx, svc)
	seedWorkflowStep(t, ctx, workflowRepo, &workflowmodels.WorkflowStep{
		WorkflowID:      workflow.ID,
		Name:            "First",
		Position:        1,
		AgentProfileID:  "first-profile",
		AllowManualMove: true,
	})
	seedWorkflowStep(t, ctx, workflowRepo, &workflowmodels.WorkflowStep{
		WorkflowID:      workflow.ID,
		Name:            "Start Here",
		Position:        2,
		IsStartStep:     true,
		AgentProfileID:  "start-profile",
		AllowManualMove: true,
	})
	h := &Handlers{taskSvc: svc, workflowCtrl: workflowCtrl, logger: testLogger(t).WithFields()}

	config := h.resolveMCPAutoStartConfig(ctx, &models.Task{
		WorkspaceID: workspace.ID,
		WorkflowID:  workflow.ID,
	}, "", "", "")

	assert.Equal(t, "start-profile", config.AgentProfileID)
}

func TestResolveMCPAutoStartConfig_FallsBackToWorkflowAgentProfile(t *testing.T) {
	svc, _, workflowCtrl, workflowRepo := newTestTaskServiceWithWorkflow(t)
	ctx := context.Background()
	workspace, workflow := defaultWorkspaceAndWorkflow(t, ctx, svc)
	workflowProfileID := "workflow-profile"
	_, err := svc.UpdateWorkflow(ctx, workflow.ID, &service.UpdateWorkflowRequest{
		AgentProfileID: &workflowProfileID,
	})
	require.NoError(t, err)
	seedWorkflowStep(t, ctx, workflowRepo, &workflowmodels.WorkflowStep{
		WorkflowID:      workflow.ID,
		Name:            "Unassigned",
		Position:        1,
		AllowManualMove: true,
	})
	h := &Handlers{taskSvc: svc, workflowCtrl: workflowCtrl, logger: testLogger(t).WithFields()}

	config := h.resolveMCPAutoStartConfig(ctx, &models.Task{
		WorkspaceID: workspace.ID,
		WorkflowID:  workflow.ID,
	}, "", "", "")

	assert.Equal(t, workflowProfileID, config.AgentProfileID)
}

// The reported bug: a task pinned to an unpinned step still launches with the
// workflow default (resolveEffectiveAgentProfile -> resolveStepAgentProfile
// falls back to the workflow default and overrides the caller). MCP must report
// that same profile, not the caller's explicit one, or the stored metadata
// disagrees with the launched profile.
func TestResolveMCPAutoStartConfig_WorkflowDefaultOutranksExplicitOnUnpinnedStep(t *testing.T) {
	svc, _, workflowCtrl, workflowRepo := newTestTaskServiceWithWorkflow(t)
	ctx := context.Background()
	workspace, workflow := defaultWorkspaceAndWorkflow(t, ctx, svc)
	workflowProfileID := "workflow-profile"
	_, err := svc.UpdateWorkflow(ctx, workflow.ID, &service.UpdateWorkflowRequest{
		AgentProfileID: &workflowProfileID,
	})
	require.NoError(t, err)
	step := seedWorkflowStep(t, ctx, workflowRepo, &workflowmodels.WorkflowStep{
		WorkflowID:      workflow.ID,
		Name:            "Unassigned",
		Position:        1,
		AllowManualMove: true,
	})
	h := &Handlers{taskSvc: svc, workflowCtrl: workflowCtrl, logger: testLogger(t).WithFields()}

	config := h.resolveMCPAutoStartConfig(ctx, &models.Task{
		WorkspaceID:    workspace.ID,
		WorkflowID:     workflow.ID,
		WorkflowStepID: step.ID,
	}, "explicit-profile", "", "")

	assert.Equal(t, workflowProfileID, config.AgentProfileID)
}

// A task on a stepless workflow keeps the caller's explicit profile even when the
// workflow has a default: with no steps CreateTask assigns no start step, so the
// task launches stepless and resolveEffectiveAgentProfile keeps the caller
// profile. The workflow default must not leak in when the task will not be on a
// step at launch.
func TestResolveMCPAutoStartConfig_WorkflowDefaultDoesNotOverrideExplicitOnSteplessWorkflow(t *testing.T) {
	svc, _, workflowCtrl, _ := newTestTaskServiceWithWorkflow(t)
	ctx := context.Background()
	workspace, workflow := defaultWorkspaceAndWorkflow(t, ctx, svc)
	workflowProfileID := "workflow-profile"
	_, err := svc.UpdateWorkflow(ctx, workflow.ID, &service.UpdateWorkflowRequest{
		AgentProfileID: &workflowProfileID,
	})
	require.NoError(t, err)
	h := &Handlers{taskSvc: svc, workflowCtrl: workflowCtrl, logger: testLogger(t).WithFields()}

	config := h.resolveMCPAutoStartConfig(ctx, &models.Task{
		WorkspaceID: workspace.ID,
		WorkflowID:  workflow.ID,
	}, "explicit-profile", "", "")

	assert.Equal(t, "explicit-profile", config.AgentProfileID)
}

// A task created with an explicit profile but no step, on a workflow that has a
// start step, lands on that start step at CreateTask time. The orchestrator then
// launches it with the start step's pinned profile, overriding the caller. The
// reported/stored profile must match, or task metadata disagrees with the
// launched profile. This covers the stepless-at-resolve-time gap: the step is
// omitted here but the persisted task will sit on the start step at launch.
func TestResolveMCPAutoStartConfig_StartStepPinnedOutranksExplicitWhenStepOmitted(t *testing.T) {
	svc, _, workflowCtrl, workflowRepo := newTestTaskServiceWithWorkflow(t)
	ctx := context.Background()
	workspace, workflow := defaultWorkspaceAndWorkflow(t, ctx, svc)
	seedWorkflowStep(t, ctx, workflowRepo, &workflowmodels.WorkflowStep{
		WorkflowID:      workflow.ID,
		Name:            "Start",
		Position:        1,
		IsStartStep:     true,
		AgentProfileID:  "start-profile",
		AllowManualMove: true,
	})
	h := &Handlers{taskSvc: svc, workflowCtrl: workflowCtrl, logger: testLogger(t).WithFields()}

	config := h.resolveMCPAutoStartConfig(ctx, &models.Task{
		WorkspaceID: workspace.ID,
		WorkflowID:  workflow.ID,
	}, "explicit-profile", "", "")

	assert.Equal(t, "start-profile", config.AgentProfileID)
}

// Same stepless-at-resolve-time gap as above, but the start step is unpinned and
// the workflow supplies a default: the launcher applies the workflow default over
// the caller, so the reported profile must be the workflow default.
func TestResolveMCPAutoStartConfig_WorkflowDefaultOutranksExplicitWhenStepOmitted(t *testing.T) {
	svc, _, workflowCtrl, workflowRepo := newTestTaskServiceWithWorkflow(t)
	ctx := context.Background()
	workspace, workflow := defaultWorkspaceAndWorkflow(t, ctx, svc)
	workflowProfileID := "workflow-profile"
	_, err := svc.UpdateWorkflow(ctx, workflow.ID, &service.UpdateWorkflowRequest{
		AgentProfileID: &workflowProfileID,
	})
	require.NoError(t, err)
	seedWorkflowStep(t, ctx, workflowRepo, &workflowmodels.WorkflowStep{
		WorkflowID:      workflow.ID,
		Name:            "Start",
		Position:        1,
		IsStartStep:     true,
		AllowManualMove: true,
	})
	h := &Handlers{taskSvc: svc, workflowCtrl: workflowCtrl, logger: testLogger(t).WithFields()}

	config := h.resolveMCPAutoStartConfig(ctx, &models.Task{
		WorkspaceID: workspace.ID,
		WorkflowID:  workflow.ID,
	}, "explicit-profile", "", "")

	assert.Equal(t, workflowProfileID, config.AgentProfileID)
}

func TestResolveMCPAutoStartConfig_ExplicitAgentProfileWinsOverSourceTask(t *testing.T) {
	svc, _ := newTestTaskService(t)
	ctx := context.Background()
	workspaces, err := svc.ListWorkspaces(ctx)
	require.NoError(t, err)
	require.Len(t, workspaces, 1)
	workflows, err := svc.ListWorkflows(ctx, workspaces[0].ID, false)
	require.NoError(t, err)
	require.Len(t, workflows, 1)

	sourceResult, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID: workspaces[0].ID,
		WorkflowID:  workflows[0].ID,
		Title:       "Current task",
		Metadata: map[string]interface{}{
			models.MetaKeyAgentProfileID: "source-profile",
		},
	})
	source := sourceResult.Task
	require.NoError(t, err)
	h := &Handlers{taskSvc: svc, logger: testLogger(t).WithFields()}

	config := h.resolveMCPAutoStartConfig(ctx, &models.Task{
		WorkspaceID: workspaces[0].ID,
		WorkflowID:  workflows[0].ID,
	}, "explicit-profile", "", source.ID)

	assert.Equal(t, "explicit-profile", config.AgentProfileID)
}

func defaultWorkspaceAndWorkflow(t *testing.T, ctx context.Context, svc *service.Service) (*models.Workspace, *models.Workflow) {
	t.Helper()
	workspaces, err := svc.ListWorkspaces(ctx)
	require.NoError(t, err)
	require.Len(t, workspaces, 1)
	workflow, err := svc.CreateWorkflow(ctx, &service.CreateWorkflowRequest{
		WorkspaceID: workspaces[0].ID,
		Name:        "Workflow under test",
	})
	require.NoError(t, err)
	return workspaces[0], workflow
}

func seedWorkflowStep(t *testing.T, ctx context.Context, repo *workflowrepo.Repository, step *workflowmodels.WorkflowStep) *workflowmodels.WorkflowStep {
	t.Helper()
	require.NoError(t, repo.CreateStep(ctx, step))
	return step
}

// mockSessionLauncher captures LaunchSession calls for testing autoStartTask.
type mockSessionLauncher struct {
	mu         sync.Mutex
	req        *orchestrator.LaunchSessionRequest
	requests   []*orchestrator.LaunchSessionRequest
	launchErr  error
	called     chan struct{}
	calls      chan struct{}
	calledOnce sync.Once
	inspect    func(context.Context)
}

func newMockSessionLauncher() *mockSessionLauncher {
	return &mockSessionLauncher{called: make(chan struct{})}
}

func (m *mockSessionLauncher) LaunchSession(ctx context.Context, req *orchestrator.LaunchSessionRequest) (*orchestrator.LaunchSessionResponse, error) {
	m.mu.Lock()
	m.req = req
	m.requests = append(m.requests, req)
	m.mu.Unlock()
	if m.inspect != nil {
		m.inspect(ctx)
	}
	m.calledOnce.Do(func() { close(m.called) })
	if m.calls != nil {
		m.calls <- struct{}{}
	}
	return &orchestrator.LaunchSessionResponse{
		Success:   true,
		TaskID:    req.TaskID,
		SessionID: "session-1",
	}, m.launchErr
}

func (m *mockSessionLauncher) getRequest() *orchestrator.LaunchSessionRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.req
}

// The following methods satisfy the SessionLauncher interface but are not used by
// the autoStartTask tests. handleMessageTask tests use a dedicated fakeOrchestrator
// (see message_task_test.go) that exercises these paths.
func (m *mockSessionLauncher) PromptTask(context.Context, string, string, string, string, bool, []v1.MessageAttachment, bool) (*orchestrator.PromptResult, error) {
	return nil, nil
}
func (m *mockSessionLauncher) StartCreatedSession(context.Context, string, string, string, string, bool, bool, bool, []v1.MessageAttachment, []v1.EntityReference) (*executor.TaskExecution, error) {
	return nil, nil
}
func (m *mockSessionLauncher) StartCreatedSessionForPeerMessage(context.Context, messagequeue.QueueSessionIdentity, string, string, bool, bool, bool, []v1.MessageAttachment, []v1.EntityReference) (*executor.TaskExecution, error) {
	return nil, nil
}
func (m *mockSessionLauncher) ResumeTaskSession(context.Context, string, string) (*executor.TaskExecution, error) {
	return nil, nil
}
func (m *mockSessionLauncher) ProcessOnTurnStart(context.Context, string, string) (orchestrator.ProcessOnTurnStartResult, error) {
	return orchestrator.ProcessOnTurnStartResult{}, nil
}
func (m *mockSessionLauncher) QueueUserPrompt(context.Context, string, string, string, string, bool, []v1.MessageAttachment, map[string]interface{}, bool) error {
	return nil
}
func (m *mockSessionLauncher) QueueUserPromptWithReceipt(context.Context, string, string, string, string, bool, []v1.MessageAttachment, map[string]interface{}, bool) (string, error) {
	return "", nil
}
func (m *mockSessionLauncher) GetMessageQueue() *messagequeue.Service { return nil }

func (m *mockSessionLauncher) CheckQueueAdmissionReadiness(context.Context, messagequeue.QueueSessionIdentity) {
}

// QueueAndInterruptForPeerMessage always reports a successful immediate
// dispatch with a fake queued entry; tests exercising other outcomes
// (failure, not-dispatched) use fakeOrchestrator in message_task_test.go
// instead of this generic stub.
func (m *mockSessionLauncher) QueueAndInterruptForPeerMessage(context.Context, messagequeue.QueueSessionIdentity, string, map[string]interface{}) (*messagequeue.QueuedMessage, bool, error) {
	return &messagequeue.QueuedMessage{ID: "mock-entry"}, true, nil
}

func (m *mockSessionLauncher) RenameSession(context.Context, string, string) error { return nil }

func TestAutoStartTask_DefaultsToWorktreeExecutor(t *testing.T) {
	launcher := newMockSessionLauncher()
	log := testLogger(t)
	h := &Handlers{
		sessionLauncher: launcher,
		logger:          log.WithFields(),
	}

	task := &models.Task{
		ID:             "task-1",
		WorkspaceID:    "ws-1",
		WorkflowStepID: "step-1",
	}

	// Call with agent profile but no executor info
	h.autoStartTask(task, "agent-profile-1", "", "")

	select {
	case <-launcher.called:
	case <-time.After(2 * time.Second):
		t.Fatal("LaunchSession was not called within timeout")
	}

	req := launcher.getRequest()
	assert.Equal(t, models.ExecutorIDWorktree, req.ExecutorID, "should default to exec-worktree")
	assert.Equal(t, "", req.ExecutorProfileID)
	assert.Equal(t, "agent-profile-1", req.AgentProfileID)
	assert.Equal(t, "step-1", req.WorkflowStepID)
}

func TestAutoStartTask_ExplicitExecutorProfilePreserved(t *testing.T) {
	launcher := newMockSessionLauncher()
	log := testLogger(t)
	h := &Handlers{
		sessionLauncher: launcher,
		logger:          log.WithFields(),
	}

	task := &models.Task{
		ID:          "task-1",
		WorkspaceID: "ws-1",
	}

	// Call with explicit executor profile
	h.autoStartTask(task, "agent-profile-1", "exec-profile-docker", "")

	select {
	case <-launcher.called:
	case <-time.After(2 * time.Second):
		t.Fatal("LaunchSession was not called within timeout")
	}

	req := launcher.getRequest()
	assert.Equal(t, "exec-profile-docker", req.ExecutorProfileID, "explicit executor profile should be preserved")
	assert.Equal(t, "", req.ExecutorID, "executorID should be empty when profile is set")
}

func TestLaunchAutoStartTask_ExplicitCreatePromptUsesPreparedStart(t *testing.T) {
	launcher := newMockSessionLauncher()
	launcher.calls = make(chan struct{}, 2)
	h := &Handlers{
		sessionLauncher: launcher,
		logger:          testLogger(t),
	}

	h.launchAutoStartTask(context.Background(), &models.Task{
		ID: "task-1", WorkflowStepID: "step-explicit", Description: "initial request",
	}, mcpAutoStartConfig{
		AgentProfileID:      "agent-profile-1",
		ExecutorID:          models.ExecutorIDWorktree,
		InitialCreatePrompt: true,
	})

	for i := 0; i < 2; i++ {
		select {
		case <-launcher.calls:
		case <-time.After(2 * time.Second):
			t.Fatalf("LaunchSession call %d did not complete", i+1)
		}
	}

	launcher.mu.Lock()
	requests := append([]*orchestrator.LaunchSessionRequest(nil), launcher.requests...)
	launcher.mu.Unlock()
	require.Len(t, requests, 2)
	assert.Equal(t, orchestrator.IntentPrepare, requests[0].Intent)
	assert.True(t, requests[0].DeferredStart)
	assert.Equal(t, orchestrator.IntentStartCreated, requests[1].Intent)
	assert.Equal(t, "session-1", requests[1].SessionID)
	assert.True(t, requests[1].InitialCreatePrompt)
}

func TestLaunchAutoStartTask_PreservesContextValuesWithoutCallerCancellation(t *testing.T) {
	type contextKey string

	launcher := newMockSessionLauncher()
	log := testLogger(t)
	h := &Handlers{
		sessionLauncher: launcher,
		logger:          log.WithFields(),
	}

	key := contextKey("request-id")
	var capturedValue any
	var capturedErr error
	launcher.inspect = func(ctx context.Context) {
		capturedValue = ctx.Value(key)
		capturedErr = ctx.Err()
	}

	parentCtx, cancel := context.WithCancel(context.WithValue(context.Background(), key, "request-1"))
	cancel()

	h.launchAutoStartTask(parentCtx, &models.Task{
		ID:          "task-1",
		WorkspaceID: "ws-1",
	}, mcpAutoStartConfig{
		AgentProfileID: "agent-profile-1",
		ExecutorID:     models.ExecutorIDWorktree,
	})

	select {
	case <-launcher.called:
	case <-time.After(2 * time.Second):
		t.Fatal("LaunchSession was not called within timeout")
	}

	assert.Equal(t, "request-1", capturedValue)
	assert.NoError(t, capturedErr)
}

func TestLaunchAutoStartTask_SupersededWorkflowSwitchDoesNotRecordFailure(t *testing.T) {
	ctx := context.Background()
	taskSvc, repo := newTestTaskService(t)
	now := time.Now().UTC()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{
		ID: "workspace-auto-start-switch", Name: "Auto start switch", CreatedAt: now, UpdatedAt: now,
	}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{
		ID: "task-auto-start-switch", WorkspaceID: "workspace-auto-start-switch",
		Title: "Switch during launch", Description: "test", State: v1.TaskStateInProgress,
		CreatedAt: now, UpdatedAt: now,
	}))

	launcher := newMockSessionLauncher()
	launcher.launchErr = &executor.SessionStateSwitchedError{
		SessionID: "source-session", State: models.TaskSessionStateWaitingForInput,
	}
	core, observed := observer.New(zap.InfoLevel)
	log, err := logger.NewFromZap(zap.New(core))
	require.NoError(t, err)
	h := &Handlers{taskSvc: taskSvc, sessionLauncher: launcher, logger: log.WithFields()}
	h.launchAutoStartTask(ctx, &models.Task{
		ID: "task-auto-start-switch", WorkspaceID: "workspace-auto-start-switch",
	}, mcpAutoStartConfig{AgentProfileID: "profile-1", ExecutorID: models.ExecutorIDWorktree})

	select {
	case <-launcher.called:
	case <-time.After(2 * time.Second):
		t.Fatal("LaunchSession was not called within timeout")
	}
	require.Eventually(t, func() bool {
		return observed.FilterMessage("MCP task auto-start yielded to a workflow session switch").Len() == 1
	}, 2*time.Second, 5*time.Millisecond)
	task, err := taskSvc.GetTask(ctx, "task-auto-start-switch")
	require.NoError(t, err)
	assert.NotContains(t, task.Metadata, models.MetaKeyAutoStartError)
	assert.NotContains(t, task.Metadata, models.MetaKeyAutoStartFailed)
}

func TestResolveTaskRepositories_ExplicitRepos(t *testing.T) {
	log := testLogger(t)
	h := &Handlers{logger: log.WithFields()}

	explicit := []mcpRepositoryInput{
		{RepositoryID: "repo-1", BaseBranch: "main"},
		{LocalPath: "/tmp/myrepo"},
	}
	result, err := h.resolveTaskRepositories(context.Background(), "", "", explicit)
	require.NoError(t, err)
	require.Len(t, result.Repos, 2)
	assert.Equal(t, "repo-1", result.Repos[0].RepositoryID)
	assert.Equal(t, "main", result.Repos[0].BaseBranch)
	assert.Equal(t, "/tmp/myrepo", result.Repos[1].LocalPath)
	assert.Empty(t, result.WorkspaceID, "workspace should not be set for explicit repos")
	assert.Empty(t, result.WorkflowID, "workflow should not be set for explicit repos")
}

func TestResolveTaskRepositories_ExplicitGitHubURL(t *testing.T) {
	log := testLogger(t)
	h := &Handlers{logger: log.WithFields()}

	explicit := []mcpRepositoryInput{
		{GitHubURL: "https://github.com/acme/widgets", BaseBranch: "main"},
	}
	result, err := h.resolveTaskRepositories(context.Background(), "", "", explicit)
	require.NoError(t, err)
	require.Len(t, result.Repos, 1)
	assert.Equal(t, "https://github.com/acme/widgets", result.Repos[0].GitHubURL)
	assert.Equal(t, "main", result.Repos[0].BaseBranch)
}

func TestResolveTaskRepositories_NoInputs_ReturnsEmpty(t *testing.T) {
	log := testLogger(t)
	h := &Handlers{logger: log.WithFields()}

	result, err := h.resolveTaskRepositories(context.Background(), "", "", nil)
	require.NoError(t, err)
	assert.Empty(t, result.Repos)
}

// --- Integration tests using real task service ---

// seedParentWithRepo creates a workspace, workflow, repository, and a parent
// task linked to that repository. Returns the parent task ID. The parent's
// task_repository row is anchored to a non-default branch ("pr-metrics") on
// purpose so inheritance tests can assert what subtasks do with the parent's
// branch (same-repo subtasks inherit it for stacked-PR ergonomics; the
// worktree manager's fallback rescues launches if the branch went stale).
func seedParentWithRepo(t *testing.T, svc *service.Service, repo *sqliterepo.Repository) string {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-1", Name: "Test"}))
	require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf-1", WorkspaceID: "ws-1", Name: "Board"}))
	require.NoError(t, repo.CreateRepository(ctx, &models.Repository{
		ID: "repo-parent", WorkspaceID: "ws-1", Name: "Parent Repo", DefaultBranch: "main",
	}))
	parentResult, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID: "ws-1",
		WorkflowID:  "wf-1",
		Title:       "Parent task",
		Repositories: []service.TaskRepositoryInput{
			{RepositoryID: "repo-parent", BaseBranch: "pr-metrics"},
		},
	})
	parent := parentResult.Task
	require.NoError(t, err)
	return parent.ID
}

// TestResolveTaskRepositories_ParentWithoutExplicitRepos_InheritsRepoAndBaseBranch
// asserts the same-repo subtask path: the parent's RepositoryID and
// BaseBranch carry over so the subtask branches off the same starting point
// (sibling branches, ergonomic for stacked PRs). CheckoutBranch is dropped
// because two worktrees cannot share a working branch.
func TestResolveTaskRepositories_ParentWithoutExplicitRepos_InheritsRepoAndBaseBranch(t *testing.T) {
	svc, repo := newTestTaskService(t)
	parentID := seedParentWithRepo(t, svc, repo)

	log := testLogger(t)
	h := &Handlers{taskSvc: svc, logger: log.WithFields()}

	result, err := h.resolveTaskRepositories(context.Background(), parentID, "", nil)
	require.NoError(t, err)
	require.Len(t, result.Repos, 1, "subtask without explicit repos inherits parent's repos")
	assert.Equal(t, "repo-parent", result.Repos[0].RepositoryID)
	assert.Equal(t, "pr-metrics", result.Repos[0].BaseBranch, "same-repo subtask should inherit parent's base_branch for stacked-PR ergonomics")
	assert.Empty(t, result.Repos[0].CheckoutBranch, "subtask must not inherit parent's checkout_branch (worktrees cannot share a branch)")
	assert.Equal(t, "ws-1", result.WorkspaceID)
	assert.Equal(t, "wf-1", result.WorkflowID)
}

// TestCreateSubtaskFromParent_SameRepoInheritsParentBaseBranch is the
// end-to-end check that the parent's base_branch is persisted onto the
// subtask's task_repository row when the subtask targets the same repo.
// This is the desired behaviour: agents stacking work on top of a parent
// PR get a subtask anchored to the same starting point. The worktree
// manager's fallback (covered in worktree tests) is the safety net for
// cases where the inherited branch later goes stale.
func TestCreateSubtaskFromParent_SameRepoInheritsParentBaseBranch(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	parentID := seedParentWithRepo(t, svc, repo)

	log := testLogger(t)
	h := &Handlers{taskSvc: svc, logger: log.WithFields()}

	resolved, err := h.resolveTaskRepositories(ctx, parentID, "", nil)
	require.NoError(t, err)

	subtaskResult, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID:  resolved.WorkspaceID,
		WorkflowID:   resolved.WorkflowID,
		ParentID:     parentID,
		Title:        "Child",
		Description:  "do the thing",
		Repositories: resolved.Repos,
	})
	subtask := subtaskResult.Task
	require.NoError(t, err)
	require.Len(t, subtask.Repositories, 1)
	assert.Equal(t, "repo-parent", subtask.Repositories[0].RepositoryID)
	assert.Equal(t, "pr-metrics", subtask.Repositories[0].BaseBranch, "same-repo subtask should inherit parent's base_branch")
}

// TestCreateSubtaskFromParent_DifferentRepoUsesNewRepoDefault verifies the
// cross-repo path: when the agent points the subtask at a different repo
// (via repository_id / repository_url / local_path) without an explicit
// base_branch, the subtask anchors to that repo's default_branch — never
// the parent's branch.
func TestCreateSubtaskFromParent_DifferentRepoUsesNewRepoDefault(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	parentID := seedParentWithRepo(t, svc, repo)

	require.NoError(t, repo.CreateRepository(ctx, &models.Repository{
		ID: "repo-sibling", WorkspaceID: "ws-1", Name: "Sibling", DefaultBranch: "trunk",
	}))

	log := testLogger(t)
	h := &Handlers{taskSvc: svc, logger: log.WithFields()}

	explicit := []mcpRepositoryInput{{RepositoryID: "repo-sibling"}}
	resolved, err := h.resolveTaskRepositories(ctx, parentID, "", explicit)
	require.NoError(t, err)

	subtaskResult, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID:  resolved.WorkspaceID,
		WorkflowID:   resolved.WorkflowID,
		ParentID:     parentID,
		Title:        "Cross-repo child",
		Description:  "do the thing",
		Repositories: resolved.Repos,
	})
	subtask := subtaskResult.Task
	require.NoError(t, err)
	require.Len(t, subtask.Repositories, 1)
	assert.Equal(t, "repo-sibling", subtask.Repositories[0].RepositoryID)
	assert.Equal(t, "trunk", subtask.Repositories[0].BaseBranch, "cross-repo subtask should anchor to the new repo's default_branch, not parent's pr-metrics")
}

// TestHandleCreateTask_SubtaskBaseBranchOverride pins the bug-fix path:
// when an MCP caller passes base_branch at the top level (no per-repo
// entries) for a same-repo subtask, the override beats the parent's
// inherited base_branch. Previously the top-level base_branch was
// silently dropped unless the caller also restated repository_id, so a
// "give me a child task that branches off feature/X" call quietly
// landed on the parent's branch instead.
func TestHandleCreateTask_SubtaskBaseBranchOverride(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	parentID := seedParentWithRepo(t, svc, repo)

	log := testLogger(t)
	h := &Handlers{taskSvc: svc, logger: log.WithFields()}

	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"title":            "Child",
		"description":      "do the thing",
		"parent_id":        parentID,
		"base_branch":      "feature/create-new-page-endp-05z",
		"agent_profile_id": "profile-1",
		"start_agent":      false,
	})

	resp, err := h.handleCreateTask(mcpTestExternalContext(ctx), msg)
	require.NoError(t, err)
	require.Equalf(t, ws.MessageTypeResponse, resp.Type, "create_task should succeed; payload: %s", string(resp.Payload))

	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(resp.Payload, &created))
	require.NotEmpty(t, created.ID)

	subtask, err := svc.GetTask(ctx, created.ID)
	require.NoError(t, err)
	require.Len(t, subtask.Repositories, 1, "subtask should inherit parent's repository")
	assert.Equal(t, "repo-parent", subtask.Repositories[0].RepositoryID, "subtask should still bind to parent's repo")
	assert.Equal(t, "feature/create-new-page-endp-05z", subtask.Repositories[0].BaseBranch,
		"top-level base_branch must override parent's inherited base_branch when no explicit repos are passed")
}

// TestHandleCreateTask_SubtaskBaseBranchOverride_ExplicitReposWin asserts
// the inverse: when the caller provides per-repo entries, those are
// authoritative — the top-level base_branch must NOT clobber an explicit
// per-repo BaseBranch. This preserves cross-repo and multi-repo callers
// that already control branch selection per entry.
func TestHandleCreateTask_SubtaskBaseBranchOverride_ExplicitReposWin(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	parentID := seedParentWithRepo(t, svc, repo)

	require.NoError(t, repo.CreateRepository(ctx, &models.Repository{
		ID: "repo-sibling", WorkspaceID: "ws-1", Name: "Sibling", DefaultBranch: "trunk",
	}))

	log := testLogger(t)
	h := &Handlers{taskSvc: svc, logger: log.WithFields()}

	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "other", Name: "Other"}))
	require.NoError(t, repo.CreateRepository(ctx, &models.Repository{ID: "foreign", WorkspaceID: "other", Name: "Foreign", DefaultBranch: "main"}))
	for _, id := range []string{"repo-sibling", "foreign"} {
		invalid := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]any{
			"title": "Invalid child", "parent_id": parentID, "agent_profile_id": "profile-1", "start_agent": false,
			"repositories": []map[string]string{{"repository_id": "repo-sibling", "base_branch": "develop"}, {"repository_id": id, "base_branch": "develop"}},
		})
		rejected, err := h.handleCreateTask(mcpTestExternalContext(ctx), invalid)
		require.NoError(t, err)
		require.Equal(t, ws.MessageTypeError, rejected.Type)
		children, err := repo.ListChildren(ctx, parentID)
		require.NoError(t, err)
		require.Empty(t, children)
	}
	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"title":            "Cross-repo child",
		"description":      "do the thing",
		"parent_id":        parentID,
		"agent_profile_id": "profile-1",
		// Explicit per-repo entry with its own base_branch.
		"repositories": []map[string]interface{}{
			{"repository_id": "repo-sibling", "base_branch": "develop"},
			{"repository_id": "repo-parent", "base_branch": "release"},
		},
		// Top-level base_branch should be ignored because explicit repos win.
		"base_branch": "should-not-be-applied",
		"start_agent": false,
	})

	resp, err := h.handleCreateTask(mcpTestExternalContext(ctx), msg)
	require.NoError(t, err)
	require.Equalf(t, ws.MessageTypeResponse, resp.Type, "create_task should succeed; payload: %s", string(resp.Payload))

	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(resp.Payload, &created))

	subtask, err := svc.GetTask(ctx, created.ID)
	require.NoError(t, err)
	require.Len(t, subtask.Repositories, 2)
	require.Equal(t, "repo-parent", subtask.Repositories[1].RepositoryID)
	require.Equal(t, "release", subtask.Repositories[1].BaseBranch)
	children, err := repo.ListChildren(ctx, parentID)
	require.NoError(t, err)
	require.Len(t, children, 1)
	assert.Equal(t, "repo-sibling", subtask.Repositories[0].RepositoryID)
	assert.Equal(t, "develop", subtask.Repositories[0].BaseBranch,
		"explicit per-repo base_branch must win over the top-level override")
}

// @covers AC-TASKS-MCP-WORKSPACE-MODE-004.5
func TestHandleCreateTask_InheritParentRejectsUnmatchedMaterializedRepository(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	parentID := seedParentWithRepo(t, svc, repo)
	parentEnv := &models.TaskEnvironment{
		ID:            "env-parent-admission",
		TaskID:        parentID,
		ExecutorType:  string(models.ExecutorTypeWorktree),
		Status:        models.TaskEnvironmentStatusCreating,
		WorkspacePath: "/tmp/parent-admission",
	}
	require.NoError(t, repo.CreateTaskEnvironment(ctx, parentEnv))
	require.NoError(t, repo.CreateTaskEnvironmentRepo(ctx, &models.TaskEnvironmentRepo{
		TaskEnvironmentID: parentEnv.ID,
		RepositoryID:      "repo-parent",
		BranchSlug:        "feature-parent",
		Status:            "active",
	}))
	parentEnv.Status = models.TaskEnvironmentStatusReady
	require.NoError(t, repo.UpdateTaskEnvironment(ctx, parentEnv))

	h := &Handlers{taskSvc: svc, logger: testLogger(t).WithFields()}
	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"title":            "Child",
		"description":      "do the thing",
		"parent_id":        parentID,
		"workspace_mode":   "inherit_parent",
		"repositories":     []map[string]interface{}{{"repository_id": "repo-parent", "base_branch": "main"}},
		"agent_profile_id": "profile-1",
		"start_agent":      false,
	})

	resp, err := h.handleCreateTask(mcpTestExternalContext(ctx), msg)
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeValidation)
	require.Contains(t, string(resp.Payload), "workspace_mode=new_workspace")

	children, err := repo.ListChildren(ctx, parentID)
	require.NoError(t, err)
	assert.Empty(t, children, "rejected admission must not create a child task")
}

func TestHandleCreateTask_InheritParentRejectsUnmatchedBaseBranchOverride(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	parentID := seedParentWithRepo(t, svc, repo)
	parentEnv := &models.TaskEnvironment{
		ID:            "env-parent-base-override",
		TaskID:        parentID,
		ExecutorType:  string(models.ExecutorTypeWorktree),
		Status:        models.TaskEnvironmentStatusCreating,
		WorkspacePath: "/tmp/parent-base-override",
	}
	require.NoError(t, repo.CreateTaskEnvironment(ctx, parentEnv))
	require.NoError(t, repo.CreateTaskEnvironmentRepo(ctx, &models.TaskEnvironmentRepo{
		TaskEnvironmentID: parentEnv.ID,
		RepositoryID:      "repo-parent",
		BranchSlug:        "feature-parent",
		Status:            "active",
	}))
	parentEnv.Status = models.TaskEnvironmentStatusReady
	require.NoError(t, repo.UpdateTaskEnvironment(ctx, parentEnv))

	h := &Handlers{taskSvc: svc, logger: testLogger(t).WithFields()}
	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"title":            "Child",
		"description":      "do the thing",
		"parent_id":        parentID,
		"workspace_mode":   "inherit_parent",
		"base_branch":      "main",
		"agent_profile_id": "profile-1",
		"start_agent":      false,
	})

	resp, err := h.handleCreateTask(mcpTestExternalContext(ctx), msg)
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeValidation)
	require.Contains(t, string(resp.Payload), "workspace_mode=new_workspace")

	children, err := repo.ListChildren(ctx, parentID)
	require.NoError(t, err)
	assert.Empty(t, children, "rejected branch override must not create a child task")
}

func TestHandleCreateTask_SubtaskDefaultsToParentWorkspaceAndWorkflow(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	parentID := seedParentWithRepo(t, svc, repo)
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-2", Name: "Wrong"}))
	require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf-2", WorkspaceID: "ws-2", Name: "Wrong Board"}))

	log := testLogger(t)
	h := &Handlers{taskSvc: svc, logger: log.WithFields()}

	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"title":            "Child",
		"description":      "do the thing",
		"parent_id":        parentID,
		"workflow_step_id": "step-wrong-board",
		"agent_profile_id": "profile-1",
		"start_agent":      false,
	})

	resp, err := h.handleCreateTask(mcpTestExternalContext(ctx), msg)
	require.NoError(t, err)
	require.Equalf(t, ws.MessageTypeResponse, resp.Type, "create_task should succeed; payload: %s", string(resp.Payload))

	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(resp.Payload, &created))

	subtask, err := svc.GetTask(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, "ws-1", subtask.WorkspaceID, "subtask workspace must come from parent")
	assert.Equal(t, "wf-1", subtask.WorkflowID, "subtask workflow must come from parent")
	assert.Empty(t, subtask.WorkflowStepID, "subtask workflow step must not come from caller-supplied step without an explicit workflow")

	workspaceMeta, ok := subtask.Metadata["workspace"].(map[string]interface{})
	require.True(t, ok, "MCP subtasks should persist a workspace policy by default")
	assert.Equal(t, "new_workspace", workspaceMeta["mode"], "MCP subtasks should use a separate workspace by default")
}

func TestHandleCreateTask_SubtaskCanRequestNewWorkspaceMode(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	parentID := seedParentWithRepo(t, svc, repo)

	log := testLogger(t)
	h := &Handlers{taskSvc: svc, logger: log.WithFields()}

	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"title":            "Child",
		"description":      "do the thing",
		"parent_id":        parentID,
		"workspace_mode":   "new_workspace",
		"agent_profile_id": "profile-1",
		"start_agent":      false,
	})

	resp, err := h.handleCreateTask(mcpTestExternalContext(ctx), msg)
	require.NoError(t, err)
	require.Equalf(t, ws.MessageTypeResponse, resp.Type, "create_task should succeed; payload: %s", string(resp.Payload))

	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(resp.Payload, &created))

	subtask, err := svc.GetTask(ctx, created.ID)
	require.NoError(t, err)
	workspaceMeta, ok := subtask.Metadata["workspace"].(map[string]interface{})
	require.True(t, ok, "explicit MCP workspace_mode should be persisted")
	assert.Equal(t, "new_workspace", workspaceMeta["mode"])
}

func TestHandleCreateTask_SubtaskHonorsExplicitWorkspaceAndWorkflow(t *testing.T) {
	svc, repo := newTestTaskService(t)
	svc.SetWorkflowStepGetter(&staticWorkflowStepGetter{
		steps: map[string]*workflowmodels.WorkflowStep{
			"step-other": {ID: "step-other", WorkflowID: "wf-2"},
		},
	})
	ctx := context.Background()
	parentID := seedParentWithRepo(t, svc, repo)
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-2", Name: "Other"}))
	require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf-2", WorkspaceID: "ws-2", Name: "Other Board"}))
	require.NoError(t, repo.CreateRepository(ctx, &models.Repository{
		ID: "repo-other", WorkspaceID: "ws-2", Name: "Other Repo", DefaultBranch: "main",
	}))

	log := testLogger(t)
	h := &Handlers{taskSvc: svc, logger: log.WithFields()}

	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"title":            "Cross-workspace child",
		"description":      "do the thing",
		"parent_id":        parentID,
		"workspace_id":     "ws-2",
		"workflow_id":      "wf-2",
		"workflow_step_id": "step-other",
		"repositories": []map[string]interface{}{
			{"repository_id": "repo-other"},
		},
		"agent_profile_id": "profile-1",
		"start_agent":      false,
	})

	resp, err := h.handleCreateTask(mcpTestExternalContext(ctx), msg)
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeValidation)
	tasks, err := svc.ListTasks(ctx, "wf-1")
	require.NoError(t, err)
	assert.Len(t, tasks, 1, "cross-workspace parent must not create a task")
}

func TestHandleCreateTask_SubtaskExplicitWorkspaceAutoResolvesWorkflow(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	parentID := seedParentWithRepo(t, svc, repo)
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-2", Name: "Other"}))
	require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf-2", WorkspaceID: "ws-2", Name: "Other Board"}))
	require.NoError(t, repo.CreateRepository(ctx, &models.Repository{
		ID: "repo-other", WorkspaceID: "ws-2", Name: "Other Repo", DefaultBranch: "main",
	}))

	log := testLogger(t)
	h := &Handlers{taskSvc: svc, logger: log.WithFields()}

	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"title":        "Cross-workspace child",
		"description":  "do the thing",
		"parent_id":    parentID,
		"workspace_id": "ws-2",
		"repositories": []map[string]interface{}{
			{"repository_id": "repo-other"},
		},
		"agent_profile_id": "profile-1",
		"start_agent":      false,
	})

	resp, err := h.handleCreateTask(mcpTestExternalContext(ctx), msg)
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeValidation)
	tasks, err := svc.ListTasks(ctx, "wf-1")
	require.NoError(t, err)
	assert.Len(t, tasks, 1, "cross-workspace parent must not create a task")
}

func TestHandleCreateTask_SubtaskRejectsWorkflowFromDifferentWorkspace(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	parentID := seedParentWithRepo(t, svc, repo)
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-2", Name: "Other"}))
	require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf-2", WorkspaceID: "ws-2", Name: "Other Board"}))

	log := testLogger(t)
	h := &Handlers{taskSvc: svc, logger: log.WithFields()}

	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"title":            "Cross-workspace child",
		"description":      "do the thing",
		"parent_id":        parentID,
		"workflow_id":      "wf-2",
		"agent_profile_id": "profile-1",
		"start_agent":      false,
	})

	resp, err := h.handleCreateTask(mcpTestExternalContext(ctx), msg)
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeValidation)

	var ep ws.ErrorPayload
	require.NoError(t, json.Unmarshal(resp.Payload, &ep))
	assert.Contains(t, ep.Message, "workflow_id and workspace_id must refer to the same workspace")
}

func TestResolveTaskRepositories_ParentWithExplicitRepos_OverridesRepoButInheritsWorkspace(t *testing.T) {
	svc, repo := newTestTaskService(t)
	parentID := seedParentWithRepo(t, svc, repo)

	log := testLogger(t)
	h := &Handlers{taskSvc: svc, logger: log.WithFields()}

	explicit := []mcpRepositoryInput{
		{GitHubURL: "https://github.com/acme/sibling", BaseBranch: "develop"},
	}
	result, err := h.resolveTaskRepositories(context.Background(), parentID, "", explicit)
	require.NoError(t, err)
	require.Len(t, result.Repos, 1, "explicit repos override parent's repos")
	assert.Equal(t, "https://github.com/acme/sibling", result.Repos[0].GitHubURL)
	assert.Equal(t, "develop", result.Repos[0].BaseBranch)
	assert.Empty(t, result.Repos[0].RepositoryID, "explicit repo should not be conflated with parent's RepositoryID")
	assert.Equal(t, "ws-1", result.WorkspaceID, "subtask still inherits parent's workspace")
	assert.Equal(t, "wf-1", result.WorkflowID, "subtask still inherits parent's workflow")
}

func TestResolveTaskRepositories_EphemeralParent_Rejected(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()

	// Seed workspace and ephemeral task
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-1", Name: "Test"}))
	taskResult, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID: "ws-1",
		Title:       "Quick Chat",
		IsEphemeral: true,
	})
	task := taskResult.Task
	require.NoError(t, err)

	log := testLogger(t)
	h := &Handlers{taskSvc: svc, logger: log.WithFields()}

	_, err = h.resolveTaskRepositories(ctx, task.ID, "", nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ephemeral")
}

func TestResolveTaskRepositories_SubtaskParent_Rejected(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()

	// Seed workspace, non-office workflow, root task, and a subtask
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-1", Name: "Test"}))
	require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf-1", WorkspaceID: "ws-1", Name: "Board"}))
	rootResult, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID: "ws-1",
		WorkflowID:  "wf-1",
		Title:       "Root task",
	})
	root := rootResult.Task
	require.NoError(t, err)
	childResult, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID: "ws-1",
		WorkflowID:  "wf-1",
		ParentID:    root.ID,
		Title:       "Subtask",
	})
	child := childResult.Task
	require.NoError(t, err)

	log := testLogger(t)
	h := &Handlers{taskSvc: svc, logger: log.WithFields()}

	_, err = h.resolveTaskRepositories(ctx, child.ID, "", nil)
	require.Error(t, err)
	assert.True(t, errors.Is(err, service.ErrSubtaskDepthExceeded), "expected ErrSubtaskDepthExceeded, got: %v", err)
}

func TestResolveTaskRepositories_OfficeSubtaskParent_Allowed(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()

	// Seed office workspace (office workflow stamps IsFromOffice = true)
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-office", Name: "Office"}))
	_, err := repo.EnsureOfficeWorkflow(ctx, "ws-office")
	require.NoError(t, err)

	rootResult, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID:  "ws-office",
		Title:        "Root office task",
		ProjectID:    "proj-1",
		Repositories: []service.TaskRepositoryInput{},
	})
	root := rootResult.Task
	require.NoError(t, err)
	childResult, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID:  "ws-office",
		ParentID:     root.ID,
		Title:        "Office subtask",
		ProjectID:    "proj-1",
		Repositories: []service.TaskRepositoryInput{},
	})
	child := childResult.Task
	require.NoError(t, err)

	log := testLogger(t)
	h := &Handlers{taskSvc: svc, logger: log.WithFields()}

	result, err := h.resolveTaskRepositories(ctx, child.ID, "", nil)
	require.NoError(t, err)
	assert.Equal(t, "ws-office", result.WorkspaceID)
	assert.Equal(t, root.WorkflowID, result.WorkflowID)
}

func TestResolveTaskRepositories_ExplicitRepos_InheritsSourceWorkspace(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()

	// Seed workspace and source task to inherit from.
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-1", Name: "Test"}))
	require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf-1", WorkspaceID: "ws-1", Name: "Board"}))
	_, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID: "ws-1",
		WorkflowID:  "wf-1",
		Title:       "Source task",
	})
	require.NoError(t, err)
	tasks, err := svc.ListTasks(ctx, "wf-1")
	require.NoError(t, err)
	require.Len(t, tasks, 1)
	sourceTaskID := tasks[0].ID

	log := testLogger(t)
	h := &Handlers{taskSvc: svc, logger: log.WithFields()}

	explicit := []mcpRepositoryInput{
		{GitHubURL: "https://github.com/acme/widgets", BaseBranch: "main"},
	}
	result, err := h.resolveTaskRepositories(ctx, "", sourceTaskID, explicit)
	require.NoError(t, err)
	require.Len(t, result.Repos, 1)
	assert.Equal(t, "https://github.com/acme/widgets", result.Repos[0].GitHubURL)
	assert.Equal(t, "ws-1", result.WorkspaceID, "should inherit source task workspace even with explicit repos")
}

func TestResolveTaskRepositories_SourceTask_InheritsWorkspace(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()

	// Seed workspace, workflow, and source task
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-1", Name: "Test"}))
	require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf-1", WorkspaceID: "ws-1", Name: "Board"}))
	_, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID: "ws-1",
		WorkflowID:  "wf-1",
		Title:       "Source task",
	})
	require.NoError(t, err)
	tasks, err := svc.ListTasks(ctx, "wf-1")
	require.NoError(t, err)
	require.Len(t, tasks, 1)
	sourceTaskID := tasks[0].ID

	log := testLogger(t)
	h := &Handlers{taskSvc: svc, logger: log.WithFields()}

	result, err := h.resolveTaskRepositories(ctx, "", sourceTaskID, nil)
	require.NoError(t, err)
	assert.Equal(t, "ws-1", result.WorkspaceID, "should inherit workspace from source task")
	assert.Empty(t, result.WorkflowID, "should NOT inherit workflow from source task")
}

func TestHandleCreateTask_AutoResolvesWorkspaceAndWorkflow(t *testing.T) {
	svc, _ := newTestTaskService(t)
	ctx := context.Background()

	// The DB is seeded with a default workspace and workflow by repository.Provide.
	// Verify exactly 1 of each exists so auto-resolve works.
	workspaces, wsErr := svc.ListWorkspaces(ctx)
	require.NoError(t, wsErr)
	require.Len(t, workspaces, 1, "should have exactly 1 default workspace")

	workflows, wfErr := svc.ListWorkflows(ctx, workspaces[0].ID, false)
	require.NoError(t, wfErr)
	require.Len(t, workflows, 1, "should have exactly 1 default workflow")

	log := testLogger(t)
	h := &Handlers{taskSvc: svc, logger: log.WithFields()}
	// No workspace_id or workflow_id provided — should auto-resolve from defaults
	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"title":            "Auto-resolved task",
		"agent_profile_id": "profile-1",
		"start_agent":      false,
	})

	resp, err := h.handleCreateTask(mcpTestExternalContext(ctx), msg)
	require.NoError(t, err)
	require.NotNil(t, resp)
	if resp.Type == ws.MessageTypeError {
		t.Logf("error payload: %s", string(resp.Payload))
	}
	assert.Equal(t, ws.MessageTypeResponse, resp.Type, "should succeed with auto-resolved workspace and workflow")
}

// TestCreateTask_GitHubURLOnly_LeavesDefaultBranchEmpty pins the upstream
// contract that produced the production "base branch does not exist" failure
// for task 01b82e73. When an MCP caller passes only a github_url (no
// default_branch, no base_branch), the resulting Repository row has an empty
// default_branch and the TaskRepository row has an empty base_branch — the
// service layer never probes the upstream remote.
//
// This test documents that contract so any future change there (e.g. the
// service learns to probe the remote up front) is an intentional decision,
// and so the executor-side backfill that compensates for this isn't
// accidentally treated as redundant.
func TestCreateTask_GitHubURLOnly_LeavesDefaultBranchEmpty(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()

	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-1", Name: "Test"}))
	require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf-1", WorkspaceID: "ws-1", Name: "Board"}))

	taskResult, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID: "ws-1",
		WorkflowID:  "wf-1",
		Title:       "subtask via bare github url",
		Repositories: []service.TaskRepositoryInput{
			{GitHubURL: "https://github.com/acme/never-seen"},
		},
	})
	task := taskResult.Task
	require.NoError(t, err)
	require.Len(t, task.Repositories, 1)
	assert.Empty(t, task.Repositories[0].BaseBranch,
		"task_repositories.base_branch should be empty when caller passes neither base_branch nor default_branch — executor backfill compensates downstream")

	createdRepo, err := svc.GetRepository(ctx, task.Repositories[0].RepositoryID)
	require.NoError(t, err)
	require.NotNil(t, createdRepo)
	assert.Empty(t, createdRepo.DefaultBranch,
		"repositories.default_branch should be empty: FindOrCreateRepository does not probe the remote — the executor backfills it after clone")
	assert.Equal(t, "acme", createdRepo.ProviderOwner)
	assert.Equal(t, "never-seen", createdRepo.ProviderName)
}

func TestHandleCreateTask_AutoResolveFailsWithMultipleWorkflows(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()

	// The DB already has 1 default workspace + 1 default workflow.
	// Add a second workflow to make auto-resolution ambiguous.
	workspaces, err := svc.ListWorkspaces(ctx)
	require.NoError(t, err)
	require.Len(t, workspaces, 1)
	require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf-extra", WorkspaceID: workspaces[0].ID, Name: "Extra Board"}))

	log := testLogger(t)
	h := &Handlers{taskSvc: svc, logger: log.WithFields()}
	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"title":       "Task",
		"start_agent": false,
	})

	resp, err := h.handleCreateTask(mcpTestExternalContext(ctx), msg)
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeValidation)
}

func TestHandleCreateTask_NewFields_Unmarshalled(t *testing.T) {
	// Verify that extra fields are tolerated by JSON decoding. Office-only
	// assignee_agent_profile_id is covered by
	// TestHandleCreateTask_RejectsAssigneeAgentProfileID.
	h := &Handlers{}
	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"title":            "My task",
		"workspace_id":     "ws-1",
		"workflow_id":      "wf-1",
		"execution_policy": `{"stages":[]}`,
	})

	// taskSvc is nil, so use a payload that fails the trusted-caller admission
	// after JSON decoding. This exercises the request struct fields without
	// reaching task creation.
	msgMissingWs := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"title":            "My task",
		"execution_policy": `{"stages":[]}`,
	})

	resp, err := h.handleCreateTask(context.Background(), msgMissingWs)
	require.NoError(t, err)
	// The payload parsed before the trusted-caller admission rejection.
	assertWSError(t, resp, ws.ErrorCodeUnauthorized)
	_ = msg // payload with all fields — tested implicitly through struct definition
}

func TestHandleCreateTask_BlockedBy_Accepted(t *testing.T) {
	h := &Handlers{}
	msg := makeWSMessage(t, ws.ActionMCPCreateTask, map[string]interface{}{
		"title":      "Blocked task",
		"blocked_by": []string{"task-1", "task-2"},
	})

	resp, err := h.handleCreateTask(context.Background(), msg)
	require.NoError(t, err)
	// The trusted-caller admission rejects before blocked_by is resolved.
	assertWSError(t, resp, ws.ErrorCodeUnauthorized)
}

func TestHandleClarificationTimeout_DetachesMessages(t *testing.T) {
	svc, repo, eventBus := newTestTaskServiceWithEventBus(t)
	ctx := context.Background()

	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-1", Name: "Test"}))
	require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf-1", WorkspaceID: "ws-1", Name: "Board"}))
	taskResult, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID: "ws-1",
		WorkflowID:  "wf-1",
		Title:       "Task",
	})
	task := taskResult.Task
	require.NoError(t, err)

	sess := &models.TaskSession{
		ID:        "sess-1",
		TaskID:    task.ID,
		IsPrimary: true,
		State:     models.TaskSessionStateRunning,
	}
	require.NoError(t, repo.CreateTaskSession(ctx, sess))
	turn := &models.Turn{ID: "turn-1", TaskSessionID: sess.ID, TaskID: task.ID}
	require.NoError(t, repo.CreateTurn(ctx, turn))

	store := clarification.NewStore(time.Minute)
	canceller := clarification.NewCanceller(store, repo, svc, testLogger(t))

	pendingID := "test-pending-id"
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{
		TaskSessionID: sess.ID,
		TaskID:        task.ID,
		TurnID:        turn.ID,
		AuthorType:    "agent",
		Type:          "clarification_request",
		Content:       "Q?",
		Metadata: map[string]interface{}{
			"pending_id":  pendingID,
			"question_id": "q1",
			"status":      "pending",
		},
	}))
	var messageUpdated *bus.Event
	subscription, err := eventBus.Subscribe(events.MessageUpdated, func(_ context.Context, event *bus.Event) error {
		messageUpdated = event
		return nil
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = subscription.Unsubscribe() })

	// Drain the in-memory store so the handler must fall back to DB-driven cleanup
	store.CancelSession(sess.ID)

	h := NewHandlers(svc, nil, store, canceller, nil, repo, repo, eventBus, nil, nil, nil, nil, testLogger(t))
	msg := makeWSMessage(t, ws.ActionMCPClarificationTimeout, map[string]interface{}{"session_id": sess.ID})
	resp, err := h.handleClarificationTimeout(ctx, msg)
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, resp.Type)

	msgs, err := repo.FindActiveClarificationMessagesBySessionID(ctx, sess.ID)
	require.NoError(t, err)
	require.Len(t, msgs, 1, "clarification should stay pending for deferred answer")
	require.Equal(t, true, msgs[0].Metadata["agent_disconnected"])
	require.NotNil(t, messageUpdated)
	eventData, ok := messageUpdated.Data.(map[string]interface{})
	require.True(t, ok)
	require.Equal(t, string(models.TaskPendingActionClarification), eventData["pending_action"])
	require.IsType(t, models.PendingActionRevision{}, eventData["pending_action_revision"])

	messageUpdated = nil
	expired, err := canceller.ExpireSessionAndNotify(ctx, sess.ID)
	require.NoError(t, err)
	require.Equal(t, 1, expired)
	require.NotNil(t, messageUpdated)
	eventData, ok = messageUpdated.Data.(map[string]interface{})
	require.True(t, ok)
	require.Contains(t, eventData, "pending_action")
	require.Nil(t, eventData["pending_action"])
	require.IsType(t, models.PendingActionRevision{}, eventData["pending_action_revision"])
}

func TestHandleClarificationTimeout_WithoutCanceller_ReturnsError(t *testing.T) {
	h := &Handlers{sessionCanceller: nil, logger: testLogger(t).WithFields()}
	msg := makeWSMessage(t, ws.ActionMCPClarificationTimeout, map[string]interface{}{"session_id": "s1"})
	resp, err := h.handleClarificationTimeout(context.Background(), msg)
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeInternalError)
}

func TestHandleAskUserQuestion_Dedup_CreatesOnePendingBundle(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()

	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-1", Name: "Test"}))
	require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf-1", WorkspaceID: "ws-1", Name: "Board"}))
	taskResult, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID: "ws-1",
		WorkflowID:  "wf-1",
		Title:       "Task",
	})
	task := taskResult.Task
	require.NoError(t, err)

	sess := &models.TaskSession{
		ID:        "sess-dedup",
		TaskID:    task.ID,
		IsPrimary: true,
		State:     models.TaskSessionStateRunning,
	}
	require.NoError(t, repo.CreateTaskSession(ctx, sess))

	store := clarification.NewStore(time.Minute)
	log := testLogger(t)
	h := NewHandlers(svc, nil, store, nil, nil, repo, repo, nil, nil, nil, nil, nil, log)

	payload := map[string]interface{}{
		"session_id": sess.ID,
		"task_id":    task.ID,
		"retry_key":  "conn-dedup/int64:1",
		"questions": []map[string]interface{}{
			{"prompt": "What colour?", "options": []map[string]interface{}{
				{"label": "Red", "description": "R"},
				{"label": "Blue", "description": "B"},
			}},
		},
	}

	// Fire two identical requests concurrently. Because handleAskUserQuestion
	// blocks, we run them in goroutines and cancel the session after a short
	// delay so both return.
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			msg := makeWSMessage(t, ws.ActionMCPAskUserQuestion, payload)
			if _, err := h.handleAskUserQuestion(ctx, msg); err != nil {
				t.Errorf("handleAskUserQuestion returned unexpected error: %v", err)
			}
		}()
	}

	// Wait until the single deduped pending bundle is visible in the store
	// (confirming both goroutines have passed the CreateRequest gate).
	require.Eventually(t, func() bool {
		return len(store.ListPending()) == 1
	}, time.Second, 5*time.Millisecond)
	questions := []clarification.Question{{
		ID: "q1", Prompt: "What colour?", Options: []clarification.Option{
			{ID: "q1_opt1", Label: "Red", Description: "R"},
			{ID: "q1_opt2", Label: "Blue", Description: "B"},
		},
	}}
	if got, want := store.ListPending()[0].PendingID, clarification.PendingIDForRequest(sess.ID, "conn-dedup/int64:1", questions, ""); got != want {
		t.Fatalf("pending ID = %q, want transport retry identity %q", got, want)
	}
	store.CancelSession(sess.ID)
	wg.Wait()

	// After dedup there should be exactly one pending entry even though two
	// handlers were invoked.
	pending := store.ListPending()
	require.Len(t, pending, 0) // cancelled
	// The actual dedup invariant is verified at the Store level; this test
	// ensures the handler path does not panic or leak with concurrent calls.
}

func TestHandleCreateTask_UnicodeRemoteContribution(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	workspaces, err := svc.ListWorkspaces(ctx)
	require.NoError(t, err)
	workflows, err := svc.ListWorkflows(ctx, workspaces[0].ID, false)
	require.NoError(t, err)
	resolution := testRemoteContributionResolution()
	resolution.Binding.Provider = models.RemoteContributionProviderGitLab
	resolution.Binding.Kind = models.RemoteContributionKindMergeRequest
	resolution.Binding.CanonicalURL = "https://gitlab.example.com/acme/widget/-/merge_requests/7"
	resolution.Binding.HeadBranch = "feature/로그인"
	resolution.Binding.BaseBranch = "release/हिन्दी"
	resolution.Binding.SourceRepository.Host = "gitlab.example.com"
	resolution.Binding.SourceRepository.RemoteURL = "https://gitlab.example.com/contributor/widget.git"
	resolution.TargetProvider = models.RemoteContributionProviderGitLab
	resolution.TargetHost = "https://gitlab.example.com"
	resolution.TargetRemoteURL = "https://gitlab.example.com/acme/widget.git"
	remote := &recordingRemoteContributionService{resolution: resolution, resolveErr: errors.New("unsafe refs")}
	h := NewHandlers(svc, nil, nil, nil, nil, repo, repo, nil, nil, nil, nil, nil, testLogger(t))
	h.SetRemoteContributionService(remote)
	request := map[string]interface{}{"workspace_id": workspaces[0].ID, "workflow_id": workflows[0].ID, "title": "Remote contribution", "agent_profile_id": "profile-remote", "start_agent": false, "repositories": []map[string]interface{}{{"github_url": resolution.Binding.CanonicalURL}}}
	before, err := svc.ListTasks(ctx, workflows[0].ID)
	require.NoError(t, err)
	resp, err := h.handleCreateTask(mcpTestExternalContext(ctx), makeWSMessage(t, ws.ActionMCPCreateTask, request))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeError, resp.Type)
	after, err := svc.ListTasks(ctx, workflows[0].ID)
	require.NoError(t, err)
	require.Len(t, after, len(before))
	require.Empty(t, remote.taskID)
	remote.resolveErr = nil
	resp, err = h.handleCreateTask(mcpTestExternalContext(ctx), makeWSMessage(t, ws.ActionMCPCreateTask, request))
	require.NoError(t, err)
	require.NotEqual(t, ws.MessageTypeError, resp.Type, string(resp.Payload))
	after, err = svc.ListTasks(ctx, workflows[0].ID)
	require.NoError(t, err)
	require.Len(t, after, len(before)+1)
	repos, err := repo.ListTaskRepositories(ctx, remote.taskID)
	require.NoError(t, err)
	require.Len(t, repos, 1)
	binding, found, err := models.LoadRemoteContribution(repos[0].Metadata)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, resolution.Binding.HeadBranch, binding.HeadBranch)
	require.Equal(t, resolution.Binding.BaseBranch, binding.BaseBranch)
	require.Equal(t, resolution.Binding.HeadSHA, binding.HeadSHA)
}
