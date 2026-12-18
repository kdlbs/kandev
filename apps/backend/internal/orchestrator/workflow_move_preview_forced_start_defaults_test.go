package orchestrator

import (
	"testing"
	"time"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.7: a forced first start into a
// manual step still shows the profile and model the start would use, so the
// other controls' defaults do not go blank when Start agent is On.
func TestPreviewWorkflowMove_ForcedFirstStartKeepsDefaults(t *testing.T) {
	ctx := t.Context()
	repo := setupTestRepo(t)
	now := time.Now().UTC()
	requireNoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws1", Name: "Test", CreatedAt: now, UpdatedAt: now}))
	requireNoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf1", WorkspaceID: "ws1", Name: "WF", CreatedAt: now, UpdatedAt: now}))
	requireNoError(t, repo.CreateTask(ctx, &models.Task{
		ID: "task-forced-start", WorkspaceID: "ws1", WorkflowID: "wf1", WorkflowStepID: "step-source",
		Title: "Task", Description: "describe", State: v1.TaskStateCreated, CreatedAt: now, UpdatedAt: now,
		Metadata: map[string]interface{}{models.MetaKeyAgentProfileID: "profile-task"},
	}))
	steps := newMockStepGetter()
	steps.steps["step-source"] = &wfmodels.WorkflowStep{ID: "step-source", WorkflowID: "wf1"}
	steps.steps["step-manual"] = &wfmodels.WorkflowStep{ID: "step-manual", WorkflowID: "wf1", AgentProfileID: "profile-task"}
	svc := createTestServiceWithAgent(repo, steps, newMockTaskRepo(), &mockAgentManager{
		resolveProfileInfo: &executor.AgentProfileInfo{ProfileID: "profile-task", ProfileName: "Task profile", Model: "gpt-5.6-luna"},
	})

	for name, options := range map[string]*workflowmove.EntryOptions{
		"start agent only":       {AutoStart: boolPtrForTest(true)},
		"start agent with model": {AutoStart: boolPtrForTest(true), Model: "gpt-5.6-terra", PlanMode: boolPtrForTest(true)},
	} {
		t.Run(name, func(t *testing.T) {
			preview, err := svc.PreviewWorkflowMove(ctx, WorkflowMovePreviewRequest{
				TaskID: "task-forced-start", WorkflowID: "wf1", WorkflowStepID: "step-manual", EntryOptions: options,
			})
			if err != nil {
				t.Fatalf("PreviewWorkflowMove: %v", err)
			}
			defaults := preview.Defaults
			if defaults == nil {
				t.Fatal("defaults missing")
			}
			if defaults.ProfileID != "profile-task" {
				t.Fatalf("default profile = %q, want the profile the forced start uses", defaults.ProfileID)
			}
			if !defaults.Model.Known || defaults.Model.ID != "gpt-5.6-luna" {
				t.Fatalf("default model = %+v, want the profile's model", defaults.Model)
			}
			if !defaults.PlanMode.Known || defaults.PlanMode.Enabled {
				t.Fatalf("default plan mode = %+v, want the step's own off", defaults.PlanMode)
			}
			if !defaults.AutoStart.Known || defaults.AutoStart.Enabled {
				t.Fatalf("default auto-start = %+v, want off for a manual step", defaults.AutoStart)
			}
		})
	}
}
