package orchestrator

import (
	"testing"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
)

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.3
func TestPreviewWorkflowMove_ProjectsMoveSessionOverrides(t *testing.T) {
	ctx := t.Context()
	repo := setupTestRepo(t)
	seedTaskWithoutSession(t, repo, "task-preview-override", "step-source")

	steps := newMockStepGetter()
	steps.steps["step-source"] = &wfmodels.WorkflowStep{ID: "step-source", WorkflowID: "wf1", Position: 0}
	target := configureSessionStep("step-target", "codex", "set", "gpt-5.6-astra", map[string]string{"reasoning_effort": "max"})
	target.WorkflowID = "wf1"
	target.Position = 1
	target.Events.OnEnter = append(target.Events.OnEnter, wfmodels.OnEnterAction{Type: wfmodels.OnEnterAutoStartAgent})
	steps.steps[target.ID] = target
	agent := &mockAgentManager{
		resolveProfileInfo: &executor.AgentProfileInfo{
			ProfileID: "profile-qa", ProfileName: "QA profile", AgentName: "codex", Model: "gpt-5.6-luna",
		},
	}
	svc := createTestServiceWithAgent(repo, steps, newMockTaskRepo(), agent)
	task, err := repo.GetTask(ctx, "task-preview-override")
	if err != nil {
		t.Fatalf("load task: %v", err)
	}
	task.Metadata[models.MetaKeyAgentProfileID] = "profile-task"
	if err := repo.UpdateTask(ctx, task); err != nil {
		t.Fatalf("update task: %v", err)
	}

	preview, err := svc.PreviewWorkflowMove(ctx, WorkflowMovePreviewRequest{
		TaskID: "task-preview-override", WorkflowID: "wf1", WorkflowStepID: target.ID,
		EntryOptions: &workflowmove.EntryOptions{
			AgentProfileID: "profile-qa", Model: "gpt-5.6-terra", ConfigOptions: map[string]string{"reasoning_effort": "low"},
		},
	})
	if err != nil {
		t.Fatalf("PreviewWorkflowMove: %v", err)
	}
	if preview.Recipient == nil || preview.Recipient.ProfileID != "profile-qa" {
		t.Fatalf("recipient = %#v, want profile-qa", preview.Recipient)
	}
	if preview.Model.After.ID != "gpt-5.6-terra" || preview.Model.After.ConfigOptions["reasoning_effort"] != "low" {
		t.Fatalf("after model/config = %#v, want the move override", preview.Model.After)
	}
	if preview.Model.AfterSource != previewSourceMoveOverride {
		t.Fatalf("after source = %q, want %q", preview.Model.AfterSource, previewSourceMoveOverride)
	}
}

func TestPreviewWorkflowMove_SkipsMoveModelForPassthroughRecipient(t *testing.T) {
	ctx := t.Context()
	repo := setupTestRepo(t)
	seedTaskWithoutSession(t, repo, "task-preview-tui", "step-source")

	steps := newMockStepGetter()
	steps.steps["step-source"] = &wfmodels.WorkflowStep{ID: "step-source", WorkflowID: "wf1", Position: 0}
	target := &wfmodels.WorkflowStep{ID: "step-target", WorkflowID: "wf1", Position: 1}
	target.Events.OnEnter = []wfmodels.OnEnterAction{{Type: wfmodels.OnEnterAutoStartAgent}}
	steps.steps[target.ID] = target
	agent := &mockAgentManager{
		resolveProfileInfo: &executor.AgentProfileInfo{
			ProfileID: "profile-tui", ProfileName: "TUI", AgentName: "codex", Model: "gpt-5.6-luna", CLIPassthrough: true,
		},
	}
	svc := createTestServiceWithAgent(repo, steps, newMockTaskRepo(), agent)

	preview, err := svc.PreviewWorkflowMove(ctx, WorkflowMovePreviewRequest{
		TaskID: "task-preview-tui", WorkflowID: "wf1", WorkflowStepID: target.ID,
		EntryOptions: &workflowmove.EntryOptions{AgentProfileID: "profile-tui", Model: "gpt-5.6-terra"},
	})
	if err != nil {
		t.Fatalf("PreviewWorkflowMove: %v", err)
	}
	if preview.Model.AfterSource == previewSourceMoveOverride || preview.Model.After.ID == "gpt-5.6-terra" {
		t.Fatalf("after model = %#v from %q, want no move override for a passthrough recipient",
			preview.Model.After, preview.Model.AfterSource)
	}
	if !previewHasNotice(preview, "session_configuration_skipped") {
		t.Fatalf("notices = %#v, want session_configuration_skipped", preview.Notices)
	}
}

func previewHasNotice(preview *WorkflowMovePreview, code string) bool {
	for _, notice := range preview.Notices {
		if notice.Code == code {
			return true
		}
	}
	return false
}
