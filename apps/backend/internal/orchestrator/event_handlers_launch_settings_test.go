package orchestrator

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/stretchr/testify/require"
)

func TestUnavailableLaunchSettingsAreRemovedOnce(t *testing.T) {
	ctx := t.Context()
	repo := setupTestRepo(t)
	seedSession(t, repo, "launch-settings-task", "launch-settings-session", "step")
	runtimeConfig := models.SessionRuntimeConfig{Model: "mock-smart", ConfigOptions: map[string]string{
		"effort": "medium", "provider_only": "active",
	}}
	overrides := models.SessionRuntimeConfig{ConfigOptions: map[string]string{
		"effort": " max ", "keep": "on",
	}}
	preferences := models.SessionRuntimeConfig{ConfigOptions: map[string]string{
		"effort": " max ", "preference_keep": "high",
	}}
	seed := models.SessionRuntimeConfig{ConfigOptions: map[string]string{
		"effort": " max ", "seed_keep": "low",
	}}
	acpModelState := map[string]any{"current_model_id": "mock-smart", "config_options": []any{"unchanged"}}
	for key, value := range map[string]any{
		models.SessionMetaKeyRuntimeConfig:          runtimeConfig,
		models.SessionMetaKeyRuntimeConfigOverrides: overrides,
		models.SessionMetaKeyUserSessionSettings:    preferences,
		models.SessionMetaKeyStartingConfigSeed:     seed,
		models.SessionMetaKeyACPModelState:          acpModelState,
	} {
		require.NoError(t, repo.SetSessionMetadataKey(ctx, "launch-settings-session", key, value))
	}
	bus := &recordingEventBus{}
	svc := &Service{
		logger: testLogger(), repo: repo, eventBus: bus,
		messageCreator: newServiceBackedMessageCreator(repo),
	}
	payload := unavailableLaunchSettingsEvent("launch-settings-task", "launch-settings-session", map[string]any{
		"id": "effort", "name": "Effort", "value": " max ", "current_value": "high", "current_choice_name": "High",
	})

	svc.handleSessionModelsEvent(ctx, payload)
	svc.handleSessionModelsEvent(ctx, payload)

	updated, err := repo.GetTaskSession(ctx, "launch-settings-session")
	require.NoError(t, err)
	storedOverrides, ok := models.LoadSessionRuntimeConfigOverrides(updated.Metadata)
	require.True(t, ok)
	require.Equal(t, map[string]string{"keep": "on"}, storedOverrides.ConfigOptions)
	storedPreferences, ok := models.LoadUserSessionSettings(updated.Metadata)
	require.True(t, ok)
	require.Equal(t, map[string]string{"preference_keep": "high"}, storedPreferences.ConfigOptions)
	storedSeed, ok := models.LoadStartingConfigSeed(updated.Metadata)
	require.True(t, ok)
	require.Equal(t, map[string]string{"seed_keep": "low"}, storedSeed.ConfigOptions)
	storedRuntime, ok := models.LoadSessionRuntimeConfig(updated.Metadata)
	require.True(t, ok)
	require.Equal(t, runtimeConfig.Model, storedRuntime.Model)
	require.Equal(t, runtimeConfig.ConfigOptions, storedRuntime.ConfigOptions)
	require.Equal(t, acpModelState, updated.Metadata[models.SessionMetaKeyACPModelState])

	messages, err := repo.ListMessages(ctx, "launch-settings-session")
	require.NoError(t, err)
	require.Len(t, messages, 1)
	require.Equal(t, launchSettingsUnavailableKey, messages[0].Metadata["kind"])
	options := messages[0].Metadata["options"].([]interface{})
	require.Len(t, options, 1)
	require.Equal(t, map[string]interface{}{
		"id": "effort", "name": "Effort", "value": " max ", "current_value": "high", "current_choice_name": "High",
	}, options[0])

	var stateEvent map[string]any
	for _, event := range bus.events {
		if event.subject == events.TaskSessionStateChanged {
			stateEvent = event.event.Data.(map[string]any)
		}
	}
	require.NotNil(t, stateEvent)
	metadata := stateEvent["session_metadata"].(map[string]any)
	refreshedOverrides, ok := models.LoadSessionRuntimeConfigOverrides(metadata)
	require.True(t, ok)
	require.Equal(t, map[string]string{"keep": "on"}, refreshedOverrides.ConfigOptions)
}

func TestUnavailableLaunchSettingsPreservesNewerChoiceAndSkipsStaleOrFailedWrites(t *testing.T) {
	ctx := t.Context()
	for _, test := range []struct {
		name          string
		currentValue  string
		profileID     string
		modelID       string
		generation    uint64
		snapshotModel string
		snapshotOpts  []streams.ConfigOption
		repoOverride  func(*sqliterepo.Repository) sessionExecutorStore
		wantRemaining bool
	}{
		{name: "newer choice", currentValue: "high", wantRemaining: true},
		{name: "stale event", currentValue: "max", profileID: "current-profile", wantRemaining: true},
		{name: "model changed at a newer generation", currentValue: "max", modelID: "model-a", generation: 4, wantRemaining: true},
		{
			name: "same value remains offered by a newer generation", currentValue: "max",
			modelID: "model-a", generation: 4, snapshotModel: "model-a", wantRemaining: true,
			snapshotOpts: []streams.ConfigOption{{
				Type: "select", ID: "effort", CurrentValue: "high",
				Options: []streams.ConfigOptionValue{{Value: "max"}, {Value: "high"}},
			}},
		},
		{
			name: "route changed", currentValue: "max", wantRemaining: true,
			repoOverride: func(repo *sqliterepo.Repository) sessionExecutorStore {
				return newRepoDouble(unavailableLaunchSettingsRouteRepo{Repository: repo})
			},
		},
		{
			name: "write failed", currentValue: "max", wantRemaining: true,
			repoOverride: func(repo *sqliterepo.Repository) sessionExecutorStore {
				return newRepoDouble(unavailableLaunchSettingsRouteRepo{Repository: repo, err: errors.New("write failed")})
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := setupTestRepo(t)
			seedSession(t, repo, "launch-settings-task", "launch-settings-session", "step")
			session, err := repo.GetTaskSession(ctx, "launch-settings-session")
			require.NoError(t, err)
			if test.profileID != "" {
				session.ExecutionProfileID = test.profileID
				require.NoError(t, repo.UpdateTaskSession(ctx, session))
			}
			require.NoError(t, repo.SetSessionMetadataKey(ctx, "launch-settings-session", models.SessionMetaKeyRuntimeConfigOverrides,
				models.SessionRuntimeConfig{ConfigOptions: map[string]string{"effort": test.currentValue}}))
			if test.generation > 0 {
				snapshotModel := test.snapshotModel
				if snapshotModel == "" {
					snapshotModel = "model-b"
				}
				require.NoError(t, repo.SetSessionMetadataKey(ctx, "launch-settings-session", models.SessionMetaKeyACPModelState,
					lifecycle.SessionModelsSnapshot{
						CurrentModelID: snapshotModel, CurrentModelGeneration: test.generation + 1,
						SettingsAttemptID: "attempt-1", SettingsSourceExecutionID: "exec-1", SettingsSourceGeneration: 1,
						ConfigOptions: test.snapshotOpts,
					}))
			}
			eventBus := &recordingEventBus{}
			var sessionRepo sessionExecutorStore = repo
			if test.repoOverride != nil {
				sessionRepo = test.repoOverride(repo)
			}
			svc := &Service{logger: testLogger(), repo: sessionRepo, eventBus: eventBus,
				messageCreator: newServiceBackedMessageCreator(repo)}
			payload := unavailableLaunchSettingsEventAtGeneration(
				"launch-settings-task", "launch-settings-session", test.modelID, test.generation,
				map[string]any{"id": "effort", "value": "max"},
			)
			if test.profileID != "" {
				payload.ExecutionProfileID = "stale-profile"
			}
			svc.handleSessionModelsEvent(ctx, payload)
			stored, err := repo.GetTaskSession(ctx, "launch-settings-session")
			require.NoError(t, err)
			overrides, ok := models.LoadSessionRuntimeConfigOverrides(stored.Metadata)
			require.True(t, ok)
			if test.wantRemaining {
				require.Equal(t, test.currentValue, overrides.ConfigOptions["effort"])
			}
			messages, err := repo.ListMessages(ctx, "launch-settings-session")
			require.NoError(t, err)
			require.Empty(t, messages)
		})
	}
}

func TestUnavailableLaunchSettingsRechecksModelGenerationInsideRouteUpdate(t *testing.T) {
	ctx := t.Context()
	repo := setupTestRepo(t)
	seedSession(t, repo, "launch-settings-task", "launch-settings-session", "step")
	require.NoError(t, repo.SetSessionMetadataKey(ctx, "launch-settings-session", models.SessionMetaKeyRuntimeConfigOverrides,
		models.SessionRuntimeConfig{ConfigOptions: map[string]string{"effort": "max", "keep": "on"}}))
	serviceRepo := newRepoDouble(unavailableLaunchSettingsGenerationRepo{Repository: repo})
	svc := &Service{
		logger: testLogger(), repo: serviceRepo, eventBus: &recordingEventBus{},
		messageCreator: newServiceBackedMessageCreator(repo),
	}
	payload := unavailableLaunchSettingsEventAtGeneration(
		"launch-settings-task", "launch-settings-session", "model-a", 4,
		map[string]any{"id": "effort", "value": "max"},
	)

	svc.handleSessionModelsEvent(ctx, payload)

	stored, err := repo.GetTaskSession(ctx, "launch-settings-session")
	require.NoError(t, err)
	overrides, ok := models.LoadSessionRuntimeConfigOverrides(stored.Metadata)
	require.True(t, ok)
	require.Equal(t, "max", overrides.ConfigOptions["effort"])
	snapshot, ok := lifecycle.LoadSessionModelsSnapshot(stored.Metadata[models.SessionMetaKeyACPModelState])
	require.True(t, ok)
	require.Equal(t, "model-b", snapshot.CurrentModelID)
	messages, err := repo.ListMessages(ctx, "launch-settings-session")
	require.NoError(t, err)
	require.Empty(t, messages)
}

func TestUnavailableLaunchSettingsAppliesWhenNewerCatalogConfirmsValueUnavailable(t *testing.T) {
	ctx := t.Context()
	repo := setupTestRepo(t)
	seedSession(t, repo, "launch-settings-task", "launch-settings-session", "step")
	require.NoError(t, repo.SetSessionMetadataKey(ctx, "launch-settings-session", models.SessionMetaKeyRuntimeConfigOverrides,
		models.SessionRuntimeConfig{ConfigOptions: map[string]string{"effort": "max", "keep": "on"}}))
	require.NoError(t, repo.SetSessionMetadataKey(ctx, "launch-settings-session", models.SessionMetaKeyACPModelState,
		lifecycle.SessionModelsSnapshot{
			CurrentModelID: "model-a", CurrentModelGeneration: 5,
			SettingsAttemptID: "attempt-1", SettingsSourceExecutionID: "exec-1", SettingsSourceGeneration: 1,
			ConfigOptions: []streams.ConfigOption{{
				Type: "select", ID: "effort", CurrentValue: "high",
				Options: []streams.ConfigOptionValue{{Value: "low"}, {Value: "high"}},
			}},
		}))
	svc := &Service{
		logger: testLogger(), repo: repo, eventBus: &recordingEventBus{},
		messageCreator: newServiceBackedMessageCreator(repo),
	}
	payload := unavailableLaunchSettingsEventAtGeneration(
		"launch-settings-task", "launch-settings-session", "model-a", 4,
		map[string]any{"id": "effort", "value": "max"},
	)

	svc.handleSessionModelsEvent(ctx, payload)

	stored, err := repo.GetTaskSession(ctx, "launch-settings-session")
	require.NoError(t, err)
	overrides, ok := models.LoadSessionRuntimeConfigOverrides(stored.Metadata)
	require.True(t, ok)
	require.Equal(t, map[string]string{"keep": "on"}, overrides.ConfigOptions)
	messages, err := repo.ListMessages(ctx, "launch-settings-session")
	require.NoError(t, err)
	require.Len(t, messages, 1)
	require.Equal(t, launchSettingsUnavailableKey, messages[0].Metadata["kind"])
}

func TestUnavailableLaunchSettingsNoticeSurvivesMessageWriteFailure(t *testing.T) {
	ctx := t.Context()
	repo := setupTestRepo(t)
	seedSession(t, repo, "launch-settings-task", "launch-settings-session", "step")
	require.NoError(t, repo.SetSessionMetadataKey(ctx, "launch-settings-session", models.SessionMetaKeyRuntimeConfigOverrides,
		models.SessionRuntimeConfig{ConfigOptions: map[string]string{"effort": "max", "keep": "on"}}))
	require.NoError(t, repo.SetSessionMetadataKey(ctx, "launch-settings-session", models.SessionMetaKeyACPModelState,
		lifecycle.SessionModelsSnapshot{
			CurrentModelID: "model-a", CurrentModelGeneration: 4,
			SettingsAttemptID: "attempt-1", SettingsSourceExecutionID: "exec-1", SettingsSourceGeneration: 1,
		}))
	creator := &failOnceRecoveryNoticeCreator{
		MessageCreator: newServiceBackedMessageCreator(repo), fail: true,
	}
	svc := &Service{logger: testLogger(), repo: repo, eventBus: &recordingEventBus{}, messageCreator: creator}
	payload := unavailableLaunchSettingsEventAtGeneration(
		"launch-settings-task", "launch-settings-session", "model-a", 4,
		map[string]any{"id": "effort", "value": "max"},
	)

	svc.handleSessionModelsEvent(ctx, payload)

	stored, err := repo.GetTaskSession(ctx, "launch-settings-session")
	require.NoError(t, err)
	overrides, ok := models.LoadSessionRuntimeConfigOverrides(stored.Metadata)
	require.True(t, ok)
	require.Equal(t, map[string]string{"keep": "on"}, overrides.ConfigOptions)
	require.Contains(t, stored.Metadata, models.SessionMetaKeyUnavailableLaunchSettingsPending)
	messages, err := repo.ListMessages(ctx, "launch-settings-session")
	require.NoError(t, err)
	require.Empty(t, messages)

	svc.handleSessionModelsEvent(ctx, payload)

	stored, err = repo.GetTaskSession(ctx, "launch-settings-session")
	require.NoError(t, err)
	require.NotContains(t, stored.Metadata, models.SessionMetaKeyUnavailableLaunchSettingsPending)
	messages, err = repo.ListMessages(ctx, "launch-settings-session")
	require.NoError(t, err)
	require.Len(t, messages, 1)
	require.Equal(t, launchSettingsUnavailableKey, messages[0].Metadata["kind"])

	svc.handleSessionModelsEvent(ctx, payload)
	messages, err = repo.ListMessages(ctx, "launch-settings-session")
	require.NoError(t, err)
	require.Len(t, messages, 1)
}

type unavailableLaunchSettingsRouteRepo struct {
	Repository *sqliterepo.Repository
	err        error
}

func (r unavailableLaunchSettingsRouteRepo) UpdateTaskSessionRuntimeConfigIfCurrentRoute(
	context.Context,
	string,
	models.SessionRuntimeConfigOwner,
	func(map[string]interface{}),
) (bool, error) {
	return false, r.err
}

type unavailableLaunchSettingsGenerationRepo struct {
	Repository *sqliterepo.Repository
}

func (r unavailableLaunchSettingsGenerationRepo) UpdateTaskSessionRuntimeConfigIfCurrentRoute(
	ctx context.Context,
	sessionID string,
	owner models.SessionRuntimeConfigOwner,
	update func(map[string]interface{}),
) (bool, error) {
	return r.Repository.UpdateTaskSessionRuntimeConfigIfCurrentRoute(ctx, sessionID, owner, func(metadata map[string]interface{}) {
		metadata[models.SessionMetaKeyACPModelState] = lifecycle.SessionModelsSnapshot{
			CurrentModelID: "model-b", CurrentModelGeneration: 5,
			SettingsAttemptID: "attempt-1", SettingsSourceExecutionID: "exec-1", SettingsSourceGeneration: 1,
		}
		update(metadata)
	})
}

func unavailableLaunchSettingsEvent(taskID, sessionID string, setting map[string]any) *lifecycle.AgentStreamEventPayload {
	return unavailableLaunchSettingsEventAtGeneration(taskID, sessionID, "", 0, setting)
}

func unavailableLaunchSettingsEventAtGeneration(
	taskID, sessionID, modelID string,
	generation uint64,
	setting map[string]any,
) *lifecycle.AgentStreamEventPayload {
	return &lifecycle.AgentStreamEventPayload{
		Type: "agent/event", AttemptID: "attempt-1", ExecutionID: "exec-1",
		SessionSettingsSourceGeneration: 1, TaskID: taskID, SessionID: sessionID,
		Data: &lifecycle.AgentStreamEventData{
			Type:                      "session_models",
			CurrentModelID:            modelID,
			SessionSettingsGeneration: generation,
			Data:                      map[string]any{launchSettingsUnavailableKey: []map[string]any{setting}},
		},
	}
}
