package controller

import (
	"context"

	agentruntime "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/routingerr"
	"github.com/kdlbs/kandev/apps/backend/internal/utility/dto"
	"github.com/kdlbs/kandev/apps/backend/internal/utility/models"
	"github.com/kdlbs/kandev/apps/backend/internal/utility/service"
	"github.com/kdlbs/kandev/apps/backend/internal/utility/template"
)

// Controller handles utility agent operations.
type Controller struct {
	svc *service.Service
}

// NewController creates a new utility agent controller.
func NewController(svc *service.Service) *Controller {
	return &Controller{svc: svc}
}

// ListAgents returns all utility agents.
func (c *Controller) ListAgents(ctx context.Context) (*dto.UtilityAgentsResponse, error) {
	agents, err := c.svc.ListAgents(ctx)
	if err != nil {
		return nil, err
	}

	dtos := make([]dto.UtilityAgentDTO, 0, len(agents))
	for _, agent := range agents {
		dtos = append(dtos, dto.FromUtilityAgent(agent))
	}

	return &dto.UtilityAgentsResponse{Agents: dtos}, nil
}

// GetAgent returns a utility agent by ID.
func (c *Controller) GetAgent(ctx context.Context, id string) (*dto.UtilityAgentDTO, error) {
	agent, err := c.svc.GetAgentByID(ctx, id)
	if err != nil {
		return nil, err
	}
	result := dto.FromUtilityAgent(agent)
	return &result, nil
}

// CreateAgent creates a new utility agent.
func (c *Controller) CreateAgent(ctx context.Context, req dto.CreateUtilityAgentRequest) (*dto.UtilityAgentDTO, error) {
	agent, err := c.svc.CreateAgent(
		ctx,
		req.Name,
		req.Description,
		req.Prompt,
		req.AgentID,
		req.Model,
		req.AgentProfileID,
		req.ProfileBindingState,
	)
	if err != nil {
		return nil, err
	}
	result := dto.FromUtilityAgent(agent)
	return &result, nil
}

// UpdateAgent updates an existing utility agent.
func (c *Controller) UpdateAgent(ctx context.Context, id string, req dto.UpdateUtilityAgentRequest) (*dto.UtilityAgentDTO, error) {
	agent, err := c.svc.UpdateAgent(
		ctx,
		id,
		req.Name,
		req.Description,
		req.Prompt,
		req.AgentID,
		req.Model,
		req.AgentProfileID,
		req.ProfileBindingState,
		req.Enabled,
	)
	if err != nil {
		return nil, err
	}
	result := dto.FromUtilityAgent(agent)
	return &result, nil
}

// DeleteAgent deletes a utility agent.
func (c *Controller) DeleteAgent(ctx context.Context, id string) error {
	return c.svc.DeleteAgent(ctx, id)
}

// GetTemplateVariables returns the available template variables.
func (c *Controller) GetTemplateVariables(ctx context.Context) *dto.TemplateVariablesResponse {
	return &dto.TemplateVariablesResponse{
		Variables: c.svc.GetAvailableVariables(),
	}
}

// PreparePromptRequest prepares a prompt request by resolving the template.
// If defaults is provided and the utility agent has no model, the default
// agent/model pair is used.
func (c *Controller) PreparePromptRequest(ctx context.Context, req dto.ExecutePromptRequest, defaults *service.DefaultUtilitySettings, sessionless bool) (*service.PromptRequest, error) {
	tmplCtx := &template.Context{
		GitDiff:             truncateContext(req.GitDiff, MaxGitDiffBytes),
		CommitLog:           truncateContext(req.CommitLog, MaxCommitLogBytes),
		ChangedFiles:        truncateContext(req.ChangedFiles, MaxChangedFilesBytes),
		DiffSummary:         req.DiffSummary,
		BranchName:          req.BranchName,
		BaseBranch:          req.BaseBranch,
		TaskTitle:           req.TaskTitle,
		TaskDescription:     truncateContext(req.TaskDescription, MaxTaskDescriptionBytes),
		SessionID:           req.SessionID,
		UserPrompt:          req.UserPrompt,
		ConversationHistory: truncateConversationHistory(req.ConversationHistory),
	}
	return c.svc.PreparePromptCall(ctx, req.UtilityAgentID, tmplCtx, defaults, sessionless)
}

// CreateCall creates a call record for tracking.
func (c *Controller) CreateCall(ctx context.Context, utilityID, sessionID, resolvedPrompt, model, profileID string, executionProfileID ...string) (string, error) {
	var call *models.UtilityAgentCall
	var err error
	if len(executionProfileID) > 0 && executionProfileID[0] != "" {
		call, err = c.svc.CreateCallWithExecutionProfile(ctx, utilityID, sessionID, resolvedPrompt, model, profileID, executionProfileID[0])
	} else {
		call, err = c.svc.CreateCall(ctx, utilityID, sessionID, resolvedPrompt, model, profileID)
	}
	if err != nil {
		return "", err
	}
	return call.ID, nil
}

// CompleteCall marks a call as completed.
func (c *Controller) CompleteCall(ctx context.Context, callID, response string, promptTokens, responseTokens, durationMs int) error {
	return c.svc.CompleteCall(ctx, callID, response, promptTokens, responseTokens, durationMs)
}

// FailCall marks a call as failed.
func (c *Controller) FailCall(ctx context.Context, callID, errorMessage string, durationMs int) error {
	return c.svc.FailCall(ctx, callID, errorMessage, durationMs)
}

// CancelCall marks a call as cancelled by the client.
func (c *Controller) CancelCall(ctx context.Context, callID string, durationMs int) error {
	return c.svc.CancelCall(ctx, callID, durationMs)
}

// SetCallExecutionProfile updates the concrete route attribution for a call.
func (c *Controller) SetCallExecutionProfile(ctx context.Context, callID, executionProfileID string) error {
	return c.svc.SetCallExecutionProfile(ctx, callID, executionProfileID)
}

// ResolveExecutionAfterFailure advances a shared dynamic route after a
// classified pre-result utility failure.
func (c *Controller) ResolveExecutionAfterFailure(
	ctx context.Context,
	sessionID, profileID, currentExecutionProfileID string,
	expectedGeneration int64,
	failure *routingerr.Error,
) (agentruntime.ProfileExecution, error) {
	return c.svc.ResolveExecutionAfterFailure(ctx, sessionID, profileID, currentExecutionProfileID, expectedGeneration, failure)
}

func (c *Controller) ResumePendingRoute(ctx context.Context, sessionID string, generation int64) (agentruntime.ProfileExecution, error) {
	return c.svc.ResumePendingRoute(ctx, sessionID, generation)
}

// ListCalls returns the call history for a utility agent.
func (c *Controller) ListCalls(ctx context.Context, utilityID string, limit int) (*dto.UtilityAgentCallsResponse, error) {
	calls, err := c.svc.ListCalls(ctx, utilityID, limit)
	if err != nil {
		return nil, err
	}

	dtos := make([]dto.UtilityAgentCallDTO, 0, len(calls))
	for _, call := range calls {
		dtos = append(dtos, dto.FromUtilityAgentCall(call))
	}

	return &dto.UtilityAgentCallsResponse{Calls: dtos}, nil
}
