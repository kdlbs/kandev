package handlers

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ws "github.com/kandev/kandev/pkg/websocket"
)

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-005.2
func TestHandleMoveTask_RejectsHumanOnlySessionOverrides(t *testing.T) {
	h := &Handlers{}
	msg := makeWSMessage(t, ws.ActionMCPMoveTask, map[string]interface{}{
		"task_id":          "task-1",
		"workflow_id":      "wf-1",
		"workflow_step_id": "step-2",
		"entry_options": map[string]interface{}{
			"instructions":     "handoff",
			"agent_profile_id": "profile-qa",
			"model":            "gpt-luna",
		},
	})

	resp, err := h.handleMoveTask(context.Background(), msg)
	require.NoError(t, err)
	assertWSError(t, resp, ws.ErrorCodeValidation)
	var payload ws.ErrorPayload
	require.NoError(t, json.Unmarshal(resp.Payload, &payload))
	assert.Contains(t, payload.Message, "agent_profile_id")
	assert.Contains(t, payload.Message, "model")
}
