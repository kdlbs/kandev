import type { PRStats } from "@/lib/types/github";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({
  query: "",
  fetchGitHubStats: vi.fn(),
  sections: undefined as unknown,
  retrySection: vi.fn(),
  replace: vi.fn(),
  copy: vi.fn(),
}));

vi.mock("@/lib/routing/client-router", () => ({
  useRouter: () => ({ replace: mocks.replace }),
  usePathname: () => "/stats",
  useSearchParams: () => new URLSearchParams(mocks.query),
}));

vi.mock("@/hooks/use-copy-to-clipboard", () => ({
  useCopyToClipboard: () => ({ copied: false, copy: mocks.copy }),
}));

vi.mock("@/components/page-shell", () => ({
  PageShell: ({ title, subtitle, actions, children }: Record<string, React.ReactNode>) => (
    <section>
      <h1>{title}</h1>
      {subtitle && <p>{subtitle}</p>}
      {actions}
      {children}
    </section>
  ),
}));

vi.mock("@kandev/ui/card", () => ({
  Card: ({ children, ...props }: Record<string, unknown>) => (
    <article {...props}>{children as React.ReactNode}</article>
  ),
  CardHeader: ({ children }: Record<string, React.ReactNode>) => <header>{children}</header>,
  CardTitle: ({ children }: Record<string, React.ReactNode>) => <h2>{children}</h2>,
  CardContent: ({ children }: Record<string, React.ReactNode>) => <div>{children}</div>,
}));

vi.mock("@kandev/ui/button", () => ({
  Button: ({ children, ...props }: Record<string, unknown>) => (
    <button {...props}>{children as React.ReactNode}</button>
  ),
}));

vi.mock("@kandev/ui/toggle-group", () => ({
  ToggleGroup: ({ children }: Record<string, React.ReactNode>) => <div>{children}</div>,
  ToggleGroupItem: ({ children }: Record<string, React.ReactNode>) => <span>{children}</span>,
}));

vi.mock("./overview-activity", () => ({
  ActivityHeatmap: () => <div>Activity data</div>,
}));
vi.mock("./overview-completed-chart", () => ({
  CompletedTasksChart: () => <div>Completed data</div>,
}));

vi.mock("./stats-skeletons", () => ({
  ActivitySkeleton: () => <div>Activity loading</div>,
  CompletedTasksSkeleton: () => <div>Charts loading</div>,
  OverviewTotalsSkeleton: () => <div>Overview loading</div>,
  RepositoryTableSkeleton: () => <div>Repositories loading</div>,
  TaskTimeSkeleton: () => <div>Tasks by time loading</div>,
}));

vi.mock("@/lib/api/domains/github-api", () => ({
  fetchGitHubStats: mocks.fetchGitHubStats,
}));

vi.mock("./stats-data", async () => {
  const actual = await vi.importActual<typeof import("./stats-data")>("./stats-data");
  return { ...actual, useStatsSections: vi.fn(() => mocks.sections) };
});

import { StatsPageClient } from "./stats-page-client";

const globalData = {
  total_tasks: 1,
  completed_tasks: 1,
  in_progress_tasks: 0,
  total_sessions: 1,
  total_turns: 1,
  total_messages: 1,
  total_user_messages: 1,
  total_tool_calls: 0,
  total_duration_ms: 1000,
  avg_turns_per_task: 1,
  avg_messages_per_task: 1,
  avg_duration_ms_per_task: 1000,
  avg_turn_duration_ms: 1000,
  avg_messages_per_turn: 1,
};

function readySections() {
  return {
    global: { kind: "ready", data: globalData },
    tasks: { kind: "ready", data: { task_stats: [], task_stats_has_more: false } },
    daily: { kind: "ready", data: [] },
    completed: { kind: "ready", data: [] },
    models: { kind: "ready", data: [] },
    repos: { kind: "ready", data: [] },
    git: {
      kind: "ready",
      data: { total_commits: 0, total_files_changed: 0, total_insertions: 0, total_deletions: 0 },
    },
    usage: { kind: "ready", data: null },
    retrySection: mocks.retrySection,
  };
}

beforeEach(() => {
  vi.clearAllMocks();
  mocks.query = "";
  mocks.fetchGitHubStats.mockReset().mockReturnValue(new Promise(() => {}));
});

afterEach(() => cleanup());

// @covers AC-INTEGRATIONS-GITHUB-PR-STATS-001.1, .3
it("shows only the current GitHub range", async () => {
  mocks.sections = readySections();
  const month = Promise.withResolvers<PRStats>();
  const week = Promise.withResolvers<PRStats>();
  const current: PRStats = {
    total_prs_created: 17,
    total_prs_reviewed: 2,
    total_comments: 4,
    ci_pass_rate: 1,
    approval_rate: 0.5,
    avg_time_to_merge_hours: 3,
    prs_by_day: [],
  };
  mocks.fetchGitHubStats
    .mockReturnValueOnce(month.promise)
    .mockReturnValueOnce(week.promise)
    .mockResolvedValueOnce(current);
  mocks.query = "range=invalid";
  const { rerender } = render(<StatsPageClient workspaceId="ws-1" />);
  mocks.query = "range=week";
  rerender(<StatsPageClient workspaceId="ws-1" />);
  rerender(<StatsPageClient workspaceId="ws-2" />);
  expect(mocks.fetchGitHubStats.mock.calls.map(([params]) => params)).toEqual([
    { workspace_id: "ws-1", range: "month" },
    { workspace_id: "ws-1", range: "week" },
    { workspace_id: "ws-2", range: "week" },
  ]);
  await screen.findByText("17");
  await act(async () => {
    week.resolve({ ...current, total_prs_created: 99 });
    month.reject(new Error("obsolete"));
  });
  expect(screen.getByText("17")).toBeTruthy();
});

describe("StatsPageClient", () => {
  beforeEach(() => {
    mocks.sections = {
      ...readySections(),
      daily: {
        kind: "error",
        message: "Statistics are temporarily unavailable. Try again.",
        retryable: true,
        data: [],
      },
    };
  });

  it("keeps a retained section visible and exposes an accessible retry", () => {
    render(<StatsPageClient workspaceId="ws-1" activeRange="month" />);

    expect(
      screen
        .getAllByRole("status")
        .some((status) => status.textContent?.includes("Statistics are temporarily unavailable")),
    ).toBe(true);
    expect(screen.getByText("Activity data")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Retry" }).hasAttribute("disabled")).toBe(false);

    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    expect(mocks.retrySection).toHaveBeenCalledWith("daily");
    expect(screen.getByRole("button", { name: "Copy" }).hasAttribute("disabled")).toBe(true);
  });

  it("disables the retry while the section request is active", () => {
    mocks.sections = {
      ...(mocks.sections as Record<string, unknown>),
      daily: {
        kind: "error",
        message: "Statistics are temporarily unavailable. Try again.",
        retryable: true,
        retrying: true,
        data: [],
      },
    };

    render(<StatsPageClient workspaceId="ws-1" activeRange="month" />);

    expect(screen.getByRole("button", { name: "Retry" }).hasAttribute("disabled")).toBe(true);
    expect(
      screen.getAllByRole("status").some((status) => status.textContent?.includes("Retrying…")),
    ).toBe(true);
  });

  it("keeps retained code change totals visible while the Git refresh fails", () => {
    const sections = readySections() as Record<string, unknown>;
    sections.git = {
      kind: "error",
      message: "Git activity is temporarily unavailable. Try again.",
      retryable: true,
      data: {
        total_commits: 2,
        total_files_changed: 3,
        total_insertions: 4,
        total_deletions: 1,
      },
    };
    mocks.sections = sections;

    render(<StatsPageClient workspaceId="ws-1" activeRange="month" />);

    const totals = screen.getByTestId("stats-overview-totals");
    expect(totals.textContent).toContain("+4");
    expect(totals.textContent).toContain("−1");
    expect(totals.textContent).toContain("Git activity is temporarily unavailable. Try again.");
  });

  it("enables Copy Stats only after all current sections are ready", () => {
    const { rerender } = render(<StatsPageClient workspaceId="ws-1" activeRange="month" />);
    const copyButton = screen.getByRole("button", { name: "Copy" });
    expect(copyButton.hasAttribute("disabled")).toBe(true);

    mocks.sections = readySections();
    rerender(<StatsPageClient workspaceId="ws-1" activeRange="month" />);
    expect(copyButton.hasAttribute("disabled")).toBe(false);
  });

  it("keeps all totals and Copy available when the optional cost read fails", () => {
    mocks.sections = {
      ...readySections(),
      usage: {
        kind: "error",
        message: "Usage history is temporarily unavailable.",
        retryable: true,
      },
    };
    render(<StatsPageClient workspaceId="ws-1" activeRange="month" />);

    expect(screen.getByTestId("stats-overview-totals").textContent).toContain("Sessions");
    expect(screen.getByTestId("stats-overview-totals").textContent).toContain("Unavailable");
    expect(screen.getByRole("button", { name: "Copy" }).hasAttribute("disabled")).toBe(false);
  });
});
