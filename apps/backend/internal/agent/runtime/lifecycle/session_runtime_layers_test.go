package lifecycle

import (
	"context"
	"slices"
	"sort"
	"sync"
	"testing"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/acpcompat"
	ws "github.com/kandev/kandev/pkg/websocket"
)

// settledCatalogState builds a CachedModelState whose config-option catalog is
// settled and advertises exactly the given option IDs (category left blank so
// they are restorable), each with a current value.
func settledCatalogState(currentModel string, advertised map[string]string) *CachedModelState {
	options := make([]streams.ConfigOption, 0, len(advertised))
	for id, value := range advertised {
		options = append(options, streams.ConfigOption{
			Type:         "select",
			ID:           id,
			CurrentValue: value,
		})
	}
	return &CachedModelState{
		CurrentModelID:       currentModel,
		ConfigOptions:        options,
		ConfigOptionsSettled: true,
	}
}

// configOptionRecorder wraps the mock handler to capture the config_id values
// that reach the agent via set_config_option, and optionally errors on one id.
func configOptionRecorder(mock *mockAgentServer, failID string) *sync.Map {
	seen := &sync.Map{}
	base := mock.defaultHandler
	mock.handler = func(msg ws.Message) *ws.Message {
		if msg.Action == "agent.session.set_config_option" {
			var payload struct {
				ConfigID string `json:"config_id"`
				Value    string `json:"value"`
			}
			if err := msg.ParsePayload(&payload); err == nil {
				seen.Store(payload.ConfigID, payload.Value)
				if failID != "" && payload.ConfigID == failID {
					resp, _ := ws.NewError(msg.ID, msg.Action,
						ws.ErrorCodeInternalError, "option not supported", nil)
					return resp
				}
			}
		}
		return base(msg)
	}
	return seen
}

// connectAgentStream opens the agent updates WebSocket so SetConfigOption calls
// can round-trip, then waits until the mock observes the connection.
func connectAgentStream(t *testing.T, mock *mockAgentServer, client *agentctl.Client) <-chan struct{} {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	disconnected := make(chan struct{})
	var disconnectOnce sync.Once
	if err := client.StreamUpdates(ctx, func(agentctl.AgentEvent) {}, nil, func(error) {
		disconnectOnce.Do(func() { close(disconnected) })
	}); err != nil {
		t.Fatalf("connect agent stream: %v", err)
	}
	select {
	case <-mock.wsConnected:
	case <-time.After(5 * time.Second):
		t.Fatal("agent stream never connected")
	}
	return disconnected
}

// TestApplyRuntimeSessionLayersFiltersUnadvertisedOptions verifies that the
// startup/resume replay path drops persisted config options the current agent
// does not advertise, so they are neither sent nor reported as startup
// failures, while advertised options still apply and real failures surface.
func TestApplyRuntimeSessionLayersFiltersUnadvertisedOptions(t *testing.T) {
	sentKeys := func(seen *sync.Map) []string {
		keys := make([]string, 0)
		seen.Range(func(k, _ any) bool {
			keys = append(keys, k.(string))
			return true
		})
		sort.Strings(keys)
		return keys
	}

	t.Run("drops unadvertised prior-agent keys", func(t *testing.T) {
		mock := newMockAgentServer(t)
		defer mock.Close()
		seen := configOptionRecorder(mock, "")

		sm := NewSessionManager(newSessionTestLogger(), newTestStopCh(t))
		client := createTestClient(t, mock.server.URL)
		defer client.Close()
		connectAgentStream(t, mock, client)
		execution := &AgentExecution{ID: "e1", SessionID: "s1", agentctl: client}
		execution.SetModelState(settledCatalogState("cur", map[string]string{
			"reasoning": "high", "fast": "on", "context": "repo",
		}))

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, failed, _ := sm.applyRuntimeSessionLayers(
			ctx, execution, "cfg",
			map[string]string{"reasoning": "high", "fast": "off", "effort": "x", "thinking": "y"}, execution.GetModelState(), nil,
		)

		if len(failed) != 0 {
			t.Fatalf("expected no failed options, got %v", failed)
		}
		got := sentKeys(seen)
		want := []string{"fast", "reasoning"}
		if value, _ := seen.Load("fast"); value != "off" {
			t.Errorf("select value = %v", value)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("sent config options = %v, want %v (effort/thinking must be dropped)", got, want)
		}
	})

	t.Run("drops unverified keys from a partial catalog", func(t *testing.T) {
		mock := newMockAgentServer(t)
		defer mock.Close()
		seen := configOptionRecorder(mock, "")

		sm := NewSessionManager(newSessionTestLogger(), newTestStopCh(t))
		client := createTestClient(t, mock.server.URL)
		defer client.Close()
		connectAgentStream(t, mock, client)
		state := &CachedModelState{
			CurrentModelID: "cur",
			ConfigOptions: []streams.ConfigOption{
				{ID: "known", Type: "boolean", CurrentValue: "false"},
			},
			VerifiedConfigOptionIDs: []string{"known"},
		}
		execution := &AgentExecution{ID: "e4", SessionID: "s4", agentctl: client}
		execution.SetModelState(state)

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, failed, _ := sm.applyRuntimeSessionLayers(
			ctx, execution, "cfg",
			map[string]string{"known": "on", "retired": "off"}, execution.GetModelState(), nil,
		)

		if len(failed) != 0 {
			t.Fatalf("expected no failed options, got %v", failed)
		}
		if got := sentKeys(seen); !slices.Equal(got, []string{"known"}) {
			t.Fatalf("sent config options = %v, want only verified key known", got)
		}
	})

	t.Run("unknown catalog (nil model state) sends no options and reports no failures", func(t *testing.T) {
		mock := newMockAgentServer(t)
		defer mock.Close()
		seen := configOptionRecorder(mock, "")

		sm := NewSessionManager(newSessionTestLogger(), newTestStopCh(t))
		client := createTestClient(t, mock.server.URL)
		defer client.Close()
		connectAgentStream(t, mock, client)
		// Leave model state nil: the current agent's option catalog is unknown,
		// so replay must fail safe and send nothing (spec failure mode).
		execution := &AgentExecution{ID: "e3", SessionID: "s3", agentctl: client}

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, failed, _ := sm.applyRuntimeSessionLayers(
			ctx, execution, "cfg",
			map[string]string{"reasoning": "high", "effort": "x", "thinking": "y"}, nil, nil,
		)

		if len(failed) != 0 {
			t.Fatalf("expected no failed options for unknown catalog, got %v", failed)
		}
		if got := sentKeys(seen); len(got) != 0 {
			t.Fatalf("expected no options sent for unknown catalog, got %v", got)
		}
	})

	t.Run("advertised option value rejection still surfaces", func(t *testing.T) {
		mock := newMockAgentServer(t)
		defer mock.Close()
		configOptionRecorder(mock, "reasoning")

		sm := NewSessionManager(newSessionTestLogger(), newTestStopCh(t))
		client := createTestClient(t, mock.server.URL)
		defer client.Close()
		connectAgentStream(t, mock, client)
		execution := &AgentExecution{ID: "e2", SessionID: "s2", agentctl: client}
		execution.SetModelState(settledCatalogState("cur", map[string]string{
			"reasoning": "high", "fast": "on",
		}))

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, failed, _ := sm.applyRuntimeSessionLayers(
			ctx, execution, "cfg",
			map[string]string{"reasoning": "high", "effort": "x"}, execution.GetModelState(), nil,
		)

		if len(failed) != 1 || failed[0] != "reasoning" {
			t.Fatalf("expected [reasoning] in failed, got %v", failed)
		}
	})
}

func codexSpeedOption(current string) streams.ConfigOption {
	return streams.ConfigOption{ID: "fast-mode", Type: "select", Category: "speed", CurrentValue: current,
		Options: []streams.ConfigOptionValue{{Value: "fast"}, {Value: "off"}}}
}

func TestInitializeAndPromptWithLayersBooleanReplay(t *testing.T) {
	boolean := func(id, current string) streams.ConfigOption {
		return streams.ConfigOption{ID: id, Type: "boolean", CurrentValue: current}
	}
	const codex = acpcompat.CodexAgentID
	for _, tc := range []struct {
		name, agent                     string
		option                          streams.ConfigOption
		profile, saved, baseline, final string
		want                            []string
		reject                          bool
	}{
		{"disabled", codex, boolean("fast-mode", "false"), "off", "off", "false", "false", nil, false},
		{"enabled", codex, boolean("fast-mode", "true"), "", "on", "", "true", nil, false},
		{"override", "generic-acp", boolean("other", "false"), "on", "off", "true", "false", []string{"true", "false"}, false},
		{"unknown", "generic-acp", boolean("other", ""), "on", "off", "true", "false", []string{"true", "false"}, false},
		{"rejected", "generic-acp", boolean("other", "true"), "", "off", "", "true", []string{"false"}, true},
		{"retry", "generic-acp", boolean("other", "true"), "", "off", "", "false", []string{"false"}, false},
		{"standard", codex, codexSpeedOption("off"), "false", "false", "off", "off", nil, false},
		{"fast", codex, codexSpeedOption("fast"), "", "true", "", "fast", nil, false},
		{"legacy on match", codex, codexSpeedOption("fast"), "", "on", "", "fast", nil, false},
		{"legacy on write", codex, codexSpeedOption("off"), "", "on", "", "fast", []string{"fast"}, false},
		{"fast boolean", codex, boolean("fast-mode", "true"), "", "fast", "", "true", nil, false},
		{"boolean override", codex, boolean("fast-mode", "false"), "fast", "off", "true", "false", []string{"true", "false"}, false},
		{"speed override", codex, codexSpeedOption("off"), "true", "false", "fast", "off", []string{"fast", "off"}, false},
		{"unknown speed", codex, codexSpeedOption(""), "true", "false", "fast", "off", []string{"fast", "off"}, false},
		{"speed rejected", codex, codexSpeedOption("off"), "", "true", "", "off", []string{"fast"}, true},
		{"select from boolean", "generic-acp", onOffSelectOption("other", "on"), "", "false", "", "off", []string{"off"}, false},
		{"select match", "generic-acp", onOffSelectOption("other", "on"), "", "true", "", "on", nil, false},
		{"select override", "generic-acp", onOffSelectOption("other", "off"), "true", "false", "on", "off", []string{"on", "off"}, false},
		{"select unknown", "generic-acp", onOffSelectOption("other", ""), "", "true", "", "on", []string{"on"}, false},
		{"select rejected", "generic-acp", onOffSelectOption("other", "off"), "", "true", "", "off", []string{"on"}, true},
		{"speed retry", codex, codexSpeedOption("off"), "", "true", "", "fast", []string{"fast"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMockAgentServer(t)
			t.Cleanup(mock.Close)
			var mu sync.Mutex
			var writes []string
			current := tc.option.CurrentValue
			mock.handler = func(msg ws.Message) *ws.Message {
				mu.Lock()
				defer mu.Unlock()
				switch msg.Action {
				case "agent.session.load":
					resp, _ := ws.NewResponse(msg.ID, msg.Action, map[string]any{"success": true, "model_state": map[string]any{
						"session_id": modelOptionsTestNativeID, "current_model_id": "sonnet",
						"models":                  []streams.SessionModelInfo{{ModelID: "sonnet"}},
						"config_options_complete": true, "session_settings_generation": 1,
						"config_options": []streams.ConfigOption{tc.option},
					}})
					return resp
				case "agent.session.set_config_option":
					var body struct {
						ID    string `json:"config_id"`
						Value string `json:"value"`
					}
					if err := msg.ParsePayload(&body); err != nil || body.ID != tc.option.ID {
						t.Errorf("unexpected setter: %+v, %v", body, err)
					}
					writes = append(writes, body.Value)
					if tc.reject {
						resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "rejected", nil)
						return resp
					}
					current = body.Value
				}
				return mock.defaultHandler(msg)
			}
			original, failed := runStartupReplay(t, mock, tc.agent, "", map[string]string{tc.option.ID: tc.profile}, map[string]string{tc.option.ID: tc.saved, "stale": "on"})
			mu.Lock()
			defer mu.Unlock()
			if !slices.Equal(writes, tc.want) {
				t.Errorf("writes = %q, want %q", writes, tc.want)
			}
			if tc.profile != "" && original[tc.option.ID] != tc.baseline {
				t.Errorf("original = %v", original)
			}
			var wantFailed []string
			if tc.reject {
				wantFailed = []string{tc.option.ID}
			}
			if !slices.Equal(failed, wantFailed) || current != tc.final {
				t.Errorf("failed = %v, current = %q, want %v and %q", failed, current, wantFailed, tc.final)
			}
		})
	}
}
