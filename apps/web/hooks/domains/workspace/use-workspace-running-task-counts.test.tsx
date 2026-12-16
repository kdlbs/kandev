import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import type { HydrationState } from "@/lib/state/store";

const getWorkspaceRunningTaskCountsMock = vi.fn();
vi.mock("@/lib/api/domains/workspace-api", () => ({
  getWorkspaceRunningTaskCounts: (...args: unknown[]) => getWorkspaceRunningTaskCountsMock(...args),
}));

import { useWorkspaceRunningTaskCountsController } from "./use-workspace-running-task-counts";

const WORKSPACE_A = "ws-a";
const WORKSPACE_B = "ws-b";
const CREATED_AT = "2026-12-01T00:00:00Z";

function snapshot(runningA = 1, runningB = 0) {
  return {
    workspaces: [
      { workspace_id: WORKSPACE_A, status: "ready", running_tasks: runningA },
      { workspace_id: WORKSPACE_B, status: "ready", running_tasks: runningB },
    ],
    partial: false,
  };
}

function initialState(): HydrationState {
  return {
    workspaces: {
      items: [
        {
          id: WORKSPACE_A,
          name: "Alpha",
          owner_id: "owner",
          created_at: CREATED_AT,
          updated_at: CREATED_AT,
        },
        {
          id: WORKSPACE_B,
          name: "Beta",
          owner_id: "owner",
          created_at: CREATED_AT,
          updated_at: CREATED_AT,
        },
      ],
      activeId: WORKSPACE_A,
      activeIdRevision: 0,
    },
  } as unknown as HydrationState;
}

function renderController() {
  return renderHook(
    () => {
      useWorkspaceRunningTaskCountsController();
      return useAppStoreApi();
    },
    {
      wrapper: ({ children }) => (
        <StateProvider initialState={initialState()}>{children}</StateProvider>
      ),
    },
  );
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((innerResolve, innerReject) => {
    resolve = innerResolve;
    reject = innerReject;
  });
  return { promise, resolve, reject };
}

beforeEach(() => {
  getWorkspaceRunningTaskCountsMock.mockReset();
  getWorkspaceRunningTaskCountsMock.mockResolvedValue(snapshot());
});

afterEach(() => {
  cleanup();
});

describe("useWorkspaceRunningTaskCountsController", () => {
  it("reads one authorized snapshot and keeps an explicit zero", async () => {
    const { result } = renderController();

    await waitFor(() => expect(getWorkspaceRunningTaskCountsMock).toHaveBeenCalledTimes(1));
    await waitFor(() =>
      expect(result.current.getState().workspaceRunningTaskCounts.byWorkspaceId).toEqual({
        [WORKSPACE_A]: { status: "ready", runningTasks: 1 },
        [WORKSPACE_B]: { status: "ready", runningTasks: 0 },
      }),
    );
  });

  it("applies the selected row from an initial read that raced a background change", async () => {
    const pending = deferred<ReturnType<typeof snapshot>>();
    getWorkspaceRunningTaskCountsMock.mockReturnValueOnce(pending.promise);
    const { result } = renderController();
    await waitFor(() => expect(getWorkspaceRunningTaskCountsMock).toHaveBeenCalledTimes(1));

    act(() => result.current.getState().invalidateWorkspaceRunningTaskCounts(WORKSPACE_B));
    await act(async () => pending.resolve(snapshot()));

    await waitFor(() =>
      expect(
        result.current.getState().workspaceRunningTaskCounts.byWorkspaceId[WORKSPACE_A],
      ).toEqual({ status: "ready", runningTasks: 1 }),
    );
    const counts = result.current.getState().workspaceRunningTaskCounts;
    expect(counts.byWorkspaceId[WORKSPACE_B]).toBeUndefined();
    expect(counts.staleWorkspaceIds).toEqual({ [WORKSPACE_B]: true });
    expect(getWorkspaceRunningTaskCountsMock).toHaveBeenCalledTimes(1);

    act(() => result.current.getState().adjustWorkspacePickerSurfaceCount(1));
    await waitFor(() => expect(getWorkspaceRunningTaskCountsMock).toHaveBeenCalledTimes(2));
  });
});

describe("useWorkspaceRunningTaskCountsController refresh scheduling", () => {
  it("retries an initial failed read when a picker opens", async () => {
    getWorkspaceRunningTaskCountsMock.mockRejectedValueOnce(new Error("offline"));
    const { result } = renderController();
    await waitFor(() => expect(getWorkspaceRunningTaskCountsMock).toHaveBeenCalledTimes(1));
    await waitFor(() =>
      expect(result.current.getState().workspaceRunningTaskCounts.retryPending).toBe(true),
    );

    act(() => result.current.getState().adjustWorkspacePickerSurfaceCount(1));

    await waitFor(() => expect(getWorkspaceRunningTaskCountsMock).toHaveBeenCalledTimes(2));
    await waitFor(() =>
      expect(
        result.current.getState().workspaceRunningTaskCounts.byWorkspaceId[WORKSPACE_A],
      ).toEqual({ status: "ready", runningTasks: 1 }),
    );
    expect(result.current.getState().workspaceRunningTaskCounts.retryPending).toBe(false);
  });

  it("aborts a stalled count request on unmount", async () => {
    let signal: AbortSignal | undefined;
    getWorkspaceRunningTaskCountsMock.mockImplementationOnce(
      (options: { init?: { signal?: AbortSignal } }) => {
        signal = options.init?.signal;
        return new Promise(() => undefined);
      },
    );
    const { unmount } = renderController();
    await waitFor(() => expect(getWorkspaceRunningTaskCountsMock).toHaveBeenCalledTimes(1));
    expect(signal?.aborted).toBe(false);

    unmount();

    expect(signal?.aborted).toBe(true);
  });

  it("marks the selected row unavailable after a failed read that raced a background change", async () => {
    const { result } = renderController();
    await waitFor(() => expect(getWorkspaceRunningTaskCountsMock).toHaveBeenCalledTimes(1));
    await waitFor(() =>
      expect(
        result.current.getState().workspaceRunningTaskCounts.byWorkspaceId[WORKSPACE_B],
      ).toEqual({ status: "ready", runningTasks: 0 }),
    );

    const pending = deferred<ReturnType<typeof snapshot>>();
    getWorkspaceRunningTaskCountsMock.mockReturnValueOnce(pending.promise);
    act(() => result.current.getState().setConnectionStatus("connecting"));
    act(() => result.current.getState().setConnectionStatus("connected"));
    await waitFor(() => expect(getWorkspaceRunningTaskCountsMock).toHaveBeenCalledTimes(2));
    act(() => result.current.getState().invalidateWorkspaceRunningTaskCounts(WORKSPACE_B));

    await act(async () => pending.reject(new Error("offline")));

    await waitFor(() =>
      expect(
        result.current.getState().workspaceRunningTaskCounts.byWorkspaceId[WORKSPACE_A],
      ).toEqual({ status: "unavailable", runningTasks: null }),
    );
    const counts = result.current.getState().workspaceRunningTaskCounts;
    expect(counts.byWorkspaceId[WORKSPACE_B]).toEqual({ status: "ready", runningTasks: 0 });
    expect(counts.staleWorkspaceIds).toEqual({ [WORKSPACE_B]: true });
    expect(getWorkspaceRunningTaskCountsMock).toHaveBeenCalledTimes(2);

    act(() => result.current.getState().adjustWorkspacePickerSurfaceCount(1));
    await waitFor(() => expect(getWorkspaceRunningTaskCountsMock).toHaveBeenCalledTimes(3));
  });
});

describe("useWorkspaceRunningTaskCountsController invalidation", () => {
  it("defers background changes while every picker is closed and reads once when one opens", async () => {
    const { result } = renderController();
    await waitFor(() => expect(getWorkspaceRunningTaskCountsMock).toHaveBeenCalledTimes(1));

    act(() => result.current.getState().invalidateWorkspaceRunningTaskCounts(WORKSPACE_B));
    expect(getWorkspaceRunningTaskCountsMock).toHaveBeenCalledTimes(1);

    act(() => result.current.getState().adjustWorkspacePickerSurfaceCount(1));
    await waitFor(() => expect(getWorkspaceRunningTaskCountsMock).toHaveBeenCalledTimes(2));

    act(() => result.current.getState().adjustWorkspacePickerSurfaceCount(-1));
    expect(getWorkspaceRunningTaskCountsMock).toHaveBeenCalledTimes(2);
  });

  it("refreshes off-workspace changes while the overview page is open", async () => {
    const { result } = renderController();
    await waitFor(() =>
      expect(
        result.current.getState().workspaceRunningTaskCounts.byWorkspaceId[WORKSPACE_B],
      ).toEqual({ status: "ready", runningTasks: 0 }),
    );

    act(() => result.current.getState().adjustWorkspaceOverviewSurfaceCount(1));
    act(() => result.current.getState().invalidateWorkspaceRunningTaskCounts(WORKSPACE_B));

    await waitFor(() => expect(getWorkspaceRunningTaskCountsMock).toHaveBeenCalledTimes(2));
    await waitFor(() =>
      expect(
        result.current.getState().workspaceRunningTaskCounts.byWorkspaceId[WORKSPACE_B],
      ).toEqual({ status: "ready", runningTasks: 0 }),
    );

    act(() => result.current.getState().adjustWorkspaceOverviewSurfaceCount(-1));
    act(() => result.current.getState().invalidateWorkspaceRunningTaskCounts(WORKSPACE_B));
    expect(getWorkspaceRunningTaskCountsMock).toHaveBeenCalledTimes(2);
  });

  it("refreshes the selected workspace immediately while the picker is closed", async () => {
    const { result } = renderController();
    await waitFor(() => expect(getWorkspaceRunningTaskCountsMock).toHaveBeenCalledTimes(1));

    act(() => result.current.getState().invalidateWorkspaceRunningTaskCounts(WORKSPACE_A));

    await waitFor(() => expect(getWorkspaceRunningTaskCountsMock).toHaveBeenCalledTimes(2));
    act(() => result.current.getState().invalidateWorkspaceRunningTaskCounts(WORKSPACE_B));
    expect(getWorkspaceRunningTaskCountsMock).toHaveBeenCalledTimes(2);
  });

  it("refreshes after the connection returns", async () => {
    const { result } = renderController();
    await waitFor(() => expect(getWorkspaceRunningTaskCountsMock).toHaveBeenCalledTimes(1));

    act(() => result.current.getState().setConnectionStatus("connecting"));
    act(() => result.current.getState().setConnectionStatus("connected"));

    await waitFor(() => expect(getWorkspaceRunningTaskCountsMock).toHaveBeenCalledTimes(2));
  });

  it("marks confirmed rows unavailable when the read fails", async () => {
    const { result } = renderController();
    await waitFor(() => expect(getWorkspaceRunningTaskCountsMock).toHaveBeenCalledTimes(1));
    await waitFor(() =>
      expect(
        result.current.getState().workspaceRunningTaskCounts.byWorkspaceId[WORKSPACE_A],
      ).toEqual({ status: "ready", runningTasks: 1 }),
    );

    getWorkspaceRunningTaskCountsMock.mockRejectedValueOnce(new Error("offline"));
    act(() => result.current.getState().invalidateWorkspaceRunningTaskCounts(WORKSPACE_A));

    await waitFor(() =>
      expect(
        result.current.getState().workspaceRunningTaskCounts.byWorkspaceId[WORKSPACE_A],
      ).toEqual({ status: "unavailable", runningTasks: null }),
    );
  });
});
