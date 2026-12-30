package service

import (
	"testing"

	"github.com/kandev/kandev/internal/user/models"
)

func TestIgnoredFilesPreferences(t *testing.T) {
	settings := &models.UserSettings{FilesPanelShowIgnored: true}
	if err := applyBasicSettings(settings, &UpdateUserSettingsRequest{ChangesPanelShowIgnored: ptr(true)}); err != nil {
		t.Fatalf("apply changes preference: %v", err)
	}
	if !settings.ChangesPanelShowIgnored || !settings.FilesPanelShowIgnored {
		t.Fatalf("changes update = %+v, want both on", settings)
	}
	if err := applyBasicSettings(settings, &UpdateUserSettingsRequest{FilesPanelShowIgnored: ptr(false)}); err != nil {
		t.Fatalf("apply files preference: %v", err)
	}
	if !settings.ChangesPanelShowIgnored || settings.FilesPanelShowIgnored {
		t.Fatalf("files update = %+v, want changes on and files off", settings)
	}
}
