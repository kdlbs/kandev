package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/server/process"
	"github.com/kandev/kandev/internal/agentctl/types"
	mcpserver "github.com/kandev/kandev/internal/mcp/server"
	ws "github.com/kandev/kandev/pkg/websocket"
)

// connectingAdapter initializes the MCP endpoint it was given, as a provider
// does while creating a conversation.
type connectingAdapter struct {
	mcpCaptureAdapter
	connect func([]types.McpServer)
}

func (a *connectingAdapter) NewSession(ctx context.Context, servers []types.McpServer) (string, error) {
	if a.connect != nil {
		a.connect(servers)
	}
	return a.mcpCaptureAdapter.NewSession(ctx, servers)
}

func TestHandleWSNewSessionReportsWorkflowEndpointConnection(t *testing.T) {
	for _, connects := range []bool{true, false} {
		name := "never connected"
		if connects {
			name = "connected"
		}
		t.Run(name, func(t *testing.T) {
			log := newTestLogger()
			backend := mcpserver.NewChannelBackendClient(log)
			cfg := &config.InstanceConfig{Port: 0, WorkDir: t.TempDir()}
			procMgr := process.NewManager(cfg, log)
			host := mcpserver.New(backend, "session-1", "task-1", cfg.Port, log, "", false, mcpserver.ModeTask)
			s := NewServer(cfg, procMgr, host, nil, log)
			adapter := &connectingAdapter{}
			if connects {
				adapter.connect = func(servers []types.McpServer) { initializeKandevEndpoint(t, s, servers) }
			}
			procMgr.SetAdapterForTest(adapter)

			// The request deadline also bounds the connection wait.
			ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			defer cancel()
			msg, err := ws.NewRequest("req-1", "agent.session.new", NewSessionRequest{
				WorkflowInvocationID: "turn-1", RequireWorkflowEndpointConnected: true,
			})
			require.NoError(t, err)
			response := s.handleWSNewSession(ctx, msg)
			require.Equal(t, ws.MessageTypeResponse, response.Type, string(response.Payload))

			var payload NewSessionResponse
			require.NoError(t, response.ParsePayload(&payload))
			require.True(t, payload.Success)
			require.Equal(t, connects, payload.WorkflowEndpointConnected)
		})
	}
}

func TestHandleWSNewSessionRequiresATurnForEndpointVerification(t *testing.T) {
	s := newTestServer(t)
	s.procMgr.SetAdapterForTest(&mcpCaptureAdapter{})
	msg, err := ws.NewRequest("req-1", "agent.session.new", NewSessionRequest{RequireWorkflowEndpointConnected: true})
	require.NoError(t, err)

	response := s.handleWSNewSession(context.Background(), msg)

	require.Equal(t, ws.MessageTypeError, response.Type)
}

func initializeKandevEndpoint(t *testing.T, s *Server, servers []types.McpServer) {
	t.Helper()
	const body = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"1.0.0"}}}`
	for _, server := range servers {
		if server.Name != kandevMcpServerName || server.Type != mcpTransportHTTP {
			continue
		}
		endpoint, err := url.Parse(server.URL)
		require.NoError(t, err)
		request := httptest.NewRequest(http.MethodPost, endpoint.RequestURI(), strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Accept", "application/json, text/event-stream")
		for key, value := range server.Headers {
			request.Header.Set(key, value)
		}
		recorder := httptest.NewRecorder()
		s.router.ServeHTTP(recorder, request)
		require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
		return
	}
	t.Fatalf("no streamable Kandev endpoint in %v", servers)
}
