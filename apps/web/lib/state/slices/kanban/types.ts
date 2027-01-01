import type {
  ForegroundActivity,
  ReorderBand,
  ReorderedTaskPosition,
  TaskPendingAction,
  TaskOrigin,
  TaskCoverage,
  TaskWorkflowCoverage,
  TaskPriority,
  TaskState as TaskStatus,
  WorkflowProfileSessionEndPolicy,
  WorkflowProfileSessionStartPolicy,
  WorkflowSessionTarget,
  WorkflowAgentOverrides,
  WorkflowCompletionConditions,
  WorkflowEarlyStopPolicy,
  WorkflowProfileSnapshot,
  WorkflowStep,
} from "@/lib/types/http";
import type { TaskStatusSummary } from "@/lib/types/task-status-summary";
import type { BeginTaskRemovalInput, TaskRemovalState } from "@/lib/state/task-removal";
import type {
  WorkflowSessionFocusCancelScope,
  WorkflowSessionFocusState,
  WorkflowSessionFocusStart,
  WorkflowSessionFocusTaskProjection,
} from "@/lib/state/workflow-session-focus";

export type KanbanStepEvents = {
  on_enter?: Array<{ type: string; config?: Record<string, unknown> }>;
  on_turn_start?: Array<{ type: string; config?: Record<string, unknown> }>;
  on_turn_complete?: Array<{ type: string; config?: Record<string, unknown> }>;
  on_exit?: Array<{ type: string; config?: Record<string, unknown> }>;
  on_comment?: Array<{ type: string; config?: Record<string, unknown> }>;
  on_blocker_resolved?: Array<{ type: string; config?: Record<string, unknown> }>;
  on_children_completed?: Array<{ type: string; config?: Record<string, unknown> }>;
  on_approval_resolved?: Array<{ type: string; config?: Record<string, unknown> }>;
  on_heartbeat?: Array<{ type: string; config?: Record<string, unknown> }>;
  on_budget_alert?: Array<{ type: string; config?: Record<string, unknown> }>;
  on_agent_error?: Array<{ type: string; config?: Record<string, unknown> }>;
  on_pr_merged?: Array<{ type: string; config?: Record<string, unknown> }>;
  on_pr_closed?: Array<{ type: string; config?: Record<string, unknown> }>;
};

/**
 * One end of a dependency edge. Carries title and state so the dependency chip
 * and blocked badge render without fetching each related task.
 *
 * `status` is the resolution verdict and is only meaningful on `dependsOn`
 * entries: "resolved" (finished successfully), "failed" (FAILED/CANCELLED —
 * halts the chain), or "pending" (unfinished work, whether archived or not).
 */
export type TaskDependencyRef = {
  id: string;
  title?: string;
  state?: TaskStatus;
  status?: "resolved" | "failed" | "pending";
};

export type KanbanState = {
  taskCoverage?: TaskCoverage;
  /** Ordered membership; tasks is the canonical compatibility projection. */
  taskIds?: string[];
  workflowId: string | null;
  steps: Array<{
    id: string;
    title: string;
    color: string;
    position: number;
    events?: KanbanStepEvents;
    allow_manual_move?: boolean;
    auto_advance_requires_signal?: boolean;
    prompt?: string;
    is_start_step?: boolean;
    show_in_command_panel?: boolean;
    agent_profile_id?: string;
    session_target?: WorkflowSessionTarget | null;
    profile_session_start_policy?: WorkflowProfileSessionStartPolicy;
    profile_session_end_policy?: WorkflowProfileSessionEndPolicy;
    disable_unclassified_fallback?: boolean;
    complete_task_on_enter?: boolean;
    completion_conditions?: WorkflowCompletionConditions | null;
    early_stop?: WorkflowEarlyStopPolicy | null;
    cancel_triggers_turn_complete?: boolean;
    /** Maximum concurrent tasks allowed in this step. 0 or undefined means unlimited. */
    wip_limit?: number;
    /** Optional upstream step used by automation to pull more work. */
    pull_from_step_id?: string | null;
    /**
     * Phase 2 (ADR-0004) semantic UX hint. Read by `<TaskMetaRail>` to
     * pick the right meta surface (review/approval shows multi-agent
     * decisions). Backend never branches on this field.
     */
    stage_type?: "work" | "review" | "approval" | "custom" | "hold";
    /**
     * Last order-revision this step's task order was written at
     * (REQ-TASKS-KANBAN-TASK-REORDERING-001.25/.37), as of when this step
     * record was fetched. Seeded into `kanbanMulti.orderRevisionByStepId` on
     * hydration so a `task.reordered` WS event received right after page
     * load is compared against the hydrated value instead of the "no
     * revision recorded yet" fallback.
     */
    order_revision?: number;
  }>;
  tasks: Array<{
    id: string;
    workspaceId?: string;
    // Required for workflow-backed kanban tasks: every producer (kanban.update
    // WS handler, snapshotToState, toKanbanTask) must populate it, or the
    // prevent-auto-start gate would resolve a task's step list against the
    // wrong workflow. Ephemeral tasks are filtered out before this point.
    workflowId: string;
    workflowStepId: string;
    workflowAgentOverrides?: WorkflowAgentOverrides;
    workflowProfileSnapshot?: WorkflowProfileSnapshot;
    title: string;
    /** Card identifier (e.g. "KAN-42"); shown in place of the title where the UI calls for it. */
    identifier?: string;
    description?: string;
    /**
     * Record completeness: "full" only from a confirmed canonical read,
     * "summary" from a bounded list projection, and "partial" from an
     * event-only WebSocket stub.
     */
    projection?: "full" | "summary" | "partial";
    /** True when a summary description was truncated at the 512-rune cap. */
    descriptionTruncated?: boolean;
    flagNote?: string;
    autopilot?: boolean;
    priority?: TaskPriority;
    origin?: TaskOrigin | string;
    position: number;
    state?: TaskStatus;
    /** Primary repository id (lowest position). Kept for backwards compat. */
    repositoryId?: string;
    /**
     * All repositories linked to the task, ordered by Position. Optional so
     * legacy SSR payloads still parse; multi-repo UI consumers should prefer
     * this over repositoryId.
     */
    repositories?: Array<{
      id: string;
      repository_id: string;
      base_branch: string;
      checkout_branch?: string;
      workspace_relative_path?: string;
      branch_policy_id?: string;
      branch_policy_name?: string;
      branch_policy_base_branch?: string;
      branch_policy_branch_template?: string;
      branch_policy_pull_request_target?: string;
      position: number;
    }>;
    workspaceFolders?: Array<{
      id: string;
      local_path: string;
      display_name: string;
      position: number;
    }>;
    initialWorkspaceLayout?: "repository" | "task_root";
    primarySessionId?: string | null;
    primarySessionState?: string | null;
    primarySessionPendingAction?: TaskPendingAction | null;
    taskPendingAction?: TaskPendingAction | null;
    /**
     * Task-level MOST-ACTIVE-WINS activity aggregate;
     * undefined/null when no session is running. Drives the board card and task
     * list background-running affordance.
     */
    foregroundActivity?: ForegroundActivity | null;
    /** True when the task's session was mid-turn when the backend died. */
    interrupted?: boolean;
    /** Opaque identity for the currently visible restart warning. */
    interruptionStamp?: string;
    /** Monotonic client generation for explicit interruption-marker updates. */
    interruptedGeneration?: number;
    /** True when a workflow step's auto_start_agent on_enter action failed to
     *  launch a run for this task. */
    autoStartFailed?: boolean;
    /**
     * True when the task is waiting on the operator to notice, not on the
     * operator to act — a settled session with a positively-sampled
     * background process still live (spec:
     * docs/specs/disambiguate-waiting/spec.md). Outranked by pending-input
     * and any live foregroundActivity.
     */
    parkedOnBackgroundWork?: boolean;
    /** Process-local transition generation for parkedOnBackgroundWork; used to discard a stale event. */
    parkedRevision?: number;
    /** Process-start epoch (Unix nanoseconds) the revision counter is scoped to; a lower epoch is always stale. */
    parkedEpoch?: number;
    /** True when this task inherits an archived parent's workspace and can no
     *  longer materialize or start. */
    workspaceOrphaned?: boolean;
    /** Live subagents across this task's sessions; drives the board count chip. */
    activeSubagentCount?: number;
    sessionCount?: number | null;
    reviewStatus?: "pending" | "approved" | "changes_requested" | "rejected" | null;
    primaryExecutorId?: string | null;
    primaryExecutorProfileId?: string | null;
    primaryExecutorType?: string | null;
    primaryExecutorName?: string | null;
    primaryAgentProfileId?: string | null;
    primaryAgentName?: string | null;
    labels?: string[];
    isRemoteExecutor?: boolean;
    /** Backend-owned discriminator for task hierarchy rules. Absent means non-Office. */
    isFromOffice?: boolean;
    /** Human assignee (user id). Independent of any agent assignment. */
    assigneeUserId?: string;
    parentTaskId?: string | null;
    workspaceMode?: "inherit_parent" | "new_workspace" | "shared_group";
    updatedAt?: string;
    createdAt?: string;
    wipAdmitted?: boolean;
    queuedForStepId?: string;
    queuedAt?: string;
    /**
     * Task dependencies. Derived on the backend per read (never stored), so
     * these arrive fresh on every boot payload and task.updated event.
     */
    blocked?: boolean;
    /** "pending" | "failed" | "unknown"; absent when not blocked. */
    blockedReason?: string;
    /** Direct predecessors — the tasks this one is waiting on. Not transitive. */
    dependsOn?: TaskDependencyRef[];
    /** Direct dependents — the tasks waiting on this one. Not transitive. */
    blocks?: TaskDependencyRef[];
    /** Symmetric non-blocking relationships. */
    related?: TaskDependencyRef[];
    /** A launch intent is waiting on dependency resolution. */
    startWhenUnblocked?: boolean;
    isPRReview?: boolean;
    isIssueWatch?: boolean;
    metadata?: Record<string, unknown> | null;
    isArchived?: boolean;
    issueUrl?: string;
    issueNumber?: number;
    statusSummary?: TaskStatusSummary | null;
    /** Whether the executor profile can be switched right now. Never gap-filled on merge. */
    runnerEditable?: boolean;
    /** Machine-readable reason for `runnerEditable`. Never gap-filled on merge. */
    runnerIneligibleReason?: string;
  }>;
  isLoading?: boolean;
};

export type WorkflowSnapshotData = {
  taskIds?: string[];
  taskCoverage?: TaskCoverage;
  workflowId: string;
  workflowName: string;
  steps: KanbanState["steps"];
  tasks: KanbanState["tasks"];
  isPlaceholder?: boolean;
  /** A known-empty failed fetch is retryable after a task-page remount. */
  fetchFailed?: boolean;
};

export type KanbanMultiState = {
  snapshots: Record<string, WorkflowSnapshotData>;
  isLoading: boolean;
  /**
   * Last-applied `order_revision` per workflow step
   * (REQ-TASKS-KANBAN-TASK-REORDERING-001.16/.19/.25/.27). An unsolicited
   * `task.reordered` WS event only applies when its revision is strictly
   * greater than this; a response to the board's own reorder request applies
   * unconditionally and then advances it.
   */
  orderRevisionByStepId: Record<string, number>;
  /**
   * Bands with a reorder request currently in flight, keyed
   * `${stepId}:${band}` (REQ-TASKS-KANBAN-TASK-REORDERING-001.27). While a
   * band's key is present, the board suspends further reorder input on that
   * band and holds its optimistic order rather than applying an incoming
   * published order to it.
   */
  pendingReorderBandKeys: Record<string, true>;
  /**
   * The most recent published order withheld from a band because it arrived
   * while that band's own reorder request was in flight, keyed
   * `${stepId}:${band}`. Reconciled against the request's own resolution by
   * revision (the higher of the two wins, the response breaking a tie) when
   * that request settles, then cleared either way.
   */
  withheldReorderByBandKey: Record<
    string,
    { revision: number; tasks: ReorderedTaskPosition[] } | undefined
  >;
};

export type SidebarArchivedTasksState = {
  itemsByWorkspaceId: Record<string, KanbanState["tasks"]>;
  loadedByWorkspaceId: Record<string, boolean>;
  loadingByWorkspaceId: Record<string, boolean>;
  errorByWorkspaceId: Record<string, string | null>;
  revisionByWorkspaceId: Record<string, number>;
};

export type WorkflowsState = {
  taskWorkflowCoverage?: TaskWorkflowCoverage;
  /** Workflow events advance this while the last usable creation steps remain available. */
  creationRevision?: number;
  creationSteps?: {
    revision?: number;
    workspaceId: string;
    items: Array<Pick<WorkflowStep, "id" | "workflow_id" | "name" | "position" | "events">>;
  };
  /**
   * Workspace whose `items` were fetched with hidden workflows included. The
   * map holds one entry and is replaced wholesale with `items`.
   */
  hiddenLoadedByWorkspaceId?: Record<string, boolean>;
  items: Array<{
    id: string;
    workspaceId: string;
    name: string;
    description?: string | null;
    prompt?: string;
    sortOrder?: number;
    agent_profile_id?: string;
    source?: string;
    source_path?: string;
    auto_approve_fork_ci?: boolean;
    hidden?: boolean;
    /**
     * Phase 2 (ADR-0004) UX hint. Read by `<TaskMetaRail>` to choose the
     * right meta surface (kanban / office / multi-agent). Backend never
     * branches on this field.
     */
    style?: "kanban" | "office" | "custom";
  }>;
  activeId: string | null;
};

export const WORKSPACE_CONTEXT_COLLECTIONS = ["workflows", "repositories", "steps"] as const;
export type WorkspaceContextCollection = (typeof WORKSPACE_CONTEXT_COLLECTIONS)[number];
export type WorkspaceContextReadError =
  | "transient"
  | "access_denied"
  | "not_found"
  | "invalid"
  | "cancelled"
  | "unknown";
export type WorkspaceContextReadState = {
  workspaceId: string | null;
  generation: number;
  pending: Record<WorkspaceContextCollection, boolean>;
  errors: Record<WorkspaceContextCollection, WorkspaceContextReadError | null>;
  retryAfterMs: Record<WorkspaceContextCollection, number | null>;
  /** Request owner for each collection's latest asynchronous read. */
  requestIds: Record<WorkspaceContextCollection, string | null>;
  /** Snapshot reads are tracked separately from the workflow list read. */
  snapshotPending: boolean;
  snapshotError: WorkspaceContextReadError | null;
  snapshotRetryAfterMs: number | null;
  snapshotRequestId: string | null;
  retryVersion: number;
  retryCycle: number;
};

export type TaskState = {
  activeTaskId: string | null;
  activeSessionId: string | null;
  // pinnedSessionId tracks the session the USER explicitly selected.
  // Set by setActiveSession (user-initiated). Cleared when navigating to a
  // different task or when an automatic handoff explicitly takes over. WS
  // auto-adopt paths must not override a non-terminal pin for the active task.
  pinnedSessionId: string | null;
  // lastSessionByTaskId remembers the most-recent active session for each task.
  // Unlike pinnedSessionId (single global slot, cleared on task change), this
  // map survives task switches so navigating back to a task can restore the
  // user's last-selected session instead of always jumping to primary.
  lastSessionByTaskId: Record<string, string>;
  // resumeSkippedSessionIds records sessions whose open-time auto-resume was
  // skipped because the prevent-auto-start-on-open preference is enabled. A
  // Record (not a Set): the slice is Immer-managed and SSR-hydrated, so a
  // native Set would break mutation and serialization. The Start agent button
  // renders for these sessions until the agent confirms RUNNING.
  resumeSkippedSessionIds: Record<string, true>;
};

export type KanbanSliceState = {
  kanban: KanbanState;
  kanbanMulti: KanbanMultiState;
  sidebarArchivedTasks: SidebarArchivedTasksState;
  /** Fresh status projections for bounded sidebar pages, keyed by workspace then task. */
  sidebarStatusSummaryByWorkspaceId: Record<string, Record<string, TaskStatusSummary>>;
  workflows: WorkflowsState;
  workspaceContextGeneration: number;
  workspaceContextRead: WorkspaceContextReadState;
  tasks: TaskState;
  /** Browser-local one-shot focus handoff for an explicitly moved task. */
  workflowSessionFocus: WorkflowSessionFocusState;
  /** Browser-local removal intent. It is deliberately excluded from hydration. */
  taskRemoval: TaskRemovalState;
};

export type KanbanSliceActions = {
  resetKanbanWorkspaceContext: () => void;
  // eslint-disable-next-line max-params -- positional arguments mirror the store action's small read contract
  setWorkspaceContextRead: (
    collection: WorkspaceContextCollection,
    workspaceId: string,
    generation: number,
    result: "pending" | "success" | WorkspaceContextReadError,
    retryAfterMs?: number,
    requestId?: string,
  ) => void;
  setWorkspaceSnapshotRead: (
    workspaceId: string,
    generation: number,
    result: "pending" | "success" | WorkspaceContextReadError,
    retryAfterMs?: number,
    requestId?: string,
  ) => void;
  requestWorkspaceContextRefresh: (resetRetryCycle?: boolean) => void;
  setActiveWorkflow: (workflowId: string | null) => void;
  setWorkflows: (
    workflows: WorkflowsState["items"],
    coverage?: TaskWorkflowCoverage,
    options?: { hiddenIncluded?: boolean; workspaceId?: string | null },
  ) => void;
  reorderWorkflowItems: (workflowIds: string[]) => void;
  setActiveTask: (taskId: string) => void;
  /** Automatic task selection that must not invalidate a user navigation revision. */
  setActiveTaskAuto: (taskId: string) => void;
  setActiveSession: (taskId: string, sessionId: string, options?: { remember?: boolean }) => void;
  // setActiveSessionAuto updates the active session without creating or
  // clearing a user pin. Callers that intentionally override a pin must clear
  // it explicitly after checking no non-terminal manual pin should be preserved.
  setActiveSessionAuto: (taskId: string, sessionId: string) => void;
  clearActiveSession: () => void;
  beginWorkflowSessionFocus: (input: WorkflowSessionFocusStart) => number | null;
  bindWorkflowSessionFocus: (input: {
    requestId: number;
    presentationToken: number;
    entryIdentity: string;
  }) => void;
  reconcileWorkflowSessionFocus: (
    taskId: string,
    responseProjection?: WorkflowSessionFocusTaskProjection,
  ) => void;
  cancelWorkflowSessionFocus: (scope?: WorkflowSessionFocusCancelScope) => void;
  acknowledgeWorkflowSessionFocus: (requestId: number) => void;
  // setResumeSkipped records/clears the resume-skipped marker for a session.
  // Recording is guarded at the call site (the session-resumption hook reads
  // the live session row with typed store access), so a stale status response
  // can never leave a Start button while the agent is actually running.
  setResumeSkipped: (sessionId: string, skipped: boolean) => void;
  beginTaskRemoval: (input: Omit<BeginTaskRemovalInput, "token">) => string | null;
  recordTaskRemovalResult: (
    token: string,
    taskIds: string[],
    outcome: "succeeded" | "failed" | "unknown",
  ) => void;
  releaseTaskRemoval: (token: string) => void;
  advanceTaskNavigationRevision: () => void;
  setWorkflowSnapshot: (
    workflowId: string,
    data: WorkflowSnapshotData,
    options?: { stageClaimsReconciled?: boolean },
  ) => void;
  setKanbanMultiLoading: (loading: boolean) => void;
  clearKanbanMulti: () => void;
  updateMultiTask: (workflowId: string, task: KanbanState["tasks"][number]) => void;
  removeMultiTask: (workflowId: string, taskId: string) => void;
  setStepOrderRevision: (stepId: string, revision: number) => void;
  setBandReorderPending: (stepId: string, band: ReorderBand, pending: boolean) => void;
  setWithheldReorder: (
    stepId: string,
    band: ReorderBand,
    payload: { revision: number; tasks: ReorderedTaskPosition[] } | null,
  ) => void;
  setSidebarArchivedTasks: (
    workspaceId: string,
    tasks: KanbanState["tasks"],
    expectedRevision?: number,
  ) => boolean;
  setSidebarArchivedTasksLoading: (workspaceId: string, loading: boolean) => void;
  setSidebarArchivedTasksError: (workspaceId: string, error: string | null) => void;
  upsertSidebarArchivedTask: (workspaceId: string, task: KanbanState["tasks"][number]) => void;
  removeSidebarArchivedTask: (taskId: string, workspaceId?: string) => void;
  /** Retains one live task summary for consumers whose task is not a board row
   * (for example an ephemeral Quick Chat task). */
  recordSidebarStatusSummary: (
    workspaceId: string,
    taskId: string,
    summary: TaskStatusSummary,
  ) => void;
};

export type KanbanSlice = KanbanSliceState & KanbanSliceActions;
