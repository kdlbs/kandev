package client

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	protocol "github.com/kandev/kandev/pkg/codexappserver"
	ws "github.com/kandev/kandev/pkg/websocket"
)

func TestForkSessionUsesNativeControlAction(t *testing.T) {
	c, captured := captureStreamRequest(t, okResponse(map[string]any{
		"success": true, "session_id": "forked-thread",
	}))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	fork := reflect.ValueOf(c).MethodByName("ForkSession")
	if !fork.IsValid() {
		t.Fatal("agentctl client does not expose native conversation fork")
	}
	results := fork.Call([]reflect.Value{
		reflect.ValueOf(ctx), reflect.ValueOf("source-thread"), reflect.ValueOf("completed-turn"),
	})
	if len(results) != 2 || !results[1].IsNil() {
		t.Fatalf("ForkSession results = %#v", results)
	}
	if got := results[0].String(); got != "forked-thread" {
		t.Fatalf("forked session ID = %q, want forked-thread", got)
	}
	request := captured()
	if request.Action != "agent.session.fork" {
		t.Fatalf("action = %q, want agent.session.fork", request.Action)
	}
	var payload map[string]string
	if err := request.ParsePayload(&payload); err != nil {
		t.Fatalf("parse request: %v", err)
	}
	if payload["session_id"] != "source-thread" || payload["completed_turn_id"] != "completed-turn" {
		t.Fatalf("fork request payload = %#v", payload)
	}
}

func TestForkSessionPreservesKnownPreProviderRefusal(t *testing.T) {
	c, _ := captureStreamRequest(t, func(msg ws.Message) *ws.Message {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict, "thread still has active work", nil)
		return resp
	})

	_, err := c.ForkSession(context.Background(), "source-thread", "completed-turn")
	if !errors.Is(err, protocol.ErrForkPrecondition) {
		t.Fatalf("ForkSession error = %v, want typed pre-provider refusal", err)
	}
}

func TestWorkflowInvocationIDIsForwardedOnlyForBoundSessionRequests(t *testing.T) {
	operations := []struct {
		name string
		run  func(context.Context, *Client) error
	}{
		{name: "new", run: func(ctx context.Context, client *Client) error {
			_, err := client.NewSession(ctx, "/workspace", nil)
			return err
		}},
		{name: "load", run: func(ctx context.Context, client *Client) error {
			return client.LoadSession(ctx, "native-session", nil)
		}},
		{name: "resume", run: func(ctx context.Context, client *Client) error {
			return client.ResumeSession(ctx, "native-session", "/workspace", nil)
		}},
		{name: "reset", run: func(ctx context.Context, client *Client) error {
			_, err := client.ResetSession(ctx, "/workspace", nil)
			return err
		}},
	}
	for _, operation := range operations {
		for _, turnID := range []string{"", "turn-workflow"} {
			caseName := "unbound"
			if turnID != "" {
				caseName = "workflow-turn"
			}
			t.Run(operation.name+"/"+caseName, func(t *testing.T) {
				c, captured := captureStreamRequest(t, okResponse(map[string]any{
					"success": true, "session_id": "native-session",
				}))
				ctx := context.Background()
				if turnID != "" {
					ctx = streams.WithWorkflowInvocationID(ctx, turnID)
				}
				if err := operation.run(ctx, c); err != nil {
					t.Fatalf("session request: %v", err)
				}
				var payload map[string]json.RawMessage
				if err := json.Unmarshal(captured().Payload, &payload); err != nil {
					t.Fatalf("decode session request: %v", err)
				}
				value, present := payload["workflow_invocation_id"]
				if turnID == "" {
					if present {
						t.Fatalf("unbound session request contains invocation ID: %s", value)
					}
					return
				}
				var got string
				if err := json.Unmarshal(value, &got); err != nil {
					t.Fatalf("decode invocation ID: %v", err)
				}
				if got != turnID {
					t.Fatalf("workflow invocation ID = %q, want %q", got, turnID)
				}
			})
		}
	}
}

func TestSessionOperationAuthenticationError(t *testing.T) {
	for _, operation := range []struct {
		name string
		run  func(*Client) error
	}{
		{name: "new", run: func(c *Client) error { _, err := c.NewSession(context.Background(), "/workspace", nil); return err }},
		{name: "load", run: func(c *Client) error { return c.LoadSession(context.Background(), "native-session", nil) }},
		{name: "resume", run: func(c *Client) error {
			return c.ResumeSession(context.Background(), "native-session", "/workspace", nil)
		}},
		{name: "reset", run: func(c *Client) error { _, err := c.ResetSession(context.Background(), "/workspace", nil); return err }},
	} {
		t.Run(operation.name, func(t *testing.T) {
			c, _ := captureStreamRequest(t, func(msg ws.Message) *ws.Message {
				resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "provider diagnostic token=private-token", map[string]interface{}{
					"session_failure": map[string]interface{}{
						"code": "authentication_required",
						"auth_methods": []interface{}{map[string]interface{}{
							"id": "cursor_login", "name": "Cursor CLI login", "meta": map[string]interface{}{"token": "never-retain-this"},
						}},
					},
				})
				return resp
			})
			err := operation.run(c)
			if err == nil {
				t.Fatal("session operation error = nil, want authentication failure")
			}
			var projected interface {
				SessionOperationFailure() types.SessionOperationFailure
			}
			if !errors.As(err, &projected) {
				t.Fatalf("error %T does not expose typed session authentication evidence: %v", err, err)
			}
			failure := projected.SessionOperationFailure()
			if failure.Code != types.SessionOperationFailureCodeAuthenticationRequired || len(failure.AuthMethods) != 1 {
				t.Fatalf("session failure = %#v", failure)
			}
			if failure.AuthMethods[0].ID != "cursor_login" || failure.AuthMethods[0].Meta != nil {
				t.Fatalf("auth methods = %#v", failure.AuthMethods)
			}
			var cause interface{ Unwrap() error }
			if !errors.As(err, &cause) || cause.Unwrap() == nil || !strings.Contains(cause.Unwrap().Error(), "private-token") {
				t.Fatalf("typed error did not preserve the original diagnostic through Unwrap: %v", err)
			}
		})
	}
}

func TestSessionOperationAuthenticationErrorRejectsUntrustedProjection(t *testing.T) {
	for _, tc := range []struct {
		name           string
		responseAction string
		projection     map[string]interface{}
	}{
		{
			name:           "different operation",
			responseAction: "agent.session.resume",
			projection:     map[string]interface{}{"code": "authentication_required"},
		},
		{
			name:           "unknown field",
			responseAction: "agent.session.new",
			projection:     map[string]interface{}{"code": "authentication_required", "provider_payload": map[string]interface{}{"token": "secret"}},
		},
		{
			name:           "unsupported cause",
			responseAction: "agent.session.new",
			projection:     map[string]interface{}{"code": "internal_error"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := captureStreamRequest(t, func(msg ws.Message) *ws.Message {
				resp, _ := ws.NewError(msg.ID, tc.responseAction, ws.ErrorCodeInternalError, "provider failure", map[string]interface{}{
					"session_failure": tc.projection,
				})
				return resp
			})
			_, err := c.NewSession(context.Background(), "/workspace", nil)
			if err == nil {
				t.Fatal("NewSession() error = nil, want response failure")
			}
			var projected interface {
				SessionOperationFailure() types.SessionOperationFailure
			}
			if errors.As(err, &projected) {
				t.Fatalf("untrusted projection produced typed authentication error: %#v", projected.SessionOperationFailure())
			}
		})
	}
}

// captureStreamRequest wires a stream client that records the first request the
// client sends, answers it with `response`, and returns both the client and a
// getter for the captured frame.
func captureStreamRequest(
	t *testing.T,
	response func(msg ws.Message) *ws.Message,
) (*Client, func() ws.Message) {
	t.Helper()

	var mu sync.Mutex
	var seen ws.Message

	c, ts := newTestClientWithStream(t, func(msg ws.Message) *ws.Message {
		mu.Lock()
		seen = msg
		mu.Unlock()
		return response(msg)
	})
	// Close the client before the server so the read loop unwinds against a
	// live connection rather than a torn-down listener.
	t.Cleanup(func() {
		c.Close()
		ts.Close()
	})

	return c, func() ws.Message {
		mu.Lock()
		defer mu.Unlock()
		return seen
	}
}

func okResponse(payload map[string]any) func(ws.Message) *ws.Message {
	return func(msg ws.Message) *ws.Message {
		resp, _ := ws.NewResponse(msg.ID, msg.Action, payload)
		return resp
	}
}

func TestResetSession_UsesResetActionAndReturnsNewSessionID(t *testing.T) {
	modelState := &streams.SessionModelState{
		CurrentModelID: "mock-fast",
		Models:         []streams.SessionModelInfo{{ModelID: "mock-fast"}, {ModelID: "mock-smart"}},
	}
	c, captured := captureStreamRequest(t, okResponse(map[string]any{
		"success": true, "session_id": "sess-reset-1", "model_state": modelState,
	}))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	mcpServers := []types.McpServer{{Name: "kandev", Command: "kandev-mcp"}}
	sessionID, err := c.ResetSession(ctx, "/workspace/task-1", mcpServers)
	if err != nil {
		t.Fatalf("ResetSession: %v", err)
	}
	if sessionID != "sess-reset-1" {
		t.Errorf("session ID = %q, want sess-reset-1", sessionID)
	}
	state := c.GetLastSessionModelState()
	if state == nil || state.CurrentModelID != "mock-fast" || len(state.Models) != 2 {
		t.Fatalf("model state = %+v, want the synchronous reset catalog", state)
	}

	sent := captured()
	// Reset must NOT reuse agent.session.new — that restarts the subprocess
	// instead of resetting context on the live connection.
	if sent.Action != "agent.session.reset" {
		t.Errorf("action = %q, want agent.session.reset", sent.Action)
	}

	var payload struct {
		Cwd        string            `json:"cwd"`
		McpServers []types.McpServer `json:"mcp_servers"`
	}
	if err := json.Unmarshal(sent.Payload, &payload); err != nil {
		t.Fatalf("decode sent payload: %v", err)
	}
	if payload.Cwd != "/workspace/task-1" {
		t.Errorf("cwd = %q, want /workspace/task-1", payload.Cwd)
	}
	if len(payload.McpServers) != 1 || payload.McpServers[0].Name != "kandev" {
		t.Errorf("mcp_servers = %+v, want the kandev server forwarded", payload.McpServers)
	}
}

func TestProjectWorkspaceDirectoriesAreForwardedForNewAndLoadedSessions(t *testing.T) {
	directories := []string{"/projects/123/context", "/repos/api"}
	tests := []struct {
		name   string
		action string
		call   func(*Client) error
	}{
		{
			name:   "new",
			action: "agent.session.new",
			call: func(client *Client) error {
				_, err := client.NewSessionWithAdditionalDirectories(context.Background(), "/repo", nil, directories)
				return err
			},
		},
		{
			name:   "load",
			action: "agent.session.load",
			call: func(client *Client) error {
				return client.LoadSessionWithAdditionalDirectories(context.Background(), "session-1", nil, directories)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, captured := captureStreamRequest(t, okResponse(map[string]any{"success": true, "session_id": "session-1"}))
			if err := tt.call(client); err != nil {
				t.Fatalf("session request: %v", err)
			}
			sent := captured()
			if sent.Action != tt.action {
				t.Fatalf("action = %q, want %q", sent.Action, tt.action)
			}
			var payload struct {
				AdditionalDirectories []string `json:"additional_directories"`
			}
			if err := json.Unmarshal(sent.Payload, &payload); err != nil {
				t.Fatalf("decode request payload: %v", err)
			}
			if !reflect.DeepEqual(payload.AdditionalDirectories, directories) {
				t.Fatalf("additional_directories = %v, want %v", payload.AdditionalDirectories, directories)
			}
		})
	}
}

func TestLoadSessionWithPolicyAndAdditionalDirectoriesForwardsBoth(t *testing.T) {
	directories := []string{"/projects/123/context", "/repos/api"}
	client, captured := captureStreamRequest(t, okResponse(map[string]any{"success": true, "session_id": "session-1"}))
	if err := client.LoadSessionWithPolicyAndAdditionalDirectories(
		context.Background(), "session-1", nil,
		streams.SessionSettingsPolicyProviderRestored, directories,
	); err != nil {
		t.Fatalf("LoadSessionWithPolicyAndAdditionalDirectories: %v", err)
	}

	sent := captured()
	var payload struct {
		AdditionalDirectories []string                      `json:"additional_directories"`
		SessionSettingsPolicy streams.SessionSettingsPolicy `json:"session_settings_policy"`
	}
	if err := json.Unmarshal(sent.Payload, &payload); err != nil {
		t.Fatalf("decode request payload: %v", err)
	}
	if !reflect.DeepEqual(payload.AdditionalDirectories, directories) {
		t.Fatalf("additional_directories = %v, want %v", payload.AdditionalDirectories, directories)
	}
	if payload.SessionSettingsPolicy != streams.SessionSettingsPolicyProviderRestored {
		t.Fatalf("session_settings_policy = %q, want provider_restored", payload.SessionSettingsPolicy)
	}
}

func TestResetSession_FailureModes(t *testing.T) {
	t.Run("stream error frame", func(t *testing.T) {
		c, _ := captureStreamRequest(t, func(msg ws.Message) *ws.Message {
			resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "reset unsupported", nil)
			return resp
		})
		_, err := c.ResetSession(context.Background(), "/w", nil)
		if err == nil || !strings.Contains(err.Error(), "agent.session.reset failed: reset unsupported") {
			t.Fatalf("error = %v, want the labelled reset failure", err)
		}
	})

	t.Run("unsuccessful payload", func(t *testing.T) {
		c, _ := captureStreamRequest(t, okResponse(map[string]any{
			"success": false, "error": "no active session",
		}))
		_, err := c.ResetSession(context.Background(), "/w", nil)
		if err == nil || !strings.Contains(err.Error(), "agent.session.reset failed: no active session") {
			t.Fatalf("error = %v, want the labelled reset failure", err)
		}
	})
}

func TestResetSession_ContextCancellationRemovesPendingRequestBeforeLateResponse(t *testing.T) {
	received := make(chan ws.Message)
	releaseResponse := make(chan struct{})
	c, ts := newTestClientWithStream(t, func(msg ws.Message) *ws.Message {
		received <- msg
		<-releaseResponse
		resp, _ := ws.NewResponse(msg.ID, msg.Action, map[string]any{
			"success": true, "session_id": "late-session",
		})
		return resp
	})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseResponse) }) }
	t.Cleanup(func() {
		release()
		c.Close()
		ts.Close()
	})

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, err := c.ResetSession(ctx, "/workspace", nil)
		result <- err
	}()

	select {
	case msg := <-received:
		if msg.Action != "agent.session.reset" {
			t.Fatalf("request action = %q, want agent.session.reset", msg.Action)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for reset request")
	}

	select {
	case err := <-result:
		if err == nil || !strings.Contains(err.Error(), "context deadline exceeded") {
			t.Fatalf("ResetSession error = %v, want context deadline exceeded", err)
		}
	case <-time.After(time.Second):
		t.Fatal("ResetSession did not stop waiting after context cancellation")
	}

	c.pendingMu.Lock()
	pendingRequests := len(c.pendingRequests)
	pendingConnections := len(c.pendingRequestConns)
	c.pendingMu.Unlock()
	if pendingRequests != 0 || pendingConnections != 0 {
		t.Fatalf("pending reset request state = %d requests, %d connections, want both zero", pendingRequests, pendingConnections)
	}

	release()
}

// SetMode / SetModel / SetConfigOption / Authenticate share one shape: send a
// typed payload, treat an error frame as a failure, ignore the response body.
func TestAgentSessionSetters_SendExpectedActionAndPayload(t *testing.T) {
	tests := []struct {
		name        string
		call        func(c *Client) error
		wantAction  string
		wantPayload map[string]any
	}{
		{
			name:        "set mode",
			call:        func(c *Client) error { _, err := c.SetMode(context.Background(), "sess-1", "plan"); return err },
			wantAction:  "agent.session.set_mode",
			wantPayload: map[string]any{"session_id": "sess-1", "mode_id": "plan"},
		},
		{
			name:        "set model",
			call:        func(c *Client) error { return c.SetModel(context.Background(), "claude-opus-5") },
			wantAction:  "agent.session.set_model",
			wantPayload: map[string]any{"model_id": "claude-opus-5"},
		},
		{
			name:        "set config option",
			call:        func(c *Client) error { return c.SetConfigOption(context.Background(), "thinking", "high") },
			wantAction:  "agent.session.set_config_option",
			wantPayload: map[string]any{"config_id": "thinking", "value": "high"},
		},
		{
			name:        "authenticate",
			call:        func(c *Client) error { return c.Authenticate(context.Background(), "oauth") },
			wantAction:  "agent.session.authenticate",
			wantPayload: map[string]any{"method_id": "oauth"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c, captured := captureStreamRequest(t, okResponse(map[string]any{"success": true}))

			if err := tc.call(c); err != nil {
				t.Fatalf("call: %v", err)
			}

			sent := captured()
			if sent.Action != tc.wantAction {
				t.Errorf("action = %q, want %q", sent.Action, tc.wantAction)
			}
			if sent.Type != ws.MessageTypeRequest {
				t.Errorf("type = %q, want request", sent.Type)
			}

			var payload map[string]any
			if err := json.Unmarshal(sent.Payload, &payload); err != nil {
				t.Fatalf("decode sent payload: %v", err)
			}
			if len(payload) != len(tc.wantPayload) {
				t.Errorf("payload = %v, want exactly %v", payload, tc.wantPayload)
			}
			for key, want := range tc.wantPayload {
				if payload[key] != want {
					t.Errorf("payload[%q] = %v, want %v", key, payload[key], want)
				}
			}
		})
	}
}

func TestAgentSessionConfigurationSettersReturnCorrelatedResult(t *testing.T) {
	tests := []struct {
		name     string
		response map[string]any
		call     func(*Client) (streams.ConfigurationResult, error)
		want     streams.ConfigurationResult
	}{
		{
			name:     "model clamp",
			response: map[string]any{"requested": "model-requested", "effective": "model-effective", "confirmed": true},
			call: func(c *Client) (streams.ConfigurationResult, error) {
				return c.SetModelWithResult(context.Background(), "model-requested")
			},
			want: streams.ConfigurationResult{Requested: "model-requested", Effective: "model-effective", Confirmed: true},
		},
		{
			name: "config option clamp",
			response: map[string]any{
				"config_id": "reasoning_effort", "requested": "high", "effective": "medium", "confirmed": true,
			},
			call: func(c *Client) (streams.ConfigurationResult, error) {
				return c.SetConfigOptionWithResult(context.Background(), "reasoning_effort", "high")
			},
			want: streams.ConfigurationResult{
				ConfigID: "reasoning_effort", Requested: "high", Effective: "medium", Confirmed: true,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := captureStreamRequest(t, okResponse(tc.response))
			got, err := tc.call(c)
			if err != nil {
				t.Fatalf("setter: %v", err)
			}
			if got != tc.want {
				t.Fatalf("configuration result = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestSetModelWithResultRemembersConfirmedState(t *testing.T) {
	state := &streams.SessionModelState{
		SessionID: "sess-1", CurrentModelID: "model-effective", SessionSettingsGeneration: 2,
		Models: []streams.SessionModelInfo{{ModelID: "model-effective"}},
	}
	c, _ := captureStreamRequest(t, okResponse(map[string]any{
		"requested": "model-requested", "effective": "model-effective", "confirmed": true,
		"model_state": state,
	}))
	c.setLastSessionModelState(&streams.SessionModelState{
		SessionID: "sess-1", CurrentModelID: "model-default", SessionSettingsGeneration: 1,
	})

	if _, err := c.SetModelWithResult(context.Background(), "model-requested"); err != nil {
		t.Fatalf("SetModelWithResult: %v", err)
	}
	got := c.GetLastSessionModelState()
	if got == nil || got.SessionID != state.SessionID || got.CurrentModelID != state.CurrentModelID ||
		got.SessionSettingsGeneration != state.SessionSettingsGeneration {
		t.Fatalf("last model state = %+v, want confirmed reply state %+v", got, state)
	}
}

func TestAgentSessionConfigOptionResultIsRequestedOnlyForPickerPath(t *testing.T) {
	tests := []struct {
		name       string
		call       func(*Client) error
		wantResult bool
		wantPolicy streams.SessionSettingsPolicy
	}{
		{
			name: "legacy setter keeps strict error response",
			call: func(c *Client) error {
				return c.SetConfigOption(context.Background(), "codex_mode", "plan")
			},
		},
		{
			name: "provider-restored error-only setter keeps strict error response",
			call: func(c *Client) error {
				return c.SetConfigOptionWithPolicy(context.Background(), "codex_mode", "plan", streams.SessionSettingsPolicyProviderRestored)
			},
			wantPolicy: streams.SessionSettingsPolicyProviderRestored,
		},
		{
			name: "picker result setter receives unconfirmed evidence",
			call: func(c *Client) error {
				result, err := c.SetConfigOptionWithResult(context.Background(), "codex_mode", "plan")
				if err != nil {
					return err
				}
				if result != (streams.ConfigurationResult{ConfigID: "codex_mode", Requested: "plan"}) {
					return errors.New("picker result did not preserve unconfirmed mode evidence")
				}
				return nil
			},
			wantResult: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, captured := captureStreamRequest(t, func(msg ws.Message) *ws.Message {
				var payload struct {
					IncludeConfigurationResult bool                          `json:"include_configuration_result"`
					SessionSettingsPolicy      streams.SessionSettingsPolicy `json:"session_settings_policy"`
				}
				if err := json.Unmarshal(msg.Payload, &payload); err != nil {
					t.Fatalf("decode request payload: %v", err)
				}
				if payload.IncludeConfigurationResult {
					return okResponse(map[string]any{"config_id": "codex_mode", "requested": "plan"})(msg)
				}
				resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "requested mode was not confirmed by the agent", nil)
				return resp
			})

			err := tt.call(c)
			if tt.wantResult && err != nil {
				t.Fatalf("picker result setter: %v", err)
			}
			if !tt.wantResult && (err == nil || !strings.Contains(err.Error(), "requested mode was not confirmed")) {
				t.Fatalf("legacy setter error = %v, want strict mode confirmation error", err)
			}
			var payload struct {
				IncludeConfigurationResult bool                          `json:"include_configuration_result"`
				SessionSettingsPolicy      streams.SessionSettingsPolicy `json:"session_settings_policy"`
			}
			if err := json.Unmarshal(captured().Payload, &payload); err != nil {
				t.Fatalf("decode captured request: %v", err)
			}
			if payload.IncludeConfigurationResult != tt.wantResult {
				t.Fatalf("include_configuration_result = %t, want %t", payload.IncludeConfigurationResult, tt.wantResult)
			}
			if payload.SessionSettingsPolicy != tt.wantPolicy {
				t.Fatalf("session_settings_policy = %q, want %q", payload.SessionSettingsPolicy, tt.wantPolicy)
			}
		})
	}
}

func TestAgentSessionConfigOptionErrorDistinguishesRejectionFromUncertainty(t *testing.T) {
	for _, tc := range []struct {
		name       string
		code       string
		wantPrefix string
	}{
		{name: "explicit rejection", code: ws.ErrorCodeValidation, wantPrefix: "set config option failed:"},
		{name: "ambiguous provider failure", code: ws.ErrorCodeInternalError, wantPrefix: "set config option outcome uncertain:"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := captureStreamRequest(t, func(msg ws.Message) *ws.Message {
				resp, _ := ws.NewError(msg.ID, msg.Action, tc.code, "provider response", nil)
				return resp
			})
			_, err := c.SetConfigOptionWithResult(context.Background(), "reasoning_effort", "high")
			if err == nil || !strings.HasPrefix(err.Error(), tc.wantPrefix) {
				t.Fatalf("set config option error = %v, want prefix %q", err, tc.wantPrefix)
			}
		})
	}
}

func TestAgentSessionSetters_SurfaceStreamErrorFrames(t *testing.T) {
	tests := []struct {
		name    string
		call    func(c *Client) error
		wantErr string
	}{
		{
			name:    "set mode",
			call:    func(c *Client) error { _, err := c.SetMode(context.Background(), "sess-1", "plan"); return err },
			wantErr: "set mode failed: mode not supported",
		},
		{
			name:    "set model",
			call:    func(c *Client) error { return c.SetModel(context.Background(), "m") },
			wantErr: "set model failed: mode not supported",
		},
		{
			name:    "set config option",
			call:    func(c *Client) error { return c.SetConfigOption(context.Background(), "c", "v") },
			wantErr: "set config option outcome uncertain: mode not supported",
		},
		{
			name:    "authenticate",
			call:    func(c *Client) error { return c.Authenticate(context.Background(), "oauth") },
			wantErr: "authenticate failed: mode not supported",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := captureStreamRequest(t, func(msg ws.Message) *ws.Message {
				resp, _ := ws.NewError(msg.ID, msg.Action,
					ws.ErrorCodeBadRequest, "mode not supported", nil)
				return resp
			})

			err := tc.call(c)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

// The setters deliberately ignore the response payload — only an error frame
// is a failure. An unsuccessful-looking body must not be turned into an error.
func TestAgentSessionSetters_IgnoreResponsePayload(t *testing.T) {
	c, _ := captureStreamRequest(t, okResponse(map[string]any{
		"success": false, "error": "ignored",
	}))

	if _, err := c.SetMode(context.Background(), "sess-1", "plan"); err != nil {
		t.Errorf("SetMode = %v, want nil — only error frames are failures here", err)
	}
}

func TestAgentSessionSetters_FailWhenStreamIsNotConnected(t *testing.T) {
	c := &Client{
		baseURL:         "http://localhost:0",
		logger:          newTestLogger(),
		pendingRequests: make(map[string]chan *ws.Message),
	}

	calls := map[string]func() error{
		"SetMode":         func() error { _, err := c.SetMode(context.Background(), "s", "m"); return err },
		"SetModel":        func() error { return c.SetModel(context.Background(), "m") },
		"SetConfigOption": func() error { return c.SetConfigOption(context.Background(), "c", "v") },
		"Authenticate":    func() error { return c.Authenticate(context.Background(), "oauth") },
		"ResetSession": func() error {
			_, err := c.ResetSession(context.Background(), "/w", nil)
			return err
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			err := call()
			if err == nil || !strings.Contains(err.Error(), "agent stream not connected") {
				t.Fatalf("error = %v, want the not-connected sentinel", err)
			}
		})
	}
}

func TestExtractMCPRequestCorrelation(t *testing.T) {
	tests := []struct {
		name          string
		payload       string
		wantSession   string
		wantPendingID string
	}{
		{
			name:          "both fields",
			payload:       `{"session_id":"sess-1","pending_id":"pend-1"}`,
			wantSession:   "sess-1",
			wantPendingID: "pend-1",
		},
		{"session only", `{"session_id":"sess-1"}`, "sess-1", ""},
		{"pending only", `{"pending_id":"pend-1"}`, "", "pend-1"},
		{"empty payload", ``, "", ""},
		{"empty object", `{}`, "", ""},
		{"malformed JSON", `{"session_id":`, "", ""},
		{"non-object JSON", `["a"]`, "", ""},
		// Wrong types must not panic on the type assertion.
		{"wrong field types", `{"session_id":42,"pending_id":true}`, "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			session, pending := extractMCPRequestCorrelation(json.RawMessage(tc.payload))
			if session != tc.wantSession {
				t.Errorf("sessionID = %q, want %q", session, tc.wantSession)
			}
			if pending != tc.wantPendingID {
				t.Errorf("pendingID = %q, want %q", pending, tc.wantPendingID)
			}
		})
	}
}

// stubMCPHandler returns a fixed response/error pair for every dispatch.
type stubMCPHandler struct {
	resp *ws.Message
	err  error

	mu   sync.Mutex
	sawe []string
}

func (h *stubMCPHandler) Dispatch(_ context.Context, msg *ws.Message) (*ws.Message, error) {
	h.mu.Lock()
	h.sawe = append(h.sawe, msg.Action)
	h.mu.Unlock()
	return h.resp, h.err
}

func (h *stubMCPHandler) actions() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.sawe...)
}

func TestDispatchMCPRequest_WritesTheHandlerResponseBack(t *testing.T) {
	resp, err := ws.NewResponse("req-1", "mcp.tools.call", map[string]any{"ok": true})
	if err != nil {
		t.Fatalf("build response: %v", err)
	}
	handler := &stubMCPHandler{resp: resp}

	var written [][]byte
	writeMessage := func(data []byte) error {
		written = append(written, data)
		return nil
	}

	c := &Client{logger: newTestLogger()}
	msg := ws.Message{
		ID:      "req-1",
		Type:    ws.MessageTypeRequest,
		Action:  "mcp.tools.call",
		Payload: json.RawMessage(`{"session_id":"sess-1","pending_id":"pend-1"}`),
	}
	c.dispatchMCPRequest(context.Background(), msg, handler, writeMessage)

	if actions := handler.actions(); len(actions) != 1 || actions[0] != "mcp.tools.call" {
		t.Errorf("handler saw %v, want one mcp.tools.call dispatch", actions)
	}
	if len(written) != 1 {
		t.Fatalf("wrote %d frames, want 1", len(written))
	}

	var sent ws.Message
	if err := json.Unmarshal(written[0], &sent); err != nil {
		t.Fatalf("decode written frame: %v", err)
	}
	if sent.ID != "req-1" || sent.Action != "mcp.tools.call" {
		t.Errorf("written frame = %+v, want the request's id and action echoed", sent)
	}
	if sent.Type != ws.MessageTypeResponse {
		t.Errorf("written type = %q, want response", sent.Type)
	}
}

// A handler error must still produce a frame — agentctl's MCP caller is blocked
// waiting on a correlated reply, so swallowing the error would hang the agent.
func TestDispatchMCPRequest_WritesAnErrorFrameOnHandlerFailure(t *testing.T) {
	handler := &stubMCPHandler{err: errUnauthorizedStub{}}

	var written [][]byte
	c := &Client{logger: newTestLogger()}
	c.dispatchMCPRequest(context.Background(),
		ws.Message{ID: "req-2", Type: ws.MessageTypeRequest, Action: "mcp.tools.call"},
		handler,
		func(data []byte) error { written = append(written, data); return nil })

	if len(written) != 1 {
		t.Fatalf("wrote %d frames, want 1 error frame", len(written))
	}
	var sent ws.Message
	if err := json.Unmarshal(written[0], &sent); err != nil {
		t.Fatalf("decode written frame: %v", err)
	}
	if sent.Type != ws.MessageTypeError {
		t.Errorf("type = %q, want error", sent.Type)
	}
	if sent.ID != "req-2" {
		t.Errorf("id = %q, want req-2 so the agent can correlate the failure", sent.ID)
	}
	var payload ws.ErrorPayload
	if err := json.Unmarshal(sent.Payload, &payload); err != nil {
		t.Fatalf("decode error payload: %v", err)
	}
	if payload.Code != ws.ErrorCodeInternalError {
		t.Errorf("code = %q, want %q", payload.Code, ws.ErrorCodeInternalError)
	}
	if payload.Message != "not authorized" {
		t.Errorf("message = %q, want the handler error text", payload.Message)
	}
}

type errUnauthorizedStub struct{}

func (errUnauthorizedStub) Error() string { return "not authorized" }

// @covers AC-AGENTS-MCP-BRIDGE-RELIABILITY-001.4
func TestDispatchMCPRequest_WritesAnErrorFrameForANilResponse(t *testing.T) {
	handler := &stubMCPHandler{}

	var written [][]byte
	c := &Client{logger: newTestLogger()}
	c.dispatchMCPRequest(context.Background(),
		ws.Message{ID: "req-3", Type: ws.MessageTypeRequest, Action: "mcp.notify"},
		handler,
		func(data []byte) error { written = append(written, data); return nil })

	if len(written) != 1 {
		t.Fatalf("wrote %d frames, want 1 error frame", len(written))
	}
	var sent ws.Message
	if err := json.Unmarshal(written[0], &sent); err != nil {
		t.Fatalf("decode written frame: %v", err)
	}
	if sent.Type != ws.MessageTypeError || sent.ID != "req-3" {
		t.Errorf("written frame = %+v, want a correlated error", sent)
	}
}

// A write failure is logged and swallowed — the read loop must keep running.
func TestDispatchMCPRequest_SurvivesAWriteFailure(t *testing.T) {
	resp, _ := ws.NewResponse("req-4", "mcp.tools.call", map[string]any{"ok": true})
	handler := &stubMCPHandler{resp: resp}

	c := &Client{logger: newTestLogger()}
	c.dispatchMCPRequest(context.Background(),
		ws.Message{ID: "req-4", Type: ws.MessageTypeRequest, Action: "mcp.tools.call"},
		handler,
		func([]byte) error { return errUnauthorizedStub{} })
}
