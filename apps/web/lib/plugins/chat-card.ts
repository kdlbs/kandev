"use client";

/* eslint-disable max-lines -- Card state, reviewed loading, and card actions share one session owner. */

import type { StoreApi } from "zustand";
import { ApiError } from "@/lib/api/client";
import { generateUUID } from "@/lib/utils";
import type { AppState } from "@/lib/state/store";
import { buildHostApi } from "./host-api";
import { buildChatCardHostContext, flushChatCardSavedWrites } from "./chat-card-host-context";
import { applySavedCardValue } from "./chat-card-saved-state";
import { ReviewedPluginLoadError } from "./host";
import { renderOffscreenOnce } from "./chat-card-preview";
import { startReviewedModule } from "./chat-card-module";
import { fetchCardEntry, fetchCardState, postCardValue } from "./chat-card-api";
import { TrialConfirmError, confirmTrialChange } from "./chat-card-confirm";
import { requestUndo } from "./chat-card-undo";
import { requestRemove, type RemoveResult } from "./chat-card-remove";
import { changeChatCardRefresh } from "./chat-card-refresh";
import { changeChatCardPage, type PageMutationHost } from "./chat-card-page-controller";
import { answerChatCard, type ApprovalMutationHost } from "./chat-card-approval-controller";
import { focusHomeComposer } from "./chat-card-focus";
import {
  EMPTY_CHAT_CARD_SNAPSHOT,
  normalizeCardEntries,
  type ChatCardEntry,
  type ChatCardFailure,
  type ChatCardPending,
  type ChatCardRefreshAction,
  type ChatCardState,
} from "./chat-card-types";
import {
  abortSessionWork,
  retryCardModule,
  retireLoadedRuntimes,
  runtimeOf,
  syncCardModules,
  type ModuleRuntimeHost,
} from "./chat-card-modules";
import type { BridgeClient, Claim, Session, TrialRun, TrialStep } from "./chat-card-session";
import { buildChatCardSnapshot } from "./chat-card-view";
import { syncRemovedState } from "./chat-card-removed";
import { clearFetchRetry, scheduleFetchRetry } from "./chat-card-fetch-retry";
import {
  publishChatCardSnapshot as publish,
  subscribeToChatCardSnapshot as subscribe,
} from "./chat-card-read-model";

export { useChatCard } from "./chat-card-read-model";

export type {
  ChatCardEntry,
  ChatCardFailure,
  ChatCardLast,
  ChatCardPending,
  ChatCardRefresh,
  ChatCardRefreshAction,
  ChatCardPhase,
  ChatCardSnapshot,
  ChatCardState,
  ChatCardVersion,
} from "./chat-card-types";

const CARD_EVENT = "plugin.chat_card_changed";
const PENDING_POLL_MS = 30_000;
const SAVED_WRITE_REMOVE_TIMEOUT_MS = 2_000;
let current: Session | null = null;
let nextToken = 0;

function isLive(session: Session): boolean {
  return current === session;
}

function isCurrentToken(session: Session, token: number): boolean {
  return isLive(session) && session.token === token;
}

function failureFrom(error: unknown, fallback: ChatCardFailure): ChatCardFailure {
  return error instanceof ReviewedPluginLoadError ? error.phase : fallback;
}

function isForbidden(error: unknown): boolean {
  return error instanceof ApiError && error.status === 403;
}

function isAbort(error: unknown): boolean {
  return error instanceof Error && error.name === "AbortError";
}

function clearPendingPoll(session: Session): void {
  if (session.pollTimer !== null) {
    clearTimeout(session.pollTimer);
    session.pollTimer = null;
  }
}

function hasPending(state: ChatCardState | null): boolean {
  return normalizeCardEntries(state).some((entry) => Boolean(entry.pending));
}

function syncPendingPoll(session: Session): void {
  const shouldPoll = isLive(session) && session.connected && hasPending(session.state);
  if (!shouldPoll) {
    clearPendingPoll(session);
    return;
  }
  if (session.pollTimer !== null) return;
  session.pollTimer = setTimeout(() => {
    session.pollTimer = null;
    if (!isLive(session) || !session.connected || !hasPending(session.state)) return;
    session.refusedOperations = {};
    syncPendingPoll(session);
    void reloadChatCardState();
  }, PENDING_POLL_MS);
}

function loseAccess(session: Session): void {
  if (!isLive(session)) return;
  abortSessionWork(session);
  clearPendingPoll(session);
  clearFetchRetry(session);
  retireLoadedRuntimes(session);
  session.unsubscribeHint?.();
  session.unsubscribeHint = null;
  current = null;
  publish({
    ...EMPTY_CHAT_CARD_SNAPSHOT,
    workspaceId: session.workspaceId,
    accountId: session.accountId,
    accessRefused: true,
  });
}

export function stopChatCard(): void {
  if (current) {
    const session = current;
    current = null;
    abortSessionWork(session);
    clearPendingPoll(session);
    clearFetchRetry(session);
    retireLoadedRuntimes(session);
    session.unsubscribeHint?.();
    session.unsubscribeHint = null;
  }
  publish(EMPTY_CHAT_CARD_SNAPSHOT);
}

export function startChatCard(options: {
  workspaceId: string;
  accountId?: string;
  store: StoreApi<AppState>;
  client: BridgeClient;
}): () => void {
  stopChatCard();
  const token = ++nextToken;
  const session: Session = {
    token,
    workspaceId: options.workspaceId,
    accountId: options.accountId ?? null,
    hostFactory: (id, hostOptions) => {
      const cardContext = hostOptions?.card
        ? buildChatCardHostContext(session, id, hostOptions.card, {
            subscribeSaved: subscribe,
            applySavedValue: (targetSession, change) =>
              applySavedCardValue(targetSession, change, moduleHost),
          })
        : undefined;
      return buildHostApi(id, options.store, cardContext);
    },
    connected: false,
    fetchFailed: false,
    state: null,
    stateRequest: 0,
    refreshing: false,
    refreshQueued: false,
    runtimes: {},
    trial: null,
    refusedOperations: {},
    removedOperations: {},
    removedPages: {},
    undoing: false,
    removing: false,
    answering: false,
    pollTimer: null,
    fetchRetryTimer: null,
    fetchRetryAttempt: 0,
    unsubscribeHint: null,
  };
  current = session;
  session.unsubscribeHint =
    options.client?.on(CARD_EVENT, () => {
      session.refusedOperations = {};
      void reloadChatCardState();
    }) ?? null;
  publish({
    ...EMPTY_CHAT_CARD_SNAPSHOT,
    workspaceId: session.workspaceId,
    accountId: session.accountId,
  });
  return () => {
    if (current === session) stopChatCard();
  };
}

export function setChatCardConnected(connected: boolean): void {
  const session = current;
  if (!session || session.connected === connected) return;
  session.connected = connected;
  if (!connected) clearFetchRetry(session);
  publishSession(session);
  if (connected) void reloadChatCardState();
}

function publishSession(session: Session): void {
  if (!isLive(session)) return;
  publish(
    buildChatCardSnapshot({
      workspaceId: session.workspaceId,
      accountId: session.accountId,
      connected: session.connected,
      fetchFailed: session.fetchFailed,
      state: session.state,
      runtimes: session.runtimes,
      removedOperations: session.removedOperations,
      removedPages: session.removedPages,
      undoing: session.undoing,
      removing: session.removing,
      answering: session.answering,
    }),
  );
  syncPendingPoll(session);
}

function syncPending(session: Session, next: ChatCardState): void {
  const entries = normalizeCardEntries(next);
  for (const entry of entries) {
    if (entry.pending) runtimeOf(session, entry.id).attemptedTitle = entry.pending.target.title;
  }
  if (session.trial) {
    const stillPending = entries.some(
      (entry) => entry.pending?.operation === session.trial?.operation,
    );
    if (!stillPending) {
      session.trial.abort.abort();
      session.trial = null;
    }
  }
  for (const operation of Object.keys(session.refusedOperations)) {
    if (!entries.some((entry) => entry.pending?.operation === operation)) {
      delete session.refusedOperations[operation];
    }
  }
}

const moduleHost: ModuleRuntimeHost & PageMutationHost & ApprovalMutationHost = {
  isCurrentToken,
  publishSession,
  loseAccess,
  applyMutationReply,
  maybeStartTrial,
  refresh: () => void reloadChatCardState(),
};

function applyServerState(session: Session, next: ChatCardState): void {
  const previous = session.state;
  syncRemovedState(session, previous, next);
  session.state = next;
  syncPending(session, next);
  syncCardModules(session, next, moduleHost);
}

function applyMutationReply(session: Session, next: ChatCardState): void {
  session.stateRequest += 1;
  if (session.refreshing) session.refreshQueued = true;
  applyServerState(session, next);
  void reloadChatCardState();
}

async function reloadChatCardState(): Promise<void> {
  const session = current;
  if (!session || !session.connected) return;
  if (session.refreshing) {
    session.refreshQueued = true;
    return;
  }
  session.refreshing = true;
  try {
    do {
      session.refreshQueued = false;
      const token = session.token;
      const request = ++session.stateRequest;
      let next: ChatCardState;
      try {
        next = await fetchCardState(session.workspaceId);
      } catch (error) {
        if (!isCurrentToken(session, token) || request !== session.stateRequest) continue;
        if (isForbidden(error)) {
          loseAccess(session);
          return;
        }
        if (isAbort(error)) return;
        session.fetchFailed = true;
        publishSession(session);
        scheduleFetchRetry(
          session,
          () => isLive(session),
          () => void reloadChatCardState(),
        );
        return;
      }
      if (!isCurrentToken(session, token) || request !== session.stateRequest) continue;
      clearFetchRetry(session);
      session.fetchFailed = false;
      applyServerState(session, next);
      publishSession(session);
      maybeStartTrial(session, next);
    } while (session.refreshQueued && isLive(session));
  } finally {
    session.refreshing = false;
  }
}

async function failTrial(
  session: Session,
  operation: string,
  handle: string,
  reason: ChatCardFailure,
): Promise<void> {
  const token = session.token;
  try {
    const state = await postCardValue<ChatCardState>("fail", {
      workspaceId: session.workspaceId,
      operation,
      handle,
      reason,
    });
    if (!isCurrentToken(session, token)) return;
    if (session.trial?.operation === operation) session.trial = null;
    applyMutationReply(session, state);
    publishSession(session);
    maybeStartTrial(session, state);
  } catch (_error) {
    if (isCurrentToken(session, token) && session.trial?.operation === operation)
      session.trial = null;
    publishSession(session);
  }
}

async function claimTrial(session: Session, pending: ChatCardPending): Promise<Claim | null> {
  try {
    return await postCardValue<Claim>("claim", {
      workspaceId: session.workspaceId,
      operation: pending.operation,
    });
  } catch {
    return null;
  }
}

async function recoverRefusedTrial(
  session: Session,
  token: number,
  trial: TrialRun,
): Promise<void> {
  if (!isCurrentToken(session, token) || session.trial !== trial) return;
  session.refusedOperations[trial.operation] = true;
  session.trial = null;
  publishSession(session);
  void reloadChatCardState();
}

async function runTrial(session: Session, token: number, pending: ChatCardPending): Promise<void> {
  const trial = session.trial;
  if (!trial) return;
  const claim = await claimTrial(session, pending);
  if (!isCurrentToken(session, token) || session.trial !== trial) return;
  if (!claim) {
    await recoverRefusedTrial(session, token, trial);
    return;
  }
  trial.handle = claim.handle;
  trial.stage = "starting";
  let entry: Response | null = null;
  try {
    entry = await fetchCardEntry(
      session.workspaceId,
      claim.operation,
      claim.handle,
      trial.abort.signal,
    );
  } catch {
    if (!isCurrentToken(session, token) || session.trial !== trial) return;
  }
  if (!isCurrentToken(session, token) || session.trial !== trial || trial.abort.signal.aborted)
    return;
  if (!entry) {
    await failTrial(session, claim.operation, claim.handle, "load");
    void reloadChatCardState();
    return;
  }
  await runTrialModule(session, { token, trial, claim, entry, target: pending.target });
}

async function runTrialModule(session: Session, step: TrialStep): Promise<void> {
  const { token, trial, claim, entry, target } = step;
  let confirmed: ChatCardState | null = null;
  try {
    const component = await startReviewedModule({
      card: target,
      hostFactory: session.hostFactory,
      response: entry,
      signal: trial.abort.signal,
      trial: {
        render: (candidate) => renderOffscreenOnce(candidate),
        confirm: async () => {
          trial.stage = "confirming";
          confirmed = await confirmTrialChange(
            session.workspaceId,
            claim.operation,
            claim.handle,
            trial.abort.signal,
          );
        },
      },
    });
    if (!isCurrentToken(session, token) || session.trial !== trial) return;
    session.trial = null;
    const runtime = runtimeOf(session, trial.id);
    runtime.loaded = { id: target.id, digest: target.digest, component };
    runtime.component = component;
    runtime.moduleFailure = null;
    if (confirmed) {
      applyMutationReply(session, confirmed);
      publishSession(session);
      maybeStartTrial(session, confirmed);
      return;
    }
    publishSession(session);
    void reloadChatCardState();
  } catch (error) {
    if (!isCurrentToken(session, token) || session.trial !== trial || trial.abort.signal.aborted)
      return;
    if (isForbidden(error)) {
      await recoverRefusedTrial(session, token, trial);
      return;
    }
    if (error instanceof TrialConfirmError) {
      session.trial = null;
      if (error.state) {
        applyMutationReply(session, error.state);
        publishSession(session);
        maybeStartTrial(session, error.state);
      }
      void reloadChatCardState();
      return;
    }
    await failTrial(session, claim.operation, claim.handle, failureFrom(error, "start"));
    void reloadChatCardState();
  }
}

function maybeStartTrial(session: Session, state: ChatCardState): void {
  if (session.trial || !session.connected) return;
  const entry = normalizeCardEntries(state).find(
    (item) =>
      item.pending &&
      !item.pending.needsApproval &&
      !item.pending.claimed &&
      !session.refusedOperations[item.pending.operation],
  );
  const pending = entry?.pending;
  if (!entry || !pending) return;
  const token = session.token;
  session.trial = {
    id: entry.id,
    operation: pending.operation,
    kind: pending.kind,
    target: pending.target,
    stage: "claiming",
    abort: new AbortController(),
  };
  publishSession(session);
  void runTrial(session, token, pending);
}

function applyUndoResult(session: Session, next: ChatCardState, id: string): boolean {
  applyMutationReply(session, next);
  const entries = normalizeCardEntries(next);
  const after = entries.find((entry) => entry.id === id);
  if (!after) {
    delete session.removedOperations[id];
    if (entries.length === 1 && !entries[0]?.id) delete session.removedOperations[""];
    const entryIds = new Set(entries.map((entry) => entry.id));
    for (const removedId of Object.keys(session.removedOperations)) {
      if (!entryIds.has(removedId)) delete session.removedOperations[removedId];
    }
    publishSession(session);
    if (!hasPending(next) && !entries.some((entry) => entry.card || entry.pending))
      focusHomeComposer();
    return !hasPending(next);
  }
  if (!after.card && !after.pending && after.last?.status === "removed") {
    if (after.canUndo) {
      publishSession(session);
      return true;
    }
    delete session.removedOperations[id];
    publishSession(session);
    if (!entries.some((entry) => entry.card || entry.pending)) focusHomeComposer();
    return true;
  }
  publishSession(session);
  return false;
}

function undoTarget(session: Session, id?: string): ChatCardEntry | null {
  const entries = normalizeCardEntries(session.state);
  if (id) return entries.find((entry) => entry.id === id) ?? null;
  if (entries.length > 1) return null;
  return entries.find((entry) => entry.canUndo) ?? entries[0] ?? null;
}

export async function undoChatCard(id?: string): Promise<void> {
  const session = current;
  const target = session ? undoTarget(session, id) : null;
  if (
    !session ||
    !session.connected ||
    !session.state ||
    !target ||
    !target.canUndo ||
    session.undoing ||
    session.removing
  )
    return;
  session.undoing = true;
  publishSession(session);
  const token = session.token;
  const result = await requestUndo(session.workspaceId, {
    workspaceId: session.workspaceId,
    id: target.id,
    revision: target.revision,
    requestId: generateUUID(),
  });
  if (!isCurrentToken(session, token)) return;
  if (result.forbidden) {
    loseAccess(session);
    return;
  }
  const next = result.state;
  session.undoing = false;
  if (next) {
    if (applyUndoResult(session, next, target.id)) return;
    maybeStartTrial(session, next);
    return;
  }
  publishSession(session);
  void reloadChatCardState();
}

function removeSelection(
  session: Session,
  id?: string,
): { id: string; removeId: string; revision: number } | null {
  const entries = normalizeCardEntries(session.state);
  let entry: ChatCardEntry | undefined;
  if (id) {
    entry = entries.find((item) => item.id === id);
  } else if (entries.length <= 1) {
    entry = entries.find((item) => item.card || item.pending) ?? entries[0];
  }
  const removeId = entry?.id;
  if (!entry || !removeId) return null;
  return { id: entry.id, removeId, revision: entry.revision };
}

function finishRemove(session: Session, result: RemoveResult): void {
  session.removing = false;
  if (result.forbidden) {
    loseAccess(session);
    return;
  }
  const next = result.state;
  if (!next) {
    publishSession(session);
    void reloadChatCardState();
    return;
  }
  applyMutationReply(session, next);
  publishSession(session);
  maybeStartTrial(session, next);
}

export async function removeChatCard(id?: string): Promise<void> {
  const session = current;
  const selection = session ? removeSelection(session, id) : null;
  if (!session || !session.connected || !selection || session.removing || session.undoing) return;
  session.removing = true;
  publishSession(session);
  const token = session.token;
  const flush = flushChatCardSavedWrites(session, selection.id);
  if (flush) await waitForSavedWritesOrTimeout(flush);
  if (!isCurrentToken(session, token)) return;
  const result = await requestRemove(session.workspaceId, {
    workspaceId: session.workspaceId,
    id: selection.removeId,
    revision: selection.revision,
    requestId: generateUUID(),
  });
  if (!isCurrentToken(session, token)) return;
  finishRemove(session, result);
}

async function waitForSavedWritesOrTimeout(flush: Promise<void>): Promise<void> {
  let timer: ReturnType<typeof setTimeout> | null = null;
  const timeout = new Promise<void>((resolve) => {
    timer = setTimeout(resolve, SAVED_WRITE_REMOVE_TIMEOUT_MS);
  });
  await Promise.race([flush.catch(() => undefined), timeout]);
  if (timer !== null) clearTimeout(timer);
}

export async function setChatCardPage(id: string, page: boolean): Promise<boolean> {
  return changeChatCardPage(current, id, page, moduleHost);
}

export async function setChatCardHomeHidden(
  id: string,
  homeHidden: boolean,
): Promise<"ok" | "home_full" | "error"> {
  const session = current;
  const entry = session
    ? normalizeCardEntries(session.state).find((item) => item.id === id)
    : undefined;
  if (!session || !session.connected || !entry || !entry.page) return "error";
  const token = session.token;
  try {
    const next = await postCardValue<ChatCardState>("home-hidden", {
      workspaceId: session.workspaceId,
      id,
      revision: entry.revision,
      homeHidden,
      requestId: generateUUID(),
    });
    if (!isCurrentToken(session, token)) return "error";
    applyMutationReply(session, next);
    publishSession(session);
    return "ok";
  } catch (error) {
    if (!isCurrentToken(session, token)) return "error";
    if (isForbidden(error)) {
      loseAccess(session);
      return "error";
    }
    if (error instanceof ApiError && error.status === 409) {
      void reloadChatCardState();
      return homeHidden ? "error" : "home_full";
    }
    void reloadChatCardState();
    return "error";
  }
}

export async function reorderChatCard(id: string, direction: "up" | "down"): Promise<boolean> {
  const session = current;
  if (!session || !session.connected || !id) return false;
  const token = session.token;
  try {
    const next = await postCardValue<ChatCardState>("reorder", {
      workspaceId: session.workspaceId,
      id,
      direction,
      requestId: generateUUID(),
    });
    if (!isCurrentToken(session, token)) return false;
    applyMutationReply(session, next);
    publishSession(session);
    return true;
  } catch (error) {
    if (!isCurrentToken(session, token)) return false;
    if (isForbidden(error)) {
      loseAccess(session);
      return false;
    }
    void reloadChatCardState();
    return false;
  }
}

export const allowChatCard = (id?: string): Promise<void> =>
  answerChatCard(current, "allow", id, moduleHost);
export const declineChatCard = (id?: string): Promise<void> =>
  answerChatCard(current, "decline", id, moduleHost);

export function dismissRemovedCard(id?: string): void {
  const session = current;
  if (!session) return;
  if (id) delete session.removedOperations[id];
  else {
    const entries = normalizeCardEntries(session.state);
    if (entries.length > 1) return;
    if (entries.length === 1) delete session.removedOperations[entries[0]!.id];
    else return;
  }
  publishSession(session);
}

export function retryChatCard(id?: string): void {
  const session = current;
  if (id && session && session.connected && retryCardModule(session, id, moduleHost)) {
    publishSession(session);
    return;
  }
  void reloadChatCardState();
}

export async function refreshChatCard(id: string, action: ChatCardRefreshAction): Promise<boolean> {
  return changeChatCardRefresh(current, id, action, moduleHost);
}
