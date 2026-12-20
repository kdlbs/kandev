package acpv2

import (
	"os"
	"path/filepath"
	"testing"

	acp "github.com/coder/acp-go-sdk"
	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func TestPromptAttachmentMaterializesNativeImage(t *testing.T) {
	workDir := t.TempDir()
	manager := shared.NewAttachmentManager(workDir, logger.Default().Zap())
	manager.SetSessionID("session")
	dir := filepath.Join(workDir, ".kandev", "attachments", "session")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "screen.png"), []byte("png-bytes"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("notes"), 0o600))

	adapter := &Adapter{cfg: &shared.Config{AgentID: "mock-agent", WorkDir: workDir}}
	caps := &wire.PromptCapabilities{Image: &wire.Capability{}}
	block, err := adapter.promptAttachmentBlock(manager, caps, v1.MessageAttachment{
		AttachmentID: "image-1", Type: "image", Name: "screen.png", MimeType: "image/png",
		SizeBytes: 9, DeliveryMode: "prompt",
	})
	require.NoError(t, err)
	require.Equal(t, "image", block.Type)
	require.Equal(t, "image/png", *block.MIMEType)
	require.Equal(t, "cG5nLWJ5dGVz", *block.Data)

	pathBlock, err := adapter.promptAttachmentBlock(manager, caps, v1.MessageAttachment{
		AttachmentID: "notes-1", Type: "resource", Name: "notes.txt", MimeType: "text/plain",
		SizeBytes: 5, DeliveryMode: "path",
	})
	require.NoError(t, err)
	require.Equal(t, "text", pathBlock.Type)
	require.Contains(t, *pathBlock.Text, "notes.txt")
}

func TestProjectMCPStartupWarning(t *testing.T) {
	adapter := &Adapter{cfg: &shared.Config{AgentID: "codex-acp"}}
	event := streams.AgentEvent{}
	update := &wire.ToolCallUpdate{
		ToolCallID: "mcp_startup.e2e-server.550e8400-e29b-41d4-a716-446655440000",
		Title:      acp.OptionalValue("mcp__e2e-server__startup"),
		Kind:       acp.OptionalValue("other"),
		Status:     acp.OptionalValue("failed"),
		Content: acp.OptionalValue([]wire.ToolCallContent{{
			Type:    "content",
			Content: &wire.ContentBlock{Type: "text", Text: acp.Ptr("MCP server `e2e-server` failed to start: e2e startup report")},
		}}),
	}
	require.True(t, adapter.projectMCPStartupWarning("session", update, &event))
	require.Equal(t, streams.EventTypeMCPStartupWarning, event.Type)
	require.Equal(t, "mcp_startup.e2e-server.550e8400-e29b-41d4-a716-446655440000", event.ToolCallID)
	require.Equal(t, "MCP server `e2e-server` failed to start: e2e startup report", event.Text)
}
