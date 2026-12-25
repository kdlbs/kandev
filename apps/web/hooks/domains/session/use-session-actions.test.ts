import { describe, it, expect, vi, beforeEach } from "vitest";
import { act, renderHook } from "@testing-library/react";
import {
  isSessionStoppable,
  isSessionDeletable,
  isSessionResumable,
  useSessionActions,
} from "./use-session-actions";
import { WebSocketRequestError, WebSocketRequestTimeoutError } from "@/lib/ws/client";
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
const mockSetActiveSession = vi.fn((taskId: string, sessionId: string) => {
  mockState.tasks = {
    ...(mockState.tasks as object),
    activeTaskId: taskId,
    activeSessionId: sessionId,
  };
});
const mockSetActiveSessionAuto = vi.fn((taskId: string, sessionId: string) => {
  mockState.tasks = {
    ...(mockState.tasks as object),
    activeTaskId: taskId,
    activeSessionId: sessionId,
  };
});
const networkErrorMessage = "network down";

let mockConnected = true;
const mockStoreApi = { getState: () => mockState };

let mockState: Record<string, unknown> = {};

/** Resets transport fakes and eligible-session state for each lifecycle scenario. */
function resetSessionActionMocks() {
  vi.clearAllMocks();
  resetToastMocks();
  getSessionShutdownStore(mockStoreApi).setState({}, true);
  mockConnected = true;
  mockRequest.mockResolvedValue(undefined);
  mockListTaskSessions.mockReset();
  mockDeleteTask.mockResolvedValue(undefined);
  mockState = {
    tasks: { activeTaskId: "t1", activeSessionId: null },
    kanban: { tasks: [] },
    kanbanMulti: { snapshots: {} },
    taskRemoval: { navigationRevision: 0 },
    taskSessions: { items: {} },
    sessionCatalogRefresh: { bySessionId: {} },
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
    setActiveSession: mockSetActiveSession,
    setActiveSessionAuto: mockSetActiveSessionAuto,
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

describe("session state predicates", () => {
  it("isSessionStoppable returns true for active states", () => {
    expect(isSessionStoppable("RUNNING")).toBe(true);
    expect(isSessionStoppable("STARTING")).toBe(true);
    expect(isSessionStoppable("WAITING_FOR_INPUT")).toBe(true);
    expect(isSessionStoppable("COMPLETED")).toBe(false);
    expect(isSessionStoppable("FAILED")).toBe(false);
  });

  it("isSessionDeletable returns false for in-flight states", () => {
    expect(isSessionDeletable("RUNNING")).toBe(false);
    expect(isSessionDeletable("STARTING")).toBe(false);
    expect(isSessionDeletable("WAITING_FOR_INPUT")).toBe(true);
    expect(isSessionDeletable("COMPLETED")).toBe(true);
    expect(isSessionDeletable("FAILED")).toBe(true);
  });

  it("isSessionResumable returns true for terminal states", () => {
    expect(isSessionResumable("COMPLETED")).toBe(true);
    expect(isSessionResumable("FAILED")).toBe(true);
    expect(isSessionResumable("CANCELLED")).toBe(true);
    expect(isSessionResumable("RUNNING")).toBe(false);
    expect(isSessionResumable("STARTING")).toBe(false);
  });
});

describe("useSessionActions", () => {
  beforeEach(resetSessionActionMocks);

  it("setPrimary dispatches session.set_primary with session id", async () => {
    const { result } = renderHook(() => useSessionActions({ sessionId: "s1", taskId: "t1" }));
    await result.current.setPrimary();
    expect(mockRequest).toHaveBeenCalledWith("session.set_primary", { session_id: "s1" }, 15000);
  });

  it("stop dispatches session.stop", async () => {
    const { result } = renderHook(() => useSessionActions({ sessionId: "s1", taskId: "t1" }));
    await result.current.stop();
    expect(mockRequest).toHaveBeenCalledWith(SESSION_STOP, shutdownPayload(), 15000);
  });

  it("resume dispatches session.launch with intent=resume and 30s timeout", async () => {
    const { result } = renderHook(() => useSessionActions({ sessionId: "s1", taskId: "t1" }));
    await result.current.resume();
    expect(mockRequest).toHaveBeenCalledWith(
      "session.launch",
      { task_id: "t1", intent: "resume", session_id: "s1" },
      30000,
    );
  });

  it("remove deletes the backing task for a Quick Chat session", async () => {
    mockState.quickChat = { sessions: [{ sessionId: "s1", taskId: "t1" }] };
    const { result } = renderHook(() => useSessionActions({ sessionId: "s1", taskId: "t1" }));

    const ok = await result.current.remove();

    expect(ok).toBe(true);
    expect(mockDeleteTask).toHaveBeenCalledWith("t1");
    expect(mockRequest).not.toHaveBeenCalled();
    expect(mockRemoveQuickChatSession).toHaveBeenCalledWith("s1");
  });

  it("actions no-op when sessionId is missing", async () => {
    const { result } = renderHook(() => useSessionActions({ sessionId: null, taskId: "t1" }));
    await result.current.setPrimary();
    await result.current.stop();
    await result.current.remove();
    expect(mockRequest).not.toHaveBeenCalled();
  });
});

describe("useSessionActions primary feedback", () => {
  beforeEach(resetSessionActionMocks);

  it("setPrimary succeeds without progress or success toasts", async () => {
    const { result } = renderHook(() => useSessionActions({ sessionId: "s1", taskId: "t1" }));

    const ok = await result.current.setPrimary();

    expect(ok).toBe(true);
    expect(mockToast).not.toHaveBeenCalled();
    expect(mockUpdateToast).not.toHaveBeenCalled();
  });

  it("setPrimary shows one error toast when the request fails", async () => {
    mockRequest.mockRejectedValueOnce(new Error(networkErrorMessage));
    const { result } = renderHook(() => useSessionActions({ sessionId: "s1", taskId: "t1" }));

    const ok = await result.current.setPrimary();

    expect(ok).toBe(false);
    expect(mockToast).toHaveBeenCalledTimes(1);
    expect(mockToast).toHaveBeenCalledWith({
      title: "Set primary failed",
      description: networkErrorMessage,
      variant: "error",
    });
    expect(mockUpdateToast).not.toHaveBeenCalled();
  });
});

const SESSION_STOP = "session.stop";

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
    {
      kind: "shutdown_unconfirmed",
      ...extra,
    },
  );
}

function renderShutdownActions() {
  return renderHook(() => useSessionActions({ sessionId: "s1", taskId: "t1" }));
}

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.5
describe("useSessionActions shutdown pending lifecycle", () => {
  beforeEach(resetSessionActionMocks);

  it("keeps the captured target identity pending and blocks conflicting actions", async () => {
    setShutdownSession();
    let finish!: () => void;
    mockRequest.mockReturnValueOnce(
      new Promise<void>((resolve) => {
        finish = resolve;
      }),
    );
    const { result } = renderShutdownActions();
    let pending!: Promise<boolean>;
    act(() => {
      pending = result.current.stop({ feedback: "inline" });
    });
    expect(result.current.isPending).toBe(true);
    expect(result.current.shutdownFeedback).toMatchObject({
      sessionId: "s1",
      taskId: "t1",
      action: "stop",
      phase: "pending",
      incarnationId: "inc-1",
      executionId: "exec-1",
      previousState: "RUNNING",
    });
    expect(mockRequest).toHaveBeenCalledWith(SESSION_STOP, shutdownPayload(), 15000);
    await act(async () => {
      expect(await result.current.stop({ feedback: "inline" })).toBe(false);
      expect(await result.current.resume()).toBe(false);
      expect(await result.current.remove({ feedback: "inline" })).toBe(false);
      expect(await result.current.restart()).toBe(false);
    });
    expect(mockRequest).toHaveBeenCalledTimes(1);
    await act(async () => {
      finish();
      expect(await pending).toBe(true);
    });
    expect(result.current.isPending).toBe(false);
    expect(result.current.shutdownFeedback).toBeUndefined();
  });

  it("retries only the original eligible target after a recoverable contradiction", async () => {
    setShutdownSession();
    mockRequest.mockRejectedValueOnce(unconfirmedError({ session_id: "s1" }));
    mockRequest.mockResolvedValueOnce(undefined);
    const { result } = renderShutdownActions();
    await act(async () => {
      expect(await result.current.stop({ feedback: "inline" })).toBe(false);
    });
    expect(result.current.shutdownFeedback).toMatchObject({
      action: "stop",
      phase: "failed",
      reason: "unconfirmed",
      retryable: true,
      incarnationId: "inc-1",
    });
    setShutdownSession("CANCELLED");
    await act(async () => {
      expect(await result.current.retryShutdown({ feedback: "inline" })).toBe(true);
    });
    expect(mockRequest).toHaveBeenCalledTimes(2);
    expect(mockRequest.mock.calls[1]).toEqual([SESSION_STOP, shutdownPayload(), 15000]);
    expect(result.current.shutdownFeedback).toBeUndefined();
  });

  it("retries same-owner stop with the captured execution identity", async () => {
    setShutdownSession("RUNNING", "inc-1", "exec-old");
    mockRequest.mockRejectedValueOnce(unconfirmedError());
    mockRequest.mockResolvedValueOnce(undefined);
    const { result } = renderShutdownActions();
    await act(async () => {
      expect(await result.current.stop({ feedback: "inline" })).toBe(false);
    });
    setShutdownSession("CANCELLED", "inc-1", "exec-old");
    await act(async () => {
      expect(await result.current.retryShutdown({ feedback: "inline" })).toBe(true);
    });
    expect(mockRequest).toHaveBeenCalledTimes(2);
    expect(mockRequest.mock.calls[1]).toEqual([
      SESSION_STOP,
      shutdownPayload("inc-1", "exec-old"),
      15000,
    ]);
    expect(mockDismissToast).not.toHaveBeenCalled();
    expect(result.current.shutdownFeedback).toBeUndefined();
  });
});

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4
describe("useSessionActions shutdown retry guards", () => {
  beforeEach(resetSessionActionMocks);

  it("refuses retry when the target incarnation changed or permission is denied", async () => {
    setShutdownSession();
    mockRequest.mockRejectedValueOnce(unconfirmedError());
    const { result } = renderShutdownActions();
    await act(async () => {
      expect(await result.current.stop({ feedback: "inline" })).toBe(false);
    });
    setShutdownSession("RUNNING", "inc-2");
    await act(async () => {
      expect(await result.current.retryShutdown({ feedback: "inline" })).toBe(false);
    });
    expect(mockRequest).toHaveBeenCalledTimes(1);
    expect(result.current.shutdownFeedback).toBeUndefined();
    mockRequest.mockRejectedValueOnce(
      new WebSocketRequestError("Session control permission required", "FORBIDDEN", {
        session_id: "s1",
      }),
    );
    await act(async () => {
      expect(await result.current.stop({ feedback: "inline" })).toBe(false);
    });
    expect(result.current.shutdownFeedback).toMatchObject({
      phase: "failed",
      reason: "denied",
      retryable: false,
    });
    await act(async () => {
      expect(await result.current.retryShutdown({ feedback: "inline" })).toBe(false);
    });
    expect(mockRequest).toHaveBeenCalledTimes(2);
  });

  it("rejects stale stop retry when queue identity is unchanged but execution was replaced", async () => {
    setShutdownSession("RUNNING", "inc-same", "exec-old");
    mockRequest.mockRejectedValueOnce(unconfirmedError());
    const { result } = renderShutdownActions();
    await act(async () => {
      expect(await result.current.stop({ feedback: "inline" })).toBe(false);
    });
    setShutdownSession("RUNNING", "inc-same", "exec-replacement");
    await act(async () => {
      expect(await result.current.retryShutdown({ feedback: "inline" })).toBe(false);
    });
    expect(mockRequest).toHaveBeenCalledTimes(1);
    expect(result.current.shutdownFeedback).toBeUndefined();
  });

  it("rejects stale delete retry when queue identity is unchanged but execution was replaced", async () => {
    setShutdownSession("FAILED", "inc-same", "exec-old");
    mockRequest.mockRejectedValueOnce(unconfirmedError());
    const { result } = renderShutdownActions();
    await act(async () => {
      expect(await result.current.remove({ feedback: "inline" })).toBe(false);
    });
    setShutdownSession("FAILED", "inc-same", "exec-replacement");
    await act(async () => {
      expect(await result.current.retryShutdown({ feedback: "inline" })).toBe(false);
    });
    expect(mockRequest).toHaveBeenCalledTimes(1);
    expect(mockRemoveTaskSession).not.toHaveBeenCalled();
    expect(result.current.shutdownFeedback).toBeUndefined();
  });

  it("reports changed guidance when the server rejects a stale target identity", async () => {
    setShutdownSession("RUNNING", "inc-1", "exec-old");
    mockRequest.mockRejectedValueOnce(
      new WebSocketRequestError("Session changed", "CONFLICT", { kind: "changed" }),
    );
    const { result } = renderShutdownActions();
    await act(async () => {
      expect(await result.current.stop({ feedback: "inline" })).toBe(false);
    });
    expect(result.current.shutdownFeedback).toMatchObject({
      phase: "failed",
      reason: "changed",
      retryable: false,
      canRefresh: true,
    });
    await act(async () => {
      expect(await result.current.retryShutdown({ feedback: "inline" })).toBe(false);
    });
    expect(mockRequest).toHaveBeenCalledTimes(1);
  });

  it("reconciles a lost deletion reply through authoritative membership before removal", async () => {
    setShutdownSession("FAILED");
    mockRequest.mockRejectedValueOnce(new WebSocketRequestTimeoutError("session.delete"));
    mockListTaskSessions.mockResolvedValueOnce({ sessions: [], total: 0 });
    const { result } = renderShutdownActions();
    await act(async () => {
      expect(await result.current.remove({ feedback: "inline" })).toBe(true);
    });
    expect(mockRequest).toHaveBeenCalledTimes(1);
    expect(mockListTaskSessions).toHaveBeenCalledWith(
      "t1",
      expect.objectContaining({ cache: "no-store" }),
    );
    expect(mockRemoveTaskSession).toHaveBeenCalledTimes(1);
    expect(result.current.shutdownFeedback).toBeUndefined();
  });
});

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4
// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.5
describe("useSessionActions shutdown same-owner retry and toast feedback", () => {
  beforeEach(resetSessionActionMocks);

  it("retries same-owner eligible delete with the captured execution identity", async () => {
    setShutdownSession("FAILED", "inc-same", "exec-old");
    mockRequest.mockRejectedValueOnce(unconfirmedError());
    mockRequest.mockResolvedValueOnce(undefined);
    const { result } = renderShutdownActions();
    await act(async () => {
      expect(await result.current.remove({ feedback: "inline" })).toBe(false);
    });
    setShutdownSession("FAILED", "inc-same", "exec-old");
    await act(async () => {
      expect(await result.current.retryShutdown({ feedback: "inline" })).toBe(true);
    });
    expect(mockRequest).toHaveBeenCalledTimes(2);
    expect(mockRequest.mock.calls[1]).toEqual([
      "session.delete",
      shutdownPayload("inc-same", "exec-old"),
      15000,
    ]);
    expect(mockRemoveTaskSession).toHaveBeenCalledTimes(1);
    expect(result.current.shutdownFeedback).toBeUndefined();
  });

  it("shows a localized toast failure and dismisses it on success without a success notification", async () => {
    setShutdownSession("RUNNING", "inc-1", "exec-old");
    mockRequest.mockRejectedValueOnce(unconfirmedError());
    const { result } = renderShutdownActions();
    await act(async () => {
      expect(await result.current.stop({ feedback: "toast" })).toBe(false);
    });
    const failureToast = mockUpdateToast.mock.calls
      .map(
        ([, input]) =>
          input as {
            title?: string;
            variant?: string;
            action?: { label: string; onClick: () => void };
          },
      )
      .findLast((input) => input?.variant === "error");
    expect(failureToast).toMatchObject({
      title: "Could not confirm shutdown.",
      variant: "error",
    });
    expect(failureToast?.action?.label).toBe("Retry");
    mockUpdateToast.mockClear();
    mockDismissToast.mockClear();
    const retryFinished = Promise.withResolvers<void>();
    mockRequest.mockReturnValueOnce(retryFinished.promise);
    await act(async () => {
      failureToast?.action?.onClick();
      await vi.waitFor(() => expect(mockRequest).toHaveBeenCalledTimes(2));
      retryFinished.resolve();
    });
    await vi.waitFor(() => expect(result.current.shutdownFeedback).toBeUndefined());
    expect(mockDismissToast).toHaveBeenCalledWith("toast-1");
    expect(
      mockUpdateToast.mock.calls.some(
        ([, input]) =>
          input &&
          typeof input === "object" &&
          (input as { variant?: string }).variant === "success",
      ),
    ).toBe(false);
    expect(
      mockToast.mock.calls.some(
        ([input]) =>
          input &&
          typeof input === "object" &&
          (input as { variant?: string }).variant === "success",
      ),
    ).toBe(false);
  });
});

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.3, AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.5
describe("useSessionActions shutdown reconciliation", () => {
  beforeEach(resetSessionActionMocks);

  it("does not confirm stop from a waiting row without shutdown evidence", async () => {
    setShutdownSession("WAITING_FOR_INPUT");
    mockRequest.mockRejectedValueOnce(new WebSocketRequestTimeoutError(SESSION_STOP));
    mockListTaskSessions.mockResolvedValueOnce({
      sessions: [
        {
          id: "s1",
          task_id: "t1",
          state: "WAITING_FOR_INPUT",
          queue_incarnation_id: "inc-1",
          agent_execution_id: "exec-1",
        },
      ],
      total: 1,
    });
    mockRequest.mockResolvedValueOnce({
      session_id: "s1",
      task_id: "t1",
      state: "WAITING_FOR_INPUT",
      shutdown_confirmed: false,
    });
    const { result } = renderShutdownActions();
    await act(async () => {
      expect(await result.current.stop({ feedback: "inline" })).toBe(false);
    });
    expect(mockRequest.mock.calls.map(([action]) => action)).toEqual([
      SESSION_STOP,
      "task.session.status",
    ]);
    expect(result.current.shutdownFeedback).toMatchObject({
      phase: "failed",
      reason: "unconfirmed",
      retryable: true,
    });
  });

  it("confirms stop from authoritative status evidence after a lost reply", async () => {
    setShutdownSession();
    mockRequest.mockRejectedValueOnce(new WebSocketRequestTimeoutError(SESSION_STOP));
    mockListTaskSessions.mockResolvedValueOnce({
      sessions: [
        {
          id: "s1",
          task_id: "t1",
          state: "CANCELLED",
          queue_incarnation_id: "inc-1",
          agent_execution_id: "exec-1",
        },
      ],
      total: 1,
    });
    mockRequest.mockResolvedValueOnce({
      session_id: "s1",
      task_id: "t1",
      state: "CANCELLED",
      shutdown_confirmed: true,
    });
    const { result } = renderShutdownActions();
    await act(async () => {
      expect(await result.current.stop({ feedback: "inline" })).toBe(true);
    });
    expect(mockRequest.mock.calls.map(([action]) => action)).toEqual([
      SESSION_STOP,
      "task.session.status",
    ]);
    expect(result.current.shutdownFeedback).toBeUndefined();
  });

  it("shows checking with read-only refresh while offline and never replays mutations", async () => {
    setShutdownSession("FAILED");
    mockState.connection = { status: "disconnected" };
    mockRequest.mockRejectedValueOnce(new WebSocketRequestTimeoutError("session.delete"));
    mockListTaskSessions.mockRejectedValueOnce(new Error("offline"));
    const { result } = renderShutdownActions();
    await act(async () => {
      expect(await result.current.remove({ feedback: "inline" })).toBe(false);
    });
    expect(mockRequest).toHaveBeenCalledTimes(1);
    expect(result.current.shutdownFeedback).toMatchObject({
      phase: "checking",
      reason: "offline",
      canRefresh: true,
    });
    mockListTaskSessions.mockRejectedValueOnce(new Error("offline"));
    await act(async () => {
      expect(await result.current.refreshShutdown()).toBe(false);
    });
    expect(mockRequest).toHaveBeenCalledTimes(1);
    expect(result.current.shutdownFeedback?.phase).toBe("checking");
    mockState.connection = { status: "connected" };
    mockListTaskSessions.mockResolvedValueOnce({ sessions: [], total: 0 });
    await act(async () => {
      expect(await result.current.refreshShutdown()).toBe(true);
    });
    expect(mockRequest).toHaveBeenCalledTimes(1);
    expect(mockRemoveTaskSession).toHaveBeenCalledTimes(1);
    expect(result.current.shutdownFeedback).toBeUndefined();
  });
});
