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
	if rawChoice == nil {
		return nil, nil
	}
	if s.workflowStepGetter == nil {
		return nil, invalidWorkflowChange(WorkflowChangeErrorInvalid, "")
	}
	step, err := s.workflowStepGetter.GetStep(ctx, workflowStepID)
	if err != nil {
		return nil, invalidWorkflowChange(WorkflowChangeErrorInvalid, "")
	}
	plan, err := s.prepareWorkflowStepChoice(ctx, task, workflowID, step, workflowChange, *rawChoice)
	if err != nil {
		return nil, err
	}
	return plan.CandidateOverrides, nil
}

// prepareWorkflowStepChoice validates a choice against the step the caller
// already loaded, so the move's preflight and commit guard use the same one.
func (s *Service) prepareWorkflowStepChoice(
	ctx context.Context,
	task *models.Task,
	workflowID string,
	step *wfmodels.WorkflowStep,
	workflowChange *models.WorkflowChangeRequest,
	rawChoice string,
) (*workflowStepChoicePlan, error) {
	workflow, err := s.validateStepChoiceDestination(ctx, task, workflowID, step, workflowChange)
	if err != nil {
		return nil, err
	}
	chosenProfileID := strings.TrimSpace(rawChoice)
	if chosenProfileID != "" {
		if err := s.validateStepChoiceProfile(ctx, task, chosenProfileID); err != nil {
			return nil, err
		}
	}
	baselineProfileID := stepChoiceBaselineProfile(task, step, workflow)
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
	workflowID string,
	step *wfmodels.WorkflowStep,
	workflowChange *models.WorkflowChangeRequest,
) (*models.Workflow, error) {
	if workflowChange != nil || !stepAcceptsChoice(task, workflowID, step) {
		return nil, invalidWorkflowChange(WorkflowChangeErrorInvalid, "")
	}
	workflow, err := s.workflows.GetWorkflow(ctx, workflowID)
	if err != nil || workflow == nil || workflow.Hidden || workflow.WorkspaceID != task.WorkspaceID {
		return nil, invalidWorkflowChange(WorkflowChangeErrorInvalid, "")
	}
	noAgentWork, err := s.workflowStepHasNoAgentWork(ctx, task, step)
	if err != nil || noAgentWork {
		return nil, invalidWorkflowChange(WorkflowChangeErrorInvalid, "")
	}
	return workflow, nil
}

// stepAcceptsChoice reports whether step is another step of the task's workflow
// that selects its own agent instead of continuing a session.
func stepAcceptsChoice(task *models.Task, workflowID string, step *wfmodels.WorkflowStep) bool {
	return task != nil && step != nil && task.WorkflowID == workflowID &&
		step.WorkflowID == workflowID && step.ID != task.WorkflowStepID && step.SessionTarget == nil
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

// workflowStepHasNoAgentWork reports whether entering the step only completes
// the task. A saved choice or an own profile under the task's pinned record
// gives the step agent work.
func (s *Service) workflowStepHasNoAgentWork(
	ctx context.Context, task *models.Task, step *wfmodels.WorkflowStep,
) (bool, error) {
	if !step.CompleteTaskOnEnter || step.SessionTarget != nil || len(step.Events.OnEnter) > 0 ||
		ownStepProfile(task, step) != "" {
		return false, nil
	}
	if _, chosen := task.WorkflowAgentOverrides.BindingFor(step.WorkflowID, step.ID); chosen {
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

// ownStepProfile returns the step's own profile for the task: the recorded one
// when pinned, otherwise the live one.
func ownStepProfile(task *models.Task, step *wfmodels.WorkflowStep) string {
	return task.WorkflowProfileSnapshotFor(step.WorkflowID).OwnStepProfile(step.ID, step.AgentProfileID)
}

// stepChoiceBaselineProfile returns the profile the step uses without any saved
// or drafted task choice, or "" when neither the step nor the default names one.
func stepChoiceBaselineProfile(
	task *models.Task, step *wfmodels.WorkflowStep, workflow *models.Workflow,
) string {
	if own := ownStepProfile(task, step); own != "" {
		return own
	}
	if snapshot := task.WorkflowProfileSnapshotFor(step.WorkflowID); snapshot != nil {
		return strings.TrimSpace(snapshot.DefaultProfileID)
	}
	return strings.TrimSpace(workflow.AgentProfileID)
}
