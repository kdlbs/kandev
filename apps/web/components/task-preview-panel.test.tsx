import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { StateProvider } from "@/components/state-provider";
import { ToastProvider } from "@/components/toast-provider";
import { TaskPreviewPanel } from "./task-preview-panel";
import type { Task } from "./kanban-card";

const detachTaskMock = vi.hoisted(() => vi.fn().mockResolvedValue({ id: "task-1" }));
const getSubtaskCountMock = vi.hoisted(() => vi.fn().mockResolvedValue({ count: 0 }));
const getTaskArchivePreflightMock = vi.hoisted(() =>
  vi.fn().mockResolvedValue({ repositories: [], blocked_subtasks: 0 }),
);
const getTaskDeletePreflightMock = vi.hoisted(() =>
  vi.fn().mockResolvedValue({
    requires_discard_consent: false,
    confirmation_id: "delete-confirmation-1",
  }),
);
const archiveTaskMock = vi.hoisted(() => vi.fn().mockResolvedValue(undefined));
const deleteTaskMock = vi.hoisted(() => vi.fn().mockResolvedValue(undefined));
const clipboardMocks = vi.hoisted(() => ({ copyToClipboard: vi.fn() }));
vi.mock("@/lib/utils/copy-to-clipboard", () => clipboardMocks);
vi.mock("@/lib/api/domains/kanban-api", async () => {
  const actual = await vi.importActual<typeof import("@/lib/api/domains/kanban-api")>(
    "@/lib/api/domains/kanban-api",
  );
  return {
    ...actual,
    detachTask: detachTaskMock,
    getSubtaskCount: getSubtaskCountMock,
    getTaskArchivePreflight: getTaskArchivePreflightMock,
    getTaskDeletePreflight: getTaskDeletePreflightMock,
    archiveTask: archiveTaskMock,
    deleteTask: deleteTaskMock,
  };
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  detachTaskMock.mockClear();
  getSubtaskCountMock.mockClear();
  getSubtaskCountMock.mockResolvedValue({ count: 0 });
  getTaskArchivePreflightMock.mockClear();
  getTaskArchivePreflightMock.mockResolvedValue({ repositories: [], blocked_subtasks: 0 });
  getTaskDeletePreflightMock.mockClear();
  getTaskDeletePreflightMock.mockResolvedValue({
    requires_discard_consent: false,
    confirmation_id: "delete-confirmation-1",
  });
  archiveTaskMock.mockClear();
  archiveTaskMock.mockResolvedValue(undefined);
  deleteTaskMock.mockClear();
  deleteTaskMock.mockResolvedValue(undefined);
  clipboardMocks.copyToClipboard.mockReset();
  clipboardMocks.copyToClipboard.mockResolvedValue(true);
});

vi.mock("./task/preview-session-tabs", () => ({
  PreviewSessionTabs: () => <div data-testid="preview-session-tabs" />,
}));

const TRIGGER_TEST_ID = "task-preview-actions-menu";
const DETACH_MENU_ITEM_NAME = "Detach from parent";
const DETACH_CONFIRM_POPOVER_TEST_ID = "detach-task-confirm-popover";

const TASK: Task = {
  id: "task-1",
  title: "Fix the sidebar",
  workflowStepId: "step-1",
};

const CHILD_TASK: Task = {
  ...TASK,
  parentTaskId: "task-parent",
};

function renderPanel(ui: React.ReactNode) {
  return render(
    <ToastProvider>
      <StateProvider>
        <TooltipProvider>{ui}</TooltipProvider>
      </StateProvider>
    </ToastProvider>,
  );
}

function rerenderPanel(rerender: (ui: React.ReactNode) => void, ui: React.ReactNode) {
  rerender(
    <ToastProvider>
      <StateProvider>
        <TooltipProvider>{ui}</TooltipProvider>
      </StateProvider>
    </ToastProvider>,
  );
}

function getTrigger() {
  return screen.getByTestId(TRIGGER_TEST_ID);
}

function openMenu() {
  const trigger = getTrigger();
  fireEvent.pointerDown(trigger, { button: 0, pointerId: 1 });
  fireEvent.click(trigger);
  return trigger;
}

function expectMenuOpen(open: boolean) {
  expect(getTrigger().getAttribute("aria-expanded")).toBe(String(open));
}

describe("TaskPreviewPanel actions menu trigger", () => {
  it("renders no trigger when the panel has no subject task", () => {
    renderPanel(<TaskPreviewPanel task={null} onClose={vi.fn()} />);

    expect(screen.queryByTestId(TRIGGER_TEST_ID)).toBeNull();
  });

  it("renders the trigger before Maximize, with the More options accessible name", () => {
    renderPanel(<TaskPreviewPanel task={TASK} onClose={vi.fn()} onMaximize={vi.fn()} />);

    const trigger = getTrigger();
    expect(trigger.getAttribute("aria-label")).toBe("More options");
    expect(trigger.getAttribute("aria-haspopup")).toBe("menu");

    // AC-TASKS-TASK-ACTIONS-MENU-001.1: before Maximize, which is itself
    // before Close.
    const controls = screen.getAllByRole("button");
    const maximizeIndex = controls.findIndex((el) => el.title === "Open full page");
    const triggerIndex = controls.indexOf(trigger);
    expect(triggerIndex).toBeGreaterThanOrEqual(0);
    expect(triggerIndex).toBeLessThan(maximizeIndex);
  });

  it("opens a menu offering Detach from parent for a subject task with a parent", () => {
    renderPanel(<TaskPreviewPanel task={CHILD_TASK} onClose={vi.fn()} />);

    openMenu();

    expect(screen.getByRole("menuitem", { name: DETACH_MENU_ITEM_NAME })).toBeTruthy();
  });

  it("offers no Detach from parent when the subject task has none", () => {
    renderPanel(<TaskPreviewPanel task={TASK} onClose={vi.fn()} />);

    openMenu();

    expect(screen.queryByRole("menuitem", { name: DETACH_MENU_ITEM_NAME })).toBeNull();
  });

  it("requests detach for the subject task and closes the confirmation once it completes (AC-TASKS-TASK-ACTIONS-MENU-003.10)", async () => {
    vi.useFakeTimers();
    renderPanel(<TaskPreviewPanel task={CHILD_TASK} onClose={vi.fn()} />);

    openMenu();
    fireEvent.click(screen.getByRole("menuitem", { name: DETACH_MENU_ITEM_NAME }));
    await act(async () => {
      vi.advanceTimersByTime(300);
    });
    expect(screen.getByTestId(DETACH_CONFIRM_POPOVER_TEST_ID)).toBeTruthy();

    fireEvent.click(screen.getByTestId("detach-task-confirm"));
    vi.useRealTimers();

    await waitFor(() => expect(detachTaskMock).toHaveBeenCalledWith(CHILD_TASK.id));
    await waitFor(() => expect(screen.queryByTestId(DETACH_CONFIRM_POPOVER_TEST_ID)).toBeNull());
  });
});

describe("TaskPreviewPanel actions menu — subject identity change (AC-TASKS-TASK-ACTIONS-MENU-004.5a)", () => {
  const OTHER_TASK: Task = { id: "task-2", title: "Other task", workflowStepId: "step-1" };

  it("closes an open menu, without re-targeting it, when the subject task's identifier changes", () => {
    const onActionsMenuOpenChange = vi.fn();
    const { rerender } = renderPanel(
      <TaskPreviewPanel
        task={TASK}
        onClose={vi.fn()}
        onActionsMenuOpenChange={onActionsMenuOpenChange}
      />,
    );
    openMenu();
    expectMenuOpen(true);
    onActionsMenuOpenChange.mockClear();

    rerenderPanel(
      rerender,
      <TaskPreviewPanel
        task={OTHER_TASK}
        onClose={vi.fn()}
        onActionsMenuOpenChange={onActionsMenuOpenChange}
      />,
    );

    expectMenuOpen(false);
    expect(onActionsMenuOpenChange).toHaveBeenCalledWith(false);
  });

  it("leaves an open menu open across a re-render that keeps the same subject identifier", () => {
    const { rerender } = renderPanel(<TaskPreviewPanel task={TASK} onClose={vi.fn()} />);
    openMenu();
    expectMenuOpen(true);

    // A field-only update to the same task (new object, same id) must not
    // close the menu.
    rerenderPanel(
      rerender,
      <TaskPreviewPanel task={{ ...TASK, title: "Fix the sidebar (renamed)" }} onClose={vi.fn()} />,
    );

    expectMenuOpen(true);
  });
});

describe("TaskPreviewPanel actions menu — focus return to trigger (AC-TASKS-TASK-ACTIONS-MENU-001.12)", () => {
  it("returns focus to the trigger once a cancelled Delete confirmation closes", async () => {
    renderPanel(<TaskPreviewPanel task={TASK} onClose={vi.fn()} />);

    const trigger = openMenu();
    fireEvent.click(screen.getByRole("menuitem", { name: "Delete" }));
    expect(await screen.findByRole("alertdialog")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));

    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    await waitFor(() => expect(document.activeElement).toBe(trigger));
  });

  it("returns focus to the trigger once a cancelled Detach confirmation closes", async () => {
    renderPanel(<TaskPreviewPanel task={CHILD_TASK} onClose={vi.fn()} />);

    const trigger = openMenu();
    fireEvent.click(screen.getByRole("menuitem", { name: DETACH_MENU_ITEM_NAME }));
    const popover = await screen.findByTestId(DETACH_CONFIRM_POPOVER_TEST_ID);

    fireEvent.click(within(popover).getByRole("button", { name: "Cancel" }));

    await waitFor(() => expect(screen.queryByTestId(DETACH_CONFIRM_POPOVER_TEST_ID)).toBeNull());
    await waitFor(() => expect(document.activeElement).toBe(trigger));
  });

  it("returns focus to the trigger once a cancelled Archive confirmation closes for a task with subtasks", async () => {
    getSubtaskCountMock.mockResolvedValue({ count: 2 });
    vi.useFakeTimers();
    renderPanel(<TaskPreviewPanel task={TASK} onClose={vi.fn()} />);

    const trigger = openMenu();
    fireEvent.click(screen.getByRole("menuitem", { name: "Archive" }));
    await act(async () => {
      vi.advanceTimersByTime(300);
    });
    vi.useRealTimers();

    // The subtask count resolves to >0, so this is the AlertDialog cascade
    // branch (`shouldUseDialog`), not the popover.
    const dialog = await screen.findByRole("alertdialog");
    fireEvent.click(within(dialog).getByRole("button", { name: "Cancel" }));

    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    await waitFor(() => expect(document.activeElement).toBe(trigger));
  });
});

describe("TaskPreviewPanel actions menu — terminal activation closes the menu (AC-TASKS-TASK-ACTIONS-MENU-004.2)", () => {
  it("closes the dropdown menu itself as soon as a terminal entry (Archive) is activated", () => {
    renderPanel(<TaskPreviewPanel task={TASK} onClose={vi.fn()} />);

    openMenu();
    expectMenuOpen(true);
    fireEvent.click(screen.getByRole("menuitem", { name: "Archive" }));

    expectMenuOpen(false);
  });

  it("closes the dropdown menu itself as soon as a terminal entry (Detach from parent) is activated", () => {
    renderPanel(<TaskPreviewPanel task={CHILD_TASK} onClose={vi.fn()} />);

    openMenu();
    expectMenuOpen(true);
    fireEvent.click(screen.getByRole("menuitem", { name: DETACH_MENU_ITEM_NAME }));

    expectMenuOpen(false);
  });
});

describe("TaskPreviewPanel actions menu — closes on Archive/Delete success (AC-TASKS-TASK-ACTIONS-MENU-003.3)", () => {
  it("calls onClose once the Archive request resolves, independent of board/snapshot cache state", async () => {
    vi.useFakeTimers();
    const onClose = vi.fn();
    renderPanel(<TaskPreviewPanel task={TASK} onClose={onClose} />);

    openMenu();
    fireEvent.click(screen.getByRole("menuitem", { name: "Archive" }));
    await act(async () => {
      vi.advanceTimersByTime(300);
    });
    vi.useRealTimers();

    const confirmation = await screen.findByTestId("task-archive-confirm-popover");
    fireEvent.click(within(confirmation).getByTestId("archive-task-confirm"));

    await waitFor(() => expect(archiveTaskMock).toHaveBeenCalledWith("task-1", { cascade: false }));
    await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
  });

  it("calls onClose once the Delete request resolves", async () => {
    const onClose = vi.fn();
    renderPanel(<TaskPreviewPanel task={TASK} onClose={onClose} />);

    openMenu();
    fireEvent.click(screen.getByRole("menuitem", { name: "Delete" }));

    const dialog = await screen.findByRole("alertdialog");
    await waitFor(() =>
      expect(getTaskDeletePreflightMock).toHaveBeenCalledWith(["task-1"], false, false),
    );
    fireEvent.click(within(dialog).getByRole("button", { name: "Delete" }));

    await waitFor(() =>
      expect(deleteTaskMock).toHaveBeenCalledWith("task-1", {
        cascade: false,
        discardWorktreeChanges: false,
        confirmationId: "delete-confirmation-1",
      }),
    );
    await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
  });

  it("does not call onClose when the Archive request rejects", async () => {
    archiveTaskMock.mockRejectedValueOnce(new Error("network error"));
    vi.useFakeTimers();
    const onClose = vi.fn();
    renderPanel(<TaskPreviewPanel task={TASK} onClose={onClose} />);

    openMenu();
    fireEvent.click(screen.getByRole("menuitem", { name: "Archive" }));
    await act(async () => {
      vi.advanceTimersByTime(300);
    });
    vi.useRealTimers();

    const confirmation = await screen.findByTestId("task-archive-confirm-popover");
    fireEvent.click(within(confirmation).getByTestId("archive-task-confirm"));

    await waitFor(() => expect(archiveTaskMock).toHaveBeenCalledTimes(1));
    expect(onClose).not.toHaveBeenCalled();
  });
});

describe("TaskPreviewPanel actions menu — confirmation retargeting (AC-TASKS-TASK-ACTIONS-MENU-004.5a)", () => {
  const OTHER_CHILD_TASK: Task = {
    id: "task-3",
    title: "Other child task",
    workflowStepId: "step-1",
    parentTaskId: "task-other-parent",
  };

  function clickDetach() {
    openMenu();
    fireEvent.click(screen.getByRole("menuitem", { name: DETACH_MENU_ITEM_NAME }));
  }

  it("drops a detach confirmation requested for a subject the panel has since swapped away from", async () => {
    vi.useFakeTimers();
    const { rerender } = renderPanel(<TaskPreviewPanel task={CHILD_TASK} onClose={vi.fn()} />);

    clickDetach();

    // Still inside the 300ms open-delay when the subject swaps out.
    await act(async () => {
      vi.advanceTimersByTime(100);
    });
    rerenderPanel(rerender, <TaskPreviewPanel task={OTHER_CHILD_TASK} onClose={vi.fn()} />);
    await act(async () => {
      vi.advanceTimersByTime(300);
    });

    expect(screen.queryByTestId(DETACH_CONFIRM_POPOVER_TEST_ID)).toBeNull();
  });

  it("closes an already-open detach confirmation when the subject swaps away from it", async () => {
    vi.useFakeTimers();
    const { rerender } = renderPanel(<TaskPreviewPanel task={CHILD_TASK} onClose={vi.fn()} />);

    clickDetach();
    await act(async () => {
      vi.advanceTimersByTime(300);
    });
    expect(screen.getByTestId(DETACH_CONFIRM_POPOVER_TEST_ID)).toBeTruthy();

    rerenderPanel(rerender, <TaskPreviewPanel task={OTHER_CHILD_TASK} onClose={vi.fn()} />);

    expect(screen.queryByTestId(DETACH_CONFIRM_POPOVER_TEST_ID)).toBeNull();
  });
});

describe("TaskPreviewPanel copy task link", () => {
  const COPY_TEST_ID = "task-preview-copy-url";
  const ARIA_LABEL_ATTRIBUTE = "aria-label";
  const COPY_LABEL = "Copy task link";
  const COPIED_LABEL = "Task link copied";

  it("renders no copy control when the panel has no subject task", () => {
    renderPanel(<TaskPreviewPanel task={null} onClose={vi.fn()} />);

    expect(screen.queryByTestId(COPY_TEST_ID)).toBeNull();
  });

  it("copies the task's detail URL, keeps a stable name, and announces confirmation", async () => {
    vi.useFakeTimers();
    renderPanel(<TaskPreviewPanel task={TASK} onClose={vi.fn()} />);

    const copyButton = screen.getByTestId(COPY_TEST_ID);
    expect(copyButton.getAttribute(ARIA_LABEL_ATTRIBUTE)).toBe(COPY_LABEL);

    fireEvent.click(copyButton);
    await act(async () => {});

    expect(clipboardMocks.copyToClipboard).toHaveBeenCalledWith(
      `${window.location.origin}/t/${TASK.id}`,
    );
    expect(copyButton.getAttribute(ARIA_LABEL_ATTRIBUTE)).toBe(COPY_LABEL);
    expect(screen.getByRole("status").textContent).toBe(COPIED_LABEL);

    await act(async () => {
      vi.advanceTimersByTime(1500);
    });
    expect(copyButton.getAttribute(ARIA_LABEL_ATTRIBUTE)).toBe(COPY_LABEL);
    expect(screen.getByRole("status").textContent).toBe("");
  });

  it("does not show copied confirmation when the clipboard write fails", async () => {
    clipboardMocks.copyToClipboard.mockResolvedValue(false);
    renderPanel(<TaskPreviewPanel task={TASK} onClose={vi.fn()} />);

    const copyButton = screen.getByTestId(COPY_TEST_ID);
    fireEvent.click(copyButton);

    await waitFor(() => expect(clipboardMocks.copyToClipboard).toHaveBeenCalled());
    expect(copyButton.getAttribute(ARIA_LABEL_ATTRIBUTE)).toBe(COPY_LABEL);
    expect(screen.getByRole("status").textContent).toBe("");
  });

  it("renders the copy control before Maximize, alongside the other panel controls", () => {
    renderPanel(<TaskPreviewPanel task={TASK} onClose={vi.fn()} onMaximize={vi.fn()} />);

    const controls = screen.getAllByRole("button");
    const copyIndex = controls.indexOf(screen.getByTestId(COPY_TEST_ID));
    const maximizeIndex = controls.findIndex((el) => el.title === "Open full page");
    expect(copyIndex).toBeGreaterThanOrEqual(0);
    expect(copyIndex).toBeLessThan(maximizeIndex);
  });

  it("resets the copied confirmation when the previewed task changes (regression)", async () => {
    vi.useFakeTimers();
    const OTHER_TASK: Task = { id: "task-2", title: "Other task", workflowStepId: "step-1" };
    const { rerender } = renderPanel(<TaskPreviewPanel task={TASK} onClose={vi.fn()} />);

    fireEvent.click(screen.getByTestId(COPY_TEST_ID));
    await act(async () => {});
    expect(screen.getByRole("status").textContent).toBe(COPIED_LABEL);

    rerenderPanel(rerender, <TaskPreviewPanel task={OTHER_TASK} onClose={vi.fn()} />);

    expect(screen.getByTestId(COPY_TEST_ID).getAttribute(ARIA_LABEL_ATTRIBUTE)).toBe(COPY_LABEL);
    expect(screen.getByRole("status").textContent).toBe("");
  });
});
