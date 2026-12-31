import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { TaskEnvironmentLiveResponse } from "@/lib/api/domains/task-environment-api";
import { setWebSocketClient } from "@/lib/ws/connection";

const mocks = vi.hoisted(() => ({ fetchTaskEnvironmentLive: vi.fn() }));

vi.mock("@/lib/api/domains/task-environment-api", () => ({
  fetchTaskEnvironmentLive: mocks.fetchTaskEnvironmentLive,
}));

import {
  isExecutorEnvironmentUnavailable,
  useExecutorEnvironmentAvailability,
} from "./use-executor-environment-availability";
import type { ExecutorEnvironmentStatus } from "@/components/task/executor-environment-status";

function status(label: string, tone: ExecutorEnvironmentStatus["tone"]) {
  return { label, tone };
}

function environmentResponse(taskId: string): TaskEnvironmentLiveResponse {
  return {
    environment: {
      id: `environment-${taskId}`,
      task_id: taskId,
      repository_id: "repository-1",
      executor_type: "docker",
      executor_id: "executor-1",
      executor_profile_id: "profile-1",
      agent_execution_id: "execution-1",
      control_port: 8765,
      status: "ready",
      created_at: "2026-09-29T00:00:00Z",
    },
  };
}

function deferred<T>() {
  let resolve: (value: T) => void = () => undefined;
  const promise = new Promise<T>((resolvePromise) => {
    resolve = resolvePromise;
  });
  return { promise, resolve };
}

afterEach(() => {
  cleanup();
  setWebSocketClient(null);
  vi.useRealTimers();
  vi.clearAllMocks();
});

describe("isExecutorEnvironmentUnavailable", () => {
  it("does not block before an environment exists or while it is starting", () => {
    expect(isExecutorEnvironmentUnavailable(null)).toBe(false);
    expect(isExecutorEnvironmentUnavailable(status("starting", "warn"))).toBe(false);
  });

  it("blocks when the environment is no longer usable", () => {
    expect(isExecutorEnvironmentUnavailable(status("exited (137)", "error"))).toBe(true);
    expect(isExecutorEnvironmentUnavailable(status("paused", "warn"))).toBe(true);
    expect(isExecutorEnvironmentUnavailable(status("missing", "warn"))).toBe(true);
  });
});

describe("useExecutorEnvironmentAvailability", () => {
  it("does not read while disabled and refreshes for the newly selected task", async () => {
    const initialRead = deferred<TaskEnvironmentLiveResponse>();
    mocks.fetchTaskEnvironmentLive
      .mockReturnValueOnce(initialRead.promise)
      .mockImplementation(async (taskId: string) => environmentResponse(taskId));
    const hook = renderHook(
      ({ taskId, enabled }) => useExecutorEnvironmentAvailability(taskId, enabled),
      { initialProps: { taskId: "task-1", enabled: false } },
    );

    expect(mocks.fetchTaskEnvironmentLive).not.toHaveBeenCalled();
    hook.rerender({ taskId: "task-1", enabled: true });
    expect(mocks.fetchTaskEnvironmentLive).toHaveBeenCalledTimes(1);

    await act(async () => {
      initialRead.resolve(environmentResponse("task-1"));
      await initialRead.promise;
    });
    await waitFor(() => expect(hook.result.current.status?.tone).toBe("running"));

    hook.rerender({ taskId: "task-2", enabled: true });
    await waitFor(() => expect(mocks.fetchTaskEnvironmentLive).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(hook.result.current.status?.label).toBe("ready"));
    hook.unmount();
  });
});

describe("useExecutorEnvironmentAvailability recheck", () => {
  // @covers AC-PLATFORM-IDLE-LIVE-UPDATES-005.5
  it("refreshes on agentctl_error for the open session and joins an active read", async () => {
    const taskId = "task-agentctl-recheck";
    const sessionId = "session-agentctl-recheck";
    const handlers = new Set<(message: { payload: { session_id: string } }) => void>();
    setWebSocketClient({
      on: (action: string, handler: (message: { payload: { session_id: string } }) => void) => {
        if (action !== "session.agentctl_error") return () => undefined;
        handlers.add(handler);
        return () => handlers.delete(handler);
      },
    } as never);
    const emitAgentctlError = (payloadSessionId: string) => {
      for (const handler of handlers) handler({ payload: { session_id: payloadSessionId } });
    };
    mocks.fetchTaskEnvironmentLive.mockReset();
    mocks.fetchTaskEnvironmentLive.mockResolvedValue(environmentResponse(taskId));
    const hook = renderHook(() => useExecutorEnvironmentAvailability(taskId, true, sessionId));
    await waitFor(() => expect(hook.result.current.status?.tone).toBe("running"));
    expect(mocks.fetchTaskEnvironmentLive).toHaveBeenCalledTimes(1);

    const pending = deferred<TaskEnvironmentLiveResponse>();
    mocks.fetchTaskEnvironmentLive.mockReset();
    mocks.fetchTaskEnvironmentLive.mockReturnValueOnce(pending.promise);
    act(() => emitAgentctlError("another-session"));
    expect(mocks.fetchTaskEnvironmentLive).not.toHaveBeenCalled();
    act(() => emitAgentctlError(sessionId));
    expect(mocks.fetchTaskEnvironmentLive).toHaveBeenCalledTimes(1);
    act(() => emitAgentctlError(sessionId));
    expect(mocks.fetchTaskEnvironmentLive).toHaveBeenCalledTimes(1);

    await act(async () => {
      pending.resolve(environmentResponse(taskId));
      await pending.promise;
    });
    hook.unmount();
  });
});

describe("useExecutorEnvironmentAvailability polling cadence", () => {
  // @covers AC-PLATFORM-IDLE-LIVE-UPDATES-005.3
  it("switches between background and active polling as availability changes", async () => {
    vi.useFakeTimers();
    const taskId = "task-availability-cadence";
    const ready = environmentResponse(taskId);
    const unavailable = {
      ...ready,
      environment: { ...ready.environment, status: "failed" },
    };
    mocks.fetchTaskEnvironmentLive.mockReset();
    mocks.fetchTaskEnvironmentLive
      .mockResolvedValueOnce(ready)
      .mockResolvedValueOnce(unavailable)
      .mockResolvedValueOnce(ready)
      .mockResolvedValue(ready);
    const flush = async () => {
      await act(async () => {
        for (let i = 0; i < 5; i += 1) await Promise.resolve();
      });
    };
    try {
      const hook = renderHook(() => useExecutorEnvironmentAvailability(taskId, true));
      await flush();
      expect(hook.result.current.status?.tone).toBe("running");
      expect(mocks.fetchTaskEnvironmentLive).toHaveBeenCalledTimes(1);

      await act(async () => {
        await vi.advanceTimersByTimeAsync(3_000);
      });
      expect(mocks.fetchTaskEnvironmentLive).toHaveBeenCalledTimes(1);
      await act(async () => {
        await vi.advanceTimersByTimeAsync(26_999);
      });
      expect(mocks.fetchTaskEnvironmentLive).toHaveBeenCalledTimes(1);
      await act(async () => {
        await vi.advanceTimersByTimeAsync(1);
      });
      await flush();
      expect(mocks.fetchTaskEnvironmentLive).toHaveBeenCalledTimes(2);
      expect(hook.result.current.unavailable).toBe(true);

      await act(async () => {
        await vi.advanceTimersByTimeAsync(2_999);
      });
      expect(mocks.fetchTaskEnvironmentLive).toHaveBeenCalledTimes(2);
      await act(async () => {
        await vi.advanceTimersByTimeAsync(1);
      });
      await flush();
      expect(mocks.fetchTaskEnvironmentLive).toHaveBeenCalledTimes(3);
      expect(hook.result.current.status?.tone).toBe("running");

      await act(async () => {
        await vi.advanceTimersByTimeAsync(3_000);
      });
      expect(mocks.fetchTaskEnvironmentLive).toHaveBeenCalledTimes(3);
      await act(async () => {
        await vi.advanceTimersByTimeAsync(27_000);
      });
      expect(mocks.fetchTaskEnvironmentLive).toHaveBeenCalledTimes(4);
      hook.unmount();
    } finally {
      vi.useRealTimers();
    }
  });

  // @covers AC-PLATFORM-IDLE-LIVE-UPDATES-005.3
  it("uses the active interval while the environment is starting", async () => {
    vi.useFakeTimers();
    const taskId = "task-availability-starting";
    const starting = environmentResponse(taskId);
    starting.environment.status = "creating";
    mocks.fetchTaskEnvironmentLive.mockReset();
    mocks.fetchTaskEnvironmentLive.mockResolvedValue(starting);
    try {
      const hook = renderHook(() => useExecutorEnvironmentAvailability(taskId, true));
      await act(async () => {
        for (let i = 0; i < 5; i += 1) await Promise.resolve();
      });
      expect(hook.result.current.status?.label).toBe("starting");
      await act(async () => {
        await vi.advanceTimersByTimeAsync(2_999);
      });
      expect(mocks.fetchTaskEnvironmentLive).toHaveBeenCalledTimes(1);
      await act(async () => {
        await vi.advanceTimersByTimeAsync(1);
      });
      expect(mocks.fetchTaskEnvironmentLive).toHaveBeenCalledTimes(2);
      hook.unmount();
    } finally {
      vi.useRealTimers();
    }
  });
});
