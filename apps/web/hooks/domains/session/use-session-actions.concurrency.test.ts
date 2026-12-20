import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { act, renderHook } from "@testing-library/react";
import { useSessionActions } from "./use-session-actions";
import { WebSocketRequestError, WebSocketRequestTimeoutError } from "@/lib/ws/client";
import { ApiError } from "@/lib/api/client";
import {
  clearSessionShutdownEntry,
  getSessionShutdownStore,
} from "@/lib/session/session-shutdown-state";
import {
  forgetTaskSessionMembershipProof,
  invalidateTaskSessionMembership,
  registerTaskSessionMembershipProof,
} from "@/lib/state/task-session-reads";

const mockToast = vi.fn();
const mockUpdateToast = vi.fn();
const mockDismissToast = vi.fn();
const mockRequest = vi.fn();
const mockListTaskSessions = vi.hoisted(() => vi.fn());
const mockRemoveTaskSession = vi.fn();
const mockRemoveQuickChatSession = vi.fn();
const mockConfirmRemoval = vi.hoisted(() => vi.fn());
const mockPrepareSessionRemoval = vi.hoisted(() => vi.fn(() => mockConfirmRemoval));
let mockConnected = true;
let mockState: Record<string, unknown> = {};
const mockStoreApi = { getState: () => mockState };

vi.mock("@/lib/ws/handlers/task-primary-focus", () => ({
  prepareSessionRemoval: mockPrepareSessionRemoval,
}));
vi.mock("@/components/toast-provider", () => ({
  useToast: () => ({
    toast: mockToast,
    updateToast: mockUpdateToast,
    dismissToast: mockDismissToast,
  }),
}));
vi.mock("@/lib/ws/connection", () => ({
  getWebSocketClient: () => (mockConnected ? { request: mockRequest } : null),
}));
vi.mock("@/lib/api/domains/session-api", async (original) => ({
  ...(await original<typeof import("@/lib/api/domains/session-api")>()),
  listTaskSessions: mockListTaskSessions,
}));
vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: Record<string, unknown>) => unknown) =>
    selector({
      removeTaskSession: mockRemoveTaskSession,
      removeQuickChatSession: mockRemoveQuickChatSession,
    }),
  useAppStoreApi: () => mockStoreApi,
}));

const SESSION_STOP = "session.stop";
const SESSION_DELETE = "session.delete";

function deferred<T>() {
  return Promise.withResolvers<T>();
}

function row(
  state = "RUNNING",
  incarnation = "inc-1",
  executionId = "exec-1",
  updatedAt = "2026-12-16T00:00:00Z",
) {
  return {
    id: "s1",
    task_id: "t1",
    state,
    queue_incarnation_id: incarnation,
    agent_execution_id: executionId,
    updated_at: updatedAt,
  };
}

function setShutdownSession(
  state = "RUNNING",
  incarnation = "inc-1",
  executionId = "exec-1",
  updatedAt = "2026-12-16T00:00:00Z",
) {
  mockState.taskSessionsByTask = {
    itemsByTaskId: { t1: [row(state, incarnation, executionId, updatedAt)] },
  };
}

function resetMocks() {
  vi.clearAllMocks();
  vi.useRealTimers();
  getSessionShutdownStore(mockStoreApi).setState({}, true);
  mockConnected = true;
  mockRequest.mockReset();
  mockRequest.mockResolvedValue(undefined);
  mockListTaskSessions.mockReset();
  mockPrepareSessionRemoval.mockReset().mockImplementation(() => mockConfirmRemoval);
  mockState = {
    tasks: { activeTaskId: "t1", activeSessionId: null },
    taskRemoval: { navigationRevision: 0 },
    taskSessions: { items: {} },
    quickChat: { sessions: [] },
    taskSessionsByTask: { itemsByTaskId: { t1: [row()] } },
    connection: { status: "connected" },
    setTaskSessionsForTask: vi.fn(),
    removeTaskSession: mockRemoveTaskSession,
  };
}

function renderActions() {
  return renderHook(() => useSessionActions({ sessionId: "s1", taskId: "t1" }));
}

afterEach(() => {
  vi.useRealTimers();
});
beforeEach(resetMocks);

// eslint-disable-next-line max-lines-per-function -- concurrency cases share one shutdown harness.
describe("session shutdown reconciliation coordination", () => {
  it("coalesces overlapping Refresh and reconnect reads under one operation owner", async () => {
    setShutdownSession("RUNNING");
    mockRequest.mockRejectedValueOnce(new WebSocketRequestTimeoutError(SESSION_STOP));
    const membership = deferred<{ sessions: ReturnType<typeof row>[]; total: number }>();
    mockListTaskSessions.mockReturnValueOnce(membership.promise);
    const actions = renderActions();
    let stopPromise!: Promise<boolean>;
    act(() => {
      stopPromise = actions.result.current.stop({ feedback: "inline" });
    });
    await vi.waitFor(() => expect(mockListTaskSessions).toHaveBeenCalledTimes(1));
    let refreshOne!: Promise<boolean>;
    let refreshTwo!: Promise<boolean>;
    act(() => {
      refreshOne = actions.result.current.refreshShutdown();
      refreshTwo = actions.result.current.refreshShutdown();
    });
    expect(mockListTaskSessions).toHaveBeenCalledTimes(1);
    mockRequest.mockResolvedValueOnce({
      session_id: "s1",
      state: "RUNNING",
      shutdown_pending: true,
    });
    await act(async () => {
      membership.resolve({ sessions: [row("RUNNING")], total: 1 });
      await Promise.all([stopPromise, refreshOne, refreshTwo]);
    });
    expect(actions.result.current.shutdownFeedback).toMatchObject({
      phase: "checking",
      reason: "pending",
      canRefresh: true,
    });

    mockListTaskSessions.mockResolvedValueOnce({ sessions: [row("CANCELLED")], total: 1 });
    mockRequest.mockResolvedValueOnce({
      session_id: "s1",
      state: "CANCELLED",
      shutdown_confirmed: true,
    });
    await act(async () => {
      expect(await actions.result.current.refreshShutdown()).toBe(true);
    });
    expect(mockListTaskSessions).toHaveBeenCalledTimes(2);
    expect(actions.result.current.shutdownFeedback).toBeUndefined();
  });

  it("bounds a stalled membership read and keeps Refresh read-only", async () => {
    vi.useFakeTimers();
    setShutdownSession("RUNNING");
    mockRequest.mockRejectedValueOnce(new WebSocketRequestTimeoutError(SESSION_STOP));
    mockListTaskSessions.mockImplementationOnce(
      (_taskId: string, options?: { init?: { signal?: AbortSignal } }) =>
        new Promise((_resolve, reject) => {
          options?.init?.signal?.addEventListener(
            "abort",
            () => reject(new DOMException("Aborted", "AbortError")),
            { once: true },
          );
        }),
    );
    const actions = renderActions();
    let pending!: Promise<boolean>;
    await act(async () => {
      pending = actions.result.current.stop({ feedback: "inline" });
      await vi.advanceTimersByTimeAsync(15_000);
      expect(await pending).toBe(false);
    });
    expect(actions.result.current.shutdownFeedback).toMatchObject({
      phase: "failed",
      reason: "checking_failed",
      retryable: false,
      canRefresh: true,
    });
  });

  it.each([
    [new ApiError("forbidden", 403, null), "denied", false, false],
    [new ApiError("unavailable", 503, null), "checking_failed", false, true],
  ])(
    "classifies membership failure %# as read-only without mutation Retry",
    async (error, reason, retryable, canRefresh) => {
      setShutdownSession("FAILED");
      mockRequest.mockRejectedValueOnce(new WebSocketRequestTimeoutError(SESSION_DELETE));
      mockListTaskSessions.mockRejectedValueOnce(error);
      const actions = renderActions();
      await act(async () => {
        expect(await actions.result.current.remove({ feedback: "inline" })).toBe(false);
      });
      expect(actions.result.current.shutdownFeedback).toMatchObject({
        phase: "failed",
        reason,
        retryable,
        canRefresh,
      });
      expect(mockRemoveTaskSession).not.toHaveBeenCalled();
    },
  );

  it("rejects stale status evidence after a live successor execution appears", async () => {
    setShutdownSession("RUNNING");
    mockRequest.mockRejectedValueOnce(new WebSocketRequestTimeoutError(SESSION_STOP));
    mockListTaskSessions.mockResolvedValueOnce({ sessions: [row("RUNNING")], total: 1 });
    const status = deferred<Record<string, unknown>>();
    mockRequest.mockReturnValueOnce(status.promise);
    const actions = renderActions();
    let pending!: Promise<boolean>;
    act(() => {
      pending = actions.result.current.stop({ feedback: "inline" });
    });
    await vi.waitFor(() => expect(mockRequest).toHaveBeenCalledTimes(2));
    setShutdownSession("RUNNING", "inc-1", "exec-successor");
    await act(async () => {
      status.resolve({ session_id: "s1", state: "CANCELLED", shutdown_confirmed: true });
      expect(await pending).toBe(false);
    });
    expect(actions.result.current.shutdownFeedback).toMatchObject({
      phase: "failed",
      reason: "changed",
      retryable: false,
      canRefresh: true,
    });
    expect(
      (mockState.taskSessionsByTask as { itemsByTaskId: { t1: Array<{ state: string }> } })
        .itemsByTaskId.t1[0].state,
    ).toBe("RUNNING");
  });

  it("does not apply a status reply older than live state", async () => {
    setShutdownSession("CANCELLED", "inc-1", "exec-1", "2026-12-16T01:00:00Z");
    mockRequest.mockRejectedValueOnce(new WebSocketRequestTimeoutError(SESSION_STOP));
    mockListTaskSessions.mockResolvedValueOnce({
      sessions: [row("CANCELLED", "inc-1", "exec-1", "2026-12-16T01:00:00Z")],
      total: 1,
    });
    mockRequest.mockResolvedValueOnce({
      session_id: "s1",
      state: "CANCELLED",
      shutdown_confirmed: true,
      updated_at: "2026-12-16T00:59:59Z",
    });
    const actions = renderActions();
    await act(async () => {
      expect(await actions.result.current.stop({ feedback: "inline" })).toBe(false);
    });
    expect(actions.result.current.shutdownFeedback).toMatchObject({
      phase: "failed",
      reason: "checking_failed",
      retryable: false,
      canRefresh: true,
    });
  });

  it("preserves sessions added while reconciliation membership is in flight", async () => {
    const added = { ...row("WAITING_FOR_INPUT"), id: "s2" };
    setShutdownSession("WAITING_FOR_INPUT");
    mockRequest.mockRejectedValueOnce(new WebSocketRequestTimeoutError(SESSION_STOP));
    const membership = deferred<{ sessions: ReturnType<typeof row>[]; total: number }>();
    mockListTaskSessions.mockReturnValueOnce(membership.promise);
    const actions = renderActions();
    let pending!: Promise<boolean>;
    act(() => {
      pending = actions.result.current.stop({ feedback: "inline" });
    });
    await vi.waitFor(() => expect(mockListTaskSessions).toHaveBeenCalledTimes(1));
    (mockState.taskSessionsByTask as { itemsByTaskId: { t1: unknown[] } }).itemsByTaskId.t1.push(
      added,
    );
    mockRequest.mockResolvedValueOnce({
      session_id: "s1",
      state: "WAITING_FOR_INPUT",
      shutdown_confirmed: false,
    });
    await act(async () => {
      membership.resolve({ sessions: [row("WAITING_FOR_INPUT")], total: 1 });
      expect(await pending).toBe(false);
    });
    const setSessions = mockState.setTaskSessionsForTask as ReturnType<typeof vi.fn>;
    const lastCall = setSessions.mock.calls.at(-1);
    const merged = lastCall?.[1] as Array<{ id: string }>;
    expect(merged.map((item) => item.id)).toEqual(["s1", "s2"]);
    expect(lastCall?.[3]).toEqual(new Set(["s1"]));
  });

  it("refuses to publish membership or prove absence from an invalidated read", async () => {
    setShutdownSession("FAILED");
    mockRequest.mockRejectedValueOnce(new WebSocketRequestTimeoutError(SESSION_DELETE));
    const membership = deferred<{ sessions: ReturnType<typeof row>[]; total: number }>();
    mockListTaskSessions.mockReturnValueOnce(membership.promise);
    const actions = renderActions();
    let pending!: Promise<boolean>;
    act(() => {
      pending = actions.result.current.remove({ feedback: "inline" });
    });
    await vi.waitFor(() => expect(mockListTaskSessions).toHaveBeenCalledTimes(1));
    invalidateTaskSessionMembership(mockStoreApi as never, "t1");
    await act(async () => {
      membership.resolve({ sessions: [], total: 0 });
      expect(await pending).toBe(false);
    });
    expect(mockState.setTaskSessionsForTask).not.toHaveBeenCalled();
    expect(mockRemoveTaskSession).not.toHaveBeenCalled();
    expect(actions.result.current.shutdownFeedback).toMatchObject({
      phase: "failed",
      retryable: false,
      canRefresh: true,
    });
  });

  it.each([
    { sessions: [{}], total: 1 },
    { sessions: [], total: 1 },
    { sessions: [{ id: "s2", task_id: "other", state: "FAILED" }], total: 1 },
    { sessions: null, total: 1 },
  ])(
    "rejects inconclusive membership %# as read-only Refresh without removal",
    async (response) => {
      setShutdownSession("FAILED");
      mockRequest.mockRejectedValueOnce(new WebSocketRequestTimeoutError(SESSION_DELETE));
      mockListTaskSessions.mockResolvedValueOnce(response);
      const actions = renderActions();
      await act(async () => {
        expect(await actions.result.current.remove({ feedback: "inline" })).toBe(false);
      });
      expect(mockConfirmRemoval).not.toHaveBeenCalled();
      expect(mockRemoveTaskSession).not.toHaveBeenCalled();
      expect(mockState.setTaskSessionsForTask).not.toHaveBeenCalled();
      expect(actions.result.current.shutdownFeedback).toMatchObject({
        phase: "failed",
        reason: "checking_failed",
        retryable: false,
        canRefresh: true,
      });
    },
  );

  it("refuses deletion proof when publication invalidates the read generation", async () => {
    setShutdownSession("FAILED");
    mockRequest.mockRejectedValueOnce(new WebSocketRequestTimeoutError(SESSION_DELETE));
    mockListTaskSessions.mockResolvedValueOnce({ sessions: [], total: 0 });
    registerTaskSessionMembershipProof(mockStoreApi as never, "t1", "other", () => {
      invalidateTaskSessionMembership(mockStoreApi as never, "t1");
    });
    try {
      const actions = renderActions();
      await act(async () => {
        expect(await actions.result.current.remove({ feedback: "inline" })).toBe(false);
      });
      expect(mockConfirmRemoval).not.toHaveBeenCalled();
      expect(mockRemoveTaskSession).not.toHaveBeenCalled();
      expect(actions.result.current.shutdownFeedback).toMatchObject({
        phase: "failed",
        reason: "checking_failed",
        retryable: false,
        canRefresh: true,
      });
    } finally {
      forgetTaskSessionMembershipProof(mockStoreApi as never, "other");
    }
  });

  it("forwards captured identity on Retry and distinguishes empty captured incarnation", async () => {
    setShutdownSession("RUNNING", "inc-1", "exec-old");
    mockRequest.mockRejectedValueOnce(
      new WebSocketRequestError("unconfirmed", "SESSION_SHUTDOWN_UNCONFIRMED", {
        kind: "shutdown_unconfirmed",
      }),
    );
    const actions = renderActions();
    await act(async () => {
      expect(await actions.result.current.stop({ feedback: "inline" })).toBe(false);
    });
    setShutdownSession("CANCELLED", "inc-1", "");
    mockRequest.mockResolvedValueOnce(undefined);
    await act(async () => {
      expect(await actions.result.current.retryShutdown({ feedback: "inline" })).toBe(true);
    });
    expect(mockRequest.mock.calls[1]).toEqual([
      SESSION_STOP,
      {
        session_id: "s1",
        expected_queue_incarnation_id: "inc-1",
        expected_agent_execution_id: "exec-old",
      },
      15000,
    ]);

    setShutdownSession("RUNNING", "", "exec-old");
    mockRequest.mockRejectedValueOnce(
      new WebSocketRequestError("unconfirmed", "SESSION_SHUTDOWN_UNCONFIRMED", {
        kind: "shutdown_unconfirmed",
      }),
    );
    await act(async () => {
      expect(await actions.result.current.stop({ feedback: "inline" })).toBe(false);
    });
    setShutdownSession("RUNNING", "inc-populated", "exec-old");
    await act(async () => {
      expect(await actions.result.current.retryShutdown({ feedback: "inline" })).toBe(false);
    });
    expect(mockRequest).toHaveBeenCalledTimes(3);
  });

  it("rejects a stale reconciliation result after a fresh action owns the session", async () => {
    setShutdownSession("FAILED");
    mockRequest.mockRejectedValueOnce(new WebSocketRequestTimeoutError(SESSION_DELETE));
    const membership = deferred<{ sessions: ReturnType<typeof row>[]; total: number }>();
    mockListTaskSessions.mockReturnValueOnce(membership.promise);
    const actions = renderActions();
    let staleDelete!: Promise<boolean>;
    act(() => {
      staleDelete = actions.result.current.remove({ feedback: "inline" });
    });
    await vi.waitFor(() => expect(mockListTaskSessions).toHaveBeenCalledTimes(1));
    clearSessionShutdownEntry(mockStoreApi, "t1", "s1");
    const freshStop = deferred<undefined>();
    mockRequest.mockReturnValueOnce(freshStop.promise);
    let liveStop!: Promise<boolean>;
    act(() => {
      liveStop = actions.result.current.stop({ feedback: "inline" });
    });
    expect(actions.result.current.shutdownFeedback).toMatchObject({
      action: "stop",
      phase: "pending",
    });
    await act(async () => {
      membership.resolve({ sessions: [], total: 0 });
      expect(await staleDelete).toBe(false);
    });
    expect(mockPrepareSessionRemoval).toHaveBeenCalledTimes(1);
    expect(mockConfirmRemoval).not.toHaveBeenCalled();
    expect(mockRemoveTaskSession).not.toHaveBeenCalled();
    expect(actions.result.current.shutdownFeedback).toMatchObject({
      action: "stop",
      phase: "pending",
    });
    await act(async () => {
      freshStop.resolve(undefined);
      expect(await liveStop).toBe(true);
    });
    expect(actions.result.current.shutdownFeedback).toBeUndefined();
  });

  it("reuses the original delete removal completion after Refresh confirms absence", async () => {
    setShutdownSession("FAILED");
    mockRequest.mockRejectedValueOnce(new WebSocketRequestTimeoutError(SESSION_DELETE));
    mockListTaskSessions.mockRejectedValueOnce(new ApiError("unavailable", 503, null));
    const actions = renderActions();
    await act(async () => {
      expect(await actions.result.current.remove({ feedback: "inline" })).toBe(false);
    });
    expect(mockPrepareSessionRemoval).toHaveBeenCalledTimes(1);
    expect(actions.result.current.shutdownFeedback).toMatchObject({
      phase: "failed",
      reason: "checking_failed",
      retryable: false,
      canRefresh: true,
    });
    mockListTaskSessions.mockResolvedValueOnce({ sessions: [], total: 0 });
    await act(async () => {
      expect(await actions.result.current.refreshShutdown()).toBe(true);
    });
    expect(mockPrepareSessionRemoval).toHaveBeenCalledTimes(1);
    expect(mockConfirmRemoval).toHaveBeenCalledTimes(1);
    expect(mockRemoveTaskSession).not.toHaveBeenCalled();
    expect(actions.result.current.shutdownFeedback).toBeUndefined();
  });
});
