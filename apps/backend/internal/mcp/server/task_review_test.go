package mcp

import (
	"testing"

	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var taskReviewToolNames = []string{"run_code_review_kandev", "set_review_source_kandev", "get_code_review_kandev"}

func newTaskReviewTestServer(t *testing.T, backend BackendClient, capabilities ...mcpprofile.Capability) *Server {
	t.Helper()
	return NewWithProfile(backend, "session-1", "task-1", 10005, newTestLogger(t), "", false,
		mcpprofile.New(mcpprofile.SurfaceKanbanTask, capabilities, nil))
}

func TestTaskReviewTools_RequireCapability(t *testing.T) {
	disabled := newTaskReviewTestServer(t, &testBackend{})
	enabled := newTaskReviewTestServer(t, &testBackend{}, mcpprofile.CapabilityTaskReview)
	for _, name := range taskReviewToolNames {
		assert.NotContains(t, disabled.mcpServer.ListTools(), name)
		assert.Contains(t, enabled.mcpServer.ListTools(), name)
	}
}

func TestTaskReviewTools_ForwardOnlyDocumentedFields(t *testing.T) {
	backend := &testBackend{response: map[string]interface{}{"run": map[string]interface{}{"id": "run-1"}}}
	s := newTaskReviewTestServer(t, backend, mcpprofile.CapabilityTaskReview)

	result := callTool(t, s, "run_code_review_kandev", map[string]interface{}{
		"worktree_path": "/repo/gate-1",
		"base_ref":      "origin/main",
	})

	require.False(t, result.IsError, "%v", result.Content)
	assert.Equal(t, ws.ActionTaskReviewRun, backend.lastAction)
	payload, ok := backend.lastPayload.(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "task-1", payload["task_id"], "the caller's task is the default target")
	assert.Equal(t, "/repo/gate-1", payload["worktree_path"])
	assert.Equal(t, "origin/main", payload["base_ref"])
	assert.NotContains(t, payload, "session_id")

	result = callTool(t, s, "set_review_source_kandev", map[string]interface{}{"clear": true})
	require.False(t, result.IsError)
	assert.Equal(t, ws.ActionTaskReviewSourceSet, backend.lastAction)

	result = callTool(t, s, "get_code_review_kandev", map[string]interface{}{})
	require.False(t, result.IsError)
	assert.Equal(t, ws.ActionTaskReviewGet, backend.lastAction)
}
