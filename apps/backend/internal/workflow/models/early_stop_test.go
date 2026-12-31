package models

import (
	"encoding/json"
	"testing"

	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestEarlyStopPolicyValidate(t *testing.T) {
	for _, test := range []struct {
		name    string
		policy  EarlyStopPolicy
		wantErr string
	}{
		{name: "minimum", policy: EarlyStopPolicy{MaxContinues: 1, Then: EarlyStopThenUser}},
		{name: "maximum initial agent", policy: EarlyStopPolicy{MaxContinues: 20, Then: EarlyStopThenInitialAgent}},
		{name: "low limit", policy: EarlyStopPolicy{MaxContinues: 0, Then: EarlyStopThenUser}, wantErr: "max_continues"},
		{name: "high limit", policy: EarlyStopPolicy{MaxContinues: 21, Then: EarlyStopThenUser}, wantErr: "max_continues"},
		{name: "unknown recipient", policy: EarlyStopPolicy{MaxContinues: 5, Then: "worker"}, wantErr: "then"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := test.policy.Validate()
			if test.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, test.wantErr)
		})
	}
}

func TestEarlyStopPolicyRejectsUnknownFields(t *testing.T) {
	var jsonPolicy EarlyStopPolicy
	require.ErrorContains(t, json.Unmarshal(
		[]byte(`{"max_continues":5,"then":"user","extra":true}`), &jsonPolicy,
	), "extra")

	var yamlPolicy EarlyStopPolicy
	require.ErrorContains(t, yaml.Unmarshal(
		[]byte("max_continues: 5\nthen: user\nextra: true\n"), &yamlPolicy,
	), "extra")
}

func TestEarlyStopPolicyRejectsNullFields(t *testing.T) {
	var jsonPolicy EarlyStopPolicy
	require.ErrorContains(t, json.Unmarshal([]byte(`{"max_continues":null,"then":"user"}`), &jsonPolicy), "max_continues")

	var yamlPolicy EarlyStopPolicy
	require.ErrorContains(t, yaml.Unmarshal([]byte("max_continues: 5\nthen: null\n"), &yamlPolicy), "then")
}

func TestValidateWorkflowStepEarlyStopRequiresSignalGatedCompletionMove(t *testing.T) {
	policy := &EarlyStopPolicy{MaxContinues: 5, Then: EarlyStopThenUser}
	step := &WorkflowStep{
		AutoAdvanceRequiresSignal: true,
		Events:                    StepEvents{OnTurnComplete: []OnTurnCompleteAction{{Type: OnTurnCompleteMoveToNext}}},
		EarlyStop:                 policy,
	}
	require.NoError(t, ValidateWorkflowStep(step))

	step.AutoAdvanceRequiresSignal = false
	require.ErrorContains(t, ValidateWorkflowStep(step), "early_stop")
	step.AutoAdvanceRequiresSignal = true
	step.Events = StepEvents{}
	require.ErrorContains(t, ValidateWorkflowStep(step), "early_stop")
}

func TestWorkflowEarlyStopExportRoundTrip(t *testing.T) {
	policy := &EarlyStopPolicy{MaxContinues: 5, Then: EarlyStopThenInitialAgent}
	workflow := &taskmodels.Workflow{ID: "workflow", Name: "Autonomous"}
	step := &WorkflowStep{
		ID: "step", WorkflowID: workflow.ID, Name: "Implement", Position: 0,
		AutoAdvanceRequiresSignal: true,
		Events:                    StepEvents{OnTurnComplete: []OnTurnCompleteAction{{Type: OnTurnCompleteMoveToNext}}},
		EarlyStop:                 policy,
	}
	exported, err := BuildWorkflowExportWithError([]*taskmodels.Workflow{workflow}, map[string][]*WorkflowStep{workflow.ID: {step}}, nil)
	require.NoError(t, err)
	require.Equal(t, EarlyStopExportVersion, exported.Version)

	jsonData, err := json.Marshal(exported)
	require.NoError(t, err)
	var fromJSON WorkflowExport
	require.NoError(t, json.Unmarshal(jsonData, &fromJSON))
	require.NoError(t, fromJSON.Validate())
	require.Equal(t, policy, fromJSON.Workflows[0].Steps[0].EarlyStop)

	yamlData, err := yaml.Marshal(exported)
	require.NoError(t, err)
	var fromYAML WorkflowExport
	require.NoError(t, yaml.Unmarshal(yamlData, &fromYAML))
	require.NoError(t, fromYAML.Validate())
	require.Equal(t, policy, fromYAML.Workflows[0].Steps[0].EarlyStop)

	oldVersion := fromJSON
	oldVersion.Version = AgentRulesExportVersion
	require.ErrorContains(t, oldVersion.Validate(), "early_stop requires export version")
}
