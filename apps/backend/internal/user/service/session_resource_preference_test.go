package service

import (
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/user/models"
)

// @covers AC-PLATFORM-RESOURCES-003.1
func TestSessionResourcePreferencePatch(t *testing.T) {
	settings := &models.UserSettings{}
	always, bogus, show := models.SessionVisibilityAlways, "sometimes", true
	patch := func(value SystemMetricsDisplaySettingsPatch) error {
		return applySystemMetricsDisplay(settings, &value)
	}
	if err := patch(SystemMetricsDisplaySettingsPatch{SessionVisibility: &always}); err != nil {
		t.Fatal(err)
	}
	if err := patch(SystemMetricsDisplaySettingsPatch{ShowInTopbar: &show}); err != nil {
		t.Fatal(err)
	}
	err := patch(SystemMetricsDisplaySettingsPatch{SessionVisibility: &bogus})
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("err = %v, want validation error", err)
	}
	if err := patch(SystemMetricsDisplaySettingsPatch{
		Labels: &models.SystemMetricsLabels{CPU: " C ", Memory: "ＲＡＭ容量6"},
	}); err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"toolong", "a\nb"} {
		err := patch(SystemMetricsDisplaySettingsPatch{Labels: &models.SystemMetricsLabels{CPU: label}})
		if !errors.Is(err, ErrValidation) {
			t.Fatalf("label %q: err = %v, want validation error", label, err)
		}
	}
	if got := settings.SystemMetricsDisplay.Labels; got.CPU != "C" || got.Memory != "ＲＡＭ容量6" || got.Disk != "" {
		t.Fatalf("unexpected labels: %#v", got)
	}
	if got := settings.SystemMetricsDisplay; got.SessionVisibility != always || !got.ShowInTopbar {
		t.Fatalf("unexpected settings: %#v", got)
	}
}

// @covers AC-PLATFORM-RESOURCES-003.5, AC-PLATFORM-RESOURCES-003.6
func TestSystemMetricsDisplayIndicatorRingsAndTrigger(t *testing.T) {
	defaults := models.SystemMetricsDisplaySettings{}
	if defaults.EffectiveIndicator() != models.SystemMetricsIndicatorLabels ||
		!defaults.EffectiveRings() ||
		!defaults.EffectiveValues() ||
		defaults.EffectiveSessionDetailsTrigger() != models.SessionDetailsTriggerClick {
		t.Fatalf("unexpected defaults: %#v", defaults)
	}

	legacy := &models.UserSettings{SystemMetricsDisplay: models.SystemMetricsDisplaySettings{Simplified: true}}
	rings := true
	if err := applySystemMetricsDisplay(legacy, &SystemMetricsDisplaySettingsPatch{Rings: &rings}); err != nil {
		t.Fatal(err)
	}
	if got := legacy.SystemMetricsDisplay; got.Indicator != models.SystemMetricsIndicatorIcons ||
		got.Rings == nil || !*got.Rings || got.Simplified {
		t.Fatalf("legacy rings patch = %#v, want icons with rings and legacy flag cleared", got)
	}

	legacy = &models.UserSettings{SystemMetricsDisplay: models.SystemMetricsDisplaySettings{Simplified: true}}
	labels := models.SystemMetricsIndicatorLabels
	if err := applySystemMetricsDisplay(legacy, &SystemMetricsDisplaySettingsPatch{Indicator: &labels}); err != nil {
		t.Fatal(err)
	}
	if got := legacy.SystemMetricsDisplay; got.Indicator != labels ||
		got.Rings == nil || *got.Rings || got.Simplified {
		t.Fatalf("legacy indicator patch = %#v, want labels without rings and legacy flag cleared", got)
	}

	hover := models.SessionDetailsTriggerHover
	if err := applySystemMetricsDisplay(legacy, &SystemMetricsDisplaySettingsPatch{SessionDetailsTrigger: &hover}); err != nil {
		t.Fatal(err)
	}
	if got := legacy.SystemMetricsDisplay.SessionDetailsTrigger; got != hover {
		t.Fatalf("session details trigger = %q, want %q", got, hover)
	}

	if !(models.SystemMetricsDisplaySettings{}).WantsAllSessionCollection() {
		t.Fatal("collect all sessions must default on when absent")
	}
	collectOff := false
	if err := applySystemMetricsDisplay(legacy, &SystemMetricsDisplaySettingsPatch{
		CollectAllSessions: &collectOff,
	}); err != nil {
		t.Fatal(err)
	}
	if got := legacy.SystemMetricsDisplay; got.CollectAllSessions == nil || *got.CollectAllSessions ||
		got.WantsAllSessionCollection() || got.SessionDetailsTrigger != hover {
		t.Fatalf("collect all sessions patch = %#v, want off while keeping siblings", got)
	}
	for _, value := range []string{"stars", ""} {
		invalid := value
		if err := applySystemMetricsDisplay(legacy, &SystemMetricsDisplaySettingsPatch{Indicator: &invalid}); !errors.Is(err, ErrValidation) {
			t.Fatalf("indicator %q: err = %v, want validation error", value, err)
		}
		if err := applySystemMetricsDisplay(legacy, &SystemMetricsDisplaySettingsPatch{SessionDetailsTrigger: &invalid}); !errors.Is(err, ErrValidation) {
			t.Fatalf("trigger %q: err = %v, want validation error", value, err)
		}
	}
}

// @covers AC-PLATFORM-RESOURCES-003.5
func TestSystemMetricsDisplayValues(t *testing.T) {
	defaults := models.SystemMetricsDisplaySettings{}
	if !defaults.EffectiveValues() {
		t.Fatal("values must default on when absent")
	}

	settings := &models.UserSettings{}
	valuesOff := false
	if err := applySystemMetricsDisplay(settings, &SystemMetricsDisplaySettingsPatch{Values: &valuesOff}); err != nil {
		t.Fatal(err)
	}
	if got := settings.SystemMetricsDisplay; got.Values == nil || *got.Values || got.EffectiveValues() {
		t.Fatalf("values patch = %#v, want off", got)
	}
	valuesOn := true
	if err := applySystemMetricsDisplay(settings, &SystemMetricsDisplaySettingsPatch{Values: &valuesOn}); err != nil {
		t.Fatal(err)
	}
	if got := settings.SystemMetricsDisplay; got.Values == nil || !*got.Values || !got.EffectiveValues() {
		t.Fatalf("values patch = %#v, want on", got)
	}

	legacy := &models.UserSettings{SystemMetricsDisplay: models.SystemMetricsDisplaySettings{Simplified: true}}
	if err := applySystemMetricsDisplay(legacy, &SystemMetricsDisplaySettingsPatch{Values: &valuesOff}); err != nil {
		t.Fatal(err)
	}
	if got := legacy.SystemMetricsDisplay; got.Indicator != models.SystemMetricsIndicatorIcons ||
		got.Rings == nil || *got.Rings || got.Values == nil || *got.Values || got.Simplified {
		t.Fatalf("legacy values patch = %#v, want icons without rings or values and legacy flag cleared", got)
	}
}
