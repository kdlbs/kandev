package models

import (
	"context"
	"errors"
)

type CompletionStepReader interface {
	GetStep(context.Context, string) (*WorkflowStep, error)
	GetNextStepByPosition(context.Context, string, int) (*WorkflowStep, error)
	GetPreviousStepByPosition(context.Context, string, int) (*WorkflowStep, error)
}

// CompletionTarget checks actual workflow edges. AdvancesOnTurnComplete reports
// configuration only, including next and previous at the boundary of a workflow.
func (s *WorkflowStep) CompletionTarget(ctx context.Context, r CompletionStepReader) (target *WorkflowStep, ambiguous bool, err error) {
	for _, a := range s.Events.OnTurnComplete {
		if a.Config["requires_approval"] == true {
			continue
		}
		dest, skip, lookupErr := s.completionActionTarget(ctx, r, a)
		if lookupErr != nil {
			return nil, false, lookupErr
		}
		if skip {
			continue
		}
		if dest != nil && dest.WorkflowID == s.WorkflowID && dest.ID != s.ID {
			if target != nil && target.ID != dest.ID {
				ambiguous = true
			}
			target = dest
		}
		if !hasOnTurnCompleteQuorumGuard(a.Config) {
			break
		}
	}
	return target, ambiguous, nil
}

func (s *WorkflowStep) completionActionTarget(ctx context.Context, r CompletionStepReader, a OnTurnCompleteAction) (*WorkflowStep, bool, error) {
	var dest *WorkflowStep
	var err error
	switch a.Type {
	case OnTurnCompleteMoveToNext:
		dest, err = r.GetNextStepByPosition(ctx, s.WorkflowID, s.Position)
	case OnTurnCompleteMoveToPrevious:
		dest, err = r.GetPreviousStepByPosition(ctx, s.WorkflowID, s.Position)
	case OnTurnCompleteMoveToStep:
		id, _ := a.Config["step_id"].(string)
		if id == "" {
			return nil, true, nil
		}
		if id == s.ID {
			return nil, false, nil
		}
		dest, err = r.GetStep(ctx, id)
		if errors.Is(err, ErrWorkflowStepNotFound) {
			return nil, false, nil
		}
	default:
		return nil, true, nil
	}
	return dest, false, err
}

func (s *WorkflowStep) MoveTriggers() []string {
	var result []string
	for _, a := range s.Events.OnTurnStart {
		switch a.Type {
		case OnTurnStartMoveToNext, OnTurnStartMoveToPrevious, OnTurnStartMoveToStep:
			result = append(result, "turn start")
		}
	}
	for _, a := range s.Events.OnTurnComplete {
		if a.Config["requires_approval"] == true {
			result = append(result, "approval")
		}
	}
	e := s.Events
	for _, group := range []struct {
		name    string
		actions []GenericAction
	}{
		{"PR merge", e.OnPRMerged}, {"PR closure", e.OnPRClosed}, {"approval", e.OnApprovalResolved}, {"child completion", e.OnChildrenCompleted}, {"comment", e.OnComment}, {"blocker resolution", e.OnBlockerResolved}, {"heartbeat", e.OnHeartbeat}, {"budget alert", e.OnBudgetAlert}, {"agent error", e.OnAgentError},
	} {
		for _, a := range group.actions {
			if a.Type == GenericActionMoveToStep || a.Type == GenericActionMoveToNext || a.Type == GenericActionMoveToPrevious {
				result = append(result, group.name)
				break
			}
		}
	}
	return result
}
