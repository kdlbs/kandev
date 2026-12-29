import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { TooltipProvider } from "@kandev/ui/tooltip";
import type { SessionUsageTotals, UsageTurn } from "@/lib/types/conversation-usage";
import type { TaskWorkflowUsage } from "@/lib/types/workflow-usage";

const mocks = vi.hoisted(() => ({
  isMobile: false,
  isFinePointer: true,
  touchDrawer: false,
  loadTurnDetail: vi.fn(),
  refreshUsage: vi.fn(),
  usage: null as unknown,
  workflow: null as unknown,
  loadEarlier: vi.fn(),
}));
const USAGE_TRIGGER_TEST_ID = "conversation-usage-trigger";

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({
    isMobile: mocks.isMobile,
    isFinePointer: mocks.isFinePointer,
  }),
}));
vi.mock("@/hooks/use-compact-task-chrome", () => ({
  useTouchDrawer: () => mocks.touchDrawer,
}));
vi.mock("@/hooks/domains/session/use-conversation-usage", () => ({
  useConversationUsage: () => ({
    ...(mocks.usage ?? {
      totals: {
        scope: "session",
        scope_id: "session-1",
        tokens_total: 1200,
        cost_subcents_decimal: "150000",
        event_count: 1,
        unpriced_event_count: 0,
        estimated_event_count: 0,
      } as SessionUsageTotals,
      latestTurn: {
        turn_id: "turn-1",
        completeness: "exact",
        direct: {
          input_tokens: 400,
          cached_read_tokens: 600,
          cached_write_tokens: 0,
          output_tokens: 200,
          thought_tokens: 0,
          total_tokens: 1200,
          output_complete: true,
          event_count: 1,
          unpriced_count: 0,
          cost_subcents: "150000",
          overflow: false,
        },
        child: {
          input_tokens: 0,
          cached_read_tokens: 0,
          cached_write_tokens: 0,
          output_tokens: 0,
          thought_tokens: 0,
          total_tokens: 0,
          output_complete: true,
          event_count: 0,
          unpriced_count: 0,
          overflow: false,
        },
        total: {
          input_tokens: 400,
          cached_read_tokens: 600,
          cached_write_tokens: 0,
          output_tokens: 200,
          thought_tokens: 0,
          total_tokens: 1200,
          output_complete: true,
          event_count: 1,
          unpriced_count: 0,
          cost_subcents: "150000",
          overflow: false,
        },
        cost_sources: ["models_dev_list"],
        last_response: {
          usage_event_id: "usage-1",
          provider_response_id: "response-1",
          input_tokens: 1000,
          cached_read_tokens: 600,
          output_tokens: 200,
          reasoning_output_tokens: 80,
          total_tokens: 1200,
          cost_source: "models_dev_list",
          estimated: false,
          occurred_at: "2026-09-24T00:00:00Z",
        },
      } as UsageTurn,
      detail: null,
      loading: false,
      error: false,
    }),
    refresh: mocks.refreshUsage,
    loadTurnDetail: mocks.loadTurnDetail,
  }),
}));
vi.mock("@/hooks/domains/session/use-workflow-usage", () => ({
  useWorkflowUsage: () => ({
    data: mocks.workflow,
    loading: false,
    error: false,
    refresh: vi.fn(),
    loadEarlier: mocks.loadEarlier,
  }),
}));
vi.mock("@/hooks/domains/task/use-open-workflow-usage", () => ({
  useOpenWorkflowUsage: () => vi.fn(),
}));
vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({ agentProfiles: { items: [] } }),
}));
vi.mock("@/components/task/mobile/mobile-picker-sheet", () => ({
  MobilePickerSheet: ({
    open,
    title,
    children,
    contentTestId,
  }: {
    open: boolean;
    title: string;
    children: React.ReactNode;
    contentTestId?: string;
  }) =>
    open ? (
      <section role="dialog" aria-label={title} data-testid={contentTestId}>
        <header>
          <h2>{title}</h2>
        </header>
        {children}
      </section>
    ) : null,
}));

import { ConversationUsageDisplay } from "./conversation-usage-display";

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  mocks.isMobile = false;
  mocks.isFinePointer = true;
  mocks.touchDrawer = false;
  mocks.usage = null;
  mocks.workflow = null;
});

describe("ConversationUsageDisplay triggers", () => {
  it("shows an icon-only desktop trigger with its accessible Usage name", () => {
    render(
      <TooltipProvider>
        <ConversationUsageDisplay taskId="task-1" sessionId="session-1" />
      </TooltipProvider>,
    );

    const trigger = screen.getByRole("button", { name: "Usage" });
    expect(trigger.textContent).toBe("");
    expect(trigger.className).toContain("h-6");
    expect(trigger.className).toContain("w-6");
  });

  it("opens the touch drawer with the latest usage and requests persisted response detail", () => {
    mocks.touchDrawer = true;
    render(
      <TooltipProvider>
        <ConversationUsageDisplay taskId="task-1" sessionId="session-1" />
      </TooltipProvider>,
    );
    const trigger = screen.getByTestId(USAGE_TRIGGER_TEST_ID);

    expect(trigger.className).toContain("h-11");
    fireEvent.click(trigger);

    expect(screen.getByRole("dialog", { name: "Conversation usage" })).toBeTruthy();
    expect(screen.getByTestId("usage-turn-summary").textContent).toContain("1,200");
    expect(mocks.refreshUsage).toHaveBeenCalledTimes(1);
    expect(mocks.loadTurnDetail).toHaveBeenCalledWith("turn-1");
    expect(screen.queryByTestId("usage-turn-details")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Last turn details" }));
    expect(screen.getByTestId("usage-last-response").textContent).toContain("80");
    expect(screen.getByRole("button", { name: "View response details" }).className).toContain(
      "min-h-11",
    );
    const closeButtons = screen.getAllByRole("button", { name: "Close" });
    expect(closeButtons.map((button) => button.className)).toEqual([
      expect.stringContaining("size-11"),
    ]);
  });

  it("uses the phone drawer and touch-sized trigger at a narrow fine-pointer breakpoint", () => {
    mocks.isMobile = true;
    render(
      <TooltipProvider>
        <ConversationUsageDisplay taskId="task-1" sessionId="session-1" />
      </TooltipProvider>,
    );

    const trigger = screen.getByRole("button", { name: "Usage" });
    expect(trigger.className).toContain("h-11");
    expect(trigger.className).toContain("w-11");
    fireEvent.click(trigger);

    expect(screen.getByRole("dialog", { name: "Conversation usage" })).toBeTruthy();
  });

  it("uses the shared touch drawer policy for a coarse pointer outside the phone breakpoint", () => {
    mocks.touchDrawer = true;
    render(
      <TooltipProvider>
        <ConversationUsageDisplay taskId="task-1" sessionId="session-1" />
      </TooltipProvider>,
    );

    const trigger = screen.getByRole("button", { name: "Usage" });
    expect(trigger.className).toContain("h-11");
    expect(trigger.className).toContain("w-11");
    fireEvent.click(trigger);

    expect(screen.getByRole("dialog", { name: "Conversation usage" })).toBeTruthy();
  });
});

describe("ConversationUsageDisplay coverage", () => {
  it("shows the coverage note only when the backend marks the session incomplete", () => {
    mocks.touchDrawer = true;
    mocks.usage = {
      totals: {
        scope: "session",
        scope_id: "session-1",
        tokens_total: 1200,
        cost_subcents_decimal: "150000",
        event_count: 1,
        unpriced_event_count: 0,
        estimated_event_count: 0,
        coverage_complete: false,
      } as SessionUsageTotals,
      latestTurn: null,
    };
    render(
      <TooltipProvider>
        <ConversationUsageDisplay taskId="task-1" sessionId="session-1" />
      </TooltipProvider>,
    );
    fireEvent.click(screen.getByTestId(USAGE_TRIGGER_TEST_ID));
    expect(screen.getByText("Some usage was not recorded. Actual use may be higher.")).toBeTruthy();

    cleanup();
    mocks.usage = {
      totals: {
        scope: "session",
        scope_id: "session-1",
        tokens_total: 1200,
        cost_subcents_decimal: "150000",
        event_count: 1,
        unpriced_event_count: 0,
        estimated_event_count: 0,
      } as SessionUsageTotals,
      latestTurn: null,
    };
    render(
      <TooltipProvider>
        <ConversationUsageDisplay taskId="task-1" sessionId="session-1" />
      </TooltipProvider>,
    );
    fireEvent.click(screen.getByTestId(USAGE_TRIGGER_TEST_ID));
    expect(screen.queryByText("Some usage was not recorded. Actual use may be higher.")).toBeNull();
  });

  it("keeps Usage available for a gap-only session with no ledger rows", () => {
    mocks.touchDrawer = true;
    mocks.usage = {
      totals: {
        scope: "session",
        scope_id: "session-1",
        tokens_in: 0,
        tokens_cached_read: 0,
        tokens_cached_write: 0,
        tokens_out: 0,
        tokens_thought: 0,
        tokens_total: 0,
        cost_subcents: 0,
        cost_subcents_decimal: "0",
        event_count: 0,
        estimated_event_count: 0,
        unpriced_event_count: 0,
        output_tokens_complete: true,
        coverage_complete: false,
        first_event_at: null,
        last_event_at: null,
      } as SessionUsageTotals,
      latestTurn: null,
    };
    render(
      <TooltipProvider>
        <ConversationUsageDisplay taskId="task-1" sessionId="session-1" />
      </TooltipProvider>,
    );

    fireEvent.click(screen.getByTestId(USAGE_TRIGGER_TEST_ID));
    expect(screen.getByText("Some usage was not recorded. Actual use may be higher.")).toBeTruthy();
    expect(screen.getAllByText("Not available")).toHaveLength(2);
    expect(screen.queryByText("$0.00")).toBeNull();
    expect(screen.queryByText("Total tokens")).toBeNull();
  });
});

describe("ConversationUsageDisplay subscription disclosure", () => {
  it("Antigravity subscription cost disclosure", () => {
    mocks.touchDrawer = true;
    const { rerender } = render(
      <TooltipProvider>
        <ConversationUsageDisplay taskId="task-1" sessionId="session-1" />
      </TooltipProvider>,
    );
    fireEvent.click(screen.getByTestId(USAGE_TRIGGER_TEST_ID));
    expect(screen.queryByTestId("usage-subscription-cost-disclosure")).toBeNull();

    rerender(
      <TooltipProvider>
        <ConversationUsageDisplay taskId="task-1" sessionId="session-1" subscriptionBilling />
      </TooltipProvider>,
    );

    const disclosure = screen.getByTestId("usage-subscription-cost-disclosure");
    expect(disclosure.textContent).toContain("not an additional Google subscription bill");
    expect(disclosure.textContent).toContain("/usage");
    expect(disclosure.textContent).toContain("native account allowance report");
  });
});

describe("ConversationUsageDisplay read failures", () => {
  it("does not describe a failed read as pending", () => {
    mocks.touchDrawer = true;
    mocks.usage = { totals: null, error: true, refresh: vi.fn() };
    render(
      <TooltipProvider>
        <ConversationUsageDisplay taskId="task-1" sessionId="session-1" />
      </TooltipProvider>,
    );
    fireEvent.click(screen.getByRole("button", { name: "Usage" }));
    expect(screen.getByRole("alert")).toBeTruthy();
    expect(screen.getByRole("dialog").textContent).not.toContain("Usage pending");
  });
  it("shows the recorded total alongside a refresh error", () => {
    mocks.touchDrawer = true;
    mocks.usage = {
      totals: {
        event_count: 1,
        tokens_total: 1200,
        cost_subcents_decimal: "150000",
        unpriced_event_count: 0,
        estimated_event_count: 0,
      },
      error: true,
      refresh: vi.fn(),
    };
    render(
      <TooltipProvider>
        <ConversationUsageDisplay taskId="task-1" sessionId="session-1" />
      </TooltipProvider>,
    );
    fireEvent.click(screen.getByRole("button", { name: "Usage" }));
    expect(screen.getByRole("alert")).toBeTruthy();
    expect(screen.getByRole("dialog").textContent).toContain("1,200");
  });
});

describe("ConversationUsageDisplay load failure", () => {
  it("shows one error whose retry reloads the summary and the turn details", () => {
    mocks.touchDrawer = true;
    const breakdown = { input_tokens: 0, output_tokens: 0, total_tokens: 0 };
    mocks.usage = {
      totals: null,
      latestTurn: {
        turn_id: "turn-1",
        completeness: "exact",
        direct: breakdown,
        child: breakdown,
        total: breakdown,
        cost_sources: [],
      },
      detail: { key: "", turnId: "turn-1", turn: null, loading: false, error: true },
      loading: false,
      error: true,
    };
    render(
      <TooltipProvider>
        <ConversationUsageDisplay taskId="task-1" sessionId="session-1" />
      </TooltipProvider>,
    );
    fireEvent.click(screen.getByTestId(USAGE_TRIGGER_TEST_ID));
    expect(screen.getAllByRole("alert")).toHaveLength(1);

    mocks.refreshUsage.mockClear();
    mocks.loadTurnDetail.mockClear();
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    expect(mocks.refreshUsage).toHaveBeenCalledTimes(1);
    expect(mocks.loadTurnDetail).toHaveBeenCalledWith("turn-1");
  });
});

describe("ConversationUsageDisplay refreshed usage", () => {
  it("keeps the refreshed latest turn ahead of stale loaded detail", () => {
    mocks.touchDrawer = true;
    const makeTurn = (turnId: string, tokens: number): UsageTurn => {
      const breakdown = {
        input_tokens: tokens,
        cached_read_tokens: 0,
        cached_write_tokens: 0,
        output_tokens: 0,
        thought_tokens: 0,
        total_tokens: tokens,
        output_complete: true,
        event_count: 1,
        unpriced_count: 0,
        overflow: false,
      };
      return {
        turn_id: turnId,
        completeness: "exact",
        direct: breakdown,
        child: { ...breakdown, input_tokens: 0, total_tokens: 0, event_count: 0 },
        total: breakdown,
        cost_sources: [],
        last_response: {
          usage_event_id: `usage-${turnId}`,
          input_tokens: tokens,
          cached_read_tokens: 0,
          output_tokens: 0,
          total_tokens: tokens,
          cost_source: "unpriced",
          estimated: false,
          occurred_at: "2026-09-24T00:00:00Z",
        },
      };
    };
    const latestTurn = makeTurn("turn-new", 1200);
    mocks.usage = {
      totals: {
        scope: "session",
        scope_id: "session-1",
        tokens_in: 1200,
        tokens_cached_read: 0,
        tokens_cached_write: 0,
        tokens_out: 0,
        tokens_thought: 0,
        tokens_total: 1200,
        cost_subcents: 0,
        event_count: 2,
        estimated_event_count: 0,
        unpriced_event_count: 2,
        output_tokens_complete: true,
        first_event_at: null,
        last_event_at: null,
      } as SessionUsageTotals,
      latestTurn,
      detail: {
        key: "task-1\u0000session-1",
        turnId: "turn-old",
        turn: makeTurn("turn-old", 800),
        loading: false,
        error: false,
      },
      loading: false,
      error: false,
      refresh: vi.fn(),
      loadTurnDetail: mocks.loadTurnDetail,
    };

    render(
      <TooltipProvider>
        <ConversationUsageDisplay taskId="task-1" sessionId="session-1" />
      </TooltipProvider>,
    );
    fireEvent.click(screen.getByTestId(USAGE_TRIGGER_TEST_ID));

    const summary = screen.getByTestId("usage-turn-summary").textContent;
    expect(summary).toContain("1,200");
    expect(summary).not.toContain("800");
  });
});

function workflowFixture(): TaskWorkflowUsage {
  const measure = {
    agent_time: { ms: 60_000 },
    usage: {
      tokens: { in: "0", cached_read: "0", cached_write: "0", out: "0", thought: "0", total: "9" },
      cost: { subcents: "20000", partial: true },
      events: 2,
      unpriced_events: 1,
      estimated_events: 0,
    },
    turns: 2,
    unpriced_turns: 1,
    covered_turns: 1,
  };
  return {
    task_id: "task-1",
    as_of: "2026-12-28T10:00:00Z",
    workflow_name: "Feature",
    session_count: 1,
    totals: measure,
    steps: [{ key: "impl", name: "Implement", measure, visit_count: 41, visits: [] }],
    visit_count: 41,
    hidden_visits: 40,
    next_before: "41",
  };
}

describe("ConversationUsageDisplay token mix and turns", () => {
  it("splits the session total and marks the last turn, without a zero for a missing one", () => {
    mocks.touchDrawer = true;
    const total = (tokens: number, events: number) => ({
      total_tokens: tokens,
      event_count: events,
    });
    const turn = (id: string, tokens: number, events = 1) => ({
      turn_id: id,
      completeness: "exact",
      total: total(tokens, events),
      cost_sources: [],
    });
    const turns = [turn("c", 700), turn("b", 0, 0), turn("a", 500)];
    mocks.usage = {
      totals: {
        event_count: 2,
        tokens_in: 100,
        tokens_cached_read: 800,
        tokens_cached_write: 100,
        tokens_out: 200,
        tokens_thought: 0,
        tokens_total: 1200,
        unpriced_event_count: 2,
        estimated_event_count: 0,
        cost_subcents_decimal: "0",
      },
      latestTurn: turns[0],
      turns,
    };
    render(
      <TooltipProvider>
        <ConversationUsageDisplay taskId="task-1" sessionId="session-1" />
      </TooltipProvider>,
    );
    fireEvent.click(screen.getByTestId(USAGE_TRIGGER_TEST_ID));

    const content = screen.getByTestId("conversation-usage-content");
    expect(content.textContent).toContain("From cache80%");
    expect(content.textContent).not.toContain("$0.00");
    const names = (testId: string) =>
      within(screen.getByTestId(testId))
        .getAllByRole("img")
        .map((mark) => mark.getAttribute("aria-label"));
    expect(names("usage-token-mix")).toEqual([
      "Cached input: 800, 67%",
      "Input: 100, 8%",
      "Cache-write input: 100, 8%",
      "Output: 200, 17%",
    ]);
    expect(names("usage-turn-chart")).toEqual([
      "2 turns earlier: 500 tokens",
      "1 turn earlier: Not available",
      "Last turn: 700 tokens",
    ]);
  });
});

describe("ConversationUsageDisplay workflow tab", () => {
  it("keeps Conversation as the default and states how many visits are hidden", () => {
    mocks.workflow = workflowFixture();
    mocks.touchDrawer = true;
    render(
      <TooltipProvider>
        <ConversationUsageDisplay taskId="task-1" sessionId="session-1" />
      </TooltipProvider>,
    );
    fireEvent.click(screen.getByTestId(USAGE_TRIGGER_TEST_ID));
    expect(screen.getByTestId("usage-turn-summary")).toBeTruthy();
    expect(screen.queryByTestId("workflow-usage-summary")).toBeNull();

    fireEvent.mouseDown(screen.getByRole("tab", { name: "Workflow" }), { button: 0 });

    const step = screen.getByTestId("workflow-usage-step");
    expect(step.textContent).toContain("$2.00+");
    expect(step.textContent).toContain("1 of 2 turns have no price");
    expect(screen.getByText("40 earlier visits not shown")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Load earlier visits" }));
    expect(mocks.loadEarlier).toHaveBeenCalledTimes(1);
  });
});
