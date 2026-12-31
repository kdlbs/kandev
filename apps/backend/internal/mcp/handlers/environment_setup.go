package handlers

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/kandev/kandev/internal/environmentsetup"
	mcpscope "github.com/kandev/kandev/internal/mcp/scope"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	ws "github.com/kandev/kandev/pkg/websocket"
)

type environmentSetupService interface {
	SubmitProposal(ctx context.Context, taskID, sessionID string, input environmentsetup.ProposalInput) (*environmentsetup.RevisionView, error)
	GetTaskEnvironmentSetup(ctx context.Context, taskID, sessionID string) (*environmentsetup.TaskEnvironmentSetupView, error)
}

// SetEnvironmentSetupService wires the environment setup proposal boundary.
func (h *Handlers) SetEnvironmentSetupService(svc *environmentsetup.Service) {
	if svc == nil {
		h.environmentSetup = nil
		return
	}
	h.environmentSetup = svc
}

func (h *Handlers) registerEnvironmentSetupHandlers(d mcpActionRegistrar) {
	if h.environmentSetup == nil {
		return
	}
	d.RegisterFunc(ws.ActionMCPProposeEnvironmentSetup, h.handleProposeEnvironmentSetup)
	d.RegisterFunc(ws.ActionMCPGetEnvironmentSetup, h.handleGetEnvironmentSetup)
}

func (h *Handlers) handleGetEnvironmentSetup(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	principal, ok := mcpscope.PrincipalFromContext(ctx)
	if !ok || principal.CallerTaskID == "" || principal.CallerSessionID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeForbidden, "environment setup capability is unavailable for this session", nil)
	}
	view, err := h.environmentSetup.GetTaskEnvironmentSetup(ctx, principal.CallerTaskID, principal.CallerSessionID)
	if err != nil {
		code := ws.ErrorCodeValidation
		if errors.Is(err, environmentsetup.ErrNotFound) {
			code = ws.ErrorCodeUnknownAction
		}
		return ws.NewError(msg.ID, msg.Action, code, err.Error(), nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, view)
}

func (h *Handlers) handleProposeEnvironmentSetup(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	principal, ok := mcpscope.PrincipalFromContext(ctx)
	if !ok || principal.CallerTaskID == "" || principal.CallerSessionID == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeForbidden, "proposal capability is unavailable for this session", nil)
	}
	var req struct {
		TaskID          string                                     `json:"task_id"`
		SessionID       string                                     `json:"session_id"`
		Summary         string                                     `json:"summary"`
		SharedScript    string                                     `json:"shared_script"`
		PrepareScript   *string                                    `json:"prepare_script"`
		Repositories    []environmentsetup.ProposalRepositoryInput `json:"repositories"`
		RequiredSecrets []struct {
			Key     string `json:"key"`
			Purpose string `json:"purpose"`
		} `json:"required_secrets"`
	}
	if err := json.Unmarshal(msg.Payload, &req); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
	}
	if (req.TaskID != "" && req.TaskID != principal.CallerTaskID) ||
		(req.SessionID != "" && req.SessionID != principal.CallerSessionID) {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeUnknownAction, "environment setup tool is not available in this execution", nil)
	}
	input := environmentsetup.ProposalInput{
		Summary:       req.Summary,
		SharedScript:  req.SharedScript,
		PrepareScript: req.PrepareScript,
		Repositories:  req.Repositories,
	}
	for _, secret := range req.RequiredSecrets {
		input.RequiredSecrets = append(input.RequiredSecrets, taskmodels.EnvironmentSetupRequiredSecret{
			Key: secret.Key, Purpose: secret.Purpose,
		})
	}
	view, err := h.environmentSetup.SubmitProposal(ctx, principal.CallerTaskID, principal.CallerSessionID, input)
	if err != nil {
		code := ws.ErrorCodeValidation
		if errors.Is(err, environmentsetup.ErrNotFound) {
			code = ws.ErrorCodeUnknownAction
		} else if errors.Is(err, taskmodels.ErrEnvironmentSetupRevisionChanged) ||
			errors.Is(err, taskmodels.ErrEnvironmentSetupActiveRevisionChanged) {
			code = "revision_changed"
		} else if errors.Is(err, taskmodels.ErrEnvironmentSetupRunActive) {
			code = "run_active"
		} else if errors.Is(err, taskmodels.ErrEnvironmentSetupCheckRunning) {
			code = "check_running"
		} else if errors.Is(err, taskmodels.ErrEnvironmentSetupProposalOpen) {
			code = "proposal_open"
		}
		return ws.NewError(msg.ID, msg.Action, code, err.Error(), nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{
		"revision_id": view.ID,
		"status":      "awaiting_review",
	})
}
