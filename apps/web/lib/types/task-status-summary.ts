import type { ForegroundActivity, TaskPendingAction, TaskSessionState } from "./http";
import type { TaskLaunchRecoveryAction } from "./task-launch-error";

export type AgentErrorCause = {
  operation?: string;
  code?: string;
  detail?: string;
  reason?: string;
  requested_model?: string;
  effective_model?: string;
  attempted_model?: string;
  requested_setting?: string;
  effective_setting?: string;
  setting_config_id?: string;
  setting_source?: string;
  requested_mode?: string;
  effective_mode?: string;
  runtime_version?: string;
  prompt_not_sent?: boolean;
  exit_code?: number;
  storage?: {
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
};

export type TaskStatusSummaryActiveError = {
  scope?: "session" | "task";
  session_id?: string;
  task_repository_id?: string;
  stamp: string;
  occurred_at: string;
  preview: string;
  details?: string;
  category?: string;
  execution_id?: string;
  phase?: string;
  attempt_id?: string;
  causes?: AgentErrorCause[];
  recovery_actions?: TaskLaunchRecoveryAction[];
};

export type TaskStatusSummaryTurnError = {
  /** Source session of the failed turn. Attention is task-wide but only this session can acknowledge it with a prompt. */
  session_id?: string;
  turn_id?: string;
  /** Idempotent failed-turn message id; also the acknowledgement stamp. */
  message_id?: string;
  stamp: string;
  occurred_at: string;
  preview: string;
};

export type TaskStatusSummaryLaunchQueue = {
  session_id?: string;
  agent_profile_id?: string;
  workflow_step_id?: string;
  queued_at: string;
  reason: "session_capacity" | "ownership_unavailable" | "replay_error";
  retrying: boolean;
  capacity?: {
    policy?: "automatic" | "all";
    grade_in_use?: Record<string, number>;
    grade_limits?: Record<string, number>;
    needs_configuration?: boolean;
    in_use: number;
    limit: number;
    observed_at: string;
  };
};

export type TaskStatusSummaryQuotaWait = {
  session_id: string;
  reason: "quota_limited";
  /** Instant a fresh selection is attempted again, as an ISO-8601 timestamp. */
  deadline: string;
};

/**
 * The newest thing the agent said to the user, as bounded plain text. Present
 * only while the `cardLatestMessage` feature toggle is on.
 */
export type TaskStatusSummaryLatestMessage = {
  session_id: string;
  message_id: string;
  created_at: string;
  preview: string;
};

export type TaskStatusSummaryCompletionGate = {
  revision: number;
  criteria_count: number;
  verified_count: number;
  blocker_count: number;
  blocked: boolean;
};

export type TaskStatusSummaryWorkflowCompletion = {
  kind: "condition" | "wait";
  state: string;
  reason?: string;
  expected?: string;
  observed?: string;
  action?: string;
  version: string;
  deadline?: string;
  retry_at?: string;
  url?: string;
};

export type TaskStatusSummary = {
  revision: number;
  updated_at: string;
  pr_projection_version?: number;
  /** Semantic task activity, separate from summary projection freshness. */
  last_activity_at?: string;
  primary_session?: {
    id: string;
    state: TaskSessionState;
  } | null;
  /** Task-wide RUNNING evidence. Undefined identifies a legacy summary. */
  has_running_session?: boolean;
  foreground_activity?: ForegroundActivity;
  active_subagent_count?: number;
  pending_action?: TaskPendingAction;
  /** Number of prompts currently en-queued for the task (all sessions). */
  queued_prompt_count?: number;
  /** Automatic session launch waiting for admission, independent of the selected session. */
  launch_queue?: TaskStatusSummaryLaunchQueue | null;
  completion_gate?: TaskStatusSummaryCompletionGate | null;
  workflow_completion?: TaskStatusSummaryWorkflowCompletion | null;
  /** Sorted IDs of sessions with an unread transcript-visible message. */
  unread_session_ids?: string[];
  /** A session parked on an exhausted provider limit, until it lifts. */
  quota_wait?: TaskStatusSummaryQuotaWait | null;
  /** Newest agent message across the task's sessions; a session waiting for an answer goes first. */
  latest_message?: TaskStatusSummaryLatestMessage | null;
  active_error?: TaskStatusSummaryActiveError | null;
  /** Current task-owned failure, independent of the selected session. */
  task_error?: TaskStatusSummaryActiveError | null;
  /** Current failed-turn attention. Never blocks the composer or authorizes recovery. */
  turn_error?: TaskStatusSummaryTurnError | null;
  git?: {
    additions?: number;
    deletions?: number;
    changed_files?: number;
    ahead?: number;
    behind?: number;
    comparison_unavailable?: boolean;
  } | null;
  pull_request?: {
    count?: number;
    open_count?: number;
    attention?: boolean;
    auto_fix_enabled?: boolean;
    auto_merge_enabled?: boolean;
    has_merge_conflicts?: boolean;
    has_any_merge_conflicts?: boolean;
    workflow_approval_required?: boolean;
    workflow_approval_stale?: boolean;
    workflow_approval_pr_number?: number;
    workflow_approval_repository?: string;
    merge_conflict_pr_number?: number;
    merge_conflict_repository?: string;
    ci_state?: string;
    ci_has_active_checks?: boolean;
    ci_pr_number?: number;
    ci_repository?: string;
    ci_stale?: boolean;
    corner_has_progress?: boolean;
    corner_has_failure?: boolean;
    aggregate_state?: string;
    state?: string;
    number?: number;
    url?: string;
  } | null;
};
