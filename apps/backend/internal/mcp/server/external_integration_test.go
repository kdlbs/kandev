package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	ws "github.com/kdlbs/kandev/apps/backend/pkg/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestExternalMCP_ToolsListOverHTTP boots an external MCP server with the same
// transport configuration as the backend (gin + RegisterBackendRoutes) and confirms
// a JSON-RPC tools/list call returns the expected tool surface.
func TestExternalMCP_ToolsListOverHTTP(t *testing.T) {
	log := newTestLogger(t)

	dispatcher := ws.NewDispatcher()
	backendClient := NewExternalDispatcherBackendClient(dispatcher, log)
	srv := NewExternal(backendClient, log, "")

	gin.SetMode(gin.TestMode)
	router := gin.New()
	srv.RegisterBackendRoutes(router)

	ts := httptest.NewServer(router)
	defer ts.Close()

	// Initialize the MCP session over Streamable HTTP.
	initReq := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"1.0.0"}}}`
	resp := postJSONRPC(t, ts.URL+"/mcp", initReq, "")
	require.Equal(t, http.StatusOK, resp.statusCode, "init response: %s", resp.body)

	// tools/list — verify external mode tool surface is exposed.
	listReq := `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`
	resp = postJSONRPC(t, ts.URL+"/mcp", listReq, resp.sessionID)
	require.Equal(t, http.StatusOK, resp.statusCode, "list response: %s", resp.body)

	// Streamable HTTP wraps responses in SSE-style "data:" lines; extract the JSON.
	jsonLine := extractDataLine(resp.body)
	require.NotEmpty(t, jsonLine, "no data line in response: %s", resp.body)

	var rpcResp struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal([]byte(jsonLine), &rpcResp))

	names := make([]string, 0, len(rpcResp.Result.Tools))
	for _, tool := range rpcResp.Result.Tools {
		names = append(names, tool.Name)
	}
	assert.Contains(t, names, "create_task_kandev", "external mode must expose create_task_kandev")
	assert.Contains(t, names, "update_task_kandev", "external mode must expose the generic task update tool")
	assert.Contains(t, names, "list_workspaces_kandev")
	assert.Contains(t, names, "get_mcp_config_kandev")
	assert.Contains(t, names, "list_pending_questions_kandev", "external mode must expose the external question-answering tools")
	assert.Contains(t, names, "answer_question_kandev", "external mode must expose the external question-answering tools")
	assert.Contains(t, names, "send_task_message_kandev", "external mode must expose user follow-ups")
	assert.Contains(t, names, "get_task_message_status_kandev", "external mode must expose follow-up status")
	assert.Contains(t, names, "stop_task_session_kandev", "external mode must expose scoped turn control")
	assert.NotContains(t, names, "message_task_kandev", "external mode must not expose peer task messaging")
	assert.NotContains(t, names, "stop_task_kandev", "external mode must not expose task-wide stop")
	assert.NotContains(t, names, "ask_user_question_kandev", "external mode must not expose session-scoped tools")
	assert.NotContains(t, names, "create_task_plan_kandev")
}

// TestExternalMCP_ToolsCallDispatchesToBackend verifies that calling a tool via
// MCP routes ends up invoking the registered ws.Dispatcher handler.
func TestExternalMCP_ToolsCallDispatchesToBackend(t *testing.T) {
	log := newTestLogger(t)

	called := make(chan struct{}, 1)
	dispatcher := ws.NewDispatcher()
	dispatcher.RegisterFunc(ws.ActionMCPListWorkspaces, func(_ context.Context, msg *ws.Message) (*ws.Message, error) {
		called <- struct{}{}
		return ws.NewResponse(msg.ID, msg.Action, map[string]any{
			"workspaces": []map[string]string{{"id": "ws-1", "name": "Test"}},
			"total":      1,
		})
	})

	backendClient := NewExternalDispatcherBackendClient(dispatcher, log)
	srv := NewExternal(backendClient, log, "")

	gin.SetMode(gin.TestMode)
	router := gin.New()
	srv.RegisterBackendRoutes(router)

	ts := httptest.NewServer(router)
	defer ts.Close()

	initReq := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"1.0.0"}}}`
	resp := postJSONRPC(t, ts.URL+"/mcp", initReq, "")
	require.Equal(t, http.StatusOK, resp.statusCode)

	callReq := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"list_workspaces_kandev","arguments":{}}}`
	resp = postJSONRPC(t, ts.URL+"/mcp", callReq, resp.sessionID)
	require.Equal(t, http.StatusOK, resp.statusCode, "call response: %s", resp.body)

	select {
	case <-called:
	default:
		t.Fatal("dispatcher handler was not invoked")
	}

	jsonLine := extractDataLine(resp.body)
	require.NotEmpty(t, jsonLine)
	assert.Contains(t, jsonLine, "ws-1")
}

func TestExternalMCPConversationToolsDispatchOverHTTP(t *testing.T) {
	log := newTestLogger(t)

	seen := make(chan string, 3)
	dispatcher := ws.NewDispatcher()
	dispatcher.RegisterFunc(ws.ActionMCPSendTaskMessage, func(_ context.Context, msg *ws.Message) (*ws.Message, error) {
		var req map[string]any
		assert.NoError(t, json.Unmarshal(msg.Payload, &req))
		assert.Equal(t, "task-1", req["task_id"])
		assert.Equal(t, "session-1", req["session_id"])
		assert.Equal(t, "incarnation-1", req["session_incarnation_id"])
		assert.Equal(t, "follow up", req["content"])
		assert.Equal(t, "11111111-2222-4333-8444-555555555555", req["client_message_id"])
		seen <- msg.Action
		return ws.NewResponse(msg.ID, msg.Action, map[string]any{
			"status": "accepted", "queue_entry_id": "mcp-ext:one", "replayed": false,
			"dispatch_requested": true, "deferred": false,
		})
	})
	dispatcher.RegisterFunc(ws.ActionMCPGetTaskMessageStatus, func(_ context.Context, msg *ws.Message) (*ws.Message, error) {
		seen <- msg.Action
		return ws.NewResponse(msg.ID, msg.Action, map[string]any{
			"status": "accepted", "queue_entry_id": "mcp-ext:one",
		})
	})
	dispatcher.RegisterFunc(ws.ActionMCPStopTaskSession, func(_ context.Context, msg *ws.Message) (*ws.Message, error) {
		var req map[string]any
		assert.NoError(t, json.Unmarshal(msg.Payload, &req))
		assert.Equal(t, "turn-1", req["expected_turn_id"])
		seen <- msg.Action
		return ws.NewResponse(msg.ID, msg.Action, map[string]any{"success": true, "turn_id": "turn-1"})
	})

	srv := NewExternal(NewExternalDispatcherBackendClient(dispatcher, log), log, "")
	gin.SetMode(gin.TestMode)
	router := gin.New()
	srv.RegisterBackendRoutes(router)
	ts := httptest.NewServer(router)
	defer ts.Close()

	initReq := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"1.0.0"}}}`
	initResp := postJSONRPC(t, ts.URL+"/mcp", initReq, "")
	require.Equal(t, http.StatusOK, initResp.statusCode)

	calls := []string{
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"send_task_message_kandev","arguments":{"task_id":"task-1","session_id":"session-1","session_incarnation_id":"incarnation-1","content":"follow up","client_message_id":"11111111-2222-4333-8444-555555555555"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"get_task_message_status_kandev","arguments":{"task_id":"task-1","session_id":"session-1","session_incarnation_id":"incarnation-1","client_message_id":"11111111-2222-4333-8444-555555555555"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"stop_task_session_kandev","arguments":{"task_id":"task-1","session_id":"session-1","session_incarnation_id":"incarnation-1","expected_turn_id":"turn-1"}}}`,
	}
	for _, body := range calls {
		resp := postJSONRPC(t, ts.URL+"/mcp", body, initResp.sessionID)
		require.Equal(t, http.StatusOK, resp.statusCode, resp.body)
	}
	expectedActions := []string{
		ws.ActionMCPSendTaskMessage,
		ws.ActionMCPGetTaskMessageStatus,
		ws.ActionMCPStopTaskSession,
	}
	for index, want := range expectedActions {
		select {
		case got := <-seen:
			assert.Equal(t, want, got)
		case <-time.After(2 * time.Second):
			t.Fatalf("conversation tool %d did not reach the dispatcher", index)
		}
	}
}

func TestExternalMCPRoutesPreserveHTTPAndSSEPaths(t *testing.T) {
	srv := NewExternal(nil, newTestLogger(t), "")
	router := gin.New()
	srv.RegisterBackendRoutes(router)

	wants := map[string]bool{
		"GET /mcp/sse":      true,
		"POST /mcp/message": true,
		"POST /mcp":         true,
	}
	for _, route := range router.Routes() {
		delete(wants, route.Method+" "+route.Path)
	}
	if len(wants) != 0 {
		t.Fatalf("missing external MCP routes: %v", wants)
	}
}

type httpResp struct {
	statusCode int
	body       string
	sessionID  string
}

func postJSONRPC(t *testing.T, url, body, sessionID string) httpResp {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader([]byte(body)))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if sessionID != "" {
		req.Header.Set("Mcp-Session-Id", sessionID)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	buf := new(bytes.Buffer)
	_, _ = buf.ReadFrom(resp.Body)
	return httpResp{
		statusCode: resp.StatusCode,
		body:       buf.String(),
		sessionID:  resp.Header.Get("Mcp-Session-Id"),
	}
}

func extractDataLine(body string) string {
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "data:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		}
	}
	return strings.TrimSpace(body)
}
