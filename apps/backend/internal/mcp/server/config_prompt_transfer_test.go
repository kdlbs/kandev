package mcp

import (
	"testing"

	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

// @covers AC-TASKS-SAVED-PROMPT-TRANSFER-004.1
func TestPromptTransferToolsCatalog(t *testing.T) {
	for _, mode := range []string{ModeConfig, ModeExternal, ModeTask, ModeOffice, ModeAutomation} {
		t.Run(mode, func(t *testing.T) {
			s := New(&testBackend{}, "session", "task", 10005, newTestLogger(t), "", false, mode)
			tools := s.mcpServer.ListTools()
			for _, name := range []string{"export_shared_prompts_kandev", "import_shared_prompts_kandev"} {
				tool, ok := tools[name]
				require.Equal(t, mode == ModeConfig || mode == ModeExternal, ok, name)
				if !ok {
					continue
				}
				require.NotEmpty(t, tool.Tool.Description)
				require.False(t, *tool.Tool.Annotations.DestructiveHint)
				require.False(t, *tool.Tool.Annotations.OpenWorldHint)
			}
			if export, ok := tools["export_shared_prompts_kandev"]; ok {
				require.True(t, *export.Tool.Annotations.ReadOnlyHint)
				require.True(t, *export.Tool.Annotations.IdempotentHint)
				require.NotContains(t, export.Tool.InputSchema.Required, "names")
				names, ok := toolInputProperties(t, s, "export_shared_prompts_kandev")["names"].(map[string]interface{})
				require.True(t, ok)
				require.Equal(t, "array", names["type"])
			}
			if importTool, ok := tools["import_shared_prompts_kandev"]; ok {
				require.False(t, *importTool.Tool.Annotations.ReadOnlyHint)
				require.False(t, *importTool.Tool.Annotations.IdempotentHint)
				require.Equal(t, []string{documentArg}, importTool.Tool.InputSchema.Required)
			}
		})
	}
}

// @covers AC-TASKS-SAVED-PROMPT-TRANSFER-004.2
func TestPromptTransferToolsForward(t *testing.T) {
	t.Run("export all", func(t *testing.T) {
		backend := &testBackend{response: map[string]interface{}{"version": 1, "type": "kandev_prompts", "prompts": []interface{}{}}}
		s := newTestServer(t, backend)
		result := callTool(t, s, "export_shared_prompts_kandev", map[string]interface{}{})
		require.False(t, result.IsError)
		require.Equal(t, ws.ActionMCPExportSharedPrompts, backend.lastAction)
		require.Empty(t, backend.lastPayload)
	})
	t.Run("export names", func(t *testing.T) {
		backend := &testBackend{}
		s := newTestServer(t, backend)
		result := callTool(t, s, "export_shared_prompts_kandev", map[string]interface{}{"names": []interface{}{"code-review", "plan"}})
		require.False(t, result.IsError)
		require.Equal(t, ws.ActionMCPExportSharedPrompts, backend.lastAction)
		require.Equal(t, map[string]interface{}{"names": []string{"code-review", "plan"}}, backend.lastPayload)
	})
	t.Run("export rejects non-string names", func(t *testing.T) {
		backend := &testBackend{}
		s := newTestServer(t, backend)
		for _, names := range []interface{}{"code-review", 7, []interface{}{7}, map[string]interface{}{"a": "b"}} {
			backend.lastAction = ""
			require.True(t, callTool(t, s, "export_shared_prompts_kandev", map[string]interface{}{"names": names}).IsError)
			require.Empty(t, backend.lastAction)
		}
	})
	t.Run("import", func(t *testing.T) {
		backend := &testBackend{response: map[string]interface{}{"created": []interface{}{"beta"}, "skipped": []interface{}{}}}
		s := newTestServer(t, backend)
		doc := "version: 1\ntype: kandev_prompts\nprompts:\n  - name: beta\n    content: New\n"
		result := callTool(t, s, "import_shared_prompts_kandev", map[string]interface{}{"document": doc})
		require.False(t, result.IsError)
		require.Equal(t, ws.ActionMCPImportSharedPrompts, backend.lastAction)
		require.Equal(t, map[string]interface{}{documentArg: doc}, backend.lastPayload)
	})
	t.Run("import rejects missing or non-string document", func(t *testing.T) {
		backend := &testBackend{}
		s := newTestServer(t, backend)
		for _, document := range []interface{}{nil, 7, "", "   ", map[string]interface{}{}} {
			backend.lastAction = ""
			require.True(t, callTool(t, s, "import_shared_prompts_kandev", map[string]interface{}{"document": document}).IsError)
			require.Empty(t, backend.lastAction)
		}
		backend.lastAction = ""
		require.True(t, callTool(t, s, "import_shared_prompts_kandev", map[string]interface{}{}).IsError)
		require.Empty(t, backend.lastAction)
	})
}
