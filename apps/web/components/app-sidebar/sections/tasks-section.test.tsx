import { cleanup, fireEvent, render, screen } from "@testing-library/react";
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
    } as Record<string, { status: "ready" | "unavailable"; runningTasks: number | null }>,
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

vi.mock("@/components/task/environment-setup/setup-task-links", () => ({
  SetupTaskLinks: () => null,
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
    state.workspaceRunningTaskCounts.byWorkspaceId["ws-1"] = {
      status: "ready",
      runningTasks: 1,
    };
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
    state.workspaceRunningTaskCounts.byWorkspaceId["ws-1"] = { status: "ready", runningTasks: 12 };
    const { container } = renderSection();

    const badge = screen.getByTestId("tasks-running-task-count");
    const headerButton = screen.getByRole("button", { name: "Tasks" });
    expect(headerButton.contains(badge)).toBe(true);
    expect(badge.textContent).toBe("12");
    expect(screen.getByTestId("tasks-running-task-count-dot")).not.toBeNull();
    expect(container.querySelector(".tabler-icon-activity")).toBeNull();
  });

  it("hides the Tasks heading badge when the selected workspace has no running tasks", () => {
    state.workspaceRunningTaskCounts.byWorkspaceId["ws-1"] = { status: "ready", runningTasks: 0 };
    renderSection();

    expect(screen.queryByTestId("tasks-running-task-count")).toBeNull();
  });

  it("shows a stationary placeholder for an unknown Tasks heading count", () => {
    state.workspaceRunningTaskCounts.byWorkspaceId["ws-1"] = {
      status: "unavailable",
      runningTasks: null,
    };
    renderSection();

    const badge = screen.getByTestId("tasks-running-task-count");
    expect(badge.textContent).toBe("\u2013");
    expect(screen.queryByTestId("tasks-running-task-count-dot")).toBeNull();
  });

  it("describes the Tasks heading running count on its owning control", async () => {
    renderSection();

    const headerButton = screen.getByRole("button", { name: "Tasks" });
    fireEvent.focus(headerButton);

    const tooltip = await screen.findByRole("tooltip");
    expect(tooltip.textContent).toBe("1 running task in Default");
    expect(headerButton.getAttribute("aria-describedby")).toBe(tooltip.id);
  });

  it("keeps the picker name stable and announces a pending selection", () => {
    state.sidebarViewsByWorkspace["ws-1"].transitionPending = true;
    renderSection();

    const picker = screen.getByTestId("tasks-view-picker");
    expect(picker.getAttribute("aria-label")).toBe("View: All tasks");
    expect(screen.getByRole("status").textContent).toBe("Loading All tasks...");
  });
});
