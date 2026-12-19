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

func TestWorkflowAndChatWritesPreserveIndependentFields(t *testing.T) {
	for _, order := range []struct {
		name          string
		workflowFirst bool
	}{
		{name: "workflow before chat", workflowFirst: true},
		{name: "chat before workflow", workflowFirst: false},
	} {
		t.Run(order.name, func(t *testing.T) {
			svc, _, repo := createTestService(t)
			ctx := context.Background()
			setupTestTask(t, repo)
			now := time.Now().UTC()
			session := &models.TaskSession{
				ID: "session-write-order", TaskID: "task-123",
				State:              models.TaskSessionStateWaitingForInput,
				ExecutionProfileID: "candidate-a", RouteGeneration: 1,
				StartedAt: now, UpdatedAt: now,
			}
			if err := repo.CreateTaskSession(ctx, session); err != nil {
				t.Fatalf("CreateTaskSession: %v", err)
			}
			owner := runtimeConfigOwnerForTest(t, repo, session.ID)
			workflowSet := func(model, effort string) {
				changed, err := repo.UpdateTaskSessionRuntimeConfigIfCurrentRoute(ctx, session.ID, owner, func(metadata map[string]interface{}) {
					cfg, _ := models.LoadSessionRuntimeConfigOverrides(metadata)
					cfg.Model = model
					if cfg.ConfigOptions == nil {
						cfg.ConfigOptions = make(map[string]string)
					}
					cfg.ConfigOptions["reasoning_effort"] = effort
					metadata[models.SessionMetaKeyRuntimeConfigOverrides] = cfg
				})
				if err != nil || !changed {
					t.Fatalf("workflow write changed=%v err=%v", changed, err)
				}
			}
			chatModel := func(model string) {
				if err := svc.PersistSessionRuntimeModel(ctx, session.ID, model, owner); err != nil {
					t.Fatalf("PersistSessionRuntimeModel: %v", err)
				}
			}
			chatEffort := func(effort string) {
				if err := svc.PersistSessionRuntimeConfigOption(ctx, session.ID, "reasoning_effort", effort, owner); err != nil {
					t.Fatalf("PersistSessionRuntimeConfigOption: %v", err)
				}
			}
			assertState := func(model, effort, prefModel, prefEffort string) {
				t.Helper()
				stored, err := repo.GetTaskSession(ctx, session.ID)
				if err != nil {
					t.Fatalf("GetTaskSession: %v", err)
				}
				overrides, ok := models.LoadSessionRuntimeConfigOverrides(stored.Metadata)
				if !ok || overrides.Model != model || overrides.ConfigOptions["reasoning_effort"] != effort {
					t.Fatalf("overrides = %+v, %v; want %s/%s", overrides, ok, model, effort)
				}
				prefs, ok := models.LoadUserSessionSettings(stored.Metadata)
				if !ok || prefs.Model != prefModel || prefs.ConfigOptions["reasoning_effort"] != prefEffort {
					t.Fatalf("preferences = %+v, %v; want %s/%s", prefs, ok, prefModel, prefEffort)
				}
			}

			if order.workflowFirst {
				workflowSet("model-sol", "low")
				chatModel("model-mini")
				assertState("model-mini", "low", "model-mini", "")
				chatEffort("high")
				assertState("model-mini", "high", "model-mini", "high")
				workflowSet("model-sol", "max")
				assertState("model-sol", "max", "model-mini", "high")
				return
			}
			chatModel("model-mini")
			chatEffort("low")
			workflowSet("model-sol", "max")
			assertState("model-sol", "max", "model-mini", "low")
			chatModel("model-small")
			assertState("model-small", "max", "model-small", "low")
		})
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
}
