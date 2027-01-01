import { getMetricsHistory, sessionHistoryKey } from "@/lib/system-metric-history";
import { setWebSocketClient } from "@/lib/ws/connection";
import { afterEach, describe, expect, it } from "vitest";
import { createAppStore } from "@/lib/state/store";
import { SYSTEM_AGENT_RUNTIME_STATUS_CHANGED } from "@/lib/types/backend";
import type { AgentRuntimeAvailability } from "@/lib/types/agent-runtime";
import { registerSystemEventsHandlers } from "./system-events";

const unavailable: AgentRuntimeAvailability = {
  status: "unavailable",
  reason: "agentctl_exited",
  occurred_at: "2026-08-08T14:22:52Z",
};

const available: AgentRuntimeAvailability = { status: "available" };

describe("registerSystemEventsHandlers", () => {
  it("bumps the storage revision when analysis progress is published", () => {
    const store = createAppStore();
    const handlers = registerSystemEventsHandlers(store);

    handlers["system.storage.analysis.updated"]?.({
      type: "notification",
      action: "system.storage.analysis.updated",
      payload: { generation: 4, state: "scanning" },
    });

    expect(store.getState().system.storage.analysisRevision).toBe(1);
  });

  it("replaces the complete runtime snapshot without touching domain state", () => {
    const store = createAppStore({
      agentRuntime: unavailable,
      tasks: {
        activeTaskId: "task-1",
        activeSessionId: null,
        pinnedSessionId: null,
        lastSessionByTaskId: {},
        resumeSkippedSessionIds: {},
      },
    });
    const handlers = registerSystemEventsHandlers(store);

    handlers[SYSTEM_AGENT_RUNTIME_STATUS_CHANGED]?.({
      type: "notification",
      action: SYSTEM_AGENT_RUNTIME_STATUS_CHANGED,
      payload: available,
    });

    expect(store.getState().agentRuntime).toEqual(available);
    expect(store.getState().tasks.activeTaskId).toBe("task-1");
  });

  it("does not infer recovery from a connection status update", () => {
    const store = createAppStore({ agentRuntime: unavailable });

    store.getState().setConnectionStatus("connected");
    store.getState().setConnectionIssueSeverity("none");

    expect(store.getState().agentRuntime).toEqual(unavailable);
  });

  it("ignores an older runtime WebSocket snapshot from the same boot", () => {
    const current: AgentRuntimeAvailability = {
      status: "recovering",
      boot_id: "boot-1",
      runtime_epoch: 5,
      revision: 8,
    };
    const store = createAppStore({ agentRuntime: current });
    const handlers = registerSystemEventsHandlers(store);

    handlers[SYSTEM_AGENT_RUNTIME_STATUS_CHANGED]?.({
      type: "notification",
      action: SYSTEM_AGENT_RUNTIME_STATUS_CHANGED,
      payload: { ...current, status: "unavailable", revision: 7 },
    });

    expect(store.getState().agentRuntime).toEqual(current);
  });
});

it("records accepted machine samples without retaining rejected frames", () => {
  const store = createAppStore();
  const handlers = registerSystemEventsHandlers(store);
  const emit = (timestamp: string, value: number) =>
    handlers["system.metrics.updated"]?.({
      type: "notification",
      action: "system.metrics.updated",
      payload: {
        timestamp,
        interval_seconds: 1,
        sources: [
          {
            id: "host",
            kind: "backend",
            label: "Host",
            metrics: [{ id: "cpu_percent", label: "CPU", available: true, value }],
          },
        ],
      },
    });
  const timestamp = "2026-12-29T17:00:02Z";
  emit(timestamp, 20);
  emit("2026-12-29T17:00:01Z", 50);
  expect(getMetricsHistory(store).series(null, "cpu", Date.parse(timestamp), 60_000, 30)).toEqual([
    { time: Date.parse(timestamp), value: 20 },
  ]);
  store.getState().clearAuthenticated();
  expect(getMetricsHistory(store).allocatedBytes).toBe(0);
});

afterEach(() => setWebSocketClient(null));

it("forgets released session history and restores it from a new reply", () => {
  const store = createAppStore();
  const handlers = registerSystemEventsHandlers(store);
  handlers["system.metrics.history"]?.({
    type: "notification",
    action: "system.metrics.history",
    payload: {
      interval_seconds: 5,
      samples: [
        { time: 5_000, cpu: 12, memory: 30 },
        { time: 10_000, cpu: 14, memory: 31 },
      ],
    },
  });
  expect(getMetricsHistory(store).series(null, "cpu", 10_000, 60_000, 100)).toHaveLength(2);

  const demanded = new Set(["s1"]);
  setWebSocketClient({
    resources: { has: (sessionId: string) => demanded.has(sessionId) },
  } as never);
  handlers["system.resources.history"]?.({
    type: "notification",
    action: "system.resources.history",
    payload: {
      histories: [
        {
          session_id: "s1",
          execution_id: "exec-1",
          interval_seconds: 5,
          samples: [{ time: 5_000, cpu: 0.5, memory: 1024 }],
        },
        {
          session_id: "s2",
          execution_id: "exec-2",
          interval_seconds: 5,
          samples: [{ time: 5_000, cpu: 1, memory: 2048 }],
        },
      ],
    },
  });
  expect(
    getMetricsHistory(store).series(sessionHistoryKey("s1", "exec-1"), "cpu", 5_000, 60_000, 30),
  ).toEqual([{ time: 5_000, value: 0.5 }]);
  expect(
    getMetricsHistory(store).series(sessionHistoryKey("s2", "exec-2"), "cpu", 5_000, 60_000, 30),
  ).toEqual([]);

  demanded.delete("s1");
  handlers["system.resources.released"]?.({
    type: "notification",
    action: "system.resources.released",
    payload: { session_ids: ["s1"] },
  });
  expect(
    getMetricsHistory(store).series(sessionHistoryKey("s1", "exec-1"), "cpu", 5_000, 60_000, 30),
  ).toEqual([]);

  demanded.add("s1");
  handlers["system.resources.history"]?.({
    type: "notification",
    action: "system.resources.history",
    payload: {
      histories: [
        {
          session_id: "s1",
          execution_id: "exec-1",
          interval_seconds: 5,
          samples: [{ time: 10_000, cpu: 1.5, memory: 1500 }],
        },
      ],
    },
  });
  expect(
    getMetricsHistory(store).series(sessionHistoryKey("s1", "exec-1"), "cpu", 10_000, 60_000, 30),
  ).toEqual([{ time: 10_000, value: 1.5 }]);

  store.getState().clearAuthenticated();
  handlers["system.metrics.history"]?.({
    type: "notification",
    action: "system.metrics.history",
    payload: { interval_seconds: 5, samples: [{ time: 15_000, cpu: 50 }] },
  });
  expect(getMetricsHistory(store).allocatedBytes).toBe(0);
});
