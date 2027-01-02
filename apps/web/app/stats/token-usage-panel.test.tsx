import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { TokenUsageAggregate } from "./token-usage-utils";
import { retainedReport, retainedRow } from "./token-usage.test-helpers";
import { tokenUsageAgentEntryKey } from "./token-usage-series";

const CLAUDE_TASK_TITLE = "Claude task";
const CLAUDE_MODEL_LABEL = "claude-sonnet · anthropic";

const mocks = vi.hoisted(() => ({
  fetchTokenUsage: vi.fn(),
  mobile: false,
}));

vi.mock("@/lib/api/domains/stats-api", () => ({ fetchTokenUsage: mocks.fetchTokenUsage }));
vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: mocks.mobile }),
}));

import { buildTokenUsageDetailsQueries, TokenUsageDetailPanel } from "./token-usage-panel";

function detailRow(overrides: Partial<TokenUsageAggregate> = {}): TokenUsageAggregate {
  return {
    ...retainedRow({
      key: "agent-row",
      period: "2026-03-08",
      model: "claude-sonnet",
      provider: "anthropic",
      agent: "claude-code",
      model_count: 2,
      task_id: "task-1",
      task_title: CLAUDE_TASK_TITLE,
      task_available: true,
      session_id: "session-1",
      session_available: true,
    }),
    key: "agent-row",
    label: "Claude Code",
    secondary: "",
    period: "2026-03-08",
    provider: "anthropic",
    coverage: "complete",
    ...overrides,
  };
}

function report(rows: ReturnType<typeof retainedRow>[]) {
  return retainedReport({ rows, total_rows: rows.length, has_range_data: true });
}

afterEach(cleanup);
beforeEach(() => {
  mocks.fetchTokenUsage.mockReset();
  mocks.mobile = false;
});

describe("token usage detail requests", () => {
  it("uses the selected model, agent, task or session for at most two lists", () => {
    const row = detailRow();

    expect(buildTokenUsageDetailsQueries(row, "models", "all", "all", "UTC")).toEqual({
      tasks: {
        group: "task",
        query: expect.objectContaining({ model: "claude-sonnet", provider: "anthropic" }),
      },
    });
    expect(buildTokenUsageDetailsQueries(row, "agents", "all", "all", "UTC")).toEqual({
      tasks: { group: "task", query: expect.objectContaining({ agent: "claude-code" }) },
      models: { group: "model", query: expect.objectContaining({ agent: "claude-code" }) },
    });
    expect(buildTokenUsageDetailsQueries(row, "tasks", "all", "all", "UTC")).toEqual({
      models: { group: "model", query: expect.objectContaining({ taskId: "task-1" }) },
    });
    expect(buildTokenUsageDetailsQueries(row, "sessions", "all", "all", "UTC")).toEqual({
      models: { group: "model", query: expect.objectContaining({ sessionId: "session-1" }) },
    });
  });

  it("uses half-open local calendar bounds across daylight saving changes", () => {
    const queries = buildTokenUsageDetailsQueries(
      detailRow({ period: "2026-03-08" }),
      "daily",
      "all",
      "all",
      "America/New_York",
    );

    expect(queries.tasks?.query).toMatchObject({
      start: "2026-03-08T05:00:00.000Z",
      end: "2026-03-09T04:00:00.000Z",
    });
    expect(queries.models?.query).toEqual(queries.tasks?.query);
  });
});

describe("token usage detail lists", () => {
  it("keeps the successful agent model list visible while the task list retries independently", async () => {
    mocks.fetchTokenUsage.mockImplementation((_workspace, _options, _range, group) => {
      if (
        group === "task" &&
        mocks.fetchTokenUsage.mock.calls.filter((call) => call[3] === "task").length === 1
      ) {
        return Promise.reject(Object.assign(new Error("temporary"), { status: 500 }));
      }
      const rows =
        group === "task"
          ? [
              retainedRow({
                key: "task-row",
                task_id: "task-1",
                task_title: "Claude task",
                task_available: true,
              }),
            ]
          : [retainedRow({ key: "model-row", model: "claude-sonnet", provider: "anthropic" })];
      return Promise.resolve(report(rows));
    });
    const onClose = vi.fn();
    render(
      <TokenUsageDetailPanel
        workspaceId="workspace-1"
        range="all"
        timezone="UTC"
        provider="all"
        agent="all"
        totals={detailRow()}
        entryColors={new Map()}
        row={detailRow()}
        view="agents"
        limitations={[]}
        open
        onClose={onClose}
        returnFocus={vi.fn()}
      />,
    );

    const tasks = await screen.findByRole("region", { name: "Most expensive tasks" });
    await within(tasks).findByRole("button", { name: "Retry" });
    expect(screen.getByText(CLAUDE_MODEL_LABEL)).toBeTruthy();
    fireEvent.click(within(tasks).getByRole("button", { name: "Retry" }));
    expect(await within(tasks).findByText(CLAUDE_TASK_TITLE)).toBeTruthy();
    expect(screen.getByText(CLAUDE_MODEL_LABEL)).toBeTruthy();
    expect(mocks.fetchTokenUsage).toHaveBeenCalledTimes(3);
  });

  it("keeps an archived task link in the selected row source details", async () => {
    mocks.fetchTokenUsage.mockResolvedValue(report([]));
    render(
      <TokenUsageDetailPanel
        workspaceId="workspace-1"
        range="all"
        timezone="UTC"
        provider="all"
        agent="all"
        totals={detailRow()}
        entryColors={new Map()}
        row={detailRow({ task_available: true, task_archived: true })}
        view="tasks"
        limitations={[]}
        open
        onClose={vi.fn()}
        returnFocus={vi.fn()}
      />,
    );

    await screen.findByText("No model usage");
    fireEvent.click(screen.getByText("Sources and coverage"));
    expect(screen.getByRole("link", { name: "Claude task" }).getAttribute("href")).toBe(
      "/t/task-1",
    );
  });
});

describe("token usage detail behavior", () => {
  it("closes desktop details on Escape", () => {
    mocks.fetchTokenUsage.mockResolvedValue(report([]));
    const onClose = vi.fn();
    render(
      <TokenUsageDetailPanel
        workspaceId="workspace-1"
        range="all"
        timezone="UTC"
        provider="all"
        agent="all"
        totals={detailRow()}
        entryColors={new Map()}
        row={detailRow()}
        view="agents"
        limitations={[]}
        open
        onClose={onClose}
        returnFocus={vi.fn()}
      />,
    );

    fireEvent.keyDown(document, { key: "Escape" });
    expect(onClose).toHaveBeenCalledOnce();
  });

  it("shows cost and token shares, the complete token breakdown and the chart color", async () => {
    mocks.fetchTokenUsage.mockResolvedValue(report([]));
    const row = detailRow({
      input_tokens: 40,
      output_tokens: 10,
      cache_read_tokens: 2,
      cache_write_tokens: 3,
      reasoning_tokens: 5,
      total_tokens: 60,
      cost_subcents: 5000,
      effective_cost_per_million: 83.3,
    });
    const totals = detailRow({ total_tokens: 120, cost_subcents: 10000 });
    const { container } = render(
      <TokenUsageDetailPanel
        workspaceId="workspace-1"
        range="all"
        timezone="UTC"
        provider="all"
        agent="all"
        totals={totals}
        entryColors={new Map([[tokenUsageAgentEntryKey(row.agent), 2]])}
        row={row}
        view="agents"
        limitations={[]}
        open
        onClose={vi.fn()}
        returnFocus={vi.fn()}
      />,
    );

    const panel = await screen.findByTestId("token-usage-details-panel");
    expect(within(panel).getByText("Cost share")).toBeTruthy();
    expect(within(panel).getByText("Token share")).toBeTruthy();
    expect(within(panel).getAllByText("50%")).toHaveLength(2);
    expect(within(panel).getByText("Token breakdown")).toBeTruthy();
    expect(within(panel).getByText("Reasoning")).toBeTruthy();
    expect(within(panel).getByText("5")).toBeTruthy();
    expect(container.querySelector('[aria-hidden="true"]')?.className).toContain(
      "bg-[var(--usage-entry-3)]",
    );
  });
});
