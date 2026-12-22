package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
)

func runtimeConfigOwnerForTest(t testing.TB, repo *sqliterepo.Repository, sessionID string) models.SessionRuntimeConfigOwner {
	t.Helper()
	session, err := repo.GetTaskSession(context.Background(), sessionID)
	if err != nil {
		t.Fatalf("GetTaskSession(%s): %v", sessionID, err)
	}
	return models.SessionRuntimeConfigOwner{
		ExecutionProfileID: session.ExecutionProfileID,
		RouteGeneration:    session.RouteGeneration,
	}
}

type runtimeConfigActivityRepo struct {
	*sqliterepo.Repository
}

func (r *runtimeConfigActivityRepo) GetTaskSession(ctx context.Context, id string) (*models.TaskSession, error) {
	session, err := r.Repository.GetTaskSession(ctx, id)
	if err != nil || session == nil {
		return session, err
	}
	return session, r.SetSessionMetadataKey(ctx, id, "other_session_metadata", "keep")
}

func TestRuntimeConfigWritePreservesConcurrentSessionMetadata(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	now := time.Now().UTC()
	session := &models.TaskSession{
		ID: "session-runtime-config-activity", TaskID: "task-123",
		State: models.TaskSessionStateWaitingForInput, ExecutionProfileID: "candidate-a", RouteGeneration: 1,
		StartedAt: now, UpdatedAt: now,
		Metadata: map[string]interface{}{
			"other_session_metadata":         "keep",
			models.SessionMetaKeySessionMode: "plan",
			models.SessionMetaKeyRuntimeConfigOverrides: models.SessionRuntimeConfig{
				Mode: "plan", Model: "model-a", ConfigOptions: map[string]string{"effort": "high"},
			},
		},
	}
	if err := repo.CreateTaskSession(ctx, session); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
	owner := runtimeConfigOwnerForTest(t, repo, session.ID)
	svc.sessions = &runtimeConfigActivityRepo{Repository: repo}
	if err := svc.PersistSessionRuntimeConfigOption(ctx, session.ID, runtimeModelConfigID, "model-b", owner); err != nil {
		t.Fatalf("PersistSessionRuntimeConfigOption: %v", err)
	}
	stored, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	overrides, _ := models.LoadSessionRuntimeConfigOverrides(stored.Metadata)
	if overrides.Model != "model-b" || overrides.Mode != "plan" ||
		len(overrides.ConfigOptions) != 1 || overrides.ConfigOptions["effort"] != "high" {
		t.Fatalf("runtime overrides = %+v, want the new model with mode and effort retained", overrides)
	}
	if _, exists := overrides.ConfigOptions[runtimeModelConfigID]; exists {
		t.Fatalf("runtime overrides kept a model option alias: %+v", overrides)
	}
	preferences, ok := models.LoadUserSessionSettings(stored.Metadata)
	if !ok || preferences.Model != "model-b" || len(preferences.ConfigOptions) != 0 {
		t.Fatalf("user session settings = %+v, want only the model choice", preferences)
	}
	if stored.Metadata["other_session_metadata"] != "keep" || stored.Metadata[models.SessionMetaKeySessionMode] != "plan" {
		t.Fatalf("unrelated metadata or mode was replaced: %#v", stored.Metadata)
	}
}

func TestRuntimeConfigWritesRejectPreviousRouteAfterSwitch(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	now := time.Now().UTC()
	session := &models.TaskSession{
		ID: "session-runtime-route-owner", TaskID: "task-123",
		State: models.TaskSessionStateWaitingForInput, ExecutionProfileID: "candidate-a", RouteGeneration: 1,
		StartedAt: now, UpdatedAt: now,
		Metadata: map[string]interface{}{
			models.SessionMetaKeySessionMode: "build",
			models.SessionMetaKeyRuntimeConfigOverrides: models.SessionRuntimeConfig{
				Mode: "build", Model: "model-a", ConfigOptions: map[string]string{"effort": "high"},
			},
		},
	}
	if err := repo.CreateTaskSession(ctx, session); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
	oldSession, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("GetTaskSession before route switch: %v", err)
	}
	oldOwner := models.SessionRuntimeConfigOwner{
		ExecutionProfileID: oldSession.ExecutionProfileID,
		RouteGeneration:    oldSession.RouteGeneration,
	}
	oldSession.ExecutionProfileID = "candidate-b"
	oldSession.RouteGeneration = 2
	delete(oldSession.Metadata, models.SessionMetaKeySessionMode)
	overrides, _ := models.LoadSessionRuntimeConfigOverrides(oldSession.Metadata)
	overrides.Mode = ""
	oldSession.Metadata[models.SessionMetaKeyRuntimeConfigOverrides] = overrides
	changed, err := repo.UpdateTaskSessionIfCurrentSnapshot(
		ctx, oldSession, oldSession.State, oldSession.UpdatedAt, oldSession.Metadata,
	)
	if err != nil || !changed {
		t.Fatalf("persist route switch = (%v, %v), want (true, nil)", changed, err)
	}

	for _, persist := range []struct {
		name string
		call func() error
	}{
		{name: "mode", call: func() error {
			return svc.PersistSessionRuntimeMode(ctx, session.ID, "build", oldOwner)
		}},
		{name: "model", call: func() error {
			return svc.PersistSessionRuntimeModel(ctx, session.ID, "model-old", oldOwner)
		}},
		{name: "config option", call: func() error {
			return svc.PersistSessionRuntimeConfigOption(ctx, session.ID, "effort", "low", oldOwner)
		}},
	} {
		t.Run(persist.name, func(t *testing.T) {
			if err := persist.call(); !errors.Is(err, ErrSessionRuntimeConfigRouteChanged) {
				t.Fatalf("persist stale route setting = %v, want route-changed error", err)
			}
		})
	}

	updated, err := repo.UpdateTaskSessionRuntimeConfigIfCurrentRoute(
		ctx, session.ID, oldOwner, func(map[string]interface{}) {
			t.Error("stale route must never receive the metadata update")
		},
	)
	if err != nil || updated {
		t.Fatalf("stale atomic update = (%v, %v), want (false, nil)", updated, err)
	}
	stored, err := repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("GetTaskSession after stale writes: %v", err)
	}
	if _, ok := stored.Metadata[models.SessionMetaKeySessionMode]; ok {
		t.Fatalf("stale mode restored session mode: %#v", stored.Metadata)
	}
	storedOverrides, _ := models.LoadSessionRuntimeConfigOverrides(stored.Metadata)
	if storedOverrides.Mode != "" || storedOverrides.Model != "model-a" || storedOverrides.ConfigOptions["effort"] != "high" {
		t.Fatalf("runtime overrides = %+v, want cleared mode with current values retained", storedOverrides)
	}
}
