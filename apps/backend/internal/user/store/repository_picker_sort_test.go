package store

import "testing"

func TestRepositoryPickerSortUnknownValue(t *testing.T) {
	settings, err := scanUserSettings(settingsScanner{raw: `{"repository_picker_sort":"obsolete","workspace_id":"ws-1"}`}, DefaultUserID)
	if err != nil || settings.RepositoryPickerSort != "recent" || settings.WorkspaceID != "ws-1" {
		t.Fatalf("unexpected settings after decoding obsolete order: %+v, %v", settings, err)
	}
}
