package handlers

import (
	"context"
	"encoding/json"
	"testing"

	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHandleImportWorkflow_RejectsInvalidCompletionMoveBeforeAnyCreate(t *testing.T) {
	h, provider, repo := setupImportHandlers(t)
	const document = `version: 4
type: kandev_workflow
workflows:
  - name: Valid
    steps:
      - name: Start
        position: 0
        complete_task_on_enter: false
  - name: Invalid
    steps:
      - name: Review
        position: 0
        complete_task_on_enter: false
        completion_conditions: {version: 1, state: ready}
        events:
          on_turn_complete:
            - type: move_to_step
              config: {step_position: 0}
            - type: move_to_next
      - name: Done
        position: 1
        complete_task_on_enter: false
`
	ctx := context.Background()
	msg := makeWSMessage(t, ws.ActionMCPImportWorkflow, map[string]string{"workspace_id": "ws-1", "document": document})
	response, err := h.handleImportWorkflow(ctx, msg)
	require.NoError(t, err)

	workflows, err := provider.ListWorkflows(ctx, "ws-1", true)
	require.NoError(t, err)
	steps, err := repo.ListStepsByWorkflow(ctx, "wf-Valid")
	require.NoError(t, err)
	assert.Empty(t, workflows)
	assert.Empty(t, steps)
	require.NotNil(t, response)
	assert.Equal(t, ws.MessageTypeError, response.Type)
	var payload ws.ErrorPayload
	require.NoError(t, json.Unmarshal(response.Payload, &payload))
	assert.Equal(t, ws.ErrorCodeValidation, payload.Code)
	assert.Contains(t, payload.Message, "workflow 1 step 0: invalid completion_conditions")
}
