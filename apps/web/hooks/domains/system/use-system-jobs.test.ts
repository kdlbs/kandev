import { act, cleanup, renderHook } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import type { SystemJob } from "@/lib/types/system";

const mocks = vi.hoisted(() => ({
  fetchSystemJob: vi.fn(),
}));

vi.mock("@/lib/api/domains/system-api", () => ({
  fetchSystemJob: mocks.fetchSystemJob,
}));

import { useSystemJob, useTrackedSystemJob } from "./use-system-jobs";

const JOB: SystemJob = {
  id: "job-1",
  kind: "backup-create",
  state: "running",
  started_at: "2026-05-18T00:00:00Z",
};

const CONNECTION = {
  status: "connected" as const,
  error: null,
  issueSeverity: "none" as const,
  generation: 0,
};

function wrapper({ children }: { children: ReactNode }) {
  return createElement(StateProvider, { initialState: { connection: CONNECTION }, children });
}

function useJobHarness(jobId: string | null) {
  return { job: useSystemJob(jobId), store: useAppStoreApi() };
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((done, fail) => {
    resolve = done;
    reject = fail;
  });
  return { promise, resolve, reject };
}

beforeEach(() => {
  mocks.fetchSystemJob.mockReset().mockResolvedValue(JOB);
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.clearAllMocks();
});

// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-004.1 AC-PLATFORM-IDLE-LIVE-UPDATES-004.2
it("reads once on start, every 5s connected, every 800ms offline, once on reconnect, then stops on terminal", async () => {
  vi.useFakeTimers();
  const { result } = renderHook(() => useJobHarness("job-1"), { wrapper });
  await act(async () => {
    await Promise.resolve();
  });
  expect(mocks.fetchSystemJob).toHaveBeenCalledTimes(1);
  expect(result.current.job?.state).toBe("running");

  await act(async () => {
    await vi.advanceTimersByTimeAsync(5_000);
  });
  expect(mocks.fetchSystemJob).toHaveBeenCalledTimes(2);
  await act(async () => {
    await vi.advanceTimersByTimeAsync(5_000);
  });
  expect(mocks.fetchSystemJob).toHaveBeenCalledTimes(3);

  act(() => result.current.store.getState().setConnectionStatus("disconnected", null));
  await act(async () => {
    await vi.advanceTimersByTimeAsync(0);
  });
  expect(mocks.fetchSystemJob).toHaveBeenCalledTimes(3);
  await act(async () => {
    await vi.advanceTimersByTimeAsync(800);
  });
  expect(mocks.fetchSystemJob).toHaveBeenCalledTimes(4);
  await act(async () => {
    await vi.advanceTimersByTimeAsync(1_600);
  });
  expect(mocks.fetchSystemJob).toHaveBeenCalledTimes(6);

  act(() => result.current.store.getState().setConnectionStatus("connected", null));
  await act(async () => {
    await vi.advanceTimersByTimeAsync(0);
  });
  expect(mocks.fetchSystemJob).toHaveBeenCalledTimes(7);
  await act(async () => {
    await vi.advanceTimersByTimeAsync(4_999);
  });
  expect(mocks.fetchSystemJob).toHaveBeenCalledTimes(7);
  await act(async () => {
    await vi.advanceTimersByTimeAsync(1);
  });
  expect(mocks.fetchSystemJob).toHaveBeenCalledTimes(8);

  act(() =>
    result.current.store.getState().upsertSystemJob({
      ...JOB,
      state: "succeeded",
      ended_at: "2026-05-18T00:00:05Z",
    }),
  );
  expect(result.current.job?.state).toBe("succeeded");
  await act(async () => {
    await vi.advanceTimersByTimeAsync(60_000);
  });
  expect(mocks.fetchSystemJob).toHaveBeenCalledTimes(8);
});

it("does not overlap reads while one is pending", async () => {
  vi.useFakeTimers();
  const pending = deferred<SystemJob>();
  mocks.fetchSystemJob.mockReturnValueOnce(pending.promise);
  const { result } = renderHook(() => useJobHarness("job-1"), { wrapper });
  expect(mocks.fetchSystemJob).toHaveBeenCalledTimes(1);

  await act(async () => {
    await vi.advanceTimersByTimeAsync(10_000);
  });
  expect(mocks.fetchSystemJob).toHaveBeenCalledTimes(1);

  act(() => result.current.store.getState().setConnectionStatus("disconnected", null));
  await act(async () => {
    await vi.advanceTimersByTimeAsync(1_600);
  });
  expect(mocks.fetchSystemJob).toHaveBeenCalledTimes(1);

  act(() => result.current.store.getState().setConnectionStatus("connected", null));
  await act(async () => {
    await vi.advanceTimersByTimeAsync(0);
  });
  expect(mocks.fetchSystemJob).toHaveBeenCalledTimes(1);

  await act(async () => {
    pending.resolve(JOB);
    await Promise.resolve();
  });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(5_000);
  });
  expect(mocks.fetchSystemJob).toHaveBeenCalledTimes(2);
});

// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-004.3
it("keeps a pushed terminal state when a held running response arrives", async () => {
  const pending = deferred<SystemJob>();
  mocks.fetchSystemJob.mockReturnValueOnce(pending.promise);
  const { result } = renderHook(() => useJobHarness("job-1"), { wrapper });
  expect(mocks.fetchSystemJob).toHaveBeenCalledTimes(1);

  act(() =>
    result.current.store.getState().upsertSystemJob({
      ...JOB,
      state: "succeeded",
      ended_at: "2026-05-18T00:00:05Z",
    }),
  );
  expect(result.current.job?.state).toBe("succeeded");

  await act(async () => {
    pending.resolve(JOB);
    await Promise.resolve();
  });
  expect(result.current.job?.state).toBe("succeeded");
});

// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-004.1
it("polls a job once when a tracked view renders the same job", async () => {
  vi.useFakeTimers();
  renderHook(() => ({ owner: useSystemJob("job-1"), view: useTrackedSystemJob("job-1") }), {
    wrapper,
  });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(0);
  });
  expect(mocks.fetchSystemJob).toHaveBeenCalledTimes(1);

  await act(async () => {
    await vi.advanceTimersByTimeAsync(5_000);
  });
  expect(mocks.fetchSystemJob).toHaveBeenCalledTimes(2);
});

// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-004.1
it("frees the in-flight slot after a stalled read so a later poll reads again", async () => {
  vi.useFakeTimers();
  let stalledSignal: AbortSignal | undefined;
  mocks.fetchSystemJob.mockReset().mockImplementationOnce(
    (_jobId: string, options?: { init?: { signal?: AbortSignal } }) =>
      new Promise((_resolve, reject) => {
        stalledSignal = options?.init?.signal;
        stalledSignal?.addEventListener("abort", () => reject(new Error("aborted")));
      }),
  );
  mocks.fetchSystemJob.mockResolvedValue(JOB);
  renderHook(() => useJobHarness("job-1"), { wrapper });

  await act(async () => {
    await vi.advanceTimersByTimeAsync(20_000);
  });

  expect(stalledSignal?.aborted).toBe(true);
  expect(mocks.fetchSystemJob.mock.calls.length).toBeGreaterThanOrEqual(2);
});
