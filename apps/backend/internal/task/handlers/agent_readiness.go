package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/environmentsetup"
	ws "github.com/kandev/kandev/pkg/websocket"
)

// AgentReadinessEvaluator evaluates the starting agent and fixed workflow
// agents for a draft task selection. Implemented by *environmentsetup.Service.
type AgentReadinessEvaluator interface {
	EvaluateReadiness(ctx context.Context, req environmentsetup.ReadinessRequest) (*environmentsetup.ReadinessResponse, error)
}

// SetAgentReadinessEvaluator wires the readiness gate used by interactive
// create-and-start requests (HTTP and WebSocket).
func (h *TaskHandlers) SetAgentReadinessEvaluator(evaluator AgentReadinessEvaluator) {
	h.agentReadiness = evaluator
}

// AgentReadinessBlockedError carries the evaluated agents for a blocked start.
type AgentReadinessBlockedError struct {
	Response *environmentsetup.ReadinessResponse
	Message  string
}

func (e *AgentReadinessBlockedError) Error() string {
	if e == nil {
		return "agent credentials are missing"
	}
	return e.Message
}

// checkCreateStartReadiness gates interactive create-and-start requests. It
// returns nil when the feature is off, when the request does not start
// immediately, or when every selected agent has usable credentials. Warnings
// never block.
func (h *TaskHandlers) checkCreateStartReadiness(
	ctx context.Context,
	workspaceID, workflowID, agentProfileID, executorProfileID, executorID string,
	overrides map[string]string,
) *AgentReadinessBlockedError {
	if h.agentReadiness == nil ||
		(strings.TrimSpace(workflowID) == "" && strings.TrimSpace(agentProfileID) == "") ||
		strings.TrimSpace(workspaceID) == "" {
		return nil
	}
	response, err := h.agentReadiness.EvaluateReadiness(ctx, environmentsetup.ReadinessRequest{
		WorkspaceID:            workspaceID,
		WorkflowID:             workflowID,
		AgentProfileID:         agentProfileID,
		WorkflowAgentOverrides: overrides,
		ExecutorProfileID:      executorProfileID,
		ExecutorID:             executorID,
	})
	if err != nil {
		if errors.Is(err, environmentsetup.ErrFeatureDisabled) || errors.Is(err, environmentsetup.ErrInvalidInput) {
			return nil
		}
		return &AgentReadinessBlockedError{
			Response: &environmentsetup.ReadinessResponse{Agents: []environmentsetup.AgentReadiness{}},
			Message:  "Could not verify agent credentials on this remote profile. Try again or add credentials.",
		}
	}
	if response == nil || !response.Blocked {
		return nil
	}
	for _, agent := range response.Agents {
		if !agent.Blocked {
			continue
		}
		name := agent.AgentName
		if name == "" {
			name = agent.AgentProfileID
		}
		steps := strings.Join(agent.StepNames, ", ")
		if steps == "" {
			steps = "task start"
		}
		return &AgentReadinessBlockedError{
			Response: response,
			Message:  fmt.Sprintf("%s has no usable credentials on this remote profile (used by: %s)", name, steps),
		}
	}
	return nil
}

func writeAgentReadinessBlockedHTTP(c *gin.Context, blocked *AgentReadinessBlockedError) {
	payload := gin.H{
		"error":      blocked.Message,
		"code":       "agent_credentials_missing",
		"error_code": "agent_credentials_missing",
		"agents":     blocked.Response.Agents,
	}
	c.JSON(http.StatusConflict, payload)
}

func agentReadinessBlockedWS(msg *ws.Message, blocked *AgentReadinessBlockedError) (*ws.Message, error) {
	details := map[string]interface{}{
		"code":   "agent_credentials_missing",
		"agents": blocked.Response.Agents,
	}
	return ws.NewError(msg.ID, msg.Action, "AGENT_CREDENTIALS_MISSING", blocked.Message, details)
}
