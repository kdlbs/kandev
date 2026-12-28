package handlers

import (
	"encoding/json"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

func TestRichOutputPublicationReceiptScope(t *testing.T) {
	svc, repo := newTestTaskService(t)
	seedStepCompleteTarget(t, repo, "task", "session", "step-a", models.TaskSessionStateRunning)
	createStepCompleteRecoveryTurn(t, repo, "turn", "task", "session")
	ctx := t.Context()
	h := newStepCompleteHandler(t, svc, repo, &mcpRecordingEventBus{})
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{ID: "rich-output-test", TaskSessionID: "session", TaskID: "task", TurnID: "turn", AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeToolCall, Content: "Rich output", Metadata: map[string]any{"rich_output_digest": "stored"}}))
	for _, key := range []string{"", "task_id", "session_id", "workflow_invocation_id", "message_id"} {
		payload := map[string]any{"task_id": "task", "session_id": "session", "workflow_invocation_id": "turn", "message_id": "rich-output-test"}
		if key != "" {
			payload[key] = "other"
		}
		resp, err := h.handleRichOutputReceipt(ctx, makeWSMessage(t, ws.ActionMCPRichOutputReceipt, payload))
		require.NoError(t, err)
		var data map[string]bool
		require.NoError(t, json.Unmarshal(resp.Payload, &data))
		require.Equal(t, key == "", data["published"])
	}
}

func TestRichOutputPublicationCapabilityProbe(t *testing.T) {
	svc, repo := newTestTaskService(t)
	h := newStepCompleteHandler(t, svc, repo, &mcpRecordingEventBus{})
	response, err := h.handleRichOutputReceipt(t.Context(), makeWSMessage(t, ws.ActionMCPRichOutputReceipt, map[string]any{
		"task_id": "task", "session_id": "session", "capability_probe": true,
	}))
	require.NoError(t, err)
	var data struct {
		Supported bool `json:"supported"`
		Published bool `json:"published"`
	}
	require.NoError(t, json.Unmarshal(response.Payload, &data))
	require.True(t, data.Supported)
	require.False(t, data.Published)
}

func TestRichOutputContinuationReceipt(t *testing.T) {
	for _, changedOwner := range []bool{false, true} {
		f := newSelfStartedFixture(t)
		if changedOwner {
			f.commitRoute(t, 2)
		}
		turnID := f.wake(t, "text")
		require.NoError(t, f.repo.CreateMessage(t.Context(), &models.Message{
			ID: "rich-output-continuation", TaskSessionID: "session", TaskID: "task", TurnID: turnID,
			AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeToolCall, Content: "Rich output",
			Metadata: map[string]any{"rich_output_digest": "stored"},
		}))
		for _, invocation := range []string{selfStartedPrompt, "unrelated"} {
			resp, err := f.handlers.handleRichOutputReceipt(t.Context(), makeWSMessage(t, ws.ActionMCPRichOutputReceipt, map[string]any{
				"task_id": "task", "session_id": "session", "workflow_invocation_id": invocation, "message_id": "rich-output-continuation",
			}))
			require.NoError(t, err)
			var data map[string]bool
			require.NoError(t, json.Unmarshal(resp.Payload, &data))
			require.Equal(t, !changedOwner && invocation == selfStartedPrompt, data["published"])
		}
	}
}
