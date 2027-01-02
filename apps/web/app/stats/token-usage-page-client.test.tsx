import { cleanup, fireEvent, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { retainedReport, retainedRow } from "./token-usage.test-helpers";
import { renderUsage } from "./token-usage-render.test-helpers";
import type { TokenUsageLoadState } from "./token-usage-data";

const QUERY_KEY = "query";
const COPY_STATS_LABEL = "Copy";
const EMPTY_HISTORY_TEST_ID = "token-usage-empty-history";
const EMPTY_RANGE_TEST_ID = "token-usage-empty-range";
const SUMMARY_TEST_ID = "token-usage-summary";
const PARTIAL_DATA_TEST_ID = "token-usage-partial-data";
const DETAILS_PANEL_TEST_ID = "token-usage-details-panel";
const BUTTON_ROLE = "button";

const mocks = vi.hoisted(() => ({
  state: null as TokenUsageLoadState | null,
  copy: vi.fn(),
  fetchDetails: vi.fn(),
  replace: vi.fn(),
  requests: [] as unknown[][],
}));
vi.mock("@/lib/api/domains/stats-api", async () => ({
  ...(await vi.importActual<typeof import("@/lib/api/domains/stats-api")>(
    "@/lib/api/domains/stats-api",
  )),
  fetchTokenUsage: mocks.fetchDetails,
}));
vi.mock("./token-usage-data", async () => ({
  ...(await vi.importActual<typeof import("./token-usage-data")>("./token-usage-data")),
  useTokenUsage: (...args: unknown[]) => {
    mocks.requests.push(args);
    return mocks.state;
  },
}));
vi.mock("./token-usage-chart", () => ({ TokenUsageChart: () => null }));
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
  mocks.fetchDetails.mockReset();
  mocks.fetchDetails.mockResolvedValue(retainedReport({ rows: [], total_rows: 0 }));
  mocks.replace.mockReset();
  mocks.requests.length = 0;
  mocks.state = { status: "ready", key: QUERY_KEY, data: retainedReport() };
});

function queryForGroup(group: string): { split?: string } | undefined {
  const request = mocks.requests.find(
    (args) => (args[2] as { group?: string } | undefined)?.group === group,
  );
  return (request?.[2] as { queryOptions?: { split?: string } } | undefined)?.queryOptions;
}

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
    renderUsage(<TokenUsagePageClient workspaceId="a" />);

    expect(screen.getByRole("status").textContent).toContain("Preparing usage history.");
    expect(screen.getByRole(BUTTON_ROLE, { name: "Retry status" })).toBeTruthy();
    expect(screen.queryByTestId(EMPTY_HISTORY_TEST_ID)).toBeNull();
    expect(screen.queryByTestId(SUMMARY_TEST_ID)).toBeNull();
    expect(screen.getByRole(BUTTON_ROLE, { name: COPY_STATS_LABEL }).hasAttribute("disabled")).toBe(
      true,
    );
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
    renderUsage(<TokenUsagePageClient workspaceId="a" />);
    expect(screen.getByRole("status").textContent).toContain(
      "Saved values remain visible. Updating history...",
    );
    expect(screen.getByTestId(EMPTY_RANGE_TEST_ID)).toBeTruthy();
    expect(screen.queryByTestId(EMPTY_HISTORY_TEST_ID)).toBeNull();
  });
});

describe("retained usage page ranges and summary", () => {
  it("keeps the shared date range control and applies its selection", () => {
    renderUsage(<TokenUsagePageClient workspaceId="a" />);

    const range = screen.getByRole("group", { name: "Date range" });
    expect(within(range).getByRole("radio", { name: "7 days" })).toBeTruthy();
    expect(within(range).getByRole("radio", { name: "30 days" })).toBeTruthy();
    fireEvent.click(within(range).getByRole("radio", { name: "All time" }));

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
    renderUsage(<TokenUsagePageClient workspaceId="a" />);
    const summary = screen.getByTestId(SUMMARY_TEST_ID);
    expect(within(summary).getByLabelText("9,007,199,254,740,993")).toBeTruthy();
    expect(within(summary).queryByText("777")).toBeNull();
    expect(
      screen.getAllByText("Saved values remain visible. Updating history...").length,
    ).toBeGreaterThan(0);
    fireEvent.click(screen.getByTestId(PARTIAL_DATA_TEST_ID));
    expect(screen.getByTestId(DETAILS_PANEL_TEST_ID)).toBeTruthy();
    expect(screen.getByText("Some history is missing")).toBeTruthy();
    expect(screen.getAllByText("temporarily busy").length).toBeGreaterThan(0);
    fireEvent.click(screen.getByRole(BUTTON_ROLE, { name: COPY_STATS_LABEL }));
    const text = mocks.copy.mock.calls[0][0] as string;
    expect(text).toContain("Total tokens: 9,007,199,254,740,993");
    expect(text).toContain("Cost basis: Reported cost");
    expect(text).toContain("Provider: All providers");
    expect(text).toContain("Calendar: Asia/Kathmandu");
    expect(text).toContain("Cost user attribution: Unknown");
    expect(text).toContain("Effective cost / 1M tokens: Unavailable");
    expect(text).not.toContain("777");
  });

  it("keeps compact totals while Copy Stats retains rate precision", () => {
    const row = retainedRow({ effective_cost_per_million: 0.000001 });
    mocks.state = {
      status: "ready",
      key: QUERY_KEY,
      data: retainedReport({ summary: row, totals: row, rows: [row] }),
    };
    renderUsage(<TokenUsagePageClient workspaceId="a" />);

    const cost = within(screen.getByTestId(SUMMARY_TEST_ID)).getAllByLabelText("$1.2345")[0];
    expect(cost.textContent).toBe("$1.23");
    expect(screen.getByTestId(SUMMARY_TEST_ID).textContent).toContain("132");
    fireEvent.click(screen.getByRole(BUTTON_ROLE, { name: COPY_STATS_LABEL }));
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

    renderUsage(<TokenUsagePageClient workspaceId="a" />);

    expect(screen.queryByTestId(EMPTY_RANGE_TEST_ID)).toBeNull();
    expect(screen.getByTestId(SUMMARY_TEST_ID).textContent).toContain("1,620");
    expect(screen.getByTestId(SUMMARY_TEST_ID).textContent).toContain("$0.42");
  });
});

describe("cost coverage labels", () => {
  it("discloses partial cost once while keeping compact totals", () => {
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

    renderUsage(<TokenUsagePageClient workspaceId="a" />);

    const summary = screen.getByTestId(SUMMARY_TEST_ID).textContent ?? "";
    expect(summary).toContain("$0.50");
    expect(screen.getAllByTestId(PARTIAL_DATA_TEST_ID)).toHaveLength(1);
    expect(screen.getByTestId("token-usage-table").textContent).toContain("$0.50");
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

    renderUsage(<TokenUsagePageClient workspaceId="a" />);

    const summary = screen.getByTestId(SUMMARY_TEST_ID).textContent ?? "";
    expect(summary).toContain("$0.00");
    expect(screen.queryByTestId(PARTIAL_DATA_TEST_ID)).toBeNull();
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

    renderUsage(<TokenUsagePageClient workspaceId="a" />);

    const summary = screen.getByTestId(SUMMARY_TEST_ID).textContent ?? "";
    expect(summary).toContain("Unavailable");
    expect(screen.getAllByTestId(PARTIAL_DATA_TEST_ID)).toHaveLength(1);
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
    renderUsage(<TokenUsagePageClient workspaceId="a" />);
    fireEvent.click(screen.getByText("Partial data"));
    expect(screen.getByText("Costs use several currencies")).toBeTruthy();
    fireEvent.click(screen.getByRole(BUTTON_ROLE, { name: COPY_STATS_LABEL }));
    const text = mocks.copy.mock.calls[0][0] as string;
    expect(text).toContain("Cost: Unavailable");
    expect(text).toContain("Currency: Multiple currencies. Monetary amounts remain separate.");
    expect(text).not.toContain("Currency: mixed");
  });
});

describe("token usage table requests", () => {
  it("keeps model rows split while task rows use unsplit measurements", () => {
    renderUsage(<TokenUsagePageClient workspaceId="a" />);
    const modelBreakdown = queryForGroup("model");
    const trend = queryForGroup("day");
    expect(modelBreakdown?.split).toBe("model");
    expect(trend?.split).toBe("model");

    fireEvent.mouseDown(screen.getByRole("tab", { name: "Tasks" }), { button: 0 });

    expect(mocks.requests.some((args) => (args[2] as { group?: string }).group === "task")).toBe(
      true,
    );
    const taskRequest = queryForGroup("task");
    expect(taskRequest?.split).toBe("none");
  });

  it("opens the details panel from an unavailable retained session row", async () => {
    const row = retainedRow({
      key: "removed-session",
      task_id: "",
      session_id: "session-removed",
      session_available: false,
      task_available: false,
      model: "",
      provider: "",
    });
    mocks.state = {
      status: "ready",
      key: QUERY_KEY,
      data: retainedReport({ rows: [row], total_rows: 1 }),
    };
    renderUsage(<TokenUsagePageClient workspaceId="a" />);

    fireEvent.mouseDown(screen.getByRole("tab", { name: "Sessions" }), { button: 0 });
    fireEvent.click(
      await within(screen.getByTestId("token-usage-table")).findByRole(BUTTON_ROLE, {
        name: /View details for Unavailable session/,
      }),
    );

    expect(await screen.findByTestId(DETAILS_PANEL_TEST_ID)).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Unavailable session" })).toBeTruthy();
    await screen.findByTestId("token-usage-details-models");
    expect(mocks.fetchDetails).toHaveBeenCalledWith(
      "a",
      expect.any(Object),
      expect.any(String),
      "model",
      expect.objectContaining({ sessionId: "session-removed" }),
    );
  });

  it("closes the selected details panel when the table sort changes", () => {
    renderUsage(<TokenUsagePageClient workspaceId="a" />);
    fireEvent.click(
      within(screen.getByTestId("token-usage-table")).getByRole(BUTTON_ROLE, {
        name: /View details for exact-model-id/,
      }),
    );
    expect(screen.getByTestId(DETAILS_PANEL_TEST_ID)).toBeTruthy();

    fireEvent.click(screen.getByRole(BUTTON_ROLE, { name: "Total tokens" }));

    expect(screen.queryByTestId(DETAILS_PANEL_TEST_ID)).toBeNull();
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
      renderUsage(<TokenUsagePageClient workspaceId="a" />);
      const breakdown = screen.getByTestId("token-usage-breakdown");
      fireEvent.mouseDown(within(breakdown).getByRole("tab", { name: view }), {
        button: 0,
        ctrlKey: false,
      });
      fireEvent.click(screen.getByRole(BUTTON_ROLE, { name: COPY_STATS_LABEL }));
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
