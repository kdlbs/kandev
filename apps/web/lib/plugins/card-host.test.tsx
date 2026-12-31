import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createAppStore } from "@/lib/state/store";
import { buildCardV1, type CardHostContext } from "./card-host";
import type { WorkflowMovePreviewResponse } from "@/lib/api/domains/kanban-api";

const WORKSPACE_ID = "workspace-1";
const WORKFLOW_ID = "workflow-a";
const TASK_ID = "task-1";
const SAVED_KEY = "notes";
const INITIAL_VALUE = "initial";
const NEW_TYPED_VALUE = "new typed value";

const mocks = vi.hoisted(() => ({
  createTask: vi.fn(),
  fetchTask: vi.fn(),
  listWorkflows: vi.fn(),
  listWorkflowSteps: vi.fn(),
  moveTask: vi.fn(),
  previewWorkflowMove: vi.fn(),
}));

vi.mock("@/lib/api/domains/kanban-api", () => ({
  createTask: mocks.createTask,
  fetchTask: mocks.fetchTask,
  listWorkflows: mocks.listWorkflows,
  moveTask: mocks.moveTask,
  previewWorkflowMove: mocks.previewWorkflowMove,
}));

vi.mock("@/lib/api/domains/workflow-api", () => ({
  listWorkflowSteps: mocks.listWorkflowSteps,
}));

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((accept, fail) => {
    resolve = accept;
    reject = fail;
  });
  return { promise, resolve, reject };
}

function makeContext(overrides: Partial<CardHostContext> = {}) {
  let token = JSON.stringify([true, false]);
  const listeners = new Set<() => void>();
  const writeSaved = vi.fn<(...args: [string, unknown]) => Promise<void>>().mockResolvedValue();
  const context: CardHostContext = {
    workspaceId: WORKSPACE_ID,
    cardId: "card-1",
    data: "tasks tasks.write",
    trial: false,
    isLive: () => true,
    canReadTasks: () => true,
    canWriteTasks: () => true,
    getSavedSnapshot: () => token,
    subscribeSaved: (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    writeSaved,
    ...overrides,
  };
  return {
    context,
    writeSaved,
    publishSaved(value: unknown) {
      token = JSON.stringify([true, true, value]);
      for (const listener of [...listeners]) listener();
    },
  };
}

const preview = (overrides: Partial<WorkflowMovePreviewResponse> = {}) =>
  ({
    task_id: TASK_ID,
    workflow_step_id: "step-2",
    evaluated_at: "2026-12-31T00:00:00Z",
    outcome: "reuse_current",
    model: {
      before: { known: true },
      after: { known: true },
    },
    context_reset: false,
    context_reset_state: "unchanged",
    source_disposition: "keep",
    dispatch: "no_prompt",
    ...overrides,
  }) satisfies WorkflowMovePreviewResponse;

const priorActivation = Object.getOwnPropertyDescriptor(navigator, "userActivation");

function setUserActivation(isActive: boolean) {
  Object.defineProperty(navigator, "userActivation", {
    configurable: true,
    value: { isActive },
  });
}

beforeEach(() => {
  mocks.createTask.mockReset().mockResolvedValue({});
  mocks.fetchTask.mockReset();
  mocks.listWorkflows.mockReset().mockResolvedValue({ workflows: [] });
  mocks.listWorkflowSteps.mockReset().mockResolvedValue({ steps: [] });
  mocks.moveTask.mockReset().mockResolvedValue({});
  mocks.previewWorkflowMove.mockReset().mockResolvedValue(preview());
  setUserActivation(true);
});

afterEach(() => {
  cleanup();
  if (priorActivation) {
    Object.defineProperty(navigator, "userActivation", priorActivation);
  } else {
    Reflect.deleteProperty(navigator, "userActivation");
  }
});

describe("card saved state", () => {
  it("keeps newer typed values when a delayed refresh publishes old data", async () => {
    const pendingWrite = deferred<void>();
    const saved = makeContext({ writeSaved: vi.fn(() => pendingWrite.promise) });
    saved.publishSaved("stored value");
    const card = buildCardV1(saved.context, createAppStore(), vi.fn());
    const { result } = renderHook(() => card.useSaved(SAVED_KEY, INITIAL_VALUE));

    act(() => result.current[1](NEW_TYPED_VALUE));
    act(() => saved.publishSaved("old refreshed value"));
    expect(result.current[0]).toBe(NEW_TYPED_VALUE);
    expect(result.current[2].saving).toBe(true);

    saved.publishSaved(NEW_TYPED_VALUE);
    pendingWrite.resolve();
    await waitFor(() => expect(result.current[2].saving).toBe(false));
    expect(result.current[0]).toBe(NEW_TYPED_VALUE);
    expect(result.current[2].error).toBe("");
  });

  it("keeps the edited value and exposes an error after a rejected save", async () => {
    const saved = makeContext({
      writeSaved: vi.fn().mockRejectedValue(new Error("offline")),
    });
    const card = buildCardV1(saved.context, createAppStore(), vi.fn());
    const { result } = renderHook(() => card.useSaved(SAVED_KEY, INITIAL_VALUE));

    act(() => result.current[1]("still on screen"));
    await waitFor(() => expect(result.current[2].error).not.toBe(""));

    expect(result.current[0]).toBe("still on screen");
    expect(result.current[2].saving).toBe(false);
  });

  it("shows later remote values and skips writes during a trial", async () => {
    const saved = makeContext({ trial: true });
    const card = buildCardV1(saved.context, createAppStore(), vi.fn());
    const { result } = renderHook(() => card.useSaved(SAVED_KEY, INITIAL_VALUE));

    await waitFor(() => expect(result.current[2].loading).toBe(false));
    act(() => result.current[1]("preview only"));
    expect(result.current[0]).toBe("preview only");
    expect(saved.writeSaved).not.toHaveBeenCalled();

    saved.publishSaved("other tab");
    await waitFor(() => expect(result.current[0]).toBe("other tab"));
  });
});

describe("card task actions", () => {
  it("does not run without user activation, a live card, or write access", async () => {
    const store = createAppStore();
    const noGesture = makeContext();
    const cardWithoutGesture = buildCardV1(noGesture.context, store, vi.fn());
    const first = renderHook(() => cardWithoutGesture.useCreateTask());
    setUserActivation(false);
    await act(async () => expect(await first.result.current.run({ title: "Task" })).toBe(false));
    expect(mocks.createTask).not.toHaveBeenCalled();
    first.unmount();

    setUserActivation(true);
    const noPermission = makeContext({ canWriteTasks: () => false });
    const cardWithoutPermission = buildCardV1(noPermission.context, store, vi.fn());
    const second = renderHook(() => cardWithoutPermission.useCreateTask());
    await act(async () => expect(await second.result.current.run({ title: "Task" })).toBe(false));
    expect(mocks.createTask).not.toHaveBeenCalled();
    second.unmount();

    const trial = makeContext({ trial: true });
    const trialCard = buildCardV1(trial.context, store, vi.fn());
    const third = renderHook(() => trialCard.useCreateTask());
    await act(async () => expect(await third.result.current.run({ title: "Task" })).toBe(false));
    expect(mocks.createTask).not.toHaveBeenCalled();
  });

  it("creates in the named workflow and start step, then refreshes open tasks", async () => {
    mocks.listWorkflows.mockResolvedValue({
      workflows: [
        { id: WORKFLOW_ID, name: "Team" },
        { id: "workflow-b", name: "Personal" },
      ],
    });
    mocks.listWorkflowSteps.mockImplementation(async (id: string) => ({
      steps:
        id === WORKFLOW_ID
          ? [
              { id: "a-2", name: "Review", position: 2 },
              { id: "a-1", name: "Todo", position: 1, is_start_step: true },
            ]
          : [{ id: "b-1", name: "Todo", position: 1 }],
    }));
    const store = {
      getState: () => ({ workflows: { activeId: "workflow-b" } }),
    } as unknown as ReturnType<typeof createAppStore>;
    const refreshOpenTasks = vi.fn().mockResolvedValue(undefined);
    const card = buildCardV1(makeContext().context, store, refreshOpenTasks);
    const { result } = renderHook(() => card.useCreateTask());

    await act(async () => {
      expect(
        await result.current.run({
          title: "Fix login",
          prompt: "Check the form",
          workflow: "Team",
        }),
      ).toBe(true);
    });

    expect(mocks.createTask).toHaveBeenCalledWith({
      workspace_id: WORKSPACE_ID,
      workflow_id: WORKFLOW_ID,
      workflow_step_id: "a-1",
      title: "Fix login",
      description: "Check the form",
      start_agent: false,
    });
    expect(refreshOpenTasks).toHaveBeenCalledTimes(1);
    expect(result.current.done).toBe(true);
  });

  it("returns an open-task error instead of bypassing a workflow move prompt", async () => {
    mocks.fetchTask.mockResolvedValue({ id: TASK_ID, workflow_id: WORKFLOW_ID });
    mocks.listWorkflowSteps.mockResolvedValue({
      steps: [{ id: "step-2", name: "Review", position: 2 }],
    });
    mocks.previewWorkflowMove.mockResolvedValue(preview({ dispatch: "prompt" }));
    const card = buildCardV1(makeContext().context, createAppStore(), vi.fn());
    const { result } = renderHook(() => card.useMoveTask());

    await act(async () =>
      expect(await result.current.run({ taskId: TASK_ID, step: "Review" })).toBe(false),
    );

    expect(mocks.previewWorkflowMove).toHaveBeenCalledWith(TASK_ID, {
      workflow_id: WORKFLOW_ID,
      workflow_step_id: "step-2",
    });
    expect(mocks.moveTask).not.toHaveBeenCalled();
    expect(result.current.error).toBe("Open the task to move it.");
  });
});
