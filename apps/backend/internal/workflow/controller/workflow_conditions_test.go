package controller

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/workflow/models"
)

func TestWorkflowConditions(t *testing.T) {
	t.Run("conditions-1", func(t *testing.T) {
		ctrl, writer, repo, _ := setupSelectionController(t, "edited")
		step, err := repo.GetStep(context.Background(), "edited")
		if err != nil {
			t.Fatal(err)
		}
		step.Events.OnTurnComplete = []models.OnTurnCompleteAction{{Type: models.OnTurnCompleteMoveToNext}}
		step.CompletionConditions = &models.CompletionConditions{
			Version: models.CompletionConditionsVersion, State: models.CompletionRequestStateReady, RequiredCI: true,
		}
		if err := writer.UpdateStep(context.Background(), step); err != nil {
			t.Fatalf("seed completion conditions: %v", err)
		}

		var omitted UpdateStepRequest
		if err := json.Unmarshal([]byte(`{"id":"edited","name":"Review"}`), &omitted); err != nil {
			t.Fatal(err)
		}
		if omitted.CompletionConditionsSet {
			t.Fatal("omitted completion conditions were marked as edited")
		}
		if _, err := ctrl.UpdateStep(context.Background(), omitted); err != nil {
			t.Fatalf("update unrelated field: %v", err)
		}
		step, err = repo.GetStep(context.Background(), "edited")
		if err != nil {
			t.Fatal(err)
		}
		if step.CompletionConditions == nil || step.CompletionConditions.State != models.CompletionRequestStateReady {
			t.Fatalf("unrelated update lost completion conditions: %+v", step.CompletionConditions)
		}

		var reset UpdateStepRequest
		if err := json.Unmarshal([]byte(`{"id":"edited","completion_conditions":null}`), &reset); err != nil {
			t.Fatal(err)
		}
		if !reset.CompletionConditionsSet || reset.CompletionConditions != nil {
			t.Fatal("explicit null did not represent a completion conditions reset")
		}
		if _, err := ctrl.UpdateStep(context.Background(), reset); err != nil {
			t.Fatalf("reset completion conditions: %v", err)
		}
		step, err = repo.GetStep(context.Background(), "edited")
		if err != nil {
			t.Fatal(err)
		}
		if step.CompletionConditions != nil {
			t.Fatalf("explicit reset retained completion conditions: %+v", step.CompletionConditions)
		}

		var caseInsensitive UpdateStepRequest
		if err := json.Unmarshal([]byte(`{"id":"edited","COMPLETION_CONDITIONS":{"version":1,"state":"ready"}}`), &caseInsensitive); err != nil {
			t.Fatalf("decode case-insensitive policy update: %v", err)
		}
		if !caseInsensitive.CompletionConditionsSet || caseInsensitive.CompletionConditions == nil {
			t.Fatalf("case-insensitive policy key was not treated as an explicit update: %+v", caseInsensitive)
		}
	})
}

func TestUpdateStepClearsEarlyStopOnExplicitNull(t *testing.T) {
	controller, writer, repo, _ := setupSelectionController(t, "edited")
	step, err := repo.GetStep(context.Background(), "edited")
	if err != nil {
		t.Fatal(err)
	}
	step.AutoAdvanceRequiresSignal = true
	step.Events.OnTurnComplete = []models.OnTurnCompleteAction{{Type: models.OnTurnCompleteMoveToNext}}
	step.EarlyStop = &models.EarlyStopPolicy{MaxContinues: 3, Then: models.EarlyStopThenUser}
	if err := writer.UpdateStep(context.Background(), step); err != nil {
		t.Fatalf("seed early-stop policy: %v", err)
	}

	var reset UpdateStepRequest
	if err := json.Unmarshal([]byte(`{"id":"edited","early_stop":null}`), &reset); err != nil {
		t.Fatalf("decode explicit null: %v", err)
	}
	if !reset.EarlyStopSet || reset.EarlyStop != nil {
		t.Fatalf("explicit null did not represent a policy clear: %+v", reset)
	}
	if _, err := controller.UpdateStep(context.Background(), reset); err != nil {
		t.Fatalf("clear early-stop policy: %v", err)
	}
	step, err = repo.GetStep(context.Background(), "edited")
	if err != nil {
		t.Fatal(err)
	}
	if step.EarlyStop != nil {
		t.Fatalf("explicit null retained early-stop policy: %+v", step.EarlyStop)
	}
}

func TestWorkflowEarlyStopUpdatePreservesAndClearsPolicy(t *testing.T) {
	ctrl, writer, repo, _ := setupSelectionController(t, "edited")
	step, err := repo.GetStep(context.Background(), "edited")
	if err != nil {
		t.Fatal(err)
	}
	step.AutoAdvanceRequiresSignal = true
	step.Events.OnTurnComplete = []models.OnTurnCompleteAction{{Type: models.OnTurnCompleteMoveToNext}}
	step.EarlyStop = &models.EarlyStopPolicy{MaxContinues: 3, Then: models.EarlyStopThenInitialAgent}
	if err := writer.UpdateStep(context.Background(), step); err != nil {
		t.Fatalf("seed early stop policy: %v", err)
	}

	var omitted UpdateStepRequest
	if err := json.Unmarshal([]byte(`{"id":"edited","name":"Review"}`), &omitted); err != nil {
		t.Fatal(err)
	}
	if omitted.EarlyStopSet {
		t.Fatal("omitted early_stop was marked as edited")
	}
	if _, err := ctrl.UpdateStep(context.Background(), omitted); err != nil {
		t.Fatalf("update unrelated field: %v", err)
	}
	step, err = repo.GetStep(context.Background(), "edited")
	if err != nil {
		t.Fatal(err)
	}
	if step.EarlyStop == nil || step.EarlyStop.MaxContinues != 3 {
		t.Fatalf("unrelated update lost early stop policy: %+v", step.EarlyStop)
	}

	var invalid UpdateStepRequest
	if err := json.Unmarshal([]byte(`{"id":"edited","early_stop":{"max_continues":21,"then":"user"}}`), &invalid); err != nil {
		t.Fatal(err)
	}
	if _, err := ctrl.UpdateStep(context.Background(), invalid); err == nil || !strings.Contains(err.Error(), "max_continues") {
		t.Fatalf("invalid policy error = %v, want max_continues", err)
	}
	step, err = repo.GetStep(context.Background(), "edited")
	if err != nil {
		t.Fatal(err)
	}
	if step.EarlyStop == nil || step.EarlyStop.MaxContinues != 3 {
		t.Fatalf("invalid update changed stored policy: %+v", step.EarlyStop)
	}

	var reset UpdateStepRequest
	if err := json.Unmarshal([]byte(`{"id":"edited","early_stop":null}`), &reset); err != nil {
		t.Fatal(err)
	}
	if !reset.EarlyStopSet || reset.EarlyStop != nil {
		t.Fatal("explicit null did not represent an early stop reset")
	}
	if _, err := ctrl.UpdateStep(context.Background(), reset); err != nil {
		t.Fatalf("clear policy: %v", err)
	}
	step, err = repo.GetStep(context.Background(), "edited")
	if err != nil {
		t.Fatal(err)
	}
	if step.EarlyStop != nil {
		t.Fatalf("explicit reset retained early stop policy: %+v", step.EarlyStop)
	}
}
