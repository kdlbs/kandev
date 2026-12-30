package orchestrator

import (
	"context"
	"fmt"
	"strings"

	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

const (
	WorkflowStepAgentModeChoice         = "choice"
	WorkflowStepAgentModeFollowsInitial = "follows_initial"
	WorkflowStepAgentModeFollowsStep    = "follows_step"
	WorkflowStepAgentModeNone           = "none"

	WorkflowStepAgentBaselineStep            = "step"
	WorkflowStepAgentBaselineWorkflowDefault = "workflow_default"
	WorkflowStepAgentBaselineNone            = "none"
)

// WorkflowMovePreviewStepAgent projects the destination's profile routing so
// clients do not duplicate pinning, task choices, or session-target rules.
type WorkflowMovePreviewStepAgent struct {
	Mode               string `json:"mode"`
	EffectiveProfileID string `json:"effective_profile_id,omitempty"`
	HasSavedChoice     bool   `json:"has_saved_choice"`
	BaselineProfileID  string `json:"baseline_profile_id,omitempty"`
	BaselineSource     string `json:"baseline_source"`
	SourceStepID       string `json:"source_step_id,omitempty"`
	SourceStepName     string `json:"source_step_name,omitempty"`
}

func (s *Service) buildWorkflowMovePreviewStepAgent(
	ctx context.Context,
	originalTask, profileTask *models.Task,
	destination *wfmodels.WorkflowStep,
) *WorkflowMovePreviewStepAgent {
	projection := &WorkflowMovePreviewStepAgent{
		Mode:           WorkflowStepAgentModeNone,
		BaselineSource: WorkflowStepAgentBaselineNone,
	}
	if destination == nil {
		return projection
	}
	if originalTask != nil && originalTask.WorkflowAgentOverrides != nil {
		binding, ok := originalTask.WorkflowAgentOverrides.BindingFor(destination.WorkflowID, destination.ID)
		projection.HasSavedChoice = ok && (binding.Chosen || !s.ruleSelectsProfile(originalTask, destination))
	}
	if destination.SessionTarget != nil {
		s.projectFollowedStepAgent(ctx, originalTask, profileTask, destination, projection)
		return projection
	}
	if noWork, err := s.completingEntryKeepsCurrentSession(ctx, profileTask, destination); err == nil && noWork {
		return projection
	}
	projection.Mode = WorkflowStepAgentModeChoice
	if profileID, err := s.previewStepAgentProfile(ctx, destination, profileTask, false); err == nil {
		projection.EffectiveProfileID = profileID
	}
	if baseline, source := s.previewStepChoiceBaseline(ctx, profileTask, destination); baseline != "" {
		projection.BaselineProfileID = baseline
		projection.BaselineSource = source
	}
	return projection
}

// projectFollowedStepAgent fills the projection for a destination that continues
// another session, so it names the session's owner instead of offering a choice.
func (s *Service) projectFollowedStepAgent(
	ctx context.Context,
	originalTask, profileTask *models.Task,
	destination *wfmodels.WorkflowStep,
	projection *WorkflowMovePreviewStepAgent,
) {
	target := destination.SessionTarget
	if target.Kind == wfmodels.WorkflowSessionTargetInitial {
		projection.Mode = WorkflowStepAgentModeFollowsInitial
		if _, profileID, err := s.resolvePreviewInitialWorkflowSession(ctx, originalTask.ID); err == nil {
			projection.EffectiveProfileID = profileID
		}
		return
	}
	projection.Mode = WorkflowStepAgentModeFollowsStep
	projection.SourceStepID = target.StepID
	sourceStep, err := s.loadWorkflowStepForLifecycle(ctx, target.StepID, "step agent preview")
	if err != nil {
		return
	}
	projection.SourceStepName = strings.TrimSpace(sourceStep.Name)
	if _, profileID, err := s.resolvePreviewWorkflowSessionTarget(ctx, originalTask.ID, profileTask, destination); err == nil {
		projection.EffectiveProfileID = profileID
	}
}

// ruleSelectsProfile reports whether a matching agent rule outranks the task's
// creation-time replacement for the step.
func (s *Service) ruleSelectsProfile(task *models.Task, step *wfmodels.WorkflowStep) bool {
	ruled, err := s.ruleProfile(task, step)
	return err == nil && ruled != ""
}

func (s *Service) previewStepChoiceBaseline(
	ctx context.Context, task *models.Task, step *wfmodels.WorkflowStep,
) (string, string) {
	if step == nil || step.SessionTarget != nil {
		return "", WorkflowStepAgentBaselineNone
	}
	var baseTask *models.Task
	if task != nil {
		copyTask := *task
		copyTask.WorkflowAgentOverrides = nil
		baseTask = &copyTask
	}
	if ruled, err := s.ruleProfile(baseTask, step); err != nil {
		return "", WorkflowStepAgentBaselineNone
	} else if ruled != "" {
		return ruled, WorkflowStepAgentBaselineStep
	}
	_, _, own := s.stepProfileInputs(baseTask, step)
	if strings.TrimSpace(own) != "" {
		return strings.TrimSpace(own), WorkflowStepAgentBaselineStep
	}
	if snapshot := workflowProfileSnapshotForStep(baseTask, step); snapshot != nil {
		if defaultID := strings.TrimSpace(snapshot.DefaultProfileID); defaultID != "" {
			return defaultID, WorkflowStepAgentBaselineWorkflowDefault
		}
		return "", WorkflowStepAgentBaselineNone
	}
	if defaultID := strings.TrimSpace(s.workflowDefaultProfile(ctx, step)); defaultID != "" {
		return defaultID, WorkflowStepAgentBaselineWorkflowDefault
	}
	return "", WorkflowStepAgentBaselineNone
}

func (s *Service) previewStepChoiceOverrides(
	ctx context.Context, task *models.Task, request WorkflowMovePreviewRequest, destination *wfmodels.WorkflowStep,
) (*models.WorkflowAgentOverrides, error) {
	if request.StepChoiceApplied {
		return request.CandidateStepOverrides, nil
	}
	if request.StepAgentProfileID == nil {
		return task.WorkflowAgentOverrides, nil
	}
	baseline, _ := s.previewStepChoiceBaseline(ctx, task, destination)
	chosen := strings.TrimSpace(*request.StepAgentProfileID)
	source := baseline
	if source == "" {
		source = chosen
	}
	next, err := models.SetWorkflowStepChoice(task.WorkflowAgentOverrides, request.WorkflowID, destination.ID, source, chosen)
	if err != nil {
		return nil, fmt.Errorf("apply preview step agent choice: %w", err)
	}
	return next, nil
}
