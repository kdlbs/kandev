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
	if got := settings.SystemMetricsDisplay; got.SessionVisibility != always || !got.ShowInTopbar {
		t.Fatalf("unexpected settings: %#v", got)
	}
}
