// Package jira implements the Jira/Atlassian Cloud integration: a single
// install-wide configuration plus per-workspace JQL issue watchers, a REST
// client for tickets and transitions, and the HTTP and WebSocket handlers that
// expose these capabilities to the frontend.
package jira

import (
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/integrations/optional"
)

// Auth method identifiers persisted in JiraConfig.AuthMethod.
const (
	// AuthMethodAPIToken is Atlassian Cloud's Basic auth with email + API token
	// minted at id.atlassian.com. Cloud-only — Server/DC instances reject it.
	AuthMethodAPIToken = "api_token"
	// AuthMethodSessionCookie wraps a JWT session cookie copied from DevTools.
	// Works against both Cloud and Server/DC since the cookie is the same shape.
	AuthMethodSessionCookie = "session_cookie"
	// AuthMethodPAT is Server/DC's Personal Access Token, sent as Bearer.
	// Created from the user's profile on the Jira instance. Server/DC-only —
	// Cloud doesn't accept Bearer for the Jira REST API.
	AuthMethodPAT = "pat"
	// AuthMethodOAuth is Atlassian's OAuth 2.0 (3LO) authorization code flow.
	// Cloud-only. A rotating refresh token keeps the session alive. API calls
	// use the Atlassian MCP server because its OAuth token does not work with
	// the direct Jira REST API.
	AuthMethodOAuth = "oauth"
)

// Instance type identifiers persisted in JiraConfig.InstanceType. Cloud sites
// (acme.atlassian.net) expose REST v3 and the token-paginated `/search/jql`;
// Server / Data Center (self-hosted) instances expose only REST v2 and the
// legacy `startAt`-paginated `/search`. The client branches on this field to
// pick the right endpoints — there is no autodetect.
const (
	InstanceTypeCloud  = "cloud"
	InstanceTypeServer = "server"
)

// JiraConfig is the workspace-scoped configuration for the Jira integration.
// The secret value (API token, PAT, or session cookie) is stored separately in
// the encrypted secret store.
type JiraConfig struct {
	TeamManaged       bool   `json:"team_managed" db:"team_managed"`
	CanManage         bool   `json:"can_manage" db:"-"`
	WorkspaceID       string `json:"workspaceId,omitempty" db:"workspace_id"`
	SiteURL           string `json:"siteUrl" db:"site_url"`
	Email             string `json:"email" db:"email"`
	AuthMethod        string `json:"authMethod" db:"auth_method"`
	InstanceType      string `json:"instanceType" db:"instance_type"`
	DefaultProjectKey string `json:"defaultProjectKey" db:"default_project_key"`
	HasSecret         bool   `json:"hasSecret" db:"-"`
	// SecretExpiresAt is populated for session_cookie auth when the cookie is
	// a JWT (cloud.session.token / tenant.session.token). Nil for api_token or
	// opaque session cookies.
	SecretExpiresAt *time.Time `json:"secretExpiresAt,omitempty" db:"-"`
	// ClientID is the client_id from OAuth Dynamic Client Registration.
	// Stored in the config row, not the secret store; it is not sensitive.
	// Only set when AuthMethod == AuthMethodOAuth.
	ClientID string `json:"clientId,omitempty" db:"client_id"`
	// CloudID is the Atlassian Cloud site ID resolved through the MCP server.
	// MCP tool requests use it to select the Jira site. Only set when
	// AuthMethod == AuthMethodOAuth.
	CloudID string `json:"cloudId,omitempty" db:"cloud_id"`
	// TokenExpiresAt is the OAuth access token expiry. The client refreshes
	// on-demand when a request hits this deadline. Only for AuthMethodOAuth.
	TokenExpiresAt *time.Time `json:"tokenExpiresAt,omitempty" db:"token_expires_at"`
	// LastCheckedAt / LastOk / LastError are written by the background auth
	// poller. They let the UI render a "connected/disconnected + checked Xs ago"
	// indicator without doing its own probing.
	LastCheckedAt *time.Time `json:"lastCheckedAt,omitempty" db:"last_checked_at"`
	LastOk        bool       `json:"lastOk" db:"last_ok"`
	LastError     string     `json:"lastError,omitempty" db:"last_error"`
	CreatedAt     time.Time  `json:"createdAt" db:"created_at"`
	UpdatedAt     time.Time  `json:"updatedAt" db:"updated_at"`
}

// SetConfigRequest is the payload sent by the UI to create or update the Jira
// configuration. When Secret is empty on update, the existing secret is
// retained; when non-empty it replaces the stored value.
type SetConfigRequest struct {
	TeamManaged       *bool  `json:"team_managed,omitempty"`
	SiteURL           string `json:"siteUrl"`
	Email             string `json:"email"`
	AuthMethod        string `json:"authMethod"`
	InstanceType      string `json:"instanceType"`
	DefaultProjectKey string `json:"defaultProjectKey"`
	Secret            string `json:"secret"`
	// ClientID is the OAuth app client_id (dynamically registered via MCP).
	// Only used when authMethod == "oauth". Stored in the config row, not
	// the secret store — it is not sensitive.
	ClientID string `json:"clientId"`
}

// TestConnectionResult reports what the backend learned when pinging Jira with
// the supplied credentials. It is used both to verify newly-entered credentials
// and to surface a meaningful error to the UI when they fail.
type TestConnectionResult struct {
	OK          bool   `json:"ok"`
	AccountID   string `json:"accountId,omitempty"`
	DisplayName string `json:"displayName,omitempty"`
	Email       string `json:"email,omitempty"`
	Error       string `json:"error,omitempty"`
}

// JiraTicket is the subset of Atlassian's issue payload that Kandev consumes.
// Kept small intentionally: the UI needs enough to prefill a task, show status,
// and surface a few familiar fields (assignee, reporter, priority) in the
// popover so users don't have to switch tabs to Jira.
type JiraTicket struct {
	ID             string            `json:"id"`
	Key            string            `json:"key"`
	Summary        string            `json:"summary"`
	Description    string            `json:"description"`
	StatusID       string            `json:"statusId"`
	StatusName     string            `json:"statusName"`
	StatusCategory string            `json:"statusCategory"` // "new" | "indeterminate" | "done"
	ProjectKey     string            `json:"projectKey"`
	IssueType      string            `json:"issueType"`
	IssueTypeIcon  string            `json:"issueTypeIcon,omitempty"`
	Priority       string            `json:"priority,omitempty"`
	PriorityIcon   string            `json:"priorityIcon,omitempty"`
	AssigneeName   string            `json:"assigneeName,omitempty"`
	AssigneeAvatar string            `json:"assigneeAvatar,omitempty"`
	ReporterName   string            `json:"reporterName,omitempty"`
	ReporterAvatar string            `json:"reporterAvatar,omitempty"`
	Updated        string            `json:"updated,omitempty"`
	URL            string            `json:"url"`
	Transitions    []JiraTransition  `json:"transitions"`
	Fields         map[string]string `json:"fields,omitempty"`
}

// JiraTransition is one of the workflow transitions available for a ticket at
// the time of fetch. Transition IDs are stable within a project but the set of
// available transitions changes with ticket status, so the UI must re-fetch
// after a transition.
type JiraTransition struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	ToStatusID   string `json:"toStatusId"`
	ToStatusName string `json:"toStatusName"`
}

// JiraProject is the minimal shape used by the project selector on the settings
// page.
type JiraProject struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	ID   string `json:"id"`
}

// JiraStatus is one workflow status defined for a project. Unlike the coarse
// three-bucket StatusCategory ("new" | "indeterminate" | "done"), Name is the
// project-specific workflow status the user actually sees on a ticket (e.g.
// "In Development", "Ready for review"). The status filter is built from these.
type JiraStatus struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	StatusCategory string `json:"statusCategory"` // "new" | "indeterminate" | "done"
}

// SearchResult is a page of tickets from a JQL search. Atlassian's
// /rest/api/3/search/jql endpoint is token-paginated and returns no total
// count, so the UI relies on IsLast and NextPageToken to walk pages.
type SearchResult struct {
	Tickets       []JiraTicket `json:"tickets"`
	MaxResults    int          `json:"maxResults"`
	IsLast        bool         `json:"isLast"`
	NextPageToken string       `json:"nextPageToken,omitempty"`
}

// SecretKey is the legacy secret-store key used for the old install-wide Jira
// token. New workspace-scoped configs use SecretKeyForWorkspace.
const SecretKey = "jira:singleton:token"

// SecretKeyForWorkspace returns the workspace-scoped Jira secret key.
func SecretKeyForWorkspace(workspaceID string) string {
	return "jira:" + workspaceID + ":token"
}

// OAuthAccessTokenKeyForWorkspace returns the secret-store key for the OAuth
// access token. The access token has a 15-minute TTL and is refreshed on-demand.
func OAuthAccessTokenKeyForWorkspace(workspaceID string) string {
	return "jira:" + workspaceID + ":oauth_access_token"
}

// OAuthRefreshTokenKeyForWorkspace returns the secret-store key for the OAuth
// refresh token. The refresh token is rotating — every refresh invalidates the
// old one and returns a new one.
func OAuthRefreshTokenKeyForWorkspace(workspaceID string) string {
	return "jira:" + workspaceID + ":oauth_refresh_token"
}

// LegacySecretKeyForWorkspace is kept for older tests/callers.
func LegacySecretKeyForWorkspace(workspaceID string) string {
	return SecretKeyForWorkspace(workspaceID)
}

// DefaultIssueWatchPollInterval is the polling cadence assigned to a watcher
// when the caller does not specify one. Five minutes balances freshness against
// Atlassian rate limits when many workspaces have watches configured.
const DefaultIssueWatchPollInterval = 300

// IssueWatch configures periodic JQL polling: a workspace-scoped watcher runs
// the JQL on a schedule and emits a NewJiraIssueEvent for each matching ticket
// the orchestrator hasn't already turned into a Kandev task.
//
// A watch may optionally bind a single repository (RepositoryID + BaseBranch);
// when set, watcher-created tasks launch in an isolated worktree of that repo.
// Empty = unbound, in which case the target workflow step's defaults determine
// where the resulting task runs (the historical repo-less behaviour).
type IssueWatch struct {
	CreatedByUserID string `json:"-" db:"created_by_user_id"`
	ID              string `json:"id" db:"id"`
	WorkspaceID     string `json:"workspaceId" db:"workspace_id"`
	WorkflowID      string `json:"workflowId" db:"workflow_id"`
	WorkflowStepID  string `json:"workflowStepId" db:"workflow_step_id"`
	// RepositoryID optionally binds watcher-created tasks to a repository so the
	// agent launches in an isolated worktree instead of a blank scratch checkout.
	// Empty = unbound. When set, the resulting task carries a single
	// (repository_id, base_branch) pair.
	RepositoryID string `json:"repositoryId" db:"repository_id"`
	// BaseBranch is the branch the per-task worktree is cut from. Empty defaults
	// to the repository's default branch (resolved at create/update time).
	// Meaningful only when RepositoryID is set.
	BaseBranch          string `json:"baseBranch" db:"base_branch"`
	JQL                 string `json:"jql" db:"jql"`
	AgentProfileID      string `json:"agentProfileId" db:"agent_profile_id"`
	ExecutorProfileID   string `json:"executorProfileId" db:"executor_profile_id"`
	Prompt              string `json:"prompt" db:"prompt"`
	Enabled             bool   `json:"enabled" db:"enabled"`
	PollIntervalSeconds int    `json:"pollIntervalSeconds" db:"poll_interval_seconds"`
	// MaxInflightTasks caps how many open watcher-created tasks this watch can
	// hold at once. nil = uncapped. Values <= 0 are rejected at the API layer.
	// See docs/specs/tasks/system-design/wip-limit-pull-system.md for the open-task definition.
	MaxInflightTasks *int       `json:"maxInflightTasks,omitempty" db:"max_inflight_tasks"`
	LastPolledAt     *time.Time `json:"lastPolledAt,omitempty" db:"last_polled_at"`
	// LastError / LastErrorAt are stamped when the dispatch pipeline self-
	// heals the watcher (e.g. the bound agent profile was soft-deleted).
	// Empty for a healthy watcher.
	LastError   string     `json:"lastError,omitempty" db:"last_error"`
	LastErrorAt *time.Time `json:"lastErrorAt,omitempty" db:"last_error_at"`
	CreatedAt   time.Time  `json:"createdAt" db:"created_at"`
	UpdatedAt   time.Time  `json:"updatedAt" db:"updated_at"`
}

// IssueWatchTask deduplicates task creation per (watch, ticket) tuple. The
// UNIQUE constraint on (issue_watch_id, issue_key) prevents two concurrent
// pollers from racing to create duplicate tasks for the same ticket.
type IssueWatchTask struct {
	ID           string    `json:"id" db:"id"`
	IssueWatchID string    `json:"issueWatchId" db:"issue_watch_id"`
	IssueKey     string    `json:"issueKey" db:"issue_key"`
	IssueURL     string    `json:"issueUrl" db:"issue_url"`
	TaskID       string    `json:"taskId" db:"task_id"`
	CreatedAt    time.Time `json:"createdAt" db:"created_at"`
}

// NewJiraIssueEvent is published on the bus whenever the poller observes a
// ticket matching a watch that has no existing dedup row. The orchestrator
// consumes this to create (and optionally auto-start) a Kandev task.
type NewJiraIssueEvent struct {
	CreatedByUserID string `json:"created_by_user_id,omitempty"`
	IssueWatchID    string `json:"issueWatchId"`
	WorkspaceID     string `json:"workspaceId"`
	WorkflowID      string `json:"workflowId"`
	WorkflowStepID  string `json:"workflowStepId"`
	// RepositoryID / BaseBranch carry the watch's optional repository binding so
	// the orchestrator source can populate IssueTaskRequest.Repositories without
	// reloading the watch row. Empty RepositoryID = unbound (repo-less task).
	RepositoryID      string `json:"repositoryId,omitempty"`
	BaseBranch        string `json:"baseBranch,omitempty"`
	AgentProfileID    string `json:"agentProfileId"`
	ExecutorProfileID string `json:"executorProfileId"`
	Prompt            string `json:"prompt"`
	// MaxInflightTasks mirrors the watch row's per-watcher throttle cap so the
	// orchestrator's gate can read it without loading the row again. nil =
	// uncapped.
	MaxInflightTasks *int        `json:"maxInflightTasks,omitempty"`
	Issue            *JiraTicket `json:"issue"`
}

// CreateIssueWatchRequest is the payload for POST /api/v1/jira/watches/issue.
type CreateIssueWatchRequest struct {
	WorkspaceID         string `json:"workspaceId"`
	WorkflowID          string `json:"workflowId"`
	WorkflowStepID      string `json:"workflowStepId"`
	RepositoryID        string `json:"repositoryId"`
	BaseBranch          string `json:"baseBranch"`
	JQL                 string `json:"jql"`
	AgentProfileID      string `json:"agentProfileId"`
	ExecutorProfileID   string `json:"executorProfileId"`
	Prompt              string `json:"prompt"`
	PollIntervalSeconds int    `json:"pollIntervalSeconds"`
	MaxInflightTasks    *int   `json:"maxInflightTasks,omitempty"`
	Enabled             *bool  `json:"enabled,omitempty"`
}

// UpdateIssueWatchRequest is the payload for PATCH /api/v1/jira/watches/issue/:id.
// Most fields are pointers so callers can omit the ones they don't want to
// change. MaxInflightTasks uses optional.Int for tri-state PATCH semantics
// (absent = unchanged, null = uncapped, positive int = cap).
type UpdateIssueWatchRequest struct {
	WorkflowID          *string `json:"workflowId,omitempty"`
	WorkflowStepID      *string `json:"workflowStepId,omitempty"`
	RepositoryID        *string `json:"repositoryId,omitempty"`
	BaseBranch          *string `json:"baseBranch,omitempty"`
	JQL                 *string `json:"jql,omitempty"`
	AgentProfileID      *string `json:"agentProfileId,omitempty"`
	ExecutorProfileID   *string `json:"executorProfileId,omitempty"`
	Prompt              *string `json:"prompt,omitempty"`
	Enabled             *bool   `json:"enabled,omitempty"`
	PollIntervalSeconds *int    `json:"pollIntervalSeconds,omitempty"`
	// MaxInflightTasks is tri-state so a partial PATCH that omits the field
	// leaves the cap unchanged (a plain *int can't tell "omitted" from
	// "null"). Absent = unchanged, null = uncapped, positive int = cap.
	MaxInflightTasks optional.Int `json:"maxInflightTasks"`
}
