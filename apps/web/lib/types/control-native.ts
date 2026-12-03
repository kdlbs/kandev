export type NativeDashboard = {
  workspace_id: string;
  generated_at: string;
  since: string;
  basis: "recorded_task_session_queue_transition_state";
  inference_state: "unknown";
  tasks: Record<string, number>;
  /** Full workspace workflow-stage groups, separate from recorded task states. */
  task_stages?: Array<{
    state: string;
    step_id: string;
    step_name: string;
    stage_type: string;
    count: number;
  }>;
  sessions: Record<string, number>;
  /** Unarchived, unfinished tasks whose primary session waits for input. */
  waiting_input_tasks: number;
  queued_messages: number;
  transitions_24h: number;
  completed_tasks_24h: number;
  /** Unarchived tasks queued until a WIP-limited destination step admits them; absent on older servers. */
  wip_waiting_tasks?: number;
};

/** How much of one recorded history source a workspace read returned. */
export type NativeCoverage = {
  state: "known" | "unavailable";
  reason?: string;
  total: number | null;
  returned: number;
  truncated: boolean;
};
export type NativeEvent = {
  id: string;
  kind: string;
  task_id?: string;
  session_id?: string;
  title?: string;
  /** The session state on a finish row, or the automation run status. */
  state?: string;
  occurred_at: string;
};
/** One workspace's recorded 24-hour history (activity?view=control). */
export type NativeHistory = {
  workspace_id: string;
  generated_at: string;
  since: string;
  coverage: string;
  truncated: boolean;
  sources: Record<string, NativeCoverage>;
  events: NativeEvent[];
};
/** A server-derived reason an unfinished, non-running task is not executing. */
export type NativeWaitReason =
  | "failed"
  | "hold"
  | "approval"
  | "blocked"
  | "wip_queue"
  | "waiting_input"
  | "queued_messages";
/** One unarchived task row of tasks?view=control. */
export type NativeTask = {
  task_id: string;
  workspace_id: string;
  title: string;
  state: string;
  step_id: string;
  step_name: string;
  stage_type: string;
  /** The primary session; empty when the task has none. */
  session_id: string;
  session_state: string;
  running_sessions: number;
  wait_reason?: NativeWaitReason;
  updated_at: string;
};
export type NativeTaskList = {
  kind: "tasks";
  filter: string;
  total: number;
  truncated: boolean;
  generated_at: string;
  tasks: NativeTask[];
};
