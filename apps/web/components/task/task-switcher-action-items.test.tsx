import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { TaskInterruptionDismissItem } from "./task-switcher-action-items";
import { SingleRemoveGroup } from "./task-switcher-context-remove-group";
import type { TaskSwitcherItem } from "./task-switcher-types";

const dismissMock = vi.hoisted(() => vi.fn());
const useInterruptionMock = vi.hoisted(() => vi.fn());

vi.mock("@/hooks/use-task-interruption", () => ({
  useTaskInterruption: useInterruptionMock,
}));
vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));
vi.mock("./task-action-sheet-items", () => ({
  ContextMenuItem: ({
    children,
    disabled,
    onSelect,
    "data-testid": testId,
  }: {
    children: ReactNode;
    disabled?: boolean;
    onSelect?: (event: Event) => void;
    "data-testid"?: string;
  }) => (
    <button
      type="button"
      disabled={disabled}
      data-testid={testId}
      onClick={() => onSelect?.(new Event("select"))}
    >
      {children}
    </button>
  ),
  ContextMenuSeparator: () => null,
}));

const visibleTask: TaskSwitcherItem = {
  id: "task-1",
  title: "Interrupted task",
  state: "REVIEW",
  interrupted: true,
};

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  useInterruptionMock.mockReturnValue({ dismiss: dismissMock, pendingStamp: null });
});

describe("TaskInterruptionDismissItem", () => {
  it("offers the observed warning for keyboard and pointer selection", () => {
    useInterruptionMock.mockReturnValue({ dismiss: dismissMock, pendingStamp: null });
    render(<TaskInterruptionDismissItem task={visibleTask} stamp="stamp-opened" />);

    const item = screen.getByRole("button", { name: "task:dismissInterruptionWarning" });
    expect(item.hasAttribute("disabled")).toBe(false);
    fireEvent.click(item);

    expect(useInterruptionMock).toHaveBeenCalledWith("task-1");
    expect(dismissMock).toHaveBeenCalledWith("stamp-opened");
  });

  it.each([
    { name: "missing identity", task: visibleTask, stamp: undefined },
    { name: "no interruption", task: { ...visibleTask, interrupted: false }, stamp: "stamp-1" },
    {
      name: "terminal state",
      task: { ...visibleTask, state: "COMPLETED" as const },
      stamp: "stamp-1",
    },
    {
      name: "generating task",
      task: { ...visibleTask, foregroundActivity: "generating" as const },
      stamp: "stamp-1",
    },
    {
      name: "pending permission",
      task: { ...visibleTask, hasPendingPermission: true },
      stamp: "stamp-1",
    },
    { name: "archived task", task: { ...visibleTask, isArchived: true }, stamp: "stamp-1" },
  ])("omits the row for $name", ({ task, stamp }) => {
    useInterruptionMock.mockReturnValue({ dismiss: dismissMock, pendingStamp: null });
    render(<TaskInterruptionDismissItem task={task} stamp={stamp} />);
    expect(screen.queryByTestId("task-context-dismiss-interruption")).toBeNull();
  });

  it("disables a duplicate request for the opened stamp", () => {
    useInterruptionMock.mockReturnValue({ dismiss: dismissMock, pendingStamp: "stamp-1" });
    render(<TaskInterruptionDismissItem task={visibleTask} stamp="stamp-1" />);
    expect(screen.getByTestId("task-context-dismiss-interruption").hasAttribute("disabled")).toBe(
      true,
    );
  });
});

describe("SingleRemoveGroup", () => {
  it("disables Delete while the task is being unarchived", () => {
    render(
      <SingleRemoveGroup
        task={{ ...visibleTask, isArchived: true }}
        isUnarchiving
        actingIds={[]}
        actingOnSelection={false}
        onDeleteTask={vi.fn()}
      />,
    );

    expect(screen.getByRole("button", { name: "task:delete" }).hasAttribute("disabled")).toBe(true);
  });
});
