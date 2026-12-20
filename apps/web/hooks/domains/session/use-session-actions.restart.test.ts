import { describe, it, expect, vi, beforeEach } from "vitest";
import { act, renderHook } from "@testing-library/react";
import { useSessionActions } from "./use-session-actions";
import { WebSocketRequestError } from "@/lib/ws/client";
import {
  getSessionShutdownStore,
  setSessionShutdownEntry,
} from "@/lib/session/session-shutdown-state";

const SESSION_STOP = "session.stop";

const mockToast = vi.fn().mockReturnValue("toast-1");
const mockUpdateToast = vi.fn();
const mockDismissToast = vi.fn();
const mockRequest = vi.fn();
const mockRemoveTaskSession = vi.fn();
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
function resetSessionActionMocks() {
  vi.clearAllMocks();
  mockConnected = true;
  mockToast.mockReturnValue("toast-1");
  mockRequest.mockResolvedValue(undefined);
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
vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: Record<string, unknown>) => unknown) =>
    selector({
      removeQuickChatSession: vi.fn(),
    }),
  useAppStoreApi: () => mockStoreApi,
}));

// @covers AC-TASKS-SESSION-TAB-RESTART-001.2, AC-TASKS-SESSION-TAB-RESTART-001.3, AC-TASKS-SESSION-TAB-RESTART-001.4
// eslint-disable-next-line max-lines-per-function -- restart scenarios exercise one shared transport fixture.
describe("useSessionActions restart", () => {
  beforeEach(resetSessionActionMocks);

  it("stops before resuming the captured session and keeps local data", async () => {
    let finishStop!: () => void;
    mockRequest.mockReturnValueOnce(
      new Promise<void>((resolve) => {
        finishStop = resolve;
      }),
    );
    const { result } = renderHook(() => useSessionActions({ sessionId: "s1", taskId: "t1" }));
    expect(result.current).toHaveProperty("restart");
    let pending!: Promise<boolean>;
    act(() => {
      pending = result.current.restart();
    });
    expect(mockRequest.mock.calls).toEqual([[SESSION_STOP, { session_id: "s1" }, 15000]]);
    expect(result.current.isRestarting).toBe(true);
    await act(async () => {
      finishStop();
      expect(await pending).toBe(true);
    });
    expect(mockRequest.mock.calls[1]).toEqual([
      "session.launch",
      { task_id: "t1", intent: "resume", session_id: "s1" },
      30000,
    ]);
    expect(result.current.isRestarting).toBe(false);
    expect(mockRemoveTaskSession).not.toHaveBeenCalled();
    expect(mockSetActiveSessionAuto).not.toHaveBeenCalled();
    expect(mockToast).toHaveBeenCalledTimes(1);
    expect(mockUpdateToast).toHaveBeenCalledWith("toast-1", {
      title: "Session restart requested",
      variant: "success",
    });
  });

  it.each([false, true])(
    "restores the selected session after sibling adoption (launch fails: %s)",
    async (launchFails) => {
      mockState.tasks = { activeTaskId: "t1", activeSessionId: "s1" };
      let finishStop!: () => void;
      mockRequest.mockReturnValueOnce(
        new Promise<void>((resolve) => {
          finishStop = resolve;
        }),
      );
      if (launchFails) mockRequest.mockRejectedValueOnce(new Error(networkErrorMessage));
      const { result } = renderHook(() => useSessionActions({ sessionId: "s1", taskId: "t1" }));
      let pending!: Promise<boolean>;
      act(() => {
        pending = result.current.restart();
      });
      mockState.tasks = { activeTaskId: "t1", activeSessionId: "s2" };
      await act(async () => {
        finishStop();
        expect(await pending).toBe(!launchFails);
      });
      expect(mockState.tasks).toMatchObject({ activeTaskId: "t1", activeSessionId: "s1" });
      expect(mockRequest.mock.calls.map(([action]) => action)).toEqual([
        SESSION_STOP,
        "session.launch",
      ]);
    },
  );

  it.each(["t1", "t2"])(
    "preserves later user navigation to task %s during restart",
    async (activeTaskId) => {
      mockState.tasks = { activeTaskId: "t1", activeSessionId: "s1" };
      let finishStop!: () => void;
      mockRequest.mockReturnValueOnce(
        new Promise<void>((resolve) => {
          finishStop = resolve;
        }),
      );
      const { result } = renderHook(() => useSessionActions({ sessionId: "s1", taskId: "t1" }));
      let pending!: Promise<boolean>;
      act(() => {
        pending = result.current.restart();
      });
      mockState.tasks = { activeTaskId, activeSessionId: "s2" };
      mockState.taskRemoval = { navigationRevision: 1 };
      await act(async () => {
        finishStop();
        await pending;
      });
      expect(mockState.tasks).toMatchObject({ activeTaskId, activeSessionId: "s2" });
      expect(mockSetActiveSession).not.toHaveBeenCalled();
    },
  );

  it.each([0, 1])(
    "releases pending state when request %s fails without replay",
    async (failedRequest) => {
      if (failedRequest) mockRequest.mockResolvedValueOnce(undefined);
      mockRequest.mockRejectedValueOnce(new Error(networkErrorMessage));
      const { result } = renderHook(() => useSessionActions({ sessionId: "s1", taskId: "t1" }));
      expect(result.current).toHaveProperty("restart");
      await act(async () => {
        expect(await result.current.restart()).toBe(false);
      });
      expect(mockRequest).toHaveBeenCalledTimes(failedRequest + 1);
      expect(result.current.isRestarting).toBe(false);
      expect(mockUpdateToast).toHaveBeenCalledWith("toast-1", {
        title: "Session restart failed",
        description: networkErrorMessage,
        variant: "error",
      });
    },
  );

  it("guards duplicate consumers and conflicting actions until the initiator unmounts and completes", async () => {
    let finishStop!: () => void;
    mockRequest.mockReturnValueOnce(
      new Promise<void>((resolve) => {
        finishStop = resolve;
      }),
    );
    const first = renderHook(() => useSessionActions({ sessionId: "s1", taskId: "t1" }));
    const second = renderHook(() => useSessionActions({ sessionId: "s1", taskId: "t1" }));
    expect(first.result.current).toHaveProperty("restart");
    let pending!: Promise<boolean>;
    act(() => {
      pending = first.result.current.restart();
    });
    expect(second.result.current.isRestarting).toBe(true);
    await act(async () => {
      expect(await second.result.current.restart()).toBe(false);
      await second.result.current.stop();
      await second.result.current.resume();
      await second.result.current.remove();
    });
    expect(mockRequest).toHaveBeenCalledTimes(1);
    first.unmount();
    await act(async () => {
      finishStop();
      await pending;
    });
    expect(second.result.current.isRestarting).toBe(false);
  });

  it("does not retarget an accepted restart after navigation", async () => {
    let finishStop!: () => void;
    mockRequest.mockReturnValueOnce(
      new Promise<void>((resolve) => {
        finishStop = resolve;
      }),
    );
    const { result, rerender } = renderHook(
      ({ sessionId }) => useSessionActions({ sessionId, taskId: "t1" }),
      { initialProps: { sessionId: "s1" } },
    );
    expect(result.current).toHaveProperty("restart");
    let pending!: Promise<boolean>;
    act(() => {
      pending = result.current.restart();
    });
    rerender({ sessionId: "s2" });
    expect(result.current.isRestarting).toBe(false);
    await act(async () => {
      finishStop();
      await pending;
    });
    expect(mockRequest.mock.calls[1][1]).toEqual({
      task_id: "t1",
      intent: "resume",
      session_id: "s1",
    });
  });

  it.each(["COMPLETED", "FAILED", "CANCELLED", null])(
    "rejects an ineligible or missing session: %s",
    async (state) => {
      mockState.taskSessionsByTask = { itemsByTaskId: { t1: state ? [{ id: "s1", state }] : [] } };
      const { result } = renderHook(() => useSessionActions({ sessionId: "s1", taskId: "t1" }));
      expect(result.current).toHaveProperty("restart");
      await act(async () => {
        expect(await result.current.restart()).toBe(false);
      });
      expect(mockRequest).not.toHaveBeenCalled();
      expect(mockToast).toHaveBeenCalledWith(expect.objectContaining({ variant: "error" }));
    },
  );

  it("does not retry after an uncertain Stop timeout", async () => {
    mockRequest.mockRejectedValueOnce(new Error("Request timed out"));
    const { result } = renderHook(() => useSessionActions({ sessionId: "s1", taskId: "t1" }));
    await act(async () => {
      expect(await result.current.restart()).toBe(false);
    });
    expect(mockRequest).toHaveBeenCalledTimes(1);
    expect(result.current.isRestarting).toBe(false);
  });

  it("allows a fresh restart after a finished shutdown failure", async () => {
    const { result } = renderHook(() => useSessionActions({ sessionId: "s1", taskId: "t1" }));
    mockRequest.mockRejectedValueOnce(
      new WebSocketRequestError("Could not confirm", "SESSION_SHUTDOWN_UNCONFIRMED", {
        kind: "shutdown_unconfirmed",
      }),
    );
    await act(async () => {
      expect(await result.current.stop({ feedback: "inline" })).toBe(false);
    });
    expect(result.current.shutdownFeedback).toMatchObject({
      phase: "failed",
      reason: "unconfirmed",
    });
    expect(result.current.isBlocked).toBe(false);
    mockRequest.mockResolvedValueOnce(undefined).mockResolvedValueOnce(undefined);
    await act(async () => {
      expect(await result.current.restart()).toBe(true);
    });
    expect(mockRequest.mock.calls.map(([action]) => action)).toEqual([
      SESSION_STOP,
      SESSION_STOP,
      "session.launch",
    ]);
    expect(result.current.shutdownFeedback).toBeUndefined();
  });

  it("does not clear a newer shutdown failure after a successful restart", async () => {
    setSessionShutdownEntry(mockStoreApi, {
      operationId: 998,
      sessionId: "s1",
      taskId: "t1",
      action: "stop",
      feedback: "inline",
      phase: "failed",
      reason: "unconfirmed",
      retryable: true,
      canRefresh: false,
      incarnationId: "inc-1",
      executionId: "exec-1",
      previousState: "RUNNING",
    });
    const { result } = renderHook(() => useSessionActions({ sessionId: "s1", taskId: "t1" }));
    let finishStop!: () => void;
    mockRequest.mockReturnValueOnce(
      new Promise<void>((resolve) => {
        finishStop = resolve;
      }),
    );
    let pending!: Promise<boolean>;
    act(() => {
      pending = result.current.restart();
    });
    setSessionShutdownEntry(mockStoreApi, {
      operationId: 999,
      sessionId: "s1",
      taskId: "t1",
      action: "stop",
      feedback: "inline",
      phase: "failed",
      reason: "unconfirmed",
      retryable: true,
      canRefresh: false,
      incarnationId: "inc-1",
      executionId: "exec-1",
      previousState: "RUNNING",
    });
    await act(async () => {
      finishStop();
      expect(await pending).toBe(true);
    });
    expect(getSessionShutdownStore(mockStoreApi).getState()["t1:s1"]).toMatchObject({
      operationId: 999,
      phase: "failed",
    });
  });

  it("reports a missing connection", async () => {
    mockConnected = false;
    const { result } = renderHook(() => useSessionActions({ sessionId: "s1", taskId: "t1" }));
    expect(result.current).toHaveProperty("restart");
    await act(async () => {
      expect(await result.current.restart()).toBe(false);
    });
    expect(mockRequest).not.toHaveBeenCalled();
    expect(mockUpdateToast).toHaveBeenCalledWith(
      "toast-1",
      expect.objectContaining({
        description: "The connection is unavailable. Reconnect, then try again.",
        variant: "error",
      }),
    );
  });
});
