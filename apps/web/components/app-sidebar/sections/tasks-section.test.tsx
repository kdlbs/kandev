import { cleanup, render, screen } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const state = {
  appSidebar: {
    sectionExpanded: {
      tasks: true,
    },
  },
  workspaces: {
    activeId: "ws-1" as string | null,
    items: [{ id: "ws-1", name: "Default" }],
  },
  workspaceRunningTaskCounts: {
    byWorkspaceId: {
      "ws-1": { status: "ready" as const, runningTasks: 1 },
    },
  },
  kanban: { workflowId: "wf-1" as string | null },
  sidebarViews: {
    views: [{ id: "all", name: "All tasks", filters: [] }],
    activeViewId: "all",
    draft: null,
    transitionPending: false,
  },
  sidebarViewsByWorkspace: {
    "ws-1": {
      views: [{ id: "all", name: "All tasks", filters: [] }],
      activeViewId: "all",
      draft: null,
      transitionPending: false,
    },
  },
  toggleAppSidebarSection: vi.fn(),
  setAppSidebarCollapsed: vi.fn(),
  setSidebarActiveView: vi.fn(),
};

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (s: typeof state) => unknown) => selector(state),
  useAppStoreApi: () => ({ getState: () => state }),
}));

vi.mock("@/components/task/task-session-sidebar", () => ({
  TaskSessionSidebar: () => <div data-testid="task-sidebar" />,
}));

vi.mock("@/components/task/sidebar-filter/sidebar-filter-popover", () => ({
  SidebarFilterPopover: ({ trigger }: { trigger: ReactNode }) => trigger,
}));

import { TasksSection } from "./tasks-section";

function renderSection() {
  return render(
    <TooltipProvider>
      <TasksSection collapsed={false} />
    </TooltipProvider>,
  );
}

describe("TasksSection", () => {
  beforeEach(() => {
    state.appSidebar.sectionExpanded.tasks = true;
    state.workspaces.activeId = "ws-1";
    state.kanban.workflowId = "wf-1";
    state.sidebarViews.views = [{ id: "all", name: "All tasks", filters: [] }];
    state.sidebarViews.activeViewId = "all";
    state.sidebarViews.draft = null;
    state.sidebarViewsByWorkspace["ws-1"] = state.sidebarViews;
    state.toggleAppSidebarSection.mockClear();
    state.setAppSidebarCollapsed.mockClear();
    state.setSidebarActiveView.mockClear();
  });

  afterEach(() => cleanup());

  it("keeps the tasks view picker inline in the section header", () => {
    renderSection();

    const picker = screen.getByTestId("tasks-view-picker");
    const header = screen.getByRole("button", { name: "Tasks" }).parentElement;

    expect(header?.contains(picker)).toBe(true);
  });

  it("shows the selected workspace running count beside the Tasks heading", () => {
    renderSection();

    const badge = screen.getByTestId("tasks-running-task-count");
    const headerButton = screen.getByRole("button", { name: "Tasks" });
    expect(headerButton.contains(badge)).toBe(true);
    expect(badge.textContent).toContain("1");
  });

  it("keeps the picker name stable and announces a pending selection", () => {
    state.sidebarViewsByWorkspace["ws-1"].transitionPending = true;
    renderSection();

    const picker = screen.getByTestId("tasks-view-picker");
    expect(picker.getAttribute("aria-label")).toBe("View: All tasks");
    expect(screen.getByRole("status").textContent).toBe("Loading All tasks...");
  });
});
