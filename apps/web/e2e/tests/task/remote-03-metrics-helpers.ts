import { expect, type Page, type Route } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";
import type {
  RemoteExecutionMetricsSnapshot,
  TaskEnvironmentLiveResponse,
} from "../../../lib/api/domains/task-environment-api";
import type { SystemMetricsSnapshot } from "../../../lib/types/system";

export type MetricsTaskFixture = {
  taskId: string;
  sessionId: string;
};

export type MetricsTraceEvent = {
  at: string;
  type:
    | "socket-action"
    | "snapshot"
    | "dropped-backend-snapshot"
    | "ui-transition"
    | "scoped-environment-response"
    | "scoped-session-response";
  action?: string;
  label?: string;
  timestamp?: string;
  sourceIdentities?: Array<{ taskId?: string; sessionId?: string; executionId?: string }>;
  scopeIdentity?: { taskId: string; sessionId: string; executionId?: string };
  globalMachineFacts?: boolean;
  scopedMachineFacts?: boolean;
};

export type MetricsDomTraceEvent = {
  at: string;
  surface: string;
  labels: string[];
  text: string;
  connectionStatus: string | null;
};

export type ControlledMetricsSocket = {
  events: MetricsTraceEvent[];
  publish: (label: string, snapshot: SystemMetricsSnapshot) => Promise<void>;
  mark: (label: string) => void;
  setRemoteRuntime: (sessionId: string, executionId: string) => void;
  waitForConnection: () => Promise<void>;
  disconnect: () => void;
  allowReconnect: () => Promise<void>;
  countAction: (action: string) => number;
};

export type RemoteEnvironmentFixture = {
  taskId: string;
  sessionId: string;
  executionId: string;
  remoteMetrics: RemoteExecutionMetricsSnapshot | null;
};

export async function createMetricsTask(
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
): Promise<MetricsTaskFixture> {
  const task = await apiClient.createTask(seedData.workspaceId, title, {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
    agent_profile_id: seedData.agentProfileId,
    executor_profile_id: seedData.worktreeExecutorProfileId,
    repository_ids: [seedData.repositoryId],
    prepare_session: true,
  });
  let sessionId = task.session_id ?? "";
  if (!sessionId) {
    const { sessions } = await apiClient.listTaskSessions(task.id);
    sessionId = sessions.find((session) => session.is_primary)?.id ?? sessions[0]?.id ?? "";
  }
  if (!sessionId) throw new Error(`Prepared metrics task ${task.id} has no session`);
  return { taskId: task.id, sessionId };
}

export async function selectMetricsSession(
  page: Page,
  fixture: MetricsTaskFixture,
  runtime: "standalone" | "sprites",
  executionId: string,
): Promise<void> {
  await page.waitForFunction(
    (sessionId) =>
      Boolean(
        (
          window as Window & {
            __KANDEV_E2E_STORE__?: {
              getState: () => { taskSessions: { items: Record<string, unknown> } };
            };
          }
        ).__KANDEV_E2E_STORE__?.getState().taskSessions.items[sessionId],
      ),
    fixture.sessionId,
  );
  await page.evaluate(
    ({ taskId, sessionId, runtime, executionId, recoverySummary }) => {
      const store = (
        window as Window & {
          __KANDEV_E2E_STORE__?: {
            getState: () => unknown;
            setState: (
              updater: (state: {
                tasks: { activeTaskId: string | null; activeSessionId: string | null };
                taskSessions: { items: Record<string, Record<string, unknown>> };
              }) => void,
            ) => void;
          };
        }
      ).__KANDEV_E2E_STORE__;
      if (!store) throw new Error("E2E store bridge is unavailable");
      store.setState((state) => {
        const session = state.taskSessions.items[sessionId];
        if (!session) throw new Error(`Session ${sessionId} is not loaded`);
        state.tasks.activeTaskId = taskId;
        state.tasks.activeSessionId = sessionId;
        state.taskSessions.items[sessionId] = {
          ...session,
          task_id: taskId,
          execution_runtime: runtime,
          agent_execution_id: executionId,
          recovery_summary: recoverySummary,
        };
      });
    },
    {
      ...fixture,
      runtime,
      executionId,
      recoverySummary: connectedSummary(fixture.taskId, fixture.sessionId),
    },
  );
  await expect
    .poll(() =>
      page.evaluate((sessionId) => {
        const store = (
          window as Window & {
            __KANDEV_E2E_STORE__?: {
              getState: () => {
                taskSessions: { items: Record<string, { execution_runtime?: string }> };
              };
            };
          }
        ).__KANDEV_E2E_STORE__;
        return store?.getState().taskSessions.items[sessionId]?.execution_runtime ?? null;
      }, fixture.sessionId),
    )
    .toBe(runtime);
}

export async function installRemoteEnvironmentResponse(
  page: Page,
  fixture: RemoteEnvironmentFixture,
  onResponse?: (response: TaskEnvironmentLiveResponse) => void,
): Promise<void> {
  await page.route(`**/api/v1/tasks/${fixture.taskId}/environment/live*`, async (route) => {
    const url = new URL(route.request().url());
    if (url.searchParams.get("session_id") !== fixture.sessionId) {
      await route.continue();
      return;
    }
    const environment: TaskEnvironmentLiveResponse["environment"] = {
      id: `environment-${fixture.taskId}`,
      task_id: fixture.taskId,
      repository_id: "controlled-metrics-fixture",
      executor_type: "sprites",
      executor_id: "controlled-sprites",
      executor_profile_id: "controlled-sprites-profile",
      agent_execution_id: fixture.executionId,
      control_port: 0,
      status: "ready",
      created_at: "2026-12-18T00:00:00Z",
    };
    const response: TaskEnvironmentLiveResponse = {
      environment,
      remote_metrics: fixture.remoteMetrics ?? undefined,
    };
    onResponse?.(response);
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify(response),
    });
  });
}

export async function installRemoteSessionStateResponse(
  page: Page,
  fixture: RemoteEnvironmentFixture,
  executionId: string,
  onResponse?: () => void,
): Promise<void> {
  const rewrite = async (route: Route) => {
    const response = await route.fetch();
    const contentType = response.headers()["content-type"] ?? "";
    if (response.status() < 200 || response.status() >= 300 || !contentType.includes("json")) {
      await route.fulfill({ response });
      return;
    }
    const payload = await response.json();
    const rewritten = rewriteSessionPayload(payload, fixture.sessionId, executionId);
    if (JSON.stringify(rewritten) !== JSON.stringify(payload)) onResponse?.();
    await route.fulfill({
      response,
      headers: { ...response.headers(), "cache-control": "no-store" },
      body: JSON.stringify(rewritten),
    });
  };
  await page.route(`**/api/v1/tasks/${fixture.taskId}/sessions*`, rewrite);
  await page.route(`**/api/v1/task-sessions/${fixture.sessionId}`, rewrite);
}

function rewriteSessionPayload(value: unknown, sessionId: string, executionId: string): unknown {
  if (Array.isArray(value)) {
    return value.map((item) => rewriteSessionPayload(item, sessionId, executionId));
  }
  if (!value || typeof value !== "object") return value;
  const record = value as Record<string, unknown>;
  const rewritten = Object.fromEntries(
    Object.entries(record).map(([key, item]) => [
      key,
      rewriteSessionPayload(item, sessionId, executionId),
    ]),
  );
  if (record.id !== sessionId) return rewritten;
  return {
    ...rewritten,
    agent_execution_id: executionId,
    execution_runtime: "sprites",
  };
}

export async function installMetricsDomTrace(page: Page): Promise<void> {
  const runId = `${Date.now()}-${Math.random()}`;
  await page.addInitScript((traceRunId) => {
    const traceWindow = window as Window & {
      __KANDEV_METRICS_DOM_TRACE__?: MetricsDomTraceEvent[];
    };
    const storageKey = "__KANDEV_METRICS_DOM_TRACE__";
    let trace: MetricsDomTraceEvent[] = [];
    try {
      const stored = sessionStorage.getItem(storageKey);
      if (stored) {
        const parsed = JSON.parse(stored) as {
          runId?: string;
          events?: MetricsDomTraceEvent[];
        };
        if (parsed.runId === traceRunId && Array.isArray(parsed.events)) {
          trace = parsed.events;
        }
      }
    } catch {
      trace = [];
    }
    traceWindow.__KANDEV_METRICS_DOM_TRACE__ = trace;
    const surfaceSelector = [
      '[data-testid="app-status-metrics"]',
      '[data-testid="remote-resource-metrics"]',
      '[data-testid="remote-continuity-facts"]',
      '[data-testid="app-status-drawer"]',
      '[data-testid="executor-settings-popover"]',
      '[data-testid="executor-settings-drawer"]',
    ].join(",");
    function collectChangedSurfaces(records: MutationRecord[]): Set<Element> {
      const surfaces = new Set<Element>();
      for (const record of records) {
        const target =
          record.target instanceof Element ? record.target : record.target.parentElement;
        const currentSurface = target?.closest(surfaceSelector);
        if (currentSurface) surfaces.add(currentSurface);
        for (const addedNode of record.addedNodes) {
          if (!(addedNode instanceof Element)) continue;
          const addedSurface = addedNode.matches(surfaceSelector)
            ? addedNode
            : addedNode.querySelector(surfaceSelector);
          if (addedSurface) surfaces.add(addedSurface);
        }
      }
      return surfaces;
    }
    const observer = new MutationObserver((records) => {
      const changedSurfaces = collectChangedSurfaces(records);
      const trace = traceWindow.__KANDEV_METRICS_DOM_TRACE__;
      if (!trace) return;
      const connectionStatus =
        (
          window as Window & {
            __KANDEV_E2E_STORE__?: { getState: () => { connection: { status: string } } };
          }
        ).__KANDEV_E2E_STORE__?.getState().connection.status ?? null;
      for (const surface of changedSurfaces) {
        trace.push({
          at: new Date().toISOString(),
          surface: surface.getAttribute("data-testid") ?? "unknown",
          labels: Array.from(surface.querySelectorAll<HTMLElement>("[aria-label]"))
            .map((element) => element.getAttribute("aria-label") ?? "")
            .filter(Boolean),
          text: (surface as HTMLElement).innerText.replace(/\s+/g, " ").trim().slice(0, 500),
          connectionStatus,
        });
      }
      if (trace.length > 1200) trace.splice(0, trace.length - 1200);
      try {
        sessionStorage.setItem(storageKey, JSON.stringify({ runId: traceRunId, events: trace }));
      } catch {
        // The in-memory trace remains useful if browser storage is unavailable.
      }
    });
    observer.observe(document, {
      attributes: true,
      attributeFilter: ["aria-label", "data-state", "data-testid"],
      characterData: true,
      childList: true,
      subtree: true,
    });
  }, runId);
}

export async function readMetricsDomTrace(page: Page): Promise<MetricsDomTraceEvent[]> {
  return page.evaluate(() => {
    return (
      (window as Window & { __KANDEV_METRICS_DOM_TRACE__?: MetricsDomTraceEvent[] })
        .__KANDEV_METRICS_DOM_TRACE__ ?? []
    );
  });
}

export async function installControlledMetricsSocket(page: Page): Promise<ControlledMetricsSocket> {
  const events: MetricsTraceEvent[] = [];
  let send: ((label: string, snapshot: SystemMetricsSnapshot) => void) | null = null;
  let closeSocket: (() => void) | null = null;
  let forceDisconnect = false;
  const remoteRuntimeOverrides = new Map<string, string>();
  await page.routeWebSocket(/\/ws$/, (socket) => {
    if (forceDisconnect) {
      socket.close();
      return;
    }
    const server = socket.connectToServer();
    closeSocket = () => socket.close();
    send = (label, snapshot) => {
      const timestamp = new Date().toISOString();
      events.push({
        at: timestamp,
        type: "snapshot",
        label,
        timestamp: snapshot.timestamp,
        globalMachineFacts: snapshot.sources.some((source) => Boolean(source.machine)),
        sourceIdentities: snapshot.sources.map((source) => ({
          taskId: source.task_id,
          sessionId: source.session_id,
          executionId: source.id,
        })),
      });
      socket.send(
        JSON.stringify({
          type: "notification",
          action: "system.metrics.updated",
          payload: snapshot,
          timestamp,
        }),
      );
    };
    socket.onMessage((data) => {
      const message = parseWsMessage(data);
      if (message?.action) {
        events.push({
          at: new Date().toISOString(),
          type: "socket-action",
          action: message.action,
        });
      }
      server.send(data);
    });
    server.onMessage((data) => {
      const message = parseWsMessage(data);
      if (message?.action === "task.session.status" && message.payload) {
        const payload = message.payload as Record<string, unknown>;
        const executionId = remoteRuntimeOverrides.get(String(payload.session_id ?? ""));
        if (executionId) {
          const remoteStatus = {
            ...message,
            payload: {
              ...payload,
              agent_execution_id: executionId,
              executor_name: "Sprites",
              executor_type: "sprites",
              is_remote_executor: true,
              runtime: "sprites",
            },
          };
          socket.send(JSON.stringify(remoteStatus));
          return;
        }
      }
      if (message?.action === "system.metrics.updated") {
        events.push({
          at: new Date().toISOString(),
          type: "dropped-backend-snapshot",
          action: message.action,
        });
        return;
      }
      socket.send(data);
    });
  });
  return {
    events,
    publish: async (label, snapshot) => {
      if (!send) throw new Error("The controlled metrics WebSocket is not connected");
      send(label, snapshot);
      await page.waitForFunction(
        (expectedTimestamp) =>
          (
            window as Window & {
              __KANDEV_E2E_STORE__?: {
                getState: () => { system: { metrics: SystemMetricsSnapshot | null } };
              };
            }
          ).__KANDEV_E2E_STORE__?.getState().system.metrics?.timestamp === expectedTimestamp,
        snapshot.timestamp,
        { timeout: 5_000 },
      );
    },
    mark: (label) => {
      events.push({ at: new Date().toISOString(), type: "ui-transition", label });
    },
    setRemoteRuntime: (sessionId, executionId) => {
      remoteRuntimeOverrides.set(sessionId, executionId);
      events.push({
        at: new Date().toISOString(),
        type: "ui-transition",
        label: `controlled remote session status configured for ${sessionId}/${executionId}`,
      });
    },
    waitForConnection: async () => {
      await page.waitForFunction(
        () =>
          (
            window as Window & {
              __KANDEV_E2E_STORE__?: { getState: () => { connection: { status: string } } };
            }
          ).__KANDEV_E2E_STORE__?.getState().connection.status === "connected",
        undefined,
        { timeout: 15_000 },
      );
    },
    disconnect: () => {
      forceDisconnect = true;
      closeSocket?.();
    },
    allowReconnect: async () => {
      forceDisconnect = false;
      await page.waitForFunction(
        () =>
          (
            window as Window & {
              __KANDEV_E2E_STORE__?: { getState: () => { connection: { status: string } } };
            }
          ).__KANDEV_E2E_STORE__?.getState().connection.status === "connected",
        undefined,
        { timeout: 30_000 },
      );
    },
    countAction: (action) => events.filter((event) => event.action === action).length,
  };
}

export function makeHostMetrics(timestamp = new Date().toISOString()): SystemMetricsSnapshot {
  return {
    timestamp,
    interval_seconds: 5,
    collect_execution: true,
    sources: [
      {
        id: "kandev-backend",
        label: "Controlled host fixture",
        kind: "backend",
        metrics: [
          metric("cpu_percent", "CPU", 42),
          metric("memory_percent", "Memory", 64),
          metric("disk_percent", "Disk", 12),
        ],
      },
    ],
  };
}

export function makeRemoteMetrics(
  fixture: MetricsTaskFixture,
  executionId: string,
  options: {
    timestamp?: string;
    intervalSeconds?: number;
    cpu?: number;
    cpuAvailable?: boolean;
    memory?: number;
    disk?: number;
    memoryTotalBytes?: number;
    memoryUsedBytes?: number;
    diskTotalBytes?: number;
    diskUsedBytes?: number;
    duplicate?: boolean;
    includeSource?: boolean;
    collectExecution?: boolean;
  } = {},
): SystemMetricsSnapshot {
  const timestamp = options.timestamp ?? new Date().toISOString();
  const source = {
    id: executionId,
    label: "Controlled remote fixture",
    kind: "execution",
    executor_type: "sprites",
    task_id: fixture.taskId,
    session_id: fixture.sessionId,
    observed_at: timestamp,
    metrics: [
      metric("cpu_percent", "CPU", options.cpu ?? 7, undefined, undefined, options.cpuAvailable),
      metric(
        "memory_percent",
        "Memory",
        options.memory ?? 58,
        options.memoryTotalBytes ?? 16_777_216_000,
        options.memoryUsedBytes ?? 9_770_536_960,
      ),
      metric(
        "disk_percent",
        "Disk",
        options.disk ?? 5,
        options.diskTotalBytes ?? 105_226_698_752,
        options.diskUsedBytes ?? 5_046_586_163,
      ),
    ],
  };
  const sources = [
    {
      id: "kandev-backend",
      label: "Controlled host fixture",
      kind: "backend",
      metrics: [
        metric("cpu_percent", "CPU", 42),
        metric("memory_percent", "Memory", 64),
        metric("disk_percent", "Disk", 12),
      ],
    },
    ...(options.includeSource === false ? [] : [source]),
    ...(options.duplicate ? [source] : []),
  ];
  return {
    timestamp,
    interval_seconds: options.intervalSeconds ?? 5,
    collect_execution: options.collectExecution ?? true,
    sources,
  };
}

export function scopedRemoteSnapshot(
  fixture: MetricsTaskFixture,
  executionId: string,
  snapshot: SystemMetricsSnapshot,
  machine: RemoteExecutionMetricsSnapshot["source"]["machine"] | undefined,
): RemoteExecutionMetricsSnapshot {
  const source = snapshot.sources.find((candidate) => candidate.id === executionId);
  if (!source) throw new Error(`No source found for execution ${executionId}`);
  return {
    task_id: fixture.taskId,
    session_id: fixture.sessionId,
    agent_execution_id: executionId,
    timestamp: snapshot.timestamp,
    interval_seconds: snapshot.interval_seconds,
    source: { ...source, ...(machine ? { machine } : {}) },
  };
}

function metric(
  id: string,
  label: string,
  value: number,
  totalBytes?: number,
  usedBytes?: number,
  available?: boolean,
) {
  return {
    id,
    label,
    unit: "%",
    value,
    available: available ?? true,
    ...(totalBytes === undefined ? {} : { total_bytes: totalBytes }),
    ...(usedBytes === undefined ? {} : { used_bytes: usedBytes }),
  };
}

function connectedSummary(taskId: string, sessionId: string) {
  return {
    task_id: taskId,
    session_id: sessionId,
    generation: 1,
    revision: 1,
    workspace_lifetime: "resource",
    output_recovery: "journaled",
    offline_budget_minutes: 15,
    offline_cancellation: "supported",
    connection: "connected",
    history_integrity: "verified",
    turn_disposition: "running",
    safe_action: "none",
  };
}

function parseWsMessage(data: string | Buffer): { action?: string; payload?: unknown } | null {
  if (typeof data !== "string") return null;
  try {
    return JSON.parse(data) as { action?: string; payload?: unknown };
  } catch {
    return null;
  }
}
