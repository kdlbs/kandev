import { afterEach, describe, expect, it, vi } from "vitest";
import { chatFreshnessNoticeMode, pendingPanelStatus } from "./environment-pending";
import { createAppStore } from "@/lib/state/store";
import {
  observeTaskEnvironmentFreshness,
  retryTaskEnvironmentFreshness,
  taskEnvironmentIdentity,
  taskEnvironmentRefreshTargetsIdentity,
} from "@/lib/state/task-environment-freshness";
import { setWebSocketClient } from "@/lib/ws/connection";
import type { WebSocketClient } from "@/lib/ws/client";

type Handler = (message: { payload: unknown }) => void;

const RESUMED_EXECUTION = "execution-2";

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
              "s-1": { ...state.taskSessions.items["s-1"], agent_execution_id: RESUMED_EXECUTION },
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
        identity: JSON.stringify(["s-1", "env-1", RESUMED_EXECUTION]),
        keys: [],
      });
    });
    stop();
  });

  it("identifies a resumed session by the execution its agentctl reports ready", () => {
    const store = sessionStore();
    const resumedIdentity = JSON.stringify(["s-1", "env-1", RESUMED_EXECUTION]);

    store.getState().setSessionAgentctlStatus("s-1", {
      status: "starting",
      agentExecutionId: RESUMED_EXECUTION,
    });
    expect(taskEnvironmentIdentity(store.getState(), "s-1")).not.toBe(resumedIdentity);

    store.getState().setSessionAgentctlStatus("s-1", {
      status: "ready",
      agentExecutionId: RESUMED_EXECUTION,
    });
    expect(taskEnvironmentIdentity(store.getState(), "s-1")).toBe(resumedIdentity);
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

const VERIFIED_CHANGE = {
  environment: true,
  recorded: true,
  keys: [{ key: "API_URL", change: "added" }],
};

describe("task environment freshness after a verified change", () => {
  async function chatModeAfter(next: unknown, saved: boolean) {
    const request = vi.fn().mockResolvedValueOnce(VERIFIED_CHANGE);
    if (next instanceof Error) request.mockRejectedValueOnce(next);
    else request.mockResolvedValueOnce(next);
    setWebSocketClient(makeClient(request).client);
    const store = sessionStore();
    const stop = observeTaskEnvironmentFreshness(store, "s-1", true);
    const freshness = () => store.getState().environmentFreshnessBySession["s-1"]!;
    await vi.waitFor(() => expect(chatFreshnessNoticeMode(freshness(), saved)).toBe("pending"));
    await retryTaskEnvironmentFreshness(store, "s-1");
    const mode = chatFreshnessNoticeMode(freshness(), saved);
    stop();
    return mode;
  }

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.5 AC-WORKSPACES-TASK-ENV-MANAGER-010.6
  it("drops the warning once a successful check finds no remaining difference", async () => {
    const untracked = { environment: true, recorded: false, untracked: true, keys: [] };
    expect(await chatModeAfter(untracked, false)).toBe("none");
    expect(await chatModeAfter(untracked, true)).toBe("saved");
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.2
  it("keeps the warning when the check fails or cannot compare", async () => {
    const unbound = { environment: true, recorded: false, keys: [] };
    expect(await chatModeAfter(unbound, true)).toBe("unverified");
    expect(await chatModeAfter(new Error("unavailable"), true)).toBe("unverified");
  });
});

describe("task environment freshness for a dynamic profile", () => {
  it("watches the selected execution profile and follows a new selection", () => {
    const store = sessionStore();
    const select = (executionProfileId: string) =>
      store.setState((state) => {
        const session = state.taskSessions.items["s-1"];
        return {
          taskSessions: {
            ...state.taskSessions,
            items: {
              ...state.taskSessions.items,
              "s-1": {
                ...session,
                agent_profile_id: "routing",
                execution_profile_id: executionProfileId,
              },
            },
          },
        } as never;
      });
    select("first");
    const first = taskEnvironmentRefreshTargetsIdentity(store.getState(), "s-1");
    select("second");
    expect(taskEnvironmentRefreshTargetsIdentity(store.getState(), "s-1")).not.toBe(first);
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
              "s-1": { ...state.taskSessions.items["s-1"], agent_execution_id: RESUMED_EXECUTION },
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
