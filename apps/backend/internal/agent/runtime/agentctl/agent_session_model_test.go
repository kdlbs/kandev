package client

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func TestSetModelWithResultRemembersConfirmedState(t *testing.T) {
	state := &streams.SessionModelState{
		SessionID: "sess-1", CurrentModelID: "model-effective", SessionSettingsGeneration: 2,
		Models: []streams.SessionModelInfo{{ModelID: "model-effective"}},
	}
	c, _ := captureStreamRequest(t, okResponse(map[string]any{
		"requested": "model-requested", "effective": "model-effective", "confirmed": true,
		"model_state": state,
	}))
	c.setLastSessionModelState(&streams.SessionModelState{
		SessionID: "sess-1", CurrentModelID: "model-default", SessionSettingsGeneration: 1,
	})

	if _, err := c.SetModelWithResult(context.Background(), "model-requested"); err != nil {
		t.Fatalf("SetModelWithResult: %v", err)
	}
	got := c.GetLastSessionModelState()
	if got == nil || got.SessionID != state.SessionID || got.CurrentModelID != state.CurrentModelID ||
		got.SessionSettingsGeneration != state.SessionSettingsGeneration {
		t.Fatalf("last model state = %+v, want confirmed reply state %+v", got, state)
	}
}
