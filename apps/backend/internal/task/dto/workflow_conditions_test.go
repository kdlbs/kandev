package dto

import (
	"encoding/json"
	"testing"

	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

func TestWorkflowConditions(t *testing.T) {
	policy := &wfmodels.CompletionConditions{
		Version: wfmodels.CompletionConditionsVersion, State: wfmodels.CompletionRequestStateReady,
		RequiredCI: true, ResolvedThreads: true,
	}
	step := FromWorkflowStep(&wfmodels.WorkflowStep{ID: "review", CompletionConditions: policy})
	if step.CompletionConditions == nil || *step.CompletionConditions != *policy {
		t.Fatalf("DTO completion conditions = %+v, want %+v", step.CompletionConditions, policy)
	}
	encoded, err := json.Marshal(step)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &payload); err != nil {
		t.Fatal(err)
	}
	if _, ok := payload["completion_conditions"]; !ok {
		t.Fatal("workflow step DTO omitted completion conditions")
	}
}

func TestWorkflowStepDTOCarriesEarlyStopPolicy(t *testing.T) {
	policy := &wfmodels.EarlyStopPolicy{MaxContinues: 4, Then: wfmodels.EarlyStopThenInitialAgent}
	step := FromWorkflowStep(&wfmodels.WorkflowStep{ID: "implement", EarlyStop: policy})
	if step.EarlyStop == nil || *step.EarlyStop != *policy {
		t.Fatalf("DTO early stop policy = %+v, want %+v", step.EarlyStop, policy)
	}
	encoded, err := json.Marshal(step)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &payload); err != nil {
		t.Fatal(err)
	}
	if _, ok := payload["early_stop"]; !ok {
		t.Fatal("workflow step DTO omitted early_stop")
	}
}
