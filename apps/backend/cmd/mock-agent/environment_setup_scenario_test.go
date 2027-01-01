package main

import (
	"context"
	"reflect"
	"testing"

	mcpclient "github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"
)

func TestPrepareFailureRepairReadsSetupAndProposesOnlyPrepareScript(t *testing.T) {
	var calls []string
	var proposal map[string]any
	server := mcpserver.NewMCPServer("test", "1.0", mcpserver.WithToolCapabilities(true))
	server.AddTool(mcp.NewTool("get_environment_setup_kandev"), func(_ context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		calls = append(calls, "get")
		return mcp.NewToolResultText(`{"prepare_script":"broken script"}`), nil
	})
	server.AddTool(mcp.NewTool("propose_environment_setup_kandev"), func(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		calls = append(calls, "propose")
		proposal = req.GetArguments()
		return mcp.NewToolResultText(`{"status":"awaiting_review"}`), nil
	})
	testServer := mcpserver.NewTestServer(server)
	previousClients := mcpClients
	previousCancels := mcpClientCancels
	mcpClients = make(map[string]*mcpclient.Client)
	mcpClientCancels = make(map[string]context.CancelFunc)
	t.Cleanup(func() {
		closeMCPClients()
		testServer.Close()
		mcpClients = previousClients
		mcpClientCancels = previousCancels
	})

	emitter, _ := newTestEmitter()
	emitter.mcpServers = map[string]mcpServerDef{
		"kandev": {URL: testServer.URL + "/sse", Type: "sse"},
	}
	if !handleEnvironmentSetupPrompt(emitter, environmentPrepareRepairPrompt) {
		t.Fatal("prepare repair prompt was not handled")
	}
	if !reflect.DeepEqual(calls, []string{"get", "propose"}) {
		t.Fatalf("tool calls = %v, want [get propose]", calls)
	}
	wantProposal := map[string]any{
		"summary":        "Prepare script repair",
		"prepare_script": environmentPrepareRepairScript,
	}
	if !reflect.DeepEqual(proposal, wantProposal) {
		t.Fatalf("proposal = %#v, want %#v", proposal, wantProposal)
	}
}
