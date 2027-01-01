package models

import (
	"encoding/json"
	"testing"

	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestAgentRuleExport(t *testing.T) {
	wf := &taskmodels.Workflow{ID: "w", Name: "Flow"}
	step := &WorkflowStep{ID: "review", Name: "Review", Color: "blue", Events: StepEvents{OnEnter: []OnEnterAction{{Type: OnEnterSelectAgentProfile, Config: map[string]any{"rules": []AgentRule{{InitialAgentName: "codex", AgentProfileID: "private-id"}}}}}}}
	build := func(resolve AgentProfileResolver) (*WorkflowExport, error) {
		return BuildWorkflowExportWithError([]*taskmodels.Workflow{wf}, map[string][]*WorkflowStep{"w": {step}}, resolve)
	}
	_, err := build(nil)
	require.Error(t, err)
	export, err := build(func(string) *AgentProfilePortable {
		return &AgentProfilePortable{AgentName: "claude", ProfileName: "Review"}
	})
	require.NoError(t, err)
	require.Equal(t, 5, export.Version)
	data, err := json.Marshal(export)
	require.NoError(t, err)
	require.NotContains(t, string(data), "private-id")
	var parsed WorkflowExport
	require.NoError(t, json.Unmarshal(data, &parsed))
	require.NoError(t, parsed.Validate())
	parsed.Version = 4
	require.Error(t, parsed.Validate())
}
