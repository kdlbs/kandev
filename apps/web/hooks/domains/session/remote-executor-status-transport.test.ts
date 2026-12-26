import { afterEach, describe, expect, it, vi } from "vitest";
import { WebSocketRequestTimeoutError } from "@/lib/ws/request-error";
import {
  createRemoteExecutorStatusResource,
  remoteExecutorStatusScope,
} from "./remote-executor-status-resource";

const mocks = vi.hoisted(() => ({
  getStatus: vi.fn(() => "disconnected"),
  request: vi.fn().mockResolvedValue({ remote_state: "running" }),
}));
vi.mock("@/lib/ws/connection", () => ({ getWebSocketClient: () => mocks }));

afterEach(() => {
  vi.useRealTimers();
  vi.clearAllMocks();
  mocks.getStatus.mockReturnValue("disconnected");
});

describe("remote executor status transport", () => {
  it("does not queue offline polling reads and resumes after reconnect", async () => {
    vi.useFakeTimers();
    const request = {
      executorType: "sprites",
      executorId: "executor",
      taskId: "task",
      sessionId: "session",
    };
    const resource = createRemoteExecutorStatusResource();
    const scope = remoteExecutorStatusScope(request);
    const unsubscribe = resource.subscribe(scope, () => undefined);
    try {
      resource.load(request);
      expect(resource.getSnapshot(scope).status?.remote_status_error).toBe(
        "Remote executor status is unavailable.",
      );
      await vi.advanceTimersByTimeAsync(270_000);
      expect(mocks.request).not.toHaveBeenCalled();
      expect(resource.getSnapshot(scope).loading).toBe(false);

      mocks.getStatus.mockReturnValue("connected");
      await vi.advanceTimersByTimeAsync(90_000);
      expect(mocks.request).toHaveBeenCalledTimes(1);
      expect(resource.getSnapshot(scope).status?.remote_state).toBe("running");
    } finally {
      unsubscribe();
    }
  });
});

// @covers AC-EXECUTORS-TASK-STATUS-001.6
it("distinguishes an SSH timeout from a checked failure", async () => {
  vi.useFakeTimers();
  const request = { executorType: "ssh", taskId: "task", sessionId: "session" };
  const resource = createRemoteExecutorStatusResource();
  const scope = remoteExecutorStatusScope(request);
  const stop = resource.subscribe(scope, () => undefined);
  const timeout = new WebSocketRequestTimeoutError("task.session.status");
  mocks.getStatus.mockReturnValue("connected");
  mocks.request
    .mockRejectedValueOnce(timeout)
    .mockRejectedValueOnce(timeout)
    .mockResolvedValueOnce({
      state: "RUNNING",
      remote_state: "disconnected",
      remote_checked_at: "2026-12-25T13:31:51Z",
      remote_status_error: "/private/ssh/key",
    });
  try {
    await resource.load(request);
    expect(resource.getSnapshot(scope).status?.remote_checked_at).toBeUndefined();
    await vi.advanceTimersByTimeAsync(1500);
    expect(mocks.request).toHaveBeenCalledTimes(2);
    await vi.advanceTimersByTimeAsync(89_999);
    expect(mocks.request).toHaveBeenCalledTimes(2);
    await vi.advanceTimersByTimeAsync(1);
    expect(resource.getSnapshot(scope).status).toMatchObject({
      remote_state: "disconnected",
      remote_checked_at: "2026-12-25T13:31:51Z",
      remote_status_error: "Remote executor status is unavailable.",
    });
    await vi.advanceTimersByTimeAsync(1500);
    expect(mocks.request).toHaveBeenCalledTimes(3);
  } finally {
    stop();
  }
});

it("reports an offline SSH read without a check time or a short retry", async () => {
  vi.useFakeTimers();
  mocks.getStatus.mockReturnValue("disconnected");
  const resource = createRemoteExecutorStatusResource();
  const request = { executorType: "ssh", taskId: "task", sessionId: "offline" };
  const scope = remoteExecutorStatusScope(request);
  const stop = resource.subscribe(scope, () => undefined);
  try {
    resource.load(request);
    expect(resource.getSnapshot(scope)).toEqual({ status: null, readFailed: true, loading: false });
    mocks.getStatus.mockReturnValue("connected");
    await vi.advanceTimersByTimeAsync(89_999);
    expect(mocks.request).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(1);
    expect(mocks.request).toHaveBeenCalledTimes(1);
  } finally {
    stop();
  }
});

it("does not cache an SSH error returned in a successful response", async () => {
  const request = { executorType: "ssh", taskId: "task", sessionId: "missing" };
  const resource = createRemoteExecutorStatusResource();
  mocks.getStatus.mockReturnValue("connected");
  mocks.request.mockResolvedValueOnce({ error: "session does not belong to task", state: "" });
  expect(await resource.load(request)).toEqual({ status: null, readFailed: true, loading: false });
  expect((await resource.load(request))?.status?.remote_state).toBe("running");
  expect(mocks.request).toHaveBeenCalledTimes(2);
});
