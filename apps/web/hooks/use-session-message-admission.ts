"use client";

import { useCallback, useEffect, useSyncExternalStore } from "react";
import { useAppStoreApi } from "@/components/state-provider";
import { MessageSendError, type MessageSendErrorCode } from "@/lib/chat/message-send-error";
import { fetchTaskSession, listTaskSessionMessages } from "@/lib/api/domains/session-api";
import { isStaleSessionStateEvent } from "@/lib/session-state";
import { captureTaskSessionHydrationEpoch } from "@/lib/state/slices/session/hydration-epochs";
import type { TaskSessionHydrationEpoch } from "@/lib/state/slices/session/types";
import type { TaskSession } from "@/lib/types/http";
import { generateUUID } from "@/lib/utils";
import type { useMessageHandler } from "./use-message-handler";
import type { MessageAdmissionOutcome } from "./use-message-handler";

type SessionMessageHandler = ReturnType<typeof useMessageHandler>["handleSendMessageWithOutcome"];
type SessionMessagePayload = Parameters<SessionMessageHandler>[0];

export type SessionMessageAdmissionState<TContext = unknown> =
  | { status: "idle"; context: null }
  | { status: "sending"; context: TContext | null }
  | { status: MessageAdmissionOutcome; context: TContext | null }
  | { status: "error"; error: unknown; context: TContext | null };

export type SessionMessageAdmissionResult = {
  outcome: MessageAdmissionOutcome;
  clientMessageId: string;
};

type SessionMessageAdmissionRecord = {
  clientMessageId: string;
  state: SessionMessageAdmissionState;
  inFlight: Promise<SessionMessageAdmissionResult> | null;
  targetSessionId: string | null;
  accepted: SessionMessageAdmissionResult | null;
  acceptedActionId: string | null;
  acceptedAction: ((result: SessionMessageAdmissionResult) => Promise<void> | void) | null;
  acceptedActionCompleted: boolean;
  acceptedActivity: string | null;
};

type SendSessionMessageOptions<TContext> = {
  message: string;
  attachments?: SessionMessagePayload["attachments"];
  context?: TContext | null;
  restartAfterAccepted?: boolean;
  afterAcceptedId?: string;
  afterAccepted?: (result: SessionMessageAdmissionResult) => Promise<void> | void;
};

type UseSessionMessageAdmissionOptions = {
  key: string | null;
  taskId: string | null;
  sessionId: string | null;
  handler: SessionMessageHandler;
  unavailableMessage: string;
  failureMessage: string;
  failureCode?: MessageSendErrorCode;
  messageIdPrefix?: string;
  /** Refuse to send unless the session is the task's primary session now. */
  requirePrimary?: boolean;
  /** An accepted message stops counting as sent once this marker changes. */
  activity?: string | null;
};

const IDLE_SESSION_MESSAGE_STATE: SessionMessageAdmissionState<never> = {
  status: "idle",
  context: null,
};
const admissionRecords = new Map<string, SessionMessageAdmissionRecord>();
const admissionListeners = new Map<string, Set<() => void>>();

function clientMessageId(prefix: string): string {
  return `${prefix}${generateUUID()}`;
}

function recordForKey(key: string, prefix: string): SessionMessageAdmissionRecord {
  const existing = admissionRecords.get(key);
  if (existing) return existing;
  const record: SessionMessageAdmissionRecord = {
    clientMessageId: clientMessageId(prefix),
    state: IDLE_SESSION_MESSAGE_STATE,
    inFlight: null,
    targetSessionId: null,
    accepted: null,
    acceptedActionId: null,
    acceptedAction: null,
    acceptedActionCompleted: false,
    acceptedActivity: null,
  };
  admissionRecords.set(key, record);
  return record;
}

function stateForKey(key: string | null): SessionMessageAdmissionState {
  return key
    ? (admissionRecords.get(key)?.state ?? IDLE_SESSION_MESSAGE_STATE)
    : IDLE_SESSION_MESSAGE_STATE;
}

function subscribeToKey(key: string | null, listener: () => void) {
  if (!key) return () => {};
  const listeners = admissionListeners.get(key) ?? new Set<() => void>();
  listeners.add(listener);
  admissionListeners.set(key, listeners);
  return () => {
    listeners.delete(listener);
    if (listeners.size === 0) admissionListeners.delete(key);
  };
}

function updateState(key: string, state: SessionMessageAdmissionState) {
  const record = admissionRecords.get(key);
  if (!record) return;
  record.state = state;
  for (const listener of admissionListeners.get(key) ?? []) listener();
}

function trackDelivery<T>(record: SessionMessageAdmissionRecord, delivery: Promise<T>): Promise<T> {
  record.inFlight = delivery as Promise<SessionMessageAdmissionResult>;
  void delivery.then(
    () => {
      if (record.inFlight === delivery) record.inFlight = null;
    },
    () => {
      if (record.inFlight === delivery) record.inFlight = null;
    },
  );
  return delivery;
}

async function retryAcceptedAction(
  record: SessionMessageAdmissionRecord,
  key: string,
  context: unknown,
): Promise<SessionMessageAdmissionResult> {
  const accepted = record.accepted!;
  try {
    if (record.acceptedAction) {
      await record.acceptedAction(accepted);
      record.acceptedActionCompleted = true;
    }
    updateState(key, { status: accepted.outcome, context });
    return accepted;
  } catch (error) {
    updateState(key, { status: "error", error, context });
    throw error;
  }
}

function resetRecord(key: string | null, prefix: string) {
  if (!key) return;
  const record = admissionRecords.get(key);
  if (!record || record.inFlight) return;
  record.clientMessageId = clientMessageId(prefix);
  record.state = IDLE_SESSION_MESSAGE_STATE;
  record.targetSessionId = null;
  record.accepted = null;
  record.acceptedActionId = null;
  record.acceptedAction = null;
  record.acceptedActionCompleted = false;
  record.acceptedActivity = null;
  for (const listener of admissionListeners.get(key) ?? []) listener();
}

/** Keeps unconfirmed records, whose message id must survive for a retry. */
function expireAcceptedRecord(key: string | null, prefix: string, activity: string | null) {
  const record = key ? admissionRecords.get(key) : undefined;
  if (!record?.accepted || record.acceptedActivity === activity) return;
  resetRecord(key, prefix);
}

type StoreApi = ReturnType<typeof useAppStoreApi>;

function storeFetchedSession(
  storeApi: StoreApi,
  session: TaskSession,
  hydrationEpoch: TaskSessionHydrationEpoch,
) {
  const state = storeApi.getState();
  const current = state.taskSessions.items[session.id];
  if (!isStaleSessionStateEvent(current, session.updated_at)) {
    state.setTaskSession(session, hydrationEpoch);
  }
}

function storeFetchedHistory(
  storeApi: StoreApi,
  sessionId: string,
  response: Awaited<ReturnType<typeof listTaskSessionMessages>>,
) {
  const messages = response.messages ?? [];
  storeApi.getState().mergeMessages(sessionId, messages, {
    historyInitialized: true,
    hasMore: response.has_more ?? false,
    oldestCursor: messages[0]?.id ?? null,
  });
}

async function hydrateSourceSession({
  storeApi,
  taskId,
  sessionId,
  unavailableMessage,
  requirePrimary,
}: {
  storeApi: StoreApi;
  taskId: string;
  sessionId: string;
  unavailableMessage: string;
  requirePrimary: boolean;
}) {
  const state = storeApi.getState();
  const cachedSession = state.taskSessions.items[sessionId];
  if (cachedSession && cachedSession.task_id !== taskId) {
    throw new MessageSendError("session-unavailable", unavailableMessage);
  }
  const needsMessages = state.messages.metaBySession?.[sessionId]?.historyInitialized !== true;
  const hydrationEpochAtRequestStart = captureTaskSessionHydrationEpoch(state, sessionId);
  const [sessionResponse, messagesResponse] = await Promise.all([
    fetchTaskSession(sessionId, { cache: "no-store" }),
    needsMessages
      ? listTaskSessionMessages(sessionId, { limit: 100, sort: "asc" }, { cache: "no-store" })
      : null,
  ]);
  const session = sessionResponse?.session;
  if (session) {
    if (session.task_id !== taskId) {
      throw new MessageSendError("session-unavailable", unavailableMessage);
    }
    storeFetchedSession(storeApi, session, hydrationEpochAtRequestStart);
  }
  if (requirePrimary && !session?.is_primary) {
    throw new MessageSendError("primary-session-changed", unavailableMessage);
  }
  if (messagesResponse) storeFetchedHistory(storeApi, sessionId, messagesResponse);
}

type SessionMessageAdmissionDeps = {
  key: string | null;
  taskId: string | null;
  sessionId: string | null;
  handler: SessionMessageHandler;
  storeApi: StoreApi;
  unavailableMessage: string;
  failureMessage: string;
  failureCode: MessageSendErrorCode;
  messageIdPrefix: string;
  requirePrimary: boolean;
  activity: string | null;
};

function registerAcceptedAction<TContext>(
  record: SessionMessageAdmissionRecord,
  options: SendSessionMessageOptions<TContext>,
) {
  if (!options.afterAccepted) return;
  const actionId = options.afterAcceptedId ?? "default";
  if (record.acceptedActionId !== actionId) {
    record.acceptedActionId = actionId;
    record.acceptedAction = options.afterAccepted;
    record.acceptedActionCompleted = false;
    return;
  }
  record.acceptedAction = options.afterAccepted;
}

function restartCompletedAdmission<TContext>(
  record: SessionMessageAdmissionRecord,
  options: SendSessionMessageOptions<TContext>,
  prefix: string,
) {
  if (!record.accepted || !options.restartAfterAccepted || !record.acceptedActionCompleted) return;
  record.clientMessageId = clientMessageId(prefix);
  record.accepted = null;
  record.acceptedActionId = null;
  record.acceptedAction = null;
  record.acceptedActionCompleted = false;
}

function joinAdmissionDelivery<TContext>(
  record: SessionMessageAdmissionRecord,
  key: string,
  options: SendSessionMessageOptions<TContext>,
  context: TContext | null,
): Promise<SessionMessageAdmissionResult> {
  if (!options.afterAccepted) return record.inFlight!;
  registerAcceptedAction(record, options);
  const delivery = record.inFlight!.then((accepted) =>
    record.acceptedActionCompleted ? accepted : retryAcceptedAction(record, key, context),
  );
  return trackDelivery(record, delivery);
}

async function deliverSessionMessage<TContext>({
  record,
  key,
  taskId,
  sessionId,
  options,
  context,
  deps,
}: {
  record: SessionMessageAdmissionRecord;
  key: string;
  taskId: string;
  sessionId: string;
  options: SendSessionMessageOptions<TContext>;
  context: TContext | null;
  deps: SessionMessageAdmissionDeps;
}): Promise<SessionMessageAdmissionResult> {
  try {
    await hydrateSourceSession({
      storeApi: deps.storeApi,
      taskId,
      sessionId,
      unavailableMessage: deps.unavailableMessage,
      requirePrimary: deps.requirePrimary,
    });
    const outcome = await deps.handler({
      message: options.message,
      clientMessageId: record.clientMessageId,
      attachments: options.attachments,
    });
    if (outcome === false || outcome === undefined) {
      throw new MessageSendError(deps.failureCode, deps.failureMessage);
    }
    const accepted = { outcome, clientMessageId: record.clientMessageId };
    record.accepted = accepted;
    record.acceptedActivity = deps.activity;
    if (record.acceptedAction) await record.acceptedAction(accepted);
    record.acceptedActionCompleted = true;
    updateState(key, { status: outcome, context });
    return accepted;
  } catch (error) {
    updateState(key, { status: "error", error, context });
    throw error;
  }
}

async function sendSessionMessage<TContext>(
  options: SendSessionMessageOptions<TContext>,
  deps: SessionMessageAdmissionDeps,
): Promise<SessionMessageAdmissionResult> {
  const { key, taskId, sessionId, messageIdPrefix } = deps;
  if (!key || !taskId || !sessionId) {
    throw new MessageSendError("session-unavailable", deps.unavailableMessage);
  }
  const record = recordForKey(key, messageIdPrefix);
  if (record.targetSessionId && record.targetSessionId !== sessionId) {
    throw new MessageSendError("primary-session-changed", deps.unavailableMessage);
  }
  const context = options.context ?? null;
  if (record.inFlight) return joinAdmissionDelivery(record, key, options, context);

  restartCompletedAdmission(record, options, messageIdPrefix);
  registerAcceptedAction(record, options);
  record.targetSessionId = sessionId;
  if (record.accepted) {
    if (record.acceptedActionCompleted) return record.accepted;
    updateState(key, { status: "sending", context });
    return trackDelivery(record, retryAcceptedAction(record, key, context));
  }

  updateState(key, { status: "sending", context });
  return trackDelivery(
    record,
    deliverSessionMessage({ record, key, taskId, sessionId, options, context, deps }),
  );
}

export function useSessionMessageAdmission<TContext = unknown>({
  key,
  taskId,
  sessionId,
  handler,
  unavailableMessage,
  failureMessage,
  failureCode = "session-message-admission-failed",
  messageIdPrefix = "",
  requirePrimary = false,
  activity = null,
}: UseSessionMessageAdmissionOptions) {
  const storeApi = useAppStoreApi();
  const subscribe = useCallback((listener: () => void) => subscribeToKey(key, listener), [key]);
  const getSnapshot = useCallback(() => stateForKey(key), [key]);
  const state = useSyncExternalStore(
    subscribe,
    getSnapshot,
    getSnapshot,
  ) as SessionMessageAdmissionState<TContext>;

  useEffect(
    () => expireAcceptedRecord(key, messageIdPrefix, activity),
    [activity, key, messageIdPrefix, state],
  );

  const send = useCallback(
    (options: SendSessionMessageOptions<TContext>) =>
      sendSessionMessage(options, {
        key,
        taskId,
        sessionId,
        handler,
        storeApi,
        unavailableMessage,
        failureMessage,
        failureCode,
        messageIdPrefix,
        requirePrimary,
        activity,
      }),
    [
      activity,
      failureCode,
      failureMessage,
      handler,
      key,
      messageIdPrefix,
      requirePrimary,
      sessionId,
      storeApi,
      taskId,
      unavailableMessage,
    ],
  );

  const reset = useCallback(() => resetRecord(key, messageIdPrefix), [key, messageIdPrefix]);

  return { state, send, reset };
}
