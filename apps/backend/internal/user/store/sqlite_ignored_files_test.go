package store

import "testing"

func TestIgnoredFilesPreferences(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		changes bool
		files   bool
	}{
		{name: "empty settings", raw: "{}", changes: false, files: true},
		{name: "neither field", raw: `{"chat_submit_key":"cmd_enter"}`, changes: false, files: true},
		{name: "explicit values", raw: `{"changes_panel_show_ignored":true,"files_panel_show_ignored":false}`, changes: true, files: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			settings, err := scanUserSettings(settingsScanner{raw: tc.raw}, DefaultUserID)
			if err != nil {
				t.Fatalf("scan settings: %v", err)
			}
			if settings.ChangesPanelShowIgnored != tc.changes || settings.FilesPanelShowIgnored != tc.files {
				t.Fatalf("changes=%v files=%v, want changes=%v files=%v",
					settings.ChangesPanelShowIgnored, settings.FilesPanelShowIgnored, tc.changes, tc.files)
			}
		})
	}
}
