package acp

import (
	"testing"

	acpsdk "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types"
)

// @covers AC-TASKS-STEP-AUTHORITY-001.1
func TestWorkflowOwner(t *testing.T) {
	t.Run("owner-1", testWorkflowOwnerResumePreservesInvocationEndpoint)
}

func testWorkflowOwnerResumePreservesInvocationEndpoint(t *testing.T) {
	adapter, fake := newSessionResumeAdapter(t, true, true)
	const endpoint = "http://localhost:10005/mcp?workflow_invocation_token=opaque-route"
	servers := []types.McpServer{{Name: "kandev", Type: "http", URL: endpoint}}
	if err := adapter.LoadSession(t.Context(), "saved-session", servers); err != nil {
		t.Fatalf("LoadSession: %v", err)
	}
	if fake.resumeRequest.SessionId != acpsdk.SessionId("saved-session") || len(fake.resumeRequest.McpServers) != 1 {
		t.Fatalf("resume request lost session or MCP endpoint: %+v", fake.resumeRequest)
	}
	if got := fake.resumeRequest.McpServers[0].Http.Url; got != endpoint {
		t.Fatalf("resume MCP endpoint = %q, want %q", got, endpoint)
	}
}
