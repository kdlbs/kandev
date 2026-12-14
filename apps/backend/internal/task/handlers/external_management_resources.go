package handlers

import (
	"context"
	"errors"
	"fmt"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/store"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	eventtypes "github.com/kdlbs/kandev/apps/backend/internal/events"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	"github.com/kdlbs/kandev/apps/backend/internal/task/service"
	workflowcontroller "github.com/kdlbs/kandev/apps/backend/internal/workflow/controller"
	workflowmodels "github.com/kdlbs/kandev/apps/backend/internal/workflow/models"
	"github.com/kdlbs/kandev/apps/backend/internal/workflow/stepevents"
)

var (
	ErrExternalManagementForbidden    = errors.New("external management grant is required")
	ErrExternalManagementUnauthorized = errors.New("external management identity is required")
	ErrExternalManagementUnavailable  = errors.New("external management resource is unavailable")
	ErrExternalManagementInvalidInput = errors.New("external management input is invalid")
	ErrExternalStepEventsUnavailable  = errors.New("workflow step has unavailable event targets")
)

// ExternalManagementResources applies issued token grants and reach before
// delegating resource changes to the task service and workflow controller.
type ExternalManagementResources struct {
	tasks      *service.Service
	workflows  *workflowcontroller.Controller
	stepEvents *stepevents.Publisher
}

func NewExternalManagementResources(
	tasks *service.Service,
	workflows *workflowcontroller.Controller,
	eventBuses ...stepevents.Bus,
) *ExternalManagementResources {
	var eventBus stepevents.Bus
	if len(eventBuses) > 0 {
		eventBus = eventBuses[0]
	}
	return &ExternalManagementResources{
		tasks: tasks, workflows: workflows,
		stepEvents: stepevents.NewPublisher(eventBus, "external-agent-api", nil),
	}
}

func (r *ExternalManagementResources) requireIdentity(ctx context.Context) error {
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok || !identity.CanUseExternalAgentCredentials() {
		return ErrExternalManagementUnauthorized
	}
	if r == nil || r.tasks == nil {
		return ErrExternalManagementUnavailable
	}
	return nil
}

func (r *ExternalManagementResources) authorizeWorkspace(
	ctx context.Context,
	binding authn.ExternalAgentBinding,
	workspaceID string,
	optIns ...string,
) error {
	if err := r.requireIdentity(ctx); err != nil {
		return err
	}
	if workspaceID == "" || !binding.AllowsWorkspace(workspaceID) {
		return repoerrors.ErrWorkspaceNotFound
	}
	if !binding.AllowsManagement(store.ExternalAgentGrantWorkspaces, optIns...) {
		return ErrExternalManagementForbidden
	}
	return nil
}

func workspaceHasExecutionFields(req *service.UpdateWorkspaceRequest) bool {
	return req != nil && (req.DefaultExecutorID != nil || req.DefaultEnvironmentID != nil ||
		req.DefaultAgentProfileID != nil || req.DefaultConfigAgentProfileID != nil ||
		req.ACPIdleSuspensionEnabled != nil || req.ACPIdleTimeoutMinutes != nil)
}

func workflowHasExecutionFields(req *service.CreateWorkflowRequest) bool {
	return req != nil && (req.Prompt != "" || req.WorkflowTemplateID != nil && *req.WorkflowTemplateID != "")
}

func workflowUpdateHasExecutionFields(req *service.UpdateWorkflowRequest) bool {
	return req != nil && (req.Prompt != nil || req.AgentProfileID != nil || req.AutoApproveForkCI != nil)
}

func (r *ExternalManagementResources) GetWorkspace(
	ctx context.Context,
	binding authn.ExternalAgentBinding,
	workspaceID string,
) (*taskmodels.Workspace, error) {
	if err := r.authorizeWorkspace(ctx, binding, workspaceID); err != nil {
		return nil, err
	}
	return r.tasks.GetWorkspace(ctx, workspaceID)
}

func (r *ExternalManagementResources) CreateWorkspace(
	ctx context.Context,
	binding authn.ExternalAgentBinding,
	req *service.CreateWorkspaceRequest,
) (*taskmodels.Workspace, error) {
	if err := r.requireIdentity(ctx); err != nil {
		return nil, err
	}
	if !binding.AllowsManagement(store.ExternalAgentGrantWorkspaces) ||
		binding.WorkspaceMode != authn.ExternalAgentWorkspaceModeAllAccessible || len(binding.WorkspaceIDs) != 0 {
		return nil, ErrExternalManagementForbidden
	}
	if req == nil {
		return nil, ErrExternalManagementInvalidInput
	}
	if req.DefaultExecutorID != nil || req.DefaultEnvironmentID != nil ||
		req.DefaultAgentProfileID != nil || req.DefaultConfigAgentProfileID != nil {
		if !binding.AllowsManagement(store.ExternalAgentGrantWorkspaces, store.ExternalAgentGrantConfigureExecution) {
			return nil, ErrExternalManagementForbidden
		}
	}
	identity, _ := authn.IdentityFromContext(ctx)
	request := *req
	request.OwnerID = identity.UserID
	request.BootstrapKanbanWorkflow = true
	return r.tasks.CreateWorkspace(ctx, &request)
}

func (r *ExternalManagementResources) UpdateWorkspace(
	ctx context.Context,
	binding authn.ExternalAgentBinding,
	workspaceID string,
	req *service.UpdateWorkspaceRequest,
) (*taskmodels.Workspace, error) {
	if err := r.authorizeWorkspace(ctx, binding, workspaceID); err != nil {
		return nil, err
	}
	if req == nil {
		return nil, ErrExternalManagementInvalidInput
	}
	if workspaceHasExecutionFields(req) &&
		!binding.AllowsManagement(store.ExternalAgentGrantWorkspaces, store.ExternalAgentGrantConfigureExecution) {
		return nil, ErrExternalManagementForbidden
	}
	return r.tasks.UpdateWorkspace(ctx, workspaceID, req)
}

func (r *ExternalManagementResources) DeleteWorkspace(
	ctx context.Context,
	binding authn.ExternalAgentBinding,
	workspaceID string,
	confirmName string,
) error {
	if err := r.authorizeWorkspace(ctx, binding, workspaceID, store.ExternalAgentGrantDelete); err != nil {
		return err
	}
	if err := r.tasks.AuthorizeWorkspaceScope(ctx, workspaceID, authz.ScopeWorkspaceManage); err != nil {
		return err
	}
	return r.tasks.DeleteWorkspaceWithConfirmName(ctx, workspaceID, confirmName)
}

func (r *ExternalManagementResources) ListWorkflows(
	ctx context.Context,
	binding authn.ExternalAgentBinding,
	workspaceID string,
) ([]*taskmodels.Workflow, error) {
	if err := r.authorizeWorkspace(ctx, binding, workspaceID); err != nil {
		return nil, err
	}
	return r.tasks.ListWorkflows(ctx, workspaceID, false)
}

func (r *ExternalManagementResources) CreateWorkflow(
	ctx context.Context,
	binding authn.ExternalAgentBinding,
	workspaceID string,
	req *service.CreateWorkflowRequest,
) (*taskmodels.Workflow, error) {
	if err := r.authorizeWorkspace(ctx, binding, workspaceID); err != nil {
		return nil, err
	}
	if req == nil {
		return nil, ErrExternalManagementInvalidInput
	}
	if workflowHasExecutionFields(req) &&
		!binding.AllowsManagement(store.ExternalAgentGrantWorkspaces, store.ExternalAgentGrantConfigureExecution) {
		return nil, ErrExternalManagementForbidden
	}
	request := *req
	request.ID = ""
	request.WorkspaceID = workspaceID
	request.Hidden = false
	request.ExpectedWorkspaceUpdatedAt = nil
	return r.tasks.CreateWorkflow(ctx, &request)
}

func (r *ExternalManagementResources) workflowInWorkspace(
	ctx context.Context,
	binding authn.ExternalAgentBinding,
	workspaceID string,
	workflowID string,
) (*taskmodels.Workflow, error) {
	if err := r.authorizeWorkspace(ctx, binding, workspaceID); err != nil {
		return nil, err
	}
	if workflowID == "" {
		return nil, repoerrors.ErrWorkspaceNotFound
	}
	workflow, err := r.tasks.GetWorkflow(ctx, workflowID)
	if err != nil {
		return nil, err
	}
	if workflow == nil || workflow.WorkspaceID != workspaceID || !binding.AllowsWorkspace(workflow.WorkspaceID) {
		return nil, repoerrors.ErrWorkspaceNotFound
	}
	return workflow, nil
}

func (r *ExternalManagementResources) GetWorkflow(
	ctx context.Context,
	binding authn.ExternalAgentBinding,
	workspaceID string,
	workflowID string,
) (*taskmodels.Workflow, error) {
	return r.workflowInWorkspace(ctx, binding, workspaceID, workflowID)
}

func (r *ExternalManagementResources) UpdateWorkflow(
	ctx context.Context,
	binding authn.ExternalAgentBinding,
	workspaceID string,
	workflowID string,
	req *service.UpdateWorkflowRequest,
) (*taskmodels.Workflow, error) {
	if _, err := r.workflowInWorkspace(ctx, binding, workspaceID, workflowID); err != nil {
		return nil, err
	}
	if req == nil {
		return nil, ErrExternalManagementInvalidInput
	}
	if workflowUpdateHasExecutionFields(req) &&
		!binding.AllowsManagement(store.ExternalAgentGrantWorkspaces, store.ExternalAgentGrantConfigureExecution) {
		return nil, ErrExternalManagementForbidden
	}
	return r.tasks.UpdateWorkflow(ctx, workflowID, req)
}

func (r *ExternalManagementResources) DeleteWorkflow(
	ctx context.Context,
	binding authn.ExternalAgentBinding,
	workspaceID string,
	workflowID string,
) error {
	if err := r.authorizeWorkspace(ctx, binding, workspaceID, store.ExternalAgentGrantDelete); err != nil {
		return err
	}
	if _, err := r.workflowInWorkspace(ctx, binding, workspaceID, workflowID); err != nil {
		return err
	}
	return r.tasks.DeleteWorkflow(ctx, workflowID)
}

func (r *ExternalManagementResources) requireWorkflowController() error {
	if r == nil || r.workflows == nil {
		return ErrExternalManagementUnavailable
	}
	return nil
}

func (r *ExternalManagementResources) ListWorkflowSteps(
	ctx context.Context,
	binding authn.ExternalAgentBinding,
	workspaceID string,
	workflowID string,
) (*workflowcontroller.ListStepsResponse, error) {
	if err := r.requireWorkflowController(); err != nil {
		return nil, err
	}
	if _, err := r.workflowInWorkspace(ctx, binding, workspaceID, workflowID); err != nil {
		return nil, err
	}
	response, err := r.workflows.ListStepsByWorkflow(ctx, workflowcontroller.ListStepsRequest{WorkflowID: workflowID})
	if err != nil {
		return nil, err
	}
	if response == nil {
		return nil, ErrExternalManagementUnavailable
	}
	for i, step := range response.Steps {
		projected, err := r.projectWorkflowStep(ctx, binding, step)
		if err != nil {
			return nil, err
		}
		response.Steps[i] = projected
	}
	return response, nil
}

func (r *ExternalManagementResources) GetWorkflowStep(
	ctx context.Context,
	binding authn.ExternalAgentBinding,
	workspaceID string,
	workflowID string,
	stepID string,
) (*workflowcontroller.GetStepResponse, error) {
	response, err := r.workflowStep(ctx, binding, workspaceID, workflowID, stepID)
	if err != nil {
		return nil, err
	}
	response.Step, err = r.projectWorkflowStep(ctx, binding, response.Step)
	if err != nil {
		return nil, err
	}
	return response, nil
}

func (r *ExternalManagementResources) workflowStep(
	ctx context.Context,
	binding authn.ExternalAgentBinding,
	workspaceID string,
	workflowID string,
	stepID string,
) (*workflowcontroller.GetStepResponse, error) {
	if err := r.requireWorkflowController(); err != nil {
		return nil, err
	}
	if _, err := r.workflowInWorkspace(ctx, binding, workspaceID, workflowID); err != nil {
		return nil, err
	}
	response, err := r.workflows.GetStep(ctx, stepID)
	if err != nil {
		return nil, err
	}
	if response == nil || response.Step == nil || response.Step.WorkflowID != workflowID {
		return nil, repoerrors.ErrWorkspaceNotFound
	}
	return response, nil
}

func (r *ExternalManagementResources) authorizeWorkflowStepWrite(
	ctx context.Context,
	binding authn.ExternalAgentBinding,
	workspaceID string,
	workflowID string,
	optIns ...string,
) (*taskmodels.Workflow, error) {
	if !binding.AllowsManagement(store.ExternalAgentGrantWorkspaces, optIns...) {
		return nil, ErrExternalManagementForbidden
	}
	workflow, err := r.workflowInWorkspace(ctx, binding, workspaceID, workflowID)
	if err != nil {
		return nil, err
	}
	if err := r.tasks.AuthorizeWorkspaceScope(ctx, workflow.WorkspaceID, authz.ScopeWorkspaceConfigure); err != nil {
		return nil, err
	}
	return workflow, nil
}

func stepCreateHasExecutionFields(req workflowcontroller.CreateStepRequest) bool {
	return req.AllowManualMove || req.Prompt != "" || req.Events != nil || req.AgentProfileID != nil || req.IsStartStep != nil ||
		req.AutoAdvanceRequiresSignal != nil || req.CancelTriggersTurnComplete != nil || req.CompleteTaskOnEnter != nil ||
		req.ProfileSessionStartPolicy != nil || req.ProfileSessionEndPolicy != nil ||
		req.DisableUnclassifiedFallback != nil || req.SessionTarget.Set || req.WIPLimit != nil || req.PullFromStepID != nil
}

func stepUpdateHasExecutionFields(req workflowcontroller.UpdateStepRequest) bool {
	return anyExternalExecutionField(
		req.Position != nil, req.Prompt != nil, req.Events != nil, req.IsStartStep != nil,
		req.AllowManualMove != nil, req.AutoArchiveAfterHours != nil, req.AgentProfileID != nil,
		req.AutoAdvanceRequiresSignal != nil, req.CancelTriggersTurnComplete != nil,
		req.CompleteTaskOnEnter != nil, req.ProfileSessionStartPolicy != nil,
		req.ProfileSessionEndPolicy != nil, req.DisableUnclassifiedFallback != nil,
		req.SessionTarget.Set, req.WIPLimit != nil, req.PullFromStepID != nil,
	)
}

func anyExternalExecutionField(present ...bool) bool {
	for _, value := range present {
		if value {
			return true
		}
	}
	return false
}

func (r *ExternalManagementResources) authorizeStepTaskReferences(
	ctx context.Context,
	binding authn.ExternalAgentBinding,
	events workflowmodels.StepEvents,
) error {
	for _, taskID := range workflowmodels.CollectStepEventReferences(events).TaskIDs {
		if err := r.authorizeStepTaskReference(ctx, binding, taskID); err != nil {
			return err
		}
	}
	return nil
}

func (r *ExternalManagementResources) authorizeStepTaskReference(
	ctx context.Context,
	binding authn.ExternalAgentBinding,
	taskID string,
) error {
	task, err := r.tasks.GetTask(ctx, taskID)
	if err != nil {
		return err
	}
	if task == nil || !binding.AllowsWorkspace(task.WorkspaceID) {
		return repoerrors.ErrTaskNotFound
	}
	return nil
}

func (r *ExternalManagementResources) projectWorkflowStep(
	ctx context.Context,
	binding authn.ExternalAgentBinding,
	step *workflowmodels.WorkflowStep,
) (*workflowmodels.WorkflowStep, error) {
	if step == nil {
		return nil, nil
	}
	omit, err := r.unavailableStepTaskTargets(ctx, binding, step.Events)
	if err != nil {
		return nil, err
	}
	if len(omit) == 0 {
		return step, nil
	}
	projected := *step
	projected.Events = workflowmodels.OmitStepEventTaskTargets(step.Events, omit)
	return &projected, nil
}

func (r *ExternalManagementResources) unavailableStepTaskTargets(
	ctx context.Context,
	binding authn.ExternalAgentBinding,
	events workflowmodels.StepEvents,
) (map[string]struct{}, error) {
	var omit map[string]struct{}
	for _, taskID := range workflowmodels.CollectStepEventReferences(events).TaskIDs {
		err := r.authorizeStepTaskReference(ctx, binding, taskID)
		switch {
		case err == nil:
			continue
		case errors.Is(err, service.ErrWorkspaceAccessLookupUnavailable):
			return nil, err
		case errors.Is(err, repoerrors.ErrTaskNotFound), errors.Is(err, repoerrors.ErrWorkspaceNotFound), service.IsForbidden(err):
			if omit == nil {
				omit = make(map[string]struct{})
			}
			omit[taskID] = struct{}{}
		default:
			return nil, err
		}
	}
	return omit, nil
}

func (r *ExternalManagementResources) authorizeStepEventUpdate(
	ctx context.Context,
	binding authn.ExternalAgentBinding,
	stored workflowmodels.StepEvents,
	replacement *workflowmodels.StepEvents,
) error {
	if replacement != nil {
		if err := r.authorizeStepTaskReferences(ctx, binding, *replacement); err != nil {
			return err
		}
	}
	omit, err := r.unavailableStepTaskTargets(ctx, binding, stored)
	if err != nil {
		return err
	}
	if len(omit) > 0 {
		return ErrExternalStepEventsUnavailable
	}
	return nil
}

func (r *ExternalManagementResources) CreateWorkflowStep(
	ctx context.Context,
	binding authn.ExternalAgentBinding,
	workspaceID string,
	workflowID string,
	req workflowcontroller.CreateStepRequest,
) (*workflowcontroller.GetStepResponse, error) {
	if err := r.requireWorkflowController(); err != nil {
		return nil, err
	}
	stepOptIns := []string(nil)
	if stepCreateHasExecutionFields(req) {
		stepOptIns = append(stepOptIns, store.ExternalAgentGrantConfigureExecution)
	}
	if _, err := r.authorizeWorkflowStepWrite(ctx, binding, workspaceID, workflowID, stepOptIns...); err != nil {
		return nil, err
	}
	steps, err := r.workflows.ListStepsByWorkflow(ctx, workflowcontroller.ListStepsRequest{WorkflowID: workflowID})
	if err != nil {
		return nil, err
	}
	req.WorkflowID = workflowID
	req.Position = len(steps.Steps)
	if req.Events != nil {
		if err := r.authorizeStepTaskReferences(ctx, binding, *req.Events); err != nil {
			return nil, err
		}
	}
	response, err := r.workflows.CreateStep(ctx, req)
	if err != nil {
		return nil, err
	}
	r.stepEvents.PublishAll(ctx, eventtypes.WorkflowStepUpdated, response.DemotedStartSteps)
	r.stepEvents.Publish(ctx, eventtypes.WorkflowStepCreated, response.Step)
	return response, nil
}

func (r *ExternalManagementResources) UpdateWorkflowStep(
	ctx context.Context,
	binding authn.ExternalAgentBinding,
	workspaceID string,
	workflowID string,
	stepID string,
	req workflowcontroller.UpdateStepRequest,
) (*workflowcontroller.GetStepResponse, error) {
	if err := r.requireWorkflowController(); err != nil {
		return nil, err
	}
	req.ID = stepID
	stepOptIns := []string(nil)
	if stepUpdateHasExecutionFields(req) {
		stepOptIns = append(stepOptIns, store.ExternalAgentGrantConfigureExecution)
	}
	if _, err := r.authorizeWorkflowStepWrite(ctx, binding, workspaceID, workflowID, stepOptIns...); err != nil {
		return nil, err
	}
	current, err := r.workflowStep(ctx, binding, workspaceID, workflowID, req.ID)
	if err != nil {
		return nil, err
	}
	if err := r.authorizeStepEventUpdate(ctx, binding, current.Step.Events, req.Events); err != nil {
		return nil, err
	}
	req.ID = current.Step.ID
	response, err := r.workflows.UpdateStepWithVersionFence(ctx, req, current.Step.UpdatedAt)
	if err != nil {
		return nil, err
	}
	r.stepEvents.PublishAll(ctx, eventtypes.WorkflowStepUpdated, response.DemotedStartSteps)
	r.stepEvents.Publish(ctx, eventtypes.WorkflowStepUpdated, response.Step)
	return response, nil
}

func (r *ExternalManagementResources) DeleteWorkflowStep(
	ctx context.Context,
	binding authn.ExternalAgentBinding,
	workspaceID string,
	workflowID string,
	stepID string,
) error {
	if err := r.requireWorkflowController(); err != nil {
		return err
	}
	if _, err := r.authorizeWorkflowStepWrite(ctx, binding, workspaceID, workflowID, store.ExternalAgentGrantDelete); err != nil {
		return err
	}
	step, err := r.workflowStep(ctx, binding, workspaceID, workflowID, stepID)
	if err != nil {
		return err
	}
	if err := r.workflows.DeleteStep(ctx, stepID); err != nil {
		return err
	}
	r.stepEvents.Publish(ctx, eventtypes.WorkflowStepDeleted, step.Step)
	return nil
}

func (r *ExternalManagementResources) ReorderWorkflowSteps(
	ctx context.Context,
	binding authn.ExternalAgentBinding,
	workspaceID string,
	workflowID string,
	stepIDs []string,
) error {
	if err := r.requireWorkflowController(); err != nil {
		return err
	}
	if _, err := r.authorizeWorkflowStepWrite(
		ctx, binding, workspaceID, workflowID, store.ExternalAgentGrantConfigureExecution,
	); err != nil {
		return err
	}
	if len(stepIDs) == 0 {
		return fmt.Errorf("%w: step IDs are required", ErrExternalManagementInvalidInput)
	}
	if err := r.workflows.ReorderSteps(ctx, workflowcontroller.ReorderStepsRequest{
		WorkflowID: workflowID,
		StepIDs:    append([]string(nil), stepIDs...),
	}); err != nil {
		return err
	}
	response, err := r.workflows.ListStepsByWorkflow(ctx, workflowcontroller.ListStepsRequest{WorkflowID: workflowID})
	if err != nil {
		return err
	}
	r.stepEvents.PublishAll(ctx, eventtypes.WorkflowStepUpdated, response.Steps)
	return nil
}
