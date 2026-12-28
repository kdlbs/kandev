package acp

import (
	"encoding/json"
	"testing"

	acpsdk "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/acpcompat"
	"github.com/kandev/kandev/internal/common/sessioncatalog"
	"github.com/stretchr/testify/require"
)

type terminalCatalogProvider interface {
	GetSessionCatalogDiscovery() *sessioncatalog.Discovery
}

// @covers AC-AGENTS-SESSION-CATALOG-002.4
func TestSessionCatalogDiscoveryResult(t *testing.T) {
	for _, tc := range []struct {
		name, response, outcome                                  string
		modelPresent, modelSupported, modePresent, modeSupported bool
		modes                                                    []sessioncatalog.Choice
	}{
		{name: "strict complete empty", response: `{"models":{"currentModelId":"","availableModels":[]}}`, outcome: "complete", modelPresent: true, modelSupported: true},
		{name: "strict mode only", response: `{"modes":{"currentModeId":"code","availableModes":[{"id":"code","name":"Code"}]}}`, outcome: "complete", modePresent: true, modeSupported: true, modes: []sessioncatalog.Choice{{ID: "code", Name: "Code"}}},
		{name: "strict unsupported", response: `{}`, outcome: "unsupported"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			adapter, fake := newSessionResumeAdapter(t, true, true)
			provider, ok := any(adapter).(terminalCatalogProvider)
			if !ok {
				t.Fatal("strict restore has no terminal empty or unsupported discovery evidence")
			}
			require.Nil(t, provider.GetSessionCatalogDiscovery(), "no handshake is not terminal evidence")
			fake.resumeResponse = &acpsdk.ResumeSessionResponse{}
			require.NoError(t, json.Unmarshal([]byte(tc.response), fake.resumeResponse))
			require.NoError(t, adapter.LoadSession(t.Context(), "saved-conversation", nil))
			result := provider.GetSessionCatalogDiscovery()
			require.NotNil(t, result, "a completed restore must report discovery even without a session_models event")
			require.Equal(t, tc.outcome, result.Outcome)
			require.Equal(t, tc.modelPresent, result.Models.Present)
			require.Equal(t, tc.modelSupported, result.Models.Supported)
			require.Empty(t, result.Models.Choices)
			require.Equal(t, tc.modePresent, result.Modes.Present)
			require.Equal(t, tc.modeSupported, result.Modes.Supported)
			require.Equal(t, tc.modes, result.Modes.Choices)
			require.Equal(t, "saved-conversation", adapter.GetSessionID())
		})
	}
}

// @covers AC-AGENTS-SESSION-CATALOG-002.4
func TestSessionCatalogDiscoveryResultDirectResume(t *testing.T) {
	adapter, fake := newSessionResumeAdapter(t, true, true)
	require.NoError(t, adapter.LoadSession(t.Context(), "saved-conversation", nil))
	fake.resumeResponse = &acpsdk.ResumeSessionResponse{}
	require.NoError(t, json.Unmarshal([]byte(`{"models":{"currentModelId":"","availableModels":[]}}`), fake.resumeResponse))
	require.NoError(t, adapter.ResumeSession(t.Context(), "saved-conversation", nil))
	result := any(adapter).(terminalCatalogProvider).GetSessionCatalogDiscovery()
	require.NotNil(t, result)
	require.Equal(t, "complete", result.Outcome)
	require.True(t, result.Models.Supported)
	require.Empty(t, result.Models.Choices, "explicit empty resume must retire the prior advertised model surface")
	require.False(t, result.Modes.Supported)
	require.Equal(t, "saved-conversation", adapter.GetSessionID())
}

func TestContextResetAdvancesCatalogGenerationWithoutSettingsEvents(t *testing.T) {
	adapter, fake := newSessionResumeAdapter(t, true, true)
	fake.resumeResponse = &acpsdk.ResumeSessionResponse{}
	require.NoError(t, json.Unmarshal([]byte(`{"modes":{"currentModeId":"code","availableModes":[{"id":"code","name":"Code"}]}}`), fake.resumeResponse))
	require.NoError(t, adapter.LoadSession(t.Context(), "saved-conversation", nil))
	before := adapter.GetSessionCatalogDiscovery()
	require.Equal(t, sessioncatalog.OutcomeComplete, before.Outcome)

	fake.newResponse = &acpsdk.NewSessionResponse{SessionId: "replacement"}
	_, err := adapter.ResetSession(t.Context(), nil)
	require.NoError(t, err)
	after := adapter.GetSessionCatalogDiscovery()
	require.Equal(t, sessioncatalog.OutcomeUnsupported, after.Outcome)
	require.Greater(t, after.Generation, before.Generation, "the replacement must retire the old choices even without model or mode events")
}

func TestSessionCatalogDiscoveryResultAuthoritativeSurfaceUpdate(t *testing.T) {
	adapter, fake := newSessionResumeAdapter(t, true, true)
	fake.resumeResponse = &acpsdk.ResumeSessionResponse{}
	require.NoError(t, adapter.LoadSession(t.Context(), "saved-conversation", nil))
	initial := adapter.GetSessionCatalogDiscovery()
	require.Equal(t, "unsupported", initial.Outcome)
	var options []acpsdk.SessionConfigOption
	require.NoError(t, json.Unmarshal([]byte(`[{"type":"select","id":"model","name":"Model","category":"model","currentValue":"selected","options":[{"value":"selected","name":"Selected"},{"value":"new","name":"New"}]}]`), &options))
	adapter.handleACPUpdate(acpsdk.SessionNotification{SessionId: "saved-conversation", Update: acpsdk.SessionUpdate{ConfigOptionUpdate: &acpsdk.SessionConfigOptionUpdate{SessionUpdate: "config_option_update", ConfigOptions: options}}}, 0)
	result := adapter.GetSessionCatalogDiscovery()
	require.Equal(t, "complete", result.Outcome, "a real later provider advertisement must supersede initial unsupported discovery")
	require.True(t, result.Models.Present)
	require.True(t, result.Models.Supported)
	require.Equal(t, []sessioncatalog.Choice{{ID: "selected", Name: "Selected"}, {ID: "new", Name: "New"}}, result.Models.Choices)
	require.False(t, result.Modes.Supported)
	require.Greater(t, result.Generation, initial.Generation)
	require.Equal(t, "saved-conversation", adapter.GetSessionID())
}

// @covers AC-AGENTS-SESSION-CATALOG-002.4
func TestSessionCatalogDiscoveryConfigOptionModes(t *testing.T) {
	const permissionModes = `{"configOptions":[{"type":"select","id":"approval","name":"Approval","category":"mode","currentValue":"ask",
		"options":[{"value":"ask","name":"Ask"},{"value":"code","name":"Code"}]}]}`
	const piThinking = `{"configOptions":[{"type":"select","id":"thought_level","name":"Thinking","category":"thought_level","currentValue":"low",
		"options":[{"value":"low","name":"Low"},{"value":"high","name":"High"}]}]}`
	const metaModes = `{"_meta":{"configOptions":[{"type":"select","id":"approval","name":"Approval","category":"mode","currentValue":"ask",
		"options":[{"value":"ask","name":"Ask"},{"value":"code","name":"Code"}]}]}}`
	agents := []struct{ name, agentID, response, firstMode string }{
		{name: "config option mode", agentID: codexAgentID, response: permissionModes, firstMode: "ask"},
		{name: "meta config option mode", agentID: codexAgentID, response: metaModes, firstMode: "ask"},
		{name: "Pi thought level", agentID: acpcompat.PiAgentID, response: piThinking, firstMode: "low"},
	}
	handshakes := []struct {
		name string
		run  func(*testing.T, *Adapter, *sessionResumeAgent, string)
	}{
		{name: "new", run: func(t *testing.T, adapter *Adapter, fake *sessionResumeAgent, response string) {
			fake.newResponse = &acpsdk.NewSessionResponse{}
			require.NoError(t, json.Unmarshal([]byte(response), fake.newResponse))
			_, err := adapter.NewSession(t.Context(), nil)
			require.NoError(t, err)
		}},
		{name: "load", run: func(t *testing.T, adapter *Adapter, fake *sessionResumeAgent, response string) {
			adapter.capabilities.SessionCapabilities.Resume = nil
			require.NoError(t, json.Unmarshal([]byte(response), &fake.loadResponse))
			require.NoError(t, adapter.LoadSession(t.Context(), "saved-conversation", nil))
		}},
		{name: "resume", run: func(t *testing.T, adapter *Adapter, fake *sessionResumeAgent, response string) {
			fake.resumeResponse = &acpsdk.ResumeSessionResponse{}
			require.NoError(t, json.Unmarshal([]byte(response), fake.resumeResponse))
			require.NoError(t, adapter.ResumeSession(t.Context(), "saved-conversation", nil))
		}},
	}
	for _, agent := range agents {
		for _, handshake := range handshakes {
			t.Run(agent.name+"/"+handshake.name, func(t *testing.T) {
				adapter, fake := newSessionResumeAdapter(t, true, true)
				adapter.agentID = agent.agentID
				adapter.dialect = newACPDialect(agent.agentID)
				handshake.run(t, adapter, fake, agent.response)
				result := adapter.GetSessionCatalogDiscovery()
				require.NotNil(t, result)
				require.Equal(t, sessioncatalog.OutcomeComplete, result.Outcome)
				require.True(t, result.Modes.Present)
				require.True(t, result.Modes.Supported)
				require.NotEmpty(t, result.Modes.Choices)
				require.Equal(t, agent.firstMode, result.Modes.Choices[0].ID)
				require.False(t, result.Models.Supported)
			})
		}
	}
}

// @covers AC-AGENTS-SESSION-CATALOG-002.4
func TestSessionCatalogDiscoveryPiThinkingUpdate(t *testing.T) {
	adapter, fake := newSessionResumeAdapter(t, true, true)
	adapter.agentID = acpcompat.PiAgentID
	adapter.dialect = newACPDialect(acpcompat.PiAgentID)
	fake.resumeResponse = &acpsdk.ResumeSessionResponse{}
	require.NoError(t, adapter.LoadSession(t.Context(), "saved-conversation", nil))
	require.Equal(t, sessioncatalog.OutcomeUnsupported, adapter.GetSessionCatalogDiscovery().Outcome)
	var options []acpsdk.SessionConfigOption
	require.NoError(t, json.Unmarshal([]byte(`[{"type":"select","id":"thought_level","name":"Thinking","category":"thought_level","currentValue":"low","options":[{"value":"low","name":"Low"}]}]`), &options))
	adapter.handleACPUpdate(acpsdk.SessionNotification{SessionId: "saved-conversation", Update: acpsdk.SessionUpdate{ConfigOptionUpdate: &acpsdk.SessionConfigOptionUpdate{SessionUpdate: "config_option_update", ConfigOptions: options}}}, 0)
	result := adapter.GetSessionCatalogDiscovery()
	require.Equal(t, sessioncatalog.OutcomeComplete, result.Outcome, "Pi advertises its mode surface as thought_level")
	require.True(t, result.Modes.Supported)
	require.Equal(t, []sessioncatalog.Choice{{ID: "low", Name: "Low"}}, result.Modes.Choices)
}
