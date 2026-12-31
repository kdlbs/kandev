/* eslint-disable max-lines -- session history race regressions share one lifecycle test harness. */

import { act, renderHook, waitFor } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import type { Message, Turn } from "@/lib/types/http";

const mockListSessionTurns = vi.fn();
const mockWebSocketClient = {
  getSessionSubscriptionReadiness: vi.fn(),
  request: vi.fn(),
  subscribeSession: vi.fn(),
  subscribeSessionWithReady: vi.fn(),
  registerCoreSessionRecovery: vi.fn((_sessionId: string, _handler: () => Promise<boolean>) =>
    vi.fn(),
  ),
  retryCoreSessionRecovery: vi.fn(
    (_sessionId: string) => undefined as Promise<boolean> | undefined,
  ),
};
let registeredCoreRecovery: (() => Promise<boolean>) | undefined;
const WINDOW_TEST_TIMESTAMP = "2026-08-30T09:00:00Z";
const MESSAGE_LIST_ACTION = "message.list";
const REPAIR_BASE_TIMESTAMP = "2026-08-30T10:00:00Z";
const REPAIR_UPDATED_TIMESTAMP = "2026-08-30T10:01:00Z";

const mockState = {
  messages: {
    bySession: { "sess-1": [] as Message[] },
    metaBySession: {
      "sess-1": {
        historyInitialized: false,
        hasMore: false,
        oldestCursor: null,
        isLoading: false,
        isLoadingMore: false,
      },
    },
  },
  taskSessions: { items: { "sess-1": { state: "RUNNING" } } },
  turns: {
    bySession: { "sess-1": [] as unknown[] },
    activeBySession: { "sess-1": null },
    windowCoverageBySession: {},
    loadedBySession: {} as Record<string, boolean>,
    reconcileEpochBySession: {} as Record<string, number>,
    settledBoundaryBySession: {} as Record<string, string>,
  },
  connection: { status: "connected" },
  mergeMessages: vi.fn(),
  setMessagesLoading: vi.fn(),
  setMessages: vi.fn(),
  prependMessages: vi.fn(),
  addTurn: vi.fn(),
  mergeTurnsSnapshot: vi.fn(),
  mergeTurnsWindow: vi.fn(),
  markTurnsLoaded: vi.fn((sessionId: string) => {
    mockState.turns.loadedBySession[sessionId] = true;
  }),
  setActiveTurn: vi.fn(),
  reconcileActiveTurnAfterHydration: vi.fn(),
};
const mockStore = { getState: () => mockState };

vi.mock("@/lib/api/domains/session-api", () => ({
  listSessionTurns: (...args: unknown[]) => mockListSessionTurns(...args),
}));

vi.mock("@/lib/ws/connection", () => ({
  getWebSocketClient: () => mockWebSocketClient,
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: typeof mockState) => unknown) => selector(mockState),
  useAppStoreApi: () => mockStore,
}));

import { taskId, sessionId } from "@/lib/types/ids";
import { WebSocketRequestTimeoutError } from "@/lib/ws/client";

beforeEach(() => {
  vi.clearAllMocks();
  mockState.mergeMessages.mockReset();
  mockListSessionTurns.mockResolvedValue({ turns: [], total: 0 });
  mockWebSocketClient.request.mockResolvedValue({
    messages: [],
    has_more: false,
    turns: [],
    turn_coverage: { message_ids: [], active_turn_id: null },
  });
  mockWebSocketClient.subscribeSession.mockReturnValue(vi.fn());
  registeredCoreRecovery = undefined;
  mockWebSocketClient.registerCoreSessionRecovery.mockImplementation((_sessionId, handler) => {
    registeredCoreRecovery = handler;
    return vi.fn();
  });
  mockWebSocketClient.retryCoreSessionRecovery.mockReturnValue(undefined);
  mockState.messages.bySession["sess-1"] = [];
  mockState.messages.metaBySession["sess-1"] = {
    historyInitialized: false,
    hasMore: false,
    oldestCursor: null,
    isLoading: false,
    isLoadingMore: false,
  };
  mockState.connection.status = "connected";
  mockState.taskSessions.items["sess-1"] = { state: "RUNNING" };
  mockState.turns.bySession["sess-1"] = [];
  mockState.turns.activeBySession["sess-1"] = null;
  mockState.turns.loadedBySession = {};
  mockState.mergeTurnsSnapshot.mockImplementation(
    (_sessionId: string, turns: unknown[], hydrationEpoch: number) => {
      turns.forEach((turn) => mockState.addTurn(turn));
      mockState.reconcileActiveTurnAfterHydration("sess-1", hydrationEpoch);
      mockState.markTurnsLoaded("sess-1");
    },
  );
});

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});
import {
  hasUserPromptInActiveTurn,
  isTurnSettleTransition,
  shouldRunMessageBackfill,
  shouldRetryUnknownSessionSubscription,
  nextFetchSeq,
  commitFetchSeq,
  useSessionMessages,
} from "./use-session-messages";
import type { TaskSessionState } from "@/lib/types/http";

function makeMessage(overrides: Partial<Message>): Message {
  return {
    id: "msg-1",
    task_id: taskId("task-1"),
    session_id: sessionId("sess-1"),
    author_type: "user",
    content: "hello",
    type: "message",
    created_at: "2024-01-01T00:00:00Z",
    ...overrides,
  } as Message;
}

describe("isTurnSettleTransition", () => {
  const settled: TaskSessionState[] = [
    "IDLE",
    "WAITING_FOR_INPUT",
    "COMPLETED",
    "FAILED",
    "CANCELLED",
  ];

  it("is true when leaving RUNNING for a settled state (resume turn ends)", () => {
    for (const next of settled) {
      expect(isTurnSettleTransition("RUNNING", next)).toBe(true);
    }
  });

  it("is true when leaving STARTING for a settled state (resume boots with no turn)", () => {
    expect(isTurnSettleTransition("STARTING", "WAITING_FOR_INPUT")).toBe(true);
  });

  it("is false for the active-phase transition STARTING -> RUNNING", () => {
    expect(isTurnSettleTransition("STARTING", "RUNNING")).toBe(false);
  });

  it("is false when staying in a settled state (no churn on WAITING -> WAITING)", () => {
    expect(isTurnSettleTransition("WAITING_FOR_INPUT", "WAITING_FOR_INPUT")).toBe(false);
  });

  it("is false when entering an active state", () => {
    expect(isTurnSettleTransition("WAITING_FOR_INPUT", "RUNNING")).toBe(false);
    expect(isTurnSettleTransition("IDLE", "STARTING")).toBe(false);
  });

  it("is false when there is no previous state (initial render)", () => {
    expect(isTurnSettleTransition(null, "WAITING_FOR_INPUT")).toBe(false);
  });

  it("is false when the next state is unknown", () => {
    expect(isTurnSettleTransition("RUNNING", null)).toBe(false);
  });
});

describe("running message backfill guards", () => {
  it("detects a user prompt in the active turn", () => {
    expect(
      hasUserPromptInActiveTurn(
        [makeMessage({ id: "u1", turn_id: "turn-1", author_type: "user" })],
        "turn-1",
      ),
    ).toBe(true);
  });

  it("ignores script output and old-turn prompts", () => {
    expect(
      hasUserPromptInActiveTurn(
        [makeMessage({ id: "s1", turn_id: "turn-1", type: "script_execution" })],
        "turn-1",
      ),
    ).toBe(false);
    expect(
      hasUserPromptInActiveTurn(
        [makeMessage({ id: "u1", turn_id: "old-turn", author_type: "user" })],
        "turn-1",
      ),
    ).toBe(false);
  });

  it("runs for a connected RUNNING session with an active turn", () => {
    const messages = [makeMessage({ id: "u1", turn_id: "turn-1", author_type: "user" })];
    expect(
      shouldRunMessageBackfill({
        taskSessionState: "RUNNING",
        connectionStatus: "connected",
        activeTurnId: "turn-1",
        messages,
      }),
    ).toBe(true);
    expect(
      shouldRunMessageBackfill({
        taskSessionState: "RUNNING",
        connectionStatus: "connected",
        activeTurnId: "turn-1",
        messages: [],
      }),
    ).toBe(true);
    expect(
      shouldRunMessageBackfill({
        taskSessionState: "WAITING_FOR_INPUT",
        connectionStatus: "connected",
        activeTurnId: "turn-1",
        messages,
      }),
    ).toBe(false);
    expect(
      shouldRunMessageBackfill({
        taskSessionState: "RUNNING",
        connectionStatus: "connecting",
        activeTurnId: "turn-1",
        messages,
      }),
    ).toBe(false);
    expect(
      shouldRunMessageBackfill({
        taskSessionState: "RUNNING",
        connectionStatus: "connected",
        activeTurnId: null,
        messages,
      }),
    ).toBe(false);
  });
});

describe("unknown session subscription retry guard", () => {
  it("retries only while a connected session id has no session state", () => {
    expect(
      shouldRetryUnknownSessionSubscription({
        taskSessionId: "sess-1",
        taskSessionState: null,
        connectionStatus: "connected",
      }),
    ).toBe(true);

    expect(
      shouldRetryUnknownSessionSubscription({
        taskSessionId: "sess-1",
        taskSessionState: "STARTING",
        connectionStatus: "connected",
      }),
    ).toBe(false);
    expect(
      shouldRetryUnknownSessionSubscription({
        taskSessionId: null,
        taskSessionState: null,
        connectionStatus: "connected",
      }),
    ).toBe(false);
    expect(
      shouldRetryUnknownSessionSubscription({
        taskSessionId: "sess-1",
        taskSessionState: null,
        connectionStatus: "connecting",
      }),
    ).toBe(false);
  });
});

describe("stale concurrent fetch guard", () => {
  it("rejects an older fetch that completes after a newer one merged", () => {
    const sid = "guard-sess-a";
    const older = nextFetchSeq();
    const newer = nextFetchSeq();
    // The newer fetch finishes first and merges.
    expect(commitFetchSeq(sid, newer)).toBe(true);
    // The older fetch finishing late must be skipped.
    expect(commitFetchSeq(sid, older)).toBe(false);
  });

  it("applies fetches that complete in order", () => {
    const sid = "guard-sess-b";
    expect(commitFetchSeq(sid, nextFetchSeq())).toBe(true);
    expect(commitFetchSeq(sid, nextFetchSeq())).toBe(true);
  });

  it("tracks the applied sequence independently per session", () => {
    const older = nextFetchSeq();
    const newer = nextFetchSeq();
    expect(commitFetchSeq("guard-sess-c", newer)).toBe(true);
    // A different session is unaffected by another session's higher applied seq.
    expect(commitFetchSeq("guard-sess-d", older)).toBe(true);
  });
});

function deferred<T>() {
  let resolve!: (value: T | PromiseLike<T>) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((resolvePromise, rejectPromise) => {
    resolve = resolvePromise;
    reject = rejectPromise;
  });
  return { promise, resolve, reject };
}

function configureSession(
  id: string,
  state: TaskSessionState,
  messages: Message[],
  historyInitialized = true,
) {
  const messagesBySession = mockState.messages.bySession as Record<string, Message[]>;
  const metaBySession = mockState.messages.metaBySession as Record<
    string,
    {
      historyInitialized: boolean;
      hasMore: boolean;
      oldestCursor: string | null;
      isLoading: boolean;
      isLoadingMore: boolean;
    }
  >;
  const sessions = mockState.taskSessions.items as Record<string, { state: TaskSessionState }>;
  const turnsBySession = mockState.turns.bySession as Record<string, unknown[]>;
  const activeTurns = mockState.turns.activeBySession as Record<string, string | null>;
  messagesBySession[id] = messages;
  metaBySession[id] = {
    historyInitialized,
    hasMore: false,
    oldestCursor: null,
    isLoading: false,
    isLoadingMore: false,
  };
  sessions[id] = { state };
  turnsBySession[id] = [];
  activeTurns[id] = null;
}

describe("cached session entry history readiness", () => {
  it("retires a deleted retry notice after subscription refresh without losing an in-flight row", async () => {
    const readiness = deferred<void>();
    const response = deferred<{ messages: Message[]; has_more: boolean }>();
    mockWebSocketClient.getSessionSubscriptionReadiness.mockReturnValue(readiness.promise);
    mockWebSocketClient.subscribeSessionWithReady.mockReturnValue({
      ready: readiness.promise,
      unsubscribe: vi.fn(),
    });
    mockWebSocketClient.request.mockReturnValue(response.promise);
    mockState.taskSessions.items["sess-1"] = { state: "WAITING_FOR_INPUT" };
    const original = makeMessage({ id: "original", created_at: "2024-01-01T00:00:00Z" });
    const retired = makeMessage({
      id: "retired-retry",
      author_type: "agent",
      type: "status",
      metadata: { retrying: true },
      created_at: "2024-01-01T00:00:01Z",
    });
    const reply = makeMessage({ id: "reply", created_at: "2024-01-01T00:00:02Z" });
    const live = makeMessage({ id: "live", created_at: "2024-01-01T00:00:03Z" });
    mockState.messages.bySession["sess-1"] = [original, retired];
    const { unmount } = renderHook(() => useSessionMessages("sess-1"));
    await act(async () => {
      readiness.resolve();
      await readiness.promise;
    });
    await waitFor(() => expect(mockWebSocketClient.request).toHaveBeenCalled());
    mockState.messages.bySession["sess-1"] = [original, retired, live];
    await act(async () => {
      response.resolve({ messages: [reply, original], has_more: false });
      await response.promise;
    });
    const merged = mockState.mergeMessages.mock.calls.at(-1)?.[1] as Message[];
    expect(merged.map(({ id }) => id)).toEqual(["original", "reply", "live"]);
    unmount();
  });

  // @covers AC-UI-TRANSCRIPT-AUTO-SCROLL-001.11
  it("keeps cached-entry history placement pending until its background refresh settles", async () => {
    const readiness = deferred<void>();
    const response = deferred<{ messages: Message[]; has_more: boolean }>();
    mockWebSocketClient.getSessionSubscriptionReadiness.mockReturnValue(readiness.promise);
    mockWebSocketClient.subscribeSessionWithReady.mockReturnValue({
      ready: readiness.promise,
      unsubscribe: vi.fn(),
    });
    mockWebSocketClient.request.mockReturnValue(response.promise);
    mockState.messages.bySession["sess-1"] = [makeMessage({ id: "cached" })];

    const { result, rerender, unmount } = renderHook(() => useSessionMessages("sess-1"));

    expect(result.current.historyRefreshPending).toBe(true);

    await act(async () => {
      readiness.resolve();
      await readiness.promise;
    });
    expect(result.current.historyRefreshPending).toBe(true);

    // A live row can arrive while the cached refresh is still in flight.
    // That changes the message count and reruns the entry effect before the
    // refresh response settles.
    mockState.messages.bySession["sess-1"] = [
      makeMessage({ id: "cached" }),
      makeMessage({ id: "live" }),
    ];
    rerender();

    await act(async () => {
      response.resolve({ messages: [], has_more: false });
      await response.promise;
    });
    expect(result.current.historyRefreshPending).toBe(false);
    expect(result.current.isLoading).toBe(false);
    unmount();
  });

  it("keeps a failed cached refresh unavailable when a live row arrives", async () => {
    const readiness = Promise.resolve();
    const response = deferred<{ messages: Message[]; has_more: boolean }>();
    mockWebSocketClient.getSessionSubscriptionReadiness.mockReturnValue(readiness);
    mockWebSocketClient.subscribeSessionWithReady.mockReturnValue({
      ready: readiness,
      unsubscribe: vi.fn(),
    });
    mockWebSocketClient.request.mockReturnValue(response.promise);
    mockState.messages.bySession["sess-1"] = [makeMessage({ id: "cached" })];
    mockState.messages.metaBySession["sess-1"].historyInitialized = true;

    const { result, rerender, unmount } = renderHook(() => useSessionMessages("sess-1"));
    await waitFor(() => expect(mockWebSocketClient.request).toHaveBeenCalledTimes(1));

    mockState.messages.bySession["sess-1"] = [
      makeMessage({ id: "cached" }),
      makeMessage({ id: "live" }),
    ];
    rerender();

    await act(async () => {
      response.reject(new Error("refresh failed"));
      await response.promise.catch(() => undefined);
    });
    await waitFor(() => expect(result.current.historyStatus).toBe("unavailable"));
    expect(result.current.historyError).toEqual(new Error("refresh failed"));
    unmount();
  });
});

describe("cached refresh connection recovery", () => {
  it("clears cached-entry history pending when the connection changes", async () => {
    const readiness = deferred<void>();
    const response = deferred<{ messages: Message[]; has_more: boolean }>();
    mockWebSocketClient.getSessionSubscriptionReadiness.mockReturnValue(readiness.promise);
    mockWebSocketClient.subscribeSessionWithReady.mockReturnValue({
      ready: readiness.promise,
      unsubscribe: vi.fn(),
    });
    mockWebSocketClient.request.mockReturnValue(response.promise);
    mockState.messages.bySession["sess-1"] = [makeMessage({ id: "cached" })];

    const { result, rerender, unmount } = renderHook(() => useSessionMessages("sess-1"));

    await act(async () => {
      readiness.resolve();
      await readiness.promise;
    });
    await waitFor(() => expect(mockWebSocketClient.request).toHaveBeenCalled());
    expect(result.current.historyRefreshPending).toBe(true);

    // A connection change invalidates the in-flight cached refresh; the
    // pending placement must settle instead of waiting for a request whose
    // generation can no longer commit.
    mockState.connection.status = "disconnected";
    rerender();
    await waitFor(() => expect(result.current.historyRefreshPending).toBe(false));

    await act(async () => {
      response.resolve({ messages: [], has_more: false });
      await response.promise;
    });
    expect(result.current.historyRefreshPending).toBe(false);
    unmount();
  });
});

describe("session entry loading state", () => {
  it("clears local loading after a live row rerenders the entry effect", async () => {
    const response = deferred<{ messages: Message[]; has_more: boolean }>();
    const subscriptionReadiness = deferred<void>();
    mockWebSocketClient.getSessionSubscriptionReadiness.mockReturnValue(Promise.resolve());
    mockWebSocketClient.subscribeSessionWithReady.mockReturnValue({
      ready: subscriptionReadiness.promise,
      unsubscribe: vi.fn(),
    });
    mockWebSocketClient.request.mockReturnValue(response.promise);
    mockState.messages.bySession["sess-1"] = [makeMessage({ id: "cached" })];

    const { result, rerender, unmount } = renderHook(() => useSessionMessages("sess-1"));
    await waitFor(() => expect(mockWebSocketClient.request).toHaveBeenCalledTimes(1));

    mockState.messages.bySession["sess-1"] = [
      makeMessage({ id: "cached" }),
      makeMessage({ id: "live" }),
    ];
    rerender();

    await act(async () => {
      response.resolve({ messages: [], has_more: false });
      await response.promise;
    });

    await waitFor(() => expect(result.current.isLoading).toBe(false));
    unmount();
  });

  it("keeps a cached session switch fetch current across live message updates", async () => {
    const sessionAResponse = deferred<{ messages: Message[]; has_more: boolean }>();
    const sessionBResponse = deferred<{ messages: Message[]; has_more: boolean }>();
    const sessionBSubscriptionReadiness = deferred<void>();
    const sessionAReadiness = Promise.resolve();
    const messagesBySession = mockState.messages.bySession as Record<string, Message[]>;
    const sessions = mockState.taskSessions.items as Record<string, { state: TaskSessionState }>;
    const sessionAUser = makeMessage({ id: "session-a-user", session_id: sessionId("sess-a") });
    const sessionBUser = makeMessage({ id: "session-b-user", session_id: sessionId("sess-b") });
    messagesBySession["sess-a"] = [sessionAUser];
    messagesBySession["sess-b"] = [sessionBUser];
    sessions["sess-a"] = { state: "RUNNING" };
    sessions["sess-b"] = { state: "RUNNING" };
    mockWebSocketClient.getSessionSubscriptionReadiness.mockImplementation((id: string) =>
      id === "sess-a" ? sessionAReadiness : Promise.resolve(),
    );
    mockWebSocketClient.subscribeSessionWithReady.mockImplementation((id: string) => ({
      ready: id === "sess-a" ? sessionAReadiness : sessionBSubscriptionReadiness.promise,
      unsubscribe: vi.fn(),
    }));
    mockWebSocketClient.request.mockImplementation(
      (_action: string, payload: { session_id: string }) =>
        payload.session_id === "sess-a" ? sessionAResponse.promise : sessionBResponse.promise,
    );

    const { result, rerender, unmount } = renderHook(
      ({ activeSessionId }: { activeSessionId: string }) => useSessionMessages(activeSessionId),
      { initialProps: { activeSessionId: "sess-a" } },
    );
    await waitFor(() => expect(mockWebSocketClient.request).toHaveBeenCalledTimes(1));
    await act(async () => {
      sessionAResponse.resolve({ messages: [sessionAUser], has_more: false });
      await sessionAResponse.promise;
    });

    rerender({ activeSessionId: "sess-b" });
    await waitFor(() => expect(mockWebSocketClient.request).toHaveBeenCalledTimes(2));

    messagesBySession["sess-b"] = [
      sessionBUser,
      makeMessage({ id: "session-b-live", session_id: sessionId("sess-b") }),
    ];
    rerender({ activeSessionId: "sess-b" });

    await act(async () => {
      sessionBResponse.resolve({ messages: [sessionBUser], has_more: false });
      await sessionBResponse.promise;
    });

    await waitFor(() => expect(result.current.isLoading).toBe(false));
    unmount();
  });
});

describe("session subscription hydration ordering", () => {
  // @covers AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.10
  it("replaces a disjoint stale cache while preserving rows received during the fetch", async () => {
    const readiness = deferred<void>();
    const response = deferred<{ messages: Message[]; has_more: boolean }>();
    mockWebSocketClient.getSessionSubscriptionReadiness.mockReturnValue(readiness.promise);
    mockWebSocketClient.subscribeSessionWithReady.mockReturnValue({
      ready: readiness.promise,
      unsubscribe: vi.fn(),
    });
    mockWebSocketClient.request.mockReturnValue(response.promise);

    const staleOldest = makeMessage({
      id: "stale-1",
      created_at: WINDOW_TEST_TIMESTAMP,
    });
    const staleNewest = makeMessage({
      id: "stale-2",
      created_at: "2026-08-30T09:01:00Z",
    });
    mockState.messages.bySession["sess-1"] = [staleOldest, staleNewest];

    const { unmount } = renderHook(() => useSessionMessages("sess-1"));

    await act(async () => {
      readiness.resolve();
      await readiness.promise;
    });

    const liveDuringFetch = makeMessage({
      id: "live-5",
      author_type: "agent",
      created_at: "2026-08-30T09:05:00Z",
    });
    mockState.messages.bySession["sess-1"] = [staleOldest, staleNewest, liveDuringFetch];

    const fetchedNewest = makeMessage({
      id: "fetched-4",
      author_type: "agent",
      created_at: "2026-08-30T09:04:00Z",
    });
    const fetchedOldest = makeMessage({
      id: "fetched-3",
      author_type: "agent",
      created_at: "2026-08-30T09:03:00Z",
    });
    await act(async () => {
      response.resolve({ messages: [fetchedNewest, fetchedOldest], has_more: true });
      await response.promise;
    });

    expect(mockState.mergeMessages).toHaveBeenCalledWith(
      "sess-1",
      [fetchedOldest, fetchedNewest, liveDuringFetch],
      { historyInitialized: true, hasMore: true, oldestCursor: "fetched-3" },
    );
    unmount();
  });

  it("does not request messages before subscription acknowledgement", async () => {
    const readiness = deferred<void>();
    const response = deferred<{ messages: Message[]; has_more: boolean }>();
    mockWebSocketClient.getSessionSubscriptionReadiness.mockReturnValue(readiness.promise);
    mockWebSocketClient.subscribeSessionWithReady.mockReturnValue({
      ready: readiness.promise,
      unsubscribe: vi.fn(),
    });
    mockWebSocketClient.request.mockReturnValue(response.promise);

    const { unmount } = renderHook(() => useSessionMessages("sess-1"));

    expect(mockWebSocketClient.request).not.toHaveBeenCalled();
    expect(mockListSessionTurns).not.toHaveBeenCalled();

    await act(async () => {
      readiness.resolve();
      await readiness.promise;
    });

    expect(mockWebSocketClient.subscribeSessionWithReady).toHaveBeenCalledTimes(1);
    expect(mockWebSocketClient.request).toHaveBeenCalledWith(
      MESSAGE_LIST_ACTION,
      expect.objectContaining({ session_id: "sess-1", include_turns: true }),
      10000,
    );
    expect(mockWebSocketClient.request).toHaveBeenCalledTimes(1);

    await act(async () => {
      response.resolve({ messages: [], has_more: false });
      await response.promise;
    });
    unmount();
  });
});

describe("message-turn window hydration", () => {
  it("merges covered turn rows from the message snapshot without fetching full history", async () => {
    const readiness = Promise.resolve();
    const message = makeMessage({ id: "window-message", turn_id: "window-turn" });
    const turn = {
      id: "window-turn",
      session_id: sessionId("sess-1"),
      task_id: taskId("task-1"),
      started_at: WINDOW_TEST_TIMESTAMP,
      created_at: WINDOW_TEST_TIMESTAMP,
      updated_at: WINDOW_TEST_TIMESTAMP,
    } satisfies Turn;
    mockWebSocketClient.getSessionSubscriptionReadiness.mockReturnValue(readiness);
    mockWebSocketClient.subscribeSessionWithReady.mockReturnValue({
      ready: readiness,
      unsubscribe: vi.fn(),
    });
    mockWebSocketClient.request.mockResolvedValueOnce({
      messages: [message],
      has_more: false,
      turns: [turn],
      turn_coverage: { message_ids: [message.id], active_turn_id: turn.id },
    });

    const { unmount } = renderHook(() => useSessionMessages("sess-1"));
    await waitFor(() =>
      expect(mockState.mergeTurnsWindow).toHaveBeenCalledWith(
        "sess-1",
        [turn],
        { message_ids: [message.id], active_turn_id: turn.id },
        0,
        { activeTurnId: null, reconcileEpoch: 0, updatedAt: undefined },
      ),
    );

    expect(mockListSessionTurns).not.toHaveBeenCalled();
    expect(mockState.turns.loadedBySession["sess-1"]).toBeUndefined();
    unmount();
  });

  it("does not start hydration when acknowledgement resolves after cleanup", async () => {
    const readiness = deferred<void>();
    mockWebSocketClient.getSessionSubscriptionReadiness.mockReturnValue(readiness.promise);
    mockWebSocketClient.subscribeSessionWithReady.mockReturnValue({
      ready: readiness.promise,
      unsubscribe: vi.fn(),
    });

    const { unmount } = renderHook(() => useSessionMessages("sess-1"));
    unmount();

    await act(async () => {
      readiness.resolve();
      await readiness.promise;
    });

    expect(mockWebSocketClient.request).not.toHaveBeenCalled();
    expect(mockState.setMessagesLoading).toHaveBeenLastCalledWith("sess-1", false);
  });
});

describe("core session recovery retry", () => {
  it("shows progress and blocks repeated Retry during core stream recovery", async () => {
    const initial = deferred<{ messages: Message[]; has_more: boolean }>();
    const manualFailure = deferred<{ messages: Message[]; has_more: boolean }>();
    const retry = deferred<{ messages: Message[]; has_more: boolean }>();
    const oldUser = makeMessage({ id: "old-user", session_id: sessionId("sess-1") });
    const newUser = makeMessage({ id: "new-user", session_id: sessionId("sess-1") });
    configureSession("sess-1", "RUNNING", [oldUser]);
    mockState.mergeMessages.mockImplementation((id, messages, metadata) => {
      (mockState.messages.bySession as Record<string, Message[]>)[id] = messages;
      (
        mockState.messages.metaBySession as Record<
          string,
          (typeof mockState.messages.metaBySession)["sess-1"]
        >
      )[id] = {
        ...mockState.messages.metaBySession["sess-1"],
        ...metadata,
      };
    });
    mockWebSocketClient.getSessionSubscriptionReadiness.mockReturnValue(Promise.resolve());
    mockWebSocketClient.subscribeSessionWithReady.mockReturnValue({
      ready: Promise.resolve(),
      unsubscribe: vi.fn(),
    });
    mockWebSocketClient.request
      .mockImplementationOnce(() => initial.promise)
      .mockRejectedValueOnce(new Error("recovery failed"))
      .mockImplementationOnce(() => manualFailure.promise)
      .mockImplementationOnce(() => retry.promise);
    vi.spyOn(console, "error").mockImplementation(() => {});

    const { result, unmount } = renderHook(() => useSessionMessages("sess-1"));
    await waitFor(() => expect(mockWebSocketClient.request).toHaveBeenCalledTimes(1));
    await act(async () => {
      initial.resolve({ messages: [oldUser], has_more: false });
      await initial.promise;
    });
    expect(registeredCoreRecovery).toBeTypeOf("function");

    await act(async () => {
      await expect(registeredCoreRecovery?.()).resolves.toBe(false);
    });
    await waitFor(() => expect(result.current.historyStatus).toBe("unavailable"));
    expect(mockState.messages.bySession["sess-1"]).toEqual([oldUser]);

    mockWebSocketClient.retryCoreSessionRecovery.mockImplementation((sessionId: string) =>
      sessionId === "sess-1"
        ? Promise.resolve().then(() => registeredCoreRecovery?.() ?? false)
        : undefined,
    );
    await act(async () => {
      result.current.retryHistory();
    });

    await waitFor(() => expect(mockWebSocketClient.request).toHaveBeenCalledTimes(3));
    expect(result.current.historyStatus).toBe("loading");
    expect(result.current.isLoading).toBe(true);
    await act(async () => {
      result.current.retryHistory();
    });
    expect(mockWebSocketClient.retryCoreSessionRecovery).toHaveBeenCalledTimes(1);
    expect(mockWebSocketClient.request).toHaveBeenCalledTimes(3);

    await act(async () => {
      manualFailure.reject(new Error("manual retry failed"));
      await manualFailure.promise.catch(() => undefined);
    });
    await waitFor(() => expect(result.current.historyStatus).toBe("unavailable"));
    expect(result.current.isLoading).toBe(false);

    await act(async () => {
      result.current.retryHistory();
    });
    await waitFor(() => expect(mockWebSocketClient.request).toHaveBeenCalledTimes(4));
    expect(result.current.historyStatus).toBe("loading");
    expect(result.current.isLoading).toBe(true);
    await act(async () => {
      result.current.retryHistory();
    });
    expect(mockWebSocketClient.retryCoreSessionRecovery).toHaveBeenCalledTimes(2);
    expect(mockWebSocketClient.request).toHaveBeenCalledTimes(4);

    await act(async () => {
      retry.resolve({ messages: [newUser], has_more: false });
      await retry.promise;
    });

    await waitFor(() => expect(result.current.historyStatus).toBe("ready"));
    expect(result.current.isLoading).toBe(false);
    expect(mockState.messages.bySession["sess-1"]).toEqual([newUser]);
    unmount();
  });
});

describe("history retry state", () => {
  it("retries a timed out history request and marks the snapshot ready", async () => {
    vi.useFakeTimers();
    mockWebSocketClient.getSessionSubscriptionReadiness.mockReturnValue(Promise.resolve());
    mockWebSocketClient.subscribeSessionWithReady.mockReturnValue({
      ready: Promise.resolve(),
      unsubscribe: vi.fn(),
    });
    mockWebSocketClient.request
      .mockRejectedValueOnce(new WebSocketRequestTimeoutError(MESSAGE_LIST_ACTION))
      .mockResolvedValueOnce({ messages: [], has_more: false });

    const { result, unmount } = renderHook(() => useSessionMessages("sess-1"));
    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000);
    });

    expect(mockWebSocketClient.request).toHaveBeenCalledTimes(2);
    expect(result.current.historyStatus).toBe("ready");
    unmount();
  });

  it("keeps a failed history snapshot unavailable without retrying non-timeout errors", async () => {
    mockWebSocketClient.getSessionSubscriptionReadiness.mockReturnValue(Promise.resolve());
    mockWebSocketClient.subscribeSessionWithReady.mockReturnValue({
      ready: Promise.resolve(),
      unsubscribe: vi.fn(),
    });
    mockWebSocketClient.request.mockRejectedValue(new Error("permission denied"));
    vi.spyOn(console, "error").mockImplementation(() => {});

    const { result, unmount } = renderHook(() => useSessionMessages("sess-1"));
    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(mockWebSocketClient.request).toHaveBeenCalledTimes(1);
    expect(result.current.historyStatus).toBe("unavailable");
    expect(result.current.historyError).toEqual(new Error("permission denied"));
    unmount();
  });
});

// eslint-disable-next-line max-lines-per-function -- deferred session transitions are easiest to audit as complete scenarios.
describe("history feedback generation", () => {
  it("ignores a terminal fetch rejection from session A after switching to session B", async () => {
    const aReadiness = deferred<void>();
    const bReadiness = deferred<void>();
    const aInitial = deferred<{ messages: Message[]; has_more: boolean }>();
    const aTerminal = deferred<{ messages: Message[]; has_more: boolean }>();
    const bInitial = deferred<{ messages: Message[]; has_more: boolean }>();
    const readinessBySession = new Map([
      ["sess-a", aReadiness.promise],
      ["sess-b", bReadiness.promise],
    ]);
    const aUser = makeMessage({ id: "a-user", session_id: sessionId("sess-a") });
    const bUser = makeMessage({ id: "b-user", session_id: sessionId("sess-b") });
    configureSession("sess-a", "RUNNING", [aUser]);
    configureSession("sess-b", "RUNNING", [bUser]);
    mockState.mergeMessages.mockImplementation((id, messages, metadata) => {
      (mockState.messages.bySession as Record<string, Message[]>)[id] = messages;
      (
        mockState.messages.metaBySession as Record<
          string,
          (typeof mockState.messages.metaBySession)["sess-1"]
        >
      )[id] = {
        ...mockState.messages.metaBySession["sess-1"],
        ...metadata,
      };
    });
    mockWebSocketClient.getSessionSubscriptionReadiness.mockImplementation(
      (id: string) => readinessBySession.get(id) ?? Promise.resolve(),
    );
    mockWebSocketClient.subscribeSessionWithReady.mockImplementation((id: string) => ({
      ready: readinessBySession.get(id) ?? Promise.resolve(),
      unsubscribe: vi.fn(),
    }));
    mockWebSocketClient.request
      .mockImplementationOnce(() => aInitial.promise)
      .mockImplementationOnce(() => aTerminal.promise)
      .mockImplementationOnce(() => bInitial.promise);

    const { result, rerender, unmount } = renderHook(
      ({ activeSessionId }: { activeSessionId: string }) => useSessionMessages(activeSessionId),
      { initialProps: { activeSessionId: "sess-a" } },
    );

    await act(async () => {
      aReadiness.resolve();
      await aReadiness.promise;
    });
    await waitFor(() => expect(mockWebSocketClient.request).toHaveBeenCalledTimes(1));
    await act(async () => {
      aInitial.resolve({ messages: [aUser], has_more: false });
      await aInitial.promise;
    });

    (mockState.taskSessions.items as Record<string, { state: TaskSessionState }>)["sess-a"].state =
      "WAITING_FOR_INPUT";
    rerender({ activeSessionId: "sess-a" });
    await waitFor(() => expect(mockWebSocketClient.request).toHaveBeenCalledTimes(2));

    rerender({ activeSessionId: "sess-b" });
    await act(async () => {
      bReadiness.resolve();
      await bReadiness.promise;
    });
    await waitFor(() => expect(mockWebSocketClient.request).toHaveBeenCalledTimes(3));
    await act(async () => {
      bInitial.resolve({ messages: [bUser], has_more: false });
      await bInitial.promise;
    });
    await waitFor(() => expect(result.current.historyStatus).toBe("ready"));

    await act(async () => {
      aTerminal.reject(new Error("session A history failed"));
      await aTerminal.promise.catch(() => undefined);
    });

    expect(result.current.historyStatus).toBe("ready");
    expect(result.current.historyError).toBeNull();
    unmount();
  });

  it("ignores an obsolete manual retry after leaving and re-entering session A", async () => {
    const aReadiness = deferred<void>();
    const bReadiness = deferred<void>();
    const aReentryReadiness = deferred<void>();
    const aInitial = deferred<{ messages: Message[]; has_more: boolean }>();
    const aRetry = deferred<{ messages: Message[]; has_more: boolean }>();
    const bInitial = deferred<{ messages: Message[]; has_more: boolean }>();
    const aReentry = deferred<{ messages: Message[]; has_more: boolean }>();
    const readinessBySession = new Map<string, Promise<void>>([["sess-a", aReadiness.promise]]);
    const aUser = makeMessage({ id: "a-user", session_id: sessionId("sess-a") });
    const bUser = makeMessage({ id: "b-user", session_id: sessionId("sess-b") });
    const aNewUser = makeMessage({ id: "a-new-user", session_id: sessionId("sess-a") });
    configureSession("sess-a", "RUNNING", [aUser]);
    configureSession("sess-b", "RUNNING", [bUser]);
    mockState.mergeMessages.mockImplementation((id, messages, metadata) => {
      (mockState.messages.bySession as Record<string, Message[]>)[id] = messages;
      (
        mockState.messages.metaBySession as Record<
          string,
          (typeof mockState.messages.metaBySession)["sess-1"]
        >
      )[id] = {
        ...mockState.messages.metaBySession["sess-1"],
        ...metadata,
      };
    });
    mockWebSocketClient.getSessionSubscriptionReadiness.mockImplementation(
      (id: string) => readinessBySession.get(id) ?? Promise.resolve(),
    );
    mockWebSocketClient.subscribeSessionWithReady.mockImplementation((id: string) => ({
      ready: readinessBySession.get(id) ?? Promise.resolve(),
      unsubscribe: vi.fn(),
    }));
    mockWebSocketClient.request
      .mockImplementationOnce(() => aInitial.promise)
      .mockImplementationOnce(() => aRetry.promise)
      .mockImplementationOnce(() => bInitial.promise)
      .mockImplementationOnce(() => aReentry.promise);

    const { result, rerender, unmount } = renderHook(
      ({ activeSessionId }: { activeSessionId: string }) => useSessionMessages(activeSessionId),
      { initialProps: { activeSessionId: "sess-a" } },
    );
    await act(async () => {
      aReadiness.resolve();
      await aReadiness.promise;
    });
    await waitFor(() => expect(mockWebSocketClient.request).toHaveBeenCalledTimes(1));
    await act(async () => {
      aInitial.resolve({ messages: [aUser], has_more: false });
      await aInitial.promise;
    });

    await act(async () => {
      result.current.retryHistory();
      await Promise.resolve();
    });
    await waitFor(() => expect(mockWebSocketClient.request).toHaveBeenCalledTimes(2));

    readinessBySession.set("sess-b", bReadiness.promise);
    rerender({ activeSessionId: "sess-b" });
    await act(async () => {
      bReadiness.resolve();
      await bReadiness.promise;
    });
    await waitFor(() => expect(mockWebSocketClient.request).toHaveBeenCalledTimes(3));
    await act(async () => {
      bInitial.resolve({ messages: [bUser], has_more: false });
      await bInitial.promise;
    });

    readinessBySession.set("sess-a", aReentryReadiness.promise);
    rerender({ activeSessionId: "sess-a" });
    await act(async () => {
      aReentryReadiness.resolve();
      await aReentryReadiness.promise;
    });
    await waitFor(() => expect(mockWebSocketClient.request).toHaveBeenCalledTimes(4));
    await act(async () => {
      aReentry.resolve({ messages: [aNewUser], has_more: false });
      await aReentry.promise;
    });
    await waitFor(() => expect(result.current.historyStatus).toBe("ready"));

    await act(async () => {
      aRetry.reject(new Error("obsolete retry failed"));
      await aRetry.promise.catch(() => undefined);
    });

    expect(result.current.historyStatus).toBe("ready");
    expect(result.current.historyError).toBeNull();
    expect((mockState.messages.bySession as Record<string, Message[]>)["sess-a"]).toEqual([
      aNewUser,
    ]);
    unmount();
  });

  it("forces a fresh message snapshot when Retry follows a failed refresh", async () => {
    const readiness = Promise.resolve();
    const initial = deferred<{ messages: Message[]; has_more: boolean }>();
    const failedRefresh = deferred<{ messages: Message[]; has_more: boolean }>();
    const retried = deferred<{ messages: Message[]; has_more: boolean }>();
    const oldUser = makeMessage({ id: "old-user", session_id: sessionId("sess-1") });
    const newUser = makeMessage({ id: "new-user", session_id: sessionId("sess-1") });
    configureSession("sess-1", "RUNNING", [oldUser]);
    mockState.mergeMessages.mockImplementation((id, messages, metadata) => {
      (mockState.messages.bySession as Record<string, Message[]>)[id] = messages;
      (
        mockState.messages.metaBySession as Record<
          string,
          (typeof mockState.messages.metaBySession)["sess-1"]
        >
      )[id] = {
        ...mockState.messages.metaBySession["sess-1"],
        ...metadata,
      };
    });
    mockWebSocketClient.getSessionSubscriptionReadiness.mockReturnValue(readiness);
    mockWebSocketClient.subscribeSessionWithReady.mockReturnValue({
      ready: readiness,
      unsubscribe: vi.fn(),
    });
    mockWebSocketClient.request
      .mockImplementationOnce(() => initial.promise)
      .mockImplementationOnce(() => failedRefresh.promise)
      .mockImplementationOnce(() => retried.promise);

    const { result, rerender, unmount } = renderHook(() => useSessionMessages("sess-1"));
    await waitFor(() => expect(mockWebSocketClient.request).toHaveBeenCalledTimes(1));
    await act(async () => {
      initial.resolve({ messages: [oldUser], has_more: false });
      await initial.promise;
    });
    await act(async () => {
      await new Promise((resolve) => window.setTimeout(resolve, 0));
    });

    (mockState.taskSessions.items as Record<string, { state: TaskSessionState }>)["sess-1"].state =
      "WAITING_FOR_INPUT";
    rerender();
    await waitFor(() => expect(mockWebSocketClient.request).toHaveBeenCalledTimes(2));
    await act(async () => {
      failedRefresh.reject(new Error("refresh failed"));
      await failedRefresh.promise.catch(() => undefined);
    });
    await waitFor(() => expect(result.current.historyStatus).toBe("unavailable"));

    await act(async () => {
      result.current.retryHistory();
      await Promise.resolve();
    });
    await waitFor(() => expect(mockWebSocketClient.request).toHaveBeenCalledTimes(3));
    await act(async () => {
      retried.resolve({ messages: [newUser], has_more: false });
      await retried.promise;
    });

    await waitFor(() => expect(result.current.historyStatus).toBe("ready"));
    expect(mockState.messages.bySession["sess-1"]).toEqual([newUser]);
    unmount();
  });
});

describe("turn loading for sessions without hydrated turns", () => {
  it("fetches and merges turns when the session has none in the store", async () => {
    mockWebSocketClient.request.mockResolvedValue({ messages: [], has_more: false });
    const readiness = deferred<void>();
    mockWebSocketClient.getSessionSubscriptionReadiness.mockReturnValue(readiness.promise);
    mockWebSocketClient.subscribeSessionWithReady.mockReturnValue({
      ready: readiness.promise,
      unsubscribe: vi.fn(),
    });
    mockListSessionTurns.mockResolvedValue({
      turns: [
        {
          id: "turn-1",
          session_id: "sess-1",
          task_id: "task-1",
          started_at: "2026-08-10T10:00:00Z",
          completed_at: "2026-08-10T10:05:00Z",
          metadata: { runtime_config_snapshot: { model: "deepseek/deepseek-v4-flash" } },
          created_at: "2026-08-10T10:00:00Z",
          updated_at: "2026-08-10T10:05:00Z",
        },
      ],
      total: 1,
    });
    mockState.turns.bySession["sess-1"] = [];

    const { unmount } = renderHook(() => useSessionMessages("sess-1"));

    await act(async () => {
      readiness.resolve();
      await readiness.promise;
    });
    // Flush the chained message/turn fetch microtasks.
    await act(async () => {});

    expect(mockListSessionTurns).toHaveBeenCalledWith("sess-1", expect.anything());
    expect(mockState.addTurn).toHaveBeenCalledWith(
      expect.objectContaining({
        id: "turn-1",
        metadata: { runtime_config_snapshot: { model: "deepseek/deepseek-v4-flash" } },
      }),
    );
    expect(mockState.markTurnsLoaded).toHaveBeenCalledWith("sess-1");
    unmount();
  });

  it("still fetches the full history when WS-seeded turns exist but no marker", async () => {
    // WS `session.turn.*` events seed individual live turns without the full
    // history; array presence must NOT suppress the REST hydration, or older
    // messages keep resolving to `turn = null` (the reported regression).
    mockWebSocketClient.request.mockResolvedValue({ messages: [], has_more: false });
    const readiness = deferred<void>();
    mockWebSocketClient.getSessionSubscriptionReadiness.mockReturnValue(readiness.promise);
    mockWebSocketClient.subscribeSessionWithReady.mockReturnValue({
      ready: readiness.promise,
      unsubscribe: vi.fn(),
    });
    mockState.turns.bySession["sess-1"] = [{ id: "turn-live" }];
    mockListSessionTurns.mockResolvedValue({ turns: [], total: 0 });

    const { unmount } = renderHook(() => useSessionMessages("sess-1"));

    await act(async () => {
      readiness.resolve();
      await readiness.promise;
    });
    await act(async () => {});

    // The REST hydration must run despite the partial live turn (the loaded
    // marker is the gate, not array presence). At least one full fetch is
    // required; the exact count is environment-dependent (multiple message
    // fetch paths race at mount), and single-flight semantics are pinned in
    // use-session-turns-hydration.test.ts.
    expect(mockListSessionTurns).toHaveBeenCalled();
    unmount();
  });

  it("refreshes the turn snapshot for the current subscription generation", async () => {
    mockWebSocketClient.request.mockResolvedValue({ messages: [], has_more: false });
    const readiness = deferred<void>();
    mockWebSocketClient.getSessionSubscriptionReadiness.mockReturnValue(readiness.promise);
    mockWebSocketClient.subscribeSessionWithReady.mockReturnValue({
      ready: readiness.promise,
      unsubscribe: vi.fn(),
    });
    mockState.turns.loadedBySession["sess-1"] = true;

    const { unmount } = renderHook(() => useSessionMessages("sess-1"));

    await act(async () => {
      readiness.resolve();
      await readiness.promise;
    });
    await act(async () => {});

    expect(mockListSessionTurns).toHaveBeenCalledWith("sess-1", expect.anything());
    unmount();
  });
});

describe("deduplicated message request baselines", () => {
  it("uses the first caller's cache baseline after that caller leaves", async () => {
    const readiness = deferred<void>();
    const response = deferred<{ messages: Message[]; has_more: boolean }>();
    mockWebSocketClient.getSessionSubscriptionReadiness.mockReturnValue(readiness.promise);
    mockWebSocketClient.subscribeSessionWithReady.mockReturnValue({
      ready: readiness.promise,
      unsubscribe: vi.fn(),
    });
    mockWebSocketClient.request.mockReturnValue(response.promise);

    const staleOldest = makeMessage({
      id: "stale-1",
      created_at: WINDOW_TEST_TIMESTAMP,
    });
    const staleNewest = makeMessage({
      id: "stale-2",
      created_at: "2026-08-30T09:01:00Z",
    });
    const liveDuringFetch = makeMessage({
      id: "live-5",
      author_type: "agent",
      created_at: "2026-08-30T09:05:00Z",
    });
    mockState.messages.bySession["sess-1"] = [staleOldest, staleNewest];
    mockState.mergeMessages.mockImplementation((_sessionId, messages) => {
      mockState.messages.bySession["sess-1"] = messages;
    });

    const first = renderHook(() => useSessionMessages("sess-1"));
    await act(async () => {
      readiness.resolve();
      await readiness.promise;
    });
    expect(mockWebSocketClient.request).toHaveBeenCalledTimes(1);

    mockState.messages.bySession["sess-1"] = [staleOldest, staleNewest, liveDuringFetch];
    const second = renderHook(() => useSessionMessages("sess-1"));
    await act(async () => {
      await readiness.promise;
    });
    first.unmount();

    const fetchedOldest = makeMessage({
      id: "fetched-3",
      author_type: "agent",
      created_at: "2026-08-30T09:03:00Z",
    });
    const fetchedNewest = makeMessage({
      id: "fetched-4",
      author_type: "agent",
      created_at: "2026-08-30T09:04:00Z",
    });
    await act(async () => {
      response.resolve({ messages: [fetchedNewest, fetchedOldest], has_more: true });
      await response.promise;
      await Promise.resolve();
    });

    expect(mockState.mergeMessages).toHaveBeenLastCalledWith(
      "sess-1",
      [fetchedOldest, fetchedNewest, liveDuringFetch],
      { historyInitialized: true, hasMore: true, oldestCursor: "fetched-3" },
    );
    expect(mockWebSocketClient.request).toHaveBeenCalledTimes(1);
    second.unmount();
  });
});

function countBackfillRequests() {
  return mockWebSocketClient.request.mock.calls.filter(([action]) => action === MESSAGE_LIST_ACTION)
    .length;
}

async function renderRunningBackfillRead() {
  vi.useFakeTimers();
  vi.spyOn(document, "visibilityState", "get").mockReturnValue("visible");
  mockState.turns.activeBySession["sess-1"] = "turn-1" as never;
  mockWebSocketClient.getSessionSubscriptionReadiness.mockReturnValue(Promise.resolve());
  mockWebSocketClient.subscribeSessionWithReady.mockReturnValue({
    ready: Promise.resolve(),
    unsubscribe: vi.fn(),
  });
  mockState.mergeMessages.mockImplementation((id: string, messages: Message[]) => {
    (mockState.messages.bySession as Record<string, Message[]>)[id] = messages;
  });
  const hook = renderHook(() => useSessionMessages("sess-1"));
  await act(async () => {
    await Promise.resolve();
    await Promise.resolve();
    await Promise.resolve();
  });
  return hook;
}

function backfillRepairLogs(spy: { mock: { calls: Array<Array<unknown>> } }): string[] {
  return spy.mock.calls
    .map((call) => String(call[0]))
    .filter((line) => line.includes("running backfill repaired"));
}

describe("running message backfill visibility", () => {
  function messageListCalls() {
    return mockWebSocketClient.request.mock.calls.filter(
      ([action]) => action === MESSAGE_LIST_ACTION,
    ).length;
  }

  async function renderRunningSession() {
    vi.useFakeTimers();
    mockState.turns.activeBySession["sess-1"] = "turn-1" as never;
    mockWebSocketClient.getSessionSubscriptionReadiness.mockReturnValue(Promise.resolve());
    mockWebSocketClient.subscribeSessionWithReady.mockReturnValue({
      ready: Promise.resolve(),
      unsubscribe: vi.fn(),
    });
    const hook = renderHook(() => useSessionMessages("sess-1"));
    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    });
    return hook;
  }

  function setVisibility(state: DocumentVisibilityState) {
    vi.spyOn(document, "visibilityState", "get").mockReturnValue(state);
  }

  it("refreshes a running session on the 30-second interval while the document is visible", async () => {
    setVisibility("visible");
    const { unmount } = await renderRunningSession();
    const before = messageListCalls();

    await act(async () => {
      await vi.advanceTimersByTimeAsync(29_999);
    });
    expect(messageListCalls() - before).toBe(1);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1);
    });
    expect(messageListCalls() - before).toBe(2);
    unmount();
  });

  it("skips the running refresh while the document is hidden", async () => {
    setVisibility("hidden");
    const { unmount } = await renderRunningSession();
    const before = messageListCalls();

    await act(async () => {
      await vi.advanceTimersByTimeAsync(60_000);
    });

    expect(messageListCalls() - before).toBe(0);
    unmount();
  });

  it("performs one foreground recovery on return and resumes the 30-second backfill", async () => {
    setVisibility("visible");
    const { unmount } = await renderRunningSession();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1_200);
    });
    const baseline = messageListCalls();

    setVisibility("hidden");
    await act(async () => {
      await vi.advanceTimersByTimeAsync(60_000);
    });
    expect(messageListCalls()).toBe(baseline);

    setVisibility("visible");
    await act(async () => {
      document.dispatchEvent(new Event("visibilitychange"));
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(messageListCalls()).toBe(baseline + 1);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(30_000);
    });
    expect(messageListCalls()).toBe(baseline + 2);
    unmount();
  });
});

// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-005.2
it("logs one content-free diagnostic when a periodic read adds a message", async () => {
  const debugSpy = vi.spyOn(console, "debug").mockImplementation(() => {});
  mockWebSocketClient.request.mockResolvedValue({ messages: [], has_more: false });
  const existing = makeMessage({
    id: "existing",
    content: "existing content",
    created_at: REPAIR_BASE_TIMESTAMP,
  });
  mockState.messages.bySession["sess-1"] = [existing];
  const { unmount } = await renderRunningBackfillRead();
  await act(async () => {
    await vi.advanceTimersByTimeAsync(1_200);
  });
  debugSpy.mockClear();

  const added = makeMessage({
    id: "repaired-added",
    content: "SECRET_REPAIRED_CONTENT",
    created_at: REPAIR_UPDATED_TIMESTAMP,
  });
  mockWebSocketClient.request.mockResolvedValue({ messages: [added, existing], has_more: false });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(28_800);
  });

  const logs = backfillRepairLogs(debugSpy);
  expect(logs).toHaveLength(1);
  expect(logs[0]).toContain("sessionId=sess-1");
  expect(logs[0]).toContain("added=1");
  expect(logs[0]).toContain("replaced=0");
  expect(logs[0]).not.toContain("SECRET_REPAIRED_CONTENT");
  unmount();
});

// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-005.2
it("logs a replacement when a periodic read updates a stale cached message", async () => {
  const debugSpy = vi.spyOn(console, "debug").mockImplementation(() => {});
  mockWebSocketClient.request.mockResolvedValue({ messages: [], has_more: false });
  const stale = makeMessage({
    id: "stale-message",
    content: "old content",
    updated_at: REPAIR_BASE_TIMESTAMP,
    created_at: REPAIR_BASE_TIMESTAMP,
  });
  mockState.messages.bySession["sess-1"] = [stale];
  const { unmount } = await renderRunningBackfillRead();
  await act(async () => {
    await vi.advanceTimersByTimeAsync(1_200);
  });
  debugSpy.mockClear();

  const refreshed = makeMessage({
    id: "stale-message",
    content: "SECRET_REFRESHED_CONTENT",
    updated_at: REPAIR_UPDATED_TIMESTAMP,
    created_at: REPAIR_BASE_TIMESTAMP,
  });
  mockWebSocketClient.request.mockResolvedValue({
    messages: [refreshed],
    has_more: false,
  });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(28_800);
  });

  const logs = backfillRepairLogs(debugSpy);
  expect(logs).toHaveLength(1);
  expect(logs[0]).toContain("added=0");
  expect(logs[0]).toContain("replaced=1");
  expect(logs[0]).not.toContain("SECRET_REFRESHED_CONTENT");
  unmount();
});

// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-005.2
it("does not count a message delivered by the socket during the read as a repair", async () => {
  const debugSpy = vi.spyOn(console, "debug").mockImplementation(() => {});
  mockWebSocketClient.request.mockResolvedValue({ messages: [], has_more: false });
  const existing = makeMessage({
    id: "existing",
    content: "existing content",
    created_at: REPAIR_BASE_TIMESTAMP,
  });
  mockState.messages.bySession["sess-1"] = [existing];
  const { unmount } = await renderRunningBackfillRead();
  await act(async () => {
    await vi.advanceTimersByTimeAsync(1_200);
  });
  debugSpy.mockClear();

  const pending = deferred<{ messages: Message[]; has_more: boolean }>();
  mockWebSocketClient.request.mockReturnValueOnce(pending.promise);
  await act(async () => {
    await vi.advanceTimersByTimeAsync(28_800);
  });
  expect(countBackfillRequests()).toBeGreaterThan(0);

  const live = makeMessage({
    id: "live-during-read",
    content: "SECRET_LIVE_CONTENT",
    created_at: REPAIR_UPDATED_TIMESTAMP,
  });
  mockState.messages.bySession["sess-1"] = [existing, live];
  await act(async () => {
    pending.resolve({ messages: [existing, live], has_more: false });
    await Promise.resolve();
    await Promise.resolve();
  });

  expect(backfillRepairLogs(debugSpy)).toHaveLength(0);
  unmount();
});

describe("panel-scoped session detail demand", () => {
  it("reconciles on each activation even while another panel keeps the subscription ready", async () => {
    const cached = makeMessage({ id: "cached-visible-session" });
    const lateTool = makeMessage({ id: "late-child-tool", type: "tool_call" });
    configureSession("sess-1", "WAITING_FOR_INPUT", [cached]);
    const unsubscribe = vi.fn();
    const ready = Promise.resolve();
    mockWebSocketClient.getSessionSubscriptionReadiness.mockReturnValue(ready);
    mockWebSocketClient.subscribeSessionWithReady.mockReturnValue({
      ready,
      unsubscribe,
    });
    mockWebSocketClient.request.mockResolvedValue({ messages: [cached], has_more: false });

    const { result, rerender } = renderHook(
      ({ detailActive }: { detailActive: boolean }) =>
        useSessionMessages("sess-1", { detailActive }),
      { initialProps: { detailActive: false } },
    );

    expect(result.current.messages).toEqual([cached]);
    expect(mockWebSocketClient.subscribeSessionWithReady).not.toHaveBeenCalled();
    expect(mockWebSocketClient.registerCoreSessionRecovery).not.toHaveBeenCalled();
    expect(mockWebSocketClient.request).not.toHaveBeenCalled();
    expect(mockListSessionTurns).not.toHaveBeenCalled();

    rerender({ detailActive: true });
    await waitFor(() => expect(mockWebSocketClient.request).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(mockListSessionTurns).toHaveBeenCalledTimes(1));
    expect(mockWebSocketClient.subscribeSessionWithReady).toHaveBeenCalledTimes(1);
    expect(result.current.messages).toEqual([cached]);

    rerender({ detailActive: false });
    expect(unsubscribe).toHaveBeenCalledTimes(1);
    expect(mockWebSocketClient.request).toHaveBeenCalledTimes(1);
    expect(result.current.messages).toEqual([cached]);

    mockWebSocketClient.request.mockResolvedValue({
      messages: [lateTool, cached],
      has_more: false,
    });
    rerender({ detailActive: true });
    await waitFor(() => expect(mockWebSocketClient.request).toHaveBeenCalledTimes(2));
    await waitFor(() =>
      expect(mockState.mergeMessages).toHaveBeenCalledWith(
        "sess-1",
        expect.arrayContaining([lateTool]),
        expect.anything(),
      ),
    );
  });
});
