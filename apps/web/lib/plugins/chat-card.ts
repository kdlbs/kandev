"use client";

import { useSyncExternalStore } from "react";
import type { StoreApi } from "zustand";
import { ApiError } from "@/lib/api/client";
import { generateUUID } from "@/lib/utils";
import type { AppState } from "@/lib/state/store";
import { buildHostApi } from "./host-api";
import { ReviewedPluginLoadError, unloadPlugin } from "./host";
import { renderOffscreenOnce } from "./chat-card-preview";
import { startReviewedModule } from "./chat-card-module";
import { fetchCardEntry, fetchCardModule, fetchCardState, postCardValue } from "./chat-card-api";
import { TrialConfirmError, confirmTrialChange } from "./chat-card-confirm";
import { requestUndo } from "./chat-card-undo";
import { requestRemove, type RemoveResult } from "./chat-card-remove";
import type {
  BridgeClient,
  Claim,
  ModuleLoad,
  Session,
  TrialRun,
  TrialStep,
} from "./chat-card-session";
import { requestCardApproval } from "./chat-card-approval";
import { focusHomeComposer } from "./chat-card-focus";
import {
  EMPTY_CHAT_CARD_SNAPSHOT,
  type ChatCardFailure,
  type ChatCardPending,
  type ChatCardSnapshot,
  type ChatCardState,
  type ChatCardVersion,
} from "./chat-card-types";
import { buildChatCardSnapshot } from "./chat-card-view";

export type {
  ChatCardFailure,
  ChatCardLast,
  ChatCardPending,
  ChatCardPhase,
  ChatCardSnapshot,
  ChatCardState,
  ChatCardVersion,
} from "./chat-card-types";

const CARD_EVENT = "plugin.chat_card_changed";
const PENDING_POLL_MS = 30_000;
const listeners = new Set<() => void>();
let snapshot: ChatCardSnapshot = EMPTY_CHAT_CARD_SNAPSHOT;
let current: Session | null = null;
let nextToken = 0;

function publish(next: ChatCardSnapshot): void {
  snapshot = next;
  listeners.forEach((listener) => listener());
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function useChatCard(): ChatCardSnapshot {
  return useSyncExternalStore(
    subscribe,
    () => snapshot,
    () => snapshot,
  );
}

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

function syncPendingPoll(session: Session): void {
  const shouldPoll = isLive(session) && session.connected && Boolean(session.state?.pending);
  if (!shouldPoll) {
    clearPendingPoll(session);
    return;
  }
  if (session.pollTimer !== null) return;
  session.pollTimer = setTimeout(() => {
    session.pollTimer = null;
    if (!isLive(session) || !session.connected || !session.state?.pending) return;
    syncPendingPoll(session);
    void refreshChatCard();
  }, PENDING_POLL_MS);
}

function publishSession(session: Session): void {
  if (!isLive(session)) return;
  publish(buildChatCardSnapshot(session));
  syncPendingPoll(session);
}

function retireLoaded(session: Session): void {
  session.moduleLoad?.abort.abort();
  session.moduleLoad = null;
  if (session.loaded) unloadPlugin(session.loaded.id, { evictCache: true });
  session.loaded = null;
  session.component = null;
  session.moduleFailure = null;
}

function abortSessionWork(session: Session): void {
  session.moduleLoad?.abort.abort();
  session.moduleLoad = null;
  session.trial?.abort.abort();
  session.trial = null;
}

function loseAccess(session: Session): void {
  if (!isLive(session)) return;
  abortSessionWork(session);
  clearPendingPoll(session);
  retireLoaded(session);
  session.unsubscribeHint?.();
  session.unsubscribeHint = null;
  current = null;
  publish({ ...EMPTY_CHAT_CARD_SNAPSHOT, workspaceId: session.workspaceId });
}

export function stopChatCard(): void {
  if (current) {
    const session = current;
    current = null;
    abortSessionWork(session);
    clearPendingPoll(session);
    retireLoaded(session);
    session.unsubscribeHint?.();
    session.unsubscribeHint = null;
  }
  publish(EMPTY_CHAT_CARD_SNAPSHOT);
}

export function startChatCard(options: {
  workspaceId: string;
  store: StoreApi<AppState>;
  client: BridgeClient;
}): () => void {
  stopChatCard();
  const token = ++nextToken;
  const session: Session = {
    token,
    workspaceId: options.workspaceId,
    hostFactory: (id) => buildHostApi(id, options.store),
    connected: false,
    fetchFailed: false,
    state: null,
    stateRequest: 0,
    refreshing: false,
    refreshQueued: false,
    component: null,
    loaded: null,
    moduleLoad: null,
    moduleFailure: null,
    attemptedTitle: null,
    trial: null,
    removedOperation: null,
    undoing: false,
    removing: false,
    answering: false,
    pollTimer: null,
    unsubscribeHint: null,
  };
  current = session;
  session.unsubscribeHint = options.client?.on(CARD_EVENT, () => void refreshChatCard()) ?? null;
  publish({ ...EMPTY_CHAT_CARD_SNAPSHOT, workspaceId: session.workspaceId });
  return () => {
    if (current === session) stopChatCard();
  };
}

export function setChatCardConnected(connected: boolean): void {
  const session = current;
  if (!session || session.connected === connected) return;
  session.connected = connected;
  publishSession(session);
  if (connected) void refreshChatCard();
}

function ensureLiveModule(session: Session, card: ChatCardVersion): void {
  if (session.loaded?.id === card.id && session.loaded.digest === card.digest) {
    session.component = session.loaded.component;
    session.moduleFailure = null;
    return;
  }
  if (session.moduleLoad?.id === card.id && session.moduleLoad.digest === card.digest) return;
  session.moduleLoad?.abort.abort();
  session.component = null;
  session.moduleFailure = null;
  const token = session.token;
  const load: ModuleLoad = {
    id: card.id,
    digest: card.digest,
    token,
    abort: new AbortController(),
  };
  session.moduleLoad = load;
  void runLiveModuleLoad(session, card, load);
}

function isStaleModuleLoad(session: Session, load: ModuleLoad): boolean {
  return (
    load.abort.signal.aborted || !isCurrentToken(session, load.token) || session.moduleLoad !== load
  );
}

async function runLiveModuleLoad(session: Session, card: ChatCardVersion, load: ModuleLoad) {
  try {
    const response = await fetchCardModule(session.workspaceId, card.digest, load.abort.signal);
    const component = await startReviewedModule({
      card,
      hostFactory: session.hostFactory,
      response,
      signal: load.abort.signal,
    });
    if (isStaleModuleLoad(session, load)) return;
    if (session.state?.card?.digest !== card.digest) return;
    session.loaded = { id: card.id, digest: card.digest, component };
    session.component = component;
    session.moduleFailure = null;
  } catch (error) {
    if (isStaleModuleLoad(session, load)) return;
    if (isForbidden(error)) {
      loseAccess(session);
      return;
    }
    if (session.state?.card?.digest === card.digest) {
      session.moduleFailure = failureFrom(error, "load");
    }
  } finally {
    if (session.moduleLoad === load) session.moduleLoad = null;
    if (isCurrentToken(session, load.token)) publishSession(session);
  }
}

function syncPending(session: Session, next: ChatCardState): void {
  if (next.pending) {
    session.attemptedTitle = next.pending.target.title;
    if (session.trial && session.trial.operation !== next.pending.operation) session.trial = null;
  } else if (session.trial) {
    session.trial = null;
  }
}

function matchesLoaded(session: Session, card: ChatCardVersion): boolean {
  return session.loaded?.id === card.id && session.loaded.digest === card.digest;
}

function syncCardModule(
  session: Session,
  previous: ChatCardState | null,
  next: ChatCardState,
): void {
  const card = next.card;
  if (!card) {
    if (session.loaded || session.moduleLoad) retireLoaded(session);
    return;
  }
  if (next.pending) return;
  if (matchesLoaded(session, card)) {
    session.moduleFailure = null;
    session.component = session.loaded!.component;
    return;
  }
  const changed = previous?.card?.id !== card.id || previous?.card?.digest !== card.digest;
  if (changed || session.moduleFailure || !session.component) ensureLiveModule(session, card);
}

function syncRemoved(session: Session, previous: ChatCardState | null, next: ChatCardState): void {
  if (next.card || next.pending || next.last?.status !== "removed") {
    session.removedOperation = null;
    return;
  }
  if (!previous) {
    session.removedOperation = null;
    return;
  }
  const sameRemoved =
    !previous.card &&
    !previous.pending &&
    previous.last?.status === "removed" &&
    previous.last.operation === next.last?.operation;
  if (sameRemoved) return;
  session.removedOperation = next.last?.operation ?? null;
}

function applyServerState(session: Session, next: ChatCardState): void {
  const previous = session.state;
  syncRemoved(session, previous, next);
  session.state = next;
  syncPending(session, next);
  syncCardModule(session, previous, next);
}

async function refreshChatCard(): Promise<void> {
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
        return;
      }
      if (!isCurrentToken(session, token) || request !== session.stateRequest) continue;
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
    applyServerState(session, state);
  } catch (_error) {
    if (isCurrentToken(session, token) && session.trial?.operation === operation)
      session.trial = null;
  }
  publishSession(session);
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
  if (session.trial === trial) session.trial = null;
  let next: ChatCardState | null = null;
  try {
    next = await fetchCardState(session.workspaceId);
  } catch (error) {
    if (isForbidden(error) && isCurrentToken(session, token)) loseAccess(session);
  }
  if (!isCurrentToken(session, token)) return;
  if (next) {
    applyServerState(session, next);
    publishSession(session);
    maybeStartTrial(session, next);
    return;
  }
  publishSession(session);
  void refreshChatCard();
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
  if (!entry) {
    await failTrial(session, claim.operation, claim.handle, "load");
    void refreshChatCard();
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
    session.loaded = { id: target.id, digest: target.digest, component };
    session.component = component;
    session.moduleFailure = null;
    if (confirmed) applyServerState(session, confirmed);
    publishSession(session);
    if (!confirmed) void refreshChatCard();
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
        applyServerState(session, error.state);
        publishSession(session);
      }
      void refreshChatCard();
      return;
    }
    await failTrial(session, claim.operation, claim.handle, failureFrom(error, "start"));
    void refreshChatCard();
  }
}

function maybeStartTrial(session: Session, state: ChatCardState): void {
  const pending = state.pending;
  if (!pending || pending.needsApproval || pending.claimed || session.trial || !session.connected)
    return;
  const token = session.token;
  session.trial = {
    operation: pending.operation,
    kind: pending.kind,
    target: pending.target,
    stage: "claiming",
    abort: new AbortController(),
  };
  publishSession(session);
  void runTrial(session, token, pending);
}

function applyUndoResult(session: Session, next: ChatCardState): boolean {
  applyServerState(session, next);
  const removed = !next.card && !next.pending && next.last?.status === "removed";
  if (removed) session.removedOperation = null;
  publishSession(session);
  if (!removed) return false;
  focusHomeComposer();
  return true;
}

export async function undoChatCard(): Promise<void> {
  const session = current;
  if (
    !session ||
    !session.connected ||
    !session.state?.canUndo ||
    session.undoing ||
    session.removing
  )
    return;
  session.undoing = true;
  publishSession(session);
  const token = session.token;
  const body = {
    workspaceId: session.workspaceId,
    revision: session.state.revision,
    requestId: generateUUID(),
  };
  const result = await requestUndo(session.workspaceId, body);
  if (!isCurrentToken(session, token)) return;
  if (result.forbidden) {
    loseAccess(session);
    return;
  }
  const next = result.state;
  session.undoing = false;
  if (next) {
    if (applyUndoResult(session, next)) return;
    maybeStartTrial(session, next);
    if (!next.pending) void refreshChatCard();
    return;
  }
  publishSession(session);
  void refreshChatCard();
}

function removeSelection(session: Session): { id: string; revision: number } | null {
  const state = session.state;
  const id = state?.card?.id ?? state?.pending?.target.id;
  if (!state || !id) return null;
  return { id, revision: state.revision };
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
    void refreshChatCard();
    return;
  }
  applyServerState(session, next);
  publishSession(session);
  maybeStartTrial(session, next);
  if (!next.pending) void refreshChatCard();
}

export async function removeChatCard(): Promise<void> {
  const session = current;
  const selection = session ? removeSelection(session) : null;
  if (!session || !session.connected || !selection || session.removing || session.undoing) return;
  session.removing = true;
  publishSession(session);
  const token = session.token;
  const result = await requestRemove(session.workspaceId, {
    workspaceId: session.workspaceId,
    ...selection,
    requestId: generateUUID(),
  });
  if (!isCurrentToken(session, token)) return;
  finishRemove(session, result);
}

async function answerChatCard(decision: "allow" | "decline"): Promise<void> {
  const session = current;
  const pending = session?.state?.pending;
  if (!session || !session.connected || !pending?.needsApproval || session.answering) return;
  session.answering = true;
  publishSession(session);
  const token = session.token;
  const result = await requestCardApproval(decision, session.workspaceId, pending.operation);
  if (!isCurrentToken(session, token)) return;
  session.answering = false;
  if (result.forbidden) {
    loseAccess(session);
    return;
  }
  const next = result.state;
  if (!next) {
    publishSession(session);
    void refreshChatCard();
    return;
  }
  applyServerState(session, next);
  publishSession(session);
  maybeStartTrial(session, next);
}

export const allowChatCard = (): Promise<void> => answerChatCard("allow");
export const declineChatCard = (): Promise<void> => answerChatCard("decline");

export function dismissRemovedCard(): void {
  const session = current;
  if (!session) return;
  session.removedOperation = null;
  publishSession(session);
}

export function retryChatCard(): void {
  void refreshChatCard();
}
