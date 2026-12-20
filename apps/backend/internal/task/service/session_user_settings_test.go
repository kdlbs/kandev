package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

func TestPersistSessionRuntimeSettingsKeepSparseManualChoices(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	now := time.Now().UTC()
	session := &models.TaskSession{
		ID: "session-user-settings", TaskID: "task-123",
		State:              models.TaskSessionStateWaitingForInput,
		ExecutionProfileID: "candidate-a", RouteGeneration: 1,
		StartedAt: now, UpdatedAt: now,
	}
	if err := repo.CreateTaskSession(ctx, session); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
	owner := runtimeConfigOwnerForTest(t, repo, session.ID)

	if err := svc.PersistSessionRuntimeModel(ctx, session.ID, "", owner); err != nil {
		t.Fatalf("empty model no-op: %v", err)
	}
	if err := svc.PersistSessionRuntimeConfigOption(ctx, session.ID, "", "low", owner); err != nil {
		t.Fatalf("empty option id no-op: %v", err)
	}
	if err := svc.PersistSessionRuntimeConfigOption(ctx, session.ID, "mode", "plan", owner); err != nil {
		t.Fatalf("mode option skip: %v", err)
	}
	if err := svc.PersistSessionRuntimeModel(ctx, session.ID, "model-mini", owner); err != nil {
		t.Fatalf("PersistSessionRuntimeModel: %v", err)
	}
	if err := svc.PersistSessionRuntimeConfigOption(ctx, session.ID, "effort", "low", owner); err != nil {
		t.Fatalf("PersistSessionRuntimeConfigOption: %v", err)
	}
	if err := svc.PersistSessionRuntimeConfigOption(ctx, session.ID, runtimeModelConfigID, "model-alias", owner); err != nil {
		t.Fatalf("PersistSessionRuntimeConfigOption model alias: %v", err)
	}
	if err := svc.PersistSessionRuntimeMode(ctx, session.ID, "plan", owner); err != nil {
		t.Fatalf("PersistSessionRuntimeMode: %v", err)
	}

	stored, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	overrides, ok := models.LoadSessionRuntimeConfigOverrides(stored.Metadata)
	if !ok {
		t.Fatal("runtime overrides missing")
	}
	if overrides.Model != "model-alias" || overrides.Mode != "plan" ||
		overrides.ConfigOptions["effort"] != "low" ||
		len(overrides.ConfigOptions) != 1 {
		t.Fatalf("runtime overrides = %+v", overrides)
	}
	preferences, ok := models.LoadUserSessionSettings(stored.Metadata)
	if !ok {
		t.Fatal("user session settings missing")
	}
	if preferences.Model != "model-alias" || preferences.Mode != "" ||
		preferences.ConfigOptions["effort"] != "low" || len(preferences.ConfigOptions) != 1 {
		t.Fatalf("user session settings = %+v", preferences)
	}

	oldOwner := owner
	stored.ExecutionProfileID = "candidate-b"
	stored.RouteGeneration = 2
	if err := repo.UpdateTaskSession(ctx, stored); err != nil {
		t.Fatalf("route switch: %v", err)
	}
	if err := svc.PersistSessionRuntimeModel(ctx, session.ID, "stale-model", oldOwner); !errors.Is(err, ErrSessionRuntimeConfigRouteChanged) {
		t.Fatalf("stale model write = %v, want route-changed", err)
	}
}

func TestPersistSessionRuntimeConfigOptionStoresModelCategoryAliasAsPreference(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	now := time.Now().UTC()
	session := &models.TaskSession{
		ID: "session-model-alias", TaskID: "task-123",
		State:              models.TaskSessionStateWaitingForInput,
		ExecutionProfileID: "candidate-a", RouteGeneration: 1,
		StartedAt: now, UpdatedAt: now,
	}
	if err := repo.CreateTaskSession(ctx, session); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
	owner := runtimeConfigOwnerForTest(t, repo, session.ID)
	if err := svc.PersistSessionRuntimeConfigOptionWithCategory(ctx, session.ID, "primary_model", "model", "model-smart", owner); err != nil {
		t.Fatalf("PersistSessionRuntimeConfigOptionWithCategory: %v", err)
	}
	if err := svc.PersistSessionRuntimeConfigOptionWithCategory(ctx, session.ID, "effort", "reasoning", "high", owner); err != nil {
		t.Fatalf("PersistSessionRuntimeConfigOptionWithCategory effort: %v", err)
	}
	stored, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	overrides, ok := models.LoadSessionRuntimeConfigOverrides(stored.Metadata)
	if !ok || overrides.Model != "model-smart" || overrides.ConfigOptions["effort"] != "high" {
		t.Fatalf("runtime overrides = %+v, %v; want model-smart with effort high", overrides, ok)
	}
	prefs, ok := models.LoadUserSessionSettings(stored.Metadata)
	if !ok || prefs.Model != "model-smart" || prefs.ConfigOptions["effort"] != "high" {
		t.Fatalf("preferences = %+v, %v; want model-smart with effort high", prefs, ok)
	}
	if _, exists := prefs.ConfigOptions["primary_model"]; exists {
		t.Fatalf("model alias stored as option: %#v", prefs.ConfigOptions)
	}
}

func TestGetWorkspaceInfoForSessionIncludesPendingStartingSeed(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	now := time.Now().UTC()
	seed := models.SessionRuntimeConfig{
		Model:         "gpt-5.6-luna",
		ConfigOptions: map[string]string{"reasoning_effort": "high"},
	}
	if err := repo.SetTaskMetadataKey(ctx, "task-123", models.MetaKeyInitialSessionRuntimeConfig, seed); err != nil {
		t.Fatalf("seed task metadata: %v", err)
	}
	if err := repo.SetTaskMetadataKey(ctx, "task-123", models.MetaKeyInitialSessionRuntimeConfigProfileID, "profile-1"); err != nil {
		t.Fatalf("seed profile metadata: %v", err)
	}
	session := &models.TaskSession{
		ID: "session-seed", TaskID: "task-123", AgentProfileID: "profile-1",
		State: models.TaskSessionStateCreated, StartedAt: now, UpdatedAt: now,
	}
	if err := repo.CreateTaskSessionWithInitialRuntimeSeed(ctx, session); err != nil {
		t.Fatalf("CreateTaskSessionWithInitialRuntimeSeed: %v", err)
	}
	info, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", session.ID)
	if err != nil {
		t.Fatalf("GetWorkspaceInfoForSession: %v", err)
	}
	if info.StartingModel != seed.Model || !info.StartingConfigOptionsSet ||
		info.StartingConfigOptions["reasoning_effort"] != "high" {
		t.Fatalf("starting seed = %q %#v %v", info.StartingModel, info.StartingConfigOptions, info.StartingConfigOptionsSet)
	}
	loaded, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	if !models.SessionStartingConfigCapturePending(loaded.Metadata) {
		t.Fatalf("new ACP session lacks pending capture marker: %#v", loaded.Metadata)
	}
	if _, leaked := loaded.Metadata[models.MetaKeyInitialSessionRuntimeConfig]; leaked {
		t.Fatalf("launch-only task seed leaked into session metadata: %#v", loaded.Metadata)
	}
	storedSeed, ok := models.LoadStartingConfigSeed(loaded.Metadata)
	if !ok || storedSeed.Model != seed.Model || storedSeed.ConfigOptions["reasoning_effort"] != "high" {
		t.Fatalf("stored starting seed = %+v, %v", storedSeed, ok)
	}
}
