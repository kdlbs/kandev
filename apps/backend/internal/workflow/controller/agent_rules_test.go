package controller

import (
	"testing"

	"github.com/kandev/kandev/internal/workflow/models"
	"github.com/stretchr/testify/require"
)

func TestAgentRuleSaveAtomic(t *testing.T) {
	c, _, repo := newSessionTargetRaceController(t)
	ctx := t.Context()
	rule := models.AgentRule{InitialAgentName: "codex", AgentProfileID: "reviewer"}
	action := models.OnEnterAction{Type: models.OnEnterSelectAgentProfile, Config: map[string]any{"rules": []models.AgentRule{rule}}}
	events := models.StepEvents{OnEnter: []models.OnEnterAction{action}}
	_, err := c.CreateStep(ctx, CreateStepRequest{WorkflowID: "wf", Name: "Conflict", Position: intPtr(2), Events: &events, SessionTarget: sourceTarget()})
	require.Error(t, err)
	created, err := c.CreateStep(ctx, CreateStepRequest{WorkflowID: "wf", Name: "Review", Position: intPtr(2), Events: &events})
	require.NoError(t, err)
	action.Config["rules"] = []models.AgentRule{rule, rule}
	_, err = c.UpdateStep(ctx, UpdateStepRequest{ID: created.Step.ID, Events: &events})
	require.Error(t, err)
	steps, err := repo.ListStepsByWorkflow(ctx, "wf")
	require.NoError(t, err)
	require.Len(t, steps, 3)
	saved, err := models.ParseAgentRules(steps[2].Events.OnEnter[0], false)
	require.NoError(t, err)
	require.Equal(t, []models.AgentRule{rule}, saved)
}
