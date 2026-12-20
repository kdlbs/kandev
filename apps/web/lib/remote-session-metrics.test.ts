import { describe, expect, it } from "vitest";
import type { SystemMetricsSnapshot, SystemMetricsSource } from "@/lib/types/system";
import {
  isRemoteExecutorType,
  selectScopedMachineFacts,
  selectStatusMetrics,
} from "./remote-session-metrics";

const TASK_ID = "task-1";
const SESSION_ID = "session-1";
const EXECUTION_ID = "execution-1";
const BACKEND_SOURCE_ID = "kandev-backend";
const TIMESTAMP = "2026-12-18T12:00:00Z";
const now = Date.parse(TIMESTAMP);
const task = { primary_executor_type: "sprites", is_remote_executor: true };
const session = {
  id: SESSION_ID,
  task_id: TASK_ID,
  execution_runtime: "sprites",
  agent_execution_id: EXECUTION_ID,
};

function source(overrides: Partial<SystemMetricsSource> = {}): SystemMetricsSource {
  return {
    id: EXECUTION_ID,
    label: "Private executor label",
    kind: "execution",
    executor_type: "sprites",
    session_id: SESSION_ID,
    task_id: TASK_ID,
    observed_at: TIMESTAMP,
    metrics: [
      { id: "cpu_percent", label: "CPU", unit: "%", value: 0, available: true },
      { id: "memory_percent", label: "Memory", unit: "%", value: 58, available: true },
      { id: "disk_percent", label: "Disk", unit: "%", value: 5, available: true },
    ],
    ...overrides,
  };
}

function snapshot(
  sources: SystemMetricsSource[] = [source()],
  overrides: Partial<SystemMetricsSnapshot> = {},
): SystemMetricsSnapshot {
  return {
    timestamp: TIMESTAMP,
    interval_seconds: 5,
    collect_execution: true,
    sources: [
      {
        id: BACKEND_SOURCE_ID,
        label: "Kandev backend",
        kind: "backend",
        metrics: [
          { id: "cpu_percent", label: "CPU", unit: "%", value: 44, available: true },
          { id: "memory_percent", label: "Memory", unit: "%", value: 62, available: true },
          { id: "disk_percent", label: "Disk", unit: "%", value: 33, available: true },
        ],
      },
      ...sources,
    ],
    ...overrides,
  };
}

function selected(overrides: Partial<Parameters<typeof selectStatusMetrics>[0]> = {}) {
  return selectStatusMetrics({
    taskId: TASK_ID,
    sessionId: SESSION_ID,
    task,
    session,
    connectionStatus: "connected",
    snapshot: snapshot(),
    now,
    ...overrides,
  });
}

describe("remote executor classification", () => {
  it.each([
    "sprites",
    "remote_docker",
    "local_docker",
    "ssh",
    "k8s",
    "plugin_remote",
    "mock_remote",
  ])("classifies %s as a remote runtime", (executorType) => {
    expect(isRemoteExecutorType(executorType)).toBe(true);
  });

  it.each(["local", "local_pc", "worktree", "remote_vps", "", null, undefined])(
    "does not classify %s as a remote runtime",
    (executorType) => {
      expect(isRemoteExecutorType(executorType)).toBe(false);
    },
  );
});

describe("selected remote session metrics", () => {
  it("keeps a diagnostic-only selection without adding disabled percentages", () => {
    const data = snapshot();
    const metrics = [
      { id: "cpu_temp", label: "Temperature", unit: "°C", value: 45, available: true },
    ];
    data.sources[0].metrics = metrics;
    data.sources[1].metrics = metrics;
    expect(selected({ snapshot: data })).toMatchObject({ metrics, unavailableReason: null });
  });

  it("uses only the exact task, session, and execution source and preserves valid zero", () => {
    const result = selected();
    expect(result.kind).toBe("remote");
    if (result.kind !== "remote") throw new Error("expected remote metrics");
    expect(result.source?.id).toBe(EXECUTION_ID);
    expect(result.metrics.map((metric) => metric.id)).toEqual([
      "cpu_percent",
      "memory_percent",
      "disk_percent",
    ]);
    expect(result.metrics[0]).toMatchObject({ available: true, value: 0 });
    expect(result.metrics[1].value).toBe(58);
  });

  it("never substitutes host samples while a known remote task waits for its session", () => {
    const result = selected({ session: null, snapshot: snapshot([]) });
    expect(result.kind).toBe("remote");
    if (result.kind !== "remote") throw new Error("expected remote metrics");
    expect(result.source).toBeNull();
    expect(result.unavailableReason).toBe("waiting");
    expect(result.metrics.every((metric) => !metric.available && metric.value === undefined)).toBe(
      true,
    );
  });

  it("rejects mismatched, duplicate, and runtime-conflicting execution sources", () => {
    for (const invalidSources of [
      [source({ id: "older-execution" })],
      [source(), source()],
      [source({ executor_type: "ssh" })],
    ]) {
      const result = selected({ snapshot: snapshot(invalidSources) });
      expect(result.kind).toBe("remote");
      if (result.kind === "remote") {
        expect(result.source).toBeNull();
        expect(result.metrics.every((metric) => !metric.available)).toBe(true);
      }
    }
  });

  it("keeps remote placeholders when collection is disabled, disconnected, or stale", () => {
    const cases = [
      { snapshot: snapshot([], { collect_execution: false }), reason: "collection-disabled" },
      { connectionStatus: "reconnecting", reason: "disconnected" },
      { snapshot: snapshot([], { timestamp: "2026-12-18T11:59:49Z" }), reason: "stale" },
    ] as const;
    for (const test of cases) {
      const result = selected(test);
      expect(result.kind).toBe("remote");
      if (result.kind === "remote") expect(result.unavailableReason).toBe(test.reason);
    }
  });
});

describe("host and unresolved metrics", () => {
  it("uses backend readings with no task and for a known host task", () => {
    const value = snapshot();
    expect(
      selectStatusMetrics({
        taskId: null,
        sessionId: "stale-session",
        connectionStatus: "connected",
        snapshot: value,
        now,
      }),
    ).toMatchObject({ kind: "host", source: { id: BACKEND_SOURCE_ID } });
    expect(
      selectStatusMetrics({
        taskId: "task-local",
        sessionId: "session-local",
        task: { primary_executor_type: "local" },
        session: {
          id: "session-local",
          task_id: "task-local",
          execution_runtime: "standalone",
          agent_execution_id: "local-execution",
        },
        connectionStatus: "connected",
        snapshot: value,
        now,
      }),
    ).toMatchObject({ kind: "host", source: { id: BACKEND_SOURCE_ID } });
  });

  it("treats an observed local runtime as authoritative over a remote selected profile", () => {
    const result = selected({
      session: { ...session, execution_runtime: "standalone" },
    });
    expect(result).toMatchObject({ kind: "host", source: { id: BACKEND_SOURCE_ID } });
  });

  it("hides readings while task context is unresolved or the snapshot is malformed", () => {
    expect(
      selectStatusMetrics({
        taskId: TASK_ID,
        sessionId: null,
        task: null,
        connectionStatus: "connected",
        snapshot: snapshot(),
        now,
      }),
    ).toEqual({ kind: "unresolved" });
    expect(
      selected({ snapshot: snapshot([], { timestamp: "2026-02-30T12:00:00Z" }) }),
    ).toMatchObject({
      kind: "remote",
      source: null,
      unavailableReason: "stale",
    });
  });
});

describe("scoped machine facts", () => {
  it("requires exact identity and freshness", () => {
    const machine = { architecture: "aarch64", logical_cpu_count: 8 };
    const live = {
      task_id: TASK_ID,
      session_id: SESSION_ID,
      agent_execution_id: EXECUTION_ID,
      timestamp: TIMESTAMP,
      interval_seconds: 5,
      source: source({ machine }),
    };
    const partial = selected({
      snapshot: snapshot([source({ metrics: source().metrics.slice(0, 2) })]),
    });
    expect(partial).toMatchObject({ unavailableReason: "unavailable" });
    const identity = { taskId: TASK_ID, sessionId: SESSION_ID, executionId: EXECUTION_ID };
    expect(selectScopedMachineFacts(partial, live, identity, now)).toEqual(machine);
    expect(
      selectScopedMachineFacts(selected({ connectionStatus: "disconnected" }), live, identity, now),
    ).toBeNull();
    expect(
      selectScopedMachineFacts(
        selected(),
        live,
        {
          taskId: TASK_ID,
          sessionId: SESSION_ID,
          executionId: EXECUTION_ID,
        },
        now,
      ),
    ).toEqual(machine);
    expect(
      selectScopedMachineFacts(
        selected(),
        live,
        {
          taskId: "task-other",
          sessionId: SESSION_ID,
          executionId: EXECUTION_ID,
        },
        now,
      ),
    ).toBeNull();
  });

  it("rejects fresh snapshots whose scoped machine source has expired", () => {
    const machine = { architecture: "aarch64", logical_cpu_count: 8 };
    const live = {
      task_id: TASK_ID,
      session_id: SESSION_ID,
      agent_execution_id: EXECUTION_ID,
      timestamp: TIMESTAMP,
      interval_seconds: 5,
      source: source({ machine, observed_at: "2026-12-18T11:59:49Z" }),
    };
    expect(
      selectScopedMachineFacts(
        selected(),
        live,
        {
          taskId: TASK_ID,
          sessionId: SESSION_ID,
          executionId: EXECUTION_ID,
        },
        now,
      ),
    ).toBeNull();
  });

  it("rejects a scoped machine source with an invalid observation timestamp", () => {
    const machine = { architecture: "aarch64", logical_cpu_count: 8 };
    const live = {
      task_id: TASK_ID,
      session_id: SESSION_ID,
      agent_execution_id: EXECUTION_ID,
      timestamp: TIMESTAMP,
      interval_seconds: 5,
      source: source({ machine, observed_at: "" }),
    };
    expect(
      selectScopedMachineFacts(
        selected(),
        live,
        {
          taskId: TASK_ID,
          sessionId: SESSION_ID,
          executionId: EXECUTION_ID,
        },
        now,
      ),
    ).toBeNull();
  });
});
