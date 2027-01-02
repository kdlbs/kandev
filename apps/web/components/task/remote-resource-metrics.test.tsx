import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { SystemMetricsSnapshot } from "@/lib/types/system";
import { RemoteResourceMetrics } from "./remote-resource-metrics";

const subscribe = vi.hoisted(() => vi.fn());
let runtime = "sprites";
let metrics: SystemMetricsSnapshot | null = null;

vi.mock("@/hooks/use-system-metrics-subscription", () => ({
  useSystemMetricsSubscription: subscribe,
}));
vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: Record<string, unknown>) => unknown) =>
    selector({
      userSettings: { systemMetricsDisplay: { showInTopbar: false } },
      system: { metrics },
      kanbanMulti: { snapshots: {} },
      kanban: { tasks: [] },
      connection: { status: "connected" },
      taskSessions: {
        items: {
          session: {
            id: "session",
            task_id: "task",
            execution_runtime: runtime,
            agent_execution_id: "execution",
          },
        },
      },
    }),
}));

function snapshot(collectExecution: boolean): SystemMetricsSnapshot {
  const timestamp = new Date().toISOString();
  return {
    timestamp,
    interval_seconds: 5,
    collect_execution: collectExecution,
    sources: [
      {
        id: "execution",
        label: "Remote",
        kind: "execution",
        executor_type: "sprites",
        task_id: "task",
        session_id: "session",
        observed_at: timestamp,
        metrics: [{ id: "cpu_percent", label: "CPU", unit: "%", value: 7, available: true }],
      },
    ],
  };
}

const renderMetrics = () => render(<RemoteResourceMetrics taskId="task" sessionId="session" />);

beforeEach(() => {
  runtime = "sprites";
  metrics = null;
  subscribe.mockClear();
});
afterEach(cleanup);

describe("RemoteResourceMetrics with status bar metrics off", () => {
  it("shows remote readings and subscribes for them", () => {
    metrics = snapshot(true);
    renderMetrics();
    expect(screen.getByLabelText("CPU 7%")).toBeTruthy();
    expect(subscribe).toHaveBeenLastCalledWith(true);
  });

  it("links to the setting instead of showing placeholders when collection is off", () => {
    metrics = snapshot(false);
    renderMetrics();
    expect(screen.getByText("Resource collection is off.")).toBeTruthy();
    expect(screen.getByRole("link", { name: "Turn on" }).getAttribute("href")).toBe(
      "/settings/preferences/appearance#setting-resource-metrics",
    );
    expect(screen.queryByTestId("remote-resource-usage")).toBeNull();
  });

  it("neither renders nor subscribes for a host task", () => {
    runtime = "standalone";
    metrics = snapshot(true);
    const { container } = renderMetrics();
    expect(container.childElementCount).toBe(0);
    expect(subscribe).toHaveBeenLastCalledWith(false);
  });
});
