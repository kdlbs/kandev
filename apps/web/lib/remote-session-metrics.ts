import { parseStrictRfc3339Timestamp } from "@/lib/utils/strict-timestamp";
import type {
  SystemMetricSample,
  SystemMetricsSnapshot,
  SystemMetricsSource,
} from "@/lib/types/system";

const REMOTE_EXECUTOR_TYPES = new Set([
  "sprites",
  "remote_docker",
  "local_docker",
  "ssh",
  "k8s",
  "plugin_remote",
  "mock_remote",
]);
const HOST_EXECUTOR_TYPES = new Set(["local", "local_pc", "worktree"]);
const REMOTE_RUNTIMES = new Set([
  "docker",
  "remote_docker",
  "sprites",
  "ssh",
  "k8s",
  "plugin_remote",
]);
const HOST_RUNTIMES = new Set(["standalone", "local"]);
const DEFAULT_REMOTE_METRICS = ["cpu_percent", "memory_percent", "disk_percent"];

export type RemoteMetricsUnavailableReason =
  | "waiting"
  | "collection-disabled"
  | "disconnected"
  | "stale"
  | "ambiguous"
  | "runtime-mismatch"
  | "unavailable";

export type RemoteSessionMetricsContext = {
  taskId: string | null | undefined;
  sessionId: string | null | undefined;
  task?: {
    primary_executor_type?: string | null;
    primaryExecutorType?: string | null;
    is_remote_executor?: boolean;
    isRemoteExecutor?: boolean;
  } | null;
  session?: {
    id: string;
    task_id: string;
    execution_runtime?: string | null;
    agent_execution_id?: string;
  } | null;
  connectionStatus: string;
  snapshot: SystemMetricsSnapshot | null;
  now?: number;
};

export type StatusMetricsSelection =
  | { kind: "host"; source: SystemMetricsSource | null }
  | {
      kind: "remote";
      source: SystemMetricsSource | null;
      metrics: SystemMetricSample[];
      unavailableReason: RemoteMetricsUnavailableReason | null;
    }
  | { kind: "unresolved" };

export function selectStatusMetrics(context: RemoteSessionMetricsContext): StatusMetricsSelection {
  const taskId = context.taskId ?? null;
  if (!taskId) return { kind: "host", source: freshHostSource(context.snapshot, context.now) };
  const session = context.session?.id === context.sessionId ? context.session : null;
  const runtime = session?.task_id === taskId ? normalize(session.execution_runtime) : "";
  const kind = resolveSelectionKind(context.task, runtime);
  if (kind === "unresolved") return { kind: "unresolved" };
  if (kind === "host") {
    return { kind: "host", source: freshHostSource(context.snapshot, context.now) };
  }
  return selectRemoteMetrics(context, taskId, session, runtime);
}

function resolveSelectionKind(
  task: RemoteSessionMetricsContext["task"],
  runtime: string,
): "host" | "remote" | "unresolved" {
  if (runtime) return runtimeKind(runtime);
  const taskType = normalize(task?.primary_executor_type ?? task?.primaryExecutorType);
  if (taskType) return executorKind(taskType);
  if (task?.is_remote_executor === true || task?.isRemoteExecutor === true) return "remote";
  if (task?.is_remote_executor === false || task?.isRemoteExecutor === false) return "host";
  return "unresolved";
}

type ReadyRemoteMetricsContext =
  | {
      snapshot: SystemMetricsSnapshot;
      session: NonNullable<RemoteSessionMetricsContext["session"]>;
    }
  | { reason: RemoteMetricsUnavailableReason };

function getReadyRemoteMetricsContext(
  context: RemoteSessionMetricsContext,
  taskId: string,
  session: RemoteSessionMetricsContext["session"] | null,
): ReadyRemoteMetricsContext {
  if (context.connectionStatus !== "connected") return { reason: "disconnected" };
  const snapshot = context.snapshot;
  if (!snapshot) return { reason: "waiting" };
  if (!isFresh(snapshot.timestamp, snapshot.interval_seconds, context.now)) {
    return { reason: "stale" };
  }
  if (snapshot.collect_execution === false) return { reason: "collection-disabled" };
  if (!session || session.task_id !== taskId || !session.agent_execution_id) {
    return { reason: "waiting" };
  }
  return { snapshot, session };
}

function selectRemoteMetrics(
  context: RemoteSessionMetricsContext,
  taskId: string,
  session: RemoteSessionMetricsContext["session"] | null,
  runtime: string,
): StatusMetricsSelection {
  const ids = enabledRemoteMetricIds(context.snapshot);
  const unavailable = (reason: RemoteMetricsUnavailableReason): StatusMetricsSelection => ({
    kind: "remote",
    source: null,
    metrics: placeholderMetrics(ids),
    unavailableReason: reason,
  });

  const ready = getReadyRemoteMetricsContext(context, taskId, session);
  if ("reason" in ready) return unavailable(ready.reason);
  const { snapshot, session: readySession } = ready;

  const matching = snapshot.sources.filter(
    (source) =>
      source.kind === "execution" &&
      source.task_id === taskId &&
      source.session_id === readySession.id &&
      source.id === readySession.agent_execution_id,
  );
  if (matching.length > 1) return unavailable("ambiguous");
  const source = matching[0];
  if (!source) return unavailable("waiting");
  if (runtime && source.executor_type && source.executor_type !== runtime) {
    return unavailable("runtime-mismatch");
  }
  if (source.observed_at && !isFresh(source.observed_at, snapshot.interval_seconds, context.now)) {
    return unavailable("stale");
  }

  const byId = new Map(source.metrics.map((metric) => [metric.id, metric]));
  const metrics = ids.map((id) => {
    const metric = byId.get(id);
    return metric ? { ...metric } : placeholderMetric(id);
  });
  const unavailableMetric = metrics.some(
    (metric) => !metric.available || typeof metric.value !== "number",
  );
  return {
    kind: "remote",
    source,
    metrics,
    unavailableReason: unavailableMetric ? "unavailable" : null,
  };
}

export function selectScopedMachineFacts(
  selection: StatusMetricsSelection,
  remoteSnapshot: ScopedRemoteMetricsSnapshot | null | undefined,
  identity: ScopedMachineFactsIdentity,
  now = Date.now(),
) {
  if (selection.kind !== "remote" || !selection.source) return null;
  if (!remoteSnapshot || !matchesMachineFactsIdentity(remoteSnapshot, identity)) return null;
  if (!isFreshMachineFacts(remoteSnapshot, now)) return null;
  return remoteSnapshot.source.machine ?? null;
}

function matchesMachineFactsIdentity(
  snapshot: ScopedRemoteMetricsSnapshot,
  identity: ScopedMachineFactsIdentity,
) {
  return Boolean(
    identity.taskId &&
    identity.sessionId &&
    identity.executionId &&
    snapshot.task_id === identity.taskId &&
    snapshot.session_id === identity.sessionId &&
    snapshot.agent_execution_id === identity.executionId &&
    snapshot.source.kind === "execution" &&
    snapshot.source.task_id === identity.taskId &&
    snapshot.source.session_id === identity.sessionId &&
    snapshot.source.id === identity.executionId,
  );
}

function isFreshMachineFacts(snapshot: ScopedRemoteMetricsSnapshot, now: number) {
  if (!isFresh(snapshot.timestamp, snapshot.interval_seconds, now)) return false;
  if (snapshot.source.observed_at === undefined) return true;
  return isFresh(snapshot.source.observed_at, snapshot.interval_seconds, now);
}

type ScopedRemoteMetricsSnapshot = {
  task_id: string;
  session_id: string;
  agent_execution_id: string;
  timestamp: string;
  interval_seconds: number;
  source: SystemMetricsSource;
};

type ScopedMachineFactsIdentity = {
  taskId: string | null | undefined;
  sessionId: string | null | undefined;
  executionId: string | undefined;
};

function freshHostSource(snapshot: SystemMetricsSnapshot | null, now?: number) {
  if (!snapshot || !isFresh(snapshot.timestamp, snapshot.interval_seconds, now)) return null;
  return snapshot.sources.find((source) => source.kind === "backend") ?? null;
}

function enabledRemoteMetricIds(snapshot: SystemMetricsSnapshot | null): string[] {
  const host = snapshot?.sources.find((source) => source.kind === "backend");
  return host?.metrics.map((metric) => metric.id) ?? DEFAULT_REMOTE_METRICS;
}

function placeholderMetrics(ids: string[]): SystemMetricSample[] {
  return ids.map(placeholderMetric);
}

function placeholderMetric(id: string): SystemMetricSample {
  return { id, label: id, unit: "%", available: false };
}

function runtimeKind(runtime: string): "host" | "remote" | "unresolved" {
  if (REMOTE_RUNTIMES.has(runtime)) return "remote";
  if (HOST_RUNTIMES.has(runtime)) return "host";
  return "unresolved";
}

export function isRemoteExecutorType(executorType: string | null | undefined): boolean {
  return REMOTE_EXECUTOR_TYPES.has(normalize(executorType));
}

function executorKind(type: string): "host" | "remote" | "unresolved" {
  if (isRemoteExecutorType(type)) return "remote";
  if (HOST_EXECUTOR_TYPES.has(type)) return "host";
  return "unresolved";
}

function normalize(value: string | null | undefined) {
  return value?.trim().toLowerCase() ?? "";
}

function isFresh(timestamp: string, intervalSeconds: number, now = Date.now()) {
  const nanos = parseStrictRfc3339Timestamp(timestamp);
  if (nanos === null || !Number.isFinite(intervalSeconds) || intervalSeconds <= 0) return false;
  const observedAt = Number(nanos / BigInt(1_000_000));
  const age = now - observedAt;
  return age >= -1000 && age <= intervalSeconds * 2000;
}
