import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { HTMLAttributes, ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { OfficeTask, OfficeTaskStatus } from "@/lib/state/slices/office/types";
import { MobileTaskBoard } from "./mobile-task-board";

const mocks = vi.hoisted(() => ({
  moveTaskToStatus: vi.fn(),
}));
const STATUS_TRIGGER_TEST_ID = "mobile-task-board-status-trigger";

vi.mock("./use-board-drag", () => ({
  useBoardTaskMove: () => ({ moveTaskToStatus: mocks.moveTaskToStatus }),
}));

vi.mock("@kandev/ui/drawer", () => ({
  Drawer: ({ open, children }: { open: boolean; children: ReactNode }) =>
    open ? <div>{children}</div> : null,
  DrawerContent: ({ children, ...props }: HTMLAttributes<HTMLDivElement>) => (
    <div role="dialog" {...props}>
      {children}
    </div>
  ),
  DrawerDescription: ({ children }: { children: ReactNode }) => <p>{children}</p>,
  DrawerHeader: ({ children }: { children: ReactNode }) => <div>{children}</div>,
  DrawerTitle: ({ children }: { children: ReactNode }) => <h2>{children}</h2>,
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: { office: { meta: null } }) => unknown) =>
    selector({ office: { meta: null } }),
}));

afterEach(cleanup);
beforeEach(() => vi.clearAllMocks());

function task(id: string, status: OfficeTaskStatus): OfficeTask {
  return {
    id,
    workspaceId: "workspace-1",
    identifier: id.toUpperCase(),
    title: `Task ${id}`,
    status,
    priority: "none",
    createdAt: "2026-01-01T00:00:00.000Z",
    updatedAt: "2026-01-01T00:00:00.000Z",
  };
}

const columns = [
  { status: "backlog", label: "Backlog" },
  { status: "todo", label: "To do" },
  { status: "done", label: "Done" },
] satisfies Array<{ status: OfficeTaskStatus; label: string }>;

describe("MobileTaskBoard", () => {
  it("keeps an explicit empty status selected and falls back when that status disappears", () => {
    const onAddTask = vi.fn();
    const onOpenTask = vi.fn();
    const { rerender } = render(
      <MobileTaskBoard
        columns={columns}
        tasks={[task("one", "todo")]}
        onOpenTask={onOpenTask}
        onAddTask={onAddTask}
      />,
    );

    expect(screen.getByTestId(STATUS_TRIGGER_TEST_ID).getAttribute("data-status")).toBe("todo");
    fireEvent.click(screen.getByTestId(STATUS_TRIGGER_TEST_ID));
    fireEvent.click(screen.getByTestId("mobile-task-board-status-option-done"));

    expect(screen.getByTestId("mobile-task-board-column-done").textContent).toContain("No tasks");
    expect(screen.queryByTestId("mobile-task-board-add-task")).toBeNull();

    fireEvent.click(screen.getByTestId(STATUS_TRIGGER_TEST_ID));
    fireEvent.click(screen.getByTestId("mobile-task-board-status-option-todo"));
    fireEvent.click(screen.getByTestId("mobile-task-board-add-task"));
    expect(onAddTask).toHaveBeenCalledWith("todo");

    fireEvent.click(screen.getByTestId(STATUS_TRIGGER_TEST_ID));
    fireEvent.click(screen.getByTestId("mobile-task-board-status-option-done"));

    rerender(
      <MobileTaskBoard
        columns={columns.slice(0, 2)}
        tasks={[task("one", "todo")]}
        onOpenTask={onOpenTask}
        onAddTask={onAddTask}
      />,
    );

    expect(screen.getByTestId(STATUS_TRIGGER_TEST_ID).getAttribute("data-status")).toBe("todo");
    expect(screen.getByTestId(STATUS_TRIGGER_TEST_ID).textContent).toContain("To do");
    expect(screen.getByTestId("mobile-task-board-column-todo")).toBeTruthy();
  });

  it("opens a task card and moves it through the touch status sheet", () => {
    const onOpenTask = vi.fn();
    render(
      <MobileTaskBoard columns={columns} tasks={[task("one", "todo")]} onOpenTask={onOpenTask} />,
    );

    fireEvent.click(screen.getByTestId("mobile-task-board-card-one"));
    expect(onOpenTask).toHaveBeenCalledWith("one");

    fireEvent.click(screen.getByTestId("mobile-task-board-move-one"));
    expect(screen.getByTestId("mobile-task-board-move-sheet")).toBeTruthy();
    fireEvent.click(screen.getByTestId("mobile-task-board-move-option-done"));

    expect(mocks.moveTaskToStatus).toHaveBeenCalledWith("one", "done");
  });
});
