import type {
  SessionDetailsTrigger,
  SystemMetricIndicator,
  SystemMetricLabels,
} from "@/lib/types/system";
import type { SessionResourceVisibility } from "./session-resources";
import type { WorkspaceId } from "./ids";

export type MCPTaskAgentProfileDefault = "current_task" | "workspace_default";
export type StartupPage = "task_overview" | "last_task" | "threads";
export type MarkdownPreviewWidth = "compact" | "wide" | "full";
export type LspStatusLocation = "toolbar" | "status_bar";
export type LastSeenDisplay = "absolute" | "relative";
export type MessageTimeDisplay = "relative" | "absolute_short" | "absolute_long";

export type SavedLayout = {
  id: string;
  name: string;
  is_default: boolean;
  layout: Record<string, unknown>;
  created_at: string;
};

export type SidebarViewApi = {
  id: string;
  name: string;
  filters: Array<{ id: string; dimension: string; op: string; value: unknown }>;
  sort: {
    key: string;
    direction: string;
    color?: string;
    then_by?: Array<{ key: string; direction: string; color?: string }>;
  };
  group: string;
  group_indent?: boolean;
  collapsed_groups: string[];
  task_row?: SidebarTaskRowPresentationApi | null;
  generated_plugin_grouping?: { reference: `plugin:${string}:${string}`; name: string };
};

export type SidebarViewUpdateApi = Partial<
  Omit<SidebarViewApi, "id" | "collapsed_groups" | "generated_plugin_grouping">
> & {
  id: string;
  generated_plugin_grouping?: SidebarViewApi["generated_plugin_grouping"] | null;
  disclosure?: {
    group: string;
    add?: string[];
    remove?: string[];
    replace?: string[];
    canonicalize?: boolean;
  };
};

export type SidebarDraftUpdateApi = Omit<
  SidebarViewUpdateApi,
  "id" | "name" | "generated_plugin_grouping"
> & {
  base_view_id: string;
  expected_group: string;
  clear?: boolean;
  require_existing?: boolean;
};

export type SidebarDraftSaveApi = {
  base_view_id: string;
  expected_group: string;
  target_view_id: string;
  name?: string;
};

export type SidebarViewDraftApi = {
  base_view_id: string;
  filters: Array<{ id: string; dimension: string; op: string; value: unknown }>;
  sort: {
    key: string;
    direction: string;
    color?: string;
    then_by?: Array<{ key: string; direction: string; color?: string }>;
  };
  group: string;
  group_indent?: boolean;
  collapsed_groups?: string[];
  task_row?: SidebarTaskRowPresentationApi | null;
};

export type SidebarTaskRowPresentationApi = {
  details_enabled?: boolean;
  detail_order?: unknown[];
  visible_details?: unknown[];
  trailing?: string;
};

export type SidebarTaskPrefsApi = {
  pinned_task_ids: string[];
  ordered_task_ids: string[];
  subtask_order_by_parent_id: Record<string, string[]>;
};

export type ThreadTaskScopeApi = {
  mode: "all" | "selected";
  task_ids: string[];
};

export type ThreadViewClauseApi = {
  id: string;
  dimension: string;
  op: string;
  value: unknown;
};

export type ThreadViewSortApi = {
  key: string;
  direction: string;
};

export type ThreadViewApi = {
  id: string;
  name: string;
  task_scope: ThreadTaskScopeApi;
  filters: ThreadViewClauseApi[];
  sort: ThreadViewSortApi;
  max_columns: number | null;
  layout?: string;
  auto_hide_composer?: boolean;
};

export type ThreadViewDraftApi = {
  base_view_id: string;
  task_scope: ThreadTaskScopeApi;
  filters: ThreadViewClauseApi[];
  sort: ThreadViewSortApi;
  max_columns: number | null;
  layout?: string;
  auto_hide_composer?: boolean;
};
export type SidebarTaskColorDimension =
  | "workflow_step"
  | "repository"
  | "workflow"
  | "executor_profile"
  | "task_state"
  | "priority"
  | "origin";

export type FixedAutomaticTaskColor =
  | "gray"
  | "red"
  | "orange"
  | "yellow"
  | "green"
  | "cyan"
  | "blue"
  | "indigo"
  | "purple"
  | "pink";

export type SidebarTaskColorRepositoryTarget =
  | { kind: "workspace"; workspace_id: string; repository_id: string }
  | {
      kind: "provider";
      provider_id: string;
      host: string;
      scope: string;
      provider_repository_id: string;
    }
  | { kind: "local"; path: string };

export type SidebarTaskColorRule = {
  id: string;
  enabled: boolean;
  condition: {
    dimension: SidebarTaskColorDimension;
    value: unknown;
    label: string;
  };
  output: { kind: "fixed"; color: FixedAutomaticTaskColor } | { kind: "workflow_step" };
};

export type SidebarTaskColorAutomation = {
  enabled: boolean;
  rules: SidebarTaskColorRule[];
};

/** User-settings wire alias kept explicit for API and boot-payload callers. */
export type SidebarTaskColorAutomationApi = SidebarTaskColorAutomation;

export type SidebarTaskColor = "red" | "orange" | "yellow" | "green" | "blue" | "purple" | "pink";
export type SidebarTaskColorsApi = Record<string, SidebarTaskColor | null>;
export type SidebarTaskColorPatchApi = {
  colors: SidebarTaskColorsApi;
  if_missing: boolean;
};

export type TaskCreateLastUsedApi = {
  repository_id?: string;
  branch?: string;
  agent_profile_id?: string;
  executor_profile_id?: string;
  workflow_ids_by_workspace?: Record<string, string>;
  workspace_sources_by_workspace?: Record<string, TaskCreateLastUsedSourceApi[]>;
};

export type QuickChatLastUsedApi = {
  agent_profile_id: string;
  executor_id: string;
  executor_profile_id: string;
  workspace_sources: TaskCreateLastUsedSourceApi[];
};

export type TaskCreateLastUsedSourceApi = {
  kind: "repository" | "folder" | string;
  repository_id?: string;
  local_path?: string;
  github_url?: string;
  remote_url?: string;
  provider?: string;
  provider_host?: string;
  provider_scope?: string;
  provider_repo_id?: string;
  provider_owner?: string;
  provider_name?: string;
  checkout_source?: "remote_origin";
  expected_origin?: string;
  base_branch?: string;
  checkout_branch?: string;
  branch_policy_id?: string;
  pr_number?: number;
  display_name?: string;
};

export type AppStatusBarOrderApi = {
  left_item_ids?: string[];
  right_item_ids?: string[];
};

export type SidebarShortcutTargetApi = {
  kind: "destination" | "host_action" | "canvas" | "automation";
  id: string;
};

export type SidebarShortcutApi = {
  id: string;
  target: SidebarShortcutTargetApi;
};

export type SidebarLayoutNodeApi = {
  id: string;
  kind: "builtin" | "plugin" | "shortcuts";
  visible: boolean;
  destination_id?: string;
  name?: string;
  shortcuts?: SidebarShortcutApi[];
};

export type SidebarLayoutApi = {
  navigation_height?: number;
  navigation_expanded?: boolean;
  start_page_id?: string;
  version: number;
  revision: number;
  nodes: SidebarLayoutNodeApi[];
  unsupported_version?: boolean;
};

export type OfficeTaskFiltersApi = {
  statuses?: string[];
  priorities?: string[];
  assignee_ids?: string[];
  project_ids?: string[];
};

export type OfficeTaskFiltersPatch = OfficeTaskFiltersApi & {
  workspace_id: string;
  import_if_absent?: boolean;
};

export type UserSettings = {
  user_id: string;
  workspace_id: WorkspaceId;
  kanban_view_mode?: string;
  startup_page?: StartupPage;
  workflow_filter_id?: string;
  workflow_filter_ids?: string[];
  repository_ids: string[];
  tasks_list_sort?: string;
  tasks_list_group?: string;
  tasks_list_show_details?: boolean;
  initial_setup_complete?: boolean;
  preferred_shell?: string;
  default_editor_id?: string;
  enable_preview_on_click?: boolean;
  escape_cancels_agent?: boolean;
  chat_submit_key?: "enter" | "cmd_enter";
  show_anchored_prompt_bar?: boolean;
  show_scroll_to_last_prompt?: boolean;
  show_scroll_to_start?: boolean;
  show_transcript_auto_scroll_control?: boolean;
  show_todo_list_panel?: boolean;
  show_todo_list_panel_only_when_not_empty?: boolean;
  show_turn_changed_files?: boolean;
  review_auto_mark_on_scroll?: boolean;
  changes_panel_show_ignored?: boolean;
  files_panel_show_ignored?: boolean;
  confirm_task_archive?: boolean;
  prevent_auto_start_agent_on_open?: boolean;
  unread_divider?: boolean;
  unread_task_dot?: boolean;
  show_medium_priority_icon?: boolean;
  unread_task_dot_hide_delay_seconds?: number;
  agent_generated_task_titles?: boolean;
  prompt_suggestions?: boolean;
  auto_focus_new_tasks?: boolean;
  agent_tab_close_behavior?: "delete_session" | "hide_panel";
  mcp_task_agent_profile_default?: MCPTaskAgentProfileDefault;
  show_release_notification?: boolean;
  release_notes_last_seen_version?: string;
  lsp_auto_start_languages?: string[];
  lsp_auto_install_languages?: string[];
  lsp_server_configs?: Record<string, Record<string, unknown>>;
  markdown_preview_by_default?: boolean;
  markdown_preview_width?: string;
  lsp_status_location?: LspStatusLocation;
  saved_layouts?: SavedLayout[];
  sidebar_views_by_workspace?: Record<string, SidebarWorkspaceStateApi>;
  sidebar_layouts_by_workspace?: Record<string, SidebarLayoutApi>;
  office_task_filters_by_workspace?: Record<string, OfficeTaskFiltersApi>;
  sidebar_views?: SidebarViewApi[];
  sidebar_active_view_id?: string;
  sidebar_draft?: SidebarViewDraftApi | null;
  thread_views?: ThreadViewApi[];
  thread_active_view_id?: string;
  thread_view_draft?: ThreadViewDraftApi | null;
  sidebar_task_prefs?: SidebarTaskPrefsApi;
  sidebar_task_color_automation?: SidebarTaskColorAutomationApi;
  sidebar_task_colors?: SidebarTaskColorsApi;
  task_create_last_used?: TaskCreateLastUsedApi;
  quick_chat_last_used_by_workspace?: Record<string, QuickChatLastUsedApi>;
  jira_saved_views?: unknown;
  jira_default_view_id?: string;
  jira_task_presets?: unknown;
  github_saved_presets?: unknown;
  github_default_query_presets?: unknown;
  gitlab_saved_presets?: unknown;
  default_utility_agent_id?: string;
  default_utility_model?: string;
  default_utility_agent_profile_id?: string;
  keyboard_shortcuts?: Record<string, { key: string; modifiers?: Record<string, boolean> }>;
  terminal_link_behavior?: string;
  terminal_font_family?: string;
  terminal_font_size?: number;
  changes_panel_layout?: "flat" | "tree";
  last_seen_display?: LastSeenDisplay;
  message_time_display?: MessageTimeDisplay;
  system_metrics_display?: {
    show_in_topbar?: boolean;
    simplified?: boolean;
    session_visibility?: SessionResourceVisibility;
    indicator?: SystemMetricIndicator;
    rings?: boolean;
    values?: boolean;
    session_details_trigger?: SessionDetailsTrigger;
    collect_all_sessions?: boolean;
    /** Null or missing until the user changes them. */
    labels?: SystemMetricLabels | null;
  };
  app_status_bar_enabled?: boolean;
  sidebar_fast_actions_enabled?: boolean;
  sidebar_new_task_style?: "simple" | "compact";
  sidebar_hover_enabled?: boolean;
  sidebar_hover_delay_ms?: number;
  resolve_session_hostnames?: boolean;
  app_status_bar_order?: AppStatusBarOrderApi;
  quick_chat_tab_order_by_workspace?: Record<string, string[]>;
  kanban_hidden_step_ids?: Record<string, string[]>;
  workflow_ids_with_auto_hide_empty_steps?: string[];
  kanban_sort?: string;
  repository_picker_sort?: string;
  kanban_priority_filter_tokens?: string[];
  revision?: number;
  updated_at: string;
};

export type UserSettingsResponse = {
  settings: UserSettings;
  shell_options?: Array<{ value: string; label: string }>;
};

export type UserSettingsUpdatePayload = {
  office_task_filters?: OfficeTaskFiltersPatch;
  workspace_id?: string;
  workflow_filter_id?: string;
  workflow_filter_ids?: string[];
  kanban_view_mode?: string;
  startup_page?: StartupPage;
  repository_ids?: string[];
  tasks_list_sort?: string;
  tasks_list_group?: string;
  tasks_list_show_details?: boolean;
  preferred_shell?: string;
  default_editor_id?: string;
  enable_preview_on_click?: boolean;
  escape_cancels_agent?: boolean;
  chat_submit_key?: "enter" | "cmd_enter";
  show_anchored_prompt_bar?: boolean;
  show_scroll_to_last_prompt?: boolean;
  show_scroll_to_start?: boolean;
  show_transcript_auto_scroll_control?: boolean;
  show_todo_list_panel?: boolean;
  show_todo_list_panel_only_when_not_empty?: boolean;
  show_turn_changed_files?: boolean;
  review_auto_mark_on_scroll?: boolean;
  changes_panel_show_ignored?: boolean;
  files_panel_show_ignored?: boolean;
  confirm_task_archive?: boolean;
  prevent_auto_start_agent_on_open?: boolean;
  unread_divider?: boolean;
  unread_task_dot?: boolean;
  show_medium_priority_icon?: boolean;
  unread_task_dot_hide_delay_seconds?: number;
  agent_generated_task_titles?: boolean;
  prompt_suggestions?: boolean;
  auto_focus_new_tasks?: boolean;
  agent_tab_close_behavior?: "delete_session" | "hide_panel";
  mcp_task_agent_profile_default?: MCPTaskAgentProfileDefault;
  show_release_notification?: boolean;
  release_notes_last_seen_version?: string;
  lsp_auto_start_languages?: string[];
  lsp_auto_install_languages?: string[];
  lsp_server_configs?: Record<string, Record<string, unknown>>;
  markdown_preview_by_default?: boolean;
  markdown_preview_width?: MarkdownPreviewWidth;
  lsp_status_location?: LspStatusLocation;
  saved_layouts?: SavedLayout[];
  sidebar_layout_state?: {
    workspace_id: string;
    expected_revision: number;
    layout: SidebarLayoutApi | null;
  };
  sidebar_view_state?: {
    workspace_id: string;
    views?: SidebarViewApi[];
    views_create?: SidebarViewApi[];
    views_upsert?: SidebarViewApi[];
    views_update?: SidebarViewUpdateApi[];
    view_ids_delete?: string[];
    view_order?: string[];
    view_order_base?: string[];
    active_view_id?: string;
    draft?: SidebarViewDraftApi | null;
    draft_update?: SidebarDraftUpdateApi;
    select_plugin_grouping?: SidebarViewApi;
    save_draft?: SidebarDraftSaveApi;
  };
  sidebar_views?: SidebarViewApi[];
  sidebar_active_view_id?: string;
  sidebar_draft?: SidebarViewDraftApi | null;
  thread_views?: ThreadViewApi[];
  thread_active_view_id?: string;
  thread_view_draft?: ThreadViewDraftApi | null;
  sidebar_task_prefs?: SidebarTaskPrefsApi;
  sidebar_task_color_automation?: SidebarTaskColorAutomationApi;
  sidebar_task_color_patch?: SidebarTaskColorPatchApi;
  task_create_last_used?: TaskCreateLastUsedApi;
  jira_saved_views?: unknown[] | null;
  jira_default_view_id?: string;
  jira_task_presets?: unknown[] | null;
  github_saved_presets?: unknown[] | null;
  github_default_query_presets?: object | null;
  gitlab_saved_presets?: unknown[] | null;
  default_utility_agent_id?: string;
  default_utility_model?: string;
  default_utility_agent_profile_id?: string;
  keyboard_shortcuts?: Record<string, { key: string; modifiers?: Record<string, boolean> }>;
  terminal_link_behavior?: "new_tab" | "browser_panel";
  terminal_font_family?: string;
  terminal_font_size?: number;
  changes_panel_layout?: "flat" | "tree";
  last_seen_display?: LastSeenDisplay;
  message_time_display?: MessageTimeDisplay;
  system_metrics_display?: {
    show_in_topbar?: boolean;
    simplified?: boolean;
    session_visibility?: SessionResourceVisibility;
    indicator?: SystemMetricIndicator;
    rings?: boolean;
    values?: boolean;
    session_details_trigger?: SessionDetailsTrigger;
    collect_all_sessions?: boolean;
    /** Null or missing until the user changes them. */
    labels?: SystemMetricLabels | null;
  };
  app_status_bar_enabled?: boolean;
  sidebar_fast_actions_enabled?: boolean;
  sidebar_new_task_style?: "simple" | "compact";
  sidebar_hover_enabled?: boolean;
  sidebar_hover_delay_ms?: number;
  resolve_session_hostnames?: boolean;
  app_status_bar_order?: AppStatusBarOrderApi;
  quick_chat_tab_order_by_workspace?: Record<string, string[]>;
  kanban_hidden_step_ids?: Record<string, string[]>;
  workflow_ids_with_auto_hide_empty_steps?: string[];
  kanban_sort?: string;
  repository_picker_sort?: string;
  kanban_priority_filter_tokens?: string[];
};

export type SidebarWorkspaceStateApi = {
  views: SidebarViewApi[];
  active_view_id: string;
  draft: SidebarViewDraftApi | null;
};
