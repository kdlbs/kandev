package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/externalagent/apiv1"
	taskdto "github.com/kdlbs/kandev/apps/backend/internal/task/dto"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	taskrepository "github.com/kdlbs/kandev/apps/backend/internal/task/repository"
	"github.com/kdlbs/kandev/apps/backend/internal/task/service"
)

const externalMaxBodyBytes = 1 << 20

// SubmitTask implements POST /workspaces/{workspace_id}/tasks. The raw body is
// read once before decoding so an external_id already held by a task can
// return that task even when every other field is omitted or stale.
func (h *TaskHandlers) SubmitTask(c *gin.Context, workspaceID string) {
	identity, binding, ok := h.externalBinding(c)
	if !ok {
		return
	}
	if !h.requireExternalWorkspace(c, workspaceID, binding) {
		return
	}
	c.Set(externalCreateKey, true)
	if !binding.CanCreate() {
		writeExternalError(c, http.StatusForbidden, "task submission requires create access")
		return
	}
	ctx := c.Request.Context()
	if err := h.service.AuthorizeWorkspaceScope(ctx, workspaceID, authz.ScopeTaskWrite); err != nil {
		h.writeExternalServiceError(c, err)
		return
	}
	workspace, err := h.service.GetWorkspace(ctx, workspaceID)
	if err != nil {
		h.writeExternalServiceError(c, err)
		return
	}
	raw, ok := readExternalBody(c)
	if !ok {
		return
	}
	externalID, ok := externalCreateExternalID(c, raw)
	if !ok {
		return
	}
	existing, found, ok := h.existingExternalTask(c, workspaceID, externalID)
	if !ok {
		return
	}
	if found {
		h.writeExternalReplay(c, existing, externalID)
		return
	}
	request, ok := decodeExternalCreate(c, raw)
	if !ok {
		return
	}
	body, ok := h.externalCreateBody(c, workspaceID, workspace.OfficeWorkflowID, externalID, request, binding)
	if !ok {
		return
	}
	created, ok := h.executeTaskCreate(c, body)
	if !ok {
		return
	}
	sessionID, ok := h.externalCreatedSessionID(c, created)
	if !ok {
		return
	}
	h.writeExternalCreatedTask(c, identity, binding, workspaceID, created, sessionID)
}

// writeExternalReplay returns an existing task for a repeated external_id,
// hiding internal tasks exactly as the external read routes do.
func (h *TaskHandlers) writeExternalReplay(c *gin.Context, existing *taskmodels.Task, externalID string) {
	if !externalTaskVisible(existing) {
		writeExternalError(c, http.StatusNotFound, "task not found")
		return
	}
	if err := h.writeExternalFoundTask(c, existing, externalID); err != nil {
		h.writeExternalServiceError(c, err)
	}
}

// externalCreatedSessionID supplies the primary session for a create response.
// A deduplicated create lost a race, so its result carries no session; resolve
// the winner's session rather than omitting primary_session_id.
func (h *TaskHandlers) externalCreatedSessionID(c *gin.Context, created createTaskResponse) (string, bool) {
	if !created.Deduplicated {
		return created.TaskSessionID, true
	}
	task, err := h.service.GetTask(c.Request.Context(), created.ID)
	if err != nil {
		h.writeExternalServiceError(c, err)
		return "", false
	}
	if !externalTaskVisible(task) {
		writeExternalError(c, http.StatusNotFound, "task not found")
		return "", false
	}
	if created.TaskSessionID != "" {
		return created.TaskSessionID, true
	}
	primary, err := h.primarySessionIDs(c, []string{created.ID})
	if err != nil {
		h.writeExternalServiceError(c, err)
		return "", false
	}
	if id := primary[created.ID]; id != nil {
		return *id, true
	}
	return "", true
}

// writeExternalCreateFailure maps shared create-sequence failures to the
// documented external error shape. Known pre-allocation rejections keep their
// safe status but use a generic message so foreign resource IDs do not leak.
func (h *TaskHandlers) writeExternalCreateFailure(c *gin.Context, err error) {
	if respondTaskCreateAttachmentError(c, err) {
		return
	}
	if !isPreAllocationCreateRejection(err) {
		h.writeExternalServiceError(c, err)
		return
	}
	switch {
	case errors.Is(err, service.ErrTaskReferenceNotFound),
		errors.Is(err, taskrepository.ErrRepositoryNotFound):
		writeExternalError(c, http.StatusNotFound, "task not created")
	case errors.Is(err, service.ErrAssigneeCannotReachWorkspace):
		writeExternalError(c, http.StatusBadRequest, err.Error())
	default:
		status := http.StatusBadRequest
		if selectionStatus, ok := repositorySelectionHTTPStatus(err); ok &&
			(selectionStatus == http.StatusConflict || selectionStatus == http.StatusNotFound) {
			status = selectionStatus
		}
		writeExternalError(c, status, "task creation rejected")
	}
}

func externalCreateExternalID(c *gin.Context, raw []byte) (string, bool) {
	envelope, ok := decodeExternalEnvelope(c, raw)
	if !ok {
		return "", false
	}
	externalID, err := service.NormalizeExternalID(envelope.ExternalID)
	if err != nil {
		writeExternalError(c, http.StatusBadRequest, err.Error())
		return "", false
	}
	if externalID == "" {
		writeExternalError(c, http.StatusBadRequest, "external_id is required")
		return "", false
	}
	return externalID, true
}

func (h *TaskHandlers) existingExternalTask(
	c *gin.Context, workspaceID, externalID string,
) (*taskmodels.Task, bool, bool) {
	existing, found, err := h.service.FindTaskByExternalIDForCreate(c.Request.Context(), workspaceID, externalID)
	if err != nil {
		h.writeExternalServiceError(c, err)
		return nil, false, false
	}
	return existing, found, true
}

func (h *TaskHandlers) writeExternalFoundTask(c *gin.Context, existing *taskmodels.Task, externalID string) error {
	primary, err := h.primarySessionIDs(c, []string{existing.ID})
	if err != nil {
		return err
	}
	response := apiv1.CreateTaskResponse{
		Task:             externalTask(existing, primary[existing.ID]),
		Deduplicated:     true,
		CreationComplete: existing.ExternalIDSettledAt != nil,
	}
	response.ExternalId = &externalID
	c.JSON(http.StatusOK, response)
	return nil
}

func (h *TaskHandlers) writeExternalCreatedTask(
	c *gin.Context,
	identity authn.Identity,
	binding authn.ExternalAgentBinding,
	workspaceID string,
	created createTaskResponse,
	sessionID string,
) {
	response := apiv1.CreateTaskResponse{
		Task:             externalTaskFromDTO(created.TaskDTO, sessionID),
		Deduplicated:     created.Deduplicated,
		CreationComplete: created.CreationComplete,
	}
	if created.ExternalID != "" {
		response.ExternalId = &created.ExternalID
	}
	if !created.Deduplicated {
		h.logger.Info("external_agent.task_created",
			zap.String("user_id", identity.UserID),
			zap.String("token_id", binding.TokenID),
			zap.String("operation", "submitTask"),
			zap.String("result", "created"),
			zap.String("workspace_id", workspaceID),
			zap.String("task_id", created.ID),
		)
	}
	c.JSON(http.StatusOK, response)
}

func readExternalBody(c *gin.Context) ([]byte, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, externalMaxBodyBytes))
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeExternalError(c, http.StatusRequestEntityTooLarge, "request body exceeds 1 MiB")
			return nil, false
		}
		writeExternalError(c, http.StatusBadRequest, "invalid request body")
		return nil, false
	}
	return body, true
}

type externalCreateEnvelope struct {
	ExternalID string `json:"external_id"`
}

func decodeExternalEnvelope(c *gin.Context, raw []byte) (externalCreateEnvelope, bool) {
	var envelope externalCreateEnvelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		writeExternalError(c, http.StatusBadRequest, "invalid request body")
		return externalCreateEnvelope{}, false
	}
	return envelope, true
}

func decodeExternalCreate(c *gin.Context, raw []byte) (apiv1.CreateTaskRequest, bool) {
	var request apiv1.CreateTaskRequest
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeExternalError(c, http.StatusBadRequest, "invalid request body")
		return apiv1.CreateTaskRequest{}, false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeExternalError(c, http.StatusBadRequest, "invalid request body")
		return apiv1.CreateTaskRequest{}, false
	}
	return request, true
}

func (h *TaskHandlers) externalCreateBody(
	c *gin.Context,
	workspaceID, officeWorkflowID, externalID string,
	request apiv1.CreateTaskRequest,
	binding authnBinding,
) (httpCreateTaskRequest, bool) {
	fields := externalCreateFields{
		title:       externalString(request.Title),
		description: externalString(request.Description),
		workflowID:  externalString(request.WorkflowId),
		projectID:   externalString(request.ProjectId),
		profileID:   externalString(request.AgentProfileId),
		startAgent:  request.StartAgent != nil && *request.StartAgent,
	}
	fields.officeWorkspace = officeWorkflowID != ""
	fields.officeDestination = fields.projectID != "" ||
		(officeWorkflowID != "" && fields.workflowID != "" && fields.workflowID == officeWorkflowID)
	if message := fields.destinationError(request.RepositoryIds != nil); message != "" {
		writeExternalError(c, http.StatusBadRequest, message)
		return httpCreateTaskRequest{}, false
	}
	executorID, executorProfileID := "", ""
	if fields.startAgent {
		var ok bool
		executorID, executorProfileID, ok = h.validateExternalLaunch(c, workspaceID, fields, binding)
		if !ok {
			return httpCreateTaskRequest{}, false
		}
	}
	body := httpCreateTaskRequest{
		WorkspaceID:                       workspaceID,
		WorkflowID:                        fields.workflowID,
		Title:                             fields.title,
		Description:                       fields.description,
		Priority:                          externalString(request.Priority),
		ProjectID:                         fields.projectID,
		OfficeDestination:                 fields.officeDestination,
		RequireProjectWorkspaceValidation: fields.projectID != "",
		StartAgent:                        fields.startAgent,
		AgentProfileID:                    fields.profileID,
		ExecutorID:                        executorID,
		ExecutorProfileID:                 executorProfileID,
		ExternalID:                        externalID,
	}
	if request.RepositoryIds != nil {
		body.RepositoryIDs = append([]string(nil), (*request.RepositoryIds)...)
	}
	return body, true
}

type externalCreateFields struct {
	title, description, workflowID, projectID, profileID string
	startAgent, officeDestination, officeWorkspace       bool
}

func (f externalCreateFields) destinationError(hasRepositories bool) string {
	if f.title == "" {
		return "title is required"
	}
	if f.workflowID == "" && f.projectID == "" {
		return "workflow_id or project_id is required"
	}
	if f.workflowID != "" && f.projectID != "" {
		return "workflow_id and project_id cannot both be provided"
	}
	if f.officeDestination && (f.startAgent || hasRepositories) {
		return "Office destinations do not accept start_agent or repository_ids"
	}
	if f.officeWorkspace && f.startAgent {
		return "explicit launch is not available in an Office workspace"
	}
	if !f.startAgent && f.profileID != "" {
		return "agent_profile_id requires start_agent"
	}
	return ""
}

func (h *TaskHandlers) validateExternalLaunch(
	c *gin.Context, workspaceID string, fields externalCreateFields, binding authnBinding,
) (string, string, bool) {
	if !binding.CanStart() {
		writeExternalError(c, http.StatusForbidden, "explicit launch requires create-and-start access")
		return "", "", false
	}
	if err := h.service.AuthorizeWorkspaceScope(c.Request.Context(), workspaceID, authz.ScopeSessionPrompt); err != nil {
		h.writeExternalServiceError(c, err)
		return "", "", false
	}
	if fields.profileID == "" {
		writeExternalError(c, http.StatusBadRequest, "agent_profile_id is required to start the agent")
		return "", "", false
	}
	if fields.description == "" {
		writeExternalError(c, http.StatusBadRequest, "description is required as the initial prompt when start_agent is true")
		return "", "", false
	}
	executorID, executorProfileID, err := h.service.ResolveExternalLaunchAdmission(
		c.Request.Context(), workspaceID, fields.profileID,
	)
	if err != nil {
		h.writeExternalServiceError(c, err)
		return "", "", false
	}
	return executorID, executorProfileID, true
}

// authnBinding is the subset of the token binding this file needs.
type authnBinding interface {
	CanCreate() bool
	CanStart() bool
}

func externalString(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func externalTaskFromDTO(task taskdto.TaskDTO, sessionID string) apiv1.Task {
	summary := apiv1.Task{
		Id:             task.ID,
		Title:          task.Title,
		State:          string(task.State),
		Priority:       task.Priority,
		WorkflowId:     task.WorkflowID,
		WorkflowStepId: task.WorkflowStepID,
		UpdatedAt:      task.UpdatedAt,
	}
	if task.ProjectID != "" {
		summary.ProjectId = &task.ProjectID
	}
	if task.QueuedForStepID != "" {
		summary.QueuedForStepId = &task.QueuedForStepID
	}
	if task.ExternalID != "" {
		summary.ExternalId = &task.ExternalID
	}
	if sessionID != "" {
		summary.PrimarySessionId = &sessionID
	}
	return summary
}
