package orchestrator

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

func workflowEarlyStopPromptMetadata(
	kind, sessionID string,
	step *wfmodels.WorkflowStep,
	record models.WorkflowEarlyStopRecord,
) map[string]interface{} {
	metadata := NewUserMessageMeta().
		WithWorkflowStep(step.ID, workflowEarlyStopStepLabel(step), step.Color).
		ToMap()
	metadata[workflowEarlyStopPromptMetadataKey] = workflowEarlyStopPrompt{
		Kind: kind, SessionID: sessionID, StepID: record.StepID, EntryID: record.EntryID,
		TurnID: record.TurnID, Count: record.Count,
	}
	return metadata
}

func (s *Service) workflowEarlyStopPromptIsStale(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	queued *messagequeue.QueuedMessage,
) (bool, error) {
	prompt, exists, valid, err := decodeWorkflowEarlyStopPrompt(queued)
	if err != nil {
		return false, err
	}
	if !exists {
		return false, nil
	}
	if !valid {
		return true, nil
	}
	source, task, step, record, stale, err := s.loadWorkflowEarlyStopPromptState(ctx, identity.TaskID, prompt)
	if err != nil || stale {
		return true, err
	}
	stale, err = s.workflowEarlyStopPromptHasWorkflowCompletion(ctx, task, source, step, prompt, record)
	if err != nil || stale {
		return true, err
	}
	_, completed, found, err := s.workflowEarlyStopTurnInterval(ctx, prompt.TurnID)
	if err != nil || !found {
		return true, err
	}
	direct, err := s.hasDirectUserMessageAfter(ctx, source.ID, completed)
	if err != nil || direct {
		return true, err
	}
	return workflowEarlyStopPromptTargetsWrongSession(identity, prompt, task, source), nil
}

func decodeWorkflowEarlyStopPrompt(queued *messagequeue.QueuedMessage) (
	workflowEarlyStopPrompt,
	bool,
	bool,
	error,
) {
	if queued == nil || queued.Metadata == nil {
		return workflowEarlyStopPrompt{}, false, false, nil
	}
	raw, exists := queued.Metadata[workflowEarlyStopPromptMetadataKey]
	if !exists {
		return workflowEarlyStopPrompt{}, false, false, nil
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return workflowEarlyStopPrompt{}, true, false, err
	}
	var prompt workflowEarlyStopPrompt
	if err := json.Unmarshal(encoded, &prompt); err != nil {
		return workflowEarlyStopPrompt{}, true, false, nil
	}
	validKind := prompt.Kind == workflowEarlyStopPromptContinue || prompt.Kind == workflowEarlyStopPromptHelp
	valid := validKind && prompt.SessionID != "" && prompt.StepID != "" && prompt.EntryID >= 0 &&
		prompt.TurnID != "" && prompt.Count > 0
	return prompt, true, valid, nil
}

func (s *Service) loadWorkflowEarlyStopPromptState(
	ctx context.Context,
	taskID string,
	prompt workflowEarlyStopPrompt,
) (*models.TaskSession, *models.Task, *wfmodels.WorkflowStep, models.WorkflowEarlyStopRecord, bool, error) {
	source, record, stale, err := s.loadWorkflowEarlyStopPromptSource(ctx, taskID, prompt)
	if err != nil || stale {
		return nil, nil, nil, models.WorkflowEarlyStopRecord{}, true, err
	}
	task, stale, err := s.loadWorkflowEarlyStopPromptTask(ctx, taskID, prompt.StepID)
	if err != nil || stale {
		return nil, nil, nil, models.WorkflowEarlyStopRecord{}, true, err
	}
	step, stale, err := s.loadWorkflowEarlyStopPromptStep(ctx, prompt)
	if err != nil || stale {
		return nil, nil, nil, models.WorkflowEarlyStopRecord{}, true, err
	}
	return source, task, step, record, false, nil
}

func (s *Service) loadWorkflowEarlyStopPromptSource(
	ctx context.Context,
	taskID string,
	prompt workflowEarlyStopPrompt,
) (*models.TaskSession, models.WorkflowEarlyStopRecord, bool, error) {
	source, err := s.repo.GetTaskSession(ctx, prompt.SessionID)
	if err != nil {
		return nil, models.WorkflowEarlyStopRecord{}, true, err
	}
	if source == nil || source.TaskID != taskID {
		return nil, models.WorkflowEarlyStopRecord{}, true, nil
	}
	record, ok := models.LoadWorkflowEarlyStopRecord(source.Metadata)
	if !ok || record.Pending || record.StepID != prompt.StepID || record.EntryID != prompt.EntryID ||
		record.TurnID != prompt.TurnID || record.Count != prompt.Count ||
		(prompt.Kind == workflowEarlyStopPromptHelp && !record.AskedInitial) {
		return nil, models.WorkflowEarlyStopRecord{}, true, nil
	}
	return source, record, false, nil
}

func (s *Service) loadWorkflowEarlyStopPromptTask(
	ctx context.Context,
	taskID, stepID string,
) (*models.Task, bool, error) {
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil || taskArchived(task) || task.WorkflowStepID != stepID {
		return nil, true, err
	}
	return task, false, nil
}

func (s *Service) loadWorkflowEarlyStopPromptStep(
	ctx context.Context,
	prompt workflowEarlyStopPrompt,
) (*wfmodels.WorkflowStep, bool, error) {
	step, err := s.workflowStepGetter.GetStep(ctx, prompt.StepID)
	if err != nil || step == nil || step.EarlyStop == nil || !step.AutoAdvanceRequiresSignal ||
		!workflowStepHasCompletionMove(step) || step.EarlyStop.Validate() != nil {
		return nil, true, err
	}
	if workflowEarlyStopPromptCountIsInvalid(prompt, step) {
		return nil, true, nil
	}
	return step, false, nil
}

func workflowEarlyStopPromptCountIsInvalid(prompt workflowEarlyStopPrompt, step *wfmodels.WorkflowStep) bool {
	return (prompt.Kind == workflowEarlyStopPromptContinue && prompt.Count > step.EarlyStop.MaxContinues) ||
		(prompt.Kind == workflowEarlyStopPromptHelp && prompt.Count < step.EarlyStop.MaxContinues)
}

func (s *Service) workflowEarlyStopPromptHasWorkflowCompletion(
	ctx context.Context,
	task *models.Task,
	source *models.TaskSession,
	step *wfmodels.WorkflowStep,
	prompt workflowEarlyStopPrompt,
	record models.WorkflowEarlyStopRecord,
) (bool, error) {
	entryID, owner := s.workflowEarlyStopOwner(ctx, task, source, step)
	if !owner || entryID != prompt.EntryID || record.EntryID != prompt.EntryID {
		return true, nil
	}
	if s.workflowEarlyStopHasCompletionSignal(ctx, task.ID, step.ID, source) {
		return true, nil
	}
	if s.workflowCompletionStateStore != nil {
		evaluation, err := s.workflowCompletionStateStore.GetWorkflowCompletionEvaluation(ctx, task.ID)
		if err != nil {
			return true, err
		}
		if evaluation != nil && evaluation.StepID == step.ID && evaluation.EntryID == prompt.EntryID {
			return true, nil
		}
	}
	waitReader, ok := s.repo.(workflowWaitTurnReader)
	if !ok {
		return true, errors.New("workflow wait reader is unavailable")
	}
	waiting, err := waitReader.HasWorkflowWaitForTurn(ctx, task.ID, source.ID, source.QueueIncarnationID, prompt.TurnID)
	return waiting, err
}

func workflowEarlyStopPromptTargetsWrongSession(
	identity messagequeue.QueueSessionIdentity,
	prompt workflowEarlyStopPrompt,
	task *models.Task,
	source *models.TaskSession,
) bool {
	if prompt.Kind == workflowEarlyStopPromptContinue {
		return identity.SessionID != source.ID
	}
	initial, exists := models.LoadWorkflowInitialSessionSnapshot(task.Metadata)
	return !exists || initial.SessionID != identity.SessionID || initial.SessionID == source.ID
}
