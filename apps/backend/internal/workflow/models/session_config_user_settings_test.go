package models

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidateWorkflowStepConfigureSessionRestoreUserSettings(t *testing.T) {
	step := &WorkflowStep{Events: StepEvents{OnEnter: []OnEnterAction{{
		Type: OnEnterConfigureSession,
		Config: map[string]interface{}{"rules": []interface{}{
			map[string]interface{}{"agent_name": "codex", "operation": "restore_user_settings"},
			map[string]interface{}{"agent_name": "claude", "operation": "restore_original"},
		}},
	}}}}
	require.NoError(t, ValidateWorkflowStep(step))

	rules, err := ParseConfigureSessionRules(step.Events.OnEnter[0])
	require.NoError(t, err)
	require.Equal(t, []ConfigureSessionRule{
		{AgentName: "codex", Operation: ConfigureSessionRestoreUserSettings, ConfigOptions: map[string]string{}},
		{AgentName: "claude", Operation: ConfigureSessionRestoreOriginal, ConfigOptions: map[string]string{}},
	}, rules)

	invalid := &WorkflowStep{Events: StepEvents{OnEnter: []OnEnterAction{{
		Type: OnEnterConfigureSession,
		Config: map[string]interface{}{"rules": []interface{}{map[string]interface{}{
			"agent_name": "codex", "operation": "restore_user_settings", "model": "gpt-5.6-luna",
		}}},
	}}}}
	require.ErrorContains(t, ValidateWorkflowStep(invalid), "does not accept model or config_options")
}

func TestValidateWorkflowStepConfigureSessionRejectsExplicitTarget(t *testing.T) {
	step := &WorkflowStep{
		SessionTarget: &WorkflowSessionTarget{Kind: WorkflowSessionTargetInitial},
		Events: StepEvents{OnEnter: []OnEnterAction{{
			Type: OnEnterConfigureSession,
			Config: map[string]interface{}{"rules": []interface{}{
				map[string]interface{}{"agent_name": "codex", "operation": "restore_user_settings"},
			}},
		}}},
	}
	require.ErrorContains(t, ValidateWorkflowStep(step), "cannot be combined with a session target")
}
