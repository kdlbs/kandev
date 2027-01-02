import { cleanup, fireEvent, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { TokenUsageRow } from "@/lib/types/http";
import { UsageDetails } from "./token-usage-details";
import type { TokenUsageAggregate } from "./token-usage-utils";
import { TokenUsageBreakdown } from "./token-usage-sections";
import { retainedReport, retainedRow } from "./token-usage.test-helpers";
import { renderUsage } from "./token-usage-render.test-helpers";

function breakdown(view: "tasks" | "sessions" = "tasks") {
  const deleted = retainedRow({
    key: "old-incarnation",
    provider: "",
    total_tokens: null,
    amounts_decimal: { total_tokens: "9007199254740993", cost_subcents: "9007199254740993" },
  });
  const archived = retainedRow({
    key: "new-incarnation",
    task_available: true,
    session_available: true,
    task_archived: true,
  });
  return renderBreakdown([deleted, archived], view);
}

function renderBreakdown(rows: TokenUsageRow[], view: "tasks" | "sessions") {
  renderUsage(
    <TokenUsageBreakdown
      response={retainedReport({ rows, total_rows: rows.length })}
      view={view}
      onViewChange={vi.fn()}
      provider="all"
      onProviderChange={vi.fn()}
      agent="all"
      onAgentChange={vi.fn()}
      agentOptions={[]}
      providers={[]}
      onSort={vi.fn()}
      sortKey="cost_subcents"
      sortDirection="desc"
      offset={0}
      limit={200}
      onPageChange={vi.fn()}
      onClearFilters={vi.fn()}
      entryColors={new Map()}
    />,
  );
  return screen.getByTestId("token-usage-table");
}

describe("retained breakdown presentation", () => {
  afterEach(cleanup);
  it("keeps retained incarnations distinct and selects rows for details", () => {
    const table = breakdown();
    expect(within(table).getAllByTestId("token-usage-row")).toHaveLength(2);
    const deleted = within(table).getByText("Deleted task").closest("tr")!;
    expect(within(deleted).queryByRole("link")).toBeNull();
    expect(
      within(deleted).getByRole("button", { name: /View details for Deleted task/ }),
    ).toBeTruthy();
    expect(within(table).getByText("Archived")).toBeTruthy();
    expect(within(deleted).getByLabelText("9,007,199,254,740,993")).toBeTruthy();
    expect(within(deleted).getByLabelText("$900,719,925,474.0993")).toBeTruthy();
  });

  it("exposes independent actor, provider, client and calendar evidence", () => {
    const row = retainedRow({
      session_available: false,
      total_tokens: null,
      amounts_decimal: { total_tokens: "9007199254740993", cost_subcents: "9007199254740993" },
    });
    renderUsage(<UsageDetails row={row as TokenUsageAggregate} view="sessions" />);
    const details = screen.getByTestId("token-usage-details");
    for (const text of [
      "Token user attribution",
      "Cost user attribution",
      "Mixed users",
      "Unknown",
      "agent-client-a",
      "exact-model-id",
      "native",
      "collector-a",
      "Asia/Kathmandu",
      "Source calendar. Exact rebucketing is unavailable.",
      "Reported cost",
    ]) {
      expect(within(details).getAllByText(text).length).toBeGreaterThan(0);
    }
  });
});

describe("unallocated usage presentation", () => {
  afterEach(cleanup);
  it.each(["tasks", "sessions"] as const)(
    "preserves unallocated amounts and distinct %s identities on desktop and phone",
    (view) => {
      const table = renderBreakdown(
        [
          retainedRow({
            key: "shared-work",
            subject_id: "",
            task_id: "",
            session_id: "",
            total_tokens: 2_000,
          }),
          retainedRow({ key: "deleted-work" }),
          retainedRow({
            key: "live-work",
            task_id: "task-live",
            session_id: "session-live",
            task_available: true,
            session_available: true,
          }),
          retainedRow({
            key: "archived-work",
            task_id: "task-archive",
            session_id: "session-archive",
            task_available: true,
            session_available: true,
            task_archived: true,
          }),
        ],
        view,
      );
      expect(within(table).getAllByTestId("token-usage-row")).toHaveLength(4);
      const unallocated = within(table).getByText("Unallocated usage").closest("tr")!;
      const phoneRows = screen.getAllByTestId("token-usage-mobile-row");
      expect(phoneRows).toHaveLength(4);
      for (const surface of [unallocated, phoneRows[0]]) {
        expect(within(surface).queryByRole("link", { hidden: true })).toBeNull();
        expect(surface.textContent).toContain("2,000");
        expect(surface.textContent).toContain("$1.23");
        expect(surface.textContent).not.toContain("Deleted task");
        expect(surface.textContent).not.toContain("Unavailable session");
      }
      expect(
        within(unallocated).getByRole("button", { name: /View details for Unallocated usage/ }),
      ).toBeTruthy();
      expect(phoneRows[0]!.getAttribute("aria-label")).toContain(
        "View details for Unallocated usage",
      );
      expect(phoneRows[0]!.getAttribute("aria-label")).toContain("$1.2345");
      const unavailableLabel = view === "tasks" ? "Deleted task" : "Unavailable session";
      const deleted = within(table).getByText(unavailableLabel).closest("tr")!;
      expect(within(deleted).queryByRole("link", { hidden: true })).toBeNull();
      expect(within(phoneRows[1]).getByText(unavailableLabel)).toBeTruthy();
      expect(within(phoneRows[1]).queryByRole("link", { hidden: true })).toBeNull();
      for (const [index, suffix] of [
        [2, "live"],
        [3, "archive"],
      ] as const) {
        const mobileRow = phoneRows[index]!;
        expect(within(table).queryByRole("link", { hidden: true })).toBeNull();
        expect(
          within(table).getByRole("button", {
            name: new RegExp(`View details for .*${suffix}`),
          }),
        ).toBeTruthy();
        expect(mobileRow.getAttribute("aria-label")).toMatch(
          new RegExp(`View details for .*${suffix}`),
        );
      }
      expect(within(table).getByText("Archived")).toBeTruthy();
      expect(within(phoneRows[3]).getByText("Archived")).toBeTruthy();
    },
  );
});

describe("filtered empty usage", () => {
  afterEach(cleanup);

  it("offers Clear filters when active filters return no rows", () => {
    const onClearFilters = vi.fn();
    const renderFiltered = (agent: string) =>
      renderUsage(
        <TokenUsageBreakdown
          response={retainedReport({ rows: [], total_rows: 0, has_range_data: false })}
          view="models"
          onViewChange={vi.fn()}
          provider="all"
          onProviderChange={vi.fn()}
          agent={agent}
          onAgentChange={vi.fn()}
          agentOptions={[]}
          providers={[]}
          onSort={vi.fn()}
          sortKey="cost_subcents"
          sortDirection="desc"
          offset={0}
          limit={200}
          onPageChange={vi.fn()}
          onClearFilters={onClearFilters}
          entryColors={new Map()}
        />,
      );

    renderFiltered("codex");
    expect(screen.getByRole("button", { name: "Clear filters" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Clear filters" }));
    expect(onClearFilters).toHaveBeenCalledOnce();
    cleanup();
    renderFiltered("all");
    expect(screen.queryByRole("button", { name: "Clear filters" })).toBeNull();
  });
});
