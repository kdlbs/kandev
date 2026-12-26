package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/workflow/models"
)

// A synced document can list a step before the new step that it targets.
func TestApplySyncedWorkflowsUpdatesStepBeforeItsNewSessionTarget(t *testing.T) {
	svc, provider, _ := setupSyncService(t)
	svc.SetAgentProfileFuncs(nil, func(_, _, _, _ string) string { return "profile" })
	ctx := context.Background()
	wf := addSyncedWorkflow(provider, "wf-1", "ws-1", "Dev Flow", "flows/dev.yml")
	createSyncedStepFixture(t, svc, &models.WorkflowStep{ID: "dependent", WorkflowID: wf.ID, Name: "Dependent", Position: 0})

	pw := portableWorkflow("Dev Flow", "Source", "Dependent")
	pw.Steps[0].AgentProfile = &models.AgentProfilePortable{AgentName: "Claude"}
	source := 0
	pw.Steps[1].SessionTarget = &models.WorkflowSessionTargetPortable{Kind: models.WorkflowSessionTargetStep, StepPosition: &source}
	pw.Steps[0], pw.Steps[1] = pw.Steps[1], pw.Steps[0]

	result, err := svc.ApplySyncedWorkflows(ctx, "ws-1", []SyncFileExport{{Path: "flows/dev.yml", Export: exportOf(pw)}})
	require.NoError(t, err)
	require.Empty(t, result.Warnings)
	require.Equal(t, []string{"Dev Flow"}, result.Updated)

	steps, err := svc.ListStepsByWorkflow(ctx, wf.ID)
	require.NoError(t, err)
	require.Len(t, steps, 2)
	require.Equal(t, "Source", steps[0].Name)
	require.Equal(t, "dependent", steps[1].ID)
	require.Equal(t, &models.WorkflowSessionTarget{Kind: models.WorkflowSessionTargetStep, StepID: steps[0].ID}, steps[1].SessionTarget)
}
