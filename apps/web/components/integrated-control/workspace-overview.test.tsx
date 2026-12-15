import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { StateProvider } from "@/components/state-provider";
import { defaultFeatureFlags } from "@/lib/state/slices/features/types";
import {
  parseOverviewCounts,
  parseOverviewWaitingTasks,
  type OverviewWaitingTasks,
  WorkspaceOverviewContractError,
} from "@/lib/api/domains/workspace-overview-api";
import { WorkspaceOverview } from "./workspace-overview";

const api = vi.hoisted(() => ({ counts: vi.fn(), tasks: vi.fn() }));
vi.mock("@/lib/api/domains/workspace-overview-api", async (original) => ({
  ...(await original<typeof import("@/lib/api/domains/workspace-overview-api")>()),
  readOverviewCounts: api.counts,
  readOverviewWaitingTasks: api.tasks,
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
const alphaTasks = {
  total: 7,
  truncated: true,
  tasks: [{ task_id: "task-1", title: "Review the release", wait_reason: "waiting_input" }],
};

beforeEach(() => {
  api.counts.mockReset().mockResolvedValue(counts);
  api.tasks
    .mockReset()
    .mockImplementation(async (id: string) =>
      id === "alpha" ? alphaTasks : { total: 0, truncated: false, tasks: [] },
    );
});
afterEach(cleanup);

const TOTAL_ID = "workspace-overview-total";
const ALPHA_ROW_ID = "workspace-overview-row-alpha";

const renderOverview = (needsYouInbox = false) =>
  render(
    <StateProvider initialState={{ features: { ...defaultFeatureFlags, needsYouInbox } }}>
      <WorkspaceOverview />
    </StateProvider>,
  );

it("totals ready rows and links each waiting task with its recorded reason", async () => {
  renderOverview();
  const alpha = await screen.findByTestId(ALPHA_ROW_ID);
  await waitFor(() => expect(within(alpha).getByText("Waiting for input")).toBeTruthy());
  expect(within(alpha).getByRole("link", { name: "Review the release" }).getAttribute("href")).toBe(
    "/t/task-1",
  );
  expect(within(alpha).getByText("1 task waiting for a WIP slot")).toBeTruthy();
  expect(within(alpha).getByText("6 more")).toBeTruthy();
  expect(screen.getByTestId(TOTAL_ID).textContent).toContain("2");
  expect(screen.queryByTestId("workspace-overview-partial")).toBeNull();
  expect(api.counts).toHaveBeenCalledTimes(1);
});

it("labels input counts while attention tasks are still loading", async () => {
  let resolveAlphaTasks!: (value: OverviewWaitingTasks) => void;
  api.counts.mockResolvedValue({
    partial: false,
    workspaces: [{ ...counts.workspaces[0], waiting_input_tasks: 0 }, counts.workspaces[1]],
  });
  api.tasks.mockImplementation((id: string) =>
    id === "alpha"
      ? new Promise((resolve) => {
          resolveAlphaTasks = resolve;
        })
      : Promise.resolve({ total: 0, truncated: false, tasks: [] }),
  );

  renderOverview();
  const alpha = await screen.findByTestId(ALPHA_ROW_ID);
  expect(within(alpha).getByText("Tasks waiting for input")).toBeTruthy();
  expect(within(alpha).getByRole("status").textContent).toBe("Loading…");

  resolveAlphaTasks({
    total: 1,
    truncated: false,
    tasks: [{ task_id: "blocked-task", title: "Blocked task", wait_reason: "blocked" }],
  });
  expect(await within(alpha).findByText("Blocked")).toBeTruthy();
  expect(within(alpha).getByText("0")).toBeTruthy();
});

it("links the waiting total to the inbox only when the Needs-you Inbox is enabled", async () => {
  renderOverview();
  const total = await screen.findByTestId(TOTAL_ID);
  expect(within(total).getByText("Tasks waiting for input").closest("a")).toBeNull();
  cleanup();
  renderOverview(true);
  const linked = await screen.findByTestId(TOTAL_ID);
  expect(within(linked).getByRole("link").getAttribute("href")).toBe("/needs-you-inbox");
});

it("marks totals Partial and keeps other rows when a workspace read fails", async () => {
  api.counts.mockResolvedValue({
    partial: true,
    workspaces: [
      counts.workspaces[0],
      { workspace_id: "beta", name: "Beta", status: "unavailable" },
    ],
  });
  renderOverview();
  await screen.findByTestId("workspace-overview-partial");
  expect(
    within(screen.getByTestId("workspace-overview-row-beta")).getByText("Unknown"),
  ).toBeTruthy();
  expect(api.tasks).toHaveBeenCalledTimes(1);
  await waitFor(() => expect(screen.getByText("Review the release")).toBeTruthy());
});

it("shows Partial and Unknown without rows when the count read fails, and retries on refresh", async () => {
  api.counts.mockRejectedValueOnce(new Error("503"));
  renderOverview();
  const total = await screen.findByTestId(TOTAL_ID);
  expect(total.textContent).toContain("Unknown");
  expect(screen.getByTestId("workspace-overview-partial")).toBeTruthy();
  expect(screen.queryByTestId(ALPHA_ROW_ID)).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Refresh" }));
  await screen.findByTestId(ALPHA_ROW_ID);
});

it("asks for a second workspace when only one is visible", async () => {
  api.counts.mockResolvedValue({ partial: false, workspaces: [counts.workspaces[0]] });
  renderOverview();
  await screen.findByText("Workspace overview needs access to at least two workspaces.");
  expect(api.tasks).not.toHaveBeenCalled();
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
});
