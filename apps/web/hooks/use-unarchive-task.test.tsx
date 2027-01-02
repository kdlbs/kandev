import { act, renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/lib/api/client";
import type { UnarchiveTaskResponse } from "@/lib/api/domains/kanban-api";
import { useUnarchiveTask } from "./use-unarchive-task";

const mocks = vi.hoisted(() => ({
  unarchiveTask: vi.fn(),
  toast: vi.fn(),
}));

vi.mock("@/lib/api", () => ({ unarchiveTask: mocks.unarchiveTask }));
vi.mock("@/components/toast-provider", () => ({ useToast: () => ({ toast: mocks.toast }) }));

function response(overrides: Partial<UnarchiveTaskResponse> = {}): UnarchiveTaskResponse {
  return {
    success: true,
    cascade_id: "",
    unarchived_ids: ["task-1"],
    skipped_ids: [],
    affected_group_ids: [],
    recovery: [],
    workspace_recovery: [],
    ...overrides,
  };
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((resolvePromise) => {
    resolve = resolvePromise;
  });
  return { promise, resolve };
}

afterEach(() => {
  vi.clearAllMocks();
});

describe("useUnarchiveTask", () => {
  it("deduplicates concurrent actions and shares pending state by task ID", async () => {
    const request = deferred<UnarchiveTaskResponse>();
    mocks.unarchiveTask.mockReturnValue(request.promise);
    const first = renderHook(() => useUnarchiveTask());
    const second = renderHook(() => useUnarchiveTask());
    const firstSettled = vi.fn();
    const secondSettled = vi.fn();

    let firstPromise!: Promise<boolean>;
    let secondPromise!: Promise<boolean>;
    act(() => {
      firstPromise = first.result.current.unarchive("task-1", firstSettled);
      secondPromise = second.result.current.unarchive("task-1", secondSettled);
    });

    expect(first.result.current.pendingTaskIds.has("task-1")).toBe(true);
    expect(second.result.current.pendingTaskIds.has("task-1")).toBe(true);
    expect(mocks.unarchiveTask).toHaveBeenCalledTimes(1);

    await act(async () => {
      request.resolve(response());
      await Promise.all([firstPromise, secondPromise]);
    });

    expect(first.result.current.pendingTaskIds.has("task-1")).toBe(false);
    expect(second.result.current.pendingTaskIds.has("task-1")).toBe(false);
    expect(firstSettled).toHaveBeenCalledWith("task-1", true);
    expect(secondSettled).toHaveBeenCalledWith("task-1", true);
    expect(mocks.toast).toHaveBeenCalledTimes(1);
  });

  it("treats an already active task as settled successfully", async () => {
    mocks.unarchiveTask.mockResolvedValue(response({ already_active: true, unarchived_ids: [] }));
    const { result } = renderHook(() => useUnarchiveTask());
    const settled = vi.fn();

    let active = false;
    await act(async () => {
      active = await result.current.unarchive("task-1", settled);
    });

    expect(active).toBe(true);
    expect(settled).toHaveBeenCalledWith("task-1", true);
  });

  it("maps the cleanup conflict and still notifies the caller after failure", async () => {
    mocks.unarchiveTask.mockRejectedValue(
      new ApiError("raw cleanup response", 409, { error_code: "archive_cleanup_in_progress" }),
    );
    const { result } = renderHook(() => useUnarchiveTask());
    const settled = vi.fn();

    await act(async () => {
      await result.current.unarchive("task-1", settled);
    });

    expect(mocks.toast).toHaveBeenCalledWith(
      expect.objectContaining({
        description: "Archive cleanup is still running. Try again in a moment.",
      }),
    );
    expect(settled).toHaveBeenCalledWith("task-1", false);
    expect(result.current.pendingTaskIds.has("task-1")).toBe(false);
  });

  it("maps a failed restoration response without exposing its server message", async () => {
    mocks.unarchiveTask.mockRejectedValue(
      new ApiError("/private/task/workspace", 503, { error_code: "unarchive_not_restored" }),
    );
    const { result } = renderHook(() => useUnarchiveTask());
    const settled = vi.fn();

    await act(async () => {
      await result.current.unarchive("task-1", settled);
    });

    expect(mocks.toast).toHaveBeenCalledWith(
      expect.objectContaining({
        description: "The task could not be restored. Refresh the task and try again.",
      }),
    );
    expect(mocks.toast.mock.calls.flat().join(" ")).not.toContain("/private/task/workspace");
    expect(settled).toHaveBeenCalledWith("task-1", false);
  });
});
