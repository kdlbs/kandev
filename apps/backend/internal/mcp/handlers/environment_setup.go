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
	Enabled() bool
	SubmitProposal(ctx context.Context, taskID, sessionID string, input environmentsetup.ProposalInput) (*environmentsetup.RevisionView, error)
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
	if h.environmentSetup == nil || !h.environmentSetup.Enabled() {
		return
	}
	d.RegisterFunc(ws.ActionMCPProposeEnvironmentSetup, h.handleProposeEnvironmentSetup)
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
		Summary:      req.Summary,
		SharedScript: req.SharedScript,
		Repositories: req.Repositories,
	}
	for _, secret := range req.RequiredSecrets {
		input.RequiredSecrets = append(input.RequiredSecrets, taskmodels.EnvironmentSetupRequiredSecret{
			Key: secret.Key, Purpose: secret.Purpose,
		})
	}
	view, err := h.environmentSetup.SubmitProposal(ctx, principal.CallerTaskID, principal.CallerSessionID, input)
	if err != nil {
		code := ws.ErrorCodeValidation
		if errors.Is(err, environmentsetup.ErrNotFound) || errors.Is(err, environmentsetup.ErrFeatureDisabled) {
			code = ws.ErrorCodeUnknownAction
		}
		return ws.NewError(msg.ID, msg.Action, code, err.Error(), nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{
		"revision_id": view.ID,
		"status":      "awaiting_review",
	})
}
