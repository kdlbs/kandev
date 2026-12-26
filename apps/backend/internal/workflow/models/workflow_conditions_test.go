package models

import (
	"encoding/json"
	"testing"

	taskmodels "github.com/kandev/kandev/internal/task/models"
)

func TestWorkflowConditions(t *testing.T) {
	t.Run("conditions-1", func(t *testing.T) {
		t.Run("v4 export round trips conditions and selects maximum version", func(t *testing.T) {
			policy := &CompletionConditions{
				Version: CompletionConditionsVersion, State: CompletionRequestStateReady,
				RequiredCI: true, ResolvedThreads: true, HumanApproval: true,
			}
			workflow := &taskmodels.Workflow{ID: "workflow", Name: "Review"}
			step := &WorkflowStep{
				ID: "review", Name: "Review", Position: 0, CompletionConditions: policy,
				Events: StepEvents{OnTurnComplete: []OnTurnCompleteAction{{Type: OnTurnCompleteMoveToNext}}},
			}
			export, err := BuildWorkflowExportWithError([]*taskmodels.Workflow{workflow}, map[string][]*WorkflowStep{"workflow": {step}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if export.Version != CompletionConditionsExportVersion {
				t.Fatalf("export version = %d, want %d", export.Version, CompletionConditionsExportVersion)
			}
			if err := export.Validate(); err != nil {
				t.Fatalf("validate export: %v", err)
			}
			encoded, err := json.Marshal(export)
			if err != nil {
				t.Fatal(err)
			}
			var decoded WorkflowExport
			if err := json.Unmarshal(encoded, &decoded); err != nil {
				t.Fatal(err)
			}
			if err := decoded.Validate(); err != nil {
				t.Fatalf("validate decoded export: %v", err)
			}
			got := decoded.Workflows[0].Steps[0].CompletionConditions
			if got == nil || *got != *policy {
				t.Fatalf("round-trip conditions = %+v, want %+v", got, policy)
			}
		})

		t.Run("older export rejects conditions", func(t *testing.T) {
			export := &WorkflowExport{
				Version: ProfileOptionsExportVersion, Type: ExportType,
				Workflows: []WorkflowPortable{{Name: "Review", Steps: []StepPortable{{
					Name: "Review", Position: 0, CompletionConditions: &CompletionConditions{
						Version: CompletionConditionsVersion, State: CompletionRequestStateOpen,
					},
				}}}},
			}
			if err := export.Validate(); err == nil {
				t.Fatal("older export accepted completion conditions")
			}
		})

		t.Run("unknown nested version is rejected", func(t *testing.T) {
			var export WorkflowExport
			data := []byte(`{"version":4,"type":"kandev_workflow","workflows":[{"name":"Review","steps":[{"name":"Review","position":0,"completion_conditions":{"version":9,"state":"ready"}}]}]}`)
			if err := json.Unmarshal(data, &export); err != nil {
				t.Fatal(err)
			}
			if err := export.Validate(); err == nil {
				t.Fatal("unknown completion conditions version was accepted")
			}
		})

		t.Run("case-insensitive explicit reset is preserved", func(t *testing.T) {
			var step StepPortable
			if err := json.Unmarshal([]byte(`{"Name":"Review","Completion_Conditions":null}`), &step); err != nil {
				t.Fatalf("decode portable step: %v", err)
			}
			if !step.CompletionConditionsIsExplicit() || step.CompletionConditions != nil {
				t.Fatalf("case-insensitive explicit reset was lost: %+v", step)
			}
		})

		t.Run("ineligible portable steps reject conditions", func(t *testing.T) {
			export := &WorkflowExport{
				Version: CompletionConditionsExportVersion, Type: ExportType,
				Workflows: []WorkflowPortable{{Name: "Review", Steps: []StepPortable{{
					Name: "Review", Position: 0,
					CompletionConditions: &CompletionConditions{Version: CompletionConditionsVersion, State: CompletionRequestStateOpen},
				}}}},
			}
			if err := export.Validate(); err == nil {
				t.Fatal("portable event-only step accepted completion conditions")
			}
		})

		t.Run("conditions require a completion-only movable step", func(t *testing.T) {
			policy := &CompletionConditions{Version: CompletionConditionsVersion, State: CompletionRequestStateOpen}
			valid := &WorkflowStep{ID: "review", CompletionConditions: policy, Events: StepEvents{
				OnTurnComplete: []OnTurnCompleteAction{{Type: OnTurnCompleteMoveToNext}},
			}}
			if err := ValidateWorkflowStep(valid); err != nil {
				t.Fatalf("valid conditions: %v", err)
			}
			invalid := &WorkflowStep{ID: "review", CompletionConditions: policy, CompleteTaskOnEnter: true, Events: valid.Events}
			if err := ValidateWorkflowStep(invalid); err == nil {
				t.Fatal("conditions allowed with completion on entry")
			}
			invalid = &WorkflowStep{ID: "review", CompletionConditions: policy, Events: StepEvents{
				OnTurnComplete: valid.Events.OnTurnComplete,
				OnTurnStart:    []OnTurnStartAction{{Type: OnTurnStartMoveToNext}},
			}}
			if err := ValidateWorkflowStep(invalid); err == nil {
				t.Fatal("conditions allowed with an automatic move outside turn completion")
			}
		})
	})
}
