import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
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

const TASKS_CHILD_ID = "tasks-child";
const STEP_NAME = "In progress";
const WAITING_ROOM = "Waiting room";
const TASK_ONE_TITLE = "Task task-1";
const UPDATED_AT = "2026-12-01T00:00:00Z";
type Snapshot = PluginDataSnapshot<PluginDataOpenTasks>;

function makeResource(initial: Snapshot) {
  let snapshot = initial;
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
  return {
    resource,
    publish(next: Snapshot) {
      snapshot = next;
      for (const listener of [...listeners]) listener();
    },
    refetch,
    loadMore,
  };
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
    stepName: STEP_NAME,
    stepOrder: 1,
    activityLabel: "",
    updatedAt: UPDATED_AT,
    ...overrides,
  };
}

beforeEach(() => {
  setViewport();
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("TasksFrame states", () => {
  it("shows a skeleton while loading", () => {
    const { resource } = makeResource({ kind: "loading" });
    const child = vi.fn(() => <span data-testid={TASKS_CHILD_ID}>child</span>);
    const { container } = render(
      <TasksFrame resource={resource} onOpenTask={vi.fn()} onStart={vi.fn()}>
        {child}
      </TasksFrame>,
    );

    expect(container.querySelectorAll('[data-slot="skeleton"]').length).toBeGreaterThan(0);
    expect(screen.queryByRole("button", { name: "Open chat" })).toBeNull();
    expect(child).not.toHaveBeenCalled();
  });

  it("shows an empty prompt with an Open chat action", () => {
    const { resource } = makeResource({ kind: "ready", value: { items: [], total: 0 } });
    const onStart = vi.fn();
    render(
      <TasksFrame resource={resource} onOpenTask={vi.fn()} onStart={onStart}>
        {() => <span data-testid={TASKS_CHILD_ID}>child</span>}
      </TasksFrame>,
    );

    expect(screen.getByText("No open tasks")).not.toBeNull();
    expect(screen.queryByTestId(TASKS_CHILD_ID)).toBeNull();
    expect(screen.getByRole("status").textContent).toBe("0 open tasks");
    fireEvent.click(screen.getByRole("button", { name: "Open chat" }));
    expect(onStart).toHaveBeenCalledTimes(1);
  });

  it("shows its own offline title and a Retry action when offline", () => {
    const { resource, refetch } = makeResource({ kind: "error", code: "offline" });
    render(
      <TasksFrame resource={resource} onOpenTask={vi.fn()} onStart={vi.fn()}>
        {() => <span data-testid={TASKS_CHILD_ID}>child</span>}
      </TasksFrame>,
    );

    const alert = screen.getByRole("alert");
    expect(alert.className).not.toContain("text-destructive");
    expect(alert.textContent).toContain("You are offline");
    expect(alert.textContent).not.toContain("Tasks unavailable");
    expect(screen.queryByTestId(TASKS_CHILD_ID)).toBeNull();
    fireEvent.click(within(alert).getByRole("button", { name: "Retry" }));
    expect(refetch).toHaveBeenCalledTimes(1);
  });

  it("shows the denied message and a Retry action when denied", () => {
    const { resource, refetch } = makeResource({ kind: "error", code: "denied" });
    render(
      <TasksFrame resource={resource} onOpenTask={vi.fn()} onStart={vi.fn()}>
        {() => <span data-testid={TASKS_CHILD_ID}>child</span>}
      </TasksFrame>,
    );

    const alert = screen.getByRole("alert");
    expect(alert.className).not.toContain("text-destructive");
    expect(alert.textContent).toContain("This view cannot read your tasks.");
    expect(alert.textContent).toContain("Tasks unavailable");
    fireEvent.click(within(alert).getByRole("button", { name: "Retry" }));
    expect(refetch).toHaveBeenCalledTimes(1);
  });

  it("shows a generic error with Retry for other failures", () => {
    const { resource, refetch } = makeResource({ kind: "error", code: "unavailable" });
    render(
      <TasksFrame resource={resource} onOpenTask={vi.fn()} onStart={vi.fn()}>
        {() => <span data-testid={TASKS_CHILD_ID}>child</span>}
      </TasksFrame>,
    );

    const alert = screen.getByRole("alert");
    expect(alert.className).not.toContain("text-destructive");
    expect(alert.textContent).toContain("Tasks unavailable");
    expect(alert.textContent).toContain("Open tasks could not be loaded.");
    expect(alert.textContent).not.toContain("This view cannot read your tasks.");
    fireEvent.click(within(alert).getByRole("button", { name: "Retry" }));
    expect(refetch).toHaveBeenCalledTimes(1);
  });
});

describe("TasksFrame content", () => {
  it("renders children with localized rows and announces the count politely", () => {
    const { resource, publish } = makeResource({
      kind: "ready",
      value: {
        items: [
          openTask({ id: "task-1", state: "WAITING_FOR_INPUT", activity: "waiting" }),
          openTask({ id: "task-2", state: "SOMETHING_NEW", activity: "background" }),
        ],
        total: 2,
      },
    });
    render(
      <TasksFrame resource={resource} onOpenTask={vi.fn()} onStart={vi.fn()}>
        {({ tasks, steps, openTask }) => (
          <div data-testid={TASKS_CHILD_ID}>
            <span data-testid="summary">
              {tasks.length}:{steps.length}
            </span>
            <TaskList>
              {tasks.map((task) => (
                <TaskRow key={task.id} task={task} onOpen={openTask} />
              ))}
            </TaskList>
          </div>
        )}
      </TasksFrame>,
    );

    expect(screen.getByTestId("summary").textContent).toBe("2:1");
    expect(screen.getByText("Waiting for input")).not.toBeNull();
    expect(screen.getByText("Waiting for you")).not.toBeNull();
    expect(screen.getByText("Unknown")).not.toBeNull();
    expect(screen.getByText("Background work")).not.toBeNull();
    expect(screen.getByText(TASK_ONE_TITLE).closest("button")).not.toBeNull();
    const live = screen.getByRole("status");
    expect(live.getAttribute("aria-live")).toBe("polite");
    expect(live.textContent).toBe("2 open tasks");

    act(() => {
      publish({
        kind: "ready",
        value: { items: [openTask({ id: "task-1", state: "CREATED" })], total: 1 },
      });
    });
    expect(screen.getByTestId("summary").textContent).toBe("1:1");
    expect(screen.getByText("Created")).not.toBeNull();
    expect(screen.getByRole("status").textContent).toBe("1 open task");
  });

  it("maps every task state to a localized label", () => {
    const states: [string, string][] = [
      ["CREATED", "Created"],
      ["SCHEDULING", "Scheduling"],
      ["TODO", "To do"],
      ["IN_PROGRESS", "In progress"],
      ["REVIEW", "In review"],
      ["BLOCKED", "Blocked"],
      ["WAITING_FOR_INPUT", "Waiting for input"],
      ["COMPLETED", "Completed"],
      ["FAILED", "Failed"],
      ["CANCELLED", "Cancelled"],
      ["FUTURE_STATE", "Unknown"],
    ];
    const { resource } = makeResource({
      kind: "ready",
      value: {
        items: states.map(([state], index) =>
          openTask({ id: `task-${index}`, state, title: `Task ${index}` }),
        ),
        total: states.length,
      },
    });
    render(
      <TasksFrame resource={resource} onOpenTask={vi.fn()} onStart={vi.fn()}>
        {({ tasks }) => (
          <TaskList>
            {tasks.map((task) => (
              <TaskRow key={task.id} task={task} />
            ))}
          </TaskList>
        )}
      </TasksFrame>,
    );
    for (const [, label] of states) {
      expect(screen.getAllByText(label).length).toBeGreaterThan(0);
    }
  });
});

describe("TasksFrame paging", () => {
  it("shows Load more and the shown count when more tasks exist", () => {
    const { resource, loadMore } = makeResource({
      kind: "ready",
      value: { items: [openTask({ id: "task-1" }), openTask({ id: "task-2" })], total: 5 },
    });
    render(
      <TasksFrame resource={resource} onOpenTask={vi.fn()} onStart={vi.fn()}>
        {({ tasks }) => (
          <TaskList>
            {tasks.map((task) => (
              <TaskRow key={task.id} task={task} />
            ))}
          </TaskList>
        )}
      </TasksFrame>,
    );

    expect(screen.getByText("Showing 2 of 5 tasks")).not.toBeNull();
    expect(screen.queryByText("Showing the first 200 tasks.")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Load more" }));
    expect(loadMore).toHaveBeenCalledTimes(1);
  });

  it("shows the limit message instead of Load more at 200 tasks", () => {
    const items = Array.from({ length: 200 }, (_, index) => openTask({ id: `task-${index}` }));
    const { resource, loadMore } = makeResource({
      kind: "ready",
      value: { items, total: 250 },
    });
    render(
      <TasksFrame resource={resource} onOpenTask={vi.fn()} onStart={vi.fn()}>
        {({ tasks }) => (
          <TaskList>
            {tasks.map((task) => (
              <TaskRow key={task.id} task={task} />
            ))}
          </TaskList>
        )}
      </TasksFrame>,
    );

    expect(screen.queryByRole("button", { name: "Load more" })).toBeNull();
    expect(screen.getByText("Showing the first 200 tasks.")).not.toBeNull();
    expect(screen.getByText("Showing 200 of 250 tasks")).not.toBeNull();
    expect(loadMore).not.toHaveBeenCalled();
  });

  it("hides the footer when all tasks are shown", () => {
    const { resource } = makeResource({
      kind: "ready",
      value: { items: [openTask({ id: "task-1" })], total: 1 },
    });
    render(
      <TasksFrame resource={resource} onOpenTask={vi.fn()} onStart={vi.fn()}>
        {({ tasks }) => <span data-testid="count">{tasks.length}</span>}
      </TasksFrame>,
    );
    expect(screen.queryByRole("button", { name: "Load more" })).toBeNull();
    expect(screen.queryByText(/Showing/)).toBeNull();
  });
});

describe("TasksFrame grouping", () => {
  it("groups by step name, sorts by order then name, and labels the empty step", () => {
    const { resource } = makeResource({
      kind: "ready",
      value: {
        items: [
          openTask({ id: "task-1", stepName: "Review", stepOrder: 2 }),
          openTask({ id: "task-2", stepName: "", stepOrder: -1 }),
          openTask({ id: "task-3", stepName: "Todo", stepOrder: 0 }),
          openTask({ id: "task-4", stepName: "Review", stepOrder: 1 }),
          openTask({ id: "task-5", stepName: "Blocked", stepOrder: 2 }),
        ],
        total: 5,
      },
    });
    let captured: unknown;
    render(
      <TasksFrame resource={resource} onOpenTask={vi.fn()} onStart={vi.fn()}>
        {({ steps }) => {
          captured = steps;
          return (
            <Columns>
              {steps.map((step) => (
                <Column key={step.name} title={step.name} count={step.tasks.length}>
                  {step.tasks.map((task) => (
                    <TaskRow key={task.id} task={task} onOpen={vi.fn()} />
                  ))}
                </Column>
              ))}
            </Columns>
          );
        }}
      </TasksFrame>,
    );

    expect(captured).toEqual([
      {
        name: "Todo",
        order: 0,
        tasks: [expect.objectContaining({ id: "task-3" })],
      },
      {
        name: "Review",
        order: 1,
        tasks: [
          expect.objectContaining({ id: "task-1" }),
          expect.objectContaining({ id: "task-4" }),
        ],
      },
      {
        name: "Blocked",
        order: 2,
        tasks: [expect.objectContaining({ id: "task-5" })],
      },
      {
        name: "No step",
        order: -1,
        tasks: [expect.objectContaining({ id: "task-2" })],
      },
    ]);
    const headings = screen.getAllByRole("heading", { level: 3 }).map((node) => node.textContent);
    expect(headings).toEqual(["Todo", "Review", "Blocked", "No step"]);
  });
});

describe("TasksFrame open failures", () => {
  it("shows a dismissable alert when opening a task fails", async () => {
    const { resource } = makeResource({
      kind: "ready",
      value: { items: [openTask({ id: "task-1" })], total: 1 },
    });
    const onOpenTask = vi.fn(async () => "denied" as const);
    render(
      <TasksFrame resource={resource} onOpenTask={onOpenTask} onStart={vi.fn()}>
        {({ tasks, openTask }) => <TaskRow task={tasks[0]!} onOpen={openTask} />}
      </TasksFrame>,
    );

    fireEvent.click(screen.getByRole("button", { name: /Task task-1/ }));
    expect(onOpenTask).toHaveBeenCalledWith("task-1");
    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("This task could not be opened.");
    fireEvent.click(within(alert).getByRole("button", { name: "Dismiss" }));
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("shows no alert when opening succeeds", async () => {
    const { resource } = makeResource({
      kind: "ready",
      value: { items: [openTask({ id: "task-1" })], total: 1 },
    });
    const onOpenTask = vi.fn(async () => "ok" as const);
    render(
      <TasksFrame resource={resource} onOpenTask={onOpenTask} onStart={vi.fn()}>
        {({ tasks, openTask }) => <TaskRow task={tasks[0]!} onOpen={openTask} />}
      </TasksFrame>,
    );

    fireEvent.click(screen.getByRole("button", { name: /Task task-1/ }));
    await act(async () => {});
    expect(onOpenTask).toHaveBeenCalledWith("task-1");
    expect(screen.queryByRole("alert")).toBeNull();
  });
});

function classTokens(element: Element): string[] {
  return element.className.split(/\s+/);
}

describe("task layout container queries", () => {
  it("uses container queries instead of the viewport to lay out board columns", () => {
    const renderBoard = () =>
      render(
        <Columns>
          <Column title="Todo" count={1}>
            <TaskRow task={row({ id: "task-1", stepName: "Todo" })} />
          </Column>
          <Column title="Review" count={0} />
        </Columns>,
      );

    setViewport({ isMobile: false });
    const desktop = renderBoard();
    const wrapper = desktop.container.firstElementChild!;
    expect(classTokens(wrapper)).toContain("@container/tasks");
    const region = desktop.getByRole("region", { name: "Task steps" });
    expect(region.getAttribute("tabindex")).toBe("0");
    const regionClasses = classTokens(region);
    expect(regionClasses).toEqual(
      expect.arrayContaining([
        "flex-col",
        "gap-3",
        "@min-[30rem]/tasks:flex-row",
        "@min-[30rem]/tasks:overflow-x-auto",
        "@min-[30rem]/tasks:rounded-md",
      ]),
    );
    expect(regionClasses).not.toContain("overflow-x-auto");
    expect(regionClasses).not.toContain("flex-row");

    const column = desktop.container.querySelectorAll("section")[0]!;
    const columnClasses = classTokens(column);
    expect(columnClasses).toEqual(
      expect.arrayContaining(["@min-[30rem]/tasks:w-56", "@min-[30rem]/tasks:shrink-0"]),
    );
    expect(columnClasses).not.toContain("w-56");
    expect(columnClasses).not.toContain("border");
    expect(columnClasses).not.toContain("bg-muted/30");
    expect(columnClasses).toContain("@min-[30rem]/tasks:bg-muted/30");
    const body = column.querySelector("div:last-child")!;
    expect(classTokens(body)).toEqual(
      expect.arrayContaining(["@min-[30rem]/tasks:max-h-80", "@min-[30rem]/tasks:overflow-y-auto"]),
    );
    expect(classTokens(body)).not.toContain("max-h-80");
    expect(classTokens(body)).not.toContain("overflow-y-auto");
    desktop.unmount();

    setViewport({ isMobile: true });
    const phone = renderBoard();
    const phoneRegion = phone.getByRole("region", { name: "Task steps" });
    expect(phoneRegion.className).toBe(region.className);
    expect(phone.container.querySelectorAll("section")[0]!.className).toBe(column.className);
  });

  it("puts the container query on the tasks frame section", () => {
    const { resource } = makeResource({
      kind: "ready",
      value: { items: [openTask({ id: "task-1" })], total: 1 },
    });
    render(
      <TasksFrame resource={resource} onOpenTask={vi.fn()} onStart={vi.fn()}>
        {({ tasks, openTask }) => <TaskRow task={tasks[0]!} onOpen={openTask} />}
      </TasksFrame>,
    );
    const section = screen.getByRole("region", { name: "Open tasks" });
    expect(classTokens(section)).toContain("@container/tasks");
  });
});

describe("task list and column surfaces", () => {
  it("uses divided rows in a narrow TaskList and keeps borders inside board columns", () => {
    const list = render(
      <TaskList>
        <TaskRow task={row({ id: "task-1" })} />
        <TaskRow task={row({ id: "task-2" })} />
      </TaskList>,
    );
    const listClasses = classTokens(list.container.firstElementChild!);
    expect(listClasses).toEqual(
      expect.arrayContaining([
        "divide-y",
        "divide-border",
        "@min-[30rem]/tasks:gap-1.5",
        "@min-[30rem]/tasks:divide-y-0",
      ]),
    );
    const rowClasses = classTokens(screen.getByText(TASK_ONE_TITLE).closest("div")!);
    expect(rowClasses).not.toContain("border");
    expect(rowClasses).not.toContain("bg-card");
    expect(rowClasses).toEqual(
      expect.arrayContaining(["@min-[30rem]/tasks:border", "@min-[30rem]/tasks:bg-card"]),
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
    expect(boardRow).toEqual(expect.arrayContaining(["border", "border-border", "bg-card"]));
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

  it("applies min-h-11 only on touch layouts", () => {
    setViewport({ isMobile: false, isFinePointer: false });
    const { container } = render(<TaskRow task={row({ id: "task-1" })} onOpen={vi.fn()} />);
    expect(container.querySelector("button")!.className).toContain("min-h-11");

    cleanup();
    setViewport({ isMobile: true });
    const phone = render(<TaskRow task={row({ id: "task-1" })} onOpen={vi.fn()} />);
    expect(phone.container.querySelector("button")!.className).toContain("min-h-11");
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
