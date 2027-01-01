import {
  act,
  fireEvent,
  render,
  renderHook,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ToastProvider } from "@/components/toast-provider";
import {
  MobileTaskList,
  useTaskSheetSelectionController,
} from "@/components/task/mobile/session-task-switcher-sheet";
import type { MobileTaskListProps } from "@/components/task/mobile/session-task-switcher-sheet";
import { selectTaskFromSheet } from "@/components/task/mobile/session-task-switcher-sheet-selection";
import type { TaskSwitcherItem } from "@/components/task/task-switcher";
import type { TaskSession } from "@/lib/types/http";
import { useState } from "react";
import { DrawerTitle } from "@kandev/ui/drawer";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import { MobileActionConfirmation } from "@/components/confirmation/mobile-action-confirmation";
import { TaskSwitcherDrawer } from "./task-switcher-drawer";
import { TaskPickerSurface } from "./task-picker-surface";
import { WorkspaceSwitcher } from "../workspace-switcher";

const mocks = vi.hoisted(() => ({
  toggleSidebarGroupCollapsed: vi.fn(),
  appState: {
    workspaces: { activeId: "workspace-1" },
    repositories: { itemsByWorkspaceId: {} },
    taskPRs: { byTaskId: {} },
    taskMRs: { byWorkspaceId: {} },
    comments: { byTaskId: {} },
    userSettings: { sidebarTaskColors: {}, unreadTaskDot: false, unreadTaskDotHideDelaySeconds: 0 },
    tasks: { activeSessionId: null },
    kanban: { tasks: [] },
    kanbanMulti: { snapshots: {} },
    taskSessions: { items: {} },
    taskSessionsByTask: { itemsByTaskId: {} },
    agentProfiles: { items: [] },
  },
}));

const TASK_FILTER_LABEL = "Task filter";
const WORKSPACE_A = "Workspace A";
const WORKSPACE_B = "Workspace B";

type MockAppState = typeof mocks.appState & {
  toggleSidebarGroupCollapsed: typeof mocks.toggleSidebarGroupCollapsed;
};

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: MockAppState) => unknown) =>
    selector({
      ...mocks.appState,
      toggleSidebarGroupCollapsed: mocks.toggleSidebarGroupCollapsed,
    }),
  // TaskNestContextMenuItems (rendered inside the shared context menu) reads
  // the store api via useNestTask; provide a minimal stub so it renders.
  useAppStoreApi: () => ({
    getState: () => ({
      kanbanMulti: { snapshots: {} },
      userSettings: { revision: null, sidebarTaskColors: {} },
    }),
  }),
}));

vi.mock("../environment-setup/setup-task-links", () => ({ SetupTaskLinks: () => null }));

vi.mock("@/hooks/domains/sidebar/use-effective-sidebar-view", () => ({
  useEffectiveSidebarView: () => ({
    id: "default",
    name: "Default",
    filters: [],
    sort: { key: "updatedAt", direction: "desc" },
    group: "workflowStep",
    collapsedGroups: [],
  }),
}));

vi.mock("@/hooks/domains/sidebar/use-sidebar-task-prefs", () => ({
  useSidebarTaskPrefs: () => ({
    pinnedTaskIds: [],
    orderedTaskIds: [],
    subtaskOrderByParentId: {},
    togglePinnedTask: vi.fn(),
    handleReorderGroup: vi.fn(),
    handleReorderSubtasks: vi.fn(),
  }),
}));

function task(id: string): TaskSwitcherItem {
  return {
    id,
    title: `Task ${id}`,
    state: "TODO",
    workflowId: "workflow-1",
    workflowName: "Workflow",
    workflowStepId: "step-1",
    workflowStepTitle: "Build",
  };
}

it.each(["click", "Escape"])(
  "keeps the Tasks drawer open when %s cancels confirmation",
  (action) => {
    const previousWidth = window.innerWidth;
    const onDrawerOpenChange = vi.fn();
    Object.defineProperty(window, "innerWidth", { configurable: true, value: 390 });
    function Tasks() {
      const [confirm, setConfirm] = useState(false);
      return (
        <TaskSwitcherDrawer open onOpenChange={onDrawerOpenChange}>
          <DrawerTitle>Tasks</DrawerTitle>
          <input aria-label={TASK_FILTER_LABEL} defaultValue="Work in progress" />
          <button onClick={() => setConfirm(true)}>Archive target</button>
          <MobileActionConfirmation
            open={confirm}
            onOpenChange={setConfirm}
            targetKey="task"
            title="Archive task?"
            subject="Target"
            cancelLabel="Cancel"
            confirmLabel="Archive"
            onConfirm={vi.fn()}
          />
        </TaskSwitcherDrawer>
      );
    }
    const view = render(<Tasks />);
    try {
      const drawer = screen.getByRole("dialog", { name: "Tasks" });
      const input = screen.getByRole("textbox", { name: TASK_FILTER_LABEL });
      fireEvent.click(screen.getByRole("button", { name: "Archive target" }));
      expect(screen.getByRole("dialog", { name: "Archive task?" })).toBe(drawer);
      expect(screen.getAllByRole("dialog", { hidden: true })).toHaveLength(1);
      expect(screen.queryByRole("textbox", { name: TASK_FILTER_LABEL })).toBeNull();
      const cancel = screen.getByRole("button", { name: "Cancel" });
      if (action === "Escape") fireEvent.keyDown(cancel, { key: "Escape" });
      else fireEvent.click(cancel);
      expect(screen.getByRole("textbox", { name: TASK_FILTER_LABEL })).toBe(input);
      expect(onDrawerOpenChange).not.toHaveBeenCalled();
    } finally {
      view.unmount();
      Object.defineProperty(window, "innerWidth", { configurable: true, value: previousWidth });
    }
  },
);

it("restores the original pointer style when workspace selection unmounts the nested menu and drawer", async () => {
  const originalPointerEvents = document.body.style.pointerEvents;
  document.body.style.pointerEvents = "auto";
  function Navigation() {
    const [mounted, setMounted] = useState(true);
    return mounted ? (
      <TaskSwitcherDrawer open onOpenChange={vi.fn()}>
        <DrawerTitle>Tasks</DrawerTitle>
        <WorkspaceSwitcher
          workspaces={[
            { id: "a", name: WORKSPACE_A },
            { id: "b", name: WORKSPACE_B },
          ]}
          activeWorkspaceId="a"
          onSelect={() => setMounted(false)}
        />
      </TaskSwitcherDrawer>
    ) : (
      <button>Destination</button>
    );
  }
  const view = render(<Navigation />);
  try {
    expect(document.body.style.pointerEvents).toBe("none");
    fireEvent.keyDown(screen.getByRole("button", { name: WORKSPACE_A }), { key: "Enter" });
    await screen.findByRole("menuitem", { name: WORKSPACE_B });
    fireEvent.click(screen.getByRole("menuitem", { name: WORKSPACE_B }));
    await screen.findByRole("button", { name: "Destination" });
    await waitFor(() => expect(document.body.style.pointerEvents).toBe("auto"));
  } finally {
    view.unmount();
    document.body.style.pointerEvents = originalPointerEvents;
  }
});

it.each(["", "auto"])(
  "restores pointer style '%s' if navigation disposes the drawer during the menu exit animation",
  async (pointerStyle) => {
    const originalPointerEvents = document.body.style.pointerEvents;
    document.body.style.pointerEvents = pointerStyle;
    const styles = document.createElement("style");
    styles.textContent = `[data-slot="dropdown-menu-content"] { animation-name: menu-in; }
    [data-slot="dropdown-menu-content"][data-state="closed"] { animation-name: menu-out; }`;
    document.head.append(styles);
    const view = render(
      <TaskSwitcherDrawer open onOpenChange={vi.fn()}>
        <DrawerTitle>Tasks</DrawerTitle>
        <WorkspaceSwitcher
          workspaces={[
            { id: "a", name: WORKSPACE_A },
            { id: "b", name: WORKSPACE_B },
          ]}
          activeWorkspaceId="a"
          onSelect={vi.fn()}
        />
      </TaskSwitcherDrawer>,
    );
    try {
      fireEvent.keyDown(screen.getByRole("button", { name: WORKSPACE_A }), { key: "Enter" });
      const item = await screen.findByRole("menuitem", { name: WORKSPACE_B });
      const menu = screen.getByRole("menu");
      fireEvent.animationStart(menu, { animationName: "menu-in" });
      fireEvent.click(item);
      expect(menu.getAttribute("data-state")).toBe("closed");
      expect(menu.isConnected).toBe(true);
      expect(document.body.style.pointerEvents).toBe("none");
      view.unmount();
      await waitFor(() => expect(document.body.style.pointerEvents).toBe(pointerStyle));
    } finally {
      view.unmount();
      styles.remove();
      document.body.style.pointerEvents = originalPointerEvents;
    }
  },
);

it.each(["", "auto"])(
  "keeps standalone dropdown menus modal and restores pointer style '%s'",
  async (pointerStyle) => {
    const originalPointerEvents = document.body.style.pointerEvents;
    document.body.style.pointerEvents = pointerStyle;
    const onSelect = vi.fn();
    const view = render(
      <DropdownMenu>
        <DropdownMenuTrigger>{WORKSPACE_A}</DropdownMenuTrigger>
        <DropdownMenuContent>
          <DropdownMenuItem onSelect={() => onSelect("b")}>{WORKSPACE_B}</DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>,
    );
    try {
      fireEvent.keyDown(screen.getByRole("button", { name: WORKSPACE_A }), { key: "Enter" });
      const item = await screen.findByRole("menuitem", { name: WORKSPACE_B });
      await waitFor(() => expect(document.body.style.pointerEvents).toBe("none"));
      fireEvent.click(item);
      expect(onSelect).toHaveBeenCalledWith("b");
      await waitFor(() => expect(document.body.style.pointerEvents).toBe(pointerStyle));
    } finally {
      view.unmount();
      document.body.style.pointerEvents = originalPointerEvents;
    }
  },
);

it("keeps the Tasks modal through workspace changes and releases its pointer lock on close", async () => {
  const originalPointerEvents = document.body.style.pointerEvents;
  const workspaceA = "workspace-a";
  const workspaceB = "workspace-b";
  function picker(workspaceId: string, open: boolean) {
    return (
      <TaskPickerSurface
        presentation="drawer"
        workspaceId={workspaceId}
        open={open}
        onOpenChange={vi.fn()}
      >
        <DrawerTitle>Tasks</DrawerTitle>
        <input aria-label={TASK_FILTER_LABEL} defaultValue="Current filter" />
      </TaskPickerSurface>
    );
  }
  const view = render(picker(workspaceA, true));
  try {
    const modal = screen.getByRole("dialog", { name: "Tasks" });
    const input = screen.getByRole("textbox", { name: TASK_FILTER_LABEL });
    fireEvent.change(input, { target: { value: "Retained input" } });
    view.rerender(picker(workspaceA, true));
    expect(screen.getByRole("textbox", { name: TASK_FILTER_LABEL })).toBe(input);
    expect((input as HTMLInputElement).value).toBe("Retained input");
    view.rerender(picker(workspaceB, true));
    expect(screen.getByRole("dialog", { name: "Tasks" })).toBe(modal);
    const nextInput = screen.getByRole("textbox", { name: TASK_FILTER_LABEL });
    expect(nextInput).not.toBe(input);
    expect((nextInput as HTMLInputElement).value).toBe("Current filter");
    view.rerender(picker(workspaceB, false));
    expect(screen.queryByRole("dialog", { name: "Tasks", hidden: true })).toBeNull();
    await waitFor(() => expect(document.body.style.pointerEvents).not.toBe("none"));
    expect(document.body.hasAttribute("data-scroll-locked")).toBe(false);
    view.rerender(picker(workspaceA, true));
    expect(screen.getByRole("dialog", { name: "Tasks" })).toBeDefined();
    view.rerender(picker(workspaceA, false));
    expect(screen.queryByRole("dialog", { name: "Tasks", hidden: true })).toBeNull();
    await waitFor(() => expect(document.body.style.pointerEvents).not.toBe("none"));
    expect(document.body.hasAttribute("data-scroll-locked")).toBe(false);
  } finally {
    view.unmount();
    document.body.style.pointerEvents = originalPointerEvents;
  }
});

describe("MobileTaskList", () => {
  beforeEach(() => {
    mocks.toggleSidebarGroupCollapsed.mockClear();
  });

  it("toggles workflow-step groups from the mobile sidebar", () => {
    render(
      <ToastProvider>
        <MobileTaskList
          tasks={["1", "2", "3", "4", "5"].map(task)}
          workflows={[]}
          stepsByWorkflowId={{}}
          activeTaskId={null}
          selectedTaskId={null}
          onSelectTask={vi.fn()}
          onArchiveTask={vi.fn()}
          onDeleteTask={vi.fn()}
          onDetachTask={vi.fn()}
          deletingTaskId={null}
        />
      </ToastProvider>,
    );

    const header = screen.getByTestId("sidebar-group-header");
    expect(header.textContent).toContain("Build");
    expect(header.textContent).toContain("5");

    fireEvent.click(header);

    expect(mocks.toggleSidebarGroupCollapsed).toHaveBeenCalledWith("default", "step-1");
  });

  it("opens detach from the touch task actions button for a subtask", () => {
    const onDetachTask = vi.fn();
    render(
      <ToastProvider>
        <MobileTaskList
          tasks={[task("parent"), { ...task("child"), parentTaskId: "parent" }]}
          workflows={[]}
          stepsByWorkflowId={{}}
          activeTaskId={null}
          selectedTaskId={null}
          onSelectTask={vi.fn()}
          onArchiveTask={vi.fn()}
          onDeleteTask={vi.fn()}
          onDetachTask={onDetachTask}
          deletingTaskId={null}
        />
      </ToastProvider>,
    );

    const childRow = screen
      .getByText("Task child")
      .closest<HTMLElement>("[data-testid='sidebar-task-item']");
    expect(childRow).not.toBeNull();
    fireEvent.click(within(childRow!).getByRole("button", { name: "Task actions" }));
    fireEvent.click(screen.getByRole("menuitem", { name: "Detach from parent" }));

    expect(onDetachTask).toHaveBeenCalledWith("child");
  });

  it("opens edit from the touch task actions button", () => {
    const onEditTask = vi.fn();
    const editableTask = task("editable");
    render(
      <ToastProvider>
        <MobileTaskList
          tasks={[editableTask]}
          workflows={[]}
          stepsByWorkflowId={{}}
          activeTaskId={null}
          selectedTaskId={null}
          onSelectTask={vi.fn()}
          onEditTask={onEditTask}
          onArchiveTask={vi.fn()}
          onDeleteTask={vi.fn()}
          onDetachTask={vi.fn()}
          deletingTaskId={null}
        />
      </ToastProvider>,
    );

    const row = screen
      .getByText(editableTask.title)
      .closest<HTMLElement>("[data-testid='sidebar-task-item']");
    expect(row).not.toBeNull();
    fireEvent.click(within(row!).getByRole("button", { name: "Task actions" }));
    fireEvent.click(screen.getByRole("menuitem", { name: "Edit" }));

    expect(onEditTask).toHaveBeenCalledWith(editableTask);
  });
});

describe("MobileTaskList move options", () => {
  it("hands move options to the owning mobile task surface", async () => {
    const onRequestMoveOptions = vi.fn();
    const props: MobileTaskListProps = {
      tasks: [task("movable")],
      workflows: [{ id: "workflow-1", name: "Workflow" }],
      stepsByWorkflowId: {
        "workflow-1": [
          { id: "step-1", title: "Build" },
          { id: "step-2", title: "Review" },
        ],
      },
      activeTaskId: null,
      selectedTaskId: null,
      onSelectTask: vi.fn(),
      onArchiveTask: vi.fn(),
      onDeleteTask: vi.fn(),
      onDetachTask: vi.fn(),
      deletingTaskId: null,
      onRequestMoveOptions,
    };

    render(
      <ToastProvider>
        <MobileTaskList {...props} />
      </ToastProvider>,
    );

    const row = screen
      .getByText("Task movable")
      .closest<HTMLElement>("[data-testid='sidebar-task-item']");
    expect(row).not.toBeNull();
    fireEvent.click(within(row!).getByRole("button", { name: "Task actions" }));
    const moveTo = await screen.findByTestId("task-context-move-to");
    fireEvent.pointerMove(moveTo, { pointerType: "mouse" });
    fireEvent.pointerMove(await screen.findByTestId("task-context-move-step"), {
      pointerType: "mouse",
    });
    const step = await screen.findByTestId("task-context-step-step-2");
    fireEvent.pointerMove(step, {
      pointerType: "mouse",
    });
    fireEvent.click(await screen.findByTestId("task-context-step-options-step-2"));

    expect(onRequestMoveOptions).toHaveBeenCalledOnce();
    expect(onRequestMoveOptions).toHaveBeenCalledWith("movable", "workflow-1", "step-2");
    expect(screen.queryByTestId("workflow-move-options")).toBeNull();
  });
});

describe("SessionTaskSwitcherSheet lifecycle", () => {
  it("invalidates a deferred selection when responsive remount replaces the sheet", async () => {
    const phoneTaskId = "task-phone";
    const tabletTaskId = "task-tablet";
    let resolveOldLoad: (sessions: TaskSession[]) => void = () => undefined;
    let resolveNewLoad: (sessions: TaskSession[]) => void = () => undefined;
    const oldLoad = vi.fn(
      () =>
        new Promise<TaskSession[]>((resolve) => {
          resolveOldLoad = resolve;
        }),
    );
    const newLoad = vi.fn(
      () =>
        new Promise<TaskSession[]>((resolve) => {
          resolveNewLoad = resolve;
        }),
    );
    const setActiveSession = vi.fn();
    const navigate = vi.fn();
    const onOpenChange = vi.fn();
    const state = {
      lastSessionByTaskId: {},
      environmentIdBySessionId: {},
      taskSessionsById: {},
    };
    const oldSheet = renderHook(() => useTaskSheetSelectionController());

    selectTaskFromSheet({
      selectionController: oldSheet.result.current,
      taskId: phoneTaskId,
      task: { primarySessionId: "primary-phone", taskPendingAction: "clarification" },
      state,
      loadTaskSessionsForTask: oldLoad,
      setActiveSession,
      setActiveTask: vi.fn(),
      navigate,
      onOpenChange,
    });
    oldSheet.unmount();

    const tabletSheet = renderHook(() => useTaskSheetSelectionController());
    selectTaskFromSheet({
      selectionController: tabletSheet.result.current,
      taskId: tabletTaskId,
      task: { primarySessionId: "primary-tablet", taskPendingAction: "clarification" },
      state,
      loadTaskSessionsForTask: newLoad,
      setActiveSession,
      setActiveTask: vi.fn(),
      navigate,
      onOpenChange,
    });
    await act(async () => {
      resolveNewLoad([
        {
          id: "owner-tablet",
          task_id: tabletTaskId,
          state: "WAITING_FOR_INPUT",
          pending_action: "clarification",
        } as TaskSession,
      ]);
    });
    await act(async () => {
      resolveOldLoad([
        {
          id: "owner-phone",
          task_id: phoneTaskId,
          state: "WAITING_FOR_INPUT",
          pending_action: "clarification",
        } as TaskSession,
      ]);
    });

    expect(setActiveSession).toHaveBeenCalledTimes(1);
    expect(setActiveSession).toHaveBeenCalledWith(tabletTaskId, "owner-tablet");
    expect(navigate).toHaveBeenCalledTimes(1);
    expect(navigate).toHaveBeenCalledWith(tabletTaskId, "owner-tablet");
    expect(onOpenChange).toHaveBeenCalledTimes(1);
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });
});
