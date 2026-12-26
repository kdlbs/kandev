package handlers

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	ws "github.com/kandev/kandev/pkg/websocket"
)

func TestWorkflowConditions(t *testing.T) {
	t.Run("conditions-1", func(t *testing.T) {
		h := &Handlers{}
		for _, value := range []any{
			map[string]any{"version": 1, "state": "ready"},
			nil,
		} {
			for _, key := range []string{"completion_conditions", "COMPLETION_CONDITIONS"} {
				for _, action := range []string{ws.ActionMCPCreateWorkflowStep, ws.ActionMCPUpdateWorkflowStep} {
					msg := makeWSMessage(t, action, map[string]any{key: value})
					var resp *ws.Message
					var err error
					if action == ws.ActionMCPCreateWorkflowStep {
						resp, err = h.handleCreateWorkflowStep(context.Background(), msg)
					} else {
						resp, err = h.handleUpdateWorkflowStep(context.Background(), msg)
					}
					require.NoError(t, err)
					assertWSError(t, resp, ws.ErrorCodeValidation)
				}
			}
		}
	})
}
