package service

import (
	"context"
	"reflect"
	"testing"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/user/models"
	"github.com/kandev/kandev/internal/user/store"
	"go.uber.org/zap"
)

func TestRecordQuickChatLastUsedPublishesUpdatedSettings(t *testing.T) {
	value := models.QuickChatLastUsed{
		AgentProfileID:    "agent-profile",
		ExecutorID:        "executor",
		ExecutorProfileID: "executor-profile",
		WorkspaceSources:  []models.TaskCreateLastUsedSource{},
	}
	settings := &models.UserSettings{
		UserID: store.DefaultUserID,
		QuickChatLastUsedByWorkspace: map[string]models.QuickChatLastUsed{
			"workspace-1": value,
		},
		Revision: 17,
	}
	repo := &recordingUserRepository{
		quickChatUpdateSettings: settings,
		quickChatUpdateChanged:  true,
	}
	eventBus := &recordingEventBus{}
	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatalf("logger.NewFromZap: %v", err)
	}
	svc := NewService(repo, eventBus, log)

	if err := svc.RecordQuickChatLastUsed(context.Background(), "workspace-1", value); err != nil {
		t.Fatalf("RecordQuickChatLastUsed: %v", err)
	}
	if repo.quickChatUpdateCalls != 1 || repo.quickChatUpdateUserID != store.DefaultUserID || repo.quickChatUpdateWorkspaceID != "workspace-1" {
		t.Fatalf("unexpected repository call: count=%d user=%q workspace=%q", repo.quickChatUpdateCalls, repo.quickChatUpdateUserID, repo.quickChatUpdateWorkspaceID)
	}
	if !reflect.DeepEqual(repo.quickChatUpdateValue, value) {
		t.Fatalf("recorded value = %+v, want %+v", repo.quickChatUpdateValue, value)
	}
	if len(eventBus.publishedEvents) != 1 || eventBus.publishedSubjects[0] != events.UserSettingsUpdated {
		t.Fatalf("expected one user-settings event, got %v", eventBus.publishedSubjects)
	}
	data := eventBus.publishedEvents[0].Data.(map[string]interface{})
	if !reflect.DeepEqual(data["quick_chat_last_used_by_workspace"], settings.QuickChatLastUsedByWorkspace) {
		t.Fatalf("settings event missing remembered setup: %#v", data["quick_chat_last_used_by_workspace"])
	}
}

func TestRecordQuickChatLastUsedRequiresWorkspace(t *testing.T) {
	repo := &recordingUserRepository{}
	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatalf("logger.NewFromZap: %v", err)
	}
	svc := NewService(repo, nil, log)

	if err := svc.RecordQuickChatLastUsed(context.Background(), "", models.QuickChatLastUsed{}); err == nil {
		t.Fatal("empty workspace id must be rejected")
	}
	if repo.quickChatUpdateCalls != 0 {
		t.Fatalf("repository calls = %d, want 0", repo.quickChatUpdateCalls)
	}
}
