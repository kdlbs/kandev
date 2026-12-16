import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { StateProvider } from "@/components/state-provider";
import { defaultFeatureFlags } from "@/lib/state/slices/features/types";
import { defaultWorkspaceRunningTaskCountsState } from "@/lib/state/slices/workspace/workspace-running-counts";
import {
  parseOverviewCounts,
  parseOverviewRunningTasks,
  parseOverviewWaitingTasks,
  type OverviewRunningTasks,
  WorkspaceOverviewContractError,
} from "@/lib/api/domains/workspace-overview-api";
import { WorkspaceOverview } from "./workspace-overview";

const api = vi.hoisted(() => ({ counts: vi.fn(), tasks: vi.fn(), running: vi.fn() }));
vi.mock("@/lib/api/domains/workspace-overview-api", async (original) => ({
  ...(await original<typeof import("@/lib/api/domains/workspace-overview-api")>()),
  readOverviewCounts: api.counts,
  readOverviewWaitingTasks: api.tasks,
  readOverviewRunningTasks: api.running,
}));
vi.mock("@/lib/api/domains/workspace-activity-api", () => ({
  readWorkspaceActivity: vi.fn().mockResolvedValue({ events: [], next_cursor: "" }),
}));

const counts = {
  partial: false,
  workspaces: [
    {
      workspace_id: "alpha",
      name: "Alpha",
      status: "ready",
      waiting_input_tasks: 2,
      wip_waiting_tasks: 1,
    },
    {
      workspace_id: "beta",
      name: "Beta",
      status: "ready",
      waiting_input_tasks: 0,
      wip_waiting_tasks: 0,
    },
  ],
} as const;
const REVIEW_TASK_TITLE = "Review the release";
const alphaTasks = {
  total: 7,
  truncated: true,
  tasks: [{ task_id: "task-1", title: REVIEW_TASK_TITLE, wait_reason: "waiting_input" }],
};
const emptyTasks = { total: 0, truncated: false, tasks: [] };
const readyRunning = {
  ...defaultWorkspaceRunningTaskCountsState,
  loaded: true,
  byWorkspaceId: {
    alpha: { status: "ready" as const, runningTasks: 1 },
    beta: { status: "ready" as const, runningTasks: 0 },
  },
};

beforeEach(() => {
  api.counts.mockReset().mockResolvedValue(counts);
  api.tasks
    .mockReset()
    .mockImplementation(async (id: string) => (id === "alpha" ? alphaTasks : emptyTasks));
  api.running.mockReset().mockResolvedValue({ total: 0, truncated: false, tasks: [] });
});
afterEach(cleanup);

const TOTAL_ID = "workspace-overview-total";
const PARTIAL_ID = "workspace-overview-partial";
const QUIET_ID = "workspace-overview-quiet";
const ALPHA_ROW_ID = "workspace-overview-row-alpha";
const BETA_ROW_ID = "workspace-overview-row-beta";
const RUNNING_ID = "workspace-overview-running";
const RUNNING_DETAILS_ID = "workspace-overview-running-details";
const RUNNING_TOGGLE_ID = "workspace-overview-running-toggle";

const renderOverview = (
  options: {
    needsYouInbox?: boolean;
    office?: boolean;
    runningCounts?: typeof defaultWorkspaceRunningTaskCountsState;
  } = {},
) =>
  render(
    <StateProvider
      initialState={{
        features: {
          ...defaultFeatureFlags,
          needsYouInbox: options.needsYouInbox ?? false,
          office: options.office ?? false,
        },
        workspaceRunningTaskCounts: options.runningCounts ?? readyRunning,
        adjustWorkspaceOverviewSurfaceCount: vi.fn(),
        invalidateWorkspaceRunningTaskCounts: vi.fn(),
      }}
    >
      <WorkspaceOverview />
    </StateProvider>,
  );

it("leads with attention tasks showing title, board, reason, link and totals", async () => {
  renderOverview();
  const alpha = await screen.findByTestId(ALPHA_ROW_ID);
  await waitFor(() => expect(within(alpha).getByText("Waiting for input")).toBeTruthy());
  const task = within(alpha).getByTestId("workspace-overview-task-task-1");
  expect(within(task).getByRole("link", { name: REVIEW_TASK_TITLE }).getAttribute("href")).toBe(
    "/t/task-1",
  );
  expect(within(task).getByText("Alpha")).toBeTruthy();
  expect(within(alpha).getByText("1 task waiting for a WIP slot")).toBeTruthy();
  expect(within(alpha).getByText("6 more").getAttribute("href")).toBe("/tasks?workspace=alpha");
  expect(screen.getByTestId(TOTAL_ID).textContent).toContain("2");
  expect(screen.queryByTestId(PARTIAL_ID)).toBeNull();
  expect(screen.queryByTestId(QUIET_ID)).toBeNull();
  expect(api.counts).toHaveBeenCalledTimes(1);
  expect(screen.getByTestId(RUNNING_ID).textContent).toContain("1 task running across 1 board");
});

it("collapses idle board rows initially while expanding boards with attention tasks", async () => {
  renderOverview();
  await screen.findByText(REVIEW_TASK_TITLE);
  const alphaDetails = screen.getByTestId(ALPHA_ROW_ID).querySelector("details");
  const betaDetails = screen.getByTestId(BETA_ROW_ID).querySelector("details");
  expect(alphaDetails?.open).toBe(true);
  await waitFor(() => expect(betaDetails?.open).toBe(false));
});

it("shows one quiet state with the board count when every board is empty", async () => {
  api.counts.mockResolvedValue({
    partial: false,
    workspaces: counts.workspaces.map((row) => ({
      ...row,
      waiting_input_tasks: 0,
      wip_waiting_tasks: 0,
    })),
  });
  api.tasks.mockResolvedValue(emptyTasks);
  renderOverview();
  const quiet = await screen.findByTestId(QUIET_ID);
  expect(quiet.textContent).toBe("Nothing needs your attention across your 2 boards.");
  expect(screen.getByTestId(ALPHA_ROW_ID).querySelector("details")?.open).toBe(false);
  expect(screen.getByTestId(BETA_ROW_ID).querySelector("details")?.open).toBe(false);
});

it("lists a blocked task with zero input waits instead of reporting quiet", async () => {
  api.counts.mockResolvedValue({
    partial: false,
    workspaces: [{ ...counts.workspaces[0], waiting_input_tasks: 0 }, counts.workspaces[1]],
  });
  api.tasks.mockReset().mockImplementation(async (id: string) =>
    id === "alpha"
      ? {
          total: 1,
          truncated: false,
          tasks: [{ task_id: "blocked-task", title: "Blocked task", wait_reason: "blocked" }],
        }
      : emptyTasks,
  );
  renderOverview();
  await waitFor(() => expect(screen.getByText("Blocked task")).toBeTruthy());
  expect(screen.getByText("Blocked")).toBeTruthy();
  expect(screen.queryByTestId(QUIET_ID)).toBeNull();
});

it("keeps a board's unavailable attention state visible when its input-wait count is zero", async () => {
  api.tasks.mockImplementation(async (id: string) => {
    if (id === "beta") throw new Error("Unable to read beta");
    return emptyTasks;
  });
  renderOverview();
  const beta = await screen.findByTestId(BETA_ROW_ID);
  await waitFor(() => expect(beta.querySelector("details")?.open).toBe(true));
  expect(await within(beta).findByText("Waiting tasks could not be loaded.")).toBeTruthy();
});

it("links the waiting total to the inbox only when the Needs-you Inbox is enabled", async () => {
  renderOverview();
  const total = await screen.findByTestId(TOTAL_ID);
  expect(within(total).getByText("Tasks waiting for input").closest("a")).toBeNull();
  cleanup();
  renderOverview({ needsYouInbox: true });
  const linked = await screen.findByTestId(TOTAL_ID);
  expect(within(linked).getByRole("link").getAttribute("href")).toBe("/needs-you-inbox");
});

it("marks Partial, retains available tasks and retries when a board read fails", async () => {
  api.tasks.mockImplementation(async (id: string) => {
    if (id === "alpha") return alphaTasks;
    throw new Error("503");
  });
  renderOverview();
  await screen.findByTestId(PARTIAL_ID);
  expect(await screen.findByText(REVIEW_TASK_TITLE)).toBeTruthy();
  expect(
    within(screen.getByTestId(BETA_ROW_ID)).getByText("Waiting tasks could not be loaded."),
  ).toBeTruthy();
  await waitFor(() => expect(screen.queryByTestId(QUIET_ID)).toBeNull());
  api.tasks.mockImplementation(async (id: string) => (id === "alpha" ? alphaTasks : emptyTasks));
  fireEvent.click(screen.getByRole("button", { name: "Retry" }));
  await waitFor(() => expect(screen.queryByTestId(PARTIAL_ID)).toBeNull());
});

it("shows Partial and Unknown without rows when the count read fails, and retries on refresh", async () => {
  api.counts.mockRejectedValueOnce(new Error("503"));
  renderOverview();
  const total = await screen.findByTestId(TOTAL_ID);
  expect(total.textContent).toContain("Unknown");
  expect(screen.getByTestId(PARTIAL_ID)).toBeTruthy();
  expect(screen.queryByTestId(ALPHA_ROW_ID)).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Refresh" }));
  await screen.findByTestId(ALPHA_ROW_ID);
});

it.each([
  ["one", [counts.workspaces[0]]],
  ["zero", []],
])(
  "asks for a second Kanban workspace when %s Kanban workspace is visible",
  async (_label, rows) => {
    api.counts.mockResolvedValue({ partial: false, workspaces: rows });
    renderOverview();
    await screen.findByText("Kanban overview needs access to at least two Kanban workspaces.");
    expect(api.tasks).not.toHaveBeenCalled();
  },
);

it("expands the running summary and loads matching tasks with board identity and links", async () => {
  api.counts.mockResolvedValue({
    partial: false,
    workspaces: [
      { ...counts.workspaces[0], waiting_input_tasks: 0 },
      { ...counts.workspaces[1], waiting_input_tasks: 0 },
    ],
  });
  api.tasks.mockResolvedValue(emptyTasks);
  const running: OverviewRunningTasks = {
    total: 2,
    truncated: false,
    tasks: [
      { task_id: "run-1", title: "Ship the release" },
      { task_id: "run-2", title: "Fix checks" },
    ],
  };
  api.running.mockImplementation(async (id: string) =>
    id === "alpha" ? running : { total: 0, truncated: false, tasks: [] },
  );
  renderOverview({
    runningCounts: {
      ...readyRunning,
      byWorkspaceId: {
        alpha: { status: "ready", runningTasks: 2 },
        beta: { status: "ready", runningTasks: 0 },
      },
    },
  });
  const toggle = await screen.findByTestId(RUNNING_TOGGLE_ID);
  await waitFor(() => expect(toggle.textContent).toContain("2 tasks running"));
  expect(toggle.textContent).toContain("across 1 board");
  expect(toggle.getAttribute("aria-expanded")).toBe("false");
  expect(api.running).not.toHaveBeenCalled();
  fireEvent.click(toggle);
  expect(toggle.getAttribute("aria-expanded")).toBe("true");
  const details = await screen.findByTestId(RUNNING_DETAILS_ID);
  expect(within(details).getByText("Alpha")).toBeTruthy();
  expect(within(details).getByRole("link", { name: "Ship the release" }).getAttribute("href")).toBe(
    "/t/run-1",
  );
  expect(within(details).getByRole("link", { name: "Fix checks" }).getAttribute("href")).toBe(
    "/t/run-2",
  );
  expect(api.running).toHaveBeenCalledWith("alpha", expect.objectContaining({ cache: "no-store" }));
});

it("retries running details while leaving the section expanded", async () => {
  api.running.mockRejectedValueOnce(new Error("Unable to read running tasks")).mockResolvedValue({
    total: 1,
    truncated: false,
    tasks: [{ task_id: "retried-task", title: "Recovered running task" }],
  });
  renderOverview();
  const toggle = await screen.findByTestId(RUNNING_TOGGLE_ID);
  fireEvent.click(toggle);

  const details = screen.getByTestId(RUNNING_DETAILS_ID);
  fireEvent.click(await within(details).findByRole("button", { name: "Retry" }));

  expect(toggle.getAttribute("aria-expanded")).toBe("true");
  expect(await within(details).findByText("Recovered running task")).toBeTruthy();
  expect(api.counts).toHaveBeenCalledTimes(1);
});

it("shows unavailable running state and offers recovery through the shared Retry", async () => {
  api.counts.mockResolvedValue({
    partial: false,
    workspaces: [
      { ...counts.workspaces[0], waiting_input_tasks: 0 },
      { ...counts.workspaces[1], waiting_input_tasks: 0 },
    ],
  });
  api.tasks.mockResolvedValue(emptyTasks);
  renderOverview({
    runningCounts: {
      ...defaultWorkspaceRunningTaskCountsState,
      loaded: true,
      byWorkspaceId: {
        alpha: { status: "unavailable", runningTasks: null },
        beta: { status: "unavailable", runningTasks: null },
      },
    },
  });
  expect(await screen.findByTestId("workspace-overview-running-unavailable")).toBeTruthy();
  expect(screen.getByTestId(PARTIAL_ID)).toBeTruthy();
  expect(screen.getByRole("button", { name: "Retry" })).toBeTruthy();
});

it("shows only eligible Kanban boards in the Office activity selector", async () => {
  api.counts.mockResolvedValue({
    partial: false,
    workspaces: counts.workspaces.map((row) => ({
      ...row,
      waiting_input_tasks: 0,
      wip_waiting_tasks: 0,
    })),
  });
  api.tasks.mockResolvedValue(emptyTasks);
  renderOverview({ office: true });
  const activity = await screen.findByRole("region", { name: "Recent activity (24 hours)" });
  const options = within(activity)
    .getByRole("combobox", { name: "Workspace" })
    .querySelectorAll("option");
  expect([...options].map((option) => option.textContent)).toEqual(["Alpha", "Beta"]);
});

it("rejects responses outside the count and task contracts", () => {
  expect(() =>
    parseOverviewCounts({
      workspaces: [{ workspace_id: "a", name: "A", status: "ready" }],
      partial: false,
    }),
  ).toThrow(WorkspaceOverviewContractError);
  expect(() =>
    parseOverviewWaitingTasks({
      kind: "tasks",
      filter: "waiting",
      total: 1,
      truncated: false,
      tasks: [{ task_id: "t", title: "T", wait_reason: "unknown_reason" }],
    }),
  ).toThrow(WorkspaceOverviewContractError);
  expect(() =>
    parseOverviewRunningTasks({
      kind: "tasks",
      filter: "running",
      total: 1,
      truncated: false,
      tasks: [{ task_id: "", title: "T" }],
    }),
  ).toThrow(WorkspaceOverviewContractError);
});
