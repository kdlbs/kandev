package service

import (
	"context"
	"fmt"

	"github.com/kandev/kandev/internal/workflow/models"
)

func (s *Service) importWarnings(ctx context.Context, workspace string, workflows []models.WorkflowPortable) []ImportWarning {
	warnings := s.exclusionWarnings(ctx, workspace, workflows)
	for _, wf := range workflows {
		for _, step := range wf.Steps {
			for _, r := range stepRules(step.Events, true) {
				if s.matchRule(r.AgentProfile, "").ID == "" {
					warnings = append(warnings, ImportWarning{Code: "agent_rule_profile_unmatched", WorkflowName: wf.Name, StepName: step.Name, AgentName: r.InitialAgentName})
				}
			}
		}
	}
	return warnings
}

// Step events have passed document validation before binding.
func stepRules(events models.StepEvents, portable bool) []models.AgentRule {
	for _, a := range events.OnEnter {
		if a.Type == models.OnEnterSelectAgentProfile {
			rules, _ := models.ParseAgentRules(a, portable)
			return rules
		}
	}
	return nil
}

func (s *Service) matchRule(profile *models.AgentProfilePortable, current string) models.ProfileMatch {
	if s.lookupProfile != nil {
		match := s.lookupProfile(profile, current)
		if match.Reason != "" {
			match.ID = ""
		}
		return match
	}
	return models.ProfileMatch{ID: s.matchPortableProfile(profile, current)}
}

func (s *Service) bindRules(step models.StepPortable, old *models.WorkflowStep, strict bool) ([]models.AgentRule, string) {
	previous := map[string]string{}
	if old != nil {
		for _, r := range stepRules(old.Events, false) {
			previous[r.InitialAgentName] = r.AgentProfileID
		}
	}
	var bound []models.AgentRule
	for _, r := range stepRules(step.Events, true) {
		result := s.matchRule(r.AgentProfile, previous[r.InitialAgentName])
		if result.ID == "" {
			if strict {
				reason := result.Reason
				if reason == "" {
					reason = "no matching profile"
				}
				return nil, fmt.Sprintf("step %q initial agent %q: %s", step.Name, r.InitialAgentName, reason)
			}
			continue
		}
		bound = append(bound, models.AgentRule{InitialAgentName: r.InitialAgentName, AgentProfileID: result.ID})
	}
	return bound, ""
}

func applyAgentRules(events *models.StepEvents, rules []models.AgentRule) {
	for i, a := range events.OnEnter {
		if a.Type != models.OnEnterSelectAgentProfile {
			continue
		}
		if len(rules) == 0 {
			events.OnEnter = append(events.OnEnter[:i], events.OnEnter[i+1:]...)
		} else {
			events.OnEnter[i].Config = map[string]any{"rules": rules}
		}
		return
	}
}
