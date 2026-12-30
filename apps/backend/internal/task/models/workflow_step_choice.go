package models

import (
	"fmt"
	"sort"
	"strings"
)

// BindingFor returns the saved task choice for a step, including a binding
// whose source and replacement profile IDs are equal.
func (o *WorkflowAgentOverrides) BindingFor(workflowID, stepID string) (WorkflowAgentOverrideBinding, bool) {
	if o == nil || strings.TrimSpace(workflowID) == "" || o.WorkflowID != workflowID {
		return WorkflowAgentOverrideBinding{}, false
	}
	for _, binding := range o.Steps {
		if binding.StepID == stepID {
			return binding, true
		}
	}
	return WorkflowAgentOverrideBinding{}, false
}

// SetWorkflowStepChoice applies one move's single-step choice edit to an
// existing task map. A nonempty chosenProfileID replaces only that step's
// entry; an empty chosenProfileID removes it. A map scoped to another
// workflow is replaced by the current workflow's map. The stored source is
// always nonempty: an absent baseline stores the chosen profile in both ID
// fields so older readers can still route the replacement.
func SetWorkflowStepChoice(
	existing *WorkflowAgentOverrides,
	workflowID, stepID, sourceProfileID, chosenProfileID string,
) (*WorkflowAgentOverrides, error) {
	workflowID = strings.TrimSpace(workflowID)
	stepID = strings.TrimSpace(stepID)
	sourceProfileID = strings.TrimSpace(sourceProfileID)
	chosenProfileID = strings.TrimSpace(chosenProfileID)
	if workflowID == "" || stepID == "" {
		return nil, fmt.Errorf("%w: workflow_id and step_id are required", ErrInvalidWorkflowAgentOverrides)
	}
	if chosenProfileID != "" && sourceProfileID == "" {
		sourceProfileID = chosenProfileID
	}
	next := &WorkflowAgentOverrides{WorkflowID: workflowID}
	if existing != nil && existing.WorkflowID == workflowID {
		for _, binding := range existing.Steps {
			if binding.StepID == stepID {
				continue
			}
			next.Steps = append(next.Steps, binding)
		}
	}
	if chosenProfileID != "" {
		next.Steps = append(next.Steps, WorkflowAgentOverrideBinding{
			StepID:               stepID,
			SourceProfileID:      sourceProfileID,
			ReplacementProfileID: chosenProfileID,
			Chosen:               true,
		})
	}
	if len(next.Steps) == 0 {
		return nil, nil
	}
	sort.SliceStable(next.Steps, func(i, j int) bool {
		return next.Steps[i].StepID < next.Steps[j].StepID
	})
	if err := next.Validate(); err != nil {
		return nil, err
	}
	return next, nil
}

// WorkflowStepChoiceEdit carries the validated routing inputs a move's
// single-step choice edit was prepared against. The repository compares them
// against the locked rows before applying ChosenProfileID to the locked map.
type WorkflowStepChoiceEdit struct {
	WorkflowID                 string
	TargetStepID               string
	ExpectedTaskWorkflowID     string
	ExpectedTaskStepID         string
	ExpectedSnapshot           string
	ExpectedSavedChoice        bool
	ExpectedSavedSourceID      string
	ExpectedSavedReplacementID string
	ExpectedStepProfileID      string
	ExpectedSessionTargetJSON  string
	ExpectedWorkflowDefaultID  string
	SourceProfileID            string
	ChosenProfileID            string
}
