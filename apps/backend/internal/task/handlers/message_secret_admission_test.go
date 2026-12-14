package handlers

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/service"
	ws "github.com/kdlbs/kandev/apps/backend/pkg/websocket"
	"github.com/stretchr/testify/require"
)

func TestSecretAdmissionDistinguishesNewRejectionFromPersistedReplay(t *testing.T) {
	for _, persisted := range []bool{false, true} {
		t.Run(map[bool]string{false: "new rejection", true: "persisted replay"}[persisted], func(t *testing.T) {
			h, repo, _, _ := newCreationAttachmentHandler(t)
			ctx := authn.WithIdentity(t.Context(), authn.Identity{UserID: "owner", Role: authn.RoleAdmin})
			workspace, err := repo.GetWorkspace(ctx, "ws-http-creation")
			require.NoError(t, err)
			workspace.OwnerID = "owner"
			require.NoError(t, repo.UpdateWorkspace(ctx, workspace))
			require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "secret-task", WorkspaceID: workspace.ID, WorkflowID: "wf-http-creation", Title: "Credential task", State: "IN_PROGRESS"}))
			require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: "secret-session", TaskID: "secret-task", State: models.TaskSessionStateWaitingForInput}))
			if persisted {
				require.NoError(t, repo.CreateTurn(ctx, &models.Turn{ID: "secret-turn", TaskID: "secret-task", TaskSessionID: "secret-session"}))
				require.NoError(t, repo.CreateMessage(ctx, &models.Message{ID: "secret-message", TurnID: "secret-turn", TaskID: "secret-task", TaskSessionID: "secret-session", AuthorType: models.MessageAuthorUser, Type: models.MessageTypeMessage, Content: "Keep this instruction"}))
			}
			h.service.SetSharedSecretUseChecker(func(context.Context, string, string) error { return service.ErrSharedSecretNotPermitted })
			handler := NewMessageHandlers(h.service, nil, h.logger)
			request, err := ws.NewRequest("admission-request", ws.ActionMessageAdd, map[string]interface{}{"task_id": "secret-task", "session_id": "secret-session", "client_message_id": "secret-message", "content": "Keep this instruction"})
			require.NoError(t, err)
			response, err := handler.wsAddMessage(ctx, request)
			require.NoError(t, err)
			require.Equal(t, ws.MessageTypeError, response.Type)
			var payload struct {
				Code    string                 `json:"code"`
				Details map[string]interface{} `json:"details"`
			}
			require.NoError(t, json.Unmarshal(response.Payload, &payload))
			require.Equal(t, ws.ErrorCodeForbidden, payload.Code)
			messages, err := repo.ListMessages(ctx, "secret-session")
			require.NoError(t, err)
			if persisted {
				require.Len(t, messages, 1)
				require.Empty(t, payload.Details, "a denied replay cannot establish that an earlier request was unsent")
			} else {
				require.Empty(t, messages)
				require.Equal(t, "message_not_accepted", payload.Details["code"])
			}
		})
	}
}
