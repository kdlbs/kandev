import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { TodoIndicatorContent } from "./todo-indicator";

afterEach(cleanup);

/**
 * The chat status-bar popover/hovercard and the pinned Todos panel share
 * `TodoIndicatorContent`. `fillHeight` (pinned panel) is the opt-in full-
 * height variant; the default must keep the popover's `max-h-56` cap and
 * none of the panel-fill flex classes, or the chat surfaces silently change
 * layout (review finding, round 5).
 */
describe("TodoIndicatorContent default (popover) path", () => {
  it("keeps the popover max-height cap and no panel-fill classes when fillHeight is not set", () => {
    render(<TodoIndicatorContent todos={[{ text: "Review code", status: "in_progress" }]} />);

    const root = screen.getByTestId("todo-indicator-popover");
    expect(root.classList.contains("h-full")).toBe(false);

    const list = root.querySelector<HTMLElement>(".overflow-y-auto");
    expect(list).not.toBeNull();
    expect(list!.classList.contains("max-h-56")).toBe(true);
    expect(list!.classList.contains("flex-1")).toBe(false);
    expect(list!.classList.contains("min-h-0")).toBe(false);
  });

  it("applies the panel-fill classes only when fillHeight is set", () => {
    render(
      <TodoIndicatorContent todos={[{ text: "Review code", status: "in_progress" }]} fillHeight />,
    );

    const root = screen.getByTestId("todo-indicator-popover");
    expect(root.classList.contains("h-full")).toBe(true);

    const list = root.querySelector<HTMLElement>(".overflow-y-auto");
    expect(list).not.toBeNull();
    expect(list!.classList.contains("max-h-56")).toBe(false);
    expect(list!.classList.contains("flex-1")).toBe(true);
    expect(list!.classList.contains("min-h-0")).toBe(true);
  });
});

describe("TodoIndicatorContent items", () => {
  const items = [
    { text: "Done", status: "completed" as const },
    { text: "Later", status: "pending" as const },
    { text: "Now", status: "in_progress" as const },
    { text: "Dropped", status: "cancelled" as const },
  ];

  it("marks the in-progress item as current and labels cancelled items", () => {
    render(<TodoIndicatorContent todos={items} />);
    const rows = screen.getAllByRole("listitem");
    expect(rows.map((row) => row.getAttribute("aria-current"))).toEqual([null, null, "step", null]);
    expect(rows[3].textContent).toBe("DroppedCancelled");
    expect(screen.getByText("1/3 completed")).toBeTruthy();
  });

  it("falls back to the first pending item", () => {
    render(<TodoIndicatorContent todos={items.slice(0, 2)} />);
    const rows = screen.getAllByRole("listitem");
    expect(rows.map((row) => row.getAttribute("aria-current"))).toEqual([null, "step"]);
  });
});
