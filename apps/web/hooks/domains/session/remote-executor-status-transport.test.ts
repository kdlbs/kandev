import { afterEach, describe, expect, it, vi } from "vitest";
import { WebSocketRequestTimeoutError } from "@/lib/ws/request-error";
import {
  createRemoteExecutorStatusResource,
  remoteExecutorStatusScope,
} from "./remote-executor-status-resource";

const mocks = vi.hoisted(() => ({
  getStatus: vi.fn(() => "disconnected"),
  request: vi.fn().mockResolvedValue({ remote_state: "running" }),
  statusListeners: new Set<() => void>(),
}));
vi.mock("@/lib/ws/connection", () => ({
  getWebSocketClient: () => mocks,
  onNextWebSocketStatus: (listener: () => void) => {
    mocks.statusListeners.add(listener);
    return () => mocks.statusListeners.delete(listener);
  },
}));

function moveConnection(status: string) {
  mocks.getStatus.mockReturnValue(status);
  const listeners = [...mocks.statusListeners];
  mocks.statusListeners.clear();
  listeners.forEach((listener) => listener());
}

afterEach(() => {
  vi.useRealTimers();
  vi.clearAllMocks();
  mocks.statusListeners.clear();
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

const request = {
  executorType: "remote_docker",
  executorId: "executor",
  taskId: "task",
  sessionId: "session",
};
// @covers AC-EXECUTORS-TASK-STATUS-001.8
describe("remote executor status before the connection opens", () => {
  const scope = remoteExecutorStatusScope(request);
  const unavailable = "Remote executor status is unavailable.";

  function subscribed(status: string) {
    vi.useFakeTimers();
    mocks.getStatus.mockReturnValue(status);
    const resource = createRemoteExecutorStatusResource();
    const stop = resource.subscribe(scope, () => undefined);
    resource.load(request);
    return { resource, stop };
  }

  it("stays loading while connecting and reads once when connected", async () => {
    const { resource, stop } = subscribed("connecting");
    try {
      resource.load(request);
      expect(resource.getSnapshot(scope)).toEqual({ status: null, loading: true });
      expect(mocks.request).not.toHaveBeenCalled();

      moveConnection("connected");
      await vi.advanceTimersByTimeAsync(0);
      expect(mocks.request).toHaveBeenCalledTimes(1);
      expect(resource.getSnapshot(scope)).toMatchObject({
        status: { remote_state: "running" },
        loading: false,
      });
    } finally {
      stop();
    }
  });

  it("reports unavailable as soon as the connection attempt fails", async () => {
    const { resource, stop } = subscribed("connecting");
    try {
      moveConnection("reconnecting");
      await vi.advanceTimersByTimeAsync(0);
      expect(resource.getSnapshot(scope)).toMatchObject({
        status: { remote_status_error: unavailable },
        loading: false,
      });
      expect(mocks.request).not.toHaveBeenCalled();

      moveConnection("connected");
      await vi.advanceTimersByTimeAsync(0);
      expect(mocks.request).toHaveBeenCalledTimes(1);
    } finally {
      stop();
    }
  });

  it("replaces an offline error when the connection returns", async () => {
    const { resource, stop } = subscribed("disconnected");
    try {
      expect(resource.getSnapshot(scope).status?.remote_status_error).toBe(unavailable);
      moveConnection("connected");
      await vi.advanceTimersByTimeAsync(0);
      expect(resource.getSnapshot(scope).status?.remote_status_error).toBeUndefined();
    } finally {
      stop();
    }
  });

  it("does not read on connection after the last indicator is gone", async () => {
    const { resource, stop } = subscribed("connecting");
    const second = resource.subscribe(scope, () => undefined);
    stop();
    expect(mocks.statusListeners.size).toBe(1);
    second();
    expect(mocks.statusListeners.size).toBe(0);

    const stopAgain = resource.subscribe(scope, () => undefined);
    try {
      resource.load(request);
      moveConnection("connected");
      await vi.advanceTimersByTimeAsync(0);
      expect(mocks.request).toHaveBeenCalledTimes(1);
    } finally {
      stopAgain();
    }
  });
});

// @covers AC-EXECUTORS-TASK-STATUS-001.2 AC-EXECUTORS-TASK-STATUS-001.8
it.each(["connecting", "disconnected"])("forgets and evicts departed scopes while %s", (status) => {
  mocks.getStatus.mockReturnValue(status);
  const resource = createRemoteExecutorStatusResource();
  const requests = Array.from({ length: 130 }, (_, index) => ({
    ...request,
    taskId: `task-${index}`,
  }));
  const mount = (next: typeof request) => {
    const stop = resource.subscribe(remoteExecutorStatusScope(next), () => undefined);
    resource.load(next);
    return stop;
  };
  const cached = () =>
    requests.filter((next) => {
      const snapshot = resource.getSnapshot(remoteExecutorStatusScope(next));
      return snapshot.loading || snapshot.status !== null;
    }).length;

  requests.forEach((next) => mount(next)());
  expect(cached()).toBe(128);
  expect(mocks.statusListeners.size).toBe(0);

  requests.map(mount).forEach((stop) => stop());
  expect(cached()).toBe(128);
  expect(mocks.statusListeners.size).toBe(0);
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
