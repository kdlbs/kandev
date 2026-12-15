package move

import (
	"errors"
	"reflect"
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

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007.3
func TestNormalizeEntryOptions_SetAsOriginalNeedsModelOrOptions(t *testing.T) {
	if _, err := NormalizeEntryOptions(&EntryOptions{SetAsOriginal: true}, ""); !errors.Is(err, ErrEntryOptionsUnsupported) {
		t.Fatalf("set_as_original alone: error = %v, want ErrEntryOptionsUnsupported", err)
	}
	got, err := NormalizeEntryOptions(&EntryOptions{Model: "m", SetAsOriginal: true}, "")
	if err != nil || got == nil || !got.SetAsOriginal {
		t.Fatalf("set_as_original with a model = %+v, %v", got, err)
	}
	if fields := HumanOnlyFields(got); !reflect.DeepEqual(fields, []string{"model", "set_as_original"}) {
		t.Fatalf("HumanOnlyFields() = %v", fields)
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.2, 007.2
func TestOverlayStep_MarksPlanModeOffAndSetAsOriginal(t *testing.T) {
	step := autoStartStep()
	step.Events.OnEnter = append(step.Events.OnEnter, models.OnEnterAction{Type: models.OnEnterEnablePlanMode})
	got := OverlayStep(step, &EntryOptions{PlanMode: boolPtr(false), Model: "m", SetAsOriginal: true})
	override := got.EntryOverride()
	if got.HasOnEnterAction(models.OnEnterEnablePlanMode) || !override.TurnsOffPlanMode() || !override.SetAsOriginal {
		t.Fatalf("overlay = %+v, override = %+v", got.Events.OnEnter, override)
	}
	if OverlayStep(autoStartStep(), &EntryOptions{PlanMode: boolPtr(true)}).EntryOverride().TurnsOffPlanMode() {
		t.Fatal("plan_mode true must not turn plan mode off")
	}
}
