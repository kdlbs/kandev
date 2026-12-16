package move

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/workflow/models"
)

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.6
func TestNormalizeEntryOptions_RejectsConfigKeysThatCollideAfterTrimming(t *testing.T) {
	padded := " " + "effort" + " "
	_, err := NormalizeEntryOptions(&EntryOptions{
		ConfigOptions: map[string]string{"effort": "high", padded: "low"},
	}, "")
	if !errors.Is(err, ErrEntryOptionsUnsupported) {
		t.Fatalf("NormalizeEntryOptions() error = %v, want ErrEntryOptionsUnsupported", err)
	}
}

// A move cannot redefine the recorded original, so the field is unknown.
// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001.1
func TestEntryOptionsJSON_RejectsSetAsOriginal(t *testing.T) {
	var options EntryOptions
	if err := json.Unmarshal([]byte(`{"model":"m","set_as_original":true}`), &options); err == nil {
		t.Fatal("set_as_original decoded, want an unknown-field error")
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.2
func TestOverlayStep_MarksPlanModeOff(t *testing.T) {
	step := autoStartStep()
	step.Events.OnEnter = append(step.Events.OnEnter, models.OnEnterAction{Type: models.OnEnterEnablePlanMode})
	got := OverlayStep(step, &EntryOptions{PlanMode: boolPtr(false)})
	if got.HasOnEnterAction(models.OnEnterEnablePlanMode) || !got.EntryOverride().TurnsOffPlanMode() {
		t.Fatalf("overlay = %+v, override = %+v", got.Events.OnEnter, got.EntryOverride())
	}
	if OverlayStep(autoStartStep(), &EntryOptions{PlanMode: boolPtr(true)}).EntryOverride().TurnsOffPlanMode() {
		t.Fatal("plan_mode true must not turn plan mode off")
	}
}
