import { getMetricsHistory } from "@/lib/system-metric-history";
import { describe, expect, it } from "vitest";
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
