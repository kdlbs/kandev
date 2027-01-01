/* eslint-disable max-lines -- HTTP DTO definitions intentionally co-locate protocol shapes. */

import type { ExecutorProvider, ExecutorType } from "./executor";
import type { AuthorExclusionWarning } from "./author-exclusion";
import type { ActiveSubagentCountFields, ForegroundActivity } from "./activity";
import type { UserSettings } from "./http-user-settings";
import type {
  RepositoryBranchPolicy,
  TaskRepository,
  WorkspaceFolder,
} from "./http-workspace-sources";
import type {
  AgentProfileId,
  RepositoryId,
  SessionId,
  TaskId,
  WorkflowId,
  WorkspaceId,
} from "./ids";
import type { OnEnterActionType, StepEvents } from "./workflow-actions";
import type { EntityReference } from "./entity-reference";
import type { TaskStatusSummary } from "./task-status-summary";
import type { SessionMetadataProjection } from "./background-work";
import type { AgentGoalReconciliation } from "@/lib/agent-goal";
import type { SessionRouteEventRow } from "./session-runtime-payloads";
export type {
  AgentProject,
  AgentProjectContextEntry,
  AgentProjectContextFile,
  AgentProjectTaskSummary,
} from "./http-agent-projects";

export type { TaskStatusSummary } from "./task-status-summary";
export type { RepositoryRecentUseApiRecord } from "./http-repository-recent-use";
export type * from "./http-mcp";

export type { ExecutorProvider, ExecutorProviderCapabilities, ExecutorType } from "./executor";
export type { ActiveSubagentCountFields, ForegroundActivity } from "./activity";
export type {
  SavedLayout,
  SidebarViewApi,
  SidebarViewDraftApi,
  SidebarTaskPrefsApi,
  SidebarTaskColorAutomation,
  SidebarTaskColorAutomationApi,
  SidebarTaskColor,
  SidebarTaskColorsApi,
  SidebarTaskColorPatchApi,
  SidebarTaskColorDimension,
  SidebarTaskColorRepositoryTarget,
  SidebarTaskColorRule,
  FixedAutomaticTaskColor,
  TaskCreateLastUsedApi,
  AppStatusBarOrderApi,
  ThreadTaskScopeApi,
  ThreadViewClauseApi,
  ThreadViewSortApi,
  ThreadViewApi,
  ThreadViewDraftApi,
  MarkdownPreviewWidth,
  LspStatusLocation,
  LastSeenDisplay,
  MessageTimeDisplay,
  MCPTaskAgentProfileDefault,
  StartupPage,
  UserSettings,
  UserSettingsResponse,
  UserSettingsUpdatePayload,
} from "./http-user-settings";
export type {
  AgentProfileRecentUseApiRecord,
  AgentProfileRecentUseContext,
} from "./http-agent-profile-recent-use";
export type {
  AttachTaskWorkspaceSourcesRequest,
  AttachTaskWorkspaceSourcesResponse,
  RepositoryBranchPolicy,
  TaskRepository,
  WorkspaceFolder,
  WorkspaceFolderSourceRequest,
  WorkspaceRepositoryPlacement,
  WorkspaceRepositoryPlacementOption,
  WorkspaceRepositoryPlacementPreview,
  WorkspaceRepositorySourceRequest,
  WorkspaceSourceRequest,
} from "./http-workspace-sources";
export * from "./ids";
export type {
  MoveToStepConfig,
  OnEnterAction,
  OnEnterActionType,
  ConfigureSessionActionConfig,
  ConfigureSessionOperation,
  ConfigureSessionRule,
  OnExitAction,
  OnExitActionType,
  OnTurnCompleteAction,
  OnTurnCompleteActionType,
  OnTurnStartAction,
  OnTurnStartActionType,
  StepEvents,
  TransitionConfig,
} from "./workflow-actions";

export type TaskState =
  | "CREATED"
  | "SCHEDULING"
  | "TODO"
  | "IN_PROGRESS"
  | "REVIEW"
  | "BLOCKED"
  | "WAITING_FOR_INPUT"
  | "COMPLETED"
  | "FAILED"
  | "CANCELLED";

export type TaskPriority = "critical" | "high" | "medium" | "low";

export type InitialWorkspaceLayout = "repository" | "task_root";

// Workflow Review Status
export type WorkflowReviewStatus = "pending" | "approved" | "changes_requested" | "rejected";

// Reasons the backend tags on an auto-deleted task.deleted event.
export type TaskDeletionReason = "pr_approved_by_user" | "pr_merged_or_closed" | "issue_closed";

// Workflow Template - pre-defined workflow configurations
export type WorkflowTemplate = {
  id: string;
  name: string;
  description?: string | null;
  is_system: boolean;
  default_steps?: StepDefinition[];
  created_at: string;
  updated_at: string;
};

export type WorkflowEarlyStopPolicy = {
  max_continues: number;
  then: "user" | "initial_agent";
};

// Step Definition - template step configuration
export type StepDefinition = {
  id?: string;
  name: string;
  position: number;
  color?: string;
  prompt?: string;
  events?: StepEvents;
  is_start_step?: boolean;
  show_in_command_panel?: boolean;
  agent_profile_id?: AgentProfileId;
  profile_session_start_policy?: WorkflowProfileSessionStartPolicy;
  profile_session_end_policy?: WorkflowProfileSessionEndPolicy;
  disable_unclassified_fallback?: boolean;
  session_target?: WorkflowSessionTarget | null;
  execution_profile_id?: AgentProfileId;
  route_generation?: number;
  route_state?: string;
  route_reason?: string;
  downstream_acp_session_id?: string;
  complete_task_on_enter?: boolean;
  completion_conditions?: WorkflowCompletionConditions | null;
  early_stop?: WorkflowEarlyStopPolicy | null;
  auto_advance_requires_signal?: boolean;
  cancel_triggers_turn_complete?: boolean;
  wip_limit?: number;
  pull_from_step_id?: string | null;
};

// Workflow Step - instance of a step on a workflow
export type WorkflowStep = {
  id: string;
  workflow_id: WorkflowId;
  name: string;
  position: number;
  color: string;
  prompt?: string;
  events?: StepEvents;
  allow_manual_move?: boolean;
  is_start_step?: boolean;
  show_in_command_panel?: boolean;
  auto_archive_after_hours?: number;
  agent_profile_id?: string;
  profile_session_start_policy?: WorkflowProfileSessionStartPolicy;
  profile_session_end_policy?: WorkflowProfileSessionEndPolicy;
  disable_unclassified_fallback?: boolean;
  session_target?: WorkflowSessionTarget | null;
  complete_task_on_enter?: boolean;
  completion_conditions?: WorkflowCompletionConditions | null;
  early_stop?: WorkflowEarlyStopPolicy | null;
  wip_limit?: number;
  pull_from_step_id?: string | null;
  /**
   * Phase 2 (ADR-0004) semantic UX hint. Backend code does not branch on this;
   * frontend uses it to choose presentation (review/approval styling, etc).
   */
  stage_type?: "work" | "review" | "approval" | "custom" | "hold";
  /**
   * ADR 0015: gate on_turn_complete transitions on an explicit
   * `step_complete_kandev` MCP signal from the agent. When true, the
   * step's auto-advance only fires once the agent (or the manual
   * fallback button) signals completion. Default false preserves
   * legacy "any turn-end advances" behaviour.
   */
  auto_advance_requires_signal?: boolean;
  /**
   * When true, an explicit user cancellation runs this step's normal
   * on_turn_complete actions after the cancelled turn settles.
   */
  cancel_triggers_turn_complete?: boolean;
  created_at: string;
  updated_at: string;
};

export type WorkflowCompletionConditions = {
  version: number;
  state: "open" | "draft" | "ready";
  required_ci: boolean;
  resolved_threads: boolean;
  human_approval: boolean;
};

// Session Step History - audit trail
export type SessionStepHistory = {
  id: string;
  session_id: SessionId;
  from_step_id?: string;
  to_step_id: string;
  trigger: string;
  actor_id?: string;
  notes?: string;
  metadata?: Record<string, unknown>;
  created_at: string;
};

// Response types for workflow APIs
export type ListWorkflowTemplatesResponse = {
  templates: WorkflowTemplate[];
  total: number;
};

export type ListWorkflowStepsResponse = {
  steps: WorkflowStep[];
  total: number;
};

export type ListSessionStepHistoryResponse = {
  history: SessionStepHistory[];
  total: number;
};

export type TaskSessionState =
  | "CREATED"
  | "STARTING"
  | "RUNNING"
  | "IDLE"
  | "WAITING_FOR_INPUT"
  | "COMPLETED"
  | "FAILED"
  | "CANCELLED";

export type TaskPendingAction = "clarification" | "permission";

export type TaskPendingActionRevision = {
  epoch: string;
  sequence: number;
};

export type WorkflowProfileSessionStartPolicy = "reuse" | "new";
export type WorkflowProfileSessionEndPolicy = "complete" | "park";
export type WorkflowSessionTarget = { kind: "initial" } | { kind: "step"; step_id: string };

export type WorkflowAgentOverrideBinding = {
  step_id: string;
  source_profile_id: string;
  replacement_profile_id: string;
  /** Set when the agent was picked in a move; absent for a creation-time replacement. */
  chosen?: boolean;
};

export type WorkflowAgentOverrides = {
  workflow_id: string;
  steps: WorkflowAgentOverrideBinding[];
};

export type WorkflowProfileSnapshotRule = {
  initial_agent_name: string;
  profile_id: string;
};

export type WorkflowProfileSnapshotStep = {
  step_id: string;
  profile_id: string;
  agent_rules?: WorkflowProfileSnapshotRule[];
};

export type WorkflowProfileSnapshot = {
  workflow_id: string;
  default_profile_id: string;
  steps: WorkflowProfileSnapshotStep[];
};

export function normalizeWorkflowProfileSessionStartPolicy(
  value: unknown,
): WorkflowProfileSessionStartPolicy {
  return typeof value === "string" && value.trim() === "new" ? "new" : "reuse";
}

export function normalizeWorkflowProfileSessionEndPolicy(
  value: unknown,
): WorkflowProfileSessionEndPolicy {
  return typeof value === "string" && value.trim() === "complete" ? "complete" : "park";
}

/**
 * Fine-grained busy substate of a session (see ADR-0049). Distinguishes
 * a foreground turn that is actively generating from one that is idle, held open
 * only by spawned background work (a subagent task, a run-in-background shell, an
 * active Monitor). `generating` is meaningful while `state === "RUNNING"`;
 * `background` may outlive the foreground turn. Delivered live over the
 * `session.activity_changed` WS event and carried on `session.state_changed`;
 * absent/`null` is treated as "generating" for a RUNNING session.
 */
export type Workflow = {
  id: WorkflowId;
  workspace_id: WorkspaceId;
  name: string;
  description?: string | null;
  /** Optional workflow-level agent instructions prepended at every step entry. */
  prompt?: string;
  workflow_template_id?: string | null;
  agent_profile_id?: AgentProfileId;
  sort_order?: number;
  hidden?: boolean;
  /**
   * Phase 2 (ADR-0004) UX hint. Frontend uses this to pick a presentation
   * shell (kanban board, office task pane, etc). Backend does NOT branch on it.
   */
  style?: "kanban" | "office" | "custom";
  /**
   * Workflow provenance. `"github"` marks workflows synced from a configured
   * GitHub repo (see workflow sync); omitted/`"manual"` for user-created
   * workflows. `source_path` is the repo-relative file the workflow was
   * synced from and is omitted for manual workflows.
   */
  source?: string;
  source_path?: string;
  /**
   * Workflow-scoped opt-in that starts GitHub Actions runs for linked public
   * fork PRs when GitHub requires maintainer approval.
   */
  auto_approve_fork_ci?: boolean;
  /** Client-only marker: the switch was changed in this draft. */
  auto_approve_fork_ci_touched?: boolean;
  created_at: string;
  updated_at: string;
};

export type WorkspaceAppPreferences = {
  enabled?: Record<string, boolean>;
  home?: string;
};

export type Workspace = {
  app_preferences?: WorkspaceAppPreferences | null;
  id: WorkspaceId;
  name: string;
  description?: string | null;
  owner_id: string;
  /** "private" (owner + explicit members) or "org" (every non-guest user). */
  /** The organization unit this workspace sits in; reach follows the tree. */
  unit_id?: string;
  /** The requesting user's role here; drives owner-only controls. */
  viewer_role?: string;
  /** Scopes the requesting user holds here. The server is authoritative. */
  scopes?: string[];
  member_count?: number;
  default_executor_id?: string | null;
  default_environment_id?: string | null;
  default_agent_profile_id?: AgentProfileId | null;
  default_config_agent_profile_id?: AgentProfileId | null;
  acp_idle_suspension_enabled: boolean;
  acp_idle_timeout_minutes: number;
  office_workflow_id?: WorkflowId;
  /** Office task identifier prefix (e.g. "KAN"). */
  task_prefix?: string;
  created_at: string;
  updated_at: string;
};

export type Repository = {
  id: RepositoryId;
  workspace_id: WorkspaceId;
  name: string;
  source_type: string;
  local_path: string;
  provider: string;
  provider_repo_id: string;
  provider_host?: string;
  provider_scope?: string;
  provider_owner: string;
  provider_name: string;
  /** Canonical credential-free clone URL for provider-backed repositories. */
  remote_url?: string;
  /** Latest task use within this workspace, when one has been recorded. */
  last_used_at?: string;
  /** Backend-owned checkout excluded from local picker choices. */
  managed_clone?: boolean;
  /** Backend-owned task worktree excluded from local picker choices. */
  task_worktree?: boolean;
  default_branch: string;
  scripts?: RepositoryScript[];
  worktree_branch_prefix: string;
  worktree_branch_template?: string;
  pull_before_worktree: boolean;
  setup_script: string;
  cleanup_script: string;
  dev_script: string;
  /**
   * Comma-separated gitignored files/globs seeded into each new worktree.
   * Append `:symlink` to an entry (e.g. `.env.local:symlink`) to link it back
   * to the main repo instead of copying it; `::symlink` escapes a literal
   * suffix. Remote executors always copy the bytes.
   */
  copy_files: string;
  secret_bindings?: RepositorySecretBinding[];
  created_at: string;
  updated_at: string;
};

export type RepositorySecretBinding = {
  key: string;
  secret_id: string;
};

/**
 * A named, reusable group of workspace repositories. Applying one fills the
 * task-creation repository picker in a single action.
 *
 * A set stores an optional base branch for each member. Applying a set copies
 * that value into the task draft; it never creates a live link to the set.
 */
export type RepositorySet = {
  id: string;
  workspace_id: WorkspaceId;
  name: string;
  description: string;
  /** Membership in apply order. Always an array, never null. */
  repositories: RepositorySetItem[];
  created_at: string;
  updated_at: string;
};

export type RepositorySetItem = {
  repository_id: RepositoryId;
  position: number;
  /** Empty or absent means that the task form should use its normal default. */
  base_branch?: string;
};

export type RepositoryScript = {
  id: string;
  repository_id: RepositoryId;
  name: string;
  command: string;
  position: number;
  created_at: string;
  updated_at: string;
};

export type ProcessOutputChunk = {
  stream: "stdout" | "stderr";
  data: string;
  timestamp: string;
};

export type ProcessInfo = {
  id: string;
  session_id: SessionId;
  kind: string;
  script_name?: string;
  command: string;
  working_dir: string;
  status: string;
  exit_code?: number | null;
  started_at: string;
  updated_at: string;
  output?: ProcessOutputChunk[];
};

/**
 * Returns the primary task repository (lowest Position, first by created_at on
 * tie). Returns undefined for repo-less tasks. Consumers that historically
 * picked `task.repositories?.[0]` should call this to get position-aware
 * selection consistent with the backend.
 */
export function primaryTaskRepository(
  repos: TaskRepository[] | undefined,
): TaskRepository | undefined {
  if (!repos || repos.length === 0) return undefined;
  let primary = repos[0];
  for (const r of repos) {
    if (r.position < primary.position) primary = r;
  }
  return primary;
}

export type Task = ActiveSubagentCountFields & {
  flag_note?: string;
  id: TaskId;
  /** Caller-supplied create-idempotency identity, absent once released. */
  external_id?: string;
  workspace_id: WorkspaceId;
  workflow_id: WorkflowId;
  workflow_step_id: string;
  /** Task-only replacements for fixed workflow step agent profiles. */
  workflow_agent_overrides?: WorkflowAgentOverrides;
  /** Workflow profiles pinned at the task's first agent start. */
  workflow_profile_snapshot?: WorkflowProfileSnapshot;
  position: number;
  title: string;
  /** Card identifier (e.g. "KAN-42"); shown in place of the title where the UI calls for it. */
  identifier?: string;
  description: string;
  /** Bounded list projection marker. Absent on canonical single-task reads. */
  projection?: "summary" | "full";
  /** True when a summary description was truncated at the 512-rune cap. */
  description_truncated?: boolean;
  /** True when the task was created in autopilot mode. Immutable after creation. */
  autopilot?: boolean;
  state: TaskState;
  priority: TaskPriority;
  wip_admitted?: boolean;
  queued_for_step_id?: string;
  queued_at?: string | null;
  repositories?: TaskRepository[];
  /** Initial working-directory layout for task creation. */
  initial_workspace_layout?: InitialWorkspaceLayout;
  workspace_folders?: WorkspaceFolder[];
  primary_session_id?: SessionId | null;
  primary_session_state?: TaskSessionState | null;
  primary_session_pending_action?: TaskPendingAction | null;
  task_pending_action?: TaskPendingAction | null;
  /** True when the task's session was mid-turn when the backend died and has
   *  not been resumed since (startup reconciliation marker). */
  interrupted?: boolean;
  /** Opaque identity for the currently visible restart warning. */
  interruption_stamp?: string;
  /** True when a workflow step's auto_start_agent on_enter action failed to
   *  launch a run for this task. */
  auto_start_failed?: boolean;
  /** True when this task inherits an archived parent's workspace and can no
   *  longer materialize or start (see internal/task/models WorkspaceOrphaned). */
  workspace_orphaned?: boolean;
  /**
   * Task-level MOST-ACTIVE-WINS activity across sessions. "generating" wins,
   * then "background"; null/absent means none is known. The count is the
   * corresponding sum of live subagents.
   */
  foreground_activity?: ForegroundActivity | null;
  /**
   * True when the task is waiting on the operator to notice, not on the
   * operator to act — a settled session with a positively-sampled background
   * process still live (spec: docs/specs/disambiguate-waiting/spec.md).
   * Outranked by pending-input and any live foreground_activity.
   */
  parked_on_background_work?: boolean;
  /** Process-local transition generation for parked_on_background_work; used to reject stale snapshots. */
  parked_revision?: number;
  /** Process-start epoch (Unix nanoseconds) the revision counter is scoped to; a lower epoch is always stale. */
  parked_epoch?: number;
  session_count?: number | null;
  review_status?: "pending" | "approved" | "changes_requested" | "rejected" | null;
  primary_executor_id?: string | null;
  primary_executor_profile_id?: string | null;
  primary_executor_type?: ExecutorType | null;
  primary_executor_name?: string | null;
  primary_agent_name?: string | null;
  primary_agent_profile_id?: string | null;
  primary_working_directory?: string | null;
  is_remote_executor?: boolean;
  is_ephemeral?: boolean;
  /**
   * The human assignee's user id, independent of the agent assignee. Advisory:
   * it records who owns the task and gates nothing.
   */
  assignee_user_id?: string;
  parent_id?: TaskId;
  archived_at?: string | null;
  created_at: string;
  updated_at: string;
  metadata?: Record<string, unknown> | null;
  /** JSON-encoded normalized task labels from the backend. */
  labels?: string;
  // Office extensions (mirror TaskDTO Go fields). Empty/undefined for kanban-origin tasks.
  origin?: TaskOrigin;
  project_id?: string;
  /** Workspace-level Agent Project identity. Independent of Office project_id. */
  agent_project_id?: string;
  agent_project_tier?: "coordinator" | "economy" | "frontier";
  // Backend-computed "owned by office" flag: true when project_id is set
  // OR workflow_id matches the workspace's office_workflow_id. See
  // isFromOfficeProjection in the Go task repo for the canonical rule.
  is_from_office?: boolean;
  status_summary?: TaskStatusSummary | null;
  /** Explicitly clears a cached status summary. Omission keeps partial-response semantics. */
  status_summary_invalidated?: boolean;
  /**
   * Whether the task's executor profile can be switched right now (nothing has
   * materialized yet). Always present on an enriched read; not gap-filled on
   * merge (an omitted value reads as ineligible, never as the cached one).
   */
  runner_editable?: boolean;
  /** Machine-readable reason for `runner_editable`; always present alongside it. */
  runner_ineligible_reason?: string;
};

// Task origin values mirror models.TaskOrigin* constants in the Go backend.
export type TaskOrigin =
  | "coordinator"
  | "manual"
  | "agent_created"
  | "routine"
  | "onboarding"
  | "automation_run"
  | "automation_task";

// isFromOffice reads the backend-computed flag (predicate lives in SQL at
// apps/backend/internal/task/repository/sqlite/task.go). Use to gate
// office-only UI like the "Open in office view" topbar link.
export const isFromOffice = (task: Task | null | undefined): boolean => !!task?.is_from_office;

export type CreateTaskResponse = Task & {
  session_id?: string;
  agent_execution_id?: string;
  agent_profile_id?: AgentProfileId;
  /**
   * Native REST creation metadata. Required on a native create response;
   * absent on custom plugin transports that keep their own contract.
   * `creation_complete` is false only when the matching task exists but its
   * required synchronous creation work has not settled.
   */
  deduplicated?: boolean;
  creation_complete?: boolean;
};

// Backend workflow step DTO (flat fields, as returned from API)
export type WorkflowStepDTO = {
  id: string;
  workflow_id: WorkflowId;
  name: string;
  position: number;
  color: string;
  prompt?: string;
  events?: StepEvents;
  allow_manual_move: boolean;
  is_start_step?: boolean;
  show_in_command_panel?: boolean;
  auto_archive_after_hours?: number;
  agent_profile_id?: AgentProfileId;
  profile_session_start_policy?: WorkflowProfileSessionStartPolicy;
  profile_session_end_policy?: WorkflowProfileSessionEndPolicy;
  disable_unclassified_fallback?: boolean;
  session_target?: WorkflowSessionTarget | null;
  stage_type?: "work" | "review" | "approval" | "custom" | "hold";
  wip_limit?: number;
  pull_from_step_id?: string | null;
  complete_task_on_enter: boolean;
  completion_conditions?: WorkflowCompletionConditions | null;
  early_stop?: WorkflowEarlyStopPolicy | null;
  auto_advance_requires_signal: boolean;
  cancel_triggers_turn_complete: boolean;
  /**
   * Bumped by the reorder endpoint each time this step's task order changes
   * (REQ-TASKS-KANBAN-TASK-REORDERING-001.25/.37). Seed
   * `kanbanMulti.orderRevisionByStepId` from this on hydration so a
   * `task.reordered` WS event received right after page load is not
   * mistaken for the first order this client has ever seen. Optional only
   * because older test fixtures omit it; the backend always sends it.
   */
  order_revision?: number;
  created_at?: string;
  updated_at?: string;
};

// Response from moving a task - includes workflow step info for automation
export type MoveTaskResponse = {
  task: Task;
  workflow_step: WorkflowStepDTO;
  workflow_entry_identity?: string;
  /** This committed entry plans no session focus; omission leaves recipient resolution pending. */
  workflow_focus_disposition?: "none";
  move_id?: string;
  entry_options?: {
    reset_context?: boolean;
    instructions?: string;
    skip_step_prompt?: boolean;
  };
};

/** Band discriminator for a within-step reorder request. */
export type ReorderBand = "admitted" | "queued";

/** One task's new position, as carried by every reorder response/event. */
export type ReorderedTaskPosition = {
  id: string;
  position: number;
};

/**
 * Success (200) and step_changed conflict (409) bodies for
 * `PUT /api/v1/workflow-steps/:id/tasks/reorder` share this shape: the
 * step's full non-hidden task list in both bands, and the revision it was
 * written at.
 */
export type ReorderStepTasksResponse = {
  workflow_step_id: string;
  revision: number;
  tasks: ReorderedTaskPosition[];
};

/** Body of a rejected reorder request: `step_changed` (409) or `invalid_reorder` (400). */
export type ReorderStepTasksErrorBody = Partial<ReorderStepTasksResponse> & {
  code: "step_changed" | "invalid_reorder";
};

/** A worktree associated with a task session (one per repo on multi-repo tasks). */
export type TaskSessionWorktree = {
  /** Session-worktree association ID. */
  id: string;
  session_id: SessionId;
  worktree_id: string;
  repository_id?: RepositoryId;
  branch_slug?: string;
  workspace_relative_path?: string;
  position: number;
  worktree_path?: string;
  worktree_branch?: string;
  worktree_origin?: "kandev" | "adopted";
  created_at?: string;
};

/** Path-free durable progress for one managed workspace recovery attempt. */
export type WorkspaceRecoveryProjection = {
  task_id: string;
  environment_id: string;
  session_id: string;
  operation_id: string;
  attempt_id: string;
  ownership_generation: string;
  revision: string;
  kind: string;
  /** Error attempt that admitted a session-owned relocation, when available. */
  error_stamp?: string;
  state: string;
  phase: string;
  repository_id?: string;
  repository_position: number;
  repository_total: number;
  completed_slots: number;
  workspace_complete: boolean;
  agent_ready: boolean;
  runner_live: boolean;
  started_at: string;
  updated_at: string;
  ended_at?: string | null;
  reason_code?: string;
};

/** Path-free identity and cause for one currently open session recovery block. */
export type SessionRecoveryBlockProjection = {
  id: string;
  incarnation_id: string;
  expected_generation: number;
  reason: string;
  consumer_reference?: string;
  delivery_submission_id?: string;
  delivery_stream_id?: string;
  updated_at: string;
};

/** Bounded storage evidence shared by live pressure and terminal causes. */
export type RuntimeStorageFailure = {
  reason?: string;
  location?: string;
  executor_label?: string;
  observed_at?: string;
  disk_available_bytes?: number;
  disk_required_bytes?: number;
  retained_bytes?: number;
  limit_bytes?: number;
  event_bytes?: number;
};

export type WorkspaceLifetime = "resource" | "persistent_volume" | "ephemeral" | "unknown";
export type OutputRecovery = "journaled" | "limited" | "unavailable" | "unknown";
export type OfflineCancellationSupport = "supported" | "unsupported" | "unknown";
export type RecoveryConnection =
  | "connected"
  | "disconnected"
  | "preparing"
  | "reconnecting"
  | "catching_up"
  | "stopped"
  | "unknown";
export type RecoveryHistoryIntegrity = "verified" | "incomplete" | "unverified" | "unknown";
export type RecoveryTurnDisposition =
  | "running"
  | "completed"
  | "paused"
  | "failed"
  | "stopped"
  | "unknown";
export type RecoverySafeAction = "none" | "resume" | "start_fresh" | "storage";
export type RecoveryStage = "checking" | "waking" | "attaching" | "verifying" | "replaying";
export type RecoveryReason =
  | "provider_asleep"
  | "provider_missing"
  | "controller_unavailable"
  | "provider_timeout"
  | "provider_auth"
  | "owner_mismatch"
  | "missing_submission"
  | "replay_gap"
  | "provider_unavailable"
  | "recovery_blocked";

/** Preflight expectations derived from an authorized executor profile. */
export type RecoveryEstimate = {
  workspace_lifetime: WorkspaceLifetime;
  output_recovery: OutputRecovery;
  offline_budget_minutes?: number | null;
  offline_cancellation: OfflineCancellationSupport;
};

/** Revisioned per-session recovery facts. Higher generation supersedes older revisions. */
export type RecoverySummary = {
  task_id: string;
  session_id: string;
  generation: number;
  revision: number;
  launch_attempt_id?: string;
  workspace_lifetime: WorkspaceLifetime;
  output_recovery: OutputRecovery;
  offline_budget_minutes?: number | null;
  offline_cancellation: OfflineCancellationSupport;
  connection: RecoveryConnection;
  last_confirmed_sync_at?: string | null;
  history_integrity: RecoveryHistoryIntegrity;
  turn_disposition: RecoveryTurnDisposition;
  safe_action: RecoverySafeAction;
  workspace_lost?: boolean;
  send_blocked?: boolean;
  /** Optional foreground recovery progress. Older servers omit these fields. */
  stage?: RecoveryStage;
  reason?: RecoveryReason;
  last_progress_at?: string;
  recheck_allowed?: boolean;
};

/** Runtime-only advisory storage state owned by the lifecycle observation. */
export type RuntimeStorageHealth = {
  state: "warning" | "normal" | "unavailable";
  storage_kind?: "journal" | "workspace";
  location: "local_runtime" | "executor_runtime" | "unknown";
  executor_label?: string;
  total_bytes?: number;
  available_bytes?: number;
  observed_at?: string;
  /** Backend receipt age. Browser freshness adds local monotonic elapsed time. */
  age_seconds?: number;
  /** Accepted delivery-health receipt time. Independent from capacity. */
  pressure_observed_at?: string;
  /** Backend receipt age for accepted delivery-health reports. Missing means unknown. */
  pressure_age_seconds?: number;
  /** Browser receipt time for this local cache entry. Never sent by the backend. */
  client_received_at_ms?: number;
  write_pressure?: boolean;
  producer_paused?: boolean;
  delivery_state?: string;
  failure_storage?: RuntimeStorageFailure;
  revision: number;
  epoch: number;
};

export type SessionNotice = {
  key: string;
  first_at: string;
  revision: number;
  agent_type: string;
  severity: "info" | "warning" | "error";
  condition?: string;
  title?: string;
  description?: string;
};

export type TaskSession = ActiveSubagentCountFields & {
  default_session_id?: string;
  id: SessionId;
  task_id: TaskId;
  /** Immutable queue ownership identity; changes when a textual session ID is recreated. */
  queue_incarnation_id?: string;
  /** Frontend-only owner for an in-flight optimistic resume projection. */
  resume_projection_id?: string;
  /** Optional user-supplied label shown on the session tab. */
  name?: string;
  agent_profile_id?: AgentProfileId;
  /** Logical profile selected by the user; dynamic profiles resolve this to a concrete launch profile. */
  execution_profile_id?: AgentProfileId;
  /** Runtime adapter that owns the session's native conversation, when known. */
  runtime_adapter_version?: string;
  /** Monotonic dynamic-route generation used for stale action rejection. */
  route_generation?: number;
  /** Durable dynamic-route state, such as starting, waiting, or action_required. */
  route_state?: string;
  /** Stable reason code for the current dynamic-route state. */
  route_reason?: string;
  /** Classified provider cause currently driving route recovery. */
  route_error_code?: string;
  route_error_class?: "transient" | "hard" | "unclassified" | string;
  route_catalogue_version?: string;
  route_retry_ordinal?: number;
  route_deadline?: string;
  route_pending_outcome?: "skip" | "stop" | string;
  /** Downstream ACP session ID for the currently selected concrete candidate. */
  downstream_acp_session_id?: string;
  /** Durable and live route-transition rows for this session. */
  route_events?: SessionRouteEventRow[];
  container_id?: string;
  /**
   * Observed runtime recorded for the same execution as `container_id`.
   * `null` means unknown; never infer it from the selected executor.
   */
  execution_runtime?: string | null;
  executor_id?: string;
  executor_name?: string;
  executor_profile_name?: string;
  /** Executor profile selected for this session; empty for legacy sessions. */
  executor_profile_id?: string;
  environment_id?: string;
  /** Current backend agent process execution identity for this session. */
  agent_execution_id?: string;
  repository_id?: RepositoryId;
  base_branch?: string;
  base_commit_sha?: string;
  worktree_id?: string;
  worktree_path?: string;
  worktree_branch?: string;
  /** Effective task root containing every attached workspace source. */
  workspace_path?: string;
  /**
   * Confirmed native-session working directory used as the base for
   * repository-relative chat links. Omitted means no update; null means the
   * backend has no authoritative value.
   */
  agent_workspace_path?: string | null;
  worktrees?: TaskSessionWorktree[];
  task_environment_id?: string;
  /** Latest path-free managed workspace recovery operation for this environment. */
  workspace_recovery?: WorkspaceRecoveryProjection | null;
  /** Current native-generation recovery causes; an empty array clears stale blocks. */
  session_recovery_blocks?: SessionRecoveryBlockProjection[];
  state: TaskSessionState;
  /** Backend-owned runtime cancellation projection; API responses include it explicitly. */
  cancellation_pending?: boolean;
  /** Process-local cancellation transition generation used to reject stale snapshots. */
  cancellation_revision?: number;
  /** Live advisory capacity; omitted by older backends and healthy peers. */
  runtime_storage_health?: RuntimeStorageHealth | null;
  /** Revisioned remote recovery projection; omitted by older backends. */
  recovery_summary?: RecoverySummary | null | undefined;
  /** Fine-grained busy substate; background may outlive the foreground turn (ADR-0049). */
  foreground_activity?: ForegroundActivity | null;
  /**
   * True when the session is waiting on the operator to notice, not on the
   * operator to act — a settled session with a positively-sampled background
   * process still live (spec: docs/specs/disambiguate-waiting/spec.md).
   * Outranked by pending-input and any live foreground_activity.
   */
  parked_on_background_work?: boolean;
  command_wait?: CommandWait | null;
  parked_on_process?: boolean;
  /**
   * Process-local transition generation for parked_on_background_work; used
   * to reject stale snapshots. Deliberately named `revision`, not
   * `parked_revision` — an accepted naming inconsistency with the task-level
   * carrier (spec round-5 F20).
   */
  revision?: number;
  /** Process-start epoch (Unix nanoseconds) the revision counter is scoped to; a lower epoch is always stale. */
  parked_epoch?: number;
  /**
   * True when a send right now would be delivered into the still-generating turn
   * (mid-turn steering) rather than blocked/queued. Live, derived from the
   * connected agent's negotiated capability plus the runtime flag; never
   * persisted. The composer uses it to promise delivery, not folding.
   */
  supports_steering?: boolean;
  /** Compact pending-input projection used when this session's messages are unloaded. */
  pending_action?: TaskPendingAction | null;
  /** Cross-channel logical clock for pending_action snapshots. */
  pending_action_revision?: TaskPendingActionRevision;
  error_message?: string;
  metadata?: SessionMetadataProjection | null;
  /** Frontend-only ordering guard for live ACP goal updates and stale hydration. */
  goal_reconciliation?: AgentGoalReconciliation;
  agent_profile_snapshot?: Record<string, unknown> | null;
  executor_snapshot?: Record<string, unknown> | null;
  environment_snapshot?: Record<string, unknown> | null;
  repository_snapshot?: Record<string, unknown> | null;
  started_at: string;
  last_activity_at?: string | null;
  completed_at?: string | null;
  updated_at: string;
  // Workflow fields
  is_primary?: boolean;
  is_passthrough?: boolean;
  review_status?: WorkflowReviewStatus;
  // Server-resolved tool_call count, populated by ListTaskSessions.
  command_count?: number;
  // Slack-style read cursor: the id of the newest message the frontend has
  // marked as read. Used to position the unread ("New") divider.
  last_read_message_id?: string;
  /** First committed Copilot managed-plugin refresh warning. Omitted when absent. */
  copilot_managed_plugins_warning_at?: string;
  session_notices?: SessionNotice[];
};

export type {
  TaskSessionsResponse,
  TaskSessionResponse,
  MarkSessionReadResponse,
  ApproveSessionResponse,
} from "./http-session-responses";

export type NotificationProviderType = "local" | "apprise" | "system" | "webhook" | "webpush";

export type NotificationProvider = {
  id: string;
  name: string;
  type: NotificationProviderType;
  config: Record<string, unknown>;
  enabled: boolean;
  events: string[];
  created_at: string;
  updated_at: string;
};

export type NotificationProvidersResponse = {
  providers: NotificationProvider[];
  apprise_available: boolean;
  events: string[];
};

export type User = {
  id: string;
  email: string;
  created_at: string;
  updated_at: string;
};

export type EditorOption = {
  id: string;
  type: string;
  name: string;
  kind: string;
  command?: string;
  scheme?: string;
  config?: Record<string, unknown>;
  installed: boolean;
  enabled: boolean;
  created_at?: string;
  updated_at?: string;
};

export type EditorsResponse = {
  folder_opening_available?: boolean;
  editors: EditorOption[];
};

export type CustomPrompt = {
  allow_agent_edits?: boolean;
  id: string;
  name: string;
  content: string;
  builtin: boolean;
  /**
   * "sync" when Prompt Sync owns the prompt (read-only); "override" when an
   * operator replaced a synced prompt locally (editable, sync leaves it).
   */
  source?: "manual" | "sync" | "override";
  /** Repository file a synced or overridden prompt comes from. */
  source_path?: string;
  /**
   * True for an override adopted from a prompt whose name a repository file
   * also uses, until the user chooses the local or repository version.
   */
  conflict?: boolean;
  /**
   * The version not in use: the kept local version of a synced prompt, or
   * the repository version of an override.
   */
  alternate_content?: string;
  created_at: string;
  updated_at: string;
};

export type PromptsResponse = {
  prompts: CustomPrompt[];
};

export type UserResponse = {
  user: User;
  settings: UserSettings;
};

/**
 * Body of `POST /api/v1/tasks/:id/transfer`. `expected_task_updated_at` is the
 * exact server string (nanosecond precision); never round-trip it through Date.
 */
export type TaskTransferRequest = {
  expected_source_workspace_id: string;
  expected_source_workflow_id: string;
  expected_source_workflow_step_id: string;
  expected_task_updated_at: string;
  destination_workspace_id: string;
  destination_workflow_id: string;
  destination_workflow_step_id: string;
  idempotency_key: string;
};

/**
 * Response of `GET /api/v1/tasks/:id/transfer-compatibility`: per destination
 * workflow that has steps, the step IDs whose saved settings match the task's
 * current step. Advisory; the transfer revalidates at commit.
 */
export type TaskTransferCompatibility = {
  compatible_step_ids_by_workflow: Record<string, string[]>;
};

/** The committed operation result; not necessarily the task's latest placement. */
export type TaskTransferReceipt = {
  operation_id: string;
  task_id: string;
  source_workspace_id: string;
  source_workflow_id: string;
  source_workflow_step_id: string;
  destination_workspace_id: string;
  destination_workflow_id: string;
  destination_workflow_step_id: string;
  destination_workflow_step_name: string;
  idempotency_key: string;
  preservation_policy: string;
  transferred_at: string;
};

export type WorkflowSnapshot = {
  workflow: Workflow;
  steps: WorkflowStepDTO[];
  tasks: Task[];
  task_coverage?: TaskCoverage;
};

export type TaskCoverage = {
  workspace_id: string;
  workflow_id: string;
  membership: "active";
  total: number;
  complete: boolean;
  ordering_profile: "sqlite_nocase_v1" | "server_only" | (string & {});
};

export type TaskWorkflowCoverage = {
  workspace_id: string;
  workflow_ids: string[];
  complete: boolean;
};

export type ListWorkflowsResponse = {
  workflows: Workflow[];
  total: number;
  task_workflow_coverage?: TaskWorkflowCoverage;
};

export type ListTasksResponse = {
  tasks: Task[];
  total: number;
};

export type SidebarTaskQuery = {
  query?: string;
  filters: Array<{
    dimension: string;
    op: string;
    value: string | string[] | boolean | boolean[];
  }>;
  sort: {
    key: string;
    direction: string;
    color?: string;
    then_by?: Array<{ key: string; direction: string; color?: string }>;
  };
  group: string;
  collapsed_group_keys: string[];
  disclosure_view_id?: string;
  collapsed_task_ids: string[];
  page: number;
  page_size: number;
  locale: string;
  grouping_revision?: string;
  grouping_generation?: string;
};

export type SidebarTaskPageEntry = {
  kind: "task" | "group" | "continuation";
  task_id?: string;
  task?: Task;
  group_key?: string;
  group_label?: string;
  group_color?: string;
  workflow_name?: string;
  workflow_id?: string;
  workflow_step_id?: string;
  workflow_step_name?: string;
  workflow_step_color?: string;
  depth?: number;
  parent_id?: string;
  parent_title?: string;
  continuation?: boolean;
  matching_count?: number;
  wip_queue_position?: number;
  wip_queue_total?: number;
  subtask_count?: number;
  running_subtask_count?: number;
};

export type SidebarTaskPageResponse = {
  /** Client reconciliation kept safe rows while membership awaits a trailing refresh. */
  provisional?: boolean;
  query_key: string;
  page: number;
  page_size: number;
  total_entries: number;
  total_tasks: number;
  total_visible_tasks: number;
  has_previous: boolean;
  has_next: boolean;
  grouping_revision?: string;
  grouping_generation?: string;
  grouping_keys?: string[];
  entries: SidebarTaskPageEntry[];
};

export type ListRepositorySetsResponse = {
  repository_sets: RepositorySet[];
  total: number;
};

export type ListRepositoryBranchPoliciesResponse = {
  repository_branch_policies: RepositoryBranchPolicy[];
  total: number;
};

export type ListRepositoriesResponse = {
  repositories: Repository[];
  total: number;
};

export type ListRepositoryScriptsResponse = {
  scripts: RepositoryScript[];
  total: number;
};

export type LocalRepository = {
  path: string;
  name: string;
  default_branch?: string;
};

export type DesktopDiscoveryRoot = {
  id: string;
  path: string;
  display_path: string;
  state: "connected" | "reconnect_required" | string;
  last_scan_at?: string;
  last_failure_at?: string;
  last_failure_code?: string;
};

export type RepositoryDiscoveryResponse = {
  roots: string[];
  repositories: LocalRepository[];
  total: number;
  desktop_runtime?: boolean;
  root_states?: DesktopDiscoveryRoot[];
  scan_time?: string;
  refreshing?: boolean;
  cached?: boolean;
  home_confirmation_required?: boolean;
  failed_roots?: string[];
};

export type RepositoryPathValidationResponse = {
  path: string;
  exists: boolean;
  is_git: boolean;
  /** @deprecated Compatibility field; manual validity is determined by `exists` and `is_git`. */
  allowed: boolean;
  default_branch?: string;
  message?: string;
};

export type Branch = {
  name: string;
  type: "local" | "remote";
  remote?: string; // remote name (e.g., "origin") for remote branches
};

export type RepositoryBranchesResponse = {
  branches: Branch[];
  total: number;
  current_branch?: string;
  // RFC3339 timestamp of the most recent `git fetch` for this repository,
  // when refresh was requested. Empty if no refresh has been performed.
  fetched_at?: string;
  // Human-readable error from the last fetch attempt for this request, if
  // one was attempted and failed. Empty otherwise.
  fetch_error?: string;
};

export type LocalRepositoryStatusResponse = {
  current_branch: string;
  dirty_files: string[];
};

export type ListWorkspacesResponse = {
  workspaces: Workspace[];
  total: number;
};

export type Executor = {
  owner_user_id?: string | null;
  id: string;
  name: string;
  type: ExecutorType;
  status: string;
  is_system: boolean;
  config?: Record<string, string>;
  profiles?: ExecutorProfile[];
  provider?: ExecutorProvider;
  created_at: string;
  updated_at: string;
};

export type ProfileEnvVar = {
  key: string;
  workspace_secret_slot_id?: string;
  workspace_provided?: boolean;
  value?: string;
  secret_id?: string;
};

export type ExecutorProfile = {
  owner_user_id?: string | null;
  id: string;
  executor_id: string;
  executor_type?: ExecutorType;
  executor_name?: string;
  name: string;
  mcp_policy?: string;
  config?: Record<string, string>;
  secret_fields?: Record<string, boolean>;
  provider?: ExecutorProvider;
  recovery_estimate?: RecoveryEstimate | null;
  prepare_script: string;
  cleanup_script: string;
  env_vars?: ProfileEnvVar[];
  created_at: string;
  updated_at: string;
};

export type ListExecutorProfilesResponse = {
  profiles: ExecutorProfile[];
  total: number;
};

export type Environment = {
  id: string;
  name: string;
  kind: string;
  is_system: boolean;
  worktree_root?: string | null;
  image_tag?: string | null;
  dockerfile?: string | null;
  build_config?: Record<string, string> | null;
  created_at: string;
  updated_at: string;
};

export type ListExecutorsResponse = {
  executors: Executor[];
  total: number;
};

export type ListEnvironmentsResponse = {
  environments: Environment[];
  total: number;
};

export type ListMessagesResponse = {
  messages: Message[];
  total: number;
  has_more: boolean;
  cursor: string;
  turns?: Turn[];
  turn_coverage?: MessageTurnCoverage;
};

export type MessageTurnCoverage = {
  message_ids: string[];
  active_turn_id: string | null;
};

export type MessageAuthorType = "user" | "agent";
export type MessageType =
  | "message"
  | "content"
  | "tool_call"
  | "tool_edit"
  | "tool_read"
  | "tool_search"
  | "tool_execute"
  | "progress"
  | "log"
  | "error"
  | "status"
  | "thinking"
  | "todo"
  | "permission_request"
  | "clarification_request"
  | "script_execution"
  | "agent_plan";

export type MessageMetadata = Record<string, unknown> & {
  entity_references?: EntityReference[];
  client_queue_id?: string;
  queue_admission_ids?: string[];
};

export type Message = {
  id: string;
  session_id: SessionId;
  task_id: TaskId;
  turn_id?: string;
  author_type: MessageAuthorType;
  author_id?: string;
  content: string;
  raw_content?: string;
  type: MessageType;
  metadata?: MessageMetadata;
  requests_input?: boolean;
  created_at: string;
  /** Authoritative per-message change signal; advances on every content/metadata update. */
  updated_at?: string;
  /** 1-based ordinal among ALL user messages of the session (ordered by
   * created_at ascending, ties by id); present only on user messages from an
   * indexed server payload, omitted on older payloads. */
  prompt_index?: number;
  /** Response-only: the accepted prompt could not retire the observed turn-error badge. */
  turn_error_acknowledgement_failed?: boolean;
};

export type Turn = {
  id: string;
  session_id: SessionId;
  task_id: TaskId;
  started_at: string;
  completed_at?: string;
  execution_profile_id?: AgentProfileId;
  route_generation?: number;
  metadata?: Record<string, unknown>;
  created_at: string;
  updated_at: string;
};

export type ListTurnsResponse = {
  turns: Turn[];
  total: number;
};

export type ListSessionRouteEventsResponse = {
  events: SessionRouteEventRow[];
};

export * from "./http-agents";

// Workflow Export/Import types
export type WorkflowExportData = {
  version: number;
  type: string;
  workflows: WorkflowPortable[];
};

export type AgentProfilePortable = {
  agent_name: string;
  profile_name?: string;
  model?: string;
  mode?: string;
  config_options?: Record<string, string>;
};

export type WorkflowPortable = {
  name: string;
  description?: string;
  prompt?: string;
  agent_profile?: AgentProfilePortable;
  steps: StepPortable[];
};

export type StepPortable = {
  name: string;
  position: number;
  color: string;
  prompt?: string;
  events: StepEvents;
  is_start_step: boolean;
  show_in_command_panel: boolean;
  allow_manual_move: boolean;
  auto_archive_after_hours?: number;
  agent_profile?: AgentProfilePortable;
  profile_session_start_policy?: WorkflowProfileSessionStartPolicy;
  profile_session_end_policy?: WorkflowProfileSessionEndPolicy;
  disable_unclassified_fallback?: boolean;
  session_target?: { kind: "initial" } | { kind: "step"; step_position: number } | null;
  complete_task_on_enter: boolean;
  completion_conditions?: WorkflowCompletionConditions | null;
  early_stop?: WorkflowEarlyStopPolicy | null;
  auto_advance_requires_signal: boolean;
  cancel_triggers_turn_complete: boolean;
  wip_limit?: number;
  pull_from_step_position?: number;
};

export type ImportWorkflowsResult = {
  created: string[];
  skipped: string[];
  warnings?: AuthorExclusionWarning[];
};

export type WorkflowImportProfileCandidate = {
  id: string;
  name: string;
  agent_name: string;
  model: string;
  mode: string;
  updated_at: string;
};

export type WorkflowImportProfileMatch = {
  id: string;
  updated_at: string;
};

export type WorkflowImportProfileStep = {
  workflow_index: number;
  workflow_name: string;
  step_position: number;
  step_name: string;
  requested_profile: AgentProfilePortable;
  matched_profile?: WorkflowImportProfileMatch;
};

export type WorkflowImportPreview = {
  skipped: string[];
  profiles: WorkflowImportProfileCandidate[];
  steps: WorkflowImportProfileStep[];
  /** Non-blocking exclude_author_provider setup warnings for the imported steps. */
  warnings?: AuthorExclusionWarning[];
};

export type WorkflowImportProfileBinding = {
  workflow_index: number;
  step_position: number;
  requested_profile: AgentProfilePortable;
  profile_id: string;
  profile_updated_at: string;
};

export type WorkflowImportProfileConflict = {
  workflow_index: number;
  step_position: number;
  workflow_name: string;
  step_name: string;
  reason: "missing_selection" | "unavailable_profile" | "changed_profile" | string;
};

export type WorkflowImportProfilesRequiredResponse = {
  code: "workflow_import_profiles_required";
  error: string;
  steps: WorkflowImportProfileConflict[];
};

// Helper function to check if a step has a specific on_enter action
export function stepHasOnEnterAction(
  step: { events?: StepEvents },
  actionType: OnEnterActionType,
): boolean {
  return step.events?.on_enter?.some((a) => a.type === actionType) ?? false;
}
export * from "./http-usage-history";

export interface CommandWait {
  live_work_ids?: string[];
  finished_work_ids?: string[];
  unconfirmed_work_ids?: string[];
  last_confirmed?: number;
  phase: "live" | "awaiting" | "inspect" | "lost" | "unknown";
  active: number;
  started: number;
  observed: number;
  completed: number;
  failed: number;
  interrupted: number;
  deadline?: number;
}
