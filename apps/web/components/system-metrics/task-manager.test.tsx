import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { useLayoutEffect, useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import { defaultSystemState } from "@/lib/state/slices/system/system-slice";
import { useDockviewStore } from "@/lib/state/dockview-store";
import type { AppState } from "@/lib/state/store";
import type {
  SessionResourceEntry,
  ResourceSessionRow,
  TaskManagerTab,
} from "@/lib/types/session-resources";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import { TaskManagerDialog } from "./task-manager";
import { resolveOutputWorkload } from "./task-manager-model";

const mockClient = vi.hoisted(() => ({
  listResourceSessions: vi.fn(),
  resources: { acquire: vi.fn(() => () => {}) },
  onResourceDemandRejected: vi.fn<(listener: () => void) => () => void>(() => () => {}),
  subscribeSystemMetrics: vi.fn(() => () => {}),
  setSystemMetricsActive: vi.fn(),
}));
const routerPush = vi.hoisted(() => vi.fn());

vi.mock("@/lib/ws/connection", () => ({
  useWebSocketClient: () => mockClient,
}));
vi.mock("@/hooks/use-system-metrics-subscription", () => ({
  useSystemMetricsSubscription: vi.fn(),
}));
vi.mock("@/lib/routing/client-router", () => ({
  useRouter: () => ({ push: routerPush }),
}));

const COMMAND = "go test ./...";
const STORAGE = "Storage tests";

const ROWS: ResourceSessionRow[] = [
  {
    session_id: "s1",
    task_id: "t1",
    task_title: STORAGE,
    session_name: "Build",
    executor_label: "SSH build",
    executor_type: "ssh",
    execution_id: "exec-1",
  },
  {
    session_id: "s2",
    task_id: "t2",
    task_title: "Run suite",
    session_name: "Local",
    executor_label: "Local",
    executor_type: "local",
    execution_id: "exec-2",
  },
];

function frameEntry(cpu: number, withProcesses = true): SessionResourceEntry {
  return {
    receivedAt: Date.now(),
    frame: {
      generation: 1,
      session_id: "s1",
      execution_id: "exec-1",
      observed_at: "2026-12-30T12:00:00Z",
      interval_seconds: 5,
      available: true,
      cpu_capacity_cores: 4,
      memory_limit_bytes: 8 * 1024 ** 3,
      totals: {
        cpu_cores: cpu,
        memory_bytes: 1000,
        read_bytes_per_second: 0,
        write_bytes_per_second: 0,
      },
      workload: { cpu_cores: cpu, memory_bytes: 1000 },
      processes: withProcesses
        ? [
            {
              pid: 7,
              parent_pid: 1,
              birth: "1",
              name: "go",
              command: COMMAND,
              age_seconds: 42,
              cpu_cores: cpu,
              memory_bytes: 512,
              work_id: "w1",
            },
          ]
        : undefined,
    },
  };
}

function workload(overrides: Partial<WorkloadRunObservation> = {}): WorkloadRunObservation {
  return {
    session_id: "s1",
    work_id: "w1",
    kind: "shell",
    title: "go test",
    command: COMMAND,
    state: "running",
    capabilities: {
      discovery: "snapshot",
      output: "stream",
      transcript: false,
      parentage: false,
      reasoning_summary: false,
      attributable_usage: false,
    },
    revision: 1,
    ...overrides,
  };
}

function makeInitialState() {
  return {
    system: {
      ...defaultSystemState.system,
      resources: {
        s1: frameEntry(1.5),
        s2: { ...frameEntry(0, false), frame: { ...frameEntry(0, false).frame, session_id: "s2" } },
      },
    },
  } satisfies Partial<AppState>;
}

function SeedWorkloads({ workloads }: { workloads: WorkloadRunObservation[] }) {
  const store = useAppStoreApi();
  useLayoutEffect(() => {
    store.setState((state) => ({
      backgroundWork: {
        ...state.backgroundWork,
        workloadsBySessionId: { s1: workloads },
      },
    }));
  }, [store, workloads]);
  return null;
}

function Harness({
  initialTab = "tasks",
  initialSession = null,
  onClose = vi.fn(),
  workloads,
}: {
  initialTab?: TaskManagerTab;
  initialSession?: string | null;
  onClose?: () => void;
  workloads?: WorkloadRunObservation[];
}) {
  const [tab, setTab] = useState<TaskManagerTab>(initialTab);
  const [session, setSession] = useState<string | null>(initialSession);
  return (
    <StateProvider initialState={makeInitialState()}>
      <SeedWorkloads workloads={workloads ?? [workload()]} />
      <TaskManagerDialog
        open
        tab={tab}
        sessionId={session}
        onTabChange={setTab}
        onSessionChange={setSession}
        onClose={onClose}
      />
    </StateProvider>
  );
}

beforeEach(() => {
  mockClient.listResourceSessions.mockReset();
  mockClient.resources.acquire.mockClear();
  mockClient.onResourceDemandRejected.mockClear();
  routerPush.mockClear();
  useDockviewStore.setState({
    addBackgroundWorkPanel: vi.fn(),
  } as never);
});

afterEach(cleanup);

// @covers AC-PLATFORM-RESOURCES-004.2, AC-PLATFORM-RESOURCES-004.3
describe("TaskManagerDialog", () => {
  it("lists accessible sessions, searches behind the search button and toggles idle rows", async () => {
    mockClient.listResourceSessions.mockResolvedValue({ sessions: ROWS });
    render(<Harness />);

    expect(await screen.findByText(STORAGE)).toBeTruthy();
    expect(screen.getByText("Run suite")).toBeTruthy();
    expect(screen.getByText("SSH build")).toBeTruthy();
    expect(screen.getByRole("columnheader", { name: /Task/ })).toBeTruthy();
    expect(screen.queryByTestId("task-manager-search")).toBeNull();

    fireEvent.click(screen.getByTestId("task-manager-search-button"));
    fireEvent.change(screen.getByTestId("task-manager-search"), { target: { value: "SSH" } });
    expect(screen.getByText(STORAGE)).toBeTruthy();
    expect(screen.queryByText("Run suite")).toBeNull();

    fireEvent.change(screen.getByTestId("task-manager-search"), { target: { value: "" } });
    fireEvent.click(screen.getByTestId("task-manager-hide-idle"));
    expect(screen.getByText(STORAGE)).toBeTruthy();
    expect(screen.queryByText("Run suite")).toBeNull();
    await waitFor(() => expect(mockClient.resources.acquire).toHaveBeenCalled());
  });

  it("expands a session row and opens the selected task", async () => {
    const onClose = vi.fn();
    mockClient.listResourceSessions.mockResolvedValue({ sessions: ROWS });
    render(<Harness onClose={onClose} />);
    await screen.findByText(STORAGE);

    fireEvent.click(screen.getByRole("button", { name: /Storage tests/ }));
    expect(screen.getByTestId("task-manager-detail-s1")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Open task" }));
    expect(routerPush).toHaveBeenCalledWith("/t/t1?sessionId=s1");
    expect(onClose).toHaveBeenCalled();
  });

  it("follows the selected session in Processes and only opens a current unique output", async () => {
    mockClient.listResourceSessions.mockResolvedValue({ sessions: ROWS });
    const onClose = vi.fn();
    const panelSpy = vi.fn();
    useDockviewStore.setState({ addBackgroundWorkPanel: panelSpy } as never);
    render(<Harness initialTab="processes" initialSession="s1" onClose={onClose} />);

    expect(await screen.findByText(COMMAND)).toBeTruthy();
    expect(screen.getByTestId("task-manager-process-7")).toBeTruthy();
    await waitFor(() =>
      expect(mockClient.resources.acquire).toHaveBeenCalledWith({
        sessionId: "s1",
        detail: true,
        active: true,
      }),
    );
    fireEvent.click(screen.getByRole("button", { name: "Open output" }));
    expect(panelSpy).toHaveBeenCalledWith(
      expect.objectContaining({ sessionId: "s1", workId: "w1", inCenter: true }),
    );
    expect(onClose).toHaveBeenCalled();
  });

  it("shows the selected execution and window controls in Performance", async () => {
    mockClient.listResourceSessions.mockResolvedValue({ sessions: ROWS });
    render(<Harness initialTab="performance" initialSession="s1" />);
    const panel = await screen.findByTestId("task-manager-performance");
    expect(within(panel).getByText(/exec-1/)).toBeTruthy();
    expect(within(panel).getByRole("button", { name: "1 min" })).toBeTruthy();
    expect(within(panel).getByRole("button", { name: "15 min" })).toBeTruthy();
    fireEvent.click(within(panel).getByRole("button", { name: "1 min" }));
    expect(within(panel).getByRole("button", { name: "1 min" }).getAttribute("aria-pressed")).toBe(
      "true",
    );
  });

  it("recovers the authorized page once after denial and offers Retry", async () => {
    let reject: (() => void) | undefined;
    mockClient.onResourceDemandRejected.mockImplementation((listener: () => void) => {
      reject = listener;
      return () => {};
    });
    mockClient.listResourceSessions
      .mockResolvedValueOnce({ sessions: [ROWS[0]] })
      .mockResolvedValueOnce({ sessions: [ROWS[1]] })
      .mockResolvedValueOnce({ sessions: [ROWS[0]] });
    render(<Harness />);
    expect(await screen.findByText(STORAGE)).toBeTruthy();

    act(() => reject?.());
    expect(await screen.findByText("Run suite")).toBeTruthy();
    expect(screen.queryByText(STORAGE)).toBeNull();

    act(() => reject?.());
    expect(await screen.findByText("Could not refresh tasks")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    expect(await screen.findByText(STORAGE)).toBeTruthy();
    expect(mockClient.listResourceSessions).toHaveBeenCalledTimes(3);
  });
});

it("clears stale or ambiguous output selections", () => {
  expect(resolveOutputWorkload([workload()], "w1")?.work_id).toBe("w1");
  expect(resolveOutputWorkload([workload(), workload({ run_id: "run-2" })], "w1")).toBeNull();
  expect(resolveOutputWorkload([workload({ state: "completed" })], "w1")).toBeNull();
  expect(resolveOutputWorkload([workload()], "other")).toBeNull();
});
