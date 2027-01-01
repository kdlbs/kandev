import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Badge } from "./recipe-controls";

const viewport = vi.hoisted(() => ({ touch: false }));

vi.mock("./use-touch-targets", () => ({
  useTouchTargets: () => viewport.touch,
}));

import { Table, Tabs } from "./recipe-data-views";

const NO_ROWS = "No rows to show";
const MONTHLY_SUMMARY = "Monthly summary";
const EXPENSE_ROWS = "Expense rows";
const EXPENSE_FORM = "Expense form";
const SECTIONS = "Sections";
const TEXT_RIGHT = "text-right";
const ARIA_SELECTED = "aria-selected";
const TABLE_SCROLLER = "recipe-table-scroll";
const TABLE_FADE_LEFT = "recipe-table-fade-left";
const TABLE_FADE_RIGHT = "recipe-table-fade-right";

const COLUMNS = [
  { key: "item", label: "Item" },
  { key: "amount", label: "Amount", align: "right" as const },
  { key: "status", label: "Status" },
];

const ROWS = [
  { item: "Rent", amount: "1,200", status: <Badge>Paid</Badge> },
  { item: "Food", amount: "240", status: <span>Open</span> },
];

const TAB_ITEMS = [
  { value: "overview", label: "Overview", content: <p>{MONTHLY_SUMMARY}</p> },
  { value: "expenses", label: "Expenses", content: <p>{EXPENSE_ROWS}</p> },
  { value: "add", label: "Add", content: <p>{EXPENSE_FORM}</p> },
];

beforeEach(() => {
  viewport.touch = false;
});

afterEach(cleanup);

function pressTab(name: string): void {
  fireEvent.mouseDown(screen.getByRole("tab", { name }), { button: 0 });
}

describe("recipe Table", () => {
  it("renders columns and ReactNode cells with right-aligned columns", () => {
    render(<Table columns={COLUMNS} rows={ROWS} />);

    expect(screen.getByRole("table", { name: "Table" })).toBeTruthy();
    expect(screen.getAllByRole("columnheader").map((header) => header.textContent)).toEqual([
      "Item",
      "Amount",
      "Status",
    ]);
    expect(screen.getByRole("columnheader", { name: "Amount" }).className).toContain(TEXT_RIGHT);
    expect(screen.getByRole("columnheader", { name: "Item" }).className).not.toContain(TEXT_RIGHT);
    expect(screen.getByRole("cell", { name: "Rent" }).className).not.toContain(TEXT_RIGHT);
    const amount = screen.getByRole("cell", { name: "1,200" });
    expect(amount.className).toContain(TEXT_RIGHT);
    expect(amount.className).toContain("tabular-nums");
    expect(screen.getByRole("cell", { name: "Paid" })).toBeTruthy();
    expect(screen.queryByText(NO_ROWS)).toBeNull();
  });

  it("keeps wide tables scrolling inside their own wrapper", () => {
    const { container } = render(<Table columns={COLUMNS} rows={ROWS} />);

    const scroller = screen.getByTestId(TABLE_SCROLLER);
    expect(scroller.className).toContain("min-w-0");
    expect(scroller.className).toContain("max-w-full");
    expect(scroller.className).toContain("overflow-x-auto");
    expect(scroller.querySelector('[data-slot="table-container"]')).toBeTruthy();
    expect(container.querySelector("table")?.parentElement?.getAttribute("data-slot")).toBe(
      "table-container",
    );
  });

  it("shows the empty state instead of a table when there are no rows", () => {
    render(<Table columns={COLUMNS} rows={[]} emptyText="No expenses yet" />);

    expect(screen.getByText("No expenses yet")).toBeTruthy();
    expect(screen.queryByRole("table")).toBeNull();
  });

  it("uses the translated default empty copy and keeps zero counts", () => {
    const { rerender } = render(<Table columns={COLUMNS} rows={[]} />);

    expect(screen.getByText(NO_ROWS)).toBeTruthy();

    rerender(<Table columns={[{ key: "open", label: "Open" }]} rows={[{ open: 0 }]} />);
    expect(screen.getByRole("cell", { name: "0" })).toBeTruthy();
  });

  it("shows the empty state when there are no columns", () => {
    render(<Table columns={[]} rows={[{ item: "Rent" }]} />);

    expect(screen.getByText(NO_ROWS)).toBeTruthy();
    expect(screen.queryByRole("table")).toBeNull();
  });
});

function setScrollable(
  scroller: HTMLElement,
  metrics: { scrollWidth: number; clientWidth: number; scrollLeft: number },
): void {
  Object.defineProperty(scroller, "scrollWidth", {
    value: metrics.scrollWidth,
    configurable: true,
  });
  Object.defineProperty(scroller, "clientWidth", {
    value: metrics.clientWidth,
    configurable: true,
  });
  Object.defineProperty(scroller, "scrollLeft", {
    value: metrics.scrollLeft,
    writable: true,
    configurable: true,
  });
}

describe("recipe Table scroll cues", () => {
  it("hides scroll cues when the table fits", () => {
    render(<Table columns={COLUMNS} rows={ROWS} />);

    expect(screen.queryByTestId(TABLE_FADE_LEFT)).toBeNull();
    expect(screen.queryByTestId(TABLE_FADE_RIGHT)).toBeNull();
  });

  it("shows edge fades while more columns are hidden and hides them at each edge", () => {
    const { rerender } = render(<Table columns={COLUMNS} rows={ROWS} />);
    const scroller = screen.getByTestId(TABLE_SCROLLER);
    setScrollable(scroller, { scrollWidth: 480, clientWidth: 300, scrollLeft: 0 });

    rerender(<Table columns={COLUMNS} rows={ROWS} />);
    expect(screen.queryByTestId(TABLE_FADE_LEFT)).toBeNull();
    expect(screen.getByTestId(TABLE_FADE_RIGHT)).toBeTruthy();

    scroller.scrollLeft = 120;
    fireEvent.scroll(scroller);
    expect(screen.getByTestId(TABLE_FADE_LEFT)).toBeTruthy();
    expect(screen.getByTestId(TABLE_FADE_RIGHT)).toBeTruthy();

    scroller.scrollLeft = 180;
    fireEvent.scroll(scroller);
    expect(screen.getByTestId(TABLE_FADE_LEFT)).toBeTruthy();
    expect(screen.queryByTestId(TABLE_FADE_RIGHT)).toBeNull();

    scroller.scrollLeft = 0;
    fireEvent.scroll(scroller);
    expect(screen.queryByTestId(TABLE_FADE_LEFT)).toBeNull();
    expect(screen.getByTestId(TABLE_FADE_RIGHT)).toBeTruthy();
  });

  it("wraps the scroller in a relative frame and makes fades pointer transparent", () => {
    const { rerender } = render(<Table columns={COLUMNS} rows={ROWS} />);
    const scroller = screen.getByTestId(TABLE_SCROLLER);
    expect(scroller.parentElement?.className).toContain("relative");
    expect(scroller.parentElement?.className).toContain("min-w-0");
    expect(scroller.parentElement?.className).toContain("max-w-full");

    setScrollable(scroller, { scrollWidth: 480, clientWidth: 300, scrollLeft: 0 });
    rerender(<Table columns={COLUMNS} rows={ROWS} />);

    const right = screen.getByTestId(TABLE_FADE_RIGHT);
    expect(right.className).toContain("pointer-events-none");
    expect(right.className).toContain("bg-gradient-to-l");
    expect(right.className).toContain("from-card");
    expect(right.getAttribute("aria-hidden")).toBe("true");

    scroller.scrollLeft = 180;
    fireEvent.scroll(scroller);

    const left = screen.getByTestId(TABLE_FADE_LEFT);
    expect(left.className).toContain("pointer-events-none");
    expect(left.className).toContain("bg-gradient-to-r");
    expect(left.className).toContain("from-card");
    expect(left.getAttribute("aria-hidden")).toBe("true");
  });

  it("updates scroll cues when the scroller resizes", () => {
    const callbacks: Array<() => void> = [];
    class FakeResizeObserver {
      constructor(callback: () => void) {
        callbacks.push(callback);
      }
      observe(): void {}
      unobserve(): void {}
      disconnect(): void {}
    }
    vi.stubGlobal("ResizeObserver", FakeResizeObserver);
    try {
      render(<Table columns={COLUMNS} rows={ROWS} />);
      const scroller = screen.getByTestId(TABLE_SCROLLER);
      setScrollable(scroller, { scrollWidth: 480, clientWidth: 300, scrollLeft: 0 });

      act(() => {
        for (const callback of callbacks) callback();
      });

      expect(screen.getByTestId(TABLE_FADE_RIGHT)).toBeTruthy();
    } finally {
      vi.unstubAllGlobals();
    }
  });
});

describe("recipe Tabs", () => {
  it("shows the first tab by default and switches content on click", () => {
    const onValueChange = vi.fn();
    render(<Tabs items={TAB_ITEMS} onValueChange={onValueChange} />);

    expect(screen.getByRole("tablist", { name: SECTIONS })).toBeTruthy();
    expect(screen.getByRole("tab", { name: "Overview" }).getAttribute(ARIA_SELECTED)).toBe("true");
    expect(screen.getByText(MONTHLY_SUMMARY)).toBeTruthy();
    expect(screen.queryByText(EXPENSE_ROWS)).toBeNull();

    pressTab("Expenses");

    expect(onValueChange).toHaveBeenCalledWith("expenses");
    expect(screen.getByRole("tab", { name: "Expenses" }).getAttribute(ARIA_SELECTED)).toBe("true");
    expect(screen.getByText(EXPENSE_ROWS)).toBeTruthy();
    expect(screen.queryByText(MONTHLY_SUMMARY)).toBeNull();
  });

  it("opens defaultValue and falls back to the first tab for an unknown value", () => {
    const { rerender } = render(<Tabs items={TAB_ITEMS} defaultValue="add" />);

    expect(screen.getByRole("tab", { name: "Add" }).getAttribute(ARIA_SELECTED)).toBe("true");
    expect(screen.getByText(EXPENSE_FORM)).toBeTruthy();

    rerender(<Tabs items={TAB_ITEMS} defaultValue="missing" />);

    expect(screen.getByRole("tab", { name: "Add" }).getAttribute(ARIA_SELECTED)).toBe("true");
  });

  it("starts on the first tab when defaultValue is unknown", () => {
    render(<Tabs items={TAB_ITEMS} defaultValue="missing" />);

    expect(screen.getByRole("tab", { name: "Overview" }).getAttribute(ARIA_SELECTED)).toBe("true");
    expect(screen.getByText(MONTHLY_SUMMARY)).toBeTruthy();
  });

  it("follows value when controlled and only changes after the parent updates it", () => {
    const onValueChange = vi.fn();
    const { rerender } = render(
      <Tabs items={TAB_ITEMS} value="overview" onValueChange={onValueChange} />,
    );

    pressTab("Add");

    expect(onValueChange).toHaveBeenCalledWith("add");
    expect(screen.getByText(MONTHLY_SUMMARY)).toBeTruthy();
    expect(screen.queryByText(EXPENSE_FORM)).toBeNull();

    rerender(<Tabs items={TAB_ITEMS} value="add" onValueChange={onValueChange} />);

    expect(screen.getByText(EXPENSE_FORM)).toBeTruthy();
    expect(screen.queryByText(MONTHLY_SUMMARY)).toBeNull();
  });

  it("falls back to the first remaining tab when the active item disappears", () => {
    const { rerender } = render(<Tabs items={TAB_ITEMS} />);

    pressTab("Expenses");
    expect(screen.getByText(EXPENSE_ROWS)).toBeTruthy();

    rerender(<Tabs items={TAB_ITEMS.slice(0, 1)} />);

    expect(screen.getByRole("tab", { name: "Overview" }).getAttribute(ARIA_SELECTED)).toBe("true");
    expect(screen.getByText(MONTHLY_SUMMARY)).toBeTruthy();
    expect(screen.queryByRole("tab", { name: "Expenses" })).toBeNull();
  });

  it("uses 44px tab targets on touch devices and keeps the default height otherwise", () => {
    const { rerender } = render(<Tabs items={TAB_ITEMS} />);

    const list = () => screen.getByRole("tablist", { name: SECTIONS });
    expect(list().className).toContain("min-w-0");
    expect(list().className).toContain("max-w-full");
    expect(list().className).toContain("overflow-x-auto");
    expect(list().className).not.toContain("h-11");
    expect(screen.getByRole("tab", { name: "Overview" }).className).not.toContain("h-11");

    viewport.touch = true;
    rerender(<Tabs items={TAB_ITEMS} />);

    expect(list().className).toContain("group-data-horizontal/tabs:h-11");
    expect(list().className).toContain("p-0");
    const tab = screen.getByRole("tab", { name: "Overview" });
    expect(tab.className).toContain("h-11");
    expect(tab.className).toContain("rounded-lg");
    expect(tab.className).toContain("data-[state=active]:ring-1");
    expect(tab.className).toContain("data-[state=active]:ring-border");
  });

  it("renders nothing when there are no items", () => {
    const { container } = render(<Tabs items={[]} />);

    expect(container.innerHTML).toBe("");
  });
});
