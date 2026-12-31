package service

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/user/models"
	"github.com/kandev/kandev/internal/user/store"
)

func TestUpdateUserSettingsPersistsMediumPriorityIcon(t *testing.T) {
	eventBus := &recordingEventBus{}
	repo := &recordingUserRepository{
		getSettings:        &models.UserSettings{UserID: store.DefaultUserID, Revision: 1},
		preservingSettings: &models.UserSettings{UserID: store.DefaultUserID, ShowMediumPriorityIcon: true, Revision: 2},
	}
	enabled := true
	if _, err := newCASService(repo, eventBus).UpdateUserSettings(context.Background(), &UpdateUserSettingsRequest{
		ShowMediumPriorityIcon: &enabled,
	}); err != nil {
		t.Fatalf("UpdateUserSettings: %v", err)
	}
	if repo.preservingInput == nil || !repo.preservingInput.ShowMediumPriorityIcon {
		t.Fatalf("persisted preference = %+v, want true", repo.preservingInput)
	}
	if len(eventBus.publishedEvents) != 1 {
		t.Fatalf("published settings events = %d, want 1", len(eventBus.publishedEvents))
	}
	data, ok := eventBus.publishedEvents[0].Data.(map[string]interface{})
	if !ok || data["show_medium_priority_icon"] != true {
		t.Fatalf("event preference = %#v, want true", data["show_medium_priority_icon"])
	}
}
