import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { retainedReport, retainedRow } from "./token-usage.test-helpers";
import type { TokenUsageLoadState } from "./token-usage-data";

const QUERY_KEY = "query";
const COPY_STATS_LABEL = "Copy Stats";
const EMPTY_HISTORY_TEST_ID = "token-usage-empty-history";
const EMPTY_RANGE_TEST_ID = "token-usage-empty-range";
const MOBILE_COPY_STATS_TEST_ID = "token-usage-mobile-copy-button";
const MOBILE_RANGE_TEST_ID = "token-usage-mobile-range";
const MOBILE_TOTALS_TEST_ID = "token-usage-mobile-totals";
const SUMMARY_TEST_ID = "token-usage-summary";
const TOPBAR_ACTIONS_TEST_ID = "token-usage-topbar-actions";

const mocks = vi.hoisted(() => ({
  state: null as TokenUsageLoadState | null,
  copy: vi.fn(),
  replace: vi.fn(),
}));
vi.mock("./token-usage-data", async () => ({
  ...(await vi.importActual<typeof import("./token-usage-data")>("./token-usage-data")),
  useTokenUsage: () => mocks.state,
}));
vi.mock("@/hooks/domains/plugins/use-plugins", () => ({ usePlugins: () => ({ items: [] }) }));
vi.mock("@/hooks/use-copy-to-clipboard", () => ({
  useCopyToClipboard: () => ({ copy: mocks.copy, copied: false }),
}));
vi.mock("@/lib/routing/client-router", () => ({
  useRouter: () => ({ replace: mocks.replace }),
  usePathname: () => "/stats/token-usage",
  useSearchParams: () => new URLSearchParams(),
}));
vi.mock("@/components/page-shell", () => ({
  PageShell: ({
    title,
    actions,
    children,
  }: {
    title: string;
    actions: ReactNode;
    children: ReactNode;
  }) => (
    <section>
      <h1>{title}</h1>
      {actions}
      {children}
    </section>
  ),
}));
import { TokenUsagePageClient } from "./token-usage-page-client";

afterEach(cleanup);
beforeEach(() => {
  mocks.copy.mockReset();
  mocks.state = { status: "ready", key: QUERY_KEY, data: retainedReport() };
});

describe("retained usage page loading states", () => {
  it("shows projection preparation without empty usage and disables both copy actions", () => {
    mocks.state = {
      status: "ready",
      key: QUERY_KEY,
      data: retainedReport({
        projection_status: "preparing",
        projection_generation: "",
        projection_pending: true,
        has_history: false,
        rows: [],
      }),
    };
    render(<TokenUsagePageClient workspaceId="a" />);

    expect(screen.getByRole("status").textContent).toContain("Preparing usage history.");
    expect(screen.getByRole("button", { name: "Retry status" })).toBeTruthy();
    expect(screen.queryByTestId(EMPTY_HISTORY_TEST_ID)).toBeNull();
    expect(screen.queryByTestId(SUMMARY_TEST_ID)).toBeNull();
    expect(screen.getByTestId(MOBILE_COPY_STATS_TEST_ID).hasAttribute("disabled")).toBe(true);
    const desktopCopy = within(screen.getByTestId(TOPBAR_ACTIONS_TEST_ID)).getByRole("button", {
      name: COPY_STATS_LABEL,
    });
    expect(desktopCopy.hasAttribute("disabled")).toBe(true);
  });

  it("keeps projection freshness visible for an empty saved date range", () => {
    mocks.state = {
      status: "ready",
      key: QUERY_KEY,
      data: retainedReport({
        has_range_data: false,
        total_rows: 0,
        rows: [],
        projection_pending: true,
      }),
    };
    render(<TokenUsagePageClient workspaceId="a" />);
    expect(screen.getByRole("status").textContent).toContain(
      "Saved values remain visible. Updating history...",
    );
    expect(screen.getByTestId(EMPTY_RANGE_TEST_ID)).toBeTruthy();
    expect(screen.queryByTestId(EMPTY_HISTORY_TEST_ID)).toBeNull();
  });
});

describe("retained usage page ranges and summary", () => {
  it("keeps the complete date range control reachable in the phone content row", () => {
    render(<TokenUsagePageClient workspaceId="a" />);

    const mobileRange = screen.getByTestId(MOBILE_RANGE_TEST_ID);
    expect(within(mobileRange).getByRole("radio", { name: "Last Week" })).toBeTruthy();
    expect(within(mobileRange).getByRole("radio", { name: "Last Month" })).toBeTruthy();
    fireEvent.click(within(mobileRange).getByRole("radio", { name: "All Time" }));

    expect(mocks.replace).toHaveBeenCalledWith("/stats/token-usage?range=all", {
      scroll: false,
    });
  });

  it("keeps saved amounts, discloses pending gaps, and copies complete filtered totals", () => {
    const total = retainedRow({
      total_tokens: null,
      amounts_decimal: { total_tokens: "9007199254740993" },
      cost_basis: "reported",
    });
    mocks.state = {
      status: "ready",
      key: QUERY_KEY,
      error: "temporarily busy",
      data: retainedReport({
        summary: retainedRow({ total_tokens: 777 }),
        totals: total,
        projection_status: "stale",
        projection_pending: true,
        history_gap: true,
      }),
    };
    render(<TokenUsagePageClient workspaceId="a" />);
    const summary = screen.getByTestId(SUMMARY_TEST_ID);
    expect(within(summary).getByText("9,007,199,254,740,993")).toBeTruthy();
    expect(within(summary).queryByText("777")).toBeNull();
    expect(
      screen.getAllByText("Saved values remain visible. Updating history...").length,
    ).toBeGreaterThan(0);
    expect(screen.getByText("Some history from before migration is unavailable.")).toBeTruthy();
    expect(screen.getAllByText("temporarily busy").length).toBeGreaterThan(0);
    fireEvent.click(screen.getByTestId(MOBILE_COPY_STATS_TEST_ID));
    const text = mocks.copy.mock.calls[0][0] as string;
    expect(text).toContain("Total tokens: 9,007,199,254,740,993");
    expect(text).toContain("Cost basis: Reported cost");
    expect(text).toContain("Provider: All providers");
    expect(text).toContain("Calendar: Asia/Kathmandu");
    expect(text).toContain("Cost user attribution: Unknown");
    expect(text).toContain("Effective cost / 1M tokens: Unavailable");
    expect(text).not.toContain("777");
  });

  it("displays a bounded small rate while Copy Stats retains its precision", () => {
    const row = retainedRow({ effective_cost_per_million: 0.000001 });
    mocks.state = {
      status: "ready",
      key: QUERY_KEY,
      data: retainedReport({ summary: row, totals: row, rows: [row] }),
    };
    render(<TokenUsagePageClient workspaceId="a" />);

    expect(screen.getByTestId(SUMMARY_TEST_ID).textContent).toContain("Less than $0.0001");
    fireEvent.click(screen.getByTestId(MOBILE_COPY_STATS_TEST_ID));
    expect(mocks.copy.mock.calls[0][0]).toContain("Effective cost / 1M tokens: $0.000001");
  });
});

describe("retained usage page lifetime coverage", () => {
  it("shows all-time lifetime rows when complete dated coverage clears the warning", () => {
    const lifetime = retainedRow({
      period: "",
      model: "fixture-import-model",
      provider: "anthropic",
      source: "plugin:kandev-session-cost",
      input_tokens: 1200,
      output_tokens: 340,
      cache_read_tokens: 50,
      cache_write_tokens: 10,
      reasoning_tokens: 20,
      total_tokens: 1620,
      cost_subcents: 4200,
      undated: true,
      calendar_basis: "unknown",
    });
    mocks.state = {
      status: "ready",
      key: QUERY_KEY,
      data: retainedReport({
        summary: lifetime,
        totals: lifetime,
        rows: [lifetime],
        total_rows: 1,
        has_range_data: false,
        dated_coverage: true,
        undated_coverage: false,
      }),
    };

    render(<TokenUsagePageClient workspaceId="a" />);

    expect(screen.queryByTestId(EMPTY_RANGE_TEST_ID)).toBeNull();
    expect(screen.getByTestId(SUMMARY_TEST_ID).textContent).toContain("1,620");
    expect(screen.getByTestId(SUMMARY_TEST_ID).textContent).toContain("$0.42");
  });
});

describe("cost coverage labels", () => {
  it("marks partial cost in the summary and filtered totals while withholding the rate", () => {
    const partial = retainedRow({
      total_tokens: 1_000,
      cost_subcents: 5_000,
      cost_basis: "mixed",
      cost_coverage: "partial",
      effective_cost_per_million: null,
    });
    mocks.state = {
      status: "ready",
      key: QUERY_KEY,
      data: retainedReport({ summary: partial, totals: partial, rows: [partial] }),
    };

    render(<TokenUsagePageClient workspaceId="a" />);

    const summary = screen.getByTestId(SUMMARY_TEST_ID).textContent ?? "";
    expect(summary).toContain("$0.50");
    expect(summary).toContain("Mixed cost basis · Partial");
    expect(summary).toContain("Effective cost / 1M tokens: Unavailable");
    expect(screen.getByTestId("token-usage-total-row").textContent).toContain(
      "Mixed cost basis · Partial",
    );
    expect(screen.getByTestId(MOBILE_TOTALS_TEST_ID).textContent).toContain(
      "Mixed cost basis · Partial",
    );
  });

  it("keeps complete measured zero cost distinct from partial coverage", () => {
    const zero = retainedRow({
      total_tokens: 1_000,
      cost_subcents: 0,
      cost_basis: "reported",
      cost_coverage: "complete",
      effective_cost_per_million: 0,
    });
    mocks.state = {
      status: "ready",
      key: QUERY_KEY,
      data: retainedReport({ summary: zero, totals: zero, rows: [zero] }),
    };

    render(<TokenUsagePageClient workspaceId="a" />);

    const summary = screen.getByTestId(SUMMARY_TEST_ID).textContent ?? "";
    expect(summary).toContain("$0.00");
    expect(summary).toContain("Reported cost");
    expect(summary).toContain("Effective cost / 1M tokens: $0.00");
    expect(summary).not.toContain("Partial");
  });

  it("keeps unavailable cost distinct from partial cost", () => {
    const unavailable = retainedRow({
      total_tokens: 1_000,
      cost_subcents: null,
      cost_basis: "unknown",
      cost_coverage: "missing",
      effective_cost_per_million: null,
    });
    mocks.state = {
      status: "ready",
      key: QUERY_KEY,
      data: retainedReport({
        summary: unavailable,
        totals: unavailable,
        rows: [unavailable],
      }),
    };

    render(<TokenUsagePageClient workspaceId="a" />);

    const summary = screen.getByTestId(SUMMARY_TEST_ID).textContent ?? "";
    expect(summary).toContain("Unavailable");
    expect(summary).toContain("Cost unavailable");
    expect(summary).toContain("Effective cost / 1M tokens: Unavailable");
    expect(summary).not.toContain("Partial");
  });
});

describe("retained monetary totals", () => {
  it("localizes mixed currencies and never copies one combined monetary amount", () => {
    mocks.copy.mockReset();
    const totals = retainedRow({
      currency: "mixed",
      cost_subcents: null,
      cost_coverage: "partial",
    });
    mocks.state = { status: "ready", key: QUERY_KEY, data: retainedReport({ totals }) };
    render(<TokenUsagePageClient workspaceId="a" />);
    expect(screen.getByText("Multiple currencies. Monetary amounts remain separate.")).toBeTruthy();
    fireEvent.click(screen.getByTestId(MOBILE_COPY_STATS_TEST_ID));
    const text = mocks.copy.mock.calls[0][0] as string;
    expect(text).toContain("Cost: Unavailable");
    expect(text).toContain("Currency: Multiple currencies. Monetary amounts remain separate.");
    expect(text).not.toContain("Currency: mixed");
  });
});

describe("unallocated usage copy", () => {
  it.each(["Tasks", "Sessions"])(
    "copies the unallocated label and complete filtered amounts for %s",
    (view) => {
      mocks.copy.mockReset();
      mocks.state = {
        status: "ready",
        key: QUERY_KEY,
        data: retainedReport({
          totals: retainedRow({ total_tokens: 4_000, cost_subcents: 20_000 }),
          rows: [retainedRow({ task_id: "", session_id: "", total_tokens: 100 })],
          total_rows: 300,
          has_more: true,
        }),
      };
      render(<TokenUsagePageClient workspaceId="a" />);
      const breakdown = screen.getByTestId("token-usage-breakdown");
      fireEvent.mouseDown(within(breakdown).getByRole("tab", { name: view }), {
        button: 0,
        ctrlKey: false,
      });
      fireEvent.click(screen.getByTestId(MOBILE_COPY_STATS_TEST_ID));
      const text = mocks.copy.mock.calls[0][0] as string;
      expect(text).toContain("Unallocated usage is included.");
      expect(text).toContain("Exclusive task or session attribution is unavailable.");
      expect(text).toContain("Total tokens: 4,000");
      expect(text).toContain("Cost: $2.00");
      expect(text).not.toContain("Total tokens: 100");
      expect(text).not.toContain("Deleted task");
      expect(text).not.toContain("Unavailable session");
    },
  );
});
