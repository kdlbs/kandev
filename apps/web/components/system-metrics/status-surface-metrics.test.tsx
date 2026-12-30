import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import { defaultSettingsState } from "@/lib/state/slices/settings/settings-slice";
import { defaultSystemState } from "@/lib/state/slices/system/system-slice";
import { defaultKanbanState, defaultSessionState } from "@/lib/state/slices";
import type { AppState } from "@/lib/state/store";
import type { StoreApi } from "zustand";
import type {
  SystemMetricSample,
  SystemMetricsSnapshot,
  SystemMetricsSource,
} from "@/lib/types/system";
import { StatusSurfaceMetrics } from "./status-surface-metrics";

const responsiveState = vi.hoisted(() => ({ isMobile: false }));
const subscribeMock = vi.hoisted(() => vi.fn());
const metricsTestId = "app-status-metrics";
const metricMeterTestId = "system-metric-meter";
const hostAccessibleName = "Host metrics";
const cpuAccessibleName = "CPU 42%";
const memoryAccessibleName = "Memory 51%";
const allHostMetricAccessibleNames = [
  cpuAccessibleName,
  memoryAccessibleName,
  "Disk 63%",
  "System load (1 min) 2.5",
  "CPU temperature 71°C",
  "network_rx 12.3MB/s",
];

function MetricsStoreCapture({ storeRef }: { storeRef: { current: StoreApi<AppState> | null } }) {
  storeRef.current = useAppStoreApi();
  return null;
}

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({
    breakpoint: responsiveState.isMobile ? "mobile" : "desktop",
    isMobile: responsiveState.isMobile,
    isTablet: false,
    isDesktop: !responsiveState.isMobile,
    isCompactDesktop: false,
    isFullDesktop: !responsiveState.isMobile,
    isFinePointer: !responsiveState.isMobile,
    usesDesktopWorkbench: !responsiveState.isMobile,
  }),
}));

vi.mock("@/hooks/use-system-metrics-subscription", () => ({
  useSystemMetricsSubscription: subscribeMock,
}));

type MetricsRenderOptions = {
  drawerOpen?: boolean;
  simplified?: boolean;
  indicator?: "labels" | "icons" | "none";
  rings?: boolean;
  values?: boolean;
  loading?: boolean;
  remote?: boolean;
  collectExecution?: boolean;
  storeRef?: { current: StoreApi<AppState> | null };
};

function renderMetrics(options: MetricsRenderOptions = {}) {
  const {
    drawerOpen = false,
    simplified = false,
    loading = false,
    remote = false,
    collectExecution = true,
    storeRef,
  } = options;
  const timestamp = new Date().toISOString();
  const sessionItems: AppState["taskSessions"]["items"] = remote
    ? {
        "session-1": {
          id: "session-1",
          task_id: "task-1",
          execution_runtime: "sprites",
          agent_execution_id: "execution-1",
          state: "RUNNING",
        } as AppState["taskSessions"]["items"][string],
      }
    : {};
  const initialState = {
    userSettings: {
      ...defaultSettingsState.userSettings,
      loaded: true,
      systemMetricsDisplay: metricsDisplay(options, simplified),
    },
    system: {
      ...defaultSystemState.system,
      metrics: loading ? null : makeMetricsSnapshot(timestamp, collectExecution),
    },
    connection: { status: "connected", error: null, issueSeverity: "none", generation: 1 },
    tasks: {
      ...defaultKanbanState.tasks,
      activeTaskId: remote ? "task-1" : null,
      activeSessionId: remote ? "session-1" : null,
    },
    kanban: {
      ...defaultKanbanState.kanban,
      tasks: remote
        ? [
            {
              id: "task-1",
              workflowId: "workflow-1",
              workflowStepId: "step-1",
              title: "Remote task",
              position: 1,
              primaryExecutorType: "sprites",
              isRemoteExecutor: true,
            },
          ]
        : [],
    },
    taskSessions: {
      ...defaultSessionState.taskSessions,
      items: sessionItems,
    },
  } satisfies Partial<AppState>;

  return render(
    <StateProvider initialState={initialState}>
      <TooltipProvider>
        {storeRef ? <MetricsStoreCapture storeRef={storeRef} /> : null}
        <StatusSurfaceMetrics
          presentation={responsiveState.isMobile ? "mobile-drawer" : "bar"}
          density="full"
          drawerOpen={drawerOpen}
        />
      </TooltipProvider>
    </StateProvider>,
  );
}

function metricsDisplay(options: MetricsRenderOptions, simplified: boolean) {
  return {
    showInTopbar: true,
    simplified,
    ...(options.indicator ? { indicator: options.indicator } : {}),
    ...(options.rings === undefined ? {} : { rings: options.rings }),
    ...(options.values === undefined ? {} : { values: options.values }),
  };
}

function makeMetricsSnapshot(timestamp: string, collectExecution: boolean): SystemMetricsSnapshot {
  return {
    timestamp,
    interval_seconds: 5,
    collect_execution: collectExecution,
    sources: [makeHostSource(), makeExecutionSource(timestamp)],
  };
}

function makeHostSource(): SystemMetricsSource {
  return {
    id: "backend",
    label: "Host",
    kind: "backend",
    metrics: [
      availableMetric("cpu_percent", "CPU", 42, "%"),
      availableMetric("memory_percent", "Memory", 51, "%"),
      availableMetric("disk_percent", "Disk", 63, "%"),
      availableMetric("io_load", "Load average", 2.5),
      availableMetric("cpu_temp", "CPU temperature", 71, "°C"),
      availableMetric("network_rx", "Network receive", 12.3, "MB/s"),
    ],
  };
}

function makeExecutionSource(timestamp: string): SystemMetricsSource {
  return {
    id: "execution-1",
    label: "Demo executor",
    kind: "execution",
    executor_type: "sprites",
    session_id: "session-1",
    task_id: "task-1",
    observed_at: timestamp,
    metrics: [
      availableMetric("cpu_percent", "CPU", 1, "%"),
      availableMetric("memory_percent", "Memory", 58, "%"),
      availableMetric("disk_percent", "Disk", 5, "%"),
    ],
  };
}

function availableMetric(
  id: string,
  label: string,
  value: number,
  unit?: string,
): SystemMetricSample {
  return { id, label, value, available: true, ...(unit ? { unit } : {}) };
}

beforeEach(() => {
  responsiveState.isMobile = false;
  subscribeMock.mockClear();
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe("desktop host metrics", () => {
  it("subscribes and renders in the desktop status bar", async () => {
    renderMetrics();

    expect(subscribeMock).toHaveBeenCalledWith(true, expect.any(Boolean));
    expect(screen.getByTestId(metricsTestId)).toBeTruthy();
    expect(screen.getByLabelText(cpuAccessibleName)).toBeTruthy();
    expect(screen.getByLabelText(memoryAccessibleName)).toBeTruthy();
    expect(screen.getByLabelText("Disk 63%")).toBeTruthy();
    expect(screen.getAllByTestId(metricMeterTestId)).toHaveLength(3);
    const systemLoad = screen.getByLabelText("System load (1 min) 2.5");
    expect(systemLoad).toBeTruthy();
    fireEvent.click(screen.getByTestId(metricsTestId));
    expect(
      await screen.findAllByText(
        "Average number of tasks running or waiting for CPU during the last minute. Compare this value with the host's CPU core count.",
      ),
    ).not.toHaveLength(0);
    expect(screen.queryByLabelText("Executor metrics")).toBeNull();
    expect(screen.queryByLabelText("Memory 99%")).toBeNull();
    expect(screen.queryByLabelText("CPU temperature 71°C")).toBeNull();
    expect(screen.queryByLabelText("network_rx 12.3MB/s")).toBeNull();
  });

  it("keeps the desktop metrics item hidden while the first snapshot is loading", () => {
    renderMetrics({ loading: true });

    expect(subscribeMock).toHaveBeenCalledWith(true, expect.any(Boolean));
    expect(screen.queryByTestId(metricsTestId)).toBeNull();
    expect(screen.queryByText("Metrics unavailable")).toBeNull();
  });

  it("uses the current clock when a snapshot arrives after the status surface mounted", async () => {
    vi.useFakeTimers();
    const mountedAt = new Date("2026-12-18T09:00:00.000Z");
    vi.setSystemTime(mountedAt);
    const storeRef: { current: StoreApi<AppState> | null } = { current: null };
    renderMetrics({ loading: true, storeRef });

    expect(screen.queryByTestId(metricsTestId)).toBeNull();
    if (!storeRef.current) throw new Error("Metrics test store was not captured");

    const arrivedAt = new Date(mountedAt.getTime() + 5_000);
    vi.setSystemTime(arrivedAt);
    await act(async () => {
      storeRef.current?.getState().setSystemMetricsSnapshot({
        timestamp: arrivedAt.toISOString(),
        interval_seconds: 5,
        sources: [
          {
            id: "backend",
            label: "Delayed host",
            kind: "backend",
            metrics: [
              {
                id: "cpu_percent",
                label: "CPU",
                unit: "%",
                value: 42,
                available: true,
              },
            ],
          },
        ],
      });
    });

    expect(screen.getByLabelText(hostAccessibleName)).toBeTruthy();
    expect(screen.getByLabelText(cpuAccessibleName)).toBeTruthy();
  });

  it("omits the host marker and meters in simplified mode", () => {
    renderMetrics({ simplified: true });

    expect(screen.queryByLabelText(hostAccessibleName)).toBeNull();
    expect(screen.queryAllByTestId(metricMeterTestId)).toHaveLength(0);
    expect(screen.getByLabelText(cpuAccessibleName)).toBeTruthy();
    expect(screen.getByLabelText(memoryAccessibleName)).toBeTruthy();
  });

  it("draws labels, icons or nothing and rings on or off from the display choice", () => {
    const view = renderMetrics({ indicator: "labels", rings: true });
    expect(screen.getAllByText("C").length).toBeGreaterThan(0);
    expect(screen.getAllByTestId(metricMeterTestId).length).toBeGreaterThan(0);
    view.unmount();

    renderMetrics({ indicator: "icons", rings: false });
    expect(screen.queryByText("C")).toBeNull();
    expect(screen.queryAllByTestId(metricMeterTestId)).toHaveLength(0);
    expect(screen.getByLabelText(hostAccessibleName)).toBeTruthy();
    expect(screen.getByLabelText(cpuAccessibleName)).toBeTruthy();
  });

  it("shows no label or icon when the indicator is none while keeping rings", () => {
    renderMetrics({ indicator: "none", rings: true });

    expect(screen.queryByText("C")).toBeNull();
    expect(screen.queryByText("Memory")).toBeNull();
    expect(screen.getAllByTestId(metricMeterTestId).length).toBeGreaterThan(0);
    expect(screen.getByLabelText(cpuAccessibleName)).toBeTruthy();
  });

  // @covers AC-PLATFORM-RESOURCES-003.5
  it("hides percentages when values is off while keeping ringless readings and titles", () => {
    renderMetrics({ indicator: "labels", rings: true, values: false });
    const metrics = screen.getByTestId(metricsTestId);
    expect(within(metrics).queryByText("42%")).toBeNull();
    expect(within(metrics).queryByText("51%")).toBeNull();
    expect(within(metrics).queryByText("63%")).toBeNull();
    expect(within(metrics).getByText("2.5")).toBeTruthy();
    expect(screen.getByLabelText(cpuAccessibleName).getAttribute("title")).toBe(cpuAccessibleName);
    expect(screen.getAllByTestId(metricMeterTestId)).toHaveLength(3);
  });
});

describe("phone host metrics", () => {
  it("does not subscribe or render while the phone Status drawer is closed", () => {
    responsiveState.isMobile = true;
    renderMetrics({ drawerOpen: false });

    expect(subscribeMock).toHaveBeenCalledWith(false, expect.any(Boolean));
    expect(screen.queryByTestId(metricsTestId)).toBeNull();
  });

  it("subscribes and renders host metrics when the phone Status drawer opens", () => {
    responsiveState.isMobile = true;
    renderMetrics({ drawerOpen: true });

    expect(subscribeMock).toHaveBeenCalledWith(true, expect.any(Boolean));
    expect(screen.getByLabelText(hostAccessibleName)).toBeTruthy();
    expect(screen.getByLabelText(cpuAccessibleName)).toBeTruthy();
  });

  it("renders every received host metric in the phone Status drawer", () => {
    responsiveState.isMobile = true;
    renderMetrics({ drawerOpen: true });

    expect(screen.getByLabelText(cpuAccessibleName).parentElement?.className).toContain("grid");
    for (const accessibleName of allHostMetricAccessibleNames) {
      expect(screen.getByLabelText(accessibleName)).toBeTruthy();
    }
  });

  it("keeps the phone metrics row hidden while the first snapshot is loading", () => {
    responsiveState.isMobile = true;
    renderMetrics({ drawerOpen: true, loading: true });

    expect(subscribeMock).toHaveBeenCalledWith(true, expect.any(Boolean));
    expect(screen.queryByTestId(metricsTestId)).toBeNull();
    expect(screen.queryByText("Metrics unavailable")).toBeNull();
  });

  it("omits the host marker and meters in simplified phone drawer mode", () => {
    responsiveState.isMobile = true;
    renderMetrics({ drawerOpen: true, simplified: true });

    expect(screen.queryByLabelText(hostAccessibleName)).toBeNull();
    expect(screen.queryAllByTestId(metricMeterTestId)).toHaveLength(0);
    for (const accessibleName of allHostMetricAccessibleNames) {
      expect(screen.getByLabelText(accessibleName)).toBeTruthy();
    }
  });

  // @covers AC-PLATFORM-RESOURCES-003.5
  it("hides percentages in phone Status when values is off but keeps ringless readings", () => {
    responsiveState.isMobile = true;
    renderMetrics({ drawerOpen: true, indicator: "labels", rings: true, values: false });

    expect(screen.queryByText("42%")).toBeNull();
    expect(screen.queryByText("51%")).toBeNull();
    expect(screen.queryByText("63%")).toBeNull();
    expect(screen.getByText("2.5")).toBeTruthy();
    expect(screen.getByText("71°C")).toBeTruthy();
    expect(screen.getByText("12.3MB/s")).toBeTruthy();
    expect(screen.getAllByTestId(metricMeterTestId)).toHaveLength(3);
    for (const accessibleName of allHostMetricAccessibleNames) {
      expect(screen.getByLabelText(accessibleName)).toBeTruthy();
    }
  });
});

describe("remote task metrics", () => {
  it("switches the desktop item to an exact selected remote execution", () => {
    renderMetrics({ remote: true });

    expect(screen.getByLabelText("Remote environment metrics")).toBeTruthy();
    expect(screen.getByLabelText("CPU 1%")).toBeTruthy();
    expect(screen.getByLabelText("Memory 58%")).toBeTruthy();
    expect(screen.getByLabelText("Disk 5%")).toBeTruthy();
    expect(screen.queryByLabelText(hostAccessibleName)).toBeNull();
    expect(screen.queryByText("Demo executor")).toBeNull();
  });

  it("keeps a cloud prefix and all three remote readings in simplified phone Status", () => {
    responsiveState.isMobile = true;
    renderMetrics({ drawerOpen: true, simplified: true, remote: true });

    expect(screen.getByLabelText("Remote environment metrics")).toBeTruthy();
    expect(screen.getByLabelText("CPU 1%")).toBeTruthy();
    expect(screen.getByLabelText("Memory 58%")).toBeTruthy();
    expect(screen.getByLabelText("Disk 5%")).toBeTruthy();
    expect(screen.queryByLabelText(hostAccessibleName)).toBeNull();
  });

  it("shows placeholders when remote collection is disabled instead of host values", () => {
    renderMetrics({ remote: true, collectExecution: false });

    expect(screen.getByLabelText("Remote environment metrics")).toBeTruthy();
    expect(screen.getByLabelText("CPU -")).toBeTruthy();
    expect(screen.getByLabelText("Memory -")).toBeTruthy();
    expect(screen.getByLabelText("Disk -")).toBeTruthy();
    expect(screen.queryByLabelText("CPU 42%")).toBeNull();
  });
});
