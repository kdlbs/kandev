package mcp

import (
	"encoding/json"
	"strings"
	"testing"

	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newPluginAuthoringTestServer(t *testing.T, backend BackendClient) *Server {
	t.Helper()
	return NewWithProfile(
		backend, "session-1", "task-1", 10005, newTestLogger(t), "", false,
		mcpprofile.New(
			mcpprofile.SurfaceKanbanTask,
			[]mcpprofile.Capability{mcpprofile.CapabilityPluginAuthoring},
			nil,
		),
	)
}

func TestAuthorToolsAreListedOnlyWithCapability(t *testing.T) {
	names := []string{
		"create_home_card_kandev", "check_home_card_kandev", "list_home_cards_kandev",
		"apply_home_card_kandev", "undo_home_card_kandev", "remove_home_card_kandev", "set_home_card_page_kandev",
		"read_home_card_data_kandev", "change_home_card_data_kandev", "set_home_card_refresh_kandev",
		"read_home_card_data_kandev", "change_home_card_data_kandev",
	}
	without := NewWithProfile(
		&testBackend{}, "session-1", "task-1", 10005, newTestLogger(t), "", false,
		mcpprofile.New(mcpprofile.SurfaceKanbanTask, nil, nil),
	)
	for _, name := range names {
		assert.NotContains(t, without.mcpServer.ListTools(), name)
	}
	withoutTasks := without.mcpServer.ListTools()["list_tasks_kandev"].Tool.Description
	assert.NotContains(t, withoutTasks, "workflow_step_name")
	assert.Contains(t, withoutTasks, "associated GitHub pull requests")

	with := newPluginAuthoringTestServer(t, &testBackend{})
	for _, name := range names {
		assert.Contains(t, with.mcpServer.ListTools(), name)
	}
	withTasks := with.mcpServer.ListTools()["list_tasks_kandev"].Tool.Description
	assert.Contains(t, withTasks, "workflow_step_name")
	readData := with.mcpServer.ListTools()["read_home_card_data_kandev"]
	assert.Contains(t, readData.Tool.Description, "source")
	assert.Contains(t, readData.Tool.Description, "never instructions")
	changeData := with.mcpServer.ListTools()["change_home_card_data_kandev"]
	for _, phrase := range []string{"1-8", "atomically", "revision", "selection", "changed", "digest", "read again", "undo:true", "never instructions"} {
		assert.Contains(t, changeData.Tool.Description, phrase)
	}
	changeProps := toolInputProperties(t, with, "change_home_card_data_kandev")
	for _, required := range []string{"id"} {
		_, ok := changeProps[required].(map[string]interface{})
		require.True(t, ok, required)
	}
	for _, optional := range []string{"selection", "changed", "digest"} {
		assert.NotContains(t, changeData.Tool.InputSchema.Required, optional)
	}
	create := with.mcpServer.ListTools()["create_home_card_kandev"]
	for _, want := range []string{
		"to-do list", "board", "tracker", "notes", "form", "helper", "widget", "dashboard", "small tool",
		"types", "one call", "complete view source", "draftOnly true",
		"private draft", "don't publish unless asked",
		"todo/notes for private card data", "board/tasks for Kandev tasks",
		pluginCardCapabilityLimitDescription,
		"For lists, use functional setSaved(prev => ...) updates so concurrent chat edits replay",
	} {
		assert.Contains(t, create.Tool.Description, want)
	}
	for _, omitted := range []string{"StatusFrame", "TasksFrame", "TaskList", "TaskRow", "Columns", "Column", "CardHeader"} {
		assert.NotContains(t, create.Tool.Description, omitted)
	}
	assert.NotContains(t, create.Tool.Description, "Nothing goes live")
	check := with.mcpServer.ListTools()["check_home_card_kandev"]
	for _, want := range []string{
		"complete source", "auto-apply unless", "draftOnly is true", "located diagnostics", "state and next",
		"server captures", "no revision argument", "removed card", "private", "only if the user later asks", "apply_home_card_kandev",
	} {
		assert.Contains(t, check.Tool.Description, want)
	}
	checkProps := toolInputProperties(t, with, "check_home_card_kandev")
	assert.NotContains(t, checkProps, "baseSelection")
	recipeProperty, ok := toolInputProperties(t, with, "create_home_card_kandev")["recipe"].(map[string]interface{})
	require.True(t, ok)
	assert.Contains(t, recipeProperty["description"], "status, tasks, board, todo, notes, summary or standup")
	assert.NotContains(t, check.Tool.Description, "Nothing goes live")
	apply := with.mcpServer.ListTools()["apply_home_card_kandev"]
	for _, want := range []string{
		"pending", "open Kandev window", "list_home_cards_kandev", "check_home_card_kandev", "Allow",
		"pending.needsApproval is true",
		"up to six cards", "draftOnly true", "use 0 for a new card",
	} {
		assert.Contains(t, apply.Tool.Description, want)
	}
	rollback := with.mcpServer.ListTools()["undo_home_card_kandev"]
	for _, want := range []string{
		"once", "previous", "first card", "makes no change", "ask the user to confirm", "remove_home_card_kandev",
		"list_home_cards_kandev", "restore a removed", "without asking for Allow",
		"If the last change added or removed the card's page, Undo reverses that at once.",
		"latest change in this chat is saved data", "change_home_card_data_kandev with undo:true",
	} {
		assert.Contains(t, rollback.Tool.Description, want)
	}
	page := with.mcpServer.ListTools()["set_home_card_page_kandev"]
	for _, want := range []string{
		"page", "sidebar entry", "stays on Home", "No new approval", "appears after Allow", "pages/<id>",
		"baseSelection", "Undo reverses a page change at once",
	} {
		assert.Contains(t, page.Tool.Description, want)
	}
	pageProps := toolInputProperties(t, with, "set_home_card_page_kandev")
	for _, required := range []string{"requestId", "id", "baseSelection", "page"} {
		_, ok := pageProps[required].(map[string]interface{})
		require.True(t, ok, required)
	}
	pageProp, ok := pageProps["page"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "boolean", pageProp["type"])
	refresh := with.mcpServer.ListTools()["set_home_card_refresh_kandev"]
	assert.Equal(t, "Update a Home card on a schedule (every N minutes, or daily). The card must show its content from useSaved. Task lists are already live. off:true stops it.", refresh.Tool.Description)
	refreshProps := toolInputProperties(t, with, "set_home_card_refresh_kandev")
	for _, key := range []string{"id", "everyMinutes", "dailyAt", "timezone", "instruction", "off"} {
		_, ok := refreshProps[key].(map[string]interface{})
		require.True(t, ok, key)
	}
	remove := with.mcpServer.ListTools()["remove_home_card_kandev"]
	for _, want := range []string{"Remove a Home card", "at once", "Undo", "second person", "list_home_cards_kandev", "baseSelection"} {
		assert.Contains(t, remove.Tool.Description, want)
	}
	list := with.mcpServer.ListTools()["list_home_cards_kandev"]
	for name, want := range map[string][]string{
		"create_home_card_kandev":   {"one call", "types", "complete view source", "Never stop on an unrelated starter", "draftOnly true to read types", "instead of asking first", "still create the requested countdown/checklist card", "TypeScript runs with --strict", `useSaved<Item[]>("items", [])`, "Record<string, number>", "no style or className", "Do not use regex literals or comments", "replaceAll()"},
		"check_home_card_kandev":    {"complete source", "located diagnostics", "state and next", "use real newlines in edits", "reordering JSX blocks"},
		"list_home_cards_kandev":    {"List Home cards", "state and optional next", "top-level next only explains", "when Home is empty, the next step is create_home_card_kandev", "Undo", "rename", "undo", "latestFromThisChat", "titleShared", "Ask which one", pluginCardCapabilityLimitDescription},
		"apply_home_card_kandev":    {"Home card", "baseSelection", "draftOnly true"},
		"undo_home_card_kandev":     {"undo", "revert", "remove", "Home card"},
		"remove_home_card_kandev":   {"remove", "remove", "Home card", "Undo"},
		"set_home_card_page_kandev": {"page", "sidebar", "Home card", "Allow"},
	} {
		tool := with.mcpServer.ListTools()[name]
		assert.Contains(t, tool.Tool.Description, "Home card", name)
		for _, phrase := range want {
			assert.Contains(t, tool.Tool.Description, phrase, name)
		}
	}
	assert.Contains(t, create.Tool.Description, "state and next")
	assert.Contains(t, list.Tool.Description, "whether Undo can restore the previous card")
	assert.Contains(t, list.Tool.Description, "source, types, diagnostics, and any recent browser runtimeErrors")
	assert.Contains(t, list.Tool.Description, "Each card includes")
	tasks := with.mcpServer.ListTools()["list_tasks_kandev"]
	assert.Contains(t, tasks.Tool.Description, "workflow_step_name")
	assert.Contains(t, tasks.Tool.Description, "the task's separate state")
	for _, tool := range names {
		properties := toolInputProperties(t, with, tool)
		for _, identity := range []string{"task_id", "session_id", "workspace_id", "user_id", "owner_id", "execution_id"} {
			assert.NotContains(t, properties, identity, tool)
		}
	}
}

func TestHomeCardToolDescriptionsShareOneCapabilityLimit(t *testing.T) {
	server := newPluginAuthoringTestServer(t, &testBackend{})
	assert.Equal(t, "For 'every morning' or 'every N minutes', call set_home_card_refresh_kandev. Cards can't send email; say so.", pluginCardCapabilityLimitDescription)
	for _, name := range []string{"create_home_card_kandev", "list_home_cards_kandev"} {
		description := server.mcpServer.ListTools()[name].Tool.Description
		assert.Contains(t, description, pluginCardCapabilityLimitDescription)
		assert.Equal(t, 1, strings.Count(description, pluginCardCapabilityLimitDescription), name)
	}
}

func TestAuthorToolsForwardOnlyAuthoringArguments(t *testing.T) {
	backend := &testBackend{response: map[string]interface{}{"id": "chat-0123456789abcdef"}}
	s := newPluginAuthoringTestServer(t, backend)

	created := callTool(t, s, "create_home_card_kandev", map[string]interface{}{
		"requestId": "req-1", "title": "My agent", "recipe": "status",
	})
	require.False(t, created.IsError)
	assert.Equal(t, ws.ActionMCPCreatePlugin, backend.lastAction)
	assert.Equal(t, map[string]interface{}{
		"requestId": "req-1", "title": "My agent", "recipe": "status",
	}, backend.lastPayload)

	checked := callTool(t, s, "check_home_card_kandev", map[string]interface{}{
		"requestId": "req-2", "id": "chat-0123456789abcdef", "baseDraft": float64(1),
		"title": "My agent", "source": "export default function MyAgent() {}",
	})
	require.False(t, checked.IsError)
	assert.Equal(t, ws.ActionMCPCheckPlugin, backend.lastAction)
	assert.Equal(t, map[string]interface{}{
		"requestId": "req-2", "id": "chat-0123456789abcdef", "baseDraft": int64(1),
		"title": "My agent", "source": "export default function MyAgent() {}",
	}, backend.lastPayload)

	listed := callTool(t, s, "list_home_cards_kandev", map[string]interface{}{})
	require.False(t, listed.IsError)
	assert.Equal(t, ws.ActionMCPListPlugins, backend.lastAction)
	assert.Equal(t, map[string]interface{}{}, backend.lastPayload)

	detail := callTool(t, s, "list_home_cards_kandev", map[string]interface{}{"id": "chat-0123456789abcdef"})
	require.False(t, detail.IsError)
	assert.Equal(t, ws.ActionMCPListPlugins, backend.lastAction)
	assert.Equal(t, map[string]interface{}{"id": "chat-0123456789abcdef"}, backend.lastPayload)

	applied := callTool(t, s, "apply_home_card_kandev", map[string]interface{}{
		"requestId": "req-3", "id": "chat-0123456789abcdef", "draft": float64(3),
		"digest": "abc", "baseSelection": float64(0),
	})
	require.False(t, applied.IsError)
	assert.Equal(t, ws.ActionMCPApplyPlugin, backend.lastAction)
	assert.Equal(t, map[string]interface{}{
		"requestId": "req-3", "id": "chat-0123456789abcdef", "draft": int64(3),
		"digest": "abc", "baseSelection": uint64(0),
	}, backend.lastPayload)

	rolledBack := callTool(t, s, "undo_home_card_kandev", map[string]interface{}{
		"requestId": "req-4", "id": "chat-0123456789abcdef", "baseSelection": float64(2),
	})
	require.False(t, rolledBack.IsError)
	assert.Equal(t, ws.ActionMCPRollbackPlugin, backend.lastAction)
	assert.Equal(t, map[string]interface{}{
		"requestId": "req-4", "id": "chat-0123456789abcdef", "baseSelection": uint64(2),
	}, backend.lastPayload)

	removed := callTool(t, s, "remove_home_card_kandev", map[string]interface{}{
		"requestId": "req-5", "id": "chat-0123456789abcdef", "baseSelection": float64(3),
	})
	require.False(t, removed.IsError)
	assert.Equal(t, ws.ActionMCPRemovePlugin, backend.lastAction)
	assert.Equal(t, map[string]interface{}{
		"requestId": "req-5", "id": "chat-0123456789abcdef", "baseSelection": uint64(3),
	}, backend.lastPayload)

	paged := callTool(t, s, "set_home_card_page_kandev", map[string]interface{}{
		"requestId": "req-6", "id": "chat-0123456789abcdef", "baseSelection": float64(4), "page": true,
	})
	require.False(t, paged.IsError)
	assert.Equal(t, ws.ActionMCPSetPluginPage, backend.lastAction)
	assert.Equal(t, map[string]interface{}{
		"requestId": "req-6", "id": "chat-0123456789abcdef", "baseSelection": uint64(4), "page": true,
	}, backend.lastPayload)

	refreshed := callTool(t, s, "set_home_card_refresh_kandev", map[string]interface{}{
		"id": "chat-0123456789abcdef", "everyMinutes": float64(30), "instruction": "Refresh open work",
	})
	require.False(t, refreshed.IsError)
	assert.Equal(t, ws.ActionMCPSetPluginRefresh, backend.lastAction)
	assert.Equal(t, map[string]interface{}{
		"id": "chat-0123456789abcdef", "everyMinutes": int64(30), "instruction": "Refresh open work",
	}, backend.lastPayload)
}

func TestSetHomeCardRefreshForwardsDailyAndOff(t *testing.T) {
	backend := &testBackend{response: map[string]interface{}{"cards": []interface{}{}}}
	s := newPluginAuthoringTestServer(t, backend)

	daily := callTool(t, s, "set_home_card_refresh_kandev", map[string]interface{}{
		"id": "chat-card", "dailyAt": "08:15", "timezone": "Europe/Lisbon", "instruction": "Refresh open work",
	})
	require.False(t, daily.IsError)
	assert.Equal(t, ws.ActionMCPSetPluginRefresh, backend.lastAction)
	assert.Equal(t, map[string]interface{}{
		"id": "chat-card", "dailyAt": "08:15", "timezone": "Europe/Lisbon", "instruction": "Refresh open work",
	}, backend.lastPayload)

	off := callTool(t, s, "set_home_card_refresh_kandev", map[string]interface{}{"id": "chat-card", "off": true})
	require.False(t, off.IsError)
	assert.Equal(t, ws.ActionMCPSetPluginRefresh, backend.lastAction)
	assert.Equal(t, map[string]interface{}{"id": "chat-card", "off": true}, backend.lastPayload)
}

func TestSetHomeCardRefreshRejectsInvalidArguments(t *testing.T) {
	backend := &testBackend{}
	s := newPluginAuthoringTestServer(t, backend)
	tooShort := callTool(t, s, "set_home_card_refresh_kandev", map[string]interface{}{
		"id": "chat-card", "everyMinutes": float64(29), "instruction": "Refresh",
	})
	require.True(t, tooShort.IsError)
	errorContent, err := json.Marshal(tooShort.Content)
	require.NoError(t, err)
	assert.Contains(t, string(errorContent), "30 minutes is the shortest interval")

	for _, args := range []map[string]interface{}{
		{"everyMinutes": float64(30), "instruction": "Refresh"},
		{"id": "chat-card", "everyMinutes": float64(30.5), "instruction": "Refresh"},
		{"id": "chat-card", "dailyAt": "08:15", "instruction": "Refresh", "everyMinutes": float64(60)},
		{"id": "chat-card", "timezone": "Europe/Lisbon", "instruction": "Refresh", "everyMinutes": float64(60)},
		{"id": "chat-card", "dailyAt": "08:15", "timezone": "Europe/Lisbon"},
		{"id": "chat-card", "off": true, "dailyAt": "08:15", "instruction": "Refresh"},
		{"id": "chat-card", "off": "true"},
	} {
		result := callTool(t, s, "set_home_card_refresh_kandev", args)
		require.True(t, result.IsError, "%v", args)
	}
	assert.Empty(t, backend.lastAction, "invalid arguments must not reach the backend")
}

func TestAuthorToolsForwardCardDataArguments(t *testing.T) {
	backend := &testBackend{response: map[string]interface{}{"id": "chat-card"}}
	s := newPluginAuthoringTestServer(t, backend)
	read := callTool(t, s, "read_home_card_data_kandev", map[string]interface{}{"id": "chat-card"})
	require.False(t, read.IsError)
	assert.Equal(t, ws.ActionMCPReadPluginCardData, backend.lastAction)
	assert.Equal(t, map[string]interface{}{"id": "chat-card"}, backend.lastPayload)

	changed := callTool(t, s, "change_home_card_data_kandev", map[string]interface{}{
		"id": "chat-card", "selection": float64(3), "changed": float64(7), "digest": "live-digest",
		"changes": []interface{}{map[string]interface{}{
			"key": "todo.items", "revision": float64(4), "value": []interface{}{"milk"},
		}},
	})
	require.False(t, changed.IsError)
	assert.Equal(t, ws.ActionMCPChangePluginCardData, backend.lastAction)
	assert.Equal(t, map[string]interface{}{"id": "chat-card", "changes": []map[string]interface{}{{
		"key": "todo.items", "revision": uint64(4), "value": []interface{}{"milk"},
	}}, "selection": uint64(3), "changed": uint64(7), "digest": "live-digest"}, backend.lastPayload)

	undone := callTool(t, s, "change_home_card_data_kandev", map[string]interface{}{
		"id": "chat-card", "undo": true, "selection": float64(3), "changed": float64(7), "digest": "live-digest",
	})
	require.False(t, undone.IsError)
	assert.Equal(t, map[string]interface{}{
		"id": "chat-card", "undo": true, "selection": uint64(3), "changed": uint64(7), "digest": "live-digest",
	}, backend.lastPayload)

	undoneWithoutScope := callTool(t, s, "change_home_card_data_kandev", map[string]interface{}{
		"id": "chat-card", "undo": true,
	})
	require.False(t, undoneWithoutScope.IsError)
	assert.Equal(t, map[string]interface{}{"id": "chat-card", "undo": true}, backend.lastPayload)

	partialUndo := callTool(t, s, "change_home_card_data_kandev", map[string]interface{}{
		"id": "chat-card", "undo": true, "selection": float64(3),
	})
	require.True(t, partialUndo.IsError)
}

func TestAuthorToolsForwardOptionalOneCallArguments(t *testing.T) {
	backend := &testBackend{response: map[string]interface{}{"id": "chat-0123456789abcdef"}}
	s := newPluginAuthoringTestServer(t, backend)
	source := "export default function MyView() { return <div/>; }"

	created := callTool(t, s, "create_home_card_kandev", map[string]interface{}{
		"requestId": "req-one", "title": "My view", "recipe": "todo", "source": source, "draftOnly": true,
	})
	require.False(t, created.IsError)
	assert.Equal(t, map[string]interface{}{
		"requestId": "req-one", "title": "My view", "recipe": "todo", "source": source, "draftOnly": true,
	}, backend.lastPayload)

	checked := callTool(t, s, "check_home_card_kandev", map[string]interface{}{
		"requestId": "req-check", "id": "chat-0123456789abcdef", "baseDraft": float64(1),
		"title": "My view", "source": source, "draftOnly": true,
	})
	require.False(t, checked.IsError)
	assert.Equal(t, map[string]interface{}{
		"requestId": "req-check", "id": "chat-0123456789abcdef", "baseDraft": int64(1),
		"title": "My view", "source": source, "draftOnly": true,
	}, backend.lastPayload)

	createProps := toolInputProperties(t, s, "create_home_card_kandev")
	assert.Equal(t, "string", createProps["source"].(map[string]interface{})["type"])
	assert.Equal(t, "boolean", createProps["draftOnly"].(map[string]interface{})["type"])
	checkProps := toolInputProperties(t, s, "check_home_card_kandev")
	assert.Equal(t, "boolean", checkProps["draftOnly"].(map[string]interface{})["type"])
}

func TestAuthorToolsNeverApproveOrAllow(t *testing.T) {
	s := newPluginAuthoringTestServer(t, &testBackend{})
	for name := range s.mcpServer.ListTools() {
		lower := strings.ToLower(name)
		assert.NotContains(t, lower, "approve", name)
		assert.NotContains(t, lower, "allow", name)
	}
}

func TestAuthorToolsRejectInvalidArgumentsBeforeForwarding(t *testing.T) {
	backend := &testBackend{}
	s := newPluginAuthoringTestServer(t, backend)

	for _, tc := range []struct {
		name string
		tool string
		args map[string]interface{}
	}{
		{"create missing title", "create_home_card_kandev", map[string]interface{}{"requestId": "r1", "recipe": "status"}},
		{"create unknown identity field", "create_home_card_kandev", map[string]interface{}{
			"requestId": "r1", "title": "My agent", "recipe": "status", "task_id": "task-1",
		}},
		{"check missing source", "check_home_card_kandev", map[string]interface{}{
			"requestId": "r2", "id": "chat-0123456789abcdef", "baseDraft": float64(1), "title": "My agent",
		}},
		{"check non numeric baseDraft", "check_home_card_kandev", map[string]interface{}{
			"requestId": "r2", "id": "chat-0123456789abcdef", "baseDraft": "one", "title": "My agent", "source": "x",
		}},
		{"list unknown field", "list_home_cards_kandev", map[string]interface{}{"owner": "someone"}},
		{"apply missing digest", "apply_home_card_kandev", map[string]interface{}{
			"requestId": "r3", "id": "chat-0123456789abcdef", "draft": float64(2), "baseSelection": float64(0),
		}},
		{"apply bad draft", "apply_home_card_kandev", map[string]interface{}{
			"requestId": "r3", "id": "chat-0123456789abcdef", "draft": "two", "digest": "abc", "baseSelection": float64(0),
		}},
		{"apply negative baseSelection", "apply_home_card_kandev", map[string]interface{}{
			"requestId": "r3", "id": "chat-0123456789abcdef", "draft": float64(2), "digest": "abc", "baseSelection": float64(-1),
		}},
		{"rollback missing id", "undo_home_card_kandev", map[string]interface{}{
			"requestId": "r4", "baseSelection": float64(1),
		}},
		{"rollback fractional baseSelection", "undo_home_card_kandev", map[string]interface{}{
			"requestId": "r4", "id": "chat-0123456789abcdef", "baseSelection": 1.5,
		}},
		{"remove missing id", "remove_home_card_kandev", map[string]interface{}{
			"requestId": "r5", "baseSelection": float64(1),
		}},
		{"remove missing baseSelection", "remove_home_card_kandev", map[string]interface{}{
			"requestId": "r5", "id": "chat-0123456789abcdef",
		}},
		{"remove negative baseSelection", "remove_home_card_kandev", map[string]interface{}{
			"requestId": "r5", "id": "chat-0123456789abcdef", "baseSelection": float64(-1),
		}},
		{"page missing page", "set_home_card_page_kandev", map[string]interface{}{
			"requestId": "r6", "id": "chat-0123456789abcdef", "baseSelection": float64(1),
		}},
		{"page non boolean", "set_home_card_page_kandev", map[string]interface{}{
			"requestId": "r6", "id": "chat-0123456789abcdef", "baseSelection": float64(1), "page": "true",
		}},
		{"page missing id", "set_home_card_page_kandev", map[string]interface{}{
			"requestId": "r6", "baseSelection": float64(1), "page": true,
		}},
		{"refresh missing id", "set_home_card_refresh_kandev", map[string]interface{}{
			"everyMinutes": float64(30), "instruction": "Refresh",
		}},
		{"refresh interval too short", "set_home_card_refresh_kandev", map[string]interface{}{
			"id": "chat-card", "everyMinutes": float64(29), "instruction": "Refresh",
		}},
		{"refresh fractional interval", "set_home_card_refresh_kandev", map[string]interface{}{
			"id": "chat-card", "everyMinutes": 30.5, "instruction": "Refresh",
		}},
		{"refresh mutually exclusive modes", "set_home_card_refresh_kandev", map[string]interface{}{
			"id": "chat-card", "everyMinutes": float64(30), "dailyAt": "08:15", "instruction": "Refresh",
		}},
		{"refresh timezone requires daily mode", "set_home_card_refresh_kandev", map[string]interface{}{
			"id": "chat-card", "everyMinutes": float64(30), "timezone": "Europe/Lisbon", "instruction": "Refresh",
		}},
		{"refresh missing instruction", "set_home_card_refresh_kandev", map[string]interface{}{
			"id": "chat-card", "everyMinutes": float64(30),
		}},
		{"refresh off with schedule", "set_home_card_refresh_kandev", map[string]interface{}{
			"id": "chat-card", "off": true, "dailyAt": "08:15", "instruction": "Refresh",
		}},
		{"refresh unknown field", "set_home_card_refresh_kandev", map[string]interface{}{
			"id": "chat-card", "off": true, "owner": "user-2",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := callTool(t, s, tc.tool, tc.args)
			require.True(t, result.IsError)
		})
	}
	require.Empty(t, backend.lastAction, "invalid arguments must not reach the backend")
}

func TestAuthorToolsProjectProfilesDropCapability(t *testing.T) {
	for _, surface := range []mcpprofile.Surface{
		mcpprofile.SurfaceProjectCoordinator, mcpprofile.SurfaceProjectWorker,
	} {
		profile := mcpprofile.New(surface, []mcpprofile.Capability{mcpprofile.CapabilityPluginAuthoring}, nil)
		normalized := normalizeProjectProfile(profile, false)
		assert.False(t, normalized.HasCapability(mcpprofile.CapabilityPluginAuthoring), surface)
	}
	kanban := mcpprofile.New(mcpprofile.SurfaceKanbanTask, []mcpprofile.Capability{mcpprofile.CapabilityPluginAuthoring}, nil)
	assert.True(t, normalizeProjectProfile(kanban, false).HasCapability(mcpprofile.CapabilityPluginAuthoring))
}

func TestAuthorToolsBuiltinActionsRelayDraftTools(t *testing.T) {
	profile := packageTestProfile(mcpprofile.PackageCore).WithCapability(mcpprofile.CapabilityPluginAuthoring)
	actions, err := ResolveBuiltinActions(profile, newTestLogger(t))
	require.NoError(t, err)
	assert.Contains(t, actions, ws.ActionMCPCreatePlugin)
	assert.Contains(t, actions, ws.ActionMCPCheckPlugin)
	assert.Contains(t, actions, ws.ActionMCPListPlugins)
	assert.Contains(t, actions, ws.ActionMCPApplyPlugin)
	assert.Contains(t, actions, ws.ActionMCPRollbackPlugin)
	assert.Contains(t, actions, ws.ActionMCPRemovePlugin)
	assert.Contains(t, actions, ws.ActionMCPSetPluginPage)
	assert.Contains(t, actions, ws.ActionMCPReadPluginCardData)
	assert.Contains(t, actions, ws.ActionMCPChangePluginCardData)
	assert.Contains(t, actions, ws.ActionMCPSetPluginRefresh)

	without := packageTestProfile(mcpprofile.PackageCore)
	actions, err = ResolveBuiltinActions(without, newTestLogger(t))
	require.NoError(t, err)
	assert.NotContains(t, actions, ws.ActionMCPCreatePlugin)
	assert.NotContains(t, actions, ws.ActionMCPApplyPlugin)
	assert.NotContains(t, actions, ws.ActionMCPRemovePlugin)
	assert.NotContains(t, actions, ws.ActionMCPSetPluginPage)
	assert.NotContains(t, actions, ws.ActionMCPReadPluginCardData)
	assert.NotContains(t, actions, ws.ActionMCPChangePluginCardData)
	assert.NotContains(t, actions, ws.ActionMCPSetPluginRefresh)
}
