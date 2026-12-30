package models

import "testing"

func TestAgentRuleValidation(t *testing.T) {
	rule := map[string]any{"initial_agent_name": "codex", "agent_profile_id": "review"}
	action := OnEnterAction{Type: "select_agent_profile", Config: map[string]any{"rules": []any{rule}}}
	events := StepEvents{OnEnter: []OnEnterAction{action}}
	if err := ValidateStepEventsWithRouting(events, true, false); err != nil {
		t.Fatal(err)
	}
	if ValidateStepEventsWithRouting(events, false, true) == nil {
		t.Error("allowed session target")
	}
	for _, rules := range [][]any{nil, {rule, rule}, {map[string]any{"initial_agent_name": " "}}, {"bad"}} {
		action.Config["rules"] = rules
		if ValidateStepEvents(events, false) == nil {
			t.Errorf("accepted invalid rules %v", rules)
		}
	}
}
