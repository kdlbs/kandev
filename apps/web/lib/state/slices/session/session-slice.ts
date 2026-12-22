import type { SliceCreator } from "@/lib/state/slice-creator";
import { payloadRetentionMarker } from "@/lib/utils/tool-payload-retention";
/* eslint-disable max-lines -- session state intentionally keeps its coordinated actions together. */

import type { Draft } from "immer";
import { original } from "immer";
import { parseStrictRfc3339Timestamp } from "@/lib/utils/strict-timestamp";
import type { Message, TaskSession, WorkspaceRecoveryProjection } from "@/lib/types/http";
import {
  admitTaskSessionRows,
  isConfirmedSessionRemoved,
  recordConfirmedSessionRemoval,
} from "@/lib/state/session-removal";
import type {
  QueueMeta,
  QueueOperationToken,
  SessionAgentctlStatus,
  SessionSlice,
  SessionSliceState,
  TaskSessionHydrationEpoch,
} from "./types";
import { buildTurnActions, isSettledSessionState, parseTurnTimestamp } from "./turn-actions";
import { buildTurnChangeActions } from "./turn-changes-actions";
import {
  buildTaskSessionProjectionActions,
  mergeOrphanPendingActionProjection,
} from "./task-session-projection-actions";
import { reconcileMessages } from "./message-signature";
import { compareMessageTimestamps } from "./message-timestamp";
import { resolveRunningNotices } from "./running-notice-activity";
import {
  buildPromptMessageActions,
  fanOutTranscriptPrompts,
  removePromptMessage,
  observeLivePrompt,
  updatePromptMessage,
} from "./prompt-message-actions";
import { purgeSessionRuntimeState } from "@/lib/state/slices/session-runtime/session-runtime-slice";
import { mergeTaskSession, mergeWorkspaceRecoveryProjection } from "./session-merge";
import { syncEnvironmentMapping, syncPrepareProgress } from "./session-environment-sync";
import type { SessionRuntimeSliceState } from "@/lib/state/slices/session-runtime/types";
import {
  readMcpAttachmentHistory,
  shouldReplaceMcpAttachmentHistory,
} from "@/lib/state/slices/session-runtime/mcp-attachment-reconciliation";
import { getPlanLastSeen, setPlanLastSeen } from "@/lib/local-storage";
import { sessionStateConfirmsAgentctlExecutionReady } from "@/lib/session-state";
import {
  getWalkthroughLastSeen,
  setWalkthroughLastSeen,
} from "@/lib/walkthrough-notification-storage";
import { mergeQueuePolicyMeta } from "./queue-policy-meta";

/** Ensure message metadata exists for a session, initializing with defaults if needed. */
function ensureMessageMeta(
  metaBySession: SessionSliceState["messages"]["metaBySession"],
  sessionId: string,
) {
  if (!metaBySession[sessionId]) {
    metaBySession[sessionId] = {
      isLoading: false,
      isLoadingMore: false,
      historyInitialized: false,
      hasMore: false,
      oldestCursor: null,
    };
  }
}

// A deleted message stays absent when older transcript data arrives later.
function isDeletedMessage(
  state: Draft<SessionSlice>,
  sessionId: string,
  messageId: string,
): boolean {
  return state.messagePrompts.deletedIdsBySession[sessionId]?.[messageId] === true;
}

function filterDeletedMessages(
  state: Draft<SessionSlice>,
  sessionId: string,
  messages: Message[],
): Message[] {
  const deleted = state.messagePrompts.deletedIdsBySession[sessionId];
  return deleted ? messages.filter((message) => !deleted[message.id]) : messages;
}

function applyTranscriptMeta(
  state: Draft<SessionSlice>,
  metaBySession: SessionSliceState["messages"]["metaBySession"],
  sessionId: string,
  meta: Parameters<SessionSlice["setMessages"]>[2],
  messages: readonly Pick<Message, "id">[],
): void {
  if (!meta) return;
  const acceptedMeta =
    meta.oldestCursor && isDeletedMessage(state, sessionId, meta.oldestCursor)
      ? { ...meta, oldestCursor: messages[0]?.id ?? null }
      : meta;
  applyMessageMeta(metaBySession, sessionId, acceptedMeta);
}

/** Apply partial metadata updates to the session's message metadata. */
function applyMessageMeta(
  metaBySession: SessionSliceState["messages"]["metaBySession"],
  sessionId: string,
  meta: {
    historyInitialized?: boolean;
    hasMore?: boolean;
    oldestCursor?: string | null;
    isLoading?: boolean;
    isLoadingMore?: boolean;
  },
) {
  ensureMessageMeta(metaBySession, sessionId);
  if (meta.historyInitialized !== undefined) {
    metaBySession[sessionId].historyInitialized = meta.historyInitialized;
  }
  if (meta.hasMore !== undefined) metaBySession[sessionId].hasMore = meta.hasMore;
  if (meta.isLoading !== undefined) metaBySession[sessionId].isLoading = meta.isLoading;
  if (meta.isLoadingMore !== undefined) metaBySession[sessionId].isLoadingMore = meta.isLoadingMore;
  if (meta.oldestCursor !== undefined) metaBySession[sessionId].oldestCursor = meta.oldestCursor;
}

/**
 * Merge message fields: only overwrite existing fields with non-undefined incoming values.
 * This handles duplicate events from multiple sources.
 */
/** Keep an already acknowledged Git push dismissal across a delayed update without the marker. */
function retainDismissedMetadata(
  target: Record<string, unknown>,
  source: Record<string, unknown>,
): boolean {
  if (source.metadata === undefined) return false;
  const targetMetadata = target.metadata as Record<string, unknown> | undefined;
  const dismissedAt = targetMetadata?.git_operation_error_dismissed_at;
  if (typeof dismissedAt !== "string" || dismissedAt === "") return false;
  const sourceMetadata =
    source.metadata !== null && typeof source.metadata === "object"
      ? (source.metadata as Record<string, unknown>)
      : {};
  target.metadata = {
    ...sourceMetadata,
    git_operation_error_dismissed_at: dismissedAt,
  };
  return true;
}

/** Keep a newer local row when a delayed/duplicate payload carries an older
 *  server timestamp. The backend always bumps updated_at on a mutation, so an
 *  older payload must not reverse a newer outcome such as a promoted
 *  permission prompt or an approved decision. */
function isOlderMessagePayload(
  target: Record<string, unknown>,
  source: Record<string, unknown>,
): boolean {
  if (typeof target.updated_at !== "string" || typeof source.updated_at !== "string") return false;
  return compareMessageTimestamps(target.updated_at, source.updated_at) === 1;
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
function mergeMessageFields(target: Record<string, unknown>, source: Record<string, any>) {
  if (isOlderMessagePayload(target, source)) return;
  const noticeResolved = (target.metadata as Message["metadata"])?.running_notice_resolved === true;
  for (const key of Object.keys(source)) {
    if (
      key === "metadata" &&
      payloadRetentionMarker(target.metadata) &&
      !payloadRetentionMarker(source.metadata)
    )
      continue;
    if (key === "metadata" && retainDismissedMetadata(target, source)) continue;
    if (source[key] !== undefined) {
      target[key] = source[key];
    }
  }
  if (noticeResolved && target.metadata) {
    target.metadata = {
      ...(target.metadata as Message["metadata"]),
      running_notice_resolved: true,
    };
  }
}

function mergeMessageAtIndex(messages: Message[], message: Message): void {
  const index = messages.findIndex((candidate) => candidate.id === message.id);
  if (index === -1) return;
  const merged = { ...messages[index] };
  mergeMessageFields(
    merged as unknown as Record<string, unknown>,
    message as unknown as Record<string, unknown>,
  );
  messages[index] = merged;
}

function isTransientRetryNotice(message: Message): boolean {
  return message.type === "status" && message.metadata?.retrying === true;
}

/** Return a new messages array with the message matching `messageId` removed. */
function removeMessageByID(messages: Message[], messageId: string) {
  return messages.filter((message) => message.id !== messageId);
}

function hydrationEpochChanged(current: number, request: number | undefined): boolean {
  if (request === undefined) return current > 0;
  return current > request;
}

type SessionSnapshotEpochs = {
  current: { activity: number; readCursor: number; workspaceRecovery?: number };
  request?: { activity: number; readCursor: number; workspaceRecovery?: number };
};

/** Normalize and merge a complete session record without erasing a newer live activity event. */
function mergeTaskSessionSnapshot(
  existing: TaskSession | undefined,
  incoming: TaskSession,
  epochs: SessionSnapshotEpochs,
): TaskSession {
  const snapshot = normalizeTaskSessionSnapshot(incoming);
  if (!existing) return snapshot;
  return mergeSessionSnapshotWithLiveEpochs(existing, snapshot, epochs);
}

function normalizeTaskSessionSnapshot(incoming: TaskSession): TaskSession {
  return {
    ...incoming,
    foreground_activity: incoming.foreground_activity ?? null,
    active_subagent_count: incoming.active_subagent_count ?? 0,
    supports_steering: incoming.supports_steering ?? false,
  };
}

function mergeSessionSnapshotWithLiveEpochs(
  existing: TaskSession,
  snapshot: TaskSession,
  epochs: SessionSnapshotEpochs,
): TaskSession {
  const merged = mergeTaskSession(existing, snapshot);
  const activityChangedDuringRequest = hydrationEpochChanged(
    epochs.current.activity,
    epochs.request?.activity,
  );
  const readCursorChangedDuringRequest = hydrationEpochChanged(
    epochs.current.readCursor,
    epochs.request?.readCursor,
  );
  const workspaceRecoveryChangedDuringRequest = hydrationEpochChanged(
    epochs.current.workspaceRecovery ?? 0,
    epochs.request?.workspaceRecovery ?? (epochs.request ? 0 : undefined),
  );
  if (
    !activityChangedDuringRequest &&
    !readCursorChangedDuringRequest &&
    !workspaceRecoveryChangedDuringRequest
  )
    return merged;

  return {
    ...merged,
    ...(activityChangedDuringRequest
      ? {
          foreground_activity: existing.foreground_activity,
          active_subagent_count: existing.active_subagent_count,
          supports_steering: existing.supports_steering,
        }
      : {}),
    ...(readCursorChangedDuringRequest
      ? { last_read_message_id: existing.last_read_message_id }
      : {}),
    ...(workspaceRecoveryChangedDuringRequest
      ? { workspace_recovery: existing.workspace_recovery }
      : {}),
  };
}

function mergeTaskSessionActionSnapshot(
  existing: TaskSession | undefined,
  incoming: TaskSession,
  currentEpoch: TaskSessionHydrationEpoch,
  requestEpoch?: TaskSessionHydrationEpoch,
): TaskSession {
  if (!existing) return incoming;
  if (!requestEpoch) return mergeTaskSession(existing, incoming);
  return mergeTaskSessionSnapshot(existing, incoming, {
    current: currentEpoch,
    request: requestEpoch,
  });
}

function reconcileMcpAttachmentHistory(
  draft: SessionSliceState & SessionRuntimeSliceState,
  session: TaskSession,
): void {
  const incoming = readMcpAttachmentHistory(session.metadata?.mcp_attachment_state);
  if (!incoming) return;
  const existing = draft.sessionMcpStatus.bySessionId[session.id];
  if (!shouldReplaceMcpAttachmentHistory(existing, incoming)) return;
  draft.sessionMcpStatus.bySessionId[session.id] = incoming;
}

function applyCachedWorkspaceRecoveryProjection(
  draft: Pick<SessionSliceState, "taskSessions">,
  session: TaskSession,
): TaskSession {
  const environmentID = session.task_environment_id;
  if (!environmentID) return session;
  const cached = draft.taskSessions.workspaceRecoveryByEnvironment?.[environmentID];
  if (!cached) return session;
  const projection = mergeWorkspaceRecoveryProjection(
    session.workspace_recovery,
    cached,
    environmentID,
  );
  return projection === session.workspace_recovery
    ? session
    : { ...session, workspace_recovery: projection };
}

// Settled states are defined once in turn-actions (SETTLED_SESSION_STATES /
// isSettledSessionState); this file must use the shared predicate so every
// settled-boundary path — hydration seeding, session updates, and the WS
// turn guard — stays on one definition.
/**
 * Retires stale active-turn markers and advances the settled boundary when a
 * session update reports a settled state: any turn started at/before the
 * boundary can never be active again (delayed WS start, stale hydration, or
 * a force-merged snapshot naming it are all rejected).
 */
function reconcileActiveTurnForIdleSession(draft: SessionSliceState, session: TaskSession): void {
  if (!isSettledSessionState(session.state)) return;
  const turns = draft.turns.bySession[session.id] ?? [];
  // Boundary-independent cleanup: drop a marker pointing at a
  // missing/completed turn.
  const activeTurnId = draft.turns.activeBySession[session.id];
  if (activeTurnId) {
    const activeTurn = turns.find((turn) => turn.id === activeTurnId);
    if (!activeTurn || activeTurn.completed_at) {
      draft.turns.activeBySession[session.id] = null;
    }
  }
  // Advance the settled boundary (monotonic). Every turn STARTED at/before
  // it can never be active again — covering missed-start turns and turns
  // unknown to this client, so delayed WS starts and stale hydrations cannot
  // resurrect them. An unparseable session timestamp leaves the boundary as
  // it was (the cleanup above already ran).
  const boundary = parseTurnTimestamp(session.updated_at);
  if (boundary === null) return;
  const currentBoundary = parseTurnTimestamp(draft.turns.settledBoundaryBySession[session.id]);
  const effective =
    currentBoundary === null || boundary > currentBoundary ? boundary : currentBoundary;
  if (effective === boundary) {
    draft.turns.settledBoundaryBySession[session.id] = session.updated_at;
  }
  // Clear the marker if it points at a turn started at/before the boundary.
  const activeId = draft.turns.activeBySession[session.id];
  if (!activeId) return;
  const active = turns.find((turn) => turn.id === activeId);
  if (!active || active.completed_at) return;
  const startedAt = parseTurnTimestamp(active.started_at);
  if (startedAt !== null && startedAt <= effective) {
    draft.turns.activeBySession[session.id] = null;
  }
}

export const defaultSessionState: SessionSliceState = {
  messages: { bySession: {}, metaBySession: {} },
  messagePrompts: {
    bySession: {},
    metaBySession: {},
    generationBySession: {},
    refreshGenerationBySession: {},
    authoritativeBySession: {},
    observedBySession: {},
    deletedIdsBySession: {},
  },
  turns: {
    bySession: {},
    activeBySession: {},
    emptyTurnNoticeTurnIdsBySession: {},
    windowCoverageBySession: {},
    loadedBySession: {},
    reconcileEpochBySession: {},
    settledBoundaryBySession: {},
  },
  turnChanges: { bySession: {}, nextOffsetBySession: {}, loadedBySession: {} },
  taskSessions: {
    items: {},
    authoritativeBySessionId: {},
    activityEpochBySession: {},
    readCursorEpochBySession: {},
    workspaceRecoveryEpochBySession: {},
    workspaceRecoveryByEnvironment: {},
  },
  taskSessionsByTask: {
    itemsByTaskId: {},
    loadingByTaskId: {},
    loadedByTaskId: {},
    errorByTaskId: {},
  },
  pendingActionProjectionsBySessionId: {},
  sessionAgentctl: { itemsBySessionId: {} },
  worktrees: { items: {} },
  sessionWorktreesBySessionId: { itemsBySessionId: {} },
  pendingModel: { bySessionId: {} },
  activeModel: { bySessionId: {} },
  taskPlans: {
    byTaskId: {},
    loadingByTaskId: {},
    loadedByTaskId: {},
    savingByTaskId: {},
    commentsByTaskId: {},
    commentsLoadingByTaskId: {},
    commentsLoadedByTaskId: {},
    commentsErrorByTaskId: {},
    commentsMigrationByTaskId: {},
    revisionsByTaskId: {},
    revisionsLoadingByTaskId: {},
    revisionsLoadedByTaskId: {},
    revisionContentCache: {},
    previewRevisionIdByTaskId: {},
    comparePairByTaskId: {},
    lastSeenUpdatedAtByTaskId: {},
  },
  walkthroughs: {
    byTaskId: {},
    activeStepByTaskId: {},
    lastSeenUpdatedAtByTaskId: {},
  },
  queue: {
    bySessionId: {},
    metaBySessionId: {},
    activeOperationBySessionId: {},
    nextOperationGeneration: 0,
  },
};

type ImmerSet = Parameters<typeof createSessionSlice>[0];
type ImmerGet = () => SessionSlice;

function applyWorkspaceRecoveryProjection(
  draft: Draft<SessionSlice>,
  sessionIds: string[],
  projection: WorkspaceRecoveryProjection,
) {
  const environmentID = projection.environment_id;
  if (!environmentID) return;
  const cache = (draft.taskSessions.workspaceRecoveryByEnvironment ??= {});
  const nextProjection = mergeWorkspaceRecoveryProjection(
    cache[environmentID],
    projection,
    environmentID,
  );
  if (!nextProjection) return;
  cache[environmentID] = nextProjection;

  const targetIDs = new Set(sessionIds);
  for (const [sessionID, existing] of Object.entries(draft.taskSessions.items)) {
    if (existing.task_environment_id && existing.task_environment_id !== environmentID) continue;
    if (!targetIDs.has(sessionID) && existing.task_environment_id !== environmentID) continue;
    applyRecoveryProjectionToSession(draft, sessionID, existing, nextProjection, environmentID);
  }
}

function applyRecoveryProjectionToSession(
  draft: Draft<SessionSlice>,
  sessionID: string,
  existing: TaskSession,
  projection: WorkspaceRecoveryProjection,
  environmentID: string,
) {
  const recovery = mergeWorkspaceRecoveryProjection(
    existing.workspace_recovery,
    projection,
    environmentID,
  );
  const nextSession = {
    ...existing,
    task_environment_id: existing.task_environment_id ?? environmentID,
    workspace_recovery: recovery,
  };
  if (
    recovery !== existing.workspace_recovery ||
    nextSession.task_environment_id !== existing.task_environment_id
  ) {
    const epochs = (draft.taskSessions.workspaceRecoveryEpochBySession ??= {});
    epochs[sessionID] = (epochs[sessionID] ?? 0) + 1;
  }
  draft.taskSessions.items[sessionID] = nextSession;
  const sessionsForTask = draft.taskSessionsByTask.itemsByTaskId[existing.task_id];
  if (sessionsForTask) {
    const index = sessionsForTask.findIndex((session) => session.id === sessionID);
    if (index >= 0) sessionsForTask[index] = nextSession;
  }
  syncEnvironmentMapping(draft, sessionID, nextSession.task_environment_id);
}

function buildSetWorkspaceRecoveryProjection(set: ImmerSet) {
  return (sessionIds: string[], projection: WorkspaceRecoveryProjection) =>
    set((draft) => {
      applyWorkspaceRecoveryProjection(draft, sessionIds, projection);
    });
}

function buildSetMessagesLoading(set: ImmerSet) {
  return (sessionId: string, loading: boolean) =>
    set((draft) => {
      applyMessageMeta(draft.messages.metaBySession, sessionId, { isLoading: loading });
    });
}
function buildSetMessagesMetadata(set: ImmerSet) {
  return (sessionId: string, meta: Parameters<SessionSlice["setMessagesMetadata"]>[1]) =>
    set((draft) => {
      applyMessageMeta(draft.messages.metaBySession, sessionId, meta);
    });
}

function pruneTurnWindowCoverage(
  draft: Draft<SessionSlice>,
  sessionId: string,
  messages: Message[],
): void {
  const coverage = draft.turns.windowCoverageBySession?.[sessionId];
  if (!coverage) return;
  const retainedIds = new Set(messages.map((message) => message.id));
  coverage.messageIds = coverage.messageIds.filter((id) => retainedIds.has(id));
}

/** Builds the transcript update action. */
function buildUpdateMessage(set: ImmerSet) {
  return (message: Parameters<SessionSlice["updateMessage"]>[0]) =>
    set((draft) => {
      if (isDeletedMessage(draft, message.session_id, message.id)) return;
      const messages = draft.messages.bySession[message.session_id];
      if (messages) {
        resolveRunningNotices(messages, message);
        const index = messages.findIndex((entry) => entry.id === message.id);
        if (index !== -1) {
          const merged = { ...messages[index] };
          mergeMessageFields(
            merged as unknown as Record<string, unknown>,
            message as unknown as Record<string, unknown>,
          );
          messages[index] = merged;
        }
      }
      updatePromptMessage(draft, message);
    });
}

/** Builds bulk transcript updates and keeps the prompt cache in sync. */
function buildUpdateMessages(set: ImmerSet) {
  return (messages: Parameters<SessionSlice["updateMessages"]>[0]) =>
    set((draft) => {
      for (const message of messages) {
        if (isDeletedMessage(draft, message.session_id, message.id)) continue;
        let sessionMessages = draft.messages.bySession[message.session_id];
        if (!sessionMessages && isTransientRetryNotice(message)) {
          sessionMessages = draft.messages.bySession[message.session_id] = [];
        }
        if (sessionMessages) {
          resolveRunningNotices(sessionMessages, message);
          const hasMessage = sessionMessages.some((entry) => entry.id === message.id);
          if (hasMessage) mergeMessageAtIndex(sessionMessages, message);
          else if (isTransientRetryNotice(message)) sessionMessages.push(message);
        }
        updatePromptMessage(draft, message);
      }
    });
}

function buildAddMessageAction(set: ImmerSet) {
  return (message: Parameters<SessionSlice["addMessage"]>[0]) =>
    set((draft) => {
      const sessionId = message.session_id;
      if (isDeletedMessage(draft, sessionId, message.id)) return;
      if (!draft.messages.bySession[sessionId]) draft.messages.bySession[sessionId] = [];
      resolveRunningNotices(draft.messages.bySession[sessionId], message);
      const existingIndex = draft.messages.bySession[sessionId].findIndex(
        (entry) => entry.id === message.id,
      );
      if (existingIndex === -1) {
        draft.messages.bySession[sessionId].push(message);
      } else {
        mergeMessageFields(
          draft.messages.bySession[sessionId][existingIndex] as unknown as Record<string, unknown>,
          message as unknown as Record<string, unknown>,
        );
      }
      observeLivePrompt(draft, message);
      fanOutTranscriptPrompts(draft, [message]);
    });
}

function buildMessageActions(set: ImmerSet) {
  return {
    setMessages: (
      sessionId: string,
      messages: Parameters<SessionSlice["setMessages"]>[1],
      meta?: Parameters<SessionSlice["setMessages"]>[2],
    ) =>
      set((draft) => {
        const acceptedMessages = filterDeletedMessages(draft, sessionId, messages);
        draft.messages.bySession[sessionId] = reconcileMessages(
          draft.messages.bySession[sessionId],
          acceptedMessages,
        );
        pruneTurnWindowCoverage(draft, sessionId, draft.messages.bySession[sessionId]);
        ensureMessageMeta(draft.messages.metaBySession, sessionId);
        applyTranscriptMeta(
          draft,
          draft.messages.metaBySession,
          sessionId,
          meta,
          draft.messages.bySession[sessionId],
        );
        fanOutTranscriptPrompts(draft, acceptedMessages);
      }),
    addMessage: buildAddMessageAction(set),
    updateMessage: buildUpdateMessage(set),
    updateMessages: buildUpdateMessages(set),
    removeMessage: (
      sessionId: Parameters<SessionSlice["removeMessage"]>[0],
      messageId: Parameters<SessionSlice["removeMessage"]>[1],
    ) =>
      set((draft) => {
        const messages = draft.messages.bySession[sessionId];
        if (messages) draft.messages.bySession[sessionId] = removeMessageByID(messages, messageId);
        const coverage = draft.turns.windowCoverageBySession?.[sessionId];
        if (coverage) coverage.messageIds = coverage.messageIds.filter((id) => id !== messageId);
        removePromptMessage(draft, sessionId, messageId);
      }),
    mergeMessages: (
      sessionId: string,
      messages: Parameters<SessionSlice["mergeMessages"]>[1],
      meta?: Parameters<SessionSlice["mergeMessages"]>[2],
    ) =>
      set((draft) => {
        const acceptedMessages = filterDeletedMessages(draft, sessionId, messages);
        const prevDraft = draft.messages.bySession[sessionId];
        const prev = (prevDraft ? (original(prevDraft) ?? prevDraft) : undefined) as
          | Message[]
          | undefined;
        const reconciled = reconcileMessages(prev, acceptedMessages);
        // Only replace the array when identity actually changed, so a no-op
        // refetch preserves the array reference and triggers no re-render.
        if (reconciled !== prev) {
          draft.messages.bySession[sessionId] = reconciled;
        }
        pruneTurnWindowCoverage(draft, sessionId, draft.messages.bySession[sessionId] ?? []);
        ensureMessageMeta(draft.messages.metaBySession, sessionId);
        applyTranscriptMeta(
          draft,
          draft.messages.metaBySession,
          sessionId,
          meta,
          draft.messages.bySession[sessionId] ?? [],
        );
        fanOutTranscriptPrompts(draft, acceptedMessages);
      }),
    prependMessages: (
      sessionId: string,
      messages: Parameters<SessionSlice["prependMessages"]>[1],
      meta?: Parameters<SessionSlice["prependMessages"]>[2],
    ) =>
      set((draft) => {
        const acceptedMessages = filterDeletedMessages(draft, sessionId, messages);
        const existing = draft.messages.bySession[sessionId] || [];
        const existingIds = new Set(existing.map((m) => m.id));
        draft.messages.bySession[sessionId] = [
          ...acceptedMessages.filter((m) => !existingIds.has(m.id)),
          ...existing,
        ];
        pruneTurnWindowCoverage(draft, sessionId, draft.messages.bySession[sessionId]);
        ensureMessageMeta(draft.messages.metaBySession, sessionId);
        applyTranscriptMeta(
          draft,
          draft.messages.metaBySession,
          sessionId,
          meta,
          draft.messages.bySession[sessionId],
        );
        fanOutTranscriptPrompts(draft, acceptedMessages);
      }),
    setMessagesMetadata: buildSetMessagesMetadata(set),
    setMessagesLoading: buildSetMessagesLoading(set),
    ...buildPromptMessageActions(set),
  };
}

function reconcilePlanCommentIdentity(
  taskPlans: SessionSlice["taskPlans"],
  taskId: string,
  nextPlanId: string | null,
) {
  const previousPlan = taskPlans.byTaskId[taskId];
  const previousPlanId = previousPlan?.id ?? null;
  if (previousPlan !== undefined && previousPlanId === nextPlanId) return;
  if (previousPlanId !== nextPlanId) {
    const pendingCount = taskPlans.commentsMigrationByTaskId[taskId]?.pendingCount ?? 0;
    taskPlans.commentsMigrationByTaskId[taskId] = { status: "idle", pendingCount, failure: null };
  }
  const snapshot = taskPlans.commentsByTaskId[taskId];
  if (nextPlanId !== null && snapshot?.plan_id === nextPlanId) return;
  delete taskPlans.commentsByTaskId[taskId];
  taskPlans.commentsLoadingByTaskId[taskId] = false;
  taskPlans.commentsLoadedByTaskId[taskId] = nextPlanId === null;
  delete taskPlans.commentsErrorByTaskId[taskId];
}

function buildTaskPlanCommentActions(set: ImmerSet) {
  return {
    setTaskPlanComments: (
      taskId: string,
      snapshot: Parameters<SessionSlice["setTaskPlanComments"]>[1],
    ) =>
      set((draft) => {
        if (snapshot.task_id !== taskId) return;
        const currentPlan = draft.taskPlans.byTaskId[taskId];
        if (currentPlan !== undefined && currentPlan?.id !== snapshot.plan_id) return;
        const current = draft.taskPlans.commentsByTaskId[taskId];
        if (current?.plan_id === snapshot.plan_id && current.revision > snapshot.revision) return;
        draft.taskPlans.commentsByTaskId[taskId] = snapshot;
        draft.taskPlans.commentsLoadingByTaskId[taskId] = false;
        draft.taskPlans.commentsLoadedByTaskId[taskId] = true;
        delete draft.taskPlans.commentsErrorByTaskId[taskId];
      }),
    setTaskPlanCommentsLoading: (taskId: string, loading: boolean) =>
      set((draft) => {
        draft.taskPlans.commentsLoadingByTaskId[taskId] = loading;
      }),
    setTaskPlanCommentsError: (taskId: string, error?: string) =>
      set((draft) => {
        if (error) draft.taskPlans.commentsErrorByTaskId[taskId] = error;
        else delete draft.taskPlans.commentsErrorByTaskId[taskId];
      }),
    setTaskPlanCommentMigrationState: (
      taskId: string,
      state: Parameters<SessionSlice["setTaskPlanCommentMigrationState"]>[1],
    ) =>
      set((draft) => {
        draft.taskPlans.commentsMigrationByTaskId[taskId] = state;
      }),
  };
}

/** Runtime read ownership is local to one session slice, with no retained history. */
function buildTaskPlanReadActions(get: ImmerGet) {
  const pendingReads = new Map<string, symbol>();
  return {
    retire: (taskId: string) => {
      pendingReads.delete(taskId);
    },
    actions: {
      beginTaskPlanRead: (taskId: string) => {
        const token = Symbol();
        pendingReads.set(taskId, token);
        get().setTaskPlanLoading(taskId, true);
        return token;
      },
      finishTaskPlanRead: (
        taskId: string,
        token: symbol,
        plan?: Parameters<SessionSlice["setTaskPlan"]>[1],
        markSeen = true,
      ) => {
        if (pendingReads.get(taskId) !== token) return false;
        pendingReads.delete(taskId);
        if (plan !== undefined) {
          get().setTaskPlan(taskId, plan);
          if (markSeen) get().markTaskPlanSeen(taskId);
        } else {
          get().setTaskPlanLoading(taskId, false);
        }
        return true;
      },
    },
  };
}

/** Create the task-plan store actions (set, loading, saving, clear, seen, revisions, preview, compare) backed by the given Immer setter and getter. */
function buildTaskPlanActions(set: ImmerSet, get: ImmerGet) {
  const reads = buildTaskPlanReadActions(get);
  return {
    ...reads.actions,
    setTaskPlan: (taskId: string, plan: Parameters<SessionSlice["setTaskPlan"]>[1]) => {
      reads.retire(taskId);
      const shouldHydrateLastSeen = get().taskPlans.lastSeenUpdatedAtByTaskId[taskId] === undefined;
      const storedLastSeen = shouldHydrateLastSeen ? getPlanLastSeen(taskId) : null;
      set((draft) => {
        reconcilePlanCommentIdentity(draft.taskPlans, taskId, plan?.id ?? null);
        draft.taskPlans.byTaskId[taskId] = plan;
        draft.taskPlans.loadingByTaskId[taskId] = false;
        draft.taskPlans.loadedByTaskId[taskId] = true;
        if (shouldHydrateLastSeen && storedLastSeen !== null) {
          draft.taskPlans.lastSeenUpdatedAtByTaskId[taskId] = storedLastSeen;
        }
      });
    },
    setTaskPlanLoading: (taskId: string, loading: boolean) =>
      set((draft) => {
        draft.taskPlans.loadingByTaskId[taskId] = loading;
      }),
    setTaskPlanSaving: (taskId: string, saving: boolean) =>
      set((draft) => {
        draft.taskPlans.savingByTaskId[taskId] = saving;
      }),
    ...buildTaskPlanCommentActions(set),
    clearTaskPlan: (taskId: string) => {
      reads.retire(taskId);
      setPlanLastSeen(taskId, null);
      set((draft) => {
        // revisionContentCache is keyed by revisionId, so pick the IDs for this
        // task before deleting the revisions list and drop their cache entries.
        const revs = draft.taskPlans.revisionsByTaskId[taskId];
        if (revs) {
          for (const r of revs) {
            delete draft.taskPlans.revisionContentCache[r.id];
          }
        }
        delete draft.taskPlans.byTaskId[taskId];
        delete draft.taskPlans.loadingByTaskId[taskId];
        delete draft.taskPlans.loadedByTaskId[taskId];
        delete draft.taskPlans.savingByTaskId[taskId];
        delete draft.taskPlans.commentsByTaskId[taskId];
        delete draft.taskPlans.commentsLoadingByTaskId[taskId];
        delete draft.taskPlans.commentsLoadedByTaskId[taskId];
        delete draft.taskPlans.commentsErrorByTaskId[taskId];
        delete draft.taskPlans.commentsMigrationByTaskId[taskId];
        delete draft.taskPlans.revisionsByTaskId[taskId];
        delete draft.taskPlans.revisionsLoadingByTaskId[taskId];
        delete draft.taskPlans.revisionsLoadedByTaskId[taskId];
        delete draft.taskPlans.previewRevisionIdByTaskId[taskId];
        delete draft.taskPlans.comparePairByTaskId[taskId];
        delete draft.taskPlans.lastSeenUpdatedAtByTaskId[taskId];
      });
    },
    markTaskPlanSeen: (taskId: string) => {
      const plan = get().taskPlans.byTaskId[taskId];
      const lastSeen = plan?.updated_at ?? "";
      setPlanLastSeen(taskId, lastSeen);
      set((draft) => {
        draft.taskPlans.lastSeenUpdatedAtByTaskId[taskId] = lastSeen;
      });
    },
    setPlanRevisions: (
      taskId: string,
      revisions: Parameters<SessionSlice["setPlanRevisions"]>[1],
    ) =>
      set((draft) => {
        draft.taskPlans.revisionsByTaskId[taskId] = [...revisions].sort(
          (a, b) => b.revision_number - a.revision_number,
        );
        draft.taskPlans.revisionsLoadedByTaskId[taskId] = true;
        draft.taskPlans.revisionsLoadingByTaskId[taskId] = false;
      }),
    upsertPlanRevision: (
      taskId: string,
      revision: Parameters<SessionSlice["upsertPlanRevision"]>[1],
    ) =>
      set((draft) => {
        const list = draft.taskPlans.revisionsByTaskId[taskId] ?? [];
        const idx = list.findIndex((r) => r.id === revision.id);
        if (idx === -1) {
          list.unshift(revision);
        } else {
          list[idx] = { ...list[idx], ...revision };
          // Coalesced writes update an existing revision's content on the
          // backend, but the WS payload carries metadata only — drop any
          // cached content so the next preview refetches.
          delete draft.taskPlans.revisionContentCache[revision.id];
        }
        list.sort((a, b) => b.revision_number - a.revision_number);
        draft.taskPlans.revisionsByTaskId[taskId] = list;
      }),
    setPlanRevisionsLoading: (taskId: string, loading: boolean) =>
      set((draft) => {
        draft.taskPlans.revisionsLoadingByTaskId[taskId] = loading;
      }),
    cachePlanRevisionContent: (revisionId: string, content: string) =>
      set((draft) => {
        draft.taskPlans.revisionContentCache[revisionId] = content;
      }),
    ...buildPreviewCompareActions(set),
  };
}

/** Create the walkthrough store actions (set, active step, seen) backed by the given Immer setter and getter. */
function buildWalkthroughActions(set: ImmerSet, get: ImmerGet) {
  return {
    setWalkthrough: (
      taskId: string,
      walkthrough: Parameters<SessionSlice["setWalkthrough"]>[1],
    ) => {
      const shouldHydrateLastSeen =
        get().walkthroughs.lastSeenUpdatedAtByTaskId[taskId] === undefined;
      const storedLastSeen = shouldHydrateLastSeen ? getWalkthroughLastSeen(taskId) : null;
      set((draft) => {
        const previous = draft.walkthroughs.byTaskId[taskId];
        draft.walkthroughs.byTaskId[taskId] = walkthrough;
        // Clamp the active step into the new step range (defaults to 0). A
        // replaced/shorter tour must not leave the pointer past the last step.
        const steps = walkthrough?.steps.length ?? 0;
        const isReplacement = previous?.id !== walkthrough?.id;
        const current = isReplacement ? 0 : (draft.walkthroughs.activeStepByTaskId[taskId] ?? 0);
        draft.walkthroughs.activeStepByTaskId[taskId] =
          steps === 0 ? 0 : Math.min(current, steps - 1);
        if (shouldHydrateLastSeen && storedLastSeen !== null) {
          draft.walkthroughs.lastSeenUpdatedAtByTaskId[taskId] = storedLastSeen;
        }
      });
    },
    setWalkthroughActiveStep: (taskId: string, stepIndex: number) =>
      set((draft) => {
        const steps = draft.walkthroughs.byTaskId[taskId]?.steps.length ?? 0;
        const clamped = steps === 0 ? 0 : Math.max(0, Math.min(stepIndex, steps - 1));
        draft.walkthroughs.activeStepByTaskId[taskId] = clamped;
      }),
    markWalkthroughSeen: (taskId: string) => {
      const wt = get().walkthroughs.byTaskId[taskId];
      const lastSeen = wt?.updated_at ?? "";
      setWalkthroughLastSeen(taskId, lastSeen);
      set((draft) => {
        draft.walkthroughs.lastSeenUpdatedAtByTaskId[taskId] = lastSeen;
      });
    },
  };
}

/** Create the plan preview/compare actions (set preview revision, toggle and clear compare pair) backed by the given Immer setter. */
function buildPreviewCompareActions(set: ImmerSet) {
  return {
    setPreviewRevision: (taskId: string, revisionId: string | null) =>
      set((draft) => {
        if (revisionId === null) {
          delete draft.taskPlans.previewRevisionIdByTaskId[taskId];
        } else {
          draft.taskPlans.previewRevisionIdByTaskId[taskId] = revisionId;
        }
      }),
    toggleComparePair: (taskId: string, revisionId: string) =>
      set((draft) => {
        draft.taskPlans.comparePairByTaskId[taskId] = nextPair(
          draft.taskPlans.comparePairByTaskId[taskId] ?? [null, null],
          revisionId,
        );
      }),
    clearComparePair: (taskId: string) =>
      set((draft) => {
        delete draft.taskPlans.comparePairByTaskId[taskId];
      }),
  };
}

/** Compute the next compare-pair after a toggle. Already-selected ids unselect;
 * empty slots fill in order (slot 0 first); a full pair drops slot 0 and shifts
 * slot 1 → 0, putting the new pick in slot 1 (FIFO of length 2). */
function nextPair(
  current: readonly [string | null, string | null],
  revisionId: string,
): [string | null, string | null] {
  if (current[0] === revisionId) return [current[1], null];
  if (current[1] === revisionId) return [current[0], null];
  if (current[0] === null) return [revisionId, current[1]];
  if (current[1] === null) return [current[0], revisionId];
  return [current[1], revisionId];
}

function buildRemoveTaskSessionAction(set: ImmerSet) {
  return (taskId: string, sessionId: string, options?: { confirmed?: boolean }) =>
    set((draft) => {
      if (options?.confirmed) recordConfirmedSessionRemoval(draft.taskSessions, sessionId);
      delete draft.taskSessions.items[sessionId];
      if (draft.taskSessions.authoritativeBySessionId) {
        delete draft.taskSessions.authoritativeBySessionId[sessionId];
      }
      if (draft.taskSessions.activityEpochBySession) {
        delete draft.taskSessions.activityEpochBySession[sessionId];
      }
      if (draft.taskSessions.readCursorEpochBySession) {
        delete draft.taskSessions.readCursorEpochBySession[sessionId];
      }
      if (draft.taskSessions.workspaceRecoveryEpochBySession) {
        delete draft.taskSessions.workspaceRecoveryEpochBySession[sessionId];
      }
      const sessionsByTask = draft.taskSessionsByTask.itemsByTaskId[taskId];
      if (sessionsByTask) {
        draft.taskSessionsByTask.itemsByTaskId[taskId] = sessionsByTask.filter(
          (s) => s.id !== sessionId,
        );
      }
      delete draft.pendingActionProjectionsBySessionId[sessionId];
      delete draft.queue.bySessionId[sessionId];
      delete draft.queue.metaBySessionId[sessionId];
      delete draft.queue.activeOperationBySessionId[sessionId];
      // Drop the conversation history owned by this session.
      delete draft.messages.bySession[sessionId];
      if (draft.messages.timelineBySession) delete draft.messages.timelineBySession[sessionId];
      delete draft.messages.metaBySession[sessionId];
      delete draft.messagePrompts.bySession[sessionId];
      delete draft.messagePrompts.metaBySession[sessionId];
      delete draft.messagePrompts.authoritativeBySession[sessionId];
      delete draft.messagePrompts.observedBySession[sessionId];
      delete draft.messagePrompts.deletedIdsBySession[sessionId];
      const generations = (draft.messagePrompts.generationBySession ??= {});
      generations[sessionId] = (generations[sessionId] ?? 0) + 1;
      delete draft.turns.bySession[sessionId];
      delete draft.turns.activeBySession[sessionId];
      if (draft.turns.emptyTurnNoticeTurnIdsBySession) {
        delete draft.turns.emptyTurnNoticeTurnIdsBySession[sessionId];
      }
      if (draft.turns.windowCoverageBySession) {
        delete draft.turns.windowCoverageBySession[sessionId];
      }
      delete draft.turns.loadedBySession[sessionId];
      delete draft.turns.reconcileEpochBySession[sessionId];
      delete draft.turns.settledBoundaryBySession[sessionId];
      delete draft.turnChanges.bySession[sessionId];
      delete draft.turnChanges.nextOffsetBySession[sessionId];
      delete draft.turnChanges.loadedBySession[sessionId];
      // Cascade into the runtime slice (shell/process/git buffers + per-session
      // maps); this also removes the environmentIdBySessionId mapping.
      purgeSessionRuntimeState(draft as unknown as SessionRuntimeSliceState, sessionId);
    });
}

function resetQueueStateForReincarnation(
  draft: Pick<SessionSliceState, "queue">,
  existing: TaskSession | undefined,
  incoming: Pick<TaskSession, "id" | "queue_incarnation_id">,
): void {
  if (
    !existing ||
    incoming.queue_incarnation_id === undefined ||
    existing.queue_incarnation_id === incoming.queue_incarnation_id
  ) {
    return;
  }
  delete draft.queue.bySessionId[incoming.id];
  delete draft.queue.metaBySessionId[incoming.id];
  delete draft.queue.activeOperationBySessionId[incoming.id];
}

/** -1 when the snapshot is older than the agentctl observation, 1 when newer, 0 when unordered or equal. */
function snapshotOrder(observedAt: string | undefined, snapshotAt: string | undefined): number {
  const previous = parseStrictRfc3339Timestamp(observedAt);
  const snapshot = parseStrictRfc3339Timestamp(snapshotAt);
  if (previous === null || snapshot === null || snapshot === previous) return 0;
  return snapshot > previous ? 1 : -1;
}

/**
 * Promotes agentctl readiness from a session row. A row that attests its own
 * execution and is strictly newer than the agentctl observation replaces that
 * observation's execution; partial state events never attest one.
 */
function promoteAgentctlReadyFromSessionSnapshot(
  draft: Pick<SessionSliceState, "sessionAgentctl">,
  session: Pick<TaskSession, "id" | "state" | "updated_at" | "agent_execution_id">,
  attestsExecution: boolean,
): void {
  const current = draft.sessionAgentctl.itemsBySessionId[session.id];
  const order = snapshotOrder(current?.updatedAt, session.updated_at);
  if (order < 0) return;
  const observedExecutionId = attestsExecution && order > 0 ? undefined : current?.agentExecutionId;
  if (
    !sessionStateConfirmsAgentctlExecutionReady(
      session.state,
      session.agent_execution_id,
      observedExecutionId,
    )
  ) {
    return;
  }
  if (
    current?.status === "ready" &&
    (!session.agent_execution_id || current.agentExecutionId === session.agent_execution_id)
  ) {
    return;
  }
  draft.sessionAgentctl.itemsBySessionId[session.id] = {
    status: "ready",
    agentExecutionId: session.agent_execution_id ?? current?.agentExecutionId,
    updatedAt: session.updated_at,
  };
}

/** Build actions that reconcile complete session snapshots with partial live events. */
function buildTaskSessionReconciliationActions(set: ImmerSet) {
  return {
    setTaskSessionsForTask: (
      taskId: string,
      sessions: Parameters<SessionSlice["setTaskSessionsForTask"]>[1],
      hydrationEpochsAtRequestStart: Parameters<SessionSlice["setTaskSessionsForTask"]>[2],
      fetchedSessionIds: Parameters<SessionSlice["setTaskSessionsForTask"]>[3],
    ) =>
      set((draft) => {
        const authoritative = (draft.taskSessions.authoritativeBySessionId ??= {});
        const admitted = admitTaskSessionRows(
          draft.taskSessions,
          draft.taskSessionsByTask.itemsByTaskId[taskId] ?? [],
          sessions,
        );
        const merged = admitted.map((session) => {
          const existing = draft.taskSessions.items[session.id];
          // Only rows from the fetched snapshot are authoritative; appended or reconciled live rows stay unresolved.
          if (fetchedSessionIds?.has(session.id)) {
            authoritative[session.id] = true;
          }
          const requestEpoch = hydrationEpochsAtRequestStart[session.id];
          resetQueueStateForReincarnation(draft, existing, session);
          const snapshot = mergeTaskSessionSnapshot(existing, session, {
            current: {
              activity: draft.taskSessions.activityEpochBySession?.[session.id] ?? 0,
              readCursor: draft.taskSessions.readCursorEpochBySession?.[session.id] ?? 0,
              workspaceRecovery:
                draft.taskSessions.workspaceRecoveryEpochBySession?.[session.id] ?? 0,
            },
            request: requestEpoch,
          });
          if (snapshot.last_read_message_id !== existing?.last_read_message_id) {
            const epochs = (draft.taskSessions.readCursorEpochBySession ??= {});
            epochs[session.id] = (epochs[session.id] ?? 0) + 1;
          }
          const withRecovery = applyCachedWorkspaceRecoveryProjection(draft, snapshot);
          return mergeOrphanPendingActionProjection(
            draft.pendingActionProjectionsBySessionId,
            withRecovery,
          );
        });
        draft.taskSessionsByTask.itemsByTaskId[taskId] = merged;
        draft.taskSessionsByTask.loadingByTaskId[taskId] = false;
        draft.taskSessionsByTask.loadedByTaskId[taskId] = true;
        (draft.taskSessionsByTask.errorByTaskId ??= {})[taskId] = null;
        for (const session of merged) {
          draft.taskSessions.items[session.id] = session;
          promoteAgentctlReadyFromSessionSnapshot(draft, session, true);
          syncEnvironmentMapping(draft, session.id, session.task_environment_id);
          syncPrepareProgress(draft, session);
          reconcileMcpAttachmentHistory(
            draft as unknown as SessionSliceState & SessionRuntimeSliceState,
            session,
          );
          reconcileActiveTurnForIdleSession(draft, session);
        }
      }),
    upsertTaskSessionFromEvent: (
      taskId: string,
      session: Parameters<SessionSlice["upsertTaskSessionFromEvent"]>[1],
    ) =>
      set((draft) => {
        if (isConfirmedSessionRemoved(draft.taskSessions, session.id)) return;
        if (Object.prototype.hasOwnProperty.call(session, "foreground_activity")) {
          const epochs = (draft.taskSessions.activityEpochBySession ??= {});
          epochs[session.id] = (epochs[session.id] ?? 0) + 1;
        }
        const existing = draft.taskSessions.items[session.id];
        resetQueueStateForReincarnation(draft, existing, session);
        if (!existing && draft.taskSessionsByTask.loadedByTaskId[taskId]) {
          // State events intentionally carry partial session rows. When one
          // introduces a new session, let useTaskSessions hydrate fields such
          // as repository_id instead of treating the old list as authoritative.
          draft.taskSessionsByTask.loadedByTaskId[taskId] = false;
        }
        const mergedWithCache = applyCachedWorkspaceRecoveryProjection(
          draft,
          existing ? mergeTaskSession(existing, session) : session,
        );
        const merged = mergeOrphanPendingActionProjection(
          draft.pendingActionProjectionsBySessionId,
          mergedWithCache,
        );
        if (merged.last_read_message_id !== existing?.last_read_message_id) {
          const epochs = (draft.taskSessions.readCursorEpochBySession ??= {});
          epochs[session.id] = (epochs[session.id] ?? 0) + 1;
        }
        draft.taskSessions.items[session.id] = merged;
        promoteAgentctlReadyFromSessionSnapshot(draft, merged, Boolean(session.agent_execution_id));
        const list = draft.taskSessionsByTask.itemsByTaskId[taskId];
        if (list) {
          const idx = list.findIndex((s) => s.id === session.id);
          if (idx >= 0) list[idx] = merged;
          else list.push(merged);
        } else {
          draft.taskSessionsByTask.itemsByTaskId[taskId] = [merged];
        }
        syncEnvironmentMapping(draft, session.id, merged.task_environment_id);
        reconcileActiveTurnForIdleSession(draft, merged);
      }),
    setWorkspaceRecoveryProjection: buildSetWorkspaceRecoveryProjection(set),
  };
}

/** Create the basic task-session set, read-cursor, removal, and loading actions. */
function buildTaskSessionActions(set: ImmerSet) {
  return {
    setTaskSession: (
      session: Parameters<SessionSlice["setTaskSession"]>[0],
      hydrationEpochAtRequestStart?: TaskSessionHydrationEpoch,
    ) =>
      set((draft) => {
        if (isConfirmedSessionRemoved(draft.taskSessions, session.id)) return;
        const existingSession = draft.taskSessions.items[session.id];
        resetQueueStateForReincarnation(draft, existingSession, session);
        const mergedSnapshot = mergeTaskSessionActionSnapshot(
          existingSession,
          session,
          {
            activity: draft.taskSessions.activityEpochBySession?.[session.id] ?? 0,
            readCursor: draft.taskSessions.readCursorEpochBySession?.[session.id] ?? 0,
            workspaceRecovery:
              draft.taskSessions.workspaceRecoveryEpochBySession?.[session.id] ?? 0,
          },
          hydrationEpochAtRequestStart,
        );
        const mergedSession = mergeOrphanPendingActionProjection(
          draft.pendingActionProjectionsBySessionId,
          applyCachedWorkspaceRecoveryProjection(draft, mergedSnapshot),
        );
        if (mergedSession.last_read_message_id !== existingSession?.last_read_message_id) {
          const epochs = (draft.taskSessions.readCursorEpochBySession ??= {});
          epochs[session.id] = (epochs[session.id] ?? 0) + 1;
        }
        draft.taskSessions.items[session.id] = mergedSession;
        promoteAgentctlReadyFromSessionSnapshot(draft, mergedSession, true);
        const sessionsByTask = draft.taskSessionsByTask.itemsByTaskId[session.task_id];
        if (sessionsByTask) {
          const sessionIndex = sessionsByTask.findIndex((s) => s.id === session.id);
          if (sessionIndex >= 0) sessionsByTask[sessionIndex] = mergedSession;
        }
        syncEnvironmentMapping(draft, session.id, mergedSession.task_environment_id);
        reconcileActiveTurnForIdleSession(draft, mergedSession);
      }),
    /** Narrowly updates only the session's read cursor (last_read_message_id). */
    updateSessionReadCursor: (sessionId: string, lastReadMessageId: string) =>
      set((draft) => {
        const session = draft.taskSessions.items[sessionId];
        if (!session) return;
        if (session.last_read_message_id !== lastReadMessageId) {
          const epochs = (draft.taskSessions.readCursorEpochBySession ??= {});
          epochs[sessionId] = (epochs[sessionId] ?? 0) + 1;
        }
        session.last_read_message_id = lastReadMessageId;
        const sessionsByTask = draft.taskSessionsByTask.itemsByTaskId[session.task_id];
        if (sessionsByTask) {
          const match = sessionsByTask.find((s) => s.id === sessionId);
          if (match) match.last_read_message_id = lastReadMessageId;
        }
      }),
    /** Removes a session and all its per-session state. */
    removeTaskSession: buildRemoveTaskSessionAction(set),
    setTaskSessionsLoading: (taskId: string, loading: boolean) =>
      set((draft) => {
        draft.taskSessionsByTask.loadingByTaskId[taskId] = loading;
      }),
    setTaskSessionsError: (taskId: string, error: string | null) =>
      set((draft) => {
        (draft.taskSessionsByTask.errorByTaskId ??= {})[taskId] = error;
      }),
  };
}

type QueueMetaInput = Parameters<SessionSlice["setQueueEntries"]>[2];

function queueMetaIdentityMatches(currentIncarnationId: string | undefined, meta: QueueMetaInput) {
  return !meta.sessionIncarnationId || currentIncarnationId === meta.sessionIncarnationId;
}

function canCarryPreviousQueueMeta(
  previous: QueueMeta | undefined,
  currentIncarnationId: string | undefined,
  meta: QueueMetaInput,
) {
  return (
    previous !== undefined &&
    previous.sessionIncarnationId === currentIncarnationId &&
    (!meta.sessionIncarnationId || meta.sessionIncarnationId === previous.sessionIncarnationId)
  );
}

function isStaleQueueSnapshot(
  previous: QueueMeta | undefined,
  meta: QueueMetaInput,
  establishStatusEpoch: boolean,
) {
  if (
    meta.statusEpoch !== undefined &&
    previous?.statusEpoch !== undefined &&
    meta.statusEpoch !== previous.statusEpoch
  ) {
    return !establishStatusEpoch;
  }
  return (
    meta.statusEpoch !== undefined &&
    meta.statusEpoch === previous?.statusEpoch &&
    meta.statusGeneration !== undefined &&
    previous.statusGeneration !== undefined &&
    meta.statusGeneration <= previous.statusGeneration
  );
}

function resolveQueueMeta(
  currentIncarnationId: string | undefined,
  previous: QueueMeta | undefined,
  meta: QueueMetaInput,
  establishStatusEpoch: boolean,
): QueueMetaInput | null {
  if (!queueMetaIdentityMatches(currentIncarnationId, meta)) return null;
  const nextMeta = { ...meta };
  if (canCarryPreviousQueueMeta(previous, currentIncarnationId, meta)) {
    Object.assign(nextMeta, previous, meta);
  }
  if (isStaleQueueSnapshot(previous, meta, establishStatusEpoch)) return null;
  Object.assign(
    nextMeta,
    mergeQueuePolicyMeta(previous, {
      ...meta,
      sessionIncarnationId: nextMeta.sessionIncarnationId,
    }),
  );
  return nextMeta;
}

function buildQueueActions(set: ImmerSet) {
  return {
    setQueueEntries: (
      sessionId: Parameters<SessionSlice["setQueueEntries"]>[0],
      entries: Parameters<SessionSlice["setQueueEntries"]>[1],
      meta: QueueMetaInput,
      options?: Parameters<SessionSlice["setQueueEntries"]>[3],
    ) =>
      set((draft) => {
        const nextMeta = resolveQueueMeta(
          draft.taskSessions.items[sessionId]?.queue_incarnation_id,
          draft.queue.metaBySessionId[sessionId],
          meta,
          options?.establishStatusEpoch === true,
        );
        if (!nextMeta) return;
        draft.queue.bySessionId[sessionId] = entries;
        draft.queue.metaBySessionId[sessionId] = nextMeta;
      }),
    removeQueueEntry: (sessionId: string, entryId: string) =>
      set((draft) => {
        const list = draft.queue.bySessionId[sessionId];
        if (!list) return;
        draft.queue.bySessionId[sessionId] = list.filter((entry) => entry.id !== entryId);
        const meta = draft.queue.metaBySessionId[sessionId];
        if (meta) meta.count = draft.queue.bySessionId[sessionId].length;
      }),
    beginQueueOperation: (sessionId: string, sessionIncarnationId: string) => {
      let token: QueueOperationToken | null = null;
      set((draft) => {
        const session = draft.taskSessions.items[sessionId];
        if (
          session?.queue_incarnation_id !== sessionIncarnationId ||
          draft.queue.activeOperationBySessionId[sessionId]
        ) {
          return;
        }
        token = {
          sessionIncarnationId,
          generation: ++draft.queue.nextOperationGeneration,
        };
        draft.queue.activeOperationBySessionId[sessionId] = token;
      });
      return token;
    },
    finishQueueOperation: (sessionId: string, token: QueueOperationToken) =>
      set((draft) => {
        const current = draft.queue.activeOperationBySessionId[sessionId];
        const session = draft.taskSessions.items[sessionId];
        if (
          current?.generation === token.generation &&
          current.sessionIncarnationId === token.sessionIncarnationId &&
          session?.queue_incarnation_id === token.sessionIncarnationId
        ) {
          delete draft.queue.activeOperationBySessionId[sessionId];
        }
      }),
    clearQueueStatus: (sessionId: string) =>
      set((draft) => {
        delete draft.queue.bySessionId[sessionId];
        delete draft.queue.metaBySessionId[sessionId];
        delete draft.queue.activeOperationBySessionId[sessionId];
      }),
  };
}

/** Create the session slice, combining the default state with all session action builders wired to the store's Immer set/get. */
export const createSessionSlice: SliceCreator<SessionSlice> = (set, get) => ({
  ...defaultSessionState,
  ...buildMessageActions(set),
  ...buildTurnActions(set),
  ...buildTurnChangeActions(set),
  ...buildTaskSessionActions(set),
  ...buildTaskSessionReconciliationActions(set),
  ...buildTaskSessionProjectionActions(set),
  setSessionAgentctlStatus: (sessionId, status) =>
    set((draft) => {
      const session = draft.taskSessions.items[sessionId];
      const sameLiveExecution =
        status.status === "starting" &&
        sessionStateConfirmsAgentctlExecutionReady(
          session?.state,
          session?.agent_execution_id,
          status.agentExecutionId,
        );
      const nextStatus: SessionAgentctlStatus = sameLiveExecution
        ? { ...status, status: "ready", startingExecutionId: status.agentExecutionId }
        : status;
      const previous = draft.sessionAgentctl.itemsBySessionId[sessionId];
      // Recovery may confirm the same status without execution or timestamp
      // metadata. Keep the observation used to reject delayed snapshots.
      draft.sessionAgentctl.itemsBySessionId[sessionId] =
        previous?.status === nextStatus.status ? { ...previous, ...nextStatus } : nextStatus;
    }),
  setWorktree: (worktree) =>
    set((draft) => {
      draft.worktrees.items[worktree.id] = worktree;
    }),
  setSessionWorktrees: (sessionId, worktreeIds) =>
    set((draft) => {
      draft.sessionWorktreesBySessionId.itemsBySessionId[sessionId] = worktreeIds;
    }),
  setPendingModel: (sessionId, modelId) =>
    set((draft) => {
      draft.pendingModel.bySessionId[sessionId] = modelId;
    }),
  clearPendingModel: (sessionId) =>
    set((draft) => {
      delete draft.pendingModel.bySessionId[sessionId];
    }),
  setActiveModel: (sessionId, modelId) =>
    set((draft) => {
      draft.activeModel.bySessionId[sessionId] = modelId;
    }),
  clearActiveModel: (sessionId) =>
    set((draft) => {
      delete draft.activeModel.bySessionId[sessionId];
    }),
  ...buildTaskPlanActions(set, get),
  ...buildWalkthroughActions(set, get),
  ...buildQueueActions(set),
});
