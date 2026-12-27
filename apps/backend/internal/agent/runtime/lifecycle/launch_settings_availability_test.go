package lifecycle

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/acpcompat"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/pkg/agent"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

func TestLaunchSettingAvailability(t *testing.T) {
	tests := []struct {
		name        string
		agentID     string
		options     []streams.ConfigOption
		id          string
		value       string
		resolved    string
		unavailable bool
	}{
		{
			name: "missing saved select choice is unavailable",
			options: []streams.ConfigOption{{
				ID: "effort", Type: "select", CurrentValue: "medium",
				Options: []streams.ConfigOptionValue{{Value: "low"}, {Value: "medium"}},
			}},
			id: "effort", value: "ultra", resolved: "ultra", unavailable: true,
		},
		{
			name: "available select choice is kept",
			options: []streams.ConfigOption{{
				ID: "effort", Type: "select", CurrentValue: "medium",
				Options: []streams.ConfigOptionValue{{Value: "low"}, {Value: "medium"}},
			}},
			id: "effort", value: "medium", resolved: "medium",
		},
		{
			name:    "empty choices are incomplete evidence",
			options: []streams.ConfigOption{{ID: "effort", Type: "select"}},
			id:      "effort", value: "ultra", resolved: "ultra",
		},
		{
			name:    "missing option is incomplete evidence",
			options: []streams.ConfigOption{{ID: "other", Type: "select", Options: []streams.ConfigOptionValue{{Value: "low"}}}},
			id:      "effort", value: "ultra", resolved: "ultra",
		},
		{
			name: "duplicate options are ambiguous evidence",
			options: []streams.ConfigOption{
				{ID: "effort", Type: "select", Options: []streams.ConfigOptionValue{{Value: "low"}}},
				{ID: "effort", Type: "select", Options: []streams.ConfigOptionValue{{Value: "medium"}}},
			},
			id: "effort", value: "ultra", resolved: "ultra",
		},
		{
			name:    "boolean true is normalized",
			options: []streams.ConfigOption{{ID: "thinking", Type: "boolean", CurrentValue: "true"}},
			id:      "thinking", value: "on", resolved: "true",
		},
		{
			name:    "invalid boolean is unavailable",
			options: []streams.ConfigOption{{ID: "thinking", Type: "boolean", CurrentValue: "false"}},
			id:      "thinking", value: "sometimes", resolved: "sometimes", unavailable: true,
		},
		{
			name:    "Codex speed aliases resolve before availability",
			agentID: acpcompat.CodexAgentID,
			options: []streams.ConfigOption{{
				ID: "fast-mode", Type: "select", Category: "speed", CurrentValue: "off",
				Options: []streams.ConfigOptionValue{{Value: "off"}, {Value: "fast"}},
			}},
			id: "fast-mode", value: "true", resolved: "fast",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			resolved, _, unavailable, _ := launchSettingAvailability(
				test.agentID, &CachedModelState{ConfigOptions: test.options}, test.id, test.value,
			)
			require.Equal(t, test.resolved, resolved)
			require.Equal(t, test.unavailable, unavailable)
		})
	}
}

func TestRestoreRuntimeConfigOptionValueForAgentUsesCodexSpeedEquivalence(t *testing.T) {
	catalog := &CachedModelState{ConfigOptions: []streams.ConfigOption{codexSpeedOption("off")}}
	require.Equal(t, "fast", restoreRuntimeConfigOptionValueForAgent(acpcompat.CodexAgentID, catalog, "fast-mode", "true"))
	require.Equal(t, "off", restoreRuntimeConfigOptionValueForAgent(acpcompat.CodexAgentID, catalog, "fast-mode", "false"))
}

func TestRestoreUnavailableLaunchSettingSkipsRequestAndReportsOnce(t *testing.T) {
	for _, test := range []struct {
		name         string
		policy       SessionSettingsPolicy
		wantReported bool
	}{
		{name: "strict restore", policy: SessionSettingsPolicyStrict, wantReported: true},
		{name: "provider restored recovery", policy: SessionSettingsPolicyProviderRestored},
	} {
		t.Run(test.name, func(t *testing.T) {
			savedValue := " ultra "
			mock := newMockAgentServer(t)
			t.Cleanup(mock.Close)
			seen := configOptionRecorder(mock, "")
			log := newSessionTestLogger()
			mgr := newTestManager(t)
			tracked := &MockEventBusWithTracking{}
			mgr.sessionManager.SetDependencies(NewEventPublisher(tracked, log), nil, nil, nil)
			mgr.workspaceInfoProvider = &mockWorkspaceInfoProvider{infos: map[string]*WorkspaceInfo{
				"session": {
					SessionID: "session", ExplicitRuntimeConfigOptions: map[string]string{"effort": savedValue},
				},
			}}
			client := createTestClient(t, mock.server.URL)
			t.Cleanup(client.Close)
			execution := &AgentExecution{
				ID: "restore-unavailable-option", TaskID: "task", SessionID: "session", AgentID: "generic-acp",
				SessionSettingsPolicy: test.policy, agentctl: client,
			}
			execution.setACPSessionID("native")
			execution.SetModelState(&CachedModelState{
				CurrentModelID: "mock-fast", ConfigOptionsComplete: true, ConfigOptionsSettled: true,
				SessionSettingsGeneration: 7,
				ConfigOptions: []streams.ConfigOption{{
					ID: "effort", Name: "Effort", Type: "select", CurrentValue: "high",
					Options: []streams.ConfigOptionValue{{Value: "low", Name: "Low"}, {Value: "high", Name: "High"}},
				}},
			})

			err := mgr.restoreSessionRuntimeConfigWithClient(t.Context(), execution, client, "native", models.SessionRuntimeConfig{
				ConfigOptions: map[string]string{"effort": savedValue},
			})
			require.NoError(t, err)
			_, optionWasSent := seen.Load("effort")
			require.False(t, optionWasSent)
			var reports []map[string]any
			for _, event := range tracked.getStreamEvents() {
				if data, ok := event.Data.Data.(map[string]any); ok {
					if settings, present := data["launch_settings_unavailable"].([]map[string]any); present {
						reports = settings
					}
				}
			}
			if test.wantReported {
				require.Equal(t, []map[string]any{{"id": "effort", "name": "Effort", "value": savedValue, "current_value": "high", "current_choice_name": "High"}}, reports)
				var unavailableEvent *AgentStreamEventData
				for _, event := range tracked.getStreamEvents() {
					if data, ok := event.Data.Data.(map[string]any); ok {
						if _, present := data["launch_settings_unavailable"]; present {
							unavailableEvent = event.Data
						}
					}
				}
				require.NotNil(t, unavailableEvent)
				require.Equal(t, "mock-fast", unavailableEvent.CurrentModelID)
				require.Equal(t, uint64(7), unavailableEvent.SessionSettingsGeneration)
			} else {
				require.Empty(t, reports)
			}
		})
	}
}

func TestUnavailableLaunchSettingsReportUsesAvailabilitySnapshot(t *testing.T) {
	log := newSessionTestLogger()
	tracked := &MockEventBusWithTracking{}
	sm := NewSessionManager(log, newTestStopCh(t))
	sm.SetDependencies(NewEventPublisher(tracked, log), nil, nil, nil)
	execution := &AgentExecution{ID: "exec", TaskID: "task", SessionID: "session"}
	execution.SetModelState(&CachedModelState{
		CurrentModelID: "new-model", SessionSettingsGeneration: 9,
	})

	sm.publishUnavailableLaunchSettingsEvent(execution, "native", []unavailableLaunchSetting{{
		ID: "effort", Value: "max",
	}}, &CachedModelState{
		CurrentModelID: "checked-model", SessionSettingsGeneration: 7,
	})

	events := tracked.getStreamEvents()
	require.Len(t, events, 1)
	require.Equal(t, "checked-model", events[0].Data.CurrentModelID)
	require.Equal(t, uint64(7), events[0].Data.SessionSettingsGeneration)
}

func TestUnavailableLaunchSettingContinues(t *testing.T) {
	mock := newMockAgentServer(t)
	t.Cleanup(mock.Close)
	seen := configOptionRecorder(mock, "")
	base := mock.handler
	state := func(generation uint64) map[string]any {
		return map[string]any{
			"session_id": modelOptionsTestNativeID, "current_model_id": "sonnet",
			"models":                  []streams.SessionModelInfo{{ModelID: "sonnet"}},
			"config_options_complete": true, "session_settings_generation": generation,
			"config_options": []streams.ConfigOption{
				{ID: "model", Type: "select", Category: "model", CurrentValue: "sonnet"},
				{ID: "profile_effort", Type: "select", CurrentValue: "high",
					Options: []streams.ConfigOptionValue{{Value: "low"}, {Value: "high"}}},
				{ID: "effort", Type: "select", Name: "Effort", CurrentValue: "high",
					Options: []streams.ConfigOptionValue{{Value: "low", Name: "Low"}, {Value: "high", Name: "High"}}},
			},
		}
	}
	mock.handler = func(msg ws.Message) *ws.Message {
		switch msg.Action {
		case "agent.session.load":
			response, _ := ws.NewResponse(msg.ID, msg.Action, map[string]any{
				"success": true, "model_state": state(1),
			})
			return response
		case "agent.session.set_model":
			response, _ := ws.NewResponse(msg.ID, msg.Action, map[string]any{
				"effective": "sonnet", "confirmed": true, "config_id": "model", "model_state": state(2),
			})
			return response
		default:
			return base(msg)
		}
	}

	log := newSessionTestLogger()
	events := &MockEventBusWithTracking{}
	sm := NewSessionManager(log, newTestStopCh(t))
	sm.SetDependencies(NewEventPublisher(events, log), nil, nil, nil)
	client := createTestClient(t, mock.server.URL)
	disconnected := connectAgentStream(t, mock, client)
	t.Cleanup(func() {
		client.Close()
		select {
		case <-disconnected:
		case <-time.After(5 * time.Second):
			t.Error("agent stream did not finish draining")
		}
	})
	execution := &AgentExecution{
		ID: "unavailable-launch-setting", TaskID: "task", SessionID: "session", AgentID: "generic-acp",
		WorkspacePath: t.TempDir(), agentctl: client,
		promptDoneCh: make(chan PromptCompletionSignal, 1),
	}
	execution.setACPSessionID(modelOptionsTestNativeID)
	config := &testAgent{id: "generic-acp", enabled: true, runtimeConfig: &agents.RuntimeConfig{
		Cmd: agents.NewCommand("generic-acp"), Protocol: agent.ProtocolACP,
		SessionConfig: agents.SessionConfig{NativeSessionResume: true},
	}}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	promptDispatched := make(chan struct{}, 1)
	execution.setInitialPromptDispatchCallbacks(nil, func() {
		promptDispatched <- struct{}{}
		execution.promptDoneCh <- PromptCompletionSignal{
			StopReason: "test-complete", PromptGeneration: execution.promptGenerationSnapshot(),
		}
	}, nil)
	err := sm.initializeAndPromptWithLayers(
		ctx, execution, config, "continue", nil, nil, func(string) error { return nil },
		"", "", map[string]string{"profile_effort": " profile-ultra "},
		"sonnet", "", map[string]string{"effort": " ultra "},
		StartModelPolicy{}, map[string]string{"effort": " ultra ", "profile_effort": " profile-ultra "},
	)
	require.NoError(t, err)
	select {
	case <-promptDispatched:
	case <-time.After(3 * time.Second):
		t.Fatal("initial prompt was not dispatched")
	}
	require.Contains(t, mock.getActionLog(), "agent.prompt")
	_, profileCalled := seen.Load("profile_effort")
	_, runtimeCalled := seen.Load("effort")
	require.False(t, profileCalled)
	require.False(t, runtimeCalled)

	var reports []map[string]any
	for _, event := range events.getStreamEvents() {
		if data, ok := event.Data.Data.(map[string]any); ok {
			if settings, ok := data["launch_settings_unavailable"].([]map[string]any); ok {
				reports = settings
			}
		}
	}
	require.Equal(t, []map[string]any{
		{"id": "effort", "name": "Effort", "value": " ultra ", "current_value": "high", "current_choice_name": "High"},
		{"id": "profile_effort", "value": " profile-ultra ", "current_value": "high"},
	}, reports)
	var unavailableEvent *AgentStreamEventData
	for _, event := range events.getStreamEvents() {
		if data, ok := event.Data.Data.(map[string]any); ok {
			if _, present := data["launch_settings_unavailable"]; present {
				unavailableEvent = event.Data
			}
		}
	}
	require.NotNil(t, unavailableEvent)
	require.Equal(t, "sonnet", unavailableEvent.CurrentModelID)
	require.Equal(t, uint64(2), unavailableEvent.SessionSettingsGeneration)
}
