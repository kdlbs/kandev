import { afterEach, describe, expect, it, vi } from "vitest";
import type { StoreApi } from "zustand";
import type { PluginDataSnapshot, PluginDataStatus } from "@kdlbs/plugin-sdk";
import type { ConnectionStatus } from "@/lib/types/connection";
import type { TaskSession, TaskSessionState } from "@/lib/types/http";
import type { QuickChatSession, QuickChatState } from "@/lib/state/slices/ui/types";
import { createAppStore, type AppState } from "@/lib/state/store";
import { buildHostApi } from "./host-api";
import { buildPluginDataApi, clearPluginDataResources } from "./host-data";

const PLUGIN_ID = "kandev-plugin-status";
const WORKSPACE_A = "workspace-a";
const WORKSPACE_B = "workspace-b";
const WORKSPACE_C = "workspace-c";
const SESSION_A = "session-a";
const SESSION_A2 = "session-a2";
const SESSION_B = "session-b";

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

function chatSession(sessionId: string, workspaceId: string): QuickChatSession {
  return { kind: "chat", sessionId, workspaceId, taskId: `task-${sessionId}` };
}

type StoreOptions = {
  workspaceId?: string | null;
  sessions?: QuickChatSession[];
  remembered?: Record<string, string>;
  activeSessionId?: string | null;
  revisions?: Record<string, number>;
  connection?: ConnectionStatus;
};

function makeStore(options: StoreOptions = {}) {
  const store = createAppStore();
  const remembered: QuickChatState["rememberedSelectionByWorkspace"] = {};
  for (const [workspaceId, sessionId] of Object.entries(options.remembered ?? {})) {
    remembered[workspaceId] = { chat: sessionId };
  }
  store.setState((state) => ({
    ...state,
    workspaces: {
      ...state.workspaces,
      activeId: options.workspaceId === undefined ? WORKSPACE_A : options.workspaceId,
    },
    quickChat: {
      ...state.quickChat,
      sessions: options.sessions ?? [
        chatSession(SESSION_A, WORKSPACE_A),
        chatSession(SESSION_B, WORKSPACE_B),
      ],
      rememberedSelectionByWorkspace: remembered,
      selectionRevisionByWorkspace: options.revisions ?? {},
      activeSessionId: options.activeSessionId ?? null,
    },
    connection: { ...state.connection, status: options.connection ?? "connected" },
  }));
  return store;
}

function setQuickChat(store: StoreApi<AppState>, patch: Partial<QuickChatState>) {
  store.setState((state) => ({ ...state, quickChat: { ...state.quickChat, ...patch } }));
}

function setTaskSessionState(
  store: StoreApi<AppState>,
  sessionId: string,
  state: TaskSessionState,
) {
  store.setState((current) => ({
    ...current,
    taskSessions: {
      ...current.taskSessions,
      items: {
        ...current.taskSessions.items,
        [sessionId]: {
          ...(current.taskSessions.items[sessionId] ?? {
            id: sessionId,
            task_id: `task-${sessionId}`,
          }),
          state,
        } as TaskSession,
      },
    },
  }));
}

function setConnection(store: StoreApi<AppState>, status: ConnectionStatus) {
  store.setState((current) => ({ ...current, connection: { ...current.connection, status } }));
}

function selectedAgentResource(options: StoreOptions = {}) {
  const fetch = stubFetch();
  const store = makeStore(options);
  const data = buildPluginDataApi(PLUGIN_ID, store);
  return { ...fetch, store, data, resource: data.selectedAgent() };
}

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("selection", () => {
  it("is exposed by buildHostApi and shared across calls", () => {
    stubFetch();
    const store = makeStore();
    const host = buildHostApi(PLUGIN_ID, store);
    expect(host.dataV1?.selectedAgent).toBeTypeOf("function");
    expect(host.dataV1?.openChat).toBeTypeOf("function");
    expect(host.dataV1?.selectedAgent()).toBe(host.dataV1?.selectedAgent());
  });

  it("returns ready(null) without a request when no chat is selected", () => {
    const { fetchMock, resource } = selectedAgentResource({ remembered: {} });
    const listener = vi.fn();
    const stop = resource.subscribe(listener);

    expect(resource.getSnapshot()).toEqual({ kind: "ready", value: null });
    expect(fetchMock).not.toHaveBeenCalled();
    expect(listener).toHaveBeenCalledTimes(1);
    stop();
  });

  it("does not fall back to the first tab", () => {
    const { fetchMock, resource } = selectedAgentResource({ remembered: {} });
    const stop = resource.subscribe(vi.fn());

    expect(fetchMock).not.toHaveBeenCalled();
    expect(resource.getSnapshot()).toEqual({ kind: "ready", value: null });
    stop();
  });

  it("uses the remembered chat when no selection revision is recorded", () => {
    const { calls, store, resource } = selectedAgentResource({
      sessions: [chatSession(SESSION_A, WORKSPACE_A), chatSession(SESSION_A2, WORKSPACE_A)],
      remembered: { [WORKSPACE_A]: SESSION_A },
      activeSessionId: SESSION_A2,
    });
    const stop = resource.subscribe(vi.fn());
    expect(calls[0]?.url.searchParams.get("session_id")).toBe(SESSION_A);

    setQuickChat(store, { selectionRevisionByWorkspace: { [WORKSPACE_A]: 1 } });
    expect(calls).toHaveLength(2);
    expect(calls[1]?.url.searchParams.get("session_id")).toBe(SESSION_A2);
    stop();
  });

  it("ignores a config chat selection and keeps the remembered ordinary chat", () => {
    const { calls, resource } = selectedAgentResource({
      sessions: [
        chatSession(SESSION_A, WORKSPACE_A),
        { kind: "config", sessionId: "config-a", workspaceId: WORKSPACE_A },
      ],
      remembered: { [WORKSPACE_A]: SESSION_A },
      activeSessionId: "config-a",
      revisions: { [WORKSPACE_A]: 3 },
    });
    const stop = resource.subscribe(vi.fn());
    expect(calls[0]?.url.searchParams.get("session_id")).toBe(SESSION_A);
    stop();
  });
});

describe("selection updates", () => {
  it("follows the selected session running to waiting to idle", async () => {
    const { calls, fetchMock, store, resource } = selectedAgentResource({
      remembered: { [WORKSPACE_A]: SESSION_A },
    });
    setTaskSessionState(store, SESSION_A, "RUNNING");
    const snapshots: Array<PluginDataSnapshot<PluginDataStatus | null>> = [];
    const stop = resource.subscribe(() => snapshots.push(resource.getSnapshot()));

    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(calls[0]?.url.pathname).toBe(`/api/plugins/${PLUGIN_ID}/data/v1/selected-agent`);
    expect(calls[0]?.url.searchParams.get("workspace_id")).toBe(WORKSPACE_A);
    expect(calls[0]?.url.searchParams.get("session_id")).toBe(SESSION_A);
    expect(calls[0]?.init?.cache).toBe("no-store");

    calls[0]?.respond({ value: { agentLabel: "Claude", state: "RUNNING" } });
    await flush();
    expect(resource.getSnapshot()).toEqual({
      kind: "ready",
      value: { agentLabel: "Claude", state: "RUNNING" },
    });

    setTaskSessionState(store, SESSION_A, "WAITING_FOR_INPUT");
    expect(fetchMock).toHaveBeenCalledTimes(2);
    calls[1]?.respond({ value: { agentLabel: "Claude", state: "WAITING_FOR_INPUT" } });
    await flush();
    expect(resource.getSnapshot()).toEqual({
      kind: "ready",
      value: { agentLabel: "Claude", state: "WAITING_FOR_INPUT" },
    });

    setTaskSessionState(store, SESSION_A, "IDLE");
    expect(fetchMock).toHaveBeenCalledTimes(3);
    calls[2]?.respond({ value: { agentLabel: "Claude", state: "IDLE" } });
    await flush();
    expect(resource.getSnapshot()).toEqual({
      kind: "ready",
      value: { agentLabel: "Claude", state: "IDLE" },
    });
    const stable = resource.getSnapshot();
    expect(resource.getSnapshot()).toBe(stable);
    expect(snapshots.length).toBeGreaterThanOrEqual(3);
    stop();
  });

  it("rereads once when hints arrive during a read", async () => {
    const { calls, fetchMock, store, resource } = selectedAgentResource({
      remembered: { [WORKSPACE_A]: SESSION_A },
    });
    setTaskSessionState(store, SESSION_A, "RUNNING");
    const stop = resource.subscribe(vi.fn());
    expect(fetchMock).toHaveBeenCalledTimes(1);

    setTaskSessionState(store, SESSION_A, "WAITING_FOR_INPUT");
    setTaskSessionState(store, SESSION_A, "IDLE");
    expect(fetchMock).toHaveBeenCalledTimes(1);

    calls[0]?.respond({ value: { agentLabel: "Claude", state: "RUNNING" } });
    await flush();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    calls[1]?.respond({ value: { agentLabel: "Claude", state: "IDLE" } });
    await flush();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(resource.getSnapshot()).toEqual({
      kind: "ready",
      value: { agentLabel: "Claude", state: "IDLE" },
    });
    stop();
  });
});

describe("selection subscribers", () => {
  it("shares one request and keeps the remaining subscriber live", async () => {
    const { calls, fetchMock, store, resource } = selectedAgentResource({
      remembered: { [WORKSPACE_A]: SESSION_A },
    });
    setTaskSessionState(store, SESSION_A, "RUNNING");
    const first = vi.fn();
    const second = vi.fn();
    const stopFirst = resource.subscribe(first);
    const stopSecond = resource.subscribe(second);

    expect(fetchMock).toHaveBeenCalledTimes(1);
    calls[0]?.respond({ value: { agentLabel: "Claude", state: "RUNNING" } });
    await flush();
    expect(first).toHaveBeenCalledTimes(1);
    expect(second).toHaveBeenCalledTimes(1);

    stopFirst();
    const previous = resource.getSnapshot();
    setTaskSessionState(store, SESSION_A, "WAITING_FOR_INPUT");
    expect(fetchMock).toHaveBeenCalledTimes(2);
    calls[1]?.respond({ value: { agentLabel: "Claude", state: "WAITING_FOR_INPUT" } });
    await flush();
    expect(first).toHaveBeenCalledTimes(1);
    expect(second).toHaveBeenCalledTimes(2);
    expect(resource.getSnapshot()).not.toBe(previous);
    expect(resource.getSnapshot()).toEqual({
      kind: "ready",
      value: { agentLabel: "Claude", state: "WAITING_FOR_INPUT" },
    });
    stopSecond();
  });

  it("ignores refetch while there are no subscribers", async () => {
    const { fetchMock, resource } = selectedAgentResource({
      remembered: { [WORKSPACE_A]: SESSION_A },
    });

    await resource.refetch();

    expect(fetchMock).not.toHaveBeenCalled();
    expect(resource.getSnapshot()).toEqual({ kind: "loading" });
  });

  it("aborts the in-flight read when the last subscriber leaves", async () => {
    const { calls, resource } = selectedAgentResource({
      remembered: { [WORKSPACE_A]: SESSION_A },
    });
    const stop = resource.subscribe(vi.fn());
    const signal = calls[0]?.init?.signal;
    expect(signal?.aborted).toBe(false);

    stop();
    expect(signal?.aborted).toBe(true);
    calls[0]?.respond({ value: { agentLabel: "Claude", state: "IDLE" } });
    await flush();
    expect(resource.getSnapshot()).toEqual({ kind: "loading" });
  });
});

describe("selection switches", () => {
  it("drops a late reply after a workspace switch", async () => {
    const { calls, fetchMock, store, resource } = selectedAgentResource({
      workspaceId: WORKSPACE_A,
      sessions: [chatSession(SESSION_A, WORKSPACE_A), chatSession(SESSION_B, WORKSPACE_B)],
      remembered: { [WORKSPACE_A]: SESSION_A, [WORKSPACE_B]: SESSION_B },
    });
    const stop = resource.subscribe(vi.fn());
    expect(calls[0]?.url.searchParams.get("session_id")).toBe(SESSION_A);

    store.setState((state) => ({
      ...state,
      workspaces: { ...state.workspaces, activeId: WORKSPACE_B },
    }));
    expect(resource.getSnapshot()).toEqual({ kind: "loading" });
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(calls[1]?.url.searchParams.get("session_id")).toBe(SESSION_B);
    expect(calls[0]?.init?.signal?.aborted).toBe(true);

    calls[0]?.respond({ value: { agentLabel: "Old", state: "RUNNING" } });
    await flush();
    expect(resource.getSnapshot()).toEqual({ kind: "loading" });

    calls[1]?.respond({ value: { agentLabel: "New", state: "IDLE" } });
    await flush();
    expect(resource.getSnapshot()).toEqual({
      kind: "ready",
      value: { agentLabel: "New", state: "IDLE" },
    });
    stop();
  });

  it("clears to ready(null) when the new workspace has no selected chat", async () => {
    const { calls, store, resource } = selectedAgentResource({
      workspaceId: WORKSPACE_A,
      remembered: { [WORKSPACE_A]: SESSION_A },
    });
    const stop = resource.subscribe(vi.fn());

    store.setState((state) => ({
      ...state,
      workspaces: { ...state.workspaces, activeId: WORKSPACE_C },
    }));
    expect(resource.getSnapshot()).toEqual({ kind: "ready", value: null });
    expect(calls[0]?.init?.signal?.aborted).toBe(true);

    calls[0]?.respond({ value: { agentLabel: "Old", state: "RUNNING" } });
    await flush();
    expect(resource.getSnapshot()).toEqual({ kind: "ready", value: null });
    stop();
  });

  it("clears reads when the plugin unloads", async () => {
    const { calls, resource } = selectedAgentResource({
      remembered: { [WORKSPACE_A]: SESSION_A },
    });
    const stop = resource.subscribe(vi.fn());
    const signal = calls[0]?.init?.signal;

    clearPluginDataResources(PLUGIN_ID);
    expect(signal?.aborted).toBe(true);
    calls[0]?.respond({ value: { agentLabel: "Late", state: "RUNNING" } });
    await flush();
    expect(resource.getSnapshot()).toEqual({ kind: "loading" });
    stop();
  });
});

describe("selection errors", () => {
  it("maps 403 to denied", async () => {
    const { calls, resource } = selectedAgentResource({
      remembered: { [WORKSPACE_A]: SESSION_A },
    });
    const stop = resource.subscribe(vi.fn());
    calls[0]?.respond({ code: "denied" }, 403);
    await flush();
    expect(resource.getSnapshot()).toEqual({ kind: "error", code: "denied" });
    stop();
  });

  it.each([
    [503, { code: "unavailable" }, "unavailable"],
    [500, { error: "boom" }, "unavailable"],
    [400, { code: "invalidCursor" }, "invalidCursor"],
    [400, { code: "other" }, "unavailable"],
  ] as const)("maps status %i to %s", async (status, body, code) => {
    const { calls, resource } = selectedAgentResource({
      remembered: { [WORKSPACE_A]: SESSION_A },
    });
    const stop = resource.subscribe(vi.fn());
    calls[0]?.respond(body, status);
    await flush();
    expect(resource.getSnapshot()).toEqual({ kind: "error", code });
    stop();
  });

  it("reports offline when the fetch throws and retries on refetch", async () => {
    const { calls, fetchMock, resource } = selectedAgentResource({
      remembered: { [WORKSPACE_A]: SESSION_A },
    });
    const stop = resource.subscribe(vi.fn());
    calls[0]?.fail(new TypeError("Failed to fetch"));
    await flush();
    expect(resource.getSnapshot()).toEqual({ kind: "error", code: "offline" });

    const retry = resource.refetch();
    expect(resource.getSnapshot()).toEqual({ kind: "loading" });
    expect(fetchMock).toHaveBeenCalledTimes(2);
    calls[1]?.respond({ value: { agentLabel: "Claude", state: "IDLE" } });
    await retry;
    expect(resource.getSnapshot()).toEqual({
      kind: "ready",
      value: { agentLabel: "Claude", state: "IDLE" },
    });
    stop();
  });

  it("goes offline on disconnect and retries on reconnect", async () => {
    const { calls, fetchMock, store, resource } = selectedAgentResource({
      remembered: { [WORKSPACE_A]: SESSION_A },
      connection: "connected",
    });
    const stop = resource.subscribe(vi.fn());
    const signal = calls[0]?.init?.signal;

    setConnection(store, "disconnected");
    expect(resource.getSnapshot()).toEqual({ kind: "error", code: "offline" });
    expect(signal?.aborted).toBe(true);
    calls[0]?.respond({ value: { agentLabel: "Stale", state: "RUNNING" } });
    await flush();
    expect(resource.getSnapshot()).toEqual({ kind: "error", code: "offline" });

    setConnection(store, "connected");
    expect(resource.getSnapshot()).toEqual({ kind: "loading" });
    expect(fetchMock).toHaveBeenCalledTimes(2);
    calls[1]?.respond({ value: { agentLabel: "Fresh", state: "IDLE" } });
    await flush();
    expect(resource.getSnapshot()).toEqual({
      kind: "ready",
      value: { agentLabel: "Fresh", state: "IDLE" },
    });
    stop();
  });
});

describe("openChat", () => {
  it("returns unavailable without an active workspace", async () => {
    const store = makeStore({ workspaceId: null });
    const openQuickChat = vi.fn();
    store.setState((state) => ({ ...state, openQuickChat }));

    await expect(buildPluginDataApi(PLUGIN_ID, store).openChat()).resolves.toBe("unavailable");
    expect(openQuickChat).not.toHaveBeenCalled();
  });

  it("opens the selected chat in the active workspace", async () => {
    const store = makeStore({ remembered: { [WORKSPACE_A]: SESSION_A } });
    const openQuickChat = vi.fn();
    store.setState((state) => ({ ...state, openQuickChat }));

    await expect(buildPluginDataApi(PLUGIN_ID, store).openChat()).resolves.toBe("ok");
    expect(openQuickChat).toHaveBeenCalledExactlyOnceWith(
      SESSION_A,
      WORKSPACE_A,
      undefined,
      "chat",
    );
  });

  it("opens the picker when the workspace has no selected chat", async () => {
    const store = makeStore({ remembered: {} });
    const openQuickChat = vi.fn();
    store.setState((state) => ({ ...state, openQuickChat }));

    await expect(buildPluginDataApi(PLUGIN_ID, store).openChat()).resolves.toBe("ok");
    expect(openQuickChat).toHaveBeenCalledExactlyOnceWith("", WORKSPACE_A, undefined, "chat");
  });
});
