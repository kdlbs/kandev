import { afterEach, describe, expect, it, vi } from "vitest";
import type { StoreApi } from "zustand";
import type { ConnectionStatus } from "@/lib/types/connection";
import type { TaskSession, TaskSessionState } from "@/lib/types/http";
import { createAppStore, type AppState } from "@/lib/state/store";
import { buildPluginDataApi, clearPluginDataResources } from "./host-data";

const PLUGIN_ID = "kandev-plugin-open-tasks";
const WORKSPACE_A = "workspace-a";
const WORKSPACE_B = "workspace-b";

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
  revision?: number;
  connection?: ConnectionStatus;
  sessions?: TaskSession[];
};

function makeStore(options: StoreOptions = {}) {
  const store = createAppStore();
  const workspaceId = options.workspaceId === undefined ? WORKSPACE_A : options.workspaceId;
  const sessions: Record<string, TaskSession> = {};
  for (const session of options.sessions ?? []) sessions[session.id] = session;
  store.setState((state) => ({
    ...state,
    workspaces: { ...state.workspaces, activeId: workspaceId },
    taskSessions: { ...state.taskSessions, items: sessions },
    sidebarArchivedTasks: {
      ...(state.sidebarArchivedTasks ?? {
        itemsByWorkspaceId: {},
        loadedByWorkspaceId: {},
        loadingByWorkspaceId: {},
        errorByWorkspaceId: {},
      }),
      revisionByWorkspaceId: options.revision ? { [workspaceId ?? ""]: options.revision } : {},
    },
    connection: { ...state.connection, status: options.connection ?? "connected" },
  }));
  return store;
}

function bumpRevision(store: StoreApi<AppState>, workspaceId: string) {
  store.setState((state) => {
    const revisions = state.sidebarArchivedTasks?.revisionByWorkspaceId ?? {};
    return {
      ...state,
      sidebarArchivedTasks: {
        ...(state.sidebarArchivedTasks ?? {
          itemsByWorkspaceId: {},
          loadedByWorkspaceId: {},
          loadingByWorkspaceId: {},
          errorByWorkspaceId: {},
        }),
        revisionByWorkspaceId: {
          ...revisions,
          [workspaceId]: (revisions[workspaceId] ?? 0) + 1,
        },
      },
    };
  });
}

function setSessionItem(store: StoreApi<AppState>, session: TaskSession) {
  store.setState((state) => ({
    ...state,
    taskSessions: {
      ...state.taskSessions,
      items: { ...state.taskSessions.items, [session.id]: session },
    },
  }));
}

function openTasksApi(options: StoreOptions = {}) {
  const fetch = stubFetch();
  const store = makeStore(options);
  const data = buildPluginDataApi(PLUGIN_ID, store);
  if (!data.openTasks) throw new Error("openTasks is missing");
  return { ...fetch, store, data, resource: data.openTasks() };
}

function openTask(id: string, overrides: Record<string, unknown> = {}) {
  return {
    id,
    title: `Task ${id}`,
    workflowId: "workflow-1",
    stepId: "step-1",
    version: "2026-12-01T00:00:00Z",
    state: "IN_PROGRESS",
    stepName: "In progress",
    stepOrder: 0,
    activity: "",
    ...overrides,
  };
}

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  clearPluginDataResources(PLUGIN_ID);
});

describe("open tasks resource", () => {
  it("reads the open task view with the default limit and shares one resource", async () => {
    const { calls, data, resource } = openTasksApi();
    expect(data.openTasks?.()).toBe(resource);
    const stop = resource.subscribe(vi.fn());

    expect(calls).toHaveLength(1);
    const url = calls[0]!.url;
    expect(url.pathname).toBe(`/api/plugins/${PLUGIN_ID}/data/v1/tasks`);
    expect(url.searchParams.get("workspace_id")).toBe(WORKSPACE_A);
    expect(url.searchParams.get("view")).toBe("open");
    expect(url.searchParams.get("limit")).toBe("50");
    expect(url.searchParams.has("cursor")).toBe(false);
    expect(url.searchParams.has("workflow_id")).toBe(false);
    expect(calls[0]!.init?.cache).toBe("no-store");

    const page = { items: [openTask("task-1")], total: 3 };
    calls[0]!.respond({ value: page });
    await flush();
    expect(resource.getSnapshot()).toEqual({ kind: "ready", value: page });
    stop();
  });

  it("keeps the workflow steps included in the open tasks reply", async () => {
    const { calls, resource } = openTasksApi();
    const stop = resource.subscribe(vi.fn());
    const steps = [
      { name: "Backlog", order: 0 },
      { name: "Review", order: 2 },
    ];
    const page = { items: [openTask("task-1")], total: 1, steps };
    calls[0]!.respond({ value: page });
    await flush();
    expect(resource.getSnapshot()).toEqual({ kind: "ready", value: page });
    stop();
  });

  it("returns an empty ready value without a request when no workspace is active", () => {
    const { fetchMock, resource } = openTasksApi({ workspaceId: null });
    const stop = resource.subscribe(vi.fn());

    expect(fetchMock).not.toHaveBeenCalled();
    expect(resource.getSnapshot()).toEqual({ kind: "ready", value: { items: [], total: 0 } });
    stop();
  });

  it("maps a denied reply to denied and unavailable to unavailable", async () => {
    const { calls, resource } = openTasksApi();
    const stop = resource.subscribe(vi.fn());
    calls[0]!.respond({ code: "denied" }, 403);
    await flush();
    expect(resource.getSnapshot()).toEqual({ kind: "error", code: "denied" });

    const retry = resource.refetch();
    calls[1]!.respond({ code: "unavailable" }, 503);
    await retry;
    await flush();
    expect(resource.getSnapshot()).toEqual({ kind: "error", code: "unavailable" });
    stop();
  });
});

describe("open tasks updates", () => {
  it("rereads when the workspace task revision is bumped", async () => {
    const { calls, fetchMock, store, resource } = openTasksApi();
    const stop = resource.subscribe(vi.fn());
    calls[0]!.respond({ value: { items: [], total: 0 } });
    await flush();

    bumpRevision(store, WORKSPACE_A);
    expect(fetchMock).toHaveBeenCalledTimes(2);
    calls[1]!.respond({ value: { items: [openTask("task-2")], total: 1 } });
    await flush();
    expect(resource.getSnapshot()).toEqual({
      kind: "ready",
      value: { items: [openTask("task-2")], total: 1 },
    });
    expect(calls[1]!.url.searchParams.get("limit")).toBe("50");

    bumpRevision(store, WORKSPACE_B);
    expect(fetchMock).toHaveBeenCalledTimes(2);
    stop();
  });

  it("rereads when task sessions change", async () => {
    const { calls, fetchMock, store, resource } = openTasksApi({
      sessions: [taskSession("session-1", "task-1", "RUNNING")],
    });
    const stop = resource.subscribe(vi.fn());
    calls[0]!.respond({ value: { items: [], total: 0 } });
    await flush();

    setSessionItem(store, taskSession("session-1", "task-1", "WAITING_FOR_INPUT"));
    expect(fetchMock).toHaveBeenCalledTimes(2);
    calls[1]!.respond({
      value: { items: [openTask("task-1", { activity: "waiting" })], total: 1 },
    });
    await flush();
    expect(resource.getSnapshot().kind).toBe("ready");

    setSessionItem(store, taskSession("session-2", "task-2", "RUNNING"));
    expect(fetchMock).toHaveBeenCalledTimes(3);
    calls[2]!.respond({ value: { items: [], total: 0 } });
    await flush();
    stop();
  });

  it("ignores session metadata changes that cannot change task activity", async () => {
    const { calls, fetchMock, store, resource } = openTasksApi({
      sessions: [taskSession("session-1", "task-1", "RUNNING")],
    });
    const stop = resource.subscribe(vi.fn());
    calls[0]!.respond({ value: { items: [], total: 0 } });
    await flush();

    setSessionItem(
      store,
      taskSession("session-1", "task-1", "RUNNING", {
        updated_at: "2026-12-02T00:00:00Z",
        name: "Renamed agent",
        agent_profile_id: "profile-2" as TaskSession["agent_profile_id"],
      }),
    );
    expect(fetchMock).toHaveBeenCalledTimes(1);

    setSessionItem(store, taskSession("session-1", "task-1", "WAITING_FOR_INPUT"));
    expect(fetchMock).toHaveBeenCalledTimes(2);
    calls[1]!.respond({ value: { items: [], total: 0 } });
    await flush();
    stop();
  });
});

describe("open tasks paging and lifecycle", () => {
  it("keeps the ready snapshot while loading more and raises the limit to 200", async () => {
    const { calls, fetchMock, resource } = openTasksApi();
    const stop = resource.subscribe(vi.fn());
    const first = { items: [openTask("task-1")], total: 260 };
    calls[0]!.respond({ value: first });
    await flush();
    expect(resource.getSnapshot()).toEqual({ kind: "ready", value: first });

    const loadingMore = resource.loadMore();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(calls[1]!.url.searchParams.get("limit")).toBe("100");
    expect(calls[1]!.url.searchParams.get("view")).toBe("open");
    expect(resource.getSnapshot()).toEqual({ kind: "ready", value: first });
    const second = { items: [openTask("task-1"), openTask("task-2")], total: 260 };
    calls[1]!.respond({ value: second });
    await loadingMore;
    expect(resource.getSnapshot()).toEqual({ kind: "ready", value: second });

    const third = resource.loadMore();
    expect(calls[2]!.url.searchParams.get("limit")).toBe("150");
    calls[2]!.respond({ value: { items: [openTask("task-1")], total: 260 } });
    await third;

    const fourth = resource.loadMore();
    expect(calls[3]!.url.searchParams.get("limit")).toBe("200");
    calls[3]!.respond({ value: { items: [openTask("task-1")], total: 260 } });
    await fourth;

    await resource.loadMore();
    expect(fetchMock).toHaveBeenCalledTimes(4);
    stop();
  });

  it("resets the limit to 50 when the active workspace changes", async () => {
    const { calls, store, resource } = openTasksApi();
    const stop = resource.subscribe(vi.fn());
    calls[0]!.respond({ value: { items: [], total: 0 } });
    await flush();
    const more = resource.loadMore();
    expect(calls[1]!.url.searchParams.get("limit")).toBe("100");
    calls[1]!.respond({ value: { items: [], total: 0 } });
    await more;

    store.setState((state) => ({
      ...state,
      workspaces: { ...state.workspaces, activeId: WORKSPACE_B },
    }));
    expect(resource.getSnapshot()).toEqual({ kind: "loading" });
    expect(calls[2]!.url.searchParams.get("workspace_id")).toBe(WORKSPACE_B);
    expect(calls[2]!.url.searchParams.get("limit")).toBe("50");
    calls[2]!.respond({ value: { items: [openTask("task-b")], total: 1 } });
    await flush();
    expect(resource.getSnapshot()).toEqual({
      kind: "ready",
      value: { items: [openTask("task-b")], total: 1 },
    });

    store.setState((state) => ({
      ...state,
      workspaces: { ...state.workspaces, activeId: null },
    }));
    expect(resource.getSnapshot()).toEqual({ kind: "ready", value: { items: [], total: 0 } });
    stop();
  });

  it("reports offline and clears data when the connection drops", async () => {
    const { calls, store, resource } = openTasksApi();
    const stop = resource.subscribe(vi.fn());
    calls[0]!.respond({ value: { items: [openTask("task-1")], total: 1 } });
    await flush();

    store.setState((state) => ({
      ...state,
      connection: { ...state.connection, status: "disconnected" },
    }));
    expect(resource.getSnapshot()).toEqual({ kind: "error", code: "offline" });

    store.setState((state) => ({
      ...state,
      connection: { ...state.connection, status: "connected" },
    }));
    expect(calls).toHaveLength(2);
    calls[1]!.respond({ value: { items: [], total: 0 } });
    await flush();
    expect(resource.getSnapshot()).toEqual({ kind: "ready", value: { items: [], total: 0 } });
    stop();
  });

  it("stops reading after the plugin unloads", async () => {
    const { calls, resource } = openTasksApi();
    const stop = resource.subscribe(vi.fn());
    expect(calls[0]!.init?.signal?.aborted).toBe(false);

    clearPluginDataResources(PLUGIN_ID);
    expect(calls[0]!.init?.signal?.aborted).toBe(true);
    expect(resource.getSnapshot()).toEqual({ kind: "loading" });
    await resource.loadMore();
    expect(calls).toHaveLength(1);
    stop();
  });
});
