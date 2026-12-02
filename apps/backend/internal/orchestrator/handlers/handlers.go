// Package handlers provides WebSocket message handlers for the orchestrator.
package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/orchestrator/dto"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	taskdto "github.com/kandev/kandev/internal/task/dto"
	"github.com/kandev/kandev/internal/task/models"
	taskrepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/worktree"
	ws "github.com/kandev/kandev/pkg/websocket"
	"go.uber.org/zap"
)

// Handlers contains WebSocket handlers for the orchestrator API
type Handlers struct {
	service *orchestrator.Service
	logger  *logger.Logger
}

// NewHandlers creates a new WebSocket handlers instance
func NewHandlers(svc *orchestrator.Service, log *logger.Logger) *Handlers {
	return &Handlers{
		service: svc,
		logger:  log.WithFields(zap.String("component", "orchestrator-handlers")),
	}
}

// RegisterHandlers registers all orchestrator handlers with the dispatcher
func (h *Handlers) RegisterHandlers(d *ws.Dispatcher) {
	d.RegisterFunc(ws.ActionOrchestratorStatus, h.wsGetStatus)
	d.RegisterFunc(ws.ActionOrchestratorQueue, h.wsGetQueue)
	d.RegisterFunc(ws.ActionOrchestratorStop, h.wsStopTask)
	d.RegisterFunc(ws.ActionPermissionRespond, h.wsRespondToPermission)
	d.RegisterFunc(ws.ActionTaskSessionStatus, h.wsGetTaskSessionStatus)
	d.RegisterFunc(ws.ActionAgentCancel, h.wsCancelAgent)
	d.RegisterFunc(ws.ActionAgentCancelTurn, h.wsCancelTurn)
	d.RegisterFunc(ws.ActionSessionLaunch, h.wsLaunchSession)
	d.RegisterFunc(ws.ActionSessionFork, h.wsForkConversation)
	d.RegisterFunc(ws.ActionSessionEnsure, h.wsEnsureSession)
	d.RegisterFunc(ws.ActionSessionRecover, h.wsRecoverSession)
	d.RegisterFunc(ws.ActionSessionRecoverBatch, h.wsRejectRetiredRecoveryBatch)
	d.RegisterFunc(ws.ActionSessionWorkspaceRecoveryGet, h.wsGetWorkspaceRecoveryStatus)
	d.RegisterFunc(ws.ActionTaskLaunchRecover, h.wsRecoverTaskLaunch)
	d.RegisterFunc(ws.ActionSessionResetContext, h.wsResetContext)
	d.RegisterFunc(ws.ActionSessionStop, h.wsStopSession)
	d.RegisterFunc(ws.ActionSessionDelete, h.wsDeleteSession)
	d.RegisterFunc(ws.ActionSessionSetPrimary, h.wsSetPrimarySession)
	d.RegisterFunc(ws.ActionSessionSetPlanMode, h.wsSetPlanMode)
	d.RegisterFunc(ws.ActionSessionRename, h.wsRenameSession)
	d.RegisterFunc(ws.ActionSessionRouteAction, h.wsRouteAction)
	d.RegisterFunc(ws.ActionGitHubCheckSessionPR, h.wsCheckSessionPR)
	d.RegisterFunc(ws.ActionGitLabCheckSessionMR, h.wsCheckSessionMR)
}

type wsRouteActionRequest struct {
	SessionID          string `json:"session_id"`
	Action             string `json:"action"`
	ExpectedGeneration int64  `json:"expected_generation"`
}

func (h *Handlers) wsRouteAction(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req wsRouteActionRequest
	if err := msg.ParsePayload(&req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	if req.SessionID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "session_id is required", nil)
	}
	if req.Action != string(orchestrator.RouteActionRetry) &&
		req.Action != string(orchestrator.RouteActionTryNext) &&
		req.Action != string(orchestrator.RouteActionSkip) &&
		req.Action != string(orchestrator.RouteActionCancelWait) &&
		req.Action != string(orchestrator.RouteActionStop) {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "unsupported route action", nil)
	}
	result, err := h.service.ApplyRouteAction(ctx, orchestrator.RouteActionRequest{
		SessionID: req.SessionID, Action: orchestrator.RouteAction(req.Action),
		ExpectedGeneration: req.ExpectedGeneration,
	})
	if err != nil {
		var conflict *orchestrator.RouteActionConflictError
		if errors.As(err, &conflict) {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict, err.Error(), map[string]interface{}{
				"route": conflict.Result,
			})
		}
		if errors.Is(err, taskrepo.ErrTaskNotFound) {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeNotFound, "session not found", nil)
		}
		if errors.Is(err, orchestrator.ErrRouteActionActiveTurn) {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict, err.Error(), nil)
		}
		if errors.Is(err, orchestrator.ErrRouteActionRequiresDynamicProfile) {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, err.Error(), nil)
		}
		h.logger.Warn("route action failed", zap.String("session_id", req.SessionID), zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "route action failed", nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, result)
}

// WS handlers

func (h *Handlers) wsGetStatus(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	status := h.service.GetStatus()
	resp := dto.StatusResponse{
		Running:      status.Running,
		ActiveAgents: status.ActiveAgents,
		QueuedTasks:  status.QueuedTasks,
	}
	return ws.NewResponse(msg.ID, msg.Action, resp)
}

// wsGetQueue returns the queue of tasks waiting for an agent.
func (h *Handlers) wsGetQueue(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	queuedTasks := h.service.GetQueuedTasks()
	tasks := make([]dto.QueuedTaskDTO, 0, len(queuedTasks))
	for _, qt := range queuedTasks {
		tasks = append(tasks, dto.QueuedTaskDTO{
			TaskID:   qt.TaskID,
			Priority: qt.Priority,
			QueuedAt: qt.QueuedAt.Format("2006-01-02T15:04:05Z"),
		})
	}
	resp := dto.QueueResponse{
		Tasks: tasks,
		Total: len(tasks),
	}
	return ws.NewResponse(msg.ID, msg.Action, resp)
}

// wsLaunchSession starts or resumes a task's agent session.
func (h *Handlers) wsLaunchSession(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req orchestrator.LaunchSessionRequest
	if err := msg.ParsePayload(&req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	if req.TaskID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "task_id is required", nil)
	}

	resp, err := h.service.LaunchSession(ctx, &req)
	if err != nil {
		if orchestrator.IsWorkflowSwitchLaunchSuperseded(err) {
			return ws.NewResponse(msg.ID, msg.Action, &orchestrator.LaunchSessionResponse{
				Success:               true,
				TaskID:                req.TaskID,
				SessionID:             req.SessionID,
				ActivationDisposition: "suppressed",
				ActivationReason:      "workflow_session_switched",
			})
		}
		if response, responseErr := materializedRouteProfileChangeResponse(msg, err); response != nil || responseErr != nil {
			return response, responseErr
		}
		if response, responseErr := workspaceReuseUnsupportedConflictResponse(msg, err); response != nil || responseErr != nil {
			return response, responseErr
		}
		if recoveryResponse, responseErr := managedCloneRelocationConflictResponse(msg, err); recoveryResponse != nil || responseErr != nil {
			return recoveryResponse, responseErr
		}
		if recoveryResponse, responseErr := recoveryInspectionConflictResponse(msg, err); recoveryResponse != nil || responseErr != nil {
			return recoveryResponse, responseErr
		}
		if guardResponse, responseErr := sessionRecoveryGuardConflictResponse(msg, err); guardResponse != nil || responseErr != nil {
			return guardResponse, responseErr
		}
		if archivedResponse, responseErr := taskArchivedConflictResponse(msg, err); archivedResponse != nil || responseErr != nil {
			return archivedResponse, responseErr
		}
		if recoveryResponse, responseErr := runtimeCleanupFailureResponse(msg, err, req.SessionID); recoveryResponse != nil || responseErr != nil {
			return recoveryResponse, responseErr
		}
		if recoveryResponse, responseErr := restoreRequiredRecoveryResponse(msg, err, req.SessionID); recoveryResponse != nil || responseErr != nil {
			return recoveryResponse, responseErr
		}
		intent := orchestrator.ResolveIntent(&req)
		// A launch failing because the root context was cancelled or the
		// session is already terminal is an expected shutdown teardown race,
		// not a fault: log WARN (no stack trace) so it does not masquerade as a
		// crash. Genuine failures (unknown task, validation) stay ERROR.
		if orchestrator.IsBenignLaunchTeardownErr(err) {
			h.logger.Warn("session launch aborted during shutdown",
				zap.String("task_id", req.TaskID),
				zap.String("intent", string(intent)),
				zap.String("error", err.Error()))
		} else {
			h.logger.Error("failed to launch session",
				zap.String("task_id", req.TaskID),
				zap.String("intent", string(intent)),
				zap.Error(err))
		}
		publicErr := err
		if intent == orchestrator.IntentRestoreWorkspace {
			publicErr = routingerr.SanitizeError(err)
		}
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to launch session: "+publicErr.Error(), nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, resp)
}

type wsForkConversationRequest struct {
	TaskID          string `json:"task_id"`
	SourceSessionID string `json:"session_id"`
	TurnID          string `json:"turn_id"`
	RequestID       string `json:"request_id"`
}

func (h *Handlers) wsForkConversation(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req wsForkConversationRequest
	if err := msg.ParsePayload(&req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	if req.TaskID == "" || req.SourceSessionID == "" || req.TurnID == "" || req.RequestID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "task_id, session_id, turn_id, and request_id are required", nil)
	}
	response, err := h.service.ForkConversation(ctx, orchestrator.ForkConversationRequest{
		TaskID: req.TaskID, SourceSessionID: req.SourceSessionID,
		TurnID: req.TurnID, RequestID: req.RequestID,
	})
	if err != nil {
		if errors.Is(err, orchestrator.ErrCodexForkUnsupported) ||
			errors.Is(err, orchestrator.ErrCodexForkActive) ||
			errors.Is(err, orchestrator.ErrCodexForkUncertain) ||
			errors.Is(err, orchestrator.ErrCodexForkInProgress) {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict, err.Error(), nil)
		}
		if errors.Is(err, taskrepo.ErrTaskNotFound) {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeNotFound, "session not found", nil)
		}
		h.logger.Warn("conversation fork failed", zap.String("session_id", req.SourceSessionID), zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "conversation fork failed", nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, response)
}

type wsEnsureSessionRequest struct {
	TaskID           string                              `json:"task_id"`
	AutoStart        *bool                               `json:"auto_start,omitempty"`
	ActivationSource orchestrator.LaunchActivationSource `json:"activation_source,omitempty"`
}

// wsEnsureSession ensures a task has a session, honoring the auto_start override.
func (h *Handlers) wsEnsureSession(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req wsEnsureSessionRequest
	if err := msg.ParsePayload(&req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	if req.TaskID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "task_id is required", nil)
	}

	resp, err := h.service.EnsureSession(ctx, req.TaskID, orchestrator.EnsureSessionOptions{
		AutoStart: req.AutoStart, ActivationSource: req.ActivationSource,
	})
	if err != nil {
		if response, responseErr := workspaceReuseUnsupportedConflictResponse(msg, err); response != nil || responseErr != nil {
			return response, responseErr
		}
		h.logger.Error("failed to ensure session",
			zap.String("task_id", req.TaskID),
			zap.Error(err))
		// Mirror httpEnsureTaskSession's NotFound mapping so the frontend can
		// distinguish unknown task ids from real server errors. EnsureSession
		// wraps the repo's ErrTaskNotFound.
		if errors.Is(err, taskrepo.ErrTaskNotFound) {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeNotFound, "Task not found", nil)
		}
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to ensure session: "+err.Error(), nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, resp)
}

type wsResetContextRequest struct {
	SessionID string `json:"session_id"`
}

// wsResetContext clears the session's agent context window.
func (h *Handlers) wsResetContext(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req wsResetContextRequest
	if err := msg.ParsePayload(&req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	if req.SessionID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "session_id is required", nil)
	}

	if err := h.service.ResetAgentContext(ctx, req.SessionID); err != nil {
		h.logger.Error("failed to reset agent context",
			zap.String("session_id", req.SessionID),
			zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to reset agent context: "+err.Error(), nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, map[string]any{
		"success":    true,
		"session_id": req.SessionID,
	})
}

type wsSetPlanModeRequest struct {
	SessionID string `json:"session_id"`
	Enabled   bool   `json:"enabled"`
}

// wsSetPlanMode toggles plan mode for a session.
func (h *Handlers) wsSetPlanMode(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req wsSetPlanModeRequest
	if err := msg.ParsePayload(&req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	if req.SessionID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "session_id is required", nil)
	}

	if err := h.service.SetSessionPlanModeByID(ctx, req.SessionID, req.Enabled); err != nil {
		h.logger.Error("failed to set session plan mode",
			zap.String("session_id", req.SessionID),
			zap.Bool("enabled", req.Enabled),
			zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to set plan mode: "+err.Error(), nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, map[string]any{
		"success":    true,
		"session_id": req.SessionID,
		"enabled":    req.Enabled,
	})
}

type wsRecoverSessionRequest struct {
	InferenceClosureOperationID string                        `json:"inference_closure_operation_id,omitempty"`
	InterruptedResume           json.RawMessage               `json:"interrupted_resume,omitempty"`
	TaskID                      string                        `json:"task_id"`
	SessionID                   string                        `json:"session_id"`
	Action                      string                        `json:"action"`
	IdempotencyKey              string                        `json:"idempotency_key,omitempty"`
	ErrorStamp                  string                        `json:"error_stamp,omitempty"`
	SettingsPolicy              executor.ResumeSettingsPolicy `json:"settings_policy,omitempty"`
}

type wsGetWorkspaceRecoveryStatusRequest struct {
	TaskID    string `json:"task_id"`
	SessionID string `json:"session_id"`
}

func (h *Handlers) wsGetWorkspaceRecoveryStatus(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req wsGetWorkspaceRecoveryStatusRequest
	if err := msg.ParsePayload(&req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	if req.TaskID == "" || req.SessionID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "task_id and session_id are required", nil)
	}
	operation, runnerLive, err := h.service.GetWorkspaceRecoveryStatus(ctx, req.TaskID, req.SessionID)
	if err != nil {
		h.logger.Warn("failed to read workspace recovery status",
			zap.String("task_id", req.TaskID), zap.String("session_id", req.SessionID), zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to read workspace recovery status", nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, map[string]any{
		"workspace_recovery": taskdto.WorkspaceRecoveryFromOperation(operation, runnerLive),
	})
}

func managedCloneRelocationConflictResponse(msg *ws.Message, err error) (*ws.Message, error) {
	var recoveryErr *orchestrator.ManagedCloneRelocationRecoveryError
	if !errors.As(err, &recoveryErr) {
		return nil, nil
	}
	return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict, err.Error(), recoveryErr.Details())
}

func recoveryInspectionConflictResponse(msg *ws.Message, err error) (*ws.Message, error) {
	if !worktree.IsRecoveryInspectionContentionOnly(err) {
		return nil, nil
	}
	var contention *worktree.RecoveryInspectionContentionError
	if !errors.As(err, &contention) {
		return nil, nil
	}
	return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict, contention.Error(), map[string]interface{}{
		"kind": "recovery_inspection_busy",
	})
}

func branchRecoveryConflictResponse(msg *ws.Message, err error) (*ws.Message, error) {
	var branchRecoveryErr *orchestrator.BranchRecoveryError
	if !errors.As(err, &branchRecoveryErr) {
		return nil, nil
	}
	return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict, err.Error(), branchRecoveryErr.Details())
}

// sessionRecoveryGuardConflictResponse surfaces the startup recovery guard's
// two distinct refusal reasons: a retryable in-progress recovery maps to
// CONFLICT (the caller should retry once recovery resolves), and a
// non-retryable unstoppable-agent condition maps to UNAVAILABLE (only a
// backend restart clears it).
func sessionRecoveryGuardConflictResponse(msg *ws.Message, err error) (*ws.Message, error) {
	var guardErr *orchestrator.SessionRecoveryGuardError
	if !errors.As(err, &guardErr) {
		return nil, nil
	}
	code := ws.ErrorCodeUnavailable
	if guardErr.Retryable {
		code = ws.ErrorCodeConflict
	}
	return ws.NewError(msg.ID, msg.Action, code, err.Error(), guardErr.Details())
}

// restoreRequiredRecoveryResponse exposes the bounded continuity policy
// needed by the shared recovery UI. Provider errors, journal contents and
// internal recovery blocks remain server-side.
func restoreRequiredRecoveryResponse(msg *ws.Message, err error, sessionID string) (*ws.Message, error) {
	var reasoner interface{ RecoveryReason() string }
	if !errors.As(err, &reasoner) {
		return nil, nil
	}
	reason := reasoner.RecoveryReason()
	switch reason {
	case "native_state_missing", "native_resume_unsupported", "workspace_incompatible", "unresolved_durable_work", "unknown_prompt_outcome":
	default:
		return nil, nil
	}
	details := map[string]interface{}{
		"kind":            "session_restore_required",
		"recovery_action": "continue_from_history",
		"reason":          reason,
		"session_id":      sessionID,
	}
	if generationer, ok := reasoner.(interface{ RecoveryGeneration() int64 }); ok {
		if generation := generationer.RecoveryGeneration(); generation > 0 {
			details["generation"] = generation
		}
	}
	if identity, ok := reasoner.(interface {
		RecoveryBlockID() string
		RecoveryIncarnationID() string
	}); ok {
		if blockID := identity.RecoveryBlockID(); blockID != "" {
			details["block_id"] = blockID
		}
		if incarnationID := identity.RecoveryIncarnationID(); incarnationID != "" {
			details["incarnation_id"] = incarnationID
		}
	}
	return ws.NewError(
		msg.ID,
		msg.Action,
		ws.ErrorCodeConflict,
		"Session continuity requires explicit history continuation.",
		details,
	)
}

func taskArchivedConflictResponse(msg *ws.Message, err error) (*ws.Message, error) {
	if !errors.Is(err, executor.ErrTaskArchived) {
		return nil, nil
	}
	return ws.NewError(
		msg.ID,
		msg.Action,
		ws.ErrorCodeConflict,
		"Task is archived. Unarchive it before recovering this session.",
		map[string]interface{}{"kind": "task_archived"},
	)
}

// sessionRecoveryFailureResponse exposes only safe causes already correlated to
// the failed recovery attempt. A generic readiness wrapper keeps its message.
func sessionRecoveryFailureResponse(msg *ws.Message, err error, sessionID string) (*ws.Message, error) {
	causes, ok := orchestrator.RecoveryFailureCauses(err)
	if !ok {
		return nil, nil
	}
	details := map[string]interface{}{
		"kind":       "session_recovery_failed",
		"session_id": sessionID,
		"causes":     causes,
	}
	if identity, found := orchestrator.RecoveryFailureIdentity(err); found && identity.ErrorStamp != "" {
		details["error_stamp"] = identity.ErrorStamp
	}
	return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to recover session: "+err.Error(), details)
}

// wsRecoverSession recovers a session by id (resume or fresh start).
func (h *Handlers) wsRecoverSession(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req wsRecoverSessionRequest
	if err := msg.ParsePayload(&req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	if req.TaskID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "task_id is required", nil)
	}
	if req.SessionID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "session_id is required", nil)
	}
	if req.SettingsPolicy != executor.ResumeSettingsPolicyStrict &&
		req.SettingsPolicy != executor.ResumeSettingsPolicyProviderRestored {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "unsupported session recovery settings policy", nil)
	}
	if req.SettingsPolicy == executor.ResumeSettingsPolicyProviderRestored && req.Action != "resume" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "provider-restored settings policy requires the explicit resume action", nil)
	}
	// Cancel an in-progress transient provider retry loop and surface
	// the manual recovery banner. Distinct from resume/fresh_start: it does not
	// relaunch the agent, it stops the backoff timer.
	if req.Action == "cancel_retry" {
		cancelled := h.service.CancelTransientRetry(ctx, req.TaskID, req.SessionID)
		return ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{"cancelled": cancelled})
	}

	if req.Action == "resume_interrupted" || len(req.InterruptedResume) > 0 {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "interrupted session recovery is no longer supported", nil)
	}
	if req.Action == "retry_connection" {
		resp, err := h.service.RetrySessionDelivery(ctx, req.TaskID, req.SessionID)
		if err != nil {
			h.logger.Error("failed to reconnect session delivery",
				zap.String("task_id", req.TaskID),
				zap.String("session_id", req.SessionID),
				zap.Error(err))
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to reconnect session delivery: "+err.Error(), nil)
		}
		return ws.NewResponse(msg.ID, msg.Action, resp)
	}

	if req.Action != "resume" && req.Action != "resume_new_branch" && req.Action != "fresh_start" && req.Action != "runtime_retry" && req.Action != "relocate_and_resume" && req.Action != "repair_workspace_inventory" && req.Action != "continue_from_history" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "unsupported session recovery action", nil)
	}
	if req.Action == "relocate_and_resume" && req.ErrorStamp == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "error_stamp is required for managed clone recovery", nil)
	}
	if req.Action == "repair_workspace_inventory" && strings.TrimSpace(req.IdempotencyKey) == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "idempotency_key is required for workspace inventory repair", nil)
	}

	resp, err := h.service.RecoverSessionWithOptions(ctx, req.TaskID, req.SessionID, req.Action, orchestrator.RecoverSessionOptions{
		InferenceClosureOperationID: req.InferenceClosureOperationID,
		IdempotencyKey:              strings.TrimSpace(req.IdempotencyKey),
		SettingsPolicy:              req.SettingsPolicy,
		ErrorStamp:                  req.ErrorStamp,
	})
	if err != nil {
		if recoveryResponse, responseErr := managedCloneRelocationConflictResponse(msg, err); recoveryResponse != nil || responseErr != nil {
			return recoveryResponse, responseErr
		}
		if recoveryResponse, responseErr := recoveryInspectionConflictResponse(msg, err); recoveryResponse != nil || responseErr != nil {
			return recoveryResponse, responseErr
		}
		if recoveryResponse, responseErr := taskArchivedConflictResponse(msg, err); recoveryResponse != nil || responseErr != nil {
			return recoveryResponse, responseErr
		}
		if recoveryResponse, responseErr := branchRecoveryConflictResponse(msg, err); recoveryResponse != nil || responseErr != nil {
			return recoveryResponse, responseErr
		}
		if guardResponse, responseErr := sessionRecoveryGuardConflictResponse(msg, err); guardResponse != nil || responseErr != nil {
			return guardResponse, responseErr
		}
		if recoveryResponse, responseErr := runtimeCleanupFailureResponse(msg, err, req.SessionID); recoveryResponse != nil || responseErr != nil {
			return recoveryResponse, responseErr
		}
		if recoveryResponse, responseErr := restoreRequiredRecoveryResponse(msg, err, req.SessionID); recoveryResponse != nil || responseErr != nil {
			return recoveryResponse, responseErr
		}
		if recoveryResponse, responseErr := sessionRecoveryFailureResponse(msg, err, req.SessionID); recoveryResponse != nil || responseErr != nil {
			h.logger.Error("failed to recover session",
				zap.String("task_id", req.TaskID),
				zap.String("session_id", req.SessionID),
				zap.String("action", req.Action),
				zap.Error(err))
			return recoveryResponse, responseErr
		}
		h.logger.Error("failed to recover session",
			zap.String("task_id", req.TaskID),
			zap.String("session_id", req.SessionID),
			zap.String("action", req.Action),
			zap.Error(err))
		if errors.Is(err, models.ErrWorkspaceInventoryRecoveryInvalid) {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "Workspace inventory repair request is invalid", nil)
		}
		if errors.Is(err, models.ErrWorkspaceInventoryRecoveryConflict) ||
			errors.Is(err, models.ErrWorkspaceInventoryRecoveryIdempotencyConflict) {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict, "Workspace inventory repair could not prove an exclusive preserved checkout", nil)
		}
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to recover session: "+err.Error(), nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, resp)
}

// wsRecoverTaskLaunch applies one task-scoped launch recovery action. The
// service authorizes task_id before it reads the task, session, repository, or
// workflow rows named by the request.
func (h *Handlers) wsRecoverTaskLaunch(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req orchestrator.TaskLaunchRecoveryRequest
	if err := msg.ParsePayload(&req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	if req.TaskID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "task_id is required", nil)
	}
	if req.Action == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "action is required", nil)
	}
	if req.ErrorStamp == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "error_stamp is required", nil)
	}
	if req.Action != "mark_review_done" && req.Action != "retry_launch" && req.TaskRepositoryID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "task_repository_id is required for branch recovery", nil)
	}
	if req.Action == "pick_base_branch" && req.BaseBranch == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "base_branch is required for branch selection", nil)
	}

	response, err := h.service.RecoverTaskLaunch(ctx, &req)
	if err != nil {
		h.logger.Error("failed to recover task launch",
			zap.String("task_id", req.TaskID),
			zap.String("session_id", req.SessionID),
			zap.String("action", req.Action),
			zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, err.Error(), nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, response)
}

type wsStopTaskRequest struct {
	TaskID string `json:"task_id"`
	Reason string `json:"reason,omitempty"`
	Force  bool   `json:"force,omitempty"`
}

// wsStopTask stops the agent running for a task.
func (h *Handlers) wsStopTask(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req wsStopTaskRequest
	if err := msg.ParsePayload(&req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	if req.TaskID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "task_id is required", nil)
	}

	reason := req.Reason
	if reason == "" {
		reason = "stopped via API"
	}
	if err := h.service.StopTask(ctx, req.TaskID, reason, req.Force); err != nil {
		h.logger.Error("failed to stop task", zap.String("task_id", req.TaskID), zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to stop task: "+err.Error(), nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, dto.SuccessResponse{Success: true})
}

type wsPermissionRespondRequest struct {
	TaskID    string `json:"task_id"`
	SessionID string `json:"session_id"`
	RequestID string `json:"request_id"`
	PendingID string `json:"pending_id"`
	OptionID  string `json:"option_id,omitempty"`
	Cancelled bool   `json:"cancelled,omitempty"`
	// Rejected is true when the user explicitly clicked Deny. Distinct from
	// Cancelled (user dismissed the dialog) so the backend can persist
	// "rejected" status without triggering the cancellation event path.
	Rejected bool `json:"rejected,omitempty"`
}

// wsRespondToPermission forwards the user's permission decision.
func (h *Handlers) wsRespondToPermission(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req wsPermissionRespondRequest
	if err := msg.ParsePayload(&req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	if req.SessionID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "session_id is required", nil)
	}
	if req.TaskID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "task_id is required", nil)
	}
	if req.RequestID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "request_id is required", nil)
	}
	if req.PendingID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "pending_id is required", nil)
	}
	if !req.Cancelled && req.OptionID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "option_id is required when not cancelled", nil)
	}

	h.logger.Info("responding to permission request",
		zap.String("session_id", req.SessionID),
		zap.String("pending_id", req.PendingID),
		zap.String("option_id", req.OptionID),
		zap.Bool("cancelled", req.Cancelled),
		zap.Bool("rejected", req.Rejected))

	if err := h.service.RespondToPermission(ctx, req.TaskID, req.SessionID, req.RequestID, req.PendingID, req.OptionID, req.Cancelled, req.Rejected); err != nil {
		h.logger.Error("failed to respond to permission", zap.String("session_id", req.SessionID), zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to respond to permission: "+err.Error(), nil)
	}
	resp := dto.PermissionRespondResponse{
		Success:   true,
		SessionID: req.SessionID,
		PendingID: req.PendingID,
	}
	return ws.NewResponse(msg.ID, msg.Action, resp)
}

type wsCheckSessionAssociationRequest struct {
	TaskID    string `json:"task_id"`
	SessionID string `json:"session_id"`
}

// wsCheckSessionAssociation is the shared body for the "check session has a
// linked PR/MR" WS handlers (github.check_session_pr, gitlab.check_session_mr).
// The two providers differ only in which Service method answers the check and
// the label used in logs/errors.
func (h *Handlers) wsCheckSessionAssociation(
	ctx context.Context, msg *ws.Message, req wsCheckSessionAssociationRequest,
	check func(context.Context, string, string) (bool, error), label string,
) (*ws.Message, error) {
	if req.TaskID == "" || req.SessionID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "task_id and session_id are required", nil)
	}

	found, err := check(ctx, req.TaskID, req.SessionID)
	if err != nil {
		h.logger.Error("failed to check "+label,
			zap.String("task_id", req.TaskID),
			zap.String("session_id", req.SessionID),
			zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to check "+label, nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, map[string]bool{"found": found})
}

// wsCheckSessionPR refreshes the PR association for a session.
func (h *Handlers) wsCheckSessionPR(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req wsCheckSessionAssociationRequest
	if err := msg.ParsePayload(&req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	return h.wsCheckSessionAssociation(ctx, msg, req, h.service.CheckSessionPR, "session PR")
}

// wsCheckSessionMR refreshes the MR association for a session.
func (h *Handlers) wsCheckSessionMR(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req wsCheckSessionAssociationRequest
	if err := msg.ParsePayload(&req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	return h.wsCheckSessionAssociation(ctx, msg, req, h.service.CheckSessionMR, "session MR")
}

type wsGetTaskSessionStatusRequest struct {
	TaskID        string `json:"task_id"`
	TaskSessionID string `json:"session_id"`
}

// wsGetTaskSessionStatus returns a task session's detailed status.
func (h *Handlers) wsGetTaskSessionStatus(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req wsGetTaskSessionStatusRequest
	if err := msg.ParsePayload(&req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid request payload", nil)
	}

	if req.TaskID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "task_id is required", nil)
	}
	if req.TaskSessionID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "session_id is required", nil)
	}

	// Service returns dto.TaskSessionStatusResponse directly
	resp, err := h.service.GetTaskSessionStatus(ctx, req.TaskID, req.TaskSessionID)
	if err != nil {
		h.logger.Error("failed to get task session status",
			zap.String("task_id", req.TaskID),
			zap.String("session_id", req.TaskSessionID),
			zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to get task session status: "+err.Error(), nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, resp)
}

type wsSessionActionRequest struct {
	InferenceClosureOperationID string `json:"inference_closure_operation_id,omitempty"`
	CloseInferenceForRestart    bool   `json:"close_inference_for_restart,omitempty"`
	AwaitTerminal               bool   `json:"await_terminal,omitempty"`
	ExpectedExecutionID         string `json:"expected_execution_id,omitempty"`
	SessionID                   string `json:"session_id"`
	Reason                      string `json:"reason,omitempty"`
	Force                       bool   `json:"force,omitempty"`
}

// parseSessionAction parses a session-scoped action request, returning an error message on failure.
func (h *Handlers) parseSessionAction(msg *ws.Message) (*wsSessionActionRequest, *ws.Message) {
	var req wsSessionActionRequest
	if err := msg.ParsePayload(&req); err != nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
		return nil, resp
	}
	if req.SessionID == "" {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "session_id is required", nil)
		return nil, resp
	}
	return &req, nil
}

// wsStopSession stops a session's agent.
func (h *Handlers) wsStopSession(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	req, errResp := h.parseSessionAction(msg)
	if errResp != nil {
		return errResp, nil
	}
	reason := req.Reason
	if reason == "" {
		reason = "stopped via API"
	}
	if req.CloseInferenceForRestart {
		return h.wsStopForRestart(ctx, msg, req, reason)
	}
	if req.InferenceClosureOperationID != "" {
		if req.Force || !req.AwaitTerminal || req.ExpectedExecutionID == "" {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "inference closure requires await_terminal, expected_execution_id and force=false", nil)
		}
		result, err := h.service.StopSessionForInferenceClosure(ctx, req.SessionID, req.ExpectedExecutionID, req.InferenceClosureOperationID)
		if err != nil {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict, err.Error(), map[string]any{"closure": result.PublicStatus()})
		}
		return ws.NewResponse(msg.ID, msg.Action, result.PublicStatus())
	}
	if req.AwaitTerminal {
		if req.Force || req.ExpectedExecutionID == "" {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "awaited stop requires expected_execution_id and force=false", nil)
		}
		result, err := h.service.StopSessionAwaited(ctx, req.SessionID, req.ExpectedExecutionID, reason)
		if err != nil {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Awaited stop incomplete: "+err.Error(), map[string]any{"stop_result": result})
		}
		return ws.NewResponse(msg.ID, msg.Action, result)
	}
	if err := h.service.StopSession(ctx, req.SessionID, reason, req.Force); err != nil {
		h.logger.Error("failed to stop session", zap.String("session_id", req.SessionID), zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to stop session: "+err.Error(), nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, dto.SuccessResponse{Success: true})
}

func (h *Handlers) wsStopForRestart(ctx context.Context, msg *ws.Message, req *wsSessionActionRequest, reason string) (*ws.Message, error) {
	if req.Force || req.AwaitTerminal || req.InferenceClosureOperationID != "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "invalid restart stop options", nil)
	}
	result, handled, err := h.service.StopForRestart(ctx, req.SessionID, reason)
	if err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict, err.Error(), map[string]any{"closure": result.PublicStatus()})
	}
	if !handled {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "restart stop was not handled", nil)
	}
	if result == nil {
		return ws.NewResponse(msg.ID, msg.Action, dto.SuccessResponse{Success: true})
	}
	return ws.NewResponse(msg.ID, msg.Action, result.PublicStatus())
}

// wsDeleteSession deletes a session.
func (h *Handlers) wsDeleteSession(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	req, errResp := h.parseSessionAction(msg)
	if errResp != nil {
		return errResp, nil
	}
	if err := h.service.DeleteSession(ctx, req.SessionID); err != nil {
		h.logger.Error("failed to delete session", zap.String("session_id", req.SessionID), zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to delete session: "+err.Error(), nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, dto.SuccessResponse{Success: true})
}

// wsSetPrimarySession marks a session as the task's primary session.
func (h *Handlers) wsSetPrimarySession(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	req, errResp := h.parseSessionAction(msg)
	if errResp != nil {
		return errResp, nil
	}
	if err := h.service.SetPrimarySession(ctx, req.SessionID); err != nil {
		h.logger.Error("failed to set primary session", zap.String("session_id", req.SessionID), zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to set primary session: "+err.Error(), nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, dto.SuccessResponse{Success: true})
}

type wsRenameSessionRequest struct {
	SessionID string `json:"session_id"`
	Name      string `json:"name"`
}

// wsRenameSession renames a session.
func (h *Handlers) wsRenameSession(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req wsRenameSessionRequest
	if err := msg.ParsePayload(&req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	if req.SessionID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "session_id is required", nil)
	}
	if err := h.service.RenameSession(ctx, req.SessionID, req.Name); err != nil {
		h.logger.Error("failed to rename session", zap.String("session_id", req.SessionID), zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to rename session: "+err.Error(), nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, dto.SuccessResponse{Success: true})
}

type wsCancelAgentRequest struct {
	SessionID string `json:"session_id"`
}

// wsCancelAgent cancels the in-flight agent turn.
func (h *Handlers) wsCancelAgent(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var req wsCancelAgentRequest
	if err := msg.ParsePayload(&req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	if req.SessionID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, "session_id is required", nil)
	}

	h.logger.Info("cancelling agent turn",
		zap.String("session_id", req.SessionID))

	if err := h.service.CancelAgent(ctx, req.SessionID); err != nil {
		h.logger.Error("failed to cancel agent", zap.String("session_id", req.SessionID), zap.Error(err))
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "Failed to cancel agent: "+err.Error(), nil)
	}
	resp := dto.CancelAgentResponse{
		Success:   true,
		SessionID: req.SessionID,
	}
	return ws.NewResponse(msg.ID, msg.Action, resp)
}
