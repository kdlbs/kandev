import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type {
  PluginDataOpenTask,
  PluginDataOpenTasks,
  PluginDataOpenTasksResource,
  PluginDataSnapshot,
} from "@kdlbs/plugin-sdk";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { buildHostApi } from "@/lib/plugins/host-api";
import { createAppStore } from "@/lib/state/store";
import { Button as RecipeButton } from "./recipe-controls";
import { TasksFrame } from "./recipe-tasks-frame";
import { Column, Columns, TaskList, TaskRow, type TaskRowData } from "./recipe-tasks-layout";

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: vi.fn(),
}));

const responsiveMock = vi.mocked(useResponsiveBreakpoint);

function setViewport(options: { isMobile?: boolean; isFinePointer?: boolean } = {}) {
  responsiveMock.mockReturnValue({
    breakpoint: options.isMobile ? "mobile" : "desktop",
    isMobile: options.isMobile ?? false,
    isWidePhone: false,
    isTablet: false,
    isDesktop: !options.isMobile,
    isCompactDesktop: false,
    isFullDesktop: !options.isMobile,
    isFinePointer: options.isFinePointer ?? true,
    usesDesktopWorkbench: !options.isMobile,
  });
}

const STEP_NAME = "In progress";
const WAITING_ROOM = "Waiting room";
const TASK_ONE_TITLE = "Task task-1";
const UPDATED_AT = "2026-12-01T00:00:00Z";
type Snapshot = PluginDataSnapshot<PluginDataOpenTasks>;

function makeResource(initial: Snapshot) {
  const snapshot = initial;
  const listeners = new Set<() => void>();
  const refetch = vi.fn(async () => {});
  const loadMore = vi.fn(async () => {});
  const resource: PluginDataOpenTasksResource = {
    getSnapshot: () => snapshot,
    subscribe: (listener: () => void) => {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    refetch,
    loadMore,
  };
  return { resource, refetch, loadMore };
}

function openTask(overrides: Partial<PluginDataOpenTask> & { id: string }): PluginDataOpenTask {
  return {
    title: `Task ${overrides.id}`,
    workflowId: "wf-1",
    stepId: "step-1",
    version: UPDATED_AT,
    state: "IN_PROGRESS",
    stepName: STEP_NAME,
    stepOrder: 1,
    activity: "",
    ...overrides,
  };
}

function row(overrides: Partial<TaskRowData> & { id: string }): TaskRowData {
  return {
    title: `Task ${overrides.id}`,
    stateLabel: STEP_NAME,
    workflowName: "",
    stepName: STEP_NAME,
    stepOrder: 1,
    activityLabel: "",
    updatedAt: UPDATED_AT,
    ...overrides,
  };
}

function classTokens(element: Element): string[] {
  return element.className.split(/\s+/);
}

beforeEach(() => {
  setViewport();
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("task list and column surfaces", () => {
  it("points an empty frame with an add form to that form", () => {
    const { resource } = makeResource({ kind: "ready", value: { items: [], total: 0 } });
    render(
      <TasksFrame resource={resource} onOpenTask={vi.fn()} onStart={vi.fn()} hasAddForm>
        {() => <span>child</span>}
      </TasksFrame>,
    );

    expect(screen.getByText("No open tasks")).not.toBeNull();
    expect(screen.getByText("Add one above.")).not.toBeNull();
    expect(screen.queryByRole("button", { name: "Open chat" })).toBeNull();
    expect(screen.queryByText("Open a chat to see your tasks here.")).toBeNull();
  });

  it("uses divided rows in a narrow TaskList and keeps borders inside board columns", () => {
    const list = render(
      <TaskList>
        <TaskRow task={row({ id: "task-1" })} />
        <TaskRow task={row({ id: "task-2" })} />
      </TaskList>,
    );
    const listClasses = classTokens(list.container.firstElementChild!);
    expect(listClasses).toEqual(expect.arrayContaining(["-mx-2", "@min-[30rem]/tasks:gap-1.5"]));
    expect(listClasses).not.toContain("divide-y");
    expect(listClasses).not.toContain("divide-border");
    const rowClasses = classTokens(screen.getByText(TASK_ONE_TITLE).closest("div")!);
    expect(rowClasses).not.toContain("border");
    expect(rowClasses).not.toContain("bg-card");
    expect(rowClasses).not.toContain("px-2.5");
    expect(rowClasses).toEqual(
      expect.arrayContaining([
        "relative",
        "px-2",
        "rounded-md",
        "before:absolute",
        "before:inset-x-2",
        "before:top-0",
        "before:h-px",
        "before:bg-border",
        "first:before:hidden",
        "@min-[30rem]/tasks:before:hidden",
        "@min-[30rem]/tasks:border",
        "@min-[30rem]/tasks:bg-card",
      ]),
    );
    cleanup();

    const board = render(
      <Columns>
        <Column title="Todo">
          <TaskRow task={row({ id: "task-1", stepName: "Todo" })} />
        </Column>
      </Columns>,
    );
    const boardRow = classTokens(board.getByText(TASK_ONE_TITLE).closest("div")!);
    expect(boardRow).toEqual(
      expect.arrayContaining(["border", "border-border", "bg-card", "px-2.5", "rounded-md"]),
    );
    expect(boardRow).not.toContain("-mx-2");
    cleanup();

    const nested = render(
      <Columns>
        <Column title="Todo">
          <TaskList>
            <TaskRow task={row({ id: "task-1", stepName: "Todo" })} />
          </TaskList>
        </Column>
      </Columns>,
    );
    const nestedList = classTokens(nested.getByText(TASK_ONE_TITLE).closest("div")!.parentElement!);
    expect(nestedList).not.toContain("divide-y");
    expect(nestedList).toContain("gap-1.5");
  });
});

describe("task layout touch and props", () => {
  it("renders rows as buttons only with onOpen and hides step names inside a Column", () => {
    const onOpen = vi.fn();
    const standalone = render(<TaskRow task={row({ id: "task-1", stepName: WAITING_ROOM })} />);
    expect(standalone.container.querySelector("button")).toBeNull();
    expect(screen.getByText(WAITING_ROOM)).not.toBeNull();
    cleanup();

    const clickable = render(
      <Columns>
        <Column title="Todo">
          <TaskRow
            task={row({ id: "task-1", stepName: WAITING_ROOM, activityLabel: "Working" })}
            onOpen={onOpen}
          />
        </Column>
      </Columns>,
    );
    expect(screen.queryByText(WAITING_ROOM)).toBeNull();
    expect(screen.getByText("Working")).not.toBeNull();
    expect(screen.getByText(TASK_ONE_TITLE).closest("button")!.className).not.toContain("min-h-11");
    fireEvent.click(screen.getByRole("button", { name: /Task task-1/ }));
    expect(onOpen).toHaveBeenCalledWith("task-1");
    clickable.unmount();
  });

  it("shows workflow metadata and trailing controls beside the task open action", () => {
    const onOpen = vi.fn();
    render(
      <TaskRow task={row({ id: "task-1", workflowName: "Support" })} onOpen={onOpen}>
        <button type="button">Move</button>
      </TaskRow>,
    );

    fireEvent.click(screen.getByRole("button", { name: /Task task-1/ }));

    expect(screen.getByText("Support")).toBeTruthy();
    expect(onOpen).toHaveBeenCalledWith("task-1");
    expect(screen.getByRole("button", { name: "Move" }).closest("button")).toBe(
      screen.getByRole("button", { name: "Move" }),
    );
  });

  it("gives task row actions a quiet outline default and shows nearby errors", () => {
    render(
      <TaskRow task={row({ id: "task-1" })} error="Could not move the task.">
        <RecipeButton>Next step</RecipeButton>
      </TaskRow>,
    );

    const button = screen.getByRole("button", { name: "Next step" });
    expect(button.getAttribute("data-variant")).toBe("outline");
    expect(button.getAttribute("data-size")).toBe("sm");
    const alert = screen.getByRole("alert");
    expect(alert.textContent).toBe("Could not move the task.");
    expect(alert.className).toContain("text-destructive");
  });

  it("does not forward className or style to host elements", () => {
    const { resource } = makeResource({
      kind: "ready",
      value: { items: [openTask({ id: "task-1" })], total: 1 },
    });
    const extra = { className: "extra-class", style: { color: "red" } };
    const { container } = render(
      <TasksFrame resource={resource} onOpenTask={vi.fn()} onStart={vi.fn()} {...extra}>
        {({ tasks, steps, openTask }) => (
          <TaskList {...extra}>
            <Columns {...extra}>
              {steps.map((step) => (
                <Column key={step.name} title={step.name} {...extra}>
                  <TaskRow task={tasks[0]!} onOpen={openTask} {...extra} />
                </Column>
              ))}
            </Columns>
          </TaskList>
        )}
      </TasksFrame>,
    );
    expect(container.querySelector(".extra-class")).toBeNull();
    expect(container.querySelector('[style*="color"]')).toBeNull();
  });

  it("is exposed as host.ui components", () => {
    const host = buildHostApi("kandev-plugin-demo", createAppStore());
    expect(host.ui.TasksFrame).toBe(TasksFrame);
    expect(host.ui.TaskList).toBe(TaskList);
    expect(host.ui.TaskRow).toBe(TaskRow);
    expect(host.ui.Columns).toBe(Columns);
    expect(host.ui.Column).toBe(Column);
  });
});

describe("touch task action sizing", () => {
  it("keeps task actions at 44px on touch with the shared 32px control face", () => {
    setViewport({ isMobile: false, isFinePointer: false });
    render(
      <TaskRow task={row({ id: "task-1" })}>
        <RecipeButton>Next step</RecipeButton>
      </TaskRow>,
    );
    const nextStep = screen.getByRole("button", { name: "Next step" });
    expect(nextStep.className).toContain("min-h-11");
    expect(nextStep.className).toContain("control-face");

    cleanup();
    setViewport({ isMobile: false, isFinePointer: true });
    render(
      <TaskRow task={row({ id: "task-1" })}>
        <RecipeButton>Next step</RecipeButton>
      </TaskRow>,
    );
    const desktopNextStep = screen.getByRole("button", { name: "Next step" });
    expect(desktopNextStep.className).not.toContain("min-h-11");
    expect(desktopNextStep.className).not.toContain("control-face");
  });
});
