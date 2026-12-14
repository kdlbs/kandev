package handlers

import (
	"context"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
	ws "github.com/kdlbs/kandev/apps/backend/pkg/websocket"
	"github.com/stretchr/testify/require"
)

func TestWsCancelTurnValidatesAndScopesRequest(t *testing.T) {
	for _, test := range []struct {
		name       string
		turnID     string
		serviceErr error
		code       string
	}{
		{name: "missing turn", code: ws.ErrorCodeValidation},
		{name: "scope denied", turnID: "turn-1", serviceErr: taskservice.ErrForbidden, code: ws.ErrorCodeForbidden},
		{name: "unreachable session", turnID: "turn-1", serviceErr: repoerrors.ErrTaskNotFound, code: ws.ErrorCodeNotFound},
		{name: "stale turn", turnID: "turn-1", serviceErr: orchestrator.ErrTurnNotActive, code: ws.ErrorCodeConflict},
		{name: "already cancelling", turnID: "turn-1", serviceErr: orchestrator.ErrCancelInFlight, code: ws.ErrorCodeConflict},
	} {
		t.Run(test.name, func(t *testing.T) {
			h := setupOrchestratorHandlers(t)
			checked := false
			h.service.SetSessionControlChecker(func(_ context.Context, sessionID string) error {
				require.Equal(t, "session-1", sessionID)
				checked = true
				return test.serviceErr
			})
			dispatcher := ws.NewDispatcher()
			h.RegisterHandlers(dispatcher)
			request := map[string]interface{}{"session_id": "session-1"}
			if test.turnID != "" {
				request["expected_turn_id"] = test.turnID
			}
			response, err := dispatcher.Dispatch(t.Context(), createTestMessage(t, ws.ActionAgentCancelTurn, request))
			require.NoError(t, err)
			require.Equal(t, test.turnID != "", checked)
			require.Equal(t, test.code, parseError(t, response).Code)
		})
	}
}
