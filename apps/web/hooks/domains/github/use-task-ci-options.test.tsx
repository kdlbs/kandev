import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createElement, type ReactNode } from "react";
import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { StateProvider, useAppStore, useAppStoreApi } from "@/components/state-provider";
import type { TaskCIAutomationOptions } from "@/lib/types/github";
import { forgetTaskAutomation } from "@/lib/ws/handlers/task-transfer-automation";

const apiMocks = vi.hoisted(() => ({
  getOptionsMock: vi.fn(),
  retryMergeMock: vi.fn(),
  updateOptionsMock: vi.fn(),
}));

vi.mock("@/lib/api/domains/github-api", () => ({
  getTaskCIAutomationOptions: apiMocks.getOptionsMock,
  retryTaskCIAutoMerge: apiMocks.retryMergeMock,
  updateTaskCIAutomationOptions: apiMocks.updateOptionsMock,
}));

import { useTaskCIAutomationOptions } from "./use-task-ci-options";

function wrapper({ children }: { children: ReactNode }) {
  return createElement(StateProvider, null, children);
}

function makeOptions(overrides: Partial<TaskCIAutomationOptions> = {}): TaskCIAutomationOptions {
  return {
    task_id: "task-1",
    auto_fix_enabled: false,
    auto_merge_enabled: false,
    auto_fix_prompt_override: null,
    effective_auto_fix_prompt: "Default CI prompt",
    using_default_prompt: true,
    updated_at: "2026-06-18T10:00:00Z",
    pr_states: [],
    pr_options: [],
    ...overrides,
  };
}

beforeEach(() => {
  apiMocks.getOptionsMock.mockReset();
  apiMocks.retryMergeMock.mockReset();
  apiMocks.updateOptionsMock.mockReset();
});

afterEach(() => {
  cleanup();
});

describe("useTaskCIAutomationOptions", () => {
  it("joins two visible controls for the same task", async () => {
    let resolve!: (value: TaskCIAutomationOptions) => void;
    apiMocks.getOptionsMock.mockReturnValue(
      new Promise((next) => {
        resolve = next;
      }),
    );
    const { result } = renderHook(
      () => ({
        first: useTaskCIAutomationOptions("task-1"),
        second: useTaskCIAutomationOptions("task-1"),
      }),
      { wrapper },
    );
    expect(apiMocks.getOptionsMock).toHaveBeenCalledTimes(1);
    resolve(makeOptions({ auto_fix_enabled: true }));
    await waitFor(() => expect(result.current.first.options?.auto_fix_enabled).toBe(true));
    expect(result.current.second.options?.auto_fix_enabled).toBe(true);
  });

  it("loads options for the task and stores the response", async () => {
    apiMocks.getOptionsMock.mockResolvedValue(makeOptions({ auto_fix_enabled: true }));

    const { result } = renderHook(() => useTaskCIAutomationOptions("task-1"), { wrapper });

    await waitFor(() => expect(result.current.options?.auto_fix_enabled).toBe(true));
    expect(apiMocks.getOptionsMock).toHaveBeenCalledWith(
      "task-1",
      expect.objectContaining({ cache: "no-store" }),
    );
    expect(result.current.loading).toBe(false);
  });

  it("patches options and supports resetting the task prompt override", async () => {
    apiMocks.getOptionsMock.mockResolvedValue(
      makeOptions({ auto_fix_prompt_override: "Custom prompt" }),
    );
    apiMocks.updateOptionsMock.mockResolvedValue(
      makeOptions({ auto_fix_prompt_override: null, updated_at: "2026-06-18T10:01:00Z" }),
    );

    const { result } = renderHook(() => useTaskCIAutomationOptions("task-1"), { wrapper });
    await waitFor(() => expect(result.current.options).not.toBeNull());

    await act(async () => {
      await result.current.resetPrompt();
    });

    expect(apiMocks.updateOptionsMock).toHaveBeenCalledWith(
      "task-1",
      { auto_fix_prompt_override: null },
      { cache: "no-store" },
    );
    expect(result.current.options?.auto_fix_prompt_override).toBeNull();
    expect(result.current.saving).toBe(false);
  });

  it("requests an explicit merge retry without treating acceptance as provider success", async () => {
    apiMocks.getOptionsMock.mockResolvedValue(makeOptions());
    apiMocks.retryMergeMock.mockResolvedValue({ accepted: true });

    const { result } = renderHook(() => useTaskCIAutomationOptions("task-1"), { wrapper });
    await waitFor(() => expect(result.current.options).not.toBeNull());

    await act(async () => {
      await result.current.retryMerge("repo-1", 42);
    });

    expect(apiMocks.retryMergeMock).toHaveBeenCalledWith("task-1", "repo-1", 42, {
      cache: "no-store",
    });
    expect(apiMocks.getOptionsMock).toHaveBeenCalledTimes(1);
    expect(result.current.saving).toBe(false);
  });

  it("does not auto-retry after a load error", async () => {
    apiMocks.getOptionsMock.mockRejectedValue(new Error("backend unavailable"));

    const { result } = renderHook(() => useTaskCIAutomationOptions("task-1"), { wrapper });

    await waitFor(() => expect(result.current.error).toBe("backend unavailable"));
    expect(apiMocks.getOptionsMock).toHaveBeenCalledTimes(1);
    await act(async () => {
      await Promise.resolve();
    });
    expect(apiMocks.getOptionsMock).toHaveBeenCalledTimes(1);
  });

  it("ignores stale refresh responses", async () => {
    let resolveFirst: (value: TaskCIAutomationOptions) => void = () => {};
    let resolveSecond: (value: TaskCIAutomationOptions) => void = () => {};
    apiMocks.getOptionsMock
      .mockReturnValueOnce(new Promise((resolve) => (resolveFirst = resolve)))
      .mockReturnValueOnce(new Promise((resolve) => (resolveSecond = resolve)));

    const { result } = renderHook(() => useTaskCIAutomationOptions("task-1"), { wrapper });

    await waitFor(() => expect(apiMocks.getOptionsMock).toHaveBeenCalledTimes(1));
    let secondRefresh: Promise<TaskCIAutomationOptions | null>;
    await act(async () => {
      secondRefresh = result.current.refresh();
    });
    expect(apiMocks.getOptionsMock).toHaveBeenCalledTimes(1);
    resolveFirst(makeOptions({ auto_fix_enabled: false }));
    await waitFor(() => expect(apiMocks.getOptionsMock).toHaveBeenCalledTimes(2));
    resolveSecond(makeOptions({ auto_fix_enabled: true }));
    await act(async () => {
      await secondRefresh!;
    });

    expect(result.current.options?.auto_fix_enabled).toBe(true);
  });
});

describe("useTaskCIAutomationOptions task switching", () => {
  it("clears loading for the original task when switching tasks mid-refresh", async () => {
    let resolveFirst: (value: TaskCIAutomationOptions) => void = () => {};
    let resolveSecond: (value: TaskCIAutomationOptions) => void = () => {};
    apiMocks.getOptionsMock
      .mockReturnValueOnce(new Promise((resolve) => (resolveFirst = resolve)))
      .mockReturnValueOnce(new Promise((resolve) => (resolveSecond = resolve)));

    const { result, rerender } = renderHook(
      ({ taskId }) => ({
        hook: useTaskCIAutomationOptions(taskId),
        automation: useAppStore((state) => state.taskCIAutomation),
      }),
      { wrapper, initialProps: { taskId: "task-1" } },
    );

    await waitFor(() => expect(result.current.automation.loading["task-1"]).toBe(true));
    rerender({ taskId: "task-2" });
    await waitFor(() => expect(result.current.automation.loading["task-2"]).toBe(true));

    resolveFirst(makeOptions({ task_id: "task-1" }));
    await act(async () => {
      await Promise.resolve();
    });
    expect(result.current.automation.loading["task-1"]).toBe(false);
    expect(result.current.automation.loading["task-2"]).toBe(true);

    resolveSecond(makeOptions({ task_id: "task-2" }));
    await waitFor(() => expect(result.current.automation.loading["task-2"]).toBe(false));
  });
});

describe("useTaskCIAutomationOptions updates", () => {
  it("ignores stale update responses", async () => {
    apiMocks.getOptionsMock.mockResolvedValue(makeOptions());
    let resolveFirst: (value: TaskCIAutomationOptions) => void = () => {};
    let resolveSecond: (value: TaskCIAutomationOptions) => void = () => {};
    apiMocks.updateOptionsMock
      .mockReturnValueOnce(new Promise((resolve) => (resolveFirst = resolve)))
      .mockReturnValueOnce(new Promise((resolve) => (resolveSecond = resolve)));

    const { result } = renderHook(() => useTaskCIAutomationOptions("task-1"), { wrapper });
    await waitFor(() => expect(result.current.options).not.toBeNull());

    let firstUpdate: Promise<TaskCIAutomationOptions | null>;
    let secondUpdate: Promise<TaskCIAutomationOptions | null>;
    await act(async () => {
      firstUpdate = result.current.update({ auto_fix_enabled: true });
      secondUpdate = result.current.update({ auto_merge_enabled: true });
    });
    resolveSecond(makeOptions({ auto_merge_enabled: true, updated_at: "2026-06-18T10:02:00Z" }));
    await act(async () => {
      await secondUpdate!;
    });
    resolveFirst(makeOptions({ auto_fix_enabled: true, updated_at: "2026-06-18T10:01:00Z" }));
    await act(async () => {
      await firstUpdate!;
    });

    expect(result.current.options?.auto_merge_enabled).toBe(true);
    expect(result.current.options?.auto_fix_enabled).toBe(false);
  });
});

describe("useTaskCIAutomationOptions after a workspace move", () => {
  function renderWithStore() {
    return renderHook(
      () => ({ hook: useTaskCIAutomationOptions("task-1"), store: useAppStoreApi() }),
      { wrapper },
    ).result;
  }

  it("loads again when a move drops the cached options", async () => {
    apiMocks.getOptionsMock.mockResolvedValue(makeOptions());
    const result = renderWithStore();
    await waitFor(() => expect(result.current.hook.options).not.toBeNull());
    apiMocks.getOptionsMock.mockResolvedValue(makeOptions({ auto_fix_enabled: true }));
    act(() => forgetTaskAutomation(result.current.store, "task-1"));
    await waitFor(() => expect(result.current.hook.options?.auto_fix_enabled).toBe(true));
    expect(apiMocks.getOptionsMock).toHaveBeenCalledTimes(2);
  });

  it("replaces a read that was pending or had failed", async () => {
    apiMocks.getOptionsMock.mockReturnValueOnce(new Promise(() => {}));
    const result = renderWithStore();
    expect(result.current.hook.options).toBeNull();
    apiMocks.getOptionsMock.mockResolvedValue(makeOptions({ auto_fix_enabled: true }));
    act(() => {
      forgetTaskAutomation(result.current.store, "task-1");
      result.current.store.getState().setTaskCIAutomationError("task-1", "aborted");
    });
    await waitFor(() => expect(result.current.hook.options?.auto_fix_enabled).toBe(true));
    expect(result.current.hook.error).toBeNull();
  });

  it("keeps the cached options of another task that never moved", async () => {
    apiMocks.getOptionsMock.mockImplementation(async (taskId: string) =>
      makeOptions({ task_id: taskId }),
    );
    const { result, rerender } = renderHook(
      ({ taskId }) => ({ hook: useTaskCIAutomationOptions(taskId), store: useAppStoreApi() }),
      { wrapper, initialProps: { taskId: "task-1" } },
    );
    await waitFor(() => expect(result.current.hook.options).not.toBeNull());
    act(() => forgetTaskAutomation(result.current.store, "task-1"));
    await waitFor(() => expect(result.current.hook.options).not.toBeNull());
    act(() =>
      result.current.store
        .getState()
        .setTaskCIAutomationOptions("task-2", makeOptions({ task_id: "task-2" })),
    );
    rerender({ taskId: "task-2" });
    expect(result.current.hook.options?.task_id).toBe("task-2");
    expect(apiMocks.getOptionsMock).toHaveBeenCalledTimes(2);
  });
});
