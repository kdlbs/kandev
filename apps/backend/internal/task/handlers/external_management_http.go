package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/oapi-codegen/nullable"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/securityutil"
	"github.com/kandev/kandev/internal/externalagent/apiv1"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/task/service"
	workflowcontroller "github.com/kandev/kandev/internal/workflow/controller"
	workflowmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowservice "github.com/kandev/kandev/internal/workflow/service"
)

type externalCreateWorkspaceBody struct {
	Name                        string  `json:"name"`
	Description                 *string `json:"description,omitempty"`
	DefaultExecutorID           *string `json:"default_executor_id,omitempty"`
	DefaultEnvironmentID        *string `json:"default_environment_id,omitempty"`
	DefaultAgentProfileID       *string `json:"default_agent_profile_id,omitempty"`
	DefaultConfigAgentProfileID *string `json:"default_config_agent_profile_id,omitempty"`
}

type externalUpdateWorkspaceBody struct {
	ExpectedUpdatedAt           *time.Time `json:"expected_updated_at,omitempty"`
	Name                        *string    `json:"name,omitempty"`
	Description                 *string    `json:"description,omitempty"`
	DefaultExecutorID           *string    `json:"default_executor_id,omitempty"`
	DefaultEnvironmentID        *string    `json:"default_environment_id,omitempty"`
	DefaultAgentProfileID       *string    `json:"default_agent_profile_id,omitempty"`
	DefaultConfigAgentProfileID *string    `json:"default_config_agent_profile_id,omitempty"`
	ACPIdleSuspensionEnabled    *bool      `json:"acp_idle_suspension_enabled,omitempty"`
	ACPIdleTimeoutMinutes       *int       `json:"acp_idle_timeout_minutes,omitempty"`
}

type externalDeleteWorkspaceBody struct {
	ConfirmName string `json:"confirm_name"`
}

type externalCreateWorkflowBody struct {
	Name               string  `json:"name"`
	Description        *string `json:"description,omitempty"`
	Prompt             *string `json:"prompt,omitempty"`
	WorkflowTemplateID *string `json:"workflow_template_id,omitempty"`
}

type externalUpdateWorkflowBody struct {
	ExpectedUpdatedAt *time.Time `json:"expected_updated_at,omitempty"`
	Name              *string    `json:"name,omitempty"`
	Description       *string    `json:"description,omitempty"`
	Prompt            *string    `json:"prompt,omitempty"`
	AgentProfileID    *string    `json:"agent_profile_id,omitempty"`
	AutoApproveForkCI *bool      `json:"auto_approve_fork_ci,omitempty"`
}

type externalCreateWorkflowStepBody struct {
	Name                        string                                `json:"name"`
	Color                       string                                `json:"color"`
	StageType                   *workflowmodels.StageType             `json:"stage_type,omitempty"`
	Prompt                      *string                               `json:"prompt,omitempty"`
	Events                      *workflowmodels.StepEvents            `json:"events,omitempty"`
	AllowManualMove             *bool                                 `json:"allow_manual_move,omitempty"`
	IsStartStep                 *bool                                 `json:"is_start_step,omitempty"`
	ShowInCommandPanel          *bool                                 `json:"show_in_command_panel,omitempty"`
	AutoAdvanceRequiresSignal   *bool                                 `json:"auto_advance_requires_signal,omitempty"`
	CancelTriggersTurnComplete  *bool                                 `json:"cancel_triggers_turn_complete,omitempty"`
	CompleteTaskOnEnter         *bool                                 `json:"complete_task_on_enter,omitempty"`
	CompletionConditions        json.RawMessage                       `json:"completion_conditions,omitempty"`
	EarlyStop                   json.RawMessage                       `json:"early_stop,omitempty"`
	ProfileSessionStartPolicy   *string                               `json:"profile_session_start_policy,omitempty"`
	ProfileSessionEndPolicy     *string                               `json:"profile_session_end_policy,omitempty"`
	DisableUnclassifiedFallback *bool                                 `json:"disable_unclassified_fallback,omitempty"`
	AgentProfileID              *string                               `json:"agent_profile_id,omitempty"`
	SessionTarget               workflowcontroller.SessionTargetPatch `json:"session_target,omitempty"`
	WIPLimit                    *int                                  `json:"wip_limit,omitempty"`
	PullFromStepID              *string                               `json:"pull_from_step_id,omitempty"`
}

type externalUpdateWorkflowStepBody struct {
	Name                        *string                               `json:"name,omitempty"`
	Position                    *int                                  `json:"position,omitempty"`
	Color                       *string                               `json:"color,omitempty"`
	StageType                   *workflowmodels.StageType             `json:"stage_type,omitempty"`
	Prompt                      *string                               `json:"prompt,omitempty"`
	Events                      *workflowmodels.StepEvents            `json:"events,omitempty"`
	AllowManualMove             *bool                                 `json:"allow_manual_move,omitempty"`
	IsStartStep                 *bool                                 `json:"is_start_step,omitempty"`
	ShowInCommandPanel          *bool                                 `json:"show_in_command_panel,omitempty"`
	AutoArchiveAfterHours       *int                                  `json:"auto_archive_after_hours,omitempty"`
	AgentProfileID              *string                               `json:"agent_profile_id,omitempty"`
	AutoAdvanceRequiresSignal   *bool                                 `json:"auto_advance_requires_signal,omitempty"`
	CancelTriggersTurnComplete  *bool                                 `json:"cancel_triggers_turn_complete,omitempty"`
	CompleteTaskOnEnter         *bool                                 `json:"complete_task_on_enter,omitempty"`
	CompletionConditions        json.RawMessage                       `json:"completion_conditions,omitempty"`
	EarlyStop                   json.RawMessage                       `json:"early_stop,omitempty"`
	ProfileSessionStartPolicy   *string                               `json:"profile_session_start_policy,omitempty"`
	ProfileSessionEndPolicy     *string                               `json:"profile_session_end_policy,omitempty"`
	DisableUnclassifiedFallback *bool                                 `json:"disable_unclassified_fallback,omitempty"`
	SessionTarget               workflowcontroller.SessionTargetPatch `json:"session_target,omitempty"`
	WIPLimit                    *int                                  `json:"wip_limit,omitempty"`
	PullFromStepID              *string                               `json:"pull_from_step_id,omitempty"`
}

type externalReorderWorkflowStepsBody struct {
	StepIDs []string `json:"step_ids"`
}

func (h *TaskHandlers) externalManagementCaller(
	c *gin.Context,
) (authn.Identity, authn.ExternalAgentBinding, *ExternalManagementResources, bool) {
	identity, binding, ok := h.externalBinding(c)
	if !ok {
		return authn.Identity{}, authn.ExternalAgentBinding{}, nil, false
	}
	if h.externalManagement == nil {
		writeExternalErrorWithCode(c, http.StatusServiceUnavailable,
			"workspace management is unavailable", authn.AuthUnavailableCode)
		return authn.Identity{}, authn.ExternalAgentBinding{}, nil, false
	}
	return identity, binding, h.externalManagement, true
}

func decodeExternalManagementBody(c *gin.Context, target any) (map[string]json.RawMessage, bool) {
	raw, ok := readExternalBody(c)
	if !ok {
		return nil, false
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		writeExternalError(c, http.StatusBadRequest, "invalid request body")
		return nil, false
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeExternalError(c, http.StatusBadRequest, "invalid request body")
		return nil, false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeExternalError(c, http.StatusBadRequest, "request body must contain one JSON value")
		return nil, false
	}
	return fields, true
}

func rejectExternalNullFields(c *gin.Context, fields map[string]json.RawMessage, allowed ...string) bool {
	allowedNull := make(map[string]struct{}, len(allowed))
	for _, key := range allowed {
		allowedNull[key] = struct{}{}
	}
	for key, value := range fields {
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			if !externalFieldNameAllowed(allowedNull, key) {
				writeExternalError(c, http.StatusBadRequest, "null values are not accepted")
				return false
			}
		}
	}
	return true
}

func externalFieldsPresent(fields map[string]json.RawMessage, names ...string) bool {
	for _, name := range names {
		for key := range fields {
			if strings.EqualFold(key, name) {
				return true
			}
		}
	}
	return false
}

func externalFieldNameAllowed(allowed map[string]struct{}, field string) bool {
	for name := range allowed {
		if strings.EqualFold(name, field) {
			return true
		}
	}
	return false
}

func requireExternalExecutionOptIn(
	c *gin.Context, binding authn.ExternalAgentBinding, fields map[string]json.RawMessage, names ...string,
) bool {
	if externalFieldsPresent(fields, names...) && !binding.AllowsManagement(
		store.ExternalAgentGrantWorkspaces, store.ExternalAgentGrantConfigureExecution,
	) {
		writeExternalError(c, http.StatusForbidden, "insufficient permissions for this action")
		return false
	}
	return true
}

func (h *TaskHandlers) CreateWorkspace(c *gin.Context) {
	identity, binding, resources, ok := h.externalManagementCaller(c)
	if !ok {
		return
	}
	var body externalCreateWorkspaceBody
	fields, ok := decodeExternalManagementBody(c, &body)
	if !ok {
		return
	}
	if !requireExternalExecutionOptIn(c, binding, fields,
		"default_executor_id", "default_environment_id", "default_agent_profile_id", "default_config_agent_profile_id") {
		return
	}
	if !rejectExternalNullFields(c, fields) {
		return
	}
	if strings.TrimSpace(body.Name) == "" {
		writeExternalError(c, http.StatusBadRequest, "name is required")
		return
	}
	description := ""
	if body.Description != nil {
		description = *body.Description
	}
	workspace, err := resources.CreateWorkspace(c.Request.Context(), binding, &service.CreateWorkspaceRequest{
		Name: body.Name, Description: description, DefaultExecutorID: body.DefaultExecutorID,
		DefaultEnvironmentID: body.DefaultEnvironmentID, DefaultAgentProfileID: body.DefaultAgentProfileID,
		DefaultConfigAgentProfileID: body.DefaultConfigAgentProfileID,
	})
	if err != nil {
		h.writeExternalManagementError(c, err, "workspace")
		return
	}
	h.logExternalResourceMutation(identity, binding, workspace.ID, workspace.ID, "createWorkspace")
	c.JSON(http.StatusCreated, externalManagedWorkspace(workspace))
}

func (h *TaskHandlers) GetWorkspace(c *gin.Context, workspaceID apiv1.WorkspaceId) {
	_, binding, resources, ok := h.externalManagementCaller(c)
	if !ok {
		return
	}
	workspace, err := resources.GetWorkspace(c.Request.Context(), binding, workspaceID)
	if err != nil {
		h.writeExternalManagementError(c, err, "workspace")
		return
	}
	c.JSON(http.StatusOK, externalManagedWorkspace(workspace))
}

func (h *TaskHandlers) UpdateWorkspace(c *gin.Context, workspaceID apiv1.WorkspaceId) {
	identity, binding, resources, ok := h.externalManagementCaller(c)
	if !ok {
		return
	}
	var body externalUpdateWorkspaceBody
	fields, ok := decodeExternalManagementBody(c, &body)
	if !ok {
		return
	}
	if !requireExternalExecutionOptIn(c, binding, fields,
		"default_executor_id", "default_environment_id", "default_agent_profile_id", "default_config_agent_profile_id",
		"acp_idle_suspension_enabled", "acp_idle_timeout_minutes") {
		return
	}
	if !rejectExternalNullFields(c, fields) {
		return
	}
	workspace, err := resources.UpdateWorkspace(c.Request.Context(), binding, workspaceID, &service.UpdateWorkspaceRequest{
		ExpectedUpdatedAt: body.ExpectedUpdatedAt, Name: body.Name, Description: body.Description,
		DefaultExecutorID: body.DefaultExecutorID, DefaultEnvironmentID: body.DefaultEnvironmentID,
		DefaultAgentProfileID: body.DefaultAgentProfileID, DefaultConfigAgentProfileID: body.DefaultConfigAgentProfileID,
		ACPIdleSuspensionEnabled: body.ACPIdleSuspensionEnabled, ACPIdleTimeoutMinutes: body.ACPIdleTimeoutMinutes,
	})
	if err != nil {
		h.writeExternalManagementError(c, err, "workspace")
		return
	}
	h.logExternalResourceMutation(identity, binding, workspaceID, workspace.ID, "updateWorkspace")
	c.JSON(http.StatusOK, externalManagedWorkspace(workspace))
}

func (h *TaskHandlers) DeleteWorkspace(c *gin.Context, workspaceID apiv1.WorkspaceId) {
	identity, binding, resources, ok := h.externalManagementCaller(c)
	if !ok {
		return
	}
	var body externalDeleteWorkspaceBody
	fields, ok := decodeExternalManagementBody(c, &body)
	if !ok || !rejectExternalNullFields(c, fields) {
		return
	}
	if strings.TrimSpace(body.ConfirmName) == "" {
		writeExternalError(c, http.StatusBadRequest, "confirm_name is required")
		return
	}
	if err := resources.DeleteWorkspace(c.Request.Context(), binding, workspaceID, body.ConfirmName); err != nil {
		h.writeExternalManagementError(c, err, "workspace")
		return
	}
	h.logExternalResourceMutation(identity, binding, workspaceID, workspaceID, "deleteWorkspace")
	c.JSON(http.StatusOK, apiv1.SuccessResponse{Success: true})
}

func (h *TaskHandlers) ListWorkflows(c *gin.Context, workspaceID apiv1.WorkspaceId) {
	_, binding, resources, ok := h.externalManagementCaller(c)
	if !ok {
		return
	}
	workflows, err := resources.ListWorkflows(c.Request.Context(), binding, workspaceID)
	if err != nil {
		h.writeExternalManagementError(c, err, "workflow")
		return
	}
	projected := make([]apiv1.ManagedWorkflow, 0, len(workflows))
	for _, workflow := range workflows {
		if workflow != nil {
			projected = append(projected, externalManagedWorkflow(workflow))
		}
	}
	c.JSON(http.StatusOK, apiv1.WorkflowsResponse{Workflows: projected})
}

func (h *TaskHandlers) CreateWorkflow(c *gin.Context, workspaceID apiv1.WorkspaceId) {
	identity, binding, resources, ok := h.externalManagementCaller(c)
	if !ok {
		return
	}
	var body externalCreateWorkflowBody
	fields, ok := decodeExternalManagementBody(c, &body)
	if !ok {
		return
	}
	if !requireExternalExecutionOptIn(c, binding, fields, "prompt", "workflow_template_id") {
		return
	}
	if !rejectExternalNullFields(c, fields) {
		return
	}
	if strings.TrimSpace(body.Name) == "" {
		writeExternalError(c, http.StatusBadRequest, "name is required")
		return
	}
	workflow, err := resources.CreateWorkflow(c.Request.Context(), binding, workspaceID, &service.CreateWorkflowRequest{
		Name: body.Name, Description: externalManagementString(body.Description), Prompt: externalManagementString(body.Prompt),
		WorkflowTemplateID: body.WorkflowTemplateID,
	})
	if err != nil {
		h.writeExternalManagementError(c, err, "workflow")
		return
	}
	h.logExternalResourceMutation(identity, binding, workspaceID, workflow.ID, "createWorkflow")
	c.JSON(http.StatusCreated, externalManagedWorkflow(workflow))
}

func (h *TaskHandlers) GetWorkflow(c *gin.Context, workspaceID apiv1.WorkspaceId, workflowID apiv1.WorkflowId) {
	_, binding, resources, ok := h.externalManagementCaller(c)
	if !ok {
		return
	}
	workflow, err := resources.GetWorkflow(c.Request.Context(), binding, workspaceID, workflowID)
	if err != nil {
		h.writeExternalManagementError(c, err, "workflow")
		return
	}
	c.JSON(http.StatusOK, externalManagedWorkflow(workflow))
}

func (h *TaskHandlers) UpdateWorkflow(c *gin.Context, workspaceID apiv1.WorkspaceId, workflowID apiv1.WorkflowId) {
	identity, binding, resources, ok := h.externalManagementCaller(c)
	if !ok {
		return
	}
	var body externalUpdateWorkflowBody
	fields, ok := decodeExternalManagementBody(c, &body)
	if !ok {
		return
	}
	if !requireExternalExecutionOptIn(c, binding, fields, "prompt", "agent_profile_id", "auto_approve_fork_ci") {
		return
	}
	if !rejectExternalNullFields(c, fields) {
		return
	}
	workflow, err := resources.UpdateWorkflow(c.Request.Context(), binding, workspaceID, workflowID, &service.UpdateWorkflowRequest{
		ExpectedUpdatedAt: body.ExpectedUpdatedAt, Name: body.Name, Description: body.Description,
		Prompt: body.Prompt, AgentProfileID: body.AgentProfileID, AutoApproveForkCI: body.AutoApproveForkCI,
	})
	if err != nil {
		h.writeExternalManagementError(c, err, "workflow")
		return
	}
	h.logExternalResourceMutation(identity, binding, workspaceID, workflow.ID, "updateWorkflow")
	c.JSON(http.StatusOK, externalManagedWorkflow(workflow))
}

func (h *TaskHandlers) DeleteWorkflow(c *gin.Context, workspaceID apiv1.WorkspaceId, workflowID apiv1.WorkflowId) {
	identity, binding, resources, ok := h.externalManagementCaller(c)
	if !ok {
		return
	}
	if err := resources.DeleteWorkflow(c.Request.Context(), binding, workspaceID, workflowID); err != nil {
		h.writeExternalManagementError(c, err, "workflow")
		return
	}
	h.logExternalResourceMutation(identity, binding, workspaceID, workflowID, "deleteWorkflow")
	c.JSON(http.StatusOK, apiv1.SuccessResponse{Success: true})
}

func (h *TaskHandlers) ListWorkflowSteps(
	c *gin.Context, workspaceID apiv1.WorkspaceId, workflowID apiv1.WorkflowId,
) {
	_, binding, resources, ok := h.externalManagementCaller(c)
	if !ok {
		return
	}
	response, err := resources.ListWorkflowSteps(c.Request.Context(), binding, workspaceID, workflowID)
	if err != nil {
		h.writeExternalManagementError(c, err, "workflow")
		return
	}
	steps := make([]apiv1.WorkflowStep, 0, len(response.Steps))
	for _, step := range response.Steps {
		if step != nil {
			steps = append(steps, externalManagedWorkflowStep(step))
		}
	}
	c.JSON(http.StatusOK, apiv1.WorkflowStepsResponse{Steps: steps})
}

func (h *TaskHandlers) CreateWorkflowStep(
	c *gin.Context, workspaceID apiv1.WorkspaceId, workflowID apiv1.WorkflowId,
) {
	identity, binding, resources, ok := h.externalManagementCaller(c)
	if !ok {
		return
	}
	var body externalCreateWorkflowStepBody
	fields, ok := decodeExternalManagementBody(c, &body)
	if !ok {
		return
	}
	if !rejectExternalWorkflowCompletionConditions(c, fields) {
		return
	}
	if !requireExternalExecutionOptIn(c, binding, fields, externalWorkflowStepExecutionFields(false)...) {
		return
	}
	if !rejectExternalNullFields(c, fields, "session_target") {
		return
	}
	if strings.TrimSpace(body.Name) == "" {
		writeExternalError(c, http.StatusBadRequest, "name is required")
		return
	}
	request := workflowcontroller.CreateStepRequest{
		Name: body.Name, Color: body.Color, StageType: body.StageType,
		Prompt: externalManagementString(body.Prompt), Events: body.Events,
		AllowManualMove: externalBool(body.AllowManualMove), IsStartStep: body.IsStartStep,
		ShowInCommandPanel: body.ShowInCommandPanel, AutoAdvanceRequiresSignal: body.AutoAdvanceRequiresSignal,
		CancelTriggersTurnComplete: body.CancelTriggersTurnComplete, CompleteTaskOnEnter: body.CompleteTaskOnEnter,
		DisableUnclassifiedFallback: body.DisableUnclassifiedFallback, AgentProfileID: body.AgentProfileID,
		SessionTarget: body.SessionTarget, WIPLimit: body.WIPLimit, PullFromStepID: body.PullFromStepID,
		ProfileSessionStartPolicy: body.ProfileSessionStartPolicy, ProfileSessionEndPolicy: body.ProfileSessionEndPolicy,
	}
	if len(body.EarlyStop) > 0 {
		policy, err := externalEarlyStop(body.EarlyStop)
		if err != nil {
			writeExternalError(c, http.StatusBadRequest, err.Error())
			return
		}
		request.EarlyStop = policy
	}
	response, err := resources.CreateWorkflowStep(
		c.Request.Context(), binding, workspaceID, workflowID, request,
	)
	if err != nil {
		h.writeExternalManagementError(c, err, "workflow")
		return
	}
	h.logExternalResourceMutation(identity, binding, workspaceID, response.Step.ID, "createWorkflowStep")
	c.JSON(http.StatusCreated, externalManagedWorkflowStep(response.Step))
}

func (h *TaskHandlers) ReorderWorkflowSteps(
	c *gin.Context, workspaceID apiv1.WorkspaceId, workflowID apiv1.WorkflowId,
) {
	identity, binding, resources, ok := h.externalManagementCaller(c)
	if !ok {
		return
	}
	var body externalReorderWorkflowStepsBody
	fields, ok := decodeExternalManagementBody(c, &body)
	if !ok || !rejectExternalNullFields(c, fields) {
		return
	}
	if err := resources.ReorderWorkflowSteps(
		c.Request.Context(), binding, workspaceID, workflowID, body.StepIDs,
	); err != nil {
		h.writeExternalManagementError(c, err, "workflow")
		return
	}
	h.logExternalResourceMutation(identity, binding, workspaceID, workflowID, "reorderWorkflowSteps")
	c.JSON(http.StatusOK, apiv1.SuccessResponse{Success: true})
}

func (h *TaskHandlers) GetWorkflowStep(
	c *gin.Context, workspaceID apiv1.WorkspaceId, workflowID apiv1.WorkflowId, stepID apiv1.StepId,
) {
	_, binding, resources, ok := h.externalManagementCaller(c)
	if !ok {
		return
	}
	response, err := resources.GetWorkflowStep(
		c.Request.Context(), binding, workspaceID, workflowID, stepID,
	)
	if err != nil {
		h.writeExternalManagementError(c, err, "workflow")
		return
	}
	c.JSON(http.StatusOK, externalManagedWorkflowStep(response.Step))
}

func (h *TaskHandlers) UpdateWorkflowStep(
	c *gin.Context, workspaceID apiv1.WorkspaceId, workflowID apiv1.WorkflowId, stepID apiv1.StepId,
) {
	identity, binding, resources, ok := h.externalManagementCaller(c)
	if !ok {
		return
	}
	var body externalUpdateWorkflowStepBody
	fields, ok := decodeExternalManagementBody(c, &body)
	if !ok {
		return
	}
	if !rejectExternalWorkflowCompletionConditions(c, fields) {
		return
	}
	if !requireExternalExecutionOptIn(c, binding, fields, externalWorkflowStepExecutionFields(true)...) {
		return
	}
	if !rejectExternalNullFields(c, fields, "session_target") {
		return
	}
	request := workflowcontroller.UpdateStepRequest{
		Name: body.Name, Position: body.Position, Color: body.Color, StageType: body.StageType,
		Prompt: body.Prompt, Events: body.Events,
		AllowManualMove: body.AllowManualMove, IsStartStep: body.IsStartStep,
		ShowInCommandPanel: body.ShowInCommandPanel, AutoArchiveAfterHours: body.AutoArchiveAfterHours,
		AgentProfileID: body.AgentProfileID, AutoAdvanceRequiresSignal: body.AutoAdvanceRequiresSignal,
		CancelTriggersTurnComplete: body.CancelTriggersTurnComplete, CompleteTaskOnEnter: body.CompleteTaskOnEnter,
		ProfileSessionStartPolicy: body.ProfileSessionStartPolicy, ProfileSessionEndPolicy: body.ProfileSessionEndPolicy,
		DisableUnclassifiedFallback: body.DisableUnclassifiedFallback, SessionTarget: body.SessionTarget,
		WIPLimit: body.WIPLimit, PullFromStepID: body.PullFromStepID,
	}
	if externalFieldsPresent(fields, "early_stop") {
		policy, err := externalEarlyStop(body.EarlyStop)
		if err != nil {
			writeExternalError(c, http.StatusBadRequest, err.Error())
			return
		}
		request.EarlyStop = policy
		request.EarlyStopSet = true
	}
	response, err := resources.UpdateWorkflowStep(
		c.Request.Context(), binding, workspaceID, workflowID, stepID, request,
	)
	if err != nil {
		h.writeExternalManagementError(c, err, "workflow")
		return
	}
	h.logExternalResourceMutation(identity, binding, workspaceID, response.Step.ID, "updateWorkflowStep")
	c.JSON(http.StatusOK, externalManagedWorkflowStep(response.Step))
}

func (h *TaskHandlers) DeleteWorkflowStep(
	c *gin.Context, workspaceID apiv1.WorkspaceId, workflowID apiv1.WorkflowId, stepID apiv1.StepId,
) {
	identity, binding, resources, ok := h.externalManagementCaller(c)
	if !ok {
		return
	}
	if err := resources.DeleteWorkflowStep(
		c.Request.Context(), binding, workspaceID, workflowID, stepID,
	); err != nil {
		h.writeExternalManagementError(c, err, "workflow")
		return
	}
	h.logExternalResourceMutation(identity, binding, workspaceID, stepID, "deleteWorkflowStep")
	c.JSON(http.StatusOK, apiv1.SuccessResponse{Success: true})
}

func externalWorkflowStepExecutionFields(update bool) []string {
	fields := []string{
		"stage_type", "prompt", "events", "allow_manual_move", "is_start_step", "agent_profile_id",
		"auto_advance_requires_signal", "cancel_triggers_turn_complete", "complete_task_on_enter",
		"early_stop",
		"profile_session_start_policy", "profile_session_end_policy", "disable_unclassified_fallback",
		"session_target", "wip_limit", "pull_from_step_id",
	}
	if update {
		fields = append(fields, "position", "auto_archive_after_hours")
	}
	return fields
}

func rejectExternalWorkflowCompletionConditions(c *gin.Context, fields map[string]json.RawMessage) bool {
	if !externalFieldsPresent(fields, "completion_conditions") {
		return true
	}
	writeExternalError(c, http.StatusBadRequest, "completion_conditions must be edited with the workflow settings API")
	return false
}

func externalEarlyStop(raw json.RawMessage) (*workflowmodels.EarlyStopPolicy, error) {
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, nil
	}
	var policy workflowmodels.EarlyStopPolicy
	if err := json.Unmarshal(raw, &policy); err != nil {
		return nil, err
	}
	if err := policy.Validate(); err != nil {
		return nil, err
	}
	return &policy, nil
}

func (h *TaskHandlers) writeExternalManagementError(c *gin.Context, err error, resource string) {
	switch {
	case errors.Is(err, ErrExternalManagementUnauthorized):
		writeExternalError(c, http.StatusUnauthorized, "authentication required")
	case errors.Is(err, ErrExternalManagementForbidden), service.IsForbidden(err):
		writeExternalError(c, http.StatusForbidden, "insufficient permissions for this action")
	case errors.Is(err, ErrExternalManagementUnavailable), errors.Is(err, service.ErrWorkspaceAccessLookupUnavailable):
		writeExternalErrorWithCode(c, http.StatusServiceUnavailable, "workspace management is unavailable", authn.AuthUnavailableCode)
	case errors.Is(err, ErrExternalManagementInvalidInput) || isValidationError(err):
		writeExternalError(c, http.StatusBadRequest, "workspace or workflow change is invalid")
	case errors.Is(err, repoerrors.ErrTaskVersionConflict):
		writeExternalErrorWithCode(c, http.StatusConflict, "resource changed since it was read", resource+"_version_conflict")
	case errors.Is(err, ErrExternalStepEventsUnavailable):
		writeExternalErrorWithCode(c, http.StatusConflict, "workflow step events contain unavailable references", "workflow_step_events_unavailable")
	case errors.Is(err, service.ErrWorkspaceConfirmNameMismatch):
		writeExternalErrorWithCode(c, http.StatusConflict, "workspace confirmation name is no longer current", "workspace_confirmation_mismatch")
	case errors.Is(err, workflowservice.ErrWorkflowReadOnly), errors.Is(err, workflowservice.ErrWorkflowWorkspaceReadOnly):
		writeExternalErrorWithCode(c, http.StatusConflict, "workflow configuration is read-only", "workflow_read_only")
	case isNotFound(err):
		writeExternalError(c, http.StatusNotFound, "workspace or workflow not found")
	default:
		h.logger.Error("external workspace management request failed",
			zap.String("operation_resource", resource),
			zap.String("token_id", c.GetString(externalTokenIDKey)),
			zap.Error(securityutil.SanitizeError(err)))
		writeExternalError(c, http.StatusInternalServerError, "internal error")
	}
}

func (h *TaskHandlers) logExternalResourceMutation(
	identity authn.Identity, binding authn.ExternalAgentBinding, workspaceID, resourceID, operation string,
) {
	h.logger.Info("external_agent.resource_management",
		zap.String("user_id", identity.UserID), zap.String("token_id", binding.TokenID),
		zap.String("operation", operation), zap.String("result", "accepted"),
		zap.String("workspace_id", workspaceID), zap.String("resource_id", resourceID))
}

func externalManagedWorkspace(workspace *taskmodels.Workspace) apiv1.ManagedWorkspace {
	return apiv1.ManagedWorkspace{
		Id: workspace.ID, Name: workspace.Name, Description: workspace.Description,
		DefaultExecutorId: workspace.DefaultExecutorID, DefaultEnvironmentId: workspace.DefaultEnvironmentID,
		DefaultAgentProfileId:       workspace.DefaultAgentProfileID,
		DefaultConfigAgentProfileId: workspace.DefaultConfigAgentProfileID,
		AcpIdleSuspensionEnabled:    workspace.ACPIdleSuspensionEnabled,
		AcpIdleTimeoutMinutes:       workspace.ACPIdleTimeoutMinutes,
		CreatedAt:                   workspace.CreatedAt, UpdatedAt: workspace.UpdatedAt,
	}
}

func externalManagedWorkflow(workflow *taskmodels.Workflow) apiv1.ManagedWorkflow {
	return apiv1.ManagedWorkflow{
		Id: workflow.ID, WorkspaceId: workflow.WorkspaceID, Name: workflow.Name,
		Description: workflow.Description, Prompt: workflow.Prompt,
		AgentProfileId:     externalOptionalString(workflow.AgentProfileID),
		WorkflowTemplateId: workflow.WorkflowTemplateID, SortOrder: workflow.SortOrder,
		AutoApproveForkCi: workflow.AutoApproveForkCI,
		CreatedAt:         workflow.CreatedAt, UpdatedAt: workflow.UpdatedAt,
	}
}

func externalManagedWorkflowStep(step *workflowmodels.WorkflowStep) apiv1.WorkflowStep {
	var events map[string]any
	encoded, _ := json.Marshal(step.Events)
	_ = json.Unmarshal(encoded, &events)
	var stageType *apiv1.WorkflowStepStageType
	if step.StageType != "" {
		value := apiv1.WorkflowStepStageType(step.StageType)
		stageType = &value
	}
	return apiv1.WorkflowStep{
		Id: step.ID, WorkflowId: step.WorkflowID, Name: step.Name, Position: step.Position, Color: step.Color,
		StageType: stageType, Prompt: externalOptionalString(step.Prompt), Events: events,
		AllowManualMove: step.AllowManualMove, IsStartStep: step.IsStartStep,
		ShowInCommandPanel: step.ShowInCommandPanel, AutoArchiveAfterHours: step.AutoArchiveAfterHours,
		AgentProfileId:              externalOptionalString(step.AgentProfileID),
		ProfileSessionStartPolicy:   externalOptionalString(string(step.ProfileSessionStartPolicy)),
		ProfileSessionEndPolicy:     externalOptionalString(string(step.ProfileSessionEndPolicy)),
		DisableUnclassifiedFallback: step.DisableUnclassifiedFallback,
		SessionTarget:               externalManagedSessionTarget(step.SessionTarget), WipLimit: externalOptionalInt(step.WIPLimit),
		PullFromStepId:             externalOptionalString(step.PullFromStepID),
		AutoAdvanceRequiresSignal:  step.AutoAdvanceRequiresSignal,
		CancelTriggersTurnComplete: step.CancelTriggersTurnComplete, CompleteTaskOnEnter: step.CompleteTaskOnEnter,
		EarlyStop:     externalManagedEarlyStop(step.EarlyStop),
		OrderRevision: step.OrderRevision, CreatedAt: step.CreatedAt, UpdatedAt: step.UpdatedAt,
	}
}

func externalManagedEarlyStop(policy *workflowmodels.EarlyStopPolicy) nullable.Nullable[apiv1.WorkflowEarlyStopPolicy] {
	if policy == nil {
		return nullable.NewNullNullable[apiv1.WorkflowEarlyStopPolicy]()
	}
	return nullable.NewNullableWithValue(apiv1.WorkflowEarlyStopPolicy{
		MaxContinues: policy.MaxContinues,
		Then:         apiv1.WorkflowEarlyStopPolicyThen(policy.Then),
	})
}

func externalManagedSessionTarget(target *workflowmodels.WorkflowSessionTarget) *apiv1.WorkflowSessionTarget {
	if target == nil {
		return nil
	}
	return &apiv1.WorkflowSessionTarget{
		Kind: apiv1.WorkflowSessionTargetKind(target.Kind), StepId: externalOptionalString(target.StepID),
	}
}

func externalManagementString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func externalBool(value *bool) bool {
	return value != nil && *value
}

func externalOptionalInt(value int) *int {
	if value == 0 {
		return nil
	}
	return &value
}
