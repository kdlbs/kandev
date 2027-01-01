import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const cardRenderCounts = vi.hoisted(() => new Map<string, number>());
const droppableState = vi.hoisted(() => ({ isOverId: null as string | null }));
const virtualizerState = vi.hoisted(() => ({
  measurementsCache: [] as Array<{ index: number; key: string; size: number }>,
  elementsCache: new Map<string, HTMLDivElement>(),
  measureElement: vi.fn((node: HTMLDivElement | null) => {
    if (!node) return;
    if (node.dataset.taskId === "task-a") {
      virtualizerState.measurementsCache[0]!.size = 180;
    }
  }),
}));

vi.mock("@tanstack/react-virtual", () => ({
  useVirtualizer: ({
    count,
    getItemKey,
  }: {
    count: number;
    getItemKey: (index: number) => string;
  }) => ({
    getTotalSize: () => count * 100,
    getVirtualItems: () =>
      Array.from({ length: count }, (_, index) => ({
        index,
        key: getItemKey(index),
        size: 100,
        start: index * 100,
      })),
    measurementsCache: virtualizerState.measurementsCache,
    elementsCache: virtualizerState.elementsCache,
    measureElement: virtualizerState.measureElement,
    resizeItem: vi.fn(),
    measure: vi.fn(),
  }),
}));

vi.mock("@dnd-kit/core", () => ({
  useDroppable: ({ id }: { id: string }) => ({
    setNodeRef: () => {},
    isOver: id === droppableState.isOverId,
  }),
}));

vi.mock("../kanban-card", () => ({
  KanbanCard: ({ task }: { task: { id: string } }) => {
    cardRenderCounts.set(task.id, (cardRenderCounts.get(task.id) ?? 0) + 1);
    return <div data-testid={`card-${task.id}`} />;
  },
  resolveTaskRepositoryChips: () => [],
}));

import type { Task } from "../kanban-card";
import type { WorkflowStep } from "../kanban-column";
import type { Repository } from "@/lib/types/http";
import {
  computeInsertionEdge,
  computeKeyboardInsertionEdge,
  DroppableTaskRow,
  findTaskIndex,
  getCompactTaskPrefixHeight,
  VirtualizedColumnTaskList,
  type KeyboardReorderDraft,
} from "./virtualized-column-task-list";

const STEP: WorkflowStep = { id: "step-1", title: "Todo", color: "bg-blue-500" };
const STEPS = [STEP];
const TASK_A: Task = {
  id: "task-a",
  title: "Task A",
  workflowStepId: STEP.id,
  position: 0,
};
const TASK_B: Task = {
  id: "task-b",
  title: "Task B",
  workflowStepId: STEP.id,
  position: 1,
};
const HANDLERS = {
  onPreviewTask: vi.fn(),
  onOpenTask: vi.fn(),
  onEditTask: vi.fn(),
  onDeleteTask: vi.fn(),
};
const EXTERNAL_LINK_AVAILABILITY = { jira: false, linear: false, sentry: false };
const REPOSITORIES: Repository[] = [];

function TaskList({
  tasks,
  deletingTaskId,
  archivingTaskId,
  onContentHeightChange,
}: {
  tasks: Task[];
  deletingTaskId?: string;
  archivingTaskId?: string;
  onContentHeightChange?: (height: number, element: HTMLDivElement) => void;
}) {
  return (
    <VirtualizedColumnTaskList
      onContentHeightChange={onContentHeightChange}
      orderedTasks={tasks}
      queuedStartIndex={tasks.length}
      queuedCount={0}
      step={STEP}
      steps={STEPS}
      presentation="desktop"
      workspaceId="workspace-1"
      repositories={REPOSITORIES}
      externalLinkAvailability={{ ...EXTERNAL_LINK_AVAILABILITY }}
      deletingTaskId={deletingTaskId}
      archivingTaskId={archivingTaskId}
      {...HANDLERS}
    />
  );
}

beforeEach(() => {
  cardRenderCounts.clear();
  virtualizerState.measurementsCache = [];
  virtualizerState.elementsCache.clear();
  virtualizerState.measureElement.mockClear();
  droppableState.isOverId = null;
});
afterEach(cleanup);

describe("VirtualizedColumnTaskList card render isolation", () => {
  it("reports only the first six logical rows for compact lane sizing", () => {
    const report = vi.fn();
    const tasks = Array.from({ length: 8 }, (_, index) => ({
      ...TASK_A,
      id: `task-${index}`,
      title: `Task ${index}`,
      position: index,
    }));

    render(<TaskList tasks={tasks} onContentHeightChange={report} />);

    expect(report).toHaveBeenLastCalledWith(600, expect.any(HTMLDivElement));
  });

  it("invalidates an offscreen prefix row and remeasures it when it returns", () => {
    virtualizerState.measurementsCache = [
      { index: 0, key: TASK_A.id, size: 300 },
      { index: 1, key: TASK_B.id, size: 100 },
    ];
    const report = vi.fn();
    const view = render(<TaskList tasks={[TASK_A, TASK_B]} onContentHeightChange={report} />);

    expect(report).toHaveBeenLastCalledWith(400, expect.any(HTMLDivElement));

    view.rerender(
      <TaskList
        tasks={[{ ...TASK_A, title: "Updated prefix task" }, TASK_B]}
        onContentHeightChange={report}
      />,
    );

    expect(report).toHaveBeenLastCalledWith(192, expect.any(HTMLDivElement));

    const returnedRow = document.createElement("div");
    returnedRow.dataset.taskId = TASK_A.id;
    virtualizerState.elementsCache.set(TASK_A.id, returnedRow);
    view.rerender(
      <TaskList
        tasks={[{ ...TASK_A, title: "Updated prefix task" }, TASK_B]}
        onContentHeightChange={report}
      />,
    );

    expect(report).toHaveBeenLastCalledWith(276, expect.any(HTMLDivElement));
  });

  it("does not rerender an unchanged card after a sibling task updates", () => {
    const view = render(<TaskList tasks={[TASK_A, TASK_B]} />);

    view.rerender(<TaskList tasks={[{ ...TASK_A, title: "Updated Task A" }, TASK_B]} />);

    expect({
      affectedCard: cardRenderCounts.get(TASK_A.id),
      unaffectedCard: cardRenderCounts.get(TASK_B.id),
    }).toEqual({ affectedCard: 2, unaffectedCard: 1 });
  });

  it.each(["deletingTaskId", "archivingTaskId"] as const)(
    "does not rerender sibling cards when %s targets another card",
    (busyProp) => {
      const view = render(<TaskList tasks={[TASK_A, TASK_B]} />);

      view.rerender(
        <TaskList
          tasks={[TASK_A, TASK_B]}
          deletingTaskId={busyProp === "deletingTaskId" ? TASK_A.id : undefined}
          archivingTaskId={busyProp === "archivingTaskId" ? TASK_A.id : undefined}
        />,
      );

      expect({
        affectedCard: cardRenderCounts.get(TASK_A.id),
        unaffectedCard: cardRenderCounts.get(TASK_B.id),
      }).toEqual({ affectedCard: 2, unaffectedCard: 1 });
    },
  );
});

function fakeTask(id: string): Task {
  return { id, workflowStepId: "step-1", title: id, position: 0 } as Task;
}

describe("computeInsertionEdge", () => {
  const queuedStartIndex = 2; // "a","b" admitted; "c","d" queued

  it("returns null when nothing is being dragged", () => {
    expect(computeInsertionEdge(queuedStartIndex, null, 1)).toBeNull();
  });

  it("returns null for the dragged card's own row", () => {
    expect(computeInsertionEdge(queuedStartIndex, 1, 1)).toBeNull();
  });

  it("returns 'bottom' when the hovered row is later than the dragged row in the same band", () => {
    expect(computeInsertionEdge(queuedStartIndex, 0, 1)).toBe("bottom");
  });

  it("returns 'top' when the hovered row is earlier than the dragged row in the same band", () => {
    expect(computeInsertionEdge(queuedStartIndex, 1, 0)).toBe("top");
  });

  it("returns null across a band boundary (AC.11 cross-band reject shows no indicator)", () => {
    expect(computeInsertionEdge(queuedStartIndex, 0, 3)).toBeNull();
  });
});

describe("findTaskIndex", () => {
  const orderedTasks = [fakeTask("a"), fakeTask("b"), fakeTask("c")];

  it("returns the task's index", () => {
    expect(findTaskIndex(orderedTasks, "b")).toBe(1);
  });

  it("returns null for a missing or absent id", () => {
    expect(findTaskIndex(orderedTasks, "missing")).toBeNull();
    expect(findTaskIndex(orderedTasks, null)).toBeNull();
    expect(findTaskIndex(orderedTasks, undefined)).toBeNull();
  });
});

describe("getCompactTaskPrefixHeight", () => {
  it("uses measured rows when available and estimates the rest of the six-row prefix", () => {
    const taskIds = ["a", "b", "c", "d", "e", "f", "g"];
    const estimateSize = (index: number) => 10 + index;

    expect(
      getCompactTaskPrefixHeight(
        taskIds,
        [
          { index: 0, key: "a", size: 111 },
          { index: 3, key: "d", size: 222 },
          { index: 6, key: "g", size: 900 },
        ],
        estimateSize,
      ),
    ).toBe(385);
  });

  it("keeps the queued divider estimate in its logical row and excludes later tasks", () => {
    const taskIds = ["a", "b", "c", "queued", "e", "f", "g"];
    const estimateSize = (index: number) => (index === 3 ? 136 : 96);

    expect(getCompactTaskPrefixHeight(taskIds, [], estimateSize)).toBe(616);
  });

  it("ignores sparse virtualizer measurement holes", () => {
    const measurements = [] as Array<{ index: number; key: string; size: number }>;
    measurements[0] = { index: 0, key: "a", size: 111 };
    measurements[2] = { index: 2, key: "c", size: 333 };

    expect(getCompactTaskPrefixHeight(["a", "b", "c"], measurements, () => 96)).toBe(540);
  });
});

describe("computeKeyboardInsertionEdge", () => {
  function draft(overrides: Partial<KeyboardReorderDraft> = {}): KeyboardReorderDraft {
    return {
      taskId: "a",
      stepId: "step-1",
      band: "admitted",
      order: ["a", "b", "c", "d"],
      ...overrides,
    };
  }

  it("returns null when there is no draft", () => {
    expect(computeKeyboardInsertionEdge(null, "step-1", "b")).toBeNull();
  });

  it("returns null when the draft belongs to a different step", () => {
    expect(computeKeyboardInsertionEdge(draft(), "step-2", "b")).toBeNull();
  });

  it("returns null for a row not present in the draft's band order", () => {
    expect(computeKeyboardInsertionEdge(draft(), "step-1", "queued-task")).toBeNull();
  });

  it("returns null for the dragged card's own row", () => {
    expect(computeKeyboardInsertionEdge(draft(), "step-1", "a")).toBeNull();
  });

  it("returns 'bottom' on the row immediately before the draft's position", () => {
    expect(
      computeKeyboardInsertionEdge(draft({ order: ["b", "a", "c", "d"] }), "step-1", "b"),
    ).toBe("bottom");
  });

  it("returns 'top' on the row immediately after the draft's position", () => {
    expect(
      computeKeyboardInsertionEdge(draft({ order: ["b", "a", "c", "d"] }), "step-1", "c"),
    ).toBe("top");
  });

  it("tracks the draft's neighbors by identity after multiple moves, not by original DOM index", () => {
    const moved = draft({ order: ["b", "c", "a", "d"] });
    expect(computeKeyboardInsertionEdge(moved, "step-1", "b")).toBeNull();
    expect(computeKeyboardInsertionEdge(moved, "step-1", "c")).toBe("bottom");
    expect(computeKeyboardInsertionEdge(moved, "step-1", "d")).toBe("top");
  });
});

const INDICATOR_BOTTOM_TESTID = "kanban-insertion-indicator-bottom";
const INDICATOR_TOP_TESTID = "kanban-insertion-indicator-top";

describe("DroppableTaskRow (AC.7 insertion-point indicator)", () => {
  afterEach(() => {
    cleanup();
    droppableState.isOverId = null;
  });

  it("renders the bottom-edge indicator while the row is a pointer drag's drop target", () => {
    droppableState.isOverId = "row-b";
    render(
      <DroppableTaskRow
        taskId="row-b"
        index={0}
        top={0}
        measureElement={() => {}}
        insertionEdge="bottom"
        forceShowIndicator={false}
      >
        <div>card</div>
      </DroppableTaskRow>,
    );

    const indicator = screen.getByTestId(INDICATOR_BOTTOM_TESTID);
    expect(indicator.className).toContain("border-b-2");
    expect(indicator.className).toContain("border-primary");
    expect(indicator.className).not.toContain("border-t-2");
  });

  it("renders the top-edge indicator while the row is a pointer drag's drop target", () => {
    droppableState.isOverId = "row-b";
    render(
      <DroppableTaskRow
        taskId="row-b"
        index={0}
        top={0}
        measureElement={() => {}}
        insertionEdge="top"
        forceShowIndicator={false}
      >
        <div>card</div>
      </DroppableTaskRow>,
    );

    const indicator = screen.getByTestId(INDICATOR_TOP_TESTID);
    expect(indicator.className).toContain("border-t-2");
    expect(indicator.className).toContain("border-primary");
    expect(indicator.className).not.toContain("border-b-2");
  });

  it("renders the indicator for a keyboard reorder's adjacent row even though isOver is false", () => {
    droppableState.isOverId = null;
    render(
      <DroppableTaskRow
        taskId="row-b"
        index={0}
        top={0}
        measureElement={() => {}}
        insertionEdge="bottom"
        forceShowIndicator={true}
      >
        <div>card</div>
      </DroppableTaskRow>,
    );

    expect(screen.getByTestId(INDICATOR_BOTTOM_TESTID)).toBeTruthy();
  });

  it("renders no indicator when the row is not a drop target and no keyboard draft targets it", () => {
    droppableState.isOverId = null;
    render(
      <DroppableTaskRow
        taskId="row-b"
        index={0}
        top={0}
        measureElement={() => {}}
        insertionEdge="bottom"
        forceShowIndicator={false}
      >
        <div>card</div>
      </DroppableTaskRow>,
    );

    expect(screen.queryByTestId(INDICATOR_BOTTOM_TESTID)).toBeNull();
    expect(screen.queryByTestId(INDICATOR_TOP_TESTID)).toBeNull();
  });

  it("renders no indicator when isOver is true but insertionEdge is null (AC.11 cross-band reject)", () => {
    droppableState.isOverId = "row-b";
    render(
      <DroppableTaskRow
        taskId="row-b"
        index={0}
        top={0}
        measureElement={() => {}}
        insertionEdge={null}
        forceShowIndicator={false}
      >
        <div>card</div>
      </DroppableTaskRow>,
    );

    expect(screen.queryByTestId(INDICATOR_BOTTOM_TESTID)).toBeNull();
    expect(screen.queryByTestId(INDICATOR_TOP_TESTID)).toBeNull();
  });
});
