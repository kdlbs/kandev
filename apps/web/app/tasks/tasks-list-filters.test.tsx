import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { TasksListFilters } from "./tasks-list-filters";

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: true }),
}));

afterEach(cleanup);

describe("TasksListFilters filter count", () => {
  it("counts every selected ID across both dimensions", () => {
    render(
      <TasksListFilters
        searchQuery=""
        onSearchChange={() => {}}
        workflowIds={["w1", "w2", "w3"]}
        onWorkflowChange={() => {}}
        repositoryIds={["r1", "r2"]}
        onRepositoryChange={() => {}}
        workflows={[]}
        repositories={[]}
        onClearFilters={() => {}}
        archiveMode="active"
        onArchiveModeChange={() => {}}
        displayOptions={null}
        total={0}
        isLoading={false}
      />,
    );
    expect(screen.getByTestId("tasks-list-filters-trigger").textContent).toContain("(5)");
  });
});
