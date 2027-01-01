package dto

import (
	"encoding/json"
	"time"

	"github.com/kandev/kandev/internal/user/models"
)

type UserDTO struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type UserSettingsDTO struct {
	SidebarViewsByWorkspace           map[string]models.SidebarWorkspaceState `json:"sidebar_views_by_workspace"`
	SidebarLayoutsByWorkspace         map[string]models.SidebarLayout         `json:"sidebar_layouts_by_workspace,omitempty"`
	OfficeTaskFiltersByWorkspace      map[string]models.OfficeTaskFilters     `json:"office_task_filters_by_workspace"`
	UserID                            string                                  `json:"user_id"`
	WorkspaceID                       string                                  `json:"workspace_id"`
	KanbanViewMode                    string                                  `json:"kanban_view_mode"`
	StartupPage                       string                                  `json:"startup_page"`
	WorkflowFilterID                  string                                  `json:"workflow_filter_id"`
	WorkflowFilterIDs                 []string                                `json:"workflow_filter_ids"`
	RepositoryIDs                     []string                                `json:"repository_ids"`
	TasksListSort                     string                                  `json:"tasks_list_sort"`
	TasksListGroup                    string                                  `json:"tasks_list_group"`
	TasksListShowDetails              bool                                    `json:"tasks_list_show_details"`
	InitialSetupComplete              bool                                    `json:"initial_setup_complete"`
	PreferredShell                    string                                  `json:"preferred_shell"`
	DefaultEditorID                   string                                  `json:"default_editor_id"`
	EnablePreviewOnClick              bool                                    `json:"enable_preview_on_click"`
	EscapeCancelsAgent                bool                                    `json:"escape_cancels_agent"`
	ChatSubmitKey                     string                                  `json:"chat_submit_key"`
	ReviewAutoMarkOnScroll            bool                                    `json:"review_auto_mark_on_scroll"`
	ChangesPanelShowIgnored           bool                                    `json:"changes_panel_show_ignored"`
	FilesPanelShowIgnored             bool                                    `json:"files_panel_show_ignored"`
	ConfirmTaskArchive                bool                                    `json:"confirm_task_archive"`
	PreventAutoStartAgentOnOpen       bool                                    `json:"prevent_auto_start_agent_on_open"`
	UnreadDivider                     bool                                    `json:"unread_divider"`
	UnreadTaskDot                     bool                                    `json:"unread_task_dot"`
	UnreadTaskDotHideDelaySeconds     int                                     `json:"unread_task_dot_hide_delay_seconds"`
	ShowMediumPriorityIcon            bool                                    `json:"show_medium_priority_icon"`
	AgentGeneratedTaskTitles          bool                                    `json:"agent_generated_task_titles"`
	PromptSuggestions                 bool                                    `json:"prompt_suggestions"`
	AutoFocusNewTasks                 bool                                    `json:"auto_focus_new_tasks"`
	MCPTaskAgentProfileDefault        string                                  `json:"mcp_task_agent_profile_default"`
	ShowAnchoredPromptBar             bool                                    `json:"show_anchored_prompt_bar"`
	ShowScrollToLastPrompt            bool                                    `json:"show_scroll_to_last_prompt"`
	ShowScrollToStart                 bool                                    `json:"show_scroll_to_start"`
	ShowTranscriptAutoScrollControl   bool                                    `json:"show_transcript_auto_scroll_control"`
	ShowTodoListPanel                 bool                                    `json:"show_todo_list_panel"`
	ShowTodoListPanelOnlyWhenNotEmpty bool                                    `json:"show_todo_list_panel_only_when_not_empty"`
	ShowTurnChangedFiles              bool                                    `json:"show_turn_changed_files"`
	ShowReleaseNotification           bool                                    `json:"show_release_notification"`
	ReleaseNotesLastSeenVersion       string                                  `json:"release_notes_last_seen_version"`
	LspAutoStartLanguages             []string                                `json:"lsp_auto_start_languages"`
	LspAutoInstallLanguages           []string                                `json:"lsp_auto_install_languages"`
	LspServerConfigs                  map[string]map[string]interface{}       `json:"lsp_server_configs,omitempty"`
	MarkdownPreviewByDefault          bool                                    `json:"markdown_preview_by_default"`
	MarkdownPreviewWidth              string                                  `json:"markdown_preview_width"`
	LspStatusLocation                 string                                  `json:"lsp_status_location"`
	SavedLayouts                      []models.SavedLayout                    `json:"saved_layouts"`
	SidebarViews                      []models.SidebarView                    `json:"sidebar_views"`
	SidebarActiveViewID               string                                  `json:"sidebar_active_view_id"`
	SidebarDraft                      *models.SidebarViewDraft                `json:"sidebar_draft"`
	ThreadViews                       []models.ThreadView                     `json:"thread_views"`
	ThreadActiveViewID                string                                  `json:"thread_active_view_id"`
	ThreadViewDraft                   *models.ThreadViewDraft                 `json:"thread_view_draft"`
	SidebarTaskPrefs                  models.SidebarTaskPrefs                 `json:"sidebar_task_prefs"`
	SidebarTaskColorAutomation        models.SidebarTaskColorAutomation       `json:"sidebar_task_color_automation"`
	SidebarTaskColors                 map[string]*string                      `json:"sidebar_task_colors"`
	TaskCreateLastUsed                models.TaskCreateLastUsed               `json:"task_create_last_used"`
	QuickChatLastUsedByWorkspace      map[string]models.QuickChatLastUsed     `json:"quick_chat_last_used_by_workspace"`
	JiraSavedViews                    json.RawMessage                         `json:"jira_saved_views,omitempty"`
	JiraDefaultViewID                 string                                  `json:"jira_default_view_id"`
	JiraTaskPresets                   json.RawMessage                         `json:"jira_task_presets,omitempty"`
	GitHubSavedPresets                json.RawMessage                         `json:"github_saved_presets,omitempty"`
	GitHubDefaultQueryPresets         json.RawMessage                         `json:"github_default_query_presets,omitempty"`
	GitLabSavedPresets                json.RawMessage                         `json:"gitlab_saved_presets,omitempty"`
	DefaultUtilityAgentID             string                                  `json:"default_utility_agent_id"`
	DefaultUtilityModel               string                                  `json:"default_utility_model"`
	DefaultUtilityAgentProfileID      string                                  `json:"default_utility_agent_profile_id"`
	KeyboardShortcuts                 map[string]interface{}                  `json:"keyboard_shortcuts,omitempty"`
	TerminalLinkBehavior              string                                  `json:"terminal_link_behavior"`
	TerminalFontFamily                string                                  `json:"terminal_font_family"`
	TerminalFontSize                  int                                     `json:"terminal_font_size"`
	ChangesPanelLayout                string                                  `json:"changes_panel_layout"`
	LastSeenDisplay                   string                                  `json:"last_seen_display"`
	MessageTimeDisplay                string                                  `json:"message_time_display"`
	AgentTabCloseBehavior             string                                  `json:"agent_tab_close_behavior"`
	SystemMetricsDisplay              models.SystemMetricsDisplaySettings     `json:"system_metrics_display"`
	AppStatusBarEnabled               bool                                    `json:"app_status_bar_enabled"`
	SidebarFastActionsEnabled         bool                                    `json:"sidebar_fast_actions_enabled"`
	SidebarNewTaskStyle               string                                  `json:"sidebar_new_task_style"`
	SidebarHoverEnabled               bool                                    `json:"sidebar_hover_enabled"`
	SidebarHoverDelayMs               int                                     `json:"sidebar_hover_delay_ms"`
	ResolveSessionHostnames           bool                                    `json:"resolve_session_hostnames"`
	AppStatusBarOrder                 models.AppStatusBarOrder                `json:"app_status_bar_order"`
	QuickChatTabOrderByWorkspace      map[string][]string                     `json:"quick_chat_tab_order_by_workspace"`
	KanbanHiddenStepIDs               map[string][]string                     `json:"kanban_hidden_step_ids"`
	WorkflowIDsWithAutoHideEmptySteps []string                                `json:"workflow_ids_with_auto_hide_empty_steps"`
	RepositoryPickerSort              string                                  `json:"repository_picker_sort"`
	KanbanSort                        string                                  `json:"kanban_sort"`
	KanbanPriorityFilterTokens        []string                                `json:"kanban_priority_filter_tokens"`
	Revision                          int64                                   `json:"revision"`
	UpdatedAt                         string                                  `json:"updated_at"`
}

type UserResponse struct {
	User     UserDTO         `json:"user"`
	Settings UserSettingsDTO `json:"settings"`
}

type UserSettingsResponse struct {
	Settings     UserSettingsDTO `json:"settings"`
	ShellOptions []ShellOption   `json:"shell_options"`
}

type AgentProfileRecentUseDTO struct {
	Context    models.AgentProfileRecentUseContext `json:"context"`
	ProfileIDs []string                            `json:"profile_ids"`
	Revision   int64                               `json:"revision"`
	UpdatedAt  string                              `json:"updated_at"`
}

// FromAgentProfileRecentUse maps the persisted context history to its API
// representation without exposing the owning user id.
func FromAgentProfileRecentUse(record *models.AgentProfileRecentUse) AgentProfileRecentUseDTO {
	if record == nil {
		return AgentProfileRecentUseDTO{}
	}
	return AgentProfileRecentUseDTO{
		Context:    record.Context,
		ProfileIDs: append([]string{}, record.ProfileIDs...),
		Revision:   record.Revision,
		UpdatedAt:  record.UpdatedAt.Format(time.RFC3339),
	}
}

type RepositoryRecentUseDTO struct {
	WorkspaceID   string   `json:"workspace_id"`
	RepositoryIDs []string `json:"repository_ids"`
	Revision      int64    `json:"revision"`
	UpdatedAt     string   `json:"updated_at"`
}

func FromRepositoryRecentUse(record *models.RepositoryRecentUse) RepositoryRecentUseDTO {
	if record == nil {
		return RepositoryRecentUseDTO{}
	}
	return RepositoryRecentUseDTO{
		WorkspaceID:   record.WorkspaceID,
		RepositoryIDs: append([]string{}, record.RepositoryIDs...),
		Revision:      record.Revision,
		UpdatedAt:     record.UpdatedAt.Format(time.RFC3339),
	}
}

type RecordAgentProfileRecentUseRequest struct {
	AgentProfileID string `json:"agent_profile_id"`
}

type ShellOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type UpdateUserSettingsRequest struct {
	SidebarViewState                  *models.SidebarWorkspacePatch      `json:"sidebar_view_state,omitempty"`
	SidebarLayoutState                *models.SidebarLayoutPatch         `json:"sidebar_layout_state,omitempty"`
	OfficeTaskFilters                 *models.OfficeTaskFiltersPatch     `json:"office_task_filters,omitempty"`
	WorkspaceID                       *string                            `json:"workspace_id,omitempty"`
	KanbanViewMode                    *string                            `json:"kanban_view_mode,omitempty"`
	StartupPage                       *string                            `json:"startup_page,omitempty"`
	WorkflowFilterID                  *string                            `json:"workflow_filter_id,omitempty"`
	WorkflowFilterIDs                 *[]string                          `json:"workflow_filter_ids,omitempty"`
	RepositoryIDs                     *[]string                          `json:"repository_ids,omitempty"`
	TasksListSort                     *string                            `json:"tasks_list_sort,omitempty"`
	TasksListGroup                    *string                            `json:"tasks_list_group,omitempty"`
	TasksListShowDetails              *bool                              `json:"tasks_list_show_details,omitempty"`
	InitialSetupComplete              *bool                              `json:"initial_setup_complete,omitempty"`
	PreferredShell                    *string                            `json:"preferred_shell,omitempty"`
	DefaultEditorID                   *string                            `json:"default_editor_id,omitempty"`
	EnablePreviewOnClick              *bool                              `json:"enable_preview_on_click,omitempty"`
	EscapeCancelsAgent                *bool                              `json:"escape_cancels_agent,omitempty"`
	ChatSubmitKey                     *string                            `json:"chat_submit_key,omitempty"`
	ReviewAutoMarkOnScroll            *bool                              `json:"review_auto_mark_on_scroll,omitempty"`
	ChangesPanelShowIgnored           *bool                              `json:"changes_panel_show_ignored,omitempty"`
	FilesPanelShowIgnored             *bool                              `json:"files_panel_show_ignored,omitempty"`
	ConfirmTaskArchive                *bool                              `json:"confirm_task_archive,omitempty"`
	PreventAutoStartAgentOnOpen       *bool                              `json:"prevent_auto_start_agent_on_open,omitempty"`
	UnreadDivider                     *bool                              `json:"unread_divider,omitempty"`
	UnreadTaskDot                     *bool                              `json:"unread_task_dot,omitempty"`
	UnreadTaskDotHideDelaySeconds     *int                               `json:"unread_task_dot_hide_delay_seconds,omitempty"`
	ShowMediumPriorityIcon            *bool                              `json:"show_medium_priority_icon,omitempty"`
	AgentGeneratedTaskTitles          *bool                              `json:"agent_generated_task_titles,omitempty"`
	PromptSuggestions                 *bool                              `json:"prompt_suggestions,omitempty"`
	AutoFocusNewTasks                 *bool                              `json:"auto_focus_new_tasks,omitempty"`
	MCPTaskAgentProfileDefault        *string                            `json:"mcp_task_agent_profile_default,omitempty"`
	ShowAnchoredPromptBar             *bool                              `json:"show_anchored_prompt_bar,omitempty"`
	ShowScrollToLastPrompt            *bool                              `json:"show_scroll_to_last_prompt,omitempty"`
	ShowScrollToStart                 *bool                              `json:"show_scroll_to_start,omitempty"`
	ShowTranscriptAutoScrollControl   *bool                              `json:"show_transcript_auto_scroll_control,omitempty"`
	ShowTodoListPanel                 *bool                              `json:"show_todo_list_panel,omitempty"`
	ShowTodoListPanelOnlyWhenNotEmpty *bool                              `json:"show_todo_list_panel_only_when_not_empty,omitempty"`
	ShowTurnChangedFiles              *bool                              `json:"show_turn_changed_files,omitempty"`
	ShowReleaseNotification           *bool                              `json:"show_release_notification,omitempty"`
	ReleaseNotesLastSeenVersion       *string                            `json:"release_notes_last_seen_version,omitempty"`
	LspAutoStartLanguages             *[]string                          `json:"lsp_auto_start_languages,omitempty"`
	LspAutoInstallLanguages           *[]string                          `json:"lsp_auto_install_languages,omitempty"`
	LspServerConfigs                  *map[string]map[string]interface{} `json:"lsp_server_configs,omitempty"`
	MarkdownPreviewByDefault          *bool                              `json:"markdown_preview_by_default,omitempty"`
	MarkdownPreviewWidth              *string                            `json:"markdown_preview_width,omitempty"`
	LspStatusLocation                 *string                            `json:"lsp_status_location,omitempty"`
	SavedLayouts                      *[]models.SavedLayout              `json:"saved_layouts,omitempty"`
	SidebarViews                      *[]models.SidebarView              `json:"sidebar_views,omitempty"`
	SidebarActiveViewID               *string                            `json:"sidebar_active_view_id,omitempty"`
	SidebarDraft                      NullableSidebarDraft               `json:"sidebar_draft,omitempty"`
	ThreadViews                       *[]models.ThreadView               `json:"thread_views,omitempty"`
	ThreadActiveViewID                *string                            `json:"thread_active_view_id,omitempty"`
	ThreadViewDraft                   NullableThreadViewDraft            `json:"thread_view_draft,omitempty"`
	SidebarTaskPrefs                  *models.SidebarTaskPrefs           `json:"sidebar_task_prefs,omitempty"`
	SidebarTaskColorAutomation        *models.SidebarTaskColorAutomation `json:"sidebar_task_color_automation,omitempty"`
	SidebarTaskColorPatch             *models.SidebarTaskColorPatch      `json:"sidebar_task_color_patch,omitempty"`
	TaskCreateLastUsed                *models.TaskCreateLastUsed         `json:"task_create_last_used,omitempty"`
	JiraSavedViews                    NullableRawMessage                 `json:"jira_saved_views,omitempty"`
	JiraDefaultViewID                 *string                            `json:"jira_default_view_id,omitempty"`
	JiraTaskPresets                   NullableRawMessage                 `json:"jira_task_presets,omitempty"`
	GitHubSavedPresets                NullableRawMessage                 `json:"github_saved_presets,omitempty"`
	GitHubDefaultQueryPresets         NullableRawMessage                 `json:"github_default_query_presets,omitempty"`
	GitLabSavedPresets                NullableRawMessage                 `json:"gitlab_saved_presets,omitempty"`
	DefaultUtilityAgentID             *string                            `json:"default_utility_agent_id,omitempty"`
	DefaultUtilityModel               *string                            `json:"default_utility_model,omitempty"`
	DefaultUtilityAgentProfileID      *string                            `json:"default_utility_agent_profile_id,omitempty"`
	KeyboardShortcuts                 *map[string]interface{}            `json:"keyboard_shortcuts,omitempty"`
	TerminalLinkBehavior              *string                            `json:"terminal_link_behavior,omitempty"`
	TerminalFontFamily                *string                            `json:"terminal_font_family,omitempty"`
	TerminalFontSize                  *int                               `json:"terminal_font_size,omitempty"`
	ChangesPanelLayout                *string                            `json:"changes_panel_layout,omitempty"`
	LastSeenDisplay                   *string                            `json:"last_seen_display,omitempty"`
	MessageTimeDisplay                *string                            `json:"message_time_display,omitempty"`
	AgentTabCloseBehavior             *string                            `json:"agent_tab_close_behavior,omitempty"`
	SystemMetricsDisplay              *SystemMetricsDisplaySettingsPatch `json:"system_metrics_display,omitempty"`
	AppStatusBarEnabled               *bool                              `json:"app_status_bar_enabled,omitempty"`
	SidebarFastActionsEnabled         *bool                              `json:"sidebar_fast_actions_enabled,omitempty"`
	SidebarNewTaskStyle               *string                            `json:"sidebar_new_task_style,omitempty"`
	SidebarHoverEnabled               *bool                              `json:"sidebar_hover_enabled,omitempty"`
	SidebarHoverDelayMs               *int                               `json:"sidebar_hover_delay_ms,omitempty"`
	ResolveSessionHostnames           *bool                              `json:"resolve_session_hostnames,omitempty"`
	AppStatusBarOrder                 *models.AppStatusBarOrder          `json:"app_status_bar_order,omitempty"`
	QuickChatTabOrderByWorkspace      *map[string][]string               `json:"quick_chat_tab_order_by_workspace,omitempty"`
	KanbanHiddenStepIDs               *map[string][]string               `json:"kanban_hidden_step_ids,omitempty"`
	WorkflowIDsWithAutoHideEmptySteps *[]string                          `json:"workflow_ids_with_auto_hide_empty_steps,omitempty"`
	RepositoryPickerSort              *string                            `json:"repository_picker_sort,omitempty"`
	KanbanSort                        *string                            `json:"kanban_sort,omitempty"`
	KanbanPriorityFilterTokens        *[]string                          `json:"kanban_priority_filter_tokens,omitempty"`
}

type SystemMetricsDisplaySettingsPatch struct {
	ShowInTopbar          *bool   `json:"show_in_topbar,omitempty"`
	Simplified            *bool   `json:"simplified,omitempty"`
	SessionVisibility     *string `json:"session_visibility,omitempty"`
	Indicator             *string `json:"indicator,omitempty"`
	Rings                 *bool   `json:"rings,omitempty"`
	Values                *bool   `json:"values,omitempty"`
	SessionDetailsTrigger *string `json:"session_details_trigger,omitempty"`
	CollectAllSessions    *bool   `json:"collect_all_sessions,omitempty"`

	Labels *models.SystemMetricsLabels `json:"labels,omitempty"`
}

// NullableSidebarDraft preserves the JSON PATCH distinction between an omitted
// sidebar_draft field and an explicit null value. Prefer JSON decoding or
// NewNullableSidebarDraft; the zero value intentionally means "field omitted".
type NullableSidebarDraft struct {
	Set   bool
	Value *models.SidebarViewDraft
}

// NewNullableSidebarDraft wraps a draft value as explicitly-set.
func NewNullableSidebarDraft(value *models.SidebarViewDraft) NullableSidebarDraft {
	return NullableSidebarDraft{Set: true, Value: value}
}

// UnmarshalJSON decodes an explicit null as "set with nil value" so the
// PATCH distinction survives JSON decoding.
func (n *NullableSidebarDraft) UnmarshalJSON(data []byte) error {
	n.Set = true
	if string(data) == "null" {
		n.Value = nil
		return nil
	}
	var value models.SidebarViewDraft
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	n.Value = &value
	return nil
}

// ServiceValue returns a **SidebarViewDraft suitable for the service layer:
// nil when the field was omitted, otherwise a pointer to the value (possibly
// nil when explicitly cleared).
func (n NullableSidebarDraft) ServiceValue() **models.SidebarViewDraft {
	if !n.Set {
		return nil
	}
	return &n.Value
}

// NullableThreadViewDraft preserves the JSON PATCH distinction between an
// omitted thread_view_draft field and an explicit null value.
type NullableThreadViewDraft struct {
	Set   bool
	Value *models.ThreadViewDraft
}

// UnmarshalJSON decodes an explicitly supplied Threads draft.
func (n *NullableThreadViewDraft) UnmarshalJSON(data []byte) error {
	n.Set = true
	if string(data) == "null" {
		n.Value = nil
		return nil
	}
	var value models.ThreadViewDraft
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	n.Value = &value
	return nil
}

// ServiceValue returns the service-layer pointer for an omitted or explicit
// thread draft update.
func (n NullableThreadViewDraft) ServiceValue() **models.ThreadViewDraft {
	if !n.Set {
		return nil
	}
	return &n.Value
}

// NullableRawMessage preserves PATCH semantics for raw JSON preference blobs:
// omitted means "leave unchanged"; explicit null means "clear".
type NullableRawMessage struct {
	Set   bool
	Value *json.RawMessage
}

// UnmarshalJSON decodes an explicit null as "set with nil value" so the
// PATCH distinction survives JSON decoding.
func (n *NullableRawMessage) UnmarshalJSON(data []byte) error {
	n.Set = true
	if string(data) == "null" {
		n.Value = nil
		return nil
	}
	var value json.RawMessage
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	n.Value = &value
	return nil
}

// ServiceValue returns a **json.RawMessage suitable for the service layer:
// nil when the field was omitted, otherwise a pointer to the value (possibly
// nil when explicitly cleared).
func (n NullableRawMessage) ServiceValue() **json.RawMessage {
	if !n.Set {
		return nil
	}
	return &n.Value
}

// FromUser maps a user model to its API DTO.
func FromUser(user *models.User) UserDTO {
	return UserDTO{
		ID:        user.ID,
		Email:     user.Email,
		CreatedAt: user.CreatedAt,
		UpdatedAt: user.UpdatedAt,
	}
}

// FromUserSettings maps a settings model to its API DTO, normalizing enum
// fields (startup page, MCP default, LSP location) to canonical values.
func FromUserSettings(settings *models.UserSettings) UserSettingsDTO {
	automaticColors := settings.SidebarTaskColorAutomation
	if automaticColors.Rules == nil {
		automaticColors.Rules = []models.SidebarTaskColorRule{}
	}
	quickChatLastUsed := settings.QuickChatLastUsedByWorkspace
	if quickChatLastUsed == nil {
		quickChatLastUsed = map[string]models.QuickChatLastUsed{}
	}
	return UserSettingsDTO{
		UserID:                            settings.UserID,
		SidebarLayoutsByWorkspace:         settings.SidebarLayoutsByWorkspace,
		OfficeTaskFiltersByWorkspace:      settings.OfficeTaskFiltersByWorkspace,
		WorkspaceID:                       settings.WorkspaceID,
		KanbanViewMode:                    settings.KanbanViewMode,
		StartupPage:                       models.NormalizeStartupPage(settings.StartupPage),
		WorkflowFilterID:                  settings.WorkflowFilterID,
		WorkflowFilterIDs:                 nonNilStrings(settings.WorkflowFilterIDs),
		RepositoryIDs:                     settings.RepositoryIDs,
		TasksListSort:                     settings.TasksListSort,
		TasksListGroup:                    settings.TasksListGroup,
		TasksListShowDetails:              settings.TasksListShowDetails,
		InitialSetupComplete:              settings.InitialSetupComplete,
		PreferredShell:                    settings.PreferredShell,
		DefaultEditorID:                   settings.DefaultEditorID,
		EnablePreviewOnClick:              settings.EnablePreviewOnClick,
		EscapeCancelsAgent:                settings.EscapeCancelsAgent,
		ChatSubmitKey:                     settings.ChatSubmitKey,
		ReviewAutoMarkOnScroll:            settings.ReviewAutoMarkOnScroll,
		ChangesPanelShowIgnored:           settings.ChangesPanelShowIgnored,
		FilesPanelShowIgnored:             settings.FilesPanelShowIgnored,
		ConfirmTaskArchive:                settings.ConfirmTaskArchive,
		PreventAutoStartAgentOnOpen:       settings.PreventAutoStartAgentOnOpen,
		UnreadDivider:                     settings.UnreadDivider,
		UnreadTaskDot:                     settings.UnreadTaskDot,
		UnreadTaskDotHideDelaySeconds:     settings.UnreadTaskDotHideDelaySeconds,
		ShowMediumPriorityIcon:            settings.ShowMediumPriorityIcon,
		AgentGeneratedTaskTitles:          settings.AgentGeneratedTaskTitles,
		PromptSuggestions:                 settings.PromptSuggestions,
		AutoFocusNewTasks:                 settings.AutoFocusNewTasks,
		MCPTaskAgentProfileDefault:        models.NormalizeMCPTaskAgentProfileDefault(settings.MCPTaskAgentProfileDefault),
		ShowAnchoredPromptBar:             settings.ShowAnchoredPromptBar,
		ShowScrollToLastPrompt:            settings.ShowScrollToLastPrompt,
		ShowScrollToStart:                 settings.ShowScrollToStart,
		ShowTranscriptAutoScrollControl:   settings.ShowTranscriptAutoScrollControl,
		ShowTodoListPanel:                 settings.ShowTodoListPanel,
		ShowTurnChangedFiles:              settings.ShowTurnChangedFiles,
		ShowTodoListPanelOnlyWhenNotEmpty: settings.ShowTodoListPanelOnlyWhenNotEmpty,
		ShowReleaseNotification:           settings.ShowReleaseNotification,
		ReleaseNotesLastSeenVersion:       settings.ReleaseNotesLastSeenVersion,
		LspAutoStartLanguages:             settings.LspAutoStartLanguages,
		LspAutoInstallLanguages:           settings.LspAutoInstallLanguages,
		LspServerConfigs:                  settings.LspServerConfigs,
		MarkdownPreviewByDefault:          settings.MarkdownPreviewByDefault,
		MarkdownPreviewWidth:              models.NormalizeMarkdownPreviewWidth(settings.MarkdownPreviewWidth),
		LspStatusLocation:                 models.NormalizeLspStatusLocation(settings.LspStatusLocation),
		SavedLayouts:                      settings.SavedLayouts,
		SidebarViews:                      settings.SidebarViews,
		SidebarViewsByWorkspace:           settings.SidebarViewsByWorkspace,
		SidebarActiveViewID:               settings.SidebarActiveViewID,
		SidebarDraft:                      settings.SidebarDraft,
		ThreadViews:                       settings.ThreadViews,
		ThreadActiveViewID:                settings.ThreadActiveViewID,
		ThreadViewDraft:                   settings.ThreadViewDraft,
		SidebarTaskPrefs:                  settings.SidebarTaskPrefs,
		SidebarTaskColorAutomation:        automaticColors,
		SidebarTaskColors:                 models.CloneSidebarTaskColors(settings.SidebarTaskColors),
		TaskCreateLastUsed:                settings.TaskCreateLastUsed,
		QuickChatLastUsedByWorkspace:      quickChatLastUsed,
		JiraSavedViews:                    settings.JiraSavedViews,
		JiraDefaultViewID:                 settings.JiraDefaultViewID,
		JiraTaskPresets:                   settings.JiraTaskPresets,
		GitHubSavedPresets:                settings.GitHubSavedPresets,
		GitHubDefaultQueryPresets:         settings.GitHubDefaultQueryPresets,
		GitLabSavedPresets:                settings.GitLabSavedPresets,
		DefaultUtilityAgentID:             settings.DefaultUtilityAgentID,
		DefaultUtilityModel:               settings.DefaultUtilityModel,
		DefaultUtilityAgentProfileID:      settings.DefaultUtilityAgentProfileID,
		KeyboardShortcuts:                 settings.KeyboardShortcuts,
		TerminalLinkBehavior:              settings.TerminalLinkBehavior,
		TerminalFontFamily:                settings.TerminalFontFamily,
		TerminalFontSize:                  settings.TerminalFontSize,
		ChangesPanelLayout:                settings.ChangesPanelLayout,
		LastSeenDisplay:                   models.NormalizeLastSeenDisplay(settings.LastSeenDisplay),
		MessageTimeDisplay:                models.NormalizeMessageTimeDisplay(settings.MessageTimeDisplay),
		AgentTabCloseBehavior:             models.NormalizeAgentTabCloseBehavior(settings.AgentTabCloseBehavior),
		SystemMetricsDisplay:              settings.SystemMetricsDisplay,
		AppStatusBarEnabled:               settings.AppStatusBarEnabled,
		SidebarFastActionsEnabled:         settings.SidebarFastActionsEnabled,
		SidebarNewTaskStyle:               settings.SidebarNewTaskStyle,
		SidebarHoverEnabled:               settings.SidebarHoverEnabled,
		SidebarHoverDelayMs:               settings.SidebarHoverDelayMs,
		ResolveSessionHostnames:           settings.ResolveSessionHostnames,
		AppStatusBarOrder:                 settings.AppStatusBarOrder,
		QuickChatTabOrderByWorkspace:      settings.QuickChatTabOrderByWorkspace,
		KanbanHiddenStepIDs:               settings.KanbanHiddenStepIDs,
		WorkflowIDsWithAutoHideEmptySteps: append([]string{}, settings.WorkflowIDsWithAutoHideEmptySteps...),
		RepositoryPickerSort:              settings.RepositoryPickerSort,
		KanbanSort:                        settings.KanbanSort,
		KanbanPriorityFilterTokens:        append([]string{}, settings.KanbanPriorityFilterTokens...),
		Revision:                          settings.Revision,
		UpdatedAt:                         settings.UpdatedAt.Format(time.RFC3339),
	}
}

func nonNilStrings(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}
