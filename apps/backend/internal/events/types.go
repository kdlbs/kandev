// Package events provides event types and utilities for the Kandev event system.
package events

// PromptsChanged invalidates instance-wide saved prompt caches without carrying content.
const PromptsChanged = "prompts.changed"

// Event types for tasks
const (
	TaskCreated              = "task.created"
	TaskUpdated              = "task.updated"
	TaskStateChanged         = "task.state_changed"
	TaskDeleted              = "task.deleted"
	TaskMoved                = "task.moved" // Manual step change via MoveTask
	TaskQueuePromoted        = "task.queue_promoted"
	AgentSubscriptionChanged = "agent_subscription.changed"
	// TaskReordered fires when a within-step band reorder commits
	// (REQ-TASKS-KANBAN-TASK-REORDERING-001.16). Payload:
	// {workflow_step_id, band, revision, tasks: [{id, position}]}, the whole
	// step's non-hidden tasks in both bands. Deliberately not task.moved
	// (.21) and not one task.updated per task.
	TaskReordered                  = "task.reordered"
	SessionWorkspaceSourcesUpdated = "session.workspace_sources.updated"
	SessionTurnChangesUpdated      = "session.turn.changes.updated"
	// TaskDependenciesResolved fires when a task's last unresolved dependency
	// completes successfully. Payload: {task_id, resolved_by_task_id}.
	TaskDependenciesResolved = "task.dependencies_resolved"
	// TaskDependencyFailed fires when a blocked task's chain halts because a
	// predecessor failed or was cancelled. Payload:
	// {task_id, failed_task_id, failed_state}.
	TaskDependencyFailed = "task.dependency_failed"
	// TaskStalled fires when the session reconciliation sweep observes a task
	// holding an active session with no live execution behind it and no
	// session events or messages for longer than the stall threshold.
	// Detection only: the event never accompanies a state transition, a
	// synthesized decision, or a queued run. Payload:
	// {task_id, workspace_id, session_ids, stalled_for, last_event_at}.
	TaskStalled = "task.stalled"
)

// Event types for plugin-backed canvas lifecycle changes. Payloads contain
// only canvas identity, scope, status, and release metadata. They never carry
// source files, application state, or runtime capabilities.
const (
	CanvasCreated                   = "canvas.created"
	CanvasUpdated                   = "canvas.updated"
	CanvasReleaseActivated          = "canvas.release.activated"
	CanvasReleasePermissionRequired = "canvas.release.permission_required"
	CanvasPromoted                  = "canvas.promoted"
	CanvasWorkspaceDataEnabled      = "canvas.workspace_data_enabled"
	CanvasArchived                  = "canvas.archived"
	CanvasRestored                  = "canvas.restored"
	CanvasRemoved                   = "canvas.removed"
)

// CoordinatorUpdated fires after a proposal write (insert, claim, reclaim,
// complete, fail or reject) or a stall upsert, never plain coordinator CRUD.
// Payload: {workspace_id, coordinator_id, open_proposals}
// (docs/specs/coordinator/system-design/proposals.md#events, Build decision
// 13). Publishing sites land with tasks 03, 04 and 07.
const CoordinatorUpdated = "coordinator.updated"

// Event types for office task tree controls.
const (
	OfficeTaskTreeHoldCreated  = "task.tree_hold_created"
	OfficeTaskTreeHoldReleased = "task.tree_hold_released"
)

// Event types for workspaces
const (
	WorkspaceCreated = "workspace.created"
	WorkspaceUpdated = "workspace.updated"
	WorkspaceDeleted = "workspace.deleted"
)

// Event types for workflows
const (
	WorkflowCreated = "workflow.created"
	WorkflowUpdated = "workflow.updated"
	WorkflowDeleted = "workflow.deleted"
	// WorkflowCompletionUpdated invalidates the bounded task projection after a
	// durable provider-backed automatic-exit evaluation changes.
	WorkflowCompletionUpdated = "workflow.completion_updated"
	// WorkflowCompletionRetryRequested queues one explicit, authorized recheck.
	WorkflowCompletionRetryRequested = "workflow.completion_retry_requested"
	// WorkflowVerificationUpdated invalidates trusted external verification
	// wait readers after criteria or evidence change.
	WorkflowVerificationUpdated = "workflow.verification_updated"
)

// Event types for workflow steps
const (
	WorkflowStepCreated = "workflow_step.created"
	WorkflowStepUpdated = "workflow_step.updated"
	WorkflowStepDeleted = "workflow_step.deleted"
	// WorkflowStepCompletionSignaled fires when an agent (or the manual
	// fallback button) signals that the current workflow step is complete
	// for a given (task, session) — ADR 0015. The orchestrator subscriber
	// reads the pending bag on TaskSession.Metadata and drives the
	// transition.
	WorkflowStepCompletionSignaled = "workflow.step_completion_signaled"
)

// Event types for comments
const (
	MessageAdded   = "message.added"
	MessageUpdated = "message.updated"
	MessageDeleted = "message.deleted"
	SessionRemoved = "session.removed"
)

// Event types for message queue
const (
	MessageQueueStatusChanged = "message.queue.status_changed"
)

// Event types for task sessions
const (
	TaskSessionStateChanged = "task_session.state_changed"
	// TaskSessionTurnFailed identifies a resumable error after automatic recovery stopped.
	TaskSessionTurnFailed = "task_session.turn_failed"
	// SessionPendingActionChanged carries the compact, workspace-scoped
	// pending-action projection for one session. It contains no transcript
	// content and lets inactive session selectors stay current.
	SessionPendingActionChanged = "session.pending_action_changed"
	// SessionWorkspaceRecoveryChanged carries the path-free recovery projection
	// to every subscribed conversation bound to the same task environment.
	SessionWorkspaceRecoveryChanged = "session.workspace_recovery.changed"
	// TaskSessionActivityChanged fires when a session's fine-grained activity
	// flips — a RUNNING foreground turn moving between actively generating and
	// idle-on-background-work, or detached background work starting/finishing
	// under a settled coarse state — without any change to the coarse session
	// state. It carries the fine-grained busy signal (ADR-0049) so the
	// operator-facing composer and status indicator can distinguish
	// "generating" from "waiting on spawned background work".
	TaskSessionActivityChanged = "task_session.activity_changed"
	// TaskSessionCancellationChanged fires when a cancellation request starts
	// or the last overlapping request finishes for a session.
	TaskSessionCancellationChanged = "task_session.cancellation_changed"
	// TaskSessionErrorChanged is emitted when a recoverable agent error is
	// created, replaced, or dismissed. It is a bounded status source; the
	// error message itself is projected into the task summary rather than
	// streamed to task-list subscribers.
	TaskSessionErrorChanged = "task_session.error_changed"
	// TaskSessionRuntimeStorageChanged carries an owner-verified advisory
	// capacity observation. It is independent of journal writes and transcript
	// persistence.
	TaskSessionRuntimeStorageChanged = "task_session.runtime_storage_changed"
	// TaskSessionRecoverySummaryChanged carries the revisioned remote recovery
	// projection for one authorized session.
	TaskSessionRecoverySummaryChanged = "task_session.recovery_summary_changed"

	// TaskSessionReadCursorChanged carries a session's persisted read cursor
	// (last_read_message_id and its created_at) after a write. The task
	// status projector derives the task unread aggregate from it. reset is
	// true only when a test route force-set a possibly lower cursor.
	TaskSessionReadCursorChanged = "task_session.read_cursor_changed"
)

// TaskStatusSummaryUpdated is a complete replacement projection for one
// task. Consumers should subscribe to this event instead of session streams
// when they only need sidebar/task-switcher status.
const TaskStatusSummaryUpdated = "task.status_summary.updated"

// Event types for task plans
const (
	TaskPlanCreated            = "task_plan.created"
	TaskPlanUpdated            = "task_plan.updated"
	TaskPlanDeleted            = "task_plan.deleted"
	TaskPlanRevisionCreated    = "task_plan.revision.created"
	TaskPlanReverted           = "task_plan.reverted"
	TaskPlanCommentsChanged    = "task_plan.comments.changed"
	TaskPreviewFeedbackChanged = "task.preview_feedback.changed"
)

// Event types for task walkthroughs (agent-authored guided code tours)
const (
	TaskWalkthroughCreated = "task_walkthrough.created"
	TaskWalkthroughUpdated = "task_walkthrough.updated"
	TaskWalkthroughDeleted = "task_walkthrough.deleted"
)

// Event types for native code review (agent-authored anchored findings)
const (
	TaskReviewRunUpdated        = "task_review.run_updated"
	TaskReviewFindingsPublished = "task_review.findings_published"
	TaskReviewFindingUpdated    = "task_review.finding_updated"
	TaskReviewCleared           = "task_review.cleared"
)

// Event types for session turns
const (
	TurnStarted   = "turn.started"
	TurnCompleted = "turn.completed"
	TurnRemoved   = "turn.removed"
)

// SecretChanged is published after a secret write through the secrets API.
// Its payload carries only routing fields: workspace_id for workspace readers,
// actor_user_id and personal for account-owned changes. It never contains a
// secret ID, name, value, or policy.
const SecretChanged = "secret.changed"

// Event types for repositories
const (
	RepositoryCreated = "repository.created"
	RepositoryUpdated = "repository.updated"
	RepositoryDeleted = "repository.deleted"
)

// Event types for repository sets
const (
	RepositorySetCreated = "repository_set.created"
	RepositorySetUpdated = "repository_set.updated"
	RepositorySetDeleted = "repository_set.deleted"
)

// Event types for repository branch policies.
const (
	RepositoryBranchPolicyCreated = "repository_branch_policy.created"
	RepositoryBranchPolicyUpdated = "repository_branch_policy.updated"
	RepositoryBranchPolicyDeleted = "repository_branch_policy.deleted"
)

// Event types for repository scripts
const (
	RepositoryScriptCreated = "repository.script.created"
	RepositoryScriptUpdated = "repository.script.updated"
	RepositoryScriptDeleted = "repository.script.deleted"
)

// Event types for executors
const (
	ExecutorCreated = "executor.created"
	ExecutorUpdated = "executor.updated"
	ExecutorDeleted = "executor.deleted"
	// ExecutorReachabilityChanged is published only when a probe or a
	// connection-configuration reset actually changes the stored state or
	// reason — a steady host never publishes.
	ExecutorReachabilityChanged = "executor.reachability.changed"
)

// Event types for executor profiles
const (
	ExecutorProfileCreated = "executor.profile.created"
	ExecutorProfileUpdated = "executor.profile.updated"
	ExecutorProfileDeleted = "executor.profile.deleted"
	// ExecutorEnvironmentSetupUpdated invalidates the profile's environment
	// setup read model; clients refetch the profile-scoped snapshot.
	ExecutorEnvironmentSetupUpdated = "executor.environment_setup.updated"
)

// Event types for executor preparation
const (
	ExecutorPrepareProgress  = "executor.prepare.progress"
	ExecutorPrepareCompleted = "executor.prepare.completed"
)

// Event types for users
const (
	UserSettingsUpdated              = "user.settings.updated"
	UserAgentProfileRecentUseUpdated = "user.agent_profile_recent_use.updated"
	UserRepositoryRecentUseUpdated   = "user.repository_recent_use.updated"
	AuthSessionHostnameResolved      = "auth.session.hostname.resolved"
)

// PluginUserStateUpdated fires after a successful write/delete on a
// plugin's per-user storage route (/api/plugins/:id/user-state/...). The
// event payload carries only keys (pluginId/scope/scopeId/key/writerId),
// never the stored value — see
// docs/decisions/2026-08-01-per-user-plugin-storage.md. Routed to the
// writing user's own WS connections only, via UserEventBroadcaster.
const PluginUserStateUpdated = "plugin.user-state.updated"

// PluginSidebarGroupingUpdated carries only provider identity and an optional
// workspace. Catalog changes carry catalog=true without any workspace data.
const PluginSidebarGroupingUpdated = "plugins.sidebar-grouping.updated"

// Event types for system maintenance jobs (VACUUM, factory reset, snapshot
// create/restore, disk walk). Published by internal/system/jobs.Tracker on
// every state transition and broadcast to all WebSocket clients.
const (
	SystemJobUpdate                  = "system.job.update"
	SystemStorageAnalysisUpdated     = "system.storage.analysis.updated"
	SystemDatabaseMaintenanceUpdated = "system.database.maintenance.updated"
	AgentRuntimeAvailabilityChanged  = "system.agent_runtime.availability_changed"
)

// Event types for environments
const (
	EnvironmentCreated = "environment.created"
	EnvironmentUpdated = "environment.updated"
	EnvironmentDeleted = "environment.deleted"
)

// Event types for agent profiles (settings)
const (
	AgentProfileCreated = "agent_profile.created"
	AgentProfileUpdated = "agent_profile.updated"
	AgentProfileDeleted = "agent_profile.deleted"
)

// Event types for agents
const (
	AgentStarted           = "agent.started"
	AgentRunning           = "agent.running"
	AgentBootReady         = "agent.boot_ready"  // Agent's ACP session initialized, ready to receive its first prompt. Distinct from AgentReady so the orchestrator can tell a boot signal apart from a turn-end without flag-based disambiguation.
	AgentReady             = "agent.ready"       // Agent finished a prompt turn, ready for follow-up
	AgentTurnFailed        = "agent.turn_failed" // Prompt failed while the execution remains usable
	AgentCompleted         = "agent.completed"
	AgentFailed            = "agent.failed"
	AgentStalled           = "agent.stalled"
	AgentStopped           = "agent.stopped"
	AgentProcessReplaced   = "agent.process_replaced" // Old agent subprocess stopped during a restart
	AgentContextReset      = "agent.context_reset"    // Agent subprocess restarted with fresh ACP session
	AgentACPSessionCreated = "agent.acp_session_created"
	AgentctlStarting       = "agentctl.starting"
	AgentctlReady          = "agentctl.ready"
	AgentctlError          = "agentctl.error"
)

// Event types for agent stream messages
const (
	AgentStream           = "agent.stream"             // Base subject for agent stream events
	AgentTurnMessageSaved = "agent.turn.message_saved" // Agent text saved after a turn completes
)

// Event types for agent prompts
const (
	PermissionRequestReceived = "permission_request.received" // Agent requested permission
)

// Event types for clarification
const (
	ClarificationAnswered        = "clarification.answered"         // User answered agent's clarification question (fallback/new turn)
	ClarificationPrimaryAnswered = "clarification.primary_answered" // User answered while agent is still waiting (same turn)
	ClarificationCancelled       = "clarification.cancelled"        // User cancelled a pending clarification question
	ClarificationStaleDismissed  = "clarification.stale_dismissed"  // User dismissed a detached overlay without resuming the agent
)

// Event types for workspace/git status
const (
	GitEvent                        = "git.event"                    // Internal git events (agentctl -> orchestrator)
	WorkspaceWorktreesObserved      = "workspace.worktrees.observed" // Linked-worktree snapshots (agentctl -> task service)
	WorkspaceWorktreesSubjectPrefix = "workspace.worktrees."
	GitWSEvent                      = "git.ws"               // WebSocket git events (orchestrator -> frontend)
	FileChangeNotified              = "file.change.notified" // File changed in workspace
)

// Event types for shell I/O
const (
	ShellOutput = "shell.output" // Shell output data
	ShellExit   = "shell.exit"   // Shell process exited
)

// Event types for dev server I/O
const (
	ProcessOutput = "process.output" // Process output data
	ProcessStatus = "process.status" // Process status updates
)

// Event types for context window
const (
	ContextWindowUpdated = "context_window.updated" // Context window usage updated
)

// Event types for available commands
const (
	AvailableCommandsUpdated = "available_commands.updated" // Available slash commands updated
)

// Event types for session launch warnings
const (
	// SessionLaunchWarning is published once, immediately before an SSH
	// launch's CreateInstance call, when the target executor's stored
	// reachability record is unreachable and the record is still within the
	// probing window. It carries Kandev's own attribution of the target
	// host, independent of whatever an agent process itself reports.
	SessionLaunchWarning = "session.launch.warning"
)

// Event types for session mode
const (
	SessionModeChanged = "session_mode.changed" // Agent session mode changed
)

// Event types for ACP capabilities and models
const (
	AgentCapabilitiesUpdated            = "agent_capabilities.updated"              // Agent capabilities received
	SessionModelsUpdated                = "session_models.updated"                  // Session models received
	SessionModelFallbackUpdated         = "session_model_fallback.updated"          // Session started on the profile's fallback model
	SessionModelSelectionWarningUpdated = "session_model_selection_warning.updated" // Executor-authoritative model decision warning
	SessionInfoUpdated                  = "session_info.updated"                    // ACP session info received
	SessionPromptSuggestionUpdated      = "session_prompt_suggestion.updated"       // Native next-prompt suggestion received
	SessionMCPStatusUpdated             = "session_mcp_status.updated"              // MCP attachment evidence changed
	// SessionCopilotManagedPluginsWarning announces the first committed Copilot
	// managed-plugin refresh warning. It never creates a turn or unread activity.
	SessionCopilotManagedPluginsWarning = "session.copilot_managed_plugins_warning"
	SessionNoticeChanged                = "session.notice_changed"
	SessionSubagentUpdated              = "session.subagent.updated" // Subagent launch row updated
	BackgroundWorkUpdated               = "background_work.updated"  // Background workload updated
	BackgroundWorkOutput                = "background_work.output"   // Background workload output streamed
)

// Event types for dynamic route transitions
const (
	SessionRouteChanging        = "session.route_changing"
	SessionRouteChanged         = "session.route_changed"
	SessionCapabilitiesReplaced = "session.capabilities_replaced"
	SessionRouteWaiting         = "session.route_waiting"
	SessionRoutePending         = "session.route_pending"
)

// Event types for session todos (ACP plan entries)
const (
	SessionTodosUpdated = "session_todos.updated" // Agent plan/todo entries updated
)

const (
	SessionPromptUsageUpdated        = "session_prompt_usage.updated" // Prompt token usage updated
	SessionPromptUsageAdmittedSource = "orchestrator-usage-admitted"
	SessionUsageUpdated              = "session.usage_updated" // A committed usage row changed session projections
)

// Event types for automations
const (
	AutomationTriggered  = "automation.triggered"   // A trigger fired
	AutomationRunCreated = "automation.run.created" // Run outcome recorded
	AutomationChanged    = "automation.changed"     // Automation definition or run history changed
)

// Event types for GitHub integration
const (
	GitHubPRFeedback               = "github.pr_feedback"                 // PR has new feedback (UI notification only)
	GitHubPRStateChanged           = "github.pr_state_changed"            // PR state changed (merged, closed, etc.)
	GitHubNewReviewPR              = "github.new_pr_to_review"            // New PR found needing review
	GitHubNewIssue                 = "github.new_issue"                   // New issue found matching issue watch
	GitHubTaskPRUpdated            = "github.task_pr.updated"             // TaskPR record updated (for UI refresh)
	GitHubTaskPRDeleted            = "github.task_pr.deleted"             // TaskPR association detached (for UI refresh)
	GitHubTaskCIOptionsUpdated     = "github.task_ci_options.updated"     // Task CI automation options updated
	GitHubWatchEvent               = "github.watch.event"                 // Watch created/deleted
	GitHubRateLimitUpdated         = "github.rate_limit.updated"          // GitHub API rate-limit snapshot changed
	GitHubPRDiscoveryHealthUpdated = "github.pr_discovery_health.updated" // Workspace PR discovery health changed
	GitHubPushReceived             = "github.push_received"               // Push webhook verified + installation resolved to workspaces
	GitHubCheckRunCompleted        = "github.check_run_completed"         // Completed check_run webhook resolved to workspaces
)

// Event types for GitLab integration
const (
	GitLabMRFeedback     = "gitlab.mr_feedback"      // MR has new feedback
	GitLabMRStateChanged = "gitlab.mr_state_changed" // MR state changed (merged, closed, etc.)
	GitLabNewReviewMR    = "gitlab.new_mr_to_review" // New MR found needing review
	GitLabNewIssue       = "gitlab.new_issue"        // New issue found matching issue watch
	GitLabTaskMRUpdated  = "gitlab.task_mr.updated"  // TaskMR record updated (for UI refresh)
	GitLabTaskMRDeleted  = "gitlab.task_mr.deleted"  // TaskMR association detached (for UI refresh)
	GitLabWatchEvent     = "gitlab.watch.event"      // Watch created/deleted

	// GitLabTaskMROptionsUpdated fires after a task's MR lifecycle
	// notification switches change (HTTP PATCH or MCP tool call).
	GitLabTaskMROptionsUpdated = "gitlab.task_mr_options.updated"
)

// Event types for Jira integration
const (
	JiraNewIssue = "jira.new_issue" // New issue found matching a Jira issue watch
)

// Event types for Linear integration
const (
	LinearNewIssue = "linear.new_issue" // New issue found matching a Linear issue watch
)

// Event types for Sentry integration
const (
	SentryNewIssue = "sentry.new_issue" // New issue found matching a Sentry issue watch
)

// BuildShellOutputSubject creates a shell output subject for a specific session
func BuildShellOutputSubject(sessionID string) string {
	return ShellOutput + "." + sessionID
}

// BuildShellOutputWildcardSubject creates a wildcard subscription for all shell output events
func BuildShellOutputWildcardSubject() string {
	return ShellOutput + ".*"
}

// BuildShellExitSubject creates a shell exit subject for a specific session
func BuildShellExitSubject(sessionID string) string {
	return ShellExit + "." + sessionID
}

// BuildShellExitWildcardSubject creates a wildcard subscription for all shell exit events
func BuildShellExitWildcardSubject() string {
	return ShellExit + ".*"
}

// BuildProcessOutputSubject creates a process output subject for a specific session
func BuildProcessOutputSubject(sessionID string) string {
	return ProcessOutput + "." + sessionID
}

// BuildProcessOutputWildcardSubject creates a wildcard subject for all process output events
func BuildProcessOutputWildcardSubject() string {
	return ProcessOutput + ".*"
}

// BuildProcessStatusSubject creates a process status subject for a specific session
func BuildProcessStatusSubject(sessionID string) string {
	return ProcessStatus + "." + sessionID
}

// BuildProcessStatusWildcardSubject creates a wildcard subject for all process status events
func BuildProcessStatusWildcardSubject() string {
	return ProcessStatus + ".*"
}

// BuildAgentStreamSubject creates an agent stream subject for a specific session
func BuildAgentStreamSubject(sessionID string) string {
	return AgentStream + "." + sessionID
}

// BuildAgentStreamWildcardSubject creates a wildcard subscription for all agent stream events
func BuildAgentStreamWildcardSubject() string {
	return AgentStream + ".*"
}

// BuildGitEventSubject creates a git event subject for a specific session
func BuildGitEventSubject(sessionID string) string {
	return GitEvent + "." + sessionID
}

// BuildGitEventWildcardSubject creates a wildcard subscription for all internal git events
func BuildGitEventWildcardSubject() string {
	return GitEvent + ".*"
}

// BuildWorkspaceWorktreesSubject creates a worktree inventory subject for one session.
func BuildWorkspaceWorktreesSubject(sessionID string) string {
	return WorkspaceWorktreesSubjectPrefix + sessionID
}

// BuildWorkspaceWorktreesWildcardSubject subscribes to every worktree inventory.
func BuildWorkspaceWorktreesWildcardSubject() string {
	return WorkspaceWorktreesSubjectPrefix + "*"
}

// BuildGitWSEventSubject creates a git WebSocket event subject for a specific session
// These events are sent from orchestrator to frontend via WebSocket gateway
func BuildGitWSEventSubject(sessionID string) string {
	return GitWSEvent + "." + sessionID
}

// BuildGitWSEventWildcardSubject creates a wildcard subscription for all git WebSocket events
func BuildGitWSEventWildcardSubject() string {
	return GitWSEvent + ".*"
}

// BuildFileChangeSubject creates a file change subject for a specific session
func BuildFileChangeSubject(sessionID string) string {
	return FileChangeNotified + "." + sessionID
}

// BuildFileChangeWildcardSubject creates a wildcard subscription for all file change notifications
func BuildFileChangeWildcardSubject() string {
	return FileChangeNotified + ".*"
}

// BuildPermissionRequestSubject creates a permission request subject for a specific session
func BuildPermissionRequestSubject(sessionID string) string {
	return PermissionRequestReceived + "." + sessionID
}

// BuildPermissionRequestWildcardSubject creates a wildcard subscription for all permission request events
func BuildPermissionRequestWildcardSubject() string {
	return PermissionRequestReceived + ".*"
}

// BuildContextWindowSubject creates a context window subject for a specific session
func BuildContextWindowSubject(sessionID string) string {
	return ContextWindowUpdated + "." + sessionID
}

// BuildContextWindowWildcardSubject creates a wildcard subscription for all context window events
func BuildContextWindowWildcardSubject() string {
	return ContextWindowUpdated + ".*"
}

// BuildAvailableCommandsSubject creates an available commands subject for a specific session
func BuildAvailableCommandsSubject(sessionID string) string {
	return AvailableCommandsUpdated + "." + sessionID
}

// BuildAvailableCommandsWildcardSubject creates a wildcard subscription for all available commands events
func BuildAvailableCommandsWildcardSubject() string {
	return AvailableCommandsUpdated + ".*"
}

// BuildSessionModeSubject creates a session mode subject for a specific session
func BuildSessionModeSubject(sessionID string) string {
	return SessionModeChanged + "." + sessionID
}

// BuildSessionModeWildcardSubject creates a wildcard subscription for all session mode events
func BuildSessionModeWildcardSubject() string {
	return SessionModeChanged + ".*"
}

// BuildAgentCapabilitiesSubject creates an agent capabilities subject for a specific session
func BuildAgentCapabilitiesSubject(sessionID string) string {
	return AgentCapabilitiesUpdated + "." + sessionID
}

// BuildSessionLaunchWarningSubject creates a session launch warning subject for a specific session
func BuildSessionLaunchWarningSubject(sessionID string) string {
	return SessionLaunchWarning + "." + sessionID
}

// BuildSessionLaunchWarningWildcardSubject creates a wildcard subscription for all session launch warning events
func BuildSessionLaunchWarningWildcardSubject() string {
	return SessionLaunchWarning + ".*"
}

// BuildSessionCopilotManagedPluginsWarningSubject creates a session-scoped
// subject for the first committed Copilot managed-plugin refresh warning.
func BuildSessionCopilotManagedPluginsWarningSubject(sessionID string) string {
	return SessionCopilotManagedPluginsWarning + "." + sessionID
}

// BuildSessionCopilotManagedPluginsWarningWildcardSubject subscribes to all
// Copilot managed-plugin refresh warning publications.
func BuildSessionCopilotManagedPluginsWarningWildcardSubject() string {
	return SessionCopilotManagedPluginsWarning + ".*"
}

func BuildSessionRouteChangingSubject(sessionID string) string {
	return SessionRouteChanging + "." + sessionID
}

func BuildSessionRouteChangingWildcardSubject() string {
	return SessionRouteChanging + ".*"
}

func BuildSessionRouteChangedSubject(sessionID string) string {
	return SessionRouteChanged + "." + sessionID
}

func BuildSessionRouteChangedWildcardSubject() string {
	return SessionRouteChanged + ".*"
}

func BuildSessionCapabilitiesReplacedSubject(sessionID string) string {
	return SessionCapabilitiesReplaced + "." + sessionID
}

func BuildSessionCapabilitiesReplacedWildcardSubject() string {
	return SessionCapabilitiesReplaced + ".*"
}

func BuildSessionRouteWaitingSubject(sessionID string) string {
	return SessionRouteWaiting + "." + sessionID
}

func BuildSessionRouteWaitingWildcardSubject() string {
	return SessionRouteWaiting + ".*"
}

func BuildSessionRoutePendingSubject(sessionID string) string {
	return SessionRoutePending + "." + sessionID
}

func BuildSessionRoutePendingWildcardSubject() string {
	return SessionRoutePending + ".*"
}

func BuildSessionNoticeSubject(sessionID string) string {
	return SessionNoticeChanged + "." + sessionID
}

func BuildSessionNoticeWildcardSubject() string {
	return SessionNoticeChanged + ".*"
}

// BuildAgentCapabilitiesWildcardSubject creates a wildcard subscription for all agent capabilities events
func BuildAgentCapabilitiesWildcardSubject() string {
	return AgentCapabilitiesUpdated + ".*"
}

// BuildSessionModelsSubject creates a session models subject for a specific session
func BuildSessionModelsSubject(sessionID string) string {
	return SessionModelsUpdated + "." + sessionID
}

// BuildSessionModelsWildcardSubject creates a wildcard subscription for all session models events
func BuildSessionModelsWildcardSubject() string {
	return SessionModelsUpdated + ".*"
}

// BuildBackgroundWorkUpdatedSubject creates a subject for background work update events for a session
func BuildBackgroundWorkUpdatedSubject(sessionID string) string {
	return BackgroundWorkUpdated + "." + sessionID
}

// BuildBackgroundWorkUpdatedWildcardSubject creates a wildcard subscription for background work update events
func BuildBackgroundWorkUpdatedWildcardSubject() string {
	return BackgroundWorkUpdated + ".*"
}

// BuildBackgroundWorkOutputSubject creates a subject for background work output events for a session
func BuildBackgroundWorkOutputSubject(sessionID string) string {
	return BackgroundWorkOutput + "." + sessionID
}

// BuildBackgroundWorkOutputWildcardSubject creates a wildcard subscription for background work output events
func BuildBackgroundWorkOutputWildcardSubject() string {
	return BackgroundWorkOutput + ".*"
}

// BuildSessionModelFallbackSubject creates a session-specific fallback-model
// subject.
func BuildSessionModelFallbackSubject(sessionID string) string {
	return SessionModelFallbackUpdated + "." + sessionID
}

// BuildSessionModelFallbackWildcardSubject creates a wildcard subscription
// for all session fallback-model events.
func BuildSessionModelFallbackWildcardSubject() string {
	return SessionModelFallbackUpdated + ".*"
}

// BuildSessionModelSelectionWarningSubject creates a session-specific model
// selection warning subject.
func BuildSessionModelSelectionWarningSubject(sessionID string) string {
	return SessionModelSelectionWarningUpdated + "." + sessionID
}

// BuildSessionModelSelectionWarningWildcardSubject creates a wildcard
// subscription for model selection warnings.
func BuildSessionModelSelectionWarningWildcardSubject() string {
	return SessionModelSelectionWarningUpdated + ".*"
}

// BuildSessionMCPStatusSubject creates a session-specific MCP status subject.
func BuildSessionMCPStatusSubject(sessionID string) string {
	return SessionMCPStatusUpdated + "." + sessionID
}

// BuildSessionMCPStatusWildcardSubject creates a wildcard subscription for MCP status events.
func BuildSessionMCPStatusWildcardSubject() string {
	return SessionMCPStatusUpdated + ".*"
}

// BuildSessionInfoSubject creates a session info subject for a specific session
func BuildSessionInfoSubject(sessionID string) string {
	return SessionInfoUpdated + "." + sessionID
}

// BuildSessionInfoWildcardSubject creates a wildcard subscription for all session info events
func BuildSessionInfoWildcardSubject() string {
	return SessionInfoUpdated + ".*"
}

// BuildSessionPromptSuggestionSubject creates a prompt suggestion subject for a specific session.
func BuildSessionPromptSuggestionSubject(sessionID string) string {
	return SessionPromptSuggestionUpdated + "." + sessionID
}

// BuildSessionPromptSuggestionWildcardSubject subscribes to every session's prompt suggestions.
func BuildSessionPromptSuggestionWildcardSubject() string {
	return SessionPromptSuggestionUpdated + ".*"
}

// BuildSessionTodosSubject creates a session todos subject for a specific session
func BuildSessionTodosSubject(sessionID string) string {
	return SessionTodosUpdated + "." + sessionID
}

// BuildSessionTodosWildcardSubject creates a wildcard subscription for all session todos events
func BuildSessionTodosWildcardSubject() string {
	return SessionTodosUpdated + ".*"
}

// BuildSessionRuntimeStorageSubject creates one session's advisory storage subject.
func BuildSessionRuntimeStorageSubject(sessionID string) string {
	return TaskSessionRuntimeStorageChanged + "." + sessionID
}

// BuildSessionRuntimeStorageWildcardSubject subscribes to every advisory storage event.
func BuildSessionRuntimeStorageWildcardSubject() string {
	return TaskSessionRuntimeStorageChanged + ".*"
}

// BuildSessionRecoverySummarySubject creates one session's recovery summary subject.
func BuildSessionRecoverySummarySubject(sessionID string) string {
	return TaskSessionRecoverySummaryChanged + "." + sessionID
}

// BuildSessionRecoverySummaryWildcardSubject subscribes to every recovery summary event.
func BuildSessionRecoverySummaryWildcardSubject() string {
	return TaskSessionRecoverySummaryChanged + ".*"
}

// BuildSessionSubagentUpdatedSubject creates one session's subagent update subject.
func BuildSessionSubagentUpdatedSubject(sessionID string) string {
	return SessionSubagentUpdated + "." + sessionID
}

// BuildSessionSubagentUpdatedWildcardSubject subscribes to every subagent update.
func BuildSessionSubagentUpdatedWildcardSubject() string {
	return SessionSubagentUpdated + ".*"
}

// BuildSessionPromptUsageSubject creates a prompt usage subject for a specific session
func BuildSessionPromptUsageSubject(sessionID string) string {
	return SessionPromptUsageUpdated + "." + sessionID
}

// BuildSessionPromptUsageWildcardSubject creates a wildcard subscription for all prompt usage events
func BuildSessionPromptUsageWildcardSubject() string {
	return SessionPromptUsageUpdated + ".*"
}

func BuildSessionUsageUpdatedSubject(sessionID string) string {
	return SessionUsageUpdated + "." + sessionID
}

func BuildSessionUsageUpdatedWildcardSubject() string {
	return SessionUsageUpdated + ".*"
}

// BuildOfficeRunEventSubject creates a per-run subject for run event
// appends. The gateway subscribes to the wildcard form on startup so
// each subscriber on a specific run id gets only its own events.
func BuildOfficeRunEventSubject(runID string) string {
	return OfficeRunEventAppended + "." + runID
}

// BuildOfficeRunEventWildcardSubject creates a wildcard subscription
// for all run-event appends, used by the WS gateway to fan out per
// run id.
func BuildOfficeRunEventWildcardSubject() string {
	return OfficeRunEventAppended + ".*"
}

// Event types for office domain
const (
	OfficeAgentCreated       = "office.agent.created"
	OfficeAgentUpdated       = "office.agent.updated"
	OfficeAgentStatusChanged = "office.agent.status_changed"
	OfficeSkillCreated       = "office.skill.created"
	OfficeSkillUpdated       = "office.skill.updated"
	OfficeProjectCreated     = "office.project.created"
	OfficeProjectUpdated     = "office.project.updated"
	OfficeApprovalCreated    = "office.approval.created"
	OfficeApprovalResolved   = "office.approval.resolved"
	OfficeCommentCreated     = "office.comment.created"
	OfficeCostRecorded       = "office.cost.recorded"
	OfficeRunQueued          = "office.run.queued"
	OfficeRunProcessed       = "office.run.processed"
	OfficeTurnSettled        = "office.turn_settled" // A completed Office turn finished its runtime teardown.
	// OfficeRunEventAppended is published after a row lands in
	// office_run_events. Subjects are namespaced by run id so the
	// gateway only delivers events for runs the client cares about.
	OfficeRunEventAppended     = "office.run.event_appended"
	OfficeRoutineTriggered     = "office.routine.triggered"
	OfficeInboxItem            = "office.inbox.item"
	OfficeTaskStatusChanged    = "office.task.status_changed"
	OfficeTaskUpdated          = "office.task.updated"
	OfficeTaskDecisionRecorded = "office.task.decision_recorded"
	OfficeTaskReviewRequested  = "office.task.review_requested"
	// Provider-routing events. Payloads are JSON-serialisable maps so the
	// office WS broadcaster can forward them as-is to the frontend.
	OfficeProviderHealthChanged  = "office.provider.health_changed"
	OfficeRouteAttemptAppended   = "office.route_attempt.appended"
	OfficeRoutingSettingsUpdated = "office.routing.settings_updated"
)
