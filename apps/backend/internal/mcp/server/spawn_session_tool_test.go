package mcp

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSpawnSessionToolDescribesEffectiveAgentProfile(t *testing.T) {
	s := newTaskModeServer(t, &testBackend{}, "task-current")

	tool, ok := s.mcpServer.ListTools()["spawn_session_kandev"]
	require.True(t, ok, "spawn_session_kandev must be registered in task mode")

	description := tool.Tool.Description
	assert.Contains(t, description, "not a native subagent")
	assert.Contains(t, description, "only when the user explicitly requests another Kandev session")
	assert.Contains(t, description, "does not create a task")
	assert.NotContains(t, description, "pair of hands")
	assert.NotContains(t, description, "parallelizable piece")
	assert.Contains(t, description, "agent_profile_id")
	assert.Contains(t, description, "distinct session")
	assert.Contains(t, description, "prepared but never used")
	assert.Contains(t, description, "resolved profile takes precedence over workflow session routing")
	assert.NotContains(t, description, "workflow step may override")
	assert.Contains(t, description, "Returns {task_id, session_id, state, agent_profile_id}")

	name, ok := toolInputProperties(t, s, "spawn_session_kandev")["name"].(map[string]interface{})
	require.True(t, ok)
	assert.Contains(t, name["description"], "without a model prefix")

	profileProperty, ok := toolInputProperties(t, s, "spawn_session_kandev")["agent_profile_id"].(map[string]interface{})
	require.True(t, ok, "agent_profile_id input must be described")
	assert.Contains(t, profileProperty["description"], "takes precedence over workflow profiles")
	assert.Contains(t, profileProperty["description"], "target task")
}
