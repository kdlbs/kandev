package mcp

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestServerModeExternal_RegistersExternalConversationTools(t *testing.T) {
	log := newTestLogger(t)
	backend := NewChannelBackendClient(log)
	defer backend.Close()

	s := New(backend, "", "", 0, log, "", true, ModeExternal)
	tools := getRegisteredToolNames(s)

	assert.Contains(t, tools, "send_task_message_kandev")
	assert.Contains(t, tools, "get_task_message_status_kandev")
	assert.Contains(t, tools, "stop_task_session_kandev")
	assert.NotContains(t, tools, "message_task_kandev")
	assert.NotContains(t, tools, "stop_task_kandev")

	sendTool := s.mcpServer.ListTools()["send_task_message_kandev"]
	require.NotNil(t, sendTool.Tool.Annotations.DestructiveHint)
	assert.True(t, *sendTool.Tool.Annotations.DestructiveHint,
		"send with interrupt can cancel active work and must advertise destruction")
}

func TestGetTaskConversationActiveTurnIsExternalOnly(t *testing.T) {
	log := newTestLogger(t)
	externalBackend := NewChannelBackendClient(log)
	defer externalBackend.Close()
	external := New(externalBackend, "", "", 0, log, "", true, ModeExternal)
	externalProps := toolInputProperties(t, external, "get_task_conversation_kandev")
	assert.Contains(t, externalProps, "include_active_turn")

	taskBackend := NewChannelBackendClient(log)
	defer taskBackend.Close()
	task := New(taskBackend, "session-1", "task-1", 0, log, "", false, ModeTask)
	taskProps := toolInputProperties(t, task, "get_task_conversation_kandev")
	assert.NotContains(t, taskProps, "include_active_turn")
}
