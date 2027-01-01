import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createAppStore } from "@/lib/state/store";
import { buildCardV1, type CardHostContext } from "./card-host";

const WORKSPACE_ID = "workspace-1";
const WORKFLOW_ID = "workflow-a";
const TASK_ID = "task-1";
const SAVED_KEY = "notes";
const STORED_VALUE = "stored value";
const INITIAL_VALUE = "initial";
const NEW_TYPED_VALUE = "new typed value";

const mocks = vi.hoisted(() => ({
  createTask: vi.fn(),
  fetchTask: vi.fn(),
  listWorkflows: vi.fn(),
  listWorkflowSteps: vi.fn(),
  moveTask: vi.fn(),
}));

vi.mock("@/lib/api/domains/kanban-api", () => ({
  createTask: mocks.createTask,
  fetchTask: mocks.fetchTask,
  listWorkflows: mocks.listWorkflows,
  moveTask: mocks.moveTask,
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
  const keyedTokens = new Map<string, string>();
  const listeners = new Set<() => void>();
  const writeSaved = vi
    .fn<CardHostContext["writeSaved"]>()
    .mockImplementation(async (_key, value, options) => ({
      value,
      revision: (options?.revision ?? 0) + 1,
    }));
  const flushSaved = vi
    .fn<(...args: [string, { interrupt?: boolean }?]) => Promise<void>>()
    .mockResolvedValue();
  const context: CardHostContext = {
    workspaceId: WORKSPACE_ID,
    cardId: "card-1",
    data: "tasks tasks.write",
    isLive: () => true,
    canReadTasks: () => true,
    canWriteTasks: () => true,
    canSendToChat: () => false,
    sendToChat: vi.fn().mockRejectedValue(new Error("unused")),
    getSavedSnapshot: (key) => keyedTokens.get(key) ?? token,
    subscribeSaved: (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    writeSaved,
    flushSaved,
    ...overrides,
  };
  return {
    context,
    writeSaved,
    flushSaved,
    publishLoading(key?: string) {
      const next = JSON.stringify([false, false, null, 0]);
      if (key) keyedTokens.set(key, next);
      else token = next;
      for (const listener of listeners) listener();
    },
    publishSaved(
      value: unknown,
      key?: string,
      revision = 1,
      scope: { selection: number; changed: number; digest: string } = {
        selection: 0,
        changed: 0,
        digest: "",
      },
    ) {
      const next = JSON.stringify([
        true,
        true,
        value,
        revision,
        scope.selection,
        scope.changed,
        scope.digest,
      ]);
      if (key) keyedTokens.set(key, next);
      else token = next;
      for (const listener of listeners) listener();
    },
  };
}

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
    const pendingWrite = deferred<{ value: unknown; revision: number }>();
    const saved = makeContext({ writeSaved: vi.fn(() => pendingWrite.promise) });
    saved.publishSaved(STORED_VALUE);
    const card = buildCardV1(saved.context, createAppStore(), vi.fn());
    const { result } = renderHook(() => card.useSaved(SAVED_KEY, INITIAL_VALUE));

    act(() => result.current[1](NEW_TYPED_VALUE));
    act(() => saved.publishSaved("old refreshed value"));
    expect(result.current[0]).toBe(NEW_TYPED_VALUE);
    expect(result.current[2].saving).toBe(true);

    saved.publishSaved(NEW_TYPED_VALUE);
    pendingWrite.resolve({ value: NEW_TYPED_VALUE, revision: 2 });
    await waitFor(() => expect(result.current[2].saving).toBe(false));
    expect(result.current[0]).toBe(NEW_TYPED_VALUE);
    expect(result.current[2].error).toBe("");
  });

  it("keeps a newer chat value when an older browser success arrives late", async () => {
    const pendingWrite = deferred<{ value: unknown; revision: number }>();
    const saved = makeContext({ writeSaved: vi.fn(() => pendingWrite.promise) });
    saved.publishSaved(STORED_VALUE, undefined, 1);
    const card = buildCardV1(saved.context, createAppStore(), vi.fn());
    const { result } = renderHook(() => card.useSaved(SAVED_KEY, INITIAL_VALUE));

    act(() => result.current[1]("browser value"));
    saved.publishSaved("newer chat value", undefined, 3);
    pendingWrite.resolve({ value: "older browser value", revision: 2 });

    await waitFor(() => expect(result.current[2].saving).toBe(false));
    expect(result.current[0]).toBe("newer chat value");
    expect(result.current[2].error).toBe("");
  });

  it("drops a pending local value when the same key belongs to a new card version", async () => {
    const pendingWrite = deferred<{ value: unknown; revision: number }>();
    const writeSaved = vi.fn(() => pendingWrite.promise);
    const saved = makeContext({ writeSaved });
    saved.publishSaved("old live value", undefined, 1, {
      selection: 3,
      changed: 8,
      digest: "old-version",
    });
    const card = buildCardV1(saved.context, createAppStore(), vi.fn());
    const { result } = renderHook(() => card.useSaved(SAVED_KEY, INITIAL_VALUE));

    act(() => result.current[1]("typed for the old version"));
    act(() =>
      saved.publishSaved("new live value", undefined, 2, {
        selection: 4,
        changed: 9,
        digest: "new-version",
      }),
    );
    expect(result.current[0]).toBe("new live value");
    expect(result.current[2].saving).toBe(false);

    pendingWrite.resolve({ value: "late old save", revision: 2 });
    await act(async () => Promise.resolve());
    expect(result.current[0]).toBe("new live value");
    expect(result.current[2].error).toBe("");
    expect(writeSaved).toHaveBeenCalledWith(
      SAVED_KEY,
      "typed for the old version",
      expect.objectContaining({
        scope: { selection: 3, changed: 8, digest: "old-version" },
      }),
    );
  });

  it("flushes pending saves on page hide and card unmount", () => {
    const saved = makeContext();
    const card = buildCardV1(saved.context, createAppStore(), vi.fn());
    const hook = renderHook(() => card.useSaved(SAVED_KEY, INITIAL_VALUE));
    const visibility = vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");

    act(() => hook.result.current[1](NEW_TYPED_VALUE));
    act(() => document.dispatchEvent(new Event("visibilitychange")));
    expect(saved.flushSaved).toHaveBeenCalledTimes(1);
    expect(saved.flushSaved).toHaveBeenCalledWith(SAVED_KEY, { interrupt: true });

    act(() => window.dispatchEvent(new Event("pagehide")));
    expect(saved.flushSaved).toHaveBeenCalledTimes(2);

    hook.unmount();
    visibility.mockRestore();
    expect(saved.flushSaved).toHaveBeenCalledTimes(3);
  });
});

describe("card saved initial values", () => {
  it("does not loop when object and array initial values are recreated on render", () => {
    const card = buildCardV1(
      makeContext().context,
      createAppStore(),
      vi.fn().mockResolvedValue(undefined),
    );
    let objectRenders = 0;
    const objectValue = renderHook(() => {
      objectRenders += 1;
      if (objectRenders > 5) throw new Error("object initial value caused repeated renders");
      return card.useSaved("object", { items: [] });
    });

    objectValue.rerender();
    expect(objectValue.result.current[0]).toEqual({ items: [] });
    objectValue.unmount();

    let arrayRenders = 0;
    const arrayValue = renderHook(() => {
      arrayRenders += 1;
      if (arrayRenders > 5) throw new Error("array initial value caused repeated renders");
      return card.useSaved("array", ["first"]);
    });
    arrayValue.rerender();
    expect(arrayValue.result.current[0]).toEqual(["first"]);
  });

  it("does not loop when a stored object is parsed while the initial object is recreated", () => {
    const saved = makeContext();
    saved.publishSaved({ items: ["from storage"] });
    const card = buildCardV1(saved.context, createAppStore(), vi.fn());
    let renders = 0;
    const objectValue = renderHook(() => {
      renders += 1;
      if (renders > 5) throw new Error("stored object caused repeated renders");
      return card.useSaved("object", { items: [] });
    });

    objectValue.rerender();
    expect(objectValue.result.current[0]).toEqual({ items: ["from storage"] });
  });

  it("does not write values assembled before the first saved snapshot loads", async () => {
    const saved = makeContext();
    saved.publishLoading();
    const card = buildCardV1(saved.context, createAppStore(), vi.fn());
    const { result } = renderHook(() => card.useSaved(SAVED_KEY, INITIAL_VALUE));

    act(() => result.current[1]("value based on the initial value"));
    expect(result.current[0]).toBe(INITIAL_VALUE);
    expect(saved.writeSaved).not.toHaveBeenCalled();

    saved.publishSaved(STORED_VALUE);
    await waitFor(() => expect(result.current[0]).toBe(STORED_VALUE));
  });
});

describe("card saved writes", () => {
  it("replays an update from the starting value when the saved value was removed", () => {
    const writeSaved = vi.fn<CardHostContext["writeSaved"]>(() => new Promise(() => {}));
    const saved = makeContext({ writeSaved });
    const card = buildCardV1(saved.context, createAppStore(), vi.fn());
    const initial: string[] = [];
    const { result } = renderHook(() => card.useSaved("items", initial));
    act(() => result.current[1]((items) => [...items, "milk"]));
    expect(writeSaved.mock.calls[0]?.[2]?.update?.(null)).toEqual(["milk"]);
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

  it("shows later remote values and skips writes until the card version is live", async () => {
    const saved = makeContext({ isLive: () => false });
    const card = buildCardV1(saved.context, createAppStore(), vi.fn());
    const { result } = renderHook(() => card.useSaved(SAVED_KEY, INITIAL_VALUE));

    await waitFor(() => expect(result.current[2].loading).toBe(false));
    act(() => result.current[1]("preview only"));
    expect(result.current[0]).toBe("preview only");
    expect(saved.writeSaved).not.toHaveBeenCalled();

    saved.publishSaved("other tab");
    await waitFor(() => expect(result.current[0]).toBe("other tab"));
  });

  it("keeps values, pending failures, and writes scoped to the current key", async () => {
    const pendingA = deferred<{ value: unknown; revision: number }>();
    const writeSaved = vi.fn((key: string, value: unknown, options?: { revision?: number }) =>
      key === "note.a"
        ? pendingA.promise
        : Promise.resolve({ value, revision: (options?.revision ?? 0) + 1 }),
    );
    const saved = makeContext({ writeSaved });
    saved.publishSaved("stored B", "note.b");
    const card = buildCardV1(saved.context, createAppStore(), vi.fn());
    let key = "note.a";
    const hook = renderHook(() => card.useSaved(key, `initial ${key}`));

    act(() => hook.result.current[1]("text A"));
    expect(hook.result.current[0]).toBe("text A");
    expect(writeSaved).toHaveBeenCalledWith(
      "note.a",
      "text A",
      expect.objectContaining({ revision: 0 }),
    );

    key = "note.b";
    hook.rerender();
    expect(hook.result.current[0]).toBe("stored B");
    act(() => hook.result.current[1]("text B"));
    await waitFor(() => expect(hook.result.current[2].saving).toBe(false));
    expect(hook.result.current[0]).toBe("text B");

    await act(async () => pendingA.reject(new Error("offline")));
    expect(hook.result.current[0]).toBe("text B");
    expect(hook.result.current[2].error).toBe("");

    key = "note.a";
    hook.rerender();
    expect(hook.result.current[0]).toBe("text A");
    expect(hook.result.current[2].error).toBe("Could not save. Your change is still on this card.");
    expect(writeSaved.mock.calls.map(([savedKey, value]) => [savedKey, value])).toEqual([
      ["note.a", "text A"],
      ["note.b", "text B"],
    ]);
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

    const notLive = makeContext({ isLive: () => false });
    const thirdCard = buildCardV1(notLive.context, store, vi.fn());
    const third = renderHook(() => thirdCard.useCreateTask());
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
});

describe("card task moves", () => {
  it("moves to a named step and refreshes open tasks", async () => {
    mocks.fetchTask.mockResolvedValue({ id: TASK_ID, workflow_id: WORKFLOW_ID });
    mocks.listWorkflowSteps.mockResolvedValue({
      steps: [
        { id: "step-1", name: "In Progress", position: 1 },
        { id: "step-2", name: "Review", position: 2 },
      ],
    });
    const refreshOpenTasks = vi.fn().mockResolvedValue(undefined);
    const card = buildCardV1(makeContext().context, createAppStore(), refreshOpenTasks);
    const { result } = renderHook(() => card.useMoveTask());

    await act(async () => {
      expect(await result.current.run({ taskId: TASK_ID, step: "Review" })).toBe(true);
    });

    expect(mocks.moveTask).toHaveBeenCalledWith(TASK_ID, {
      workflow_id: WORKFLOW_ID,
      workflow_step_id: "step-2",
    });
    expect(refreshOpenTasks).toHaveBeenCalledTimes(1);
    expect(result.current.done).toBe(true);
  });

  it("allows different tasks to move concurrently and ignores a duplicate move for one task", async () => {
    const firstMove = deferred<void>();
    const secondMove = deferred<void>();
    mocks.fetchTask.mockImplementation(async (id: string) => ({ id, workflow_id: WORKFLOW_ID }));
    mocks.listWorkflowSteps.mockResolvedValue({
      steps: [{ id: "step-2", name: "Review", position: 2 }],
    });
    mocks.moveTask.mockImplementation((id: string) =>
      id === TASK_ID ? firstMove.promise : secondMove.promise,
    );
    const card = buildCardV1(
      makeContext().context,
      createAppStore(),
      vi.fn().mockResolvedValue(undefined),
    );
    const { result } = renderHook(() => card.useMoveTask());

    let firstResult!: Promise<boolean>;
    act(() => {
      firstResult = result.current.run({ taskId: TASK_ID, step: "Review" });
    });
    await waitFor(() => expect(mocks.moveTask).toHaveBeenCalledTimes(1));

    let duplicateResult!: Promise<boolean>;
    act(() => {
      duplicateResult = result.current.run({ taskId: TASK_ID, step: "Review" });
    });
    await expect(duplicateResult).resolves.toBe(false);

    let secondResult!: Promise<boolean>;
    act(() => {
      secondResult = result.current.run({ taskId: "task-2", step: "Review" });
    });
    await waitFor(() => expect(mocks.moveTask).toHaveBeenCalledTimes(2));
    firstMove.resolve();
    secondMove.resolve();
    await expect(Promise.all([firstResult, secondResult])).resolves.toEqual([true, true]);
  });

  it("moves directly into a step that starts its agent, like a board drag", async () => {
    mocks.fetchTask.mockResolvedValue({ id: TASK_ID, workflow_id: WORKFLOW_ID });
    mocks.listWorkflowSteps.mockResolvedValue({
      steps: [
        {
          id: "step-2",
          name: "Start agent",
          position: 2,
          events: { on_enter: [{ type: "auto_start_agent" }] },
        },
      ],
    });
    const refreshOpenTasks = vi.fn().mockResolvedValue(undefined);
    const card = buildCardV1(makeContext().context, createAppStore(), refreshOpenTasks);
    const { result } = renderHook(() => card.useMoveTask());

    await act(async () => {
      expect(await result.current.run({ taskId: TASK_ID, step: "Start agent" })).toBe(true);
    });

    expect(mocks.moveTask).toHaveBeenCalledWith(TASK_ID, {
      workflow_id: WORKFLOW_ID,
      workflow_step_id: "step-2",
    });
    expect(refreshOpenTasks).toHaveBeenCalledTimes(1);
  });

  it("shows the card-specific refusal and asks the person to open the task", async () => {
    mocks.fetchTask.mockResolvedValue({ id: TASK_ID, workflow_id: WORKFLOW_ID });
    mocks.listWorkflowSteps.mockResolvedValue({
      steps: [{ id: "step-2", name: "Review", position: 2 }],
    });
    mocks.moveTask.mockRejectedValue(new Error("The server refused this move."));
    const card = buildCardV1(makeContext().context, createAppStore(), vi.fn());
    const { result } = renderHook(() => card.useMoveTask());

    await act(async () =>
      expect(await result.current.run({ taskId: TASK_ID, step: "Review" })).toBe(false),
    );

    expect(mocks.moveTask).toHaveBeenCalledWith(TASK_ID, {
      workflow_id: WORKFLOW_ID,
      workflow_step_id: "step-2",
    });
    expect(result.current.error).toBe("Could not move the task. Open it to change its step.");
  });
});
