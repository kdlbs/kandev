package orchestrator

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

func TestPreviewWorkflowMoveProjectsStepAgentDraftAndSavedChoice(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	destination := &wfmodels.WorkflowStep{
		ID: "implement", WorkflowID: "wf1", Position: 1, AgentProfileID: "profile-a",
	}
	fixture.stepGetter.steps[destination.ID] = destination
	fixture.stepGetter.workflowAgentProfileID = "profile-default"
	choice := "profile-b"

	preview, err := fixture.svc.PreviewWorkflowMove(ctx, WorkflowMovePreviewRequest{
		TaskID:             "t1",
		WorkflowID:         "wf1",
		WorkflowStepID:     destination.ID,
		StepAgentProfileID: &choice,
	})
	if err != nil {
		t.Fatalf("PreviewWorkflowMove: %v", err)
	}
	if preview.StepAgent == nil {
		t.Fatal("preview step_agent is nil")
	}
	if preview.StepAgent.Mode != WorkflowStepAgentModeChoice ||
		preview.StepAgent.EffectiveProfileID != "profile-b" ||
		preview.StepAgent.BaselineProfileID != "profile-a" ||
		preview.StepAgent.BaselineSource != WorkflowStepAgentBaselineStep ||
		preview.StepAgent.HasSavedChoice {
		t.Fatalf("step_agent = %#v", preview.StepAgent)
	}
	stored, err := fixture.repo.GetTask(ctx, "t1")
	if err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if stored.WorkflowAgentOverrides != nil {
		t.Fatalf("preview persisted choice: %#v", stored.WorkflowAgentOverrides)
	}

	// A saved task choice is reported before the draft.
	overrides, err := models.SetWorkflowStepChoice(nil, "wf1", destination.ID, "profile-a", "profile-a")
	if err != nil {
		t.Fatalf("SetWorkflowStepChoice: %v", err)
	}
	encoded, err := models.EncodeWorkflowAgentOverrides(overrides)
	if err != nil {
		t.Fatalf("encode overrides: %v", err)
	}
	if _, err := fixture.repo.DB().ExecContext(ctx, `UPDATE tasks SET workflow_agent_overrides = ? WHERE id = 't1'`, encoded); err != nil {
		t.Fatalf("seed saved choice: %v", err)
	}
	clearChoice := ""
	savedPreview, err := fixture.svc.PreviewWorkflowMove(ctx, WorkflowMovePreviewRequest{
		TaskID:             "t1",
		WorkflowID:         "wf1",
		WorkflowStepID:     destination.ID,
		StepAgentProfileID: &clearChoice,
	})
	if err != nil {
		t.Fatalf("PreviewWorkflowMove clear: %v", err)
	}
	if savedPreview.StepAgent == nil || !savedPreview.StepAgent.HasSavedChoice ||
		savedPreview.StepAgent.EffectiveProfileID != "profile-a" {
		t.Fatalf("clear draft step_agent = %#v", savedPreview.StepAgent)
	}
}

func TestPreviewWorkflowMoveProjectsSessionTargetModes(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	source := &wfmodels.WorkflowStep{ID: "implement", WorkflowID: "wf1", Name: "Implement", Position: 1, AgentProfileID: "profile-a"}
	target := &wfmodels.WorkflowStep{
		ID: "pr", WorkflowID: "wf1", Position: 2,
		SessionTarget: &wfmodels.WorkflowSessionTarget{Kind: wfmodels.WorkflowSessionTargetInitial},
	}
	fixture.stepGetter.steps[source.ID] = source
	fixture.stepGetter.steps[target.ID] = target
	preview, err := fixture.svc.PreviewWorkflowMove(ctx, WorkflowMovePreviewRequest{
		TaskID: "t1", WorkflowID: "wf1", WorkflowStepID: target.ID,
	})
	if err != nil {
		t.Fatalf("PreviewWorkflowMove initial target: %v", err)
	}
	if preview.StepAgent == nil || preview.StepAgent.Mode != WorkflowStepAgentModeFollowsInitial {
		t.Fatalf("initial target step_agent = %#v", preview.StepAgent)
	}
	target.SessionTarget = &wfmodels.WorkflowSessionTarget{Kind: wfmodels.WorkflowSessionTargetStep, StepID: source.ID}
	preview, err = fixture.svc.PreviewWorkflowMove(ctx, WorkflowMovePreviewRequest{
		TaskID: "t1", WorkflowID: "wf1", WorkflowStepID: target.ID,
	})
	if err != nil {
		t.Fatalf("PreviewWorkflowMove step target: %v", err)
	}
	if preview.StepAgent == nil || preview.StepAgent.Mode != WorkflowStepAgentModeFollowsStep ||
		preview.StepAgent.SourceStepID != source.ID || preview.StepAgent.SourceStepName != "Implement" ||
		preview.StepAgent.EffectiveProfileID != "profile-a" {
		t.Fatalf("step target step_agent = %#v", preview.StepAgent)
	}
}

func TestPinnedTaskContinuesOriginalSessionAfterSettingsEdit(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	implement := &wfmodels.WorkflowStep{ID: "implement", WorkflowID: "wf1", Position: 1, AgentProfileID: "profile-a"}
	target := &wfmodels.WorkflowStep{
		ID: "pr", WorkflowID: "wf1", Position: 2,
		SessionTarget: &wfmodels.WorkflowSessionTarget{Kind: wfmodels.WorkflowSessionTargetStep, StepID: implement.ID},
	}
	fixture.stepGetter.steps[implement.ID] = implement
	fixture.stepGetter.steps[target.ID] = target
	encoded, err := models.EncodeWorkflowProfileSnapshot(&models.WorkflowProfileSnapshot{
		WorkflowID: "wf1", DefaultProfileID: "profile-a",
		Steps: []models.WorkflowProfileSnapshotStep{{StepID: implement.ID, ProfileID: "profile-a"}},
	})
	if err != nil {
		t.Fatalf("encode snapshot: %v", err)
	}
	if _, err := fixture.repo.DB().ExecContext(ctx, `UPDATE tasks SET workflow_profile_snapshot = ?, workflow_step_id = 'implement' WHERE id = 't1'`, encoded); err != nil {
		t.Fatalf("seed snapshot: %v", err)
	}
	if err := fixture.svc.recordWorkflowSourceBinding(ctx, "t1", implement, fixture.current); err != nil {
		t.Fatalf("record binding: %v", err)
	}
	// Settings edit changes the live Implement profile after the binding.
	implement.AgentProfileID = "profile-b"
	fixture.stepGetter.workflowAgentProfileID = "profile-b"

	resolution, err := fixture.svc.resolveWorkflowSessionTarget(ctx, "t1", target)
	if err != nil {
		t.Fatalf("resolve target: %v", err)
	}
	if resolution.session == nil || resolution.session.ID != fixture.current.ID || resolution.profileID != "profile-a" {
		t.Fatalf("resolution = %#v, session %#v; want original session profile-a", resolution, resolution.session)
	}
}
