package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

// ErrWorkflowStepChoiceConflict reports routing inputs changing between the
// validation preflight and the move transaction.
var ErrWorkflowStepChoiceConflict = repoerrors.ErrWorkflowStepRoutingConflict

type workflowStepChoicePlan struct {
	CandidateOverrides *models.WorkflowAgentOverrides
	Edit               *models.WorkflowStepChoiceEdit
}

// PrepareWorkflowStepChoice validates a read-only move-preview choice and
// returns the edited candidate override map without persisting it.
func (s *Service) PrepareWorkflowStepChoice(
	ctx context.Context,
	taskID, workflowID, workflowStepID string,
	workflowChange *models.WorkflowChangeRequest,
	rawChoice *string,
) (*models.WorkflowAgentOverrides, error) {
	task, err := s.GetTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	plan, err := s.prepareWorkflowStepChoice(ctx, task, workflowID, workflowStepID, workflowChange, rawChoice)
	if err != nil {
		return nil, err
	}
	if plan == nil {
		return nil, nil
	}
	return plan.CandidateOverrides, nil
}

func (s *Service) prepareWorkflowStepChoice(
	ctx context.Context,
	task *models.Task,
	workflowID, workflowStepID string,
	workflowChange *models.WorkflowChangeRequest,
	rawChoice *string,
) (*workflowStepChoicePlan, error) {
	if rawChoice == nil {
		return nil, nil
	}
	workflow, step, err := s.validateStepChoiceDestination(ctx, task, workflowID, workflowStepID, workflowChange)
	if err != nil {
		return nil, err
	}
	chosenProfileID := strings.TrimSpace(*rawChoice)
	if chosenProfileID != "" {
		if err := s.validateStepChoiceProfile(ctx, task, chosenProfileID); err != nil {
			return nil, err
		}
	}
	baselineProfileID, _ := s.stepChoiceBaselineProfile(ctx, task, step, workflow)
	if baselineProfileID == "" {
		baselineProfileID = chosenProfileID
	}
	candidate, err := models.SetWorkflowStepChoice(
		task.WorkflowAgentOverrides, workflowID, step.ID, baselineProfileID, chosenProfileID,
	)
	if err != nil {
		return nil, invalidWorkflowChange(WorkflowChangeErrorInvalid, "")
	}
	edit, err := buildWorkflowStepChoiceEdit(task, workflow, step, workflowID, baselineProfileID, chosenProfileID)
	if err != nil {
		return nil, err
	}
	return &workflowStepChoicePlan{CandidateOverrides: candidate, Edit: edit}, nil
}

func (s *Service) validateStepChoiceDestination(
	ctx context.Context,
	task *models.Task,
	workflowID, workflowStepID string,
	workflowChange *models.WorkflowChangeRequest,
) (*models.Workflow, *wfmodels.WorkflowStep, error) {
	if workflowChange != nil || task == nil || task.WorkflowID != workflowID ||
		(task.WorkflowStepID == workflowStepID && task.WorkflowID == workflowID) {
		return nil, nil, invalidWorkflowChange(WorkflowChangeErrorInvalid, "")
	}
	workflow, err := s.workflows.GetWorkflow(ctx, workflowID)
	if err != nil || workflow == nil || workflow.Hidden || workflow.WorkspaceID != task.WorkspaceID {
		return nil, nil, invalidWorkflowChange(WorkflowChangeErrorInvalid, "")
	}
	if s.workflowStepGetter == nil {
		return nil, nil, invalidWorkflowChange(WorkflowChangeErrorInvalid, "")
	}
	step, err := s.workflowStepGetter.GetStep(ctx, workflowStepID)
	if err != nil || step == nil || step.WorkflowID != workflowID || step.SessionTarget != nil {
		return nil, nil, invalidWorkflowChange(WorkflowChangeErrorInvalid, "")
	}
	noAgentWork, err := s.workflowStepHasNoAgentWork(ctx, step)
	if err != nil || noAgentWork {
		return nil, nil, invalidWorkflowChange(WorkflowChangeErrorInvalid, "")
	}
	return workflow, step, nil
}

func buildWorkflowStepChoiceEdit(
	task *models.Task,
	workflow *models.Workflow,
	step *wfmodels.WorkflowStep,
	workflowID, baselineProfileID, chosenProfileID string,
) (*models.WorkflowStepChoiceEdit, error) {
	snapshot, err := models.EncodeWorkflowProfileSnapshot(task.WorkflowProfileSnapshot)
	if err != nil {
		return nil, invalidWorkflowChange(WorkflowChangeErrorInvalid, "")
	}
	var saved bindingChoice
	if binding, ok := task.WorkflowAgentOverrides.BindingFor(task.WorkflowID, step.ID); ok {
		saved = bindingChoice{
			Present:       true,
			SourceID:      binding.SourceProfileID,
			ReplacementID: binding.ReplacementProfileID,
		}
	}
	sessionTargetJSON := ""
	if step.SessionTarget != nil {
		encoded, marshalErr := json.Marshal(step.SessionTarget)
		if marshalErr != nil {
			return nil, invalidWorkflowChange(WorkflowChangeErrorInvalid, "")
		}
		sessionTargetJSON = string(encoded)
	}
	return &models.WorkflowStepChoiceEdit{
		WorkflowID:                 workflowID,
		TargetStepID:               step.ID,
		ExpectedTaskWorkflowID:     task.WorkflowID,
		ExpectedTaskStepID:         task.WorkflowStepID,
		ExpectedSnapshot:           snapshot,
		ExpectedSavedChoice:        saved.Present,
		ExpectedSavedSourceID:      saved.SourceID,
		ExpectedSavedReplacementID: saved.ReplacementID,
		ExpectedStepProfileID:      strings.TrimSpace(step.AgentProfileID),
		ExpectedSessionTargetJSON:  sessionTargetJSON,
		ExpectedWorkflowDefaultID:  strings.TrimSpace(workflow.AgentProfileID),
		SourceProfileID:            baselineProfileID,
		ChosenProfileID:            chosenProfileID,
	}, nil
}

type bindingChoice struct {
	Present       bool
	SourceID      string
	ReplacementID string
}

func (s *Service) validateStepChoiceProfile(ctx context.Context, task *models.Task, profileID string) error {
	if _, err := s.loadWorkflowChangeProfile(ctx, task.WorkspaceID, profileID, profileID); err != nil {
		return err
	}
	executor, executorProfile, err := s.workflowChangeExecutor(ctx, task)
	if err != nil {
		return invalidWorkflowChange(WorkflowChangeErrorInvalid, "")
	}
	ctx, err = s.authorizeWorkflowChangeExecutor(ctx, executor, executorProfile)
	if err != nil {
		return invalidWorkflowChange(WorkflowChangeErrorAgentIncompat, profileID)
	}
	profile, err := s.loadWorkflowChangeProfile(ctx, task.WorkspaceID, profileID, profileID)
	if err != nil {
		return err
	}
	if s.agentProfiles == nil {
		return invalidWorkflowChange(WorkflowChangeErrorAgentInvalid, profileID)
	}
	if s.agentProfileExecutorValidator == nil {
		return invalidWorkflowChange(WorkflowChangeErrorAgentIncompat, profileID)
	}
	ctx = models.WithExecutorWorkspace(ctx, task.WorkspaceID)
	if err := s.agentProfileExecutorValidator.ValidateAgentProfileForExecutor(ctx, profile, executor, executorProfile); err != nil {
		return invalidWorkflowChange(WorkflowChangeErrorAgentIncompat, profileID)
	}
	return nil
}

func (s *Service) workflowStepHasNoAgentWork(ctx context.Context, step *wfmodels.WorkflowStep) (bool, error) {
	if step == nil || !step.CompleteTaskOnEnter || step.SessionTarget != nil ||
		strings.TrimSpace(step.AgentProfileID) != "" || len(step.Events.OnEnter) > 0 {
		return false, nil
	}
	if s.workflowStepGetter == nil {
		return false, fmt.Errorf("workflow step getter unavailable")
	}
	next, err := s.workflowStepGetter.GetNextStepByPosition(ctx, step.WorkflowID, step.Position)
	if err != nil {
		return false, err
	}
	return wfmodels.CompletesTaskOnEnter(step, next), nil
}

// stepChoiceBaselineProfile returns the Workflow default profile for a step
// without consulting any saved or drafted task choice.
func (s *Service) stepChoiceBaselineProfile(
	ctx context.Context, task *models.Task, step *wfmodels.WorkflowStep, workflow *models.Workflow,
) (string, string) {
	if step == nil {
		return "", "none"
	}
	if task != nil && step.SessionTarget == nil && task.WorkflowID != "" &&
		task.WorkflowID == step.WorkflowID && task.WorkflowProfileSnapshot != nil &&
		task.WorkflowProfileSnapshot.WorkflowID == task.WorkflowID {
		snapshot := task.WorkflowProfileSnapshot
		if recorded, ok := snapshot.StepProfile(step.ID); ok {
			if strings.TrimSpace(recorded) != "" {
				return strings.TrimSpace(recorded), "step"
			}
			if strings.TrimSpace(snapshot.DefaultProfileID) != "" {
				return strings.TrimSpace(snapshot.DefaultProfileID), "workflow_default"
			}
			return "", "none"
		}
		if live := strings.TrimSpace(step.AgentProfileID); live != "" {
			return live, "step"
		}
		if strings.TrimSpace(snapshot.DefaultProfileID) != "" {
			return strings.TrimSpace(snapshot.DefaultProfileID), "workflow_default"
		}
		return "", "none"
	}
	if live := strings.TrimSpace(step.AgentProfileID); live != "" {
		return live, "step"
	}
	if workflow != nil && strings.TrimSpace(workflow.AgentProfileID) != "" {
		return strings.TrimSpace(workflow.AgentProfileID), "workflow_default"
	}
	return "", "none"
}
