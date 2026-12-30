import { afterEach, describe, expect, it, vi } from "vitest";
import type { StoreApi } from "zustand";
import type { ConnectionStatus } from "@/lib/types/connection";
import type { TaskSession, TaskSessionState } from "@/lib/types/http";
import type { KanbanState } from "@/lib/state/slices/kanban/types";
import { createAppStore, type AppState } from "@/lib/state/store";
import { buildPluginDataApi, clearPluginDataResources } from "./host-data";

const { softNavigateMock } = vi.hoisted(() => ({ softNavigateMock: vi.fn() }));

vi.mock("@/lib/routing/client-router", () => ({ softNavigate: softNavigateMock }));

const PLUGIN_ID = "kandev-plugin-summary";
const WORKSPACE_A = "workspace-a";
const WORKSPACE_B = "workspace-b";
const WORKFLOW_1 = "workflow-1";
const WORKFLOW_2 = "workflow-2";

const flush = () => new Promise<void>((resolve) => setTimeout(resolve, 0));

type PendingFetch = {
  url: URL;
  init: RequestInit | undefined;
  respond: (body: unknown, status?: number) => void;
  fail: (error: unknown) => void;
};

function stubFetch() {
  const calls: PendingFetch[] = [];
  const fetchMock = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
    let resolve!: (response: Response) => void;
    let reject!: (error: unknown) => void;
    const promise = new Promise<Response>((res, rej) => {
      resolve = res;
      reject = rej;
    });
    calls.push({
      url: new URL(String(input)),
      init,
      respond: (body, status = 200) =>
        resolve(
          new Response(JSON.stringify(body), {
            status,
            headers: { "Content-Type": "application/json" },
          }),
        ),
      fail: (error) => reject(error),
    });
    return promise;
  });
  vi.stubGlobal("fetch", fetchMock);
  return { fetchMock, calls };
}

type KanbanTask = KanbanState["tasks"][number];

function kanbanTask(id: string, workflowId: string, overrides: Partial<KanbanTask> = {}) {
  return {
    id,
    workflowId,
    workflowStepId: "step-1",
    title: `Task ${id}`,
    position: 0,
    updatedAt: "2026-12-01T00:00:00Z",
    ...overrides,
  } as KanbanTask;
}

function taskSession(
  id: string,
  taskId: string,
  state: TaskSessionState = "RUNNING",
  overrides: Partial<TaskSession> = {},
) {
  return {
    id,
    task_id: taskId,
    state,
    updated_at: "2026-12-01T00:00:00Z",
    ...overrides,
  } as TaskSession;
}

type StoreOptions = {
  workspaceId?: string | null;
  kanbanWorkflowId?: string | null;
  kanbanTasks?: KanbanTask[];
  snapshots?: Record<string, KanbanTask[]>;
  sessionsByTask?: Record<string, TaskSession[]>;
  connection?: ConnectionStatus;
};

function makeStore(options: StoreOptions = {}) {
  const store = createAppStore();
  const snapshots: AppState["kanbanMulti"]["snapshots"] = {};
  for (const [workflowId, tasks] of Object.entries(options.snapshots ?? {})) {
    snapshots[workflowId] = {
      workflowId,
      workflowName: workflowId,
      steps: [],
      tasks,
    } as AppState["kanbanMulti"]["snapshots"][string];
  }
  store.setState((state) => ({
    ...state,
    workspaces: {
      ...state.workspaces,
      activeId: options.workspaceId === undefined ? WORKSPACE_A : options.workspaceId,
    },
    kanban: {
      ...state.kanban,
      workflowId: options.kanbanWorkflowId === undefined ? WORKFLOW_1 : options.kanbanWorkflowId,
      tasks: options.kanbanTasks ?? [],
    },
    kanbanMulti: { ...state.kanbanMulti, snapshots },
    taskSessionsByTask: {
      ...state.taskSessionsByTask,
      itemsByTaskId: options.sessionsByTask ?? {},
    },
    connection: { ...state.connection, status: options.connection ?? "connected" },
  }));
  return store;
}

function setKanbanTasks(store: StoreApi<AppState>, tasks: KanbanTask[]) {
  store.setState((state) => ({ ...state, kanban: { ...state.kanban, tasks } }));
}

function setKanbanSnapshot(store: StoreApi<AppState>, workflowId: string, tasks: KanbanTask[]) {
  store.setState((state) => ({
    ...state,
    kanbanMulti: {
      ...state.kanbanMulti,
      snapshots: {
        ...state.kanbanMulti.snapshots,
        [workflowId]: {
          ...(state.kanbanMulti.snapshots[workflowId] ?? {
            workflowId,
            workflowName: workflowId,
            steps: [],
          }),
          tasks,
        },
      },
    },
  }));
}

function setTaskSessionsByTask(store: StoreApi<AppState>, taskId: string, sessions: TaskSession[]) {
  store.setState((state) => ({
    ...state,
    taskSessionsByTask: {
      ...state.taskSessionsByTask,
      itemsByTaskId: { ...state.taskSessionsByTask.itemsByTaskId, [taskId]: sessions },
    },
  }));
}

function setTaskSessionItem(store: StoreApi<AppState>, session: TaskSession) {
  store.setState((state) => ({
    ...state,
    taskSessions: {
      ...state.taskSessions,
      items: { ...state.taskSessions.items, [session.id]: session },
    },
  }));
}

function summaryApi(options: StoreOptions = {}) {
  const fetch = stubFetch();
  const store = makeStore(options);
  const data = buildPluginDataApi(PLUGIN_ID, store);
  return { ...fetch, store, data };
}

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  softNavigateMock.mockReset();
});

describe("task summaries", () => {
  it("pages tasks with an opaque cursor and shares resources by args", async () => {
    const { calls, data } = summaryApi();
    const first = data.tasks(WORKFLOW_1);
    expect(data.tasks(WORKFLOW_1)).toBe(first);
    expect(data.tasks(WORKFLOW_1, "cursor-1")).not.toBe(first);
    const stop = first.subscribe(vi.fn());

    expect(calls[0]?.url.pathname).toBe(`/api/plugins/${PLUGIN_ID}/data/v1/tasks`);
    expect(calls[0]?.url.searchParams.get("workspace_id")).toBe(WORKSPACE_A);
    expect(calls[0]?.url.searchParams.get("workflow_id")).toBe(WORKFLOW_1);
    expect(calls[0]?.url.searchParams.has("cursor")).toBe(false);
    expect(calls[0]?.init?.cache).toBe("no-store");

    const page = {
      items: [
        {
          id: "task-1",
          title: "First",
          workflowId: WORKFLOW_1,
          stepId: "step-1",
          version: "2026-12-01T00:00:00Z",
        },
      ],
      next: "cursor-1",
    };
    calls[0]?.respond({ value: page });
    await flush();
    expect(first.getSnapshot()).toEqual({ kind: "ready", value: page });
    stop();

    const second = data.tasks(WORKFLOW_1, "cursor-1");
    const stopSecond = second.subscribe(vi.fn());
    const secondCall = calls[1];
    expect(secondCall?.url.searchParams.get("cursor")).toBe("cursor-1");
    const nextPage = { items: [] };
    secondCall?.respond({ value: nextPage });
    await flush();
    expect(second.getSnapshot()).toEqual({ kind: "ready", value: nextPage });
    stopSecond();
  });

  it("returns an empty page without a request when no workspace is active", () => {
    const { fetchMock, data } = summaryApi({ workspaceId: null });
    const resource = data.tasks(WORKFLOW_1);
    const stop = resource.subscribe(vi.fn());

    expect(fetchMock).not.toHaveBeenCalled();
    expect(resource.getSnapshot()).toEqual({ kind: "ready", value: { items: [] } });
    stop();
  });
});

describe("task summary updates", () => {
  it("rereads when kanban or kanbanMulti tasks for the workflow change", async () => {
    const { calls, fetchMock, store, data } = summaryApi({
      kanbanTasks: [kanbanTask("task-1", WORKFLOW_1)],
    });
    const resource = data.tasks(WORKFLOW_1);
    const stop = resource.subscribe(vi.fn());
    calls[0]?.respond({ value: { items: [], next: "cursor-1" } });
    await flush();

    setKanbanTasks(store, [
      kanbanTask("task-1", WORKFLOW_1),
      kanbanTask("task-2", WORKFLOW_1, { position: 1 }),
    ]);
    expect(fetchMock).toHaveBeenCalledTimes(2);
    calls[1]?.respond({ value: { items: [], next: "cursor-1" } });
    await flush();

    setKanbanSnapshot(store, WORKFLOW_1, [kanbanTask("task-3", WORKFLOW_1)]);
    expect(fetchMock).toHaveBeenCalledTimes(3);
    calls[2]?.respond({ value: { items: [], next: "cursor-1" } });
    await flush();

    setKanbanSnapshot(store, WORKFLOW_2, [kanbanTask("task-4", WORKFLOW_2)]);
    expect(fetchMock).toHaveBeenCalledTimes(3);
    stop();
  });

  it("surfaces invalidCursor so the caller restarts at page one", async () => {
    const { calls, data } = summaryApi();
    const stale = data.tasks(WORKFLOW_1, "old-cursor");
    const stop = stale.subscribe(vi.fn());
    calls[0]?.respond({ code: "invalidCursor" }, 400);
    await flush();
    expect(stale.getSnapshot()).toEqual({ kind: "error", code: "invalidCursor" });
    stop();

    const restarted = data.tasks(WORKFLOW_1);
    const stopRestart = restarted.subscribe(vi.fn());
    expect(calls[1]?.url.searchParams.has("cursor")).toBe(false);
    calls[1]?.respond({ value: { items: [] } });
    await flush();
    expect(restarted.getSnapshot()).toEqual({ kind: "ready", value: { items: [] } });
    stopRestart();
  });

  it("drops a late task page after a workspace switch", async () => {
    const { calls, fetchMock, store, data } = summaryApi();
    const resource = data.tasks(WORKFLOW_1);
    const stop = resource.subscribe(vi.fn());
    store.setState((state) => ({
      ...state,
      workspaces: { ...state.workspaces, activeId: WORKSPACE_B },
    }));
    expect(resource.getSnapshot()).toEqual({ kind: "loading" });
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(calls[1]?.url.searchParams.get("workspace_id")).toBe(WORKSPACE_B);
    expect(calls[0]?.init?.signal?.aborted).toBe(true);

    calls[0]?.respond({ value: { items: [], next: "from-a" } });
    await flush();
    expect(resource.getSnapshot()).toEqual({ kind: "loading" });
    calls[1]?.respond({ value: { items: [], next: "from-b" } });
    await flush();
    expect(resource.getSnapshot()).toEqual({
      kind: "ready",
      value: { items: [], next: "from-b" },
    });
    stop();
  });
});

describe("session summaries", () => {
  it("pages sessions with an opaque cursor and shares resources by args", async () => {
    const { calls, data } = summaryApi();
    const first = data.sessions("task-1");
    expect(data.sessions("task-1")).toBe(first);
    expect(data.sessions("task-1", "cursor-1")).not.toBe(first);
    const stop = first.subscribe(vi.fn());

    expect(calls[0]?.url.pathname).toBe(`/api/plugins/${PLUGIN_ID}/data/v1/sessions`);
    expect(calls[0]?.url.searchParams.get("workspace_id")).toBe(WORKSPACE_A);
    expect(calls[0]?.url.searchParams.get("task_id")).toBe("task-1");
    expect(calls[0]?.url.searchParams.has("cursor")).toBe(false);
    expect(calls[0]?.init?.cache).toBe("no-store");

    const page = {
      items: [{ id: "session-1", taskId: "task-1", agentLabel: "Claude", state: "IDLE" }],
      next: "cursor-2",
    };
    calls[0]?.respond({ value: page });
    await flush();
    expect(first.getSnapshot()).toEqual({ kind: "ready", value: page });
    stop();

    const second = data.sessions("task-1", "cursor-2");
    const stopSecond = second.subscribe(vi.fn());
    expect(calls[1]?.url.searchParams.get("cursor")).toBe("cursor-2");
    calls[1]?.respond({ value: { items: [] } });
    await flush();
    expect(second.getSnapshot()).toEqual({ kind: "ready", value: { items: [] } });
    stopSecond();
  });

  it("returns an empty page without a request when no workspace is active", () => {
    const { fetchMock, data } = summaryApi({ workspaceId: null });
    const resource = data.sessions("task-1");
    const stop = resource.subscribe(vi.fn());

    expect(fetchMock).not.toHaveBeenCalled();
    expect(resource.getSnapshot()).toEqual({ kind: "ready", value: { items: [] } });
    stop();
  });

  it("rereads when task sessions for the task change", async () => {
    const { calls, fetchMock, store, data } = summaryApi();
    const resource = data.sessions("task-1");
    const stop = resource.subscribe(vi.fn());
    calls[0]?.respond({ value: { items: [] } });
    await flush();

    setTaskSessionItem(store, taskSession("session-1", "task-1", "RUNNING"));
    expect(fetchMock).toHaveBeenCalledTimes(2);
    calls[1]?.respond({ value: { items: [] } });
    await flush();

    setTaskSessionItem(store, taskSession("session-1", "task-1", "WAITING_FOR_INPUT"));
    expect(fetchMock).toHaveBeenCalledTimes(3);
    calls[2]?.respond({ value: { items: [] } });
    await flush();

    setTaskSessionsByTask(store, "task-1", [taskSession("session-1", "task-1", "IDLE")]);
    expect(fetchMock).toHaveBeenCalledTimes(4);
    calls[3]?.respond({ value: { items: [] } });
    await flush();

    setTaskSessionItem(store, taskSession("session-2", "task-2", "RUNNING"));
    expect(fetchMock).toHaveBeenCalledTimes(4);
    stop();
  });

  it("reports denied when the server refuses the session page", async () => {
    const { calls, data } = summaryApi();
    const resource = data.sessions("task-1");
    const stop = resource.subscribe(vi.fn());
    calls[0]?.respond({ code: "denied" }, 403);
    await flush();
    expect(resource.getSnapshot()).toEqual({ kind: "error", code: "denied" });
    stop();
  });
});

describe("navigation", () => {
  it("opens a task and session after open-target allows it", async () => {
    const { calls, data } = summaryApi();
    const opening = data.openTask("task-1", "session-1");
    expect(calls[0]?.url.pathname).toBe(`/api/plugins/${PLUGIN_ID}/data/v1/open-target`);
    expect(calls[0]?.url.searchParams.get("workspace_id")).toBe(WORKSPACE_A);
    expect(calls[0]?.url.searchParams.get("task_id")).toBe("task-1");
    expect(calls[0]?.url.searchParams.get("session_id")).toBe("session-1");
    expect(calls[0]?.init?.cache).toBe("no-store");

    calls[0]?.respond({ value: "ok" });
    await expect(opening).resolves.toBe("ok");
    expect(softNavigateMock).toHaveBeenCalledExactlyOnceWith("/t/task-1?sessionId=session-1");

    const taskOnly = data.openTask("task-2");
    const secondCall = calls[1];
    expect(secondCall?.url.searchParams.get("task_id")).toBe("task-2");
    expect(secondCall?.url.searchParams.has("session_id")).toBe(false);
    secondCall?.respond({ value: "ok" });
    await expect(taskOnly).resolves.toBe("ok");
    expect(softNavigateMock).toHaveBeenLastCalledWith("/t/task-2");
    expect(softNavigateMock).toHaveBeenCalledTimes(2);
  });

  it("does not navigate when the target mismatches", async () => {
    const { calls, data } = summaryApi();
    const opening = data.openTask("task-1", "session-other");
    calls[0]?.respond({ value: "unavailable" });
    await expect(opening).resolves.toBe("unavailable");
    expect(softNavigateMock).toHaveBeenCalledTimes(0);
  });

  it("returns denied without navigating", async () => {
    const { calls, data } = summaryApi();
    const denied = data.openTask("task-1");
    calls[0]?.respond({ code: "denied" }, 403);
    await expect(denied).resolves.toBe("denied");

    const failed = data.openTask("task-1");
    calls[1]?.fail(new TypeError("Failed to fetch"));
    await expect(failed).resolves.toBe("unavailable");
    expect(softNavigateMock).toHaveBeenCalledTimes(0);
  });

  it("does not navigate when the workspace changes before the reply", async () => {
    const { calls, store, data } = summaryApi();
    const opening = data.openTask("task-1", "session-1");
    store.setState((state) => ({
      ...state,
      workspaces: { ...state.workspaces, activeId: WORKSPACE_B },
    }));
    calls[0]?.respond({ value: "ok" });
    await expect(opening).resolves.toBe("unavailable");
    expect(softNavigateMock).toHaveBeenCalledTimes(0);
  });

  it("returns unavailable without a workspace, task or live plugin", async () => {
    const noWorkspace = summaryApi({ workspaceId: null });
    await expect(noWorkspace.data.openTask("task-1")).resolves.toBe("unavailable");
    expect(noWorkspace.fetchMock).not.toHaveBeenCalled();

    const noTask = summaryApi();
    await expect(noTask.data.openTask("")).resolves.toBe("unavailable");
    expect(noTask.fetchMock).not.toHaveBeenCalled();

    const unloaded = summaryApi();
    const opening = unloaded.data.openTask("task-1");
    clearPluginDataResources(PLUGIN_ID);
    unloaded.calls[0]?.respond({ value: "ok" });
    await expect(opening).resolves.toBe("unavailable");
    expect(softNavigateMock).toHaveBeenCalledTimes(0);
  });
});
