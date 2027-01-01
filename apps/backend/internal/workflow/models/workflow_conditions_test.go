package models

import (
	"encoding/json"
	"testing"

	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestWorkflowConditions(t *testing.T) {
	t.Run("portable_named_moves", func(t *testing.T) {
		t.Run("round trip", testNamedCompletionMoveRoundTrip)
		t.Run("eligibility and diagnostics", testPortableCompletionMoveEligibility)
	})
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

func testNamedCompletionMoveRoundTrip(t *testing.T) {
	workflow := &taskmodels.Workflow{ID: "flow", Name: "Review"}
	policy := &CompletionConditions{
		Version: CompletionConditionsVersion, State: CompletionRequestStateReady,
		RequiredCI: true, ResolvedThreads: true,
	}
	guard := map[string]any{"wait_for_quorum": map[string]any{"role": "reviewer", "threshold": "all_approve"}}
	for _, version := range []int{CompletionConditionsExportVersion, AgentRulesExportVersion} {
		source := &WorkflowStep{
			ID: "review", Name: "Review", Position: 10, CompletionConditions: policy, AutoAdvanceRequiresSignal: true,
			Events: StepEvents{OnTurnComplete: []OnTurnCompleteAction{{
				Type: OnTurnCompleteMoveToStep, Config: map[string]any{"step_id": "done", "if": guard},
			}}},
		}
		if version == AgentRulesExportVersion {
			source.Events.OnEnter = []OnEnterAction{{
				Type: OnEnterSelectAgentProfile, Config: map[string]any{"rules": []AgentRule{{InitialAgentName: "codex", AgentProfileID: "review-profile"}}},
			}}
		}
		export, err := BuildWorkflowExportWithError([]*taskmodels.Workflow{workflow}, map[string][]*WorkflowStep{
			workflow.ID: {source, {ID: "done", Name: "Done", Position: 0}, {ID: "qa", Name: "QA", Position: 5}},
		}, func(string) *AgentProfilePortable {
			return &AgentProfilePortable{AgentName: "claude", ProfileName: "Review"}
		})
		require.NoError(t, err)
		require.Equal(t, version, export.Version)
		forEachCompletionMoveEncoding(t, export, func(t *testing.T, decoded *WorkflowExport) {
			require.NoError(t, decoded.Validate(), "export version %d", version)
			require.NoError(t, decoded.Validate(), "validate the same document again")
			step := decoded.Workflows[0].Steps[0]
			require.Equal(t, policy, step.CompletionConditions)
			require.True(t, step.AutoAdvanceRequiresSignal)
			move := step.Events.OnTurnComplete[0]
			require.Equal(t, OnTurnCompleteMoveToStep, move.Type)
			require.Contains(t, move.Config, "step_position")
			require.Zero(t, move.Config["step_position"])
			require.NotContains(t, move.Config, "step_id")
			require.Equal(t, guard, move.Config["if"])
		})
	}
}

func testPortableCompletionMoveEligibility(t *testing.T) {
	move := func(config map[string]any) OnTurnCompleteAction {
		return OnTurnCompleteAction{Type: OnTurnCompleteMoveToStep, Config: config}
	}
	self := move(map[string]any{"step_position": 2})
	next := OnTurnCompleteAction{Type: OnTurnCompleteMoveToNext}
	guardedSelf := move(map[string]any{"step_position": 2, "wait_for_quorum": map[string]any{"role": "reviewer", "threshold": "all_approve"}})
	const policyError = "invalid completion_conditions"
	for _, test := range []struct {
		name       string
		actions    []OnTurnCompleteAction
		wantError  string
		policyFree bool
		onPRMerged []GenericAction
		terminal   bool
	}{
		{name: "self", actions: []OnTurnCompleteAction{self}, wantError: policyError},
		{name: "self blocks later next", actions: []OnTurnCompleteAction{self, next}, wantError: policyError},
		{name: "guarded self can fall through", actions: []OnTurnCompleteAction{guardedSelf, next}},
		{name: "self with conflicting ID", actions: []OnTurnCompleteAction{move(map[string]any{"step_position": 2, "step_id": "a-different-step"})}, wantError: policyError},
		{name: "position overrides stale ID", actions: []OnTurnCompleteAction{move(map[string]any{"step_position": 8, "step_id": "stale-step"})}},
		{name: "approval only", actions: []OnTurnCompleteAction{move(map[string]any{"step_position": 8, "requires_approval": true})}, wantError: policyError},
		{name: "mixed moves", actions: []OnTurnCompleteAction{move(map[string]any{"step_position": 8})}, onPRMerged: []GenericAction{{Type: GenericActionMoveToNext}}, wantError: policyError},
		{name: "completion on entry", actions: []OnTurnCompleteAction{next}, terminal: true, wantError: policyError},
		{name: "policy-free self before next", actions: []OnTurnCompleteAction{self, next}, policyFree: true},
		{name: "missing position", actions: []OnTurnCompleteAction{move(map[string]any{"step_id": "stale-step"})}, wantError: "step \"Review\" on_turn_complete: move_to_step action missing step_position"},
		{name: "string position", actions: []OnTurnCompleteAction{move(map[string]any{"step_position": "8"})}, wantError: "step_position has unexpected type"},
		{name: "fractional position", actions: []OnTurnCompleteAction{move(map[string]any{"step_position": 8.5})}, wantError: "step_position has unexpected type"},
		{name: "unknown position", actions: []OnTurnCompleteAction{move(map[string]any{"step_position": 7})}, wantError: "step_position 7 does not match any step"},
	} {
		t.Run(test.name, func(t *testing.T) {
			step := StepPortable{
				Name: "Review", Position: 2, CompleteTaskOnEnter: test.terminal,
				Events: StepEvents{OnTurnComplete: test.actions, OnPRMerged: test.onPRMerged},
			}
			version := LegacyExportVersion
			if !test.policyFree {
				version = CompletionConditionsExportVersion
				step.CompletionConditions = &CompletionConditions{Version: CompletionConditionsVersion, State: CompletionRequestStateReady}
			}
			export := &WorkflowExport{Version: version, Type: ExportType, Workflows: []WorkflowPortable{{
				Name: "Review flow", Steps: []StepPortable{step, {Name: "Done", Position: 8}},
			}}}
			forEachCompletionMoveEncoding(t, export, func(t *testing.T, decoded *WorkflowExport) {
				if test.wantError == "" {
					require.NoError(t, decoded.Validate())
					return
				}
				require.ErrorContains(t, decoded.Validate(), test.wantError)
			})
		})
	}
}

func forEachCompletionMoveEncoding(t *testing.T, export *WorkflowExport, check func(*testing.T, *WorkflowExport)) {
	t.Helper()
	for _, codec := range []struct {
		name      string
		marshal   func(any) ([]byte, error)
		unmarshal func([]byte, any) error
	}{
		{name: "yaml", marshal: yaml.Marshal, unmarshal: yaml.Unmarshal},
		{name: "json", marshal: json.Marshal, unmarshal: json.Unmarshal},
	} {
		t.Run(codec.name, func(t *testing.T) {
			data, err := codec.marshal(export)
			require.NoError(t, err)
			var decoded WorkflowExport
			require.NoError(t, codec.unmarshal(data, &decoded))
			check(t, &decoded)
		})
	}
}
