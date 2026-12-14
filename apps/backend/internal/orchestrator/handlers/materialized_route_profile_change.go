package handlers

import (
	"errors"

	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator"
	ws "github.com/kdlbs/kandev/apps/backend/pkg/websocket"
)

func materializedRouteProfileChangeResponse(msg *ws.Message, err error) (*ws.Message, error) {
	if !errors.Is(err, orchestrator.ErrMaterializedRouteProfileChange) {
		return nil, nil
	}
	return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeValidation, err.Error(), nil)
}
