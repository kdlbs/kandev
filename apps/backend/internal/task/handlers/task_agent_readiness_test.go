package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/environmentsetup"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeReadinessEvaluator struct {
	response *environmentsetup.ReadinessResponse
	err      error
	got      environmentsetup.ReadinessRequest
}

func (f *fakeReadinessEvaluator) EvaluateReadiness(_ context.Context, req environmentsetup.ReadinessRequest) (*environmentsetup.ReadinessResponse, error) {
	f.got = req
	return f.response, f.err
}

func TestCheckCreateStartReadinessBlocksMissingCredentialsAndAllowsWarnings(t *testing.T) {
	evaluator := &fakeReadinessEvaluator{}
	h := &TaskHandlers{agentReadiness: evaluator}

	if blocked := h.checkCreateStartReadiness(context.Background(), "ws", "wf", "agent", "profile", "executor", nil); blocked != nil {
		t.Fatalf("nil response blocked = %+v", blocked)
	}
	evaluator.response = &environmentsetup.ReadinessResponse{
		Blocked: true,
		Agents: []environmentsetup.AgentReadiness{{
			AgentProfileID: "agent-1", AgentName: "OpenCode", State: environmentsetup.ReadinessStateMissingCredentials,
			Blocked: true, StepNames: []string{"Review", "Verify"},
		}},
	}
	blocked := h.checkCreateStartReadiness(context.Background(), "ws", "wf", "agent-1", "profile-1", "executor-1", map[string]string{"a": "b"})
	require.NotNil(t, blocked)
	assert.Contains(t, blocked.Message, "OpenCode")
	assert.Contains(t, blocked.Message, "Review, Verify")
	assert.Equal(t, "profile-1", evaluator.got.ExecutorProfileID)
	assert.Equal(t, map[string]string{"a": "b"}, evaluator.got.WorkflowAgentOverrides)

	evaluator.response = &environmentsetup.ReadinessResponse{
		Agents: []environmentsetup.AgentReadiness{{AgentProfileID: "agent", State: environmentsetup.ReadinessStateStale, Warn: true}},
	}
	if blocked := h.checkCreateStartReadiness(context.Background(), "ws", "wf", "agent", "profile", "executor", nil); blocked != nil {
		t.Fatalf("warning must not block: %+v", blocked)
	}
	evaluator.err = environmentsetup.ErrInvalidInput
	if blocked := h.checkCreateStartReadiness(context.Background(), "ws", "wf", "agent", "profile", "executor", nil); blocked != nil {
		t.Fatalf("invalid readiness input must not block: %+v", blocked)
	}
	evaluator.err = errors.New("unexpected")
	blocked = h.checkCreateStartReadiness(context.Background(), "ws", "wf", "agent", "profile", "executor", nil)
	if blocked == nil || blocked.Response == nil {
		t.Fatalf("evaluation failure must block closed: %+v", blocked)
	}
	if len(blocked.Response.Agents) != 0 {
		t.Fatalf("evaluation failure response agents = %+v, want empty", blocked.Response.Agents)
	}
}

func TestCheckCreateStartReadinessEvaluatesFixedWorkflowAgentsWithoutStartingAgent(t *testing.T) {
	evaluator := &fakeReadinessEvaluator{
		response: &environmentsetup.ReadinessResponse{
			Blocked: true,
			Agents: []environmentsetup.AgentReadiness{{
				AgentProfileID: "workflow-agent", AgentName: "OpenCode", State: environmentsetup.ReadinessStateMissingCredentials,
				Blocked: true, StepNames: []string{"Review"},
			}},
		},
	}
	h := &TaskHandlers{agentReadiness: evaluator}
	blocked := h.checkCreateStartReadiness(context.Background(), "ws", "wf", "", "profile", "executor", nil)
	require.NotNil(t, blocked)
	assert.Equal(t, "", evaluator.got.AgentProfileID)
	assert.Equal(t, "wf", evaluator.got.WorkflowID)
	assert.Contains(t, blocked.Message, "OpenCode")
}

func TestCreateStartReadinessHTTPAndWSShape(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	blocked := &AgentReadinessBlockedError{
		Message: "OpenCode has no usable credentials",
		Response: &environmentsetup.ReadinessResponse{Blocked: true, Agents: []environmentsetup.AgentReadiness{{
			AgentProfileID: "agent", AgentName: "OpenCode", State: environmentsetup.ReadinessStateMissingCredentials, Blocked: true,
		}}},
	}
	writeAgentReadinessBlockedHTTP(c, blocked)
	assert.Equal(t, http.StatusConflict, recorder.Code)
	var payload struct {
		Code   string                            `json:"code"`
		Agents []environmentsetup.AgentReadiness `json:"agents"`
		Error  string                            `json:"error"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &payload))
	assert.Equal(t, "agent_credentials_missing", payload.Code)
	assert.Equal(t, "OpenCode has no usable credentials", payload.Error)
	require.Len(t, payload.Agents, 1)
	assert.Equal(t, "agent", payload.Agents[0].AgentProfileID)

	msg, err := agentReadinessBlockedWS(&ws.Message{ID: "m-1", Action: "task.create"}, blocked)
	require.NoError(t, err)
	assert.Equal(t, ws.MessageTypeError, msg.Type)
	assert.Contains(t, string(msg.Payload), "AGENT_CREDENTIALS_MISSING")
}
