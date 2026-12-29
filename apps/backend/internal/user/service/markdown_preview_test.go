package service

import (
	"testing"

	"github.com/kandev/kandev/internal/user/models"
)

// @covers AC-UI-MARKDOWN-PREVIEW-WIDTH-001.3
func TestMarkdownPreviewWidthEvent(t *testing.T) {
	for _, tc := range []struct{ value, want string }{{"full", "full"}, {"future", "compact"}, {"", "compact"}} {
		bus := &casEventBus{}
		svc := newCASService(&casFakeRepo{row: &models.UserSettings{MarkdownPreviewWidth: "wide"}}, bus)
		if _, err := svc.UpdateUserSettings(t.Context(), &UpdateUserSettingsRequest{MarkdownPreviewWidth: &tc.value}); err != nil {
			t.Fatal(err)
		}
		if bus.count() != 1 {
			t.Fatal("missing event")
		}
		data := bus.events[0].Data.(map[string]interface{})
		if got := data["markdown_preview_width"]; got != tc.want {
			t.Fatalf("event width = %v, want %s", got, tc.want)
		}
	}
}
