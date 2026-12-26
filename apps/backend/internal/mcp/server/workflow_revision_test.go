package mcp

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWorkflowRevision(t *testing.T) {
	t.Run("revision-1/message_tool_forwards_strict_workflow_message", func(t *testing.T) {
		backend := &testBackend{response: map[string]interface{}{
			"task_id": "target-task", "session_id": "target-session", "status": "queued",
		}}
		server := New(backend, "reviewer-session", "reviewer-task", 10005, newTestLogger(t), "", false, ModeTask)
		result := callToolContext(t, context.Background(), server, "message_task_kandev", map[string]interface{}{
			"task_id": "target-task", "prompt": "review complete", "operation_id": "rev-op-1",
			"workflow_message": map[string]any{
				"version": 1, "kind": "verdict", "request_id": "revreq_1",
				"candidate_ref": "revcand_1", "disposition": "pass",
			},
		})
		require.False(t, result.IsError)
		payload, ok := backend.lastPayload.(map[string]any)
		require.True(t, ok)
		message, ok := payload["workflow_message"].(map[string]any)
		require.True(t, ok)
		require.Equal(t, "verdict", message["kind"])
		require.Equal(t, "revcand_1", message["candidate_ref"])
		require.Equal(t, "reviewer-session", payload["sender_session_id"])
	})

	t.Run("revision-1/message_tool_rejects_unknown_fields_and_versions_before_backend", func(t *testing.T) {
		for _, workflowMessage := range []map[string]any{
			{
				"version": 1, "kind": "verdict", "request_id": "revreq_1",
				"candidate_ref": "revcand_1", "disposition": "pass", "unexpected": "forged",
			},
			{
				"version": 2, "kind": "verdict", "request_id": "revreq_1",
				"candidate_ref": "revcand_1", "disposition": "pass",
			},
		} {
			backend := &testBackend{response: map[string]interface{}{"status": "queued"}}
			server := New(backend, "reviewer-session", "reviewer-task", 10005, newTestLogger(t), "", false, ModeTask)
			result := callToolContext(t, context.Background(), server, "message_task_kandev", map[string]interface{}{
				"task_id": "target-task", "prompt": "review complete", "operation_id": "rev-op-bad",
				"workflow_message": workflowMessage,
			})
			require.True(t, result.IsError)
			require.Empty(t, backend.lastAction, "invalid workflow_message must be rejected before enqueue")
		}
	})

	t.Run("revision-1/step_complete_forwards_review_request_only_when_true", func(t *testing.T) {
		backend := &testBackend{response: map[string]interface{}{"accepted": true}}
		server := New(backend, "session-owner", "task-owner", 10005, newTestLogger(t), "", false, ModeTask)
		result := callToolContext(t, context.Background(), server, "step_complete_kandev", map[string]interface{}{
			"summary": "ready for review", "review_request": true,
		})
		require.False(t, result.IsError)
		payload, ok := backend.lastPayload.(map[string]any)
		require.True(t, ok)
		require.Equal(t, true, payload["review_request"])

		result = callToolContext(t, context.Background(), server, "step_complete_kandev", map[string]interface{}{
			"summary": "plain completion",
		})
		require.False(t, result.IsError)
		payload, ok = backend.lastPayload.(map[string]any)
		require.True(t, ok)
		require.NotContains(t, payload, "review_request")
	})
}
