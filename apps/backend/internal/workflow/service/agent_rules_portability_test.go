package service

import (
	"testing"

	"github.com/kandev/kandev/internal/workflow/models"
	"github.com/stretchr/testify/require"
)

func TestAgentRuleImportAndSync(t *testing.T) {
	svc, provider, _ := setupSyncService(t)
	wf := addSyncedWorkflow(provider, "wf-1", "ws-1", "Flow", "flows/dev.yml")
	wf.Description = "before"
	pw := portableWorkflow("Flow", "Review")
	pw.Description = "after"
	pw.Steps[0].Events.OnEnter = []models.OnEnterAction{{Type: models.OnEnterSelectAgentProfile, Config: map[string]any{"rules": []models.AgentRule{
		{InitialAgentName: "codex", AgentProfile: &models.AgentProfilePortable{AgentName: "claude", ConfigOptions: &map[string]string{}}},
		{InitialAgentName: "claude", AgentProfile: &models.AgentProfilePortable{AgentName: "codex", ConfigOptions: &map[string]string{}}},
	}}}}
	svc.SetAgentProfileLookup(func(p *models.AgentProfilePortable, _ string) models.ProfileMatch {
		if p.AgentName == "claude" {
			return models.ProfileMatch{ID: "local"}
		}
		return models.ProfileMatch{Reason: "ambiguous"}
	})
	warnings := svc.importWarnings(t.Context(), "ws-1", []models.WorkflowPortable{pw})
	require.Equal(t, []ImportWarning{{Code: "agent_rule_profile_unmatched", WorkflowName: "Flow", StepName: "Review", AgentName: "claude"}}, warnings)
	step := svc.stepFromPortable("w", pw.Steps[0], map[int]string{0: "step"}, "")
	require.Equal(t, []models.AgentRule{{InitialAgentName: "codex", AgentProfileID: "local"}}, stepRules(step.Events, false))
	doc := exportOf(pw)
	doc.Version = 5
	result, err := svc.ApplySyncedWorkflows(t.Context(), "ws-1", []SyncFileExport{{Path: "flows/dev.yml", Export: doc}})
	require.NoError(t, err)
	require.NotEmpty(t, result.Warnings)
	require.Equal(t, "before", wf.Description)
	require.Contains(t, result.Warnings[0], "ambiguous")
	svc.SetAgentProfileLookup(func(p *models.AgentProfilePortable, _ string) models.ProfileMatch {
		return models.ProfileMatch{ID: "local-" + p.AgentName}
	})
	result, err = svc.ApplySyncedWorkflows(t.Context(), "ws-1", []SyncFileExport{{Path: "flows/dev.yml", Export: doc}})
	require.NoError(t, err)
	require.Empty(t, result.Warnings)
	steps, err := svc.ListStepsByWorkflow(t.Context(), wf.ID)
	require.NoError(t, err)
	require.Len(t, steps, 1)
	require.Equal(t, []models.AgentRule{{InitialAgentName: "codex", AgentProfileID: "local-claude"}, {InitialAgentName: "claude", AgentProfileID: "local-codex"}}, stepRules(steps[0].Events, false))
}
