package models

import (
	"encoding/json"
	"fmt"
	"strings"
)

const OnEnterSelectAgentProfile OnEnterActionType = "select_agent_profile"

type AgentRule struct {
	InitialAgentName string                `json:"initial_agent_name" yaml:"initial_agent_name"`
	AgentProfileID   string                `json:"agent_profile_id,omitempty" yaml:"agent_profile_id,omitempty"`
	AgentProfile     *AgentProfilePortable `json:"agent_profile,omitempty" yaml:"agent_profile,omitempty"`
}

func ParseAgentRules(action OnEnterAction, portable bool) ([]AgentRule, error) {
	var rules []AgentRule
	raw, err := json.Marshal(action.Config["rules"])
	if err != nil || json.Unmarshal(raw, &rules) != nil || len(rules) == 0 {
		return nil, fmt.Errorf("select_agent_profile requires a nonempty rules array")
	}
	seen := map[string]bool{}
	for i := range rules {
		r := &rules[i]
		r.InitialAgentName = strings.TrimSpace(r.InitialAgentName)
		r.AgentProfileID = strings.TrimSpace(r.AgentProfileID)
		if r.InitialAgentName == "" || seen[r.InitialAgentName] {
			return nil, fmt.Errorf("missing or duplicate initial agent %q", r.InitialAgentName)
		}
		seen[r.InitialAgentName] = true
		hasLocalID := r.AgentProfileID != ""
		hasDescriptor := r.AgentProfile != nil
		if hasDescriptor != portable || hasLocalID == hasDescriptor {
			return nil, fmt.Errorf("invalid profile for initial agent %q", r.InitialAgentName)
		}
	}
	return rules, nil
}

// AgentRules returns the local agent rules declared on step entry, or nil when
// the step has none.
func (e StepEvents) AgentRules() ([]AgentRule, error) {
	for _, action := range e.OnEnter {
		if action.Type == OnEnterSelectAgentProfile {
			return ParseAgentRules(action, false)
		}
	}
	return nil, nil
}

// HasEntryEffects reports whether entering the step does more than select its
// agent profile.
func (s *WorkflowStep) HasEntryEffects() bool {
	for _, a := range s.Events.OnEnter {
		if a.Type != OnEnterSelectAgentProfile {
			return true
		}
	}
	return false
}
