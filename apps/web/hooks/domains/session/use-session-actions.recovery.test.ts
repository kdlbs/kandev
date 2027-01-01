import { describe, it, expect, vi, beforeEach } from "vitest";
import { act, renderHook } from "@testing-library/react";
import { useSessionActions } from "./use-session-actions";
import { WebSocketRequestError, WebSocketRequestTimeoutError } from "@/lib/ws/client";
import { ApiError } from "@/lib/api/client";
import { getSessionShutdownStore } from "@/lib/session/session-shutdown-state";

const mockToast = vi.fn();
const mockUpdateToast = vi.fn();
const mockDismissToast = vi.fn();
const toastDismissHandlers = new Map<string, () => void>();
let toastSequence = 0;

type ToastMockInput = { onDismiss?: () => void } | undefined;

function resetToastMocks() {
  toastSequence = 0;
  toastDismissHandlers.clear();
  mockToast.mockReset();
  mockUpdateToast.mockReset();
  mockDismissToast.mockReset();
  mockToast.mockImplementation((input?: ToastMockInput) => {
    const id = `toast-${++toastSequence}`;
    if (input?.onDismiss) toastDismissHandlers.set(id, input.onDismiss);
    return id;
  });
  mockUpdateToast.mockImplementation((id: string, input?: ToastMockInput) => {
    if (input?.onDismiss) toastDismissHandlers.set(id, input.onDismiss);
  });
  mockDismissToast.mockImplementation((id: string) => {
    const onDismiss = toastDismissHandlers.get(id);
    toastDismissHandlers.delete(id);
    onDismiss?.();
  });
}

const mockRequest = vi.fn();
const mockListTaskSessions = vi.hoisted(() => vi.fn());
const mockDeleteTask = vi.hoisted(() => vi.fn());
const mockRemoveTaskSession = vi.fn();
const mockRemoveQuickChatSession = vi.fn();
let mockConnected = true;
const mockStoreApi = { getState: () => mockState };
let mockState: Record<string, unknown> = {};

function resetSessionActionMocks() {
  vi.clearAllMocks();
  resetToastMocks();
  getSessionShutdownStore(mockStoreApi).setState({}, true);
  mockConnected = true;
  mockRequest.mockReset().mockResolvedValue(undefined);
  mockListTaskSessions.mockReset();
  mockDeleteTask.mockResolvedValue(undefined);
  mockState = {
    tasks: { activeTaskId: "t1", activeSessionId: null },
    kanban: { tasks: [] },
    kanbanMulti: { snapshots: {} },
    taskRemoval: { navigationRevision: 0 },
    taskSessions: { items: {} },
    taskSessionsByTask: {
      itemsByTaskId: {
        t1: [
          {
            id: "s1",
            task_id: "t1",
            state: "RUNNING",
            queue_incarnation_id: "inc-1",
            agent_execution_id: "exec-1",
          },
        ],
      },
    },
    quickChat: { sessions: [] },
    workflowSessionFocus: { request: null, intent: null },
    connection: { status: "connected" },
    setActiveSession: vi.fn(),
    setActiveSessionAuto: vi.fn(),
    removeTaskSession: mockRemoveTaskSession,
  };
}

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
vi.mock("@/lib/api/domains/kanban-api", () => ({
  deleteTask: mockDeleteTask,
  deleteTaskAfterUserAction: mockDeleteTask,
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
const SESSION_STATUS = "task.session.status";
const SESSION_DELETE = "session.delete";

function shutdownPayload(incarnation = "inc-1", executionId = "exec-1") {
  return {
    session_id: "s1",
    expected_queue_incarnation_id: incarnation,
    expected_agent_execution_id: executionId,
  };
}

function setShutdownSession(state = "RUNNING", incarnation = "inc-1", executionId = "exec-1") {
  mockState.taskSessionsByTask = {
    itemsByTaskId: {
      t1: [
        {
          id: "s1",
          task_id: "t1",
          state,
          queue_incarnation_id: incarnation,
          agent_execution_id: executionId,
        },
      ],
    },
  };
}

function unconfirmedError(extra: Record<string, unknown> = {}) {
  return new WebSocketRequestError(
    "Could not confirm session shutdown",
    "SESSION_SHUTDOWN_UNCONFIRMED",
    { kind: "shutdown_unconfirmed", ...extra },
  );
}

function renderShutdownActions() {
  return renderHook(() => useSessionActions({ sessionId: "s1", taskId: "t1" }));
}

function changedRow(executionId = "exec-new") {
  return {
    sessions: [
      {
        id: "s1",
        task_id: "t1",
        state: "RUNNING",
        queue_incarnation_id: "inc-1",
        agent_execution_id: executionId,
      },
    ],
    total: 1,
  };
}

describe("session tab deletion feedback", () => {
  beforeEach(resetSessionActionMocks);

  it("only toasts a failed tab deletion and clears the error on retry", async () => {
    setShutdownSession("WAITING_FOR_INPUT");
    mockRequest.mockRejectedValueOnce(unconfirmedError()).mockResolvedValueOnce(undefined);
    const { result } = renderShutdownActions();
    await act(async () => {
      expect(await result.current.remove({ feedback: "tab" })).toBe(false);
    });
    expect(mockToast).toHaveBeenCalledTimes(1);
    expect(mockToast).toHaveBeenCalledWith(
      expect.objectContaining({ variant: "error", action: expect.any(Object) }),
    );
    await act(async () => {
      expect(await result.current.retryShutdown()).toBe(true);
    });
    expect(mockDismissToast).toHaveBeenCalledWith("toast-1");
    expect(mockToast).toHaveBeenCalledTimes(1);
    expect(result.current.shutdownFeedback).toBeUndefined();
  });
});

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4, AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.5
describe("useSessionActions finished shutdown failure recovery", () => {
  beforeEach(resetSessionActionMocks);

  it("allows a fresh stop with current identity after an inline delete refusal", async () => {
    setShutdownSession("WAITING_FOR_INPUT", "inc-old", "exec-old");
    mockRequest.mockRejectedValueOnce(
      new WebSocketRequestError("Session is running", "CONFLICT", { kind: "ineligible" }),
    );
    const { result } = renderShutdownActions();
    await act(async () => {
      expect(await result.current.remove({ feedback: "inline" })).toBe(false);
    });
    expect(result.current.shutdownFeedback).toMatchObject({
      phase: "failed",
      reason: "ineligible",
      retryable: false,
    });
    expect(result.current.isBlocked).toBe(false);
    setShutdownSession("RUNNING", "inc-new", "exec-new");
    mockRequest.mockResolvedValueOnce(undefined);
    await act(async () => {
      expect(await result.current.stop({ feedback: "inline" })).toBe(true);
    });
    expect(mockRequest.mock.calls.map(([action]) => action)).toEqual([
      SESSION_DELETE,
      SESSION_STOP,
    ]);
    expect(mockRequest.mock.calls[1]).toEqual([
      SESSION_STOP,
      shutdownPayload("inc-new", "exec-new"),
      15000,
    ]);
    expect(result.current.shutdownFeedback).toBeUndefined();
  });

  it("allows a fresh stop after the failed toast is dismissed without replaying Retry", async () => {
    setShutdownSession("RUNNING", "inc-old", "exec-old");
    mockRequest.mockRejectedValueOnce(unconfirmedError());
    const { result } = renderShutdownActions();
    await act(async () => {
      expect(await result.current.stop({ feedback: "toast" })).toBe(false);
    });
    expect(result.current.shutdownFeedback).toMatchObject({
      phase: "failed",
      reason: "unconfirmed",
      toastId: "toast-1",
    });
    expect(result.current.isBlocked).toBe(false);
    act(() => {
      mockDismissToast("toast-1");
    });
    expect(result.current.shutdownFeedback).toBeUndefined();
    await act(async () => {
      expect(await result.current.retryShutdown({ feedback: "toast" })).toBe(false);
    });
    expect(mockRequest).toHaveBeenCalledTimes(1);
    setShutdownSession("WAITING_FOR_INPUT", "inc-new", "exec-new");
    mockRequest.mockResolvedValueOnce(undefined);
    await act(async () => {
      expect(await result.current.stop({ feedback: "toast" })).toBe(true);
    });
    expect(mockRequest).toHaveBeenCalledTimes(2);
    expect(mockRequest.mock.calls[1]).toEqual([
      SESSION_STOP,
      shutdownPayload("inc-new", "exec-new"),
      15000,
    ]);
  });

  it("allows a fresh stop after the failed toast expires", async () => {
    setShutdownSession("RUNNING", "inc-old", "exec-old");
    mockRequest.mockRejectedValueOnce(unconfirmedError());
    const { result } = renderShutdownActions();
    await act(async () => {
      expect(await result.current.stop({ feedback: "toast" })).toBe(false);
    });
    const failureInput = mockUpdateToast.mock.calls.findLast(
      ([, input]) => input && typeof input === "object" && input.variant === "error",
    )?.[1] as { onDismiss?: () => void } | undefined;
    expect(failureInput?.onDismiss).toBeTypeOf("function");
    act(() => {
      failureInput?.onDismiss?.();
    });
    expect(result.current.shutdownFeedback).toBeUndefined();
    await act(async () => {
      expect(await result.current.retryShutdown({ feedback: "toast" })).toBe(false);
    });
    expect(mockRequest).toHaveBeenCalledTimes(1);
    setShutdownSession("WAITING_FOR_INPUT", "inc-new", "exec-new");
    mockRequest.mockResolvedValueOnce(undefined);
    await act(async () => {
      expect(await result.current.stop({ feedback: "toast" })).toBe(true);
    });
    expect(mockRequest).toHaveBeenCalledTimes(2);
    expect(mockRequest.mock.calls[1]).toEqual([
      SESSION_STOP,
      shutdownPayload("inc-new", "exec-new"),
      15000,
    ]);
  });
});

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.3, AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.5
// eslint-disable-next-line max-lines-per-function -- related pending/offline/visible-toast refresh cases share one harness.
describe("useSessionActions refresh keeps pending checking and offline toast reachable", () => {
  beforeEach(resetSessionActionMocks);

  it("replaces a dismissed toast when Refresh remains checking pending", async () => {
    setShutdownSession("RUNNING");
    mockRequest.mockRejectedValueOnce(new WebSocketRequestTimeoutError(SESSION_STOP));
    mockListTaskSessions.mockResolvedValueOnce(changedRow("exec-1"));
    mockRequest.mockResolvedValueOnce({
      session_id: "s1",
      state: "RUNNING",
      shutdown_pending: true,
    });
    const { result } = renderShutdownActions();
    await act(async () => {
      expect(await result.current.stop({ feedback: "toast" })).toBe(false);
    });
    expect(result.current.shutdownFeedback).toMatchObject({
      phase: "checking",
      reason: "pending",
      canRefresh: true,
      toastId: "toast-1",
    });
    mockListTaskSessions.mockResolvedValueOnce(changedRow("exec-1"));
    mockRequest.mockResolvedValueOnce({
      session_id: "s1",
      state: "RUNNING",
      shutdown_pending: true,
    });
    let refreshing!: Promise<boolean>;
    act(() => {
      refreshing = result.current.refreshShutdown();
      mockDismissToast("toast-1");
    });
    await act(async () => {
      expect(await refreshing).toBe(false);
    });
    expect(result.current.shutdownFeedback).toMatchObject({
      phase: "checking",
      reason: "pending",
      canRefresh: true,
      toastId: "toast-2",
    });
    expect(mockToast).toHaveBeenCalledTimes(2);
    expect(mockUpdateToast.mock.calls.filter(([id]) => id === "toast-2").at(-1)?.[1]).toMatchObject(
      { action: expect.objectContaining({ label: "Refresh" }) },
    );
  });

  it("dismisses a visible checking toast when menu Refresh confirms", async () => {
    setShutdownSession("RUNNING");
    mockRequest.mockRejectedValueOnce(new WebSocketRequestTimeoutError(SESSION_STOP));
    mockListTaskSessions.mockResolvedValueOnce(changedRow("exec-1"));
    mockRequest.mockResolvedValueOnce({
      session_id: "s1",
      state: "RUNNING",
      shutdown_pending: true,
    });
    const { result } = renderShutdownActions();
    await act(async () => {
      expect(await result.current.stop({ feedback: "toast" })).toBe(false);
    });
    expect(result.current.shutdownFeedback).toMatchObject({
      phase: "checking",
      reason: "pending",
      toastId: "toast-1",
    });
    mockDismissToast.mockClear();
    mockListTaskSessions.mockResolvedValueOnce(changedRow("exec-1"));
    mockRequest.mockResolvedValueOnce({
      session_id: "s1",
      state: "CANCELLED",
      shutdown_confirmed: true,
    });
    await act(async () => {
      expect(await result.current.refreshShutdown()).toBe(true);
    });
    expect(mockDismissToast).toHaveBeenCalledWith("toast-1");
    expect(mockDismissToast).toHaveBeenCalledWith("toast-2");
    expect(result.current.shutdownFeedback).toBeUndefined();
    expect(mockRequest.mock.calls.map(([action]) => action)).toEqual([
      SESSION_STOP,
      SESSION_STATUS,
      SESSION_STATUS,
    ]);
  });

  it("replaces a dismissed toast when Refresh remains offline", async () => {
    setShutdownSession("FAILED");
    mockState.connection = { status: "disconnected" };
    mockRequest.mockRejectedValueOnce(new WebSocketRequestTimeoutError("session.delete"));
    mockListTaskSessions.mockRejectedValueOnce(new Error("offline"));
    const { result } = renderShutdownActions();
    await act(async () => {
      expect(await result.current.remove({ feedback: "toast" })).toBe(false);
    });
    expect(result.current.shutdownFeedback).toMatchObject({
      phase: "checking",
      reason: "offline",
      canRefresh: true,
      toastId: "toast-1",
    });
    mockListTaskSessions.mockRejectedValueOnce(new Error("offline"));
    let refreshing!: Promise<boolean>;
    act(() => {
      refreshing = result.current.refreshShutdown();
      mockDismissToast("toast-1");
    });
    await act(async () => {
      expect(await refreshing).toBe(false);
    });
    expect(result.current.shutdownFeedback).toMatchObject({
      phase: "checking",
      reason: "offline",
      canRefresh: true,
      toastId: "toast-2",
    });
    expect(mockToast).toHaveBeenCalledTimes(2);
    expect(mockUpdateToast.mock.calls.filter(([id]) => id === "toast-2").at(-1)?.[1]).toMatchObject(
      { action: expect.objectContaining({ label: "Refresh" }) },
    );
  });
});

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4, AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.5
describe("useSessionActions inconclusive membership recovery", () => {
  beforeEach(resetSessionActionMocks);

  it("blocks fresh mutations and preserves Refresh after the failure toast is dismissed", async () => {
    setShutdownSession("RUNNING");
    mockRequest.mockRejectedValueOnce(new WebSocketRequestTimeoutError(SESSION_STOP));
    mockListTaskSessions.mockRejectedValueOnce(new ApiError("unavailable", 503, null));
    const { result } = renderShutdownActions();
    await act(async () => {
      expect(await result.current.stop({ feedback: "toast" })).toBe(false);
    });
    expect(result.current.shutdownFeedback).toMatchObject({
      phase: "failed",
      reason: "checking_failed",
      retryable: false,
      canRefresh: true,
      toastId: "toast-1",
    });
    expect(result.current.isBlocked).toBe(true);
    act(() => {
      mockDismissToast("toast-1");
    });
    expect(result.current.shutdownFeedback).toMatchObject({
      phase: "failed",
      reason: "checking_failed",
      canRefresh: true,
    });
    expect(result.current.shutdownFeedback?.toastId).toBeUndefined();
    expect(result.current.isBlocked).toBe(true);
    await act(async () => {
      expect(await result.current.stop({ feedback: "inline" })).toBe(false);
      expect(await result.current.remove({ feedback: "inline" })).toBe(false);
      expect(await result.current.restart()).toBe(false);
    });
    expect(mockRequest).toHaveBeenCalledTimes(1);
    mockListTaskSessions.mockResolvedValueOnce(changedRow("exec-1"));
    mockRequest.mockResolvedValueOnce({
      session_id: "s1",
      state: "CANCELLED",
      shutdown_confirmed: true,
    });
    await act(async () => {
      expect(await result.current.refreshShutdown()).toBe(true);
    });
    expect(result.current.shutdownFeedback).toBeUndefined();
    expect(result.current.isBlocked).toBe(false);
    expect(mockRequest.mock.calls.map(([action]) => action)).toEqual([
      SESSION_STOP,
      "task.session.status",
    ]);
  });
});

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.3, AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.5
describe("useSessionActions refresh keeps changed guidance reachable", () => {
  beforeEach(resetSessionActionMocks);

  it("replaces a dismissed toast when Refresh sees a changed target", async () => {
    setShutdownSession("RUNNING", "inc-1", "exec-old");
    mockRequest.mockRejectedValueOnce(
      new WebSocketRequestError("Session changed", "CONFLICT", { kind: "changed" }),
    );
    const { result } = renderShutdownActions();
    await act(async () => {
      expect(await result.current.stop({ feedback: "toast" })).toBe(false);
    });
    expect(result.current.shutdownFeedback).toMatchObject({
      phase: "failed",
      reason: "changed",
      canRefresh: true,
      toastId: "toast-1",
    });
    mockListTaskSessions.mockResolvedValueOnce(changedRow());
    let refreshing!: Promise<boolean>;
    act(() => {
      refreshing = result.current.refreshShutdown();
      mockDismissToast("toast-1");
    });
    await act(async () => {
      expect(await refreshing).toBe(false);
    });
    expect(result.current.shutdownFeedback).toMatchObject({
      phase: "failed",
      reason: "changed",
      canRefresh: true,
      toastId: "toast-2",
    });
    expect(mockToast).toHaveBeenCalledTimes(2);
    expect(mockUpdateToast.mock.calls.filter(([id]) => id === "toast-2").at(-1)?.[1]).toMatchObject(
      { action: expect.objectContaining({ label: "Refresh" }) },
    );
    expect(mockRequest).toHaveBeenCalledTimes(1);
  });

  it("keeps inline changed guidance refreshable without a toast", async () => {
    setShutdownSession("RUNNING", "inc-1", "exec-old");
    mockRequest.mockRejectedValueOnce(
      new WebSocketRequestError("Session changed", "CONFLICT", { kind: "changed" }),
    );
    const { result } = renderShutdownActions();
    await act(async () => {
      expect(await result.current.stop({ feedback: "inline" })).toBe(false);
    });
    mockListTaskSessions.mockResolvedValueOnce(changedRow());
    await act(async () => {
      expect(await result.current.refreshShutdown()).toBe(false);
    });
    expect(result.current.shutdownFeedback).toMatchObject({
      phase: "failed",
      reason: "changed",
      canRefresh: true,
    });
    expect(mockToast).not.toHaveBeenCalled();
    expect(mockUpdateToast).not.toHaveBeenCalled();
    expect(mockRequest).toHaveBeenCalledTimes(1);
  });
});

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.3, AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.5
describe("useSessionActions checking dismissal allows confirmed Refresh", () => {
  beforeEach(resetSessionActionMocks);

  it("keeps checking ownership after dismissal and confirms via Refresh with one stop", async () => {
    setShutdownSession("RUNNING");
    mockRequest.mockRejectedValueOnce(new WebSocketRequestTimeoutError(SESSION_STOP));
    mockListTaskSessions.mockResolvedValueOnce(changedRow("exec-1"));
    mockRequest.mockResolvedValueOnce({
      session_id: "s1",
      state: "RUNNING",
      shutdown_pending: true,
    });
    const { result } = renderShutdownActions();
    await act(async () => {
      expect(await result.current.stop({ feedback: "toast" })).toBe(false);
    });
    expect(result.current.shutdownFeedback).toMatchObject({
      phase: "checking",
      reason: "pending",
      canRefresh: true,
      toastId: "toast-1",
    });
    act(() => {
      mockDismissToast("toast-1");
    });
    expect(result.current.shutdownFeedback).toMatchObject({
      phase: "checking",
      reason: "pending",
      canRefresh: true,
    });
    expect(result.current.shutdownFeedback?.toastId).toBeUndefined();
    expect(result.current.isBlocked).toBe(true);

    mockListTaskSessions.mockResolvedValueOnce(changedRow("exec-1"));
    mockRequest.mockResolvedValueOnce({
      session_id: "s1",
      state: "CANCELLED",
      shutdown_confirmed: true,
    });
    await act(async () => {
      expect(await result.current.refreshShutdown()).toBe(true);
    });
    expect(result.current.shutdownFeedback).toBeUndefined();
    expect(mockRequest.mock.calls.map(([action]) => action)).toEqual([
      SESSION_STOP,
      SESSION_STATUS,
      SESSION_STATUS,
    ]);
    expect(mockListTaskSessions).toHaveBeenCalledTimes(2);
    expect(mockDismissToast).toHaveBeenCalledWith("toast-2");
  });
});
