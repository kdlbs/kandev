package handlers

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/clarification"
	mcporigin "github.com/kandev/kandev/internal/mcp/origin"
	"github.com/kandev/kandev/internal/task/models"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

type originCaptureMessageCreator struct {
	origin mcporigin.DeliveryOrigin
	ok     bool
	calls  int
}

func (c *originCaptureMessageCreator) CreateClarificationRequestMessages(
	ctx context.Context, _, _, _ string, _ []clarification.Question, _ string,
) ([]string, error) {
	c.calls++
	c.origin, c.ok = mcporigin.DeliveryOriginFromContext(ctx)
	return []string{"m-origin"}, nil
}

func TestHandleAskUserQuestionForwardsBridgeDeliveryOrigin(t *testing.T) {
	for _, tc := range []struct {
		name     string
		attached bool
		forged   bool
	}{
		{name: "attached bridge metadata", attached: true},
		{name: "payload cannot forge origin", forged: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &recordingImmediateClarificationService{
				response: &clarification.Response{Answers: []clarification.Answer{{QuestionID: "q", CustomText: "Use the default"}}},
			}
			repo := &nativeQuestionSessionRepo{session: &models.TaskSession{
				ID: "session-origin", State: models.TaskSessionStateRunning,
			}}
			creator := &originCaptureMessageCreator{}
			h := &Handlers{
				clarificationSvc: service,
				sessionRepo:      repo,
				messageCreator:   creator,
				logger:           testLogger(t).WithFields(),
			}
			payload := map[string]interface{}{
				"session_id":           "session-origin",
				"allow_free_text_only": true,
				"questions": []map[string]interface{}{{
					"id": "q", "prompt": "What should change?", "allow_custom_text": true,
					"options": []map[string]interface{}{},
				}},
			}
			if tc.forged {
				payload["kandev_delivery_stream_id"] = "forged-stream"
				payload["kandev_delivery_sequence"] = "4"
			}
			msg := makeWSMessage(t, ws.ActionMCPAskUserQuestion, payload)
			if tc.attached {
				mcporigin.AttachDeliveryOrigin(msg, mcporigin.DeliveryOrigin{StreamID: "stream-form", Sequence: 9})
			}
			response, err := h.handleAskUserQuestion(context.Background(), msg)
			require.NoError(t, err)
			require.Equal(t, ws.MessageTypeResponse, response.Type)
			require.Equal(t, 1, creator.calls)
			if tc.attached {
				require.True(t, creator.ok)
				require.Equal(t, mcporigin.DeliveryOrigin{StreamID: "stream-form", Sequence: 9}, creator.origin)
			} else {
				require.False(t, creator.ok, "payload fields must not create a trusted delivery origin")
			}
		})
	}
}
