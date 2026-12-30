import type {
  RepositoryDeletedPayload,
  RepositoryUpdatedPayload,
  RepositorySetPayload,
  RepositoryBranchPolicyPayload,
} from "./repository-events";
export type {
  RepositoryDeletedPayload,
  RepositoryUpdatedPayload,
  RepositorySetPayload,
  RepositoryBranchPolicyPayload,
} from "./repository-events";
import type {
  TaskPlanCommentEventPayload,
  TaskPlanEventPayload,
  TaskPlanRevisionEventPayload,
} from "./task-plan-events";
import type { CaptureRequest } from "@/lib/logger/capture";
import type { AgentUpdateJob } from "@/lib/api/domains/agent-update-api";
import type { WorkflowPayload } from "./workflow-payload";
import type { WorkflowCompletionConditions } from "./http";

export type { WorkflowPayload } from "./workflow-payload";

export const SYSTEM_AGENT_RUNTIME_STATUS_CHANGED = "system.agent_runtime.status_changed" as const;

export type BackendMessageType = keyof BackendMessageMap;

export type { BackendMessage } from "./backend-message";
import type { BackendMessage } from "./backend-message";
import type { OfficeBackendMessageMap } from "./office-events";
import type { SessionBackendMessageMap } from "./session-events";
export type { SessionBackendMessageMap } from "./session-events";
export type { OfficeEventType, OfficeEventPayload } from "./office-events";
import type { RunEventAppendedPayload } from "./run-events";
export type { RunEventAppendedPayload } from "./run-events";
import type { CoordinatorUpdatedPayload } from "@/lib/api/domains/coordinator-api";
import type { AgentSubscriptionChangedPayload } from "./agent-subscription-events";

import type {
  Agent,
  AgentProfilesReorderedPayload as ProfileOrderPayload,
  AvailableAgent,
  ForegroundActivity,
  ReorderBand,
  TaskPendingAction,
  TaskPriority,
  TaskSessionState,
  StepEvents,
  TaskState,
  ToolStatus,
  WorkflowProfileSessionStartPolicy,
  WorkflowProfileSessionEndPolicy,
} from "@/lib/types/http";
import type { SecretListItem } from "@/lib/types/http-secrets";
import type { GitEventPayload } from "@/lib/types/git-events";
import type {
  GitHubPRDiscoveryHealthUpdate,
  GitHubRateLimitUpdate,
  TaskCIAutomationOptions,
  TaskPR,
  TaskPRDeletedEvent,
} from "@/lib/types/github";
import type { TaskMR, TaskMRDeletedEvent, TaskMRAutomationOptions } from "@/lib/types/gitlab";
import type { TaskStatusSummary } from "@/lib/types/task-status-summary";
import type { SSHReachabilityRecord } from "@/lib/types/http-ssh";
import type { ResourceHistory, SessionResourceFrame } from "./session-resources";
import type { SystemMetricsSnapshot, StorageAnalysisUpdatedPayload } from "./system";
import type { AgentRuntimeAvailability } from "./agent-runtime";
import type {
  ExecutorPayload,
  ExecutorProfilePayload,
  PrepareProgressPayload,
  PrepareCompletedPayload,
  LaunchWarningPayload,
} from "./executor-payloads";

export type KanbanUpdatePayload = {
  workflowId: string;
  steps: Array<{
    id: string;
    title: string;
    color?: string;
    position?: number;
    events?: {
      on_enter?: Array<{ type: string; config?: Record<string, unknown> }>;
      on_turn_complete?: Array<{ type: string; config?: Record<string, unknown> }>;
    };
    show_in_command_panel?: boolean;
    auto_advance_requires_signal?: boolean;
    wip_limit?: number;
    pull_from_step_id?: string | null;
  }>;
  tasks: Array<{
    id: string;
    workflowStepId: string;
    title: string;
    position?: number;
    description?: string;
    state?: TaskState;
  }>;
};

export type TaskReorderedPayload = {
  workspace_id?: string;
  workflow_step_id: string;
  band: ReorderBand;
  revision: number;
  tasks: Array<{ id: string; position: number }>;
};

export type TaskEventPayload = Pick<import("./http").Task, "flag_note"> & {
  task_id: string;
  workspace_id?: string;
  workflow_id: string;
  old_workflow_id?: string | null;
  workflow_step_id: string;
  agent_project_id?: string;
  agent_project_tier?: "coordinator" | "economy" | "frontier";
  title: string;
  description?: string;
  state?: TaskState;
  priority?: TaskPriority;
  wip_admitted?: boolean;
  queued_for_step_id?: string | null;
  queued_at?: string | null;
  position?: number;
  repository_id?: string;
  repositories?: Array<{
    id?: string;
    task_id?: string;
    repository_id: string;
    base_branch?: string;
    checkout_branch?: string;
    branch_policy_id?: string;
    branch_policy_name?: string;
    branch_policy_base_branch?: string;
    branch_policy_branch_template?: string;
    branch_policy_pull_request_target?: string;
    position?: number;
    metadata?: Record<string, unknown>;
    created_at?: string;
    updated_at?: string;
  }>;
  primary_session_id?: string | null;
  quick_chat_creation_id?: string;
  primary_session_state?: TaskSessionState | null;
  primary_session_pending_action?: TaskPendingAction | null;
  task_pending_action?: TaskPendingAction | null;
  primary_agent_name?: string | null;
  primary_agent_profile_id?: string | null;
  // Task-level MOST-ACTIVE-WINS activity aggregate across the task's sessions;
  // absent/null when no session is running.
  foreground_activity?: ForegroundActivity | null;
  // Task-level parked-on-background-work projection; always serialized
  // (never omitted) so a settled/reset value clears stale client state
  // (spec: docs/specs/disambiguate-waiting/spec.md).
  parked_on_background_work?: boolean;
  parked_revision?: number;
  parked_epoch?: number;
  active_subagent_count?: number;
  session_count?: number | null;
  review_status?: "pending" | "approved" | "changes_requested" | "rejected" | null;
  primary_executor_profile_id?: string | null;
  archived_at?: string | null;
  updated_at?: string;
  created_at?: string;
  labels?: string | string[] | null;
  is_ephemeral: boolean;
  origin?: string; // Task origin (e.g. "manual", "automation_run").
  parent_id?: string | null;
  metadata?: Record<string, unknown> | null;
  reason?: string; // Deletion reason on task.deleted (e.g. "pr_approved_by_user").
  status_summary?: TaskStatusSummary | null;
};

export type AgentUpdatePayload = {
  agentId: string;
  status: "idle" | "running" | "error";
  message?: string;
};

/**
 * A full agent settings record after an agent-level settings change (e.g. a
 * custom TUI agent's MCP strategy). Distinct from AgentUpdatePayload, which is
 * the runtime status ping.
 */
export type AgentSettingsUpdatedPayload = {
  agent: Agent;
};

export type AgentProfileMcpConfigUpdatedPayload = {
  profile_id: string;
  workspace_id?: string | null;
};

export type AgentAvailableUpdatedPayload = {
  agents: AvailableAgent[];
  tools?: ToolStatus[];
};

export type AgentInstallJobPayload = {
  job_id: string;
  agent_name: string;
  status: "queued" | "running" | "succeeded" | "failed";
  output?: string;
  error?: string;
  exit_code?: number;
  started_at: string;
  finished_at?: string;
};

export type AgentInstallOutputPayload = {
  job_id: string;
  agent_name: string;
  chunk: string;
};

export type AgentUpdateJobPayload = {
  automatic?: boolean;
  runtime_id?: string;
  previous_version?: string;
  job_id: string;
  agent_name: string;
  status: "queued" | "resolving" | "updating" | "refreshing" | "succeeded" | "failed";
  current_version?: string;
  target_version?: string;
  output?: string;
  error?: string;
  refresh_error?: string;
  started_at: string;
  finished_at?: string;
};

export type AgentUpdateOutputPayload = {
  job_id: string;
  agent_name: string;
  chunk: string;
};

export type TerminalOutputPayload = {
  terminalId: string;
  data: string;
  stream?: "stdout" | "stderr";
};

export type DiffUpdatePayload = {
  taskId: string;
  files: Array<{
    path: string;
    status: "A" | "M" | "D";
    plus: number;
    minus: number;
  }>;
};

export type UpdateAvailablePayload = {
  notification_kind?: "agent_runtime_summary";
  runtime_updates?: RuntimeUpdateSummaryMember[];
  agent_name?: string;
  runtime_id?: string;
  display_name?: string;
  previous_version?: string;
  runtime_update_status?: "available" | "succeeded" | "failed" | "interrupted";
  version?: string;
  url?: string;
  title: string;
  body: string;
  occurrence_id: string;
};

export type RuntimeUpdateSummaryMember = {
  occurrence_id: string;
  agent_name: string;
  runtime_id: string;
  display_name: string;
  previous_version: string;
  version: string;
};

export type WorkspacePayload = {
  id: string;
  name: string;
  description?: string;
  owner_id?: string;
  unit_id?: string;
  default_executor_id?: string | null;
  default_environment_id?: string | null;
  default_agent_profile_id?: string | null;
  default_config_agent_profile_id?: string | null;
  /**
   * Idle-suspension policy carried on workspace lifecycle events. Both keys
   * are absent from payloads sent by older backends; each consumer checks
   * key presence rather than reading the value, so it can keep its current
   * state when an older backend omits them.
   */
  acp_idle_suspension_enabled?: boolean;
  acp_idle_timeout_minutes?: number;
  created_at?: string;
  updated_at?: string;
};

export type StepPayload = {
  id: string;
  workflow_id: string;
  name: string;
  position: number;
  state: string;
  color: string;
  prompt?: string;
  events?: StepEvents;
  is_start_step?: boolean;
  allow_manual_move?: boolean;
  show_in_command_panel?: boolean;
  auto_advance_requires_signal?: boolean;
  auto_archive_after_hours?: number;
  agent_profile_id?: string;
  profile_session_start_policy?: WorkflowProfileSessionStartPolicy;
  profile_session_end_policy?: WorkflowProfileSessionEndPolicy;
  disable_unclassified_fallback?: boolean;
  wip_limit?: number;
  pull_from_step_id?: string | null;
  /** Phase 2 (ADR-0004) UX hint — frontend-only. */
  stage_type?: "work" | "review" | "approval" | "custom" | "hold";
  completion_conditions?: WorkflowCompletionConditions | null;
  created_at?: string;
  updated_at?: string;
};

export type WorkflowStepEventPayload = {
  step: StepPayload;
};

export type OfficeInboxItemNotificationPayload = {
  task_id?: string;
  session_id?: string;
  title: string;
  body: string;
};

export type FileChangeFacet = {
  is_symlink?: boolean;
  status: "modified" | "added" | "deleted" | "untracked" | "renamed";
  additions?: number;
  deletions?: number;
  old_path?: string;
  diff?: string;
  diff_skip_reason?: "too_large" | "binary" | "truncated" | "budget_exceeded";
  diff_state?: "pending" | "ready" | "unavailable";
};

export type FileInfo = {
  is_symlink?: boolean;
  path: string;
  status: "modified" | "added" | "deleted" | "untracked" | "renamed";
  staged: boolean;
  additions?: number;
  deletions?: number;
  old_path?: string;
  diff?: string;
  diff_skip_reason?: "too_large" | "binary" | "truncated" | "budget_exceeded";
  diff_state?: "pending" | "ready" | "unavailable";
  staged_change?: FileChangeFacet;
  unstaged_change?: FileChangeFacet;
};

// Executor and environment payload types (extracted to reduce file size)
export {
  type ExecutorPayload,
  type ExecutorProfilePayload,
  type PrepareProgressPayload,
  type PrepareCompletedPayload,
  type LaunchWarningPayload,
  type EnvironmentPayload,
} from "./executor-payloads";

export type AgentProfilePayload = {
  id: string;
  agent_id: string;
  name: string;
  agent_display_name: string;
  model: string;
  fallback_model?: string;
  auto_fallback?: boolean;
  require_exact_model?: boolean;
  auto_approve: boolean;
  dangerously_skip_permissions: boolean;
  allow_indexing: boolean;
  cli_passthrough?: boolean;
  cursor_mcp_auth_enabled?: boolean;
  cursor_plugins_mcp_enabled?: boolean;
  mcp_selection_mode?: "inherit" | "selected";
  mcp_selected_servers?: string[];
  plan: string;
  created_at?: string;
  updated_at?: string;
};

export type AgentProfileDeletedPayload = {
  profile: AgentProfilePayload;
};

export type AgentProfileChangedPayload = {
  profile: AgentProfilePayload;
  inference_capable?: boolean; // Sessionless-inference before agent hydration.
};

export type { UserSettingsUpdatedPayload } from "./user-events";

export type SessionHostnameResolvedPayload = {
  ip: string;
  hostname: string;
  resolved_at: string | null;
};

// Session runtime payload types (extracted to reduce file size)
export {
  type AuthMethodInfoPayload,
  type AgentCapabilitiesPayload,
  type SessionModelInfoPayload,
  type ConfigOptionPayload,
  type SessionModelsPayload,
  type SessionMCPStatusPayload,
  type SessionInfoPayload,
  type SessionPromptSuggestionPayload,
  type SessionTodosPayload,
} from "./session-runtime-payloads";

export type {
  TaskPlanCommentEventPayload,
  TaskPlanEventPayload,
  TaskPlanRevisionEventPayload,
} from "./task-plan-events";

export type TaskStatusSummaryUpdatedPayload = {
  task_id: string;
  workspace_id: string;
  status_summary: TaskStatusSummary;
};

export type AgentProjectChangedPayload = {
  workspace_id: string;
  project_id: string;
  worker_task_id?: string;
};

export type CanvasLifecyclePayload = {
  type?: string;
  title?: string;
  updated_at?: string;
  canvas_id: string;
  plugin_instance_id?: string;
  workspace_id?: string;
  task_id?: string;
  scope_kind?: string;
  status?: string;
  active_release_id?: string;
  active_release_status?: string;
};

export type BackendMessageMap = SessionBackendMessageMap &
  OfficeBackendMessageMap &
  import("@/lib/types/http").WalkthroughBackendMessageMap &
  import("@/lib/types/review").ReviewBackendMessageMap &
  import("./plugins").PluginBackendMessageMap &
  import("./task-environment-events").TaskEnvironmentBackendMessageMap &
  import("./user-events").UserBackendMessageMap & {
    "prompts.changed": BackendMessage<"prompts.changed", Record<string, never>>;
    "kanban.update": BackendMessage<"kanban.update", KanbanUpdatePayload>;
    "task.reordered": BackendMessage<"task.reordered", TaskReorderedPayload>;
    "task.created": BackendMessage<"task.created", TaskEventPayload>;
    "task.updated": BackendMessage<"task.updated", TaskEventPayload>;
    "task.usage_updated": BackendMessage<"task.usage_updated", { task_id: string }>;
    "task.deleted": BackendMessage<"task.deleted", TaskEventPayload>;
    "task.state_changed": BackendMessage<"task.state_changed", TaskEventPayload>;
    "task.status_summary.updated": BackendMessage<
      "task.status_summary.updated",
      TaskStatusSummaryUpdatedPayload
    >;
    "agent_subscription.changed": BackendMessage<
      "agent_subscription.changed",
      AgentSubscriptionChangedPayload
    >;
    "agent_project.changed": BackendMessage<"agent_project.changed", AgentProjectChangedPayload>;
    "task.plan.created": BackendMessage<"task.plan.created", TaskPlanEventPayload>;
    "task.plan.updated": BackendMessage<"task.plan.updated", TaskPlanEventPayload>;
    "task.plan.deleted": BackendMessage<"task.plan.deleted", TaskPlanEventPayload>;
    "task.plan.comments.changed": BackendMessage<
      "task.plan.comments.changed",
      TaskPlanCommentEventPayload
    >;
    "task.preview_feedback.changed": BackendMessage<
      "task.preview_feedback.changed",
      import("@/lib/types/http").TaskPreviewFeedbackSnapshot
    >;
    "task.plan.revision.created": BackendMessage<
      "task.plan.revision.created",
      TaskPlanRevisionEventPayload
    >;
    "task.plan.reverted": BackendMessage<"task.plan.reverted", TaskPlanRevisionEventPayload>;
    "agent.updated": BackendMessage<"agent.updated", AgentUpdatePayload>;
    "agent.settings.updated": BackendMessage<"agent.settings.updated", AgentSettingsUpdatedPayload>;
    "agent.profile.mcp_config.updated": BackendMessage<
      "agent.profile.mcp_config.updated",
      AgentProfileMcpConfigUpdatedPayload
    >;
    "agent.available.updated": BackendMessage<
      "agent.available.updated",
      AgentAvailableUpdatedPayload
    >;
    "agent.install.started": BackendMessage<"agent.install.started", AgentInstallJobPayload>;
    "agent.install.output": BackendMessage<"agent.install.output", AgentInstallOutputPayload>;
    "agent.install.finished": BackendMessage<"agent.install.finished", AgentInstallJobPayload>;
    "agent.update.started": BackendMessage<"agent.update.started", AgentUpdateJob>;
    "agent.update.output": BackendMessage<"agent.update.output", AgentUpdateOutputPayload>;
    "agent.update.finished": BackendMessage<"agent.update.finished", AgentUpdateJob>;
    "terminal.output": BackendMessage<"terminal.output", TerminalOutputPayload>;
    "diff.update": BackendMessage<"diff.update", DiffUpdatePayload>;
    "session.git.event": BackendMessage<"session.git.event", GitEventPayload>;
    "system.job.update": BackendMessage<"system.job.update", import("./system").SystemJob>;
    "system.storage.analysis.updated": BackendMessage<
      "system.storage.analysis.updated",
      StorageAnalysisUpdatedPayload
    >;
    "system.metrics.updated": BackendMessage<"system.metrics.updated", SystemMetricsSnapshot>;
    "system.metrics.history": BackendMessage<"system.metrics.history", ResourceHistory>;
    "system.resources.updated": BackendMessage<"system.resources.updated", SessionResourceFrame>;
    "system.resources.history": BackendMessage<
      "system.resources.history",
      { histories: ResourceHistory[] }
    >;
    [SYSTEM_AGENT_RUNTIME_STATUS_CHANGED]: BackendMessage<
      typeof SYSTEM_AGENT_RUNTIME_STATUS_CHANGED,
      AgentRuntimeAvailability
    >;
    "system.logs.capture_requested": BackendMessage<
      "system.logs.capture_requested",
      CaptureRequest
    >;
    "system.update_available": BackendMessage<"system.update_available", UpdateAvailablePayload>;
    "workspace.created": BackendMessage<"workspace.created", WorkspacePayload>;
    "workspace.updated": BackendMessage<"workspace.updated", WorkspacePayload>;
    "workspace.deleted": BackendMessage<"workspace.deleted", WorkspacePayload>;
    "coordinator.updated": BackendMessage<"coordinator.updated", CoordinatorUpdatedPayload>;
    "repository_set.created": BackendMessage<"repository_set.created", RepositorySetPayload>;
    "repository_set.updated": BackendMessage<"repository_set.updated", RepositorySetPayload>;
    "repository_set.deleted": BackendMessage<"repository_set.deleted", RepositorySetPayload>;
    "repository.updated": BackendMessage<"repository.updated", RepositoryUpdatedPayload>;
    "repository.deleted": BackendMessage<"repository.deleted", RepositoryDeletedPayload>;
    "repository_branch_policy.created": BackendMessage<
      "repository_branch_policy.created",
      RepositoryBranchPolicyPayload
    >;
    "repository_branch_policy.updated": BackendMessage<
      "repository_branch_policy.updated",
      RepositoryBranchPolicyPayload
    >;
    "repository_branch_policy.deleted": BackendMessage<
      "repository_branch_policy.deleted",
      RepositoryBranchPolicyPayload
    >;
    "workflow.created": BackendMessage<"workflow.created", WorkflowPayload>;
    "workflow.updated": BackendMessage<"workflow.updated", WorkflowPayload>;
    "workflow.deleted": BackendMessage<"workflow.deleted", WorkflowPayload>;
    "workflow.step.created": BackendMessage<"workflow.step.created", WorkflowStepEventPayload>;
    "workflow.step.updated": BackendMessage<"workflow.step.updated", WorkflowStepEventPayload>;
    "workflow.step.deleted": BackendMessage<"workflow.step.deleted", WorkflowStepEventPayload>;

    "canvas.created": BackendMessage<"canvas.created", CanvasLifecyclePayload>;
    "canvas.updated": BackendMessage<"canvas.updated", CanvasLifecyclePayload>;
    "canvas.release.activated": BackendMessage<"canvas.release.activated", CanvasLifecyclePayload>;
    "canvas.release.permission_required": BackendMessage<
      "canvas.release.permission_required",
      CanvasLifecyclePayload
    >;
    "canvas.promoted": BackendMessage<"canvas.promoted", CanvasLifecyclePayload>;
    "canvas.archived": BackendMessage<"canvas.archived", CanvasLifecyclePayload>;
    "canvas.restored": BackendMessage<"canvas.restored", CanvasLifecyclePayload>;
    "canvas.removed": BackendMessage<"canvas.removed", CanvasLifecyclePayload>;

    "office.inbox_item": BackendMessage<"office.inbox_item", OfficeInboxItemNotificationPayload>;

    "executor.created": BackendMessage<"executor.created", ExecutorPayload>;
    "executor.catalogue.invalidated": BackendMessage<
      "executor.catalogue.invalidated",
      Record<string, never>
    >;
    "executor.updated": BackendMessage<"executor.updated", ExecutorPayload>;
    "executor.deleted": BackendMessage<"executor.deleted", ExecutorPayload>;
    "executor.profile.created": BackendMessage<"executor.profile.created", ExecutorProfilePayload>;
    "executor.profile.updated": BackendMessage<"executor.profile.updated", ExecutorProfilePayload>;
    "executor.profile.deleted": BackendMessage<"executor.profile.deleted", { id: string }>;
    "executor.environment_setup.updated": BackendMessage<
      "executor.environment_setup.updated",
      { executor_profile_id: string; profile_id?: string; executor_id?: string }
    >;
    "executor.prepare.progress": BackendMessage<
      "executor.prepare.progress",
      PrepareProgressPayload
    >;
    "executor.prepare.completed": BackendMessage<
      "executor.prepare.completed",
      PrepareCompletedPayload
    >;
    "executor.reachability.changed": BackendMessage<
      "executor.reachability.changed",
      SSHReachabilityRecord
    >;
    "session.launch.warning": BackendMessage<"session.launch.warning", LaunchWarningPayload>;
    "agent.profile.deleted": BackendMessage<"agent.profile.deleted", AgentProfileDeletedPayload>;
    "agent.profile.created": BackendMessage<"agent.profile.created", AgentProfileChangedPayload>;
    "agent.profile.updated": BackendMessage<"agent.profile.updated", AgentProfileChangedPayload>;
    "agent.profiles.reordered": BackendMessage<"agent.profiles.reordered", ProfileOrderPayload>;
    "auth.session.hostname.resolved": BackendMessage<
      "auth.session.hostname.resolved",
      SessionHostnameResolvedPayload
    >;

    "secrets.created": BackendMessage<"secrets.created", SecretListItem>;
    "secrets.updated": BackendMessage<"secrets.updated", SecretListItem>;
    "secrets.deleted": BackendMessage<"secrets.deleted", { id: string }>;
    "secret.changed": BackendMessage<"secret.changed", { workspace_id?: string }>;

    "github.task_pr.updated": BackendMessage<"github.task_pr.updated", TaskPR>;
    "github.task_pr.deleted": BackendMessage<"github.task_pr.deleted", TaskPRDeletedEvent>;
    "github.task_ci_options.updated": BackendMessage<
      "github.task_ci_options.updated",
      TaskCIAutomationOptions
    >;
    "github.rate_limit.updated": BackendMessage<"github.rate_limit.updated", GitHubRateLimitUpdate>;
    "github.pr_discovery_health.updated": BackendMessage<
      "github.pr_discovery_health.updated",
      GitHubPRDiscoveryHealthUpdate
    >;
    "gitlab.task_mr.updated": BackendMessage<
      "gitlab.task_mr.updated",
      TaskMR & { workspace_id: string }
    >;
    "gitlab.task_mr.deleted": BackendMessage<"gitlab.task_mr.deleted", TaskMRDeletedEvent>;
    "gitlab.task_mr_options.updated": BackendMessage<
      "gitlab.task_mr_options.updated",
      TaskMRAutomationOptions
    >;
    "run.event.appended": BackendMessage<"run.event.appended", RunEventAppendedPayload>;
  };

// Workspace file types (extracted to reduce file size)
export * from "./workspace-files";

// Session event payload types (extracted to keep backend.ts under the line budget)
export type {
  MessageAddedPayload,
  TaskSessionStateChangedPayload,
  TaskSessionActivityChangedPayload,
  TaskSessionCancellationChangedPayload,
  SessionPendingActionChangedPayload,
  TaskSessionNotificationPayload,
  TaskSessionAgentctlPayload,
  ConfigurationCommandResult,
  TurnEventPayload,
  AvailableCommandPayload,
  AvailableCommandsPayload,
  SessionModeChangedPayload,
  ShellOutputPayload,
  ProcessOutputPayload,
  ProcessStatusPayload,
  QueueStatusChangedPayload,
} from "./session-events";

export type { AgentProfilesReorderedPayload } from "./http-agents";
