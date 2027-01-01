package mcp

import (
	"encoding/json"
	"testing"

	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnvironmentSetupToolRequiresCapability(t *testing.T) {
	withCapability := mcpprofile.New(mcpprofile.SurfaceKanbanTask, []mcpprofile.Capability{mcpprofile.CapabilityEnvironmentSetup}, nil)
	server := NewWithProfile(&testBackend{}, "session-1", "task-1", 10005, newTestLogger(t), "", false, withCapability)
	t.Cleanup(func() { require.NoError(t, server.Close(t.Context())) })
	require.Contains(t, getRegisteredToolNames(server), "propose_environment_setup_kandev")
	require.Contains(t, getRegisteredToolNames(server), "get_environment_setup_kandev")

	withoutCapability := mcpprofile.New(mcpprofile.SurfaceKanbanTask, []mcpprofile.Capability{mcpprofile.CapabilityUserQuestion}, nil)
	plain := NewWithProfile(&testBackend{}, "session-1", "task-1", 10005, newTestLogger(t), "", false, withoutCapability)
	t.Cleanup(func() { require.NoError(t, plain.Close(t.Context())) })
	require.NotContains(t, getRegisteredToolNames(plain), "propose_environment_setup_kandev")
	require.NotContains(t, getRegisteredToolNames(plain), "get_environment_setup_kandev")
}

func TestEnvironmentSetupToolForwardsOwnTaskAndSession(t *testing.T) {
	backend := &testBackend{response: map[string]interface{}{
		"revision_id": "rev-1", "status": "awaiting_review",
	}}
	profile := mcpprofile.New(mcpprofile.SurfaceKanbanTask, []mcpprofile.Capability{mcpprofile.CapabilityEnvironmentSetup}, nil)
	server := NewWithProfile(backend, "session-1", "task-1", 10005, newTestLogger(t), "", false, profile)
	t.Cleanup(func() { require.NoError(t, server.Close(t.Context())) })

	result := callTool(t, server, "propose_environment_setup_kandev", map[string]interface{}{
		"summary":        "Install Go",
		"shared_script":  "mise install go",
		"prepare_script": "mise install node",
		"repositories": []map[string]interface{}{
			{"repository_id": "repo-1", "script": "pnpm install", "check_command": "pnpm test"},
		},
		"required_secrets": []map[string]interface{}{
			{"key": "NPM_TOKEN", "purpose": "Install packages"},
		},
	})
	require.False(t, result.IsError)
	assert.Equal(t, websocket.ActionMCPProposeEnvironmentSetup, backend.lastAction)
	payload, ok := backend.lastPayload.(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "task-1", payload["task_id"])
	assert.Equal(t, "session-1", payload["session_id"])
	assert.Equal(t, "Install Go", payload["summary"])
	assert.Equal(t, "mise install node", payload["prepare_script"])
	data, err := json.Marshal(result.Content)
	require.NoError(t, err)
	assert.Contains(t, string(data), "awaiting_review")
}

func TestEnvironmentSetupToolAllowsPrepareScriptOnlyProposal(t *testing.T) {
	backend := &testBackend{response: map[string]interface{}{"revision_id": "rev-1", "status": "awaiting_review"}}
	profile := mcpprofile.New(mcpprofile.SurfaceKanbanTask, []mcpprofile.Capability{mcpprofile.CapabilityEnvironmentSetup}, nil)
	server := NewWithProfile(backend, "session-1", "task-1", 10005, newTestLogger(t), "", false, profile)
	t.Cleanup(func() { require.NoError(t, server.Close(t.Context())) })
	result := callTool(t, server, "propose_environment_setup_kandev", map[string]interface{}{
		"prepare_script": "echo approved prepare",
	})
	require.False(t, result.IsError)
	payload, ok := backend.lastPayload.(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "echo approved prepare", payload["prepare_script"])
	assert.Nil(t, payload["repositories"])
	assert.Nil(t, payload["required_secrets"])
}

func TestGetEnvironmentSetupToolForwardsOnlyItsSessionIdentity(t *testing.T) {
	backend := &testBackend{response: map[string]interface{}{
		"shared_script": "echo shared", "other_repository_count": 2,
	}}
	profile := mcpprofile.New(mcpprofile.SurfaceKanbanTask, []mcpprofile.Capability{mcpprofile.CapabilityEnvironmentSetup}, nil)
	server := NewWithProfile(backend, "session-1", "task-1", 10005, newTestLogger(t), "", false, profile)
	t.Cleanup(func() { require.NoError(t, server.Close(t.Context())) })

	result := callTool(t, server, "get_environment_setup_kandev", map[string]interface{}{})
	require.False(t, result.IsError)
	assert.Equal(t, "mcp.get_environment_setup", backend.lastAction)
	payload, ok := backend.lastPayload.(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "task-1", payload["task_id"])
	assert.Equal(t, "session-1", payload["session_id"])
	assert.NotContains(t, payload, "profile_id")
}
