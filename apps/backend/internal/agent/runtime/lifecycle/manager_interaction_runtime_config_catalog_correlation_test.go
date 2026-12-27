package lifecycle

import (
	"context"
	"testing"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func TestManager_RestartAgentProcessUsesCorrelatedModelCatalogBeforeDelayedEvent(t *testing.T) {
	mgr := newTestManager(t)
	provider := runtimeConfigResetWorkspaceInfo()
	provider.infos["session-1"].RuntimeConfigOptions = map[string]string{"ultracode": "off"}
	mgr.workspaceInfoProvider = provider

	mock := newRestartMockAgentctlServer(t, false, false)
	mock.newModelState = &streams.SessionModelState{
		CurrentModelID: "mock-fast",
		Models: []streams.SessionModelInfo{
			{ModelID: "mock-fast"}, {ModelID: "mock-smart"},
		},
		SessionSettingsGeneration: 1,
	}
	restartReturned := make(chan struct{})
	mock.mu.Lock()
	mock.setModelCatalogLateEventReady = restartReturned
	mock.setModelResult = &streams.ConfigurationResult{
		ConfigID: "model", Requested: "mock-smart", Effective: "mock-smart", Confirmed: true,
		ModelState: &streams.SessionModelState{
			SessionID: "new-session-123", CurrentModelID: "mock-smart", SessionSettingsGeneration: 2,
			ConfigOptionsComplete: true,
			ConfigOptions:         []streams.ConfigOption{{ID: "ultracode", Type: "boolean"}},
		},
	}
	mock.setModelCatalogLateEventSent = make(chan struct{})
	mock.setModelCatalogLateEvent = &agentctl.AgentEvent{
		Type: streams.EventTypeSessionModels, SessionID: "new-session-123", CurrentModelID: "mock-smart",
		SessionSettingsGeneration: 2,
		ConfigOptions:             []streams.ConfigOption{{ID: "ultracode", Type: "boolean"}},
		Data:                      map[string]any{streams.ConfigOptionsCompleteKey: true},
	}
	mock.mu.Unlock()

	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)

	exec := runtimeConfigResetExecution(client, false)
	exec.SetModeState(&CachedModeState{CurrentModeID: "acceptEdits"})
	require.NoError(t, mgr.executionStore.Add(exec))

	err := mgr.RestartAgentProcess(ctx, exec.ID)
	close(restartReturned)
	require.NoError(t, err)
	require.Equal(t, []string{
		"agent.initialize",
		"agent.session.new",
		"agent.session.set_model",
		"agent.session.set_mode",
		"agent.session.set_config_option",
	}, mock.getWSActions())
	require.Equal(t, []string{"mock-smart"}, mock.getSetModelIDs())
	require.Equal(t, []restartConfigOption{{ID: "ultracode", Value: "false"}}, mock.getSetOptions())
	require.Equal(t, v1.AgentStatusReady, exec.Status)
	select {
	case <-mock.setModelCatalogLateEventSent:
	case <-ctx.Done():
		t.Fatalf("waiting for the matching session_models event after the option write: %v", ctx.Err())
	}
}

func TestManager_ResetAgentContextUsesCorrelatedModelCatalogBeforeDelayedEvent(t *testing.T) {
	mgr := newTestManager(t)
	provider := runtimeConfigResetWorkspaceInfo()
	provider.infos["session-1"].RuntimeConfigOptions = map[string]string{
		"alpha": "enabled", "canonical": "true", "choice": "off", "ultracode": "off", "zeta": "max",
	}
	mgr.workspaceInfoProvider = provider

	mock := newRestartMockAgentctlServer(t, false, false)
	mock.modelState = runtimeConfigResetModelState()
	mock.modelState.SessionID = "reset-session-456"
	mock.modelState.SessionSettingsGeneration = 1
	modelCatalog := runtimeConfigResetReplacementModelState()
	modelCatalog.SessionID = "reset-session-456"
	modelCatalog.SessionSettingsGeneration = 2
	mock.onReset = func() {
		provider.infos["session-1"].RuntimeModel = "mock-fast"
		provider.infos["session-1"].SessionMode = "default"
		provider.infos["session-1"].RuntimeConfigOptions = map[string]string{
			"alpha": "disabled", "canonical": "false", "choice": "on", "ultracode": "on", "zeta": "low",
		}
	}
	mock.mu.Lock()
	mock.setModelResult = &streams.ConfigurationResult{
		ConfigID: "model", Requested: "mock-smart", Effective: "mock-smart", Confirmed: true,
		ModelState: modelCatalog,
	}
	mock.setModelCatalogLateEventSent = make(chan struct{})
	mock.setModelCatalogLateEvent = &agentctl.AgentEvent{
		Type: streams.EventTypeSessionModels, SessionID: "reset-session-456", CurrentModelID: "mock-smart",
		SessionSettingsGeneration: 2, ConfigOptions: modelCatalog.ConfigOptions,
		Data: map[string]any{streams.ConfigOptionsCompleteKey: true},
	}
	mock.mu.Unlock()

	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	require.NoError(t, client.StreamUpdates(ctx, func(agentctl.AgentEvent) {}, nil, nil))

	exec := runtimeConfigResetExecution(client, true)
	exec.SetModelState(&CachedModelState{
		CurrentModelID: "mock-smart",
		ConfigOptions: []streams.ConfigOption{
			{ID: "alpha", Type: "select"}, {ID: "canonical", Type: "select"},
			{ID: "choice", Type: "boolean"}, {ID: "ultracode", Type: "select"}, {ID: "zeta", Type: "select"},
		},
	})
	exec.SetModeState(&CachedModeState{CurrentModeID: "acceptEdits"})
	require.NoError(t, mgr.executionStore.Add(exec))

	require.NoError(t, mgr.ResetAgentContext(ctx, exec.ID))
	require.Equal(t, []string{
		"agent.session.reset", "agent.session.set_model", "agent.session.set_mode",
		"agent.session.set_config_option", "agent.session.set_config_option",
		"agent.session.set_config_option", "agent.session.set_config_option", "agent.session.set_config_option",
	}, mock.getWSActions())
	require.Equal(t, []string{"mock-smart"}, mock.getSetModelIDs())
	require.Equal(t, []restartConfigOption{
		{ID: "alpha", Value: "enabled"}, {ID: "canonical", Value: "true"}, {ID: "choice", Value: "off"},
		{ID: "ultracode", Value: "false"}, {ID: "zeta", Value: "max"},
	}, mock.getSetOptions())
	require.Equal(t, v1.AgentStatusReady, exec.Status)
	select {
	case <-mock.setModelCatalogLateEventSent:
	case <-ctx.Done():
		t.Fatalf("waiting for the matching session_models event after the option write: %v", ctx.Err())
	}
}

func TestRestoreSessionRuntimeConfigCatalogRejectsMismatchedSetModelResult(t *testing.T) {
	mock := newRestartMockAgentctlServer(t, false, false)
	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	exec := runtimeConfigResetExecution(client, true)
	exec.SetModelState(&CachedModelState{
		CurrentModelID: "mock-smart",
		ConfigOptions:  []streams.ConfigOption{{ID: "ultracode", Type: "boolean"}},
	})
	selection := startupModelSelection{
		decision: ModelSelectionDecision{
			EffectiveModel: "mock-smart", Outcome: ModelSelectionOutcomeApplied, SetModelCalled: true,
		},
		configuration: streams.ConfigurationResult{
			Requested: "mock-smart", Effective: "mock-fast", Confirmed: true,
			ModelState: &streams.SessionModelState{
				SessionID: "new-session-123", CurrentModelID: "mock-fast",
				SessionSettingsGeneration: 2, ConfigOptionsComplete: true,
				ConfigOptions: []streams.ConfigOption{{ID: "ultracode", Type: "boolean"}},
			},
		},
	}

	catalog := restoreSessionRuntimeConfigCatalogAfterModelSelection(
		context.Background(), exec, client, "new-session-123", "mock-smart", selection,
	)

	require.Nil(t, catalog.filter)
	require.Nil(t, catalog.typeEvidence)
}

func TestStartupCatalogRejectsSetterResultAtCurrentGeneration(t *testing.T) {
	previous := &streams.SessionModelState{
		SessionID: "new-session-123", CurrentModelID: "mock-fast", SessionSettingsGeneration: 4,
	}
	result := &streams.SessionModelState{
		SessionID: "new-session-123", CurrentModelID: "mock-smart", SessionSettingsGeneration: 4,
		ConfigOptionsComplete: true,
		ConfigOptions:         []streams.ConfigOption{{ID: "ultracode", Type: "boolean"}},
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	selection := startupModelSelection{
		beforeSelection:    previous,
		previousGeneration: previous.SessionSettingsGeneration,
		decision: ModelSelectionDecision{
			EffectiveModel: "mock-smart", Outcome: ModelSelectionOutcomeApplied, SetModelCalled: true,
		},
		configuration: streams.ConfigurationResult{
			Effective: "mock-smart", Confirmed: true, ModelState: result,
		},
	}

	catalog := waitForStartupModelCatalog(ctx, previous.SessionID, selection, func() (*streams.SessionModelState, *streams.SessionModelState) {
		return result, result
	})

	require.Nil(t, catalog)
}
