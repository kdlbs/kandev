import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

const getTaskArchivePreflightMock = vi.hoisted(() => vi.fn());

vi.mock("@/lib/api", () => ({
  getTaskArchivePreflight: (...args: unknown[]) => getTaskArchivePreflightMock(...args),
}));

import { useArchivePreflight } from "./use-archive-preflight";

type ArchivePreflight = {
  repositories: Array<{
    repository_id: string;
    name: string;
    branch?: string;
    state: "dirty" | "unknown";
    changed_files: number;
  }>;
  blocked_subtasks: number;
};

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((done) => {
    resolve = done;
  });
  return { promise, resolve };
}

beforeEach(() => {
  getTaskArchivePreflightMock.mockReset();
});

describe("useArchivePreflight", () => {
  it("loads details for an open single-task confirmation", async () => {
    const response: ArchivePreflight = {
      repositories: [
        {
          repository_id: "repo-web",
          name: "web",
          branch: "feature/login",
          state: "dirty",
          changed_files: 3,
        },
      ],
      blocked_subtasks: 1,
    };
    getTaskArchivePreflightMock.mockResolvedValue(response);

    const { result } = renderHook(() => useArchivePreflight(true, "task-1"));

    await waitFor(() => expect(result.current.status).toBe("resolved"));
    expect(result.current).toEqual({ status: "resolved", data: response });
    expect(getTaskArchivePreflightMock).toHaveBeenCalledWith("task-1");
  });

  it("keeps empty details resolved and hides request failures", async () => {
    getTaskArchivePreflightMock.mockResolvedValueOnce({ repositories: [], blocked_subtasks: 0 });
    const empty = renderHook(() => useArchivePreflight(true, "task-empty"));
    await waitFor(() => expect(empty.result.current.status).toBe("resolved"));
    expect(empty.result.current).toEqual({
      status: "resolved",
      data: { repositories: [], blocked_subtasks: 0 },
    });

    getTaskArchivePreflightMock.mockRejectedValueOnce(new Error("unavailable"));
    const failed = renderHook(() => useArchivePreflight(true, "task-failed"));
    await waitFor(() => expect(failed.result.current.status).toBe("error"));
    expect(failed.result.current).toEqual({ status: "error" });
  });

  it("ignores a late response after the task changes", async () => {
    const first = deferred<ArchivePreflight>();
    const second = deferred<ArchivePreflight>();
    getTaskArchivePreflightMock
      .mockReturnValueOnce(first.promise)
      .mockReturnValueOnce(second.promise);
    const { result, rerender } = renderHook(
      ({ taskId }: { taskId: string }) => useArchivePreflight(true, taskId),
      { initialProps: { taskId: "task-a" } },
    );

    await waitFor(() => expect(getTaskArchivePreflightMock).toHaveBeenCalledTimes(1));
    rerender({ taskId: "task-b" });
    await waitFor(() => expect(getTaskArchivePreflightMock).toHaveBeenCalledTimes(2));

    await act(async () => {
      first.resolve({
        repositories: [{ repository_id: "repo-a", name: "old", state: "dirty", changed_files: 7 }],
        blocked_subtasks: 2,
      });
    });
    expect(result.current).toEqual({ status: "loading" });

    const current: ArchivePreflight = {
      repositories: [{ repository_id: "repo-b", name: "new", state: "dirty", changed_files: 1 }],
      blocked_subtasks: 0,
    };
    await act(async () => second.resolve(current));
    await waitFor(() => expect(result.current).toEqual({ status: "resolved", data: current }));
  });

  it("clears details on close and starts a fresh request on reopen", async () => {
    const first = deferred<ArchivePreflight>();
    const second = deferred<ArchivePreflight>();
    getTaskArchivePreflightMock
      .mockReturnValueOnce(first.promise)
      .mockReturnValueOnce(second.promise);
    const { result, rerender } = renderHook(
      ({ open }: { open: boolean }) => useArchivePreflight(open, "task-1"),
      { initialProps: { open: true } },
    );
    await waitFor(() => expect(getTaskArchivePreflightMock).toHaveBeenCalledTimes(1));

    rerender({ open: false });
    expect(result.current).toEqual({ status: "idle" });
    await act(async () => {
      first.resolve({
        repositories: [{ repository_id: "repo", name: "old", state: "dirty", changed_files: 4 }],
        blocked_subtasks: 1,
      });
    });
    expect(result.current).toEqual({ status: "idle" });

    rerender({ open: true });
    await waitFor(() => expect(getTaskArchivePreflightMock).toHaveBeenCalledTimes(2));
    expect(result.current).toEqual({ status: "loading" });
    const fresh: ArchivePreflight = { repositories: [], blocked_subtasks: 0 };
    await act(async () => second.resolve(fresh));
    await waitFor(() => expect(result.current).toEqual({ status: "resolved", data: fresh }));
  });

  it("does not request details while closed or without a task id", () => {
    const closed = renderHook(() => useArchivePreflight(false, "task-1"));
    const missingTask = renderHook(() => useArchivePreflight(true));
    expect(closed.result.current).toEqual({ status: "idle" });
    expect(missingTask.result.current).toEqual({ status: "idle" });
    expect(getTaskArchivePreflightMock).not.toHaveBeenCalled();
  });
});
