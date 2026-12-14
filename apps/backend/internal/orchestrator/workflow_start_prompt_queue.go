package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/messagequeue"
)

const metaKeyWorkflowStartPromptEntry = "workflow_start_prompt_entry"

var (
	errWorkflowStartPromptEntrySuperseded  = errors.New("queued workflow prompt entry was superseded")
	errWorkflowStartPromptEntryUnavailable = errors.New("queued workflow prompt entry could not be validated")
)

type workflowStartPromptEntryMetadata struct {
	WorkflowID          string `json:"workflow_id"`
	WorkflowStepID      string `json:"workflow_step_id"`
	TransitionID        string `json:"transition_id"`
	LifecycleGeneration string `json:"lifecycle_generation"`
}

func workflowStartPromptEntryMetadataValue(identity messagequeue.WorkflowEntryIdentity) workflowStartPromptEntryMetadata {
	return workflowStartPromptEntryMetadata{
		WorkflowID:          identity.WorkflowID,
		WorkflowStepID:      identity.WorkflowStepID,
		TransitionID:        strconv.FormatInt(identity.TransitionID, 10),
		LifecycleGeneration: strconv.FormatInt(identity.LifecycleGeneration, 10),
	}
}

func queuedWorkflowStartPromptEntry(queued *messagequeue.QueuedMessage) (*messagequeue.WorkflowEntryIdentity, error) {
	if queued == nil || queued.Metadata == nil {
		return nil, nil
	}
	raw, present := queued.Metadata[metaKeyWorkflowStartPromptEntry]
	if !present {
		return nil, nil
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: encode metadata: %v", errWorkflowStartPromptEntryUnavailable, err)
	}
	var stored workflowStartPromptEntryMetadata
	if err := json.Unmarshal(encoded, &stored); err != nil {
		return nil, fmt.Errorf("%w: decode metadata: %v", errWorkflowStartPromptEntryUnavailable, err)
	}
	transitionID, err := strconv.ParseInt(stored.TransitionID, 10, 64)
	if err != nil || transitionID <= 0 {
		return nil, fmt.Errorf("%w: transition id is invalid", errWorkflowStartPromptEntryUnavailable)
	}
	lifecycleGeneration, err := strconv.ParseInt(stored.LifecycleGeneration, 10, 64)
	if err != nil || lifecycleGeneration < 0 {
		return nil, fmt.Errorf("%w: lifecycle generation is invalid", errWorkflowStartPromptEntryUnavailable)
	}
	if stored.WorkflowStepID == "" {
		return nil, fmt.Errorf("%w: metadata is incomplete", errWorkflowStartPromptEntryUnavailable)
	}
	return &messagequeue.WorkflowEntryIdentity{
		WorkflowID:          stored.WorkflowID,
		WorkflowStepID:      stored.WorkflowStepID,
		TransitionID:        transitionID,
		LifecycleGeneration: lifecycleGeneration,
	}, nil
}

func (s *Service) validateWorkflowStartPromptEntry(
	ctx context.Context,
	taskID string,
	entry *messagequeue.WorkflowEntryIdentity,
) error {
	if entry == nil {
		return nil
	}
	reader, ok := s.repo.(workflowStartPromptTransitionReader)
	if !ok || s.messageQueue == nil {
		return errWorkflowStartPromptEntryUnavailable
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return fmt.Errorf("%w: read task: %v", errWorkflowStartPromptEntryUnavailable, err)
	}
	if task == nil {
		return fmt.Errorf("%w: task no longer exists", errWorkflowStartPromptEntrySuperseded)
	}
	if task.WorkflowID != entry.WorkflowID || task.WorkflowStepID != entry.WorkflowStepID {
		return fmt.Errorf("%w: task left workflow step %q", errWorkflowStartPromptEntrySuperseded, entry.WorkflowStepID)
	}
	transitionID, err := reader.GetLatestTaskStepTransitionID(ctx, taskID)
	if err != nil {
		return fmt.Errorf("%w: read transition: %v", errWorkflowStartPromptEntryUnavailable, err)
	}
	if transitionID != entry.TransitionID {
		return fmt.Errorf("%w: task re-entered workflow step %q", errWorkflowStartPromptEntrySuperseded, entry.WorkflowStepID)
	}
	generation, err := s.messageQueue.LifecycleGeneration(ctx, taskID)
	if err != nil {
		return fmt.Errorf("%w: read lifecycle generation: %v", errWorkflowStartPromptEntryUnavailable, err)
	}
	if generation != entry.LifecycleGeneration {
		return fmt.Errorf("%w: task lifecycle changed", errWorkflowStartPromptEntrySuperseded)
	}
	return nil
}
