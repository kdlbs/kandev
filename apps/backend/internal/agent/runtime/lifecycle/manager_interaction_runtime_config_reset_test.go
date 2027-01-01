package lifecycle

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func runtimeConfigResetModelState() *streams.SessionModelState {
	return &streams.SessionModelState{
		CurrentModelID: "mock-fast",
		Models: []streams.SessionModelInfo{
			{ModelID: "mock-fast"},
			{ModelID: "mock-smart"},
		},
	}
}

func runtimeConfigResetReplacementModelState() *streams.SessionModelState {
	return &streams.SessionModelState{
		CurrentModelID: "mock-smart",
		Models: []streams.SessionModelInfo{
			{ModelID: "mock-fast"},
			{ModelID: "mock-smart"},
		},
		ConfigOptionsComplete: true,
		ConfigOptions: []streams.ConfigOption{
			{ID: "alpha", Type: "select", CurrentValue: "disabled"},
			{ID: "canonical", Type: "boolean", CurrentValue: "false"},
			{ID: "choice", Type: "select", CurrentValue: "on"},
			onOffSelectOption("toggle", "off"),
			{ID: "ultracode", Type: "boolean", CurrentValue: "true"},
			{ID: "zeta", Type: "select", CurrentValue: "low"},
		},
	}
}

func runtimeConfigResetWorkspaceInfo() *mockWorkspaceInfoProvider {
	return &mockWorkspaceInfoProvider{
		infos: map[string]*WorkspaceInfo{
			"session-1": {
				SessionID:               "session-1",
				RuntimeModel:            "mock-smart",
				SessionMode:             "acceptEdits",
				RuntimeConfigOptions:    map[string]string{"zeta": "max", "alpha": "enabled"},
				RuntimeConfigOptionsSet: true,
			},
		},
	}
}

func runtimeConfigResetExecution(client *agentctl.Client, initialized bool) *AgentExecution {
	execution := &AgentExecution{
		ID:                 "exec-runtime-config",
		TaskID:             "task-1",
		SessionID:          "session-1",
		AgentProfileID:     "profile-1",
		AgentCommand:       "auggie --model test",
		Status:             v1.AgentStatusRunning,
		WorkspacePath:      "/workspace",
		sessionInitialized: initialized,
		agentctl:           client,
		promptDoneCh:       make(chan PromptCompletionSignal, 1),
	}
	execution.setACPSessionID("old-session")
	return execution
}

// @covers AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.12, AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.13
func TestManager_ResetAgentContext_ReappliesSessionRuntimeConfig(t *testing.T) {
	mgr := newTestManager(t)
	provider := runtimeConfigResetWorkspaceInfo()
	provider.infos["session-1"].RuntimeConfigOptions = map[string]string{
		"alpha":     "enabled",
		"canonical": "true",
		"choice":    "off",
		"toggle":    "true",
		"ultracode": "off",
		"zeta":      "max",
	}
	mgr.workspaceInfoProvider = provider
	mock := newRestartMockAgentctlServer(t, false, false)
	mock.modelState = runtimeConfigResetReplacementModelState()
	mock.onReset = func() {
		provider.infos["session-1"].RuntimeModel = "mock-fast"
		provider.infos["session-1"].SessionMode = "default"
		provider.infos["session-1"].RuntimeConfigOptions = map[string]string{
			"alpha":     "disabled",
			"canonical": "false",
			"choice":    "on",
			"ultracode": "on",
			"zeta":      "low",
		}
	}

	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	require.NoError(t, client.StreamUpdates(ctx, func(agentctl.AgentEvent) {}, nil, nil))

	exec := runtimeConfigResetExecution(client, true)
	exec.SetModelState(&CachedModelState{
		CurrentModelID: "mock-smart",
		ConfigOptions: []streams.ConfigOption{
			{ID: "alpha", Type: "select"},
			{ID: "canonical", Type: "select"},
			{ID: "choice", Type: "boolean"},
			{ID: "ultracode", Type: "select"},
			{ID: "zeta", Type: "select"},
		},
	})
	require.NoError(t, mgr.executionStore.Add(exec))

	require.NoError(t, mgr.ResetAgentContext(ctx, exec.ID))

	actions := mock.getWSActions()
	require.Equal(t, []string{
		"agent.session.reset",
		"agent.session.set_model",
		"agent.session.set_mode",
		"agent.session.set_config_option",
		"agent.session.set_config_option",
		"agent.session.set_config_option",
		"agent.session.set_config_option",
		"agent.session.set_config_option",
		"agent.session.set_config_option",
	}, actions)
	require.Equal(t, []string{"mock-smart"}, mock.getSetModelIDs())
	require.Equal(t, []string{"acceptEdits"}, mock.getSetModeIDs())
	require.Equal(t, []restartConfigOption{
		{ID: "alpha", Value: "enabled"},
		{ID: "canonical", Value: "true"},
		{ID: "choice", Value: "off"},
		{ID: "toggle", Value: "on"},
		{ID: "ultracode", Value: "false"},
		{ID: "zeta", Value: "max"},
	}, mock.getSetOptions())
	require.Equal(t, v1.AgentStatusReady, exec.Status)
}

// @covers AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.12
func TestRestoreRuntimeConfigOptionValueRequiresUniqueBooleanType(t *testing.T) {
	boolean := streams.ConfigOption{ID: "boolean", Type: "boolean"}
	selectOption := streams.ConfigOption{ID: "select", Type: "select"}
	tests := []struct {
		name    string
		catalog *CachedModelState
		id      string
		value   string
		want    string
	}{
		{
			name:    "boolean off",
			catalog: &CachedModelState{ConfigOptions: []streams.ConfigOption{boolean}},
			id:      "boolean",
			value:   "off",
			want:    "false",
		},
		{
			name:    "boolean on",
			catalog: &CachedModelState{ConfigOptions: []streams.ConfigOption{boolean}},
			id:      "boolean",
			value:   "on",
			want:    "true",
		},
		{
			name:    "canonical boolean",
			catalog: &CachedModelState{ConfigOptions: []streams.ConfigOption{boolean}},
			id:      "boolean",
			value:   "false",
			want:    "false",
		},
		{
			name:    "unknown boolean token",
			catalog: &CachedModelState{ConfigOptions: []streams.ConfigOption{boolean}},
			id:      "boolean",
			value:   "disabled",
			want:    "disabled",
		},
		{
			name:    "literal select",
			catalog: &CachedModelState{ConfigOptions: []streams.ConfigOption{selectOption}},
			id:      "select",
			value:   "off",
			want:    "off",
		},
		{
			name:    "missing option",
			catalog: &CachedModelState{ConfigOptions: []streams.ConfigOption{boolean}},
			id:      "missing",
			value:   "off",
			want:    "off",
		},
		{
			name: "missing type",
			catalog: &CachedModelState{ConfigOptions: []streams.ConfigOption{
				{ID: "boolean"},
			}},
			id:    "boolean",
			value: "off",
			want:  "off",
		},
		{
			name: "duplicate ID with different types",
			catalog: &CachedModelState{ConfigOptions: []streams.ConfigOption{
				boolean,
				{ID: "boolean", Type: "select"},
			}},
			id:    "boolean",
			value: "off",
			want:  "off",
		},
		{
			name: "duplicate boolean ID",
			catalog: &CachedModelState{ConfigOptions: []streams.ConfigOption{
				boolean,
				boolean,
			}},
			id:    "boolean",
			value: "off",
			want:  "off",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, test.want, restoreRuntimeConfigOptionValue(test.catalog, test.id, test.value))
		})
	}
}

// @covers AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.12
func TestRestoreSessionRuntimeConfigCatalogUsesCurrentSessionAndModelEvidence(t *testing.T) {
	current := &streams.SessionModelState{
		SessionID:                 "new-session",
		CurrentModelID:            "model-b",
		SessionSettingsGeneration: 4,
		ConfigOptionsComplete:     true,
		ConfigOptions:             []streams.ConfigOption{{ID: "ultracode", Type: "boolean"}},
	}
	stale := &streams.SessionModelState{
		SessionID:                 "old-session",
		CurrentModelID:            "model-b",
		SessionSettingsGeneration: 3,
		ConfigOptionsComplete:     true,
		ConfigOptions:             []streams.ConfigOption{{ID: "ultracode", Type: "select"}},
	}
	state := &CachedModelState{
		CurrentModelID: "model-a",
		ConfigOptions:  []streams.ConfigOption{{ID: "ultracode", Type: "select"}},
	}
	tests := []struct {
		name                string
		state               *CachedModelState
		latest              *streams.SessionModelState
		verified            *streams.SessionModelState
		wantFilter          []streams.ConfigOption
		wantTypeEvidence    []streams.ConfigOption
		wantFilterPresent   bool
		wantEvidencePresent bool
	}{
		{
			name:                "newer matching evidence wins over buffered execution state",
			state:               state,
			latest:              current,
			verified:            current,
			wantFilter:          current.ConfigOptions,
			wantTypeEvidence:    current.ConfigOptions,
			wantFilterPresent:   true,
			wantEvidencePresent: true,
		},
		{
			name:   "stale session evidence is ignored",
			latest: stale,
		},
		{
			name: "wrong effective model is ignored",
			latest: &streams.SessionModelState{
				SessionID: "new-session", CurrentModelID: "model-a", ConfigOptionsComplete: true,
				ConfigOptions: []streams.ConfigOption{{ID: "ultracode", Type: "boolean"}},
			},
		},
		{
			name: "newer model report invalidates an older verified report",
			latest: &streams.SessionModelState{
				SessionID: "new-session", CurrentModelID: "model-a", SessionSettingsGeneration: 5,
			},
			verified: current,
		},
		{
			name: "display-only evidence needs a matching verified report",
			latest: &streams.SessionModelState{
				SessionID: "new-session", CurrentModelID: "model-b", ConfigOptionsDisplayOnly: true,
			},
			verified:          stale,
			wantFilterPresent: true,
		},
		{
			name: "display-only evidence uses a matching verified report for types",
			latest: &streams.SessionModelState{
				SessionID: "new-session", CurrentModelID: "model-b", SessionSettingsGeneration: 4,
				ConfigOptionsDisplayOnly: true,
				ConfigOptions:            []streams.ConfigOption{{ID: "ultracode", Type: "select"}},
			},
			verified:            current,
			wantFilter:          []streams.ConfigOption{{ID: "ultracode", Type: "select"}},
			wantTypeEvidence:    current.ConfigOptions,
			wantFilterPresent:   true,
			wantEvidencePresent: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			catalog := restoreSessionRuntimeConfigCatalogFromEvidence(
				test.state, test.latest, test.verified, "new-session", "model-b",
			)
			require.Equal(t, test.wantFilterPresent, catalog.filter != nil)
			require.Equal(t, test.wantEvidencePresent, catalog.typeEvidence != nil)
			if catalog.filter != nil {
				require.Equal(t, test.wantFilter, catalog.filter.ConfigOptions)
			}
			if catalog.typeEvidence != nil {
				require.Equal(t, test.wantTypeEvidence, catalog.typeEvidence.ConfigOptions)
			}
		})
	}

	t.Run("current session catalog without model selector", func(t *testing.T) {
		catalog := restoreSessionRuntimeConfigCatalogFromEvidence(
			&CachedModelState{
				CurrentModelID: "previous-model",
				ConfigOptions:  []streams.ConfigOption{{ID: "ultracode", Type: "select"}},
			},
			&streams.SessionModelState{
				SessionID:             "new-session",
				ConfigOptionsComplete: true,
				ConfigOptions:         []streams.ConfigOption{{ID: "ultracode", Type: "boolean"}},
			},
			nil,
			"new-session",
			"",
		)
		require.NotNil(t, catalog.filter)
		require.Equal(t, []streams.ConfigOption{{ID: "ultracode", Type: "boolean"}}, catalog.filter.ConfigOptions)
		require.NotNil(t, catalog.typeEvidence)
		require.Equal(t, []streams.ConfigOption{{ID: "ultracode", Type: "boolean"}}, catalog.typeEvidence.ConfigOptions)
	})
}

func TestApplySessionModeAfterResetDoesNotCacheUnconfirmedRequest(t *testing.T) {
	mgr := newTestManager(t)
	mock := newRestartMockAgentctlServer(t, false, false)
	mock.modeResult = &agentctl.ModeResult{Requested: "acceptEdits"}
	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	require.NoError(t, client.StreamUpdates(ctx, func(agentctl.AgentEvent) {}, nil, nil))

	exec := runtimeConfigResetExecution(client, true)
	exec.SetModeState(&CachedModeState{
		CurrentModeID: "default",
		AvailableModes: []streams.SessionModeInfo{
			{ID: "default"}, {ID: "acceptEdits"},
		},
	})

	err := mgr.applySessionModeAfterReset(ctx, exec, "reset-session", "acceptEdits")
	require.ErrorContains(t, err, "not confirmed")
	require.Equal(t, "default", exec.GetModeState().CurrentModeID)
}

func TestReapplySessionModel_RejectsUnadvertisedExactModel(t *testing.T) {
	mgr := newTestManager(t)
	mgr.profileResolver = &restartProfileResolver{profile: &AgentProfileInfo{RequireExactModel: true}}
	mock := newRestartMockAgentctlServer(t, false, false)
	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	require.NoError(t, client.StreamUpdates(ctx, func(agentctl.AgentEvent) {}, nil, nil))

	exec := runtimeConfigResetExecution(client, true)
	exec.SetModelState(&CachedModelState{
		CurrentModelID: "provider-default",
		Models:         []streams.SessionModelInfo{{ModelID: "opus[1m]"}},
	})

	err := mgr.reapplySessionModelAfterReset(ctx, exec, "reset-session", "opus")
	require.ErrorContains(t, err, "requested_not_advertised")
	require.Empty(t, mock.getSetModelIDs())
}

func TestWorkspaceRebindModel_RejectsUnadvertisedExactModel(t *testing.T) {
	mgr := newTestManager(t)
	mgr.profileResolver = &restartProfileResolver{profile: &AgentProfileInfo{RequireExactModel: true}}
	mock := newRestartMockAgentctlServer(t, false, false)
	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	require.NoError(t, client.StreamUpdates(ctx, func(agentctl.AgentEvent) {}, nil, nil))

	exec := runtimeConfigResetExecution(client, true)
	exec.SetModelState(&CachedModelState{
		CurrentModelID: "provider-default",
		Models:         []streams.SessionModelInfo{{ModelID: "opus[1m]"}},
	})

	err := mgr.reapplyReboundSessionConfig(
		ctx,
		exec,
		"rebind-session",
		&CachedModelState{},
		"opus",
		nil,
	)
	require.ErrorContains(t, err, "requested_not_advertised")
	require.Empty(t, mock.getSetModelIDs())
}

func TestManager_RestartAgentProcess_ReappliesSessionRuntimeConfig(t *testing.T) {
	mgr := newTestManager(t)
	provider := runtimeConfigResetWorkspaceInfo()
	mgr.workspaceInfoProvider = provider
	mock := newRestartMockAgentctlServer(t, false, false)
	mock.newModelState = runtimeConfigResetModelState()
	mock.onSessionNew = func() {
		provider.infos["session-1"].RuntimeModel = "mock-fast"
		provider.infos["session-1"].SessionMode = "default"
		provider.infos["session-1"].RuntimeConfigOptions = map[string]string{
			"zeta":  "low",
			"alpha": "disabled",
		}
	}

	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)

	exec := runtimeConfigResetExecution(client, false)
	exec.SetModeState(&CachedModeState{CurrentModeID: "acceptEdits"})
	exec.SetModelState(&CachedModelState{CurrentModelID: "mock-smart"})
	require.NoError(t, mgr.executionStore.Add(exec))

	require.NoError(t, mgr.RestartAgentProcess(ctx, exec.ID))

	actions := mock.getWSActions()
	require.Equal(t, []string{
		"agent.initialize",
		"agent.session.new",
		"agent.session.set_model",
		"agent.session.set_mode",
		"agent.session.set_config_option",
		"agent.session.set_config_option",
	}, actions)
	require.Equal(t, []string{"mock-smart"}, mock.getSetModelIDs())
	require.Equal(t, []string{"acceptEdits"}, mock.getSetModeIDs())
	require.Equal(t, []restartConfigOption{
		{ID: "alpha", Value: "enabled"},
		{ID: "zeta", Value: "max"},
	}, mock.getSetOptions())
	require.Equal(t, v1.AgentStatusReady, exec.Status)
}

func TestManager_ResetAgentContext_FailsClosedOnRuntimeConfigRestore(t *testing.T) {
	mgr := newTestManager(t)
	writer := &captureExecutorRunningWriter{}
	mgr.SetExecutorRunningWriter(writer)
	provider := runtimeConfigResetWorkspaceInfo()
	mgr.workspaceInfoProvider = provider
	mock := newRestartMockAgentctlServer(t, false, false)
	mock.modelState = runtimeConfigResetModelState()
	mock.failConfigOptionID = "alpha"

	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	require.NoError(t, client.StreamUpdates(ctx, func(agentctl.AgentEvent) {}, nil, nil))

	exec := runtimeConfigResetExecution(client, true)
	require.NoError(t, mgr.executionStore.Add(exec))

	err := mgr.ResetAgentContext(ctx, exec.ID)
	require.Error(t, err)
	require.Equal(t, v1.AgentStatusFailed, exec.Status)
	require.NotEmpty(t, exec.ErrorMessage)
	require.NotNil(t, writer.running)
	require.Equal(t, models.ExecutorRunningStatusFailed, writer.running.Status)
	require.Equal(t, []string{"agent.session.reset", "agent.session.set_model", "agent.session.set_mode", "agent.session.set_config_option"}, mock.getWSActions())

	bus := mgr.eventBus.(*MockEventBus)
	for _, event := range bus.PublishedEvents {
		require.NotEqual(t, events.AgentBootReady, event.Type)
		require.NotEqual(t, events.AgentContextReset, event.Type)
	}
}

func TestManager_ResetAgentContext_FailsClosedOnSessionModelRestore(t *testing.T) {
	mgr := newTestManager(t)
	mgr.workspaceInfoProvider = runtimeConfigResetWorkspaceInfo()
	mock := newRestartMockAgentctlServer(t, false, false)
	mock.modelState = runtimeConfigResetModelState()
	mock.failModel = true

	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	require.NoError(t, client.StreamUpdates(ctx, func(agentctl.AgentEvent) {}, nil, nil))

	exec := runtimeConfigResetExecution(client, true)
	require.NoError(t, mgr.executionStore.Add(exec))

	err := mgr.ResetAgentContext(ctx, exec.ID)
	require.Error(t, err)
	require.Equal(t, v1.AgentStatusFailed, exec.Status)
	require.Equal(t, []string{"agent.session.reset", "agent.session.set_model"}, mock.getWSActions())
	require.Empty(t, mock.getSetModeIDs())
	require.Empty(t, mock.getSetOptions())

	bus := mgr.eventBus.(*MockEventBus)
	for _, event := range bus.PublishedEvents {
		require.NotEqual(t, events.AgentBootReady, event.Type)
		require.NotEqual(t, events.AgentContextReset, event.Type)
	}
}

func TestManager_RestartAgentProcess_FailsClosedOnRuntimeConfigRestore(t *testing.T) {
	mgr := newTestManager(t)
	mgr.workspaceInfoProvider = runtimeConfigResetWorkspaceInfo()
	mock := newRestartMockAgentctlServer(t, false, false)
	mock.newModelState = runtimeConfigResetModelState()
	mock.failConfigOptionID = "alpha"

	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)

	exec := runtimeConfigResetExecution(client, false)
	exec.SetModeState(&CachedModeState{CurrentModeID: "acceptEdits"})
	require.NoError(t, mgr.executionStore.Add(exec))

	err := mgr.RestartAgentProcess(ctx, exec.ID)
	require.Error(t, err)
	require.Equal(t, v1.AgentStatusFailed, exec.Status)
	require.NotEmpty(t, exec.ErrorMessage)

	bus := mgr.eventBus.(*MockEventBus)
	for _, event := range bus.PublishedEvents {
		require.NotEqual(t, events.AgentBootReady, event.Type)
		require.NotEqual(t, events.AgentContextReset, event.Type)
	}
}

func TestManager_ResetAgentContext_FailsClosedOnSessionModeRestore(t *testing.T) {
	mgr := newTestManager(t)
	mgr.workspaceInfoProvider = runtimeConfigResetWorkspaceInfo()
	mock := newRestartMockAgentctlServer(t, false, false)
	mock.modelState = runtimeConfigResetModelState()
	mock.failMode = true

	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	require.NoError(t, client.StreamUpdates(ctx, func(agentctl.AgentEvent) {}, nil, nil))

	exec := runtimeConfigResetExecution(client, true)
	require.NoError(t, mgr.executionStore.Add(exec))

	err := mgr.ResetAgentContext(ctx, exec.ID)
	require.Error(t, err)
	require.Equal(t, v1.AgentStatusFailed, exec.Status)
	require.Equal(t, []string{
		"agent.session.reset",
		"agent.session.set_model",
		"agent.session.set_mode",
	}, mock.getWSActions())

	bus := mgr.eventBus.(*MockEventBus)
	for _, event := range bus.PublishedEvents {
		require.NotEqual(t, events.AgentBootReady, event.Type)
		require.NotEqual(t, events.AgentContextReset, event.Type)
	}
}

func TestRuntimeConfigResetModelStateHelperUsesStableValues(t *testing.T) {
	state := runtimeConfigResetModelState()
	require.True(t, slices.ContainsFunc(state.Models, func(model streams.SessionModelInfo) bool {
		return model.ModelID == "mock-smart"
	}))
}

func TestSelectedRuntimeConfigOptionsFiltersInvalidEntries(t *testing.T) {
	tests := []struct {
		name  string
		state *CachedModelState
		want  map[string]string
	}{
		{name: "nil state"},
		{name: "empty state", state: &CachedModelState{}},
		{
			name: "model-shaped entries",
			state: &CachedModelState{ConfigOptions: []streams.ConfigOption{
				{ID: "model", Category: "model", CurrentValue: "mock-smart"},
				{ID: "primary", Category: "model", CurrentValue: "mock-smart"},
			}},
		},
		{
			name: "mode-shaped entries",
			state: &CachedModelState{ConfigOptions: []streams.ConfigOption{
				{ID: "mode", Category: "mode", CurrentValue: "acceptEdits"},
				{ID: "permission", Category: "mode", CurrentValue: "acceptEdits"},
			}},
		},
		{
			name: "provider entries",
			state: &CachedModelState{ConfigOptions: []streams.ConfigOption{
				{ID: "effort", CurrentValue: "high"},
				{ID: "effort", CurrentValue: "max"},
				{ID: "blank", CurrentValue: " "},
			}},
			want: map[string]string{"effort": "max"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, test.want, selectedRuntimeConfigOptions(test.state))
		})
	}
}

func TestSanitizeRuntimeConfigOptionsFiltersInvalidEntries(t *testing.T) {
	options := sanitizeRuntimeConfigOptions(map[string]string{
		"":       "value",
		"model":  "mock-fast",
		"mode":   "default",
		"effort": " max ",
		"blank":  " ",
	})

	require.Equal(t, map[string]string{"effort": "max"}, options)
}

func TestManager_CaptureSessionRuntimeConfigOverlaysPersistedStateAfterLiveState(t *testing.T) {
	mgr := newTestManager(t)
	mgr.workspaceInfoProvider = &mockWorkspaceInfoProvider{
		infos: map[string]*WorkspaceInfo{
			"session-1": {
				SessionID:               "session-1",
				RuntimeModel:            "mock-smart",
				SessionMode:             "acceptEdits",
				RuntimeConfigOptions:    map[string]string{"effort": "low", "removed": "stale"},
				RuntimeConfigOptionsSet: true,
			},
		},
	}
	exec := runtimeConfigResetExecution(nil, true)
	exec.SetModelState(&CachedModelState{
		CurrentModelID:        "mock-smart",
		ConfigOptionsComplete: true,
		ConfigOptions: []streams.ConfigOption{
			{ID: "effort", CurrentValue: "max"},
		},
	})

	config := mgr.captureSessionRuntimeConfigForReset(context.Background(), exec, nil)

	require.Equal(t, map[string]string{"effort": "low"}, config.ConfigOptions)
}

func TestManager_CaptureSessionRuntimeConfigLayersLiveStateOverProfileDefaults(t *testing.T) {
	mgr := newTestManager(t)
	mgr.profileResolver = &restartProfileResolver{profile: &AgentProfileInfo{
		Model:         "mock-fast",
		Mode:          "default",
		ConfigOptions: map[string]string{"effort": "low"},
	}}
	exec := runtimeConfigResetExecution(nil, true)
	exec.SetModelState(&CachedModelState{
		CurrentModelID: "mock-smart",
		ConfigOptions:  []streams.ConfigOption{{ID: "effort", CurrentValue: "max"}},
	})
	exec.SetModeState(&CachedModeState{CurrentModeID: "acceptEdits"})

	config := mgr.captureSessionRuntimeConfigForReset(context.Background(), exec, nil)

	require.Equal(t, "mock-smart", config.Model)
	require.Equal(t, "acceptEdits", config.Mode)
	require.Equal(t, map[string]string{"effort": "max"}, config.ConfigOptions)
}

// @covers AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.12, AC-PLATFORM-SESSION-CONFIG-CROSS-AGENT-RECONCILE-001.13
func TestManager_ResetAgentContext_FallbackReusesCapturedRuntimeConfig(t *testing.T) {
	mgr := newTestManager(t)
	provider := runtimeConfigResetWorkspaceInfo()
	provider.infos["session-1"].RuntimeConfigOptions = map[string]string{
		"alpha":     "enabled",
		"toggle":    "true",
		"ultracode": "on",
		"zeta":      "max",
	}
	mgr.workspaceInfoProvider = provider
	mock := newRestartMockAgentctlServer(t, false, false)
	mock.failSessionReset = true
	mock.newModelState = runtimeConfigResetReplacementModelState()
	mock.onReset = func() {
		provider.infos["session-1"].RuntimeModel = "mock-fast"
		provider.infos["session-1"].SessionMode = "default"
		provider.infos["session-1"].RuntimeConfigOptions = map[string]string{
			"alpha":     "disabled",
			"ultracode": "off",
			"zeta":      "low",
		}
	}

	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)

	exec := runtimeConfigResetExecution(client, true)
	exec.SetModelState(&CachedModelState{CurrentModelID: "mock-smart"})
	require.NoError(t, mgr.executionStore.Add(exec))

	require.NoError(t, mgr.ResetAgentContext(ctx, exec.ID))

	require.Equal(t, []string{"mock-smart"}, mock.getSetModelIDs())
	require.Equal(t, []string{"acceptEdits"}, mock.getSetModeIDs())
	require.Equal(t, []restartConfigOption{
		{ID: "alpha", Value: "enabled"},
		{ID: "toggle", Value: "on"},
		{ID: "ultracode", Value: "true"},
		{ID: "zeta", Value: "max"},
	}, mock.getSetOptions())
}

func TestManager_CaptureSessionRuntimeConfigFiltersPersistedCategorizedOptions(t *testing.T) {
	mgr := newTestManager(t)
	mgr.workspaceInfoProvider = &mockWorkspaceInfoProvider{
		infos: map[string]*WorkspaceInfo{
			"session-1": {
				SessionID: "session-1",
				RuntimeConfigOptions: map[string]string{
					"primary_model":   "mock-smart",
					"permission_mode": "acceptEdits",
					"effort":          "max",
				},
				RuntimeConfigOptionsSet: true,
			},
		},
	}
	exec := runtimeConfigResetExecution(nil, true)
	exec.SetModelState(&CachedModelState{
		CurrentModelID: "mock-smart",
		ConfigOptions: []streams.ConfigOption{
			{ID: "primary_model", Category: "model", CurrentValue: "mock-smart"},
			{ID: "permission_mode", Category: "mode", CurrentValue: "acceptEdits"},
			{ID: "effort", CurrentValue: "max"},
		},
	})

	config := mgr.captureSessionRuntimeConfigForReset(context.Background(), exec, nil)

	require.Equal(t, map[string]string{"effort": "max"}, config.ConfigOptions)
}

func TestSanitizeRuntimeConfigOptionsUsesCapturedOptionCategories(t *testing.T) {
	options := sanitizeRuntimeConfigOptionsWithCatalog(map[string]string{
		"primary_model":   "mock-smart",
		"permission_mode": "acceptEdits",
		"effort":          "max",
	}, &CachedModelState{
		ConfigOptions: []streams.ConfigOption{
			{ID: "primary_model", Category: "model"},
			{ID: "permission_mode", Category: "mode"},
			{ID: "effort", Category: ""},
		},
	})

	require.Equal(t, map[string]string{"effort": "max"}, options)
}
