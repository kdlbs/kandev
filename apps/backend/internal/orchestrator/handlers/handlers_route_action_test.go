package handlers

import (
	"testing"

	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/assert"
)

func TestRouteActionErrorCodes(t *testing.T) {
	tests := map[string]struct {
		err  error
		code string
	}{
		"prompt denied":     {taskservice.ErrForbidden, ws.ErrorCodeForbidden},
		"session not found": {models.ErrTaskSessionNotFound, ws.ErrorCodeNotFound},
		"active turn":       {orchestrator.ErrRouteActionActiveTurn, ws.ErrorCodeConflict},
		"account hold":      {orchestrator.ErrFixedProfileHeld, ws.ErrorCodeValidation},
		"feature off":       {orchestrator.ErrRouteActionRequiresDynamicProfile, ws.ErrorCodeValidation},
		"other failure":     {assert.AnError, ws.ErrorCodeInternalError},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			code, _ := routeActionErrorCode(tc.err)
			assert.Equal(t, tc.code, code)
		})
	}
}
