package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/acp-go-sdk"
	"github.com/gorilla/websocket"
	"github.com/kandev/kandev/internal/agent/agents"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
	p "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/kandev/kandev/pkg/agent"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
)

func newSessionTestLogger() *logger.Logger {
	log, _ := logger.NewLogger(logger.LoggingConfig{
		Level:  "error",
		Format: "json",
	})
	return log
}

// newTestStopCh returns a stopCh shared with t.Cleanup so any background
// StreamManager retry loop that races past the test body's return drains
// cleanly. Closing on cleanup is what lets goleak.VerifyTestMain stay green
// for tests that exercise connectWorkspaceStream's backoff.
func newTestStopCh(t *testing.T) chan struct{} {
	t.Helper()
	stopCh := make(chan struct{})
	t.Cleanup(func() { closeStopChOnce(stopCh) })
	return stopCh
}

// mockAgentServer creates a test WebSocket server simulating agentctl.
// It responds to agent stream requests and tracks which actions were called and in what order.
type mockAgentServer struct {
	server                  *httptest.Server
	mu                      sync.Mutex
	actionLog               []string // ordered log of actions received
	sessionDirectoryGrants  []sessionDirectoryGrant
	httpActionLog           []string
	configuredAgents        []mockAgentConfigureRequest
	rejectStreamAttempts    int
	agentStatus             string
	stopAgentProcessFails   bool
	stopAgentProcessRunning bool
	stopAgentProcessStarted chan struct{}
	stopAgentProcessGate    chan struct{}
	statusCalls             int
	statusGate              chan struct{}
	instanceID              string
	taskSessionID           string
	nativeSessionID         string
	deliveryStatus          *agentctl.DeliveryStatus
	processGeneration       uint64
	upgrader                websocket.Upgrader
	handler                 func(msg ws.Message) *ws.Message
	afterResponse           func(msg ws.Message)
	eventsAfterResponse     func(msg ws.Message) []agentctl.AgentEvent
	wsConnected             chan struct{} // closed when WS stream connects
	materialized            []materializedUpload
	failMaterialize         bool
	materializedName        string
	promptAttachments       [][]v1.MessageAttachment
	builtinBinding          *p.Context
	builtinRequests         []string
}

type mockAgentConfigureRequest struct {
	Command   string            `json:"command"`
	AgentArgs []string          `json:"agent_args"`
	Env       map[string]string `json:"env"`
}

type sessionDirectoryGrant struct {
	action      string
	directories []string
}

// materializedUpload records one /api/v1/attachments/materialize request so a
// test can assert that the bytes reached agentctl before the prompt dispatched.
type materializedUpload struct {
	sessionID    string
	attachmentID string
	name         string
	body         string
}

func newMockAgentServer(t *testing.T) *mockAgentServer {
	t.Helper()
	m := &mockAgentServer{
		wsConnected: make(chan struct{}),
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/api/v1/stop", func(w http.ResponseWriter, _ *http.Request) {
		m.mu.Lock()
		m.httpActionLog = append(m.httpActionLog, "stop")
		m.agentStatus = "stopped"
		m.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"success":true}`)
	})
	mux.HandleFunc("/api/v1/agent/stop", func(w http.ResponseWriter, _ *http.Request) {
		m.mu.Lock()
		m.httpActionLog = append(m.httpActionLog, "agent-stop")
		fail := m.stopAgentProcessFails
		neverExits := m.stopAgentProcessRunning
		started := m.stopAgentProcessStarted
		gate := m.stopAgentProcessGate
		if !fail && !neverExits {
			m.agentStatus = "stopped"
		}
		m.mu.Unlock()
		if started != nil {
			close(started)
		}
		if gate != nil {
			<-gate
		}
		w.Header().Set("Content-Type", "application/json")
		if fail {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = fmt.Fprint(w, `{"success":false,"error":"agent stop denied"}`)
			return
		}
		_, _ = fmt.Fprint(w, `{"success":true}`)
	})
	mux.HandleFunc("/api/v1/agent/configure", func(w http.ResponseWriter, r *http.Request) {
		var configured mockAgentConfigureRequest
		_ = json.NewDecoder(r.Body).Decode(&configured)
		m.mu.Lock()
		m.httpActionLog = append(m.httpActionLog, "configure")
		configured.AgentArgs = append([]string(nil), configured.AgentArgs...)
		if configured.Env != nil {
			env := make(map[string]string, len(configured.Env))
			for key, value := range configured.Env {
				env[key] = value
			}
			configured.Env = env
		}
		m.configuredAgents = append(m.configuredAgents, configured)
		m.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"success":true}`)
	})
	mux.HandleFunc("/api/v1/start", func(w http.ResponseWriter, _ *http.Request) {
		m.mu.Lock()
		m.httpActionLog = append(m.httpActionLog, "start")
		generation := m.processGeneration
		m.agentStatus = "running"
		m.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"success":true,"command":"cursor-agent acp","process_generation":%d}`, generation)
	})
	mux.HandleFunc("/api/v1/status", func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		m.statusCalls++
		status := m.agentStatus
		gate := m.statusGate
		m.mu.Unlock()
		if gate != nil {
			select {
			case <-gate:
			case <-r.Context().Done():
				return
			}
		}
		if status == "" {
			status = "running"
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"agent_status":%q}`, status)
	})
	mux.HandleFunc("/api/v1/agent/session", func(w http.ResponseWriter, _ *http.Request) {
		m.mu.Lock()
		status := m.agentStatus
		if status == "" {
			status = "running"
		}
		identity := map[string]any{
			"instance_id":        m.instanceID,
			"session_id":         m.taskSessionID,
			"native_session_id":  m.nativeSessionID,
			"agent_status":       status,
			"incarnation_id":     "",
			"harness_generation": uint64(0),
		}
		if m.deliveryStatus != nil {
			identity["incarnation_id"] = m.deliveryStatus.IncarnationID
			identity["harness_generation"] = m.deliveryStatus.HarnessGeneration
		}
		m.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(identity)
	})
	mux.HandleFunc("/api/v1/agent/delivery", func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		status := m.deliveryStatus
		m.mu.Unlock()
		if status == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(status)
	})
	mux.HandleFunc("/api/v1/mcp/builtin-binding", func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		binding := m.builtinBinding
		m.builtinRequests = append(m.builtinRequests, r.Method)
		m.mu.Unlock()
		if binding == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(binding)
	})

	// Agent stream WebSocket endpoint
	mux.HandleFunc("/api/v1/agent/stream", func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		if m.rejectStreamAttempts > 0 {
			m.rejectStreamAttempts--
			m.mu.Unlock()
			http.Error(w, "stream temporarily unavailable", http.StatusServiceUnavailable)
			return
		}
		m.mu.Unlock()

		conn, err := m.upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()

		// Signal that WS is connected
		select {
		case <-m.wsConnected:
		default:
			close(m.wsConnected)
		}

		for {
			_, message, err := conn.ReadMessage()
			if err != nil {
				return
			}

			var msg ws.Message
			if err := json.Unmarshal(message, &msg); err != nil {
				continue
			}

			if msg.Type != ws.MessageTypeRequest {
				continue
			}

			m.mu.Lock()
			m.actionLog = append(m.actionLog, msg.Action)
			if msg.Action == "agent.session.new" || msg.Action == "agent.session.load" {
				var payload struct {
					AdditionalDirectories []string `json:"additional_directories"`
				}
				if err := json.Unmarshal(msg.Payload, &payload); err == nil {
					m.sessionDirectoryGrants = append(m.sessionDirectoryGrants, sessionDirectoryGrant{
						action: msg.Action, directories: append([]string(nil), payload.AdditionalDirectories...),
					})
				}
			}
			m.mu.Unlock()

			resp := m.buildResponse(msg)
			if resp == nil {
				continue
			}
			data, _ := json.Marshal(resp)
			if err := conn.WriteMessage(websocket.TextMessage, data); err != nil {
				return
			}
			if m.afterResponse != nil {
				m.afterResponse(msg)
			}
			if m.eventsAfterResponse != nil {
				for _, event := range m.eventsAfterResponse(msg) {
					if err := conn.WriteJSON(event); err != nil {
						return
					}
				}
			}
		}
	})

	// Workspace stream WebSocket endpoint (required by ConnectAll)
	mux.HandleFunc("/api/v1/workspace/stream", func(w http.ResponseWriter, r *http.Request) {
		conn, err := m.upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()

		// Send connected message
		connMsg := map[string]string{"type": "connected"}
		data, _ := json.Marshal(connMsg)
		_ = conn.WriteMessage(websocket.TextMessage, data)

		// Keep alive
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	})

	// Attachment materialization endpoint. The lifecycle manager streams claimed
	// descriptors here before it dispatches a prompt, so recording each upload is
	// what lets a steer test prove materialization happened first.
	mux.HandleFunc("/api/v1/attachments/materialize", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			http.Error(w, "bad multipart", http.StatusBadRequest)
			return
		}
		m.mu.Lock()
		fail := m.failMaterialize
		m.mu.Unlock()
		if fail {
			http.Error(w, "materialization unavailable", http.StatusInternalServerError)
			return
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			http.Error(w, "file is required", http.StatusBadRequest)
			return
		}
		defer func() { _ = file.Close() }()
		body, err := io.ReadAll(file)
		if err != nil {
			http.Error(w, "unreadable file", http.StatusBadRequest)
			return
		}
		name := r.FormValue("name")
		m.mu.Lock()
		if m.materializedName != "" {
			name = m.materializedName
		}
		m.materialized = append(m.materialized, materializedUpload{
			sessionID:    r.FormValue("session_id"),
			attachmentID: r.FormValue("attachment_id"),
			name:         name,
			body:         string(body),
		})
		m.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"name":%q,"size_bytes":%d}`, name, len(body))
	})

	m.server = httptest.NewServer(mux)
	return m
}

// materializedUploads returns a copy of the recorded materialization requests.
func (m *mockAgentServer) materializedUploads() []materializedUpload {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]materializedUpload(nil), m.materialized...)
}

// setFailMaterialize makes the materialization endpoint reject every upload.
func (m *mockAgentServer) promptAttachmentSets() [][]v1.MessageAttachment {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([][]v1.MessageAttachment(nil), m.promptAttachments...)
}

func (m *mockAgentServer) setFailMaterialize(fail bool) {
	m.mu.Lock()
	m.failMaterialize = fail
	m.mu.Unlock()
}

// buildResponse returns the handler or default response for a request message.
func (m *mockAgentServer) buildResponse(msg ws.Message) *ws.Message {
	if m.handler != nil {
		return m.handler(msg)
	}
	return m.defaultHandler(msg)
}

func (m *mockAgentServer) rejectNextStreamAttempts(count int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rejectStreamAttempts = count
}

func (m *mockAgentServer) defaultHandler(msg ws.Message) *ws.Message {
	switch msg.Action {
	case "agent.initialize":
		resp, _ := ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{
			"success": true,
			"agent_info": map[string]string{
				"name":    "test-agent",
				"version": "1.0.0",
			},
		})
		return resp
	case "agent.session.new":
		resp, _ := ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{
			"success":    true,
			"session_id": "test-session-123",
		})
		return resp
	case "agent.session.load":
		resp, _ := ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{
			"success":    true,
			"session_id": "loaded-session",
		})
		return resp
	case "agent.prompt":
		var request struct {
			Attachments []v1.MessageAttachment `json:"attachments,omitempty"`
		}
		_ = msg.ParsePayload(&request)
		m.mu.Lock()
		m.promptAttachments = append(m.promptAttachments, request.Attachments)
		m.mu.Unlock()
		resp, _ := ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{
			"success": true,
		})
		return resp
	case "agent.session.set_mode":
		var request struct {
			ModeID string `json:"mode_id"`
		}
		_ = msg.ParsePayload(&request)
		resp, _ := ws.NewResponse(msg.ID, msg.Action, agentctl.ModeResult{
			Requested: request.ModeID,
			Effective: request.ModeID,
			Confirmed: request.ModeID != "",
		})
		return resp
	case "agent.session.set_model", "agent.session.set_config_option":
		resp, _ := ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{
			"success": true,
		})
		return resp
	default:
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeUnknownAction, "unknown action", nil)
		return resp
	}
}

func (m *mockAgentServer) getActionLog() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := make([]string, len(m.actionLog))
	copy(result, m.actionLog)
	return result
}

func (m *mockAgentServer) getSessionDirectoryGrants() []sessionDirectoryGrant {
	m.mu.Lock()
	defer m.mu.Unlock()
	grants := make([]sessionDirectoryGrant, len(m.sessionDirectoryGrants))
	for i, grant := range m.sessionDirectoryGrants {
		grants[i] = sessionDirectoryGrant{
			action: grant.action, directories: append([]string(nil), grant.directories...),
		}
	}
	return grants
}

func (m *mockAgentServer) getHTTPActionLog() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.httpActionLog...)
}

func (m *mockAgentServer) getConfiguredAgents() []mockAgentConfigureRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	configured := make([]mockAgentConfigureRequest, len(m.configuredAgents))
	for index, request := range m.configuredAgents {
		configured[index] = mockAgentConfigureRequest{
			Command:   request.Command,
			AgentArgs: append([]string(nil), request.AgentArgs...),
		}
		if request.Env != nil {
			env := make(map[string]string, len(request.Env))
			for key, value := range request.Env {
				env[key] = value
			}
			configured[index].Env = env
		}
	}
	return configured
}

func (m *mockAgentServer) Close() {
	m.server.Close()
}

// createTestClient creates an agentctl.Client pointed at the mock server.
func createTestClient(t *testing.T, serverURL string) *agentctl.Client {
	t.Helper()
	// Parse the test server URL (http://127.0.0.1:PORT)
	url := strings.TrimPrefix(serverURL, "http://")
	parts := strings.Split(url, ":")
	host := parts[0]
	var port int
	_, _ = fmt.Sscanf(parts[1], "%d", &port)

	log := newSessionTestLogger()
	return agentctl.NewClient(host, port, log)
}

// --- Tests ---

// TestInitializeAndPromptWithLayers_UnadvertisedModelFailsBeforeInference
// documents the strict launch contract for both the profile model and a
// persisted runtime override.
func TestInitializeAndPromptWithLayers_UnadvertisedModelFailsBeforeInference(t *testing.T) {
	for _, tc := range []struct {
		name         string
		profileModel string
		runtimeModel string
	}{
		{name: "profile start model gone", profileModel: "claude-gone", runtimeModel: ""},
		{name: "runtime override gone", profileModel: "", runtimeModel: "claude-gone"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMockAgentServer(t)
			defer mock.Close()

			log := newSessionTestLogger()
			stopCh := newTestStopCh(t)
			sm := NewSessionManager(log, stopCh)
			streamMgr := NewStreamManager(log, StreamCallbacks{
				OnAgentEvent: func(execution *AgentExecution, event agentctl.AgentEvent) {},
			}, nil, stopCh)
			cleanupStreamManager(t, stopCh, streamMgr)
			eventBus := &MockEventBusWithTracking{}
			sm.SetDependencies(NewEventPublisher(eventBus, log), streamMgr, nil, nil)

			client := createTestClient(t, mock.server.URL)
			defer client.Close()
			execution := &AgentExecution{
				ID:            "exec-1",
				TaskID:        "task-1",
				SessionID:     "session-1",
				WorkspacePath: "/workspace",
				agentctl:      client,
				promptDoneCh:  make(chan PromptCompletionSignal, 1),
			}
			// Advertise only gpt-5; the policy model (claude-gone) is missing.
			execution.SetModelState(modelState("gpt-5"))
			agentConfig := &testAgent{
				id:      "test-agent",
				enabled: true,
				runtimeConfig: &agents.RuntimeConfig{
					Cmd:            agents.NewCommand("test-agent"),
					Protocol:       agent.ProtocolACP,
					SessionConfig:  agents.SessionConfig{},
					ResourceLimits: agents.ResourceLimits{MemoryMB: 512, CPUCores: 0.5, Timeout: time.Hour},
				},
			}

			readyCalls := 0
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			err := sm.InitializeAndPromptWithLayers(
				ctx, execution, agentConfig, "", nil, nil,
				func(executionID string) error {
					readyCalls++
					return nil
				},
				tc.profileModel, "plan", nil,
				tc.runtimeModel, "", nil,
				StartModelPolicy{RequireExactModel: true},
			)
			if err == nil || !strings.Contains(err.Error(), "requested_not_advertised") {
				t.Fatalf("unadvertised model error = %v, want requested_not_advertised", err)
			}
			if execution.sessionInitialized {
				t.Error("strict unavailable model must not initialize the session")
			}
			if readyCalls != 0 {
				t.Errorf("mark ready calls = %d, want 0", readyCalls)
			}
			for _, action := range mock.getActionLog() {
				if action == "agent.session.set_model" || action == "agent.prompt" {
					t.Errorf("strict unavailable model must not dispatch %q", action)
				}
			}
			for _, event := range eventBus.getStreamEvents() {
				if event.Data != nil && event.Data.ModelSelectionWarning != nil {
					t.Error("strict unavailable model must not publish a continuation warning")
				}
			}
		})
	}
}

func TestInitializeAndPromptWithLayers_AuggieTaskRejectsUnappliedMode(t *testing.T) {
	tests := []struct {
		name          string
		agentID       string
		result        agentctl.ModeResult
		refused       bool
		wantError     string
		wantCode      string
		wantReason    string
		wantEffective string
	}{
		{name: "unconfirmed", result: agentctl.ModeResult{Requested: "plan"}, wantError: "confirmed", wantCode: "permission_mode_unconfirmed", wantReason: "confirmation_missing"},
		{name: "confirmed without effective mode", result: agentctl.ModeResult{Requested: "plan", Confirmed: true}, wantError: "confirmed", wantCode: "permission_mode_unconfirmed", wantReason: "confirmation_missing"},
		{name: "clamped", result: agentctl.ModeResult{Requested: "plan", Effective: "default", Confirmed: true}, wantError: "not applied", wantCode: "permission_mode_mismatch", wantReason: "effective_mismatch", wantEffective: "default"},
		{name: "refused", refused: true, wantError: "apply requested permission mode", wantCode: "permission_mode_failed", wantReason: "application_failed"},
		{name: "other provider still requires confirmation", agentID: "codex", result: agentctl.ModeResult{Requested: "plan"}, wantError: "confirmed", wantCode: "permission_mode_unconfirmed", wantReason: "confirmation_missing"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMockAgentServer(t)
			t.Cleanup(mock.Close)
			mock.handler = func(msg ws.Message) *ws.Message {
				if msg.Action == "agent.session.set_mode" {
					if tc.refused {
						response, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeUnknownAction, "mode refused", nil)
						return response
					}
					response, _ := ws.NewResponse(msg.ID, msg.Action, tc.result)
					return response
				}
				return mock.defaultHandler(msg)
			}

			log := newSessionTestLogger()
			stopCh := newTestStopCh(t)
			sm := NewSessionManager(log, stopCh)
			sm.SetDependencies(NewEventPublisher(&MockEventBusWithTracking{}, log), nil, nil, nil)
			client := createTestClient(t, mock.server.URL)
			disconnected := connectAgentStream(t, mock, client)
			t.Cleanup(func() {
				closeStopChOnce(stopCh)
				client.Close()
				select {
				case <-disconnected:
				case <-time.After(5 * time.Second):
					t.Error("agent stream did not finish draining during cleanup")
				}
			})
			agentID := tc.agentID
			if agentID == "" {
				agentID = "auggie"
			}
			execution := &AgentExecution{
				ID: "exec-mode-unapplied", TaskID: "task-mode-unapplied", SessionID: "session-mode-unapplied",
				TaskScope: TaskLaunchScopeTask, WorkspacePath: "/workspace", agentctl: client,
				promptDoneCh: make(chan PromptCompletionSignal, 1),
			}
			agentConfig := &testAgent{id: agentID, enabled: true, runtimeConfig: &agents.RuntimeConfig{
				Cmd: agents.NewCommand(agentID), Protocol: agent.ProtocolACP,
				SessionConfig: agents.SessionConfig{}, ResourceLimits: agents.ResourceLimits{MemoryMB: 512, CPUCores: 0.5, Timeout: time.Hour},
			}}

			err := sm.InitializeAndPromptWithLayers(
				context.Background(), execution, agentConfig, "do work", nil, nil,
				func(string) error { return nil }, "", "plan", nil, "", "", nil, StartModelPolicy{},
			)
			if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("mode error = %v, want %q", err, tc.wantError)
			}
			var failure *BootstrapFailure
			if !errors.As(err, &failure) {
				t.Fatalf("mode error %T does not preserve typed bootstrap evidence: %v", err, err)
			}
			if failure.Code != tc.wantCode {
				t.Errorf("cause code = %q, want %q", failure.Code, tc.wantCode)
			}
			if failure.Reason != tc.wantReason || failure.RequestedMode != "plan" || failure.EffectiveMode != tc.wantEffective {
				t.Errorf("mode evidence = (%q, %q, %q), want (%q, plan, %q)",
					failure.Reason, failure.RequestedMode, failure.EffectiveMode, tc.wantReason, tc.wantEffective)
			}
			if failure.PromptNotSent == nil || !*failure.PromptNotSent {
				t.Error("prompt_not_sent evidence = false or unknown, want true")
			}
			for _, action := range mock.getActionLog() {
				if action == "agent.prompt" {
					t.Fatal("initial prompt was dispatched with an unapplied explicit mode")
				}
			}
		})
	}
}

func TestInitializeAndPromptWithLayers_AppliesOnlyWinningModeBeforePrompt(t *testing.T) {
	mock := newMockAgentServer(t)
	t.Cleanup(mock.Close)
	modeRequests := make(chan string, 2)
	mock.handler = func(msg ws.Message) *ws.Message {
		if msg.Action == "agent.session.set_mode" {
			var request struct {
				ModeID string `json:"mode_id"`
			}
			_ = msg.ParsePayload(&request)
			modeRequests <- request.ModeID
			response, _ := ws.NewResponse(msg.ID, msg.Action, agentctl.ModeResult{
				Requested: request.ModeID, Effective: request.ModeID, Confirmed: true,
			})
			return response
		}
		return mock.defaultHandler(msg)
	}

	log := newSessionTestLogger()
	stopCh := newTestStopCh(t)
	sm := NewSessionManager(log, stopCh)
	sm.SetDependencies(NewEventPublisher(&MockEventBusWithTracking{}, log), nil, nil, nil)
	client := createTestClient(t, mock.server.URL)
	disconnected := connectAgentStream(t, mock, client)
	t.Cleanup(func() {
		closeStopChOnce(stopCh)
		client.Close()
		select {
		case <-disconnected:
		case <-time.After(5 * time.Second):
			t.Error("agent stream did not finish draining during cleanup")
		}
	})
	execution := &AgentExecution{
		ID: "exec-mode-override", TaskID: "task-mode-override", SessionID: "session-mode-override",
		WorkspacePath: "/workspace", agentctl: client, promptDoneCh: make(chan PromptCompletionSignal, 1),
	}
	promptDispatched := make(chan struct{}, 1)
	execution.setInitialPromptDispatchCallbacks(nil, func() {
		promptDispatched <- struct{}{}
		execution.promptDoneCh <- PromptCompletionSignal{
			StopReason: "test-complete", PromptGeneration: execution.promptGenerationSnapshot(),
		}
	}, nil)
	agentConfig := &testAgent{id: "test-agent", enabled: true, runtimeConfig: &agents.RuntimeConfig{
		Cmd: agents.NewCommand("test-agent"), Protocol: agent.ProtocolACP,
		SessionConfig: agents.SessionConfig{}, ResourceLimits: agents.ResourceLimits{MemoryMB: 512, CPUCores: 0.5, Timeout: time.Hour},
	}}

	err := sm.InitializeAndPromptWithLayers(
		context.Background(), execution, agentConfig, "do work", nil, nil,
		func(string) error { return nil }, "", "plan", nil, "", "bypassPermissions", nil, StartModelPolicy{},
	)
	if err != nil {
		t.Fatalf("InitializeAndPromptWithLayers: %v", err)
	}
	select {
	case <-promptDispatched:
	case <-time.After(3 * time.Second):
		t.Fatal("initial prompt was not dispatched")
	}
	select {
	case mode := <-modeRequests:
		if mode != "bypassPermissions" {
			t.Fatalf("applied mode = %q, want winning runtime override", mode)
		}
	default:
		t.Fatal("winning mode was not applied")
	}
	select {
	case mode := <-modeRequests:
		t.Fatalf("applied a second mode %q; profile mode must not be applied before its override", mode)
	default:
	}
	actions := mock.getActionLog()
	modeIndex, promptIndex := -1, -1
	for i, action := range actions {
		if action == "agent.session.set_mode" && modeIndex == -1 {
			modeIndex = i
		}
		if action == "agent.prompt" {
			promptIndex = i
		}
	}
	if modeIndex < 0 || promptIndex < 0 || modeIndex >= promptIndex {
		t.Fatalf("actions = %v, want winning mode before prompt", actions)
	}
}

func TestInitializeAndPromptWithLayers_ReappliesModeAfterResumeBeforePrompt(t *testing.T) {
	mock := newMockAgentServer(t)
	t.Cleanup(mock.Close)
	mock.handler = func(msg ws.Message) *ws.Message {
		if msg.Action == "agent.session.set_mode" {
			var request struct {
				ModeID string `json:"mode_id"`
			}
			_ = msg.ParsePayload(&request)
			response, _ := ws.NewResponse(msg.ID, msg.Action, agentctl.ModeResult{
				Requested: request.ModeID, Effective: request.ModeID, Confirmed: true,
			})
			return response
		}
		return mock.defaultHandler(msg)
	}

	log := newSessionTestLogger()
	stopCh := newTestStopCh(t)
	sm := NewSessionManager(log, stopCh)
	sm.SetDependencies(NewEventPublisher(&MockEventBusWithTracking{}, log), nil, nil, nil)
	client := createTestClient(t, mock.server.URL)
	disconnected := connectAgentStream(t, mock, client)
	t.Cleanup(func() {
		closeStopChOnce(stopCh)
		client.Close()
		select {
		case <-disconnected:
		case <-time.After(5 * time.Second):
			t.Error("agent stream did not finish draining during cleanup")
		}
	})
	execution := &AgentExecution{
		ID: "exec-mode-resume", TaskID: "task-mode-resume", SessionID: "session-mode-resume",
		WorkspacePath: "/workspace", agentctl: client,
		promptDoneCh: make(chan PromptCompletionSignal, 1),
	}
	execution.setACPSessionID("existing-session")
	promptDispatched := make(chan struct{}, 1)
	execution.setInitialPromptDispatchCallbacks(nil, func() {
		promptDispatched <- struct{}{}
		execution.promptDoneCh <- PromptCompletionSignal{
			StopReason: "test-complete", PromptGeneration: execution.promptGenerationSnapshot(),
		}
	}, nil)
	agentConfig := &testAgent{id: "test-agent", enabled: true, runtimeConfig: &agents.RuntimeConfig{
		Cmd: agents.NewCommand("test-agent"), Protocol: agent.ProtocolACP,
		SessionConfig:  agents.SessionConfig{NativeSessionResume: true},
		ResourceLimits: agents.ResourceLimits{MemoryMB: 512, CPUCores: 0.5, Timeout: time.Hour},
	}}

	err := sm.InitializeAndPromptWithLayers(
		context.Background(), execution, agentConfig, "continue work", nil, nil,
		func(string) error { return nil }, "", "plan", nil, "", "", nil, StartModelPolicy{},
	)
	if err != nil {
		t.Fatalf("InitializeAndPromptWithLayers: %v", err)
	}
	select {
	case <-promptDispatched:
	case <-time.After(3 * time.Second):
		t.Fatal("resumed prompt was not dispatched")
	}
	actions := mock.getActionLog()
	loadIndex, modeIndex, promptIndex := -1, -1, -1
	for i, action := range actions {
		switch action {
		case "agent.session.load":
			loadIndex = i
		case "agent.session.set_mode":
			modeIndex = i
		case "agent.prompt":
			promptIndex = i
		}
	}
	if loadIndex < 0 || modeIndex < 0 || promptIndex < 0 || loadIndex >= modeIndex || modeIndex >= promptIndex {
		t.Fatalf("actions = %v, want session.load before confirmed mode before resumed prompt", actions)
	}
}

func TestInitializeAndPromptWithLayers_ProviderRestoredOmitsSavedStartupSettings(t *testing.T) {
	mock := newMockAgentServer(t)
	t.Cleanup(mock.Close)
	var mu sync.Mutex
	var loadedSessionID string
	var configWrites []struct{ id, value, policy string }
	var promptTexts []string
	mock.handler = func(msg ws.Message) *ws.Message {
		switch msg.Action {
		case "agent.session.load":
			var request struct {
				SessionID string `json:"session_id"`
			}
			_ = msg.ParsePayload(&request)
			mu.Lock()
			loadedSessionID = request.SessionID
			mu.Unlock()
			response, _ := ws.NewResponse(msg.ID, msg.Action, map[string]any{
				"success":    true,
				"session_id": request.SessionID,
				"model_state": streams.SessionModelState{
					CurrentModelID: "provider-default",
					Models: []streams.SessionModelInfo{
						{ModelID: "profile-model"}, {ModelID: "runtime-model"},
					},
					ConfigOptions: []streams.ConfigOption{
						{ID: "primary_model", CurrentValue: "provider-default"},
						{ID: "PRIMARY_MODEL", Category: "model", CurrentValue: "provider-default"},
						{ID: "permission_level", CurrentValue: "default"},
						{ID: "permission_mode", Category: "mode", CurrentValue: "default"},
						{ID: "reasoning_effort", Category: "reasoning", CurrentValue: "medium"},
					},
					ConfigOptionsSettled: true,
				},
			})
			return response
		case "agent.session.set_config_option":
			var request struct {
				ConfigID              string `json:"config_id"`
				Value                 string `json:"value"`
				SessionSettingsPolicy string `json:"session_settings_policy"`
			}
			_ = msg.ParsePayload(&request)
			mu.Lock()
			configWrites = append(configWrites, struct{ id, value, policy string }{request.ConfigID, request.Value, request.SessionSettingsPolicy})
			mu.Unlock()
		case "agent.prompt":
			var request struct {
				Text string `json:"text"`
			}
			_ = msg.ParsePayload(&request)
			mu.Lock()
			promptTexts = append(promptTexts, request.Text)
			mu.Unlock()
		}
		return mock.defaultHandler(msg)
	}

	log := newSessionTestLogger()
	stopCh := newTestStopCh(t)
	sm := NewSessionManager(log, stopCh)
	eventBus := &MockEventBusWithTracking{}
	sm.SetDependencies(NewEventPublisher(eventBus, log), nil, nil, nil)
	client := createTestClient(t, mock.server.URL)
	disconnected := connectAgentStream(t, mock, client)
	t.Cleanup(func() {
		closeStopChOnce(stopCh)
		client.Close()
		select {
		case <-disconnected:
		case <-time.After(5 * time.Second):
			t.Error("agent stream did not finish draining during cleanup")
		}
	})
	execution := &AgentExecution{
		ID: "exec-provider-restored", TaskID: "task-provider-restored", SessionID: "session-provider-restored",
		TaskScope:                       TaskLaunchScopeTask,
		SessionSettingsPolicy:           SessionSettingsPolicyProviderRestored,
		SessionSettingsProjectionPolicy: SessionSettingsPolicyProviderRestored,
		WorkspacePath:                   "/workspace", agentctl: client,
		promptDoneCh: make(chan PromptCompletionSignal, 1),
	}
	execution.setACPSessionID("saved-native-token")
	agentConfig := &testAgent{id: "test-agent", enabled: true, runtimeConfig: &agents.RuntimeConfig{
		Cmd: agents.NewCommand("test-agent"), Protocol: agent.ProtocolACP,
		SessionConfig:  agents.SessionConfig{NativeSessionResume: true},
		ResourceLimits: agents.ResourceLimits{MemoryMB: 512, CPUCores: 0.5, Timeout: time.Hour},
	}}
	profileOptions := map[string]string{
		"primary_model": "saved-profile-model", "permission_mode": "saved-profile-mode",
		"permission_level": "saved-profile-level", "reasoning_effort": "profile-effort",
	}
	runtimeOptions := map[string]string{
		"primary_model": "saved-runtime-model", "permission_mode": "saved-runtime-mode",
		"permission_level": "saved-runtime-level", "reasoning_effort": "runtime-effort",
	}
	profileOptionsBefore := map[string]string{}
	for id, value := range profileOptions {
		profileOptionsBefore[id] = value
	}
	runtimeOptionsBefore := map[string]string{}
	for id, value := range runtimeOptions {
		runtimeOptionsBefore[id] = value
	}
	readyCalls := 0
	err := sm.InitializeAndPromptWithLayers(
		context.Background(), execution, agentConfig, "", nil, nil,
		func(string) error { readyCalls++; return nil },
		"profile-model", "saved-profile-mode", profileOptions,
		"runtime-model", "saved-runtime-mode", runtimeOptions,
		StartModelPolicy{RequireExactModel: true},
	)
	if err != nil {
		t.Fatalf("InitializeAndPromptWithLayers: %v", err)
	}
	if !execution.isSessionInitialized() {
		t.Fatal("provider-restored session was not initialized")
	}
	if readyCalls != 1 {
		t.Fatalf("mark ready calls = %d, want 1", readyCalls)
	}
	mu.Lock()
	gotLoadedSessionID := loadedSessionID
	gotConfigWrites := append([]struct{ id, value, policy string }(nil), configWrites...)
	mu.Unlock()
	if gotLoadedSessionID != "saved-native-token" {
		t.Fatalf("session/load token = %q, want saved-native-token", gotLoadedSessionID)
	}
	for _, action := range mock.getActionLog() {
		if action == "agent.session.new" || action == "agent.session.set_model" || action == "agent.session.set_mode" {
			t.Errorf("provider-restored startup must not issue %q", action)
		}
	}
	if len(gotConfigWrites) != 2 || gotConfigWrites[0] != (struct{ id, value, policy string }{"reasoning_effort", "profile-effort", string(streams.SessionSettingsPolicyProviderRestored)}) || gotConfigWrites[1] != (struct{ id, value, policy string }{"reasoning_effort", "runtime-effort", string(streams.SessionSettingsPolicyProviderRestored)}) {
		t.Errorf("startup config writes = %v, want profile then runtime reasoning_effort with provider_restored provenance", gotConfigWrites)
	}
	if !reflect.DeepEqual(profileOptions, profileOptionsBefore) || !reflect.DeepEqual(runtimeOptions, runtimeOptionsBefore) {
		t.Fatal("startup filtering mutated the saved profile/runtime options")
	}
	var sessionModelEvents []*AgentStreamEventData
	for _, payload := range eventBus.getStreamEvents() {
		if payload.Data != nil && payload.Data.Type == streams.EventTypeSessionModels {
			sessionModelEvents = append(sessionModelEvents, payload.Data)
		}
	}
	if len(sessionModelEvents) == 0 {
		t.Fatal("expected provider-restored lifecycle session_models reports")
	}
	for _, event := range sessionModelEvents {
		if event.SessionSettingsPolicy != streams.SessionSettingsPolicyProviderRestored {
			t.Errorf("session_models settings policy = %q, want provider_restored", event.SessionSettingsPolicy)
		}
	}
	manager := newTestManager(t)
	if err := manager.executionStore.Add(execution); err != nil {
		t.Fatalf("register recovered execution for later selectors: %v", err)
	}
	if err := manager.SetSessionModel(context.Background(), execution.ID, "user-selected-model"); err != nil {
		t.Fatalf("later explicit model selection: %v", err)
	}
	if err := manager.SetSessionMode(context.Background(), execution.ID, "", "user-selected-mode"); err != nil {
		t.Fatalf("later explicit mode selection: %v", err)
	}
	dispatched := make(chan struct{}, 1)
	if _, err := sm.SendPromptWithDispatchCallback(context.Background(), execution, "next prompt", false, nil, true, func() {
		dispatched <- struct{}{}
	}); err != nil {
		t.Fatalf("send next prompt: %v", err)
	}
	select {
	case <-dispatched:
	case <-time.After(3 * time.Second):
		t.Fatal("next prompt did not dispatch")
	}
	mu.Lock()
	gotPrompts := append([]string(nil), promptTexts...)
	mu.Unlock()
	if !reflect.DeepEqual(gotPrompts, []string{"next prompt"}) {
		t.Fatalf("prompt texts = %v, want [next prompt]", gotPrompts)
	}
	actions := mock.getActionLog()
	modelSelections, modeSelections := 0, 0
	for _, action := range actions {
		if action == "agent.session.set_model" {
			modelSelections++
		}
		if action == "agent.session.set_mode" {
			modeSelections++
		}
	}
	if modelSelections != 1 || modeSelections != 1 {
		t.Fatalf("explicit selector actions = model:%d mode:%d, want one each after recovery", modelSelections, modeSelections)
	}
}

func TestInitializeAndPromptWithLayers_UnadvertisedModelAutoFallbackWarns(t *testing.T) {
	mock := newMockAgentServer(t)
	defer mock.Close()

	log := newSessionTestLogger()
	stopCh := newTestStopCh(t)
	sm := NewSessionManager(log, stopCh)
	streamMgr := NewStreamManager(log, StreamCallbacks{
		OnAgentEvent: func(execution *AgentExecution, event agentctl.AgentEvent) {},
	}, nil, stopCh)
	cleanupStreamManager(t, stopCh, streamMgr)
	eventBus := &MockEventBusWithTracking{}
	sm.SetDependencies(NewEventPublisher(eventBus, log), streamMgr, nil, nil)

	client := createTestClient(t, mock.server.URL)
	defer client.Close()
	execution := &AgentExecution{
		ID:            "exec-1",
		TaskID:        "task-1",
		SessionID:     "session-1",
		WorkspacePath: "/workspace",
		agentctl:      client,
		promptDoneCh:  make(chan PromptCompletionSignal, 1),
	}
	execution.SetModelState(modelState("gpt-5"))
	agentConfig := &testAgent{
		id:      "test-agent",
		enabled: true,
		runtimeConfig: &agents.RuntimeConfig{
			Cmd:            agents.NewCommand("test-agent"),
			Protocol:       agent.ProtocolACP,
			SessionConfig:  agents.SessionConfig{},
			ResourceLimits: agents.ResourceLimits{MemoryMB: 512, CPUCores: 0.5, Timeout: time.Hour},
		},
	}

	err := sm.InitializeAndPromptWithLayers(
		context.Background(), execution, agentConfig, "", nil, nil,
		func(executionID string) error { return nil },
		"claude-gone", "plan", nil,
		"", "", nil,
		StartModelPolicy{AutoFallback: true},
	)
	if err != nil {
		t.Fatalf("auto fallback should continue on the provider default: %v", err)
	}
	if !execution.sessionInitialized {
		t.Error("auto fallback continuation must initialize the session")
	}
	for _, action := range mock.getActionLog() {
		if action == "agent.session.set_model" {
			t.Error("unadvertised model must not send a SetModel request")
		}
	}
	var warning *AgentStreamEventPayload
	for _, event := range eventBus.getStreamEvents() {
		if event.Data != nil && event.Data.ModelSelectionWarning != nil {
			warning = &event
			break
		}
	}
	if warning == nil {
		t.Fatal("expected a model-selection warning event")
	}
	if warning.Data.ModelSelectionWarning.RequestedModel != "claude-gone" {
		t.Errorf("warning requested model = %q, want claude-gone", warning.Data.ModelSelectionWarning.RequestedModel)
	}
}

func TestAuggieTaskStartRequiresSelectedModel(t *testing.T) {
	tests := []struct {
		name          string
		agentID       string
		taskScope     TaskLaunchScope
		passthrough   bool
		profileModel  string
		runtimeModel  string
		rejectModel   bool
		nativeResume  bool
		wantStartFail bool
		wantError     string
	}{
		{name: "task Auggie rejects profile fallback", agentID: "auggie", taskScope: TaskLaunchScopeTask, profileModel: "missing-model", wantStartFail: true, wantError: "requested_not_advertised"},
		{name: "automation Auggie rejects profile fallback", agentID: "auggie", taskScope: TaskLaunchScopeAutomation, profileModel: "missing-model", wantStartFail: true, wantError: "requested_not_advertised"},
		{name: "task Auggie rejects missing runtime override", agentID: "auggie", taskScope: TaskLaunchScopeTask, profileModel: "gpt-5", runtimeModel: "missing-model", wantStartFail: true, wantError: "requested_not_advertised"},
		{name: "task Auggie rejects selected model refusal", agentID: "auggie", taskScope: TaskLaunchScopeTask, profileModel: "gpt-5", rejectModel: true, wantStartFail: true, wantError: "failed to set start model"},
		{name: "native resumed task Auggie preserves stored conversation when runtime model is missing", agentID: "auggie", taskScope: TaskLaunchScopeTask, profileModel: "gpt-5", runtimeModel: "missing-model", nativeResume: true, wantStartFail: true, wantError: "requested_not_advertised"},
		{name: "unset task Auggie selection retains provider model", agentID: "auggie", taskScope: TaskLaunchScopeTask},
		{name: "Office Auggie retains profile fallback", agentID: "auggie", taskScope: TaskLaunchScopeOffice, profileModel: "missing-model"},
		{name: "other provider retains profile fallback", agentID: "codex", taskScope: TaskLaunchScopeTask, profileModel: "missing-model"},
		{name: "Auggie passthrough retains CLI policy", agentID: "auggie", taskScope: TaskLaunchScopeTask, passthrough: true, profileModel: "missing-model"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMockAgentServer(t)
			defer mock.Close()
			loadedSessionID := ""
			mock.handler = func(msg ws.Message) *ws.Message {
				if msg.Action == "agent.session.load" {
					var request struct {
						SessionID string `json:"session_id"`
					}
					_ = msg.ParsePayload(&request)
					loadedSessionID = request.SessionID
					response, _ := ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{"success": true})
					return response
				}
				if tc.rejectModel && msg.Action == "agent.session.set_model" {
					response, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeUnknownAction, "model rejected", nil)
					return response
				}
				return mock.defaultHandler(msg)
			}

			stopCh := newTestStopCh(t)
			sm := NewSessionManager(newSessionTestLogger(), stopCh)
			client := createTestClient(t, mock.server.URL)
			disconnected := connectAgentStream(t, mock, client)
			t.Cleanup(func() {
				closeStopChOnce(stopCh)
				client.Close()
				select {
				case <-disconnected:
				case <-time.After(5 * time.Second):
					t.Error("agent stream did not finish draining during cleanup")
				}
			})
			execution := &AgentExecution{
				ID:            "exec-1",
				TaskID:        "task-1",
				SessionID:     "session-1",
				TaskScope:     tc.taskScope,
				IsPassthrough: tc.passthrough,
				WorkspacePath: "/workspace",
				agentctl:      client,
				promptDoneCh:  make(chan PromptCompletionSignal, 1),
			}
			execution.setACPSessionID("stored-provider-session")
			execution.SetModelState(modelState("gpt-5"))
			agentConfig := &testAgent{
				id:      tc.agentID,
				enabled: true,
				runtimeConfig: &agents.RuntimeConfig{
					Cmd:            agents.NewCommand(tc.agentID),
					Protocol:       agent.ProtocolACP,
					SessionConfig:  agents.SessionConfig{NativeSessionResume: tc.nativeResume},
					ResourceLimits: agents.ResourceLimits{MemoryMB: 512, CPUCores: 0.5, Timeout: time.Hour},
				},
			}

			promptDispatched := make(chan struct{}, 1)
			execution.setInitialPromptDispatchCallbacks(nil, func() {
				promptDispatched <- struct{}{}
			}, nil)
			readyCalls := 0
			err := sm.InitializeAndPromptWithLayers(
				context.Background(), execution, agentConfig, "continue this task", nil, nil,
				func(string) error { readyCalls++; return nil },
				tc.profileModel, "", nil,
				tc.runtimeModel, "", nil,
				StartModelPolicy{FallbackModel: "gpt-5", AutoFallback: true},
			)
			if tc.wantStartFail {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("strict Auggie task start error = %v, want %q", err, tc.wantError)
				}
				if readyCalls != 0 || execution.sessionInitialized {
					t.Fatalf("failed strict startup initialized session or marked ready: ready=%d initialized=%v", readyCalls, execution.sessionInitialized)
				}
				for _, action := range mock.getActionLog() {
					if action == "agent.prompt" {
						t.Fatal("failed strict startup dispatched a nonempty initial prompt")
					}
				}
				if tc.nativeResume && (loadedSessionID != "stored-provider-session" || execution.ACPSessionID() != "stored-provider-session") {
					t.Fatalf("native resume used/stored session %q/%q, want stored provider conversation", loadedSessionID, execution.ACPSessionID())
				}
				return
			}
			if err != nil {
				t.Fatalf("legacy fallback policy error = %v, want successful continuation", err)
			}
			if !execution.sessionInitialized {
				t.Fatalf("legacy fallback did not initialize: ready=%d initialized=%v", readyCalls, execution.sessionInitialized)
			}
			select {
			case <-promptDispatched:
			case <-time.After(3 * time.Second):
				t.Fatal("successful positive-control startup did not dispatch a nonempty prompt")
			}
			if tc.profileModel == "" && tc.runtimeModel == "" {
				for _, action := range mock.getActionLog() {
					if action == "agent.session.set_model" {
						t.Fatal("empty model selection must retain provider default without issuing set_model")
					}
				}
			}
		})
	}
}

// TestInitializeAndPrompt_AppliesStartModelPolicyExactlyOnce verifies the
// start-model policy's SetModel is not repeated by the profile layers: the
// policy applies the model, then the layers must only record it as applied
// (a second SetModel would be a redundant ACP round-trip whose failure would
// be silently logged while the session still starts).
func TestInitializeAndPrompt_AppliesStartModelPolicyExactlyOnce(t *testing.T) {
	mock := newMockAgentServer(t)
	defer mock.Close()

	log := newSessionTestLogger()
	stopCh := newTestStopCh(t)
	sm := NewSessionManager(log, stopCh)
	streamMgr := NewStreamManager(log, StreamCallbacks{
		OnAgentEvent: func(execution *AgentExecution, event agentctl.AgentEvent) {},
	}, nil, stopCh)
	cleanupStreamManager(t, stopCh, streamMgr)
	sm.SetDependencies(NewEventPublisher(&MockEventBusWithTracking{}, log), streamMgr, nil, nil)

	client := createTestClient(t, mock.server.URL)
	defer client.Close()
	execution := &AgentExecution{
		ID:            "exec-1",
		TaskID:        "task-1",
		SessionID:     "session-1",
		WorkspacePath: "/workspace",
		agentctl:      client,
		promptDoneCh:  make(chan PromptCompletionSignal, 1),
	}
	execution.SetModelState(modelState("gpt-5"))
	agentConfig := &testAgent{
		id:      "test-agent",
		enabled: true,
		runtimeConfig: &agents.RuntimeConfig{
			Cmd:            agents.NewCommand("test-agent"),
			Protocol:       agent.ProtocolACP,
			SessionConfig:  agents.SessionConfig{},
			ResourceLimits: agents.ResourceLimits{MemoryMB: 512, CPUCores: 0.5, Timeout: time.Hour},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	err := sm.InitializeAndPrompt(ctx, execution, agentConfig, "", nil, nil,
		func(executionID string) error { return nil },
		StartModelPolicy{Model: "gpt-5"}, "plan", nil)
	if err != nil {
		t.Fatalf("InitializeAndPrompt failed: %v", err)
	}
	setModelCalls := 0
	for _, action := range mock.getActionLog() {
		if action == "agent.session.set_model" {
			setModelCalls++
		}
	}
	if setModelCalls != 1 {
		t.Fatalf("set_model calls = %d, want exactly 1 (the policy applies the model once)", setModelCalls)
	}
}

// TestInitializeAndPrompt_AutoFallbackFailureDoesNotRetryModel verifies that
// the legacy best-effort policy owns its failed SetModel attempt. The profile
// layers must not send the same request a second time after the policy has
// deliberately continued on the provider default.
func TestInitializeAndPrompt_AutoFallbackFailureDoesNotRetryModel(t *testing.T) {
	mock := newMockAgentServer(t)
	defer mock.Close()
	mock.handler = func(msg ws.Message) *ws.Message {
		if msg.Action == "agent.session.set_model" {
			resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "model unavailable", nil)
			return resp
		}
		return mock.defaultHandler(msg)
	}

	log := newSessionTestLogger()
	stopCh := newTestStopCh(t)
	sm := NewSessionManager(log, stopCh)
	streamMgr := NewStreamManager(log, StreamCallbacks{
		OnAgentEvent: func(execution *AgentExecution, event agentctl.AgentEvent) {},
	}, nil, stopCh)
	cleanupStreamManager(t, stopCh, streamMgr)
	eventBus := &MockEventBusWithTracking{}
	sm.SetDependencies(NewEventPublisher(eventBus, log), streamMgr, nil, nil)

	client := createTestClient(t, mock.server.URL)
	defer client.Close()
	execution := &AgentExecution{
		ID:            "exec-1",
		TaskID:        "task-1",
		SessionID:     "session-1",
		WorkspacePath: "/workspace",
		agentctl:      client,
		promptDoneCh:  make(chan PromptCompletionSignal, 1),
	}
	execution.SetModelState(&CachedModelState{
		CurrentModelID: "provider-default",
		Models:         []streams.SessionModelInfo{{ModelID: "gpt-5"}},
	})
	agentConfig := &testAgent{
		id:      "test-agent",
		enabled: true,
		runtimeConfig: &agents.RuntimeConfig{
			Cmd:            agents.NewCommand("test-agent"),
			Protocol:       agent.ProtocolACP,
			SessionConfig:  agents.SessionConfig{},
			ResourceLimits: agents.ResourceLimits{MemoryMB: 512, CPUCores: 0.5, Timeout: time.Hour},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	err := sm.InitializeAndPrompt(ctx, execution, agentConfig, "", nil, nil,
		func(executionID string) error { return nil },
		StartModelPolicy{Model: "gpt-5", AutoFallback: true}, "plan", nil)
	if err != nil {
		t.Fatalf("InitializeAndPrompt failed: %v", err)
	}

	setModelCalls := 0
	for _, action := range mock.getActionLog() {
		if action == "agent.session.set_model" {
			setModelCalls++
		}
	}
	if setModelCalls != 1 {
		t.Fatalf("set_model calls = %d, want exactly 1 policy attempt", setModelCalls)
	}

	var original *AgentStreamEventPayload
	for _, event := range eventBus.getStreamEvents() {
		if event.Data != nil && originalConfigEventData(event.Data.Data) {
			original = &event
			break
		}
	}
	if original == nil {
		t.Fatal("expected original configuration snapshot")
	}
	if original.Data.CurrentModelID != "provider-default" {
		t.Fatalf("original model = %q, want provider-default after failed policy attempt", original.Data.CurrentModelID)
	}
}

func TestInitializeAndPrompt_StreamBeforeInitialize(t *testing.T) {
	// This test verifies the critical ordering: stream connects BEFORE initialize is called.
	mock := newMockAgentServer(t)
	defer mock.Close()

	log := newSessionTestLogger()
	stopCh := newTestStopCh(t)
	sm := NewSessionManager(log, stopCh)

	// Set up real stream manager with callbacks
	streamMgr := NewStreamManager(log, StreamCallbacks{
		OnAgentEvent: func(execution *AgentExecution, event agentctl.AgentEvent) {},
	}, nil, stopCh)
	cleanupStreamManager(t, stopCh, streamMgr)
	sm.SetDependencies(nil, streamMgr, nil, nil)

	client := createTestClient(t, mock.server.URL)
	defer client.Close()

	execution := &AgentExecution{
		ID:            "test-exec",
		TaskID:        "test-task",
		SessionID:     "test-session",
		WorkspacePath: "/workspace",
		agentctl:      client,
		promptDoneCh:  make(chan PromptCompletionSignal, 1),
	}
	agentConfig := &testAgent{
		id:      "test-agent",
		enabled: true,
		runtimeConfig: &agents.RuntimeConfig{
			Cmd:      agents.NewCommand("test-agent"),
			Protocol: agent.ProtocolACP,
			SessionConfig: agents.SessionConfig{
				NativeSessionResume: false,
			},
			ResourceLimits: agents.ResourceLimits{MemoryMB: 512, CPUCores: 0.5, Timeout: time.Hour},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	err := sm.InitializeAndPrompt(ctx, execution, agentConfig, "", nil, nil, func(executionID string) error {
		return nil
	}, StartModelPolicy{}, "", nil)
	if err != nil {
		t.Fatalf("InitializeAndPrompt failed: %v", err)
	}

	// Wait for stream to connect (it should have connected before initialize)
	select {
	case <-mock.wsConnected:
	case <-time.After(5 * time.Second):
		t.Fatal("stream never connected")
	}

	// Verify the ordering: initialize and session.new should have been called
	// (the stream was connected first, then these went through it)
	actions := mock.getActionLog()
	if len(actions) < 2 {
		t.Fatalf("expected at least 2 actions, got %d: %v", len(actions), actions)
	}
	if actions[0] != "agent.initialize" {
		t.Errorf("expected first action to be 'agent.initialize', got %q", actions[0])
	}
	if actions[1] != "agent.session.new" {
		t.Errorf("expected second action to be 'agent.session.new', got %q", actions[1])
	}

	// The session ID should be set
	if execution.ACPSessionID() != "test-session-123" {
		t.Errorf("expected ACPSessionID 'test-session-123', got %q", execution.ACPSessionID())
	}
}

func TestInitializeAndPrompt_AppliesProfileConfigOptions(t *testing.T) {
	mock := newMockAgentServer(t)
	defer mock.Close()
	mock.handler = func(msg ws.Message) *ws.Message {
		if msg.Action != "agent.session.set_model" {
			return mock.defaultHandler(msg)
		}
		response, _ := ws.NewResponse(msg.ID, msg.Action, streams.ConfigurationResult{
			ConfigID: "model", Requested: "sonnet", Effective: "sonnet", Confirmed: true,
			ModelState: &streams.SessionModelState{
				SessionID: "test-session-123", CurrentModelID: "sonnet",
				SessionSettingsGeneration: 1, ConfigOptionsComplete: true,
				ConfigOptions: []streams.ConfigOption{
					{ID: "model", Category: "model", CurrentValue: "sonnet"},
					{ID: "effort", CurrentValue: "medium"},
				},
			},
		})
		return response
	}

	log := newSessionTestLogger()
	stopCh := newTestStopCh(t)
	sm := NewSessionManager(log, stopCh)
	streamMgr := NewStreamManager(log, StreamCallbacks{
		OnAgentEvent: func(execution *AgentExecution, event agentctl.AgentEvent) {},
	}, nil, stopCh)
	cleanupStreamManager(t, stopCh, streamMgr)
	eventBus := &MockEventBusWithTracking{}
	sm.SetDependencies(NewEventPublisher(eventBus, log), streamMgr, nil, nil)

	client := createTestClient(t, mock.server.URL)
	defer client.Close()
	execution := &AgentExecution{
		ID:            "exec-1",
		TaskID:        "task-1",
		SessionID:     "session-1",
		WorkspacePath: "/workspace",
		agentctl:      client,
		promptDoneCh:  make(chan PromptCompletionSignal, 1),
	}
	execution.SetModelState(&CachedModelState{
		CurrentModelID: "default-model",
		Models:         []streams.SessionModelInfo{{ModelID: "sonnet"}},
		ConfigOptions: []streams.ConfigOption{
			{
				ID: "model", Category: "model", CurrentValue: "default-model",
				Options: []streams.ConfigOptionValue{{Value: "stale-cached-model"}},
			},
			{ID: "effort", CurrentValue: "medium"},
			{ID: "fast_mode", CurrentValue: "off"},
		},
	})
	agentConfig := &testAgent{
		id:      "test-agent",
		enabled: true,
		runtimeConfig: &agents.RuntimeConfig{
			Cmd:            agents.NewCommand("test-agent"),
			Protocol:       agent.ProtocolACP,
			SessionConfig:  agents.SessionConfig{},
			ResourceLimits: agents.ResourceLimits{MemoryMB: 512, CPUCores: 0.5, Timeout: time.Hour},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	err := sm.InitializeAndPrompt(ctx, execution, agentConfig, "", nil, nil, func(executionID string) error {
		return nil
	}, StartModelPolicy{Model: "sonnet"}, "plan", map[string]string{
		"effort": "high",
		"model":  "ignored",
		"mode":   "ignored",
	})
	if err != nil {
		t.Fatalf("InitializeAndPrompt failed: %v", err)
	}

	actions := mock.getActionLog()
	for _, want := range []string{
		"agent.session.set_mode",
		"agent.session.set_config_option",
	} {
		if !containsAction(actions, want) {
			t.Fatalf("actions = %v, missing %s", actions, want)
		}
	}

	for _, event := range eventBus.getStreamEvents() {
		if event.Data != nil && settledConfigEventData(event.Data.Data) {
			t.Fatal("startup must wait for a provider report after the final option write")
		}
	}
}

func settledConfigEventData(data any) bool {
	metadata, _ := data.(map[string]any)
	settled, _ := metadata["config_options_settled"].(bool)
	return settled
}

func TestPublishWorkflowSessionConfigFailures(t *testing.T) {
	log := newSessionTestLogger()
	eventBus := &MockEventBusWithTracking{}
	sm := NewSessionManager(log, nil)
	sm.SetDependencies(NewEventPublisher(eventBus, log), nil, nil, nil)
	execution := &AgentExecution{ID: "exec-1", TaskID: "task-1", SessionID: "session-1"}

	sm.publishWorkflowSessionConfigFailures(execution, "acp-session-1", []string{"model", "reasoning_effort"})

	events := eventBus.getStreamEvents()
	if len(events) != 1 {
		t.Fatalf("stream events = %d, want one failure event", len(events))
	}
	metadata, ok := events[0].Data.Data.(map[string]any)
	if !ok {
		t.Fatalf("event data = %#v, want metadata map", events[0].Data.Data)
	}
	if got := metadata["workflow_session_config_failures"]; !reflect.DeepEqual(got, []string{"model", "reasoning_effort"}) {
		t.Fatalf("failure metadata = %#v, want model and option", got)
	}
}

func originalConfigEventData(data any) bool {
	metadata, _ := data.(map[string]any)
	settled, _ := metadata["original_config_settled"].(bool)
	return settled
}

func configValueByID(options []streams.ConfigOption, id string) string {
	for _, option := range options {
		if option.ID == id {
			return option.CurrentValue
		}
	}
	return ""
}

func TestPublishSettledConfigOptionsAppliesToDelayedModelState(t *testing.T) {
	log := newSessionTestLogger()
	eventBus := &MockEventBusWithTracking{}
	publisher := NewEventPublisher(eventBus, log)
	sm := NewSessionManager(log, nil)
	sm.SetDependencies(publisher, nil, nil, nil)
	execution := &AgentExecution{ID: "exec-1", TaskID: "task-1", SessionID: "session-1"}

	sm.publishSettledConfigOptions(execution, "acp-session-1", "effort", nil)
	mgr := &Manager{logger: log, eventPublisher: publisher}
	mgr.handleAgentEvent(execution, agentctl.AgentEvent{
		Type:           streams.EventTypeSessionModels,
		SessionID:      "acp-session-1",
		CurrentModelID: "sonnet",
		ConfigOptions: []streams.ConfigOption{
			{ID: "model", Category: "model", CurrentValue: "sonnet"},
			{ID: "effort", CurrentValue: "high"},
		},
		Data: map[string]any{
			"config_options_source":    "provider_response",
			"config_options_config_id": "effort",
		},
	})

	var settled *AgentStreamEventData
	for _, event := range eventBus.getStreamEvents() {
		if event.Data != nil && settledConfigEventData(event.Data.Data) {
			settled = event.Data
		}
	}
	if settled == nil {
		t.Fatal("expected delayed model state to carry settlement marker")
	}
	if got := configValueByID(settled.ConfigOptions, "model"); got != "sonnet" {
		t.Errorf("settled model = %q, want sonnet", got)
	}
	if got := configValueByID(settled.ConfigOptions, "effort"); got != "high" {
		t.Errorf("settled effort = %q, want high", got)
	}
}

func TestPublishSettledConfigOptionsAllowsEmptyProviderSnapshot(t *testing.T) {
	log := newSessionTestLogger()
	eventBus := &MockEventBusWithTracking{}
	publisher := NewEventPublisher(eventBus, log)
	sm := NewSessionManager(log, nil)
	sm.SetDependencies(publisher, nil, nil, nil)
	execution := &AgentExecution{ID: "exec-1", TaskID: "task-1", SessionID: "session-1"}
	execution.SetModelState(&CachedModelState{
		CurrentModelID: "claude-opus-4-8",
		Models:         []streams.SessionModelInfo{{ModelID: "claude-opus-4-8", Name: "Claude Opus 4.8"}},
	})

	sm.publishSettledConfigOptions(execution, "acp-session-1", "", nil)

	settled := eventBus.getStreamEvents()
	if len(settled) != 1 {
		t.Fatalf("settled event count = %d, want one empty-config snapshot", len(settled))
	}
	if !settledConfigEventData(settled[0].Data.Data) {
		t.Fatal("empty-config snapshot must carry the settlement marker")
	}
	if len(settled[0].Data.ConfigOptions) != 0 {
		t.Fatalf("settled config options = %#v, want empty", settled[0].Data.ConfigOptions)
	}
}

func TestConfigBaselineRetainsProviderDefaultsWhenProfileOverrideSettles(t *testing.T) {
	log := newSessionTestLogger()
	eventBus := &MockEventBusWithTracking{}
	publisher := NewEventPublisher(eventBus, log)
	sm := NewSessionManager(log, nil)
	sm.SetDependencies(publisher, nil, nil, nil)
	execution := &AgentExecution{ID: "exec-1", TaskID: "task-1", SessionID: "session-1"}
	execution.SetModelState(&CachedModelState{
		CurrentModelID: "gpt-5",
		ConfigOptions: []streams.ConfigOption{
			{ID: "model", Category: "model", CurrentValue: "gpt-5"},
			{ID: "effort", CurrentValue: "medium"},
			{ID: "fast_mode", CurrentValue: "off"},
		},
	})
	providerDefaults := execution.GetModelState()

	// Startup requested effort=high, but the stable ACP response's complete
	// configOptions reports the provider's dependent final state. Stream
	// dispatch is deliberately delayed until after the startup RPC boundary.
	sm.publishSettledConfigOptions(execution, "acp-session-1", "effort", providerDefaults)
	mgr := &Manager{logger: log, eventPublisher: publisher}
	mgr.handleAgentEvent(execution, agentctl.AgentEvent{
		Type:           streams.EventTypeSessionModels,
		SessionID:      "acp-session-1",
		CurrentModelID: "gpt-5",
		ConfigOptions: []streams.ConfigOption{
			{ID: "model", Category: "model", CurrentValue: "gpt-5"},
			{ID: "effort", CurrentValue: "low"},
			{ID: "fast_mode", CurrentValue: "on"},
		},
		Data: map[string]any{
			"config_options_source":    "provider_response",
			"config_options_config_id": "effort",
		},
	})

	var settledEvents []*AgentStreamEventData
	for _, event := range eventBus.getStreamEvents() {
		if event.Data != nil && settledConfigEventData(event.Data.Data) {
			settledEvents = append(settledEvents, event.Data)
		}
	}
	if len(settledEvents) != 1 {
		t.Fatalf("settled event count = %d, want 1 authoritative provider state", len(settledEvents))
	}
	settled := settledEvents[0]
	if got := configValueByID(settled.ConfigOptions, "effort"); got != "low" {
		t.Errorf("settled effort = %q, want provider-reported low", got)
	}
	if got := configValueByID(settled.ConfigOptions, "fast_mode"); got != "on" {
		t.Errorf("settled fast_mode = %q, want provider-reported dependent on", got)
	}
	if got := configValueByID(settled.ConfigBaselineCandidate, "effort"); got != "medium" {
		t.Errorf("baseline effort = %q, want provider default medium", got)
	}
	if got := configValueByID(settled.ConfigBaselineCandidate, "fast_mode"); got != "off" {
		t.Errorf("baseline fast_mode = %q, want provider default off", got)
	}
}

func TestPublishOriginalConfigOptionsUsesProfileSettledState(t *testing.T) {
	log := newSessionTestLogger()
	eventBus := &MockEventBusWithTracking{}
	publisher := NewEventPublisher(eventBus, log)
	sm := NewSessionManager(log, nil)
	sm.SetDependencies(publisher, nil, nil, nil)
	execution := &AgentExecution{ID: "exec-1", TaskID: "task-1", SessionID: "session-1"}
	execution.SetModelState(&CachedModelState{
		CurrentModelID: "gpt-5.6-sol",
		Models:         []streams.SessionModelInfo{{ModelID: "gpt-5.6-sol"}},
		ConfigOptions: []streams.ConfigOption{
			{ID: "model", Category: "model", CurrentValue: "gpt-5.6-sol"},
			{ID: "reasoning_effort", CurrentValue: "high"},
		},
	})

	sm.publishOriginalConfigOptions(execution, "acp-session-1")

	events := eventBus.getStreamEvents()
	if len(events) != 1 {
		t.Fatalf("published events = %d, want 1", len(events))
	}
	payload := events[0].Data
	if payload == nil {
		t.Fatal("expected stream payload")
	}
	if got := payload.CurrentModelID; got != "gpt-5.6-sol" {
		t.Fatalf("original model = %q, want profile model", got)
	}
	if got := configValueByID(payload.OriginalConfigCandidate, "reasoning_effort"); got != "high" {
		t.Fatalf("original reasoning effort = %q, want high", got)
	}
	if !originalConfigEventData(payload.Data) {
		t.Fatalf("event data = %#v, want original_config_settled marker", payload.Data)
	}
}

func TestPublishOriginalConfigOptionsAppliesProfileValuesWhenStreamStateLags(t *testing.T) {
	log := newSessionTestLogger()
	eventBus := &MockEventBusWithTracking{}
	publisher := NewEventPublisher(eventBus, log)
	sm := NewSessionManager(log, nil)
	sm.SetDependencies(publisher, nil, nil, nil)
	execution := &AgentExecution{ID: "exec-1", TaskID: "task-1", SessionID: "session-1"}
	execution.SetModelState(&CachedModelState{
		CurrentModelID: "provider-default",
		ConfigOptions: []streams.ConfigOption{
			{ID: "model", Category: "model", CurrentValue: "provider-default"},
			{ID: "reasoning_effort", CurrentValue: "medium"},
			{ID: "fast_mode", CurrentValue: "off"},
		},
	})

	sm.publishOriginalConfigOptionsWithProfile(execution, "acp-session-1", "gpt-5.6-sol", map[string]string{
		"reasoning_effort": "max",
	})

	events := eventBus.getStreamEvents()
	if len(events) != 1 {
		t.Fatalf("published events = %d, want 1", len(events))
	}
	payload := events[0].Data
	if payload.CurrentModelID != "gpt-5.6-sol" {
		t.Fatalf("original model = %q, want profile model", payload.CurrentModelID)
	}
	if got := configValueByID(payload.OriginalConfigCandidate, "reasoning_effort"); got != "max" {
		t.Fatalf("original reasoning effort = %q, want max", got)
	}
	if got := configValueByID(payload.OriginalConfigCandidate, "fast_mode"); got != "off" {
		t.Fatalf("provider default fast mode = %q, want off", got)
	}
}

func TestConfigSettlementAuthoritativeResponseOrdering(t *testing.T) {
	newHarness := func() (*SessionManager, *Manager, *AgentExecution, *MockEventBusWithTracking) {
		log := newSessionTestLogger()
		eventBus := &MockEventBusWithTracking{}
		publisher := NewEventPublisher(eventBus, log)
		sm := NewSessionManager(log, nil)
		sm.SetDependencies(publisher, nil, nil, nil)
		return sm, &Manager{logger: log, eventPublisher: publisher}, &AgentExecution{
			ID: "exec-1", TaskID: "task-1", SessionID: "session-1",
		}, eventBus
	}
	event := func(source, configID, effort, fastMode string) agentctl.AgentEvent {
		return agentctl.AgentEvent{
			Type:           streams.EventTypeSessionModels,
			SessionID:      "acp-session-1",
			CurrentModelID: "gpt-5",
			ConfigOptions: []streams.ConfigOption{
				{ID: "model", Category: "model", CurrentValue: "gpt-5"},
				{ID: "effort", CurrentValue: effort},
				{ID: "fast_mode", CurrentValue: fastMode},
			},
			Data: map[string]any{
				"config_options_source":    source,
				"config_options_config_id": configID,
			},
		}
	}
	settledEvents := func(eventBus *MockEventBusWithTracking) []*AgentStreamEventData {
		var settled []*AgentStreamEventData
		for _, published := range eventBus.getStreamEvents() {
			if published.Data != nil && settledConfigEventData(published.Data.Data) {
				settled = append(settled, published.Data)
			}
		}
		return settled
	}

	t.Run("old provider update then settle then matching response", func(t *testing.T) {
		sm, mgr, execution, eventBus := newHarness()
		mgr.handleAgentEvent(execution, event("provider_update", "", "medium", "off"))
		providerDefaults := execution.GetModelState()
		sm.publishSettledConfigOptions(execution, "acp-session-1", "effort", providerDefaults)
		mgr.handleAgentEvent(execution, event("provider_response", "effort", "low", "on"))

		settled := settledEvents(eventBus)
		if len(settled) != 1 || configValueByID(settled[0].ConfigOptions, "effort") != "low" {
			t.Fatalf("settled events = %#v, want matching response effort=low", settled)
		}
	})

	t.Run("matching response then newer provider update then settle", func(t *testing.T) {
		sm, mgr, execution, eventBus := newHarness()
		mgr.handleAgentEvent(execution, event("provider_response", "effort", "high", "off"))
		mgr.handleAgentEvent(execution, event("provider_update", "", "low", "on"))
		providerDefaults := &CachedModelState{ConfigOptions: []streams.ConfigOption{
			{ID: "model", Category: "model", CurrentValue: "gpt-5"},
			{ID: "effort", CurrentValue: "medium"},
			{ID: "fast_mode", CurrentValue: "off"},
		}}
		sm.publishSettledConfigOptions(execution, "acp-session-1", "effort", providerDefaults)

		settled := settledEvents(eventBus)
		if len(settled) != 1 {
			t.Fatalf("settled events = %#v, want one event", settled)
		}
		if got := configValueByID(settled[0].ConfigOptions, "effort"); got != "low" {
			t.Fatalf("published live effort = %q, want newest provider update low", got)
		}
		if got := configValueByID(settled[0].ConfigOptions, "fast_mode"); got != "on" {
			t.Fatalf("published live fast mode = %q, want newest provider update on", got)
		}
		if got := configValueByID(settled[0].ConfigBaselineCandidate, "effort"); got != "medium" {
			t.Fatalf("baseline candidate effort = %q, want provider default medium", got)
		}
		if got := configValueByID(settled[0].ConfigBaselineCandidate, "fast_mode"); got != "off" {
			t.Fatalf("baseline candidate fast mode = %q, want retained response off", got)
		}
		if got := configValueByID(execution.GetModelState().ConfigOptions, "effort"); got != "low" {
			t.Fatalf("live effort = %q, want newest provider update low", got)
		}
	})

	t.Run("pending settlement ignores unrelated provider update", func(t *testing.T) {
		sm, mgr, execution, eventBus := newHarness()
		sm.publishSettledConfigOptions(execution, "acp-session-1", "effort", nil)
		mgr.handleAgentEvent(execution, event("provider_update", "", "medium", "off"))

		if settled := settledEvents(eventBus); len(settled) != 0 {
			t.Fatalf("provider update settled pending response: %#v", settled)
		}
		if got := configValueByID(execution.GetModelState().ConfigOptions, "effort"); got != "medium" {
			t.Fatalf("live effort = %q, want provider update medium", got)
		}
	})

	t.Run("queued initial state remains baseline before matching profile response", func(t *testing.T) {
		sm, mgr, execution, eventBus := newHarness()
		sm.publishSettledConfigOptions(execution, "acp-session-1", "effort", nil)
		mgr.handleAgentEvent(execution, event("provider_update", "", "medium", "off"))
		mgr.handleAgentEvent(execution, event("provider_response", "effort", "high", "off"))

		settled := settledEvents(eventBus)
		if len(settled) != 1 {
			t.Fatalf("settled events = %#v, want one event", settled)
		}
		if got := configValueByID(settled[0].ConfigBaselineCandidate, "effort"); got != "medium" {
			t.Fatalf("baseline effort = %q, want queued provider default medium", got)
		}
		if got := configValueByID(settled[0].ConfigOptions, "effort"); got != "high" {
			t.Fatalf("live effort = %q, want profile-selected high", got)
		}
	})

	t.Run("first provider update settles empty startup config", func(t *testing.T) {
		sm, mgr, execution, eventBus := newHarness()
		sm.publishSettledConfigOptions(execution, "acp-session-1", "", nil)
		mgr.handleAgentEvent(execution, event("provider_update", "", "medium", "off"))

		settled := settledEvents(eventBus)
		if len(settled) != 1 {
			t.Fatalf("settled events = %#v, want first provider update to settle", settled)
		}
		if got := configValueByID(settled[0].ConfigBaselineCandidate, "effort"); got != "medium" {
			t.Fatalf("baseline candidate effort = %q, want medium", got)
		}
	})

	t.Run("matching response is consumed once", func(t *testing.T) {
		sm, mgr, execution, eventBus := newHarness()
		mgr.handleAgentEvent(execution, event("provider_response", "effort", "low", "on"))
		sm.publishSettledConfigOptions(execution, "acp-session-1", "effort", nil)
		sm.publishSettledConfigOptions(execution, "acp-session-1", "effort", nil)

		if settled := settledEvents(eventBus); len(settled) != 1 {
			t.Fatalf("settled event count = %d, want response consumed once", len(settled))
		}
	})
}

func containsAction(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

func TestInitializeAndPrompt_StreamTimeout(t *testing.T) {
	// This test verifies that InitializeAndPrompt returns an error if
	// the stream fails to connect within the timeout.
	log := newSessionTestLogger()
	stopCh := newTestStopCh(t)
	sm := NewSessionManager(log, stopCh)

	// Create a stream manager that will try to connect to a server that doesn't exist
	streamMgr := NewStreamManager(log, StreamCallbacks{
		OnAgentEvent: func(execution *AgentExecution, event agentctl.AgentEvent) {},
	}, nil, stopCh)
	cleanupStreamManager(t, stopCh, streamMgr)
	sm.SetDependencies(nil, streamMgr, nil, nil)

	// Bind to a random port and immediately close it so the port is guaranteed
	// to be closed and returns connection refused quickly on every system.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if cerr := ln.Close(); cerr != nil {
		t.Fatalf("failed to close listener: %v", cerr)
	}
	badClient := agentctl.NewClient("127.0.0.1", port, log)
	defer badClient.Close()

	execution := &AgentExecution{
		ID:            "test-exec",
		TaskID:        "test-task",
		SessionID:     "test-session",
		WorkspacePath: "/workspace",
		agentctl:      badClient,
		promptDoneCh:  make(chan PromptCompletionSignal, 1),
	}

	agentConfig := &testAgent{
		id:      "test-agent",
		enabled: true,
		runtimeConfig: &agents.RuntimeConfig{
			Cmd:            agents.NewCommand("test-agent"),
			Protocol:       agent.ProtocolACP,
			ResourceLimits: agents.ResourceLimits{MemoryMB: 512, CPUCores: 0.5, Timeout: time.Hour},
		},
	}

	// Use short timeout so test doesn't take 10s
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	err = sm.InitializeAndPrompt(ctx, execution, agentConfig, "", nil, nil, func(executionID string) error {
		return nil
	}, StartModelPolicy{}, "", nil)

	// Should fail because stream couldn't connect and Initialize fails
	if err == nil {
		t.Fatal("expected error when stream cannot connect")
	}
	// The error could be either timeout waiting for stream or initialize failure
	// (since stream failed, initialize over WS will also fail)
}

func TestInitializeAndPrompt_WithTaskDescription(t *testing.T) {
	// Test that when a task description is provided, prompt is sent after initialization.
	mock := newMockAgentServer(t)
	defer mock.Close()

	log := newSessionTestLogger()
	stopCh := newTestStopCh(t)
	sm := NewSessionManager(log, stopCh)

	streamMgr := NewStreamManager(log, StreamCallbacks{
		OnAgentEvent: func(execution *AgentExecution, event agentctl.AgentEvent) {},
	}, nil, stopCh)
	cleanupStreamManager(t, stopCh, streamMgr)
	sm.SetDependencies(nil, streamMgr, nil, nil)

	client := createTestClient(t, mock.server.URL)
	defer client.Close()

	execution := &AgentExecution{
		ID:            "test-exec",
		TaskID:        "test-task",
		SessionID:     "test-session",
		WorkspacePath: "/workspace",
		agentctl:      client,
		promptDoneCh:  make(chan PromptCompletionSignal, 1),
	}
	callbacks := make(chan string, 2)
	execution.setInitialPromptDispatchCallbacks(
		func(context.Context, string, []v1.MessageAttachment) error { callbacks <- "admission"; return nil },
		func() { callbacks <- "dispatched" },
		nil,
	)

	agentConfig := &testAgent{
		id:      "test-agent",
		enabled: true,
		runtimeConfig: &agents.RuntimeConfig{
			Cmd:      agents.NewCommand("test-agent"),
			Protocol: agent.ProtocolACP,
			SessionConfig: agents.SessionConfig{
				NativeSessionResume: false,
			},
			ResourceLimits: agents.ResourceLimits{MemoryMB: 512, CPUCores: 0.5, Timeout: time.Hour},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	err := sm.InitializeAndPrompt(ctx, execution, agentConfig, "Build a feature", nil, nil, func(executionID string) error {
		return nil
	}, StartModelPolicy{}, "", nil)
	if err != nil {
		t.Fatalf("InitializeAndPrompt failed: %v", err)
	}

	// The final ownership check runs after prompt preparation and before acceptance.
	for _, want := range []string{"admission", "dispatched"} {
		select {
		case got := <-callbacks:
			if got != want {
				t.Fatalf("initial prompt callback = %q, want %q", got, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for initial prompt %s callback", want)
		}
	}

	actions := mock.getActionLog()

	// Should have: initialize, session.new, prompt
	if len(actions) < 3 {
		t.Fatalf("expected at least 3 actions (initialize, session.new, prompt), got %d: %v", len(actions), actions)
	}
	if actions[0] != "agent.initialize" {
		t.Errorf("expected first action 'agent.initialize', got %q", actions[0])
	}
	if actions[1] != "agent.session.new" {
		t.Errorf("expected second action 'agent.session.new', got %q", actions[1])
	}
	if actions[2] != "agent.prompt" {
		t.Errorf("expected third action 'agent.prompt', got %q", actions[2])
	}
}

func TestInitializeAndPrompt_NoStreamManager(t *testing.T) {
	// When streamManager is nil, InitializeAndPrompt should still work
	// (though in practice this means sendStreamRequest will fail).
	// This tests that the nil guard for streamManager works.
	log := newSessionTestLogger()
	sm := NewSessionManager(log, make(chan struct{}))
	// No dependencies set — streamManager is nil

	// We can't actually call InitializeAndPrompt without a stream because
	// the client's sendStreamRequest will fail. But we can verify the code path
	// doesn't panic when streamManager is nil.
	mock := newMockAgentServer(t)
	defer mock.Close()

	client := createTestClient(t, mock.server.URL)
	defer client.Close()

	execution := &AgentExecution{
		ID:            "test-exec",
		TaskID:        "test-task",
		SessionID:     "test-session",
		WorkspacePath: "/workspace",
		agentctl:      client,
		promptDoneCh:  make(chan PromptCompletionSignal, 1),
	}

	agentConfig := &testAgent{
		id:      "test-agent",
		enabled: true,
		runtimeConfig: &agents.RuntimeConfig{
			Cmd:            agents.NewCommand("test-agent"),
			Protocol:       agent.ProtocolACP,
			ResourceLimits: agents.ResourceLimits{MemoryMB: 512, CPUCores: 0.5, Timeout: time.Hour},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// This will fail because the stream isn't connected (sendStreamRequest returns error).
	// But it should NOT panic due to nil streamManager.
	err := sm.InitializeAndPrompt(ctx, execution, agentConfig, "", nil, nil, func(executionID string) error {
		return nil
	}, StartModelPolicy{}, "", nil)

	// Expect error because Initialize call over WS will fail (stream not connected)
	if err == nil {
		t.Fatal("expected error when stream is not connected")
	}
}

func TestInitializeSession_CreatesNewSession(t *testing.T) {
	mock := newMockAgentServer(t)
	defer mock.Close()

	log := newSessionTestLogger()
	sm := NewSessionManager(log, make(chan struct{}))

	// Create client and manually connect stream
	client := createTestClient(t, mock.server.URL)
	defer client.Close()

	ctx := context.Background()
	err := client.StreamUpdates(ctx, func(event agentctl.AgentEvent) {}, nil, nil)
	if err != nil {
		t.Fatalf("failed to connect stream: %v", err)
	}
	time.Sleep(100 * time.Millisecond) // let goroutine start

	agentConfig := &testAgent{
		id:      "test-agent",
		enabled: true,
		runtimeConfig: &agents.RuntimeConfig{
			Cmd:      agents.NewCommand("test-agent"),
			Protocol: agent.ProtocolACP,
			SessionConfig: agents.SessionConfig{
				NativeSessionResume: false,
			},
			ResourceLimits: agents.ResourceLimits{MemoryMB: 512, CPUCores: 0.5, Timeout: time.Hour},
		},
	}

	execution := &AgentExecution{DeliveryStreamID: "legacy-stream"}
	projectRoots := []string{"/projects/project-1/context", "/repos/api", "/repos/web"}
	result, err := sm.InitializeSessionWithDirectories(ctx, execution, client, agentConfig, "", "/repos/api", nil, projectRoots)
	if err != nil {
		t.Fatalf("InitializeSession failed: %v", err)
	}
	if execution.DeliveryMode != DurableDeliveryLegacy {
		t.Errorf("delivery mode = %q, want %q", execution.DeliveryMode, DurableDeliveryLegacy)
	}

	if result.AgentName != "test-agent" {
		t.Errorf("expected agent name 'test-agent', got %q", result.AgentName)
	}
	if result.SessionID != "test-session-123" {
		t.Errorf("expected session ID 'test-session-123', got %q", result.SessionID)
	}
	grants := mock.getSessionDirectoryGrants()
	if len(grants) != 1 || grants[0].action != "agent.session.new" || !reflect.DeepEqual(grants[0].directories, projectRoots) {
		t.Fatalf("new-session writable roots = %#v, want session/new with %v", grants, projectRoots)
	}
}

func TestIsMethodNotFoundErr(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{
			name:     "matching JSON-RPC method not found code",
			err:      fmt.Errorf("wrapped: %w", &acp.RequestError{Code: -32601, Message: "Method not found"}),
			expected: true,
		},
		{
			name:     "non-matching JSON-RPC code",
			err:      fmt.Errorf("wrapped: %w", &acp.RequestError{Code: -32600, Message: "Invalid Request"}),
			expected: false,
		},
		{
			name:     "non-RequestError error",
			err:      fmt.Errorf("some other error"),
			expected: false,
		},
		{
			name:     "nil error",
			err:      nil,
			expected: false,
		},
		{
			name:     "direct RequestError with method not found code",
			err:      &acp.RequestError{Code: -32601, Message: "Method not found"},
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isMethodNotFoundErr(tt.err)
			if got != tt.expected {
				t.Errorf("isMethodNotFoundErr(%v) = %v, want %v", tt.err, got, tt.expected)
			}
		})
	}
}

func TestIsTransportDeadErr(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{
			name:     "peer disconnected before response",
			err:      fmt.Errorf("session/load failed: %w", fmt.Errorf("peer disconnected before response")),
			expected: true,
		},
		{
			name:     "peer disconnected while waiting for pre-response notifications",
			err:      fmt.Errorf("peer disconnected while waiting for pre-response notifications"),
			expected: true,
		},
		{
			name:     "connection closed cause",
			err:      fmt.Errorf("load session failed: connection closed"),
			expected: true,
		},
		{
			name:     "notification queue overflow",
			err:      fmt.Errorf("load session failed: notification queue overflow"),
			expected: true,
		},
		{
			name:     "context canceled",
			err:      context.Canceled,
			expected: true,
		},
		{
			name:     "context deadline exceeded wrapped",
			err:      fmt.Errorf("load session failed: %w", context.DeadlineExceeded),
			expected: true,
		},
		{
			name:     "method not found is not transport-dead",
			err:      &acp.RequestError{Code: -32601, Message: "Method not found"},
			expected: false,
		},
		{
			name:     "session unknown is not transport-dead",
			err:      &acp.RequestError{Code: -32002, Message: "Resource not found"},
			expected: false,
		},
		{
			name:     "nil error",
			err:      nil,
			expected: false,
		},
		{
			name:     "unrelated error",
			err:      fmt.Errorf("some other failure"),
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isTransportDeadErr(tt.err)
			if got != tt.expected {
				t.Errorf("isTransportDeadErr(%v) = %v, want %v", tt.err, got, tt.expected)
			}
		})
	}
}

func TestInitializeSession_LoadsExistingSession(t *testing.T) {
	mock := newMockAgentServer(t)
	defer mock.Close()

	log := newSessionTestLogger()
	sm := NewSessionManager(log, make(chan struct{}))

	client := createTestClient(t, mock.server.URL)
	defer client.Close()

	ctx := context.Background()
	err := client.StreamUpdates(ctx, func(event agentctl.AgentEvent) {}, nil, nil)
	if err != nil {
		t.Fatalf("failed to connect stream: %v", err)
	}
	time.Sleep(100 * time.Millisecond)

	agentConfig := &testAgent{
		id:      "test-agent",
		enabled: true,
		runtimeConfig: &agents.RuntimeConfig{
			Cmd:      agents.NewCommand("test-agent"),
			Protocol: agent.ProtocolACP,
			SessionConfig: agents.SessionConfig{
				NativeSessionResume: true,
			},
			ResourceLimits: agents.ResourceLimits{MemoryMB: 512, CPUCores: 0.5, Timeout: time.Hour},
		},
	}

	projectRoots := []string{"/projects/project-1/context", "/repos/api", "/repos/web"}
	result, err := sm.InitializeSessionWithDirectories(ctx, nil, client, agentConfig, "existing-session", "/repos/api", nil, projectRoots)
	if err != nil {
		t.Fatalf("InitializeSession failed: %v", err)
	}

	if result.SessionID != "existing-session" {
		t.Errorf("expected session ID 'existing-session', got %q", result.SessionID)
	}

	// Verify that session.load was called (not session.new)
	actions := mock.getActionLog()
	hasLoad := false
	hasNew := false
	for _, a := range actions {
		if a == "agent.session.load" {
			hasLoad = true
		}
		if a == "agent.session.new" {
			hasNew = true
		}
	}
	if !hasLoad {
		t.Error("expected agent.session.load to be called")
	}
	grants := mock.getSessionDirectoryGrants()
	if len(grants) != 1 || grants[0].action != "agent.session.load" || !reflect.DeepEqual(grants[0].directories, projectRoots) {
		t.Fatalf("resumed-session writable roots = %#v, want session/load with %v", grants, projectRoots)
	}
	if hasNew {
		t.Error("did not expect agent.session.new to be called when loading existing session")
	}
}

// waitForWSConnected blocks until the mock's agent stream WebSocket has accepted
// a connection. Avoids racing the goroutine that StreamUpdates spawns to maintain
// the WS, per CLAUDE.md preference for channel-based sync over time.Sleep.
func waitForWSConnected(t *testing.T, mock *mockAgentServer) {
	t.Helper()
	select {
	case <-mock.wsConnected:
	case <-time.After(2 * time.Second):
		t.Fatal("agent stream did not connect within 2s")
	}
}

func TestSendPrompt_RetriesUntilUpdateStreamReconnects(t *testing.T) {
	mock := newMockAgentServer(t)
	defer mock.Close()
	mock.rejectNextStreamAttempts(1)

	log := newSessionTestLogger()
	stopCh := newTestStopCh(t)
	sm := NewSessionManager(log, stopCh)

	streamMgr := NewStreamManager(log, StreamCallbacks{
		OnAgentEvent: func(execution *AgentExecution, event agentctl.AgentEvent) {},
	}, nil, stopCh)
	cleanupStreamManager(t, stopCh, streamMgr)
	sm.SetDependencies(nil, streamMgr, nil, nil)

	client := createTestClient(t, mock.server.URL)
	defer client.Close()

	execution := &AgentExecution{
		ID:            "test-exec",
		TaskID:        "test-task",
		SessionID:     "test-session",
		WorkspacePath: "/workspace",
		agentctl:      client,
		promptDoneCh:  make(chan PromptCompletionSignal, 1),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	result, err := sm.SendPrompt(ctx, execution, "hello after resume", false, nil, true)
	if err != nil {
		t.Fatalf("SendPrompt should retry after a transient stream reconnect failure: %v", err)
	}
	if result == nil || result.StopReason != PromptStopReasonDispatched {
		t.Fatalf("expected StopReason=%q, got %+v", PromptStopReasonDispatched, result)
	}

	actions := mock.getActionLog()
	if len(actions) != 1 || actions[0] != "agent.prompt" {
		t.Fatalf("expected one prompt after reconnect, got actions: %v", actions)
	}
}

func TestSendPrompt_MapsCancelErrorFromReconnectRetry(t *testing.T) {
	mock := newMockAgentServer(t)
	defer mock.Close()
	mock.handler = func(msg ws.Message) *ws.Message {
		if msg.Action == "agent.prompt" {
			resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "prompt abandoned after cancel", nil)
			return resp
		}
		return mock.defaultHandler(msg)
	}

	log := newSessionTestLogger()
	stopCh := newTestStopCh(t)
	sm := NewSessionManager(log, stopCh)
	streamMgr := NewStreamManager(log, StreamCallbacks{
		OnAgentEvent: func(execution *AgentExecution, event agentctl.AgentEvent) {},
	}, nil, stopCh)
	cleanupStreamManager(t, stopCh, streamMgr)
	sm.SetDependencies(nil, streamMgr, nil, nil)

	client := createTestClient(t, mock.server.URL)
	defer client.Close()
	execution := &AgentExecution{
		ID:           "test-exec",
		TaskID:       "test-task",
		SessionID:    "test-session",
		agentctl:     client,
		promptDoneCh: make(chan PromptCompletionSignal, 1),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := sm.SendPrompt(ctx, execution, "hello after cancel", false, nil, true)
	if !errors.Is(err, ErrCancelEscalated) {
		t.Fatalf("retry-side cancel release must map to ErrCancelEscalated, got: %v", err)
	}
}

// TestSendPrompt_DispatchOnlyReturnsWithoutWaiting verifies that dispatch-only
// mode returns immediately after agentctl.Prompt succeeds, without blocking on
// the agent's complete event. This is what message_task_kandev relies on so the
// MCP tool call doesn't hang for the duration of the target's turn.
func TestSendPrompt_DispatchOnlyReturnsWithoutWaiting(t *testing.T) {
	mock := newMockAgentServer(t)
	defer mock.Close()

	log := newSessionTestLogger()
	sm := NewSessionManager(log, make(chan struct{}))

	client := createTestClient(t, mock.server.URL)
	defer client.Close()

	// Stream must be connected before SendPrompt — agentctl.Prompt sends through it.
	ctx := context.Background()
	if err := client.StreamUpdates(ctx, func(event agentctl.AgentEvent) {}, nil, nil); err != nil {
		t.Fatalf("failed to connect stream: %v", err)
	}
	waitForWSConnected(t, mock)

	execution := &AgentExecution{
		ID:            "test-exec",
		TaskID:        "test-task",
		SessionID:     "test-session",
		WorkspacePath: "/workspace",
		agentctl:      client,
		// Buffered chan but nothing will ever publish to it during this test —
		// dispatch-only must not wait on it.
		promptDoneCh: make(chan PromptCompletionSignal, 1),
	}

	done := make(chan struct {
		result *PromptResult
		err    error
	}, 1)
	go func() {
		result, err := sm.SendPrompt(ctx, execution, "hello", false, nil, true)
		done <- struct {
			result *PromptResult
			err    error
		}{result, err}
	}()

	select {
	case got := <-done:
		if got.err != nil {
			t.Fatalf("SendPrompt(dispatchOnly) returned error: %v", got.err)
		}
		if got.result == nil || got.result.StopReason != PromptStopReasonDispatched {
			t.Fatalf("expected StopReason=%q, got %+v", PromptStopReasonDispatched, got.result)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("SendPrompt(dispatchOnly=true) blocked waiting for completion signal")
	}
}

func TestSendPrompt_PersistsPartialAssistantHistoryBeforeReset(t *testing.T) {
	mock := newMockAgentServer(t)
	t.Cleanup(mock.Close)

	log := newSessionTestLogger()
	history, err := NewSessionHistoryManager(t.TempDir(), "", log)
	if err != nil {
		t.Fatalf("create history manager: %v", err)
	}
	sm := NewSessionManager(log, make(chan struct{}))
	sm.SetDependencies(nil, nil, nil, history)

	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	ctx := context.Background()
	if err := client.StreamUpdates(ctx, func(agentctl.AgentEvent) {}, nil, nil); err != nil {
		t.Fatalf("connect stream: %v", err)
	}
	waitForWSConnected(t, mock)

	execution := &AgentExecution{
		ID:             "test-exec",
		TaskID:         "test-task",
		SessionID:      "test-session",
		WorkspacePath:  "/workspace",
		Status:         v1.AgentStatusReady,
		agentctl:       client,
		promptDoneCh:   make(chan PromptCompletionSignal, 1),
		historyEnabled: true,
	}
	execution.assistantHistoryBuffer.WriteString("partial prior response")

	if _, err := sm.SendPrompt(ctx, execution, "next prompt", true, nil, true); err != nil {
		t.Fatalf("SendPrompt: %v", err)
	}

	entries, err := history.ReadHistory(execution.SessionID)
	if err != nil {
		t.Fatalf("read history: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("history entry count = %d, want assistant then user: %+v", len(entries), entries)
	}
	if entries[0].Type != "agent_message" || entries[0].Content != "partial prior response" {
		t.Fatalf("first history entry = %+v, want partial assistant response", entries[0])
	}
	if entries[1].Type != "user_message" || entries[1].Content != "next prompt" {
		t.Fatalf("second history entry = %+v, want next user prompt", entries[1])
	}
	if execution.assistantHistoryBuffer.Len() != 0 {
		t.Fatal("assistant history buffer was not reset after prompt dispatch")
	}
}

func TestSendPrompt_DispatchOnlyBlocksNextPromptUntilItsCompletion(t *testing.T) {
	mock := newMockAgentServer(t)
	defer mock.Close()

	firstPromptSeen := make(chan struct{})
	secondPromptSeen := make(chan struct{})
	var promptCount int
	mock.handler = func(msg ws.Message) *ws.Message {
		if msg.Action == "agent.prompt" {
			promptCount++
			switch promptCount {
			case 1:
				close(firstPromptSeen)
			case 2:
				close(secondPromptSeen)
			}
		}
		return mock.defaultHandler(msg)
	}

	sm := NewSessionManager(newSessionTestLogger(), make(chan struct{}))
	client := createTestClient(t, mock.server.URL)
	defer client.Close()
	ctx := context.Background()
	if err := client.StreamUpdates(ctx, func(event agentctl.AgentEvent) {}, nil, nil); err != nil {
		t.Fatalf("failed to connect stream: %v", err)
	}
	waitForWSConnected(t, mock)

	execution := &AgentExecution{
		ID:           "test-exec",
		TaskID:       "test-task",
		SessionID:    "test-session",
		agentctl:     client,
		promptDoneCh: make(chan PromptCompletionSignal, 1),
	}
	if _, err := sm.SendPrompt(ctx, execution, "first", false, nil, true); err != nil {
		t.Fatalf("dispatch-only prompt failed: %v", err)
	}
	select {
	case <-firstPromptSeen:
	case <-time.After(2 * time.Second):
		t.Fatal("first prompt did not reach agentctl")
	}

	result := make(chan error, 1)
	go func() {
		_, err := sm.SendPrompt(ctx, execution, "second", false, nil, false)
		result <- err
	}()

	select {
	case <-secondPromptSeen:
		t.Fatal("second prompt reached agentctl before the dispatch-only turn completed")
	case <-time.After(100 * time.Millisecond):
	}

	execution.promptDoneCh <- PromptCompletionSignal{
		StopReason:       "first-complete",
		PromptGeneration: execution.promptGenerationSnapshot(),
	}
	select {
	case <-secondPromptSeen:
	case <-time.After(2 * time.Second):
		t.Fatal("second prompt did not reach agentctl after the dispatch-only turn completed")
	}
	execution.promptDoneCh <- PromptCompletionSignal{
		StopReason:       "second-complete",
		PromptGeneration: execution.promptGenerationSnapshot(),
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("second prompt failed: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("second prompt did not return")
	}
}

func TestSendPromptWithDispatchCallback_NotifiesBeforeCompletion(t *testing.T) {
	mock := newMockAgentServer(t)
	defer mock.Close()

	sm := NewSessionManager(newSessionTestLogger(), make(chan struct{}))
	client := createTestClient(t, mock.server.URL)
	defer client.Close()
	ctx := context.Background()
	if err := client.StreamUpdates(ctx, func(event agentctl.AgentEvent) {}, nil, nil); err != nil {
		t.Fatalf("failed to connect stream: %v", err)
	}
	waitForWSConnected(t, mock)

	execution := &AgentExecution{
		ID:           "test-exec",
		TaskID:       "test-task",
		SessionID:    "test-session",
		agentctl:     client,
		promptDoneCh: make(chan PromptCompletionSignal, 1),
	}
	dispatched := make(chan struct{})
	result := make(chan error, 1)
	go func() {
		_, err := sm.SendPromptWithDispatchCallback(
			ctx, execution, "hello", false, nil, false, func() { close(dispatched) },
		)
		result <- err
	}()

	select {
	case <-dispatched:
	case <-time.After(2 * time.Second):
		t.Fatal("dispatch callback was not invoked after agentctl accepted the prompt")
	}
	select {
	case err := <-result:
		t.Fatalf("SendPrompt returned before completion: %v", err)
	default:
	}

	execution.promptDoneCh <- PromptCompletionSignal{
		StopReason: "complete", PromptGeneration: execution.promptGenerationSnapshot(),
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("SendPrompt returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("SendPrompt did not return after completion")
	}
}

func TestSendPrompt_AdvancesGenerationForEveryDispatch(t *testing.T) {
	mock := newMockAgentServer(t)
	t.Cleanup(mock.Close)

	log := newSessionTestLogger()
	sm := NewSessionManager(log, make(chan struct{}))
	store := NewExecutionStore()
	sm.SetDependencies(nil, nil, store, nil)

	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)

	ctx := context.Background()
	if err := client.StreamUpdates(ctx, func(event agentctl.AgentEvent) {}, nil, nil); err != nil {
		t.Fatalf("failed to connect stream: %v", err)
	}
	waitForWSConnected(t, mock)

	execution := &AgentExecution{
		ID:            "test-exec",
		TaskID:        "test-task",
		SessionID:     "test-session",
		WorkspacePath: "/workspace",
		Status:        v1.AgentStatusRunning,
		agentctl:      client,
		promptDoneCh:  make(chan PromptCompletionSignal, 1),
	}
	if err := store.Add(execution); err != nil {
		t.Fatalf("add execution: %v", err)
	}

	if _, err := sm.SendPrompt(ctx, execution, "initial", false, nil, true); err != nil {
		t.Fatalf("dispatch initial prompt: %v", err)
	}
	if !store.OwnsPromptGeneration(execution.SessionID, execution.ID, 1) {
		t.Fatal("initial prompt must own generation 1 even when execution starts running")
	}
	execution.promptDoneCh <- PromptCompletionSignal{
		StopReason:       "initial-complete",
		PromptGeneration: 1,
	}

	if _, err := sm.SendPrompt(ctx, execution, "replacement", true, nil, true); err != nil {
		t.Fatalf("dispatch replacement prompt: %v", err)
	}
	if !store.OwnsPromptGeneration(execution.SessionID, execution.ID, 2) {
		t.Fatal("replacement prompt must advance generation while execution remains running")
	}
}

// TestSendPrompt_DrainsStaleSignalFromPriorDispatchOnly verifies that a leftover
// completion signal from a previous dispatch-only prompt does not cause the next
// (waiting) SendPrompt to return immediately with a stale result.
func TestSendPrompt_DrainsStaleSignalFromPriorDispatchOnly(t *testing.T) {
	mock := newMockAgentServer(t)
	defer mock.Close()

	log := newSessionTestLogger()
	sm := NewSessionManager(log, make(chan struct{}))

	client := createTestClient(t, mock.server.URL)
	defer client.Close()

	ctx := context.Background()
	if err := client.StreamUpdates(ctx, func(event agentctl.AgentEvent) {}, nil, nil); err != nil {
		t.Fatalf("failed to connect stream: %v", err)
	}
	waitForWSConnected(t, mock)

	execution := &AgentExecution{
		ID:            "test-exec",
		TaskID:        "test-task",
		SessionID:     "test-session",
		WorkspacePath: "/workspace",
		agentctl:      client,
		promptDoneCh:  make(chan PromptCompletionSignal, 1),
	}

	// Pre-load a stale signal as if a prior dispatch-only prompt's completion
	// landed in the buffer after SendPrompt returned.
	execution.promptDoneCh <- PromptCompletionSignal{StopReason: "stale"}

	// Run a normal SendPrompt (waits for completion). It must drain the stale
	// signal and block until a real signal arrives or ctx times out.
	timeoutCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()

	_, err := sm.SendPrompt(timeoutCtx, execution, "hello", false, nil, false)
	if err == nil {
		t.Fatal("expected SendPrompt to block until ctx timeout, but it returned immediately (stale signal not drained)")
	}
	if !strings.Contains(err.Error(), context.DeadlineExceeded.Error()) {
		t.Fatalf("expected deadline exceeded error, got: %v", err)
	}
}

func TestSendPrompt_SerializesCompletionWaitersPerExecution(t *testing.T) {
	mock := newMockAgentServer(t)
	defer mock.Close()

	firstPromptSeen := make(chan struct{})
	secondPromptSeen := make(chan struct{})
	var promptCount int
	mock.handler = func(msg ws.Message) *ws.Message {
		if msg.Action == "agent.prompt" {
			promptCount++
			switch promptCount {
			case 1:
				close(firstPromptSeen)
			case 2:
				close(secondPromptSeen)
			}
		}
		return mock.defaultHandler(msg)
	}

	log := newSessionTestLogger()
	sm := NewSessionManager(log, make(chan struct{}))
	client := createTestClient(t, mock.server.URL)
	defer client.Close()

	ctx := context.Background()
	if err := client.StreamUpdates(ctx, func(event agentctl.AgentEvent) {}, nil, nil); err != nil {
		t.Fatalf("failed to connect stream: %v", err)
	}
	waitForWSConnected(t, mock)

	execution := &AgentExecution{
		ID:           "test-exec",
		TaskID:       "test-task",
		SessionID:    "test-session",
		agentctl:     client,
		promptDoneCh: make(chan PromptCompletionSignal, 1),
	}
	results := make(chan error, 2)
	go func() {
		_, err := sm.SendPrompt(ctx, execution, "first", false, nil, false)
		results <- err
	}()

	select {
	case <-firstPromptSeen:
	case <-time.After(2 * time.Second):
		t.Fatal("first prompt did not reach agentctl")
	}

	go func() {
		_, err := sm.SendPrompt(ctx, execution, "second", false, nil, false)
		results <- err
	}()

	secondArrivedBeforeFirstCompleted := false
	select {
	case <-secondPromptSeen:
		secondArrivedBeforeFirstCompleted = true
	case <-time.After(100 * time.Millisecond):
	}

	execution.promptDoneCh <- PromptCompletionSignal{
		StopReason: "first-complete", PromptGeneration: execution.promptGenerationSnapshot(),
	}
	select {
	case <-secondPromptSeen:
	case <-time.After(2 * time.Second):
		t.Fatal("second prompt did not reach agentctl after first completion")
	}
	execution.promptDoneCh <- PromptCompletionSignal{
		StopReason: "second-complete", PromptGeneration: execution.promptGenerationSnapshot(),
	}

	for range 2 {
		select {
		case err := <-results:
			if err != nil {
				t.Fatalf("SendPrompt returned error: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("SendPrompt did not return")
		}
	}

	if secondArrivedBeforeFirstCompleted {
		t.Fatal("second prompt reached agentctl before the first completion was correlated")
	}
}

func TestSendPrompt_AuthoritativeHandoffReleasesNextGeneration(t *testing.T) {
	mock := newMockAgentServer(t)
	t.Cleanup(mock.Close)

	firstPromptSeen := make(chan struct{})
	secondPromptSeen := make(chan struct{})
	var promptCount int
	mock.handler = func(msg ws.Message) *ws.Message {
		if msg.Action == "agent.prompt" {
			promptCount++
			switch promptCount {
			case 1:
				close(firstPromptSeen)
			case 2:
				close(secondPromptSeen)
			}
		}
		return mock.defaultHandler(msg)
	}

	mgr, eventBus := createTestManagerWithTracking()
	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	if err := client.StreamUpdates(ctx, func(agentctl.AgentEvent) {}, nil, nil); err != nil {
		t.Fatalf("connect stream: %v", err)
	}
	waitForWSConnected(t, mock)

	execution := createTestExecution("exec-handoff", "task-handoff", "session-handoff")
	execution.agentctl = client
	if err := mgr.executionStore.Add(execution); err != nil {
		t.Fatalf("add execution: %v", err)
	}

	firstResult := make(chan error, 1)
	go func() {
		_, err := mgr.sessionManager.SendPrompt(ctx, execution, "first", false, nil, false)
		firstResult <- err
	}()
	select {
	case <-firstPromptSeen:
	case <-time.After(2 * time.Second):
		t.Fatal("first prompt did not reach agentctl")
	}

	mgr.handleAgentEvent(execution, agentctl.AgentEvent{
		Type:             streams.EventTypeMessageChunk,
		Text:             "parent answer",
		PromptGeneration: 1,
	})

	secondResult := make(chan error, 1)
	go func() {
		_, err := mgr.sessionManager.SendPrompt(ctx, execution, "second", false, nil, false)
		secondResult <- err
	}()
	select {
	case <-secondPromptSeen:
		t.Fatal("second prompt reached agentctl before foreground handoff")
	case <-time.After(50 * time.Millisecond):
	}

	mgr.handleAgentEvent(execution, agentctl.AgentEvent{
		Type:             streams.EventTypeForegroundIdle,
		PromptGeneration: 1,
		Data:             map[string]any{streams.AgentEventDataPromptHandoff: true},
	})

	select {
	case err := <-firstResult:
		if err != nil {
			t.Fatalf("first prompt handoff returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("foreground handoff did not release the first lifecycle waiter")
	}
	select {
	case <-secondPromptSeen:
	case <-time.After(2 * time.Second):
		t.Fatal("second prompt did not reach agentctl after foreground handoff")
	}

	// The original bridge RPC can return only after the follow-up echo. Its late
	// result must not complete or reset generation 2.
	mgr.handleAgentEvent(execution, agentctl.AgentEvent{
		Type:             streams.EventTypeComplete,
		PromptGeneration: 1,
		Data:             map[string]any{"stop_reason": "end_turn"},
	})
	select {
	case err := <-secondResult:
		t.Fatalf("late generation-1 completion released generation 2: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	if !mgr.executionStore.OwnsPromptGeneration(execution.SessionID, execution.ID, 2) {
		t.Fatal("late original completion replaced generation-2 ownership")
	}

	var streamed string
	for _, event := range eventBus.getStreamEvents() {
		if event.Data != nil && event.Data.Type == "message_streaming" {
			streamed += event.Data.Text
		}
	}
	if streamed != "parent answer" {
		t.Fatalf("streamed handoff boundary = %q, want parent answer", streamed)
	}

	mgr.handleAgentEvent(execution, agentctl.AgentEvent{
		Type:             streams.EventTypeComplete,
		PromptGeneration: 2,
		Data:             map[string]any{"stop_reason": "end_turn"},
	})
	select {
	case err := <-secondResult:
		if err != nil {
			t.Fatalf("second prompt returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("generation-2 completion did not release its waiter")
	}
}

func TestWaitForPromptDone_TreatsPromptAbandonedAfterCancelAsCancelEscalated(t *testing.T) {
	log := newSessionTestLogger()
	sm := NewSessionManager(log, make(chan struct{}))
	execution := &AgentExecution{
		ID:           "test-exec",
		promptDoneCh: make(chan PromptCompletionSignal, 1),
	}
	execution.promptDoneCh <- PromptCompletionSignal{
		IsError: true,
		Error:   "prompt abandoned after cancel",
	}

	_, err := sm.waitForPromptDone(context.Background(), execution, 0)
	if !errors.Is(err, ErrCancelEscalated) {
		t.Fatalf("expected ErrCancelEscalated, got: %v", err)
	}
	if !errors.Is(err, ErrAgentReported) {
		t.Fatalf("expected ErrAgentReported wrapper, got: %v", err)
	}
}

func TestWaitForPromptDone_IgnoresSupersededGenerationSignal(t *testing.T) {
	sm := NewSessionManager(newSessionTestLogger(), make(chan struct{}))
	execution := &AgentExecution{
		ID:           "test-exec",
		promptDoneCh: make(chan PromptCompletionSignal, 2),
	}
	execution.promptDoneCh <- PromptCompletionSignal{
		IsError:          true,
		Error:            "old stream disconnected",
		PromptGeneration: 1,
	}
	execution.promptDoneCh <- PromptCompletionSignal{
		StopReason:       "end_turn",
		PromptGeneration: 2,
	}

	result, err := sm.waitForPromptDone(context.Background(), execution, 2)
	if err != nil {
		t.Fatalf("waitForPromptDone: %v", err)
	}
	if result == nil || result.StopReason != "end_turn" {
		t.Fatalf("result = %+v, want replacement completion", result)
	}
}

func TestWaitForPromptDone_PublishesSingleStall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		eventBus := &MockEventBusWithTracking{}
		sm := NewSessionManager(newSessionTestLogger(), make(chan struct{}))
		sm.eventPublisher = NewEventPublisher(eventBus, newSessionTestLogger())
		execution := &AgentExecution{
			promptGeneration: 7,
			ID:               "test-exec",
			TaskID:           "test-task",
			SessionID:        "test-session",
			promptDoneCh:     make(chan PromptCompletionSignal, 1),
		}
		execution.lastActivityAt = time.Now()

		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		waitResult := make(chan error, 1)
		go func() {
			_, err := sm.waitForPromptDone(ctx, execution, 7)
			waitResult <- err
		}()

		time.Sleep(5 * time.Minute)
		synctest.Wait()
		if got := countPublishedEvents(eventBus, "agent.stalled"); got != 1 {
			t.Fatalf("published stalled events = %d, want 1", got)
		}

		time.Sleep(2 * time.Minute)
		synctest.Wait()
		if got := countPublishedEvents(eventBus, "agent.stalled"); got != 1 {
			t.Fatalf("published stalled events after later checks = %d, want 1", got)
		}

		cancel()
		if err := <-waitResult; !errors.Is(err, context.Canceled) {
			t.Fatalf("waitForPromptDone error = %v, want context canceled", err)
		}
	})
}

// TestWaitForPromptDone_StallPayloadDiscriminatesNeverStarted verifies that
// agentEventSincePrompt (armed false on dispatch, set true only by a genuine
// agent event) is threaded into the published stall payload's NeverStarted
// field: dispatch-only silence reports NeverStarted true, and the same
// execution reports NeverStarted false once a real agent event has recorded
// activity for the current prompt.
func TestWaitForPromptDone_StallPayloadDiscriminatesNeverStarted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		eventBus := &MockEventBusWithTracking{}
		sm := NewSessionManager(newSessionTestLogger(), make(chan struct{}))
		sm.eventPublisher = NewEventPublisher(eventBus, newSessionTestLogger())
		execution := &AgentExecution{
			promptGeneration: 7,
			ID:               "test-exec",
			TaskID:           "test-task",
			SessionID:        "test-session",
			promptDoneCh:     make(chan PromptCompletionSignal, 1),
		}
		// Mirrors sendPrompt's dispatch bump: activity timestamp moves, but the
		// discriminator is armed false because no agent event has arrived yet.
		execution.lastActivityAt = time.Now()
		execution.agentEventSincePrompt = false

		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		waitResult := make(chan error, 1)
		go func() {
			_, err := sm.waitForPromptDone(ctx, execution, 7)
			waitResult <- err
		}()

		time.Sleep(5 * time.Minute)
		synctest.Wait()

		payload := lastStalledPayload(t, eventBus)
		if !payload.NeverStarted {
			t.Fatalf("NeverStarted = false, want true for dispatch-only silence")
		}

		cancel()
		if err := <-waitResult; !errors.Is(err, context.Canceled) {
			t.Fatalf("waitForPromptDone error = %v, want context canceled", err)
		}
	})
}

func TestWaitForPromptDone_StallPayloadReportsRunningAfterAgentEvent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		eventBus := &MockEventBusWithTracking{}
		sm := NewSessionManager(newSessionTestLogger(), make(chan struct{}))
		sm.eventPublisher = NewEventPublisher(eventBus, newSessionTestLogger())
		execution := &AgentExecution{
			promptGeneration: 7,
			ID:               "test-exec",
			TaskID:           "test-task",
			SessionID:        "test-session",
			promptDoneCh:     make(chan PromptCompletionSignal, 1),
			Status:           v1.AgentStatusRunning,
		}
		execution.lastActivityAt = time.Now()
		execution.agentEventSincePrompt = false

		mgr := &Manager{eventPublisher: sm.eventPublisher}
		mgr.recordActivity(execution, agentctl.AgentEvent{Type: "message_chunk"})

		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		waitResult := make(chan error, 1)
		go func() {
			_, err := sm.waitForPromptDone(ctx, execution, 7)
			waitResult <- err
		}()

		time.Sleep(5 * time.Minute)
		synctest.Wait()

		payload := lastStalledPayload(t, eventBus)
		if payload.NeverStarted {
			t.Fatalf("NeverStarted = true, want false once a genuine agent event recorded activity")
		}

		cancel()
		if err := <-waitResult; !errors.Is(err, context.Canceled) {
			t.Fatalf("waitForPromptDone error = %v, want context canceled", err)
		}
	})
}

func lastStalledPayload(t *testing.T, eventBus *MockEventBusWithTracking) AgentStalledPayload {
	t.Helper()
	eventBus.mu.Lock()
	defer eventBus.mu.Unlock()
	for i := len(eventBus.PublishedEvents) - 1; i >= 0; i-- {
		te := eventBus.PublishedEvents[i]
		if te.Subject != "agent.stalled" {
			continue
		}
		payload, ok := te.Event.Data.(AgentStalledPayload)
		if !ok {
			t.Fatalf("agent.stalled event data = %#v, want AgentStalledPayload", te.Event.Data)
		}
		return payload
	}
	t.Fatalf("no agent.stalled event published")
	return AgentStalledPayload{}
}

func countPublishedEvents(eventBus *MockEventBusWithTracking, subject string) int {
	eventBus.mu.Lock()
	defer eventBus.mu.Unlock()
	var count int
	for _, event := range eventBus.PublishedEvents {
		if event.Subject == subject {
			count++
		}
	}
	return count
}

func TestSendPrompt_TriggerTimeCancelReleaseReturnsErrCancelEscalated(t *testing.T) {
	mock := newMockAgentServer(t)
	defer mock.Close()
	mock.handler = func(msg ws.Message) *ws.Message {
		if msg.Action == "agent.prompt" {
			resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "prompt abandoned after cancel", nil)
			return resp
		}
		return mock.defaultHandler(msg)
	}

	log := newSessionTestLogger()
	sm := NewSessionManager(log, make(chan struct{}))

	client := createTestClient(t, mock.server.URL)
	defer client.Close()

	ctx := context.Background()
	if err := client.StreamUpdates(ctx, func(event agentctl.AgentEvent) {}, nil, nil); err != nil {
		t.Fatalf("failed to connect stream: %v", err)
	}
	waitForWSConnected(t, mock)

	execution := &AgentExecution{
		ID:            "test-exec",
		TaskID:        "test-task",
		SessionID:     "test-session",
		WorkspacePath: "/workspace",
		agentctl:      client,
		promptDoneCh:  make(chan PromptCompletionSignal, 1),
	}

	_, err := sm.SendPrompt(ctx, execution, "hello", false, nil, true)
	if !errors.Is(err, ErrCancelEscalated) {
		t.Fatalf("expected ErrCancelEscalated, got: %v", err)
	}
}

// TestBuildEffectivePrompt_DoesNotInjectKandevContextOnResume verifies the
// lifecycle layer no longer wraps follow-up prompts with the Kandev system
// block. The orchestrator wraps the first prompt only; on resume the agent
// CLI's restored conversation already contains it.
func TestBuildEffectivePrompt_DoesNotInjectKandevContextOnResume(t *testing.T) {
	log := newSessionTestLogger()
	sm := NewSessionManager(log, make(chan struct{}))

	execution := &AgentExecution{
		ID:                 "test-exec",
		TaskID:             "test-task",
		SessionID:          "test-session",
		needsResumeContext: true,
	}

	got := sm.buildEffectivePrompt(execution, "follow-up message")
	if strings.Contains(got, "<kandev-system>") {
		t.Fatalf("expected no <kandev-system> wrap on resumed prompt, got %q", got)
	}
	if !execution.resumeContextInjected {
		t.Fatal("expected resumeContextInjected to be set after first call")
	}

	// Second call must be a no-op pass-through.
	got2 := sm.buildEffectivePrompt(execution, "another message")
	if got2 != "another message" {
		t.Fatalf("expected pass-through on second call, got %q", got2)
	}
}
