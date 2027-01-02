import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import type { WorkflowStats, WorkflowUsageMeasure } from "@/lib/types/workflow-usage";

const mocks = vi.hoisted(() => ({
  search: "",
  replace: vi.fn(),
  copy: vi.fn(),
  stats: vi.fn(),
  tasks: vi.fn(),
}));

vi.mock("@/lib/api/domains/workflow-stats-api", () => ({
  fetchWorkflowStats: mocks.stats,
  fetchWorkflowStatsTasks: mocks.tasks,
}));
vi.mock("@/lib/routing/client-router", () => ({
  useRouter: () => ({ replace: mocks.replace, push: vi.fn() }),
  usePathname: () => "/stats/workflows",
  useSearchParams: () => new URLSearchParams(mocks.search),
}));
vi.mock("@/hooks/use-copy-to-clipboard", () => ({
  useCopyToClipboard: () => ({ copy: mocks.copy, copied: false }),
}));
vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: false, isFullDesktop: true }),
}));
vi.mock("@/components/state-provider", () => ({
  useOptionalAppStore: (_: unknown, fallback: unknown) => fallback,
}));
vi.mock("@/components/page-shell", async () => {
  const { TooltipProvider } = await import("@kandev/ui/tooltip");
  return {
    PageShell: ({
      leftActions,
      actions,
      children,
    }: {
      leftActions?: ReactNode;
      actions: ReactNode;
      children: ReactNode;
    }) => (
      <TooltipProvider>
        {leftActions}
        {actions}
        {children}
      </TooltipProvider>
    ),
  };
});
import { WorkflowUsagePageClient } from "./workflow-usage-page-client";

const STATS_TABLE = "workflow-stats-table";

function measure(subcents: number, turns: number): WorkflowUsageMeasure {
  return {
    agent_time: { ms: 120_000 },
    usage: {
      tokens: {
        in: "1000",
        cached_read: "0",
        cached_write: "0",
        out: "0",
        thought: "0",
        total: "1000",
      },
      cost: { subcents: String(subcents) },
      events: turns,
      unpriced_events: 0,
      estimated_events: 0,
    },
    turns,
    unpriced_turns: 0,
    covered_turns: turns,
  };
}

const report: WorkflowStats = {
  as_of: "2026-01-02T00:00:00Z",
  summary: {
    measure: measure(40_000, 4),
    tasks: 2,
    return_tasks: 1,
    repeat: measure(10_000, 1).usage,
    completed: { tasks: 2, usage: measure(30_000, 2).usage },
    excluded_completed: 1,
  },
  steps: [
    {
      key: "review",
      name: "Review",
      measure: measure(40_000, 4),
      tasks: 2,
      visits: 3,
      samples: 0,
    },
  ],
  trend: [],
  options: { workflows: [], repositories: [], agent_profile_ids: [], models: [] },
};

const cell = (column: string) =>
  within(screen.getByTestId("workflow-stats-step")).getByText(
    (_, element) => element?.getAttribute("data-column") === column,
  ).textContent;

beforeEach(() => {
  mocks.search = "model=m1&range=week";
  mocks.stats.mockReset().mockResolvedValue(report);
  mocks.tasks.mockReset().mockResolvedValue({
    total: 1,
    tasks: [{ task_id: "t1", title: "Migrate tokens", measure: measure(20_000, 2), visits: 1 }],
  });
  mocks.replace.mockReset();
});
afterEach(cleanup);

describe("Stats > Workflows", () => {
  it("requests the URL filters and shows rows that follow the chosen metric and matching tasks", async () => {
    render(<WorkflowUsagePageClient workspaceId="ws" />);

    await screen.findByTestId(STATS_TABLE);
    // Workflows does not depend on usage history, which is off here.
    expect(screen.getByRole("tab", { name: "Workflows" })).toBeTruthy();
    expect(screen.queryByRole("tab", { name: "Token Usage" })).toBeNull();
    expect(mocks.stats).toHaveBeenCalledWith(
      "ws",
      expect.objectContaining({ range: "week", model: "m1" }),
    );
    expect([cell("value"), cell("perTask"), cell("share")]).toEqual(["$4.00", "$2.00", "100%"]);
    expect(screen.getByTestId("workflow-stats-completed").textContent).toContain("$1.50");

    fireEvent.click(screen.getByRole("radio", { name: /Turns/ }));
    expect([cell("value"), cell("perTask")]).toEqual(["4", "2"]);

    fireEvent.click(screen.getByRole("button", { name: /Review/ }));
    const tasks = await screen.findByTestId("workflow-stats-tasks");
    await waitFor(() => expect(tasks.textContent).toContain("Migrate tokens"));
    expect(mocks.tasks).toHaveBeenCalledWith(
      "ws",
      "review",
      expect.objectContaining({ model: "m1" }),
      0,
    );
    expect(
      within(tasks)
        .getByRole("link", { name: /Migrate tokens.*Open whole-task breakdown/ })
        .getAttribute("href"),
    ).toBe("/t/t1?panel=workflow-usage");
  });

  it("marks partial cost and never shows an unpriced amount as zero", async () => {
    const partial = { ...measure(30_000, 2).usage, cost: { subcents: "20000", partial: true } };
    const unpriced = { ...measure(0, 1).usage, cost: undefined };
    const free = measure(0, 1).usage;
    mocks.stats.mockResolvedValue({
      ...report,
      summary: {
        ...report.summary,
        repeat: partial,
        completed: { tasks: 2, usage: partial },
        unreconciled_tasks: 1,
      },
      trend: [
        { start: "2026-01-01T00:00:00Z", tasks: 1, usage: unpriced },
        { start: "2026-01-02T00:00:00Z", tasks: 1, usage: free },
      ],
    });
    render(<WorkflowUsagePageClient workspaceId="ws" />);

    const completed = await screen.findByTestId("workflow-stats-completed");
    expect(completed.textContent).toContain("$1.00+");
    expect(screen.getByTestId("workflow-stats-rework").textContent).toContain("$2.00+");
    expect(within(completed).getByRole("img", { name: /Jan 1: Unknown/ })).toBeTruthy();
    expect(within(completed).getByRole("img", { name: /Jan 2: \$0\.00/ })).toBeTruthy();
    expect(screen.getByText(/1 task is left out/)).toBeTruthy();
  });

  it("says so when nothing was completed or done again", async () => {
    mocks.stats.mockResolvedValue({
      ...report,
      summary: {
        ...report.summary,
        return_tasks: 0,
        completed: { tasks: 0, usage: { ...measure(0, 0).usage, cost: undefined } },
      },
    });
    render(<WorkflowUsagePageClient workspaceId="ws" />);

    const cards = [
      await screen.findByTestId("workflow-stats-completed"),
      screen.getByTestId("workflow-stats-rework"),
    ].map((card) => card.textContent);
    expect(cards[0]).toContain("No completed tasks yet");
    expect(cards[1]).toContain("No rework");
    expect(cards.join()).not.toMatch(/Unknown|\$/);
  });

  it("keeps the report when a reload fails and offers Retry", async () => {
    const view = render(<WorkflowUsagePageClient workspaceId="ws" />);
    await screen.findByTestId(STATS_TABLE);

    mocks.stats.mockRejectedValue(new Error("down"));
    mocks.search = "range=month";
    await act(async () => view.rerender(<WorkflowUsagePageClient workspaceId="ws" />));

    expect(await screen.findByRole("alert")).toBeTruthy();
    expect(screen.getByTestId(STATS_TABLE)).toBeTruthy();

    mocks.stats.mockResolvedValue(report);
    await act(async () => fireEvent.click(screen.getByRole("button", { name: "Retry" })));
    await waitFor(() => expect(screen.queryByRole("alert")).toBeNull());
  });
});

describe("Stats > Workflows stale and partial reports", () => {
  it("binds a report kept after a failed filter change to its own filters", async () => {
    mocks.search = "range=month";
    const view = render(<WorkflowUsagePageClient workspaceId="ws" />);
    await screen.findByTestId(STATS_TABLE);

    mocks.stats.mockRejectedValue(new Error("down"));
    mocks.search = "range=week";
    view.rerender(<WorkflowUsagePageClient workspaceId="ws" />);

    await screen.findByTestId("workflow-stats-stale");
    fireEvent.click(screen.getByRole("button", { name: "Copy Stats" }));
    expect(mocks.copy.mock.lastCall?.[0]).toContain("Workflows (30 days)");
    fireEvent.click(screen.getByRole("button", { name: /Review/ }));
    await waitFor(() =>
      expect(mocks.tasks).toHaveBeenLastCalledWith(
        "ws",
        "review",
        expect.objectContaining({ range: "month" }),
        0,
      ),
    );

    view.rerender(<WorkflowUsagePageClient workspaceId={undefined} />);
    expect(screen.queryByTestId(STATS_TABLE)).toBeNull();
    expect(screen.getByRole("button", { name: "Copy Stats" }).hasAttribute("disabled")).toBe(true);
  });

  it.each([
    ["a completed cohort", { completed: { tasks: 1, usage: measure(500, 1).usage } }, true],
    ["only unreconciled tasks", { completed: { tasks: 0, usage: measure(0, 0).usage } }, false],
  ])("keeps disclosures and %s without step rows", async (_, summary, hasCohort) => {
    mocks.stats.mockResolvedValue({
      ...report,
      steps: [],
      summary: { ...report.summary, ...summary, unreconciled_tasks: 2 },
    });
    render(<WorkflowUsagePageClient workspaceId="ws" />);

    expect(await screen.findByText(/2 tasks are left out/)).toBeTruthy();
    expect(screen.getByText(/1 completed task has no recorded completion time/)).toBeTruthy();
    expect(screen.queryByTestId("workflow-stats-summary") !== null).toBe(hasCohort);
    expect(screen.queryByTestId("workflow-stats-empty") !== null).toBe(!hasCohort);
    expect(screen.queryByTestId(STATS_TABLE)).toBeNull();
  });
});
