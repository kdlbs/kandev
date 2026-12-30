import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

const fetchUsage = vi.hoisted(() => vi.fn());

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({ connection: { status: "connected" } }),
}));
vi.mock("@/lib/api/domains/workflow-usage-api", () => ({ fetchTaskWorkflowUsage: fetchUsage }));
vi.mock("@/lib/ws/connection", () => ({ getWebSocketClient: () => null }));

import { useWorkflowUsage } from "./use-workflow-usage";

const snapshot = (taskId: string, sessions: number) => ({
  task_id: taskId,
  session_count: sessions,
  totals: {},
  steps: [],
});

function deferred() {
  let resolve!: (value: unknown) => void;
  let reject!: (reason: unknown) => void;
  const promise = new Promise((ok, fail) => {
    resolve = ok;
    reject = fail;
  });
  return { promise, resolve, reject };
}

describe("useWorkflowUsage", () => {
  beforeEach(() => {
    fetchUsage.mockReset();
  });

  it("keeps the newer values when an older response arrives later", async () => {
    const older = deferred();
    fetchUsage.mockReturnValueOnce(older.promise).mockResolvedValue(snapshot("task-1", 2));
    const { result } = renderHook(() => useWorkflowUsage("task-1", false));

    act(() => result.current.refresh());
    await waitFor(() => expect(result.current.data?.session_count).toBe(2));
    await act(async () => older.resolve(snapshot("task-1", 1)));

    expect(result.current.data?.session_count).toBe(2);
  });

  it("ignores the previous task's response after a task change", async () => {
    const older = deferred();
    fetchUsage.mockReturnValueOnce(older.promise).mockResolvedValue(snapshot("task-2", 2));
    const { result, rerender } = renderHook(({ id }) => useWorkflowUsage(id, false), {
      initialProps: { id: "task-1" },
    });

    rerender({ id: "task-2" });
    await waitFor(() => expect(result.current.data?.task_id).toBe("task-2"));
    await act(async () => older.resolve(snapshot("task-1", 1)));

    expect(result.current.data?.task_id).toBe("task-2");
  });

  it("keeps the last values when a refresh fails", async () => {
    fetchUsage.mockResolvedValueOnce(snapshot("task-1", 1)).mockRejectedValue(new Error("down"));
    const { result } = renderHook(() => useWorkflowUsage("task-1", false));
    await waitFor(() => expect(result.current.data).not.toBeNull());

    await act(async () => result.current.refresh());

    await waitFor(() => expect(result.current.error).toBe(true));
    expect(result.current.data?.session_count).toBe(1);
  });

  it.each([
    ["running", 13_000],
    ["waiting_for_user", 3_000],
  ])("counts agent time while %s and ignores a late older response", async (activity, after) => {
    vi.useFakeTimers();
    try {
      const measure = { agent_time: { ms: 3_000 } };
      const current = {
        ...snapshot("task-1", 2),
        activity,
        totals: measure,
        steps: [{ key: "impl", measure, visits: [{ id: "1", current: true, measure }] }],
      };
      const older = deferred();
      fetchUsage.mockReturnValueOnce(older.promise).mockResolvedValue(current);
      const { result } = renderHook(() => useWorkflowUsage("task-1", true));
      await act(async () => result.current.refresh());

      await act(async () => vi.advanceTimersByTime(10_000));
      expect(result.current.data?.totals.agent_time?.ms).toBe(after);

      await act(async () => older.resolve(snapshot("task-1", 1)));
      expect(result.current.data?.totals.agent_time?.ms).toBe(after);
    } finally {
      vi.useRealTimers();
    }
  });
});
