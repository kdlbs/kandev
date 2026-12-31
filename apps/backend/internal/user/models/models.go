package models

import (
	"encoding/json"
	"time"
)

const (
	MarkdownPreviewWidthCompact                = "compact"
	MarkdownPreviewWidthWide                   = "wide"
	MarkdownPreviewWidthFull                   = "full"
	MCPTaskAgentProfileDefaultCurrentTask      = "current_task"
	MCPTaskAgentProfileDefaultWorkspaceDefault = "workspace_default"
	LspStatusLocationToolbar                   = "toolbar"
	LspStatusLocationStatusBar                 = "status_bar"
)

// NormalizeMCPTaskAgentProfileDefault returns the canonical MCP task agent
// profile default: workspace_default is accepted as-is, anything else is
// coerced to current_task.
func NormalizeMCPTaskAgentProfileDefault(value string) string {
	if value == MCPTaskAgentProfileDefaultWorkspaceDefault {
		return value
	}
	return MCPTaskAgentProfileDefaultCurrentTask
}

// NormalizeMarkdownPreviewWidth preserves the original reading width for older or unknown settings.
func NormalizeMarkdownPreviewWidth(value string) string {
	switch value {
	case MarkdownPreviewWidthWide, MarkdownPreviewWidthFull:
		return value
	default:
		return MarkdownPreviewWidthCompact
	}
}

// NormalizeLspStatusLocation returns the canonical LSP status location:
// status_bar is accepted as-is, anything else is coerced to toolbar.
func NormalizeLspStatusLocation(value string) string {
	if value == LspStatusLocationStatusBar {
		return value
	}
	return LspStatusLocationToolbar
}

const (
	StartupPageTaskOverview = "task_overview"
	StartupPageLastTask     = "last_task"
	StartupPageThreads      = "threads"
)

// NormalizeStartupPage preserves supported choices and defaults to task_overview.
func NormalizeStartupPage(value string) string {
	if value == StartupPageLastTask || value == StartupPageThreads {
		return value
	}
	return StartupPageTaskOverview
}

const (
	LastSeenDisplayAbsolute = "absolute"
	LastSeenDisplayRelative = "relative"
)

// NormalizeLastSeenDisplay returns the canonical last-seen display mode:
// relative is accepted as-is, anything else is coerced to absolute.
func NormalizeLastSeenDisplay(value string) string {
	if value == LastSeenDisplayRelative {
		return value
	}
	return LastSeenDisplayAbsolute
}

const (
	// MessageTimeDisplayRelative selects the compact relative transcript label.
	MessageTimeDisplayRelative = "relative"
	// MessageTimeDisplayAbsoluteShort selects the regional short date and time.
	MessageTimeDisplayAbsoluteShort = "absolute_short"
	// MessageTimeDisplayAbsoluteLong selects the regional long date with seconds.
	MessageTimeDisplayAbsoluteLong = "absolute_long"
)

// NormalizeMessageTimeDisplay returns a supported transcript timestamp mode.
func NormalizeMessageTimeDisplay(value string) string {
	switch value {
	case MessageTimeDisplayAbsoluteShort, MessageTimeDisplayAbsoluteLong:
		return value
	default:
		return MessageTimeDisplayRelative
	}
}

const (
	AgentTabCloseBehaviorDeleteSession = "delete_session"
	AgentTabCloseBehaviorHidePanel     = "hide_panel"
)

// NormalizeAgentTabCloseBehavior preserves the opt-in panel-hide behavior;
// omitted and unknown values retain the established delete-session behavior.
func NormalizeAgentTabCloseBehavior(value string) string {
	if value == AgentTabCloseBehaviorHidePanel {
		return value
	}
	return AgentTabCloseBehaviorDeleteSession
}

const (
	// RoleAdmin unlocks user management and system settings mutation when
	// authentication is enabled. It does NOT grant visibility into other
	// users' workspaces (hard privacy isolation).
	RoleAdmin = "admin"
	// RoleMember is a regular authenticated user.
	RoleMember = "member"
	// RoleGuest reaches only workspaces it is an explicit member of. It is
	// never assigned by migration; an admin grants it deliberately.
	RoleGuest = "guest"

	// StatusActive marks a user that may log in.
	StatusActive = "active"
	// StatusDisabled marks a user whose access is revoked; all sessions and
	// API tokens are invalidated when this status is set.
	StatusDisabled = "disabled"
)

// NormalizeRole returns the canonical org role. Admin and guest are accepted
// as-is; anything else (including empty and unknown values) becomes member,
// which is the role every pre-guest account already had.
func NormalizeRole(value string) string {
	switch value {
	case RoleAdmin:
		return RoleAdmin
	case RoleGuest:
		return RoleGuest
	default:
		return RoleMember
	}
}

type User struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
	Status      string `json:"status"`
	// OrgID is the user's tenant. Empty means the account predates
	// organizations or the tenancy migration has not run.
	OrgID string `json:"org_id,omitempty"`
	// IsOperator marks the instance operator tier: managing organizations,
	// feature toggles and instance configuration. It grants NO access inside
	// any organization, including the operator's own.
	IsOperator bool      `json:"is_operator,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type UserSettings struct {
	UserID                            string                            `json:"user_id"`
	WorkspaceID                       string                            `json:"workspace_id"`
	KanbanViewMode                    string                            `json:"kanban_view_mode"`
	StartupPage                       string                            `json:"startup_page"`
	WorkflowFilterID                  string                            `json:"workflow_filter_id"`
	WorkflowFilterIDs                 []string                          `json:"workflow_filter_ids"`
	RepositoryIDs                     []string                          `json:"repository_ids"`
	TasksListSort                     string                            `json:"tasks_list_sort"`
	TasksListGroup                    string                            `json:"tasks_list_group"`
	TasksListShowDetails              bool                              `json:"tasks_list_show_details"`
	InitialSetupComplete              bool                              `json:"initial_setup_complete"`
	PreferredShell                    string                            `json:"preferred_shell"`
	DefaultEditorID                   string                            `json:"default_editor_id"`
	EnablePreviewOnClick              bool                              `json:"enable_preview_on_click"`
	EscapeCancelsAgent                bool                              `json:"escape_cancels_agent"`
	ChatSubmitKey                     string                            `json:"chat_submit_key"` // "enter" | "cmd_enter"
	ReviewAutoMarkOnScroll            bool                              `json:"review_auto_mark_on_scroll"`
	ChangesPanelShowIgnored           bool                              `json:"changes_panel_show_ignored"`
	FilesPanelShowIgnored             bool                              `json:"files_panel_show_ignored"`
	ConfirmTaskArchive                bool                              `json:"confirm_task_archive"`
	PreventAutoStartAgentOnOpen       bool                              `json:"prevent_auto_start_agent_on_open"`
	UnreadDivider                     bool                              `json:"unread_divider"`
	UnreadTaskDot                     bool                              `json:"unread_task_dot"`
	UnreadTaskDotHideDelaySeconds     int                               `json:"unread_task_dot_hide_delay_seconds"`
	ShowMediumPriorityIcon            bool                              `json:"show_medium_priority_icon"`
	AgentGeneratedTaskTitles          bool                              `json:"agent_generated_task_titles"`
	PromptSuggestions                 bool                              `json:"prompt_suggestions"`
	AutoFocusNewTasks                 bool                              `json:"auto_focus_new_tasks"`
	MCPTaskAgentProfileDefault        string                            `json:"mcp_task_agent_profile_default"`
	ShowAnchoredPromptBar             bool                              `json:"show_anchored_prompt_bar"` // desktop-only sticky last-prompt bar
	ShowScrollToLastPrompt            bool                              `json:"show_scroll_to_last_prompt"`
	ShowScrollToStart                 bool                              `json:"show_scroll_to_start"`
	ShowTranscriptAutoScrollControl   bool                              `json:"show_transcript_auto_scroll_control"`
	ShowTodoListPanel                 bool                              `json:"show_todo_list_panel"`
	ShowTodoListPanelOnlyWhenNotEmpty bool                              `json:"show_todo_list_panel_only_when_not_empty"`
	ShowTurnChangedFiles              bool                              `json:"show_turn_changed_files"`
	ShowReleaseNotification           bool                              `json:"show_release_notification"`
	ReleaseNotesLastSeenVersion       string                            `json:"release_notes_last_seen_version"`
	LspAutoStartLanguages             []string                          `json:"lsp_auto_start_languages"`
	LspAutoInstallLanguages           []string                          `json:"lsp_auto_install_languages"`
	LspServerConfigs                  map[string]map[string]interface{} `json:"lsp_server_configs"`
	MarkdownPreviewByDefault          bool                              `json:"markdown_preview_by_default"`
	MarkdownPreviewWidth              string                            `json:"markdown_preview_width"`
	LspStatusLocation                 string                            `json:"lsp_status_location"`
	SavedLayouts                      []SavedLayout                     `json:"saved_layouts"`
	SidebarViewsByWorkspace           map[string]SidebarWorkspaceState  `json:"sidebar_views_by_workspace"`
	SidebarLayoutsByWorkspace         map[string]SidebarLayout          `json:"sidebar_layouts_by_workspace"`
	OfficeTaskFiltersByWorkspace      map[string]OfficeTaskFilters      `json:"office_task_filters_by_workspace"`
	SidebarWorkspaceVersion           int                               `json:"sidebar_workspace_version"`
	SidebarViews                      []SidebarView                     `json:"sidebar_views"`
	SidebarActiveViewID               string                            `json:"sidebar_active_view_id"`
	SidebarDraft                      *SidebarViewDraft                 `json:"sidebar_draft"`
	ThreadViews                       []ThreadView                      `json:"thread_views"`
	ThreadActiveViewID                string                            `json:"thread_active_view_id"`
	ThreadViewDraft                   *ThreadViewDraft                  `json:"thread_view_draft"`
	SidebarTaskPrefs                  SidebarTaskPrefs                  `json:"sidebar_task_prefs"`
	SidebarTaskColorAutomation        SidebarTaskColorAutomation        `json:"sidebar_task_color_automation"`
	SidebarTaskColors                 map[string]*string                `json:"sidebar_task_colors"`
	TaskCreateLastUsed                TaskCreateLastUsed                `json:"task_create_last_used"`
	QuickChatLastUsedByWorkspace      map[string]QuickChatLastUsed      `json:"quick_chat_last_used_by_workspace"`
	JiraSavedViews                    json.RawMessage                   `json:"jira_saved_views"`
	JiraDefaultViewID                 string                            `json:"jira_default_view_id"`
	JiraTaskPresets                   json.RawMessage                   `json:"jira_task_presets"`
	GitHubSavedPresets                json.RawMessage                   `json:"github_saved_presets"`
	GitHubDefaultQueryPresets         json.RawMessage                   `json:"github_default_query_presets"`
	GitLabSavedPresets                json.RawMessage                   `json:"gitlab_saved_presets"`
	DefaultUtilityAgentID             string                            `json:"default_utility_agent_id"` // Default inference agent for utility agents
	DefaultUtilityModel               string                            `json:"default_utility_model"`    // Default model for utility agents
	DefaultUtilityAgentProfileID      string                            `json:"default_utility_agent_profile_id"`
	KeyboardShortcuts                 map[string]interface{}            `json:"keyboard_shortcuts"`     // User-configured keyboard shortcut overrides
	TerminalLinkBehavior              string                            `json:"terminal_link_behavior"` // "new_tab" | "browser_panel"
	TerminalFontFamily                string                            `json:"terminal_font_family"`
	TerminalFontSize                  int                               `json:"terminal_font_size"`
	ChangesPanelLayout                string                            `json:"changes_panel_layout"` // "flat" | "tree"
	LastSeenDisplay                   string                            `json:"last_seen_display"`    // "absolute" | "relative"
	MessageTimeDisplay                string                            `json:"message_time_display"`
	AgentTabCloseBehavior             string                            `json:"agent_tab_close_behavior"`
	SystemMetricsDisplay              SystemMetricsDisplaySettings      `json:"system_metrics_display"`
	AppStatusBarEnabled               bool                              `json:"app_status_bar_enabled"`
	SidebarFastActionsEnabled         bool                              `json:"sidebar_fast_actions_enabled"`
	SidebarNewTaskStyle               string                            `json:"sidebar_new_task_style"`
	SidebarHoverEnabled               bool                              `json:"sidebar_hover_enabled"`
	SidebarHoverDelayMs               int                               `json:"sidebar_hover_delay_ms"`
	ResolveSessionHostnames           bool                              `json:"resolve_session_hostnames"`
	AppStatusBarOrder                 AppStatusBarOrder                 `json:"app_status_bar_order"`
	QuickChatTabOrderByWorkspace      map[string][]string               `json:"quick_chat_tab_order_by_workspace"`
	KanbanHiddenStepIDs               map[string][]string               `json:"kanban_hidden_step_ids"`
	WorkflowIDsWithAutoHideEmptySteps []string                          `json:"workflow_ids_with_auto_hide_empty_steps"`
	RepositoryPickerSort              string                            `json:"repository_picker_sort"`
	KanbanSort                        string                            `json:"kanban_sort"`
	KanbanPriorityFilterTokens        []string                          `json:"kanban_priority_filter_tokens"`
	Revision                          int64                             `json:"revision"`
	CreatedAt                         time.Time                         `json:"created_at"`
	UpdatedAt                         time.Time                         `json:"updated_at"`
}

type SystemMetricsDisplaySettings struct {
	ShowInTopbar bool `json:"show_in_topbar"`
	// Simplified is the legacy display flag retained for stored preferences.
	Simplified bool `json:"simplified"`
	// SessionVisibility controls the composer's session meters. Empty means
	// SessionVisibilityActive.
	SessionVisibility string `json:"session_visibility,omitempty"`
	// Labels is nil until the user changes them. An empty label shows only
	// the ring.
	Labels *SystemMetricsLabels `json:"labels,omitempty"`
	// Indicator is labels, icons or none. Empty resolves from Simplified.
	Indicator string `json:"indicator,omitempty"`
	// Rings is nil until explicitly saved. Nil resolves from Simplified.
	Rings *bool `json:"rings,omitempty"`
	// Values is nil until explicitly saved. Nil means on.
	Values *bool `json:"values,omitempty"`
	// SessionDetailsTrigger is click or hover. Empty means click.
	SessionDetailsTrigger string `json:"session_details_trigger,omitempty"`
	// CollectAllSessions is nil until explicitly saved. Nil means on.
	CollectAllSessions *bool `json:"collect_all_sessions,omitempty"`
}

// WantsAllSessionCollection defaults on when the preference is absent.
func (s SystemMetricsDisplaySettings) WantsAllSessionCollection() bool {
	return s.CollectAllSessions == nil || *s.CollectAllSessions
}

func (s SystemMetricsDisplaySettings) EffectiveIndicator() string {
	if s.Indicator != "" {
		return s.Indicator
	}
	if s.Simplified {
		return SystemMetricsIndicatorIcons
	}
	return SystemMetricsIndicatorLabels
}

func (s SystemMetricsDisplaySettings) EffectiveRings() bool {
	if s.Rings != nil {
		return *s.Rings
	}
	return !s.Simplified
}

func (s SystemMetricsDisplaySettings) EffectiveValues() bool {
	if s.Values != nil {
		return *s.Values
	}
	return true
}

func (s SystemMetricsDisplaySettings) EffectiveSessionDetailsTrigger() string {
	if s.SessionDetailsTrigger == SessionDetailsTriggerHover {
		return SessionDetailsTriggerHover
	}
	return SessionDetailsTriggerClick
}

// SystemMetricsLabels are the short texts next to the compact meters.
type SystemMetricsLabels struct {
	CPU    string `json:"cpu"`
	Memory string `json:"memory"`
	Disk   string `json:"disk"`
}

// SystemMetricsLabelMaxLength is counted in characters.
const SystemMetricsLabelMaxLength = 6

const (
	SessionVisibilityActive = "active"
	SessionVisibilityAlways = "always"
	SessionVisibilityOff    = "off"
)

const (
	SystemMetricsIndicatorLabels = "labels"
	SystemMetricsIndicatorIcons  = "icons"
	SystemMetricsIndicatorNone   = "none"
)

const (
	SessionDetailsTriggerClick = "click"
	SessionDetailsTriggerHover = "hover"
)

type AppStatusBarOrder struct {
	LeftItemIDs  []string `json:"left_item_ids"`
	RightItemIDs []string `json:"right_item_ids"`
}

// SavedLayout represents a user-saved dockview layout configuration.
type SavedLayout struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	IsDefault bool            `json:"is_default"`
	Layout    json.RawMessage `json:"layout"`
	CreatedAt string          `json:"created_at"`
}

// SidebarView represents a user-saved sidebar filter/sort/group preset.
// The payload is stored and returned as-is; the server does not interpret
// clause values beyond passing them through.
type SidebarView struct {
	ID                      string                          `json:"id"`
	Name                    string                          `json:"name"`
	Filters                 []SidebarViewClause             `json:"filters"`
	Sort                    SidebarViewSort                 `json:"sort"`
	Group                   string                          `json:"group"`
	GroupIndent             *bool                           `json:"group_indent,omitempty"`
	CollapsedGroups         []string                        `json:"collapsed_groups"`
	TaskRow                 *SidebarTaskRowPresentation     `json:"task_row,omitempty"`
	GeneratedPluginGrouping *SidebarGeneratedPluginGrouping `json:"generated_plugin_grouping,omitempty"`
}

type SidebarGeneratedPluginGrouping struct {
	Reference string `json:"reference"`
	Name      string `json:"name"`
}

type SidebarViewClause struct {
	ID        string          `json:"id"`
	Dimension string          `json:"dimension"`
	Op        string          `json:"op"`
	Value     json.RawMessage `json:"value"`
}

type SidebarViewSort struct {
	Key       string                     `json:"key"`
	Direction string                     `json:"direction"`
	Color     string                     `json:"color,omitempty"`
	ThenBy    []SidebarViewSortCriterion `json:"then_by,omitempty"`
}

type SidebarViewSortCriterion struct {
	Key       string `json:"key"`
	Direction string `json:"direction"`
	Color     string `json:"color,omitempty"`
}

type SidebarViewDraft struct {
	BaseViewID      string                      `json:"base_view_id"`
	Filters         []SidebarViewClause         `json:"filters"`
	Sort            SidebarViewSort             `json:"sort"`
	Group           string                      `json:"group"`
	GroupIndent     *bool                       `json:"group_indent,omitempty"`
	CollapsedGroups []string                    `json:"collapsed_groups,omitempty"`
	TaskRow         *SidebarTaskRowPresentation `json:"task_row,omitempty"`
}

// SidebarTaskRowPresentation controls the optional metadata and trailing
// presentation for a task row in a saved sidebar view.
type SidebarTaskRowPresentation struct {
	DetailsEnabled bool     `json:"details_enabled"`
	DetailOrder    []string `json:"detail_order"`
	VisibleDetails []string `json:"visible_details"`
	Trailing       string   `json:"trailing"`
}

// DefaultSidebarTaskRowPresentation returns the presentation used by the
// original sidebar layout.
func DefaultSidebarTaskRowPresentation() *SidebarTaskRowPresentation {
	return &SidebarTaskRowPresentation{
		DetailsEnabled: true,
		DetailOrder:    []string{"relative_time", "repository", "pull_request_number"},
		VisibleDetails: []string{"relative_time", "repository", "pull_request_number"},
		Trailing:       "git_changes",
	}
}

type SidebarTaskPrefs struct {
	PinnedTaskIDs          []string            `json:"pinned_task_ids"`
	OrderedTaskIDs         []string            `json:"ordered_task_ids"`
	SubtaskOrderByParentID map[string][]string `json:"subtask_order_by_parent_id"`
}

type TaskCreateLastUsed struct {
	RepositoryID                string                                `json:"repository_id"`
	Branch                      string                                `json:"branch"`
	AgentProfileID              string                                `json:"agent_profile_id"`
	ExecutorProfileID           string                                `json:"executor_profile_id"`
	WorkflowIDsByWorkspace      map[string]string                     `json:"workflow_ids_by_workspace"`
	WorkspaceSourcesByWorkspace map[string][]TaskCreateLastUsedSource `json:"workspace_sources_by_workspace,omitempty"`
}

type QuickChatLastUsed struct {
	AgentProfileID    string                     `json:"agent_profile_id"`
	ExecutorID        string                     `json:"executor_id"`
	ExecutorProfileID string                     `json:"executor_profile_id"`
	WorkspaceSources  []TaskCreateLastUsedSource `json:"workspace_sources"`
}

// TaskCreateLastUsedSource is the durable, workspace-scoped source descriptor
// used to restore the ordered contents of a new task draft.
type TaskCreateLastUsedSource struct {
	Kind           string `json:"kind"`
	RepositoryID   string `json:"repository_id,omitempty"`
	LocalPath      string `json:"local_path,omitempty"`
	GitHubURL      string `json:"github_url,omitempty"`
	RemoteURL      string `json:"remote_url,omitempty"`
	Provider       string `json:"provider,omitempty"`
	ProviderHost   string `json:"provider_host,omitempty"`
	ProviderScope  string `json:"provider_scope,omitempty"`
	ProviderRepoID string `json:"provider_repo_id,omitempty"`
	ProviderOwner  string `json:"provider_owner,omitempty"`
	ProviderName   string `json:"provider_name,omitempty"`
	CheckoutSource string `json:"checkout_source,omitempty"`
	ExpectedOrigin string `json:"expected_origin,omitempty"`
	BaseBranch     string `json:"base_branch,omitempty"`
	CheckoutBranch string `json:"checkout_branch,omitempty"`
	BranchPolicyID string `json:"branch_policy_id,omitempty"`
	PRNumber       int    `json:"pr_number,omitempty"`
	DisplayName    string `json:"display_name,omitempty"`
}

// AgentProfileRecentUseContext identifies an operational selector whose
// profile order is remembered independently from user settings.
type AgentProfileRecentUseContext string

const (
	AgentProfileRecentUseTaskCreate  AgentProfileRecentUseContext = "task_create"
	AgentProfileRecentUseTaskSession AgentProfileRecentUseContext = "task_session"
	AgentProfileRecentUseQuickChat   AgentProfileRecentUseContext = "quick_chat"
	AgentProfileRecentUseConfigChat  AgentProfileRecentUseContext = "config_chat"
)

const (
	AgentProfileRecentUseMaxProfiles       = 10
	AgentProfileRecentUseMaxContexts       = 4
	AgentProfileRecentUseMaxProfileIDBytes = 255
)

// SupportedAgentProfileRecentUseContexts returns the closed set of contexts
// that may be persisted for a user.
func SupportedAgentProfileRecentUseContexts() []AgentProfileRecentUseContext {
	return []AgentProfileRecentUseContext{
		AgentProfileRecentUseTaskCreate,
		AgentProfileRecentUseTaskSession,
		AgentProfileRecentUseQuickChat,
		AgentProfileRecentUseConfigChat,
	}
}

// IsAgentProfileRecentUseContext reports whether context is supported.
func IsAgentProfileRecentUseContext(context AgentProfileRecentUseContext) bool {
	switch context {
	case AgentProfileRecentUseTaskCreate,
		AgentProfileRecentUseTaskSession,
		AgentProfileRecentUseQuickChat,
		AgentProfileRecentUseConfigChat:
		return true
	default:
		return false
	}
}

// AgentProfileRecentUse is the persisted move-to-front history for one user
// and operational selector context.
type AgentProfileRecentUse struct {
	UserID     string                       `json:"user_id"`
	Context    AgentProfileRecentUseContext `json:"context"`
	ProfileIDs []string                     `json:"profile_ids"`
	Revision   int64                        `json:"revision"`
	UpdatedAt  time.Time                    `json:"updated_at"`
}

const (
	RepositoryRecentUseMaxRepositories = 25
	RepositoryRecentUseMaxIDBytes      = 255
)

// RepositoryRecentUse is the bounded move-to-front history for one user and
// workspace.
type RepositoryRecentUse struct {
	UserID        string    `json:"user_id"`
	WorkspaceID   string    `json:"workspace_id"`
	RepositoryIDs []string  `json:"repository_ids"`
	Revision      int64     `json:"revision"`
	UpdatedAt     time.Time `json:"updated_at"`
}

const RepositoryPickerSortDefault = "recent"

func NormalizeRepositoryPickerSort(value string) string {
	switch value {
	case "frequent", "alphabetical":
		return value
	default:
		return RepositoryPickerSortDefault
	}
}
