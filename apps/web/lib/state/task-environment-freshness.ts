import type { StoreApi } from "zustand";
import type { AppState } from "./store";
import { getWebSocketClient } from "@/lib/ws/connection";
import type { WebSocketClient } from "@/lib/ws/client";
import type { TaskEnvironmentPendingView } from "@/lib/types/task-environment";
import { subscribeEnvironmentRefresh, type RefreshTargets } from "./task-environment-refresh";
import { requestTaskEnvironmentPending } from "@/lib/ws/task-environment";

type FreshnessStore = Pick<StoreApi<AppState>, "getState">;

type FreshnessOwner = {
  store: FreshnessStore;
  sessionId: string;
  identity: string;
  targetsKey: string;
  targets: RefreshTargets;
  client: WebSocketClient | null;
  connected: boolean;
  observers: number;
  generation: number;
  inFlight: Promise<void> | null;
  refreshAfterFlight: boolean;
  unsubscribeEvents?: () => void;
  visibilityListener?: () => void;
};

const ownersByStore = new WeakMap<FreshnessStore, Map<string, FreshnessOwner>>();

function removeOwner(owner: FreshnessOwner): void {
  const owners = ownersByStore.get(owner.store);
  if (owners?.get(owner.sessionId) !== owner) return;
  owners.delete(owner.sessionId);
  if (owners.size === 0) ownersByStore.delete(owner.store);
}

/** The session's live agent execution; agentctl events report a restart before a session snapshot does. */
export function currentAgentExecutionId(state: AppState, sessionId: string): string | undefined {
  return (
    state.sessionAgentctl.itemsBySessionId[sessionId]?.agentExecutionId ??
    state.taskSessions.items[sessionId]?.agent_execution_id
  );
}

export function taskEnvironmentIdentity(state: AppState, sessionId: string): string {
  const session = state.taskSessions.items[sessionId];
  return JSON.stringify([
    sessionId,
    session?.task_environment_id ?? state.environmentIdBySessionId[sessionId] ?? null,
    currentAgentExecutionId(state, sessionId) ?? null,
  ]);
}

function targetsForSession(state: AppState, sessionId: string): RefreshTargets {
  const session = state.taskSessions.items[sessionId];
  const taskId = session?.task_id;
  const task = taskId ? state.kanban.tasks.find((candidate) => candidate.id === taskId) : undefined;
  const workspaceId = taskId
    ? (state.taskOverview.byId[taskId]?.workspaceId ?? state.workspaces.activeId ?? undefined)
    : undefined;
  return {
    sessionId,
    ...(workspaceId ? { workspaceId } : {}),
    repositoryIds: task?.repositories?.map((repository) => repository.repository_id) ?? [],
    ...(session?.executor_profile_id ? { executorProfileId: session.executor_profile_id } : {}),
    ...(session?.agent_profile_id ? { agentProfileId: session.agent_profile_id } : {}),
  };
}

function targetsIdentity(targets: RefreshTargets): string {
  return JSON.stringify([
    targets.sessionId ?? null,
    targets.workspaceId ?? null,
    [...(targets.repositoryIds ?? [])].sort(),
    targets.executorProfileId ?? null,
    targets.agentProfileId ?? null,
  ]);
}

export function taskEnvironmentRefreshTargetsIdentity(state: AppState, sessionId: string): string {
  return targetsIdentity(targetsForSession(state, sessionId));
}

function ownerFor(store: FreshnessStore, sessionId: string): FreshnessOwner {
  let owners = ownersByStore.get(store);
  if (!owners) {
    owners = new Map();
    ownersByStore.set(store, owners);
  }
  let owner = owners.get(sessionId);
  if (!owner) {
    const state = store.getState();
    const targets = targetsForSession(state, sessionId);
    owner = {
      store,
      sessionId,
      identity: taskEnvironmentIdentity(state, sessionId),
      targetsKey: targetsIdentity(targets),
      targets,
      client: null,
      connected: false,
      observers: 0,
      generation: 0,
      inFlight: null,
      refreshAfterFlight: false,
    };
    owners.set(sessionId, owner);
  }
  return owner;
}

function hasPendingWarning(
  state: TaskEnvironmentPendingView | undefined,
  identity: string,
): boolean {
  return (
    state?.identity === identity &&
    (state.lastKnownPending ||
      (state.status === "ready" && state.environment && state.recorded && state.keys.length > 0))
  );
}

/**
 * A removed environment stays removed, and a kept revision stays kept, while
 * the same session identity is rechecked.
 */
function retainedRemoval(
  previous: TaskEnvironmentPendingView | undefined,
  sameIdentity: boolean,
): Pick<TaskEnvironmentPendingView, "environment_removed" | "revision" | "kept"> {
  if (!sameIdentity || !previous) return {};
  return {
    ...(previous.environment_removed ? { environment_removed: true } : {}),
    ...(previous.revision ? { revision: previous.revision } : {}),
    ...(previous.kept ? { kept: true } : {}),
  };
}

function setLoading(owner: FreshnessOwner, identity: string): void {
  const state = owner.store.getState();
  const previous = state.environmentFreshnessBySession[owner.sessionId];
  const sameIdentity = previous?.identity === identity;
  const lastKnownPending = sameIdentity && hasPendingWarning(previous, identity);
  state.setEnvironmentFreshness(owner.sessionId, {
    status: "loading",
    environment: sameIdentity ? previous.environment : true,
    recorded: sameIdentity && previous.recorded,
    keys: sameIdentity ? previous.keys : [],
    ...retainedRemoval(previous, sameIdentity),
    identity,
    lastKnownPending,
  });
}

function setUnavailable(owner: FreshnessOwner, identity: string): void {
  const state = owner.store.getState();
  const previous = state.environmentFreshnessBySession[owner.sessionId];
  const sameIdentity = previous?.identity === identity;
  state.setEnvironmentFreshness(owner.sessionId, {
    status: "unavailable",
    environment: sameIdentity ? previous.environment : true,
    recorded: false,
    keys: [],
    ...retainedRemoval(previous, sameIdentity),
    identity,
    lastKnownPending: sameIdentity && hasPendingWarning(previous, identity),
  });
}

function canPublish(owner: FreshnessOwner, identity: string): boolean {
  const state = owner.store.getState();
  return (
    state.tasks.activeSessionId === owner.sessionId &&
    taskEnvironmentIdentity(state, owner.sessionId) === identity
  );
}

function startRequest(owner: FreshnessOwner): Promise<void> {
  const client = owner.client ?? getWebSocketClient();
  const state = owner.store.getState();
  const identity = taskEnvironmentIdentity(state, owner.sessionId);
  owner.identity = identity;
  if (
    !client ||
    !owner.connected ||
    state.connection.status !== "connected" ||
    client.getStatus() !== "connected" ||
    state.tasks.activeSessionId !== owner.sessionId
  ) {
    if (state.tasks.activeSessionId === owner.sessionId) setUnavailable(owner, identity);
    return Promise.resolve();
  }

  const generation = ++owner.generation;
  setLoading(owner, identity);
  const flight = requestTaskEnvironmentPending(client, owner.sessionId)
    .then((result) => {
      if (generation !== owner.generation || !canPublish(owner, identity)) {
        if (owner.store.getState().tasks.activeSessionId === owner.sessionId) {
          owner.identity = taskEnvironmentIdentity(owner.store.getState(), owner.sessionId);
          owner.refreshAfterFlight = true;
        }
        return;
      }
      const current = owner.store.getState().environmentFreshnessBySession[owner.sessionId];
      const sameIdentity = current?.identity === identity;
      const priorWarning = sameIdentity && hasPendingWarning(current, identity);
      const verified = result.environment && result.recorded;
      const keys = verified ? result.keys : [];
      let lastKnownPending = priorWarning;
      if (!result.environment) lastKnownPending = false;
      else if (result.recorded) lastKnownPending = keys.length > 0;
      owner.store.getState().setEnvironmentFreshness(owner.sessionId, {
        status: "ready",
        ...result,
        keys,
        identity,
        lastKnownPending,
      });
      if (!result.environment || (result.recorded && result.keys.length === 0)) {
        owner.store.getState().clearEnvironmentApplyPending(owner.sessionId);
      }
    })
    .catch(() => {
      if (generation === owner.generation && canPublish(owner, identity)) {
        setUnavailable(owner, identity);
      }
    })
    .finally(() => {
      if (owner.inFlight !== flight) return;
      owner.inFlight = null;
      if (owner.observers === 0) {
        removeOwner(owner);
        return;
      }
      if (owner.refreshAfterFlight && owner.observers > 0) {
        owner.refreshAfterFlight = false;
        void startRequest(owner);
      }
    });
  owner.inFlight = flight;
  return flight;
}

function refreshOwner(owner: FreshnessOwner, force: boolean): Promise<void> {
  const state = owner.store.getState();
  const identity = taskEnvironmentIdentity(state, owner.sessionId);
  if (identity !== owner.identity) {
    owner.identity = identity;
    owner.generation++;
    owner.refreshAfterFlight = Boolean(owner.inFlight);
  }
  if (owner.inFlight) {
    if (force) {
      owner.generation++;
      owner.refreshAfterFlight = true;
      setLoading(owner, identity);
    }
    return owner.inFlight;
  }
  return startRequest(owner);
}

function attachOwnerListeners(owner: FreshnessOwner): void {
  detachOwnerListeners(owner);
  const client = owner.client;
  if (!client || !owner.connected) return;
  owner.unsubscribeEvents = subscribeEnvironmentRefresh(client, owner.targets, () => {
    void refreshOwner(owner, true);
  });
  if (typeof document !== "undefined") {
    owner.visibilityListener = () => {
      if (document.visibilityState === "visible") void refreshOwner(owner, true);
    };
    document.addEventListener("visibilitychange", owner.visibilityListener);
  }
}

function detachOwnerListeners(owner: FreshnessOwner): void {
  owner.unsubscribeEvents?.();
  owner.unsubscribeEvents = undefined;
  if (owner.visibilityListener && typeof document !== "undefined") {
    document.removeEventListener("visibilitychange", owner.visibilityListener);
  }
  owner.visibilityListener = undefined;
}

type OwnerConfiguration = {
  identity: string;
  targets: RefreshTargets;
  targetsKey: string;
  client: WebSocketClient | null;
  connected: boolean;
};

function configureOwner(owner: FreshnessOwner, configuration: OwnerConfiguration): boolean {
  const { identity, targets, targetsKey, client, connected } = configuration;
  const identityChanged = owner.identity !== identity;
  const changed =
    identityChanged ||
    owner.targetsKey !== targetsKey ||
    owner.client !== client ||
    owner.connected !== connected;
  const wasUnobserved = owner.observers === 0;

  owner.identity = identity;
  owner.targets = targets;
  owner.targetsKey = targetsKey;
  owner.client = client;
  owner.connected = connected;
  owner.observers++;

  if (changed) {
    owner.generation++;
    owner.refreshAfterFlight = Boolean(owner.inFlight);
  }
  if (wasUnobserved || changed) attachOwnerListeners(owner);
  return wasUnobserved || changed;
}

function refreshObservedOwner(
  owner: FreshnessOwner,
  state: AppState,
  identity: string,
  connected: boolean,
  force: boolean,
): void {
  if (connected) {
    void refreshOwner(owner, force);
    return;
  }
  if (state.tasks.activeSessionId === owner.sessionId) setUnavailable(owner, identity);
}

function releaseOwner(owner: FreshnessOwner): void {
  owner.observers = Math.max(0, owner.observers - 1);
  if (owner.observers !== 0) return;
  detachOwnerListeners(owner);
  owner.generation++;
  owner.refreshAfterFlight = false;
  owner.client = null;
  owner.connected = false;
  if (!owner.inFlight) removeOwner(owner);
}

/** Observes the active session above responsive panel visibility and owns one query flight. */
export function observeTaskEnvironmentFreshness(
  store: FreshnessStore,
  sessionId: string,
  connected: boolean,
): () => void {
  const owner = ownerFor(store, sessionId);
  const state = store.getState();
  const identity = taskEnvironmentIdentity(state, sessionId);
  const targets = targetsForSession(state, sessionId);
  const targetsKey = targetsIdentity(targets);
  const client = getWebSocketClient();
  const shouldRefresh = configureOwner(owner, { identity, targets, targetsKey, client, connected });
  refreshObservedOwner(owner, state, identity, connected, shouldRefresh);
  return () => releaseOwner(owner);
}

/** Retries the shared pending query from Environment's status action. */
export function retryTaskEnvironmentFreshness(
  store: FreshnessStore,
  sessionId: string,
): Promise<void> {
  const owner = ownerFor(store, sessionId);
  owner.client = getWebSocketClient();
  owner.connected = store.getState().connection.status === "connected";
  return refreshOwner(owner, true);
}
