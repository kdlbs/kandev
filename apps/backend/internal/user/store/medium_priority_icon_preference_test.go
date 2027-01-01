package store

import (
	"encoding/json"
	"testing"
)

// The icon is opt-in, so settings saved before the preference existed keep it off.
func TestMediumPriorityIconPreferenceScanAndMarshal(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want bool
	}{
		{name: "missing defaults off", raw: `{}`, want: false},
		{name: "null defaults off", raw: `{"show_medium_priority_icon":null}`, want: false},
		{name: "explicit false survives", raw: `{"show_medium_priority_icon":false}`, want: false},
		{name: "explicit true survives", raw: `{"show_medium_priority_icon":true}`, want: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			settings, err := scanUserSettings(settingsScanner{raw: test.raw}, DefaultUserID)
			if err != nil {
				t.Fatalf("scan settings: %v", err)
			}
			if settings.ShowMediumPriorityIcon != test.want {
				t.Fatalf("ShowMediumPriorityIcon = %t, want %t", settings.ShowMediumPriorityIcon, test.want)
			}
			encoded, err := marshalUserSettingsPayload(settings)
			if err != nil {
				t.Fatalf("marshal settings: %v", err)
			}
			var payload map[string]any
			if err := json.Unmarshal(encoded, &payload); err != nil {
				t.Fatalf("decode settings: %v", err)
			}
			if payload["show_medium_priority_icon"] != test.want {
				t.Fatalf("show_medium_priority_icon = %#v, want %t", payload["show_medium_priority_icon"], test.want)
			}
		})
	}
}
