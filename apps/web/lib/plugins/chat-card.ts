"use client";

import { useSyncExternalStore, type ComponentType } from "react";
import type { StoreApi } from "zustand";
import { ApiError } from "@/lib/api/client";
import { generateUUID } from "@/lib/utils";
import type { AppState } from "@/lib/state/store";
import { buildHostApi } from "./host-api";
import {
  ReviewedPluginLoadError,
  loadReviewedPlugin,
  unloadPlugin,
  type PluginHostFactory,
} from "./host";
import { renderOffscreenOnce } from "./chat-card-preview";
import { fetchCardEntry, fetchCardModule, fetchCardState, postCardValue } from "./chat-card-api";
import { TrialConfirmError, confirmTrialChange } from "./chat-card-confirm";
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

type Claim = { operation: string; handle: string; target: ChatCardVersion };
type ModuleLoad = { id: string; digest: string; token: number; abort: AbortController };
type TrialRun = {
  operation: string;
  kind: "apply" | "rollback";
  target: ChatCardVersion;
  handle?: string;
  stage: "claiming" | "starting" | "confirming";
  abort: AbortController;
};
type LoadedModule = { id: string; digest: string; component: ComponentType };
type TrialStep = {
  token: number;
  trial: TrialRun;
  claim: Claim;
  entry: Response;
  target: ChatCardVersion;
};
type Session = {
  token: number;
  workspaceId: string;
  hostFactory: PluginHostFactory;
  connected: boolean;
  fetchFailed: boolean;
  state: ChatCardState | null;
  stateRequest: number;
  refreshing: boolean;
  refreshQueued: boolean;
  component: ComponentType | null;
  loaded: LoadedModule | null;
  moduleLoad: ModuleLoad | null;
  moduleFailure: ChatCardFailure | null;
  attemptedTitle: string | null;
  trial: TrialRun | null;
  removedOperation: string | null;
  undoing: boolean;
  unsubscribeHint: (() => void) | null;
};
type BridgeClient = { on(event: string, handler: () => void): () => void } | null;
type Settled = { state?: ChatCardState; error?: unknown };

const CARD_EVENT = "plugin.chat_card_changed";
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

function publishSession(session: Session): void {
  if (isLive(session)) publish(buildChatCardSnapshot(session));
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

type ModuleOptions = {
  signal: AbortSignal;
  trial?: { render: (component: ComponentType) => Promise<void>; confirm: () => Promise<void> };
};

async function startReviewedModule(
  session: Session,
  card: ChatCardVersion,
  response: Response,
  options: ModuleOptions,
): Promise<ComponentType> {
  const type = response.headers.get("content-type") ?? "";
  if (!type.startsWith("text/javascript")) {
    throw new ReviewedPluginLoadError("load", new Error("Invalid card module"));
  }
  const blob = await response.blob();
  if (options.signal.aborted) throw new DOMException("Aborted", "AbortError");
  const url = URL.createObjectURL(blob);
  let component: ComponentType | null = null;
  try {
    await loadReviewedPlugin(
      { id: card.id, name: card.title, bundleUrl: url },
      session.hostFactory,
      {
        signal: options.signal,
        preview: async (routes) => {
          const route = routes.find((item) => item.path === `/plugins/${card.id}`) ?? routes[0];
          if (!route) throw new Error("Card module did not register a route");
          component = route.Component;
          if (options.trial) await options.trial.render(route.Component);
        },
        confirm: async () => {
          if (options.trial) await options.trial.confirm();
        },
      },
    );
  } finally {
    URL.revokeObjectURL(url);
  }
  if (!component) throw new ReviewedPluginLoadError("start", new Error("Missing card route"));
  return component;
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
    const component = await startReviewedModule(session, card, response, {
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

function applyServerState(session: Session, next: ChatCardState): void {
  const previous = session.state;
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
    const component = await startReviewedModule(session, target, entry, {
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
  if (!pending || pending.claimed || session.trial || !session.connected) return;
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

async function readStateAfterLostReply(session: Session): Promise<ChatCardState | null> {
  try {
    return await fetchCardState(session.workspaceId);
  } catch {
    return null;
  }
}

function shouldRetryUndo(state: ChatCardState | null, revision: number): boolean {
  return !state || state.revision === revision || !state.card;
}

async function postUndoOnce(
  session: Session,
  body: { workspaceId: string; revision: number; requestId: string },
): Promise<Settled> {
  try {
    return { state: await postCardValue<ChatCardState>("undo", body) };
  } catch (error) {
    if (isForbidden(error)) throw error;
    return { error };
  }
}

async function requestUndo(
  session: Session,
  body: { workspaceId: string; revision: number; requestId: string },
): Promise<ChatCardState | null> {
  const first = await postUndoOnce(session, body);
  if (first.state) return first.state;
  const after = await readStateAfterLostReply(session);
  if (after && !shouldRetryUndo(after, body.revision)) return after;
  const second = await postUndoOnce(session, body);
  if (second.state) return second.state;
  return readStateAfterLostReply(session);
}

export async function undoChatCard(): Promise<void> {
  const session = current;
  if (
    !session ||
    !session.connected ||
    !session.state?.card ||
    !session.state.canUndo ||
    session.undoing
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
  let next: ChatCardState | null = null;
  try {
    next = await requestUndo(session, body);
  } catch (_error) {
    if (!isCurrentToken(session, token)) return;
    if (isForbidden(_error)) {
      loseAccess(session);
      return;
    }
  }
  if (!isCurrentToken(session, token)) return;
  session.undoing = false;
  if (next) {
    applyServerState(session, next);
    publishSession(session);
    maybeStartTrial(session, next);
    if (!next.pending) void refreshChatCard();
    return;
  }
  publishSession(session);
  void refreshChatCard();
}

export function dismissRemovedCard(): void {
  const session = current;
  const last = session?.state?.last;
  if (!session || !last) return;
  session.removedOperation = last.operation;
  publishSession(session);
}

export function retryChatCard(): void {
  void refreshChatCard();
}
