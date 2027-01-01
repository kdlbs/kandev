package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/server/process"
	"github.com/kandev/kandev/internal/mcp/plugintools"
	mcpserver "github.com/kandev/kandev/internal/mcp/server"
	ws "github.com/kandev/kandev/pkg/websocket"
	mcpclient "github.com/mark3labs/mcp-go/client"
	mcplib "github.com/mark3labs/mcp-go/mcp"
)

func TestRefreshCatalogRouteAndMCPClientRecoverAfterStreamAttach(t *testing.T) {
	log := newTestLogger()
	cfg := &config.InstanceConfig{
		Port:      0,
		WorkDir:   t.TempDir(),
		AuthToken: "test-control",
		SessionID: "test-session",
	}
	procMgr := process.NewManager(cfg, log)
	backend := newWaitingBackend(t, procMgr)
	mcp := mcpserver.New(backend, cfg.SessionID, "test-task", 0, log, "", false, mcpserver.ModeTask)
	t.Cleanup(func() { _ = mcp.Close(context.Background()) })
	apiServer := NewServer(cfg, procMgr, mcp, backend, log)
	httpServer := httptest.NewServer(apiServer.router)
	t.Cleanup(httpServer.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client, err := mcpclient.NewStreamableHttpClient(httpServer.URL + "/mcp")
	if err != nil {
		t.Fatalf("create MCP client: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	if err := client.Start(ctx); err != nil {
		t.Fatalf("start MCP client: %v", err)
	}
	_, err = client.Initialize(ctx, mcplib.InitializeRequest{Params: mcplib.InitializeParams{
		ProtocolVersion: mcplib.LATEST_PROTOCOL_VERSION,
		ClientInfo:      mcplib.Implementation{Name: "recovery-test", Version: "1"},
	}})
	if err != nil {
		t.Fatalf("initialize MCP client: %v", err)
	}

	streamURL := "ws" + strings.TrimPrefix(httpServer.URL, "http") + "/api/v1/agent/stream"
	streamHeader := http.Header{
		"Authorization":             []string{"Bearer test-control"},
		"X-Kandev-Delivery-Version": []string{"2"},
	}
	conn, _, err := websocket.DefaultDialer.Dial(streamURL, streamHeader)
	if err != nil {
		t.Fatalf("attach backend stream: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	waitForReady(t, procMgr)
	streamDone := make(chan error, 1)
	go func() {
		for {
			_, data, readErr := conn.ReadMessage()
			if readErr != nil {
				streamDone <- readErr
				return
			}
			var request ws.Message
			if decodeErr := json.Unmarshal(data, &request); decodeErr != nil {
				streamDone <- decodeErr
				return
			}
			var payload any
			switch request.Action {
			case ws.ActionMCPListPluginTools:
				payload = plugintools.Snapshot{Generation: "recovery-test", Revision: 1}
			case ws.ActionMCPGetTaskPlan:
				payload = map[string]any{}
			default:
				streamDone <- &unexpectedMCPRecoveryAction{action: request.Action}
				return
			}
			response, responseErr := ws.NewResponse(request.ID, request.Action, payload)
			if responseErr != nil {
				streamDone <- responseErr
				return
			}
			encoded, marshalErr := json.Marshal(response)
			if marshalErr != nil {
				streamDone <- marshalErr
				return
			}
			if writeErr := conn.WriteMessage(websocket.TextMessage, encoded); writeErr != nil {
				streamDone <- writeErr
				return
			}
		}
	}()

	unauthorized, err := http.Post(httpServer.URL+"/api/v1/mcp/refresh-catalog", "", nil)
	if err != nil {
		t.Fatalf("call refresh route without auth: %v", err)
	}
	_ = unauthorized.Body.Close()
	if unauthorized.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated refresh status = %d, want %d", unauthorized.StatusCode, http.StatusUnauthorized)
	}
	refreshRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, httpServer.URL+"/api/v1/mcp/refresh-catalog", nil)
	if err != nil {
		t.Fatalf("create refresh request: %v", err)
	}
	refreshRequest.Header.Set("Authorization", "Bearer test-control")
	refreshResponse, err := http.DefaultClient.Do(refreshRequest)
	if err != nil {
		t.Fatalf("call refresh route: %v", err)
	}
	_ = refreshResponse.Body.Close()
	if refreshResponse.StatusCode != http.StatusOK {
		t.Fatalf("refresh status = %d, want %d", refreshResponse.StatusCode, http.StatusOK)
	}

	list, err := client.ListTools(ctx, mcplib.ListToolsRequest{})
	if err != nil {
		t.Fatalf("list tools after stream attach: %v", err)
	}
	found := false
	for _, tool := range list.Tools {
		if tool.Name == "get_task_plan_kandev" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("tools/list after stream attach did not include get_task_plan_kandev")
	}
	result, err := client.CallTool(ctx, mcplib.CallToolRequest{Params: mcplib.CallToolParams{Name: "get_task_plan_kandev"}})
	if err != nil {
		t.Fatalf("call Kandev tool after stream attach: %v", err)
	}
	if result.IsError || len(result.Content) == 0 {
		t.Fatalf("get_task_plan_kandev result = %+v, want successful content", result)
	}
	if text, ok := result.Content[0].(mcplib.TextContent); !ok || !strings.Contains(text.Text, "No plan exists") {
		t.Fatalf("get_task_plan_kandev result content = %#v, want no-plan response", result.Content)
	}
}

type unexpectedMCPRecoveryAction struct {
	action string
}

func (e *unexpectedMCPRecoveryAction) Error() string {
	return "unexpected MCP recovery action: " + e.action
}
