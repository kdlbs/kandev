package controller

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/kandev/kandev/internal/workflow/models"
	"github.com/stretchr/testify/require"
)

func TestSessionTargetPatchPreservesOmissionAndExplicitNull(t *testing.T) {
	var omitted struct {
		Target SessionTargetPatch `json:"session_target,omitempty"`
	}
	require.NoError(t, json.Unmarshal([]byte(`{}`), &omitted))
	require.False(t, omitted.Target.Set)

	var cleared struct {
		Target SessionTargetPatch `json:"session_target,omitempty"`
	}
	require.NoError(t, json.Unmarshal([]byte(`{"session_target":null}`), &cleared))
	require.True(t, cleared.Target.Set)
	require.Nil(t, cleared.Target.Target)
}

func TestSessionTargetPatchValidatesClosedUnion(t *testing.T) {
	var request struct {
		Target SessionTargetPatch `json:"session_target"`
	}
	require.NoError(t, json.Unmarshal([]byte(`{"session_target":{"kind":"initial"}}`), &request))
	require.True(t, request.Target.Set)
	require.Equal(t, &models.WorkflowSessionTarget{Kind: models.WorkflowSessionTargetInitial}, request.Target.Target)

	err := json.Unmarshal([]byte(`{"session_target":{"kind":"unknown"}}`), &request)
	require.ErrorContains(t, err, "unknown session target kind")
}

func TestSessionTargetSourceNeedsNoFixedAgentProfile(t *testing.T) {
	controller, _, repo := newSessionTargetRaceController(t)
	ctx := context.Background()

	_, err := controller.CreateStep(ctx, CreateStepRequest{
		WorkflowID: "wf", Name: "Dependent", Position: intPtr(2), SessionTarget: sourceTarget(),
	})
	require.NoError(t, err)

	defaultAgent := ""
	_, err = controller.UpdateStep(ctx, UpdateStepRequest{ID: "source", AgentProfileID: &defaultAgent})
	require.NoError(t, err)
	stored, err := repo.GetStep(ctx, "source")
	require.NoError(t, err)
	require.Empty(t, stored.AgentProfileID)

	_, err = controller.CreateStep(ctx, CreateStepRequest{
		WorkflowID: "wf", Name: "Second dependent", Position: intPtr(3), SessionTarget: sourceTarget(),
	})
	require.NoError(t, err)

	_, err = controller.UpdateStep(ctx, UpdateStepRequest{ID: "source", SessionTarget: SessionTargetPatch{
		Set: true, Target: &models.WorkflowSessionTarget{Kind: models.WorkflowSessionTargetInitial},
	}})
	require.ErrorContains(t, err, "must not continue another conversation")
}
