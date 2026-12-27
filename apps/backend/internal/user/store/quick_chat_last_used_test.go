package store

import (
	"context"
	"reflect"
	"testing"

	"github.com/kandev/kandev/internal/user/models"
)

func TestQuickChatLastUsedByWorkspaceRoundTripsOrderedSources(t *testing.T) {
	repo := newTaskCreateLastUsedRepo(t)
	want := models.QuickChatLastUsed{
		AgentProfileID:    "agent-profile",
		ExecutorID:        "executor",
		ExecutorProfileID: "executor-profile",
		WorkspaceSources: []models.TaskCreateLastUsedSource{
			{Kind: "repository", RepositoryID: "repo-1", BaseBranch: "main"},
			{Kind: "folder", LocalPath: "/workspace/docs"},
		},
	}

	got, changed, err := repo.UpdateQuickChatLastUsedByWorkspace(context.Background(), DefaultUserID, "workspace-1", want)
	if err != nil {
		t.Fatalf("update remembered setup: %v", err)
	}
	if !changed {
		t.Fatal("first remembered setup update must report a change")
	}
	if !reflect.DeepEqual(got.QuickChatLastUsedByWorkspace["workspace-1"], want) {
		t.Fatalf("remembered setup mismatch: got %+v, want %+v", got.QuickChatLastUsedByWorkspace["workspace-1"], want)
	}
}

func TestQuickChatLastUsedByWorkspacePreservesExplicitEmptySources(t *testing.T) {
	repo := newTaskCreateLastUsedRepo(t)
	want := models.QuickChatLastUsed{
		AgentProfileID:    "agent-profile",
		ExecutorID:        "executor",
		ExecutorProfileID: "executor-profile",
		WorkspaceSources:  []models.TaskCreateLastUsedSource{},
	}

	got, changed, err := repo.UpdateQuickChatLastUsedByWorkspace(context.Background(), DefaultUserID, "workspace-1", want)
	if err != nil {
		t.Fatalf("update remembered setup: %v", err)
	}
	if !changed {
		t.Fatal("first remembered setup update must report a change")
	}
	if sources := got.QuickChatLastUsedByWorkspace["workspace-1"].WorkspaceSources; sources == nil || len(sources) != 0 {
		t.Fatalf("explicit empty sources were not retained: %#v", sources)
	}
}

func TestUserSettingsUpsertPreservesQuickChatLastUsed(t *testing.T) {
	ctx := context.Background()
	repo := newTaskCreateLastUsedRepo(t)
	want := models.QuickChatLastUsed{
		AgentProfileID:    "agent-profile",
		ExecutorID:        "executor",
		ExecutorProfileID: "executor-profile",
		WorkspaceSources:  []models.TaskCreateLastUsedSource{{Kind: "repository", RepositoryID: "repo-1", BaseBranch: "main"}},
	}
	if _, _, err := repo.UpdateQuickChatLastUsedByWorkspace(ctx, DefaultUserID, "workspace-1", want); err != nil {
		t.Fatalf("seed remembered setup: %v", err)
	}

	settings, err := repo.GetUserSettings(ctx, DefaultUserID)
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	settings.SidebarActiveViewID = "changed-view"
	got, err := repo.UpsertUserSettingsPreservingTaskCreateLastUsed(ctx, settings, nil, settings.Revision)
	if err != nil {
		t.Fatalf("upsert unrelated settings: %v", err)
	}
	if !reflect.DeepEqual(got.QuickChatLastUsedByWorkspace["workspace-1"], want) {
		t.Fatalf("ordinary settings upsert lost remembered setup: got %+v, want %+v", got.QuickChatLastUsedByWorkspace["workspace-1"], want)
	}
}
