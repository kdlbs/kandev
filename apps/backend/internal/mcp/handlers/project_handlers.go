package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"

	mcpscope "github.com/kandev/kandev/internal/mcp/scope"
	agentprojects "github.com/kandev/kandev/internal/projects"
	"github.com/kandev/kandev/internal/task/models"
	ws "github.com/kandev/kandev/pkg/websocket"
	"go.uber.org/zap"
)

// AgentProjectMCPService exposes only the project operations needed by the
// coordinator catalog. The caller identity always comes from the MCP principal.
type AgentProjectMCPService interface {
	GetCoordinatorProject(context.Context, string) (*agentprojects.ProjectView, error)
	ListWorkers(context.Context, string) ([]agentprojects.WorkerView, error)
	CreateWorker(context.Context, string, agentprojects.CreateWorkerRequest) (*agentprojects.WorkerView, error)
	GetWorker(context.Context, string, string) (*agentprojects.WorkerView, error)
	GetCurrentProjectTask(context.Context, string) (*agentprojects.WorkerView, error)
	SubmitWorkerReport(context.Context, string, string, agentprojects.WorkerReportRequest) (*agentprojects.WorkerReportResult, error)
	MessageWorker(context.Context, string, agentprojects.MessageWorkerRequest) (*agentprojects.MessageWorkerResult, error)
	AcceptWorkerByCoordinator(context.Context, string, agentprojects.WorkerActionRequest) (*agentprojects.WorkerView, error)
	RequestChangesByCoordinator(context.Context, string, agentprojects.WorkerActionRequest) (*agentprojects.WorkerView, error)
	CancelCleanupByCoordinator(context.Context, string, agentprojects.WorkerActionRequest) (*agentprojects.WorkerView, error)
	RetryCleanupByCoordinator(context.Context, string, agentprojects.WorkerActionRequest) (*agentprojects.WorkerView, error)
	ReadNotes(context.Context, string) (string, string, error)
	WriteNotes(context.Context, string, string, string) (string, error)
	QueueWorkerQuestion(context.Context, string, string, string, map[string]interface{}) (string, error)
}

func (h *Handlers) registerAgentProjectHandlers(d *guardedMCPDispatcher) {
	d.RegisterFunc(ws.ActionMCPGetAgentProject, h.handleGetAgentProject)
	d.RegisterFunc(ws.ActionMCPListAgentProjectWorkers, h.handleListAgentProjectWorkers)
	d.RegisterFunc(ws.ActionMCPCreateAgentProjectWorker, h.handleCreateAgentProjectWorker)
	d.RegisterFunc(ws.ActionMCPGetAgentProjectTask, h.handleGetAgentProjectTask)
	d.RegisterFunc(ws.ActionMCPMessageAgentProjectWorker, h.handleMessageAgentProjectWorker)
	d.RegisterFunc(ws.ActionMCPStopAgentProjectWorker, h.handleStopAgentProjectWorker)
	h.registerProjectReviewHandlers(d)
}

func (h *Handlers) registerProjectReviewHandlers(d *guardedMCPDispatcher) {
	d.RegisterFunc(ws.ActionMCPReportAgentProjectWorker, h.handleReportAgentProjectWorker)
	d.RegisterFunc(ws.ActionMCPAcceptAgentProjectWorker, h.handleAcceptAgentProjectWorker)
	d.RegisterFunc(ws.ActionMCPReviseAgentProjectWorker, h.handleReviseAgentProjectWorker)
	d.RegisterFunc(ws.ActionMCPCancelAgentProjectCleanup, h.handleCancelAgentProjectCleanup)
	d.RegisterFunc(ws.ActionMCPRetryAgentProjectCleanup, h.handleRetryAgentProjectCleanup)
	d.RegisterFunc(ws.ActionMCPReadAgentProjectNotes, h.handleReadAgentProjectNotes)
	d.RegisterFunc(ws.ActionMCPWriteAgentProjectNotes, h.handleWriteAgentProjectNotes)
}

func decodeProjectPayload(payload json.RawMessage, dest interface{}) error {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dest); err != nil {
		return err
	}
	if decoder.More() {
		return errors.New("payload must contain one JSON value")
	}
	return nil
}

func (h *Handlers) handleGetAgentProject(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	principal, response := h.requireProjectCoordinator(ctx, msg)
	if response != nil {
		return response, nil
	}
	project, err := h.agentProjectSvc.GetCoordinatorProject(ctx, principal.ProjectMainTaskID)
	if err != nil {
		return h.projectError(msg, err)
	}
	return projectResponse(msg, project)
}

func (h *Handlers) handleListAgentProjectWorkers(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	principal, response := h.requireProjectCoordinator(ctx, msg)
	if response != nil {
		return response, nil
	}
	workers, err := h.agentProjectSvc.ListWorkers(ctx, principal.ProjectMainTaskID)
	if err != nil {
		return h.projectError(msg, err)
	}
	return projectResponse(msg, map[string]interface{}{"workers": workers})
}

func (h *Handlers) handleCreateAgentProjectWorker(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	principal, response := h.requireProjectCoordinator(ctx, msg)
	if response != nil {
		return response, nil
	}
	var req agentprojects.CreateWorkerRequest
	if err := decodeProjectPayload(msg.Payload, &req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	worker, err := h.agentProjectSvc.CreateWorker(ctx, principal.ProjectMainTaskID, req)
	if err != nil {
		return h.projectError(msg, err)
	}
	return projectResponse(msg, worker)
}

func (h *Handlers) handleGetAgentProjectTask(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	principal, response := h.requireProjectWorker(ctx, msg)
	if response != nil {
		return response, nil
	}
	worker, err := h.agentProjectSvc.GetCurrentProjectTask(ctx, principal.CallerTaskID)
	if err != nil {
		return h.projectError(msg, err)
	}
	return projectResponse(msg, worker)
}

func (h *Handlers) handleMessageAgentProjectWorker(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	principal, response := h.requireProjectCoordinator(ctx, msg)
	if response != nil {
		return response, nil
	}
	var req agentprojects.MessageWorkerRequest
	if err := decodeProjectPayload(msg.Payload, &req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	req.RequestID = msg.ID
	if req.WorkerTaskID == "" || req.Message == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "worker_task_id and message are required", nil)
	}
	if _, err := h.agentProjectSvc.GetWorker(ctx, principal.ProjectMainTaskID, req.WorkerTaskID); err != nil {
		return h.projectError(msg, err)
	}
	if req.ReplyToQuestionID != "" {
		if reply, err := h.validateProjectReply(ctx, msg, principal.ProjectMainTaskID, req); reply != nil || err != nil {
			return reply, err
		}
	}
	result, err := h.agentProjectSvc.MessageWorker(ctx, principal.ProjectMainTaskID, req)
	if err != nil {
		return h.projectError(msg, err)
	}
	return projectResponse(msg, result)
}

func (h *Handlers) validateProjectReply(ctx context.Context, msg *ws.Message, coordinatorID string, req agentprojects.MessageWorkerRequest) (*ws.Message, error) {
	if h.taskSvc == nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "task service is unavailable", nil)
	}
	loaded, err := h.taskSvc.GetMessage(ctx, req.ReplyToQuestionID)
	if err != nil || loaded == nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeNotFound, "worker question was not found", nil)
	}
	coordinatorTask, err := h.taskSvc.GetTask(ctx, coordinatorID)
	if err != nil || coordinatorTask == nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeForbidden, "coordinator task is unavailable", nil)
	}
	workerTask, err := h.taskSvc.GetTask(ctx, req.WorkerTaskID)
	if err != nil || workerTask == nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeNotFound, "worker task was not found", nil)
	}
	if err := validateParentQuestionOwnership(loaded, workerTask.ID, coordinatorTask, workerTask); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeForbidden, err.Error(), nil)
	}
	workerSession, sessionErr := h.taskSvc.GetTaskSession(ctx, loaded.TaskSessionID)
	if sessionErr != nil || workerSession == nil || workerSession.TaskID != workerTask.ID ||
		workerSession.State != models.TaskSessionStateWaitingForInput {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict, "worker question session is no longer waiting", nil)
	}
	status, _ := loaded.Metadata[models.MetaKeyParentQuestionStatus].(string)
	if status == parentQuestionStatusAnswered {
		return projectResponse(msg, &agentprojects.MessageWorkerResult{Status: parentQuestionStatusAnswered})
	}
	if status != parentQuestionStatusPending {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict, "worker question is no longer pending", nil)
	}
	return nil, nil
}

func (h *Handlers) handleReportAgentProjectWorker(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	principal, response := h.requireProjectWorker(ctx, msg)
	if response != nil {
		return response, nil
	}
	var req agentprojects.WorkerReportRequest
	if err := decodeProjectPayload(msg.Payload, &req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	result, err := h.agentProjectSvc.SubmitWorkerReport(ctx, principal.CallerTaskID, principal.CallerSessionID, req)
	if err != nil {
		return h.projectError(msg, err)
	}
	return projectResponse(msg, result)
}

func (h *Handlers) handleAcceptAgentProjectWorker(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	return h.handleProjectReviewAction(ctx, msg, agentprojects.ActionAccept, h.agentProjectSvc.AcceptWorkerByCoordinator)
}

func (h *Handlers) handleReviseAgentProjectWorker(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	return h.handleProjectReviewAction(ctx, msg, agentprojects.ActionRequestChanges, h.agentProjectSvc.RequestChangesByCoordinator)
}

func (h *Handlers) handleCancelAgentProjectCleanup(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	return h.handleProjectReviewAction(ctx, msg, agentprojects.ActionCancelCleanup, h.agentProjectSvc.CancelCleanupByCoordinator)
}

func (h *Handlers) handleRetryAgentProjectCleanup(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	return h.handleProjectReviewAction(ctx, msg, agentprojects.ActionRetryCleanup, h.agentProjectSvc.RetryCleanupByCoordinator)
}

func (h *Handlers) handleProjectReviewAction(
	ctx context.Context,
	msg *ws.Message,
	action string,
	invoke func(context.Context, string, agentprojects.WorkerActionRequest) (*agentprojects.WorkerView, error),
) (*ws.Message, error) {
	principal, response := h.requireProjectCoordinator(ctx, msg)
	if response != nil {
		return response, nil
	}
	var req agentprojects.WorkerActionRequest
	if err := decodeProjectPayload(msg.Payload, &req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	if req.WorkerTaskID == "" || req.ReportID == "" || req.Generation <= 0 || req.RequestID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "worker_task_id, report_id, generation, and request_id are required", nil)
	}
	if action == agentprojects.ActionRequestChanges && req.Message == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "message is required", nil)
	}
	view, err := invoke(ctx, principal.ProjectMainTaskID, req)
	if err != nil {
		return h.projectError(msg, err)
	}
	return projectResponse(msg, view)
}

func (h *Handlers) handleReadAgentProjectNotes(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	principal, response := h.requireProjectCoordinator(ctx, msg)
	if response != nil {
		return response, nil
	}
	content, revision, err := h.agentProjectSvc.ReadNotes(ctx, principal.ProjectMainTaskID)
	if err != nil {
		return h.projectError(msg, err)
	}
	return projectResponse(msg, map[string]interface{}{"content": content, "revision": revision})
}

func (h *Handlers) handleWriteAgentProjectNotes(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	principal, response := h.requireProjectCoordinator(ctx, msg)
	if response != nil {
		return response, nil
	}
	var req struct {
		Content          string `json:"content"`
		ExpectedRevision string `json:"expected_revision"`
	}
	if err := decodeProjectPayload(msg.Payload, &req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	if req.ExpectedRevision == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "expected_revision is required", nil)
	}
	revision, err := h.agentProjectSvc.WriteNotes(ctx, principal.ProjectMainTaskID, req.Content, req.ExpectedRevision)
	if err != nil {
		return h.projectError(msg, err)
	}
	return projectResponse(msg, map[string]interface{}{"revision": revision})
}

func (h *Handlers) handleStopAgentProjectWorker(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	principal, response := h.requireProjectCoordinator(ctx, msg)
	if response != nil {
		return response, nil
	}
	var req struct {
		WorkerTaskID string `json:"worker_task_id"`
	}
	if err := decodeProjectPayload(msg.Payload, &req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	if req.WorkerTaskID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "worker_task_id is required", nil)
	}
	if _, err := h.agentProjectSvc.GetWorker(ctx, principal.ProjectMainTaskID, req.WorkerTaskID); err != nil {
		return h.projectError(msg, err)
	}
	if h.taskStopper == nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "worker stop service is unavailable", nil)
	}
	result, err := h.taskStopper.StopTaskForCoordinator(ctx, req.WorkerTaskID)
	if err != nil {
		return h.projectError(msg, err)
	}
	return projectResponse(msg, result)
}

func (h *Handlers) requireProjectCoordinator(ctx context.Context, msg *ws.Message) (mcpscope.Principal, *ws.Message) {
	principal, ok := mcpscope.PrincipalFromContext(ctx)
	if !ok || !principal.IsProjectCoordinator() || h.agentProjectSvc == nil {
		response, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeForbidden, "project coordinator identity is required", nil)
		return mcpscope.Principal{}, response
	}
	return principal, nil
}

func (h *Handlers) requireProjectWorker(ctx context.Context, msg *ws.Message) (mcpscope.Principal, *ws.Message) {
	principal, ok := mcpscope.PrincipalFromContext(ctx)
	if !ok || !principal.IsProjectWorker() || h.agentProjectSvc == nil {
		response, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeForbidden, "project worker identity is required", nil)
		return mcpscope.Principal{}, response
	}
	return principal, nil
}

func projectResponse(msg *ws.Message, value interface{}) (*ws.Message, error) {
	return ws.NewResponse(msg.ID, msg.Action, value)
}

func (h *Handlers) projectError(msg *ws.Message, err error) (*ws.Message, error) {
	var code string
	switch {
	case errors.Is(err, agentprojects.ErrWorkerCapacity), errors.Is(err, agentprojects.ErrStaleWorkerState),
		errors.Is(err, agentprojects.ErrActionConflict), errors.Is(err, agentprojects.ErrReportConflict),
		errors.Is(err, agentprojects.ErrReviewIneligible), errors.Is(err, agentprojects.ErrCleanupBlocked),
		errors.Is(err, agentprojects.ErrCoordinatorBusy), errors.Is(err, agentprojects.ErrContextConflict):
		code = ws.ErrorCodeConflict
	case errors.Is(err, agentprojects.ErrInvalidProject), errors.Is(err, agentprojects.ErrCoordinatorRequired),
		errors.Is(err, agentprojects.ErrWorkerNotFound), errors.Is(err, agentprojects.ErrNotFound),
		errors.Is(err, agentprojects.ErrContextNotFound):
		code = ws.ErrorCodeNotFound
	case errors.Is(err, agentprojects.ErrInvalidWorkerRequest), errors.Is(err, agentprojects.ErrDelegationUnavailable),
		errors.Is(err, agentprojects.ErrInvalidContextPath):
		code = ws.ErrorCodeValidation
	case errors.Is(err, agentprojects.ErrDisabled):
		code = ws.ErrorCodeForbidden
	default:
		h.logger.Error("project operation failed", zap.String("action", msg.Action), zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "project operation failed", nil)
	}
	return ws.NewError(msg.ID, msg.Action, code, err.Error(), nil)
}
