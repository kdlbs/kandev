import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { TaskListingToolbarControls } from "./task-listing-toolbar-controls";

afterEach(cleanup);

function renderToolbar(presentation: "toolbar" | "menu" = "toolbar") {
  const onViewChange = vi.fn();
  render(
    <TooltipProvider delayDuration={0}>
      <TaskListingToolbarControls
        view="board"
        onViewChange={onViewChange}
        filterContent={<label>Workflow filter</label>}
        displayContent={<label>Card details</label>}
        filterSummary="Workflow A"
        presentation={presentation}
      />
    </TooltipProvider>,
  );
  return onViewChange;
}

function openPopover(testId: string) {
  const trigger = screen.getByTestId(testId);
  fireEvent.pointerDown(trigger, { button: 0, ctrlKey: false, pointerType: "mouse" });
  fireEvent.pointerUp(trigger, { button: 0, ctrlKey: false, pointerType: "mouse" });
  fireEvent.click(trigger);
}

describe("TaskListingToolbarControls", () => {
  it("shows icon-only Board and List controls with accessible names and active view state", () => {
    const onViewChange = renderToolbar();
    const board = screen.getByTestId("task-listing-view-board");
    const list = screen.getByTestId("task-listing-view-list");

    expect(board.getAttribute("data-state")).toBe("on");
    expect(board.getAttribute("aria-label")).toBe("Board");
    expect(list.getAttribute("aria-label")).toBe("List");
    expect(board.textContent).toBe("");
    expect(list.textContent).toBe("");
    fireEvent.click(list);
    expect(onViewChange).toHaveBeenCalledWith("list");
  });

  it("shows translated tooltips for icon-only toolbar controls", async () => {
    renderToolbar();

    fireEvent.focus(screen.getByTestId("task-listing-view-board"));
    expect((await screen.findByRole("tooltip")).textContent).toBe("Board");
  });

  it("opens Filter and Display content from separate controls", () => {
    renderToolbar();
    const filterButton = screen.getByTestId("task-listing-filter-button");
    const displayButton = screen.getByTestId("task-listing-display-button");

    expect(filterButton.getAttribute("aria-label")).toBe("Filter: Workflow A");
    expect(filterButton.textContent).toBe("");
    expect(displayButton.textContent).toBe("");
    openPopover("task-listing-filter-button");
    expect(filterButton.getAttribute("aria-expanded")).toBe("true");
    expect(screen.getByTestId("task-listing-filter-content").textContent).toContain(
      "Workflow filter",
    );
    fireEvent.keyDown(document, { key: "Escape" });

    openPopover("task-listing-display-button");
    expect(screen.getByTestId("task-listing-display-content").textContent).toContain(
      "Card details",
    );
  });

  it("keeps controls labeled and inline inside the mobile view-settings drawer", () => {
    renderToolbar("menu");

    expect(screen.getByTestId("task-listing-menu-controls")).not.toBeNull();
    expect(screen.getByRole("heading", { name: "Filter" })).not.toBeNull();
    expect(screen.getByRole("heading", { name: "Display" })).not.toBeNull();
    expect(screen.getByText("Board")).not.toBeNull();
    expect(screen.getByText("List")).not.toBeNull();
    expect(screen.getByText("Workflow filter")).not.toBeNull();
    expect(screen.getByText("Card details")).not.toBeNull();
    expect(screen.getByTestId("task-listing-view-board").className).toContain("min-h-11");
  });
});
