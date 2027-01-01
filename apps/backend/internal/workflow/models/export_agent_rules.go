package models

import "fmt"

const AgentRulesExportVersion = 5

func exportAgentRules(events StepEvents, resolve AgentProfileResolver) error {
	for i, action := range events.OnEnter {
		if action.Type != OnEnterSelectAgentProfile {
			continue
		}
		rules, err := ParseAgentRules(action, false)
		if err != nil {
			return err
		}
		for j := range rules {
			r := &rules[j]
			if resolve != nil {
				r.AgentProfile = exportProfileOptions(resolve(r.AgentProfileID))
			}
			if r.AgentProfile == nil || r.AgentProfile.AgentName == "" {
				return fmt.Errorf("unresolved profile for initial agent %q", r.InitialAgentName)
			}
			r.AgentProfileID = ""
		}
		events.OnEnter[i].Config = map[string]any{"rules": rules}
	}
	return nil
}

func validatePortableAgentRules(action OnEnterAction, version int) error {
	if version < AgentRulesExportVersion {
		return fmt.Errorf("select_agent_profile requires export version 5")
	}
	rules, err := ParseAgentRules(action, true)
	if err != nil {
		return err
	}
	for _, r := range rules {
		if r.AgentProfile.AgentName == "" {
			return fmt.Errorf("agent_name required for %q", r.InitialAgentName)
		}
		if err := validatePortableProfile(r.AgentProfile, version); err != nil {
			return err
		}
	}
	return nil
}
