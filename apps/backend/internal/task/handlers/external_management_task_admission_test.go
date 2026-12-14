package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/events/bus"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	sqliterepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	"github.com/kdlbs/kandev/apps/backend/internal/task/service"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

type externalTaskAdmissionFixture struct {
	handler *TaskHandlers
	repo    *sqliterepo.Repository
}

func newExternalTaskAdmissionFixture(t *testing.T) *externalTaskAdmissionFixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, _ := workflowHandlerTemplate.Open(t)
	repo := sqliterepo.NewWithInitializedDB(db, db, nil)
	log := newTestLogger(t)
	events := bus.NewMemoryEventBus(log)
	t.Cleanup(events.Close)
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo, Workflows: repo, Messages: repo,
		Turns: repo, Sessions: repo, GitSnapshots: repo, RepoEntities: repo, RepositorySets: repo,
		BranchPolicies: repo, RepositoryCleanup: repo, Executors: repo, Environments: repo,
		TaskEnvironments: repo, Reviews: repo, ResourceCleanups: repo, Usage: repo, BackgroundWork: repo,
	}, events, log, service.RepositoryDiscoveryConfig{})
	handler := NewTaskHandlers(svc, nil, repo, nil, log)
	f := &externalTaskAdmissionFixture{handler: handler, repo: repo}
	f.seed(t)
	return f
}

func (f *externalTaskAdmissionFixture) seed(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	for _, workspace := range []*models.Workspace{
		{ID: "ws-owned", Name: "Owned", OwnerID: "user-a"},
		{ID: "ws-viewer", Name: "Viewer", OwnerID: "user-b"},
		{ID: "ws-other-owned", Name: "Other owned", OwnerID: "user-a"},
	} {
		require.NoError(t, f.repo.CreateWorkspace(ctx, workspace))
	}
	for _, workflow := range []*models.Workflow{
		{ID: "wf-owned", WorkspaceID: "ws-owned", Name: "Owned"},
		{ID: "wf-viewer", WorkspaceID: "ws-viewer", Name: "Viewer"},
		{ID: "wf-other-owned", WorkspaceID: "ws-other-owned", Name: "Other owned"},
	} {
		require.NoError(t, f.repo.CreateWorkflow(ctx, workflow))
	}
	for _, task := range []*models.Task{
		{ID: "task-owned", WorkspaceID: "ws-owned", WorkflowID: "wf-owned", Title: "Owned", State: v1.TaskStateCreated, Priority: "medium"},
		{ID: "task-viewer", WorkspaceID: "ws-viewer", WorkflowID: "wf-viewer", Title: "Viewer", State: v1.TaskStateCreated, Priority: "medium"},
		{ID: "task-other-owned", WorkspaceID: "ws-other-owned", WorkflowID: "wf-other-owned", Title: "Other owned", State: v1.TaskStateCreated, Priority: "medium"},
	} {
		require.NoError(t, f.repo.CreateTask(ctx, task))
	}
	require.NoError(t, f.repo.UpsertWorkspaceMember(ctx, &models.WorkspaceMember{
		WorkspaceID: "ws-viewer", UserID: "user-a", Role: "viewer", AddedBy: "user-b",
	}))
}

func externalTaskAdmissionBinding() authn.ExternalAgentBinding {
	return authn.ExternalAgentBinding{
		TokenID: "token-a", WorkspaceMode: "selected", WorkspaceIDs: []string{"ws-owned", "ws-viewer"},
		Access: "manage", ManagementGrants: []string{"tasks"},
	}
}

func externalTaskAdmissionContext(t *testing.T) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	identity := authn.Identity{UserID: "user-a", Role: authn.RoleMember}
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil).WithContext(authn.WithIdentity(context.Background(), identity))
	return c, recorder
}

// @covers AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-002.1 AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-002.2
func TestExternalTaskManagementAdmissionUsesReachCanonicalWorkspaceAndGrants(t *testing.T) {
	f := newExternalTaskAdmissionFixture(t)
	t.Run("task grant admits archive and restore", func(t *testing.T) {
		c, recorder := externalTaskAdmissionContext(t)
		if !f.handler.requireExternalTaskWorkspaceOperation(c, "task-owned", "ws-owned", externalTaskAdmissionBinding()) {
			t.Fatalf("task management denied: %s", recorder.Body.String())
		}
		require.Equal(t, http.StatusOK, recorder.Code)
	})

	t.Run("delete opt-in is required", func(t *testing.T) {
		c, recorder := externalTaskAdmissionContext(t)
		if f.handler.requireExternalTaskWorkspaceOperation(c, "task-owned", "ws-owned", externalTaskAdmissionBinding(), "delete") {
			t.Fatal("delete admitted without the delete grant")
		}
		require.Equal(t, http.StatusForbidden, recorder.Code)
	})

	t.Run("task ID must belong to route workspace", func(t *testing.T) {
		c, recorder := externalTaskAdmissionContext(t)
		if f.handler.requireExternalTaskWorkspaceOperation(c, "task-owned", "ws-viewer", externalTaskAdmissionBinding()) {
			t.Fatal("task admitted under a different workspace")
		}
		require.Equal(t, http.StatusNotFound, recorder.Code)
	})

	t.Run("token reach is checked before task mutation", func(t *testing.T) {
		c, recorder := externalTaskAdmissionContext(t)
		binding := externalTaskAdmissionBinding()
		binding.WorkspaceIDs = []string{"ws-viewer"}
		if f.handler.requireExternalTaskWorkspaceOperation(c, "task-owned", "ws-owned", binding) {
			t.Fatal("task admitted outside token reach")
		}
		require.Equal(t, http.StatusNotFound, recorder.Code)
	})

	t.Run("native workspace scope is still required", func(t *testing.T) {
		c, recorder := externalTaskAdmissionContext(t)
		if f.handler.requireExternalTaskWorkspaceOperation(c, "task-viewer", "ws-viewer", externalTaskAdmissionBinding()) {
			t.Fatal("viewer admitted to task mutation")
		}
		require.Equal(t, http.StatusForbidden, recorder.Code)
	})

	t.Run("transfer destination is independently authorized", func(t *testing.T) {
		c, recorder := externalTaskAdmissionContext(t)
		if !f.handler.requireExternalTaskDestination(c, "ws-owned", externalTaskAdmissionBinding()) {
			t.Fatalf("destination denied: %s", recorder.Body.String())
		}
		require.Equal(t, http.StatusOK, recorder.Code)
	})

	t.Run("destination outside token reach is hidden", func(t *testing.T) {
		c, recorder := externalTaskAdmissionContext(t)
		binding := externalTaskAdmissionBinding()
		binding.WorkspaceIDs = []string{"ws-owned"}
		if f.handler.requireExternalTaskDestination(c, "ws-viewer", binding) {
			t.Fatal("destination admitted outside token reach")
		}
		require.Equal(t, http.StatusNotFound, recorder.Code)
	})

	t.Run("destination requires tasks grant", func(t *testing.T) {
		c, recorder := externalTaskAdmissionContext(t)
		binding := externalTaskAdmissionBinding()
		binding.ManagementGrants = nil
		if f.handler.requireExternalTaskDestination(c, "ws-owned", binding) {
			t.Fatal("destination admitted without tasks grant")
		}
		require.Equal(t, http.StatusForbidden, recorder.Code)
	})
}

func TestExternalTaskDeleteTargetAuthorizerChecksReachGrantAndCanonicalWorkspace(t *testing.T) {
	f := newExternalTaskAdmissionFixture(t)
	c, _ := externalTaskAdmissionContext(t)
	ctx := c.Request.Context()
	binding := externalTaskAdmissionBinding()
	authorizeTarget := f.handler.externalTaskDeleteTargetAuthorizer("task-owned", "ws-owned", binding)
	if err := authorizeTarget(ctx, "task-owned"); !errors.Is(err, errExternalTaskManagementForbidden) {
		t.Fatalf("delete target without delete opt-in = %v, want forbidden", err)
	}

	binding.ManagementGrants = []string{"tasks", "delete"}
	authorizeTarget = f.handler.externalTaskDeleteTargetAuthorizer("task-owned", "ws-owned", binding)
	if err := authorizeTarget(ctx, "task-owned"); err != nil {
		t.Fatalf("authorized task delete target: %v", err)
	}
	if err := authorizeTarget(ctx, "task-other-owned"); !errors.Is(err, repoerrors.ErrTaskNotFound) {
		t.Fatalf("delete descendant from another workspace = %v, want hidden", err)
	}
	binding.WorkspaceIDs = append(binding.WorkspaceIDs, "ws-other-owned")
	authorizeTarget = f.handler.externalTaskDeleteTargetAuthorizer("task-owned", "ws-owned", binding)
	if err := authorizeTarget(ctx, "task-other-owned"); err != nil {
		t.Fatalf("selected lifecycle target workspace was denied: %v", err)
	}
	binding.WorkspaceIDs = []string{"ws-owned"}
	authorizeTarget = f.handler.externalTaskDeleteTargetAuthorizer("task-owned", "ws-owned", binding)
	if err := authorizeTarget(ctx, "task-owned"); err != nil {
		t.Fatalf("root path is no longer authorized after resetting selection: %v", err)
	}
	lifecycleTarget := f.handler.externalTaskLifecycleAuthorizer("task-owned", "ws-owned", binding)
	if err := lifecycleTarget(ctx, "task-other-owned", "ws-other-owned"); !errors.Is(err, repoerrors.ErrTaskNotFound) {
		t.Fatalf("unselected external lifecycle target = %v, want hidden", err)
	}
	binding.WorkspaceIDs = append(binding.WorkspaceIDs, "ws-other-owned")
	lifecycleTarget = f.handler.externalTaskLifecycleAuthorizer("task-owned", "ws-owned", binding)
	if err := lifecycleTarget(ctx, "task-other-owned", "ws-other-owned"); err != nil {
		t.Fatalf("selected external lifecycle target = %v, want authorized", err)
	}
}
