import { createRemoteExecutorStatusRefresh } from "./remote-executor-status-refresh";
import { getKubernetesTaskSession } from "@/lib/api/domains/kubernetes-api";
import { t } from "@/lib/i18n";
import type { KubernetesSession } from "@/lib/types/http-kubernetes";
import { getWebSocketClient, onNextWebSocketStatus } from "@/lib/ws/connection";
import { isWebSocketRequestTimeoutError } from "@/lib/ws/request-error";

export type RemoteExecutorStatusData = {
  state?: string;
  error?: string;
  shutdown_confirmed?: boolean;
  is_agent_running?: boolean;
  remote_name?: string;
  remote_state?: string;
  sandbox_state?: string;
  session_state?: string;
  remote_created_at?: string;
  remote_checked_at?: string;
  remote_status_error?: string;
  remote_restarts?: number;
  remote_workspace_kind?: string;
};

export type RemoteExecutorStatusRequest = {
  executorId?: string | null;
  executorType?: string | null;
  taskId: string;
  sessionId: string;
};

export type RemoteExecutorStatusSnapshot = {
  status: RemoteExecutorStatusData | null;
  loading: boolean;
  readFailed?: boolean;
};

type Requester = (request: RemoteExecutorStatusRequest) => Promise<RemoteExecutorStatusData> | null;

type Entry = {
  request?: RemoteExecutorStatusRequest;
  snapshot: RemoteExecutorStatusSnapshot;
  promise: Promise<RemoteExecutorStatusSnapshot> | null;
  listeners: Set<() => void>;
  reuseUntil: number;
  retries: number;
  retriedTimeout: boolean;
  lastUsed: number;
};

const EMPTY_SNAPSHOT: RemoteExecutorStatusSnapshot = { status: null, loading: false };
const SUCCESS_FRESHNESS_MS = 90_000;
const SSH_RETRY_DELAY_MS = 1_500;
const SSH_RETRY_LIMIT = 3;
const MAX_ENTRIES = 128;

function projectKubernetesStatus(session: KubernetesSession | null): RemoteExecutorStatusData {
  return {
    remote_name: session?.pod_name,
    ...(session?.workload_type === "sandbox"
      ? { sandbox_state: session.sandbox_state ?? "unknown", session_state: session.session_state }
      : {}),
    remote_state: session?.container_state ?? session?.pod_phase ?? "missing",
    remote_created_at: session?.created_at,
    remote_checked_at: new Date().toISOString(),
    remote_status_error: session?.failure_reason,
    remote_restarts: session?.restarts,
    remote_workspace_kind: session?.workspace_kind,
  };
}

function statusError(): RemoteExecutorStatusData {
  return {
    remote_checked_at: new Date().toISOString(),
    remote_status_error: t("task:remoteExecutorStatusUnavailable"),
  };
}

function publicRemoteStatus(
  request: RemoteExecutorStatusRequest,
  status: RemoteExecutorStatusData,
): RemoteExecutorStatusData {
  if (request.executorType === "k8s" || !status.remote_status_error) return status;
  return {
    ...status,
    remote_status_error: t("task:remoteExecutorStatusUnavailable"),
  };
}

function requestRemoteStatus(
  request: RemoteExecutorStatusRequest,
): Promise<RemoteExecutorStatusData> | null {
  const { executorId, executorType, taskId, sessionId } = request;
  if (executorType === "k8s" && executorId) {
    return getKubernetesTaskSession(executorId, taskId, sessionId).then(projectKubernetesStatus);
  }
  const client = getWebSocketClient();
  if (client?.getStatus() !== "connected") return null;
  return client.request<RemoteExecutorStatusData>(
    "task.session.status",
    { task_id: taskId, session_id: sessionId },
    10000,
  );
}

export function remoteExecutorStatusScope(request: RemoteExecutorStatusRequest): string {
  return JSON.stringify([
    request.executorType ?? "",
    request.executorType === "sprites" ? "" : (request.executorId ?? ""),
    request.taskId,
    request.sessionId,
  ]);
}

export function isValidRemoteExecutorStatusRequest(request: RemoteExecutorStatusRequest): boolean {
  if (!request.taskId || !request.sessionId) return false;
  return request.executorType !== "k8s" || Boolean(request.executorId);
}

function notify(entry: Entry): void {
  entry.listeners.forEach((listener) => listener());
}

function isPendingSSHLaunch(status: RemoteExecutorStatusData): boolean {
  return (
    !status.shutdown_confirmed &&
    !status.remote_state &&
    !status.remote_checked_at &&
    !status.remote_status_error &&
    ["CREATED", "STARTING", "RUNNING"].includes(status.state ?? "")
  );
}

function retrySSH(entry: Entry, timeout: boolean): number | undefined {
  if (entry.retries >= SSH_RETRY_LIMIT || (timeout && entry.retriedTimeout)) return;
  entry.retries++;
  if (timeout) entry.retriedTimeout = true;
  entry.reuseUntil = Date.now() + SSH_RETRY_DELAY_MS;
  return SSH_RETRY_DELAY_MS;
}

function applyResult(
  entry: Entry,
  request: RemoteExecutorStatusRequest,
  status: RemoteExecutorStatusData | null,
  error?: unknown,
): number | undefined {
  const ssh = request.executorType === "ssh";
  entry.reuseUntil = 0;
  if (!status || (ssh && status.error)) {
    entry.snapshot = ssh
      ? { status: null, loading: false, readFailed: true }
      : { status: statusError(), loading: false };
    if (ssh && isWebSocketRequestTimeoutError(error)) return retrySSH(entry, true);
    return;
  }
  if (ssh && isPendingSSHLaunch(status)) {
    const delay = retrySSH(entry, false);
    entry.snapshot = { status, loading: delay !== undefined };
    return delay;
  }
  entry.snapshot = { status: publicRemoteStatus(request, status), loading: false };
  if (!status.remote_status_error) entry.reuseUntil = Date.now() + SUCCESS_FRESHNESS_MS;
  if (ssh && (status.remote_state || status.remote_checked_at || status.remote_status_error)) {
    entry.retries = 0;
    entry.retriedTimeout = false;
  }
}

function prune(entries: Map<string, Entry>, current: Entry): void {
  if (entries.size <= MAX_ENTRIES) return;
  const candidates = [...entries.entries()]
    .filter(([, entry]) => entry !== current && !entry.promise && entry.listeners.size === 0)
    .sort((left, right) => left[1].lastUsed - right[1].lastUsed);
  for (const [scope] of candidates) {
    if (entries.size <= MAX_ENTRIES) break;
    entries.delete(scope);
  }
}

function createEntry(): Entry {
  return {
    snapshot: EMPTY_SNAPSHOT,
    promise: null,
    listeners: new Set(),
    reuseUntil: 0,
    retries: 0,
    retriedTimeout: false,
    lastUsed: 0,
  };
}

function publishSprite(
  entry: Entry,
  request: RemoteExecutorStatusRequest,
  status: RemoteExecutorStatusData,
) {
  entry.request = request;
  // A completed focus check supersedes any hover poll started before it.
  entry.promise = null;
  const {
    shutdown_confirmed,
    is_agent_running,
    remote_name,
    remote_state,
    remote_checked_at,
    remote_created_at,
    remote_status_error,
  } = status;
  entry.snapshot = {
    status: publicRemoteStatus(request, {
      shutdown_confirmed,
      is_agent_running,
      remote_name,
      remote_state,
      remote_checked_at,
      remote_created_at,
      remote_status_error,
    }),
    loading: false,
  };
  entry.reuseUntil = remote_status_error ? 0 : Date.now() + SUCCESS_FRESHNESS_MS;
  notify(entry);
}

/** Remembers scopes whose read was skipped and releases them on the next connection status. */
function createSkippedReads(release: (scope: string) => void) {
  const scopes = new Set<string>();
  let stopObserving: (() => void) | undefined;
  return {
    add(scope: string) {
      if (scopes.size === 0) {
        stopObserving = onNextWebSocketStatus(() => {
          const skipped = [...scopes];
          scopes.clear();
          skipped.forEach(release);
        });
      }
      scopes.add(scope);
    },
    delete(scope: string) {
      if (scopes.delete(scope) && scopes.size === 0) stopObserving?.();
    },
  };
}

/** Nothing has failed while the socket is opening: the page can render before it does. */
function publishConnecting(entry: Entry): boolean {
  if (getWebSocketClient()?.getStatus() !== "connecting") return false;
  entry.snapshot = { ...entry.snapshot, loading: true };
  notify(entry);
  return true;
}

export function createRemoteExecutorStatusResource(requester: Requester = requestRemoteStatus) {
  const entries = new Map<string, Entry>();
  let usageCounter = 0;
  const refresh = createRemoteExecutorStatusRefresh(SUCCESS_FRESHNESS_MS);
  // The scheduler waits for a visible document before it reads a released scope.
  const skippedReads = createSkippedReads((scope) => refresh.settled(scope, 0));

  function touch(entry: Entry): void {
    entry.lastUsed = ++usageCounter;
  }

  function entryFor(scope: string): Entry {
    const entry = entries.get(scope) ?? createEntry();
    entries.set(scope, entry);
    touch(entry);
    return entry;
  }

  function load(
    request: RemoteExecutorStatusRequest,
    force = false,
  ): Promise<RemoteExecutorStatusSnapshot> | null {
    if (!isValidRemoteExecutorStatusRequest(request)) return null;
    const scope = remoteExecutorStatusScope(request);
    const entry = entryFor(scope);
    entry.request = request;
    if (entry.listeners.size) activate(scope, entry);
    if (entry.promise) return entry.promise;
    // A new subscriber shares both fresh checks and the wait for a scheduled retry.
    if (!force && Date.now() < entry.reuseUntil) {
      return Promise.resolve(entry.snapshot);
    }
    function settle(status: RemoteExecutorStatusData | null, error?: unknown) {
      const delay = applyResult(entry, request, status, error);
      touch(entry);
      refresh.settled(scope, delay);
      notify(entry);
      prune(entries, entry);
      return entry.snapshot;
    }

    const pending = requester(request);
    if (!pending) {
      if (entry.listeners.size) skippedReads.add(scope);
      if (publishConnecting(entry)) refresh.settled(scope);
      else settle(null);
      prune(entries, entry);
      return null;
    }
    function finish(
      status: RemoteExecutorStatusData | null,
      error?: unknown,
    ): RemoteExecutorStatusSnapshot {
      if (entry.promise !== promise) return entry.snapshot;
      entry.promise = null;
      return settle(status, error);
    }
    const promise = pending.then(
      (status) => finish(status),
      (error: unknown) => finish(null, error),
    );
    entry.promise = promise;
    entry.snapshot = { ...entry.snapshot, loading: true };
    notify(entry);
    return promise;
  }

  function activate(scope: string, entry: Entry) {
    if (!entry.request) return;
    const request = entry.request;
    const due = entry.reuseUntil || Date.now() + SUCCESS_FRESHNESS_MS;
    refresh.activate(scope, () => void load(request, true), due);
  }

  return {
    publishSpriteStatus(taskId: string, sessionId: string, status: RemoteExecutorStatusData) {
      const request = { taskId, sessionId, executorType: "sprites" };
      const scope = remoteExecutorStatusScope(request);
      const entry = entryFor(scope);
      publishSprite(entry, request, status);
      prune(entries, entry);
      refresh.settled(scope);
    },
    getSnapshot(scope: string): RemoteExecutorStatusSnapshot {
      if (!scope) return EMPTY_SNAPSHOT;
      const entry = entries.get(scope);
      if (!entry) return EMPTY_SNAPSHOT;
      touch(entry);
      return entry.snapshot;
    },
    load,
    subscribe(scope: string, listener: () => void): () => void {
      if (!scope) return () => undefined;
      const entry = entryFor(scope);
      entry.listeners.add(listener);
      activate(scope, entry);
      return () => {
        entry.listeners.delete(listener);
        if (entry.listeners.size) return;
        refresh.deactivate(scope);
        skippedReads.delete(scope);
        prune(entries, entry);
      };
    },
  };
}

export const remoteExecutorStatusResource = createRemoteExecutorStatusResource();
