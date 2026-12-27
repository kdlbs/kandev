import { afterEach, describe, expect, it, vi } from "vitest";
import {
  chatFreshnessNoticeMode,
  isSessionEnvironmentRemoved,
  pendingPanelStatus,
} from "./environment-pending";
import { createAppStore } from "@/lib/state/store";
import {
  currentAgentExecutionId,
  observeTaskEnvironmentFreshness,
  retryTaskEnvironmentFreshness,
} from "@/lib/state/task-environment-freshness";
import { isEnvironmentApplyPending } from "@/lib/state/slices/ui/environment-apply-actions";
import { setWebSocketClient } from "@/lib/ws/connection";
import type { WebSocketClient } from "@/lib/ws/client";

type Handler = (message: { payload: unknown }) => void;

const NEXT_EXECUTION = "execution-2";

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((done) => {
    resolve = done;
  });
  return { promise, resolve };
}

function makeClient(request: ReturnType<typeof vi.fn>) {
  const handlers = new Map<string, Set<Handler>>();
  const client = {
    getStatus: () => "connected",
    request,
    on(type: string, handler: Handler) {
      const current = handlers.get(type) ?? new Set<Handler>();
      current.add(handler);
      handlers.set(type, current);
      return () => current.delete(handler);
    },
  };
  const emit = (type: string, payload: unknown) =>
    handlers.get(type)?.forEach((handler) => handler({ payload }));
  return { client: client as unknown as WebSocketClient, emit };
}

function sessionStore() {
  const store = createAppStore();
  store.setState(
    (state) =>
      ({
        tasks: { ...state.tasks, activeSessionId: "s-1", activeTaskId: "t-1" },
        taskSessions: {
          ...state.taskSessions,
          items: {
            ...state.taskSessions.items,
            "s-1": {
              id: "s-1",
              task_id: "t-1",
              state: "running",
              task_environment_id: "env-1",
              agent_execution_id: "execution-1",
            },
          },
        },
      }) as never,
  );
  store.getState().setConnectionStatus("connected");
  return store;
}

async function settle() {
  await Promise.resolve();
  await Promise.resolve();
  await Promise.resolve();
}

afterEach(() => {
  setWebSocketClient(null);
  vi.restoreAllMocks();
});

// @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.4
describe("task environment freshness query", () => {
  it("shares one active-session request and publishes the verified result to the store", async () => {
    const response = deferred<unknown>();
    const request = vi.fn(() => response.promise);
    const { client } = makeClient(request);
    const store = sessionStore();
    setWebSocketClient(client);

    const stopChatOwner = observeTaskEnvironmentFreshness(store, "s-1", true);
    const stopPanelOwner = observeTaskEnvironmentFreshness(store, "s-1", true);
    expect(request).toHaveBeenCalledTimes(1);

    response.resolve({
      environment: true,
      recorded: true,
      keys: [{ key: "API_URL", change: "changed", cause: "definition" }],
    });
    await settle();
    expect(store.getState().environmentFreshnessBySession["s-1"]).toMatchObject({
      status: "ready",
      recorded: true,
      keys: [{ key: "API_URL", change: "changed", cause: "definition" }],
      lastKnownPending: true,
    });

    stopChatOwner();
    stopPanelOwner();
  });
});

describe("task environment freshness recovery", () => {
  it("discards a request invalidated by a new execution and publishes the follow-up only", async () => {
    const oldResponse = deferred<unknown>();
    const currentResponse = deferred<unknown>();
    const request = vi
      .fn()
      .mockReturnValueOnce(oldResponse.promise)
      .mockReturnValueOnce(currentResponse.promise);
    const { client } = makeClient(request);
    const store = sessionStore();
    setWebSocketClient(client);
    const stop = observeTaskEnvironmentFreshness(store, "s-1", true);

    store.setState(
      (state) =>
        ({
          taskSessions: {
            ...state.taskSessions,
            items: {
              ...state.taskSessions.items,
              "s-1": { ...state.taskSessions.items["s-1"], agent_execution_id: NEXT_EXECUTION },
            },
          },
        }) as never,
    );
    void retryTaskEnvironmentFreshness(store, "s-1");
    oldResponse.resolve({
      environment: true,
      recorded: true,
      keys: [{ key: "OLD_EXECUTION", change: "added" }],
    });
    await vi.waitFor(() => expect(request).toHaveBeenCalledTimes(2));
    expect(store.getState().environmentFreshnessBySession["s-1"]?.keys).not.toContainEqual(
      expect.objectContaining({ key: "OLD_EXECUTION" }),
    );

    currentResponse.resolve({ environment: true, recorded: true, keys: [] });
    await vi.waitFor(() => {
      expect(store.getState().environmentFreshnessBySession["s-1"]).toMatchObject({
        status: "ready",
        identity: JSON.stringify(["s-1", "env-1", NEXT_EXECUTION]),
        keys: [],
      });
    });
    stop();
  });

  it("recovers after reconnect and a later successful check", async () => {
    const request = vi.fn().mockResolvedValue({ environment: true, recorded: true, keys: [] });
    const { client } = makeClient(request);
    const store = sessionStore();
    setWebSocketClient(client);
    store.getState().setConnectionStatus("disconnected");
    const stopDisconnected = observeTaskEnvironmentFreshness(store, "s-1", false);
    expect(store.getState().environmentFreshnessBySession["s-1"]?.status).toBe("unavailable");
    expect(request).not.toHaveBeenCalled();

    stopDisconnected();
    store.getState().setConnectionStatus("connected");
    const stopReconnected = observeTaskEnvironmentFreshness(store, "s-1", true);
    await vi.waitFor(() => {
      expect(store.getState().environmentFreshnessBySession["s-1"]).toMatchObject({
        status: "ready",
        recorded: true,
        keys: [],
      });
    });
    expect(request).toHaveBeenCalledTimes(1);
    stopReconnected();
  });
});

describe("task environment freshness after an agent restart", () => {
  it("follows a restarted execution reported by agentctl and drops the old warning", async () => {
    const request = vi
      .fn()
      .mockResolvedValueOnce({
        environment: true,
        recorded: true,
        keys: [{ key: "K", change: "changed" }],
      })
      .mockResolvedValueOnce({ environment: true, recorded: false, keys: [] });
    const { client } = makeClient(request);
    const store = sessionStore();
    setWebSocketClient(client);
    const stop = observeTaskEnvironmentFreshness(store, "s-1", true);
    await vi.waitFor(() =>
      expect(store.getState().environmentFreshnessBySession["s-1"]?.lastKnownPending).toBe(true),
    );

    const saveUnderCurrentExecution = () =>
      store.getState().markEnvironmentApplyPending("s-1", {
        taskEnvironmentId: "env-1",
        agentExecutionId: currentAgentExecutionId(store.getState(), "s-1") ?? null,
      });
    const savedFallback = () =>
      isEnvironmentApplyPending(
        store.getState().environmentApplyPending["s-1"],
        {
          taskEnvironmentId: "env-1",
          agentExecutionId: currentAgentExecutionId(store.getState(), "s-1") ?? null,
        },
        true,
      );
    saveUnderCurrentExecution();

    store.getState().setSessionAgentctlStatus("s-1", {
      status: "ready",
      agentExecutionId: NEXT_EXECUTION,
      updatedAt: new Date().toISOString(),
    });
    expect(currentAgentExecutionId(store.getState(), "s-1")).toBe(NEXT_EXECUTION);
    await retryTaskEnvironmentFreshness(store, "s-1");

    const view = store.getState().environmentFreshnessBySession["s-1"];
    expect(view?.identity).toBe(JSON.stringify(["s-1", "env-1", NEXT_EXECUTION]));
    expect(view?.lastKnownPending).toBe(false);
    expect(chatFreshnessNoticeMode(view!, savedFallback())).toBe("none");

    saveUnderCurrentExecution();
    expect(chatFreshnessNoticeMode(view!, savedFallback())).toBe("unverified");
    stop();
  });
});

describe("task environment freshness observer lifecycle", () => {
  it("releases every visibility listener when an observed identity changes", async () => {
    const addListener = vi.spyOn(document, "addEventListener");
    const removeListener = vi.spyOn(document, "removeEventListener");
    const request = vi.fn().mockResolvedValue({ environment: true, recorded: true, keys: [] });
    const { client } = makeClient(request);
    const store = sessionStore();
    setWebSocketClient(client);

    const stopInitial = observeTaskEnvironmentFreshness(store, "s-1", true);
    store.setState(
      (state) =>
        ({
          taskSessions: {
            ...state.taskSessions,
            items: {
              ...state.taskSessions.items,
              "s-1": { ...state.taskSessions.items["s-1"], agent_execution_id: NEXT_EXECUTION },
            },
          },
        }) as never,
    );
    const stopUpdated = observeTaskEnvironmentFreshness(store, "s-1", true);

    const visibilityAdds = addListener.mock.calls.filter(([type]) => type === "visibilitychange");
    expect(visibilityAdds).toHaveLength(2);

    stopInitial();
    stopUpdated();

    const visibilityRemoves = removeListener.mock.calls.filter(
      ([type]) => type === "visibilitychange",
    );
    expect(visibilityRemoves).toHaveLength(2);
    await settle();
  });

  it("changes no-environment to unknown with retry after a failed refresh", async () => {
    const request = vi
      .fn()
      .mockResolvedValueOnce({
        environment: true,
        recorded: true,
        keys: [{ key: "API_URL", change: "changed", cause: "definition" }],
      })
      .mockResolvedValueOnce({ environment: false, recorded: false, keys: [] })
      .mockRejectedValueOnce(new Error("unavailable"));
    const { client } = makeClient(request);
    const store = sessionStore();
    setWebSocketClient(client);

    const stop = observeTaskEnvironmentFreshness(store, "s-1", true);
    await vi.waitFor(() => {
      expect(store.getState().environmentFreshnessBySession["s-1"]).toMatchObject({
        status: "ready",
        environment: true,
        lastKnownPending: true,
      });
    });
    await retryTaskEnvironmentFreshness(store, "s-1");
    expect(store.getState().environmentFreshnessBySession["s-1"]).toMatchObject({
      status: "ready",
      environment: false,
      lastKnownPending: false,
    });
    expect(pendingPanelStatus(store.getState().environmentFreshnessBySession["s-1"]!)).toBe(
      "no_environment",
    );
    expect(
      chatFreshnessNoticeMode(store.getState().environmentFreshnessBySession["s-1"]!, false),
    ).toBe("none");

    await retryTaskEnvironmentFreshness(store, "s-1");

    expect(pendingPanelStatus(store.getState().environmentFreshnessBySession["s-1"]!)).toBe(
      "unknown",
    );
    expect(store.getState().environmentFreshnessBySession["s-1"]?.lastKnownPending).toBe(false);

    store.getState().setConnectionStatus("disconnected");
    const stopDisconnected = observeTaskEnvironmentFreshness(store, "s-1", false);
    expect(store.getState().environmentFreshnessBySession["s-1"]?.lastKnownPending).toBe(false);
    expect(
      chatFreshnessNoticeMode(store.getState().environmentFreshnessBySession["s-1"]!, false),
    ).toBe("none");
    stopDisconnected();
    stop();
  });
});

describe("task environment freshness after a reset", () => {
  it("keeps a removed session environment through a failed recheck", async () => {
    const request = vi
      .fn()
      .mockResolvedValueOnce({
        environment: false,
        recorded: false,
        keys: [],
        environment_removed: true,
      })
      .mockRejectedValueOnce(new Error("unavailable"));
    const { client } = makeClient(request);
    const store = sessionStore();
    setWebSocketClient(client);

    const stop = observeTaskEnvironmentFreshness(store, "s-1", true);
    await vi.waitFor(() => {
      expect(
        isSessionEnvironmentRemoved(store.getState().environmentFreshnessBySession["s-1"]),
      ).toBe(true);
    });
    await retryTaskEnvironmentFreshness(store, "s-1");

    expect(store.getState().environmentFreshnessBySession["s-1"]?.status).toBe("unavailable");
    expect(isSessionEnvironmentRemoved(store.getState().environmentFreshnessBySession["s-1"])).toBe(
      true,
    );
    expect(isSessionEnvironmentRemoved(undefined)).toBe(false);
    stop();
  });
});

describe("task environment freshness with old values kept", () => {
  it("keeps the kept choice through a recheck", async () => {
    const kept = {
      environment: true,
      recorded: true,
      keys: [{ key: "API_URL", change: "changed" }],
      revision: "rev-1",
      kept: true,
    };
    let resolveRecheck: (value: unknown) => void = () => {};
    const request = vi
      .fn()
      .mockResolvedValueOnce(kept)
      .mockReturnValueOnce(new Promise((resolve) => (resolveRecheck = resolve)));
    const { client } = makeClient(request);
    const store = sessionStore();
    setWebSocketClient(client);

    const stop = observeTaskEnvironmentFreshness(store, "s-1", true);
    await vi.waitFor(() => {
      expect(store.getState().environmentFreshnessBySession["s-1"]?.kept).toBe(true);
    });
    const recheck = retryTaskEnvironmentFreshness(store, "s-1");

    expect(store.getState().environmentFreshnessBySession["s-1"]).toMatchObject({
      status: "loading",
      kept: true,
      revision: "rev-1",
    });
    resolveRecheck(kept);
    await recheck;
    stop();
  });
});
