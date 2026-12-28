package handlers

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/task/service"
	workflowcontroller "github.com/kandev/kandev/internal/workflow/controller"
	workflowmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowrepo "github.com/kandev/kandev/internal/workflow/repository"
	workflowservice "github.com/kandev/kandev/internal/workflow/service"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type externalManagementWorkflowFixture struct {
	resources    *ExternalManagementResources
	taskRepo     *sqliterepo.Repository
	workflowRepo *workflowrepo.Repository
}

type externalManagementWorkflowProvider struct {
	tasks *service.Service
}

func (p externalManagementWorkflowProvider) ListWorkflows(
	ctx context.Context, workspaceID string, includeHidden bool,
) ([]*models.Workflow, error) {
	return p.tasks.ListWorkflows(ctx, workspaceID, includeHidden)
}

func (p externalManagementWorkflowProvider) GetWorkflow(ctx context.Context, id string) (*models.Workflow, error) {
	return p.tasks.GetWorkflow(ctx, id)
}

func (p externalManagementWorkflowProvider) CreateWorkflow(
	ctx context.Context, workspaceID, name, description string,
) (*models.Workflow, error) {
	return p.tasks.CreateWorkflow(ctx, &service.CreateWorkflowRequest{
		WorkspaceID: workspaceID, Name: name, Description: description,
	})
}

func (p externalManagementWorkflowProvider) UpdateWorkflow(ctx context.Context, workflow *models.Workflow) error {
	_, err := p.tasks.UpdateWorkflow(ctx, workflow.ID, &service.UpdateWorkflowRequest{
		Name: &workflow.Name, Description: &workflow.Description, Prompt: &workflow.Prompt,
		AgentProfileID: &workflow.AgentProfileID, AutoApproveForkCI: &workflow.AutoApproveForkCI,
	})
	return err
}

func newExternalManagementWorkflowFixture(t *testing.T) *externalManagementWorkflowFixture {
	t.Helper()
	db, _ := workflowHandlerTemplate.Open(t)
	taskRepo := sqliterepo.NewWithInitializedDB(db, db, nil)
	workflowRepo, err := workflowrepo.NewWithDB(db, db, nil)
	require.NoError(t, err)
	log := newTestLogger(t)
	events := bus.NewMemoryEventBus(log)
	t.Cleanup(events.Close)
	taskSvc := service.NewService(service.Repos{
		Workspaces: taskRepo, Tasks: taskRepo, TaskRepos: taskRepo, Workflows: taskRepo, Messages: taskRepo,
		Turns: taskRepo, Sessions: taskRepo, GitSnapshots: taskRepo, RepoEntities: taskRepo, RepositorySets: taskRepo,
		BranchPolicies: taskRepo, RepositoryCleanup: taskRepo, Executors: taskRepo, Environments: taskRepo,
		TaskEnvironments: taskRepo, Reviews: taskRepo, ResourceCleanups: taskRepo, Usage: taskRepo, BackgroundWork: taskRepo,
	}, events, log, service.RepositoryDiscoveryConfig{})
	workflowSvc := workflowservice.NewService(workflowRepo, log)
	t.Cleanup(func() { require.NoError(t, workflowSvc.Close()) })
	workflowSvc.SetWorkflowAccessChecker(taskSvc.AuthorizeWorkflowAccess)
	workflowSvc.SetWorkflowAuthorizationRequiredChecker(taskSvc.WorkflowAuthorizationRequired)
	workflowSvc.SetWorkflowMutationReadOnlyChecker(taskSvc.WorkflowMutationReadOnly)
	workflowSvc.SetWorkspaceMutationReadOnlyChecker(taskSvc.WorkspaceWorkflowMutationReadOnly)
	workflowSvc.SetExecutorMutationChecker(taskSvc.AuthorizeWorkflowExecutorMutation)
	workflowSvc.SetWorkspaceAccessChecker(taskSvc.AuthorizeWorkspaceAccess)
	workflowSvc.SetTaskAccessChecker(taskSvc.AuthorizeTaskAccess)
	workflowSvc.SetWorkflowProvider(externalManagementWorkflowProvider{tasks: taskSvc})
	workflowSvc.SetWorkspaceProvider(taskSvc)
	ctx := context.Background()
	for _, workspace := range []*models.Workspace{
		{ID: "ws-owned", Name: "Owned", OwnerID: "user-a"},
		{ID: "ws-viewer", Name: "Viewer", OwnerID: "user-b"},
	} {
		require.NoError(t, taskRepo.CreateWorkspace(ctx, workspace))
	}
	require.NoError(t, taskRepo.UpsertWorkspaceMember(ctx, &models.WorkspaceMember{
		WorkspaceID: "ws-viewer", UserID: "user-a", Role: "viewer", AddedBy: "user-b",
	}))
	for _, workflow := range []*models.Workflow{
		{ID: "wf-owned", WorkspaceID: "ws-owned", Name: "Owned flow"},
		{ID: "wf-viewer", WorkspaceID: "ws-viewer", Name: "Viewer flow"},
	} {
		require.NoError(t, taskRepo.CreateWorkflow(ctx, workflow))
	}
	require.NoError(t, taskRepo.CreateTask(ctx, &models.Task{
		ID: "task-viewer", WorkspaceID: "ws-viewer", WorkflowID: "wf-viewer",
		Title: "Out of scope reference", State: v1.TaskStateCreated, Priority: "medium",
	}))
	return &externalManagementWorkflowFixture{
		resources:    NewExternalManagementResources(taskSvc, workflowcontroller.NewController(workflowSvc)),
		taskRepo:     taskRepo,
		workflowRepo: workflowRepo,
	}
}

func externalWorkspaceManagementBinding(workspaceID string, grants ...string) authn.ExternalAgentBinding {
	return authn.ExternalAgentBinding{
		WorkspaceMode:    authn.ExternalAgentWorkspaceModeSelected,
		WorkspaceIDs:     []string{workspaceID},
		Access:           "manage",
		ManagementGrants: grants,
	}
}

func TestExternalManagementWorkflowStepsUseNativeAdmissionAndOptIns(t *testing.T) {
	fixture := newExternalManagementWorkflowFixture(t)
	ctx := externalManagementContext()
	binding := externalWorkspaceManagementBinding("ws-owned", "workspaces")

	plain, err := fixture.resources.CreateWorkflowStep(ctx, binding, "ws-owned", "wf-owned", workflowcontroller.CreateStepRequest{
		Name: "Plan", Color: "blue",
	})
	require.NoError(t, err)
	require.NotEmpty(t, plain.Step.ID)
	require.Equal(t, "wf-owned", plain.Step.WorkflowID)
	_, err = fixture.resources.CreateWorkflowStep(ctx, binding, "ws-owned", "wf-owned", workflowcontroller.CreateStepRequest{
		Name: "Manual movement", Color: "blue", AllowManualMove: true,
	})
	require.ErrorIs(t, err, ErrExternalManagementForbidden)

	prompt := "Use the approved execution policy."
	_, err = fixture.resources.UpdateWorkflowStep(ctx, binding, "ws-owned", "wf-owned", plain.Step.ID, workflowcontroller.UpdateStepRequest{
		Prompt: &prompt,
	})
	require.ErrorIs(t, err, ErrExternalManagementForbidden)
	stored, err := fixture.resources.GetWorkflowStep(ctx, binding, "ws-owned", "wf-owned", plain.Step.ID)
	require.NoError(t, err)
	require.Empty(t, stored.Step.Prompt)

	binding.ManagementGrants = []string{"workspaces", "configure_execution"}
	updated, err := fixture.resources.UpdateWorkflowStep(ctx, binding, "ws-owned", "wf-owned", plain.Step.ID, workflowcontroller.UpdateStepRequest{
		ID:     "forged-step-id",
		Prompt: &prompt,
	})
	require.NoError(t, err)
	require.Equal(t, plain.Step.ID, updated.Step.ID, "the route step ID must override a body ID")
	require.Equal(t, prompt, updated.Step.Prompt)
	err = fixture.resources.DeleteWorkflowStep(ctx, binding, "ws-owned", "wf-owned", plain.Step.ID)
	require.ErrorIs(t, err, ErrExternalManagementForbidden)
	binding.ManagementGrants = []string{"workspaces", "configure_execution", "delete"}
	err = fixture.resources.DeleteWorkflowStep(ctx, binding, "ws-owned", "wf-owned", plain.Step.ID)
	require.NoError(t, err)
	_, err = fixture.resources.GetWorkflowStep(ctx, binding, "ws-owned", "wf-owned", plain.Step.ID)
	require.Error(t, err)
}

// @covers AC-TASKS-WORKFLOW-STEP-ORDERING-002.1
func TestExternalManagementWorkflowStepAppendsAfterPositionGap(t *testing.T) {
	fixture := newExternalManagementWorkflowFixture(t)
	ctx := externalManagementContext()
	binding := externalWorkspaceManagementBinding("ws-owned", "workspaces")
	require.NoError(t, fixture.workflowRepo.CreateStep(ctx, &workflowmodels.WorkflowStep{
		ID: "after-gap", WorkflowID: "wf-owned", Name: "After gap", Position: 7,
	}))

	created, err := fixture.resources.CreateWorkflowStep(ctx, binding, "ws-owned", "wf-owned", workflowcontroller.CreateStepRequest{
		Name: "Last", Color: "blue",
	})
	require.NoError(t, err)
	require.Equal(t, 8, created.Step.Position)
}

func TestExternalManagementWorkflowStepWritesCheckNativeScopeReachAndStoredOwnership(t *testing.T) {
	fixture := newExternalManagementWorkflowFixture(t)
	ctx := externalManagementContext()
	owned := externalWorkspaceManagementBinding("ws-owned", "workspaces", "configure_execution")

	_, err := fixture.resources.CreateWorkflowStep(ctx, owned, "ws-owned", "wf-viewer", workflowcontroller.CreateStepRequest{
		Name: "Wrong path", Color: "gray",
	})
	require.ErrorIs(t, err, repoerrors.ErrWorkspaceNotFound)

	viewer := externalWorkspaceManagementBinding("ws-viewer", "workspaces", "configure_execution")
	_, err = fixture.resources.CreateWorkflowStep(ctx, viewer, "ws-viewer", "wf-viewer", workflowcontroller.CreateStepRequest{
		Name: "No management scope", Color: "gray",
	})
	require.Error(t, err)
	require.True(t, service.IsForbidden(err))
	steps, err := fixture.resources.ListWorkflowSteps(ctx, viewer, "ws-viewer", "wf-viewer")
	require.NoError(t, err)
	require.Empty(t, steps.Steps)
}

func TestExternalManagementWorkflowStepRejectsQueueRunOutsideTokenReach(t *testing.T) {
	fixture := newExternalManagementWorkflowFixture(t)
	ctx := externalManagementContext()
	binding := externalWorkspaceManagementBinding("ws-owned", "workspaces", "configure_execution")
	events := &workflowmodels.StepEvents{
		OnEnter: []workflowmodels.OnEnterAction{{
			Type: workflowmodels.OnEnterQueueRun,
			Config: map[string]interface{}{
				"task_id": "task-viewer",
			},
		}},
	}
	_, err := fixture.resources.CreateWorkflowStep(ctx, binding, "ws-owned", "wf-owned", workflowcontroller.CreateStepRequest{
		Name: "Out of scope queue", Color: "gray", Events: events,
	})
	require.ErrorIs(t, err, repoerrors.ErrTaskNotFound)
	steps, err := fixture.resources.ListWorkflowSteps(ctx, binding, "ws-owned", "wf-owned")
	require.NoError(t, err)
	require.Empty(t, steps.Steps)
}

func TestExternalManagementWorkflowStepReadsOmitStaleTaskTargets(t *testing.T) {
	fixture := newExternalManagementWorkflowFixture(t)
	ctx := externalManagementContext()
	binding := externalWorkspaceManagementBinding("ws-owned", "workspaces", "configure_execution")
	safe := workflowmodels.GenericAction{
		Type:   workflowmodels.GenericActionQueueRun,
		Config: map[string]any{"task_id": workflowmodels.QueueRunTaskIDThis},
	}
	stored := workflowmodels.StepEvents{
		OnEnter: []workflowmodels.OnEnterAction{{
			Type: workflowmodels.OnEnterQueueRun, Config: map[string]any{"task_id": "task-viewer"},
		}},
		OnComment: []workflowmodels.GenericAction{
			safe,
			{Type: workflowmodels.GenericActionQueueRun, Config: map[string]any{"task_id": "deleted-task"}},
		},
	}
	const stepID = "with-event-targets"
	require.NoError(t, fixture.workflowRepo.CreateStep(ctx, &workflowmodels.WorkflowStep{
		ID: stepID, WorkflowID: "wf-owned", Name: "Stored references", Color: "gray", Events: stored,
	}))

	want := workflowmodels.StepEvents{OnComment: []workflowmodels.GenericAction{safe}}
	steps, err := fixture.resources.ListWorkflowSteps(ctx, binding, "ws-owned", "wf-owned")
	require.NoError(t, err)
	require.Len(t, steps.Steps, 1)
	require.Empty(t, steps.Steps[0].Events.OnEnter)
	require.Equal(t, want.OnComment, steps.Steps[0].Events.OnComment)
	step, err := fixture.resources.GetWorkflowStep(ctx, binding, "ws-owned", "wf-owned", stepID)
	require.NoError(t, err)
	require.Empty(t, step.Step.Events.OnEnter)
	require.Equal(t, want.OnComment, step.Step.Events.OnComment)
	persisted, err := fixture.workflowRepo.GetStep(ctx, stepID)
	require.NoError(t, err)
	require.Equal(t, stored, persisted.Events)

	_, err = fixture.resources.UpdateWorkflowStep(ctx, binding, "ws-owned", "wf-owned", stepID,
		workflowcontroller.UpdateStepRequest{Events: &stored})
	require.ErrorIs(t, err, repoerrors.ErrTaskNotFound)
	_, err = fixture.resources.UpdateWorkflowStep(ctx, binding, "ws-owned", "wf-owned", stepID,
		workflowcontroller.UpdateStepRequest{Events: &want})
	require.ErrorIs(t, err, ErrExternalStepEventsUnavailable)
	after, err := fixture.workflowRepo.GetStep(ctx, stepID)
	require.NoError(t, err)
	require.Equal(t, stored, after.Events)
}

func TestExternalManagementWorkflowStepBindingRequiresRealIdentity(t *testing.T) {
	fixture := newExternalManagementWorkflowFixture(t)
	binding := externalWorkspaceManagementBinding("ws-owned", "workspaces")
	_, err := fixture.resources.GetWorkflow(context.Background(), binding, "ws-owned", "wf-owned")
	require.True(t, errors.Is(err, ErrExternalManagementUnauthorized))
}
