package orchestrator

import (
	"context"
	"fmt"

	settings "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	"go.uber.org/zap"
)

type workflowRuleProfileReader interface {
	GetAgentProfile(context.Context, string) (*settings.AgentProfile, error)
}

func (s *Service) SetWorkflowRuleProfiles(profiles workflowRuleProfileReader) {
	s.workflowRuleProfiles = profiles
}

func (s *Service) ruleProfile(task *models.Task, step *wfmodels.WorkflowStep) (string, error) {
	if task == nil || step == nil || !s.hasAgentRules(task, step) {
		return "", nil
	}
	initial, known := models.LoadWorkflowInitialAgent(task.Metadata)
	if !known {
		if s.logger != nil {
			s.logger.Debug("unknown initial workflow agent", zap.String("task_id", task.ID), zap.String("step_id", step.ID))
		}
		return "", nil
	}
	if step.ID == initial.WorkflowStepID {
		return "", nil
	}
	family, ambiguous := s.resolveSessionAgentFamily(initial.AgentName)
	if ambiguous {
		return "", fmt.Errorf("ambiguous initial agent %q", initial.AgentName)
	}
	rules, err := agentRulesForTask(task, step)
	if err != nil {
		return "", err
	}
	return s.matchInitialFamily(rules, family)
}

// chosenForStep reports whether a move chose an agent for this step of the task.
func chosenForStep(task *models.Task, step *wfmodels.WorkflowStep) bool {
	if task == nil || step == nil || task.WorkflowID != step.WorkflowID {
		return false
	}
	binding, ok := task.WorkflowAgentOverrides.BindingFor(step.WorkflowID, step.ID)
	return ok && binding.Chosen
}

// hasAgentRules reports whether agent rules can select the step's profile for
// this task. An agent chosen in a move replaces them.
func (s *Service) hasAgentRules(task *models.Task, step *wfmodels.WorkflowStep) bool {
	if task == nil || step == nil || step.SessionTarget != nil || chosenForStep(task, step) {
		return false
	}
	if recorded, pinned := workflowProfileSnapshotForStep(task, step).StepRules(step.ID); pinned {
		return len(recorded) > 0
	}
	return step.HasOnEnterAction(wfmodels.OnEnterSelectAgentProfile)
}

// agentRulesForTask returns the rules recorded when the task was pinned, or the
// step's current rules for an unpinned task and a step added after capture.
func agentRulesForTask(task *models.Task, step *wfmodels.WorkflowStep) ([]wfmodels.AgentRule, error) {
	if recorded, pinned := workflowProfileSnapshotForStep(task, step).StepRules(step.ID); pinned {
		rules := make([]wfmodels.AgentRule, 0, len(recorded))
		for _, rule := range recorded {
			rules = append(rules, wfmodels.AgentRule{InitialAgentName: rule.InitialAgentName, AgentProfileID: rule.ProfileID})
		}
		return rules, nil
	}
	return step.Events.AgentRules()
}

func (s *Service) matchInitialFamily(rules []wfmodels.AgentRule, family string) (string, error) {
	var selected string
	for _, rule := range rules {
		switch s.classifyRuleAgentFamily(rule.InitialAgentName, family) {
		case ruleAmbiguousForSession:
			return "", fmt.Errorf("ambiguous agent rule for %q", family)
		case ruleGovernsSession:
			if selected != "" {
				return "", fmt.Errorf("multiple agent rules for %q", family)
			}
			selected = rule.AgentProfileID
		}
	}
	return selected, nil
}

func (s *Service) checkRuleProfile(ctx context.Context, task *models.Task, step *wfmodels.WorkflowStep, reuse bool) error {
	id, err := s.ruleProfile(task, step)
	if err != nil || id == "" {
		return err
	}
	if s.workflowRuleProfiles == nil {
		return fmt.Errorf("profile lookup unavailable for step %q", step.ID)
	}
	p, err := s.workflowRuleProfiles.GetAgentProfile(ctx, id)
	if err != nil || p == nil || p.DeletedAt != nil || p.WorkspaceID != "" && p.WorkspaceID != task.WorkspaceID || !reuse && !p.Enabled {
		return fmt.Errorf("profile %q unavailable for step %q", id, step.ID)
	}
	return nil
}
