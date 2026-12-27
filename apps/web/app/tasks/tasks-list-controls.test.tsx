import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { TASKS_LIST_SORT_OPTIONS, TASKS_LIST_GROUP_OPTIONS } from "@/lib/tasks/tasks-list-options";
import { pluginRegistry } from "@/lib/plugins/registry";
import { TooltipProvider } from "@kandev/ui/tooltip";
import type { ComponentProps } from "react";
import type { KanbanDisplayDropdown } from "@/components/kanban-display-dropdown";
import { TasksListControls, TasksListHeaderToolbar } from "./tasks-list-controls";

vi.mock("@/components/kanban-display-dropdown", () => ({
  KanbanDisplayDropdown: ({
    section,
    pluginFilters,
  }: ComponentProps<typeof KanbanDisplayDropdown>) =>
    section === "filters" ? (
      <div>{pluginFilters?.map((filter) => filter.label).join(", ")}</div>
    ) : (
      <div data-testid="list-details-display-control" />
    ),
}));

const facetOptions = [{ value: "facet:plugin:tags", label: "tasks:groupByState" }];
const pluginId = "task-tools";

afterEach(() => {
  cleanup();
  pluginRegistry.unregisterPlugin(pluginId);
});

function openToolbarPanel(testId: string) {
  const trigger = screen.getByTestId(testId);
  fireEvent.pointerDown(trigger, { button: 0, ctrlKey: false, pointerType: "mouse" });
  fireEvent.pointerUp(trigger, { button: 0, ctrlKey: false, pointerType: "mouse" });
  fireEvent.click(trigger);
}

describe("desktop task-list facet options", () => {
  function renderControls(facets = facetOptions) {
    render(
      <TasksListControls
        archiveMode="active"
        onArchiveModeChange={vi.fn()}
        tasksListSort="updated_desc"
        onTasksListSortChange={vi.fn()}
        tasksListGroup="workflow_step"
        onTasksListGroupChange={vi.fn()}
        facetOptions={facets}
      />,
    );
  }

  it("shows a catalog-key-shaped plugin label verbatim in both menus", () => {
    renderControls();
    for (const id of ["tasks-list-sort", "tasks-list-group"]) {
      fireEvent.click(screen.getByTestId(id));
      const listbox = screen.getByRole("listbox");
      expect(within(listbox).getByRole("option", { name: "tasks:groupByState" })).toBeTruthy();
      fireEvent.keyDown(listbox, { key: "Escape" });
    }
  });

  it("has only built-in options without a registered facet", () => {
    renderControls([]);
    for (const [id, count] of [
      ["tasks-list-sort", TASKS_LIST_SORT_OPTIONS.length],
      ["tasks-list-group", TASKS_LIST_GROUP_OPTIONS.length],
    ] as const) {
      fireEvent.click(screen.getByTestId(id));
      expect(within(screen.getByRole("listbox")).getAllByRole("option")).toHaveLength(count);
      fireEvent.keyDown(screen.getByRole("listbox"), { key: "Escape" });
    }
  });
});

describe("shared task-list toolbar", () => {
  it("keeps view, scope filters, archive filters, and list display options together", () => {
    const onViewChange = vi.fn();
    pluginRegistry.forPlugin(pluginId).registerTaskFilter({
      id: "tags",
      label: "Plugin tags",
      getOptions: () => [{ value: "bug", label: "Bug" }],
      matches: () => true,
    });
    render(
      <TasksListHeaderToolbar
        archiveMode="active"
        onArchiveModeChange={vi.fn()}
        filters={{
          searchQuery: "incident",
          onSearchChange: vi.fn(),
          workflowIds: ["workflow-1"],
          onWorkflowChange: vi.fn(),
          repositoryIds: ["repository-1"],
          onRepositoryChange: vi.fn(),
          workflows: [{ id: "workflow-1", name: "Workflow One" }],
          repositories: [{ id: "repository-1", name: "Repository One" }],
          onClearFilters: vi.fn(),
        }}
        tasksListSort="title_asc"
        onTasksListSortChange={vi.fn()}
        tasksListGroup="workflow_step"
        onTasksListGroupChange={vi.fn()}
        onViewChange={onViewChange}
      />,
      { wrapper: TooltipProvider },
    );

    expect(screen.getByTestId("task-listing-view-list").getAttribute("data-state")).toBe("on");
    fireEvent.click(screen.getByTestId("task-listing-view-board"));
    expect(onViewChange).toHaveBeenCalledWith("board");

    openToolbarPanel("task-listing-filter-button");
    expect(screen.getByTestId("task-listing-filter-content").textContent).toContain("Archived");
    expect(screen.getByTestId("tasks-list-workflow-filter")).toBeTruthy();
    expect(screen.getByTestId("tasks-list-repository-filter")).toBeTruthy();
    expect(
      within(screen.getByTestId("task-listing-filter-content")).getByText("Plugin tags"),
    ).toBeTruthy();

    fireEvent.keyDown(document, { key: "Escape" });
    openToolbarPanel("task-listing-display-button");
    const display = screen.getByTestId("task-listing-display-content");
    expect(within(display).getByTestId("tasks-list-sort")).toBeTruthy();
    expect(within(display).getByTestId("tasks-list-group")).toBeTruthy();
    expect(within(display).getByTestId("list-details-display-control")).toBeTruthy();
  });
});
