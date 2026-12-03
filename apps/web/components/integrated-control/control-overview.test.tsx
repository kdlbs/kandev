import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { StateProvider } from "@/components/state-provider";
import { defaultFeatureFlags } from "@/lib/state/slices/features/types";
import type { NativeHistory, NativeTaskList } from "@/lib/types/control-native";
import { IntegratedControlProvider } from "./integrated-control-provider";
import { IntegratedControlDashboard } from "./integrated-control-dashboards";
import type { ControlView } from "@/lib/navigation/integrated-control";

const api = vi.hoisted(() => ({
  workspaces: vi.fn(),
  dashboard: vi.fn(),
  history: vi.fn(),
  tasks: vi.fn(),
}));
vi.mock("@/lib/api", async (original) => ({
  ...(await original<typeof import("@/lib/api")>()),
  listWorkspaces: api.workspaces,
}));
vi.mock("@/lib/api/domains/coordinator-api", () => ({ listCoordinators: vi.fn() }));
vi.mock("@/lib/ws/connection", () => ({ useWebSocketClient: () => null }));
vi.mock("@/hooks/domains/coordinator/use-control-aggregate", () => ({
  useControlAggregate: () => ({ status: "ready", refresh: async () => undefined }),
}));
vi.mock("./control-aggregate-overview", () => ({ ControlAggregateOverview: () => null }));
vi.mock("./control-native-comparison", () => ({ ControlNativeComparison: () => null }));
vi.mock("./control-grouped-history", () => ({ ControlGroupedHistory: () => null }));
vi.mock("@/lib/api/domains/control-native-api", async (original) => ({
  ...(await original<typeof import("@/lib/api/domains/control-native-api")>()),
  readNativeDashboard: api.dashboard,
  readNativeHistory: api.history,
  readNativeTasks: api.tasks,
}));

const now = new Date();
const iso = (minutesAgo: number) => new Date(now.getTime() - minutesAgo * 60_000).toISOString();

const taskRow = (over: Partial<NativeTaskList["tasks"][number]>) => ({
  task_id: "t-ok",
  workspace_id: "alpha",
  title: "Healthy task",
  state: "IN_PROGRESS",
  step_id: "s",
  step_name: "Build",
  stage_type: "work",
  session_id: "session-1",
  session_state: "RUNNING",
  running_sessions: 1,
  updated_at: iso(5),
  ...over,
});

beforeEach(() => {
  api.workspaces.mockResolvedValue({
    workspaces: [{ id: "alpha", name: "Alpha", scopes: ["workspace.read"] }],
  });
  api.dashboard.mockResolvedValue({
    workspace_id: "alpha",
    generated_at: iso(0),
    since: iso(24 * 60),
    basis: "recorded_task_session_queue_transition_state",
    inference_state: "unknown",
    tasks: { IN_PROGRESS: 2 },
    sessions: { RUNNING: 1 },
    waiting_input_tasks: 0,
    queued_messages: 3,
    transitions_24h: 4,
    completed_tasks_24h: 1,
  });
  api.tasks.mockResolvedValue({
    kind: "tasks",
    filter: "all",
    total: 2,
    truncated: false,
    generated_at: iso(0),
    tasks: [
      taskRow({}),
      taskRow({
        task_id: "t-failed",
        title: "Broken task",
        session_state: "FAILED",
        running_sessions: 0,
        wait_reason: "failed",
      }),
    ],
  } satisfies NativeTaskList);
  api.history.mockResolvedValue({
    workspace_id: "alpha",
    generated_at: iso(0),
    since: iso(24 * 60),
    coverage: "partial",
    truncated: false,
    sources: { task_creation: { state: "known", total: 1, returned: 1, truncated: false } },
    events: [
      {
        id: "task:t-ok",
        kind: "task_created",
        task_id: "t-ok",
        title: "Healthy task",
        occurred_at: iso(30),
      },
      { id: "activity:a1", kind: "run_idle_skipped", occurred_at: iso(10) },
    ],
  } satisfies NativeHistory);
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  window.history.replaceState({}, "", "/");
});

function renderView(view: ControlView) {
  window.history.replaceState({}, "", `/control/${view}`);
  return render(
    <StateProvider
      initialState={{
        features: { ...defaultFeatureFlags, integratedControl: true, office: true },
      }}
    >
      <IntegratedControlProvider>
        <IntegratedControlDashboard view={view} />
      </IntegratedControlProvider>
    </StateProvider>,
  );
}

it("summarizes the readable workspaces and lists the failed task for a person", async () => {
  renderView("overview");
  const attention = await screen.findByTestId("control-attention");
  await waitFor(() =>
    expect(within(attention).getAllByTestId("control-attention-row")).toHaveLength(1),
  );
  expect(within(attention).getByText("Broken task")).toBeTruthy();
  expect(screen.getByTestId("control-status-strip").getAttribute("data-tone")).toBe("delayed");
  expect(screen.getAllByTestId("control-kpi")).toHaveLength(6);
});

it("ranks the failed task first on the activity board", async () => {
  renderView("activity");
  await waitFor(() => expect(screen.getAllByTestId("control-task-row")).toHaveLength(2));
  const rows = screen.getAllByTestId("control-task-row");
  expect(rows.map((row) => row.getAttribute("data-signal"))).toEqual(["failed", "running"]);
  expect(api.tasks).toHaveBeenCalledWith("alpha", "all", expect.anything());
});

it("shows recorded history and keeps routine office runs out until asked", async () => {
  renderView("history");
  await waitFor(() => expect(screen.getAllByTestId("control-history-event")).toHaveLength(1));
  expect(screen.getByTestId("control-history-quiet")).toBeTruthy();
  screen.getByTestId("control-history-quiet").click();
  await waitFor(() => expect(screen.getAllByTestId("control-history-event")).toHaveLength(2));
});
