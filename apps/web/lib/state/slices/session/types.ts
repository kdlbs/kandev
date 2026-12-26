import type {
  Message,
  TaskPendingAction,
  TaskPendingActionRevision,
  TaskSession,
  WorkspaceRecoveryProjection,
  Turn,
  TaskPlan,
  TaskPlanCommentSnapshot,
  TaskPlanRevision,
  TaskWalkthrough,
} from "@/lib/types/http";
import type { EntityReference } from "@/lib/types/entity-reference";
import type { ObservedPrompts } from "@/lib/session-last-prompt";
import type { TurnChangeSetSummary } from "@/lib/types/turn-changes";
import type { ConfirmedSessionRemovals } from "@/lib/state/session-removal";

export type ActiveTurnWindowObservation = {
  activeTurnId: string | null;
  reconcileEpoch: number;
  updatedAt?: string;
};

export type MessagesState = {
  timelineBySession?: Record<string, import("@/lib/types/session-timeline").SessionTimelineState>;
  bySession: Record<string, Message[]>;
  metaBySession: Record<
    string,
    {
      /** Initial/refetch loading (never touched by older-page merges). */
      isLoading: boolean;
      /** Older-page request in flight (set by the shared pagination coordinator). */
      isLoadingMore: boolean;
      /** True after an authoritative newest-window response or boot payload. */
      historyInitialized: boolean;
      hasMore: boolean;
      oldestCursor: string | null;
    }
  >;
};

/** Prompts are fetched independently from the transcript with their own page metadata. */
export type PromptsState = MessagesState & {
  /** Incremented when a session is removed to reject stale prompt requests. */
  generationBySession: Record<string, number>;
  /** Incremented whenever an authoritative prompt refresh begins. */
  refreshGenerationBySession: Record<string, number>;
  /** Only the transcript's own completed projection read establishes authority. */
  authoritativeBySession: Record<string, true>;
  observedBySession: Record<string, ObservedPrompts>;
  deletedIdsBySession: Record<string, Record<string, true>>;
};
export type TurnsState = {
  bySession: Record<string, Turn[]>;
  activeBySession: Record<string, string | null>; // sessionId -> active turnId
  /** Completed-turn IDs whose empty-turn notice was already emitted. */
  emptyTurnNoticeTurnIdsBySession?: Record<string, Record<string, true>>;
  /** Message IDs whose matching turn rows were read with the same message window. */
  windowCoverageBySession?: Record<string, { messageIds: string[]; activeTurnObserved: boolean }>;
  /**
   * Sessions whose FULL persisted turn history has entered the store (SSR
   * hydration or a complete REST fetch). Distinct from `bySession` presence:
   * WS `session.turn.*` events seed individual live turns without the history,
   * so `bySession[sessionId]` being non-empty is NOT proof the history is
   * loaded. The debug metadata dialog and turn-derived UI resolve turns only
   * when this marker is set.
   */
  loadedBySession: Record<string, boolean>;
  /**
   * Per-session generation counter bumped by authoritative active-marker
   * clears (source adoption). A REST hydration started before the bump must
   * not resurrect the marker from a stale snapshot.
   */
  reconcileEpochBySession: Record<string, number>;
  /**
   * Per-session settled-boundary timestamp (RFC3339, compared with nanosecond
   * precision). Set by authoritative boundaries (source adoption,
   * settled-session clears). Any turn that STARTED at or before the boundary
   * must never become active again — a delayed WS `session.turn.started`, a
   * stale hydration, or a force-merged snapshot naming it are all rejected.
   * Turns started after the boundary (genuine resumes) are unaffected.
   */
  settledBoundaryBySession: Record<string, string>;
};

export type TurnChangesState = {
  bySession: Record<string, TurnChangeSetSummary[]>;
  nextOffsetBySession: Record<string, number | null>;
  loadedBySession: Record<string, boolean>;
};

export type TaskSessionsState = {
  items: Record<string, TaskSession>;
  /** Sessions whose full server snapshot has been installed, not just a live partial row. */
  authoritativeBySessionId?: Record<string, true>;
  /** Client-only deletion evidence; ordinary cache eviction does not record it. */
  confirmedRemovals?: ConfirmedSessionRemovals;
  /** Monotonic client event generation used to order live activity against REST refreshes. */
  activityEpochBySession?: Record<string, number>;
  /** Monotonic cursor generation used to keep older REST snapshots from regressing read state. */
  readCursorEpochBySession?: Record<string, number>;
  /** Per-session generation used to keep recovery notifications ahead of stale hydration. */
  workspaceRecoveryEpochBySession?: Record<string, number>;
  /** Latest event projection for sessions that have not hydrated yet. */
  workspaceRecoveryByEnvironment?: Record<string, WorkspaceRecoveryProjection>;
};

export type TaskSessionHydrationEpoch = {
  activity: number;
  readCursor: number;
  workspaceRecovery?: number;
};

export type TaskSessionsByTaskState = {
  itemsByTaskId: Record<string, TaskSession[]>;
  loadingByTaskId: Record<string, boolean>;
  loadedByTaskId: Record<string, boolean>;
  errorByTaskId?: Record<string, string | null>;
};

export type PendingActionProjection = Pick<
  TaskSession,
  "pending_action" | "pending_action_revision"
>;

export type PendingActionOrphanProjection = PendingActionProjection & {
  task_id: string;
};

export type SessionAgentctlStatus = {
  status: "starting" | "ready" | "error";
  errorMessage?: string;
  agentExecutionId?: string;
  /** Startup identity retained when live session state implies readiness. */
  startingExecutionId?: string;
  updatedAt?: string;
};

export type SessionAgentctlState = {
  itemsBySessionId: Record<string, SessionAgentctlStatus>;
};

export type Worktree = {
  id: string;
  sessionId: string;
  repositoryId?: string;
  path?: string;
  branch?: string;
};

export type WorktreesState = {
  items: Record<string, Worktree>;
};

export type SessionWorktreesState = {
  itemsBySessionId: Record<string, string[]>;
};

export type PendingModelState = {
  bySessionId: Record<string, string>;
};

export type ActiveModelState = {
  bySessionId: Record<string, string>;
};

/** Ordered slot pair for the compare-revisions feature. Either slot may be
 * null. Reducers enforce a 2-slot cap and reject duplicates. */
export type ComparePair = [string | null, string | null];

export type PlanCommentMigrationStatus =
  | "idle"
  | "running"
  | "retrying"
  | "complete"
  | "waiting_for_plan"
  | "failed";

export type PlanCommentMigrationState = {
  status: PlanCommentMigrationStatus;
  pendingCount: number;
  failure: "transient" | "conflict" | "rejected" | null;
};

export type TaskPlansState = {
  byTaskId: Record<string, TaskPlan | null>;
  loadingByTaskId: Record<string, boolean>;
  loadedByTaskId: Record<string, boolean>;
  savingByTaskId: Record<string, boolean>;
  commentsByTaskId: Record<string, TaskPlanCommentSnapshot | undefined>;
  commentsLoadingByTaskId: Record<string, boolean>;
  commentsLoadedByTaskId: Record<string, boolean>;
  commentsErrorByTaskId: Record<string, string | undefined>;
  commentsMigrationByTaskId: Record<string, PlanCommentMigrationState | undefined>;
  revisionsByTaskId: Record<string, TaskPlanRevision[]>;
  revisionsLoadingByTaskId: Record<string, boolean>;
  revisionsLoadedByTaskId: Record<string, boolean>;
  revisionContentCache: Record<string, string>; // revisionId -> content
  // Phase 6: preview + compare state
  previewRevisionIdByTaskId: Record<string, string | null>;
  comparePairByTaskId: Record<string, ComparePair>;
  // From main: tracks the last `updated_at` the user has seen, so the panel
  // can flag unseen-changes after agent writes between visits.
  lastSeenUpdatedAtByTaskId: Record<string, string>;
};

export type WalkthroughsState = {
  /** The current walkthrough per task (null = explicitly none). */
  byTaskId: Record<string, TaskWalkthrough | null>;
  /** The active step index per task (drives the popover position). */
  activeStepByTaskId: Record<string, number>;
  /** The last `updated_at` the user has opened, for the unseen-dot indicator. */
  lastSeenUpdatedAtByTaskId: Record<string, string>;
};

export type QueuedMessageMetadata = Record<string, unknown> & {
  entity_references?: EntityReference[];
  queue_admission_ids?: string[];
  workflow_wait_id?: string;
  workflow_wait_settlement_id?: string;
  workflow_wait_kind?: string;
  workflow_message?: boolean;
  workflow_auto_start?: boolean;
  workflow_step_id?: string;
  workflow_step_name?: string;
  workflow_step_color?: string;
  sender_task_id?: string;
  sender_task_title?: string;
  sender_session_id?: string;
  sender_session_name?: string;
};

export type QueuedMessage = {
  id: string;
  session_id: string;
  task_id: string;
  position?: number;
  content: string;
  model?: string;
  plan_mode: boolean;
  attachments?: Array<{
    type: string;
    data?: string;
    attachment_id?: string;
    mime_type: string;
    name?: string;
    size_bytes?: number;
    delivery_mode?: "prompt" | "path";
    comment_id?: string;
  }>;
  metadata?: QueuedMessageMetadata;
  queued_at: string;
  queued_by?: string;
  /** Server-owned reason recorded when the message entered the queue. */
  admission_reason?: string;
  /** Response-only: the accepted prompt could not retire the observed turn-error badge. */
  turn_error_acknowledgement_failed?: boolean;
};

/** Capacity info kept alongside the entry list. */
export type QueueMeta = {
  count: number;
  max: number;
  /** Backend-owned queue motion policy. Missing server state defaults to on. */
  autoRun: boolean;
  /** Mirrors the server's manual merge setting. */
  mergeEnabled: boolean;
  taskId?: string;
  sessionIncarnationId?: string;
  statusEpoch?: string;
  statusGeneration?: number;
  retiredStatusEpochs?: string[];
  autoMergeAvailable?: boolean;
  autoMergeEnabled?: boolean;
  autoMergeSource?: "global" | "session";
  autoMergeRevision?: number;
};

export type QueueMetaUpdateOptions = {
  establishStatusEpoch?: boolean;
};

export type QueueStatus = {
  entries: QueuedMessage[];
  count: number;
  max: number;
  task_id?: string;
  session_id?: string;
  session_incarnation_id?: string;
  status_epoch?: string;
  status_generation?: number;
  merge_enabled: boolean;
  auto_run?: boolean;
  auto_merge_available?: boolean;
  auto_merge_enabled?: boolean;
  auto_merge_source?: "global" | "session";
  auto_merge_revision?: number;
};
export type QueueOperationToken = {
  sessionIncarnationId: string;
  generation: number;
};

export type QueueState = {
  /** Ordered list of pending entries per session (FIFO; head at index 0). */
  bySessionId: Record<string, QueuedMessage[]>;
  /** Per-session capacity snapshot from the latest server response. */
  metaBySessionId: Record<string, QueueMeta>;
  activeOperationBySessionId: Record<string, QueueOperationToken>;
  nextOperationGeneration: number;
};

export type SessionSliceState = {
  messages: MessagesState;
  messagePrompts: PromptsState;
  turns: TurnsState;
  turnChanges: TurnChangesState;
  taskSessions: TaskSessionsState;
  taskSessionsByTask: TaskSessionsByTaskState;
  pendingActionProjectionsBySessionId: Record<string, PendingActionOrphanProjection>;
  sessionAgentctl: SessionAgentctlState;
  worktrees: WorktreesState;
  sessionWorktreesBySessionId: SessionWorktreesState;
  pendingModel: PendingModelState;
  activeModel: ActiveModelState;
  taskPlans: TaskPlansState;
  walkthroughs: WalkthroughsState;
  queue: QueueState;
};

export type SessionSliceActions = {
  setMessages: (
    sessionId: string,
    messages: Message[],
    meta?: {
      historyInitialized?: boolean;
      hasMore?: boolean;
      oldestCursor?: string | null;
    },
  ) => void;
  addMessage: (message: Message) => void;
  updateMessage: (message: Message) => void;
  updateMessages: (messages: Message[]) => void;
  removeMessage: (sessionId: string, messageId: string) => void;
  /**
   * Idempotent full-snapshot merge: reconciles `messages` against the current
   * stored array, preserving object identity for unchanged messages and the
   * array reference itself when nothing changed (see `reconcileMessages`). Used
   * by periodic refetches so a no-op tick triggers zero re-renders.
   */
  mergeMessages: (
    sessionId: string,
    messages: Message[],
    meta?: {
      historyInitialized?: boolean;
      hasMore?: boolean;
      oldestCursor?: string | null;
    },
  ) => void;
  prependMessages: (
    sessionId: string,
    messages: Message[],
    meta?: {
      historyInitialized?: boolean;
      hasMore?: boolean;
      oldestCursor?: string | null;
    },
  ) => void;
  setMessagesMetadata: (
    sessionId: string,
    meta: {
      historyInitialized?: boolean;
      hasMore?: boolean;
      isLoading?: boolean;
      isLoadingMore?: boolean;
      oldestCursor?: string | null;
    },
  ) => void;
  /** Sets the session's message-loading flag. */
  setMessagesLoading: (sessionId: string, loading: boolean) => void;
  replacePromptMessages: (
    sessionId: string,
    messages: Message[],
    meta?: { hasMore?: boolean; oldestCursor?: string | null },
  ) => void;
  prependPromptMessages: (
    sessionId: string,
    messages: Message[],
    meta?: { hasMore?: boolean; oldestCursor?: string | null },
  ) => void;
  installAuthoritativePromptMessages: (
    sessionId: string,
    messages: Message[],
    meta: { hasMore: boolean; oldestCursor: string | null },
  ) => void;
  setPromptMessagesLoading: (sessionId: string, loading: boolean) => void;
  setPromptMessagesLoadingMore: (sessionId: string, loading: boolean) => void;
  /** Upserts a turn row, rejecting stale updates (see shouldApplyTurnUpdate). */
  addTurn: (turn: Turn) => void;
  /** Claims the one live empty-turn notice for a completed turn identity. */
  claimEmptyTurnNotice: (sessionId: string, turnId: string) => boolean;
  /** Merges a complete REST snapshot and reconciles its marker atomically. */
  mergeTurnsSnapshot: (
    sessionId: string,
    turns: Turn[],
    hydrationEpoch: number,
    options?: { replace?: boolean },
  ) => void;
  /** Merges a bounded message-window turn snapshot without claiming full history. */
  mergeTurnsWindow: (
    sessionId: string,
    turns: Turn[],
    coverage: { message_ids: string[]; active_turn_id: string | null },
    hydrationEpoch: number,
    observationAtRequestStart?: ActiveTurnWindowObservation,
  ) => void;
  completeTurn: (
    sessionId: string,
    turnId: string,
    completedAt: string,
    metadata?: Record<string, unknown> | null,
    /** updated_at from the event payload; guards stale re-deliveries. */
    updatedAt?: string,
  ) => void;
  /** Marks a turn as the session's active turn (or null to clear it). */
  setActiveTurn: (sessionId: string, turnId: string | null) => void;
  /**
   * Establishes (or clears) the active-turn marker after a full REST
   * hydration, applying the same settled-session rule as
   * reconcileActiveTurnForIdleSession and rejecting hydrations that started
   * before an authoritative clear (epoch mismatch).
   */
  reconcileActiveTurnAfterHydration: (sessionId: string, hydrationEpoch: number) => void;
  /** Records that the session's full persisted turn history is in the store. */
  markTurnsLoaded: (sessionId: string) => void;
  mergeTurnChangePage: (
    sessionId: string,
    summaries: TurnChangeSetSummary[],
    page: { offset: number; nextOffset?: number },
  ) => void;
  mergeTurnChangeSummary: (sessionId: string, summary: TurnChangeSetSummary) => void;
  markTurnChangesLoaded: (sessionId: string, nextOffset: number | undefined) => void;
  /**
   * Source adoption is an authoritative idle boundary for the listed
   * sessions. `boundaryTimestamp` MUST be server-issued (the WS envelope
   * timestamp) so the boundary stays on the backend clock — a client-clock
   * fallback would retire legitimate turns when the browser clock runs
   * ahead of the backend. Absent a server timestamp, only the marker clear
   * and epoch bump apply; the server-published adoption event records the
   * boundary on arrival.
   */
  reconcileWorkspaceSourcesAdopted: (sessionIds: string[], boundaryTimestamp?: string) => void;
  setTaskSession: (
    session: TaskSession,
    hydrationEpochAtRequestStart?: TaskSessionHydrationEpoch,
  ) => void;
  /**
   * Narrowly updates only a session's Slack-style read cursor
   * (last_read_message_id) — never the full session object. Used for the
   * mark-read HTTP response, whose full-session snapshot is frozen at
   * write time and can otherwise clobber a newer WS session.state_changed
   * update that arrives while the request is still in flight. No-ops if
   * the session isn't in the store (never creates a bare session record).
   */
  updateSessionReadCursor: (sessionId: string, lastReadMessageId: string) => void;
  setTaskSessionPendingAction: (
    sessionId: string,
    pendingAction: TaskPendingAction | null,
    revision?: TaskPendingActionRevision,
    taskId?: string,
  ) => void;
  setWorkspaceRecoveryProjection: (
    sessionIds: string[],
    projection: WorkspaceRecoveryProjection,
  ) => void;
  removeTaskSession: (taskId: string, sessionId: string, options?: { confirmed?: boolean }) => void;
  setTaskSessionsForTask: (
    taskId: string,
    sessions: TaskSession[],
    hydrationEpochsAtRequestStart: Readonly<Record<string, TaskSessionHydrationEpoch>>,
    fetchedSessionIds?: ReadonlySet<string>,
  ) => void;
  upsertTaskSessionFromEvent: (taskId: string, session: TaskSession) => void;
  setTaskSessionsLoading: (taskId: string, loading: boolean) => void;
  setTaskSessionsError: (taskId: string, error: string | null) => void;
  setSessionAgentctlStatus: (sessionId: string, status: SessionAgentctlStatus) => void;
  setWorktree: (worktree: Worktree) => void;
  setSessionWorktrees: (sessionId: string, worktreeIds: string[]) => void;
  setPendingModel: (sessionId: string, modelId: string) => void;
  clearPendingModel: (sessionId: string) => void;
  setActiveModel: (sessionId: string, modelId: string) => void;
  clearActiveModel: (sessionId: string) => void;
  // Task plan actions
  beginTaskPlanRead: (taskId: string) => symbol;
  finishTaskPlanRead: (
    taskId: string,
    token: symbol,
    plan?: TaskPlan | null,
    markSeen?: boolean,
  ) => boolean;
  setTaskPlan: (taskId: string, plan: TaskPlan | null) => void;
  setTaskPlanLoading: (taskId: string, loading: boolean) => void;
  setTaskPlanSaving: (taskId: string, saving: boolean) => void;
  setTaskPlanComments: (taskId: string, snapshot: TaskPlanCommentSnapshot) => void;
  setTaskPlanCommentsLoading: (taskId: string, loading: boolean) => void;
  setTaskPlanCommentsError: (taskId: string, error?: string) => void;
  setTaskPlanCommentMigrationState: (taskId: string, state: PlanCommentMigrationState) => void;
  clearTaskPlan: (taskId: string) => void;
  markTaskPlanSeen: (taskId: string) => void;
  // Revision actions
  setPlanRevisions: (taskId: string, revisions: TaskPlanRevision[]) => void;
  upsertPlanRevision: (taskId: string, revision: TaskPlanRevision) => void;
  setPlanRevisionsLoading: (taskId: string, loading: boolean) => void;
  cachePlanRevisionContent: (revisionId: string, content: string) => void;
  // Phase 6: preview + compare actions
  setPreviewRevision: (taskId: string, revisionId: string | null) => void;
  toggleComparePair: (taskId: string, revisionId: string) => void;
  clearComparePair: (taskId: string) => void;
  // Walkthrough actions
  setWalkthrough: (taskId: string, walkthrough: TaskWalkthrough | null) => void;
  setWalkthroughActiveStep: (taskId: string, stepIndex: number) => void;
  markWalkthroughSeen: (taskId: string) => void;
  // Queue actions
  setQueueEntries: (
    sessionId: string,
    entries: QueuedMessage[],
    meta: QueueMeta,
    options?: QueueMetaUpdateOptions,
  ) => void;
  removeQueueEntry: (sessionId: string, entryId: string) => void;
  beginQueueOperation: (
    sessionId: string,
    sessionIncarnationId: string,
  ) => QueueOperationToken | null;
  finishQueueOperation: (sessionId: string, token: QueueOperationToken) => void;
  clearQueueStatus: (sessionId: string) => void;
};

export type SessionSlice = SessionSliceState & SessionSliceActions;
