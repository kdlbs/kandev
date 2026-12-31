import { ApiError } from "@/lib/api/client";
import {
  fetchTaskEnvironmentLive,
  type TaskEnvironmentLiveResponse,
} from "@/lib/api/domains/task-environment-api";

export type EnvironmentLiveSnapshot = {
  response: TaskEnvironmentLiveResponse | null;
  loading: boolean;
  notFound: boolean;
};

type EnvironmentLiveRequester = (
  taskId: string,
  sessionId?: string | null,
) => Promise<TaskEnvironmentLiveResponse>;

type EnvironmentLiveSubscriptionOptions = {
  active?: boolean;
  sessionId?: string | null;
};

type Entry = {
  owner: object | null;
  taskId: string;
  sessionId: string | null;
  snapshot: EnvironmentLiveSnapshot;
  consumers: Map<symbol, boolean>;
  listeners: Map<symbol, () => void>;
  timer: ReturnType<typeof setInterval> | null;
  intervalMs: number | null;
  request: Promise<void> | null;
  generation: number;
  refreshAfterRequest: boolean;
};

const EMPTY_SNAPSHOT: EnvironmentLiveSnapshot = {
  response: null,
  loading: false,
  notFound: false,
};
const ACTIVE_INTERVAL_MS = 3000;
const BACKGROUND_INTERVAL_MS = 30_000;

type Registry = {
  requester: EnvironmentLiveRequester;
  fallbackEntries: Map<string, Entry>;
  storeEntries: WeakMap<object, Map<string, Entry>>;
  mountedEntries: Set<Entry>;
  visibilityHandler: (() => void) | null;
};

function entriesFor(registry: Registry, owner: object | null, create: boolean) {
  if (!owner) return registry.fallbackEntries;
  const existing = registry.storeEntries.get(owner);
  if (existing || !create) return existing;
  const entries = new Map<string, Entry>();
  registry.storeEntries.set(owner, entries);
  return entries;
}

function resourceKey(taskId: string, sessionId?: string | null) {
  return JSON.stringify([taskId, sessionId ?? ""]);
}

function getEntry(
  registry: Registry,
  owner: object | null,
  taskId: string,
  sessionId?: string | null,
) {
  return entriesFor(registry, owner, false)?.get(resourceKey(taskId, sessionId));
}

function createEntry(
  registry: Registry,
  owner: object | null,
  taskId: string,
  sessionId?: string | null,
): Entry {
  const entry: Entry = {
    owner,
    taskId,
    sessionId: sessionId ?? null,
    snapshot: EMPTY_SNAPSHOT,
    consumers: new Map(),
    listeners: new Map(),
    timer: null,
    intervalMs: null,
    request: null,
    generation: 0,
    refreshAfterRequest: false,
  };
  entriesFor(registry, owner, true)!.set(resourceKey(taskId, sessionId), entry);
  return entry;
}

function entryFor(
  registry: Registry,
  owner: object | null,
  taskId: string,
  sessionId?: string | null,
): Entry {
  return (
    getEntry(registry, owner, taskId, sessionId) ?? createEntry(registry, owner, taskId, sessionId)
  );
}

function setSnapshot(entry: Entry, snapshot: EnvironmentLiveSnapshot): void {
  entry.snapshot = snapshot;
  entry.listeners.forEach((listener) => listener());
}

function stopTimer(entry: Entry): void {
  if (entry.timer !== null) clearInterval(entry.timer);
  entry.timer = null;
  entry.intervalMs = null;
}

function isDocumentHidden(): boolean {
  return typeof document !== "undefined" && document.visibilityState === "hidden";
}

function syncMountedEntry(registry: Registry, entry: Entry): void {
  if (entry.consumers.size > 0) {
    registry.mountedEntries.add(entry);
    if (!registry.visibilityHandler && typeof document !== "undefined") {
      registry.visibilityHandler = () => {
        if (document.visibilityState !== "visible") return;
        for (const mounted of registry.mountedEntries) {
          void loadEntry(registry, mounted);
        }
      };
      document.addEventListener("visibilitychange", registry.visibilityHandler);
    }
    return;
  }
  registry.mountedEntries.delete(entry);
  if (
    registry.mountedEntries.size === 0 &&
    registry.visibilityHandler &&
    typeof document !== "undefined"
  ) {
    document.removeEventListener("visibilitychange", registry.visibilityHandler);
    registry.visibilityHandler = null;
  }
}

function retireIfUnused(registry: Registry, entry: Entry): void {
  if (entry.consumers.size !== 0 || entry.request) return;
  const entries = entriesFor(registry, entry.owner, false);
  const key = resourceKey(entry.taskId, entry.sessionId);
  if (entries?.get(key) === entry) entries.delete(key);
}

function updateTimer(registry: Registry, entry: Entry): void {
  if (entry.consumers.size === 0) {
    stopTimer(entry);
    return;
  }
  const sampleSeconds = entry.snapshot.response?.remote_metrics?.interval_seconds;
  const activeMs =
    sampleSeconds && sampleSeconds >= 1
      ? Math.min(ACTIVE_INTERVAL_MS, sampleSeconds * 1000)
      : ACTIVE_INTERVAL_MS;
  const intervalMs = [...entry.consumers.values()].some(Boolean)
    ? activeMs
    : BACKGROUND_INTERVAL_MS;
  if (entry.intervalMs === intervalMs && entry.timer !== null) return;
  stopTimer(entry);
  entry.intervalMs = intervalMs;
  entry.timer = setInterval(() => {
    if (isDocumentHidden()) return;
    void loadEntry(registry, entry);
  }, intervalMs);
}

function loadEntry(registry: Registry, entry: Entry): Promise<void> {
  if (entry.request) return entry.request;
  const generation = entry.generation;
  setSnapshot(entry, { ...entry.snapshot, loading: true });
  const request = (
    entry.sessionId
      ? registry.requester(entry.taskId, entry.sessionId)
      : registry.requester(entry.taskId)
  )
    .then(
      (response) => {
        if (generation === entry.generation) {
          setSnapshot(entry, { response, loading: false, notFound: false });
          updateTimer(registry, entry);
        }
      },
      (error: unknown) => {
        if (generation !== entry.generation) return;
        if (error instanceof ApiError && error.status === 404) {
          setSnapshot(entry, { response: null, loading: false, notFound: true });
          return;
        }
        setSnapshot(entry, { ...entry.snapshot, loading: false });
      },
    )
    .finally(() => {
      if (entry.request === request) entry.request = null;
      if (entry.refreshAfterRequest && entry.consumers.size > 0) {
        entry.refreshAfterRequest = false;
        void loadEntry(registry, entry);
        return;
      }
      retireIfUnused(registry, entry);
    });
  entry.request = request;
  return request;
}

/** Shares raw task-environment reads within one store and task identity. */
export function createEnvironmentLiveResource(
  requester: EnvironmentLiveRequester = (taskId, sessionId) =>
    fetchTaskEnvironmentLive(taskId, sessionId),
) {
  const registry: Registry = {
    requester,
    fallbackEntries: new Map(),
    storeEntries: new WeakMap(),
    mountedEntries: new Set(),
    visibilityHandler: null,
  };
  return {
    getSnapshot(
      owner: object | null,
      taskId: string | null | undefined,
      sessionId?: string | null,
    ): EnvironmentLiveSnapshot {
      if (!taskId) return EMPTY_SNAPSHOT;
      return getEntry(registry, owner, taskId, sessionId)?.snapshot ?? EMPTY_SNAPSHOT;
    },
    subscribe(
      owner: object | null,
      taskId: string,
      consumerId: symbol,
      listener: () => void,
      options: EnvironmentLiveSubscriptionOptions = {},
    ) {
      const { active = false, sessionId } = options;
      const entry = entryFor(registry, owner, taskId, sessionId);
      entry.consumers.set(consumerId, active);
      entry.listeners.set(consumerId, listener);
      syncMountedEntry(registry, entry);
      updateTimer(registry, entry);
      if (!entry.snapshot.response && !entry.snapshot.notFound && !entry.request) {
        void loadEntry(registry, entry);
      }
      return () => {
        entry.consumers.delete(consumerId);
        entry.listeners.delete(consumerId);
        syncMountedEntry(registry, entry);
        updateTimer(registry, entry);
        retireIfUnused(registry, entry);
      };
    },
    setActive(
      owner: object | null,
      taskId: string,
      consumerId: symbol,
      active: boolean,
      sessionId?: string | null,
    ): void {
      const entry = getEntry(registry, owner, taskId, sessionId);
      if (!entry || !entry.consumers.has(consumerId)) return;
      entry.consumers.set(consumerId, active);
      updateTimer(registry, entry);
    },
    refresh(
      owner: object | null,
      taskId: string | null | undefined,
      sessionId?: string | null,
    ): Promise<void> {
      if (!taskId) return Promise.resolve();
      const entry = getEntry(registry, owner, taskId, sessionId);
      return entry ? loadEntry(registry, entry) : Promise.resolve();
    },
    invalidate(
      owner: object | null,
      taskId: string | null | undefined,
      sessionId?: string | null,
    ): void {
      if (!taskId) return;
      const entry = getEntry(registry, owner, taskId, sessionId);
      if (!entry) return;
      entry.generation += 1;
      setSnapshot(entry, EMPTY_SNAPSHOT);
      if (entry.request) {
        entry.refreshAfterRequest = true;
      } else if (entry.consumers.size > 0) {
        void loadEntry(registry, entry);
      }
    },
  };
}

export const environmentLiveResource = createEnvironmentLiveResource();
