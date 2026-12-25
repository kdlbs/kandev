package move

import (
	"reflect"
	"testing"

	"github.com/kandev/kandev/internal/workflow/models"
)

func boolPtr(v bool) *bool { return &v }

func autoStartStep() *models.WorkflowStep {
	return &models.WorkflowStep{
		ID:     "step-impl",
		Prompt: "implement it",
		Events: models.StepEvents{OnEnter: []models.OnEnterAction{{Type: models.OnEnterAutoStartAgent}}},
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001.1, 001.2
func TestNormalizeEntryOptions_SessionOverrideFields(t *testing.T) {
	configOptions := map[string]string{"blank": " ", "model": "x", "mode": "plan", "": "v"}
	configOptions[" "+"effort"+" "] = " low " // keys are trimmed too
	got, err := NormalizeEntryOptions(&EntryOptions{
		AgentProfileID: "  profile-qa ",
		Model:          " gpt-luna ",
		ConfigOptions:  configOptions,
		SessionMode:    " plan ",
		PlanMode:       boolPtr(false),
		AutoStart:      boolPtr(false),
	}, "")
	if err != nil {
		t.Fatalf("NormalizeEntryOptions() error = %v", err)
	}
	want := &EntryOptions{
		AgentProfileID: "profile-qa",
		Model:          "gpt-luna",
		ConfigOptions:  map[string]string{"effort": "low"},
		SessionMode:    "plan",
		PlanMode:       boolPtr(false),
		AutoStart:      boolPtr(false),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("NormalizeEntryOptions() = %+v, want %+v", got, want)
	}
}

func TestNormalizeEntryOptions_BlankSessionFieldsAreEmpty(t *testing.T) {
	got, err := NormalizeEntryOptions(&EntryOptions{
		AgentProfileID: " ",
		ConfigOptions:  map[string]string{"model": "x"},
	}, "")
	if err != nil {
		t.Fatalf("NormalizeEntryOptions() error = %v", err)
	}
	if got != nil {
		t.Fatalf("NormalizeEntryOptions() = %+v, want nil", got)
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-005.2
func TestHumanOnlyFields(t *testing.T) {
	if got := HumanOnlyFields(&EntryOptions{ResetContext: true, Instructions: "x", SkipStepPrompt: true}); len(got) != 0 {
		t.Fatalf("HumanOnlyFields(base options) = %v, want none", got)
	}
	got := HumanOnlyFields(&EntryOptions{
		AgentProfileID: "p", Model: "m", ConfigOptions: map[string]string{"k": "v"},
		SessionMode: "plan", PlanMode: boolPtr(false), AutoStart: boolPtr(true),
	})
	want := []string{"agent_profile_id", "model", "config_options", "session_mode", "plan_mode", "auto_start"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("HumanOnlyFields() = %v, want %v", got, want)
	}
	if !(&EntryOptions{AutoStart: boolPtr(false)}).HasSessionOverrides() {
		t.Fatal("explicit auto_start false should be a session override")
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001.4
func TestEntryOptionsJSONRoundTripsSessionOverrides(t *testing.T) {
	in := &EntryOptions{
		AgentProfileID: "p", Model: "m", ConfigOptions: map[string]string{"k": "v"},
		SessionMode: "plan", PlanMode: boolPtr(false), AutoStart: boolPtr(false),
	}
	encoded, err := EncodeEntryOptionsJSON(in)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	out, err := DecodeEntryOptionsJSON(encoded)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !reflect.DeepEqual(out, in) {
		t.Fatalf("round trip = %+v, want %+v", out, in)
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.1
func TestOverlayStep_AgentProfileOverride(t *testing.T) {
	step := autoStartStep()
	step.AgentProfileID = "profile-step"
	step.SessionTarget = &models.WorkflowSessionTarget{Kind: models.WorkflowSessionTargetInitial}
	step.Events.OnEnter = append(step.Events.OnEnter, models.OnEnterAction{Type: models.OnEnterConfigureSession})

	got := OverlayStep(step, &EntryOptions{AgentProfileID: "profile-qa"})

	if got.AgentProfileID != "profile-qa" || got.SessionTarget != nil {
		t.Fatalf("overlay profile = %q target = %+v", got.AgentProfileID, got.SessionTarget)
	}
	if got.EntryOverride() == nil || !got.EntryOverride().Profile {
		t.Fatalf("overlay EntryOverride = %+v, want profile marker", got.EntryOverride())
	}
	if got.HasOnEnterAction(models.OnEnterConfigureSession) {
		t.Fatal("profile override should drop configure_session")
	}
	if step.AgentProfileID != "profile-step" || step.SessionTarget == nil || step.EntryOverride() != nil ||
		!step.HasOnEnterAction(models.OnEnterConfigureSession) {
		t.Fatal("overlay mutated the durable step")
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.2
func TestOverlayStep_ModelOverrideReplacesConfigureSession(t *testing.T) {
	step := autoStartStep()
	step.Events.OnEnter = append(step.Events.OnEnter, models.OnEnterAction{Type: models.OnEnterConfigureSession})

	got := OverlayStep(step, &EntryOptions{Model: "gpt-luna", ConfigOptions: map[string]string{"effort": "low"}})

	if got.HasOnEnterAction(models.OnEnterConfigureSession) {
		t.Fatal("model override should drop configure_session")
	}
	want := &models.StepEntryOverride{Model: "gpt-luna", ConfigOptions: map[string]string{"effort": "low"}}
	if !reflect.DeepEqual(got.EntryOverride(), want) {
		t.Fatalf("EntryOverride = %+v, want %+v", got.EntryOverride(), want)
	}
	if got.AgentProfileID != "" {
		t.Fatal("model override should not set a profile")
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.1, 004.2
func TestOverlayStep_SessionModeAndPlanMode(t *testing.T) {
	step := autoStartStep()
	step.Events.OnEnter = append(step.Events.OnEnter,
		models.OnEnterAction{Type: models.OnEnterSetSessionMode, Config: map[string]interface{}{"mode": "default"}},
		models.OnEnterAction{Type: models.OnEnterEnablePlanMode},
	)

	got := OverlayStep(step, &EntryOptions{SessionMode: "plan", PlanMode: boolPtr(false)})

	if got.HasOnEnterAction(models.OnEnterEnablePlanMode) {
		t.Fatal("plan_mode false should drop enable_plan_mode")
	}
	modes := 0
	for _, action := range got.Events.OnEnter {
		if action.Type == models.OnEnterSetSessionMode {
			modes++
			if action.Config["mode"] != "plan" {
				t.Fatalf("set_session_mode mode = %v, want plan", action.Config["mode"])
			}
		}
	}
	if modes != 1 {
		t.Fatalf("set_session_mode actions = %d, want 1", modes)
	}
	if step.Events.OnEnter[1].Config["mode"] != "default" {
		t.Fatal("overlay mutated the durable set_session_mode config")
	}

	enabled := OverlayStep(autoStartStep(), &EntryOptions{PlanMode: boolPtr(true), SessionMode: "plan"})
	if !enabled.HasOnEnterAction(models.OnEnterEnablePlanMode) || !enabled.HasOnEnterAction(models.OnEnterSetSessionMode) {
		t.Fatalf("plan_mode true / session_mode should add actions, got %+v", enabled.Events.OnEnter)
	}
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.3, 004.4
func TestOverlayStep_AutoStartOverride(t *testing.T) {
	manual := &models.WorkflowStep{ID: "step-manual", Prompt: "review"}
	forced := OverlayStep(manual, &EntryOptions{AutoStart: boolPtr(true)})
	if !forced.HasOnEnterAction(models.OnEnterAutoStartAgent) {
		t.Fatal("auto_start true should add auto_start_agent")
	}
	if !ShouldAutoStartAgent(manual, &EntryOptions{AutoStart: boolPtr(true)}) {
		t.Fatal("auto_start true should launch on a manual step")
	}

	suppressed := OverlayStep(autoStartStep(), &EntryOptions{AutoStart: boolPtr(false), Instructions: "queued"})
	if suppressed.HasOnEnterAction(models.OnEnterAutoStartAgent) {
		t.Fatal("auto_start false should drop auto_start_agent")
	}
	if !suppressed.EntryOverride().SuppressesAutoStart() {
		t.Fatal("auto_start false should forbid the implicit profile-switch launch")
	}
	if forced.EntryOverride().SuppressesAutoStart() {
		t.Fatal("auto_start true must not forbid an agent start")
	}
	if ShouldAutoStartAgent(autoStartStep(), &EntryOptions{AutoStart: boolPtr(false)}) {
		t.Fatal("auto_start false should not launch")
	}

	skipped := OverlayStep(manual, &EntryOptions{AutoStart: boolPtr(true), SkipStepPrompt: true})
	if skipped.HasOnEnterAction(models.OnEnterAutoStartAgent) {
		t.Fatal("skip without instructions must win over a forced start")
	}
	if ShouldAutoStartAgent(manual, &EntryOptions{AutoStart: boolPtr(true), SkipStepPrompt: true}) {
		t.Fatal("skip without instructions must not launch even when forced")
	}
}
