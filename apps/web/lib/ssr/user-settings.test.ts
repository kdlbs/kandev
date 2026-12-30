import { mapLatestUserSettingsResponse } from "./user-settings";
import type { UserSettingsResponse } from "@/lib/types/http-user-settings";
/* eslint-disable max-lines -- User-settings hydration cases share one contract test file. */

import { describe, it, expect } from "vitest";
import {
  buildCoreFields,
  createDefaultUserSettings,
  mapUserSettingsData,
  mapUserSettingsResponse,
  parseChangesPanelLayout,
  parseLastSeenDisplay,
  parseMessageTimeDisplay,
  parseLspStatusLocation,
  parseStartupPage,
  parseSystemMetricsDisplay,
} from "./user-settings";
import { compareUserSettingsRevisions } from "@/lib/settings/user-settings-revision";
import { workspaceId as toWorkspaceId } from "@/lib/types/ids";
import type { SidebarTaskColorAutomation } from "@/lib/types/http-user-settings";

const UPDATED_AT = "2026-01-01T00:00:00Z";
const DEFAULT_USER_ID = "default-user";

// @covers AC-UI-NAV-HIERARCHY-004.2, AC-UI-NAV-HIERARCHY-004.6
it("ignores older preference responses after a newer settings event", () => {
  const current = { ...createDefaultUserSettings(), revision: 8, sidebarFastActionsEnabled: true };
  expect(
    mapLatestUserSettingsResponse(
      { settings: { revision: 7, sidebar_fast_actions_enabled: false } } as UserSettingsResponse,
      current,
    ),
  ).toBe(current);
});

it("hydrates sidebar presentation defaults and preserves partial updates", () => {
  const fresh = createDefaultUserSettings();
  expect(fresh).toMatchObject({ sidebarFastActionsEnabled: false, sidebarNewTaskStyle: "simple" });
  const legacy = mapUserSettingsData(
    Object.assign(
      {},
      { sidebar_fast_actions_enabled: true, sidebar_new_task_style: "compact" as const },
    ),
    fresh,
  );
  expect(legacy).toMatchObject({ sidebarFastActionsEnabled: true, sidebarNewTaskStyle: "compact" });
  expect(mapUserSettingsData({ app_status_bar_enabled: true }, legacy)).toMatchObject({
    sidebarFastActionsEnabled: true,
    sidebarNewTaskStyle: "compact",
  });
  expect(
    mapUserSettingsData(Object.assign({}, { sidebar_fast_actions_enabled: false }), legacy),
  ).toMatchObject({ sidebarFastActionsEnabled: false, sidebarNewTaskStyle: "compact" });
});

// @covers AC-UI-LIST-STEP-GROUPING-001.5
it("hydrates legacy state grouping as workflow step without changing sort", () => {
  const mapped = mapUserSettingsResponse({
    settings: {
      user_id: DEFAULT_USER_ID,
      workspace_id: toWorkspaceId(""),
      repository_ids: [],
      tasks_list_group: "state",
      tasks_list_sort: "title_desc",
      updated_at: UPDATED_AT,
    },
  });
  expect(mapped.tasksListGroup).toBe("workflow_step");
  expect(mapped.tasksListSort).toBe("title_desc");
});

describe("user settings revision ordering", () => {
  it("orders atomic revisions and hydrates the current revision", () => {
    expect(compareUserSettingsRevisions(3, 2)).toBe(1);
    expect(
      mapUserSettingsResponse({
        settings: {
          user_id: DEFAULT_USER_ID,
          workspace_id: toWorkspaceId(""),
          repository_ids: [],
          revision: 42,
          updated_at: UPDATED_AT,
        },
      }).revision,
    ).toBe(42);
  });

  it("does not assign a newer local revision to an unversioned HTTP response", () => {
    const current = { ...mapUserSettingsResponse(null), revision: 3 };
    const result = mapUserSettingsResponse(
      {
        settings: {
          user_id: DEFAULT_USER_ID,
          workspace_id: toWorkspaceId(""),
          repository_ids: [],
          updated_at: UPDATED_AT,
        },
      },
      current,
    );

    expect(result.revision).toBeNull();
  });

  it("hydrates workspace sidebar layouts without dropping their revisions", () => {
    const result = buildCoreFields({
      sidebar_layouts_by_workspace: {
        "workspace-a": {
          version: 1,
          revision: 3,
          nodes: [],
        },
      },
    } as never) as Record<string, unknown>;

    expect(result.sidebarLayoutsByWorkspace).toEqual({
      "workspace-a": { version: 1, revision: 3, nodes: [] },
    });
  });
});

describe("startup page user settings", () => {
  it("normalizes startup page preferences", () => {
    expect(parseStartupPage("threads")).toBe("threads");
    expect(parseStartupPage("last_task")).toBe("last_task");
    expect(parseStartupPage(undefined)).toBe("task_overview");
    expect(parseStartupPage("future_value")).toBe("task_overview");
  });

  // @covers AC-UI-TASK-LISTING-DISPLAY-PREFERENCES-003.3
  it("maps Threads and preserves it when a later settings patch omits startup page", () => {
    const current = mapUserSettingsData({ startup_page: "threads" });
    expect(current.startupPage).toBe("threads");
    expect(mapUserSettingsData({ tasks_list_show_details: true }, current).startupPage).toBe(
      "threads",
    );
  });

  it("defaults startup page and maps the last-task choice", () => {
    expect(mapUserSettingsResponse(null).startupPage).toBe("task_overview");

    const result = mapUserSettingsResponse({
      settings: {
        user_id: DEFAULT_USER_ID,
        workspace_id: toWorkspaceId(""),
        repository_ids: [],
        startup_page: "last_task",
        updated_at: UPDATED_AT,
      },
    });

    expect(result.startupPage).toBe("last_task");
  });
});

describe("Threads saved-view hydration", () => {
  it("provides the canonical view when the backend omits Threads settings", () => {
    const settings = createDefaultUserSettings();
    expect(settings.threadViews).toHaveLength(1);
    expect(settings.threadViews[0]).toMatchObject({
      id: "view-all-threads",
      name: "All threads",
      taskScope: { mode: "all", taskIds: [] },
      sort: { key: "attention", direction: "asc" },
      maxColumns: 5,
      layout: "columns",
      autoHideComposer: false,
    });
    expect(settings.threadActiveViewId).toBe("view-all-threads");
  });

  it("maps Threads views and preserves independent current state for omitted fields", () => {
    const current = createDefaultUserSettings();
    current.threadActiveViewId = "current";
    const result = buildCoreFields(
      {
        thread_views: [
          {
            id: "saved",
            name: "Saved",
            task_scope: { mode: "selected", task_ids: ["task-a"] },
            filters: [],
            sort: { key: "priority", direction: "desc" },
            max_columns: 3,
            layout: "grid",
            auto_hide_composer: true,
          },
        ],
      },
      current,
    );
    expect(result.threadViews[0]).toMatchObject({
      id: "saved",
      taskScope: { mode: "selected", taskIds: ["task-a"] },
      sort: { key: "priority", direction: "desc" },
      maxColumns: 3,
      layout: "grid",
      autoHideComposer: true,
    });
    expect(result.threadActiveViewId).toBe("current");
    expect(buildCoreFields({}, { ...current, ...result }).threadViews).toEqual(result.threadViews);
  });
});

describe("LSP status location hydration", () => {
  it("defaults to toolbar and maps status_bar", () => {
    expect(parseLspStatusLocation(undefined)).toBe("toolbar");
    expect(parseLspStatusLocation("unexpected")).toBe("toolbar");
    expect(parseLspStatusLocation("status_bar")).toBe("status_bar");
    expect(mapUserSettingsResponse(null).lspStatusLocation).toBe("toolbar");

    const result = mapUserSettingsResponse({
      settings: {
        user_id: DEFAULT_USER_ID,
        workspace_id: toWorkspaceId(""),
        repository_ids: [],
        lsp_status_location: "status_bar",
        updated_at: UPDATED_AT,
      },
    });

    expect(result.lspStatusLocation).toBe("status_bar");
  });
});

describe("agent-generated task title defaults", () => {
  it("defaults missing preference to enabled", () => {
    expect(buildCoreFields({}).agentGeneratedTaskTitles).toBe(true);
  });

  it("preserves an explicit disabled preference", () => {
    expect(buildCoreFields({ agent_generated_task_titles: false }).agentGeneratedTaskTitles).toBe(
      false,
    );
  });
});

// @covers AC-UI-IGNORED-FILES-VISIBILITY-001.2
describe("ignored files preference defaults", () => {
  it("defaults Changes off and Files on", () => {
    const fields = buildCoreFields({});
    expect(fields.changesPanelShowIgnored).toBe(false);
    expect(fields.filesPanelShowIgnored).toBe(true);
  });

  it("preserves explicit choices", () => {
    const fields = buildCoreFields({
      changes_panel_show_ignored: true,
      files_panel_show_ignored: false,
    });
    expect(fields.changesPanelShowIgnored).toBe(true);
    expect(fields.filesPanelShowIgnored).toBe(false);
  });
});

// @covers AC-UI-PROMPT-SUGGEST-001.1
describe("prompt suggestion preference defaults", () => {
  it("defaults the switch to disabled", () => {
    expect(buildCoreFields({}).promptSuggestions).toBe(false);
  });

  it("maps explicit values", () => {
    expect(buildCoreFields({ prompt_suggestions: true }).promptSuggestions).toBe(true);
  });
});

describe("agent tab close behavior defaults", () => {
  it("defaults unknown and missing values to delete_session", () => {
    expect(buildCoreFields({}).agentTabCloseBehavior).toBe("delete_session");
    expect(buildCoreFields({ agent_tab_close_behavior: "hide_panel" }).agentTabCloseBehavior).toBe(
      "hide_panel",
    );
    expect(
      buildCoreFields({ agent_tab_close_behavior: "unknown" } as unknown as Parameters<
        typeof buildCoreFields
      >[0]).agentTabCloseBehavior,
    ).toBe("delete_session");
  });
});

describe("app status bar visibility hydration", () => {
  it("defaults missing values to disabled and preserves explicit values", () => {
    const defaults = buildCoreFields({}) as Record<string, unknown>;
    const enabled = buildCoreFields({
      app_status_bar_enabled: true,
    } as unknown as Parameters<typeof buildCoreFields>[0]) as Record<string, unknown>;
    const disabled = buildCoreFields({
      app_status_bar_enabled: false,
    } as unknown as Parameters<typeof buildCoreFields>[0]) as Record<string, unknown>;

    expect(defaults.appStatusBarEnabled).toBe(false);
    expect(enabled.appStatusBarEnabled).toBe(true);
    expect(disabled.appStatusBarEnabled).toBe(false);
  });

  it("preserves the current value when a partial update omits the field", () => {
    const current = {
      ...mapUserSettingsResponse(null),
      appStatusBarEnabled: false,
    } as Parameters<typeof buildCoreFields>[1];

    expect((buildCoreFields({}, current) as Record<string, unknown>).appStatusBarEnabled).toBe(
      false,
    );
  });
});

describe("quick-chat tab order hydration", () => {
  it("maps the per-workspace mixed-tab order and keeps omitted patches unchanged", () => {
    const order = {
      "workspace-a": ["conversation:one", "terminal:one"],
    };
    expect(
      buildCoreFields({ quick_chat_tab_order_by_workspace: order }).quickChatTabOrderByWorkspace,
    ).toEqual(order);

    const current = {
      ...mapUserSettingsResponse(null),
      quickChatTabOrderByWorkspace: order,
    };
    expect(buildCoreFields({}, current).quickChatTabOrderByWorkspace).toEqual(order);
  });
});

describe("session hostname resolution setting hydration", () => {
  it("defaults to disabled, maps explicit values, and preserves omitted updates", () => {
    const defaults = buildCoreFields({}) as Record<string, unknown>;
    const enabled = buildCoreFields({ resolve_session_hostnames: true } as Parameters<
      typeof buildCoreFields
    >[0]) as Record<string, unknown>;
    const current = {
      ...mapUserSettingsResponse(null),
      resolveSessionHostnames: true,
    } as Parameters<typeof buildCoreFields>[1];
    const omitted = buildCoreFields({}, current) as Record<string, unknown>;

    expect(defaults.resolveSessionHostnames).toBe(false);
    expect(enabled.resolveSessionHostnames).toBe(true);
    expect(omitted.resolveSessionHostnames).toBe(true);
  });
});

describe("buildCoreFields", () => {
  it("normalizes the simplified metrics preference and defaults old rows to detailed", () => {
    expect(parseSystemMetricsDisplay({ show_in_topbar: true, simplified: true } as never)).toEqual({
      showInTopbar: true,
      simplified: true,
      sessionVisibility: "active",
      indicator: "icons",
      rings: false,
      values: true,
      sessionDetailsTrigger: "click",
      collectAllSessions: true,
    });
    expect(parseSystemMetricsDisplay(undefined)).toEqual({
      showInTopbar: false,
      simplified: false,
      sessionVisibility: "active",
      indicator: "labels",
      rings: true,
      values: true,
      sessionDetailsTrigger: "click",
      collectAllSessions: true,
    });

    expect(
      parseSystemMetricsDisplay({ session_visibility: "off" } as never).sessionVisibility,
    ).toBe("off");
    const labels = { cpu: "CPU", memory: "", disk: "D" };
    expect(parseSystemMetricsDisplay({ labels } as never).labels).toEqual(labels);
    expect(parseSystemMetricsDisplay({ labels: null } as never).labels).toBeUndefined();
  });

  it("maps portable app status bar order", () => {
    const settings = {
      app_status_bar_order: {
        left_item_ids: ["builtin:connection", "plugin:left"],
        right_item_ids: ["builtin:metrics"],
      },
    } as unknown as Parameters<typeof buildCoreFields>[0];

    expect(buildCoreFields(settings).appStatusBarOrder).toEqual({
      leftItemIds: ["builtin:connection", "plugin:left"],
      rightItemIds: ["builtin:metrics"],
    });
  });

  it("maps terminal_font_family to terminalFontFamily", () => {
    const settings = {
      workspace_id: toWorkspaceId(""),
      workflow_filter_id: "",
      kanban_view_mode: "",
      repository_ids: [],
      preferred_shell: "",
      default_editor_id: "",
      enable_preview_on_click: false,
      chat_submit_key: "cmd_enter",
      review_auto_mark_on_scroll: true,
      show_release_notification: true,
      release_notes_last_seen_version: "",
      saved_layouts: [],
      default_utility_agent_id: "",
      default_utility_model: "",
      keyboard_shortcuts: {},
      terminal_link_behavior: "new_tab",
      terminal_font_family: "JetBrains Mono",
      updated_at: UPDATED_AT,
    } as unknown as Parameters<typeof buildCoreFields>[0];

    const result = buildCoreFields(settings);
    expect(result.terminalFontFamily).toBe("JetBrains Mono");
  });

  it("returns null when terminal_font_family is empty", () => {
    const settings = {
      workspace_id: toWorkspaceId(""),
      workflow_filter_id: "",
      kanban_view_mode: "",
      repository_ids: [],
      preferred_shell: "",
      default_editor_id: "",
      enable_preview_on_click: false,
      chat_submit_key: "cmd_enter",
      review_auto_mark_on_scroll: true,
      show_release_notification: true,
      release_notes_last_seen_version: "",
      saved_layouts: [],
      default_utility_agent_id: "",
      default_utility_model: "",
      keyboard_shortcuts: {},
      terminal_link_behavior: "new_tab",
      terminal_font_family: "",
      updated_at: UPDATED_AT,
    } as unknown as Parameters<typeof buildCoreFields>[0];

    const result = buildCoreFields(settings);
    expect(result.terminalFontFamily).toBeNull();
  });

  it("maps default_utility_agent_profile_id to defaultUtilityAgentProfileId", () => {
    const settings = {
      workspace_id: toWorkspaceId(""),
      repository_ids: [],
      default_utility_agent_profile_id: "profile-1",
      updated_at: UPDATED_AT,
    } as unknown as Parameters<typeof buildCoreFields>[0];

    const result = buildCoreFields(settings);
    expect(result.defaultUtilityAgentProfileId).toBe("profile-1");
  });
});

it("parses the values preference with an on default", () => {
  expect(parseSystemMetricsDisplay({ values: false } as never).values).toBe(false);
  expect(parseSystemMetricsDisplay(undefined).values).toBe(true);
});

it("normalizes indicator, rings and details trigger preferences", () => {
  expect(parseSystemMetricsDisplay({ collect_all_sessions: false } as never)).toMatchObject({
    collectAllSessions: false,
  });
  expect(
    parseSystemMetricsDisplay({
      indicator: "none",
      rings: false,
      values: false,
      session_details_trigger: "hover",
    } as never),
  ).toMatchObject({
    indicator: "none",
    rings: false,
    values: false,
    sessionDetailsTrigger: "hover",
  });
  expect(
    parseSystemMetricsDisplay({
      simplified: false,
      indicator: "icons",
      rings: true,
    } as never),
  ).toMatchObject({ indicator: "icons", rings: true });
});

describe("buildCoreFields task-create last-used mapping", () => {
  it("does not mark an empty task-create last-used object as synced", () => {
    const settings = {
      task_create_last_used: {},
    } as unknown as Parameters<typeof buildCoreFields>[0];

    const result = buildCoreFields(settings);
    expect(result.taskCreateLastUsed).toEqual({
      repositoryId: null,
      branch: null,
      agentProfileId: null,
      executorProfileId: null,
      workflowIdsByWorkspace: {},
      workspaceSourcesByWorkspace: {},
      synced: false,
    });
  });

  it("marks task-create last-used as synced when a field is present", () => {
    const settings = {
      task_create_last_used: {
        repository_id: "repo-1",
      },
    } as unknown as Parameters<typeof buildCoreFields>[0];

    const result = buildCoreFields(settings);
    expect(result.taskCreateLastUsed).toMatchObject({
      repositoryId: "repo-1",
      synced: true,
    });
  });

  it("maps workspace-scoped workflow history and marks it as synced", () => {
    const result = buildCoreFields({
      task_create_last_used: {
        workflow_ids_by_workspace: {
          "workspace-1": "workflow-1",
          "workspace-2": "workflow-2",
        },
      },
    });

    expect(result.taskCreateLastUsed).toEqual({
      repositoryId: null,
      branch: null,
      agentProfileId: null,
      executorProfileId: null,
      workflowIdsByWorkspace: {
        "workspace-1": "workflow-1",
        "workspace-2": "workflow-2",
      },
      workspaceSourcesByWorkspace: {},
      synced: true,
    });
  });
});

describe("Quick Chat remembered setup mapping", () => {
  it("maps bindings and ordered sources while retaining an explicit empty source list", () => {
    const result = buildCoreFields({
      quick_chat_last_used_by_workspace: {
        "workspace-1": {
          agent_profile_id: "agent-1",
          executor_id: "executor-1",
          executor_profile_id: "profile-1",
          workspace_sources: [],
        },
      },
    });

    expect(result.quickChatLastUsedByWorkspace).toEqual({
      "workspace-1": {
        agentProfileId: "agent-1",
        executorId: "executor-1",
        executorProfileId: "profile-1",
        workspaceSources: [],
      },
    });
  });

  it("preserves remembered setup when a partial settings update omits it", () => {
    const current = createDefaultUserSettings();
    current.quickChatLastUsedByWorkspace["workspace-1"] = {
      agentProfileId: "agent-1",
      executorId: "executor-1",
      executorProfileId: "profile-1",
      workspaceSources: [{ kind: "repository", repository_id: "repo-1", base_branch: "main" }],
    };

    expect(
      mapUserSettingsData({ keyboard_shortcuts: {} }, current).quickChatLastUsedByWorkspace,
    ).toEqual(current.quickChatLastUsedByWorkspace);
  });
});

describe("buildTerminalFields via buildCoreFields", () => {
  it("maps terminal_font_size to terminalFontSize", () => {
    const settings = {
      terminal_font_size: 16,
      terminal_font_family: "",
      terminal_link_behavior: "new_tab",
    } as unknown as Parameters<typeof buildCoreFields>[0];

    const result = buildCoreFields(settings);
    expect(result.terminalFontSize).toBe(16);
  });

  it("returns null when terminal_font_size is 0", () => {
    const settings = {
      terminal_font_size: 0,
      terminal_font_family: "",
      terminal_link_behavior: "new_tab",
    } as unknown as Parameters<typeof buildCoreFields>[0];

    const result = buildCoreFields(settings);
    expect(result.terminalFontSize).toBeNull();
  });
});

describe("automatic task-color hydration", () => {
  it("maps the portable automatic task-color rules", () => {
    const automation: SidebarTaskColorAutomation = {
      enabled: true,
      rules: [
        {
          id: "blocked",
          enabled: true,
          condition: { dimension: "task_state", value: "BLOCKED", label: "Blocked" },
          output: { kind: "fixed", color: "red" },
        },
      ],
    };

    const result = mapUserSettingsResponse({
      settings: {
        user_id: DEFAULT_USER_ID,
        workspace_id: toWorkspaceId(""),
        repository_ids: [],
        sidebar_task_color_automation: automation,
        updated_at: UPDATED_AT,
      },
    });

    expect(result.sidebarTaskColorAutomation).toEqual(automation);
  });
});

describe("mapUserSettingsResponse", () => {
  it("maps the portable task-list details preference and defaults it to false", () => {
    expect(mapUserSettingsResponse(null).tasksListShowDetails).toBe(false);

    const result = mapUserSettingsResponse({
      settings: {
        user_id: DEFAULT_USER_ID,
        workspace_id: toWorkspaceId(""),
        repository_ids: [],
        tasks_list_show_details: true,
        updated_at: UPDATED_AT,
      },
    });

    expect(result.tasksListShowDetails).toBe(true);
  });

  it("defaults portable app status bar order to empty arrays", () => {
    expect(mapUserSettingsResponse(null).appStatusBarOrder).toEqual({
      leftItemIds: [],
      rightItemIds: [],
    });
  });

  it("defaults missing and unknown MCP task agent profile preferences", () => {
    const missing = mapUserSettingsResponse(null);
    const unknown = mapUserSettingsResponse({
      settings: {
        user_id: DEFAULT_USER_ID,
        workspace_id: toWorkspaceId(""),
        repository_ids: [],
        mcp_task_agent_profile_default: "unexpected",
        updated_at: UPDATED_AT,
      } as unknown as NonNullable<Parameters<typeof mapUserSettingsResponse>[0]>["settings"],
    });

    expect(missing.mcpTaskAgentProfileDefault).toBe("current_task");
    expect(unknown.mcpTaskAgentProfileDefault).toBe("current_task");
  });

  it("requires archive confirmation when settings are unavailable", () => {
    expect(mapUserSettingsResponse(null).confirmTaskArchive).toBe(true);
  });

  it("preserves an explicitly disabled archive confirmation preference", () => {
    const result = mapUserSettingsResponse({
      settings: {
        user_id: DEFAULT_USER_ID,
        workspace_id: toWorkspaceId(""),
        repository_ids: [],
        confirm_task_archive: false,
        updated_at: UPDATED_AT,
      },
    });

    expect(result.confirmTaskArchive).toBe(false);
  });

  it("returns null terminalFontFamily when response is null", () => {
    const result = mapUserSettingsResponse(null);
    expect(result.terminalFontFamily).toBeNull();
  });

  it("defaults changesPanelLayout to tree when response is null", () => {
    const result = mapUserSettingsResponse(null);
    expect(result.changesPanelLayout).toBe("tree");
  });

  it("maps sidebar active view and draft state", () => {
    const result = mapUserSettingsResponse({
      settings: {
        user_id: DEFAULT_USER_ID,
        workspace_id: toWorkspaceId(""),
        repository_ids: [],
        sidebar_views: [
          {
            id: "all",
            name: "All",
            filters: [],
            sort: { key: "state", direction: "asc" },
            group: "none",
            collapsed_groups: [],
          },
        ],
        sidebar_active_view_id: "all",
        sidebar_draft: {
          base_view_id: "all",
          filters: [],
          sort: { key: "updatedAt", direction: "desc" },
          group: "workflow",
        },
        updated_at: UPDATED_AT,
      },
    });

    expect(result.sidebarActiveViewId).toBe("all");
    expect(result.sidebarDraft).toEqual({
      baseViewId: "all",
      filters: [],
      sort: { key: "updatedAt", direction: "desc" },
      group: "workflow",
      groupIndent: true,
      taskRow: {
        detailsEnabled: true,
        detailOrder: ["relative_time", "repository", "pull_request_number"],
        visibleDetails: ["relative_time", "repository", "pull_request_number"],
        trailing: "git_changes",
      },
    });
  });
});

describe("mapUserSettingsResponse unread divider", () => {
  it("defaults the preference to disabled and preserves explicit enablement", () => {
    const fallback = mapUserSettingsResponse(null) as { unreadDivider?: boolean };
    const disabled = mapUserSettingsResponse({
      settings: {
        user_id: DEFAULT_USER_ID,
        workspace_id: toWorkspaceId(""),
        repository_ids: [],
        unread_divider: true,
        updated_at: UPDATED_AT,
      } as unknown as NonNullable<Parameters<typeof mapUserSettingsResponse>[0]>["settings"],
    }) as { unreadDivider?: boolean };

    expect(fallback.unreadDivider).toBe(false);
    expect(disabled.unreadDivider).toBe(true);
  });
});

describe("mapUserSettingsResponse agent-generated task titles", () => {
  it("defaults the preference on and preserves explicit enablement", () => {
    const fallback = mapUserSettingsResponse(null) as { agentGeneratedTaskTitles?: boolean };
    const enabled = mapUserSettingsResponse({
      settings: {
        user_id: DEFAULT_USER_ID,
        workspace_id: toWorkspaceId(""),
        repository_ids: [],
        agent_generated_task_titles: true,
        updated_at: UPDATED_AT,
      } as unknown as NonNullable<Parameters<typeof mapUserSettingsResponse>[0]>["settings"],
    }) as { agentGeneratedTaskTitles?: boolean };

    expect(fallback.agentGeneratedTaskTitles).toBe(true);
    expect(enabled.agentGeneratedTaskTitles).toBe(true);
  });
});

describe("transcript navigation settings", () => {
  it("uses the requested defaults when settings are unavailable", () => {
    const settings = mapUserSettingsResponse(null);

    expect(settings).toMatchObject({
      showAnchoredPromptBar: false,
      showScrollToLastPrompt: true,
      showScrollToStart: false,
      showTranscriptAutoScrollControl: false,
    });
  });
});

describe("todo list panel setting", () => {
  it("defaults to hidden and preserves an explicit true", () => {
    const fallback = mapUserSettingsResponse(null) as { showTodoListPanel?: boolean };
    const enabled = mapUserSettingsResponse({
      settings: {
        user_id: DEFAULT_USER_ID,
        workspace_id: toWorkspaceId(""),
        repository_ids: [],
        show_todo_list_panel: true,
        updated_at: UPDATED_AT,
      } as unknown as NonNullable<Parameters<typeof mapUserSettingsResponse>[0]>["settings"],
    }) as { showTodoListPanel?: boolean };

    expect(fallback.showTodoListPanel).toBe(false);
    expect(enabled.showTodoListPanel).toBe(true);
  });

  it("defaults the not-empty sub-option to false and preserves an explicit true", () => {
    const fallback = mapUserSettingsResponse(null) as {
      showTodoListPanelOnlyWhenNotEmpty?: boolean;
    };
    const enabled = mapUserSettingsResponse({
      settings: {
        user_id: DEFAULT_USER_ID,
        workspace_id: toWorkspaceId(""),
        repository_ids: [],
        show_todo_list_panel_only_when_not_empty: true,
        updated_at: UPDATED_AT,
      } as unknown as NonNullable<Parameters<typeof mapUserSettingsResponse>[0]>["settings"],
    }) as { showTodoListPanelOnlyWhenNotEmpty?: boolean };

    expect(fallback.showTodoListPanelOnlyWhenNotEmpty).toBe(false);
    expect(enabled.showTodoListPanelOnlyWhenNotEmpty).toBe(true);
  });
});

describe("parseChangesPanelLayout", () => {
  it('returns "tree" for "tree"', () => {
    expect(parseChangesPanelLayout("tree")).toBe("tree");
  });

  it('returns "flat" only for "flat"', () => {
    expect(parseChangesPanelLayout("flat")).toBe("flat");
  });

  it('returns "tree" for undefined or unknown values', () => {
    expect(parseChangesPanelLayout(undefined)).toBe("tree");
    expect(parseChangesPanelLayout("grid")).toBe("tree");
    expect(parseChangesPanelLayout("")).toBe("tree");
  });
});

describe("parseLastSeenDisplay", () => {
  it('returns "relative" for "relative"', () => {
    expect(parseLastSeenDisplay("relative")).toBe("relative");
  });

  it('returns "absolute" for "absolute"', () => {
    expect(parseLastSeenDisplay("absolute")).toBe("absolute");
  });

  it('returns "absolute" for undefined or unknown values', () => {
    expect(parseLastSeenDisplay(undefined)).toBe("absolute");
    expect(parseLastSeenDisplay("grid")).toBe("absolute");
    expect(parseLastSeenDisplay("")).toBe("absolute");
  });
});

describe("last seen display hydration", () => {
  it("defaults to absolute", () => {
    expect(createDefaultUserSettings().lastSeenDisplay).toBe("absolute");
  });

  it("maps a stored relative value", () => {
    const mapped = mapUserSettingsData(
      { last_seen_display: "relative" },
      createDefaultUserSettings(),
    );
    expect(mapped.lastSeenDisplay).toBe("relative");
  });

  it("normalizes unknown stored values to absolute", () => {
    const mapped = mapUserSettingsData(
      { last_seen_display: "garbage" as "absolute" | "relative" },
      createDefaultUserSettings(),
    );
    expect(mapped.lastSeenDisplay).toBe("absolute");
  });

  it("preserves the current value when omitted", () => {
    const current = { ...createDefaultUserSettings(), lastSeenDisplay: "relative" as const };
    const mapped = mapUserSettingsData({}, current);
    expect(mapped.lastSeenDisplay).toBe("relative");
  });
});

describe("message time display hydration", () => {
  it("defaults to relative and normalizes unknown values", () => {
    expect(createDefaultUserSettings().messageTimeDisplay).toBe("relative");
    expect(parseMessageTimeDisplay("absolute_short")).toBe("absolute_short");
    expect(parseMessageTimeDisplay("absolute_long")).toBe("absolute_long");
    expect(parseMessageTimeDisplay("future")).toBe("relative");
  });

  it("maps saved values and preserves the current value when omitted", () => {
    const current = {
      ...createDefaultUserSettings(),
      messageTimeDisplay: "absolute_long" as const,
    };
    expect(
      mapUserSettingsData({ message_time_display: "absolute_short" }, current).messageTimeDisplay,
    ).toBe("absolute_short");
    expect(mapUserSettingsData({}, current).messageTimeDisplay).toBe("absolute_long");
  });
});

describe("auto-hide empty steps preference hydration", () => {
  it("hydrates the canonical workflow-scoped key", () => {
    const mapped = mapUserSettingsData(
      { workflow_ids_with_auto_hide_empty_steps: ["wf-a"] },
      createDefaultUserSettings(),
    );

    expect(mapped.workflowIdsWithAutoHideEmptySteps).toEqual(["wf-a"]);
  });
});

describe("prevent auto-start on open preference", () => {
  it("defaults the missing preference to false", () => {
    expect(buildCoreFields({}).preventAutoStartAgentOnOpen).toBe(false);
    expect(mapUserSettingsResponse(null).preventAutoStartAgentOnOpen).toBe(false);
  });

  it("preserves an explicit enabled preference", () => {
    expect(
      buildCoreFields({ prevent_auto_start_agent_on_open: true }).preventAutoStartAgentOnOpen,
    ).toBe(true);
    expect(
      mapUserSettingsResponse({
        settings: {
          user_id: DEFAULT_USER_ID,
          workspace_id: toWorkspaceId(""),
          repository_ids: [],
          prevent_auto_start_agent_on_open: true,
          updated_at: UPDATED_AT,
        },
      }).preventAutoStartAgentOnOpen,
    ).toBe(true);
  });

  it("preserves an explicit disabled preference", () => {
    expect(
      buildCoreFields({ prevent_auto_start_agent_on_open: false }).preventAutoStartAgentOnOpen,
    ).toBe(false);
  });
});

it("maps hover settings and retains false/zero through omitted updates", () => {
  expect(createDefaultUserSettings()).toMatchObject({
    sidebarHoverEnabled: true,
    sidebarHoverDelayMs: 500,
  });
  const current = mapUserSettingsData({ sidebar_hover_enabled: false, sidebar_hover_delay_ms: 0 });
  expect(current).toMatchObject({ sidebarHoverEnabled: false, sidebarHoverDelayMs: 0 });
  expect(buildCoreFields({}, current)).toMatchObject({
    sidebarHoverEnabled: false,
    sidebarHoverDelayMs: 0,
  });
  expect(
    mapUserSettingsData({ sidebar_hover_enabled: true, sidebar_hover_delay_ms: 1200 }),
  ).toMatchObject({ sidebarHoverEnabled: true, sidebarHoverDelayMs: 1200 });
});

// @covers AC-TASKS-CREATION-AUTO-FOCUS-001.1, AC-TASKS-CREATION-AUTO-FOCUS-001.4
describe("task creation auto-focus preference", () => {
  it("defaults on and preserves explicit false across partial hydration", () => {
    expect(createDefaultUserSettings()).toHaveProperty("autoFocusNewTasks", true);
    expect(buildCoreFields({ auto_focus_new_tasks: false })).toHaveProperty(
      "autoFocusNewTasks",
      false,
    );
    expect(
      buildCoreFields({}, { ...createDefaultUserSettings(), autoFocusNewTasks: false }),
    ).toHaveProperty("autoFocusNewTasks", false);
  });
});

// @covers AC-UI-MARKDOWN-PREVIEW-WIDTH-001.3
it("keeps a saved preview width across partial updates and falls back on unknown values", () => {
  const fresh = createDefaultUserSettings();
  expect(fresh.markdownPreviewWidth).toBe("compact");
  const wide = mapUserSettingsData({ markdown_preview_width: "wide" }, fresh);
  expect(mapUserSettingsData({}, wide).markdownPreviewWidth).toBe("wide");
  expect(mapUserSettingsData({ markdown_preview_width: "future" }, wide).markdownPreviewWidth).toBe(
    "compact",
  );
});

it("defaults Markdown Preview on and preserves explicit false across partial updates", () => {
  const fresh = createDefaultUserSettings();
  expect(fresh.markdownPreviewByDefault).toBe(true);
  const disabled = mapUserSettingsData({ markdown_preview_by_default: false }, fresh);
  expect(disabled.markdownPreviewByDefault).toBe(false);
  expect(mapUserSettingsData({}, disabled).markdownPreviewByDefault).toBe(false);
});

// @covers AC-TASKS-REPO-ORDER-002.1
it("defaults repository order to recent and preserves it across sparse updates", () => {
  const fresh = createDefaultUserSettings();
  expect(fresh.repositoryPickerSort).toBe("recent");
  const saved = mapUserSettingsData({ repository_picker_sort: "alphabetical" }, fresh);
  expect(mapUserSettingsData({}, saved).repositoryPickerSort).toBe("alphabetical");
  expect(
    mapUserSettingsData({ repository_picker_sort: "unknown" }, saved).repositoryPickerSort,
  ).toBe("recent");
});
