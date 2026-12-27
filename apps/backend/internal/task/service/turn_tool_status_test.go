package service

import (
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-002.3
func TestCompleteTurnKeepsCancelledToolCall(t *testing.T) {
	for reported, stored := range map[string]string{"cancelled": "cancelled", "in_progress": "complete"} {
		t.Run(reported, func(t *testing.T) {
			svc, _, repo := newMessageTestService(t)
			seedMessage(t, repo, &models.Message{
				ID: "msg-1", Type: models.MessageTypeToolCall, Content: "Check the build",
				Metadata: map[string]interface{}{"tool_call_id": "call-1", "status": "pending"},
			})
			require.NoError(t, svc.UpdateToolCallMessageWithCreate(
				t.Context(), "sess-msg", "call-1", "", reported, "", "", nil, "task-msg", "turn-msg", "",
			))
			require.NoError(t, svc.CompleteTurn(t.Context(), "turn-msg"))
			message, err := repo.GetMessage(t.Context(), "msg-1")
			require.NoError(t, err)
			require.Equal(t, stored, message.Metadata["status"])
		})
	}
}
